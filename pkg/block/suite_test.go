package block

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// TestComposeRefusesNamesAndCycles: Resolve reads every required block by
// digest; a requirement by tag alone is BlockRefNotPinned, a block that
// requires itself through another is BlockCycle, and the graph holds every
// block read with who requires whom.
func TestComposeRefusesNamesAndCycles(t *testing.T) {
	a, b, c := pinned("reg.io/a"), pinned("reg.io/b"), pinned("reg.io/c")
	reg := (&fakeRegistry{}).
		add(Block{Ref: a, Requires: []Requirement{{Kind: "block", Name: "b", Ref: b.String()}, {Kind: RequirementExternal, Name: "stripe"}}}).
		add(Block{Ref: b, Requires: []Requirement{{Name: "a", Ref: a.String()}, {Name: "c", Ref: c.String()}, {Name: "d", Ref: "reg.io/d:1.0.0"}}}).
		add(Block{Ref: c, Requires: []Requirement{{Name: "a again", Ref: a.String()}}})
	k := NewKernel(Options{Registry: reg})
	g, refused := k.Resolve(t.Context(), []Ref{a, a})
	var codes []string
	for _, r := range refused {
		codes = append(codes, string(r.Code)+" "+r.Path)
	}
	want := []string{"BlockCycle " + a.String(), "BlockCycle " + a.String(), "BlockRefNotPinned reg.io/d:1.0.0"}
	if !slices.Equal(codes, want) || !strings.Contains(refused[0].Message, "reg.io/a@sha256:reg.io/a requires reg.io/b@sha256:reg.io/b requires reg.io/a@sha256:reg.io/a") {
		t.Fatalf("%v\n%+v", codes, refused)
	}
	if len(g.Blocks) != 3 || len(g.Edges) != 5 || g.Edges[0] != (Edge{From: a, To: b}) {
		t.Fatalf("%+v", g)
	}
	if g, refused := k.Resolve(t.Context(), []Ref{c}); len(g.Blocks) != 3 || len(refused) != 3 {
		t.Fatalf("from c: %+v %+v", g, refused)
	}
}

