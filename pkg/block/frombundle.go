package block

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"path"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// FromBundle is the bundle of contract c and files (by path) as the kernel
// reads it, at r: an offering when it declares service.offering (its
// parameters are its one configuration's inline schema; a ref, more than
// one configuration or a schema file the bundle does not hold leaves them
// unread), a golden path when it declares service.template (its
// parameters are its template variables, VariablesFile), an interface
// when it declares an interface block (its parameters are its core), an
// adapter when it implements one with an adapter key (its parameters are
// its extensions), else a service. What it requires is the interface it
// implements (a slot), its configuration refs and the producers its
// producers file names (one that does not read fails suite check 6). Its
// origin is wrapped when its producers file adopts what already runs, which
// only a wrap drafts. Its signer is left unknown: nothing here verified a signature. A published
// block and a draft are read the same way.
func FromBundle(r Ref, c *contract.Contract, files map[string][]byte) Block {
	out := Block{Ref: r, Kind: KindService, Name: c.Service.Name, Version: c.Service.Version, Contract: c.PactoVersion, Suite: c.Checks, Files: files}
	switch {
	case c.Service.Offering != "":
		out.Kind, out.Name = KindOffering, c.Service.Offering
		out.Params, out.ParamsUnread = offeringParams(c.Configurations, files)
		narrowByOverlay(&out, files)
	case c.Service.Template != nil:
		out.Kind, out.Params = KindGoldenPath, templateVariables(files)
	case c.Interface != nil:
		out.Kind = KindInterface
		out.Params, out.ParamsUnread = offeringParams(c.Configurations, files)
	case c.Service.Implements != nil && c.Service.Implements.Adapter != "":
		out.Kind = KindAdapter
		out.Params, out.ParamsUnread = offeringParams(c.Configurations, files)
	}
	if im := c.Service.Implements; im != nil {
		out.Requires = append(out.Requires, Requirement{Kind: string(KindInterface), Name: path.Base(ParseRef(im.Ref).Repo), Ref: im.Ref})
	}
	for _, i := range c.Interfaces {
		out.Produces = append(out.Produces, Output{Kind: "interface", Name: i.Name})
	}
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" {
			out.Requires = append(out.Requires, Requirement{Kind: "configuration", Name: cfg.Name, Ref: cfg.Ref})
		}
	}
	if b, err := producer.ParseBinding(files[ProducersFile]); err == nil {
		out.Requires = append(out.Requires, requirements(b)...)
		if b.Adopts { // only a wrap drafts an offering that adopts what runs
			out.Provenance.Origin = OriginWrapped
		}
	}
	return out
}

// narrowByOverlay narrows an offering's parameters by the overlays its
// producers file sets (D2): the overlay set once becomes part of its
// parameters, so a value past it names its bound, and each environment's
// is kept to judge values in that environment. An overlay that widens
// leaves the parameters unread, never judged without it.
func narrowByOverlay(b *Block, files map[string][]byte) {
	pb, err := producer.ParseBinding(files[ProducersFile])
	if err != nil || b.Params == nil {
		return
	}
	all, envs := OfferingOverlays(pb)
	if refused := CheckOfferingOverlays(b.Params, all, envs); refused != nil {
		b.ParamsUnread = "the offering's overlay does more than narrow its interface at " + refused[0].Path
		return
	}
	if all != nil {
		b.Params = schemax.Overlaid(b.Params, all)
	}
	b.EnvOverlays = envs
}

// offeringParams is an offering's parameter space read from its one
// configuration's inline schema, or why it was not read. A schema file
// that is no JSON object reads as an empty space: open, never closed.
func offeringParams(cfgs []contract.Configuration, files map[string][]byte) (schemax.Doc, string) {
	switch {
	case len(cfgs) == 0:
		return nil, ""
	case len(cfgs) > 1:
		return nil, fmt.Sprintf("the offering declares %s and only one is read", words.Count(len(cfgs), "configuration", "configurations"))
	case cfgs[0].Schema == "":
		return nil, "configuration " + cfgs[0].Name + " takes its schema from " + cfgs[0].Ref + ", which is not read here"
	}
	data, ok := files[path.Clean(cfgs[0].Schema)]
	if !ok {
		return nil, "configuration " + cfgs[0].Name + " names the schema file " + cfgs[0].Schema + ", which the bundle does not hold"
	}
	doc := schemax.Doc{}
	_ = json.Unmarshal(data, &doc)
	return doc, ""
}

// declarationsFile is the file a kind's declarations are: a producer's
// declaration, a contract otherwise.
func declarationsFile(kind Kind) string {
	if kind == KindProducer {
		return producer.File
	}
	return "pacto.yaml"
}

// draftOf is the block plan p would publish, as the suite and the
// parameter checks read it: its declarations and files read as a published
// block's are, at the version they declare (the change's when they declare
// none), and the parameters the planner drafted when it drafted them.
// Declarations that do not parse leave every field unread.
func draftOf(p Plan) Block {
	c := p.Change
	files := map[string][]byte{}
	for name, data := range p.Files {
		files[name] = data
	}
	var b Block
	if len(p.Declarations) > 0 {
		files[declarationsFile(c.Kind)] = p.Declarations
	}
	if decl, err := contract.Parse(bytes.NewReader(files["pacto.yaml"])); err == nil {
		b = FromBundle(Ref{}, decl, files)
	} else {
		reqs, _ := ReadProducers(files[ProducersFile]) // an unreadable file refused the plan
		b = Block{Files: files, Requires: reqs, ParamsUnread: "the draft's declarations do not parse: " + err.Error()}
	}
	b.Kind, b.Name, b.Version = c.Kind, p.Name, cmp.Or(b.Version, c.Version)
	b.Ref = Ref{Repo: repoOf(c.Kind, c.Registry, p.Name), Version: b.Version}
	if c.repo != "" { // the repository the kernel read through the index (unified audit RC95)
		b.Ref.Repo = c.repo
	}
	if p.Params != nil {
		b.Params, b.ParamsUnread = p.Params, ""
	}
	return b
}
