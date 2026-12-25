package adapterkit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

// PredicateConformance is the predicate type of a conformance proof: a
// signed OCI referrer on an adapter that says the kit found it implements
// its interface.
const PredicateConformance = "pacto.trianalab.io/adapter-conformance/v1"

// KitVersion is the version of the conformance kit a proof names.
const KitVersion = "v1"

// The results of a render or live leg a proof records; "" for a leg that
// did not run.
const (
	ResultPassed = "passed"
	ResultFailed = "failed"
)

// Proof is the predicate of a conformance proof (D14): the interface it
// was proven against (identity and canonical core digest), the adapter's
// canonical digest, the kit version and fixture seed, the classes it
// serves, the core domains it narrows, each guarantee as verified or
// attested, the render and live results with a hash of the platform values
// used and, for a brownfield adapter, the hashes of its target XRD and of
// each class Composition with the cluster they were read on.
type Proof struct {
	Interface  Identity    `json:"interface"`
	Core       string      `json:"core"`
	Adapter    string      `json:"adapter"`
	Kit        string      `json:"kit"`
	Seed       int64       `json:"seed,omitempty"`
	Serves     []string    `json:"serves,omitempty"`
	Narrows    []string    `json:"narrows,omitempty"`
	Guarantees []Guarantee `json:"guarantees,omitempty"`
	Render     string      `json:"render,omitempty"`
	Live       string      `json:"live,omitempty"`
	Platform   string      `json:"platform,omitempty"`
	Brownfield *Brownfield `json:"brownfield,omitempty"`
}

// ProofOf is the proof predicate the kit derives from its legs: rep, the
// static leg's report, the render leg's report and the live leg's report
// (nil for a leg that did not run). The legs' results, seed, platform hash
// (the live leg's over the render leg's) and brownfield target come from
// the reports; each guarantee reads as the static leg attested it, and
// verified when a passed live leg verified it by its head name (a
// restore.<source> guarantee when it verified the restore echo). Every
// proof is built here: no caller sets a guarantee's status or a leg's
// result itself.
func ProofOf(rep Report, render *RenderReport, live *LiveReport) Proof {
	p := Proof{Interface: rep.Interface, Core: rep.Core, Adapter: rep.Adapter, Kit: KitVersion, Serves: rep.Serves,
		Narrows: rep.Narrows, Guarantees: slices.Clone(rep.Guarantees)}
	if render != nil {
		p.Seed, p.Render, p.Platform = render.Seed, render.Result, render.Platform
	}
	if live == nil {
		return p
	}
	p.Live, p.Brownfield = live.Result, live.Brownfield
	if live.Platform != "" {
		p.Platform = live.Platform
	}
	for i, g := range p.Guarantees {
		head, _, _ := strings.Cut(g.Name, ".")
		if live.Result == ResultPassed && slices.Contains(live.Verified, head) {
			p.Guarantees[i].Status = GuaranteeVerified
		}
	}
	return p
}

// Brownfield is what a brownfield adapter's proof holds of the platform it
// was proven on: the hash of the target XRD's spec, the hash of each class
// Composition's spec by Composition name, and the cluster's identity. The
// operator recomputes it from what the cluster holds now.
type Brownfield struct {
	XRD          string            `json:"xrd"`
	Compositions map[string]string `json:"compositions"`
	Cluster      string            `json:"cluster"`
}

// Stale is why p no longer proves the adapter rep checked, "" when it
// does: another adapter digest, another interface (slug, major or, when
// both name one, signer), another core digest or a failed render or live
// leg.
func (p Proof) Stale(rep Report) string {
	is, was := rep.Interface, p.Interface
	switch {
	case p.Adapter != rep.Adapter:
		return "it proves the adapter " + p.Adapter + ", not " + rep.Adapter
	case is.Slug != was.Slug || is.Major != was.Major || is.Signer != "" && was.Signer != "" && is.Signer != was.Signer:
		return "it proves another interface (" + was.Slug + " signed by " + was.Signer + ")"
	case p.Core != rep.Core:
		return "it proves the core " + p.Core + ", and the interface's core is now " + rep.Core
	case p.Render == ResultFailed || p.Live == ResultFailed:
		return "its render or live leg failed"
	}
	return ""
}