// suiteBlock is a first version every suite check passes but 9, which
// does not run.
func suiteBlock(t *testing.T) Block {
	t.Helper()
	var doc schemax.Doc
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"properties":{
  "class":{"type":"string","enum":["small","large"],"default":"small","x-pacto-tier":"contract"},
  "storageGi":{"type":"integer","minimum":10,"maximum":500,"default":20,"x-pacto-tier":"tunable"},
  "region":{"type":"string"},
  "password":{"type":"string","writeOnly":true}},"required":["region"]}`), &doc); err != nil {
		t.Fatal(err)
	}
	return Block{Ref: pinned("reg.io/acme/postgresql"), Kind: KindOffering, Name: "postgresql", Version: "1.0.0", Params: doc,
		Produces: []Output{{Kind: "connection", Name: "host"}}, Requires: []Requirement{{Kind: RequirementExternal, Name: "aws", Readiness: "readiness/aws", Provider: "aws"}},
		Suite: []contract.Check{{Name: "smoke", File: "checks/smoke.yaml"}}, Provenance: Provenance{Signer: "ci@acme"},
		Files: map[string][]byte{"pacto.yaml": []byte("service:\n  name: postgresql\n  url: https://docs.acme.io\n"), "checks/smoke.yaml": []byte("steps: []\n"),
			"composition.yaml": []byte("patches:\n  - {fromFieldPath: spec.class, toFieldPath: spec.forProvider.instanceClass}\n" +
				"  - {fromFieldPath: spec.storageGi, toFieldPath: spec.forProvider.allocatedStorage}\n  - {fromFieldPath: spec.region}\n" +
				"  - {fromFieldPath: spec.password, toFieldPath: spec.forProvider.masterPassword}\n"),
			"docs/setup/aws.md": []byte("aws steps\n"), "docs/setup/agent-prompt.md": []byte("set it up\n")}}
}

// verdicts is a report's verdict per check, in order.
func verdicts(rep Report) []string {
	var out []string
	for _, c := range rep.Checks {
		out = append(out, c.Verdict)
	}
	return out
}

// TestKernelTestChecks: one fixture per suite check fails exactly that
// check; check 9 reports not run, so a block nothing fails is
// incomplete, never passed.
func TestKernelTestChecks(t *testing.T) {
	trusted := func(context.Context) Facts { return Facts{Trust: &Trust{Signers: []string{"ci@acme"}}} }
	base := []string{"passed", "passed", "passed", "passed", "passed", "passed", "passed", "passed", "not run", "passed", "not run", "not run", "not run", "not run", "passed"}
	run := func(b Block, facts func(context.Context) Facts) Report {
		return NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Facts: facts}).Test(t.Context(), b.Ref, TestOptions{})
	}
	rep := run(suiteBlock(t), trusted)
	if rep.Verdict != VerdictIncomplete || !slices.Equal(verdicts(rep), base) || rep.Ref.Digest == "" {
		t.Fatalf("%+v", rep)
	}
	for _, tc := range []struct {
		check int
		code  refusal.Code
		edit  func(*Block)
		facts func(context.Context) Facts
	}{
		{1, refusal.BlockSignatureUnverified, func(b *Block) { b.Provenance.Signer = "eve@evil" }, trusted},
		{1, refusal.ContractInvalid, func(b *Block) { b.Version = "latest" }, trusted},
		{2, refusal.OfferingSchemaOpen, func(b *Block) { delete(b.Params, "additionalProperties") }, trusted},
		{3, refusal.ContractInvalid, func(b *Block) {
			b.Params["properties"].(map[string]any)["region"].(map[string]any)["x-pacto-tier"] = "sometimes"
		}, trusted},
		{2, refusal.SchemaTooLarge, func(b *Block) {
			for i := range schemax.MaxProperties {
				b.Params["properties"].(map[string]any)["p"+strconv.Itoa(i)] = map[string]any{"type": "string"}
			}
		}, trusted},
		{4, refusal.DefaultOutOfRange, func(b *Block) { b.Params["properties"].(map[string]any)["storageGi"].(map[string]any)["default"] = 900 }, trusted},
		{4, refusal.ParameterOutOfRange, func(b *Block) { b.Params["maxProperties"] = 1 }, trusted},
		{5, refusal.ParameterSensitive, func(b *Block) { b.Params["properties"].(map[string]any)["password"].(map[string]any)["default"] = "x" }, trusted},
		{15, refusal.SecretInBlock, func(b *Block) { b.Files["pacto.yaml"] = []byte("url: 'postgres://app:hunter2@db:5432/app'\n") }, trusted},
		{6, refusal.ContractInvalid, func(b *Block) { b.Produces[0].Name = "host=db" }, trusted},
		{6, refusal.ContractInvalid, func(b *Block) { b.Requires[0].Readiness = "" }, trusted},
		{6, refusal.ContractInvalid, func(b *Block) { b.Requires[0].Provider = "" }, trusted},
		{6, refusal.ContractInvalid, func(b *Block) { delete(b.Files, "docs/setup/agent-prompt.md") }, trusted},
		{8, refusal.BlockRefNotPinned, func(b *Block) { b.Requires = append(b.Requires, Requirement{Name: "x", Ref: "reg.io/x:1.0.0"}) }, trusted},
		{10, refusal.ContractInvalid, func(b *Block) { delete(b.Files, "checks/smoke.yaml") }, trusted},
	} {
		b := suiteBlock(t)
		tc.edit(&b)
		rep := run(b, tc.facts)
		want := slices.Clone(base)
		want[tc.check-1] = "failed"
		if b.Version == "latest" {
			want[6] = "not run" // no semver to grade the upgrade against
		}
		c := rep.Checks[tc.check-1]
		if rep.Verdict != VerdictFailed || !slices.Equal(verdicts(rep), want) || c.Refusals[0].Code != tc.code {
			t.Errorf("check %d (%s): %s %v %+v", tc.check, tc.code, rep.Verdict, verdicts(rep), c.Refusals)
		}
	}
	// A block that cannot be read fails identity and runs nothing else.
	rep = NewKernel(Options{Registry: &fakeRegistry{}}).Test(t.Context(), pinned("reg.io/gone"), TestOptions{})
	if rep.Verdict != VerdictFailed || rep.Checks[0].Refusals[0].Code != refusal.NotFound || slices.ContainsFunc(rep.Checks[1:], func(c CheckResult) bool { return c.Verdict != VerdictNotRun }) {
		t.Fatalf("%+v", rep)
	}
	testPortChecks(t, trusted)
	// A block with no parameters has nothing open.
	b := suiteBlock(t)
	b.Params = nil
	if rep := run(b, trusted); rep.Checks[1].Verdict != VerdictPassed {
		t.Fatalf("%+v", rep.Checks[1])
	}
}

// TestKernelTestUnknown: what was not verified or not read leaves its check
// not run, never failed or passed.
func TestKernelTestUnknown(t *testing.T) {
	trusted := func(context.Context) Facts { return Facts{Trust: &Trust{Signers: []string{"ci@acme"}}} }
	base := []string{"passed", "passed", "passed", "passed", "passed", "passed", "passed", "passed", "not run", "passed", "not run", "not run", "not run", "not run", "passed"}
	run := func(b Block, facts func(context.Context) Facts) Report {
		return NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Facts: facts}).Test(t.Context(), b.Ref, TestOptions{})
	}
	// A signature nobody verified, or a signer no trust policy was read
	// for, is unknown: check 1 is not run with BlockSignatureUnverified, the
	// report incomplete, never failed on a check that did not run.
	for _, tc := range []struct {
		edit  func(*Block)
		facts func(context.Context) Facts
	}{{func(b *Block) { b.Provenance.Signer = "" }, trusted}, {func(*Block) {}, nil}} {
		b := suiteBlock(t)
		tc.edit(&b)
		rep := run(b, tc.facts)
		want := slices.Clone(base)
		want[0] = "not run"
		if rep.Verdict != VerdictIncomplete || !slices.Equal(verdicts(rep), want) || rep.Checks[0].Refusals[0].Code != refusal.BlockSignatureUnverified {
			t.Errorf("unknown signer: %s %v %+v", rep.Verdict, verdicts(rep), rep.Checks[0].Refusals)
		}
	}
	// A version still fails beside an unknown signer.
	b := suiteBlock(t)
	b.Version, b.Provenance.Signer = "", ""
	if rep := run(b, trusted); rep.Checks[0].Verdict != VerdictFailed || rep.Checks[0].Refusals[0].Code != refusal.ContractInvalid {
		t.Errorf("version beside unknown signer: %+v", rep.Checks[0])
	}
	// A block pinned by digest alone is judged by the version it declares.
	b = suiteBlock(t)
	b.Ref.Version = ""
	if rep := run(b, trusted); rep.Checks[0].Verdict != VerdictPassed {
		t.Errorf("digest only: %+v", rep.Checks[0])
	}
	// A parameter space not read in full is not judged: checks 2 to 5 are
	// not run, the first saying why.
	b = suiteBlock(t)
	b.Params, b.ParamsUnread = nil, "configuration db takes its schema from oci://x, which is not read here"
	rep := run(b, trusted)
	if want := []string{"passed", "not run", "not run", "not run", "not run", "passed", "passed", "passed", "not run", "passed", "not run", "not run", "not run", "not run", "passed"}; !slices.Equal(verdicts(rep), want) ||
		rep.Checks[1].Refusals[0].Code != refusal.OfferingSchemaOpen || len(rep.Checks[2].Refusals) != 0 {
		t.Errorf("unread params: %v %+v", verdicts(rep), rep.Checks[1])
	}
}

// TestCheckParams: a draft is held to the parameter checks of the suite
// (closed, tiers, defaults, sensitive) before it is published.
func TestCheckParams(t *testing.T) {
	b := suiteBlock(t)
	if got := CheckParams(t.Context(), NewKernel(Options{}), b); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	delete(b.Params, "additionalProperties")
	b.Params["properties"].(map[string]any)["password"].(map[string]any)["default"] = "x"
	var codes []refusal.Code
	for _, r := range CheckParams(t.Context(), NewKernel(Options{}), b) {
		codes = append(codes, r.Code)
	}
	if !slices.Equal(codes, []refusal.Code{refusal.OfferingSchemaOpen, refusal.ParameterSensitive}) {
		t.Fatalf("%v", codes)
	}
}
