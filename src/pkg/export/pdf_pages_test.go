package export

import (
	"bytes"
	"testing"

	"github.com/withcoresystem/sld/pkg/label"
)

func TestPDFPagesMixedSizes(t *testing.T) {
	page1 := &label.Template{
		SchemaVersion: 2, Size: label.Size{WidthMM: 60, HeightMM: 40}, DPI: 203,
		Elements: []label.Element{{ID: "t1", Type: label.ElementText, X: 2, Y: 2, W: 40, H: 8, Z: 1, Text: "Page one", Style: label.Style{FontSizePt: 10}}},
	}
	page2 := &label.Template{
		SchemaVersion: 2, Size: label.Size{WidthMM: 100, HeightMM: 80}, DPI: 203,
		Elements: []label.Element{{ID: "t2", Type: label.ElementText, X: 3, Y: 3, W: 50, H: 10, Z: 1, Text: "Page two", Style: label.Style{FontSizePt: 12}}},
	}
	out, err := PDFPages([]PDFTemplatePage{
		{Template: page1, Data: map[string]any{}},
		{Template: page2, Data: map[string]any{}},
	})
	if err != nil {
		t.Fatalf("PDFPages: %v", err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatalf("missing PDF header")
	}
	if bytes.Count(out, []byte("/Type /Page")) < 2 && bytes.Count(out, []byte("/Type/Page")) < 2 {
		t.Fatalf("expected 2 pages in PDF, got %d bytes", len(out))
	}
}
