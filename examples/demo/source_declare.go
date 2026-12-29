package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"gopkg.in/yaml.v3"
)

// demoDeclareRegistry is the registry the demo's declarations would be
// published to, as pacto block plan --registry names it.
const demoDeclareRegistry = "demo.pacto.local"

// demoNoSignIn is why nobody signs a declaration in the demo.
const demoNoSignIn = "the demo has no sign-in"

// demoProposal is one range the demo's cluster read proposes for an
// inferred service: the provider it was seen calling, the range and the
// version that provider runs.
type demoProposal struct{ dependency, proposed, observed string }

// demoProposals are the ranges the cluster read proposes per inferred
// workload name: legacy-billing was seen calling payments-service, which
// runs 2.1.0 in production, and the four services below at the versions
// production runs (source_fleet.go's observed edges). It was also seen
// calling loyalty-service, which runs nowhere Pacto reads: no version is
// reported, so the read proposes no range and the range stays unknown.
var demoProposals = map[string][]demoProposal{
	"legacy-billing": {{dependency: "payments-service", proposed: "^2.1.0", observed: "2.1.0"},
		{dependency: "orders-service", proposed: "^1.2.0", observed: "1.2.0"},
		{dependency: "fraud-service", proposed: "^1.0.0", observed: "1.0.0"},
		{dependency: "auth-service", proposed: "^1.0.0", observed: "1.0.0"},
		{dependency: "postgresql", proposed: "^16.1.0", observed: "16.1.0"},
		{dependency: "loyalty-service"}},
}

// demoDeclarer is the demo's dashboard.Declarer, held in the tab: it plans
// what pacto block plan would publish for an inferred service, nobody signs,
// and Save draft adds a draft-<n> to an in-memory list the next plan lists.
// Nothing reaches a registry.
type demoDeclarer struct {
	who    func(*http.Request) string
	mu     sync.Mutex
	drafts map[string][]demoDraft // per service key, oldest first
	claims map[fleet.ExternalKey]demoClaim
	// declared are the inferred services a person declared in the tab, by
	// workload key: each replaces its inferred service in the fleet.
	declared map[string]fleet.RawRevision
	// claimed refolds the fleet with every claimed revision of the tab; nil
	// leaves the fleet as it is.
	claimed func([]fleet.RawRevision) error
	// bundle is the bundle the fleet read under a resolved ref, nil when the
	// tab holds none: a claim continues the newest bundle of the contract
	// standing for the system (newClaim). nil reads none.
	bundle func(ref string) *contract.Bundle
	// wrote records each accept in the Audit log (storyWorld.wrote, R10-09); nil records nothing.
	wrote func(demoWrite) error
}

// demoDraft is one saved draft: its tag, the ranges it requests, whom it
// was written for and, for a created service, the intent it was saved from.
type demoDraft struct {
	tag, digest, onBehalfOf, intent string
	accept                          []string
	// signer is who signed it (a person's login or CI's keyless workflow identity); nil for an unsigned draft
	signer *contract.InferredSigner
}

func newDemoDeclarer(who func(*http.Request) string) *demoDeclarer {
	return &demoDeclarer{who: who, drafts: map[string][]demoDraft{}, claims: map[fleet.ExternalKey]demoClaim{}, declared: map[string]fleet.RawRevision{}}
}

// seedDrafts gives legacy-billing the drafts the story left waiting for its
// owner: one CI signed, one an agent proposed unsigned and one bob signed that
// requests the payments-service range, so the Drafts panel opens on real work.
func (d *demoDeclarer) seedDrafts() {
	key := string(fleet.NewServiceKey(fleet.K8sCaller(prodClusterID, "shop", "Deployment", "legacy-billing")))
	for i, dr := range []demoDraft{
		{onBehalfOf: "ci-bot", signer: &contract.InferredSigner{Subject: "ci-bot", Issuer: "https://token.actions.githubusercontent.com", Class: contract.SignerClassAgent}},
		{onBehalfOf: "pacto-agent"},
		{onBehalfOf: "bob@acme.io", accept: []string{"payments-service"}, signer: &contract.InferredSigner{Subject: "bob@acme.io", Issuer: demoSignIssuer, Class: contract.SignerClassHuman}}} {
		dr.tag = fmt.Sprintf("draft-%d", i+1)
		dr.digest = digestOf(key + "\n" + dr.tag)
		d.drafts[key] = append(d.drafts[key], dr)
	}
	d.drafts[key] = append(d.drafts[key], scale.drafts(key)...)
}

