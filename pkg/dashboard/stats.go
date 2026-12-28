package dashboard

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// LimitationEnvironmentOrderUnknown says environments are listed by name, or
// some of them are, because no Stage graph the caller can read orders them. It
// is the fleet map's code too.
const LimitationEnvironmentOrderUnknown = fleet.LimitationEnvironmentOrderUnknown

// The texts a row carries in place of a link it cannot have.
const (
	noteNotInSnapshot = "not in the current snapshot"
	noteAmbiguous     = "ambiguous: more than one service has this name"
)

const day = 24 * time.Hour

// The default and largest page of service rows and records.
const (
	statsPage    = 25
	maxStatsPage = 100
)

// now is the server's clock (Options.Now).
func (s *Server) now() time.Time {
	if s.opts.Now != nil {
		return s.opts.Now()
	}
	return time.Now()
}

// clockKey carries the server's clock on a request's context (withClock), so a
// helper that holds only the context (pausesOf, a refusal, a block read) reads
// the same time the server stamps (R13-17, RC34): a host with its own clock (the
// browser demo's fixed story clock) is read everywhere, never the wall clock beside it.
type clockKey struct{}

func (s *Server) withClock(ctx context.Context) context.Context {
	return context.WithValue(ctx, clockKey{}, s.now)
}

// nowOf is the clock ctx carries, else the wall clock.
func nowOf(ctx context.Context) time.Time {
	if f, ok := ctx.Value(clockKey{}).(func() time.Time); ok {
		return f()
	}
	return time.Now()
}

// registerStatsOperations registers the Metrics endpoints when a stats
// repository is configured.
func (s *Server) registerStatsOperations(api huma.API) {
	if s.opts.Stats == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-stats",
		Method:      http.MethodGet,
		Path:        "/api/stats",
		Summary:     "Pacto outcomes over time",
		Description: "Unsigned statistics from the configured stats repository: the same totals as pacto stats, " +
			"per day or week. Services outside the caller's view are counted in hidden.present and never named.",
		Tags:   []string{"Stats"},
		Errors: []int{http.StatusServiceUnavailable},
	}, s.getStats)
	huma.Register(api, huma.Operation{
		OperationID: "get-stats-records",
		Method:      http.MethodGet,
		Path:        "/api/stats/records",
		Summary:     "The records behind a statistic",
		Description: "The visible run records one number of /api/stats counts, newest first, with links " +
			"to the services, revisions and change analyses they name.",
		Tags:   []string{"Stats"},
		Errors: []int{http.StatusServiceUnavailable},
	}, s.getStatsRecords)
}

type statsInput struct {
	Window         string    `query:"window" enum:"7d,30d,90d,month" default:"30d" doc:"How far back the answer looks: daily buckets for 7d, weekly for 30d, 90d and month; month is the calendar month to date, from its first day in UTC"`
	ServicesOffset int       `query:"servicesOffset" minimum:"0" default:"0" doc:"First service row to return"`
	ServicesLimit  int       `query:"servicesLimit" minimum:"1" maximum:"100" default:"25" doc:"Service rows to return"`
	Scope          string    `query:"scope" enum:"me,teams,fleet" doc:"Narrows the records to the services of the person looking (me), of their teams (teams) or keeps the whole fleet (fleet). A scope that cannot be resolved answers the fleet with a SCOPE_UNRESOLVED limitation"`
	Teams          string    `query:"teams" doc:"With scope=teams: comma-separated canonical owner keys the reader chose; never reported as membership"`
	Service        string    `query:"service" maxLength:"253" doc:"Only the records of the service with exactly this name, as Metrics narrowed to one service counts them; coverage records name no service and are left out"`
	Since          time.Time `query:"since" doc:"Narrows the window to the records at or after this time, UTC: a range brushed on the window; never widens it"`
	Until          time.Time `query:"until" doc:"Narrows the window to the records before this time, UTC; never widens it"`
}

// statsScopeInput is the Showing filter of Metrics (amendment 26g): the
// records of the services of the person looking, of their teams or of the
// teams the reader chose. Records that name no service, such as coverage,
// stay: they describe the whole fleet.
// statsScopeInput is the Showing filter's scope and, when a page reads its
// own services' figures (a service, its data box, a team), those services:
// their backup runs join the records (joinBackupRuns).
type statsScopeInput struct {
	Scope, Teams string
	Services     []string
	// Configuration, with Services, narrows the backup runs to one data
	// box's (joinBackupRuns): a data box page counts its own backups, never
	// its service's other boxes' (R11-02, RC13).
	Configuration string
	// Domain and Cluster narrow the records to the services in that scope,
	// the very services the scope's metric facts count (pkg/facts services).
	Domain, Cluster string
}

type statsRecordsInput struct {
	Window        string    `query:"window" enum:"7d,30d,90d,month" default:"30d" doc:"How far back the answer looks; month is the calendar month to date, from its first day in UTC"`
	Metric        string    `query:"metric" enum:"breaking,protected,changes,clear,blocked,unverified,held,failed,rolledBack,verificationFailed,changeFailures,promotions,leadTime,coverage,backups" required:"true" doc:"The number whose records to list"`
	Environment   string    `query:"environment" maxLength:"253" doc:"Only the records that count under this environment; coverage ignores it"`
	Service       string    `query:"service" maxLength:"253" doc:"Only the records of the service with exactly this name, as a service page lists its recent runs; coverage records name no service and are left out"`
	Configuration string    `query:"configuration" maxLength:"253" doc:"With service: the backups metric counts only the backup runs of this one data box (a configuration of the service), as its data box page lists them; every other metric ignores it"`
	Services      string    `query:"services" maxLength:"16384" doc:"Only the records of these services, comma-separated exact names: a team, domain or cluster page counts the records of its own services; coverage records name no service and are left out"`
	Envs          string    `query:"environments" maxLength:"4096" doc:"Only the records that count under one of these environments, comma-separated: a lead-time group's environments (leadTimeGroups), so the drill counts the very promotions the group's figure pools; with environment, both apply"`
	Group         string    `query:"group" maxLength:"64" doc:"Only the records that count under the environments of this lead-time group (a leadTimeGroups key: chain-end, depth-<n> or all), resolved over the same records and Stages get-stats reads, so a page's Metrics section and the Metrics page count one environment set; chain-end falls back to every environment when none is a chain end, as Metrics' lead time does. Ignored with environment or environments"`
	Offset        int       `query:"offset" minimum:"0" default:"0" doc:"First record to return"`
	Limit         int       `query:"limit" minimum:"1" maximum:"100" default:"25" doc:"Records to return"`
	Since         time.Time `query:"since" doc:"Only the records at or after this time, UTC: a bucket's since, so a bar lists exactly its records"`
	Until         time.Time `query:"until" doc:"Only the records before this time, UTC: a bucket's until"`
	Scope         string    `query:"scope" enum:"me,teams,fleet" doc:"Narrows the records to the services of the person looking (me), of their teams (teams) or keeps the whole fleet (fleet). A scope that cannot be resolved answers the fleet with a SCOPE_UNRESOLVED limitation"`
	Teams         string    `query:"teams" doc:"With scope=teams: comma-separated canonical owner keys the reader chose; never reported as membership"`
	Domain        string    `query:"domain" maxLength:"253" doc:"Only the records of the services of this business domain, the services the domain's metric facts count (pacto fleet facts --domain): a domain page's Metrics drill; with services or service, a record must match both"`
	Cluster       string    `query:"cluster" maxLength:"253" doc:"Only the records of the services observed running on this cluster (its id), the services the cluster's metric facts count: a cluster page's Metrics drill; with services or service, a record must match both"`
}

