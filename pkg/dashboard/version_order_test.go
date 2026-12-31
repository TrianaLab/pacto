package dashboard

import (
	"net/http"
	"slices"
	"testing"
)

// TestVersionOrderRoute (R15-fields): POST /api/versions/order answers each
// distinct semver version newest first by semver precedence (1.10.0 after
// 1.9.0, a prerelease before its release), leaving out what is not semver,
// so a page never compares two versions itself.
func TestVersionOrderRoute(t *testing.T) {
	base := blockHost(t, true)
	var out VersionOrder
	postJSON(t, base+"/api/versions/order", map[string]any{"versions": []string{"1.9.0", "v1.10.0", "1.10.0-rc.1", "latest", "1.9.0", "2.0.0"}}, http.StatusOK, &out)
	if want := []string{"2.0.0", "v1.10.0", "1.10.0-rc.1", "1.9.0"}; !slices.Equal(out.Versions, want) {
		t.Fatalf("order %v, want %v", out.Versions, want)
	}
	// the range a dependency pinning each accepts, semver.Widen's: what the builder writes
	if out.Accepts["v1.10.0"] != "^1.0.0" || out.Accepts["2.0.0"] != "^2.0.0" || out.Accepts["1.10.0-rc.1"] != "^1.10.0-rc.1" || len(out.Accepts) != 4 {
		t.Fatalf("accepts %v", out.Accepts)
	}
	out = VersionOrder{}
	postJSON(t, base+"/api/versions/order", map[string]any{"versions": []string{"latest"}}, http.StatusOK, &out)
	if out.Versions == nil || len(out.Versions) != 0 {
		t.Fatalf("none orders: %+v", out)
	}
}
