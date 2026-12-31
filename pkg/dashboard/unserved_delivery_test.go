package dashboard

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// TestEveryDeliveryRouteRefusesWhenDeliveryIsAbsent: on a dashboard that
// serves no delivery (Options.Delivery unset: profile observe, the browser
// demo's observing fleets), every route of the published API under
// /api/delivery/ answers the DeliveryAbsent refusal, the one sentence every
// surface says it in, never a bare "404 page not found" a page can only show
// as a failed load (cold test W8: Delivery of the small fleet).
func TestEveryDeliveryRouteRefusesWhenDeliveryIsAbsent(t *testing.T) {
	raw, err := ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	base := startServer(t, NewServer(Options{UI: testUI()}))
	param := regexp.MustCompile(`\{[^}]+\}`)
	n := 0
	for p, ops := range doc.Paths {
		if !strings.HasPrefix(p, "/api/delivery/") {
			continue
		}
		for m := range ops {
			n++
			code, body := call(t, strings.ToUpper(m), base+param.ReplaceAllString(p, "x"), nil)
			if code != http.StatusNotFound || body["code"] != "DeliveryNotInstalled" {
				t.Errorf("%s %s: %d %v, want the DeliveryAbsent refusal", strings.ToUpper(m), p, code, body)
			}
		}
	}
	if n == 0 {
		t.Fatal("the published API lists no delivery route")
	}
}
