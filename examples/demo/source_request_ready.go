package main

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
)

// requestReady is the adapter's report on the published revision rev after
// request c: each configuration the revision claims an offering with and
// each dependency on the provider one claims (the two a request from
// Offerings writes), plus each dependency c added, created and Ready in each
// environment the revision declares (one report with no environment when it
// declares none), named as delivery names a resource, with the Secret its
// keys are in. An adapter reconciles the whole revision, so what an earlier
// request added stays Ready on the next one.
//
// The Secret is the one the offering's own producers file declares for the
// claim (claimSecret), so the result page names what the connection panel
// named before anything was created. at is when the adapter reported: the
// time of its turn, never the time the tab loaded, so a page never says
// "as of" a moment before the request was made.
func requestReady(q *fleet.Query, rev fleet.RawRevision, c block.Change, at time.Time) []fleet.RawProvisioning {
	return requestReadyIn(q, rev, c, at, nil)
}

// requestReadyIn is requestReady in the environments in names, or in each
// environment the revision declares (one report with no environment when it
// declares none) for nil in.
func requestReadyIn(q *fleet.Query, rev fleet.RawRevision, c block.Change, at time.Time, in []string) []fleet.RawProvisioning {
	raw, _ := json.Marshal(c.Edit.Set) // decoded JSON values always encode
	var a requestArgs
	if json.Unmarshal(raw, &a) != nil || rev.Bundle == nil || rev.Bundle.Contract == nil {
		return nil
	}
	ct := rev.Bundle.Contract
	envs := in
	if envs == nil {
		envs = declaredEnvs(ct)
	}
	type use struct{ kind, name, ref string }
	var uses []use
	claimed := map[string]bool{}
	for _, cf := range ct.Configurations {
		if cf.Ref != "" {
			claimed[cf.Ref] = true
		}
	}
	for _, d := range ct.Dependencies {
		added := slices.ContainsFunc(a.AddDependencies, func(x requestDependency) bool { return x.Name == d.Name })
		if claimed[d.Ref] || added {
			uses = append(uses, use{"dependency", d.Name, d.Ref})
		}
	}
	for _, cf := range ct.Configurations {
		if cf.Ref != "" {
			uses = append(uses, use{"configuration", cf.Name, cf.Ref})
		}
	}
	var out []fleet.RawProvisioning
	for _, u := range uses {
		for _, env := range envs {
			name := delivery.ResourceName("", ct.Service.Name, u.name, env)
			out = append(out, fleet.RawProvisioning{Service: ct.Service.Name, Digest: rev.Digest, Kind: u.kind, Name: u.name,
				Environment: env, Provider: u.name, ExternalRef: name, ConnectionSecret: claimSecret(q, u.ref, env, name),
				Phase: string(evidence.PhaseReady), Outcome: string(evidence.Observed), Producer: demoAdapter, ProducerKeyID: demoAdapter + "-4b2a9c1e",
				ObservedAt: at, Verified: true})
		}
	}
	return out
}

// ask records request c, which a person published as rev, among the
// requests of its service, and reports whether the service ships through
// Stages: then the adapter reports what it adds Ready in an environment only
// once the promoter delivers a revision there (readyIn), never at publish.
func (f *demoFolder) ask(rev fleet.RawRevision, c block.Change) (staged bool) {
	if rev.Bundle == nil || rev.Bundle.Contract == nil {
		return false
	}
	svc := rev.Bundle.Contract.Service.Name
	if f.asked == nil {
		f.asked = map[string][]block.Change{}
	}
	f.asked[svc] = append(f.asked[svc], c)
	return f.staged != nil && f.staged(svc)
}

// readyIn is the adapter's turn once the Stage of service in env runs the
// published revision ref names: what every request of the service added is
// Ready in env, reported on that revision, unless the revision declares
// environments and env is none of them. A revision the tab did not publish
// reports nothing.
func (f *demoFolder) readyIn(env, service, ref string, at time.Time) {
	i := slices.IndexFunc(f.story, func(r fleet.RawRevision) bool { return r.ResolvedRef == ref })
	if i < 0 {
		return
	}
	ct := f.story[i].Bundle.Contract
	if len(ct.Environments) > 0 && !slices.ContainsFunc(ct.Environments, func(e contract.Environment) bool { return e.Name == env }) {
		return
	}
	for _, c := range f.asked[service] {
		f.ready = requestTurn(f.ready, requestReadyIn(f.cur.Load(), f.story[i], c, at, []string{env}))
	}
}

// declaredEnvs are the environments ct declares, or one with no name when
// it declares none.
func declaredEnvs(ct *contract.Contract) []string {
	envs := []string{""}
	if len(ct.Environments) > 0 {
		envs = envs[:0]
		for _, e := range ct.Environments {
			envs = append(envs, e.Name)
		}
	}
	return envs
}

// requestTurn is ready, what the adapter reported since the tab loaded,
// after its turn reported rows: a row replaces the earlier report on the
// same use (service, kind, name and environment), as a composite's status
// replaces its last, so a use never holds two reports of the demo's one
// instant about two revisions, which the fleet would order by digest.
func requestTurn(ready, rows []fleet.RawProvisioning) []fleet.RawProvisioning {
	type use struct{ service, kind, name, env string }
	reported := map[use]bool{}
	for _, r := range rows {
		reported[use{r.Service, r.Kind, r.Name, r.Environment}] = true
	}
	kept := slices.DeleteFunc(slices.Clone(ready), func(r fleet.RawProvisioning) bool {
		return reported[use{r.Service, r.Kind, r.Name, r.Environment}]
	})
	return append(kept, rows...)
}

// claimSecret is the Secret a claim named name of the offering ref names
// gives the workload in env, as the offering's producers file declares it
// ("" when it gives none, a backup's); name-conn with no fleet to read.
//
// ponytail: the offering is the last segment of ref's repository, as the
// starter catalog names it.
func claimSecret(q *fleet.Query, ref, env, name string) string {
	if q == nil {
		return name + "-conn"
	}
	offering := path.Base(contract.OCIRepository(ref))
	return strings.ReplaceAll(q.OfferingConnection(offering, env).Secret, producer.SecretNamePlaceholder, name)
}
