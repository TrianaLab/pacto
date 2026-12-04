package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v4/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// draftsRegistry is an in-process registry and the registry path drafts
// are stored under; down, when set, fails every request.
func draftsRegistry(t *testing.T, down *bool) (string, *draftstore.Store) {
	t.Helper()
	h := testutil.NewReferrersRegistry(testutil.ReferrersOptions{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down != nil && *down {
			http.Error(w, "down", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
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

// TestBlockDraftsWithdraw: a person withdraws a pending draft; an agent the
// run is marked for withdraws nothing here; a closed draft withdraws as a
// missing one.
func TestBlockDraftsWithdraw(t *testing.T) {
	noKube(t)
	t.Setenv("USER", "ana")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{}
	d := pgDraft(t, s, "system:serviceaccount:agents:other")
	t.Setenv("PACTO_AGENT", "bot")
	_, _, err := w.run(t, "drafts", "--registry", reg, "--withdraw", d.ID)
	expect(t, isCode(err, refusal.NotAllowed), "an agent's run withdrew a draft: %v", err)
	expect(t, cliPerson() == "agent:bot", "%s", cliPerson())
	t.Setenv("PACTO_AGENT", "")
	out, _, err := w.run(t, "drafts", "--registry", reg, "--withdraw", d.ID)
	expect(t, err == nil && out == "withdrew "+d.ID+"\n", "%v %q", err, out)
	out, _, err = w.run(t, "drafts", "--registry", reg, "--withdraw", d.ID, "-o", "json")
	expect(t, isCode(err, refusal.NotFound) && strings.Contains(out, `"withdrawn": false`), "withdrawing twice: %v %s", err, out)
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
	t.Setenv("USER", "")
	if cliPerson() != "unknown" {
		t.Fatal(cliPerson())
	}
}

// TestDraftStoresWiring: a dashboard stores drafts only with a push
// credential and a registry the store takes, with its drafts TTL; pacto mcp
// only with --drafts-registry.
func TestDraftStoresWiring(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.drafts-ttl", time.Hour)
	if dashboardDrafts(v, nil) != nil || dashboardDrafts(v, &dashboardDeclarer{registry: "reg.io/acme"}) != nil {
		t.Fatal("a dashboard that writes nothing stores drafts")
	}
	kc := oci.NewKeychain(oci.EnvCredentialOptions())
	if dashboardDrafts(v, &dashboardDeclarer{registry: "UPPER CASE", push: kc}) != nil {
		t.Fatal("a registry the store refuses stores drafts")
	}
	if s := dashboardDrafts(v, &dashboardDeclarer{registry: "reg.io/acme", push: kc}); s == nil || s.TTL != time.Hour || s.Repository != "reg.io/acme/pacto-drafts" {
		t.Fatalf("%+v", s)
	}
	cmd := &cobra.Command{}
	cmd.Flags().String("drafts-registry", "", "")
	cmd.Flags().Duration("drafts-ttl", blockdraft.DefaultTTL, "")
	if s, err := mcpDrafts(cmd); s != nil || err != nil {
		t.Fatal(s, err)
	}
	_ = cmd.Flags().Set("drafts-registry", "reg.io/acme")
	_ = cmd.Flags().Set("drafts-ttl", "2h")
	if s, err := mcpDrafts(cmd); err != nil || s.TTL != 2*time.Hour {
		t.Fatal(s, err)
	}
	_ = cmd.Flags().Set("drafts-registry", "UPPER CASE")
	if _, err := mcpDrafts(cmd); err == nil {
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
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Transport: "http", Fleet: f, Blocks: remoteBlocks(svc, w.deps().blockKernel(svc), f, "", s)})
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
