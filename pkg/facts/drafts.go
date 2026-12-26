package facts

import (
	"slices"
	"strings"
)

// drafts is the one count of pending drafts (drafts.pending, and
// drafts.review with publishable): every page's Pending drafts figure, the
// badge and Needs you read it over the scope the page lists (draftIn).
func drafts(publishable bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		if in.Live == nil || in.Live.Drafts == nil {
			return nil, false, nil
		}
		all, err := in.Live.Drafts()
		if err != nil {
			return nil, false, err
		}
		var rows []string
		for _, d := range all {
			if (!publishable || d.Publishable) && draftIn(d, s.Object) {
				rows = append(rows, d.ID+" "+d.Kind+" "+d.Name)
			}
		}
		return rows, true, nil
	}
}

// draftIn reports whether d is in the drafts object names: "" every draft,
// "<kind>/<name>" one object's, "a,b" the kinds listed, "!a,b" every kind
// but those, a nameless draft of any kind included, and a new service from a
// golden path (Origin): neither has a page of its own, so Build lists it, as
// the dashboard's listing does (data/api/drafts.ts draftHref, R14-08: one
// selector counts what every list shows).
func draftIn(d Draft, object string) bool {
	if object == "" {
		return true
	}
	if kind, name, one := strings.Cut(object, "/"); one {
		return d.Kind == kind && d.Name == name
	}
	if but, ok := strings.CutPrefix(object, "!"); ok {
		return d.Name == "" || d.Origin != "" || !slices.Contains(strings.Split(but, ","), d.Kind)
	}
	return slices.Contains(strings.Split(object, ","), d.Kind)
}
