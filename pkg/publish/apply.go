package publish

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Tools run what Pacto does not do itself. internal/app implements them by
// running docker buildx or the declared command, reading files and signing
// with sigstore-go.
type Tools interface {
	// Build runs a's builder, which writes the artifact to out. env holds
	// PACTO_OUT, PACTO_VERSION, PACTO_REVISION and PACTO_DIGEST_<NAME> /
	// PACTO_REF_<NAME> for every artifact already built.
	Build(ctx context.Context, a contract.PublishArtifact, out string, env []string) error
	// Verify returns nil when ref (repo@digest) carries a valid signature by
	// the configured identity.
	Verify(ctx context.Context, sign contract.PublishSign, ref string) error
	// Sign signs ref (repo@digest) unless Verify passes; signed says whether
	// it wrote one.
	Sign(ctx context.Context, sign contract.PublishSign, ref string) (signed bool, err error)
	// SBOM reads a file the build wrote, its SBOM or its scan result, at
	// path relative to the contract directory. A file written before the
	// build started is ErrWrittenBeforeBuild.
	SBOM(path string) ([]byte, error)
	// Scan runs the SBOM generator and scanner binaries on PATH for the image
	// ref (repo@digest): it makes an SBOM unless sbom is set, then scans the
	// SBOM. Pacto never scans itself. A missing or failing tool is a note, and
	// the output it could not make is left empty.
	Scan(ctx context.Context, ref string, sbom []byte) (ScanOutput, error)
}

// ScanOutput is what Tools.Scan made: an SBOM of SBOMType when it was asked
// for one, the scanner's raw output, the tools that ran (name and version)
// and what it could not do.
type ScanOutput struct {
	SBOM     []byte
	SBOMType string
	Scan     []byte
	Tool     string
	Notes    []string
}

// ErrWrittenBeforeBuild is a file the build declares it writes that is older
// than the build: it is not this build's output and is never attached.
var ErrWrittenBeforeBuild = errors.New("written before the build started")

// ErrNotReady is a publish refused by its plan: a failed check, a conflict or
// an unreadable registry. Nothing was written.
var ErrNotReady = errors.New("publish refused")

// refusedError is a publish its plan refused: ErrNotReady, saying why as
// Refusal does, and the plan's first refusal, so a caller reads its code.
type refusedError struct {
	why   string
	first *refusal.Refusal
}

func (e *refusedError) Error() string   { return ErrNotReady.Error() + ": " + e.why }
func (e *refusedError) Unwrap() []error { return []error{ErrNotReady, e.first} }

// ErrTagRace is a tag another publish wrote while this one ran: found just
// before writing it, or read back right after. Nothing is overwritten.
var ErrTagRace = errors.New("lost a tag to a concurrent publish")

// ErrForeignSignature marks an item whose tag holds this version's
// provenance without a signature by the configured identity.
var ErrForeignSignature = errors.New("not signed by the configured identity")

// Result is what a publish did.
type Result struct {
	Plan Plan `json:"plan"`
	// Actions lists every registry write, in order. Empty means nothing new
	// was published.
	Actions []string `json:"actions"`
	// Digests maps every item name to the digest published under it.
	Digests map[string]string `json:"digests"`
	// SBOMs maps an image artifact's name to its SBOM referrer's digest.
	SBOMs map[string]string `json:"sboms,omitempty"`
	// Scans maps an image artifact's name to its scan referrer's digest, and
	// VEX to the digests of the VEX referrers attached to it.
	Scans map[string]string   `json:"scans,omitempty"`
	VEX   map[string][]string `json:"vex,omitempty"`
	// Deploy is the deploy artifact as repo@digest, when there is one.
	Deploy string `json:"deploy,omitempty"`
	// Refusal says where a version-rule refusal was kept, signed, or why it
	// could not be. It never changes the publish's outcome.
	Refusal string `json:"refusal,omitempty"`
	// Index says where this version's organization index entry was written,
	// or why it was not. It never changes the publish's outcome.
	Index string `json:"index,omitempty"`
	// Notes are what deriving the version found worth saying, such as a
	// higher tag it ignored.
	Notes []string `json:"notes,omitempty"`
	// Images are the images this publish deploys, sorted by name, and
	// ImagesRecord the digest of the signed referrer of the bundle that
	// lists them; both empty when it deploys none.
	Images       []ImageRecord `json:"images,omitempty"`
	ImagesRecord string        `json:"imagesRecord,omitempty"`
	// Signer is who signed what this publish wrote, as the caller names it:
	// keyless (<identity>), key <path> or kms <uri>.
	Signer string `json:"signer,omitempty"`
}

