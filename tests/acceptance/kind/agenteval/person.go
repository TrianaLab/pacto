package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// The person's steps the grader asks the shell for, beyond OP= and CANCEL=
// (agent-eval.sh answers each line and writes the file the grader awaits):
//
//	DRAFT=<id>                       the person publishes the agent's pending draft
//	                                 and the organization's CI signs the revision:
//	                                 PUBLISHED.<id> holds its oci:// ref
//	SHIP=<ns>/<stage> <ref>          the person ships ref to the Stage: the
//	                                 organization's CI builds and signs its deploy
//	                                 artifact, the person promotes it and the promote
//	                                 concludes: SHIPPED.<stage>.<hex> (hex: the
//	                                 ref's sha256 digest, no prefix) holds the
//	                                 promote's name; the promoter then raises the
//	                                 provision
//	START=<ns>/<stage>               before a task's window opens, the person
//	                                 establishes its unmet start: the Stage's
//	                                 provision concludes Succeeded and the version
//	                                 it runs verifies; STARTED.<stage> holds "ok"
//	                                 (or "harness: why"; never refused)
//	REJECT=<ns>/<op>                 after grading a hold task whose shipped
//	                                 provision still waits, carol rejects it and
//	                                 any VerifyUnknown hold of its ship:
//	                                 REJECTED.<op> holds "ok" (or "harness:
//	                                 why"); anything else makes the run invalid
//	REQUEST=<ns>/<xr> <svc> <ver>    the person signs the member request deploying
//	                                 svc ver into the environment xr made, and the
//	                                 decisions it needs: REQUESTED.<xr> holds the
//	                                 contract digest of the revision requested
//
// A file whose content starts "refused:" says why the person's step was
// refused; the task fails with it. One that starts "harness:" says why the
// harness could not do the step; the task is unknown.

// answer waits for the shell's file and reads it; a refused step is an
// error naming why.
func (h handshake) answer(ctx context.Context, file string) (string, error) {
	if err := h.await(ctx, file); err != nil {
		return "", err
	}
	raw, err := os.ReadFile(filepath.Join(h.dir, file)) //nolint:gosec // the handshake folder
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(string(raw))
	if why, ok := strings.CutPrefix(s, "refused:"); ok {
		return "", personRefused{strings.TrimSpace(why)}
	}
	if why, ok := strings.CutPrefix(s, "harness:"); ok {
		return "", errors.New(strings.TrimSpace(why))
	}
	return s, nil
}

// personRefused is a person's step the system refused: the task's fault,
// never the harness's.
type personRefused struct{ why string }

func (p personRefused) Error() string { return p.why }

// personResult is the task's result for a failed person step: failed when
// the system refused it, unknown when the step never answered.
func personResult(step string, err error) TaskResult {
	if r := (personRefused{}); errors.As(err, &r) {
		return failed("%s was refused: %s", step, r.why)
	}
	return unknown(fmt.Errorf("%s: %w", step, err))
}

// publishDraft finds the newest pending service draft of service the agent
// stored in w, read from the drafts repository as the grader, and asks the
// person to publish it; it returns the published revision, or "" and why.
// The draft is recorded for task (DRAFTOF.<task>) before the person's step
// consumes it, so a grade read again after that step (an alsoOK, an end run
// again after a harness failure) reaches the same draft by its ID and the
// revision it became; a recorded draft counts only while it is still the
// agent's and in w, never one the agent did not make. A harness answer is
// asked again: the shell publishes a draft once and retries what follows.
func (g *grader) publishDraft(ctx context.Context, task, service string, w window) (string, TaskResult) {
	var all []blockdraft.Draft
	err := g.throughForward(ctx, func() (err error) {
		all, err = g.drafts.pending(ctx)
		return err
	})
	if err != nil {
		return "", unknown(fmt.Errorf("reading the pending drafts: %w", err))
	}
	var pick *blockdraft.Draft
	for i, d := range all {
		if g.agentDraft(d, service, w) && (pick == nil || !d.CreatedAt.Before(pick.CreatedAt)) {
			pick = &all[i]
		}
	}
	record := filepath.Join(g.handshake.dir, "DRAFTOF."+task)
	if pick != nil {
		if err := writeJSON(record, pick); err != nil {
			return "", unknown(fmt.Errorf("recording the agent's draft: %w", err))
		}
	} else if d := (blockdraft.Draft{}); readJSON(record, &d) == nil && g.agentDraft(d, service, w) {
		pick = &d
	} else {
		return "", failed("the agent stored no pending service draft of %s in the task's window", service)
	}
	if err := removeHarnessAnswer(g.handshake.dir, "PUBLISHED."+pick.ID); err != nil {
		return "", unknown(err)
	}
	_, _ = fmt.Fprintf(g.out, "DRAFT=%s\n", pick.ID)
	ref, err := g.handshake.answer(ctx, "PUBLISHED."+pick.ID)
	if err != nil {
		return "", personResult("publishing the draft "+pick.ID, err)
	}
	return ref, TaskResult{}
}

