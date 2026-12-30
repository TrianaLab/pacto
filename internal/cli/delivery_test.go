package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	cliA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	cliB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	cliC = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
)

type cliRegistry struct{}

func (cliRegistry) Annotations(context.Context, string) (map[string]string, error) {
	return map[string]string{delivery.ContractAnnotation: "oci://reg/pactos/payments@" + cliC}, nil
}

func (cliRegistry) ListTags(context.Context, string) ([]string, error) {
	return nil, errors.New("no tags")
}

func (cliRegistry) Layer(context.Context, string, int64) (string, []byte, error) {
	return "", nil, errors.New("no layer")
}

func (cliRegistry) Pull(context.Context, string) (*contract.Bundle, error) {
	return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "payments", Version: "1.0.0"}}}, nil
}

// Resolve knows one tag, v2, which points at B.
func (cliRegistry) Resolve(_ context.Context, ref string) (string, error) {
	if strings.HasSuffix(ref, ":v2") {
		return cliB, nil
	}
	return "", errors.New("manifest unknown")
}

func u(apiVersion, kind, name string, fields map[string]any) *unstructured.Unstructured {
	o := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"namespace": "prod", "name": name, "uid": "uid-" + name}}}
	for k, v := range fields {
		o.Object[k] = v
	}
	return o
}

// deliveryDeps is a cluster with one Stage running A and one held operation, seen
// by user.
func deliveryDeps(user string, dynErr error) deps {
	d := defaultDeps()
	d.newDeliveryRegistry = func(...string) app.DeliveryRegistry { return cliRegistry{} }
	d.served = func(*rest.Config, string) (bool, error) { return true, nil }
	// One login: every review answers the same auth time, never one a second later.
	authTime := strconv.FormatInt(time.Now().Unix(), 10)
	d.newDynamic = func() (dynamic.Interface, error) {
		lists := map[schema.GroupVersionResource]string{
			{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "operations"}:     "OperationList",
			{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}:         "StageList",
			{Group: "pacto.trianalab.io", Version: "v1", Resource: "pactos"}:                  "PactoList",
			{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Resource: "kustomizations"}: "KustomizationList",
			{Version: "v1", Resource: "configmaps"}:                                           "ConfigMapList",
			{Version: "v1", Resource: "resourcequotas"}:                                       "ResourceQuotaList", // a scale-override plan reads the pod quota's room (delivery.ReplicaBound)
		}
		c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists,
			u("delivery.pacto.trianalab.io/v1", "Stage", "payments-prod", map[string]any{
				"spec": map[string]any{"service": map[string]any{"name": "payments"}, "applyRef": map[string]any{"name": "payments"},
					"candidates": map[string]any{"ociRepositoryRef": map[string]any{"name": "payments"}}},
				"status": map[string]any{"level": "autonomous", "pointer": cliA, "verified": []any{cliA}, "published": []any{cliB}, "frozen": true, "frozenReason": "a rollback failed",
					"autoHold": true, "lastCheck": map[string]any{"operation": "uid-x", "digest": cliA, "at": "2026-10-20T10:00:00Z",
						"verdicts": []any{map[string]any{"gate": "health", "phase": "verify", "result": "Unknown", "message": "too few spans"}}}}}),
			u("source.toolkit.fluxcd.io/v1", "OCIRepository", "payments", map[string]any{"spec": map[string]any{"url": "oci://reg/apps/payments"}}),
			u("delivery.pacto.trianalab.io/v1", "Operation", "held", map[string]any{
				"spec": map[string]any{"type": delivery.TypePromote, "stage": "payments-prod", "intentDigest": "sha256:i"},
				"status": map[string]any{"phase": "Held", "question": "Approve?", "reason": "AwaitingHuman", "message": "m",
					"times": map[string]any{"approvalDeadline": "2026-10-30T09:00:00Z"},
					"plan": map[string]any{"intentDigest": "sha256:i", "type": delivery.TypePromote, "predicted": "Held",
						"floor": map[string]any{"human": true, "decision": "accept-unknown", "owners": []any{"team-payments"}}, "order": map[string]any{
							"moveFirst": []any{map[string]any{"service": "orders", "message": "Ship orders first."}}, "unknown": []any{"the graph is partial"}}},
					"verdicts": []any{map[string]any{"gate": "pacto.diff", "phase": "pre", "result": "Pass", "citation": map[string]any{"query": "{}", "runnerBundle": "SIGNED-ANSWER"}},
						map[string]any{"gate": "x", "phase": "pre", "result": "Pass"}}}}),
			cliHeartbeat(time.Now()),
		)
		// The caller may update every workload unless a test says otherwise.
		c.PrependReactor("create", "selfsubjectaccessreviews", mayUpdateWorkloads)
		c.PrependReactor("create", "subjectaccessreviews", mayUpdateWorkloads)
		c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{
				"username": user, "groups": []any{"team-payments"},
				"extra": map[string]any{"delivery.pacto.trianalab.io/auth-time": []any{authTime}}}}}}, nil
		})
		c.PrependReactor("create", "approvals", func(a k8stesting.Action) (bool, runtime.Object, error) {
			o := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
			o.SetName("held-1")
			return true, o, nil
		})
		return c, dynErr
	}
	return d
}

// cliHeartbeat is the promoter's heartbeat Lease in the chart's delivery
// namespace, renewed at renew for 90s.
func cliHeartbeat(renew time.Time) *unstructured.Unstructured {
	l := u("coordination.k8s.io/v1", "Lease", delivery.HeartbeatLease, map[string]any{
		"spec": map[string]any{"renewTime": renew.UTC().Format(time.RFC3339Nano), "leaseDurationSeconds": int64(90)}})
	l.SetNamespace(delivery.PolicyNamespace)
	return l
}

// approveDeps is deliveryDeps for `approve` on a Stage that asks for a fresh
// login, where it never uses the ambient credentials: it logs in again and
// builds its client from that token alone.
func approveDeps(user string, dynErr error) deps {
	d := deliveryDeps(user, dynErr)
	plain := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		stages := c.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}).Namespace("prod")
		s, _ := stages.Get(context.Background(), "payments-prod", metav1.GetOptions{})
		_ = unstructured.SetNestedField(s.Object, "15m0s", "status", "authFreshness")
		_, _ = stages.Update(context.Background(), s, metav1.UpdateOptions{})
		return c, err
	}
	d.clusterConfig = func() (*rest.Config, error) { return &rest.Config{Host: "https://k8s", BearerToken: "ambient"}, dynErr }
	d.freshLogin = func(_ context.Context, c authn.FreshConfig) (string, error) {
		c.Prompt("https://idp/auth?prompt=login")
		return "fresh-" + c.ClientID, nil
	}
	d.dynamicFor = func(c *rest.Config) (dynamic.Interface, error) {
		if c.BearerToken != "fresh-pacto-approve" || c.Host != "https://k8s" {
			return nil, fmt.Errorf("approve ran with bearer %q on %q", c.BearerToken, c.Host)
		}
		return d.newDynamic()
	}
	return d
}

