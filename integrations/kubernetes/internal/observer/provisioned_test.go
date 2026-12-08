/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package observer

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/crossplaneadapter"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

const provDomain = "reg.test/acme"

var provNow = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func provDigest(name, version string) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(provDomain+"/"+name+":"+version)))
}

// routeOffering is the http-route offering: it gives the workload no keys.
func routeOffering() *contract.Contract {
	return &contract.Contract{PactoVersion: "2.4",
		Service:        contract.Service{Name: "http-route", Version: "1.0.0", Offering: "http-route"},
		Configurations: []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}}
}

// payments requires route, backed by the http-route offering, and binds nothing for it.
func payments(version string) *contract.Contract {
	return &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "payments", Version: version},
		Configurations: []contract.Configuration{{Name: "route", Required: true,
			Ref: "oci://" + provDomain + "/http-route@" + provDigest("http-route", "1.0.0")}}}
}

// routeReport is a fresh signed report about payments 0.9.0's route in pr-482.
func routeReport(mods ...func(*fleet.RawProvisioning)) fleet.RawProvisioning {
	at := provNow.Add(-time.Minute)
	r := fleet.RawProvisioning{Service: "payments", Domain: provDomain, Digest: provDigest("payments", "0.9.0"),
		Kind: "configuration", Name: "route", Environment: "pr-482", Provider: "http-route",
		ExternalRef: "Route/pr-482/payments-route", Phase: "Ready", Outcome: "Observed", Producer: "crossplane-adapter",
		ProducerKeyID: "k1", ObservedAt: at, AcceptedAt: &at, Verified: true}
	for _, m := range mods {
		m(&r)
	}
	return r
}

func reads(raws []fleet.RawProvisioning, why string) func(context.Context) ([]fleet.RawProvisioning, string) {
	return func(context.Context) ([]fleet.RawProvisioning, string) { return raws, why }
}

// provInput is the observer's input for payments 0.9.0 in pr-482 reading raws.
func provInput(raws []fleet.RawProvisioning, why string) CollectInput {
	digest := provDigest("payments", "0.9.0")
	return CollectInput{Namespace: "pr-482", Contract: payments("0.9.0"), BundleFS: fstest.MapFS{},
		ContractRef: "oci://" + provDomain + "/payments@" + digest, BundleDigest: digest,
		ConfigRefs: validation.ConfigRefs{"route": {Name: "route", Provider: routeOffering()}}, Environment: "pr-482",
		Provisioned: reads(raws, why), Now: provNow}
}

// operatorStatus is what the operator writes as contractStatus for in, and the finding message on route.
func operatorStatus(t *testing.T, in CollectInput) (string, string) {
	t.Helper()
	set, _, err := New(fake.NewClientBuilder().Build()).Collect(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	findings, cov := validation.Evaluate(*in.Contract, set)
	msg := ""
	for _, f := range findings {
		if f.Subject.Name == "route" {
			msg = f.Message
		}
	}
	return validation.DeriveStatus(findings, cov), msg
}

// fleetState is what the dashboard, the CLI and MCP show of payments' route use in env, read
// from the whole fleet: Ready reads Compliant, Failed or Deleting NonCompliant, anything else Unknown.
func fleetState(t *testing.T, raws []fleet.RawProvisioning, env string) string {
	t.Helper()
	offering := routeOffering()
	rev := func(c *contract.Contract) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: provDomain,
			RequestedRef: "oci://" + provDomain + "/" + c.Service.Name + ":" + c.Service.Version,
			Digest:       provDigest(c.Service.Name, c.Service.Version)}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return provNow }},
		fleet.NewMemorySource("oci", "oci",
			&fleet.Collection{Revisions: []fleet.RawRevision{rev(offering), rev(payments("0.9.0"))}}),
		fleet.NewMemorySource("evidence", fleet.SourceKindEvidenceHTTP, &fleet.Collection{Provisioning: raws}))
	if err != nil {
		t.Fatal(err)
	}
	d, err := fleet.NewQuery(snap).EntityDetail(fleet.KindOffering, "http-route")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range d.Offering.Consumers.Items {
		for _, st := range u.Provisioning {
			if u.Consumer.Label == "payments" && st.Environment == env {
				switch st.Phase {
				case "Ready":
					return "Compliant"
				case "Failed", "Deleting":
					return "NonCompliant"
				}
			}
		}
	}
	return "Unknown"
}

