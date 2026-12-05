package cli

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
)

// TestMemberDeleteReadsTheHub: a cluster member's delete reads the hub's
// members through the ambient cluster, as a producer does, so the plan
// names the environments placed on it instead of refusing every delete as
// unread.
func TestMemberDeleteReadsTheHub(t *testing.T) {
	del := block.Change{Kind: block.KindClusterMember, Name: "eu-prod", Action: block.ActionDelete}
	if clusterNeed(del, app.DeclareRequest{}) == "" {
		t.Fatal("a member delete reads no cluster")
	}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	if producerJoins(del, dyn, "zot/acme") == nil {
		t.Fatal("a member delete reads no hub members")
	}
	if producerJoins(block.Change{Kind: block.KindOffering}, dyn, "zot/acme") != nil {
		t.Fatal("an offering change reads the hub's members")
	}
}
