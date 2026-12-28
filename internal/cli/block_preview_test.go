package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlockPreview: --plan runs each reviewed edit again with the preview's
// environment added and publishes it under one change set; --discard ends a
// preview; neither or both flags, a plan file with no intent, unreadable
// --values, a block it cannot run, an offering no fleet holds and a caller
// that cannot be built publish nothing.
func TestBlockPreview(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	edit := writeFile(t, "edit.json", `{"kind":"service","name":"invoices","change":{"Kind":"service","Name":"invoices","Edit":{"Set":{"summary":"s"}}},"intentDigest":"sha256:i"}`)
	oci := []string{"--offering", "oci://r/vcluster@sha256:ab", "--compatibility", "^2.0.0"}
	previewPublishes(t, w, edit, oci)
	out, _, err := w.run(t, "preview", "--discard", "oci://r/acme/invoices:1.0.0-preview.ab@sha256:d")
	if err != nil || !strings.HasPrefix(out, "change set cs-") || w.published.Edit.Set["remove_environments"] == nil {
		t.Fatalf("%v %s", err, out)
	}
	out, _, err = w.run(t, "preview", "--extend", "oci://r/acme/invoices:1.0.0-preview.ab@sha256:d", "--ttl", "2h")
	if err != nil || !strings.Contains(out, "preview until ") || !block.PreviewExtends(w.published) {
		t.Fatalf("extend: %v %s", err, out)
	}
	previewRefuses(t, w, edit, oci)
	// A checkout's plan is refused with its reason, before the offering is read (cold test r13 B3).
	checkout := writeFile(t, "checkout.json", `{"kind":"service","name":"pay","change":{"Kind":"service","Name":"./pay","Edit":{"Set":{"summary":"s"}}},"intentDigest":"sha256:i"}`)
	if _, _, err := w.run(t, "preview", "--plan", checkout, "--offering", "nowhere"); !isCode(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "is a checkout") {
		t.Fatal(err)
	}
}

// previewPublishes: --plan publishes the reviewed edit under the change set
// named, on the offering and values given, in json and in text.
func previewPublishes(t *testing.T, w *blockWorld, edit string, oci []string) {
	t.Helper()
	out, errOut, err := w.run(t, append([]string{"preview", "--plan", edit, "--values", `{"target":"in-cluster"}`, "--ttl", "1h", "--change-set", "canvas-1", "-o", "json"}, oci...)...)
	var pv block.Preview
	if err != nil || json.Unmarshal([]byte(out), &pv) != nil || pv.ChangeSet != "canvas-1" || pv.Environment != "preview-"+w.published.Preview ||
		len(pv.Steps) != 1 || pv.Steps[0].Status != block.StepPublished || w.approval.ChangeSet != "canvas-1" || !strings.Contains(errOut, `"changeSet":"canvas-1"`) {
		t.Fatalf("%v %s %s", err, out, errOut)
	}
	entry := w.published.Edit.Set["add_environments"].([]any)[0].(map[string]any)
	if o := entry["offering"].(map[string]any); o["ref"] != "oci://r/vcluster@sha256:ab" || o["values"].(map[string]any)["target"] != "in-cluster" {
		t.Fatalf("%+v", entry)
	}
	previewPublishesDraftAndText(t, w, edit, oci)
}

// previewPublishesDraftAndText: --draft --on-behalf-of names the person and
// text output names the change set with no raw audit line.
func previewPublishesDraftAndText(t *testing.T, w *blockWorld, edit string, oci []string) {
	t.Helper()
	// --on-behalf-of names the person a --draft preview is written for, as publish --draft takes it (cold test r16 M15)
	if _, _, err := w.run(t, append([]string{"preview", "--plan", edit, "--draft", "--on-behalf-of", "alice"}, oci...)...); err != nil || w.approval.OnBehalfOf != "alice" || !w.approval.Agent {
		t.Fatalf("--on-behalf-of: %v %+v", err, w.approval)
	}
	// text output names the change set itself and carries no raw AUDIT JSON line (cold test r16 M18)
	if out, errOut, err := w.run(t, append([]string{"preview", "--plan", edit}, oci...)...); err != nil || !strings.Contains(out, "0 published service/invoices oci://") ||
		!strings.Contains(out, "read it with: pacto fleet get --environment preview-") || strings.Contains(errOut, "AUDIT") {
		t.Fatalf("%v %s", err, out)
	}
}

