package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v4/pkg/blockdraft/registry"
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

// TestBlockDraftsPublishPending: a person lists the pending drafts,
// publishes one with --pending through the publish path (bound to its
// intent digest), after which it is no longer pending, and withdraws
// another; an agent the run is marked for withdraws nothing here.
func TestBlockDraftsPublishPending(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	t.Setenv("USER", "ana")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{}
	if out, _, err := w.run(t, "drafts", "--registry", reg); err != nil || !strings.Contains(out, "no pending drafts in "+reg+"/pacto-drafts") {
		t.Fatalf("%v %q", err, out)
	}
	d, other := pgDraft(t, s, "system:serviceaccount:agents:bot"), pgDraft(t, s, "system:serviceaccount:agents:other")
	out, _, err := w.run(t, "drafts", "--registry", reg)
	if err != nil || !strings.Contains(out, d.ID+"\toffering/pg\tby system:serviceaccount:agents:bot (agent)") {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err := w.run(t, "drafts", "--registry", reg, "-o", "json"); err != nil || !strings.Contains(out, `"intentDigest": "sha256:i"`) {
		t.Fatalf("%v %s", err, out)
	}
	if _, _, err := w.run(t, "publish", "--pending", d.ID, "--registry", reg, "--draft"); err != errPendingAndDraft {
		t.Fatal(err)
	}
	out, _, err = w.run(t, "publish", "--pending", d.ID, "--registry", reg)
	if err != nil || out != "published oci://r/acme/pg:1.0.0@sha256:d\n" || w.published.Start.Inferred.Repo != "r/x" || w.approval.Agent {
		t.Fatalf("%v %q %+v", err, out, w.approval)
	}
	if _, err := s.Get(t.Context(), d.ID); !isCode(err, refusal.NotFound) {
		t.Fatalf("a published draft is still pending: %v", err)
	}
	if _, _, err := w.run(t, "publish", "--pending", d.ID, "--registry", reg); !isCode(err, refusal.NotFound) {
		t.Fatalf("publishing a closed draft: %v", err)
	}
	t.Setenv("PACTO_AGENT", "bot")
	if _, _, err := w.run(t, "drafts", "--registry", reg, "--withdraw", other.ID); !isCode(err, refusal.NotAllowed) {
		t.Fatalf("an agent's run withdrew a draft: %v", err)
	}
	if cliPerson() != "agent:bot" {
		t.Fatal(cliPerson())
	}
	t.Setenv("PACTO_AGENT", "")
	if out, _, err := w.run(t, "drafts", "--registry", reg, "--withdraw", other.ID); err != nil || out != "withdrew "+other.ID+"\n" {
		t.Fatalf("%v %q", err, out)
	}
	if out, _, err := w.run(t, "drafts", "--registry", reg, "--withdraw", other.ID, "-o", "json"); !isCode(err, refusal.NotFound) || !strings.Contains(out, `"withdrawn": false`) {
		t.Fatalf("withdrawing twice: %v %s", err, out)
	}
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
