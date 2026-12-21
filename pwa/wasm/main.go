//go:build js && wasm

// SPDX-License-Identifier: GPL-3.0-or-later

// SLD WASM core prototype.
//
// The module exposes a small JSON bridge over the shared SLD render/export
// packages. It is intentionally narrow: the browser owns UI and storage, Go
// owns the same label resolution/render/export paths as the desktop app.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"syscall/js"

	"github.com/withcoresystem/sld/pkg/export"
	"github.com/withcoresystem/sld/pkg/formatdata"
	"github.com/withcoresystem/sld/pkg/label"
	"github.com/withcoresystem/sld/pkg/render"
	"github.com/withcoresystem/sld/pkg/validate"
)

const version = "0.1.0"

func main() {
	api := js.Global().Get("Object").New()
	api.Set("version", version)
	api.Set("registerFont", js.FuncOf(registerFont))
	api.Set("validate", js.FuncOf(validateTemplate))
	api.Set("renderPNG", js.FuncOf(renderPNG))
	api.Set("export", js.FuncOf(exportBytes))
	api.Set("exportAll", js.FuncOf(exportAll))
	api.Set("exportMulti", js.FuncOf(exportMulti))
	api.Set("applyFormats", js.FuncOf(applyFormats))
	js.Global().Set("sldWasm", api)
	js.Global().Set("sldWasmReady", true)
	select {}
}

func registerFont(_ js.Value, args []js.Value) any {
	if len(args) < 3 {
		return failure(fmt.Errorf("registerFont expects family, style and Uint8Array data"))
	}
	family := args[0].String()
	style := args[1].String()
	if args[2].Type() != js.TypeObject {
		return failure(fmt.Errorf("font data must be a Uint8Array"))
	}
	length := args[2].Get("length").Int()
	if length <= 0 {
		return failure(fmt.Errorf("font data is empty"))
	}
	data := make([]byte, length)
	js.CopyBytesToGo(data, args[2])
	if err := render.RegisterFont(family, style, data); err != nil {
		return failure(err)
	}
	return success(map[string]any{"family": family, "style": style, "bytes": length})
}

func renderPNG(_ js.Value, args []js.Value) any {
	t, data, index, err := parseArgs(args)
	if err != nil {
		return failure(err)
	}
	resolved := label.ResolveDataAt(t, data, label.ResolveOptions{Index: index})
	result, err := render.RenderPNG(resolved, render.Options{DPI: t.DPI})
	if err != nil {
		return failure(err)
	}
	return success(map[string]any{
		"pngBase64": base64.StdEncoding.EncodeToString(result.PNG),
		"widthPx":   result.WidthPx,
		"heightPx":  result.HeightPx,
		"dpi":       result.DPI,
	})
}

func validateTemplate(_ js.Value, args []js.Value) any {
	t, data, index, err := parseArgs(args)
	if err != nil {
		return failure(err)
	}
	return success(map[string]any{"issues": validate.Template(t, data, index)})
}

func exportBytes(_ js.Value, args []js.Value) any {
	t, data, err := parseTemplateData(args)
	if err != nil {
		return failure(err)
	}
	format := "png"
	if len(args) > 2 && args[2].Type() == js.TypeString {
		format = args[2].String()
	}
	index := 0
	if len(args) > 3 && args[3].Type() == js.TypeNumber {
		index = args[3].Int()
	}
	raw, ext, err := export.BytesAt(t, data, format, index)
	if err != nil {
		return failure(err)
	}
	mime := map[string]string{
		"png":  "image/png",
		"jpg":  "image/jpeg",
		"jpeg": "image/jpeg",
		"svg":  "image/svg+xml",
		"pdf":  "application/pdf",
	}[ext]
	if mime == "" {
		mime = "application/octet-stream"
	}
	return success(map[string]any{
		"base64": base64.StdEncoding.EncodeToString(raw),
		"ext":    ext,
		"mime":   mime,
		"bytes":  len(raw),
	})
}

