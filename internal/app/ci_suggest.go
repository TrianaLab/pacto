package app

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// pathSegment splits a contract path written as validation writes one
// (dependencies[payments].compatibility) into its keys and indexes.
var pathSegment = regexp.MustCompile(`[^.\[\]]+`)

// rowSuggestions are the fixes Pacto knows for file, whose content is raw:
// each proposal pacto ci made for it (a range for an unknown range, a ref, an
// expiry for an undated break) and each refusal with a closest value, as a
// replacement of the lines it touches with their indentation kept. A path
// that does not locate in raw suggests nothing.
func rowSuggestions(raw []byte, file string, proposed []contract.Inferred, refusals []refusal.Refusal) []ci.Suggestion {
	lines := strings.Split(string(raw), "\n")
	var out []ci.Suggestion
	// add keeps one suggestion per line: a second fix on a line already
	// suggested applies over the first, so both land in one suggestion.
	add := func(s ci.Suggestion) {
		lines[s.Line-1] = s.Replace
		if i := slices.IndexFunc(out, func(o ci.Suggestion) bool { return o.Line == s.Line }); i >= 0 {
			out[i].Replace, out[i].Message, out[i].Code = s.Replace, out[i].Message+"; "+s.Message, cmp.Or(out[i].Code, s.Code)
			return
		}
		out = append(out, s)
	}
	for _, p := range proposed {
		if p.Declare == "" {
			continue
		}
		if s, ok := suggestAt(raw, lines, p.Field, p.Declare, true); ok {
			s.File, s.Message = file, "inferred from "+p.Source+": accept it by declaring it in pacto.yaml"
			add(s)
		}
	}
	for _, r := range refusals {
		segs := pathSegment.FindAllString(r.Path, -1)
		if r.Closest == "" || len(segs) == 0 || strings.HasSuffix(r.Path, "]") {
			continue
		}
		if s, ok := suggestAt(raw, lines, r.Path, segs[len(segs)-1]+": "+strconv.Quote(r.Closest), false); ok {
			s.File, s.Code, s.Message = file, string(r.Code), r.Message
			add(s)
		}
	}
	return out
}

// suggestAt replaces the line of field in raw with declare at the field's
// column; lines holds raw's lines with the suggestions made so far applied. With insert, a field that is absent from the sequence item that
// holds it becomes the item's first key, the item's first line moving below
// it at the same indentation.
//
// ponytail: insert assumes the parent is a sequence item, as every proposed
// field's is (dependencies[<name>], breaks[<i>]).
func suggestAt(raw []byte, lines []string, field, declare string, insert bool) (ci.Suggestion, bool) {
	segs := pathSegment.FindAllString(field, -1)
	line, col, depth := contract.LocateDepth(raw, segs)
	if line == 0 || strings.ContainsAny(lines[line-1][:col-1], "{[") {
		// Not found, or inside a flow collection a line replacement would cut.
		return ci.Suggestion{}, false
	}
	text := lines[line-1]
	switch {
	case depth == len(segs):
		return ci.Suggestion{Line: line, EndLine: line, Replace: text[:col-1] + declare}, true
	case insert && depth == len(segs)-1:
		return ci.Suggestion{Line: line, EndLine: line, Replace: text[:col-1] + declare + "\n" + strings.Repeat(" ", col-1) + text[col-1:]}, true
	}
	return ci.Suggestion{}, false
}
