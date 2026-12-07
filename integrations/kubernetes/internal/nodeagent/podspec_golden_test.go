package nodeagent

import (
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// TestRenderedPodSpecGolden (452-R1, operator-01/09) pins the agent's pod
// template and ServiceAccount, with pull secrets set. Intended differences
// from the restricted workloads: the agent runs as root with hostPID, BPF,
// PERFMON and SYS_PTRACE, a 10 s grace period, and pulls through its
// ServiceAccount's imagePullSecrets.
func TestRenderedPodSpecGolden(t *testing.T) {
	cfg := enabledCfg()
	cfg.ImagePullSecrets = []string{"regcred", "mirror"}
	goldentest.Assert(t, "testdata/agent-pod.json", map[string]any{
		"pod":            daemonSetAC(cfg).Spec.Template,
		"serviceAccount": serviceAccountAC(cfg),
	})
}
