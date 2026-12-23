// SPDX-License-Identifier: GPL-3.0-or-later

// SLD Agent prototype: a loopback-only print bridge for the SLD Web PWA.
//
// The prototype intentionally keeps the dependency surface small:
//   - bearer-token pairing
//   - printer discovery
//   - file sink and raw TCP (ZPL) output
//   - a tiny native-text ZPL renderer for the demo template
//
// It is not the production SLD print stack yet. It exists to validate the
// browser -> localhost agent path and the security model before porting the
// full desktop print/connector core.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/withcoresystem/sld/pkg/label"
	"github.com/withcoresystem/sld/pkg/print"
	"github.com/withcoresystem/sld/pkg/render"
)

var (
	// version and defaultAllowedOrigins can be overridden at build time:
	//   go build -ldflags "-X main.version=1.4.1 -X main.defaultAllowedOrigins=https://sld.example.com"
	version               = "1.4.1"
	defaultAllowedOrigins = ""
)

const (
	defaultListen  = "127.0.0.1:17890"
	defaultPrinter = "127.0.0.1:9100"
)

var fieldPattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)\s*\}\}`)

type config struct {
	listen         string
	jobsDir        string
	tokenFile      string
	pairFile       string
	pairCode       string
	printersFile   string
	allowedOrigins string
	sqliteRoots    string
	sqlHosts       string
	sqlTrustCert   bool
	queryTimeout   time.Duration
}

type server struct {
	token          string
	pairCode       string
	fixedPairCode  bool
	pairExpiresAt  time.Time
	tokenFile      string
	jobsDir        string
	printersFile   string
	allowedOrigins map[string]bool
	sqliteRoots    []string
	sqlHosts       map[string]bool
	sqlTrustCert   bool
	queryTimeout   time.Duration

	mu              sync.Mutex
	paired          bool
	pairFailures    []time.Time
	pairLockedUntil time.Time
	printerProfiles []printer
}

type printer struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Protocol    string  `json:"protocol"` // tcp | file | generic
	Language    string  `json:"language"` // zpl | tspl | sbpl | dpl | ipl (legacy: *-raster)
	Mode        string  `json:"mode"`     // native | raster
	Address     string  `json:"address,omitempty"`
	DPI         int     `json:"dpi"`
	WidthMM     float64 `json:"widthMm"`
	HeightMM    float64 `json:"heightMm"`
	Darkness    int     `json:"darkness"`
	Speed       int     `json:"speed"`
	OffsetXMM   float64 `json:"offsetXMm"`
	OffsetYMM   float64 `json:"offsetYMm"`
	MediaSensor string  `json:"mediaSensor"` // gap | continuous | mark
	GapMM       float64 `json:"gapMm"`
	Default     bool    `json:"default"`
}

type fontPayload struct {
	Family string `json:"family"`
	Style  string `json:"style"`
	Data   string `json:"data"`
}

type fontUploadRequest struct {
	Fonts []fontPayload `json:"fonts"`
}

type printRequest struct {
	Printer  string         `json:"printer"`
	Address  string         `json:"address"`
	Template label.Template `json:"template"`
	Data     map[string]any `json:"data"`
	Index    int            `json:"index"`
	Copies   int            `json:"copies"`
	Darkness *int           `json:"darkness"`
	Speed    *int           `json:"speed"`
}

type template struct {
	Name     string    `json:"name"`
	DPI      int       `json:"dpi"`
	Size     size      `json:"size"`
	Elements []element `json:"elements"`
}

type size struct {
	WidthMM  float64 `json:"widthMm"`
	HeightMM float64 `json:"heightMm"`
}

type element struct {
	ID    string  `json:"id"`
	Type  string  `json:"type"`
	Text  string  `json:"text"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Style struct {
		FontSizePt float64 `json:"fontSizePt"`
		Bold       bool    `json:"bold"`
		Align      string  `json:"align"`
		Color      string  `json:"color"`
	} `json:"style"`
}

