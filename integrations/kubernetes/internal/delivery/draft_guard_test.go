/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// The registry watch judges versions only: draft-<n> tags pushed after the
// published 1.0.0, even signed by the rule's signer, get no verdict and never
// become the candidate.
func TestRegistryWatchSkipsDraftTags(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	d := w.push("1.0.0", acmeRepo, w.ci(acmeSubject, acmeRepo))
	drafts := make([]string, 0, 2)
	for _, tag := range []string{"draft-1", "draft-2"} {
		drafts = append(drafts, w.push(tag, acmeRepo, w.ci(acmeSubject, acmeRepo)))
	}
	st := w.reconcile()
	if vs := st.Publisher.Verdicts; len(vs) != 1 || vs[0].Digest != d || vs[0].Version != "1.0.0" {
		t.Fatalf("verdicts = %+v; want 1.0.0 only", vs)
	}
	if st.Candidate != d || slices.ContainsFunc(drafts, func(x string) bool { return slices.Contains(st.Published, x) }) {
		t.Fatalf("candidate %q, published %v; want 1.0.0 and no draft", st.Candidate, st.Published)
	}
}

// A preview's revisions run only in the preview's own environment: on the
// prod Stage the registry watch judges none of them, 1.1.0-preview.ab and
// its discard signed by the rule's signer, and 1.0.0 stays the candidate.
func TestRegistryWatchSkipsPreviews(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	d := w.push("1.0.0", acmeRepo, w.ci(acmeSubject, acmeRepo))
	previews := []string{w.push("1.1.0-preview.ab", acmeRepo, w.ci(acmeSubject, acmeRepo)), w.push("1.1.0-preview.ab.discarded", acmeRepo, w.ci(acmeSubject, acmeRepo))}
	st := w.reconcile()
	if vs := st.Publisher.Verdicts; len(vs) != 1 || vs[0].Digest != d {
		t.Fatalf("verdicts = %+v; want 1.0.0 only", vs)
	}
	if st.Candidate != d || slices.ContainsFunc(previews, func(x string) bool { return slices.Contains(st.Published, x) }) {
		t.Fatalf("candidate %q, published %v; want 1.0.0 and no preview", st.Candidate, st.Published)
	}
}

// A preview's revision Flux verified on the candidate OCIRepository is
// never remembered as published on the prod Stage.
func TestRecordPublishedSkipsPreviews(t *testing.T) {
	s := stageObj("")
	s.Status.Published = nil
	e := newEnv(t, s, ociRepo("payments", "", "", false), verifiedRepo("payments-candidates", "1.1.0-preview.ab@"+dB))
	must(t, e.reconcileStage("payments-prod"))
	if st := e.getStage().Status; slices.Contains(st.Published, dB) || st.Candidate != "" {
		t.Fatalf("published %v candidate %q", st.Published, st.Candidate)
	}
}

// The Stage of a preview's own environment keeps that preview's revision,
// never its discard.
func TestStageVerdictsKeepTheirPreview(t *testing.T) {
	vs := []delivery.PublisherVerdict{{Version: "1.1.0-preview.ab.discarded"}, {Version: "1.1.0-preview.ab"}, {Version: "1.1.0-preview.cd"}, {Version: "1.0.0"}}
	if got := stageVerdicts(vs, "preview-ab"); len(got) != 2 || got[0].Version != "1.1.0-preview.ab" || got[1].Version != "1.0.0" {
		t.Fatalf("%+v", got)
	}
}