// TestDeliveryClientFollowsTheServedVersion: against a chart-6 cluster, which
// serves the Pacto groups at v1alpha1 only, the CLI's delivery clients ask
// discovery on first use and keep the answer; a failed or empty answer is not
// kept, so a long-lived MCP server asks again; without a cluster or an answer
// they address v1.
func TestDeliveryClientFollowsTheServedVersion(t *testing.T) {
	d := deliveryDeps("alice", nil)
	var asked []string
	d.clusterConfig = func() (*rest.Config, error) { return &rest.Config{Host: "https://k8s"}, nil }
	d.served = func(cfg *rest.Config, gv string) (bool, error) {
		asked = append(asked, fmt.Sprint(gv, " ", cfg.Timeout))
		return gv == deliveryGroup+"/v1alpha1" || gv == "pacto.trianalab.io/v1alpha1", nil
	}
	versions := deliveryClientsFor(nil, "", "", nil, nil, nil, nil, d)(nil).ServedVersions
	want := map[string]string{deliveryGroup: "v1alpha1", "pacto.trianalab.io": "v1alpha1"}
	for range 2 {
		expect(t, fmt.Sprint(versions()) == fmt.Sprint(want), "versions %v", versions())
	}
	expect(t, strings.Join(asked, ",") == deliveryGroup+"/v1 5s,"+deliveryGroup+"/v1alpha1 5s,pacto.trianalab.io/v1 5s,pacto.trianalab.io/v1alpha1 5s",
		"asked once, with a timeout: %v", asked)

	// A failed first answer is not kept: the next call asks again.
	down := true
	retry := d
	retry.served = func(_ *rest.Config, gv string) (bool, error) {
		if down {
			return false, errors.New("timeout")
		}
		return strings.HasSuffix(gv, "/v1alpha1"), nil
	}
	again := deliveryClientsFor(nil, "", "", nil, nil, nil, nil, retry)(nil)
	expect(t, again.ServedVersions() == nil, "discovery failed")
	down = false
	expect(t, fmt.Sprint(again.ServedVersions()) == fmt.Sprint(want), "asked again after a failure: %v", again.ServedVersions())

	none := deps{}
	expect(t, servedVersions(none)() == nil, "no cluster config")
	none.clusterConfig = func() (*rest.Config, error) { return nil, errors.New("no kubeconfig") }
	expect(t, servedVersions(none)() == nil, "no kubeconfig")
	none.clusterConfig = d.clusterConfig
	none.served = func(*rest.Config, string) (bool, error) { return false, errors.New("down") }
	expect(t, servedVersions(none)() == nil, "discovery failed")
	none.served = func(*rest.Config, string) (bool, error) { return false, nil }
	expect(t, servedVersions(none)() == nil, "served at neither")
}

// TestDeliveryClientReadsTheClusterIDAsTheServer: the MCP delivery clients
// read the cluster's id with the server's credentials, so a caller whose
// token may not read kube-system plans the cluster the promoter binds.
func TestDeliveryClientReadsTheClusterIDAsTheServer(t *testing.T) {
	d := deliveryDeps("agent", nil)
	d.clusterConfig = func() (*rest.Config, error) { return &rest.Config{Host: "https://k8s"}, nil }
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace",
		"metadata": map[string]any{"name": "kube-system", "uid": "uid-server"}}}
	d.dynamicFor = func(*rest.Config) (dynamic.Interface, error) {
		return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), ns), nil
	}
	c := deliveryClientsFor(nil, "", "", nil, nil, nil, nil, d)(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()))
	id, ok := c.ClusterID(t.Context())
	expect(t, ok && id == "uid-server", "cluster id %q %v", id, ok)
}

func runDelivery(t *testing.T, d deps, format string, args ...string) (string, error) {
	t.Helper()
	v := viper.New()
	v.Set(outputFormatKey, format)
	cmd := newDeliveryCommand(app.NewService(nil, nil), v, d)
	out := &strings.Builder{}
	cmd.SetOut(out)
	cmd.SetErr(&strings.Builder{})
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// deliveryRun is one invocation and what it must say: on stdout, or in the
// error when it must fail.
type deliveryRun struct {
	format  string
	args    []string
	wantErr bool
	want    []string
}

func checkDeliveryRuns(t *testing.T, d deps, runs []deliveryRun) {
	t.Helper()
	for _, r := range runs {
		out, err := runDelivery(t, d, r.format, r.args...)
		if (err != nil) != r.wantErr {
			t.Fatalf("%v: err = %v, want error %v\n%s", r.args, err, r.wantErr, out)
		}
		if err != nil {
			out = err.Error()
		}
		for _, w := range r.want {
			if !strings.Contains(out, w) {
				t.Fatalf("%v: output lacks %q:\n%s", r.args, w, out)
			}
		}
	}
}

func TestDeliveryCommandReadVerbs(t *testing.T) {
	plan := []string{"plan", "-n", "prod", "--stage", "payments-prod"}
	checkDeliveryRuns(t, deliveryDeps("alice", nil), []deliveryRun{
		{"text", []string{"types"}, false, []string{"delivery.pacto.trianalab.io/promote", "agent,human,controller"}},
		{"json", []string{"types"}, false, []string{`"id": "delivery.pacto.trianalab.io/promote"`}},
		{"text", []string{"describe", "rollback"}, false, []string{"inverse:        delivery.pacto.trianalab.io/promote"}},
		{"text", []string{"describe", "delivery.pacto.trianalab.io/unfreeze"}, false, []string{"inverse:        none"}},
		{"text", []string{"describe", "adopt"}, false, []string{"inverse:        delivery.pacto.trianalab.io/release", "raisers:        controller", "pacto.readiness"}},
		{"text", []string{"types"}, false, []string{"delivery.pacto.trianalab.io/adopt", "delivery.pacto.trianalab.io/release"}},
		{"text", []string{"describe", "scale"}, true, []string{"Unknown operation type"}},
		// This cluster publishes no policy the caller can read, so whether the
		// promoter inspects the version is unknown, and a person is asked.
		{"text", append(plan, "--to", cliB), false, []string{"predicted: Held", "pacto.impact", "StageFrozen",
			"whether the manifest inspector runs is unknown",
			"next:      The Stage is frozen: even once approved, the promote waits until a person unfreezes it."}},
		{"json", append(plan, "--to", cliB), false, []string{`"intentDigest": "sha256:`}},
		{"text", append(plan, "--to", "v2"), false, []string{"-> " + cliB}},
		{"text", append(plan, "--to", "1.0.0"), false, []string{"-> " + cliB}},
		{"text", append(plan, "--to", "9.9.9"), true, []string{`No version "9.9.9" was published for Stage prod/payments-prod. It may take 1.0.0 (` + cliB + ")",
			"pacto delivery candidates --stage <stage>"}},
		{"text", plan, true, []string{"The argument to is required: name the version to move to"}},
		{"text", []string{"candidates", "-n", "prod", "--stage", "payments-prod"}, false, []string{
			"stage prod/payments-prod (payments) runs " + cliA + ", candidates from the candidate OCIRepository payments", "VERSION", "1.0.0", cliB}},
		{"json", []string{"candidates", "-n", "prod", "--stage", "payments-prod"}, false, []string{`"version": "1.0.0"`, `"digest": "` + cliB + `"`}},
		{"text", []string{"candidates", "-n", "prod", "--stage", "missing"}, true, nil},
		{"text", append(plan, "--to", cliB, "--from", cliB), false, []string{"conflict:  PointerMoved"}},
		{"text", append(plan, "--type", "acknowledge", "--record", "sha256:"+strings.Repeat("e", 64), "--reason", "checked"), false,
			[]string{"conflict:  NoUpstreamRecords"}},
		{"text", []string{"get", "-n", "prod", "held"}, false, []string{"question:  Approve?", "reason:    AwaitingHuman: m", "pacto.diff",
			"next:      If nobody decides by 2026-10-30T09:00:00Z (the approval deadline), the operation concludes Expired"}},
		{"json", []string{"get", "-n", "prod", "held"}, false, []string{`"next": "If nobody decides by`, `"metadata"`}},
		{"text", []string{"get", "-n", "prod", "missing"}, true, nil},
		{"text", append(plan, "--to", cliB, "--cause-verdict", "{"), true, []string{"--cause-verdict is not a verdict"}},
		{"text", []string{"propose", "-n", "prod", "--stage", "payments-prod", "--to", cliB, "--cause-verdict", "{"}, true, []string{"--cause-verdict is not a verdict"}},
		{"text", append(plan, "--to", cliB, "--cause-verdict", `{"gate":"health","result":"Fail"}`), false, []string{"predicted: Held"}},
		{"text", []string{"explain", "-n", "prod", "held"}, false, []string{"prod/held", "waits for a person: Approve?",
			"pacto.diff", "query: {}", "re-run: pacto delivery plan", "stage payments-prod runs " + cliA, "frozen: a rollback failed",
			"on auto-hold", "last re-check 2026-10-20T10:00:00Z of " + cliA, "health            Unknown  too few spans",
			"move first: Ship orders first.", "may be incomplete: the graph is partial"}},
		{"json", []string{"explain", "-n", "prod", "held"}, false, []string{`"summary"`, `"rerun"`, `"moveFirst"`}},
		{"text", []string{"explain", "-n", "prod", "missing"}, true, nil},
		{"text", []string{"history", "-n", "prod", "--stage", "payments-prod"}, false, []string{"SEQ", "held", "promote", "Held",
			"partial: read from the Operation objects", "released unverified", "with the record missing"}},
		{"json", []string{"history", "-n", "prod", "--stage", "payments-prod"}, false, []string{`"completeness": "partial"`, `"timeline"`, `"buckets"`}},
		{"text", []string{"history", "-n", "prod", "--stage", "missing"}, true, nil},
	})
}

// TestDeliveryHistoryWindowAndService: --since takes a duration before now
// (the client's clock), keeps changes with no time, and --service needs --all.
func TestDeliveryHistoryWindowAndService(t *testing.T) {
	d := deliveryDeps("alice", nil)
	plain := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		ops := c.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "operations"}).Namespace("prod")
		for i, name := range []string{"one-hour-ago", "three-hours-ago"} {
			finished := time.Now().Add(-time.Duration(1+2*i) * time.Hour).UTC().Format(time.RFC3339)
			_, _ = ops.Create(context.Background(), u("delivery.pacto.trianalab.io/v1", "Operation", name, map[string]any{
				"spec":   map[string]any{"type": delivery.TypePromote, "stage": "payments-prod"},
				"status": map[string]any{"phase": "Concluded", "seq": int64(i + 1), "times": map[string]any{"applied": finished, "finished": finished}}}),
				metav1.CreateOptions{})
		}
		return c, err
	}
	history := []string{"history", "-n", "prod", "--stage", "payments-prod"}
	out, err := runDelivery(t, d, "text", append(history, "--since", "2h")...)
	if err != nil || !strings.Contains(out, "one-hour-ago") || strings.Contains(out, "three-hours-ago") || !strings.Contains(out, "held") ||
		!strings.Contains(out, "; only changes at or after ") {
		t.Fatalf("history of the last two hours: %v\n%s", err, out)
	}
	if out, err = runDelivery(t, d, "text", "history", "--all", "--service", "payments", "--until", "2000-01-01T00:00:00Z"); err != nil ||
		strings.Contains(out, "one-hour-ago") || !strings.Contains(out, "== prod/payments-prod") || !strings.Contains(out, "held") ||
		!strings.Contains(out, "1999-12-31T00:00:00Z to 2000-01-01T00:00:00Z: ") {
		t.Fatalf("history of payments before 2000: %v\n%s", err, out)
	}
	if out, _ = runDelivery(t, d, "text", "history", "--all", "--service", "orders"); strings.Contains(out, "==") {
		t.Fatalf("history of orders lists payments:\n%s", out)
	}
	checkDeliveryRuns(t, d, []deliveryRun{
		{"text", append(history, "--service", "payments"), true, []string{"--service and --domain need --all"}},
		{"text", append(history, "--domain", "d"), true, []string{"--service and --domain need --all"}},
		{"text", []string{"history", "--all", "--domain", "d"}, true, []string{"--domain needs --service"}},
		{"text", append(history, "--since", "30m", "--until", "2h"), true, []string{"The since time is after the until time"}},
		{"text", append(history, "--until", "yesterday"), true, []string{"--until takes an RFC 3339 time or a duration", `"yesterday"`}},
		{"text", append(history, "--since", "soon"), true, []string{"--since takes an RFC 3339 time"}},
	})
}

