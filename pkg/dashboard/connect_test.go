package dashboard

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestConnectRoute: /api/connect answers the http client configuration for
// the origin the request reached, narrowed by scope, with no token, and
// says whether this host serves MCP.
func TestConnectRoute(t *testing.T) {
	base := mapServer(t, Options{MCPServed: true})
	var got struct {
		ConnectSettings
		Served bool `json:"served"`
	}
	getJSON(t, base+"/api/connect?scope=read-only", http.StatusOK, &got)
	raw, _ := json.Marshal(got.Client)
	if want := `{"mcpServers":{"pacto":{"type":"http","url":"` + base + `/mcp?scope=read-only"}}}`; string(raw) != want || !got.Served ||
		!strings.Contains(got.Note, "emergency access") || strings.Contains(strings.ToLower(string(raw)), "token") {
		t.Fatalf("%s %+v", raw, got)
	}
	expectStatus(t, base+"/api/connect?scope=admin", http.StatusUnprocessableEntity)
	// Behind a TLS-terminating proxy the origin is https.
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/connect", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(got.Client); !strings.Contains(string(raw), `"url":"https://`+strings.TrimPrefix(base, "http://")+`/mcp"`) {
		t.Errorf("behind an https proxy: %s", raw)
	}
}

func TestConnectRecipe(t *testing.T) {
	c, err := ConnectRecipe("", "", "")
	raw, _ := json.Marshal(c.Client)
	if err != nil || string(raw) != `{"mcpServers":{"pacto":{"args":["mcp"],"command":"pacto"}}}` {
		t.Errorf("stdio: %v %s", err, raw)
	}
	c, _ = ConnectRecipe("https://pacto.example/", "authoring", "")
	if raw, _ := json.Marshal(c.Client); string(raw) != `{"mcpServers":{"pacto":{"type":"http","url":"https://pacto.example/mcp?scope=authoring"}}}` {
		t.Errorf("http: %s", raw)
	}
	for _, args := range [][2]string{{"", "read-only"}, {"https://x", "admin"}} {
		if _, err := ConnectRecipe(args[0], args[1], ""); err == nil {
			t.Errorf("%v: no refusal", args)
		} else if r, _ := refusal.As(err); r == nil || r.Code != refusal.ArgumentInvalid {
			t.Errorf("%v: %v", args, err)
		}
	}
}
