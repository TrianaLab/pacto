package facts

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// The page figures (convergence round 2, frontend-data items 14 to 17, RC12):
// every count a contract, target, service, history or advisory page heads
// with, over the one detail the page renders (fleet.Query.EntityDetail,
// History, Affected), so no client file counts the rows it draws. Each key is
// one function; object names the one entity (a revision key, a target key, a
// service name, an advisory id).

func init() {
	pageFigsContract()
	pageFigsTargetService()
	pageFigsAdvisory()
	pageFigsOffering()
}

// pageObj is the one scope a page figure takes: the entity it heads.
var pageObj = []string{sObject}

// addPage defines one page figure key over the rows f lists.
func addPage(k, unit, many string, f func(*fleet.Query, Scope) ([]string, error)) {
	defs[k] = Def{Unit: unit, Many: many, Scopes: pageObj, rows: count(f)}
}

func pageFigsContract() {
	obj, add := pageObj, addPage
	// one contract revision (object: its revision key)
	for k, p := range contractParts {
		add("contract."+k, p.unit, p.many, revisionRows(p.rows))
	}
	// where each field of the revision comes from (fields), and those of one provenance
	for k, prov := range map[string]string{"fields": "", "fieldsDeclared": "declared", "fieldsAccepted": "accepted", "fieldsAttested": "attested", "fieldsInferred": "inferred"} {
		add("contract."+k, "field", "", contractFieldRows(prov))
	}
	// the breaks accepted on the bundle: unknown when no source read its acceptance records
	defs["contract.acceptedBreaks"] = Def{Unit: "break", Scopes: obj, rows: func(in Input, s Scope) ([]string, *float64, bool, error) {
		d, err := detailOf(in.Q, fleet.KindRevision, s.Object)
		if err != nil {
			return nil, nil, false, err
		}
		rows, known := acceptedBreaks(d.Revision)
		return rows, nil, known, nil
	}}
	// the lines of the revision's pacto.yaml, as its Source section pages them: unknown when Pacto holds no source text
	defs["contract.lines"] = Def{Unit: "line", Scopes: obj, rows: func(in Input, s Scope) ([]string, *float64, bool, error) {
		doc, err := in.Q.RevisionDocument(s.Object, fleet.SourcePath)
		if err != nil {
			return nil, nil, false, nil
		}
		lines := strings.Split(strings.TrimSuffix(doc.Document.Content, "\n"), "\n")
		for i, l := range lines {
			lines[i] = fmt.Sprintf("%d %s", i+1, l)
		}
		return lines, nil, true, nil
	}}
}

func pageFigsTargetService() {
	obj, add := pageObj, addPage
	// one running target (object: its target key)
	for k, p := range targetParts {
		add("target."+k, p.unit, p.many, targetRows(p.rows))
	}
	// one finding code's findings on the target (object: <target key>|<code>)
	defs["target.findingsCode"] = Def{Unit: "finding", Scopes: obj, rows: count(func(q *fleet.Query, s Scope) ([]string, error) {
		key, code, _ := strings.Cut(s.Object, "|")
		return targetRows(func(d *fleet.TargetDetailData) []string { return findingsOfCode(d, code) })(q, Scope{Object: key})
	})}
	// one service page (object: its name; targetsOn: <name>@<cluster>)
	for k, p := range serviceParts {
		add("service."+k, p.unit, p.many, serviceRows(p.rows))
	}
	add("service.targetsOn", "target", "", serviceTargetsOn)
	add("service.clusters", "cluster", "", serviceClusters)
	add("service.placements", "place", "", servicePlacements)
	// one service's revision history (object: its name; a group: <name>@<major.minor>)
	add("history.breaking", "breaking change", "", historyRows(historyClass(fleet.HistoryBreaking)))
	add("history.held", "held revision", "", historyRows(historyClass(fleet.HistoryHeld)))
	add("history.unknown", "revision", "", historyRows(historyClass(fleet.HistoryUnknown, fleet.HistoryPotential)))
	add("history.groupBreaking", "breaking change", "", historyGroupRows(fleet.HistoryBreaking))
	add("history.groupUnknown", "revision", "", historyGroupRows(fleet.HistoryUnknown, fleet.HistoryPotential))
	add("history.groupRevisions", "revision", "", historyGroupRows())
}

func pageFigsAdvisory() {
	obj, add := pageObj, addPage
	// one advisory (object: its id): the services it affects, one row each in the answer's order
	for k, keep := range cveParts {
		add("cve."+k, "service", "", cveRows(keep))
	}
	// the owners of the affected services, each once (whom Notify the owners reaches)
	defs["cve.owners"] = Def{Unit: "owner", Scopes: obj, rows: count(func(q *fleet.Query, s Scope) ([]string, error) {
		a, err := affected(q, s.Object)
		return ownersOf(a.Items), err
	})}
	// the services an advisory cannot be judged on for want of an SBOM, each once (AffectedSummary.MissingSBOM)
	defs["cve.missingSbom"] = Def{Unit: "service", Scopes: obj, rows: count(func(q *fleet.Query, s Scope) ([]string, error) {
		a, err := affected(q, s.Object)
		return noSBOMOf(a.Items), err
	})}
	defs["cve.production"] = Def{Unit: "service", Scopes: obj, rows: cveProduction}
	defs["cve.unknown"] = Def{Unit: "revision", Scopes: obj, rows: count(cveUnknown)}
	// the temporary environments (Delivery's Temporary): those expiring within a day and those expired
	defs["delivery.temporarySoon"] = Def{Unit: "temporary environment", Scopes: tempScopes, rows: count(temporaryWhere(func(e fleet.TemporaryEnvironment, now time.Time) bool {
		t, err := time.Parse(time.RFC3339, e.Expires)
		return !e.Expired && err == nil && t.Sub(now) <= 24*time.Hour
	}))}
	defs["delivery.temporaryExpired"] = Def{Unit: "temporary environment", Scopes: tempScopes, rows: count(temporaryWhere(func(e fleet.TemporaryEnvironment, _ time.Time) bool { return e.Expired }))}
	// one environment (object: its name): its Stages to look at (held, failed, frozen, paused or unknown)
	defs["environment.attention"] = Def{Unit: "Stage", Scopes: obj, rows: live(func(in Input, s Scope) ([]string, bool, error) {
		return stagesWhere(func(st Stage) bool { t, _ := targetTone(st.State, st.Verified); return t != "ok" })(in, Scope{Env: s.Object})
	})}
	liveKeys["environment.attention"] = true
	// one Stage's promotions the cluster still lists (object: <service>/<environment>, its first Stage there), and those refused
	defs["stage.promotions"] = Def{Unit: "change", Scopes: obj, rows: live(stagePromotions(false))}
	defs["stage.promotionsRefused"] = Def{Unit: "change", Scopes: obj, rows: live(stagePromotions(true))}
	liveKeys["stage.promotions"], liveKeys["stage.promotionsRefused"] = true, true
}

