package app

import (
	"errors"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestWithdrawReadsOneRuleOnEverySurface (unified audit R13-35, RC89): for
// every caller (a person the cluster reviewed, an agent it classed, a CLI
// with no cluster, a stdio MCP caller, a token's subject) and every draft
// (the caller's own local draft, another author's), the CLI's identity
// (CLIWriteIdentity) and the MCP's (MCPWriteIdentity) for the same caller
// decide a withdraw the same way, and with no cluster the CLI withdraws
// its own local draft as MCP does (it was refused NotAllowed with kubectl
// auth whoami as its next step).
func TestWithdrawReadsOneRuleOnEverySurface(t *testing.T) {
	noCluster := errors.New("no kubeconfig")
	own := blockdraft.Draft{ID: "1", Author: LocalAuthor(""), AuthorSource: IdentityLocal}
	other := blockdraft.Draft{ID: "2", Author: "someone-else", AuthorSource: IdentityToken}
	for _, tc := range []struct {
		name     string
		cli, mcp WriteIdentity
		own, any bool
	}{
		{"no cluster, stdio", CLIWriteIdentity("", false, noCluster, ""), MCPWriteIdentity("local", IdentityLocal), true, false},
		{"a token's agent", CLIWriteIdentity("bot", true, nil, ""), MCPWriteIdentity("bot", IdentityToken), true, false},
	} {
		for _, d := range []blockdraft.Draft{own, other} {
			c, m := tc.cli.MayWithdraw(d), tc.mcp.MayWithdraw(d)
			if (c == nil) != (m == nil) {
				t.Errorf("%s, draft %s: CLI %v, MCP %v", tc.name, d.ID, c, m)
			}
			if r, ok := refusal.As(c); c != nil && (!ok || r.Code != refusal.NotAllowed) {
				t.Errorf("%s: %v", tc.name, c)
			}
		}
		if (tc.cli.MayWithdraw(own) == nil) != tc.own || (tc.cli.MayWithdraw(other) == nil) != tc.any {
			t.Errorf("%s: own %v any %v", tc.name, tc.cli.MayWithdraw(own), tc.cli.MayWithdraw(other))
		}
	}
	if p := CLIWriteIdentity("dana", false, nil, ""); p.MayWithdraw(other) != nil {
		t.Fatal("a person the cluster reviewed withdraws any draft")
	}
	if a := CLIWriteIdentity("sa", true, nil, ""); a.MayWithdraw(other) == nil || a.MayWithdraw(own) != nil {
		t.Fatal("an agent the cluster classed withdraws only its own")
	}
}
