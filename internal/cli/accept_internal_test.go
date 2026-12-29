package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// acceptPlanFixture accepts ledger's proposed range, a range of audit other
// than the proposal and ledger's proposed ref, with one acceptance attached.
func acceptPlanFixture() *app.AcceptPlan {
	return &app.AcceptPlan{Service: "reports", Version: "1.6.0", Subject: "ghcr.io/acme/reports@sha256:ab", Kind: delivery.AcceptKindRanges,
		Ranges: []delivery.AcceptedRange{
			{Field: "dependencies[audit].compatibility", Value: "^1.5.0", Proposed: "^1.4.0", Source: "snapshot:s"},
			{Field: "dependencies[ledger].compatibility", Value: "^2.3.0", Proposed: "^2.3.0", Source: "snapshot:s"},
			{Field: "dependencies[ledger].ref", Value: "oci://ghcr.io/acme/ledger", Source: "index:i:t"},
		},
		WhoMayAccept: "the owner of reports: ana@acme.com",
		Existing: []impact.Acceptance{{State: impact.AcceptRouted, By: "bob@acme.com", Record: "ghcr.io/acme/reports@sha256:cd", Reason: "waiting for the owner of reports: ana@acme.com"},
			{State: impact.AcceptCounted, By: "ana@acme.com", Record: "ghcr.io/acme/reports@sha256:ef"}},
		Notes:        []string{"no installation signer policy was read; acceptances judged with public-good issuers"},
		IntentDigest: declareIntent}
}

const acceptText = `plan: accept for reports 1.6.0 (ghcr.io/acme/reports@sha256:ab)
  dependencies[audit].compatibility: ^1.5.0 (proposed ^1.4.0 from snapshot:s)
  dependencies[ledger].compatibility: ^2.3.0 (from snapshot:s)
  dependencies[ledger].ref: oci://ghcr.io/acme/ledger (from index:i:t; this bundle repository becomes declared)
who may accept: the owner of reports: ana@acme.com
attached: routed by bob@acme.com (ghcr.io/acme/reports@sha256:cd): waiting for the owner of reports: ana@acme.com
attached: counted by ana@acme.com (ghcr.io/acme/reports@sha256:ef)
note: no installation signer policy was read; acceptances judged with public-good issuers
intent: ` + declareIntent + `
nothing was written: save the plan with --out plan.json (the same arguments), then a person runs pacto block publish --plan plan.json
  an agent runs pacto block publish --draft --on-behalf-of <person> --sign-key <agent key> --plan plan.json, which writes a draft the person accepts
`

func TestAcceptDryRunPrintsPlan(t *testing.T) {
	var got app.AcceptOptions
	out, _, err := runRoot(t, acceptDeps(&got, acceptPlanFixture(), nil), nil,
		"block", "plan", "service/oci://ghcr.io/acme/reports", "--proposed", "--accept", "dependencies[ledger].ref", "--accept", "dependencies[audit].compatibility=^1.5.0")
	if err != nil || out != acceptText {
		t.Fatalf("err %v\n%s", err, out)
	}
	if got.Ref != "oci://ghcr.io/acme/reports" || !got.Proposed || strings.Join(got.Fields, " ") != "dependencies[ledger].ref dependencies[audit].compatibility=^1.5.0" {
		t.Fatalf("options = %+v", got)
	}
	// A folder is the service's checkout.
	dir := t.TempDir()
	if _, _, err := runRoot(t, acceptDeps(&got, acceptPlanFixture(), nil), nil, "block", "plan", "service/"+dir, "--proposed"); err != nil || got.Dir != dir {
		t.Fatalf("options = %+v %v", got, err)
	}
}

func TestAcceptDryRunPrintsBreak(t *testing.T) {
	var got app.AcceptOptions
	p := &app.AcceptPlan{Service: "reports", Version: "1.6.0", Subject: "r@sha256:ab", Kind: delivery.AcceptKindBreak,
		Break:        &delivery.AcceptedBreak{Provider: "ledger", Version: "3.0.0", Announcement: "sha256:aa"},
		WhoMayAccept: "reports declares no owner", IntentDigest: declareIntent}
	out, _, err := runRoot(t, acceptDeps(&got, p, nil), nil, "block", "plan", "service/r", "--break", "ledger@3.0.0", "--from", "../ledger")
	if err != nil || !strings.Contains(out, "  break: ledger 3.0.0 (announcement sha256:aa, expiry unknown: run pacto ci or declare expires)\n") {
		t.Fatalf("err %v\n%s", err, out)
	}
	p.Expires = "2026-12-31"
	if out, _, _ = runRoot(t, acceptDeps(&got, p, nil), nil, "block", "plan", "service/r", "--break", "ledger@3.0.0"); !strings.Contains(out, "expires 2026-12-31)") {
		t.Fatalf("out %s", out)
	}
	if got.Break != "ledger@3.0.0" || got.From != "" {
		t.Fatalf("options = %+v", got)
	}
}