func pageFigsOffering() {
	obj, add := pageObj, addPage
	// one offering (object: its key): the environments its resources run in (a named environment reporting them available
	// or degraded), the rows that make that answer partial (no environment named, unknown, partial or hidden targets) and
	// the places Pacto cannot tie to an environment
	for k, keep := range offeringParts {
		unit := "environment"
		if k == "unplaced" {
			unit = "place"
		}
		add("offering."+k, unit, "", offeringAvail(keep))
	}
	// the business domains one team's services are in, most services first (object: its owner key, team:<name>): the
	// domain a new service of the team starts in is the first
	add("team.domains", "domain", "", func(q *fleet.Query, s Scope) ([]string, error) {
		svcs, err := inScope(q, Scope{Team: s.Object}, "")
		n, snap := map[string]int{}, q.SnapshotForSerialization()
		for _, k := range svcs {
			if sv := snap.Services[fleet.ServiceKey(k)]; sv != nil && sv.BusinessDomain != "" {
				n[sv.BusinessDomain]++
			}
		}
		return byCount(n), err
	})
	// one data box (object: <service>/<configuration>[@<environment>]): its backups kept (the runs that succeeded) and the
	// failures since its newest success, newest first (each row the run's reason): a later success supersedes them
	defs["databox.backupsKept"] = Def{Unit: "backup", Scopes: obj, rows: live(boxRuns(func(runs []fleet.BackupRun) []string {
		var rows []string
		for _, r := range runs {
			if r.Status == "succeeded" {
				rows = append(rows, r.Name)
			}
		}
		return rows
	}))}
	defs["databox.failedSinceSuccess"] = Def{Unit: "run", Scopes: obj, rows: live(boxRuns(func(runs []fleet.BackupRun) []string {
		var rows []string
		for _, r := range runs {
			if r.Status == "succeeded" {
				break
			}
			if r.Status == "failed" {
				rows = append(rows, cmp.Or(r.Reason, r.Name))
			}
		}
		return rows
	}))}
	// the operations other than a backup asked on one data box and not done, over every environment its Stages deliver
	// to (object: <service>/<configuration>), and the environments they wait in
	defs["databox.asked"] = Def{Unit: "restore", Scopes: obj, rows: live(boxAsked(false))}
	defs["databox.askedIn"] = Def{Unit: "environment", Scopes: obj, rows: live(boxAsked(true))}
	for _, k := range []string{"databox.backupsKept", "databox.failedSinceSuccess", "databox.asked", "databox.askedIn"} {
		liveKeys[k] = true
	}
	// the changes waiting for a person at one ladder step (object: <ladder>/<from>><to>): the decisions into <to> of the
	// services on that ladder
	// R17-01: under a Showing the step counts that scope's waiting changes, the population its chips and Delivery's Waiting draw
	defs["step.waiting"] = Def{Unit: "change", Scopes: []string{sObject, sTeam, sDomain}, rows: live(stepWaiting)}
	liveKeys["step.waiting"] = true
}

// part is one page figure: its unit and the rows it counts.
type part[T any] struct {
	unit, many string
	rows       func(*T) []string
}

// entityDetail is the detail read a page fact makes (a test makes it fail).
var entityDetail = (*fleet.Query).EntityDetail

// detailOf is one entity's detail as its page reads it, memoized per snapshot.
func detailOf(q *fleet.Query, kind fleet.EntityKind, key string) (*fleet.EntityDetail, error) {
	type answer struct {
		d   *fleet.EntityDetail
		err error
	}
	a := q.Memo("detail\x00"+string(kind)+"\x00"+key, func() any { d, err := entityDetail(q, kind, key); return answer{d, err} }).(answer)
	if a.err != nil {
		return nil, &Error{"no " + string(kind) + " " + key + " in this view"}
	}
	return a.d, nil
}

func revisionRows(f func(*fleet.RevisionDetailData) []string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		d, err := detailOf(q, fleet.KindRevision, s.Object)
		if err != nil || d.Revision == nil {
			return nil, err
		}
		return f(d.Revision), nil
	}
}

func targetRows(f func(*fleet.TargetDetailData) []string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		d, err := detailOf(q, fleet.KindTarget, s.Object)
		if err != nil || d.Target == nil {
			return nil, err
		}
		return f(d.Target), nil
	}
}

// serviceDetail is the service named name's detail and the revision its page reads (published, else current).
func serviceDetail(q *fleet.Query, name string) (*fleet.ServiceDetailData, *fleet.RevisionDetailData, error) {
	sv, err := service(q, Scope{Object: name})
	if err != nil {
		return nil, nil, err
	}
	d, err := detailOf(q, fleet.KindService, string(sv.Key))
	if err != nil || d.Service == nil {
		return nil, nil, err
	}
	var rv *fleet.RevisionDetailData
	if ref := cmp.Or(d.Service.PublishedRevision, d.Service.CurrentRevision); ref != nil {
		if r, err := detailOf(q, fleet.KindRevision, ref.Key); err == nil {
			rv = r.Revision
		}
	}
	return d.Service, rv, nil
}

