package delivery

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"

	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v4/pkg/netguard"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// GateRuntime is the built-in claim gate: what the running version does
// against what its contract declares, as the node agent saw it.
const GateRuntime = "pacto.runtime"

// Window is the time a gate judges, with absolute bounds so a citation re-runs
// over exactly the same span.
type Window struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// GateInput is the gate protocol's input: one operation, one Stage and facet,
// the versions under check and the window to judge.
type GateInput struct {
	OperationUID string     `json:"operationUID"`
	Stage        StageRef   `json:"stage"`
	Service      ServiceRef `json:"service"`
	Facet        string     `json:"facet"`
	// Subjects are the digests under check: the version the operation applied.
	Subjects []string `json:"subjects"`
	// Version is the contract service.version of the version under check,
	// when the plan could read it.
	Version string `json:"version,omitempty"`
	Window  Window `json:"window"`
	// Contract is the digest-pinned contract the version ships and Suite the
	// check in it to run. Only the suite gate sets them, for its runner.
	Contract string `json:"contract,omitempty"`
	Suite    *Suite `json:"suite,omitempty"`
	// Challenge is fresh for every check (16 random bytes in hex). A suite
	// runner echoes it in its signed answer, so an answer signed for an
	// earlier check cannot be replayed for this one.
	Challenge string `json:"challenge,omitempty"`
	// Production says the Stage under check is a production one: an
	// advisory provider's Pass then holds for a person. It never reaches
	// a provider.
	Production bool `json:"-"`
}

// Suite is one check a contract ships: its name, its file in the bundle and
// the sha256 of the file's bytes.
type Suite struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

// Gate answers Pass, Fail or Unknown for one input, with a citation that can
// be re-run. A gate that cannot read what it needs answers Unknown.
type Gate interface {
	Check(ctx context.Context, in GateInput, params map[string]string) Verdict
}

// Provider types delivery.gates.providers may configure.
const (
	ProviderMira = "mira"
	ProviderHTTP = "http"
)

// ProviderConfig is one gate provider set in delivery.gates.providers. Its URL
// is operator configuration: a Stage only names a provider, and an agent can
// name nothing, so no request can point the promoter at a host of its choosing.
type ProviderConfig struct {
	Name string `json:"name"`
	Type string `json:"type"`
	URL  string `json:"url"`
	// AllowPlainHTTP lets a provider off loopback use http://. Nothing then
	// protects its answers in transit, so it is for test clusters only.
	AllowPlainHTTP bool `json:"allowPlainHTTP,omitempty"`
	// AllowPrivate lets the promoter dial the provider on a loopback,
	// private or link-local address, for a provider a person runs inside
	// the cluster. Without it such an address is refused when it is dialed,
	// after name resolution, so a name that resolves into the cluster network
	// or to a metadata endpoint gets no request.
	AllowPrivate bool `json:"allowPrivate,omitempty"`
	// Signers are the runners an eval provider trusts, each a named public
	// key or keyless identity: an answer counts only when one of them signed
	// it, and the verdict names the one that did. An eval provider needs at
	// least one; other providers take none.
	Signers []TrustedKey `json:"signers,omitempty"`
	// Credential names the Secret key the chart hands the promoter as
	// PACTO_GATE_CREDENTIAL_<index> (CredentialEnv); Token is that value,
	// which only the promoter sets and no JSON carries.
	Credential *Credential `json:"credential,omitempty"`
	Token      string      `json:"-"`
	// Query is, on a prometheus or grafana source, the PromQL instant
	// query that answers the share of the error budget left (1 untouched,
	// 0 spent), with {{service}} and {{environment}} filled in.
	Query string `json:"query,omitempty"`
	// Datasource is, on a grafana source, the uid of the Prometheus data
	// source the query runs on through Grafana's data source proxy.
	Datasource string `json:"datasource,omitempty"`
	// SLOs is, on an openslo source, the OpenSLO YAML whose SLOs define the
	// error budgets; their Prometheus queries run on URL.
	SLOs string `json:"slos,omitempty"`
	// Objective is, on a mira provider, the share of server spans that
	// must succeed (such as 0.999): with it Mira also answers the error
	// budget, over Window (a Go duration, default 1h).
	Objective float64 `json:"objective,omitempty"`
	Window    string  `json:"window,omitempty"`
}

