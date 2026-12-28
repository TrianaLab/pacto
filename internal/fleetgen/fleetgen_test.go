package fleetgen

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/readiness"
	"github.com/trianalab/pacto/v5/pkg/sbom"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

var genNow = time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)

// build is the snapshot of Collection(n, seed) read as one Kubernetes source.
func build(t *testing.T, n int, seed uint64) *fleet.FleetSnapshot {
	t.Helper()
	start := time.Now()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return genNow }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, Collection(n, seed, genNow)))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("n=%d snapshot built in %v", n, time.Since(start).Round(time.Millisecond))
	return snap
}

func sizes() []int {
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		return []int{40, 400, 3000, 10000}
	}
	return []int{40, 400, 3000}
}

func TestFleetgenDeterministic(t *testing.T) {
	a, b := build(t, 400, 7), build(t, 400, 7)
	if a.SnapshotID == "" || a.SnapshotID != b.SnapshotID {
		t.Errorf("same seed, snapshots %q and %q", a.SnapshotID, b.SnapshotID)
	}
	if c := build(t, 400, 8); c.SnapshotID == a.SnapshotID {
		t.Error("another seed built the same snapshot")
	}
}

func TestFleetgenSizes(t *testing.T) {
	for _, n := range sizes() {
		snap := build(t, n, 1)
		inferred := 0
		for _, s := range snap.Services {
			if s.Inferred() {
				inferred++
			}
		}
		if len(snap.Services) != n || inferred != n*12/100 {
			t.Errorf("n=%d: %d services, %d inferred", n, len(snap.Services), inferred)
		}
	}
}

func TestFleetgenProportions(t *testing.T) {
	snap := build(t, 3000, 1)
	teams := map[string]bool{}
	for _, s := range snap.Services {
		if !s.Inferred() {
			teams[s.Owner.Team] = true
		}
	}
	if len(teams) <= 40 {
		t.Errorf("%d teams at 3000, want past 40", len(teams))
	}
	previews := map[string]bool{}
	for _, tr := range snap.Targets {
		if strings.HasPrefix(tr.Environment, "pr-") {
			previews[tr.Environment] = true
		}
	}
	if len(previews) != 30 {
		t.Errorf("%d previews running", len(previews))
	}
	q := fleet.NewQuery(snap)
	if d, err := q.EntityDetail(fleet.KindEnvironment, "pr-1"); err != nil || d.Environment.Declarations[0].Offering == "" || d.Environment.Provisioning == nil {
		t.Errorf("pr-1 names no offering: %v %+v", err, d)
	}
	checkAttention(t, q)
	if k := q.Overview().Summary.Knowledge.ContractCompleteness; k.FullyDescribed == 0 || k.FullyDescribed == k.Judged {
		t.Errorf("fully described %d of %d judged, want some and not all", k.FullyDescribed, k.Judged)
	}
}

// checkAttention asserts every seeded problem reaches attention, so the
// generated ends and links really resolve.
func checkAttention(t *testing.T, q *fleet.Query) {
	t.Helper()
	codes, cats := map[string]int{}, map[string]int{}
	for _, cat := range []string{"cross-environment", "health", "non-compliant", "out-of-range", "undeclared"} {
		list, err := q.Attention(fleet.AttentionFilter{Category: cat, Limit: fleet.MaxAttentionLimit})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range list.Items {
			codes[it.Code]++
			cats[cat]++
		}
	}
	for _, cat := range []string{"non-compliant", "out-of-range", "undeclared"} {
		if cats[cat] == 0 {
			t.Errorf("no %s item; codes %v", cat, codes)
		}
	}
	for _, code := range []string{"CROSS_ENVIRONMENT_CALL", "CROSS_ENVIRONMENT_PREVIEW_CALL", "HEALTH_FAILING"} {
		if codes[code] == 0 {
			t.Errorf("no %s item; items %v", code, codes)
		}
	}
}

