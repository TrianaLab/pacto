package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// demoSignIssuer issues the demo's simulated sign-in, the one a person
// signs a claim with in the tab.
const demoSignIssuer = "https://login.demo.pacto.local"

// demoClaimNoDraft is why the demo saves no claim draft.
const demoClaimNoDraft = "the demo claims an external system only with a person's simulated sign-in"

// demoClaimPolicy is what the demo leaves out of a claim's owner rule.
const demoClaimPolicy = "The demo has no owner policy: on a cluster only a default approver of the installation's owner policy sets an external system's first owner"

// demoClaim is the claim of one external system signed in this tab: its
// owner, service name and version, its pacto.yaml (text) and the other files
// of the contract it continues, the note that says it migrates that
// contract ("" for none) and the revision the fleet reads.
type demoClaim struct {
	owner, name, version string
	text, note           string
	files                map[string][]byte
	rev                  fleet.RawRevision
}

// newClaim is the claim of id for in.Owner, by the rule the server's claim
// path follows (fleet.ClaimName, fleet.ContinueClaim): under the contract
// that already stands for id in view, continuing its series from its newest
// revision (or from the tab's own earlier claim under that name), else under
// id's own name as the first version of its own series.
func (d *demoDeclarer) newClaim(id fleet.ExternalKey, in dashboard.ClaimInput, view *fleet.Query) (demoClaim, error) {
	snap := snapshotOf(view)
	name := cmp.Or(in.Name, snap.ClaimName(id))
	base := standingBundle(snap, d.bundle, id, name)
	if prev := d.claims[id]; prev.rev.Bundle != nil && prev.name == name {
		base = prev.rev.Bundle // the tab's own claim is the newest revision of the series
	}
	if base == nil {
		c := demoClaim{owner: in.Owner, name: name, version: contract.FirstDeclaredVersion}
		c.text = fmt.Sprintf("pactoVersion: %q\nservice:\n  name: %q\n  version: %q\n  external: %q\n  owner:\n    team: %q\n", contract.Current(), c.name, c.version, string(id), c.owner)
		return c, nil
	}
	return continueClaim(base, id, name, in.Owner)
}

// snapshotOf is view's snapshot, read only; nil for no view.
func snapshotOf(view *fleet.Query) *fleet.FleetSnapshot {
	if view == nil {
		return nil
	}
	return view.SnapshotForSerialization()
}

// standingBundle is the newest bundle of the contract named name that
// stands for id in snap (fleet.FleetSnapshot.Standing), read through
// bundle; nil when name is no such contract or the tab cannot read it.
func standingBundle(snap *fleet.FleetSnapshot, bundle func(ref string) *contract.Bundle, id fleet.ExternalKey, name string) *contract.Bundle {
	svc := snap.Standing(id)
	if svc == nil || svc.Name != name || bundle == nil {
		return nil
	}
	if r := fleet.NewestRevision(snap, svc, nil); r != nil {
		return bundle(r.ResolvedRef)
	}
	return nil
}

// continueClaim is the claim of id under name for owner that continues
// base (fleet.ContinueClaim): its pacto.yaml at the next version, base's
// other files and the note that says it migrates base. A base the migration
// cannot raise is refused as the server refuses it.
func continueClaim(base *contract.Bundle, id fleet.ExternalKey, name, owner string) (demoClaim, error) {
	cc, err := fleet.ContinueClaim(context.Background(), base, id, contract.Owner{Team: owner}, demoNow())
	if err != nil {
		return demoClaim{}, refusal.New(refusal.BaselineNeedsMigration, dashboard.RequestPath, err.Error()+": migrate it and publish it first").WithCLI("pacto migrate <dir>")
	}
	raw, _ := contract.SetServiceVersion(cc.Raw, cc.Version) // ponytail: cc.Raw parsed as a contract
	files := adapterkit.FilesOf(contract.WithoutInferredRecord(base.FS))
	delete(files, contractFile)
	return demoClaim{owner: owner, name: name, version: cc.Version, note: cc.Note, text: string(raw), files: files}, nil
}

