package delivery

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// Bounds of an objects diff, which Operation status stores: each list keeps
// at most MaxDiffListed entries and counts the rest, and a changed object
// lists at most MaxChangedPaths paths.
const (
	MaxDiffListed   = 50
	MaxChangedPaths = 20
)

// ObjectRef names one Kubernetes object a revision applies.
type ObjectRef struct {
	Kind string `json:"kind"`
	// +optional
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

// ObjectChange is an object both sides apply with different content, and the
// paths that differ.
type ObjectChange struct {
	Object ObjectRef `json:"object"`
	// +optional
	// +kubebuilder:validation:MaxItems=20
	Paths []string `json:"paths,omitempty"`
}

// ObjectsDiff is what a change applies differently: the objects only the new
// side applies, the objects only the old side applies, the objects whose
// content differs, how many are the same, and what Pacto could not compare.
// Each list keeps MaxDiffListed entries; the counts hold every one, and a cut
// list or anything unknown makes Completeness partial.
type ObjectsDiff struct {
	// +optional
	// +kubebuilder:validation:MaxItems=50
	Added []ObjectRef `json:"added,omitempty"`
	// +optional
	// +kubebuilder:validation:MaxItems=50
	Removed []ObjectRef `json:"removed,omitempty"`
	// +optional
	// +kubebuilder:validation:MaxItems=50
	Changed      []ObjectChange `json:"changed,omitempty"`
	AddedCount   int            `json:"addedCount"`
	RemovedCount int            `json:"removedCount"`
	ChangedCount int            `json:"changedCount"`
	Unchanged    int            `json:"unchanged"`
	// Unknown says, per object or per document, what Pacto could not
	// compare: never counted as unchanged.
	// +optional
	// +kubebuilder:validation:MaxItems=50
	Unknown      []string `json:"unknown,omitempty"`
	UnknownCount int      `json:"unknownCount"`
	Completeness string   `json:"completeness"`
}

// DiffSide is one side of an objects diff: the objects it applies, the
// document of each that Pacto may compare (none for a template, a patched
// document or a live object it may not read), and what of the side it could
// not read at all.
type DiffSide struct {
	Objects []ManifestObject
	Doc     func(ManifestObject) (map[string]any, bool)
	Unread  []string
}

// DiffObjects compares two sides by identity first, then by content where
// both documents are readable. exact compares whole documents (both sides
// from bundles); otherwise only the fields to sets are compared, so the
// defaults and status a live from carries never read as a change. An object
// on one side only is added or removed only when the other side was read
// whole; otherwise it is unknown.
func DiffObjects(from, to DiffSide, exact bool) ObjectsDiff {
	d := ObjectsDiff{Completeness: string(fleet.CompletenessComplete)}
	have := map[ManifestObject]bool{}
	for _, o := range from.Objects {
		have[o] = true
	}
	for _, o := range to.Objects {
		if !have[o] {
			d.addOnly(o, &d.Added, &d.AddedCount, from.Unread)
			continue
		}
		delete(have, o)
		d.compare(o, from, to, exact)
	}
	for _, o := range from.Objects {
		if have[o] {
			d.addOnly(o, &d.Removed, &d.RemovedCount, to.Unread)
		}
	}
	for _, u := range slices.Concat(from.Unread, to.Unread) {
		d.unknown(u)
	}
	return d
}

// addOnly lists o, which one side applies, in list, unless the other side
// was not read whole: then whether it applies o is unknown.
func (d *ObjectsDiff) addOnly(o ManifestObject, list *[]ObjectRef, count *int, otherUnread []string) {
	if len(otherUnread) > 0 {
		d.unknown(refOf(o).String() + ": the other side was not read whole")
		return
	}
	*count++
	if len(*list) < MaxDiffListed {
		*list = append(*list, refOf(o))
		return
	}
	d.Completeness = string(fleet.CompletenessPartial)
}

// compare judges o, which both sides apply.
func (d *ObjectsDiff) compare(o ManifestObject, from, to DiffSide, exact bool) {
	fd, fok := docOf(from, o)
	td, tok := docOf(to, o)
	if !fok || !tok {
		d.unknown(refOf(o).String() + ": its content is not readable on both sides")
		return
	}
	paths := subsetPaths(td, fd, MaxChangedPaths)
	if exact && len(paths) < MaxChangedPaths {
		for _, p := range subsetPaths(fd, td, MaxChangedPaths) {
			if len(paths) < MaxChangedPaths && !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	if len(paths) == 0 {
		d.Unchanged++
		return
	}
	d.ChangedCount++
	if len(d.Changed) < MaxDiffListed {
		d.Changed = append(d.Changed, ObjectChange{Object: refOf(o), Paths: paths})
		return
	}
	d.Completeness = string(fleet.CompletenessPartial)
}

// unknown records why Pacto could not compare something.
func (d *ObjectsDiff) unknown(why string) {
	d.UnknownCount++
	d.Completeness = string(fleet.CompletenessPartial)
	if len(d.Unknown) < MaxDiffListed {
		d.Unknown = append(d.Unknown, why)
	}
}

// docOf is the normalized document of o on s: decoded as JSON decodes it, so
// a YAML integer and a live object's number compare equal.
func docOf(s DiffSide, o ManifestObject) (map[string]any, bool) {
	if s.Doc == nil {
		return nil, false
	}
	doc, ok := s.Doc(o)
	if !ok {
		return nil, false
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, false
	}
	var out map[string]any
	return out, json.Unmarshal(b, &out) == nil
}

// refOf is o as an ObjectRef.
func refOf(o ManifestObject) ObjectRef {
	return ObjectRef(o)
}

// String is "Kind namespace/name", or "Kind name" without a namespace.
func (r ObjectRef) String() string {
	if r.Namespace == "" {
		return r.Kind + " " + r.Name
	}
	return r.Kind + " " + r.Namespace + "/" + r.Name
}

// subsetPaths lists, dotted, at most limit paths where have does not hold
// what want sets: a key want sets that have lacks or holds another value.
// Lists of the same length compare item by item; any other list compares
// whole.
func subsetPaths(want, have map[string]any, limit int) []string {
	var out []string
	walkSubset("", want, have, &out, limit)
	return out
}

func walkSubset(at string, want, have any, out *[]string, limit int) {
	if len(*out) >= limit {
		return
	}
	switch w := want.(type) {
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			*out = append(*out, cmp.Or(at, "."))
			return
		}
		for _, k := range slices.Sorted(maps.Keys(w)) {
			hv, present := h[k]
			if !present {
				if len(*out) < limit {
					*out = append(*out, join(at, k))
				}
				continue
			}
			walkSubset(join(at, k), w[k], hv, out, limit)
		}
	case []any:
		h, ok := have.([]any)
		if !ok || len(h) != len(w) {
			*out = append(*out, cmp.Or(at, "."))
			return
		}
		for i := range w {
			walkSubset(at+"["+strconv.Itoa(i)+"]", w[i], h[i], out, limit)
		}
	default:
		if !reflect.DeepEqual(want, have) {
			*out = append(*out, cmp.Or(at, "."))
		}
	}
}

func join(at, k string) string {
	if at == "" {
		return k
	}
	return at + "." + k
}

// Line is the one-line summary of d: "0 added, 0 removed, 0 changed, 0
// unknown (complete)".
func (d ObjectsDiff) Line() string {
	return fmt.Sprintf("%d added, %d removed, %d changed, %d unknown (%s)", d.AddedCount, d.RemovedCount, d.ChangedCount, d.UnknownCount, d.Completeness)
}
