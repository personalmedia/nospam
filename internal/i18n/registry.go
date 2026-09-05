// Package i18n holds the message catalogs and locale resolution for every
// user-facing string of NOSPAM.PM (CLI and web UI).
//
// Adding a language: copy locales/en.json to locales/<code>.json, translate
// it, and append a Language to Supported. The catalog tests enforce that every
// locale carries exactly the same keys as English.
package i18n

import (
	"strings"

	"golang.org/x/text/language"
)

// Language describes one supported UI language.
type Language struct {
	Code   string       // short code used in config, cookie and URLs ("fr")
	Tag    language.Tag // BCP 47 tag used for matching and plural rules
	Native string       // name in the language itself, shown in switchers
}

// Supported lists the UI languages in display order. The first entry is the
// default and the fallback for every missing translation.
var Supported = []Language{
	{Code: "en", Tag: language.English, Native: "English"},
	{Code: "fr", Tag: language.French, Native: "Français"},
}

// Default is the fallback language code.
const Default = "en"

// Normalize reduces a locale string ("fr-FR", "fr_FR.UTF-8", "FR") to a
// supported code. It returns "" when the language is not supported.
func Normalize(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if i := strings.IndexAny(code, "_-."); i >= 0 {
		code = code[:i]
	}
	for _, l := range Supported {
		if l.Code == code {
			return code
		}
	}
	return ""
}

// IsSupported reports whether code is one of the supported languages.
func IsSupported(code string) bool { return Normalize(code) != "" }

// Codes returns the supported language codes in display order.
func Codes() []string {
	out := make([]string, len(Supported))
	for i, l := range Supported {
		out[i] = l.Code
	}
	return out
}

func supportedTags() []language.Tag {
	tags := make([]language.Tag, len(Supported))
	for i, l := range Supported {
		tags[i] = l.Tag
	}
	return tags
}
