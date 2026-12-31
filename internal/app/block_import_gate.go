package app

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"gopkg.in/yaml.v3"
	"oras.land/oras-go/v2/errdef"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// errUntrustedSigner is a declaration no publisher the caller trusts signed.
var errUntrustedSigner = errors.New("no publisher this installation trusts signed it")

// importGate plans the gate another installation published as a template
// (KB-S14-1): the signed declaration c's import start names
// (<registry>/pacto-gates:<gate>-<n>, or @<digest>) read, its signer judged
// against the publishers this installation trusts for policy, and its
// values planned as this installation's own gate c names, which a person
// signs and publishes. The source's digest is bound into the intent, so a
// tag that moves after the plan is PlanStale at publish.
func (p policyPlanner) importGate(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Edit != nil {
		r := refusal.New(refusal.ArgumentInvalid, "values", "an imported gate is planned whole from its source: import it, then change it in a plan of its own")
		return block.Plan{Refusals: []refusal.Refusal{*r}}, r
	}
	values, src, signer, r := p.s.importDeclaration(ctx, *c.Start.Import, block.KindPolicy)
	if r != nil {
		return block.Plan{Refusals: []refusal.Refusal{*r}, NeedsPerson: personCodes([]refusal.Refusal{*r})}, r
	}
	t := c
	t.Start, t.Edit = nil, &block.Edit{Values: values}
	out, err := p.Plan(ctx, t)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	out.Notes = append(out.Notes, block.Note{Path: "start.import", Message: "imported from " + src + ", signed by " + signer +
		": a template, published here as your own gate", Next: "a person publishes it"})
	out.IntentDigest = filesDigest(map[string][]byte{"plan": []byte(out.IntentDigest), "source": []byte(src)})
	return out, nil
}

// importDeclaration reads the declaration of kind ref names, verified as
// signed by a publisher the caller trusts for kind: its values, where it
// was read (<repo>@<digest>) and who signed it, or the refusal that holds
// it. Nothing is read without a trust list or a run's own trust.
func (s *Service) importDeclaration(ctx context.Context, ref block.Ref, kind block.Kind) (map[string]any, string, string, *refusal.Refusal) {
	at, tag := ref.String(), cmp.Or(ref.Digest, ref.Version)
	if ref.Repo == "" || tag == "" {
		return nil, "", "", refusal.New(refusal.ArgumentInvalid, "--start", "name the declaration you import by its tag or digest: import:<registry>/pacto-gates:<gate>-<n>")
	}
	caller := BlockCallerOf(ctx)
	if !caller.Facts.Read && caller.RunTrust.empty() {
		return nil, "", "", importNotTrusted(at, "The block "+at+" is not imported: "+block.TrustUnread+", so whether its publisher is trusted is unknown").WithCLI(block.TrustUnreadNext + ", or import once with --trust-key <key>")
	}
	verifiers, r := s.trustedVerifiers(caller, kind)
	if r != nil {
		return nil, "", "", r
	}
	bundle, digest, r := s.fetchDeclaration(ctx, ref.Repo, tag, at)
	if r != nil {
		return nil, "", "", r
	}
	signer := ""
	d, err := delivery.OpenDeclaration(bundle, string(kind), func(b []byte) error {
		for _, v := range verifiers {
			if _, verr := v.verify(b, nil); verr == nil {
				signer = v.name + " (trusted by " + v.by + ")"
				return nil
			}
		}
		return errUntrustedSigner
	})
	if err == nil && ref.Digest == "" {
		err = delivery.CheckDeclarationTag(bundle, tag)
	}
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	switch {
	case errors.Is(err, errUntrustedSigner):
		return nil, "", "", importNotTrusted(at, "The block "+at+" is not imported: "+errUntrustedSigner.Error()+" for "+string(kind))
	case err != nil:
		return nil, "", "", refusal.New(refusal.ArgumentInvalid, at, "The reference "+at+" is no "+string(kind)+" declaration: "+strings.TrimSpace(err.Error()))
	}
	return values, ref.Repo + "@" + digest, signer, nil
}

// fetchDeclaration is the declaration bundle tag names in repo and its
// digest, or the refusal that says why it was not read.
func (s *Service) fetchDeclaration(ctx context.Context, repo, tag, at string) ([]byte, string, *refusal.Refusal) {
	r, err := s.writeRepo(nil, repo)
	if err != nil {
		return nil, "", refusal.New(refusal.RegistryUnreadable, at, "reading "+at+": "+err.Error())
	}
	bundle, desc, err := ocireferrer.Fetch(ctx, r, tag, delivery.SettingsArtifactType, 2*delivery.MaxSettingsBytes)
	switch {
	case errors.Is(err, errdef.ErrNotFound) || ocireferrer.RepositoryNotFound(err):
		return nil, "", refusal.New(refusal.NotFound, at, "the registry holds no declaration "+at)
	case err != nil:
		return nil, "", refusal.New(refusal.RegistryUnreadable, at, "reading "+at+": "+err.Error())
	}
	return bundle, desc.Digest.String(), nil
}