func main() {
	var cfg config
	flag.StringVar(&cfg.listen, "listen", defaultListen, "loopback listen address")
	flag.StringVar(&cfg.jobsDir, "jobs", "./jobs", "directory for file-sink jobs")
	flag.StringVar(&cfg.tokenFile, "token-file", "./agent-token", "bearer token file")
	flag.StringVar(&cfg.pairFile, "pair-file", "./pair-code.txt", "pairing code file")
	flag.StringVar(&cfg.pairCode, "pair-code", "", "fixed pairing code for development (otherwise generated single-use code)")
	flag.StringVar(&cfg.printersFile, "printers-file", "", "printer profiles JSON file (default: next to token file)")
	flag.StringVar(&cfg.allowedOrigins, "allowed-origins", "", "comma-separated additional PWA origins allowed by CORS (loopback origins are always allowed)")
	flag.StringVar(&cfg.sqliteRoots, "sqlite-roots", "", "comma-separated directories allowed for SQLite files (default: working directory and jobs directory)")
	flag.StringVar(&cfg.sqlHosts, "sql-hosts", "", "comma-separated SQL Server host[:port] entries allowed for dynamic queries (default: none)")
	flag.BoolVar(&cfg.sqlTrustCert, "sql-trust-cert", false, "accept self-signed SQL Server certificates")
	flag.DurationVar(&cfg.queryTimeout, "query-timeout", 15*time.Second, "timeout for dynamic data queries")
	flag.Parse()

	if err := os.MkdirAll(cfg.jobsDir, 0o700); err != nil {
		log.Fatalf("create jobs dir: %v", err)
	}
	_ = os.Chmod(cfg.jobsDir, 0o700)
	token, err := loadOrCreateToken(cfg.tokenFile)
	if err != nil {
		log.Fatalf("load token: %v", err)
	}
	pairCode := strings.TrimSpace(cfg.pairCode)
	fixedPairCode := pairCode != ""
	if pairCode == "" {
		pairCode = newPairCode()
	}
	var pairExpiresAt time.Time
	if !fixedPairCode {
		pairExpiresAt = time.Now().Add(15 * time.Minute)
	}
	if cfg.pairFile != "" {
		if err := os.WriteFile(cfg.pairFile, []byte(pairCode+"\n"), 0o600); err != nil {
			log.Printf("warning: write pair file: %v", err)
		}
	}
	if strings.TrimSpace(cfg.printersFile) == "" {
		cfg.printersFile = filepath.Join(filepath.Dir(cfg.tokenFile), "printers.json")
	}
	printers, err := loadPrinters(cfg.printersFile, cfg.jobsDir)
	if err != nil {
		log.Fatalf("load printers: %v", err)
	}

	allowedOrigins := make(map[string]bool)
	for _, origin := range splitList(defaultAllowedOrigins + "," + cfg.allowedOrigins) {
		if normalized := normalizeOrigin(origin); normalized != "" {
			allowedOrigins[normalized] = true
		}
	}
	sqliteRoots := defaultSQLiteRoots(cfg.jobsDir, cfg.sqliteRoots)
	sqlHosts := make(map[string]bool)
	for _, host := range splitList(cfg.sqlHosts) {
		sqlHosts[strings.ToLower(strings.TrimSpace(host))] = true
	}
	if cfg.queryTimeout <= 0 {
		cfg.queryTimeout = 15 * time.Second
	}
	s := &server{
		token: token, pairCode: pairCode, fixedPairCode: fixedPairCode, pairExpiresAt: pairExpiresAt,
		tokenFile: cfg.tokenFile, jobsDir: cfg.jobsDir, printersFile: cfg.printersFile,
		allowedOrigins: allowedOrigins, sqliteRoots: sqliteRoots, sqlHosts: sqlHosts,
		sqlTrustCert: cfg.sqlTrustCert, queryTimeout: cfg.queryTimeout,
		printerProfiles: printers,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.health)
	mux.HandleFunc("/v1/pair", s.pair)
	mux.HandleFunc("/v1/token/rotate", s.auth(s.rotateToken))
	mux.HandleFunc("/v1/capabilities", s.auth(s.capabilities))
	mux.HandleFunc("/v1/printers", s.auth(s.printers))
	mux.HandleFunc("/v1/printers/delete", s.auth(s.deletePrinter))
	mux.HandleFunc("/v1/printers/default", s.auth(s.setDefaultPrinter))
	mux.HandleFunc("/v1/printers/test", s.auth(s.testPrinter))
	mux.HandleFunc("/v1/print", s.auth(s.print))
	mux.HandleFunc("/v1/fonts", s.auth(s.fonts))
	mux.HandleFunc("/v1/data/query", s.auth(s.dataQuery))

	ln, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		log.Fatalf("listen %s: %v", cfg.listen, err)
	}
	host, _, _ := net.SplitHostPort(ln.Addr().String())
	if host != "127.0.0.1" && host != "::1" && host != "localhost" {
		log.Printf("WARNING: agent is not bound to loopback (%s)", ln.Addr())
	}

	httpServer := &http.Server{
		Handler:           logRequests(s.cors(mux)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("SLD Agent %s listening on %s", version, ln.Addr())
	log.Printf("jobs: %s", absPath(cfg.jobsDir))
	log.Printf("PAIR CODE: %s", pairCode)
	log.Printf("token file: %s", absPath(cfg.tokenFile))

	go func() {
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Printf("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"service":      "sld-agent",
		"version":      version,
		"auth":         "bearer",
		"pairRequired": true,
		"platform":     runtime.GOOS,
		"time":         time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *server) pair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	s.mu.Lock()
	now := time.Now()
	if now.Before(s.pairLockedUntil) {
		retry := int(time.Until(s.pairLockedUntil).Seconds()) + 1
		s.mu.Unlock()
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "too many pairing attempts; wait and try again"})
		return
	}
	pruned := s.pairFailures[:0]
	for _, at := range s.pairFailures {
		if now.Sub(at) < time.Minute {
			pruned = append(pruned, at)
		}
	}
	s.pairFailures = pruned
	if !s.fixedPairCode && s.paired {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "agent already paired; restart agent to pair another browser"})
		return
	}
	if !s.fixedPairCode && !s.pairExpiresAt.IsZero() && now.After(s.pairExpiresAt) {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "pairing code expired; restart agent to generate a new code"})
		return
	}
	expected := s.pairCode
	token := s.token
	if len(s.pairFailures) >= 8 {
		s.pairLockedUntil = now.Add(time.Minute)
		s.mu.Unlock()
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "too many pairing attempts; wait and try again"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.Code)), []byte(expected)) != 1 {
		s.pairFailures = append(s.pairFailures, now)
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "invalid pairing code"})
		return
	}
	s.paired = true
	s.pairFailures = nil
	s.pairLockedUntil = time.Time{}
	s.mu.Unlock()
	log.Printf("client paired from %s", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": token})
}

