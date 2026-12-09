package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// pinVisibleRef maps a reference an HTTP caller names onto a revision in the
// caller's fleet view and returns that revision's own digest-pinned
// ResolvedRef. The caller's string never reaches a resolver: a ref matches a
// revision by its RequestedRef or ResolvedRef, or by the @sha256: digest it
// carries, so a visible digest on a foreign host still resolves the visible
// revision's registry and repository. A revision whose ResolvedRef is not a
// canonical oci:// digest ref matching its recorded digest (a local source, a
// mutable tag, a mismatched digest) is refused with the reason, as POST
// /api/fleet/impact refuses it: the server would otherwise resolve whatever
// the tag points at now with its own credentials. The inferred contract
// revisions of a visible external system match the same way, and a
// canonical digest ref of a repository a visible revision lives in passes
// as named (visibleRepository).
func pinVisibleRef(snap *fleet.FleetSnapshot, ref string) (string, error) {
	reason := ""
	if snap != nil && ref != "" {
		digest := ""
		if i := strings.LastIndex(ref, "@sha256:"); i >= 0 {
			digest = ref[i+1:]
		}
		for key, rev := range snap.Revisions {
			if rev.RequestedRef != ref && rev.ResolvedRef != ref && (digest == "" || rev.Digest != digest) {
				continue
			}
			ei := fleet.ClassifyContentIdentity(rev.ResolvedRef, rev.Digest)
			if ei.Retrievable() {
				return rev.ResolvedRef, nil
			}
			reason = "; revision " + string(key) + " has no immutable ref: " + ei.Reason()
		}
		if pinned := pinInferredRef(snap, ref, digest); pinned != "" {
			return pinned, nil
		}
		if visibleRepository(snap, ref) {
			return ref, nil
		}
	}
	var asOf time.Time
	if snap != nil {
		asOf = snap.GeneratedAt
	}
	return "", errors.New("is not a revision in your fleet view (asOf " + asOf.UTC().Format(time.RFC3339) +
		"); over HTTP, name a revision you can see, or run pacto impact locally" + reason)
}

// visibleRepository says whether ref is a canonical oci://repo@digest ref of
// a repository a revision in the view lives in: a revision of a visible
// service no fleet source has observed yet (an agent's unpublished change).
// The digest pins the content; refuseHidden still refuses it when the
// contract it holds names a service the view hides.
func visibleRepository(snap *fleet.FleetSnapshot, ref string) bool {
	repo, _, err := fleet.ParseCanonicalOCIRef(ref)
	if err != nil {
		return false
	}
	for _, rev := range snap.Revisions {
		if ei := fleet.ClassifyContentIdentity(rev.ResolvedRef, rev.Digest); ei.Retrievable() && ei.Repository == repo {
			return true
		}
	}
	return false
}

// pinInferredRef is the digest-pinned ref of the inferred contract revision
// ref (or digest) names on an external system the view shows, "" when none
// does: an inferred contract is no fleet revision.
func pinInferredRef(snap *fleet.FleetSnapshot, ref, digest string) string {
	for _, rec := range snap.Externals {
		if rec.Provider == nil {
			continue
		}
		for _, pr := range rec.Provider.Revisions {
			if (pr.Ref == ref || digest != "" && pr.Digest == digest) && fleet.ClassifyContentIdentity(pr.Ref, pr.Digest).Retrievable() {
				return pr.Ref
			}
		}
	}
	return ""
}

// pinVisibleRefs pins an old and a new ref with pinVisibleRef, naming the
// argument a refusal is about.
func pinVisibleRefs(snap *fleet.FleetSnapshot, oldRef, newRef, oldName, newName string) (string, string, error) {
	pinnedOld, err := pinVisibleRef(snap, oldRef)
	if err != nil {
		return "", "", fmt.Errorf("%s %w", oldName, err)
	}
	pinnedNew, err := pinVisibleRef(snap, newRef)
	if err != nil {
		return "", "", fmt.Errorf("%s %w", newName, err)
	}
	return pinnedOld, pinnedNew, nil
}
