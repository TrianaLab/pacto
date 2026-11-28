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
// template. A messageExpression passes CEL in the detail and quotes the
// rendered text as one CEL string.
func TestAdmissionMessagesUseCatalog(t *testing.T) {
	const dir = "integrations/kubernetes/charts/pacto-operator/templates/delivery/"
	pinned := strings.Fields(readRepoFile(t, "pkg", "refusal", "testdata", "codes.txt"))
	include := regexp.MustCompile(`^\s*message: \{\{ include "pacto-operator\.refusal\.([A-Za-z_]+)" "[^"]+" \| quote \}\}$`)
	includeCEL := regexp.MustCompile(`^\s*messageExpression: \{\{ include "pacto-operator\.refusal\.([A-Za-z_]+)" "[^"]+" \| printf "'%s'" \| quote \}\}$`)
	cited := map[string]bool{}
	for _, file := range []string{"admission.yaml", "namespace-guard.yaml"} {
		for i, line := range strings.Split(readRepoFile(t, dir+file), "\n") {
			if !strings.Contains(line, "message:") && !strings.Contains(line, "messageExpression:") {
				continue
			}
			m := include.FindStringSubmatch(line)
			if m == nil {
				m = includeCEL.FindStringSubmatch(line)
			}
			if m == nil {
				t.Errorf("%s:%d: a refusing message includes pacto-operator.refusal.<Code>: %s", file, i+1, strings.TrimSpace(line))
				continue
			}
			if !slices.Contains(pinned, m[1]) {
				t.Errorf("%s:%d: %s is not in pkg/refusal/testdata/codes.txt", file, i+1, m[1])
			}
			cited[m[1]] = true
		}
	}
	if !cited["NamespaceNotOwned"] {
		t.Error("namespace-guard.yaml no longer renders NamespaceNotOwned from the catalog")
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
