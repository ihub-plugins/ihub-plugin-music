package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	kit "ihub-plugin-music/kit"
)

//go:embed locales/*.json
var localeFS embed.FS

var localeTexts = map[string]map[string]string{}

func init() {
	for _, name := range []string{"en", "zh-CN"} {
		data, err := localeFS.ReadFile("locales/" + name + ".json")
		if err != nil {
			continue
		}
		m := map[string]string{}
		if json.Unmarshal(data, &m) == nil {
			localeTexts[name] = m
		}
	}
}

func pickLocale(locale string) string {
	l := strings.TrimSpace(locale)
	if l == "" {
		l = kit.ConfiguredLocale()
	}
	if strings.HasPrefix(strings.ToLower(l), "zh") {
		return "zh-CN"
	}
	return "en"
}

func t(locale, key string, vars ...any) string {
	loc := pickLocale(locale)
	s := localeTexts[loc][key]
	if s == "" {
		s = localeTexts["en"][key]
	}
	if s == "" {
		return key
	}
	for i := 0; i+1 < len(vars); i += 2 {
		s = strings.ReplaceAll(s, fmt.Sprint("{", vars[i], "}"), fmt.Sprint(vars[i+1]))
	}
	return s
}
