package delivery

import (
	"context"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// readPlatform is the newest platform map a person published, verified
// under the approver signers, with the chart ladder (Ladder) as its ladder
// "default" when the map holds none; nil when none is published or none
// is read (Platform nil). unread says why a published map is not used: an
// unread map plans no service, since its path is unknown.
func (r *EnvironmentReconciler) readPlatform(ctx context.Context) (m *block.PlatformMap, unread string) {
	if r.Platform == nil {
		return nil, ""
	}
	bundle, dgst, err := r.Platform(ctx)
	switch {
	case err != nil:
		return nil, "the platform map could not be read: " + err.Error()
	case dgst == "":
		return nil, ""
	case len(r.Policy.Signers) == 0:
		return nil, "the platform map " + dgst + " is not used: no approver signer is configured to verify it"
	}
	d, err := settings.Verified(bundle, string(block.KindLadder), r.Policy)
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	var pm block.PlatformMap
	if err == nil {
		pm, err = block.ParsePlatformMap(values)
	}
	switch {
	case err != nil:
		return nil, "the platform map " + dgst + " does not verify: " + err.Error()
	case d.Agent:
		return nil, "the platform map " + dgst + " was published by an agent, and only a person changes it"
	}
	if rs := pm.Check(); len(rs) > 0 {
		return nil, "the platform map " + dgst + " does not check: " + string(rs[0].Code) + ": " + rs[0].Message
	}
	if len(r.Ladder) > 0 && !slices.ContainsFunc(pm.Ladders, func(l block.MapLadder) bool { return l.Name == "default" }) {
		pm.Ladders = append(pm.Ladders, block.MapLadder{Name: "default", Path: r.Ladder})
	}
	return &pm, ""
}

// usePlatform reads the platform map into st: its rungs as the ladder the
// cluster hosts when one is used, else why a published one is not, added
// to unread.
func (r *EnvironmentReconciler) usePlatform(ctx context.Context, st *placementState, unread []string) []string {
	st.platform, st.platformUnread = r.readPlatform(ctx)
	switch {
	case st.platform != nil:
		st.ladder = mapRungs(st.platform) // each service follows its own ladder (rungsFor)
	case st.platformUnread != "":
		unread = append(unread, st.platformUnread)
	}
	return unread
}

// mapRungs is every environment the ladders of m step through, as rungs
// in an order each ladder keeps: a step first seen goes right after the
// step before it on its ladder.
// ponytail: the order serves hosting and Stage order only; each service
// promotes along its own ladder's rungs (rungsFor).
func mapRungs(m *block.PlatformMap) []delivery.LadderRung {
	var names []string
	for _, l := range m.Ladders {
		for i, step := range l.Path {
			if slices.Contains(names, step) {
				continue
			}
			at := 0
			if i > 0 {
				at = slices.Index(names, l.Path[i-1]) + 1
			}
			names = slices.Insert(names, at, step)
		}
	}
	out := make([]delivery.LadderRung, 0, len(names))
	for _, n := range names {
		out = append(out, delivery.LadderRung{Name: n, Source: platformSource, Provenance: delivery.RungDeclared})
	}
	return out
}

// platformSource is where a rung of the platform map comes from.
const platformSource = "the platform map in <registry>/pacto-ladder"

// rungsFor is the ladder the service s describes promotes along: the
// installation ladder with no platform map, else the path of the ladder
// the map assigns it, each step fed by the one before. why says why there
// is none, and the service then waits.
func (st *placementState) rungsFor(s contract.Service) ([]delivery.LadderRung, string) {
	switch {
	case st.platformUnread != "":
		return nil, "waiting: " + st.platformUnread
	case st.platform == nil:
		return st.ladder, ""
	}
	l, by := st.platform.LadderOf(block.LadderSubjectOf(s))
	if l.Name == "" {
		return nil, "waiting: no ladder of the platform map applies (" + by + ")"
	}
	out := make([]delivery.LadderRung, 0, len(l.Path))
	for i, step := range l.Path {
		rung := delivery.LadderRung{Name: step, Source: "ladder " + l.Name + " of the platform map (" + by + ")", Provenance: delivery.RungDeclared}
		if i > 0 {
			rung.Upstream = l.Path[i-1]
		}
		out = append(out, rung)
	}
	return out, ""
}
