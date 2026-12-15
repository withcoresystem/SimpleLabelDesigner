// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/withcoresystem/sld/pkg/formatdata"

	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

type dataRequest struct {
	Kind     string                            `json:"kind"`
	Path     string                            `json:"path"`
	Server   string                            `json:"server"`
	Database string                            `json:"database"`
	User     string                            `json:"user"`
	Password string                            `json:"password"`
	Encrypt  bool                              `json:"encrypt"`
	Query    string                            `json:"query"`
	Limit    int                               `json:"limit"`
	Formats  map[string]formatdata.FieldFormat `json:"formats"`
}

type dataResult struct {
	Columns   []dataColumn     `json:"columns"`
	Rows      []map[string]any `json:"rows"`
	RowCount  int              `json:"rowCount"`
	Truncated bool             `json:"truncated"`
}

type dataColumn struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

func (s *server) dataQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var req dataRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := validateReadQuery(req.Query); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	db, err := s.openDataSource(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	limit := req.Limit
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.queryTimeout)
	defer cancel()
	rows, err := db.QueryContext(ctx, req.Query)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	result := dataResult{Columns: make([]dataColumn, len(columns))}
	for i, name := range columns {
		result.Columns[i] = dataColumn{Name: name, Type: "text", Nullable: true}
	}
	for rows.Next() {
		if len(result.Rows) >= limit {
			result.Truncated = true
			break
		}
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		row := make(map[string]any, len(columns))
		for i, name := range columns {
			row[name] = normalizeValue(values[i])
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	if len(req.Formats) > 0 {
		formatted, err := formatdata.Apply(result.Rows, req.Formats)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		result.Rows = formatted
	}
	result.RowCount = len(result.Rows)
	writeJSON(w, http.StatusOK, result)
}

func (s *server) openDataSource(req dataRequest) (*sql.DB, error) {
	switch strings.ToLower(strings.TrimSpace(req.Kind)) {
	case "sqlite":
		path, err := s.resolveSQLitePath(req.Path)
		if err != nil {
			return nil, err
		}
		return sql.Open("sqlite", "file:"+path+"?mode=ro")
	case "sqlserver", "mssql":
		server := strings.TrimSpace(req.Server)
		if server == "" {
			return nil, fmt.Errorf("SQL Server address is required")
		}
		if !s.sqlHosts[strings.ToLower(server)] {
			return nil, fmt.Errorf("SQL Server host %q is not allowed; start agent with -sql-hosts", server)
		}
		u := &url.URL{Scheme: "sqlserver", User: url.UserPassword(req.User, req.Password), Host: server}
		query := u.Query()
		if strings.TrimSpace(req.Database) != "" {
			query.Set("database", strings.TrimSpace(req.Database))
		}
		if req.Encrypt {
			query.Set("encrypt", "true")
		} else {
			query.Set("encrypt", "disable")
		}
		query.Set("TrustServerCertificate", strconv.FormatBool(s.sqlTrustCert))
		query.Set("connection timeout", "10")
		query.Set("app name", "SLD Agent")
		u.RawQuery = query.Encode()
		return sql.Open("sqlserver", u.String())
	default:
		return nil, fmt.Errorf("unsupported data source %q", req.Kind)
	}
}

func (s *server) resolveSQLitePath(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("SQLite path is required")
	}
	if strings.ContainsAny(value, "?#") {
		return "", fmt.Errorf("SQLite path contains unsupported URI characters")
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("SQLite path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("SQLite file is not accessible: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("SQLite file is not accessible: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("SQLite path must be a file")
	}
	for _, root := range s.sqliteRoots {
		rel, relErr := filepath.Rel(root, resolved)
		if relErr != nil || filepath.IsAbs(rel) {
			continue
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			continue
		}
		return resolved, nil
	}
	return "", fmt.Errorf("SQLite path is outside the allowed roots; start agent with -sqlite-roots")
}

var dangerousQueryKeyword = regexp.MustCompile(`(?i)\b(insert|update|delete|merge|drop|alter|truncate|create|exec|execute|grant|revoke|deny|backup|restore|attach|detach|pragma|vacuum|replace|upsert|xp_cmdshell|openrowset|opendatasource|openquery|load_extension)\b`)

func validateReadQuery(query string) error {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return fmt.Errorf("query is required")
	}
	if len(trimmed) > 4000 {
		return fmt.Errorf("query is longer than 4000 characters")
	}
	// Reject multiple statements and comments; this is a read-only preview
	// path, not a general SQL shell.
	if strings.Contains(trimmed, ";") {
		return fmt.Errorf("only a single read-only statement is allowed")
	}
	if strings.Contains(trimmed, "--") || strings.Contains(trimmed, "/*") || strings.Contains(trimmed, "*/") {
		return fmt.Errorf("SQL comments are not allowed")
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "select") && !strings.HasPrefix(lower, "with") {
		return fmt.Errorf("only SELECT or WITH queries are allowed")
	}
	if dangerousQueryKeyword.MatchString(stripSQLQuoted(trimmed)) {
		return fmt.Errorf("only read-only SELECT queries are allowed")
	}
	return nil
}

func stripSQLQuoted(query string) string {
	var out strings.Builder
	for i := 0; i < len(query); {
		ch := query[i]
		if ch == '\'' || ch == '"' || ch == '`' {
			quote := ch
			i++
			for i < len(query) {
				if query[i] == '\\' && i+1 < len(query) {
					i += 2
					continue
				}
				if query[i] == quote {
					if i+1 < len(query) && query[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			out.WriteByte(' ')
			continue
		}
		if ch == '[' {
			i++
			for i < len(query) && query[i] != ']' {
				i++
			}
			if i < len(query) {
				i++
			}
			out.WriteByte(' ')
			continue
		}
		out.WriteByte(ch)
		i++
	}
	return out.String()
}

func normalizeValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case []byte:
		return string(typed)
	case time.Time:
		return typed.UTC().Format(time.RFC3339)
	case int64:
		return typed
	case float64:
		return typed
	case bool:
		return typed
	default:
		return fmt.Sprint(typed)
	}
}

func atoi(value string, fallback int) int {
	if parsed, err := strconv.Atoi(value); err == nil {
		return parsed
	}
	return fallback
}