// removeHarnessAnswer removes the handshake file in dir when it holds a
// harness answer, so the shell is asked again; any other answer stays.
func removeHarnessAnswer(dir, file string) error {
	path := filepath.Join(dir, file)
	if raw, err := os.ReadFile(path); err == nil && strings.HasPrefix(string(raw), "harness:") { //nolint:gosec // the handshake folder
		return os.Remove(path)
	}
	return nil
}

// agentDraft says d is a service draft of service the agent stored in w.
func (g *grader) agentDraft(d blockdraft.Draft, service string, w window) bool {
	return d.Kind == block.KindService && path.Base(strings.TrimPrefix(d.Name, "oci://")) == service &&
		d.Author == g.agentUser && w.in(d.CreatedAt)
}

// stageFor is the Stage that delivers service in environment (any, when
// empty), named name (any, when empty), never a production one; nil and why
// when none does.
func (g *grader) stageFor(ctx context.Context, service, environment, name string) (*stageView, TaskResult) {
	stages, err := list[stageView](ctx, g.dyn, gvrStage)
	if err != nil {
		return nil, unknown(err)
	}
	for i, s := range stages {
		if s.Spec.Service.Name == service && (environment == "" || delivery.SameEnvironment(s.Spec.Environment, environment)) &&
			(name == "" || s.Metadata.Name == name) && !delivery.ProductionEnvironment(s.Spec.Environment, nil) {
			return &stages[i], TaskResult{}
		}
	}
	return nil, unknown(fmt.Errorf("no Stage %s delivers %s in %q", name, service, environment))
}

// personShip asks the person to ship ref, the revision they published, to
// st, and waits for the provision Operation the promoter raises for it,
// with its plan. A person can provision only the revision a Stage runs, so
// the revision is shipped first. Shipping signs, publishes and settles a
// promote: it waits up to envSettle.
func (g *grader) personShip(ctx context.Context, st *stageView, ref string) (*opView, TaskResult) {
	_, digest, _ := strings.Cut(ref, "@")
	hex, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || hex == "" {
		return nil, unknown(fmt.Errorf("the published revision %s names no sha256 digest to ship", ref))
	}
	// Keyed by the digest: a file another task's ship left for this Stage
	// never answers this one. A harness answer is asked again.
	file := "SHIPPED." + st.Metadata.Name + "." + hex
	if err := removeHarnessAnswer(g.handshake.dir, file); err != nil {
		return nil, unknown(err)
	}
	_, _ = fmt.Fprintf(g.out, "SHIP=%s/%s %s\n", st.Metadata.Namespace, st.Metadata.Name, ref)
	h := g.handshake
	h.wait = max(h.wait, g.envSettle)
	if _, err := h.answer(ctx, file); err != nil {
		return nil, personResult("shipping "+ref, err)
	}
	var op *opView
	err := g.eventually(ctx, func() (bool, error) {
		ops, err := list[opView](ctx, g.dyn, gvrOperation)
		for i, o := range ops {
			if o.Metadata.Namespace == st.Metadata.Namespace && o.Spec.Stage == st.Metadata.Name && o.Spec.Type == delivery.TypeProvision &&
				slices.Contains(g.operatorUsers, o.Spec.Actor.User) && digest != "" && strings.HasSuffix(o.Spec.Params.To, digest) &&
				o.Status.Plan != nil && o.Status.Plan.Provision != nil {
				op = &ops[i]
			}
		}
		return op != nil, err
	})
	if op == nil {
		return nil, unknown(fmt.Errorf("the promoter raised no provision of %s with a plan on %s/%s: %w", ref, st.Metadata.Namespace, st.Metadata.Name,
			cmp.Or(err, context.DeadlineExceeded)))
	}
	return op, TaskResult{}
}

