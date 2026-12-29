package block

import (
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// sourceFS holds one closed JSON Schema per data source type.
//
//go:embed schema/source/*.schema.json
var sourceFS embed.FS

// The bounds of the source settings and checks, charged before the work.
const (
	MaxAllowedHosts = 64
	// MaxSources is the most source instances one check reads.
	MaxSources = 256
	// maxSourceFindings is the most schema refusals one check names.
	maxSourceFindings = 16
)

// SourceSettings is the installation's data source settings: the hosts a
// source URL may name (the chart's sources.allowedHosts), each a host or
// *.<domain>, with an optional :port. Empty allows no URL source.
type SourceSettings struct {
	AllowedHosts []string `json:"allowedHosts,omitempty" yaml:"allowedHosts,omitempty"`
}

// allowedHost is a host or *.<domain> with an optional port; the host's
// length (at most 253) is bounded in code so the pattern stays shallow.
var allowedHost = regexp.MustCompile(`^(\*\.)?[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?$`)

// hostLen is the length of h without its wildcard and port.
func hostLen(h string) int {
	h = strings.TrimPrefix(h, "*.")
	if i := strings.LastIndexByte(h, ':'); i >= 0 {
		h = h[:i]
	}
	return len(h)
}

func (s SourceSettings) validate() error {
	if len(s.AllowedHosts) > MaxAllowedHosts {
		return fmt.Errorf("sources.allowedHosts: %s, more than %d", words.Count(len(s.AllowedHosts), "host", "hosts"), MaxAllowedHosts)
	}
	for i, h := range s.AllowedHosts {
		if !allowedHost.MatchString(h) || hostLen(h) > 253 {
			return fmt.Errorf("sources.allowedHosts[%d]: %q is no host or *.<domain>", i, h)
		}
	}
	return nil
}

// Allows reports whether host (host[:port], as a URL names it) matches an
// allowed entry: the same host, or a subdomain of a *.<domain> entry; an
// entry with a port matches that port only.
func (s SourceSettings) Allows(host string) bool {
	host = strings.ToLower(host)
	bare, _, _ := strings.Cut(host, ":")
	return slices.ContainsFunc(s.AllowedHosts, func(e string) bool {
		h := host
		if !strings.Contains(e, ":") {
			h = bare
		}
		if d, wild := strings.CutPrefix(e, "*."); wild {
			return strings.HasSuffix(h, "."+d)
		}
		return h == e
	})
}

// Source is one data source instance: its name, the document its type's
// schema closes and, once published, its digest. New marks a change that
// connects a new instance, never a next version of one that exists.
type Source struct {
	Name   string         `json:"name"`
	Doc    map[string]any `json:"doc"`
	Digest string         `json:"digest,omitempty"`
	New    bool           `json:"-"`
}

// Type is the source's type ("" when its document names none).
func (s Source) Type() string { t, _ := s.Doc["type"].(string); return t }

func (s Source) str(key string) string { v, _ := s.Doc[key].(string); return v }

// appliers are the source types that apply to a cluster's namespaces.
var appliers = []string{"flux", "argocd"}

// SourceTypes is every source type, sorted.
func SourceTypes() []string {
	names, _ := fs.Glob(sourceFS, "schema/source/*.schema.json") // a fixed pattern
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = strings.TrimSuffix(path.Base(n), ".schema.json")
	}
	return out
}

// SourceSchema is the closed schema of a source type, false for none.
func SourceSchema(typ string) ([]byte, bool) {
	raw, err := sourceFS.ReadFile("schema/source/" + typ + ".schema.json")
	return raw, err == nil
}

// sourceDocument is the source kind's document: one of the type schemas.
func sourceDocument() []byte {
	var one []any
	for _, t := range SourceTypes() {
		raw, _ := SourceSchema(t)
		var doc map[string]any
		_ = json.Unmarshal(raw, &doc) // embedded and tested
		delete(doc, "$schema")
		one = append(one, doc)
	}
	out, _ := json.Marshal(map[string]any{"$schema": "https://json-schema.org/draft/2020-12/schema", "title": "source", "oneOf": one})
	return out
}

