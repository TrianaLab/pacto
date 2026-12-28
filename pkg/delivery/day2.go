package delivery

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// BreakGlassRoles are the fixed roles a break-glass may elevate to. The chart
// creates one ServiceAccount per role (BreakGlassServiceAccount) bound to the
// ClusterRole of the same name in every namespace it lists.
var BreakGlassRoles = []string{"view", "edit"}

// BreakGlassMinMinutes is the shortest break-glass: the apiserver issues no
// ServiceAccount token that expires in under 10 minutes, so a shorter
// window could never be handed over.
const BreakGlassMinMinutes = 10

// BreakGlassServiceAccount is the chart-created ServiceAccount whose token a
// break-glass for role asks for.
func BreakGlassServiceAccount(role string) string { return "pacto-break-glass-" + role }

// MaxScaleOverride is the longest a scale-override may last.
// ponytail: one week; a permanent change is a contract or values change.
const MaxScaleOverride = 7 * 24 * time.Hour

// IsDay2 reports whether t is a day-2 type: it changes what runs now and
// never moves the pointer, the source or a provision.
func IsDay2(t string) bool {
	return slices.ContainsFunc(day2, func(d OperationType) bool { return d.ID == t })
}

// AdmitDay2 says why a day-2 operation's parameters are refused, as
// "Code: message", or "". Each type takes a closed set of parameters: a
// field it does not declare is ParameterNotDeclared, a missing one
// ParameterRequired and one outside its bounds ParameterOutOfRange.
// breakGlassMinutes is the installation's window (ClassPolicy.BreakGlassMinutes);
// zero means break-glass is off.
func AdmitDay2(spec OperationSpec, namespace string, now time.Time, breakGlassMinutes int32) string {
	if !IsDay2(spec.Type) {
		return ""
	}
	t, _ := TypeByID(spec.Type)
	if extra := undeclared(spec.Params, t.Params); extra != "" {
		return fmt.Sprintf("%s: %s takes only %s, not %s", refusal.ParameterNotDeclared, spec.Type, paramList(t.Params), extra)
	}
	p := spec.Params
	switch spec.Type {
	case TypeScaleOverride:
		return admitScale(p, spec.Reason, now)
	case TypeRotateSecret:
		// no key rotates every key of the claim, no claim every secrets-store claim of the service
		if p.Key != "" && p.Claim == "" {
			return string(refusal.ParameterRequired) + ": a rotate-secret that names a key names the offering claim it belongs to"
		}
	case TypeBreakGlass:
		return admitBreakGlass(p, spec.Reason, namespace, breakGlassMinutes)
	}
	return ""
}

// rotateRefusal is why a rotate-secret names no secret of the claim's
// producers, or "": a claim whose producers give the workload a cloud
// identity (each cluster's own) and no keys has nothing to rotate, and a key
// the producers do not output is not one of its keys. Only what the running
// revision's producers file says refuses: an unread revision, a claim that
// names no offering and an offering with no producers file leave the
// rotation to the secrets-store adapter.
func rotateRefusal(in PlanInput) string {
	p := in.Spec.Params
	if in.Spec.Type != TypeRotateSecret || in.Rotated.Bundle == nil {
		return ""
	}
	reqs, _ := provisionRequests(in.Rotated, in.Stage.Environment)
	r := reqs[p.Claim]
	if r == nil || r.binding == nil {
		return ""
	}
	keys := r.binding.Outputs.Keys
	switch {
	case len(keys) == 0 && r.binding.Outputs.Identity != nil:
		return fmt.Sprintf("%s: claim %s gives the workload a cloud identity, not keys: there is no secret to rotate", refusal.ParameterOutOfRange, p.Claim)
	case len(keys) > 0 && !slices.Contains(keys, p.Key):
		return fmt.Sprintf("%s: key must be one of the keys claim %s outputs, %s, not %s", refusal.ParameterOutOfRange, p.Claim, strings.Join(keys, ", "), p.Key)
	}
	return ""
}

