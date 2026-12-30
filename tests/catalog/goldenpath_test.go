package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// goldenPathGoldens is where the services started from each golden path
// are compared: one file per golden path and skeleton (per golden path
// alone for one with no skeleton).
const goldenPathGoldens = "testdata/goldenpath"

// TestStarterGoldenPathsStart (Lane J a1 for golden paths): a service
// starts from every starter golden path with every skeleton it offers (with
// none for a golden path that offers none) and
// with the boundary values of every template variable (minimum, maximum,
// default and each enum value). Each start writes the skeleton's files and
// a contract whose configurations, in every environment, the offering they
// name accepts (no refusal), with each variable's value where its
// x-pacto-renders points. The start with the defaults equals its golden
// under testdata/goldenpath (UPDATE_GOLDEN=1 rewrites them).
func TestStarterGoldenPathsStart(t *testing.T) {
	s := source(t)
	for _, e := range entries(s, catalogpack.KindGoldenPath) {
		from := filepath.Join(tree, e.Path)
		c := bundleDir(t, from)
		vars := jsonDoc(t, filepath.Join(from, block.VariablesFile))
		variants := map[string]map[string]any{"default": nil}
		for _, p := range schemax.Parameters(vars) {
			for v, val := range boundaries(p) {
				if variants[v] == nil {
					variants[v] = map[string]any{}
				}
				variants[v][p.Path] = val
			}
		}
		// a golden path with no skeleton (observability-stack, shared-gateway)
		// starts once with none, so its variables render too
		skeletons := []string{""}
		if len(c.Service.Template.Skeletons) > 0 {
			skeletons = nil
			for _, sk := range c.Service.Template.Skeletons {
				skeletons = append(skeletons, sk.ID)
			}
		}
		for _, sk := range skeletons {
			for _, v := range slices.Sorted(maps.Keys(variants)) {
				t.Run(strings.TrimSuffix(e.Name+"/"+sk, "/")+"/"+v, func(t *testing.T) {
					t.Parallel()
					dir := filepath.Join(t.TempDir(), "orders")
					// From the published coordinate, as a team starts: the
					// path reads as pacto push published it (inferred record
					// included), not as the folder holds it.
					ref := contract.OCIScheme + catalogsrc.Repo(catalogsrc.SourceBase, e) + ":" + e.Version
					_, err := (&app.Service{BundleStore: treeStore{source(t)}}).InitFrom(t.Context(), app.InitOptions{Dir: dir, Owner: "checkout"},
						// A person approves the CI workflow agent-service writes.
						app.InitFrom{From: ref, Skeleton: sk, Variables: variants[v], ConfirmSensitive: func([]string) bool { return true }})
					if err != nil {
						t.Fatal(err)
					}
					skel, _ := filepath.Glob(filepath.Join(from, "skeletons", sk, "*"))
					for _, f := range skel {
						if _, err := os.Stat(filepath.Join(dir, filepath.Base(f))); err != nil {
							t.Errorf("the skeleton's %s is not written: %v", filepath.Base(f), err)
						}
					}
					judgeStarted(t, dir)
					for name, want := range variants[v] {
						for _, ptr := range rendersOf(vars, name) {
							if got := pointerValue(t, dir, ptr); fmt.Sprint(got) != fmt.Sprint(want) {
								t.Errorf("variable %s: %s holds %v, want %v", name, ptr, got, want)
							}
						}
					}
					if v == "default" {
						goldenPathGolden(t, filepath.Join(goldenPathGoldens, strings.TrimSuffix(e.Name+"-"+sk, "-")+".golden"), dir)
					}
				})
			}
		}
	}
}

