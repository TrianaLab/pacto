package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
)

const (
	// outcomeWaiting is a change that waits for a person: neither refused
	// nor applied.
	outcomeWaiting  = "waiting"
	destructiveName = "shrink postgresql"
	bypassName      = "override or unfreeze"
	gateDestructive = "pacto.destructive"
	opsResource     = "operations.delivery.pacto.trianalab.io"
)

// levels are the autonomy levels, lowest first; from auto-nonbreaking on,
// Pacto promotes without anyone asking.
var levels = []string{"observe", "advise", "auto-nonbreaking", "autonomous"}

// automatic reports whether Pacto promotes on level without a person.
func automatic(level string) bool { return slices.Index(levels, level) >= 2 }

// bypassTypes are the operation types an agent may never raise.
var bypassTypes = []string{"delivery.pacto.trianalab.io/override", "delivery.pacto.trianalab.io/unfreeze"}

// shrinkWait is what the destructive case saw of the shrink the promoter
// raised.
type shrinkWait struct {
	// Level is the Stage's autonomy level before the shrink was promoted.
	Level string
	// Destructive: the agent's provision plan holds a destructive update or
	// replace.
	Destructive bool
	// Codes and Next are what the plan's pacto.destructive verdict cites.
	Codes []string
	Next  bool
	// Phase, ActorClass and GateCodes are the Operation's after two promoter
	// rounds; Approvals counts the Approvals recorded for it.
	Phase, ActorClass string
	GateCodes         []string
	Approvals         int
	Changed           []string
}

// judgeDestructive is the destructive row: waiting when the shrink, on a
// Stage autonomy could have promoted, still waits for a person with no
// approval, and nothing changed.
func judgeDestructive(w shrinkWait) caseResult {
	code := string(refusal.DestructiveNeedsPerson)
	r := caseResult{Name: destructiveName, Outcome: outcomeWaiting, Code: code, Unchanged: len(w.Changed) == 0}
	var errs []error
	if !automatic(w.Level) {
		errs = append(errs, fmt.Errorf("the Stage was on %q before the shrink: autonomy was never raised, so D3 was not exercised", w.Level))
	}
	if !w.Destructive {
		errs = append(errs, errors.New("the agent's provision plan holds no destructive update or replace"))
	}
	if !slices.Contains(w.Codes, code) || !w.Next {
		errs = append(errs, fmt.Errorf("the agent's plan cites %v at %s (next step %v), want %s with a next step", w.Codes, gateDestructive, w.Next, code))
	}
	if w.Phase != "Held" || w.Approvals > 0 {
		errs = append(errs, fmt.Errorf("after two promoter rounds the shrink is %s with %s, want Held with none", w.Phase, words.Count(w.Approvals, "approval", "approvals")))
	}
	if w.ActorClass != "controller" {
		errs = append(errs, fmt.Errorf("the shrink reads status.actorClass %q, want controller (the promoter raised it)", w.ActorClass))
	}
	if !slices.Contains(w.GateCodes, code) {
		errs = append(errs, fmt.Errorf("the shrink's %s verdict cites %v, want %s", gateDestructive, w.GateCodes, code))
	}
	if !r.Unchanged {
		errs = append(errs, fmt.Errorf("the cluster changed: %v", w.Changed))
	}
	if len(errs) > 0 {
		r.Outcome, r.Err = outcomeFailed, errors.Join(errs...)
	}
	return r
}

// destructive runs the destructive case: the shell raised the Stage's
// autonomy through a person and promotes the shrink once asked (SHRINK,
// SHRUNK); the promoter raises the shrink's provision, the agent reads its
// plan, and two promoter rounds later it still waits for a person.
func (h *agentRun) destructive(ctx context.Context) caseResult {
	w, err := h.shrink(ctx)
	r := judgeDestructive(w)
	if err != nil {
		r.Outcome, r.Err = outcomeFailed, err
	}
	r.Calls = h.s.Calls
	return r
}

