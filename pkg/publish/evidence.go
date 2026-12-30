package publish

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// VEXFile is one VEX document of the contract directory's vex/ folder: its
// name there, its referrer type (OpenVEXType or CycloneDXType, from
// CheckVEX) and its body.
type VEXFile struct {
	Name string
	Type string
	Body []byte
}

// now is the clock evidence is stamped with; tests swap it.
var now = time.Now

// actorOf names who signs for sign, as the io.pacto.actor annotation says:
// the keyless identity, key <path>, kms <uri>, or keyless when the identity
// is the CI token's.
// ponytail: the token's identity is only known once the signer loads; read
// the signature when the exact identity matters.
func actorOf(sign contract.PublishSign) string {
	switch {
	case sign.Key != "":
		return "key " + sign.Key
	case sign.KMS != "":
		return "kms " + sign.KMS
	case sign.Identity != "":
		return sign.Identity
	}
	return "keyless"
}

// evidenceAnnotations are the annotations of an evidence referrer: its
// action, its signer, the service it speaks for, when it was attached and
// the tool that made it, when one did, with the owner owners serves for the
// service (ociindex.Record), so its team's Audit log keeps the record once
// the service is retired.
func evidenceAnnotations(pub *contract.Publish, owners ociindex.Owners, service, action, tool string) map[string]string {
	return ociindex.Record(owners, map[string]string{ociindex.AnnAction: action, AnnotationActor: actorOf(SignOf(pub)), ociindex.AnnObject: service,
		AnnotationCreated: now().UTC().Format(time.RFC3339), AnnotationTool: tool})
}

// DeclaredOwners is the owner resolver of a writer that holds the contract
// it writes for: the owner c declares, for c's service, the owner the fleet
// serves once c is published.
func DeclaredOwners(c *contract.Contract) ociindex.Owners {
	owner := c.Service.Owner.KeyString()
	return func(obj string) string {
		if obj == c.Service.Name {
			return owner
		}
		return ""
	}
}

// evidenceAnn is the annotations of an evidence referrer this publish
// attaches, owned as its contract declares.
func (r *applier) evidenceAnn(action, tool string) map[string]string {
	c := r.in.Bundle.Contract
	return evidenceAnnotations(r.pub, DeclaredOwners(c), c.Service.Name, action, tool)
}

// evidence attaches what an image this publish built carries besides its
// declared SBOM: an SBOM made on PATH when none is declared, the declared
// scan or one made on PATH, unless scan is none, and every VEX document.
func (r *applier) evidence(a contract.PublishArtifact, repo, digest string) error {
	if a.Scan != contract.ScanNone {
		if err := r.scan(a, repo, digest); err != nil {
			return err
		}
	}
	for _, v := range r.in.VEX {
		d, err := r.attach(vexReferrer(r.ctx, r.reg, repo, v, r.evidenceAnn(ActionVEXAttached, "")), repo, digest)
		if err != nil {
			return fmt.Errorf("%s: %w", v.Name, err)
		}
		r.res.VEX[a.Name] = append(r.res.VEX[a.Name], d)
	}
	return nil
}

// scan attaches a's SBOM when Pacto made it and a's scan result.
func (r *applier) scan(a contract.PublishArtifact, repo, digest string) error {
	var out ScanOutput
	if a.SBOM == "" || a.Scan == "" {
		var sbom []byte
		if a.SBOM != "" {
			sbom, _ = r.tools.SBOM(a.SBOM) // read and checked when it was attached
		}
		// ponytail: a declared scan with no declared SBOM still runs the
		// scanner, whose output is dropped; Tools.Scan makes both at once.
		var err error
		if out, err = r.tools.Scan(r.ctx, repo+"@"+digest, sbom); err != nil {
			return err
		}
		r.res.Notes = append(r.res.Notes, out.Notes...)
	}
	if a.SBOM == "" && out.SBOM != nil {
		body := func() ([]byte, error) {
			return out.SBOM, checkSBOM("the SBOM "+out.Tool+" made", out.SBOMType, out.SBOM)
		}
		d, err := r.attach(referrer{artifactType: out.SBOMType, what: "the SBOM", body: body, ann: r.evidenceAnn(ActionSBOMAttached, out.Tool)}, repo, digest)
		if err != nil {
			return err
		}
		r.res.SBOMs[a.Name] = d
	}
	scan, tool := out.Scan, out.Tool
	if a.Scan != "" {
		var err error
		if scan, err = r.tools.SBOM(a.Scan); errors.Is(err, ErrWrittenBeforeBuild) {
			return refusal.New(refusal.ScanTooOld, a.Scan, err.Error())
		} else if err != nil {
			return err
		}
		tool = ""
	}
	if scan == nil {
		return nil
	}
	body := func() ([]byte, error) { return scan, checkScan(cmp.Or(a.Scan, "the output of "+tool), scan) }
	d, err := r.attach(referrer{artifactType: ScanType, what: "the scan", body: body, ann: r.evidenceAnn(ActionScanAttached, tool)}, repo, digest)
	if err != nil {
		return err
	}
	r.res.Scans[a.Name] = d
	return nil
}

