package block

import (
	"context"
	"fmt"
	"slices"
	"strings"

	mmsemver "github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// The verdicts of a suite check and of a report.
const (
	VerdictPassed = "passed"
	VerdictFailed = "failed"
	// VerdictNotRun is a check this Pacto does not run yet.
	VerdictNotRun = "not run"
	// VerdictIncomplete is a report with no failed check and one not run:
	// never read as passed.
	VerdictIncomplete = "incomplete"
)

// CheckResult is one suite check's verdict and the refusals that failed it.
type CheckResult struct {
	Check    int
	Name     string
	Verdict  string
	Refusals []refusal.Refusal
}

// Report is the conformance suite's verdict about one block, by digest:
// failed when a check failed, incomplete when one did not run, passed only
// when every check ran and passed.
type Report struct {
	Ref     Ref
	Verdict string
	Checks  []CheckResult
}

// suiteCheck is one numbered check of the suite; a nil run is not run yet.
type suiteCheck struct {
	n    int
	name string
	run  func(context.Context, *Kernel, Block) []refusal.Refusal
}

// suite is the block conformance suite, in order. Checks 7 (upgrade
// grading) and 9 (adapter render) are not run yet.
var suite = []suiteCheck{
	{1, "identity and signature", identityCheck},
	{2, "closed and bounded", closedCheck},
	{3, "tiers", tiersCheck},
	{4, "defaults", defaultsCheck},
	{5, "sensitive", sensitiveCheck},
	{6, "outputs and requirements", outputsCheck},
	{7, "upgrade", nil},
	{8, "composition", compositionCheck},
	{9, "render", nil},
	{10, "own suite", ownSuiteCheck},
}

// Test runs the conformance suite on the block r pins. A block that cannot
// be read fails check 1 and runs no other.
func (k *Kernel) Test(ctx context.Context, r Ref) Report {
	rep := Report{Ref: r}
	b, err := k.resolve(ctx, r)
	for _, c := range suite {
		res := CheckResult{Check: c.n, Name: c.name, Verdict: VerdictNotRun}
		switch {
		case err != nil && c.n == 1:
			res.Refusals = []refusal.Refusal{*err}
		case err == nil && c.run != nil:
			res.Refusals = c.run(ctx, k, b)
		default:
			rep.Checks = append(rep.Checks, res)
			continue
		}
		res.Verdict = VerdictPassed
		if len(res.Refusals) > 0 {
			res.Verdict = VerdictFailed
		}
		rep.Checks = append(rep.Checks, res)
	}
	rep.Verdict = VerdictPassed
	for _, c := range rep.Checks {
		if c.Verdict == VerdictFailed {
			rep.Verdict = VerdictFailed
			break
		}
		if c.Verdict == VerdictNotRun {
			rep.Verdict = VerdictIncomplete
		}
	}
	return rep
}

// CheckParams runs the suite's parameter checks on a draft block before it
// is published: closed (T1), tiers (T2), defaults (T4) and sensitive (T3).
func CheckParams(ctx context.Context, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	for _, c := range suite[1:5] {
		out = append(out, c.run(ctx, nil, b)...)
	}
	return out
}

// identityCheck: its version is semver and its signer is one the
// installation's trust policy accepts; no policy read leaves the signer
// unknown, which a person decides. The digest pin was checked when the
// block was read (BlockRefNotPinned).
func identityCheck(ctx context.Context, k *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	at := b.Ref.String()
	if _, err := mmsemver.StrictNewVersion(b.Ref.Version); err != nil {
		out = append(out, *refusal.New(refusal.VersionConflict, at, fmt.Sprintf("%q is no semver version", b.Ref.Version)))
	}
	if why := signerDoubt(b.Provenance.Signer, k.facts(ctx).Trust); why != "" {
		out = append(out, *refusal.New(refusal.BlockSignatureUnverified, at, at+": "+why))
	}
	return out
}

// signerDoubt is why signer is not accepted under trust, "" when it is.
func signerDoubt(signer string, trust *Trust) string {
	switch {
	case signer == "":
		return "it carries no signature that verified"
	case trust == nil:
		return "no trust policy was read, so whether its signer " + signer + " is accepted is unknown"
	case !slices.Contains(trust.Signers, signer):
		return "its signer " + signer + " is not one the trust policy accepts"
	}
	return ""
}

// closedCheck: the parameters are a closed space (schemax.OpenPaths). A
// block with no parameters has nothing open.
func closedCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	if b.Params == nil {
		return nil
	}
	var out []refusal.Refusal
	for _, p := range schemax.OpenPaths(map[string]any(b.Params)) {
		out = append(out, *refusal.New(refusal.OfferingSchemaOpen, p, "the parameters are open at "+p))
	}
	return out
}

