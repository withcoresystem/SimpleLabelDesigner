package export

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/withcoresystem/sld/pkg/label"
)

func TestExportTemplateWithSVGIcon(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l9 9-9 9-9-9 9-9Z"/><path d="M9 12l2 2 4-4"/></svg>`
	tpl := &label.Template{
		SchemaVersion: 2,
		Size:          label.Size{WidthMM: 60, HeightMM: 40},
		DPI:           203,
		Elements: []label.Element{{
			ID: "icon", Type: label.ElementImage, X: 10, Y: 5, W: 30, H: 30, Z: 1,
			Src: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)),
		}},
	}
	for _, format := range []string{"png", "jpeg", "svg", "pdf"} {
		raw, ext, err := BytesAt(tpl, map[string]any{}, format, 0)
		if err != nil {
			t.Fatalf("export %s: %v", format, err)
		}
		if len(raw) < 100 {
			t.Fatalf("export %s returned %d bytes (ext %s)", format, len(raw), ext)
		}
		if format == "svg" && !strings.Contains(string(raw), "data:image/svg+xml") {
			t.Fatalf("svg export did not preserve SVG icon source")
		}
	}
}