func serviceRows(f func(*svcPage) []string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		d, rv, err := serviceDetail(q, s.Object)
		if err != nil || d == nil {
			return nil, err
		}
		return f(&svcPage{d, rv}), nil
	}
}

type svcPage struct {
	d  *fleet.ServiceDetailData
	rv *fleet.RevisionDetailData
}

func serviceTargetsOn(q *fleet.Query, s Scope) ([]string, error) {
	name, cluster, _ := strings.Cut(s.Object, "@")
	var rows []string
	err := eachServiceTarget(q, name, func(t fleet.EntityRef, tr *fleet.TargetRecord) {
		if targetCluster(tr) == cluster {
			rows = append(rows, t.Key)
		}
	})
	return rows, err
}

// targetCluster is the cluster a target runs on in words: its display name,
// else the cluster its key names (the page's By cluster facet and its counts
// read this one word).
func targetCluster(tr *fleet.TargetRecord) string {
	cl, _, _, _, _ := fleet.ParseTargetKey(tr.Key)
	return cmp.Or(tr.ClusterName, cl)
}

// eachServiceTarget walks the targets of one service page with the record of
// each, in the order the page lists them.
func eachServiceTarget(q *fleet.Query, name string, f func(fleet.EntityRef, *fleet.TargetRecord)) error {
	d, _, err := serviceDetail(q, name)
	if err != nil || d == nil {
		return err
	}
	snap := q.SnapshotForSerialization()
	for _, t := range d.Deployments.Items {
		if tr := snap.Targets[fleet.TargetKey(t.Key)]; tr != nil {
			f(t, tr)
		}
	}
	return nil
}

// serviceClusters lists the clusters one service's targets run on, each once:
// the options of the page's By cluster facet, each counted by
// service.targetsOn.
func serviceClusters(q *fleet.Query, s Scope) ([]string, error) {
	var rows []string
	err := eachServiceTarget(q, s.Object, func(_ fleet.EntityRef, tr *fleet.TargetRecord) {
		if c := targetCluster(tr); !slices.Contains(rows, c) {
			rows = append(rows, c)
		}
	})
	return rows, err
}

// servicePlacements groups one service's targets by where they run, one row
// per environment (else namespace) and cluster, in the order the page lists
// its targets: "<environment>\t<namespace>\t<cluster>\t<first target
// key>\t<targets>\t<not compliant>\t<warnings>\t<unknown>". Every target is
// in one row, so the rows' target counts add up to service.targets.
func servicePlacements(q *fleet.Query, s Scope) ([]string, error) {
	var at []placed
	err := eachServiceTarget(q, s.Object, func(t fleet.EntityRef, tr *fleet.TargetRecord) {
		at = append(at, placed{t: t, cluster: targetCluster(tr), ns: tr.Scope})
	})
	return placementRows(at), err
}

// placed is one target of a service page with the cluster and namespace it runs in.
type placed struct {
	t           fleet.EntityRef
	cluster, ns string
}

// placementRows groups targets into servicePlacements' rows.
func placementRows(at []placed) []string {
	type place struct {
		first            string
		n, nc, warn, unk int
	}
	var order []string
	by := map[string]*place{}
	for _, x := range at {
		ns := x.ns
		if x.t.Environment != "" {
			ns = ""
		}
		k := x.t.Environment + "\t" + ns + "\t" + x.cluster
		if by[k] == nil {
			by[k], order = &place{first: x.t.Key}, append(order, k)
		}
		g := by[k]
		g.n++
		switch cmp.Or(x.t.Status, "Unknown") {
		case "NonCompliant":
			g.nc++
		case "Warning":
			g.warn++
		case "Unknown":
			g.unk++
		}
	}
	rows := make([]string, 0, len(order))
	for _, k := range order {
		g := by[k]
		rows = append(rows, fmt.Sprintf("%s\t%s\t%d\t%d\t%d\t%d", k, g.first, g.n, g.nc, g.warn, g.unk))
	}
	return rows
}

func findingRows(fs []fleet.ProductFinding, sev string) []string {
	var rows []string
	for _, f := range fs {
		if sev == "" || string(f.Severity) == sev {
			rows = append(rows, string(f.Severity)+" "+f.Code+" "+f.Message)
		}
	}
	return rows
}

// secretRef is a configuration value that names a secret (${...} or a vault:// path): never shown resolved.
var secretRef = regexp.MustCompile(`^(\$\{[^}]+\}|vault://\S+)$`)

func sections(c *fleet.ServiceCompleteness, state string) []string {
	if c == nil {
		return nil
	}
	var rows []string
	for _, x := range c.Sections {
		if state == "" || x.State == state {
			rows = append(rows, x.Section)
		}
	}
	return rows
}

func envsWhere(r *fleet.RevisionDetailData, keep func(fleet.EnvironmentResult) bool) []string {
	if r == nil {
		return nil
	}
	var rows []string
	for _, e := range r.Environments.Items {
		if keep(e) {
			rows = append(rows, e.Name)
		}
	}
	return rows
}

// rangeOf is a declared claim's range status in the page's words.
func rangeOf(e fleet.NeighborhoodEdge) string {
	if len(e.DeclaredClaims.Items) == 0 {
		return "unknown"
	}
	return cmp.Or(map[string]string{"satisfied": "in-range", "unsatisfied": "out-of-range"}[e.DeclaredClaims.Items[0].RangeStatus], "unknown")
}