// Credential is a provider's credential: a key of a Secret in the
// promoter's namespace (delivery.namespace), sent as a bearer token. A
// literal is never configuration.
type Credential struct {
	SecretKeyRef struct {
		Name string `json:"name"`
		Key  string `json:"key"`
	} `json:"secretKeyRef"`
}

// CredentialEnv is the variable the chart sets from the credential of the
// i-th entry of delivery.gates.providers.
func CredentialEnv(i int) string { return fmt.Sprintf("PACTO_GATE_CREDENTIAL_%d", i) }

// ReadCredentials sets the Token of each provider that names a credential
// from getenv; a credential the chart did not hand over is an error.
func ReadCredentials(ps []ProviderConfig, getenv func(string) string) error {
	for i := range ps {
		if ps[i].Credential == nil {
			continue
		}
		if ps[i].Token = getenv(CredentialEnv(i)); ps[i].Token == "" {
			return fmt.Errorf("gate provider %q: its credential, Secret %s key %s, is empty or not handed over as %s",
				ps[i].Name, ps[i].Credential.SecretKeyRef.Name, ps[i].Credential.SecretKeyRef.Key, CredentialEnv(i))
		}
	}
	return nil
}

// bearer sends a provider's credential on every request. Redirects are
// refused (noRedirects), so it reaches only the provider's own URL.
type bearer struct {
	token string
	base  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	resp, err := b.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	// A provider that echoes the credential never gets it into a verdict,
	// which lands in Stage status and signed records (SEC-C-068). Bounded
	// one past maxAnswer, so an answer over it is still refused as one.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(bytes.ReplaceAll(data, []byte(b.token), []byte("[redacted]"))))
	return resp, nil
}

// withCredential is client sending token, client itself without one.
func withCredential(client *http.Client, token string) *http.Client {
	if token == "" {
		return client
	}
	c := *client
	base := c.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	c.Transport = bearer{token, base}
	return &c
}

// advisor is a provider whose verdicts carry no signature (mira and http):
// they inform, and never clear a production Stage.
type advisor interface{ advisory() }

func (Mira) advisory()    {}
func (Webhook) advisory() {}

// ParseProviders decodes the --gate-providers flag (a JSON list).
func ParseProviders(s string) ([]ProviderConfig, error) {
	if s == "" {
		return nil, nil
	}
	var ps []ProviderConfig
	if err := json.Unmarshal([]byte(s), &ps); err != nil {
		return nil, fmt.Errorf("gate providers: %w", err)
	}
	return ps, nil
}

// NewGates builds the configured providers. Names starting with "pacto." are
// the built-in gates' and cannot be taken. open turns a runner key into the
// check of a signed answer (pkg/signing.OpenKey).
func NewGates(configs []ProviderConfig, client *http.Client, open func(TrustedKey) (func(bundle []byte) error, error)) (map[string]Gate, error) {
	client = noRedirects(client)
	gates, seen := map[string]Gate{}, map[string]bool{}
	for _, c := range configs {
		switch {
		case c.Name == "" || strings.HasPrefix(c.Name, "pacto."):
			return nil, fmt.Errorf("gate provider name %q: empty or reserved", c.Name)
		case seen[c.Name]:
			return nil, fmt.Errorf("gate provider %q is configured twice", c.Name)
		}
		seen[c.Name] = true
		if err := checkProviderURL(c); err != nil {
			return nil, err
		}
		if c.Type != ProviderEval && len(c.Signers) > 0 {
			return nil, fmt.Errorf("gate provider %q: only an eval provider takes signers", c.Name)
		}
		client, err := providerClient(client, c)
		if err != nil {
			return nil, err
		}
		client = withCredential(client, c.Token)
		switch c.Type {
		case ProviderPrometheus, ProviderGrafana, ProviderOpenSLO:
			continue // an error budget source: NewBudgets builds it
		case ProviderMira:
			gates[c.Name] = Mira{URL: c.URL, Client: client}
		case ProviderHTTP:
			gates[c.Name] = Webhook{URL: c.URL, Client: client}
		case ProviderEval:
			if len(c.Signers) == 0 {
				return nil, fmt.Errorf("gate provider %q: an eval provider needs signers, the runner keys or keyless identities whose signed answers it trusts: whoever ran the exam must sign its result", c.Name)
			}
			verify, err := RunnersOf(c.Signers, open)
			if err != nil {
				return nil, fmt.Errorf("gate provider %q: %w", c.Name, err)
			}
			gates[c.Name] = Eval{URL: c.URL, Client: client, Verify: verify}
		default:
			return nil, fmt.Errorf("gate provider %q: type %q is not mira, http, eval, prometheus, grafana or openslo", c.Name, c.Type)
		}
	}
	return gates, nil
}

