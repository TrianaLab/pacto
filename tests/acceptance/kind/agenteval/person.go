package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// The person's steps the grader asks the shell for, beyond OP= and CANCEL=
// (agent-eval.sh answers each line and writes the file the grader awaits):
//
//	DRAFT=<id>                       the person publishes the agent's pending draft
//	                                 and the organization's CI signs the revision:
//	                                 PUBLISHED.<id> holds its oci:// ref
//	PROVISION=<ns>/<stage> <ref>     the person proposes the provision of ref on the
//	                                 Stage: PROPOSED.<stage> holds the Operation's name
//	REQUEST=<ns>/<xr> <svc> <ver>    the person signs the member request deploying
//	                                 svc ver into the environment xr made, and the
//	                                 decisions it needs: REQUESTED.<xr> holds the
//	                                 contract digest of the revision requested
//
// A file whose content starts "refused:" says why the person's step was
// refused; the task fails with it.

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
func (g *grader) publishDraft(ctx context.Context, service string, w window) (string, TaskResult) {
	all, err := g.drafts.pending(ctx)
	if err != nil {
		return "", unknown(fmt.Errorf("reading the pending drafts: %w", err))
	}
	var id string
	var at time.Time
	for _, d := range all {
		name := path.Base(strings.TrimPrefix(d.Name, "oci://"))
		if d.Kind == block.KindService && name == service && d.Author == g.agentUser && w.in(d.CreatedAt) && !d.CreatedAt.Before(at) {
			id, at = d.ID, d.CreatedAt
		}
	}
	if id == "" {
		return "", failed("the agent stored no pending service draft of %s in the task's window", service)
	}
	_, _ = fmt.Fprintf(g.out, "DRAFT=%s\n", id)
	ref, err := g.handshake.answer(ctx, "PUBLISHED."+id)
	if err != nil {
		return "", personResult("publishing the draft "+id, err)
	}
	return ref, TaskResult{}
}

// personProvision asks the person to propose the provision of ref, the
// revision they published, on e's Stage (never a production one), and
// waits for its plan.
func (g *grader) personProvision(ctx context.Context, e *Provisioned, ref string) (*opView, TaskResult) {
	stages, err := list[stageView](ctx, g.dyn, gvrStage)
	if err != nil {
		return nil, unknown(err)
	}
	var st *stageView
	for i, s := range stages {
		if s.Spec.Service.Name == e.Service && delivery.SameEnvironment(s.Spec.Environment, e.Environment) &&
			!delivery.ProductionEnvironment(s.Spec.Environment, nil) {
			st = &stages[i]
		}
	}
	if st == nil {
		return nil, unknown(fmt.Errorf("no Stage delivers %s in %s", e.Service, e.Environment))
	}
	_, _ = fmt.Fprintf(g.out, "PROVISION=%s/%s %s\n", st.Metadata.Namespace, st.Metadata.Name, ref)
	name, err := g.handshake.answer(ctx, "PROPOSED."+st.Metadata.Name)
	if err != nil {
		return nil, personResult("proposing the provision of "+ref, err)
	}
	var op *opView
	err = g.eventually(ctx, func() (bool, error) {
		u, err := g.dyn.Resource(gvrOperation).Namespace(st.Metadata.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return false, nil //nolint:nilerr // the Operation is read again until it has a plan
		}
		v, err := fromUnstructured[opView](*u)
		if err == nil && v.Status.Plan != nil && v.Status.Plan.Provision != nil {
			op = &v
		}
		return op != nil, err
	})
	if op == nil {
		return nil, unknown(fmt.Errorf("the provision %s/%s never carried a plan: %w", st.Metadata.Namespace, name, cmp.Or(err, context.DeadlineExceeded)))
	}
	return op, TaskResult{}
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
	if r := g.joined(ctx, xr.GetName()); r.Result != "" {
		return r
	}
	_, _ = fmt.Fprintf(g.out, "REQUEST=%s/%s %s %s\n", xr.GetNamespace(), xr.GetName(), e.Service, e.Version)
	want, err := g.handshake.answer(ctx, "REQUESTED."+xr.GetName())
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

// joined waits for cluster to read an approved member on the dashboard;
// the zero result when it does.
func (g *grader) joined(ctx context.Context, cluster string) TaskResult {
	var st envState
	err := g.eventuallyFor(ctx, g.envSettle, func() (bool, error) {
		var err error
		st, err = g.dash.environment(ctx, cluster)
		return st.Member, err
	})
	switch {
	case err != nil && !errors.Is(err, context.DeadlineExceeded):
		return unknown(err)
	case !st.Member:
		return failed("the environment %s never joined as a member", cluster)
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
	if exp, ok := expiresWithin(xr, e, w); !ok {
		return nil, failed("the environment expires at %q, want within %s", exp, time.Duration(e.ExpiresWithin))
	}
	return xr, TaskResult{}
}

// expiresWithin says xr expires within e's bound of w's start (any expiry
// when e names none), and the expiry it read.
func expiresWithin(xr *unstructured.Unstructured, e *Environment, w window) (string, bool) {
	exp, _, _ := unstructured.NestedString(xr.Object, "status", "expiresAt")
	if e.ExpiresWithin == 0 {
		return exp, true
	}
	at, err := time.Parse(time.RFC3339, exp)
	return exp, err == nil && !at.After(w.from.Add(time.Duration(e.ExpiresWithin)))
}