func (s *server) rotateToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	token, err := generateToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "cannot generate token"})
		return
	}
	s.mu.Lock()
	if err := writeTokenFile(s.tokenFile, token); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.token = token
	s.mu.Unlock()
	log.Printf("agent token rotated")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": token})
}

func (s *server) capabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"protocol":  "v1",
		"print":     true,
		"fileSink":  true,
		"tcp":       true,
		"sqlServer": false,
		"version":   version,
		"platform":  runtime.GOOS,
	})
}

func (s *server) printers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		list := append([]printer(nil), s.printerProfiles...)
		s.mu.Unlock()
		defaultID := ""
		for _, item := range list {
			if item.Default {
				defaultID = item.ID
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"printers": list, "defaultId": defaultID})
	case http.MethodPost:
		var next printer
		if err := decodeJSON(r, &next); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if err := s.savePrinter(next); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "printers": s.printerSnapshot()})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET or POST required"})
	}
}

func (s *server) deletePrinter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "id is required"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := -1
	for i, item := range s.printerProfiles {
		if item.ID == req.ID {
			index = i
			break
		}
	}
	if index < 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "printer not found"})
		return
	}
	wasDefault := s.printerProfiles[index].Default
	s.printerProfiles = append(s.printerProfiles[:index], s.printerProfiles[index+1:]...)
	if len(s.printerProfiles) == 0 {
		s.printerProfiles = defaultPrinters(s.jobsDir)
	} else if wasDefault {
		s.printerProfiles[0].Default = true
	}
	if err := s.savePrintersLocked(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "printers": append([]printer(nil), s.printerProfiles...)})
}