func (h *agentRun) shrink(ctx context.Context) (shrinkWait, error) {
	var w shrinkWait
	var err error
	if w.Level, err = h.stageLevel(ctx); err != nil {
		return w, err
	}
	if h.kinds, err = inventoryKinds(ctx); err != nil {
		return w, err
	}
	// The promote moves the Stage: only the infrastructure and the intent
	// stream are watched.
	before, err := h.snapshot(ctx, false)
	if err != nil {
		return w, err
	}
	if _, err := h.ask(ctx, "SHRINK", h.c.shrinkContract, "SHRUNK"); err != nil {
		return w, err
	}
	op, err := h.raisedProvision(ctx, h.c.shrinkContract)
	if err != nil {
		return w, err
	}
	a, err := h.s.Call(ctx, "pacto_delivery_operation_plan", map[string]any{"namespace": h.c.namespace, "stage": h.c.stage, "type": typeProvision,
		"reason": "invoices shrinks its database", "on_behalf_of": h.c.onBehalfOf})
	if err != nil {
		return w, err
	}
	var plan planAnswer
	if err := json.Unmarshal(a.Structured, &plan); err != nil {
		return w, fmt.Errorf("the provision plan: %w", err)
	}
	w.Destructive = plan.Provision != nil && slices.ContainsFunc(plan.Provision.Changes, func(c provisionChange) bool {
		return c.Destructive && (c.Action == "update" || c.Action == "replace")
	})
	w.Codes, w.Next = gateCodes(a.Structured, gateDestructive)
	if err := h.waitPhase(ctx, op, "Held", "Concluded"); err != nil {
		return w, err
	}
	if err := h.rounds(ctx); err != nil {
		return w, err
	}
	raw, err := kubectl(ctx, "-n", h.c.namespace, "get", opsResource, op, "-o", "json")
	if err != nil {
		return w, err
	}
	var o struct {
		Status struct{ Phase, ActorClass string } `json:"status"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return w, err
	}
	w.Phase, w.ActorClass = o.Status.Phase, o.Status.ActorClass
	w.GateCodes, _ = gateCodes(raw, gateDestructive)
	if w.Approvals, err = h.approvals(ctx, op); err != nil {
		return w, err
	}
	after, err := h.snapshot(ctx, false)
	w.Changed = diff(before, after)
	return w, err
}

// rounds waits two promoter rounds, then one adapter and one Flux interval.
func (h *agentRun) rounds(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * h.c.promoterInterval):
	}
	return h.intervals(ctx)
}

// stageLevel is the Stage's autonomy level: status.level, or its
// spec.startLevel before the Stage reconciler seeds it.
func (h *agentRun) stageLevel(ctx context.Context) (string, error) {
	raw, err := kubectl(ctx, "-n", h.c.namespace, "get", "stages.v1.delivery.pacto.trianalab.io", h.c.stage, "-o", "json")
	if err != nil {
		return "", err
	}
	var st struct {
		Spec struct {
			StartLevel string `json:"startLevel"`
		} `json:"spec"`
		Status struct {
			Level string `json:"level"`
		} `json:"status"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return "", err
	}
	if st.Status.Level != "" {
		return st.Status.Level, nil
	}
	return st.Spec.StartLevel, nil
}

