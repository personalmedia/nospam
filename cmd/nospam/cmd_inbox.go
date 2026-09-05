package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/personalmedia/nospam/internal/broker"
	"github.com/personalmedia/nospam/internal/config"
	"github.com/personalmedia/nospam/internal/history"
	"github.com/personalmedia/nospam/internal/i18n"
	"github.com/personalmedia/nospam/internal/inbox"
)

func monitorCmd() *cobra.Command {
	var days int
	var once bool
	var watch bool

	cmd := &cobra.Command{
		Use:   "monitor",
		Short: L.T("cli.monitor.short"),
		Long:  L.T("cli.monitor.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMonitor(days, once, watch)
		},
	}

	cmd.Flags().IntVar(&days, "days", 7, L.T("cli.flag.days"))
	cmd.Flags().BoolVar(&once, "once", false, L.T("cli.flag.once"))
	cmd.Flags().BoolVar(&watch, "watch", false, L.T("cli.flag.watch"))

	return cmd
}

func pipelineCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pipeline",
		Short: L.T("cli.pipeline.short"),
		Long:  L.T("cli.pipeline.long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPipelineStatus()
		},
	}
}

func cleanupBouncesCmd() *cobra.Command {
	var (
		remove bool
		days   int
	)

	cmd := &cobra.Command{
		Use:     "cleanup-bounces",
		Short:   L.T("cli.bounces.short"),
		Long:    L.T("cli.bounces.long"),
		Example: L.T("cli.bounces.example"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCleanupBounces(remove, days)
		},
	}

	cmd.Flags().BoolVar(&remove, "remove", false, L.T("cli.flag.remove"))
	cmd.Flags().IntVar(&days, "days", 30, L.T("cli.flag.bounce_days"))

	return cmd
}