// The same configuration reads the same state on every surface that reports it: the fleet the dashboard,
// the CLI and MCP read, the contractStatus the operator writes and the verify gate the promoter runs.
func TestProvisionedConfigurationParity(t *testing.T) {
	failed := func(r *fleet.RawProvisioning) { r.Phase, r.Reason = "Failed", "no Gateway accepts the listener" }
	phase := func(p string) []fleet.RawProvisioning {
		return []fleet.RawProvisioning{routeReport(func(r *fleet.RawProvisioning) { r.Phase = p })}
	}
	cases := []struct {
		name string
		raws []fleet.RawProvisioning
		want string
		gate delivery.Result
		msg  string
	}{
		{"Ready is Compliant", []fleet.RawProvisioning{routeReport()}, "Compliant", delivery.Pass, ""},
		{"Failed is NonCompliant with the reason", []fleet.RawProvisioning{routeReport(failed)}, "NonCompliant",
			delivery.Fail,
			`required configuration "route" is not provisioned: its provider reports Failed: no Gateway accepts the listener`},
		{"Deleting is NonCompliant", phase("Deleting"), "NonCompliant", delivery.Fail, "its provider reports Deleting"},
		{"no report stays Unknown", nil, "Unknown", delivery.Unknown, "no provider has reported provisioning for this use"},
		{"another revision's report does not count", []fleet.RawProvisioning{routeReport(func(r *fleet.RawProvisioning) {
			r.Digest = provDigest("payments", "0.8.0")
		})}, "Unknown", delivery.Unknown, "has no report yet"},
		{"another environment's report does not count", []fleet.RawProvisioning{routeReport(func(r *fleet.RawProvisioning) {
			r.Environment = "staging"
		})}, "Unknown", delivery.Unknown, "no provider has reported"},
		{"a resource still provisioning is Unknown", phase("Provisioning"), "Unknown", delivery.Unknown,
			"its provider reports Provisioning"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := provInput(tc.raws, "")
			status, msg := operatorStatus(t, in)
			if fleet := fleetState(t, tc.raws, "pr-482"); status != tc.want || fleet != tc.want {
				t.Errorf("operator %s, fleet %s, want %s", status, fleet, tc.want)
			}
			if !strings.Contains(msg, tc.msg) {
				t.Errorf("finding %q, want it to contain %q", msg, tc.msg)
			}
			var p delivery.PactoView
			p.Metadata.Namespace, p.Metadata.Name = "pr-482", "payments"
			p.Status.ContractStatus = status
			p.Status.EvaluatedRevision = &delivery.EvaluatedView{ContractDigest: in.BundleDigest}
			v := delivery.ContractVerdict(delivery.ContractCheck{ContractRef: in.ContractRef, Applied: true,
				Pactos: []delivery.PactoView{p}})
			if v.Result != tc.gate {
				t.Errorf("verify gate %s (%s), want %s", v.Result, v.Message, tc.gate)
			}
		})
	}
}

