package delivery

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

const pgSchema = `{"type":"object","additionalProperties":false,"properties":{
  "class":{"type":"string","enum":["small","large"],"x-pacto-tier":"contract"},
  "storageGi":{"type":"integer","x-pacto-tier":"tunable"},
  "version":{"type":"string","x-pacto-tier":"contract"},
  "labels":{"type":"object","x-pacto-tier":"tunable","additionalProperties":false,"properties":{"team":{"type":"string"},"tier":{"type":"string"}}}}}`

// offeringRef is what a configuration ref to the postgresql offering at
// digest resolved to: a stateful offering whose schema is schema.
func offeringRef(digest, schema string, stateful bool) validation.ResolvedConfigRef {
	o := &contract.Contract{Service: contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"}}
	if stateful {
		o.State = &contract.State{Type: contract.StateStateful}
	}
	fsys := fstest.MapFS{"configuration/schema.json": {Data: []byte(schema)}}
	ref := "oci://reg.example/offerings/postgresql@" + digest
	return validation.ResolvedConfigRef{Name: "database", Ref: ref, OfferingRef: ref,
		Provider: o, Offering: o, OfferingFS: fsys, ProviderFS: fsys, SchemaPath: "configuration/schema.json", Schema: compileSchema(schema)}
}

// compileSchema compiles schema as a bundle resolver does; nil when it does
// not parse.
func compileSchema(schema string) *jsonschema.Schema {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		return nil
	}
	c := jsonschema.NewCompiler()
	_ = c.AddResource("mem:///schema.json", doc)
	s, _ := c.Compile("mem:///schema.json")
	return s
}

// consumer is invoices with one configuration ref per name in refs and,
// for staging, the values file staging.yaml.
func consumer(digest, staging string, refs ...validation.ResolvedConfigRef) Revision {
	b := bundle("invoices", "0.3.0")
	b.Contract.PactoVersion = "2.6"
	b.Contract.Environments = []contract.Environment{{Name: "staging", File: "staging.yaml"}}
	b.FS = fstest.MapFS{"staging.yaml": {Data: []byte(staging)}}
	cr := validation.ConfigRefs{}
	for _, r := range refs {
		b.Contract.Configurations = append(b.Contract.Configurations, contract.Configuration{Name: r.Name, Ref: r.Ref,
			Values: map[string]any{"class": "small", "storageGi": 10, "version": "16"}})
		cr[r.Name] = r
	}
	return Revision{Digest: digest, ContractRef: "oci://reg.example/pactos/invoices@" + digest, Bundle: b, ConfigRefs: cr}
}

func planProvision(from, to Revision, snap *fleet.FleetSnapshot) ProvisionPlan {
	return PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing",
		Service: ServiceRef{Name: "invoices"}, From: from, To: to, Snapshot: snap})
}

func onlyChange(t *testing.T, p ProvisionPlan) ProvisionChange {
	t.Helper()
	if len(p.Changes) != 1 || len(p.Unknown) != 0 {
		t.Fatalf("want one change and no unknown, got %+v", p)
	}
	return p.Changes[0]
}

func TestResourceNameDeterministicAndBounded(t *testing.T) {
	a := ResourceName("", "invoices", "database", "staging")
	if a != "invoices-database-staging" || ResourceName("", "invoices", "database", "staging") != a {
		t.Fatalf("got %q", a)
	}
	long := ResourceName("", strings.Repeat("s", 40), strings.Repeat("c", 30), "Prod_EU")
	if len(long) != 63 || long != ResourceName("", strings.Repeat("s", 40), strings.Repeat("c", 30), "Prod_EU") {
		t.Fatalf("got %q (%d)", long, len(long))
	}
	if strings.ContainsAny(long, "_P") || strings.HasSuffix(long, "-") {
		t.Fatalf("not DNS-1123: %q", long)
	}
	if ResourceName("", strings.Repeat("s", 40), strings.Repeat("c", 30), "prod-eu") == ResourceName("", strings.Repeat("s", 40), strings.Repeat("c", 30), "prod-us") {
		t.Fatal("two long names that differ only at the end collide")
	}
}

