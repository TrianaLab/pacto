package vuln

import (
	"sort"
	"strings"
	"time"
)

// Verified is the signature verdict of evidence signed by an identity the
// installation's publisher trust accepts. It is the only verdict that counts:
// unsigned, untrusted, invalid and unknown evidence is listed, never used.
const Verified = "verified"

// DefaultMaxScanAge is how old a scan may be before it reads scanTooOld.
const DefaultMaxScanAge = 168 * time.Hour

// Item is one evidence document attached to an image: its digest, the time it
// was attached, its signature verdict and its parsed value. Err is the read or
// parse error of a document Pacto could not use; Value is then zero.
type Item[T any] struct {
	Digest  string    `json:"digest"`
	Time    time.Time `json:"time,omitzero"`
	Verdict string    `json:"verdict"`
	Value   T         `json:"value"`
	Err     string    `json:"err,omitempty"`
}

// Image is the evidence attached to one image digest.
type Image struct {
	Repository  string            `json:"repository"`
	Digest      string            `json:"digest"`
	Inventories []Item[Inventory] `json:"inventories,omitempty"`
	Reports     []Item[Report]    `json:"reports,omitempty"`
	VEX         []Item[VEX]       `json:"vex,omitempty"`
}

// Evidence is everything known about one revision. Bundle is the inventory
// the bundle itself ships (its sbom/ file), used for an image that carries no
// trusted SBOM of its own. NoImage marks a revision that deploys no image. Err
// is a read error that left the revision's evidence unknown.
type Evidence struct {
	Images  []Image           `json:"images,omitempty"`
	Bundle  []Item[Inventory] `json:"bundle,omitempty"`
	NoImage bool              `json:"noImage,omitempty"`
	Err     string            `json:"err,omitempty"`
	// Incomplete says Err is the registry index not covering an image
	// repository the read needed (reason indexIncomplete).
	Incomplete bool `json:"incomplete,omitempty"`
}

// errReason is why e's Err leaves it unknown.
func (e Evidence) errReason() string {
	if e.Incomplete {
		return ReasonIndexIncomplete
	}
	return ReasonEvidenceUnreadable
}

// Exception is a person's acceptance of one vulnerability until a time. An
// exception without a signer is a draft and covers nothing; so does one
// whose Until has passed.
type Exception struct {
	ID     string    `json:"id"`
	Until  time.Time `json:"until"`
	Signer string    `json:"signer,omitempty"`
	Reason string    `json:"reason,omitempty"`
}

// Options are the evaluation's clock and freshness bound. A zero MaxScanAge
// is DefaultMaxScanAge.
type Options struct {
	Now        time.Time
	MaxScanAge time.Duration
}

// DurationText is d as a Go duration without its zero tail, as a person
// writes it: 168h, 90m, 1h30m.
func DurationText(d time.Duration) string {
	t := d.String()
	if strings.HasSuffix(t, "m0s") {
		t = strings.TrimSuffix(t, "0s")
	}
	if strings.HasSuffix(t, "h0m") {
		t = strings.TrimSuffix(t, "0m")
	}
	return t
}

func (o Options) maxAge() time.Duration {
	if o.MaxScanAge <= 0 {
		return DefaultMaxScanAge
	}
	return o.MaxScanAge
}

// imageView is one image's trusted evidence, with the reason it is missing.
type imageView struct {
	digest    string
	inv       []Inventory // trusted, newest first
	invRef    string      // where the newest of them is attached, as oci://<repository>@<digest>; "" for the bundle's own
	invReason string      // why inv is empty
	scan      *Report     // newest trusted scan
	scanTime  time.Time
	scanWhy   string      // why scan is nil: unreadable, unsigned or ""
	vex       []Statement // trusted statements that speak about this image
}

// views reads every image; a revision whose images are unknown is read as one
// image with no evidence, so the bundle's own SBOM still counts.
func views(e Evidence) []imageView {
	imgs := e.Images
	if len(imgs) == 0 {
		imgs = []Image{{}}
	}
	out := make([]imageView, 0, len(imgs))
	for _, img := range imgs {
		out = append(out, view(e, img))
	}
	return out
}

