package main

import (
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// demoNewService is the first draft of a new service the canvas places
// (#452 Lane M), as the tab plans it: from scratch or as an external
// system with the interfaces named inline, from a golden path, or adopting
// a workload the demo found, at 0.1.0 with its owner team. ok says c is such
// a start; a workload the demo did not find or a repository folder needs a
// cluster or a folder the tab has none of, so it is refused with the code a
// live host answers for a start it cannot read.
// A golden path start pins the origin to the revision of q's fleet it names,
// as pacto init --from does.
func demoNewService(c block.Change, q *fleet.Query, bundle func(ref string) *contract.Bundle) (p block.Plan, ok bool, err error) {
	s := c.Start
	if s == nil || (s.Scratch == nil && s.External == nil && s.GoldenPath == nil && s.Workload == nil) {
		return block.Plan{}, false, nil
	}
	if !contract.ValidServiceName(c.Name) {
		return block.Plan{}, true, refusal.New(refusal.ArgumentInvalid, "name", "a new service is named in lower-case letters, digits and dashes")
	}
	if s.External != nil && s.External.Identity != "" {
		if pl, ok, err := claimPlan(c, q, bundle); ok {
			return pl, true, err // the contract standing for the system: the claim continues its series
		}
	}
	fields, err := ownerField("name: "+c.Name+", version: 0.1.0", c.Owner)
	if err != nil {
		return block.Plan{}, true, err
	}
	ifaces, fields, err := startFields(s, fields, q)
	if err != nil {
		return block.Plan{}, true, err
	}
	fields = goldenPathDomain(s, c.Owner, fields, q)
	if err := block.CheckInterfaces("start.interfaces", ifaces); err != nil {
		return block.Plan{}, true, err
	}
	files := map[string][]byte{}
	text := "pactoVersion: \"" + contract.Current() + "\"\nservice: {" + fields + "}\n"
	text += inlineInterfaces(c.Name, ifaces, files)
	text += templateConfigurations(s, q)
	files[contractFile] = []byte(text)
	return block.Plan{Name: c.Name, Declarations: files[contractFile], Files: files, IntentDigest: filesDigest(files)}, true, nil
}

// inlineInterfaces is the interfaces section of a new service named name
// declaring ifaces inline, "" for none; it adds each interface's empty spec
// to files.
func inlineInterfaces(name string, ifaces []block.InlineInterface, files map[string][]byte) string {
	if len(ifaces) == 0 {
		return ""
	}
	text := "interfaces:\n"
	for _, f := range ifaces {
		typ := block.InlineProtocols[f.Protocol]
		ref, spec := "interfaces/"+f.Name+".yaml", fmt.Sprintf("openapi: \"3.0.0\"\ninfo: {title: %s-%s, version: \"0.1.0\"}\npaths: {}\n", strings.TrimSuffix(name, "-"+f.Name), f.Name) // R14-33: payments-refund-api's api is titled payments-refund-api, never payments-refund-api-api
		if typ == contract.InterfaceTypeGRPC {
			ref, spec = "interfaces/"+f.Name+".proto", "syntax = \"proto3\";\n"
		}
		files[ref] = []byte(spec)
		text += fmt.Sprintf("  - {name: %s, type: %s, ref: %s, port: %d}\n", f.Name, typ, ref, f.Port)
	}
	return text
}

// templateConfigurations is the configurations section a golden path start
// brings: the golden path's own, as the declare engine renders them into the
// created service (RC08, unified audit round 2 V14: the builder draws them,
// so its Review and publish carry them too); "" for any other start.
// Audit r3 W18 (RC08): its dependencies and policies come with them, so the
// HTTP baseline policy a golden path's card promises is in the contract.
func templateConfigurations(s *block.Start, q *fleet.Query) string {
	if s.GoldenPath == nil {
		return ""
	}
	rev := goldenPathRevision(q, *s.GoldenPath)
	if rev == nil || rev.Contract == nil {
		return ""
	}
	out := ""
	for _, sec := range []struct {
		key string
		v   any
		n   int
	}{{"dependencies", rev.Contract.Dependencies, len(rev.Contract.Dependencies)}, {"configurations", rev.Contract.Configurations, len(rev.Contract.Configurations)}, {"policies", rev.Contract.Policies, len(rev.Contract.Policies)}} {
		if sec.n == 0 {
			continue
		}
		// R4-06 (RC08): readable block YAML, the same rendering the Code view shows, never one JSON line with \u003e escapes
		if b, err := yaml.Marshal(map[string]any{sec.key: sec.v}); err == nil {
			out += string(b)
		}
	}
	return out
}

// goldenPathDomain puts a golden path's service in its owner team's one
// domain, as the golden path's create does (fleet.Query.OwnerDomain).
func goldenPathDomain(s *block.Start, owner, fields string, q *fleet.Query) string {
	if s.GoldenPath == nil || owner == "" {
		return fields
	}
	if d := q.OwnerDomain(owner); d != "" {
		return fields + ", domain: " + d
	}
	return fields
}

// ownerField adds the owner team to fields, or refuses one that is no team name.
func ownerField(fields, owner string) (string, error) {
	switch {
	case owner == "":
		return fields, nil
	case !contract.ValidSlug(owner):
		return "", refusal.New(refusal.ArgumentInvalid, "owner", "the owner is a team name: lower-case letters, digits and dashes, such as team-payments")
	}
	return fields + ", owner: {team: " + owner + "}", nil
}

// startFields is what start s adds to a new service: its interfaces and the
// service fields it names, or why the tab cannot read it.
func startFields(s *block.Start, fields string, q *fleet.Query) ([]block.InlineInterface, string, error) {
	switch {
	case s.Workload != nil:
		return nil, fields, workloadStart(*s.Workload, q)
	case s.Scratch != nil && s.Scratch.Dir != "":
		return nil, "", refusal.New(refusal.ArgumentInvalid, "start.scratch.dir", "the demo reads no repository folder; a live dashboard describes what "+s.Scratch.Dir+" holds")
	case s.Scratch != nil && s.Scratch.Domain != "" && !contract.ValidSlug(s.Scratch.Domain):
		return nil, "", refusal.New(refusal.ArgumentInvalid, "start.scratch.domain", "the domain is a business area's name: lower-case letters, digits and dashes, such as payments")
	case s.Scratch != nil && s.Scratch.Domain != "":
		return s.Scratch.Interfaces, fields + ", domain: " + s.Scratch.Domain, nil
	case s.Scratch != nil:
		return s.Scratch.Interfaces, fields, nil
	case s.External != nil && s.External.Identity == "":
		return nil, "", refusal.New(refusal.ArgumentInvalid, "start.external.identity", "name the external system, such as stripe")
	case s.External != nil:
		return s.External.Interfaces, fields + ", external: " + s.External.Identity, nil
	}
	rev := goldenPathRevision(q, *s.GoldenPath)
	if rev == nil {
		return nil, "", refusal.New(refusal.TemplateNotFound, "start.golden_path", "the tab reads no golden path at "+s.GoldenPath.String()+": start from a golden path the catalog lists")
	}
	origin := fmt.Sprintf(", origin: {ref: %q, digest: %q}", rev.RequestedRef, rev.Digest)
	return templateInterfaces(rev), fields + origin, nil
}

// templateInterfaces is the interfaces a golden path start brings: the
// golden path's own, each on its declared port (8080 when it declares none),
// so the created service offers what the golden path's card promises (audit
// r3 W18, RC08); one http api when the golden path declares none.
func templateInterfaces(rev *fleet.ContractRevision) []block.InlineInterface {
	var out []block.InlineInterface
	if rev.Contract != nil {
		for _, f := range rev.Contract.Interfaces {
			proto := "http"
			if f.Type == contract.InterfaceTypeGRPC {
				proto = "grpc"
			}
			port := f.Port
			if port == 0 {
				port = 8080
			}
			out = append(out, block.InlineInterface{Name: f.Name, Port: port, Protocol: proto})
		}
	}
	if len(out) == 0 {
		return []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}}
	}
	return out
}