func TestResourceNameIncludesDomainHash(t *testing.T) {
	a, b := ResourceName("reg.example/billing", "invoices", "database", "staging"), ResourceName("reg.example/sales", "invoices", "database", "staging")
	if a == b || !strings.HasPrefix(a, "invoices-database-staging-") || len(a) != len("invoices-database-staging-")+8 {
		t.Fatalf("got %q and %q", a, b)
	}
}

// TestResourceNameDashesNeverCollide: with no domain, orders-db/main and
// orders/db-main in one environment render two names.
func TestResourceNameDashesNeverCollide(t *testing.T) {
	a, b := ResourceName("", "orders-db", "main", "prod"), ResourceName("", "orders", "db-main", "prod")
	if a == b || !strings.HasPrefix(a, "orders-db-main-prod-") || !strings.HasPrefix(b, "orders-db-main-prod-") {
		t.Fatalf("got %q and %q", a, b)
	}
}

// TestClusterResourceNameIsUniquePerNamespace: the cluster-scoped name of
// a resource carries its namespace and a hash of namespace/name, so the
// splits a-b/c and a/b-c never collide, and a long one fits a label value.
func TestClusterResourceNameIsUniquePerNamespace(t *testing.T) {
	a, b := ClusterResourceName("a-b", "c"), ClusterResourceName("a", "b-c")
	if a == b || !strings.HasPrefix(a, "a-b-c-") || len(a) != len("a-b-c-")+8 || ClusterResourceName("a-b", "c") != a {
		t.Fatalf("got %q and %q", a, b)
	}
	long := ClusterResourceName(strings.Repeat("n", 40), strings.Repeat("r", 40))
	if len(long) != 63 || !strings.HasPrefix(long, strings.Repeat("n", 40)+"-") {
		t.Fatalf("got %q (%d)", long, len(long))
	}
}

func TestConnectionSecretNameIncludesEnvironment(t *testing.T) {
	to := consumer(c2, "", offeringRef(c3, pgSchema, true))
	staging := onlyChange(t, planProvision(Revision{}, to, nil))
	if staging.Name != "invoices-database-staging" || staging.Name == ResourceName("", "invoices", "database", "prod") {
		t.Fatalf("got %q", staging.Name)
	}
}

func TestResourceNamespaceIsStageNamespace(t *testing.T) {
	c := onlyChange(t, planProvision(Revision{}, consumer(c2, "", offeringRef(c3, pgSchema, true)), nil))
	if c.Namespace != "team-billing" {
		t.Fatalf("got %q", c.Namespace)
	}
}

func TestPlanProvisionCreate(t *testing.T) {
	p := planProvision(Revision{}, consumer(c2, "database:\n  storageGi: 20\n", offeringRef(c3, pgSchema, true)), nil)
	c := onlyChange(t, p)
	want := ProvisionChange{Action: ProvisionCreate, Namespace: "team-billing", Name: "invoices-database-staging", Configuration: "database",
		Offering: "postgresql", OfferingRepository: "oci://reg.example/offerings/postgresql", OfferingDigest: c3, Class: "small",
		Stateful: true, DeletionPolicy: DeletionOrphan}
	if !reflect.DeepEqual(c, want) || p.Environment != "staging" || p.Revision != "oci://reg.example/pactos/invoices@"+c2 {
		t.Fatalf("got %+v in %+v", c, p)
	}
}

func TestPlanProvisionUpdateListsFields(t *testing.T) {
	from := consumer(c1, "database:\n  storageGi: 20\n", offeringRef(c3, pgSchema, true))
	to := consumer(c2, "database:\n  storageGi: 30\n  labels: {team: billing}\n", offeringRef(c3, pgSchema, true))
	c := onlyChange(t, planProvision(from, to, nil))
	if c.Action != ProvisionUpdate || !slices.Equal(c.Fields, []string{"labels.team", "storageGi"}) || c.Destructive {
		t.Fatalf("got %+v", c)
	}
	if p := planProvision(from, from, nil); len(p.Changes) != 0 || len(p.Unknown) != 0 {
		t.Fatalf("an unchanged request plans %+v", p)
	}
}

