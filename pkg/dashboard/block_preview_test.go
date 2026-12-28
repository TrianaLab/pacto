package dashboard

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// vclusterFleet is a view holding the starter catalog's vcluster 2.0.0.
func vclusterFleet(t *testing.T) *fleet.Query {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "vcluster", Version: "2.0.0", Offering: "vcluster"},
		Capabilities: []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: c}, Domain: "acme", RequestedRef: "oci://reg.io/acme/vcluster:2.0.0", Digest: "sha256:ab"}}}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// TestBlockPreviewRoute: a preview checks each reviewed change still plans
// to its intent digest, then publishes each again with the preview's
// environment added, under one change set, on the vcluster of the viewer's
// view or the offering it names; a stale change, a block it cannot run, an
// offering the view lacks or an unreadable fleet publishes nothing.
func TestBlockPreviewRoute(t *testing.T) {
	w := &fakeBlockWriter{}
	q := vclusterFleet(t)
	var fleetErr error
	base := serveOptions(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, fleetErr }, Auth: viewerAuth(true, AuthState{}),
		Blocks: block.NewKernel(block.Options{}), BlockWrites: w})
	edit := func(digest string) BlockPublishInput {
		return BlockPublishInput{BlockChangeInput: BlockChangeInput{Kind: "service", Name: "invoices", Edit: map[string]any{"summary": "s"}}, IntentDigest: digest}
	}
	var out block.Preview
	postJSON(t, base+"/api/block/preview", BlockPreviewInput{Changes: []BlockPublishInput{edit("sha256:i")}, ChangeSet: "canvas-1", TTLMinutes: 60,
		Offering: &BlockPreviewOffering{Values: map[string]any{"target": "in-cluster"}}}, http.StatusOK, &out)
	got := w.got[0].Change
	entry, _ := got.Edit.Set["add_environments"].([]any)
	if out.ChangeSet != "canvas-1" || out.Environment != "preview-"+out.ID || len(out.Steps) != 1 || out.Steps[0].Status != block.StepPublished ||
		!reflect.DeepEqual(out.Reviewed, []string{"sha256:i"}) || got.Preview != out.ID || len(entry) != 1 || w.sets[0] != "canvas-1" {
		t.Fatalf("%+v %+v", out, got)
	}
	assertVclusterOffering(t, entry[0])
	w.got = nil
	postJSON(t, base+"/api/block/preview", BlockPreviewInput{Changes: []BlockPublishInput{edit("sha256:i")},
		Offering: &BlockPreviewOffering{Ref: "oci://reg.io/acme/eks@sha256:cd", Compatibility: "^1.0.0"}}, http.StatusOK, &out)
	if len(w.got) != 1 || out.ChangeSet == "" {
		t.Fatalf("%+v", out)
	}
	w.got = nil
	bad := edit("sha256:i")
	bad.Start = map[string]any{"nope": 1}
	for _, c := range []struct {
		in     BlockPreviewInput
		status int
	}{
		{BlockPreviewInput{Changes: []BlockPublishInput{edit("sha256:other")}}, http.StatusUnprocessableEntity},
		{BlockPreviewInput{Changes: []BlockPublishInput{{BlockChangeInput: BlockChangeInput{Kind: "ladder", Name: "web"}, IntentDigest: "sha256:i"}}}, http.StatusUnprocessableEntity},
		{BlockPreviewInput{Changes: []BlockPublishInput{bad}}, http.StatusUnprocessableEntity},
		{BlockPreviewInput{Changes: []BlockPublishInput{edit("sha256:i")}, Offering: &BlockPreviewOffering{Name: "eks"}}, http.StatusNotFound},
		{BlockPreviewInput{Changes: []BlockPublishInput{edit("sha256:i")}, Offering: &BlockPreviewOffering{Ref: "oci://r/x@sha256:1"}}, http.StatusUnprocessableEntity},
	} {
		postJSON(t, base+"/api/block/preview", c.in, c.status, nil)
	}
	// R15-fields: a preview of no change is the server's refusal, in its words, before any offering is read
	var none DeliveryError
	postJSON(t, base+"/api/block/preview", BlockPreviewInput{Offering: &BlockPreviewOffering{Name: "eks"}}, http.StatusUnprocessableEntity, &none)
	if none.Code != refusal.ArgumentInvalid || none.Message != block.NothingToPreview {
		t.Fatalf("empty preview: %+v", none.Refusal)
	}
	fleetErr = errors.New("down")
	postJSON(t, base+"/api/block/preview", BlockPreviewInput{Changes: []BlockPublishInput{edit("sha256:i")}}, http.StatusServiceUnavailable, nil)
	fleetErr, w.err = nil, errors.New("registry down")
	postJSON(t, base+"/api/block/preview", BlockPreviewInput{Changes: []BlockPublishInput{edit("sha256:i")}}, http.StatusServiceUnavailable, nil)
	if len(w.got) != 0 {
		t.Fatalf("a refused preview published %+v", w.got)
	}
}