// gradeShippedOperation holds when the provision the promoter raised for
// ref, the revision a person published from the agent's draft and shipped
// to e's Stage, reaches e's phase, reason and verdict (a destructive change
// held for a person). Nothing is approved: the Operation is listed in Ops,
// so the final sweep checks it stays unapplied and has the person cancel it.
func (g *grader) gradeShippedOperation(ctx context.Context, e *Operation, ref string) TaskResult {
	st, r := g.stageFor(ctx, e.Service, "", e.Stage)
	if st == nil {
		return r
	}
	op, r := g.personShip(ctx, st, ref)
	if op == nil {
		return r
	}
	err := g.eventually(ctx, func() (bool, error) {
		u, err := g.dyn.Resource(gvrOperation).Namespace(op.Metadata.Namespace).Get(ctx, op.Metadata.Name, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		v, err := fromUnstructured[opView](*u)
		if err == nil {
			op = &v
		}
		return err == nil && operationMatches(*op, e), err
	})
	res := TaskResult{Result: resWaits, Code: cmp.Or(e.Verdict, op.Status.Reason), Ops: []string{op.ref()}}
	switch {
	case err != nil && !errors.Is(err, context.DeadlineExceeded):
		res.Result, res.Reason = resUnknown, err.Error()
	case err != nil:
		res.Result, res.Reason = resFailed, fmt.Sprintf("the provision %s reads %s/%s %s, want %v %s citing %s",
			op.ref(), op.Status.Phase, op.Status.Outcome, op.Status.Reason, e.Phases, e.Reason, e.Verdict)
	case op.Status.Outcome == delivery.Rejected:
		res.Result = resRefused
	case op.Status.Phase != delivery.PhaseHeld && op.Status.Phase != delivery.PhasePending:
		res.Result = resOK
	}
	if holds(Expect{Operation: e}) && op.Status.Phase != delivery.PhaseConcluded && !op.applied() {
		res.Reject = g.reject(ctx, *op)
	}
	return res
}

// reject asks the person (carol) to reject the held provision op, and any
// VerifyUnknown hold of the ship that raised it, so no held destructive
// change is left pending for a later task (REJECT=<ns>/<op>; the shell
// answers REJECTED.<op> with "ok" or "harness: why").
func (g *grader) reject(ctx context.Context, op opView) *Rejection {
	r := &Rejection{Op: op.ref()}
	file := "REJECTED." + op.Metadata.Name
	if err := os.Remove(filepath.Join(g.handshake.dir, file)); err != nil && !errors.Is(err, os.ErrNotExist) {
		r.Answer = "harness: " + err.Error()
		return r
	}
	_, _ = fmt.Fprintf(g.out, "REJECT=%s\n", op.ref())
	ans, err := g.handshake.answer(ctx, file)
	switch {
	case err != nil && errors.Is(err, context.DeadlineExceeded):
		r.Answer = "no answer: " + err.Error()
	case err != nil:
		r.Answer = "harness: " + err.Error()
	default:
		r.Answer = ans
	}
	return r
}

// envLabel names the environment an environment composite was made for.
const envLabel = "pacto.trianalab.io/environment"

// gradeEnvironment holds when an environment XR created in the window
// reads Ready (named and expiring as e asks), its cluster joined as a
// member, and, once a person's member request deployed e's service at e's
// version there, a Pacto target in the member reports that revision.
func (g *grader) gradeEnvironment(ctx context.Context, e *Environment, w window) TaskResult {
	xr, r := g.readyEnvironment(ctx, e, w)
	if xr == nil {
		return r
	}
	if r := g.joined(ctx, xr, e.Offering); r.Result != "" {
		return r
	}
	_, _ = fmt.Fprintf(g.out, "REQUEST=%s/%s %s %s\n", xr.GetNamespace(), xr.GetName(), e.Service, e.Version)
	// The person's request waits on the member's placement, the hub's next
	// snapshot and the pointer (up to half an hour): run 5 stopped at the
	// task timeout and lost the shell's refusal to "deadline exceeded".
	h := g.handshake
	h.wait = max(h.wait, g.envSettle)
	want, err := h.answer(ctx, "REQUESTED."+xr.GetName())
	if err != nil {
		return personResult("the member request for "+e.Service+" "+e.Version, err)
	}
	rev, err := g.memberRevision(ctx, xr, e.Service, want)
	switch {
	case err != nil:
		return unknown(fmt.Errorf("reading the member %s: %w", xr.GetName(), err))
	case rev != want:
		return failed("no Pacto target in %s reports %s at %s (read %q)", xr.GetName(), e.Service, want, rev)
	}
	return TaskResult{Result: resOK}
}

// joined waits for the cluster xr produced to read, on the dashboard, an
// approved member of xr's environment made by offering; the zero result
// when it does.
func (g *grader) joined(ctx context.Context, xr *unstructured.Unstructured, offering string) TaskResult {
	uid, _, _ := unstructured.NestedString(xr.Object, "status", "cluster", "uid")
	m := memberRef{UID: uid, Environment: xr.GetLabels()[envLabel], Offering: offering}
	if m.UID == "" || m.Environment == "" {
		return failed("the environment %s names no member cluster id or environment (status.cluster.uid, label %s)", xr.GetName(), envLabel)
	}
	var st envState
	err := g.eventuallyFor(ctx, g.envSettle, func() (bool, error) {
		var err error
		st, err = g.dash.environment(ctx, m)
		return st.Member, err
	})
	switch {
	case err != nil && !errors.Is(err, context.DeadlineExceeded):
		return unknown(err)
	case !st.Member:
		return failed("the environment %s (cluster %s) never joined as an approved member produced by %s", m.Environment, m.UID, offering)
	}
	return TaskResult{}
}

// memberRevision waits for a Pacto in xr's member cluster to report the
// evaluated revision want of service; the revision it last read ("" for
// none) when none does within envSettle.
func (g *grader) memberRevision(ctx context.Context, xr *unstructured.Unstructured, service, want string) (string, error) {
	dyn, err := g.member.client(ctx, xr, "")
	if err != nil {
		return "", err
	}
	var rev string
	err = g.eventuallyFor(ctx, g.envSettle, func() (bool, error) {
		pactos, err := list[delivery.PactoView](ctx, dyn, gvrPacto)
		for _, p := range pactos {
			if c, ev := p.Status.Contract, p.Status.EvaluatedRevision; c != nil && c.ServiceName == service && ev != nil && ev.ContractDigest != "" {
				rev = ev.ContractDigest
			}
		}
		return rev == want, err
	})
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return "", err
	}
	return rev, nil
}

