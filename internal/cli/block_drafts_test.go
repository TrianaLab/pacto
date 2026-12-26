package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// draftsRegistry is an in-process registry and the registry path drafts
// are stored under; down, when set, fails every request.
func draftsRegistry(t *testing.T, down *bool) (string, *draftstore.Store) {
	t.Helper()
	h := testutil.NewReferrersRegistry(testutil.ReferrersOptions{})
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down != nil && *down {
			http.Error(w, "down", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	}))
	reg := strings.TrimPrefix(srv.URL, "http://") + "/acme"
	s, err := draftstore.Open(reg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return reg, s
}

func pgDraft(t *testing.T, s *draftstore.Store, author string) blockdraft.Draft {
	t.Helper()
	start := block.ParseRef("r/x:1")
	d, err := s.Put(t.Context(), blockdraft.Draft{Kind: block.KindOffering, Name: "pg", IntentDigest: "sha256:i", Author: author,
		AuthorSource: "reviewed", ActorClass: "agent", Change: block.Change{Kind: block.KindOffering, Name: "pg", Start: &block.Start{Inferred: &start}}})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestBlockDraftsPublishPending: a person lists the pending drafts and
// publishes one with --pending through the publish path (bound to its
// intent digest), after which it is no longer pending.
func TestBlockDraftsPublishPending(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{}
	out, _, err := w.run(t, "drafts", "--registry", reg)
	expect(t, err == nil && strings.Contains(out, "no pending drafts in "+reg+"/pacto-drafts"), "%v %q", err, out)
	d := pgDraft(t, s, "system:serviceaccount:agents:bot")
	out, _, err = w.run(t, "drafts", "--registry", reg)
	expect(t, err == nil && strings.Contains(out, d.ID+"\toffering/pg\tby system:serviceaccount:agents:bot (agent)"), "%v %q", err, out)
	out, _, err = w.run(t, "drafts", "--registry", reg, "-o", "json")
	expect(t, err == nil && strings.Contains(out, `"intentDigest": "sha256:i"`), "%v %s", err, out)
	_, _, err = w.run(t, "publish", "--pending", d.ID, "--registry", reg, "--draft")
	expect(t, err == errPendingAndDraft, "--pending with --draft: %v", err)
	out, _, err = w.run(t, "publish", "--pending", d.ID, "--registry", reg)
	expect(t, err == nil && out == "published oci://r/acme/pg:1.0.0@sha256:d\n", "%v %q", err, out)
	expect(t, w.published.Start.Inferred.Repo == "r/x" && !w.approval.Agent, "published %+v as %+v", w.published, w.approval)
	_, err = s.Get(t.Context(), d.ID)
	expect(t, isCode(err, refusal.NotFound), "a published draft is still pending: %v", err)
	_, _, err = w.run(t, "publish", "--pending", d.ID, "--registry", reg)
	expect(t, isCode(err, refusal.NotFound), "publishing a closed draft: %v", err)
}

// whoDyn is a cluster whose apiserver says the caller is user.
func whoDyn(user string) dynamic.Interface {
	c := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{"username": user}}}}, nil
	})
	return c
}

