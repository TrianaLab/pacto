package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/fleet"

	"github.com/spf13/cobra"
)

type downSource struct{ id string }

func (s downSource) ID() string   { return s.id }
func (s downSource) Kind() string { return fleet.SourceKindKubernetes }
func (s downSource) Collect(context.Context) (*fleet.Collection, error) {
	return nil, errors.New("connection refused")
}

func providersQuery(t *testing.T, sources ...fleet.Source) *fleet.Query {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, sources...)
	expect(t, err == nil, "build: %v", err)
	return fleet.NewQuery(snap)
}

func clusterSource(id, cluster string, rows ...fleet.Provider) fleet.Source {
	return fleet.NewMemorySource(id, fleet.SourceKindKubernetes, &fleet.Collection{Cluster: &fleet.Cluster{ID: "uid-" + cluster, Name: cluster}, Providers: rows})
}

func crdProvider() fleet.Provider {
	return fleet.Provider{ID: fleet.ProviderPactoCRD, Name: "Pacto CRD", Evidence: "served (pacto.trianalab.io/v1)", UsedFor: []string{fleet.UseDeclaredTargets}}
}

func workloadsProvider() fleet.Provider {
	return fleet.Provider{ID: fleet.ProviderKubernetesWorkloads, Name: "Kubernetes workloads", UsedFor: []string{fleet.UseInferredServices},
		Counts:          []fleet.ProviderCount{{Kind: "Deployment", Namespace: "shop", N: 412}, {Kind: "CronJob", Namespace: "shop", N: 31}},
		UnreadableKinds: []string{"DaemonSet"}, Status: fleet.SourcePartial,
		Limitations: []fleet.Limitation{{Code: "WORKLOAD_LIST_FAILED", Message: "DaemonSets are forbidden"}}}
}

func providersText(t *testing.T, res *fleet.ProvidersResult) (string, string) {
	t.Helper()
	cmd := &cobra.Command{}
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	expect(t, printFleetProviders(cmd, res, "text") == nil, "print")
	return out.String(), errOut.String()
}

func TestFleetProvidersText(t *testing.T) {
	out, _ := providersText(t, providersQuery(t, clusterSource("k8s", "prod", crdProvider(), workloadsProvider())).Providers())
	for _, want := range []string{
		"PROVIDER", "EVIDENCE", "USED FOR",
		"Pacto CRD", "served (pacto.trianalab.io/v1)", "declared targets",
		"Kubernetes workloads", "412 Deployments, DaemonSets unreadable, 31 CronJobs", "inferred services (partial: DaemonSets are forbidden)",
	} {
		expect(t, strings.Contains(out, want), "providers text lacks %q:\n%s", want, out)
	}
	expect(t, !strings.Contains(out, "CLUSTER") && !strings.Contains(out, "shop"), "one cluster prints no column and no namespace:\n%s", out)
	expect(t, !regexp.MustCompile(`\((partial|stale|unavailable): ?\)`).MatchString(out), "an empty reason:\n%s", out)
	// A restricted view may drop a row's reason: the status still prints.
	expect(t, providerUsedFor(fleet.Provider{UsedFor: []string{"a-b"}, Status: fleet.SourceStale}) == "a b (stale)", "status alone")
	// The bound says it cut the list.
	cut, _ := providersText(t, &fleet.ProvidersResult{Total: 300, Truncated: true, Providers: []fleet.Provider{crdProvider()}})
	expect(t, strings.Contains(cut, "... 1 of 300 rows shown"), "truncated:\n%s", cut)
}

func TestFleetProvidersJSON(t *testing.T) {
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	expect(t, printFleetProviders(cmd, providersQuery(t, clusterSource("k8s", "prod", crdProvider())).Providers(), "json") == nil, "print")
	var res struct {
		Meta struct {
			SchemaVersion string          `json:"schemaVersion"`
			SourceCounts  json.RawMessage `json:"sourceCounts"`
		} `json:"meta"`
		Providers []fleet.Provider `json:"providers"`
	}
	expect(t, json.Unmarshal(out.Bytes(), &res) == nil, "json: %s", out.String())
	expect(t, res.Meta.SchemaVersion == fleet.ProductSchemaVersion && len(res.Meta.SourceCounts) > 0 && len(res.Providers) == 1, "providers json: %s", out.String())
}

