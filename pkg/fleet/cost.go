package fleet

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"time"
)

// RawSpend is one actual-spend figure a cost source (OpenCost) read over a
// window, keyed by the labelling contract: Service, Environment and Block
// are the pacto.trianalab.io label values, empty when the spend carried
// none. Idle is the cluster's unallocated capacity. Currency is the ISO
// 4217 code the source declares; Pacto never converts it.
type RawSpend struct {
	Service, Environment, Block string
	Cluster                     string
	Amount                      float64
	Currency                    string
	Window                      string
	Idle                        bool
	ObservedAt                  time.Time
}

// SpendRecord is a validated RawSpend in the snapshot: ServiceKey is the one
// service its label names, empty when the label names none or several.
type SpendRecord struct {
	ServiceKey  ServiceKey `json:"serviceKey,omitempty"`
	Service     string     `json:"service,omitempty"`
	Environment string     `json:"environment,omitempty"`
	Block       string     `json:"block,omitempty"`
	Cluster     string     `json:"cluster,omitempty"`
	Amount      float64    `json:"amount"`
	Currency    string     `json:"currency"`
	Window      string     `json:"window"`
	Idle        bool       `json:"idle,omitempty"`
	ObservedAt  time.Time  `json:"observedAt"`
	Source      string     `json:"source"`
}

// MaxSpendRecords bounds the spend figures a snapshot keeps.
const MaxSpendRecords = 20000

// LimitationSpendInvalid: a cost source reported figures with no ISO 4217
// currency, a negative or non-finite amount or no time; they were dropped.
const LimitationSpendInvalid = "SPEND_INVALID"

var spendCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

// ValidCurrency reports whether c is an ISO 4217 code shape (three capitals).
func ValidCurrency(c string) bool { return spendCurrency.MatchString(c) }

// ingestSpend validates one source's spend figures into the snapshot.
func ingestSpend(snap *FleetSnapshot, src Source, raws []RawSpend) []Limitation {
	invalid := 0
	for _, r := range raws {
		if !ValidCurrency(r.Currency) || !(r.Amount >= 0 && r.Amount < 1e15) || r.ObservedAt.IsZero() ||
			len(snap.Spend) == MaxSpendRecords {
			invalid++
			continue
		}
		snap.Spend = append(snap.Spend, SpendRecord{Service: r.Service, Environment: r.Environment, Block: r.Block,
			Cluster: r.Cluster, Amount: r.Amount, Currency: r.Currency, Window: r.Window, Idle: r.Idle,
			ObservedAt: r.ObservedAt, Source: src.ID()})
	}
	if invalid == 0 {
		return nil
	}
	return []Limitation{{Code: LimitationSpendInvalid, Source: src.ID(),
		Message: fmt.Sprintf("%d cost figures were invalid or past %d and dropped", invalid, MaxSpendRecords)}}
}

// attributeSpend names the service of each figure whose service label
// matches exactly one service of the snapshot by name; a label several
// domains share stays unattributed, never guessed.
func attributeSpend(snap *FleetSnapshot) {
	byName := map[string][]ServiceKey{}
	for k, s := range snap.Services {
		byName[s.Name] = append(byName[s.Name], k)
	}
	for i := range snap.Spend {
		if ks := byName[snap.Spend[i].Service]; len(ks) == 1 {
			snap.Spend[i].ServiceKey = ks[0]
		}
	}
	slices.SortFunc(snap.Spend, func(a, b SpendRecord) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Service, b.Service),
			cmp.Compare(a.Environment, b.Environment), cmp.Compare(a.Block, b.Block))
	})
}

// Cost dimensions.
const (
	CostByService     = "service"
	CostByOwner       = "owner"
	CostByOffering    = "offering"
	CostByEnvironment = "environment"
)

// CostDimensions is every dimension Cost groups by.
var CostDimensions = []string{CostByService, CostByOwner, CostByOffering, CostByEnvironment}

// CostWindows is every window a cost source reads, shortest first: an
// answer sums the figures of one window only, never two.
var CostWindows = []string{"7d", "30d", "90d"}

