// Command validatebundles runs the FULL Pacto validator over every demo bundle
// (every service and every version directory) OFFLINE and DETERMINISTICALLY, and
// fails if any bundle is not valid.
//
// Why this exists: `pacto validate examples/demo/bundles/<svc>` resolves each
// bundle's dependency + policy refs LIVE from oci://ghcr.io/trianalab/pacto/…
// The published artifacts there are stale (older schema versions), so live
// validation of a dep-bearing bundle fails on a resolution artifact
// (LOCK_UNRESOLVED / stale ref), never on the local contract's own correctness.
// The demo is designed to run OFFLINE: every referenced service already exists in
// ./bundles, so the whole closure resolves BY SERVICE NAME within ./bundles —
// the same way EmbedSource derives the graph. This tool is the offline proof that
// the demo contracts themselves are valid v2.
//
// Live validation against ghcr.io only passes once the release republishes the
// demo bundles as v2; that is a production publish and out of scope here. This
// offline validator is the correct proof of contract validity.
//
// Run from examples/demo:  go run ./validatebundles   (or: make validate)
package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/graph"
	"github.com/trianalab/pacto/v4/pkg/ignore"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/semver"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// Roots walked for contracts. `pacto-dashboard` lives beside ./bundles rather
// than inside it — it is the dashboard's own bundle, not a fleet fixture — and it
// is just as much a demo contract, so it is validated here too. Arguments replace
// these roots, so another contract set (the payments story) is indexed on its own
// and never resolves a ref against the demo fleet.
var roots = []string{"bundles", "pacto-dashboard"}

const contractFile = "pacto.yaml"

// expectInvalid lists the demo bundles that fail validation on purpose, each
// with the only error codes it may report. storefront-web 1.2.0 is the demo's
// failing environment: its chart schema requires an ingress host that the
// production values leave out. 1.2.1 only adds a domain, and 1.3.0 and 1.3.1
// only change environment declarations, so they fail the same. Every bundle
// that sets an environment value on a field of an untiered offering (no
// x-pacto-tier, so every field reads contract) fails with TierNotTunable:
// the published bundles stay as they are and show the rule. A listed bundle
// that passes, or fails with any other code, fails this run.
var expectInvalid = map[string][]string{
	filepath.Join("bundles", "catalog-service", "v1.3.0"):   {tierNotTunable},
	filepath.Join("bundles", "returns-service", "v1.2.0"):   {tierNotTunable},
	filepath.Join("bundles", "storefront-web", "v1.1.0"):    {tierNotTunable},
	filepath.Join("bundles", "storefront-web", "v1.2.0"):    {"ENVIRONMENT_VALUES_INVALID", tierNotTunable},
	filepath.Join("bundles", "storefront-web", "v1.2.1"):    {"ENVIRONMENT_VALUES_INVALID", tierNotTunable},
	filepath.Join("bundles", "storefront-web", "v1.3.0"):    {"ENVIRONMENT_VALUES_INVALID", tierNotTunable},
	filepath.Join("bundles", "storefront-web", "v1.3.1"):    {"ENVIRONMENT_VALUES_INVALID", tierNotTunable},
	filepath.Join("bundles", "warehouse-scanner", "v1.1.0"): {tierNotTunable},
}

// tierNotTunable is an environment value on a contract-tier offering field.
const tierNotTunable = string(refusal.TierNotTunable)

// svcVersion is one indexed bundle: its declaring contract, the raw contract
// bytes (needed for structural + policy validation) and its on-disk directory.
type svcVersion struct {
	contract *contract.Contract
	raw      []byte
	dir      string
}

// index maps service name -> version -> bundle.
type index map[string]map[string]*svcVersion

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "validatebundles:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) > 1 {
		roots = os.Args[1:]
	}
	idx, err := buildIndex(roots...)
	if err != nil {
		return err
	}
	resolver := &offlineResolver{idx: idx}
	ctx := context.Background()

	// Validate every indexed bundle in a stable order (by directory) so output is
	// deterministic.
	all := make([]*svcVersion, 0)
	for _, versions := range idx {
		for _, sv := range versions {
			all = append(all, sv)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].dir < all[j].dir })

	var failed []string
	onPurpose := 0
	for _, sv := range all {
		res := validation.ValidateWithResolver(ctx, sv.contract, sv.raw, os.DirFS(sv.dir), resolver)
		if want, ok := expectInvalid[sv.dir]; ok {
			if err := onlyCode(res, want); err != nil {
				failed = append(failed, sv.dir)
				fmt.Fprintf(os.Stderr, "UNEXPECTED %s: %v\n", sv.dir, err)
			}
			onPurpose++
			continue
		}
		if res.IsValid() {
			continue
		}
		failed = append(failed, sv.dir)
		fmt.Fprintf(os.Stderr, "INVALID %s (%s@%s)\n", sv.dir, sv.contract.Service.Name, sv.contract.Service.Version)
		for _, e := range res.Errors {
			fmt.Fprintf(os.Stderr, "  [%s] %s: %s\n", e.Code, e.Path, e.Message)
		}
	}

	if len(failed) > 0 {
		return fmt.Errorf("%d/%d demo contract(s) invalid", len(failed), len(all))
	}
	fmt.Printf("DEMO-CONTRACTS VALID: %d/%d\n", len(all)-onPurpose, len(all))
	if onPurpose > 0 {
		fmt.Printf("DEMO-CONTRACTS INVALID ON PURPOSE: %d\n", onPurpose)
	}
	return nil
}

