package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Error budget sources delivery.gates.providers may configure beside the
// health gates: each answers how much of a service's error budget remains,
// never a verdict. A mira provider with an objective answers one too, the
// fallback when none of these is configured.
const (
	ProviderPrometheus = "prometheus"
	ProviderGrafana    = "grafana"
	ProviderOpenSLO    = "openslo"
)

// The completeness of an ErrorBudget: complete when a source answered,
// unknown when none did.
const (
	BudgetComplete = "complete"
	BudgetUnknown  = "unknown"
)

// ErrorBudget is how much of one service's error budget remains in one
// environment, as a source read it at AsOf. Remaining is absent when no
// source answered, and Why then says why: Pacto never makes one up.
type ErrorBudget struct {
	// Remaining is the percent of the error budget left, rounded down so it
	// never reads higher than the source said: 100 untouched, 0 spent, below
	// 0 overspent. Absent when it is unknown.
	// +optional
	Remaining *int `json:"remaining,omitempty" doc:"Percent left, rounded down; below 0 overspent; absent when unknown"`
	// Completeness is complete when a source answered, unknown when none did.
	// +kubebuilder:validation:Enum=complete;unknown
	Completeness string `json:"completeness" enum:"complete,unknown" doc:"complete when a source answered"`
	// Provenance is observed: the value is what a source measured.
	Provenance string `json:"provenance" enum:"observed" doc:"observed: what the source measured"`
	// Source and SourceType name the provider of delivery.gates.providers
	// that answered.
	// +optional
	Source string `json:"source,omitempty" doc:"The provider that answered"`
	// +optional
	SourceType string `json:"sourceType,omitempty" enum:"prometheus,grafana,openslo,mira"`
	// Query is what the source was asked, so the value can be read again.
	// +optional
	Query string `json:"query,omitempty" doc:"What the source was asked"`
	// AsOf is when the budget was read (RFC 3339).
	AsOf string `json:"asOf" doc:"When it was read (RFC 3339)"`
	// Why says why the budget is unknown, naming each source tried.
	// +optional
	Why string `json:"why,omitempty" doc:"Why it is unknown, per source tried"`
}

// budgetReader answers the share of a service's error budget left in an
// environment, 1 untouched and 0 spent, and the query it asked.
type budgetReader interface {
	remaining(ctx context.Context, service, environment string, now time.Time) (float64, string, error)
}

// namedBudget is one configured source of an error budget.
type namedBudget struct {
	name, typ string
	r         budgetReader
}

// Budgets reads error budgets from the sources delivery.gates.providers
// configures: the SLO sources (prometheus, grafana, openslo) in the order
// they are listed, else the mira providers that set an objective. A nil
// Budgets reads none, so every budget is unknown.
type Budgets struct{ slo, mira []namedBudget }

// noBudgetSource is why a budget is unknown when nothing can read one.
const noBudgetSource = "no SLO source (prometheus, grafana or openslo) and no mira provider with an objective is configured in delivery.gates.providers"

// budgetTimeout bounds one source's answer.
// ponytail: fixed; a setting once a source needs longer.
const budgetTimeout = 10 * time.Second

// NewBudgets builds the error budget sources of configs. A source that
// cannot answer as configured (no query, no datasource, SLOs that do not
// parse, an objective outside 0-1) is an error, so it fails at start.
func NewBudgets(configs []ProviderConfig, client *http.Client) (*Budgets, error) {
	client = noRedirects(client)
	b := &Budgets{}
	for _, c := range configs {
		if !budgetOnly(c.Type) && (c.Type != ProviderMira || c.Objective == 0) {
			continue
		}
		if err := checkProviderURL(c); err != nil {
			return nil, err
		}
		guarded, err := providerClient(client, c)
		if err != nil {
			return nil, err
		}
		r, err := budgetReaderOf(c, withCredential(guarded, c.Token))
		if err != nil {
			return nil, fmt.Errorf("gate provider %q: %w", c.Name, err)
		}
		n := namedBudget{name: c.Name, typ: c.Type, r: r}
		if c.Type == ProviderMira {
			b.mira = append(b.mira, n)
		} else {
			b.slo = append(b.slo, n)
		}
	}
	return b, nil
}

// budgetOnly reports a provider type that only answers an error budget.
func budgetOnly(typ string) bool {
	return typ == ProviderPrometheus || typ == ProviderGrafana || typ == ProviderOpenSLO
}

