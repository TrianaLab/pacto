package scenario

import (
	_ "embed"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/examples/demo/orgfleet"
	"github.com/trianalab/pacto/v4/examples/story"
)

// ComposeOrgFile is the organization around the narrative (examples/demo/orgfleet),
// the teams and services the WebAssembly demo shows, as ONE inline document
// rather than a config per file: composeOrgMarker lines name each file as
// "<marker> <service>/<version> <path>" and the lines up to the next marker
// are its content. The organization service (org.sh) splits it and pushes
// every revision, so the Compose demo shows the WebAssembly demo's fleet.
const ComposeOrgFile = ComposeArtifactMount + "/org.txt"

// composeOrgScript publishes ComposeOrgFile once the dashboard has looked.
const composeOrgScript = ComposeArtifactMount + "/org.sh"

// composeOrgPublished is the organization service's marker: every revision is
// published. Its healthcheck reads it, so `up --wait` returns with the fleet whole.
const composeOrgPublished = "/tmp/org-published"

//go:embed org.sh
var orgScript string

// composeOrgInputs are the organization service's two configs.
func composeOrgInputs() ([]composeInput, error) {
	org, err := composeOrg()
	if err != nil {
		return nil, err
	}
	return []composeInput{
		{name: "org.sh", target: composeOrgScript, content: literal(orgScript)},
		{name: "org.txt", target: ComposeOrgFile, content: literal(org)},
	}, nil
}

// composeOrganization publishes the organization AFTER the dashboard's first
// read of the seeded fleet: the feed records only what arrives between two
// snapshots it read, so a revision published before that read is never a
// change, and the Compose demo's feed would hold nothing to page through.
func composeOrganization(image string, in []composeInput) composeService {
	return composeService{
		Image:      image,
		Restart:    "unless-stopped",
		Entrypoint: []string{"/bin/sh", composeOrgScript},
		Environment: map[string]string{
			"PACTO_INSECURE_REGISTRIES": ComposeRegistryHost,
			"PACTO_DEMO_PUBLISH_TO":     ComposeDomain,
			"PACTO_DEMO_ORG":            ComposeOrgFile,
			"PACTO_DEMO_DASHBOARD_URL":  "http://dashboard:" + strconv.Itoa(composeDashboardPort),
			"PACTO_DEMO_ORG_PUBLISHED":  composeOrgPublished,
		},
		DependsOn: map[string]composeDep{"dashboard": {Condition: "service_healthy"}},
		Configs:   mounts(in),
		Healthcheck: &composeHealth{
			Test:        []string{"CMD-SHELL", "test -f " + composeOrgPublished},
			Interval:    "3s",
			Timeout:     "3s",
			Retries:     100,
			StartPeriod: "120s",
		},
	}
}

// composeOrgMarker starts a file record in ComposeOrgFile.
const composeOrgMarker = "=== "

// ComposeOrgRevisions is how many revisions the seed pushes from ComposeOrgFile.
func ComposeOrgRevisions() int {
	n := 0
	for _, s := range orgfleet.Services() {
		n += len(s.Versions())
	}
	return n
}

// ComposeIndexTags is how many entries the Compose demo's organization index
// holds once the seed has run: every `pacto push` of a version writes one, so
// it is one per distinct service and version the plan pushes plus the
// organization's revisions (ComposeOrgFile). compose-demo.sh asks for it through
// `project index-tags` rather than pinning a number.
func (s Scenario) ComposeIndexTags() (int, error) {
	plan, err := s.Plan(ComposeArtifactMount)
	if err != nil {
		return 0, err
	}
	pairs := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(plan)), "\n") {
		if f := strings.Split(line, "\t"); f[0] == RecordPush {
			pairs[f[1]] = true // DigestKey: service@version
		}
	}
	if len(pairs) == 0 {
		return 0, fmt.Errorf("the plan pushes nothing")
	}
	return len(pairs) + ComposeOrgRevisions(), nil
}

// composeOrg is ComposeOrgFile's content: every generated service at each of
// its versions, as of story.Now, so the bytes never move between builds.
func composeOrg() (string, error) {
	var out strings.Builder
	for _, s := range orgfleet.Services() {
		for _, v := range s.Versions() {
			b, _, err := s.Bundle(v, orgfleet.GoldenDigest, story.Now)
			if err != nil {
				return "", err
			}
			if err := fs.WalkDir(b.FS, ".", func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				body, err := fs.ReadFile(b.FS, p)
				if err != nil {
					return err
				}
				// The seed's awk writes each line back with a newline, so a file
				// must end in one and no line of it may read as a marker.
				if !strings.HasSuffix(string(body), "\n") || strings.Contains("\n"+string(body), "\n"+composeOrgMarker) {
					return fmt.Errorf("%s %s %s cannot travel in %s", s.Name, v, p, ComposeOrgFile)
				}
				fmt.Fprintf(&out, "%s%s/%s %s\n%s", composeOrgMarker, s.Name, v, p, body)
				return nil
			}); err != nil {
				return "", err
			}
		}
	}
	return out.String(), nil
}
