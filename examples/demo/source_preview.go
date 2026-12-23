package main

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// A preview in the tab (#452 Lane M item 12, the "Try a change before it
// ships" demo): POST /api/block/preview plans each reviewed change again
// with the preview's environment added, and a person's publish folds the
// preview revision into the fleet at once. demoReadyAfter later the
// environment's adapter reports the vcluster Ready, its cluster joins as a
// member running each previewed service, and each configuration is Ready
// with its keys read by the workload, so every box reads ready and every
// connection works. A route opens the demo app page (demoAppPage), which
// says which service and version answers. An extend publishes the revision
// again with the environment's later expires as the preview's next
// revision, which keeps every box ready and the countdown longer. A discard
// publishes the revision again without the environment, and nothing
// declares it any more.

// demoAppPage is the page a preview's route opens in the demo: a static
// page of the demo's dist that names the service and version answering.
const demoAppPage = "preview-app.html"

// planPreview plans preview change c as the tab publishes it: the reviewed
// change planned as ever, with the preview's environment added and its
// version a prerelease of the preview; or, for an extend or a discard, the
// preview revision again with the environment's expires moved or without
// the environment.
func (p demoServicePlanner) planPreview(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Start != nil && c.Start.Revision != nil {
		return p.planDiscard(c)
	}
	base, entry := previewBase(c)
	pl, err := p.Plan(ctx, base)
	if err != nil {
		return pl, err
	}
	return previewed(pl, c.Preview, func(envs []any) []any { return append(envs, entry) }, "", false)
}

// previewBase is c without its preview: the reviewed change and the
// environments[] entry the preview adds, which block.PreviewChanges always
// appends last.
func previewBase(c block.Change) (block.Change, any) {
	e := *c.Edit
	e.Set = maps.Clone(e.Set)
	envs, _ := e.Set["add_environments"].([]any)
	entry := envs[len(envs)-1]
	if len(envs) == 1 {
		delete(e.Set, "add_environments")
	} else {
		e.Set["add_environments"] = envs[:len(envs)-1]
	}
	c.Edit, c.Preview = &e, ""
	if len(e.Set) == 0 {
		c.Edit = nil
	}
	return c, entry
}

// planDiscard is the discard or the extend (block.PreviewExtends) of the
// preview revision c pins: its files with the preview's environment
// removed, or its expires moved, published right after it.
func (p demoServicePlanner) planDiscard(c block.Change) (block.Plan, error) {
	var b *contract.Bundle
	for ref, rb := range p.byRef {
		if strings.HasSuffix(ref, "@"+c.Start.Revision.Digest) {
			b = rb
		}
	}
	if b == nil {
		return block.Plan{}, refusal.New(refusal.NotFound, "start.revision", "the tab holds no revision "+c.Start.Revision.Digest+" to discard")
	}
	env := block.PreviewEnvironment(c.Preview)
	pl := block.Plan{Name: c.Name, Files: adapterkit.FilesOf(b.FS)}
	pl.Files[contractFile] = b.RawYAML
	extend := block.PreviewExtends(c)
	return previewed(pl, c.Preview, func(envs []any) []any {
		if extend {
			moved, _ := c.Edit.Set["set_environment_expires"].([]any)
			for _, e := range envs {
				if m, _ := e.(map[string]any); m["name"] == env {
					m["expires"] = moved[0].(map[string]any)["expires"] // block.ExtendChange sets one
				}
			}
			return envs
		}
		return slices.DeleteFunc(envs, func(e any) bool { m, _ := e.(map[string]any); return m["name"] == env })
	}, b.Contract.Service.Version, extend)
}

