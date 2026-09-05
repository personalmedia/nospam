package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/personalmedia/nospam/internal/broker"
	"github.com/personalmedia/nospam/internal/browser"
	"github.com/personalmedia/nospam/internal/config"
	"github.com/personalmedia/nospam/internal/history"
	"github.com/personalmedia/nospam/internal/i18n"
)

// target is one URL to act on, optionally tied to a broker.
type target struct {
	BrokerID string
	URL      string
}

func fillCmd() *cobra.Command {
	var brokerID string
	var formURL string
	var headless bool
	var autoSubmit bool
	var screenshotDir string
	var pending bool
	var waitForCaptcha bool

	cmd := &cobra.Command{
		Use:     "fill",
		Short:   L.T("cli.fill.short"),
		Long:    L.T("cli.fill.long"),
		Example: L.T("cli.fill.example"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFill(brokerID, formURL, headless, autoSubmit, screenshotDir, pending, waitForCaptcha)
		},
	}

	cmd.Flags().StringVar(&brokerID, "broker", "", L.T("cli.flag.fill_broker"))
	cmd.Flags().StringVar(&formURL, "url", "", L.T("cli.flag.fill_url"))
	cmd.Flags().BoolVar(&headless, "headless", true, L.T("cli.flag.headless"))
	cmd.Flags().BoolVar(&autoSubmit, "submit", false, L.T("cli.flag.submit"))
	cmd.Flags().StringVar(&screenshotDir, "screenshots", "", L.T("cli.flag.screenshots"))
	cmd.Flags().BoolVar(&pending, "pending", false, L.T("cli.flag.fill_pending"))
	cmd.Flags().BoolVar(&waitForCaptcha, "wait", false, L.T("cli.flag.wait"))

	return cmd
}

func confirmCmd() *cobra.Command {
	var confirmURL string
	var brokerID string
	var pending bool
	var validateDomain bool
	var dryRun bool

	cmd := &cobra.Command{
		Use:     "confirm",
		Short:   L.T("cli.confirm.short"),
		Long:    L.T("cli.confirm.long"),
		Example: L.T("cli.confirm.example"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfirm(confirmURL, brokerID, pending, validateDomain, dryRun)
		},
	}

	cmd.Flags().StringVar(&confirmURL, "url", "", L.T("cli.flag.confirm_url"))
	cmd.Flags().StringVar(&brokerID, "broker", "", L.T("cli.flag.confirm_broker"))
	cmd.Flags().BoolVar(&pending, "pending", false, L.T("cli.flag.confirm_pending"))
	cmd.Flags().BoolVar(&validateDomain, "validate-domain", true, L.T("cli.flag.validate_domain"))
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, L.T("cli.flag.confirm_dry_run"))

	return cmd
}

// captchaLabel translates a CAPTCHA type code into its description.
func captchaLabel(kind string) string {
	if kind == "" {
		kind = "none"
	}
	if L.Has("captcha." + kind) {
		return L.T("captcha." + kind)
	}
	return kind
}

