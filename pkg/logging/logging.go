// Package logging builds slog loggers and carries one on a context, so app and
// library code log through a per-invocation logger instead of the process-global
// slog default. The CLI configures one logger per command Execute (respecting
// --verbose/--quiet and the command's stderr) and threads it through the context
// the app and pkg layers already receive; no code mutates slog's default.
package logging

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
)

// New returns a text logger writing to w. When verbose is true it emits Debug
// and above; otherwise Warn and above, which silences informational output.
// Every line passes through [redact], so no credential reaches a log.
func New(w io.Writer, verbose bool) *slog.Logger {
	level := slog.LevelWarn
	if verbose {
		level = slog.LevelDebug
	}
	handler := slog.NewTextHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: redact})
	return slog.New(handler)
}

// redact blanks the value of an attribute named for a credential, drops the
// credential headers of a logged http.Header and passes the message, every
// string and every error through [RedactURLs].
// ponytail: names are matched by substring, so a key like tokenLogin is
// blanked too; a log loses a flag, never a secret.
func redact(_ []string, a slog.Attr) slog.Attr {
	if sensitive(a.Key) {
		return slog.String(a.Key, "[redacted]")
	}
	switch v := a.Value.Any().(type) {
	case string:
		a.Value = slog.StringValue(RedactURLs(v))
	case error:
		a.Value = slog.StringValue(RedactURLs(v.Error()))
	case http.Header:
		h := http.Header{}
		for k, vs := range v {
			if sensitive(k) {
				vs = []string{"[redacted]"}
			}
			h[k] = vs
		}
		a.Value = slog.AnyValue(h)
	}
	return a
}

// sensitive says whether a key or header names a credential.
func sensitive(key string) bool {
	k := strings.ToLower(key)
	for _, s := range []string{"authorization", "cookie", "password", "secret", "token"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// urlPattern finds the URLs inside a source name or an error message.
var urlPattern = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"']+`)

// RedactURLs drops the userinfo, the query and the fragment of every URL in
// s, which may hold credentials, and marks each URL it shortened
// "(redacted)". It reads the text, never a parse: a URL net/url rejects (a
// bad escape, a bad port) is redacted all the same.
func RedactURLs(s string) string {
	return urlPattern.ReplaceAllStringFunc(s, func(raw string) string {
		scheme, rest, _ := strings.Cut(raw, "://")
		end := len(rest)
		if i := strings.IndexAny(rest, "?#"); i >= 0 {
			end = i
		}
		authEnd := strings.IndexByte(rest[:end], '/')
		if authEnd < 0 {
			authEnd = end
		}
		start := strings.LastIndexByte(rest[:authEnd], '@') + 1
		if start == 0 && end == len(rest) {
			return raw
		}
		return scheme + "://" + rest[start:end] + " (redacted)"
	})
}

type ctxKey struct{}

// WithLogger returns ctx carrying l for retrieval by LoggerFromContext.
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// LoggerFromContext returns the logger carried by ctx, or slog.Default() when
// none is present (library callers that never set one, tests, the operator). It
// never returns nil. slog.Default() is only ever read here, never replaced, so
// concurrent callers do not race on a process global.
func LoggerFromContext(ctx context.Context) *slog.Logger {
	if ctx != nil {
		if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok && l != nil {
			return l
		}
	}
	return slog.Default()
}
