package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

type auditTags map[string]ociindex.Descriptor

func (a auditTags) Tags(_ context.Context, _ string, fn func([]string) error) error {
	var names []string
	for t := range a {
		names = append(names, t)
	}
	return fn(names)
}

func (a auditTags) Manifest(_ context.Context, _, ref string) (ociindex.Descriptor, error) {
	return a[ref], nil
}

func (auditTags) Referrers(context.Context, string, string, func([]ociindex.Descriptor) error) error {
	return ociindex.ErrReferrersUnsupported
}

func testAuditReader(t *testing.T) *auditlog.Reader {
	t.Helper()
	at := time.Now().UTC().Add(-time.Hour)
	d := func(c, object string) ociindex.Descriptor {
		return ociindex.Descriptor{Digest: "sha256:" + strings.Repeat(c, 64), ArtifactType: "contract",
			Annotations: map[string]string{ociindex.AnnObject: object, ociindex.AnnAction: "published", ociindex.AnnCreated: at.Format(time.RFC3339)}}
	}
	ix := ociindex.New(auditTags{"o": d("a", "orders"), "p": d("b", "postgresql")}, ociindex.Options{})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/x"); err != nil {
		t.Fatal(err)
	}
	return &auditlog.Reader{Index: ix, Paths: []string{"ghcr.io/acme/x"}}
}

func auditModes(t *testing.T, rd *auditlog.Reader, src FleetQuerySource, view FleetView) Modes {
	t.Helper()
	return Modes{Fleet: &FleetMode{Src: src, Opts: FleetOptions{Audit: rd, View: view}}}
}

func TestFleetAuditToolOnlyWithAReader(t *testing.T) {
	src := staticFleet(buildFleetQuery(t))
	if listTools(t, mustNew("test", Authoring{}, auditModes(t, nil, src, nil)))["pacto_fleet_audit"] != nil {
		t.Fatal("pacto_fleet_audit registered without a reader")
	}
	m := auditModes(t, testAuditReader(t), src, nil)
	tool := listTools(t, mustNew("test", Authoring{}, m))["pacto_fleet_audit"]
	if tool == nil || tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || !strings.Contains(instructionsFor(Authoring{}, m), auditInstructions) {
		t.Fatalf("tool = %+v", tool)
	}
}

func TestFleetAuditToolFiltersAndHidesWhatTheCallerMayNotSee(t *testing.T) {
	src := staticFleet(buildFleetQuery(t))
	var p struct {
		auditlog.Page
		NextCursor string `json:"nextCursor"`
	}
	decode(t, callToolOn(t, mustNew("test", Authoring{}, auditModes(t, testAuditReader(t), src, nil)), "pacto_fleet_audit",
		map[string]any{"object": "orders, postgresql,", "since": time.Now().Add(-48 * time.Hour).Format(time.RFC3339), "page_size": 1}), &p)
	if p.Total != 2 || len(p.Events) != 1 || p.NextCursor == "" || p.Next != "" || p.Hidden != 0 {
		t.Fatalf("page = %+v", p)
	}
	empty := func(context.Context, *auth.TokenInfo, *fleet.Query) (*fleet.Query, error) {
		return fleet.NewQuery(&fleet.FleetSnapshot{}), nil
	}
	decode(t, callToolOn(t, mustNew("test", Authoring{}, auditModes(t, testAuditReader(t), src, empty)), "pacto_fleet_audit", map[string]any{}), &p)
	if p.Hidden != 1 || p.Total != 1 || p.Events[0].Object != "postgresql" {
		t.Fatalf("restricted page = %+v", p)
	}
}

func TestFleetAuditToolErrorsAreToolErrors(t *testing.T) {
	src := staticFleet(buildFleetQuery(t))
	failing := func(context.Context, *auth.TokenInfo, *fleet.Query) (*fleet.Query, error) {
		return nil, errors.New("review failed")
	}
	broken := func(context.Context) (*fleet.Query, error) { return nil, errors.New("no snapshot") }
	allow := func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, nil }
	for _, c := range []struct {
		m    Modes
		args map[string]any
		want string
	}{
		{auditModes(t, testAuditReader(t), src, nil), map[string]any{"since": "yesterday"}, "The argument since is not an RFC 3339 time"},
		{auditModes(t, testAuditReader(t), src, nil), map[string]any{"until": "later"}, "The argument until is not an RFC 3339 time"},
		{auditModes(t, testAuditReader(t), src, nil), map[string]any{"cursor": "!!"}, "cursor"},
		{auditModes(t, testAuditReader(t), src, failing), map[string]any{}, "Review failed"},
		{auditModes(t, testAuditReader(t), broken, allow), map[string]any{}, "No snapshot"},
	} {
		res := callToolOn(t, mustNew("test", Authoring{}, c.m), "pacto_fleet_audit", c.args)
		if !res.IsError || !strings.Contains(resultText(t, res), c.want) {
			t.Fatalf("args %v = %s, want %q", c.args, resultText(t, res), c.want)
		}
	}
}

// An outside-plan record (a write a cluster saw made outside a plan) reads through pacto_fleet_audit with its action,
// which starts with outsidePlan, and the environment and cluster it was seen on.
func TestFleetAuditToolReadsAnOutsidePlanRecord(t *testing.T) {
	at := time.Now().UTC().Add(-time.Hour)
	rec := ociindex.Descriptor{Digest: "sha256:" + strings.Repeat("c", 64), ArtifactType: "outside-plan",
		Annotations: map[string]string{
			ociindex.AnnObject: "orders", ociindex.AnnAction: delivery.OutsidePlanActionPrefix + "Applied", ociindex.AnnActor: "bob@acme.io",
			ociindex.AnnEnvironment: "prod", ociindex.AnnCluster: "eu-prod", ociindex.AnnCreated: at.Format(time.RFC3339),
		}}
	ix := ociindex.New(auditTags{"r": rec}, ociindex.Options{})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/x"); err != nil {
		t.Fatal(err)
	}
	rd := &auditlog.Reader{Index: ix, Paths: []string{"ghcr.io/acme/x"}}
	var p auditlog.Page
	decode(t, callToolOn(t, mustNew("test", Authoring{}, auditModes(t, rd, staticFleet(buildFleetQuery(t)), nil)), "pacto_fleet_audit",
		map[string]any{"env": "prod"}), &p)
	if p.Total != 1 || len(p.Events) != 1 {
		t.Fatalf("page = %+v", p)
	}
	// RC33: a verb the Audit log does not answer is refused, naming the ones it does
	if _, err := (fleetAuditArgs{Did: "waved"}).filter(); err == nil || !strings.Contains(err.Error(), "approved") {
		t.Fatalf("did waved: %v", err)
	}
	if f, err := (fleetAuditArgs{Did: "approved, froze"}).filter(); err != nil || len(f.Verbs) != 2 {
		t.Fatalf("did = %v, %v", f.Verbs, err)
	}
	e := p.Events[0]
	if !strings.HasPrefix(e.Action, delivery.OutsidePlanActionPrefix) || e.Environment != "prod" || e.Cluster != "eu-prod" || e.Object != "orders" || e.Actor != "bob@acme.io" {
		t.Fatalf("outside-plan event = %+v", e)
	}
}
