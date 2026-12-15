package render

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

type systemFont struct {
	Regular    string
	Bold       string
	Italic     string
	BoldItalic string
}

var (
	fontCatalogOnce sync.Once
	fontCatalog     map[string]systemFont
	fontFamilies    []string
	systemFontCache = map[string]*opentype.Font{}
	systemFontOrder []string
	systemFontMu    sync.Mutex
)

const systemFontCacheMax = 12

// ListFonts returns the embedded font plus families installed on the system.
// Duplicate family names are removed; Noto Sans is always first.
func ListFonts() []string {
	scanSystemFonts()
	out := make([]string, 0, len(fontFamilies)+1)
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, name)
	}
	add("Noto Sans")
	for _, family := range fontFamilies {
		add(family)
	}
	for _, family := range runtimeFontFamilies() {
		add(family)
	}
	return out
}

func systemFontFile(family string, bold, italic bool) string {
	scanSystemFonts()
	entry, ok := fontCatalog[strings.ToLower(strings.TrimSpace(family))]
	if !ok {
		return ""
	}
	switch {
	case bold && italic && entry.BoldItalic != "":
		return entry.BoldItalic
	case bold && entry.Bold != "":
		return entry.Bold
	case italic && entry.Italic != "":
		return entry.Italic
	default:
		return entry.Regular
	}
}

func loadSystemFont(path string) (*opentype.Font, error) {
	systemFontMu.Lock()
	defer systemFontMu.Unlock()
	if f, ok := systemFontCache[path]; ok {
		return f, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := parseFontData(data, path)
	if err != nil {
		return nil, err
	}
	if len(systemFontOrder) >= systemFontCacheMax {
		oldest := systemFontOrder[0]
		systemFontOrder = systemFontOrder[1:]
		delete(systemFontCache, oldest)
	}
	systemFontCache[path] = f
	systemFontOrder = append(systemFontOrder, path)
	return f, nil
}

func scanSystemFonts() {
	fontCatalogOnce.Do(func() {
		fontCatalog = map[string]systemFont{}
		seen := map[string]bool{}
		for _, dir := range fontDirs() {
			if seen[dir] {
				continue
			}
			seen[dir] = true
			_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				switch strings.ToLower(filepath.Ext(path)) {
				case ".ttf", ".otf", ".ttc", ".otc":
				default:
					return nil
				}
				family, bold, italic, ok := fontFamily(path)
				if !ok || family == "" {
					return nil
				}
				key := strings.ToLower(family)
				entry := fontCatalog[key]
				switch {
				case bold && italic:
					if entry.BoldItalic == "" {
						entry.BoldItalic = path
					}
				case bold:
					if entry.Bold == "" {
						entry.Bold = path
					}
				case italic:
					if entry.Italic == "" {
						entry.Italic = path
					}
				default:
					if entry.Regular == "" {
						entry.Regular = path
					}
				}
				if entry.Regular == "" {
					entry.Regular = path
				}
				fontCatalog[key] = entry
				return nil
			})
		}
		for family := range fontCatalog {
			// Preserve original casing from the first file that provided it.
			fontFamilies = append(fontFamilies, family)
		}
		// The catalog is keyed lowercase; recover display names by reading files.
		fontFamilies = fontFamilies[:0]
		for key := range fontCatalog {
			fontFamilies = append(fontFamilies, displayFontName(key, fontCatalog[key]))
		}
		sort.Strings(fontFamilies)
	})
}

func displayFontName(lower string, entry systemFont) string {
	for _, path := range []string{entry.Regular, entry.Bold, entry.Italic, entry.BoldItalic} {
		if path == "" {
			continue
		}
		if family, _, _, ok := fontFamily(path); ok && family != "" {
			return family
		}
	}
	return lower
}

func fontDirs() []string {
	switch runtime.GOOS {
	case "windows":
		dirs := []string{`C:\Windows\Fonts`}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "Microsoft", "Windows", "Fonts"))
		}
		return dirs
	case "darwin":
		home, _ := os.UserHomeDir()
		return []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library", "Fonts")}
	default:
		home, _ := os.UserHomeDir()
		return []string{
			"/usr/share/fonts",
			"/usr/local/share/fonts",
			filepath.Join(home, ".local", "share", "fonts"),
			filepath.Join(home, ".fonts"),
		}
	}
}

func parseFontData(data []byte, path string) (*opentype.Font, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ttc", ".otc":
		collection, err := opentype.ParseCollection(data)
		if err != nil {
			return nil, err
		}
		if collection.NumFonts() == 0 {
			return nil, sfnt.ErrNotFound
		}
		return collection.Font(0)
	default:
		return opentype.Parse(data)
	}
}

func fontFamily(path string) (family string, bold, italic, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false, false, false
	}
	f, err := parseFontData(data, path)
	if err != nil {
		return "", false, false, false
	}
	var buf sfnt.Buffer
	fam, err := f.Name(&buf, sfnt.NameIDFamily)
	if err != nil || strings.TrimSpace(fam) == "" {
		return "", false, false, false
	}
	sub, _ := f.Name(&buf, sfnt.NameIDSubfamily)
	sub = strings.ToLower(sub)
	return strings.TrimSpace(fam), strings.Contains(sub, "bold"), strings.Contains(sub, "italic") || strings.Contains(sub, "oblique"), true
}