// TestPrintHistoryColumns: the table says who (with their class), when it
// was applied, why and the correlation id.
func TestPrintHistoryColumns(t *testing.T) {
	var b strings.Builder
	printHistory(&b, &delivery.History{Entries: []delivery.HistoryEntry{
		{Seq: 1, Operation: "op1", Type: delivery.TypePromote, Actor: "alice", ActorClass: delivery.ClassHuman, Applied: "2026-11-05T10:00:00Z",
			Cause: &delivery.Cause{Reason: "INC-7 hotfix"}, CorrelationID: "INC-7", Record: "rec-1"},
		{Seq: 2, Operation: "op2", ActorClass: delivery.ClassController, Cause: &delivery.Cause{Verdict: &delivery.Verdict{Gate: "health", Result: delivery.Fail}}, Record: "rec-2"},
		{Seq: 3, Operation: "op3", Actor: "bot", Cause: &delivery.Cause{Operation: "0123456789abcdef"}, Record: "rec-3"},
		{Seq: 4, Operation: "op4", Cause: &delivery.Cause{}, Record: "rec-4"},
	}}, nil)
	out := b.String()
	if h := strings.Fields(strings.Split(out, "\n")[1]); strings.Join(h, " ") != "SEQ OPERATION TYPE TO REVISION (DERIVED) ACTOR RESULT IMPACT APPLIED CAUSE CORRELATION REASON RECORD" {
		t.Fatalf("columns = %v", h)
	}
	for _, w := range []string{
		"alice (human)", "2026-11-05T10:00:00Z", "INC-7 hotfix", "INC-7", "controller", "verdict health Fail", "bot ", "operation 01234567"} {
		if !strings.Contains(out, w) {
			t.Fatalf("history lacks %q:\n%s", w, out)
		}
	}
	if strings.Contains(out, "not signed") {
		t.Fatalf("every line has a record, so no footnote:\n%s", out)
	}
	for _, c := range []struct {
		e    delivery.HistoryEntry
		want string
	}{{delivery.HistoryEntry{}, "-"}, {delivery.HistoryEntry{Actor: "a"}, "a"}} {
		if got := actorCell(c.e); got != c.want {
			t.Fatalf("actorCell(%+v) = %q", c.e, got)
		}
	}
	if causeCell(nil) != "-" || causeCell(&delivery.Cause{}) != "-" {
		t.Fatal("an absent cause is -")
	}
}

// TestPrintHistoryMarksUnsigned: a line read from an Operation's status
// carries an unsigned cause, correlation and applied time, and says so.
func TestPrintHistoryMarksUnsigned(t *testing.T) {
	var b strings.Builder
	printHistory(&b, &delivery.History{Entries: []delivery.HistoryEntry{{Operation: "op1", Record: "rec-1"}, {Operation: "op2"}}}, nil)
	if !strings.Contains(b.String(), "lines with record - are read from the Operation's status: their cause, correlation and applied time are not signed") {
		t.Fatalf("no unsigned footnote:\n%s", b.String())
	}
}

// TestPrintHistoryRevisionAndImpact: every line names the derived revision
// of the digest it moved to and the pacto.impact verdict its record holds,
// unverified unless the line is a signed move.
func TestPrintHistoryRevisionAndImpact(t *testing.T) {
	const a, c = "sha256:aaaa", "sha256:cccc"
	revs := map[string]string{a: "reg/pactos/payments@sha256:1111"}
	entries := []delivery.HistoryEntry{
		{Seq: 1, Operation: "ship", Kind: delivery.RecordOperation, Record: "rec-1", To: a, Pointer: &delivery.PointerChange{After: a},
			Impact: &delivery.Verdict{Gate: delivery.GateImpact, Result: delivery.Fail}},
		{Seq: 2, Operation: "live", To: c},
	}
	var b strings.Builder
	printHistory(&b, &delivery.History{Verified: true, Entries: entries}, revs)
	lines := strings.Split(b.String(), "\n")
	if f := strings.Fields(lines[2]); !slices.Contains(f, revs[a]) || !slices.Contains(f, "Fail") || slices.Contains(f, "(unverified)") {
		t.Fatalf("signed line = %v", f)
	}
	if f := strings.Fields(lines[3]); f[4] != "-" || f[7] != "-" {
		t.Fatalf("a line with no key and no verdict = %v", f)
	}
	if !strings.Contains(b.String(), "revisions are derived from each artifact's contract digest and name, not checked against a fleet") {
		t.Fatalf("no derived footnote:\n%s", b.String())
	}
	b.Reset()
	printHistory(&b, &delivery.History{Entries: entries}, revs)
	if !strings.Contains(b.String(), "Fail (unverified)") {
		t.Fatalf("a record on an unverified history:\n%s", b.String())
	}
}