// workloadStart is why a workload start cannot adopt w: none named, or one
// the demo did not find; nil when it adopts it.
func workloadStart(w string, q *fleet.Query) error {
	switch {
	case w == "":
		return refusal.New(refusal.ParameterRequired, "start.workload", "Name the workload to adopt as namespace/kind/name, such as shop/Deployment/legacy-billing.")
	case !foundWorkload(q, w):
		return refusal.New(refusal.ClusterUnreachable, "start.workload", "The demo found no running "+w+": adopt one of the workloads it found, as namespace/kind/name.")
	}
	return nil
}

// foundWorkload says q's fleet holds a running workload at w (namespace/kind/name):
// a target, or a service Pacto found running that no contract describes (its
// k8s:<cluster>/<namespace>/<Kind>/<name> key), which a workload start adopts
// as it runs.
func foundWorkload(q *fleet.Query, w string) bool {
	snap := q.SnapshotForSerialization()
	for k := range snap.Targets {
		if strings.HasSuffix(string(k), "/"+w) {
			return true
		}
	}
	for _, s := range snap.Services {
		if strings.HasPrefix(s.Name, "k8s:") && strings.HasSuffix(s.Name, "/"+w) {
			return true
		}
	}
	return false
}

// goldenPathRevision is the revision of the golden path r names in q's
// fleet, by the last segment of its repository (the canvas names it by its
// fleet key): the one r's digest or version pins, else the newest; nil when
// the fleet holds none.
func goldenPathRevision(q *fleet.Query, r block.Ref) *fleet.ContractRevision {
	snap := q.SnapshotForSerialization()
	var out *fleet.ContractRevision
	for _, s := range snap.Services {
		if !s.Template || s.Name != path.Base(r.Repo) {
			continue
		}
		for _, k := range s.Revisions {
			rev := snap.Revisions[k]
			switch {
			case r.Digest != "" && rev.Digest != r.Digest, r.Version != "" && rev.Version != r.Version:
			case out == nil || semver.Compare(rev.Version, out.Version) > 0:
				out = rev
			}
		}
	}
	return out
}

// newService says c creates a service the tab folds as its first revision:
// a scratch, external, golden path or workload start the tab planned.
func newService(c block.Change) bool {
	s := c.Start
	return s != nil && (s.Scratch != nil || s.External != nil || s.GoldenPath != nil || s.Workload != nil) && (c.Kind == block.KindService || c.Kind == block.KindGoldenPath)
}
