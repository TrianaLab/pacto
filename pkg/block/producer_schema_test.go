package block

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

const (
	pkgOld = "xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:" + "4b2a000000000000000000000000000000000000000000000000000000000000"
	pkgNew = "xpkg.upbound.io/upbound/provider-aws:v1.15.0@sha256:" + "5c3b000000000000000000000000000000000000000000000000000000000000"
)

// producerDoc is a producer declaration of typ at version pinning pkg,
// installed on hub.
func producerDoc(typ, version, pkg string) []byte {
	body := fmt.Sprintf("kind: Producer\nname: provider-aws\nversion: %s\nspec:\n  type: %s\n", version, typ)
	if pkg != "" {
		body += "  package: " + pkg + "\n"
	}
	body += "  install:\n    - member: hub\n  identity:\n    - member: hub\n      cloud: aws\n      source: IRSA\n      principal: arn:aws:iam::111111111111:role/p\n"
	return []byte(body)
}

// producerAt is the published producer block of doc at digest.
func producerAt(digest string, doc []byte, files map[string][]byte) Block {
	f := map[string][]byte{producer.File: doc}
	for k, v := range files {
		f[k] = v
	}
	return Block{Ref: Ref{Repo: awsRepo, Version: "1.14.0", Digest: digest}, Kind: KindProducer, Name: "provider-aws", Files: f}
}

// bindingOffering is an offering using the producer at ref whose region
// parameter binds spec.region, and which may create creates.
func bindingOffering(name, ref, creates string) Block {
	b := offeringNaming(name, "sha256:o"+name, ref)
	b.Params = schemax.Doc{"properties": map[string]any{"region": map[string]any{"type": "string"}}}
	b.Files = map[string][]byte{ProducersFile: []byte("producers:\n  production: " + ref + "\n" + creates)}
	return b
}

// schemaPort answers the schema of each package: fields by package, the
// stored versions a member answers, and an error per member or package.
type schemaPort struct {
	fields map[string][]string
	served map[string][]string
	stored map[string]map[string][]string
	fail   map[string]bool
	calls  []string
}

func (s *schemaPort) read(_ context.Context, d producer.Doc, t Target) (producer.Schema, error) {
	s.calls = append(s.calls, d.Spec.Package+"|"+t.Cluster)
	if s.fail[d.Spec.Package] || s.fail[t.Cluster] {
		return producer.Schema{}, errors.New("unreachable")
	}
	out := producer.Schema{Version: d.Version, Source: producer.ReadPackage, Served: map[string][]string{"instances.rds": s.served[d.Spec.Package]}}
	for _, p := range s.fields[d.Spec.Package] {
		out.Fields = append(out.Fields, producer.Field{Path: p})
	}
	if t.Cluster != "" {
		out.Source, out.Stored = producer.ReadCluster, s.stored[t.Cluster]
	}
	return out, nil
}

func newSchemaPort() *schemaPort {
	return &schemaPort{
		fields: map[string][]string{pkgOld: {"spec.region", "spec.size"}, pkgNew: {"spec.size"}},
		served: map[string][]string{pkgOld: {"v1beta1", "v1beta2"}, pkgNew: {"v1beta2"}},
		stored: map[string]map[string][]string{"hub": {"instances.rds": {"v1beta1"}}},
		fail:   map[string]bool{},
	}
}

// upgradeKernel is a kernel whose registry holds the producer at pkgOld
// and an offering binding its region, planning drafts of next.
func upgradeKernel(port *schemaPort, next []byte, reg Resolver) *Kernel {
	return NewKernel(Options{Planners: map[Kind]Planner{KindProducer: &docPlanner{doc: next}}, Registry: reg, ProducerSchema: port.read})
}

func upgradeRegistry() *fakeRegistry {
	return (&fakeRegistry{}).add(producerAt("sha256:old", producerDoc("provider", "1.14.0", pkgOld), nil)).
		add(bindingOffering("pg", awsRepo+"@sha256:old", ""))
}

