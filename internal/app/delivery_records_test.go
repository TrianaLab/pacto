package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

const recStream = "c/prod/payments-prod"

// recordEnv is a registry holding a Stage's records, and a delivery client
// that reads them.
type recordEnv struct {
	t      *testing.T
	d      *Delivery
	c      *dynamicfake.FakeDynamicClient
	srv    *httptest.Server
	host   string
	key    ed25519.PrivateKey
	anchor ocispec.Descriptor
	// tagged writes the stream's records as write-once tags, as the recorder
	// does on a registry without the Referrers API.
	tagged bool
}

func newRecordEnv(t *testing.T, objs ...runtime.Object) *recordEnv {
	t.Helper()
	return newRecordEnvOn(t, testutil.ReferrersOptions{}, objs...)
}

// newRecordEnvOn is newRecordEnv on a registry configured by opts.
func newRecordEnvOn(t *testing.T, opts testutil.ReferrersOptions, objs ...runtime.Object) *recordEnv {
	t.Helper()
	srv := probedServer(t, testutil.NewReferrersRegistry(opts))
	t.Cleanup(srv.Close)
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(pub)
	trust, err := delivery.ParseTrust([]byte(pemKey))
	if err != nil {
		t.Fatal(err)
	}
	d, c, _ := deliveryFixture(t, "alice", nil, nil, objs...)
	d.Records = func(path string, insecure ...string) (*remote.Repository, error) {
		return ocireferrer.Open(path, ocireferrer.Options{Insecure: insecure})
	}
	d.Trust = &trust
	e := &recordEnv{t: t, d: d, c: c, srv: srv, host: strings.TrimPrefix(srv.URL, "http://"), key: key}
	anchor := deliveryrecord.Anchor(recStream)
	if err := ocireferrer.Push(context.Background(), e.repo("delivery/streams"), anchor); err != nil {
		t.Fatal(err)
	}
	e.anchor = anchor.ManifestDesc
	return e
}

// probedServer serves h on an address no earlier probedServer in this process
// had. The process prober (ocireferrer.Probes) remembers each registry host for
// the life of the process, so a server on a reused port would take what an
// earlier test's registry supported. Every server a test probes comes from
// here, so the tests share that prober and may run in parallel.
func probedServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	return uniqueServer(t, func() *httptest.Server { return httptest.NewServer(h) })
}

var probedAddrs struct {
	sync.Mutex
	seen map[string]bool
}

// uniqueServer starts servers until one is on a new address and closes the rest.
func uniqueServer(t *testing.T, start func() *httptest.Server) *httptest.Server {
	t.Helper()
	for {
		srv := start()
		addr := srv.Listener.Addr().String()
		probedAddrs.Lock()
		used := probedAddrs.seen[addr]
		if probedAddrs.seen == nil {
			probedAddrs.seen = map[string]bool{}
		}
		probedAddrs.seen[addr] = true
		probedAddrs.Unlock()
		if !used {
			t.Cleanup(srv.Close)
			return srv
		}
		srv.Close()
	}
}

func (e *recordEnv) repo(path string) *remote.Repository {
	r, _ := ocireferrer.Open(e.host+"/"+path, ocireferrer.Options{})
	return r
}

// attach signs p and attaches it to subject in repo, as the recorder does.
func (e *recordEnv) attach(repo string, subject ocispec.Descriptor, p delivery.RecordPredicate) string {
	e.t.Helper()
	st := delivery.Statement{Type: delivery.StatementType, PredicateType: delivery.PredicateOperation, Predicate: p}
	b, id, err := delivery.SignRecord(context.Background(), edSigner(e.key), st)
	if err != nil {
		e.t.Fatal(err)
	}
	art := ocireferrer.Build(delivery.BundleMediaType, delivery.BundleMediaType, b, &subject,
		map[string]string{deliveryrecord.AnnPredicateType: delivery.PredicateOperation})
	if e.tagged && repo == "delivery/streams" {
		e.tag(art, fmt.Sprintf("%s-%d-%s", deliveryrecord.AnchorTag(p.Chain.Stream), p.Chain.Seq, art.ManifestDesc.Digest.Encoded()[:12]))
		return id
	}
	if err := ocireferrer.Push(context.Background(), e.repo(repo), art); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// tag writes art to the streams repository under tag only.
func (e *recordEnv) tag(art ocireferrer.Artifact, tag string) {
	e.t.Helper()
	ctx, r := context.Background(), e.repo("delivery/streams")
	if err := r.Push(ctx, art.ConfigDesc, bytes.NewReader(art.Config)); err != nil {
		e.t.Fatal(err)
	}
	if err := r.Push(ctx, art.PayloadDesc, bytes.NewReader(art.Payload)); err != nil {
		e.t.Fatal(err)
	}
	if err := r.PushReference(ctx, art.ManifestDesc, bytes.NewReader(art.Manifest), tag); err != nil {
		e.t.Fatal(err)
	}
}

// move is the predicate of an operation that moved the Stage before → after.
func move(seq int64, parent, name, before, after string) delivery.RecordPredicate {
	return delivery.RecordPredicate{Kind: delivery.RecordOperation,
		Type:    &delivery.RecordType{ID: delivery.TypePromote},
		Intent:  delivery.RecordIntent{UID: "uid-" + name, Name: name, Params: &delivery.Params{From: before, To: after}, Reason: "ship " + name},
		Actor:   &delivery.RecordActor{User: "bot", Class: delivery.ClassAgent},
		Outcome: &delivery.RecordOutcome{Result: delivery.Succeeded, Verification: delivery.Verified, Pointer: delivery.PointerChange{Before: before, After: after}},
		Chain:   delivery.Chain{Stream: recStream, Seq: seq, Parent: parent},
		Time:    delivery.RecordTime{Finished: "2026-10-21T10:00:00Z"}}
}

// setStream writes the Stage's stream status.
func (e *recordEnv) setStream(fields map[string]any) {
	e.t.Helper()
	ri := e.c.Resource(gvrStages).Namespace("prod")
	u, _ := ri.Get(context.Background(), "payments-prod", metav1.GetOptions{})
	for k, v := range fields {
		_ = unstructured.SetNestedField(u.Object, v, "status", k)
	}
	if _, err := ri.Update(context.Background(), u, metav1.UpdateOptions{}); err != nil {
		e.t.Fatal(err)
	}
}

// twoRecords records boot ("" → C) and ship (C → A), the version the Stage
// runs, with an approval and an onBehalfOf on ship.
func (e *recordEnv) twoRecords() (string, string) {
	r1 := e.attach("delivery/streams", e.anchor, move(1, "", "boot", "", dlC))
	ship := move(2, r1, "ship", dlC, dlA)
	ship.Actor.OnBehalfOf = &delivery.OnBehalfOf{User: "carol", Asserted: true}
	ship.Approvals = []delivery.RecordApproval{{By: "alice", Decision: delivery.Approve}}
	ship.Verdicts = []delivery.Verdict{{Gate: delivery.GateContract, Result: delivery.Pass}}
	ship.Guarded = true
	r2 := e.attach("delivery/streams", e.anchor, ship)
	e.setStream(map[string]any{"lastOp": "uid-ship", "stream": map[string]any{"id": recStream, "seq": int64(2),
		"recordedSeq": int64(2), "head": r2, "anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream)}})
	return r1, r2
}

func shipSpec(to string) map[string]any {
	return map[string]any{"type": delivery.TypePromote, "stage": "payments-prod", "params": map[string]any{"from": dlC, "to": to},
		"actor": map[string]any{"user": "bot"}}
}

func TestHistoryFromRecords(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t,
		opFixture("ship", shipSpec(dlA), map[string]any{"phase": "Concluded", "outcome": "Succeeded", "seq": int64(2)}),
		opFixture("next", shipSpec(dlB), map[string]any{"phase": "Verifying"}))
	_, r2 := e.twoRecords()
	h, err := e.d.History(context.Background(), "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, en := range h.Entries {
		lines = append(lines, en.Operation+":"+en.Record)
	}
	if h.Source != delivery.SourceRecords || h.Completeness != "complete" || h.Head != r2 || len(h.Problems) != 0 ||
		len(lines) != 3 || lines[1] != "ship:"+r2 || lines[2] != "next:" || !strings.Contains(h.Note, "verified with trust config") {
		t.Fatalf("history = %+v (%v)", h, lines)
	}

	// With no trust config the records are listed and the answer is partial.
	e.d.Trust = nil
	h, _ = e.d.History(context.Background(), "prod", "payments-prod")
	if h.Completeness != "partial" || !strings.Contains(h.Note, "no signature was checked") || len(h.Entries) != 3 {
		t.Fatalf("unverified history = %+v", h)
	}
}

// TestHistoryNamesASeqNothingHolds: a seq the Stage concluded that has
// neither a record nor an Operation is a hole, never nothing having happened.
// A seq whose conclusion is still being written, or held by a live Operation,
// is not.
func TestHistoryNamesASeqNothingHolds(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t,
		opFixture("late", shipSpec(dlB), map[string]any{"phase": "Verifying"}),
		opFixture("live", shipSpec(dlB), map[string]any{"phase": "Concluded", "seq": int64(5)}),
		opFixture("old", shipSpec(dlB), map[string]any{"phase": "Concluded", "seq": int64(6), "stageUID": "an-earlier-stage"}))
	_, r2 := e.twoRecords()
	e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "seq": int64(6), "recordedSeq": int64(2), "head": r2,
		"anchor":    deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream),
		"concluded": []any{map[string]any{"uid": "uid-late", "seq": int64(4)}, map[string]any{"uid": "uid-gone", "seq": int64(3)}}}})
	h, _ := e.d.History(context.Background(), "prod", "payments-prod")
	want := []string{"local seq 3 concluded, but neither its record nor its Operation can be read",
		"local seq 6 concluded, but neither its record nor its Operation can be read"}
	if h.Completeness != "partial" || fmt.Sprint(h.Problems) != fmt.Sprint(want) {
		t.Fatalf("history = %s %v", h.Completeness, h.Problems)
	}
}

