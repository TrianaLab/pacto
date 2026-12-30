package fleet

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/validation"
)

// alwRouteSchema is a closed route schema whose host is closed against the
// installation's allowed domains.
const alwRouteSchema = `{"type":"object","additionalProperties":false,"required":["host"],"properties":{
"host":{"type":"string","x-pacto-allowed":"domains","x-pacto-tier":"contract"},
"class":{"type":"string","enum":["standard"]}}}`

// alwTarget is a workload labelled with environment env.
func alwTarget(name, env string) RawTarget {
	t := workload("team-a", name)
	t.Labels = map[string]string{TargetEnvironmentLabel: env}
	return t
}

// alwFleet is a consumable route provider, staging targets in uid-1,
// production targets in uid-2 and the operator's Installation row detected
// in both clusters.
func alwFleet(t *testing.T, extra ...RawTarget) *Query {
	t.Helper()
	return NewQuery(buildWith(t, BuildOptions{Now: fixedNow, DeclarationSigners: anaPolicy()},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmSpaceRev(alwRouteSchema)}}),
		NewMemorySource("k8s-1", SourceKindKubernetes, &Collection{Cluster: clusterOf("uid-1", "staging", ClusterNameFromContext), Targets: append([]RawTarget{alwTarget("web", "staging")}, extra...)}),
		NewMemorySource("k8s-2", SourceKindKubernetes, &Collection{Cluster: clusterOf("uid-2", "prod-eu", ClusterNameFromContext), Targets: []RawTarget{alwTarget("api", "production")}}),
		detectedSource(SourceAvailable, installRow("uid-1", "staging")),
		NewMemorySource("detection-2", SourceKindDetection, &Collection{Advisory: true, Providers: []Provider{installRow("uid-2", "prod-eu")}, State: &SourceState{Status: SourceAvailable}})))
}

// alwInput is the installation declared in cluster with lists.
func alwInput(cluster string, lists *validation.AllowedLists) InstallationInput {
	in := declaredInput("platform")
	in.Declared.ClusterID, in.Declared.Allowed = cluster, lists
	return in
}

// alwHost is the host parameter of q's consumable route provider, read
// with ins.
func alwHost(t *testing.T, q *Query, ins ...InstallationInput) OfferingParameter {
	t.Helper()
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Consumable: true, Installations: ins})
	if err != nil {
		t.Fatal(err)
	}
	p := wantProvider(t, l, AcceptancePublisher, csmRule().Signature.Signer)
	if c := paramAt(t, p, "class"); c.AllowedList != "" || c.Allowed != nil || c.AllowedUnknown {
		t.Errorf("a field closed against no list carries %+v", c)
	}
	return paramAt(t, p, "host")
}

func TestConsumableParameterShowsAllowed(t *testing.T) {
	h := alwHost(t, alwFleet(t), alwInput("uid-2", &validation.AllowedLists{Domains: []string{"apps.acme.io", "internal.acme.io"}}))
	want := []AllowedPerInstallation{{Installation: "uid-2", Values: []string{"apps.acme.io", "internal.acme.io"}}}
	if h.AllowedList != "domains" || !reflect.DeepEqual(h.Allowed, want) || h.AllowedUnknown {
		t.Errorf("host = %+v", h)
	}
}

// Unknown is never an empty list: no advertisement, no installation and a
// view without the Installation row all read allowedUnknown with no values.
func TestConsumableParameterAllowedUnknownWithoutAdvertisement(t *testing.T) {
	q := alwFleet(t)
	for name, ins := range map[string][]InstallationInput{
		"no installation": nil,
		"no lists":        {alwInput("uid-2", nil)},
		"row not in view": {alwInput("uid-9", &validation.AllowedLists{Domains: []string{"apps.acme.io"}})},
	} {
		if h := alwHost(t, q, ins...); h.AllowedList != "domains" || h.Allowed != nil || !h.AllowedUnknown {
			t.Errorf("%s: host = %+v", name, h)
		}
	}
	empty := alwHost(t, q, alwInput("uid-2", &validation.AllowedLists{}))
	if !reflect.DeepEqual(empty.Allowed, []AllowedPerInstallation{{Installation: "uid-2", Values: []string{}}}) || empty.AllowedUnknown {
		t.Errorf("an empty list = %+v, want one entry allowing nothing", empty)
	}
}

