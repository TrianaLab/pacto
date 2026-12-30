package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"

	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
)

// pushSource writes doc as instance tag of repo with no planner, as a
// second writer racing past the overlap check would.
func pushSource(t *testing.T, e *catEnv, repo, tag string, doc map[string]any) {
	t.Helper()
	body, _ := json.Marshal(doc)
	d, err := e.reg.Write(t.Context(), repo, publish.Blob(sourceType, body, nil))
	if err == nil {
		err = e.reg.Tag(t.Context(), repo, d, tag)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// signedSource is pushSource signed with signKey, as a publish signs it.
func signedSource(t *testing.T, e *catEnv, signKey, repo, tag string, doc map[string]any) {
	t.Helper()
	pushSource(t, e, repo, tag, doc)
	h, err := e.reg.Head(t.Context(), repo+":"+tag)
	if err != nil {
		t.Fatal(err)
	}
	c, err := keyDeclareSigner(declareSigning{Key: signKey})
	if err == nil {
		err = publish.SignDigest(t.Context(), e.reg, c.Signer, repo, h.Digest)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func collect(t *testing.T, src fleet.Source) *fleet.Collection {
	t.Helper()
	col, err := src.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return col
}

// TestInstalledSourcesRowsOverlapAndCost (A5, amendment 2026-11-27l): each
// instance of <registry>/pacto-sources is a row; an overlap already
// published is an ApplierOverlap finding on both rows; a cost instance
// becomes an OpenCost source unless --opencost names it, and one whose URL
// the fleet refuses is only a row.
func TestInstalledSourcesRowsOverlapAndCost(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	repo := e.registry + "/pacto-sources"
	publishSource(t, e, ctx, sourceChange(e, "argo-prod", argoProd))
	signedSource(t, e, e.signKey, repo, "flux-all.1", map[string]any{"type": "flux", "cluster": "eu-prod", "namespace": "*"})
	signedSource(t, e, e.signKey, repo, "spend.1", map[string]any{"type": "cost", "url": "https://cost.acme.io", "currency": "EUR", "clusters": []string{"eu-prod"}})
	signedSource(t, e, e.signKey, repo, "flagged.1", map[string]any{"type": "cost", "url": "https://flag.acme.io", "clusters": []string{"eu-prod"}})
	signedSource(t, e, e.signKey, repo, "odd.1", map[string]any{"type": "cost", "url": "ftp://odd.acme.io", "clusters": []string{"eu-prod"}})

	got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}, OpenCost: []fleetsrc.OpenCostSpec{{Name: "flagged"}}})
	ids := make([]string, len(got))
	for i, s := range got {
		ids[i] = s.ID()
	}
	if !slices.Equal(ids, []string{"opencost:spend", sourceKindDataSources}) || got[0].Kind() != fleet.SourceKindCost {
		t.Fatalf("sources %v", ids)
	}
	col := collect(t, got[1])
	if !col.Advisory || len(col.Providers) != 5 {
		t.Fatalf("rows %+v", col.Providers)
	}
	for _, p := range col.Providers {
		overlapped := p.ID == "source:argo-prod" || p.ID == "source:flux-all"
		if overlapped != (p.Status == fleet.SourcePartial) || overlapped != (len(p.Limitations) == 1) || !strings.Contains(p.Evidence, repo) {
			t.Errorf("%s: %+v", p.ID, p)
		}
		if overlapped && (p.Limitations[0].Code != "ApplierOverlap" || !strings.Contains(p.Limitations[0].Message, "argocd argo-prod and flux flux-all")) {
			t.Errorf("%s: %+v", p.ID, p.Limitations)
		}
	}
}

// TestInstalledSourcesEmptyAndUnreadable: a registry with no data sources
// adds nothing; an unreadable one is an advisory source that says so.
func TestInstalledSourcesEmptyAndUnreadable(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	if got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}}); len(got) != 0 {
		t.Fatalf("an empty registry added %d sources", len(got))
	}
	pushSource(t, e, e.registry+"/pacto-sources", "a.1", map[string]any{"type": "kubernetes", "member": "eu-prod"})
	got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry, "bad repo"}})
	if len(got) != 2 || got[0].ID() != sourceKindDataSources+"-1" || got[1].ID() != sourceKindDataSources+"-2" {
		t.Fatalf("%d sources", len(got))
	}
	col := collect(t, got[1])
	if !col.Advisory || col.State == nil || col.State.Status != fleet.SourceUnavailable || col.State.Error.Code != "SOURCES_UNREAD" || len(col.Providers) != 0 {
		t.Fatalf("%+v", col)
	}
}

