package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"

	"github.com/personalmedia/nospam/internal/config"
	"github.com/personalmedia/nospam/internal/i18n"
)

var (
	cfgFile    string
	brokerFile string
	dryRun     bool
	langFlag   string
)

// L is the CLI localizer. It is resolved in main() before the command tree is
// built, because cobra reads Short/Long/flag descriptions at construction time.
var L = i18n.Get(i18n.Default)

// version is stamped at build time by bin/build.sh via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	L = i18n.Get(preResolveLanguage(os.Args[1:]))
	config.Warn = func(err error) {
		fmt.Fprintln(os.Stderr, "⚠️  "+describeError(err))
	}

	root := newRootCommand(L)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, describeError(err))
		os.Exit(1)
	}
}

// preResolveLanguage looks at the raw arguments, the environment and the
// config file to pick the UI language before cobra parses anything.
func preResolveLanguage(args []string) string {
	fs := pflag.NewFlagSet("pre", pflag.ContinueOnError)
	fs.ParseErrorsWhitelist.UnknownFlags = true
	fs.SetOutput(io.Discard)
	lang := fs.String("lang", "", "")
	cfgPath := fs.String("config", "", "")
	_ = fs.Parse(args)

	path := *cfgPath
	if path == "" {
		path = config.DefaultConfigPath()
	}
	configLang := ""
	if data, err := os.ReadFile(path); err == nil {
		var cfg config.Config
		if yaml.Unmarshal(data, &cfg) == nil {
			configLang = cfg.Options.Language
		}
	}
	return i18n.ResolveCLI(*lang, configLang, os.Getenv)
}

// newRootCommand builds the whole command tree with texts in loc's language.
func newRootCommand(loc *i18n.Loc) *cobra.Command {
	root := &cobra.Command{
		Use:     "nospam",
		Short:   loc.T("cli.root.short"),
		Long:    loc.T("cli.root.long"),
		Version: version,
		// main() prints the (translated) error itself; cobra would otherwise
		// print an English "Error:" prefix plus the usage on every failure.
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().StringVar(&cfgFile, "config", "", loc.T("cli.flag.config"))
	root.PersistentFlags().StringVar(&brokerFile, "brokers", "", loc.T("cli.flag.brokers"))
	root.PersistentFlags().StringVar(&langFlag, "lang", "", loc.T("cli.flag.lang", m("Codes", strings.Join(i18n.Codes(), ", "))))
	root.Flags().BoolP("version", "v", false, loc.T("cli.flag.version"))

	root.AddCommand(initCmd())
	root.AddCommand(sendCmd())
	root.AddCommand(serveCmd())
	root.AddCommand(listBrokersCmd())
	root.AddCommand(statusCmd())
	root.AddCommand(addBrokerCmd())
	root.AddCommand(monitorCmd())
	root.AddCommand(pipelineCmd())
	root.AddCommand(fillCmd())
	root.AddCommand(confirmCmd())
	root.AddCommand(cleanupBouncesCmd())

	localizeCobra(root, loc)
	return root
}

// localizeCobra translates the chrome cobra generates itself: section headers
// of the usage output, the version line, the help flag and the built-in help
// and completion commands. Cobra's internal error messages ("unknown flag")
// stay English.
func localizeCobra(root *cobra.Command, loc *i18n.Loc) {
	headers := strings.NewReplacer(
		"Global Flags:", loc.T("cli.help.global_flags"),
		"Available Commands:", loc.T("cli.help.available_commands"),
		"Additional Commands:", loc.T("cli.help.additional_commands"),
		"Additional help topics:", loc.T("cli.help.additional_help"),
		"Aliases:", loc.T("cli.help.aliases"),
		"Examples:", loc.T("cli.help.examples"),
		"Usage:", loc.T("cli.help.usage"),
		"Flags:", loc.T("cli.help.flags"),
		`Use "{{.CommandPath}} [command] --help" for more information about a command.`,
		loc.T("cli.help.more_info", m("Command", "{{.CommandPath}}")),
	)
	root.SetUsageTemplate(headers.Replace(root.UsageTemplate()))
	root.SetVersionTemplate(loc.T("cli.help.version", m("Name", "{{.DisplayName}}", "Version", "{{.Version}}")) + "\n")

	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	for _, c := range append([]*cobra.Command{root}, root.Commands()...) {
		switch c.Name() {
		case "help":
			c.Short = loc.T("cli.help.help_short")
			c.Long = loc.T("cli.help.help_long", m("Command", root.Name()))
		case "completion":
			c.Short = loc.T("cli.help.completion_short")
		}
		if c.Flags().Lookup("help") == nil {
			c.Flags().BoolP("help", "h", false, loc.T("cli.flag.help"))
		}
	}
}

// describeError renders an error for the terminal, translating any
// config.ValidationError found in the chain while keeping the wrapping
// context around it.
func describeError(err error) string {
	text := err.Error()
	var ve *config.ValidationError
	if errors.As(err, &ve) {
		text = strings.Replace(text, ve.Error(), configError(ve), 1)
	}
	return text
}

// configError translates a validation error: "<field>: <translated reason>".
func configError(ve *config.ValidationError) string {
	return ve.Field + ": " + L.T("err.config."+ve.Code, ve.Data)
}

// wrapErr returns "<translated context>: <err>" preserving the chain.
func wrapErr(id string, err error) error {
	return fmt.Errorf("%s: %w", L.T(id), err)
}

// m builds a template-data map from alternating key/value arguments.
func m(kv ...any) map[string]any {
	data := make(map[string]any, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		data[kv[i].(string)] = kv[i+1]
	}
	return data
}

// say prints one translated line.
func say(id string, data ...map[string]any) { fmt.Println(L.T(id, data...)) }

// sayN prints one translated, pluralized line.
func sayN(id string, count int, data ...map[string]any) { fmt.Println(L.N(id, count, data...)) }

const separator = "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

// row is one "label: value" line of an aligned block.
type row struct {
	icon  string
	label string
	value any
}

// printRows prints label/value rows with the values aligned on a column
// computed from the longest translated label (rune-counted, so accents do
// not skew it). Icons stay in front of the label, outside the column.
func printRows(indent string, rows []row) {
	width := 0
	for _, r := range rows {
		if n := utf8.RuneCountInString(r.label); n > width {
			width = n
		}
	}
	for _, r := range rows {
		pad := strings.Repeat(" ", width-utf8.RuneCountInString(r.label))
		icon := ""
		if r.icon != "" {
			icon = r.icon + " "
		}
		fmt.Printf("%s%s%s%s%s %v\n", indent, icon, r.label, L.T("cli.common.colon"), pad, r.value)
	}
}

func resolveConfigPath() string {
	if cfgFile != "" {
		return cfgFile
	}
	return config.DefaultConfigPath()
}

func resolveBrokerPath() string {
	if brokerFile != "" {
		return brokerFile
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		exe = ""
	}
	return defaultBrokerPath(exe)
}

// defaultBrokerPath returns data/brokers.yaml in the working directory, or
// the copy shipped next to the executable when the working directory has
// none, so an unpacked release runs from anywhere.
func defaultBrokerPath(exe string) string {
	local := filepath.Join("data", "brokers.yaml")
	if _, err := os.Stat(local); err == nil || exe == "" {
		return local
	}
	shipped := filepath.Join(filepath.Dir(exe), local)
	if _, err := os.Stat(shipped); err == nil {
		return shipped
	}
	return local
}

// truncateString shortens s to maxLen runes for display.
func truncateString(s string, maxLen int) string {
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	r := []rune(s)
	return string(r[:maxLen-3]) + "..."
}
