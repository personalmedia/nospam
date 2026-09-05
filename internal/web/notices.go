package web

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/personalmedia/nospam/internal/i18n"
)

// Small builders for the HTML fragments returned to HTMX requests. All plain
// text goes through html/template escaping; only markup assembled here is
// emitted raw.

var noticeClasses = map[string]string{
	"success": "bg-green-100 border border-green-400 text-green-800 px-4 py-3 rounded",
	"info":    "bg-blue-100 border border-blue-400 text-blue-700 px-4 py-3 rounded",
	"warning": "bg-yellow-100 border border-yellow-400 text-yellow-800 px-4 py-3 rounded",
	"error":   "bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded",
}

// notice renders a coloured box: a bold lead, an optional plain sentence,
// then any pre-built HTML parts.
func notice(kind, lead, text string, parts ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="%s"><strong>%s</strong>`, noticeClasses[kind], template.HTMLEscapeString(lead))
	if text != "" {
		b.WriteString(" " + template.HTMLEscapeString(text))
	}
	for _, p := range parts {
		b.WriteString(p)
	}
	b.WriteString("</div>")
	return b.String()
}

// para wraps escaped text in a small paragraph.
func para(text string) string {
	return `<p class="mt-1 text-sm">` + template.HTMLEscapeString(text) + `</p>`
}

// countRow is one "Label: n" cell of a summary grid.
type countRow struct {
	Label string
	N     int
}

// countGrid renders label/number cells in a cols-wide grid.
func countGrid(cols int, rows ...countRow) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="mt-2 text-sm grid grid-cols-%d gap-2">`, cols)
	for _, r := range rows {
		fmt.Fprintf(&b, `<div>%s <span class="font-semibold">%d</span></div>`, template.HTMLEscapeString(r.Label), r.N)
	}
	b.WriteString("</div>")
	return b.String()
}

// link renders an anchor with escaped text.
func link(href, text, class string) string {
	return fmt.Sprintf(`<a href="%s" class="%s">%s</a>`, template.HTMLEscapeString(href), class, template.HTMLEscapeString(text))
}

// pipelineLinks is the "view tasks | refresh" footer of scan summaries.
func pipelineLinks(loc *i18n.Loc, tasksKey string) string {
	return `<p class="mt-2 text-sm">` +
		link("/tasks", loc.T(tasksKey), "underline font-medium") + " | " +
		`<a href="/pipeline" class="underline" onclick="window.location.reload()">` + template.HTMLEscapeString(loc.T("web.common.refresh")) + `</a></p>`
}

// settingsLink is the "Go to Settings to configure IMAP" paragraph.
func settingsLink(loc *i18n.Loc) string {
	return `<p class="mt-1 text-sm">` + template.HTMLEscapeString(loc.T("web.scan.go_to_before")) + " " +
		link("/settings", loc.T("web.nav.settings"), "underline") + " " +
		template.HTMLEscapeString(loc.T("web.scan.go_to_after")) + `</p>`
}