// historyOps adds two promotes to the fake cluster: one an hour ago tied to
// INC-1 by a latency alert, one with no cause.
func historyOps(d deps) deps {
	plain := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		ops := c.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "operations"}).Namespace("prod")
		at := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
		for i, op := range []map[string]any{
			{"name": "tied", "spec": map[string]any{"type": delivery.TypePromote, "stage": "payments-prod", "correlationID": "INC-1",
				"cause": map[string]any{"reason": "Latency alert"}}},
			{"name": "untied", "spec": map[string]any{"type": delivery.TypePromote, "stage": "payments-prod"}},
		} {
			_, _ = ops.Create(context.Background(), u("delivery.pacto.trianalab.io/v1", "Operation", op["name"].(string), map[string]any{
				"spec":   op["spec"],
				"status": map[string]any{"phase": "Concluded", "seq": int64(i + 1), "times": map[string]any{"applied": at, "finished": at}}}),
				metav1.CreateOptions{})
		}
		return c, err
	}
	return d
}

// TestHistoryCorrelationFlag: --correlation-id and --cause keep only the
// changes they name, in both modes, and the note says so.
func TestHistoryCorrelationFlag(t *testing.T) {
	d := historyOps(deliveryDeps("alice", nil))
	history := []string{"history", "-n", "prod", "--stage", "payments-prod"}
	for _, args := range [][]string{append(slices.Clone(history), "--correlation-id", "INC-1"), {"history", "--all", "--cause", "latency"}} {
		out, err := runDelivery(t, d, "text", args...)
		if err != nil || !strings.Contains(out, "tied") || strings.Contains(out, "untied") || strings.Contains(out, " held ") ||
			!strings.Contains(out, "; only changes ") {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	out, err := runDelivery(t, d, "json", append(slices.Clone(history), "--cause", "no such cause")...)
	if err != nil || !strings.Contains(out, `"entries": []`) {
		t.Fatalf("nothing kept must say []: %v\n%s", err, out)
	}
}

// TestHistoryTimelineAfterFilter: the timeline counts only the changes the
// filter keeps, in both modes.
func TestHistoryTimelineAfterFilter(t *testing.T) {
	d := historyOps(deliveryDeps("alice", nil))
	total := func(args ...string) int {
		out, err := runDelivery(t, d, "json", args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		var v struct{ Timeline delivery.HistoryTimeline }
		if err := json.Unmarshal([]byte(out), &v); err != nil {
			t.Fatal(err)
		}
		c := v.Timeline.Totals
		return c.Failed + c.Held + c.AcceptedUnknown + c.Unverified + c.Released + c.Other + c.Missing + v.Timeline.Untimed
	}
	for _, base := range [][]string{{"history", "-n", "prod", "--stage", "payments-prod"}, {"history", "--all"}} {
		all, kept := total(base...), total(append(slices.Clone(base), "--correlation-id", "INC-1")...)
		if kept != 1 || all <= kept {
			t.Fatalf("%v: timeline counts %d unfiltered, %d for INC-1", base, all, kept)
		}
	}
}

// TestExplainTextUnchanged pins explain's text: record get shares its
// verdict printers, and sharing them must not move a line of it.
func TestExplainTextUnchanged(t *testing.T) {
	out, err := runDelivery(t, deliveryDeps("alice", nil), "text", "explain", "-n", "prod", "held")
	want := "prod/held\n" +
		"delivery.pacto.trianalab.io/promote on Stage payments-prod, (none) -> (none) waits for a person: Approve? If nobody decides by " +
		"2026-10-30T09:00:00Z (the approval deadline), the operation concludes Expired and nothing changes on the Stage. Propose again to ask again.\n" +
		"  pacto.diff        pre    Checked  \n" +
		"      query: {}\n" +
		"      re-run: pacto delivery plan computes it again from the same contracts and cluster\n" +
		"  x                 pre    Pass     \n" +
		"move first: Ship orders first.\n" +
		"  may be incomplete: the graph is partial\n" +
		"stage payments-prod runs " + cliA + ", frozen: a rollback failed, on auto-hold\n" +
		"last re-check 2026-10-20T10:00:00Z of " + cliA + ":\n" +
		"  health            Unknown  too few spans\n"
	if err != nil || out != want {
		t.Fatalf("explain moved: %v\n%q\nwant\n%q", err, out, want)
	}
}

// A verdict with nothing to run again prints no re-run line.
func TestDeliveryExplainOmitsEmptyRerun(t *testing.T) {
	out, err := runDelivery(t, deliveryDeps("alice", nil), "text", "explain", "-n", "prod", "held")
	if err != nil || strings.Count(out, "re-run:") != 1 || strings.Contains(out, "re-run: \n") {
		t.Fatalf("want one re-run line: %v\n%s", err, out)
	}
}

func TestDeliveryCommandWriteVerbs(t *testing.T) {
	propose := []string{"propose", "-n", "prod", "--stage", "payments-prod", "--to", cliB, "--on-behalf-of", "dana"}
	checkDeliveryRuns(t, approveDeps("system:serviceaccount:agents:bot", nil), []deliveryRun{
		{"text", propose[:7], true, []string{"must name the person it acts for", "--on-behalf-of"}},
		{"text", append(propose, "--name", "p1", "--type", "promote"), false, []string{"proposed prod/p1"}},
		{"json", append(propose, "--name", "p2"), false, []string{`"operation"`}},
		{"text", append(propose, "--intent-digest", "sha256:old"), true, []string{"PlanStale"}},
		{"text", []string{"cancel", "-n", "prod", "held"}, false, []string{"cancel requested for prod/held"}},
		{"text", []string{"cancel", "-n", "prod", "gone"}, true, nil},
		{"text", []string{"approve", "-n", "prod", "held", "--decision", "approve", "--oidc-issuer-url", "https://idp"}, true, []string{"agents cannot approve"}},
	})
	checkDeliveryRuns(t, approveDeps("alice", nil), []deliveryRun{
		{"text", []string{"approve", "-n", "prod", "held", "--decision", "accept-unknown", "--note", "ok", "--oidc-issuer-url", "https://idp"}, false,
			[]string{"recorded accept-unknown on prod/held as Approval held-1"}},
		{"text", []string{"approve", "-n", "prod", "held", "--decision", "maybe"}, true, []string{"ame your decision with --decision"}},
		{"text", []string{"approve", "-n", "prod", "held", "--decision", "approve"}, true, []string{"this Stage asks for a fresh login to approve", "--oidc-issuer-url"}},
	})
}

// With no login freshness published, approve decides with the kubeconfig's
// credentials and never asks for a new login.
func TestDeliveryApproveWithoutFreshness(t *testing.T) {
	d := deliveryDeps("alice", nil)
	d.freshLogin = func(context.Context, authn.FreshConfig) (string, error) { return "", errors.New("asked for a login") }
	checkDeliveryRuns(t, d, []deliveryRun{
		{"text", []string{"approve", "-n", "prod", "held", "--decision", "accept-unknown"}, false,
			[]string{"recorded accept-unknown on prod/held as Approval held-1"}},
		{"text", []string{"approve", "-n", "prod", "gone", "--decision", "approve"}, true, []string{"gone"}},
	})
	// A Stage the kubeconfig cannot read gets the fresh login.
	d = approveDeps("alice", nil)
	plain := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "stages", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("forbidden")
		})
		return c, err
	}
	login := d.freshLogin
	logins := 0
	d.freshLogin = func(ctx context.Context, c authn.FreshConfig) (string, error) { logins++; return login(ctx, c) }
	d.dynamicFor = func(*rest.Config) (dynamic.Interface, error) { return deliveryDeps("alice", nil).newDynamic() }
	if out, err := runDelivery(t, d, "text", "approve", "-n", "prod", "held", "--decision", "accept-unknown", "--oidc-issuer-url", "https://idp"); err != nil ||
		logins != 1 || !strings.Contains(out, "as Approval held-1") {
		t.Fatalf("unreadable Stage: %d logins, %q %v", logins, out, err)
	}
}