// checkProviderURL refuses a provider url that is not http(s)://host, is
// plain http off loopback without allowPlainHTTP, or carries credentials.
func checkProviderURL(c ProviderConfig) error {
	u, err := url.Parse(c.URL)
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		return fmt.Errorf("gate provider %q: url %q must be http(s)://host", c.Name, where(c.URL))
	case u.Scheme == "http" && !c.AllowPlainHTTP && !netguard.IsLoopback(u.Hostname()):
		// A verdict lands in a signed record: whoever can forge the answer
		// in transit could get a Pass signed.
		return fmt.Errorf("gate provider %q: url %q is plain http, so anyone on the network path could forge its verdicts: use https (http is allowed only on loopback, or with allowPlainHTTP on a test cluster)", c.Name, where(c.URL))
	case u.User != nil:
		// Verdict messages land in Operation status and signed records.
		return fmt.Errorf("gate provider %q: the url must not carry a user or password", c.Name)
	}
	return nil
}

// errInternalProvider is the dial of a provider on an internal address that
// does not set allowPrivate. The check reads Unknown, never Pass.
var errInternalProvider = errors.New("its address is loopback, private or link-local, and the provider does not set allowPrivate")

// errProxiedProvider is a provider request an HTTP(S) proxy would carry:
// the proxy picks the address it reaches, past the dial check.
var errProxiedProvider = errors.New("it would go through the HTTP(S) proxy the environment names, which reaches addresses the promoter cannot check, and the provider does not set allowPrivate")

// providerClient is client with its dials kept off internal addresses and
// its requests off any proxy, unless the provider sets allowPrivate.
func providerClient(client *http.Client, c ProviderConfig) (*http.Client, error) {
	if c.AllowPrivate {
		return client, nil
	}
	base, ok := client.Transport.(*http.Transport)
	if client.Transport != nil && !ok {
		return nil, fmt.Errorf("gate provider %q: its client's transport cannot be kept off internal addresses: set allowPrivate", c.Name)
	}
	if base == nil {
		base = http.DefaultTransport.(*http.Transport)
	}
	direct := base.Clone()
	if proxy := base.Proxy; proxy != nil {
		direct.Proxy = func(r *http.Request) (*url.URL, error) {
			if u, err := proxy(r); err != nil || u != nil {
				return nil, errProxiedProvider
			}
			return nil, nil
		}
	}
	guarded := *client
	guarded.Transport = netguard.Transport(direct, errInternalProvider, nil)
	return &guarded, nil
}

// RunChecks runs a Stage's verify checks at once, so they take as long as
// the slowest one, not their sum. Every verdict cites its provider, the exact
// input and the params, so it can be run again. A Pass that cites nothing is
// Unknown: a verdict counts only if it can be re-run.
func RunChecks(ctx context.Context, gates map[string]Gate, checks []GateCheck, in GateInput) []Verdict {
	out := make([]Verdict, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Go(func() { out[i] = runCheck(ctx, gates, c, in) })
	}
	wg.Wait()
	return out
}

// CheckTimeout bounds one gate check, so a slow provider cannot stall the
// reconciles waiting on it. A check that runs out of time is Unknown, never Pass.
var CheckTimeout = time.Minute

// checkWithin runs one check, giving up on it after CheckTimeout even when the
// gate ignores its context. A gate that panics is Unknown: a bug in one
// provider must not take the whole promoter down. A call the gate could not
// complete is the verdict's cause, apart from its message (refusal.Cause):
// the promoter persists the verdict, which remote callers read in fixed
// words (sec-c p12 fixI).
func checkWithin(ctx context.Context, g Gate, in GateInput, params map[string]string) Verdict {
	ctx, causes := refusal.CollectCauses(ctx)
	v := checkOrTimeout(ctx, g, in, params)
	v.Cause = causes()
	return v
}