// CanWrite implements dashboard.Declarer: the demo saves drafts in the tab.
func (*demoDeclarer) CanWrite() bool { return true }

// MayDeclareTemplate implements dashboard.Declarer: every demo visitor may
// accept a golden path the demo catalog holds.
func (*demoDeclarer) MayDeclareTemplate(context.Context) bool { return true }

func demoSigning() dashboard.DeclareSigning {
	return dashboard.DeclareSigning{Mode: "none", Reason: demoNoSignIn}
}

// demoSigningFor is how who signs here: a person with the tab's simulated
// fresh login, as a claim does (boot.js signs the ported dashboard in as a
// person); an agent signs nothing.
func demoSigningFor(who string) dashboard.DeclareSigning {
	if person(who) {
		return dashboard.DeclareSigning{Mode: "fresh-login", Identity: who}
	}
	return demoSigning()
}

// demoKernelSigner is who signs what reaches a demo block kernel's Publish:
// a person publishes through the tab's simulated login (personPublish),
// never through a kernel, so what reaches one is an agent's or a key's
// write, which names no person (demoSigningFor signs nothing for it).
func demoKernelSigner(context.Context, block.Kind) block.Signer { return block.SignerNone }

// demoPersonSigner is the signer of a version who signs through the
// simulated login.
func demoPersonSigner(who string) dashboard.DeclareSigner {
	return dashboard.DeclareSigner{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman, Source: "login"}
}

// signFor marks ans as signed by who's simulated login when who is a person:
// the ticket is the intent and the login is live for that intent.
// ponytail: the tab trusts its own simulated sign-in, as planClaim does.
func signFor(ans *dashboard.DeclareAnswer, who, intent string) {
	if !person(who) || ans.Plan == nil {
		return
	}
	ans.Signing, ans.Plan.Signer = demoSigningFor(who), demoPersonSigner(who)
	ans.SignTicket, ans.SignedIn = ans.Plan.IntentDigest, intent == ans.Plan.IntentDigest
}

// Plan implements dashboard.Declarer.
func (d *demoDeclarer) Plan(r *http.Request, w dashboard.DeclareWorkload, in dashboard.DeclareInput) (*dashboard.DeclareAnswer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id, ok := fleet.ParseExternalSubject(w.Key); ok {
		ans, _ := d.planClaim(d.who(r), id, in.ClaimInput, in.IntentDigest, w.View)
		return ans, nil
	}
	if w.Offering != "" {
		ans := planOffering(w, in.OfferingAcceptance)
		signFor(ans, d.who(r), in.IntentDigest)
		return ans, nil
	}
	ans := &dashboard.DeclareAnswer{Signing: demoSigningFor(d.who(r)), Write: dashboard.DeclareWrite{Available: true}}
	// A draft's requested ranges stay unknown unless the person accepts them.
	accept, from := in.Accept, (*demoDraft)(nil)
	if in.FromDraft != nil {
		if from = d.draft(w.Key, *in.FromDraft); from == nil {
			ans.Refusal = dashboard.Refused(refusal.New(refusal.DraftNotFound, dashboard.RequestPath, "The tag "+in.FromDraft.Tag+" is not a draft of "+w.Name+" with the digest shown"))
			return ans, nil
		}
	}
	if bad := notProposed(w, accept); bad != "" {
		ans.Refusal = dashboard.Refused(refusal.New(refusal.RangeNotProposed, dashboard.RequestPath, "the cluster read proposes no range for "+bad).WithCLI(demoCommand(w, nil, "")))
		return ans, nil
	}
	who := d.who(r)
	ans.Plan = demoPlan(w, accept, who, from)
	signFor(ans, who, in.IntentDigest)
	if w.Template == nil && person(who) && from != nil {
		ans.Plan.Notes[0] = "A draft is accepted only with a person's signature: Declare signs it as " + who
	}
	ans.Drafts, ans.DraftsTotal = d.views(w), len(d.drafts[w.Key])
	ans.Command = demoCommand(w, accept, ans.Plan.IntentDigest)
	if w.Template == nil {
		ans.PRCLI = demoCommand(w, accept, "") + " --pr"
	}
	if from != nil {
		ans.Command = demoCommand(w, nil, "") + " --from-draft " + from.tag
		for _, a := range accept {
			ans.Command += " --accept " + a
		}
		if w.Template == nil {
			ans.PRCLI = ans.Command + " --pr"
		}
	}
	return ans, nil
}

