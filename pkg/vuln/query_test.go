package vuln

import (
	"reflect"
	"testing"
)

func TestParseQuery(t *testing.T) {
	for in, want := range map[string]Query{
		"CVE-2026-0001":              {Kind: KindVulnerability, ID: "CVE-2026-0001"},
		" GHSA-xxxx-yyyy-zzzz ":      {Kind: KindVulnerability, ID: "GHSA-xxxx-yyyy-zzzz"},
		"libssl@=1.1.1n-0+deb11u4":   {Kind: KindPackage, Name: "libssl", Exact: "1.1.1n-0+deb11u4"},
		"pkg:npm/lodash@<4.17.21":    {Kind: KindPackage, PURL: "pkg:npm/lodash"},
		"openssl@<3.0.8":             {Kind: KindPackage, Name: "openssl"},
		"pkg:npm/%40scope/y@>=1.0.0": {Kind: KindPackage, PURL: "pkg:npm/%40scope/y"},
	} {
		got, err := ParseQuery(in)
		if err != nil {
			t.Fatalf("ParseQuery(%q): %v", in, err)
		}
		hasRange := got.Range != nil
		got.Range = nil
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ParseQuery(%q) = %+v, want %+v", in, got, want)
		}
		if want.Kind == KindPackage && want.Exact == "" && !hasRange {
			t.Errorf("ParseQuery(%q) has no range", in)
		}
	}
	if q, _ := ParseQuery("pkg:npm/@scope/x@<1"); q.PURL != "pkg:npm/@scope/x" {
		t.Errorf("scoped purl = %q", q.PURL)
	}
	for _, bad := range []string{"", "  ", "openssl@", "@<1", "openssl@<<x", "openssl@not a range"} {
		if _, err := ParseQuery(bad); err == nil {
			t.Errorf("ParseQuery(%q) accepted", bad)
		}
	}
}

func TestRanks(t *testing.T) {
	if StatusRank(StatusAffected) >= StatusRank(StatusUnknown) || StatusRank(StatusUnknown) >= StatusRank(StatusNotFound) {
		t.Error("status rank order")
	}
	if SeverityRank(SeverityCritical) <= SeverityRank(SeverityUnknown) || SeverityRank(SeverityUnknown) <= SeverityRank(SeverityHigh) || SeverityRank("") != 0 {
		t.Error("severity rank order")
	}
}