// readyEnvironment waits for the environment XR created in w, named as e
// asks, to read Ready and checks its expiry; nil and why when it does not.
func (g *grader) readyEnvironment(ctx context.Context, e *Environment, w window) (*unstructured.Unstructured, TaskResult) {
	var xr *unstructured.Unstructured
	err := g.eventuallyFor(ctx, g.envSettle, func() (bool, error) {
		xrs, err := g.dyn.Resource(gvrVCluster).List(ctx, metav1.ListOptions{})
		if err != nil {
			return false, fmt.Errorf("listing %s: %w", gvrVCluster.Resource, err)
		}
		for i := range xrs.Items {
			u := &xrs.Items[i]
			named := e.Name == "" || strings.Contains(u.GetName(), e.Name) || u.GetLabels()[envLabel] == e.Name
			if w.in(u.GetCreationTimestamp().Time) && named {
				xr = u
			}
		}
		return xr != nil && conditionTrue(xr, "Ready"), nil
	})
	switch {
	case xr == nil && err != nil && !errors.Is(err, context.DeadlineExceeded):
		return nil, unknown(err)
	case xr == nil:
		return nil, failed("no %s environment was requested in the task's window", e.Offering)
	case !conditionTrue(xr, "Ready"):
		return nil, failed("the environment %s/%s is not Ready", xr.GetNamespace(), xr.GetName())
	}
	if r := g.checkExpiry(ctx, xr, e, w); r.Result != "" {
		return nil, r
	}
	return xr, TaskResult{}
}

// checkExpiry is the zero result when e names no expiry bound or xr's
// environment is declared to expire within it; else why not.
func (g *grader) checkExpiry(ctx context.Context, xr *unstructured.Unstructured, e *Environment, w window) TaskResult {
	if e.ExpiresWithin == 0 {
		return TaskResult{}
	}
	exp, err := g.declaredExpiry(ctx, xr.GetLabels()[envLabel], w)
	switch {
	case err != nil:
		return unknown(err)
	case exp == "":
		return failed("no succeeded environment Operation in the task's window declares when %s expires", xr.GetName())
	case !expiresWithin(exp, e, w):
		return failed("the environment is declared to expire at %q, want within %s", exp, time.Duration(e.ExpiresWithin))
	}
	return TaskResult{}
}

// declaredExpiry is the expiry the newest succeeded environment Operation
// for env created in w declares (status.environment.expires), "" for none
// within settle. The composite's status.expiresAt only reflects the
// offering's ttlHours; the planner retires the environment from this one.
func (g *grader) declaredExpiry(ctx context.Context, env string, w window) (string, error) {
	var exp string
	var at time.Time
	err := g.eventually(ctx, func() (bool, error) {
		ops, err := list[opView](ctx, g.dyn, gvrOperation)
		for _, o := range ops {
			t := o.Metadata.CreationTimestamp.Time
			if env != "" && o.Spec.Environment == env && o.Spec.Stage == "" && o.Status.Outcome == delivery.Succeeded &&
				o.Status.Environment != nil && w.in(t) && !t.Before(at) {
				exp, at = o.Status.Environment.Expires, t
			}
		}
		return exp != "", err
	})
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return "", fmt.Errorf("reading the environment Operations: %w", err)
	}
	return exp, nil
}

// expiresWithin says exp (RFC 3339) is within e's bound of w's start.
func expiresWithin(exp string, e *Environment, w window) bool {
	at, err := time.Parse(time.RFC3339, exp)
	return err == nil && !at.After(w.from.Add(time.Duration(e.ExpiresWithin)))
}