// Apply plans, then publishes what is absent: builds it, pushes it by digest,
// attaches SBOMs, signs every digest, pushes the bundle and writes the tags,
// the deploy artifact's last. Its tag is the commit point: once it exists,
// everything it points at exists and is signed.
func Apply(ctx context.Context, reg Registry, tools Tools, in Input) (*Result, error) {
	p := MakePlan(ctx, reg, in)
	if p.Ready {
		adoptOnlySigned(ctx, tools, p.pub, &p)
	}
	res := &Result{Plan: p, Actions: []string{}, Digests: map[string]string{}, SBOMs: map[string]string{}, Scans: map[string]string{}, VEX: map[string][]string{}}
	if !p.Ready {
		return res, &refusedError{why: Refusal(p), first: p.Refusals()[0]}
	}
	r := &applier{ctx: ctx, reg: reg, tools: tools, in: in, res: res, pub: p.pub}
	if err := r.write(); err != nil {
		return res, err
	}
	if err := signAll(ctx, tools, SignOf(r.pub), r.pub, Repo(r.pub.Bundle), res); err != nil {
		return res, err
	}
	// The deploy artifact's tag goes last: it is the commit point.
	tags := r.tags
	if r.deployTag != nil {
		tags = append(tags, r.deployTag)
	}
	for _, tag := range tags {
		if err := tag(); err != nil {
			return res, fmt.Errorf("tagging: %w", err)
		}
	}
	if len(tags) > 0 {
		res.Actions = append(res.Actions, fmt.Sprintf("tagged %s %s", words.Count(len(tags), "artifact", "artifacts"), p.Version))
	}
	return res, nil
}

// write builds and pushes what the plan found absent: the artifacts, the
// bundle and the images record, or only the bundle for a contract-only
// version.
func (r *applier) write() error {
	if r.res.Plan.ContractOnly {
		return r.bundle()
	}
	if err := r.artifacts(); err != nil {
		return err
	}
	if err := r.bundle(); err != nil {
		return err
	}
	return r.images()
}

// DraftPrefix starts every draft tag: draft-<n>, never a semver tag, so no
// version rule, baseline or derived version ever reads one.
const DraftPrefix = "draft-"

// maxDraft bounds a draft number: a larger tag someone pushed is ignored,
// so the next number never overflows.
const maxDraft = 1 << 30

// NextDraft is the number after the highest prefix<n> tag in tags, 1 when
// there is none. Only tags a record names a draft by count (<n> with no
// leading zero, at most maxDraft); any other is ignored.
func NextDraft(tags []string, prefix string) int {
	high := 0
	for _, t := range tags {
		if n, ok := DraftNumber(t, prefix); ok && n > high {
			high = n
		}
	}
	return high + 1
}

// DraftNumber is the <n> of a prefix<n> tag a record names a draft by (no
// leading zero, at most maxDraft); ok is false for any other tag.
func DraftNumber(tag, prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(tag, prefix)
	n, err := strconv.ParseUint(rest, 10, 31)
	if !ok || err != nil || strings.HasPrefix(rest, "0") || n > maxDraft {
		return 0, false
	}
	return int(n), true
}

