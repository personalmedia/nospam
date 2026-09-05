package i18n

import (
	"context"
	"net/http"
	"strings"

	"golang.org/x/text/language"
)

// CookieName is the browser cookie that pins the web UI language.
const CookieName = "nospam_lang"

// EnvVar is the environment variable that overrides the CLI language.
const EnvVar = "NOSPAM_LANG"

// ResolveCLI picks the CLI language. Precedence: --lang flag, $NOSPAM_LANG,
// options.language from the config file, then the POSIX locale variables
// LANGUAGE, LC_ALL, LANG (forms like "fr_FR.UTF-8"; "C"/"POSIX" are ignored),
// and finally the default language.
func ResolveCLI(flag, configLang string, getenv func(string) string) string {
	candidates := []string{flag, getenv(EnvVar), configLang}
	// LANGUAGE is a colon-separated priority list.
	for _, v := range strings.Split(getenv("LANGUAGE"), ":") {
		candidates = append(candidates, v)
	}
	candidates = append(candidates, getenv("LC_ALL"), getenv("LANG"))
	for _, c := range candidates {
		if code := Normalize(c); code != "" {
			return code
		}
	}
	return Default
}

// ResolveWeb picks the web UI language for one request: the language cookie
// if present and supported, else the best Accept-Language match, else the
// default language.
func ResolveWeb(r *http.Request) string {
	if c, err := r.Cookie(CookieName); err == nil {
		if code := Normalize(c.Value); code != "" {
			return code
		}
	}
	return MatchAcceptLanguage(r.Header.Get("Accept-Language"))
}

// MatchAcceptLanguage returns the supported language best matching an
// Accept-Language header value, or the default language.
func MatchAcceptLanguage(header string) string {
	if strings.TrimSpace(header) == "" {
		return Default
	}
	tags, _, err := language.ParseAcceptLanguage(header)
	if err != nil || len(tags) == 0 {
		return Default
	}
	matcher := language.NewMatcher(supportedTags())
	_, idx, conf := matcher.Match(tags...)
	if conf == language.No {
		return Default
	}
	return Supported[idx].Code
}

// SetCookie pins the web UI language for one year.
func SetCookie(w http.ResponseWriter, code string) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    Get(code).Lang(),
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

type ctxKey struct{}

// WithLoc stores a localizer in the context.
func WithLoc(ctx context.Context, loc *Loc) context.Context {
	return context.WithValue(ctx, ctxKey{}, loc)
}

// FromContext returns the request's localizer, or the default language's
// when none was stored.
func FromContext(ctx context.Context) *Loc {
	if loc, ok := ctx.Value(ctxKey{}).(*Loc); ok && loc != nil {
		return loc
	}
	return Get(Default)
}
