package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/spf13/viper"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/wrapgen"
)

const wrapOfferingRef = "oci://reg/offerings/web:0.1.0@sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"

// wrapRegistry is cliRegistry whose payments runs one wrapped Helm release,
// web, drafted from a release running two replicas.
type wrapRegistry struct {
	cliRegistry
	offering *contract.Bundle
}

func (r wrapRegistry) Pull(_ context.Context, ref string) (*contract.Bundle, error) {
	switch {
	case strings.Contains(ref, "offerings/web"):
		return r.offering, nil
	case strings.Contains(ref, "pactos/payments"):
		c, err := contract.Parse(strings.NewReader(`pactoVersion: "2.5"
service: {name: payments, version: 1.0.0, owner: {team: team-payments}}
configurations:
  - {name: web, ref: "` + wrapOfferingRef + `", required: true, values: {class: web-wrap}}
`))
		return &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, err
	}
	return nil, errors.New("no such artifact " + ref)
}

// webOffering is the draft of the release web: replicaCount a choice
// defaulting to the two it runs.
func webOffering(t *testing.T) *contract.Bundle {
	t.Helper()
	d, findings := wrapgen.Generate(wrapgen.Source{Kind: wrapgen.KindHelm, Name: "web", Namespace: "prod", Chart: "web", ChartVersion: "1.2.3",
		Repository: "oci://reg/charts", Values: map[string]any{"replicaCount": float64(2)}}, []wrapgen.Choice{{Path: "replicaCount", Tier: "tunable"}})
	if len(findings) != 0 {
		t.Fatalf("draft: %+v", findings)
	}
	fsys := fstest.MapFS{}
	for k, v := range d.Files {
		fsys[k] = &fstest.MapFile{Data: v}
	}
	c, err := contract.Parse(strings.NewReader(string(d.Files["pacto.yaml"])))
	if err != nil {
		t.Fatal(err)
	}
	return &contract.Bundle{Contract: c, FS: fsys}
}

// wrapEvidence is an Evidence Server whose one report about web states wrap
// with the mismatches.
func wrapEvidence(t *testing.T, wrap string, mismatches ...string) *httptest.Server {
	t.Helper()
	now := time.Now().UTC()
	body := evidenceingest.TargetsResponse{SchemaVersion: evidenceingest.TargetsSchemaVersionExtensions, Targets: []evidenceingest.TargetDTO{},
		Health: evidenceingest.SourceHealth{Status: evidenceingest.HealthReady},
		Provisioning: []evidenceingest.ProvisioningDTO{{Subject: "s", Service: "payments", Domain: contract.OCIDomain("oci://reg/pactos/payments@" + cliC),
			ContractRef: "oci://reg/pactos/payments@" + cliC, Producer: "crossplane-adapter", Kind: "configuration", Name: "web", Provider: "web",
			ExternalRef: "Web prod/" + delivery.ResourceName("", "payments", "web", ""), Phase: string(evidence.PhaseReady),
			Outcome: string(evidence.Observed), EvidenceAt: now, AcceptedAt: now, Wrap: wrap, Mismatches: mismatches}}}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	srv := testutil.NewServer(t, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write(raw) }))
	return srv
}

// wrapDeps is deliveryDeps whose payments-prod last provisioned the revision
// it runs, which consumes web.
func wrapDeps(t *testing.T) deps {
	t.Helper()
	d := deliveryDeps("alice", nil)
	reg := wrapRegistry{offering: webOffering(t)}
	d.newDeliveryRegistry = func(...string) app.DeliveryRegistry { return reg }
	plain := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		ops := schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "operations"}
		_, _ = c.Resource(ops).Namespace("prod").Create(context.Background(), u("delivery.pacto.trianalab.io/v1", "Operation", "provisioned", map[string]any{
			"spec":   map[string]any{"type": delivery.TypeProvision, "stage": "payments-prod", "params": map[string]any{"to": "oci://reg/pactos/payments@" + cliC}},
			"status": map[string]any{"phase": string(delivery.PhaseConcluded), "outcome": string(delivery.Succeeded), "seq": int64(1)},
		}), metav1.CreateOptions{})
		return c, err
	}
	return d
}

// surfacePlans plans the provision of payments-prod through every client that
// plans one, each reading the reports of the Evidence Server at url: the CLI,
// the stdio and remote MCP servers and the dashboard.
func surfacePlans(t *testing.T, d deps, url string) map[string]delivery.PlanAnswer {
	t.Helper()
	return surfacePlansWith(t, d, url, nil)
}

