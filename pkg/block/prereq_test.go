package block

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// planPrereqs plans decl as service orders of reg.io/acme with runs as
// where each repository runs (nil: no Runs port).
func planPrereqs(t *testing.T, reg Resolver, decl string, runs map[string][]string) Plan {
	t.Helper()
	o := Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg}
	if runs != nil {
		o.Runs = func(_ context.Context, repo string) []string { return runs[repo] }
	}
	p, err := NewKernel(o).PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// noteOf is the note of p with code, false when p has none.
func noteOf(p Plan, code refusal.Code) (Note, bool) {
	i := slices.IndexFunc(p.Notes, func(n Note) bool { return n.Code == code })
	if i < 0 {
		return Note{}, false
	}
	return p.Notes[i], true
}

// TestPlanPrerequisites (R15-fields): the plan of a service change carrying
// a route through a gateway whose certificates do not cover the route's
// host answers GatewayCertMissing, both in its prerequisites (every field a
// person reads, by the one rule GET /api/fleet/prerequisites answers) and
// as a warning note, so the dashboard, the CLI and MCP read the same
// finding. Before, the builder computed it on the client and the plan said
// nothing. A gateway that runs in an environment the service runs in but
// not in another is GatewayNotRunning, said once by RouteServesNoEnvironment
// when they share none.
func TestPlanPrerequisites(t *testing.T) {
	reg := gatewayRegistry()
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/cert-gw", Digest: "sha256:cert-gw"}, Kind: KindService, Name: "cert-gw",
		Files: map[string][]byte{"pacto.yaml": []byte(strings.Replace(gatewayService("cert-gw", "class: public"), "version: 1.0.0}", "version: 1.0.0, owner: {team: edge}}", 1) +
			"  - {name: cert-gw-tls, ref: \"oci://reg.io/acme/certificate:1.0.0@sha256:cert\", values: {host: \"*.other.io\", issuer: letsencrypt}}\n")}})
	checkGatewayCertNotes(t, reg)
	// a gateway that runs nowhere while the service runs: not running anywhere it runs
	if n, ok := noteOf(planPrereqs(t, reg, routeService("cert-gw", "internal"), map[string][]string{"reg.io/acme/orders": {"prod"}}), refusal.GatewayNotRunning); !ok || !strings.HasSuffix(n.Message, "cert-gw does not run in prod yet.") {
		t.Errorf("runs nowhere: %+v", n)
	}
	// apart: RouteServesNoEnvironment says it once
	p := planPrereqs(t, reg, routeService("cert-gw", "internal"), map[string][]string{"reg.io/acme/cert-gw": {"dev"}, "reg.io/acme/orders": {"prod"}})
	if _, ok := noteOf(p, refusal.GatewayNotRunning); ok {
		t.Errorf("apart said twice: %+v", p.Notes)
	}
	// cold test 17 B2: a gateway whose Stages place it in prod (Runs) where no target reports it running (Running) is
	// delivered there and not running, as the fleet's prerequisites say it; it is not apart from the service
	o := Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: routeService("cert-gw", "internal")}}, Registry: reg,
		Runs: func(_ context.Context, repo string) []string {
			return map[string][]string{"reg.io/acme/cert-gw": {"dev", "prod"}, "reg.io/acme/orders": {"prod"}}[repo]
		},
		Running: func(_ context.Context, repo string) []string {
			return map[string][]string{"reg.io/acme/cert-gw": {"dev"}, "reg.io/acme/orders": {"prod"}}[repo]
		}}
	if p, err := NewKernel(o).PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"}); err != nil {
		t.Fatal(err)
	} else if n, ok := noteOf(p, refusal.GatewayNotRunning); !ok || !strings.HasSuffix(n.Message, "cert-gw is delivered to prod, but no target reports it running there yet.") {
		t.Errorf("delivered, not running: %+v", p.Notes)
	} else if _, apart := noteOf(p, refusal.RouteServesNoEnvironment); apart {
		t.Errorf("placed where the service runs is never apart: %+v", p.Notes)
	}
	// no Runs port: nowhere judged, the certificate still is
	p = planPrereqs(t, reg, routeService("cert-gw", "internal"), nil)
	if _, ok := noteOf(p, refusal.GatewayNotRunning); ok || len(p.Prerequisites) != 1 || p.Prerequisites[0].ID != "GatewayCertMissing:route-cert-gw::orders.apps.acme.io" {
		t.Errorf("no port: %+v", p.Prerequisites)
	}
	// a removal judges nothing
	if (&Kernel{}).prerequisites(t.Context(), &Plan{Kind: KindOffering}, useRead{}); serviceName(Plan{Name: "x"}, declaredContract(Plan{})) != "x" {
		t.Error("serviceName")
	}
}

