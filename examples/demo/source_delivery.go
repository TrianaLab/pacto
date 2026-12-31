package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// The browser demo's delivery: an in-memory dashboard.DeliveryAPI over the
// payments story (examples/story). There is no cluster, no promoter and no
// registry. Every plan is delivery.PlanFor over the story's real contracts,
// every check after release is ContractVerdict or RuntimeVerdict over a fixed
// Pacto evaluation (the health check is a recorded verdict), every record is
// built by delivery.NewOperationRecord, signed with a key minted in the tab
// and read back with OpenRecord, FoldStream and the history, blame and undo
// assembly the CLI and the cluster dashboard use. What stands in for the
// promoter is the small lifecycle below: it moves the pointer, runs the
// checks and concludes. Nothing leaves the tab and a reload starts over.

// clusterID names the stream of every Stage here.
const clusterID = "browser-demo"

var personas = map[string]story.Persona{
	story.PayAgent.Name: story.PayAgent,
	story.Alice.Name:    story.Alice,
	story.Carol.Name:    story.Carol,
	story.Pat.Name:      story.Pat,
	story.Sam.Name:      story.Sam,
	story.Lena.Name:     story.Lena,
	storyAlice.Name:     storyAlice,
	viewer.Name:         viewer,
}

// viewer is the demo's view-only person (B7): signed in, on no team, with
// no update right anywhere. Every page reads for her; every change is
// refused NotAllowed, as the cluster's access review answers it.
var viewer = story.Persona{Name: "val", User: "val@example.com", Groups: []string{"pacto-viewers"}}

// viewOnly refuses p's change: the viewer may change nothing.
func viewOnly(p story.Persona) error {
	if p.Name != viewer.Name {
		return nil
	}
	return dashboard.Refuse(http.StatusForbidden, refusal.NotAllowed, "The person "+p.User+" may view and change nothing here; ask a person on the owning team")
}

// displayNames are the names the simulated identity provider gives.
var displayNames = map[string]string{story.PayAgent.Name: "pay-agent", story.Alice.Name: "Alice", story.Carol.Name: "Carol", story.Pat.Name: "Pat", story.Sam.Name: "Sam", story.Lena.Name: "Lena", storyAlice.Name: "Alice", viewer.Name: "Val"}

type stream struct {
	recs       []delivery.StoredRecord
	unreadable []string
}

type demoDelivery struct {
	// fleet is the dashboard's fleet read (wire), where a member request finds the published revision it delivers
	fleet func(context.Context) (*fleet.Query, error)
	// placed are the services whose Stages a member request placed (local): their published revisions plan as the
	// organization's do, over the revision the fleet read
	placed map[string]bool
	mu    sync.Mutex
	now   func() time.Time
	later func(func()) // runs the promoter's next step
	at    time.Time    // the clock while the story is replayed at load
	// shift moves the tab's clock onto the story's (story.Now at load), the
	// clock every demo plan judges by, for what a live change verifies.
	shift time.Duration

	org string // the organization profile (source_delivery_org.go)
	// mapPath is the default ladder's path of the platform map a person
	// published in the tab (applyMap); nil keeps the chart's ladder.
	mapPath []string
	persona string
	authAt  map[string]time.Time

	stages    []*delivery.StageObject
	ops       []*delivery.OperationObject
	approvals map[string]delivery.ApprovalSpec
	streams   map[string]*stream
	pins      map[string][]delivery.IdentityPin // the signed identity pins, by service, newest first
	// provisionRefused are the refused provisions the cluster's records
	// hold (source_provisioning.go).
	provisionRefused []dashboard.ProvisionRefusal
	// locked are the narrative bundles' revisions a Stage runs, by artifact
	// digest (flagship, source_delivery_org.go); written before the tab serves.
	locked map[string]delivery.Revision
	// refs resolves the configuration refs of a revision the promoter locks, so a
	// published one's offerings are read as a seeded one's are (cold test 6, B2);
	// nil resolves none
	refs validation.BundleResolver
	// released are the services a person published a version of in the
	// tab: the promoter carries it (release), the organization's tick
	// leaves them alone. delivers are what a person's approval of a held
	// promote of such a version runs, by operation UID.
	released map[string]bool
	// logs are the continuous logs the simulated cluster keeps, by the
	// claim's resource name: a database with a backup bucket starts its WAL
	// archive when the version that adds it first runs (cold test 11 B3), so
	// its recovery record starts then, never a week before.
	logs     map[string]fleet.ContinuousLog
	delivers map[string]func()
	// onDelivered is told, under the lock, that the Stage of service in env
	// now runs the published revision ref names; nil tells nobody.
	onDelivered func(env, service, ref string)
	// invalid are the errors the fleet's validator recorded on the revision
	// a contract ref names, the ones its status shows (cold test 11 B2): the
	// Pacto evaluation the contract gate reads then says Invalid, so the gate
	// and the status agree. nil finds none.
	invalid func(contractRef string) []delivery.FindingView
	// replaying is set while boot.js replays the browser's writes into this
	// engine: the promoter takes each step at once, so what it held after a
	// replayed publish is there when the approval of it replays
	replaying bool
	// still stops the promoter's clock at at while past replays a moment of the history
	still bool
	n     int
	// rolled counts the versions rolloutService published; rollLater runs
	// each of its steps (source_delivery_rollout.go).
	rolled    int
	rollLater func(func())

	key     ed25519.PrivateKey
	keyHint string
	// decided is told of each decision a person makes in the dashboard, under
	// the lock; the story world (source_story.go) records it.
	decided func(o *delivery.OperationObject, by string, decision delivery.Decision) error
	// proposed records who asked for an operation, as decided records who decided it
	proposed func(o *delivery.OperationObject, by string) error
	// recorded is told, under the lock, of each operation a person or an
	// agent asked for when it waits for a person (action held) and when it
	// concludes (its type, or refused); the Audit log records it
	// (demoAuditStore.operation), so every operation leaves a record.
	recorded func(o *delivery.OperationObject, svc, env, action string, at time.Time) error
	// emitting says every operation the promoter concludes writes its run
	// record into runs (emitRun), as the cluster's runstats emitter does; off
	// while the seeded history is built, whose records the story's run
	// records already hold.
	emitting bool
	runs     []stats.Entry

	// ladderBy and ladderAt are who confirmed the open ladder proposal in
	// the dashboard and when; empty until someone does.
	ladderBy, ladderAt string

	// views are the copies the reads hand out, made once per change: a
	// copy per Stage on every read was most of each answer's time on a
	// large fleet. changed drops them.
	views *demoViews
}

type demoViews struct {
	stages []delivery.StageObject
	ops    []delivery.OperationObject
}

// changed drops the views after the world moved.
func (d *demoDelivery) changed() { d.views = nil }

// snapshot is the views of the world as it is now, under the lock.
func (d *demoDelivery) snapshot() *demoViews {
	if d.views == nil {
		v := &demoViews{}
		for _, s := range d.stages {
			v.stages = append(v.stages, d.view(s))
		}
		for _, o := range d.ops {
			v.ops = append(v.ops, clone(*o))
		}
		d.views = v
	}
	return d.views
}

// newDemoDelivery replays the story up to the change that waits for a person
// (B5) and starts as pay-agent. later schedules each next step of the
// promoter, which then takes the lock; nil runs it at once, under the lock
// the caller holds.
func newDemoDelivery(now func() time.Time, later func(func())) (*demoDelivery, error) {
	_, key, _ := ed25519.GenerateKey(rand.Reader) // crypto/rand never fails
	sum := sha256.Sum256(key.Public().(ed25519.PublicKey))
	d := &demoDelivery{now: now, later: later, persona: story.PayAgent.Name, approvals: map[string]delivery.ApprovalSpec{},
		streams: map[string]*stream{}, released: map[string]bool{}, delivers: map[string]func(){}, key: key, keyHint: hex.EncodeToString(sum[:4])}
	t := now()
	d.shift = story.Now.Sub(t)
	d.authAt = map[string]time.Time{story.PayAgent.Name: t, story.Alice.Name: t.Add(-30 * time.Minute), story.Carol.Name: t.Add(-30 * time.Minute), story.Pat.Name: t.Add(-30 * time.Minute), story.Sam.Name: t.Add(-30 * time.Minute), story.Lena.Name: t.Add(-30 * time.Minute), storyAlice.Name: t}
	// The replay steps its clock 7 minutes per event, about 12 hours in all:
	// starting 13 hours back keeps every replayed event in the past, so the
	// newest is the newest in History.
	return d, d.replay(t.Add(-13 * time.Hour))
}

// KeyHint names the key the tab signs records with.
func (d *demoDelivery) KeyHint() string { return d.keyHint }

// SetPersona switches who the tab acts as; fresh signs them in again now.
func (d *demoDelivery) SetPersona(name string, fresh bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := personas[name]; !ok {
		return fmt.Errorf("no persona %q", name)
	}
	d.persona = name
	if fresh {
		d.authAt[name] = d.now()
	}
	return nil
}

// State is the simulated session: always signed in.
func (d *demoDelivery) State(*http.Request) dashboard.AuthState {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.caller()
	return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Name: displayNames[d.persona], Method: "oidc",
		User: c.User, Groups: c.Groups, AuthTime: c.AuthTime}
}

// ── the world ───────────────────────────────────────────────────────────

func stageKey(ns, name string) string { return ns + "/" + name }

func newStage(service, env string) *delivery.StageObject {
	s := &delivery.StageObject{Metadata: delivery.ObjectMeta{Name: service, Namespace: env, UID: "stage-" + env + "-" + service}}
	s.Spec = delivery.StageSpec{Service: delivery.ServiceRef{Name: service}, Environment: env, ApplyRef: delivery.ApplyRef{Name: service}}
	if service == "payments" || service == rampService { // these ship through Argo CD in Stages Pacto created; every other service through Flux
		s.Spec.ApplyRef.Kind = delivery.ApplierArgoCD
		managedStage(s)
	} else { // a Stage block a person published applied it
		s.Metadata.Labels = map[string]string{block.LabelBlock: service}
	}
	s.Spec.Gates.Impact.DeclaredConsumersOnly = true // every service in the story has a contract
	s.Spec.Gates.Verify.Checks = story.Checks(service, env)
	if env == story.Prod { // production judges each release for two hours (Delivery draws it as the soak gate)
		s.Spec.Gates.Verify.Window = "2h"
	}
	// the services the demo attaches signed vulnerability evidence to (source_vulnerabilities.go) refuse a critical
	// vulnerability on the way into production; the story's beats read no evidence, so their Stages leave the gate off
	if env == story.Prod && vulnGated[service] {
		s.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "critical"}
	}
	// Most simulated Stages have already climbed the autonomy ladder, so the
	// story's agent promotes plan as they would on a real autonomous Stage.
	// fraud is new and observes (replay).
	s.Status.Level = delivery.LevelAutonomous
	switch {
	case env == story.Test && service == "fraud": // fraud's GitOps feeds it through a Flux OCIRepository
		s.Spec.Candidates.OCIRepositoryRef = &delivery.LocalRef{Name: service + "-candidates"}
	case env == story.Test: // the promoter watches the registry and judges each publisher (source_delivery_trust.go)
		s.Spec.Candidates.Registry = &delivery.RegistryCandidates{}
	default:
		s.Spec.Candidates.UpstreamStage = &delivery.StageRef{Name: service, Namespace: story.Test}
	}
	return s
}

func (d *demoDelivery) stage(ns, name string) *delivery.StageObject {
	for _, s := range d.stages {
		if s.Metadata.Namespace == ns && s.Metadata.Name == name {
			return s
		}
	}
	return nil
}

func (d *demoDelivery) op(ns, name string) *delivery.OperationObject {
	for _, o := range d.ops {
		if o.Metadata.Namespace == ns && o.Metadata.Name == name {
			return o
		}
	}
	return nil
}

// versionOf is the version a digest carries, the story's or the
// organization's, "" when none does.
func versionOf(service, digest string) string {
	if v := storyVersionOf(service, digest); v != "" {
		return v
	}
	return orgVersionOf(service, digest)
}

// storyVersionOf is the story version a digest carries, "" when none does:
// only the story has contracts a story beat can plan with.
func storyVersionOf(service, digest string) string {
	for _, v := range storyVersions[service] {
		if story.ArtifactDigest(service, v) == digest {
			return v
		}
	}
	return ""
}

var storyVersions = map[string][]string{
	"payments":  {"2.3.0", "2.4.0", "2.4.1", "2.4.2", "2.4.3", "2.4.4", "3.0.0"},
	"checkout":  {"1.8.0", "1.9.0"},
	"orders":    {"1.4.0", "1.4.1"},
	"fraud":     {"1.0.0"},
	"pay-agent": {"1.0.0", "1.1.0"},
}

// uncontracted are the workloads the node agent saw call a service in an
// environment that have no contract, by "namespace/service": the cold start.
var uncontracted = map[string][]string{"test/payments": {"ledger-export"}}

func (d *demoDelivery) clock() time.Time {
	if d.still {
		return d.at
	}
	if !d.at.IsZero() {
		d.at = d.at.Add(7 * time.Minute)
		return d.at
	}
	return d.now()
}

// storyAt is when a demo operation that concluded at at verified, on the
// story's clock (story.Now), the clock every demo plan judges by, so a waves
// wait reads against the same clock it is planned on. The replay stamps its
// own clock and onStoryClock moves it once the replay ends.
func (d *demoDelivery) storyAt(at time.Time) time.Time {
	if !d.at.IsZero() {
		return at
	}
	return at.Add(d.shift)
}

