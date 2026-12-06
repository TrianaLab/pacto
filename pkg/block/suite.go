package block

import (
	"context"
	"fmt"
	"slices"
	"strings"

	mmsemver "github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// The verdicts of a suite check and of a report.
const (
	VerdictPassed = "passed"
	VerdictFailed = "failed"
	// VerdictNotRun is a check this Pacto does not run yet, or could not
	// run on what it was given.
	VerdictNotRun = "not run"
	// VerdictNotApplicable is a check that does not apply to the block (a
	// kind no adapter applies): it never makes a report incomplete.
	VerdictNotApplicable = "n/a"
	// VerdictIncomplete is a report with no failed check and one not run:
	// never read as passed.
	VerdictIncomplete = "incomplete"
)

// CheckResult is one suite check's verdict, the refusals that failed it and
// why it did not run or does not apply.
type CheckResult struct {
	Check    int
	Name     string
	Verdict  string
	Why      string `json:",omitempty"`
	Refusals []refusal.Refusal
}

// Report is the conformance suite's verdict about one block, by digest:
// failed when a check failed, incomplete when one did not run, passed only
// when every check ran and passed or does not apply; and the sandbox
// instance the test started, when it asked for one.
type Report struct {
	Ref     Ref
	Verdict string
	Checks  []CheckResult
	Sandbox *SandboxResult `json:",omitempty"`
	// Live is what an adapter's live leg found, when one was asked.
	Live *adapterkit.LiveReport `json:",omitempty"`
}

// SuiteCheck is one numbered check of the suite: run, or judge for a check
// that needs a port. unknown, when set and run refused nothing, says the
// check could not be judged on what was read: it is then not run, with the
// refusals that say why, never passed. judge, for a check that needs a port, answers
// its own verdict and why when it did not run or does not apply ("" when
// the refusals decide).
type SuiteCheck struct {
	n       int
	name    string
	run     func(context.Context, *Kernel, Block) []refusal.Refusal
	unknown func(context.Context, *Kernel, Block) ([]refusal.Refusal, bool)
	judge   func(context.Context, *Kernel, Block) (verdict, why string, out []refusal.Refusal)
}

// suite is the block conformance suite, in order. Check 9 renders the
// block's fixtures against its committed golden, not run without a
// renderer. Check 10 checks the block's own suite files are
// in the bundle; Pacto never runs them. Checks 11 to 14 render, re-apply, roll back and label-check through the
// kernel's ports, not run without them.
var suite = []SuiteCheck{
	{n: 1, name: "identity and signature", run: identityCheck, unknown: signerUnknown},
	{n: 2, name: "closed and bounded", run: closedCheck, unknown: closedUnknown},
	{n: 3, name: "tiers", run: tiersCheck, unknown: paramsUnread(false)},
	{n: 4, name: "defaults", run: defaultsCheck, unknown: paramsUnread(false)},
	{n: 5, name: "sensitive", run: sensitiveCheck, unknown: paramsUnread(false)},
	{n: 6, name: "outputs and requirements", run: outputsCheck},
	{n: 7, name: "upgrade", judge: upgradeCheck},
	{n: 8, name: "composition", run: compositionCheck},
	{n: 9, name: "render", judge: goldenCheck},
	{n: 10, name: "own suite files", run: ownSuiteCheck},
	{n: 11, name: "parameters render", judge: renderCheck},
	{n: 12, name: "re-apply", judge: reapplyCheck},
	{n: 13, name: "rollback", judge: rollbackCheck},
	{n: 14, name: "labels", judge: labelsCheck},
}

// Test runs the conformance suite on the block r pins, and starts the
// sandbox instance opts asks for. A block that cannot be read fails check 1
// and runs no other.
func (k *Kernel) Test(ctx context.Context, r Ref, opts TestOptions) Report {
	b, err := k.resolve(ctx, r)
	return k.test(ctx, r, b, err, opts)
}

// TestPlan runs the suite on the draft plan p would publish: the change is
// planned again and must still carry p's intent digest, so the verdict is
// about the plan a person reviewed. A plan with no intent digest, refused,
// or moved since fails check 1 and runs no other.
func (k *Kernel) TestPlan(ctx context.Context, p Plan, opts TestOptions) Report {
	r := Ref{Repo: repoOf(p.Kind, p.Change.Registry, p.Name)}
	if p.IntentDigest == "" {
		return k.test(ctx, r, Block{}, refusal.New(refusal.IntentRequired, "plan", "testing a plan takes its intent digest: plan the change first"), opts)
	}
	fresh, err := k.PlanChange(ctx, p.Change)
	if err != nil {
		re, ok := refusal.As(err)
		if !ok {
			re = refusal.New(refusal.ArgumentInvalid, "plan", err.Error())
		}
		return k.test(ctx, r, Block{}, re, opts)
	}
	if fresh.IntentDigest != p.IntentDigest {
		return k.test(ctx, r, Block{}, stale("the block, its head or what uses it moved since the plan you passed"), opts)
	}
	b := draftOf(fresh)
	return k.test(ctx, b.Ref, b, nil, opts)
}

// test runs the suite on b (unreadable when err is set) and the row's own
// checks after it.
func (k *Kernel) test(ctx context.Context, r Ref, b Block, err *refusal.Refusal, opts TestOptions) Report {
	rep := Report{Ref: r}
	for _, c := range slices.Concat(suite, specOf(b.Kind).Suite) {
		rep.Checks = append(rep.Checks, k.runCheck(ctx, c, b, err))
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
	if opts.Sandbox && err == nil {
		rep.Sandbox = k.sandbox(ctx, b, opts.Approval)
	}
	if opts.Live != nil && err == nil {
		rep.Live = k.live(ctx, b, *opts.Live)
	}
	return rep
}

// live runs b's live leg: only an adapter has one, and only a surface that
// holds the caller's own kube credentials runs it.
func (k *Kernel) live(ctx context.Context, b Block, t LiveTest) *adapterkit.LiveReport {
	failed := func(r *refusal.Refusal) *adapterkit.LiveReport {
		return &adapterkit.LiveReport{Result: adapterkit.ResultFailed, Refusals: []refusal.Refusal{*r}}
	}
	switch {
	case b.Kind != KindAdapter:
		return failed(refusal.New(refusal.ArgumentInvalid, "live", "only an adapter has a live leg; "+b.Ref.String()+" is a "+string(b.Kind)))
	case k.o.Live == nil:
		return failed(LiveNeedsLocalCredentials())
	}
	rep, err := k.o.Live(ctx, b, t)
	if err != nil {
		r, ok := refusal.As(err)
		if !ok {
			r = refusal.New(refusal.ArgumentInvalid, "live", err.Error())
		}
		return failed(r)
	}
	return rep
}

// LiveNeedsLocalCredentials is the refusal of a live test asked of a
// surface that holds no caller's own kube credentials.
func LiveNeedsLocalCredentials() *refusal.Refusal {
	return refusal.New(refusal.LiveTestNeedsLocalCredentials, "live", "the live leg provisions with your own kube credentials, so only the CLI and a stdio MCP server run it").
		WithCLI("pacto block test adapter/<name> --live --binding <offering>@<environment>")
}

// runCheck is c's verdict on b, unreadable when err is set.
func (k *Kernel) runCheck(ctx context.Context, c SuiteCheck, b Block, err *refusal.Refusal) CheckResult {
	res := CheckResult{Check: c.n, Name: c.name, Verdict: VerdictNotRun}
	switch {
	case err != nil && c.n == 1:
		res.Refusals = []refusal.Refusal{*err}
	case err != nil:
		return res
	case c.judge != nil:
		var verdict string
		verdict, res.Why, res.Refusals = c.judge(ctx, k, b)
		if verdict != "" {
			res.Verdict = verdict
			return res
		}
	default:
		res.Refusals = c.run(ctx, k, b)
		if len(res.Refusals) == 0 && c.unknown != nil {
			if why, unknown := c.unknown(ctx, k, b); unknown {
				res.Refusals = why
				return res
			}
		}
	}
	res.Verdict = VerdictPassed
	if len(res.Refusals) > 0 {
		res.Verdict = VerdictFailed
	}
	return res
}

// CheckParams runs the suite's parameter checks on a draft block before it
// is published: closed and bound (T1), tiers (T2), defaults (T4) and
// sensitive (T3).
func CheckParams(ctx context.Context, k *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	for _, c := range suite[1:5] {
		out = append(out, c.run(ctx, k, b)...)
	}
	return out
}

// identityCheck: the version the bundle declares is semver, and a signer
// that verified is one the installation's trust policy accepts. The digest
// pin was checked when the block was read (BlockRefNotPinned).
func identityCheck(ctx context.Context, k *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	at := b.Ref.String()
	if _, err := mmsemver.StrictNewVersion(b.Version); err != nil {
		out = append(out, *refusal.New(refusal.ContractInvalid, "service.version", fmt.Sprintf("%s declares version %q, which is no semver version", at, b.Version)))
	}
	if trust := k.facts(ctx).Trust; b.Provenance.Signer != "" && trust != nil && !slices.Contains(trust.Signers, b.Provenance.Signer) {
		out = append(out, *refusal.New(refusal.BlockSignatureUnverified, at, at+": its signer "+b.Provenance.Signer+" is not one the trust policy accepts"))
	}
	return out
}

// signerUnknown: no signature of the block verified, or no trust policy
// was read, so whether its signer is accepted is unknown, which a person
// decides: check 1 is not run, never failed on a check that did not run.
func signerUnknown(ctx context.Context, k *Kernel, b Block) ([]refusal.Refusal, bool) {
	at := b.Ref.String()
	switch {
	case b.Provenance.Signer == "":
		// ponytail: the block registry verifies no signature yet, so this is every block's answer; drop the CLI override once it does.
		return []refusal.Refusal{*refusal.New(refusal.BlockSignatureUnverified, at, at+": no signature of it was verified, so whether its signer is accepted is unknown").
			WithCLI("verify the block's signature before you use it, as pacto block test verifies none yet")}, true
	case k.facts(ctx).Trust == nil:
		return []refusal.Refusal{*refusal.New(refusal.BlockSignatureUnverified, at, at+": no trust policy was read, so whether its signer "+b.Provenance.Signer+" is accepted is unknown")}, true
	}
	return nil, false
}

// paramsUnread: a parameter space not read in full is not judged; the
// first parameter check carries why.
func paramsUnread(say bool) func(context.Context, *Kernel, Block) ([]refusal.Refusal, bool) {
	return func(_ context.Context, _ *Kernel, b Block) ([]refusal.Refusal, bool) {
		if b.ParamsUnread == "" {
			return nil, false
		}
		if !say {
			return nil, true
		}
		return []refusal.Refusal{*refusal.New(refusal.OfferingSchemaOpen, "configurations", "the parameters were not judged: "+b.ParamsUnread)}, true
	}
}

// closedUnknown: check 2 is not run when the parameters were not read, or
// when what they set is unknown (unknownBindings).
func closedUnknown(ctx context.Context, k *Kernel, b Block) ([]refusal.Refusal, bool) {
	if why, unknown := paramsUnread(true)(ctx, k, b); unknown {
		return why, true
	}
	if r := unknownBindings(b); r != nil && len(leafParams(b.Params)) > 0 {
		return []refusal.Refusal{*r}, true
	}
	return nil, false
}

// closedCheck: the parameters are inside the size bounds
// (schemax.CheckBounds), a closed space (schemax.OpenPaths) and each binds
// to a field no wider than it, a privileged one only fixed or enumerated
// (checkBindings). A block with no parameters has nothing open.
func closedCheck(ctx context.Context, k *Kernel, b Block) []refusal.Refusal {
	if b.Params == nil {
		return nil
	}
	if breach := schemax.CheckBounds(map[string]any(b.Params)); breach != nil {
		return []refusal.Refusal{*refusal.New(refusal.SchemaTooLarge, "schema", "the parameters are too large: "+breach[0])}
	}
	var out []refusal.Refusal
	for _, p := range schemax.OpenPaths(map[string]any(b.Params)) {
		out = append(out, *refusal.New(refusal.OfferingSchemaOpen, p, "the parameters are open at "+p))
	}
	bound, _ := checkBindings(ctx, k, specOf(b.Kind), b)
	return append(out, bound...)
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
// and an open or oversized space and a sensitive default are checks 2 and 5.
func defaultsCheck(ctx context.Context, _ *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	for _, path := range schemax.DefaultsOutOfRange(map[string]any(b.Params), validation.ValueAccepted) {
		out = append(out, *refusal.New(refusal.DefaultOutOfRange, path, "the default at "+path+" is outside its own node"))
	}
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
		if !slices.Contains([]refusal.Code{refusal.ParameterRequired, refusal.OfferingSchemaOpen, refusal.SchemaTooLarge, refusal.ParameterSensitive}, r.Code) {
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

// outputsCheck: outputs name keys only, never a value, every external
// requirement has setup steps for its provider, an agent prompt and a
// readiness claim that checks it once set up, and a producers file reads.
func outputsCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	var out []refusal.Refusal
	if _, err := ReadProducers(b.Files[ProducersFile]); err != nil {
		out = append(out, *refusal.New(refusal.ContractInvalid, ProducersFile, err.Error()))
	}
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
	return append(out, setupRefusals(b)...)
}

// compositionCheck: everything the block requires resolves by digest, with
// no cycle; a draft, not yet published, from what it requires.
func compositionCheck(ctx context.Context, k *Kernel, b Block) []refusal.Refusal {
	refs := []Ref{b.Ref}
	if b.Ref.Digest == "" {
		refs = nil
		for _, q := range b.Requires {
			if q.Ref != "" {
				refs = append(refs, ParseRef(q.Ref))
			}
		}
	}
	_, out := k.Resolve(ctx, refs)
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
