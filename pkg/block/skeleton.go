package block

import (
	"fmt"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// SkeletonsDir is the folder of a golden path bundle that holds the
// skeletons it ships, one folder per skeleton id.
const SkeletonsDir = "skeletons/"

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
// service root and every skeleton folder left out. Only a skeleton the
// bundle ships (skeletons/<id>) is read here; a skeleton file at a path
// the golden path also writes is refused, never overwritten, and so is a
// skeleton folder that holds no file.
func ApplySkeleton(files map[string][]byte, s *contract.TemplateSkeleton) (map[string][]byte, error) {
	out := map[string][]byte{}
	var from string
	if s != nil {
		if !strings.HasPrefix(s.Ref, SkeletonsDir) {
			return nil, refusal.New(refusal.ArgumentInvalid, "language", "skeleton "+s.ID+" is at "+s.Ref+": this Pacto copies only a skeleton the golden path ships under "+SkeletonsDir+"<id>")
		}
		from = strings.TrimSuffix(s.Ref, "/") + "/"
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
