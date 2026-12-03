package ci

import (
	"strings"
	"testing"
	"time"
)

// TestVulnerabilitiesLine: a changed row names its baseline's verdict,
// affected with its open count, not affected only as "no open
// vulnerability in the scan" of a time, unknown with why; an unchanged row
// or one read with no snapshot says nothing.
func TestVulnerabilitiesLine(t *testing.T) {
	scan := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		v    *Vulnerabilities
		want string
	}{
		{&Vulnerabilities{Status: VulnAffected, Revision: "1.0.0", Open: 1}, "✕ affected: 1 open vulnerability in `1.0.0`"},
		{&Vulnerabilities{Status: VulnAffected, Open: 3}, "✕ affected: 3 open vulnerabilities"},
		{&Vulnerabilities{Status: VulnNotAffected, Revision: "1.1.0", LastScan: scan}, "not affected: no open vulnerability in the scan of `1.1.0` at 2026-11-20T10:00:00Z"},
		{&Vulnerabilities{Status: VulnUnknown, Reason: VulnNotPublished}, "? unknown: `notPublished`"},
	} {
		if got := vulnerabilitiesLine(Row{Changed: "yes", Vulnerabilities: tc.v}); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.v, got, tc.want)
		}
	}
	for _, r := range []Row{{Changed: "no", Vulnerabilities: &Vulnerabilities{Status: VulnAffected}}, {Changed: "yes"}} {
		if got := vulnerabilitiesLine(r); got != "" {
			t.Errorf("%+v: %q", r, got)
		}
	}
	if b := RenderComment(&Plan{Rows: []Row{{Service: "pay", Changed: "yes", Vulnerabilities: &Vulnerabilities{Status: VulnUnknown, Reason: "noSbom"}}}}, CommentOptions{Mode: CommentAlways}).Body; !strings.Contains(b, "**Vulnerabilities** · ? unknown: `noSbom`") {
		t.Fatalf("the comment names no verdict:\n%s", b)
	}
}