func TestAcceptRefusalPrintsCommand(t *testing.T) {
	var got app.AcceptOptions
	refused := refusal.New(refusal.PlanStale, "--intent", "the plan changed").WithCLI("pacto block plan service/r --proposed")
	out, _, err := runRoot(t, acceptDeps(&got, acceptPlanFixture(), refused), nil, "block", "plan", "service/r", "--proposed")
	if r, ok := refusal.As(err); !ok || r.Text() != "refused: PlanStale\n  --intent: The plan changed.\n  Next: pacto block plan service/r --proposed" || strings.Contains(out, "nothing was written") || !got.Proposed {
		t.Fatalf("err %v\n%s", err, out)
	}
	if _, _, err := runRoot(t, acceptDeps(&got, nil, errors.New("registry down")), nil, "block", "plan", "service/r", "--proposed"); err == nil || err.Error() != "registry down" {
		t.Fatalf("err %v", err)
	}
}

func TestAcceptJSONOneDocument(t *testing.T) {
	var got app.AcceptOptions
	out, _, err := runRoot(t, acceptDeps(&got, acceptPlanFixture(), nil), nil, "block", "plan", "service/r", "--proposed", "--output-format", "json")
	var doc map[string]any
	if err != nil || json.Unmarshal([]byte(out), &doc) != nil || doc["intentDigest"] != declareIntent || doc["refusal"] != nil {
		t.Fatalf("err %v\n%s", err, out)
	}
	refusal := &app.DeclareError{Code: "NotPublished", Message: "nothing published", CLI: "pacto ci --publish ."}
	out, _, err = runRoot(t, acceptDeps(&got, nil, refusal), nil, "block", "plan", "service/r", "--proposed", "--output-format", "json")
	doc = nil
	dec := json.NewDecoder(strings.NewReader(out))
	if err == nil || dec.Decode(&doc) != nil || dec.More() || doc["exit"] == nil || doc["refusal"].(map[string]any)["code"] != "NotPublished" {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestAcceptPrintsUX(t *testing.T) {
	var got app.AcceptOptions
	p := acceptPlanFixture()
	p.Service, p.Existing, p.Notes = "ghcr.io%2Facme/reports", nil, nil
	res := &app.AcceptResult{Plan: p, Executed: true, State: impact.AcceptCounted, Record: "ghcr.io/acme/reports@sha256:c41e0123456789abcdef",
		Signer: app.SignerView{Subject: "ana@acme.com", Issuer: "https://accounts.google.com", Class: "human", Source: "login"}}
	out, _, err := runRoot(t, acceptedDeps(&got, res, nil), nil, "block", "publish", "service/oci://ghcr.io/acme/reports", "--proposed", "--intent", declareIntent,
		"--sign-key", "", "--device", "--trusted-root", "root.json")
	if err != nil || !strings.HasSuffix(out, "accepted 3 ranges for reports 1.6.0, signed by ana@acme.com (https://accounts.google.com)\nrecord ghcr.io/acme/reports@sha256:c41e01234567…\n") {
		t.Fatalf("err %v\n%s", err, out)
	}
	if got.Intent != declareIntent || !got.Signing.Device || got.Signing.TrustedRoot != "root.json" || got.Signing.Prompt == nil {
		t.Fatalf("options = %+v", got)
	}
	got.Signing.Prompt("open this")
	p.Ranges = p.Ranges[:1]
	if out, _, _ := runRoot(t, acceptedDeps(&got, res, nil), nil, "block", "publish", "service/r", "--proposed"); !strings.Contains(out, "accepted 1 range for reports 1.6.0") {
		t.Fatal(out)
	}
	p.Kind, p.Ranges, p.Break = delivery.AcceptKindBreak, nil, &delivery.AcceptedBreak{Provider: "ghcr.io%2Facme/ledger", Version: "3.0.0", Announcement: "sha256:aa"}
	if out, _, _ := runRoot(t, acceptedDeps(&got, res, nil), nil, "block", "publish", "service/r", "--break", "ledger@3.0.0"); !strings.Contains(out, "accepted break ledger 3.0.0 for reports, signed by ana@acme.com") {
		t.Fatal(out)
	}
	// JSON is one document with the full record.
	out, _, err = runRoot(t, acceptedDeps(&got, res, nil), nil, "block", "publish", "service/r", "--break", "ledger@3.0.0", "--output-format", "json")
	var doc struct{ Accepted app.AcceptResult }
	if err != nil || json.Unmarshal([]byte(out), &doc) != nil || doc.Accepted.Record != res.Record {
		t.Fatalf("%v %s", err, out)
	}
}

func TestAcceptRoutedPrintsRoute(t *testing.T) {
	var got app.AcceptOptions
	res := &app.AcceptResult{Plan: acceptPlanFixture(), Executed: true, State: impact.AcceptRouted, Record: "r@sha256:ab",
		Reason: "waiting for the owner of reports: bob@acme.com", Signer: app.SignerView{Subject: "ana@acme.com"}}
	out, _, err := runRoot(t, acceptedDeps(&got, res, nil), nil, "block", "publish", "service/r", "--proposed")
	if err != nil || !strings.Contains(out, "routed: ana@acme.com is not the declared owner of reports; the acceptance is kept and waiting for the owner of reports: bob@acme.com\nrecord r@sha256:ab\n") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestAcceptDraftPrintsCommand(t *testing.T) {
	var got app.AcceptOptions
	res := &app.AcceptResult{Plan: acceptPlanFixture(), Executed: true, Draft: "ghcr.io/acme/reports:pacto-accept-draft-1",
		AcceptCLI: "pacto block plan service/r --from-draft ghcr.io/acme/reports:pacto-accept-draft-1", Signer: app.SignerView{Class: "ci", Source: "ambient"}}
	out, _, err := runRoot(t, acceptedDeps(&got, res, nil), nil, "block", "publish", "service/r", "--proposed")
	if err != nil || !strings.HasSuffix(out, "draft ghcr.io/acme/reports:pacto-accept-draft-1 written for the owner of reports: ana@acme.com; a person accepts it with pacto block plan service/r --from-draft ghcr.io/acme/reports:pacto-accept-draft-1\n") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestAcceptRefusedPrintsCommand(t *testing.T) {
	var got app.AcceptOptions
	refusal := &app.DeclareError{Code: "PlanStale", Message: "the plan changed", CLI: "pacto block plan service/r --proposed"}
	out, _, err := runRoot(t, acceptedDeps(&got, &app.AcceptResult{Plan: acceptPlanFixture()}, refusal), nil, "block", "publish", "service/r", "--proposed")
	if err == nil || !strings.Contains(out, "intent: ") || strings.Contains(out, "accepted") {
		t.Fatalf("err %v\n%s", err, out)
	}
	if _, _, err := runRoot(t, acceptedDeps(&got, nil, errors.New("boom")), nil, "block", "publish", "service/r", "--proposed"); err == nil {
		t.Fatal("an error passed")
	}
}

// TestAcceptExpiredPrintsNotCounted: a record signed but judged expired
// is never printed as accepted.
func TestAcceptExpiredPrintsNotCounted(t *testing.T) {
	var got app.AcceptOptions
	res := &app.AcceptResult{Plan: acceptPlanFixture(), Executed: true, State: impact.AcceptExpired, Record: "r@sha256:ab",
		Reason: "expiry unknown: run pacto ci or declare expires", Signer: app.SignerView{Subject: "ana@acme.com"}}
	out, _, err := runRoot(t, acceptedDeps(&got, res, nil), nil, "block", "publish", "service/r", "--proposed")
	if err != nil || strings.Contains(out, "accepted 3") || !strings.Contains(out, "signed 3 ranges for reports 1.6.0 as ana@acme.com, but it does not count (expired): expiry unknown") {
		t.Fatalf("err %v\n%s", err, out)
	}
	if got.Getenv == nil {
		t.Fatal("an accept edit reads SOURCE_DATE_EPOCH")
	}
}

// TestPlanOutNamesItsFile (unified audit R8-32, RC18): a plan saved with
// --out plan1.json names plan1.json in its footer, in the file's own next
// steps and in the line that says it was written, never plan.json.
func TestPlanOutNamesItsFile(t *testing.T) {
	var got app.AcceptOptions
	path := filepath.Join(t.TempDir(), "plan1.json")
	out, errOut, err := runRoot(t, acceptDeps(&got, acceptPlanFixture(), nil), nil,
		"block", "plan", "service/oci://ghcr.io/acme/reports", "--proposed", "--out", path)
	written, _ := os.ReadFile(path)
	if err != nil || strings.Contains(out+errOut+string(written), "plan.json") || !strings.Contains(out, "the plan is saved to "+path+", and a person runs pacto block publish --plan "+path) ||
		!strings.Contains(string(written), "--plan "+path) || !strings.Contains(errOut, "a person publishes it with pacto block publish --plan "+path) {
		t.Fatalf("%v\nout %s\nerr %s\nfile %s", err, out, errOut, written)
	}
}
