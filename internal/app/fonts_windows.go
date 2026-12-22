//go:build windows

package app

import "golang.org/x/sys/windows/registry"

const windowsFontsRegPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`

func loadSystemFonts() []fontOption {
	var names []string
	roots := []registry.Key{
		registry.LOCAL_MACHINE,
		registry.CURRENT_USER,
	}
	for _, root := range roots {
		k, err := registry.OpenKey(root, windowsFontsRegPath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		vals, err := k.ReadValueNames(-1)
		_ = k.Close()
		if err != nil {
			continue
		}
		names = append(names, vals...)
	}
	return buildFontOptions(names)
}
