package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// The writes of every block publish: a declared bundle and its drafts, an
// acceptance and its drafts, and pacto publish's bundle. They live here, in
// the kernel's planners' files, so the architecture test that no block
// write leaves Pacto another way (TestEveryWritePathGoesThroughBlock)
// watches one place.

// publishDeclared publishes the declared version signed by the person c
// logged in as: the record names the person as asker, and the pushed bundle
// must carry exactly one verified signature, by that person, before its tag
// is written.
func (s *Service) publishDeclared(ctx context.Context, res *DeclareResult, d *declaration, c signerChoice) error {
	if err := d.redeclare(declaredBy(*d.record.Declaration, c)); err != nil {
		return err
	}
	reg, tm, tlog := d.reg, c.Signer.Root, d.signing.RekorURL != ""
	tools := checkedTools{execTools: signerTools(reg, c.Signer, signing.Policy{AnyIdentity: true, Root: tm, Tlog: tlog}),
		check: func(ctx context.Context, ref string) error {
			repo, digest, _ := strings.Cut(ref, "@")
			got, err := publish.SignersOf(ctx, reg, tm, tlog, repo, digest)
			if err == nil {
				err = sameSigner(c.Identity, got)
			}
			if err != nil {
				return refusal.New(refusal.SignerUnverified, "--sign-key", "nothing was tagged").WithCause(err)
			}
			return nil
		}}
	r, err := publish.Apply(ctx, reg, tools, d.input)
	if err := declareWriteError(err); err != nil {
		return err
	}
	res.Plan.Publish, res.Plan.Signer.Subject, res.Plan.Signer.Issuer = r.Plan, c.Identity.Subject, c.Identity.Issuer
	res.Executed, res.Signed, res.Tag, res.Published = true, true, r.Plan.Version, d.repo+"@"+r.Digests[publish.BundleItem]
	res.Files = bundleFiles(d.files)
	return nil
}

// declaredBy is dec declared by the person c logged in as, the one
// declaration every person's publish writes (a declared bundle and an
// offering binding): its asker is that person, so readers accept the
// version only when a verified signature by that person names it and the
// installation signer policy covers them (fleet.DeclarationAccepted).
func declaredBy(dec contract.InferredDeclaration, c signerChoice) *contract.InferredDeclaration {
	dec.State, dec.OnBehalfOf = contract.DeclarationDeclared, ""
	dec.Asker = contract.InferredSigner{Subject: c.Identity.Subject, Issuer: c.Identity.Issuer, Class: contract.SignerClassHuman}
	dec.Accepted, dec.Requested = slices.Concat(dec.Accepted, dec.Requested), nil
	return &dec
}

// declareBinding writes into files, an offering a person publishes as a
// version, a fresh record declaration that names c (declaredBy) and
// vouches for the adapters vouched (repository@digest): nothing of a
// declaration the version it edits carried, nor the cluster facts only a
// declaration vouches for, is kept (contract.InferredRecord.WithoutDeclaration).
// The bundle must still validate.
func (s *Service) declareBinding(files map[string][]byte, c signerChoice, vouched []string) error {
	rec, err := contract.ReadInferredRecord(mapFS(files))
	if err != nil {
		return refusal.New(refusal.ContractInvalid, contract.InferredRecordFile, err.Error())
	}
	if rec == nil {
		rec = &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: s.buildVersion()}, Fields: []contract.Inferred{}}
	}
	rec = rec.WithoutDeclaration()
	rec.Declaration = declaredBy(contract.InferredDeclaration{Adapters: vouched}, c)
	files[contract.InferredRecordFile] = rec.Marshal()
	if err := validBinding(files); err != nil {
		return refusal.New(refusal.ContractInvalid, contract.InferredRecordFile, err.Error())
	}
	return nil
}

// ownDeclaration is files as the one write of a reviewed bundle pushes
// them (pushVersionOrDraft): a declaration its plan wrote for the person
// who publishes (plannedAsker) names the person declared logged in as;
// any other declaration, one an edit carried over from the version it
// edits or one a writer planted there, is dropped with the cluster facts
// only a declaration vouches for, so no version is ever declared by a
// person who did not write that declaration in this publish. files is
// never changed.
func ownDeclaration(files map[string][]byte, declared *signerChoice) map[string][]byte {
	rec, err := contract.ReadInferredRecord(mapFS(files))
	if err != nil || rec == nil || rec.Declaration == nil {
		return files // an unreadable record was refused at plan time
	}
	out := maps.Clone(files)
	if declared != nil && rec.Declaration.State == contract.DeclarationDeclared && rec.Declaration.Asker.Subject == plannedAsker {
		rec.Declaration = declaredBy(*rec.Declaration, *declared)
	} else {
		rec = rec.WithoutDeclaration()
	}
	out[contract.InferredRecordFile] = rec.Marshal()
	return out
}

