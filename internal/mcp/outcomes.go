package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/logging"
)

// maxPendingOps bounds the operations one server follows to their outcome.
const maxPendingOps = 20

// pendingOp is an operation the server's agent proposed, followed until it
// concludes.
type pendingOp struct{ namespace, name, correlationID string }

// deliveryWatch is one server's delivery changes: the outcomes of the
// operations its agent proposed and the refusals new since its last read,
// both read with that server's own delivery credential. They go into its own
// log and its own notifications only, never the process's shared log: another
// caller reading them would read with this caller's rights.
//
// ponytail: each server polls its own operations, bounded by the session
// caps; a shared informer with per-caller review replaces it if they bind.
type deliveryWatch struct {
	api   DeliveryAPI
	reads DeliveryReads
	now   func() time.Time

	mu      sync.Mutex
	pending []pendingOp
	// seen are the refusal rows of the last read; primed once read once.
	seen   map[string]bool
	primed bool
	log    changeLog
}

func newDeliveryWatch(api DeliveryAPI, reads DeliveryReads) *deliveryWatch {
	return &deliveryWatch{api: api, reads: reads, now: time.Now}
}

// track follows op, just proposed or read while it runs, until it
// concludes; an operation followed already keeps its correlation id unless
// this one names one. Past maxPendingOps the oldest is dropped with a log
// line.
func (d *deliveryWatch) track(ctx context.Context, op *delivery.OperationObject, correlationID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if i := slices.IndexFunc(d.pending, func(p pendingOp) bool {
		return p.namespace == op.Metadata.Namespace && p.name == op.Metadata.Name
	}); i >= 0 {
		d.pending[i].correlationID = cmp.Or(correlationID, d.pending[i].correlationID)
		return
	}
	d.pending = append(d.pending, pendingOp{op.Metadata.Namespace, op.Metadata.Name, correlationID})
	if len(d.pending) > maxPendingOps {
		old := d.pending[0]
		logging.LoggerFromContext(ctx).Info("mcp outcome no longer followed", "operation", old.namespace+"/"+old.name,
			"reason", "more than 20 operations wait for an outcome")
		d.pending = d.pending[1:]
	}
}

// refresh reads the pending operations and the refusals, logs what is new
// and returns it. The first read starts the log.
func (d *deliveryWatch) refresh(ctx context.Context) []fleet.Change {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.log.begin(now)
	news := append(d.concluded(ctx, now), d.blocked(ctx, now)...)
	d.log.append(news, now)
	return news
}

// concluded are the pending operations that concluded, which it stops
// following. One that cannot be read stays followed.
func (d *deliveryWatch) concluded(ctx context.Context, now time.Time) []fleet.Change {
	var out []fleet.Change
	keep := d.pending[:0]
	for _, p := range d.pending {
		op, err := d.api.Get(ctx, p.namespace, p.name)
		if err != nil || op == nil || op.Status.Phase != delivery.PhaseConcluded {
			keep = append(keep, p)
			continue
		}
		c := fleet.Change{Topic: fleet.TopicDelivery, Kind: fleet.ChangeConcluded, Operation: p.namespace + "/" + p.name, Stage: op.Spec.Stage,
			Outcome: string(op.Status.Outcome), Code: op.Status.Reason, CorrelationID: p.correlationID, AsOf: now}
		if r := op.Status.Record; r != nil {
			c.Record = r.Digest
		}
		out = append(out, c)
	}
	d.pending = keep
	return out
}

// refusalRow is one row of the refusals route, a publish, promote or
// provision Pacto refused, as far as a notice names it.
type refusalRow struct {
	Service json.RawMessage `json:"service"`
	Version string          `json:"version"`
	Code    string          `json:"code"`
	Codes   []string        `json:"codes"`
	Stage   string          `json:"stage"`
	NS      string          `json:"namespace"`
	Record  string          `json:"record"`
	Op      string          `json:"operation"`
}

// change is r as a blocked change at now.
func (r refusalRow) change(now time.Time) fleet.Change {
	var name string
	if json.Unmarshal(r.Service, &name) != nil {
		var ref delivery.ServiceRef
		_ = json.Unmarshal(r.Service, &ref) // a provision names its service as a reference
		name = ref.Name
	}
	c := fleet.Change{Topic: fleet.TopicDelivery, Kind: fleet.ChangeBlocked, Entity: fleet.EntityRef{Kind: fleet.KindService, Label: name},
		Revision: r.Version, Code: r.Code, Stage: r.Stage, Record: r.Record, AsOf: now}
	if len(r.Codes) > 0 {
		c.Code = r.Codes[0]
	}
	if r.Op != "" {
		c.Operation = r.NS + "/" + r.Op
	}
	return c
}

// blocked are the refusals the route lists that its last read did not. The
// first read only learns what was already refused.
func (d *deliveryWatch) blocked(ctx context.Context, now time.Time) []fleet.Change {
	if d.reads == nil {
		return nil
	}
	body, err := d.reads(ctx, "refusals", url.Values{})
	var rows struct {
		Refusals  []json.RawMessage `json:"refusals"`
		Provision []json.RawMessage `json:"provision"`
	}
	if err != nil || json.Unmarshal(body, &rows) != nil {
		return nil
	}
	var out []fleet.Change
	seen := map[string]bool{}
	for _, raw := range append(rows.Refusals, rows.Provision...) {
		seen[string(raw)] = true
		var r refusalRow
		if !d.primed || d.seen[string(raw)] || json.Unmarshal(raw, &r) != nil {
			continue
		}
		out = append(out, r.change(now))
	}
	d.seen, d.primed = seen, true
	return out
}

// outcomePath is where the agent that proposed op learns its outcome: the
// delivery topic on a server that follows it, else pacto_delivery_get;
// nothing when the propose named no operation.
func (d *deliveryWatch) outcomePath(op *delivery.OperationObject, correlationID string) string {
	if op == nil {
		return ""
	}
	name := op.Metadata.Namespace + "/" + op.Metadata.Name
	switch {
	case d == nil:
		return "read pacto_delivery_get " + name + " for the outcome"
	case correlationID != "":
		return "subscribe to pacto://changes/delivery to receive the outcome with correlation_id " + correlationID
	}
	return "subscribe to pacto://changes/delivery to receive the outcome of operation " + name
}