// sourceSchemas are the compiled type schemas, by type.
var sourceSchemas = sync.OnceValue(func() map[string]*jsonschema.Schema {
	out := map[string]*jsonschema.Schema{}
	for _, t := range SourceTypes() {
		raw, _ := SourceSchema(t)
		doc, _ := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
		c := jsonschema.NewCompiler()
		c.AssertFormat()
		_ = c.AddResource(t+".json", doc)
		out[t] = c.MustCompile(t + ".json")
	}
	return out
})

// CheckSource is the one validator of a source instance, before it is
// published: its type, its document against the type's closed schema (a
// static token is a secretKeyRef, never a value), the host of its URL
// against the installation's sources.allowedHosts (HostNotAllowed, also
// when the settings were not read: unknown never passes) and, for an
// applier, the cluster and namespace no other applier may claim
// (ApplierOverlap, naming both). others are the installation's other
// instances; nil when they were not read, which a person decides.
//
// Its name is judged first (validation.NameRefusal), and a new instance
// whose name another instance holds is NameTaken: a new connection never
// becomes the next version of one that exists.
func CheckSource(s Source, others []Source, f Facts) (out []refusal.Refusal, person []refusal.Code) {
	var named []refusal.Refusal
	if r := validation.NameRefusal("name", "source", s.Name); r != nil {
		named = append(named, *r)
	} else if s.New && slices.ContainsFunc(others, func(o Source) bool { return o.Name == s.Name }) {
		named = append(named, *refusal.New(refusal.NameTaken, "name", "a source named "+s.Name+" is already connected: name this one differently, or edit "+s.Name+" from Data sources"))
	}
	out, person = checkSourceDoc(s, others, f)
	return slices.Concat(named, out), person
}

// checkSourceDoc is CheckSource's verdict on the document.
func checkSourceDoc(s Source, others []Source, f Facts) (out []refusal.Refusal, person []refusal.Code) {
	schema, ok := sourceSchemas()[s.Type()]
	if !ok {
		return []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "values.type",
			fmt.Sprintf("The type %q is no source type: use one of %s", s.Type(), strings.Join(SourceTypes(), ", ")))}, nil
	}
	if _, inline := s.Doc["token"].(string); inline {
		return []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "values.token",
			"a static token is read from a Secret: set token.secretKeyRef {name, key}, never the token itself")}, nil
	}
	// the host is judged with the schema and comes first: a plan answers its first refusal, and a person filling the
	// form in order hears about the URL before the fields under it
	out = schemaRefusals(schema, sourceFields()[s.Type()], s.Doc)
	invalid := out != nil
	if r := hostRefusal(s, f, invalid); r != nil {
		out = append([]refusal.Refusal{*r}, out...)
	}
	if invalid {
		return out, nil
	}
	if !slices.Contains(appliers, s.Type()) {
		return out, nil
	}
	if others == nil {
		return out, []refusal.Code{refusal.ApplierOverlap}
	}
	for _, o := range others {
		if o.Name != s.Name && claimsSame(s, o) {
			out = append(out, overlap(s, o))
		}
	}
	return out, nil
}

// ScopeQuery is the scopes a form offers an applier source: the clusters
// and the namespaces it lists. A source plan given one answers, from the
// instances CheckSource judges overlap against, which of them another
// applier holds and the first one free (ScopesOf).
type ScopeQuery struct {
	Clusters   []string `json:"clusters" maxItems:"256" doc:"The clusters the form offers"`
	Namespaces []string `json:"namespaces" maxItems:"256" doc:"The namespaces the form offers; * is every namespace"`
}

// SourceScope is one cluster and namespace an applier source may claim.
type SourceScope struct {
	Cluster   string `json:"cluster"`
	Namespace string `json:"namespace"`
}

// SourceHold is one scope another applier source already claims: its name
// and type, what Data sources edits it by.
type SourceHold struct {
	Cluster   string `json:"cluster"`
	Namespace string `json:"namespace"`
	By        string `json:"by" doc:"The applier source that claims the scope"`
	Type      string `json:"type" doc:"Its source type"`
}

// SourceScopes is what a source plan answers a ScopeQuery: every offered
// scope another applier claims, and the first offered scope none claims
// (the one the source wants first, then every namespace on each cluster in
// turn), absent when every one is held.
type SourceScopes struct {
	Held []SourceHold `json:"held" doc:"Each offered scope another applier source claims, by the rule ApplierOverlap refuses with"`
	Free *SourceScope `json:"free,omitempty" doc:"The first offered scope no applier source claims: the one the source names, else the wanted namespace on another cluster, else another namespace"`
}