// Accept implements dashboard.Declarer: Save draft writes the next
// draft-<n>, unless the newest draft is this one again; a person signs a
// workload's declaration (sign) and anyone withdraws a draft (withdraw).
func (d *demoDeclarer) Accept(r *http.Request, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput) (*dashboard.DeclareAcceptAnswer, error) {
	ans, err := d.accept(r, w, in)
	if err != nil || ans == nil || ans.Refusal != nil || d.wrote == nil {
		return ans, err
	}
	return ans, d.wrote(acceptWrite(d.who(r), w, in, ans))
}

// acceptWrite is the one Audit log record an accept answered (R10-09, RC33): a claim, a declaration or an accepted
// offering signed, a draft saved or withdrawn, about the object its reference names at the version and digest it wrote
// (the Stripe ownership publish recorded nothing).
func acceptWrite(who string, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput, ans *dashboard.DeclareAcceptAnswer) demoWrite {
	repo, digest, _ := strings.Cut(ans.Published, "@")
	e := demoWrite{who: who, object: cmp.Or(path.Base(repo), w.Name), version: ans.Tag, digest: digest, action: "published", repo: "declared/" + cmp.Or(path.Base(repo), w.Name)}
	if _, ok := fleet.ParseExternalSubject(w.Key); ok {
		e.action = "claimed"
	}
	switch {
	case in.Mode == "withdraw":
		e.action, e.object = "withdrew the draft", w.Name
	case ans.Draft:
		e.action = "saved a draft of"
	}
	if e.digest == "" {
		e.digest = auditDemoDigest(w.Key + "#" + ans.Tag + "#" + e.action)
	}
	return e
}

func (d *demoDeclarer) accept(r *http.Request, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput) (*dashboard.DeclareAcceptAnswer, error) {
	if id, ok := fleet.ParseExternalSubject(w.Key); ok {
		return d.acceptClaim(d.who(r), id, in, w.View)
	}
	if w.Offering != "" {
		return d.acceptOffering(w, in, d.who(r))
	}
	who := d.who(r)
	if in.Mode == "withdraw" {
		return d.withdraw(w, in.FromDraft), nil
	}
	if in.Mode == "sign" && person(who) {
		return d.sign(r, w, in, who)
	}
	if in.Mode != "draft" || in.FromDraft != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.NotAllowed, dashboard.RequestPath, "you cannot sign here: "+demoNoSignIn).WithCLI(demoCommand(w, in.Accept, in.IntentDigest)))}, nil
	}
	p, err := d.Plan(r, w, dashboard.DeclareInput{ServiceKey: in.ServiceKey, Accept: in.Accept})
	if err != nil || p.Refusal != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: p.Refusal}, err
	}
	if p.Plan.IntentDigest != in.IntentDigest {
		return &dashboard.DeclareAcceptAnswer{Plan: p, Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", in.IntentDigest, p.Plan.IntentDigest))}, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	list := d.drafts[w.Key]
	accept := slices.Sorted(slices.Values(in.Accept))
	if n := len(list); n > 0 && list[n-1].onBehalfOf == who && slices.Equal(list[n-1].accept, accept) {
		return draftAnswer(w, list[n-1]), nil
	}
	dr := demoDraft{tag: fmt.Sprintf("draft-%d", len(list)+1), onBehalfOf: who, accept: accept}
	dr.digest = digestOf(dr.tag + "\n" + p.Plan.Contract.Text + p.Plan.Record.Text)
	d.drafts[w.Key] = append(list, dr)
	return draftAnswer(w, dr), nil
}

// withdraw closes the draft ref names: it leaves the panel, and the
// workload stays inferred.
func (d *demoDeclarer) withdraw(w dashboard.DeclareWorkload, ref *dashboard.DraftRef) *dashboard.DeclareAcceptAnswer {
	d.mu.Lock()
	defer d.mu.Unlock()
	if ref == nil || d.draft(w.Key, *ref) == nil {
		tag := "the draft"
		if ref != nil {
			tag = ref.Tag
		}
		return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.DraftNotFound, dashboard.RequestPath, "The tag "+tag+" is not a draft of "+w.Name+" with the digest shown"))}
	}
	d.drafts[w.Key] = slices.DeleteFunc(d.drafts[w.Key], func(dr demoDraft) bool { return dr.tag == ref.Tag })
	return &dashboard.DeclareAcceptAnswer{Tag: ref.Tag, Draft: true}
}

