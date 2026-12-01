package app

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// blockTestRecord is a suite verdict as a block-test referrer carries it:
// the block by digest, each check's result and codes, the verdict, the
// Pacto that ran it and when.
type blockTestRecord struct {
	Ref     string            `json:"ref"`
	Digest  string            `json:"digest"`
	Verdict string            `json:"verdict"`
	Checks  []blockTestResult `json:"checks"`
	Tool    string            `json:"tool"`
	At      string            `json:"at"`
}

// blockTestResult is one check of a blockTestRecord.
type blockTestResult struct {
	Check  int            `json:"check"`
	Name   string         `json:"name"`
	Result string         `json:"result"`
	Codes  []refusal.Code `json:"codes,omitempty"`
}

// AttachBlockTest signs rep with the caller's signer and attaches it to
// the block's digest as a block-test referrer, which consumers show beside
// their own verdict and never use for it: the referrer's digest. A report
// about no published digest (a plan's draft) has nothing to attach to.
func (s *Service) AttachBlockTest(ctx context.Context, rep block.Report) (string, error) {
	if rep.Ref.Digest == "" {
		return "", refusal.New(refusal.ArgumentInvalid, "--attach", "only a published block's verdict is attached: test it by its pinned reference")
	}
	rec := blockTestRecord{Ref: rep.Ref.String(), Digest: rep.Ref.Digest, Verdict: rep.Verdict, Tool: cmp.Or(s.Version, "dev"),
		At: s.env().now().UTC().Format(time.RFC3339Nano), Checks: []blockTestResult{}}
	for _, c := range rep.Checks {
		r := blockTestResult{Check: c.Check, Name: c.Name, Result: c.Verdict}
		for _, f := range c.Refusals {
			r.Codes = append(r.Codes, f.Code)
		}
		rec.Checks = append(rec.Checks, r)
	}
	c, err := s.declareSigner(ctx, BlockCallerOf(ctx).Declare.Signing, false)
	if err != nil {
		return "", err
	}
	body, _ := json.Marshal(rec) // plain data
	return attachSigned(ctx, s.env().publishRegistry(), &c.Signer, blockTestType, body, rep.Ref.Repo, rep.Ref.Digest)
}

// blockVerdicts are the newest suite verdict on r, a block of kind, of
// each signer the caller trusts for kind, by signer: a block-test referrer no trusted signature
// verifies, or that names another digest, is not shown.
// ponytail: newest is the latest At the record states, which its signer
// signed; at most maxImportReferrers records are read.
func (s *Service) blockVerdicts(ctx context.Context, r block.Ref, kind block.Kind) ([]block.Verdict, error) {
	caller := BlockCallerOf(ctx)
	reg := s.store(caller.Declare)
	refs, err := reg.Referrers(ctx, r.Repo, r.Digest, blockTestType)
	if err != nil {
		return nil, err
	}
	verifiers, rerr := s.trustedVerifiers(caller, kind)
	if rerr != nil {
		return nil, rerr
	}
	newest := map[string]block.Verdict{}
	for _, d := range refs[:min(len(refs), maxImportReferrers)] {
		raw, _, err := reg.Layer(ctx, r.Repo, d)
		if err != nil {
			return nil, err
		}
		var rec blockTestRecord
		if json.Unmarshal(raw, &rec) != nil || rec.Digest != r.Digest || rec.Verdict == "" {
			continue
		}
		i := slices.IndexFunc(verifiers, func(v namedVerifier) bool { return publish.VerifyDigest(ctx, reg, v.verify, r.Repo, d) == nil })
		if i < 0 {
			continue
		}
		if cur, ok := newest[verifiers[i].name]; !ok || rec.At > cur.At {
			newest[verifiers[i].name] = block.Verdict{Signer: verifiers[i].name, Verdict: rec.Verdict, At: rec.At}
		}
	}
	out := make([]block.Verdict, 0, len(newest))
	for _, v := range newest {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b block.Verdict) int { return cmp.Compare(a.Signer, b.Signer) })
	return out, nil
}

// newestVerdict is the newest of verdicts, "none" when there is none and
// "unknown" when they could not be read.
func newestVerdict(verdicts []block.Verdict, err error) string {
	if err != nil {
		return "unknown"
	}
	best := block.Verdict{Verdict: "none"}
	for _, v := range verdicts {
		if v.At > best.At {
			best = v
		}
	}
	return best.Verdict
}
