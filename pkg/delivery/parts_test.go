package delivery

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// partSchema is an offering schema whose fields each need a sibling, as the
// starter cores mark them.
const partSchema = `{"type":"object","properties":{
  "database":{"type":"string","x-pacto-dependency":"postgresql"},
  "storage":{"type":"string","x-pacto-dependency":"bucket"},
  "backupBucket":{"type":"string","x-pacto-dependency":"bucket"},
  "route":{"type":"string","x-pacto-dependency":"http-route"},
  "backend":{"type":"string","x-pacto-service":"otlp"},
  "ui":{"type":"object","properties":{"route":{"type":"string","x-pacto-dependency":"http-route"},"tls":{"type":"string","x-pacto-dependency":"certificate"},
    "hostname":{"type":"string","x-pacto-dependency":"dns-record"},"login":{"type":"string","x-pacto-dependency":"oidc-auth"}}},
  "ingest":{"type":"object","properties":{"route":{"type":"string","x-pacto-dependency":"grpc-route"},"tls":{"type":"string","x-pacto-dependency":"certificate"},
    "hostname":{"type":"string","x-pacto-dependency":"dns-record"}}},
  "tls":{"type":"object","properties":{"certificate":{"type":"string","x-pacto-dependency":"certificate"}}},
  "auth":{"type":"object","properties":{"policy":{"type":"string","x-pacto-dependency":"oidc-auth"}}},
  "interface":{"type":"string","x-pacto-interface":"port"},"port":{"type":"integer"}}}`

// bucketOutputs is the bucket starter's outputs.
const bucketOutputs = "outputs: {keys: [AWS_ENDPOINT_URL, BUCKET, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY], secret: '{name}'}\n"

// composed is invoices with one configuration per entry of values, each
// with those values on partSchema and the bucket's outputs.
func composed(digest string, values map[string]map[string]any) Revision {
	var refs []validation.ResolvedConfigRef
	for _, name := range slices.Sorted(maps.Keys(values)) {
		r := withProducers(offeringRef(c3, partSchema, false), bucketOutputs)
		r.Name = name
		refs = append(refs, r)
	}
	rev := consumer(digest, "", refs...)
	for i, c := range rev.Bundle.Contract.Configurations {
		rev.Bundle.Contract.Configurations[i].Values = values[c.Name]
	}
	return rev
}

// lgtmStack is the stack of spec 5.14: lgtm and its ten parts.
var lgtmStack = map[string]map[string]any{
	"lgtm": {"database": "grafana-db", "storage": "telemetry", "backend": "obs-platform",
		"ui":     map[string]any{"route": "ui-route", "tls": "ui-cert", "hostname": "ui-dns", "login": "ui-login"},
		"ingest": map[string]any{"route": "ingest-route", "tls": "ingest-cert", "hostname": "ingest-dns"}},
	"grafana-db":   {"backupBucket": "backups"},
	"backups":      nil,
	"telemetry":    nil,
	"ui-route":     {"tls": map[string]any{"certificate": "ui-cert"}, "auth": map[string]any{"policy": "ui-login"}},
	"ingest-route": {"tls": map[string]any{"certificate": "ingest-cert"}},
	"ui-cert":      nil,
	"ingest-cert":  nil,
	"ui-dns":       nil,
	"ingest-dns":   nil,
	"ui-login":     {"route": "ui-route"},
}

func TestPartsUnreadSaysWhy(t *testing.T) {
	idx, why := Parts(Revision{Digest: c1Digest, Err: "unreadable"}, "staging")
	if len(idx.Head) != 0 || len(idx.Shared) != 0 || !strings.Contains(why, "could not be read: unreadable") {
		t.Fatalf("got %+v %q", idx, why)
	}
	// A need naming no sibling and a use are left out.
	idx, why = Parts(composed(c2, map[string]map[string]any{"a": {"database": "nowhere", "backend": "b"}, "b": nil}), "staging")
	if len(idx.Head) != 0 || len(idx.Shared) != 0 || why != "" {
		t.Fatalf("got %+v %q", idx, why)
	}
}