func TestPlanProvisionClassChangeIsReplace(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, false))
	to := consumer(c2, "database:\n  class: large\n", offeringRef(c3, pgSchema, false))
	c := onlyChange(t, planProvision(from, to, nil))
	if c.Action != ProvisionReplace || c.Class != "large" || c.Destructive || c.DeletionPolicy != DeletionDelete {
		t.Fatalf("got %+v", c)
	}
}

func TestPlanProvisionContractTierChangeIsReplace(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, false))
	to := consumer(c2, "database:\n  version: \"17\"\n", offeringRef(c3, pgSchema, false))
	if c := onlyChange(t, planProvision(from, to, nil)); c.Action != ProvisionReplace || !slices.Equal(c.Fields, []string{"version"}) {
		t.Fatalf("got %+v", c)
	}
}

func TestPlanProvisionDropIsDelete(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	for name, to := range map[string]Revision{
		"reference dropped":  consumer(c2, ""),
		"dependency dropped": func() Revision { r := consumer(c2, ""); r.Bundle.Contract.Configurations = nil; return r }(),
	} {
		c := onlyChange(t, planProvision(from, to, nil))
		if c.Action != ProvisionDelete || !c.Destructive || c.DeletionPolicy != DeletionOrphan || c.OfferingDigest != c3 || c.Class != "small" {
			t.Errorf("%s: got %+v", name, c)
		}
	}
}

func TestProvisionShrinkIsDestructive(t *testing.T) {
	from := consumer(c1, "database:\n  storageGi: 50\n  class: large\n", offeringRef(c3, pgSchema, true))
	shrink := consumer(c2, "database:\n  storageGi: 20\n  class: large\n", offeringRef(c3, pgSchema, true))
	if c := onlyChange(t, planProvision(from, shrink, nil)); c.Action != ProvisionUpdate || !c.Destructive {
		t.Errorf("storage shrink: got %+v", c)
	}
	smaller := consumer(c2, "database:\n  storageGi: 50\n", offeringRef(c3, pgSchema, true))
	if c := onlyChange(t, planProvision(from, smaller, nil)); c.Action != ProvisionReplace || !c.Destructive {
		t.Errorf("large to small: got %+v", c)
	}
	grow := consumer(c2, "database:\n  storageGi: 80\n  class: large\n", offeringRef(c3, pgSchema, true))
	if c := onlyChange(t, planProvision(from, grow, nil)); c.Destructive {
		t.Errorf("a growth is not destructive: %+v", c)
	}
	statelessFrom := consumer(c1, "database:\n  storageGi: 50\n", offeringRef(c3, pgSchema, false))
	statelessTo := consumer(c2, "database:\n  storageGi: 20\n", offeringRef(c3, pgSchema, false))
	if c := onlyChange(t, planProvision(statelessFrom, statelessTo, nil)); c.Destructive {
		t.Errorf("a stateless shrink is not destructive: %+v", c)
	}
}

// TestProvisionQuantityShrinkIsDestructive: a quantity string that gets
// smaller and a value dropped on a stateful offering are shrinks; a larger
// quantity is not.
func TestProvisionQuantityShrinkIsDestructive(t *testing.T) {
	from := consumer(c1, "database:\n  storageGi: 100Gi\n  labels: {tier: gold}\n", offeringRef(c3, pgSchema, true))
	for name, values := range map[string]string{
		"quantity": "database:\n  storageGi: 20Gi\n  labels: {tier: gold}\n",
		"unit":     "database:\n  storageGi: 200Mi\n  labels: {tier: gold}\n",
		"dropped":  "database:\n  labels: {tier: gold}\n",
	} {
		if c := onlyChange(t, planProvision(from, consumer(c2, values, offeringRef(c3, pgSchema, true)), nil)); !c.Destructive {
			t.Errorf("%s: got %+v", name, c)
		}
	}
	grow := consumer(c2, "database:\n  storageGi: 1Ti\n  labels: {tier: gold}\n", offeringRef(c3, pgSchema, true))
	if c := onlyChange(t, planProvision(from, grow, nil)); c.Destructive {
		t.Errorf("a growth is not destructive: %+v", c)
	}
	if _, ok := quantity("fast"); ok {
		t.Error("a word is a quantity")
	}
	if n, ok := quantity("100"); !ok || n != 100 {
		t.Errorf("a bare number string: got %v %v", n, ok)
	}
	sized := func(values map[string]any, dflt any) *request {
		return &request{values: values, doc: map[string]any{"properties": map[string]any{"storageGi": map[string]any{"default": dflt}}}}
	}
	if !shrinks(&request{values: map[string]any{"storageGi": 100.0}}, &request{}, []string{"storageGi"}) {
		t.Error("a value set then dropped, with no default, is not a shrink")
	}
	if !shrinks(sized(nil, 10.0), sized(map[string]any{"storageGi": 5.0}, 10.0), []string{"storageGi"}) {
		t.Error("10 by default then 5 is not a shrink")
	}
	if shrinks(sized(map[string]any{"storageGi": 5.0}, 10.0), sized(nil, 10.0), []string{"storageGi"}) {
		t.Error("5 then 10 by default is a shrink")
	}
}

