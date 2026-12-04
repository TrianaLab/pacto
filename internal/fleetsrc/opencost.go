package fleetsrc

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/boundio"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The OpenCost allocation read: one accumulated window aggregated by the
// labelling contract's keys, as OpenCost names Prometheus-sanitized labels.
// ponytail: one 7d window and 8 MiB per read; add a window flag when a
// reader needs another range.
const (
	openCostWindow    = "7d"
	openCostAggregate = "label:pacto_trianalab_io_service,label:pacto_trianalab_io_environment,label:pacto_trianalab_io_block"
	maxOpenCostBytes  = 8 << 20
	openCostIdle      = "__idle__"
	openCostNone      = "__unallocated__"
)

// OpenCostSpec is one OpenCost cost source: its API URL, the ISO 4217
// currency its amounts are in (empty reads the one OpenCost reports) and
// a static reader token (empty sends none).
type OpenCostSpec struct {
	Name, URL, Currency, Token string
}

// OpenCostSource reads actual spend from one OpenCost API, attributed by the
// pacto.trianalab.io labels. It is advisory: an unread cost source never
// makes the contract answers partial, and the cost answer names it unread.
type OpenCostSource struct {
	spec   OpenCostSpec
	client *http.Client
	now    func() time.Time
}

// NewOpenCostSource reads spec with client (sourceClient when nil).
func NewOpenCostSource(spec OpenCostSpec, client *http.Client, now func() time.Time) *OpenCostSource {
	return &OpenCostSource{spec: spec, client: cmp.Or(client, sourceClient()), now: now}
}

// ID implements [fleet.Source].
func (s *OpenCostSource) ID() string { return "opencost:" + s.spec.Name }

// Kind implements [fleet.Source].
func (s *OpenCostSource) Kind() string { return fleet.SourceKindCost }

// Collect reads the window. An unreachable API, or a currency neither the
// source nor OpenCost names, leaves the source unavailable: its spend is
// unknown, never zero.
func (s *OpenCostSource) Collect(ctx context.Context) (*fleet.Collection, error) {
	at := s.now()
	col := &fleet.Collection{Advisory: true}
	spend, err := s.read(ctx, at)
	if err != nil {
		col.State = &fleet.SourceState{Status: fleet.SourceUnavailable, ObservedAt: &at,
			Error: &fleet.SourceError{Code: "COST_UNREAD", Message: err.Error()}}
		return col, nil
	}
	col.Spend = spend
	return col, nil
}

func (s *OpenCostSource) read(ctx context.Context, at time.Time) ([]fleet.RawSpend, error) {
	currency := s.spec.Currency
	if currency == "" {
		var cfg struct {
			Data struct {
				CurrencyCode string `json:"currencyCode"`
			} `json:"data"`
		}
		if err := s.get(ctx, "/model/getConfigs", &cfg); err != nil || cfg.Data.CurrencyCode == "" {
			return nil, fmt.Errorf("OpenCost reports no currency: set the currency of cost source %s", s.spec.Name)
		}
		currency = cfg.Data.CurrencyCode
	}
	var alloc struct {
		Data []map[string]struct {
			TotalCost float64 `json:"totalCost"`
		} `json:"data"`
	}
	q := url.Values{"window": {openCostWindow}, "aggregate": {openCostAggregate}, "accumulate": {"true"}}
	if err := s.get(ctx, "/allocation?"+q.Encode(), &alloc); err != nil {
		return nil, err
	}
	var out []fleet.RawSpend
	for _, set := range alloc.Data {
		for name, a := range set {
			r := fleet.RawSpend{Amount: a.TotalCost, Currency: currency, Window: openCostWindow, ObservedAt: at, Idle: name == openCostIdle}
			if !r.Idle {
				parts := append(strings.SplitN(name, "/", 3), "", "")
				r.Service, r.Environment, r.Block = label(parts[0]), label(parts[1]), label(parts[2])
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// label is an aggregate part, empty for the spend that carried no label.
func label(part string) string {
	if part == openCostNone {
		return ""
	}
	return part
}

// get decodes the JSON at path under the source URL into v.
func (s *OpenCostSource) get(ctx context.Context, path string, v any) error {
	if err := CheckTokenURL("opencost", s.spec.URL, s.spec.Token); err != nil {
		return fmt.Errorf("cost source %s: %w", s.spec.Name, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.spec.URL, "/")+path, nil)
	if err != nil {
		return fmt.Errorf("cost source %s: %w", s.spec.Name, err)
	}
	if s.spec.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.spec.Token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("cost source %s is unreachable", s.spec.Name)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cost source %s answered %d", s.spec.Name, resp.StatusCode)
	}
	body, err := boundio.ReadAll(resp.Body, maxOpenCostBytes)
	if err != nil {
		return fmt.Errorf("cost source %s: reading the answer: %w", s.spec.Name, err)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("cost source %s sent no allocation JSON", s.spec.Name)
	}
	return nil
}