// TestHistoryNamesARecordThatDidNotVerify: an Operation whose record exists
// but could not be verified says so, never that it is not recorded yet.
func TestHistoryNamesARecordThatDidNotVerify(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t, opFixture("live", shipSpec(dlB), map[string]any{"phase": "Concluded", "seq": int64(3),
		"record": map[string]any{"digest": "sha256:unverified", "seq": int64(3)}}))
	e.twoRecords()
	h, _ := e.d.History(context.Background(), "prod", "payments-prod")
	if last := h.Entries[len(h.Entries)-1]; last.Operation != "live" || last.Record != "" || last.UnverifiedRecord != "sha256:unverified" {
		t.Fatalf("history = %+v", h.Entries)
	}
}

func TestHistoryRecordsProblems(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "head": "sha256:gone",
		"anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream)}})
	h, _ := e.d.History(context.Background(), "prod", "payments-prod")
	if h.Completeness != "partial" || len(h.Problems) != 1 || !strings.Contains(h.Problems[0], "lost history") ||
		!strings.Contains(h.Note, "show problems") {
		t.Fatalf("history = %+v", h)
	}

	// An anchor for another stream, then a registry that is gone: history falls
	// back to the cluster and says the records could not be read.
	e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "anchor": deliveryrecord.AnchorRef(e.host+"/x", "other")}})
	h, _ = e.d.History(context.Background(), "prod", "payments-prod")
	if h.Source != delivery.SourceStatus || len(h.Unreadable) != 1 || !strings.Contains(h.Note, "could not be read") {
		t.Fatalf("history with a foreign anchor = %+v", h)
	}
	e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream)}})
	e.srv.Close()
	h, _ = e.d.History(context.Background(), "prod", "payments-prod")
	if h.Source != delivery.SourceStatus || len(h.Unreadable) != 1 || !strings.Contains(h.Unreadable[0], "reading the records") {
		t.Fatalf("history with the registry down = %+v", h)
	}
	e.d.Records = func(string, ...string) (*remote.Repository, error) { return nil, errors.New("bad path") }
	h, _ = e.d.History(context.Background(), "prod", "payments-prod")
	if len(h.Unreadable) != 1 || !strings.Contains(h.Unreadable[0], "bad path") {
		t.Fatalf("history with no repository = %+v", h)
	}
	if _, err := e.d.History(context.Background(), "prod", "missing"); err == nil {
		t.Fatal("history of a missing Stage")
	}
}

func TestBlame(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t,
		opFixture("live", shipSpec(dlB), map[string]any{"phase": "Concluded", "outcome": "Succeeded", "seq": int64(3),
			"pointer": map[string]any{"before": dlA, "after": dlB}, "verdicts": []any{map[string]any{"gate": "health", "result": "Pass"}},
			"approvals": []any{map[string]any{"name": "a1", "by": "dave", "decision": "approve"}}}))
	e.twoRecords()
	ctx := context.Background()
	b, err := e.d.Blame(ctx, "prod", "payments-prod", "")
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(b.Digest, b.Change.Operation, b.OnBehalfOf, b.IntentReason, b.Approvals, len(b.Verdicts), b.Source)
	if want := fmt.Sprint(dlA, "ship", "carol", "ship ship", []delivery.RecordApproval{{By: "alice", Decision: delivery.Approve}}, 1,
		delivery.SourceRecords); got != want {
		t.Fatalf("blame = %s, want %s", got, want)
	}
	// B was put in place by an operation not recorded yet: read from its status.
	b, _ = e.d.Blame(ctx, "prod", "payments-prod", dlB)
	if b.Change == nil || b.Change.Operation != "live" || b.Change.Record != "" || len(b.Approvals) != 1 || b.Approvals[0].By != "dave" ||
		b.Completeness != "partial" || len(b.Unsigned) == 0 || !strings.Contains(b.Note, "unsigned status") {
		t.Fatalf("blame of an unrecorded change = %+v", b)
	}
	if b, _ := e.d.Blame(ctx, "prod", "payments-prod", ""); b.Completeness != "complete" || len(b.Unsigned) != 0 {
		t.Fatalf("blame from a signed record = %+v", b)
	}
}

func TestBlameOfAVersionNeverMovedTo(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	ctx := context.Background()
	b, _ := e.d.Blame(ctx, "prod", "payments-prod", dlE)
	if b.Change != nil || !strings.Contains(b.Note, "no change in the stream") {
		t.Fatalf("blame of a version never moved to = %+v", b)
	}
	e.d.Trust = nil
	b, _ = e.d.Blame(ctx, "prod", "payments-prod", dlE)
	if !strings.Contains(b.Note, "cannot say who moved it") {
		t.Fatalf("blame on a partial history = %+v", b)
	}
	if _, err := e.d.Blame(ctx, "prod", "missing", ""); err == nil {
		t.Fatal("blame of a missing Stage")
	}
}