// TestInstalledSourcesReadChildren (26g, KB-S14-4): a pacto-installation
// instance becomes a child source read with the token its env names, on
// behalf of the identity the detection advertises; one whose URL the fleet
// refuses is only a row.
func TestInstalledSourcesReadChildren(t *testing.T) {
	var path, auth string
	child := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, auth = r.Header.Get(fleet.FederationPathHeader), r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"installation":"key-eu","completeness":"complete","services":[]}`))
	}))
	host := strings.TrimPrefix(child.URL, "https://")
	host = strings.TrimPrefix(host, "http://")
	t.Setenv("PACTO_FEDERATION_TOKEN_EU_CHILD", "fleet-read")
	t.Setenv("PACTO_FEDERATION_HOST_EU_CHILD", host)
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e, host)
	repo := e.registry + "/pacto-sources"
	token := map[string]any{"secretKeyRef": map[string]any{"name": "eu", "key": "token"}}
	signedSource(t, e, e.signKey, repo, "eu-child.1", map[string]any{"type": "pacto-installation", "url": child.URL, "token": token})
	signedSource(t, e, e.signKey, repo, "odd.1", map[string]any{"type": "pacto-installation", "url": "ftp://odd.acme.io", "token": token})
	b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, Installation: &detect.Installation{SnapshotKeyID: "key-root"}})
	detected := filepath.Join(t.TempDir(), "detected.json")
	if err := os.WriteFile(detected, b, 0o600); err != nil {
		t.Fatal(err)
	}
	got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}, Detected: detected})
	if len(got) != 2 || got[0].ID() != "pacto-installation:eu-child" {
		t.Fatalf("%v", got)
	}
	if col := collect(t, got[0]); col.Installation == nil || col.Installation.Installation != "key-eu" || path != "key-root" || auth != "Bearer fleet-read" {
		t.Fatalf("%+v %q %q", col, path, auth)
	}
	if got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}}); collect(t, got[0]) == nil || path != "" {
		t.Fatalf("no detection, no identity on the path: %q", path)
	}
	// With no trust of its own, the reader takes the trust the detection
	// advertises: its blocks.publishers and sources.allowedHosts.
	path, auth = "", ""
	c := BlockCallerOf(ctx)
	b, _ = json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Installation: &detect.Installation{SnapshotKeyID: "key-root", Blocks: c.Facts.Trust}})
	detected = filepath.Join(t.TempDir(), "detected.json") // a detection is read once per file
	if err := os.WriteFile(detected, b, 0o600); err != nil {
		t.Fatal(err)
	}
	c.Facts = block.Facts{}
	got = e.svc.installedSources(WithBlockCaller(t.Context(), c), FleetOptions{Discover: []string{e.registry}, Detected: detected})
	if len(got) != 2 || collect(t, got[0]) == nil || path != "key-root" || auth != "Bearer fleet-read" {
		t.Fatalf("the detection's trust was not read: %+v %q %q", collect(t, got[len(got)-1]).Providers, path, auth)
	}
}

// TestInstalledSourcesHoldUntrusted (p12-independent F22, read side): a
// registry writer who repoints a child installation source, unsigned or
// signed by a key the installation does not trust for kind source, or at a
// host sources.allowedHosts does not list, gets no request and no token:
// each is a row with the limitation that held it.
func TestInstalledSourcesHoldUntrusted(t *testing.T) {
	var hits int
	child := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"installation":"key-eu","completeness":"complete","services":[]}`))
	}))
	host := strings.TrimPrefix(child.URL, "http://")
	for _, n := range []string{"UNSIGNED", "ROGUE"} { // elsewhere has no token: only allowedHosts holds it
		t.Setenv("PACTO_FEDERATION_TOKEN_"+n, "fleet-read")
		t.Setenv("PACTO_FEDERATION_HOST_"+n, host)
	}
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e, host)
	repo := e.registry + "/pacto-sources"
	token := map[string]any{"secretKeyRef": map[string]any{"name": "eu", "key": "token"}}
	doc := map[string]any{"type": "pacto-installation", "url": child.URL, "token": token}
	pushSource(t, e, repo, "unsigned.1", doc)
	dir := t.TempDir()
	keyFiles(t, dir)
	signedSource(t, e, filepath.Join(dir, "cosign.key"), repo, "rogue.1", doc)
	signedSource(t, e, e.signKey, repo, "elsewhere.1", map[string]any{"type": "pacto-installation", "url": "https://evil.example", "token": token})

	got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}})
	if len(got) != 1 || got[0].ID() != sourceKindDataSources {
		t.Fatalf("held sources were read: %v", got)
	}
	want := map[string]string{"source:unsigned": "BlockSignatureUnverified", "source:rogue": "BlockSignatureUnverified", "source:elsewhere": "HostNotAllowed"}
	for _, p := range collect(t, got[0]).Providers {
		if p.Status != fleet.SourcePartial || len(p.Limitations) != 1 || p.Limitations[0].Code != want[p.ID] {
			t.Errorf("%s: %+v", p.ID, p)
		}
	}
	if hits != 0 {
		t.Fatalf("a held child was read %d times", hits)
	}
}

