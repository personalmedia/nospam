package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string, perm os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
	return path
}

// captureWarnings replaces Warn for the duration of the test.
func captureWarnings(t *testing.T) *[]error {
	t.Helper()
	var got []error
	previous := Warn
	Warn = func(err error) { got = append(got, err) }
	t.Cleanup(func() { Warn = previous })
	return &got
}

func validConfig() *Config {
	return &Config{
		Profile: Profile{FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com"},
		Email: EmailConfig{
			Provider: "smtp",
			From:     "ada@example.com",
			SMTP:     SMTPConfig{Host: "smtp.example.com", Port: 587},
		},
		Inbox: InboxConfig{
			Enabled: true, Email: "ada@example.com", Password: "app-password",
			Server: "imap.example.com", Port: 993,
		},
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t, "profile:\n  first_name: Ada\n", 0600))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profile.FirstName != "Ada" {
		t.Errorf("first name = %q", cfg.Profile.FirstName)
	}
	if cfg.Options.Template != "generic" || cfg.Options.RateLimitMs != defaultRateLimitMs {
		t.Errorf("options = %+v", cfg.Options)
	}
	if cfg.Inbox.Folder != "INBOX" || cfg.Inbox.ArchiveFolder != "NOSPAM.PM" {
		t.Errorf("inbox = %+v", cfg.Inbox)
	}
	if cfg.Pipeline.BrowserTimeoutSec != 30 || !cfg.Pipeline.BrowserHeadless {
		t.Errorf("pipeline = %+v", cfg.Pipeline)
	}
}

func TestLoadKeepsExplicitValues(t *testing.T) {
	cfg, err := Load(writeConfig(t, `
options:
  template: gdpr
  rate_limit_ms: 500
inbox:
  folder: Privacy
  archive_folder: Done
pipeline:
  browser_timeout_sec: 90
`, 0600))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Options.Template != "gdpr" || cfg.Options.RateLimitMs != 500 {
		t.Errorf("options = %+v", cfg.Options)
	}
	if cfg.Inbox.Folder != "Privacy" || cfg.Inbox.ArchiveFolder != "Done" {
		t.Errorf("inbox = %+v", cfg.Inbox)
	}
	if cfg.Pipeline.BrowserTimeoutSec != 90 {
		t.Errorf("browser timeout = %d", cfg.Pipeline.BrowserTimeoutSec)
	}
}

func TestLoadInboxServerFromProvider(t *testing.T) {
	tests := []struct {
		name, inbox, server string
		port                int
	}{
		{"gmail", "provider: gmail", "imap.gmail.com", 993},
		{"outlook", "provider: outlook", "outlook.office365.com", 993},
		{"explicit server wins", "{provider: gmail, server: imap.example.com, port: 1993}", "imap.example.com", 1993},
		{"generic imap has no default", "provider: imap", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(writeConfig(t, "inbox:\n  "+tt.inbox+"\n", 0600))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Inbox.Server != tt.server || cfg.Inbox.Port != tt.port {
				t.Errorf("got %s:%d, want %s:%d", cfg.Inbox.Server, cfg.Inbox.Port, tt.server, tt.port)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	captureWarnings(t)
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: err = %v, want os.ErrNotExist", err)
	}
	if _, err := Load(writeConfig(t, "profile: [unclosed", 0600)); err == nil {
		t.Error("invalid YAML: expected an error")
	}
}

func TestLoadWarnsAboutPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are not checked on Windows")
	}
	warnings := captureWarnings(t)

	if _, err := Load(writeConfig(t, "{}", 0600)); err != nil {
		t.Fatal(err)
	}
	if len(*warnings) != 0 {
		t.Fatalf("0600 file: unexpected warnings %v", *warnings)
	}

	path := writeConfig(t, "{}", 0600)
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("insecure permissions must not prevent loading: %v", err)
	}
	if len(*warnings) != 1 {
		t.Fatalf("0644 file: got %d warnings, want 1", len(*warnings))
	}
	var ve *ValidationError
	if !errors.As((*warnings)[0], &ve) || ve.Code != "insecure_permissions" {
		t.Fatalf("warning = %v", (*warnings)[0])
	}
	if msg := ve.Error(); !strings.Contains(msg, path) || !strings.Contains(msg, "0644") {
		t.Errorf("message lacks path or mode: %s", msg)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	path := filepath.Join(dir, "config.yaml")
	want := validConfig()
	want.Options = Options{
		Language: "fr", Template: "gdpr", RateLimitMs: 100,
		Regions: []string{"eu", "global"}, ExcludedBrokers: []string{"spokeo"},
	}
	want.Inbox.Folder, want.Inbox.ArchiveFolder = "INBOX", "NOSPAM.PM"
	want.Pipeline = Pipeline{AutoConfirm: true, BrowserHeadless: true, BrowserTimeoutSec: 45}

	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, want)
	}

	// The file holds credentials and personal data.
	if runtime.GOOS != "windows" {
		for p, perm := range map[string]os.FileMode{path: 0600, dir: 0700} {
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != perm {
				t.Errorf("%s: mode %04o, want %04o", p, info.Mode().Perm(), perm)
			}
		}
	}
}