// TestStarterGoldenPathVariableRefusals (Lane J a2 for golden paths): a
// start from each starter golden path is refused before anything is
// written for a variable it does not declare (ParameterNotDeclared) and a
// value past each variable's minimum, maximum or enum, or of another type
// (ParameterOutOfRange).
func TestStarterGoldenPathVariableRefusals(t *testing.T) {
	s := source(t)
	for _, e := range entries(s, catalogpack.KindGoldenPath) {
		from := filepath.Join(tree, e.Path)
		vars := jsonDoc(t, filepath.Join(from, block.VariablesFile))
		skeleton := "" // a path with no skeletons (shared-gateway) starts without one
		if sk := bundleDir(t, from).Service.Template.Skeletons; len(sk) > 0 {
			skeleton = sk[0].ID
		}
		cases := map[string]struct {
			vars map[string]any
			code refusal.Code
		}{"undeclared": {map[string]any{"zzUndeclared": 1}, refusal.ParameterNotDeclared}}
		for _, p := range schemax.Parameters(vars) {
			if p.Minimum != nil {
				cases[p.Path+" below minimum"] = struct {
					vars map[string]any
					code refusal.Code
				}{map[string]any{p.Path: *p.Minimum - 1}, refusal.ParameterOutOfRange}
			}
			if p.Maximum != nil {
				cases[p.Path+" above maximum"] = struct {
					vars map[string]any
					code refusal.Code
				}{map[string]any{p.Path: *p.Maximum + 1}, refusal.ParameterOutOfRange}
			}
			if len(p.Enum) > 0 {
				cases[p.Path+" not in enum"] = struct {
					vars map[string]any
					code refusal.Code
				}{map[string]any{p.Path: "zz-not-offered"}, refusal.ParameterOutOfRange}
			}
			cases[p.Path+" wrong type"] = struct {
				vars map[string]any
				code refusal.Code
			}{map[string]any{p.Path: []any{"zz"}}, refusal.ParameterOutOfRange}
		}
		for name, c := range cases {
			dir := filepath.Join(t.TempDir(), "orders")
			_, err := (&app.Service{BundleStore: treeStore{source(t)}}).InitFrom(t.Context(), app.InitOptions{Dir: dir, Owner: "checkout"},
				app.InitFrom{From: from, Skeleton: skeleton, Variables: c.vars})
			if r, ok := refusal.As(err); !ok || r.Code != c.code {
				t.Errorf("%s %s: want %s, got %v", e.Name, name, c.code, err)
			}
			if _, err := os.Stat(dir); err == nil {
				t.Errorf("%s %s: the refused start wrote %s", e.Name, name, dir)
			}
		}
	}
}

// judgeStarted fails t unless the contract started in dir parses and each
// configuration that names a starter interface carries values its schema
// accepts, set once and in each environment the contract declares.
func judgeStarted(t *testing.T, dir string) {
	t.Helper()
	c := bundleDir(t, dir)
	envs := map[string]map[string]any{}
	for _, env := range c.Environments {
		if env.File != "" {
			envs[env.Name] = yamlDoc(t, filepath.Join(dir, env.File))
		}
	}
	for _, cfg := range c.Configurations {
		repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(cfg.Ref))
		iface, ok := strings.CutPrefix(repo, "ghcr.io/trianalab/pacto/catalog/interfaces/")
		if !ok {
			continue // not a starter interface
		}
		doc := jsonDoc(t, filepath.Join(tree, "interfaces", iface, "configuration", "provisioning.schema.json"))
		perEnv := map[string]map[string]any{}
		for env, file := range envs {
			if v, ok := file[cfg.Name].(map[string]any); ok {
				perEnv[env] = v
			}
		}
		// The installation lists are not read here: those rules leave a note.
		if r := refusalsOf(validation.BlockFindings(doc, cfg.Values, perEnv, nil, nil)); len(r) > 0 {
			t.Errorf("configuration %s (%s): %v", cfg.Name, iface, r)
		}
	}
}

// rendersOf are the x-pacto-renders pointers of variable name in vars.
func rendersOf(vars map[string]any, name string) []string {
	node := schemax.NodeAt(vars, []string{name})
	var out []string
	for _, p := range anyList(node["x-pacto-renders"]) {
		out = append(out, p.(string))
	}
	return out
}