func view(e Evidence, img Image) imageView {
	v := imageView{digest: img.Digest}
	invs, why := trusted(img.Inventories, ReasonSbomTooLarge)
	if len(invs) > 0 && img.Repository != "" && invs[0].Digest != "" {
		v.invRef = "oci://" + img.Repository + "@" + invs[0].Digest
	}
	if len(invs) == 0 {
		var bwhy string
		invs, bwhy = trusted(e.Bundle, ReasonSbomTooLarge)
		why = firstOf(why, bwhy)
	}
	for _, it := range invs {
		v.inv = append(v.inv, it.Value)
	}
	v.invReason = firstOf(why, ReasonNoSbom)
	reps, rwhy := trusted(img.Reports, ReasonEvidenceUnreadable)
	v.scanWhy = rwhy
	for i := range reps {
		if t := scanTime(reps[i]); v.scan == nil || t.After(v.scanTime) {
			v.scan, v.scanTime = &reps[i].Value, t
		}
	}
	docs, _ := trusted(img.VEX, ReasonEvidenceUnreadable)
	for _, d := range docs {
		for _, s := range d.Value.Statements {
			if appliesTo(s, img.Digest) {
				s.Timestamp = firstTime(s.Timestamp, d.Time)
				v.vex = append(v.vex, s)
			}
		}
	}
	return v
}

// trusted keeps the verified, readable items, newest first. When none is
// left, the reason says why: a read error (tooLarge for a document over its
// bound), then evidence that is there but not verified, then "" for none.
func trusted[T any](items []Item[T], tooLarge string) ([]Item[T], string) {
	var ok []Item[T]
	why := ""
	for _, it := range items {
		switch {
		case it.Err == ErrTooLarge.Error():
			why = tooLarge
		case it.Err != "":
			why = ReasonEvidenceUnreadable
		case it.Verdict != Verified:
			why = firstOf(why, ReasonEvidenceUnsigned)
		default:
			ok = append(ok, it)
		}
	}
	sort.SliceStable(ok, func(i, j int) bool { return ok[i].Time.After(ok[j].Time) })
	if len(ok) > 0 {
		why = ""
	}
	return ok, why
}

// scanTime is the scanner's own timestamp, else the referrer's creation time.
func scanTime(it Item[Report]) time.Time {
	return firstTime(it.Value.ScannedAt, it.Time)
}

// scanUnknown is why this image has no fresh trusted scan, "" when it has
// one. A scan with no time at all is always too old.
func (v imageView) scanUnknown(o Options) string {
	switch {
	case v.scan == nil && v.scanWhy != "":
		return v.scanWhy
	case v.scan == nil && len(v.inv) == 0:
		return v.invReason
	case v.scan == nil:
		return ReasonNotScanned
	case v.scanTime.IsZero() || o.Now.Sub(v.scanTime) > o.maxAge():
		return ReasonScanTooOld
	}
	return ""
}

// cover is the newest trusted statement on any of ids, nil when none.
func (v imageView) cover(ids []string) *Statement {
	var best *Statement
	for i, s := range v.vex {
		if matchesAny(s.Vulnerability, s.Aliases, ids) && (best == nil || s.Timestamp.After(best.Timestamp)) {
			best = &v.vex[i]
		}
	}
	return best
}

// clears reports whether a statement takes a finding off the image.
func clears(s *Statement) bool {
	return s != nil && (s.Status == VEXNotAffected || s.Status == VEXFixed)
}

// excepted reports whether a signed, unexpired exception names any of ids.
func excepted(ex []Exception, ids []string, now time.Time) bool {
	return exceptionFor(ex, ids, now) != nil
}

// exceptionFor is the first signed, unexpired exception naming any of ids,
// nil when none does.
func exceptionFor(ex []Exception, ids []string, now time.Time) *Exception {
	for i, e := range ex {
		if e.Signer != "" && now.Before(e.Until) && matchesAny(e.ID, nil, ids) {
			return &ex[i]
		}
	}
	return nil
}

// appliesTo reports whether a statement speaks about the image: a statement
// whose products name a digest speaks only about the digests it names.
func appliesTo(s Statement, digest string) bool {
	named := false
	for _, p := range s.Products {
		p = strings.ReplaceAll(strings.ToLower(p), "%3a", ":")
		if strings.Contains(p, "sha256:") || strings.Contains(p, "sha512:") {
			named = true
			if digest != "" && strings.Contains(p, strings.ToLower(digest)) {
				return true
			}
		}
	}
	return !named
}

// matchesAny reports whether id or one of its aliases equals one of ids,
// ignoring case.
func matchesAny(id string, aliases, ids []string) bool {
	for _, a := range append([]string{id}, aliases...) {
		for _, want := range ids {
			if a != "" && strings.EqualFold(a, want) {
				return true
			}
		}
	}
	return false
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func firstTime(a, b time.Time) time.Time {
	if !a.IsZero() {
		return a
	}
	return b
}