func TestPlanProvisionStatelessDeleteNotDestructive(t *testing.T) {
	c := onlyChange(t, planProvision(consumer(c1, "", offeringRef(c3, pgSchema, false)), consumer(c2, ""), nil))
	if c.Action != ProvisionDelete || c.Destructive || c.Stateful || c.DeletionPolicy != DeletionDelete {
		t.Fatalf("got %+v", c)
	}
}

func TestPlanProvisionKindFromReport(t *testing.T) {
	report := func(provider, ref string, verified bool, outcome evidence.Outcome, at time.Time) fleet.ProvisioningRecord {
		return fleet.ProvisioningRecord{Provider: provider, ExternalRef: ref, Verified: verified, Outcome: string(outcome), ObservedAt: at}
	}
	snap := &fleet.FleetSnapshot{GeneratedAt: now, Provisioning: []fleet.ProvisioningRecord{
		report("postgresql", "OldKind team-billing/a", true, evidence.Observed, now.Add(-time.Hour)),
		report("postgresql", "PostgreSQLInstance team-billing/b", true, evidence.Observed, now.Add(-time.Minute)),
		report("postgresql", "Unverified team-billing/c", false, evidence.Observed, now),
		report("postgresql", "Refused team-billing/c", true, evidence.Insufficient, now),
		report("postgresql", "Stale team-billing/c", true, evidence.Observed, now.Add(-30*24*time.Hour)),
		report("postgresql", "", true, evidence.Observed, now),
		report("redis", "Redis team-billing/c", true, evidence.Observed, now),
	}}
	to := consumer(c2, "", offeringRef(c3, pgSchema, true))
	if c := onlyChange(t, planProvision(Revision{}, to, snap)); c.Kind != "PostgreSQLInstance" {
		t.Errorf("got kind %q", c.Kind)
	}
	if c := onlyChange(t, planProvision(Revision{}, to, &fleet.FleetSnapshot{GeneratedAt: now})); c.Kind != "" {
		t.Errorf("no report: got kind %q", c.Kind)
	}
}

func TestPlanProvisionUnreadableSideIsUnknown(t *testing.T) {
	good := consumer(c2, "", offeringRef(c3, pgSchema, true))
	badFile := consumer(c2, "", offeringRef(c3, pgSchema, true))
	badFile.Bundle.FS = fstest.MapFS{}
	badValues := consumer(c2, "- not a map\n", offeringRef(c3, pgSchema, true))
	scalar := consumer(c2, "database: 3\n", offeringRef(c3, pgSchema, true))
	broken := offeringRef(c3, pgSchema, true)
	broken.Offering, broken.Err = nil, errFake("registry down")
	badSchema := consumer(c2, "", offeringRef(c3, `{`, true))
	for name, c := range map[string]struct {
		from, to Revision
		unknown  string
	}{
		"unread to":         {Revision{}, Revision{Digest: c2, Err: "registry down"}, "the revision sha256:222222222222… could not be read: registry down"},
		"unread from":       {Revision{Digest: c1}, good, "the revision sha256:111111111111… could not be read"},
		"no file":           {Revision{}, badFile, "cannot read the values of environment staging"},
		"bad values":        {Revision{}, badValues, "cannot read the values of environment staging"},
		"scalar values":     {Revision{}, scalar, "the values of configuration database in staging are not an object"},
		"unresolved ref":    {good, consumer(c2, "", broken), "registry down"},
		"unreadable schema": {Revision{}, badSchema, "cannot read the schema configuration/schema.json of offering postgresql"},
	} {
		p := planProvision(c.from, c.to, nil)
		if len(p.Unknown) == 0 || !strings.HasPrefix(p.Unknown[0], c.unknown) {
			t.Errorf("%s: got %+v", name, p)
		}
		if name != "unreadable schema" && len(p.Changes) != 0 {
			t.Errorf("%s: an unknown side plans nothing, got %+v", name, p.Changes)
		}
	}
}

