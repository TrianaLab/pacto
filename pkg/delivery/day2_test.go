package delivery

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

var day2Now = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func int32p(n int32) *int32 { return &n }

func TestDay2TypesRegistered(t *testing.T) {
	for _, id := range []string{TypeRestart, TypeScaleOverride, TypeRotateSecret, TypePause, TypeResume, TypeBreakGlass} {
		ty, ok := TypeByID(id)
		if !ok || !IsDay2(id) {
			t.Fatalf("%s is not registered as a day-2 type", id)
		}
		if ty.Facet == FacetPointer || ty.Facet == FacetSource || ty.Facet == FacetProvision {
			t.Errorf("%s changes the %s facet; a day-2 type never moves a pointer, a source or a provision", id, ty.Facet)
		}
	}
	bg, _ := TypeByID(TypeBreakGlass)
	if !strings.Contains(strings.ToLower(bg.Description), "the only way to elevate; never edit rbac directly") {
		t.Errorf("break-glass description = %q", bg.Description)
	}
	if MayRaise(TypeBreakGlass, ClassAgent, false) || MayRaise(TypeResume, ClassAgent, false) {
		t.Error("an agent may not ask for break-glass or resume delivery")
	}
}

func TestAdmitDay2ClosedParameters(t *testing.T) {
	cases := []struct {
		name string
		spec OperationSpec
		code string
	}{
		{"restart takes no replicas", OperationSpec{Type: TypeRestart, Params: Params{Replicas: int32p(2)}}, "ParameterNotDeclared"},
		{"restart takes no target digest", OperationSpec{Type: TypeRestart, Params: Params{To: "sha256:x"}}, "ParameterNotDeclared"},
		{"scale needs expiresAt", OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(3)}}, "ParameterRequired"},
		{"scale needs a reason", OperationSpec{Type: TypeScaleOverride, Params: Params{Replicas: int32p(3), ExpiresAt: "2026-12-02T12:00:00Z"}}, "ParameterRequired"},
		{"scale past expiry", OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(3), ExpiresAt: "2026-12-01T12:00:00Z"}}, "ParameterOutOfRange"},
		{"scale over a week", OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(3), ExpiresAt: "2026-12-20T12:00:00Z"}}, "ParameterOutOfRange"},
		{"scale past 1000 replicas", OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(1001), ExpiresAt: "2026-12-02T12:00:00Z"}}, "ParameterOutOfRange"},
		{"scale below zero", OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(-1), ExpiresAt: "2026-12-02T12:00:00Z"}}, "ParameterOutOfRange"},
		{"scale ok", OperationSpec{Type: TypeScaleOverride, Reason: "load", Params: Params{Replicas: int32p(3), ExpiresAt: "2026-12-02T12:00:00Z"}}, ""},
		{"rotate a key names its claim", OperationSpec{Type: TypeRotateSecret, Params: Params{Key: "password"}}, "ParameterRequired"},
		{"rotate every key of a claim", OperationSpec{Type: TypeRotateSecret, Params: Params{Claim: "db"}}, ""},
		{"rotate every secret of the service", OperationSpec{Type: TypeRotateSecret}, ""},
		{"break-glass role from the fixed list", OperationSpec{Type: TypeBreakGlass, Reason: "incident", Params: Params{Namespace: "shop", Role: "cluster-admin", Minutes: 10}}, "ParameterOutOfRange"},
		{"break-glass within the window", OperationSpec{Type: TypeBreakGlass, Reason: "incident", Params: Params{Namespace: "shop", Role: "edit", Minutes: 61}}, "ParameterOutOfRange"},
		{"break-glass no shorter than the apiserver's shortest token", OperationSpec{Type: TypeBreakGlass, Reason: "incident", Params: Params{Namespace: "shop", Role: "edit", Minutes: 9}}, "ParameterOutOfRange"},
		{"break-glass only in the Stage's namespace", OperationSpec{Type: TypeBreakGlass, Reason: "incident", Params: Params{Namespace: "kube-system", Role: "edit", Minutes: 10}}, "ParameterOutOfRange"},
		{"break-glass ok", OperationSpec{Type: TypeBreakGlass, Reason: "incident", Params: Params{Namespace: "shop", Role: "edit", Minutes: 10}}, ""},
		{"a promote is not day-2", OperationSpec{Type: TypePromote, Params: Params{Replicas: int32p(1)}}, ""},
	}
	for _, c := range cases {
		got := AdmitDay2(c.spec, "shop", day2Now, 60)
		if code, _, _ := strings.Cut(got, ":"); code != c.code && (c.code != "" || got != "") {
			t.Errorf("%s: AdmitDay2 = %q, want code %q", c.name, got, c.code)
		}
	}
	off := AdmitDay2(OperationSpec{Type: TypeBreakGlass, Reason: "x", Params: Params{Namespace: "shop", Role: "edit", Minutes: 10}}, "shop", day2Now, 0)
	if !strings.HasPrefix(off, "NotPermitted:") {
		t.Errorf("break-glass while off = %q", off)
	}
}

