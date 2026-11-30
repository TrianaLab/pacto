package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// addPageFlags adds --cursor and --page-size to a list command.
func addPageFlags(cmd *cobra.Command) {
	d := fleet.Budgets().Defaults
	cmd.Flags().String("cursor", "", "continue from the nextCursor of an earlier --output-format json answer, with the same filters; it answers while the sources read the same content")
	cmd.Flags().Int("page-size", 0, fmt.Sprintf("items per page (0 = %d, at most %d); with --output-format json the answer's nextCursor continues the list", d.PageSize, d.MaxPageSize))
}

// cliPager is the page a list command reads: the snapshot content and the
// filter digest its next cursor carries.
type cliPager struct{ base, digest string }

// cliPage resolves --cursor and --page-size for a list over q whose filter,
// paging left out, is key: the offset and limit to read. A CLI run holds one
// snapshot, so a cursor answers while the sources build the same content.
// --page-size or a cursor pages by the budget table's page size; without
// them --limit and --offset read as before, so -o json answers what MCP and
// the dashboard answer.
func cliPage(cmd *cobra.Command, q *fleet.Query, key any, offset, limit int) (cliPager, int, int, error) {
	cur, _ := cmd.Flags().GetString("cursor")
	size, _ := cmd.Flags().GetInt("page-size")
	p := cliPager{base: q.ContentID(), digest: fleet.QueryDigest(key)}
	if cur != "" && offset != 0 {
		return p, 0, 0, refusal.New(refusal.ArgumentInvalid, "--offset", "pass either --cursor or --offset; the cursor carries its own offset")
	}
	var err error
	if cur != "" || size != 0 {
		if limit, err = fleet.PageSize(size); err != nil {
			return p, 0, 0, err
		}
	}
	if cur != "" {
		offset, err = fleet.DecodeCursor(cur, p.base, p.digest)
	}
	return p, offset, limit, err
}

// answer is v with nextCursor beside its keys when the list continues at
// next.
func (p cliPager) answer(v any, next int, more bool) any {
	if !more {
		return v
	}
	return fleet.WithNextCursor(v, p.base, next, p.digest)
}