// sign publishes the plan who reviewed as w's declared 0.1.0, signed by who
// through the simulated fresh login: the revision replaces the inferred
// service in the tab's fleet, the drafts it settles close, and nothing
// reaches a registry.
func (d *demoDeclarer) sign(r *http.Request, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput, who string) (*dashboard.DeclareAcceptAnswer, error) {
	p, err := d.Plan(r, w, dashboard.DeclareInput{ServiceKey: in.ServiceKey, Accept: in.Accept, FromDraft: in.FromDraft})
	if err != nil || p.Refusal != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: p.Refusal}, err
	}
	if w.Template != nil {
		// a service from a golden path: the tab answers what a real publish writes
		return signedAnswer(p.Plan, in.IntentDigest, p.Plan.Version), nil
	}
	if p.Plan.IntentDigest != in.IntentDigest {
		return &dashboard.DeclareAcceptAnswer{Plan: p, Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", in.IntentDigest, p.Plan.IntentDigest))}, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var from *demoDraft
	if in.FromDraft != nil {
		from = d.draft(w.Key, *in.FromDraft)
	}
	_, rec := demoPlanRecord(w, in.Accept, who, from)
	rev, err := declaredRevision(w, p.Plan.Contract.Text, rec, who)
	if err != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.ArgumentInvalid, dashboard.RequestPath, err.Error()).WithCLI(demoCommand(w, in.Accept, in.IntentDigest)))}, nil
	}
	d.declared[w.Key] = rev
	delete(d.drafts, w.Key)
	if err := d.refoldLocked(); err != nil {
		return nil, err
	}
	return &dashboard.DeclareAcceptAnswer{Published: rev.ResolvedRef, Tag: p.Plan.Version, Signed: true}, nil
}

// acceptFound declares the offering name a person offered from what Pacto found (the offer wizard's inferred start), its
// contract text and record, as acceptOffering does, and refolds the fleet: the tab's onFound (R17-12, RC101).
func (d *demoDeclarer) acceptFound(name, text, record, who string) (block.Ref, error) {
	rev, err := acceptedOffering(name, text, record, who)
	if err != nil {
		return block.Ref{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.declared["offering:"+name] = rev
	return refOf(rev), d.refoldLocked()
}

// declaredRevision is w's contract text and record rec, declared by who, as
// the fleet reads it from the default registry: the record names the
// workload, so the fleet lists one service and records that it replaced the
// inferred one (as demoHandover does).
func declaredRevision(w dashboard.DeclareWorkload, text string, rec *contract.InferredRecord, who string) (fleet.RawRevision, error) {
	decl := rec.Declaration
	decl.State, decl.OnBehalfOf = contract.DeclarationDeclared, ""
	decl.Asker = contract.InferredSigner{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman}
	decl.Accepted, decl.Requested = decl.Requested, nil
	return revisionOf(w.Name, text, string(rec.Marshal()), who)
}

// acceptedOffering is the first revision of the offering name a person
// accepted: the planned contract in the platform domain, the provisioning
// schema of the resource Pacto found and the inferred record signed by who,
// as demoDeclaredObjectstore builds objectstore.
func acceptedOffering(name, text, record, who string) (fleet.RawRevision, error) {
	i := slices.IndexFunc(demoFoundXRDs(), func(x demoXRD) bool { return x.slug == name })
	if i < 0 {
		return fleet.RawRevision{}, fmt.Errorf("no resource %s was found running", name)
	}
	if _, err := contract.ParseInferredRecord(askedBy(record, who)); err != nil {
		return fleet.RawRevision{}, err
	}
	var v map[string]any
	if err := yaml.Unmarshal([]byte(text), &v); err != nil {
		return fleet.RawRevision{}, err
	}
	if svc, ok := v["service"].(map[string]any); ok && svc["domain"] == nil {
		svc["domain"] = "platform"
	}
	raw, err := yaml.Marshal(v)
	if err != nil {
		return fleet.RawRevision{}, err
	}
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: raw}, demoOfferingSchema: {Data: []byte(demoFoundXRDs()[i].schema())},
		contract.InferredRecordFile: {Data: askedBy(record, who)}})
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, name, b.Contract.Service.Version),
		ResolvedRef: demoRegistry + name + "@" + h, Digest: h,
		Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified},
			Signers: []fleet.VerifiedSigner{{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman}},
			Source:  "local", CheckedAt: demoNow()}}, nil
}