// TestBlockDraftsWithdraw: a withdraw records the caller the apiserver
// names, never $USER: a person withdraws any draft, an agent (a service
// account, or a run PACTO_AGENT marks) only its own, and with no cluster
// to say who runs it the caller is the local caller its own --draft
// records, who withdraws only that draft, as pacto_block_withdraw does
// (unified audit R13-35, RC89). A closed draft withdraws as a missing one.
func TestBlockDraftsWithdraw(t *testing.T) {
	noKube(t)
	t.Setenv("USER", "mallory")
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	d := pgDraft(t, s, "system:serviceaccount:agents:other")
	_, _, err := (&blockWorld{}).run(t, "drafts", "--registry", reg, "--withdraw", d.ID)
	expect(t, isCode(err, refusal.NotAllowed) && strings.Contains(err.Error(), "only its own"), "a withdraw of another's draft with no cluster: %v", err)
	mine, perr := s.Put(t.Context(), blockdraft.Draft{Kind: block.KindOffering, Name: "pg", IntentDigest: "sha256:j", Author: "local", AuthorSource: "local", ActorClass: "agent",
		Change: d.Change})
	expect(t, perr == nil, "%v", perr)
	out, _, err := (&blockWorld{}).run(t, "drafts", "--registry", reg, "--withdraw", mine.ID)
	expect(t, err == nil && out == "withdrew "+mine.ID+" as local\n", "a withdraw of your own draft with no cluster: %v %q", err, out)
	bot := &blockWorld{dyn: whoDyn("system:serviceaccount:agents:bot")}
	_, _, err = bot.run(t, "drafts", "--registry", reg, "--withdraw", d.ID)
	expect(t, isCode(err, refusal.NotAllowed) && strings.Contains(err.Error(), "only its own"), "an agent withdrew another's draft: %v", err)
	ana := &blockWorld{dyn: whoDyn("ana@acme.com")}
	t.Setenv("PACTO_AGENT", "bot")
	_, _, err = ana.run(t, "drafts", "--registry", reg, "--withdraw", d.ID)
	expect(t, isCode(err, refusal.NotAllowed), "a run marked for an agent withdrew another's draft: %v", err)
	t.Setenv("PACTO_AGENT", "")
	out, _, err = ana.run(t, "drafts", "--registry", reg, "--withdraw", d.ID)
	expect(t, err == nil && out == "withdrew "+d.ID+" as ana@acme.com\n", "%v %q", err, out)
	out, _, err = ana.run(t, "drafts", "--registry", reg, "--withdraw", d.ID, "-o", "json")
	expect(t, isCode(err, refusal.NotFound) && strings.Contains(out, `"withdrawn": false`), "withdrawing twice: %v %s", err, out)
	own := pgDraft(t, s, "system:serviceaccount:agents:bot")
	out, _, err = bot.run(t, "drafts", "--registry", reg, "--withdraw", own.ID, "-o", "json")
	expect(t, err == nil && strings.Contains(out, `"by": "system:serviceaccount:agents:bot"`), "an agent's own draft: %v %s", err, out)
}

func TestBlockDraftsRefusals(t *testing.T) {
	noKube(t)
	down := false
	reg, _ := draftsRegistry(t, &down)
	w := &blockWorld{}
	for _, args := range [][]string{{"drafts"}, {"publish", "--pending", "x"}} {
		if _, _, err := w.run(t, args...); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v with no registry: %v", args, err)
		}
	}
	down = true
	if _, _, err := w.run(t, "drafts", "--registry", reg); err == nil {
		t.Fatal("listed a registry that is down")
	}
	if _, _, err := w.run(t, "drafts", "--registry", "UPPER CASE"); err == nil {
		t.Fatal("opened a bad registry")
	}
}

// TestDraftStoresWiring: a dashboard stores drafts only with a push
// credential and a registry the store takes, with its drafts TTL; pacto mcp
// only with --drafts-registry.
func TestDraftStoresWiring(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.drafts-ttl", time.Hour)
	for _, d := range []dashboard.Declarer{nil, &dashboardDeclarer{registry: "reg.io/acme"}} {
		if s, err := dashboardDrafts(v, d); s != nil || err != nil {
			t.Fatal("a dashboard that writes nothing stores drafts", s, err)
		}
	}
	kc := oci.NewKeychain(oci.EnvCredentialOptions())
	if s, err := dashboardDrafts(v, &dashboardDeclarer{registry: "UPPER CASE", push: kc}); s != nil || err != nil {
		t.Fatal("a registry the store refuses stores drafts", s, err)
	}
	if s, err := dashboardDrafts(v, &dashboardDeclarer{registry: "reg.io/acme", push: kc}); err != nil || s.TTL != time.Hour || s.Repository != "reg.io/acme/pacto-drafts" {
		t.Fatalf("%+v %v", s, err)
	}
	v.Set("dashboard.drafts-ttl", 32*24*time.Hour)
	if _, err := dashboardDrafts(v, &dashboardDeclarer{registry: "reg.io/acme", push: kc}); err == nil || !strings.Contains(err.Error(), "--drafts-ttl") {
		t.Fatalf("a drafts TTL past the bound: %v", err)
	}
}

