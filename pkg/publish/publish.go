// Package publish decides and carries out `pacto publish`: what a contract's
// publish section declares, as the version the contract states, never over an
// existing tag. It builds nothing and runs nothing itself: builders, signing
// and SBOMs come through Tools, and the registry through Registry. Every step
// re-reads the registry, so a publish that stopped halfway finishes when run
// again from the same revision, and running it twice changes nothing the
// second time.
//
// Experimental: not covered by semantic versioning. This API may change in a
// minor release.
package publish

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// State is what the registry holds for one artifact's tag.
type State string

// The five states. Only absent is ever written.
const (
	// Absent: the registry answered that the tag does not exist.
	Absent State = "absent"
	// Identical: the tag holds exactly the digest Pacto computed.
	Identical State = "identical"
	// Adopt: the tag's provenance says this version from this revision, so an
	// earlier publish pushed it. Apply reuses its digest only when it is
	// signed by the configured identity, and refuses it as a conflict
	// otherwise: provenance annotations are not signed. A bundle is adopted
	// too when it holds the same declared contract and cited inputs (only the
	// inferred record differs).
	Adopt State = "adopt"
	// Conflict: the tag holds something else. Nothing is overwritten.
	Conflict State = "conflict"
	// Unreadable: the registry could not be read. Unreadable is never absent.
	Unreadable State = "unreadable"
)

// Provenance annotations Pacto stamps on every manifest it pushes.
const (
	AnnotationVersion  = "org.opencontainers.image.version"
	AnnotationRevision = delivery.SourceRevisionAnnotation
	// AnnotationSource names the source repository that built an artifact.
	AnnotationSource = "org.opencontainers.image.source"
)

// BundleItem is the name the contract bundle has among the plan's items.
const BundleItem = "bundle"