// TestFleetgenValidContracts validates every revision at 400 (the history and
// wide fixtures) and at 3000 (the longest names).
func TestFleetgenValidContracts(t *testing.T) {
	col := Collection(400, 1, genNow)
	col.Revisions = append(col.Revisions, Collection(3000, 1, genNow).Revisions...)
	for _, r := range col.Revisions {
		yml, err := r.Bundle.Raw()
		if err != nil {
			t.Fatal(err)
		}
		res := validation.Validate(r.Bundle.Contract, yml, r.Bundle.FS)
		if !res.IsValid() {
			t.Fatalf("%s: %+v", r.Bundle.Contract.Service.Name, res.Errors)
		}
		if _, err := contract.Parse(strings.NewReader(string(yml))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProfileForSizes(t *testing.T) {
	want := map[int][3]int{400: {3, 16, 2}, 3000: {17, 120, 3}, 10000: {59, 400, 6}}
	for _, n := range sizes() {
		w, ok := want[n]
		if !ok {
			continue
		}
		p := ProfileFor(n)
		if p.Services != n || p.Domains != w[0] || p.Teams != w[1] || p.Clusters != w[2] || p.LongNames != (n >= 3000) {
			t.Errorf("ProfileFor(%d) = %+v", n, p)
		}
		col := Collection(n, 1, genNow)
		domains, teams, clusters := map[string]bool{}, map[string]bool{}, map[string]bool{col.Cluster.ID: true}
		for _, r := range col.Revisions {
			domains[r.Bundle.Contract.Service.Domain] = true
			teams[r.Bundle.Contract.Service.Owner.Team] = true
		}
		for _, tr := range col.Targets {
			if tr.Cluster != nil {
				clusters[tr.Cluster.ID] = true
			}
		}
		delete(teams, "platform-core")
		if !within(len(domains), w[0]) || !within(len(teams), w[1]) || len(clusters) != w[2] {
			t.Errorf("n=%d: %d domains, %d teams, %d clusters", n, len(domains), len(teams), len(clusters))
		}
	}
}

// within reports whether got is within 1 percent of want.
func within(got, want int) bool { return got*100 >= want*99 && got*100 <= want*101 }

func TestCollectionDeterministic(t *testing.T) {
	sum := func(seed uint64) string {
		h := sha256.New()
		if err := json.NewEncoder(h).Encode(Collection(400, seed, genNow)); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	if a, b := sum(7), sum(7); a != b {
		t.Errorf("same seed, collections %s and %s", a, b)
	}
	if sum(7) == sum(8) {
		t.Error("another seed built the same collection")
	}
}

// running is the revision each declared service runs, by service name.
func running(col *fleet.Collection) map[string]*contract.Contract {
	digests := map[string]bool{}
	for _, tr := range col.Targets {
		digests[tr.Digest] = true
	}
	out := map[string]*contract.Contract{}
	for _, r := range col.Revisions {
		if digests[r.Digest] {
			out[r.Bundle.Contract.Service.Name] = r.Bundle.Contract
		}
	}
	return out
}

// pctNear fails when part of whole is more than 1 point from want percent.
func pctNear(t *testing.T, what string, part, whole, want int) {
	t.Helper()
	if got := float64(part) * 100 / float64(whole); got < float64(want)-1 || got > float64(want)+1 {
		t.Errorf("%s: %d of %d is %.2f%%, want %d%%", what, part, whole, got, want)
	}
}

func TestCollectionProportions(t *testing.T) {
	p := ProfileFor(3000)
	col := Collection(3000, 1, genNow)
	run := running(col)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return genNow }, FreshnessWindow: 24 * time.Hour},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	pctNear(t, "inferred", len(col.InferredServices), p.Services, p.InferredPct)
	deps, optional, oor, ready, below, expired := 0, 0, 0, 0, 0, 0
	declared := map[[2]string]bool{}
	for name, c := range run {
		bad := false
		for _, d := range c.Dependencies {
			if d.External {
				continue
			}
			deps++
			optional += b2i(!d.Required)
			declared[[2]string{name, d.Name}] = true
			bad = bad || !strings.HasPrefix(d.Compatibility, fmt.Sprintf("^%s.", strings.SplitN(run[d.Name].Service.Version, ".", 2)[0]))
		}
		oor += b2i(bad)
		if res := readiness.Evaluate(c.Readiness, genNow); res != nil {
			ready++
			below += b2i(!res.Expired && res.Score < res.MinScore)
			expired += b2i(res.Expired)
		}
	}
	pctNear(t, "optional dependencies", optional, deps, p.OptionalDepPct)
	pctNear(t, "out of range", oor, len(run), p.OutOfRangePct)
	pctNear(t, "readiness declared", ready, len(run), p.ReadinessPct)
	pctNear(t, "readiness below minScore", below, ready, p.ReadinessBelowPct)
	pctNear(t, "readiness expired", expired, ready, p.ReadinessExpiredPct)
	pctNear(t, "observed only", observedOnly(col, declared), deps, p.ObservedOnlyPct)
	checkTargets(t, snap, p)
	ext, err := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindExternal}, OutsideContract: true, Limit: 100})
	if err != nil || ext.Total != 1 {
		t.Errorf("%v: %+v externals outside the contract", err, ext)
	}
	if len(snap.Externals) != p.Externals {
		t.Errorf("%d externals", len(snap.Externals))
	}
	// an external's label is what a page names it by: a word, never a generated code such as ext-00
	for k, x := range snap.Externals {
		if generatedCode.MatchString(x.Label) || generatedCode.MatchString(string(k)) {
			t.Errorf("external %s reads as a generated code: label %q", k, x.Label)
		}
	}
}

