package delivery

import (
	"fmt"
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestFluxOutcomeTable (452-R1, operator-03) pins what the Kustomization and
// HelmRelease appliers read from every Ready x revision x observedGeneration
// cell, since a confirmed failure raises a rollback. The golden lists each
// cell's outcome for both kinds, so a difference between them is visible.
func TestFluxOutcomeTable(t *testing.T) {
	const want, other = dA, dB
	readies := []struct{ status, reason string }{
		{"True", "ReconciliationSucceeded"}, {"False", "ReconciliationFailed"}, {"False", "Progressing"},
		{"False", "ProgressingWithRetry"}, {"False", "DependencyNotReady"}, {"Unknown", "Progressing"}, {"", ""},
	}
	revisions := []struct{ name, done, attempted string }{
		{"done+attempted", want, want}, {"attempted", other, want}, {"done", want, other}, {"neither", other, other},
	}
	rows := map[string]map[string]string{}
	for _, r := range readies {
		for _, rev := range revisions {
			for _, gen := range []int64{2, 1} {
				cell := fmt.Sprintf("ready=%s/%s rev=%s observedGeneration=%d/2", r.status, r.reason, rev.name, gen)
				k := fluxObject(r.status, r.reason, gen)
				_ = unstructured.SetNestedField(k.Object, "main@"+rev.done, "status", "lastAppliedRevision")
				_ = unstructured.SetNestedField(k.Object, "main@"+rev.attempted, "status", "lastAttemptedRevision")
				failed, msg := kustomizationApplied(k, want)
				hr := fluxObject(r.status, r.reason, gen)
				_ = unstructured.SetNestedField(hr.Object, rev.attempted, "status", "lastAttemptedRevisionDigest")
				_ = unstructured.SetNestedSlice(hr.Object, []any{map[string]any{"ociDigest": rev.done}}, "status", "history")
				ok, hrFailed, hrMsg, _ := helmReleaseApplier{hr: hr}.applied(t.Context(), Cluster{}, "", want)
				rows[cell] = map[string]string{
					"kustomization": outcomeOf(msg == "", failed),
					"helmRelease":   outcomeOf(ok, hrFailed),
				}
				if msg != "" && hrMsg == "" {
					t.Errorf("%s: an empty HelmRelease message", cell)
				}
			}
		}
	}
	goldentest.Assert(t, "testdata/flux-outcomes.json", rows)
}

func outcomeOf(ok, failed bool) string {
	switch {
	case failed:
		return "failed"
	case ok:
		return "ok"
	}
	return "not yet"
}

func fluxObject(status, reason string, observed int64) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetName("app")
	u.SetGeneration(2)
	_ = unstructured.SetNestedField(u.Object, observed, "status", "observedGeneration")
	if status != "" {
		_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{
			"type": "Ready", "status": status, "reason": reason, "message": "m", "observedGeneration": observed,
		}}, "status", "conditions")
	}
	return u
}
