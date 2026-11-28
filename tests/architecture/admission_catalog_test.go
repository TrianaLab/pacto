package architecture

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestAdmissionMessagesUseCatalog: every message the chart's delivery
// admission policies refuse a caller with renders as "<Code>: <detail>.
// Next: <next>", the code in testdata/codes.txt and the next step the
// catalog's. The message goes through a template generated from the
// catalog (cmd/gendocs), so the rendered text is the include plus that
// template.
func TestAdmissionMessagesUseCatalog(t *testing.T) {
	const dir = "integrations/kubernetes/charts/pacto-operator/templates/delivery/"
	pinned := strings.Fields(readRepoFile(t, "pkg", "refusal", "testdata", "codes.txt"))
	include := regexp.MustCompile(`^\s*message: \{\{ include "pacto-operator\.refusal\.([A-Za-z_]+)" "[^"]+" \| quote \}\}$`)
	cited := map[string]bool{}
	for i, line := range strings.Split(readRepoFile(t, dir+"admission.yaml"), "\n") {
		if !strings.Contains(line, "message:") && !strings.Contains(line, "messageExpression:") {
			continue
		}
		m := include.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("admission.yaml:%d: a refusing message includes pacto-operator.refusal.<Code>: %s", i+1, strings.TrimSpace(line))
			continue
		}
		if !slices.Contains(pinned, m[1]) {
			t.Errorf("admission.yaml:%d: %s is not in pkg/refusal/testdata/codes.txt", i+1, m[1])
		}
		cited[m[1]] = true
	}
	tpl := readRepoFile(t, dir+"_refusal-messages.tpl")
	for code := range cited {
		c, _ := refusal.Parse(code)
		e, _ := refusal.Lookup(c)
		want := "{{- define \"pacto-operator.refusal." + code + "\" -}}\n" + code + ": {{ . }}. Next: " + e.Next + "\n{{- end }}"
		if !strings.Contains(tpl, want) {
			t.Errorf("_refusal-messages.tpl: %s does not render the catalog entry; run make gen-cli-docs", code)
		}
	}
}