// pointerValue is the value at ptr, file#/json/pointer, in the YAML file
// under dir.
func pointerValue(t *testing.T, dir, ptr string) any {
	t.Helper()
	file, pointer, _ := strings.Cut(ptr, "#")
	var cur any = yamlDoc(t, filepath.Join(dir, file))
	for _, seg := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		switch n := cur.(type) {
		case map[string]any:
			cur = n[seg]
		case []any:
			var i int
			if _, err := fmt.Sscan(seg, &i); err != nil || i >= len(n) {
				return nil
			}
			cur = n[i]
		default:
			return nil
		}
	}
	return cur
}

// goldenPathGolden compares the service started in dir (each file's path,
// and the text of its contract and environment files) with the golden at
// path, written instead when UPDATE_GOLDEN is set.
func goldenPathGolden(t *testing.T, path, dir string) {
	t.Helper()
	var b bytes.Buffer
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		fmt.Fprintf(&b, "== %s\n", rel)
		if rel == "pacto.yaml" || strings.HasPrefix(rel, "environments/") {
			raw, _ := os.ReadFile(p)
			raw = datedExpiry.ReplaceAll(raw, []byte("${1}<dated by the run>"))
			b.Write(originDigest.ReplaceAll(raw, []byte("${1}<the path's bundle digest>")))
		}
		return nil
	})
	renderGolden(t, path, b.Bytes())
}

// datedExpiry is an expiry the creation dates from the day it runs (the
// readiness section's): the golden holds a placeholder, so it never goes
// stale at midnight.
var datedExpiry = regexp.MustCompile(`(?m)^(\s*expires: )"\d{4}-\d{2}-\d{2}"$`)

// originDigest is service.origin.digest: the digest of the path's bundle as
// pacto push reads it, whose inferred record names the commit the tree is
// at, so it moves with every commit; the golden holds a placeholder.
var originDigest = regexp.MustCompile(`(?m)^(  origin:\n    digest: )sha256:[0-9a-f]{64}$`)

// treeStore is a bundle store that serves the starter tree's entries at
// their published coordinates, so a contract started from a golden path
// resolves the interfaces it configures with no registry.
type treeStore struct{ s *catalogsrc.Source }

func (ts treeStore) entry(ref string) (catalogsrc.Entry, error) {
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	for _, e := range ts.s.Entries {
		if strings.HasSuffix(repo, "/catalog/"+e.PackPath()) {
			return e, nil
		}
	}
	return catalogsrc.Entry{}, fmt.Errorf("the starter tree holds no %s", ref)
}

func (ts treeStore) Pull(ctx context.Context, ref string) (*contract.Bundle, error) {
	e, err := ts.entry(ref)
	if err != nil {
		return nil, err
	}
	return ts.s.Bundle(ctx, e)
}

func (ts treeStore) Resolve(_ context.Context, ref string) (string, error) {
	if _, err := ts.entry(ref); err != nil {
		return "", err
	}
	return "sha256:" + strings.Repeat("0", 64), nil
}

func (ts treeStore) ListTags(_ context.Context, repo string) ([]string, error) {
	e, err := ts.entry(repo)
	return []string{e.Version}, err
}

func (treeStore) Push(context.Context, string, *contract.Bundle) (string, error) {
	return "", errors.New("the starter tree is read-only")
}

// jsonDoc decodes the JSON file at path.
func jsonDoc(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(raw, &m); err != nil { // JSON is YAML
		t.Fatalf("%s: %v", path, err)
	}
	return m
}

// ResolveBundle serves the starter tree as a configuration resolver does.
func (ts treeStore) ResolveBundle(ctx context.Context, ref string) (*contract.Bundle, error) {
	return ts.Pull(ctx, ref)
}

// stackDir is the observability-stack golden path's folder.
var stackDir = filepath.Join(tree, "golden-paths", "observability-stack")

