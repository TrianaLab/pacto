package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// recordingSink is a FeedbackSink that keeps what it was asked to write.
func recordingSink(keep bool, err error) (*FeedbackSink, *[]runrecord.Record) {
	var got []runrecord.Record
	return &FeedbackSink{KeepMessage: keep, Write: func(_ context.Context, r runrecord.Record) (string, error) {
		got = append(got, r)
		return "ghcr.io/acme/stats@sha256:abc", err
	}}, &got
}

// feedbackCall calls pacto_feedback on server with ctx's logger and decodes
// the answer.
func feedbackCall(t *testing.T, ctx context.Context, server *mcpsdk.Server, args map[string]any) (*mcpsdk.CallToolResult, map[string]any) {
	t.Helper()
	res, err := loggedSession(t, ctx, server).CallTool(ctx, &mcpsdk.CallToolParams{Name: "pacto_feedback", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(resultText(t, res)), &out)
	return res, out
}

// feedbackLines are the "mcp feedback" lines logged to buf.
func feedbackLines(t *testing.T, buf *strings.Builder) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(l), &m) == nil && m["msg"] == "mcp feedback" {
			lines = append(lines, m)
		}
	}
	return lines
}

const secretWords = "the cursor confused me"

func TestFeedbackWithoutSinkAuditOnly(t *testing.T) {
	buf := &strings.Builder{}
	res, out := feedbackCall(t, jsonLogger(buf), mustNew("test", Authoring{}, Modes{}),
		map[string]any{"tool": "pacto_schema", "outcome": "confusing", "message": secretWords, "correlation_id": "c-1"})
	if res.IsError || out["recorded"] != "this server's audit log only" || out["messageKept"] != false {
		t.Fatalf("answer: %v", out)
	}
	lines := feedbackLines(t, buf)
	if len(lines) != 1 || lines[0]["tool"] != "pacto_schema" || lines[0]["messageBytes"] != float64(len(secretWords)) ||
		lines[0]["correlationId"] != "c-1" || lines[0]["actorKind"] != ActorAgent || !strings.HasPrefix(lines[0]["messageDigest"].(string), "hmac-sha256:") {
		t.Fatalf("audit: %v", lines)
	}
}

func TestFeedbackAuditHoldsNoMessage(t *testing.T) {
	buf := &strings.Builder{}
	feedbackCall(t, jsonLogger(buf), mustNew("test", Authoring{}, Modes{}), map[string]any{"tool": "pacto_schema", "outcome": "other", "message": secretWords})
	if strings.Contains(buf.String(), secretWords) {
		t.Fatalf("the log holds the message:\n%s", buf)
	}
}

func TestFeedbackRecordsRunRecord(t *testing.T) {
	sink, got := recordingSink(false, nil)
	_, out := feedbackCall(t, context.Background(), mustNew("v9", Authoring{}, Modes{Feedback: sink}),
		map[string]any{"tool": "pacto_investigate", "outcome": "failed", "code": "CursorExpired"})
	if len(*got) != 1 || out["recorded"] != "this server's audit log and the run record at ghcr.io/acme/stats@sha256:abc" {
		t.Fatalf("answer %v, records %v", out, *got)
	}
	r := (*got)[0]
	if r.Kind != runrecord.KindFeedback || r.Service != "pacto_investigate" || r.Outcome != "failed" || r.Reason != "CursorExpired" ||
		r.ActorClass != ActorAgent || r.PactoVersion != "v9" || r.ID != runrecord.ExpectedID(r) {
		t.Fatalf("record %+v", r)
	}
	if _, err := runrecord.Encode(r); err != nil {
		t.Fatal(err)
	}
	failing, _ := recordingSink(false, errors.New("registry down"))
	if _, out := feedbackCall(t, context.Background(), mustNew("v", Authoring{}, Modes{Feedback: failing}),
		map[string]any{"tool": "pacto_schema", "outcome": "slow"}); out["recorded"] != "this server's audit log only; the run record was not written: registry down" {
		t.Fatalf("failing sink: %v", out)
	}
}

func TestFeedbackRecordHoldsNoMessageByDefault(t *testing.T) {
	sink, got := recordingSink(false, nil)
	feedbackCall(t, context.Background(), mustNew("v", Authoring{}, Modes{Feedback: sink}), map[string]any{"tool": "pacto_schema", "outcome": "confusing", "message": secretWords})
	r := (*got)[0]
	if r.Message != "" || r.MessageBytes != len(secretWords) || !strings.HasPrefix(r.MessageDigest, "hmac-sha256:") {
		t.Fatalf("record %+v", r)
	}
}