func day2Plan_(class ActorClass, spec OperationSpec, status StageStatus) Plan {
	spec.Stage, spec.Facet = "shop-prod", func() string { ty, _ := TypeByID(spec.Type); return ty.Facet }()
	return PlanFor(context.Background(), PlanInput{Spec: spec, Stage: StageSpec{Service: ServiceRef{Name: "shop"}}, Status: status,
		Namespace: "shop", Class: class, Now: day2Now, BreakGlassMinutes: 60})
}

func TestDay2AgentPreparesPersonApproves(t *testing.T) {
	restart := OperationSpec{Type: TypeRestart, Reason: "a stuck pod"}
	if p := day2Plan_(ClassHuman, restart, StageStatus{}); p.Predicted != PredictProceeds {
		t.Errorf("a person's restart = %s, want it to proceed", p.Predicted)
	}
	if p := day2Plan_(ClassAgent, restart, StageStatus{}); p.Predicted != PredictHeld || !p.Floor.Human {
		t.Errorf("an agent's restart = %s, want it held for a person", p.Predicted)
	}
	bg := OperationSpec{Type: TypeBreakGlass, Reason: "incident 42", Params: Params{Namespace: "shop", Role: "edit", Minutes: 15}}
	if p := day2Plan_(ClassHuman, bg, StageStatus{}); p.Predicted != PredictHeld || !strings.Contains(p.Question, "Elevate to edit in shop for 15 minutes") {
		t.Errorf("a break-glass = %s %q, want it held for another person", p.Predicted, p.Question)
	}
}

func TestPausedStageRefusesDelivery(t *testing.T) {
	paused := StageStatus{PausedReason: "op-1: incident", Level: LevelAdvise}
	p := day2Plan_(ClassHuman, OperationSpec{Type: TypePromote, Params: Params{To: "sha256:" + strings.Repeat("a", 64)}}, paused)
	if p.Predicted != PredictRejected || !strings.HasPrefix(strings.Join(p.Conflicts, ""), "Paused:") {
		t.Errorf("a promote on a paused Stage = %s %v, want Paused", p.Predicted, p.Conflicts)
	}
	if p := day2Plan_(ClassHuman, OperationSpec{Type: TypeRestart, Reason: "a stuck pod"}, paused); p.Predicted == PredictRejected {
		t.Errorf("a restart on a paused Stage is refused: %v", p.Conflicts)
	}
	s := StageStatus{}
	ApplyEffects(&s, "op-1", "u1", OperationSpec{Type: TypePause, Reason: "incident"}, OperationStatus{}, Conclusion{Outcome: Succeeded})
	if s.PausedReason != "op-1: incident" || AutoPromoteHold(StageSpec{StartLevel: LevelAutonomous}, s) == "" {
		t.Errorf("after a pause: %+v", s)
	}
	ApplyEffects(&s, "op-2", "u2", OperationSpec{Type: TypeResume}, OperationStatus{}, Conclusion{Outcome: Succeeded})
	if s.PausedReason != "" {
		t.Errorf("after a resume: %+v", s)
	}
}