// budgetReaderOf is the reader of one provider config.
func budgetReaderOf(c ProviderConfig, client *http.Client) (budgetReader, error) {
	switch c.Type {
	case ProviderPrometheus, ProviderGrafana:
		if c.Query == "" {
			return nil, errors.New("a " + c.Type + " source needs query, the PromQL that answers the share of the error budget left (1 untouched, 0 spent)")
		}
		base := c.URL
		if c.Type == ProviderGrafana {
			if c.Datasource == "" {
				return nil, errors.New("a grafana source needs datasource, the uid of the Prometheus data source the query runs on")
			}
			base = strings.TrimSuffix(base, "/") + "/api/datasources/proxy/uid/" + url.PathEscape(c.Datasource)
		}
		return promBudget{base: base, query: c.Query, client: client}, nil
	case ProviderOpenSLO:
		slos, err := parseOpenSLO(c.SLOs)
		if err != nil {
			return nil, err
		}
		return openSLOBudget{base: c.URL, slos: slos, client: client}, nil
	}
	window := time.Hour
	if c.Window != "" {
		d, err := time.ParseDuration(c.Window)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("window %q is not a positive Go duration", c.Window)
		}
		window = d
	}
	if !(c.Objective > 0 && c.Objective < 1) {
		return nil, fmt.Errorf("objective %v is not a share between 0 and 1, such as 0.999", c.Objective)
	}
	return miraBudget{m: Mira{URL: c.URL, Client: client}, objective: c.Objective, window: window}, nil
}

// Configured reports whether any source can read a budget.
func (b *Budgets) Configured() bool { return b != nil && len(b.slo)+len(b.mira) > 0 }

// Read reads the error budget of service in environment. source names the
// provider to read; empty reads the SLO sources in order, the first that
// answers, and only when none is configured the mira providers. A source
// that does not answer leaves the budget unknown with its reason: Read
// never falls back from a configured SLO source to Mira, whose objective
// is another one.
func (b *Budgets) Read(ctx context.Context, service, environment, source string, now time.Time) ErrorBudget {
	out := ErrorBudget{Completeness: BudgetUnknown, Provenance: "observed", AsOf: ts3339(now)}
	var from []namedBudget
	switch {
	case b == nil:
	case source != "":
		all := slices.Concat(b.slo, b.mira)
		if i := slices.IndexFunc(all, func(n namedBudget) bool { return n.name == source }); i >= 0 {
			from = all[i : i+1]
		}
	case len(b.slo) > 0:
		from = b.slo
	default:
		from = b.mira
	}
	switch {
	case len(from) == 0 && source != "":
		out.Why = "no error budget source named " + strconv.Quote(source) + " is configured in delivery.gates.providers"
		return out
	case len(from) == 0:
		out.Why = noBudgetSource
		return out
	}
	whys := make([]string, 0, len(from))
	for _, n := range from {
		rctx, cancel := context.WithTimeout(ctx, budgetTimeout)
		f, q, err := n.r.remaining(rctx, service, environment, now)
		cancel()
		if err == nil && !(f <= 1 && f >= -1000) { // the negated form refuses NaN
			err = fmt.Errorf("answered %v, which is not a share of an error budget (at most 1)", f)
		}
		if err != nil {
			whys = append(whys, n.name+" ("+n.typ+"): "+refusal.Cause(ctx, err))
			continue
		}
		pct := int(math.Floor(f*100 + 1e-9)) // the epsilon keeps 0.1 from reading 9.999...
		out.Remaining, out.Completeness, out.Source, out.SourceType, out.Query = &pct, BudgetComplete, n.name, n.typ, q
		return out
	}
	out.Why = strings.Join(whys, "; ")
	return out
}

// fill puts service and environment into a query where it says
// {{service}} and {{environment}}, escaped for a quoted PromQL label value.
func fill(query, service, environment string) string {
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return strings.NewReplacer("{{service}}", esc.Replace(service), "{{environment}}", esc.Replace(environment)).Replace(query)
}

// promBudget reads the budget as one PromQL instant query that answers the
// share left, from Prometheus or through a Grafana data source proxy.
type promBudget struct {
	base, query string
	client      Doer
}

func (p promBudget) remaining(ctx context.Context, service, environment string, _ time.Time) (float64, string, error) {
	q := fill(p.query, service, environment)
	v, err := promValue(ctx, p.client, p.base, q)
	return v, q, err
}

