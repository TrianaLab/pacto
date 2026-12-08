package app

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

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// defaultScanPath finds the SBOM generators and scanners on PATH; tests
// point it elsewhere.
var defaultScanPath = exec.LookPath

// Bounds on one scanner run.
const (
	scanToolTimeout = 10 * time.Minute
	maxScanOutput   = 64 << 20
)

// scanTool is one binary Pacto runs for evidence: its arguments for a
// target (an image ref or an SBOM file), the SBOM type it writes, and an
// exit code that still means success (osv-scanner exits 1 when it finds
// vulnerabilities).
type scanTool struct {
	name   string
	args   func(target string) []string
	mt     string
	okExit int
}

// sbomTools make an SBOM from the pushed image, in order of preference.
var sbomTools = []scanTool{
	{name: "syft", args: func(ref string) []string { return []string{"scan", "registry:" + ref, "-o", "spdx-json"} }, mt: publish.SPDXType},
	{name: "trivy", args: func(ref string) []string { return []string{"image", "--format", "cyclonedx", ref} }, mt: publish.CycloneDXType},
}

// scanTools scan an SBOM file, in order of preference.
var scanTools = []scanTool{
	{name: "grype", args: func(f string) []string { return []string{"sbom:" + f, "-o", "json"} }},
	{name: "trivy", args: func(f string) []string { return []string{"sbom", "--format", "json", f} }},
	{name: "osv-scanner", args: func(f string) []string { return []string{"scan", "--sbom", f, "--format", "json"} }, okExit: 1},
}

// Scan implements publish.Tools with the first SBOM generator and the first
// scanner found on PATH. A missing or failing tool is a note naming the
// image, which reads Unknown; it never fails the publish.
func (t execTools) Scan(ctx context.Context, ref string, sbom []byte) (publish.ScanOutput, error) {
	var out publish.ScanOutput
	var used []string
	if sbom == nil {
		body, tool, mt, note := t.firstTool(ctx, sbomTools, ref, "SBOM generator", ref)
		if body == nil {
			out.Notes = append(out.Notes, note)
			return out, nil
		}
		out.SBOM, out.SBOMType, sbom = body, mt, body
		used = append(used, tool)
	}
	f, err := os.CreateTemp("", "pacto-sbom-*.json")
	if err == nil {
		defer func() { _ = os.Remove(f.Name()) }()
		_, err = f.Write(sbom)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		return out, err
	}
	body, tool, _, note := t.firstTool(ctx, scanTools, f.Name(), "scanner", ref)
	if body == nil {
		out.Notes = append(out.Notes, note)
	} else {
		out.Scan, used = body, append(used, tool)
	}
	out.Tool = strings.Join(used, ", ")
	return out, nil
}

// firstTool runs the first of tools on PATH against target and returns its
// output, its name and version, the SBOM type it writes, or the note saying
// why image reads Unknown.
func (t execTools) firstTool(ctx context.Context, tools []scanTool, target, kind, image string) (body []byte, tool, mt, note string) {
	for _, tl := range tools {
		path, err := t.lookScan(tl.name)
		if err != nil {
			continue
		}
		tool = strings.TrimSpace(tl.name + " " + toolVersion(ctx, path))
		if body, err = runTool(ctx, tl.okExit, path, tl.args(target)...); err != nil {
			return nil, tool, "", fmt.Sprintf("%s failed: %s; %s reads Unknown", tl.name, ci.Redact(err.Error()), image)
		}
		return body, tool, tl.mt, ""
	}
	return nil, "", "", fmt.Sprintf("no %s on PATH: %s reads Unknown", kind, image)
}

func (t execTools) lookScan(name string) (string, error) {
	if t.scanPath == nil {
		return "", exec.ErrNotFound
	}
	return t.scanPath(name)
}

// toolVersion is the last word of the first line <path> --version prints
// (syft 1.2.3, Version: 0.50.1), empty when it prints nothing usable.
func toolVersion(ctx context.Context, path string) string {
	b, err := runTool(ctx, 0, path, "--version")
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	if err != nil || len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

// cappedBuffer refuses to grow past maxScanOutput. It holds the buffer in a
// field, not embedded, so io.Copy cannot reach bytes.Buffer.ReadFrom and
// skip the bound.
type cappedBuffer struct{ buf bytes.Buffer }

var errScanOutputTooLarge = fmt.Errorf("its output is over %d MiB", maxScanOutput>>20)

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > maxScanOutput {
		return 0, errScanOutputTooLarge
	}
	return c.buf.Write(p)
}

// scannerEnv is env without the credentials Pacto itself runs with: an SBOM
// generator or scanner is found on PATH, so it never reads a registry
// password, a signing key's password or a token (PACTO_*, COSIGN_* and any
// TOKEN, PASSWORD, SECRET or KEY variable). The scanner's own settings
// (SYFT_*, GRYPE_*, TRIVY_*) stay, credentials a person set for it included.
func scannerEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		if strings.HasPrefix(k, "SYFT_") || strings.HasPrefix(k, "GRYPE_") || strings.HasPrefix(k, "TRIVY_") {
			return false
		}
		return strings.HasPrefix(k, "PACTO_") || strings.HasPrefix(k, "COSIGN_") ||
			slices.ContainsFunc([]string{"TOKEN", "PASSWORD", "SECRET", "KEY"}, func(w string) bool { return strings.Contains(k, w) })
	})
}

// runTool runs path with args under scanToolTimeout and returns its
// standard output, bounded at maxScanOutput. A failure carries the end of
// its standard error; exit code okExit (when not 0) still succeeds.
func runTool(ctx context.Context, okExit int, path string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, scanToolTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = scannerEnv(os.Environ())
	var stdout cappedBuffer
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && okExit != 0 && exit.ExitCode() == okExit {
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, tail(stderr.String()))
	}
	return stdout.buf.Bytes(), nil
}

// Bounds on the VEX documents a contract directory holds.
const (
	maxVEXFiles = 32
	maxVEXBytes = 4 << 20
)

// readVEX reads the VEX documents in dir's vex/ folder (*.openvex.json and
// *.vex.cdx.json), sorted by name. More than maxVEXFiles, one over
// maxVEXBytes or one that is not VEX is refused: a statement Pacto would sign
// must be one it reads.
func readVEX(dir string) ([]publish.VEXFile, error) {
	var paths []string
	for _, pat := range []string{"*.openvex.json", "*.vex.cdx.json"} {
		m, _ := filepath.Glob(filepath.Join(dir, "vex", pat)) // the patterns are valid
		paths = append(paths, m...)
	}
	slices.Sort(paths)
	if len(paths) > maxVEXFiles {
		return nil, fmt.Errorf("vex/ holds %d VEX documents, over the %d Pacto attaches", len(paths), maxVEXFiles)
	}
	var out []publish.VEXFile
	for _, p := range paths {
		name := "vex/" + filepath.Base(p)
		if st, err := os.Stat(p); err != nil || st.Size() > maxVEXBytes {
			return nil, errors.Join(fmt.Errorf("%s: over %d MiB or unreadable", name, maxVEXBytes>>20), err)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		mt, err := publish.CheckVEX(name, b)
		if err != nil {
			return nil, err
		}
		out = append(out, publish.VEXFile{Name: name, Type: mt, Body: b})
	}
	return out, nil
}
