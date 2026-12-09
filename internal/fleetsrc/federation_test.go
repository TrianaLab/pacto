package fleetsrc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

var fedNow = func() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) }

// TestInstallationSourceReadsAChild (26g, KB-S14-4): the parent sends the
// federation path and the child's token and keeps the child's answer.
func TestInstallationSourceReadsAChild(t *testing.T) {
	var path, auth string
	child := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, auth = r.Header.Get(fleet.FederationPathHeader), r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"installation":"key-eu","version":"5.0.0","completeness":"complete","total":1,"services":[{"domain":"pay","name":"api"}]}`))
	}))
	defer child.Close()
	s := NewInstallationSource(InstallationSpec{Name: "eu", URL: child.URL + "/", Token: "t"}, []string{"key-root"}, nil, fedNow)
	col, err := s.Collect(context.Background())
	if err != nil || col.Installation == nil || col.Installation.Installation != "key-eu" || path != "key-root" || auth != "Bearer t" ||
		s.ID() != "pacto-installation:eu" || s.Kind() != fleet.SourceKindInstallation {
		t.Fatalf("%+v %v %q %q", col, err, path, auth)
	}
}

// TestInstallationSourceUnread (A5): an unreachable child, a refusal and a
// body that is no answer leave the child unavailable and named; a code this
// Pacto does not catalogue marks it newer and partial.
func TestInstallationSourceUnread(t *testing.T) {
	for _, c := range []struct {
		name, body string
		status     int
		code       string
		newer      bool
	}{
		{"cycle", `{"code":"FederationCycle","message":"x"}`, http.StatusConflict, "FederationCycle", false},
		{"newer", `{"code":"SomethingNew"}`, http.StatusConflict, "SomethingNew", true},
		{"forged", `{"code":"no\nway"}`, http.StatusForbidden, fleet.InstallationUnread, false},
		{"garbage", `not json`, http.StatusOK, fleet.InstallationUnread, false},
	} {
		child := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		col, _ := NewInstallationSource(InstallationSpec{Name: "eu", URL: child.URL}, nil, nil, fedNow).Collect(context.Background())
		child.Close()
		if col.Installation != nil || col.State.Error.Code != c.code || (len(col.Limitations) == 1) != c.newer ||
			c.newer != (col.State.Status == fleet.SourcePartial) || !strings.Contains(col.State.Error.Message, "installation eu") {
			t.Errorf("%s: %+v %+v", c.name, col.State, col.Limitations)
		}
	}
	col, _ := NewInstallationSource(InstallationSpec{Name: "gone", URL: "http://127.0.0.1:1"}, nil, nil, fedNow).Collect(context.Background())
	if col.State.Status != fleet.SourceUnavailable || !strings.Contains(col.State.Error.Message, "unreachable") {
		t.Fatalf("%+v", col.State)
	}
	col, _ = NewInstallationSource(InstallationSpec{Name: "bad", URL: "http://bad host"}, nil, nil, fedNow).Collect(context.Background())
	if col.State.Status != fleet.SourceUnavailable {
		t.Fatalf("%+v", col.State)
	}
}

// TestSourceClientRefusesRedirects: a source read with no injected client
// never follows a redirect away from the address a person set.
func TestSourceClientRefusesRedirects(t *testing.T) {
	away := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the redirect was followed") }))
	defer away.Close()
	child := httptest.NewServer(http.RedirectHandler(away.URL, http.StatusFound))
	defer child.Close()
	if c := sourceClient(); c.Timeout == 0 {
		t.Fatal("sourceClient has no timeout")
	}
	col, _ := NewOpenCostSource(OpenCostSpec{Name: "eu", URL: child.URL, Currency: "EUR"}, nil, fedNow).Collect(context.Background())
	if col.State == nil || col.State.Status != fleet.SourceUnavailable {
		t.Fatalf("state = %+v, want unavailable", col.State)
	}
}

// sentNothing is a client that fails the test when it sends a request.
func sentNothing(t *testing.T) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		t.Errorf("a request was sent to %s with Authorization %q", r.URL, r.Header.Get("Authorization"))
		return nil, http.ErrHandlerTimeout
	})}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestTokenNeverTravelsOverPlainHTTP (452-R1, go-internal-07, D10): a child
// installation or OpenCost URL over plain http to a host that is neither
// loopback nor an in-cluster Service name, read from inside the cluster, is
// unavailable with the reason and no request carries the token; the same URL
// with no token is read.
func TestTokenNeverTravelsOverPlainHTTP(t *testing.T) {
	defer func(f func() bool) { inCluster = f }(inCluster)
	inCluster = func() bool { return false }
	col, _ := NewInstallationSource(InstallationSpec{Name: "eu", URL: "http://child.example.com", Token: "fleet-read"}, nil, sentNothing(t), fedNow).Collect(context.Background())
	if col.State == nil || col.State.Status != fleet.SourceUnavailable || !strings.Contains(col.State.Error.Message, "https") ||
		strings.Contains(col.State.Error.Message, "fleet-read") {
		t.Errorf("installation: %+v", col.State)
	}
	col, _ = NewOpenCostSource(OpenCostSpec{Name: "eu", URL: "http://opencost.example.com", Currency: "EUR", Token: "reader"}, sentNothing(t), costNow).Collect(context.Background())
	if col.State == nil || col.State.Status != fleet.SourceUnavailable || !strings.Contains(col.State.Error.Message, "https") {
		t.Errorf("opencost: %+v", col.State)
	}
	if err := CheckTokenURL("opencost", "http://opencost.opencost.svc:9003", "reader"); err == nil {
		t.Error("a .svc name outside a cluster took the token over http")
	}
	inCluster = func() bool { return true }
	if err := CheckTokenURL("opencost", "http://opencost.opencost.svc:9003", "reader"); err != nil {
		t.Errorf("in-cluster Service name: %v", err)
	}
}

// TestFederationAnswerOverTheBoundIsNamed: a child answer larger than the
// bound is refused with the bound named, never read truncated.
func TestFederationAnswerOverTheBoundIsNamed(t *testing.T) {
	child := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"installation":"key-eu"}` + strings.Repeat(" ", maxFederationBytes)))
	}))
	defer child.Close()
	col, _ := NewInstallationSource(InstallationSpec{Name: "eu", URL: child.URL}, nil, nil, fedNow).Collect(context.Background())
	if col.Installation != nil || col.State == nil || !strings.Contains(col.State.Error.Message, "larger than") {
		t.Fatalf("%+v %+v", col.Installation, col.State)
	}
}