// askedBy is the planned inferred record text with who as its asker: the
// plan names no signer until a person signs it.
func askedBy(text, who string) []byte {
	var v map[string]any
	if yaml.Unmarshal([]byte(text), &v) != nil {
		return []byte(text)
	}
	if d, ok := v["declaration"].(map[string]any); ok {
		d["asker"] = map[string]any{"subject": who, "issuer": demoSignIssuer, "class": string(contract.SignerClassHuman)}
	}
	out, err := yaml.Marshal(v)
	if err != nil {
		return []byte(text)
	}
	return out
}

// revisionOf is the revision of name whose contract is text and whose
// inferred record is record, signed by who, as the fleet reads it from the
// default registry.
func revisionOf(name, text, record, who string) (fleet.RawRevision, error) {
	fsys := fstest.MapFS{"pacto.yaml": {Data: []byte(text)}, contract.InferredRecordFile: {Data: []byte(record)}}
	ct, doc, err := contract.ParseDocument([]byte(text))
	if err != nil {
		return fleet.RawRevision{}, fmt.Errorf("the planned contract of %s does not parse: %w", name, err)
	}
	h, err := lock.HashFS(fsys)
	if err != nil {
		return fleet.RawRevision{}, err
	}
	return fleet.RawRevision{
		Bundle: &contract.Bundle{Contract: ct, RawYAML: []byte(text), FS: fsys}, Document: doc,
		RequestedRef: requestedRef(demoRegistry, name, ct.Service.Version), ResolvedRef: demoRegistry + name + "@" + h, Digest: h,
		Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified},
			Signers: []fleet.VerifiedSigner{{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman}},
			Source:  "local", CheckedAt: demoNow()},
	}, nil
}

// acceptOffering accepts the inferred offering w: a person signs it with
// the simulated login, and the offering's first revision joins the fleet the
// tab reads, so Offerings lists it at once; a person off its owning team
// saves a draft that team reviews.
func (d *demoDeclarer) acceptOffering(w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput, who string) (*dashboard.DeclareAcceptAnswer, error) {
	a := planOffering(w, in.OfferingAcceptance)
	switch {
	case a.Refusal != nil:
		return &dashboard.DeclareAcceptAnswer{Refusal: a.Refusal}, nil
	case in.Mode == "sign" && person(who):
		ans := signedAnswer(a.Plan, in.IntentDigest, a.Plan.Version)
		if ans.Refusal != nil {
			return ans, nil
		}
		rev, err := acceptedOffering(w.Name, a.Plan.Contract.Text, a.Plan.Record.Text, who)
		if err != nil {
			return nil, err
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		d.declared[w.Key] = rev
		// the answer names the revision the fleet now serves, as sign does: a digest of the plan text names nothing the
		// store holds, so the dashboard's read-back never found it and said not confirmed
		ans.Published = rev.ResolvedRef
		return ans, d.refoldLocked()
	case in.Mode == "draft" && in.FromDraft == nil:
		// R8-11 (RC02): a person off the owning team sends the acceptance as a draft its team reviews, as the plan the
		// Review showed said, so the pre-check and the send are the same answer
		if a.Plan.IntentDigest != in.IntentDigest {
			return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", in.IntentDigest, a.Plan.IntentDigest))}, nil
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		list := d.drafts[w.Key]
		if n := len(list); n > 0 && list[n-1].onBehalfOf == who {
			return draftAnswer(w, list[n-1]), nil
		}
		dr := demoDraft{tag: fmt.Sprintf("draft-%d", len(list)+1), onBehalfOf: who}
		dr.digest = digestOf(dr.tag + "\n" + a.Plan.Contract.Text + a.Plan.Record.Text)
		d.drafts[w.Key] = append(list, dr)
		return draftAnswer(w, dr), nil
	}
	return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.NotAllowed, dashboard.RequestPath, "you cannot sign here: "+demoNoSignIn).WithCLI(a.Command))}, nil
}

// signedAnswer is plan published at version, signed by the person's
// simulated login, when it is still the plan they reviewed. Nothing reaches a
// registry: the tab answers what a real publish writes.
func signedAnswer(plan *dashboard.DeclarePlan, intent, version string) *dashboard.DeclareAcceptAnswer {
	if plan.IntentDigest != intent {
		return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", intent, plan.IntentDigest))}
	}
	return &dashboard.DeclareAcceptAnswer{Published: plan.BundleRepo + "@" + digestOf(plan.Contract.Text+plan.Record.Text), Tag: version, Signed: true}
}

