package evidenceingest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestSelfContractStatesEveryRoute: pactos/pacto-evidence states each route
// Routes registers, and only those: every operation of its OpenAPI matches
// a route of the same method and path, and it states as many operations as
// Routes registers.
func TestSelfContractStatesEveryRoute(t *testing.T) {
	raw, err := os.ReadFile("../../pactos/pacto-evidence/interfaces/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandler(nil, nil, nil).Routes(mux)
	n := 0
	for path, ops := range spec.Paths {
		for method := range ops {
			n++
			want := strings.ToUpper(method) + " " + path
			if _, pattern := mux.Handler(httptest.NewRequest(strings.ToUpper(method), path, nil)); pattern != want {
				t.Errorf("the contract states %s, which Routes serves as %q", want, pattern)
			}
		}
	}
	src, _ := os.ReadFile("ingest.go")
	routes := strings.SplitN(string(src), "func (h *Handler) Routes(", 2)[1]
	routes = strings.SplitN(routes, "\n}\n", 2)[0]
	if registered := strings.Count(routes, "mux.HandleFunc("); registered != n {
		t.Errorf("Routes registers %d routes and the contract states %d", registered, n)
	}
}
