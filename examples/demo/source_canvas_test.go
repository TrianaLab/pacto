package main

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoNewService: the tab drafts a new service from scratch, as an
// external system or from a golden path, and refuses the starts it cannot
// read (a workload, a folder) with a code.
func TestDemoNewService(t *testing.T) {
	ifs := []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}, {Name: "rpc", Port: 9090, Protocol: "grpc"}}
	gp := block.Ref{Repo: "reg.io/acme/web"}
	wl := "shop/Deployment/a"
	for _, tc := range []struct {
		c    block.Change
		want string
		code refusal.Code
	}{
		{c: block.Change{Kind: block.KindService, Name: "svc", Owner: "payments", Start: &block.Start{Scratch: &block.Scratch{Interfaces: ifs}}}, want: "owner: {team: payments}"},
		{c: block.Change{Kind: block.KindService, Name: "pay", Start: &block.Start{External: &block.ExternalRef{Identity: "stripe"}}}, want: "external: stripe"},
		{c: block.Change{Kind: block.KindGoldenPath, Name: "web", Start: &block.Start{GoldenPath: &gp}}, want: "origin:"},
		{c: block.Change{Kind: block.KindService, Name: "w", Start: &block.Start{Workload: &wl}}, code: refusal.ClusterUnreachable},
		{c: block.Change{Kind: block.KindService, Name: "d", Start: &block.Start{Scratch: &block.Scratch{Dir: "x"}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "e", Start: &block.Start{External: &block.ExternalRef{}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "Bad", Start: &block.Start{Scratch: &block.Scratch{}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "o", Owner: "Bad Team", Start: &block.Start{Scratch: &block.Scratch{}}}, code: refusal.ArgumentInvalid},
		{c: block.Change{Kind: block.KindService, Name: "i", Start: &block.Start{Scratch: &block.Scratch{Interfaces: []block.InlineInterface{{Name: "x", Port: 0, Protocol: "http"}}}}}, code: refusal.ArgumentInvalid},
	} {
		p, ok, err := demoNewService(tc.c)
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
	if _, ok, _ := demoNewService(block.Change{}); ok {
		t.Fatal("no start")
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