// eachNode calls f on every schema node of b's parameters with its path.
func eachNode(b Block, f func(path string, node map[string]any)) {
	var walk func(path string, node any)
	walk = func(path string, node any) {
		m, ok := node.(map[string]any)
		if !ok {
			return
		}
		f(path, m)
		props, _ := m["properties"].(map[string]any)
		for _, k := range sortedKeys(props) {
			walk(path+".properties."+k, props[k])
		}
		walk(path+".items", m["items"])
	}
	walk("schema", map[string]any(b.Params))
}

// sortedKeys is m's keys in order.
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// tiersCheck: every tier a node declares is contract or tunable (a node
// that declares none is contract).
func tiersCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	eachNode(b, func(path string, m map[string]any) {
		if t, has := m[schemax.TierKeyword]; has && t != schemax.TierContract && t != schemax.TierTunable {
			out = append(out, *refusal.New(refusal.ContractInvalid, path, fmt.Sprintf("%s %v is neither %s nor %s", schemax.TierKeyword, t, schemax.TierContract, schemax.TierTunable)))
		}
	})
	return out
}

// defaultsCheck: every default validates against its own node, and the
// defaults together pass Check. Required values are the consumer's to set,
// and an open space and a sensitive default are checks 2 and 5.
func defaultsCheck(ctx context.Context, _ *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	eachNode(b, func(path string, m map[string]any) {
		if d, has := m["default"]; has && !validation.ValueAccepted(m, d) {
			out = append(out, *refusal.New(refusal.ParameterOutOfRange, path, fmt.Sprintf("the default %v is outside its own node", d)))
		}
	})
	if len(out) > 0 {
		return out
	}
	props, _ := b.Params["properties"].(map[string]any)
	snippet := map[string]any{}
	for k, p := range props {
		if node, ok := p.(map[string]any); ok && node["default"] != nil {
			snippet[k] = node["default"]
		}
	}
	for _, r := range Check(ctx, Input{Block: b, Values: snippet}) {
		if !slices.Contains([]refusal.Code{refusal.ParameterRequired, refusal.OfferingSchemaOpen, refusal.ParameterSensitive}, r.Code) {
			out = append(out, r)
		}
	}
	return out
}

// sensitiveCheck: no writeOnly node holds a default, enum, example or
// const, and no bundle file holds a URL that carries a credential.
func sensitiveCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	eachNode(b, func(path string, m map[string]any) {
		for _, k := range []string{"default", "enum", "examples", "const"} {
			if _, has := m[k]; has && m["writeOnly"] == true {
				out = append(out, *refusal.New(refusal.ParameterSensitive, path, "a sensitive field holds a "+k))
			}
		}
	})
	for _, name := range sortedFiles(b.Files) {
		tokens := strings.FieldsFunc(string(b.Files[name]), func(r rune) bool { return strings.ContainsRune(" \t\r\n\"',", r) })
		if slices.ContainsFunc(tokens, schemax.SensitiveValue) {
			out = append(out, *refusal.New(refusal.ParameterSensitive, name, name+" holds a URL that carries a credential"))
		}
	}
	return out
}

// sortedFiles is the bundle's file names in order.
func sortedFiles(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// outputsCheck: outputs name keys only, never a value, and every external
// requirement has a readiness claim that checks it once set up.
func outputsCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	for _, o := range b.Produces {
		if o.Name == "" || strings.ContainsAny(o.Name, "=:") {
			out = append(out, *refusal.New(refusal.ContractInvalid, "produces["+o.Kind+"]", fmt.Sprintf("output %q is no key name", o.Name)))
		}
	}
	for _, q := range b.Requires {
		if q.Kind == RequirementExternal && q.Readiness == "" {
			out = append(out, *refusal.New(refusal.ContractInvalid, "requires["+q.Name+"]", "external requirement "+q.Name+" declares no readiness claim that checks it once set up"))
		}
	}
	return out
}

// compositionCheck: everything the block requires resolves by digest, with
// no cycle.
func compositionCheck(ctx context.Context, k *Kernel, b Block) []refusal.Refusal {
	_, out := k.Resolve(ctx, []Ref{b.Ref})
	return out
}

// ownSuiteCheck: every file of the block's own checks[] suite is in the
// bundle the digest names, so the verdict is about that digest.
func ownSuiteCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	for _, c := range b.Suite {
		if len(b.Files[c.File]) == 0 {
			out = append(out, *refusal.New(refusal.ContractInvalid, "checks["+c.Name+"]", "suite file "+c.File+" is not in the bundle"))
		}
	}
	return out
}
