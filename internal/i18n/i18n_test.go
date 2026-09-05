package i18n

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"fr": "fr", "FR": "fr", "fr-FR": "fr", "fr_FR.UTF-8": "fr", "fr_CA": "fr",
		"en_US.UTF-8": "en", "de": "", "C": "", "POSIX": "", "": "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveCLI(t *testing.T) {
	cases := []struct {
		name, flag, cfg string
		env             map[string]string
		want            string
	}{
		{"flag wins", "fr", "en", map[string]string{EnvVar: "en", "LANG": "en_US.UTF-8"}, "fr"},
		{"env var over config", "", "en", map[string]string{EnvVar: "fr"}, "fr"},
		{"config over LANG", "", "fr", map[string]string{"LANG": "en_US.UTF-8"}, "fr"},
		{"LANGUAGE list", "", "", map[string]string{"LANGUAGE": "de:fr:en", "LANG": "en_US.UTF-8"}, "fr"},
		{"LC_ALL over LANG", "", "", map[string]string{"LC_ALL": "fr_FR.UTF-8", "LANG": "en_US.UTF-8"}, "fr"},
		{"LANG posix form", "", "", map[string]string{"LANG": "fr_FR.UTF-8"}, "fr"},
		{"C locale ignored", "", "", map[string]string{"LANG": "C"}, "en"},
		{"unsupported flag skipped", "de", "", map[string]string{"LANG": "fr_FR"}, "fr"},
		{"nothing", "", "", map[string]string{}, "en"},
	}
	for _, c := range cases {
		if got := ResolveCLI(c.flag, c.cfg, env(c.env)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestResolveWeb(t *testing.T) {
	req := func(cookie, accept string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: CookieName, Value: cookie})
		}
		if accept != "" {
			r.Header.Set("Accept-Language", accept)
		}
		return r
	}
	cases := []struct{ cookie, accept, want string }{
		{"fr", "en", "fr"},
		{"de", "fr", "fr"}, // unsupported cookie ignored
		{"", "fr-CA,fr;q=0.9,en;q=0.8", "fr"},
		{"", "de-DE,de;q=0.9", "en"},
		{"", "en-GB,en;q=0.9,fr;q=0.8", "en"},
		{"", "", "en"},
		{"", "garbage;;;", "en"},
	}
	for _, c := range cases {
		if got := ResolveWeb(req(c.cookie, c.accept)); got != c.want {
			t.Errorf("cookie=%q accept=%q: got %q, want %q", c.cookie, c.accept, got, c.want)
		}
	}
}

func TestSetCookie(t *testing.T) {
	w := httptest.NewRecorder()
	SetCookie(w, "fr-FR")
	c := w.Result().Cookies()
	if len(c) != 1 || c[0].Name != CookieName || c[0].Value != "fr" || c[0].MaxAge <= 0 || c[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie: %+v", c)
	}
}

func TestTranslateAndFallback(t *testing.T) {
	en, fr := Get("en"), Get("fr")
	if got := fr.T("web.nav.history"); got != "Historique" {
		t.Errorf("fr T = %q", got)
	}
	if got := en.T("web.nav.history"); got != "History" {
		t.Errorf("en T = %q", got)
	}
	if got := fr.T("does.not.exist"); got != "does.not.exist" {
		t.Errorf("missing key should return id, got %q", got)
	}
	if got := Get("de").Lang(); got != "en" {
		t.Errorf("unsupported language should fall back to en, got %q", got)
	}
	if got := fr.T("cli.help.more_info", map[string]any{"Command": "nospam"}); !strings.Contains(got, "nospam [commande]") {
		t.Errorf("template data not applied: %q", got)
	}
}

func TestPlural(t *testing.T) {
	en, fr := Get("en"), Get("fr")
	cases := []struct {
		loc   *Loc
		n     int
		wants string
	}{
		{en, 0, "0 brokers"},
		{en, 1, "1 broker..."},
		{en, 2, "2 brokers"},
		{fr, 0, "0 broker…"}, // French: 0 and 1 are singular
		{fr, 1, "1 broker…"},
		{fr, 2, "2 brokers"},
	}
	for _, c := range cases {
		if got := c.loc.N("cli.send.processing", c.n); !strings.Contains(got, c.wants) {
			t.Errorf("%s N(%d) = %q, want contains %q", c.loc.Lang(), c.n, got, c.wants)
		}
	}
}

func TestFormatDate(t *testing.T) {
	ts := time.Date(2026, time.September, 5, 15, 4, 0, 0, time.UTC)
	if got := FormatDate(Get("en"), ts); got != "Sep 5, 2026" {
		t.Errorf("en date = %q", got)
	}
	if got := FormatDate(Get("fr"), ts); got != "5 sept. 2026" {
		t.Errorf("fr date = %q", got)
	}
	if got := FormatDateTime(Get("en"), ts); got != "Sep 5, 2026 3:04 PM" {
		t.Errorf("en datetime = %q", got)
	}
	if got := FormatDateTime(Get("fr"), ts); got != "5 sept. 2026 15:04" {
		t.Errorf("fr datetime = %q", got)
	}
}

func TestLabels(t *testing.T) {
	fr := Get("fr")
	if got := Label(fr, "status", "sent"); got != "Envoyé" {
		t.Errorf("Label = %q", got)
	}
	if got := Label(fr, "status", "weird_value"); got != "weird_value" {
		t.Errorf("unknown label should pass through, got %q", got)
	}
	if got := Reason(fr, "Request is being processed"); got != "La demande est en cours de traitement" {
		t.Errorf("Reason = %q", got)
	}
	if got := Reason(fr, "Something new"); got != "Something new" {
		t.Errorf("unknown reason should pass through, got %q", got)
	}
}

func TestJSDict(t *testing.T) {
	js := string(JSDict(Get("fr")))
	for _, want := range []string{`"js.jobs.status.paused":"En pause"`, `"js.jobs.progress.one"`, `"js.jobs.progress.other"`} {
		if !strings.Contains(js, want) {
			t.Errorf("JS dict missing %s in %s", want, js)
		}
	}
	if strings.Contains(js, "web.nav") {
		t.Error("JS dict must only export js.* keys")
	}
}