func TestFleetProvidersClusterColumnOnlyWithManyClusters(t *testing.T) {
	one, _ := providersText(t, providersQuery(t, clusterSource("k8s", "prod", crdProvider()), clusterSource("k8s-workloads", "prod", workloadsProvider())).Providers())
	expect(t, !strings.Contains(one, "CLUSTER"), "two sources in one cluster print no column:\n%s", one)
	two, _ := providersText(t, providersQuery(t, clusterSource("k8s-eu", "eu-prod", crdProvider()), clusterSource("k8s-us", "us-prod", crdProvider())).Providers())
	expect(t, regexp.MustCompile(`(?m)^CLUSTER +PROVIDER +EVIDENCE +USED FOR$`).MatchString(two) && strings.Contains(two, "eu-prod") && strings.Contains(two, "us-prod"), "two clusters:\n%s", two)
}

func TestFleetProvidersNoKubernetesSource(t *testing.T) {
	res := cliJSON(t, emptyFleetSource(t), "fleet", "providers")
	expect(t, strings.Contains(res, `"providers": []`) && strings.Contains(res, fleet.ProductSchemaVersion), "pacto fleet providers json: %s", res)
	out, _ := providersText(t, providersQuery(t, fleet.NewMemorySource("local", "local", &fleet.Collection{})).Providers())
	expect(t, strings.TrimSpace(out) == "No providers detected: this view reads no Kubernetes cluster (add --k8s)", "no k8s:\n%s", out)
}

func TestFleetProvidersUnavailableSourceNamed(t *testing.T) {
	out, stderr := providersText(t, providersQuery(t, downSource{"k8s-down"}, fleet.NewMemorySource("local", "local", &fleet.Collection{})).Providers())
	expect(t, strings.Contains(out, "k8s-down  not read (") && !strings.Contains(out, "PROVIDER") && !strings.Contains(out, "No providers detected"), "unread:\n%s", out)
	expect(t, !strings.Contains(out, "not installed"), "unreachable is never not installed:\n%s", out)
	expect(t, strings.Contains(stderr, "warning: answer is"), "the partial answer warns: %s", stderr)
}

// TestFleetProvidersParity: one query, read through the CLI, the dashboard
// route and pacto_fleet_status, carries the same rows.
func TestFleetProvidersParity(t *testing.T) {
	q := providersQuery(t, clusterSource("k8s", "prod", crdProvider(), workloadsProvider()))
	src := func(context.Context) (*fleet.Query, error) { return q, nil }
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	expect(t, printFleetProviders(cmd, q.Providers(), "json") == nil, "print")
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: src}})
	expect(t, err == nil, "server: %v", err)
	status, _ := callText(t, sessionOn(t, server), "pacto_fleet_attention", map[string]any{"by_category": true})
	route := routeBody(t, dashboard.NewServer(dashboard.Options{Fleet: src}).APIHandler(), context.Background(), "/api/fleet/providers")
	providers := func(what, body string) string {
		var v struct {
			Providers json.RawMessage `json:"providers"`
		}
		expect(t, json.Unmarshal([]byte(body), &v) == nil && len(v.Providers) > 2, "%s: %s", what, body)
		return string(v.Providers)
	}
	sameOnSurfaces(t, "providers", map[string]string{"cli": providers("cli", out.String()), "mcp": providers("mcp", status), "dashboard": providers("dashboard", route)})
}

// The CLI reads the Kubernetes facts from the answer, never from the bounded
// meta, and says how many unread sources it did not list.
func TestFleetProvidersNotReadBeyondBound(t *testing.T) {
	out, _ := providersText(t, &fleet.ProvidersResult{KubernetesSources: 3, NotReadTotal: 3, NotRead: []fleet.SourceState{{ID: "a", Status: fleet.SourceUnavailable}}})
	expect(t, strings.Contains(out, "a  not read") && strings.Contains(out, "... 2 more not read") && !strings.Contains(out, "No providers detected"), "not read:\n%s", out)
}

func TestFleetProvidersEgressDetectedRowCell(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	row := detect.ProviderRows(detect.Result{AsOf: at, Entries: []detect.Entry{detect.IstioEgress(true, nil)}}, "detected", at)[0]
	got := providerUsedFor(row)
	expect(t, got == "reads calls leaving the cluster; nothing is turned on", "the istio-egress cell prints the sentence alone: %s", got)
	managed := detect.ProviderRows(detect.Result{AsOf: at, Entries: []detect.Entry{{Kind: fleet.ProviderManagedResources, Completeness: detect.Complete}}}, "detected", at)[0]
	got = providerUsedFor(managed)
	expect(t, got == "reads managed cloud resources and the services that use them; nothing is turned on", "the managed-resources cell prints the sentence alone: %s", got)
}