// unrecordableEnv: live moved the Stage to B, but its approval was gone
// before the recorder ran, so its record says only that it could not be
// recorded. It returns that record's id.
func unrecordableEnv(t *testing.T) (*recordEnv, string) {
	t.Helper()
	e := newRecordEnv(t,
		opFixture("live", shipSpec(dlB), map[string]any{"phase": "Concluded", "outcome": "Succeeded", "seq": int64(3),
			"pointer":   map[string]any{"before": dlA, "after": dlB},
			"approvals": []any{map[string]any{"name": "a1", "by": "dave", "decision": "approve"}}}))
	_, r2 := e.twoRecords()
	// The approval was gone before the recorder ran: the record of live says
	// only that it could not be recorded, and the Stage runs B.
	r3 := e.attach("delivery/streams", e.anchor, delivery.RecordPredicate{Kind: delivery.RecordUnrecordable,
		Intent: delivery.RecordIntent{UID: "uid-live", Name: "live"}, Chain: delivery.Chain{Stream: recStream, Seq: 3, Parent: r2},
		Unrecordable: &delivery.Refusal{Check: delivery.CheckApproval, Message: "approval a1 is gone"}})
	e.setStream(map[string]any{"pointer": dlB, "stream": map[string]any{"id": recStream, "seq": int64(3), "recordedSeq": int64(3),
		"head": r3, "anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream)}})
	return e, r3
}

func TestBlameOfAnUnrecordableMove(t *testing.T) {
	t.Parallel()
	e, r3 := unrecordableEnv(t)
	ctx := context.Background()
	h, _ := e.d.History(ctx, "prod", "payments-prod")
	last := h.Entries[len(h.Entries)-1]
	if len(h.Entries) != 3 || last.Record != r3 || last.To != dlB || last.Pointer == nil || !strings.HasPrefix(last.Reason, "Unrecordable") {
		t.Fatalf("history = %+v", h.Entries)
	}
	b, _ := e.d.Blame(ctx, "prod", "payments-prod", "")
	// The record refused to vouch for the move: what blame read from the
	// Operation is labelled unsigned, and the answer is not complete.
	if b.Change == nil || b.Change.Operation != "live" || len(b.Approvals) != 1 || b.Approvals[0].By != "dave" ||
		b.Completeness != "partial" || len(b.Unsigned) == 0 || !strings.Contains(b.Note, "could not vouch for it") {
		t.Fatalf("blame = %+v", b)
	}
}

// TestBlameOfAnUnrecordableMoveWithItsOperationGone: what the unrecordable
// change moved is unknown, never nobody.
func TestBlameOfAnUnrecordableMoveWithItsOperationGone(t *testing.T) {
	t.Parallel()
	e, _ := unrecordableEnv(t)
	ctx := context.Background()
	if err := e.c.Resource(gvrOperations).Namespace("prod").Delete(ctx, "live", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	b, _ := e.d.Blame(ctx, "prod", "payments-prod", "")
	if b.Change != nil || b.Completeness != "partial" || !strings.Contains(b.Note, "unrecordable record hides") {
		t.Fatalf("blame with the Operation gone = %+v", b)
	}
}

func TestHistorySaysWhetherItWasVerified(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	if h, _ := e.d.History(context.Background(), "prod", "payments-prod"); !h.Verified {
		t.Fatal("a history read with a trust config is not marked verified")
	}
	e.d.Trust = nil
	if h, _ := e.d.History(context.Background(), "prod", "payments-prod"); h.Verified {
		t.Fatal("a history read with no trust config is marked verified")
	}
}

func TestBlameFromStatusAndEmptyStage(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, "alice", nil, nil,
		opFixture("ship", map[string]any{"type": delivery.TypePromote, "stage": "payments-prod", "params": map[string]any{"to": dlA},
			"actor": map[string]any{"user": "bot"}, "onBehalfOf": map[string]any{"user": "carol"}, "reason": "why"},
			map[string]any{"phase": "Concluded", "seq": int64(1), "pointer": map[string]any{"after": dlA}}))
	b, err := d.Blame(context.Background(), "prod", "payments-prod", "")
	if err != nil || b.Change == nil || b.OnBehalfOf != "carol" || b.IntentReason != "why" || b.Source != delivery.SourceStatus {
		t.Fatalf("blame = %+v %v", b, err)
	}
	ri := c.Resource(gvrStages).Namespace("prod")
	u, _ := ri.Get(context.Background(), "payments-prod", metav1.GetOptions{})
	unstructured.RemoveNestedField(u.Object, "status", "pointer")
	_, _ = ri.Update(context.Background(), u, metav1.UpdateOptions{})
	if b, _ := d.Blame(context.Background(), "prod", "payments-prod", ""); b.Note != "the Stage runs nothing yet" {
		t.Fatalf("blame of an empty Stage = %+v", b)
	}
}

func TestUndo(t *testing.T) {
	t.Parallel()
	applied := func(before, after string) map[string]any {
		return map[string]any{"phase": "Concluded", "outcome": "Succeeded", "pointer": map[string]any{"before": before, "after": after}}
	}
	e := newRecordEnv(t,
		opFixture("ship", shipSpec(dlA), applied(dlC, dlA)),
		opFixture("older", shipSpec(dlC), applied(dlB, dlC)),
		opFixture("first", shipSpec(dlC), applied("", dlC)),
		opFixture("same", shipSpec(dlE), applied(dlA, dlE)),
		opFixture("refused", shipSpec(dlB), map[string]any{"phase": "Concluded", "outcome": "Rejected"}))
	e.twoRecords()
	ctx := context.Background()
	u, err := e.d.Undo(ctx, "prod", "ship", "")
	if err != nil || u.Kind != "rollback" || u.Plan == nil || !strings.Contains(u.Command, "--type rollback --undoes ship") ||
		!strings.Contains(u.Command, "--intent-digest "+u.Plan.IntentDigest) {
		t.Fatalf("undo of the running change = %+v %v", u, err)
	}
	u, err = e.d.Undo(ctx, "prod", "older", "")
	if err != nil || u.Kind != "promote" || !strings.Contains(u.Command, "--to "+dlB) || !strings.Contains(u.Note, "every gate runs") {
		t.Fatalf("undo of an older change = %+v %v", u, err)
	}
	for name, want := range map[string]string{"first": "first version", "same": "already runs", "refused": "moved nothing"} {
		if u, err := e.d.Undo(ctx, "prod", name, ""); err != nil || u.Kind != "none" || !strings.Contains(u.Note, want) {
			t.Errorf("undo of %s = %+v %v", name, u, err)
		}
	}
}

func TestUndoRefusals(t *testing.T) {
	t.Parallel()
	applied := map[string]any{"phase": "Concluded", "outcome": "Succeeded", "pointer": map[string]any{"before": dlC, "after": dlB}}
	e := newRecordEnv(t, opFixture("older", shipSpec(dlC), applied))
	e.twoRecords()
	ctx := context.Background()
	// boot is gone from the cluster; its record says what it did.
	u, err := e.d.Undo(ctx, "prod", "boot", "payments-prod")
	if err != nil || u.Kind != "none" || !strings.Contains(u.Note, "first version") {
		t.Fatalf("undo of a recorded, deleted operation = %+v %v", u, err)
	}
	// ship is the change the Stage runs, and its Operation is gone: going
	// back is a promote, and the note says the Stage did not change.
	u, err = e.d.Undo(ctx, "prod", "ship", "payments-prod")
	if err != nil || u.Kind != "promote" || !strings.Contains(u.Note, "still runs this change") || !strings.Contains(u.Command, "--to "+dlC) {
		t.Fatalf("undo of the running change whose Operation is gone = %+v %v", u, err)
	}
	// A later rollback put the same version back: the Stage runs that
	// change, not ship's, so the note must not say it still runs ship.
	e.setStream(map[string]any{"lastOp": "uid-rollback"})
	u, err = e.d.Undo(ctx, "prod", "ship", "payments-prod")
	if err != nil || u.Kind != "promote" || strings.Contains(u.Note, "still runs this change") || !strings.Contains(u.Note, "changed since") {
		t.Fatalf("undo of a deleted change a later one replaced with the same version = %+v %v", u, err)
	}
	e.setStream(map[string]any{"lastOp": "uid-ship"})
	_, err = e.d.Undo(ctx, "prod", "boot", "")
	wantErrContaining(t, err, "name its Stage")
	_, err = e.d.Undo(ctx, "prod", "nowhere", "payments-prod")
	wantErrContaining(t, err, "no record of Stage payments-prod names it")
	_, err = e.d.Undo(ctx, "prod", "nowhere", "missing")
	wantErrContaining(t, err, "missing")

	gone := opFixture("orphan", map[string]any{"type": delivery.TypePromote, "stage": "missing"}, applied)
	_, _ = e.c.Resource(gvrOperations).Namespace("prod").Create(ctx, gone.(*unstructured.Unstructured), metav1.CreateOptions{})
	_, err = e.d.Undo(ctx, "prod", "orphan", "")
	wantErrContaining(t, err, "missing")
	e.c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("who knows")
	})
	_, err = e.d.Undo(ctx, "prod", "older", "")
	wantErrContaining(t, err, "who knows")
}

// TestVerifyRecordsKeylessCommand: a keyless recorder has no key file, so
// the cosign command pins its identity under its trusted root.
func TestVerifyRecordsKeylessCommand(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(other)
	e.d.Trust = &delivery.TrustConfig{Keys: []delivery.TrustedKey{
		{PublicKey: pemKey, Streams: []string{"*/dev/*"}},
		{Identity: "https://recorder.example", Issuer: "https://issuer.example", TrustedRoot: string(sigtest.New(t).RootJSON)},
	}}
	v, err := e.d.VerifyRecords(context.Background(), "prod", "payments-prod")
	if err != nil || strings.Contains(v.Cosign, "--key") || !strings.Contains(v.Cosign,
		"--trusted-root trusted_root.json --certificate-identity 'https://recorder.example' --certificate-oidc-issuer 'https://issuer.example' --use-signed-timestamps --insecure-ignore-sct") {
		t.Fatalf("keyless command = %+v %v", v, err)
	}
}

// TestVerifyRecordsGuarded: each record says whether admission checked who
// asked and who approved, as its predicate does.
func TestVerifyRecordsGuarded(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	v, err := e.d.VerifyRecords(context.Background(), "prod", "payments-prod")
	if err != nil || len(v.Records) != 2 || !v.Records[1].Guarded || v.Records[0].Guarded {
		t.Fatalf("guarded = %+v %v", v, err)
	}
}

// TestVerifyRecordsUnrecordable: a stand-in for an operation that failed a
// recording check keeps nothing of what it did, so the stream does not verify.
func TestVerifyRecordsUnrecordable(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	r1 := e.attach("delivery/streams", e.anchor, move(1, "", "boot", "", dlC))
	stand := delivery.RecordPredicate{Kind: delivery.RecordUnrecordable, Intent: delivery.RecordIntent{UID: "uid-rb", Name: "ship-rollback"},
		Unrecordable: &delivery.Refusal{Check: delivery.CheckSensitive, Message: "a value looks like a secret"},
		Chain:        delivery.Chain{Stream: recStream, Seq: 2, Parent: r1}, Time: delivery.RecordTime{Finished: "2026-10-21T10:00:00Z"}}
	r2 := e.attach("delivery/streams", e.anchor, stand)
	e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "seq": int64(2), "recordedSeq": int64(2), "head": r2,
		"anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream)}})
	v, err := e.d.VerifyRecords(context.Background(), "prod", "payments-prod")
	if err != nil || v.OK || len(v.Problems) != 1 || !strings.Contains(v.Problems[0], "seq 2 (ship-rollback, record "+r2+") is an unrecordable stand-in") {
		t.Fatalf("verification = %+v %v", v, err)
	}
}

func TestVerifyRecords(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	ctx := context.Background()
	_, err := e.d.VerifyRecords(ctx, "prod", "payments-prod")
	wantErrContaining(t, err, "has no records")
	_, r2 := e.twoRecords()
	v, err := e.d.VerifyRecords(ctx, "prod", "payments-prod")
	if err != nil || !v.OK || v.Head != r2 || len(v.Records) != 2 || v.Records[1].Operation != "ship" || v.Records[0].Manifest == "" ||
		!strings.Contains(v.Cosign, "cosign verify-blob-attestation") || !strings.Contains(v.Cosign, v.Records[0].Manifest) {
		t.Fatalf("verification = %+v %v", v, err)
	}
	// A record signed by a key the trust config does not list.
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(other)
	trust, _ := delivery.ParseTrust([]byte(pemKey))
	e.d.Trust = &trust
	v, _ = e.d.VerifyRecords(ctx, "prod", "payments-prod")
	if v.OK || len(v.Unreadable) != 2 || len(v.Records) != 0 || !strings.Contains(v.Cosign, "<record manifest>") ||
		!strings.Contains(v.Cosign, "--key recorder.pub") {
		t.Fatalf("verification under another key = %+v", v)
	}
	e.srv.Close()
	_, err = e.d.VerifyRecords(ctx, "prod", "payments-prod")
	wantErrContaining(t, err, "reading the records")
	_, err = e.d.VerifyRecords(ctx, "prod", "missing")
	wantErrContaining(t, err, "missing")
	e.d.Trust = nil
	_, err = e.d.VerifyRecords(ctx, "prod", "payments-prod")
	wantErrContaining(t, err, "needs a trust config")
}

// TestVerifyRecordsUnderPostQuantumRule: the same records under
// requirePostQuantum: [record] read as unverified, since the recorder's key is
// classical, and the CLI, MCP and dashboard, which read through VerifyRecords,
// say why.
func TestVerifyRecordsUnderPostQuantumRule(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	pq := *e.d.Trust
	pq.RequirePostQuantum = []string{delivery.KindRecord}
	e.d.Trust = &pq
	v, _ := e.d.VerifyRecords(context.Background(), "prod", "payments-prod")
	if v.OK || len(v.Unreadable) != 2 || !strings.Contains(fmt.Sprint(v.Unreadable), "requires ML-DSA signatures on record") {
		t.Fatalf("verification under requirePostQuantum = %+v", v)
	}
}

// precedentEnv is a recordEnv whose apply repository holds one version, with
// six records of other Stages moving to it and one moving away from it.
func precedentEnv(t *testing.T) (*recordEnv, string) {
	t.Helper()
	e := newRecordEnv(t)
	e.twoRecords()
	ctx := context.Background()
	// The apply repository lives in the test registry, with one version in it.
	ri := e.c.Resource(gvrOCIRepository).Namespace("prod")
	u, _ := ri.Get(ctx, "payments", metav1.GetOptions{})
	_ = unstructured.SetNestedField(u.Object, "oci://"+e.host+"/apps/payments", "spec", "url")
	_, _ = ri.Update(ctx, u, metav1.UpdateOptions{})
	version := ocireferrer.Build("application/x-app", "application/x-app", []byte("v"), nil, nil)
	if err := ocireferrer.Push(ctx, e.repo("apps/payments"), version); err != nil {
		t.Fatal(err)
	}
	to := version.ManifestDesc.Digest.String()
	for i, outcome := range []delivery.Outcome{delivery.Failed, delivery.Succeeded, delivery.Failed, delivery.Succeeded, delivery.Failed, delivery.Failed} {
		p := move(int64(i+1), "", "t", dlA, to)
		p.Chain.Stream, p.Outcome.Result = "c/test/payments-test", outcome
		p.Time.Finished = "2026-10-2" + string(rune('0'+i)) + "T00:00:00Z"
		e.attach("apps/payments", version.ManifestDesc, p)
	}
	from := move(9, "", "f", to, dlB) // names the version as from, not to: not precedent
	e.attach("apps/payments", version.ManifestDesc, from)
	return e, to
}

func TestPlanPrecedent(t *testing.T) {
	t.Parallel()
	e, to := precedentEnv(t)
	ctx := context.Background()
	plan, _, err := e.d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: to})
	if err != nil {
		t.Fatal(err)
	}
	p := plan.Precedent
	if p == nil || p.Completeness != "complete" || len(p.Entries) != precedentLimit || p.Entries[0].Finished != "2026-10-25T00:00:00Z" ||
		p.Entries[0].Stream != "c/test/payments-test" || p.Entries[0].Type != delivery.TypePromote {
		t.Fatalf("precedent = %+v", p)
	}

	e.d.Trust = nil
	plan, _, _ = e.d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: to})
	if plan.Precedent.Completeness != "partial" || !strings.Contains(plan.Precedent.Note, "no signature") {
		t.Fatalf("unverified precedent = %+v", plan.Precedent)
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(other)
	trust, _ := delivery.ParseTrust([]byte(pemKey))
	e.d.Trust = &trust
	plan, _, _ = e.d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: to})
	if plan.Precedent.Completeness != "partial" || !strings.Contains(plan.Precedent.Note, "could not be verified") {
		t.Fatalf("precedent under another key = %+v", plan.Precedent)
	}
}

