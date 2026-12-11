package block

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// SkeletonsDir is the folder of a golden path bundle that holds the
// skeletons it ships, one folder per skeleton id.
const SkeletonsDir = "skeletons/"

// The external skeleton references a golden path may name (27o): an
// oci:// bundle pinned by digest, or an https:// git repository pinned by
// a full commit. A tag or a branch moves, so it is never one of them.
var (
	ociSkeletonRef = regexp.MustCompile(`^oci://([^@\s]+)@(sha256:[a-f0-9]{64})$`)
	gitSkeletonRef = regexp.MustCompile(`^(https://[^#\s]+)#([a-f0-9]{40})$`)
)

// Skeleton reference kinds ExternalSkeleton answers.
const (
	SkeletonOCI = "oci"
	SkeletonGit = "git"
)

// ExternalSkeleton is where the external skeleton ref points: SkeletonOCI
// with the repository and its digest, or SkeletonGit with the https URL
// and the commit. ok is false for a bundle folder and for a reference that
// is not pinned.
func ExternalSkeleton(ref string) (kind, location, pin string, ok bool) {
	if m := ociSkeletonRef.FindStringSubmatch(ref); m != nil {
		return SkeletonOCI, m[1], m[2], true
	}
	if m := gitSkeletonRef.FindStringSubmatch(ref); m != nil {
		return SkeletonGit, m[1], m[2], true
	}
	return "", "", "", false
}

// SkeletonFolder is the folder of the golden path's files the skeleton s
// is read from: its ref for a skeleton the bundle ships, and
// skeletons/<id> for an external one, where the caller places the files it
// fetched. Any other ref is ArgumentInvalid.
func SkeletonFolder(s contract.TemplateSkeleton) (string, error) {
	if strings.HasPrefix(s.Ref, SkeletonsDir) {
		return strings.TrimSuffix(s.Ref, "/") + "/", nil
	}
	if _, _, _, ok := ExternalSkeleton(s.Ref); ok {
		return SkeletonsDir + s.ID + "/", nil
	}
	return "", refusal.New(refusal.ArgumentInvalid, "language", "skeleton "+s.ID+" is at "+s.Ref+": a skeleton is a folder of the golden path ("+SkeletonsDir+"<id>), an oci:// reference pinned by digest or an https:// git repository pinned by a full commit; a tag or a branch is refused")
}

// PickSkeleton is the skeleton of offered the language id names: the only
// one when id is empty and the path offers one, none when the path offers
// none and id is empty. Another id, or an empty one among several, is
// ArgumentInvalid at language, listing the ids offered.
func PickSkeleton(offered []contract.TemplateSkeleton, id string) (*contract.TemplateSkeleton, error) {
	ids := make([]string, len(offered))
	for i, s := range offered {
		if s.ID == id || id == "" && len(offered) == 1 {
			return &offered[i], nil
		}
		ids[i] = s.ID
	}
	switch {
	case len(offered) == 0 && id == "":
		return nil, nil
	case len(offered) == 0:
		return nil, refusal.New(refusal.ArgumentInvalid, "language", "the golden path offers no skeletons, so it takes no language: drop --language")
	case id == "":
		return nil, refusal.New(refusal.ArgumentInvalid, "language", "the golden path offers several skeletons: pick one with --language ("+strings.Join(ids, ", ")+")")
	}
	return nil, refusal.New(refusal.ArgumentInvalid, "language", "the golden path offers no skeleton "+id+": pick one of "+strings.Join(ids, ", "))
}

// ApplySkeleton is a golden path's files with the skeleton s copied to the
// service root and every skeleton folder left out. The skeleton is read
// from its SkeletonFolder, so an external one must already be fetched
// there; a skeleton file at a path the golden path also writes is
// refused, never overwritten, and so is a skeleton folder that holds no
// file.
func ApplySkeleton(files map[string][]byte, s *contract.TemplateSkeleton) (map[string][]byte, error) {
	out := map[string][]byte{}
	var from string
	if s != nil {
		var err error
		if from, err = SkeletonFolder(*s); err != nil {
			return nil, err
		}
	}
	for name, data := range files {
		if !strings.HasPrefix(name, SkeletonsDir) {
			out[name] = data
		}
	}
	copied := 0
	for name, data := range files {
		rest, ok := strings.CutPrefix(name, from)
		if from == "" || !ok {
			continue
		}
		if _, taken := out[rest]; taken {
			return nil, fmt.Errorf("skeleton %s gives %s, a file the golden path also writes", s.ID, rest)
		}
		out[rest] = data
		copied++
	}
	if s != nil && copied == 0 {
		return nil, fmt.Errorf("skeleton %s names %s, which holds no file of the golden path", s.ID, s.Ref)
	}
	return out, nil
}
