package main

import "strings"

// The interface language is chosen in Settings and applied at startup. Every
// user-visible string goes through L(zh, en), with English as the default.
type langCode string

const (
	langEN langCode = "en"
	langZH langCode = "zh"
)

var appLang = langEN

func normalizeLang(s string) langCode {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "zh" || v == "zh-cn" || strings.Contains(s, "中") {
		return langZH
	}
	return langEN
}

func isZH() bool { return appLang == langZH }

// L returns the Chinese text when the interface is Chinese, English otherwise.
func L(zh, en string) string {
	if appLang == langZH {
		return zh
	}
	return en
}

func languageLabel(c langCode) string {
	if c == langZH {
		return "中文（简体）"
	}
	return "English"
}

// localizeSecondsText re-renders a persisted duration such as "3 秒" in the
// active language, leaving custom or invalid text untouched.
func localizeSecondsText(s string) string {
	if v, err := parseSecondsText(s); err == nil {
		return formatSeconds(v)
	}
	return s
}
