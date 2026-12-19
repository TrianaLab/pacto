package block

import (
	"crypto/rand"
	"encoding/hex"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// A preview runs reviewed service changes, edits and new services, in an
// environment of its own before they publish: each change is planned again with a temporary
// environment added (add_environments, the one way a service asks for an
// environment), published through the kernel as a prerelease
// <version>-preview.<id> of the version the change publishes, and the
// promoter provisions the environment from that declaration and retires
// it at its expires. The reviewed plans themselves stay as they were: a
// preview's version never counts as a block's head or baseline
// (WithoutPreviews) and a promoter offers it only to its own environment
// (PreviewEligible), so Publish writes the same plans, with the same
// intent digests, afterwards.

// The bounds of a preview's lifetime and its default.
const (
	PreviewMinTTL     = 15 * time.Minute
	PreviewMaxTTL     = 72 * time.Hour
	PreviewDefaultTTL = 4 * time.Hour
)

// PreviewEnvironmentPrefix starts the name of every preview's environment;
// previewMarker joins a version and its preview id.
const (
	PreviewEnvironmentPrefix = "preview-"
	previewMarker            = "-preview."
	previewDiscarded         = ".discarded"
)

// previewID is the form of a preview id: lower-case letters and digits.
var previewID = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

// readRandom fills a preview id's bytes; a test replaces it.
var readRandom = rand.Read

// NewPreviewID is a fresh preview id, 8 hex digits. An id of digits alone
// with a leading zero ("01503642") is drawn again: a preview version names
// it as a semver pre-release identifier, where such a number is invalid.
func NewPreviewID() string {
	b := make([]byte, 4)
	for {
		_, _ = readRandom(b) // crypto/rand never fails on supported platforms
		if id := hex.EncodeToString(b); id[0] != '0' || strings.Trim(id, "0123456789") != "" {
			return id
		}
	}
}

// PreviewEnvironment is the name of preview id's environment.
func PreviewEnvironment(id string) string { return PreviewEnvironmentPrefix + id }

// PreviewEntry is the environments[] entry preview id adds to every
// service it runs: temporary, ending ttl after now (PreviewDefaultTTL when
// zero), built from offering o. A ttl outside PreviewMinTTL..PreviewMaxTTL,
// an id outside its form or an offering with no ref is refused.
func PreviewEntry(id string, o contract.EnvironmentOffering, ttl time.Duration, now time.Time) (map[string]any, error) {
	if ttl == 0 {
		ttl = PreviewDefaultTTL
	}
	switch {
	case !previewID.MatchString(id):
		return nil, refusal.New(refusal.ArgumentInvalid, "preview", "a preview id is 1 to 16 lower-case letters and digits")
	case ttl < PreviewMinTTL || ttl > PreviewMaxTTL:
		return nil, refusal.New(refusal.ArgumentInvalid, "ttl", "a preview lives "+PreviewMinTTL.String()+" to "+PreviewMaxTTL.String()+"; "+ttl.String()+" is outside it")
	case o.Ref == "" || o.Compatibility == "":
		return nil, refusal.New(refusal.ArgumentInvalid, "offering", "a preview environment is built from an environment offering: name its ref and compatibility")
	}
	offering := map[string]any{"ref": o.Ref, "compatibility": o.Compatibility}
	if len(o.Values) > 0 {
		offering["values"] = maps.Clone(o.Values)
	}
	return map[string]any{"name": PreviewEnvironment(id), "lifetime": contract.EnvironmentTemporary,
		"expires": now.Add(ttl).UTC().Format(time.RFC3339), "offering": offering}, nil
}

// PreviewChanges are changes as preview id runs them: each with entry added
// to its add_environments and published as preview id's prerelease. A
// preview runs services: an edit of a published revision, a new service
// (start scratch, workload or external) and a service created from a
// golden path (kind golden-path, start golden-path). Any other change is
// refused (previewable). changes themselves are left as they were.
func PreviewChanges(changes []Change, id string, entry map[string]any) ([]Change, error) {
	out := make([]Change, len(changes))
	for i, c := range changes {
		if err := previewable(c, "changes["+strconv.Itoa(i)+"]"); err != nil {
			return nil, err
		}
		var e Edit
		if c.Edit != nil {
			e = *c.Edit
		}
		e.Set = maps.Clone(e.Set)
		if e.Set == nil {
			e.Set = map[string]any{}
		}
		prior, _ := e.Set["add_environments"].([]any)
		e.Set["add_environments"] = append(append([]any(nil), prior...), entry)
		c.Edit, c.Preview = &e, id
		out[i] = c
	}
	return out, nil
}

// previewStarts are the starts of a new service a preview runs.
var previewStarts = []string{"scratch", "workload", "external"}

// previewable refuses, at at, a change a preview cannot run. A preview's
// services consume catalog blocks (offerings, interfaces, adapters) by
// their published reference, so a catalog block publishes first; a ladder,
// a placement or a Stage changes the real environments a preview stays out
// of; a delete or a retire runs nowhere to preview.
func previewable(c Change, at string) error {
	switch {
	case c.Action != "" && c.Action != ActionEdit:
		return refusal.New(refusal.ArgumentInvalid, at, "a preview runs services as they would publish; a "+string(c.Action)+" of "+c.Name+" runs nowhere to preview")
	case c.Kind == KindGoldenPath && c.Start.Name() == "golden-path":
		return nil
	case c.Kind != KindService:
		return refusal.New(refusal.ArgumentInvalid, at, "a preview runs services; "+string(c.Kind)+" "+c.Name+" publishes first: "+
			"a preview's services consume catalog blocks by their published reference, and a ladder, placement or Stage changes real environments")
	case previewableService(c):
		return nil
	}
	return refusal.New(refusal.ArgumentInvalid, at, "service "+c.Name+" is no change a preview runs: preview an edit of a published revision, "+
		"or a new service from scratch, a workload, an external system or a golden path, with no accept")
}

// previewableService says service change c is one a preview runs: a new
// service from a previewStarts start that sets no fields, or an edit of a
// published revision that sets some, neither an accept.
func previewableService(c Change) bool {
	if c.Edit != nil && (c.Edit.Accept != nil || c.Edit.Vulnerability != nil) {
		return false
	}
	sets := c.Edit != nil && len(c.Edit.Set) > 0
	if c.Start != nil && c.Start.Revision == nil {
		return !sets && slices.Contains(previewStarts, c.Start.Name())
	}
	return sets
}

// PreviewVersion is the version a preview id revision publishes: version as
// a prerelease of the preview, or, when it edits from, a revision of the
// same preview (its discard), the one right after from.
func PreviewVersion(version, from, id string) string {
	if strings.HasSuffix(from, previewMarker+id) {
		return from + previewDiscarded
	}
	core, _, _ := strings.Cut(version, "+")
	core, _, _ = strings.Cut(core, "-")
	return core + previewMarker + id
}

// PreviewEligible says whether a revision at version may run in
// environment: a preview's revision only in the environment it declares,
// its discard nowhere, any other revision anywhere. A promoter never
// offers a preview to a real Stage.
func PreviewEligible(version, environment string) bool {
	id, ok := PreviewOf(version)
	return !ok || !strings.HasSuffix(version, previewDiscarded) && environment == PreviewEnvironment(id)
}

// WithoutPreviews is tags without the versions previews published, which
// never stand for a block's published versions.
func WithoutPreviews(tags []string) []string {
	return slices.DeleteFunc(slices.Clone(tags), func(t string) bool { _, ok := PreviewOf(t); return ok })
}

// PreviewOf is the preview id of a revision version, false for a version
// no preview published.
func PreviewOf(version string) (string, bool) {
	_, id, ok := strings.Cut(version, previewMarker)
	id = strings.TrimSuffix(id, previewDiscarded)
	return id, ok && previewID.MatchString(id)
}

// DiscardChange is the change that ends the preview of ref, a revision a
// preview published: the same revision with the preview's environment
// removed, published right after it. Once it is the service's newest
// revision nothing declares the environment, and the promoter retires it.
// A ref that names no preview revision by digest is refused.
func DiscardChange(ref Ref) (Change, error) {
	id, ok := PreviewOf(ref.Version)
	if !ok || ref.Digest == "" || ref.Repo == "" {
		return Change{}, refusal.New(refusal.ArgumentInvalid, "refs", "oci://"+ref.String()+" is no preview revision: pass the ref and digest a preview step answered")
	}
	pinned := Ref{Repo: ref.Repo, Digest: ref.Digest}
	return Change{Kind: KindService, Name: path.Base(ref.Repo), Registry: path.Dir(ref.Repo), Start: &Start{Revision: &pinned}, Preview: id,
		Edit: &Edit{Set: map[string]any{"remove_environments": []any{PreviewEnvironment(id)}}}}, nil
}

// Preview is what starting a preview wrote: its id, environment and end,
// the change set its publishes name, every step (steps[i] runs reviewed
// change i: a preview publishes services alone, which keep their order)
// and the intent digests of the reviewed plans, which Publish writes
// unchanged afterwards.
type Preview struct {
	ID          string        `json:"id" doc:"The preview's id"`
	Environment string        `json:"environment" doc:"The preview's environment, preview-<id>: read it as fleet entity environment/<name>"`
	Expires     string        `json:"expires" doc:"When the promoter retires the environment, RFC 3339"`
	ChangeSet   string        `json:"changeSet" doc:"The change set every preview publish names"`
	Steps       []PublishStep `json:"steps" doc:"Each previewed revision in publish order; steps[i] runs reviewed change i"`
	Reviewed    []string      `json:"reviewed" doc:"The intent digests of the reviewed plans, in the order given: the ordered publish writes them unchanged"`
}

// RunPreview starts a preview of the reviewed plans in an environment
// built from offering o that lives ttl, under change set set: each change
// is derived (PreviewChanges), planned through plan and published in order
// through publish (PublishSet), the same path every publish takes. The
// first failure stops the rest.
func RunPreview(reviewed []Plan, o contract.EnvironmentOffering, ttl time.Duration, set string, now time.Time,
	plan func(i int, c Change) (Plan, error), publish func(i int, p Plan) (Ref, error)) (Preview, error) {
	id := NewPreviewID()
	entry, err := PreviewEntry(id, o, ttl, now)
	if err != nil {
		return Preview{}, err
	}
	changes := make([]Change, len(reviewed))
	pv := Preview{ID: id, Environment: PreviewEnvironment(id), Expires: entry["expires"].(string), ChangeSet: set, Reviewed: make([]string, len(reviewed))}
	for i, p := range reviewed {
		changes[i], pv.Reviewed[i] = p.Change, p.IntentDigest
	}
	if changes, err = PreviewChanges(changes, id, entry); err != nil {
		return Preview{}, err
	}
	plans := make([]Plan, len(changes))
	for i, c := range changes {
		if plans[i], err = plan(i, c); err != nil {
			return Preview{}, err
		}
	}
	pv.Steps, err = PublishSet(plans, 0, publish)
	return pv, err
}

// DiscardPreview ends the previews of refs, revisions preview steps
// published: each one's DiscardChange, planned through plan and published
// in order through publish. The promoter retires each environment once
// nothing declares it.
func DiscardPreview(refs []string, plan func(c Change) (Plan, error), publish func(i int, p Plan) (Ref, error)) ([]PublishStep, error) {
	if len(refs) == 0 || len(refs) > MaxPublishSet {
		return nil, refusal.New(refusal.ArgumentInvalid, "refs", "a discard takes 1 to "+strconv.Itoa(MaxPublishSet)+" preview revisions")
	}
	plans := make([]Plan, len(refs))
	for i, r := range refs {
		c, err := DiscardChange(ParseRef(r))
		if err == nil {
			plans[i], err = plan(c)
		}
		if err != nil {
			return nil, err
		}
	}
	return PublishSet(plans, 0, publish)
}
