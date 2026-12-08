package delivery

import (
	"errors"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// producerNotes judges what makes the offering change c renders, read from
// the producers file of the offering r resolved to: the file must hold what
// a producers file holds, name a producer for the Stage's environment, and
// the cluster c renders on must report it installed. An implementing
// offering's producer is the package its bound adapter names, and a
// brownfield adapter that names none renders through the platform's own
// Compositions, which Pacto never installs. A cluster Pacto cannot tell,
// or whose inventory was not read, is Unknown, never installed. An
// offering whose producers file names no producer (none, or one declaring
// only outputs), or one that adopts what already runs (a producer a
// detection observed, or a wrapped workload whose draft carries its own
// XRD and Composition, which the platform team applies): Pacto installs no
// producer for it, so none is judged here.
func producerNotes(in PlanInput, c ProvisionChange, r validation.ResolvedConfigRef) []note {
	subject := "offering " + c.Offering + " of configuration " + c.Configuration
	var out []note
	var ref string
	ad, isPackage := changeAdapter(r, c)
	if isPackage {
		if ref = ad.Binding.Producer; ref == "" {
			return nil
		}
	} else {
		b, _ := offeringBinding(r.OfferingFS) // PlanProvision read it: an unreadable file made the plan Unknown
		if !b.NamesProducer() || b.Adopted() {
			return nil
		}
		for _, f := range producer.CheckBinding(*b, nil, nil) {
			out = append(out, note{Fail, f.Code, "", subject + ": " + producer.OfferingFile + " " + f.Path + ": " + f.Message})
		}
		ref = b.Producers[in.Stage.Environment]
	}
	switch {
	case ref == "":
		return append(out, note{Fail, refusal.OfferingWithoutProducer, "pacto block plan offering/" + c.Offering + " --action edit",
			subject + " names no producer for environment " + in.Stage.Environment + " in " + producer.OfferingFile})
	case c.Cluster == "" && c.RendersOn == producer.RendersOnControlPlane:
		return append(out, note{result: Unknown, msg: subject + " renders on the control plane, and Pacto cannot tell the hub this cluster joined"})
	case c.Cluster == "":
		return append(out, note{result: Unknown, msg: subject + " renders on the Stage's cluster, and Pacto cannot tell which cluster that is"})
	}
	return append(out, installedNote(in.Place, c.Cluster, ref, subject, isPackage))
}

// installedNote is whether the cluster place.Producers lists reports the
// producer ref installed: Fail when its inventory was read and lacks it,
// Unknown when it, or the package ref declares, was not read. The rule is
// block.HostedInstalled's and the CLI's install view's, never by name: a
// hosted producer counts only with ref's artifact as its Source, the one
// whose content the cluster's objects match; a package producer only when
// the cluster lists ref's own digest or the package digest its artifact
// declares. When isPackage, ref is the package itself (an adapter's
// producer), never an artifact that declares one, so a cluster that lists
// neither its source nor its digest does not hold it.
func installedNote(place RenderPlace, cluster, ref, subject string, isPackage bool) note {
	r := block.ParseRef(ref)
	name, source := path.Base(r.Repo), r.Repo+"@"+r.Digest
	next := "pacto block get " + ref + " --detail install --cluster " + cluster
	held, read := place.Producers[cluster]
	if !read {
		msg := subject + " needs producer " + name + " on cluster " + cluster + ", whose producer inventory was not read"
		if place.Unread != "" {
			msg += ": " + place.Unread
		}
		return note{result: Unknown, next: place.unreadNext(next), msg: msg}
	}
	// A ref that is itself the package (an adapter's producer names the
	// Crossplane package) is installed when the cluster lists its digest.
	if slices.ContainsFunc(held, func(p block.InstalledProducer) bool { return p.Source == source || p.Digest == r.Digest }) {
		return note{}
	}
	notInstalled := note{Fail, refusal.ProducerNotInstalled, next,
		subject + " needs producer " + name + " on cluster " + cluster + ", which does not report it installed"}
	if isPackage {
		return notInstalled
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
	return notInstalled
}