// claimPlan is the block plan of c, a claim of c.Start.External under
// c.Name, when c.Name is the contract standing for that system in q: it
// continues that contract's series (continueClaim), as the server's claim
// path does. ok is false for any other name, whose claim starts its own
// series (demoNewService).
func claimPlan(c block.Change, q *fleet.Query, bundle func(ref string) *contract.Bundle) (block.Plan, bool, error) {
	id := fleet.ExternalKey(c.Start.External.Identity)
	base := standingBundle(snapshotOf(q), bundle, id, c.Name)
	switch {
	case base == nil:
		return block.Plan{}, false, nil
	case c.Owner == "":
		return block.Plan{}, true, refusal.New(refusal.OwnerRequired, "owner", "Claiming "+string(id)+" names its owner: set the owner team.")
	}
	cl, err := continueClaim(base, id, c.Name, c.Owner)
	if err != nil {
		return block.Plan{}, true, err
	}
	files := maps.Clone(cl.files)
	files[contractFile] = []byte(cl.text)
	return block.Plan{Name: c.Name, Declarations: files[contractFile], Files: files, IntentDigest: filesDigest(files)}, true, nil
}

// person reports whether who signs as a person: an agent's service account
// writes drafts only.
func person(who string) bool { return who != "" && !strings.HasPrefix(who, "system:serviceaccount:") }

// planClaim is what claiming id for in.Owner would publish, signed by who
// through the simulated fresh login, over the viewer's fleet view; back from
// it intent is the plan the login was started for. The second result is the
// claim to record.
func (d *demoDeclarer) planClaim(who string, id fleet.ExternalKey, in dashboard.ClaimInput, intent string, view *fleet.Query) (*dashboard.DeclareAnswer, demoClaim) {
	ans := &dashboard.DeclareAnswer{Write: dashboard.DeclareWrite{Available: true}, NoDraft: demoClaimNoDraft,
		Signing: dashboard.DeclareSigning{Mode: "none", Reason: who + " is an agent: an agent writes drafts and a person signs a claim"}}
	if person(who) {
		ans.Signing = dashboard.DeclareSigning{Mode: "fresh-login", Identity: who}
	}
	if in.Owner == "" {
		ans.Refusal = dashboard.Refused(refusal.New(refusal.OwnerRequired, dashboard.RequestPath, "Name the team that owns "+string(id)+".").WithCLI("pacto block plan service --start external:" + string(id) + " --owner <team> --registry " + demoDeclareRegistry))
		return ans, demoClaim{}
	}
	c, err := d.newClaim(id, in, view)
	if r := (*refusal.Refusal)(nil); errors.As(err, &r) { // continueClaim refuses with a refusal only
		ans.Refusal = dashboard.Refused(r)
		return ans, demoClaim{}
	}
	prev := d.claims[id]
	unchanged := prev.rev.Bundle != nil && prev.owner == c.owner && prev.name == c.name
	if unchanged {
		c = prev // the same claim again plans the version it already is
	}
	rec := claimRecord(id, who)
	p := &dashboard.DeclarePlan{Service: c.name, Version: c.version, BundleRepo: demoDeclareRegistry + "/" + c.name, State: contract.DeclarationDeclared,
		InferredFrom: contract.ExternalInferredFrom(string(id)), Deploy: "none", Ranges: []dashboard.DeclareRange{}, Owner: c.owner,
		Signer:     dashboard.DeclareSigner{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman, Source: "login"},
		PolicyNote: demoClaimPolicy, Contract: dashboard.NewDeclareText([]byte(c.text)), Record: dashboard.NewDeclareText(rec.Marshal())}
	if c.note != "" {
		p.Notes = []string{c.note}
	}
	p.IntentDigest = digestOf(p.Contract.Text + p.Record.Text)
	if unchanged {
		p.Unchanged = prev.version
	}
	ans.Plan = p
	subject := "service"
	if in.Name != "" || c.name != id.ServiceName() {
		subject += "/" + c.name // a standing contract's name, as the server's claim command names it
	}
	ans.Command = "pacto block publish " + subject + " --start external:" + string(id) + " --owner " + c.owner
	ans.Command += " --registry " + demoDeclareRegistry + " --intent " + p.IntentDigest
	if ans.Signing.Mode == "fresh-login" {
		// ponytail: the tab trusts its own simulated sign-in, so the ticket is the intent.
		ans.SignTicket, ans.SignedIn = p.IntentDigest, intent == p.IntentDigest
	}
	return ans, c
}