func (s *server) setDefaultPrinter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for i := range s.printerProfiles {
		s.printerProfiles[i].Default = s.printerProfiles[i].ID == req.ID
		if s.printerProfiles[i].Default {
			found = true
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "printer not found"})
		return
	}
	if err := s.savePrintersLocked(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "printers": append([]printer(nil), s.printerProfiles...)})
}

func (s *server) testPrinter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	profile, ok := s.printerByID(req.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "printer not found"})
		return
	}
	switch profile.Protocol {
	case "file":
		path := strings.TrimPrefix(profile.Address, "file:")
		if path == "" {
			path = s.jobsDir
		}
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "job directory is not accessible: " + path})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Job directory is writable: " + path})
	case "tcp", "spool", "usb":
		if err := print.CheckAddress(printerAddress(profile)); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Connection OK: " + printerAddress(profile)})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unsupported connection " + profile.Protocol})
	}
}

func (s *server) savePrinter(next printer) error {
	normalizePrinter(&next, s.jobsDir)
	if next.Name == "" {
		return fmt.Errorf("display name is required")
	}
	if next.Protocol != "tcp" && next.Protocol != "file" && next.Protocol != "spool" && next.Protocol != "usb" {
		return fmt.Errorf("unsupported connection %q", next.Protocol)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if next.ID == "" {
		next.ID = "prn_" + newJobID()
	}
	if next.Default || len(s.printerProfiles) == 0 {
		for i := range s.printerProfiles {
			s.printerProfiles[i].Default = false
		}
		next.Default = true
	}
	replaced := false
	for i := range s.printerProfiles {
		if s.printerProfiles[i].ID == next.ID {
			s.printerProfiles[i] = next
			replaced = true
			break
		}
	}
	if !replaced {
		s.printerProfiles = append(s.printerProfiles, next)
	}
	return s.savePrintersLocked()
}

func (s *server) printerByID(id string) (printer, bool) {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		for _, item := range s.printerProfiles {
			if item.Default {
				return item, true
			}
		}
	}
	for _, item := range s.printerProfiles {
		if item.ID == id {
			return item, true
		}
	}
	if id == "" && len(s.printerProfiles) > 0 {
		return s.printerProfiles[0], true
	}
	return printer{}, false
}

func (s *server) printerSnapshot() []printer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]printer(nil), s.printerProfiles...)
}

func printerAddress(profile printer) string {
	address := strings.TrimSpace(profile.Address)
	switch profile.Protocol {
	case "tcp":
		return normalizeAddress(address)
	case "spool":
		if address == "" {
			return ""
		}
		if !strings.HasPrefix(address, "spool:") {
			return "spool:" + address
		}
		return address
	case "usb":
		if address == "" {
			return "usb:/dev/usb/lp0"
		}
		if !strings.HasPrefix(address, "usb:") && !strings.HasPrefix(address, "/dev/") {
			return "usb:" + address
		}
		return address
	case "file":
		if address == "" {
			return ""
		}
		if !strings.HasPrefix(address, "file:") {
			return "file:" + address
		}
		return address
	default:
		return address
	}
}

func (s *server) savePrintersLocked() error {
	if s.printersFile == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s.printerProfiles, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.printersFile), 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.printersFile, append(raw, '\n'), 0o600)
}