// CostQuery selects the dimension, the window (the first of CostWindows
// when empty), the owners (every one when empty) and the page.
type CostQuery struct {
	By     string
	Window string
	// Owners keeps only the spend of services these teams own; spend that
	// names no service is then left out, unattributed and idle included.
	Owners []string
	Offset int
	Limit  int
}

// CostAmount is a sum in one currency. Amounts in two currencies are two
// CostAmounts: Pacto never converts or adds them.
type CostAmount struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
}

// CostRow is the spend of one key of the dimension: a service key, an
// owner, an offering (block) or an environment. Unknown says the key is
// the bucket of figures that name none (an unowned service, a workload with
// no block label).
type CostRow struct {
	Key     string       `json:"key"`
	Unknown bool         `json:"unknown,omitempty"`
	Amounts []CostAmount `json:"amounts"`
}

// SourceKindCost is the kind of every cost source (OpenCost).
const SourceKindCost = "opencost"

// CostSource is one cost source: whether it was read, its currencies, its
// window and when it read. An unread source is named, never left out.
type CostSource struct {
	ID         string       `json:"id"`
	Status     SourceStatus `json:"status"`
	Error      *SourceError `json:"error,omitempty"`
	Currencies []string     `json:"currencies"`
	Window     string       `json:"window,omitempty"`
	AsOf       *time.Time   `json:"asOf,omitempty"`
}

// Managed-cost states: without a cloud billing export a cost source reads
// only in-cluster spend, so managed (cloud) cost is unknown, never zero.
const ManagedCostUnknown = "unknown"

// CostResult is actual spend grouped by one dimension, read only. Every
// figure carries its currency and its source; an answer with no cost
// source says so in Meta and lists nothing.
type CostResult struct {
	Meta      Meta      `json:"meta"`
	By        string    `json:"by"`
	Window    string    `json:"window"`
	Total     int       `json:"total"`
	Truncated bool      `json:"truncated,omitempty"`
	Items     []CostRow `json:"items"`
	// Allocated is the spend of every row, not one page, by currency: the
	// one cost.total figure, never summed across currencies.
	Allocated []CostAmount `json:"allocated"`
	// Unattributed is spend whose service label names no service of the
	// fleet, or none: Pacto cannot attribute it.
	Unattributed []CostAmount `json:"unattributed,omitempty"`
	// Idle is the clusters' idle capacity, by currency.
	Idle []CostAmount `json:"idle,omitempty"`
	// Managed is the cloud-managed cost state: unknown without a billing export.
	Managed string       `json:"managed"`
	Sources []CostSource `json:"sources"`
	// Completeness is the cost answer's own: empty with no cost source,
	// partial when one was not read, so a missing figure is unknown.
	Completeness Completeness `json:"completeness"`
}

// Cost answers actual spend by q.By (service when empty) over q.Window,
// most expensive first in the first currency, paged.
func (q *Query) Cost(cq CostQuery) (*CostResult, error) {
	by, window, err := cq.dimensionAndWindow()
	if err != nil {
		return nil, err
	}
	rows := map[string]map[string]float64{}
	unknown := map[string]bool{}
	var unattributed, idle map[string]float64
	add := func(m map[string]float64, r SpendRecord) map[string]float64 {
		if m == nil {
			m = map[string]float64{}
		}
		m[r.Currency] += r.Amount
		return m
	}
	srcs, completeness := q.costSources()
	for _, r := range q.snap.Spend {
		if r.Window != window || !q.costOwned(cq.Owners, r) {
			continue
		}
		if s := srcs[r.Source]; s != nil {
			s.note(r)
		}
		switch {
		case r.Idle:
			idle = add(idle, r)
		case r.ServiceKey == "" && (by == CostByService || by == CostByOwner):
			unattributed = add(unattributed, r)
		default:
			key, unk := q.costKey(by, r)
			rows[key] = add(rows[key], r)
			unknown[key] = unk
		}
	}
	items := make([]CostRow, 0, len(rows))
	for k, m := range rows {
		items = append(items, CostRow{Key: k, Unknown: unknown[k], Amounts: costAmounts(m)})
	}
	slices.SortFunc(items, func(a, b CostRow) int {
		return cmp.Or(cmp.Compare(a.Amounts[0].Currency, b.Amounts[0].Currency), cmp.Compare(b.Amounts[0].Amount, a.Amounts[0].Amount), cmp.Compare(a.Key, b.Key))
	})
	limit := cq.Limit
	if limit <= 0 || limit > MaxSearchLimit {
		limit = DefaultSearchLimit
	}
	start := min(max(cq.Offset, 0), len(items))
	end := min(start+limit, len(items))
	out := &CostResult{Meta: q.meta(), By: by, Window: window, Total: len(items), Truncated: end < len(items), Items: items[start:end], Allocated: allocatedOf(rows),
		Unattributed: costAmounts(unattributed), Idle: costAmounts(idle), Managed: ManagedCostUnknown, Sources: []CostSource{}, Completeness: completeness}
	for _, id := range slices.Sorted(maps.Keys(srcs)) {
		slices.Sort(srcs[id].Currencies)
		out.Sources = append(out.Sources, *srcs[id])
	}
	return out, nil
}