// replicaRange is the one refusal of a replica count outside 0 to top.
func replicaRange(top int, n int32) string {
	return fmt.Sprintf("%s: replicas must be between 0 and %d, not %d", refusal.ParameterOutOfRange, top, n)
}

// ReplicaBound is a PlanSources that reads the most replicas a Stage's
// namespace has room for under its pod quota (NamespaceQuota.MaxReplicas),
// false when no quota bounds pods there or it cannot be read.
type ReplicaBound interface {
	ReplicaMax(ctx context.Context, stage StageObject) (int, bool)
}

func admitScale(p Params, reason string, now time.Time) string {
	exp, err := time.Parse(time.RFC3339, p.ExpiresAt)
	switch {
	case p.Replicas == nil || p.ExpiresAt == "" || strings.TrimSpace(reason) == "":
		return string(refusal.ParameterRequired) + ": a scale-override needs replicas, expiresAt and a reason"
	case err != nil:
		return string(refusal.ParameterOutOfRange) + ": expiresAt must be an RFC 3339 time, not " + p.ExpiresAt
	case *p.Replicas < 0 || *p.Replicas > MaxReplicas:
		return replicaRange(MaxReplicas, *p.Replicas)
	case !now.IsZero() && !exp.After(now):
		return string(refusal.ParameterOutOfRange) + ": expiresAt " + p.ExpiresAt + " has passed"
	case !now.IsZero() && exp.Sub(now) > MaxScaleOverride:
		return string(refusal.ParameterOutOfRange) + ": a scale-override lasts at most 7 days; propose a contract or values change for a permanent one"
	}
	return ""
}

func admitBreakGlass(p Params, reason, namespace string, window int32) string {
	switch {
	case window <= 0:
		return string(refusal.NotPermitted) + ": break-glass is off in this installation (delivery.breakGlass.enabled)"
	case p.Namespace == "" || p.Role == "" || p.Minutes == 0 || strings.TrimSpace(reason) == "":
		return string(refusal.ParameterRequired) + ": a break-glass needs namespace, role, minutes and a reason"
	case p.Namespace != namespace:
		return string(refusal.ParameterOutOfRange) + ": a break-glass elevates only in the Stage's namespace " + namespace + ", not " + p.Namespace
	case !slices.Contains(BreakGlassRoles, p.Role):
		return string(refusal.ParameterOutOfRange) + ": role must be one of " + strings.Join(BreakGlassRoles, ", ") + ", not " + p.Role
	case p.Minutes < BreakGlassMinMinutes || p.Minutes > window:
		return fmt.Sprintf("%s: minutes must be between %d (the shortest token the apiserver issues) and the installation's window of %d, not %d",
			refusal.ParameterOutOfRange, BreakGlassMinMinutes, window, p.Minutes)
	}
	return ""
}

// undeclared names the first parameter set in p that declared does not list.
func undeclared(p Params, declared []string) string {
	set := map[string]bool{
		"from": p.From != "", "to": p.To != "", "undoes": p.Undoes != "", "record": p.Record != "",
		"publisher": p.Publisher != nil, "stages": len(p.Stages) > 0, "planDigest": p.PlanDigest != "",
		"replicas": p.Replicas != nil, "expiresAt": p.ExpiresAt != "", "claim": p.Claim != "", "key": p.Key != "",
		"namespace": p.Namespace != "", "role": p.Role != "", "minutes": p.Minutes != 0,
	}
	for _, name := range []string{"from", "to", "undoes", "record", "publisher", "stages", "planDigest",
		"replicas", "expiresAt", "claim", "key", "namespace", "role", "minutes"} {
		if set[name] && !slices.Contains(declared, name) {
			return name
		}
	}
	return ""
}

func paramList(ps []string) string {
	if len(ps) == 0 {
		return "no parameters"
	}
	return strings.Join(ps, ", ")
}

