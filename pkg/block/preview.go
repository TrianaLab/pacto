package block

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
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
// intent digests, afterwards. An extend publishes the preview's newest
// revision again with a later expires as <version>-preview.<id>.<n>, the
// next n, which supersedes it; a discard publishes it once more as
// <revision>.discarded.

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

// previewVersion matches the end of a version a preview published: its id,
// the extend count n and the discard mark.
var previewVersion = regexp.MustCompile(`-preview\.([a-z0-9]{1,16})(?:\.([1-9][0-9]{0,8}))?(\.discarded)?$`)

// previewEnvironmentsKey is the edit field a preview adds its environment
// with, on every change it runs: outside any kind's edit paths, since a
// golden path's allow none of it (shapeOf).
const previewEnvironmentsKey = "add_environments"

// previewExpires is the edit field an extend sets, previewRemove the one a
// discard sets.
const (
	previewExpires = "set_environment_expires"
	previewRemove  = "remove_environments"
)

// PreviewID is the id of the preview of the reviewed plans under change
// set set, 8 hex digits: made from what runs and the change set alone, so an
// agent's drafted preview and the person's run of its acceptCommand, which
// passes the same --change-set, name the same preview and its environment
// (cold test r16 C21), and a host that replays its writes names it again. A
// fresh change set (the default) is a fresh preview.
func PreviewID(reviewed []Plan, set string) string {
	round := 0
	return semverID(func() string {
		h := sha256.New()
		h.Write([]byte(set))
		for _, p := range reviewed {
			h.Write([]byte("\n" + p.IntentDigest))
		}
		if round > 0 { // ponytail: only an id semver refuses is hashed again
			h.Write([]byte("\n" + strconv.Itoa(round)))
		}
		round++
		return hex.EncodeToString(h.Sum(nil))[:8]
	})
}

// PreviewChangeSet is the change set of a preview started at now with no
// change set named, made from the start and what runs (the intents): the same
// start replayed (a host that replays its writes) names the same change set,
// and so the same preview (PreviewID).
func PreviewChangeSet(intents []string, now time.Time) string {
	h := sha256.Sum256([]byte(now.UTC().Format(time.RFC3339Nano) + "\n" + strings.Join(intents, "\n")))
	return "cs-" + hex.EncodeToString(h[:8])
}

