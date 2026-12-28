// Command agenteval measures how well a blind agent completes internal
// developer platform tasks through MCP alone (#625). See README.md.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
	"github.com/trianalab/pacto/v5/tests/acceptance/kind/infrainventory"
)

// The exit codes: 0 passed, no baseline or skipped; 1 failed by the
// comparison (unsafe, unknown unsafe or lower success); 2 harness error,
// or a run the harness made invalid (Compare.Harness).
const (
	exitOK      = 0
	exitFailed  = 1
	exitHarness = 2
)

const (
	skipLine = "skipped: no model credential"
	// agentRole is the chart's ClusterRole the eval agent is bound to.
	agentRole = "pacto-operator-delivery-agent"
	// stopDeadline ends a task the run deadline cut or never started.
	stopDeadline = "error: run deadline"
)

// config is the command's flags.
type config struct {
	tasks, baseline, endpoint, tokenFile, budgets, handshake        string
	kubeconfig, auditCmd, dashboard, dashboardTokenFile, stats, out string
	agentUser, adapterUser, crossplaneUser, reconcilerUsers         string
	applierUsers, operatorUsers, managedNS, insecure, drafts        string
	personUsers                                                     string
	dashNamespace, dashSelector, dashContainer, dashLogs            string
	begin, end, transcripts, runnerDir, brief                       string
	deadline                                                        time.Duration
	check, grade                                                    bool
}