// checkGatewayCertNotes: a route through cert-gw, which runs only in prod
// while orders runs in test and prod, is GatewayCertMissing in its
// prerequisites and as a warning note, and GatewayNotRunning in test.
func checkGatewayCertNotes(t *testing.T, reg *fakeRegistry) {
	t.Helper()
	runs := map[string][]string{"reg.io/acme/cert-gw": {"prod"}, "reg.io/acme/orders": {"test", "prod"}}
	p := planPrereqs(t, reg, routeService("cert-gw", "internal"), runs)
	i := slices.IndexFunc(p.Prerequisites, func(f prereq.Finding) bool { return f.Code == refusal.GatewayCertMissing })
	if i < 0 {
		t.Fatalf("no GatewayCertMissing: %+v", p.Prerequisites)
	}
	if f := p.Prerequisites[i]; f.ID != "GatewayCertMissing:route-cert-gw:test,prod:orders.apps.acme.io" || f.Team != "edge" || f.Who != "team edge" ||
		f.Text != "https://orders.apps.acme.io/ goes through cert-gw, and its certificates cover only *.other.io: TLS fails for orders.apps.acme.io in test and prod until one covers it." ||
		f.Request != "Please add a certificate for orders.apps.acme.io to cert-gw: orders' address https://orders.apps.acme.io/ in test and prod goes through cert-gw, whose certificates cover only *.other.io." {
		t.Errorf("%+v", f)
	}
	n, ok := noteOf(p, refusal.GatewayCertMissing)
	if !ok || !n.Warning || n.Path != "configurations.route-cert-gw" || n.Next != "Ask team edge for a certificate that covers orders.apps.acme.io." {
		t.Errorf("the note: %+v", n)
	}
	if n, ok := noteOf(p, refusal.GatewayNotRunning); !ok || n.Message != "orders' address https://orders.apps.acme.io/ answers in test only once cert-gw runs there: cert-gw does not run in test yet." {
		t.Errorf("not running in test: %+v", n)
	}
}

// reviewRegistry holds a postgresql offering that takes a version (16, 17
// or 18, 17 by default), keeps backups and takes a backup by a field, a
// backup offering implementing the backup interface, a stateless offering,
// and a stateless queue that takes an integer version.
func reviewRegistry() *fakeRegistry {
	offering := func(name, digest, state, extra string, files map[string][]byte) Block {
		files["pacto.yaml"] = []byte("pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, offering: " + name + extra + "}\nstate: " + state +
			"\nconfigurations:\n  - {name: provisioning, schema: configuration/provisioning.schema.json, required: true}\n")
		return Block{Ref: Ref{Repo: "reg.io/acme/" + name, Digest: digest}, Kind: KindOffering, Name: name, Files: files}
	}
	const stateful = "{type: stateful, persistence: {scope: shared, durability: persistent}, dataCriticality: high}"
	const stateless = "{type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}"
	pg := offering("postgresql", "sha256:pg", stateful, "", map[string][]byte{"configuration/provisioning.schema.json": []byte(`{"type":"object","x-pacto-restore":["snapshot"],"properties":{` +
		`"engine":{"type":"object","properties":{"version":{"type":"string","enum":["16","17","18"],"default":"17"}}},` +
		`"backup":{"type":"string","x-pacto-dependency":"backup"},"bucket":{"type":"string","x-pacto-dependency":"bucket"}}}`)})
	backup := offering("backup", "sha256:bk", stateful, ", implements: {ref: \"oci://reg.io/acme/backup-core:1.0.0@sha256:core\"}", map[string][]byte{"configuration/provisioning.schema.json": []byte(`{"type":"object"}`)})
	core := Block{Ref: Ref{Repo: "reg.io/acme/backup-core", Digest: "sha256:core"}, Kind: KindInterface, Name: "backup-core",
		Files: map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: backup-core, version: 1.0.0}\ninterface: {family: backup}\n" +
			"configurations:\n  - {name: provisioning, schema: configuration/provisioning.schema.json, required: true}\n"), "configuration/provisioning.schema.json": []byte(`{"type":"object"}`)}}
	plain := offering("queue", "sha256:q", stateless, "", map[string][]byte{"configuration/provisioning.schema.json": []byte(`{"type":"object","properties":{"version":{"type":"integer","default":3}}}`)})
	return (&fakeRegistry{}).add(pg).add(backup).add(core).add(plain)
}

