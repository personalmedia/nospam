package i18n

import (
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
)

// Loc translates messages for one language. It is safe for concurrent use
// and cheap to share; obtain one with Get.
type Loc struct {
	code string
	l    *goi18n.Localizer
}

// Get returns the localizer for code, falling back to the default language
// when code is empty or unsupported.
func Get(code string) *Loc {
	load()
	code = Normalize(code)
	if code == "" {
		code = Default
	}
	if v, ok := locs.Load(code); ok {
		return v.(*Loc)
	}
	loc := &Loc{code: code, l: goi18n.NewLocalizer(bundle, code, Default)}
	v, _ := locs.LoadOrStore(code, loc)
	return v.(*Loc)
}

// Lang returns the language code of this localizer.
func (l *Loc) Lang() string { return l.code }

// Language returns the registry entry of this localizer's language.
func (l *Loc) Language() Language {
	for _, lang := range Supported {
		if lang.Code == l.code {
			return lang
		}
	}
	return Supported[0]
}

// T translates the message id, optionally with template data
// (accessible as {{.Name}} in the catalog). A key missing in this language
// falls back to English; a key missing everywhere returns the id itself so
// the gap is visible instead of silent.
func (l *Loc) T(id string, data ...map[string]any) string {
	cfg := &goi18n.LocalizeConfig{MessageID: id}
	if len(data) > 0 {
		cfg.TemplateData = data[0]
	}
	msg, _ := l.l.Localize(cfg)
	if msg == "" {
		return id
	}
	return msg
}

// N translates a plural message for count. The count is available in the
// catalog as {{.Count}} alongside any extra data.
func (l *Loc) N(id string, count int, data ...map[string]any) string {
	td := map[string]any{"Count": count}
	if len(data) > 0 {
		for k, v := range data[0] {
			td[k] = v
		}
	}
	msg, _ := l.l.Localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: td, PluralCount: count})
	if msg == "" {
		return id
	}
	return msg
}

// Has reports whether id exists in this language's catalog or in English.
func (l *Loc) Has(id string) bool {
	if _, ok := Catalog(l.code)[id]; ok {
		return true
	}
	_, ok := Catalog(Default)[id]
	return ok
}