func TestConsumableAllowedPerInstallation(t *testing.T) {
	q := alwFleet(t)
	h := alwHost(t, q, alwInput("uid-1", &validation.AllowedLists{Domains: []string{"staging.acme.io"}}), alwInput("uid-2", &validation.AllowedLists{Domains: []string{"apps.acme.io"}}))
	want := []AllowedPerInstallation{{Installation: "uid-1", Values: []string{"staging.acme.io"}}, {Installation: "uid-2", Values: []string{"apps.acme.io"}}}
	if !reflect.DeepEqual(h.Allowed, want) || h.AllowedUnknown {
		t.Errorf("host = %+v", h)
	}
	many := make([]string, MaxAllowedValues+1)
	for i := range many {
		many[i] = fmt.Sprintf("d%02d.acme.io", i)
	}
	ins := make([]InstallationInput, MaxAllowedInstallations+1)
	for i := range ins {
		ins[i] = alwInput("uid-2", &validation.AllowedLists{Domains: many})
	}
	h = alwHost(t, q, ins...)
	if len(h.Allowed) != MaxAllowedInstallations || len(h.Allowed[0].Values) != MaxAllowedValues || !h.AllowedUnknown {
		t.Errorf("bounded host: %d installations, unknown %v", len(h.Allowed), h.AllowedUnknown)
	}
}

func TestEnvironmentAllowed(t *testing.T) {
	a, b := &validation.AllowedLists{Domains: []string{"a.io"}}, &validation.AllowedLists{Domains: []string{"b.io"}}
	two := []InstallationInput{alwInput("uid-1", a), alwInput("uid-2", b)}
	q := alwFleet(t)
	for env, want := range map[string]*validation.AllowedLists{"staging": a, "production": b, "preview": nil} {
		if got := q.EnvironmentAllowed(env, two); got != want {
			t.Errorf("%s: %+v, want %+v", env, got, want)
		}
	}
	if got := q.EnvironmentAllowed("preview", two[1:]); got != b {
		t.Errorf("the only installation is not the default: %+v", got)
	}
	if got := q.EnvironmentAllowed("preview", []InstallationInput{alwInput("uid-2", nil)}); got != nil {
		t.Errorf("an unread list defaulted to %+v", got)
	}
	if got := alwFleet(t, alwTarget("web2", "production")).EnvironmentAllowed("production", two); got != nil {
		t.Errorf("an environment in two installations read %+v", got)
	}
}

// TestStaleDetectionListsAreUnread: the lists of a detection that is stale
// may have changed since it was read, so they are unknown, never judged
// against, on the consumable answer and the create path alike.
func TestStaleDetectionListsAreUnread(t *testing.T) {
	q := alwFleet(t)
	in := alwInput("uid-2", &validation.AllowedLists{Domains: []string{"apps.acme.io"}})
	in.DeclaredState = &SourceState{Status: SourceStale}
	if h := alwHost(t, q, in); h.Allowed != nil || !h.AllowedUnknown {
		t.Errorf("host = %+v", h)
	}
	if got := q.EnvironmentAllowed("production", []InstallationInput{in}); got != nil {
		t.Errorf("a stale list was read: %+v", got)
	}
}