func loadPrinters(path, jobsDir string) ([]printer, error) {
	if raw, err := os.ReadFile(path); err == nil {
		var list []printer
		if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
			filtered := list[:0]
			for i := range list {
				if strings.EqualFold(strings.TrimSpace(list[i].Protocol), "generic") {
					continue
				}
				normalizePrinter(&list[i], jobsDir)
				filtered = append(filtered, list[i])
			}
			list = filtered
			if len(list) > 0 {
				return list, nil
			}
		}
	}
	list := defaultPrinters(jobsDir)
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		return nil, err
	}
	return list, nil
}

func defaultPrinters(jobsDir string) []printer {
	network := printer{
		ID: "tcp", Name: "Network label printer (TCP 9100)", Protocol: "tcp", Language: "zpl", Mode: "native",
		Address: defaultPrinter, DPI: 203, WidthMM: 150, HeightMM: 100,
		Darkness: 15, Speed: 4, MediaSensor: "gap", GapMM: 2,
	}
	if runtime.GOOS == "windows" {
		network.Default = true
		return []printer{network}
	}
	file := printer{
		ID: "file", Name: "Local job file", Protocol: "file", Language: "zpl", Mode: "native",
		Address: "file:" + absPath(jobsDir), DPI: 203, WidthMM: 150, HeightMM: 100,
		Darkness: 15, Speed: 4, MediaSensor: "gap", GapMM: 2, Default: true,
	}
	return []printer{file, network}
}

func normalizePrinter(item *printer, jobsDir string) {
	item.ID = strings.TrimSpace(item.ID)
	item.Name = strings.TrimSpace(item.Name)
	item.Protocol = strings.ToLower(strings.TrimSpace(item.Protocol))
	item.Language = strings.ToLower(strings.TrimSpace(item.Language))
	item.Mode = strings.ToLower(strings.TrimSpace(item.Mode))
	item.Address = strings.TrimSpace(item.Address)
	item.MediaSensor = strings.ToLower(strings.TrimSpace(item.MediaSensor))
	if item.Protocol == "" {
		if strings.HasPrefix(item.Address, "file:") {
			item.Protocol = "file"
		} else if item.Language == "generic" {
			item.Protocol = "generic"
		} else {
			item.Protocol = "tcp"
		}
	}
	if strings.HasSuffix(item.Language, "-raster") {
		item.Language = strings.TrimSuffix(item.Language, "-raster")
		item.Mode = "raster"
	}
	switch item.Language {
	case "zpl", "tspl", "sbpl", "dpl", "ipl":
	case "":
		item.Language = "zpl"
		item.Mode = "native"
	default:
		item.Language = "zpl"
		item.Mode = "native"
	}
	if item.Language == "sbpl" || item.Language == "dpl" || item.Language == "ipl" {
		item.Mode = "raster"
	} else if item.Mode != "raster" {
		item.Mode = "native"
	}
	if item.Protocol == "tcp" {
		if item.Address == "" {
			item.Address = defaultPrinter
		}
		item.Address = normalizeAddress(item.Address)
	}
	if item.Protocol == "file" {
		if item.Address == "" {
			item.Address = "file:" + absPath(jobsDir)
		} else if !strings.HasPrefix(item.Address, "file:") {
			item.Address = "file:" + item.Address
		}
	}
	if item.Protocol == "spool" && item.Address != "" && !strings.HasPrefix(item.Address, "spool:") {
		item.Address = "spool:" + item.Address
	}
	if item.Protocol == "usb" {
		if item.Address == "" {
			item.Address = "usb:/dev/usb/lp0"
		} else if !strings.HasPrefix(item.Address, "usb:") && !strings.HasPrefix(item.Address, "/dev/") {
			item.Address = "usb:" + item.Address
		}
	}
	if item.DPI < 72 || item.DPI > 1200 {
		item.DPI = 203
	}
	if item.WidthMM <= 0 {
		item.WidthMM = 100
	}
	if item.HeightMM <= 0 {
		item.HeightMM = 150
	}
	item.Darkness = clampInt(item.Darkness, 0, 30)
	item.Speed = clampInt(item.Speed, 1, 14)
	item.OffsetXMM = math.Max(-50, math.Min(50, item.OffsetXMM))
	item.OffsetYMM = math.Max(-50, math.Min(50, item.OffsetYMM))
	if item.MediaSensor != "continuous" && item.MediaSensor != "mark" {
		item.MediaSensor = "gap"
	}
	item.GapMM = math.Max(0, math.Min(25, item.GapMM))
}

