package catalogsrc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// RenderRunner runs the crossplane CLI with args and answers its standard
// output.
type RenderRunner func(ctx context.Context, args ...string) ([]byte, error)

// CrossplaneCLI runs the crossplane CLI found on PATH; the render runs the
// composition functions in Docker, pulling their packages from a live
// registry, so a transient network error is retried (retryTransient). No
// CLI, or no Docker daemon to run the functions in, is
// adapterkit.ErrRendererUnavailable.
func CrossplaneCLI(ctx context.Context, args ...string) ([]byte, error) {
	return retryTransient(crossplaneOnce, []time.Duration{5 * time.Second, 15 * time.Second})(ctx, args...)
}

// transientMarkers are the network errors a registry pull fails with that
// a later attempt can clear, and the Docker network name two renders
// started at once can both draw ("network with name crossplane-render-…
// already exists"), which the next attempt draws again. A pull that outlives
// crossplane's own 60-second pull deadline ("failed to read image pull
// output … context deadline exceeded", run 50141794698) starts afresh too.
var transientMarkers = []string{"TLS handshake timeout", "i/o timeout", "connection reset by peer", "connection refused", "Client.Timeout exceeded",
	"cannot create Docker network", "failed to read image pull output"}

// retryTransient runs run, retrying after each of waits while it fails
// with a transient network error; any other error answers at once.
// ponytail: the markers match crossplane's stderr text, its only signal.
func retryTransient(run RenderRunner, waits []time.Duration) RenderRunner {
	return func(ctx context.Context, args ...string) ([]byte, error) {
		for i := 0; ; i++ {
			out, err := run(ctx, args...)
			if err == nil || i == len(waits) || errors.Is(err, adapterkit.ErrRendererUnavailable) ||
				!slices.ContainsFunc(transientMarkers, func(m string) bool { return strings.Contains(err.Error(), m) }) {
				return out, err
			}
			select {
			case <-ctx.Done():
				return nil, errors.Join(err, ctx.Err())
			case <-time.After(waits[i]):
			}
		}
	}
}

// crossplaneOnce runs the crossplane CLI once.
func crossplaneOnce(ctx context.Context, args ...string) ([]byte, error) {
	if _, err := exec.LookPath("crossplane"); err != nil {
		return nil, fmt.Errorf("%w: the crossplane CLI is not on PATH, so nothing was rendered", adapterkit.ErrRendererUnavailable)
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "crossplane", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		err = fmt.Errorf("crossplane %s: %v\n%s", args[0], err, stderr.Bytes())
		// ponytail: the daemon's own message is the only signal crossplane gives.
		if bytes.Contains(stderr.Bytes(), []byte("Cannot connect to the Docker daemon")) {
			err = fmt.Errorf("%w: %w", adapterkit.ErrRendererUnavailable, err)
		}
		return nil, err
	}
	return out, nil
}

// errImplementing leaves check 9 of an implementing offering not run: it
// renders through the adapters it binds, each with its own render leg.
var errImplementing = errors.New("an implementing offering renders through the adapters it binds, each checked by its own render leg")

// GoldenDir is where an offering's golden renders live in the tree:
// render/<offering>/<composition file>, outside the package root, which
// crossplane xpkg build packs whole.
const GoldenDir = "render"

// Render is suite check 9 for the tree's blocks. An adapter runs the render
// leg of the conformance kit (adapterkit.Render) through the crossplane CLI
// (run): assertions, no golden. For an offering, each Composition of its
// package (crossplane/<offering>/composition-*.yaml) renders an XR of the
// fixture values, compared with its golden under GoldenDir; with update it
// writes the goldens instead. An implementing offering is not run here:
// its adapters render. An offering with no package or no golden, or
// a render that does not run, leaves the check not run: a golden is
// committed by running gencatalogpack check --update-golden where Docker
// runs.
func (s *Source) Render(run RenderRunner, update bool) block.RenderFunc {
	return func(ctx context.Context, b block.Block, fixtures map[string]any) (string, error) {
		if b.Kind == block.KindAdapter {
			return "", s.renderAdapter(ctx, b, run)
		}
		if slices.ContainsFunc(b.Requires, func(q block.Requirement) bool { return q.Kind == string(block.KindInterface) }) {
			return "", errImplementing
		}
		pkg := filepath.Join(s.Dir, "crossplane", b.Name)
		comps, _ := filepath.Glob(filepath.Join(pkg, "composition-*.yaml"))
		if len(comps) == 0 {
			return "", fmt.Errorf("%s holds no Composition of %s", pkg, b.Name)
		}
		var diffs []string
		for _, comp := range comps {
			d, err := renderOne(ctx, run, pkg, comp, filepath.Join(s.Dir, GoldenDir, b.Name, filepath.Base(comp)), fixtures, update)
			if err != nil {
				return "", err
			}
			if d != "" {
				diffs = append(diffs, d)
			}
		}
		return strings.Join(diffs, "; "), nil
	}
}