// Reports read in part leave a configuration none speaks for a failed collection, with why (bounded), and
// keep one a report speaks for.
func TestProvisionedReadInPart(t *testing.T) {
	why := "the Evidence Server http://evidence could not be read (" + strings.Repeat("é", 200) + ")"
	dim := func(in CollectInput) []evidence.Observation {
		obs, _ := New(fake.NewClientBuilder().Build()).observeConfigurationsDim(context.Background(), in,
			evidence.Provenance{}, provNow)
		return obs
	}
	obs := dim(provInput(nil, why))
	if len(obs) != 1 || obs[0].Outcome != evidence.Failed || obs[0].Kind != evidence.ResourceProvisioned ||
		len(obs[0].Detail) > evidence.MaxObservationDetail || !strings.HasPrefix(obs[0].Detail, "the Evidence Server") {
		t.Fatalf("observations = %+v", obs)
	}
	obs = dim(provInput([]fleet.RawProvisioning{routeReport()}, "partial"))
	if len(obs) != 1 || obs[0].Outcome != evidence.Observed {
		t.Fatalf("observations = %+v", obs)
	}
	obs = dim(provInput(nil, "short"))
	if len(obs) != 1 || obs[0].Detail != "short" {
		t.Fatalf("observations = %+v", obs)
	}
}

// Without a reader, or for a configuration whose ref did not resolve, the configuration stays Unsupported.
func TestProvisionedNeedsReaderAndResolvedRef(t *testing.T) {
	for name, in := range map[string]CollectInput{
		"no reader":      func() CollectInput { in := provInput(nil, ""); in.Provisioned = nil; return in }(),
		"unresolved ref": func() CollectInput { in := provInput(nil, ""); in.ConfigRefs = nil; return in }(),
	} {
		obs, _ := New(fake.NewClientBuilder().Build()).observeConfigurationsDim(context.Background(), in,
			evidence.Provenance{}, provNow)
		if len(obs) != 1 || obs[0].Kind != evidence.ConfigurationPresent || obs[0].Outcome != evidence.Unsupported {
			t.Errorf("%s: observations = %+v", name, obs)
		}
	}
}

// A workload with no environment label whose Stages deliver to several environments reads Unknown, with the
// reason naming them: no report, whatever its environment, counts.
func TestProvisionedUnknownEnvironmentReadsUnknown(t *testing.T) {
	why := "the environment of Pacto payments is unknown: Stages a (pr-482), b (qa) of payments in pr-482 " +
		"deliver to several environments; label it " + fleet.TargetEnvironmentLabel
	in := provInput([]fleet.RawProvisioning{routeReport()}, why)
	in.Environment, in.Provisioned = "", func(context.Context) ([]fleet.RawProvisioning, string) { return nil, why }
	status, msg := operatorStatus(t, in)
	if status != "Unknown" || !strings.Contains(msg, "Stages a (pr-482), b (qa)") {
		t.Fatalf("status %s, finding %q", status, msg)
	}
}