// writeDraft writes the declaration as the next draft-<n> tag: its asker is
// whoever signed (nobody for an unsigned draft), the ranges it would accept
// are requests, and the plan names the command a person accepts it with.
func (s *Service) writeDraft(ctx context.Context, req DeclareRequest, res *DeclareResult, d *declaration, c signerChoice) error {
	dec := *d.record.Declaration
	dec.State, dec.Asker, dec.OnBehalfOf, dec.Draft = contract.DeclarationDraft, askerOf(c), req.OnBehalfOf, nil
	dec.Requested, dec.Accepted = slices.Concat(dec.Accepted, dec.Requested), nil
	if err := d.redeclare(&dec); err != nil {
		return err
	}
	signed, reg := c.Source != signerNone, d.reg
	r, tag, err := publish.ApplyDraft(ctx, reg, signerTools(reg, c.Signer, draftPolicy(d.signing, c)), d.input, signed)
	if err := declareWriteError(err); err != nil {
		return err
	}
	res.Plan.Publish = r.Plan
	res.Executed, res.Draft, res.Signed, res.Tag, res.Published = true, true, signed, tag, d.repo+"@"+r.Digests[publish.BundleItem]
	res.Plan.State, res.Plan.AcceptCLI = contract.DeclarationDraft, req.AcceptCLI(res.Plan.Service, tag)
	if req.Create != nil {
		res.Plan.AcceptURL = req.AcceptURL(d.repo, tag)
	}
	res.Files = bundleFiles(d.files)
	return nil
}

// writeAcceptanceDraft writes d to repo under the next free
// pacto-accept-draft-<n> tag and returns that tag: signed by signer, or
// unsigned when it is nil. When the newest draft already holds d (a CI or
// agent run repeated), its tag is returned and nothing is signed or
// written. A number another run took meanwhile is retried once at the next
// one; a second loss is VersionConflict.
func (s *Service) writeAcceptanceDraft(ctx context.Context, open func(string) (*remote.Repository, error), repo string, d delivery.AcceptanceDraft, signer *signing.Signer) (string, error) {
	r, err := s.writeRepo(open, repo)
	if err != nil {
		return "", err
	}
	tags, err := ocireferrer.Tags(ctx, r, acceptanceDraftPrefix)
	if err != nil {
		return "", fmt.Errorf("listing the acceptance drafts in %s: %w", repo, err)
	}
	n := publish.NextDraft(tags, acceptanceDraftPrefix)
	payload, _ := json.Marshal(d) // plain data; marshalling cannot fail
	// ponytail: the newest draft is compared unverified; whoever may push to
	// the service's own repository could plant a look-alike, and the person
	// accepting it verifies its signature anyway.
	newest := acceptanceDraftPrefix + strconv.Itoa(n-1)
	if prev, _, err := s.readAcceptanceDraft(ctx, repo+":"+newest); err == nil {
		if same, _ := json.Marshal(prev); string(same) == string(payload) {
			return newest, nil
		}
	}
	layer := delivery.AcceptanceDraftArtifactType
	if signer != nil {
		if payload, _, err = delivery.SignAcceptanceDraft(ctx, signer, d); err != nil {
			return "", fmt.Errorf("signing the acceptance draft: %w", err)
		}
		layer = delivery.BundleMediaType
	}
	art := ocireferrer.Build(delivery.AcceptanceDraftArtifactType, layer, payload, nil, nil)
	for try := n; try <= n+1; try++ {
		tag := acceptanceDraftPrefix + strconv.Itoa(try)
		if err = ocireferrer.PushWriteOnce(ctx, r, art, tag); !errors.Is(err, ocireferrer.ErrTagTaken) {
			return tag, err
		}
	}
	return "", refusal.New(refusal.VersionConflict, repo, "another run took "+acceptanceDraftPrefix+strconv.Itoa(n)+" and the next draft number in "+repo).WithCause(err)
}