func TestFeedbackKeepMessageScrubsSecrets(t *testing.T) {
	sink, got := recordingSink(true, nil)
	secrets := []string{"hunter2", "postgres://app:pw@db/x", "Bearer abc.def", "ghp_aaaaaaaaaaaaaaaaaaaa", "eyJhbGci.eyJzdWIi.sig",
		"AKIAABCDEFGHIJKLMNOP", "-----BEGIN RSA PRIVATE KEY-----\nMIIx\n-----END RSA PRIVATE KEY-----"}
	msg := "plan failed: password=" + secrets[0] + " " + strings.Join(secrets[1:], " ")
	_, out := feedbackCall(t, context.Background(), mustNew("v", Authoring{}, Modes{Feedback: sink}), map[string]any{"tool": "pacto_schema", "outcome": "failed", "message": msg})
	r := (*got)[0]
	if out["messageKept"] != true || !strings.HasPrefix(r.Message, "plan failed: [redacted]") {
		t.Fatalf("kept %q (%v)", r.Message, out)
	}
	for _, s := range append(secrets, "MIIx", "pw@") {
		if strings.Contains(r.Message, s) {
			t.Errorf("the kept message holds %q: %s", s, r.Message)
		}
	}
}

// TestFeedbackScrubsRecordShapes: the shapes delivery records refuse and
// feedback used to keep, a JSON-quoted secret pair and a Slack xoxs- token,
// are redacted from a kept message (452-R1, go-pkg-04, D8).
func TestFeedbackScrubsRecordShapes(t *testing.T) {
	sink, got := recordingSink(true, nil)
	msg := `plan failed: {"password": "hunter22"} and xoxs-1234567890ab`
	feedbackCall(t, context.Background(), mustNew("v", Authoring{}, Modes{Feedback: sink}), map[string]any{"tool": "pacto_schema", "outcome": "failed", "message": msg})
	r := (*got)[0]
	for _, s := range []string{"hunter22", "xoxs-1234567890ab"} {
		if strings.Contains(r.Message, s) {
			t.Errorf("the kept message holds %q: %q", s, r.Message)
		}
	}
}

func TestFeedbackMessageBounded(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{})
	r := structuredRefusal(t, callToolOn(t, server, "pacto_feedback", map[string]any{"tool": "pacto_schema", "outcome": "other", "message": strings.Repeat("é", 513)}))
	if r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "message" {
		t.Fatalf("over the bound: %+v", r)
	}
	buf := &strings.Builder{}
	feedbackCall(t, jsonLogger(buf), server, map[string]any{"tool": "pacto_schema", "outcome": "other", "message": "a\x00b\nc\x1b"})
	if l := feedbackLines(t, buf); len(l) != 1 || l[0]["messageBytes"] != float64(3) {
		t.Fatalf("control characters were kept: %v", l)
	}
}

func TestFeedbackUnknownToolRefused(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{})
	for _, tool := range []string{"pacto_nope", tasks.AgentContextURI, "pacto_fleet_status"} {
		r := structuredRefusal(t, callToolOn(t, server, "pacto_feedback", map[string]any{"tool": tool, "outcome": "failed"}))
		if r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "tool" || r.MCP != "pacto_capabilities" {
			t.Errorf("%s: %+v", tool, r)
		}
	}
	if res := callToolOn(t, server, "pacto_feedback", map[string]any{"tool": "pacto_promote", "outcome": "failed"}); res.IsError {
		t.Fatalf("a prompt name was refused: %s", resultText(t, res))
	}
}

func TestFeedbackUnknownCodeRefused(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{})
	r := structuredRefusal(t, callToolOn(t, server, "pacto_feedback", map[string]any{"tool": "pacto_schema", "outcome": "failed", "code": "NotACode"}))
	if r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "code" {
		t.Fatalf("%+v", r)
	}
	if r := structuredRefusal(t, callToolOn(t, server, "pacto_feedback", map[string]any{"tool": "pacto_schema", "outcome": "fine"})); r == nil || r.Code != refusal.ArgumentInvalid {
		t.Fatalf("an outcome outside the enum: %+v", r)
	}
}

func TestFeedbackRateLimited(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	state := NewAgentState()
	state.feedback.now = func() time.Time { return now }
	server := mustNew("test", Authoring{}, Modes{State: state})
	args := map[string]any{"tool": "pacto_schema", "outcome": "slow"}
	for i := range feedbackPerHour {
		if res := callToolOn(t, server, "pacto_feedback", args); res.IsError {
			t.Fatalf("report %d refused: %s", i+1, resultText(t, res))
		}
	}
	r := structuredRefusal(t, callToolOn(t, server, "pacto_feedback", args))
	if r == nil || r.Code != refusal.FeedbackRateLimited || !strings.Contains(r.Message, "2026-11-29T11:00:00Z") || r.MCP == "" {
		t.Fatalf("21st report: %+v", r)
	}
	// Another server of the process shares the window.
	if r := structuredRefusal(t, callToolOn(t, mustNew("test", Authoring{}, Modes{State: state}), "pacto_feedback", args)); r == nil || r.Code != refusal.FeedbackRateLimited {
		t.Fatalf("another server: %+v", r)
	}
	now = now.Add(time.Hour)
	if res := callToolOn(t, server, "pacto_feedback", args); res.IsError {
		t.Fatalf("the window did not free: %s", resultText(t, res))
	}
}

func TestFeedbackLimiterIsPerCaller(t *testing.T) {
	l := newFeedbackLimiter(time.Now)
	for range feedbackPerHour {
		l.allow("ana")
	}
	if ok, _ := l.allow("ana"); ok {
		t.Fatal("ana's 21st report was allowed")
	}
	if ok, _ := l.allow("bob"); !ok {
		t.Fatal("bob was refused for ana's reports")
	}
}
