package secretshape

import (
	"strings"
	"testing"
)

// TestOneShapeListForRecordsAndFeedback: every shape either former list
// caught is caught by Find and removed by Redact, including the sk- and
// pmcp_ prefixes records missed and a multi-line PEM key feedback missed
// (452-R1, go-pkg-04, D8).
func TestOneShapeListForRecordsAndFeedback(t *testing.T) {
	secrets := map[string]string{
		"pem":          "-----BEGIN RSA PRIVATE KEY-----\nMIIxSECRETBODY\n-----END RSA PRIVATE KEY-----",
		"pem cut":      "-----BEGIN OPENSSH PRIVATE KEY-----\nMIIxSECRETBODY",
		"url":          "postgres://app:pw@db/x",
		"bearer":       "Bearer abcdefghijklmnopqrstuvwxyz",
		"bearer short": "Bearer abc.def",
		"jwt":          "eyJhbGciOiJI.eyJzdWIiOiIx.c2lnbmF0dXJl",
		"aws":          "AKIAABCDEFGHIJKLMNOP",
		"github":       "ghp_" + strings.Repeat("a", 36),
		"slack":        "xoxs-1234567890ab",
		"openai":       "sk-proj1234567890",
		"pacto mcp":    "pmcp_1234567890abcdef",
		"pair":         "password=hunter22",
		"json pair":    `"apiKey":"abcd1234"`,
		"access pair":  "access_key: AKIAzzzz",
	}
	for name, s := range secrets {
		in := "before " + s + " after"
		if Find([]byte(in)) == nil {
			t.Errorf("%s: Find missed %q", name, s)
		}
		out := Redact(in)
		if !strings.Contains(out, "[redacted]") || strings.Contains(out, "SECRETBODY") || strings.Contains(out, "hunter22") || strings.Contains(out, "1234567890") {
			t.Errorf("%s: Redact left %q", name, out)
		}
	}
	for _, clean := range []string{"ghcr.io/acme/payments:1.0.0", "risk-assessment passed", "the token rotates daily", "the bearer of bad news, see the token budget"} {
		if loc := Find([]byte(clean)); loc != nil {
			t.Errorf("Find flagged %q at %v", clean, loc)
		}
	}
}