// generatedCode is a name made of an abbreviation and a counter (ext-00).
var generatedCode = regexp.MustCompile(`(?:^|[/.])[a-z]{1,4}-\d+(?:$|[.])`)

// TestExternalNameWraps: past the list a name carries its round, so two
// externals never share one.
func TestExternalNameWraps(t *testing.T) {
	seen := map[string]bool{}
	for e := range 2 * len(externalWords) {
		n := externalName(e)
		if seen[n] || generatedCode.MatchString(n) {
			t.Fatalf("externalName(%d) = %q", e, n)
		}
		seen[n] = true
	}
	if externalName(len(externalWords)) != externalWords[0]+"-2" {
		t.Fatal(externalName(len(externalWords)))
	}
}

// observedOnly counts the observed calls between two declared services no
// contract declares.
func observedOnly(col *fleet.Collection, declared map[[2]string]bool) int {
	svc := map[string]string{}
	for _, tr := range col.Targets {
		cl := col.Cluster.ID
		if tr.Cluster != nil {
			cl = tr.Cluster.ID
		}
		svc[fleet.K8sCaller(cl, tr.Scope, "Deployment", tr.Workload.Name)] = tr.Service
	}
	n := 0
	for _, e := range col.Observed {
		from, to := svc[e.From], svc[e.To]
		n += b2i(from != "" && to != "" && !declared[[2]string{from, to}])
	}
	return n
}