// dimensionAndWindow is the query's dimension and window, their defaults when
// empty, or an error naming the valid ones.
func (cq CostQuery) dimensionAndWindow() (by, window string, err error) {
	by = cmp.Or(cq.By, CostByService)
	if !slices.Contains(CostDimensions, by) {
		return "", "", fmt.Errorf("no cost dimension %q: use one of %v", by, CostDimensions)
	}
	window = cmp.Or(cq.Window, CostWindows[0])
	if !slices.Contains(CostWindows, window) {
		return "", "", fmt.Errorf("no cost window %q: use one of %v", window, CostWindows)
	}
	return by, window, nil
}

// costOwned reports whether r falls in the owners filter: every record with
// no filter, else only a service's whose owner is one of owners.
func (q *Query) costOwned(owners []string, r SpendRecord) bool {
	return len(owners) == 0 || r.ServiceKey != "" && slices.Contains(owners, ownerInfo(q.snap.Services[r.ServiceKey].Owner).Owner)
}

// note records that the source answered r: its window and currency.
func (s *CostSource) note(r SpendRecord) {
	s.Window = r.Window
	if !slices.Contains(s.Currencies, r.Currency) {
		s.Currencies = append(s.Currencies, r.Currency)
	}
}

// costKey is the key r groups under for by, and whether it is the unknown
// bucket of figures that name no key.
func (q *Query) costKey(by string, r SpendRecord) (string, bool) {
	switch by {
	case CostByService:
		return string(r.ServiceKey), false
	case CostByOwner:
		if o := ownerInfo(q.snap.Services[r.ServiceKey].Owner).Owner; o != "" {
			return o, false
		}
		return "unowned", true
	case CostByOffering:
		return cmp.Or(r.Block, "no offering"), r.Block == ""
	}
	return cmp.Or(r.Environment, "no environment"), r.Environment == ""
}

// costAmounts is m by currency, nil for none.
// allocatedOf is the spend of every row by currency, never summed across
// currencies; [] when no row has any.
func allocatedOf(rows map[string]map[string]float64) []CostAmount {
	sum := map[string]float64{}
	for _, m := range rows {
		for cur, amt := range m {
			sum[cur] += amt
		}
	}
	return append([]CostAmount{}, costAmounts(sum)...)
}

func costAmounts(m map[string]float64) []CostAmount {
	var out []CostAmount
	for _, c := range slices.Sorted(maps.Keys(m)) {
		out = append(out, CostAmount{Currency: c, Amount: m[c]})
	}
	return out
}

// costSources are the snapshot's cost sources by id and the cost answer's
// completeness.
func (q *Query) costSources() (map[string]*CostSource, Completeness) {
	out := map[string]*CostSource{}
	c := CompletenessEmpty
	for _, st := range q.snap.Sources {
		if st.Kind != SourceKindCost {
			continue
		}
		out[st.ID] = &CostSource{ID: st.ID, Status: st.Status, Error: st.Error, Currencies: []string{}, AsOf: clonePtr(st.LastSuccessfulSync)}
		switch {
		case st.Status != SourceAvailable:
			c = CompletenessPartial
		case c == CompletenessEmpty:
			c = CompletenessComplete
		}
	}
	return out, c
}
