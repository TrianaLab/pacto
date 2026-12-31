package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// detectorPath is the dashboard detector suite's page script: its raw-code
// detector knows the catalog's codes (window.__vqaCodes), written here from
// pkg/refusal, so a code added to the catalog never leaves the detector a copy
// behind (raw-code failed a detectors shard on two new codes, run 52927098767).
const detectorPath = "pkg/dashboard/frontend/e2e-functional/vqa-detect.js"

var detectorCodesLine = regexp.MustCompile(`window\.__vqaCodes = new Set\('[^']*'`)

// withDetectorCodes returns the script with its code list set to the catalog's.
func withDetectorCodes(src string) (string, error) {
	if !detectorCodesLine.MatchString(src) {
		return "", fmt.Errorf("%s has no window.__vqaCodes = new Set('...') line", detectorPath)
	}
	codes := make([]string, 0, len(refusal.Catalog()))
	for _, e := range refusal.Catalog() {
		codes = append(codes, string(e.Code))
	}
	slices.Sort(codes)
	return detectorCodesLine.ReplaceAllLiteralString(src, "window.__vqaCodes = new Set('"+strings.Join(slices.Compact(codes), " ")+"'"), nil
}

// writeDetectorCodes rewrites the detector's code list in place.
func writeDetectorCodes() error {
	src, err := os.ReadFile(detectorPath)
	if err != nil {
		return err
	}
	out, err := withDetectorCodes(string(src))
	if err != nil {
		return err
	}
	if err := os.WriteFile(detectorPath, []byte(out), 0o644); err != nil { //nolint:gosec // a committed test script
		return err
	}
	fmt.Printf("Generated the refusal codes of %s\n", detectorPath)
	return nil
}