const pgRef = "oci://reg.io/acme/postgresql:1.0.0@sha256:pg"

// reviewService is orders accepting postgresql ^16 (deps), with cfgs.
func reviewService(deps string, cfgs ...string) string {
	out := "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0}\n"
	required := func(x string) string { return strings.TrimSuffix(x, "}") + ", required: true}" }
	if deps != "" {
		out += "dependencies:\n  - " + required(strings.Replace(deps, ", required: true", "", 1)) + "\n"
	}
	out += "configurations:\n"
	for _, c := range cfgs {
		out += "  - " + required(c) + "\n"
	}
	return out
}

// TestPlanReviewNotes (R15-fields): the notes Review read from the
// builder's own rules, now the plan's: a version a service does not accept
// for a block it adds (VersionOutOfRange, naming the highest version inside
// the range the offering offers), the connection Secret a data block the
// change adds gives the workload (ConnectionSecretUnread: data is the
// offering's own stateful state, never a list of models) and a data block
// that keeps no backup where the service runs (NoBackup, the fleet's rule).
func TestPlanReviewNotes(t *testing.T) {
	reg := reviewRegistry()
	runs := map[string][]string{"reg.io/acme/orders": {"prod"}}
	dep := "{name: postgresql, ref: \"" + pgRef + "\", required: true, compatibility: \"^18.0.0\"}"
	checkAddedBlockNotes(t, reg, runs, dep)
	checkBackedUpNotes(t, reg, runs)
	checkNoVersionNote(t, reg)
	checkPublishedNotes(t, reg, runs, dep)
}

// checkAddedBlockNotes: a data block orders adds at a version it does not
// accept is VersionOutOfRange, ConnectionSecretUnread and NoBackup.
func checkAddedBlockNotes(t *testing.T, reg *fakeRegistry, runs map[string][]string, dep string) {
	t.Helper()
	p := planPrereqs(t, reg, reviewService(dep, "{name: db, ref: \""+pgRef+"\"}"), runs)
	if n, ok := noteOf(p, refusal.VersionOutOfRange); !ok || !n.Warning || n.Path != "configurations.db.values.engine.version" ||
		n.Message != "db uses version 17, which orders does not accept: it accepts postgresql ^18.0.0." || n.Next != "Select db and pick 18." {
		t.Errorf("version: %+v", n)
	}
	words, err := os.ReadFile("../finding/words.go")
	if err != nil || !strings.Contains(string(words), `"PROVISIONING_NONCONFORMANT|Workload does not read its connection Secret"`) {
		t.Errorf("the note names the fleet's finding in its words (pkg/finding): %v", err)
	}
	if n, ok := noteOf(p, refusal.ConnectionSecretUnread); !ok || n.Path != "configurations.db" ||
		n.Message != `orders' workload must read db's connection Secret. Until a version of orders that reads it runs, Pacto flags "Workload does not read its connection Secret" on orders.` {
		t.Errorf("secret: %+v", n)
	}
	if n, ok := noteOf(p, refusal.NoBackup); !ok || n.Message != "db keeps no backup in prod: if its data is lost there, nothing can bring it back. Add a backup before it runs there." {
		t.Errorf("backup: %+v", n)
	}
}

