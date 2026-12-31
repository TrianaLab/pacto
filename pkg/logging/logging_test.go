package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestNew_Verbose(t *testing.T) {
	var buf bytes.Buffer
	lg := New(&buf, true)

	lg.Debug("debug message")
	if buf.Len() == 0 {
		t.Error("expected debug message in verbose mode")
	}
}

func TestNew_VerboseAllowsInfo(t *testing.T) {
	var buf bytes.Buffer
	lg := New(&buf, true)

	lg.Info("info message")
	if buf.Len() == 0 {
		t.Error("expected info message in verbose mode")
	}
}

// TestNewText: a text command's audit record is always on and one text
// line, never JSON; New keeps JSON (cold test r16 M18).
func TestNewText(t *testing.T) {
	var text, js bytes.Buffer
	Audit(WithLogger(context.Background(), NewText(&text, false)), "declaration written", slog.String("changeSet", "cs-1"))
	Audit(WithLogger(context.Background(), New(&js, false)), "declaration written", slog.String("changeSet", "cs-1"))
	if got := text.String(); strings.HasPrefix(got, "{") || !strings.Contains(got, `level=AUDIT msg="declaration written" changeSet=cs-1`) {
		t.Errorf("text audit: %q", got)
	}
	if !strings.HasPrefix(js.String(), "{") || !strings.Contains(js.String(), `"level":"AUDIT"`) {
		t.Errorf("json audit: %q", js.String())
	}
}

func TestNew_Quiet(t *testing.T) {
	var buf bytes.Buffer
	lg := New(&buf, false)

	lg.Debug("debug message")
	lg.Info("info message")
	if buf.Len() != 0 {
		t.Errorf("expected no output in quiet mode, got %q", buf.String())
	}
}

func TestNew_QuietAllowsWarn(t *testing.T) {
	var buf bytes.Buffer
	lg := New(&buf, false)

	lg.Warn("warning message")
	if buf.Len() == 0 {
		t.Error("expected warn message even in quiet mode")
	}
}

func TestWithLogger_RoundTrip(t *testing.T) {
	var buf bytes.Buffer
	lg := New(&buf, true)

	ctx := WithLogger(context.Background(), lg)
	if got := LoggerFromContext(ctx); got != lg {
		t.Errorf("expected the logger stored on the context, got a different one")
	}
}

func TestLoggerFromContext_DefaultWhenAbsent(t *testing.T) {
	if got := LoggerFromContext(context.Background()); got != slog.Default() {
		t.Error("expected slog.Default() when no logger is on the context")
	}
}

//nolint:staticcheck // deliberately passing a nil context to exercise the guard.
func TestLoggerFromContext_DefaultWhenNilContext(t *testing.T) {
	if got := LoggerFromContext(nil); got != slog.Default() {
		t.Error("expected slog.Default() for a nil context")
	}
}

func TestLoggerFromContext_DefaultWhenNilLogger(t *testing.T) {
	ctx := WithLogger(context.Background(), nil)
	if got := LoggerFromContext(ctx); got != slog.Default() {
		t.Error("expected slog.Default() when a nil logger is stored")
	}
}