// surfacePlansWith is surfacePlans whose dashboard reads the flags dash sets.
func surfacePlansWith(t *testing.T, d deps, url string, dash func(*viper.Viper)) map[string]delivery.PlanAnswer {
	t.Helper()
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeProvision}
	out := map[string]delivery.PlanAnswer{}
	raw, err := runDelivery(t, d, "json", "plan", "-n", "prod", "--stage", "payments-prod", "--type", "provision", "--evidence-url", url)
	expect(t, err == nil, "cli: %v", err)
	var cli delivery.PlanAnswer
	expect(t, json.Unmarshal([]byte(raw), &cli) == nil, "cli: %s", raw)
	out["cli"] = cli
	svc := app.NewService(nil, nil)
	mcp := newMCPCommand(svc, "v", d)
	mcp.SetContext(context.Background())
	expect(t, mcp.ParseFlags([]string{"--delivery", "--evidence-url", url}) == nil, "mcp flags")
	mode, err := buildDeliveryMode(mcp, svc, d, nil)
	expect(t, err == nil, "stdio mcp: %v", err)
	out["stdio mcp"], err = mode.API.Plan(context.Background(), req)
	expect(t, err == nil, "stdio mcp: %v", err)
	clients, err := remoteDeliveryClients(mcp, svc, d)
	expect(t, err == nil, "remote mcp: %v", err)
	dyn, _ := d.newDynamic()
	out["remote mcp"], err = mcpDelivery{Delivery: clients(dyn)}.Plan(context.Background(), req)
	expect(t, err == nil, "remote mcp: %v", err)
	v := viper.New()
	v.Set("evidence-source-url", url)
	if dash != nil {
		dash(v)
	}
	cluster := &rest.Config{Host: "https://k"}
	id, err := newDashboardIdentity(v, "127.0.0.1", cluster, homeEntries(cluster), d, nil)
	expect(t, err == nil, "dashboard: %v", err)
	id.newClient = func(*rest.Config) (dynamic.Interface, error) { return d.newDynamic() }
	api, err := id.delivery(httptest.NewRequest(http.MethodGet, "/", nil))
	expect(t, err == nil, "dashboard: %v", err)
	out["dashboard"], err = api.Plan(context.Background(), req)
	expect(t, err == nil, "dashboard: %v", err)
	out["dashboard mcp"], err = mcpDelivery{Delivery: deliveryClientsFor(id.trust, id.policyNS, "", nil, nil, id.provisioned, nil, nil, d)(dyn)}.Plan(context.Background(), req)
	expect(t, err == nil, "dashboard mcp: %v", err)
	return out
}

// samePlans fails unless every surface planned the one change set of want,
// with one intent digest, and returns the CLI's plan.
func samePlans(t *testing.T, plans map[string]delivery.PlanAnswer) delivery.PlanAnswer {
	t.Helper()
	want := plans["cli"]
	expect(t, want.Provision != nil && want.IntentDigest != "", "cli: %+v", want.Plan)
	for name, p := range plans {
		expect(t, p.Provision != nil && reflect.DeepEqual(p.Provision.Changes, want.Provision.Changes) && p.IntentDigest == want.IntentDigest,
			"%s planned %+v (%s), the CLI %+v (%s)", name, p.Provision, p.IntentDigest, want.Provision, want.IntentDigest)
	}
	return want
}

// targetVerdict is the provision target verdict of p.
func targetVerdict(p delivery.PlanAnswer) delivery.Verdict {
	for _, v := range p.Verdicts {
		if v.Gate == delivery.GateProvisionTarget {
			return v
		}
	}
	return delivery.Verdict{}
}

// TestWrapSwitchPlansAlikeEverywhere: with the adapter's reports read, every
// client plans the promoter's wrap switch: the same change set and digest
// for a wrap ready to manage, and the same hold, WrapValuesUnobservable, for
// a Helm release whose values cannot be read.
func TestWrapSwitchPlansAlikeEverywhere(t *testing.T) {
	d := wrapDeps(t)
	p := samePlans(t, surfacePlans(t, d, wrapEvidence(t, evidence.WrapReadyToManage).URL))
	expect(t, len(p.Provision.Changes) == 1 && p.Provision.Changes[0].Wrap == delivery.WrapManage, "ready: %+v", p.Provision)

	p = samePlans(t, surfacePlans(t, d, wrapEvidence(t, evidence.WrapValuesUnobservable).URL))
	v := targetVerdict(p)
	expect(t, len(p.Provision.Changes) == 1 && p.Provision.Changes[0].Wrap == delivery.WrapManage && p.Floor.Human &&
		v.Citation["code"] == string(refusal.WrapValuesUnobservable), "captured values: %+v %+v", p.Provision, v)

	p = samePlans(t, surfacePlans(t, d, wrapEvidence(t, evidence.WrapValuesUnobservable, "replicaCount").URL))
	v = targetVerdict(p)
	expect(t, len(p.Provision.Changes) == 0 && v.Citation["code"] == string(refusal.WrapValuesUnobservable) && strings.Contains(v.Message, "replicaCount"),
		"differs from the draft: %+v %+v", p.Provision, v)
}

// TestDeliveryPlanReadsTheOperatorsEvidenceServer: with no --evidence-url a
// plan reads the Evidence Server $PACTO_EVIDENCE_SOURCE_URL names, the one
// the operator wires; with neither it reads none.
func TestDeliveryPlanReadsTheOperatorsEvidenceServer(t *testing.T) {
	expect(t, provisionedFrom() == nil, "no Evidence Server, yet reports are read")
	t.Setenv(evidenceSourceEnv, wrapEvidence(t, evidence.WrapReadyToManage).URL)
	raws, why := provisionedFrom()(context.Background())
	expect(t, len(raws) == 1 && why == "", "env: %+v %q", raws, why)
}