func runMonitor(days int, once bool, watch bool) error {
	cfg, err := config.Load(resolveConfigPath())
	if err != nil {
		return wrapErr("cli.err.load_config", err)
	}

	// Validate inbox config
	if err := cfg.ValidateInbox(); err != nil {
		say("cli.monitor.not_configured")
		fmt.Println()
		say("cli.monitor.howto")
		fmt.Println()
		fmt.Println("inbox:")
		fmt.Println("  enabled: true")
		fmt.Println("  provider: gmail")
		fmt.Println("  email: your-email@gmail.com")
		fmt.Printf("  password: your-app-password  # %s\n", L.T("cli.monitor.yaml_comment"))
		fmt.Println()
		say("cli.monitor.gmail_steps")
		say("cli.monitor.gmail_step1")
		say("cli.monitor.gmail_step2")
		say("cli.monitor.gmail_step3")
		return err
	}

	// Load brokers for domain matching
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

	// Create inbox monitor
	monitor := inbox.NewMonitor(cfg.Inbox, brokerDB.Brokers)

	// Connect to IMAP
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle signals for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		fmt.Println()
		say("cli.common.shutting_down")
		cancel()
	}()

	if err := monitor.Connect(ctx); err != nil {
		return wrapErr("cli.err.connect_inbox", err)
	}
	defer monitor.Disconnect()

	sayN("cli.monitor.start", days)
	fmt.Println()

	// Fetch emails from known broker domains
	emails, err := monitor.FetchBrokerEmails(ctx, days)
	if err != nil {
		return wrapErr("cli.err.fetch_emails", err)
	}

	if len(emails) == 0 {
		say("cli.monitor.none")
		if !watch {
			return nil
		}
	}

	// Classify and process each email
	sayN("cli.monitor.found", len(emails))
	fmt.Println()

	var responses []inbox.ClassifiedResponse
	for _, email := range emails {
		classified := inbox.ClassifyResponse(&email)
		responses = append(responses, classified)

		// Store in database
		brokerResp := &history.BrokerResponse{
			BrokerID:     email.BrokerID,
			BrokerName:   email.BrokerName,
			ResponseType: string(classified.Type),
			EmailFrom:    email.From,
			EmailSubject: email.Subject,
			FormURL:      classified.FormURL,
			ConfirmURL:   classified.ConfirmURL,
			Confidence:   classified.Confidence,
			NeedsReview:  classified.NeedsReview,
			ReceivedAt:   email.ReceivedAt,
		}

		if err := store.AddBrokerResponse(brokerResp); err != nil {
			say("cli.monitor.store_failed", m("Error", err))
		}

		// Update pipeline status for the broker
		var pipelineStatus history.PipelineStatus
		switch classified.Type {
		case inbox.ResponseSuccess:
			pipelineStatus = history.PipelineConfirmed
		case inbox.ResponseFormRequired:
			pipelineStatus = history.PipelineFormRequired
		case inbox.ResponseConfirmationRequired:
			pipelineStatus = history.PipelineAwaitingConfirmation
		case inbox.ResponseRejected:
			pipelineStatus = history.PipelineRejected
		case inbox.ResponsePending:
			pipelineStatus = history.PipelineAwaitingResponse
		default:
			pipelineStatus = history.PipelineAwaitingResponse
		}

		// Ignore the error: there may be no matching record yet.
		_ = store.UpdatePipelineStatus(email.BrokerID, pipelineStatus)

		// Print summary
		printClassifiedResponse(classified)
	}

	// Archive processed emails if enabled
	if cfg.Inbox.AutoArchive && len(emails) > 0 {
		archiveFolder := cfg.Inbox.ArchiveFolder

		// Ensure archive folder exists
		if err := monitor.EnsureFolderExists(archiveFolder); err != nil {
			say("cli.monitor.archive_folder_failed", m("Error", err))
		} else {
			// Collect UIDs to archive
			var uidsToArchive []uint32
			for _, email := range emails {
				if email.UID > 0 {
					uidsToArchive = append(uidsToArchive, email.UID)
				}
			}

			if len(uidsToArchive) > 0 {
				if err := monitor.ArchiveEmails(uidsToArchive, archiveFolder); err != nil {
					say("cli.monitor.archive_failed", m("Error", err))
				} else {
					sayN("cli.monitor.archived", len(uidsToArchive), m("Folder", archiveFolder))
				}
			}
		}
	}

	// Print summary
	summary := inbox.SummarizeResponses(responses)
	fmt.Println()
	fmt.Println(separator)
	say("cli.monitor.summary")
	printRows("  ", []row{
		{label: L.T("cli.monitor.sum_total"), value: summary.Total},
		{icon: "✅", label: L.T("cli.monitor.sum_success"), value: summary.Success},
		{icon: "📝", label: L.T("cli.monitor.sum_form"), value: summary.FormRequired},
		{icon: "🔗", label: L.T("cli.monitor.sum_confirm"), value: summary.ConfirmRequired},
		{icon: "❌", label: L.T("cli.monitor.sum_rejected"), value: summary.Rejected},
		{icon: "⏳", label: L.T("cli.monitor.sum_pending"), value: summary.Pending},
		{icon: "❓", label: L.T("cli.monitor.sum_unknown"), value: summary.Unknown},
		{icon: "👁️ ", label: L.T("cli.monitor.sum_review"), value: summary.NeedReview},
	})

	if once {
		return nil
	}

	// Watch for new emails if requested
	if watch {
		fmt.Println()
		say("cli.monitor.watching")

		err := monitor.WatchForNewEmails(ctx, func(email inbox.Email) {
			fmt.Println()
			say("cli.monitor.new_email", m("Broker", email.BrokerName, "From", email.From))

			classified := inbox.ClassifyResponse(&email)
			printClassifiedResponse(classified)

			// Store response
			brokerResp := &history.BrokerResponse{
				BrokerID:     email.BrokerID,
				BrokerName:   email.BrokerName,
				ResponseType: string(classified.Type),
				EmailFrom:    email.From,
				EmailSubject: email.Subject,
				FormURL:      classified.FormURL,
				ConfirmURL:   classified.ConfirmURL,
				Confidence:   classified.Confidence,
				NeedsReview:  classified.NeedsReview,
				ReceivedAt:   email.ReceivedAt,
			}
			_ = store.AddBrokerResponse(brokerResp)
		})

		if err != nil && err != context.Canceled {
			return wrapErr("cli.err.watch", err)
		}
	}

	return nil
}

