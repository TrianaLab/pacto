package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
)

// demoFleet builds the browser demo's fleet from the same bundles the wasm binary embeds.
func demoFleet(t *testing.T) *fleet.FleetSnapshot {
	t.Helper()
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// demoClusterID is the kube-system UID the demo's hub cluster reports.
const demoClusterID = "5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11"

// demoHrefs are the demo hrefs published outside the app: the docs' links
// into the demo and any hash in the demo transcripts.
func demoHrefs(t *testing.T) []string {
	t.Helper()
	docLink := regexp.MustCompile(`/demo/(#/[^"'\s)<>]+)`)
	hash := regexp.MustCompile(`"(#/[^"]+)"`)
	var out []string
	collect := func(path string, re *regexp.Regexp) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllSubmatch(b, -1) {
			out = append(out, string(m[1]))
		}
	}
	walk := func(root, ext string, re *regexp.Regexp) {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ext) {
				collect(path, re)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	walk("../../docs", ".md", docLink)
	walk("generated", ".md", hash)
	return append(out, publishedBefore514S3...)
}

// publishedBefore514S3 are hrefs the demo published before it became a hub
// with members (the retired in-browser walkthroughs and the layout gate's routes): they
// carry 3-part target keys and keep resolving to their one target.
var publishedBefore514S3 = []string{
	"#/fleet/targets/prod%2FDeployment%2Fpayments?correlationID=CHG-2077",
	"#/fleet/targets/prod%2FDeployment%2Fpayments-service",
	"#/fleet/targets/prod%2FDeployment%2Fstorefront-web",
	"#/fleet/targets/prod%2FCronJob%2Faudit-log",
	"#/fleet/targets/staging%2FDeployment%2Fnotification-worker",
	"#/fleet/targets/test%2FDeployment%2Fcheckout",
}

// entityRoutes map an app route that names one entity to its entity kind.
var entityRoutes = []struct{ prefix, kind string }{
	{"#/fleet/targets/", "target"},
	{"#/fleet/services/", "service"},
	{"#/fleet/changes/", "service"},
	{"#/fleet/graph/service/", "service"},
	{"#/fleet/offerings/", "offering"},
	// the dashboard's own addresses, which name an entity by its name: the page and its sub-pages (Changes, a Stage)
	{"#/services/", "service"},
	{"#/stages/", "service"},
	{"#/externals/", "external"},
	{"#/offerings/", "offering"},
}

// TestDemoHubAndMembersKeepHrefs: the demo is a hub with two members, so its
// target keys are cluster-qualified, and every href published outside the
// app still names exactly one entity: no 409 (a 3-part key that names targets
// in two clusters) and no 404, including the addresses that name an
// entity by its name (#/services/legacy-billing), as a real caller asks.
func TestDemoHubAndMembersKeepHrefs(t *testing.T) {
	snap := demoFleet(t)
	q := fleet.NewQuery(snap)
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }})
	hrefs := demoHrefs(t)
	resolved := 0
	for _, href := range hrefs {
		path, _, _ := strings.Cut(href, "?")
		for _, r := range entityRoutes {
			enc, ok := strings.CutPrefix(path, r.prefix)
			if !ok || enc == "" || (strings.HasPrefix(r.prefix, "#/fleet/") && strings.Contains(enc, "/")) {
				continue
			}
			enc, _, _ = strings.Cut(enc, "/")
			key, err := url.PathUnescape(enc)
			if err != nil {
				t.Fatalf("%s: %v", href, err)
			}
			kind := r.kind
			if !strings.HasPrefix(r.prefix, "#/fleet/") {
				// a name, resolved as the dashboard resolves it: the exact-name lookup names one entity, read by its key
				if key, kind = demoResolveName(t, h, href, r.kind, key); key == "" {
					continue
				}
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/entities/"+kind+"?key="+url.QueryEscape(key), nil))
			if rec.Code != http.StatusOK {
				t.Errorf("%s: %s %q answers %d: %s", href, kind, key, rec.Code, rec.Body.String())
			}
			resolved++
		}
	}
	if resolved < len(publishedBefore514S3) {
		t.Fatalf("resolved %d entity hrefs of %d collected; the collector lost them", resolved, len(hrefs))
	}
}

