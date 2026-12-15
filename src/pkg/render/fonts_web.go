//go:build sld_web

package render

// loadFonts is a no-op in the web build. Fonts must be registered through
// RegisterFont before rendering; this keeps the WASM payload free of embedded
// font files and lets the PWA load/cache fonts separately.
func loadFonts() error {
	return nil
}
