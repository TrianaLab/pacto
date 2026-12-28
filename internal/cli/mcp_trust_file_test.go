package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestMCPTrustFileJudgesLikeTheCLI: pacto mcp --trust-file gives every
// stdio plan the trust pacto block plan --trust-file judges with, so an
// offering plan the CLI clears is not held over MCP for want of the trust
// list (unified audit W25); over HTTP it is refused.
func TestMCPTrustFileJudgesLikeTheCLI(t *testing.T) {
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	trust := filepath.Join(t.TempDir(), "blocks.yaml")
	if err := os.WriteFile(trust, []byte("publishers: [{identity: pub@acme.com, issuer: https://accounts.example.com}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want, err := trustFacts(trust)
	if err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	if err := cmd.Flags().Set("trust-file", trust); err != nil {
		t.Fatal(err)
	}
	c := block.Change{Kind: block.KindOffering, Registry: "reg.example", Name: "pg"}
	ctx, err := mcpBlocks(cmd, svc, defaultDeps(), nil).Caller(t.Context(), c, block.Approval{})
	if got := app.BlockCallerOf(ctx).Facts; err != nil || !got.Read || got.Trust == nil || len(got.Trust.Publishers) != len(want.Trust.Publishers) {
		t.Fatalf("facts = %+v %v", got, err)
	}
	over := newMCPCommand(svc, "v", defaultDeps())
	over.SetArgs([]string{"--trust-file", trust, "-t", "http"})
	over.SetOut(io.Discard)
	over.SetErr(io.Discard)
	if err := over.Execute(); !errors.Is(err, errTrustFileOverHTTP) {
		t.Fatalf("--trust-file over HTTP: %v", err)
	}
}