// onStoryClock moves the verifiedAt the replay stamped by delta, so the
// replay ends at story.Now and what it verified lies before it.
func (d *demoDelivery) onStoryClock(delta time.Duration) {
	for _, s := range d.stages {
		if at, err := time.Parse(time.RFC3339, s.Status.VerifiedAt); err == nil {
			s.Status.VerifiedAt = stamp(at.Add(delta))
		}
	}
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// ── replay at load ──────────────────────────────────────────────────────

// ownPaths adds Stages whose paths differ from test then prod (SPEC 21: each
// Stage declares its own path).
func (d *demoDelivery) ownPaths() {
	// checkout forks from test into two more regions beside prod; audit-log has
	// one prod Stage fed straight by new artifacts; notification-worker's one
	// prod Stage is fed from another cluster's signed records. None of them takes
	// part in the story. audit-log's registry watch read a version signed by
	// a CI identity no rule covers, so a person is asked to confirm it.
	for _, region := range []string{"prod-eu", "prod-us"} {
		s := newStage("checkout", region)
		s.Status.Conditions = []delivery.Condition{ready}
		d.stages = append(d.stages, s)
	}
	// pay-agent forks from test into the same two regions, where it advises
	// (agentRegions). The promoter's watch of its prod-us applier keeps
	// failing, so it reports the Stage paused: the demo's one paused Stage,
	// on team payments, so the Delivery map a payments person opens draws it.
	for _, region := range []string{"prod-eu", "prod-us"} {
		s := newStage("pay-agent", region)
		s.Status.Conditions = []delivery.Condition{ready}
		if region == "prod-us" {
			s.Status.Conditions = append(s.Status.Conditions, pausedWatch)
		}
		d.stages = append(d.stages, s)
	}
	audit := newStage("audit-log", story.Prod)
	audit.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
	audit.Status.Conditions = []delivery.Condition{ready}
	notify := newStage("notification-worker", story.Prod)
	notify.Spec.Candidates = delivery.Candidates{UpstreamRecords: &delivery.RemoteStage{Repository: "registry.example/edge/records", Stream: "edge-cluster/staging/notification-worker"}}
	notify.Status.Conditions = []delivery.Condition{ready}
	d.stages = append(d.stages, audit, notify)
	d.rolloutStages()
	d.wavesStages()
}

// detectAppliers writes every Stage's status.applier, as the stage reconciler
// does before the promoter plans.
func (d *demoDelivery) detectAppliers(at time.Time) {
	for _, s := range d.stages {
		s.Status.Applier = adoptedApplier(s, at)
	}
}

// adoptedApplier is the status.applier the promoter's detection writes on s
// at at: its Deployment carries the marks of the Stage's own applier, an Argo
// CD tracking id naming the Stage's Application or the labels of a
// Kustomization that applies the Stage's OCIRepository. AdoptApplier judges
// them, so the state follows the applyRef by construction.
func adoptedApplier(s *delivery.StageObject, at time.Time) *delivery.ApplierStatus {
	ns, svc := s.Metadata.Namespace, s.Spec.Service.Name
	o := workloadmanager.Object{Group: "apps", Kind: "Deployment", Namespace: ns, Name: svc}
	in := delivery.ApplierInput{Namespace: ns, Service: svc, Ref: s.Spec.ApplyRef, Now: at}
	if s.Spec.ApplyRef.Kind == delivery.ApplierArgoCD {
		o.Annotations = map[string]string{"argocd.argoproj.io/tracking-id": ns + "_" + s.Spec.ApplyRef.Name + ":apps/Deployment:" + ns + "/" + svc}
		in.Values = selectedValues(s)
	} else {
		o.Labels = map[string]string{"kustomize.toolkit.fluxcd.io/name": svc, "kustomize.toolkit.fluxcd.io/namespace": ns}
		var k delivery.KustomizationView
		k.Metadata.Namespace, k.Metadata.Name = ns, svc
		k.Spec.SourceRef.Kind, k.Spec.SourceRef.Name = delivery.ApplierFlux, s.Spec.ApplyRef.Name
		in.Kustomizations = []delivery.KustomizationView{k}
	}
	in.Targets = []delivery.ApplierTarget{{Workload: "Deployment " + svc, Manager: workloadmanager.Detect(o)}}
	a := delivery.AdoptApplier(in)
	return &a
}

// selectedValues is the values file the Argo CD Application of Stage s
// selects, as SelectedValues reads it: its Helm source names the values file
// of the Stage's environment.
func selectedValues(s *delivery.StageObject) string {
	env := s.Spec.Environment
	app := map[string]any{"spec": map[string]any{"source": map[string]any{"helm": map[string]any{"valueFiles": []any{"values-" + env + ".yaml"}}}}}
	return delivery.SelectedValues(s.Spec.ApplyRef, app, nil, s.Metadata.Namespace, env).File
}

// demoCorrelation is the change ticket B1's promote to prod carries, so the
// history's correlation filter has a change to find.
const demoCorrelation = "CHG-2041"

// ready is the Ready condition the stage reconciler writes on a Stage that
// can promote (candidateReady).
var ready = delivery.Condition{Type: delivery.ConditionReady, Status: "True", Reason: delivery.ConditionReady, Message: "the Stage can promote published versions"}

// pausedWatch is the DeliveryPaused the stage reconciler writes while its
// watch of the Stage's applier fails; it moves nothing in the cluster.
var pausedWatch = delivery.Condition{Type: delivery.ConditionDeliveryPaused, Status: "True", Reason: delivery.PausedWatchFailed,
	Message: "the watch of the Stage's applier keeps failing, so what the promoter sees here may be stale", LastTransitionTime: "2026-11-25T12:04:00Z"}

// storyStage is svc's Stage on env as the story starts: a stream with its
// record store on every service but fraud, which pacto init starts on
// observe, and on test the versions pacto publish published.
func (d *demoDelivery) storyStage(svc, env string) *delivery.StageObject {
	s := newStage(svc, env)
	if svc != "fraud" {
		s.Status.Stream = delivery.Stream{ID: clusterID + "/" + env + "/" + svc, Anchor: "registry.pacto.demo/story/records@sha256:" + svc + env, RegistryMode: "native"}
		s.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
		d.streams[stageKey(env, svc)] = &stream{}
	} else {
		// pacto init starts a new Stage on observe. On test, fraud's
		// team labelled the applyRef and asks for a proposal after one
		// verified version (the default is 10), so the demo can show one.
		s.Status.Level = delivery.LevelObserve
		s.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionReady, Status: "True", Reason: delivery.ReasonObserving}}
		if env == story.Test {
			s.Status.Conditions[0].Reason = delivery.ReasonObservingGuarded
			s.Spec.Autonomy.ProposeAfter = 1
		}
	}
	if env == story.Test {
		for _, v := range storyVersions[svc] {
			if v != "2.4.3" { // refused by the version rule (B4), so never published
				delivery.Publish(&s.Status, story.ArtifactDigest(svc, v)) // the registry watch read it
			}
		}
	}
	return s
}

// replay builds the world the guided path starts from: every Stage, what
// pacto publish published, and the story's beats up to B4 played through the
// same plan and lifecycle as a live change, then the agent beat, the re-checks
// after release and a held promote on a frozen Stage. fraud is new:
// its Stages observe and its history is read from status only, as on a
// cluster without the recorder. The payments test stream holds a deliberate
// gap and a record signed by a key nobody trusts.
func (d *demoDelivery) replay(start time.Time) error {
	d.at = start
	defer func() { d.onStoryClock(story.Now.Sub(d.at)); d.at = time.Time{} }()
	for _, svc := range []string{"checkout", "fraud", "orders", "pay-agent", "payments"} {
		for _, env := range []string{story.Test, story.Prod} {
			d.stages = append(d.stages, d.storyStage(svc, env))
		}
	}
	d.ownPaths()
	d.selfStages()
	d.detectAppliers(start)
	// Placed before the story starts.
	for _, p := range []struct{ svc, env, v string }{
		{"payments", story.Test, "2.3.0"}, {"payments", story.Prod, "2.3.0"},
		{"checkout", story.Test, "1.8.0"}, {"checkout", story.Prod, "1.8.0"},
		{"checkout", "prod-eu", "1.8.0"}, {"checkout", "prod-us", "1.8.0"},
	} {
		d.delivered(d.stage(p.env, p.svc), story.ArtifactDigest(p.svc, p.v), start)
	}
	// pactify: GitOps applied fraud 1.0.0 in test, and Pacto only noted what
	// it would have done.
	if err := d.observe(story.Test, "fraud", "1.0.0"); err != nil {
		return err
	}
	steps := []struct{ svc, env, to string }{
		{"payments", story.Test, "2.4.0"}, // B1 in test
		{"payments", story.Prod, "2.4.0"}, // B1 under change ticket demoCorrelation, then the health check fails, B2 rolls it back and prod steps down
		{"payments", story.Test, "2.4.1"}, // the environment beat: 2.4.1 declares test values only
		{"payments", story.Prod, "2.4.1"}, // so prod holds it for team payments, who reject it
		{"payments", story.Test, "2.4.2"}, // B3: the claim check fails, and test steps down
		{"checkout", story.Test, "1.9.0"},
		{"payments", story.Test, "3.0.0"}, // B4: the signed 3.0.0, which ledger-export's missing contract holds
		{"orders", story.Test, "1.4.0"},
		{"pay-agent", story.Test, "1.0.0"}, // the agent beat: 1.0.0 passes its evals
		{"pay-agent", story.Prod, "1.0.0"},
		{"pay-agent", story.Test, "1.1.0"}, // and 1.1.0 passes 1 of 2, rolls back and steps test down
	}
	for _, s := range steps {
		req := delivery.Request{Namespace: s.env, Stage: s.svc, To: story.ArtifactDigest(s.svc, s.to),
			CorrelationID: map[string]string{"payments/" + story.Prod + "/2.4.0": demoCorrelation}[s.svc+"/"+s.env+"/"+s.to],
			OnBehalfOf:    story.Dana.User}
		o, _, err := d.propose(req, story.PayAgent)
		if err != nil {
			return err
		}
		d.decideHeld(o, s.to)
		if s.svc == "orders" && s.to == "1.4.0" { // the promoter carries it on into prod, which takes everything test verified
			d.delivered(d.stage(story.Prod, "orders"), req.To, d.at)
		}
		if s.to == "2.4.2" {
			d.gapAndStranger(d.stage(s.env, s.svc))
		}
	}
	d.recheck()
	if err := d.frozenHeld(); err != nil {
		return err
	}
	for _, s := range d.stages {
		s.Status.Proposal = d.proposal(s)
	}
	d.storyStages()
	d.watchRegistry()
	d.raiseRamp()
	d.heldEnvironmentDelete()
	// Last, so every operation named above keeps its number: orders 1.4.1 verifies in test with its load test not done,
	// so its promote into prod is what the readiness gate holds (the newest candidate prod cannot take).
	o, _, err := d.propose(delivery.Request{Namespace: story.Test, Stage: "orders", To: story.ArtifactDigest("orders", "1.4.1"), OnBehalfOf: story.Dana.User}, story.PayAgent)
	if err != nil {
		return err
	}
	d.decideHeld(o, "1.4.1")
	d.recheck()     // the re-check after release is about the version test runs now
	d.stackStages() // last, so every Stage above keeps its place (source_canvas_stacks.go)
	return nil
}

// storyLadder is the refunds story's environments, in promotion order.
// prod, the platform map's one name for production (unified audit round 1, U11): never a second production beside it
var storyLadder = []string{"dev", "staging", story.Prod}

// storyStages adds the refunds story's Stages beside the payments story's:
// payments-api and refunds-worker each climb dev, staging and production.
// Dev takes versions from the registry and each later Stage from the one
// before. Dev and staging ship on their own after their checks; production
// holds every promote for a person. Each Stage sits in the namespace named
// after its environment, as every Stage here does. They run no version yet.
func (d *demoDelivery) storyStages() {
	for _, svc := range []string{"payments-api", "refunds-worker"} {
		for i, env := range storyLadder {
			s := newStage(svc, env)
			s.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
			if i > 0 {
				s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: svc, Namespace: storyLadder[i-1]}}
			}
			s.Spec.Approval.Always = env == story.Prod
			s.Status.Stream = delivery.Stream{ID: clusterID + "/" + env + "/" + svc, Anchor: "registry.example/story/records@sha256:" + svc + env, RegistryMode: "native"}
			s.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
			s.Status.Applier = adoptedApplier(s, d.clock())
			d.streams[stageKey(env, svc)] = &stream{}
			d.stages = append(d.stages, s)
		}
	}
}

// rampService is the simulated service whose Stages Pacto created from the
// installation ladder and that earned the service-wide raise: it takes no
// part in the story, and team payments answers for it.
const rampService = "receipts"

// raiseRamp places receipts' Stages: both start autonomous with every
// promote held for a person. The promoter raises a service-wide raise only
// once delivery.ProposeRamp finds it earned (the operator's maybeRaiseRamp),
// planned by delivery.PlanFor; receipts has no story contract and no
// verified promotes, so it earns none and nothing is raised.
// ponytail: give receipts a contract and a verified history to show the raise.
func (d *demoDelivery) raiseRamp() {
	for _, env := range []string{story.Test, story.Prod} {
		s := newStage(rampService, env)
		s.Spec.Approval.Always = true
		if env == story.Test { // fed through a Flux OCIRepository, so no registry watch judges it
			s.Spec.Candidates = delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: rampService + "-candidates"}}
		}
		s.Status.Stream = delivery.Stream{ID: clusterID + "/" + env + "/" + rampService, Anchor: "registry.pacto.demo/story/records@sha256:" + rampService + env, RegistryMode: "native"}
		s.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
		s.Status.Applier = adoptedApplier(s, d.clock())
		d.streams[stageKey(env, rampService)] = &stream{}
		d.stages = append(d.stages, s)
	}
	anchor, prod := d.stage(story.Test, rampService), d.stage(story.Prod, rampService)
	stages := make([]delivery.StageObject, 0, len(d.stages))
	for _, s := range d.stages {
		stages = append(stages, *s)
	}
	owned := func(s delivery.StageObject) bool {
		return s.Metadata.Labels[delivery.ManagedLabel] == delivery.ManagedBy
	}
	running := d.Describe(context.Background(), prod, prod.Status.Pointer)
	var c *contract.Contract
	if running.Bundle != nil {
		c = running.Bundle.Contract
	}
	prop := delivery.ProposeRamp(anchor.Spec.Service, stages, owned, []string{story.Prod}, c, d.now())
	if len(prop.Blockers) > 0 {
		return
	}
	spec := delivery.OperationSpec{Type: delivery.TypeAutonomyRamp, Stage: rampService, Facet: delivery.FacetRamp,
		Params: delivery.Params{Stages: prop.Stages}, Reason: delivery.RampQuestion(rampService, prop), Actor: delivery.Actor{User: story.Promoter.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, anchor.Spec)
	p := delivery.PlanFor(context.Background(), delivery.PlanInput{Spec: spec, Stage: anchor.Spec, Status: anchor.Status, Class: delivery.ClassController,
		Stages: stages, ProductionEnvironments: []string{story.Prod}, Owned: owned, Now: d.now(), Running: prod.Status.Pointer})
	d.admit(anchor, spec, p, delivery.ObjectMeta{Namespace: story.Test, Name: rampService + "-ramp-0a1b2c3d4e", UID: "op-ramp-" + rampService}, d.now().Add(-10*time.Minute))
}

