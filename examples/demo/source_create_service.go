package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/shellquote"
)

// demoPathConfigurations names the configuration of the demo's golden path
// that consumes each offering; an added offering is configured under its own
// name. ponytail: the one demo path; the real planner reads the path's
// contract (app.PlanDeclare).
var demoPathConfigurations = map[string]string{"postgresql": "database"}

// demoCreator is the demo's dashboard.ServiceCreator, held in the tab: it
// plans creating a service from the demo's golden path into
// demo.pacto.local/<name>, checks each offering value against the
// consumable offering's closed schema, nobody signs and Save draft keeps a
// draft-<n> per service in memory. Nothing reaches a registry.
type demoCreator struct {
	who func(*http.Request) string
	// tab folds what a person signs into the fleet the tab reads, as every
	// other publish does (tabPublished.fold); nil folds nothing (a test's
	// creator).
	tab    *tabPublished
	mu     sync.Mutex
	drafts map[string][]demoDraft // per created service name, oldest first
}

func newDemoCreator(who func(*http.Request) string) *demoCreator {
	return &demoCreator{who: who, drafts: map[string][]demoDraft{}}
}

// CanWrite implements dashboard.ServiceCreator: the demo saves drafts in the tab.
func (*demoCreator) CanWrite() bool { return true }

// Plan implements dashboard.ServiceCreator.
func (c *demoCreator) Plan(r *http.Request, p dashboard.CreateServicePath, in dashboard.CreateServiceInput) (*dashboard.CreateServiceAnswer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.plan(c.who(r), p, in), nil
}

func (c *demoCreator) plan(who string, p dashboard.CreateServicePath, in dashboard.CreateServiceInput) *dashboard.CreateServiceAnswer {
	list, providers := demoConsumable(p.View)
	ans := &dashboard.CreateServiceAnswer{Signing: demoSigningFor(who), Write: dashboard.DeclareWrite{Available: true}, Offerings: demoOfferingViews(providers, p.Requests)}
	initCLI := demoInitCLI(p, in)
	repo := cmp.Or(in.Repository, demoDeclareRegistry+"/"+in.Name)
	if !strings.HasPrefix(repo, demoDeclareRegistry+"/") || repo[strings.LastIndex(repo, "/")+1:] != in.Name {
		ans.Refusal = dashboard.Refused(refusal.New(refusal.RepositoryOutsideRegistry, dashboard.RequestPath, "The repository "+repo+" is not a repository of "+in.Name+" under "+demoDeclareRegistry).WithCLI(initCLI))
		return ans
	}
	if p.View.SnapshotForSerialization().Services[fleet.NewServiceKey(in.Name)] != nil {
		// as the real create answers a name a published version holds
		ans.Refusal = dashboard.Refused(refusal.New(refusal.ServiceExists, in.Name, "The name "+in.Name+" is already taken in this registry: pick another name, or adopt your own service with pacto block plan service --start workload:<name>"))
		return ans
	}
	var from *demoDraft
	if in.FromDraft != nil {
		if from = c.draft(in.Name, *in.FromDraft); from == nil {
			ans.Refusal = dashboard.Refused(refusal.New(refusal.DraftNotFound, dashboard.RequestPath, "The tag "+in.FromDraft.Tag+" is not a draft of "+in.Name+" with the digest shown"))
			return ans
		}
	}
	partial := list.Meta.Completeness != fleet.CompletenessComplete
	if ans.Refusals = demoCreateRefusals(p, in, providers, partial, initCLI); len(ans.Refusals) > 0 {
		return ans
	}
	ans.Plan = demoCreatePlan(who, p, in, repo, initCLI, from, providers)
	if person(who) {
		// a person signs with the tab's simulated login (demoSigningFor); the ticket is the intent
		ans.Plan.Signer, ans.Plan.State = demoPersonSigner(who), contract.DeclarationDeclared
		ans.SignTicket, ans.SignedIn = ans.Plan.IntentDigest, in.IntentDigest == ans.Plan.IntentDigest
	}
	ans.Plan.ConsumableAsOf, ans.Plan.ConsumableCompleteness = list.Meta.AsOf.UTC().Format(time.RFC3339), string(list.Meta.Completeness)
	ans.Drafts, ans.DraftsTotal = c.views(in.Name), len(c.drafts[in.Name])
	return ans
}