// renderOne renders comp for fixtures and compares it with golden.
func renderOne(ctx context.Context, run RenderRunner, pkg, comp, golden string, fixtures map[string]any, update bool) (string, error) {
	want, err := os.ReadFile(golden)
	if err != nil && !update {
		// Read before rendering: a missing golden costs no render.
		return "", fmt.Errorf("no golden render is committed at %s: run gencatalogpack check --update-golden where Docker runs", golden)
	}
	dir, err := os.MkdirTemp("", "gencatalogpack-render-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	xr, fns, err := renderInputs(pkg, comp, fixtures)
	if err != nil {
		return "", err
	}
	xrFile, fnFile := filepath.Join(dir, "xr.yaml"), filepath.Join(dir, "functions.yaml")
	if err := errors.Join(os.WriteFile(xrFile, xr, 0o600), os.WriteFile(fnFile, fns, 0o600)); err != nil {
		return "", err
	}
	got, err := run(ctx, "render", xrFile, comp, fnFile)
	if err != nil {
		return "", err
	}
	if update {
		return "", errors.Join(os.MkdirAll(filepath.Dir(golden), 0o755), os.WriteFile(golden, got, 0o644))
	}
	return firstDiff(filepath.Base(comp), want, got), nil
}

// renderInputs are the XR comp composes for fixtures, named fixture in the
// namespace fixture, and the functions the package depends on.
func renderInputs(pkg, comp string, fixtures map[string]any) ([]byte, []byte, error) {
	var c struct {
		Metadata struct{ Name string }
		Spec     struct {
			CompositeTypeRef struct {
				APIVersion string `yaml:"apiVersion"`
				Kind       string
			} `yaml:"compositeTypeRef"`
		}
	}
	var meta struct {
		Spec struct {
			DependsOn []dependency `yaml:"dependsOn"`
		}
	}
	if err := errors.Join(readYAML(comp, &c), readYAML(filepath.Join(pkg, "crossplane.yaml"), &meta)); err != nil {
		return nil, nil, err
	}
	spec := map[string]any{"crossplane": map[string]any{"compositionRef": map[string]any{"name": c.Metadata.Name}}}
	for k, v := range fixtures {
		spec[k] = v
	}
	xr, _ := yaml.Marshal(map[string]any{"apiVersion": c.Spec.CompositeTypeRef.APIVersion, "kind": c.Spec.CompositeTypeRef.Kind,
		"metadata": map[string]any{"name": "fixture", "namespace": "fixture"}, "spec": spec}) // plain data
	return xr, functionObjects(meta.Spec.DependsOn), nil
}

// dependency is one dependsOn item of a package's crossplane.yaml.
type dependency struct{ Function, Version string }

// functionObjects are the Function objects crossplane render runs for the
// functions deps names, each named as Crossplane names a dependency.
func functionObjects(deps []dependency) []byte {
	var fns bytes.Buffer
	for _, d := range deps {
		if d.Function == "" {
			continue
		}
		parts := strings.Split(d.Function, "/")
		name := strings.Join(parts[max(len(parts)-2, 0):], "-")
		fmt.Fprintf(&fns, "---\napiVersion: pkg.crossplane.io/v1\nkind: Function\nmetadata: {name: %s}\nspec: {package: %s@%s}\n", name, d.Function, d.Version)
	}
	return fns.Bytes()
}

// readYAML decodes the YAML file at path into v.
func readYAML(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = yaml.Unmarshal(raw, v)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// firstDiff names the first line where got differs from want, "" when
// they are the same.
// ponytail: the first differing line, not a full diff; the golden and a
// fresh render side by side show the rest.
func firstDiff(name string, want, got []byte) string {
	if bytes.Equal(want, got) {
		return ""
	}
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	i := 0
	for i < len(w) && i < len(g) && w[i] == g[i] {
		i++
	}
	line := func(lines []string) string {
		if i < len(lines) {
			return lines[i]
		}
		return "<end>"
	}
	return fmt.Sprintf("%s line %d: golden %q, render %q", name, i+1, line(w), line(g))
}
