package email

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/personalmedia/nospam/internal/config"
)

func TestBrevoSenderSend(t *testing.T) {
	var got brevoRequest
	var gotKey, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("api-key")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"messageId":"<abc@smtp-relay.mailin.fr>"}`))
	}))
	defer srv.Close()

	s := NewBrevoSender(config.BrevoConfig{APIKey: "xkeysib-test"}, "me@example.com")
	s.baseURL = srv.URL

	res := s.Send(context.Background(), Message{
		To: "privacy@broker.com", From: "me@example.com",
		Subject: "Delete my data", Body: "Please erase my records.",
	})
	if !res.Success {
		t.Fatalf("send failed: %v", res.Error)
	}
	if res.MessageID != "<abc@smtp-relay.mailin.fr>" {
		t.Errorf("message id = %q", res.MessageID)
	}
	if gotKey != "xkeysib-test" {
		t.Errorf("api-key header = %q", gotKey)
	}
	if gotPath != "/v3/smtp/email" {
		t.Errorf("path = %q", gotPath)
	}
	if got.Sender.Email != "me@example.com" || len(got.To) != 1 || got.To[0].Email != "privacy@broker.com" {
		t.Errorf("unexpected addresses: %+v", got)
	}
	if got.Subject != "Delete my data" || got.TextContent != "Please erase my records." {
		t.Errorf("unexpected content: %+v", got)
	}
}

func TestBrevoSenderAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"unauthorized","message":"Key not found"}`))
	}))
	defer srv.Close()

	s := NewBrevoSender(config.BrevoConfig{APIKey: "bad"}, "me@example.com")
	s.baseURL = srv.URL

	res := s.Send(context.Background(), Message{To: "a@b.com", From: "me@example.com", Subject: "x", Body: "y"})
	if res.Success {
		t.Fatal("expected failure")
	}
	if !strings.Contains(res.Error.Error(), "Key not found") || !strings.Contains(res.Error.Error(), "401") {
		t.Errorf("error should carry status and API message, got %q", res.Error)
	}
}

func TestBrevoSenderRejectsMissingKey(t *testing.T) {
	t.Setenv("BREVO_API_KEY", "")
	s := NewBrevoSender(config.BrevoConfig{}, "me@example.com")
	res := s.Send(context.Background(), Message{To: "a@b.com", From: "me@example.com", Subject: "x", Body: "y"})
	if res.Success || res.Error == nil {
		t.Fatal("expected error for missing api key")
	}
}

func TestBrevoSenderUsesEnvKey(t *testing.T) {
	t.Setenv("BREVO_API_KEY", "xkeysib-from-env")
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("api-key")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"messageId":"id"}`))
	}))
	defer srv.Close()

	s := NewBrevoSender(config.BrevoConfig{}, "me@example.com")
	s.baseURL = srv.URL
	res := s.Send(context.Background(), Message{To: "a@b.com", From: "me@example.com", Subject: "x", Body: "y"})
	if !res.Success {
		t.Fatalf("send failed: %v", res.Error)
	}
	if gotKey != "xkeysib-from-env" {
		t.Errorf("api-key header = %q, want env value", gotKey)
	}
}

func TestBrevoSenderRejectsHeaderInjection(t *testing.T) {
	s := NewBrevoSender(config.BrevoConfig{APIKey: "k"}, "me@example.com")
	res := s.Send(context.Background(), Message{To: "a@b.com", From: "me@example.com", Subject: "x\r\nBcc: z@z.com", Body: "y"})
	if res.Success {
		t.Fatal("expected CRLF subject to be rejected")
	}
}

func TestNewSenderBrevo(t *testing.T) {
	s, err := NewSender(config.EmailConfig{Provider: "brevo", From: "me@example.com", Brevo: config.BrevoConfig{APIKey: "k"}})
	if err != nil {
		t.Fatal(err)
	}
	if s.Name() != "brevo" {
		t.Errorf("name = %q", s.Name())
	}
}