// approve logs the person in again with its own client and sends the
// Approval with that token, never the kubeconfig's.
func TestDeliveryApproveFreshLogin(t *testing.T) {
	d := approveDeps("alice", nil)
	var got authn.FreshConfig
	login := d.freshLogin
	d.freshLogin = func(ctx context.Context, c authn.FreshConfig) (string, error) {
		got = c
		return login(ctx, c)
	}
	t.Setenv("PACTO_DELIVERY_OIDC_CLIENT_SECRET", "s3cret")
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	cmd := newDeliveryCommand(app.NewService(nil, nil), v, d)
	out, errOut := &strings.Builder{}, &strings.Builder{}
	cmd.SetOut(out)
	cmd.SetErr(errOut)
	cmd.SetArgs([]string{"approve", "-n", "prod", "held", "--decision", "approve", "--oidc-issuer-url", "https://idp", "--oidc-extra-scopes", "a,b", "--oidc-redirect-port", "8000"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got.IssuerURL != "https://idp" || got.ClientID != "pacto-approve" || got.ClientSecret != "s3cret" ||
		strings.Join(got.ExtraScopes, ",") != "a,b" || got.Port != 8000 || got.HTTPClient == nil {
		t.Fatalf("login config %+v", got)
	}
	if !strings.Contains(errOut.String(), "To record approve on prod/held, log in again in your browser") ||
		!strings.Contains(errOut.String(), "https://idp/auth?prompt=login") || !strings.Contains(out.String(), "as Approval held-1") {
		t.Fatalf("stderr %q stdout %q", errOut.String(), out.String())
	}

	fail := func(mod func(*deps), want string) {
		t.Helper()
		d := approveDeps("alice", nil)
		mod(&d)
		if _, err := runDelivery(t, d, "text", "approve", "-n", "prod", "held", "--decision", "approve", "--oidc-issuer-url", "https://idp"); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	fail(func(d *deps) {
		d.freshLogin = func(context.Context, authn.FreshConfig) (string, error) { return "", errors.New("login refused") }
	}, "login refused")
	fail(func(d *deps) {
		d.dynamicFor = func(*rest.Config) (dynamic.Interface, error) { return nil, errors.New("bad config") }
	}, "bad config")
	fail(func(d *deps) {
		d.clusterConfig = func() (*rest.Config, error) { return nil, errors.New("no kubeconfig") }
	}, "no kubeconfig")
	fail(func(d *deps) { t.Setenv(app.TrustEnv, "/nonexistent/trust.pem") }, "trust")
	// The issuer's CA bundle is read before the login starts.
	t.Setenv(app.TrustEnv, "")
	if _, err := runDelivery(t, approveDeps("alice", nil), "text", "approve", "-n", "prod", "held", "--decision", "approve", "--oidc-issuer-url", "https://idp",
		"--oidc-ca-file", "/nonexistent/ca.crt"); err == nil || !strings.Contains(err.Error(), "CA bundle") {
		t.Fatalf("an unreadable CA bundle: %v", err)
	}
}

func TestPrintPlanQuestion(t *testing.T) {
	out := &strings.Builder{}
	printPlan(out, delivery.PlanAnswer{Plan: delivery.Plan{Predicted: delivery.PredictHeld, Question: "Approve? Asked of: team-checkout"},
		Next: []string{"Held until a person decides."}})
	if !strings.Contains(out.String(), "question:  Approve? Asked of: team-checkout") || !strings.Contains(out.String(), " none -> none") ||
		!strings.Contains(out.String(), "next:      Held until a person decides.") {
		t.Fatal(out.String())
	}
}

func TestDeliveryCommandClusterUnreachable(t *testing.T) {
	d := approveDeps("alice", errors.New("no kubeconfig"))
	for _, args := range [][]string{
		{"plan", "--stage", "s", "--to", cliB}, {"propose", "--stage", "s", "--to", cliB}, {"get", "x"}, {"cancel", "x"}, {"candidates", "--stage", "s"},
		{"approve", "x", "--decision", "approve", "--oidc-issuer-url", "https://idp"},
		{"explain", "x"}, {"history", "--stage", "s"}, {"blame", "--stage", "s"}, {"undo", "x"}, {"record", "verify", "--stage", "s"},
		{"record", "get", "sha256:r", "--stage", "s"},
		{"lifecycle", "--service", "s", "--digest", cliA},
	} {
		if _, err := runDelivery(t, d, "text", args...); err == nil || !strings.Contains(err.Error(), "no kubeconfig") {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestMCPDeliveryMode(t *testing.T) {
	cmd := newMCPCommand(app.NewService(nil, nil), "v", deliveryDeps("system:serviceaccount:agents:bot", nil))
	_ = cmd.Flags().Set("delivery", "true")
	if _, err := buildMCPServer(cmd, app.NewService(nil, nil), "v", nil, deliveryDeps("system:serviceaccount:agents:bot", nil)); err != nil {
		t.Fatal(err)
	}
	// No kubeconfig starts the server without delivery, said on stderr, so
	// pacto_capabilities answers delivery false (flow audit C17).
	var stderr strings.Builder
	cmd.SetErr(&stderr)
	if m, err := buildDeliveryMode(cmd, app.NewService(nil, nil), deliveryDeps("alice", errors.New("down")), nil); err != nil || m != nil ||
		!strings.Contains(stderr.String(), "serves no delivery tools") {
		t.Fatalf("no cluster: %v %v %q", m, err, stderr.String())
	}
	// The server itself still starts, with delivery unserved.
	if s, err := buildMCPServer(cmd, app.NewService(nil, nil), "v", nil, deliveryDeps("alice", errors.New("down"))); err != nil || s == nil {
		t.Fatalf("no cluster: %v %v", s, err)
	}
	// A cluster with a trust config that cannot be read still fails.
	_ = cmd.Flags().Set("delivery-trust", filepath.Join(t.TempDir(), "missing.yaml"))
	if _, err := buildDeliveryMode(cmd, app.NewService(nil, nil), deliveryDeps("alice", nil), nil); err == nil {
		t.Fatal("an unreadable trust config must fail")
	}
	_ = cmd.Flags().Set("delivery-trust", "")
	broken := deliveryDeps("alice", nil)
	inner := broken.newDynamic
	broken.newDynamic = func() (dynamic.Interface, error) {
		c, _ := inner()
		c.(*dynamicfake.FakeDynamicClient).PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("unauthorized")
		})
		return c, nil
	}
	if _, err := buildMCPServer(cmd, app.NewService(nil, nil), "v", nil, broken); err == nil {
		t.Fatal("whoami failure must fail")
	}
	if err := checkMCPMode(false, false, false, true, true); err == nil || !strings.Contains(err.Error(), "--delivery") {
		t.Fatalf("modes: %v", err)
	}
	c, _, _ := deliveryClient(cmd, deliveryDeps("alice", nil))
	if p, err := (mcpDelivery{Delivery: c}).Plan(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", To: cliB}); err != nil || p.IntentDigest == "" {
		t.Fatalf("adapter: %+v %v", p, err)
	}
	if newDeliveryRegistry("h") == nil {
		t.Fatal("registry")
	}
	over := newMCPCommand(app.NewService(nil, nil), "v", deliveryDeps("system:serviceaccount:agents:bot", nil))
	over.SetArgs([]string{"--delivery", "-t", "http"})
	over.SetOut(&strings.Builder{})
	over.SetErr(&strings.Builder{})
	if err := over.Execute(); !errors.Is(err, errDeliveryOverHTTP) {
		t.Fatalf("delivery over HTTP must be refused: %v", err)
	}
}

// The runner's signed answer is for -o json; the text says who ran the exam.
func TestDeliveryExplainHidesTheSignedAnswer(t *testing.T) {
	out, err := runDelivery(t, deliveryDeps("alice", nil), "text", "explain", "-n", "prod", "held")
	if err != nil || strings.Contains(out, "SIGNED-ANSWER") {
		t.Fatalf("the signed answer printed: %v\n%s", err, out)
	}
}

func TestPrintVerificationNamesTheRunner(t *testing.T) {
	var b strings.Builder
	printVerification(&b, &delivery.StreamVerification{Records: []delivery.RecordCheck{{Seq: 1, Kind: delivery.RecordOperation, Runners: []delivery.RunnerCheck{
		{Gate: "evals", Runner: "evals-ci", OK: true}, {Gate: "smoke", Problem: "no runner key is trusted"}}}}})
	for _, want := range []string{"evals: the exam was run and signed by evals-ci", "smoke: the runner's signature does not verify (no runner key is trusted)"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("lacks %q:\n%s", want, b.String())
		}
	}
}

// A candidate list that may be incomplete says why, and an unread version
// shows as unknown.
func TestPrintCandidatesNote(t *testing.T) {
	out := &strings.Builder{}
	printCandidates(out, &delivery.CandidateVersions{Namespace: "prod", Stage: "s", Service: "payments", Source: "candidate OCIRepository c",
		Versions: []delivery.CandidateVersion{{Digest: cliB, Unreadable: "manifest unknown"}}, Note: "some candidates could not be read"})
	if !strings.Contains(out.String(), "runs none,") || !strings.Contains(out.String(), "?        "+cliB+"  manifest unknown") ||
		!strings.Contains(out.String(), "note: some candidates could not be read") {
		t.Fatal(out.String())
	}
}

func TestPrintPlanLabelsEvidenceGates(t *testing.T) {
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Verdicts: []delivery.Verdict{
		{Gate: delivery.GateImpact, Result: delivery.Pass, Message: "breaks ledger"},
		{Gate: delivery.GateContract, Result: delivery.Pass, Message: "readable"},
	}}})
	for _, want := range []string{"  pacto.impact      Checked  breaks ledger\n", "  pacto.contract    Pass     readable\n"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("want %q in\n%s", want, b.String())
		}
	}
}

