package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
)

// policySnapshot is cluster's snapshot at asOf carrying policy.
func policySnapshot(cluster string, asOf time.Time, policy *delivery.OwnerPolicy) delivery.TargetSnapshot {
	s := ledgerSnapshot(cluster, asOf)
	s.OwnerPolicy = policy
	return s
}

func approvers(names ...string) *delivery.OwnerPolicy {
	p := &delivery.OwnerPolicy{}
	for _, n := range names {
		p.DefaultApprovers = append(p.DefaultApprovers, delivery.SignerRule{Name: n, Issuer: personIssuer, Subject: `^` + n + `@acme\.com$`})
	}
	return p
}

// readOwnerPolicy reads the owner policy beside e's registry with trust.
func (e *snapEnv) readOwnerPolicy(t *testing.T, trust string) (*delivery.OwnerPolicy, string) {
	t.Helper()
	svc := &Service{sys: sysDeps{now: func() time.Time { return snapNow }}}
	return svc.OwnerPolicy(t.Context(), strings.TrimSuffix(e.repo, delivery.TargetSnapshotRepository)+"invoices", trust)
}

func TestOwnerPolicyAgreeingClusters(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
	e.push(t, e.key, snapB, policySnapshot(snapB, snapNow, approvers("admin")))
	p, why := e.readOwnerPolicy(t, trustFile(t, e.scoped("rec", snapA, snapB)))
	if p == nil || why != "" || p.DefaultApprovers[0].Name != "admin" {
		t.Fatalf("%+v %q", p, why)
	}
}

func TestOwnerPolicyDisagreementIsUnverified(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
	e.push(t, e.key, snapB, policySnapshot(snapB, snapNow, approvers("admin", "dev")))
	if p, why := e.readOwnerPolicy(t, trustFile(t, e.scoped("rec", snapA, snapB))); p != nil || why != "clusters disagree on the owner policy" {
		t.Fatalf("%+v %q", p, why)
	}
}

func TestOwnerPolicyStaleSnapshotUnused(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow.Add(-16*time.Minute), approvers("admin")))
	if p, why := e.readOwnerPolicy(t, trustFile(t, e.scoped("rec", snapA))); p != nil || !strings.HasPrefix(why, "stale:") {
		t.Fatalf("%+v %q", p, why)
	}
}

func TestOwnerPolicyUnscopedKeyUnused(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
	bare := filepath.Join(t.TempDir(), "recorder.pub.pem")
	_ = os.WriteFile(bare, []byte(e.pub), 0o600)
	if p, why := e.readOwnerPolicy(t, bare); p != nil || !strings.HasPrefix(why, "unscoped:") {
		t.Fatalf("%+v %q", p, why)
	}
}

func TestOwnerPolicyNoTrustIsUnverified(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
	if p, why := e.readOwnerPolicy(t, ""); p != nil || !strings.HasPrefix(why, "trust missing") {
		t.Fatalf("%+v %q", p, why)
	}
	if p, why := e.readOwnerPolicy(t, filepath.Join(t.TempDir(), "absent.yaml")); p != nil || !strings.HasPrefix(why, "trust unreadable") {
		t.Fatalf("%+v %q", p, why)
	}
}

func TestOwnerPolicyNoSectionIsUnverified(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, nil))
	if p, why := e.readOwnerPolicy(t, trustFile(t, e.scoped("rec", snapA))); p != nil || !strings.Contains(why, "carries no owner policy") {
		t.Fatalf("%+v %q", p, why)
	}
}

func TestOwnerPolicySnapshotUnusable(t *testing.T) {
	t.Parallel()
	trustOf := func(t *testing.T, e *snapEnv) string { return trustFile(t, e.scoped("rec", snapA, snapB)) }
	for name, c := range map[string]struct {
		setup func(t *testing.T, e *snapEnv)
		want  string
	}{
		"none": {func(*testing.T, *snapEnv) {}, "no target snapshot was found"},
		"partial": {func(t *testing.T, e *snapEnv) {
			s := policySnapshot(snapA, snapNow, approvers("admin"))
			s.Completeness = fleet.CompletenessPartial
			e.push(t, e.key, snapA, s)
		}, "partial:"},
		"cluster": {func(t *testing.T, e *snapEnv) {
			e.push(t, e.key, snapB, policySnapshot(snapA, snapNow, approvers("admin")))
		}, "names cluster"},
		"verify": {func(t *testing.T, e *snapEnv) {
			other := newSnapEnv(t)
			pushAt(t, e.repo, other.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
		}, "does not verify"},
		"fetch": {func(t *testing.T, e *snapEnv) {
			e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
			e.fail.Store("/blobs/")
		}, "could not be read"},
		"list": {func(t *testing.T, e *snapEnv) {
			e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
			e.status.Store(http.StatusInternalServerError)
		}, "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newSnapEnv(t)
			trust := trustOf(t, e)
			c.setup(t, e)
			if p, why := e.readOwnerPolicy(t, trust); p != nil || !strings.Contains(why, c.want) {
				t.Fatalf("%+v %q, want %q", p, why, c.want)
			}
		})
	}
}