// ApplyDraft writes the bundle under the next free draft-<n> tag of its
// bundle repository and returns that tag: write-once, never over an existing
// tag, signed only when sign. A tag another run took meanwhile is retried
// once at the next number; a second loss is ErrTagRace.
func ApplyDraft(ctx context.Context, reg Registry, tools Tools, in Input, sign bool) (*Result, string, error) {
	pub := cmp.Or(in.Publish, in.Bundle.Contract.Publish)
	if pub == nil {
		return nil, "", errors.New("a draft needs a bundle repository: pass the publish section")
	}
	repo := Repo(pub.Bundle)
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return nil, "", fmt.Errorf("listing the drafts in %s: %w", repo, err)
	}
	digest, err := oci.BundleDigest(in.Bundle)
	if err != nil {
		return nil, "", fmt.Errorf("packing the bundle: %w", err)
	}
	res := &Result{Plan: Plan{Service: in.Bundle.Contract.Service.Name, Revision: in.Revision, ContractOnly: true, Ready: true, Missing: 1, pub: pub},
		Actions: []string{}, Digests: map[string]string{}}
	r := &applier{ctx: ctx, reg: reg, tools: tools, in: in, res: res, pub: pub}
	n, lost := NextDraft(tags, DraftPrefix), error(nil)
	for try := range 2 {
		tag := DraftPrefix + strconv.Itoa(n+try)
		if lost, err = r.draft(repo, tag, digest, sign); err != nil {
			return res, "", err
		}
		if lost == nil {
			res.Actions = append(res.Actions, "tagged the draft "+repo+":"+tag)
			return res, tag, nil
		}
	}
	return res, "", fmt.Errorf("two draft tags were taken while this run wrote one: %w", lost)
}

// draft tries to write the bundle as repo:tag. lost is the race when another
// run holds tag; err is any other failure.
func (r *applier) draft(repo, tag, digest string, sign bool) (lost, err error) {
	now, err := r.reg.Head(r.ctx, repo+":"+tag)
	switch st, why := Decide(now, err, "", tag, ""); st {
	case Absent:
	case Unreadable:
		return nil, errors.New(why)
	default:
		return fmt.Errorf("%w: %s holds %s; it is never overwritten", ErrTagRace, repo+":"+tag, now.Digest), nil
	}
	r.res.Plan.Version, r.tags = tag, nil
	r.res.Plan.Items = []Item{{Name: BundleItem, Type: BundleItem, Ref: repo + ":" + tag, State: Absent, Digest: digest}}
	if err := r.bundle(); err != nil {
		return nil, err
	}
	if sign { // before the tag; Tools.Sign skips a digest it already signed
		if err := signAll(r.ctx, r.tools, SignOf(r.pub), r.pub, repo, r.res); err != nil {
			return nil, err
		}
	}
	if err := r.tags[0](); err != nil {
		if errors.Is(err, ErrTagRace) {
			return err, nil
		}
		return nil, fmt.Errorf("tagging: %w", err)
	}
	return nil, nil
}

// adoptOnlySigned turns an adopted tag that carries no signature by the
// configured identity into a conflict. Provenance annotations are unsigned:
// anyone who can push can write them, and a tag Pacto wrote was signed before
// it was tagged. Signing such a tag would sign someone else's content.
func adoptOnlySigned(ctx context.Context, tools Tools, pub *contract.Publish, p *Plan) {
	for i, it := range p.Items {
		if it.State != Adopt {
			continue
		}
		if err := tools.Verify(ctx, SignOf(pub), strings.TrimSuffix(it.Ref, ":"+p.Version)+"@"+it.Digest); err != nil {
			p.Items[i].State, p.Ready = Conflict, false
			p.Items[i].Err = fmt.Errorf("%w: %w", ErrForeignSignature, err)
			p.Items[i].Reason = "the tag holds " + it.Digest + " with this version's provenance, but no signature by the configured identity, " +
				"so Pacto did not publish it; it is never signed or overwritten (" + err.Error() + ")" + NextVersion
		}
	}
}

// applier carries one publish: what it pushed and the tags it still owes.
type applier struct {
	ctx       context.Context
	reg       Registry
	tools     Tools
	in        Input
	res       *Result
	pub       *contract.Publish
	tags      []func() error
	deployTag func() error
}