// A new revision whose route asks for exactly what the earlier one asked for raises no provision, so no
// report about it ever comes: the earlier revision's signed Ready report covers it, and its promote
// verifies. A changed request, another resource namespace or an earlier revision Pacto cannot read leaves
// it Unknown, and the promote held.
func TestProvisionedUnchangedRequestVerifies(t *testing.T) {
	earlier := func(r *fleet.RawProvisioning) {
		r.Digest, r.ExternalRef = provDigest("payments", "0.8.0"), "XRoute pr-482/payments-route-pr-482"
	}
	read := func(c *contract.Contract) func(context.Context, string) *contract.Bundle {
		return func(_ context.Context, d string) *contract.Bundle {
			if d != provDigest("payments", "0.8.0") {
				return nil
			}
			return &contract.Bundle{Contract: c, FS: fstest.MapFS{}}
		}
	}
	resized := payments("0.8.0")
	resized.Configurations[0].Values = map[string]any{"hostname": "old.example"}
	cases := []struct {
		name    string
		report  fleet.RawProvisioning
		earlier func(context.Context, string) *contract.Bundle
		want    string
		gate    delivery.Result
		msg     string
	}{
		{"unchanged request verifies", routeReport(earlier), read(payments("0.8.0")), "Compliant", delivery.Pass, ""},
		{"a changed request stays Unknown", routeReport(earlier), read(resized), "Unknown", delivery.Unknown,
			"last report is for 0.8.0; 0.9.0 has no report yet"},
		{"another namespace's resource stays Unknown", routeReport(earlier, func(r *fleet.RawProvisioning) {
			r.ExternalRef = "XRoute other/payments-route-pr-482"
		}), read(payments("0.8.0")), "Unknown", delivery.Unknown, "last report is for 0.8.0"},
		{"an unsigned report stays Unknown", routeReport(earlier, func(r *fleet.RawProvisioning) { r.Verified, r.AcceptedAt = false, nil }),
			read(payments("0.8.0")), "Unknown", delivery.Unknown, "has no report yet"},
		{"an unreadable earlier revision stays Unknown", routeReport(earlier), nil, "Unknown", delivery.Unknown,
			"last report is for " + provDigest("payments", "0.8.0")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := provInput([]fleet.RawProvisioning{tc.report}, "")
			in.EarlierRevision, in.PublishedContract = tc.earlier, in.Contract
			status, msg := operatorStatus(t, in)
			if status != tc.want || !strings.Contains(msg, tc.msg) {
				t.Fatalf("operator %s %q, want %s %q", status, msg, tc.want, tc.msg)
			}
			var p delivery.PactoView
			p.Metadata.Namespace, p.Metadata.Name = "pr-482", "payments"
			p.Status.ContractStatus = status
			p.Status.EvaluatedRevision = &delivery.EvaluatedView{ContractDigest: in.BundleDigest}
			v := delivery.ContractVerdict(delivery.ContractCheck{ContractRef: in.ContractRef, Applied: true,
				Pactos: []delivery.PactoView{p}})
			if v.Result != tc.gate {
				t.Errorf("verify gate %s (%s), want %s", v.Result, v.Message, tc.gate)
			}
		})
	}
}

// A resource deleted outside Pacto, which the adapter reports Deleting with crossplaneadapter.GoneReason over
// its last Ready report, never reads Ready on any surface: its configuration is NonCompliant with the reason
// when the report is about the current revision, and Unknown when it is about an earlier revision whose
// Ready report the current one carried, so the promote is held either way.
func TestProvisionedGoneResourceIsNeverReady(t *testing.T) {
	goneAt := provNow.Add(-30 * time.Second)
	deleted := func(r *fleet.RawProvisioning) {
		r.Phase, r.Reason, r.ObservedAt, r.AcceptedAt = "Deleting", crossplaneadapter.GoneReason, goneAt, &goneAt
	}
	earlier := func(r *fleet.RawProvisioning) {
		r.Digest, r.ExternalRef = provDigest("payments", "0.8.0"), "XRoute pr-482/payments-route-pr-482"
	}
	cases := []struct {
		name  string
		raws  []fleet.RawProvisioning
		carry bool
		want  string
		gate  delivery.Result
		msg   string
	}{
		{"about the current revision", []fleet.RawProvisioning{routeReport(), routeReport(deleted)}, false,
			"NonCompliant", delivery.Fail, "its provider reports Deleting: " + crossplaneadapter.GoneReason},
		{"about the earlier revision carried", []fleet.RawProvisioning{routeReport(earlier), routeReport(earlier, deleted)}, true,
			"Unknown", delivery.Unknown, "last report is for 0.8.0; 0.9.0 has no report yet"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := provInput(tc.raws, "")
			if tc.carry {
				in.PublishedContract = in.Contract
				in.EarlierRevision = func(context.Context, string) *contract.Bundle {
					return &contract.Bundle{Contract: payments("0.8.0"), FS: fstest.MapFS{}}
				}
			} else if fleet := fleetState(t, tc.raws, "pr-482"); fleet != tc.want {
				t.Errorf("fleet %s, want %s", fleet, tc.want)
			}
			status, msg := operatorStatus(t, in)
			if status != tc.want || !strings.Contains(msg, tc.msg) {
				t.Fatalf("operator %s %q, want %s %q", status, msg, tc.want, tc.msg)
			}
			var p delivery.PactoView
			p.Metadata.Namespace, p.Metadata.Name = "pr-482", "payments"
			p.Status.ContractStatus = status
			p.Status.EvaluatedRevision = &delivery.EvaluatedView{ContractDigest: in.BundleDigest}
			if v := delivery.ContractVerdict(delivery.ContractCheck{ContractRef: in.ContractRef, Applied: true,
				Pactos: []delivery.PactoView{p}}); v.Result != tc.gate {
				t.Errorf("verify gate %s (%s), want %s", v.Result, v.Message, tc.gate)
			}
		})
	}
}

