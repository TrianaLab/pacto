package fleetsrc

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/otelobserver"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// ponytail: 15m, 200000 spans and 10s are fixed; add flags when an operator
// needs another window.
const (
	miraRequest      = `{"from":"-15m","to":"now","max_spans":200000}`
	miraMaxSpans     = 200000
	maxMiraBodyBytes = 16 << 20 // 16 MiB; a value cut at the limit fails to decode
)

// miraMap is the part of Mira's POST /api/v1/map answer this source reads. The
// decode is lenient (Mira is pre-1.0): unknown fields are ignored.
type miraMap struct {
	Map struct {
		Nodes      []miraNode `json:"nodes"`
		Edges      []miraEdge `json:"edges"`
		Unresolved int        `json:"unresolved"`
	} `json:"map"`
	Stats struct {
		RowsScanned int `json:"rows_scanned"`
	} `json:"stats"`
}

// miraNode is one resource (one instance) of Mira's service map; several keys
// can share a service name.
type miraNode struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// miraEdge counts calls between two node keys; From is "entry" for root spans.
type miraEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Calls int    `json:"calls"`
}

// MiraSource reads the service map of a Mira trace store and contributes the
// calls it saw as observed edges. Mira samples and sees only instrumented
// services, so its silence about a declared call is no evidence: the collection
// is ObservedUndeclaredOnly. A transport, status or decode failure is returned
// so [fleet.Build] records the source as unavailable (sanitized), never empty.
type MiraSource struct {
	id      string
	baseURL string
	client  *http.Client
}

// NewMiraSource returns a Mira source over baseURL. The client refuses
// redirects and times out after 10s, so a slow Mira delays a snapshot by at most
// that long.
func NewMiraSource(id, baseURL string) *MiraSource {
	if id == "" {
		id = "mira"
	}
	return &MiraSource{id: id, baseURL: baseURL, client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ID implements [fleet.Source].
func (s *MiraSource) ID() string { return s.id }

// Kind implements [fleet.Source].
func (s *MiraSource) Kind() string { return fleet.SourceKindMira }

// Collect posts the fixed window to /api/v1/map and normalizes the answer. A
// truncated, empty or partly unattributable map is reported through one
// SOURCE_PARTIAL limitation carrying counts only.
func (s *MiraSource) Collect(ctx context.Context) (*fleet.Collection, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.baseURL, "/")+"/api/v1/map", bytes.NewReader([]byte(miraRequest)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// A refused redirect surfaces here as its 3xx status.
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("mira map answered %d", resp.StatusCode)
	}
	var m miraMap
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxMiraBodyBytes)).Decode(&m); err != nil {
		return nil, err
	}
	edges, unattributed := normalizeMiraMap(m)
	col := &fleet.Collection{Observed: edges, ObservedUndeclaredOnly: true}
	if msg := miraPartial(m, unattributed); msg != "" {
		col.Limitations = []fleet.Limitation{{Code: fleet.LimitationSourcePartial, Source: s.id, Message: msg}}
	}
	return col, nil
}

// normalizeMiraMap folds Mira's per-instance edges into one edge per pair of
// service names, sorted by (From, To). Root spans and calls within one service
// are dropped; a call touching a key missing from nodes, a name Mira cannot
// vouch for (see otelobserver.AttributableName) or counting no calls is
// dropped and counted, because a call Pacto cannot attribute is uncertainty.
// Sums saturate.
// FirstSeen/LastSeen stay zero: Mira gives no per-edge window.
func normalizeMiraMap(m miraMap) (edges []fleet.ObservedEdge, unattributed int) {
	names := make(map[string]string, len(m.Map.Nodes))
	for _, n := range m.Map.Nodes {
		if otelobserver.AttributableName(n.Name) {
			names[n.Key] = n.Name
		}
	}
	index := map[[2]string]int{}
	for _, e := range m.Map.Edges {
		if e.From == "entry" {
			continue
		}
		from, okFrom := names[e.From]
		to, okTo := names[e.To]
		switch {
		case !okFrom || !okTo || e.Calls <= 0:
			unattributed++
		case from == to:
		default:
			k := [2]string{from, to}
			if i, ok := index[k]; ok {
				edges[i].Count = min(edges[i].Count, math.MaxInt-e.Calls) + e.Calls
				continue
			}
			index[k] = len(edges)
			edges = append(edges, fleet.ObservedEdge{From: from, To: to, Count: e.Calls})
		}
	}
	slices.SortFunc(edges, func(a, b fleet.ObservedEdge) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	return edges, unattributed
}

// miraPartial joins the reasons the map is incomplete, counts only (never
// names), or returns "" when it is complete.
func miraPartial(m miraMap, unattributed int) string {
	var clauses []string
	if m.Stats.RowsScanned >= miraMaxSpans {
		clauses = append(clauses, fmt.Sprintf("the read stopped at %s", words.Count(miraMaxSpans, "span", "spans")))
	}
	if m.Map.Unresolved > 0 {
		clauses = append(clauses, fmt.Sprintf("%s a parent the service-map source could not resolve", words.Count(m.Map.Unresolved, "span", "spans", "has", "have")))
	}
	if unattributed > 0 {
		clauses = append(clauses, fmt.Sprintf("%s not attributable to a named service", words.Count(unattributed, "call", "calls", "is", "are")))
	}
	if len(m.Map.Nodes) == 0 {
		clauses = append(clauses, "the service-map source returned no spans in the last 15 minutes")
	}
	if len(clauses) == 0 {
		return ""
	}
	return "the service map is incomplete: " + strings.Join(clauses, "; ")
}

// CheckSourceURL accepts an http(s) URL with a host and no userinfo, query
// or fragment for the source kind (a path is appended to it). Source URLs are
// operator configuration only; the error names the kind, the scheme and the
// host, never credentials or the raw value.
func CheckSourceURL(kind, u string) error {
	p, err := url.Parse(u)
	if err != nil {
		return fmt.Errorf("%s source: not a valid URL", kind)
	}
	switch {
	case p.Scheme != "http" && p.Scheme != "https":
		return fmt.Errorf("%s source: scheme %q is not http or https", kind, p.Scheme)
	case p.Host == "":
		return fmt.Errorf("%s source: the URL has no host", kind)
	case p.User != nil:
		return fmt.Errorf("%s source %s://%s: credentials in the URL are not allowed", kind, p.Scheme, p.Hostname())
	case strings.ContainsAny(u, "?#"):
		return fmt.Errorf("%s source %s://%s: a query or fragment in the URL is not allowed", kind, p.Scheme, p.Hostname())
	}
	return nil
}