// promValue runs one instant query and answers its one value: a query that
// answers no series, several or a value that is not a finite number is an
// error.
func promValue(ctx context.Context, client Doer, base, query string) (float64, error) {
	u := strings.TrimSuffix(base, "/") + "/api/v1/query"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"?query="+url.QueryEscape(query), nil)
	if err != nil {
		return 0, fmt.Errorf("%s: the url does not parse", where(u))
	}
	var answer struct {
		Data struct {
			ResultType string          `json:"resultType"`
			Result     json.RawMessage `json:"result"`
		} `json:"data"`
	}
	if err := doJSON(client, req, u, maxAnswer, &answer); err != nil {
		return 0, err
	}
	var sample []any
	switch answer.Data.ResultType {
	case "scalar":
		_ = json.Unmarshal(answer.Data.Result, &sample)
	case "vector":
		var series []struct {
			Value []any `json:"value"`
		}
		_ = json.Unmarshal(answer.Data.Result, &series)
		if len(series) != 1 {
			return 0, fmt.Errorf("the query answered %d series, and it must answer one", len(series))
		}
		sample = series[0].Value
	default:
		return 0, fmt.Errorf("the query answered a %q, not a scalar or a vector", answer.Data.ResultType)
	}
	s := ""
	if len(sample) == 2 {
		s, _ = sample[1].(string)
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("the query answered %q, not a number", s)
	}
	return f, nil
}

// openSLO is one OpenSLO SLO: the service it is about, the environment its
// labels name ("" for any), its objective and the Prometheus queries that
// count good (or bad) and total events over its time window.
type openSLO struct {
	name, service, environment string
	target                     float64
	good, bad, total           string
}

// openSLOBudget reads the budget the OpenSLO SLOs of a service define,
// running their Prometheus queries.
// ponytail: each query must answer one number over the SLO's time window
// (sum(increase(...[28d]))); Pacto does not rewrite queries per window.
type openSLOBudget struct {
	base   string
	slos   []openSLO
	client Doer
}

// remaining answers the least budget left among the SLOs of service whose
// environment label is environment or absent: the one closest to running
// out decides.
func (o openSLOBudget) remaining(ctx context.Context, service, environment string, _ time.Time) (float64, string, error) {
	least, query, found := math.Inf(1), "", false
	for _, s := range o.slos {
		if s.service != service || s.environment != "" && s.environment != environment {
			continue
		}
		found = true
		f, q, err := s.remaining(ctx, o.client, o.base, service, environment)
		if err != nil {
			return 0, q, fmt.Errorf("the SLO %s: %w", s.name, err)
		}
		if f < least {
			least, query = f, q
		}
	}
	if !found {
		return 0, "", fmt.Errorf("no OpenSLO SLO is about the service %s in %s", service, environment)
	}
	return least, query, nil
}

func (s openSLO) remaining(ctx context.Context, client Doer, base, service, environment string) (float64, string, error) {
	count, total := s.good, fill(s.total, service, environment)
	if count == "" {
		count = s.bad
	}
	count = fill(count, service, environment)
	q := count + " / " + total
	n, err := promValue(ctx, client, base, count)
	if err != nil {
		return 0, q, err
	}
	t, err := promValue(ctx, client, base, total)
	if err != nil {
		return 0, q, err
	}
	if t <= 0 {
		return 0, q, errors.New("its total counts no events, so its budget cannot be told")
	}
	bad := n / t
	if s.good != "" {
		bad = 1 - bad
	}
	return 1 - bad/(1-s.target), q, nil
}

// sloMetric, sloRatio and sloDocument are the parts of an OpenSLO document
// Pacto reads: a kind SLO, with its SLI inline or named by indicatorRef, or
// a kind SLI.
type sloMetric struct {
	MetricSource struct {
		Type string `yaml:"type"`
		Spec struct {
			Query string `yaml:"query"`
		} `yaml:"spec"`
	} `yaml:"metricSource"`
}

type sloRatio struct{ Good, Bad, Total *sloMetric }

type sloDocument struct {
	Kind     string
	Metadata struct {
		Name   string
		Labels map[string]any
	}
	Spec struct {
		Service      string
		IndicatorRef string `yaml:"indicatorRef"`
		Indicator    *struct {
			Spec struct {
				RatioMetric *sloRatio `yaml:"ratioMetric"`
			}
		}
		RatioMetric *sloRatio `yaml:"ratioMetric"`
		Objectives  []struct {
			Target        float64
			TargetPercent float64 `yaml:"targetPercent"`
		}
	}
}

// parseOpenSLO reads the SLOs of an OpenSLO YAML stream. Only a ratio over
// Prometheus metrics can be read.
func parseOpenSLO(doc string) ([]openSLO, error) {
	var docs []sloDocument
	dec := yaml.NewDecoder(strings.NewReader(doc))
	for {
		var d sloDocument
		err := dec.Decode(&d)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("slos is not OpenSLO YAML: %w", err)
		}
		docs = append(docs, d)
	}
	slis := map[string]*sloRatio{}
	for _, d := range docs {
		if d.Kind == "SLI" {
			slis[d.Metadata.Name] = d.Spec.RatioMetric
		}
	}
	var out []openSLO
	for _, d := range docs {
		if d.Kind != "SLO" {
			continue
		}
		s, err := sloOf(d, slis)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, errors.New("slos holds no OpenSLO SLO")
	}
	return out, nil
}

