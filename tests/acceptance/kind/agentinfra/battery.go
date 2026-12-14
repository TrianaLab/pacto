package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// The refusal battery is planned from the cross-layer conformance table
// (pkg/block/testdata/conformance.yaml): every row whose kind cell names a
// code runs, at each layer the agent or the cluster reaches, with the row's
// fixture rendered into what the harness publishes as CI would. No code is
// listed here: a row added to the table with a kind cell runs, or the plan
// fails naming it.

// The layers a row is reached at.
const (
	layerMCP       = "mcp"
	layerGate      = "gate"
	layerAdmission = "admission"
)

// The tools the agent reaches the MCP layer with on the dashboard's /mcp,
// where pacto_block_plan answers a draft that waits for a person: the
// values check and the offering's own suite.
const (
	toolBlockCheck = "pacto_block_check"
	toolBlockTest  = "pacto_block_test"
)

// The published offerings every battery consumes: the table's pg fixture,
// signed by CI (accepted), and a copy nobody signed.
const (
	offeringPG         = "pg"
	offeringUnaccepted = "pg-unaccepted"
)

// The crafted invoices revisions, published by CI before the agent runs and
// promoted in this order. The held provision (an unpinned reference asks a
// person) comes last: the promoter raises no provision while one is open.
const (
	revisionParameters  = "0.3.0"
	revisionEnvironment = "0.4.0"
	revisionRaw         = "0.5.0"
	revisionUnpinned    = "0.6.0"
	// revisionSpace holds the environment values outside an offering's
	// parameter space: the promote's pacto.environment refuses them
	// (delivery.PromoteRefuses), so they never land for the provision gate.
	revisionSpace = "0.7.0"
	// atProvision: the promote lands and the provision the promoter raises
	// refuses; atPromote: the promote itself refuses.
	atProvision = "provision"
	atPromote   = "promote"
)

// conformanceRow is one row of the table, as the battery reads it.
type conformanceRow struct {
	Name, Fixture, MCP, Plan, Admission, Kind string
}

// reach is how one layer of a row is reached.
type reach struct {
	Layer string
	// Tool and Ref (a placeholder, @ref:<offering>@ or @tag:<offering>@)
	// with Values and Envs: the agent's call at the MCP layer.
	Tool, Ref string
	Values    map[string]any
	Envs      map[string]map[string]any
	// Revision: the crafted invoices version a gate row is judged in.
	Revision string
}

// kindCase is one row the battery runs: how each layer is reached, and the
// layers the cluster cannot reach, each with why.
type kindCase struct {
	Row     conformanceRow
	Reaches []reach
	Skipped []string
}

// offeringFixture is an offering the harness publishes: its folder under
// the table's fixtures, the name it is published as and whether CI signs it.
type offeringFixture struct {
	Fixture, Name string
	Signed        bool
}

// consumerConfig is one configuration of a crafted revision.
type consumerConfig struct {
	Name     string         `json:"name"`
	Ref      string         `json:"ref"`
	Required bool           `json:"required"`
	Values   map[string]any `json:"values,omitempty"`
}

// revision is one crafted invoices revision: its configurations, the values
// its declared environment gives them and where it refuses.
type revision struct {
	Version, At string
	// Environment is the environment it declares (staging, the Stage's,
	// unless the row is about one it does not declare).
	Environment string
	Configs     []consumerConfig
	EnvValues   map[string]any
	// RawXR puts a raw PostgreSQL XR into its deploy artifact.
	RawXR bool
}

// battery is the planned battery.
type battery struct {
	Cases []kindCase
	NA    []conformanceRow
	// Elsewhere are the rows with a kind code another phase runs (elsewhere).
	Elsewhere []conformanceRow
	Offerings []offeringFixture
	Revisions []*revision
}

// unreachable are the layers a row's table cell names a code for that the
// cluster cannot reach, by row name and layer, with why.
var unreachable = map[string]map[string]string{
	"unknown environment":  {layerMCP: "a golden path's planner answers it, and the battery's MCP layer reads with the values check and the suite, which run no golden path's planner"},
	"default out of range": {layerGate: "the provision gate judges a consumer's values, never an offering's own defaults; pacto_block_test answers it"},
	"offering not accepted": {layerMCP: "the dashboard's block kernel reads no installation facts, so pacto_block_check cannot tell who accepted an offering; " +
		"the consumable read leaves it out (checked before the battery)"},
}