// pausedRefusal refuses what a pause stops: every pointer, source and
// provision change except break-glass's override.
func pausedRefusal(in PlanInput) string {
	if in.Status.PausedReason == "" || in.Spec.Type == TypeOverride {
		return ""
	}
	switch in.Spec.Facet {
	case FacetPointer, FacetSource, FacetProvision:
		return "Paused: delivery on " + in.Spec.Stage + " is paused (" + in.Status.PausedReason + "); propose " + TypeResume + " first"
	}
	return ""
}

// day2Plan is the floor of a day-2 operation: an agent only prepares it, so a
// person approves; a break-glass always waits for a person other than the
// requester and the person an agent acts for (the approval rules refuse an
// answer from either, OwnChange).
func day2Plan(in PlanInput, p *Plan) {
	what := map[string]string{
		TypeRestart:       "Restart " + in.Stage.Service.Name + " on " + in.Spec.Stage,
		TypeScaleOverride: "Scale " + in.Stage.Service.Name + " on " + in.Spec.Stage,
		TypeRotateSecret:  "Rotate " + RotationOf(in.Spec.Params, in.Stage.Service.Name),
		TypePause:         "Pause delivery on " + in.Spec.Stage,
		TypeResume:        "Resume delivery on " + in.Spec.Stage,
		TypeBreakGlass:    "Elevate to " + in.Spec.Params.Role + " in " + in.Spec.Params.Namespace,
	}[in.Spec.Type]
	if in.Spec.Type == TypeScaleOverride && in.Spec.Params.Replicas != nil {
		what += fmt.Sprintf(" to %s until %s", words.Count(*in.Spec.Params.Replicas, "replica", "replicas"), in.Spec.Params.ExpiresAt)
	}
	if in.Spec.Type == TypeBreakGlass {
		what += fmt.Sprintf(" for %s", words.Count(in.Spec.Params.Minutes, "minute", "minutes"))
	}
	if in.Spec.Type == TypeBreakGlass || in.Class == ClassAgent {
		p.Floor = Floor{Human: true, Decision: Approve}
		p.Question = what + "? Reason: " + in.Spec.Reason
	}
}

// FieldWrite is one managedFields entry of a live object: who last wrote
// which part of it, and when.
type FieldWrite struct {
	Manager     string
	Subresource string
	Time        time.Time
}

// PlannedWindow is how long after a workload operation on the Stage was
// created a hand edit still counts as running it: under govern Pacto refuses
// the write and hands the person the kubectl command instead.
const PlannedWindow = time.Hour

// SameSecondUnknown is why a hand write in the Stage's creation second is
// only a possible change without a plan: creationTimestamp and managedFields
// times are whole seconds, and no finer time of either write is readable.
const SameSecondUnknown = "written in the second the Stage was created; whether it came before or after cannot be told"

// UnplannedWrite is the newest write made by hand, at or after created (the
// Stage's creation), that prev (the last one reported, nil for none) has not
// reported, with no workload operation on the Stage created up to
// PlannedWindow before it, or ok false. By hand means a kubectl or k9s field
// manager: appliers (Argo CD, Flux, Helm), controllers and Pacto itself write
// under their own names. Times are whole seconds, so a write in prev's second
// by a manager prev has not reported is a distinct write, reported in turn,
// never dropped. A write in created's own second cannot be ordered against
// the Stage's creation: it is returned with possible true, for a person to
// decide (SameSecondUnknown).
// ponytail: a manager-name heuristic; another interactive client (a custom
// script's manager) passes unseen until it is named here.
func UnplannedWrite(writes []FieldWrite, created time.Time, prev *UnplannedChange, planned []time.Time) (w FieldWrite, possible, ok bool) {
	at, seen := prev.Seen()
	for _, f := range writes {
		byHand := strings.HasPrefix(f.Manager, "kubectl") || f.Manager == "k9s"
		unseen := f.Time.After(at) || f.Time.Equal(at) && !slices.Contains(seen, f.Manager)
		if !byHand || f.Subresource == "status" || f.Time.Before(created) || !unseen || ok && !f.Time.After(w.Time) {
			continue
		}
		if slices.ContainsFunc(planned, func(p time.Time) bool { return !p.After(f.Time) && f.Time.Sub(p) <= PlannedWindow }) {
			continue
		}
		w, possible, ok = f, f.Time.Equal(created), true
	}
	return w, possible, ok
}