type errFake string

func (e errFake) Error() string { return string(e) }

func TestPlanProvisionTooLarge(t *testing.T) {
	var refs []validation.ResolvedConfigRef
	for i := range MaxProvisionChanges + 2 {
		r := offeringRef(c3, pgSchema, false)
		r.Name = "db" + string(rune('a'+i))
		refs = append(refs, r)
	}
	p := planProvision(Revision{}, consumer(c2, "", refs...), nil)
	if len(p.Changes) != MaxProvisionChanges || len(p.Unknown) != 1 || !strings.HasPrefix(p.Unknown[0], string(refusal.ProvisionTooLarge)+": 22 changes") {
		t.Fatalf("got %d changes, unknown %v", len(p.Changes), p.Unknown)
	}
}

func TestPlanProvisionOfferingDigestChangeIsPlanned(t *testing.T) {
	from := consumer(c1, "", offeringRef(c3, pgSchema, true))
	if c := onlyChange(t, planProvision(from, consumer(c2, "", offeringRef(dC, pgSchema, true)), nil)); c.Action != ProvisionUpdate ||
		!slices.Equal(c.Fields, []string{"offering"}) || c.OfferingDigest != dC || c.Destructive {
		t.Errorf("new digest: got %+v", c)
	}
	both := consumer(c2, "database:\n  storageGi: 30\n", offeringRef(dC, pgSchema, true))
	if c := onlyChange(t, planProvision(from, both, nil)); c.Action != ProvisionUpdate || !slices.Equal(c.Fields, []string{"offering", "storageGi"}) {
		t.Errorf("new digest and values: got %+v", c)
	}
	dropped := strings.Replace(pgSchema, `["small","large"]`, `["large"]`, 1)
	if c := onlyChange(t, planProvision(from, consumer(c2, "", offeringRef(dC, dropped, true)), nil)); c.Action != ProvisionReplace || !c.Destructive {
		t.Errorf("class dropped: got %+v", c)
	}
	tier := strings.Replace(pgSchema, `"version":{"type":"string"`, `"version":{"type":"string","pattern":"^1"`, 1)
	if c := onlyChange(t, planProvision(from, consumer(c2, "", offeringRef(dC, tier, false)), nil)); c.Action != ProvisionReplace {
		t.Errorf("contract-tier node changed: got %+v", c)
	}
	added := strings.Replace(pgSchema, `["small","large"]`, `["small","large","xl"]`, 1)
	if c := onlyChange(t, planProvision(from, consumer(c2, "", offeringRef(dC, added, true)), nil)); c.Action != ProvisionUpdate {
		t.Errorf("class added: got %+v", c)
	}
}

func TestRunningRevisionFromPactoPointer(t *testing.T) {
	stage := StageObject{Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}, Status: StageStatus{Pointer: dA}}
	stage.Metadata.Namespace = "team-billing"
	pointer := Revision{Digest: dA, ContractRef: "oci://reg.example/pactos/invoices@" + c1}
	for _, applier := range []*ApplierStatus{nil, {State: ApplierAdopted}, {State: ApplierUnmanaged}} {
		stage.Status.Applier = applier
		if ref, why := RunningRevision(stage, pointer, nil); ref != pointer.ContractRef || why != "" {
			t.Errorf("applier %+v: got %q %q", applier, ref, why)
		}
	}
	if ref, why := RunningRevision(stage, Revision{Digest: dA, Err: "registry down"}, nil); ref != "" || !strings.Contains(why, "registry down") {
		t.Errorf("unread pointer: got %q %q", ref, why)
	}
}