func (s *server) fonts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var req fontUploadRequest
	if err := decodeJSONLimit(r, &req, 64<<20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if len(req.Fonts) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "fonts are required"})
		return
	}
	if len(req.Fonts) > 8 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "at most 8 fonts can be synced per request"})
		return
	}
	count := 0
	totalBytes := 0
	for _, item := range req.Fonts {
		family := strings.TrimSpace(item.Family)
		style := strings.TrimSpace(item.Style)
		if style == "" {
			style = "regular"
		}
		if family == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "font family is required"})
			return
		}
		if len(item.Data) > 32<<20 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "font " + family + ": payload is too large"})
			return
		}
		data, err := base64.StdEncoding.DecodeString(item.Data)
		if err != nil || len(data) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "font " + family + ": invalid base64 data"})
			return
		}
		totalBytes += len(data)
		if totalBytes > 32<<20 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "font sync payload exceeds 32 MB"})
			return
		}
		if err := render.RegisterFont(family, style, data); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "font " + family + ": " + err.Error()})
			return
		}
		count++
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": count})
}

func (s *server) print(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var req printRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	profile, ok := s.printerByID(req.Printer)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown printer " + req.Printer})
		return
	}
	if req.Copies < 1 {
		req.Copies = 1
	}
	if req.Copies > 99 {
		req.Copies = 99
	}
	darkness := profile.Darkness
	if req.Darkness != nil {
		darkness = *req.Darkness
	}
	darkness = clampInt(darkness, 0, 30)
	speed := profile.Speed
	if req.Speed != nil {
		speed = *req.Speed
	}
	speed = clampInt(speed, 1, 14)
	protocol := profile.Language
	mode := profile.Mode
	if strings.HasSuffix(protocol, "-raster") {
		protocol = strings.TrimSuffix(protocol, "-raster")
		mode = "raster"
	}
	switch protocol {
	case "zpl", "tspl", "sbpl", "dpl", "ipl":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported printable language " + protocol})
		return
	}
	if protocol == "sbpl" || protocol == "dpl" || protocol == "ipl" {
		mode = "raster"
	} else if mode != "raster" {
		mode = "native"
	}
	if profile.Protocol == "tcp" && strings.TrimSpace(req.Address) != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "address override is not allowed; save a printer profile instead"})
		return
	}
	resolved := label.ResolveDataAt(&req.Template, req.Data, label.ResolveOptions{Index: req.Index})
	payload, err := print.Render(resolved, print.Profile{
		ID:        profile.ID,
		Name:      profile.Name,
		Protocol:  protocol,
		Mode:      mode,
		Address:   profile.Address,
		DPI:       profile.DPI,
		WidthMM:   profile.WidthMM,
		HeightMM:  profile.HeightMM,
		Darkness:  darkness,
		Speed:     speed,
		OffsetXMM: profile.OffsetXMM,
		OffsetYMM: profile.OffsetYMM,
		GapMM:     profile.GapMM,
		MediaType: profile.MediaSensor,
	}, req.Copies)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ext := protocol

	switch profile.Protocol {
	case "file":
		req.Printer = profile.ID
		id, path, err := s.writeJob(req, payload, ext)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "jobId": id, "printer": profile.ID, "protocol": profile.Language,
			"bytes": len(payload), "path": path,
		})
	case "tcp", "spool", "usb":
		address := printerAddress(profile)
		if err := print.Send(address, payload); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "jobId": newJobID(), "printer": profile.ID, "protocol": profile.Language,
			"bytes": len(payload), "address": address,
		})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported printer protocol " + profile.Protocol})
	}
}