// TestConsumableAllowedReadsAsTheSchema (cold test r2 C4): when every read
// installation allows the same values, a field closed against a list reads
// them as its schema would: an issuer as an enum the form draws as a
// dropdown, a host with the allowed domains in its description. Lists that
// differ, or one unread, leave the schema as published.
func TestConsumableAllowedReadsAsTheSchema(t *testing.T) {
	const certSchema = `{"type":"object","additionalProperties":false,"required":["host","issuer"],"properties":{
"host":{"type":"string","description":"The host.","x-pacto-allowed":"domains","x-pacto-tier":"contract"},
"issuer":{"type":"string","x-pacto-allowed":"issuers","x-pacto-tier":"contract"}}}`
	q := NewQuery(buildWith(t, BuildOptions{Now: fixedNow, DeclarationSigners: anaPolicy()},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmSpaceRev(certSchema)}}),
		NewMemorySource("k8s-2", SourceKindKubernetes, &Collection{Cluster: clusterOf("uid-2", "prod-eu", ClusterNameFromContext), Targets: []RawTarget{alwTarget("api", "production")}}),
		NewMemorySource("detection-2", SourceKindDetection, &Collection{Advisory: true, Providers: []Provider{installRow("uid-2", "prod-eu")}, State: &SourceState{Status: SourceAvailable}})))
	params := func(ins ...InstallationInput) (OfferingParameter, OfferingParameter) {
		l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Consumable: true, Installations: ins})
		if err != nil {
			t.Fatal(err)
		}
		p := wantProvider(t, l, AcceptancePublisher, csmRule().Signature.Signer)
		return paramAt(t, p, "host"), paramAt(t, p, "issuer")
	}
	host, issuer := params(alwInput("uid-2", &validation.AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"internal-ca", "public-ca"}}))
	if !reflect.DeepEqual(issuer.Enum, []any{"internal-ca", "public-ca"}) || issuer.EnumTotal != 2 {
		t.Errorf("issuer = %+v", issuer)
	}
	if len(host.Enum) != 0 || host.Description != "The host. The installation allows hosts under apps.acme.io." {
		t.Errorf("host = %+v", host)
	}
	if _, issuer = params(); len(issuer.Enum) != 0 {
		t.Errorf("an unread list makes an enum: %+v", issuer)
	}
	if _, issuer = params(alwInput("uid-2", &validation.AllowedLists{})); len(issuer.Enum) != 0 {
		t.Errorf("an empty list makes an enum: %+v", issuer)
	}
}

// Installations whose lists differ keep the schema as published; the same
// list in both reads as it.
func TestConsumableAllowedDifferingListsStayPerInstallation(t *testing.T) {
	q := alwFleet(t)
	a, b := &validation.AllowedLists{Domains: []string{"apps.acme.io"}}, &validation.AllowedLists{Domains: []string{"eu.acme.io"}}
	if h := alwHost(t, q, alwInput("uid-1", a), alwInput("uid-2", b)); h.Description != "" {
		t.Errorf("differing lists: %q", h.Description)
	}
	if h := alwHost(t, q, alwInput("uid-1", a), alwInput("uid-2", a)); h.Description != "The installation allows hosts under apps.acme.io." {
		t.Errorf("the same list: %q", h.Description)
	}
}

// TestConsumableLeavesDeprecatedFieldsOut (cold test r2 C10): a field its
// schema marks deprecated (the postgresql offering's backupBucket and
// backupRetentionDays, replaced by the backup attachment) is no parameter a
// consumer sets, so the form never draws it and an agent never reads it.
func TestConsumableLeavesDeprecatedFieldsOut(t *testing.T) {
	const schema = `{"type":"object","additionalProperties":false,"properties":{
"class":{"type":"string","enum":["small"],"x-pacto-tier":"contract"},
"backupRetentionDays":{"type":"integer","deprecated":true,"x-pacto-tier":"tunable"}}}`
	q := NewQuery(buildWith(t, BuildOptions{Now: fixedNow, DeclarationSigners: anaPolicy()}, NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmSpaceRev(schema)}})))
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	p := wantProvider(t, l, AcceptancePublisher, csmRule().Signature.Signer)
	if len(p.Parameters) != 1 || p.Parameters[0].Path != "class" {
		t.Errorf("parameters = %+v", p.Parameters)
	}
}
