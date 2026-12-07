package evidenceingest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestProvisionedReaderReadsTheTargets: the reports come from the Evidence
// Server's targets projection; a server that reads in part says why.
func TestProvisionedReaderReadsTheTargets(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	body := TargetsResponse{SchemaVersion: TargetsSchemaVersionExtensions, Targets: []TargetDTO{},
		Health: SourceHealth{Status: HealthReady}, Provisioning: []ProvisioningDTO{{Subject: "s", Service: "invoices",
			ContractRef: "oci://r/invoices@" + digest, Producer: "crossplane-adapter", Kind: "dependency", Name: "xpostgresql"}}}
	raw := []byte(nil)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != TargetsPath {
			http.NotFound(rw, r)
			return
		}
		_, _ = rw.Write(raw)
	}))
	defer srv.Close()
	read := ProvisionedReader(srv.Client(), srv.URL+"/")
	raw, _ = json.Marshal(body)
	if raws, why := read(t.Context()); len(raws) != 1 || raws[0].Service != "invoices" || !raws[0].Verified || why != "" {
		t.Fatalf("complete: %+v %q", raws, why)
	}
	body.Truncated = true
	raw, _ = json.Marshal(body)
	if raws, why := read(t.Context()); len(raws) != 1 || !strings.Contains(why, "truncated") {
		t.Fatalf("partial: %+v %q", raws, why)
	}
	// Two servers: both servers' reports, and why each reads in part.
	two := ProvisionedReader(srv.Client(), srv.URL, srv.URL+"/x")
	if raws, why := two(t.Context()); len(raws) != 1 || !strings.Contains(why, "truncated") || !strings.Contains(why, "could not be read") {
		t.Fatalf("two: %+v %q", raws, why)
	}
}

// TestProvisionedReaderUnreadable: a server that cannot be read or answers
// garbage reads nothing, with why.
func TestProvisionedReaderUnreadable(t *testing.T) {
	status, raw := http.StatusOK, []byte("{")
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(status)
		_, _ = rw.Write(raw)
	}))
	defer srv.Close()
	read := ProvisionedReader(srv.Client(), srv.URL)
	if raws, why := read(t.Context()); raws != nil || !strings.Contains(why, "cannot read") {
		t.Fatalf("garbage: %+v %q", raws, why)
	}
	status = http.StatusServiceUnavailable
	if raws, why := read(t.Context()); raws != nil || !strings.Contains(why, "status 503") {
		t.Fatalf("unavailable: %+v %q", raws, why)
	}
	unreachable := ProvisionedReader(srv.Client(), "http://127.0.0.1:0")
	if raws, why := unreachable(t.Context()); raws != nil || !strings.Contains(why, "could not be read") {
		t.Fatalf("unreachable: %+v %q", raws, why)
	}
	if raws, why := ProvisionedReader(srv.Client(), "::")(t.Context()); raws != nil || why == "" {
		t.Fatalf("bad url: %+v %q", raws, why)
	}
	if ProvisionedReader(srv.Client()) != nil {
		t.Fatal("no url reads reports")
	}
}
