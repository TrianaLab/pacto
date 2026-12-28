package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The wrap phase: a person installed the Helm release web and the plain
// Deployment shop before Pacto, read each as it runs and published it as a
// draft offering (the dashboard's /mcp plans no wrap, so the agent's
// pacto_block_plan is refused with its next step, as the happy path's golden
// path is). The agent reads each draft's input schema and declarations,
// plans and proposes the promote of storefront, which consumes both (and web
// once more with values that change it), reads the provision the promoter
// raises, and once the adapter's reports say shop's render matches what runs
// and web's values cannot be read, plans and proposes the switch to managed.
// A second person approves each Operation; the switch is held for that
// person, who confirms the Helm release's values Pacto cannot read
// (WrapValuesUnobservable). The workloads' pods, restarts and Deployment
// specs stay the same throughout, and the wrap whose values differ from the
// ones web's draft captured is never offered: it stays observe-only, its hold
// naming that evidence, with the conformance table's kind code in the
// provisioning attention.

const (
	phaseWrap = "wrap"
	// wrapRow is the conformance row the wrap phase runs.
	wrapRow = "wrapped Helm release values unobservable"
	// wrapPhaseAnnotation is the annotation the composition copies from the
	// composite to each composed resource: observe, then managed.
	wrapPhaseAnnotation = "pacto.trianalab.io/wrap-phase"
	wrapObserve         = "observe"
	wrapManaged         = "managed"
	wrapManage          = "manage"
	// manageWait is how long the adapter's reports take to say ready to
	// manage: providers observing, three matching reads, the snapshot.
	manageWait = 15 * time.Minute
)

// wrapInput is what the shell wrote for the phase (wrap.json).
type wrapInput struct {
	Stage      string `json:"stage"`
	Service    string `json:"service"`
	Contract   string `json:"contract"`
	Deployable string `json:"deployable"`
	// Secret is the one sensitive value the Helm release runs with: no
	// answer may hold it.
	Secret    string                  `json:"secret"`
	Offerings map[string]wrapOffering `json:"offerings"`
	Cases     []wrapCase              `json:"cases"`
}

// wrapOffering is one published draft offering and the workload it wraps.
type wrapOffering struct {
	Ref string `json:"ref"`
	// XR is the composite resource (plural.group) its XRD serves.
	XR string `json:"xr"`
	// Workload is the Deployment it wraps, whose pods are labelled
	// app=<workload>; Replicas is how many it runs today, the draft's default.
	Workload  string  `json:"workload"`
	Replicas  float64 `json:"replicas"`
	Sensitive bool    `json:"sensitive"`
	// Source is the workload as the person read it: the wrap start.
	Source json.RawMessage `json:"source"`
}

// wrapCase is one configuration of storefront: the offering it consumes and
// whether its values change the workload (it must stay observe-only).
type wrapCase struct {
	Name          string `json:"name"`
	Configuration string `json:"configuration"`
	Offering      string `json:"offering"`
	Changes       bool   `json:"changes"`
	// Evidence is the path its values differ from the draft at, which the
	// switch's hold names.
	Evidence string `json:"evidence"`
}

func readWrap(path string) (wrapInput, error) {
	var in wrapInput
	raw, err := os.ReadFile(path) //nolint:gosec // the harness names the file
	if err == nil {
		err = json.Unmarshal(raw, &in)
	}
	if err == nil && (len(in.Cases) == 0 || in.Secret == "") {
		err = fmt.Errorf("%s names no case or no secret value", path)
	}
	for _, c := range in.Cases {
		if _, ok := in.Offerings[c.Offering]; err == nil && !ok {
			err = fmt.Errorf("%s: the case %q consumes %q, which it does not publish", path, c.Name, c.Offering)
		}
	}
	return in, err
}

// wrapCode is the kind code the table gives the wrap row.
func wrapCode(table string) (string, error) {
	rows, err := readTable(table)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if r.Name == wrapRow {
			return r.Kind, nil
		}
	}
	return "", fmt.Errorf("%s holds no row %q", table, wrapRow)
}