func checkOrTimeout(ctx context.Context, g Gate, in GateInput, params map[string]string) Verdict {
	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	done := make(chan Verdict, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- Verdict{Result: Unknown, Message: fmt.Sprintf("the check failed: %v", r)}
			}
		}()
		done <- g.Check(ctx, in, params)
	}()
	select {
	case v := <-done:
		return v
	case <-ctx.Done():
		return Verdict{Result: Unknown, Message: fmt.Sprintf("the check did not answer within %s: %v", CheckTimeout, ctx.Err())}
	}
}

func runCheck(ctx context.Context, gates map[string]Gate, c GateCheck, in GateInput) Verdict {
	v := Verdict{Result: Unknown, Message: fmt.Sprintf("no gate provider named %q is configured", c.Provider)}
	params := providerParams(c)
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce) // crypto/rand.Read never fails
	in.Challenge = hex.EncodeToString(nonce)
	if g := gates[c.Provider]; g != nil {
		v = checkWithin(ctx, g, in, params)
		if v.Result == Pass && len(v.Citation) == 0 {
			v.Result, v.Message = Unknown, "the gate passed but gave no citation to re-run: "+v.Message
		}
	}
	if v.Citation == nil {
		v.Citation = map[string]string{}
	}
	if _, ok := gates[c.Provider].(advisor); ok {
		v.Citation["advisory"] = "true"
		if in.Production && v.Result == Pass {
			v.Result, v.Message = Unknown, "advisory: provider "+c.Provider+" signs no verdict, so its pass never clears production; a person decides: "+v.Message
		}
	}
	inJSON, _ := json.Marshal(in)
	pJSON, _ := json.Marshal(params)
	v.Citation["provider"], v.Citation["input"], v.Citation["params"] = c.Provider, string(inJSON), string(pJSON)
	v.Gate, v.Phase = c.Name, "verify"
	return v
}

// providerParams are the params a check sends its provider. The suite, its
// pin and the model ask reach the provider only from the typed fields, the
// ones the pacto.suites pre-gate checked: such params are dropped.
func providerParams(c GateCheck) map[string]string {
	params := maps.Clone(c.Params)
	typed := map[string]string{"suite": c.Suite, "suiteDigest": c.SuiteDigest, "requireObservedModel": ""}
	if c.RequireObservedModel {
		typed["requireObservedModel"] = "true"
	}
	for k, val := range typed {
		delete(params, k)
		if val == "" {
			continue
		}
		if params == nil {
			params = map[string]string{}
		}
		params[k] = val
	}
	return params
}

// Worst is the combined result of verdicts: Fail over Unknown over Pass.
func Worst(vs []Verdict) Result {
	r := Pass
	for _, v := range vs {
		r = worse(r, v.Result)
	}
	return r
}

// Rerun runs a cited verdict again, the way the promoter re-checks a cause an
// agent cites. Only the cited window is taken from the citation, and it must
// lie inside base.Window (from when the version under check was applied until
// now): the gate, its params, the service and the versions under check are
// this Stage's own, so a citation cannot loosen a threshold, point at another
// service or borrow an incident from before this version ran. A gate this
// Stage does not run, or a citation that does not decode or fit, is Unknown.
func Rerun(ctx context.Context, gates map[string]Gate, checks []GateCheck, base GateInput, cited Verdict) Verdict {
	c := GateCheck{Name: cited.Gate, Provider: cited.Gate}
	if i := slices.IndexFunc(checks, func(c GateCheck) bool { return c.Name == cited.Gate }); i >= 0 {
		c = checks[i]
	} else if !strings.HasPrefix(cited.Gate, "pacto.") {
		return Verdict{Gate: cited.Gate, Phase: "verify", Result: Unknown, Message: "this Stage runs no gate named " + cited.Gate}
	}
	if raw := cited.Citation["input"]; raw != "" {
		var in GateInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			return Verdict{Gate: cited.Gate, Phase: "verify", Result: Unknown, Message: "the cited input does not decode: " + err.Error()}
		}
		if in.Window.From.Before(base.Window.From) || in.Window.To.After(base.Window.To) {
			return Verdict{Gate: cited.Gate, Phase: "verify", Result: Unknown, Message: fmt.Sprintf(
				"the cited window %s to %s is outside the time the version under check has run (%s to %s)",
				ts3339(in.Window.From), ts3339(in.Window.To), ts3339(base.Window.From), ts3339(base.Window.To))}
		}
		base.Window = in.Window
	}
	return runCheck(ctx, gates, c, base)
}