// elsewhere are the rows another phase runs, by row name: a wrapped
// workload's render is compared after it is provisioned, which the wrap
// phase does on its own Stage; an offering is in use only once the happy
// path provisioned invoices on it, and agent-infra.sh's phase_happy then
// deletes it as a person (over HTTP pacto_block_plan drafts only). The
// producer, restore, environment offering, source and cluster-member rows
// are not the offering path's: the kind suite each value names runs them.
// A gate is no offering's: the baseline phase plans it as the agent and as
// a person.
var elsewhere = map[string]string{wrapRow: phaseWrap, offeringInUseRow: "happy", "gate declaration open": "baseline",
	"producer package not digest pinned":     "producer-install.sh",
	"producer resource not allowed":          "producer-install.sh",
	"producer change on a production member": "producer-install.sh",
	"producer publisher not trusted":         "producer-install.sh",
	"producer not installed on a member":     "producer-member.sh",
	"restore over a non-empty namespace":     "scenarios/idp-starter.yaml",
	"restore into another namespace":         "scenarios/idp-starter.yaml",
	"golden path upgrade conflict":           "scenarios/idp-starter.yaml",
	"adapter not conformant":                 "scenarios/brownfield-crossplane.yaml",
	"provider config missing":                "scenarios/environment-offerings-refusals.yaml",
	"static credentials refused":             "scenarios/environment-offerings-refusals.yaml",
	"environment delete needs a person":      "scenarios/environment-offerings-refusals.yaml",
	"applier overlap":                        "scenarios/idp-share-blocks.yaml",
	"member in use":                          "producer-member.sh",
	"overlay adds a property":                "scenarios/idp-share-blocks.yaml",
	"overlay loosens a tier":                 "scenarios/idp-share-blocks.yaml",
	"untrusted publisher":                    "scenarios/idp-share-blocks.yaml",
	"setting needs a person":                 "scenarios/adoption-argocd.yaml",
	// The namespace editor's hand-written Stage and Pacto are no offering's.
	"stage written outside its block":          "scenarios/security-attacks.yaml",
	"pacto resource written outside its block": "scenarios/security-attacks.yaml",
	"settings owned by GitOps":                 "scenarios/adoption-argocd.yaml",
	// B's overlay narrows sizeGi below A's maximum (STEP 6, same_codes).
	"value inside the publisher range and outside the overlay": "scenarios/idp-share-blocks.yaml",
}

// offeringInUseRow is the conformance row phase_happy runs.
const offeringInUseRow = "offering in use"

// isCode reports whether a table cell names a code.
func isCode(cell string) bool {
	return cell != "" && cell != "n/a" && !strings.HasPrefix(cell, "pending")
}

// readTable reads the table's rows.
func readTable(path string) ([]conformanceRow, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the harness names the table
	if err != nil {
		return nil, err
	}
	var doc struct{ Rows []conformanceRow }
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(doc.Rows) == 0 {
		return nil, fmt.Errorf("%s holds no rows", path)
	}
	return doc.Rows, nil
}

// fixture is what the battery reads of a fixture folder: whether it is an
// offering, and the values its one configuration sets inline and in its
// production file.
type fixture struct {
	Offering   bool
	Ref        string
	Values     map[string]any
	Production map[string]any
}

func readFixture(dir string) (fixture, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml")) //nolint:gosec // a folder of the table
	if err != nil {
		return fixture{}, err
	}
	var c struct {
		Service struct {
			Offering string
		}
		Configurations []struct {
			Ref    string
			Values map[string]any
		}
	}
	if err := contract.DecodeYAML(raw, &c); err != nil {
		return fixture{}, fmt.Errorf("%s: %w", dir, err)
	}
	f := fixture{Offering: c.Service.Offering != ""}
	if f.Offering {
		return f, nil
	}
	if len(c.Configurations) != 1 {
		return f, fmt.Errorf("%s: a consumer fixture holds one configuration, it holds %d", dir, len(c.Configurations))
	}
	f.Ref, f.Values = c.Configurations[0].Ref, c.Configurations[0].Values
	env, err := os.ReadFile(filepath.Join(dir, "environments", "production.yaml")) //nolint:gosec // a folder of the table
	switch {
	case errors.Is(err, os.ErrNotExist):
		return f, nil
	case err != nil:
		return f, err
	}
	var values map[string]map[string]any
	if err := contract.DecodeYAML(env, &values); err != nil {
		return f, fmt.Errorf("%s: %w", dir, err)
	}
	f.Production = values["database"]
	return f, nil
}

