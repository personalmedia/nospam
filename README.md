# NOSPAM.PM

Free, open-source data removal requests to 750+ data brokers.

Data brokers such as Spokeo, BeenVerified and Whitepages collect and sell your home address, phone number and family details. Paid services (Incogni, DeleteMe) charge $80–130 a year to send opt-out requests to them. NOSPAM.PM sends the same GDPR, CCPA or generic removal requests from your own account, tracks the replies, and tells you which brokers still need a manual step.

NOSPAM.PM is a fork of [Eraser](https://github.com/digisamroc/eraser) by digisamroc. Thank you for building it and releasing it under an open license. This fork renames the project, moves to Go 1.27, adds the Brevo email provider and a release build script, and replaces the CSRF library with the Go standard library.

## What to expect

- Most brokers comply. GDPR and CCPA oblige them to, and many others honour requests anyway.
- Roughly a quarter of brokers reply asking for a confirmation click, a web form or an identity check. NOSPAM.PM detects those replies and lists them in the Pipeline view.
- Brokers have 30–45 days to act. Data gets re-collected, so run it again every month or so.

## Install

### Prebuilt binaries

Download the archive for your system from the [releases page](https://github.com/personalmedia/nospam/releases): Linux and macOS (`.tar.gz`) or Windows (`.zip`), each for `amd64` and `arm64`. For example, on 64-bit Linux:

```bash
tar -xzf nospam-1.0.0-linux-amd64.tar.gz
cd nospam-1.0.0-linux-amd64
./nospam serve
```

Keep the `data` folder next to the binary: it holds the broker database. `SHA256SUMS` lists the checksum of every archive. The binaries are not code-signed, so macOS and Windows may ask you to confirm the first launch.

In the examples below, replace `bin/nospam` with the path to the unpacked binary.

### From source

Requires [Go 1.27+](https://go.dev/dl/).

```bash
git clone https://github.com/personalmedia/nospam.git
cd nospam
bin/build.sh
```

`bin/build.sh` updates dependencies, runs `govulncheck`, runs the tests and writes a static binary to `bin/nospam`. Run `bin/build.sh --help` for the options (`--skip-update` for a reproducible build from the committed `go.mod`, `--all` to cross-compile, `--package` to make the release archives, `--restart` to restart the `pmnospam` systemd service after the build).

## Email provider

NOSPAM.PM sends from your own account through one of:

| Provider | Setup | Daily cap used |
|----------|-------|----------------|
| **Brevo** (default) | [Create an API key](https://app.brevo.com/settings/keys/api) and verify your sender address in Brevo. Put the key in the config or export `BREVO_API_KEY`. | 300 |
| Gmail SMTP | Enable 2-Step Verification, then create an [App Password](https://myaccount.google.com/apppasswords) (16 characters). Your normal password will not work. | 250 |

Large sends are chunked across days automatically to stay under the cap.

## Web interface

```bash
bin/nospam serve          # http://localhost:8189
bin/nospam serve -p 3000  # custom port
```

The setup wizard collects your profile and email settings and sends a test email. The dashboard then lets you browse brokers, send requests one at a time or in bulk, follow history, and work through the Pipeline of replies that need attention.

## Command line

```bash
bin/nospam init              # interactive config
bin/nospam send --dry-run    # preview without sending
bin/nospam send              # send removal requests
bin/nospam status            # history and stats (--limit 50 for more)
```

| Command | What it does |
|---------|--------------|
| `init` | Create `~/.nospam/config.yaml` interactively |
| `send` | Send removal requests (`--dry-run` to preview) |
| `list-brokers` | Show the broker database |
| `add-broker` | Add a broker interactively |
| `status` | Request history and statistics |
| `serve` | Start the web interface |
| `monitor` | Read broker replies from your inbox (`--once`, `--watch`, `--days N`) |
| `pipeline` | Show which replies still need action |
| `confirm` | Click confirmation links from replies (`--pending`, `--url`, `--dry-run`) |
| `fill` | Fill opt-out web forms with browser automation (`--pending`, `--url`, `--headless=false --wait` for CAPTCHAs) |
| `cleanup-bounces` | Find bounced broker addresses (`--remove` to drop them) |

Global flags: `--config <file>` and `--brokers <file>` override the default config and broker database paths.

## Language

The interface is available in English and French.

- **Web UI**: follows your browser's `Accept-Language`; the EN/FR switch in the top bar pins a choice in a cookie for that browser.
- **CLI**: `--lang fr`, or `NOSPAM_LANG=fr`, or `options.language: fr` in the config file (asked by `init`, and set from the browser language when you finish the web setup wizard); otherwise `LANG`/`LC_ALL`.

Emails sent to brokers stay in English. To add a language, see [docs/i18n.md](docs/i18n.md).

## Configuration

Config lives at `~/.nospam/config.yaml` (see `config.example.yaml`). The file holds personal data, so keep it out of git; it is written with owner-only permissions.

```yaml
profile:
  first_name: Jane
  last_name: Doe
  email: jane@example.com
  # Optional, but helps brokers find your records
  address: "123 Main Street"
  city: "San Francisco"
  state: "CA"
  zip_code: "94102"
  country: "USA"
  phone: "+1-555-123-4567"
  date_of_birth: "1990-01-15"

email:
  provider: brevo         # or "smtp"
  from: jane@example.com  # a verified Brevo sender
  brevo:
    api_key: xkeysib-...  # or leave empty and export BREVO_API_KEY
  # smtp:
  #   host: smtp.gmail.com
  #   port: 465
  #   username: jane@gmail.com
  #   password: your-app-password
  #   use_tls: true

options:
  language: en            # CLI language: en or fr (empty = detect from LANG)
  template: generic       # gdpr, ccpa or generic
  rate_limit_ms: 2000     # delay between emails
  # regions: [us, global] # only target some regions
  # excluded_brokers: [spokeo, whitepages]

# Optional: read broker replies for monitor / pipeline / confirm / fill
inbox:
  enabled: true
  provider: gmail         # gmail, outlook or imap
  email: jane@gmail.com
  password: your-app-password
  auto_archive: true      # move processed replies to the NOSPAM.PM folder
```

Templates: **gdpr** (EU Article 17 right to erasure), **ccpa** (California Consumer Privacy Act) and **generic** (cites several laws, works anywhere; the default).

## Brokers

The database is `data/brokers.yaml`. Add entries with `bin/nospam add-broker` or by hand:

```yaml
- id: example-broker
  name: Example Broker
  email: privacy@example.com
  website: https://example.com
  opt_out_url: https://example.com/optout
  region: us               # us, eu or global
  category: people-search  # people-search, marketing or background-check
```

## Project layout

```
cmd/nospam/          CLI entry point
internal/broker/     Broker database loading and filtering
internal/config/     Configuration
internal/email/      Brevo and SMTP senders
internal/inbox/      IMAP monitoring and reply classification
internal/browser/    Confirmation links and form automation
internal/history/    SQLite request tracking
internal/i18n/       Message catalogs (en, fr) and locale resolution
internal/template/   Email templates
internal/web/        Web UI
data/brokers.yaml    Broker database
bin/build.sh         Release build script
```

## Contributing

Pull requests are welcome, especially new brokers, better template wording, and bug fixes.

## License and credits

MIT, inherited from [Eraser](https://github.com/digisamroc/eraser). This tool sends legitimate removal requests under existing privacy laws. It is not legal advice, not every broker must comply with every request, and response times vary.