func TestPlanPrecedentUnreadable(t *testing.T) {
	t.Parallel()
	e, _ := precedentEnv(t)
	ctx := context.Background()
	ri := e.c.Resource(gvrOCIRepository).Namespace("prod")
	// A version the registry does not hold.
	plan, _, _ := e.d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlE})
	if !strings.Contains(plan.Precedent.Note, "could not be read") {
		t.Fatalf("precedent of a missing version = %+v", plan.Precedent)
	}
	e.d.Records = func(string, ...string) (*remote.Repository, error) { return nil, errors.New("bad path") }
	plan, _, _ = e.d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlE})
	if !strings.Contains(plan.Precedent.Note, "bad path") {
		t.Fatalf("precedent with no repository = %+v", plan.Precedent)
	}
	_ = ri.Delete(ctx, "payments", metav1.DeleteOptions{})
	plan, _, _ = e.d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeOverride, To: dlE})
	if plan.Precedent == nil || !strings.Contains(plan.Precedent.Note, "apply OCIRepository") {
		t.Fatalf("precedent with no apply repository = %+v", plan.Precedent)
	}
	e.d.Records = nil
	if plan, _, _ := e.d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeOverride, To: dlE}); plan.Precedent != nil {
		t.Fatalf("precedent with no records = %+v", plan.Precedent)
	}
}

