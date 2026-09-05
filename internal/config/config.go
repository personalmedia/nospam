package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

const defaultRateLimitMs = 2000

// ValidationError is a user-facing configuration problem. Code is a stable
// identifier the UI layers translate (catalog key err.config.<Code>); Data
// carries values to interpolate. Error() keeps an English rendering so the
// error stays readable when it reaches a log.
type ValidationError struct {
	Field string
	Code  string
	Data  map[string]any
}

func (e *ValidationError) Error() string {
	if msg, ok := validationMessages[e.Code]; ok {
		if e.Data != nil {
			for k, v := range e.Data {
				msg = strings.ReplaceAll(msg, "{{."+k+"}}", fmt.Sprint(v))
			}
		}
		return e.Field + ": " + msg
	}
	return e.Field + ": " + e.Code
}

var validationMessages = map[string]string{
	"names_required":          "first_name and last_name are required",
	"email_required":          "email is required",
	"provider_required":       "provider is required",
	"from_required":           "from address is required",
	"brevo_key_required":      "api_key is required (or set ${{.Env}})",
	"smtp_host_required":      "host is required",
	"smtp_port_required":      "port is required",
	"unknown_provider":        "unknown provider \"{{.Provider}}\" (supported: brevo, smtp)",
	"inbox_disabled":          "monitoring is not enabled in config",
	"inbox_email_required":    "email address is required",
	"inbox_password_required": "password (app password) is required",
	"inbox_server_required":   "IMAP server is required",
	"inbox_port_required":     "IMAP port is required",
	"insecure_permissions":    "config file {{.Path}} has insecure permissions {{.Perm}}; should be 0600",
}

func verr(field, code string, data ...map[string]any) *ValidationError {
	e := &ValidationError{Field: field, Code: code}
	if len(data) > 0 {
		e.Data = data[0]
	}
	return e
}

// Warn receives non-fatal problems found while loading a config file (such
// as insecure permissions). The CLI replaces it to print translated text.
var Warn = func(err error) { fmt.Fprintf(os.Stderr, "WARNING: %v\n", err) }

func checkFilePermissions(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if perm := info.Mode().Perm(); perm&0077 != 0 {
		return verr("config", "insecure_permissions", map[string]any{"Path": path, "Perm": fmt.Sprintf("%04o", perm)})
	}
	return nil
}

type Config struct {
	Profile  Profile     `yaml:"profile"`
	Email    EmailConfig `yaml:"email"`
	Options  Options     `yaml:"options"`
	Inbox    InboxConfig `yaml:"inbox,omitempty"`
	Pipeline Pipeline    `yaml:"pipeline,omitempty"`
}

// InboxConfig holds IMAP settings for monitoring broker responses
type InboxConfig struct {
	Enabled       bool   `yaml:"enabled"`
	Provider      string `yaml:"provider"`       // "gmail", "outlook", "imap"
	Server        string `yaml:"server"`         // e.g., "imap.gmail.com"
	Port          int    `yaml:"port"`           // e.g., 993
	Email         string `yaml:"email"`          // Email address to monitor
	Password      string `yaml:"password"`       // App password (not main password)
	Folder        string `yaml:"folder"`         // Folder to monitor (default: "INBOX")
	AutoArchive   bool   `yaml:"auto_archive"`   // Automatically move processed emails to archive folder
	ArchiveFolder string `yaml:"archive_folder"` // Folder to archive emails to (default: "NOSPAM.PM")
}

// Pipeline holds settings for the automation pipeline
type Pipeline struct {
	AutoConfirm       bool `yaml:"auto_confirm"`        // Auto-click confirmation links
	AutoFillForms     bool `yaml:"auto_fill_forms"`     // Enable browser automation for forms
	BrowserHeadless   bool `yaml:"browser_headless"`    // Run browser in headless mode
	BrowserTimeoutSec int  `yaml:"browser_timeout_sec"` // Browser operation timeout
}

type Profile struct {
	FirstName   string `yaml:"first_name"`
	LastName    string `yaml:"last_name"`
	Email       string `yaml:"email"`
	Address     string `yaml:"address,omitempty"`
	City        string `yaml:"city,omitempty"`
	State       string `yaml:"state,omitempty"`
	ZipCode     string `yaml:"zip_code,omitempty"`
	Country     string `yaml:"country,omitempty"`
	Phone       string `yaml:"phone,omitempty"`
	DateOfBirth string `yaml:"date_of_birth,omitempty"`
}

func (p Profile) FullName() string { return p.FirstName + " " + p.LastName }

// BrevoAPIKeyEnv is the environment variable consulted when the config
// file does not carry a Brevo API key.
const BrevoAPIKeyEnv = "BREVO_API_KEY"

