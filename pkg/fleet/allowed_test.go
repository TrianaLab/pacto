package fleet

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/validation"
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
	return NewQuery(buildProviders(t,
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
