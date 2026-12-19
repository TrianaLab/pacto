package fleet

import (
	"cmp"
	"reflect"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// carriedReports is the reports of latest, the newest of the slot's reports recs
// per reporter, that speak for current in env although they are about
// another revision: each fresh one when every fresh one carries
// ([Query.carries]), else none. None either when any report of recs is
// about current: its own report, whatever it says and however old, always
// speaks for it. So a newer Deleting or Failed report about the resource, a
// request that changed or a revision that could not be read leaves the use
// Unknown, never Ready from the past.
func (q *Query) carriedReports(env string, recs, latest []*ProvisioningRecord, revs map[string]*ContractRevision,
	current *ContractRevision) map[*ProvisioningRecord]bool {
	if current == nil || slices.ContainsFunc(recs, func(r *ProvisioningRecord) bool { return revs[r.Digest].Key == current.Key }) {
		return nil
	}
	out := map[*ProvisioningRecord]bool{}
	for _, r := range latest {
		if q.staleReport(r) {
			continue
		}
		if !q.carries(r, revs[r.Digest], current, env) {
			return nil
		}
		out[r] = true
	}
	return out
}

// carries reports whether r, a fresh report about the earlier revision from,
// speaks for current's same use in env too. A new revision whose request is
// unchanged raises no provision, so no report about it ever comes: the
// resource the earlier revision's report proves is the one the new revision
// asks for. It does only when every one of these holds:
//   - r is a configuration report, signed (Verified) and Observed Ready;
//   - from lives in current's repository: a revision of another repository
//     claiming the same service is no earlier revision of it, and a key
//     trusted for that repository is not trusted for current's;
//   - the resource r names is in the namespace current runs in, in env
//     (the resource name follows from the service, configuration and
//     environment, which a report shares with its use already);
//   - from and current ask the same of the configuration in env: the same
//     ref, pinned by digest and resolving to an offering, never an interface
//     (a platform map can move an interface to another offering), and the
//     same values, read from each revision's own files as the provision plan
//     reads them, in an environment each declares (when it declares any), as
//     the Evidence Server holds a report about it.
//
// Anything else leaves the use Unknown, with the reason it has today.
func (q *Query) carries(r *ProvisioningRecord, from, current *ContractRevision, env string) bool {
	if r.Kind != provisioningConfiguration || !r.Verified || r.Outcome != string(evidence.Observed) || r.Phase != string(evidence.PhaseReady) {
		return false
	}
	if repo := revisionRepository(from); repo == "" || repo != revisionRepository(current) {
		return false
	}
	ns := q.runningNamespace(current, env)
	if ns == "" || externalNamespace(r.ExternalRef) != ns {
		return false
	}
	refA, valuesA, okA := requestOf(from, r.Name, env)
	refB, valuesB, okB := requestOf(current, r.Name, env)
	return okA && okB && refA == refB && q.offeringAt(refA) && reflect.DeepEqual(valuesA, valuesB)
}

// revisionRepository is the repository rev was read from; "" when unknown.
func revisionRepository(rev *ContractRevision) string {
	return contract.OCIRepository(cmp.Or(rev.ResolvedRef, rev.RequestedRef))
}

// offeringAt reports whether ref, pinned by digest, resolves in the snapshot
// to a contract that is no interface: false for a ref under interfaces/, a
// provider the snapshot does not hold, or an interface wherever it sits.
func (q *Query) offeringAt(ref string) bool {
	if _, iface := block.InterfaceOf(ref); iface {
		return false
	}
	p := q.revisionAt(ref)
	return p != nil && p.Contract.Interface == nil
}

// runningNamespace is the one namespace every target of rev's service in env
// that runs rev (linked by digest) runs in; "" for none, or when they differ.
func (q *Query) runningNamespace(rev *ContractRevision, env string) string {
	s := q.snap.Services[rev.ServiceKey]
	if s == nil {
		return ""
	}
	ns := ""
	for _, tk := range s.Targets {
		t := q.snap.Targets[tk]
		if t == nil || t.Environment != env || t.ContractRevision != rev.Key || t.RevisionMatch != revisionMatchExact {
			continue
		}
		if ns != "" && ns != t.Scope {
			return ""
		}
		ns = t.Scope
	}
	return ns
}

// externalNamespace is the namespace of the object a report's ExternalRef
// names ([ManagedObjectRef]: "<Kind> <namespace>/<name>"); "" for a
// cluster-scoped object or any other reference.
func externalNamespace(ref string) string {
	_, obj, _ := strings.Cut(ref, " ")
	ns, _, ok := strings.Cut(obj, "/")
	if !ok {
		return ""
	}
	return ns
}

// ConfigurationValues is what rev's configuration name sets in env, as the
// provision plan renders it: its values with env's file over them, so a
// tunable field an environment sets reads as that environment's. ok is false
// when requestOf cannot tell it.
func (rev *ContractRevision) ConfigurationValues(name, env string) (values map[string]any, ok bool) {
	_, v, ok := requestOf(rev, name, env)
	values, _ = v.(map[string]any) // ClaimsOf reads an environment's values only as an object
	return values, ok
}

// requestOf is what rev's configuration name asks of its offering in env, as
// the provision plan renders it: the ref and the configuration's values with
// env's file over them. ok is false when it cannot be told: rev's files were
// not read, rev declares environments but not env, a values file does not
// read, name names no ref, or the ref pins no digest.
func requestOf(rev *ContractRevision, name, env string) (ref string, values any, ok bool) {
	if rev.Contract == nil || rev.bundle == nil || rev.bundle.FS == nil {
		return "", nil, false
	}
	c := *rev.Contract
	e := contract.Environment{Name: env}
	if i := slices.IndexFunc(c.Environments, func(x contract.Environment) bool { return x.Name == env }); i >= 0 {
		e = c.Environments[i]
	} else if len(c.Environments) > 0 {
		return "", nil, false // the Evidence Server refuses a report about an environment the revision does not declare
	}
	c.Environments = []contract.Environment{e} // only env's file is read, as the plan reads it
	claims, err := contract.ClaimsOf(&c, rev.bundle.FS)
	i := slices.IndexFunc(claims, func(cl contract.Claim) bool { return cl.Configuration == name })
	if err != nil || i < 0 {
		return "", nil, false
	}
	cl := claims[i]
	if _, _, pinned := contract.SplitOCIRef(cl.Ref); pinned == "" {
		return "", nil, false
	}
	var given any
	if v, ok := cl.Environments[env]; ok {
		given = v
	}
	return cl.Ref, validation.EffectiveValues(cl.Values, given), true
}
