package delivery

import (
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
// offering with no producers file, or one whose producer a detection
// observed (Pacto never installs it), is not judged here.
func producerNotes(in PlanInput, c ProvisionChange, offeringFS fs.FS) []note {
	b, _ := offeringBinding(offeringFS) // PlanProvision read it: an unreadable file made the plan Unknown
	if b == nil || b.Observed != nil {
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
	return append(out, installedNote(in.Place.Producers, c.Cluster, ref, subject))
}

// installedNote is whether cluster reports the producer ref installed: Fail
// when its inventory was read and lacks it, Unknown when it was not read. A
// hosted producer counts only for the artifact ref pins: its Source, the
// artifact whose content the cluster's objects match, is ref's.
//
// ponytail: a package is matched by producer name, which the installer
// names its objects after; matching the package digest reads the
// declaration from the registry.
func installedNote(inventory map[string][]block.InstalledProducer, cluster, ref, subject string) note {
	r := block.ParseRef(ref)
	name, source := path.Base(r.Repo), r.Repo+"@"+r.Digest
	next := "pacto block get " + ref + " --detail install --cluster " + cluster
	held, read := inventory[cluster]
	switch {
	case !read:
		return note{result: Unknown, next: next, msg: subject + " needs producer " + name + " on cluster " + cluster + ", whose producer inventory was not read"}
	case !slices.ContainsFunc(held, func(p block.InstalledProducer) bool { return p.Name == name && (p.Source == "" || p.Source == source) }):
		return note{Fail, refusal.ProducerNotInstalled, next, subject + " needs producer " + name + " on cluster " + cluster + ", which does not report it installed"}
	}
	return note{}
}
