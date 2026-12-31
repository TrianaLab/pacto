package cli

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlockTestSetPlansTheChange (R14-34): pacto block test of a change named with --set tests the plan pacto block plan
// answers for the same arguments, through the one resolver; a --set it cannot read, a caller it cannot build and a change
// the kernel refuses each stop it with their own error.
func TestBlockTestSetPlansTheChange(t *testing.T) {
	noKube(t)
	w := &blockWorld{}
	// the report is the plan's, its verdict included (a ladder named web declares no version here, so it fails)
	if out, _, _ := w.run(t, "test", "ladder/web", "--set", "environments.dev.offerings=[]", "-o", "json"); !strings.Contains(out, `"verdict"`) {
		t.Fatalf("a --set change was not tested as its plan: %s", out)
	}
	for args, want := range map[string]string{
		"ladder/web|--set|nokey": "is no <path>=<value>",
		"ladder/web|--set|environments.dev.offerings=[]|--trust-file|/nonexistent.yaml": "--trust-file",
		"ladder/web|--set|nope.field=1": "A ladder change sets only",
	} {
		if _, _, err := w.run(t, append([]string{"test"}, strings.Split(args, "|")...)...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", args, err, want)
		}
	}
}

// TestBlockGetRefusesAnOutputItsDetailDoesNotPrint (R14-30): yaml is for --detail schema and install only.
func TestBlockGetRefusesAnOutputItsDetailDoesNotPrint(t *testing.T) {
	w := &blockWorld{}
	_, _, err := w.run(t, "get", fakeRef, "-o", "yaml")
	if !isCode(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "yaml is for --detail") {
		t.Fatalf("block get -o yaml of a block: %v", err)
	}
}

// TestReadValuesInlineJSON (R14-30): --values takes one inline JSON object as the help says, and a missing file is an error.
func TestReadValuesInlineJSON(t *testing.T) {
	var got map[string]any
	if err := readValues(` {"region": "eu-west-1"}`, &got); err != nil || got["region"] != "eu-west-1" {
		t.Fatalf("inline JSON: %v %v", err, got)
	}
	if err := readValues("/nonexistent/values.yaml", &got); err == nil {
		t.Error("a missing file was read")
	}
}
