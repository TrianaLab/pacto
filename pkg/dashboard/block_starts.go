package dashboard

import (
	"path"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// objectOf is the kind of object change c makes and the golden path it
// starts from, the one rule every listing of a change reads (unified audit
// R5-02, RC08): the kernel plans a new service from a golden path as kind
// golden-path with start golden_path, but what it makes is a service, so a
// draft, a Delivery row and its link say service, never "golden-path
// <the new service's name>". origin is "" for every other change.
func objectOf(c block.Change) (kind block.Kind, origin string) {
	if c.Kind == block.KindGoldenPath && c.Start != nil && c.Start.GoldenPath != nil {
		return block.KindService, path.Base(c.Start.GoldenPath.Repo)
	}
	return c.Kind, ""
}