func required(e fleet.NeighborhoodEdge) bool {
	return len(e.DeclaredClaims.Items) == 0 || e.DeclaredClaims.Items[0].Required
}

// depsWhere is the revision's dependencies (resolved, then unresolved) keep holds for, by name; offerings: whether one
// that claims an offering counts.
func depsWhere(r *fleet.RevisionDetailData, offerings bool, keep func(e *fleet.NeighborhoodEdge) bool) []string {
	var rows []string
	for i := range r.Dependencies.Items {
		e := &r.Dependencies.Items[i]
		if (offerings || e.To.Offering == "") && keep(e) {
			rows = append(rows, cmp.Or(e.To.Label, e.To.Key))
		}
	}
	return rows
}

func configKeys(cs []fleet.ConfigurationSummary, keep func(value string) bool) []string {
	var rows []string
	for _, c := range cs {
		for _, v := range c.Values.Items {
			if keep(v.Value) {
				rows = append(rows, c.Name+"."+v.Key)
			}
		}
	}
	return rows
}

// props is each configuration key as its schema describes it (and each value the schema leaves out), as the page lists them.
func props(cs []fleet.ConfigurationSummary, keep func(required bool, secret bool) bool) []string {
	var rows []string
	for _, c := range cs {
		vals := map[string]string{}
		for _, v := range c.Values.Items {
			vals[v.Key] = v.Value
		}
		seen := map[string]bool{}
		if c.Content != nil {
			for _, p := range c.Content.Properties {
				seen[p.Key] = true
				if keep(p.Required, secretRef.MatchString(vals[p.Key])) {
					rows = append(rows, c.Name+"."+p.Key)
				}
			}
		}
		for _, v := range c.Values.Items {
			if !seen[v.Key] && keep(false, secretRef.MatchString(v.Value)) {
				rows = append(rows, c.Name+"."+v.Key)
			}
		}
	}
	return rows
}

func names[T any](xs []T, name func(T) string) []string {
	rows := make([]string, len(xs))
	for i, x := range xs {
		rows[i] = name(x)
	}
	return rows
}

// contractFieldRows is the fields of provenance prov ("" every one): the provenance the service reports for its
// current revision when it reports one, else the fields the revision's own pacto.yaml carries.
func contractFieldRows(prov string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		d, err := detailOf(q, fleet.KindRevision, s.Object)
		if err != nil || d.Revision == nil {
			return nil, err
		}
		sd, _ := detailOf(q, fleet.KindService, d.Revision.Service.Key)
		var svc *fleet.ServiceDetailData
		if sd != nil {
			svc = sd.Service
		}
		return fieldRows(svc, s.Object, d.Revision, prov), nil
	}
}

// fieldRows is the provenance the service reports for its current revision when revKey is it and it reports one, else
// the fields the revision's own pacto.yaml carries.
func fieldRows(sd *fleet.ServiceDetailData, revKey string, r *fleet.RevisionDetailData, prov string) []string {
	if sd == nil || sd.Fields == nil || sd.CurrentRevision == nil || sd.CurrentRevision.Key != revKey {
		return contractFields(r, prov)
	}
	var rows []string
	for _, f := range sd.Fields.Items {
		if prov == "" || f.Provenance == prov {
			rows = append(rows, f.Field)
		}
	}
	return rows
}

// contractFields is where each field of the revision comes from: the provenance the service reports for its current
// revision, else the fields its pacto.yaml carries (its owner, each dependency's compatibility), accepted where an
// acceptance record names the field. prov "" keeps every one.
func contractFields(r *fleet.RevisionDetailData, prov string) []string {
	acc := map[string]bool{}
	if b := r.Provenance.Bundle; b != nil && b.Acceptances != nil {
		for _, a := range b.Acceptances.Ranges {
			for _, f := range a.Fields {
				acc[f] = true
			}
		}
	}
	var rows []string
	row := func(path string) {
		p := "declared"
		if acc[path] {
			p = "accepted"
		}
		if prov == "" || p == prov {
			rows = append(rows, path)
		}
	}
	if r.Ownership != nil && r.Ownership.Owner != "" {
		row("service.owner")
	}
	for _, e := range r.Dependencies.Items {
		row("dependencies[" + cmp.Or(e.To.Label, e.To.Key) + "].compatibility")
	}
	return rows
}

