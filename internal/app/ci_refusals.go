package app

import (
	"path"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// rowFixes sets the row's refusals from its impact answer res (nil when
// impact did not run) and the suggestions Pacto knows for its pacto.yaml,
// each bounded with its total.
func (f *ciFolder) rowFixes(res *impact.Result) {
	refusals := rowRefusals(f.row, res)
	f.row.Refusals, f.row.RefusalsTotal = refusals[:min(len(refusals), ci.MaxRefusals)], len(refusals)
	if f.asWritten == nil {
		return
	}
	raw, _ := f.asWritten.Raw() // ponytail: an unreadable file locates nothing, so it suggests nothing
	s := rowSuggestions(raw, path.Join(f.row.Dir, "pacto.yaml"), f.proposed, refusals)
	f.row.Suggestions, f.row.SuggestionsTotal = s[:min(len(s), ci.MaxSuggestions)], len(s)
}

// rowRefusals are the catalog refusals behind a blocked row, from impact's
// one emitter with the command that shows the row's answer again. An
// unverified or clear row, or one impact never answered, has none: an
// unverified consumer is unknown, never a refusal.
func rowRefusals(row ci.Row, res *impact.Result) []refusal.Refusal {
	if res == nil || row.Impact.Gate != impact.GateBlocked {
		return nil
	}
	return res.Refusals("pacto impact oci://" + row.Repository + "@" + row.BaselineDigest + " " + row.Dir)
}
