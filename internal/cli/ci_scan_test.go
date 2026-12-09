package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
)

// TestCIScanCommand: pacto ci scan walks the root and says, as text or JSON,
// that a service with nothing published has no version to rescan; a
// non-positive --max-scan-age and a missing root are refused.
func TestCIScanCommand(t *testing.T) {
	e := newCIEnv(t)
	e.write(t, map[string]string{"pacto.yaml": `pactoVersion: "2.6"
service: {name: payments, version: 1.0.0}
publish:
  bundle: oci://` + e.host + `/pacto/payments
  artifacts:
    - {name: api, type: image, ref: "oci://` + e.host + `/payments"}
`})
	out, _, err := runRoot(t, defaultDeps(), nil, "ci", "scan", e.root)
	if err != nil || out != "payments (.) \n  note: no version published to "+e.host+"/pacto/payments\n" {
		t.Fatalf("text: %v %q", err, out)
	}
	out, _, err = runRoot(t, defaultDeps(), nil, "ci", "scan", e.root, "--output-format", "json", "--max-scan-age", "1h")
	var res app.CIScanResult
	if err != nil || json.Unmarshal([]byte(out), &res) != nil || len(res.Services) != 1 || res.Services[0].Service != "payments" {
		t.Fatalf("json: %v %s", err, out)
	}
	if _, _, err := runRoot(t, defaultDeps(), nil, "ci", "scan", e.root, "--max-scan-age", "0s"); err == nil || !strings.Contains(err.Error(), "must be positive") {
		t.Fatalf("max-scan-age: %v", err)
	}
	if _, _, err := runRoot(t, defaultDeps(), nil, "ci", "scan", e.root+"/missing"); err == nil {
		t.Fatal("missing root")
	}
}

// TestPrintCIScan lists every note, version, action and service note, and
// says when nothing was found.
func TestPrintCIScan(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	printCIScan(cmd, &app.CIScanResult{Notes: []string{"unreadable, skipped: x"}})
	printCIScan(cmd, &app.CIScanResult{Services: []app.CIScanService{{Service: "payments", Dir: "svc", Versions: []string{"1.0.0", "0.9.0"},
		Actions: []string{"attached the scan r@d"}, Notes: []string{"fresh"}}}})
	want := "note: unreadable, skipped: x\nno published service found\npayments (svc) 1.0.0, 0.9.0\n  attached the scan r@d\n  note: fresh\n"
	if buf.String() != want {
		t.Fatalf("got:\n%s", buf.String())
	}
}
