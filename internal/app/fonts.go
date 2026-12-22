package app

import (
	"sort"
	"strings"
)

type fontOption struct {
	Label  string
	Family string
}

var commonFontLabels = map[string]string{
	"microsoft yahei ui": "微软雅黑 UI",
	"microsoft yahei":    "微软雅黑",
	"simhei":             "黑体",
	"simsun":             "宋体",
	"nsimsun":            "新宋体",
	"kaiti":              "楷体",
	"fangsong":           "仿宋",
	"dengxian":           "等线",
	"youyuan":            "幼圆",
	"lisu":               "隶书",
	"pingfang sc":        "苹方-简",
	"source han sans sc": "思源黑体",
	"segoe ui":           "Segoe UI",
}

var pinnedFontOrder = []string{
	"microsoft yahei ui",
	"microsoft yahei",
	"simhei",
	"simsun",
	"kaiti",
	"fangsong",
	"dengxian",
	"segoe ui",
}

var defaultFontOptions = []fontOption{
	{Label: "微软雅黑 UI", Family: "Microsoft YaHei UI"},
	{Label: "微软雅黑", Family: "Microsoft YaHei"},
	{Label: "黑体", Family: "SimHei"},
	{Label: "宋体", Family: "SimSun"},
	{Label: "楷体", Family: "KaiTi"},
	{Label: "仿宋", Family: "FangSong"},
	{Label: "Segoe UI", Family: "Segoe UI"},
}

// cleanRegistryFontName strips format suffixes like " (TrueType)" and splits TTC multi-font entries.
func cleanRegistryFontName(raw string) []string {
	name := strings.TrimSpace(raw)
	if name == "" {
		return nil
	}
	if idx := strings.LastIndex(name, " ("); idx > 0 && strings.HasSuffix(name, ")") {
		suffix := strings.ToLower(name[idx+2 : len(name)-1])
		switch suffix {
		case "truetype", "opentype", "all res", "vga res", "120 dpi", "96 dpi":
			name = strings.TrimSpace(name[:idx])
		}
	}
	parts := strings.Split(name, " & ")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "@") {
			continue
		}
		out = append(out, p)
	}
	return out
}

// buildFontOptions deduplicates, labels common CJK fonts, pins them first, and sorts the rest.
func buildFontOptions(rawNames []string) []fontOption {
	seen := make(map[string]string, len(rawNames)) // lower -> original family name
	for _, raw := range rawNames {
		for _, fam := range cleanRegistryFontName(raw) {
			low := strings.ToLower(fam)
			if _, exists := seen[low]; !exists {
				seen[low] = fam
			}
		}
	}
	if len(seen) == 0 {
		out := make([]fontOption, len(defaultFontOptions))
		copy(out, defaultFontOptions)
		return out
	}

	pinnedUsed := make(map[string]bool, len(pinnedFontOrder))
	result := make([]fontOption, 0, len(seen))

	for _, key := range pinnedFontOrder {
		if fam, ok := seen[key]; ok {
			label := fam
			if zh, hasZh := commonFontLabels[key]; hasZh {
				label = zh
			}
			result = append(result, fontOption{Label: label, Family: fam})
			pinnedUsed[key] = true
		}
	}

	rest := make([]fontOption, 0, len(seen)-len(result))
	for key, fam := range seen {
		if pinnedUsed[key] {
			continue
		}
		label := fam
		if zh, hasZh := commonFontLabels[key]; hasZh {
			label = zh
		}
		rest = append(rest, fontOption{Label: label, Family: fam})
	}
	sort.Slice(rest, func(i, j int) bool {
		return strings.ToLower(rest[i].Label) < strings.ToLower(rest[j].Label)
	})

	return append(result, rest...)
}
