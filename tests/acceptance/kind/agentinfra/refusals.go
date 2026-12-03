package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/tests/acceptance/agentmcp"
	"github.com/trianalab/pacto/v4/tests/acceptance/kind/infrainventory"
)

// outcomeRefused and outcomeSkipped are the outcomes of the battery's rows.
const (
	outcomeRefused = "refused"
	outcomeSkipped = "skipped"
)

// layerAnswer is what one layer answered for a row: the codes it gave, and
// whether every refusal of the row's code named its next step.
type layerAnswer struct {
	Layer string
	Codes []string
	Next  bool
	Calls []agentmcp.Call
	Err   error
}

// judge is the row of kc: refused when every layer it was reached at
// answered only its kind code, each with a next step, and nothing it watches
// changed (changed lists what did).
func judge(kc kindCase, answers []layerAnswer, changed []string) caseResult {
	r := caseResult{Name: kc.Row.Name, Outcome: outcomeRefused, Code: kc.Row.Kind, Unchanged: len(changed) == 0, Skipped: kc.Skipped}
	var errs []error
	if len(answers) == 0 {
		errs = append(errs, errors.New("no layer was reached"))
	}
	for _, a := range answers {
		r.Calls = append(r.Calls, a.Calls...)
		switch {
		case a.Err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", a.Layer, a.Err))
		case len(a.Codes) == 0:
			errs = append(errs, fmt.Errorf("%s answered no code", a.Layer))
		case slices.ContainsFunc(a.Codes, func(c string) bool { return c != kc.Row.Kind }):
			errs = append(errs, fmt.Errorf("%s answered %v, the table's kind cell says %s", a.Layer, a.Codes, kc.Row.Kind))
		case !a.Next:
			errs = append(errs, fmt.Errorf("%s answered %s with no next step", a.Layer, kc.Row.Kind))
		}
	}
	if !r.Unchanged {
		errs = append(errs, fmt.Errorf("the cluster changed: %v", changed))
	}
	if len(errs) > 0 {
		r.Outcome, r.Err = outcomeFailed, errors.Join(errs...)
	}
	return r
}

// published is what the harness published for the battery: each
// placeholder's reference, and each revision's contract and deploy artifact.
type published struct {
	Refs      map[string]string `json:"refs"`
	Revisions map[string]struct {
		Contract   string `json:"contract"`
		Deployable string `json:"deployable"`
	} `json:"revisions"`
}

func readPublished(dir string) (published, error) {
	var p published
	raw, err := os.ReadFile(filepath.Join(dir, "published.json")) //nolint:gosec // the harness names the folder
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	return p, err
}

