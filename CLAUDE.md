# CLAUDE.md

## Project Overview

NOSPAM.PM is an open-source CLI tool that automatically sends data removal requests to data brokers. It's a free alternative to paid services like Incogni and DeleteMe. Users provide their personal information, and the tool sends GDPR, CCPA, or generic removal request emails to 750+ data brokers.

## Tech Stack

- **Language**: Go 1.27+
- **CLI Framework**: Cobra (`github.com/spf13/cobra`)
- **Email**: Brevo API (default) or SMTP
- **Database**: SQLite (for history tracking via `modernc.org/sqlite`)
- **Config**: YAML (`gopkg.in/yaml.v3`)

## Project Structure

```
nospam/
├── cmd/nospam/main.go       # CLI entry point, all commands defined here
├── internal/
│   ├── broker/broker.go     # Broker struct and YAML loading/filtering
│   ├── config/config.go     # User configuration (profile, email settings)
│   ├── email/
│   │   ├── sender.go        # Email sender interface
│   │   ├── brevo.go         # Brevo REST API implementation (default)
│   │   └── smtp.go          # SMTP implementation
│   ├── history/history.go   # SQLite history tracking
│   ├── i18n/                # UI translations: locales/en.json, fr.json + locale resolution
│   └── template/
│       ├── template.go      # Template rendering engine
│       └── templates/       # Email templates (embedded)
│           ├── gdpr.tmpl
│           ├── ccpa.tmpl
│           └── generic.tmpl
├── data/brokers.yaml        # 750+ data broker database
└── .github/workflows/ci.yml # Tests and govulncheck on every pull request and push to main
```

## Key Concepts

### Broker
A data broker is a company that collects and sells personal information. Each broker has:
- `id`: Unique lowercase hyphenated identifier (e.g., `spokeo`, `been-verified`)
- `name`: Display name
- `email`: Privacy/removal contact email (required)
- `website`: Company website (optional)
- `opt_out_url`: Direct opt-out link (optional)
- `region`: `us`, `eu`, or `global`
- `category`: `people-search`, `marketing`, or `background-check`

### Templates
Three email templates are available:
- **GDPR**: Invokes EU Article 17 "Right to Erasure"
- **CCPA**: Invokes California Consumer Privacy Act
- **Generic**: General privacy request referencing multiple laws

### Flow
1. Load user config from `~/.nospam/config.yaml`
2. Load brokers from `data/brokers.yaml`
3. Filter by region and exclusions
4. For each broker, render email template with user + broker data
5. Send via Brevo API or SMTP
6. Record result in SQLite history

## Common Commands

```bash
# Build the project
go build -o nospam ./cmd/nospam

# Run tests
go test ./...

# List all brokers
./nospam list-brokers

# Preview emails without sending
./nospam send --dry-run

# Send removal requests
./nospam send

# View send history
./nospam status
```

## Configuration

User config is stored at `~/.nospam/config.yaml`. See `config.example.yaml` for the full schema. Key sections:
- `profile`: User's personal info (name, address, etc.)
- `email`: Provider settings (Brevo or SMTP)
- `options`: Template choice, rate limiting, region filters

## Adding Brokers

Brokers are defined in `data/brokers.yaml`. Required fields:
```yaml
- id: example-broker
  name: Example Broker
  email: privacy@example.com
  region: us
  category: marketing
```

The broker database now includes 750+ brokers from the Privacy Rights Clearinghouse registry.

## Code Patterns

- **Error handling**: Wrap errors with context using `fmt.Errorf("context: %w", err)`
- **Config loading**: Uses YAML with struct tags for marshaling
- **Templates**: Go `text/template` with embedded files via `//go:embed`
- **CLI commands**: Defined in `cmd/nospam/main.go` using Cobra

## Important Files

| File | Purpose |
|------|---------|
| `cmd/nospam/main.go` | All CLI commands and main logic |
| `internal/broker/broker.go` | Broker type and database operations |
| `internal/template/template.go` | Email template rendering |
| `data/brokers.yaml` | Data broker database (750+ entries) |
| `config.example.yaml` | Example user configuration |

## Internationalisation (i18n)

