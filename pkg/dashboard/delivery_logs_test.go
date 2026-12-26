package dashboard

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

type loggingDelivery struct {
	*fakeDelivery
	tail int
	err  error
}

func (d *loggingDelivery) Logs(_ context.Context, ns, svc string, tail int) ([]delivery.PodLog, error) {
	d.tail = tail
	return []delivery.PodLog{{Pod: svc + "-0", Lines: []string{"in " + ns}}}, d.err
}

// TestDeliveryLogs (cold test 13 C16): each pod's newest lines as the
// caller reads them, 100 when no tail is asked; a host that reads no logs
// and a read that fails say why; a namespace out of scope is refused.
func TestDeliveryLogs(t *testing.T) {
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	logs := func(api DeliveryAPI, o Options, query string) (int, map[string]any) {
		o.Fleet, o.Auth = ownedFleet(t), auth
		return call(t, http.MethodGet, startDeliveryAPI(t, api, o)+"/api/delivery/logs?"+query, nil)
	}
	d := &loggingDelivery{fakeDelivery: ladderCluster()}
	code, out := logs(d, Options{}, "namespace=shop&service=web")
	if pods, _ := out["pods"].([]any); code != http.StatusOK || len(pods) != 1 || d.tail != delivery.LogTail || pods[0].(map[string]any)["lines"].([]any)[0] != "in shop" {
		t.Fatalf("logs: %d %v", code, out)
	}
	if logs(d, Options{}, "namespace=shop&service=web&tail=5"); d.tail != 5 {
		t.Fatalf("tail: %d", d.tail)
	}
	if code, out := logs(ladderCluster(), Options{}, "namespace=shop&service=web"); code != http.StatusOK || out["why"] != "this dashboard reads no logs" {
		t.Fatalf("reads none: %d %v", code, out)
	}
	d.err = errors.New("forbidden")
	if code, out := logs(d, Options{}, "namespace=shop&service=web"); code != http.StatusOK || out["why"] != refusal.CauseHidden { // SEC-C2-WEB-03: a shared dashboard caller is remote
		t.Fatalf("read error: %d %v", code, out)
	}
	if code, _ := logs(nil, Options{}, "namespace=shop&service=web"); code < 400 {
		t.Fatalf("no client: %d", code)
	}
	if code, _ := logs(d, Options{DeliveryNamespace: "prod"}, "namespace=shop&service=web"); code != http.StatusNotFound {
		t.Fatalf("out of scope: %d", code)
	}
}