// applyRamp is the promoter concluding an approved service-wide raise: each
// listed Stage stops asking a person for every promote, production keeps it.
func (d *demoDelivery) applyRamp(o *delivery.OperationObject) {
	for _, k := range o.Spec.Params.Stages {
		ns, name, _ := strings.Cut(k, "/")
		d.stage(ns, name).Spec.Approval.Always = false
	}
	o.Status.Question = ""
	o.Status.Reason = "AutonomyRaised: " + d.stage(o.Metadata.Namespace, o.Spec.Stage).Spec.Service.Name + " automatic on " +
		strings.Join(o.Spec.Params.Stages, ", ") + "; production keeps approval"
	d.conclude(o, delivery.Succeeded, "")
}

// recheck is the promoter's re-check after release (the operator's
// StageReconciler.recheck), once, a tick after the replay: on each Stage
// whose running version an operation shipped that concluded Succeeded and
// verified, with nothing in flight, the checks run again and the Stage
// records them as lastCheck with the Watched condition. Every re-check in the
// story passes; a failed one would roll back or freeze (recheckFailed).
func (d *demoDelivery) recheck() {
	at := d.clock() // one pass of the stage reconciler, one moment
	for _, st := range d.stages {
		s, ns, name := st.Status, st.Metadata.Namespace, st.Metadata.Name
		i := slices.IndexFunc(d.ops, func(o *delivery.OperationObject) bool { return o.Metadata.UID == s.LastOp })
		inFlight := slices.ContainsFunc(d.ops, func(o *delivery.OperationObject) bool {
			return o.Metadata.Namespace == ns && o.Spec.Stage == name && o.Status.Phase != delivery.PhaseConcluded
		})
		if s.Frozen || i < 0 || inFlight {
			continue
		}
		if o := d.ops[i]; o.Status.Outcome != delivery.Succeeded || o.Status.Verification != delivery.Verified || o.Spec.Params.To != s.Pointer {
			continue
		}
		check := &delivery.Recheck{Operation: s.LastOp, Digest: s.Pointer, At: stamp(at),
			Verdicts: d.checks(ns, name, s.Pointer, delivery.GateInput{OperationUID: s.LastOp, Facet: delivery.FacetPointer}, at)}
		st.Status.LastCheck = check
		st.Status.Conditions, _ = delivery.SetCondition(st.Status.Conditions, watched(check), at)
	}
}

// watched is the Watched condition a re-check sets, as the operator words it.
func watched(check *delivery.Recheck) delivery.Condition {
	c := delivery.Condition{Type: delivery.ConditionWatched, Status: "True", Reason: "Rechecked", Message: "the running version passed its re-check at " + check.At}
	if delivery.Worst(check.Verdicts) != delivery.Pass {
		var why []string
		for _, v := range check.Verdicts {
			if v.Result != delivery.Pass {
				why = append(why, v.Gate+": "+v.Message)
			}
		}
		c.Status, c.Reason, c.Message = "False", "RecheckUnknown", "nothing watches the running version: its re-check is Unknown: "+strings.Join(why, "; ")
	}
	return c
}

// frozenHeld freezes checkout in prod-us, a region that advises, and raises
// the promote of the version test offers there: a person of team checkout
// approves it, and once approved it still waits until a person unfreezes the
// Stage. Then pay-agent raises its regional promotes (agentRegions).
func (d *demoDelivery) frozenHeld() error {
	st := d.stage("prod-us", "checkout")
	st.Status.Level = delivery.LevelAdvise
	if err := d.freeze(st, story.Alice, "while the prod-us payment database fails over"); err != nil {
		return err
	}
	_, _, err := d.propose(delivery.Request{Namespace: "prod-us", Stage: "checkout", To: story.ArtifactDigest("checkout", "1.9.0"),
		Reason: "checkout 1.9.0 passed test", OnBehalfOf: story.Dana.User}, story.PayAgent)
	if err != nil {
		return err
	}
	return d.agentRegions()
}

// agentRegions has pay-agent promote the version test runs into the two
// regions beside prod, where its Stages advise: each promote waits at the
// gate for a person of team payments, so alice has a change on the map to
// approve and one to hold.
func (d *demoDelivery) agentRegions() error {
	for _, region := range []string{"prod-eu", "prod-us"} {
		d.stage(region, "pay-agent").Status.Level = delivery.LevelAdvise
		if _, _, err := d.propose(delivery.Request{Namespace: region, Stage: "pay-agent", To: story.ArtifactDigest("pay-agent", "1.0.0"),
			Reason: "pay-agent 1.0.0 passed test", OnBehalfOf: story.Dana.User}, story.PayAgent); err != nil {
			return err
		}
	}
	return nil
}

// decideHeld is alice's answer to a replayed change the plan held.
func (d *demoDelivery) decideHeld(o *delivery.OperationObject, to string) {
	switch {
	case o.Status.Phase != delivery.PhaseHeld:
	case to == "2.4.1":
		// alice signs this one keyless from her CLI, so the record shows both signers.
		d.decide(o, d.callerOf(story.Alice), delivery.Reject, "2.4.2 declares the prod values", "person")
	default:
		// Test auto-promotes only non-breaking changes since 2.4.2 failed,
		// and a workload with no contract calls payments: alice, on its
		// team, accepts that unknown.
		d.decide(o, d.callerOf(story.Alice), o.Status.Plan.Floor.Decision, "ledger-export only reads payment ids, which 3.0.0 keeps", "recorder")
	}
}

// delivered replays the delivery of digest on st at at, as events only:
// the registry watch read it (on a Stage fed by the registry or an
// OCIRepository), the promoter admitted the promote as delivery.PlanFor
// judged it, a person of the team it asked answered where it held, and its
// checks after release ran. pkg/delivery's transitions set the pointer, what
// verified and what is offered downstream; a plan that refuses it leaves the
// Stage as it was, a refusal on record. No run record: the story's hold
// what happened before the window. The caller holds the lock.
func (d *demoDelivery) delivered(st *delivery.StageObject, digest string, at time.Time) {
	emitting := d.emitting // the story's run records already hold what happened before the window
	d.emitting = false
	defer func() { d.emitting = emitting }()
	d.past(at, func() {
		if c := st.Spec.Candidates; c.UpstreamStage == nil && c.UpstreamRecords == nil {
			delivery.Publish(&st.Status, digest)
		}
		req := delivery.Request{Namespace: st.Metadata.Namespace, Stage: st.Metadata.Name, To: digest, Reason: "the promoter delivered it"}
		spec := delivery.OperationSpec{Type: delivery.TypePromote, Stage: st.Metadata.Name, Facet: delivery.FacetPointer, Reason: req.Reason,
			Params: delivery.Params{From: st.Status.Pointer, To: digest}, Actor: delivery.Actor{User: story.Promoter.User}}
		spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
		id := strings.TrimPrefix(digest, "sha256:")
		p := d.orgPlan(req, spec, st, story.Promoter)
		o := d.admit(st, spec, p, delivery.ObjectMeta{Namespace: st.Metadata.Namespace,
			UID:  "op-seed-" + st.Metadata.Namespace + "-" + st.Metadata.Name + "-" + id[:min(12, len(id))],
			Name: st.Metadata.Name + "-promote-" + id[:min(10, len(id))]}, d.clock())
		if o.Status.Phase == delivery.PhaseHeld { // a person of the team it asked answered
			d.decide(o, d.teamCaller(p.Floor.Owners), p.Floor.Decision, "", "recorder")
		}
	})
}

// teamCaller is a person of the first of teams (alice when none is asked),
// signed in, as the history before the demo's window names who answered.
func (d *demoDelivery) teamCaller(teams []string) delivery.Caller {
	if len(teams) == 0 {
		return d.callerOf(story.Alice)
	}
	team := contract.TeamName(teams[0])
	return delivery.Caller{Identity: delivery.Identity{User: "oncall@" + team + ".example.com", Groups: []string{story.Policy.TeamGroupPrefix + team}},
		Class: delivery.ClassHuman, AuthTime: stamp(d.clock()), Policy: story.Policy}
}

// freeze is p freezing st, why, through the promoter: the freeze Operation is
// planned, admitted and concluded as any person's is (delivery.ApplyEffects
// writes the frozen reason). The caller holds the lock.
// It is named by its intent, never by the counter, so every operation the
// replay numbers keeps its number.
func (d *demoDelivery) freeze(st *delivery.StageObject, p story.Persona, why string) error {
	ns, name := st.Metadata.Namespace, st.Metadata.Name
	var err error
	d.past(d.clock(), func() { // one moment of the promoter's clock
		var pl delivery.Plan
		var spec delivery.OperationSpec
		if pl, spec, err = d.plan(delivery.Request{Namespace: ns, Stage: name, Type: delivery.TypeFreeze, Reason: why}, p); err == nil {
			d.admit(st, spec, pl, delivery.ObjectMeta{Namespace: ns, Name: name + "-freeze-" + strings.TrimPrefix(spec.IntentDigest, "sha256:")[:10],
				UID: "op-freeze-" + ns + "-" + name}, d.clock())
		}
	})
	return err
}

// observe is the stage reconciler on a Stage that observes, after GitOps
// applied version: it plans what a fully automatic Stage would have done with
// it (the shadow plan, advisory and unsigned), then runs the Stage's checks
// on it once its verify window passed.
func (d *demoDelivery) observe(env, svc, version string) error {
	st := d.stage(env, svc)
	dg, from := story.ArtifactDigest(svc, version), ""
	if r := st.Status.ObservedRevision; r != nil {
		from = r.Digest
	}
	saved := *st
	*st = delivery.AsShadow(saved, from)
	p, _, err := d.plan(delivery.Request{Namespace: env, Stage: svc, To: dg, Reason: "shadow plan while the Stage observes"}, story.Promoter)
	*st = saved
	if err != nil {
		return err
	}
	at := d.clock()
	e := delivery.Shadow{Candidate: dg, From: from, Predicted: p.Predicted, IntentDigest: p.IntentDigest, ImpactDigest: p.ImpactDigest,
		PlannedAt: stamp(at), ObservedAt: stamp(at), Question: p.Question}
	if p.Floor.Human {
		e.Decision, e.Owners = p.Floor.Decision, p.Floor.Owners
	}
	delivery.Observe(&st.Status, dg, stamp(at))
	if delivery.Worst(d.checks(env, svc, dg, delivery.GateInput{Facet: delivery.FacetPointer}, at)) == delivery.Pass {
		e.Verification = delivery.Verified
		delivery.VerifyObserved(&st.Status, dg)
	}
	st.Status.Shadow = append([]delivery.Shadow{e}, st.Status.Shadow...)
	return nil
}

// proposal is the level Pacto proposes next for s, or why not, as the stage
// reconciler writes it: on auto-nonbreaking it reads the graph from the plan
// of the operation that last moved the pointer.
func (d *demoDelivery) proposal(s *delivery.StageObject) *delivery.Proposal {
	var latest *delivery.Plan
	if delivery.CurrentLevel(s.Spec, s.Status) == delivery.LevelAutoNonBreaking {
		for _, o := range d.ops {
			if o.Metadata.UID == s.Status.LastOp {
				latest = o.Status.Plan
			}
		}
	}
	return delivery.ProposeLevel(s.Spec, s.Status, latest)
}

// health is the recorded Mira verdict that fails payments 2.4.0 in prod (B2).
var health = []delivery.Verdict{{Gate: "health", Phase: "verify", Result: delivery.Fail,
	Citation: map[string]string{"provider": "mira", "query": `sum(rate(http_server_errors{service="payments"}[5m])) / sum(rate(http_server_requests{service="payments"}[5m]))`,
		"threshold": "0.01", "observed": "0.074"},
	Message: "recorded for this demo: the error ratio was 7.4% against a limit of 1% in the verify window"}}

// thin is the recorded Mira verdict on payments 3.0.0 in prod (B8): too
// little telemetry arrived to judge it, so the check says Unknown.
var thin = []delivery.Verdict{{Gate: "health", Phase: "verify", Result: delivery.Unknown,
	Citation: map[string]string{"provider": "mira", "query": health[0].Citation["query"], "spans": "3", "needed": "50"},
	Message:  "recorded for this demo: only 3 spans arrived in the verify window, too few to judge the error ratio (50 needed)"}}

// recorded holds the recorded verdicts that fail a version on a Stage, or
// leave it Unknown, by "namespace/stage@version".
var recorded = map[string][]delivery.Verdict{"prod/payments@2.4.0": health, "prod/payments@3.0.0": thin}

// gapAndStranger adds the two deliberate problems to a stream: a seq whose
// operation was gone before it was recorded and a record signed by a key the
// tab does not trust.
func (d *demoDelivery) gapAndStranger(st *delivery.StageObject) {
	s := d.streams[stageKey(st.Metadata.Namespace, st.Metadata.Name)]
	st.Status.Stream.Seq++
	chain := delivery.Chain{Stream: st.Status.Stream.ID, Seq: int64(len(s.recs) + 1), Parent: st.Status.Stream.Head}
	gap := delivery.NewGap(clusterID, st.Metadata, st.Status.Stream.Seq, chain, st.Status.Stream.Anchor, stamp(d.clock()))
	d.store(st, gap, d.key)
	_, stranger, _ := ed25519.GenerateKey(rand.Reader)
	odd := gap
	odd.Predicate.Chain.Seq, odd.Predicate.Time.Finished = 99, stamp(d.clock())
	d.store(st, odd, stranger)
}

// ── signing ─────────────────────────────────────────────────────────────

// pae is DSSE's pre-authentication encoding, what the signature covers.
func pae(payloadType string, payload []byte) []byte {
	return fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(payload), payload)
}

type edSigner struct{ key ed25519.PrivateKey }