// goneHead names a head the registry does not hold.
type goneHead struct{ *fakeRegistry }

func (goneHead) Head(context.Context, string) (string, error) { return "sha256:gone", nil }

func editAws() Change {
	return Change{Kind: KindProducer, Name: "provider-aws", Registry: "reg.io/acme", Version: "1.15.0"}
}

func TestProducerUpgradePlanRefusesRemovedFieldAndStrandedVersion(t *testing.T) {
	port := newSchemaPort()
	k := upgradeKernel(port, producerDoc("provider", "1.15.0", pkgNew), upgradeRegistry())
	p, err := k.PlanChange(t.Context(), editAws())
	if err == nil || len(p.Refusals) != 2 || p.Refusals[0].Code != refusal.BlockInUse || p.Refusals[0].Path != "spec.region" ||
		!strings.Contains(p.Refusals[0].Message, "offering pg") || p.Refusals[1].Code != refusal.VersionConflict || !strings.Contains(p.Refusals[1].Message, "v1beta1") {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	// Publishing re-runs it on a fresh draft.
	p.IntentDigest, p.Refusals = "sha256:i", nil
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.BlockInUse {
		t.Fatalf("publish: %v", err)
	}
}

func TestProducerUpgradeUnreadIsRefused(t *testing.T) {
	next := producerDoc("provider", "1.15.0", pkgNew)
	cases := map[string]struct {
		fail string
		reg  Resolver
		want refusal.Code
	}{
		"old schema":    {fail: pkgOld, reg: upgradeRegistry(), want: refusal.ClusterUnreachable},
		"new schema":    {fail: pkgNew, reg: upgradeRegistry(), want: refusal.ClusterUnreachable},
		"member stored": {fail: "hub", reg: upgradeRegistry(), want: refusal.BlockInUse},
		"offerings":     {reg: listing{fakeRegistry: upgradeRegistry(), partial: "stale"}, want: refusal.RegistryUnreadable}, // a read that failed is no finding (cold test r11 M13)
	}
	for want, reg := range map[refusal.Code]Resolver{
		refusal.NotFound:           goneHead{upgradeRegistry()},
		refusal.RegistryUnreadable: &fakeRegistry{headErr: errors.New("down")},
	} {
		got := upgradeKernel(newSchemaPort(), next, reg).producerUpgrade(t.Context(), Plan{Change: editAws(), Name: "provider-aws"})
		if len(got) != 1 || got[0].Code != want {
			t.Errorf("%s: %+v", want, got)
		}
	}
	for name, c := range cases {
		port := newSchemaPort()
		if c.fail != "" {
			port.fail[c.fail] = true
		}
		p, _ := upgradeKernel(port, next, c.reg).PlanChange(t.Context(), editAws())
		if len(p.Refusals) == 0 || p.Refusals[0].Code != c.want {
			t.Errorf("%s: %+v", name, p.Refusals)
		}
		if name == "member stored" && (len(p.Refusals) != 2 || p.Refusals[1].Code != refusal.ClusterUnreachable || p.Refusals[1].Path != "spec.install[0]") {
			t.Errorf("an unread member is unknown, never unstranded: %+v", p.Refusals)
		}
	}
}

func TestProducerUpgradeNoOpCases(t *testing.T) {
	port := newSchemaPort()
	for name, next := range map[string][]byte{
		"same package":  producerDoc("provider", "1.14.1", pkgOld),
		"not parseable": []byte("kind: x"),
	} {
		p, _ := upgradeKernel(port, next, upgradeRegistry()).PlanChange(t.Context(), editAws())
		for _, r := range p.Refusals {
			if r.Code == refusal.BlockInUse || r.Code == refusal.VersionConflict {
				t.Errorf("%s: %+v", name, p.Refusals)
			}
		}
	}
	if len(port.calls) != 0 {
		t.Fatalf("no schema was read: %v", port.calls)
	}
	// A new producer reads no published schema, and a function strands nothing.
	k := upgradeKernel(port, producerDoc("provider", "1.0.0", pkgOld), &fakeRegistry{})
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindProducer, Name: "provider-aws", Version: "1.0.0"}); err != nil {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	if k.stranded(t.Context(), producer.Doc{Spec: producer.Spec{Type: producer.TypeFunction}}, Block{}, producer.Schema{}) != nil {
		t.Fatal("a function defines nothing to strand")
	}
}