func printClassifiedResponse(r inbox.ClassifiedResponse) {
	var icon string
	switch r.Type {
	case inbox.ResponseSuccess:
		icon = "✅"
	case inbox.ResponseFormRequired:
		icon = "📝"
	case inbox.ResponseConfirmationRequired:
		icon = "🔗"
	case inbox.ResponseRejected:
		icon = "❌"
	case inbox.ResponsePending:
		icon = "⏳"
	default:
		icon = "❓"
	}

	fmt.Printf("%s %s - %s\n", icon, r.Email.BrokerName, i18n.Label(L, "response", string(r.Type)))
	say("cli.response.subject", m("Subject", r.Email.Subject))

	if r.FormURL != "" {
		say("cli.response.form_url", m("URL", r.FormURL))
	}
	if r.ConfirmURL != "" {
		say("cli.response.confirm_url", m("URL", r.ConfirmURL))
	}
	if r.NeedsReview {
		say("cli.response.confidence", m("Percent", fmt.Sprintf("%.0f", r.Confidence*100)))
	}
}

func runPipelineStatus() error {
	store, err := history.NewStore(history.DefaultDBPath())
	if err != nil {
		return wrapErr("cli.err.open_history", err)
	}
	defer store.Close()

	say("cli.pipeline.title")
	fmt.Println(separator)
	fmt.Println()

	// Get pipeline stats
	pipelineStats, err := store.GetPipelineStats()
	if err != nil {
		return wrapErr("cli.err.get_pipeline_stats", err)
	}

	say("cli.pipeline.stages")
	stages := []struct {
		icon   string
		status history.PipelineStatus
	}{
		{"📧", history.PipelineEmailSent},
		{"⏳", history.PipelineAwaitingResponse},
		{"📝", history.PipelineFormRequired},
		{"✏️ ", history.PipelineFormFilled},
		{"🤖", history.PipelineAwaitingCaptcha},
		{"✅", history.PipelineCaptchaSolved},
		{"🔗", history.PipelineAwaitingConfirmation},
		{"✅", history.PipelineConfirmed},
		{"❌", history.PipelineRejected},
		{"💥", history.PipelineFailed},
	}
	rows := make([]row, 0, len(stages))
	for _, s := range stages {
		rows = append(rows, row{icon: s.icon, label: i18n.Label(L, "pipeline", string(s.status)), value: pipelineStats[s.status]})
	}
	printRows("  ", rows)

	// Get response stats
	responseStats, err := store.GetResponseStats()
	if err != nil {
		fmt.Println()
		say("cli.pipeline.response_stats_failed", m("Error", err))
	} else if len(responseStats) > 0 {
		fmt.Println()
		say("cli.pipeline.responses")
		rows := make([]row, 0, len(responseStats))
		for responseType, count := range responseStats {
			rows = append(rows, row{label: i18n.Label(L, "response", responseType), value: count})
		}
		printRows("  ", rows)
	}

	// Get pending tasks
	pending, completed, skipped, err := store.GetPendingTaskStats()
	if err != nil {
		fmt.Println()
		say("cli.pipeline.task_stats_failed", m("Error", err))
	} else if pending+completed+skipped > 0 {
		fmt.Println()
		say("cli.pipeline.tasks")
		printRows("  ", []row{
			{icon: "⏳", label: L.T("cli.pipeline.task_pending"), value: pending},
			{icon: "✅", label: L.T("cli.pipeline.task_completed"), value: completed},
			{icon: "⏭️ ", label: L.T("cli.pipeline.task_skipped"), value: skipped},
		})
	}

	// Show actionable items
	tasks, err := store.GetPendingTasks("", "pending")
	if err == nil && len(tasks) > 0 {
		fmt.Println()
		say("cli.pipeline.action")
		for _, task := range tasks {
			fmt.Printf("  • %s [%s] - %s\n", task.BrokerName, i18n.Label(L, "task_type", string(task.TaskType)), task.FormURL)
		}
	}

	return nil
}