// checkBackedUpNotes: backed up, a version no offered one fits, a service
// that runs nowhere, and a backup named by its interface.
func checkBackedUpNotes(t *testing.T, reg *fakeRegistry, runs map[string][]string) {
	t.Helper()
	backed := reviewService("{name: db, compatibility: \"^20.0.0\"}", "{name: db, ref: \""+pgRef+"\", values: {backup: bk, engine: {version: \"16\"}}}", "{name: bk, ref: \"oci://reg.io/acme/backup:1.0.0@sha256:bk\"}")
	p := planPrereqs(t, reg, backed, nil)
	if n, ok := noteOf(p, refusal.VersionOutOfRange); !ok || n.Next != "Accept 16 for postgresql in the contract of orders." {
		t.Errorf("no version fits: %+v", n)
	}
	if _, ok := noteOf(p, refusal.NoBackup); ok {
		t.Errorf("backed up, or runs nowhere: %+v", p.Notes)
	}
	if n := slices.DeleteFunc(slices.Clone(p.Notes), func(n Note) bool { return n.Code != refusal.ConnectionSecretUnread }); len(n) != 1 || n[0].Path != "configurations.db" {
		t.Errorf("the backup is no data block of its own, and the one a block names is on it: %+v", n)
	}
	if n := planPrereqs(t, reg, backed, runs); slices.ContainsFunc(n.Notes, func(n Note) bool { return n.Code == refusal.NoBackup }) {
		t.Errorf("backed up: %+v", n.Notes)
	}
	// a backup named by its interface
	core := reviewService("", "{name: db, ref: \""+pgRef+"\", values: {backup: bk}}", "{name: bk, ref: \"oci://reg.io/acme/backup-core:1.0.0@sha256:core\"}")
	if n := planPrereqs(t, reg, core, runs); slices.ContainsFunc(n.Notes, func(n Note) bool { return n.Code == refusal.NoBackup }) {
		t.Errorf("backed up by the interface: %+v", n.Notes)
	}
}

// checkNoVersionNote: inside the range, an unreadable range or version, no
// version field: nothing; an integer version reads as a version.
func checkNoVersionNote(t *testing.T, reg *fakeRegistry) {
	t.Helper()
	// inside the range, an unreadable range or version, no version field: nothing
	for name, decl := range map[string]string{
		"inside":       reviewService("{name: db, compatibility: \"^17.0.0\"}", "{name: db, ref: \""+pgRef+"\"}"),
		"bad range":    reviewService("{name: db, compatibility: \"not a range\"}", "{name: db, ref: \""+pgRef+"\"}"),
		"bad version":  reviewService("{name: db, compatibility: \"^17.0.0\"}", "{name: db, ref: \""+pgRef+"\", values: {engine: {version: latest}}}"),
		"no field":     reviewService("{name: bk, compatibility: \"^1.0.0\"}", "{name: bk, ref: \"oci://reg.io/acme/backup:1.0.0@sha256:bk\"}"),
		"unresolved":   reviewService("{name: x, compatibility: \"^1.0.0\"}", "{name: x, ref: \"oci://reg.io/acme/missing:1.0.0@sha256:m\"}"),
		"no accepting": reviewService("", "{name: db, ref: \""+pgRef+"\"}"),
	} {
		if _, ok := noteOf(planPrereqs(t, reg, decl, nil), refusal.VersionOutOfRange); ok {
			t.Errorf("%s: a version note", name)
		}
	}
	// the queue's integer version reads as a version: 3 is outside ^1
	if n, ok := noteOf(planPrereqs(t, reg, reviewService("{name: q, compatibility: \"^1.0.0\"}", "{name: q, ref: \"oci://reg.io/acme/queue:1.0.0@sha256:q\", values: {other: {}}}"), nil), refusal.VersionOutOfRange); !ok || n.Path != "configurations.q.values.version" {
		t.Errorf("integer: %+v", n)
	}
}

// checkPublishedNotes: against a published orders, an added block is
// judged, an unchanged one is not, and changed values judge only the
// version again.
func checkPublishedNotes(t *testing.T, reg *fakeRegistry, runs map[string][]string, dep string) {
	t.Helper()
	// published without db: db is added
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/orders", Digest: "sha256:orders0"}, Kind: KindService, Name: "orders",
		Files: map[string][]byte{"pacto.yaml": []byte(reviewService(dep, "{name: q, ref: \"oci://reg.io/acme/queue:1.0.0@sha256:q\"}"))}})
	if _, ok := noteOf(planPrereqs(t, reg, reviewService(dep, "{name: db, ref: \""+pgRef+"\"}"), runs), refusal.NoBackup); !ok {
		t.Error("added to a published service")
	}
	// published as it is: no version, no secret, no backup
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/orders", Digest: "sha256:orders"}, Kind: KindService, Name: "orders",
		Files: map[string][]byte{"pacto.yaml": []byte(reviewService(dep, "{name: db, ref: \""+pgRef+"\"}"))}})
	p := planPrereqs(t, reg, reviewService(dep, "{name: db, ref: \""+pgRef+"\"}"), runs)
	if n := slices.DeleteFunc(slices.Clone(p.Notes), func(n Note) bool { return !n.Warning }); len(n) != 0 {
		t.Errorf("unchanged: %+v", n)
	}
	// changed values: the version is judged again, the rest only for a block it adds
	p = planPrereqs(t, reg, reviewService(dep, "{name: db, ref: \""+pgRef+"\", values: {engine: {version: \"16\"}}}"), runs)
	if _, ok := noteOf(p, refusal.VersionOutOfRange); !ok {
		t.Errorf("changed: %+v", p.Notes)
	}
	if _, ok := noteOf(p, refusal.NoBackup); ok {
		t.Errorf("not added: %+v", p.Notes)
	}
}