// planBattery plans the battery from the table at path. A row whose kind
// cell names a code the battery cannot reach, or whose kind code differs
// from the code the table gives a layer it is reached at, fails the plan.
func planBattery(path string) (battery, error) {
	rows, err := readTable(path)
	if err != nil {
		return battery{}, err
	}
	b := battery{Offerings: []offeringFixture{{Fixture: offeringPG, Name: offeringPG, Signed: true}, {Fixture: offeringPG, Name: offeringUnaccepted}}}
	revs := map[string]*revision{
		revisionParameters:  {Version: revisionParameters, At: atProvision, Environment: "staging", EnvValues: map[string]any{}},
		revisionEnvironment: {Version: revisionEnvironment, At: atProvision, Environment: "production"},
		revisionRaw:         {Version: revisionRaw, At: atPromote, Environment: "staging", RawXR: true},
		revisionUnpinned:    {Version: revisionUnpinned, At: atProvision, Environment: "staging"},
		revisionSpace:       {Version: revisionSpace, At: atPromote, Environment: "staging", EnvValues: map[string]any{}},
	}
	var errs []error
	for _, row := range rows {
		switch {
		case !isCode(row.Kind):
			b.NA = append(b.NA, row)
			continue
		case elsewhere[row.Name] != "":
			b.Elsewhere = append(b.Elsewhere, row)
			continue
		}
		kc, err := b.plan(row, filepath.Join(filepath.Dir(path), "conformance"), revs)
		if err == nil {
			err = kc.matchesTable()
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		b.Cases = append(b.Cases, kc)
	}
	for _, v := range []string{revisionParameters, revisionEnvironment, revisionRaw, revisionSpace, revisionUnpinned} {
		if rev := revs[v]; len(rev.Configs) > 0 || rev.RawXR && b.reaches(v) {
			b.Revisions = append(b.Revisions, rev)
		}
	}
	return b, errors.Join(errs...)
}

// reaches reports whether a case is judged in revision v.
func (b *battery) reaches(v string) bool {
	return slices.ContainsFunc(b.Cases, func(c kindCase) bool {
		return slices.ContainsFunc(c.Reaches, func(r reach) bool { return r.Revision == v })
	})
}

// plan is how row is reached; dir holds the table's fixtures.
func (b *battery) plan(row conformanceRow, dir string, revs map[string]*revision) (kindCase, error) {
	kc := kindCase{Row: row}
	if row.Fixture == "" {
		return kc, b.planByCode(&kc, revs)
	}
	f, err := readFixture(filepath.Join(dir, row.Fixture))
	if err != nil {
		return kc, err
	}
	switch {
	case f.Offering:
		b.Offerings = append(b.Offerings, offeringFixture{Fixture: row.Fixture, Name: row.Fixture, Signed: true})
		kc.add(layerMCP, reach{Layer: layerMCP, Tool: toolBlockTest, Ref: "@ref:" + row.Fixture + "@"})
		kc.addConfig(layerGate, revs[revisionParameters], consumerConfig{Name: row.Fixture, Ref: "@ref:" + row.Fixture + "@"}, nil)
	case strings.HasPrefix(f.Ref, "oci://") && !strings.Contains(f.Ref, "@"):
		// A tag with no digest: the gate holds it for a person.
		kc.add(layerMCP, reach{Layer: layerMCP, Tool: toolBlockCheck, Ref: "@tag:" + offeringPG + "@", Values: f.Values})
		kc.addConfig(layerGate, revs[revisionUnpinned], consumerConfig{Name: "database", Ref: "@tag:" + offeringPG + "@", Values: f.Values}, nil)
	default:
		var envs map[string]map[string]any
		if f.Production != nil {
			envs = map[string]map[string]any{"production": f.Production}
		}
		kc.add(layerMCP, reach{Layer: layerMCP, Tool: toolBlockCheck, Ref: "@ref:" + offeringPG + "@", Values: f.Values, Envs: envs})
		// The promote's pacto.environment judges only the values an
		// environment gives: a row whose fixture sets none lands for the
		// provision gate.
		rev := revs[revisionParameters]
		if delivery.PromoteRefuses(row.Kind) && f.Production != nil {
			rev = revs[revisionSpace]
		}
		kc.addConfig(layerGate, rev, consumerConfig{Name: row.Fixture, Ref: "@ref:" + offeringPG + "@", Values: f.Values}, f.Production)
	}
	return kc, nil
}

// planByCode is how a row with no fixture is reached, by its kind code.
func (b *battery) planByCode(kc *kindCase, revs map[string]*revision) error {
	region := map[string]any{"region": "eu"}
	switch kc.Row.Kind {
	case "OfferingNotAccepted":
		kc.add(layerMCP, reach{Layer: layerMCP, Tool: toolBlockCheck, Ref: "@ref:" + offeringUnaccepted + "@", Values: region})
		kc.addConfig(layerGate, revs[revisionParameters], consumerConfig{Name: "unaccepted", Ref: "@ref:" + offeringUnaccepted + "@", Values: region}, nil)
	case "EnvironmentNotDeclared":
		kc.add(layerMCP, reach{})
		kc.addConfig(layerGate, revs[revisionEnvironment], consumerConfig{Name: "database", Ref: "@ref:" + offeringPG + "@", Values: region}, nil)
	case "RawInfraInArtifact":
		kc.add(layerGate, reach{Layer: layerGate, Revision: revisionRaw})
	case "WrittenOutsideBlock":
		kc.add(layerAdmission, reach{Layer: layerAdmission})
	default:
		return fmt.Errorf("row %q names %s in its kind cell, and the battery has no way to reach it with no fixture", kc.Row.Name, kc.Row.Kind)
	}
	if len(kc.Reaches) == 0 {
		return fmt.Errorf("row %q names %s in its kind cell, and every layer it names is out of the cluster's reach", kc.Row.Name, kc.Row.Kind)
	}
	return nil
}

// cell is the code the table gives row at layer.
func (r conformanceRow) cell(layer string) string {
	return map[string]string{layerMCP: r.MCP, layerGate: r.Plan, layerAdmission: r.Admission}[layer]
}

// add adds r for layer when the table names a code there and the cluster
// reaches it, else records why it is skipped.
func (kc *kindCase) add(layer string, r reach) {
	switch why := unreachable[kc.Row.Name][layer]; {
	case !isCode(kc.Row.cell(layer)):
	case why != "":
		kc.Skipped = append(kc.Skipped, layer+": "+why)
	default:
		kc.Reaches = append(kc.Reaches, r)
	}
}

// addConfig adds the gate reach of a configuration of rev, with the values
// the Stage's environment gives it.
func (kc *kindCase) addConfig(layer string, rev *revision, c consumerConfig, env map[string]any) {
	n := len(kc.Reaches)
	kc.add(layer, reach{Layer: layerGate, Revision: rev.Version})
	if len(kc.Reaches) == n {
		return
	}
	rev.Configs = append(rev.Configs, c)
	if env != nil {
		rev.EnvValues[c.Name] = env
	}
}

// matchesTable holds when the kind code is the code the table gives every
// layer the case is reached at: the cluster answers what every other layer
// answers.
func (kc kindCase) matchesTable() error {
	for _, r := range kc.Reaches {
		if c := kc.Row.cell(r.Layer); c != kc.Row.Kind {
			return fmt.Errorf("row %q: its kind cell says %s, its %s cell says %s", kc.Row.Name, kc.Row.Kind, r.Layer, c)
		}
	}
	return nil
}

// codesOf are the kind codes of the cases judged in revision v.
func (b battery) codesOf(v string) []string {
	var codes []string
	for _, c := range b.Cases {
		if slices.ContainsFunc(c.Reaches, func(r reach) bool { return r.Revision == v }) && !slices.Contains(codes, c.Row.Kind) {
			codes = append(codes, c.Row.Kind)
		}
	}
	return codes
}

// rawXR is the PostgreSQL XR a deploy artifact must never carry.
const rawXR = `apiVersion: catalog.pacto.trianalab.io/v1
kind: PostgreSQL
metadata: {name: invoices-raw}
spec: {version: "17"}
`

// render writes what the harness publishes as CI into out: offerings/<name>
// (published as acme/<name>, listed in offerings.txt as "name version
// signed|unsigned"), revisions/<version> (invoices, its references as
// placeholders the harness replaces once the offerings are published,
// listed in revisions.txt as "version at") and revisions/<version>.artifact.yaml,
// a file its deploy artifact also carries.
func render(b battery, table, out string) error {
	dir := filepath.Join(filepath.Dir(table), "conformance")
	var offerings, revisions strings.Builder
	for _, o := range b.Offerings {
		ver, err := renderOffering(filepath.Join(dir, o.Fixture), filepath.Join(out, "offerings", o.Name), o.Name)
		if err != nil {
			return err
		}
		fmt.Fprintf(&offerings, "%s %s %s\n", o.Name, ver, map[bool]string{true: "signed", false: "unsigned"}[o.Signed])
	}
	for _, rev := range b.Revisions {
		if err := renderRevision(rev, filepath.Join(out, "revisions")); err != nil {
			return err
		}
		fmt.Fprintf(&revisions, "%s %s\n", rev.Version, rev.At)
	}
	return errors.Join(os.WriteFile(filepath.Join(out, "offerings.txt"), []byte(offerings.String()), 0o600),
		os.WriteFile(filepath.Join(out, "revisions.txt"), []byte(revisions.String()), 0o600))
}

// renderOffering copies the offering fixture src to dst as the offering
// name; it answers the offering's version.
func renderOffering(src, dst, name string) (string, error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dst, 0o750); err != nil {
		return "", err
	}
	version := ""
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(src, e.Name())) //nolint:gosec // a folder of the table
		if err != nil {
			return "", err
		}
		if e.Name() == "pacto.yaml" {
			var c struct {
				Service struct{ Name, Version, Offering string }
			}
			if err := contract.DecodeYAML(raw, &c); err != nil {
				return "", err
			}
			version = c.Service.Version
			s := strings.Replace(string(raw), "\n  name: "+c.Service.Name+"\n", "\n  name: "+name+"\n", 1)
			raw = []byte(strings.Replace(s, "\n  offering: "+c.Service.Offering+"\n", "\n  offering: "+name+"\n", 1))
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), raw, 0o600); err != nil {
			return "", err
		}
	}
	if version == "" {
		return "", fmt.Errorf("%s holds no pacto.yaml naming a version", src)
	}
	return version, nil
}

