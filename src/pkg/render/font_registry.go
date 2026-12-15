package render

import (
	"fmt"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

var (
	runtimeFontMu  sync.RWMutex
	runtimeFontMap = map[string]*opentype.Font{}
)

// RegisterFont registers a font for runtime rendering. It is used by the WASM
// build, where fonts are loaded from the PWA/CDN or the Local Font Access API
// instead of being embedded in the binary.
//
// style is one of: regular, bold, italic, boldItalic (case-insensitive).
func RegisterFont(family, style string, data []byte) error {
	family = strings.TrimSpace(family)
	if family == "" {
		family = "Noto Sans"
	}
	bold, italic, err := parseFontStyle(style)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("font data is empty")
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		return fmt.Errorf("parse font %s/%s: %w", family, style, err)
	}
	runtimeFontMu.Lock()
	runtimeFontMap[fontKey(family, bold, italic)] = parsed
	runtimeFontMu.Unlock()

	// Drop cached faces so the next render uses the newly registered data.
	faceMu.Lock()
	faceCache = map[string]font.Face{}
	faceOrder = nil
	faceMu.Unlock()
	return nil
}

// runtimeFont returns a registered font, preferring the exact style and then
// the regular face of the same family.
func runtimeFont(family string, bold, italic bool) *opentype.Font {
	family = strings.TrimSpace(family)
	if family == "" {
		family = "Noto Sans"
	}
	runtimeFontMu.RLock()
	defer runtimeFontMu.RUnlock()
	if font := runtimeFontMap[fontKey(family, bold, italic)]; font != nil {
		return font
	}
	if bold || italic {
		return runtimeFontMap[fontKey(family, false, false)]
	}
	return nil
}

func runtimeFontFamilies() []string {
	runtimeFontMu.RLock()
	defer runtimeFontMu.RUnlock()
	seen := map[string]bool{}
	out := make([]string, 0, len(runtimeFontMap))
	for key := range runtimeFontMap {
		family := strings.SplitN(key, "|", 2)[0]
		if family == "" || seen[family] {
			continue
		}
		seen[family] = true
		out = append(out, family)
	}
	return out
}

func fontKey(family string, bold, italic bool) string {
	return strings.ToLower(strings.TrimSpace(family)) + "|" + fmt.Sprintf("%t|%t", bold, italic)
}

func parseFontStyle(style string) (bold, italic bool, err error) {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(style), "-", "")) {
	case "", "regular", "normal":
		return false, false, nil
	case "bold":
		return true, false, nil
	case "italic", "oblique":
		return false, true, nil
	case "bolditalic", "boldoblique", "italicbold":
		return true, true, nil
	default:
		return false, false, fmt.Errorf("unsupported font style %q", style)
	}
}