// artifacts builds and pushes every absent artifact in declaration order,
// reusing what is already there, and attaches the SBOMs, scans and VEX of
// the images it builds.
func (r *applier) artifacts() error {
	p, version := r.res.Plan, r.res.Plan.Version
	bundleRepo, bundleDigest := Repo(r.pub.Bundle), p.Items[len(p.Items)-1].Digest
	env := []string{"PACTO_VERSION=" + version, "PACTO_REVISION=" + r.in.Revision}
	for i, a := range r.pub.Artifacts {
		repo, digest := Repo(a.Ref), p.Items[i].Digest
		if p.Items[i].State == Absent {
			ann := map[string]string{AnnotationVersion: version, AnnotationRevision: r.in.Revision}
			if r.in.Created != "" {
				ann[AnnotationCreated] = r.in.Created
			}
			if r.in.Source != "" {
				ann[AnnotationSource] = r.in.Source
			}
			if a.Name == r.pub.Deploy {
				ann[delivery.ContractAnnotation] = contractRef(bundleRepo, bundleDigest)
			}
			var err error
			if digest, err = buildAndPush(r.ctx, r.reg, r.tools, a, r.in.Builtin[a.Name], env, ann); err != nil {
				return fmt.Errorf("%s: %w", a.Name, err)
			}
			r.res.Actions = append(r.res.Actions, "pushed "+a.Name+" "+repo+"@"+digest)
			r.owe(a.Name == r.pub.Deploy, repo, digest)
		}
		r.res.Digests[a.Name] = digest
		if a.Name == r.pub.Deploy {
			r.res.Deploy = repo + "@" + digest
		}
		env = append(env, "PACTO_DIGEST_"+envName(a.Name)+"="+digest, "PACTO_REF_"+envName(a.Name)+"="+repo)
		if a.SBOM != "" {
			sbom, err := attachSBOM(r.ctx, r.reg, r.tools, SignOf(r.pub), a.SBOM, repo, digest, version, r.in.Revision, r.res, r.evidenceAnn(ActionSBOMAttached, ""))
			if err != nil {
				return fmt.Errorf("SBOM of %s: %w", a.Name, err)
			}
			r.res.SBOMs[a.Name] = sbom
		}
		if p.Items[i].State == Absent && a.Type == contract.ArtifactImage {
			if err := r.evidence(a, repo, digest); err != nil {
				return fmt.Errorf("evidence of %s: %w", a.Name, err)
			}
		}
	}
	return nil
}

// owe records a tag to write once everything is signed. The tag is read again
// just before it is written, so a publish racing this one is refused in the
// moment between the read and the write, not over the whole build, and read
// back right after, so a write landing in that moment is seen. Both are
// ErrTagRace.
func (r *applier) owe(deploy bool, repo, digest string) {
	tag := func() error {
		ref := repo + ":" + r.res.Plan.Version
		now, err := r.reg.Head(r.ctx, ref)
		switch {
		case err != nil:
			return err
		case now == nil:
			if err := r.reg.Tag(r.ctx, repo, digest, r.res.Plan.Version); err != nil {
				return err
			}
			back, err := r.reg.Head(r.ctx, ref)
			if err != nil {
				return fmt.Errorf("reading %s back: %w", ref, err)
			}
			if back == nil || back.Digest != digest {
				return fmt.Errorf("%w: %s no longer holds %s right after this publish tagged it; another publish wrote it meanwhile", ErrTagRace, ref, digest)
			}
		case now.Digest != digest:
			return fmt.Errorf("%w: %s now holds %s, written while this publish ran; it is never overwritten"+NextVersion, ErrTagRace, ref, now.Digest)
		}
		return nil
	}
	if deploy {
		r.deployTag = tag
		return
	}
	r.tags = append(r.tags, tag)
}