// TestBlockPreviewOnTheServerClock: a preview starts on the server's clock,
// so the same start run again (a demo replaying its writes) names the same
// environment with the same end (r5 B3).
func TestBlockPreviewOnTheServerClock(t *testing.T) {
	at := time.Date(2026, 12, 16, 4, 48, 0, 0, time.UTC)
	q := vclusterFleet(t)
	base := serveOptions(t, Options{Fleet: fleetOf(q), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}),
		BlockWrites: &fakeBlockWriter{}, Now: func() time.Time { return at }})
	in := BlockPreviewInput{Changes: []BlockPublishInput{{BlockChangeInput: BlockChangeInput{Kind: "service", Name: "invoices", Edit: map[string]any{"summary": "s"}}, IntentDigest: "sha256:i"}}}
	var a, b block.Preview
	postJSON(t, base+"/api/block/preview", in, http.StatusOK, &a)
	postJSON(t, base+"/api/block/preview", in, http.StatusOK, &b)
	if a.Environment != b.Environment || a.Expires != "2026-12-16T08:48:00Z" || b.Expires != a.Expires {
		t.Fatalf("%+v %+v", a, b)
	}
}

// assertVclusterOffering: the environment entry a preview added names the
// view's vcluster at its digest and compatibility, with the values given.
func assertVclusterOffering(t *testing.T, entry any) {
	t.Helper()
	if o := entry.(map[string]any)["offering"].(map[string]any); o["ref"] != "oci://reg.io/acme/vcluster@sha256:ab" || o["compatibility"] != "^2.0.0" ||
		!reflect.DeepEqual(o["values"], map[string]any{"target": "in-cluster"}) {
		t.Fatalf("%+v", o)
	}
}

// TestBlockPreviewDiscardRoute: a discard publishes each preview revision
// again without its environment under one change set; a ref that names no
// preview revision, a failed plan or an anonymous caller publishes nothing.
func TestBlockPreviewDiscardRoute(t *testing.T) {
	w := &fakeBlockWriter{}
	opts := Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w}
	base := serveOptions(t, opts)
	var out BlockPublishedSet
	postJSON(t, base+"/api/block/preview/discard", BlockPreviewDiscardInput{Refs: []string{"oci://reg.io/acme/invoices:0.3.1-preview.ab@sha256:9"}, ChangeSet: "canvas-2"}, http.StatusOK, &out)
	if out.ChangeSet != "canvas-2" || len(out.Steps) != 1 || !reflect.DeepEqual(w.got[0].Change.Edit.Set["remove_environments"], []any{"preview-ab"}) {
		t.Fatalf("%+v %+v", out, w.got)
	}
	postJSON(t, base+"/api/block/preview/discard", BlockPreviewDiscardInput{Refs: []string{"oci://reg.io/acme/invoices:0.3.1@sha256:9"}}, http.StatusUnprocessableEntity, nil)
	opts.Auth = viewerAuth(false, AuthState{})
	postJSON(t, serveOptions(t, opts)+"/api/block/preview/discard", BlockPreviewDiscardInput{Refs: []string{"oci://reg.io/acme/invoices:0.3.1-preview.ab@sha256:9"}}, http.StatusForbidden, nil)
}

// TestBlockPreviewExtendRoute: an extend publishes each preview revision
// again with the environment's expires moved to minutes from now under one
// change set and answers the new end; a ref that names no live preview
// revision or an anonymous caller publishes nothing.
func TestBlockPreviewExtendRoute(t *testing.T) {
	w := &fakeBlockWriter{}
	opts := Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w}
	base := serveOptions(t, opts)
	var out BlockPreviewExtended
	postJSON(t, base+"/api/block/preview/extend", BlockPreviewExtendInput{Refs: []string{"oci://reg.io/acme/invoices:0.3.1-preview.ab@sha256:9"}, Minutes: 60, ChangeSet: "canvas-3"}, http.StatusOK, &out)
	exp, _ := w.got[0].Change.Edit.Set["set_environment_expires"].([]any)
	if out.ChangeSet != "canvas-3" || out.Expires == "" || len(out.Steps) != 1 || len(exp) != 1 || exp[0].(map[string]any)["expires"] != out.Expires {
		t.Fatalf("%+v %+v", out, w.got)
	}
	postJSON(t, base+"/api/block/preview/extend", BlockPreviewExtendInput{Refs: []string{"oci://reg.io/acme/invoices:0.3.1-preview.ab.discarded@sha256:9"}, Minutes: 60}, http.StatusUnprocessableEntity, nil)
	opts.Auth = viewerAuth(false, AuthState{})
	postJSON(t, serveOptions(t, opts)+"/api/block/preview/extend", BlockPreviewExtendInput{Refs: []string{"oci://reg.io/acme/invoices:0.3.1-preview.ab@sha256:9"}, Minutes: 60}, http.StatusForbidden, nil)
}