// checkTargets checks the non-compliant and stale shares and that every
// stale target sits in the one unreachable cluster.
func checkTargets(t *testing.T, snap *fleet.FleetSnapshot, p Profile) {
	t.Helper()
	nonCompliant, stale := 0, 0
	staleIn, freshIn := map[string]bool{}, map[string]bool{}
	for _, tr := range snap.Targets {
		nonCompliant += b2i(tr.Compliance == fleet.StatusNonCompliant)
		stale += b2i(tr.Stale)
		if tr.Stale {
			staleIn[tr.Cluster] = true
		} else {
			freshIn[tr.Cluster] = true
		}
	}
	pctNear(t, "non-compliant targets", nonCompliant, len(snap.Targets), p.NonCompliantPct)
	pctNear(t, "stale targets", stale, len(snap.Targets), p.StalePct)
	for cl := range staleIn {
		if len(staleIn) != 1 || freshIn[cl] {
			t.Errorf("stale targets in %v, fresh ones in %v", staleIn, freshIn)
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestScaleFixturesPresent(t *testing.T) {
	col := Collection(400, 1, genNow)
	revs, targets, envs := map[string]int{}, map[string]int{}, map[string]map[string]bool{}
	var wide *contract.Bundle
	for _, r := range col.Revisions {
		revs[r.Bundle.Contract.Service.Name]++
		if len(r.Bundle.Contract.Metadata) == 200 {
			wide = r.Bundle
		}
	}
	checkPageEntities(t, col, revs)
	for _, tr := range col.Targets {
		targets[tr.Service]++
		if envs[tr.Service] == nil {
			envs[tr.Service] = map[string]bool{}
		}
		envs[tr.Service][tr.Labels[fleet.TargetEnvironmentLabel]] = true
	}
	deep := 0
	for _, n := range revs {
		deep += b2i(n >= 100 && n <= 280)
	}
	if !slices.Contains(slices.Collect(maps.Values(revs)), 1000) || deep < 2 {
		t.Errorf("revision counts %v", revs)
	}
	spread := ""
	for s, n := range targets {
		if n == 150 {
			spread = s
		}
	}
	if spread == "" || len(envs[spread]) != 120 {
		t.Fatalf("no service with 150 targets in 120 environments: %v", targets)
	}
	if wide == nil {
		t.Fatal("no revision with 200 metadata keys")
	}
	checkWide(t, wide)
	checkEphemeral(t, col, spread)
}

// checkPageEntities checks the entities the offering, team, person and compare
// pages open: several offerings, a DRI on every service and a service with two
// revisions.
func checkPageEntities(t *testing.T, col *fleet.Collection, revs map[string]int) {
	t.Helper()
	offerings := map[string]bool{}
	for _, r := range col.Revisions {
		c := r.Bundle.Contract
		if c.Service.Offering != "" {
			offerings[c.Service.Offering] = true
		}
		if c.Service.Owner.DRI == "" {
			t.Errorf("%s names no DRI, so its team has no member", c.Service.Name)
		}
	}
	if len(offerings) < 2 {
		t.Errorf("offerings %v, want several", offerings)
	}
	if !slices.Contains(slices.Collect(maps.Values(revs)), 2) {
		t.Errorf("no service with two revisions to compare: %v", revs)
	}
}

// checkWide checks the wide revision's configuration keys, operations,
// licences and dependencies.
func checkWide(t *testing.T, b *contract.Bundle) {
	t.Helper()
	var schema struct{ Properties map[string]any }
	data, _ := fs.ReadFile(b.FS, b.Contract.Configurations[0].Schema)
	_ = json.Unmarshal(data, &schema)
	api, _ := fs.ReadFile(b.FS, b.Contract.Interfaces[0].Ref)
	doc, err := sbom.ParseFromFS(b.FS)
	if err != nil {
		t.Fatal(err)
	}
	licences := map[string]bool{}
	for _, pk := range doc.Packages {
		licences[pk.License] = true
	}
	ops := strings.Count(string(api), "responses:")
	if len(schema.Properties) != 100 || ops != 300 || len(licences) != 40 || len(b.Contract.Dependencies) != 60 {
		t.Errorf("%d keys, %d operations, %d licences, %d dependencies", len(schema.Properties), ops, len(licences), len(b.Contract.Dependencies))
	}
}

// checkEphemeral checks the spread service's temporary environments carry a
// lifetime, an expiry and an owner, and that some expired.
func checkEphemeral(t *testing.T, col *fleet.Collection, spread string) {
	t.Helper()
	c := running(col)[spread]
	temporary, expired := 0, 0
	for _, e := range c.Environments {
		if e.Lifetime != "temporary" {
			continue
		}
		temporary++
		if e.Expires == "" || e.Owner == nil || e.Owner.Team == "" {
			t.Errorf("%s: %+v", e.Name, e)
		}
		at, _ := time.Parse(time.RFC3339, e.Expires)
		expired += b2i(at.Before(genNow))
	}
	if temporary < 100 || expired == 0 || expired == temporary {
		t.Errorf("%d temporary environments, %d expired", temporary, expired)
	}
}

func TestLongNamesAtSchemaMaximum(t *testing.T) {
	longest := func(n int) (name, team, email int, separators bool) {
		for _, c := range running(Collection(n, 1, genNow)) {
			o := c.Service.Owner
			name, team, email = max(name, len(c.Service.Name)), max(team, len(o.Team)), max(email, len(o.DRI))
			for _, ct := range o.Contacts {
				email = max(email, len(ct.Value))
			}
			separators = separators || strings.ContainsAny(o.DRI, "._") && strings.Contains(o.DRI, "/") && strings.Contains(o.DRI, "@") && strings.Contains(o.DRI, "-")
		}
		return
	}
	if name, team, email, sep := longest(3000); name != 63 || team != 63 || email != 254 || !sep {
		t.Errorf("3000: longest name %d, team %d, email %d, separators %v", name, team, email, sep)
	}
	if name, team, _, sep := longest(400); name >= 63 || team >= 63 || !sep {
		t.Errorf("400: longest name %d, team %d, separators %v", name, team, sep)
	}
}

func TestClusterDisplayNamesAndUids(t *testing.T) {
	uid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	col := Collection(10000, 1, genNow)
	names := map[string]string{col.Cluster.ID: col.Cluster.Name}
	for _, tr := range col.Targets {
		if tr.Cluster != nil {
			names[tr.Cluster.ID] = tr.Cluster.Name
		}
	}
	seen := map[string]bool{}
	for id, name := range names {
		if !uid.MatchString(id) || name == "" || uid.MatchString(name) || seen[name] {
			t.Errorf("cluster %q named %q", id, name)
		}
		seen[name] = true
	}
	if len(names) != 6 || !seen["production"] {
		t.Errorf("clusters %v", names)
	}
	// Past the named clusters each name takes its round.
	p := ProfileFor(100)
	p.Clusters = len(clusterNames) + 1
	if g := CollectionWith(p, 1, genNow); g.Cluster == nil || !slices.ContainsFunc(g.Targets, func(tr fleet.RawTarget) bool {
		return tr.Cluster != nil && tr.Cluster.Name == "production-1"
	}) {
		t.Error("the seventh cluster is not production-1")
	}
}

func TestCollectionKeepsSignature(t *testing.T) {
	// The conversion fails to compile when Collection's signature moves.
	collection := (func(n int, seed uint64, now time.Time) *fleet.Collection)(Collection)
	a, _ := json.Marshal(collection(3000, 1, genNow))
	b, _ := json.Marshal(CollectionWith(ProfileFor(3000), 1, genNow))
	if !bytes.Equal(a, b) {
		t.Error("Collection(3000) differs from CollectionWith(ProfileFor(3000))")
	}
}

// repoCounts lists the repositories of snap and counts them per caller,
// inferred and gap.
func repoCounts(t *testing.T, snap *fleet.FleetSnapshot) map[string]int {
	t.Helper()
	q := fleet.NewQuery(snap)
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindRepository}, Limit: fleet.MaxEntityLimit})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{"total": l.Total}
	for _, r := range l.Entities {
		f := r.RepositoryFacts
		counts[f.Caller]++
		counts[f.Provenance]++
		counts["gap"] += b2i(f.Gap)
		counts["publishing"] += b2i(f.ServicesTotal > 1)
	}
	gaps, err := q.Attention(fleet.AttentionFilter{Category: "adoption", Limit: fleet.MaxAttentionLimit})
	if err != nil {
		t.Fatal(err)
	}
	counts["gapItems"] = gaps.Total
	for _, lim := range snap.Limitations {
		counts[lim.Code]++
	}
	return counts
}