// StatsBucket is the numbers of one day or week of the window.
type StatsBucket struct {
	Since    time.Time           `json:"since" doc:"Start of the bucket, inclusive, UTC"`
	Until    time.Time           `json:"until" doc:"End of the bucket, exclusive, UTC"`
	Partial  bool                `json:"partial,omitempty" doc:"True when the bucket is shorter than the others: only the first one can be"`
	Days     int                 `json:"days" doc:"Days the bucket spans"`
	Metrics  *stats.Metrics      `json:"metrics,omitempty" doc:"Numbers of the bucket's records; absent when it holds none, which is no records, never 0"`
	Coverage *runrecord.Coverage `json:"coverage,omitempty" doc:"The newest coverage record in the bucket; absent when it holds none"`
}

// StatsEnvironment is one environment's delivery numbers with its place in
// the promotion order.
type StatsEnvironment struct {
	stats.EnvironmentMetrics
	Upstream  []string `json:"upstream" doc:"Environments whose Stages feed a Stage here, as candidates.upstreamStage declares"`
	Cycle     bool     `json:"cycle,omitempty" doc:"A Stage here is on a cycle of upstream links, so the environment is placed by name"`
	Unordered bool     `json:"unordered,omitempty" doc:"Different services order this environment both ways, so it is placed by name"`
	Depth     *int     `json:"depth,omitempty" doc:"Promotion depth from the Stages' upstream links, never from a name: 0 when nothing feeds the environment, else one more than the deepest environment that feeds it; absent when it has no readable Stage, is on, or below, a cycle or unordered environment, or a Stage here or upstream names an upstream Stage you cannot read"`
	ChainEnd  bool     `json:"chainEnd,omitempty" doc:"True when the environment has a depth, is fed by another environment and feeds none: the end of its promotion chain"`
	Parents   []string `json:"parents,omitempty" doc:"The environments that feed this one directly, of those in upstream; absent without a depth"`
}

// StatsLeadTimeGroup is the lead time pooled over a set of environments:
// one percentile over all their promotions, never a percentile of
// percentiles.
type StatsLeadTimeGroup struct {
	Key          string           `json:"key" doc:"chain-end: every chain-end environment; depth-<n>: every environment at that depth; all: every environment, given when none is a chain end"`
	Label        string           `json:"label" doc:"Group label: chain end, entry, hop 2, hop 3 and so on, or every environment"`
	Depth        *int             `json:"depth,omitempty" doc:"The depth of a depth-<n> group"`
	Environments int              `json:"environments" doc:"Environments in the group"`
	LeadTime     stats.LeadTime   `json:"leadTime" doc:"Lead time over the window; joined counts the promotions behind it"`
	Buckets      []stats.LeadTime `json:"buckets" doc:"Lead time per bucket, aligned with buckets; unknown when a bucket has no joined promotion, never 0"`
}

// StatsLink is a link to a dashboard page.
type StatsLink struct {
	Label string `json:"label" doc:"What the link names"`
	Href  string `json:"href" doc:"The dashboard route, without the leading #"`
}

// StatsServiceRow is one service's numbers.
type StatsServiceRow struct {
	Label   string        `json:"label" doc:"Service name, as the run records name it"`
	Href    string        `json:"href,omitempty" doc:"The service page; absent when the name resolves to no single service"`
	Note    string        `json:"note,omitempty" doc:"Why there is no link"`
	Metrics stats.Metrics `json:"metrics" doc:"Numbers of the service's records"`
}

// StatsAnswer is the stats envelope with its buckets, ordered environments,
// service rows and current coverage.
type StatsAnswer struct {
	stats.Stats
	Buckets          []StatsBucket        `json:"buckets" doc:"The window per day (7d) or week (30d, 90d), oldest first, aligned back from now"`
	EnvironmentOrder string               `json:"environmentOrder" enum:"stages,name" doc:"stages: environments follow the Stages' upstream links; name: no Stage graph to order by"`
	Environments     []StatsEnvironment   `json:"environments" doc:"Delivery numbers per environment, in environmentOrder"`
	Services         []StatsServiceRow    `json:"services" doc:"One page of per-service numbers"`
	ServicesTotal    int                  `json:"servicesTotal" doc:"Service rows across every page"`
	CoverageNow      *runrecord.Coverage  `json:"coverageNow,omitempty" doc:"Coverage of the caller's current fleet snapshot; absent without a fleet"`
	EnvironmentsBy   StatsEnvironmentsBy  `json:"environmentsBy" doc:"Delivery numbers per environment of each owner and each domain, counting only that group's services"`
	LeadTimeGroups   []StatsLeadTimeGroup `json:"leadTimeGroups" doc:"Lead time pooled over the chain-end environments and over each depth, or over every environment when none is a chain end; empty without environments"`
	Delivery         StatsDelivery        `json:"delivery" doc:"The promotions, change failures and lead time of the window over the chain-end group's environments, as GET /api/stats/records counts them with group=chain-end"`
	Scope            *fleet.ViewScope     `json:"scope,omitempty" doc:"The scope the numbers cover, when one was asked"`
}

// StatsDelivery is the delivery figures of one environment set: the ones
// deliveryOver counts for get-stats and a records read alike (R11-02, RC13).
type StatsDelivery struct {
	Environments   []string       `json:"environments" doc:"The environments the figures count; empty is every environment"`
	Promotions     int            `json:"promotions" doc:"First promotions in the window over the environments"`
	ChangeFailures int            `json:"changeFailures" doc:"Change failures over the same environments, services and window"`
	RatePercent    *int           `json:"ratePercent,omitempty" doc:"changeFailures of promotions, a rounded percent; absent when promotions is 0"`
	LeadTime       stats.LeadTime `json:"leadTime" doc:"The lead time of those promotions, one percentile over them"`
}

// StatsEnvironmentGroup is one owner's or domain's delivery numbers per
// environment.
type StatsEnvironmentGroup struct {
	Key          string                     `json:"key" doc:"Group key: the owner or domain, or (unknown) for a service the fleet snapshot does not place, (unowned) for no owner and (none) for no domain"`
	Label        string                     `json:"label" doc:"Group label"`
	Environments []stats.EnvironmentMetrics `json:"environments" doc:"Delivery numbers per environment of the group's services, alphabetical; empty when they have no operation record"`
}

