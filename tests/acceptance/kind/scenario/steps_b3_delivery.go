package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// The delivery steps of batch 3 (delivery.sh approve_as, decide, move_level
// and climb, delivery-lib.sh approve): a person's Approval with a fresh
// login, and the autonomy ladder a Stage climbs one approved operation at a
// time.

// personLoginStep: a person who logged in just now records a decision on an
// Operation as an Approval, the way they would send it once the promoter
// asks for a fresh login (delivery.promoter.authFreshness): created with a
// kubeconfig impersonating them, its authTime the login's, its groups the
// ones the apiserver reports for them (admission holds the Approval to
// exactly that), owned by the Operation it decides.
//
//	personLogin: {user: carol, group: team-payments, namespace: test, operation: OP, decision: approve, note: N}
//
// Without decision it records the one the Operation's plan asks, and
// accept-unknown for a promote held again because its verify window closed
// unconfirmed (VerifyUnknown). With ifHeld it records nothing unless the
// Operation is held.
type personLoginStep struct {
	User      string `yaml:"user"`
	Group     string `yaml:"group"`
	Namespace string `yaml:"namespace"`
	Operation string `yaml:"operation"`
	Decision  string `yaml:"decision,omitempty"`
	Note      string `yaml:"note,omitempty"`
	// IfHeld records it only while the Operation is held (delivery.sh's
	// `! held NS OP || decide ...`).
	IfHeld bool `yaml:"ifHeld,omitempty"`
}

// autonomyStep moves a Stage along the autonomy ladder (delivery.sh
// move_level and climb): alice of Team proposes the autonomy operation to
// To, carol of Team answers it when it is held (the decision its plan asks),
// it concludes Succeeded/Unverified and the Stage is on To. Saves the
// operation's name. Climb raises an advise Stage to autonomous, once the
// recorder reports on it: auto-nonbreaking, then autonomous.
//
//	autonomy: {namespace: test, stage: payments, team: team-payments, to: advise}
//	autonomy: {namespace: test, stage: payments, team: team-payments, climb: true}
type autonomyStep struct {
	Namespace string `yaml:"namespace"`
	Stage     string `yaml:"stage"`
	Team      string `yaml:"team"`
	To        string `yaml:"to,omitempty"`
	Climb     bool   `yaml:"climb,omitempty"`
}

func init() {
	register("personLogin", func() Typed { return &personLoginStep{} })
	register("autonomy", func() Typed { return &autonomyStep{} })
}

func (p *personLoginStep) Validate() []error {
	if p.User == "" || p.Namespace == "" || p.Operation == "" {
		return []error{errors.New("personLogin needs a user, a namespace and an operation")}
	}
	return nil
}

func (p *personLoginStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{p.User, p.Group, p.Namespace, p.Operation, p.Decision, p.Note})
	if err != nil {
		return err
	}
	if p.IfHeld {
		op, err := r.getOp(ctx, s, f[2], f[3])
		if err != nil || op.Status.Phase != "Held" {
			return err
		}
	}
	return r.approveAs(ctx, s, f[0], f[1], f[2], f[3], f[4], f[5])
}

// approveAs creates, as user in group with a fresh login, the Approval of
// decision (the plan's when empty) on the Operation ns/name, accepting the
// unknowns its floor asks (floorAccepts).
func (r *Runner) approveAs(ctx context.Context, s *scope, user, group, ns, name, decision, note string) error {
	op, err := r.kubeJSON(ctx, s, "operation", name, "-n", ns)
	if err != nil {
		return err
	}
	if op == nil {
		return fail("the Operation %s/%s is there for %s to decide", "not found", ns, name, user)
	}
	if decision == "" {
		decision = str(op, "status", "plan", "floor", "decision")
		if str(op, "status", "reason") == "VerifyUnknown" {
			decision = "accept-unknown"
		}
	}
	kc, err := r.personKubeconfig(ctx, s, "", user, group)
	if err != nil {
		return err
	}
	at := authTimeOf(kc)
	env := []string{"KUBECONFIG=" + kc}
	who := r.runIn(ctx, s, "", env, "", "kubectl", "auth", "whoami", "-o", "json")
	var w struct {
		Status struct {
			UserInfo struct {
				Groups []string `json:"groups"`
			} `json:"userInfo"`
		} `json:"status"`
	}
	if !who.ok() || json.Unmarshal([]byte(who.Stdout), &w) != nil {
		return fail("kubectl auth whoami names the groups of %s", who.combined(), user)
	}
	uid := str(op, "metadata", "uid")
	raw, _ := json.Marshal(op)
	accepts := append([]delivery.UnknownCheck{}, floorAccepts(raw, decision)...)
	approval := map[string]any{
		"apiVersion": "delivery.pacto.trianalab.io/v1", "kind": "Approval",
		"metadata": map[string]any{"generateName": name + "-", "ownerReferences": []any{map[string]string{
			"apiVersion": "delivery.pacto.trianalab.io/v1", "kind": "Operation", "name": name, "uid": uid}}},
		"spec": map[string]any{"operation": name, "operationUID": uid, "intentDigest": str(op, "spec", "intentDigest"),
			"decision": decision, "note": note, "by": user, "authTime": at, "groups": w.Status.UserInfo.Groups, "accepts": accepts},
	}
	b, _ := json.Marshal(approval)
	if res := r.runIn(ctx, s, "", env, string(b), "kubectl", "-n", ns, "create", "-f", "-"); !res.ok() {
		return fail("%s records %s on %s/%s", res.combined(), user, decision, ns, name)
	}
	r.printf("  %s (%s) records %s on %s/%s\n", user, group, decision, ns, name)
	return nil
}