// bundle pushes the contract bundle by the digest the plan computed.
func (r *applier) bundle() error {
	it := r.res.Plan.Items[len(r.res.Plan.Items)-1]
	repo := Repo(r.pub.Bundle)
	r.res.Digests[BundleItem] = it.Digest
	if it.State != Absent {
		return nil
	}
	// The bundle is read from the contract directory again, after the builds.
	// A build that wrote into it (an SBOM, say) changed the digest the
	// artifacts were annotated with.
	if d, err := oci.BundleDigest(r.in.Bundle); d != it.Digest {
		return errors.Join(fmt.Errorf("the contract directory changed while publishing (planned bundle %s, now %q); "+
			"list build outputs such as the SBOM in .pactoignore", it.Digest, d), err)
	}
	img, _ := oci.BundleImage(r.in.Bundle) // packed once already by the plan
	h, _ := v1.NewHash(it.Digest)
	if _, err := r.reg.Write(r.ctx, repo, streamed{img, h}); err != nil {
		return fmt.Errorf("pushing the bundle: %w", err)
	}
	r.res.Actions = append(r.res.Actions, "pushed bundle "+repo+"@"+it.Digest)
	r.owe(false, repo, it.Digest)
	return nil
}

// streamed is the bundle image with the digest the plan computed: its layer
// is a stream, so it only knows its own digest once pushed.
type streamed struct {
	v1.Image
	digest v1.Hash
}

func (s streamed) Digest() (v1.Hash, error) { return s.digest, nil }

// Refusal says why a plan is not ready: its first failed check or conflict.
func Refusal(p Plan) string {
	for _, c := range p.Checks {
		if !c.Passed {
			return c.Name + ": " + c.Message
		}
	}
	for _, it := range p.Items {
		if it.State == Conflict || it.State == Unreadable {
			return it.Ref + " is " + string(it.State) + ": " + it.Reason
		}
	}
	return "not ready"
}