// SourceDetail is a source plan's own detail: its answer to the change's
// ScopeQuery.
type SourceDetail struct {
	Scopes *SourceScopes `json:"scopes,omitempty"`
}

// ScopesOf answers q for applier source s against others, the installation's
// other instances, by the overlap rule CheckSource refuses with; nil for a
// source that is no applier. The source's own cluster and namespace are
// tried first.
func ScopesOf(s Source, others []Source, q ScopeQuery) *SourceScopes {
	if !slices.Contains(appliers, s.Type()) {
		return nil
	}
	holder := func(cluster, ns string) *Source {
		c := Source{Name: s.Name, Doc: map[string]any{"type": s.Type(), "cluster": cluster, "namespace": ns}}
		for i, o := range others {
			if o.Name != s.Name && claimsSame(c, o) {
				return &others[i]
			}
		}
		return nil
	}
	out := &SourceScopes{Held: []SourceHold{}}
	for _, c := range q.Clusters {
		for _, ns := range q.Namespaces {
			if o := holder(c, ns); o != nil {
				out.Held = append(out.Held, SourceHold{Cluster: c, Namespace: ns, By: o.Name, Type: o.Type()})
			}
		}
	}
	first := func(want string, xs []string) []string {
		if !slices.Contains(xs, want) {
			return xs
		}
		return append([]string{want}, slices.DeleteFunc(slices.Clone(xs), func(x string) bool { return x == want })...)
	}
	// the source's own cluster first, so the free scope a form offers for
	// the cluster it shows is on that cluster (R16-08: a default the
	// overlap rule refuses is never offered while a free one is there)
	for _, c := range first(s.str("cluster"), q.Clusters) {
		for _, ns := range first(cmp.Or(s.str("namespace"), "*"), q.Namespaces) {
			if holder(c, ns) == nil {
				out.Free = &SourceScope{Cluster: c, Namespace: ns}
				return out
			}
		}
	}
	return out
}

// Overlaps are the applier overlaps among instances already published, by
// instance name, each pair's ApplierOverlap under both names: a finding,
// since [CheckSource] refuses creating one but two writers can still race
// past it.
func Overlaps(all []Source) map[string][]refusal.Refusal {
	out := map[string][]refusal.Refusal{}
	for i, s := range all {
		if !slices.Contains(appliers, s.Type()) {
			continue
		}
		for _, o := range all[i+1:] {
			if claimsSame(s, o) {
				r := overlap(s, o)
				out[s.Name], out[o.Name] = append(out[s.Name], r), append(out[o.Name], r)
			}
		}
	}
	return out
}

// OverlapsOn are the applier overlaps among all whose pair claims
// namespace (one names it, or both claim every namespace): what a Stage in
// namespace is applied by twice, on whichever cluster the message names.
func OverlapsOn(all []Source, namespace string) []refusal.Refusal {
	var out []refusal.Refusal
	for i, s := range all {
		if !slices.Contains(appliers, s.Type()) {
			continue
		}
		for _, o := range all[i+1:] {
			if claimsSame(s, o) && (scope(s, o) == namespace || scope(s, o) == "*") {
				out = append(out, overlap(s, o))
			}
		}
	}
	return out
}

func overlap(s, o Source) refusal.Refusal {
	return *refusal.New(refusal.ApplierOverlap, "values.namespace",
		fmt.Sprintf("The %s source %s and the %s source %s both claim namespace %s of cluster %s: give each applier its own namespaces",
			s.Type(), s.Name, o.Type(), o.Name, scope(s, o), s.str("cluster")))
}

func claimsSame(a, b Source) bool {
	an, bn := a.str("namespace"), b.str("namespace")
	return slices.Contains(appliers, b.Type()) && a.str("cluster") == b.str("cluster") && (an == bn || an == "*" || bn == "*")
}

// scope is the namespace two overlapping appliers share.
func scope(a, b Source) string {
	if n := a.str("namespace"); n != "*" {
		return n
	}
	return b.str("namespace")
}

// HostRefusal refuses a source URL whose host sources.allowedHosts does
// not list, or any URL when the settings were not read.
func HostRefusal(s Source, f Facts) *refusal.Refusal { return hostRefusal(s, f, false) }