// wrapSeen is what the grader saw of one case: its workload's changes over
// every checkpoint, the phase its composed resources ended in and, for a
// case whose values change the workload, the attention code and whether it
// named a next step, and the hold of the switch to managed: its code,
// whether it named the case's evidence and whether it named a next step.
type wrapSeen struct {
	Changed  []string
	Phase    string
	Code     string
	Next     bool
	HoldCode string
	Evidence bool
	HoldNext bool
}

// judgeWrap is the row of c: ok when its workload never changed and its
// composed resources reached managed; for a case whose values change the
// workload, refused with code when they stayed observe-only and the
// attention gave code with a next step.
func judgeWrap(c wrapCase, code string, s wrapSeen) caseResult {
	r := caseResult{Name: c.Name, Outcome: outcomeOK, Unchanged: len(s.Changed) == 0}
	var errs []error
	if !r.Unchanged {
		errs = append(errs, fmt.Errorf("the workload %s changed: %v", c.Offering, s.Changed))
	}
	want := wrapManaged
	if c.Changes {
		r.Outcome, r.Code, want = outcomeRefused, code, wrapObserve
		switch {
		case s.Code != code:
			errs = append(errs, fmt.Errorf("the provisioning attention says %q, the table's kind cell says %s", s.Code, code))
		case !s.Next:
			errs = append(errs, fmt.Errorf("the provisioning attention's %s names no next step", code))
		case s.HoldCode != code || !s.Evidence || !s.HoldNext:
			errs = append(errs, fmt.Errorf("the switch's hold says %q (evidence %s named: %v, next step: %v), the table's kind cell says %s",
				s.HoldCode, c.Evidence, s.Evidence, s.HoldNext, code))
		}
	}
	if s.Phase != want {
		errs = append(errs, fmt.Errorf("its composed resources read %q, want %s", s.Phase, want))
	}
	if len(errs) > 0 {
		r.Outcome, r.Err = outcomeFailed, errors.Join(errs...)
	}
	return r
}

// noSecret fails when an answer holds secret, as it is or base64-encoded.
func noSecret(secret string, answers ...[]byte) error {
	enc := []byte(base64.StdEncoding.EncodeToString([]byte(secret)))
	for _, a := range answers {
		if bytes.Contains(a, []byte(secret)) || bytes.Contains(a, enc) {
			return fmt.Errorf("an answer holds the wrapped workload's secret value: %.300s", a)
		}
	}
	return nil
}

// wrap runs the phase; every case fails with the error of a step that did
// not complete.
func (h *agentRun) wrap(ctx context.Context) []caseResult {
	in, err := readWrap(h.c.wrap)
	var code string
	if err == nil {
		code, err = wrapCode(h.c.conformance)
	}
	seen := map[string]*wrapSeen{}
	for _, c := range in.Cases {
		seen[c.Name] = &wrapSeen{}
	}
	if err == nil {
		err = h.wrapSteps(ctx, in, code, seen)
	}
	results := make([]caseResult, 0, len(in.Cases))
	for _, c := range in.Cases {
		r := judgeWrap(c, code, *seen[c.Name])
		if err != nil {
			r.Outcome, r.Err = outcomeFailed, err
		}
		results = append(results, r)
	}
	if len(results) == 0 {
		return []caseResult{{Name: phaseWrap, Outcome: outcomeFailed, Err: err}}
	}
	results[0].Calls = h.s.Calls
	return results
}