// TestReviewParts: the head of a repository that does not read, or whose
// contract does not parse, is none; a path into no object reads nothing.
func TestReviewParts(t *testing.T) {
	reg := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/orders", Digest: "sha256:bad"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte("{not")}})
	k := NewKernel(Options{Registry: reg})
	p := Plan{Kind: KindService, Change: Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"}}
	if k.headContract(t.Context(), p) != nil {
		t.Error("a head that does not parse")
	}
	reg.headErr = context.Canceled
	if k.headContract(t.Context(), p) != nil {
		t.Error("a head that does not read")
	}
	reg.headErr, reg.err = nil, context.Canceled
	if k.headContract(t.Context(), p) != nil {
		t.Error("a head that does not resolve")
	}
	if stringAt(map[string]any{"a": "x"}, []string{"a", "b"}) != "" || text(nil) != "" || text(3.0) != "3" {
		t.Error("stringAt")
	}
	if _, ok := configurationOf(nil, "x"); ok {
		t.Error("configurationOf")
	}
}

// TestPlanResolves (R17-08, RC64): what a change resolves is the plan's own
// answer, the published head's findings by the same rule over the same
// environments that the planned revision no longer has. A head whose route
// goes through cert-gw (GatewayCertMissing) resolves it once the change moves
// the route to edge-gw; a plan that keeps the route resolves nothing, so no
// review ever says a change resolves a finding it still has; a service with no
// published head resolves nothing.
func TestPlanResolves(t *testing.T) {
	reg := gatewayRegistry()
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/cert-gw", Digest: "sha256:cert-gw"}, Kind: KindService, Name: "cert-gw",
		Files: map[string][]byte{"pacto.yaml": []byte(strings.Replace(gatewayService("cert-gw", "class: public"), "version: 1.0.0}", "version: 1.0.0, owner: {team: edge}}", 1) +
			"  - {name: cert-gw-tls, ref: \"oci://reg.io/acme/certificate:1.0.0@sha256:cert\", values: {host: \"*.other.io\", issuer: letsencrypt}}\n")}})
	if p := planPrereqs(t, reg, routeService("cert-gw", "internal"), nil); len(p.Resolves) != 0 {
		t.Errorf("no head resolves nothing: %+v", p.Resolves)
	}
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/orders", Digest: "sha256:orders-head"}, Kind: KindService, Name: "orders",
		Files: map[string][]byte{"pacto.yaml": []byte(routeService("cert-gw", "internal"))}})
	kept := planPrereqs(t, reg, routeService("cert-gw", "internal"), nil)
	if len(kept.Prerequisites) != 1 || len(kept.Resolves) != 0 {
		t.Errorf("a change that keeps the finding resolves nothing: %+v / %+v", kept.Prerequisites, kept.Resolves)
	}
	moved := planPrereqs(t, reg, routeService("edge-gw", "internal"), nil)
	if len(moved.Resolves) != 1 || moved.Resolves[0].ID != "GatewayCertMissing:route-cert-gw::orders.apps.acme.io" {
		t.Errorf("moving the route resolves the head's finding: %+v", moved.Resolves)
	}
	for _, r := range moved.Resolves {
		if slices.ContainsFunc(moved.Prerequisites, func(f prereq.Finding) bool { return f.ID == r.ID }) {
			t.Errorf("resolves a finding the plan still has: %s", r.ID)
		}
	}
}

