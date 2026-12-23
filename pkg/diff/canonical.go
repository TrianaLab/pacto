package diff

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// diffCanonical compares the interface block of a canonical interface and
// service.implements (pactoVersion 2.6). An output key, a required status
// path, a condition or a kind of the creates ceiling removed breaks what a
// consumer or an adapter relies on; an optional status path added is minor,
// a required one is a new duty for every adapter.
func diffCanonical(old, new *contract.Contract) []Change {
	changes := diffImplements(old.Service.Implements, new.Service.Implements)
	o, n := old.Interface, new.Interface
	if o == nil && n == nil {
		return changes
	}
	if o == nil || n == nil {
		ct, oldVal, newVal := Added, any(nil), any("interface")
		if n == nil {
			ct, oldVal, newVal = Removed, "interface", nil
		}
		return append(changes, newChange("interface", ct, oldVal, newVal))
	}
	if o.APIVersion != n.APIVersion {
		changes = append(changes, newChange("interface.apiVersion", Modified, o.APIVersion, n.APIVersion))
	}
	if o.Kind != n.Kind {
		changes = append(changes, newChange("interface.kind", Modified, o.Kind, n.Kind))
	}
	if o.XRD != n.XRD {
		changes = append(changes, newChange("interface.xrd", Modified, o.XRD, n.XRD))
	}
	changes = append(changes, diffSet("interface.outputs.keys", o.Outputs.Keys, n.Outputs.Keys)...)
	changes = append(changes, diffServes(o.Serves, n.Serves)...)
	changes = append(changes, diffSet("interface.conditions", o.Conditions, n.Conditions)...)
	changes = append(changes, diffSet("interface.creates", resources(o.Creates), resources(n.Creates))...)
	return append(changes, diffStatus(o.Outputs.Status, n.Outputs.Status)...)
}

// diffImplements compares service.implements: the reference moving to
// another digest of the interface is graded by the vendored core's own
// diff, the adapter key renamed moves every consumer's extensions.
func diffImplements(o, n *contract.Implements) []Change {
	switch {
	case o == nil && n == nil:
		return nil
	case o == nil:
		return []Change{newChange("service.implements", Added, nil, n.Ref)}
	case n == nil:
		return []Change{newChange("service.implements", Removed, o.Ref, nil)}
	}
	var changes []Change
	if o.Ref != n.Ref {
		changes = append(changes, newChange("service.implements.ref", Modified, o.Ref, n.Ref))
	}
	if o.Adapter != n.Adapter {
		changes = append(changes, newChange("service.implements.adapter", strChangeType(o.Adapter, n.Adapter), o.Adapter, n.Adapter))
	}
	return changes
}

// diffSet is an Added or Removed change at path for each value only one of
// old and new holds.
func diffSet(path string, old, new []string) []Change {
	var changes []Change
	for _, v := range old {
		if !slices.Contains(new, v) {
			changes = append(changes, newChange(path, Removed, v, nil))
		}
	}
	for _, v := range new {
		if !slices.Contains(old, v) {
			changes = append(changes, newChange(path, Added, nil, v))
		}
	}
	return changes
}

// diffServes compares interface.serves by name: a served name removed
// breaks every use of it, one added breaks nothing and one whose protocol,
// port, route or allow moved may break its uses.
func diffServes(old, new []contract.InterfaceServe) []Change {
	var changes []Change
	for _, o := range old {
		i := slices.IndexFunc(new, func(n contract.InterfaceServe) bool { return n.Name == o.Name })
		switch {
		case i < 0:
			changes = append(changes, newChange("interface.serves["+o.Name+"]", Removed, o, nil))
		case new[i] != o:
			changes = append(changes, newChange("interface.serves["+o.Name+"]", Modified, o, new[i]))
		}
	}
	for _, n := range new {
		if !slices.ContainsFunc(old, func(o contract.InterfaceServe) bool { return o.Name == n.Name }) {
			changes = append(changes, newChange("interface.serves["+n.Name+"]", Added, nil, n))
		}
	}
	return changes
}

// resources is each creates entry as group/kind (kind * for every kind).
func resources(rs []contract.InterfaceResource) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		kind := r.Kind
		if kind == "" {
			kind = "*"
		}
		out[i] = r.Group + "/" + kind
	}
	return out
}

// diffStatus compares the status outputs by path: removing a required one
// is breaking, an optional one potentially breaking; adding a required one
// is breaking (every adapter must now write it), an optional one is not;
// turning one required is breaking, optional potentially breaking.
func diffStatus(old, new []contract.InterfaceStatus) []Change {
	at := func(list []contract.InterfaceStatus, path string) (contract.InterfaceStatus, bool) {
		i := slices.IndexFunc(list, func(s contract.InterfaceStatus) bool { return s.Path == path })
		if i < 0 {
			return contract.InterfaceStatus{}, false
		}
		return list[i], true
	}
	var changes []Change
	for _, o := range old {
		n, ok := at(new, o.Path)
		switch {
		case !ok:
			changes = append(changes, statusChange(o.Path, Removed, o.Required))
		case o.Required != n.Required:
			changes = append(changes, statusChange(o.Path, Modified, n.Required))
		}
	}
	for _, n := range new {
		if _, ok := at(old, n.Path); !ok {
			changes = append(changes, statusChange(n.Path, Added, n.Required))
		}
	}
	return changes
}

// statusChange is the change ct of the status output path, graded by
// whether it is (or becomes) required.
func statusChange(path string, ct ChangeType, required bool) Change {
	c := newChange("interface.outputs.status["+path+"]", ct, nil, nil)
	c.Classification = PotentialBreaking
	if ct == Added && !required {
		c.Classification = NonBreaking
	}
	if required {
		c.Classification = Breaking
	}
	return c
}

// criticality orders state.dataCriticality.
var criticality = []string{"", "low", "medium", "high"}

// interfaceGuarantees escalates to Breaking, between two revisions of a
// canonical interface, each change that weakens a guarantee every adapter
// owes: a readiness claim removed and dataCriticality lowered. A restore
// the core no longer offers is Breaking in every schema (see
// [classifySchemaChange]).
func interfaceGuarantees(old, new *contract.Contract, changes []Change) []Change {
	if old.Interface == nil || new.Interface == nil {
		return changes
	}
	for i, c := range changes {
		weaker := c.Type == Removed && strings.HasPrefix(c.Path, "readiness.claims[")
		if c.Path == "state.dataCriticality" && old.State != nil && new.State != nil {
			weaker = slices.Index(criticality, new.State.DataCriticality) < slices.Index(criticality, old.State.DataCriticality)
		}
		if weaker {
			changes[i].Classification = Breaking
			changes[i].Reason = c.Path + " " + c.Type.String() + ": a guarantee of the interface is weakened, and every adapter and consumer relies on it"
		}
	}
	return changes
}

// restoreRemoved reports whether path is an entry of the restores a
// configuration schema offers (schemax.RestoreKeyword) going away.
func restoreRemoved(path string, ct ChangeType) bool {
	return ct == Removed && strings.HasSuffix(indexRe.ReplaceAllString(path, ""), "."+schemax.RestoreKeyword)
}
