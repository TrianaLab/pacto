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
	"sync"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// LevelAudit is the level of an audit record. A logger from [New] writes
// every audit record as one JSON line, whatever its level for other records,
// so --verbose never decides whether the people who run Pacto get an audit
// trail.
const LevelAudit = slog.Level(16)

// New returns a logger writing to w. Its ordinary records are text: when
// verbose is true it emits Debug and above; otherwise Warn and above, which
// silences informational output. Its audit records ([Audit]) go to a
// dedicated JSON handler that is always on. Every line passes through
// [redact], so no credential reaches a log.
func New(w io.Writer, verbose bool) *slog.Logger {
	return newLogger(w, verbose, func(w io.Writer, o *slog.HandlerOptions) slog.Handler { return slog.NewJSONHandler(w, o) })
}

// NewText is [New] for a command whose output a person reads as text
// (cold test r15 M19, r16 M18): its audit records are still always on, but
// written as one text line (level=AUDIT msg=... key=value), the form its
// other records take, so no raw JSON line lands among the text output.
// A server and a command printing JSON keep [New].
func NewText(w io.Writer, verbose bool) *slog.Logger {
	return newLogger(w, verbose, func(w io.Writer, o *slog.HandlerOptions) slog.Handler { return slog.NewTextHandler(w, o) })
}

func newLogger(w io.Writer, verbose bool, audit func(io.Writer, *slog.HandlerOptions) slog.Handler) *slog.Logger {
	level := slog.LevelWarn
	if verbose {
		level = slog.LevelDebug
	}
	lw := &lockedWriter{w: w}
	return slog.New(split{
		text:  slog.NewTextHandler(lw, &slog.HandlerOptions{Level: level, ReplaceAttr: redact}),
		audit: audit(lw, &slog.HandlerOptions{Level: LevelAudit, ReplaceAttr: auditAttr}),
	})
}

// Identity is a user name logged as it is: a name is no credential, and one
// shaped like a URL (an OIDC issuer#subject) keeps the part [RedactURLs]
// would drop. An attribute named for a credential is still blanked.
type Identity string

// Audit writes one audit record through the logger ctx carries.
func Audit(ctx context.Context, msg string, args ...any) {
	LoggerFromContext(ctx).Log(ctx, LevelAudit, msg, args...)
}

// split sends audit records to the audit handler and every other record to
// the text handler.
type split struct{ text, audit slog.Handler }

func (s split) Enabled(ctx context.Context, l slog.Level) bool {
	return l == LevelAudit || s.text.Enabled(ctx, l)
}

func (s split) Handle(ctx context.Context, r slog.Record) error {
	if r.Level == LevelAudit {
		return s.audit.Handle(ctx, r)
	}
	return s.text.Handle(ctx, r)
}

func (s split) WithAttrs(as []slog.Attr) slog.Handler {
	return split{s.text.WithAttrs(as), s.audit.WithAttrs(as)}
}

func (s split) WithGroup(name string) slog.Handler {
	return split{s.text.WithGroup(name), s.audit.WithGroup(name)}
}

// auditAttr is [redact], with the level of an audit record named AUDIT.
func auditAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 && a.Key == slog.LevelKey {
		return slog.String(slog.LevelKey, "AUDIT")
	}
	return redact(groups, a)
}

// lockedWriter serializes the writes of the two handlers sharing w, so a
// text line and an audit line never interleave.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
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
		a.Value = slog.StringValue(refusal.Redact(RedactURLs(v)))
	case error:
		a.Value = slog.StringValue(refusal.Redact(RedactURLs(v.Error())))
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