var contractParts = map[string]part[fleet.RevisionDetailData]{
	"sections":         {"section", "", func(r *fleet.RevisionDetailData) []string { return sections(r.ContractCompleteness, "") }},
	"sectionsDeclared": {"declared section", "", func(r *fleet.RevisionDetailData) []string { return sections(r.ContractCompleteness, "declared") }},
	"interfaces": {"interface", "", func(r *fleet.RevisionDetailData) []string {
		return names(r.Interfaces.Items, func(i fleet.InterfaceSummary) string { return i.Name })
	}},
	// the operations the interface documents name, over the interfaces whose operations are known
	"operations": {"operation", "", func(r *fleet.RevisionDetailData) []string {
		var rows []string
		for _, i := range r.Interfaces.Items {
			for n := range i.Operations.Total {
				if i.OperationsKnown {
					rows = append(rows, fmt.Sprintf("%s #%d", i.Name, n+1))
				}
			}
		}
		return rows
	}},
	"dependencies": {"dependency", "dependencies", func(r *fleet.RevisionDetailData) []string {
		return depsWhere(r, true, func(*fleet.NeighborhoodEdge) bool { return true })
	}},
	"dependenciesOptional": {"optional dependency", "optional dependencies", func(r *fleet.RevisionDetailData) []string {
		return depsWhere(r, true, func(e *fleet.NeighborhoodEdge) bool { return !required(*e) })
	}},
	"dependenciesUnresolved": {"unresolved dependency", "unresolved dependencies", func(r *fleet.RevisionDetailData) []string {
		return names(r.UnresolvedDependencies.Items, func(u fleet.UnresolvedDependency) string { return u.Ref })
	}},
	"dependenciesInRange": {"dependency", "dependencies", func(r *fleet.RevisionDetailData) []string {
		return depsWhere(r, true, func(e *fleet.NeighborhoodEdge) bool { return rangeOf(*e) == "in-range" })
	}},
	"dependenciesOutOfRange": {"dependency", "dependencies", func(r *fleet.RevisionDetailData) []string {
		return depsWhere(r, true, func(e *fleet.NeighborhoodEdge) bool { return rangeOf(*e) == "out-of-range" })
	}},
	"dependenciesRangeUnknown": {"dependency", "dependencies", func(r *fleet.RevisionDetailData) []string {
		return depsWhere(r, true, func(e *fleet.NeighborhoodEdge) bool { return rangeOf(*e) == "unknown" })
	}},
	// the services it needs: every dependency but an offering it claims (infrastructure, never a provider to select)
	"needs": {"dependency", "dependencies", func(r *fleet.RevisionDetailData) []string {
		return depsWhere(r, false, func(*fleet.NeighborhoodEdge) bool { return true })
	}},
	"needsOptional": {"optional dependency", "optional dependencies", func(r *fleet.RevisionDetailData) []string {
		return depsWhere(r, false, func(e *fleet.NeighborhoodEdge) bool { return !required(*e) })
	}},
	"configurations": {"block", "", func(r *fleet.RevisionDetailData) []string {
		return names(r.Configurations.Items, func(c fleet.ConfigurationSummary) string { return c.Name })
	}},
	"keys": {"key", "", func(r *fleet.RevisionDetailData) []string {
		return configKeys(r.Configurations.Items, func(string) bool { return true })
	}},
	"secrets": {"secret ref", "", func(r *fleet.RevisionDetailData) []string {
		return configKeys(r.Configurations.Items, secretRef.MatchString)
	}},
	// every configuration key as its schema describes it (and each value it leaves out): the list required and secret part
	"props": {"key", "", func(r *fleet.RevisionDetailData) []string {
		return props(r.Configurations.Items, func(bool, bool) bool { return true })
	}},
	"propsRequired": {"required key", "", func(r *fleet.RevisionDetailData) []string {
		return props(r.Configurations.Items, func(req, _ bool) bool { return req })
	}},
	"propsSecret": {"key", "", func(r *fleet.RevisionDetailData) []string {
		return props(r.Configurations.Items, func(_, secret bool) bool { return secret })
	}},
	"policies": {"policy", "policies", func(r *fleet.RevisionDetailData) []string {
		return names(r.Policies.Items, func(p fleet.PolicySummary) string { return p.Name })
	}},
	"environments": {"environment", "", func(r *fleet.RevisionDetailData) []string {
		return envsWhere(r, func(fleet.EnvironmentResult) bool { return true })
	}},
	"environmentsPersistent": {"persistent environment", "", func(r *fleet.RevisionDetailData) []string {
		return envsWhere(r, func(e fleet.EnvironmentResult) bool { return e.Lifetime == "persistent" })
	}},
	"environmentsTemporary": {"temporary environment", "", func(r *fleet.RevisionDetailData) []string {
		return envsWhere(r, func(e fleet.EnvironmentResult) bool { return e.Lifetime == "temporary" })
	}},
	"environmentsExpired": {"expired environment", "", func(r *fleet.RevisionDetailData) []string {
		return envsWhere(r, func(e fleet.EnvironmentResult) bool { return e.Expired })
	}},
	"checks": {"check", "", func(r *fleet.RevisionDetailData) []string {
		return names(r.Checks, func(c contract.Check) string { return c.Name })
	}},
	"findings": {"finding", "", func(r *fleet.RevisionDetailData) []string { return findingRows(r.Validation.Items, "") }},
	"errors":   {"error", "", func(r *fleet.RevisionDetailData) []string { return findingRows(r.Validation.Items, "error") }},
	"metadata": {"key", "", func(r *fleet.RevisionDetailData) []string {
		return names(r.Metadata.Items, func(m fleet.RuntimeFact) string { return m.Key })
	}},
	// what Pacto cannot see of the revision: "<code> <message>", the rows its What Pacto cannot see section lists
	"limitations": {"limitation", "", func(r *fleet.RevisionDetailData) []string {
		return names(r.Limitations.Items, func(l fleet.Limitation) string { return l.Code + " " + l.Message })
	}},
	// the accepted fields: those the declaration's signer accepted, then those an acceptance record attached to the bundle names
	"accepted": {"range", "", func(r *fleet.RevisionDetailData) []string {
		var rows []string
		if r.Declaration != nil {
			rows = append(rows, r.Declaration.Accepted...)
		}
		if b := r.Provenance.Bundle; b != nil && b.Acceptances != nil {
			for _, a := range b.Acceptances.Ranges {
				rows = append(rows, a.Fields...)
			}
		}
		return rows
	}},
}

