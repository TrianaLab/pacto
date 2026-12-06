package delivery

import (
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// producerNotes judges what makes the offering change c renders, read from
// the producers file of the offering r resolved to: the file must hold what
// a producers file holds, name a producer for the Stage's environment, and
// the cluster c renders on must report it installed. A cluster Pacto cannot
// tell, or whose inventory was not read, is Unknown, never installed. An
// offering whose producers file names no producer (none, or one declaring
// only outputs), or one that adopts what already runs (a
// producer a detection observed, or a wrapped workload whose draft carries
// its own XRD and Composition, which the platform team applies): Pacto
// installs no producer for it, so none is judged here.
func producerNotes(in PlanInput, c ProvisionChange, offeringFS fs.FS) []note {
	b, _ := offeringBinding(offeringFS) // PlanProvision read it: an unreadable file made the plan Unknown
	if !b.NamesProducer() || b.Adopted() {
		return nil
	}
	subject := "offering " + c.Offering + " of configuration " + c.Configuration
	var out []note
	for _, f := range producer.CheckBinding(*b, nil) {
		out = append(out, note{Fail, f.Code, "", subject + ": " + producer.OfferingFile + " " + f.Path + ": " + f.Message})
	}
	env := in.Stage.Environment
	ref := b.Producers[env]
	switch {
	case ref == "":
		return append(out, note{Fail, refusal.OfferingWithoutProducer, "pacto block plan offering/" + c.Offering + " --action edit",
			subject + " names no producer for environment " + env + " in " + producer.OfferingFile})
	case c.Cluster == "" && c.RendersOn == producer.RendersOnControlPlane:
		return append(out, note{result: Unknown, msg: subject + " renders on the control plane, and Pacto cannot tell the hub this cluster joined"})
	case c.Cluster == "":
		return append(out, note{result: Unknown, msg: subject + " renders on the Stage's cluster, and Pacto cannot tell which cluster that is"})
	}
	return append(out, installedNote(in.Place, c.Cluster, ref, subject))
}

// installedNote is whether the cluster place.Producers lists reports the
// producer ref installed: Fail when its inventory was read and lacks it,
// Unknown when it, or the package ref declares, was not read. The rule is
// block.HostedInstalled's and the CLI's install view's, never by name: a
// hosted producer counts only with ref's artifact as its Source, the one
// whose content the cluster's objects match; a package producer only when
// the cluster lists the package digest ref's artifact declares.
func installedNote(place RenderPlace, cluster, ref, subject string) note {
	r := block.ParseRef(ref)
	name, source := path.Base(r.Repo), r.Repo+"@"+r.Digest
	next := "pacto block get " + ref + " --detail install --cluster " + cluster
	held, read := place.Producers[cluster]
	if !read {
		return note{result: Unknown, next: next, msg: subject + " needs producer " + name + " on cluster " + cluster + ", whose producer inventory was not read"}
	}
	if slices.ContainsFunc(held, func(p block.InstalledProducer) bool { return p.Source == source }) {
		return note{}
	}
	pkg, err := "", errors.New("no reader of producer artifacts is configured")
	if place.Package != nil {
		pkg, err = place.Package(ref)
	}
	switch {
	case err != nil:
		return note{result: Unknown, next: next, msg: subject + " needs producer " + name + " on cluster " + cluster + ", whose package Pacto could not read: " + err.Error()}
	case pkg != "" && slices.ContainsFunc(held, func(p block.InstalledProducer) bool { return p.Digest == pkg }):
		return note{}
	}
	return note{Fail, refusal.ProducerNotInstalled, next, subject + " needs producer " + name + " on cluster " + cluster + ", which does not report it installed"}
}