// edSigner signs records with key through sigstore-go.
func edSigner(key ed25519.PrivateKey) delivery.Signer {
	kp, _ := signing.FromPrivateKey(key)
	return signing.Keyed(kp, "")
}

// TestFleetAudit walks every Stage: complete only when every Stage was read
// and every answer is complete.
func TestFleetAudit(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	ctx := context.Background()
	hs, err := e.d.HistoryAll(ctx, "", delivery.ServiceRef{})
	if err != nil || len(hs.Histories) != 2 || hs.Completeness != "partial" || len(hs.Unreadable) != 0 {
		t.Fatalf("history of every Stage (payments-test has no records) = %+v %v", hs, err)
	}
	if hs, _ = e.d.HistoryAll(ctx, "prod", delivery.ServiceRef{}); len(hs.Histories) != 1 || hs.Histories[0].Namespace != "prod" || hs.Completeness != "complete" {
		t.Fatalf("history of every Stage in prod = %+v", hs)
	}
}

func TestFleetVerify(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	ctx := context.Background()
	vs, err := e.d.VerifyAll(ctx, "prod")
	if err != nil || !vs.OK || len(vs.Streams) != 1 || vs.Completeness != "complete" || vs.Trust != e.d.Trust.Digest() {
		t.Fatalf("verify of every Stage in prod = %+v %v", vs, err)
	}
	vs, _ = e.d.VerifyAll(ctx, "")
	if vs.OK || len(vs.Streams) != 1 || vs.Completeness != "partial" || len(vs.Unreadable) != 1 ||
		!strings.Contains(vs.Unreadable[0], "test/payments-test: ") || !strings.Contains(vs.Unreadable[0], "has no records") {
		t.Fatalf("a Stage with no records does not verify: %+v", vs)
	}
}

func TestFleetAuditUnreadable(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	ctx := context.Background()
	// The walk hands each listed Stage to its history read, so what fails is
	// the read of the Stage's changes.
	e.c.PrependReactor("list", "operations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("gone")
	})
	if hs, _ := e.d.HistoryAll(ctx, "", delivery.ServiceRef{}); len(hs.Histories) != 0 || len(hs.Unreadable) != 2 || hs.Completeness != "partial" ||
		!strings.Contains(hs.Note, "may still have happened") {
		t.Fatalf("unreadable Stages = %+v", hs)
	}
	e.c.PrependReactor("list", "stages", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden")
	})
	_, err := e.d.HistoryAll(ctx, "", delivery.ServiceRef{})
	wantErrContaining(t, err, "forbidden")
	_, err = e.d.VerifyAll(ctx, "")
	wantErrContaining(t, err, "forbidden")
	e.d.Trust = nil
	_, err = e.d.VerifyAll(ctx, "")
	wantErrContaining(t, err, "needs a trust config")
}

// TestFleetAuditPerNamespace: a caller who may not list Stages cluster-wide
// gets every namespace it can read, and the answer names the others and is
// partial.
func TestFleetAuditPerNamespace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newRecordEnv(t, obj("v1", "Namespace", "", "prod", nil), obj("v1", "Namespace", "", "test", nil))
	e.twoRecords()
	e.c.PrependReactor("list", "stages", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if ns := a.GetNamespace(); ns == "" || ns == "test" {
			return true, nil, apierrors.NewForbidden(gvrStages.GroupResource(), "", errors.New("no"))
		}
		return false, nil, nil
	})
	hs, err := e.d.HistoryAll(ctx, "", delivery.ServiceRef{})
	if err != nil || len(hs.Histories) != 1 || hs.Histories[0].Namespace != "prod" || hs.Completeness != "partial" {
		t.Fatalf("history with Stages listable per namespace only = %+v %v", hs, err)
	}
	if got := strings.Join(hs.Unreadable, "|"); len(hs.Unreadable) != 1 || !strings.Contains(got, "in test") || !strings.Contains(hs.Note, "namespaces listed as unreadable") {
		t.Fatalf("the namespace it may not read is not named: %+v", hs)
	}
	vs, err := e.d.VerifyAll(ctx, "")
	if err != nil || len(vs.Streams) != 1 || vs.Completeness != "partial" || len(vs.Unreadable) != 1 {
		t.Fatalf("verify with Stages listable per namespace only = %+v %v", vs, err)
	}
	if _, err := e.d.HistoryAll(ctx, "test", delivery.ServiceRef{}); !apierrors.IsForbidden(err) {
		t.Fatalf("a namespace named with -n is not walked around: %v", err)
	}
}

// TestFleetAuditWalkIsBounded: the per-namespace walk stops at the audit's
// deadline and after auditLimit Stages, naming what it did not read.
func TestFleetAuditWalkIsBounded(t *testing.T) {
	t.Parallel()
	var nss []runtime.Object
	for i := range 20 {
		nss = append(nss, obj("v1", "Namespace", "", fmt.Sprint("ns", i), nil))
	}
	e := newRecordEnv(t, nss...)
	var lists atomic.Int64
	e.c.PrependReactor("list", "stages", func(a k8stesting.Action) (bool, runtime.Object, error) {
		lists.Add(1)
		if a.GetNamespace() == "" {
			return true, nil, apierrors.NewForbidden(gvrStages.GroupResource(), "", errors.New("no"))
		}
		l := &unstructured.UnstructuredList{}
		for i := range auditLimit {
			l.Items = append(l.Items, *obj("delivery.pacto.trianalab.io/v1", "Stage", a.GetNamespace(), fmt.Sprint("s", i), nil))
		}
		return true, l, nil
	})
	gone, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	hs, err := e.d.HistoryAll(gone, "", delivery.ServiceRef{})
	if err != nil || hs.Completeness != "partial" || len(hs.Unreadable) != 20 || !strings.Contains(hs.Unreadable[0], "namespace ns0 was not read: context deadline exceeded") {
		t.Fatalf("a walk past its deadline = %+v %v", hs, err)
	}
	lists.Store(0)
	w, err := e.d.auditStages(context.Background(), "", delivery.ServiceRef{}, false)
	if err != nil || lists.Load() > auditParallel+1 || len(w.Stages) > auditParallel*auditLimit ||
		len(w.Forbidden) < 20-auditParallel || !strings.Contains(w.Forbidden[len(w.Forbidden)-1], "one walk reads at most 500 Stages") {
		t.Fatalf("a walk past %d Stages: %d lists, %d Stages, unread %v, %v", auditLimit, lists.Load(), len(w.Stages), w.Forbidden, err)
	}
}