// previewed is plan pl as preview id publishes it: its environments[] as
// edit makes them and its version block.PreviewVersion of from (an extend
// when extend, else a discard) or of its own version, at pactoVersion 2.6
// or newer.
func previewed(pl block.Plan, id string, edit func([]any) []any, from string, extend bool) (block.Plan, error) {
	raw := pl.Files[contractFile]
	var doc struct {
		PactoVersion string `yaml:"pactoVersion"`
		Service      struct {
			Version string `yaml:"version"`
		} `yaml:"service"`
		Environments []any `yaml:"environments"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return pl, err
	}
	envs := edit(doc.Environments)
	raw, _ = producer.SetYAML(raw, []string{"environments"}, envs) // raw decoded as a mapping above
	raw, _ = producer.SetYAML(raw, []string{"service", "version"}, block.PreviewVersion(doc.Service.Version, from, id, extend))
	if contract.Older(doc.PactoVersion, "2.6") {
		raw, _ = producer.SetYAML(raw, []string{"pactoVersion"}, "2.6")
	}
	files := maps.Clone(pl.Files)
	files[contractFile] = raw
	pl.Declarations, pl.Files, pl.IntentDigest = raw, files, filesDigest(files)
	return pl, nil
}

// previewEnvs are the preview environments revision rev runs in: those it
// declares that its version may run in (block.PreviewEligible).
func previewEnvs(rev fleet.RawRevision) []contract.Environment {
	var out []contract.Environment
	for _, e := range rev.Bundle.Contract.Environments {
		if strings.HasPrefix(e.Name, block.PreviewEnvironmentPrefix) && block.PreviewEligible(rev.Bundle.Contract.Service.Version, e.Name) {
			out = append(out, e)
		}
	}
	return out
}

// previewReady is the adapter's report, at now, on each preview environment
// rev runs in: the vcluster Ready with the cluster it produced, and each
// configuration rev claims Ready with the Secret its keys are in.
func previewReady(rev fleet.RawRevision, now time.Time) []fleet.RawProvisioning {
	ct := rev.Bundle.Contract
	var out []fleet.RawProvisioning
	report := func(name, env, provider string) fleet.RawProvisioning {
		ext := delivery.ResourceName("", ct.Service.Name, name, env)
		return fleet.RawProvisioning{Service: ct.Service.Name, Digest: rev.Digest, Kind: "configuration", Name: name, Environment: env,
			Provider: provider, ExternalRef: ext, Phase: string(evidence.PhaseReady), Outcome: string(evidence.Observed),
			Producer: demoAdapter, ProducerKeyID: demoAdapter + "-4b2a9c1e", ObservedAt: now, Verified: true}
	}
	for _, e := range previewEnvs(rev) {
		r := report(fleet.EnvironmentUse, e.Name, "environment-vcluster")
		r.ExternalRef = e.Name
		r.Cluster = &evidence.ProducedCluster{UID: previewClusterUID(e.Name), OIDCIssuer: "https://" + e.Name + ".environments.northwind.example",
			MemberKeyID: "sha256:6d1f0a9c", KubeconfigSecret: "pacto-env-" + e.Name + "/" + e.Name + "-kubeconfig"}
		out = append(out, r)
		for _, cfg := range ct.Configurations {
			if cfg.Ref != "" {
				r := report(cfg.Name, e.Name, cfg.Name)
				r.ConnectionSecret = r.ExternalRef + "-conn"
				out = append(out, r)
			}
		}
	}
	return out
}

// previewClusterUID is the kube-system UID of the cluster preview env
// produced: env itself, a name no real UID takes.
func previewClusterUID(env string) string { return "vc-" + env }

// demoPreviewMembers are the clusters each Ready preview environment of
// ready produced, joined as members: each runs the revision of revs that
// may run there, compliant, its workload reading the Secret of each
// configuration ready reports there.
// Audit r3 W07: one member per cluster, however many revisions report its
// environment (an extend republishes the preview), so no source id repeats.
func demoPreviewMembers(ready []fleet.RawProvisioning, revs []fleet.RawRevision) []fleet.Source {
	var out []fleet.Source
	seen := map[string]bool{}
	for _, r := range ready {
		if r.Name != fleet.EnvironmentUse || r.Cluster == nil || !fleet.IsPreviewEnvironment(r.Environment) || seen[r.Cluster.UID] {
			continue
		}
		seen[r.Cluster.UID] = true
		out = append(out, previewMember(r, ready, revs))
	}
	return out
}

// previewMember is the member cluster env report r produced.
func previewMember(r fleet.RawProvisioning, ready []fleet.RawProvisioning, revs []fleet.RawRevision) fleet.Source {
	env, at := r.Environment, r.ObservedAt
	cl := &fleet.Cluster{ID: r.Cluster.UID, Name: r.Cluster.UID, NameSource: fleet.ClusterNameFromApproval, ProducedBy: &fleet.EnvironmentRef{Name: env, Offering: r.Provider}}
	// a service has one revision a preview may run in its environment: its
	// discard runs nowhere
	newest := map[string]fleet.RawRevision{}
	for _, rev := range revs {
		if slices.ContainsFunc(previewEnvs(rev), func(e contract.Environment) bool { return e.Name == env }) {
			newest[rev.Bundle.Contract.Service.Name] = rev
		}
	}
	col := &fleet.Collection{Cluster: cl}
	for _, name := range slices.Sorted(maps.Keys(newest)) {
		ns := env + "-" + name
		col.Targets = append(col.Targets, fleet.RawTarget{Scope: ns, Kind: fleet.SourceKindKubernetes, Name: name, Service: name, Digest: newest[name].Digest,
			Workload: &fleet.WorkloadRef{Kind: "Deployment", Name: name}, Compliance: fleet.StatusCompliant, Coverage: &fleet.Coverage{Evaluated: 5, Required: 5},
			EvidenceAt: &at, ReconciledAt: &at, Labels: map[string]string{fleet.TargetEnvironmentLabel: env, "app.kubernetes.io/name": name}})
		for _, p := range ready {
			if p.Service == name && p.Environment == env && p.ConnectionSecret != "" {
				col.SecretRefs = append(col.SecretRefs, fleet.RawSecretRef{Cluster: cl.ID, Namespace: ns, Kind: "Deployment", Name: name, Secret: p.ConnectionSecret})
			}
		}
	}
	col.State = &fleet.SourceState{Status: fleet.SourceAvailable, Signer: "member:" + cl.Name, Cluster: cl, LastSuccessfulSync: &at}
	return fleet.NewMemorySource("targets-"+cl.ID, fleet.SourceKindTargetSnapshot, col)
}

// demoAppURL is the demo app page for a preview's route: it names the
// service, the version that answers and the host the route serves.
func demoAppURL(service, version, env, routeURL string) string {
	v := url.Values{"service": {service}, "version": {version}, "environment": {env}, "route": {routeURL}}
	return demoAppPage + "?" + v.Encode()
}

// previewAppURLs answers GET /api/block/preview/state as h does, with each
// route's address turned into the demo app page (demoAppURL): the tab
// serves no host of its own.
func previewAppURLs(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/block/preview/state" {
			h.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var st fleet.PreviewState
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &st) != nil {
			maps.Copy(w.Header(), rec.Header())
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		versions := map[string]string{}
		for _, b := range st.Boxes {
			if b.Kind == fleet.BoxService {
				versions[b.Service] = b.Version
			}
		}
		for i, b := range st.Boxes {
			if b.URL != "" {
				st.Boxes[i].URL = demoAppURL(b.Service, versions[b.Service], st.Environment, b.URL)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(st)
	})
}

// previewRevision folds the preview revision now who published into the
// fleet at once; the adapter then provisions its environment (onPreview).
func (w demoBlockWriter) previewRevision(now block.Plan, who string) (block.Ref, bool, error) {
	rev, err := requestRevision(now, who)
	if err == nil {
		err = w.tab.fold(rev, who)
	}
	if err == nil && w.tab.onPreview != nil {
		w.tab.onPreview(rev)
	}
	return refOf(rev), false, err
}

// previewKept says preview revision rev runs in an environment ready
// already reports for its service: an extend, which provisions nothing, so
// the adapter's turn runs at once and every box stays ready.
func previewKept(ready []fleet.RawProvisioning, rev fleet.RawRevision) bool {
	envs := previewEnvs(rev)
	return len(envs) > 0 && slices.ContainsFunc(ready, func(r fleet.RawProvisioning) bool {
		return r.Environment == envs[0].Name && r.Service == rev.Bundle.Contract.Service.Name
	})
}

// demoReadyAfter is how long the platform's adapter takes, in the tab, to
// create what a person's request asked for (#600 M16 phase 12b: the
// "Request infrastructure" demo watches its request go Creating, then Ready).
const demoReadyAfter = 4 * time.Second

// previewWait is how long the adapter takes to report preview revision rev
// Ready (cold test 10 B9): demoReadyAfter for a preview a person just asked
// for, none for a discard and none for a preview boot.js replays into a new
// engine. It never compares the write's time with the engine's clock: each
// load starts the tab's clock at the demo's epoch again, so a preview asked
// a minute into one load would wait a minute more after every reload and
// never be ready before publish.
func previewWait(rev fleet.RawRevision, replaying bool) time.Duration {
	if replaying || len(previewEnvs(rev)) == 0 {
		return 0
	}
	return demoReadyAfter
}

// replayed says boot.js is replaying the browser's writes into this engine.
func (f *demoFolder) replayed() bool { return f.replaying != nil && f.replaying() }

// previewTurn is ready after the adapter's turn on preview revision rev at
// now: the reports of each preview environment rev runs in added, or, for
// a discard (rev runs in none), the reports of the environment it ends
// removed, so its cluster leaves as the promoter retires it.
func previewTurn(ready []fleet.RawProvisioning, rev fleet.RawRevision, now time.Time) []fleet.RawProvisioning {
	if len(previewEnvs(rev)) > 0 {
		return append(ready, previewReady(rev, now)...)
	}
	id, _ := block.PreviewOf(rev.Bundle.Contract.Service.Version)
	gone := block.PreviewEnvironment(id)
	return slices.DeleteFunc(slices.Clone(ready), func(r fleet.RawProvisioning) bool { return r.Environment == gone })
}
