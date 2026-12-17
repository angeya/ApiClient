package utils

import (
	"strings"

	"ApiClient/internal/models"
)

// DefaultUserAgent 是内置的浏览器 User-Agent。
// 用户未在任何层级显式配置 User-Agent 时使用它，避免暴露 Go 默认指纹被 WAF 拦截。
const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// MergeHeaders merges headers from global, directory and request levels.
// Later levels override earlier ones for the same key (case-insensitive).
// disabledInheritedKeys can be used to explicitly remove inherited headers
// (from global or directory) for the current request.
func MergeHeaders(global, dir, req []models.Header, disabledInheritedKeys []string) []models.Header {
	disabled := make(map[string]bool, len(disabledInheritedKeys))
	for _, k := range disabledInheritedKeys {
		disabled[key(k)] = true
	}
	// 内置 UA 作为最低优先级的全局头；用户可显式覆盖，也可通过禁用继承键移除。
	m := map[string]models.Header{
		key("User-Agent"): {Key: "User-Agent", Value: DefaultUserAgent, Enabled: true},
	}
	if disabled[key("User-Agent")] {
		delete(m, key("User-Agent"))
	}
	for _, h := range global {
		if !h.Enabled || disabled[key(h.Key)] {
			continue
		}
		m[key(h.Key)] = h
	}
	for _, h := range dir {
		if !h.Enabled || disabled[key(h.Key)] {
			continue
		}
		m[key(h.Key)] = h
	}
	for _, h := range req {
		if !h.Enabled {
			continue
		}
		m[key(h.Key)] = h
	}
	out := make([]models.Header, 0, len(m))
	for _, h := range m {
		out = append(out, h)
	}
	return out
}

func key(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