var serviceParts = map[string]part[svcPage]{
	"targets": {"target", "", func(p *svcPage) []string {
		return names(p.d.Deployments.Items, func(t fleet.EntityRef) string { return t.Key })
	}},
	"targetsNonCompliant": {"target not compliant", "targets not compliant", func(p *svcPage) []string { return targetsWith(p, "NonCompliant") }},
	"targetsUnknown":      {"target unknown", "targets unknown", func(p *svcPage) []string { return targetsWith(p, "Unknown") }},
	"targetsWarning":      {"target with warnings", "targets with warnings", func(p *svcPage) []string { return targetsWith(p, "Warning") }},
	"sections":            {"section", "", func(p *svcPage) []string { return sections(p.d.ContractCompleteness, "") }},
	"sectionsDeclared":    {"section", "", func(p *svcPage) []string { return sections(p.d.ContractCompleteness, "declared") }},
	"sources": {"source", "", func(p *svcPage) []string {
		return names(p.d.Sources.Items, func(s fleet.EntityRef) string { return s.Key })
	}},
	"capabilities": {"capability", "capabilities", func(p *svcPage) []string { return slices.Clone(p.d.Capabilities.Items) }},
	"limitations": {"limitation", "", func(p *svcPage) []string {
		return names(p.d.Limitations.Items, func(l fleet.AttributedLimitation) string { return l.Limitation.Code + " " + l.Limitation.Message })
	}},
	// what it depends on: its dependency relationships, then the dependencies no visible service resolves
	"dependencies": {"dependency", "dependencies", func(p *svcPage) []string {
		var rows []string
		for _, e := range p.d.Relationships.Items {
			if e.Relation == "dependency" && e.To.Key != "" {
				rows = append(rows, cmp.Or(e.To.Label, e.To.Key))
			}
		}
		return append(rows, names(p.d.UnresolvedDependencies.Items, func(u fleet.UnresolvedDependency) string { return u.Ref })...)
	}},
	// the environments its targets report, each once, with the worst state of its targets there and that target:
	// "<environment>\t<state>\t<target key>"; and the targets that report none
	"environmentsObserved": {"observed environment", "", func(p *svcPage) []string {
		var envs []string
		worst := map[string]fleet.EntityRef{}
		for _, t := range p.d.Deployments.Items {
			if t.Environment == "" {
				continue
			}
			w, seen := worst[t.Environment]
			if !seen {
				envs = append(envs, t.Environment)
			}
			if !seen || complianceRank(t.Status) > complianceRank(w.Status) {
				worst[t.Environment] = t
			}
		}
		rows := make([]string, 0, len(envs))
		for _, e := range envs {
			rows = append(rows, e+"\t"+cmp.Or(worst[e].Status, "Unknown")+"\t"+worst[e].Key)
		}
		return rows
	}},
	"targetsNoEnvironment": {"target reports no environment", "targets report no environment", func(p *svcPage) []string {
		var rows []string
		for _, t := range p.d.Deployments.Items {
			if t.Environment == "" {
				rows = append(rows, t.Key)
			}
		}
		return rows
	}},
	// the environments its current revision declares, each once: the list the persistent, temporary and expired counts part
	"environmentsDeclared": {"environment", "", func(p *svcPage) []string {
		return envsWhere(p.rv, func(fleet.EnvironmentResult) bool { return true })
	}},
	"environmentsPersistent": {"persistent environment", "", func(p *svcPage) []string {
		return envsWhere(p.rv, func(e fleet.EnvironmentResult) bool { return e.Lifetime == "persistent" })
	}},
	"environmentsTemporary": {"temporary environment", "", func(p *svcPage) []string {
		return envsWhere(p.rv, func(e fleet.EnvironmentResult) bool { return e.Lifetime == "temporary" })
	}},
	"environmentsExpired": {"expired environment", "", func(p *svcPage) []string {
		return envsWhere(p.rv, func(e fleet.EnvironmentResult) bool { return e.Expired })
	}},
}

// targetsWith is the service's targets whose compliance is c (a target that reports none is Unknown).
// complianceRank orders a target's compliance worst last: compliant, unknown,
// warnings, not compliant.
func complianceRank(status string) int {
	return slices.Index([]string{"Compliant", "Unknown", "Warning", "NonCompliant"}, cmp.Or(status, "Unknown"))
}

func targetsWith(p *svcPage, c string) []string {
	var rows []string
	for _, t := range p.d.Deployments.Items {
		if cmp.Or(t.Status, "Unknown") == c {
			rows = append(rows, t.Key)
		}
	}
	return rows
}

// historySteps is the service's revision history, every step unfolded, memoized per snapshot.
func historySteps(q *fleet.Query, name string) ([]fleet.HistoryStep, error) {
	type answer struct {
		steps []fleet.HistoryStep
		err   error
	}
	a := q.Memo("historySteps\x00"+name, func() any {
		sv, err := service(q, Scope{Object: name})
		if err != nil {
			return answer{err: err}
		}
		st, err := q.HistorySteps(string(sv.Key))
		return answer{st, err}
	}).(answer)
	return a.steps, a.err
}

func historyRows(keep func(fleet.HistoryStep) bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		steps, err := historySteps(q, s.Object)
		var rows []string
		for _, st := range steps {
			if keep(st) {
				rows = append(rows, cmp.Or(st.Version, string(st.Key)))
			}
		}
		return rows, err
	}
}

func historyClass(classes ...string) func(fleet.HistoryStep) bool {
	return func(st fleet.HistoryStep) bool { return len(classes) == 0 || slices.Contains(classes, st.Class) }
}

// historyGroupRows is one version group's revisions of the classes named (every one when none), object <name>@<label>.
func historyGroupRows(classes ...string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		name, label, ok := strings.Cut(s.Object, "@")
		if !ok {
			return nil, &Error{"a history group names one service and group as <name>@<major.minor>"}
		}
		return historyRows(func(st fleet.HistoryStep) bool {
			return fleet.HistoryGroupLabel(st.Version) == label && historyClass(classes...)(st)
		})(q, Scope{Object: name})
	}
}

// affected is the advisory's judged revisions, one row per service (its first, in the answer's order), memoized.
func affected(q *fleet.Query, id string) (fleet.AffectedAnswer, error) {
	type answer struct {
		a   fleet.AffectedAnswer
		err error
	}
	a := q.Memo("affected\x00"+id, func() any {
		ans, err := q.Affected(fleet.AffectedQuery{Query: id, Limit: 1 << 30})
		return answer{ans, err}
	}).(answer)
	return a.a, a.err
}

