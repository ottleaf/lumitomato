//go:build !windows

package app

func loadSystemFonts() []fontOption {
	out := make([]fontOption, len(defaultFontOptions))
	copy(out, defaultFontOptions)
	return out
}
