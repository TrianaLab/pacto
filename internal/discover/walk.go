package discover

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/ignore"
)

// maxScanDepth bounds how deep Walk descends below its root.
const maxScanDepth = 8

// Skip is a folder the walk did not descend into and says so: one the root
// .pactoignore hid, or one the depth cap cut.
type Skip struct {
	Rel  string // slash path below the root
	Rule string // ".pactoignore:<line>" or "depth limit 8"
}

// WalkResult is what one repository walk found.
type WalkResult struct {
	Dirs    []string // every directory holding a pacto.yaml file, in walk (lexical) order
	Skipped []Skip   // .pactoignore and depth-cap skips; hidden, node_modules and vendor are never listed
}

// Walk finds every service folder under root. It skips hidden directories
// (except the root), node_modules, vendor, every directory the root
// .pactoignore ignores and anything past the depth cap; the last two it
// records in Skipped with the deciding rule, so a cut folder is named. Only
// directories are asked, never pacto.yaml, so a file pattern never hides a
// service. Walk errors go to onErr, whose result the walk returns to
// filepath.WalkDir.
//
// ponytail: one root .pactoignore; nested .pactoignore files stay packaging-only (D2).
// ponytail: one depth-cap Skip per cut subtree root, however many there are;
// summarise past N entries, as fleetsrc's unreadableDirs does, if deep source
// trees make pacto ci and pacto migrate noisy.
func Walk(ctx context.Context, root string, onErr func(path string, err error) error) (WalkResult, error) {
	m, err := ignore.Load(os.DirFS(root))
	if err != nil {
		return WalkResult{}, fmt.Errorf("read %s: %w", ignore.IgnoreFileName, err)
	}
	var res WalkResult
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return onErr(p, walkErr)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !d.IsDir() {
			if d.Name() == "pacto.yaml" {
				res.Dirs = append(res.Dirs, filepath.Dir(p))
			}
			return nil
		}
		if skipDir(root, p, d) {
			return fs.SkipDir
		}
		if p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p) // WalkDir only visits paths below root, so Rel cannot fail
		rel = filepath.ToSlash(rel)
		if line, ignored := m.IgnoredBy(rel, true); ignored && line > 0 {
			res.Skipped = append(res.Skipped, Skip{Rel: rel, Rule: ignore.IgnoreFileName + ":" + strconv.Itoa(line)})
			return fs.SkipDir
		}
		if strings.Count(rel, "/") >= maxScanDepth {
			res.Skipped = append(res.Skipped, Skip{Rel: rel, Rule: "depth limit " + strconv.Itoa(maxScanDepth)})
			return fs.SkipDir
		}
		return nil
	})
	return res, err
}

// skipDir reports whether a directory is silently not descended into: hidden
// dirs (except the root itself), well-known vendor/dependency dirs and a
// chart's templates, subcharts and CRDs. Walk applies the depth cap itself,
// because it lists that cut.
func skipDir(root, p string, d fs.DirEntry) bool {
	if p == root {
		return false
	}
	name := d.Name()
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || chartInternal(p)
}

// chartInternal reports whether the folder p is a Helm chart's templates,
// subcharts or CRDs: files that are not YAML until rendered, or another
// chart's.
func chartInternal(p string) bool {
	switch filepath.Base(p) {
	case "templates", "charts", "crds":
		_, err := os.Stat(filepath.Join(filepath.Dir(p), "Chart.yaml"))
		return err == nil
	}
	return false
}
