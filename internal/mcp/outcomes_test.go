package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// outcomeAPI is a delivery API whose operations conclude when a test says.
type outcomeAPI struct {
	*stubDelivery
	mu  sync.Mutex
	ops map[string]*delivery.OperationObject
	get error
}

func newOutcomeAPI(ns, name, typ string) *outcomeAPI {
	op := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: ns, Name: name}}
	op.Spec.Type, op.Spec.Stage = typ, "prod"
	return &outcomeAPI{stubDelivery: &stubDelivery{op: op}, ops: map[string]*delivery.OperationObject{}}
}

func (a *outcomeAPI) Get(_ context.Context, ns, name string) (*delivery.OperationObject, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.get != nil {
		return nil, a.get
	}
	if op := a.ops[ns+"/"+name]; op != nil {
		return op, nil
	}
	op := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: ns, Name: name}}
	op.Status.Phase = delivery.PhaseRunning
	return op, nil
}

// conclude makes ns/name conclude with outcome and a record.
func (a *outcomeAPI) conclude(ns, name string, outcome delivery.Outcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	op := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: ns, Name: name}}
	op.Spec.Stage = "prod"
	op.Status.Phase, op.Status.Outcome, op.Status.Reason = delivery.PhaseConcluded, outcome, "Done"
	op.Status.Record = &delivery.RecordRef{Digest: "sha256:rec"}
	a.ops[ns+"/"+name] = op
}

// lockedReads is stubReads safe for the hub's goroutine.
type lockedReads struct {
	mu   sync.Mutex
	body string
	err  error
}

func (r *lockedReads) set(body string) { r.mu.Lock(); r.body = body; r.mu.Unlock() }
func (r *lockedReads) reads(_ context.Context, route string, _ url.Values) (json.RawMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	if route != "refusals" {
		return json.RawMessage(`{}`), nil
	}
	return json.RawMessage(r.body), nil
}

// outcomeSession is a live server with delivery over api and reads on state,
// and its connected client whose notifications arrive on the channel.
func outcomeSession(t *testing.T, state *AgentState, api DeliveryAPI, reads DeliveryReads, live bool) (*mcpsdk.ClientSession, chan *mcpsdk.ResourceUpdatedNotificationParams) {
	t.Helper()
	server := mustNew("test", Authoring{}, Modes{State: state, Fleet: &FleetMode{Src: staticFleet(changeQuery(t, feedNow)), Live: live, Refresh: time.Hour},
		Delivery: &DeliveryMode{API: api, Writes: true, Reads: reads}})
	got := make(chan *mcpsdk.ResourceUpdatedNotificationParams, 8)
	client := notifiedClient(got)
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, got
}