// Accept implements dashboard.ServiceCreator: Save draft writes the next
// draft-<n>, unless the newest draft is this plan again; nobody signs.
func (c *demoCreator) Accept(r *http.Request, p dashboard.CreateServicePath, in dashboard.CreateServiceAcceptInput) (*dashboard.CreateServiceAcceptAnswer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	who := c.who(r)
	if in.Mode == "sign" && person(who) {
		plan := in.CreateServiceInput
		plan.IntentDigest = ""
		ans := c.plan(who, p, plan)
		switch {
		case ans.Plan == nil:
			return &dashboard.CreateServiceAcceptAnswer{Refusal: ans.Refusal, Refusals: ans.Refusals}, nil
		case ans.Plan.IntentDigest != in.IntentDigest:
			return &dashboard.CreateServiceAcceptAnswer{Plan: ans, Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", in.IntentDigest, ans.Plan.IntentDigest))}, nil
		}
		if err := c.fold(in.Name, ans.Plan.Contract.Text, who); err != nil {
			return nil, err
		}
		return &dashboard.CreateServiceAcceptAnswer{Published: ans.Plan.BundleRepo + "@" + digestOf(ans.Plan.Contract.Text), Tag: ans.Plan.Version, Signed: true,
			InitCLI: ans.Plan.InitCLI, Files: []dashboard.CreateServiceFile{{Path: "pacto.yaml", DeclareText: ans.Plan.Contract}}, FilesTotal: 1}, nil
	}
	if in.Mode != "draft" || in.FromDraft != nil {
		return &dashboard.CreateServiceAcceptAnswer{Refusal: dashboard.Refused(refusal.New(refusal.NotAllowed, dashboard.RequestPath, "you cannot sign here: "+demoNoSignIn).WithCLI(demoInitCLI(p, in.CreateServiceInput)))}, nil
	}
	plan := in.CreateServiceInput
	plan.IntentDigest = ""
	ans := c.plan(who, p, plan)
	if ans.Plan == nil {
		return &dashboard.CreateServiceAcceptAnswer{Refusal: ans.Refusal, Refusals: ans.Refusals}, nil
	}
	if ans.Plan.IntentDigest != in.IntentDigest {
		return &dashboard.CreateServiceAcceptAnswer{Plan: ans, Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", in.IntentDigest, ans.Plan.IntentDigest))}, nil
	}
	list := c.drafts[in.Name]
	if n := len(list); n > 0 && list[n-1].onBehalfOf == who && list[n-1].intent == in.IntentDigest {
		return createdDraftAnswer(ans.Plan.BundleRepo, list[n-1]), nil
	}
	dr := demoDraft{tag: fmt.Sprintf("draft-%d", len(list)+1), onBehalfOf: who, intent: in.IntentDigest}
	dr.digest = digestOf(dr.tag + "\n" + ans.Plan.Contract.Text)
	c.drafts[in.Name] = append(list, dr)
	return createdDraftAnswer(ans.Plan.BundleRepo, dr), nil
}

// fold folds the first revision of name, its contract text signed by who,
// into the fleet the tab reads, so search, Home and its page find it at once.
func (c *demoCreator) fold(name, text, who string) error {
	if c.tab == nil {
		return nil
	}
	rev, err := requestRevision(block.Plan{Name: name, Files: map[string][]byte{contractFile: []byte(text)}}, who)
	if err != nil {
		return err
	}
	return c.tab.fold(rev, who)
}

func createdDraftAnswer(repo string, dr demoDraft) *dashboard.CreateServiceAcceptAnswer {
	return &dashboard.CreateServiceAcceptAnswer{Published: repo + "@" + dr.digest, Tag: dr.tag, Draft: true}
}

// draft is the draft of name ref names, nil when its tag or digest moved.
func (c *demoCreator) draft(name string, ref dashboard.DraftRef) *demoDraft {
	for i, dr := range c.drafts[name] {
		if dr.tag == ref.Tag && dr.digest == ref.Digest {
			return &c.drafts[name][i]
		}
	}
	return nil
}

// views are name's drafts as the panel lists them, newest first, at most 20.
func (c *demoCreator) views(name string) []dashboard.DeclareDraft {
	var out []dashboard.DeclareDraft
	list := c.drafts[name]
	for i := len(list) - 1; i >= 0 && len(out) < 20; i-- {
		out = append(out, dashboard.DeclareDraft{Tag: list[i].tag, Digest: list[i].digest, State: contract.DeclarationDraft,
			Asker: unsignedAsker, OnBehalfOf: list[i].onBehalfOf})
	}
	return out
}

// demoConsumable is the consumable offerings list of q and the provider a
// create consumes per offering, the first by service key, as the dashboard's
// creator reads it.
func demoConsumable(q *fleet.Query) (*fleet.EntityList, map[string]fleet.ConsumableProvider) {
	list, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true, Limit: fleet.MaxEntityLimit}) // ponytail: a fixed valid filter
	out := map[string]fleet.ConsumableProvider{}
	for _, e := range list.Entities {
		out[e.Key] = e.Consumable.Providers[0]
	}
	return list, out
}

