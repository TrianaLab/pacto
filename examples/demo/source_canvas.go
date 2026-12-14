package main

import (
	"cmp"
	"fmt"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// demoNewService is the first draft of a new service the canvas places
// (#452 Lane M), as the tab plans it: from scratch or as an external
// system with the interfaces named inline, or from a golden path, at
// 0.1.0 with its owner team. ok says c is such a start; a workload or a
// repository folder needs a cluster or a folder the tab has none of, so it
// is refused with the code a live host answers for a start it cannot read.
func demoNewService(c block.Change) (p block.Plan, ok bool, err error) {
	s := c.Start
	if s == nil || (s.Scratch == nil && s.External == nil && s.GoldenPath == nil && s.Workload == nil) {
		return block.Plan{}, false, nil
	}
	if !contract.ValidServiceName(c.Name) {
		return block.Plan{}, true, refusal.New(refusal.ArgumentInvalid, "name", "a new service is named in lower-case letters, digits and dashes")
	}
	fields, err := ownerField("name: "+c.Name+", version: 0.1.0", c.Owner)
	if err != nil {
		return block.Plan{}, true, err
	}
	ifaces, fields, err := startFields(s, fields)
	if err != nil {
		return block.Plan{}, true, err
	}
	if err := block.CheckInterfaces("start.interfaces", ifaces); err != nil {
		return block.Plan{}, true, err
	}
	files := map[string][]byte{}
	text := "pactoVersion: \"" + contract.Current() + "\"\nservice: {" + fields + "}\n"
	if len(ifaces) > 0 {
		text += "interfaces:\n"
	}
	for _, f := range ifaces {
		typ := block.InlineProtocols[f.Protocol]
		ref, spec := "interfaces/"+f.Name+".yaml", fmt.Sprintf("openapi: \"3.0.0\"\ninfo: {title: %s-%s, version: \"0.1.0\"}\npaths: {}\n", c.Name, f.Name)
		if typ == contract.InterfaceTypeGRPC {
			ref, spec = "interfaces/"+f.Name+".proto", "syntax = \"proto3\";\n"
		}
		files[ref] = []byte(spec)
		text += fmt.Sprintf("  - {name: %s, type: %s, ref: %s, port: %d}\n", f.Name, typ, ref, f.Port)
	}
	files[contractFile] = []byte(text)
	return block.Plan{Name: c.Name, Declarations: files[contractFile], Files: files, IntentDigest: filesDigest(files)}, true, nil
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
func startFields(s *block.Start, fields string) ([]block.InlineInterface, string, error) {
	switch {
	case s.Workload != nil:
		return nil, "", refusal.New(refusal.ClusterUnreachable, "start.workload", "the demo reads no cluster to adopt "+cmp.Or(*s.Workload, "a workload")+" from; a live dashboard reads the workload's ports and callers")
	case s.Scratch != nil && s.Scratch.Dir != "":
		return nil, "", refusal.New(refusal.ArgumentInvalid, "start.scratch.dir", "the demo reads no repository folder; a live dashboard describes what "+s.Scratch.Dir+" holds")
	case s.Scratch != nil:
		return s.Scratch.Interfaces, fields, nil
	case s.External != nil && s.External.Identity == "":
		return nil, "", refusal.New(refusal.ArgumentInvalid, "start.external.identity", "name the external system, such as stripe")
	case s.External != nil:
		return s.External.Interfaces, fields + ", external: " + s.External.Identity, nil
	}
	return []block.InlineInterface{{Name: "api", Port: 8080, Protocol: "http"}}, fields + ", origin: {ref: \"" + s.GoldenPath.String() + "\"}", nil
}

// newService says c creates a service the tab folds as its first revision.
func newService(c block.Change) bool {
	_, ok, err := demoNewService(c)
	return ok && err == nil && (c.Kind == block.KindService || c.Kind == block.KindGoldenPath)
}