// StatsEnvironmentsBy is the window's delivery numbers per environment,
// grouped by owner and by domain as pacto stats --by owner|domain groups them.
type StatsEnvironmentsBy struct {
	Owner       []StatsEnvironmentGroup `json:"owner" doc:"One group per owner, alphabetical, the groups no owner names last; past 25 owners, the 25 with the most operations"`
	OwnerTotal  int                     `json:"ownerTotal" doc:"Owner groups in the window; more than owner holds when owner keeps only the busiest"`
	Domain      []StatsEnvironmentGroup `json:"domain" doc:"One group per domain, alphabetical, the groups no domain names last; past 25 domains, the 25 with the most operations"`
	DomainTotal int                     `json:"domainTotal" doc:"Domain groups in the window; more than domain holds when domain keeps only the busiest"`
	Attribution *stats.Attribution      `json:"attribution,omitempty" doc:"Where owner and domain came from; absent without a fleet snapshot"`
}

type statsOutput struct {
	Body StatsAnswer
}

// StatsStage is the Stage an operation record ran on.
type StatsStage struct {
	Namespace   string `json:"namespace" doc:"Stage namespace"`
	Name        string `json:"name" doc:"Stage name"`
	Environment string `json:"environment,omitempty" doc:"The environment the Stage delivers to"`
}

// StatsRecordRow is one record behind a number, with its links.
type StatsRecordRow struct {
	Record      runrecord.Record `json:"record" doc:"The run record"`
	Service     *StatsLink       `json:"service,omitempty" doc:"The service page; absent when the snapshot cannot resolve it"`
	OldRevision *StatsLink       `json:"oldRevision,omitempty" doc:"The old revision page, when the snapshot holds it"`
	NewRevision *StatsLink       `json:"newRevision,omitempty" doc:"The new revision page, when the snapshot holds it"`
	Change      *StatsLink       `json:"change,omitempty" doc:"Change analysis of a gated change"`
	Stage       *StatsStage      `json:"stage,omitempty" doc:"The Stage of an operation record"`
	Note        string           `json:"note,omitempty" doc:"Why a link is missing"`
	// LeadSeconds is, behind leadTime, this promotion's own lead time (R7-03)
	LeadSeconds *int64 `json:"leadSeconds,omitempty" doc:"Behind leadTime: this promotion's own lead time in seconds, from its publish record; absent on the publish record itself"`
}

// StatsRecordsAnswer is the records behind one number, with the envelope of
// the answer they come from.
type StatsRecordsAnswer struct {
	AsOf         time.Time          `json:"asOf" doc:"Time the answer was computed, UTC"`
	Window       stats.Window       `json:"window" doc:"Time range the answer covers"`
	Registry     string             `json:"registry,omitempty" doc:"Stats repository read"`
	Provenance   string             `json:"provenance" doc:"Always unsigned statistics: run records are never evidence"`
	RecordsRead  int                `json:"recordsRead" doc:"Records read from the repository"`
	Skipped      stats.Skipped      `json:"skipped" doc:"Records that could not be counted"`
	Truncated    string             `json:"truncated" doc:"The bound that cut the read; empty when the read is whole"`
	Hidden       stats.Hidden       `json:"hidden" doc:"Whether records outside the caller's view exist"`
	Completeness fleet.Completeness `json:"completeness" enum:"complete,partial,empty" doc:"How complete the numbers these records make are"`
	Limitations  []fleet.Limitation `json:"limitations" doc:"Why the answer is incomplete"`
	Total        int                `json:"total" doc:"Records behind the number across every page"`
	Items        []StatsRecordRow   `json:"items" doc:"One page of records, newest first"`
	Scope        *fleet.ViewScope   `json:"scope,omitempty" doc:"The scope the records cover, when one was asked"`
	// LeadTime is, behind leadTime, the figure these very records make: the
	// percentiles of the promotions listed, never the record count (R7-03)
	LeadTime *stats.LeadTime `json:"leadTime,omitempty" doc:"Behind leadTime: the lead time of the promotions these records list (its joined count is the promotions, never the records)"`
	// Environments and Of make a figure name its environment set and its
	// denominator (R11-02, RC13): every surface reads them, none derives them
	Environments []string `json:"environments,omitempty" doc:"With group: the environments the group resolved to, the ones the figure names"`
	Of           *int     `json:"of,omitempty" doc:"Behind changeFailures: the promotions the change failures are a share of, over the same environments, services and window"`
	RatePercent  *int     `json:"ratePercent,omitempty" doc:"Behind changeFailures: total of of, as a rounded percent; absent when of is 0 (no promotion, never 0%)"`
}

type statsRecordsOutput struct {
	Body StatsRecordsAnswer
}

// statsRead is one request's read: the records, the caller's scope and
// fleet view, and the window.
type statsRead struct {
	set    stats.RecordSet
	scope  stats.Scope
	view   *fleet.Query
	window stats.Window
	now    time.Time
	// vs and scopeLim are the Showing filter's scope and, when it could
	// not be resolved, why the answer covers the fleet.
	vs       *fleet.ViewScope
	scopeLim *fleet.Limitation
	// prep shares the visibility pass and history index across the
	// answer's window and per-week buckets.
	prep *stats.Prepared
}

// statsMonth is the window of the calendar month to date.
const statsMonth = "month"