// TestMCPDraftStoreWiring: pacto mcp stores drafts only with
// --drafts-registry and a drafts TTL in bounds.
func TestMCPDraftStoreWiring(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("drafts-registry", "", "")
	cmd.Flags().Duration("drafts-ttl", blockdraft.DefaultTTL, "")
	if s, err := mcpDrafts(cmd, ""); s != nil || err != nil {
		t.Fatal(s, err)
	}
	// Over stdio the server's --registry keeps held writes (cold test r14).
	if s, err := mcpDrafts(cmd, "reg.io/acme"); err != nil || s == nil || s.Registry != "reg.io/acme" {
		t.Fatal(s, err)
	}
	_ = cmd.Flags().Set("drafts-registry", "reg.io/acme")
	_ = cmd.Flags().Set("drafts-ttl", "2h")
	if s, err := mcpDrafts(cmd, ""); err != nil || s.TTL != 2*time.Hour {
		t.Fatal(s, err)
	}
	_ = cmd.Flags().Set("drafts-ttl", "0s")
	if _, err := mcpDrafts(cmd, ""); err == nil {
		t.Fatal("a zero --drafts-ttl opened")
	}
	_ = cmd.Flags().Set("drafts-ttl", "2h")
	_ = cmd.Flags().Set("drafts-registry", "UPPER CASE")
	if _, err := mcpDrafts(cmd, ""); err == nil {
		t.Fatal("a bad --drafts-registry opened")
	}
}

// TestAgentDraftAcceptedByAPerson: an agent plans over HTTP MCP, which
// stores its draft as pending and publishes nothing; a person publishes
// it with pacto block publish --pending, which publishes the agent's very
// change as a person (no agent approval) and leaves no pending draft.
func TestAgentDraftAcceptedByAPerson(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{}
	svc := app.NewService(nil, nil)
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{"x": {ResolvedRef: "oci://r/x:1@sha256:x"}}})
	f := &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: pactomcp.FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, nil }}}
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Transport: "http", Fleet: f, Blocks: remoteBlocks(svc, w.deps().blockKernel(svc), f, "", "", "", s)})
	if err != nil {
		t.Fatal(err)
	}
	session := sessionOn(t, server)
	text, isErr := callText(t, session, "pacto_block_plan", map[string]any{"kind": "offering", "name": "pg", "start": map[string]any{"inferred": "r/x:1"}})
	var plan draftAnswer
	expect(t, !isErr && json.Unmarshal([]byte(text), &plan) == nil, "%v %s", isErr, text)
	expect(t, plan.Draft != nil && strings.Contains(plan.Draft.Accept, "--pending"), "no pending draft: %s", text)
	expect(t, w.published.Name == "", "an agent's plan over HTTP published %+v", w.published)
	pending, err := s.List(t.Context())
	expect(t, err == nil && len(pending) == 1, "%+v %v", pending, err)
	expect(t, pending[0].Author == "local" && pending[0].ActorClass == pactomcp.ActorAgent, "%+v", pending[0])
	out, _, err := w.run(t, "publish", "--pending", pending[0].ID, "--registry", reg)
	expect(t, err == nil && strings.Contains(out, "published oci://r/acme/pg"), "%v %q", err, out)
	expect(t, w.published.Start.Inferred.Repo == "r/x" && !w.approval.Agent, "published %+v as %+v", w.published, w.approval)
	text, _ = callText(t, session, "pacto_block_drafts", map[string]any{})
	expect(t, strings.Contains(text, `"drafts":[]`), "a published draft is still listed: %s", text)
}

