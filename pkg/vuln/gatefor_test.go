package vuln

import (
	"testing"
	"time"
)

// TestDecideForAgreesWithDecide (RC06 debt 2): the gate's verdict for one
// advisory (DecideFor, served on every affected item) is Decide's on the same
// evidence, for every severity, threshold, VEX statement, exception and
// reason evidence cannot tell: one judgement, so no page judges the gate on
// its own and reads a finding under investigation as a pass.
func TestDecideForAgreesWithDecide(t *testing.T) {
	const id = "CVE-2026-0001"
	freshScan := []Item[Report]{rep(fresh())}
	digest := "pkg:oci/checkout@sha256%3Aaaaa"
	img := func(sev Severity, vex ...Statement) Evidence {
		i := gateImage(Finding{ID: id, Severity: sev})
		if len(vex) > 0 {
			i.VEX = []Item[VEX]{vexItem(vex...)}
		}
		return one(i)
	}
	st := func(s VEXStatus) Statement {
		return Statement{Vulnerability: id, Products: []string{digest}, Status: s}
	}
	cases := map[string]struct {
		e  Evidence
		ex []Exception
	}{
		"no sbom":       {e: one(Image{})},
		"not scanned":   {e: one(Image{Inventories: []Item[Inventory]{inv(openssl)}})},
		"scan, no sbom": {e: one(Image{Reports: freshScan})},
		"stale":         {e: one(Image{Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{rep(now.Add(-169 * time.Hour))}})},
		"unsigned scan": {e: one(Image{Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{unsigned(rep(fresh()))}})},
		"clean scan":    {e: one(gateImage())},
		"excepted":      {e: img(SeverityCritical), ex: []Exception{{ID: id, Until: now.Add(24 * time.Hour), Signer: "alice"}}},
	}
	for _, sev := range []Severity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow, SeverityUnknown} {
		cases["finding "+string(sev)] = struct {
			e  Evidence
			ex []Exception
		}{e: img(sev)}
		for _, s := range []VEXStatus{VEXNotAffected, VEXUnderInvestigation, VEXAffected, VEXFixed} {
			cases["finding "+string(sev)+" vex "+string(s)] = struct {
				e  Evidence
				ex []Exception
			}{e: img(sev, st(s))}
		}
	}
	for name, c := range cases {
		for _, th := range []Severity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow} {
			d := Decide(c.e, th, opts, c.ex)
			g := DecideFor(c.e, vid(id), th, opts, c.ex)
			if g.Result != d.Result || g.Code != d.Code {
				t.Errorf("%s at %s: DecideFor %s/%s, Decide %s/%s", name, th, g.Result, g.Code, d.Result, d.Code)
			}
			// another advisory's finding never decides this one's verdict
			other := c.e
			other.Images = append([]Image(nil), c.e.Images...)
			if len(other.Images) > 0 {
				other.Images[0].Reports = append([]Item[Report]{rep(fresh(), Finding{ID: "CVE-2026-9999", Severity: SeverityCritical})}, other.Images[0].Reports...)
			}
			if g2 := DecideFor(other, vid(id), th, opts, c.ex); len(c.e.Images) > 0 && len(c.e.Images[0].Reports) > 0 && g2.Result == ResultFail && d.Result != ResultFail {
				t.Errorf("%s at %s: another advisory fails this one: %+v", name, th, g2)
			}
		}
	}
	// a gate whose floor the caller does not hold cannot pass an open finding
	if g := DecideFor(img(SeverityLow), vid(id), "", opts, nil); g.Result != ResultUnknown || g.Code != CodeVulnerabilityUnknown {
		t.Errorf("an open finding at the installation's floor: %+v", g)
	}
}

// TestDecideForPassesWithNoFindingAtTheInstallationsFloor: with no finding
// of the advisory, the installation's floor still reads Decide's pass.
func TestDecideForPassesWithNoFindingAtTheInstallationsFloor(t *testing.T) {
	if g := DecideFor(one(gateImage()), vid("CVE-2026-0001"), "", opts, nil); g.Result != ResultPass {
		t.Errorf("a clean scan at the installation's floor: %+v", g)
	}
	if g := DecideFor(one(gateImage(Finding{ID: "CVE-2026-0001", Severity: SeverityHigh})), Query{Kind: KindPackage, Name: "openssl"}, SeverityHigh, opts, nil); g.Result != ResultFail {
		t.Errorf("a package query judges every finding: %+v", g)
	}
}
