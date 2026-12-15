package render

import (
	"fmt"
	"strings"

	"golang.org/x/image/font/opentype"
)

// EmbeddedFontForText returns the font that would be used to render text with
// the given family/style. It prefers a runtime-registered web font, then an
// embedded Noto font, so vector exporters do not depend on fonts installed on
// the host.
func EmbeddedFontForText(family string, bold, italic bool, text string) (*opentype.Font, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}
	family = strings.TrimSpace(family)
	if f := runtimeFont(family, bold, italic); f != nil {
		return f, nil
	}
	if containsCJK(text) && !isCJKFamily(family) {
		if f := runtimeFont("Noto Sans KR", bold, false); f != nil {
			return f, nil
		}
		if bold && cjkBoldTTF != nil {
			return cjkBoldTTF, nil
		}
		if cjkRegularTTF != nil {
			return cjkRegularTTF, nil
		}
		return nil, fmt.Errorf("CJK font is not registered")
	}
	if strings.EqualFold(family, "Noto Sans KR") {
		if bold && cjkBoldTTF != nil {
			return cjkBoldTTF, nil
		}
		if cjkRegularTTF != nil {
			return cjkRegularTTF, nil
		}
		return nil, fmt.Errorf("font %q is not registered", family)
	}
	if family != "" && !strings.EqualFold(family, "Noto Sans") {
		if path := systemFontFile(family, bold, italic); path != "" {
			if f, err := loadSystemFont(path); err == nil {
				return f, nil
			}
		}
	}
	var f *opentype.Font
	switch {
	case bold && italic:
		f = boldItalicTTF
	case bold:
		f = boldTTF
	case italic:
		f = italicTTF
	default:
		f = regularTTF
	}
	if f == nil {
		f = runtimeFont("Noto Sans", bold, italic)
	}
	if f == nil {
		return nil, fmt.Errorf("font %q (bold=%t italic=%t) is not registered", family, bold, italic)
	}
	return f, nil
}