// TestPlanPrintsVerdictCode: a verdict that cites a stable code prints it
// before its message, so a reader sees why without the citation.
func TestPlanPrintsVerdictCode(t *testing.T) {
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Verdicts: []delivery.Verdict{
		{Gate: delivery.GateReadiness, Result: delivery.Fail, Message: "readiness 70 is below minScore 90 (missing: load-test)",
			Citation: map[string]string{"code": delivery.CodeReadinessBelowMinimum, "provenance": "declared"}},
		{Gate: delivery.GateContract, Result: delivery.Pass, Message: "readable", Citation: map[string]string{"provenance": "declared"}},
	}}})
	for _, want := range []string{"  pacto.readiness   Fail     READINESS_BELOW_MINIMUM: readiness 70 is below minScore 90 (missing: load-test)\n",
		"  pacto.contract    Pass     readable\n"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("want %q in\n%s", want, b.String())
		}
	}
}

func TestRequestFromCorrelationID(t *testing.T) {
	cmd := &cobra.Command{}
	addRequestFlags(cmd)
	_ = cmd.Flags().Set("correlation-id", "CHG-2041")
	_ = cmd.Flags().Set("stage", "payments-prod")
	req, err := requestFrom(cmd, "prod")
	if err != nil || req.CorrelationID != "CHG-2041" {
		t.Fatalf("request %+v, err %v", req, err)
	}
}

// requestCmd is a command with the request flags, set to flags.
func requestCmd(flags map[string]string) *cobra.Command {
	cmd := &cobra.Command{}
	addRequestFlags(cmd)
	for k, v := range flags {
		_ = cmd.Flags().Set(k, v)
	}
	return cmd
}

// TestRequestFromRestore: a restore carries the backup it names.
func TestRequestFromRestore(t *testing.T) {
	req, err := requestFrom(requestCmd(map[string]string{"type": "restore", "stage": "orders-prod", "configuration": "backup", "snapshot": "snap-1",
		"point-in-time": "2026-11-30T10:00:00Z", "target-namespace": "orders-restore"}), "prod")
	want := delivery.RestoreParams{Configuration: "backup", Snapshot: "snap-1", PointInTime: "2026-11-30T10:00:00Z", TargetNamespace: "orders-restore"}
	if err != nil || req.Type != delivery.TypeRestore || req.Restore == nil || *req.Restore != want {
		t.Fatalf("request %+v, err %v", req, err)
	}
	// a backup carries the configuration it backs up
	req, err = requestFrom(requestCmd(map[string]string{"type": "backup", "stage": "orders-prod", "configuration": "backup"}), "prod")
	if err != nil || req.Type != delivery.TypeBackup || req.Restore == nil || *req.Restore != (delivery.RestoreParams{Configuration: "backup"}) {
		t.Fatalf("backup: request %+v, err %v", req, err)
	}
	// R8-33 (RC19): the flags carry the MCP argument names, and win over the short aliases
	cmd := requestCmd(map[string]string{"type": "restore", "stage": "orders-prod", "restore-configuration": "backup", "configuration": "old", "restore-snapshot": "snap-1",
		"restore-point-in-time": "2026-11-30T10:00:00Z", "restore-target-namespace": "orders-restore"})
	if req, err = requestFrom(cmd, "prod"); err != nil || req.Restore == nil || *req.Restore != want {
		t.Fatalf("MCP names: request %+v, err %v", req, err)
	}
	if f := cmd.Flags().Lookup("configuration"); f == nil || !f.Hidden {
		t.Fatal("the short alias is hidden from help")
	}
}

// TestRequestFromDeleteData: a delete-data names the retired configuration
// whose kept data it deletes with --configuration.
func TestRequestFromDeleteData(t *testing.T) {
	cmd := &cobra.Command{}
	addRequestFlags(cmd)
	for k, v := range map[string]string{"type": "delete-data", "stage": "orders-prod", "delete-data-configuration": "database"} {
		_ = cmd.Flags().Set(k, v)
	}
	req, err := requestFrom(cmd, "prod")
	if err != nil || req.Type != delivery.TypeDeleteData || req.DeleteData == nil || req.DeleteData.Configuration != "database" || req.Restore != nil {
		t.Fatalf("request %+v, err %v", req, err)
	}
}

// mayUpdateWorkloads allows every SelfSubjectAccessReview that asks to
// update a workload and leaves the rest to the next reactor.
func mayUpdateWorkloads(a k8stesting.Action) (bool, runtime.Object, error) {
	attrs, _, _ := unstructured.NestedMap(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "resourceAttributes")
	if attrs["verb"] != "update" {
		return false, nil, nil
	}
	return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": true}}}, nil
}

// TestActorCellShowsSource: a history actor says how it was classified.
func TestActorCellShowsSource(t *testing.T) {
	for _, c := range []struct {
		e    delivery.HistoryEntry
		want string
	}{
		{delivery.HistoryEntry{Actor: "ci-bot", ActorClass: delivery.ClassAgent, ActorClassifiedBy: delivery.ClassByServiceAccount}, "ci-bot (agent, service account)"},
		{delivery.HistoryEntry{Actor: "dana", ActorClass: delivery.ClassHuman, ActorClassifiedBy: delivery.ClassByUser}, "dana (human, signed-in user)"},
		{delivery.HistoryEntry{Actor: "dana", ActorClass: delivery.ClassHuman}, "dana (human)"},
	} {
		if got := actorCell(c.e); got != c.want {
			t.Fatalf("actorCell(%+v) = %q, want %q", c.e, got, c.want)
		}
	}
}

// TestBlameShowsAccess: who asked says how they were classified, and each
// decision says what let the person decide, who checked it and when.
func TestBlameShowsAccess(t *testing.T) {
	e := delivery.HistoryEntry{Actor: "ci-bot", ActorClass: delivery.ClassAgent, ActorClassifiedBy: delivery.ClassByServiceAccount}
	a := delivery.RecordApproval{By: "dana", Decision: delivery.Approve, Note: "fine", ClassifiedBy: delivery.ClassByUser,
		Access: "update deployments/checkout in payments", AccessSource: "subject-access-review", AccessAt: "2026-11-15T10:00:00Z"}
	if got := classCell(e.ActorClass, e.ActorClassifiedBy); got != "agent, service account" {
		t.Fatalf("classCell = %q", got)
	}
	want := "dana approve (signed-in user; may update deployments/checkout in payments, checked by the promoter at 2026-11-15T10:00:00Z) fine"
	if got := approvalCell(a); got != want {
		t.Fatalf("approvalCell = %q\nwant %q", got, want)
	}
	a.AccessSource = "self-subject-access-review"
	if got := approvalCell(a); !strings.Contains(got, "checked with the caller's own credentials at") {
		t.Fatalf("self review: %q", got)
	}
	a.Access = ""
	if got := approvalCell(a); got != "dana approve (signed-in user; access not recorded) fine" {
		t.Fatalf("no access: %q", got)
	}
}