// SpecHash is the hash of obj's spec a brownfield proof records and the
// cluster's reading is compared with: sha256 of its JSON, whose map keys
// encoding/json sorts, so the same spec hashes alike wherever it is read.
func SpecHash(obj map[string]any) string {
	data, _ := json.Marshal(obj["spec"]) //nolint:errchkjson // a decoded object always encodes
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// BrownfieldOf is a brownfield target as cluster holds it now: the hash of
// its XRD's spec and of each of its Compositions' specs, by name.
func BrownfieldOf(cluster string, xrd map[string]any, compositions map[string]map[string]any) Brownfield {
	out := Brownfield{XRD: SpecHash(xrd), Compositions: map[string]string{}, Cluster: cluster}
	for name, c := range compositions {
		out.Compositions[name] = SpecHash(c)
	}
	return out
}

// Drift is how the brownfield target the cluster holds now differs from
// the one p was proven on, "" when it does not (or p is no brownfield
// proof): another cluster, another XRD spec, or a class Composition
// changed, added or removed.
func (p Proof) Drift(now Brownfield) string {
	was := p.Brownfield
	if was == nil {
		return ""
	}
	var out []string
	if was.Cluster != now.Cluster {
		out = append(out, "it was proven on cluster "+was.Cluster+", not "+now.Cluster)
	}
	if was.XRD != now.XRD {
		out = append(out, "the target XRD changed")
	}
	for _, name := range slices.Sorted(maps.Keys(was.Compositions)) {
		if now.Compositions[name] != was.Compositions[name] {
			out = append(out, "the Composition "+name+" changed")
		}
	}
	return strings.Join(out, "; ")
}

// FilesOf is every regular file of fsys by slash path: a bundle's files as
// the kit reads them. A file that does not read is left out, and the kit
// refuses what it then misses.
func FilesOf(fsys fs.FS) map[string][]byte {
	out := map[string][]byte{}
	if fsys == nil {
		return out
	}
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if data, err := fs.ReadFile(fsys, p); err == nil {
			out[p] = data
		}
		return nil
	})
	return out
}

// Proofs is what an installation's trust made of the conformance proofs
// attached to one adapter: Ref as the offering binds it, Publisher the
// verified signer of the adapter bundle ("" when unknown), each proof with
// its signer, Cluster the brownfield target as the cluster holds it now
// (nil when it was not read), Targets every brownfield target the cluster
// holds now by <group>/<Kind> (for a reader that reads the cluster but not
// the adapter's target, see On) and Err why the proofs could not be read,
// which leaves the adapter's conformance unknown, never proven.
type Proofs struct {
	Ref       string
	Publisher string
	Proofs    []SignedProof
	Cluster   *Brownfield
	Targets   map[string]Brownfield
	Err       string
}

// On is a judged for an adapter whose target is the composite kind target
// (<group>/<Kind>): its Cluster is that target as Targets read it, when a
// carries no Cluster of its own.
func (a Proofs) On(target string) Proofs {
	if b, ok := a.Targets[target]; ok && a.Cluster == nil {
		a.Cluster = &b
	}
	return a
}

// SignedProof is one conformance proof: the proof, the trusted attester
// whose signature over it verified and whether that attester is listed
// with attests: [adapter] (block.Publisher.AttestsFor). A proof whose
// signature no attester verifies has no Signer and does not attest.
type SignedProof struct {
	Proof   Proof
	Signer  string
	Attests bool
}

// Judge is what a's proofs say of the adapter rep checked now (D14): held
// when one proof is signed by an attester, not self-attested by the
// adapter's publisher unless byPerson (a person signed the binding),
// names this adapter, interface and core and, for a brownfield adapter,
// matches the cluster's target as it is now. Otherwise unknown says why
// Pacto cannot tell (proofs or a brownfield target not read) or refused
// why no proof holds.
func (a Proofs) Judge(rep Report, byPerson bool) (held bool, unknown, refused string) {
	if a.Err != "" {
		return false, "its conformance proofs could not be read: " + a.Err, ""
	}
	var why []string
	unread := false
	for _, p := range a.Proofs {
		w, u := a.whyNot(p, rep, byPerson)
		if w == "" && !u {
			return true, "", ""
		}
		why, unread = append(why, w), unread || u
	}
	why = slices.DeleteFunc(why, func(w string) bool { return w == "" })
	if unread {
		return false, "its brownfield proof names a target XRD and Compositions the cluster was not read for", ""
	}
	if len(why) == 0 {
		why = []string{"no proof is attached"}
	}
	return false, "", "no conformance proof is valid: " + strings.Join(why, "; ")
}

// whyNot is why p does not prove the adapter rep checked, "" when it
// does; unread when it names a brownfield target the cluster was not read
// for.
func (a Proofs) whyNot(p SignedProof, rep Report, byPerson bool) (why string, unread bool) {
	switch {
	case !p.Attests && p.Signer == "":
		return "a proof is signed by no identity the trust lists with attests: [adapter]", false
	case !p.Attests:
		return p.Signer + " is not trusted to attest adapters", false
	case a.Publisher != "" && p.Signer == a.Publisher && !byPerson:
		return "its publisher " + p.Signer + " attests it and no person signed the offering's binding" +
			" (a person publishes the offering with their own login, or another attester signs a proof)", false
	case p.Proof.Stale(rep) != "":
		return p.Proof.Stale(rep), false
	case p.Proof.Brownfield != nil && a.Cluster == nil:
		return "", true
	case p.Proof.Brownfield != nil && p.Proof.Drift(*a.Cluster) != "":
		return "the platform drifted since its proof: " + p.Proof.Drift(*a.Cluster), false
	}
	return "", false
}