// demoOfferingViews are the consumable offerings, the requested ones first.
func demoOfferingViews(providers map[string]fleet.ConsumableProvider, requested []string) []dashboard.CreateServiceOfferingView {
	var first, rest []dashboard.CreateServiceOfferingView
	for _, name := range slices.Sorted(maps.Keys(providers)) {
		p := providers[name]
		v := dashboard.CreateServiceOfferingView{Offering: name, Version: p.Version, Requested: slices.Contains(requested, name), Classes: p.Classes, Parameters: p.Parameters, Guarantees: p.Guarantees}
		if v.Requested {
			first = append(first, v)
		} else {
			rest = append(rest, v)
		}
	}
	return append(first, rest...)
}

// demoCreateRefusals are every refused input of in: an offering nobody may
// consume here (unknown on a partial read), an environment the path does not
// declare (the demo path declares none) and each value the offering's closed
// schema refuses, at its stable field with both fixes.
func demoCreateRefusals(p dashboard.CreateServicePath, in dashboard.CreateServiceInput, providers map[string]fleet.ConsumableProvider, partial bool, initCLI string) []dashboard.CreateServiceRefusal {
	var out []dashboard.CreateServiceRefusal
	for _, name := range in.Without {
		if !slices.Contains(p.Requests, name) {
			out = append(out, dashboard.CreateRefused(refusal.New(refusal.ArgumentInvalid, "without",
				"the golden path "+p.Name+" does not request "+name+", so there is nothing to leave out").WithClosest(strings.Join(p.Requests, ", "))))
		}
	}
	for _, pick := range in.Offerings {
		prov, ok := providers[pick.Offering]
		switch {
		case !ok && partial:
			out = append(out, dashboard.CreateRefused(refusal.New(refusal.OfferingAcceptanceUnknown, "offerings["+pick.Offering+"]",
				"Pacto could not confirm "+pick.Offering+" is consumable: the offerings list is partial")))
			continue
		case !ok:
			out = append(out, dashboard.CreateRefused(refusal.New(refusal.OfferingNotAccepted, "offerings["+pick.Offering+"]",
				"The offering "+pick.Offering+" is not one you may consume here: pacto fleet offerings --consumable lists those you may")))
			continue
		}
		for _, env := range slices.Sorted(maps.Keys(pick.Environments)) {
			out = append(out, dashboard.CreateRefused(refusal.New(refusal.EnvironmentNotDeclared, "environments["+env+"]",
				"the golden path "+p.Name+" declares no environment "+env)))
		}
		cfg := cmp.Or(demoPathConfigurations[pick.Offering], pick.Offering)
		schema, _ := p.View.OfferingSchema(prov.Revision.Key, demoProviderConfiguration(prov))
		in := block.Input{Block: block.Block{Kind: block.KindOffering, Name: pick.Offering, Params: schema}, Values: pick.Values}
		for _, r := range block.Check(context.Background(), in) {
			if r.Code == refusal.ParameterRequired {
				// ponytail: the demo checks the pick alone and the golden path
				// sets the rest (size); the real create judges them merged.
				continue
			}
			key := strings.TrimPrefix(r.Path, "values.")
			rf := refusal.New(r.Code, "configurations["+cfg+"].values."+key, r.Message)
			rf.CLI, rf.MCP = initCLI, "" // the fixes alone, as the real create answers
			if r.Closest != "" {
				closest := demoTyped(r.Closest)
				rf = rf.WithClosest(r.Closest).WithCLI(initCLI + " --set " + shellquote.Quote(fmt.Sprintf("configurations[%s].values.%s=%s", cfg, key, r.Closest)))
				data, _ := json.Marshal(map[string]any{"values": map[string]any{pick.Offering: map[string]any{key: closest}}}) // ponytail: decoded values always marshal
				rf = rf.WithMCP(string(data))
			}
			out = append(out, dashboard.CreateRefused(rf))
		}
	}
	return out
}

// demoTyped is a closest value as the JSON value it reads as, else the text.
func demoTyped(s string) any {
	var v any
	if json.Unmarshal([]byte(s), &v) != nil {
		return s
	}
	return v
}

// demoProviderConfiguration is the provider's configuration the parameters
// come from: the first one they name.
func demoProviderConfiguration(p fleet.ConsumableProvider) string {
	for _, par := range p.Parameters {
		if par.Configuration != "" {
			return par.Configuration
		}
	}
	return ""
}