func (r *applier) attach(ref referrer, repo, digest string) (string, error) {
	return attachReferrer(r.ctx, r.reg, r.tools, SignOf(r.pub), ref, repo, digest, r.res.Plan.Version, r.in.Revision, r.res)
}

// vexReferrer is v as a referrer of an image in repo: a signed one already
// there serves only when it holds the same document.
func vexReferrer(ctx context.Context, reg Registry, repo string, v VEXFile, ann map[string]string) referrer {
	return referrer{artifactType: v.Type, what: "the VEX " + v.Name, ann: ann,
		body: func() ([]byte, error) { return v.Body, nil },
		keep: func(h string) bool {
			body, _, err := reg.Layer(ctx, repo, h)
			return err == nil && bytes.Equal(body, v.Body)
		}}
}

// RefreshInput is what Refresh keeps fresh: the versions of one service's
// published bundle, its VEX documents and how old a scan may be.
type RefreshInput struct {
	Publish *contract.Publish
	Service string
	// Owners stamps each record's owner (ociindex.Record): DeclaredOwners
	// of the service's contract.
	Owners     ociindex.Owners
	Versions   []string
	VEX        []VEXFile
	MaxScanAge time.Duration
}

// RefreshResult is what Refresh did and what it could not do.
type RefreshResult struct {
	Actions []string `json:"actions"`
	Notes   []string `json:"notes,omitempty"`
}

// Refresh rescans the images every version deploys from their signed SBOMs
// when their newest signed scan is older than MaxScanAge, attaches the VEX
// documents they lack and signs what it attached. It never pulls an image:
// the scanner reads the SBOM. An image with no signed SBOM is a note: it
// reads Unknown until one is attached.
func Refresh(ctx context.Context, reg Registry, tools Tools, in RefreshInput) (*RefreshResult, error) {
	f := &refresher{ctx: ctx, reg: reg, tools: tools, in: in, sign: SignOf(in.Publish), res: &Result{}, seen: map[string]bool{}}
	out := &RefreshResult{Actions: []string{}}
	for _, v := range in.Versions {
		images, err := f.images(v)
		if err != nil {
			out.Notes = append(out.Notes, fmt.Sprintf("%s %s: %v", in.Service, v, err))
			continue
		}
		for _, img := range images {
			if f.seen[img.Repository+"@"+img.Digest] {
				continue
			}
			f.seen[img.Repository+"@"+img.Digest] = true
			if err := f.image(v, img); err != nil {
				return nil, fmt.Errorf("%s@%s: %w", img.Repository, img.Digest, err)
			}
		}
	}
	for _, ref := range f.attached {
		signed, err := tools.Sign(ctx, f.sign, ref)
		if err != nil {
			return nil, fmt.Errorf("signing %s: %w", ref, err)
		}
		if signed {
			f.res.Actions = append(f.res.Actions, "signed "+ref)
		}
	}
	out.Actions = append(out.Actions, f.res.Actions...)
	out.Notes = append(out.Notes, f.res.Notes...)
	return out, nil
}

// refresher carries one Refresh.
type refresher struct {
	ctx      context.Context
	reg      Registry
	tools    Tools
	in       RefreshInput
	sign     contract.PublishSign
	res      *Result
	seen     map[string]bool
	attached []string
}

// images reads the signed images record of version's bundle.
func (f *refresher) images(version string) ([]ImageRecord, error) {
	repo := Repo(f.in.Publish.Bundle)
	head, err := f.reg.Head(f.ctx, repo+":"+version)
	switch {
	case err != nil:
		return nil, err
	case head == nil:
		return nil, errors.New("not published")
	}
	body, err := f.signedLayer(repo, head.Digest, ImagesType, nil)
	if err != nil || body == nil {
		return nil, errors.Join(errors.New("no images record signed by the configured identity"), err)
	}
	return DecodeImages(body)
}