// TestBlameOldRecordNotRecorded: a record from an earlier promoter guesses
// nothing.
func TestBlameOldRecordNotRecorded(t *testing.T) {
	if got := classCell(delivery.ClassAgent, ""); got != "agent, classification not recorded" {
		t.Fatalf("classCell = %q", got)
	}
	a := delivery.RecordApproval{By: "alice", Decision: delivery.Approve, Note: "fine"}
	if got := approvalCell(a); got != "alice approve (classification not recorded) fine" {
		t.Fatalf("approvalCell = %q", got)
	}
}

// TestPrintPlanApplierLine: a promote plan names its applier from the
// pacto.applier citation, observed and declared kept apart, or says
// the promoter did not report one.
func TestPrintPlanApplierLine(t *testing.T) {
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: []delivery.Verdict{{Gate: delivery.GateApplier,
		Result: delivery.Pass, Citation: map[string]string{"observed": "Argo CD (Application payments, tracking annotation)",
			"declared": "Application payments", "state": "Adopted"}}}}})
	if want := "applier:   Argo CD (Application payments, tracking annotation), Adopted; declared Application payments\n"; !strings.Contains(b.String(), want) {
		t.Fatalf("want %q in\n%s", want, b.String())
	}
	b.Reset()
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: []delivery.Verdict{{Gate: delivery.GatePublished, Result: delivery.Pass}}}})
	if want := "applier:   not reported by the Stage status\n"; !strings.Contains(b.String(), want) {
		t.Fatalf("want %q in\n%s", want, b.String())
	}
	// A plan that stopped at pacto.published, or was refused, never judged
	// the applier: it names no cause it cannot know.
	for _, vs := range [][]delivery.Verdict{{{Gate: delivery.GatePublished, Result: delivery.Fail}}, nil} {
		b.Reset()
		printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: vs}})
		if want := "applier:   not judged: an earlier check stopped the plan\n"; !strings.Contains(b.String(), want) || strings.Contains(b.String(), "predates") {
			t.Fatalf("want %q in\n%s", want, b.String())
		}
	}
	b.Reset()
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypeRollback}})
	if strings.Contains(b.String(), "applier") {
		t.Fatalf("a rollback has no applier gate:\n%s", b.String())
	}
}

// TestPrintPlanListsManifests: a promote the inspector judged lists the
// objects it will apply, then each refused and unread item on its own line.
func TestPrintPlanListsManifests(t *testing.T) {
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: []delivery.Verdict{{Gate: delivery.GateManifests,
		Result: delivery.Fail, Citation: map[string]string{"artifact": "manifests", "objects": "Deployment orders, ClusterRoleBinding orders-admin",
			"refused": "ClusterRoleBinding orders-admin is cluster-scoped; Namespace x is cluster-scoped", "unread": "Widget w is an unknown kind",
			"code": string(refusal.RawInfraInArtifact)}}}}})
	for _, want := range []string{
		"objects:   manifests: Deployment orders, ClusterRoleBinding orders-admin\n",
		"code:      RawInfraInArtifact\n",
		"refused:   ClusterRoleBinding orders-admin is cluster-scoped\n",
		"refused:   Namespace x is cluster-scoped\n",
		"unread:    Widget w is an unknown kind\n",
	} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("want %q in\n%s", want, b.String())
		}
	}
	// An artifact Pacto could not read lists no objects, only why.
	b.Reset()
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: []delivery.Verdict{{Gate: delivery.GateManifests,
		Result: delivery.Unknown, Citation: map[string]string{"artifact": "manifests", "unread": "the registry did not answer"}}}}})
	if strings.Contains(b.String(), "objects:") || !strings.Contains(b.String(), "unread:    the registry did not answer\n") {
		t.Fatalf("unexpected:\n%s", b.String())
	}
}

// TestPrintPlanManifestsAbsentWithoutGate: a plan the inspector never ran
// on prints no objects, refused or unread line.
func TestPrintPlanManifestsAbsentWithoutGate(t *testing.T) {
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: []delivery.Verdict{{Gate: delivery.GatePublished, Result: delivery.Pass}}}})
	for _, no := range []string{"objects:", "refused:", "unread:"} {
		if strings.Contains(b.String(), no) {
			t.Fatalf("no %q expected in\n%s", no, b.String())
		}
	}
}

// valuesPlanAnswer is a promote plan whose pacto.published, pacto.manifests and
// pacto.environment verdicts carry the given citations.
func valuesPlanAnswer(published delivery.Result, upstream string, manifests, environment map[string]string) delivery.PlanAnswer {
	pub := map[string]string{}
	if upstream != "" {
		pub["upstream"] = upstream
	}
	return delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, To: "sha256:ab12...", Verdicts: []delivery.Verdict{
		{Gate: delivery.GatePublished, Result: published, Citation: pub},
		{Gate: delivery.GateApplier, Result: delivery.Pass, Citation: map[string]string{"observed": "Argo CD Application payments", "declared": "Application payments"}},
		{Gate: delivery.GateManifests, Result: delivery.Pass, Citation: manifests},
		{Gate: delivery.GateEnvironment, Result: delivery.Pass, Citation: environment,
			Message: "the values of environment production satisfy the configuration schemas"},
	}}}
}

// TestPrintPlanValues: the plan names the values file the applier applies,
// read from the digest it ships, the upstream Stage that verified that
// digest and whether Pacto checks the same values.
func TestPrintPlanValues(t *testing.T) {
	chart := map[string]string{"valuesFile": "values-production.yaml", "valuesDigest": "sha256:5e0c..."}
	same := map[string]string{"checkedValues": "environments[1].file"}
	for _, tc := range []struct {
		name string
		p    delivery.PlanAnswer
		want string
	}{
		{"upstream pass, same values (the Goal's UX block)", valuesPlanAnswer(delivery.Pass, "test/payments", chart, same),
			"applier:   Argo CD Application payments; declared Application payments\n" +
				"values:    values-production.yaml sha256:5e0c... in sha256:ab12... (the digest test/payments verified); Pacto checks the same values as environments[1].file\n"},
		{"artifact-fed Stage", valuesPlanAnswer(delivery.Pass, "", chart, same),
			"values:    values-production.yaml sha256:5e0c... in sha256:ab12...; Pacto checks the same values as environments[1].file\n"},
		{"upstream fail", valuesPlanAnswer(delivery.Fail, "test/payments", chart, same),
			"values:    values-production.yaml sha256:5e0c... in sha256:ab12...; Pacto checks the same values as environments[1].file\n"},
		{"different values", valuesPlanAnswer(delivery.Pass, "test/payments", chart, map[string]string{}),
			"values:    values-production.yaml sha256:5e0c... in sha256:ab12... (the digest test/payments verified)\n"},
		{"overlay", valuesPlanAnswer(delivery.Pass, "", map[string]string{"valuesFile": "overlays/production"}, map[string]string{}),
			"values:    overlays/production in sha256:ab12...\n"},
	} {
		var b strings.Builder
		printPlan(&b, tc.p)
		if !strings.Contains(b.String(), tc.want) {
			t.Fatalf("%s: want %q in\n%s", tc.name, tc.want, b.String())
		}
	}
	// The environment verdict of the Goal reads Checked: a Pass on an
	// evidence gate only says the gate ran (delivery.VerdictLabel).
	var b strings.Builder
	printPlan(&b, valuesPlanAnswer(delivery.Pass, "test/payments", chart, same))
	if want := "  pacto.environment Checked  the values of environment production satisfy the configuration schemas\n"; !strings.Contains(b.String(), want) {
		t.Fatalf("want %q in\n%s", want, b.String())
	}
}

// TestNoValuesLineWithoutInspection: the plan prints a values line only for
// a values file the inspector read.
func TestNoValuesLineWithoutInspection(t *testing.T) {
	for _, p := range []delivery.PlanAnswer{
		valuesPlanAnswer(delivery.Pass, "test/payments", map[string]string{"objects": "Deployment payments"}, map[string]string{}),
		{Plan: delivery.Plan{Type: delivery.TypePromote, Verdicts: []delivery.Verdict{{Gate: delivery.GatePublished, Result: delivery.Pass}}}},
	} {
		var b strings.Builder
		printPlan(&b, p)
		if strings.Contains(b.String(), "values:") {
			t.Fatalf("no values line expected in\n%s", b.String())
		}
	}
}