// Sign writes a minimal Sigstore bundle: one DSSE envelope, no certificate
// and no transparency log, because the key exists only in this tab.
func (s edSigner) Sign(_ context.Context, payloadType string, payload []byte) ([]byte, error) {
	sig := ed25519.Sign(s.key, pae(payloadType, payload))
	b := map[string]any{"mediaType": delivery.BundleMediaType, "dsseEnvelope": map[string]any{
		"payload": payload, "payloadType": payloadType,
		"signatures": []map[string]string{{"sig": base64.StdEncoding.EncodeToString(sig)}}}}
	return json.Marshal(b)
}

// verifier checks a bundle was signed by the tab's key.
func (d *demoDelivery) verifier(_ string, _ int64, bundle []byte) error {
	if err := verifyDSSE(d.key.Public().(ed25519.PublicKey), bundle); err != nil {
		return errors.New("not signed by the key this tab trusts")
	}
	return nil
}

// verifyDSSE checks bundle is one DSSE envelope signed by pub.
func verifyDSSE(pub ed25519.PublicKey, bundle []byte) error {
	var b struct {
		DSSEEnvelope struct {
			Payload     []byte `json:"payload"`
			PayloadType string `json:"payloadType"`
			Signatures  []struct {
				Sig string `json:"sig"`
			} `json:"signatures"`
		} `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(bundle, &b); err != nil || len(b.DSSEEnvelope.Signatures) != 1 {
		return errors.New("not one DSSE signature")
	}
	sig, _ := base64.StdEncoding.DecodeString(b.DSSEEnvelope.Signatures[0].Sig)
	if !ed25519.Verify(pub, pae(b.DSSEEnvelope.PayloadType, b.DSSEEnvelope.Payload), sig) {
		return errors.New("the signature does not verify")
	}
	return nil
}

// ── the eval runner ─────────────────────────────────────────────────────

// evalCounts are the cases the story's stand-in runner counts as passed of
// all, by pay-agent version: 1.1.0 swaps its model and passes 1 of its 2.
var evalCounts = map[string][2]int{"1.0.0": {2, 2}, "1.1.0": {1, 2}}

// storyRunner answers a suite gate's request in the tab, as the story's
// stand-in runner: it counts with evalCounts and signs its answer with the
// story runner key (story.SignEval). It is a delivery.Doer, not an
// http.Client, which would link an HTTP client and TLS into the download.
type storyRunner struct{}

func (storyRunner) Do(r *http.Request) (*http.Response, error) {
	var q struct {
		Input delivery.GateInput `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil || len(q.Input.Subjects) == 0 {
		return nil, errors.New("not a suite gate request")
	}
	n := evalCounts[versionOf(q.Input.Service.Name, q.Input.Subjects[0])]
	body := story.SignEval(q.Input, "story-evals/"+q.Input.OperationUID, n[0], n[1])
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}

// runners checks an answer was signed by a runner key the gate provider
// trusts: the story's runner, by its PEM public key.
var runners, _ = delivery.RunnersOf([]delivery.TrustedKey{story.RunnerTrust()}, func(k delivery.TrustedKey) (func([]byte) error, error) {
	blk, _ := pem.Decode([]byte(k.PublicKey))
	pub, err := x509.ParsePKIXPublicKey(blk.Bytes) // story.RunnerTrust is always an Ed25519 PEM key
	return func(b []byte) error { return verifyDSSE(pub.(ed25519.PublicKey), b) }, err
})

// gates are the providers a Stage check may name: the suite runner.
var gates = map[string]delivery.Gate{"evals": delivery.Eval{URL: "https://evals.story.example/run", Client: storyRunner{},
	Verify: runners, Revision: func(_ context.Context, in delivery.GateInput) delivery.Revision {
		r, _ := story.Revision(in.Service.Name, versionOf(in.Service.Name, in.Subjects[0]))
		return r
	}}}

// store signs st with key and reads it back as a registry reader would: a
// record that verifies joins the stream, one that does not is unreadable.
func (d *demoDelivery) store(stage *delivery.StageObject, st delivery.Statement, key ed25519.PrivateKey) string {
	s := d.streams[stageKey(stage.Metadata.Namespace, stage.Metadata.Name)]
	bundle, _, _ := delivery.SignRecord(context.Background(), edSigner{key}, st) // ed25519 signing cannot fail
	sum := sha256.Sum256(bundle)
	manifest := "sha256:" + hex.EncodeToString(sum[:])
	got, id, err := delivery.OpenRecord(bundle, d.verifier)
	if err != nil {
		s.unreadable = append(s.unreadable, manifest+": "+err.Error())
		return ""
	}
	s.recs = append(s.recs, delivery.StoredRecord{ID: id, Manifest: manifest, Statement: got})
	stage.Status.Stream.Head, stage.Status.Stream.RecordedSeq = id, st.Predicate.Chain.Seq
	return id
}

// ── planning ────────────────────────────────────────────────────────────

func (d *demoDelivery) caller() delivery.Caller { return d.callerOf(personas[d.persona]) }

// callerOf is p as the simulated sign-in names them.
func (d *demoDelivery) callerOf(p story.Persona) delivery.Caller {
	return delivery.Caller{Identity: delivery.Identity{User: p.User, Groups: p.Groups}, Class: p.Class(),
		AuthTime: stamp(d.authAt[p.Name]), Policy: story.Policy}
}

// spec turns a request into the intent, as the CLI and the cluster
// dashboard do.
func (d *demoDelivery) spec(req delivery.Request, st *delivery.StageObject, actor story.Persona) (delivery.OperationSpec, error) {
	typ := cmpOr(req.Type, delivery.TypePromote)
	t, ok := delivery.TypeByID(typ)
	if !ok {
		return delivery.OperationSpec{}, dashboard.Refuse(http.StatusBadRequest, refusal.UnknownType, "unknown operation type "+typ)
	}
	if err := delivery.CheckCorrelationID(req.CorrelationID); err != nil {
		return delivery.OperationSpec{}, dashboard.Refuse(http.StatusUnprocessableEntity, refusal.Refused, err.Error()) // as the cluster dashboard answers it
	}
	spec := delivery.OperationSpec{Type: typ, Stage: req.Stage, Facet: t.Facet, Reason: req.Reason, Cause: req.Cause,
		Actor: delivery.Actor{User: actor.User, Groups: actor.Groups}, CorrelationID: req.CorrelationID}
	if req.OnBehalfOf != "" {
		spec.OnBehalfOf = &delivery.Principal{User: req.OnBehalfOf}
	}
	switch {
	case typ == delivery.TypeRollback:
		cited := d.op(req.Namespace, req.Undoes)
		if cited == nil {
			return spec, dashboard.Refuse(http.StatusNotFound, refusal.NotFound, "a rollback undoes one operation, and "+req.Undoes+" is not here")
		}
		spec.Params = delivery.Params{From: cited.Status.Pointer.After, To: cited.Status.Pointer.Before, Undoes: cited.Metadata.UID}
	case t.Facet == delivery.FacetPointer:
		if versionOf(req.Stage, req.To) == "" && simVersions[req.To][0] != req.Stage && !(d.placed[st.Spec.Service.Name] && d.locked[req.To].Bundle != nil) {
			return spec, dashboard.Refuse(http.StatusBadRequest, refusal.UnknownVersion, "The version "+req.To+" is not one of "+req.Stage+" in this demo")
		}
		spec.Params = delivery.Params{From: cmpOr(req.From, st.Status.Pointer), To: req.To}
	case t.Facet == delivery.FacetLevel:
		spec.Params = delivery.Params{From: cmpOr(req.From, string(delivery.CurrentLevel(st.Spec, st.Status))), To: req.To}
	case t.Facet == delivery.FacetRestore: // as the cluster dashboard plans it: the running revision, restored
		spec.Params = delivery.Params{From: st.Status.Pointer, To: st.Status.Pointer, Restore: req.Restore}
	case delivery.IsDay2(typ) && req.Params != nil: // replicas, a secret's claim and key, a break-glass window
		spec.Params = *req.Params
	}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	return spec, nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// plan is delivery.PlanFor over the story's contracts and this world: what
// else runs in the Stage's environment and what each consumer's test Stage
// verified, read from the Stages as they are now.
func (d *demoDelivery) plan(req delivery.Request, actor story.Persona) (delivery.Plan, delivery.OperationSpec, error) {
	st := d.stage(req.Namespace, req.Stage)
	if st == nil {
		return delivery.Plan{}, delivery.OperationSpec{}, dashboard.Refuse(http.StatusNotFound, refusal.NotFound, "no Stage "+stageKey(req.Namespace, req.Stage))
	}
	spec, err := d.spec(req, st, actor)
	if err != nil {
		return delivery.Plan{}, spec, err
	}
	// A day-2 operation, a pause or a resume, or a restore moves no version, so no story beat plans it: the promoter's own
	// plan does, over the Stage as it is now (its floor: an agent only prepares it, a person approves); a restore reads the
	// revision that runs (the backup it restores is that revision's claim's)
	if t, _ := delivery.TypeByID(spec.Type); delivery.IsDay2(spec.Type) || t.Facet == delivery.FacetFreeze || t.Facet == delivery.FacetRestore {
		return d.promoterPlan(spec, st, actor), spec, nil
	}
	// A promote or a level change of a generated service of the organization: its contracts are generated, not the
	// story's, so the promoter's plan judges it from the revisions Describe reads (its readiness gate among the rest)
	_, org := orgByName(req.Stage)
	org = org || req.Stage == wavesService || req.Stage == budgetService // their revisions are synthetic too (source_delivery_waves.go)
	org = org || d.placed[st.Spec.Service.Name] // a Stage a member request placed: its revision is the fleet's (local)
	if org && (spec.Type == delivery.TypePromote || spec.Type == delivery.TypeAutonomy) {
		return d.orgPlan(req, spec, st, actor), spec, nil
	}
	pl, err := d.beatPlan(req, spec, st, actor, org)
	return pl, spec, err
}

// beatPlan plans a story service's operation as a live story beat over the
// Stage as it is now; a rollback or a restore that names no story version is
// the promoter's own plan.
func (d *demoDelivery) beatPlan(req delivery.Request, spec delivery.OperationSpec, st *delivery.StageObject, actor story.Persona, org bool) (delivery.Plan, error) {
	b := story.Beat{ID: "live", Service: req.Stage, Environment: req.Namespace, Type: spec.Type, Actor: actor,
		From: versionOf(req.Stage, spec.Params.From), To: versionOf(req.Stage, spec.Params.To),
		Running: map[string]string{}, Verified: map[string][]string{}, Uncontracted: uncontracted[stageKey(req.Namespace, req.Stage)]}
	// A rollback or a restore of a service outside the story names no story version: the promoter's own plan judges it
	// over the Stage as it is now, as a day-2 operation's.
	if t, _ := delivery.TypeByID(spec.Type); (spec.Type == delivery.TypeRollback || t.Facet == delivery.FacetRestore) && (b.To == "" || org) {
		return delivery.PlanFor(context.Background(), delivery.PlanInput{Spec: spec, Stage: st.Spec, Status: st.Status, Running: st.Status.Pointer,
			Class: actor.Class(), Now: d.clock()}), nil
	}
	beatOf(&b, spec, st)
	d.surroundings(&b, req)
	in, err := b.PlanInput(context.Background())
	if err != nil {
		return delivery.Plan{}, dashboard.Refuse(http.StatusBadRequest, refusal.Unplannable, err.Error())
	}
	in.Spec, in.Stage, in.Status = spec, st.Spec, st.Status
	in.Status.Proposal = d.proposal(st)
	if up := st.Spec.Candidates.UpstreamStage; up != nil {
		in.Upstream = &d.stage(up.Namespace, up.Name).Status
	}
	if inspectedStages[stageKey(req.Namespace, req.Stage)] {
		in.InspectManifests, in.Manifests = true, func(context.Context) delivery.ManifestInspection { return inspectedWorkload(st) }
	}
	return delivery.PlanFor(context.Background(), in), nil
}

// orgPlan is the promoter's plan of a promote or a level change of a
// generated service, judged from the revisions Describe reads.
func (d *demoDelivery) orgPlan(req delivery.Request, spec delivery.OperationSpec, st *delivery.StageObject, actor story.Persona) delivery.Plan {
	ctx := context.Background()
	in := delivery.PlanInput{Spec: spec, Stage: st.Spec, Status: st.Status, Class: actor.Class(), Now: d.clock(), Running: st.Status.Pointer,
		Name: st.Metadata.Name, Namespace: st.Metadata.Namespace}
	in.Status.Proposal = d.proposal(st)
	if b := st.Status.ErrorBudget; b != nil { // what the Stage's budget source answered (the provider's report)
		in.ErrorBudget = func(context.Context, string) delivery.ErrorBudget { return *b }
	}
	if st.Spec.Gates.Waves != nil { // pacto.waves reads the other Stages of the service in its environment
		for _, o := range d.stages {
			if o.Spec.Service == st.Spec.Service {
				in.Stages = append(in.Stages, *o)
			}
		}
	}
	if spec.Type == delivery.TypeAutonomy { // a level change judges the revision that runs
		in.From = d.Describe(ctx, st, st.Status.Pointer)
		in.To = in.From
	} else {
		in.From, in.To = d.Describe(ctx, st, spec.Params.From), d.Describe(ctx, st, spec.Params.To)
	}
	in.Snapshot, _ = delivery.Snapshot(ctx, nil, nil, []delivery.Revision{in.From, in.To}, d.clock(), delivery.Members{})
	if up := st.Spec.Candidates.UpstreamStage; up != nil {
		if u := d.stage(cmpOr(up.Namespace, req.Namespace), up.Name); u != nil {
			in.Upstream = &u.Status
		}
	}
	return delivery.PlanFor(ctx, in)
}

// promoterPlan is the promoter's own plan of a day-2 operation, a pause or a
// resume, or a restore, over the Stage as it is now; a restore reads the
// revision that runs, and the simulated cluster's view of the namespace it
// restores into: the Stage's own holds the service's Deployment and its
// data's volume, which the restore replaces; any other does not exist yet.
func (d *demoDelivery) promoterPlan(spec delivery.OperationSpec, st *delivery.StageObject, actor story.Persona) delivery.Plan {
	in := delivery.PlanInput{Spec: spec, Stage: st.Spec, Status: st.Status, Class: actor.Class(), Now: d.clock(),
		Namespace: st.Metadata.Namespace, BreakGlassMinutes: demoBreakGlassMinutes}
	if spec.Type == delivery.TypeScaleOverride { // the bound the day-2 facts serve as max (delivery.ReplicaBound)
		if q, _ := d.Quota(context.Background(), st.Metadata.Namespace, st.Spec.WorkloadOf()); q != nil {
			n := q.MaxReplicas()
			in.ReplicaMax = &n
		}
	}
	if spec.Facet == delivery.FacetRestore { // a restore or a backup
		in.Running, in.Namespace = st.Status.Pointer, st.Metadata.Namespace
		if in.Spec.Params.To == "" {
			in.Spec.Params.To = st.Status.Pointer
		}
		in.To = d.Describe(context.Background(), st, st.Status.Pointer)
		if r := spec.Params.Restore; r != nil && spec.Type == delivery.TypeRestore {
			in.Backups = &delivery.BackupInventory{Runs: d.backupsIn(in.Namespace), Logs: d.logsIn()} // the inventory the dialog lists
			in.RestoreTarget = &delivery.NamespaceView{}
			if r.TargetNamespace == "" || r.TargetNamespace == in.Namespace {
				in.RestoreTarget = &delivery.NamespaceView{Exists: true, Objects: []string{"Deployment/" + st.Spec.Service.Name, "PersistentVolumeClaim/" + st.Spec.Service.Name + "-data"}}
			}
		}
	}
	return delivery.PlanFor(context.Background(), in)
}

// demoBreakGlassMinutes is the demo installation's ClassPolicy.BreakGlassMinutes:
// the longest break-glass elevation a person may approve.
const demoBreakGlassMinutes = 60

// beatOf sets b's type as a story beat reads it: a promote is the beat's
// default, and an autonomy change moves levels over the version that runs.
func beatOf(b *story.Beat, spec delivery.OperationSpec, st *delivery.StageObject) {
	switch b.Type {
	case delivery.TypePromote:
		b.Type = ""
	case delivery.TypeAutonomy: // From and To are levels; Version is what runs
		running := st.Status.Pointer
		if r := st.Status.ObservedRevision; running == "" && r != nil {
			running = r.Digest
		}
		b.From, b.To, b.Version = spec.Params.From, spec.Params.To, versionOf(b.Service, running)
	}
}

// inspectedStages are the Stages whose promotes the manifest inspector
// judges in this demo.
var inspectedStages = map[string]bool{stageKey(story.Prod, "checkout"): true, stageKey(story.Prod, "payments"): true}

// inspectedWorkload stands in for the inspection of a version's deploy
// artifact: the demo has no registry, so the objects are the service's
// workload, its Deployment and Service. An Argo CD Stage takes a chart and
// applies the values file its Application selects. PlanFor judges it as it
// judges a real inspection.
// ponytail: no values digest, since no bytes were read; a digest would make
// pacto.environment compare chart values the published payments bundles
// cannot match (they declare no values.schema.json configuration), holding
// every promote to prod.
func inspectedWorkload(s *delivery.StageObject) delivery.ManifestInspection {
	ns, svc := s.Metadata.Namespace, s.Metadata.Name
	in := delivery.ManifestInspection{Artifact: "manifests (simulated: the demo has no registry, the objects come from the contract's workload)",
		Namespace: ns, Total: 2, Objects: []delivery.ManifestObject{{Kind: "Deployment", Namespace: ns, Name: svc}, {Kind: "Service", Namespace: ns, Name: svc}}}
	if s.Spec.ApplyRef.Kind == delivery.ApplierArgoCD {
		in.Artifact = "chart (simulated: the demo has no registry, the objects come from the contract's workload)"
		in.ValuesFile = selectedValues(s)
	}
	return in
}

// surroundings fills b with which story versions else run in the Stage's
// environment and, for prod, what each consumer's test Stage verified. The
// organization's generated services run beside them but have no story
// contract, so a story beat leaves them out.
func (d *demoDelivery) surroundings(b *story.Beat, req delivery.Request) {
	for _, o := range d.stages {
		svc := o.Metadata.Name
		if _, told := storyVersions[svc]; !told || svc == req.Stage || o.Status.Pointer == "" {
			continue
		}
		if o.Metadata.Namespace == req.Namespace {
			b.Running[svc] = storyVersionOf(svc, o.Status.Pointer)
		}
		if req.Namespace == story.Prod && o.Metadata.Namespace == story.Test {
			for _, v := range o.Status.Verified {
				b.Verified[svc] = append(b.Verified[svc], storyVersionOf(svc, v))
			}
		}
	}
}

// ── the promoter, in miniature ──────────────────────────────────────────

func (d *demoDelivery) propose(req delivery.Request, actor story.Persona) (*delivery.OperationObject, delivery.Plan, error) {
	if err := viewOnly(actor); err != nil {
		return nil, delivery.Plan{}, err
	}
	p, spec, err := d.plan(req, actor)
	if err != nil {
		return nil, p, err
	}
	if code, why := delivery.AdmitPrincipal(spec, actor.Class(), story.Policy); code != "" {
		return nil, p, dashboard.Refuse(http.StatusForbidden, code, why.String()) // as the cluster dashboard answers it
	}
	if req.IntentDigest != "" && req.IntentDigest != p.IntentDigest {
		e := dashboard.Refuse(http.StatusConflict, refusal.PlanStale, "the Stage moved since you planned; review the fresh plan and propose again")
		fresh := d.answer(p, req, actor)
		e.Plan = &fresh
		if e.Differs = delivery.IntentDiffers(spec, d.stage(req.Namespace, req.Stage).Spec, req.IntentDigest); e.Differs != "" {
			e.Detail = "you planned with no " + e.Differs + ", and this propose passes one; propose with the fresh plan's intent digest"
		}
		return nil, p, e
	}
	st := d.stage(req.Namespace, req.Stage)
	if spec.Type == delivery.TypeRollback {
		cited := d.op(req.Namespace, req.Undoes)
		if code, why := delivery.AdmitRollback(spec, st.Status, &delivery.CitedOp{UID: cited.Metadata.UID, Type: cited.Spec.Type,
			Applied: cited.Status.Applied, Pointer: cited.Status.Pointer}, actor.Class()); code != "" {
			return nil, p, dashboard.Refuse(http.StatusForbidden, code, why.String())
		}
	}
	d.n++
	t := d.clock()
	name := fmt.Sprintf("%s-%s-%d", req.Stage, strings.TrimPrefix(spec.Type, "delivery.pacto.trianalab.io/"), d.n)
	if writeName != "" && d.op(req.Namespace, writeName) == nil {
		name = writeName
	}
	o := d.admit(st, spec, p, delivery.ObjectMeta{Namespace: req.Namespace, UID: fmt.Sprintf("op-%d", d.n), Name: name}, t)
	return o, p, nil
}

// past runs f on the promoter's clock stopped at t, so each step f takes
// happens at once, at t; the clock it ran on before comes back after. The
// caller holds the lock.
func (d *demoDelivery) past(t time.Time, f func()) {
	prev, still := d.at, d.still
	d.at, d.still = t, true
	defer func() { d.at, d.still = prev, still }()
	f()
}

// admit is the promoter admitting spec on st as the plan p judged it, at at:
// the operation an event raised (a publish, a person's or an agent's
// request, a provider's report). Every operation of the demo enters here and
// moves only through pkg/delivery's transitions: held, it asks a person;
// rejected, it concludes; proceeding, it starts. A nil st admits an
// operation with no Stage (an environment's). The caller holds the lock.
func (d *demoDelivery) admit(st *delivery.StageObject, spec delivery.OperationSpec, p delivery.Plan, meta delivery.ObjectMeta, at time.Time) *delivery.OperationObject {
	o := d.admitOnly(st, spec, p, meta, at)
	if st != nil && o.Status.Phase == delivery.PhasePending && p.Predicted == delivery.PredictProceeds {
		d.start(o)
	}
	return o
}

// admitOnly is admit without starting an operation that proceeds: it stays
// pending for the promoter's next step (the organization's tick, carry).
func (d *demoDelivery) admitOnly(st *delivery.StageObject, spec delivery.OperationSpec, p delivery.Plan, meta delivery.ObjectMeta, at time.Time) *delivery.OperationObject {
	meta.CreationTimestamp = stamp(at)
	o := &delivery.OperationObject{Metadata: meta, Spec: spec}
	// Classified as the promoter's admission does, so the record says how.
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: spec.Actor.User, Groups: spec.Actor.Groups})
	if st != nil && st.Status.Stream.Anchor != "" { // the recorder writes an intent record for every admitted operation
		id := recordID(o.Metadata.UID)
		o.Status.IntentRecord = &delivery.ApprovalRecordRef{Digest: id, Ref: "registry.pacto.demo/story/records@" + id}
	}
	d.ops = append(d.ops, o)
	switch delivery.Admit(o, p, stamp(at)) {
	case delivery.PredictRejected:
		if st != nil {
			d.conclude(o, delivery.Rejected, "")
		}
	case delivery.PredictHeld:
		d.record(o, "held")
	}
	return o
}

