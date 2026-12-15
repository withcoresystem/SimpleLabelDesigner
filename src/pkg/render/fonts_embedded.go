//go:build !sld_web

package render

import (
	"embed"

	"golang.org/x/image/font/opentype"
)

//go:embed assets/fonts/NotoSans-Regular.ttf assets/fonts/NotoSans-Bold.ttf assets/fonts/NotoSans-Italic.ttf assets/fonts/NotoSans-BoldItalic.ttf assets/fonts/NotoSansKR-Regular.otf assets/fonts/NotoSansKR-Bold.otf
var fontFS embed.FS

func loadFonts() error {
	fontOnce.Do(func() {
		regularTTF, fontErr = parseFont("assets/fonts/NotoSans-Regular.ttf")
		if fontErr != nil {
			return
		}
		boldTTF, fontErr = parseFont("assets/fonts/NotoSans-Bold.ttf")
		if fontErr != nil {
			return
		}
		italicTTF, fontErr = parseFont("assets/fonts/NotoSans-Italic.ttf")
		if fontErr != nil {
			return
		}
		boldItalicTTF, fontErr = parseFont("assets/fonts/NotoSans-BoldItalic.ttf")
		if fontErr != nil {
			return
		}
		cjkRegularTTF, fontErr = parseFont("assets/fonts/NotoSansKR-Regular.otf")
		if fontErr != nil {
			return
		}
		cjkBoldTTF, fontErr = parseFont("assets/fonts/NotoSansKR-Bold.otf")
	})
	return fontErr
}

func parseFont(path string) (*opentype.Font, error) {
	data, err := fontFS.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return opentype.Parse(data)
}
