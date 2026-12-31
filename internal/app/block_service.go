package app

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// servicePlanner plans the service kind: pacto push's and pacto publish's
// write of a folder's bundle (the caller's Bundle), a new contract drafted as pacto
// init drafts it (start scratch), a workload declared from the cluster
// (start workload), an external system claimed (start external), both
// through the declare engine, the ranges a service accepts (edit accept)
// through the accept engine, the next version of a published service that
// retires it, sets its lifecycle or owner or drops a dependency
// (planLifecycle), and any other edit of a published revision (edit paths,
// with no start or a revision start) through pacto_edit's engine.
type servicePlanner struct{ s *Service }

// editBeforeItExists refuses c, an edit that sets fields beside a start or
// an accept: edit fields change a service that exists (cold test r13 C31).
// A new service gets them on its folder, written by pacto init and planned
// as service/./<dir>, or once its first version is published.
func editBeforeItExists(c block.Change) *refusal.Refusal {
	if c.Start == nil || accepts(c) {
		return refusal.New(refusal.ArgumentInvalid, "edit", "edit sets the fields of a published revision on its own: "+
			"drop accept, or pin the revision edited with start {revision: {digest}}")
	}
	name := cmp.Or(c.Name, "<name>")
	return refusal.New(refusal.ArgumentInvalid, "edit", "a new service takes edit fields once it exists, never beside start: "+
		"write its folder with pacto init "+name+" and plan the edit on it as service/./"+name+", or publish the new service first (the same plan without edit) and plan the edit as service/"+name).
		WithCLI("pacto init " + name + ", then pacto block plan service/./" + name + " --set ...").
		WithMCP(`pacto_block_plan {"kind":"service","name":"` + name + `","start":<the same start>} with no edit, then pacto_block_publish, then pacto_block_plan {"kind":"service","name":"` + name + `","edit":{...}}`)
}

// Plan plans c through the engine its start or edit names.
func (pl servicePlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	w := BlockCallerOf(ctx).Bundle
	switch {
	case lifecycle(c):
		return planLifecycle(ctx, pl.s, c)
	case w != nil && c.Start == nil && c.Edit == nil:
		return planBundle(ctx, pl.s, *w)
	case c.Edit != nil && len(c.Edit.Set) > 0 && !editsRevision(c) && c.Preview == "" && !blankEdit(c):
		return block.Plan{}, editBeforeItExists(c)
	case editsRevision(c):
		if r := mixedLifecycleEdit(c); r != nil {
			return block.Plan{}, r
		}
		return planRevisionEdit(ctx, pl.s, c)
	case accepts(c):
		return pl.planAccept(ctx, c)
	case c.Start.Name() == "scratch":
		return planScratch(ctx, pl.s, c)
	}
	req, err := serviceRequest(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	return planDeclared(ctx, pl.s, req)
}

// planAccept plans c, an accept edit, as the accept record it attaches.
func (pl servicePlanner) planAccept(ctx context.Context, c block.Change) (block.Plan, error) {
	p, err := pl.s.AcceptPlan(ctx, acceptOptions(ctx, c))
	seen(ctx).AcceptPlan = p
	if err != nil {
		return block.Plan{}, err
	}
	record, _ := json.Marshal(p.record) // plain data; marshalling cannot fail
	out := block.Plan{Name: p.Service, Declarations: record, IntentDigest: p.IntentDigest}
	if p.Vulnerability != nil {
		out.Covers = []string{p.Version} // the record is attached to that one revision's bundle (publish.ReadExceptions)
	}
	return out, nil
}

// Publish writes p as its engine does, bound to p's intent digest.
func (pl servicePlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if w := BlockCallerOf(ctx).Bundle; w != nil && p.Change.Start == nil && p.Change.Edit == nil {
		return publishBundle(ctx, pl.s, *w, p)
	}
	if p.Change.Start.Name() == "scratch" {
		return publishScratch(ctx, pl.s, p, a)
	}
	if lifecycle(p.Change) && editsOnlyContractFields(p.Change) {
		return publishContractEdit(ctx, pl.s, p, a)
	}
	if lifecycle(p.Change) {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "action", block.LifecycleFromFolder)
	}
	if editsRevision(p.Change) {
		return publishRevisionEdit(ctx, pl.s, p, a)
	}
	if !accepts(p.Change) {
		req, _ := serviceRequest(ctx, p.Change) // Plan refused any other start
		return declareBlock(ctx, pl.s, req, p, a)
	}
	opts := acceptOptions(ctx, p.Change)
	opts.Intent, opts.Agent, opts.OnBehalfOf = p.IntentDigest, opts.Agent || a.Agent, cmp.Or(a.OnBehalfOf, opts.OnBehalfOf)
	res, err := pl.s.Accept(ctx, opts)
	seen(ctx).Accepted = res
	if err != nil {
		return block.Ref{}, err
	}
	return block.ParseRef(cmp.Or(res.Record, res.Draft)), nil
}