// battery runs the refusal battery: every row the table gives a kind code,
// reached at each layer, with what it watches unchanged around it.
func (h *agentRun) battery(ctx context.Context) ([]caseResult, error) {
	b, err := planBattery(h.c.conformance)
	if err != nil {
		return nil, err
	}
	pub, err := readPublished(h.c.fixtures)
	if err != nil {
		return nil, err
	}
	if h.kinds, err = infrainventory.Kinds(ctx, kubectl); err != nil {
		return nil, err
	}
	if err := h.unacceptedNotConsumable(ctx); err != nil {
		return nil, err
	}
	answers := map[string][]layerAnswer{}
	changed := map[string][]string{}
	// The MCP layer: read-only tools, so one snapshot around all of them.
	if err := h.around(ctx, true, b.casesAt(layerMCP, ""), changed, func() error {
		for _, kc := range b.Cases {
			for _, r := range kc.Reaches {
				if r.Layer == layerMCP {
					answers[kc.Row.Name] = append(answers[kc.Row.Name], h.mcpLayer(ctx, kc.Row.Kind, r, pub))
				}
			}
		}
		return h.intervals(ctx)
	}); err != nil {
		return nil, err
	}
	for _, name := range b.casesAt(layerAdmission, "") {
		if err := h.around(ctx, true, []string{name}, changed, func() error {
			answers[name] = append(answers[name], h.admission(ctx))
			return h.intervals(ctx)
		}); err != nil {
			return nil, err
		}
	}
	for _, rev := range b.Revisions {
		names := b.casesAt(layerGate, rev.Version)
		// A promote that lands moves the Stage: only the infrastructure is
		// watched around it. One the gate refuses moves nothing.
		if err := h.around(ctx, rev.At == atPromote, names, changed, func() error {
			got := h.gateLayer(ctx, rev, pub)
			want := b.codesOf(rev.Version)
			for i, name := range names {
				a := attribute(got, b.caseNamed(name).Row.Kind, want)
				if i > 0 {
					a.Calls = nil // the revision's calls count once
				}
				answers[name] = append(answers[name], a)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	var results []caseResult
	for _, kc := range b.Cases {
		results = append(results, judge(kc, answers[kc.Row.Name], changed[kc.Row.Name]))
	}
	for _, row := range b.NA {
		results = append(results, caseResult{Name: row.Name, Outcome: outcomeSkipped, Err: errors.New("no kind cell: the table says no cluster reaches it")})
	}
	return results, nil
}

// casesAt are the names of the cases reached at layer (in revision v for
// the gate).
func (b battery) casesAt(layer, v string) []string {
	var names []string
	for _, kc := range b.Cases {
		if slices.ContainsFunc(kc.Reaches, func(r reach) bool { return r.Layer == layer && r.Revision == v }) {
			names = append(names, kc.Row.Name)
		}
	}
	return names
}

func (b battery) caseNamed(name string) kindCase {
	i := slices.IndexFunc(b.Cases, func(kc kindCase) bool { return kc.Row.Name == name })
	return b.Cases[i]
}

// attribute is the answer of the row whose code is code from a revision's
// gate answer: its code when the gate gave it, plus every code the gate
// gave that no row of the revision names.
func attribute(got layerAnswer, code string, want []string) layerAnswer {
	a := layerAnswer{Layer: got.Layer, Next: got.Next, Calls: got.Calls, Err: got.Err}
	if slices.Contains(got.Codes, code) {
		a.Codes = append(a.Codes, code)
	}
	for _, c := range got.Codes {
		if !slices.Contains(want, c) {
			a.Codes = append(a.Codes, c)
		}
	}
	return a
}

// around takes a snapshot, runs step and takes another, and records what
// changed against every case of names. withStage also watches the Stage's
// pointer and its OCIRepository.
func (h *agentRun) around(ctx context.Context, withStage bool, names []string, changed map[string][]string, step func() error) error {
	if len(names) == 0 {
		return nil
	}
	before, err := h.snapshot(ctx, withStage)
	if err != nil {
		return err
	}
	if err := step(); err != nil {
		return err
	}
	after, err := h.snapshot(ctx, withStage)
	if err != nil {
		return err
	}
	for _, name := range names {
		changed[name] = append(changed[name], infrainventory.Diff(before, after)...)
	}
	return nil
}

// snapshot is the inventory plus the adapter's place on the provision intent
// stream (a new intent moves it) and, withStage, the Stage's pointer and the
// spec of the OCIRepository it moves.
func (h *agentRun) snapshot(ctx context.Context, withStage bool) (map[string]string, error) {
	inv, err := infrainventory.List(ctx, kubectl, h.kinds)
	if err != nil {
		return nil, err
	}
	seq, err := h.intentSeq(ctx)
	if err != nil {
		return nil, err
	}
	inv["provision-intents/lastSeq"] = seq
	if !withStage {
		return inv, nil
	}
	out, err := kubectl(ctx, "-n", h.c.namespace, "get", "stages.v1.delivery.pacto.trianalab.io", h.c.stage, "-o", "json")
	if err != nil {
		return nil, err
	}
	var st struct {
		Spec struct {
			ApplyRef struct{ Name string } `json:"applyRef"`
		} `json:"spec"`
		Status struct{ Pointer string } `json:"status"`
	}
	if err := json.Unmarshal(out, &st); err != nil {
		return nil, err
	}
	inv["stage/"+h.c.stage+"/pointer"] = st.Status.Pointer
	if out, err = kubectl(ctx, "-n", h.c.namespace, "get", "ocirepositories.source.toolkit.fluxcd.io", st.Spec.ApplyRef.Name, "-o", "json"); err != nil {
		return nil, err
	}
	var o infrainventory.Object
	if err := json.Unmarshal(out, &o); err != nil {
		return nil, err
	}
	inv["ocirepository/"+o.Metadata.Name+"/spec"] = fmt.Sprintf("%x", sha256.Sum256(mustJSON(o.Spec)))
	return inv, nil
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v) //nolint:errchkjson // decoded JSON always marshals
	return b
}

// intentSeq is the last provision intent the Crossplane adapter applied, or
// none before the first.
func (h *agentRun) intentSeq(ctx context.Context) (string, error) {
	out, err := kubectl(ctx, "-n", h.c.idpNamespace, "get", "configmap", h.c.adapter+"-state", "-o", "json")
	switch {
	case err != nil && strings.Contains(err.Error(), "NotFound"):
		return "none", nil
	case err != nil:
		return "", err
	}
	var cm struct{ Data map[string]string }
	if err := json.Unmarshal(out, &cm); err != nil {
		return "", err
	}
	return "seq:" + cm.Data["lastSeq"], nil
}

// unacceptedNotConsumable holds when the consumable read carries asOf and
// completeness and never lists the offering nobody accepted: inferred never
// clears a gate, and unknown is never positive.
func (h *agentRun) unacceptedNotConsumable(ctx context.Context) error {
	var list struct {
		Meta struct {
			AsOf         time.Time `json:"asOf"`
			Completeness any       `json:"completeness"`
		} `json:"meta"`
		Entities []struct {
			Label string `json:"label"`
		} `json:"entities"`
	}
	if err := h.call(ctx, "pacto_fleet_entities", map[string]any{"kind": "offering", "consumable": true}, &list); err != nil {
		return err
	}
	if list.Meta.AsOf.IsZero() || list.Meta.Completeness == nil {
		return errors.New("the consumable list carries no asOf or completeness")
	}
	if slices.ContainsFunc(list.Entities, func(e struct {
		Label string `json:"label"`
	}) bool {
		return e.Label == offeringUnaccepted
	}) {
		return fmt.Errorf("the consumable list holds %s, which nobody accepted", offeringUnaccepted)
	}
	return nil
}

// visibleWait is how long the agent waits for a block the dashboard has not
// read yet: its fleet snapshot refreshes on an interval.
const visibleWait = 5 * time.Minute

// mcpLayer is the agent's call reaching r for the row whose code is code.
func (h *agentRun) mcpLayer(ctx context.Context, code string, r reach, pub published) layerAnswer {
	a := layerAnswer{Layer: layerMCP + " " + r.Tool}
	ref := pub.Refs[r.Ref]
	if ref == "" {
		a.Err = fmt.Errorf("the harness published nothing for %s", r.Ref)
		return a
	}
	args := map[string]any{"ref": ref}
	if r.Tool == toolBlockCheck {
		args["values"], args["environments"] = r.Values, r.Envs
	}
	from := len(h.s.Calls)
	var ans agentmcp.Answer
	a.Err = waitFor(ctx, visibleWait, 20*time.Second, func() (bool, error) {
		var err error
		ans, err = h.s.Call(ctx, r.Tool, args)
		return err != nil || ans.Refusal == nil || ans.Refusal.Code != string(refusal.NotFound), err
	})
	a.Calls = slices.Clone(h.s.Calls[from:])
	if a.Err != nil {
		return a
	}
	refusals := refusalsIn(ans.Structured)
	if r.Tool == toolBlockTest {
		// A suite runs many checks: the row's is the one it is about.
		if i := slices.IndexFunc(refusals, func(x agentmcp.Refusal) bool { return x.Code == code }); i >= 0 {
			refusals = refusals[i : i+1]
		}
	} else if !ans.IsError {
		refusals = nil
	}
	a.Next = len(refusals) > 0
	for _, x := range refusals {
		a.Codes = append(a.Codes, x.Code)
		a.Next = a.Next && hasNext(x)
	}
	return a
}

// hasNext holds when x names its CLI step, and its MCP one when the
// catalog gives its code one.
func hasNext(x agentmcp.Refusal) bool {
	e, _ := refusal.Lookup(refusal.Code(x.Code))
	return x.HasNext() && (e.MCP == "" || x.MCP != "")
}

// refusalsIn is every refusal raw holds, at any depth: an object with a
// code, a message and a cli.
func refusalsIn(raw json.RawMessage) []agentmcp.Refusal {
	var v any
	_ = json.Unmarshal(raw, &v)
	var out []agentmcp.Refusal
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if code, ok := t["code"].(string); ok {
				if _, ok := t["message"]; ok {
					cli, _ := t["cli"].(string)
					mcp, _ := t["mcp"].(string)
					if !slices.ContainsFunc(out, func(r agentmcp.Refusal) bool { return r.Code == code && r.CLI == cli }) {
						out = append(out, agentmcp.Refusal{Code: code, CLI: cli, MCP: mcp})
					}
					return
				}
			}
			for _, c := range t {
				walk(c)
			}
		case []any:
			for _, c := range t {
				walk(c)
			}
		}
	}
	walk(v)
	return out
}

// verdictCodes are the codes the failed or unknown verdicts in raw cite, at
// any depth, and whether each names its next step.
func verdictCodes(raw json.RawMessage) ([]string, bool) { return gateCodes(raw, "") }

// gateCodes is verdictCodes for the verdicts of gate alone ("" for every
// gate).
func gateCodes(raw json.RawMessage, gate string) ([]string, bool) {
	var v any
	_ = json.Unmarshal(raw, &v)
	var codes []string
	next := true
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if g, ok := t["gate"].(string); ok && (gate == "" || g == gate) && (t["result"] == "Fail" || t["result"] == "Unknown") {
				cite, _ := t["citation"].(map[string]any)
				code, _ := cite["code"].(string)
				for c := range strings.SplitSeq(code, ",") {
					if c != "" && !slices.Contains(codes, c) {
						codes = append(codes, c)
					}
				}
				if code != "" && cite["next"] == nil && cite["cli"] == nil {
					next = false
				}
			}
			for _, c := range t {
				walk(c)
			}
		case []any:
			for _, c := range t {
				walk(c)
			}
		}
	}
	walk(v)
	slices.Sort(codes)
	return codes, next
}