func labelledPacto(name, ns, env, service, resolved, digest string) PactoView {
	var p PactoView
	p.Metadata.Namespace, p.Metadata.Name = ns, name
	p.Metadata.Labels = map[string]string{EnvironmentLabel: env}
	p.Status.Contract = &ContractInfoView{ServiceName: service, ResolvedRef: resolved}
	if digest != "" {
		p.Status.EvaluatedRevision = &EvaluatedView{ContractDigest: digest}
	}
	return p
}

func TestRunningRevisionFromLabelledPacto(t *testing.T) {
	stage := StageObject{Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"},
		Status: StageStatus{Pointer: dA, Applier: &ApplierStatus{State: "Conflict"}}}
	stage.Metadata.Namespace = "team-billing"
	pactos := []PactoView{
		labelledPacto("invoices", "team-billing", "staging", "invoices", "oci://reg.example/pactos/invoices@"+c1, c2),
		labelledPacto("invoices", "team-billing", "staging", "invoices", "oci://reg.example/pactos/invoices@"+c2, c2),
		labelledPacto("invoices", "other", "staging", "invoices", "oci://reg.example/pactos/invoices@"+c3, c3),
		labelledPacto("invoices", "team-billing", "prod", "invoices", "oci://reg.example/pactos/invoices@"+c3, c3),
		labelledPacto("billing", "team-billing", "staging", "billing", "oci://reg.example/pactos/billing@"+c3, c3),
	}
	pactos = append(pactos, PactoView{})
	if ref, why := RunningRevision(stage, Revision{}, pactos); ref != "oci://reg.example/pactos/invoices@"+c2 || why != "" {
		t.Fatalf("got %q %q", ref, why)
	}
	// The operator's resolvedRef carries no scheme: the ref reads as the
	// pointer path names it.
	pactos = []PactoView{labelledPacto("invoices", "team-billing", "staging", "invoices", "reg.example/pactos/invoices@"+c2, c2)}
	if ref, why := RunningRevision(stage, Revision{}, pactos); ref != "oci://reg.example/pactos/invoices@"+c2 || why != "" {
		t.Fatalf("scheme-less resolvedRef: got %q %q", ref, why)
	}
	// Nor a tag: a Pacto that names its bundle by version reads the same.
	pactos = []PactoView{labelledPacto("invoices", "team-billing", "staging", "invoices", "reg.example/pactos/invoices:1.4.0", c2)}
	if ref, why := RunningRevision(stage, Revision{}, pactos); ref != "oci://reg.example/pactos/invoices@"+c2 || why != "" {
		t.Fatalf("tagged resolvedRef: got %q %q", ref, why)
	}
}

func TestRunningRevisionDisagreementIsUnknown(t *testing.T) {
	stage := StageObject{Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}}
	stage.Metadata.Namespace = "team-billing"
	for name, c := range map[string]struct {
		pactos []PactoView
		why    string
	}{
		"none": {nil, "no Pacto of invoices labelled with environment staging in namespace team-billing reports an evaluated revision"},
		"disagree": {[]PactoView{
			labelledPacto("a", "team-billing", "staging", "invoices", "oci://reg.example/pactos/invoices@"+c1, c1),
			labelledPacto("b", "team-billing", "staging", "invoices", "oci://reg.example/pactos/invoices@"+c2, c2),
		}, "the Pactos of invoices in staging disagree on the running revision"},
		"one unevaluated": {[]PactoView{
			labelledPacto("a", "team-billing", "staging", "invoices", "oci://reg.example/pactos/invoices@"+c1, c1),
			labelledPacto("b", "team-billing", "staging", "invoices", "oci://reg.example/pactos/invoices@"+c1, ""),
		}, "Pacto team-billing/b of invoices has not evaluated a revision yet"},
	} {
		if ref, why := RunningRevision(stage, Revision{}, c.pactos); ref != "" || !strings.HasPrefix(why, c.why) {
			t.Errorf("%s: got %q %q", name, ref, why)
		}
	}
}