func perService(items []fleet.AffectedItem) []fleet.AffectedItem {
	seen := map[fleet.ServiceKey]bool{}
	return slices.DeleteFunc(slices.Clone(items), func(it fleet.AffectedItem) bool {
		if it.Status == "notFound" || seen[it.ServiceKey] {
			return true
		}
		seen[it.ServiceKey] = true
		return false
	})
}

func openStatus(it fleet.AffectedItem) bool {
	return it.Status == "affected" || it.Status == "underInvestigation"
}

func cveRows(keep func(fleet.AffectedItem) bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		a, err := affected(q, s.Object)
		return cvePick(a.Items, keep), err
	}
}

// cvePick is the services, one row each in the answer's order, whose first judged revision keep holds for.
func cvePick(items []fleet.AffectedItem, keep func(fleet.AffectedItem) bool) []string {
	var rows []string
	for _, it := range perService(items) {
		if keep(it) {
			rows = append(rows, it.Service)
		}
	}
	return rows
}

// cveProduction is the affected services running in a production environment; unknown when no target of an affected
// revision names its environment.
func cveProduction(in Input, s Scope) ([]string, *float64, bool, error) {
	a, err := affected(in.Q, s.Object)
	if err != nil {
		return nil, nil, false, err
	}
	rows, known := productionOf(a.Items)
	if !known {
		rows = nil
	}
	return rows, nil, known, nil
}

// cveUnknown is the revisions Pacto cannot judge for the advisory (no SBOM or no fresh signed scan).
func cveUnknown(q *fleet.Query, s Scope) ([]string, error) {
	a, err := affected(q, s.Object)
	if err != nil {
		return nil, err
	}
	var rows []string
	for _, it := range a.Items {
		if it.Status == "unknown" {
			rows = append(rows, string(it.Revision.Key))
		}
	}
	return rows, nil
}

func temporaryWhere(keep func(fleet.TemporaryEnvironment, time.Time) bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		now := q.AsOf()
		tmp, err := temporaryIn(q, s)
		var rows []string
		for _, e := range tmp {
			if keep(e, now) {
				rows = append(rows, e.Service+"/"+e.Name)
			}
		}
		return rows, err
	}
}

// stepWaiting is the decisions waiting for a person to move a change into <to>, of the services on <ladder> (object
// <ladder>/<from>><to>).
func stepWaiting(in Input, s Scope) ([]string, bool, error) {
	lad, step, ok := strings.Cut(s.Object, "/")
	_, to, ok2 := strings.Cut(step, ">")
	if !ok || !ok2 {
		return nil, false, &Error{"step.waiting names one step as <ladder>/<from>><to>"}
	}
	on, known, err := stagedOnLadders(in, Scope{Object: lad})
	if !known {
		return nil, false, err
	}
	all, known, err := decisionsOf(in)
	if !known {
		return nil, false, err
	}
	svcs := set(on)
	shown, err := stageServices(in.Q, Scope{Team: s.Team, Domain: s.Domain})
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, d := range all {
		if d.Environment == to && svcs[d.Service] && (shown == nil || shown[d.Service]) {
			rows = append(rows, decisionRow(d))
		}
	}
	return rows, true, nil
}

// stagePromotions is the promotions, rollbacks and overrides of the first Stage of <service>/<environment> (only those
// refused when refused): the Stage page's Promotions.
func stagePromotions(refused bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		sts, known, err := envStagesOf(in, s)
		if !known || in.Live.History == nil {
			return nil, false, err
		}
		if len(sts) == 0 {
			return nil, true, nil
		}
		cs, err := in.Live.History(sts[0].Namespace, sts[0].Name, sts[0].Cluster)
		if err != nil {
			return nil, false, err
		}
		var rows []string
		for _, c := range cs {
			if (c.Type == "" || promotionType.MatchString(c.Type)) && (!refused || c.Refused) {
				rows = append(rows, c.Operation)
			}
		}
		return rows, true, nil
	}
}

var promotionType = regexp.MustCompile(`promote|rollback|override`)

// boxOf is the box object names: <service>/<configuration>[@<environment>].
func boxOf(object string) (svc, cfg, env string, err error) {
	rest, env, _ := strings.Cut(object, "@")
	i := strings.LastIndex(rest, "/")
	if i <= 0 || i == len(rest)-1 {
		return "", "", "", &Error{"a data box names one box as <service>/<configuration>[@<environment>]"}
	}
	return rest[:i], rest[i+1:], env, nil
}

func boxRuns(f func([]fleet.BackupRun) []string) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		svc, cfg, env, err := boxOf(s.Object)
		if err != nil {
			return nil, false, err
		}
		if in.Live == nil || in.Live.Box == nil {
			return nil, false, nil
		}
		v, err := in.Live.Box(svc, cfg, env)
		if err != nil || v == nil || v.Unread != "" {
			return nil, false, err
		}
		return f(v.Runs), true, nil
	}
}

// boxEnvs is every environment svc's Stages deliver to, or the one it runs in ("") when none (or unread).
func boxEnvs(in Input, svc string) []string {
	if in.Live.Offers == nil {
		return []string{""}
	}
	sts, err := in.Live.Offers(svc)
	if err != nil {
		return []string{""}
	}
	var where []string
	for _, st := range sts {
		if st.Service == svc && st.Environment != "" && !slices.Contains(where, st.Environment) {
			where = append(where, st.Environment)
		}
	}
	if len(where) == 0 {
		return []string{""}
	}
	return where
}

// boxAsked is the operations other than a backup asked on the box and not done, in every environment the service's
// Stages deliver to (the one it runs in when none): one row each, or (envs) each environment one waits in.
func boxAsked(envs bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		svc, cfg, _, err := boxOf(s.Object)
		if err != nil {
			return nil, false, err
		}
		if in.Live == nil || in.Live.Box == nil {
			return nil, false, nil
		}
		var rows []string
		for _, env := range boxEnvs(in, svc) {
			v, err := in.Live.Box(svc, cfg, env)
			if err != nil {
				return nil, false, err
			}
			if v == nil {
				continue
			}
			for _, p := range v.Pending {
				if p.Type == "backup" {
					continue
				}
				if envs {
					rows = append(rows, env)
					break
				}
				rows = append(rows, p.Namespace+"/"+p.Name)
			}
		}
		return rows, true, nil
	}
}