func TestUnplannedWrite(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	writes := []FieldWrite{
		{Manager: "argocd-controller", Time: at(50)},
		{Manager: "kubectl-edit", Time: at(30)},
		{Manager: "kubectl-scale", Subresource: "scale", Time: at(40)},
		{Manager: "kubectl", Subresource: "status", Time: at(55)},
		{Manager: "pacto-operator", Time: at(60)},
	}
	if w, possible, ok := UnplannedWrite(writes, t0, nil, nil); !ok || possible || w.Manager != "kubectl-scale" {
		t.Fatalf("newest hand edit: %+v %v %v", w, possible, ok)
	}
	if w, _, ok := UnplannedWrite(writes, t0, seenAt(at(35), "kubectl-edit"), []time.Time{at(39)}); ok {
		t.Fatalf("a hand edit right after a workload operation is planned, got %+v", w)
	}
	if w, _, ok := UnplannedWrite(writes, t0, nil, []time.Time{at(-120), at(45)}); !ok || w.Manager != "kubectl-scale" {
		t.Fatalf("an operation long before or after the edit does not plan it: %+v %v", w, ok)
	}
	if _, _, ok := UnplannedWrite(writes, t0, seenAt(at(40), "kubectl-scale"), nil); ok {
		t.Fatal("a write already seen is reported once")
	}
	if _, _, ok := UnplannedWrite(writes, at(41), nil, nil); ok {
		t.Fatal("a write before the Stage's creation is not a change without a plan")
	}
}

// TestUnplannedWriteSameSecond: creationTimestamp and managedFields times
// are whole seconds, so a hand write in the Stage's creation second cannot
// be ordered against it. It is reported as possible, for a person, never
// dropped; a second later it is confirmed; an excluded manager or status
// write in that second is still not reported, and once that second was
// reported it is not reported again.
func TestUnplannedWriteSameSecond(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name           string
		w              FieldWrite
		prev           *UnplannedChange
		possible, want bool
	}{
		{"hand edit in the creation second", FieldWrite{Manager: "kubectl-edit", Time: created}, nil, true, true},
		{"the workload's creation in that second", FieldWrite{Manager: "kubectl-create", Time: created}, nil, true, true},
		{"hand edit a second later", FieldWrite{Manager: "kubectl-edit", Time: created.Add(time.Second)}, nil, false, true},
		{"applier in the creation second", FieldWrite{Manager: "argocd-controller", Time: created}, nil, false, false},
		{"Pacto in the creation second", FieldWrite{Manager: "pacto-operator", Time: created}, nil, false, false},
		{"status write in the creation second", FieldWrite{Manager: "kubectl", Subresource: "status", Time: created}, nil, false, false},
		{"creation second already reported", FieldWrite{Manager: "kubectl-edit", Time: created}, seenAt(created, "kubectl-edit"), false, false},
		{"another manager in the reported creation second", FieldWrite{Manager: "kubectl-scale", Time: created}, seenAt(created, "kubectl-edit"), true, true},
		{"creation second older than the last report", FieldWrite{Manager: "kubectl-scale", Time: created}, seenAt(created.Add(time.Second), "kubectl-edit"), false, false},
	} {
		w, possible, ok := UnplannedWrite([]FieldWrite{tc.w}, created, tc.prev, nil)
		if ok != tc.want || possible != tc.possible || ok && w != tc.w {
			t.Errorf("%s: got %+v possible=%v ok=%v, want possible=%v ok=%v", tc.name, w, possible, ok, tc.possible, tc.want)
		}
	}
}

// seenAt is a reported change without a plan at t by manager, from a status
// written before Reported.
func seenAt(t time.Time, manager string) *UnplannedChange {
	return &UnplannedChange{Manager: manager, At: t.UTC().Format(time.RFC3339)}
}

// TestUnplannedWriteEachManagerOnce: two hand writes by different managers
// in one second are distinct writes, each reported once, one per resync;
// Reported keeps only the newest second's managers, so a resync reports
// neither again and the status stays bounded.
func TestUnplannedWriteEachManagerOnce(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t1 := created.Add(time.Minute)
	writes := []FieldWrite{{Manager: "kubectl-edit", Time: t1}, {Manager: "kubectl-scale", Time: t1}}
	var prev *UnplannedChange
	var got []string
	for range 3 {
		w, _, ok := UnplannedWrite(writes, created, prev, nil)
		if !ok {
			break
		}
		got = append(got, w.Manager)
		prev = prev.Next(w, "Deployment orders", "op-"+w.Manager, "")
	}
	if !slices.Equal(got, []string{"kubectl-edit", "kubectl-scale"}) || !slices.Equal(prev.Reported, got) {
		t.Fatalf("each manager reported once: %v, reported %v", got, prev.Reported)
	}
	t2 := t1.Add(time.Second)
	next := prev.Next(FieldWrite{Manager: "kubectl-edit", Time: t2}, "Deployment orders", "op-3", "")
	if !slices.Equal(next.Reported, []string{"kubectl-edit"}) || next.At != t2.Format(time.RFC3339) {
		t.Fatalf("a newer second keeps only its own managers: %+v", next)
	}
	if at, seen := (&UnplannedChange{Manager: "kubectl-edit", At: "garbled"}).Seen(); !at.IsZero() || seen != nil {
		t.Fatalf("an unreadable At has seen nothing: %v %v", at, seen)
	}
}