// signAcceptance signs r as the person c logged in as, checks the bundle is
// signed by exactly that person, attaches it to the plan's subject and
// judges it as readers will.
func (s *Service) signAcceptance(ctx context.Context, res *AcceptResult, r delivery.AcceptanceRecord, c signerChoice, rules []delivery.SignerClassRule, open func(string) (*remote.Repository, error)) error {
	p := res.Plan
	st := delivery.NewAcceptanceStatement(p.Subject, r)
	bundle, _, err := delivery.SignAcceptance(ctx, c.Signer, st)
	if err != nil {
		return err
	}
	got, signedAt, err := signing.VerifyKeyless(bundle, c.Signer.Root)
	if err == nil {
		err = sameSigner(c.Identity, []delivery.PublisherIdentity{got})
	}
	if err != nil {
		return refusal.New(refusal.SignerUnverified, "--sign-key", "nothing was written").WithCause(err)
	}
	_, dgst, _ := strings.Cut(p.Subject, "@")
	if res.Record, err = s.writeAcceptance(ctx, open, p.repo, dgst, bundle); err != nil {
		return err
	}
	res.Executed = true
	res.State, res.Reason = delivery.JudgeAcceptance(st, got, rules, p.owner, p.Expires, signedAt, s.env().now()) // judged as readers judge it: from the signer's timestamp
	return nil
}

// draftAcceptance writes r as an acceptance draft signed by c (unsigned
// when c has no signer), on behalf of opts.OnBehalfOf.
func (s *Service) draftAcceptance(ctx context.Context, res *AcceptResult, r delivery.AcceptanceRecord, c signerChoice, opts AcceptOptions) error {
	p := res.Plan
	var signer *signing.Signer
	if c.Source != signerNone {
		signer = &c.Signer
	}
	tag, err := s.writeAcceptanceDraft(ctx, opts.Write, p.repo, delivery.AcceptanceDraft{Record: r, Subject: p.Subject, OnBehalfOf: opts.OnBehalfOf, Asker: askerOf(c)}, signer)
	if err != nil {
		return err
	}
	res.Executed, res.Draft = true, p.repo+":"+tag
	// The person reads an unpublished break from the same --from.
	res.AcceptCLI = acceptCommand(AcceptOptions{Dir: opts.Dir, Ref: opts.Ref, From: opts.From, draftOf: res.Draft}, "")
	return nil
}

// applyBundle is pacto publish's write of a service's own bundle.
func applyBundle(ctx context.Context, reg publish.Registry, tools publish.Tools, in publish.Input) (*publish.Result, error) {
	return publish.Apply(ctx, reg, tools, in)
}

// publishProducer pushes a producer's files to repo as one artifact (the
// declaration typed producer.MediaType, each hosted file a layer of its
// own) signed by the person who logged in, and tags it version only once
// it carries exactly that person's verified signature. A signer that names
// no person (a key, an ambient token, an agent) publishes no producer, and
// a version repo already holds is VersionConflict.
func (s *Service) publishProducer(ctx context.Context, repo, version string, files map[string][]byte, a block.Approval) (block.Ref, error) {
	req := BlockCallerOf(ctx).Declare
	reg := s.store(req)
	c, err := s.declareSigner(ctx, req.Signing, a.Agent)
	if err != nil {
		return block.Ref{}, err
	}
	if !c.MayDeclare {
		return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, "--sign-key", "a producer is published signed by a person: "+c.Why)
	}
	switch head, err := reg.Head(ctx, repo+":"+version); {
	case err != nil:
		return block.Ref{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+":"+version+": "+err.Error())
	case head != nil:
		return block.Ref{}, refusal.New(refusal.VersionConflict, "version", repo+" already holds version "+version+": set the next version")
	}
	img := publish.FilesArtifact(producer.MediaType, files, func(p string) string {
		if p == producer.File {
			return producer.MediaType
		}
		return producer.FileMediaType
	})
	digest, err := reg.Write(ctx, repo, img)
	if err == nil {
		err = publish.SignDigest(ctx, reg, c.Signer, repo, digest)
	}
	if err != nil {
		return block.Ref{}, fmt.Errorf("writing %s: %w", repo, err)
	}
	got, err := publish.SignersOf(ctx, reg, c.Signer.Root, req.Signing.RekorURL != "", repo, digest)
	if err == nil {
		err = sameSigner(c.Identity, got)
	}
	if err != nil {
		return block.Ref{}, refusal.New(refusal.SignerUnverified, "--sign-key", "nothing was tagged").WithCause(err)
	}
	if err := reg.Tag(ctx, repo, digest, version); err != nil {
		return block.Ref{}, fmt.Errorf("tagging %s@%s %s: %w", repo, digest, version, err)
	}
	s.indexProducer(ctx, repo, version, digest)
	return block.Ref{Repo: repo, Version: version, Digest: digest}, nil
}

