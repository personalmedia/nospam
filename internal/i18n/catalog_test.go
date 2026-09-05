package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestCatalogParity enforces that every locale carries exactly the English
// key set, plural forms included. Adding a key to en.json without translating
// it fails here.
func TestCatalogParity(t *testing.T) {
	en := Catalog(Default)
	for _, l := range Supported {
		if l.Code == Default {
			continue
		}
		cat := Catalog(l.Code)
		for key, forms := range en {
			got, ok := cat[key]
			if !ok {
				t.Errorf("%s.json: missing key %q", l.Code, key)
				continue
			}
			if _, plural := forms["one"]; plural {
				if _, ok := got["other"]; !ok {
					t.Errorf("%s.json: %q must be a plural entry", l.Code, key)
				}
			}
		}
		for key := range cat {
			if _, ok := en[key]; !ok {
				t.Errorf("%s.json: key %q does not exist in en.json", l.Code, key)
			}
		}
	}
}

// dynamicPrefixes are key families built at runtime from stored values, so
// the source scan cannot see them literally.
var dynamicPrefixes = []string{
	"label.", "captcha.", "confirm.status.", "err.config.", "date.", "lang.",
	"js.jobs.status.", "web.title.", "cli.help.",
}

var keyPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\.T\(\s*"([a-z0-9_.-]+)"\s*[,)]`),                    // loc.T("key")  L.T("key", data)
	regexp.MustCompile(`\.N\(\s*"([a-z0-9_.-]+)"\s*[,)]`),                    // loc.N("key", n)
	regexp.MustCompile(`\.Loc\.[TN]\s+"([a-z0-9_.-]+)"`),                     // {{.Loc.T "key"}}  {{$.Loc.N "key" n}}
	regexp.MustCompile(`\b(?:say|sayN|wrapErr)\(\s*"([a-z0-9_.-]+)"\s*[,)]`), // CLI helpers
	regexp.MustCompile(`pipelineLinks\(loc, "([a-z0-9_.-]+)"`),               // web notice footer
	regexp.MustCompile(`\bt\(\s*'([a-z0-9_.-]+)'\s*[,)]`),                    // JS t('js.key')
	regexp.MustCompile(`\bt\(\s*"([a-z0-9_.-]+)"\s*[,)]`),                    // JS t("js.key")
}

func scanSourceKeys(t *testing.T) map[string][]string {
	t.Helper()
	used := make(map[string][]string) // key -> files
	roots := []string{"../../cmd", "../../internal"}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "static" || d.Name() == "locales" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, "_test.go") || !(strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".html")) {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, re := range keyPatterns {
				for _, m := range re.FindAllStringSubmatch(string(b), -1) {
					used[m[1]] = append(used[m[1]], path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return used
}

// TestSourceKeysExist scans Go and template sources for literal message ids
// and fails on any id that is not in en.json.
func TestSourceKeysExist(t *testing.T) {
	en := Catalog(Default)
	for key, files := range scanSourceKeys(t) {
		if _, ok := en[key]; !ok {
			t.Errorf("key %q used in %s is not in en.json", key, files[0])
		}
	}
}

// TestNoUnusedKeys fails on catalog keys that no source references, except
// the dynamic families, so translations never drift away from the code.
func TestNoUnusedKeys(t *testing.T) {
	used := scanSourceKeys(t)
	var unused []string
outer:
	for _, key := range Keys(Default) {
		if _, ok := used[key]; ok {
			continue
		}
		for _, p := range dynamicPrefixes {
			if strings.HasPrefix(key, p) {
				continue outer
			}
		}
		unused = append(unused, key)
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Errorf("%d catalog keys are not referenced from any source: %s", len(unused), strings.Join(unused, ", "))
	}
}