// TestPlanProvisionLabelsParts: the stack plans 11 changes, ten of them
// parts of lgtm, each named as before.
func TestPlanProvisionLabelsParts(t *testing.T) {
	p := planProvision(Revision{}, composed(c2, lgtmStack), nil)
	if len(p.Changes) != 11 {
		t.Fatalf("got %+v", p)
	}
	for _, c := range p.Changes {
		want := "lgtm"
		if c.Configuration == "lgtm" {
			want = ""
		}
		if c.PartOf != want || c.SharedBy != nil || c.Name != ResourceName("", "invoices", c.Configuration, "staging") {
			t.Errorf("%s: partOf %q sharedBy %v name %s", c.Configuration, c.PartOf, c.SharedBy, c.Name)
		}
		if (c.Connection != nil) != (c.Configuration == "lgtm") {
			t.Errorf("%s: connection %+v", c.Configuration, c.Connection)
		}
	}
	// A part two heads need is shared, and a delete reads the running side.
	shared := map[string]map[string]any{"a": {"storage": "t"}, "b": {"storage": "t"}, "t": nil}
	p = planProvision(composed(c1, shared), composed(c2, map[string]map[string]any{"a": {}}), nil)
	if i := slices.IndexFunc(p.Changes, func(c ProvisionChange) bool { return c.Configuration == "t" }); i < 0 ||
		p.Changes[i].Action != ProvisionDelete || !reflect.DeepEqual(p.Changes[i].SharedBy, []string{"a", "b"}) || p.Changes[i].PartOf != "" {
		t.Fatalf("got %+v", p.Changes)
	}
}

// TestConnectionsSkipParts: the backup bucket PostgreSQL needs gives the
// workload no BACKUPS_* key.
func TestConnectionsSkipParts(t *testing.T) {
	rev := composed(c2, map[string]map[string]any{"grafana-db": {"backupBucket": "backups"}, "backups": nil})
	got, unread := Connections(ServiceRef{Name: "invoices"}, rev, "staging")
	if len(got) != 1 || unread != "" || got[0].Keys[0].Env != "GRAFANA_DB_AWS_ENDPOINT_URL" {
		t.Fatalf("got %+v %q", got, unread)
	}
}

func TestAppClaimWithoutNeedKeepsItsConnection(t *testing.T) {
	rev := composed(c2, map[string]map[string]any{"grafana-db": nil, "backups": nil})
	if got, _ := Connections(ServiceRef{Name: "invoices"}, rev, "staging"); len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
}

// checkoutPlan plans checkout from from to to in staging.
func checkoutPlan(from, to Revision) ProvisionPlan {
	return PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing", Service: ServiceRef{Name: "checkout"}, From: from, To: to})
}

func TestConnectionNowPartNamesTheLostKeys(t *testing.T) {
	from := composed(c1, map[string]map[string]any{"grafana-db": nil, "backups": nil})
	to := composed(c2, map[string]map[string]any{"grafana-db": {"backupBucket": "backups"}, "backups": nil})
	p := checkoutPlan(from, to)
	e, _ := refusal.Lookup(refusal.ConnectionNowPart)
	want := []ProvisionNote{{Code: string(refusal.ConnectionNowPart), Configuration: "backups", Next: e.Next,
		Message: "The workload of checkout stops receiving BACKUPS_AWS_ENDPOINT_URL and 3 more keys: backups is now a part of grafana-db, and only grafana-db's adapter reads them."}}
	if !reflect.DeepEqual(p.Notes, want) {
		t.Fatalf("got %+v", p.Notes)
	}
	// One key, two keys and a shared part.
	for outputs, msg := range map[string]string{
		"outputs: {keys: [URL], secret: '{name}'}\n":      "The workload of checkout stops receiving T_URL: t is now a part of a and b, and only the adapters of a and b read them.",
		"outputs: {keys: [URL, KEY], secret: '{name}'}\n": "The workload of checkout stops receiving T_URL and 1 more key: t is now a part of a and b, and only the adapters of a and b read them.",
	} {
		from, to := composed(c1, map[string]map[string]any{"t": nil}), composed(c2, map[string]map[string]any{"a": {"storage": "t"}, "b": {"storage": "t"}, "t": nil})
		r := withProducers(offeringRef(c3, partSchema, false), outputs)
		r.Name = "t"
		from.ConfigRefs["t"] = r
		if p := checkoutPlan(from, to); len(p.Notes) != 1 || p.Notes[0].Message != msg {
			t.Errorf("%q: got %+v", outputs, p.Notes)
		}
	}
}

