package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// tagRegistry is mapRegistry with each repository's tags and the digest
// each repo:tag names.
type tagRegistry struct {
	mapRegistry
	tags    map[string][]string
	digests map[string]string
}

func (r tagRegistry) ListTags(_ context.Context, repo string) ([]string, error) {
	if t, ok := r.tags[repo]; ok {
		return t, nil
	}
	return nil, errors.New("no repository " + repo)
}

func (r tagRegistry) Resolve(_ context.Context, ref string) (string, error) {
	if d := r.digests[ref]; d != "" {
		return d, nil
	}
	return "", errors.New("no manifest " + ref)
}

// publishedOffering is a registry holding postgresql-shared 1.1.0 at c3
// (cnpgByDefault), the interface it implements and both adapters it binds.
func publishedOffering(t *testing.T) tagRegistry {
	t.Helper()
	served := cnpgByDefault(t, c3, cnpgFixture(t))
	o := *served.Offering
	o.Configurations = []contract.Configuration{{Name: "provisioning", Schema: "configuration/schema.json"}}
	bundleOf := func(b adapterkit.Bundle) *contract.Bundle {
		return &contract.Bundle{Contract: b.Contract, FS: filesMap(b.Files)}
	}
	return tagRegistry{
		mapRegistry: mapRegistry{
			"reg.example/postgresql-shared@" + c3: {Contract: &o, FS: served.OfferingFS},
			ifaceAt:                               bundleOf(kitFixture(t, "interface")),
			cnpgRepo + "@" + cnpgDigest:           bundleOf(cnpgFixture(t)),
			rdsRepo + "@" + rdsDigest:             bundleOf(kitFixture(t, "aws-rds")),
		},
		tags:    map[string][]string{"reg.example/postgresql-shared": {"latest", "1.0.0", "1.1.0", "1.2.0-rc.1"}},
		digests: map[string]string{"reg.example/postgresql-shared:1.1.0": c3},
	}
}

// TestRegistryInterfacesResolveThroughTheRegistry: the reader the
// promoter and every client build resolves an interface reference to the
// newest release of the offering the platform map names, read whole from
// the registry, and the adapter it binds in each environment.
func TestRegistryInterfacesResolveThroughTheRegistry(t *testing.T) {
	m := interfaceReader(cnpgByDefault(t, c3, cnpgFixture(t)), new([]string)).Map
	r := RegistryInterfaces(m, "", "oci://reg.example/", publishedOffering(t))
	for env, repo := range map[string]string{"staging": cnpgRepo, "production": rdsRepo} {
		to := ResolveInterfaces(t.Context(), ifaceConsumer(t), env, r)
		c := onlyChange(t, PlanProvision(ProvisionInput{Environment: env, Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: to}))
		if c.Adapter != repo || c.OfferingRepository != "oci://reg.example/postgresql-shared" || c.OfferingDigest != c3 {
			t.Fatalf("%s: %+v", env, c)
		}
	}
	// The recorder's intent reads the approved change's offering back.
	plan := &ProvisionPlan{Environment: "staging", Changes: []ProvisionChange{{Configuration: "database", OfferingRepository: "oci://reg.example/postgresql-shared", OfferingDigest: c3}}}
	if got := PlannedInterfaces(t.Context(), ifaceConsumer(t), plan, r.Resolve).ConfigRefs["database"]; got.Offering == nil || got.Err != nil {
		t.Fatalf("intent: %+v", got)
	}
}

// TestRegistryInterfacesUnknown: an offering with no release, or no
// platform map used, leaves the configuration unknown and says why.
func TestRegistryInterfacesUnknown(t *testing.T) {
	unpublished := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Interfaces: map[string]string{"postgresql": "postgresql-dedicated"}}}}
	for name, tc := range map[string]struct {
		m   *block.PlatformMap
		why string
		in  string
	}{
		"no release": {&unpublished, "", "reading the producers file of offering postgresql-dedicated: no repository reg.example/postgresql-dedicated"},
		"no map":     {nil, "the platform map could not be read: denied", "the platform map could not be read: denied"},
		"none":       {nil, "", "no platform map is published"},
	} {
		to := ResolveInterfaces(t.Context(), ifaceConsumer(t), "staging", RegistryInterfaces(tc.m, tc.why, "reg.example", publishedOffering(t)))
		p := PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: to})
		if len(p.Changes) != 0 || len(p.Unknown) != 1 || !strings.Contains(p.Unknown[0], tc.in) {
			t.Fatalf("%s: %+v", name, p)
		}
	}
}

