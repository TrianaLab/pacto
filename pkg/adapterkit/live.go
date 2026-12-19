package adapterkit

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// LiveCluster is what the live leg reads and writes, with the caller's own
// kube credentials (D15): the cluster's identity, the target's XRD and the
// Compositions that select it, the composite it creates, reads and
// deletes, and the key names (never the values) of a Secret. The kit stays
// Kubernetes-free: the caller adapts its client.
type LiveCluster interface {
	Identity(ctx context.Context) (string, error)
	Target(ctx context.Context, apiVersion, kind string) (xrd map[string]any, compositions map[string]map[string]any, err error)
	Create(ctx context.Context, obj map[string]any) error
	Get(ctx context.Context, apiVersion, kind, namespace, name string) (map[string]any, error)
	Delete(ctx context.Context, apiVersion, kind, namespace, name string) error
	SecretKeys(ctx context.Context, namespace, name string) ([]string, error)
}

// LiveInput is one live run: the interface and the adapter, the
// platform-owned values of the binding (no consumer extension), the
// namespace a namespaced composite lands in, and how long each class may
// take to read Ready, polled every Poll.
type LiveInput struct {
	Interface, Adapter Bundle
	Platform           map[string]any
	Namespace          string
	Poll, Timeout      time.Duration
}

// LiveReport is what the live leg found: ResultPassed or ResultFailed, the
// refusals, the hash of the platform values used, the guarantees it
// verified through a status echo and, for a brownfield adapter (its
// target is no interface's own kind), the target as the cluster held it.
type LiveReport struct {
	Result     string            `json:"result"`
	Refusals   []refusal.Refusal `json:"refusals,omitempty"`
	Platform   string            `json:"platform,omitempty"`
	Verified   []string          `json:"verified,omitempty"`
	Brownfield *Brownfield       `json:"brownfield,omitempty"`
}

// liveEcho is the value the live leg asks a status echo to report back.
const liveEcho = "pacto-live-echo"

// The live test scope: what the chart's composite-writes admission policy
// admits from a person in crossplane.adapter.liveTestGroups, and what the
// Crossplane provider adapter sweeps once it expires. A live test composite
// is named LiveNamePrefix plus its class, labelled LabelLiveTest "true" and
// LabelExpires (UTC, ExpiresLayout) and annotated AnnotationLiveTester with
// the person's own username; the adapter deletes it at its expires or
// LiveTTL after it was created, whichever comes first.
const (
	LiveNamePrefix       = "pacto-live-"
	LabelLiveTest        = "pacto.trianalab.io/live-test"
	LabelExpires         = "pacto.trianalab.io/expires"
	AnnotationLiveTester = "pacto.trianalab.io/live-tester"
	ExpiresLayout        = "20060102T150405Z"
	LiveTTL              = time.Hour
)

// Live runs the live leg (D15): for each class the adapter serves, it
// creates the target composite with the interface's first core-only
// fixture, the class and the platform values, waits for it to read Ready,
// checks the connection Secret's key names, the required status paths and
// each status echo, checks that the composed resourceRefs fall inside the
// adapter's creates, and deletes it. A composite that is refused or never
// reads Ready means the core and the platform values alone do not
// provision it: ExtensionRequired.
func Live(ctx context.Context, c LiveCluster, in LiveInput) LiveReport {
	l := &live{c: c, in: in, rep: LiveReport{Platform: hashOf(in.Platform)}}
	l.run(ctx)
	l.rep.Result = ResultPassed
	if len(l.rep.Refusals) > 0 {
		l.rep.Result, l.rep.Verified = ResultFailed, nil
	}
	return l.rep
}

// live is one live run.
type live struct {
	c        LiveCluster
	in       LiveInput
	ci       *contract.CanonicalInterface
	doc      producer.Binding
	key      string
	xrd      map[string]any
	echoes   map[string]string // status path: the core input it echoes
	verified bool
	rep      LiveReport
}

func (l *live) refuse(code refusal.Code, at, msg string) {
	l.rep.Refusals = append(l.rep.Refusals, *refusal.New(code, at, msg))
}

func (l *live) run(ctx context.Context) {
	if !l.read(ctx) {
		return
	}
	base := map[string]any{}
	if f := Fixtures(l.in.Interface, l.in.Adapter, 0); len(f) > 2 {
		base = f[0].Values // the first core-only fixture; the last two are the extensions and random ones
	}
	core := SchemaFile(l.in.Interface, contract.CoreConfiguration)
	for _, class := range slices.Sorted(maps.Keys(l.doc.Classes)) {
		values := withDefaults(cloneValues(base), core)
		delete(values, schemax.ExtensionsProperty)
		if class != producer.DefaultClass {
			values[schemax.ClassProperty] = class
		}
		l.class(ctx, class, values)
	}
	if l.verified {
		l.rep.Verified = []string{"restore"}
	}
}

