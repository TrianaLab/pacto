package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// revisionWorld is a registry holding invoices 0.3.0 as CI published it,
// the drafts stored under it and a person's signing key.
type revisionWorld struct {
	reg, host, key string
	// person are the flags a person's Sigstore login signs with: a key
	// names no person, so it only drafts (unified audit R12-13).
	person []string
}

func newRevisionWorld(t *testing.T) (*revisionWorld, func(args ...string) (string, error)) {
	t.Helper()
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	t.Setenv("SIGSTORE_ID_TOKEN", "")
	reg, _ := draftsRegistry(t, nil)
	w := &revisionWorld{reg: reg, host: strings.SplitN(reg, "/", 2)[0]}
	t.Setenv("PACTO_INSECURE_REGISTRIES", w.host)
	dir := filepath.Join(t.TempDir(), "invoices")
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(priv)
	w.key = filepath.Join(t.TempDir(), "person.key")
	if os.MkdirAll(dir, 0o755) != nil || os.WriteFile(filepath.Join(dir, "pacto.yaml"),
		[]byte("pactoVersion: \"2.6\"\nservice:\n  name: invoices\n  version: 0.3.0\n  owner: {team: billing}\n"), 0o600) != nil ||
		os.WriteFile(w.key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600) != nil {
		t.Fatal("writing invoices and the key")
	}
	ss := testutil.New(t)
	root := filepath.Join(t.TempDir(), "trusted_root.json")
	if os.WriteFile(root, ss.RootJSON, 0o600) != nil {
		t.Fatal("writing the trusted root")
	}
	w.person = []string{"--fulcio-url", ss.Fulcio, "--timestamp-url", ss.TSA, "--rekor-url", "", "--trusted-root", root}
	d := defaultDeps()
	d.freshLogin = func(context.Context, authn.FreshConfig) (string, error) {
		return testutil.TokenWith(map[string]string{"sub": "ana@acme.com", "email": "ana@acme.com", "email_verified": "true", "iss": e2eIssuer}), nil
	}
	run := func(args ...string) (string, error) {
		root := newRootCommand(w.svc(), VersionInfo{Version: "dev"}, d)
		out := &bytes.Buffer{}
		root.SetOut(out)
		root.SetErr(&bytes.Buffer{})
		err := Execute(context.Background(), root, args)
		return out.String(), err
	}
	if out, err := run("push", "oci://"+reg+"/invoices:0.3.0", "-p", dir); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	return w, run
}

func (w *revisionWorld) svc() *app.Service {
	return app.NewService(oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(w.host)), nil)
}

// draftsAt is the drafts store under reg.
func draftsAt(t *testing.T, reg string) *draftstore.Store {
	t.Helper()
	s, err := draftstore.Open(reg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// registryTags are the tags of repo, read over plain HTTP.
func registryTags(t *testing.T, repo string) []string {
	t.Helper()
	r, err := remote.NewRepository(repo)
	if err != nil {
		t.Fatal(err)
	}
	r.PlainHTTP = true
	var tags []string
	if err := r.Tags(t.Context(), "", func(page []string) error { tags = append(tags, page...); return nil }); err != nil {
		t.Fatal(err)
	}
	return tags
}

// pr482 is the edit that lets pull request 482 have a preview environment
// that expires tomorrow, as pacto_edit's typed fields.
var pr482 = map[string]any{"add_environments": []any{map[string]any{"name": "pr-482", "lifetime": "temporary", "expires": "2026-12-08T12:00:00Z"}}}

// TestAgentRevisionEditDraftPublishedByAPerson: over HTTP an agent plans a
// change to the published invoices with pacto_block_plan, kind service and
// pacto_edit's fields, naming no registry: the plan edits the newest
// version against the installation's registry, is stored as the agent's
// pending draft and publishes nothing; a person publishes it with pacto
// block publish --pending, signed by them, as the next version, and the
// draft leaves the pending list. A new contract from scratch is stored as
// a pending draft as well.
func TestAgentRevisionEditDraftPublishedByAPerson(t *testing.T) {
	w, run := newRevisionWorld(t)
	s := draftsAt(t, w.reg)
	svc := w.svc()
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		fleet.RevisionKey(w.reg + "/invoices"): {ResolvedRef: "oci://" + w.reg + "/invoices:0.3.0@sha256:x"}}})
	f := &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: pactomcp.FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, nil }}}
	server, err := pactomcp.New("v", pactomcp.Authoring{Remote: true}, pactomcp.Modes{Transport: "http", Fleet: f, Blocks: remoteBlocks(svc, svc.BlockKernel(), f, "", w.reg, "", s)})
	expect(t, err == nil, "%v", err)
	session := sessionOn(t, server)
	text, isErr := callText(t, session, "pacto_block_plan", map[string]any{"kind": "service", "name": "invoices", "edit": pr482})
	draftID := checkAgentPlanDraft(t, text, isErr, s, w.reg)

	out, err := run(append([]string{"block", "publish", "--pending", draftID, "--registry", w.reg, "-o", "json"}, w.person...)...)
	var published struct {
		Ref string `json:"ref"`
	}
	expect(t, err == nil && json.Unmarshal([]byte(out), &published) == nil && strings.HasPrefix(published.Ref, "oci://"+w.reg+"/invoices:0.3.1@sha256:"), "%v %s", err, out)
	b, err := w.svc().BundleStore.Pull(t.Context(), strings.TrimPrefix(published.Ref, "oci://"))
	expect(t, err == nil && len(b.Contract.Environments) == 1 && b.Contract.Environments[0].Name == "pr-482", "%+v %v", b, err)
	pending, err := s.List(t.Context())
	expect(t, err == nil && len(pending) == 0, "a published draft is still pending: %+v %v", pending, err)

	text, isErr = callText(t, session, "pacto_block_plan", map[string]any{"kind": "service", "name": "billing", "owner": "team-billing", "start": map[string]any{"scratch": map[string]any{}}})
	expect(t, !isErr && strings.Contains(text, `"draft"`), "%s", text)
	pending, _ = s.List(t.Context())
	expect(t, len(pending) == 1 && pending[0].Name == "billing", "a scratch plan stored no draft: %+v", pending)
}

