package render

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"testing"

	"github.com/withcoresystem/sld/pkg/label"
)

func TestRenderSVGImageElement(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l9 9-9 9-9-9 9-9Z"/><path d="M9 12l2 2 4-4"/></svg>`
	tpl := &label.Template{
		SchemaVersion: 2,
		Size:          label.Size{WidthMM: 40, HeightMM: 40},
		DPI:           300,
		Elements: []label.Element{{
			ID: "icon", Type: label.ElementImage, X: 5, Y: 5, W: 30, H: 30, Z: 1,
			Src: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)),
		}},
	}
	res, err := RenderPNG(tpl, Options{})
	if err != nil {
		t.Fatalf("RenderPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	dark := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r < 0x4000 && g < 0x4000 && bl < 0x4000 {
				dark++
			}
		}
	}
	if dark < 50 {
		t.Fatalf("SVG icon rendered no dark pixels: %d", dark)
	}
}