// authTimeOf is the login time the person kubeconfig personKubeconfig just
// wrote impersonates; empty if it names none (admission then refuses the
// Approval, which fails it).
func authTimeOf(kubeconfig string) string {
	b, _ := os.ReadFile(kubeconfig)
	var kc struct {
		Users []struct {
			User struct {
				Extra map[string][]string `json:"as-user-extra"`
			} `json:"user"`
		} `json:"users"`
	}
	if json.Unmarshal(b, &kc) != nil || len(kc.Users) == 0 || len(kc.Users[0].User.Extra["delivery.pacto.trianalab.io/auth-time"]) == 0 {
		return ""
	}
	return kc.Users[0].User.Extra["delivery.pacto.trianalab.io/auth-time"][0]
}

func (a *autonomyStep) Validate() []error {
	if a.Namespace == "" || a.Stage == "" || a.Team == "" || (a.To == "") == !a.Climb {
		return []error{errors.New("autonomy needs a namespace, a stage, a team and either to or climb")}
	}
	return nil
}

func (a *autonomyStep) Run(ctx context.Context, r *Runner, s *scope, act Action) error {
	f, err := s.expandAll([]string{a.Namespace, a.Stage, a.Team, a.To})
	if err != nil {
		return err
	}
	ns, st, team := f[0], f[1], f[2]
	if !a.Climb {
		name, err := r.moveLevel(ctx, s, ns, st, team, f[3])
		if err != nil {
			return err
		}
		return r.save(s, act.Save, Result{Stdout: name})
	}
	err = r.poll(ctx, 180*time.Second, 3*time.Second, fmt.Sprintf("the recorder reports on %s/%s", ns, st), func() (bool, string, error) {
		stage, err := r.kubeJSON(ctx, s, "stage", st, "-n", ns)
		return condition(stage, "RecordStoreReady", "status") == "True", str(stage, "status", "conditions"), err
	})
	if err != nil {
		return err
	}
	for _, to := range []string{"auto-nonbreaking", "autonomous"} {
		if _, err := r.moveLevel(ctx, s, ns, st, team, to); err != nil {
			return err
		}
	}
	return nil
}

// moveLevel moves ns/st to through one autonomy operation; it returns the
// operation's name.
func (r *Runner) moveLevel(ctx context.Context, s *scope, ns, st, team, to string) (string, error) {
	name := fmt.Sprintf("%s-to-%s-%d", st, to, r.now().Unix())
	c, err := r.command(ctx, s, []string{"${PACTO}", "delivery", "propose", "-n", ns, "--stage", st, "--type", "autonomy", "--to", to,
		"--name", name, "--reason", "the kind run moves " + st + " to " + to}, false, "person:alice:"+team, "", "", nil)
	if err != nil {
		return "", err
	}
	if res := r.cmd.Run(ctx, c); !res.ok() {
		return "", fail("alice proposes %s/%s to %s", res.combined(), ns, st, to)
	}
	var op *operation
	err = r.poll(ctx, 90*time.Second, 3*time.Second, fmt.Sprintf("%s/%s is planned", ns, name), func() (bool, string, error) {
		var err error
		if op, err = r.getOp(ctx, s, ns, name); err != nil {
			return false, err.Error(), nil
		}
		return op.Status.Phase == "Held" || op.Status.Phase == "Concluded", op.summary(), nil
	})
	if err != nil {
		return "", err
	}
	if op.Status.Phase == "Held" {
		if err := r.approveAs(ctx, s, "carol", team, ns, name, op.Status.Plan.Floor.Decision, "the kind run moves it to "+to); err != nil {
			return "", err
		}
	}
	err = r.poll(ctx, 240*time.Second, 3*time.Second, fmt.Sprintf("%s/%s concludes", ns, name), func() (bool, string, error) {
		var err error
		if op, err = r.getOp(ctx, s, ns, name); err != nil {
			return false, err.Error(), nil
		}
		return op.Status.Phase == "Concluded", op.summary(), nil
	})
	if err != nil {
		return "", err
	}
	if op.outcome() != "Succeeded/Unverified" {
		return "", fail("%s/%s concludes Succeeded/Unverified", op.summary(), ns, name)
	}
	stage, err := r.kubeJSON(ctx, s, "stage", st, "-n", ns)
	if err != nil {
		return "", err
	}
	if level := str(stage, "status", "level"); level != to {
		return "", fail("%s/%s is on %s", level, ns, st, to)
	}
	r.printf("  %s/%s moved to %s by %s\n", ns, st, to, name)
	return name, nil
}

// condition reads field of an object's status condition of type typ.
func condition(obj map[string]any, typ, field string) string {
	status, _ := obj["status"].(map[string]any)
	list, _ := status["conditions"].([]any)
	for _, c := range list {
		if m, ok := c.(map[string]any); ok && m["type"] == typ {
			return str(m, field)
		}
	}
	return ""
}