// TestInstalledSourcesTokenBoundToHost (p12-independent F22): the
// federation token goes only to the host PACTO_FEDERATION_HOST_<NAME>
// names; a source whose URL names another host, or a token bound to none,
// is held.
func TestInstalledSourcesTokenBoundToHost(t *testing.T) {
	child := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a child with an unbound token was read")
	}))
	host := strings.TrimPrefix(child.URL, "http://")
	t.Setenv("PACTO_FEDERATION_TOKEN_EU_CHILD", "fleet-read")
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e, host)
	repo := e.registry + "/pacto-sources"
	signedSource(t, e, e.signKey, repo, "eu-child.1", map[string]any{"type": "pacto-installation", "url": child.URL,
		"token": map[string]any{"secretKeyRef": map[string]any{"name": "eu", "key": "token"}}})
	for _, bound := range []string{"", "approved.acme.io"} {
		t.Setenv("PACTO_FEDERATION_HOST_EU_CHILD", bound)
		got := e.svc.installedSources(ctx, FleetOptions{Discover: []string{e.registry}})
		if len(got) != 1 {
			t.Fatalf("bound to %q: %v", bound, got)
		}
		if p := collect(t, got[0]).Providers[0]; p.Status != fleet.SourcePartial || !strings.Contains(p.Limitations[0].Message, "PACTO_FEDERATION_HOST_EU_CHILD") {
			t.Fatalf("bound to %q: %+v", bound, p)
		}
	}
}

// TestGuardedSourceClient (p12-independent F22): an internal address is
// dialed only for a host sources.allowedHosts names exactly; one a
// *.<domain> entry allows, or none, is refused at dial time.
func TestGuardedSourceClient(t *testing.T) {
	srv := testutil.NewServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	host := strings.TrimPrefix(srv.URL, "http://")
	for hosts, ok := range map[string]bool{host: true, "*.acme.io": false, "": false} {
		facts := block.Facts{Read: true, Trust: &block.Trust{Sources: block.SourceSettings{AllowedHosts: strings.Fields(hosts)}}}
		resp, err := guardedSourceClient(srv.URL, facts).Get(srv.URL)
		if err == nil {
			_ = resp.Body.Close()
		}
		if (err == nil) != ok || !ok && !errors.Is(err, errInternalSource) {
			t.Errorf("allowed %q: %v", hosts, err)
		}
	}
	// A redirect is never followed: the first answer is the answer.
	if err := guardedSourceClient(srv.URL, block.Facts{}).CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("redirect: %v", err)
	}
}