// Seen is the second of the last reported change without a plan and every
// field manager whose write in that second was reported (Reported, or
// Manager alone for a status written before Reported), or zero for none.
func (u *UnplannedChange) Seen() (time.Time, []string) {
	if u == nil {
		return time.Time{}, nil
	}
	at, err := time.Parse(time.RFC3339, u.At)
	if err != nil {
		return time.Time{}, nil
	}
	if len(u.Reported) == 0 {
		return at, []string{u.Manager}
	}
	return at, u.Reported
}

// Next is the change without a plan that reports w after u: its Reported
// keeps u's managers when w is in u's second, else only w's manager, so it
// holds the newest second alone.
func (u *UnplannedChange) Next(w FieldWrite, workload, operation, unknown string) *UnplannedChange {
	n := &UnplannedChange{Manager: w.Manager, Workload: workload, At: w.Time.UTC().Format(time.RFC3339), Operation: operation, Unknown: unknown}
	if at, seen := u.Seen(); w.Time.Equal(at) {
		n.Reported = append(slices.Clone(seen), w.Manager)
	} else {
		n.Reported = []string{w.Manager}
	}
	return n
}

// RotationOf names what a rotate-secret with p rotates for service: one key
// of a claim, every key of a claim, or every secrets-store claim of service.
func RotationOf(p Params, service string) string {
	switch {
	case p.Key != "":
		return p.Key + " of " + p.Claim
	case p.Claim != "":
		return "every key of " + p.Claim
	}
	return "every secrets-store secret of " + service
}

// Day2Facts is what a day-2 operation on a Stage reads first: how far a
// scale-override can go (the replicas its workload runs and the room the
// tightest ResourceQuota of its namespace leaves for pods) and the
// snapshots a restore can bring back. A nil field is unread, and Why says
// why.
type Day2Facts struct {
	Namespace string   `json:"namespace"`
	Workload  string   `json:"workload" doc:"The Stage's workload, as Kind name"`
	Replicas  *int32   `json:"replicas,omitempty" doc:"The replicas it runs now; absent when unread"`
	Quota     string   `json:"quota,omitempty" doc:"The ResourceQuota that leaves the least room for pods; empty when none limits pods"`
	Pods      *int64   `json:"pods,omitempty" doc:"Its hard pod limit"`
	PodsUsed  *int64   `json:"podsUsed,omitempty" doc:"The pods it counts as used"`
	Snapshots []Backup `json:"snapshots" doc:"The backups a restore in the namespace can name, newest first, at most 20"`
	// Runs is every backup in the namespace that completed or failed,
	// newest first: what a data box's Backups section shows. Nil when the
	// backups were not read.
	Runs []Backup `json:"runs,omitempty" doc:"Every backup in the namespace that completed or failed, newest first, at most 20; absent when unread"`
	// PointInTimeDays is how far back a point-in-time restore reaches: the
	// retention policy of the CloudNativePG cluster in the namespace, which
	// keeps a continuous WAL archive for that long. Nil when none does.
	PointInTimeDays *int32 `json:"pointInTimeDays,omitempty" doc:"How many days back a point-in-time restore reaches: the retention policy of the namespace's CloudNativePG cluster; absent when none keeps a continuous archive"`
	PointInTimeVia  string `json:"pointInTimeVia,omitempty" doc:"What keeps that window, as Kind name and its retention policy"`
	// Logs are the continuous logs in the namespace, each with its first
	// moment: a data box's recovery record reads the one its claim names
	// (fleet.BoxLogs), so a database created minutes ago never offers a
	// week (cold test 11 B3).
	Logs []fleet.ContinuousLog `json:"logs,omitempty" doc:"The continuous logs in the namespace a point-in-time restore replays, each with how long it keeps and its first moment"`
	Why  string                `json:"why,omitempty" doc:"What could not be read"`
}