// lifecycle says c is a lifecycle change of a published service, with no
// start and nothing accepted (block.LifecycleChange).
func lifecycle(c block.Change) bool {
	return c.Start == nil && !accepts(c) && block.LifecycleChange(c)
}

// publishScratch publishes the new contract p drafted, planned again so
// what is signed is what was reviewed.
func publishScratch(ctx context.Context, s *Service, p block.Plan, a block.Approval) (block.Ref, error) {
	d, err := planScratch(ctx, s, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	return publishNew(ctx, s, p, d, a, "the new contract")
}

// accepts says c is an accept edit: its ranges are set, even empty when
// the caller's options name what is accepted (a break or a draft), or it
// accepts a vulnerability.
func accepts(c block.Change) bool {
	return c.Edit != nil && (c.Edit.Accept != nil || c.Edit.Vulnerability != nil)
}

// acceptOptions is the caller's accept options for c: the accepting
// service is c's name (its bundle repository), each range a field
// (dependency or dependency=range), an empty field accepting every
// proposed range, and the vulnerability it accepts.
func acceptOptions(ctx context.Context, c block.Change) AcceptOptions {
	opts := BlockCallerOf(ctx).Accept
	opts.Ref, opts.OnBehalfOf = c.Name, cmp.Or(c.OnBehalfOf, opts.OnBehalfOf)
	if v := c.Edit.Vulnerability; v != nil {
		opts.Vulnerability = &delivery.AcceptedVulnerability{ID: v.ID, Until: v.Until, Reason: v.Reason, Withdrawn: v.Withdraw}
	}
	for _, r := range c.Edit.Accept {
		switch {
		case r.Field == "":
			opts.Proposed = true
		case r.Range == "":
			opts.Fields = append(opts.Fields, r.Field)
		default:
			opts.Fields = append(opts.Fields, r.Field+"="+r.Range)
		}
	}
	return opts
}

// changeRequest is the caller's declare request as change c sets it, the
// one rule every start reads: c's registry, on-behalf-of and owner over the
// caller's, and c's preview. Each start then names what it declares.
func changeRequest(ctx context.Context, c block.Change) DeclareRequest {
	req := withPreview(BlockCallerOf(ctx).Declare, c)
	req.Registry, req.OnBehalfOf, req.Owner = cmp.Or(c.Registry, req.Registry), cmp.Or(c.OnBehalfOf, req.OnBehalfOf), cmp.Or(c.Owner, req.Owner)
	return req
}

// serviceRequest is the caller's declare request for c: the workload it
// names, or the external system it claims under c's name and owner.
func serviceRequest(ctx context.Context, c block.Change) (DeclareRequest, error) {
	req := changeRequest(ctx, c)
	switch c.Start.Name() {
	case "workload":
		if strings.TrimSpace(*c.Start.Workload) == "" {
			return req, refusal.New(refusal.ParameterRequired, "start.workload", "Name the workload to adopt as namespace/kind/name, such as shop/Deployment/legacy-billing.")
		}
		req.Service = *c.Start.Workload
	case "external":
		x := c.Start.External
		if strings.TrimSpace(x.Identity) == "" {
			return req, refusal.New(refusal.ParameterRequired, "start.external.identity", "Name the external system to claim, such as stripe.")
		}
		req.Service, req.Name, req.Offering, req.Interfaces = fleet.ExternalSubjectPrefix+x.Identity, c.Name, x.Offering, x.Interfaces
		return req, block.CheckInterfaces("start.external.interfaces", x.Interfaces)
	default:
		return req, block.NoStart(c)
	}
	return req, nil
}

// planScratch drafts a new service's contract and writes nothing: with no
// folder, the two-line contract that names c's service and owner, reading
// no folder at all; with the folder c's scratch start names, the files pacto
// init would add to it. The intent digest names every file of the draft.
func planScratch(ctx context.Context, s *Service, c block.Change) (block.Plan, error) {
	p, err := draftScratch(ctx, s, c)
	if err != nil || c.Preview == "" {
		return p, err
	}
	p.Files[DefaultContractPath] = previewContract(p.Files[DefaultContractPath], c.Preview, previewEnvironments(c))
	p.Declarations, p.IntentDigest = p.Files[DefaultContractPath], filesDigest(p.Files)
	return p, nil
}

// draftScratch is planScratch's draft before any preview.
func draftScratch(ctx context.Context, s *Service, c block.Change) (block.Plan, error) {
	dir, ifaces := c.Start.Scratch.Dir, c.Start.Scratch.Interfaces
	switch {
	case dir != "" && len(ifaces) > 0:
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start.scratch.interfaces", "a scratch start reads its interfaces from the folder dir names, or names them inline with no dir: pass one of them")
	case dir == "":
		if err := block.CheckInterfaces("start.scratch.interfaces", ifaces); err != nil {
			return block.Plan{}, err
		}
		p, err := blankContract(c)
		if err != nil || !blankEdit(c) {
			return p, err
		}
		return s.editBlank(ctx, c, p)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() { // never scaffold a folder that is not there (unified audit R7-33)
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start.scratch.dir", "no folder "+dir+": scratch:<folder> reads an existing service folder; "+
			"pass --start scratch alone for a blank contract")
	}
	r, err := s.Init(ctx, InitOptions{Dir: dir, Name: c.Name, Owner: c.Owner, Registry: c.Registry, Plan: true})
	if err != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start.scratch.dir", err.Error())
	}
	files, err := scratchFiles(r)
	if err != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start.scratch.dir", err.Error())
	}
	return block.Plan{Name: r.Service, Declarations: files[DefaultContractPath], Files: files, IntentDigest: filesDigest(files)}, nil
}

