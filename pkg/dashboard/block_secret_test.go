package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// kernelWriter is the ChangeFlow's writer over a real kernel: what the
// dashboard's own writer does once the caller is built.
type kernelWriter struct {
	fakeBlockWriter
	k *block.Kernel
}

func (w *kernelWriter) Plan(r *http.Request, _ *DeclareWorkload, c block.Change) (block.Plan, string, error) {
	p, err := w.k.PlanChange(r.Context(), c)
	return p, "", err
}

// TestChangeFlowRefusesSecret: the dashboard's ChangeFlow plan of a value
// that reads as a credential is refused SecretInBlock, and the answer
// never renders the value (Lane K items 1 and 4).
func TestChangeFlowRefusesSecret(t *testing.T) {
	key := "AKIA" + "Q3EGRTN5" + "UVWXYZ23" // assembled, so no file holds one
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindSettings: settingsEcho{}}})
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: k, BlockWrites: &kernelWriter{k: k}})
	body, _ := json.Marshal(BlockChangeInput{Kind: "settings", Name: "pacto", Values: map[string]any{"backup": map[string]any{"accessKeyId": key}}})
	resp, err := http.Post(base+"/api/block/plan", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(out), string(refusal.SecretInBlock)) || !strings.Contains(string(out), "aws-access-key-id") {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	if strings.Contains(string(out), key) {
		t.Errorf("the ChangeFlow renders the key: %s", out)
	}
}

// settingsEcho drafts a settings change's values as its declarations.
type settingsEcho struct{}

func (settingsEcho) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	data, _ := json.Marshal(c.Edit.Values)
	return block.Plan{Declarations: data, IntentDigest: "sha256:v"}, nil
}

func (settingsEcho) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}