// acceptClaim publishes the claim plan who reviewed, signed by who: the
// claimed revision joins the tab's fleet and nothing reaches a registry.
func (d *demoDeclarer) acceptClaim(who string, id fleet.ExternalKey, in dashboard.DeclareAcceptInput, view *fleet.Query) (*dashboard.DeclareAcceptAnswer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	ans, c := d.planClaim(who, id, in.ClaimInput, in.IntentDigest, view)
	switch {
	case in.Mode != "sign" || in.FromDraft != nil:
		return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.DraftNotOffered, dashboard.RequestPath, demoClaimNoDraft).WithCLI(ans.Command))}, nil
	case !person(who):
		return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.NotAllowed, dashboard.RequestPath, ans.Signing.Reason).WithCLI(ans.Command))}, nil
	case ans.Refusal != nil:
		return &dashboard.DeclareAcceptAnswer{Refusal: ans.Refusal}, nil
	case ans.Plan.IntentDigest != in.IntentDigest:
		return &dashboard.DeclareAcceptAnswer{Plan: ans, Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", in.IntentDigest, ans.Plan.IntentDigest))}, nil
	case ans.Plan.Unchanged != "":
		return &dashboard.DeclareAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.AlreadyDeclared, dashboard.RequestPath, "The service "+string(id)+" is already claimed for "+c.owner+" at "+ans.Plan.Unchanged+": nothing changed"))}, nil
	}
	rev := claimRevision(id, c, who)
	c.rev = rev
	d.claims[id] = c
	if err := d.refoldLocked(); err != nil {
		return nil, err
	}
	return &dashboard.DeclareAcceptAnswer{Published: ans.Plan.BundleRepo + "@" + rev.Digest, Tag: c.version, Signed: true}, nil
}

// refoldLocked refolds the fleet with every revision the tab signed: its
// claims, then its declarations, each in key order. d.mu is held.
func (d *demoDeclarer) refoldLocked() error {
	if d.claimed == nil {
		return nil
	}
	revs := []fleet.RawRevision{}
	for _, k := range slices.Sorted(maps.Keys(d.claims)) {
		revs = append(revs, d.claims[k].rev)
	}
	for _, k := range slices.Sorted(maps.Keys(d.declared)) {
		revs = append(revs, d.declared[k])
	}
	return d.claimed(revs)
}

// claimRecord is the pacto.inferred.yaml of a claim of id declared by who:
// a record naming external:<id>.
func claimRecord(id fleet.ExternalKey, who string) *contract.InferredRecord {
	return &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0"},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker:        contract.InferredSigner{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman},
			InferredFrom: contract.ExternalInferredFrom(string(id))}}
}

// claimRevision is claim c of id as the fleet reads it from the default
// registry, its signature checked as who's.
func claimRevision(id fleet.ExternalKey, c demoClaim, who string) fleet.RawRevision {
	text := c.text
	fsys := fstest.MapFS{"pacto.yaml": {Data: []byte(text)}, contract.InferredRecordFile: {Data: claimRecord(id, who).Marshal()}}
	for path, data := range c.files {
		fsys[path] = &fstest.MapFile{Data: data}
	}
	ct, doc, err := contract.ParseDocument([]byte(text))
	if err != nil {
		panic(err) // quoted values the route's patterns checked
	}
	h, err := lock.HashFS(fsys)
	if err != nil {
		panic(err) // an in-memory FS
	}
	return fleet.RawRevision{
		Bundle: &contract.Bundle{Contract: ct, RawYAML: []byte(text), FS: fsys}, Document: doc,
		RequestedRef: requestedRef(demoRegistry, c.name, c.version), ResolvedRef: demoRegistry + c.name + "@" + h, Digest: h,
		Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified},
			Signers: []fleet.VerifiedSigner{{Subject: who, Issuer: demoSignIssuer, Class: contract.SignerClassHuman}},
			Source:  "local", CheckedAt: demoNow()},
	}
}
