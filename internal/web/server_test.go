package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/personalmedia/nospam/internal/broker"
	"github.com/personalmedia/nospam/internal/history"
	"github.com/personalmedia/nospam/internal/i18n"
	"github.com/personalmedia/nospam/internal/template"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	store, err := history.NewStore(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	engine, err := template.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	db := &broker.BrokerDatabase{Brokers: []broker.Broker{
		{ID: "spokeo", Name: "Spokeo", Email: "privacy@spokeo.com", Region: "us", Category: "people-search"},
	}}
	s, err := NewServer(0, nil, filepath.Join(t.TempDir(), "config.yaml"), db, store, engine)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.setupRouter())
	t.Cleanup(ts.Close)
	return ts
}

func get(t *testing.T, ts *httptest.Server, path string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", ts.URL+path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(body)
}

func TestAcceptLanguagePicksFrench(t *testing.T) {
	ts := newTestServer(t)
	resp, body := get(t, ts, "/setup", map[string]string{"Accept-Language": "fr-FR,fr;q=0.9,en;q=0.5"})
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Language") != "fr" {
		t.Errorf("Content-Language = %q", resp.Header.Get("Content-Language"))
	}
	for _, want := range []string{`<html lang="fr">`, "<title>Installation - NOSPAM.PM</title>", ">Tableau de bord<", `href="/lang/en"`} {
		if !strings.Contains(body, want) {
			t.Errorf("French page missing %q", want)
		}
	}
	if strings.Contains(body, `href="/lang/fr"`) {
		t.Error("switcher should not offer the current language")
	}
}

func TestDefaultIsEnglish(t *testing.T) {
	ts := newTestServer(t)
	_, body := get(t, ts, "/setup", nil)
	for _, want := range []string{`<html lang="en">`, "<title>Setup - NOSPAM.PM</title>", ">Dashboard<", `href="/lang/fr"`} {
		if !strings.Contains(body, want) {
			t.Errorf("English page missing %q", want)
		}
	}
}

func TestLangCookieOverridesHeader(t *testing.T) {
	ts := newTestServer(t)
	resp, _ := get(t, ts, "/lang/en", map[string]string{"Referer": ts.URL + "/brokers?search=x"})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/brokers?search=x" {
		t.Fatalf("redirect = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	var cookie string
	for _, c := range resp.Cookies() {
		if c.Name == i18n.CookieName {
			cookie = c.Name + "=" + c.Value
		}
	}
	if cookie == "" {
		t.Fatal("no language cookie set")
	}
	_, body := get(t, ts, "/setup", map[string]string{"Accept-Language": "fr", "Cookie": cookie})
	if !strings.Contains(body, `<html lang="en">`) {
		t.Error("cookie should win over Accept-Language")
	}

	resp, _ = get(t, ts, "/lang/de", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unsupported language should 404, got %d", resp.StatusCode)
	}
	resp, _ = get(t, ts, "/lang/fr", map[string]string{"Referer": "https://evil.example/phish"})
	if resp.Header.Get("Location") != "/" {
		t.Errorf("foreign referer must not be followed, got %q", resp.Header.Get("Location"))
	}
}

func TestPartialCarriesLocale(t *testing.T) {
	ts := newTestServer(t)
	resp, body := get(t, ts, "/api/brokers", map[string]string{"Accept-Language": "fr"})
	if resp.StatusCode != 200 || resp.Header.Get("Content-Language") != "fr" {
		t.Fatalf("status %d lang %q", resp.StatusCode, resp.Header.Get("Content-Language"))
	}
	if !strings.Contains(body, "Spokeo") {
		t.Errorf("partial should list the broker: %s", body)
	}
}

func TestPageKey(t *testing.T) {
	for name, want := range map[string][2]string{
		"dashboard.html":     {"dashboard", "dashboard"},
		"setup/profile.html": {"setup.profile", "setup"},
		"task-detail.html":   {"task-detail", "task-detail"},
	} {
		key, section := pageKey(name)
		if key != want[0] || section != want[1] {
			t.Errorf("pageKey(%q) = %q,%q", name, key, section)
		}
	}
}

// TestNoThirdPartyAssets guards the "nothing leaves your machine" promise:
// every script, stylesheet and font a page loads must come from this server.
func TestNoThirdPartyAssets(t *testing.T) {
	ts := newTestServer(t)
	_, body := get(t, ts, "/setup", nil)
	for _, bad := range []string{`<script src="http`, `<link rel="stylesheet" href="http`, `<link href="http`, "cdn.tailwindcss.com", "unpkg.com", "fonts.googleapis.com", "fonts.gstatic.com"} {
		if strings.Contains(body, bad) {
			t.Errorf("page loads a third-party asset: %s", bad)
		}
	}
	for _, path := range []string{"/static/css/app.css", "/static/js/htmx.min.js", "/static/fonts/outfit-latin.woff2"} {
		resp, _ := get(t, ts, path, nil)
		if resp.StatusCode != 200 {
			t.Errorf("%s: status %d", path, resp.StatusCode)
		}
	}
	resp, _ := get(t, ts, "/", nil)
	if csp := resp.Header.Get("Content-Security-Policy"); strings.Contains(csp, "https://") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP still allows third-party hosts or eval: %s", csp)
	}
}
