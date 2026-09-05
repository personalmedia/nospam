package main

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/personalmedia/nospam/internal/broker"
	"github.com/personalmedia/nospam/internal/config"
	"github.com/personalmedia/nospam/internal/email"
	"github.com/personalmedia/nospam/internal/history"
	"github.com/personalmedia/nospam/internal/i18n"
	"github.com/personalmedia/nospam/internal/template"
)

func sendCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "send",
		Short: L.T("cli.send.short"),
		Long:  L.T("cli.send.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSend()
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false, L.T("cli.flag.dry_run"))

	return cmd
}

func listBrokersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list-brokers",
		Short: L.T("cli.list.short"),
		Long:  L.T("cli.list.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListBrokers()
		},
	}
}

func statusCmd() *cobra.Command {
	var limit int

	cmd := &cobra.Command{
		Use:   "status",
		Short: L.T("cli.status.short"),
		Long:  L.T("cli.status.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatus(limit)
		},
	}

	cmd.Flags().IntVar(&limit, "limit", 20, L.T("cli.flag.limit"))

	return cmd
}

func runSend() error {
	cfg, err := config.Load(resolveConfigPath())
	if err != nil {
		return wrapErr("cli.err.load_config", err)
	}

	if err := cfg.Validate(); err != nil {
		return wrapErr("cli.err.invalid_config", err)
	}

	// Override dry-run from command line
	if dryRun {
		cfg.Options.DryRun = true
	}

	brokerDB, err := broker.LoadFromFile(resolveBrokerPath())
	if err != nil {
		return wrapErr("cli.err.load_brokers", err)
	}

	// Filter brokers
	brokers := brokerDB.Filter(cfg.Options.Regions, cfg.Options.ExcludedBrokers)
	if len(brokers) == 0 {
		say("cli.send.no_brokers")
		return nil
	}

	// Initialize template engine
	tmplEngine, err := template.NewEngine()
	if err != nil {
		return wrapErr("cli.err.init_templates", err)
	}

	// Initialize email sender (unless dry-run)
	var sender email.Sender
	if !cfg.Options.DryRun {
		sender, err = email.NewSender(cfg.Email)
		if err != nil {
			return wrapErr("cli.err.init_sender", err)
		}
	}

	// Initialize history store
	store, err := history.NewStore(history.DefaultDBPath())
	if err != nil {
		return wrapErr("cli.err.init_history", err)
	}
	defer store.Close()

	// Process brokers
	if cfg.Options.DryRun {
		say("cli.send.dry_run_banner")
		fmt.Println()
	}

	sayN("cli.send.processing", len(brokers))
	fmt.Println()

	successCount := 0
	failCount := 0

	for i, b := range brokers {
		fmt.Printf("[%d/%d] %s (%s)\n", i+1, len(brokers), b.Name, b.Email)

		// Render email
		emailMsg, err := tmplEngine.Render(cfg.Options.Template, cfg.Profile, b)
		if err != nil {
			say("cli.send.render_failed", m("Error", err))
			failCount++
			continue
		}

		if cfg.Options.DryRun {
			say("cli.send.would_send", m("Subject", emailMsg.Subject))
			say("cli.send.to", m("Email", b.Email))
			successCount++
		} else {
			// Send email
			msg := email.Message{
				To:      b.Email,
				From:    cfg.Email.From,
				Subject: emailMsg.Subject,
				Body:    emailMsg.Body,
			}

			ctx := context.WithValue(context.Background(), "sequence", i)
			result := sender.Send(ctx, msg)

			// Record in history
			record := &history.Record{
				BrokerID:   b.ID,
				BrokerName: b.Name,
				Email:      b.Email,
				Template:   cfg.Options.Template,
				SentAt:     time.Now(),
			}

			if result.Success {
				record.Status = history.StatusSent
				record.MessageID = result.MessageID
				say("cli.send.sent")
				successCount++
			} else {
				record.Status = history.StatusFailed
				record.Error = result.Error.Error()
				say("cli.send.failed", m("Error", result.Error))
				failCount++
			}

			if err := store.Add(record); err != nil {
				say("cli.send.history_failed", m("Error", err))
			}

			// Rate limiting
			if i < len(brokers)-1 {
				time.Sleep(time.Duration(cfg.Options.RateLimitMs) * time.Millisecond)
			}
		}
	}

	fmt.Println()
	fmt.Println(separator)
	if cfg.Options.DryRun {
		sayN("cli.send.dry_run_done", successCount)
	} else {
		say("cli.send.done", m("Sent", successCount, "Failed", failCount))
	}

	return nil
}

func runListBrokers() error {
	brokerDB, err := broker.LoadFromFile(resolveBrokerPath())
	if err != nil {
		return wrapErr("cli.err.load_brokers", err)
	}

	say("cli.list.title", m("Count", len(brokerDB.Brokers)))
	fmt.Println(separator)

	for _, b := range brokerDB.Brokers {
		fmt.Printf("\n%s [%s]\n", b.Name, b.ID)
		fmt.Printf("  📧 %s\n", b.Email)
		if b.Website != "" {
			fmt.Printf("  🌐 %s\n", b.Website)
		}
		if b.OptOutURL != "" {
			say("cli.list.opt_out", m("URL", b.OptOutURL))
		}
		say("cli.list.region", m("Region", i18n.Label(L, "region", b.Region)))
		if b.Category != "" {
			say("cli.list.category", m("Category", i18n.Label(L, "category", b.Category)))
		}
	}

	return nil
}

func runStatus(limit int) error {
	store, err := history.NewStore(history.DefaultDBPath())
	if err != nil {
		return wrapErr("cli.err.open_history", err)
	}
	defer store.Close()

	// Get overall stats
	total, sent, failed, err := store.GetStats()
	if err != nil {
		return wrapErr("cli.err.get_stats", err)
	}

	// Get monthly stats
	monthlySent, monthlyFailed, err := store.GetMonthlyStats()
	if err != nil {
		return wrapErr("cli.err.get_monthly_stats", err)
	}

	say("cli.status.title")
	fmt.Println(separator)
	fmt.Println()
	say("cli.status.all_time")
	printRows("  ", []row{
		{label: L.T("cli.status.total"), value: total},
		{label: L.T("cli.status.sent"), value: sent},
		{label: L.T("cli.status.failed"), value: failed},
	})
	fmt.Println()
	say("cli.status.this_month")
	printRows("  ", []row{
		{label: L.T("cli.status.sent"), value: monthlySent},
		{label: L.T("cli.status.failed"), value: monthlyFailed},
	})

	// Get recent requests
	records, err := store.GetRecentRequests(limit)
	if err != nil {
		return wrapErr("cli.err.get_recent", err)
	}

	if len(records) > 0 {
		fmt.Println()
		say("cli.status.recent", m("Count", limit))
		fmt.Println(separator)

		for _, r := range records {
			status := "✅"
			if r.Status == history.StatusFailed {
				status = "❌"
			}
			fmt.Printf("%s %s - %s (%s)\n",
				status,
				i18n.FormatDateTime(L, r.SentAt),
				r.BrokerName,
				r.Template,
			)
			if r.Error != "" {
				say("cli.status.error", m("Error", r.Error))
			}
		}
	}

	return nil
}
