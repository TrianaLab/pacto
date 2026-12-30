package app

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// writeLevels is the profile scale, lowest first.
var writeLevels = []string{"observe", "govern", "platform"}

// levelDoes is what each level adds to the one below it, with the RBAC it
// requests; moving down stops it.
var levelDoes = map[string]string{
	"govern": "evaluates contracts, gates and approvals over the GitOps tool that applies: writes Pacto status, PactoRevisions " +
		"and Events in the watched namespaces (RBAC: update pactos/status, create pactorevisions and events)",
	"platform": "applies and provisions: the delivery promoter and recorder, Flux appliers, offerings and environments (RBAC: " +
		"the delivery ClusterRoles, patch on kustomizations and helmreleases, create and delete on ocirepositories)",
}

// LevelChange is what a settings change of profile does: the level it
// moves from and to, what the levels above From start doing (raising) or
// what the levels above To stop doing (lowering).
type LevelChange struct {
	From  string   `json:"from"`
	To    string   `json:"to"`
	Adds  []string `json:"adds,omitempty"`
	Stops []string `json:"stops,omitempty"`
	// Orphans is, on a lowering a person confirmed with --orphan, what is
	// left to its GitOps tool unmanaged: each object Pacto still manages,
	// and why the list may be incomplete.
	Orphans []string `json:"orphans,omitempty"`
}

// levelOf is the profile level values set, govern when they set none.
func levelOf(values map[string]any) string {
	s, _ := values["profile"].(string)
	return cmp.Or(s, "govern")
}

// levelChange is the change from was to now, nil when the level stays (or
// either names no level of the scale, which the schema check refuses).
func levelChange(was, now map[string]any) *LevelChange {
	from, to := slices.Index(writeLevels, levelOf(was)), slices.Index(writeLevels, levelOf(now))
	if from == to || from < 0 || to < 0 {
		return nil
	}
	lc := &LevelChange{From: writeLevels[from], To: writeLevels[to]}
	for i := min(from, to) + 1; i <= max(from, to); i++ {
		if to > from {
			lc.Adds = append(lc.Adds, writeLevels[i]+": "+levelDoes[writeLevels[i]])
		} else {
			lc.Stops = append(lc.Stops, writeLevels[i]+": "+levelDoes[writeLevels[i]])
		}
	}
	return lc
}

// handOver is BlockInUse at profile while a lowering lc leaves objects
// Pacto manages behind: each must be handed over (released to the GitOps
// tool) first, and RBAC shrinks only after. Objects that could not be read
// refuse too: unknown is never "nothing managed". A person who confirmed
// orphaning them (DeclareRequest.Orphan) is not refused: lc.Orphans lists
// what is left behind, and only a person publishes the plan.
func handOver(ctx context.Context, lc *LevelChange) *refusal.Refusal {
	if lc == nil || len(lc.Stops) == 0 {
		return nil
	}
	names, why := managedLeft(ctx)
	if len(names) == 0 && why == "" {
		return nil
	}
	if BlockCallerOf(ctx).Declare.Orphan {
		lc.Orphans = names
		if why != "" {
			lc.Orphans = append(lc.Orphans, "unknown: "+why)
		}
		return nil
	}
	if why != "" {
		return refusal.New(refusal.BlockInUse, "profile", why+", so profile "+lc.From+" is not lowered to "+lc.To+
			": hand each object over first, or confirm orphaning what is left with --orphan")
	}
	return refusal.New(refusal.BlockInUse, "profile", fmt.Sprintf("The argument profile %s manages %s: hand each over to the GitOps tool first "+
		"(pacto block plan adoption/<app> --step revert), or confirm orphaning them with --orphan, then lower it to %s; RBAC shrinks after the handover",
		lc.From, strings.Join(names, ", "), lc.To))
}

// managedLeft names the objects Pacto still manages (at most ten, then how
// many more) and why that list may be incomplete ("" when read whole).
func managedLeft(ctx context.Context) ([]string, string) {
	read := BlockCallerOf(ctx).Managed
	if read == nil {
		return nil, "no inventory of what Pacto manages was read"
	}
	page, err := read(ctx)
	if err != nil {
		return nil, "what Pacto manages could not be read (" + refusal.Cause(ctx, err) + ")"
	}
	names := make([]string, 0, min(len(page.Objects), 10))
	for _, o := range page.Objects[:min(len(page.Objects), 10)] {
		names = append(names, o.GVK.Kind+" "+path.Join(o.Namespace, o.Name))
	}
	if more := len(page.Objects) - len(names); more > 0 || page.Next != "" {
		names = append(names, fmt.Sprintf("%d more", max(more, 1)))
	}
	return names, page.Partial
}