// sloOf is the SLO d, its SLI inline or one of slis.
func sloOf(d sloDocument, slis map[string]*sloRatio) (openSLO, error) {
	name := d.Metadata.Name
	r := slis[d.Spec.IndicatorRef]
	if d.Spec.Indicator != nil {
		r = d.Spec.Indicator.Spec.RatioMetric
	}
	if r == nil || r.Total == nil || (r.Good == nil) == (r.Bad == nil) {
		return openSLO{}, fmt.Errorf("the SLO %s has no ratio of good or bad events to total events", name)
	}
	s := openSLO{name: name, service: d.Spec.Service}
	for _, f := range []struct {
		to *string
		m  *sloMetric
	}{{&s.good, r.Good}, {&s.bad, r.Bad}, {&s.total, r.Total}} {
		if f.m == nil {
			continue
		}
		if !strings.EqualFold(f.m.MetricSource.Type, "prometheus") || f.m.MetricSource.Spec.Query == "" {
			return openSLO{}, fmt.Errorf("the SLO %s reads %q metrics, and Pacto reads only a Prometheus query", name, f.m.MetricSource.Type)
		}
		*f.to = f.m.MetricSource.Spec.Query
	}
	if len(d.Spec.Objectives) > 0 {
		s.target = cmp.Or(d.Spec.Objectives[0].Target, d.Spec.Objectives[0].TargetPercent/100)
	}
	if !(s.target > 0 && s.target < 1) {
		return openSLO{}, fmt.Errorf("the SLO %s has no objective target between 0 and 1", name)
	}
	s.environment, _ = d.Metadata.Labels["environment"].(string)
	return s, nil
}

// miraBudget reads the budget from the error ratio of the service's server
// spans in Mira over a window, against an objective the provider sets.
// ponytail: every span of the service Mira stores counts, in whatever
// environment; point a Stage at the Mira of its environment (source).
type miraBudget struct {
	m         Mira
	objective float64
	window    time.Duration
}

// miraMinSpans is how many spans the window needs before its ratio counts.
const miraMinSpans = 20

func (b miraBudget) remaining(ctx context.Context, service, _ string, now time.Time) (float64, string, error) {
	q := miraQuery{Signal: "traces", From: now.Add(-b.window).UnixNano(), To: now.UnixNano(), Limit: miraPageSize,
		Where: []map[string]any{{"attr": "service.name", "eq": service}, {"field": "kind", "eq": spanKinds["server"]}}}
	total, err := b.m.count(ctx, q)
	if err != nil {
		return 0, q.String(), err
	}
	if total < miraMinSpans {
		return 0, q.String(), fmt.Errorf("only %s in the last %s; at least %d are needed", words.Count(total, "span", "spans"), b.window, miraMinSpans)
	}
	errQ := q.with(map[string]any{"field": "status_code", "eq": 2})
	errs, err := b.m.count(ctx, errQ)
	if err != nil {
		return 0, errQ.String(), err
	}
	return 1 - ratioOf(errs, total)/(1-b.objective), errQ.String(), nil
}

// noBudgetRead is why a Stage carries no error budget.
const noBudgetRead = "the promoter reads no error budget for this Stage: it declares no errorBudget gate and the promoter configures no SLO source"

// StageBudgets are the error budgets of the Stages of service (in domain)
// among stages, as the promoter last read them, by environment then Stage:
// one it never read is unknown with why.
func StageBudgets(stages []StageObject, service, domain string) []fleet.StageErrorBudget {
	out := []fleet.StageErrorBudget{}
	for _, st := range stages {
		if !OfService(st, service, domain) {
			continue
		}
		row := fleet.StageErrorBudget{Environment: st.Spec.Environment, Stage: StageKey(st.Metadata, st.Metadata.Name),
			Completeness: BudgetUnknown, Provenance: "observed", Why: noBudgetRead}
		if b := st.Status.ErrorBudget; b != nil {
			row.Remaining, row.Completeness, row.Provenance, row.Source, row.SourceType, row.Query, row.AsOf, row.Why =
				b.Remaining, b.Completeness, b.Provenance, b.Source, b.SourceType, b.Query, b.AsOf, b.Why
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b fleet.StageErrorBudget) int {
		return cmp.Or(cmp.Compare(a.Environment, b.Environment), cmp.Compare(a.Stage, b.Stage))
	})
	return out
}