func offeringAvail(keep func(fleet.EnvironmentAvailability) bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		d, err := detailOf(q, fleet.KindOffering, s.Object)
		return availRows(d, keep), err
	}
}

// acceptedBreaks is the breaks accepted on r's bundle; known false when no source read its acceptance records.
func acceptedBreaks(r *fleet.RevisionDetailData) ([]string, bool) {
	if r == nil || r.Provenance.Bundle == nil || r.Provenance.Bundle.Acceptances == nil {
		return nil, false
	}
	rows := []string{}
	for _, a := range r.Provenance.Bundle.Acceptances.Breaks {
		rows = append(rows, string(a.Provider)+"@"+a.Version)
	}
	return rows, true
}

// targetParts are one running target's page figures.
var targetParts = map[string]part[fleet.TargetDetailData]{
	"findings": {"finding", "", func(d *fleet.TargetDetailData) []string { return findingRows(d.Findings.Items, "") }},
	"errors":   {"error", "", func(d *fleet.TargetDetailData) []string { return findingRows(d.Findings.Items, "error") }},
	"warnings": {"warning", "", func(d *fleet.TargetDetailData) []string { return findingRows(d.Findings.Items, "warning") }},
	"findingKinds": {"kind", "", func(d *fleet.TargetDetailData) []string {
		var rows []string
		for _, f := range d.Findings.Items {
			if !slices.Contains(rows, f.Code) {
				rows = append(rows, f.Code)
			}
		}
		return rows
	}},
	"limitations": {"limitation", "", func(d *fleet.TargetDetailData) []string {
		return names(d.Limitations.Items, func(l fleet.Limitation) string { return l.Code + " " + l.Message })
	}},
}

// findingsOfCode is the target's findings of one code.
func findingsOfCode(d *fleet.TargetDetailData, code string) []string {
	var rows []string
	for _, f := range d.Findings.Items {
		if f.Code == code {
			rows = append(rows, string(f.Severity)+" "+f.Code+" "+f.Message)
		}
	}
	return rows
}

// cveParts are the advisory's service populations: affected (open), running, running anywhere but production (every
// running one when no target names its environment), not running, and cleared by a VEX statement.
var cveParts = map[string]func(fleet.AffectedItem) bool{
	"affected": openStatus,
	"running":  func(it fleet.AffectedItem) bool { return openStatus(it) && len(it.RunsIn) > 0 },
	"runningElsewhere": func(it fleet.AffectedItem) bool {
		return openStatus(it) && len(it.RunsIn) > 0 && !it.Production
	},
	"idle": func(it fleet.AffectedItem) bool { return openStatus(it) && len(it.RunsIn) == 0 },
	"vex":  func(it fleet.AffectedItem) bool { return it.Status == "notAffected" },
}

// noSBOMOf is the services with an item unknown for want of an SBOM, each once, sorted.
func noSBOMOf(items []fleet.AffectedItem) []string {
	seen := map[string]bool{}
	for _, it := range items {
		if it.Reason == vuln.ReasonNoSbom {
			seen[string(it.ServiceKey)] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// ownersOf is the owners of the open affected services, each once.
func ownersOf(items []fleet.AffectedItem) []string {
	var rows []string
	for _, it := range perService(items) {
		if openStatus(it) && it.Owner != "" && !slices.Contains(rows, it.Owner) {
			rows = append(rows, it.Owner)
		}
	}
	return rows
}

// productionOf is the open affected services running in a production environment; known false when no target of an
// affected revision names its environment.
func productionOf(items []fleet.AffectedItem) ([]string, bool) {
	var rows []string
	known := false
	for _, it := range perService(items) {
		if !openStatus(it) {
			continue
		}
		if slices.ContainsFunc(it.RunsIn, func(r fleet.AffectedTarget) bool { return r.Environment != "" }) {
			known = true
		}
		if it.Production {
			rows = append(rows, it.Service)
		}
	}
	return rows, known
}

// offeringParts are where one offering runs: a named environment reporting its resources available or degraded, the
// rows that make that answer partial and the places no environment names.
var offeringParts = map[string]func(fleet.EnvironmentAvailability) bool{
	"runsIn": func(e fleet.EnvironmentAvailability) bool {
		return e.Environment != "" && (e.State == fleet.AvailabilityAvailable || e.State == fleet.AvailabilityDegraded)
	},
	"uncertain": func(e fleet.EnvironmentAvailability) bool {
		return e.Environment == "" || e.State == fleet.AvailabilityUnknown || e.Partial || e.TargetsHidden
	},
	"unplaced": func(e fleet.EnvironmentAvailability) bool { return e.Environment == "" },
}

// availRows is the offering's environments keep holds for (an unnamed one by its place); none for no offering detail.
func availRows(d *fleet.EntityDetail, keep func(fleet.EnvironmentAvailability) bool) []string {
	if d == nil || d.Offering == nil {
		return nil
	}
	var rows []string
	for i, e := range d.Offering.Availability.ByEnvironment {
		if keep(e) {
			rows = append(rows, cmp.Or(e.Environment, fmt.Sprintf("unnamed #%d", i+1)))
		}
	}
	return rows
}

// byCount is n's keys, the largest count first, then by name.
func byCount(n map[string]int) []string {
	rows := slices.Collect(maps.Keys(n))
	slices.SortFunc(rows, func(a, b string) int { return cmp.Or(n[b]-n[a], strings.Compare(a, b)) })
	return rows
}