// scratchFiles are the files pacto init --plan plans for the folder r
// read, each as applying the plan writes it (pactify.Result.Written), so a
// scratch:<dir> start and pacto init hold one file set. The one field a
// block needs that init leaves to the first publish, an undeclared
// service.version, is the version pacto ci derives for it (firstVersion).
func scratchFiles(r *InitResult) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, f := range r.Files {
		data, err := r.Written(f)
		if err != nil {
			return nil, err
		}
		if data != nil {
			files[f.Path] = data
		}
	}
	if raw, ok := files[DefaultContractPath]; ok {
		files[DefaultContractPath] = withFirstVersion(raw)
	}
	return files, nil
}

// withFirstVersion is the contract raw with the version pacto ci derives
// for a first publish (firstVersion) where it declares no service.version:
// the one rule a block start adds to the files pacto init plans.
func withFirstVersion(raw []byte) []byte {
	var nc struct {
		Service struct {
			Version string `yaml:"version"`
		} `yaml:"service"`
	}
	if yaml.Unmarshal(raw, &nc) != nil || nc.Service.Version != "" {
		return raw
	}
	// The contract parsed, so its root and service are mappings producer.SetYAML sets.
	out, _ := producer.SetYAML(raw, []string{"service", "version"}, firstVersion)
	return out
}

// blankEdit says c starts a blank contract (a scratch start with no
// folder) and sets fields on it: the new service is planned, and later
// published, as one change with its configurations, attachments and
// template, so its one plan says what it holds and what uses what.
func blankEdit(c block.Change) bool {
	return c.Start.Name() == "scratch" && c.Start.Scratch.Dir == "" && len(block.EditSet(c)) > 0 && !accepts(c)
}

