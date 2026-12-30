package cli

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
)

// onUsage runs check on what pacto sandbox prints while its registry
// still serves, then stops it.
type onUsage struct {
	check  func(string)
	cancel context.CancelFunc
}

func (h onUsage) Write(p []byte) (int, error) {
	defer h.cancel()
	h.check(string(p))
	return len(p), nil
}

// TestSandboxServesTheShippedStarter (product review #706, plan W7a.10):
// pacto sandbox, with no Pacto checkout, seeds a registry from the starter
// catalog this binary embeds and lists its offerings through the command
// it prints.
func TestSandboxServesTheShippedStarter(t *testing.T) {
	t.Setenv("PACTO_INSECURE_REGISTRIES", "") // the seed sets both for its anonymous plain-HTTP registry
	t.Setenv("DOCKER_CONFIG", "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	checked := false
	check := func(usage string) {
		checked = true
		m := regexp.MustCompile(`pacto block list --registry (\S+) --kind offering`).FindStringSubmatch(usage)
		if m == nil || !strings.HasPrefix(usage, "Ready: ") {
			t.Errorf("pacto sandbox printed:\n%s", usage)
			return
		}
		var out bytes.Buffer
		if err := InProcess(ctx, &out, "block", "list", "--registry", m[1], "--kind", "offering"); err != nil || !strings.Contains(out.String(), "\tpostgresql\t") {
			t.Errorf("the sandbox lists no starter offering: %v\n%s", err, out.String())
		}
	}
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "dev"})
	root.SetOut(onUsage{check, cancel})
	if err := Execute(ctx, root, []string{"sandbox", "--addr", "127.0.0.1:0", "--keys", t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if !checked {
		t.Fatal("pacto sandbox printed no usage")
	}
}