func TestProducerSchemaRowReadsThePinnedPackage(t *testing.T) {
	port := newSchemaPort()
	k := upgradeKernel(port, nil, upgradeRegistry())
	doc, version, err := producerSchema(t.Context(), k, Target{Ref: Ref{Repo: awsRepo, Digest: "sha256:old"}, Cluster: "hub"})
	if err != nil || version != "1.14.0" || port.calls[0] != pkgOld+"|hub" || doc != nil {
		t.Fatalf("%s %s %v %v", doc, version, err, port.calls)
	}
	if _, _, err := producerSchema(t.Context(), k, Target{Ref: Ref{Repo: awsRepo, Digest: "sha256:none"}}); codeOf(err) != refusal.NotFound {
		t.Fatal(err)
	}
	bad := upgradeKernel(port, nil, (&fakeRegistry{}).add(producerAt("sha256:bad", []byte("kind: x"), nil)))
	if _, _, err := producerSchema(t.Context(), bad, Target{Ref: Ref{Repo: awsRepo, Digest: "sha256:bad"}}); err == nil {
		t.Fatal("a declaration that does not parse has no schema")
	}
	none := NewKernel(Options{})
	if _, err := none.producerSchemaOf(t.Context(), producer.Doc{Spec: producer.Spec{Type: producer.TypeProvider}}, nil, Target{}); err == nil ||
		!strings.Contains(err.Error(), "reads no producer package") {
		t.Fatal(err)
	}
}

func TestProducerSchemaHostedReadsItsFiles(t *testing.T) {
	xrd := `apiVersion: apiextensions.crossplane.io/v2
kind: CompositeResourceDefinition
metadata: {name: xpostgres.acme.io}
spec:
  group: acme.io
  names: {kind: XPostgres}
  versions:
    - name: v1
      served: true
      referenceable: true
      schema: {openAPIV3Schema: {properties: {spec: {properties: {storageGi: {type: integer}}}}}}
`
	k := NewKernel(Options{})
	d := producer.Doc{Version: "0.1.0", Spec: producer.Spec{Type: producer.TypeHosted, Hosted: &producer.Hosted{Base: "own", Files: []string{"xrd.yaml"}}}}
	s, err := k.producerSchemaOf(t.Context(), d, map[string][]byte{"xrd.yaml": []byte(xrd)}, Target{})
	if err != nil || s.Source != producer.ReadHosted || len(s.Fields) != 1 || s.Fields[0].Path != "spec.storageGi" {
		t.Fatalf("%+v %v", s, err)
	}
	d.Spec.Hosted = &producer.Hosted{Base: "chart", Files: []string{"chart/Chart.yaml", "chart/values.schema.json"}}
	s, err = k.producerSchemaOf(t.Context(), d, map[string][]byte{"chart/values.schema.json": []byte(`{"properties":{"replicas":{"type":"integer"}}}`)}, Target{})
	if err != nil || s.Source != producer.ReadHosted || len(s.Fields) != 1 || s.Fields[0].Path != "values.replicas" {
		t.Fatalf("%+v %v", s, err)
	}
	d.Spec.Hosted = nil
	if _, err := k.producerSchemaOf(t.Context(), d, nil, Target{}); err == nil {
		t.Fatal("a hosted producer with no files defines nothing")
	}
}