// editBlank is plan p of c's blank contract with c's edit applied by
// pacto_edit's engine, as an edit of a published revision applies it: each
// block that sends through a gateway given its address in each environment
// the edit declares (fleet GatewayAddresses), each bare offering name
// pinned, each attachment written and every other field set in a folder of
// its own.
func (s *Service) editBlank(ctx context.Context, c block.Change, p block.Plan) (block.Plan, error) {
	caller := BlockCallerOf(ctx)
	if caller.EditContract == nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "edit", "this surface edits no contract: plan the new service with no edit, then edit it once it is published")
	}
	set := block.EditSet(c) // the preview adds its own environment once (planScratch)
	if caller.Declare.Fleet != nil {
		// each block that sends through a gateway answers at the new service's address in each environment it declares
		var r *refusal.Refusal
		if set, r = fleet.NewQuery(caller.Declare.Fleet).GatewayAddresses(c.Name, set); r != nil {
			return block.Plan{}, r
		}
	}
	named, err := s.offeringNames(ctx, contract.TrimOCIScheme(cmp.Or(c.Registry, caller.Declare.Registry)), set)
	if err != nil {
		return block.Plan{}, err
	}
	files, set, err := s.attachInto(ctx, subjectRepo(c, caller.Declare.Registry), p.Files, named)
	if err != nil {
		return block.Plan{}, err
	}
	if files, _, err = editInFolder(ctx, caller, c.Name, files, set); err != nil {
		return block.Plan{}, err
	}
	return block.Plan{Name: c.Name, Declarations: files[DefaultContractPath], Files: files, IntentDigest: filesDigest(files)}, nil
}

// blankContract is the smallest contract that publishes and delivers: the
// schema version and the service's declared name and first version, which
// publishing needs, and its owner team, which delivery needs, in flow style,
// with the interfaces the scratch start names inline.
func blankContract(c block.Change) (block.Plan, error) {
	if !contract.ValidServiceName(c.Name) {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "a new contract names its service: a lower-case name of letters, digits and dashes")
	}
	fields := "name: " + c.Name + ", version: " + firstVersion
	switch {
	case c.Owner == "":
	case !contract.ValidSlug(c.Owner):
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "owner", "the owner is a team name: lower-case letters, digits and dashes, such as team-payments")
	default:
		fields += ", owner: {team: " + c.Owner + "}"
	}
	switch d := c.Start.Scratch.Domain; {
	case d == "":
	case !contract.ValidSlug(d):
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start.scratch.domain", "the domain is a business area's name: lower-case letters, digits and dashes, such as payments")
	default:
		fields += ", domain: " + d
	}
	entries, files := inlineInterfaces(c.Name, c.Start.Scratch.Interfaces)
	files[DefaultContractPath] = []byte("pactoVersion: \"" + contract.Current() + "\"\nservice: {" + fields + "}\n" + entries)
	return block.Plan{Name: c.Name, Declarations: files[DefaultContractPath], Files: files, IntentDigest: filesDigest(files)}, nil
}

// inlineInterfaces is the interfaces[] of a contract that names ifaces
// inline, as YAML that follows the contract's other keys ("" for none), and
// a blank spec file for each, by path: an OpenAPI document with no paths for
// http, a proto3 file with no services for grpc.
func inlineInterfaces(service string, ifaces []block.InlineInterface) (string, map[string][]byte) {
	files := map[string][]byte{}
	if len(ifaces) == 0 {
		return "", files
	}
	out := "interfaces:\n"
	for _, f := range ifaces {
		typ := block.InlineProtocols[f.Protocol]
		ref, spec := "interfaces/"+f.Name+".yaml", "openapi: \"3.0.0\"\ninfo: {title: "+strings.TrimSuffix(service, "-"+f.Name)+"-"+f.Name+", version: \"0.1.0\"}\npaths: {}\n"
		if typ == contract.InterfaceTypeGRPC {
			ref, spec = "interfaces/"+f.Name+".proto", "syntax = \"proto3\";\n"
		}
		files[ref] = []byte(spec)
		out += "  - {name: " + f.Name + ", type: " + typ + ", ref: " + ref + ", port: " + strconv.Itoa(f.Port) + "}\n"
	}
	return out, files
}