// TestLoggerRedactsCredentials: a secret never reaches a log line through
// the logger every CLI process builds: URL userinfo and query in the message,
// a string or an error, and the value of an attribute or header named for a
// credential (sec-c SEC-C-062).
func TestLoggerRedactsCredentials(t *testing.T) {
	const canary = "pacto-canary-7f3a"
	var buf bytes.Buffer
	lg := New(&buf, true)
	h := http.Header{"Authorization": {"Bearer " + canary}, "Cookie": {"s=" + canary}, "Set-Cookie": {"s=" + canary}, "Accept": {"text/plain"}}
	lg.Debug("fetch https://user:"+canary+"@registry.example/v2/?token="+canary,
		"url", "https://registry.example/v2/?access_token="+canary,
		"error", errors.New(`Get "https://bot:`+canary+`@ci.example/x?sig=`+canary+`": EOF`),
		"Authorization", "Bearer "+canary, "cookie", canary, "set-cookie", canary,
		"clientSecret", canary, "token", canary, "password", canary, "headers", h)
	out := buf.String()
	if strings.Contains(out, canary) {
		t.Fatalf("a credential reached the log:\n%s", out)
	}
	for _, want := range []string{"registry.example/v2/ (redacted)", "Accept:[text/plain]", "headers=", "token=[redacted]"} {
		if !strings.Contains(out, want) {
			t.Errorf("the log lost %q:\n%s", want, out)
		}
	}
	// The caller's header is untouched.
	if h.Get("Authorization") != "Bearer "+canary {
		t.Error("redaction changed the caller's header")
	}
}

func TestRedactURLs(t *testing.T) {
	for in, want := range map[string]string{
		"no url here":                      "no url here",
		"https://h.example/p":              "https://h.example/p",
		"http://u@h.example?q=1":           "http://h.example (redacted)",
		"https://u:p@h.example/p?q=1#f":    "https://h.example/p (redacted)",
		`"oci://u@h/r" and http://h/?x`:    `"oci://h/r (redacted)" and http://h/ (redacted)`,
		"http://h.example:bad%zz/?token=x": "http://h.example:bad%zz/ (redacted)",
	} {
		if got := RedactURLs(in); got != want {
			t.Errorf("RedactURLs(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestAuditAlwaysJSON: an audit record is one JSON line at every verbosity,
// keeps the logger's attributes and groups and is redacted, while the
// ordinary records stay text.
func TestAuditAlwaysJSON(t *testing.T) {
	for _, verbose := range []bool{false, true} {
		var buf bytes.Buffer
		lg := New(&buf, verbose).With("pod", "p1").WithGroup("g")
		lg.Warn("plain")
		Audit(WithLogger(context.Background(), lg), "mcp tool call", "tool", "t", "token", "s3cr3t")
		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		if len(lines) != 2 || !strings.HasPrefix(lines[0], "time=") {
			t.Fatalf("verbose=%v: want a text line then an audit line:\n%s", verbose, buf.String())
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(lines[1]), &m); err != nil {
			t.Fatalf("verbose=%v: the audit line is no JSON: %v\n%s", verbose, err, lines[1])
		}
		g, _ := m["g"].(map[string]any)
		if m["msg"] != "mcp tool call" || m["level"] != "AUDIT" || m["pod"] != "p1" || g["tool"] != "t" || g["token"] != "[redacted]" {
			t.Errorf("verbose=%v: audit line %v", verbose, m)
		}
	}
}

func TestIdentityKeepsURLShapedName(t *testing.T) {
	var buf bytes.Buffer
	Audit(WithLogger(context.Background(), New(&buf, false)), "a", "caller", Identity("https://idp#alice"))
	if !strings.Contains(buf.String(), `"caller":"https://idp#alice"`) {
		t.Fatalf("an identity lost its subject: %s", buf.String())
	}
}

// TestAuditRecordEchoesNoCredential (unified audit RC61): an audit record
// whose values echo an argument passes it through the one redactor
// (refusal.Redact), in a string and in an error alike.
func TestAuditRecordEchoesNoCredential(t *testing.T) {
	var buf bytes.Buffer
	Audit(WithLogger(context.Background(), New(&buf, false)), "block publish",
		"next", `pacto_block_plan {"values":{"entries":[{"name":"STRIPE_KEY","value":"sk_live_abcdef123456"}]}}`,
		"error", errors.New(`refused: {"db":{"password":"hunter2unshaped"}}`))
	if out := buf.String(); strings.Contains(out, "sk_live_abcdef123456") || strings.Contains(out, "hunter2unshaped") || !strings.Contains(out, "block publish") {
		t.Fatal(out)
	}
}
