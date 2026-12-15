//go:build js && wasm

// SPDX-License-Identifier: GPL-3.0-or-later

// SLD WASM core prototype.
//
// The module exposes a small JSON bridge over the shared SLD render/export
// packages. It is intentionally narrow: the browser owns UI and storage, Go
// owns the same label resolution/render/export paths as the desktop app.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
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