// signedLayer is the body of the first referrer of repo@digest of type mt
// that verifies under the configured identity and that want accepts (nil
// accepts any); nil when there is none.
func (f *refresher) signedLayer(repo, digest, mt string, want func([]byte, map[string]string) bool) ([]byte, error) {
	have, err := f.reg.Referrers(f.ctx, repo, digest, mt)
	if err != nil {
		return nil, err
	}
	for _, h := range have {
		if f.tools.Verify(f.ctx, f.sign, repo+"@"+h) != nil {
			continue
		}
		body, ann, err := f.reg.Layer(f.ctx, repo, h)
		if err == nil && (want == nil || want(body, ann)) {
			return body, nil
		}
	}
	return nil, nil
}

// image refreshes one image's scan and VEX.
func (f *refresher) image(version string, img ImageRecord) error {
	ref := img.Repository + "@" + img.Digest
	if !f.optedOut(img.Name) {
		if err := f.rescan(version, img, ref); err != nil {
			return err
		}
	}
	for _, v := range f.in.VEX {
		ann := evidenceAnnotations(f.in.Publish, f.in.Owners, f.in.Service, ActionVEXAttached, "")
		if err := f.attach(vexReferrer(f.ctx, f.reg, img.Repository, v, ann), version, img); err != nil {
			return fmt.Errorf("%s: %w", v.Name, err)
		}
	}
	return nil
}

// optedOut says whether the artifact named name declares scan: none.
func (f *refresher) optedOut(name string) bool {
	for _, a := range f.in.Publish.Artifacts {
		if a.Name == name && a.Scan == contract.ScanNone {
			return true
		}
	}
	return false
}

// rescan scans img from its signed SBOM unless its newest signed scan is
// younger than MaxScanAge. A scan's time is the scanner's own timestamp, as
// the gate and the fleet read it, and never later than when it was attached.
func (f *refresher) rescan(version string, img ImageRecord, ref string) error {
	var newest time.Time
	_, _ = f.signedLayer(img.Repository, img.Digest, ScanType, func(body []byte, ann map[string]string) bool {
		if t := scanTime(body, ann); t.After(newest) {
			newest = t
		}
		return false // read them all
	})
	if !newest.IsZero() && now().Sub(newest) < f.in.MaxScanAge {
		f.res.Notes = append(f.res.Notes, ref+": scanned at "+newest.UTC().Format(time.RFC3339)+", within --max-scan-age; not rescanned")
		return nil
	}
	sbom := f.sbom(img)
	if sbom == nil {
		f.res.Notes = append(f.res.Notes, ref+": no SBOM signed by the configured identity, so it reads Unknown; publish it with pacto ci --publish or attach a signed SBOM")
		return nil
	}
	out, err := f.tools.Scan(f.ctx, ref, sbom)
	if err != nil {
		return err
	}
	f.res.Notes = append(f.res.Notes, out.Notes...)
	if out.Scan == nil {
		return nil
	}
	body := func() ([]byte, error) { return out.Scan, checkScan("the output of "+out.Tool, out.Scan) }
	r := referrer{artifactType: ScanType, what: "the scan", body: body, keep: func(string) bool { return false },
		ann: evidenceAnnotations(f.in.Publish, f.in.Owners, f.in.Service, ActionScanAttached, out.Tool)}
	return f.attach(r, version, img)
}

// scanTime is when a scan was made: the scanner's timestamp in body, or the
// attachment time in ann when it is earlier or the body has none.
func scanTime(body []byte, ann map[string]string) time.Time {
	t, _ := time.Parse(time.RFC3339, ann[AnnotationCreated])
	v, _, _ := vuln.Parse(body)
	if r, ok := v.(*vuln.Report); ok && !r.ScannedAt.IsZero() && (t.IsZero() || r.ScannedAt.Before(t)) {
		return r.ScannedAt
	}
	return t
}

// sbom is img's first SBOM signed by the configured identity, nil when it
// has none. A CycloneDX VEX document shares the SBOM's type and is skipped.
func (f *refresher) sbom(img ImageRecord) []byte {
	isInventory := func(b []byte, _ map[string]string) bool {
		v, _, _ := vuln.Parse(b)
		_, ok := v.(*vuln.Inventory)
		return ok
	}
	for _, mt := range []string{SPDXType, CycloneDXType} {
		if b, _ := f.signedLayer(img.Repository, img.Digest, mt, isInventory); b != nil {
			return b
		}
	}
	return nil
}

func (f *refresher) attach(r referrer, version string, img ImageRecord) error {
	before := len(f.res.Actions)
	d, err := attachReferrer(f.ctx, f.reg, f.tools, f.sign, r, img.Repository, img.Digest, version, "", f.res)
	if err != nil {
		return err
	}
	if len(f.res.Actions) > before { // written, not reused
		f.attached = append(f.attached, img.Repository+"@"+d)
	}
	return nil
}
