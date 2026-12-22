package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlockPublishSet: several --plan publish in dependency order under one
// change set, which each block's audit record names; a step that fails
// fails the command, naming the step to resume from, and --resume-from
// retries from it; a plan file with no intent publishes nothing.
func TestBlockPublishSet(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	svc, _, _ := w.run(t, "plan", "service/stripe", "--start", "external:stripe", "-o", "json")
	ladder, _, _ := w.run(t, "plan", "ladder/web", "--set", "environments.dev.offerings=[]", "-o", "json")
	svcFile, ladderFile := writeFile(t, "svc.json", svc), writeFile(t, "ladder.json", ladder)
	publishSetInOrder(t, w, svcFile, ladderFile)
	stage := writeFile(t, "stage.json", `{"kind":"stage","name":"web-prod","change":{"Kind":"stage","Name":"web-prod"},"intentDigest":"sha256:s"}`)
	out, _, err := w.run(t, "publish", "--plan", stage, "--plan", svcFile, "--change-set", "canvas-2")
	if err == nil || !strings.Contains(err.Error(), "--change-set canvas-2 --resume-from 1") || !strings.Contains(out, "0 published service/stripe oci://") || !strings.Contains(out, "1 failed stage/web-prod") {
		t.Fatalf("%v %s", err, out)
	}
	out, _, err = w.run(t, "publish", "--plan", ladderFile, "--plan", svcFile, "--resume-from", "1")
	if err != nil || !strings.HasPrefix(out, "change set cs-") || !strings.Contains(out, "0 skipped ladder/web") {
		t.Fatalf("%v %s", err, out)
	}
	if out, _, err := w.run(t, "publish", "--plan", ladderFile, "--plan", svcFile, "--trust-file", "/nonexistent.yaml"); err == nil || !strings.Contains(out, "0 failed ladder/web") {
		t.Fatalf("a caller that cannot be built published: %v %s", err, out)
	}
	publishSetRefuses(t, w, svcFile)
	publishSetAudit(t, w)
}

// publishSetAudit: --verbose keeps the audit record as a text line, and text
// output carries no raw audit JSON line (cold test r16 M18).
func publishSetAudit(t *testing.T, w *blockWorld) {
	t.Helper()
	_, errOut, err := w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--change-set", "canvas-3", "--verbose")
	// --verbose keeps the record, as a text line in text output (cold test r16 M18)
	if err != nil || !strings.Contains(errOut, "level=AUDIT") || !strings.Contains(errOut, "changeSet=canvas-3") || !strings.Contains(errOut, "via=cli") {
		t.Fatalf("%v %s", err, errOut)
	}
	// text output carries no raw audit JSON line (cold test r16 M18)
	if _, errOut, err = w.run(t, "publish", "offering/pg", "--start", "inferred:r/x:1", "--intent", "sha256:i", "--change-set", "canvas-4"); err != nil || strings.Contains(errOut, "AUDIT") {
		t.Fatalf("%v %s", err, errOut)
	}
}

// publishSetInOrder: the service and the ladder it needs publish ladder
// first under change set canvas-1, which both audit records name.
func publishSetInOrder(t *testing.T, w *blockWorld, svcFile, ladderFile string) {
	t.Helper()
	out, errOut, err := w.run(t, "publish", "--plan", svcFile, "--plan", ladderFile, "--change-set", "canvas-1", "-o", "json")
	var got struct {
		ChangeSet string              `json:"changeSet"`
		Steps     []block.PublishStep `json:"steps"`
	}
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.ChangeSet != "canvas-1" || len(got.Steps) != 2 || got.Steps[0].Kind != block.KindLadder ||
		got.Steps[1].Status != block.StepPublished || w.approval.ChangeSet != "canvas-1" || strings.Count(errOut, `"changeSet":"canvas-1"`) != 2 {
		t.Fatalf("%v %s %s", err, out, errOut)
	}
}

// publishSetRefuses: a plan file with no intent, an unreadable plan file and
// a --resume-from with no change set publish nothing.
func publishSetRefuses(t *testing.T, w *blockWorld, svcFile string) {
	t.Helper()
	noIntent := writeFile(t, "none.json", `{"kind":"service","name":"x","change":{"Kind":"service","Name":"x"}}`)
	for _, args := range [][]string{{"--plan", svcFile, "--plan", noIntent}, {"--plan", svcFile, "--plan", "/nonexistent.json"}, {"--plan", svcFile, "--resume-from", "1"}} {
		if _, _, err := w.run(t, append([]string{"publish"}, args...)...); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// TestBlockPlanInlineInterfaces: --interface names the interfaces of a
// scratch or external start as <name>:<port>/<protocol>; another start, or
// a value of another form, is ArgumentInvalid.
func TestBlockPlanInlineInterfaces(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	if _, _, err := w.run(t, "plan", "service/checkout", "--start", "scratch", "--interface", "api:8080/http", "--interface", "rpc:9090/grpc"); err != nil ||
		len(w.planned.Start.Scratch.Interfaces) != 2 || w.planned.Start.Scratch.Interfaces[1] != (block.InlineInterface{Name: "rpc", Port: 9090, Protocol: "grpc"}) {
		t.Fatalf("%v %+v", err, w.planned.Start)
	}
	if _, _, err := w.run(t, "plan", "service/stripe", "--start", "external:stripe", "--interface", "api:443/http"); err != nil || len(w.planned.Start.External.Interfaces) != 1 {
		t.Fatalf("%v %+v", err, w.planned.Start)
	}
	for _, args := range [][]string{{"--start", "workload:invoices", "--interface", "api:80/http"}, {"--start", "scratch", "--interface", "api:http"}} {
		if _, _, err := w.run(t, append([]string{"plan", "service/x"}, args...)...); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: %v", args, err)
		}
	}
}
