package fleet

import (
	"encoding/json"

	pdigest "github.com/trianalab/pacto/v5/pkg/digest"
)

// BuildDigest is a snapshot's identity together with the indexes Build fills
// beside it, so an optimised Build is held to the same graph as before.
func BuildDigest(s *FleetSnapshot) string {
	data, err := json.Marshal(map[string]any{
		"snapshotID":            s.SnapshotID,
		"forwardDeps":           s.forwardDeps,
		"reverseDeps":           s.reverseDeps,
		"forwardDepsByRevision": s.forwardDepsByRevision,
		"observedForward":       s.observedForward,
		"observedReverse":       s.observedReverse,
		"inferredForward":       s.inferredForward,
		"inferredReverse":       s.inferredReverse,
		"templateEdges":         s.templateEdges,
	})
	if err != nil {
		panic(err)
	}
	return pdigest.Of(data)
}