// demoResolveName looks a name up as the dashboard's pages do (fleet-entities name=, then matchName: the key, else
// the label, else an inferred workload's last key step) and returns the key and kind of the one entity it names. An
// offering no declared entity names is looked up among the inferred offerings, and its page reads the contributed
// service it was read as. Several entities, or none, fail the href.
func demoResolveName(t *testing.T, h http.Handler, href, kind, name string) (string, string) {
	t.Helper()
	type ref struct {
		Key              string `json:"key"`
		Label            string `json:"label"`
		InferredOffering *struct {
			Offering string `json:"offering"`
		} `json:"inferredOffering"`
	}
	list := func(query string) []ref {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/entities?"+query, nil))
		var l struct {
			Entities []ref `json:"entities"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &l) != nil {
			t.Errorf("%s: fleet-entities %s answers %d: %s", href, query, rec.Code, rec.Body.String())
		}
		return l.Entities
	}
	all := list("kinds=" + kind + "&name=" + url.QueryEscape(name))
	var hits []ref
	for _, match := range []func(ref) bool{
		func(e ref) bool { return e.Key == name },
		func(e ref) bool { return e.Label == name },
		func(e ref) bool {
			k, err := url.PathUnescape(e.Key)
			return err == nil && k[strings.LastIndex(k, "/")+1:] == name
		},
	} {
		if hits = slices.DeleteFunc(slices.Clone(all), func(e ref) bool { return !match(e) }); len(hits) > 0 {
			break
		}
	}
	if len(hits) == 0 && kind == "offering" {
		for _, e := range list("kinds=offering&declaration=inferred&limit=200") {
			if e.InferredOffering != nil && e.InferredOffering.Offering == name {
				hits = append(hits, e)
			}
		}
		if len(hits) == 1 {
			return hits[0].Key, "service"
		}
	}
	if len(hits) != 1 {
		t.Errorf("%s: %d %s entities are named %q", href, len(hits), kind, name)
		return "", ""
	}
	return hits[0].Key, kind
}

// TestDemoClusterListMatchesSources: the join list's approved members are the
// fleet's member clusters by name, each read through a source signed by its
// member key; the pending cluster has no source and no target; the hub's
// targets carry the hub; members add no limitation and the pending cluster
// adds only CLUSTERS_UNREAD.
func TestDemoClusterListMatchesSources(t *testing.T) {
	snap := demoFleet(t)
	clusters := map[string]string{}
	for _, c := range snap.Clusters {
		clusters[c.ID] = c.Name
	}
	checkDemoJoinList(t, demoClusterJoins(), clusters)
	checkDemoMembersInFleet(t, snap)
	// Pinned from feat/452-adoption-w1, before any source reported a cluster,
	// plus the pending ap-dev counted as an unread cluster (514-S7); the
	// catalog mismatch is newsletter-service's immutable record
	// (TestDemoNewsletterCatalogMismatch). No service has two owners (R13-08).
	want := []string{"CLUSTERS_UNREAD " + delivery.UnreadClustersSourceID, "EXTERNAL_CATALOG_MISMATCH local", "SOURCE_PARTIAL registry-mirror", "SOURCE_PARTIAL registry-mirror"}
	var got []string
	for _, lim := range snap.Limitations {
		got = append(got, lim.Code+" "+lim.Source)
	}
	if !slices.Equal(got, want) {
		t.Errorf("limitations changed:\n got %v\nwant %v", got, want)
	}
}

// checkDemoJoinList: the hub is production, eu-prod and us-west are approved
// and in the fleet by those names, ap-dev is pending, hosts dev and is not.
func checkDemoJoinList(t *testing.T, l delivery.ClusterJoinList, clusters map[string]string) {
	t.Helper()
	if l.Hub.UID != demoClusterID || clusters[demoClusterID] != demoHubName || !l.CanApprove || l.Completeness != fleet.CompletenessComplete {
		t.Errorf("hub = %+v, clusters = %v", l.Hub, clusters)
	}
	states := map[delivery.JoinState][]string{}
	for _, c := range l.Clusters {
		states[c.State] = append(states[c.State], c.Name)
		checkDemoJoinRow(t, c, clusters)
	}
	if !slices.Equal(states[delivery.JoinApproved], []string{"eu-prod", "us-west"}) || !slices.Equal(states[delivery.JoinPending], []string{"ap-dev"}) {
		t.Errorf("states = %v", states)
	}
}

// checkDemoJoinRow: an approved row names its fleet cluster, approver and
// record; a pending one is not in the fleet, says why and hosts dev; each
// carries its key.
func checkDemoJoinRow(t *testing.T, c delivery.ClusterJoinState, clusters map[string]string) {
	t.Helper()
	_, inFleet := clusters[c.UID]
	approved := c.State == delivery.JoinApproved
	if approved && (clusters[c.UID] != c.Name || c.Approver != demoApprover || c.Record == "") {
		t.Errorf("approved %s: fleet names it %q; %+v", c.Name, clusters[c.UID], c)
	}
	if !approved && (inFleet || c.Reason == "" || len(c.Environments) != 1 || c.Environments[0].Name != "dev") {
		t.Errorf("pending %s: in the fleet %v; %+v", c.Name, inFleet, c)
	}
	if len(c.KeyID) != 64 || c.PublicKey == "" {
		t.Errorf("%s: key %q", c.Name, c.KeyID)
	}
}

// checkDemoMembersInFleet: each member source is signed by its member key,
// hub targets carry the hub and member targets sit in namespaces the hub
// never uses (each member prefixes its own: eu- and us-).
func checkDemoMembersInFleet(t *testing.T, snap *fleet.FleetSnapshot) {
	t.Helper()
	for _, st := range snap.Sources {
		if st.Kind == fleet.SourceKindTargetSnapshot && (st.Cluster == nil || st.Signer != "member:"+st.Cluster.Name) {
			t.Errorf("member source %s: signer %q cluster %+v", st.ID, st.Signer, st.Cluster)
		}
	}
	hub := map[string]bool{}
	for _, tg := range snap.Targets {
		if tg.Cluster == demoClusterID {
			hub[tg.Scope] = true
		}
	}
	for _, tg := range snap.Targets {
		if tg.Cluster == demoClusterID && (tg.ClusterName != demoHubName || tg.ClusterNameSource != fleet.ClusterNameFromContext) {
			t.Errorf("%s: name %q source %q, want the hub", tg.Key, tg.ClusterName, tg.ClusterNameSource)
		}
		if tg.Cluster != demoClusterID && hub[tg.Scope] {
			t.Errorf("%s: a member target in a namespace the hub uses", tg.Key)
		}
	}
}

// TestDemoCandidatesMatchByUID: the demo hub's four candidates are read
// through MatchCandidates: eu-prod's Argo CD Secret states eu-prod's UID and
// matches it, adding prod to its inventory environments with the label named
// and leaving what eu-prod signed alone; staging-west states no UID, nor does
// ap-dev's Secret, which stays unmatched beside the pending member of that
// name (only a UID matches), and ap-dev-pool, a Cluster API cluster, neither;
// nothing else gains one.
func TestDemoCandidatesMatchByUID(t *testing.T) {
	l := demoClusterJoins()
	var got []string
	for _, c := range l.Candidates {
		got = append(got, c.Source+" "+c.Name+" "+c.Match)
	}
	want := []string{"argocd eu-prod matched", "argocd ap-dev unmatched", "argocd staging-west unmatched", "capi ap-dev-pool unmatched"}
	if !slices.Equal(got, want) || l.CandidatesCompleteness != fleet.CompletenessComplete || len(l.Limitations) != 0 {
		t.Fatalf("candidates = %v (%s, %v), want %v", got, l.CandidatesCompleteness, l.Limitations, want)
	}
	if m := l.Candidates[0].Member; m == nil || m.Name != "eu-prod" || l.Candidates[2].Reason != "the candidate states no cluster UID" {
		t.Errorf("eu-prod member = %+v, staging-west reason %q", m, l.Candidates[2].Reason)
	}
	for _, c := range l.Clusters {
		signed := delivery.AdvertisedEnvironments(nil, c.Name, c.NameSource)
		if !slices.Equal(c.Environments, signed) {
			t.Errorf("%s: environments %v, want what it signed %v", c.Name, c.Environments, signed)
		}
		var inv []delivery.InventoryEnvironment
		if c.Name == "eu-prod" {
			inv = []delivery.InventoryEnvironment{{Name: "prod", Source: "label env=prod on Argo CD cluster Secret argocd/eu-prod", Candidate: "argocd:argocd/eu-prod"}}
		}
		if !slices.Equal(c.InventoryEnvironments, inv) {
			t.Errorf("%s: inventory environments %+v, want %+v", c.Name, c.InventoryEnvironments, inv)
		}
	}
}

// TestDemoInstallDownload: the dashboard's download hands out the Argo CD
// ApplicationSet with the demo registry and no hub URL, warning that
// eu-prod already runs Pacto; Flux has no candidate in the demo and says so.
func TestDemoInstallDownload(t *testing.T) {
	h := demoHandler(dashboard.Options{ClusterJoins: func(context.Context) (delivery.ClusterJoinList, error) { return demoClusterJoins(), nil },
		ClusterInstall: demoClusterInstall})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/clusters/install?from=argocd", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Disposition") != `attachment; filename="pacto-members-argocd.yaml"` {
		t.Fatalf("argocd: %d %v %s", rec.Code, rec.Header(), body)
	}
	for _, s := range []string{"# warning: Argo CD cluster Secret argocd/eu-prod", "kind: ApplicationSet\n", "registry: demo.pacto.local\n", "targetRevision: " + demoChartVersion} {
		if !strings.Contains(body, s) {
			t.Errorf("argocd install lacks %q:\n%s", s, body)
		}
	}
	if strings.Contains(body, "hub:") {
		t.Errorf("argocd install sets a hub URL:\n%s", body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/clusters/install?from=flux", nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("flux: %d %s", rec.Code, rec.Body.String())
	}
}

// demoEUProdID is the uid of the demo's eu-prod member.
const demoEUProdID = "9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34"

// TestDemoMemberConsumerBlocksBreaking: api-gateway also runs in eu-prod,
// and its range refuses payments-service 2.0.1, so the change is blocked and
// the consumer names eu-prod among the clusters it runs in.
func TestDemoMemberConsumerBlocksBreaking(t *testing.T) {
	snap := demoFleet(t)
	oldC, oldFS := readBundle(t, filepath.Join("bundles", "payments-service", "v1.2.1"))
	newC, newFS := readBundle(t, filepath.Join("bundles", "payments-service", "v2.0.1"))
	res := impact.Analyze(context.Background(), oldC, newC, oldFS, newFS, snap, impact.Options{})
	if res.Classification != "BREAKING" || res.Gate != impact.GateBlocked {
		t.Fatalf("classification %s gate %s: %s", res.Classification, res.Gate, res.GateReason)
	}
	i := slices.IndexFunc(res.Consumers, func(c impact.AffectedConsumer) bool { return c.Service == "api-gateway" })
	if i < 0 || res.Consumers[i].CompatibilityVerdict != impact.CompatibilityIncompatible || !slices.Contains(res.Consumers[i].Clusters, demoEUProdID) {
		t.Fatalf("api-gateway consumer %+v", res.Consumers)
	}
	if res.UnreadClusters != 1 {
		t.Errorf("unread clusters %d, want ap-dev", res.UnreadClusters)
	}
}

// TestDemoUnreadClusterCountsApDev: the pending ap-dev is counted for gates
// and never listed as a source.
func TestDemoUnreadClusterCountsApDev(t *testing.T) {
	snap := demoFleet(t)
	if snap.UnreadClusters != 1 {
		t.Errorf("unread clusters %d, want 1", snap.UnreadClusters)
	}
	// 19 (the catalog registry among them, source_catalog.go), the organization (source_org.go), pr-482's produced member (source_environments.go), two cost
	// sources, two child installations (labs did not answer), acme/billing's CODEOWNERS (source_backstage.go) and the five readers eu-prod
	// answers through its live channel (demoMemberLiveSources), plus the refunds story's four cluster and trace sources.
	if len(snap.Sources) != 35 {
		t.Errorf("sources %d, want 35: the carrier is never listed", len(snap.Sources))
	}
}

// TestDemoShowcaseRunsAnExactRevision: the Showcase's main production target
// records the digest of the contract it runs, so the fleet links it exactly;
// every other target of it stays matched by tag (the service page's "exact
// digest match" against "matched by tag or version").
func TestDemoShowcaseRunsAnExactRevision(t *testing.T) {
	exact, inferred := 0, 0
	for _, tr := range demoFleet(t).Targets {
		if tr.Name != orgShowcase {
			continue
		}
		switch tr.RevisionMatch {
		case "exact":
			exact++
		case "inferred":
			inferred++
		}
	}
	if exact != 1 || inferred == 0 {
		t.Fatalf("Showcase targets: %d exact, %d inferred; want 1 exact and the rest inferred", exact, inferred)
	}
}