// TestRegistryInterfacesOfferingUnpublished: an offering the platform map
// names that has no release, whose newest release does not resolve, does
// not read, or implements no interface leaves the configuration unknown
// and says why.
func TestRegistryInterfacesOfferingUnpublished(t *testing.T) {
	dedicated := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Interfaces: map[string]string{"postgresql": "postgresql-dedicated"}}}}
	const repo = "reg.example/postgresql-dedicated"
	standalone := *cnpgByDefault(t, c3, cnpgFixture(t)).Offering
	standalone.Service.Implements = nil
	standalone.Configurations = []contract.Configuration{{Name: "provisioning", Schema: "configuration/schema.json"}}
	for name, tc := range map[string]struct {
		edit func(*tagRegistry)
		in   string
	}{
		"no release": {func(r *tagRegistry) { r.tags[repo] = []string{"latest"} }, "no version of offering postgresql-dedicated is published in " + repo},
		"unresolved": {func(r *tagRegistry) { r.tags[repo] = []string{"1.0.0"} }, "no manifest " + repo + ":1.0.0"},
		"unreadable": {func(r *tagRegistry) { r.tags[repo], r.digests[repo+":1.0.0"] = []string{"1.0.0"}, c1 }, "postgresql-dedicated"},
		"implements none": {func(r *tagRegistry) {
			r.tags[repo], r.digests[repo+":1.0.0"] = []string{"1.0.0"}, c1
			r.mapRegistry[repo+"@"+c1] = &contract.Bundle{Contract: &standalone, FS: cnpgByDefault(t, c3, cnpgFixture(t)).OfferingFS}
		}, repo + "@" + c1 + " implements no interface"},
	} {
		reg := publishedOffering(t)
		tc.edit(&reg)
		to := ResolveInterfaces(t.Context(), ifaceConsumer(t), "staging", RegistryInterfaces(&dedicated, "", "reg.example", reg))
		p := PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: to})
		if len(p.Changes) != 0 || len(p.Unknown) != 1 || !strings.Contains(p.Unknown[0], tc.in) {
			t.Errorf("%s: %+v", name, p)
		}
	}
}

// TestInterfaceServedByAnotherMajor: an offering that implements another
// major of the interface the configuration references fails the target
// gate with AdapterInterfaceMismatch.
func TestInterfaceServedByAnotherMajor(t *testing.T) {
	served := cnpgByDefault(t, c3, cnpgFixture(t))
	iface := *served.Interface
	c := *iface.Contract
	c.Service.Version = "2.0.0"
	iface.Contract = &c
	served.Interface = &iface
	to := ResolveInterfaces(t.Context(), ifaceConsumer(t), "staging", interfaceReader(served, new([]string)))
	p := PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: to})
	in := PlanInput{Spec: OperationSpec{Params: Params{To: to.ContractRef}}, Stage: StageSpec{Environment: "staging"}, Running: to.ContractRef, To: to}
	if v := provisionTargetGate(in, p); v.Result != Fail || v.Citation["code"] != string(refusal.AdapterInterfaceMismatch) || !strings.Contains(v.Message, "another major") {
		t.Fatalf("%+v", v)
	}
}

// TestPlannedInterfacesUnplannedOrUnread: a configuration the approved
// plan renders no change for stays an unresolved interface reference, and
// one whose approved offering no longer reads carries why, under its own
// name.
func TestPlannedInterfacesUnplannedOrUnread(t *testing.T) {
	none := &ProvisionPlan{Environment: "staging"}
	if got := PlannedInterfaces(t.Context(), ifaceConsumer(t), none, func(context.Context, string) validation.ResolvedConfigRef {
		t.Fatal("an unplanned configuration was read")
		return validation.ResolvedConfigRef{}
	}).ConfigRefs["database"]; got.Offering != nil || got.Err != nil {
		t.Fatalf("%+v", got)
	}
	plan := &ProvisionPlan{Environment: "staging", Changes: []ProvisionChange{{Configuration: "database", OfferingRepository: "reg.example/postgresql-shared", OfferingDigest: c1}}}
	got := PlannedInterfaces(t.Context(), ifaceConsumer(t), plan, func(context.Context, string) validation.ResolvedConfigRef {
		return validation.ResolvedConfigRef{Name: "offering", Err: errors.New("registry down")}
	}).ConfigRefs["database"]
	if got.Name != "database" || got.Err == nil || got.Err.Error() != "registry down" {
		t.Fatalf("%+v", got)
	}
}

// TestResolveInterfacesUnreadableEnvironment: a revision whose environment
// file does not read is left as it is, read nothing for, and the plan says
// why.
func TestResolveInterfacesUnreadableEnvironment(t *testing.T) {
	to := ifaceConsumer(t)
	to.Bundle.FS = fstest.MapFS{"staging.yaml": {Data: []byte("database: [\n")}}
	var asked []string
	got := ResolveInterfaces(t.Context(), to, "staging", interfaceReader(cnpgByDefault(t, c3, cnpgFixture(t)), &asked))
	if len(asked) != 0 || got.ConfigRefs["database"].Offering != nil {
		t.Fatalf("asked %v, got %+v", asked, got.ConfigRefs["database"])
	}
	if p := PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: got}); len(p.Changes) != 0 || len(p.Unknown) == 0 {
		t.Fatalf("%+v", p)
	}
}
