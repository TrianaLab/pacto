/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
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