// TestBlockPreviewPending: a pending preview draft an agent wrote is listed
// as a preview, and pacto block preview --pending starts it signed by the
// person, after which it is no longer pending; a draft a person publishes is
// no preview to start (cold test r16 C22).
func TestBlockPreviewPending(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{}
	d, err := s.Put(t.Context(), blockdraft.Draft{Kind: block.KindService, Name: "invoices", IntentDigest: "sha256:i", Author: "bot", AuthorSource: "local",
		ActorClass: "agent", Preview: "preview-ab", Change: block.Change{Kind: block.KindService, Name: "invoices", Registry: "r/acme", Edit: &block.Edit{Set: map[string]any{"summary": "s"}}}})
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := w.run(t, "drafts", "--registry", reg)
	expect(t, err == nil && strings.Contains(out, d.ID+"\tservice/invoices (preview preview-ab)") &&
		strings.Contains(out, "  accept: "+blockdraft.AcceptCommand(reg, d)+"\n"), "%v %q", err, out)
	oci := []string{"--offering", "oci://r/vcluster@sha256:ab", "--compatibility", "^2.0.0"}
	// publish --pending refuses a preview draft and names its own accept
	// command, the one pacto block drafts printed (cold test r18 R18-7)
	_, _, err = w.run(t, "publish", "--pending", d.ID, "--registry", reg)
	r, _ := refusal.As(err)
	expect(t, r != nil && r.Code == refusal.ArgumentInvalid && r.CLI == blockdraft.AcceptCommand(reg, d), "a preview draft published: %v", err)
	out, _, err = w.run(t, append([]string{"preview", "--pending", d.ID, "--registry", reg}, oci...)...)
	expect(t, err == nil && strings.Contains(out, "0 published service/invoices"), "%v %q", err, out)
	_, err = s.Get(t.Context(), d.ID)
	expect(t, isCode(err, refusal.NotFound), "a started preview draft is still pending: %v", err)
	_, _, err = w.run(t, append([]string{"preview", "--pending", d.ID}, oci...)...)
	expect(t, isCode(err, refusal.ArgumentInvalid), "a pending preview with no registry: %v", err)
	noIntent := writeFile(t, "none.json", `{"kind":"service","name":"x","change":{"Kind":"service","Name":"x"}}`)
	_, _, err = w.run(t, append([]string{"preview", "--plan", noIntent, "--pending", d.ID, "--registry", reg}, oci...)...)
	expect(t, isCode(err, refusal.ArgumentInvalid), "a plan with no intent beside a pending preview: %v", err)
	pg := pgDraft(t, s, "bot")
	_, _, err = w.run(t, append([]string{"preview", "--pending", pg.ID, "--registry", reg}, oci...)...)
	r, _ = refusal.As(err)
	expect(t, isCode(err, refusal.ArgumentInvalid) && strings.Contains(r.CLI, "pacto block publish --pending "+pg.ID), "a publish draft previewed: %v", err)
}

