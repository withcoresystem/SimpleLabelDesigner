package render

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"

	"github.com/fogleman/gg"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"github.com/withcoresystem/sld/pkg/label"
)

// drawImage draws an image element, scaling it to the element bounds according
// to Style.ImageFit (contain by default).
func drawImage(dc *gg.Context, el label.Element, x, y, w, h float64) error {
	src := strings.TrimSpace(el.Src)
	if src == "" {
		return fmt.Errorf("image source is empty")
	}
	targetPx := int(math.Ceil(math.Max(w, h)))
	if targetPx < 64 {
		targetPx = 64
	}
	if targetPx > 2048 {
		targetPx = 2048
	}
	img, err := decodeImageSource(src, targetPx)
	if err != nil {
		return err
	}
	bounds := img.Bounds()
	srcW := float64(bounds.Dx())
	srcH := float64(bounds.Dy())
	if srcW <= 0 || srcH <= 0 {
		return fmt.Errorf("image has no pixels")
	}

	fit := strings.ToLower(strings.TrimSpace(el.Style.ImageFit))
	if fit == "" {
		fit = "contain"
	}

	scaleX, scaleY := w/srcW, h/srcH
	switch fit {
	case "stretch", "fill":
		// Keep independent X/Y scales.
	case "cover":
		scale := math.Max(scaleX, scaleY)
		scaleX, scaleY = scale, scale
	default: // contain
		scale := math.Min(scaleX, scaleY)
		scaleX, scaleY = scale, scale
	}

	drawW := srcW * scaleX
	drawH := srcH * scaleY
	drawX := x + (w-drawW)/2
	drawY := y + (h-drawH)/2

	dc.Push()
	dc.DrawRectangle(x, y, w, h)
	dc.Clip()
	dc.Translate(drawX, drawY)
	dc.Scale(scaleX, scaleY)
	dc.DrawImage(img, 0, 0)
	dc.Pop()
	// gg.Pop keeps the clip mask, so clear it explicitly before drawing the
	// next element.
	dc.ResetClip()
	return nil
}

func decodeImageSource(src string, targetPx int) (image.Image, error) {
	var raw []byte
	isDataURL := strings.HasPrefix(strings.ToLower(src), "data:")
	if isDataURL {
		comma := strings.IndexByte(src, ',')
		if comma < 0 {
			return nil, fmt.Errorf("invalid data URL")
		}
		meta := src[:comma]
		payload := src[comma+1:]
		var err error
		if strings.Contains(strings.ToLower(meta), ";base64") {
			raw, err = base64.StdEncoding.DecodeString(payload)
		} else {
			raw, err = []byte(payload), nil
		}
		if err != nil {
			return nil, fmt.Errorf("decode data URL: %w", err)
		}
	} else {
		var err error
		raw, err = os.ReadFile(src)
		if err != nil {
			return nil, fmt.Errorf("open image: %w", err)
		}
	}
	if isSVGImage(src, raw) {
		return rasterizeSVGImage(raw, targetPx)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return img, nil
}

func isSVGImage(src string, raw []byte) bool {
	lower := strings.ToLower(src)
	if strings.Contains(lower, "image/svg+xml") || strings.HasSuffix(strings.ToLower(strings.TrimSpace(src)), ".svg") {
		return true
	}
	head := raw
	if len(head) > 2048 {
		head = head[:2048]
	}
	return bytes.Contains(bytes.ToLower(head), []byte("<svg"))
}

// rasterizeSVGImage renders outlined SVG images (icons/logos) at the output
// pixel size so PNG/PDF rendering keeps working for SVG image elements.
func rasterizeSVGImage(raw []byte, targetPx int) (image.Image, error) {
	// Tabler-style icons use currentColor; resolve it to the ink color used by
	// label images before handing the document to oksvg.
	normalized := bytes.ReplaceAll(raw, []byte("currentColor"), []byte("#111827"))
	icon, err := oksvg.ReadIconStream(bytes.NewReader(normalized), oksvg.WarnErrorMode)
	if err != nil {
		return nil, fmt.Errorf("parse svg: %w", err)
	}
	vb := icon.ViewBox
	if vb.W <= 0 || vb.H <= 0 {
		return nil, fmt.Errorf("svg has no viewBox or size")
	}
	scale := float64(targetPx) / math.Max(vb.W, vb.H)
	w := int(math.Round(vb.W * scale))
	h := int(math.Round(vb.H * scale))
	if w < 1 || h < 1 {
		return nil, fmt.Errorf("svg is too small")
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	scanner := rasterx.NewScannerGV(w, h, rgba, rgba.Bounds())
	raster := rasterx.NewDasher(w, h, scanner)
	icon.SetTarget(0, 0, float64(w), float64(h))
	icon.Draw(raster, 1.0)
	return rgba, nil
}
