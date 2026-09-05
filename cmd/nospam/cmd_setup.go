package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/personalmedia/nospam/internal/broker"
	"github.com/personalmedia/nospam/internal/config"
	"github.com/personalmedia/nospam/internal/history"
	"github.com/personalmedia/nospam/internal/i18n"
	"github.com/personalmedia/nospam/internal/template"
	"github.com/personalmedia/nospam/internal/web"
)

func initCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: L.T("cli.init.short"),
		Long:  L.T("cli.init.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit()
		},
	}
}

func addBrokerCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add-broker",
		Short: L.T("cli.add.short"),
		Long:  L.T("cli.add.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAddBroker()
		},
	}
}

func serveCmd() *cobra.Command {
	var port int

	cmd := &cobra.Command{
		Use:   "serve",
		Short: L.T("cli.serve.short"),
		Long:  L.T("cli.serve.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServe(port)
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 8189, L.T("cli.flag.port"))

	return cmd
}

func runInit() error {
	reader := bufio.NewReader(os.Stdin)

	say("cli.init.title")
	fmt.Println("==============================")
	fmt.Println()

	cfg := &config.Config{}

	// Language for this CLI, defaulting to the one detected for this run.
	cfg.Options.Language = L.Lang()
	if v := prompt(reader, L.T("cli.prompt.language", m("Codes", strings.Join(i18n.Codes(), "/"), "Default", L.Lang()))); i18n.IsSupported(v) {
		cfg.Options.Language = i18n.Normalize(v)
		L = i18n.Get(cfg.Options.Language)
	}
	fmt.Println()

	// Profile
	say("cli.init.profile_title")
	fmt.Println()

	cfg.Profile.FirstName = prompt(reader, L.T("cli.prompt.first_name"))
	cfg.Profile.LastName = prompt(reader, L.T("cli.prompt.last_name"))
	cfg.Profile.Email = prompt(reader, L.T("cli.prompt.email"))
	cfg.Profile.Address = prompt(reader, L.T("cli.prompt.address"))
	cfg.Profile.City = prompt(reader, L.T("cli.prompt.city"))
	cfg.Profile.State = prompt(reader, L.T("cli.prompt.state"))
	cfg.Profile.ZipCode = prompt(reader, L.T("cli.prompt.zip"))
	cfg.Profile.Country = prompt(reader, L.T("cli.prompt.country"))
	cfg.Profile.Phone = prompt(reader, L.T("cli.prompt.phone"))

	fmt.Println()
	say("cli.init.email_title")
	fmt.Println()

	cfg.Email.From = cfg.Profile.Email

	say("cli.init.provider_title")
	say("cli.init.provider_brevo")
	say("cli.init.provider_smtp")
	providerChoice := prompt(reader, L.T("cli.prompt.choose", m("Default", "1")))
	if providerChoice == "2" {
		cfg.Email.Provider = "smtp"
		fmt.Println()
		say("cli.init.smtp_title")
		say("cli.init.smtp_help")
		fmt.Println()
		cfg.Email.SMTP.Host = "smtp.gmail.com"
		cfg.Email.SMTP.Port = 465
		cfg.Email.SMTP.UseTLS = true
		cfg.Email.SMTP.Username = prompt(reader, L.T("cli.prompt.gmail_address"))
		cfg.Email.SMTP.Password = prompt(reader, L.T("cli.prompt.app_password"))
	} else {
		cfg.Email.Provider = "brevo"
		fmt.Println()
		say("cli.init.brevo_title")
		say("cli.init.brevo_help1")
		say("cli.init.brevo_help2", m("Env", config.BrevoAPIKeyEnv))
		say("cli.init.brevo_help3")
		fmt.Println()
		cfg.Email.Brevo.APIKey = prompt(reader, L.T("cli.prompt.api_key"))
		if from := prompt(reader, L.T("cli.prompt.from_address", m("Default", cfg.Email.From))); from != "" {
			cfg.Email.From = from
		}
	}

	fmt.Println()
	say("cli.init.options_title")
	fmt.Println()

	templateChoice := prompt(reader, L.T("cli.prompt.template", m("Default", "generic")))
	if templateChoice == "" {
		templateChoice = "generic"
	}
	cfg.Options.Template = templateChoice
	cfg.Options.RateLimitMs = 2000

	configPath := resolveConfigPath()
	if err := config.Save(configPath, cfg); err != nil {
		return wrapErr("cli.err.save_config", err)
	}

	fmt.Println()
	say("cli.init.saved", m("Path", configPath))
	fmt.Println()
	say("cli.init.next_steps")
	say("cli.init.next1")
	say("cli.init.next2")
	say("cli.init.next3")
	say("cli.init.next4")

	return nil
}

func runAddBroker() error {
	reader := bufio.NewReader(os.Stdin)

	say("cli.add.title")
	fmt.Println(separator)
	fmt.Println()

	b := broker.Broker{
		Name: prompt(reader, L.T("cli.prompt.broker_name")),
	}
	b.ID = strings.ToLower(strings.ReplaceAll(b.Name, " ", "-"))
	b.Email = prompt(reader, L.T("cli.prompt.broker_email"))
	b.Website = prompt(reader, L.T("cli.prompt.broker_website"))
	b.OptOutURL = prompt(reader, L.T("cli.prompt.broker_optout"))
	b.Region = prompt(reader, L.T("cli.prompt.broker_region"))
	b.Category = prompt(reader, L.T("cli.prompt.broker_category"))

	// Load existing brokers
	brokerPath := brokerFile
	if brokerPath == "" {
		brokerPath = "data/brokers.yaml"
	}

	var brokerDB *broker.BrokerDatabase
	if _, err := os.Stat(brokerPath); os.IsNotExist(err) {
		brokerDB = &broker.BrokerDatabase{}
	} else {
		var err error
		brokerDB, err = broker.LoadFromFile(brokerPath)
		if err != nil {
			return wrapErr("cli.err.load_brokers", err)
		}
	}

	if err := brokerDB.Add(b); err != nil {
		return err
	}

	if err := brokerDB.Save(brokerPath); err != nil {
		return wrapErr("cli.err.save_brokers", err)
	}

	fmt.Println()
	say("cli.add.done", m("Name", b.Name))

	return nil
}

func runServe(port int) error {
	configPath := resolveConfigPath()
	var cfg *config.Config
	if _, err := os.Stat(configPath); err == nil {
		cfg, err = config.Load(configPath)
		if err != nil {
			say("cli.serve.config_failed", m("Error", describeError(err)))
			say("cli.serve.reconfigure")
			cfg = nil
		}
	}

	brokerDB, err := broker.LoadFromFile(resolveBrokerPath())
	if err != nil {
		return wrapErr("cli.err.load_brokers", err)
	}

	// Initialize history store
	store, err := history.NewStore(history.DefaultDBPath())
	if err != nil {
		return wrapErr("cli.err.init_history", err)
	}
	defer store.Close()

	// Initialize email template engine
	tmplEngine, err := template.NewEngine()
	if err != nil {
		return wrapErr("cli.err.init_templates", err)
	}

	// Create and start web server
	server, err := web.NewServer(port, cfg, configPath, brokerDB, store, tmplEngine)
	if err != nil {
		return wrapErr("cli.err.create_server", err)
	}

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println()
		say("cli.common.shutting_down")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()

	return server.Start()
}

func prompt(reader *bufio.Reader, message string) string {
	fmt.Print(message)
	input, err := reader.ReadString('\n')
	if err != nil {
		return ""
	}
	return strings.TrimSpace(input)
}