// onlyCode reports whether res failed, and failed with codes alone.
func onlyCode(res validation.ValidationResult, codes []string) error {
	if res.IsValid() {
		return fmt.Errorf("expected %s, but it is valid", strings.Join(codes, " or "))
	}
	for _, e := range res.Errors {
		if !slices.Contains(codes, e.Code) {
			return fmt.Errorf("expected only %s, got [%s] %s: %s", strings.Join(codes, " or "), e.Code, e.Path, e.Message)
		}
	}
	return nil
}

// buildIndex walks each root for pacto.yaml files and indexes each by service
// name and version, keeping the raw bytes for validation.
func buildIndex(roots ...string) (index, error) {
	idx := index{}
	walk := func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != contractFile {
			return nil
		}
		dir := filepath.Dir(p)
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		c, err := contract.Parse(strings.NewReader(string(raw)))
		if err != nil {
			return fmt.Errorf("parse %s: %w", p, err)
		}
		dirFS := os.DirFS(dir)
		matcher, err := ignore.Load(dirFS)
		if err != nil {
			return fmt.Errorf("read %s: %w", filepath.Join(dir, ignore.IgnoreFileName), err)
		}
		(&contract.Bundle{Contract: c, RawYAML: raw, FS: ignore.FS(dirFS, matcher)}).Complete(filepath.Base(dir))
		name, ver := c.Service.Name, c.Service.Version
		if idx[name] == nil {
			idx[name] = map[string]*svcVersion{}
		}
		idx[name][ver] = &svcVersion{contract: c, raw: raw, dir: dir}
		return nil
	}
	for _, root := range roots {
		if err := filepath.WalkDir(root, walk); err != nil {
			return nil, err
		}
	}
	return idx, nil
}

// offlineResolver is a validation.BundleResolver that resolves a dependency /
// config / policy ref to the LOCAL sibling bundle by service name, NO registry:
// the version a ref's tag names, or the latest semver for a tag-less ref. Mirrors internal/app's bundleResolverAdapter, but the underlying
// resolution is offline-by-name instead of an OCI pull. The returned Bundle
// carries the bundle dir as its FS so ValidateWithResolver can read the referenced
// bundle's own policy/schema.json.
type offlineResolver struct {
	idx index
}

func (r *offlineResolver) ResolveBundle(_ context.Context, ref string) (*contract.Bundle, error) {
	name := serviceName(ref)
	sv, err := latest(r.idx, name)
	if tag := refTag(ref); tag != "" {
		if sv, err = r.idx[name][tag], nil; sv == nil {
			err = fmt.Errorf("%s:%s not found in demo set", name, tag)
		}
	}
	if err != nil {
		return nil, err
	}
	return &contract.Bundle{
		Contract: sv.contract,
		RawYAML:  sv.raw,
		FS:       os.DirFS(sv.dir),
	}, nil
}

// latest returns the highest-semver indexed version of a service, using
// semver.Latest with lexical fallback.
func latest(idx index, name string) (*svcVersion, error) {
	versions := idx[name]
	if len(versions) == 0 {
		return nil, fmt.Errorf("service %q not found in demo set", name)
	}
	all := make([]string, 0, len(versions))
	for v := range versions {
		all = append(all, v)
	}
	pick := semver.Latest(all)
	if pick == "" {
		sort.Strings(all)
		pick = all[len(all)-1]
	}
	return versions[pick], nil
}

// serviceName extracts the service name from a ref by stripping the scheme,
// registry path and any tag/digest.
func serviceName(ref string) string {
	loc := graph.ParseDependencyRef(ref).Location
	parts := strings.Split(loc, "/")
	name := parts[len(parts)-1]
	if i := strings.Index(name, "@"); i > 0 {
		name = name[:i]
	}
	if i := strings.Index(name, ":"); i > 0 {
		name = name[:i]
	}
	return name
}

// refTag returns the tag a ref names ("16.1.0" in oci://host/postgresql:16.1.0),
// or "" when it names none or pins a digest.
func refTag(ref string) string {
	loc := graph.ParseDependencyRef(ref).Location
	last := loc[strings.LastIndex(loc, "/")+1:]
	if strings.Contains(last, "@") {
		return ""
	}
	if i := strings.Index(last, ":"); i > 0 {
		return last[i+1:]
	}
	return ""
}