// renderRevision writes rev as invoices under dir/<version>.
func renderRevision(rev *revision, dir string) error {
	dst := filepath.Join(dir, rev.Version)
	if err := os.MkdirAll(filepath.Join(dst, "environments"), 0o750); err != nil {
		return err
	}
	var y strings.Builder
	fmt.Fprintf(&y, "pactoVersion: \"2.5\"\nservice:\n  name: invoices\n  version: %s\n  owner:\n    team: team-a\n", rev.Version)
	if len(rev.Configs) > 0 {
		y.WriteString("configurations:\n")
	}
	for _, c := range rev.Configs {
		line, err := json.Marshal(c)
		if err != nil {
			return err
		}
		fmt.Fprintf(&y, "  - %s\n", line)
	}
	fmt.Fprintf(&y, "environments:\n  - {name: %s, file: environments/%s.yaml}\n", rev.Environment, rev.Environment)
	values := rev.EnvValues
	if values == nil {
		values = map[string]any{}
	}
	env, err := json.Marshal(values)
	if err != nil {
		return err
	}
	errs := []error{os.WriteFile(filepath.Join(dst, "pacto.yaml"), []byte(y.String()), 0o600),
		os.WriteFile(filepath.Join(dst, "environments", rev.Environment+".yaml"), append(env, '\n'), 0o600)}
	if rev.RawXR {
		errs = append(errs, os.WriteFile(filepath.Join(dir, rev.Version+".artifact.yaml"), []byte(rawXR), 0o600))
	}
	return errors.Join(errs...)
}
