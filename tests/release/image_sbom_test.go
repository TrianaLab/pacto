package release

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	syftPin = regexp.MustCompile(`^anchore/sbom-action/download-syft@[0-9a-f]{40}$`)
	// assemblesIndex is a command line, never a comment, that builds an image index.
	assemblesIndex = regexp.MustCompile(`(?m)^\s*docker buildx imagetools create\b`)
)

// TestImageSubjectsAreEveryReleasedImage: the image list the provenance and
// SBOM checks walk (imageSubjects) is every image the release publishes: each
// job named <unit>-image, and every job that assembles an image index.
func TestImageSubjectsAreEveryReleasedImage(t *testing.T) {
	jobs := workflowJobs(t, repoRoot(t), "release.yml")
	var got []string
	for name, job := range jobs {
		if strings.HasSuffix(name, "-image") || assemblesIndex.MatchString(job.runs()) {
			got = append(got, name)
		}
	}
	var want []string
	for name := range imageSubjects {
		want = append(want, name)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("release.yml publishes images %v, the provenance list is %v: add the new image to imageSubjects", got, want)
	}
}

// TestEveryImageAttestsAnSBOM: each published image index carries a signed
// SPDX SBOM attestation, made with the same keyless identity and on the same
// publish or adopt branch that signs it, over the digest the adapter
// recorded, never a second read of the tag.
func TestEveryImageAttestsAnSBOM(t *testing.T) {
	jobs := workflowJobs(t, repoRoot(t), "release.yml")
	for name := range imageSubjects {
		job := jobs[name]
		syft := slices.ContainsFunc(job.Steps, func(s wfStep) bool { return syftPin.MatchString(s.Uses) })
		if !syft {
			t.Errorf("%s: no step installs syft from a commit-pinned anchore/sbom-action/download-syft", name)
		}
		i := slices.IndexFunc(job.Steps, func(s wfStep) bool { return s.ID == "publish" })
		if i < 0 {
			t.Errorf("%s: no publish step", name)
			continue
		}
		run := job.Steps[i].Run
		branch := run[strings.Index(run, `*"published + recorded"*|*"adopt"*)`)+1:]
		branch = branch[:strings.Index(branch, ";;")]
		for _, want := range []string{`cosign sign --yes`, `syft "${REF}@${digest}" -o "spdx-json=$RUNNER_TEMP/sbom.spdx.json"`,
			`cosign attest --yes`, `--type spdxjson --predicate "$RUNNER_TEMP/sbom.spdx.json" "${REF}@${digest}"`} {
			if !strings.Contains(branch, want) {
				t.Errorf("%s: the publish or adopt branch does not run %q", name, want)
			}
		}
	}
}