// The request compared is the one the provision plan compares, the published contract's: spec.overrides
// never reach a provision, so an override that makes the request read like the earlier one covers nothing,
// and one on an unchanged request still verifies. A ref whose provider is an interface, wherever it sits, or
// an operator that hands the observer no published contract, covers nothing either.
func TestProvisionedCarryReadsThePublishedRequest(t *testing.T) {
	report := routeReport(func(r *fleet.RawProvisioning) {
		r.Digest, r.ExternalRef = provDigest("payments", "0.8.0"), "XRoute pr-482/payments-route-pr-482"
	})
	host := func(h string) *contract.Contract {
		c := payments("0.9.0")
		c.Configurations[0].Values = map[string]any{"hostname": h}
		return c
	}
	earlier := host("old.example")
	earlier.Service.Version = "0.8.0"
	iface := &contract.Contract{Service: contract.Service{Name: "http-route", Version: "1.0.0"}, Interface: &contract.CanonicalInterface{}}
	cases := []struct {
		name                 string
		effective, published *contract.Contract
		provider             *contract.Contract
		want                 string
	}{
		{"an override that reads like the earlier request", host("old.example"), host("new.example"), routeOffering(), "Unknown"},
		{"an override on an unchanged request", host("new.example"), host("old.example"), routeOffering(), "Compliant"},
		{"an interface outside interfaces/", host("old.example"), host("old.example"), iface, "Unknown"},
		{"no published contract", host("old.example"), nil, routeOffering(), "Unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := provInput([]fleet.RawProvisioning{report}, "")
			in.Contract, in.PublishedContract = tc.effective, tc.published
			in.ConfigRefs = validation.ConfigRefs{"route": {Name: "route", Provider: tc.provider}}
			in.EarlierRevision = func(context.Context, string) *contract.Bundle {
				return &contract.Bundle{Contract: earlier, FS: fstest.MapFS{}}
			}
			if status, msg := operatorStatus(t, in); status != tc.want {
				t.Fatalf("operator %s %q, want %s", status, msg, tc.want)
			}
		})
	}
}

// A signed Ready report stands only while its adapter still reports: once the adapter has said nothing for
// longer than --adapter-silence, contractStatus reads Unknown with when it last reported, never Compliant
// from evidence nobody renews. A longer configured silence keeps the same report Compliant.
func TestProvisionedStoppedAdapterReadsUnknown(t *testing.T) {
	at := provNow.Add(-4 * time.Hour)
	stopped := []fleet.RawProvisioning{routeReport(func(r *fleet.RawProvisioning) { r.ObservedAt, r.AcceptedAt = at, &at })}
	status, msg := operatorStatus(t, provInput(stopped, ""))
	if status != "Unknown" || !strings.Contains(msg, "the provisioning adapter has not reported since "+at.Format(time.RFC3339)) {
		t.Fatalf("stopped adapter: status %s, finding %q", status, msg)
	}
	in := provInput(stopped, "")
	in.AdapterSilence = 5 * time.Hour
	if status, msg := operatorStatus(t, in); status != "Compliant" {
		t.Fatalf("a 5h silence: status %s, finding %q", status, msg)
	}
	if status, _ := operatorStatus(t, provInput([]fleet.RawProvisioning{routeReport()}, "")); status != "Compliant" {
		t.Fatalf("a live adapter: status %s", status)
	}
}