// previewRefuses: a failed step, neither or both flags, a plan file with no
// intent, unreadable --values, a block it cannot run, an offering no fleet
// holds and a caller that cannot be built fail the command.
func previewRefuses(t *testing.T, w *blockWorld, edit string, oci []string) {
	t.Helper()
	if out, _, err := w.run(t, append([]string{"preview", "--plan", edit, "--change-set", "a b"}, oci...)...); err == nil || !strings.Contains(out, "0 failed service/invoices") {
		t.Fatalf("a failed step: %v %s", err, out)
	}
	noIntent := writeFile(t, "none.json", `{"kind":"service","name":"x","change":{"Kind":"service","Name":"x"}}`)
	ladder := writeFile(t, "ladder.json", `{"kind":"ladder","name":"web","change":{"Kind":"ladder","Name":"web"},"intentDigest":"sha256:i"}`)
	for _, args := range [][]string{{}, {"--plan", edit, "--discard", "oci://x:1.0.0-preview.ab@sha256:d"}, {"--plan", noIntent}, {"--plan", "/nonexistent.json"},
		append([]string{"--plan", edit, "--values", "["}, oci...), append([]string{"--plan", ladder}, oci...), {"--discard", "oci://r/acme/invoices:1.0.0@sha256:d"},
		{"--extend", "oci://r/acme/invoices:1.0.0-preview.ab@sha256:d", "--ttl", "1m"}, append([]string{"--plan", edit, "--ttl", "1m"}, oci...), {"--discard", "oci://x:1.0.0-preview.ab@sha256:d", "--extend", "oci://x:1.0.0-preview.ab@sha256:d"}} {
		if _, _, err := w.run(t, append([]string{"preview"}, args...)...); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, _, err := w.run(t, "preview", "--plan", edit); !isCode(err, refusal.NoRegistry) {
		t.Errorf("an offering read from no registry: %v", err)
	}
	for _, args := range [][]string{{"--plan", edit}, {"--discard", "oci://r/acme/invoices:1.0.0-preview.ab@sha256:d"}} {
		if _, _, err := w.run(t, append([]string{"preview", "--trust-file", "/nonexistent.yaml"}, args...)...); err == nil {
			t.Errorf("%v: a caller that cannot be built", args)
		}
	}
}

// TestBlockFlowGuide: pacto block plan --help and pacto block preview --help
// carry the same plain guidance (cold test C11): the three ways to get a
// temporary environment, the name and registry a plan takes and the chain
// from a plan to a running change.
func TestBlockFlowGuide(t *testing.T) {
	for _, c := range []string{"plan", "preview"} {
		cmd, _, err := newBlockCommand(nil, viper.New(), defaultDeps()).Find([]string{c})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"three ways to get one", "pacto block test --sandbox", "Name and registry", block.ChangeChain, "pacto delivery approve", "vcluster-small"} {
			if !strings.Contains(cmd.Long, want) {
				t.Errorf("block %s --help lacks %q", c, want)
			}
		}
	}
}

// TestBlockPreviewDraftHeldForAPerson: a --draft preview of a plan only a
// person publishes writes no step: the step is held before any write, the
// reviewed plan waits as a pending preview draft and the next step is the
// person's accept command, as pacto_block_publish holds a preview (unified
// audit R9-14); with no draft kept it fails naming the plan files.
func TestBlockPreviewDraftHeldForAPerson(t *testing.T) {
	noKube(t)
	t.Setenv("PACTO_AGENT", "")
	reg, s := draftsRegistry(t, nil)
	w := &blockWorld{needsPerson: true}
	edit := writeFile(t, "edit.json", `{"kind":"service","name":"invoices","change":{"Kind":"service","Name":"invoices","Edit":{"Set":{"summary":"s"}}},"intentDigest":"sha256:i"}`)
	args := []string{"preview", "--plan", edit, "--draft", "--offering", "oci://r/vcluster@sha256:ab", "--compatibility", "^2.0.0", "--registry", reg}
	out, _, err := w.run(t, args...)
	ds, lerr := s.List(t.Context())
	expect(t, err == nil && lerr == nil && len(ds) == 1 && ds[0].Preview != "" && w.published.Name == "", "a held preview step was written: %v %v %+v %+v", err, lerr, ds, w.published)
	expect(t, strings.HasPrefix(out, "held for a person: nothing is published") && strings.Contains(out, blockdraft.AcceptCommand(reg, ds[0])), "%q", out)
	down := true
	reg, _ = draftsRegistry(t, &down)
	out, _, err = w.run(t, append(args[:len(args)-1], reg)...)
	expect(t, isCode(err, refusal.BindingNeedsPerson) && strings.Contains(out, "pacto block preview with the same --plan files"), "%v %q", err, out)
}