func TestOwnerPolicyFromPath(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "policy.json")
	_ = os.WriteFile(p, []byte(`{"defaultApprovers":[{"name":"admins","issuer":"`+personIssuer+`","subject":"^a@acme\\.com$"}]}`), 0o600)
	svc := &Service{OwnerPolicyPath: p}
	if pol, why := svc.OwnerPolicy(t.Context(), "unused/x", "unused"); pol == nil || why != "" || pol.DefaultApprovers[0].Name != "admins" {
		t.Fatalf("%+v %q", pol, why)
	}
	svc.OwnerPolicyPath = filepath.Join(t.TempDir(), "absent.json")
	if pol, why := svc.OwnerPolicy(t.Context(), "unused/x", ""); pol != nil || why == "" {
		t.Fatalf("%+v %q", pol, why)
	}
}

func TestOwnerPolicyTooManyClusters(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	desc := e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
	repo, _ := ocireferrer.Open(e.repo, ocireferrer.Options{})
	for i := range delivery.MaxTargetSnapshots {
		if err := repo.Tag(t.Context(), desc, fmt.Sprintf("cluster-z%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if p, why := e.readOwnerPolicy(t, trustFile(t, e.scoped("rec", snapA))); p != nil || !strings.Contains(why, "could not all be listed") {
		t.Fatalf("%+v %q", p, why)
	}
}

// TestOwnerPolicyDeniedSnapshotIsNamed: a pacto-targets repository that
// refuses the read credentials is named as such, never as no snapshot.
func TestOwnerPolicyDeniedSnapshotIsNamed(t *testing.T) {
	e := newSnapEnv(t)
	t.Setenv("PACTO_REGISTRY_TOKEN", "ci-token")
	e.status.Store(http.StatusForbidden)
	if p, why := e.readOwnerPolicy(t, trustFile(t, e.scoped("rec", snapA))); p != nil || !strings.Contains(why, "refused these credentials a read of "+e.repo) {
		t.Fatalf("%+v %q", p, why)
	}
}

// TestOwnerPolicyMissingScopedClusterIsUnverified: every cluster the trust
// config scopes a key to must have its snapshot read before the owner
// policy is the clusters' one (attack: someone who can delete registry
// tags drops the snapshot of every cluster whose policy is stricter and
// leaves only the most permissive one to compare).
func TestOwnerPolicyMissingScopedClusterIsUnverified(t *testing.T) {
	t.Parallel()
	e := newSnapEnv(t)
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin", "dev")))
	p, why := e.readOwnerPolicy(t, trustFile(t, e.scoped("rec", snapA, snapB)))
	if p != nil || !strings.Contains(why, "cluster "+snapB) || !strings.Contains(why, "missing") {
		t.Fatalf("%+v %q", p, why)
	}
}

// TestClientPlanReadsTheOwnerPolicy: a client plan (Delivery.CheckOfferings)
// judges an offering declaration with the owner policy the target
// snapshots beside the offering carry, as the operator judges it with the
// policy it mounts: a signer entry naming no repositories covers the
// members of the team that owns the repository, so the client plan and
// the operator agree (the client plan read no owner policy and reported
// every such declaration unknown).
func TestClientPlanReadsTheOwnerPolicy(t *testing.T) {
	e := newSnapEnv(t)
	owners := &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{"t": {{Issuer: personIssuer, Subject: `^ana@acme\.com$`}}},
		TeamRepositories: map[string][]string{"t": {strings.TrimSuffix(e.repo, delivery.TargetSnapshotRepository) + "*"}}}
	e.push(t, e.key, snapA, policySnapshot(snapA, time.Now(), owners))
	t.Setenv(TrustEnv, trustFile(t, e.scoped("rec", snapA)))
	p := newProvenanceChecker(descRegistry{})
	d := (&Delivery{}).checkOfferings(p, nil)
	trustingIn(p, Installation{Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: `[^@]+@acme\.com`}}}, nil)
	ref := "oci://" + strings.TrimSuffix(e.repo, delivery.TargetSnapshotRepository) + "postgresql@sha256:" + strings.Repeat("a", 64)
	got := d.Offerings(t.Context(), []string{ref})
	if len(got) != 1 || got[0].Declarers == nil || got[0].Declarers.Teams["t"] == nil {
		t.Fatalf("the client plan read no owner policy: %+v", got[0].Declarers)
	}
}