// TestFleetgenRepositories: about one repository per three declared
// services, most called by the retired pacto-actions (old), some by their own
// workflow, a few from GitLab (unknown) and every tenth inferred only, with
// no CI: an adoption gap the fleet reads from a pacto.inferred.yaml whose
// citations match the bundle. The counts are stable for a seed.
func TestFleetgenRepositories(t *testing.T) {
	c := repoCounts(t, build(t, 400, 1))
	if again := repoCounts(t, build(t, 400, 1)); !maps.Equal(c, again) {
		t.Errorf("same seed, counts %v and %v", c, again)
	}
	declared := 400 - 400*12/100
	if want := (declared + 2) / 3; c["total"] != want {
		t.Errorf("%d repositories, want %d: %v", c["total"], want, c)
	}
	if c["publishing"] == 0 || c["old"] <= c["workflow"] || c["workflow"] <= c["unknown"] || c["unknown"] == 0 {
		t.Errorf("callers %v, want most old, some workflow, a few unknown", c)
	}
	if c["inferred"] == 0 || c["gap"] != c["inferred"] || c["none"] != c["gap"] || c["gapItems"] < c["gap"] {
		t.Errorf("inferred %d, gaps %d, none %d, gap items %d", c["inferred"], c["gap"], c["none"], c["gapItems"])
	}
	if c[fleet.LimitationInferredRecordUnreadable] != 0 {
		t.Errorf("%d inferred records unread", c[fleet.LimitationInferredRecordUnreadable])
	}
}

// TestMembersPerTeam: with Members set, a team's services name that many
// DRIs, so a team page lists its members at scale; unset, one lead each.
func TestMembersPerTeam(t *testing.T) {
	people := func(members int) map[string]map[string]bool {
		p := ProfileFor(400)
		p.Members = members
		out := map[string]map[string]bool{}
		for _, c := range running(CollectionWith(p, 1, genNow)) {
			o := c.Service.Owner
			if out[o.Team] == nil {
				out[o.Team] = map[string]bool{}
			}
			out[o.Team][o.DRI] = true
		}
		return out
	}
	most := func(m map[string]map[string]bool) (n int) {
		for _, dris := range m {
			n = max(n, len(dris))
		}
		return n
	}
	if n := most(people(0)); n > 2 {
		t.Fatalf("no members asked: %d DRIs on one team", n)
	}
	if n := most(people(5)); n < 5 || n > 6 { // the wide fixture's DRI may join a team's five
		t.Fatalf("5 members asked: %d DRIs on the largest team", n)
	}
}