// TestBlockDraftKeptPending: an agent's publish --draft and preview --draft
// keep what they drafted in the pending-draft store pacto mcp keeps its
// drafts in (cold test r17 C21): pacto block drafts lists each with the one
// command a person accepts it with, the very command the write printed, and
// running that command publishes it and closes it. A person's key that
// only drafts a pending draft again leaves it pending.
func TestBlockDraftKeptPending(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{}
	out, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--draft", "--on-behalf-of", "ana", "--registry", reg)
	ds, lerr := s.List(t.Context())
	expect(t, err == nil && lerr == nil && len(ds) == 1 && ds[0].ActorClass == "agent" && ds[0].Name == "pg", "%v %v %+v", err, lerr, ds)
	accept := blockdraft.AcceptCommand(reg, ds[0])
	expect(t, strings.Contains(out, "kept pending as "+ds[0].ID+" (pacto block drafts lists it)\n  Next: a person runs "+accept+"\n"), "%q", out)
	list, _, err := w.run(t, "drafts", "--registry", reg)
	expect(t, err == nil && strings.Contains(list, "  accept: "+accept+"\n"), "the listing and the write name different commands: %v %q", err, list)
	js, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--draft", "--on-behalf-of", "ana", "--registry", reg, "-o", "json")
	expect(t, err == nil && strings.Contains(js, `"acceptCommand": "pacto block publish --pending `), "%v %s", err, js)

	// a key that only drafts the pending draft again leaves it pending, under the same command
	w.keyOnly = true
	out, _, err = w.run(t, strings.Fields(strings.TrimPrefix(accept, "pacto block "))...)
	_, gerr := s.Get(t.Context(), ds[0].ID)
	expect(t, err == nil && gerr == nil && strings.Contains(out, "  Next: a person runs "+accept+"\n"), "%v %v %q", err, gerr, out)
	w.keyOnly = false

	// the next step: the person runs the accept command, which publishes and closes the draft
	out, _, err = w.run(t, strings.Fields(strings.TrimPrefix(accept, "pacto block "))...)
	expect(t, err == nil && out == "published oci://r/acme/pg:1.0.0@sha256:d\n", "%v %q", err, out)
	_, err = s.Get(t.Context(), ds[0].ID)
	expect(t, isCode(err, refusal.NotFound), "an accepted draft is still pending: %v", err)
}

// TestBlockPreviewDraftKeptPending: preview --draft and a publish of several
// plans keep their drafts like TestBlockDraftKeptPending's publish (cold test
// r17 C21, M14): a preview draft's accept command carries the preview's own
// flags, and a key that only drafts it again leaves it pending.
func TestBlockPreviewDraftKeptPending(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{}
	// a preview --draft keeps one draft per reviewed plan, started with the preview's own flags
	edit := writeFile(t, "edit.json", `{"kind":"service","name":"invoices","intentDigest":"sha256:i","change":{"Kind":"service","Name":"invoices","Registry":"r/acme","Edit":{"Set":{"summary":"s"}}}}`)
	oci := []string{"--offering", "oci://r/vcluster@sha256:ab", "--compatibility", "^2.0.0"}
	out, _, err := w.run(t, append([]string{"preview", "--plan", edit, "--draft", "--on-behalf-of", "ana", "--registry", reg, "--change-set", "cs-1"}, oci...)...)
	ds, _ := s.List(t.Context())
	expect(t, err == nil && len(ds) == 1 && strings.HasPrefix(ds[0].Preview, "preview-"), "%v %q %+v", err, out, ds)
	accept := blockdraft.AcceptCommand(reg, ds[0])
	expect(t, strings.Contains(accept, " --offering oci://r/vcluster@sha256:ab --compatibility '^2.0.0' --ttl ") && strings.HasSuffix(accept, " --change-set cs-1") &&
		strings.Contains(out, "  Next: a person runs "+accept+"\n"), "%q %q", accept, out)
	// started by a key that only drafts, the preview stays pending under the same command
	out, _, err = w.run(t, append([]string{"preview", "--pending", ds[0].ID, "--registry", reg, "--draft", "--on-behalf-of", "ana"}, oci...)...)
	_, gerr := s.Get(t.Context(), ds[0].ID)
	expect(t, err == nil && gerr == nil && strings.Contains(out, "  Next: a person runs pacto block preview --pending "+ds[0].ID+" --registry "+reg), "%v %v %q", err, gerr, out)

	// several plans drafted under one change set keep one draft each, accepted in order
	out, _, err = w.run(t, "publish", "--plan", edit, "--plan", edit, "--draft", "--on-behalf-of", "ana", "--registry", reg)
	expect(t, err == nil && strings.Contains(out, "kept pending as ") && strings.Contains(out, " && pacto block publish --pending "), "%v %q", err, out)
}

// TestBlockDraftUnstored: a store that refuses the draft keeps none and the
// write says why, pointing at the plan file instead.
func TestBlockDraftUnstored(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	down := true
	reg, _ := draftsRegistry(t, &down)
	w := &blockWorld{}
	out, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--draft", "--on-behalf-of", "ana", "--registry", reg)
	expect(t, err == nil && strings.Contains(out, "pacto block publish --plan plan.json (not kept as a pending draft: "), "%v %q", err, out)
}

