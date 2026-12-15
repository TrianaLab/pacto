package app

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestWriteRepo: the one repository each publish writes, which a shared
// dashboard scopes its push credential to; none for an operation on the
// hub.
func TestWriteRepo(t *testing.T) {
	accept := &block.Edit{Accept: []block.AcceptRange{}}
	for name, tc := range map[string]struct {
		p    block.Plan
		seen *BlockSeen
		want string
	}{
		"declared":    {block.Plan{Change: block.Change{Kind: block.KindOffering}}, &BlockSeen{DeclarePlan: &DeclarePlan{BundleRepo: "r/acme/pg"}}, "r/acme/pg"},
		"accept oci":  {block.Plan{Change: block.Change{Kind: block.KindService, Name: "oci://r/acme/orders", Edit: accept}}, nil, "r/acme/orders"},
		"accept name": {block.Plan{Change: block.Change{Kind: block.KindService, Name: "orders", Registry: "r/acme", Edit: accept}}, nil, "r/acme/orders"},
		"producer":    {block.Plan{Name: "pg", Change: block.Change{Kind: block.KindProducer, Registry: "r/acme"}}, nil, "r/acme/platform/producers/pg"},
		"ladder":      {block.Plan{Change: block.Change{Kind: block.KindLadder, Registry: "r/acme"}}, nil, "r/acme/pacto-ladder"},
		"gate":        {block.Plan{Change: block.Change{Kind: block.KindPolicy, Registry: "r/acme", Name: "g"}}, nil, "r/acme/pacto-gates"},
		"placement":   {block.Plan{Change: block.Change{Kind: block.KindPlacement, Registry: "r/acme", Name: "p"}}, nil, "r/acme/pacto-placements"},
		"agentaccess": {block.Plan{Change: block.Change{Kind: block.KindAgentAccess, Registry: "r/acme"}}, nil, "r/acme/pacto-agent-access"},
		"settings":    {block.Plan{Change: block.Change{Kind: block.KindSettings, Registry: "r/acme"}}, nil, settingsRepo("r/acme")},
		"environment": {block.Plan{Change: block.Change{Kind: block.KindEnvironmentOffering, Registry: "r/acme"}}, nil, ""},
	} {
		if got := WriteRepo(tc.p, tc.seen); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