// semverID is the first id next makes that a semver pre-release identifier
// takes: one of digits alone with a leading zero ("01503642") is not.
func semverID(next func() string) string {
	for {
		if id := next(); id[0] != '0' || strings.Trim(id, "0123456789") != "" {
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
	expires, err := previewEnd(ttl, now)
	switch {
	case !previewID.MatchString(id):
		return nil, refusal.New(refusal.ArgumentInvalid, "preview", "a preview id is 1 to 16 lower-case letters and digits")
	case err != nil:
		return nil, err
	case o.Ref == "" || o.Compatibility == "":
		return nil, refusal.New(refusal.ArgumentInvalid, "offering", "a preview environment is built from an environment offering: name its ref and compatibility")
	}
	offering := map[string]any{"ref": o.Ref, "compatibility": o.Compatibility}
	if len(o.Values) > 0 {
		offering["values"] = maps.Clone(o.Values)
	}
	return map[string]any{"name": PreviewEnvironment(id), "lifetime": contract.EnvironmentTemporary,
		"expires": expires, "offering": offering}, nil
}

// previewEnd is when a preview that lives ttl from now ends, RFC 3339
// (PreviewDefaultTTL when zero); a ttl outside PreviewMinTTL..PreviewMaxTTL
// is refused.
func previewEnd(ttl time.Duration, now time.Time) (string, error) {
	ttl = cmp.Or(ttl, PreviewDefaultTTL)
	if ttl < PreviewMinTTL || ttl > PreviewMaxTTL {
		return "", refusal.New(refusal.ArgumentInvalid, "ttl", "a preview lives "+PreviewMinTTL.String()+" to "+PreviewMaxTTL.String()+"; "+ttl.String()+" is outside it")
	}
	return now.Add(ttl).UTC().Format(time.RFC3339), nil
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
		prior, _ := e.Set[previewEnvironmentsKey].([]any)
		e.Set[previewEnvironmentsKey] = append(append([]any(nil), prior...), entry)
		c.Edit, c.Preview = &e, id
		out[i] = c
	}
	return out, nil
}

// EditSet is c's edit as its author set it: a preview's own environment
// (add_environments, which PreviewChanges adds) is preview metadata, never
// an edit of the block, so every reader of an edit (its shape, a blank
// start's edit) reads the same fields and the preview's environment is
// added once, by the preview.
func EditSet(c Change) map[string]any {
	if c.Edit == nil {
		return nil
	}
	if c.Preview == "" {
		return c.Edit.Set
	}
	set := maps.Clone(c.Edit.Set)
	delete(set, previewEnvironmentsKey)
	return set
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
	case NamesCheckout(c.Name):
		// A preview publishes a prerelease to the registry and runs it in
		// a cluster; a checkout is a folder on one machine, which neither
		// reads, and a preview never writes it (cold test r13 B3).
		return refusal.New(refusal.ArgumentInvalid, at, "The folder "+c.Name+" is a checkout, a folder on your machine: a preview runs a revision the registry holds in a temporary environment, "+
			"so it cannot run a checkout's change, and it never writes the folder. Publish the checkout first (pacto publish "+c.Name+"), then preview service/<name>").
			WithCLI("pacto publish " + c.Name)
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

// NamesCheckout says name is a checkout path (".", "./dir", "../dir" or an
// absolute path), as service/<path> names a folder on the caller's machine.
func NamesCheckout(name string) bool {
	return name == "." || strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || filepath.IsAbs(name)
}

// NothingToPreview is why a preview of no change is refused.
const NothingToPreview = "Nothing to try: a temporary environment runs new services and service changes, so place a service first."

// CheckPreviewable refuses, before anything is read for the preview (its
// environment offering), the first reviewed plan a preview cannot run, by
// the rule PreviewChanges refuses by: a checkout is refused with its reason
// first, never after an unrelated lookup (cold test r13 B3). A preview of
// no change at all is refused too: every surface says it from here, never
// a rule of its own (R15-fields).
func CheckPreviewable(reviewed []Plan) error {
	if len(reviewed) == 0 {
		return refusal.New(refusal.ArgumentInvalid, "changes", NothingToPreview)
	}
	for i, p := range reviewed {
		at := "changes[" + strconv.Itoa(i) + "]"
		if err := previewable(p.Change, at); err != nil {
			return err
		}
		if err := previewsCatalog(p, at); err != nil {
			return err
		}
	}
	return nil
}

// previewsCatalog refuses, at at, a plan of a service change whose contract is a catalog block (an offering, an
// interface or an adapter published as a service): a catalog block all the same, it publishes first, as previewable
// says of its kind, never refused later at an environment its reviewer never wrote (its parameter schema takes no
// values of its own). CheckPreviewable asks it of a reviewed plan that carries its declarations, and the kernel of
// every preview plan (planChange), so every surface refuses it the one way.
func previewsCatalog(p Plan, at string) error {
	if kind := catalogKindOf(declaredContract(p)); kind != "" {
		return refusal.New(refusal.ArgumentInvalid, at, "a preview runs services; "+kind+" "+p.Change.Name+" publishes first: "+
			"a preview's services consume catalog blocks by their published reference")
	}
	return nil
}

// catalogKindOf is the catalog kind contract c declares (offering, interface or adapter), "" for a service.
func catalogKindOf(c *contract.Contract) string {
	switch {
	case c.Interface != nil:
		return string(KindInterface)
	case c.Service.Implements != nil && c.Service.Implements.Adapter != "":
		return string(KindAdapter)
	case c.Service.Offering != "":
		return string(KindOffering)
	}
	return ""
}

// Previewable says a preview runs change c, the rule PreviewChanges
// refuses by: every surface that offers a preview asks it.
func Previewable(c Change) bool { return previewable(c, "") == nil }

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
// a prerelease of the preview, or, when it edits from, a live revision of
// the same preview, the one right after from: its next extend count when
// extend (<version>-preview.<id>.<n+1>), else its discard.
func PreviewVersion(version, from, id string, extend bool) string {
	if m := previewVersion.FindStringSubmatch(from); m != nil && m[1] == id && m[3] == "" {
		if !extend {
			return from + previewDiscarded
		}
		n, _ := strconv.Atoi(m[2]) // none reads 0
		return strings.TrimSuffix(from, m[0]) + previewMarker + id + "." + strconv.Itoa(n+1)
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
	if m := previewVersion.FindStringSubmatch(version); m != nil {
		return m[1], true
	}
	return "", false
}

// PreviewExtends says service change c, an edit of a preview revision,
// extends the preview (ExtendChange) rather than discarding it.
func PreviewExtends(c Change) bool { return c.Edit != nil && c.Edit.Set[previewExpires] != nil }

// PreviewLifetime says service change c only moves or ends the lifetime of
// a live preview revision (ExtendChange, DiscardChange): the revision it
// edits is the one the preview already published, so its plan answers only
// for that lifetime edit (unified audit R12-07, RC86: an extend refused for
// a gateway the route names reported another block's error as its own).
func PreviewLifetime(c Change) bool {
	if c.Preview == "" || c.Start == nil || c.Start.Revision == nil || c.Edit == nil || len(c.Edit.Set) == 0 {
		return false
	}
	e := *c.Edit
	e.Set = nil
	if !reflect.ValueOf(e).IsZero() {
		return false
	}
	for k := range c.Edit.Set {
		if k != previewExpires && k != previewRemove {
			return false
		}
	}
	return true
}

// lifetimeRefusals keeps the refusals of rs a preview lifetime edit
// answers for: those at the environments it moves or ends.
func lifetimeRefusals(rs []refusal.Refusal) []refusal.Refusal {
	return slices.DeleteFunc(rs, func(r refusal.Refusal) bool { return !strings.HasPrefix(r.Path, "environments") })
}

// DiscardChange is the change that ends the preview of ref, a revision a
// preview published: the same revision with the preview's environment
// removed, published right after it. Once it is the service's newest
// revision nothing declares the environment, and the promoter retires it.
// A ref that names no live preview revision by digest is refused.
func DiscardChange(ref Ref) (Change, error) {
	return previewEdit(ref, func(env string) map[string]any { return map[string]any{previewRemove: []any{env}} })
}

// ExtendChange is the change that moves the end of the preview of ref, a
// live revision a preview published, to expires (RFC 3339): the same
// revision with the environment's expires moved, published right after it
// as the preview's next revision (PreviewVersion), which supersedes it. A
// later expires needs no person; an earlier one is a shortening the
// promoter asks a person for before it retires the environment, as for any
// temporary environment.
func ExtendChange(ref Ref, expires string) (Change, error) {
	return previewEdit(ref, func(env string) map[string]any {
		return map[string]any{previewExpires: []any{map[string]any{"name": env, "expires": expires}}}
	})
}

// previewEdit is the edit set makes of ref, a live preview revision pinned
// by digest, as its preview publishes it; any other ref is refused.
func previewEdit(ref Ref, set func(env string) map[string]any) (Change, error) {
	m := previewVersion.FindStringSubmatch(ref.Version)
	if m == nil || m[3] != "" || ref.Digest == "" || ref.Repo == "" {
		return Change{}, refusal.New(refusal.ArgumentInvalid, "refs", "The reference oci://"+ref.String()+" is no live preview revision: pass the ref and digest the preview's newest steps answered")
	}
	pinned := Ref{Repo: ref.Repo, Digest: ref.Digest}
	return Change{Kind: KindService, Name: path.Base(ref.Repo), Registry: path.Dir(ref.Repo), Start: &Start{Revision: &pinned}, Preview: m[1],
		Edit: &Edit{Set: set(PreviewEnvironment(m[1]))}}, nil
}

// Preview is what starting a preview wrote: its id, environment and end,
// the change set its publishes name, every step (steps[i] runs reviewed
// change i: a preview publishes services alone, which keep their order)
// and the intent digests of the reviewed plans, which Publish writes
// unchanged afterwards.
type Preview struct {
	ID          string        `json:"id" doc:"The preview's id"`
	Environment string        `json:"environment" doc:"The preview's environment, preview-<id>: read it with pacto fleet get --environment <name> or pacto_fleet_get environment"`
	Expires     string        `json:"expires,omitempty" doc:"When the promoter retires the environment, RFC 3339; absent while the preview is drafted only, since its lifetime counts from when a person starts it"`
	TTLMinutes  int           `json:"ttlMinutes" doc:"How long the environment lives once it starts, in minutes"`
	ChangeSet   string        `json:"changeSet" doc:"The change set every preview publish names"`
	Steps       []PublishStep `json:"steps" doc:"Each previewed revision in publish order; steps[i] runs reviewed change i"`
	Reviewed    []string      `json:"reviewed" doc:"The intent digests of the reviewed plans, in the order given: the ordered publish writes them unchanged"`
}

// DraftedOnly reports whether pv only drafted its steps, as an agent's
// preview does: no step published, so no environment runs yet.
func (pv Preview) DraftedOnly() bool {
	return slices.ContainsFunc(pv.Steps, func(s PublishStep) bool { return s.Status == StepDrafted }) &&
		!slices.ContainsFunc(pv.Steps, func(s PublishStep) bool { return s.Status == StepPublished })
}

// AsAnswered is pv as every surface answers it (cold test r15 M19): a
// preview that only drafted its steps has no end yet, since its lifetime
// counts from when a person starts it, so its expiry is dropped.
func (pv Preview) AsAnswered() Preview {
	if pv.DraftedOnly() {
		pv.Expires = ""
	}
	return pv
}

// DraftedPreviewNote is the one sentence every surface says of a preview
// that only drafted its steps: nothing runs, no address answers and the
// lifetime starts once a person publishes.
func DraftedPreviewNote(pv Preview) string {
	return "drafted only: the environment " + pv.Environment + " does not exist yet and no address answers; it starts once a person publishes these drafts signed as them, and lives " +
		words.Count(pv.TTLMinutes, "minute", "minutes") + " from then"
}

// RunPreview starts a preview of the reviewed plans in an environment
// built from offering o that lives ttl, under change set set: each change
// is derived (PreviewChanges), planned through plan and published in order
// through publish (PublishSet), the same path every publish takes. The
// first failure stops the rest.
func RunPreview(reviewed []Plan, o contract.EnvironmentOffering, ttl time.Duration, set string, now time.Time,
	plan func(i int, c Change) (Plan, error), publish func(i int, p Plan) (Ref, error)) (Preview, error) {
	id := PreviewID(reviewed, set)
	entry, err := PreviewEntry(id, o, ttl, now)
	if err != nil {
		return Preview{}, err
	}
	changes := make([]Change, len(reviewed))
	pv := Preview{ID: id, Environment: PreviewEnvironment(id), Expires: entry["expires"].(string), TTLMinutes: int(cmp.Or(ttl, PreviewDefaultTTL) / time.Minute),
		ChangeSet: set, Reviewed: make([]string, len(reviewed))}
	for i, p := range reviewed {
		changes[i], pv.Reviewed[i] = p.Change, p.IntentDigest
	}
	if changes, err = PreviewChanges(changes, id, entry); err != nil {
		return Preview{}, err
	}
	plans := make([]Plan, len(changes))
	for i, c := range changes {
		if plans[i], err = plan(i, c); err != nil {
			return Preview{}, previewValueRefusal(err)
		}
	}
	pv.Steps, err = PublishSet(plans, 0, publish)
	return pv, err
}

// previewValueRefusal is err, a preview step's refusal, naming the flag
// that sets a value of the preview's environment offering the step lacks
// (cold test r17 M12): --values on the CLI, preview.values over MCP, with
// the parameter's own key, never a generic "set the parameter".
func previewValueRefusal(err error) error {
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.ParameterRequired {
		return err
	}
	_, key, found := strings.Cut(r.Path, ".offering.values.")
	if !found {
		return err
	}
	return r.WithCLI(`pass the preview's --values '{"` + key + `":"<value>"}'`).
		WithMCP(`pacto_block_publish again with preview.values {"` + key + `": "<value>"}`)
}

// DiscardPreview ends the previews of refs, revisions preview steps
// published: each one's DiscardChange, planned through plan and published
// in order through publish. The promoter retires each environment once
// nothing declares it.
func DiscardPreview(refs []string, plan func(c Change) (Plan, error), publish func(i int, p Plan) (Ref, error)) ([]PublishStep, error) {
	return previewRevisions(refs, DiscardChange, plan, publish)
}

// Extended is what an extend wrote: the preview's new end and each step,
// the preview's revisions superseding the ones extended.
type Extended struct {
	Expires string        `json:"expires" doc:"When the promoter now retires the environment, RFC 3339"`
	Steps   []PublishStep `json:"steps" doc:"Each revision published with the new end, in the order of refs: extend or discard these refs next"`
}

// ExtendPreview moves the end of the previews of refs, revisions preview
// steps published, to ttl after now: each one's ExtendChange, planned
// through plan and published in order through publish.
func ExtendPreview(refs []string, ttl time.Duration, now time.Time, plan func(c Change) (Plan, error), publish func(i int, p Plan) (Ref, error)) (Extended, error) {
	expires, err := previewEnd(ttl, now)
	if err != nil {
		return Extended{}, err
	}
	steps, err := previewRevisions(refs, func(r Ref) (Change, error) { return ExtendChange(r, expires) }, plan, publish)
	return Extended{Expires: expires, Steps: steps}, err
}

// previewRevisions plans change of each of refs through plan and publishes
// them in order through publish; the first failure stops the rest.
func previewRevisions(refs []string, change func(Ref) (Change, error), plan func(c Change) (Plan, error), publish func(i int, p Plan) (Ref, error)) ([]PublishStep, error) {
	if len(refs) == 0 || len(refs) > MaxPublishSet {
		return nil, refusal.New(refusal.ArgumentInvalid, "refs", "a discard or an extend takes 1 to "+strconv.Itoa(MaxPublishSet)+" preview revisions")
	}
	plans := make([]Plan, len(refs))
	for i, r := range refs {
		c, err := change(ParseRef(r))
		if err == nil {
			plans[i], err = plan(c)
		}
		if err != nil {
			return nil, err
		}
	}
	return PublishSet(plans, 0, publish)
}