func draftAnswer(w dashboard.DeclareWorkload, dr demoDraft) *dashboard.DeclareAcceptAnswer {
	repo := demoDeclareRegistry + "/" + w.Name
	cmd := "pacto block plan service --start workload:" + w.Name + " --registry " + demoDeclareRegistry
	if w.Template != nil {
		cmd = templateCommand(w, "")
	}
	return &dashboard.DeclareAcceptAnswer{Published: repo + "@" + dr.digest, Tag: dr.tag, Draft: true, Command: cmd + " --from-draft " + dr.tag}
}

// demoAcceptPlan is the demo's plan for "Accept all proposed ranges": the
// cluster read proposes ranges only for inferred workloads, which have no
// published version to attach an acceptance to, so a declared service
// answers that nothing is proposed, with the command a person runs against
// a real registry. It never signs and never writes.
func demoAcceptPlan(_ context.Context, _ fleet.ServiceKey, rev *fleet.ContractRevision, _ string) (dashboard.AcceptPlanAnswer, error) {
	return dashboard.AcceptPlanAnswer{Refusal: dashboard.AcceptRefused(nothingProposed(rev.Contract.Service.Name))}, nil
}

// nothingProposed is the demo's one answer to accepting proposed ranges for
// the service name, the plan's and the execution's alike.
func nothingProposed(name string) *refusal.Refusal {
	return refusal.New(refusal.AcceptNothingProposed, "service", "The service "+name+" proposes no range to accept: the demo publishes no inferred record").
		WithCLI("pacto block plan service/" + contract.OCIScheme + demoDeclareRegistry + "/" + name + " --proposed")
}

// AcceptOffer implements dashboard.Declarer: the demo plans no
// acceptances, and nobody signs.
func (*demoDeclarer) AcceptOffer(*http.Request, string) dashboard.AcceptExecuteOffer {
	return dashboard.AcceptExecuteOffer{Signing: demoSigning(), Write: dashboard.DeclareWrite{Available: true}}
}

// AcceptRanges implements dashboard.Declarer: the demo proposes no ranges,
// so carrying an acceptance out answers what its plan answers.
func (*demoDeclarer) AcceptRanges(_ *http.Request, t dashboard.AcceptTarget, _ dashboard.AcceptExecuteInput) (*dashboard.AcceptExecuteAnswer, error) {
	name := t.Key
	if t.Rev != nil && t.Rev.Contract != nil {
		name = t.Rev.Contract.Service.Name
	}
	return &dashboard.AcceptExecuteAnswer{Refusal: dashboard.Refused(nothingProposed(name))}, nil
}

// draft is the draft of key named by ref, nil when its tag or digest moved.
func (d *demoDeclarer) draft(key string, ref dashboard.DraftRef) *demoDraft {
	for i, dr := range d.drafts[key] {
		if dr.tag == ref.Tag && dr.digest == ref.Digest {
			return &d.drafts[key][i]
		}
	}
	return nil
}

// views are w's drafts as the panel lists them, newest first, at most 20.
func (d *demoDeclarer) views(w dashboard.DeclareWorkload) []dashboard.DeclareDraft {
	var out []dashboard.DeclareDraft
	list := d.drafts[w.Key]
	for i := len(list) - 1; i >= 0 && len(out) < 20; i-- {
		dr := list[i]
		v := dashboard.DeclareDraft{Tag: dr.tag, Digest: dr.digest, State: contract.DeclarationDraft,
			Asker: unsignedAsker, OnBehalfOf: dr.onBehalfOf, Requested: requested(dr.accept, demoProposals[w.Name])}
		if dr.signer != nil {
			v.Asker, v.Signed = *dr.signer, true
		}
		out = append(out, v)
	}
	return out
}

// unsignedAsker is the asker of an unsigned draft: nobody, as an agent.
var unsignedAsker = contract.InferredSigner{Issuer: "none", Class: contract.SignerClassAgent}

// notProposed is the first of accept the cluster read proposes no range
// for, "" when it proposes one for each.
func notProposed(w dashboard.DeclareWorkload, accept []string) string {
	fields := demoFields(w, nil)
	for _, a := range accept {
		if !slices.ContainsFunc(demoProposals[w.Name], func(p demoProposal) bool { return p.dependency == a && p.proposed != "" }) &&
			!slices.ContainsFunc(fields, func(f dashboard.DeclareField) bool { return f.Field == a }) {
			return a
		}
	}
	return ""
}

