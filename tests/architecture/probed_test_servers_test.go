package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProbedPackagesStartUniqueServers: the process prober
// (ocireferrer.Probes) remembers each registry host for the life of a test
// binary, so in a package whose registries it probes, a test server on a
// port an earlier test's registry held takes that registry's answer. One
// without the Referrers API on the port of one with it then reads back a
// signature it just wrote as "does not support the Referrers API" (CI runs
// 44700352090 and 50427811934). Those packages start every test server with
// testutil.NewServer, which never hands out an address twice.
func TestProbedPackagesStartUniqueServers(t *testing.T) {
	root := repoRoot(t)
	for _, dir := range []string{"internal/cli", "internal/app", "pkg/publish"} {
		files, err := filepath.Glob(filepath.Join(root, dir, "*_test.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no test files (%v)", dir, err)
		}
		for _, f := range files {
			raw, err := os.ReadFile(f) //nolint:gosec // a path under the repository root
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "httptest.NewServer(") {
				t.Errorf("%s starts a server with httptest.NewServer: use testutil.NewServer", filepath.Join(dir, filepath.Base(f)))
			}
		}
	}
}