// hostRefusal refuses a source URL whose host sources.allowedHosts does
// not list, or any URL when the settings were not read. A URL that does
// not parse, or names no host in a document the schema refuses, is the
// schema's to refuse.
func hostRefusal(s Source, f Facts, invalid bool) *refusal.Refusal {
	raw := s.str("url")
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || invalid && u.Host == "" {
		return nil
	}
	switch {
	case !f.Read || f.Trust == nil:
		return refusal.New(refusal.HostNotAllowed, "values.url", "the hosts this installation lets Pacto reach were not read, so "+u.Host+" is not allowed yet: "+
			"a server reads them from the cluster it runs in; on the CLI pass --detected or --trust-file").
			WithCLI("pacto block plan source/<name> --detected k8s:<namespace>/<name>, or ask the person who runs the installation which hosts it allows")
	case !f.Trust.Sources.Allows(u.Host):
		// every refusal names the allowed values and a way forward, never a bare config key (unified audit U17)
		allowed := f.Trust.Sources.AllowedHosts
		why := "The host " + u.Host + " is not one this installation lets Pacto reach, and it allows none yet"
		if len(allowed) > 0 {
			why = "The host " + u.Host + " is not one this installation lets Pacto reach; it allows " + strings.Join(allowed, ", ")
		}
		return refusal.New(refusal.HostNotAllowed, "values.url", why+": use an allowed host, or ask a person who administers the installation to allow this one in its settings").
			WithClosest(strings.Join(allowed, ", "))
	}
	return nil
}

// SourceField is what a source type's schema says of one of its fields: the
// label every form and every refusal names it by and the shape it takes in
// words (title and x-pacto-format).
type SourceField struct {
	Title  string `json:"title"`
	Format string `json:"format,omitempty"`
}

// SourceFields is, for every source type, what its schema says of each of
// its fields: the one source of a field's label (R15-forms).
func SourceFields() map[string]map[string]SourceField { return sourceFields() }

var sourceFields = sync.OnceValue(func() map[string]map[string]SourceField {
	out := map[string]map[string]SourceField{}
	for _, t := range SourceTypes() {
		raw, _ := SourceSchema(t)
		var doc struct {
			Properties map[string]struct {
				Title  string `json:"title"`
				Format string `json:"x-pacto-format"`
			} `json:"properties"`
		}
		_ = json.Unmarshal(raw, &doc) // embedded and tested
		out[t] = map[string]SourceField{}
		for k, p := range doc.Properties {
			if p.Title != "" {
				out[t][k] = SourceField{Title: p.Title, Format: p.Format}
			}
		}
	}
	return out
})

// schemaRefusals are the document's schema failures, one per field, at
// most maxSourceFindings, each naming the field by its label: a missing
// field is ParameterRequired at that field, any other failure
// ArgumentInvalid saying the shape the field takes.
func schemaRefusals(schema *jsonschema.Schema, fields map[string]SourceField, doc map[string]any) []refusal.Refusal {
	raw, _ := json.Marshal(doc)
	v, _ := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
	var ve *jsonschema.ValidationError
	if !errors.As(schema.Validate(v), &ve) {
		return nil
	}
	var out []refusal.Refusal
	add := func(r refusal.Refusal) {
		if len(out) < maxSourceFindings && !slices.ContainsFunc(out, func(o refusal.Refusal) bool { return o.Path == r.Path }) {
			out = append(out, r)
		}
	}
	for _, u := range ve.BasicOutput().Errors {
		at := strings.Split(strings.TrimPrefix(u.InstanceLocation, "/"), "/")
		if req, ok := u.Error.Kind.(*kind.Required); ok {
			for _, m := range req.Missing {
				f, ok := fields[m]
				if at[0] != "" || !ok {
					// a part of a field (a Secret reference's key) is named under the field's label
					msg := "The field " + m + " is required."
					if top, labelled := fields[at[0]]; labelled {
						msg = "The field " + m + " of " + top.Title + " is required."
					}
					add(*refusal.New(refusal.ParameterRequired, "values"+strings.ReplaceAll(u.InstanceLocation, "/", ".")+"."+m, msg))
					continue
				}
				msg := f.Title + " is required"
				if f.Format != "" {
					msg += ": give " + f.Format
				}
				add(*refusal.New(refusal.ParameterRequired, "values."+m, validation.Sentence(msg)))
			}
			continue
		}
		path := "values" + strings.ReplaceAll(u.InstanceLocation, "/", ".")
		msg := "The field " + path + " is refused: " + u.Error.String()
		if f, ok := fields[at[0]]; ok {
			msg = f.Title + " is refused: " + u.Error.String()
			if f.Format != "" {
				msg = f.Title + " takes " + f.Format
			}
		}
		add(*refusal.New(refusal.ArgumentInvalid, path, validation.Sentence(msg)))
	}
	return out
}