// demoFields are the owner and domain the demo's Backstage catalog reports
// for w, as the service fields its plan proposes, each accepted when accept
// names it.
func demoFields(w dashboard.DeclareWorkload, accept []string) []dashboard.DeclareField {
	var out []dashboard.DeclareField
	for _, f := range []struct {
		field string
		fact  *fleet.InferredFact
	}{{"service.owner", w.Owner}, {"service.domain", w.Domain}} {
		if f.fact != nil {
			out = append(out, dashboard.DeclareField{Field: f.field, Value: f.fact.Value, Source: strings.TrimSpace(f.fact.Source + " " + f.fact.Where),
				Accepted: slices.Contains(accept, f.field)})
		}
	}
	return out
}

// requested are the accepted ranges as "<dependency> <range>".
func requested(accept []string, props []demoProposal) []string {
	var out []string
	for _, p := range props {
		if slices.Contains(accept, p.dependency) {
			out = append(out, p.dependency+" "+p.proposed)
		}
	}
	return out
}

// demoCommand is the pacto block command a person runs for w with accept and
// intent: a golden path is a pacto block command on its template.
func demoCommand(w dashboard.DeclareWorkload, accept []string, intent string) string {
	if w.Template != nil {
		return templateCommand(w, intent)
	}
	verb := "plan"
	if intent != "" {
		verb = "publish"
	}
	cmd := "pacto block " + verb + " service --start workload:" + w.Name + " --namespace " + w.Namespace + " --registry " + demoDeclareRegistry
	for _, a := range accept {
		cmd += " --accept " + a
	}
	if intent != "" {
		cmd += " --intent " + intent
	}
	return cmd
}

// templateCommand is the pacto block command that plans accepting the
// template w as a golden path, or with intent publishes it. A template is
// read from the catalog: the real CLI needs its URL.
func templateCommand(w dashboard.DeclareWorkload, intent string) string {
	verb := "plan"
	if intent != "" {
		verb, intent = "publish", " --intent "+intent
	}
	return "pacto block " + verb + " golden-path/" + w.Name + " --start inferred:" + strings.TrimPrefix(w.Key, "template:") +
		" --backstage-url " + demoBackstageBase + " --registry " + demoDeclareRegistry + intent
}

// clusterReadAt is when the plan says the cluster was read: the start of the
// demo's day, so a plan, its intent digest and its command stay the same
// across loads of the same day.
// ponytail: day-granular; read the target snapshot's own time if the demo ever records one.
func clusterReadAt() time.Time { return demoNow().Truncate(24 * time.Hour) }

func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// demoPlan is what declaring w would publish with accept, as a draft for
// who: version 0.1.0 with no deploy artifact, one range per proposal, and
// from's digest folded into the intent when a draft is being accepted.
func demoPlan(w dashboard.DeclareWorkload, accept []string, who string, from *demoDraft) *dashboard.DeclarePlan {
	if w.Template != nil {
		return demoTemplatePlan(w, who)
	}
	p, _ := demoPlanRecord(w, accept, who, from)
	return p
}