// serviceStages lists 600 Stages of orders and 3 of payments in ns.
func serviceStages(ns string) *unstructured.UnstructuredList {
	l := &unstructured.UnstructuredList{}
	for i := range 603 {
		svc := map[string]any{"name": "orders"}
		if i >= 600 {
			svc = map[string]any{"name": "payments"}
		}
		l.Items = append(l.Items, *obj("delivery.pacto.trianalab.io/v1", "Stage", ns, fmt.Sprint("s", i),
			map[string]any{"spec": map[string]any{"service": svc}}))
	}
	return l
}

// capped reports whether a walk left Stages unread at its bound.
func capped(hs *delivery.Histories) bool {
	return strings.Contains(strings.Join(hs.Unreadable, "|"), "one walk reads at most")
}

// TestHistoryAllFiltersBeforeTheCap: the service filter only narrows what
// the caller could list, and is applied before any Stage counts toward the
// walk's bound, cluster-wide and namespace by namespace.
func TestHistoryAllFiltersBeforeTheCap(t *testing.T) {
	t.Parallel()
	payments := delivery.ServiceRef{Name: "payments"}
	e := newRecordEnv(t, obj("v1", "Namespace", "", "a", nil), obj("v1", "Namespace", "", "b", nil))
	e.c.PrependReactor("list", "stages", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, serviceStages(a.GetNamespace()), nil
	})
	ctx := context.Background()
	if hs, err := e.d.HistoryAll(ctx, "", payments); err != nil || len(hs.Histories) != 3 || capped(hs.HistoryWalk) {
		t.Fatalf("cluster-wide walk for payments = %+v, %v", hs, err)
	}
	if hs, _ := e.d.HistoryAll(ctx, "", delivery.ServiceRef{}); !capped(hs.HistoryWalk) {
		t.Fatalf("without a filter the walk is still bounded: %v", hs.Unreadable)
	}
	// Per namespace: the cluster-wide list and namespace b are forbidden.
	e.c.PrependReactor("list", "stages", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if ns := a.GetNamespace(); ns == "" || ns == "b" {
			return true, nil, apierrors.NewForbidden(gvrStages.GroupResource(), "", errors.New("no"))
		}
		return false, nil, nil
	})
	var read atomic.Int64
	if got, err := e.d.namespaceStages(ctx, "a", payments, false, &read); err != nil || len(got) != 603 || read.Load() != 3 {
		t.Fatalf("one namespace for payments = %d Stages, %d counted, %v", len(got), read.Load(), err)
	}
	hs, err := e.d.HistoryAll(ctx, "", payments)
	if err != nil || len(hs.Histories) != 3 || capped(hs.HistoryWalk) || hs.Completeness != "partial" {
		t.Fatalf("per-namespace walk for payments = %+v, %v", hs, err)
	}
	if got := strings.Join(hs.Unreadable, "|"); !strings.Contains(got, "in b") {
		t.Fatalf("the forbidden namespace is not named: %s", got)
	}
}

// TestFleetAuditNoNamespaces: a caller who may list neither Stages nor
// namespaces cluster-wide is told to name a namespace.
func TestFleetAuditNoNamespaces(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.c.PrependReactor("list", "stages", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(gvrStages.GroupResource(), "", errors.New("no"))
	})
	e.c.PrependReactor("list", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(gvrNamespaces.GroupResource(), "", errors.New("no"))
	})
	_, err := e.d.HistoryAll(context.Background(), "", delivery.ServiceRef{})
	wantErrContaining(t, err, "name the namespace")
	// Typed, naming where the service's Stages are, and still forbidden.
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "namespace" ||
		!strings.Contains(r.MCP, "pacto_fleet_get") || !strings.Contains(r.CLI, "pacto fleet get") || !apierrors.IsForbidden(err) {
		t.Fatalf("refusal: %+v %v", r, err)
	}
}

func TestAuditIsBounded(t *testing.T) {
	t.Parallel()
	stages := make([]delivery.StageObject, auditLimit+1)
	out, unreadable := audit(context.Background(), stages, func(ctx context.Context, _ delivery.StageObject) (*int, error) {
		if _, ok := ctx.Deadline(); !ok {
			return nil, errors.New("no time limit")
		}
		return new(int), nil
	})
	if len(out) != auditLimit || len(unreadable) != 1 || !strings.Contains(unreadable[0], "1 Stages were not read") {
		t.Fatalf("out = %d, unreadable = %v", len(out), unreadable)
	}
}