func TestNoConnectionNowPartOnFirstRevision(t *testing.T) {
	if p := checkoutPlan(Revision{}, composed(c2, lgtmStack)); len(p.Notes) != 0 {
		t.Fatalf("got %+v", p.Notes)
	}
}

// TestPartsReadAdapterExtensionNeeds: a need the bound adapter's extensions
// schema declares makes a part as a core need does.
func TestPartsReadAdapterExtensionNeeds(t *testing.T) {
	rev := composed(c2, map[string]map[string]any{"a": {"extensions": map[string]any{"openbao": map[string]any{"store": "t"}}}, "t": nil})
	ref := "reg.example/adapters/secrets-store/openbao@" + cnpgDigest
	r := rev.ConfigRefs["a"]
	r.Adapters = &validation.OfferingAdapters{Binding: producer.Binding{Adapter: ref}, ByRef: map[string]validation.OfferingAdapter{ref: {Key: "openbao",
		Ext:     map[string]any{"properties": map[string]any{"store": map[string]any{"type": "string", "x-pacto-dependency": "bucket"}}},
		Binding: producer.Binding{Classes: map[string]string{producer.DefaultClass: "secrets-openbao"}}}}}
	rev.ConfigRefs["a"] = r
	if idx, why := Parts(rev, "staging"); !reflect.DeepEqual(idx.Head, map[string]string{"t": "a"}) || why != "" {
		t.Fatalf("got %+v %q", idx, why)
	}
}

// TestNoConnectionNowPartWithoutConnection: a configuration that gave the
// workload nothing loses nothing when it becomes a part.
func TestNoConnectionNowPartWithoutConnection(t *testing.T) {
	from := composed(c1, map[string]map[string]any{"grafana-db": nil, "backups": nil})
	r := offeringRef(c3, partSchema, false)
	r.Name = "backups"
	from.ConfigRefs["backups"] = r
	to := composed(c2, map[string]map[string]any{"grafana-db": {"backupBucket": "backups"}, "backups": nil})
	if p := checkoutPlan(from, to); len(p.Notes) != 0 {
		t.Fatalf("got %+v", p.Notes)
	}
}

// TestRemovedStackPartsOrphanWithDataKept: retiring the stack keeps the
// data of its stateful parts: grafana-db, backups and telemetry each plan
// a delete with DeletionPolicy Orphan and a DataKept note.
func TestRemovedStackPartsOrphanWithDataKept(t *testing.T) {
	from := composed(c1, lgtmStack)
	stateful := []string{"backups", "grafana-db", "telemetry"}
	for _, name := range stateful {
		r := from.ConfigRefs[name]
		r.Offering.State = &contract.State{Type: contract.StateStateful}
		from.ConfigRefs[name] = r
	}
	p := planProvision(from, Revision{Digest: c2, ContractRef: "oci://reg.example/pactos/invoices@" + c2, Bundle: bundle("invoices", "0.4.0")}, nil)
	var orphaned, noted []string
	for _, c := range p.Changes {
		if c.Action != ProvisionDelete {
			t.Fatalf("%+v", c)
		}
		if c.DeletionPolicy == DeletionOrphan {
			orphaned = append(orphaned, c.Configuration)
		}
	}
	for _, n := range p.Notes {
		if n.Code == string(refusal.DataKept) {
			noted = append(noted, n.Configuration)
		}
	}
	if len(p.Changes) != 11 || !slices.Equal(orphaned, stateful) || !slices.Equal(noted, stateful) {
		t.Fatalf("%d changes, orphaned %v, noted %v", len(p.Changes), orphaned, noted)
	}
}
