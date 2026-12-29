package mcp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/secretshape"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// feedbackPerHour bounds one caller's reports in a fixed one-hour window.
const feedbackPerHour = 20

// FeedbackSink is where pacto_feedback records a report beside the audit
// line. Write writes or publishes one feedback run record and says where it
// landed. The record holds the message, scrubbed of secrets, only with
// KeepMessage; otherwise only its length and a keyed digest.
type FeedbackSink struct {
	Write       func(context.Context, runrecord.Record) (string, error)
	KeepMessage bool
}

// feedbackLimiter counts each caller's reports in a fixed one-hour window.
// ponytail: in process memory, shared by every server of the process through
// AgentState; a replica restart resets it.
type feedbackLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	windows map[string]feedbackWindow
}

type feedbackWindow struct {
	start time.Time
	n     int
}

func newFeedbackLimiter(now func() time.Time) *feedbackLimiter {
	return &feedbackLimiter{now: now, windows: map[string]feedbackWindow{}}
}

// allow counts one report of caller. When the window's reports are spent it
// counts nothing and says when the window frees.
func (l *feedbackLimiter) allow(caller string) (bool, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for c, w := range l.windows { // ponytail: one pass per report, bounded by the callers of the last hour
		if !now.Before(w.start.Add(time.Hour)) {
			delete(l.windows, c)
		}
	}
	w, ok := l.windows[caller]
	if !ok {
		w = feedbackWindow{start: now}
	}
	if w.n >= feedbackPerHour {
		return false, w.start.Add(time.Hour)
	}
	w.n++
	l.windows[caller] = w
	return true, time.Time{}
}

// FeedbackArgs are the arguments of pacto_feedback.
type FeedbackArgs struct {
	Tool          string `json:"tool"`
	Outcome       string `json:"outcome"`
	Code          string `json:"code,omitempty"`
	Message       string `json:"message,omitempty"`
	CorrelationID string `json:"correlation_id,omitempty"`
}

func feedbackTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_feedback",
		Description: "Report a tool or prompt of this server that failed you, confused you or was slow. The report lands in this server's audit log " +
			"and, when the server was started with a feedback destination, in a run record pacto stats counts. The message is kept only as its " +
			"length and a keyed digest unless the server keeps messages. At most 20 reports an hour per caller. Optional: no call depends on it.",
		Annotations: writes(false, false, false),
		InputSchema: inputSchema(map[string]property{
			"tool":           {Type: "string", Description: "The tool or prompt the report is about, as this server lists it"},
			"outcome":        {Type: "string", Description: "What happened", Enum: runrecord.FeedbackOutcomes},
			"code":           {Type: "string", Description: "The refusal code the call answered, when it refused"},
			"message":        {Type: "string", Description: fmt.Sprintf("What went wrong, at most %s; leave out secrets", words.Count(runrecord.MaxFeedbackMessage, "byte", "bytes"))},
			"correlation_id": {Type: "string", Description: "The correlation id of the operation the report is about, when there is one"},
		}, []string{"tool", "outcome"}),
	}
}

// registerFeedback adds pacto_feedback to server. Every server of a process
// shares limiter; sink, when set, records each report as a run record.
func registerFeedback(server *mcpsdk.Server, version string, limiter *feedbackLimiter, sink *FeedbackSink) {
	addTool(server, feedbackTool(), func(ctx context.Context, req *mcpsdk.CallToolRequest, a FeedbackArgs) (*mcpsdk.CallToolResult, any, error) {
		caller, _ := callerOf(ctx, req)
		if ok, frees := limiter.allow(caller); !ok {
			return nil, nil, refusal.New(refusal.FeedbackRateLimited, "pacto_feedback",
				fmt.Sprintf("You sent %s in this hour already; the window frees at %s", words.Count(feedbackPerHour, "report", "reports"), frees.UTC().Format(time.RFC3339)))
		}
		msg, err := checkFeedback(ctx, server, a)
		if err != nil {
			return nil, nil, err
		}
		digest := keyedDigest([]byte(msg))
		logging.Audit(ctx, "mcp feedback", "tool", a.Tool, "outcome", a.Outcome, "code", a.Code,
			"messageBytes", len(msg), "messageDigest", digest, "correlationId", actorLabel(a.CorrelationID),
			"caller", logging.Identity(caller), "actorKind", ActorKindFrom(ctx))
		r, err := jsonResult(map[string]any{"recorded": recordFeedback(ctx, sink, feedbackRecord(a, msg, digest, version, sink)),
			"messageKept": sink != nil && sink.KeepMessage})
		return r, nil, err
	})
}

// checkFeedback refuses a report about a tool or prompt server does not
// serve, a code outside the catalog or a message over the bound, and
// returns the message with control characters stripped.
func checkFeedback(ctx context.Context, server *mcpsdk.Server, a FeedbackArgs) (string, error) {
	if len(a.Message) > runrecord.MaxFeedbackMessage {
		return "", refusal.New(refusal.ArgumentInvalid, "message", fmt.Sprintf("the message is %s; at most %d", words.Count(len(a.Message), "byte", "bytes"), runrecord.MaxFeedbackMessage))
	}
	if _, ok := refusal.Parse(a.Code); a.Code != "" && !ok {
		return "", refusal.New(refusal.ArgumentInvalid, "code", fmt.Sprintf("The code %q is no refusal code of this Pacto", a.Code))
	}
	if strings.Contains(a.Tool, "://") || !servedNames(ctx, server)(a.Tool) {
		return "", refusal.New(refusal.ArgumentInvalid, "tool", fmt.Sprintf("this server serves no tool or prompt %q", a.Tool)).WithMCP("pacto_capabilities")
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, a.Message), nil
}

// feedbackRecord is the run record of one report, nil without a sink: the
// message only when sink keeps it, scrubbed of secrets first.
func feedbackRecord(a FeedbackArgs, msg, digest, version string, sink *FeedbackSink) *runrecord.Record {
	if sink == nil {
		return nil
	}
	r := runrecord.Record{Version: runrecord.Version, Kind: runrecord.KindFeedback, Service: a.Tool, Outcome: a.Outcome, Reason: a.Code,
		ActorClass: ActorAgent, MessageBytes: len(msg), MessageDigest: digest, PactoVersion: version,
		RecordedAt: time.Now().UTC().Truncate(time.Second)}
	if sink.KeepMessage {
		r.Message = secretshape.Redact(msg)
	}
	r.ID = runrecord.ExpectedID(r)
	return &r
}

// recordFeedback writes rec through sink, best effort, and says where the
// report landed.
func recordFeedback(ctx context.Context, sink *FeedbackSink, rec *runrecord.Record) string {
	const audit = "this server's audit log"
	if rec == nil {
		return audit + " only"
	}
	at, err := sink.Write(ctx, *rec)
	if err != nil {
		return audit + " only; the run record was not written: " + refusal.Cause(ctx, err)
	}
	return audit + " and the run record at " + at
}

// keyedDigest is HMAC-SHA256 of b under the process's audit key.
func keyedDigest(b []byte) string {
	m := hmac.New(sha256.New, auditKey)
	m.Write(b)
	return "hmac-sha256:" + hex.EncodeToString(m.Sum(nil))
}
