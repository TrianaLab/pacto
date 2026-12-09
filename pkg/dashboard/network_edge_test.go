package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// edgeDoc is the part of the API document the network-edge tests read.
type edgeDoc struct {
	Paths map[string]map[string]struct {
		RequestBody json.RawMessage `json:"requestBody"`
		Parameters  []struct {
			Name   string `json:"name"`
			In     string `json:"in"`
			Schema struct {
				Maximum *float64 `json:"maximum"`
			} `json:"schema"`
		} `json:"parameters"`
	} `json:"paths"`
}

func exportedDoc(t *testing.T) edgeDoc {
	t.Helper()
	raw, err := ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc edgeDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestEveryRouteHasABodyCap: every operation that takes a request body
// refuses one over 1 MiB with 413 before its handler runs, so no route reads
// an unbounded body into memory. The routes outside the document cap their
// own: /auth/token (maxTokenBody), /mcp (the MCP SDK's 4 MiB), the OTLP
// receiver (maxReceiverBody), the evidence envelope (MaxEnvelopeBytes) and the
// member link (MaxFrameBytes per frame).
func TestEveryRouteHasABodyCap(t *testing.T) {
	mux := http.NewServeMux()
	api := humago.New(mux, APIConfig())
	s := &Server{}
	s.stubProvidersForSchemaExport()
	s.RegisterOperations(api)
	registerOfflineOperations(api)
	param := regexp.MustCompile(`\{[^}]+\}`)
	big := `{"x":"` + strings.Repeat("a", 1<<20) + `"}`
	var bodies int
	for path, ops := range exportedDoc(t).Paths {
		for method, op := range ops {
			if op.RequestBody == nil {
				continue
			}
			bodies++
			r := httptest.NewRequest(strings.ToUpper(method), param.ReplaceAllString(path, "x"), strings.NewReader(big))
			r.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Errorf("%s %s with a body over 1 MiB = %d, want 413", method, path, rec.Code)
			}
		}
	}
	if bodies < 10 {
		t.Fatalf("the document lists %d operations with a body; the walk no longer reaches them", bodies)
	}
}

// listCaps are the list routes whose page size the server caps itself (a
// larger limit is cut to the cap or refused), named with the cap. Every other
// limit or page size declares its maximum in the document.
var listCaps = map[string]int{
	"/api/fleet/attention": fleet.MaxAttentionLimit,
	"/api/fleet/entities":  fleet.MaxEntityLimit,
	"/api/fleet/services":  fleet.MaxSearchLimit,
	"/api/fleet/map/nodes": fleet.MaxMapNodes,
	"/api/fleet/related":   fleet.Budgets().Defaults.MaxPageSize,
	// Affected pages through fleet.PageSize, as related does.
	"/api/fleet/affected": fleet.Budgets().Defaults.MaxPageSize,
	// Installations pages one child's services and cost its rows, each
	// at most MaxSearchLimit.
	"/api/fleet/installations": fleet.MaxSearchLimit,
	"/api/fleet/cost":          fleet.MaxSearchLimit,
}

// TestEveryListRouteHasAServerCap: every route that pages a list bounds the
// page, so no request makes the server serialize a list of any length.
func TestEveryListRouteHasAServerCap(t *testing.T) {
	var lists int
	for path, ops := range exportedDoc(t).Paths {
		for method, op := range ops {
			for _, p := range op.Parameters {
				if p.In != "query" || (p.Name != "limit" && p.Name != "pageSize") {
					continue
				}
				lists++
				capped, listed := listCaps[path]
				switch {
				case p.Schema.Maximum != nil && *p.Schema.Maximum <= 5000:
				case listed && capped > 0 && capped <= 5000:
				default:
					t.Errorf("%s %s: %s declares no maximum and the server names no cap", method, path, p.Name)
				}
			}
		}
	}
	if lists < 10 {
		t.Fatalf("the document lists %d paged routes; the walk no longer reaches them", lists)
	}
}