// start runs an admitted operation: it moves the pointer, then checks the
// version in its verify window, then concludes.
func (d *demoDelivery) start(o *delivery.OperationObject) {
	d.begin(o)
	if delivery.IsDay2(o.Spec.Type) || o.Spec.Facet == delivery.FacetWorkload || o.Spec.Facet == delivery.FacetFreeze || o.Spec.Facet == delivery.FacetRestore {
		// as the promoter does: a day-2 operation, a freeze or a restore moves no pointer (delivery.ApplyEffects freezes and
		// unfreezes); the demo has no workload to restart or backup to read, so it concludes as the adapter reports it done, unverified
		delivery.ApplyInPlace(o)
		d.conclude(o, delivery.Succeeded, delivery.Unverified)
		return
	}
	// A level change is the swap itself, and a provision hands the adapter
	// its changes and moves no pointer: nothing to check after either.
	if o.Spec.Facet == delivery.FacetLevel || o.Spec.Facet == delivery.FacetProvision {
		delivery.ApplyInPlace(o)
		d.conclude(o, delivery.Succeeded, "")
		return
	}
	d.step(func() {
		d.apply(o)
		d.steps(verifyWindow, func() { d.verify(o) })
	})
}

// begin is the promoter's first move on an admitted operation: it runs.
func (d *demoDelivery) begin(o *delivery.OperationObject) {
	delivery.Begin(o, stamp(d.clock()))
}

// apply is the promoter moving the Stage's pointer to the version o asks
// for; the version then verifies.
func (d *demoDelivery) apply(o *delivery.OperationObject) {
	st := d.stage(o.Metadata.Namespace, o.Spec.Stage)
	delivery.ApplyPointer(o, &st.Status, stamp(d.clock()))
	d.startLogs(st, d.Describe(context.Background(), st, o.Spec.Params.To), o.Status.Times.Applied)
	if d.onDelivered != nil && d.released[st.Spec.Service.Name] { // a version a person published in the tab (release)
		if r := d.Describe(context.Background(), st, o.Spec.Params.To); r.ContractRef != "" {
			d.onDelivered(st.Metadata.Namespace, st.Spec.Service.Name, r.ContractRef)
		}
	}
}

// step runs f as the promoter's next move, under the lock.
// verifyWindow is how many promoter steps a change verifies before its checks are read: in the tab (1.5 s a step) a
// reader sees it rolling out on the service page and its Stage for 18 s; replayed at load or with no waiting asked
// for, no step waits.
const verifyWindow = 12

// steps runs f after n promoter steps.
func (d *demoDelivery) steps(n int, f func()) {
	if n <= 1 {
		d.step(f)
		return
	}
	d.step(func() { d.steps(n-1, f) })
}

// Replaying says boot.js is replaying the browser's writes (on) or done.
func (d *demoDelivery) Replaying(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.replaying = on
}

// isReplaying says boot.js is replaying the browser's writes now.
func (d *demoDelivery) isReplaying() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.replaying
}

func (d *demoDelivery) step(f func()) {
	if !d.at.IsZero() || d.later == nil || d.replaying {
		f() // replaying the story or the browser's writes, or no waiting asked for
		return
	}
	d.later(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		f()
		d.changed()
	})
}

// pactoView is the Pacto evaluation of service at version in env, a fixed
// input: Compliant, with the node agent's full view, plus findings.
func pactoView(env string, r delivery.Revision, at time.Time, findings ...delivery.FindingView) delivery.PactoView {
	var p delivery.PactoView
	c := r.Bundle.Contract
	p.Metadata.Namespace, p.Metadata.Name = env, c.Service.Name
	p.Status.ContractStatus, p.Status.LastReconciledAt, p.Status.Findings = "Compliant", stamp(at), findings
	p.Status.EvaluatedRevision = &delivery.EvaluatedView{ContractDigest: delivery.ContractDigest(r.ContractRef), KernelCoverage: "Complete"}
	return p
}

// undeclared is what the node agent saw payments 2.4.2 do (B3).
var undeclared = delivery.FindingView{Code: "DEPENDENCY_UNDECLARED", Severity: "error", Subject: "fraud",
	Message: "payments calls fraud, which its contract does not declare", EvidenceRefs: []delivery.EvidenceRefView{{Collector: "ebpf", DetectedAt: "in the verify window"}}}

