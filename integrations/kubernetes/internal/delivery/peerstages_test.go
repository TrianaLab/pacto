/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// Without a targets repository no cluster joins, so no peer is read.
func TestPeerStagesOffWithoutTargets(t *testing.T) {
	if PeerStages(PeerOptions{}, nil) != nil {
		t.Fatal("no repository reads no peers")
	}
}

// A member's peers are its hub's members and the hub itself with no
// recorder key; an unread hub snapshot or member list is an error.
func TestPeersApprovedAddsTheUntrustedHub(t *testing.T) {
	at := time.Now()
	p := &Peers{Now: func() time.Time { return at }, viewAt: at, view: peerView{
		members: []delivery.ClusterJoinState{{UID: "m-2"}},
		hub:     delivery.JoinCandidate{UID: "hub", Join: &delivery.SnapshotJoin{Name: "h", Streams: []delivery.JoinStream{{Stream: "hub/prod/payments"}}}}}}
	got, err := p.approved(context.Background())
	if err != nil || len(got) != 2 || got[1].UID != "hub" || got[1].RecorderKey != nil || len(got[1].Streams) != 1 {
		t.Fatalf("got %+v %v", got, err)
	}
	p.view.hub.Err = "its snapshot could not be used"
	if _, err := p.approved(context.Background()); err == nil {
		t.Fatal("an unread hub is unknown")
	}
	p.view.why = "no hub approved this cluster's own key"
	if _, err := p.approved(context.Background()); err == nil {
		t.Fatal("unread members are unknown")
	}
}

// A hub's peers are the members its join list approved; a list read only
// partly is an error, and a hub that accepts no signed approval has none.
func TestPeerReaderApproved(t *testing.T) {
	at := time.Now()
	p := &peerReader{o: PeerOptions{Now: func() time.Time { return at }}}
	if got, err := p.approved(t.Context()); err != nil || got != nil {
		t.Fatalf("no signers: %+v %v", got, err)
	}
	p.o.Policy.Signers = []delivery.PersonSigner{{}}
	p.until = at.Add(time.Hour)
	p.list = delivery.ClusterJoinList{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{{Message: "m-3 unread"}}}
	if _, err := p.approved(t.Context()); err == nil || !strings.Contains(err.Error(), "m-3 unread") {
		t.Fatalf("partial: %v", err)
	}
	p.list = delivery.ClusterJoinList{Completeness: fleet.CompletenessComplete,
		Clusters: []delivery.ClusterJoinState{{UID: "m-1", State: delivery.JoinApproved}, {UID: "m-2"}}}
	if got, err := p.approved(t.Context()); err != nil || len(got) != 1 || got[0].UID != "m-1" {
		t.Fatalf("complete: %+v %v", got, err)
	}
}

// The reader PeerStages returns reads the peers it is given: a member's
// unread peers are an error, a hub with no signed approval reads none, and
// planSources asks it only when it is set.
func TestPeerStagesReadsThePeers(t *testing.T) {
	at := time.Now()
	svc := delivery.ServiceRef{Name: "payments"}
	unread := &Peers{Now: func() time.Time { return at }, viewAt: at, view: peerView{why: "no hub approved this cluster's own key"}}
	if _, err := PeerStages(PeerOptions{Repository: "reg/pacto-targets", Member: true}, unread)(t.Context(), svc, "prod"); err == nil {
		t.Fatal("unread peers read as none")
	}
	read := PeerStages(PeerOptions{Repository: "reg/pacto-targets", Now: func() time.Time { return at }}, nil)
	if got, err := read(t.Context(), svc, "prod"); err != nil || got != nil {
		t.Fatalf("hub with no signers: %+v %v", got, err)
	}
	// A peer's stream is opened in its streams repository; one nothing
	// answers is an error, never an empty answer.
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(pub)
	peer := &Peers{Now: func() time.Time { return at }, viewAt: at, view: peerView{members: []delivery.ClusterJoinState{{
		UID: "m-2", RecorderKey: &delivery.TrustedKey{PublicKey: pemKey}, StreamsRepository: "127.0.0.1:1/streams",
		Streams: []delivery.JoinStream{{Stream: "m-2/prod/payments", Service: svc, Environment: "prod"}}}}}}
	if _, err := PeerStages(PeerOptions{Repository: "reg/pacto-targets", Member: true}, peer)(t.Context(), svc, "prod"); err == nil ||
		!strings.Contains(err.Error(), "m-2/prod/payments") {
		t.Fatalf("an unreachable peer stream: %v", err)
	}
	stage := delivery.StageObject{Spec: delivery.StageSpec{Service: svc, Environment: "prod"}}
	if got, err := (planSources{c: Cluster{PeerStages: read}}).PeerStages(t.Context(), stage); err != nil || got != nil {
		t.Fatalf("plan: %+v %v", got, err)
	}
	if got, err := (planSources{}).PeerStages(t.Context(), stage); err != nil || got != nil {
		t.Fatalf("no reader: %+v %v", got, err)
	}
}
