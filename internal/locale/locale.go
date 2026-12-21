// Package locale keeps the presentation language independent of the storefront.
package locale

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

var en atomic.Bool

func Set(choice string) {
	switch choice {
	case "zh":
		en.Store(false)
	case "en":
		en.Store(true)
	default:
		en.Store(!systemChinese())
	}
}
func English() bool { return en.Load() }
func Catalog() string {
	if English() {
		return "en-US"
	}
	return "zh-Hans-CN"
}

// Match formatted prompts only after the raw source template has been
// expanded. Captured titles and file paths are inserted verbatim.
type prompt struct {
	re     *regexp.Regexp
	format string
}

var templates = sync.OnceValue(func() []prompt {
	fields := regexp.MustCompile("%[+0-9.]*[gdfsXw]")
	var q []prompt
	for k, v := range english {
		if !fields.MatchString(k) {
			continue
		}
		parts := fields.Split(k, -1)
		args := fields.FindAllString(k, -1)
		pat := "^"
		for i, part := range parts {
			pat += regexp.QuoteMeta(strings.ReplaceAll(part, "%%", "%"))
			if i < len(args) {
				switch args[i] {
				case "%d":
					pat += "([0-9]+)"
				case "%g", "%+.1f", "%.0f":
					pat += "([+-]?[0-9]+(?:[.][0-9]+)?)"
				default:
					pat += "(.*?)"
				}
			}
		}
		j := 0
		replacement := fields.ReplaceAllStringFunc(v, func(_ string) string { j++; return "${" + string(rune('0'+j)) + "}" })
		q = append(q, prompt{regexp.MustCompile(pat + "$"), strings.ReplaceAll(replacement, "%%", "%")})
	}
	sort.Slice(q, func(i, j int) bool { return len(q[i].re.String()) > len(q[j].re.String()) })
	return q
})
var parts = sync.OnceValue(func() *strings.Replacer {
	var keys, pairs []string
	for k := range english {
		if !strings.Contains(k, "%") && utf8.RuneCountInString(k) > 1 {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		pairs = append(pairs, k, english[k])
	}
	return strings.NewReplacer(pairs...)
})

func Text(s string) string {
	if !English() || s == "" {
		return s
	}
	if v, ok := english[s]; ok {
		return v
	}
	if strings.IndexFunc(s, func(r rune) bool { return r >= 0x3400 && r <= 0x9fff }) < 0 {
		return s
	}
	// A stored download summary contains another formatted status, unlike
	// song names and paths, which must be substituted verbatim.
	if strings.HasPrefix(s, "已保存 ") {
		if count, detail, ok := strings.Cut(s, " · "); ok {
			return Text(count) + " · " + Text(detail)
		}
	}
	if count, reason, ok := strings.Cut(s, " 首，其余未完成。"); ok && strings.HasPrefix(count, "已提交 ") {
		return strings.TrimPrefix(count, "已提交 ") + " submitted. Remaining items failed. " + Text(reason)
	}
	if strings.HasPrefix(s, "资料库连接失败，") {
		return english["资料库连接失败，"] + Text(strings.TrimPrefix(s, "资料库连接失败，"))
	}
	for _, p := range templates() {
		if p.re.MatchString(s) {
			return p.re.ReplaceAllString(s, p.format)
		}
	}
	if strings.HasPrefix(s, "创建私人歌单「") {
		return "Create private playlist “" + strings.TrimSuffix(strings.TrimPrefix(s, "创建私人歌单「"), "」") + "”"
	}
	if strings.Contains(s, " · ") {
		pieces := strings.Split(s, " · ")
		for i, str := range pieces {
			pieces[i] = Text(strings.TrimSpace(str))
		}
		return strings.Join(pieces, " · ")
	}
	translated := parts().Replace(s)
	// Avoid returning hybrid words for unknown storefront copy.
	if strings.IndexFunc(translated, func(r rune) bool { return r >= 0x3400 && r <= 0x9fff }) >= 0 {
		return s
	}
	return translated
}