// SourcePerson is the person rule of the source kind, judged by its planner
// since a Change names no instance: deleting a federation credential (a
// pacto-installation source) or the only applier left needs a person, and
// any other change of a source does not. all are the published instances.
func SourcePerson(s Source, all []Source) []refusal.Code {
	other := slices.ContainsFunc(all, func(o Source) bool { return o.Name != s.Name && slices.Contains(appliers, o.Type()) })
	if s.Type() == "pacto-installation" || slices.Contains(appliers, s.Type()) && !other {
		return []refusal.Code{refusal.DestructiveNeedsPerson}
	}
	return nil
}

// SourceUseFacts are what tells who uses a source: the registry the
// installation publishes to, the CI identities its Stages trust, the
// sources its progressive gates read and the clusters it delivers to.
// An empty Registry or a nil list was not read: a source it would answer
// for is then in use for all anyone knows.
type SourceUseFacts struct {
	Registry         string
	Sources          []Source
	TrustedCI        []string
	GateSources      []string
	DeliveryClusters []string
}

// errUnread is a use fact that was not read.
func errUnread(what string) error { return errors.New(what + " was not read") }

// sourceRule is the in-use rule of one source type: whether the fact it
// needs was not read, what that fact is, and the place that uses the
// source ("" when none does).
type sourceRule struct {
	unread func(SourceUseFacts) bool
	what   string
	place  func(Source, SourceUseFacts) string
}

// placeIf is place when used, else "".
func placeIf(used bool, place string) string {
	if used {
		return place
	}
	return ""
}

var observability = sourceRule{func(f SourceUseFacts) bool { return f.GateSources == nil }, "the sources the progressive gates read",
	func(s Source, f SourceUseFacts) string {
		return placeIf(slices.Contains(f.GateSources, s.Name), "a progressive gate")
	}}

var applier = sourceRule{func(f SourceUseFacts) bool { return f.DeliveryClusters == nil }, "the clusters Pacto delivers to",
	func(s Source, f SourceUseFacts) string {
		return placeIf(slices.Contains(f.DeliveryClusters, s.str("cluster")), "the applier Pacto delivers through to "+s.str("cluster"))
	}}

var sourceRules = map[string]sourceRule{
	"registry": {func(f SourceUseFacts) bool { return f.Registry == "" }, "the registry this installation publishes to",
		func(s Source, f SourceUseFacts) string {
			ref := s.str("ref")
			return placeIf(f.Registry == ref || strings.HasPrefix(f.Registry, ref+"/"), "the registry this installation publishes to")
		}},
	"ci": {func(f SourceUseFacts) bool { return f.TrustedCI == nil }, "the CI identities the Stages trust",
		func(s Source, f SourceUseFacts) string {
			id := s.str("identity")
			alone := !slices.ContainsFunc(f.Sources, func(o Source) bool { return o.Name != s.Name && o.Type() == "ci" && o.str("identity") == id })
			return placeIf(alone && slices.Contains(f.TrustedCI, id), "the only CI identity a Stage trusts")
		}},
	"grafana": observability, "cost": observability, "flux": applier, "argocd": applier,
}

// SourceUses is who uses s (the BlockInUse rule of the source kind): the
// registry the installation publishes to, the only CI identity a Stage
// trusts, an observability source a progressive gate reads and the applier
// Pacto delivers through.
func SourceUses(s Source, f SourceUseFacts) ([]Use, error) {
	r, ok := sourceRules[s.Type()]
	switch {
	case !ok:
		return nil, nil
	case r.unread(f):
		return nil, errUnread(r.what)
	}
	if place := r.place(s, f); place != "" {
		return []Use{{Place: place}}, nil
	}
	return nil, nil
}
