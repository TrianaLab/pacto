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

// TestRemoteCallerIsNotTheLocalAuthor (sec-c SEC-C3-AGENT-02): a token or
// reviewed caller of the shared /mcp is never the local caller, so it does
// not withdraw a draft pacto block publish --draft or a stdio server wrote
// (author "local" or a PACTO_AGENT name), nor a draft of the same name
// another source wrote; its own draft it withdraws.
func TestRemoteCallerIsNotTheLocalAuthor(t *testing.T) {
	local := blockdraft.Draft{ID: "1", Author: LocalAuthor(""), AuthorSource: IdentityLocal}
	named := blockdraft.Draft{ID: "2", Author: LocalAuthor("ci-bot"), AuthorSource: IdentityLocal}
	for _, w := range []WriteIdentity{MCPWriteIdentity("mallory", IdentityToken), MCPWriteIdentity("mallory", IdentityReviewed),
		MCPWriteIdentity("local", IdentityToken), MCPWriteIdentity("ci-bot", IdentityToken)} {
		for _, d := range []blockdraft.Draft{local, named} {
			if r, ok := refusal.As(w.MayWithdraw(d)); !ok || r.Code != refusal.NotAllowed {
				t.Errorf("%+v withdrew %s's local draft: %v", w, d.Author, w.MayWithdraw(d))
			}
		}
	}
	own := blockdraft.Draft{ID: "3", Author: "mallory", AuthorSource: IdentityToken}
	if err := MCPWriteIdentity("mallory", IdentityToken).MayWithdraw(own); err != nil {
		t.Fatalf("a token caller withdraws its own draft: %v", err)
	}
	// The CLI, run on the machine that wrote its --draft, is that local
	// caller whatever the cluster says.
	if err := CLIWriteIdentity("bot", true, nil, "").MayWithdraw(local); err != nil {
		t.Fatalf("the CLI withdraws its own --draft: %v", err)
	}
}
