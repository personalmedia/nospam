package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/personalmedia/nospam/internal/config"
)

// brevoAPIURL is the Brevo transactional email endpoint.
// https://developers.brevo.com/reference/sendtransacemail
const brevoAPIURL = "https://api.brevo.com"

// BrevoSender delivers mail through the Brevo REST API.
type BrevoSender struct {
	config  config.BrevoConfig
	from    string
	baseURL string
	client  *http.Client
}

type brevoAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type brevoRequest struct {
	Sender      brevoAddress   `json:"sender"`
	To          []brevoAddress `json:"to"`
	Subject     string         `json:"subject"`
	TextContent string         `json:"textContent"`
}

type brevoResponse struct {
	MessageID string `json:"messageId"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

func NewBrevoSender(cfg config.BrevoConfig, from string) *BrevoSender {
	return &BrevoSender{
		config:  cfg,
		from:    from,
		baseURL: brevoAPIURL,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (b *BrevoSender) Name() string { return "brevo" }

func (b *BrevoSender) Send(ctx context.Context, msg Message) Result {
	if err := validateMessage(msg); err != nil {
		return Result{Success: false, Error: err}
	}
	if strings.ContainsAny(msg.Subject, "\r\n") {
		return Result{Success: false, Error: fmt.Errorf("subject contains invalid characters")}
	}
	apiKey := b.config.ResolvedAPIKey()
	if apiKey == "" {
		return Result{Success: false, Error: fmt.Errorf("brevo: api key is not configured (set email.brevo.api_key or $%s)", config.BrevoAPIKeyEnv)}
	}

	payload, err := json.Marshal(brevoRequest{
		Sender:      brevoAddress{Email: msg.From},
		To:          []brevoAddress{{Email: msg.To}},
		Subject:     msg.Subject,
		TextContent: msg.Body,
	})
	if err != nil {
		return Result{Success: false, Error: fmt.Errorf("brevo: encode request: %w", err)}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.baseURL+"/v3/smtp/email", bytes.NewReader(payload))
	if err != nil {
		return Result{Success: false, Error: fmt.Errorf("brevo: build request: %w", err)}
	}
	req.Header.Set("api-key", apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := b.client.Do(req)
	if err != nil {
		return Result{Success: false, Error: fmt.Errorf("brevo: request failed: %w", err)}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	var parsed brevoResponse
	_ = json.Unmarshal(body, &parsed)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := parsed.Message
		if detail == "" {
			detail = strings.TrimSpace(string(body))
		}
		return Result{Success: false, Error: fmt.Errorf("brevo: API returned %d: %s", resp.StatusCode, detail)}
	}

	id := parsed.MessageID
	if id == "" {
		id = fmt.Sprintf("brevo-%s-%d", msg.To, ctx.Value("sequence"))
	}
	return Result{Success: true, MessageID: id}
}