// checkAgentPlanDraft asserts an agent's service-edit plan bumps invoices to
// 0.3.1 with pr-482, is stored as its only pending draft against reg and
// publishes nothing, and returns the draft id.
func checkAgentPlanDraft(t *testing.T, text string, isErr bool, s *draftstore.Store, reg string) string {
	t.Helper()
	var plan struct {
		Declarations string `json:"declarations"`
		IntentDigest string `json:"intentDigest"`
		Detail       struct {
			Changes       []string `json:"changes"`
			ImpactUnknown string   `json:"impactUnknown"`
		} `json:"detail"`
		Draft *struct {
			ID         string `json:"id"`
			ActorClass string `json:"actorClass"`
			Accept     string `json:"accept"`
		} `json:"draft"`
	}
	expect(t, !isErr && json.Unmarshal([]byte(text), &plan) == nil, "%v %s", isErr, text)
	expect(t, plan.Draft != nil && plan.Draft.ID != "" && plan.Draft.ActorClass == pactomcp.ActorAgent && strings.Contains(plan.Draft.Accept, "--pending"), "no pending draft: %s", text)
	expect(t, strings.Contains(plan.Declarations, "pr-482") && strings.Contains(plan.Declarations, "version: 0.3.1") && len(plan.Detail.Changes) > 0, "%s", text)
	pending, err := s.List(t.Context())
	expect(t, err == nil && len(pending) == 1 && pending[0].Kind == block.KindService && pending[0].Name == "invoices", "%+v %v", pending, err)
	expect(t, pending[0].Change.Registry == reg, "the draft plans against %q", pending[0].Change.Registry)
	if tags := registryTags(t, reg+"/invoices"); !slices.Equal(tags, []string{"0.3.0"}) {
		t.Fatalf("an agent's plan published: %v", tags)
	}
	return plan.Draft.ID
}

// TestStdioRevisionEditStoresNoDraft: over stdio pacto_edit is still served
// and the same service edit plans with no draft and stores nothing.
func TestStdioRevisionEditStoresNoDraft(t *testing.T) {
	w, _ := newRevisionWorld(t)
	s := draftsAt(t, w.reg)
	svc := w.svc()
	surfaces := newBlockSurfacesAt(t, svc, svc.BlockKernel(), w.reg)
	tools, err := surfaces.session.ListTools(t.Context(), nil)
	expect(t, err == nil && slices.ContainsFunc(tools.Tools, func(tool *mcpsdk.Tool) bool { return tool.Name == "pacto_edit" }), "stdio serves no pacto_edit: %v", err)
	text, isErr := callText(t, surfaces.session, "pacto_block_plan", map[string]any{"kind": "service", "name": "invoices", "registry": w.reg, "edit": pr482})
	expect(t, !isErr && strings.Contains(text, `"intentDigest"`) && strings.Contains(text, "pr-482") && !strings.Contains(text, `"draft"`), "%v %s", isErr, text)
	pending, err := s.List(t.Context())
	expect(t, err == nil && len(pending) == 0, "%+v %v", pending, err)
	// A revision start pins the version edited.
	r, err := remote.NewRepository(w.reg + "/invoices")
	expect(t, err == nil, "%v", err)
	r.PlainHTTP = true
	desc, err := r.Resolve(t.Context(), "0.3.0")
	expect(t, err == nil, "%v", err)
	text, isErr = callText(t, surfaces.session, "pacto_block_plan", map[string]any{"kind": "service", "name": "invoices", "registry": w.reg,
		"start": map[string]any{"revision": map[string]any{"digest": desc.Digest.String()}}, "edit": map[string]any{"summary": "Invoices for every order"}})
	expect(t, !isErr && strings.Contains(text, "Invoices for every order") && strings.Contains(text, "version: 0.3.1"), "%v %s", isErr, text)
}
