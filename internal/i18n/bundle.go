package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

//go:embed locales/*.json
var localeFS embed.FS

// message is the decoded form of one catalog entry: plain strings become
// {"other": text}; plural entries keep their CLDR forms. "description" is
// dropped.
type message map[string]string

var (
	once     sync.Once
	bundle   *goi18n.Bundle
	catalogs map[string]map[string]message // lang code -> key -> forms
	locs     sync.Map                      // lang code -> *Loc
	loadErr  error
)

func load() {
	once.Do(func() {
		bundle = goi18n.NewBundle(language.English)
		bundle.RegisterUnmarshalFunc("json", json.Unmarshal)
		catalogs = make(map[string]map[string]message, len(Supported))
		for _, l := range Supported {
			path := "locales/" + l.Code + ".json"
			if _, err := bundle.LoadMessageFileFS(localeFS, path); err != nil {
				loadErr = fmt.Errorf("i18n: load %s: %w", path, err)
				return
			}
			raw, err := localeFS.ReadFile(path)
			if err != nil {
				loadErr = fmt.Errorf("i18n: read %s: %w", path, err)
				return
			}
			cat, err := decodeCatalog(raw)
			if err != nil {
				loadErr = fmt.Errorf("i18n: decode %s: %w", path, err)
				return
			}
			catalogs[l.Code] = cat
		}
	})
	if loadErr != nil {
		panic(loadErr)
	}
}

func decodeCatalog(raw []byte) (map[string]message, error) {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	out := make(map[string]message, len(entries))
	for key, v := range entries {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			out[key] = message{"other": s}
			continue
		}
		var forms map[string]string
		if err := json.Unmarshal(v, &forms); err != nil {
			return nil, fmt.Errorf("key %q: must be a string or an object of plural forms", key)
		}
		delete(forms, "description")
		if _, ok := forms["other"]; !ok {
			return nil, fmt.Errorf("key %q: plural entry needs an \"other\" form", key)
		}
		out[key] = forms
	}
	return out, nil
}

// Catalog returns the decoded catalog of one language (for tests and the JS
// dictionary). The returned map must not be modified.
func Catalog(code string) map[string]message {
	load()
	return catalogs[Normalize(code)]
}

// Keys returns the sorted message ids of one language's catalog.
func Keys(code string) []string {
	cat := Catalog(code)
	keys := make([]string, 0, len(cat))
	for k := range cat {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