// TestRotateSecretFollowsTheClaimsProducer (coherence C6, producers x
// per-cluster identity x day-2): a rotate-secret reads the revision the
// Stage runs. A claim whose producers give the workload a cloud identity
// (each cluster's own) and no keys has no secret to rotate, and a key the
// producers do not output is not one; both are refused with
// ParameterOutOfRange. A listed key passes, a control-plane offering's keys
// in its secrets-store pass, and a running revision Pacto could not read
// refuses nothing.
func TestRotateSecretFollowsTheClaimsProducer(t *testing.T) {
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}, Status: StageStatus{Pointer: dA}}
	running := func(file string) Revision {
		return consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), "producers: {staging: "+pgProducer+"}\n"+file))
	}
	rotate := func(claim, key string) OperationSpec {
		return OperationSpec{Type: TypeRotateSecret, Stage: stage.Metadata.Name, Facet: FacetSecret, Params: Params{Claim: claim, Key: key}}
	}
	for _, tc := range []struct {
		name, file, key string
		run             *Revision
		code            string
	}{
		{"identity output", "outputs: {identity: {serviceAccountField: spec.sa}}\n", "password", nil, "ParameterOutOfRange"},
		{"key the producers do not output", "outputs: {keys: [host, password]}\n", "token", nil, "ParameterOutOfRange"},
		{"listed key", "outputs: {keys: [host, password]}\n", "password", nil, ""},
		{"control-plane keys in a secrets-store", "rendersOn: control-plane\noutputs: {keys: [password], secretStore: oci://reg.example/offerings/vault@" + c1 + "}\n", "password", nil, ""},
		{"no producers file", "", "password", func() *Revision { r := consumer(c2, "", offeringRef(c3, pgSchema, false)); return &r }(), ""},
		{"unreadable running revision", "", "password", &Revision{Digest: dA, Err: "registry down"}, ""},
		{"claim that names no offering", "outputs: {identity: {serviceAccountField: spec.sa}}\n", "cache/password", nil, ""},
	} {
		src := &fakeSources{to: running(tc.file)}
		if tc.run != nil {
			src.to = *tc.run
		}
		claim, key, ok := strings.Cut(tc.key, "/")
		if !ok {
			claim, key = "database", tc.key
		}
		in, err := AssemblePlanInput(context.Background(), src, rotate(claim, key), stage, ClassHuman, day2Now, false)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		p := PlanFor(context.Background(), in)
		got := ""
		if p.Predicted == PredictRejected {
			got, _, _ = strings.Cut(strings.Join(p.Conflicts, ""), ":")
		}
		if got != tc.code {
			t.Errorf("%s: %s %v, want code %q", tc.name, p.Predicted, p.Conflicts, tc.code)
		}
	}
}

// TestRotationOf names one key, every key of a claim or every secret.
func TestRotationOf(t *testing.T) {
	for _, c := range []struct {
		p    Params
		want string
	}{
		{Params{Key: "password", Claim: "db"}, "password of db"},
		{Params{Claim: "db"}, "every key of db"},
		{Params{}, "every secrets-store secret of pay"},
	} {
		if got := RotationOf(c.p, "pay"); got != c.want {
			t.Errorf("RotationOf(%+v) = %q, want %q", c.p, got, c.want)
		}
	}
}

// TestRotateSecretRecordHasNoValue pins S-26: a rotate-secret names a claim
// and a key, never a value. A caller that sends a value along has it dropped
// at decode, so the signed operation record never carries it.
func TestRotateSecretRecordHasNoValue(t *testing.T) {
	const canary = "rotated-canary-9f2c"
	var spec OperationSpec
	raw := `{"type":"rotate-secret","stage":"invoices-staging","params":{"claim":"database","key":"password","value":"` + canary + `","newValue":"` + canary + `"}}`
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		t.Fatal(err)
	}
	rec := NewOperationRecord(RecordInput{Operation: OperationObject{Spec: spec}})
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), canary) {
		t.Fatalf("the rotate-secret record carries the value: %s", b)
	}
	if spec.Params.Key != "password" {
		t.Fatalf("the claim and key travel: %+v", spec.Params)
	}
}

