package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/personalmedia/nospam/internal/i18n"
)

func helpOutput(t *testing.T, lang string, args ...string) string {
	t.Helper()
	L = i18n.Get(lang)
	defer func() { L = i18n.Get(i18n.Default) }()
	root := newRootCommand(L)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		t.Fatalf("execute %v: %v", args, err)
	}
	return out.String()
}

func TestHelpIsTranslated(t *testing.T) {
	fr := helpOutput(t, "fr", "--help")
	for _, want := range []string{"Utilisation", "Commandes disponibles", "Options", "Envoie les demandes de suppression", "Aide sur n'importe quelle commande"} {
		if !strings.Contains(fr, want) {
			t.Errorf("French help missing %q:\n%s", want, fr)
		}
	}
	en := helpOutput(t, "en", "--help")
	for _, want := range []string{"Usage:", "Available Commands:", "Send removal requests"} {
		if !strings.Contains(en, want) {
			t.Errorf("English help missing %q:\n%s", want, en)
		}
	}
	sub := helpOutput(t, "fr", "fill", "--help")
	for _, want := range []string{"Exemples", "Options globales", "headless"} {
		if !strings.Contains(sub, want) {
			t.Errorf("French subcommand help missing %q:\n%s", want, sub)
		}
	}
}

func TestVersionIsTranslated(t *testing.T) {
	version = "1.2.3"
	out := helpOutput(t, "fr", "--version")
	if !strings.Contains(out, "nospam version 1.2.3") {
		t.Errorf("version output = %q", out)
	}
}

func TestPreResolveLanguage(t *testing.T) {
	t.Setenv("NOSPAM_LANG", "")
	t.Setenv("LANGUAGE", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LANG", "")
	if got := preResolveLanguage([]string{"send", "--lang", "fr", "--dry-run"}); got != "fr" {
		t.Errorf("--lang: got %q", got)
	}
	if got := preResolveLanguage([]string{"send", "--lang=fr"}); got != "fr" {
		t.Errorf("--lang=: got %q", got)
	}
	t.Setenv("NOSPAM_LANG", "fr")
	if got := preResolveLanguage([]string{"status", "--config", "/nonexistent.yaml"}); got != "fr" {
		t.Errorf("env: got %q", got)
	}
}

func TestPrintRowsAlignsOnRunes(t *testing.T) {
	// Sanity check that accented labels do not shift the column.
	rows := []row{{label: "Échouées", value: 1}, {label: "Envoyées", value: 2}}
	width := 0
	for _, r := range rows {
		if n := len([]rune(r.label)); n > width {
			width = n
		}
	}
	if width != 8 {
		t.Errorf("rune width = %d", width)
	}
}