func TestResolvedAPIKey(t *testing.T) {
	t.Setenv(BrevoAPIKeyEnv, "from-env")
	if got := (BrevoConfig{APIKey: "from-file"}).ResolvedAPIKey(); got != "from-file" {
		t.Errorf("configured key: got %q", got)
	}
	if got := (BrevoConfig{}).ResolvedAPIKey(); got != "from-env" {
		t.Errorf("environment fallback: got %q", got)
	}
}

// checkCode asserts that err is a *ValidationError with the given code (""
// means no error) and that its English message is fully rendered.
func checkCode(t *testing.T, err error, code string) {
	t.Helper()
	if code == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want *ValidationError %q", err, code)
	}
	if ve.Code != code {
		t.Errorf("code = %q, want %q", ve.Code, code)
	}
	if _, ok := validationMessages[ve.Code]; !ok {
		t.Errorf("no English message for %q", ve.Code)
	}
	if strings.Contains(ve.Error(), "{{") {
		t.Errorf("placeholder left in message: %s", ve.Error())
	}
}

func TestValidate(t *testing.T) {
	brevo := func(key string) func(*Config) {
		return func(c *Config) {
			c.Email.Provider = "brevo"
			c.Email.Brevo.APIKey = key
		}
	}
	tests := []struct {
		name   string
		env    string
		mutate func(*Config)
		code   string
	}{
		{"valid smtp", "", func(*Config) {}, ""},
		{"valid brevo", "", brevo("key"), ""},
		{"brevo key from environment", "key", brevo(""), ""},
		{"no first name", "", func(c *Config) { c.Profile.FirstName = "" }, "names_required"},
		{"no last name", "", func(c *Config) { c.Profile.LastName = "" }, "names_required"},
		{"no email", "", func(c *Config) { c.Profile.Email = "" }, "email_required"},
		{"no provider", "", func(c *Config) { c.Email.Provider = "" }, "provider_required"},
		{"no from", "", func(c *Config) { c.Email.From = "" }, "from_required"},
		{"no brevo key", "", brevo(""), "brevo_key_required"},
		{"no smtp host", "", func(c *Config) { c.Email.SMTP.Host = "" }, "smtp_host_required"},
		{"no smtp port", "", func(c *Config) { c.Email.SMTP.Port = 0 }, "smtp_port_required"},
		{"unknown provider", "", func(c *Config) { c.Email.Provider = "pigeon" }, "unknown_provider"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(BrevoAPIKeyEnv, tt.env)
			cfg := validConfig()
			tt.mutate(cfg)
			checkCode(t, cfg.Validate(), tt.code)
		})
	}
}

func TestValidateInbox(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*InboxConfig)
		code   string
	}{
		{"valid", func(*InboxConfig) {}, ""},
		{"disabled", func(i *InboxConfig) { i.Enabled = false }, "inbox_disabled"},
		{"no email", func(i *InboxConfig) { i.Email = "" }, "inbox_email_required"},
		{"no password", func(i *InboxConfig) { i.Password = "" }, "inbox_password_required"},
		{"no server", func(i *InboxConfig) { i.Server = "" }, "inbox_server_required"},
		{"no port", func(i *InboxConfig) { i.Port = 0 }, "inbox_port_required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg.Inbox)
			checkCode(t, cfg.ValidateInbox(), tt.code)
		})
	}
}