// maxAnswer bounds a gate provider's verdict answer: a verdict, its citation
// and a signed runner answer fit well within 1 MiB.
const maxAnswer = 1 << 20

// noRedirects is client, copied, refusing to follow a redirect: a provider
// that answers 307 would otherwise have the promoter post gate input again to
// a URL of its choosing, plain http or a metadata endpoint included. A
// redirect is an answer that is not 2xx, so the verdict is Unknown.
func noRedirects(client *http.Client) *http.Client {
	c := &http.Client{}
	if client != nil {
		*c = *client
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// Doer sends one HTTP request: an *http.Client, or anything that answers like
// one. The browser demo answers a suite gate in the tab this way, without
// linking an HTTP client and TLS into its download.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// postJSON posts body to u and decodes a 2xx answer into out, tolerating
// fields it does not know: a provider's answer is not a schema Pacto owns.
// Its errors name the provider by where(u) and never echo the answer's body:
// they end up in Operation status and signed records.
// An answer over limit bytes is refused.
func postJSON(ctx context.Context, client Doer, u string, limit int, body, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("%s: the gate provider url does not parse", where(u))
	}
	req.Header.Set("Content-Type", "application/json")
	return doJSON(client, req, u, limit, out)
}

// doJSON sends req to the provider at u and decodes a 2xx answer into out,
// with postJSON's errors. An answer over limit bytes is refused.
func doJSON(client Doer, req *http.Request, u string, limit int, out any) error {
	resp, err := send(client, req, u)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if len(data) > limit {
		return fmt.Errorf("%s answered more than %d MiB", where(u), limit>>20)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s answered something that is not the expected JSON", where(u))
	}
	return nil
}

// send sends req to the provider at u and answers its 2xx response, with
// postJSON's errors otherwise; the caller closes the body.
func send(client Doer, req *http.Request, u string) (*http.Response, error) {
	resp, err := client.Do(req)
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err // its text repeats the url, query and all
	}
	if err != nil {
		return nil, fmt.Errorf("%s did not answer: %w", where(u), err)
	}
	if resp.StatusCode/100 != 2 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%s answered %d", where(u), resp.StatusCode)
	}
	return resp, nil
}

// where names a provider URL for messages: scheme, host and path, with no
// user, password or query.
func where(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return "the gate provider"
	}
	return p.Scheme + "://" + p.Host + p.Path
}

// Webhook is the plug-in format: any monitoring tool can be a gate behind a
// URL that takes {"input": GateInput, "params": {...}} and answers
// {"subject": "sha256:...", "result": "Pass|Fail|Unknown", "message": "...",
// "citation": {...}}. subject is the version it judged, one of the input's
// subjects: an answer about another version, or that names none, is Unknown.
type Webhook struct {
	URL    string
	Client *http.Client
}

// Check implements Gate.
func (w Webhook) Check(ctx context.Context, in GateInput, params map[string]string) Verdict {
	var a struct {
		Subject  string            `json:"subject"`
		Result   Result            `json:"result"`
		Message  string            `json:"message"`
		Citation map[string]string `json:"citation"`
	}
	err := postJSON(ctx, w.Client, w.URL, maxAnswer, map[string]any{"input": in, "params": params}, &a)
	switch {
	case err != nil:
		return Verdict{Result: Unknown, Message: refusal.Cause(ctx, err)}
	case a.Result != Pass && a.Result != Fail && a.Result != Unknown:
		return Verdict{Result: Unknown, Message: fmt.Sprintf("%s answered result %q", where(w.URL), a.Result)}
	case !slices.Contains(in.Subjects, a.Subject):
		return Verdict{Result: Unknown, Message: fmt.Sprintf("%s judged %q, not the version under check", where(w.URL), a.Subject)}
	case a.Result == Pass && len(a.Citation) == 0:
		// Judge the provider's own citation: the subject added below is not
		// something to re-run.
		return Verdict{Result: Unknown, Message: "the gate passed but gave no citation to re-run: " + a.Message}
	}
	if a.Citation == nil {
		a.Citation = map[string]string{}
	}
	a.Citation["subject"] = a.Subject
	return Verdict{Result: a.Result, Message: a.Message, Citation: a.Citation}
}