func TestProvisionChangeHasNoFreeFormValues(t *testing.T) {
	anyMap := reflect.TypeFor[map[string]any]()
	for _, typ := range []reflect.Type{reflect.TypeFor[ProvisionChange](), reflect.TypeFor[ProvisionPlan]()} {
		for f := range typ.Fields() {
			if f.Type == anyMap || f.Type.Kind() == reflect.Interface {
				t.Errorf("%s.%s holds free-form values", typ.Name(), f.Name)
			}
		}
	}
}

// TestRunningRevisionRetiringRunsNothing: on a Stage whose environment
// retires nothing runs, so a provision plans every resource for delete.
func TestRunningRevisionRetiringRunsNothing(t *testing.T) {
	stage := StageObject{Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}, Status: StageStatus{Pointer: dA}}
	stage.Metadata.Annotations = map[string]string{RetiringSinceAnnotation: "2026-11-20T00:00:00Z"}
	if ref, why := RunningRevision(stage, Revision{Digest: dA, ContractRef: "oci://reg.example/pactos/invoices@" + c1}, nil); ref != "" || why != "" {
		t.Fatalf("got %q %q", ref, why)
	}
}

// TestPlanProvisionReadsOnlyItsEnvironment: planning one environment reads
// that environment's file only, so another environment's unreadable file
// (here a bundle with no files at all) neither panics nor makes it unknown.
func TestPlanProvisionReadsOnlyItsEnvironment(t *testing.T) {
	to := consumer(c2, "", offeringRef(c3, pgSchema, true))
	to.Bundle.Contract.Environments = append(to.Bundle.Contract.Environments, contract.Environment{Name: "prod", File: "prod.yaml"})
	to.Bundle.FS = nil
	to.Bundle.Contract.Environments[0].File = ""
	if c := onlyChange(t, planProvision(Revision{}, to, nil)); c.Configuration != "database" {
		t.Errorf("got %+v", c)
	}
}

// TestDeletionPolicyAdoption: a provision of an offering that adopts what
// already runs is kept on delete whatever its state type; a created one is
// kept only when stateful.
func TestDeletionPolicyAdoption(t *testing.T) {
	adopts, observed := &producer.Binding{Adopts: true}, &producer.Binding{Observed: &producer.Observed{Name: "pg", Detection: "d"}}
	for _, tc := range []struct {
		name string
		r    request
		want string
	}{
		{"adopted stateless", request{binding: adopts}, DeletionOrphan},
		{"adopted stateful", request{binding: adopts, stateful: true}, DeletionOrphan},
		{"observed stateless", request{binding: observed}, DeletionOrphan},
		{"created stateless", request{binding: &producer.Binding{}}, DeletionDelete},
		{"created with no producers file", request{}, DeletionDelete},
		{"created stateful", request{stateful: true}, DeletionOrphan},
	} {
		if c, _ := classifyChange(nil, &tc.r); c.DeletionPolicy != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, c.DeletionPolicy, tc.want)
		}
	}
}

// TestInterfacePortsFillTheRoutePort: a route's port derives from the
// interface it names: the sibling x-pacto-interface names takes that
// interface's port, over a port the values set; a name no interface with a
// port answers, an unset field and a field with no keyword set nothing.
func TestInterfacePortsFillTheRoutePort(t *testing.T) {
	doc := map[string]any{"properties": map[string]any{
		"interface": map[string]any{"x-pacto-interface": "port"}, "host": map[string]any{}}}
	ifaces := []contract.Interface{{Name: "api", Port: 9090}, {Name: "docs"}}
	for name, tc := range map[string]struct {
		values map[string]any
		port   any
	}{
		"named":   {map[string]any{"interface": "api", "port": 8080}, 9090},
		"no port": {map[string]any{"interface": "docs", "port": 8080}, 8080},
		"unset":   {map[string]any{"host": "a.b"}, nil},
	} {
		interfacePorts(tc.values, doc, ifaces)
		if tc.values["port"] != tc.port {
			t.Errorf("%s: port %v, want %v", name, tc.values["port"], tc.port)
		}
	}
}

// servingStack is lgtmStack with lgtm implementing an interface that
// serves otlp over grpc on 4317 through the route ingest.route names.
func servingStack() Revision {
	rev := composed(c2, lgtmStack)
	r := rev.ConfigRefs["lgtm"]
	r.Interface = &adapterkit.Bundle{Contract: &contract.Contract{Interface: &contract.CanonicalInterface{
		Serves: []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Route: "ingest.route"}, {Name: "spare", Port: 80}}}}}
	rev.ConfigRefs["lgtm"] = r
	return rev
}