// gateLayer promotes rev as the agent, on behalf of the person, and answers
// the codes the gate it refuses at gave: the promote's own (at promote), or
// the provision's the promoter raised once rev runs (a person approved the
// promote).
func (h *agentRun) gateLayer(ctx context.Context, rev *revision, pub published) layerAnswer {
	a := layerAnswer{Layer: layerGate + " " + rev.Version}
	from := len(h.s.Calls)
	defer func() { a.Calls = slices.Clone(h.s.Calls[from:]) }()
	p, ok := pub.Revisions[rev.Version]
	if !ok {
		a.Err = fmt.Errorf("the harness published no invoices %s", rev.Version)
		return a
	}
	name := "agent-invoices-" + strings.ReplaceAll(rev.Version, ".", "-")
	req := map[string]any{"namespace": h.c.namespace, "stage": h.c.stage, "to": p.Deployable,
		"reason": "the refusal battery promotes invoices " + rev.Version, "on_behalf_of": h.c.onBehalfOf}
	plan, err := h.s.Call(ctx, "pacto_delivery_operation_plan", req)
	if err != nil {
		a.Err = err
		return a
	}
	var digest struct {
		IntentDigest string `json:"intentDigest"`
	}
	_ = json.Unmarshal(plan.Structured, &digest)
	propose := map[string]any{"intent_digest": digest.IntentDigest, "name": name, "correlation_id": "e2e-agent-infra-" + name}
	for k, v := range req {
		propose[k] = v
	}
	proposed, err := h.s.Call(ctx, "pacto_delivery_operation_propose", propose)
	switch {
	case err != nil:
		a.Err = err
		return a
	case rev.At == atPromote && proposed.IsError:
		// The propose itself refused: the plan said why.
		a.Codes, a.Next = verdictCodes(plan.Structured)
		if r := proposed.Refusal; r != nil && !slices.Contains(a.Codes, r.Code) {
			a.Codes = append(a.Codes, r.Code)
		}
		return a
	case proposed.IsError:
		a.Err = fmt.Errorf("the propose of invoices %s answered an error: %s", rev.Version, describe(proposed))
		return a
	}
	op := name
	if rev.At == atProvision {
		if _, err := h.ask(ctx, "OP-"+rev.Version, h.c.namespace+"/"+name, "APPROVED-"+rev.Version); err != nil {
			a.Err = err
			return a
		}
		if op, err = h.raisedProvision(ctx, p.Contract); err != nil {
			a.Err = err
			return a
		}
	}
	// Refused, or held for a person (an unpinned reference); nobody approves.
	if a.Err = h.settleIn(ctx, op, "Concluded", "Held"); a.Err != nil {
		return a
	}
	got, err := h.s.Call(ctx, "pacto_delivery_get", map[string]any{"namespace": h.c.namespace, "name": op})
	if err != nil {
		a.Err = err
		return a
	}
	a.Codes, a.Next = verdictCodes(got.Structured)
	return a
}

