package cli

import (
	"path"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	pinChart     = regexp.MustCompile(`# pacto-operator chart (\S+), published by the Pacto release\.\s+url: oci://ghcr\.io/trianalab/pacto/charts/pacto-operator\s+ref: \{digest: (sha256:[0-9a-f]{64})\}`)
	pinImage     = regexp.MustCompile(`(?m)\bimage:\s*(\S+)`)
	pinImageRef  = regexp.MustCompile(`^\S+@sha256:[0-9a-f]{64}$`)
	pinPipeShell = regexp.MustCompile(`(?m)\b(curl|wget)\b[^\n|]*\|\s*(sudo\s+)?(\S+=\S+\s+)*(sh|bash)\b`)
	pinCurlOut   = regexp.MustCompile(`(?m)\bcurl\b[^\n]*?\s-[A-Za-z]*o\s+"?([^\s"]+)"?`)
	pinFence     = regexp.MustCompile("(?s)```[^\n]*\n(.*?)```")
)

// TestPactoK3sRecipesPinWhatTheyRun: every setup file of the pacto-k3s
// block runs only what it pins. An image carries the digest of its index,
// nothing pipes a download into a shell (get.k3s.io included), the chart
// is pulled at the version the Composition pins and refused unless helm
// reports the Composition's digest, read from composition-pacto-k3s.yaml
// so the two pins cannot drift, and every file fetched with curl -o is
// checked by sha256sum -c against a sha256 written beside its name.
func TestPactoK3sRecipesPinWhatTheyRun(t *testing.T) {
	b := pactoK3s(t)
	m := pinChart.FindSubmatch(b.Files["crossplane/composition-pacto-k3s.yaml"])
	if m == nil {
		t.Fatal("composition-pacto-k3s.yaml pins no pacto-operator chart version and digest")
	}
	version, digest := string(m[1]), string(m[2])
	var names []string
	for p := range b.Files {
		if dir, file := path.Split(p); dir == "docs/setup/" && strings.HasSuffix(file, ".md") {
			names = append(names, p)
		}
	}
	sort.Strings(names)
	for _, p := range names {
		t.Run(strings.TrimSuffix(path.Base(p), ".md"), func(t *testing.T) {
			for _, f := range recipePinFindings(string(b.Files[p]), version, digest) {
				t.Errorf("%s: %s", p, f)
			}
		})
	}
}

// recipePinFindings lists every unpinned thing one setup file runs.
func recipePinFindings(doc, version, digest string) []string {
	var out []string
	for _, m := range pinImage.FindAllStringSubmatch(doc, -1) {
		if !pinImageRef.MatchString(m[1]) {
			out = append(out, "image "+m[1]+" has no @sha256 digest")
		}
	}
	for _, m := range pinPipeShell.FindAllString(doc, -1) {
		out = append(out, "pipes a download into a shell: "+m)
	}
	if strings.Contains(doc, "get.k3s.io") {
		out = append(out, "runs get.k3s.io, an unpinned installer")
	}
	for _, block := range pinFence.FindAllStringSubmatch(doc, -1) {
		for _, line := range strings.Split(block[1], "\n") {
			if strings.Contains(line, "helm pull") && (!strings.Contains(line, "--version "+version+" ") || !strings.Contains(block[1], `"Digest: `+digest+`"`)) {
				out = append(out, "helm pull is not pinned to --version "+version+" and refused unless helm reports "+digest+": "+strings.TrimSpace(line))
			}
		}
	}
	for _, m := range pinCurlOut.FindAllStringSubmatch(doc, -1) {
		file := path.Base(m[1])
		sum := regexp.MustCompile(`[0-9a-f]{64}\s+` + regexp.QuoteMeta(file) + `\b`)
		if !sum.MatchString(doc) || !strings.Contains(doc, "sha256sum -c") {
			out = append(out, "downloads "+file+" with no sha256sum -c against a sha256 written in the file")
		}
	}
	return out
}
