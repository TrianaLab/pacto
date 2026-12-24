package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exportedValues = `operator:
  secrets:
    pacto-export/keys: [token, short]
dashboard:
  image: x
`

func exportRunner(t *testing.T, files map[string]string, f *fake) (*testRunner, string) {
	t.Helper()
	tr := newTestRunner(t, steps("      - exportSecrets: {chart: '${WORK}/first', supplied: '${WORK}/supplied.yaml'}\n"), f, nil)
	writeFiles(t, filepath.Join(tr.vars.saved["WORK"], "first"), files)
	return tr, tr.vars.saved["WORK"]
}

func secretJSON() string {
	return `{"data":{"token":"` + base64.StdEncoding.EncodeToString([]byte("s3cr3t-value")) + `","short":"` + base64.StdEncoding.EncodeToString([]byte("ab")) + `"}}`
}

func TestExportSecrets(t *testing.T) {
	f := (&fake{}).on("get secret keys", ok(secretJSON()))
	tr, work := exportRunner(t, map[string]string{"values.yaml": exportedValues, "templates/a.yaml": "kind: Secret\n"}, f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !f.ran("kubectl -n pacto-export get secret keys -o json") {
		t.Errorf("calls %v", f.calls)
	}
	got := readOr(t, filepath.Join(work, "supplied.yaml"))
	if !strings.Contains(got, "pacto-export/keys:") || !strings.Contains(got, "token: s3cr3t-value") || !strings.Contains(got, "short: ab") || strings.Contains(got, "dashboard") {
		t.Errorf("supplied:\n%s", got)
	}
	if !strings.Contains(tr.out.String(), "PASS: no Secret value is in any rendered file (2 values checked)") {
		t.Errorf("out %s", tr.out.String())
	}
}

// TestExportSecretsReadsTheChartsKeyMap: pacto export helm writes each
// Secret's keys as a map of key to an empty value (chartexport), and the step
// reads it as it reads a list.
func TestExportSecretsReadsTheChartsKeyMap(t *testing.T) {
	values := "operator:\n  secrets:\n    pacto-export/keys:\n      token: \"\"\n      short: \"\"\n"
	f := (&fake{}).on("get secret keys", ok(secretJSON()))
	tr, work := exportRunner(t, map[string]string{"values.yaml": values, "templates/a.yaml": "kind: Secret\n"}, f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	got := readOr(t, filepath.Join(work, "supplied.yaml"))
	if !strings.Contains(got, "token: s3cr3t-value") || !strings.Contains(got, "short: ab") {
		t.Errorf("supplied:\n%s", got)
	}
}

// TestExportSecretsSkipsPublicMaterial: a CA certificate (a webhook's
// caBundle) and a public key (the detected snapshotKey) live in Secrets but
// are public, so a rendered file may hold them; the private key may not.
func TestExportSecretsSkipsPublicMaterial(t *testing.T) {
	b64 := func(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) }
	values := "operator:\n  secrets:\n    pacto-export/tls: {ca.crt: \"\", tls.key: \"\", public.b64: \"\"}\n"
	sec := `{"data":{"ca.crt":"` + b64("the-ca-certificate") + `","tls.key":"` + b64("the-private-key") + `","public.b64":"` + b64("the-public-key") + `"}}`
	public := map[string]string{"values.yaml": values, "templates/hook.yaml": "caBundle: " + b64("the-ca-certificate") + "\nsnapshotKey: the-public-key\n"}
	tr, _ := exportRunner(t, public, (&fake{}).on("get secret tls", ok(sec)))
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	public["templates/leak.yaml"] = "key: the-private-key\n"
	tr, _ = exportRunner(t, public, (&fake{}).on("get secret tls", ok(sec)))
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "leak.yaml") || strings.Contains(fl.Error(), "hook.yaml") {
		t.Errorf("private key: %v", fl)
	}
}

func TestExportSecretsFailures(t *testing.T) {
	leak := map[string]string{"values.yaml": exportedValues, "templates/a.yaml": "token: s3cr3t-value\n", "templates/b.yaml": "x\n"}
	for name, tc := range map[string]struct {
		files map[string]string
		f     *fake
		want  string
	}{
		"leak":       {leak, (&fake{}).on("get secret", ok(secretJSON())), "a Secret value is in "},
		"no secret":  {map[string]string{"values.yaml": exportedValues}, (&fake{}).on("get secret", bad("NotFound")), "the Secret pacto-export/keys the export names is readable"},
		"bad values": {map[string]string{"values.yaml": "a: b\n"}, &fake{}, "reads as subcharts with secrets"},
		"bad keys":   {map[string]string{"values.yaml": "operator:\n  secrets:\n    pacto-export/keys: token\n"}, &fake{}, "reads as subcharts with secrets"},
		"no values":  {map[string]string{"x": "y"}, &fake{}, "no such file"},
	} {
		tr, _ := exportRunner(t, tc.files, tc.f)
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}

	// The supplied file cannot be written, a rendered file cannot be read.
	tr := newTestRunner(t, steps("      - exportSecrets: {chart: '${WORK}/first', supplied: /nonexistent/dir/s.yaml}\n"), (&fake{}).on("get secret", ok(secretJSON())), nil)
	writeFiles(t, filepath.Join(tr.vars.saved["WORK"], "first"), map[string]string{"values.yaml": exportedValues})
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no such file") {
		t.Errorf("supplied: %v", fl)
	}
	tr, work := exportRunner(t, map[string]string{"values.yaml": exportedValues, "templates/locked.yaml": "x"}, (&fake{}).on("get secret", ok(secretJSON())))
	if err := os.Chmod(filepath.Join(work, "first", "templates", "locked.yaml"), 0); err != nil {
		t.Fatal(err)
	}
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "permission denied") {
		t.Errorf("unreadable: %v", fl)
	}

	if fl := newRawRunner(t, steps("      - exportSecrets: {chart: '${NOPE}', supplied: s}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Error(fl)
	}
	if errs := (&exportSecretsStep{Chart: "c"}).Validate(); len(errs) != 1 {
		t.Error(errs)
	}
}
