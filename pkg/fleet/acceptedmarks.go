package fleet

import (
	"encoding/json"
	"maps"
	"os"
	"sync"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// AcceptedMarks is, per registry repository in its one form
// (contract.CanonicalOCIRepository), the newest final version the one
// acceptance judged accepted: [OfferingAcceptance] for an offering,
// [ServiceAcceptance] for any other kind. Both raise it themselves, so
// every reader that judges a revision accepted (the provision and
// environment gates, the consumable list, an edit's base, a binding's
// declaration) keeps the floor no registry writer lowers by deleting,
// overwriting or hiding a tag (R7-2). A mark is never lowered. The
// promoter keeps its marks in its accepted ConfigMap, which the operator
// signs into its target snapshot; a client keeps its own beside its
// bundle cache (Load). The zero value is ready; nil keeps nothing.
type AcceptedMarks struct {
	mu   sync.Mutex
	m    map[string]string
	file string
	read bool
}

// Load reads the marks kept at file once, and keeps every later raise
// there too: the first call names the file. A file that cannot be read or
// written keeps the marks in memory alone.
func (a *AcceptedMarks) Load(file string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.read {
		return
	}
	a.read, a.file = true, file
	if raw, err := os.ReadFile(file); err == nil {
		var m map[string]string
		_ = json.Unmarshal(raw, &m) // a corrupt file is no mark
		for repo, v := range m {
			RaiseMark(a.marks(), repo, v)
		}
	}
}

// Raise records version for repo when it is newer than its mark, and
// returns the mark when it is newer than version ("" otherwise, and for a
// nil a). A prerelease or a version that is not semver raises nothing.
func (a *AcceptedMarks) Raise(repo, version string) string {
	if a == nil {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := contract.CanonicalOCIRepository(repo)
	was := a.marks()[key]
	newer := RaiseMark(a.m, repo, version)
	if a.file != "" && a.m[key] != was {
		// ponytail: last writer wins between concurrent processes; a lost
		// mark leaves the fleet view's and the snapshot's checks.
		raw, _ := json.Marshal(a.m)
		_ = os.WriteFile(a.file, raw, 0o600)
	}
	return newer
}

// Marks is a copy of every mark, nil for a nil a.
func (a *AcceptedMarks) Marks() map[string]string {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return maps.Clone(a.m)
}

// marks is a.m, made when nil. a.mu is held.
func (a *AcceptedMarks) marks() map[string]string {
	if a.m == nil {
		a.m = map[string]string{}
	}
	return a.m
}

// accepted raises repo's mark with version when how says the one
// acceptance accepted it: the one seam [OfferingAcceptance] and
// [ServiceAcceptance] raise marks through.
func (a *AcceptedMarks) accepted(how, repo, version string) {
	if how != "" && repo != "" {
		a.Raise(repo, version)
	}
}

// RaiseMark raises marks[repo] (repo in its one form) to version when
// version is a final semver newer than it, and returns the mark when it is
// newer than version ("" otherwise). A prerelease or a version that is not
// semver raises nothing and returns "".
func RaiseMark(marks map[string]string, repo, version string) string {
	if v, err := semver.Parse(version, semver.Lenient); err != nil || v.Prerelease() != "" {
		return ""
	}
	key := contract.CanonicalOCIRepository(repo)
	switch was := marks[key]; {
	case was != "" && semver.Compare(version, was) < 0:
		return was
	case was == "" || semver.Compare(version, was) > 0:
		marks[key] = version
	}
	return ""
}