// Item is one thing publish writes and what the registry holds for it.
type Item struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Ref is repo:tag.
	Ref    string `json:"ref"`
	State  State  `json:"state"`
	Digest string `json:"digest,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Err classifies a conflict for the caller (errors.Is), such as
	// ErrForeignSignature.
	Err error `json:"-"`
}

// Check is one of Pacto's own checks. A failed check refuses the publish
// and carries its catalog code, the input it is about (Path) and the next
// step; Failed builds one.
type Check struct {
	Name    string       `json:"name"`
	Passed  bool         `json:"passed"`
	Message string       `json:"message"`
	Code    refusal.Code `json:"code,omitempty"`
	Path    string       `json:"path,omitempty"`
	Next    string       `json:"next,omitempty"`
}

// Failed is the failed check name, about the input at path, refused with
// code and the catalog's next step for it.
func Failed(name, path string, code refusal.Code, msg string) Check {
	e, _ := refusal.Lookup(code)
	return Check{Name: name, Message: msg, Code: code, Path: path, Next: e.Next}
}

// Refusals are what refuses p, each as a refusal of the version: every
// failed check, then every tag that conflicts or could not be read.
func (p Plan) Refusals() []*refusal.Refusal {
	subject := p.Service + " " + p.Version
	var out []*refusal.Refusal
	for _, ch := range p.Checks {
		switch {
		case ch.Passed:
		case ch.Code == refusal.VersionBumpRequired && p.RequiredBump != "": // the version rule compared with a baseline
			pr, _ := VersionRefusal(p, time.Time{})
			out = append(out, pr.Refusal())
		default:
			out = append(out, refusal.New(ch.Code, ch.Path, ch.Message).WithSubject(subject).WithCLI(ch.Next))
		}
	}
	for _, it := range p.Items {
		switch it.State {
		case Conflict:
			out = append(out, refusal.New(refusal.VersionConflict, "service.version", it.Ref+" is conflict: "+it.Reason).
				WithSubject(subject).WithCLI("set service.version to a higher version and publish again").WithMCP("pacto_publish_plan"))
		case Unreadable:
			out = append(out, refusal.New(refusal.RegistryUnreadable, it.Ref, it.Reason).WithSubject(subject).WithMCP("pacto_publish_plan"))
		}
	}
	return out
}

// Plan is what publishing this version would do, decided without writing.
type Plan struct {
	Service  string `json:"service"`
	Version  string `json:"version"`
	Revision string `json:"revision"`
	// Baseline is the highest published version below Version.
	Baseline       string    `json:"baseline,omitempty"`
	Classification string    `json:"classification,omitempty"`
	RequiredBump   diff.Bump `json:"requiredBump,omitempty"`
	Checks         []Check   `json:"checks"`
	// Items are the artifacts in declaration order, then the bundle.
	Items []Item `json:"items"`
	// Ready is true when every check passed and nothing conflicts or is unreadable.
	Ready bool `json:"ready"`
	// Missing counts the absent items: what a publish would write.
	Missing int `json:"missing"`
	// ContractOnly is a version that is only a contract: nothing is built and
	// only the bundle is written and signed.
	ContractOnly bool `json:"contractOnly,omitempty"`
	// Deploy is the deploy artifact a contract-only version reuses, as
	// repo@digest, or "none".
	Deploy string `json:"deploy,omitempty"`
	// pub is the publish section the plan decided, which Apply carries out.
	pub *contract.Publish
}

// Input is a validated local bundle and where it was built from.
type Input struct {
	Bundle *contract.Bundle
	// Revision is the source revision (a git commit), stamped on every manifest.
	Revision string
	// Source is the source repository URL, stamped as
	// org.opencontainers.image.source on built artifacts; empty stamps none.
	// The contract bundle never carries it, so its digest stays deterministic.
	Source string
	// Checks are checks the caller ran (validation, local references, the lock).
	Checks []Check
	// Preflight, when set, returns more checks once the items are decided, so
	// a check that only matters for what will be written (a builder, a
	// signer, a clean checkout) can pass when nothing will be.
	Preflight func(Plan) []Check
	// Publish, when set, is the publish section to carry out in place of the
	// contract's: one Pacto derived from the folder.
	Publish *contract.Publish
	// Builtin builds an artifact, by name, in place of Tools.Build.
	Builtin map[string]Builtin
	// Images are the images the publish deploys without building them
	// (supplied or pinned by digest); Apply adds each image artifact it
	// builds and records them all with the bundle.
	Images []ImageRecord
	// Created, when set, is stamped on every artifact as AnnotationCreated:
	// the commit time, so two publishes of one commit stamp the same value.
	Created string
	// ContractOnly publishes the bundle alone, whatever the publish section
	// lists: no artifact is built and only the bundle is signed. The caller
	// names who signs, so it passes the sign check in Checks.
	ContractOnly bool
	// BaselineDeploy is the deploy artifact a contract-only version reuses,
	// repo@digest; empty means none.
	BaselineDeploy string
	// VEX are the VEX documents of the contract directory's vex/ folder,
	// attached to every image this publish builds.
	VEX []VEXFile
}

// Builtin builds one artifact into out, as Tools.Build does, with what
// Pacto runs or assembles itself.
type Builtin func(ctx context.Context, out string, env []string) error

// Layout names the repositories a derived publish section writes to under
// registry, for the service name whose workload runs an image from
// imageRepo ("" for none): the bundle at <registry>/<name>, or
// <registry>/contracts/<name> when the image already lives there; the
// image's own repository when it is under registry and not a Docker Hub
// official image, else <registry>/images/<name>; the deploy artifact at
// <registry>/deploy/<name>.
func Layout(registry, name, imageRepo string) (bundle, image, deploy string) {
	bundle, image, deploy = registry+"/"+name, registry+"/images/"+name, registry+"/deploy/"+name
	if strings.HasPrefix(imageRepo, registry+"/") && !strings.HasPrefix(imageRepo, "docker.io/library/") {
		image = imageRepo
	}
	if image == bundle {
		bundle = registry + "/contracts/" + name
	}
	return bundle, image, deploy
}

// AltLayout is the bundle repository Layout did not pick: a version there
// means the bundle repository moved.
func AltLayout(registry, name, imageRepo string) string {
	if bundle, _, _ := Layout(registry, name, imageRepo); bundle == registry+"/"+name {
		return registry + "/contracts/" + name
	}
	return registry + "/" + name
}

// Repo turns a publish ref (oci://host/path) into a repository reference.
func Repo(ref string) string { return contract.TrimOCIScheme(ref) }

// Decide is the registry decision for one tag: unreadable when err is not nil,
// absent when nothing is there, identical when it holds digest, adopt when its
// provenance says this version from this revision, conflict otherwise.
func Decide(remote *Remote, err error, digest, version, revision string) (State, string) {
	switch {
	case err != nil:
		return Unreadable, "the registry could not be read: " + err.Error()
	case remote == nil:
		return Absent, ""
	case digest != "" && remote.Digest == digest:
		return Identical, ""
	case revision != "" && remote.Annotations[AnnotationRevision] == revision && remote.Annotations[AnnotationVersion] == version:
		return Adopt, "its provenance says an earlier publish of this version from this revision pushed it"
	}
	why := "the tag holds " + remote.Digest + ", which this publish did not compute"
	var prov []string // only what the manifest says: a bundle carries no provenance
	if v := remote.Annotations[AnnotationVersion]; v != "" {
		prov = append(prov, "version "+v)
	}
	if r := remote.Annotations[AnnotationRevision]; r != "" {
		prov = append(prov, "revision "+r)
	}
	if len(prov) > 0 {
		why += " (" + strings.Join(prov, ", ") + ")"
	}
	return Conflict, why + "; it is never overwritten" + NextVersion
}

// NextVersion is what to do about a tag publish will not write over.
const NextVersion = ": publish a higher service.version"

// MakePlan runs Pacto's checks and decides every item against the registry.
// It writes nothing.
func MakePlan(ctx context.Context, reg Registry, in Input) Plan {
	c := in.Bundle.Contract
	p := Plan{Service: c.Service.Name, Version: c.Service.Version, Revision: in.Revision, Checks: append([]Check{}, in.Checks...)}
	pub := in.Publish
	if pub == nil {
		pub = c.Publish
	}
	if pub == nil {
		p.Checks = append(p.Checks, Failed("publish", "publish", refusal.PublishSectionMissing, "the contract declares no publish section (pactoVersion 2.1); pacto ci --publish derives one from the folder"))
		return p
	}
	p.pub = pub
	if in.ContractOnly {
		p.ContractOnly, p.Deploy = true, cmp.Or(in.BaselineDeploy, "none")
		p.Checks = append(p.Checks, revisionCheck(in.Revision), versionCheck(ctx, reg, Repo(pub.Bundle), in.Bundle, &p))
	} else {
		p.Checks = append(p.Checks, signCheck(pub), refsCheck(pub), sbomCheck(pub), revisionCheck(in.Revision), versionCheck(ctx, reg, Repo(pub.Bundle), in.Bundle, &p))
		p.Items = artifactItems(ctx, reg, pub, p.Version, in.Revision)
	}
	ref := Repo(pub.Bundle) + ":" + p.Version
	ds, err := oci.BundleDigests(in.Bundle)
	r, headErr := reg.Head(ctx, ref)
	remoteDigest := "" // r is nil on Absent and on a head error
	if r != nil {
		remoteDigest = r.Digest
	}
	// A tag an older Pacto wrote holds the legacy digest of the same content:
	// identical, never a conflict.
	st, why := Decide(r, headErr, ds.For(remoteDigest), p.Version, "")
	if err != nil {
		st, why = Unreadable, "the bundle could not be packed: "+err.Error()
	}
	if st == Conflict {
		st, why = inferredOnly(ctx, reg, Repo(pub.Bundle)+"@"+r.Digest, in.Bundle, p.Version, why)
	}
	bundle := item(BundleItem, BundleItem, ref, st, why, r)
	if st == Absent {
		bundle.Digest = ds.Typed
	}
	p.Items = append(p.Items, bundle)

	p.Ready = true
	for _, it := range p.Items {
		p.Ready = p.Ready && it.State != Conflict && it.State != Unreadable
		if it.State == Absent {
			p.Missing++
		}
	}
	if in.Preflight != nil {
		p.Checks = agreeSign(append(p.Checks, in.Preflight(p)...))
	}
	for _, ch := range p.Checks {
		p.Ready = p.Ready && ch.Passed
	}
	return p
}

// artifactItems decides every declared artifact's version tag.
func artifactItems(ctx context.Context, reg Registry, pub *contract.Publish, version, revision string) []Item {
	var items []Item
	for _, a := range pub.Artifacts {
		ref := Repo(a.Ref) + ":" + version
		r, err := reg.Head(ctx, ref)
		st, why := Decide(r, err, "", version, revision)
		items = append(items, item(a.Name, a.Type, ref, st, why, r))
	}
	return items
}

// inferredOnly decides a bundle tag that conflicts with the local bundle:
// adopt when only the inferred record differs and its cited inputs match, so
// nothing is republished, and a conflict that asks for a patch when the
// sources differ. Otherwise, or when the tag cannot be pulled, why stands.
// pinned is the digest the tag's Head returned, so the content compared is the
// content adopted and verified, even when the tag moves meanwhile.
func inferredOnly(ctx context.Context, reg Registry, pinned string, local *contract.Bundle, version, why string) (State, string) {
	remote, err := reg.Pull(ctx, pinned)
	if err != nil {
		return Conflict, why
	}
	unchanged, what := contract.InferredUnchanged(remote, local, oci.BundleDigest)
	switch {
	case unchanged:
		return Adopt, "only the inferred record differs (" + what + "): not republished"
	case what != "":
		return Conflict, "only the inferred record changed since " + version + ", so a patch is enough" + NextVersion
	}
	return Conflict, why
}

func item(name, typ, ref string, st State, why string, r *Remote) Item {
	it := Item{Name: name, Type: typ, Ref: ref, State: st, Reason: why}
	if r != nil {
		it.Digest = r.Digest
	}
	return it
}

// SignOf is pub's signer: the declared publish.sign, or the zero value (keyless
// as the identity the CI token names) when pub or its sign is nil.
func SignOf(pub *contract.Publish) contract.PublishSign {
	if pub == nil || pub.Sign == nil {
		return contract.PublishSign{}
	}
	return *pub.Sign
}

// KeylessUnchecked is the sign check of a plan that signs keyless (cold
// test 9, M18): a plan reads no OIDC token, so it says what publish would
// do and that the token is unknown until then, never that it signed.
const KeylessUnchecked = "would sign keyless as the CI identity an OIDC token names; this plan reads no token, " +
	"so whether one is present is unknown until publish runs"

// SignerCheck names the preflight check that loads the signer.
const SignerCheck = "signing key"

// agreeSign keeps one sign verdict (cold test 10, C28): a signer the
// preflight could not load fails the sign check itself, so a plan never says
// it would sign beside a signer that fails.
func agreeSign(checks []Check) []Check {
	i := slices.IndexFunc(checks, func(c Check) bool { return c.Name == SignerCheck && !c.Passed })
	j := slices.IndexFunc(checks, func(c Check) bool { return c.Name == "sign" })
	if i < 0 || j < 0 {
		return checks
	}
	checks[j] = checks[i]
	checks[j].Name = "sign"
	return slices.Delete(checks, i, i+1)
}

func signCheck(pub *contract.Publish) Check {
	s := SignOf(pub)
	if s.Key == "" && s.KMS == "" && s.TransparencyLog != nil && !*s.TransparencyLog {
		return Failed("sign", "publish.sign", refusal.SigningNeedsTransparencyLog, "keyless signing needs the transparency log: a short-lived certificate verifies only at the time the log saw it")
	}
	if pub.Sign == nil {
		return Check{Name: "sign", Passed: true, Message: KeylessUnchecked}
	}
	return Check{Name: "sign", Passed: true, Message: "would sign with Sigstore (" + signMethod(s) + ")"}
}

func signMethod(s contract.PublishSign) string {
	switch {
	case s.Key != "":
		return "key " + s.Key
	case s.KMS != "":
		return "kms " + s.KMS
	case s.Identity == "":
		return "keyless (identity from the OIDC token)"
	}
	return "keyless as " + s.Identity
}

// refsCheck refuses two items in one repository: they share the version tag,
// so the second would find the first's digest there and never be written.
func refsCheck(pub *contract.Publish) Check {
	seen := map[string]string{Repo(pub.Bundle): BundleItem}
	for _, a := range pub.Artifacts {
		repo := Repo(a.Ref)
		if other, ok := seen[repo]; ok {
			return Failed("refs", "publish.artifacts["+a.Name+"].ref", refusal.ArtifactRepositoryShared, fmt.Sprintf("%s and %s are both published to %s, where they would share the version tag; give each its own repository", other, a.Name, repo))
		}
		seen[repo] = a.Name
	}
	return Check{Name: "refs", Passed: true, Message: "every item has its own repository"}
}

// sbomCheck refuses an SBOM on an image the dockerfile builder builds: docker
// buildx writes no SBOM file, so whatever sits at the path would be attached
// and signed as this build's.
func sbomCheck(pub *contract.Publish) Check {
	for _, a := range pub.Artifacts {
		if a.SBOM != "" && a.Build.Dockerfile != nil {
			return Failed("sbom", "publish.artifacts["+a.Name+"].sbom", refusal.SBOMNotProduced, a.Name+" is built from a Dockerfile, which writes no SBOM file, so "+a.SBOM+
				" would not be this build's; build it with a command that writes the SBOM, or drop sbom")
		}
	}
	return Check{Name: "sbom", Passed: true, Message: "every SBOM is written by the build of its image"}
}

func revisionCheck(rev string) Check {
	if rev == "" {
		return Failed("revision", "--revision", refusal.RevisionMissing, "no source revision: run inside a git checkout or pass --revision, so a publish that stops halfway can finish")
	}
	return Check{Name: "revision", Passed: true, Message: "source revision " + rev}
}

// versionCheck is the version rule: the change from the highest published
// version below this one decides the smallest bump allowed. When that version
// is a release candidate, the change from the highest final release below this
// one must satisfy the rule too: a candidate's fixes are exempt only from the
// bump the candidate line itself already carries.
func versionCheck(ctx context.Context, reg Registry, repo string, b *contract.Bundle, p *Plan) Check {
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return Failed("version", repo, refusal.RegistryUnreadable, "the published versions could not be listed: "+err.Error())
	}
	bases := Bases(tags, p.Version)
	if len(bases) == 0 {
		return Check{Name: "version", Passed: true, Message: "no earlier version is published, so any version is accepted"}
	}
	var ch Check
	for _, base := range bases {
		if ch = bumpCheck(ctx, reg, b, p, repo, base); !ch.Passed {
			return ch
		}
	}
	return ch
}

// Bases are the published versions the version rule judges version against,
// the final release first: the highest semver tag below version and, when
// that is a release candidate, the highest final release below it too. An
// empty version is above every tag.
func Bases(tags []string, version string) []string {
	var bases []string
	for _, t := range semver.Filter(tags) { // newest first
		if version != "" && semver.Compare(t, version) >= 0 {
			continue
		}
		if len(bases) == 0 || !prerelease(t) {
			bases = append([]string{t}, bases...)
		}
		if !prerelease(t) {
			break
		}
	}
	return bases
}

// bumpCheck is the version rule against one published version, which it
// records as the plan's baseline.
func bumpCheck(ctx context.Context, reg Registry, b *contract.Bundle, p *Plan, repo, baseline string) Check {
	p.Baseline = baseline
	base, err := reg.Pull(ctx, repo+":"+baseline)
	if err != nil {
		p.Classification, p.RequiredBump = "", "" // no comparison with this baseline was made
		return Failed("version", repo+":"+baseline, refusal.RegistryUnreadable, "the published "+baseline+" could not be read: "+err.Error())
	}
	d := diff.Compare(ctx, base.Contract, b.Contract, base.FS, b.FS)
	p.Classification, p.RequiredBump = d.Classification.String(), diff.RequiredBump(d.Classification, baseline)
	if err := diff.CheckBump(baseline, p.Version, p.RequiredBump); err != nil {
		ch := Failed("version", "service.version", refusal.VersionBumpRequired, d.Classification.String()+" since "+baseline+": "+err.Error())
		if floor, ferr := diff.Floor(baseline, p.RequiredBump); ferr == nil {
			ch.Next = "pacto publish --set service.version=" + floor
		}
		return ch
	}
	ch := Check{Name: "version", Passed: true, Message: fmt.Sprintf("%s since %s needs a %s bump", d.Classification, baseline, p.RequiredBump)}
	if d.Classification == diff.PotentialBreaking {
		ch.Message += "; Pacto could not tell whether it breaks a consumer, so a minor is enough"
	}
	return ch
}

// VersionRefusal is the version rule's refusal of p, kept as a signed record
// where a supervising person looks: false when the rule did not refuse it
// after comparing with a published baseline.
func VersionRefusal(p Plan, at time.Time) (delivery.PublishRefusal, bool) {
	for _, ch := range p.Checks {
		if ch.Name == "version" && !ch.Passed && p.RequiredBump != "" {
			return delivery.PublishRefusal{Service: p.Service, Version: p.Version, Baseline: p.Baseline, Classification: p.Classification,
				RequiredBump: string(p.RequiredBump), Message: ch.Message, At: at.UTC().Format(time.RFC3339)}, true
		}
	}
	return delivery.PublishRefusal{}, false
}

// prerelease reports whether the semver tag t is a release candidate.
func prerelease(t string) bool {
	v, err := semver.Parse(t, semver.Lenient)
	return err == nil && v.Prerelease() != ""
}

// envName is the environment variable suffix of an artifact name.
func envName(name string) string { return strings.ToUpper(strings.ReplaceAll(name, "-", "_")) }

// contractRef is the digest-pinned contract reference the deploy artifact carries.
func contractRef(bundleRepo, digest string) string { return "oci://" + bundleRepo + "@" + digest }