// withDefaults sets in values the default of every leaf field of the
// schema doc that values leaves unset, as a provision renders them: the
// composite carries the core a consumer gets with no value of its own.
func withDefaults(values, doc map[string]any) map[string]any {
	for _, p := range schemax.Parameters(doc) {
		if segs := strings.Split(p.Path, "."); p.Default != nil && valueAt(values, segs) == nil {
			setPath(values, segs, p.Default)
		}
	}
	return values
}

// read reads the adapter and the target's XRD, and records a brownfield
// target's hashes; false when nothing can run.
func (l *live) read(ctx context.Context) bool {
	ic, ac := l.in.Interface.Contract, l.in.Adapter.Contract
	doc, err := producer.ParseBinding(l.in.Adapter.Files[AdapterFile])
	if ic == nil || ic.Interface == nil || ac == nil || ac.Service.Implements == nil || err != nil || doc.Target == nil {
		l.refuse(refusal.AdapterInterfaceMismatch, "target", "the adapter names no target of a canonical interface, so nothing can be provisioned")
		return false
	}
	l.ci, l.doc, l.key = ic.Interface, doc, ac.Service.Implements.Adapter
	xrd, comps, err := l.c.Target(ctx, doc.Target.APIVersion, doc.Target.Kind)
	if err != nil || xrd == nil {
		l.refuse(refusal.AdapterInterfaceMismatch, "target", "the cluster serves no XRD of "+doc.Target.APIVersion+" "+doc.Target.Kind+": "+errText(err))
		return false
	}
	l.xrd = xrd
	if doc.Target.APIVersion != l.ci.APIVersion || doc.Target.Kind != l.ci.Kind {
		id, _ := l.c.Identity(ctx)
		served := map[string]map[string]any{}
		for _, name := range doc.Classes {
			if comp, ok := comps[name]; ok {
				served[name] = comp
			}
		}
		bf := BrownfieldOf(id, xrd, served)
		l.rep.Brownfield = &bf
	}
	l.echoes = map[string]string{}
	for _, s := range l.ci.Outputs.Status {
		if s.Echoes != "" {
			l.echoes[cmp.Or(doc.Outputs.Status[s.Path], s.Path)] = s.Echoes
		}
	}
	return true
}

func errText(err error) string {
	if err == nil {
		return "none found"
	}
	return err.Error()
}

// class provisions class with values, judges it and deletes it.
func (l *live) class(ctx context.Context, class string, values map[string]any) {
	at := "classes." + class
	if _, ok := l.echoes[cmp.Or(l.doc.Outputs.Status["restored"], "restored")]; ok && len(schemax.Restores(SchemaFile(l.in.Interface, contract.CoreConfiguration))) > 0 {
		values["restore"] = map[string]any{"snapshot": liveEcho}
	}
	spec, err := Spec(withPlatform(values, l.key, l.in.Platform), l.doc)
	if err != nil {
		l.refuse(refusal.AdapterFieldTargetInvalid, at, err.Error())
		return
	}
	name := LiveNamePrefix + strings.ToLower(class)
	obj := l.composite(name, l.doc.Classes[class], spec)
	ns, _ := obj["metadata"].(map[string]any)["namespace"].(string)
	t := l.doc.Target
	if err := l.c.Create(ctx, obj); err != nil {
		l.refuse(refusal.ExtensionRequired, at, "the cluster refused the composite of class "+class+" with the core and the platform values alone: "+err.Error())
		return
	}
	defer func() { _ = l.c.Delete(context.WithoutCancel(ctx), t.APIVersion, t.Kind, ns, name) }()
	got := l.ready(ctx, ns, name)
	if got == nil {
		l.refuse(refusal.ExtensionRequired, at, "the composite of class "+class+" never read Ready with the core and the platform values alone")
		return
	}
	l.judge(ctx, at, ns, got)
}

// composite is the target composite named name picking the Composition
// comp, with spec, in the run's namespace unless the XRD makes it
// cluster-scoped (a Cluster XRD's then labelled LabelNamespace with the
// run's namespace), labelled into the live test scope; the Composition sits
// where the XRD's API version reads it (spec.crossplane.compositionRef on
// v2, spec.compositionRef on v1).
func (l *live) composite(name, comp string, spec map[string]any) map[string]any {
	spec = maps.Clone(spec)
	ref := map[string]any{"name": comp}
	meta := map[string]any{"name": name, "labels": map[string]any{LabelLiveTest: "true", LabelExpires: time.Now().Add(LiveTTL).UTC().Format(ExpiresLayout)}}
	x := xrdShape(l.xrd)
	if x.legacy {
		spec["compositionRef"] = ref
	} else {
		spec["crossplane"] = map[string]any{"compositionRef": ref}
	}
	switch {
	case x.namespaced(l.doc.Target.Kind):
		meta["namespace"] = cmp.Or(l.in.Namespace, "default")
	case x.scope == "Cluster":
		// The namespace the composite serves, as the adapter labels it.
		meta["labels"].(map[string]any)[LabelNamespace] = cmp.Or(l.in.Namespace, "default")
	}
	return map[string]any{"apiVersion": l.doc.Target.APIVersion, "kind": l.doc.Target.Kind, "metadata": meta, "spec": spec}
}

