package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// attachAcceptance attaches a as an import acceptance of ref.
func attachAcceptance(t *testing.T, reg *provRegistry, ref string, a importAcceptance) {
	t.Helper()
	repo, digest, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
	body, _ := json.Marshal(a)
	if _, err := publish.Attach(t.Context(), reg.client, blockAcceptanceType, body, repo, digest); err != nil {
		t.Fatal(err)
	}
}

// TestProvenanceReadsImport: the newest accepted import record attached to
// a digest is the revision's import; a newer draft, a record that is no
// JSON and a verdict no suite reaches never speak for it.
func TestProvenanceReadsImport(t *testing.T) {
	t.Parallel()
	reg := provenanceTestRegistry(t)
	ref := contract.OCIScheme + pushImage(t, reg.client, reg.host+"/app")
	attachAcceptance(t, reg, ref, importAcceptance{Source: "a.example/pg@sha256:1", Catalog: "old", State: importAccepted, PublisherVerdict: "passed", LocalVerdict: "passed", AcceptedAt: "2026-11-20T09:00:00.000000000Z"})
	attachAcceptance(t, reg, ref, importAcceptance{Source: "a.example/pg@sha256:1", Catalog: "acme-platform", State: importAccepted, PublisherVerdict: "none", LocalVerdict: "incomplete", AcceptedAt: "2026-11-25T09:00:00.000000000Z"})
	attachAcceptance(t, reg, ref, importAcceptance{Source: "a.example/pg@sha256:1", Catalog: "draft", State: importDraft, AcceptedAt: "2026-11-26T09:00:00.000000000Z"})
	attach(t, reg, ref, blockAcceptanceType, nil) // a layer of {}: no state, never accepted
	p := checkerFor(reg).Check(t.Context(), "oci", ref, nil)
	want := &fleet.BlockImport{Catalog: "acme-platform", Source: "a.example/pg@sha256:1", PublisherVerdict: "none", LocalVerdict: "incomplete", AsOf: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)}
	if p.Import == nil || *p.Import != *want {
		t.Fatalf("import = %+v, want %+v", p.Import, want)
	}
	// A verdict no suite reaches reads unknown.
	got := importAcceptance{Source: "s", PublisherVerdict: "trust me", LocalVerdict: "", AcceptedAt: "x"}.fleetImport()
	if got.PublisherVerdict != "unknown" || got.LocalVerdict != "unknown" || !got.AsOf.IsZero() {
		t.Fatalf("sanitized = %+v", got)
	}
}

// TestProvenanceImportAbsentOrUnread: no import record, or one that cannot
// be read, is no import.
func TestProvenanceImportAbsentOrUnread(t *testing.T) {
	t.Parallel()
	reg := provenanceTestRegistry(t)
	ref := contract.OCIScheme + pushImage(t, reg.client, reg.host+"/app")
	if p := checkerFor(reg).Check(t.Context(), "oci", ref, nil); p.Import != nil {
		t.Fatalf("no record: import = %+v", p.Import)
	}
	attachAcceptance(t, reg, ref, importAcceptance{Source: "s", State: importAccepted, AcceptedAt: "2026-11-25T09:00:00.000000000Z"})
	reg.failWhen(func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/blobs/") })
	if p := checkerFor(reg).Check(t.Context(), "oci", ref, nil); p.Import != nil {
		t.Fatalf("unread record: import = %+v", p.Import)
	}
}