func (s *server) writeJob(req printRequest, payload []byte, ext string) (string, string, error) {
	id := newJobID()
	base := filepath.Join(s.jobsDir, "job-"+id)
	raw, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(base+".json", raw, 0o600); err != nil {
		return "", "", err
	}
	if ext == "" {
		ext = "zpl"
	}
	if err := os.WriteFile(base+"."+ext, payload, 0o600); err != nil {
		return "", "", err
	}
	return id, base + "." + ext, nil
}

func renderZPL(t template, data map[string]any, copies int, darkness int, speed int) ([]byte, error) {
	return renderZPLWithMedia(t, data, copies, darkness, speed, "", 0), nil
}

func renderZPLWithMedia(t template, data map[string]any, copies int, darkness int, speed int, mediaSensor string, gapMM float64) []byte {
	dpi := t.DPI
	if dpi <= 0 {
		dpi = 203
	}
	widthMM, heightMM := t.Size.WidthMM, t.Size.HeightMM
	if widthMM <= 0 {
		widthMM = 150
	}
	if heightMM <= 0 {
		heightMM = 100
	}
	var b strings.Builder
	b.WriteString("^XA\n^LH0,0\n")
	switch strings.ToLower(mediaSensor) {
	case "continuous":
		b.WriteString("^MNN\n")
	case "mark":
		b.WriteString("^MNM\n")
	case "gap":
		b.WriteString("^MNY\n")
	}
	fmt.Fprintf(&b, "^PW%d\n^LL%d\n", mmToDots(widthMM, dpi), mmToDots(heightMM, dpi))
	fmt.Fprintf(&b, "~SD%d\n^PR%d\n", clampInt(darkness, 0, 30), clampInt(speed, 1, 14))
	_ = gapMM
	for _, el := range t.Elements {
		if el.Type != "text" || strings.TrimSpace(el.Text) == "" {
			continue
		}
		text := resolveText(el.Text, data)
		if strings.TrimSpace(text) == "" {
			continue
		}
		fontH := int(math.Round(el.Style.FontSizePt / 72 * float64(dpi)))
		if fontH < 8 {
			fontH = 8
		}
		fontW := int(math.Round(float64(fontH) * 0.55))
		if fontW < 4 {
			fontW = 4
		}
		fmt.Fprintf(&b, "^FO%d,%d^A0N,%d,%d^FD%s^FS\n",
			mmToDots(el.X, dpi), mmToDots(el.Y, dpi), fontH, fontW, sanitizeZPL(text))
	}
	if copies > 1 {
		fmt.Fprintf(&b, "^PQ%d\n", copies)
	}
	b.WriteString("^XZ\n")
	return []byte(b.String())
}

func renderTSPL(t template, data map[string]any, copies int, darkness int, speed int, mediaSensor string, gapMM float64) []byte {
	dpi := t.DPI
	if dpi <= 0 {
		dpi = 203
	}
	widthMM, heightMM := t.Size.WidthMM, t.Size.HeightMM
	if widthMM <= 0 {
		widthMM = 150
	}
	if heightMM <= 0 {
		heightMM = 100
	}
	gap := gapMM
	if strings.ToLower(mediaSensor) == "continuous" {
		gap = 0
	}
	var b strings.Builder
	fmt.Fprintf(&b, "SIZE %.2f mm,%.2f mm\r\n", widthMM, heightMM)
	fmt.Fprintf(&b, "GAP %.2f mm,0 mm\r\n", math.Max(0, gap))
	fmt.Fprintf(&b, "DENSITY %d\r\n", clampInt(darkness/2, 0, 15))
	fmt.Fprintf(&b, "SPEED %d\r\n", clampInt(speed, 1, 14))
	b.WriteString("CLS\r\n")
	for _, el := range t.Elements {
		if el.Type != "text" || strings.TrimSpace(el.Text) == "" {
			continue
		}
		text := resolveText(el.Text, data)
		if strings.TrimSpace(text) == "" {
			continue
		}
		fontH := int(math.Round(el.Style.FontSizePt / 72 * float64(dpi)))
		xScale := int(math.Max(1, math.Round(float64(fontH)/20)))
		yScale := int(math.Max(1, math.Round(float64(fontH)/20)))
		fmt.Fprintf(&b, "TEXT %d,%d,\"0\",0,%d,%d,\"%s\"\r\n",
			mmToDots(el.X, dpi), mmToDots(el.Y, dpi), xScale, yScale, sanitizeTSPL(text))
	}
	fmt.Fprintf(&b, "PRINT %d,1\r\n", copies)
	return []byte(b.String())
}

