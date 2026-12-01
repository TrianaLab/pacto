package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func producersOf(l ProducerList, err error) func(context.Context) (ProducerList, error) {
	return func(context.Context) (ProducerList, error) { return l, err }
}

func TestProducerRouteServesList(t *testing.T) {
	want := ProducerList{Level: "govern", AsOf: "2026-11-20T10:00:00Z", Completeness: fleet.CompletenessPartial,
		Producers: []ProducerView{{Ref: "r/platform/producers/p:1.0.0@sha256:ab", Name: "p", Version: "1.0.0", Type: "provider", UsedBy: []string{"postgresql"},
			Clusters: []ProducerCluster{{Member: "eu-prod", State: "unread", Next: "pacto block get", Prompt: "apply"}}}}}
	srv := statsServer(t, Options{Producers: producersOf(want, nil)})
	code, body := fetch(t, srv, "/api/fleet/producers")
	var got ProducerList
	if err := json.Unmarshal([]byte(body), &got); code != http.StatusOK || err != nil {
		t.Fatalf("status %d, %v: %s", code, err, body)
	}
	if len(got.Producers) != 1 || got.Producers[0].Clusters[0].State != "unread" || got.Completeness != fleet.CompletenessPartial {
		t.Errorf("list = %+v", got)
	}
}

// TestProducerRouteErrorIsProblem: producers that could not be read are a
// 502 problem, never an empty list.
func TestProducerRouteErrorIsProblem(t *testing.T) {
	srv := statsServer(t, Options{Producers: producersOf(ProducerList{}, errors.New("401 from ghcr.io"))})
	code, body := fetch(t, srv, "/api/fleet/producers")
	if code != http.StatusBadGateway || !strings.Contains(body, "401 from ghcr.io") || strings.Contains(body, `"producers"`) {
		t.Errorf("status %d: %s", code, body)
	}
}

func TestProducerRouteAbsentWithoutReader(t *testing.T) {
	srv := statsServer(t, Options{})
	if code, _ := fetch(t, srv, "/api/fleet/producers"); code != http.StatusNotFound {
		t.Errorf("status %d, want 404", code)
	}
}
