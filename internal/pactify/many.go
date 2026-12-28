package pactify

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/trianalab/pacto/v5/internal/discover"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Many pactifies each folder in dirs with base, which names no folder or
// service. A folder that fails does not stop the others: the error names it,
// and its Result is nil when
// nothing could be planned. Folders that would get the same name are each
// named <parent>-<name>, listed in Bulk.Renamed.
func Many(ctx context.Context, base Options, dirs []string, writeFile func(string, []byte, os.FileMode) error) (*Bulk, error) {
	if base.Name != "" && len(dirs) > 1 {
		return nil, fmt.Errorf("a name is one service's, so it cannot be given with %s", words.Count(len(dirs), "folder", "folders"))
	}
	out := &Bulk{Results: make([]*Result, len(dirs)), Skipped: []string{}}
	names := folderNames(dirs)
	count := map[string]int{}
	for _, n := range names {
		count[n]++
	}
	var errs []error
	for i, dir := range dirs {
		opts := base
		opts.Dir = dir
		// ponytail: <parent>-<name> can clash again (x/a/api and y/a/api); Init
		// then plans both and pacto ci blocks the second.
		if n := names[i]; n != "" && count[n] > 1 {
			abs, _ := filepath.Abs(dir) // ponytail: Abs fails only without a working directory
			opts.Name = contract.SanitizeName(filepath.Base(filepath.Dir(abs)) + "-" + n)
			out.Renamed = append(out.Renamed, fmt.Sprintf("%s is %s: %s is also another folder's name in this run", dir, opts.Name, n))
		}
		r, err := Init(ctx, opts, writeFile)
		out.Results[i] = r
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dir, err))
		}
	}
	return out, errors.Join(errs...)
}

// folderNames is the name Init gives each folder, "" for one it cannot name.
func folderNames(dirs []string) []string {
	out := make([]string, len(dirs))
	for i, dir := range dirs {
		if sc, err := discover.Dir(dir); err == nil {
			out[i], _ = serviceName("", sc, dir)
		}
	}
	return out
}