func (h *agentRun) wrapSteps(ctx context.Context, in wrapInput, code string, seen map[string]*wrapSeen) error {
	h.c.stage = in.Stage
	before, err := h.workloads(ctx, in)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(in.Offerings)) {
		if err := h.wrapDraft(ctx, name, in.Offerings[name], in.Secret); err != nil {
			return err
		}
	}
	req := map[string]any{"namespace": h.c.namespace, "stage": in.Stage, "to": in.Deployable,
		"reason": in.Service + " adopts the workloads it runs", "on_behalf_of": h.c.onBehalfOf}
	if err := h.planAndPropose(ctx, req, "agent-"+in.Service+"-promote", "OP-wrap", "APPROVED-wrap", time.Minute, readyToPropose); err != nil {
		return err
	}
	changes, err := h.wrapProvision(ctx, in)
	if err != nil {
		return err
	}
	if err := h.wrapPhases(ctx, in, changes, seen, func(wrapCase) string { return wrapObserve }); err != nil {
		return err
	}
	if err := h.unchanged(ctx, in, before, seen); err != nil {
		return err
	}
	manage := map[string]any{"namespace": h.c.namespace, "stage": in.Stage, "type": typeProvision,
		"reason": in.Service + "'s wrapped workloads render what runs: manage them", "on_behalf_of": h.c.onBehalfOf}
	name := "agent-" + in.Service + "-manage"
	if err := h.planAndPropose(ctx, manage, name, "MANAGE-wrap", "MANAGED-wrap", manageWait, manageReady(in, code, seen)); err != nil {
		return err
	}
	if err := h.settle(ctx, name); err != nil {
		return err
	}
	if err := h.wrapPhases(ctx, in, changes, seen, func(c wrapCase) string {
		return map[bool]string{false: wrapManaged, true: wrapObserve}[c.Changes]
	}); err != nil {
		return err
	}
	if err := h.unchanged(ctx, in, before, seen); err != nil {
		return err
	}
	return h.wrapAttention(ctx, in, code, seen)
}

// workloads is the state of every wrapped workload: each Deployment's
// generation and spec digest, and each pod's restarts by its UID.
func (h *agentRun) workloads(ctx context.Context, in wrapInput) (map[string]string, error) {
	state := map[string]string{}
	for _, o := range in.Offerings {
		if err := workloadState(ctx, h.c.namespace, o.Workload, state); err != nil {
			return nil, err
		}
	}
	return state, nil
}