// TestSourceVerifierPersonSigned: with no publisher trusted for kind
// source, a data source instance signed by a person whose signer entry
// names its repository is trusted; an unsigned one, one whose signer's
// entry names no repositories (a data source has no owner team, so such an
// entry covers none) or another repository, or any one when the trusted
// root cannot be read, is not.
func TestSourceVerifierPersonSigned(t *testing.T) {
	e := newDeclareEnv(t)
	e.svc.BundleStore = oci.NewClient(anonymous, oci.WithInsecureRegistries(e.host))
	repo := e.host + "/acme/pacto-sources"
	files := map[string]string{"pacto.yaml": "pactoVersion: \"2.5\"\nservice:\n  name: eu\n  version: 1.0.0\n"}
	person := e.signer(t, personToken("ana@acme.com"))
	signed := e.publishBundle(t, repo, "signed", files, &person)
	files["pacto.yaml"] += "  summary: unsigned\n"
	unsigned := e.publishBundle(t, repo, "unsigned", files, nil)
	scoped := func(root string, repos ...string) func(string) bool {
		pc := &ProvenanceChecker{now: time.Now, TrustedRoot: root, Trust: func(context.Context) (Installation, error) {
			return Installation{Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: ".*", Repositories: repos, TrustedRoot: string(e.ss.RootJSON)}},
				InteractiveIssuers: []string{personIssuer}}, nil
		}}
		return e.svc.sourceVerifier(t.Context(), FleetOptions{Provenance: pc, Discover: []string{e.host + "/acme"}}, block.Facts{}, repo)
	}
	verifier := func(root string) func(string) bool { return scoped(root, e.host+"/acme/*") }
	if v := verifier(e.root); !v(signed) || v(unsigned) {
		t.Fatalf("signed %v, unsigned %v", v(signed), v(unsigned))
	}
	if scoped(e.root)(signed) || scoped(e.root, e.host+"/other/*")(signed) {
		t.Fatal("trusted by a signer entry that does not name its repository")
	}
	if verifier(filepath.Join(t.TempDir(), "missing.json"))(signed) {
		t.Fatal("trusted with no trusted root read")
	}
	// Team ownership never covers a data source: ana's team owning the
	// repository under the owner policy does not make an entry naming no
	// repositories cover it.
	owned := &ProvenanceChecker{now: time.Now, TrustedRoot: e.root, Trust: func(context.Context) (Installation, error) {
		return Installation{Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: ".*", TrustedRoot: string(e.ss.RootJSON)}},
			Owners: &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{"t": {{Issuer: personIssuer, Subject: `^ana@acme\.com$`}}},
				TeamRepositories: map[string][]string{"t": {repo}}}}, nil
	}}
	if e.svc.sourceVerifier(t.Context(), FleetOptions{Provenance: owned, Discover: []string{e.host + "/acme"}}, block.Facts{}, repo)(signed) {
		t.Fatal("trusted through the team that owns its repository")
	}
}

// TestApplierSources: the instances of every registry's pacto-sources, for
// a status row's overlaps; no registry reads none and an unreadable one is
// the error, never an empty list.
func TestApplierSources(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	if e.svc.ApplierSources(nil) != nil {
		t.Fatal("no registry reads nothing")
	}
	pushSource(t, e, e.registry+"/pacto-sources", "flux-all.1", map[string]any{"type": "flux", "cluster": "eu-prod", "namespace": "*"})
	all, err := e.svc.ApplierSources([]string{e.registry})(ctx)
	if err != nil || len(all) != 1 || all[0].Name != "flux-all" {
		t.Fatalf("%+v %v", all, err)
	}
	if _, err := e.svc.ApplierSources([]string{e.registry, "bad repo"})(ctx); err == nil {
		t.Fatal("an unreadable registry read as no sources")
	}
}
