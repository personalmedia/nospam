package i18n

import (
	"strconv"
	"strings"
	"time"
)

// FormatDate renders t with the language's date layout (catalog key
// date.layout.date) and localized month names.
func FormatDate(loc *Loc, t time.Time) string {
	return formatWithLayout(loc, t, loc.T("date.layout.date"))
}

// FormatDateTime renders t with the language's date+time layout
// (date.layout.datetime).
func FormatDateTime(loc *Loc, t time.Time) string {
	return formatWithLayout(loc, t, loc.T("date.layout.datetime"))
}

// formatWithLayout applies a Go reference layout, then swaps the English
// month token Go produced for the catalog's month name. Go's time.Format has
// no locale support, and month names are the only word it emits in the
// layouts we use.
func formatWithLayout(loc *Loc, t time.Time, layout string) string {
	out := t.Format(layout)
	month := strconv.Itoa(int(t.Month()))
	switch {
	case strings.Contains(layout, "January"):
		out = strings.Replace(out, t.Month().String(), loc.T("date.month.long."+month), 1)
	case strings.Contains(layout, "Jan"):
		out = strings.Replace(out, t.Month().String()[:3], loc.T("date.month.short."+month), 1)
	}
	return out
}