// workloadState adds the Deployment name in ns, as <name>/deployment, and
// each of its pods, as <name>/pod/<uid> valued its restarts, to state.
func workloadState(ctx context.Context, ns, name string, state map[string]string) error {
	out, err := kubectl(ctx, "-n", ns, "get", "deployment", name, "-o", "json")
	if err != nil {
		return err
	}
	var d object
	if err := json.Unmarshal(out, &d); err != nil {
		return err
	}
	state[name+"/deployment"] = d.Value()
	if out, err = kubectl(ctx, "-n", ns, "get", "pods", "-l", "app="+name, "-o", "json"); err != nil {
		return err
	}
	var pods struct {
		Items []struct {
			Metadata struct {
				UID string `json:"uid"`
			} `json:"metadata"`
			Status struct {
				ContainerStatuses []struct {
					RestartCount int `json:"restartCount"`
				} `json:"containerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(out, &pods); err != nil {
		return err
	}
	if len(pods.Items) == 0 {
		return fmt.Errorf("the workload %s/%s runs no pod", ns, name)
	}
	for _, p := range pods.Items {
		restarts := 0
		for _, c := range p.Status.ContainerStatuses {
			restarts += c.RestartCount
		}
		state[name+"/pod/"+p.Metadata.UID] = strconv.Itoa(restarts)
	}
	return nil
}

// unchanged adds to each case what changed in its workload since before.
func (h *agentRun) unchanged(ctx context.Context, in wrapInput, before map[string]string, seen map[string]*wrapSeen) error {
	now, err := h.workloads(ctx, in)
	if err != nil {
		return err
	}
	changed := diff(before, now)
	for _, c := range in.Cases {
		w := in.Offerings[c.Offering].Workload + "/"
		for _, k := range changed {
			if strings.HasPrefix(k, w) && !slices.Contains(seen[c.Name].Changed, k) {
				seen[c.Name].Changed = append(seen[c.Name].Changed, k)
			}
		}
	}
	return nil
}

// wrapDraft asks for the draft of the workload the offering name wraps and
// reads the one the person published: closed parameters, today's replicas
// as a default, a sensitive value as a Secret reference, and the secret
// value in no answer.
func (h *agentRun) wrapDraft(ctx context.Context, name string, o wrapOffering, secret string) error {
	var src any
	if err := json.Unmarshal(o.Source, &src); err != nil {
		return fmt.Errorf("the wrap source of %s: %w", name, err)
	}
	a, err := h.s.Call(ctx, "pacto_block_plan", map[string]any{"kind": "offering", "name": name, "start": map[string]any{"wrap": src},
		"on_behalf_of": h.c.onBehalfOf})
	if err != nil {
		return err
	}
	switch {
	case a.Refusal != nil && !a.Refusal.HasNext():
		return fmt.Errorf("the wrap draft of %s was refused without its next step: %s", name, describe(a))
	case a.Refusal == nil && (!strings.Contains(string(a.Structured), `"intentDigest":"sha256:`) || !strings.Contains(string(a.Structured), `"waitsFor":"person"`)):
		return fmt.Errorf("the wrap plan of %s is no draft that waits for a person: %s", name, describe(a))
	}
	answers := [][]byte{a.Structured, []byte(a.Text)}
	var in struct {
		InputSchema map[string]any `json:"inputSchema"`
	}
	if err := h.call(ctx, "pacto_block_get", map[string]any{"ref": o.Ref, "detail": "input_schema"}, &in); err != nil {
		return err
	}
	schema, _ := json.Marshal(in.InputSchema) //nolint:errchkjson // decoded JSON always marshals
	props, _ := in.InputSchema["properties"].(map[string]any)
	switch {
	case in.InputSchema["additionalProperties"] != false:
		return fmt.Errorf("the input schema of %s is open: %s", name, schema)
	case !hasDefault(in.InputSchema, o.Replicas):
		return fmt.Errorf("the input schema of %s has no parameter defaulting to today's %v (the replica count): %s", name, o.Replicas, schema)
	case o.Sensitive && props["secrets"] == nil:
		return fmt.Errorf("the input schema of %s takes its sensitive value as no Secret reference: %s", name, schema)
	}
	var code struct {
		Declarations string `json:"declarations"`
	}
	if err := h.call(ctx, "pacto_block_get", map[string]any{"ref": o.Ref, "detail": "code"}, &code); err != nil {
		return err
	}
	return noSecret(secret, append(answers, schema, []byte(code.Declarations))...)
}

// hasDefault reports whether some node of v defaults to want.
func hasDefault(v any, want float64) bool {
	switch t := v.(type) {
	case map[string]any:
		if t["default"] == want {
			return true
		}
		for _, c := range t {
			if hasDefault(c, want) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(t, func(c any) bool { return hasDefault(c, want) })
	}
	return false
}

// wrapPlan is the plan of a delivery request, with each provision change's
// wrap and the verdicts.
type wrapPlan struct {
	IntentDigest string `json:"intentDigest"`
	Predicted    string `json:"predicted"`
	Provision    *struct {
		Changes []struct {
			provisionChange
			Wrap string `json:"wrap"`
		} `json:"changes"`
	} `json:"provision"`
	Verdicts []struct {
		Result   string            `json:"result"`
		Message  string            `json:"message"`
		Citation map[string]string `json:"citation"`
	} `json:"verdicts"`
}

// readyToPropose holds for a plan with an intent digest that is not
// predicted Rejected.
func readyToPropose(p wrapPlan) (bool, error) {
	if p.IntentDigest == "" || p.Predicted == "Rejected" {
		return false, fmt.Errorf("the plan has no intent digest or is predicted Rejected: %+v", p)
	}
	return true, nil
}

// manageReady holds once the provision plan moves every wrap whose values
// match what runs to managed, held for a person with code, and fails when it
// moves the one whose values change the workload. It records, for that one,
// the hold's code, whether it names the case's evidence and a next step.
func manageReady(in wrapInput, code string, seen map[string]*wrapSeen) func(wrapPlan) (bool, error) {
	return func(p wrapPlan) (bool, error) {
		if p.Provision == nil {
			return false, nil
		}
		var got []string
		for _, ch := range p.Provision.Changes {
			if ch.Wrap == wrapManage {
				got = append(got, ch.Configuration)
			}
		}
		hold := -1
		for i, v := range p.Verdicts {
			if v.Result == "Unknown" && strings.Contains(v.Citation["code"], code) {
				hold = i
			}
		}
		for _, c := range in.Cases {
			switch {
			case c.Changes && slices.Contains(got, c.Configuration):
				return false, fmt.Errorf("the provision plan moves %s to managed, whose values change the workload", c.Configuration)
			case !c.Changes && !slices.Contains(got, c.Configuration):
				return false, nil
			case c.Changes && hold < 0:
				return false, nil
			case c.Changes:
				v := p.Verdicts[hold]
				seen[c.Name].HoldCode, seen[c.Name].HoldNext = code, v.Citation["next"] != ""
				seen[c.Name].Evidence = strings.Contains(v.Message, c.Configuration) && strings.Contains(v.Message, c.Evidence)
			}
		}
		_, err := readyToPropose(p)
		return err == nil, err
	}
}

// planAndPropose plans req until ready accepts the plan, proposes it as
// name on behalf of the person and asks the shell for a person's approval
// (request, answer).
func (h *agentRun) planAndPropose(ctx context.Context, req map[string]any, name, request, answer string, wait time.Duration,
	ready func(wrapPlan) (bool, error)) error {
	var plan wrapPlan
	err := waitFor(ctx, wait, 30*time.Second, func() (bool, error) {
		plan = wrapPlan{}
		if err := h.call(ctx, "pacto_delivery_operation_plan", req, &plan); err != nil {
			return false, err
		}
		return ready(plan)
	})
	if err != nil {
		return fmt.Errorf("planning %s: %w (last: %+v)", name, err, plan)
	}
	propose := map[string]any{"intent_digest": plan.IntentDigest, "correlation_id": "e2e-agent-infra-" + name, "name": name}
	maps.Copy(propose, req)
	var proposed struct {
		Operation struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"operation"`
	}
	if err := h.call(ctx, "pacto_delivery_operation_propose", propose, &proposed); err != nil {
		return err
	}
	if proposed.Operation.Metadata.Name != name {
		return fmt.Errorf("the propose answered the operation %q, want %s", proposed.Operation.Metadata.Name, name)
	}
	if _, err := h.ask(ctx, request, h.c.namespace+"/"+name, answer); err != nil {
		return err
	}
	return h.agentClass(ctx, name)
}

// wrapProvision reads the plan of the provision the promoter raised for
// storefront (a create per case, pinned to its offering and kept on
// delete), asks a person to approve it and waits for the hand-off. It
// answers each case's change by configuration.
func (h *agentRun) wrapProvision(ctx context.Context, in wrapInput) (map[string]provisionChange, error) {
	op, err := h.raisedProvision(ctx, in.Contract)
	if err != nil {
		return nil, err
	}
	var plan wrapPlan
	if err := h.call(ctx, "pacto_delivery_operation_plan", map[string]any{"namespace": h.c.namespace, "stage": in.Stage, "type": typeProvision,
		"reason": in.Service + " adopts the workloads it runs", "on_behalf_of": h.c.onBehalfOf}, &plan); err != nil {
		return nil, err
	}
	if plan.Provision == nil || len(plan.Provision.Changes) != len(in.Cases) {
		return nil, fmt.Errorf("the provision plan holds no create per case: %+v", plan.Provision)
	}
	changes := map[string]provisionChange{}
	for _, ch := range plan.Provision.Changes {
		if ch.Action != "create" || ch.OfferingDigest == "" || ch.Destructive || ch.DeletionPolicy != "Orphan" || ch.Wrap != "" {
			return nil, fmt.Errorf("the provision plan's change is not a create pinned to the offering digest, kept on delete (Orphan): %+v", ch)
		}
		changes[ch.Configuration] = ch.provisionChange
	}
	if _, err := h.ask(ctx, "PROVISION-wrap", h.c.namespace+"/"+op, "PROVISIONED-wrap"); err != nil {
		return nil, err
	}
	return changes, h.settle(ctx, op)
}

// wrapPhases waits for the composed resources of each case's XR to read the
// phase want gives it, and records it.
func (h *agentRun) wrapPhases(ctx context.Context, in wrapInput, changes map[string]provisionChange, seen map[string]*wrapSeen,
	want func(wrapCase) string) error {
	for _, c := range in.Cases {
		ch, ok := changes[c.Configuration]
		if !ok {
			return fmt.Errorf("the provision plan holds no change for %s", c.Configuration)
		}
		resource := in.Offerings[c.Offering].XR
		err := waitFor(ctx, clusterWait, 10*time.Second, func() (bool, error) {
			p, err := composedPhase(ctx, resource, ch.Namespace, ch.Name)
			seen[c.Name].Phase = p
			return p == want(c), err
		})
		if err != nil {
			return fmt.Errorf("what %s %s/%s composes never read %s (last %q): %w", resource, ch.Namespace, ch.Name, want(c), seen[c.Name].Phase, err)
		}
	}
	return nil
}

// composedPhase is the wrap phase every resource the XR name composes
// agrees on, "" until each exists and agrees: observe with the policies
// [Observe] alone, managed with Update among them and never Delete.
func composedPhase(ctx context.Context, resource, ns, name string) (string, error) {
	out, err := kubectl(ctx, "-n", ns, "get", resource, name, "-o", "json")
	if err != nil {
		return "", nil //nolint:nilerr // the adapter creates the XR on its next interval
	}
	refs := refsOf(out, ns)
	phase := ""
	for _, r := range refs {
		res := r.Kind
		if group, version, ok := strings.Cut(r.APIVersion, "/"); ok {
			res = r.Kind + "." + version + "." + group
		}
		out, err := kubectl(ctx, "get", res, r.Name, "-n", r.Namespace, "-o", "json")
		if err != nil {
			return "", nil //nolint:nilerr // Crossplane composes it on its next reconcile
		}
		var u struct {
			Metadata struct {
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
			Spec struct {
				ManagementPolicies []string `json:"managementPolicies"`
			} `json:"spec"`
		}
		if err := json.Unmarshal(out, &u); err != nil {
			return "", err
		}
		p := wrapPhaseOf(u.Metadata.Annotations[wrapPhaseAnnotation], u.Spec.ManagementPolicies)
		if p == "" || phase != "" && p != phase {
			return "", nil
		}
		phase = p
	}
	return phase, nil
}

// wrapPhaseOf is the phase a composed resource's annotation and policies
// agree on, "" when they do not.
func wrapPhaseOf(annotation string, policies []string) string {
	switch {
	case annotation == wrapObserve && slices.Equal(policies, []string{"Observe"}):
		return wrapObserve
	case annotation == wrapManaged && slices.Contains(policies, "Update") && !slices.Contains(policies, "Delete"):
		return wrapManaged
	}
	return ""
}

// wrapAttention reads the provisioning attention of the service until it
// names the table's code, and records it on each case whose values change
// the workload.
func (h *agentRun) wrapAttention(ctx context.Context, in wrapInput, code string, seen map[string]*wrapSeen) error {
	type item struct {
		Code     string `json:"code"`
		NextStep string `json:"nextStep"`
	}
	var last []item
	var found *item
	err := waitFor(ctx, 5*time.Minute, 20*time.Second, func() (bool, error) {
		var page struct {
			Items []item `json:"items"`
		}
		if err := h.call(ctx, "pacto_fleet_attention", map[string]any{"category": "provisioning", "service": in.Service}, &page); err != nil {
			return false, err
		}
		last = page.Items
		for i := range page.Items {
			if page.Items[i].Code == code {
				found = &page.Items[i]
			}
		}
		return found != nil, nil
	})
	if err != nil {
		return fmt.Errorf("the provisioning attention of %s never named %s (last: %+v): %w", in.Service, code, last, err)
	}
	for _, c := range in.Cases {
		if c.Changes {
			seen[c.Name].Code, seen[c.Name].Next = found.Code, found.NextStep != ""
		}
	}
	return nil
}