// demoInitCLI is the pacto init that recreates the created folder, every
// token quoted.
func demoInitCLI(p dashboard.CreateServicePath, in dashboard.CreateServiceInput) string {
	cmd := []string{"pacto", "init", in.Name, "--from", p.Ref}
	if in.Owner != "" {
		cmd = append(cmd, "--owner", in.Owner)
	}
	if d := p.View.OwnerDomain(in.Owner); d != "" {
		cmd = append(cmd, "--domain", d)
	}
	cmd = append(cmd, "--registry", demoDeclareRegistry)
	for _, o := range slices.Sorted(slices.Values(in.Without)) {
		cmd = append(cmd, "--without", o)
	}
	for i, tok := range cmd {
		cmd[i] = shellquote.Quote(tok)
	}
	return strings.Join(cmd, " ")
}

// demoPicks are the offerings the created service consumes: the values set
// on each, and every offering the golden path requests that the person did
// not leave out, with none.
func demoPicks(p dashboard.CreateServicePath, in dashboard.CreateServiceInput) []dashboard.CreateServiceOffering {
	picks := slices.Clone(in.Offerings)
	for _, name := range p.Requests {
		if !slices.Contains(in.Without, name) && !slices.ContainsFunc(picks, func(o dashboard.CreateServiceOffering) bool { return o.Offering == name }) {
			picks = append(picks, dashboard.CreateServiceOffering{Offering: name, Values: map[string]any{}})
		}
	}
	return picks
}

// demoCreatePlan is what creating in's service from p would publish, as a
// draft for who: version 0.1.0 with no deploy artifact, the path's origin
// pinned by digest and the values set on each offering, required and pinned
// to the provider's revision, and from's digest folded into the intent when
// a draft is being accepted.
func demoCreatePlan(who string, p dashboard.CreateServicePath, in dashboard.CreateServiceInput, repo, initCLI string, from *demoDraft, providers map[string]fleet.ConsumableProvider) *dashboard.CreateServicePlan {
	revision := cmp.Or(in.Revision, "pacto-create:"+who+":"+demoNow().UTC().Format(time.RFC3339))
	var b strings.Builder
	fmt.Fprintf(&b, "pactoVersion: \"2.5\"\nservice:\n  name: %s\n  version: 0.1.0\n", in.Name)
	if in.Owner != "" {
		fmt.Fprintf(&b, "  owner:\n    team: %s\n", in.Owner)
	}
	if d := p.View.OwnerDomain(in.Owner); d != "" { // as the real create does: the team's one domain
		fmt.Fprintf(&b, "  domain: %s\n", d)
	}
	ref, digest, _ := strings.Cut(p.Ref, "@")
	fmt.Fprintf(&b, "  origin:\n    ref: %s\n    digest: %s\n", ref, digest)
	picks := demoPicks(p, in)
	if len(picks) > 0 {
		b.WriteString("configurations:\n")
	}
	for _, pick := range picks {
		values, _ := json.Marshal(pick.Values) // ponytail: decoded values always marshal
		rev := p.View.SnapshotForSerialization().Revisions[fleet.RevisionKey(providers[pick.Offering].Revision.Key)]
		fmt.Fprintf(&b, "- name: %s\n  ref: %s\n  required: true\n  values: %s\n", cmp.Or(demoPathConfigurations[pick.Offering], pick.Offering), rev.ResolvedRef, values)
	}
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0"}, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDraft, Asker: unsignedAsker, OnBehalfOf: who}}
	plan := &dashboard.CreateServicePlan{Service: in.Name, Version: "0.1.0", BundleRepo: repo, State: contract.DeclarationDraft, Owner: in.Owner,
		Signer: dashboard.DeclareSigner{Class: contract.SignerClassAgent, Source: "none", Why: demoNoSignIn}, Path: p.Ref, PathName: p.Name,
		PathVersion: p.Version, Namespace: in.Namespace, Revision: revision, InitCLI: initCLI, Contract: dashboard.NewDeclareText([]byte(b.String())),
		Signature: fleet.CreationStep{Step: fleet.StepSignature, Status: fleet.StepStatusUnknown, Detail: "signature not checked: the demo names no template key"},
		Record:    dashboard.NewDeclareText(rec.Marshal()),
		Notes:     []string{"a created service: every value comes from the golden path " + p.Name + " and the values you set; review pacto.yaml"}}
	intent := plan.Contract.Text + in.Namespace + "\n" + revision
	if from != nil {
		intent += from.digest
		plan.Notes = append(plan.Notes, "A draft is accepted only with a person's signature: run the command in a terminal where you sign in")
	}
	plan.IntentDigest = digestOf(intent)
	return plan
}