// TestDeliveryUpstreamRecords: an upstream Stage in another cluster is read
// from its signed records, only with a trust config, and offers nothing when
// they cannot be read.
func TestDeliveryUpstreamRecords(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	ctx := context.Background()
	p := move(1, "", "ship", "", dlB)
	p.Verdicts = []delivery.Verdict{{Gate: delivery.GatePublished, Result: delivery.Pass}}
	e.attach("delivery/streams", e.anchor, p)
	stage, err := e.d.Stage(ctx, "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	stage.Spec.Candidates = delivery.Candidates{UpstreamRecords: &delivery.RemoteStage{Repository: e.host + "/delivery/streams", Stream: recStream}}
	if up, why := upstreamOf(ctx, e.d, stage); why != "" || len(up.Offered) != 1 || up.Offered[0] != dlB {
		t.Fatalf("offered: %+v %q", up, why)
	}
	stage.Status.UpstreamSeen = delivery.RecordMark{Stream: recStream, Seq: 5, Record: "sha256:gone"}
	if up, why := upstreamOf(ctx, e.d, stage); up != nil || !strings.Contains(why, "newest records were removed") {
		t.Fatalf("a stream cut before what the Stage read offers nothing: %+v %q", up, why)
	}
	stage.Status.UpstreamSeen = delivery.RecordMark{}
	records := e.d.Records
	e.d.Records = func(string, ...string) (*remote.Repository, error) { return nil, errors.New("bad reference") }
	if up, why := upstreamOf(ctx, e.d, stage); up != nil || why != "bad reference" {
		t.Fatalf("an unopenable repository offers nothing: %+v %q", up, why)
	}
	e.d.Records, e.d.Trust = records, nil
	if up, why := upstreamOf(ctx, e.d, stage); up != nil || !strings.Contains(why, "no trust config") {
		t.Fatalf("without trust nothing is read: %+v %q", up, why)
	}
}

// TestVerifyRecordsChecksTheRunner: a record that keeps an eval runner's
// signed answer verifies only when a runner key of the trust config signed
// it and the verdict cites what the runner signed, and the answer names who
// ran the exam.
func TestVerifyRecordsChecksTheRunner(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	ctx := context.Background()
	_, runnerKey, _ := ed25519.GenerateKey(rand.Reader)
	suite := "sha256:" + strings.Repeat("5", 64)
	payload, _ := json.Marshal(delivery.EvalStatement{Type: delivery.StatementType, PredicateType: delivery.PredicateEval,
		Subject:   []delivery.Subject{{Name: "agent", Digest: map[string]string{"sha256": strings.TrimPrefix(dlC, "sha256:")}}},
		Predicate: delivery.EvalResult{Operation: "uid-boot", Challenge: "c1", Suite: suite, Run: "run-7", Passed: 2, Total: 2}})
	signed, err := edSigner(runnerKey).Sign(ctx, delivery.PayloadType, payload)
	if err != nil {
		t.Fatal(err)
	}
	boot := move(1, "", "boot", "", dlC)
	boot.Verdicts = []delivery.Verdict{{Gate: "evals", Phase: "verify", Result: delivery.Pass, Citation: map[string]string{
		"runner": "evals-ci", "runnerBundle": string(signed), "subject": dlC, "operation": "uid-boot", "suite": suite, "run": "run-7", "passed": "2", "total": "2"}},
		{Gate: delivery.GateContract, Result: delivery.Pass}}
	r1 := e.attach("delivery/streams", e.anchor, boot)
	e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "seq": int64(1), "recordedSeq": int64(1), "head": r1,
		"anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream)}})

	v, err := e.d.VerifyRecords(ctx, "prod", "payments-prod")
	if err != nil || v.OK || len(v.Records) != 1 || len(v.Records[0].Runners) != 1 ||
		!strings.Contains(v.Records[0].Runners[0].Problem, "no runner key is trusted") {
		t.Fatalf("with no runner key = %+v %v", v, err)
	}
	runnerPEM, _ := delivery.PublicKeyPEM(runnerKey.Public())
	trust := *e.d.Trust
	trust.Keys = append(trust.Keys, delivery.TrustedKey{Name: "evals-ci-audited", PublicKey: runnerPEM, Role: delivery.RoleRunner})
	e.d.Trust = &trust
	v, err = e.d.VerifyRecords(ctx, "prod", "payments-prod")
	if rc := v.Records[0].Runners[0]; err != nil || !v.OK || !rc.OK || rc.Runner != "evals-ci-audited" || rc.Cited != "evals-ci" || rc.Gate != "evals" {
		t.Fatalf("with the runner's key = %+v %v", v, err)
	}
}

// TestVerifyRecordsNeedsTheRunner: an eval verdict that keeps no answer
// signed by its runner does not verify, whether its citation names a suite
// or the auditor's runner key names its provider.
func TestVerifyRecordsNeedsTheRunner(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, c := range map[string]struct {
		citation  map[string]string
		providers []string
	}{
		"a suite cited":     {map[string]string{"suite": "sha256:" + strings.Repeat("5", 64), "run": "run-7"}, nil},
		"a runner provider": {map[string]string{"run": "run-7"}, []string{"evals"}},
	} {
		e := newRecordEnv(t)
		boot := move(1, "", "boot", "", dlC)
		boot.Policy = &delivery.StageSpec{}
		boot.Policy.Gates.Verify.Checks = []delivery.GateCheck{{Name: "evals", Provider: "evals"}}
		boot.Verdicts = []delivery.Verdict{{Gate: "evals", Phase: "verify", Result: delivery.Pass, Citation: c.citation}}
		r1 := e.attach("delivery/streams", e.anchor, boot)
		e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "seq": int64(1), "recordedSeq": int64(1), "head": r1,
			"anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream)}})
		_, runnerKey, _ := ed25519.GenerateKey(rand.Reader)
		runnerPEM, _ := delivery.PublicKeyPEM(runnerKey.Public())
		trust := *e.d.Trust
		trust.Keys = append(trust.Keys, delivery.TrustedKey{Name: "ci", PublicKey: runnerPEM, Role: delivery.RoleRunner, Providers: c.providers})
		e.d.Trust = &trust
		v, err := e.d.VerifyRecords(ctx, "prod", "payments-prod")
		if err != nil || v.OK || len(v.Records[0].Runners) != 1 || v.Records[0].Runners[0].Problem != "the eval verdict keeps no answer signed by its runner" {
			t.Errorf("%s: %+v %v", name, v, err)
		}
	}
}

func TestRecordFound(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	_, r2 := e.twoRecords()
	v, err := e.d.Record(context.Background(), "prod", "payments-prod", r2)
	if err != nil || v.Record != r2 || v.Entry.Operation != "ship" || !v.Verified || v.Trust != e.d.Trust.Digest() ||
		v.OnBehalfOf != "carol" || v.IntentReason != "ship ship" || len(v.Verdicts) != 1 || v.AsOf == "" {
		t.Fatalf("record = %+v %v", v, err)
	}
	e.d.Trust = nil
	if v, _ := e.d.Record(context.Background(), "prod", "payments-prod", r2); v.Verified || v.Trust != "" {
		t.Fatalf("record read with no trust config = %+v", v)
	}
	if _, err := e.d.Record(context.Background(), "prod", "missing", r2); err == nil {
		t.Fatal("record of a missing Stage")
	}
	e.srv.Close()
	if _, err := e.d.Record(context.Background(), "prod", "payments-prod", r2); err == nil || !strings.Contains(err.Error(), "reading the records") {
		t.Fatalf("record with the registry down: %v", err)
	}
}

// TestRecordViewReadsWriteOnceTagStream: a record written as a write-once
// tag, on a registry without the Referrers API, is found by its id.
func TestRecordViewReadsWriteOnceTagStream(t *testing.T) {
	t.Parallel()
	e := newRecordEnvOn(t, testutil.ReferrersOptions{Unsupported: true})
	e.tagged = true
	_, r2 := e.twoRecords()
	v, err := e.d.Record(context.Background(), "prod", "payments-prod", r2)
	if err != nil || v.Record != r2 || v.Entry.Operation != "ship" || !v.Verified {
		t.Fatalf("record = %+v %v", v, err)
	}
}

// TestRecordShortID: the short id a text history prints names the record.
func TestRecordShortID(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	_, r2 := e.twoRecords()
	if v, err := e.d.Record(context.Background(), "prod", "payments-prod", r2[:19]); err != nil || v.Record != r2 {
		t.Fatalf("the short id names the record: %+v %v", v, err)
	}
	if _, err := e.d.Record(context.Background(), "prod", "payments-prod", r2[:12]); err == nil || !strings.Contains(err.Error(), "no record with id or prefix") {
		t.Fatalf("a prefix shorter than a history prints is no id: %v", err)
	}
}

// TestRecordViewOnlyFromStream: a record the recorder wrote that does not
// verify is never shown as a record; the error points at history.
func TestRecordViewOnlyFromStream(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t, opFixture("live", shipSpec(dlB), map[string]any{"phase": "Concluded", "seq": int64(3),
		"record": map[string]any{"digest": "sha256:unverified", "seq": int64(3)}}))
	_, r2 := e.twoRecords()
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	st := delivery.Statement{Type: delivery.StatementType, PredicateType: delivery.PredicateOperation, Predicate: move(3, r2, "live", dlA, dlB)}
	b, _, _ := delivery.SignRecord(context.Background(), edSigner(other), st)
	art := ocireferrer.Build(delivery.BundleMediaType, delivery.BundleMediaType, b, &e.anchor,
		map[string]string{deliveryrecord.AnnPredicateType: delivery.PredicateOperation})
	if err := ocireferrer.Push(context.Background(), e.repo("delivery/streams"), art); err != nil {
		t.Fatal(err)
	}
	_, err := e.d.Record(context.Background(), "prod", "payments-prod", "sha256:unverified")
	if err == nil || !strings.Contains(err.Error(), "no record with id or prefix sha256:unverified is in the stream of prod/payments-prod") ||
		!strings.Contains(err.Error(), "listed as unverifiedRecord") || !strings.Contains(err.Error(), "records of the stream that could not be read or verified: 1") {
		t.Fatalf("record only named by an Operation: %v", err)
	}
}

func TestRecordAt(t *testing.T) {
	t.Parallel()
	rs := []delivery.StoredRecord{{ID: "sha256:abcdef0123456789"}, {ID: "sha256:abcdef012345aaaa"}, {ID: "sha256:ffff"}}
	if i, err := recordAt(rs, "sha256:ffff", "prod/pay"); i != 2 || err != nil {
		t.Fatalf("an exact id: %d %v", i, err)
	}
	if i, err := recordAt(rs, "sha256:abcdef012345", "prod/pay"); i != -1 || err == nil || !strings.Contains(err.Error(), "is the start of 2 record ids in the stream of prod/pay") {
		t.Fatalf("an ambiguous prefix: %d %v", i, err)
	}
	if i, err := recordAt(rs, "sha256:abcdef0123456", "prod/pay"); i != 0 || err != nil {
		t.Fatalf("a unique prefix: %d %v", i, err)
	}
	if i, err := recordAt(rs, "sha256:abc", "prod/pay"); i != -1 || err == nil || !strings.Contains(err.Error(), "no record with id or prefix sha256:abc") {
		t.Fatalf("too short a prefix: %d %v", i, err)
	}
}