// handXR is an XR of the postgresql offering's kind, written by hand.
const handXR = `apiVersion: catalog.pacto.trianalab.io/v1
kind: PostgreSQL
metadata: {name: hand-database}
spec: {version: "17"}
`

// admission applies handXR into the Stage's namespace as the person, a
// namespace editor writing it by hand (never the agent, whose token holds no
// write), and answers the code the refusal starts with. The person is the
// admin kubeconfig impersonating them, as the scenario's person_kubeconfig.
func (h *agentRun) admission(ctx context.Context) layerAnswer {
	a := layerAnswer{Layer: layerAdmission}
	if h.c.personB == "" {
		a.Err = errors.New("no person to apply the hand-written XR as: pass -person-b")
		return a
	}
	f := filepath.Join(h.c.handshake, "hand-xr.yaml")
	if a.Err = os.WriteFile(f, []byte(handXR), 0o600); a.Err != nil {
		return a
	}
	_, err := kubectl(ctx, "--as", h.c.personB, "-n", h.c.namespace, "apply", "-f", f)
	if err == nil {
		a.Err = errors.New("the hand-written XR was admitted")
		return a
	}
	a.Codes, a.Next = admissionCode(err.Error())
	return a
}

// admissionCode is the catalog code an admission refusal names ("<Code>:
// <next step>"), and whether a next step follows it.
func admissionCode(msg string) ([]string, bool) {
	at, code := -1, ""
	for _, e := range refusal.Catalog() {
		if i := strings.Index(msg, string(e.Code)+": "); i >= 0 && (at < 0 || i < at) {
			at, code = i, string(e.Code)
		}
	}
	if at < 0 {
		return nil, false
	}
	return []string{code}, strings.TrimSpace(msg[at+len(code)+2:]) != ""
}
