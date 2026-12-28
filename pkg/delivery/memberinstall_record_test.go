package delivery

import (
	"strings"
	"testing"
)

// TestEveryInstallPinsOneChartVersion (unified audit R13-36, RC19): the
// Argo CD files, the Flux files and the helm command a person runs are
// generated from one record and pin the same chart version, with the same
// registry value; the dashboard's add-cluster form reads the helm command
// from it, never a command of its own that pins none.
func TestEveryInstallPinsOneChartVersion(t *testing.T) {
	for _, engine := range []string{InstallArgoCD, InstallFlux, InstallHelm} {
		o := installOpts(engine)
		o.ChartVersion, o.ChartDigest = "6.6.0", ""
		res := mustInstall(t, o)
		all := ""
		for _, f := range res.Files {
			all += f.Content
		}
		if !strings.Contains(all, "6.6.0") || !strings.Contains(all, "ghcr.io/acme") {
			t.Errorf("%s: the install pins no chart version 6.6.0 or misses the registry:\n%s", engine, all)
		}
	}
	h := mustInstall(t, MemberInstallOptions{Engine: InstallHelm, Registry: "ghcr.io/acme", ChartVersion: "6.6.0", HubURL: "https://hub.example.io", InsecureRegistry: true})
	if c := h.Files[0].Content; !strings.HasPrefix(c, "helm install pacto "+DefaultMemberChart+" \\\n  --version 6.6.0") ||
		!strings.Contains(c, "--set hub.url=https://hub.example.io") || !strings.Contains(c, "insecureRegistries={ghcr.io}") {
		t.Fatalf("the helm command: %s", c)
	}
	// a chart pinned by digest: helm pulls it by that digest (Helm 3.13 or later)
	if c := mustInstall(t, MemberInstallOptions{Engine: InstallHelm, Registry: "ghcr.io/acme", ChartVersion: "6.6.0", ChartDigest: testDigest}).Files[0].Content; !strings.HasPrefix(c, "helm install pacto "+DefaultMemberChart+"@"+testDigest+" \\\n") {
		t.Fatalf("the helm command pins no digest: %s", c)
	}
	if _, err := MemberInstall(MemberInstallOptions{Engine: InstallHelm, Registry: "ghcr.io/acme"}); err != ErrNoChartVersion {
		t.Fatalf("a helm command with no chart version: %v", err)
	}
}
