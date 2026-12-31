package main

import (
	"context"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoNewService: the tab drafts a new service from scratch, as an
// external system, from a golden path or from a workload it found, and
// refuses the starts it cannot read (a workload it did not find, a folder)
// with a code.
func TestDemoNewService(t *testing.T) {
	ifs := []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}, {Name: "rpc", Port: 9090, Protocol: "grpc"}}
	q := fleet.NewQuery(demoFleet(t))
	gp, gone := block.Ref{Repo: "reg.io/acme/http-service"}, block.Ref{Repo: "reg.io/acme/nope"}
	wl, none, found := "shop/Deployment/a", "", "shop/Deployment/legacy-billing"
	for _, tc := range []struct {
		c    block.Change
		want string
		code refusal.Code
	}{
		{c: block.Change{Kind: block.KindService, Name: "svc", Owner: "payments", Start: &block.Start{Scratch: &block.Scratch{Interfaces: ifs}}}, want: "owner: {team: payments}"},
		{c: block.Change{Kind: block.KindService, Name: "pay", Start: &block.Start{External: &block.ExternalRef{Identity: "stripe"}}}, want: "external: stripe"},
		{c: block.Change{Kind: block.KindGoldenPath, Name: "web", Start: &block.Start{GoldenPath: &gp}}, want: `origin: {ref: "oci://demo.pacto.local/http-service:1.2.0", digest: "sha256:`},
		{c: block.Change{Kind: block.KindGoldenPath, Name: "web", Start: &block.Start{GoldenPath: &gone}}, code: refusal.TemplateNotFound},
		{c: block.Change{Kind: block.KindGoldenPath, Name: "web", Owner: "payments", Start: &block.Start{GoldenPath: &gp}}, want: "}, domain: payments}"},
		{c: block.Change{Kind: block.KindService, Name: "w", Start: &block.Start{Workload: &wl}}, code: refusal.ClusterUnreachable},
		{c: block.Change{Kind: block.KindService, Name: "w", Start: &block.Start{Workload: &none}}, code: refusal.ParameterRequired},
		{c: block.Change{Kind: block.KindService, Name: "legacy-billing", Start: &block.Start{Workload: &found}}, want: "name: legacy-billing"},
		{c: block.Change{Kind: block.KindService, Name: "d", Start: &block.Start{Scratch: &block.Scratch{Dir: "x"}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "e", Start: &block.Start{External: &block.ExternalRef{}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "Bad", Start: &block.Start{Scratch: &block.Scratch{}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "o", Owner: "Bad Team", Start: &block.Start{Scratch: &block.Scratch{}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "i", Start: &block.Start{Scratch: &block.Scratch{Interfaces: []block.InlineInterface{{Name: "x", Port: 0, Protocol: "http"}}}}}, code: refusal.ArgumentInvalid},
	} {
		p, ok, err := demoNewService(tc.c, q, nil)
		if !ok {
			t.Fatalf("%s: not a start", tc.c.Name)
		}
		if tc.code != "" {
			if r, _ := refusal.As(err); r == nil || r.Code != tc.code {
				t.Errorf("%s: %v", tc.c.Name, err)
			}
			continue
		}
		if err != nil || !strings.Contains(string(p.Declarations), tc.want) || !newService(tc.c) {
			t.Errorf("%s: %s %v", tc.c.Name, p.Declarations, err)
		}
	}
	if _, ok, _ := demoNewService(block.Change{}, q, nil); ok {
		t.Fatal("no start")
	}
}

// TestDemoGoldenPathStartCarriesConfigurations (RC08, V14): a golden path
// start carries the golden path's configurations, as the builder draws
// them.
func TestDemoGoldenPathStartCarriesConfigurations(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	carried := 0
	for key, sv := range q.SnapshotForSerialization().Services {
		if !sv.Template || len(sv.Revisions) == 0 {
			continue
		}
		rev := goldenPathRevision(q, block.ParseRef("oci://"+string(key)))
		if rev == nil || rev.Contract == nil || len(rev.Contract.Configurations) == 0 {
			continue
		}
		ref := block.ParseRef("oci://" + string(key))
		p, _, err := demoNewService(block.Change{Kind: block.KindGoldenPath, Name: "web", Start: &block.Start{GoldenPath: &ref}}, q, nil)
		// R4-06 (RC08): as readable block YAML, never a JSON line with escapes
		if err != nil || !strings.Contains(string(p.Declarations), "- name: "+rev.Contract.Configurations[0].Name) || strings.Contains(string(p.Declarations), `\u00`) || strings.Contains(string(p.Declarations), `[{"`) {
			t.Errorf("%s: the start drops the golden path's configurations: %s %v", key, p.Declarations, err)
		}
		carried++
	}
	if carried == 0 {
		t.Error("no demo golden path brings a configuration: the check above checks nothing")
	}
}

// TestApplyAttach: an attach sets the attachable's name at the input the
// view's pairs name, the service itself sets nothing, and a pair the view
// does not hold is AttachmentNotAccepted, naming where it does attach.
func TestApplyAttach(t *testing.T) {
	doc := "configurations:\n  - {name: db, ref: oci://reg.io/acme/postgresql:1.0.0@sha256:a}\n  - {name: tls, ref: oci://reg.io/acme/certificate:1.0.0}\n  - {name: bk, ref: reg.io/acme/backup:1.0.0}\n"
	pairs := []fleet.AttachPair{{Attachable: "certificate", Target: "postgresql", Input: "tls.certificate"}, {Attachable: "certificate", Target: "service", Input: "configurations"}, {Attachable: "backup", Target: "postgresql", Input: "backup"}}
	run := func(set string) (string, error) {
		var n yaml.Node
		_ = yaml.Unmarshal([]byte(doc), &n)
		var a requestArgs
		_ = yaml.Unmarshal([]byte(set), &a.Attach)
		err := applyAttach(seqOf(n.Content[0], "configurations"), a, pairs)
		out, _ := yaml.Marshal(&n)
		return string(out), err
	}
	out, err := run("[{attachable: tls, target: db}, {attachable: tls, target: ''}, {attachable: bk, target: db}]")
	if err != nil || !strings.Contains(out, "certificate: tls") || !strings.Contains(out, "backup: bk") {
		t.Fatalf("%s %v", out, err)
	}
	if out, err = run("[{attachable: tls, target: db}, {attachable: tls, target: db}]"); err != nil || strings.Count(out, "certificate: tls") != 1 {
		t.Fatalf("set twice: %s %v", out, err)
	}
	if _, err = run("[{attachable: bk, target: ''}]"); err == nil || !strings.Contains(err.Error(), "backup does not attach to service") {
		t.Fatal(err)
	}
	if _, err = run("[{attachable: nope, target: db}]"); err == nil {
		t.Fatal("an unknown configuration")
	}
}

// revsSource is a fleet source of revs alone.
type revsSource []fleet.RawRevision

func (revsSource) ID() string   { return "local" }
func (revsSource) Kind() string { return "local" }
func (s revsSource) Collect(context.Context) (*fleet.Collection, error) {
	return &fleet.Collection{Revisions: s}, nil
}

// TestEveryGoldenPathStartsAValidService (B8): a new service the canvas
// starts from each golden path the demo holds plans with no refusal, the
// kernel's review included, and the fleet reads its published revision
// valid. A golden path added to the demo is covered with no edit here.
func TestEveryGoldenPathStartsAValidService(t *testing.T) {
	snap := demoFleet(t)
	q := fleet.NewQuery(snap)
	k := demoBlockKernel(nil, func() *fleet.Query { return q })
	paths := 0
	for key, s := range snap.Services {
		if !s.Template || s.Inferred() || len(s.Revisions) == 0 {
			continue
		}
		paths++
		gp := block.ParseRef("oci://" + string(key))
		for _, kind := range []block.Kind{block.KindService, block.KindGoldenPath} {
			p, err := k.PlanChange(t.Context(), block.Change{Kind: kind, Name: "notify", Owner: "payments", Start: &block.Start{GoldenPath: &gp}})
			if err != nil || len(p.Refusals) > 0 {
				t.Fatalf("%s as %s: %+v %v", key, kind, p.Refusals, err)
			}
			rev, err := requestRevision(p, "alice")
			if err != nil {
				t.Fatal(err)
			}
			built, err := fleet.Build(t.Context(), fleet.BuildOptions{}, revsSource{rev})
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range built.Revisions {
				if !r.Valid || built.Services[r.ServiceKey].Status == fleet.StatusInvalid {
					t.Errorf("%s as %s: the fleet reads it invalid: %+v", key, kind, r.Validation)
				}
			}
		}
	}
	if paths == 0 {
		t.Fatal("the demo holds no golden path")
	}
}

// TestRaiseVersionSkipsTaken: a request plans the next minor no revision holds
// yet, past one published and not delivered.
func TestRaiseVersionSkipsTaken(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("service:\n  version: 2.1.0\n"), &doc); err != nil {
		t.Fatal(err)
	}
	if err := raiseVersion(doc.Content[0], "s", []string{"2.2.0"}); err != nil {
		t.Fatal(err)
	}
	if v := contract.MapValue(contract.MapValue(doc.Content[0], "service"), "version").Value; v != "2.3.0" {
		t.Fatalf("version = %s, want 2.3.0", v)
	}
}

// TestGoldenPathStartCarriesTheTemplate (audit r3 W18, RC08): for every
// golden path the demo catalog lists, a new service started from it carries
// the golden path's interfaces, dependencies, configurations and policies
// and its digest-pinned origin, so what the card promises is the contract.
func TestGoldenPathStartCarriesTheTemplate(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	seen := 0
	for _, s := range q.SnapshotForSerialization().Services {
		if !s.Template {
			continue
		}
		ref := block.Ref{Repo: "reg.io/acme/" + s.Name}
		rev := goldenPathRevision(q, ref)
		if rev == nil || rev.Contract == nil {
			continue
		}
		seen++
		p, _, err := demoNewService(block.Change{Kind: block.KindGoldenPath, Name: "from-" + s.Name, Owner: "payments", Start: &block.Start{GoldenPath: &ref}}, q, nil)
		if err != nil {
			t.Fatalf("%s: %v", s.Name, err)
		}
		var got contract.Contract
		if err := yaml.Unmarshal(p.Declarations, &got); err != nil {
			t.Fatalf("%s: %v\n%s", s.Name, err, p.Declarations)
		}
		c := rev.Contract
		if len(c.Interfaces) > 0 && len(got.Interfaces) != len(c.Interfaces) {
			t.Errorf("%s: interfaces %d, the golden path has %d", s.Name, len(got.Interfaces), len(c.Interfaces))
		}
		if len(got.Policies) != len(c.Policies) || len(got.Configurations) != len(c.Configurations) || len(got.Dependencies) != len(c.Dependencies) {
			t.Errorf("%s: policies %d/%d, configurations %d/%d, dependencies %d/%d", s.Name, len(got.Policies), len(c.Policies), len(got.Configurations), len(c.Configurations), len(got.Dependencies), len(c.Dependencies))
		}
		if !strings.Contains(string(p.Declarations), `digest: "sha256:`) || got.Service.Owner.Team == "" {
			t.Errorf("%s: no digest-pinned origin or owner:\n%s", s.Name, p.Declarations)
		}
	}
	if seen == 0 {
		t.Fatal("the demo catalog lists no golden path")
	}
}