// boundSources is a plan's sources that read the room a namespace's pod
// quota leaves (ReplicaBound), or none.
type boundSources struct {
	fakeSources
	room int
	read bool
}

func (b *boundSources) ReplicaMax(context.Context, StageObject) (int, bool) { return b.room, b.read }

// TestScaleOverridePastTheQuotaRoom (R15-09): a scale-override past what
// the pod quota leaves room for is refused by the plan with the bound
// AdmitDay2 words, the one rule the dialog shows; with no quota read the
// operation's own bound stands.
func TestScaleOverridePastTheQuotaRoom(t *testing.T) {
	scale := func(n int32) OperationSpec {
		return OperationSpec{Type: TypeScaleOverride, Reason: "the sale", Params: Params{Replicas: &n, ExpiresAt: day2Now.Add(time.Hour).Format(time.RFC3339)}}
	}
	plan := func(src PlanSources, n int32) Plan {
		in, err := AssemblePlanInput(context.Background(), src, scale(n), StageObject{}, ClassHuman, day2Now, false)
		if err != nil {
			t.Fatal(err)
		}
		return PlanFor(context.Background(), in)
	}
	if p := plan(&boundSources{room: 10, read: true}, 15); p.Predicted != PredictRejected || p.Conflicts[0] != "ParameterOutOfRange: replicas must be between 0 and 10, not 15: the namespace's pod quota leaves room for no more" {
		t.Fatalf("past the room: %+v", p)
	}
	if p := plan(&boundSources{room: 10, read: true}, 10); p.Predicted == PredictRejected {
		t.Fatalf("at the room: %+v", p.Conflicts)
	}
	if p := plan(&boundSources{read: false}, 15); p.Predicted == PredictRejected {
		t.Fatalf("no quota read: %+v", p.Conflicts)
	}
	if p := plan(&fakeSources{}, 1001); p.Predicted != PredictRejected || p.Conflicts[0] != "ParameterOutOfRange: replicas must be between 0 and 1000, not 1001" {
		t.Fatalf("past the operation's bound: %+v", p)
	}
}

// TestDay2ReasonIsTheOneReasonRule (R15-forms): an operation a person or an
// agent raises that keeps a reason is refused without one, by the one reason
// rule, its message naming the reason parameter first; the controller's own
// operations say their own why.
func TestDay2ReasonIsTheOneReasonRule(t *testing.T) {
	for _, ty := range []string{TypeRestart, TypeFreeze, TypeUnfreeze, TypeScaleOverride, TypeBreakGlass} {
		p := day2Plan_(ClassHuman, OperationSpec{Type: ty}, StageStatus{})
		if p.Predicted != PredictRejected || len(p.Conflicts) != 1 || !strings.HasPrefix(p.Conflicts[0], "ReasonRequired: reason: Say why") {
			t.Errorf("%s with no reason: %s %v", ty, p.Predicted, p.Conflicts)
		}
	}
	if p := day2Plan_(ClassHuman, OperationSpec{Type: TypeRestart, Reason: strings.Repeat("x", 501)}, StageStatus{}); len(p.Conflicts) != 1 || !strings.HasPrefix(p.Conflicts[0], "ArgumentInvalid: reason: ") {
		t.Errorf("a reason past the bound: %v", p.Conflicts)
	}
	if p := day2Plan_(ClassController, OperationSpec{Type: TypeFreeze}, StageStatus{}); slices.ContainsFunc(p.Conflicts, func(c string) bool { return strings.HasPrefix(c, "ReasonRequired") }) {
		t.Errorf("the controller's freeze: %v", p.Conflicts)
	}
}

// TestDecisionNoteRefusal (R15-forms): a rejection is recorded with why, by
// the one reason rule; any other decision needs no note.
func TestDecisionNoteRefusal(t *testing.T) {
	if r := DecisionNoteRefusal(Reject, " "); r == nil || r.Code != "ReasonRequired" || r.Path != "note" {
		t.Fatalf("a rejection with no note: %+v", r)
	}
	if r := DecisionNoteRefusal(Reject, "readiness must reach 80 first"); r != nil {
		t.Fatalf("a rejection with a note: %+v", r)
	}
	if r := DecisionNoteRefusal(Approve, ""); r != nil {
		t.Fatalf("an approval: %+v", r)
	}
}