// demoPlanRecord is demoPlan of a workload and the record it writes.
func demoPlanRecord(w dashboard.DeclareWorkload, accept []string, who string, from *demoDraft) (*dashboard.DeclarePlan, *contract.InferredRecord) {
	props := demoProposals[w.Name]
	var b strings.Builder
	fmt.Fprintf(&b, "pactoVersion: %q\nservice:\n  name: %s\n  version: 0.1.0\n", contract.Current(), w.Name)
	fields := demoFields(w, accept)
	for _, f := range fields {
		switch {
		case !f.Accepted:
		case f.Field == "service.domain":
			fmt.Fprintf(&b, "  domain: %s\n", f.Value)
		default:
			kind, name, _ := strings.Cut(f.Value, ":")
			fmt.Fprintf(&b, "  owner:\n    %s: %s\n", kind, name)
		}
	}
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat,
		Inputs: contract.InferredInputs{Pacto: "4.6.0", Discovery: "1",
			Cluster: &contract.InferredClusterInput{AsOf: clusterReadAt().Format(time.RFC3339), Object: w.Namespace + "/" + w.Kind + "/" + w.Name, CallWindow: "24h"}},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDraft, Asker: unsignedAsker, OnBehalfOf: who,
			InferredFrom: fleet.K8sCaller("", w.Namespace, w.Kind, w.Name), Cluster: w.Cluster},
	}
	// ponytail: the demo's one GitOps repository answers; the real ladder is app.PlanDeclare's.
	if len(w.Repositories) == 1 {
		rec.Declaration.Repository = &contract.InferredSourceRepository{URL: w.Repositories[0].URL, Rung: contract.RepositoryRungGitOps,
			Folder: path.Clean(w.Repositories[0].Path), FolderRung: contract.RepositoryRungGitOps}
	}
	plan := &dashboard.DeclarePlan{Service: w.Name, Version: "0.1.0", BundleRepo: demoDeclareRegistry + "/" + w.Name, State: contract.DeclarationDraft,
		InferredFrom: rec.Declaration.InferredFrom, Cluster: w.Cluster, Deploy: "none", Repository: rec.Declaration.Repository, Fields: fields,
		Signer: dashboard.DeclareSigner{Class: contract.SignerClassAgent, Source: "none", Why: demoNoSignIn}}
	if len(props) > 0 {
		b.WriteString("dependencies:\n")
	}
	for _, p := range props {
		field := "dependencies[" + p.dependency + "].compatibility"
		rng, ok := "unknown", slices.Contains(accept, p.dependency)
		if ok {
			rng = p.proposed
			rec.Declaration.Requested = append(rec.Declaration.Requested, contract.InferredAcceptance{Field: field, Range: p.proposed})
		}
		fmt.Fprintf(&b, "- name: %s\n  ref: %s%s\n  required: true\n  compatibility: %s\n", p.dependency, demoRegistry, p.dependency, rng)
		source := "cluster:fleet reported versions " + p.observed
		if p.observed == "" {
			source = "cluster:runtime calls from " + rec.Inputs.Cluster.Object // a call, and no version to propose from
		}
		rec.Fields = append(rec.Fields, contract.Inferred{Field: field, Value: "compatibility unknown", Proposed: p.proposed,
			Source: source, Confidence: contract.ConfidenceLikely,
			AsOf: rec.Inputs.Cluster.AsOf, Completeness: contract.CoveragePartial})
		plan.Ranges = append(plan.Ranges, dashboard.DeclareRange{Dependency: p.dependency, Compatibility: rng, Proposed: p.proposed, Observed: p.observed, Accepted: ok})
	}
	plan.Contract, plan.Record = dashboard.NewDeclareText([]byte(b.String())), dashboard.NewDeclareText(rec.Marshal())
	intent := plan.Contract.Text + plan.Record.Text
	if from != nil {
		intent += from.digest
		plan.Notes = []string{"A draft is accepted only with a person's signature: run the command in a terminal where you sign in"}
		for _, r := range requested(from.accept, props) {
			plan.Notes = append(plan.Notes, "requested by the draft: "+r+"; it stays unknown unless you accept it")
		}
	}
	plan.ClusterAsOf = rec.Inputs.Cluster.AsOf
	plan.IntentDigest = digestOf(intent)
	return plan, rec
}

// demoTemplatePlan is what accepting the golden path w names would publish,
// as a draft for who: a contract-only 2.5 golden path at version 0.1.0 that
// infers nothing and reads no cluster.
func demoTemplatePlan(w dashboard.DeclareWorkload, who string) *dashboard.DeclarePlan {
	t := w.Template
	text := fmt.Sprintf("pactoVersion: \"2.5\"\nservice:\n  name: %s\n  version: 0.1.0\n", t.Name)
	if t.Summary != "" {
		text += fmt.Sprintf("  summary: %q\n", t.Summary)
	}
	text += "  template: {}\n"
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0"}, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDraft, Asker: unsignedAsker, OnBehalfOf: who}}
	plan := &dashboard.DeclarePlan{Service: t.Name, Version: "0.1.0", BundleRepo: demoDeclareRegistry + "/" + t.Name, State: contract.DeclarationDraft,
		Deploy: "none", Ranges: []dashboard.DeclareRange{}, Signer: dashboard.DeclareSigner{Class: contract.SignerClassAgent, Source: "none", Why: demoNoSignIn},
		Notes: []string{"drafted from " + t.Entity + " in " + t.From,
			"the golden path holds the contract only: Backstage keeps the template's steps and skeleton; open it there to scaffold code"}}
	if t.OwnerKey != "" {
		plan.Notes = append(plan.Notes, "Backstage names "+t.OwnerKey+" as owner: declare service.owner in a later version")
	}
	plan.Contract, plan.Record = dashboard.NewDeclareText([]byte(text)), dashboard.NewDeclareText(rec.Marshal())
	plan.IntentDigest = digestOf(plan.Contract.Text + plan.Record.Text)
	return plan
}
