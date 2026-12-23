// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestResolveText(t *testing.T) {
	got := resolveText("Hi {{customer}} / {{ order_no }} / {{missing}}", map[string]any{
		"customer": "C-ALPHA",
		"order_no": "ORD-1001",
	})
	if got != "Hi C-ALPHA / ORD-1001 / " {
		t.Fatalf("resolveText = %q", got)
	}
}

func TestRenderZPL(t *testing.T) {
	tpl := template{
		Name: "Demo",
		DPI:  203,
		Size: size{WidthMM: 100, HeightMM: 50},
		Elements: []element{
			{ID: "customer", Type: "text", Text: "{{customer}}", X: 4, Y: 4, W: 90, H: 10},
		},
	}
	got, err := renderZPL(tpl, map[string]any{"customer": "C-ALPHA"}, 1, 15, 4)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, want := range []string{"^XA", "^PW799", "^LL400", "^FDC-ALPHA^FS", "^XZ"} {
		if !strings.Contains(text, want) {
			t.Fatalf("ZPL missing %q:\n%s", want, text)
		}
	}
}

func TestRenderZPLSanitizesCommands(t *testing.T) {
	tpl := template{
		DPI:  203,
		Size: size{WidthMM: 50, HeightMM: 25},
		Elements: []element{
			{ID: "x", Type: "text", Text: "a^b~c\\d", X: 1, Y: 1, W: 10, H: 5},
		},
	}
	got, err := renderZPL(tpl, nil, 1, 15, 4)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte("a^b")) || bytes.Contains(got, []byte("~c")) {
		t.Fatalf("unsafe ZPL remained:\n%s", got)
	}
}

func TestNormalizeAddress(t *testing.T) {
	if got := normalizeAddress("192.0.2.10"); got != "192.0.2.10:9100" {
		t.Fatalf("normalizeAddress = %q", got)
	}
	if got := normalizeAddress("tcp://192.0.2.10:9200"); got != "192.0.2.10:9200" {
		t.Fatalf("normalizeAddress = %q", got)
	}
}

func TestRenderZPLUsesMediaSensor(t *testing.T) {
	tpl := template{DPI: 203, Size: size{WidthMM: 100, HeightMM: 150}}
	got := renderZPLWithMedia(tpl, nil, 1, 15, 4, "gap", 2)
	if !bytes.Contains(got, []byte("^MNY")) {
		t.Fatalf("gap media command missing:\n%s", got)
	}
	continuous := renderZPLWithMedia(tpl, nil, 1, 15, 4, "continuous", 0)
	if !bytes.Contains(continuous, []byte("^MNN")) {
		t.Fatalf("continuous media command missing:\n%s", continuous)
	}
}

func TestRenderTSPL(t *testing.T) {
	tpl := template{
		DPI:  203,
		Size: size{WidthMM: 100, HeightMM: 150},
		Elements: []element{
			{ID: "x", Type: "text", Text: "Hi \"{{customer}}\"", X: 4, Y: 6, H: 8, Style: struct {
				FontSizePt float64 `json:"fontSizePt"`
				Bold       bool    `json:"bold"`
				Align      string  `json:"align"`
				Color      string  `json:"color"`
			}{FontSizePt: 10}},
		},
	}
	got := renderTSPL(tpl, map[string]any{"customer": "C-ALPHA"}, 2, 15, 4, "gap", 2)
	text := string(got)
	for _, want := range []string{"SIZE 100.00 mm,150.00 mm", "GAP 2.00 mm,0 mm", "DENSITY 7", "SPEED 4", "TEXT ", "PRINT 2,1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("TSPL missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, `"C-ALPHA"`) {
		t.Fatalf("quotes were not sanitized:\n%s", text)
	}
}

func TestLoadPrintersSeedsAndNormalizes(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/printers.json"
	list, err := loadPrinters(path, dir+"/jobs")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("seed printers = %d", len(list))
	}
	if !list[0].Default {
		t.Fatal("first seed printer should be default")
	}
	item := printer{Name: "File", Protocol: "file", Address: "/tmp/sld-jobs", DPI: 9999, WidthMM: 0, HeightMM: 0, Darkness: 99, Speed: 0}
	normalizePrinter(&item, dir+"/jobs")
	if item.DPI != 203 || item.WidthMM <= 0 || item.HeightMM <= 0 || item.Darkness != 30 || item.Speed != 1 {
		t.Fatalf("normalizePrinter = %#v", item)
	}
	if !strings.HasPrefix(item.Address, "file:") {
		t.Fatalf("file address not normalized: %q", item.Address)
	}
}

func TestOriginAllowedPrivateAndConfigured(t *testing.T) {
	s := &server{allowedOrigins: map[string]bool{"https://labeldesign.coresystem.vn": true}}
	for _, origin := range []string{
		"https://labeldesign.coresystem.vn",
		"https://192.168.80.160:8443",
		"http://192.168.80.160:8080",
		"http://10.1.2.3:8080",
		"http://172.16.5.4:8080",
		"http://localhost:5173",
		"http://127.0.0.1:8080",
		"http://preview.local:8080",
	} {
		if !s.originAllowed(origin) {
			t.Errorf("origin %q should be allowed", origin)
		}
	}
	for _, origin := range []string{"https://evil.example", "https://8.8.8.8", "null", ""} {
		if s.originAllowed(origin) {
			t.Errorf("origin %q should be rejected", origin)
		}
	}
}