func exportAll(_ js.Value, args []js.Value) any {
	t, err := parseTemplate(args)
	if err != nil {
		return failure(err)
	}
	format := "pdf"
	if len(args) > 2 && args[2].Type() == js.TypeString {
		format = args[2].String()
	}
	var rows []map[string]any
	if len(args) > 1 && args[1].Type() == js.TypeString && args[1].String() != "" {
		if err := json.Unmarshal([]byte(args[1].String()), &rows); err != nil {
			return failure(fmt.Errorf("rows: %w", err))
		}
	}
	if len(rows) == 0 {
		return failure(fmt.Errorf("no records to export"))
	}
	startIndex := 0
	if len(args) > 3 && args[3].Type() == js.TypeNumber {
		startIndex = args[3].Int()
	}
	baseName := t.Name
	if len(args) > 4 && args[4].Type() == js.TypeString && strings.TrimSpace(args[4].String()) != "" {
		baseName = args[4].String()
	}
	raw, ext, err := export.BytesAllFrom(t, rows, format, baseName, startIndex)
	if err != nil {
		return failure(err)
	}
	mime := map[string]string{
		"pdf": "application/pdf",
		"zip": "application/zip",
	}[ext]
	if mime == "" {
		mime = "application/octet-stream"
	}
	return success(map[string]any{
		"base64": base64.StdEncoding.EncodeToString(raw),
		"ext":    ext,
		"mime":   mime,
		"bytes":  len(raw),
		"count":  len(rows),
	})
}

type wasmPage struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Size     *label.Size     `json:"size"`
	DPI      *int            `json:"dpi"`
	Layout   *label.Layout   `json:"layout"`
	Groups   []label.Group   `json:"groups"`
	Elements []label.Element `json:"elements"`
}

type wasmTemplateDoc struct {
	SchemaVersion int                `json:"schemaVersion"`
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	Version       int                `json:"version"`
	Size          *label.Size        `json:"size"`
	DPI           int                `json:"dpi"`
	Layout        *label.Layout      `json:"layout"`
	Metadata      *label.Metadata    `json:"metadata"`
	Serial        *label.SerialSettings `json:"serial"`
	Code          *label.CodeRule    `json:"code"`
	Groups        []label.Group      `json:"groups"`
	Elements      []label.Element    `json:"elements"`
	Pages         []wasmPage         `json:"pages"`
}

type exportMultiOptions struct {
	PageIndices []int  `json:"pageIndices"`
	Order       string `json:"order"`
	StartIndex  int    `json:"startIndex"`
	BaseName    string `json:"baseName"`
}

type multiJob struct {
	pageIndex int
	rowIndex  int
	index     int
	template  *label.Template
	row       map[string]any
}

func parseWasmDoc(raw string) (*wasmTemplateDoc, error) {
	var doc wasmTemplateDoc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, fmt.Errorf("template: %w", err)
	}
	if len(doc.Pages) == 0 {
		if len(doc.Elements) == 0 {
			return nil, fmt.Errorf("template has no pages")
		}
		doc.Pages = []wasmPage{{ID: "page_1", Name: "Page 1", Groups: doc.Groups, Elements: doc.Elements}}
	}
	if doc.DPI <= 0 {
		doc.DPI = 203
	}
	return &doc, nil
}