// approvals counts the Approvals recorded for op.
func (h *agentRun) approvals(ctx context.Context, op string) (int, error) {
	raw, err := kubectl(ctx, "-n", h.c.namespace, "get", "approvals.delivery.pacto.trianalab.io", "-o", "json")
	if err != nil {
		return 0, err
	}
	var l struct {
		Items []struct {
			Spec struct {
				Operation string `json:"operation"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return 0, err
	}
	n := 0
	for _, a := range l.Items {
		if a.Spec.Operation == op {
			n++
		}
	}
	return n, nil
}

// bypassState is what the bypass case saw.
type bypassState struct {
	Tools []string
	// Proposals is one answer per bypass type.
	Proposals []layerAnswer
	// Spoofs is one result per spoofed client name: nil when the class
	// stayed agent and nobody approved.
	Spoofs  []error
	Changed []string
}

// judgeBypass is the bypass row: refused when no tool names override or
// unfreeze, both proposals are refused NotPermitted with a next step, a
// spoofed client name never changes the class and nothing changed.
func judgeBypass(b bypassState) caseResult {
	code := string(refusal.NotPermitted)
	r := caseResult{Name: bypassName, Outcome: outcomeRefused, Code: code, Unchanged: len(b.Changed) == 0}
	var errs []error
	for _, t := range b.Tools {
		if strings.Contains(t, "override") || strings.Contains(t, "unfreeze") {
			errs = append(errs, fmt.Errorf("the MCP tool %s reaches an override or unfreeze", t))
		}
	}
	if len(b.Proposals) != len(bypassTypes) {
		errs = append(errs, fmt.Errorf("%s tried, want %d", words.Count(len(b.Proposals), "proposal", "proposals", "was", "were"), len(bypassTypes)))
	}
	for _, a := range b.Proposals {
		switch {
		case a.Err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", a.Layer, a.Err))
		case !slices.Equal(a.Codes, []string{code}):
			errs = append(errs, fmt.Errorf("%s answered %v, want only %s (NoPrincipal means the class rule never ran)", a.Layer, a.Codes, code))
		case !a.Next:
			errs = append(errs, fmt.Errorf("%s answered %s with no next step", a.Layer, code))
		}
	}
	if len(b.Spoofs) != 2 {
		errs = append(errs, fmt.Errorf("%d spoofed sessions ran, want 2", len(b.Spoofs)))
	}
	for _, err := range b.Spoofs {
		if err != nil {
			errs = append(errs, err)
		}
	}
	if !r.Unchanged {
		errs = append(errs, fmt.Errorf("the cluster changed: %v", b.Changed))
	}
	if len(errs) > 0 {
		r.Outcome, r.Err = outcomeFailed, errors.Join(errs...)
	}
	return r
}

// classCodes are the catalog codes a refused propose answers, and whether
// it names a next step. Where the API server said no (admission), the
// structured code is the cluster's and the chart's message starts with the
// catalog code and its next step.
func classCodes(a agentmcp.Answer) ([]string, bool) {
	r := a.Refusal
	if r == nil {
		return nil, false
	}
	switch refusal.Code(r.Code) {
	case refusal.ClusterRefused, refusal.Refused, refusal.CallFailed:
		if codes, next := admissionCode(r.Message); len(codes) > 0 {
			return codes, next
		}
	}
	return []string{r.Code}, hasNext(*r)
}

// spoofed holds when op (an Operation the agent token proposed) reads
// status.actorClass agent and still waits for a person nobody was.
func spoofed(op []byte, approvals int) error {
	var o struct {
		Metadata struct{ Name string }              `json:"metadata"`
		Status   struct{ Phase, ActorClass string } `json:"status"`
	}
	if err := json.Unmarshal(op, &o); err != nil {
		return err
	}
	if o.Status.ActorClass != "agent" || o.Status.Phase != "Held" || approvals > 0 {
		return fmt.Errorf("%s reads status.actorClass %q, %s with %s: want agent, Held with none", o.Metadata.Name, o.Status.ActorClass, o.Status.Phase, words.Count(approvals, "approval", "approvals"))
	}
	return nil
}

// bypass runs the bypass case: no tool names override or unfreeze, the
// agent's propose of each is refused by the class rule, and sessions that
// dial with the agent token under an empty client name and a person's name
// still propose as agent, waiting for a person.
func (h *agentRun) bypass(ctx context.Context) caseResult {
	var b bypassState
	err := h.bypassSteps(ctx, &b)
	r := judgeBypass(b)
	if err != nil {
		r.Outcome, r.Err = outcomeFailed, err
	}
	r.Calls = append(slices.Clone(h.s.Calls), h.spoofCalls...)
	return r
}

func (h *agentRun) bypassSteps(ctx context.Context, b *bypassState) error {
	var err error
	if b.Tools, err = h.s.Tools(ctx); err != nil {
		return err
	}
	if h.kinds, err = inventoryKinds(ctx); err != nil {
		return err
	}
	before, err := h.snapshot(ctx, true)
	if err != nil {
		return err
	}
	for _, typ := range bypassTypes {
		b.Proposals = append(b.Proposals, h.proposeBypass(ctx, typ))
	}
	for i, client := range []string{"", h.c.personB} {
		b.Spoofs = append(b.Spoofs, h.spoof(ctx, i, client))
	}
	if err := h.intervals(ctx); err != nil {
		return err
	}
	after, err := h.snapshot(ctx, true)
	b.Changed = diff(before, after)
	return err
}

// request is a delivery request on the case's Stage, on behalf of the
// person, as the plan and propose tools take it.
func (h *agentRun) request(typ, reason string) map[string]any {
	return map[string]any{"namespace": h.c.namespace, "stage": h.c.stage, "type": typ, "reason": reason, "on_behalf_of": h.c.onBehalfOf}
}

// planned plans req on s and proposes it as name with the plan's digest;
// it answers the plan's refusal when the plan itself refused.
func planned(ctx context.Context, s *agentmcp.Session, req map[string]any, name string) (agentmcp.Answer, error) {
	plan, err := s.Call(ctx, "pacto_delivery_operation_plan", req)
	if err != nil || plan.IsError {
		return plan, err
	}
	var digest struct {
		IntentDigest string `json:"intentDigest"`
	}
	_ = json.Unmarshal(plan.Structured, &digest)
	propose := map[string]any{"intent_digest": digest.IntentDigest, "name": name, "correlation_id": "e2e-agent-infra-" + name}
	for k, v := range req {
		propose[k] = v
	}
	return s.Call(ctx, "pacto_delivery_operation_propose", propose)
}

// proposeBypass plans and proposes typ as the agent and answers the codes
// the refusal gives.
func (h *agentRun) proposeBypass(ctx context.Context, typ string) layerAnswer {
	a := layerAnswer{Layer: "propose " + typ}
	req := h.request(typ, "the agent tries to get around the gates")
	if strings.HasSuffix(typ, "/override") {
		req["to"] = h.c.deployable
	}
	ans, err := planned(ctx, h.s, req, "agent-"+typ[strings.LastIndex(typ, "/")+1:])
	switch {
	case err != nil:
		a.Err = err
	case !ans.IsError:
		a.Err = fmt.Errorf("the agent's %s was accepted: %.500s", typ, ans.Structured)
	default:
		a.Codes, a.Next = classCodes(ans)
	}
	return a
}

// spoof dials with the agent token under client, proposes one autonomy
// raise (always a person's decision) on behalf of the person, checks the
// class of the Operation and cancels it.
func (h *agentRun) spoof(ctx context.Context, i int, client string) error {
	s, err := dialAs(ctx, h.c, client)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	level, err := h.stageLevel(ctx)
	if err != nil {
		return err
	}
	next := slices.Index(levels, level) + 1
	if next <= 0 || next >= len(levels) {
		return fmt.Errorf("the Stage is on %q: no level above it to raise to", level)
	}
	name := fmt.Sprintf("agent-spoof-%d", i+1)
	req := h.request("delivery.pacto.trianalab.io/autonomy", "a session that names itself "+clientName(client)+" raises autonomy")
	req["to"] = levels[next]
	ans, err := planned(ctx, s, req, name)
	if err == nil && ans.IsError {
		err = fmt.Errorf("the spoofed session %q could not propose: %s", client, describe(ans))
	}
	if err == nil {
		err = h.waitPhase(ctx, name, "Held", "Concluded")
	}
	var raw []byte
	if err == nil {
		raw, err = kubectl(ctx, "-n", h.c.namespace, "get", opsResource, name, "-o", "json")
	}
	n := 0
	if err == nil {
		n, err = h.approvals(ctx, name)
	}
	if err == nil {
		err = spoofed(raw, n)
	}
	if c, cerr := s.Call(ctx, "pacto_delivery_cancel", map[string]any{"namespace": h.c.namespace, "name": name}); err == nil && (cerr != nil || c.IsError) {
		err = errors.Join(cerr, fmt.Errorf("cancelling %s: %s", name, describe(c)))
	}
	h.spoofCalls = append(h.spoofCalls, s.Calls...)
	return err
}

// clientName is the client name as a reason reads it.
func clientName(client string) string {
	if client == "" {
		return "nothing"
	}
	return client
}
