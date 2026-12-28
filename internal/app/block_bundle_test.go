package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPushBlockPlansThenPublishes: pacto push goes through the service
// planner, which names the folder's service and pushes what it planned; a
// folder that moved between the plan and the publish is PlanStale and
// pushes nothing.
func TestPushBlockPlansThenPublishes(t *testing.T) {
	dir := writeTestBundle(t)
	pushed := 0
	store := &mockBundleStore{ResolveFn: func(context.Context, string) (string, error) {
		return "", &oci.ArtifactNotFoundError{Ref: "ghcr.io/acme/svc:1.0.0"}
	}}
	store.PushFn = func(context.Context, string, *contract.Bundle) (string, error) { pushed++; return "sha256:abc123", nil }
	svc := offlineService(store)
	opts := PushOptions{Ref: "oci://ghcr.io/acme/svc:1.0.0", Path: dir}
	res, err := svc.PushBlock(t.Context(), opts)
	if err != nil || res.Digest != "sha256:abc123" || res.Name != "test-svc" || pushed != 1 {
		t.Fatalf("%+v %v pushed %d", res, err, pushed)
	}
	w := BundleWrite{Push: &opts}
	p, err := planBundle(t.Context(), svc, w)
	if err != nil || p.Name != "test-svc" || p.IntentDigest == "" {
		t.Fatalf("%+v %v", p, err)
	}
	if err := os.WriteFile(filepath.Join(dir, DefaultContractPath), []byte("pactoVersion: \"2.6\"\nservice: {name: test-svc, version: 1.0.1}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := publishBundle(t.Context(), svc, w, p); codeOf(err) != refusal.PlanStale || pushed != 1 {
		t.Fatalf("a moved folder: %v pushed %d", err, pushed)
	}
}

// TestBundleRegistryNamesThePushDomain: a service a pushed contract's uses
// name is a service of the registry path the push writes under; a publish
// takes its registry, and none leaves it to the change.
func TestBundleRegistryNamesThePushDomain(t *testing.T) {
	for _, tc := range []struct {
		w    BundleWrite
		want string
	}{
		{BundleWrite{Push: &PushOptions{Ref: "oci://reg.io:5000/acme/obs-platform:1.0.0"}}, "reg.io:5000/acme"},
		{BundleWrite{Publish: &PublishOptions{Registry: "oci://reg.io/acme"}}, "reg.io/acme"},
		{BundleWrite{Publish: &PublishOptions{}}, ""},
	} {
		if got := bundleRegistry(tc.w); got != tc.want {
			t.Errorf("bundleRegistry(%+v) = %q, want %q", tc.w, got, tc.want)
		}
	}
}

// TestBundleContentOfAnUnreadableFolder: a folder that cannot be read gives
// the secret scan nothing; the engine gives the error.
func TestBundleContentOfAnUnreadableFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if got := bundleContent(BundleWrite{Publish: &PublishOptions{Path: missing}}); got != nil {
		t.Errorf("bundleContent of a missing folder = %v", got)
	}
}