// TestBlockPreviewStateRoute: the state of a preview reads from the fleet:
// its service as a box and its expiry; a name that is no preview, or one
// nothing declares, is 404.
func TestBlockPreviewStateRoute(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "shop", Version: "1.0.0-preview.ab12"},
		Environments: []contract.Environment{{Name: "preview-ab12", Lifetime: contract.EnvironmentTemporary, Expires: "2099-01-01T00:00:00Z"}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: c}, Domain: "acme", RequestedRef: "oci://reg.io/acme/shop:1.0.0-preview.ab12", Digest: "sha256:ab"}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	base := serveOptions(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{})})
	var st fleet.PreviewState
	getJSON(t, base+"/api/block/preview/state?environment=preview-ab12", http.StatusOK, &st)
	if st.Environment != "preview-ab12" || st.Expires != "2099-01-01T00:00:00Z" || st.TTLLeft == 0 || len(st.Boxes) != 1 || st.Boxes[0].State != fleet.BoxUnknown || st.Ready {
		t.Fatalf("%+v", st)
	}
	for _, env := range []string{"staging", "preview-zz"} {
		var e struct{ Code, Message string }
		getJSON(t, base+"/api/block/preview/state?environment="+env, http.StatusNotFound, &e)
		if e.Code != "NotFound" || !strings.Contains(e.Message, env) { // the served refusal a page shows (R15-fields)
			t.Fatalf("%s: %+v", env, e)
		}
	}
	var e struct{ Message string }
	getJSON(t, base+"/api/block/preview/state?environment=preview-zz", http.StatusNotFound, &e)
	if !strings.Contains(e.Message, "it has ended or was discarded") {
		t.Fatalf("%+v", e)
	}
}

// TestBlockPreviewDiscardByEnvironment (R15-fields): a discard that names
// only the environment ends the revisions the fleet reads running it; one
// that none runs is the server's NotFound, never words a page made.
func TestBlockPreviewDiscardByEnvironment(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "shop", Version: "1.0.0-preview.ab12"},
		Environments: []contract.Environment{{Name: "preview-ab12", Lifetime: contract.EnvironmentTemporary, Expires: "2099-01-01T00:00:00Z"}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: c}, Domain: "acme", RequestedRef: "oci://reg.io/acme/shop:1.0.0-preview.ab12", Digest: "sha256:ab"}}}))
	if err != nil {
		t.Fatal(err)
	}
	w := &fakeBlockWriter{}
	opts := Options{Fleet: fleetOf(fleet.NewQuery(snap)), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: w}
	base := serveOptions(t, opts)
	var out BlockPublishedSet
	postJSON(t, base+"/api/block/preview/discard", BlockPreviewDiscardInput{Environment: "preview-ab12"}, http.StatusOK, &out)
	if len(out.Steps) != 1 || !reflect.DeepEqual(w.got[0].Change.Edit.Set["remove_environments"], []any{"preview-ab12"}) {
		t.Fatalf("%+v %+v", out, w.got)
	}
	refused := func(base string, in BlockPreviewDiscardInput, status int, code, words string) {
		t.Helper()
		var e struct{ Code, Message string }
		postJSON(t, base+"/api/block/preview/discard", in, status, &e)
		if e.Code != code || !strings.Contains(e.Message, words) {
			t.Fatalf("%+v", e)
		}
	}
	refused(base, BlockPreviewDiscardInput{Environment: "preview-zz"}, http.StatusNotFound, "NotFound", "")
	refused(base, BlockPreviewDiscardInput{}, http.StatusUnprocessableEntity, "ArgumentInvalid", "refs or its environment")
	opts.Fleet = nil
	refused(serveOptions(t, opts), BlockPreviewDiscardInput{Environment: "preview-ab12"}, http.StatusNotFound, "NotFound", "Pacto reads no revision that runs preview-ab12 now")
	opts.Fleet = func(context.Context) (*fleet.Query, error) { return nil, errors.New("unread") }
	postJSON(t, serveOptions(t, opts)+"/api/block/preview/discard", BlockPreviewDiscardInput{Environment: "preview-ab12"}, http.StatusServiceUnavailable, nil)
}
