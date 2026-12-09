package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
)

// TestProviderCredentialIsABearerFromItsSecret: a provider's credential is
// a Secret key the chart hands over as an environment variable, sent as a
// bearer token; no JSON sets the token, and a credential not handed over
// stops the promoter.
func TestProviderCredentialIsABearerFromItsSecret(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"subject":"` + dA + `","result":"Fail","message":"no"}`))
	}))
	defer srv.Close()
	ps, err := ParseProviders(`[{"name":"plain","type":"http","url":"` + srv.URL + `","allowPrivate":true},` +
		`{"name":"checks","type":"http","url":"` + srv.URL + `","allowPrivate":true,"token":"literal","credential":{"secretKeyRef":{"name":"checks","key":"token"}}}]`)
	if err != nil || ps[1].Token != "" || ps[1].Credential.SecretKeyRef.Name != "checks" {
		t.Fatalf("parsed %+v %v: no JSON sets the token", ps, err)
	}
	env := map[string]string{"PACTO_GATE_CREDENTIAL_1": "s3cret"}
	if err := ReadCredentials(ps, func(k string) string { return env[k] }); err != nil || ps[1].Token != "s3cret" || ps[0].Token != "" {
		t.Fatalf("read %+v %v", ps, err)
	}
	gates, err := NewGates(ps, nil, openAny)
	if err != nil {
		t.Fatal(err)
	}
	RunChecks(t.Context(), gates, []GateCheck{{Name: "checks", Provider: "checks"}}, gateIn())
	if auth != "Bearer s3cret" {
		t.Fatalf("authorization %q", auth)
	}
	RunChecks(t.Context(), gates, []GateCheck{{Name: "plain", Provider: "plain"}}, gateIn())
	if auth != "" {
		t.Fatalf("a provider without a credential sends none: %q", auth)
	}
	err = ReadCredentials(ps, func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "Secret checks key token") || !strings.Contains(err.Error(), "PACTO_GATE_CREDENTIAL_1") {
		t.Fatalf("a credential not handed over: %v", err)
	}
}

// TestUnsignedVerdictHoldsProduction: a mira or http verdict carries no
// signature, so it is marked advisory and its Pass never clears a
// production Stage; elsewhere it counts, and an eval verdict is never
// advisory.
func TestUnsignedVerdictHoldsProduction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"subject": dA, "result": "Pass", "citation": map[string]string{"q": "1"}})
	}))
	defer srv.Close()
	gates, err := NewGates([]ProviderConfig{{Name: "hook", Type: ProviderHTTP, URL: srv.URL, AllowPrivate: true}}, nil, openAny)
	if err != nil {
		t.Fatal(err)
	}
	gates["signed"] = gateFunc(func(_ context.Context, _ GateInput, _ map[string]string) Verdict {
		return Verdict{Result: Pass, Citation: map[string]string{"run": "r"}}
	})
	checks := []GateCheck{{Name: "hook", Provider: "hook"}, {Name: "signed", Provider: "signed"}}
	staging := RunChecks(t.Context(), gates, checks, gateIn())
	if staging[0].Result != Pass || staging[0].Citation["advisory"] != "true" || staging[1].Citation["advisory"] != "" {
		t.Fatalf("outside production an advisory pass counts and says so: %+v", staging)
	}
	in := gateIn()
	in.Production = true
	prod := RunChecks(t.Context(), gates, checks, in)
	if prod[0].Result != Unknown || !strings.Contains(prod[0].Message, "never clears production") || prod[1].Result != Pass {
		t.Fatalf("production holds on an advisory pass: %+v", prod)
	}
	Mira{}.advisory()
	Webhook{}.advisory()
	if strings.Contains(prod[0].Citation["input"], "roduction") {
		t.Fatalf("the production flag never reaches a provider: %s", prod[0].Citation["input"])
	}
}

// TestProviderCredentialNeverInAVerdict pins SEC-C-068: a provider that
// echoes its bearer token in its message or citation never gets it into the
// verdict, which lands in Stage status and signed records; a body that
// fails to read is the provider's error, never a partial answer.
func TestProviderCredentialNeverInAVerdict(t *testing.T) {
	const token = "gate-canary-7c1e"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{"subject": dA, "result": "Fail", "message": "you sent " + auth, "citation": map[string]string{"auth": auth}})
	}))
	defer srv.Close()
	gates, err := NewGates([]ProviderConfig{{Name: "checks", Type: ProviderHTTP, URL: srv.URL, AllowPrivate: true, Token: token}}, nil, openAny)
	if err != nil {
		t.Fatal(err)
	}
	v := RunChecks(t.Context(), gates, []GateCheck{{Name: "checks", Provider: "checks"}}, gateIn())
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), token) || !strings.Contains(string(b), "[redacted]") || v[0].Result != Fail {
		t.Fatalf("the verdict carries the provider's credential: %s", b)
	}
	broken := bearer{token: token, base: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(iotest.ErrReader(errors.New("cut")))}, nil
	})}
	if resp, err := broken.RoundTrip(httptest.NewRequest(http.MethodPost, "https://checks.example", nil)); err == nil || resp != nil {
		t.Fatalf("a body that fails to read = %v, %v", resp, err)
	}
	if _, err := (bearer{token: token, base: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("down") })}).RoundTrip(httptest.NewRequest(http.MethodPost, "https://checks.example", nil)); err == nil {
		t.Fatal("a transport error is the error")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