func runFill(brokerID, formURL string, headless, autoSubmit bool, screenshotDir string, pending bool, waitForCaptcha bool) error {
	// Load config for profile data
	cfg, err := config.Load(resolveConfigPath())
	if err != nil {
		return wrapErr("cli.err.load_config", err)
	}

	// Set default screenshot directory
	if screenshotDir == "" {
		home, _ := os.UserHomeDir()
		screenshotDir = filepath.Join(home, ".nospam", "screenshots")
	}

	// Initialize history store
	store, err := history.NewStore(history.DefaultDBPath())
	if err != nil {
		return wrapErr("cli.err.init_history", err)
	}
	defer store.Close()

	// Create browser config
	browserCfg := browser.DefaultConfig()
	browserCfg.Headless = headless
	browserCfg.ScreenshotDir = screenshotDir
	if cfg.Pipeline.BrowserTimeoutSec > 0 {
		browserCfg.Timeout = time.Duration(cfg.Pipeline.BrowserTimeoutSec) * time.Second
	}

	// Set up wait for CAPTCHA if requested
	if waitForCaptcha {
		if headless {
			say("cli.fill.wait_warning")
		}
		browserCfg.WaitForUser = true
		browserCfg.Timeout = 5 * time.Minute // Longer timeout when waiting for user
		browserCfg.OnCaptcha = func(info browser.CaptchaInfo, formPrefilled bool) {
			if formPrefilled {
				say("cli.fill.captcha_form", m("Captcha", captchaLabel(info.Type)))
				say("cli.fill.captcha_prefilled")
			} else {
				say("cli.fill.captcha_blocking", m("Captcha", captchaLabel(info.Type)))
				say("cli.fill.captcha_solve")
			}
		}
		browserCfg.WaitCallback = func() error {
			fmt.Println()
			say("cli.fill.captcha_pause")
			say("cli.fill.press_enter")
			fmt.Println()
			reader := bufio.NewReader(os.Stdin)
			_, err := reader.ReadString('\n')
			return err
		}
	}

	// Create browser instance
	b, err := browser.New(browserCfg, &cfg.Profile)
	if err != nil {
		return wrapErr("cli.err.create_browser", err)
	}
	defer b.Close()

	say("cli.fill.title")
	fmt.Println(separator)
	fmt.Println()

	// Determine what to fill
	var formsToFill []target

	if formURL != "" {
		formsToFill = append(formsToFill, target{BrokerID: brokerID, URL: formURL})
	} else if brokerID != "" {
		// Get URL for specific broker from pipeline
		responses, err := store.GetBrokerResponses("form_required", false, 100)
		if err != nil {
			return wrapErr("cli.err.get_responses", err)
		}

		found := false
		for _, resp := range responses {
			if resp.BrokerID == brokerID && resp.FormURL != "" {
				formsToFill = append(formsToFill, target{BrokerID: resp.BrokerID, URL: resp.FormURL})
				found = true
				break
			}
		}

		if !found {
			return fmt.Errorf("%s", L.T("cli.err.no_form_url", m("Broker", brokerID)))
		}
	} else if pending {
		// Get all pending forms
		responses, err := store.GetBrokerResponses("form_required", false, 100)
		if err != nil {
			return wrapErr("cli.err.get_responses", err)
		}

		for _, resp := range responses {
			if resp.FormURL != "" {
				formsToFill = append(formsToFill, target{BrokerID: resp.BrokerID, URL: resp.FormURL})
			}
		}

		if len(formsToFill) == 0 {
			say("cli.fill.none")
			return nil
		}
	} else {
		return fmt.Errorf("%s", L.T("cli.err.no_target"))
	}

	say("cli.fill.count", m("Count", len(formsToFill)))
	fmt.Println()

	// Process each form
	for i, form := range formsToFill {
		say("cli.fill.processing", m("Index", i+1, "Total", len(formsToFill), "URL", form.URL))

		if form.BrokerID != "" {
			say("cli.common.broker", m("Broker", form.BrokerID))
		}

		result, err := b.NavigateAndFill(form.URL, form.BrokerID, autoSubmit)
		if err != nil {
			say("cli.common.error", m("Error", err))
			continue
		}

		// Print result
		if len(result.FieldsFilled) > 0 {
			say("cli.fill.filled", m("Fields", strings.Join(result.FieldsFilled, ", ")))
		}
		if len(result.FieldsMissing) > 0 {
			say("cli.fill.missing", m("Fields", strings.Join(result.FieldsMissing, ", ")))
		}

		if result.CaptchaFound {
			say("cli.fill.captcha", m("Captcha", captchaLabel(result.CaptchaType)))

			// Store profile data as JSON for the helper page
			profileData := map[string]string{
				"email":     cfg.Profile.Email,
				"firstName": cfg.Profile.FirstName,
				"lastName":  cfg.Profile.LastName,
				"phone":     cfg.Profile.Phone,
				"address":   cfg.Profile.Address,
				"city":      cfg.Profile.City,
				"state":     cfg.Profile.State,
				"zipCode":   cfg.Profile.ZipCode,
				"country":   cfg.Profile.Country,
			}
			profileJSON, _ := json.Marshal(profileData)

			// Create pending task for CAPTCHA
			task := &history.PendingTask{
				BrokerID:     form.BrokerID,
				BrokerName:   form.BrokerID, // Will need broker lookup for proper name
				TaskType:     history.TaskCaptcha,
				FormURL:      form.URL,
				BrowserState: string(profileJSON), // Store profile data for helper page
				Status:       "pending",
			}
			if result.ScreenshotPath != "" {
				task.ScreenshotPath = result.ScreenshotPath
			}

			if err := store.AddPendingTask(task); err != nil {
				say("cli.fill.task_failed", m("Error", err))
			} else {
				say("cli.fill.task_created")
			}

			// Update pipeline status
			_ = store.UpdatePipelineStatus(form.BrokerID, history.PipelineAwaitingCaptcha)
		} else if result.SubmitAttempted {
			say("cli.fill.submitted")
			_ = store.UpdatePipelineStatus(form.BrokerID, history.PipelineFormFilled)
		} else if result.Success {
			say("cli.fill.filled_only")
			_ = store.UpdatePipelineStatus(form.BrokerID, history.PipelineFormFilled)
		}

		if result.ScreenshotPath != "" {
			say("cli.fill.screenshot", m("Path", result.ScreenshotPath))
		}

		fmt.Println()

		// Small delay between forms to be respectful
		if i < len(formsToFill)-1 {
			time.Sleep(2 * time.Second)
		}
	}

	fmt.Println(separator)
	sayN("cli.fill.done", len(formsToFill))

	return nil
}