// writeDeclaration signs d with signer and pushes it to st under the next
// free <prefix><n> tag, returning the tag and the manifest digest. A newest
// declaration that is no longer base, or a number another publish took
// meanwhile, is VersionConflict: the plan it diffed against moved.
func (s *Service) writeDeclaration(ctx context.Context, signer delivery.Signer, st declStore, base string, d delivery.SettingsDeclaration) (string, string, error) {
	d.Kind = st.kind
	r, err := s.writeRepo(BlockCallerOf(ctx).Declare.Open, st.repo)
	var tags []string
	if err == nil {
		tags, err = declarationTags(ctx, r, st.prefix)
	}
	if err != nil {
		return "", "", fmt.Errorf("listing the %s declarations in %s: %w", st.what(), st.repo, err)
	}
	newest, n := delivery.NewestTag(tags, st.prefix)
	now := ""
	if newest != "" {
		desc, err := r.Resolve(ctx, newest)
		if err != nil {
			return "", "", fmt.Errorf("reading %s:%s: %w", st.repo, newest, err)
		}
		now = desc.Digest.String()
	}
	if now != base {
		return "", "", refusal.New(refusal.VersionConflict, st.repo, "the newest "+st.what()+" declaration in "+st.repo+" is no longer the one the plan read: plan the change again")
	}
	// The tag is signed with the values, so the declaration reads under no
	// other tag (delivery.CheckDeclarationTag).
	tag := st.prefix + strconv.Itoa(n+1)
	d.Tag = tag
	bundle, err := delivery.SignSettings(ctx, signer, d)
	if err != nil {
		return "", "", fmt.Errorf("signing the %s declaration: %w", st.what(), err)
	}
	art := ocireferrer.Build(delivery.SettingsArtifactType, delivery.BundleMediaType, bundle, nil, nil)
	err = ocireferrer.PushWriteOnce(ctx, r, art, tag)
	if errors.Is(err, ocireferrer.ErrTagTaken) {
		return "", "", refusal.New(refusal.VersionConflict, st.repo, "another publish took "+tag+" in "+st.repo+": plan the change again")
	}
	return tag, art.ManifestDesc.Digest.String(), err
}

// WriteRepo is the one repository publishing p writes to, as the caller's
// seen recorded its plan: the bundle repository a declaration writes, the
// service an acceptance is attached to, a producer's repository or an
// installation document's, or an adoption's declarations; "" for a change
// that writes no repository (an environment proposes an operation on the
// hub with the caller's own credentials). A server scopes its push
// credential to it.
func WriteRepo(p block.Plan, seen *BlockSeen) string {
	c := p.Change
	switch {
	case seen != nil && seen.DeclarePlan != nil:
		return seen.DeclarePlan.BundleRepo
	case c.Kind == block.KindService && c.Start == nil && accepts(c):
		if name, ok := strings.CutPrefix(c.Name, contract.OCIScheme); ok {
			return block.ParseRef(name).Repo
		}
		return path.Join(c.Registry, c.Name)
	case c.Kind == block.KindProducer:
		return producer.Repository(c.Registry, p.Name)
	case c.Kind == block.KindAdoption:
		if ap, ok := p.Detail.(*delivery.AdoptionPlan); ok {
			return adoptionStore(c.Registry, ap.Object).repo
		}
	}
	return documentRepo(c)
}

// documentRepo is the repository of the installation document change c
// publishes, "" for any other change.
func documentRepo(c block.Change) string {
	switch c.Kind {
	case block.KindLadder:
		return ladderStore(c.Registry).repo
	case block.KindPolicy:
		return gateStore(c.Registry, c.Name).repo
	case block.KindPlacement:
		return placementStore(c.Registry, c.Name).repo
	case block.KindCatalog:
		return catalogStore(c.Registry, c.Name).repo
	case block.KindStage:
		return stageStore(c.Registry, c.Name).repo
	case block.KindAgentAccess:
		return agentAccessStore(c.Registry).repo
	case block.KindSettings:
		return settingsStore(c.Registry).repo
	}
	return ""
}
