package app

import (
	"context"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// BlockSchemaPage is one page of a block's field details as pacto block
// get --detail schema and pacto_block_get {detail: schema} answer it: when
// it was read, whether the block's parameters and its kind's schema were
// read whole, the version of that schema and the cursor of the next page.
type BlockSchemaPage struct {
	Fields        []block.FieldDetail `json:"fields"`
	Next          string              `json:"next,omitempty"`
	AsOf          string              `json:"asOf"`
	Completeness  fleet.Completeness  `json:"completeness"`
	Partial       string              `json:"partial,omitempty"`
	SchemaVersion string              `json:"schemaVersion,omitempty"`
}

// BlockSchema explains the fields of the block ref pins (path narrows it
// to one field and those under it), from its kind's schema at the block's
// exact version, one page from cursor of at most limit fields.
func (s *Service) BlockSchema(ctx context.Context, ref, path, cursor string, limit int) (BlockSchemaPage, error) {
	page, err := s.BlockKernel().Schema(ctx, block.ParseRef(ref), path, block.Page{Cursor: cursor, Limit: limit})
	if err != nil {
		return BlockSchemaPage{}, err
	}
	out := BlockSchemaPage{Fields: page.Fields, Next: page.Next, AsOf: time.Now().UTC().Format(time.RFC3339), Completeness: fleet.CompletenessComplete, Partial: page.Partial,
		SchemaVersion: page.Version}
	if page.Partial != "" {
		out.Completeness = fleet.CompletenessPartial
	}
	return out, nil
}
