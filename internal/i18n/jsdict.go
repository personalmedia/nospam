package i18n

import (
	"encoding/json"
	"html/template"
	"strings"
	"sync"
)

const jsPrefix = "js."

var jsDicts sync.Map // lang code -> template.JS

// JSDict serializes every catalog entry whose key starts with "js." as a JSON
// object for the browser. Plural entries are flattened to key.one, key.other,
// etc. so the page-side t() helper can pick a form with Intl.PluralRules.
// Missing keys fall back to English.
func JSDict(loc *Loc) template.JS {
	if v, ok := jsDicts.Load(loc.Lang()); ok {
		return v.(template.JS)
	}
	dict := make(map[string]string)
	addJS(dict, Catalog(Default))
	if loc.Lang() != Default {
		addJS(dict, Catalog(loc.Lang()))
	}
	b, err := json.Marshal(dict)
	if err != nil {
		b = []byte("{}")
	}
	js := template.JS(b)
	jsDicts.Store(loc.Lang(), js)
	return js
}

func addJS(dict map[string]string, cat map[string]message) {
	for key, forms := range cat {
		if !strings.HasPrefix(key, jsPrefix) {
			continue
		}
		if len(forms) == 1 {
			dict[key] = forms["other"]
			continue
		}
		for form, text := range forms {
			dict[key+"."+form] = text
		}
	}
}