func TestFleetProvidersListsEgressRows(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	kernel := fleet.Provider{ID: fleet.ProviderKernelEgress, Name: "Kernel egress", Evidence: "node agent on 3/4 nodes",
		UsedFor: []string{fleet.UseExternalEgress}, Status: fleet.SourcePartial, Scope: fleet.ScopeCluster,
		Limitations: []fleet.Limitation{{Code: fleet.LimitationExternalsUnreported, Message: "a node runs pods but has no node agent"}}}
	rows := append([]fleet.Provider{kernel}, detect.ProviderRows(detect.Result{AsOf: at, Entries: []detect.Entry{detect.IstioEgress(true, nil), detect.CiliumFQDN(false, nil)}}, "detected", at)...)
	res := providersQuery(t, clusterSource("k8s", "prod", rows...)).Providers()
	out, _ := providersText(t, res)
	for _, want := range []string{"Kernel egress", "node agent on 3/4 nodes", "external egress (partial: a node runs pods but has no node agent)",
		"ServiceEntry CRD present", "no CiliumNetworkPolicy CRD", "reads calls leaving the cluster; nothing is turned on"} {
		expect(t, strings.Contains(out, want), "providers text lacks %q:\n%s", want, out)
	}
	cmd := &cobra.Command{}
	var js bytes.Buffer
	cmd.SetOut(&js)
	expect(t, printFleetProviders(cmd, res, "json") == nil, "print json")
	var body struct {
		Providers []fleet.Provider `json:"providers"`
	}
	expect(t, json.Unmarshal(js.Bytes(), &body) == nil, "json: %s", js.String())
	ids := map[string]bool{}
	for _, p := range body.Providers {
		ids[p.ID] = true
	}
	expect(t, ids["kernel-egress"] && ids["istio-egress"] && ids["cilium-fqdn"], "providers json lacks an egress row: %s", js.String())
}

func TestProvisioningTextAppendsSuggestion(t *testing.T) {
	st := fleet.ProvisioningStatus{Phase: fleet.StatusUnknown, Reason: "no provider has reported provisioning for this use",
		Suggestion: "Crossplane detected in prod-eu: accept its inferred offerings"}
	want := "Unknown: no provider has reported provisioning for this use; Crossplane detected in prod-eu: accept its inferred offerings"
	expect(t, provisioningText(st) == want, "provisioning text = %q", provisioningText(st))
	st.Suggestion = ""
	expect(t, !strings.Contains(provisioningText(st), ";"), "no suggestion, no separator: %q", provisioningText(st))
}

func TestProvisioningTextNamesExpiry(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	st := fleet.ProvisioningStatus{Phase: "Failed", Source: "evidence", Verified: true, Reason: "issuer refused the order", ExpiresAt: &at}
	want := "Failed: issuer refused the order, expires 2026-12-01T10:00:00Z"
	expect(t, provisioningText(st) == want, "provisioning text = %q", provisioningText(st))
}

// TestFleetProvidersPrintsIDPRows: the Crossplane, Evidence and Recorder rows
// print through the one providers table, value then why, with no new shape.
func TestFleetProvidersPrintsIDPRows(t *testing.T) {
	at := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	rows := detect.ProviderRows(detect.Result{SchemaVersion: "1", AsOf: at, Entries: []detect.Entry{
		detect.Crossplane(detect.CrossplaneFacts{API: "v2", Version: "v2.1.0", Controller: detect.CrossplaneControllerFound}, true),
		detect.EvidencePiece("on", "zot.acme.internal serves OCI Referrers; the trust Secret holds 2 keys", nil, detect.Complete, ""),
		detect.RecorderPiece("no-signer"),
	}}, "detection", at)
	var out bytes.Buffer
	printProviderTable(&out, rows)
	want := "PROVIDER               EVIDENCE                                                                                                         USED FOR\n" +
		"Crossplane (inferred)  Crossplane v2.1.0 runs and serves apiextensions.crossplane.io/v2 (from Crossplane Deployment and API discovery)  provisioning engine; profile platform offers its XRDs once accepted\n" +
		"Evidence (inferred)    on: zot.acme.internal serves OCI Referrers; the trust Secret holds 2 keys (from operator evidence gate)          Evidence Server for provisioning reports (profile platform)\n" +
		"Recorder (inferred)    off: no signing method is set; set one of delivery.recorder.signing (from chart values)                          signed delivery records (profile platform)\n"
	expect(t, out.String() == want, "providers table:\n%s", out.String())
}