// TestClientPlanReadsTheProcessOwnerPolicy (dashboard-gate-reads-snapshot-list-reads-mount):
// in a process whose Service mounts an owner policy, the provision plan
// reads that mount, the one the process's fleet list reads, never the
// target snapshots' copy beside the offering.
func TestClientPlanReadsTheProcessOwnerPolicy(t *testing.T) {
	e := newSnapEnv(t)
	root := strings.TrimSuffix(e.repo, delivery.TargetSnapshotRepository)
	snapshot := &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{"t": {{Issuer: personIssuer, Subject: `^ana@acme\.com$`}}},
		TeamRepositories: map[string][]string{"t": {root + "*"}}}
	e.push(t, e.key, snapA, policySnapshot(snapA, time.Now(), snapshot))
	t.Setenv(TrustEnv, trustFile(t, e.scoped("rec", snapA)))
	mount := filepath.Join(t.TempDir(), "owners.json")
	if err := os.WriteFile(mount, []byte(`{"teams":{"m":[{"issuer":"`+personIssuer+`","subject":"^bo@acme\\.com$"}]},"teamRepositories":{"m":["`+root+`*"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := newProvenanceChecker(descRegistry{})
	d := (&Delivery{}).checkOfferings(p, (&Service{OwnerPolicyPath: mount}).OwnerPolicyReader())
	trustingIn(p, Installation{Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: `[^@]+@acme\.com`}}}, nil)
	got := d.Offerings(t.Context(), []string{"oci://" + root + "postgresql@sha256:" + strings.Repeat("a", 64)})
	if len(got) != 1 || got[0].Declarers == nil || got[0].Declarers.Teams["m"] == nil || got[0].Declarers.Teams["t"] != nil {
		t.Fatalf("the client plan did not read the process's mounted owner policy: %+v", got[0].Declarers)
	}
}

// TestOwnerPolicySnapshotReplay (R5-SNAPSHOT-REPLAY, owner-policy-snapshot-replay-per-repository):
// a registry writer copies genuinely signed, still fresh snapshots from
// before an owner-policy change beside a deeper repository: the reader
// reads every root beside the repository and, as they disagree, knows no
// policy. And a cluster's snapshot older than one already read never
// counts again: a stale copy pushed back over the canonical tag is
// refused.
func TestOwnerPolicySnapshotReplay(t *testing.T) {
	e := newSnapEnv(t)
	trust := trustFile(t, e.scoped("rec", snapA))
	base := strings.TrimSuffix(e.repo, delivery.TargetSnapshotRepository) // host/acme/
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
	pushAt(t, base+"payments/"+delivery.TargetSnapshotRepository, e.key, snapA, policySnapshot(snapA, snapNow.Add(-5*time.Minute), approvers("admin", "removed")))
	svc := &Service{sys: sysDeps{now: func() time.Time { return snapNow }}}
	if p, why := svc.OwnerPolicy(t.Context(), base+"payments/ledger", trust); p != nil || !strings.Contains(why, "carry different owner policies") {
		t.Fatalf("a replay beside a deeper repository: %+v %q", p, why)
	}
	if p, why := svc.OwnerPolicy(t.Context(), base+"invoices", trust); p == nil || why != "" {
		t.Fatalf("the canonical policy: %+v %q", p, why)
	}
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow.Add(-5*time.Minute), approvers("admin", "removed")))
	if p, why := svc.OwnerPolicy(t.Context(), base+"invoices", trust); p != nil || !strings.Contains(why, "replayed") {
		t.Fatalf("an older snapshot after a newer one: %+v %q", p, why)
	}
}

// TestOwnerPolicyReplayFreshProcess (owner-policy-replay-window-fresh-process,
// R5-SNAPSHOT-REPLAY-residual): the newest asOf read per cluster is kept
// beside the bundle cache, so a fresh process over the same cache refuses
// a stale copy pushed back over the canonical tag; a Service with no cache
// keeps its marks in memory, and a corrupt marks file is no mark.
func TestOwnerPolicyReplayFreshProcess(t *testing.T) {
	e := newSnapEnv(t)
	trust := trustFile(t, e.scoped("rec", snapA))
	base := strings.TrimSuffix(e.repo, delivery.TargetSnapshotRepository)
	cache := filepath.Join(t.TempDir(), "oci")
	process := func() *Service {
		return &Service{BundleStore: dirStore{dir: cache}, sys: sysDeps{now: func() time.Time { return snapNow }}}
	}
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow, approvers("admin")))
	if p, why := process().OwnerPolicy(t.Context(), base+"invoices", trust); p == nil || why != "" {
		t.Fatalf("the canonical policy: %+v %q", p, why)
	}
	e.push(t, e.key, snapA, policySnapshot(snapA, snapNow.Add(-5*time.Minute), approvers("admin", "removed")))
	if p, why := process().OwnerPolicy(t.Context(), base+"invoices", trust); p != nil || !strings.Contains(why, "replayed") {
		t.Fatalf("a fresh process took an older snapshot: %+v %q", p, why)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(cache), "owner-policy-marks.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, why := process().OwnerPolicy(t.Context(), base+"invoices", trust); p == nil || why != "" {
		t.Fatalf("a corrupt marks file: %+v %q", p, why)
	}
}