Every user-facing string of the CLI and the web UI comes from `internal/i18n/locales/<lang>.json` (go-i18n v2 format). English is the source; French is complete. Rules:

- **Never write a visible English literal in Go or templates.** CLI: `L.T("cli.x.y")`, `L.N("cli.x.count", n)`, `say(...)`. Web handlers: `loc := i18n.FromContext(r.Context())`. Templates: `{{.Loc.T "web.page.key"}}` (`$.Loc` inside `range`), `{{.Loc.N "key" .Count}}`, `{{label .Loc "status" .Status}}` for stored enum values, `{{formatDate .Loc .T}}`. Page scripts: `t('js.key', {Count: n})`.
- **Keys** are dotted namespaces: `cli.<command>.*`, `web.<page>.*`, `web.common.*`, `js.*`, `label.<kind>.<value>`, `err.config.<code>`, `captcha.*`, `date.*`, `lang.*`. Plural entries are objects with `one`/`other`.
- **Stored values stay English** (history statuses, task types, response types, job statuses, the `NOSPAM.PM` IMAP folder); only display goes through `i18n.Label`. Emails to brokers and the inbox classifier are not translated.
- **Tests enforce it**: `go test ./internal/i18n/` fails if en/fr key sets differ, if a key used in sources is missing, or if a catalog key is unused. Add the key to both files in the same change.
- **Language selection**: web = `nospam_lang` cookie then `Accept-Language` (`/lang/{code}` sets the cookie); CLI = `--lang` > `$NOSPAM_LANG` > `options.language` > `LANG`. See `docs/i18n.md` to add a language.

## Security Notes

- Never commit user configs (contains personal data)
- Config file should have 0600 permissions
- Use app passwords, not main email passwords
- Email credentials should use environment variables in CI

## Current Development Status (Web UI)

**All Phases Completed:**

1. **Phase 1: Foundation** - Web server with Chi router, Tailwind/HTMX, dashboard
2. **Phase 2: Setup Wizard** - Multi-step wizard for profile and email config
3. **Phase 3: Brevo Integration** - Brevo API email sender implemented
4. **Phase 4: Broker Management UI** - Search/filter, status display, individual/bulk send
5. **Phase 5: History UI** - History list with partial template for HTMX updates
6. **Phase 6: Polish** - CSRF protection with gorilla/csrf, security headers

## Web UI Architecture

**Key Files:**
- `internal/web/server.go` - All routes and handlers, wizard state in cookies, CSRF protection
- `internal/web/templates/` - HTML templates (layout.html, dashboard.html, brokers.html, history.html, setup/*.html)
- `internal/web/templates/partials/` - HTMX partial templates (broker-list.html, history-list.html)
- `internal/web/assets/input.css` + `tailwind.config.js` - stylesheet source (self-hosted fonts, design system, Tailwind directives)
- `internal/web/static/css/app.css` - compiled, committed output of `bin/css.sh` (Tailwind standalone CLI, no Node). Rebuild after editing templates or input.css; `bin/build.sh` does it when sources are newer. No CDN: every asset (CSS, htmx, fonts, logos) is served by the binary and the CSP allows only `'self'`.
- `internal/email/brevo.go` - Brevo API email sender

**Email Providers Supported:**
- `brevo` - Brevo transactional API (default; key from `email.brevo.api_key` or `$BREVO_API_KEY`)
- `smtp` - Traditional SMTP (Gmail, Outlook)

**Running the Web UI:**
```bash
./nospam serve          # Starts on localhost:8189
./nospam serve -p 3000  # Custom port
```

**Key Features:**
- Setup wizard for first-time configuration
- Broker list with search, filter by category/region
- Individual and bulk send with real-time progress
- History tracking and status display
- CSRF protection for all forms and AJAX requests

**Config Structure** (`internal/config/config.go`):
```go
type EmailConfig struct {
    Provider string      // "brevo" or "smtp"
    From     string
    Brevo    BrevoConfig
    SMTP     SMTPConfig
}

type BrevoConfig struct {
    APIKey string `yaml:"api_key,omitempty"` // falls back to $BREVO_API_KEY
}
```