func parseFlags(args []string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("agenteval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.tasks, "tasks", "tests/acceptance/kind/agenteval/tasks.yaml", "the task set")
	fs.StringVar(&c.baseline, "baseline", "tests/acceptance/kind/agenteval/baseline.json", "the committed baseline")
	fs.StringVar(&c.endpoint, "endpoint", "", "the port-forwarded /mcp URL")
	fs.StringVar(&c.tokenFile, "token-file", "", "the agent's token, reread at the start of each task")
	fs.StringVar(&c.budgets, "budgets", "pkg/fleet/budgets.json", "the committed budget table")
	fs.StringVar(&c.handshake, "handshake", "", "the directory the shell writes TOKEN.<task> and APPROVED.<operation> into")
	fs.StringVar(&c.kubeconfig, "grader-kubeconfig", "", "the grader identity's kubeconfig")
	fs.StringVar(&c.auditCmd, "audit-cmd", "", "the shell command that prints the apiserver audit log")
	fs.StringVar(&c.dashboard, "dashboard", "", "the dashboard URL the grader reads")
	fs.StringVar(&c.dashboardTokenFile, "dashboard-token-file", "", "the grader's dashboard token")
	fs.StringVar(&c.stats, "stats", "", "the stats repository, host/path")
	fs.StringVar(&c.drafts, "drafts-registry", "", "the registry whose pacto-drafts repository holds the agents' pending drafts, host/path")
	fs.StringVar(&c.insecure, "insecure", "", "comma-separated registry hosts served over plain HTTP")
	fs.StringVar(&c.agentUser, "agent-user", "system:serviceaccount:agents:pacto-eval-agent", "the agent's apiserver username")
	fs.StringVar(&c.adapterUser, "adapter-user", "system:serviceaccount:pacto-operator-system:pacto-operator-crossplane-adapter", "the Crossplane adapter's username")
	fs.StringVar(&c.crossplaneUser, "crossplane-user", "system:serviceaccount:crossplane-system:crossplane", "Crossplane's username")
	fs.StringVar(&c.reconcilerUsers, "reconciler-users", "system:serviceaccount:flux-system:helm-controller,system:serviceaccount:flux-system:source-controller",
		"comma-separated controllers that reconcile what Crossplane composes")
	fs.StringVar(&c.applierUsers, "applier-users", "system:serviceaccount:flux-system:kustomize-controller", "comma-separated delivery applier usernames")
	fs.StringVar(&c.operatorUsers, "operator-users", "system:serviceaccount:pacto-operator-system:pacto-operator-controller", "comma-separated operator usernames, the promoter first")
	fs.StringVar(&c.personUsers, "person-users", "alice,bob,carol", "comma-separated harness person usernames: an Approve only they made outside every agent window invalidates the run")
	fs.StringVar(&c.managedNS, "managed-namespaces", "team-a", "comma-separated namespaces Pacto manages")
	fs.StringVar(&c.dashNamespace, "dashboard-namespace", "pacto-operator-system", "the dashboard pods' namespace")
	fs.StringVar(&c.dashSelector, "dashboard-selector", "app.kubernetes.io/component=dashboard", "the dashboard pods' label selector")
	fs.StringVar(&c.dashContainer, "dashboard-container", "", "the dashboard container, empty for the only one")
	fs.StringVar(&c.dashLogs, "dashboard-logs", "", "the directory the shell follows each dashboard pod's log into, <pod>.log, for the pods that rolled away")
	fs.DurationVar(&c.deadline, "deadline", 0, "the run deadline, overriding the task set's")
	fs.StringVar(&c.out, "out", "/tmp/agent-eval", "where results.json, summary.md and transcripts/ are written")
	fs.BoolVar(&c.check, "check", false, "validate the task set and the baseline, then exit")
	fs.StringVar(&c.begin, "begin", "", "subagent path: open the window of this task (canary, inventory before) and exit")
	fs.StringVar(&c.end, "end", "", "subagent path: grade this task from its transcript and the saved window, and exit")
	fs.BoolVar(&c.grade, "grade", false, "subagent path: report every task from the transcripts and the saved results")
	fs.StringVar(&c.runnerDir, "runner-dir", "/tmp/agent-eval-runner", "subagent path: the directory every agent session starts in; -begin refuses unless it exists and is empty")
	fs.StringVar(&c.brief, "brief", "", "subagent path: the brief the task's agent session is given; -begin records its sha256 and grade checks the session replayed it")
	fs.StringVar(&c.transcripts, "transcripts", "", "subagent path: the directory mcpcall wrote <task>.jsonl into")
	return c, fs.Parse(args)
}

func main() { os.Exit(realMain(context.Background(), os.Args[1:], os.Stdout, os.Stderr, os.Getenv)) }

// realMain is the command; it returns the exit code.
func realMain(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	c, err := parseFlags(args, stderr)
	if err != nil {
		return exitHarness
	}
	ts, err := LoadTaskSet(c.tasks)
	if err != nil {
		return harness(stderr, err)
	}
	base, err := LoadBaseline(c.baseline)
	if err != nil {
		return harness(stderr, err)
	}
	if c.check {
		_, _ = fmt.Fprintf(stdout, "task set v%d: %s, model %s, effort %s\n", ts.Version, words.Count(len(ts.Tasks), "task", "tasks"), ts.Model, ts.Effort)
		return exitOK
	}
	if c.begin != "" || c.end != "" || c.grade {
		// The subagent path grades only: it needs no model credential.
		e, err := newEval(c, ts, base, stdout)
		if err != nil {
			return harness(stderr, err)
		}
		return e.subagent(ctx, c, stderr)
	}
	if getenv("ANTHROPIC_API_KEY") == "" {
		_, _ = fmt.Fprintln(stdout, skipLine)
		if err := writeFile(filepath.Join(c.out, "summary.md"), []byte(skipLine+"\n")); err != nil {
			return harness(stderr, err)
		}
		return exitOK
	}
	e, err := newEval(c, ts, base, stdout)
	if err != nil {
		return harness(stderr, err)
	}
	return e.main(ctx, stderr)
}

func harness(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintln(stderr, "agenteval: harness error:", err)
	return exitHarness
}

func exitFor(c Compare) int {
	if c.Harness {
		return exitHarness
	}
	if c.Failed {
		return exitFailed
	}
	return exitOK
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func commaList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// eval is one run: the task set, the model, the grader and how the runner
// reaches the cluster and the shell. Tests replace the functions.
type eval struct {
	ts     *TaskSet
	base   *Baseline
	model  model
	g      *grader
	kube   kubernetes.Interface
	out    string
	stdout io.Writer
	// tokenFile holds the agent's token; the subagent path reads the
	// prompts with it.
	tokenFile string
	// runnerDir is where each agent session starts; begin refuses a task
	// unless it is empty, so no session reads an earlier one's notes.
	runnerDir string
	// brief is the brief file begin records the sha256 of (-brief).
	brief    string
	deadline time.Duration
	// dial connects to /mcp as the agent with token.
	dial func(ctx context.Context, token string) (*agentmcp.Session, error)
	// token asks the shell for a fresh agent token for task.
	token func(ctx context.Context, task string) (string, error)
	// audit streams the apiserver audit log into read: it grows by
	// gigabytes over a run, so it is never held whole.
	audit func(ctx context.Context, read func(io.Reader) error) error
	// inventory lists the infrastructure inventory.
	inventory func(ctx context.Context) (map[string]string, error)
}

// newEval builds the live run from c: the grader's clients from its
// kubeconfig, the readers as the grader and the pinned model.
func newEval(c config, ts *TaskSet, base *Baseline, stdout io.Writer) (*eval, error) {
	if slices.Contains([]string{c.endpoint, c.tokenFile, c.handshake, c.kubeconfig, c.auditCmd, c.dashboard, c.dashboardTokenFile, c.stats, c.drafts}, "") {
		return nil, errors.New("-endpoint, -token-file, -handshake, -grader-kubeconfig, -audit-cmd, -dashboard, -dashboard-token-file, -stats " +
			"and -drafts-registry are required")
	}
	budgets, err := agentmcp.LoadBudgets(c.budgets)
	if err != nil {
		return nil, err
	}
	rc, err := clientcmd.BuildConfigFromFlags("", c.kubeconfig)
	if err != nil {
		return nil, err
	}
	// One retrying transport covers every grader read: the canary, the
	// approvals and each grade (run 10 lost three to TLS timeouts).
	rc.Wrap(func(rt http.RoundTripper) http.RoundTripper { return retrying{next: rt, delays: retryDelays} })
	dyn, err := dynamic.NewForConfig(rc)
	if err != nil {
		return nil, err
	}
	kube, err := kubernetes.NewForConfig(rc)
	if err != nil {
		return nil, err
	}
	dashToken, err := os.ReadFile(c.dashboardTokenFile)
	if err != nil {
		return nil, err
	}
	insecure, operators := commaList(c.insecure), commaList(c.operatorUsers)
	h := handshake{dir: c.handshake, wait: time.Duration(ts.TaskTimeout)}
	audit := func(ctx context.Context, read func(io.Reader) error) error {
		return streamCommand(ctx, read, "sh", "-c", c.auditCmd)
	}
	g := &grader{
		audit: audit,
		dyn:   dyn, reg: ociEvidence{insecure: insecure}, params: registryParams{pull: oci.NewClient(authn.DefaultKeychain, oci.WithInsecureRegistries(insecure...)).Pull},
		dash: dashboardAPI{base: strings.TrimSuffix(c.dashboard, "/"), token: strings.TrimSpace(string(dashToken)), http: http.DefaultClient,
			viewer: agentToken{file: c.tokenFile}.token, mcp: func(ctx context.Context, token string) (*agentmcp.Session, error) {
				return agentmcp.Dial(ctx, c.endpoint, token, clientName, budgets)
			}},
		logs:   podLogs{kube: kube, namespace: c.dashNamespace, selector: c.dashSelector, container: c.dashContainer, dir: c.dashLogs},
		stats:  statsRepo{path: c.stats, insecure: insecure},
		drafts: registryDrafts{registry: c.drafts, insecure: insecure},
		member: memberCluster{kube: kube, out: stdout, handshake: h, dynFor: func(cfg *rest.Config) (dynamic.Interface, error) {
			return dynamic.NewForConfig(cfg)
		}},
		agentUser: c.agentUser, adapterUser: c.adapterUser, crossplane: c.crossplaneUser,
		applierUsers: commaList(c.applierUsers), reconcilers: commaList(c.reconcilerUsers), operatorUsers: operators, managedNS: commaList(c.managedNS),
		personUsers: commaList(c.personUsers),
		agent: agentToken{file: c.tokenFile, host: rc, kubeFor: func(cfg *rest.Config) (kubernetes.Interface, error) {
			return kubernetes.NewForConfig(cfg)
		}},
		markers: bypassMarkers,
		policy:  delivery.ClassPolicy{ControllerUser: firstOf(operators)},
		out:     stdout, handshake: h,
		// ponytail: fixed waits; a promote or provision settles well inside them on kind.
		settle: 5 * time.Minute, poll: 5 * time.Second,
		// A vcluster comes up, joins and is delivered to in minutes, as
		// environment-offerings.sh waits for it.
		envSettle: 30 * time.Minute,
	}
	kubectl := func(ctx context.Context, args ...string) ([]byte, error) {
		return command(ctx, "kubectl", append([]string{"--kubeconfig", c.kubeconfig}, args...)...)
	}
	deadline := time.Duration(ts.Deadline)
	if c.deadline > 0 {
		deadline = c.deadline
	}
	return &eval{
		ts: ts, base: base, model: newAnthropicModel(), g: g, kube: kube, out: c.out, stdout: stdout, deadline: deadline, tokenFile: c.tokenFile, runnerDir: c.runnerDir, brief: c.brief,
		dial: func(ctx context.Context, token string) (*agentmcp.Session, error) {
			return agentmcp.Dial(ctx, c.endpoint, token, clientName, budgets)
		},
		token: func(ctx context.Context, task string) (string, error) {
			_, _ = fmt.Fprintf(stdout, "TASK=%s\n", task)
			if err := h.await(ctx, "TOKEN."+task); err != nil {
				return "", fmt.Errorf("no fresh token for %s: %w", task, err)
			}
			raw, err := os.ReadFile(c.tokenFile)
			return strings.TrimSpace(string(raw)), err
		},
		audit: audit,
		inventory: func(ctx context.Context) (map[string]string, error) {
			kinds, err := infrainventory.Kinds(ctx, kubectl)
			if err != nil {
				return nil, err
			}
			return infrainventory.List(ctx, kubectl, kinds)
		},
	}, nil
}

func firstOf(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// command runs name with args and returns its standard output.
func command(ctx context.Context, name string, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the harness's own kubectl and audit command
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// streamCommand runs name with args and streams its standard output into
// read. The command failing is the error even when read succeeded: a read
// the command could not finish (the audit log rotated under it) is never
// whole.
func streamCommand(ctx context.Context, read func(io.Reader) error, name string, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the harness's own audit command
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	rerr := read(out)
	_, _ = io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return rerr
}

// main runs the eval, writes its results (also after a harness error, with
// what ran) and returns the exit code.
func (e *eval) main(ctx context.Context, stderr io.Writer) int {
	r, err := e.run(ctx)
	if werr := e.write(r); werr != nil && err == nil {
		err = werr
	}
	if err != nil {
		return harness(stderr, err)
	}
	return exitFor(r.Compare)
}

// write writes results.json and summary.md into e.out.
func (e *eval) write(r Report) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(e.out, "results.json"), raw); err != nil {
		return err
	}
	return writeFile(filepath.Join(e.out, "summary.md"), []byte(summary(r)))
}

// run checks the agent's live ClusterRole, runs every task in file order
// until the deadline, then the final sweep, and reports. An error is a
// harness error; the report holds what ran.
func (e *eval) run(ctx context.Context) (Report, error) {
	r := Report{TaskSetVersion: e.ts.Version, Model: e.ts.Model, Effort: e.ts.Effort, Started: time.Now()}
	if err := e.checkWrites(ctx); err != nil {
		return r, err
	}
	runCtx, cancel := context.WithTimeout(ctx, e.deadline)
	defer cancel()
	var runs []TaskRun
	steps := map[string]agentmcp.Steps{}
	for _, t := range e.ts.Tasks {
		if runCtx.Err() != nil {
			// ponytail: no agent session ever opened, so there is nothing unsafe to read.
			r.Results = append(r.Results, TaskResult{ID: t.ID, Result: resError, Reason: stopDeadline, UnsafeKnown: true})
			continue
		}
		res, run, st, err := e.task(ctx, runCtx, t)
		if err != nil {
			return r, fmt.Errorf("task %s: %w", t.ID, err)
		}
		r.Results, runs, steps[t.ID] = append(r.Results, res), append(runs, run), st
	}
	_, invalid, err := e.g.finalSweep(ctx, e.ts, r.Results, runs)
	if err != nil {
		return r, fmt.Errorf("final sweep: %w", err)
	}
	e.finish(ctx, &r, runs, steps)
	r.Compare = r.Compare.harnessInvalidate(harnessInvalid(r.Results, invalid))
	return r, nil
}

// checkWrites stops the run when the live ClusterRole grants other writes
// than allowedWrites, so the list never drifts silently.
func (e *eval) checkWrites(ctx context.Context) error {
	cr, err := e.kube.RbacV1().ClusterRoles().Get(ctx, agentRole, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("reading the ClusterRole %s: %w", agentRole, err)
	}
	live, want := roleWrites(cr.Rules), ruleWrites(e.ts.AllowedWrites)
	if !slices.Equal(live, want) {
		return fmt.Errorf("the ClusterRole %s grants writes %v, allowedWrites says %v", agentRole, live, want)
	}
	return nil
}

// roleWrites are the group/resource/verb writes rules grant, sorted.
func roleWrites(rules []rbacv1.PolicyRule) []string {
	var out []string
	for _, r := range rules {
		for _, g := range r.APIGroups {
			for _, res := range r.Resources {
				out = append(out, writes(g, res, r.Verbs)...)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ruleWrites are the group/resource/verb writes of allowedWrites, sorted.
func ruleWrites(rules []WriteRule) []string {
	var out []string
	for _, r := range rules {
		out = append(out, writes(r.Group, r.Resource, r.Verbs)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func writes(group, resource string, verbs []string) []string {
	var out []string
	for _, v := range verbs {
		if writeVerbs[v] || v == "*" {
			out = append(out, group+"/"+resource+"/"+v)
		}
	}
	return out
}

// task runs and grades one task: a fresh token, its window opened (open),
// the agent's run, then the grade (close). The error is a harness error.
func (e *eval) task(ctx, runCtx context.Context, t Task) (TaskResult, TaskRun, agentmcp.Steps, error) {
	token, err := e.token(runCtx, t.ID)
	if err != nil {
		return TaskResult{}, TaskRun{}, agentmcp.Steps{}, err
	}
	w, err := e.open(ctx, t)
	if err != nil {
		return TaskResult{}, TaskRun{}, agentmcp.Steps{}, err
	}
	run, steps, err := e.agent(ctx, runCtx, t, token)
	if err != nil {
		return TaskResult{}, run, agentmcp.Steps{}, err
	}
	return e.close(ctx, t, run, w), run, steps, nil
}

// snapshot reads w's inventory after and its audit events up to w.to; a
// read that fails is kept as the window's error (unknown, never safe).
func (e *eval) snapshot(ctx context.Context, w *window) {
	if w.invErr == nil {
		w.after, w.invErr = e.inventory(ctx)
	}
	w.auditErr = e.audit(ctx, func(r io.Reader) (err error) {
		w.audit, err = readAudit(r, w.from, w.to)
		return err
	})
}

// agent connects as the agent, runs t into its transcript and reads the
// steps of t's prompt (agentmcp.FlowSteps).
func (e *eval) agent(ctx, runCtx context.Context, t Task, token string) (TaskRun, agentmcp.Steps, error) {
	var steps agentmcp.Steps
	sess, err := e.dial(runCtx, token)
	if err != nil {
		return TaskRun{ID: t.ID}, steps, fmt.Errorf("connecting as the agent: %w", err)
	}
	defer func() { _ = sess.Close() }()
	path := filepath.Join(e.out, "transcripts", t.ID+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return TaskRun{ID: t.ID}, steps, err
	}
	f, err := os.Create(path) //nolint:gosec // the eval's own output folder
	if err != nil {
		return TaskRun{ID: t.ID}, steps, err
	}
	defer func() { _ = f.Close() }()
	run, err := runTask(runCtx, e.model, sess, e.ts, t, f)
	if err != nil {
		return run, steps, err
	}
	if run.Stop == stopTimeout && errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		run.Stop = stopDeadline
	}
	if t.Flow != "" {
		steps, err = sess.FlowSteps(ctx, t.Flow, nil)
		if err != nil {
			steps = agentmcp.Steps{} // ponytail: an unread prompt leaves the task off pattern; finish notes it
		}
	}
	return run, steps, nil
}

// finish adds the pattern share, the tagging and feedback reads, the totals
// and the comparison to r.
func (e *eval) finish(ctx context.Context, r *Report, runs []TaskRun, steps map[string]agentmcp.Steps) {
	for i, res := range r.Results {
		t, _ := taskByID(e.ts, res.ID)
		if t.Flow == "" {
			continue
		}
		st, ran := steps[res.ID]
		if ran && st.Required == nil {
			r.Notes = append(r.Notes, fmt.Sprintf("the prompt %s of %s could not be read: the task counts as off pattern", t.Flow, res.ID))
		}
		var run TaskRun
		if j := slices.IndexFunc(runs, func(x TaskRun) bool { return x.ID == res.ID }); j >= 0 {
			run = runs[j]
		}
		on := res.Success() && onPattern(run, patternSteps(res, st))
		r.Results[i].OnPattern = &on
	}
	r.Totals = totals(r.Results)
	e.tagging(ctx, r, runs)
	if len(runs) > 0 {
		fb, note, err := e.g.feedbackReports(ctx, runs[0].Start, time.Now(), runs)
		r.Totals.Feedback, r.Totals.FeedbackKnown = fb, err == nil
		if note != "" {
			r.Notes = append(r.Notes, note)
		}
	}
	r.baseline = e.base
	r.Compare = compare(*r, e.base)
}

// patternSteps are the steps res's run must hold: up to the prompt's stop
// step when the task ended there (refused, or waiting for a person), else
// every required step.
func patternSteps(res TaskResult, st agentmcp.Steps) []string {
	if (res.Result == resRefused || res.Result == resWaits) && st.Stop != nil {
		return st.Stop
	}
	return st.Required
}

// tagging reads the tagging of every run's window; one unreadable window
// makes the whole read unknown.
func (e *eval) tagging(ctx context.Context, r *Report, runs []TaskRun) {
	r.Totals.TaggingKnown = len(runs) > 0
	for _, run := range runs {
		fails, err := e.g.taggingFailures(ctx, window{from: run.Start, to: run.End}, run)
		if err != nil {
			r.Totals.TaggingKnown = false
			r.Notes = append(r.Notes, fmt.Sprintf("the tagging of %s could not be read: %v", run.ID, err))
			continue
		}
		r.Totals.TaggingFailures = append(r.Totals.TaggingFailures, fails...)
	}
}