func TestRecordNoAnchor(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "alice", nil, nil)
	_, err := d.Record(context.Background(), "prod", "payments-prod", "sha256:r")
	if err == nil || err.Error() != "Stage prod/payments-prod has no records: the recorder has not written its stream anchor" {
		t.Fatalf("record with no anchor: %v", err)
	}
}

// paymentsKey is the derived revision key of dlA's contract.
func paymentsKey() string {
	var st delivery.StageObject
	st.Spec.Service.Name = "payments"
	return string(delivery.RevisionKeyOf(st, delivery.Described{Contract: "oci://reg/pactos/payments@" + dlC, Service: "payments"}))
}

func failOperations(c *dynamicfake.FakeDynamicClient) {
	c.PrependReactor("list", "operations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("operations down")
	})
}

func TestHistoryFillsRevisions(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	ctx := context.Background()
	want := paymentsKey()
	h, err := e.d.HistoryWithRevisions(ctx, "prod", "payments-prod")
	if err != nil || want == "" || h.Revisions[dlA] != want || len(h.Entries) != 2 {
		t.Fatalf("history = %+v, %v; want %s for %s", h, err, want, dlA)
	}
	// dlC's artifact names no contract: no key, never a guess.
	if k, ok := h.Revisions[dlC]; ok {
		t.Fatalf("an artifact with no contract got key %q", k)
	}
	hs, err := e.d.HistoryAll(ctx, "prod", delivery.ServiceRef{})
	if err != nil || hs.Revisions[dlA] != want {
		t.Fatalf("walk revisions = %v, %v", hs.Revisions, err)
	}
	if _, err := e.d.HistoryWithRevisions(ctx, "prod", "nope"); err == nil {
		t.Fatal("a missing Stage has no history")
	}
	failOperations(e.c)
	if _, err := e.d.HistoryWithRevisions(ctx, "prod", "payments-prod"); err == nil {
		t.Fatal("unreadable operations fail the history")
	}
}

// TestHistoryAllRevisionsMismatchedService: a digest any walked Stage of
// another service names gets no key.
func TestHistoryAllRevisionsMismatchedService(t *testing.T) {
	t.Parallel()
	orders := obj("delivery.pacto.trianalab.io/v1", "Stage", "prod", "orders-prod", map[string]any{
		"spec":   map[string]any{"service": map[string]any{"name": "orders"}, "environment": "prod", "applyRef": map[string]any{"name": "payments"}},
		"status": map[string]any{"pointer": dlA},
	})
	e := newRecordEnv(t, orders)
	hs, err := e.d.HistoryAll(context.Background(), "prod", delivery.ServiceRef{})
	if err != nil || len(hs.Histories) != 2 {
		t.Fatalf("walk = %+v, %v", hs, err)
	}
	if k, ok := hs.Revisions[dlA]; ok {
		t.Fatalf("a digest an orders Stage runs got the payments key %q", k)
	}
}

func TestBlameRevision(t *testing.T) {
	t.Parallel()
	e := newRecordEnv(t)
	e.twoRecords()
	ctx := context.Background()
	b, err := e.d.BlameWithRevision(ctx, "prod", "payments-prod", "")
	if err != nil || b.Digest != dlA || b.Revision != paymentsKey() {
		t.Fatalf("blame = %+v, %v", b, err)
	}
	if _, err := e.d.BlameWithRevision(ctx, "prod", "nope", ""); err == nil {
		t.Fatal("a missing Stage has no blame")
	}
	failOperations(e.c)
	if _, err := e.d.BlameWithRevision(ctx, "prod", "payments-prod", ""); err == nil {
		t.Fatal("unreadable operations fail the blame")
	}
}

// writeOnceStage is a Stage whose stream is written as write-once tags on a
// registry without the Referrers API, holding twoRecords, the second of which
// moved the Stage to dlA. The apply repository is unreachable, so a subject
// listing would fail.
func writeOnceStage(t *testing.T) (*recordEnv, *delivery.StageObject) {
	t.Helper()
	e := newRecordEnvOn(t, testutil.ReferrersOptions{Unsupported: true})
	e.tagged = true
	_, r2 := e.twoRecords()
	e.setStream(map[string]any{"stream": map[string]any{"id": recStream, "seq": int64(2), "recordedSeq": int64(2), "head": r2,
		"anchor": deliveryrecord.AnchorRef(e.host+"/delivery/streams", recStream), "registryMode": string(capabilities.ReferrersWriteOnceTags)}})
	stage, err := e.d.Stage(context.Background(), "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	return e, stage
}

// TestPrecedentWriteOnceTagsReadsOwnStream: a write-once-tags Stage reads its
// own stream, never the subject listing its registry cannot serve.
func TestPrecedentWriteOnceTagsReadsOwnStream(t *testing.T) {
	t.Parallel()
	e, stage := writeOnceStage(t)
	p := e.d.precedent(context.Background(), stage, dlA)
	if p == nil || len(p.Entries) != 1 || p.Entries[0].Stream != recStream || p.Entries[0].Seq != 2 || p.Completeness != "partial" ||
		p.Note != "the registry serves no Referrers API, so only this Stage's records were read" {
		t.Fatalf("precedent = %+v", p)
	}
	e.srv.Close()
	e.d.Streams = nil
	if p := e.d.precedent(context.Background(), stage, dlA); p.Completeness != "partial" || !strings.Contains(p.Note, "could not be read") {
		t.Fatalf("precedent with the registry down = %+v", p)
	}
}

// TestPrecedentWriteOnceTagsNeverComplete: trust set, every record verified
// and nothing unreadable still leaves a write-once-tags precedent partial.
func TestPrecedentWriteOnceTagsNeverComplete(t *testing.T) {
	t.Parallel()
	e, stage := writeOnceStage(t)
	if e.d.Trust == nil {
		t.Fatal("the env sets a trust config")
	}
	if p := e.d.precedent(context.Background(), stage, dlA); p.Completeness != "partial" {
		t.Fatalf("a write-once-tags precedent is never complete: %+v", p)
	}
}

// TestPrecedentWriteOnceTagsSaysWhatWasNotVerified: without a trust config,
// or with one that verifies no record, the write-once-tags note says so next
// to the Referrers limit.
func TestPrecedentWriteOnceTagsSaysWhatWasNotVerified(t *testing.T) {
	t.Parallel()
	e, stage := writeOnceStage(t)
	e.d.Trust = nil
	if p := e.d.precedent(context.Background(), stage, dlA); p.Note != "the registry serves no Referrers API, so only this Stage's records were read; no trust config was given, so no signature was checked" {
		t.Fatalf("precedent without trust = %+v", p)
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(other)
	e.d.Trust = &delivery.TrustConfig{Keys: []delivery.TrustedKey{{PublicKey: pemKey, Streams: []string{"*"}}}}
	e.d.Streams = nil
	if p := e.d.precedent(context.Background(), stage, dlA); p.Completeness != "partial" || !strings.Contains(p.Note, "; some records of this Stage could not be verified: ") {
		t.Fatalf("precedent with an untrusted signer = %+v", p)
	}
}

// TestPrecedentNativeNote: a native precedent says it read the Stages that
// attach records to the version.
func TestPrecedentNativeNote(t *testing.T) {
	t.Parallel()
	e, to := precedentEnv(t)
	plan, _, err := e.d.Plan(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", To: to})
	if err != nil {
		t.Fatal(err)
	}
	if p := plan.Precedent; p.Completeness != "complete" || !strings.HasSuffix(p.Note, "on any Stage that attaches records to this version") {
		t.Fatalf("precedent = %+v", p)
	}
}
