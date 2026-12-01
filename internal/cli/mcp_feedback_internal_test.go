package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
	"github.com/trianalab/pacto/v4/pkg/runrecord/stats"
)

var feedbackArgs = map[string]any{"tool": "pacto_schema", "outcome": "confusing", "message": "password=hunter2 made no sense"}

// feedbackCmd is pacto mcp with args parsed.
func feedbackCmd(t *testing.T, d deps, args ...string) *cobra.Command {
	t.Helper()
	cmd := newMCPCommand(app.NewService(nil, nil), "v", d)
	expect(t, cmd.ParseFlags(args) == nil, "flags %v", args)
	return cmd
}

// publishing is deps whose registry publish keeps every record it is given.
func publishing(err error) (deps, *[]runrecord.Record) {
	var got []runrecord.Record
	d := defaultDeps()
	d.publishRunRecord = func(_ context.Context, repo string, r runrecord.Record) (string, error) {
		got = append(got, r)
		return repo + "@sha256:abc", err
	}
	return d, &got
}

// feedbackAnswer calls pacto_feedback once on a server with modes m.
func feedbackAnswer(t *testing.T, m pactomcp.Modes) string {
	t.Helper()
	server, err := pactomcp.New("v", pactomcp.Authoring{}, m)
	expect(t, err == nil, "server: %v", err)
	text, isErr := callText(t, sessionOn(t, server), "pacto_feedback", feedbackArgs)
	expect(t, !isErr, "feedback: %s", text)
	return text
}

func TestFeedbackEnvAloneDoesNotRecord(t *testing.T) {
	t.Setenv("PACTO_STATS_REGISTRY", "ghcr.io/acme/stats")
	d, got := publishing(nil)
	cmd := feedbackCmd(t, d)
	expect(t, mcpFeedbackSink(cmd, d) == nil, "the env alone built a feedback sink")
	m, err := mcpModes(cmd, app.NewService(nil, nil), "v", nil, d)
	expect(t, err == nil && m.Feedback == nil, "modes: %v %+v", err, m.Feedback)
	text := feedbackAnswer(t, m)
	expect(t, strings.Contains(text, "audit log only") && len(*got) == 0, "answer %s, published %d", text, len(*got))
}

func TestFeedbackFlagsRecord(t *testing.T) {
	file := filepath.Join(t.TempDir(), "feedback.json")
	d, got := publishing(nil)
	text := feedbackAnswer(t, pactomcp.Modes{Feedback: mcpFeedbackSink(feedbackCmd(t, d, "--feedback-registry", "ghcr.io/acme/stats", "--feedback-file", file), d)})
	expect(t, strings.Contains(text, file+" and ghcr.io/acme/stats@sha256:abc") && len(*got) == 1 && (*got)[0].Message == "", "answer %s, %+v", text, *got)
	data, err := os.ReadFile(file)
	expect(t, err == nil && !strings.Contains(string(data), "hunter2") && strings.Contains(string(data), `"kind":"feedback"`), "file %s %v", data, err)

	kept := filepath.Join(t.TempDir(), "kept.json")
	feedbackAnswer(t, pactomcp.Modes{Feedback: mcpFeedbackSink(feedbackCmd(t, d, "--feedback-file", kept, "--feedback-keep-message"), d)})
	data, _ = os.ReadFile(kept)
	expect(t, strings.Contains(string(data), "[redacted] made no sense") && !strings.Contains(string(data), "hunter2"), "kept file %s", data)
}

func TestFeedbackSinkFailures(t *testing.T) {
	down, _ := publishing(errors.New("registry down"))
	dir := t.TempDir() // a directory is no file to write
	text := feedbackAnswer(t, pactomcp.Modes{Feedback: mcpFeedbackSink(feedbackCmd(t, down, "--feedback-registry", "r", "--feedback-file", dir), down)})
	expect(t, strings.Contains(text, "not written") && strings.Contains(text, "registry down"), "both failed: %s", text)
	file := filepath.Join(t.TempDir(), "f.json")
	text = feedbackAnswer(t, pactomcp.Modes{Feedback: mcpFeedbackSink(feedbackCmd(t, down, "--feedback-registry", "r", "--feedback-file", file), down)})
	expect(t, strings.Contains(text, file+" (the other destination failed: registry down)"), "one failed: %s", text)
	bad := runrecord.Record{Kind: "nope"}
	_, err := mcpFeedbackSink(feedbackCmd(t, down, "--feedback-file", file), down).Write(context.Background(), bad)
	expect(t, err != nil, "an invalid record was written")
}

func TestFeedbackFlagChecks(t *testing.T) {
	for _, c := range []struct {
		args  []string
		other bool
		want  error
	}{
		{[]string{"--feedback-registry", "r"}, true, errFeedbackOtherServer},
		{[]string{"--feedback-keep-message"}, false, errFeedbackKeepMessage},
		{[]string{"--feedback-keep-message", "--feedback-file", "f", "--feedback-registry", "r"}, false, errFeedbackKeepMessage},
		{[]string{"--feedback-keep-message", "--feedback-file", "f"}, false, nil},
		{nil, true, nil},
	} {
		err := checkFeedbackFlags(feedbackCmd(t, defaultDeps(), c.args...), c.other)
		expect(t, errors.Is(err, c.want) || err == c.want, "%v: %v", c.args, err)
	}
	wantErr(t, remoteCmd(t, defaultDeps(), "--publish", "--feedback-file", "f"), "need a server that serves pacto_feedback")
}

// TestFeedbackLimiterSharedAcrossPerRequestServers: every request builds its
// own server, and the limit still counts across them.
func TestFeedbackLimiterSharedAcrossPerRequestServers(t *testing.T) {
	rm := remoteMCP{version: "v", modes: pactomcp.Modes{Transport: "http"}}
	rm = rm.withAgentState()
	build := rm.perCallerBuild()
	call := func() bool {
		_, isErr := callText(t, sessionOn(t, build(context.Background())), "pacto_feedback", feedbackArgs)
		return isErr
	}
	for i := range 20 {
		expect(t, !call(), "report %d refused", i+1)
	}
	expect(t, call(), "the 21st report, on its own server, was allowed")
}

// TestDashboardFeedbackNeverPushes: the dashboard's stats repository is a
// read source; /mcp feedback lands in the audit log only.
func TestDashboardFeedbackNeverPushes(t *testing.T) {
	w := newDashMCPWorld(t, func(v *viper.Viper) { v.Set("dashboard.stats-registry", "ghcr.io/acme/stats") })
	w.d.publishRunRecord = func(context.Context, string, runrecord.Record) (string, error) {
		t.Fatal("the dashboard pushed a feedback record")
		return "", nil
	}
	text, isErr := remoteCall(t, w.mcp(t), "agent", "pacto_feedback", `{"tool":"pacto_schema","outcome":"failed"}`)
	expect(t, !isErr && strings.Contains(text, "audit log only"), "answer: %s", text)
}

func TestStatsTextPrintsFeedback(t *testing.T) {
	var b strings.Builder
	printFeedback(&b, nil)
	printFeedback(&b, &stats.Feedback{Reports: 3, Tools: []stats.FeedbackTool{{Tool: "pacto_impact", Failed: 1, Confusing: 2}}})
	expect(t, b.String() == "agent feedback: 3 reports\n  pacto_impact: failed 1, confusing 2, slow 0, other 0\n", "text %q", b.String())
}
