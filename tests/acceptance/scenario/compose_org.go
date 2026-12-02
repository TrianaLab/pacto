package scenario

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/trianalab/pacto/v4/examples/demo/orgfleet"
	"github.com/trianalab/pacto/v4/examples/story"
)

// ComposeOrgFile is the organization around the narrative (examples/demo/orgfleet),
// the teams and services the WebAssembly demo shows, as ONE inline document
// rather than a config per file: composeOrgMarker lines name each file as
// "<marker> <service>/<version> <path>" and the lines up to the next marker
// are its content. The seed splits it and pushes every revision, so the
// Compose demo shows the WebAssembly demo's fleet.
const ComposeOrgFile = ComposeArtifactMount + "/org.txt"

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