func runCleanupBounces(remove bool, days int) error {
	// Load config
	cfg, err := config.Load(resolveConfigPath())
	if err != nil {
		return wrapErr("cli.err.load_config", err)
	}

	// Check if inbox is configured
	if !cfg.Inbox.Enabled {
		return fmt.Errorf("%s", L.T("cli.err.inbox_not_configured"))
	}

	// Load broker database
	brokerPath := resolveBrokerPath()
	brokerDB, err := broker.LoadFromFile(brokerPath)
	if err != nil {
		return wrapErr("cli.err.load_brokers", err)
	}

	say("cli.bounces.title")
	fmt.Println(separator)
	fmt.Println()

	// Create inbox monitor
	monitor := inbox.NewMonitor(cfg.Inbox, brokerDB.Brokers)

	// Connect
	ctx := context.Background()
	if err := monitor.Connect(ctx); err != nil {
		return wrapErr("cli.err.connect_inbox", err)
	}
	defer monitor.Disconnect()

	// Fetch bounce emails
	bounceEmails, err := monitor.FetchBounceEmails(ctx, days)
	if err != nil {
		return wrapErr("cli.err.fetch_bounces", err)
	}

	if len(bounceEmails) == 0 {
		say("cli.bounces.none")
		return nil
	}

	sayN("cli.bounces.found", len(bounceEmails))
	fmt.Println()

	// Track brokers to remove
	type bouncedBroker struct {
		email      string
		broker     *broker.Broker
		subject    string
		receivedAt time.Time
	}
	var bouncedBrokers []bouncedBroker

	for _, email := range bounceEmails {
		// Extract the bounced recipient
		bouncedRecipient := inbox.ExtractBouncedRecipient(&email)
		if bouncedRecipient == "" {
			say("cli.bounces.extract_failed", m("Subject", email.Subject))
			continue
		}

		// Find the broker
		b := brokerDB.FindByEmail(bouncedRecipient)
		if b == nil {
			say("cli.bounces.not_found", m("Email", bouncedRecipient))
			continue
		}

		fmt.Printf("❌ %s\n", bouncedRecipient)
		say("cli.bounces.broker", m("Name", b.Name, "ID", b.ID))
		say("cli.bounces.subject", m("Subject", truncateString(email.Subject, 60)))
		say("cli.bounces.date", m("Date", i18n.FormatDate(L, email.ReceivedAt)))
		fmt.Println()

		bouncedBrokers = append(bouncedBrokers, bouncedBroker{
			email:      bouncedRecipient,
			broker:     b,
			subject:    email.Subject,
			receivedAt: email.ReceivedAt,
		})
	}

	if len(bouncedBrokers) == 0 {
		say("cli.bounces.nothing_to_remove")
		return nil
	}

	fmt.Println(separator)

	if !remove {
		fmt.Println()
		sayN("cli.bounces.summary", len(bouncedBrokers))
		say("cli.bounces.remove_hint")
		return nil
	}

	// Remove the brokers
	fmt.Println()
	sayN("cli.bounces.removing", len(bouncedBrokers))
	fmt.Println()

	removed := 0
	for _, bb := range bouncedBrokers {
		if brokerDB.RemoveByEmail(bb.email) != nil {
			say("cli.bounces.removed", m("Name", bb.broker.Name, "Email", bb.email))
			removed++
		}
	}

	// Save with backup
	if err := brokerDB.SaveWithBackup(brokerPath); err != nil {
		return wrapErr("cli.err.save_broker_db", err)
	}

	fmt.Println()
	fmt.Println(separator)
	sayN("cli.bounces.removed_total", removed)
	say("cli.bounces.backup", m("Path", brokerPath+".bak"))

	return nil
}
