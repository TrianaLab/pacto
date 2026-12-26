package refusal

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// secretSamples are values that read as a credential, each with the
// argument shape that carries it. None may reach a rendered refusal.
var secretSamples = map[string]string{
	"sk_live_abcdef123456":                                  `{"entries":[{"name":"STRIPE_KEY","value":"sk_live_abcdef123456"}]}`,
	"hunter2-not-shaped":                                    `{"db":{"password":"hunter2-not-shaped"}}`,
	"plain-flag-secret":                                     `--set clientSecret=plain-flag-secret`,
	"AKIAABCDEFGHIJKLMNOP":                                  `aws AKIAABCDEFGHIJKLMNOP`,
	"ghp_abcdefghijklmnopqrstuvwxyz0123456789":              `token ghp_abcdefghijklmnopqrstuvwxyz0123456789`,
	"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abcdefghijklmnop": `Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abcdefghijklmnop`,
	"s3cr3tpass":                                            `postgres://app:s3cr3tpass@db:5432/x`,
	"unshaped-value":                                        `{"value":"unshaped-value","name":"DB_PASSWORD"}`,
	"MIIEvgIBADANBgkqhkiG9w0BAQEFAASCBKgwggSkAgEAAoIBAQ":    "-----BEGIN PRIVATE KEY-----\nMIIEvgIBADANBgkqhkiG9w0BAQEFAASCBKgwggSkAgEAAoIBAQ\n-----END PRIVATE KEY-----",
}

// TestNoRefusalEchoesACredential (unified audit RC61, property X1): for
// every refusal code of the catalog, a refusal built from arguments that
// carry a credential, in its path, message, cause, closest value, subject
// and next steps, renders none of them verbatim on any surface: the text a
// person reads, the MCP text, the error and the JSON.
func TestNoRefusalEchoesACredential(t *testing.T) {
	for _, e := range Catalog() {
		if e.Family == FamilyInfo {
			continue // a note: pkg/block TestNoNoteEchoesACredential
		}
		for secret, arg := range secretSamples {
			r := New(e.Code, "values "+arg, "refused "+arg).WithCause(errors.New("cause " + arg)).
				WithClosest(arg).WithSubject(arg).WithCLI("pacto block plan service/x --values-json '" + arg + "'").
				WithMCP(`pacto_block_plan {"kind":"service","values":` + arg + `}`)
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			served := r.Served()
			for surface, out := range map[string]string{"text": r.Text(), "mcp": r.MCPText(), "error": r.Error(), "json": string(b), "served": served.MCPText()} {
				if strings.Contains(out, secret) {
					t.Errorf("%s %s echoes %q:\n%s", e.Code, surface, secret, out)
				}
			}
		}
	}
}

// TestRedactKeepsWhatIsNoCredential: a placeholder, a reference to where
// a credential lives, a digest and prose keep their words.
func TestRedactKeepsWhatIsNoCredential(t *testing.T) {
	for _, s := range []string{
		`{"password":"<value>"}`,
		`{"secretKeyRef":{"name":"db","key":"password"},"secretName":"db-creds","tokenRef":"t"}`,
		`--set password=<value>`,
		`oci://reg.io/acme/pg:1.0.0@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,
		`configuration secrets of offering secrets-store 2.1.0: entries.0.remoteRef is required`,
		`{"tokenTTL":"30s"}`,
		// prose that names a bearer token is no token (the authn refusal log, round 5)
		`remote MCP refused a bearer token`,
	} {
		if got := Redact(s); got != s {
			t.Errorf("Redact(%q) = %q", s, got)
		}
	}
}

// TestNoRefusalMessageAsksForAFlagAlone (unified audit R4-37): a refusal
// message built outside the CLI never asks for a CLI flag alone ("pass
// --registry"), which an agent over MCP cannot pass: it asks with Arg, the
// argument's name and the flag beside it. A source scan, so a new refusal
// cannot skip the rule; internal/cli builds only CLI refusals.
func TestNoRefusalMessageAsksForAFlagAlone(t *testing.T) {
	flagAlone := regexp.MustCompile(`refusal\.New\(.*[:,;] (?:or )?pass --`)
	for _, dir := range []string{"../../pkg", "../../internal"} {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "internal/cli/") {
				return err
			}
			b, err := os.ReadFile(p)
			for i, line := range strings.Split(string(b), "\n") {
				if flagAlone.MatchString(line) {
					t.Errorf("%s:%d asks for a flag alone; use refusal.Arg: %s", p, i+1, strings.TrimSpace(line))
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestRedactMasksANamedPairWithItsNameFirst(t *testing.T) {
	if got := Redact(`{"name":"DB_PASSWORD","value":"hunter2"}`); strings.Contains(got, "hunter2") {
		t.Errorf("Redact = %s", got)
	}
}
