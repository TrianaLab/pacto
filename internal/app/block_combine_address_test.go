package app

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlankEditRefusesAGatewayWithNoAddress (decision 2.4): the combine
// flow plans a blank new service with the selected blocks; a route through
// a gateway Pacto read that serves no domain where the service runs is
// refused at the route's host, before anything is drafted.
func TestBlankEditRefusesAGatewayWithNoAddress(t *testing.T) {
	e := newRevisionEnv(t)
	col := testutil.CanonicalPrerequisites(t)
	yml := "pactoVersion: \"2.6\"\nservice: {name: bare, version: 1.0.0, owner: {team: edge}}\nconfigurations:\n" +
		"  - {name: bare-tls, required: true, ref: \"oci://registry.acme.io/certificate@sha256:" + strings.Repeat("c", 64) + "\", values: {host: bare.acme.io, issuer: letsencrypt}}\n"
	c, err := contract.Parse(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}
	at, digest := time.Now(), "sha256:"+strings.Repeat("d", 64)
	ref := "oci://registry.acme.io/bare@" + digest
	col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, RawYAML: []byte(yml), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(yml)}}},
		Domain: "registry.acme.io", RequestedRef: ref, ResolvedRef: ref, Digest: digest, FetchedAt: &at})
	snap := testutil.BuildCanonical(t, col)
	ctx := e.ctx(t, func(c *BlockCaller) {
		c.EditContract = func(context.Context, string, map[string]any, *fleet.FleetSnapshot) (any, error) { return nil, nil }
		c.Declare.Fleet = snap
	})
	change := block.Change{Kind: block.KindService, Name: "shop", Owner: "team-shop", Start: &block.Start{Scratch: &block.Scratch{}}, Edit: &block.Edit{Set: map[string]any{
		"add_environments":       []any{map[string]any{"name": "prod", "file": "environments/prod.yaml"}},
		"add_configuration_refs": []any{map[string]any{"name": "web", "ref": "http-route", "values": map[string]any{"gateway": "bare"}}},
	}}}
	_, err = servicePlanner{e.svc}.Plan(ctx, change)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterRequired || r.Path != "configurations.web.values.host" || !strings.Contains(r.Message, "bare serves no domain in prod") {
		t.Fatalf("a route through bare, which serves no domain in prod: %v", err)
	}
}
