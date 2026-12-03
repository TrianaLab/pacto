package doc

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contractview"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
)

// BuildStaticExport returns the embedded dashboard UI tree (path -> bytes) with
// index.html replaced by the ported dashboard (next.html) embedding the snapshot
// as window.__PACTO_STATIC__, so its service and contract pages render offline
// with no backend.
//
// [dashboard.EmbeddedUI] is the ONE thing this package still takes from the
// server package, and it is a byte tree, not behaviour. It cannot move to a leaf
// without relocating pkg/dashboard/ui/, which is pinned from three places
// outside this package: the frontend's Vite outDir empties it on every build,
// ci.mk gates `git diff --exit-code pkg/dashboard/ui/`, and
// .github/workflows/ui-rebuild-commit.yml does `rm -rf pkg/dashboard/ui`. See
// the package doc for the shape of the eventual fix.
func BuildStaticExport(d *contractview.ServiceDetails, g *contractview.GlobalGraph) (map[string][]byte, error) {
	return buildStaticExport(dashboard.EmbeddedUI(), d, g)
}

// buildStaticExport is the testable inner function that accepts an injectable fs.FS.
func buildStaticExport(uiFS fs.FS, d *contractview.ServiceDetails, g *contractview.GlobalGraph) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(uiFS, ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, rerr := fs.ReadFile(uiFS, p)
		if rerr != nil {
			return rerr
		}
		out[p] = data
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading embedded ui: %w", err)
	}

	// The export opens on the ported dashboard: next.html is the page, written as
	// the export's index.html so the site opens on it.
	idx, ok := out["next.html"]
	if !ok {
		return nil, fmt.Errorf("embedded ui missing next.html")
	}

	// Request-semantic static fixtures (ADR-6): each fixture
	// names the method + path (+ response) of one operation the offline single-service
	// app calls, so the transport matches by request semantics and an unfixtured
	// operation fails honestly rather than returning a misleading 200 + null. The set
	// is exactly the offline contract: the services list (empty), this service, its
	// graph, its versions, a specific version, per-source breakdown, its dependents,
	// its cross-references (a deliberate EXPLICIT null) and same-version diff (no changes).
	routes := []map[string]any{
		// The offline export is a NON-Fleet host: it serves none of the /api/fleet/*
		// product endpoints. Declaring capabilities explicitly (fleet:false) switches
		// the dashboard's router to the offline set (the service and contract pages
		// drawn from these legacy reads) instead of the fleet pages.
		{"method": "GET", "path": "/api/capabilities", "response": map[string]any{"fleet": false, "impact": false, "observed": false}},
		{"method": "GET", "path": "/api/services", "response": []any{}},
		{"method": "GET", "path": "/api/services/" + d.Name, "response": d},
		{"method": "GET", "path": "/api/graph", "response": g},
		{"method": "GET", "path": "/api/services/" + d.Name + "/versions", "response": []contractview.Version{{Version: d.Version, IsCurrent: true}}},
		{"method": "GET", "path": "/api/services/" + d.Name + "/versions/" + d.Version, "response": d},
		{"method": "GET", "path": "/api/services/" + d.Name + "/sources", "response": &contractview.AggregatedService{
			Name:    d.Name,
			Sources: []contractview.ServiceSourceData{{SourceType: "local", Service: d}},
			Merged:  d,
		}},
		{"method": "GET", "path": "/api/services/" + d.Name + "/dependents", "response": []any{}},
		{"method": "GET", "path": "/api/services/" + d.Name + "/refs", "response": nil},
		{"method": "GET", "path": "/api/diff", "query": map[string]string{"from_name": d.Name, "from_version": d.Version, "to_name": d.Name, "to_version": d.Version}, "response": &contractview.DiffResult{
			From:           contractview.Ref{Name: d.Name, Version: d.Version, Source: "local"},
			To:             contractview.Ref{Name: d.Name, Version: d.Version, Source: "local"},
			Classification: "NON_BREAKING",
			Changes:        []contractview.DiffChange{},
		}},
	}
	// payload holds only marshalable structs; Marshal cannot fail here.
	payload, _ := json.Marshal(map[string]any{"service": d.Name, "routes": routes})

	script := "<script>window.__PACTO_STATIC__ = " + string(payload) + ";</script>"
	inject := func(page []byte) []byte { return []byte(strings.Replace(string(page), "</head>", script+"</head>", 1)) }
	// ponytail: the legacy views stay reachable as legacy.html, with the same
	// snapshot, until the Svelte views they are retire (#600 M12).
	if legacy, ok := out["index.html"]; ok {
		out["legacy.html"] = inject(legacy)
	}
	out["index.html"] = inject(idx)
	return out, nil
}
