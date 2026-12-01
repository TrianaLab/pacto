package mcp

import (
	"context"
	"fmt"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// pageArgs are the paging arguments of a list tool: an opaque cursor from the
// previous answer's nextCursor and the page size.
type pageArgs struct {
	Cursor   string `json:"cursor"`
	PageSize int    `json:"page_size"`
}

// cursorPin is the ContentID of the snapshot the cursor reads, "" without
// one.
func (p pageArgs) cursorPin() (string, error) {
	if p.Cursor == "" {
		return "", nil
	}
	return fleet.CursorSnapshot(p.Cursor)
}

// paging is p, so budgeted can read and set the page size of any arguments
// that embed pageArgs (pagedSpec).
func (p *pageArgs) paging() *pageArgs { return p }

// pageProps are the schema properties of pageArgs.
func pageProps() map[string]property {
	d := fleet.Budgets().Defaults
	return map[string]property{
		"cursor":    {Type: "string", Description: "Opaque cursor from nextCursor; it reads the snapshot it was issued against. Pass it with the same arguments"},
		"page_size": {Type: "integer", Description: fmt.Sprintf("Items per page, default %d, at most %d", d.PageSize, d.MaxPageSize)},
	}
}

// withPageProps is props with the paging properties added.
func withPageProps(props map[string]property) map[string]property {
	for k, v := range pageProps() {
		props[k] = v
	}
	return props
}

// deprecatedPaging is the description of a list tool's offset and limit.
const deprecatedPaging = "Deprecated: use cursor and page_size; removed in the next minor release. "

// listPage is the slice of a list one call reads: offset and limit, and the
// snapshot and argument digest its next cursor carries.
type listPage struct {
	base, digest  string
	offset, limit int
}

// resolve is the page a call with args reads: from its cursor, else from the
// deprecated offset and limit. A cursor with an offset is refused; page_size
// (default from the budget table whenever a cursor or page_size is passed)
// takes over limit.
func (p pageArgs) resolve(ctx context.Context, args any, offset, limit int) (listPage, error) {
	if p.Cursor != "" && offset != 0 {
		return listPage{}, refusal.New(refusal.ArgumentInvalid, "offset", "pass either cursor or offset; the cursor carries its own offset")
	}
	pg := listPage{digest: fleet.QueryDigest(args), offset: offset, limit: limit}
	if n := noteFrom(ctx); n != nil {
		pg.base = n.contentID
	}
	var err error
	if p.Cursor != "" || p.PageSize != 0 {
		if pg.limit, err = fleet.PageSize(p.PageSize); err != nil {
			return listPage{}, err
		}
	}
	if p.Cursor != "" {
		pg.offset, err = fleet.DecodeCursor(p.Cursor, pg.base, pg.digest)
	}
	return pg, err
}

// withNextCursor is v with nextCursor beside its own keys when the list
// continues at next; v as it is otherwise. The cursor carries the
// unrestricted snapshot's ContentID, never the viewed query's id.
func withNextCursor(v any, pg listPage, next int, more bool) any {
	if !more || pg.base == "" {
		return v
	}
	return fleet.WithNextCursor(v, pg.base, next, pg.digest)
}