// checks are the checks after release of digest on a Stage: the contract and
// runtime claim checks over the fixed Pacto evaluation, the recorded health
// verdict and the Stage's own checks (pay-agent's evals, run by the story's
// signing runner). in names the operation, if any, and the facet.
func (d *demoDelivery) checks(env, svc, digest string, in delivery.GateInput, at time.Time) []delivery.Verdict {
	r := d.Describe(context.Background(), d.stage(env, svc), digest)
	v := r.Bundle.Contract.Service.Version
	var findings []delivery.FindingView
	if svc == "payments" && v == "2.4.2" {
		findings = append(findings, undeclared)
	}
	pv := pactoView(env, r, at, findings...)
	if d.invalid != nil {
		if bad := d.invalid(r.ContractRef); len(bad) > 0 {
			pv.Status.ContractStatus, pv.Status.Findings = "Invalid", append(pv.Status.Findings, bad...)
		}
	}
	c := delivery.ContractCheck{ContractRef: r.ContractRef, Applied: true, Pactos: []delivery.PactoView{pv}}
	verdicts := []delivery.Verdict{delivery.ContractVerdict(c), delivery.RuntimeVerdict(c)}
	if f := recorded[stageKey(env, svc)+"@"+v]; f != nil {
		verdicts = append(verdicts, f...)
	} else {
		verdicts = append(verdicts, delivery.Verdict{Gate: "health", Phase: "verify", Result: delivery.Pass,
			Citation: map[string]string{"provider": "mira"}, Message: "recorded for this demo: the error ratio stayed under 1% in the verify window"})
	}
	if checks := d.stage(env, svc).Spec.Gates.Verify.Checks; len(checks) > 0 {
		in.Stage, in.Service, in.Subjects, in.Version = delivery.StageRef{Name: svc, Namespace: env}, delivery.ServiceRef{Name: svc}, []string{digest}, v
		in.Window = delivery.Window{From: at, To: at.Add(5 * time.Minute)}
		verdicts = append(verdicts, delivery.RunChecks(context.Background(), gates, checks, in)...)
	}
	return verdicts
}

// verify runs the checks after release, then concludes or rolls back.
func (d *demoDelivery) verify(o *delivery.OperationObject) {
	d.settle(o, d.clock())
}

// settle reads the checks after release of o at at and concludes it, holds it
// on an unknown or rolls it back on a failure.
func (d *demoDelivery) settle(o *delivery.OperationObject, at time.Time) {
	verdicts := d.checks(o.Metadata.Namespace, o.Spec.Stage, o.Spec.Params.To,
		delivery.GateInput{OperationUID: o.Metadata.UID, Facet: o.Spec.Facet}, at)
	// As the promoter does when the verify window ends Unknown: the version stays and a person accepts the unknown or
	// rejects it (delivery.Settle holds it).
	held := ""
	if delivery.Worst(verdicts) == delivery.Unknown {
		held = stamp(d.clock())
	}
	switch delivery.Settle(o, verdicts, held) {
	case delivery.Fail:
		d.conclude(o, delivery.Failed, delivery.Unverified)
		d.autoRollback(o, verdicts, "a check failed after release")
	case delivery.Pass:
		d.conclude(o, delivery.Succeeded, delivery.Verified)
	}
}

// autoRollback is the promoter undoing a version that failed its checks,
// once, citing the failed verdict.
func (d *demoDelivery) autoRollback(failed *delivery.OperationObject, verdicts []delivery.Verdict, reason string) {
	var cause *delivery.Verdict
	for _, v := range verdicts {
		if v.Result == delivery.Fail {
			cause = &v
			break
		}
	}
	if failed.Status.Pointer.Before != "" {
		req := delivery.Request{Namespace: failed.Metadata.Namespace, Stage: failed.Spec.Stage, Type: delivery.TypeRollback,
			Undoes: failed.Metadata.Name, Reason: reason,
			Cause: &delivery.Cause{Operation: failed.Metadata.UID, Verdict: cause}, CorrelationID: failed.Spec.CorrelationID}
		_, _, _ = d.propose(req, story.Promoter) // bound to the failed change by construction
	}
	d.stepDown(failed, cause)
}

// stepDown is the promoter lowering the Stage one level after a promote that
// shipped with no person on an automatic level failed a check, as the
// operator's raiseStepDown does: it needs no approval, cites the failure and
// never goes below advise.
func (d *demoDelivery) stepDown(failed *delivery.OperationObject, cause *delivery.Verdict) {
	st := d.stage(failed.Metadata.Namespace, failed.Spec.Stage)
	from := delivery.CurrentLevel(st.Spec, st.Status)
	to, _ := from.Below()
	if failed.Spec.Type != delivery.TypePromote || failed.Status.ActorClass == delivery.ClassHuman || len(failed.Status.Approvals) > 0 ||
		cause == nil || !from.Automatic() {
		return
	}
	req := delivery.Request{Namespace: failed.Metadata.Namespace, Stage: failed.Spec.Stage, Type: delivery.TypeAutonomy,
		From: string(from), To: string(to),
		Reason:        "automatic step-down: " + failed.Metadata.Name + ", which shipped with no person on " + string(from) + ", failed (" + cause.Gate + ")",
		Cause:         &delivery.Cause{Operation: failed.Metadata.UID, Verdict: cause},
		CorrelationID: failed.Spec.CorrelationID}
	_, _, _ = d.propose(req, story.Promoter)
}

// conclude ends an operation: it takes the Stage's next seq and, where the
// Stage has a stream, its signed record. Then every held change is planned
// again, as the promoter does when what it waits for moves.
func (d *demoDelivery) conclude(o *delivery.OperationObject, outcome delivery.Outcome, verification delivery.Verification) {
	st := d.stage(o.Metadata.Namespace, o.Spec.Stage)
	at := d.clock()
	// The promoter's own rules for the conclusion and what the Stage remembers.
	delivery.Conclude(o, st, delivery.Conclusion{Outcome: outcome, Verification: verification, At: d.storyAt(at)}, stamp(at))
	to, from := o.Spec.Params.To, o.Spec.Params.From
	if o.Spec.Facet == delivery.FacetLevel {
		to, from = o.Status.Pointer.After, o.Status.Pointer.Before
	}
	st.Status.Proposal = d.proposal(st)
	if s := d.streams[stageKey(st.Metadata.Namespace, st.Metadata.Name)]; s != nil {
		r, _ := story.Revision(o.Spec.Stage, versionOf(o.Spec.Stage, to))
		in := delivery.RecordInput{ClusterID: clusterID, Stage: *st, Operation: *o, Approvals: d.approvals,
			Subjects: delivery.RecordSubjects{To: to, From: from, Contract: delivery.ContractDigest(r.ContractRef),
				Anchor: "sha256:" + strings.Repeat("a", 64)},
			Chain: delivery.Chain{Stream: st.Status.Stream.ID, Seq: int64(len(s.recs) + 1), Parent: st.Status.Stream.Head}}
		if id := d.store(st, delivery.NewOperationRecord(in), d.key); id != "" {
			o.Status.Record = &delivery.RecordRef{Digest: id, Seq: in.Chain.Seq, Kind: delivery.RecordOperation}
		}
	}
	action := path.Base(o.Spec.Type)
	switch outcome {
	case delivery.Rejected:
		action = "refused"
	case delivery.Cancelled:
		action = "withdrawn"
	}
	d.record(o, action)
	d.emitRun(o, at)
	d.replanHeld()
}

// record tells recorded of o's action, as the recorder indexes an operation
// record (pkg/deliveryrecord): the promoter's own moves stay out, as the
// Stage history shows them.
func (d *demoDelivery) record(o *delivery.OperationObject, action string) {
	if d.recorded == nil || o.Status.ActorClass == delivery.ClassController {
		return
	}
	svc, env := o.Spec.Stage, o.Metadata.Namespace
	if st := d.stage(o.Metadata.Namespace, o.Spec.Stage); st != nil {
		// R17-10 (RC99): the record names the environment the Stage delivers to, never its namespace, so the data box's
		// Audit section (scoped to that environment) lists the restore its Backups section shows
		svc, env = cmp.Or(st.Spec.Service.Name, svc), cmp.Or(st.Spec.Environment, env)
	}
	_ = d.recorded(o, svc, env, action, d.clock()) // the demo store never fails a write
}

// replanHeld plans every held change again and, when what must move first
// changed, asks the new question: once a consumer moved first, only the teams
// still affected are asked.
func (d *demoDelivery) replanHeld() {
	for _, o := range d.ops {
		prev := o.Status.Plan
		if o.Status.Phase != delivery.PhaseHeld || o.Status.Applied || prev == nil || prev.Order == nil {
			continue
		}
		cur, _, err := d.plan(delivery.Request{Namespace: o.Metadata.Namespace, Stage: o.Spec.Stage, Type: o.Spec.Type,
			To: o.Spec.Params.To, From: o.Spec.Params.From}, personaOf(o.Spec.Actor.User))
		if err != nil || cur.Predicted == delivery.PredictRejected {
			continue
		}
		if !cur.Floor.Human {
			next := *prev
			next.Order, next.Question = nil, "Nothing Pacto sees holds this change any more: what it waited for has moved. Approve it to ship it, or cancel it and propose it again."
			cur = next
		}
		delivery.Replan(o, cur)
	}
}

func personaOf(user string) story.Persona {
	for _, p := range []story.Persona{story.PayAgent, story.Alice, story.Carol, story.Pat, story.Sam, story.Lena, story.Promoter, storyAlice} {
		if p.User == user {
			return p
		}
	}
	return story.Persona{User: user}
}

// ── dashboard.DeliveryAPI ───────────────────────────────────────────────

func clone[T any](v T) T {
	b, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(b, &out)
	return out
}

// view is a copy of s with the candidate the stage reconciler would see:
// the newest version its upstream Stage offers, or the newest pacto publish
// published for a test Stage.
func (d *demoDelivery) view(s *delivery.StageObject) delivery.StageObject {
	c := clone(*s)
	var up *delivery.StageStatus
	if u := s.Spec.Candidates.UpstreamStage; u != nil {
		up = &d.stage(u.Namespace, u.Name).Status
	}
	rev := ""
	if p := s.Status.Published; len(p) > 0 {
		rev = "latest@" + p[len(p)-1]
	}
	c.Status.Candidate = delivery.NewestCandidate(c.Status, rev, up)
	return c
}

func (d *demoDelivery) WhoAmI(context.Context) (delivery.Caller, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.caller(), nil
}

// inNamespace is a fresh slice of the items in ns ("" for all), so a caller
// may sort or filter it without touching the views.
func inNamespace[T any](all []T, ns string, nsOf func(*T) string) []T {
	out := []T{}
	for i := range all {
		if ns == "" || nsOf(&all[i]) == ns {
			out = append(out, all[i])
		}
	}
	return out
}

func (d *demoDelivery) Stages(_ context.Context, ns string) ([]delivery.StageObject, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := inNamespace(d.snapshot().stages, ns, func(s *delivery.StageObject) string { return s.Metadata.Namespace })
	// The promoter re-detects every resync and rewrites asOf, so the demo's
	// applier is as fresh as the read.
	for i := range out {
		if a := out[i].Status.Applier; a != nil {
			c := *a
			c.AsOf = stamp(d.now())
			out[i].Status.Applier = &c
		}
	}
	return out, nil
}

func (d *demoDelivery) Operations(_ context.Context, ns string) ([]delivery.OperationObject, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return inNamespace(d.snapshot().ops, ns, func(o *delivery.OperationObject) string { return o.Metadata.Namespace }), nil
}

func notFound(what string) error {
	return dashboard.Refuse(http.StatusNotFound, refusal.NotFound, what+" is not here")
}

func (d *demoDelivery) Get(_ context.Context, ns, name string) (*delivery.OperationObject, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if o := d.op(ns, name); o != nil {
		c := clone(*o)
		return &c, nil
	}
	return nil, notFound("operation " + stageKey(ns, name))
}

func (d *demoDelivery) Stage(_ context.Context, ns, name string) (*delivery.StageObject, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s := d.stage(ns, name); s != nil {
		c := d.view(s)
		return &c, nil
	}
	return nil, notFound("Stage " + stageKey(ns, name))
}

func (d *demoDelivery) Explain(ctx context.Context, ns, name string) (*delivery.Explanation, error) {
	op, err := d.Get(ctx, ns, name)
	if err != nil {
		return nil, err
	}
	st, _ := d.Stage(ctx, ns, op.Spec.Stage)
	return delivery.ExplainOperation(op, st), nil
}

// history assembles a Stage's history with the records the tab signed.
func (d *demoDelivery) history(ns, name string) (*delivery.History, []delivery.StoredRecord, []delivery.OperationObject, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	st := d.stage(ns, name)
	if st == nil {
		return nil, nil, nil, notFound("Stage " + stageKey(ns, name))
	}
	ops := inNamespace(d.snapshot().ops, ns, func(o *delivery.OperationObject) string { return o.Metadata.Namespace })
	var r *delivery.RecordsRead
	if s := d.streams[stageKey(ns, name)]; s != nil {
		r = &delivery.RecordsRead{Fold: delivery.FoldStream(s.recs), Unreadable: slices.Clone(s.unreadable),
			Trust: d.trust()}
	}
	stc := clone(*st)
	h, ops := delivery.AssembleHistory(&stc, ops, r, nil, stamp(d.now()))
	if r == nil {
		return h, nil, ops, nil
	}
	return h, r.Fold.Records, ops, nil
}

// trust names the key the tab verifies its records with.
func (d *demoDelivery) trust() string { return "the key this tab minted at load (" + d.keyHint + ")" }

// Record is one record of a Stage's stream, from the records the tab signed.
func (d *demoDelivery) Record(_ context.Context, ns, name, id string) (*delivery.RecordView, error) {
	_, recs, _, err := d.history(ns, name)
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		if rec.ID == id {
			v := delivery.RecordViewOf(ns, name, rec, d.trust(), stamp(d.now()))
			return &v, nil
		}
	}
	return nil, notFound("record " + id + " of Stage " + stageKey(ns, name))
}

func (d *demoDelivery) History(_ context.Context, ns, name string, _ *delivery.StageObject) (*delivery.History, error) {
	h, _, _, err := d.history(ns, name)
	return h, err
}

func (d *demoDelivery) Blame(_ context.Context, ns, name, digest string) (*delivery.Blame, error) {
	h, recs, ops, err := d.history(ns, name)
	if err != nil {
		return nil, err
	}
	return delivery.BlameOf(h, recs, ops, digest), nil
}

func (d *demoDelivery) Undo(ctx context.Context, ns, name, _ string) (*delivery.Undo, error) {
	op, err := d.Get(ctx, ns, name)
	if err != nil {
		return nil, err
	}
	st, _ := d.Stage(ctx, ns, op.Spec.Stage)
	u, req := delivery.UndoOf(op, false, st)
	if req == nil {
		return u, nil
	}
	p, err := d.Plan(ctx, *req)
	if err != nil {
		return nil, err
	}
	u.Planned(*req, p)
	return u, nil
}

