package delivery_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

func outsidePlan() delivery.OutsidePlan {
	return delivery.OutsidePlan{Cluster: "9f1c", ClusterName: "kind-hub", Environment: "prod", Outcome: delivery.OutsidePlanAttempted,
		At: "2026-12-11T10:00:00Z", User: "system:serviceaccount:agents:claude", Agent: true, OnBehalfOf: "alice@acme.com",
		Operation: "UPDATE", Group: "apps", Kind: "Deployment", Namespace: "payments", Name: "api", Fields: []string{"spec.replicas"}}
}

// TestOutsidePlanLines: each outcome reads as one Audit log line naming who,
// what and where, and its action starts with the outside-plan prefix.
func TestOutsidePlanLines(t *testing.T) {
	p := outsidePlan()
	if got := p.Line(); got != "system:serviceaccount:agents:claude for alice@acme.com update Deployment payments/api on prod/kind-hub outside a plan (attempted): spec.replicas" {
		t.Errorf("attempted: %q", got)
	}
	p.Outcome, p.Agent, p.User, p.Environment, p.More = delivery.OutsidePlanApplied, false, "bob@acme.com", "", 2
	if got := p.Line(); got != "bob@acme.com update Deployment payments/api on kind-hub outside a plan (applied): spec.replicas and 2 more" {
		t.Errorf("applied: %q", got)
	}
	n := delivery.OutsidePlan{Cluster: "9f1c", Outcome: delivery.OutsidePlanNotRecorded, Count: 7, At: p.At, Since: p.At}
	if got := n.Line(); !strings.HasPrefix(got, "some changes were not recorded: 7 on 9f1c since") || n.Object() != "cluster 9f1c" || n.Action() != "outsidePlanNotRecorded" {
		t.Errorf("not recorded: %q %q %q", got, n.Object(), n.Action())
	}
	d := delivery.OutsidePlan{Cluster: "9f1c", ClusterName: "kind-member", Outcome: delivery.OutsidePlanDelayed, Count: 3, At: p.At, Since: p.At}
	if got := d.Line(); !strings.HasPrefix(got, "records from kind-member are delayed: 3 waited") || !strings.HasPrefix(d.Action(), delivery.OutsidePlanActionPrefix) {
		t.Errorf("delayed: %q", got)
	}
	ns := delivery.OutsidePlan{Kind: "Namespace", Name: "shop"}
	if ns.Object() != "Namespace shop" {
		t.Errorf("cluster-scoped: %q", ns.Object())
	}
}

// TestOutsidePlanCheck: a record verifies under its signer only, and Check
// accepts it only when it names its cluster, time, outcome and object, or
// counts a summary.
func TestOutsidePlanCheck(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	pub, _ := delivery.PublicKeyPEM(kp.GetPublicKey())
	verify, _ := signing.OpenKey(delivery.TrustedKey{PublicKey: pub})
	b, err := delivery.SignOutsidePlan(t.Context(), signing.Keyed(kp, ""), outsidePlan())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := openOutsidePlan(b, verify); err != nil || got.Name != "api" {
		t.Fatalf("%+v %v", got, err)
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	okp, _ := signing.FromPrivateKey(other)
	opub, _ := delivery.PublicKeyPEM(okp.GetPublicKey())
	overify, _ := signing.OpenKey(delivery.TrustedKey{PublicKey: opub})
	if _, err := openOutsidePlan(b, overify); err == nil {
		t.Fatal("opened under another key")
	}
	for name, edit := range map[string]func(p *delivery.OutsidePlan){
		"no cluster": func(p *delivery.OutsidePlan) { p.Cluster = "" },
		"bad time":   func(p *delivery.OutsidePlan) { p.At = "yesterday" },
		"no object":  func(p *delivery.OutsidePlan) { p.Name = "" },
		"outcome":    func(p *delivery.OutsidePlan) { p.Outcome = "maybe" },
		"no count":   func(p *delivery.OutsidePlan) { p.Outcome = delivery.OutsidePlanDelayed },
	} {
		p := outsidePlan()
		edit(&p)
		b, _ := delivery.SignOutsidePlan(t.Context(), signing.Keyed(kp, ""), p)
		if _, err := openOutsidePlan(b, verify); err == nil {
			t.Errorf("%s: opened", name)
		}
	}
}

// TestChangedFields: the paths that differ, never values, without the
// apiserver's bookkeeping or status, a list as one path, bounded.
func TestChangedFields(t *testing.T) {
	old := `{"metadata":{"resourceVersion":"1","labels":{"a":"1"}},"spec":{"replicas":1,"template":{"spec":{"containers":[{"image":"a"}]}}},"status":{"ready":1}}`
	upd := `{"metadata":{"resourceVersion":"2","labels":{"a":"1","b":"2"}},"spec":{"replicas":3,"template":{"spec":{"containers":[{"image":"b"}]}}},"status":{"ready":3}}`
	got, more := delivery.ChangedFields([]byte(old), []byte(upd))
	if want := []string{"metadata.labels.b", "spec.replicas", "spec.template.spec.containers"}; !slices.Equal(got, want) || more != 0 {
		t.Fatalf("got %v %d", got, more)
	}
	if got, _ := delivery.ChangedFields(nil, []byte(upd)); got != nil {
		t.Fatalf("a create names no field: %v", got)
	}
	var a, b strings.Builder
	a.WriteString(`{"data":{`)
	b.WriteString(`{"data":{`)
	for i := range 20 {
		if i > 0 {
			a.WriteString(",")
			b.WriteString(",")
		}
		a.WriteString(`"k` + string(rune('a'+i)) + `":"x"`)
		b.WriteString(`"k` + string(rune('a'+i)) + `":"y"`)
	}
	a.WriteString("}}")
	b.WriteString("}}")
	if got, more := delivery.ChangedFields([]byte(a.String()), []byte(b.String())); len(got) != delivery.MaxOutsidePlanFields || more != 4 {
		t.Fatalf("bound: %d %d", len(got), more)
	}
}

// openOutsidePlan verifies bundle with verify and decodes the record it
// signs, as a reader of the registry does.
func openOutsidePlan(bundle []byte, verify func([]byte) error) (delivery.OutsidePlan, error) {
	if err := verify(bundle); err != nil {
		return delivery.OutsidePlan{}, err
	}
	var b struct {
		DSSEEnvelope struct {
			Payload []byte `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	var st delivery.OutsidePlanStatement
	if err := json.Unmarshal(bundle, &b); err != nil {
		return delivery.OutsidePlan{}, err
	}
	if err := json.Unmarshal(b.DSSEEnvelope.Payload, &st); err != nil {
		return delivery.OutsidePlan{}, err
	}
	return st.Predicate, st.Predicate.Check()
}