// propose proposes on s and decodes the answer's outcome.
func propose(t *testing.T, s *mcpsdk.ClientSession, correlationID string) string {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_delivery_operation_propose", Arguments: map[string]any{
		"namespace": "shop", "stage": "prod", "to": "1.1.0", "intent_digest": "sha256:i", "correlation_id": correlationID}})
	if err != nil || res.IsError {
		t.Fatalf("propose: %v %+v", err, res)
	}
	var a struct {
		Outcome string `json:"outcome"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].(*mcpsdk.TextContent).Text), &a); err != nil {
		t.Fatal(err)
	}
	return a.Outcome
}

// subscribeDelivery subscribes s to the delivery topic and waits until the
// hub of state watches n servers.
func subscribeDelivery(t *testing.T, state *AgentState, s *mcpsdk.ClientSession, n int) {
	t.Helper()
	if err := s.Subscribe(context.Background(), &mcpsdk.SubscribeParams{URI: "pacto://changes/delivery"}); err != nil {
		t.Fatal(err)
	}
	acknowledged(t, s)
	eventually(t, func() bool { return len(state.hub.watching()) == n })
}

func TestProposedOperationOutcomeNotified(t *testing.T) {
	for _, typ := range []string{"delivery.pacto.trianalab.io/promote", "delivery.pacto.trianalab.io/provision"} {
		t.Run(typ, func(t *testing.T) {
			state := NewAgentState()
			api := newOutcomeAPI("shop", "op-1", typ)
			s, got := outcomeSession(t, state, api, nil, true)
			subscribeDelivery(t, state, s, 1)
			propose(t, s, "INC-7")
			state.hub.tick(context.Background())
			select {
			case n := <-got:
				t.Fatalf("notified before the operation concluded: %+v", n)
			default:
			}
			api.conclude("shop", "op-1", delivery.Succeeded)
			state.hub.tick(context.Background())
			c := noticesOf(t, receive(t, got))
			if c.Topic != fleet.TopicDelivery || c.Count != 1 {
				t.Fatalf("notification %+v", c)
			}
			n := c.Changes[0]
			if n.Kind != fleet.ChangeConcluded || n.CorrelationID != "INC-7" || n.Outcome != string(delivery.Succeeded) ||
				n.Operation != "shop/op-1" || n.Record != "sha256:rec" || n.Stage != "prod" {
				t.Errorf("change %+v", n)
			}
			// Concluded once: the operation is no longer followed.
			state.hub.tick(context.Background())
			select {
			case n := <-got:
				t.Errorf("notified twice: %+v", n)
			default:
			}
			if a := readChanges(t, s, "pacto://changes/delivery"); len(a.Changes) != 1 || a.Changes[0].CorrelationID != "INC-7" {
				t.Errorf("read %+v", a)
			}
		})
	}
}

func TestOutcomeOnlyToProposingSession(t *testing.T) {
	state := NewAgentState()
	apiA, apiB := newOutcomeAPI("shop", "op-a", ""), newOutcomeAPI("shop", "op-b", "")
	a, gotA := outcomeSession(t, state, apiA, nil, true)
	b, gotB := outcomeSession(t, state, apiB, nil, true)
	subscribeDelivery(t, state, a, 1)
	subscribeDelivery(t, state, b, 2)
	propose(t, a, "A-1")
	apiA.conclude("shop", "op-a", delivery.Failed)
	apiB.conclude("shop", "op-a", delivery.Failed)
	state.hub.tick(context.Background())
	if c := noticesOf(t, receive(t, gotA)); c.Changes[0].CorrelationID != "A-1" {
		t.Errorf("A got %+v", c)
	}
	select {
	case n := <-gotB:
		t.Errorf("B was told of A's operation: %+v", n)
	case <-time.After(50 * time.Millisecond):
	}
}

const refusalsBody = `{"recorded":true,"refusals":[%s],"provision":[%s]}`

func TestRefusalNotifiedAsBlocked(t *testing.T) {
	state := NewAgentState()
	reads := &lockedReads{body: fmt.Sprintf(refusalsBody, `{"service":"pay","version":"1.0.0","check":"version","code":"VersionBumpRequired","at":"2026-11-28T08:00:00Z"}`, "")}
	s, got := outcomeSession(t, state, newOutcomeAPI("shop", "op", ""), reads.reads, true)
	subscribeDelivery(t, state, s, 1)
	// What was refused before the subscription is not new.
	state.hub.tick(context.Background())
	select {
	case n := <-got:
		t.Fatalf("an old refusal was notified: %+v", n)
	default:
	}
	reads.set(fmt.Sprintf(refusalsBody,
		`{"service":"pay","version":"1.1.0","check":"manifests","namespace":"shop","stage":"prod","digest":"sha256:d","record":"sha256:r","code":"ManifestRefused","at":"2026-11-28T09:00:00Z"},`+
			`{"service":"pay","version":"1.0.0","check":"version","code":"VersionBumpRequired","at":"2026-11-28T08:00:00Z"}`,
		`{"service":{"name":"db"},"stage":"prod","namespace":"shop","codes":["OfferingMissing"],"record":"sha256:p","operation":"prov-1","at":"2026-11-28T09:01:00Z"}`))
	state.hub.tick(context.Background())
	c := noticesOf(t, receive(t, got))
	if c.Count != 2 {
		t.Fatalf("notification %+v", c)
	}
	byCode := map[string]changeNotice{}
	for _, n := range c.Changes {
		byCode[n.Code] = n
	}
	if n := byCode["ManifestRefused"]; n.Kind != fleet.ChangeBlocked || n.Entity == nil || n.Entity.Name != "pay" || n.Revision != "1.1.0" || n.Stage != "prod" || n.Record != "sha256:r" {
		t.Errorf("promote %+v", n)
	}
	if n := byCode["OfferingMissing"]; n.Operation != "shop/prov-1" || n.Entity == nil || n.Entity.Name != "db" || n.Record != "sha256:p" {
		t.Errorf("provision %+v", n)
	}
	// A read that fails or answers no refusals list notifies nothing.
	reads.set(`not json`)
	state.hub.tick(context.Background())
	reads.mu.Lock()
	reads.err = errors.New("down")
	reads.mu.Unlock()
	state.hub.tick(context.Background())
	select {
	case n := <-got:
		t.Errorf("notified on a failed read: %+v", n)
	default:
	}
}

func TestPendingOpsBounded(t *testing.T) {
	buf := &strings.Builder{}
	ctx := jsonLogger(buf)
	d := newDeliveryWatch(newOutcomeAPI("shop", "x", ""), nil)
	for i := range maxPendingOps + 3 {
		op := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "shop", Name: fmt.Sprintf("op-%02d", i)}}
		d.track(ctx, op, "")
	}
	if len(d.pending) != maxPendingOps || d.pending[0].name != "op-03" {
		t.Fatalf("pending %+v", d.pending)
	}
	if !strings.Contains(buf.String(), "op-02") {
		t.Errorf("a dropped operation left no log line: %s", buf)
	}
	// An operation that cannot be read stays followed.
	api := newOutcomeAPI("shop", "x", "")
	api.get = errors.New("forbidden")
	d = newDeliveryWatch(api, nil)
	d.track(ctx, &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "shop", Name: "op"}}, "")
	if news := d.refresh(ctx); len(news) != 0 || len(d.pending) != 1 {
		t.Errorf("news %v, pending %v", news, d.pending)
	}
}

func TestProposeAnswerNamesOutcomePath(t *testing.T) {
	live, _ := outcomeSession(t, NewAgentState(), newOutcomeAPI("shop", "op-1", ""), nil, true)
	if got := propose(t, live, "INC-1"); !strings.Contains(got, "pacto://changes/delivery") || !strings.Contains(got, "INC-1") {
		t.Errorf("live outcome %q", got)
	}
	if got := propose(t, live, ""); !strings.Contains(got, "shop/op-1") {
		t.Errorf("live outcome without a correlation id %q", got)
	}
	if got := (*deliveryWatch)(nil).outcomePath(nil, "x"); got != "" {
		t.Errorf("a propose that named no operation has an outcome path %q", got)
	}
	static, _ := outcomeSession(t, NewAgentState(), newOutcomeAPI("shop", "op-1", ""), nil, false)
	if got := propose(t, static, "INC-1"); !strings.Contains(got, "pacto_delivery_get") || !strings.Contains(got, "op-1") {
		t.Errorf("static outcome %q", got)
	}
}

func TestDeliveryChangesNeverInSharedLog(t *testing.T) {
	state := NewAgentState()
	apiA := newOutcomeAPI("shop", "op-a", "")
	readsA := &lockedReads{body: fmt.Sprintf(refusalsBody, "", "")}
	a, gotA := outcomeSession(t, state, apiA, readsA.reads, true)
	b, _ := outcomeSession(t, state, newOutcomeAPI("shop", "op-b", ""), (&lockedReads{body: fmt.Sprintf(refusalsBody, "", "")}).reads, true)
	subscribeDelivery(t, state, a, 1)
	propose(t, a, "A-1")
	apiA.conclude("shop", "op-a", delivery.Succeeded)
	readsA.set(fmt.Sprintf(refusalsBody, `{"service":"pay","version":"2.0.0","check":"version","code":"VersionBumpRequired","at":"2026-11-28T09:00:00Z"}`, ""))
	state.hub.tick(context.Background())
	if c := noticesOf(t, receive(t, gotA)); c.Count != 2 {
		t.Fatalf("A got %+v", c)
	}
	if got := readChanges(t, b, "pacto://changes/delivery"); len(got.Changes) != 0 {
		t.Errorf("B read A's delivery changes: %+v", got.Changes)
	}
	if got := readChanges(t, a, "pacto://changes/delivery"); len(got.Changes) != 2 {
		t.Errorf("A read %+v", got.Changes)
	}
	for _, topic := range changeTopics {
		changes, _, _ := state.hub.log.since(time.Time{}, topic)
		for _, c := range changes {
			if c.Kind == fleet.ChangeConcluded || c.Kind == fleet.ChangeBlocked {
				t.Errorf("the shared log holds %+v", c)
			}
		}
	}
}

// TestUnsubscribedDeliveryReadIsLive: a server whose client never
// subscribed reads the refusals route with its own credential when it reads
// the delivery topic; the first read starts its log.
func TestUnsubscribedDeliveryReadIsLive(t *testing.T) {
	reads := &lockedReads{body: fmt.Sprintf(refusalsBody, "", "")}
	s, _ := outcomeSession(t, NewAgentState(), newOutcomeAPI("shop", "op", ""), reads.reads, true)
	if a := readChanges(t, s, "pacto://changes/delivery"); len(a.Changes) != 0 {
		t.Fatalf("first read %+v", a)
	}
	reads.set(fmt.Sprintf(refusalsBody, `{"service":"pay","version":"2.0.0","check":"version","code":"VersionBumpRequired","at":"2026-11-28T09:00:00Z"}`, ""))
	if a := readChanges(t, s, "pacto://changes/delivery"); len(a.Changes) != 1 || a.Changes[0].Kind != fleet.ChangeBlocked {
		t.Errorf("second read %+v", a)
	}
}

// TestReadOperationOutcomeNotified: an operation the agent reads while it
// runs (one the promoter raised, which it never proposed) is followed, read
// twice it is followed once, and its outcome is notified as a proposed
// one's; one it reads once it concluded is not followed.
func TestReadOperationOutcomeNotified(t *testing.T) {
	state := NewAgentState()
	api := newOutcomeAPI("shop", "op-1", "delivery.pacto.trianalab.io/provision")
	s, got := outcomeSession(t, state, api, nil, true)
	subscribeDelivery(t, state, s, 1)
	for range 2 {
		if res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_delivery_get", Arguments: map[string]any{"namespace": "shop", "name": "raised-1"}}); err != nil || res.IsError {
			t.Fatalf("get: %v %+v", err, res)
		}
	}
	api.conclude("shop", "raised-1", delivery.Succeeded)
	state.hub.tick(context.Background())
	if c := noticesOf(t, receive(t, got)); c.Count != 1 || c.Changes[0].Operation != "shop/raised-1" || c.Changes[0].Outcome != string(delivery.Succeeded) {
		t.Fatalf("notification %+v", c)
	}
	if _, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_delivery_get", Arguments: map[string]any{"namespace": "shop", "name": "raised-1"}}); err != nil {
		t.Fatal(err)
	}
	state.hub.tick(context.Background())
	select {
	case n := <-got:
		t.Errorf("a concluded operation read again was notified: %+v", n)
	default:
	}
}