// local is req on the demo's one cluster, its own only member (delivery.LocalRequest). A real promoter places a
// published service's Stages from its ladder as soon as it is published; the demo places the one a member request asks
// for when it is first asked (in the environment's namespace, from the registry), so a service Delivery lists as Not
// delivered yet delivers to its first environment through the same request the CLI sends. The caller holds the lock.
func (d *demoDelivery) local(req delivery.Request) (delivery.Request, error) {
	if !req.MemberMode() {
		return req, nil
	}
	if rev, ok := d.publishedRevision(req.Service, req.To); ok && !slices.ContainsFunc(d.stages, func(st *delivery.StageObject) bool {
		return st.Spec.Service.Name == req.Service && delivery.SameEnvironment(st.Spec.Environment, req.Environment)
	}) {
		if d.locked == nil {
			d.locked = map[string]delivery.Revision{}
		}
		if d.placed == nil {
			d.placed = map[string]bool{}
		}
		d.locked[rev.Digest], d.placed[req.Service] = rev, true
		st := d.registryStage(req.Service, req.Environment, req.Environment)
		delivery.Publish(&st.Status, rev.Digest)
		d.stages = append(d.stages, st)
	}
	stages := make([]delivery.StageObject, len(d.stages))
	for i, st := range d.stages {
		stages[i] = *st
	}
	return delivery.LocalRequest(req, stages)
}

// publishedRevision is the revision of service published at digest, as the fleet reads it; false when none is.
func (d *demoDelivery) publishedRevision(service, digest string) (delivery.Revision, bool) {
	if d.fleet == nil || digest == "" {
		return delivery.Revision{}, false
	}
	q, err := d.fleet(context.Background())
	if err != nil || q == nil {
		return delivery.Revision{}, false
	}
	for _, r := range q.SnapshotForSerialization().Revisions {
		if r.Digest == digest && r.Contract != nil && r.Contract.Service.Name == service {
			return delivery.Revision{Digest: digest, ContractRef: r.ResolvedRef, Bundle: &contract.Bundle{Contract: r.Contract}}, true
		}
	}
	return delivery.Revision{}, false
}

func (d *demoDelivery) Plan(_ context.Context, req delivery.Request) (delivery.PlanAnswer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	actor := personas[d.persona]
	req, err := d.local(req)
	if err != nil {
		return delivery.PlanAnswer{}, err
	}
	p, _, err := d.plan(req, actor)
	if err != nil {
		return delivery.PlanAnswer{Plan: p}, err
	}
	return d.answer(p, req, actor), nil
}

func (d *demoDelivery) Propose(_ context.Context, req delivery.Request) (*delivery.OperationObject, delivery.PlanAnswer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	actor := personas[d.persona]
	req, err := d.local(req)
	if err != nil {
		return nil, delivery.PlanAnswer{}, err
	}
	o, p, err := d.propose(req, actor)
	d.changed()
	if err != nil {
		return nil, delivery.PlanAnswer{Plan: p}, err
	}
	if d.proposed != nil {
		if err := d.proposed(o, actor.User); err != nil {
			return nil, delivery.PlanAnswer{Plan: p}, err
		}
	}
	c := clone(*o)
	return &c, d.answer(p, req, actor), nil
}

// answer is p with what proposing it leads to for actor, as the cluster
// dashboard answers it. The caller holds the lock and planned req, so its
// Stage is there.
func (d *demoDelivery) answer(p delivery.Plan, req delivery.Request, actor story.Persona) delivery.PlanAnswer {
	return delivery.AnswerPlan(p, actor.Class(), d.stage(req.Namespace, req.Stage).Spec)
}

// Approve is the promoter consuming a person's decision; the dashboard
// already refused agents, stale sign-ins and other teams.
func (d *demoDelivery) Approve(_ context.Context, ns, name string, decision delivery.Decision, note string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	if err := viewOnly(personas[d.persona]); err != nil {
		return "", err
	}
	o := d.op(ns, name)
	if o == nil || o.Status.Phase != delivery.PhaseHeld {
		return "", dashboard.Refuse(http.StatusConflict, refusal.NotHeld, "The operation "+name+" is not waiting for a decision")
	}
	c := d.caller()
	approval := d.decide(o, c, decision, note, "recorder")
	if d.decided != nil {
		if err := d.decided(o, c.User, decision); err != nil {
			return "", err
		}
	}
	return approval, nil
}

// decide records c's decision on the held o and acts on it: what the
// promoter does when it consumes an Approval. signer is who signed the
// approval record: the person keyless, or the recorder on their behalf (the
// dashboard path).
func (d *demoDelivery) decide(o *delivery.OperationObject, c delivery.Caller, decision delivery.Decision, note, signer string) string {
	name := o.Metadata.Name
	d.n++
	approval := fmt.Sprintf("%s-approval-%d", name, d.n)
	d.approvals[approval] = delivery.ApprovalSpec{Operation: name, OperationUID: o.Metadata.UID, IntentDigest: o.Spec.IntentDigest,
		Decision: decision, Note: note, By: c.User, AuthTime: c.AuthTime, Groups: c.Groups}
	access := d.accessOf(personaOf(c.User), o.Metadata.Namespace, d.stage(o.Metadata.Namespace, o.Spec.Stage).Spec.WorkloadOf())
	_, by := c.Policy.ClassifyBy(c.Identity)
	rec := delivery.ApprovalRecord{Name: approval, By: c.User, Decision: decision, Note: note, AuthTime: c.AuthTime,
		ClassifiedBy: by, Access: access.Phrase(), AccessSource: access.Source, AccessAt: access.At,
		Record: recordID(approval), Signer: &delivery.ApprovalSigner{Kind: signer}}
	if signer == "recorder" {
		rec.Signer.OnBehalfOf = &delivery.ApprovalBehalf{User: c.User, Verified: "admission"}
	}
	delivery.TakeApproval(o, rec)
	var owners []string
	if o.Status.Plan != nil {
		owners = o.Status.Plan.Floor.Owners
	}
	o.Status.ApprovedTeams = delivery.AnsweredTeams(c.Policy, o.Status.Plan, d.approvals[approval], o.Status.ApprovedTeams)
	waiting := delivery.TeamsWaiting(owners, o.Status.ApprovedTeams)
	switch {
	case decision != delivery.Reject && len(waiting) > 0: // every team asked answers
		o.Status.Message = c.User + " answered; the change still waits for " + strings.Join(waiting, ", ")
	case decision == delivery.Reject && o.Status.Applied: // a rejected unknown: it fails and rolls back
		o.Status.Reason = "RejectedByHuman: " + c.User + ": " + note
		d.conclude(o, delivery.Failed, "")
		d.autoRollback(o, nil, "a person rejected the unknown")
	case decision == delivery.Reject:
		o.Status.Reason = "RejectedByHuman: " + c.User + ": " + note // the operator's wording, the reason included (R7-07)
		d.conclude(o, delivery.Rejected, "")
	case o.Status.Applied: // an accepted unknown after release
		o.Status.Reason = "AcceptedUnknown: " + c.User + " accepted the unknown"
		d.conclude(o, delivery.Succeeded, delivery.AcceptedUnknown)
	case o.Spec.Type == delivery.TypeTrust:
		d.confirmSigner(o, c, approval)
	case o.Spec.Type == delivery.TypeAutonomyRamp:
		d.applyRamp(o)
	case o.Spec.Type == delivery.TypeAdopt:
		d.switchSource(o)
	case d.delivers[o.Metadata.UID] != nil:
		d.delivers[o.Metadata.UID]()
	default:
		o.Status.Question = ""
		d.start(o)
	}
	return approval
}

func (d *demoDelivery) Cancel(_ context.Context, ns, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := viewOnly(personas[d.persona]); err != nil {
		return err
	}
	i := slices.IndexFunc(d.ops, func(o *delivery.OperationObject) bool { return o.Metadata.Namespace == ns && o.Metadata.Name == name })
	switch {
	case i < 0:
		return notFound("operation " + stageKey(ns, name))
	case d.ops[i].Status.Applied || d.ops[i].Status.Phase == delivery.PhaseConcluded:
		return dashboard.Refuse(http.StatusConflict, refusal.TooLate, "The operation "+name+" already moved the pointer or concluded")
	}
	// as the promoter's finalizer does (preApplyExits): the cancelled operation concludes Cancelled and keeps its record,
	// so the decision page still reads it, as Withdrawn (cold test 10 B3)
	d.ops[i].Status.Reason = "Cancelled: cancelled before the pointer moved"
	d.conclude(d.ops[i], delivery.Cancelled, "")
	d.changed()
	return nil
}

func (d *demoDelivery) Describe(_ context.Context, st *delivery.StageObject, digest string) delivery.Revision {
	r, ok := d.locked[digest]
	if !ok {
		r, ok = orgRevision(st.Spec.Service.Name, digest) // the organization's (source_delivery_org.go)
	}
	if !ok {
		r, ok = selfRevision(st.Spec.Service.Name, digest)
	}
	if !ok {
		r, ok = rolloutRevision(st.Spec.Service.Name, digest)
	}
	if !ok {
		r, ok = simRevision(st.Spec.Service.Name, digest)
	}
	if !ok {
		var err error
		if r, err = story.Revision(st.Spec.Service.Name, versionOf(st.Spec.Service.Name, digest)); err != nil || r.Digest == "" {
			r = delivery.Revision{Digest: digest, Err: "not a version in this demo"}
		}
	}
	r.Repository = deployRepository(st.Spec.Service.Name, r.Bundle)
	return r
}

// deployRepository is the repository a demo applier fetches service's
// versions from, as delivery.ResolveRevision names the one it read even when
// the artifact cannot be: the contract's publish.deploy artifact, else the
// story's deploy/<service>.
func deployRepository(service string, b *contract.Bundle) string {
	if b != nil && b.Contract != nil && b.Contract.Publish != nil {
		for _, a := range b.Contract.Publish.Artifacts {
			if a.Name == b.Contract.Publish.Deploy {
				return contract.TrimOCIScheme(a.Ref)
			}
		}
	}
	return story.Domain + "/deploy/" + service
}

// PublishRefusals is the one refused publish of the story (B4), one
// refused promote and one member's rejected promote (demoMemberRefusal). payments 2.4.3 removes a field, so the version rule asks
// for a major; the classification is pkg/diff over the two story contracts,
// and nothing here signed or checked that refusal. The refused promote shows
// the row a cluster lists for a version the manifest inspector refused: it is
// simulated, so it names no record (the tab keeps none for it) and says it is
// not verified. All three are fixed data. Beside them, the refused provision
// of the narrative fleet (refusedProvision), once main wires it.
func (d *demoDelivery) PublishRefusals(context.Context, string) (*dashboard.PublishRefusals, error) {
	base, _ := story.Bundle("payments", "2.4.2")
	tried, _ := story.Bundle("payments", "2.4.3")
	c := diff.Compare(context.Background(), base.Contract, tried.Contract, base.FS, tried.FS).Classification
	bump := diff.RequiredBump(c, "2.4.2")
	d.mu.Lock()
	provision := clone(d.provisionRefused)
	d.mu.Unlock()
	refusedPublish := dashboard.PublishRefusal{Service: "payments", Version: "2.4.3", Check: "version", Baseline: "2.4.2",
		RequiredBump: string(bump), Actor: story.PayAgent.User, At: stamp(d.now().Add(-3 * time.Hour)), Verified: false,
		Reason: fmt.Sprintf("the change is %s, so it needs a %s bump from 2.4.2", c, bump)}
	refusedPromote := dashboard.PublishRefusal{Service: "pay-agent", Version: "1.1.0", Check: "manifests", Namespace: story.Prod, Stage: "pay-agent",
		Digest: story.ArtifactDigest("pay-agent", "1.1.0"), At: stamp(d.now().Add(-2 * time.Hour)),
		Reason: "the manifest inspector refuses what the version applies: ClusterRoleBinding pay-agent-admin is cluster-scoped"}
	return &dashboard.PublishRefusals{Completeness: "complete", Provision: provision,
		Note: "Simulated: one fixed refused publish, one fixed refused promote and one fixed promote a member rejected, from the payments story; a cluster reads refused publishes and promotes from each service's contract bundle repository and delivery record stream, and a hub reads what its members refused from their request streams. " +
			"The bump is computed by Pacto's diff; nothing here signed or checked the refused publish or the member's answer, and the refused promote is simulated with no record kept here.",
		Refusals: []dashboard.PublishRefusal{refusedPublish.Next(delivery.PublishRefusal{Service: refusedPublish.Service, Version: refusedPublish.Version,
			Baseline: refusedPublish.Baseline, RequiredBump: refusedPublish.RequiredBump, Message: refusedPublish.Reason}.Refusal()),
			refusedPromote.Next(refusal.New(refusal.ManifestRefused, story.Prod+"/pay-agent", refusedPromote.Reason)),
			demoMemberRefusal()}}, nil
}

// wire serves d from opts: the delivery views and the simulated signed-in
// session. Callers carry the story's policy (team-orders is team orders;
// service accounts are agents).
func (d *demoDelivery) wire(opts *dashboard.Options) {
	opts.Delivery = func(*http.Request) (dashboard.DeliveryAPI, error) { return d, nil }
	d.fleet = opts.Fleet
	opts.Auth = &dashboard.Auth{Login: true, State: d.State}
	opts.Adoptions = d.adoptions(true)
	opts.SelfNamespace = selfNamespace
}

// WorkloadAccess answers a SelfSubjectAccessReview for the persona from
// story.MayUpdate, the rights the kind demo binds.
func (d *demoDelivery) WorkloadAccess(_ context.Context, ns string, w delivery.WorkloadRef) delivery.WorkloadAccess {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.accessOf(personas[d.persona], ns, w)
}

// accessOf is what a SelfSubjectAccessReview answers for p on w in ns, as
// of the demo's clock (not advanced).
func (d *demoDelivery) accessOf(p story.Persona, ns string, w delivery.WorkloadRef) delivery.WorkloadAccess {
	a, _ := delivery.AccessFor(delivery.StageSpec{Workload: &w}, ns)
	if a.Unverified != "" {
		return a
	}
	at := d.at
	if at.IsZero() {
		at = d.now()
	}
	// The story's alice updates the workloads of the story's Stages.
	mine := p.Name == storyAlice.Name && slices.Contains(storyLadder, ns)
	a.Allowed, a.Source, a.At = mine || story.MayUpdate(p, ns), delivery.AccessBySelfReview, stamp(at)
	return a
}