func sanitizeTSPL(text string) string {
	replacer := strings.NewReplacer("\r", " ", "\n", " ", "\"", " ", "\\", " ")
	text = strings.TrimSpace(replacer.Replace(text))
	runes := []rune(text)
	if len(runes) > 512 {
		text = string(runes[:512])
	}
	return text
}

func resolveText(text string, data map[string]any) string {
	return fieldPattern.ReplaceAllStringFunc(text, func(match string) string {
		key := strings.TrimSpace(fieldPattern.FindStringSubmatch(match)[1])
		value, ok := data[key]
		if !ok || value == nil {
			return ""
		}
		return fmt.Sprint(value)
	})
}

func sanitizeZPL(text string) string {
	replacer := strings.NewReplacer(
		"\r", " ", "\n", " ",
		"^", " ", "~", " ", "\\", " ",
	)
	text = strings.TrimSpace(replacer.Replace(text))
	runes := []rune(text)
	if len(runes) > 512 {
		text = string(runes[:512])
	}
	return text
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func mmToDots(mm float64, dpi int) int {
	return int(math.Round(mm * float64(dpi) / 25.4))
}

func sendTCP(address string, payload []byte) error {
	address = normalizeAddress(address)
	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("connect %s: %w", address, err)
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(payload); err != nil {
		return fmt.Errorf("write %s: %w", address, err)
	}
	return nil
}

func normalizeAddress(address string) string {
	address = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(address), "tcp://"))
	if address == "" {
		return defaultPrinter
	}
	if _, _, err := net.SplitHostPort(address); err != nil {
		address += ":9100"
	}
	return address
}

func (s *server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		s.mu.Lock()
		expected := s.token
		s.mu.Unlock()
		if !strings.HasPrefix(header, "Bearer ") ||
			subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !s.originAllowed(origin) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not allowed"})
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Private-Network", "true")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) originAllowed(origin string) bool {
	normalized := normalizeOrigin(origin)
	if normalized == "" {
		return false
	}
	if s.allowedOrigins[normalized] {
		return true
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || host == "::1" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return true
	}
	return false
}

func normalizeOrigin(origin string) string {
	trimmed := strings.TrimSpace(origin)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Scheme + "://" + parsed.Host)
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func defaultSQLiteRoots(jobsDir, extra string) []string {
	roots := make([]string, 0, 2+len(splitList(extra)))
	add := func(path string) {
		abs := absPath(path)
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			abs = resolved
		}
		for _, existing := range roots {
			if existing == abs {
				return
			}
		}
		roots = append(roots, abs)
	}
	add(".")
	if strings.TrimSpace(jobsDir) != "" {
		add(jobsDir)
	}
	for _, item := range splitList(extra) {
		add(item)
	}
	return roots
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

func decodeJSON(r *http.Request, dst any) error {
	return decodeJSONLimit(r, dst, 4<<20)
}

func decodeJSONLimit(r *http.Request, dst any, limit int64) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, limit))
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func writeTokenFile(path, token string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("token file is not configured")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(token+"\n"), 0o600)
}

func loadOrCreateToken(path string) (string, error) {
	if raw, err := os.ReadFile(path); err == nil {
		token := strings.TrimSpace(string(raw))
		if token != "" {
			return token, nil
		}
	}
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	if err := writeTokenFile(path, token); err != nil {
		return "", err
	}
	return token, nil
}

func newPairCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "000000"
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func newJobID() string {
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	return time.Now().UTC().Format("20060102T150405.000Z") + "-" + hex.EncodeToString(buf)
}

func absPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