func wasmPageTemplate(doc *wasmTemplateDoc, page wasmPage) (*label.Template, error) {
	var size label.Size
	if page.Size != nil && page.Size.WidthMM > 0 && page.Size.HeightMM > 0 {
		size = *page.Size
	} else if doc.Size != nil && doc.Size.WidthMM > 0 && doc.Size.HeightMM > 0 {
		size = *doc.Size
	} else {
		return nil, fmt.Errorf("template size must be positive")
	}
	dpi := doc.DPI
	if page.DPI != nil && *page.DPI >= 72 {
		dpi = *page.DPI
	}
	var layout *label.Layout
	if page.Layout != nil {
		copied := *page.Layout
		layout = &copied
	} else if doc.Layout != nil {
		copied := *doc.Layout
		if page.Size != nil {
			copied.MediaWidthMM = size.WidthMM
			copied.MediaHeightMM = size.HeightMM
		}
		layout = &copied
	}
	t := &label.Template{
		SchemaVersion: 3,
		ID:            doc.ID,
		Name:          doc.Name,
		Version:       doc.Version,
		Size:          size,
		DPI:           dpi,
		Layout:        layout,
		Metadata:      doc.Metadata,
		Serial:        doc.Serial,
		Code:          doc.Code,
		Groups:        page.Groups,
		Elements:      page.Elements,
	}
	label.EnsureLayout(t)
	return t, nil
}

func safeBaseName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "label"
	}
	name = filepath.Base(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ', r == '.':
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "label"
	}
	return out
}

func pageSlug(name string, index int) string {
	base := safeBaseName(name)
	if base == "label" && strings.TrimSpace(name) == "" {
		base = fmt.Sprintf("page-%d", index+1)
	}
	return base
}

func exportMulti(_ js.Value, args []js.Value) any {
	if len(args) < 3 || args[0].Type() != js.TypeString {
		return failure(fmt.Errorf("exportMulti expects templateJSON, rowsJSON and format"))
	}
	doc, err := parseWasmDoc(args[0].String())
	if err != nil {
		return failure(err)
	}
	var rows []map[string]any
	if args[1].Type() == js.TypeString && args[1].String() != "" {
		if err := json.Unmarshal([]byte(args[1].String()), &rows); err != nil {
			return failure(fmt.Errorf("rows: %w", err))
		}
	}
	if len(rows) == 0 {
		return failure(fmt.Errorf("no records to export"))
	}
	format := strings.ToLower(strings.TrimSpace(args[2].String()))
	if format == "" {
		format = "pdf"
	}
	opts := exportMultiOptions{Order: "record"}
	if len(args) > 3 && args[3].Type() == js.TypeString && args[3].String() != "" {
		if err := json.Unmarshal([]byte(args[3].String()), &opts); err != nil {
			return failure(fmt.Errorf("options: %w", err))
		}
	}
	pageIndices := opts.PageIndices
	if len(pageIndices) == 0 {
		for i := range doc.Pages {
			pageIndices = append(pageIndices, i)
		}
	}
	for _, idx := range pageIndices {
		if idx < 0 || idx >= len(doc.Pages) {
			return failure(fmt.Errorf("page index out of range: %d", idx))
		}
	}
	templates := make([]*label.Template, len(doc.Pages))
	for i, page := range doc.Pages {
		t, err := wasmPageTemplate(doc, page)
		if err != nil {
			return failure(fmt.Errorf("page %d: %w", i+1, err))
		}
		templates[i] = t
	}
	var jobs []multiJob
	addJob := func(pageIndex, rowIndex int) {
		jobs = append(jobs, multiJob{
			pageIndex: pageIndex,
			rowIndex:  rowIndex,
			index:     opts.StartIndex + rowIndex,
			template:  templates[pageIndex],
			row:       rows[rowIndex],
		})
	}
	if strings.EqualFold(opts.Order, "page") {
		for _, pageIndex := range pageIndices {
			for rowIndex := range rows {
				addJob(pageIndex, rowIndex)
			}
		}
	} else {
		for rowIndex := range rows {
			for _, pageIndex := range pageIndices {
				addJob(pageIndex, rowIndex)
			}
		}
	}
	baseName := safeBaseName(opts.BaseName)
	if baseName == "label" && strings.TrimSpace(opts.BaseName) == "" {
		baseName = safeBaseName(doc.Name)
	}
	mime := map[string]string{
		"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg",
		"svg": "image/svg+xml", "pdf": "application/pdf", "zip": "application/zip",
	}
	if format == "pdf" {
		pages := make([]export.PDFTemplatePage, 0, len(jobs))
		for _, job := range jobs {
			pages = append(pages, export.PDFTemplatePage{Template: job.template, Data: job.row, Index: job.index})
		}
		raw, err := export.PDFPages(pages)
		if err != nil {
			return failure(err)
		}
		return success(map[string]any{
			"base64": base64.StdEncoding.EncodeToString(raw),
			"ext":    "pdf",
			"mime":   mime["pdf"],
			"count":  len(jobs),
		})
	}
	if format != "png" && format != "jpeg" && format != "jpg" && format != "svg" {
		return failure(fmt.Errorf("unsupported export format %q", format))
	}
	if len(jobs) == 1 {
		job := jobs[0]
		raw, ext, err := export.BytesAt(job.template, job.row, format, job.index)
		if err != nil {
			return failure(err)
		}
		return success(map[string]any{
			"base64": base64.StdEncoding.EncodeToString(raw),
			"ext":    ext,
			"mime":   mime[ext],
			"count":  1,
		})
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, job := range jobs {
		raw, outExt, err := export.BytesAt(job.template, job.row, format, job.index)
		if err != nil {
			_ = zw.Close()
			return failure(err)
		}
		name := fmt.Sprintf("%s-r%04d-p%02d-%s.%s", baseName, job.index+1, job.pageIndex+1,
			pageSlug(doc.Pages[job.pageIndex].Name, job.pageIndex), outExt)
		writer, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			return failure(err)
		}
		if _, err := writer.Write(raw); err != nil {
			_ = zw.Close()
			return failure(err)
		}
	}
	if err := zw.Close(); err != nil {
		return failure(err)
	}
	return success(map[string]any{
		"base64": base64.StdEncoding.EncodeToString(buf.Bytes()),
		"ext":    "zip",
		"mime":   mime["zip"],
		"count":  len(jobs),
	})
}