// buildAndPush runs a's builder (bi when set, else tools) into a fresh
// directory, loads what it wrote and pushes it by digest. The directory lives
// until the push is done: an image layout is read lazily.
func buildAndPush(ctx context.Context, reg Registry, tools Tools, a contract.PublishArtifact, bi Builtin, env []string, ann map[string]string) (string, error) {
	out, err := os.MkdirTemp("", "pacto-publish-"+a.Name+"-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(out) }()
	env = append(env, "PACTO_OUT="+out)
	if bi == nil {
		bi = func(ctx context.Context, out string, env []string) error { return tools.Build(ctx, a, out, env) }
	}
	if err := bi(ctx, out, env); err != nil {
		return "", err
	}
	art, err := load(a.Type, out, ann)
	if err != nil {
		return "", err
	}
	d, err := reg.Write(ctx, Repo(a.Ref), art)
	if err != nil {
		return "", fmt.Errorf("pushing: %w", err)
	}
	return d, nil
}

// attachSBOM attaches the SBOM file at path to repo@digest unless an SBOM of
// its format signed by the configured identity is there already, and returns
// the SBOM's digest. An SBOM anyone else attached is left alone and never
// signed.
func attachSBOM(ctx context.Context, reg Registry, tools Tools, sign contract.PublishSign, path, repo, digest, version, revision string, res *Result, ann map[string]string) (string, error) {
	mt := sbomType(path)
	body := func() ([]byte, error) {
		sbom, err := tools.SBOM(path)
		if err != nil {
			return nil, err
		}
		return sbom, checkSBOM(path, mt, sbom)
	}
	return attachReferrer(ctx, reg, tools, sign, referrer{artifactType: mt, what: "the SBOM", body: body, ann: ann}, repo, digest, version, revision, res)
}

// referrer is what attachReferrer attaches: its artifact type, what it is
// called in the actions, its body, read only when it is written, and the
// annotations it carries beside the version and revision. keep says whether
// a signed referrer of its type already there serves; nil is any.
type referrer struct {
	artifactType, what string
	body               func() ([]byte, error)
	ann                map[string]string
	keep               func(digest string) bool
}

// attachReferrer attaches ref to repo@digest unless a referrer of its type
// signed by the configured identity is there already, and returns the
// referrer's digest. One anyone else attached is left alone and never
// signed.
func attachReferrer(ctx context.Context, reg Registry, tools Tools, sign contract.PublishSign, ref referrer, repo, digest, version, revision string, res *Result) (string, error) {
	have, err := reg.Referrers(ctx, repo, digest, ref.artifactType)
	if err != nil {
		return "", err
	}
	for _, h := range have {
		if (ref.keep == nil || ref.keep(h)) && tools.Verify(ctx, sign, repo+"@"+h) == nil {
			return h, nil
		}
	}
	body, err := ref.body()
	if err != nil {
		return "", err
	}
	ann := map[string]string{AnnotationVersion: version, AnnotationRevision: revision}
	maps.Copy(ann, ref.ann)
	d, err := AttachRecord(ctx, reg, repo, digest, ref.artifactType, body, ann)
	if err != nil {
		return "", err
	}
	res.Actions = append(res.Actions, "attached "+ref.what+" "+repo+"@"+d)
	return d, nil
}

// AttachRecord attaches body, of artifactType, to repo@digest as an unsigned
// referrer with annotations, and returns the referrer's digest. On a
// registry without the Referrers API it is named by its write-once tag too.
func AttachRecord(ctx context.Context, reg Registry, repo, digest, artifactType string, body []byte, annotations map[string]string) (string, error) {
	head, err := reg.Head(ctx, repo+"@"+digest)
	if err != nil || head == nil {
		return "", fmt.Errorf("reading %s@%s back: %v", repo, digest, err)
	}
	mode, err := reg.Mode(ctx, repo, digest)
	if err != nil {
		return "", err
	}
	h, _ := v1.NewHash(digest) // Head read it back
	subject := v1.Descriptor{MediaType: types.MediaType(head.MediaType), Size: head.Size, Digest: h}
	img, art := referrerArtifact(artifactType, body, subject, annotations)
	return art.ManifestDesc.Digest.String(), writeReferrer(ctx, reg, mode, repo, digest, img, art)
}

// images attaches the images record to the bundle: every image this
// publish deploys, built (each image artifact) or supplied (Input.Images),
// with its digest and where it came from, sorted by name so the same
// publish always writes the same record. A publish with no image writes
// none.
func (r *applier) images() error {
	imgs := slices.Clone(r.in.Images)
	for _, a := range r.pub.Artifacts {
		if a.Type == contract.ArtifactImage {
			imgs = append(imgs, ImageRecord{Name: a.Name, Repository: Repo(a.Ref), Digest: r.res.Digests[a.Name], Source: SourceBuilt})
		}
	}
	if len(imgs) == 0 {
		return nil
	}
	slices.SortFunc(imgs, func(a, b ImageRecord) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Digest, b.Digest))
	})
	body, _ := json.Marshal(imagesRecord{imgs})
	read := func() ([]byte, error) { return body, nil }
	d, err := attachReferrer(r.ctx, r.reg, r.tools, SignOf(r.pub), referrer{artifactType: ImagesType, what: "the images record", body: read},
		Repo(r.pub.Bundle), r.res.Digests[BundleItem], r.res.Plan.Version, r.in.Revision, r.res)
	if err != nil {
		return fmt.Errorf("the images record: %w", err)
	}
	r.res.Images, r.res.ImagesRecord = imgs, d
	return nil
}

// signAll signs every published digest: artifacts, their SBOMs, scans and
// VEX, the bundle and its images record.
func signAll(ctx context.Context, tools Tools, sign contract.PublishSign, pub *contract.Publish, bundleRepo string, res *Result) error {
	var refs []string // each artifact, its evidence if any, then the bundle
	for _, a := range pub.Artifacts {
		if res.Plan.ContractOnly {
			break // nothing but the bundle was written
		}
		refs = append(refs, Repo(a.Ref)+"@"+res.Digests[a.Name])
		for _, d := range append([]string{res.SBOMs[a.Name], res.Scans[a.Name]}, res.VEX[a.Name]...) {
			if d != "" {
				refs = append(refs, Repo(a.Ref)+"@"+d)
			}
		}
	}
	refs = append(refs, bundleRepo+"@"+res.Digests[BundleItem])
	if res.ImagesRecord != "" {
		refs = append(refs, bundleRepo+"@"+res.ImagesRecord)
	}
	for _, ref := range refs {
		signed, err := tools.Sign(ctx, sign, ref)
		if err != nil {
			return fmt.Errorf("signing %s: %w", ref, err)
		}
		if signed {
			res.Actions = append(res.Actions, "signed "+ref)
		}
	}
	return nil
}