type EmailConfig struct {
	Provider string      `yaml:"provider"` // "brevo" or "smtp"
	From     string      `yaml:"from"`
	Brevo    BrevoConfig `yaml:"brevo,omitempty"`
	SMTP     SMTPConfig  `yaml:"smtp,omitempty"`
}

// BrevoConfig holds settings for the Brevo transactional email API.
type BrevoConfig struct {
	APIKey string `yaml:"api_key,omitempty"` // Falls back to $BREVO_API_KEY when empty
}

// ResolvedAPIKey returns the configured key, or the value of $BREVO_API_KEY.
func (b BrevoConfig) ResolvedAPIKey() string {
	if b.APIKey != "" {
		return b.APIKey
	}
	return os.Getenv(BrevoAPIKeyEnv)
}

type Email = EmailConfig

type SMTPConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	UseTLS   bool   `yaml:"use_tls"`
}

type Options struct {
	Language        string   `yaml:"language,omitempty"` // UI language for the CLI ("en", "fr"); empty = detect
	Template        string   `yaml:"template"`
	DryRun          bool     `yaml:"dry_run"`
	RateLimitMs     int      `yaml:"rate_limit_ms"`
	Regions         []string `yaml:"regions"`
	ExcludedBrokers []string `yaml:"excluded_brokers,omitempty"`
}

func DefaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.yaml"
	}
	return filepath.Join(home, ".nospam", "config.yaml")
}

func Load(path string) (*Config, error) {
	if err := checkFilePermissions(path); err != nil {
		Warn(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if cfg.Options.Template == "" {
		cfg.Options.Template = "generic"
	}
	if cfg.Options.RateLimitMs == 0 {
		cfg.Options.RateLimitMs = defaultRateLimitMs
	}

	// Set inbox defaults
	if cfg.Inbox.Folder == "" {
		cfg.Inbox.Folder = "INBOX"
	}
	if cfg.Inbox.ArchiveFolder == "" {
		cfg.Inbox.ArchiveFolder = "NOSPAM.PM"
	}
	if cfg.Inbox.Provider == "gmail" && cfg.Inbox.Server == "" {
		cfg.Inbox.Server = "imap.gmail.com"
		cfg.Inbox.Port = 993
	}
	if cfg.Inbox.Provider == "outlook" && cfg.Inbox.Server == "" {
		cfg.Inbox.Server = "outlook.office365.com"
		cfg.Inbox.Port = 993
	}

	// Set pipeline defaults
	if cfg.Pipeline.BrowserTimeoutSec == 0 {
		cfg.Pipeline.BrowserTimeoutSec = 30
	}
	cfg.Pipeline.BrowserHeadless = true // Default to headless

	return &cfg, nil
}

func Save(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to serialize config: %w", err)
	}
	return os.WriteFile(path, data, 0600)
}

// Validate checks the profile and email sections. It returns a
// *ValidationError so callers can translate the problem.
func (c *Config) Validate() error {
	if c.Profile.FirstName == "" || c.Profile.LastName == "" {
		return verr("profile", "names_required")
	}
	if c.Profile.Email == "" {
		return verr("profile", "email_required")
	}
	if c.Email.Provider == "" {
		return verr("email", "provider_required")
	}
	if c.Email.From == "" {
		return verr("email", "from_required")
	}

	switch c.Email.Provider {
	case "brevo":
		if c.Email.Brevo.ResolvedAPIKey() == "" {
			return verr("email.brevo", "brevo_key_required", map[string]any{"Env": BrevoAPIKeyEnv})
		}
	case "smtp":
		if c.Email.SMTP.Host == "" {
			return verr("email.smtp", "smtp_host_required")
		}
		if c.Email.SMTP.Port == 0 {
			return verr("email.smtp", "smtp_port_required")
		}
	default:
		return verr("email", "unknown_provider", map[string]any{"Provider": c.Email.Provider})
	}

	return nil
}

// ValidateInbox validates inbox configuration (only called when inbox
// monitoring is used). It returns a *ValidationError.
func (c *Config) ValidateInbox() error {
	if !c.Inbox.Enabled {
		return verr("inbox", "inbox_disabled")
	}
	if c.Inbox.Email == "" {
		return verr("inbox", "inbox_email_required")
	}
	if c.Inbox.Password == "" {
		return verr("inbox", "inbox_password_required")
	}
	if c.Inbox.Server == "" {
		return verr("inbox", "inbox_server_required")
	}
	if c.Inbox.Port == 0 {
		return verr("inbox", "inbox_port_required")
	}
	return nil
}