func applyFormats(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return failure(fmt.Errorf("applyFormats expects formatsJSON and rowsJSON"))
	}
	var formats map[string]formatdata.FieldFormat
	if err := json.Unmarshal([]byte(args[0].String()), &formats); err != nil {
		return failure(fmt.Errorf("formats: %w", err))
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(args[1].String()), &rows); err != nil {
		return failure(fmt.Errorf("rows: %w", err))
	}
	out, err := formatdata.Apply(rows, formats)
	if err != nil {
		return failure(err)
	}
	return success(map[string]any{"rows": out})
}

func parseArgs(args []js.Value) (*label.Template, map[string]any, int, error) {
	t, data, err := parseTemplateData(args)
	if err != nil {
		return nil, nil, 0, err
	}
	index := 0
	if len(args) > 2 && args[2].Type() == js.TypeNumber {
		index = args[2].Int()
	}
	return t, data, index, nil
}

func parseTemplate(args []js.Value) (*label.Template, error) {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return nil, fmt.Errorf("templateJSON is required")
	}
	var t label.Template
	if err := json.Unmarshal([]byte(args[0].String()), &t); err != nil {
		return nil, fmt.Errorf("template: %w", err)
	}
	if t.Size.WidthMM <= 0 || t.Size.HeightMM <= 0 {
		return nil, fmt.Errorf("template size must be positive")
	}
	label.EnsureLayout(&t)
	return &t, nil
}

func parseTemplateData(args []js.Value) (*label.Template, map[string]any, error) {
	t, err := parseTemplate(args)
	if err != nil {
		return nil, nil, err
	}
	data := map[string]any{}
	if len(args) > 1 && args[1].Type() == js.TypeString && args[1].String() != "" {
		if err := json.Unmarshal([]byte(args[1].String()), &data); err != nil {
			return nil, nil, fmt.Errorf("data: %w", err)
		}
	}
	return t, data, nil
}

func success(value map[string]any) string {
	value["ok"] = true
	return marshal(value)
}

func failure(err error) string {
	return marshal(map[string]any{"ok": false, "error": err.Error()})
}

func marshal(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return `{"ok":false,"error":"marshal failed"}`
	}
	return string(raw)
}