// TestRetireDestroys (R17-08, RC64): a removal of a service names the data stores it deletes, from its published head:
// each configuration that claims a stateful offering (postgresql), never a stateless one (queue); a service with no
// published head deletes nothing Pacto can name.
func TestRetireDestroys(t *testing.T) {
	reg := reviewRegistry()
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: reviewService("")}}, Registry: reg})
	retire := Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme", Action: ActionRetire, Version: "1.0.0"}
	if got := k.destroys(t.Context(), Plan{Kind: KindService, Name: "orders", Change: retire}); got != nil {
		t.Errorf("no head: %+v", got)
	}
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/orders", Digest: "sha256:orders-head"}, Kind: KindService, Name: "orders",
		Files: map[string][]byte{"pacto.yaml": []byte(reviewService("", "{name: db, ref: \""+pgRef+"\", configuration: provisioning}", "{name: jobs, ref: \"oci://reg.io/acme/queue:1.0.0@sha256:q\", configuration: provisioning}"))}})
	got := k.destroys(t.Context(), Plan{Kind: KindService, Name: "orders", Change: retire})
	if len(got) != 1 || got[0] != (Destroyed{Configuration: "db", Offering: "postgresql"}) {
		t.Errorf("destroys = %+v", got)
	}
	p, err := k.PlanChange(t.Context(), retire)
	if len(p.Destroys) != 1 {
		t.Errorf("the retire plan carries what it deletes: %+v (%v)", p.Destroys, err)
	}
}

// TestRetireDestroysWithoutRegistry: a removal named under no registry reads its planner's contract for what it deletes.
func TestRetireDestroysWithoutRegistry(t *testing.T) {
	decl := reviewService("", "{name: db, ref: \""+pgRef+"\", configuration: provisioning}")
	none := func(context.Context, Kind, Ref) ([]Use, error) { return nil, nil }
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reviewRegistry(), Uses: none})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Action: ActionRetire, Version: "1.0.0"})
	if len(p.Destroys) != 1 || p.Destroys[0].Offering != "postgresql" {
		t.Fatalf("%+v %v", p.Destroys, err)
	}
}

// TestPlanResolvesIsTheHeadsFindingsItDrops (rule 7 review-from-plan, class-wide): over every pair of a published head and
// a planned revision of orders drawn from routes to each gateway (one with a certificate, one with none, one whose
// certificate covers another host, a service that owns no gateway and one nobody publishes), each public or internal,
// what the plan resolves is exactly the head's own findings, by the same rule, that the planned revision no longer has:
// never one it still has, never one the head never had, none left out. The Review states it from the plan alone.
func TestPlanResolvesIsTheHeadsFindingsItDrops(t *testing.T) {
	decls := map[string]string{} // a route's gateway and visibility -> orders declaring it
	for _, gw := range []string{"edge-gw", "bare-gw", "cert-gw", "plain", "nobody-gw"} {
		for _, vis := range []string{"internal", "public"} {
			decls[vis+" through "+gw] = routeService(gw, vis)
		}
	}
	registry := func() *fakeRegistry {
		return gatewayRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/cert-gw", Digest: "sha256:cert-gw"}, Kind: KindService, Name: "cert-gw",
			Files: map[string][]byte{"pacto.yaml": []byte(strings.Replace(gatewayService("cert-gw", "class: public"), "version: 1.0.0}", "version: 1.0.0, owner: {team: edge}}", 1) +
				"  - {name: cert-gw-tls, ref: \"oci://reg.io/acme/certificate:1.0.0@sha256:cert\", values: {host: \"*.other.io\", issuer: letsencrypt}}\n")}})
	}
	ids := func(fs []prereq.Finding) []string {
		var out []string
		for _, f := range fs {
			out = append(out, f.ID)
		}
		slices.Sort(out)
		return out
	}
	plan := func(reg Resolver, decl string) (Plan, bool) {
		p, err := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg}).PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"})
		return p, err == nil // a refused plan has no Review to state anything in
	}
	some, pairs := 0, 0
	for hn, head := range decls {
		hp, ok := plan(registry(), head)
		if !ok {
			continue // a revision the plan refuses is never published, so it is no head
		}
		had := ids(hp.Prerequisites)
		reg := registry().add(Block{Ref: Ref{Repo: "reg.io/acme/orders", Digest: "sha256:orders-head"}, Kind: KindService, Name: "orders", Files: map[string][]byte{"pacto.yaml": []byte(head)}})
		for nn, next := range decls {
			p, ok := plan(reg, next)
			if !ok {
				continue
			}
			pairs++
			want := slices.DeleteFunc(slices.Clone(had), func(id string) bool { return slices.Contains(ids(p.Prerequisites), id) })
			if got := ids(p.Resolves); !slices.Equal(got, want) {
				t.Errorf("head %s, planned %s: resolves %v, the head's findings the plan drops are %v", hn, nn, got, want)
			}
			some += len(p.Resolves)
		}
	}
	if some == 0 || pairs < 16 {
		t.Fatalf("%d pairs planned, %d findings resolved: the property compares too little", pairs, some)
	}
}