// TestTrustUnreadNextNamesRealFlags (unified audit U20): the next step of
// an unread trust list names flags the commands it names really take.
func TestTrustUnreadNextNamesRealFlags(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "dev"}, deps{})
	for cmd, flag := range map[string]string{"block plan": "trust-file", "mcp": "detected"} {
		c, _, err := root.Find(strings.Fields(cmd))
		if err != nil || c.Flags().Lookup(flag) == nil || !strings.Contains(block.TrustUnreadNext, "--"+flag) {
			t.Errorf("pacto %s --%s: %v", cmd, flag, err)
		}
	}
}

// TestBlockListNamesPendingDrafts (unified audit R8-32): pacto block list --q
// names the pending drafts whose name holds the text, with the command a
// person accepts each with, so a search never says no match beside a draft
// pacto block drafts lists; a store it cannot read names none.
func TestBlockListNamesPendingDrafts(t *testing.T) {
	reg, s := draftsRegistry(t, nil)
	d, err := s.Put(t.Context(), blockdraft.Draft{Kind: block.KindOffering, Name: "team-postgres", IntentDigest: "sha256:t", Author: "bot", ActorClass: "agent",
		Change: block.Change{Kind: block.KindOffering, Name: "team-postgres"}})
	if err != nil {
		t.Fatal(err)
	}
	w := &blockWorld{}
	out, _, err := w.run(t, "list", "--registry", reg, "--q", "Team-Postgres")
	if err != nil || !strings.Contains(out, "offering\tteam-postgres\tpending draft "+d.ID+"\tpacto block publish --pending "+d.ID) || strings.Contains(out, "\nno block matches") {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "list", "--registry", reg, "--q", "team-postgres", "--kind", "policy"); err != nil || !strings.Contains(out, "no published block matched on this page; the pending drafts above match") {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err = w.run(t, "list", "--registry", reg, "--q", "team-postgres", "-o", "json"); err != nil || !strings.Contains(out, `"pending"`) {
		t.Fatalf("%v %s", err, out)
	}
	if out, _, err = w.run(t, "list", "--registry", "reg.invalid/acme", "--q", "team-postgres"); err != nil || strings.Contains(out, "pending draft") {
		t.Fatalf("%v %q", err, out)
	}
}

// TestBlockDraftHeldForAPerson: an agent's publish (--draft, a key) of a plan
// only a person publishes writes no tag: the kernel holds it, the CLI keeps
// it pending exactly as pacto_block_publish does, and the next step is the
// person's accept command, never the refused command again (unified audit
// R9-14). The person's accept command then publishes it.
func TestBlockDraftHeldForAPerson(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{needsPerson: true, keyOnly: true}
	out, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--draft", "--on-behalf-of", "ana", "--registry", reg)
	ds, lerr := s.List(t.Context())
	expect(t, err == nil && lerr == nil && len(ds) == 1 && w.published.Name == "", "a held plan reached its planner: %v %v %+v %+v", err, lerr, ds, w.published)
	accept := blockdraft.AcceptCommand(reg, ds[0])
	expect(t, strings.HasPrefix(out, "held for a person: nothing is published") && strings.Contains(out, "  Next: a person runs "+accept+"\n") &&
		!strings.Contains(out, refusal.PersonPublishCommand), "%q", out)
	js, _, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--draft", "--on-behalf-of", "ana", "--registry", reg, "-o", "json")
	expect(t, err == nil && strings.Contains(js, `"needsPerson": [`) && strings.Contains(js, `"written": true`), "%v %s", err, js)

	// the next step: the person runs the accept command, which publishes
	w.keyOnly = false
	out, _, err = w.run(t, strings.Fields(strings.TrimPrefix(accept, "pacto block "))...)
	expect(t, err == nil && out == "published oci://r/acme/pg:1.0.0@sha256:d\n", "%v %q", err, out)
}