// Can: the demo has no RBAC on delivery objects, so every persona but the
// view-only one may ask for anything; the promoter's own rules and the update
// rights of WorkloadAccess still shape what is offered.
func (d *demoDelivery) Can(context.Context, string, string, string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.persona != viewer.Name, nil
}

// Trust: the demo installation's rule for ghcr.io/trianalab and the pins
// people confirmed, beside what its Stages' registry watch judged.
func (d *demoDelivery) Trust(_ context.Context, stages []delivery.StageObject, ops []delivery.OperationObject) (*delivery.TrustView, error) {
	d.mu.Lock()
	pins := clone(d.pins)
	d.mu.Unlock()
	v := delivery.TrustOf(demoPublishers, stages, ops, func(ns string, s delivery.ServiceRef) []delivery.IdentityPin {
		return pinsIn(pins[s.Name], ns)
	})
	v.AsOf, v.Completeness = stamp(d.now()), "complete"
	return &v, nil
}

// StageNamespaces: everyone reads every Stage cluster-wide here, so the
// dashboard never asks.
func (d *demoDelivery) StageNamespaces(context.Context) ([]string, error) { return nil, nil }

// managedStage marks s as a Stage Pacto created from the installation
// ladder, as the promoter writes it: on test the Argo CD Application already
// running payments makes the placement observed; prod took the namespace
// named after it, which alice's first approval confirmed.
func managedStage(s *delivery.StageObject) {
	ns := s.Metadata.Namespace
	p := delivery.Placement{Namespace: ns, Provenance: delivery.PlacementObserved, Source: delivery.PlacementFromGitOps,
		Evidence: "Argo CD Application " + ns + "/" + s.Spec.ApplyRef.Name + " already runs it"}
	if ns == story.Prod {
		p.Provenance, p.Source, p.Evidence = delivery.PlacementDefault, delivery.PlacementFromRungName, "the namespace named after the environment"
	}
	s.Metadata.Labels = delivery.ManagedLabels(s.Spec.Service, s.Spec.Environment)
	s.Metadata.Annotations = delivery.PlacementAnnotations(delivery.DesiredFromLadder, p)
	if ns == story.Prod {
		s.Metadata.Annotations[delivery.PlacementConfirmedByAnnotation] = story.Alice.User
	}
}

// demoLeaf is the installation ladder rung a person confirmed before the
// story starts, a leaf fed from the registry.
const demoLeaf = "preview"

// Environments is what the promoter publishes about the installation
// ladder: the chain the chart declares, one confirmed leaf, one open
// proposal inferred from namespaces and, privately, where each environment
// of a delivered service runs. checkout's preview environment is refused,
// and fraud's runs where Helm owns it, so Pacto adds no applier there.
// Everyone here may read every row.
// Members are the hub's member plans of service (source_clusters.go).
func (d *demoDelivery) Members(_ context.Context, service string, envs []string) []delivery.MemberPlan {
	return demoMemberPlans(service, envs)
}

// Heartbeat is a promoter that renewed its Lease just now: the demo's one
// paused Stage says why through the DeliveryPaused it reported.
func (d *demoDelivery) Heartbeat(context.Context) (*time.Time, *int32, error) {
	now, duration := d.now(), int32(90)
	return &now, &duration, nil
}

// Quota is the pod quota of a Stage's namespace as the platform team set it:
// 40 pods, most used by the namespace's other workloads, and the 3 replicas
// each demo workload runs, so a scale-override has a few pods of room.
func (d *demoDelivery) Quota(_ context.Context, ns string, w delivery.WorkloadRef) (*delivery.NamespaceQuota, error) {
	running := 3
	return &delivery.NamespaceQuota{Name: ns, Namespace: ns, Pods: 40, Used: 28 + len(ns+w.Name)%9, Running: &running}, nil
}

// Backups are the backups of a Stage's namespace a restore can name: this
// morning's volume snapshot, yesterday's Velero
// backup and a database base backup three days old, at the demo's clock;
// subscriptions keeps its own runs (source_backups.go). Each Back up now
// that concluded there adds the backup it took, newest first, so the
// restore dialog and the restore gate both see it (fleet.BoxRuns).
func (d *demoDelivery) Backups(_ context.Context, ns string) ([]delivery.Backup, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.backupsIn(ns), nil
}

// ContinuousLogs are the WAL archives the simulated cluster keeps: each
// database with a backup bucket from the moment the version that adds it
// first ran (startLogs), and subscriptions' database, whose archive is
// older than its retention. Every namespace reads them all: each is named
// by its claim, which is how a box finds its own (fleet.BoxLogs).
func (d *demoDelivery) ContinuousLogs(context.Context, string) ([]fleet.ContinuousLog, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.logsIn(), nil
}

// logsIn is ContinuousLogs with d.mu held, by name.
func (d *demoDelivery) logsIn() []fleet.ContinuousLog {
	var out []fleet.ContinuousLog
	if name := delivery.ResourceName("", backupsService, "database", "production"); d.logs[name].Name == "" {
		out = append(out, fleet.ContinuousLog{Name: name, Days: 7, Since: stamp(d.now().Add(-30 * 24 * time.Hour)), Via: "Cluster.postgresql.cnpg.io " + name + " retentionPolicy 7d"})
	}
	for _, k := range slices.Sorted(maps.Keys(d.logs)) {
		out = append(out, d.logs[k])
	}
	return out
}

// startLogs starts the WAL archive of each configuration of next that
// names a backup bucket, as its CloudNativePG cluster does once st runs
// it, at at (RFC 3339); one already started keeps its start.
func (d *demoDelivery) startLogs(st *delivery.StageObject, next delivery.Revision, at string) {
	if next.Bundle == nil || next.Bundle.Contract == nil {
		return
	}
	for _, c := range next.Bundle.Contract.Configurations {
		if b, _ := c.Values["backupBucket"].(string); b == "" {
			continue
		}
		name := delivery.ResourceName(st.Spec.Service.Domain, st.Spec.Service.Name, c.Name, st.Spec.Environment)
		if _, ok := d.logs[name]; ok {
			continue
		}
		days := int32(7) // the starter postgresql's default retention
		if n, err := strconv.Atoi(fmt.Sprint(c.Values["backupRetentionDays"])); err == nil && n > 0 && n <= 35 {
			days = int32(n)
		}
		if d.logs == nil {
			d.logs = map[string]fleet.ContinuousLog{}
		}
		d.logs[name] = fleet.ContinuousLog{Name: name, Days: days, Since: at, Via: fmt.Sprintf("Cluster.postgresql.cnpg.io %s retentionPolicy %dd", name, days)}
	}
}

// backupsIn is Backups with d.mu held.
func (d *demoDelivery) backupsIn(ns string) []delivery.Backup {
	var taken []delivery.Backup
	named := map[string]int{}
	// a Back up now is recorded on the service's Stage, whose namespace is often not the one the box runs in (Stage
	// prod/payments-webhooks, box in payments), so every namespace lists it: it is named by its claim, which is how a
	// box finds its own runs (fleet.BoxRuns), and the data page shows it once it is done (cold test 11 C10). R11-02: every
	// one that ended is listed, a failed or rejected one as a failed run with its reason, as its run record counts it on
	// the service's figure, so a box's backups figure never drops a run its service's counts
	for _, o := range d.ops {
		if o.Spec.Type != delivery.TypeBackup || o.Status.Outcome == "" || o.Status.Plan == nil || o.Status.Plan.Provision == nil {
			continue
		}
		for _, c := range o.Status.Plan.Provision.Changes {
			at, _ := time.Parse(time.RFC3339, o.Status.Times.Finished)
			// R16-15: each run is its own backup, named once: two Back up now in one minute (the demo's still clock) read as
			// one backup to every reader keyed by name (Metrics, the range) while the list showed two
			base := c.Name + "-" + at.UTC().Format("0102-1504")
			named[base]++
			b := delivery.Backup{Name: base, Kind: "Backup.postgresql.cnpg.io", Taken: o.Status.Times.Finished}
			if n := named[base]; n > 1 {
				b.Name = fmt.Sprintf("%s%c", base, rune('a'+n-1)) // 1200b: never a trailing -<n>, which reads as a uuid
			}
			if o.Status.Outcome != delivery.Succeeded {
				b.Failed = cmp.Or(o.Status.Reason, o.Status.Message, string(o.Status.Outcome))
			}
			taken = append([]delivery.Backup{b}, taken...)
		}
	}
	day := d.now().UTC().Truncate(24 * time.Hour).Add(6 * time.Hour)
	if day.After(d.now()) {
		day = day.Add(-24 * time.Hour)
	}
	if ns == backupsNamespace {
		return append(taken, demoBackupRuns(day.Add(-4*time.Hour))...)
	}
	return append(taken,
		delivery.Backup{Name: ns + "-data-0600", Kind: "VolumeSnapshot", Taken: day.Format(time.RFC3339)},
		delivery.Backup{Name: ns + "-daily", Kind: "Backup.velero.io", Taken: day.Add(-24 * time.Hour).Format(time.RFC3339)},
		delivery.Backup{Name: ns + "-base", Kind: "Backup.postgresql.cnpg.io", Taken: day.Add(-72 * time.Hour).Format(time.RFC3339)})
}

func (d *demoDelivery) Environments(context.Context) (*delivery.EnvironmentsView, []delivery.PlacementRow, bool, error) {
	now := d.now()
	declared := d.orgLadderRungs()
	proposal := delivery.ProposeLadder([]string{story.Test, story.Prod, demoLeaf}, delivery.LadderInput{
		Namespaces: []string{"checkout-perf", "orders-perf", "payments-perf"}, Services: []string{"checkout", "orders", "payments"}})
	view := &delivery.EnvironmentsView{Declared: declared, Proposal: proposal, ProposalDigest: delivery.ProposalDigest(proposal),
		Confirmed: []delivery.LadderRung{{Name: demoLeaf, Source: "namespaces *-preview, 2 found", Provenance: delivery.RungConfirmed}},
		Record:    recordID("ladder"), ConfirmedBy: story.Alice.User, ConfirmedAt: stamp(now.Add(-24 * time.Hour)),
		Repository: "registry.pacto.demo/story/approvals", Stream: clusterID + "/pacto-delivery/ladder",
		UnplacedCount: 2, AsOf: stamp(now), Completeness: "complete"}
	d.mu.Lock()
	by, at := d.ladderBy, d.ladderAt
	d.mu.Unlock()
	if by != "" {
		for _, r := range proposal {
			r.Provenance = delivery.RungConfirmed
			view.Confirmed = append(view.Confirmed, r)
		}
		view.Proposal, view.ProposalDigest = nil, ""
		view.Record, view.ConfirmedBy, view.ConfirmedAt = recordID("ladder:"+at), by, at
	}
	rows := []delivery.PlacementRow{
		{Service: "payments", Environment: story.Test, Source: delivery.DesiredFromLadder, Stage: stageKey(story.Test, "payments")},
		{Service: "payments", Environment: story.Prod, Source: delivery.DesiredFromLadder, Stage: stageKey(story.Prod, "payments")},
		{Service: "checkout", Environment: demoLeaf, Source: delivery.DesiredFromConfirmed, Placement: &delivery.Placement{Namespace: "orders",
			Provenance: delivery.PlacementInferred, Source: delivery.PlacementFromInferred, Evidence: "the workload checkout was inferred from",
			Refused: "namespace orders belongs to orders (team-orders)"}},
		{Service: "fraud", Environment: demoLeaf, Source: delivery.DesiredFromConfirmed, Placement: &delivery.Placement{Namespace: "fraud",
			Provenance: delivery.PlacementUnknown, Evidence: "owned by Helm (release fraud, release annotations): Pacto does not add another applier"}},
	}
	return view, rows, true, nil
}

// ConfirmLadder records the caller's confirmation of the open proposal, as
// the promoter counts a signed ladder record: the proposed rungs become
// confirmed and the proposal closes.
func (d *demoDelivery) ConfirmLadder(ctx context.Context, digest string) (string, error) {
	v, _, _, _ := d.Environments(ctx)
	if v.ProposalDigest != digest {
		return "", dashboard.Refuse(http.StatusConflict, refusal.PlanStale, "the proposal changed since you read it: read it again")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := viewOnly(personas[d.persona]); err != nil {
		return "", err
	}
	d.ladderBy, d.ladderAt = d.caller().User, stamp(d.now())
	d.changed()
	return recordID("ladder:" + d.ladderAt), nil
}

// recordID is a stable stand-in record id for s.
func recordID(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Day2Facts is the Stage's workload, its namespace's pod quota (Quota),
// the backups a restore can name (Snapshots) and every backup run (Runs), as
// the simulated cluster keeps them.
// Every simulated namespace runs a CloudNativePG cluster that keeps its WAL
// archive for a week (its base backup is one of the backups), so a
// point-in-time restore reaches seven days back. With no Stage it reads the
// namespace alone, as the dashboard does for a service no Stage delivers.
func (d *demoDelivery) Day2Facts(ctx context.Context, ns, name string) (delivery.Day2Facts, error) {
	b, _ := d.Backups(ctx, ns)
	days := int32(7)
	logs, _ := d.ContinuousLogs(ctx, ns)
	out := delivery.Day2Facts{Namespace: ns, Snapshots: delivery.Completed(b), Runs: b, PointInTimeDays: &days, PointInTimeVia: "Cluster.postgresql.cnpg.io " + ns + "-db retentionPolicy 7d", Logs: logs}
	if name == "" {
		return out, nil
	}
	d.mu.Lock()
	st := d.stage(ns, name)
	d.mu.Unlock()
	if st == nil {
		return delivery.Day2Facts{}, notFound("Stage " + stageKey(ns, name))
	}
	w := st.Spec.WorkloadOf()
	q, _ := d.Quota(ctx, ns, w)
	replicas, pods, used := int32(*q.Running), int64(q.Pods), int64(q.Used)
	out.Workload, out.Replicas, out.Quota, out.Pods, out.PodsUsed = w.Kind+" "+w.Name, &replicas, q.Name, &pods, &used
	return out, nil
}