// shape is what the live leg needs of an XRD: whether its composites keep
// the legacy shape (spec.compositionRef, cluster-scoped, claims), its scope
// and its claim kind.
type shape struct {
	legacy       bool
	scope, claim string
}

// xrdShape reads the shape from the XRD's scope, whatever version it was
// read at (Crossplane serves a v2 XRD at v1 too): LegacyCluster is legacy,
// and so is a v1 XRD that states no scope; a v2 one that states none is
// Namespaced.
func xrdShape(xrd map[string]any) shape {
	spec, _ := xrd["spec"].(map[string]any)
	claims, _ := spec["claimNames"].(map[string]any)
	scope := stringOf(spec["scope"])
	if scope == "" {
		scope = "Namespaced"
		if xrd["apiVersion"] == "apiextensions.crossplane.io/v1" {
			scope = "LegacyCluster"
		}
	}
	return shape{legacy: scope == "LegacyCluster", scope: scope, claim: stringOf(claims["kind"])}
}

// namespaced is whether a composite of kind lives in a namespace: a claim
// always, else a composite of a Namespaced XRD.
func (s shape) namespaced(kind string) bool {
	return kind == s.claim && s.claim != "" || s.scope == "Namespaced"
}

// ready polls the composite until it reads Ready, nil when it never does
// within the timeout.
func (l *live) ready(ctx context.Context, ns, name string) map[string]any {
	deadline := time.Now().Add(cmp.Or(l.in.Timeout, 5*time.Minute))
	for {
		got, err := l.c.Get(ctx, l.doc.Target.APIVersion, l.doc.Target.Kind, ns, name)
		if err == nil && isReady(got) {
			return got
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(cmp.Or(l.in.Poll, 2*time.Second)):
		}
	}
}

// isReady is whether obj's status holds the condition Ready True.
func isReady(obj map[string]any) bool {
	for _, c := range anyList(valueAt(obj, []string{"status", "conditions"})) {
		m, _ := c.(map[string]any)
		if m["type"] == "Ready" && m["status"] == "True" {
			return true
		}
	}
	return false
}

// judge checks the Ready composite got: its connection Secret's key names,
// its required status paths and echoes, and its composed resourceRefs.
func (l *live) judge(ctx context.Context, at, ns string, got map[string]any) {
	status := objectAt(got, "status")
	for _, s := range l.ci.Outputs.Status {
		p := cmp.Or(l.doc.Outputs.Status[s.Path], s.Path)
		v := valueAt(status, strings.Split(p, "."))
		switch {
		case s.Echoes != "" && v == liveEcho:
			l.verified = true
		case s.Required && s.Echoes == "" && v == nil:
			l.refuse(refusal.AdapterOutputMissing, at, "the composite's status does not hold "+p)
		}
	}
	l.keys(ctx, at, ns, got)
	var refs []map[string]any
	for _, r := range slices.Concat(anyList(valueAt(got, []string{"spec", "crossplane", "resourceRefs"})), anyList(valueAt(got, []string{"spec", "resourceRefs"}))) {
		if m, ok := r.(map[string]any); ok {
			refs = append(refs, m)
		}
	}
	connection, _ := l.doc.WorkloadSecret(stringOf(valueAt(got, []string{"metadata", "name"})))
	for _, r := range composedKinds(l.doc, connection, refs) {
		r.Path = at
		l.rep.Refusals = append(l.rep.Refusals, r)
	}
}

// keys checks the key names of got's connection Secret: the one the
// adapter's outputs.secret declares, the Secret Pacto wires to the workload
// whatever status field reports it (vcluster's kubeconfigSecret, cache's
// passwordSecretName). An adapter declaring none is read at its secretName
// status, else its writeConnectionSecretToRef.
func (l *live) keys(ctx context.Context, at, ns string, got map[string]any) {
	if len(l.ci.Outputs.Keys) == 0 {
		return
	}
	name, declared := l.doc.WorkloadSecret(stringOf(valueAt(got, []string{"metadata", "name"})))
	if !declared {
		status := cmp.Or(l.doc.Outputs.Status["secretName"], "secretName")
		name = stringOf(valueAt(got, append([]string{"status"}, strings.Split(status, ".")...)))
	}
	if name == "" {
		name = stringOf(valueAt(got, []string{"spec", "writeConnectionSecretToRef", "name"}))
		ns = cmp.Or(stringOf(valueAt(got, []string{"spec", "writeConnectionSecretToRef", "namespace"})), ns)
	}
	held, err := l.c.SecretKeys(ctx, ns, name)
	if name == "" || err != nil {
		l.refuse(refusal.AdapterOutputMissing, at, "the composite names no connection Secret that could be read: "+errText(err))
		return
	}
	for _, k := range l.ci.Outputs.Keys {
		if want := cmp.Or(l.doc.Outputs.KeyMap[k], k); !slices.Contains(held, want) {
			l.refuse(refusal.AdapterOutputMissing, at, "the connection Secret "+ns+"/"+name+" lacks the key "+want)
		}
	}
}