func (s *Server) readStats(ctx context.Context, window string, sc statsScopeInput) (*statsRead, error) {
	now := s.now().UTC()
	if window == statsMonth { // the calendar month to date (unified audit round 1, U14): from its first day, UTC
		// ponytail: at the very first instant of a month the window is empty and answers 422 for that instant
		window = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	w, err := stats.ParseWindow(window, "", now)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	restricted := s.statsRestricted(ctx)
	r := &statsRead{window: w, now: now}
	if r.scope, r.view, err = s.statsScope(ctx, restricted); err != nil {
		return nil, err
	}
	// A restricted viewer reads only the anchors of the services in their
	// view, as pacto stats does, so hidden records never use the bounds or
	// fail the read; with none in view there is nothing to read.
	switch {
	case !restricted:
		r.set, err = s.opts.Stats(ctx, nil)
	case len(r.scope.Names) > 0:
		r.set, err = s.opts.Stats(ctx, r.scope.Names)
	}
	if err != nil {
		msg := "reading run records from " + s.opts.StatsRegistry + " failed"
		if restricted {
			return nil, huma.Error503ServiceUnavailable(msg)
		}
		return nil, huma.Error503ServiceUnavailable(msg, err)
	}
	if s.opts.View != nil && s.opts.OperationAccess != nil {
		access, err := s.opts.OperationAccess(ctx, stats.OperationNamespaces(r.set))
		if err != nil {
			return nil, Refuse(http.StatusServiceUnavailable, refusal.PermissionCheckFailed, "checking your Kubernetes permissions failed: "+refusal.Cause(ctx, err))
		}
		r.scope.OperationVisible, r.scope.Clusters = access.Visible, access.Clusters
	}
	if err := s.narrowStats(ctx, r, sc); err != nil {
		return nil, err
	}
	r.prep = stats.Prepare(r.set, r.scope, r.now)
	return r, nil
}

// scopeServices is the names of the services of a domain or on a cluster:
// the rows of the services fact in that scope, the population its metric
// facts count. With no fleet read no service is in it.
func scopeServices(q *fleet.Query, domain, cluster string) map[string]bool {
	in := map[string]bool{}
	if q == nil {
		return in
	}
	// ponytail: services takes a domain and a cluster and its population read validates neither, so it cannot refuse them
	f, _ := facts.Compute(facts.Input{Q: q}, "services", facts.Scope{Domain: domain, Cluster: cluster})
	snap := q.SnapshotForSerialization()
	for _, k := range f.Rows {
		if sv := snap.Services[fleet.ServiceKey(k)]; sv != nil {
			in[sv.Name] = true
		}
	}
	return in
}

// narrowStats narrows the records read to the page's scope (its audience)
// and services, joining the backup runs of those services' data boxes.
func (s *Server) narrowStats(ctx context.Context, r *statsRead, sc statsScopeInput) error {
	if sc.Scope != "" && r.view != nil {
		aud, vs, lim, err := s.scopeOf(ctx, r.view, sc.Scope, sc.Teams)
		if err != nil {
			return err
		}
		r.vs, r.scopeLim = vs, lim
		if aud != nil {
			r.set = narrowRecords(r.set, r.view, r.view.AudienceHas(aud))
		}
	}
	if sc.Domain != "" || sc.Cluster != "" {
		in := scopeServices(r.view, sc.Domain, sc.Cluster)
		r.set.Entries = slices.DeleteFunc(slices.Clone(r.set.Entries), func(e stats.Entry) bool { return !in[e.Record.Service] })
	}
	if len(sc.Services) > 0 {
		keep := make(map[string]bool, len(sc.Services))
		for _, n := range sc.Services {
			keep[n] = true
		}
		r.set.Entries = slices.DeleteFunc(slices.Clone(r.set.Entries), func(e stats.Entry) bool { return !keep[e.Record.Service] })
		if sc.Configuration != "" {
			// one box's backups are the runs its Backups section lists, Back up now's among them: the records name no box
			r.set.Entries = slices.DeleteFunc(r.set.Entries, func(e stats.Entry) bool { return e.Record.Type == "backup" })
		}
		if r.view != nil {
			r.set.Entries = append(r.set.Entries[:len(r.set.Entries):len(r.set.Entries)], s.backupsFor(ctx, r.view, sc.Configuration)(sc.Services, r.set.Entries)...)
		}
	}
	return nil
}

// backupsFor is the one reader of the backup runs a metric's records join
// (joinBackupRuns), over q's services and, when named, one configuration:
// GET /api/stats' records (narrowStats) and the facts' Live.Backups
// (factsLive, fact metric.backups) both read it.
func (s *Server) backupsFor(ctx context.Context, q *fleet.Query, configuration string) func(services []string, have []stats.Entry) []stats.Entry {
	return func(services []string, have []stats.Entry) []stats.Entry {
		return s.joinBackupRuns(ctx, q, services, configuration, have)
	}
}

// joinBackupRuns is R9-02 (RC13, fact metric.backups): the backup runs of
// services' data boxes, the very runs each data page lists (fleet.Query
// Backups, read as the caller), as backup operation records, so the Metrics
// figure of a service or a data box counts what its Backups section shows
// ("0 backups" sat above 3 runs). A run a Back up now operation already
// recorded (same service, finished within two minutes) counts once. A box
// whose runs cannot be read adds nothing: its figure stays the records'.
// ponytail: one Backups read per configuration of each named service; the
// page names its own services (a handful), never the fleet.
func (s *Server) joinBackupRuns(ctx context.Context, q *fleet.Query, services []string, configuration string, have []stats.Entry) []stats.Entry {
	var out []stats.Entry
	snap := q.SnapshotForSerialization()
	named := make(map[string]bool, len(services))
	for _, n := range services {
		named[n] = true
	}
	for _, sv := range snap.Services {
		if !named[sv.Name] || sv.Template {
			continue
		}
		rev := fleet.NewestRevision(snap, sv, nil)
		if rev == nil || rev.Contract == nil {
			continue
		}
		for _, c := range rev.Contract.Configurations {
			if configuration != "" && c.Name != configuration {
				continue
			}
			// R14-04 (RC13): every environment the box has a Stage in, as its page reads each one (a Back up now in dev
			// counted nothing while the read named only the environment the service runs in)
			// one run listed in two environments' namespaces (a Back up now on a Stage whose namespace is not the box's) counts once
			seen := map[string]bool{}
			for _, env := range s.stageEnvironments(ctx, sv.Name) {
				v, err := q.Backups(ctx, fleet.BackupsQuery{Service: sv.Name, Configuration: c.Name, Environment: env, StageNamespace: s.stageNamespace(ctx, sv.Name, env)}, s.backupReader, s.now())
				if err != nil || v == nil {
					continue
				}
				for _, e := range backupRunEntries(v, sv.Name, have) {
					if name := e.Record.ID[strings.LastIndex(e.Record.ID, "/")+1:]; !seen[name] {
						seen[name] = true
						out = append(out, e)
					}
				}
			}
		}
	}
	return out
}

// stageEnvironments is the environments service has a Stage in, in the
// caller's scope, sorted; [""] (the one it runs in) when Pacto reads none.
func (s *Server) stageEnvironments(ctx context.Context, service string) []string {
	envs := []string{}
	if api, err := s.deliveryFor(ctx); err == nil {
		if stages, _, _, err := s.lists(ctx, api, true); err == nil {
			for _, st := range stages {
				if st.Spec.Service.Name == service && st.Spec.Environment != "" && s.inScope(st.Metadata.Namespace) == nil {
					envs = append(envs, st.Spec.Environment)
				}
			}
		}
	}
	if len(envs) == 0 {
		return []string{""}
	}
	slices.Sort(envs)
	return slices.Compact(envs)
}

// backupRunEntries is one Backups view's runs as backup operation records of service, a run with no readable time or
// one a Back up now operation already recorded left out (joinBackupRuns).
func backupRunEntries(v *fleet.BackupsView, service string, have []stats.Entry) []stats.Entry {
	var out []stats.Entry
	for _, run := range v.Runs {
		at, err := time.Parse(time.RFC3339, run.At)
		if err != nil || recordedBackup(have, service, at) {
			continue
		}
		outcome := string(delivery.Failed)
		if run.Status == "succeeded" {
			outcome = string(delivery.Succeeded)
		}
		out = append(out, stats.Entry{Record: runrecord.Record{Version: runrecord.Version, ID: "backup-run/" + v.Namespace + "/" + run.Name,
			Kind: runrecord.KindOperation, Type: "backup", Service: service, Environment: v.Environment, Outcome: outcome,
			RecordedAt: at.UTC(), FinishedAt: at.UTC().Format(time.RFC3339), Reason: run.Reason,
			Stage: &runrecord.StageRef{Namespace: v.Namespace, Name: v.Environment}}})
	}
	return out
}

// recordedBackup says whether a backup operation record of service finished
// within two minutes of at.
func recordedBackup(have []stats.Entry, service string, at time.Time) bool {
	return slices.ContainsFunc(have, func(e stats.Entry) bool {
		t, err := time.Parse(time.RFC3339, e.Record.FinishedAt)
		return err == nil && e.Record.Service == service && e.Record.Type == "backup" && t.Sub(at).Abs() <= 2*time.Minute
	})
}

// narrowRecords keeps the records of the services view holds that keep
// keeps, and every record that names no service. A record left out by the
// filter is the reader's choice, so it never counts as hidden.
func narrowRecords(set stats.RecordSet, view *fleet.Query, keep func(fleet.ServiceKey) bool) stats.RecordSet {
	names := map[string]bool{}
	for k, sv := range view.SnapshotForSerialization().Services {
		if keep(k) {
			names[sv.Name] = true
		}
	}
	out := set
	out.Entries = nil
	for _, e := range set.Entries {
		if e.Record.Service == "" || names[e.Record.Service] {
			out.Entries = append(out.Entries, e)
		}
	}
	return out
}

// withScope records the Showing filter's scope on an answer's limitations.
func (r *statsRead) withScope(lims []fleet.Limitation) []fleet.Limitation {
	if r.scopeLim != nil {
		return append(slices.Clip(lims), *r.scopeLim)
	}
	return lims
}

// statsScope is what the caller may count (Decision 3): an identified local
// or identity-less host sees every record; a signed-in viewer sees the
// services of their fleet view and, once readStats asks, the operation
// records of the namespaces they may list operations in; an open host sees
// its fleet's services and no operation record.
func (s *Server) statsScope(ctx context.Context, restricted bool) (stats.Scope, *fleet.Query, error) {
	var full, view *fleet.Query
	if s.opts.Fleet != nil {
		var err error
		if full, err = s.opts.Fleet(ctx); err == nil {
			view, err = s.view(ctx, full)
		}
		if err != nil {
			return stats.Scope{}, nil, huma.Error503ServiceUnavailable("fleet snapshot unavailable", err)
		}
	}
	if !restricted {
		sc := stats.Scope{}
		if full != nil {
			sc.Place, sc.Snapshot = stats.FleetPlacement(full, nil), statsAttribution(full)
		}
		return sc, view, nil
	}
	sc := stats.Scope{Restricted: true}
	if full != nil {
		narrowed := view
		if s.opts.View == nil {
			narrowed = nil
		}
		sc.Place, sc.Names, sc.Snapshot = stats.FleetPlacement(full, narrowed), stats.VisibleNames(view), statsAttribution(full)
	}
	return sc, view, nil
}

// statsAttribution is the fleet snapshot owner and domain are placed from,
// as pacto stats and pacto_stats name it.
func statsAttribution(q *fleet.Query) *stats.Attribution {
	// once per snapshot, never once per read (R16-12): the product meta it reads copies every source and cluster of
	// the fleet, and Metrics asks a figure per bucket; the answer only reads it
	return q.Memo("dashboard.statsAttribution", func() any {
		m := q.ProductMeta()
		return &stats.Attribution{AsOf: m.AsOf, SnapshotID: m.SnapshotID, Partial: m.Completeness != fleet.CompletenessComplete}
	}).(*stats.Attribution)
}

// environmentsBy is the window's environments per owner and per domain from
// the same records and scope as the answer (Decision 2), with the
// limitation a partial snapshot adds.
func environmentsBy(r *statsRead) (StatsEnvironmentsBy, *fleet.Limitation) {
	out := StatsEnvironmentsBy{}
	var partial *fleet.Limitation
	for _, by := range []string{"owner", "domain"} {
		st := r.prep.Aggregate(stats.Query{Window: r.window, By: by})
		groups := []StatsEnvironmentGroup{}
		for _, g := range st.Groups {
			envs := g.Metrics.Environments
			if envs == nil {
				envs = []stats.EnvironmentMetrics{}
			}
			groups = append(groups, StatsEnvironmentGroup{Key: g.Key, Label: g.Label, Environments: envs})
		}
		if by == "owner" {
			out.Owner, out.OwnerTotal = busiest(groups), len(groups)
			continue
		}
		out.Domain, out.DomainTotal, out.Attribution = busiest(groups), len(groups), st.Attribution
		if i := slices.IndexFunc(st.Limitations, func(l fleet.Limitation) bool { return l.Code == stats.LimitationAttributionPartial }); i >= 0 {
			partial = &st.Limitations[i]
		}
	}
	return out, partial
}

// busiest keeps the statsPage groups with the most operations, in their
// order: a fleet of hundreds of owners answers a page, never every owner.
func busiest(groups []StatsEnvironmentGroup) []StatsEnvironmentGroup {
	if len(groups) <= statsPage {
		return groups
	}
	ops := func(g StatsEnvironmentGroup) int {
		n := 0
		for _, e := range g.Environments {
			n += e.Operations
		}
		return n
	}
	rank := slices.Clone(groups)
	slices.SortStableFunc(rank, func(a, b StatsEnvironmentGroup) int { return cmp.Compare(ops(b), ops(a)) })
	keep := map[string]bool{}
	for _, g := range rank[:statsPage] {
		keep[g.Key] = true
	}
	return slices.DeleteFunc(groups, func(g StatsEnvironmentGroup) bool { return !keep[g.Key] })
}

func (s *Server) getStats(ctx context.Context, in *statsInput) (*statsOutput, error) {
	r, err := s.readStats(ctx, in.Window, statsScopeInput{Scope: in.Scope, Teams: in.Teams})
	if err != nil {
		return nil, err
	}
	r.window = narrowWindow(r.window, in.Since, in.Until)
	if in.Service != "" { // Metrics of one service (unified audit round 1, U14)
		r.set.Entries = slices.DeleteFunc(slices.Clone(r.set.Entries), func(e stats.Entry) bool { return e.Record.Service != in.Service })
		// R5-09 (RC13): every figure of the answer (totals, buckets, lead time groups) is the service's own: the shared
		// preparation held the whole fleet, so a service page's lead time read the fleet's 3.7 h over 0 records
		r.prep = stats.Prepare(r.set, r.scope, r.now)
	}
	q := stats.Query{Window: r.window, By: "service"}
	st := r.prep.Aggregate(q)
	st.Registry = s.opts.StatsRegistry
	out := &statsOutput{}
	links := newStatsLinks(r.view)
	groups, gp := pageWithin(st.Groups, in.ServicesOffset, in.ServicesLimit, statsPage, maxStatsPage)
	out.Body.ServicesTotal = gp.Total
	out.Body.Services = []StatsServiceRow{}
	for _, g := range groups {
		row := StatsServiceRow{Label: g.Label, Metrics: g.Metrics}
		row.Href, row.Note = links.service(g.Key)
		out.Body.Services = append(out.Body.Services, row)
	}
	st.By, st.Groups = "", nil
	out.Body.Buckets = []StatsBucket{}
	for _, b := range statsBuckets(r.window) {
		bs := r.prep.Aggregate(stats.Query{Window: stats.Window{Since: b.Since, Until: b.Until}})
		b.Metrics, b.Coverage = bs.Totals, bs.Coverage
		out.Body.Buckets = append(out.Body.Buckets, b)
	}
	var envs []stats.EnvironmentMetrics
	if st.Totals != nil {
		envs = st.Totals.Environments
	}
	var whys []string
	out.Body.Environments, out.Body.EnvironmentOrder, whys = s.orderEnvironments(ctx, envs)
	for _, why := range whys {
		st.Limitations = append(st.Limitations, fleet.Limitation{Code: LimitationEnvironmentOrderUnknown, Message: why})
	}
	out.Body.LeadTimeGroups = leadTimeGroups(r, out.Body.Environments, out.Body.Buckets)
	out.Body.Delivery = deliveryOver(r.prep, stats.Query{Window: r.window}, groupEnvironments(out.Body.Environments, "chain-end"), environmentNames(envs))
	if r.view != nil {
		c := stats.CoverageOf(r.view)
		out.Body.CoverageNow = &c
	}
	var partial *fleet.Limitation
	out.Body.EnvironmentsBy, partial = environmentsBy(r)
	// The attribution qualifies only numbers that exist: an empty answer stays
	// empty.
	if partial != nil && st.Completeness != fleet.CompletenessEmpty {
		st.Limitations, st.Completeness = append(st.Limitations, *partial), fleet.CompletenessPartial
	}
	st.Limitations = r.withScope(st.Limitations)
	out.Body.Stats, out.Body.Scope = *st, r.vs
	return out, nil
}

func (s *Server) getStatsRecords(ctx context.Context, in *statsRecordsInput) (*statsRecordsOutput, error) {
	// one service's (or a team's services') records read only their own, as getStats does (R5-09): never the fleet's
	// whole set per strip; their backup runs join them (R9-02)
	keep := slices.DeleteFunc(append([]string{in.Service}, strings.Split(in.Services, ",")...), func(n string) bool { return n == "" })
	r, err := s.readStats(ctx, in.Window, statsScopeInput{Scope: in.Scope, Teams: in.Teams, Services: keep, Configuration: in.Configuration, Domain: in.Domain, Cluster: in.Cluster})
	if err != nil {
		return nil, err
	}
	q := stats.Query{Window: narrowWindow(r.window, in.Since, in.Until)}
	st := r.prep.Aggregate(q)
	out := &statsRecordsOutput{}
	b := &out.Body
	envs := []string{in.Environment}
	switch {
	case in.Envs != "" && in.Environment == "":
		envs = slices.Compact(slices.Sorted(slices.Values(strings.Split(in.Envs, ","))))
	case in.Group != "" && in.Environment == "":
		whole := st
		if q.Window != r.window { // a bucket's drill keeps the window's group, the one its page names
			whole = r.prep.Aggregate(stats.Query{Window: r.window})
		}
		var em []stats.EnvironmentMetrics
		if whole.Totals != nil {
			em = whole.Totals.Environments
		}
		rows, _, _ := s.orderEnvironments(ctx, em)
		envs = groupEnvironments(rows, in.Group)
		b.Environments = slices.DeleteFunc(slices.Clone(envs), func(e string) bool { return e == "" })
	}
	// the read holds only the services asked (readStats narrows to them), so the records need no second filter
	recs, leads, err := recordsIn(r.prep, q, in.Metric, envs)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	var all []string
	if st.Totals != nil {
		all = environmentNames(st.Totals.Environments)
	}
	switch in.Metric {
	case "changeFailures": // the rate's denominator: the promotions of the very same filters, as deliveryOver counts them
		proms, _, _ := recordsIn(r.prep, q, "promotions", envs) // a known metric: recordsIn errs only on an unknown one
		of := len(proms)
		b.Of, b.RatePercent = &of, rateOf(len(recs), of)
	case "leadTime":
		lt := leadOver(r.prep, q, envs, all)
		b.LeadTime = &lt
	}
	b.AsOf, b.Window, b.Registry, b.Provenance = st.AsOf, st.Window, s.opts.StatsRegistry, st.Provenance
	b.RecordsRead, b.Skipped, b.Truncated, b.Hidden = st.RecordsRead, st.Skipped, st.Truncated, st.Hidden
	b.Completeness, b.Limitations, b.Scope = st.Completeness, r.withScope(st.Limitations), r.vs
	rows, rp := pageWithin(recs, in.Offset, in.Limit, statsPage, maxStatsPage)
	b.Total, b.Items = rp.Total, []StatsRecordRow{}
	links := newStatsLinks(r.view)
	for _, rec := range rows {
		row := links.row(rec)
		if l, ok := leads[rec.ID]; ok {
			row.LeadSeconds = &l
		}
		b.Items = append(b.Items, row)
	}
	return out, nil
}

// recordsIn is the one read of the records behind a metric over one or more
// environments ("" is every one), each record once, with the lead time of
// each promotion behind leadTime. R9-02 (RC13, fact metric.leadTime): behind
// lead time it lists the promotions only, each with its own lead time, so
// the records' total is the promotions the figure is taken over (a header
// read "264 records" over 172 promotions, its publishes counted besides),
// and a lead-time group's drill (environments) pools the very promotions the
// group's tile does.
func recordsIn(p *stats.Prepared, q stats.Query, metric string, envs []string) ([]runrecord.Record, map[string]int64, error) {
	var recs []runrecord.Record
	leads, seen := map[string]int64{}, map[string]bool{}
	for _, env := range envs {
		rs, err := p.Behind(q, metric, env)
		if err != nil {
			return nil, nil, err
		}
		if metric == "leadTime" {
			maps.Copy(leads, p.LeadSeconds(q, env))
		}
		for _, rec := range rs {
			if !seen[rec.ID] {
				seen[rec.ID] = true
				recs = append(recs, rec)
			}
		}
	}
	if metric == "leadTime" {
		recs = slices.DeleteFunc(recs, func(rec runrecord.Record) bool { _, ok := leads[rec.ID]; return !ok })
	} else {
		leads = nil
	}
	return recs, leads, nil
}

// environmentNames is the names of envs, in order.
func environmentNames(envs []stats.EnvironmentMetrics) []string {
	out := make([]string, 0, len(envs))
	for _, e := range envs {
		out = append(out, e.Environment)
	}
	return out
}

// narrowWindow is w cut to since and until, each when set; a cut never
// widens the window.
func narrowWindow(w stats.Window, since, until time.Time) stats.Window {
	if since.After(w.Since) {
		w.Since = since.UTC()
	}
	if !until.IsZero() && until.Before(w.Until) {
		w.Until = until.UTC()
	}
	if w.Until.Before(w.Since) {
		w.Until = w.Since // an inverted cut is an empty window, never a wider one
	}
	return w
}

// statsBuckets parts w into days for a 7-day window and weeks otherwise,
// aligned back from until so only the first bucket can be short.
func statsBuckets(w stats.Window) []StatsBucket {
	var out []StatsBucket
	full := 7 * day
	if w.Until.Sub(w.Since) <= 7*day {
		full = day
	}
	for _, b := range stats.Buckets(w) {
		span := b.Until.Sub(b.Since)
		out = append(out, StatsBucket{Since: b.Since, Until: b.Until, Partial: span < full, Days: int((span + day - 1) / day)})
	}
	return out
}

// orderEnvironments puts envs in the promotion order of the Stages the caller
// can read (SPEC 21); what that order does not hold follows by name, and whys
// say so, as does a partial read of the Stages.
func (s *Server) orderEnvironments(ctx context.Context, envs []stats.EnvironmentMetrics) (out []StatsEnvironment, mode string, whys []string) {
	out = []StatsEnvironment{}
	if len(envs) == 0 {
		return out, "stages", nil // nothing to order, so no Stage to read
	}
	g := s.stageOrder(ctx)
	order, upstream, cycle, unordered, why := g.order, g.upstream, g.cycle, g.unordered, g.why
	if g.partial {
		whys = append(whys, "some Stages could not be read, so promotion depth and the ends of promotion chains are of the Stages you can read")
	}
	rank := map[string]int{}
	for i, env := range order {
		rank[env] = i
	}
	held := 0
	for _, e := range envs {
		row := StatsEnvironment{EnvironmentMetrics: e, Upstream: []string{}, Cycle: cycle[e.Environment], Unordered: unordered[e.Environment]}
		if up := upstream[e.Environment]; up != nil {
			row.Upstream = up
		}
		if _, ok := rank[e.Environment]; ok {
			held++
		}
		out = append(out, row)
	}
	unplaced := maps.Clone(g.dangling)
	for _, m := range []map[string]bool{cycle, unordered} {
		maps.Copy(unplaced, m)
	}
	placeDepths(out, rank, upstream, unplaced)
	// envs arrive in name order, so a stable sort keeps it for those the
	// order does not hold, after those it does.
	slices.SortStableFunc(out, func(a, b StatsEnvironment) int {
		ra, oka := rank[a.Environment]
		rb, okb := rank[b.Environment]
		switch {
		case oka && okb:
			return ra - rb
		case oka:
			return -1
		case okb:
			return 1
		}
		return 0
	})
	switch {
	case why != "":
		return out, "name", append(whys, why)
	case held == 0:
		return out, "name", append(whys, "no Stage you can read delivers to these environments, so they are listed by name")
	case held < len(envs):
		return out, "stages", append(whys, "some environments have no Stage you can read, so they follow the others by name")
	}
	return out, "stages", whys
}

// placeDepths sets each row's depth, direct parents and chain end from the
// transitive upstream closure of the Stages the caller can read (Decision
// 4), never from a name. A depth needs a readable Stage, no place in
// unplaced (a cycle, an unordered link or an upstream Stage the caller cannot
// read) and a depth for everything upstream.
func placeDepths(rows []StatsEnvironment, rank map[string]int, upstream map[string][]string, unplaced map[string]bool) {
	depth, seen := map[string]*int{}, map[string]bool{}
	var depthOf func(string) *int
	depthOf = func(e string) *int {
		if seen[e] {
			return depth[e]
		}
		// The closure of an environment off every cycle never holds itself,
		// so the recursion ends.
		seen[e] = true
		if _, ok := rank[e]; !ok || unplaced[e] {
			return nil
		}
		d := 0
		for _, u := range upstream[e] {
			du := depthOf(u)
			if du == nil {
				return nil
			}
			d = max(d, *du+1)
		}
		depth[e] = &d
		return &d
	}
	fed, feeds := map[string]bool{}, map[string]map[string]bool{}
	for e, up := range upstream {
		feeds[e] = map[string]bool{}
		for _, u := range up {
			fed[u], feeds[e][u] = true, true
		}
	}
	for i := range rows {
		e := rows[i].Environment
		if rows[i].Depth = depthOf(e); rows[i].Depth == nil {
			continue
		}
		up := upstream[e]
		rows[i].ChainEnd = len(up) > 0 && !fed[e]
		for _, u := range up {
			// u feeds e directly when it feeds e through no other upstream.
			if !slices.ContainsFunc(up, func(v string) bool { return feeds[v][u] }) {
				rows[i].Parents = append(rows[i].Parents, u)
			}
		}
	}
}

// depthLabel names a depth by its place in the chain, never by a tier name.
func depthLabel(d int) string {
	if d == 0 {
		return "entry"
	}
	return fmt.Sprintf("hop %d", d+1)
}

// groupEnvironments is the environments of the lead-time group key over
// envs, the very set leadTimeGroups pools (deliveryMembers): chain-end falls
// back to every environment when none is a chain end (Metrics' lead time
// does the same). A group that holds no environment is every environment
// ([""]), so its figures count every record and name none (R11-02: an empty
// set read 0 promotions under "every environment").
func groupEnvironments(envs []StatsEnvironment, key string) []string {
	out, members := deliveryMembers(envs)
	if key == "chain-end" && members[key] == nil && len(out) > 0 {
		key = "all"
	}
	if len(members[key]) == 0 {
		return []string{""}
	}
	return members[key]
}

// deliveryMembers is leadTimeMembers over the environments a promotion
// reached: a data box's backup runs (joined for a services read, never for a
// scope read) name an environment but promote nothing, so a team's strip and
// Metrics Showing the team group one set (R11-02, RC13).
func deliveryMembers(envs []StatsEnvironment) ([]StatsLeadTimeGroup, map[string][]string) {
	return leadTimeMembers(slices.DeleteFunc(slices.Clone(envs), func(e StatsEnvironment) bool { return e.Failed.Of == 0 }))
}

// deliveryOver is the delivery figures of q over envs ([""] is every
// environment, whose lead time pools every one of all): the one count
// get-stats' delivery and a records read's figure and denominator make.
func deliveryOver(p *stats.Prepared, q stats.Query, envs, all []string) StatsDelivery {
	d := StatsDelivery{Environments: slices.DeleteFunc(slices.Clone(envs), func(e string) bool { return e == "" })}
	// two known metrics: recordsIn errs only on an unknown one
	proms, _, _ := recordsIn(p, q, "promotions", envs)
	fails, _, _ := recordsIn(p, q, "changeFailures", envs)
	d.Promotions, d.ChangeFailures, d.RatePercent = len(proms), len(fails), rateOf(len(fails), len(proms))
	d.LeadTime = leadOver(p, q, envs, all)
	return d
}

// leadOver is the lead time of q's promotions over envs ([""]: every one of
// all), one percentile over them: Prepared.LeadTimesIn, the very function
// leadTimeGroups pools the chart's groups and buckets with.
func leadOver(p *stats.Prepared, q stats.Query, envs, all []string) stats.LeadTime {
	if slices.Contains(envs, "") {
		envs = all
	}
	return p.LeadTimesIn(q, map[string][]string{"": envs})[""]
}

// rateOf is n of of as a rounded percent; nil when of is 0 (no promotion,
// never 0%).
func rateOf(n, of int) *int {
	if of == 0 {
		return nil
	}
	pct := int(math.Round(100 * float64(n) / float64(of)))
	return &pct
}

// leadTimeMembers is every lead-time group of envs, in answer order, with the
// environments each pools: the chain-end environments, each depth, and every
// environment when none is a chain end.
func leadTimeMembers(envs []StatsEnvironment) ([]StatsLeadTimeGroup, map[string][]string) {
	var ends, all []string
	byDepth := map[int][]string{}
	for _, e := range envs {
		all = append(all, e.Environment)
		if e.ChainEnd {
			ends = append(ends, e.Environment)
		}
		if e.Depth != nil {
			byDepth[*e.Depth] = append(byDepth[*e.Depth], e.Environment)
		}
	}
	out, members := []StatsLeadTimeGroup{}, map[string][]string{}
	add := func(key, label string, depth *int, names []string) {
		members[key] = names
		out = append(out, StatsLeadTimeGroup{Key: key, Label: label, Depth: depth, Environments: len(names), Buckets: []stats.LeadTime{}})
	}
	if len(ends) > 0 {
		add("chain-end", "chain end", nil, ends)
	}
	for _, d := range slices.Sorted(maps.Keys(byDepth)) {
		add(fmt.Sprintf("depth-%d", d), depthLabel(d), &d, byDepth[d])
	}
	if len(ends) == 0 && len(all) > 0 {
		add("all", "every environment", nil, all)
	}
	return out, members
}

// leadTimeGroups pools lead time over the groups of leadTimeMembers, with one
// LeadTimesIn pass for the window and one per bucket (Decision 3).
func leadTimeGroups(r *statsRead, envs []StatsEnvironment, buckets []StatsBucket) []StatsLeadTimeGroup {
	out, members := deliveryMembers(envs)
	if len(out) == 0 {
		return out
	}
	window := r.prep.LeadTimesIn(stats.Query{Window: r.window}, members)
	for i := range out {
		out[i].LeadTime = window[out[i].Key]
	}
	for _, b := range buckets {
		in := r.prep.LeadTimesIn(stats.Query{Window: stats.Window{Since: b.Since, Until: b.Until}}, members)
		for i := range out {
			out[i].Buckets = append(out[i].Buckets, in[out[i].Key])
		}
	}
	return out
}

// stageGraph is the promotion order of the Stages the caller can read, or
// why there is none. dangling holds the environments of a readable Stage
// whose upstreamStage is not among them: something feeds it that the caller
// cannot see. partial says some namespace's Stages could not be read.
type stageGraph struct {
	order                      []string
	upstream                   map[string][]string
	cycle, unordered, dangling map[string]bool
	partial                    bool
	why                        string
}

// stageOrder reads the stageGraph. A delivery read failure never fails the
// answer.
func (s *Server) stageOrder(ctx context.Context) stageGraph {
	if s.opts.Delivery == nil || s.authSummary(ctx).Mode == "open" {
		return stageGraph{why: "this dashboard reads no delivery Stages, so environments are listed by name"}
	}
	api, err := s.deliveryFor(ctx)
	var stages []delivery.StageObject
	var l Listing
	if err == nil {
		stages, _, l, err = s.lists(ctx, api, false)
	}
	if err != nil {
		return stageGraph{why: "the Stages could not be read, so environments are listed by name"}
	}
	g := stageGraph{dangling: map[string]bool{}, partial: l.Completeness != "complete"}
	g.order, g.upstream, g.cycle, g.unordered = delivery.PromotionOrder(stages)
	read := map[string]bool{}
	for _, st := range stages {
		read[st.Metadata.Namespace+"/"+st.Metadata.Name] = true
	}
	for _, st := range stages {
		if u := st.Spec.Candidates.UpstreamStage; u != nil && !read[cmp.Or(u.Namespace, st.Metadata.Namespace)+"/"+u.Name] {
			g.dangling[st.Spec.Environment] = true
		}
	}
	return g
}

// statsLinks resolves the names run records carry to dashboard links, from
// indexes built once per request over the caller's view (Decision 8).
type statsLinks struct {
	keys      map[string][]fleet.ServiceKey
	known     map[fleet.ServiceKey]bool
	revisions map[fleet.ServiceKey]map[string]fleet.RevisionKey
}

func newStatsLinks(view *fleet.Query) statsLinks {
	l := statsLinks{keys: map[string][]fleet.ServiceKey{}, known: map[fleet.ServiceKey]bool{}, revisions: map[fleet.ServiceKey]map[string]fleet.RevisionKey{}}
	if view == nil {
		return l
	}
	snap := view.SnapshotForSerialization()
	for key, svc := range snap.Services {
		if svc.Inferred() {
			continue // no run record names an inferred service
		}
		l.keys[svc.Name] = append(l.keys[svc.Name], key)
		l.known[key] = true
	}
	for key, rev := range snap.Revisions {
		if l.revisions[rev.ServiceKey] == nil {
			l.revisions[rev.ServiceKey] = map[string]fleet.RevisionKey{}
		}
		l.revisions[rev.ServiceKey][rev.Digest] = key
	}
	return l
}

// resolve is the one service a name, or a domain-qualified key, names.
func (l statsLinks) resolve(name string) (fleet.ServiceKey, string) {
	switch keys := l.keys[name]; {
	case len(keys) == 1:
		return keys[0], ""
	case len(keys) > 1:
		return "", noteAmbiguous
	case l.known[fleet.ServiceKey(name)]:
		return fleet.ServiceKey(name), ""
	}
	return "", noteNotInSnapshot
}

// service is the service page of name, or the note that says why not.
func (l statsLinks) service(name string) (href, note string) {
	key, note := l.resolve(name)
	if key == "" {
		return "", note
	}
	return productview.Entity(fleet.KindService, string(key)), ""
}

func (l statsLinks) revision(key fleet.ServiceKey, digest string) *StatsLink {
	rk, ok := l.revisions[key][digest]
	if digest == "" || !ok {
		return nil
	}
	return &StatsLink{Label: digest, Href: productview.Entity(fleet.KindRevision, string(rk))}
}

// row is a record with every link the caller's view resolves.
func (l statsLinks) row(r runrecord.Record) StatsRecordRow {
	row := StatsRecordRow{Record: r}
	name := r.Service
	if r.Kind == runrecord.KindOperation && r.ServiceDomain != "" {
		name = string(fleet.NewServiceKeyDomain(r.ServiceDomain, r.Service))
	}
	if st := r.Stage; st != nil {
		row.Stage = &StatsStage{Namespace: st.Namespace, Name: st.Name, Environment: r.Environment}
	}
	if r.Kind == runrecord.KindCoverage {
		return row
	}
	key, note := l.resolve(name)
	if key == "" {
		row.Note = note
		return row
	}
	row.Service = &StatsLink{Label: r.Service, Href: productview.Entity(fleet.KindService, string(key))}
	if r.Kind != runrecord.KindDiff && r.Kind != runrecord.KindImpact {
		return row
	}
	row.OldRevision, row.NewRevision = l.revision(key, r.OldRevision), l.revision(key, r.NewRevision)
	if (r.NewRevision != "" && row.NewRevision == nil) || (r.OldRevision != "" && row.OldRevision == nil) {
		row.Note = noteNotInSnapshot
	}
	if r.Gate != nil {
		var oldKey, newKey fleet.RevisionKey
		if row.OldRevision != nil {
			oldKey = l.revisions[key][r.OldRevision]
		}
		if row.NewRevision != nil {
			newKey = l.revisions[key][r.NewRevision]
		}
		row.Change = &StatsLink{Label: "change analysis", Href: productview.Changes(key, oldKey, newKey)}
	}
	return row
}
