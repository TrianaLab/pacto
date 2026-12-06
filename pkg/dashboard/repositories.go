package dashboard

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/runrecord/stats"
)

// statsRestricted reports whether the caller counts only the services of
// their view: a viewer, or an open host whose callers nobody identifies.
func (s *Server) statsRestricted(ctx context.Context) bool {
	return s.opts.View != nil || s.authSummary(ctx).Mode == "open"
}

// withRuns is q with the CI run records the caller may see joined to its
// repositories, read through the Metrics page's reader under the caller's
// stats scope, so a hidden service's runs never land on a visible namesake.
// Without a stats repository q reads none and every plan is unknown; a
// restricted caller with nothing in view reads nothing.
func (s *Server) withRuns(ctx context.Context, q *fleet.Query) (*fleet.Query, error) {
	if s.opts.Stats == nil {
		return q, nil
	}
	restricted := s.statsRestricted(ctx)
	sc, _, err := s.statsScope(ctx, restricted)
	if err != nil {
		return nil, err
	}
	var set stats.RecordSet
	switch {
	case !restricted:
		set, err = s.opts.Stats(ctx, nil)
	case len(sc.Names) > 0:
		set, err = s.opts.Stats(ctx, sc.Names)
	}
	if err != nil {
		msg := "reading run records from " + s.opts.StatsRegistry + " failed"
		if restricted {
			return nil, huma.Error503ServiceUnavailable(msg)
		}
		return nil, huma.Error503ServiceUnavailable(msg, err)
	}
	return q.WithCIRuns(stats.CIRunsOf(set, sc, s.now().UTC())), nil
}

// badgeServices is the names of services, among refs, that /badge/ serves:
// the repository page shows their badge snippets.
func (s *Server) badgeServices(q *fleet.Query, refs []fleet.EntityRef) []string {
	optedIn := s.badgeOptIn()
	if optedIn == nil {
		return nil
	}
	var out []string
	for _, r := range refs {
		_, name := fleet.ParseServiceKey(fleet.ServiceKey(r.Key))
		if _, ok := q.Badge(name, fleet.BadgeCompleteness, optedIn); ok {
			out = append(out, name)
		}
	}
	return out
}