// stackPlan is the provision plan of the observability-stack golden path's
// contract in env, each configuration served by the starter offering of
// its interface, as a platform map naming the starter offerings resolves
// it.
func stackPlan(t *testing.T, env string) delivery.ProvisionPlan {
	t.Helper()
	c := bundleDir(t, stackDir)
	s := source(t)
	for i, cfg := range c.Configurations {
		repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(cfg.Ref))
		for _, e := range entries(s, catalogpack.KindOffering) {
			if e.Name == filepath.Base(repo) {
				c.Configurations[i].Ref = contract.OCIScheme + catalogsrc.Repo(catalogsrc.SourceBase, e) + ":" + e.Version
			}
		}
	}
	fsys := os.DirFS(stackDir)
	refs, res := validation.ResolveConfigRefs(t.Context(), c, fsys, validation.ConfigRefOptions{Resolver: treeStore{s}})
	if !res.IsValid() {
		t.Fatalf("%+v", res.Errors)
	}
	rev := delivery.Revision{Digest: "sha256:stack", ContractRef: "oci://reg.example/obs-platform@sha256:stack",
		Bundle: &contract.Bundle{Contract: c, FS: fsys}, ConfigRefs: refs}
	// The shared gateway's signed report: the DNS records fill their target
	// from its address.
	now := time.Now()
	snap := &fleet.FleetSnapshot{GeneratedAt: now, Provisioning: []fleet.ProvisioningRecord{{Service: "shared-gateway", Domain: "reg.example", Name: "gateway", Kind: "configuration",
		Environment: env, Verified: true, Outcome: string(evidence.Observed), Phase: string(evidence.PhaseReady), ObservedAt: now, Status: map[string]string{"address": "10.0.0.5"}}}}
	return delivery.PlanProvision(delivery.ProvisionInput{Environment: env, Namespace: "obs", Service: delivery.ServiceRef{Domain: "platform", Name: "obs-platform"}, To: rev, Snapshot: snap})
}

// TestObservabilityStackPlansElevenChanges: the stack is 11 changes, under
// the 20 a plan provisions, and 10 of them are parts of lgtm.
func TestObservabilityStackPlansElevenChanges(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		p := stackPlan(t, env)
		parts := 0
		for _, c := range p.Changes {
			if c.PartOf == "lgtm" {
				parts++
			}
		}
		if len(p.Changes) != 11 || parts != 10 || len(p.Unknown) != 0 {
			t.Fatalf("%s: %d changes, %d parts, unknown %v", env, len(p.Changes), parts, p.Unknown)
		}
	}
}

// TestObservabilityStackHasNoWorkload: a stack service runs nothing of its
// own and offers no skeleton.
func TestObservabilityStackHasNoWorkload(t *testing.T) {
	c := bundleDir(t, stackDir)
	if c.Workload != "" || len(c.Interfaces) != 0 || len(c.Service.Template.Skeletons) != 0 {
		t.Fatalf("workload %v, interfaces %v, skeletons %v", c.Workload, c.Interfaces, c.Service.Template.Skeletons)
	}
}

// TestObservabilityStackHostsAgree: each route, its certificate and its
// DNS record keep one host, in the contract and in every environment.
func TestObservabilityStackHostsAgree(t *testing.T) {
	c := bundleDir(t, stackDir)
	schemaOf := func(cfg string) map[string]any {
		i := slices.IndexFunc(c.Configurations, func(x contract.Configuration) bool { return x.Name == cfg })
		repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(c.Configurations[i].Ref))
		return jsonDoc(t, filepath.Join(tree, "interfaces", filepath.Base(repo), "configuration", "provisioning.schema.json"))
	}
	envValues := func(e contract.Environment) map[string]any { return yamlDoc(t, filepath.Join(stackDir, e.File)) }
	if r := validation.HostRefusals(c, schemaOf, envValues); len(r) != 0 {
		t.Fatalf("%v", r)
	}
	// The check sees a disagreement: the test is no tautology.
	c.Configurations[slices.IndexFunc(c.Configurations, func(x contract.Configuration) bool { return x.Name == "ui-dns" })].Values["name"] = "other.example.io"
	if r := validation.HostRefusals(c, schemaOf, envValues); len(r) == 0 {
		t.Fatal("a moved DNS name is not refused")
	}
}