func runConfirm(confirmURL, brokerID string, pending, validateDomain, dryRun bool) error {
	// Load brokers for domain validation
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

	// Build list of broker domains for validation
	var brokerDomains []string
	for _, b := range brokerDB.Brokers {
		if b.Website != "" {
			// Extract domain from website
			domain := strings.TrimPrefix(b.Website, "https://")
			domain = strings.TrimPrefix(domain, "http://")
			domain = strings.TrimSuffix(domain, "/")
			if idx := strings.Index(domain, "/"); idx != -1 {
				domain = domain[:idx]
			}
			brokerDomains = append(brokerDomains, domain)

			// Also add the bare domain without www prefix
			if after, ok := strings.CutPrefix(domain, "www."); ok {
				brokerDomains = append(brokerDomains, after)
			}
		}
	}

	// Create confirmation handler
	handler := browser.NewConfirmationHandler(brokerDomains)

	say("cli.confirm.title")
	fmt.Println(separator)
	fmt.Println()

	// Determine what to confirm
	var linksToConfirm []target

	if confirmURL != "" {
		linksToConfirm = append(linksToConfirm, target{BrokerID: brokerID, URL: confirmURL})
	} else if brokerID != "" {
		// Get URL for specific broker from pipeline
		responses, err := store.GetBrokerResponses("confirmation_required", false, 100)
		if err != nil {
			return wrapErr("cli.err.get_responses", err)
		}

		found := false
		for _, resp := range responses {
			if resp.BrokerID == brokerID && resp.ConfirmURL != "" {
				linksToConfirm = append(linksToConfirm, target{BrokerID: resp.BrokerID, URL: resp.ConfirmURL})
				found = true
				break
			}
		}

		if !found {
			return fmt.Errorf("%s", L.T("cli.err.no_confirm_url", m("Broker", brokerID)))
		}
	} else if pending {
		// Get all pending confirmation links
		responses, err := store.GetBrokerResponses("confirmation_required", false, 100)
		if err != nil {
			return wrapErr("cli.err.get_responses", err)
		}

		for _, resp := range responses {
			if resp.ConfirmURL != "" {
				linksToConfirm = append(linksToConfirm, target{BrokerID: resp.BrokerID, URL: resp.ConfirmURL})
			}
		}

		if len(linksToConfirm) == 0 {
			say("cli.confirm.none")
			return nil
		}
	} else {
		return fmt.Errorf("%s", L.T("cli.err.no_target"))
	}

	say("cli.confirm.count", m("Count", len(linksToConfirm)))
	if dryRun {
		say("cli.confirm.dry_run_banner")
	}
	fmt.Println()

	// Process each link
	successCount := 0
	failCount := 0

	for i, link := range linksToConfirm {
		say("cli.confirm.processing", m("Index", i+1, "Total", len(linksToConfirm)))
		if link.BrokerID != "" {
			say("cli.common.broker", m("Broker", link.BrokerID))
		}
		say("cli.confirm.url", m("URL", truncateString(link.URL, 60)))

		// Validate domain if requested
		if validateDomain {
			valid, domain, err := handler.ValidateDomain(link.URL)
			if err != nil {
				say("cli.confirm.invalid_url", m("Error", err))
				failCount++
				continue
			}
			if !valid {
				say("cli.confirm.unknown_domain", m("Domain", domain))
				say("cli.confirm.override_hint")
				failCount++
				continue
			}
			say("cli.confirm.domain_ok", m("Domain", domain))
		}

		if dryRun {
			say("cli.confirm.would_click")
			successCount++
			fmt.Println()
			continue
		}

		// Click the confirmation link
		result, err := handler.ClickConfirmationLink(link.URL, false) // Domain already validated above
		if err != nil {
			say("cli.common.error", m("Error", err))
			failCount++
			continue
		}

		// Show result
		say("cli.confirm.http_status", m("Code", result.StatusCode))
		if len(result.RedirectPath) > 1 {
			sayN("cli.confirm.redirects", len(result.RedirectPath)-1)
		}
		if result.FinalURL != link.URL {
			say("cli.confirm.final_url", m("URL", truncateString(result.FinalURL, 60)))
		}

		// Extract and show status
		status := i18n.Label(L, "confirm_status", handler.ConfirmationStatusCode(result))
		if result.Success {
			fmt.Printf("       ✅ %s\n", status)
			successCount++

			// Update pipeline status
			if link.BrokerID != "" {
				_ = store.UpdatePipelineStatus(link.BrokerID, history.PipelineConfirmed)
			}
		} else {
			fmt.Printf("       ⚠️  %s\n", status)
			failCount++

			// Still update status to indicate we tried
			if link.BrokerID != "" {
				_ = store.UpdatePipelineStatus(link.BrokerID, history.PipelineFailed)
			}
		}

		fmt.Println()

		// Small delay between confirmations
		if i < len(linksToConfirm)-1 {
			time.Sleep(1 * time.Second)
		}
	}

	fmt.Println(separator)
	if dryRun {
		sayN("cli.confirm.dry_run_done", len(linksToConfirm))
	} else {
		say("cli.confirm.done", m("Confirmed", successCount, "Failed", failCount))
	}

	return nil
}