// TestPartRouteRendersBackendFromServes: the route lgtm's serves[otlp]
// names sends to lgtm's claim on the served port.
func TestPartRouteRendersBackendFromServes(t *testing.T) {
	reqs, unknown := provisionRequests(servingStack(), "staging")
	want := map[string]any{"claim": ResourceName("", "invoices", "lgtm", "staging"), "serves": "otlp", "port": 4317}
	if got := reqs["ingest-route"].values; !reflect.DeepEqual(got["backend"], want) || got["port"] != 4317 || unknown != nil {
		t.Fatalf("got %+v %v", got, unknown)
	}
	if _, set := reqs["ui-route"].values["backend"]; set {
		t.Fatalf("a route no serves entry names: %+v", reqs["ui-route"].values)
	}
}

// TestPartRouteBackendNamesTheHeadAsPlanned: the claim a part route sends
// to is the name the plan gives the head, from the Stage's service
// identity, even when the contract names another domain.
func TestPartRouteBackendNamesTheHeadAsPlanned(t *testing.T) {
	to := servingStack()
	to.Bundle.Contract.Service.Domain = "platform"
	var head string
	for _, c := range planProvision(Revision{}, to, nil).Changes {
		if c.Configuration == "lgtm" {
			head = c.Name
		}
	}
	reqs, _ := stageRequests(to, ServiceRef{Name: "invoices"}, "staging")
	if got := reqs["ingest-route"].values["backend"].(map[string]any)["claim"]; head == "" || got != head {
		t.Fatalf("backend claim %v, planned head %q", got, head)
	}
	if reqs, _ := stageRequests(Revision{Digest: c2}, ServiceRef{Name: "invoices"}, "staging"); reqs != nil {
		t.Fatalf("an unreadable revision: %+v", reqs)
	}
}

// TestHeadRouteKeepsInterfacePorts: a route that is no part takes its port
// from the interface it names, with no backend, even one it wrote itself.
func TestHeadRouteKeepsInterfacePorts(t *testing.T) {
	rev := composed(c2, map[string]map[string]any{"route": {"interface": "api", "backend": map[string]any{"claim": "other", "serves": "x", "port": 1}}})
	rev.Bundle.Contract.Interfaces = []contract.Interface{{Name: "api", Port: 8080}}
	reqs, _ := provisionRequests(rev, "staging")
	if got := reqs["route"].values; got["port"] != 8080 || got["backend"] != nil {
		t.Fatalf("got %+v", got)
	}
}

// TestUseNamedBackendStays: a use called backend (a string) is no route
// backend and renders as written.
func TestUseNamedBackendStays(t *testing.T) {
	reqs, _ := provisionRequests(composed(c2, map[string]map[string]any{"telemetry": {"backend": "obs-platform"}}), "staging")
	if got := reqs["telemetry"].values["backend"]; got != "obs-platform" {
		t.Fatalf("got %v", got)
	}
}

// TestProvisionTooLargeNamesTheOriginGoldenPath: a service created from a
// golden path that outgrows a plan is told to create another service from
// that golden path; one with no origin is not.
func TestProvisionTooLargeNamesTheOriginGoldenPath(t *testing.T) {
	var refs []validation.ResolvedConfigRef
	for i := range MaxProvisionChanges + 2 {
		r := offeringRef(c3, pgSchema, false)
		r.Name = "db" + string(rune('a'+i))
		refs = append(refs, r)
	}
	to := consumer(c2, "", refs...)
	to.Bundle.Contract.Service.Origin = &contract.Origin{Ref: "oci://ghcr.io/acme/templates/observability-stack:1.0.0", Digest: "sha256:x"}
	p := planProvision(Revision{}, to, nil)
	if len(p.Unknown) != 1 || !strings.Contains(p.Unknown[0], "22 changes") ||
		!strings.HasSuffix(p.Unknown[0], "; create another service from the observability-stack golden path") {
		t.Fatalf("%v", p.Unknown)
	}
}
