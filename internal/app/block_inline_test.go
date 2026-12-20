package app

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// canvasInterfaces are the interfaces a canvas names inline: one http, one
// grpc, each with only its port and protocol.
var canvasInterfaces = []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}, {Name: "rpc", Port: 9090, Protocol: "grpc"}}

// TestServiceScratchStartInlineInterfaces: a scratch start with no folder
// names its interfaces inline: the draft declares each with its port and a
// blank spec it holds, and parses; a folder beside them, or an interface
// out of bounds, is refused at its field.
func TestServiceScratchStartInlineInterfaces(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	c := block.Change{Kind: block.KindService, Name: "checkout", Owner: "team-shop", Start: &block.Start{Scratch: &block.Scratch{Interfaces: canvasInterfaces}}}
	p, err := k.PlanChange(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := contract.Parse(strings.NewReader(string(p.Declarations)))
	if err != nil || len(got.Interfaces) != 2 || got.Interfaces[0] != (contract.Interface{Name: "api", Type: "openapi", Ref: "interfaces/api.yaml", Port: 8080}) ||
		got.Interfaces[1].Type != "grpc" || got.Interfaces[1].Ref != "interfaces/rpc.proto" || got.Interfaces[1].Port != 9090 {
		t.Fatalf("%s %v", p.Declarations, err)
	}
	if !strings.HasPrefix(string(p.Files["interfaces/api.yaml"]), "openapi: ") || string(p.Files["interfaces/rpc.proto"]) != "syntax = \"proto3\";\n" {
		t.Fatalf("%v", p.Files)
	}
	// the domain a person picks lands on the first version (cold test 5 C12); one that is no slug is refused at its field
	c.Start.Scratch.Domain = "shop"
	if p, err := k.PlanChange(t.Context(), c); err != nil || !strings.Contains(string(p.Declarations), "domain: shop") {
		t.Fatalf("%s %v", p.Declarations, err)
	}
	c.Start.Scratch.Domain = "Not A Slug"
	if _, err := k.PlanChange(t.Context(), c); pathOf(err) != "start.scratch.domain" {
		t.Fatal(err)
	}
	c.Start.Scratch.Domain = ""
	c.Start.Scratch.Dir = t.TempDir()
	if _, err := k.PlanChange(t.Context(), c); pathOf(err) != "start.scratch.interfaces" {
		t.Fatal(err)
	}
	c.Start.Scratch = &block.Scratch{Interfaces: []block.InlineInterface{{Name: "api", Port: 0, Protocol: "http"}}}
	if _, err := k.PlanChange(t.Context(), c); pathOf(err) != "start.scratch.interfaces[0].port" {
		t.Fatal(err)
	}
}

// TestServiceExternalStartInlineInterfaces: an external start names the
// interfaces the external system exposes: the claim declares each with its
// port and a blank spec; an interface out of bounds is refused before the
// claim is read, and a draft folder that cannot be written fails the plan.
func TestServiceExternalStartInlineInterfaces(t *testing.T) {
	e := newDeclareEnv(t)
	k, c := e.svc.BlockKernel(), claimChange(e)
	c.Start.External.Interfaces = canvasInterfaces[:1]
	p, err := k.PlanChange(kernelCtx(t.Context(), claimBase(e)), c)
	if err != nil || !strings.Contains(string(p.Declarations), "{name: api, type: openapi, ref: interfaces/api.yaml, port: 8080}") || p.Files["interfaces/api.yaml"] == nil {
		t.Fatalf("%s %v %v", p.Declarations, p.Files, err)
	}
	e.svc.sys.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	if _, err := k.PlanChange(kernelCtx(t.Context(), claimBase(e)), c); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatal(err)
	}
	c.Start.External.Interfaces = []block.InlineInterface{{Name: "api", Port: 80, Protocol: "tcp"}}
	if _, err := k.PlanChange(kernelCtx(t.Context(), claimBase(e)), c); pathOf(err) != "start.external.interfaces[0].protocol" {
		t.Fatal(err)
	}
}

// pathOf is the path of the refusal err is, "" for none.
func pathOf(err error) string {
	r, _ := refusal.As(err)
	if r == nil {
		return ""
	}
	return r.Path
}