// TestPrintPlanProvisionNamesAdapterKindWhenEmpty: a provision line names the
// kind the adapter reported, or says the adapter sets it, and flags stateful
// and destructive changes; unknowns follow.
func TestPrintPlanProvisionNamesAdapterKindWhenEmpty(t *testing.T) {
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Provision: &delivery.ProvisionPlan{
		Changes: []delivery.ProvisionChange{
			{Action: "delete", Kind: "PostgreSQLInstance", Namespace: "team-billing", Name: "invoices-database-staging", Offering: "postgresql",
				OfferingDigest: "sha256:4b2a00000000000000000000000000000000000000000000000000000000ffff", Class: "small", Stateful: true, Destructive: true, DeletionPolicy: "Orphan", Kept: []string{"Secret/a", "PersistentVolumeClaim/b"}},
			{Action: "delete-data", Namespace: "team-billing", Name: "invoices-db-staging", Offering: "postgresql", DeletionPolicy: "Delete", Kept: []string{"Secret/c"}},
			{Action: "update", Namespace: "team-billing", Name: "invoices-cache-staging", Offering: "redis", Fields: []string{"memoryMi"}, DeletionPolicy: "Delete"},
		},
		Unknown: []string{"ProvisionTooLarge: 22 changes"},
	}}})
	for _, want := range []string{
		"provision: delete  PostgreSQLInstance  team-billing/invoices-database-staging  offering postgresql@sha256:4b2a00000000…  class small  stateful (deletionPolicy Orphan)  destructive  keeps Secret/a, PersistentVolumeClaim/b\n",
		"provision: delete-data  kind set by the provider's adapter  team-billing/invoices-db-staging  offering postgresql  deletes Secret/c\n",
		"provision: update  kind set by the provider's adapter  team-billing/invoices-cache-staging  offering redis  fields memoryMi\n",
		"provision: unknown: ProvisionTooLarge: 22 changes\n",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in:\n%s", want, b.String())
		}
	}
}

// TestSnippetOutsidePlatform: the plan prints what the workload adds to
// read the connection a resource it creates gives (the Secret its offering's
// outputs declare, key by key, each in the variable its configuration
// prefixes), and nothing for one whose offering declares none or another
// action.
func TestSnippetOutsidePlatform(t *testing.T) {
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Provision: &delivery.ProvisionPlan{Changes: []delivery.ProvisionChange{
		{Action: "create", Namespace: "team-billing", Name: "invoices-database-staging", Offering: "postgresql",
			Connection: &delivery.Connection{Secret: "invoices-database-staging-app", Keys: []delivery.ConnectionKey{
				{Name: "uri", Key: "uri", Env: "DATABASE_URI"}, {Name: "password", Key: "password", Env: "DATABASE_PASSWORD"}}}},
		{Action: "create", Namespace: "team-billing", Name: "invoices-auth-staging", Offering: "oidc-auth",
			Connection: &delivery.Connection{Secret: "a", Keys: []delivery.ConnectionKey{{Name: "secret", Key: "client-secret", Env: "AUTH_SECRET"}}}},
		{Action: "create", Namespace: "team-billing", Name: "invoices-route-staging", Offering: "http-route"},
		{Action: "update", Namespace: "team-billing", Name: "invoices-cache-staging", Offering: "redis", Connection: &delivery.Connection{Secret: "c"}},
	}}}})
	out := b.String()
	if !strings.Contains(out, "provision: wire: env: [{name: DATABASE_URI, valueFrom: {secretKeyRef: {name: invoices-database-staging-app, key: uri}}}, "+
		"{name: DATABASE_PASSWORD, valueFrom: {secretKeyRef: {name: invoices-database-staging-app, key: password}}}] on the workload's container in team-billing") ||
		!strings.Contains(out, "provision: wire: env: [{name: AUTH_SECRET, valueFrom: {secretKeyRef: {name: a, key: client-secret}}}] on the workload's container") ||
		strings.Count(out, "provision: wire:") != 2 {
		t.Fatalf("got:\n%s", out)
	}
}

// TestPrintPlanObjectsDiff: a plan prints its objects diff in one line, then
// at most five changed objects with their paths, the rest counted, and what
// Pacto did not compare.
func TestPrintPlanObjectsDiff(t *testing.T) {
	d := &delivery.ObjectsDiff{AddedCount: 1, ChangedCount: 7, UnknownCount: 1, Completeness: "partial", Unknown: []string{"ConfigMap prod/x: its content is not readable on both sides"}}
	for i := range 6 {
		d.Changed = append(d.Changed, delivery.ObjectChange{Object: delivery.ObjectRef{Kind: "Deployment", Namespace: "prod", Name: fmt.Sprint("d", i)}, Paths: []string{"spec.replicas", "spec.paused"}})
	}
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Type: delivery.TypePromote, Objects: d}})
	for _, want := range []string{"diff:      1 added, 0 removed, 7 changed, 1 unknown (partial)\n", "  changed  Deployment prod/d0: spec.replicas, spec.paused\n",
		"  changed  and 2 more\n", "  unknown  ConfigMap prod/x: its content is not readable on both sides\n"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("want %q in\n%s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "prod/d5") {
		t.Fatalf("more than five changed objects printed:\n%s", b.String())
	}
	b.Reset()
	printObjectsDiff(&b, nil)
	printObjectsDiff(&b, &delivery.ObjectsDiff{Unchanged: 2, Completeness: "complete"})
	if b.String() != "diff:      0 added, 0 removed, 0 changed, 0 unknown (complete)\n" {
		t.Fatal(b.String())
	}
}

// A Stage's change without a plan is printed with the operation that
// recorded it.
func TestPrintStageNowChangeWithoutPlan(t *testing.T) {
	var b strings.Builder
	printStageNow(&b, delivery.StageNow{Name: "payments-prod", UnplannedChange: &delivery.UnplannedChange{
		Manager: "kubectl-edit", Workload: "Deployment payments", At: "2026-10-20T09:30:00Z", Operation: "payments-prod-unplanned-1"}})
	if !strings.Contains(b.String(), "change without a plan: kubectl-edit edited Deployment payments at 2026-10-20T09:30:00Z (recorded by payments-prod-unplanned-1)") {
		t.Fatal(b.String())
	}
}

// A change without a plan Pacto cannot order against the Stage's creation is
// printed as possible, with why it is unknown.
func TestPrintStageNowPossibleChangeWithoutPlan(t *testing.T) {
	var b strings.Builder
	printStageNow(&b, delivery.StageNow{Name: "orders", UnplannedChange: &delivery.UnplannedChange{
		Manager: "kubectl-edit", Workload: "Deployment orders", At: "2026-10-20T09:30:00Z", Operation: "orders-unplanned-1", Unknown: delivery.SameSecondUnknown}})
	if !strings.Contains(b.String(), "possible change without a plan: kubectl-edit edited Deployment orders at 2026-10-20T09:30:00Z (recorded by orders-unplanned-1); unknown: written in the second the Stage was created; whether it came before or after cannot be told") {
		t.Fatal(b.String())
	}
}

// TestPrintVerdictShowsTheCause: the person running the CLI reads a gate
// verdict's cause, the failed call the promoter kept apart from the
// message (sec-c p12 fixI).
func TestPrintVerdictShowsTheCause(t *testing.T) {
	var b strings.Builder
	printVerdict(&b, "  ", delivery.Verdict{Gate: "health", Phase: "verify", Result: delivery.Unknown,
		Message: refusal.CauseInVerdict, Cause: "dial tcp 10.0.0.1:5000: connect: connection refused"})
	if want := "  health            Unknown  " + refusal.CauseInVerdict + "\n      cause: dial tcp 10.0.0.1:5000: connect: connection refused\n"; b.String() != want {
		t.Fatalf("got %q, want %q", b.String(), want)
	}
}
