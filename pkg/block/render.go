package block

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// Renderer renders the objects a block's adapter writes for values. An
// error that is a *refusal.Refusal is the block's fault and fails the check
// that rendered; any other is "could not render", which leaves it not run.
type Renderer interface {
	Render(ctx context.Context, b Block, values map[string]any) ([]Object, error)
}

// ErrNotRendered is what a Renderer answers for a block it renders nothing
// for here (a kind it does not render, an offering whose producer it does
// not host): the same as no renderer, so a plan carries no render and the
// checks that render do not run.
var ErrNotRendered = errors.New("nothing renders this block here")

// Applier dry-runs applying next over current against a cluster: changed
// says the apply would change something. Errors read as Renderer's do.
type Applier interface {
	DryRun(ctx context.Context, current, next []Object) (changed bool, err error)
}

// Sandbox starts a test instance of a block with values, deleted once
// expires has passed, and answers the operation that starts it.
type Sandbox interface {
	Start(ctx context.Context, b Block, values map[string]any, expires time.Time) (operation string, err error)
}

// TestOptions are what a test run asks beyond the suite: a sandbox
// instance, started under Approval.
type TestOptions struct {
	Sandbox  bool
	Approval Approval
	// Live runs an adapter's live leg (D15) with the caller's own kube
	// credentials; nil runs none.
	Live *LiveTest
}

// LiveTest is what an adapter's live leg provisions with: the platform
// values of the binding <offering>@<environment> names, or Values, and the
// namespace a namespaced composite lands in ("" is default).
type LiveTest struct {
	Binding   string
	Values    map[string]any
	Namespace string
}

// SandboxResult is the sandbox instance a test started: its operation and
// when it expires, why none was started (Why, when nothing could tell) or
// the refusals that stopped it.
type SandboxResult struct {
	Operation string            `json:"operation,omitempty"`
	Expires   string            `json:"expires,omitempty"`
	Why       string            `json:"why,omitempty"`
	Refusals  []refusal.Refusal `json:"refusals,omitempty"`
}

// SandboxTTL is how long a sandbox instance lives.
// ponytail: one lifetime for every sandbox; a flag when a person needs another.
const SandboxTTL = 2 * time.Hour

// AnnotationDeletionPolicy is the annotation that says what deleting an
// object Pacto writes does to its data (Orphan or Delete).
const AnnotationDeletionPolicy = "pacto.trianalab.io/deletion-policy"

// redacted replaces every secret value a render shows.
const redacted = "<redacted: secret reference>"

// scrubRender is objs with every secret value replaced: a Secret's data and
// stringData, and every field a writeOnly parameter of b, or one under a
// writeOnly object, sets. objs is not changed.
func scrubRender(b Block, objs []Object) []Object {
	var out []Object
	data, _ := json.Marshal(objs) // unstructured JSON; marshalling cannot fail
	_ = json.Unmarshal(data, &out)
	var secret [][]string
	spec := specOf(b.Kind)
	for _, p := range leafParams(b.Params) {
		if bound, ok := bindingOf(spec, b, p.path); ok && p.writeOnly {
			secret = append(secret, Segments(bound))
		}
	}
	for _, o := range out {
		scrubSecrets(o)
		for _, segs := range secret {
			redact(o, segs)
		}
	}
	return out
}

// scrubSecrets redacts the data and stringData of every Secret in v, at any
// depth: a Secret inside a provider-kubernetes Object's manifest or a List's
// items is a Secret too.
func scrubSecrets(v any) {
	switch x := v.(type) {
	case map[string]any:
		if x["kind"] == "Secret" {
			for _, field := range []string{"data", "stringData"} {
				if m, ok := x[field].(map[string]any); ok {
					for key := range m {
						m[key] = redacted
					}
				}
			}
		}
		for _, child := range x {
			scrubSecrets(child)
		}
	case []any:
		for _, child := range x {
			scrubSecrets(child)
		}
	}
}

// redact replaces the value at segs in node, when node holds one.
func redact(node any, segs []string) {
	parent, last, ok := walkTo(node, segs)
	if !ok {
		return
	}
	switch p := parent.(type) {
	case map[string]any:
		p[last] = redacted
	case []any:
		i, _ := strconv.Atoi(last) // walkTo checked the index
		p[i] = redacted
	}
}

// valueAt is the value at segs in node, false when node holds none.
func valueAt(node any, segs []string) (any, bool) {
	parent, last, ok := walkTo(node, segs)
	if !ok {
		return nil, false
	}
	if p, isMap := parent.(map[string]any); isMap {
		return p[last], true
	}
	i, _ := strconv.Atoi(last)
	return parent.([]any)[i], true
}

// walkTo is the container of the last segment of segs in node and that
// segment, false when node holds no value there.
func walkTo(node any, segs []string) (any, string, bool) {
	if len(segs) == 0 {
		return nil, "", false
	}
	for i, seg := range segs {
		next, has := child(node, seg)
		if !has {
			return nil, "", false
		}
		if i < len(segs)-1 {
			node = next
		}
	}
	return node, segs[len(segs)-1], true
}

// child is the value node holds at one segment: a key of a map or an index
// of a list.
func child(node any, seg string) (any, bool) {
	switch n := node.(type) {
	case map[string]any:
		v, has := n[seg]
		return v, has
	case []any:
		if i, err := strconv.Atoi(seg); err == nil && i >= 0 && i < len(n) {
			return n[i], true
		}
	}
	return nil, false
}

// bindingOf is the field parameter p of b sets under spec, false when none.
func bindingOf(spec KindSpec, b Block, p string) (string, bool) {
	if spec.Bindings == nil {
		return "", false
	}
	return spec.Bindings(b, p)
}

// defaultValues is the values b's parameter defaults set.
func defaultValues(b Block) map[string]any {
	out := map[string]any{}
	for _, p := range leafParams(b.Params) {
		if d, has := p.node["default"]; has {
			out = withValue(out, p.path, d)
		}
	}
	return out
}

// withValue is a copy of values with the dotted parameter path set to v.
func withValue(values map[string]any, path string, v any) map[string]any {
	var out map[string]any
	data, _ := json.Marshal(values) // plain values; marshalling cannot fail
	_ = json.Unmarshal(data, &out)
	if out == nil {
		out = map[string]any{}
	}
	node := out
	keys := strings.Split(path, ".")
	for _, k := range keys[:len(keys)-1] {
		child, ok := node[k].(map[string]any)
		if !ok {
			child = map[string]any{}
			node[k] = child
		}
		node = child
	}
	node[keys[len(keys)-1]] = v
	return out
}

// samples are the values a render tries for a parameter: its minimum,
// default and maximum, or its enum's first, default and last, each once.
func samples(node map[string]any) []any {
	var out []any
	add := func(v any, has bool) {
		if has && !slices.ContainsFunc(out, func(o any) bool { return same(o, v) }) {
			out = append(out, v)
		}
	}
	d, hasDefault := node["default"]
	if e, _ := node["enum"].([]any); len(e) > 0 {
		add(e[0], true)
		add(d, hasDefault)
		add(e[len(e)-1], true)
		return out
	}
	lo, hasMin := node["minimum"]
	hi, hasMax := node["maximum"]
	add(lo, hasMin)
	add(d, hasDefault)
	add(hi, hasMax)
	return out
}

// written is the objects of objs Pacto writes: those whose kind
// spec.Writes lists, every one when the row lists none yet, except an
// object another object owns (an ownerReference), which its owner's
// controller writes.
func written(spec KindSpec, objs []Object) []Object {
	var out []Object
	for _, o := range objs {
		meta, _ := o["metadata"].(map[string]any)
		if owners, _ := meta["ownerReferences"].([]any); len(owners) > 0 {
			continue
		}
		if len(spec.Writes) == 0 {
			out = append(out, o)
			continue
		}
		api, _ := o["apiVersion"].(string)
		group, version, found := strings.Cut(api, "/")
		if !found {
			group, version = "", api
		}
		if slices.Contains(spec.Writes, GVK{group, version, fmt.Sprint(o["kind"])}) {
			out = append(out, o)
		}
	}
	return out
}

// blockLabels are the labels that name b on every object written for it;
// the service and environment labels are the adapter's to set where it
// applies.
func blockLabels(b Block) map[string]string {
	return map[string]string{LabelManagedBy: ManagedBy, LabelBlock: b.Name, LabelBlockVersion: b.Version}
}

// renderOf is p's render: the objects its planner rendered itself (a
// placement's), else the kernel's render of its draft.
func (k *Kernel) renderOf(ctx context.Context, p Plan) ([]Object, []refusal.Refusal) {
	if p.Render != nil {
		return p.Render, nil
	}
	return k.render(ctx, draftOf(p))
}

// render is the scrubbed render of draft at its defaults, nil with no
// renderer; a render that fails is a refusal, since whether the objects
// carry their labels is then unknown.
func (k *Kernel) render(ctx context.Context, draft Block) ([]Object, []refusal.Refusal) {
	if k.o.Renderer == nil {
		return nil, nil
	}
	objs, err := k.o.Renderer.Render(ctx, draft, defaultValues(draft))
	if errors.Is(err, ErrNotRendered) {
		return nil, nil
	}
	if err != nil {
		if r, ok := refusal.As(err); ok {
			return nil, []refusal.Refusal{*r}
		}
		return nil, []refusal.Refusal{*refusal.New(refusal.ClusterUnreachable, "render", "the test render of the "+draft.Name+" block could not be made ("+err.Error()+
			"), so whether every object carries its labels is unknown")}
	}
	return scrubRender(draft, objs), nil
}

// sandbox starts the sandbox instance a test asked for: an agent starts one
// only when every producer of b declares it costs nothing (an unknown cost
// is a cost), and with no sandbox configured none starts.
func (k *Kernel) sandbox(ctx context.Context, b Block, a Approval) *SandboxResult {
	if a.Agent && !costsNothing(b) {
		return &SandboxResult{Refusals: []refusal.Refusal{*refusal.New(refusal.AgentsMayNotApprove, "sandbox", "a sandbox instance of "+b.Ref.String()+
			" may cost money, since not every producer of it declares cost: none: a person starts it")}}
	}
	if k.o.Sandbox == nil {
		return &SandboxResult{Why: "no sandbox is configured, so no test instance was started"}
	}
	expires := time.Now().Add(SandboxTTL).UTC()
	op, err := k.o.Sandbox.Start(ctx, b, defaultValues(b), expires)
	if err != nil {
		if r, ok := refusal.As(err); ok {
			return &SandboxResult{Refusals: []refusal.Refusal{*r}}
		}
		return &SandboxResult{Why: "starting a sandbox instance: " + err.Error()}
	}
	return &SandboxResult{Operation: op, Expires: expires.Format(time.RFC3339)}
}

// costsNothing is whether b names producers and each declares cost: none.
func costsNothing(b Block) bool {
	n := 0
	for _, q := range b.Requires {
		if q.Kind != RequirementProducer && q.Kind != string(KindAdapter) {
			continue
		}
		if q.Cost != CostNone {
			return false
		}
		n++
	}
	return n > 0
}

// CostNone is the cost a producer declares when its instances cost nothing.
const CostNone = "none"

// privilegedOutside is the refusal of a privileged field bound reads got
// outside the values p fixes, nil when it is inside, unset or not
// privileged.
func privilegedOutside(p param, bound string, got any) *refusal.Refusal {
	values := fixed(p.node)
	if got == nil || !schemax.Privileged(bound, producer.Privileged()) || values == nil || slices.ContainsFunc(values, func(v any) bool { return same(v, got) }) {
		return nil
	}
	return refusal.New(refusal.TierNotTunable, "parameters."+p.path, fmt.Sprintf("the render sets %s, a field that grants access, to %v, outside the values parameter %s approves", bound, got, p.path))
}

// same is whether two values read alike: a render's 10 and a schema's 10.0
// are one value.
func same(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

// noRenderer is why a check that renders did not run.
const noRenderer = "no renderer is configured for this kind, so nothing was rendered"

// portErr reads a port's error: nil decides nothing, a refusal fails the
// check, any other leaves it not run, saying what could not be done.
func portErr(err error, doing string) (verdict, why string, out []refusal.Refusal) {
	if err == nil {
		return "", "", nil
	}
	if r, ok := refusal.As(err); ok {
		return VerdictFailed, "", []refusal.Refusal{*r}
	}
	return VerdictNotRun, doing + ": " + err.Error(), nil
}

// firstValue is the value at segs of the first object of objs that holds
// one, nil when none does.
func firstValue(objs []Object, segs []string) any {
	for _, o := range objs {
		if v, ok := valueAt(o, segs); ok {
			return v
		}
	}
	return nil
}

// renderCheck (11): every parameter renders at its minimum, default and
// maximum, the field it binds to changes with it, and a privileged field
// never leaves the values its parameter approves. A parameter that binds to
// none is check 2's.
func renderCheck(ctx context.Context, k *Kernel, b Block) (string, string, []refusal.Refusal) {
	if k.o.Renderer == nil {
		return VerdictNotRun, noRenderer, nil
	}
	spec, base := specOf(b.Kind), defaultValues(b)
	var out []refusal.Refusal
	for _, p := range leafParams(b.Params) {
		bound, ok := bindingOf(spec, b, p.path)
		if !ok {
			continue
		}
		var got []any
		for _, v := range samples(p.node) {
			objs, err := k.o.Renderer.Render(ctx, b, withValue(base, p.path, v))
			if verdict, why, refs := portErr(err, "rendering "+b.Ref.String()); verdict != "" {
				return verdict, why, refs
			}
			value := firstValue(objs, Segments(bound))
			if r := privilegedOutside(p, bound, value); r != nil {
				out = append(out, *r)
			}
			got = append(got, value)
		}
		if len(got) > 1 && !slices.ContainsFunc(got[1:], func(v any) bool { return !same(v, got[0]) }) {
			out = append(out, *refusal.New(refusal.ParameterNotDeclared, "parameters."+p.path,
				fmt.Sprintf("parameter %s changes nothing in the render: %s stays %v at every value tried", p.path, bound, got[0])))
		}
	}
	return "", "", out
}

// applies is why the checks that apply b do not run: n/a for a kind no
// adapter applies, not run without a renderer or an applier.
func applies(k *Kernel, b Block) (verdict, why string) {
	switch {
	case specOf(b.Kind).Adapter == "none":
		return VerdictNotApplicable, "no adapter applies a " + string(b.Kind) + " block"
	case k.o.Renderer == nil:
		return VerdictNotRun, noRenderer
	case k.o.Applier == nil:
		return VerdictNotRun, "no applier is configured to dry-run the render"
	}
	return "", ""
}

// reapplyCheck (12): applying the render of b's defaults over itself
// changes nothing.
func reapplyCheck(ctx context.Context, k *Kernel, b Block) (string, string, []refusal.Refusal) {
	if verdict, why := applies(k, b); verdict != "" {
		return verdict, why, nil
	}
	var renders [2][]Object
	for i := range renders {
		objs, err := k.o.Renderer.Render(ctx, b, defaultValues(b))
		if verdict, why, refs := portErr(err, "rendering "+b.Ref.String()); verdict != "" {
			return verdict, why, refs
		}
		renders[i] = objs
	}
	changed, err := k.o.Applier.DryRun(ctx, renders[0], renders[1])
	if verdict, why, refs := portErr(err, "dry-running "+b.Ref.String()); verdict != "" {
		return verdict, why, refs
	}
	if changed {
		return "", "", []refusal.Refusal{*refusal.New(refusal.ContractInvalid, "render", "applying "+b.Ref.String()+" again changes its objects: its render is not stable")}
	}
	return "", "", nil
}

// rollbackCheck (13): b's render rolls back to the version before it and
// forward again, as the dry run accepts; a first version has nothing to
// roll back to.
func rollbackCheck(ctx context.Context, k *Kernel, b Block) (string, string, []refusal.Refusal) {
	if verdict, why := applies(k, b); verdict != "" {
		return verdict, why, nil
	}
	if k.o.Registry == nil {
		return VerdictNotRun, "no registry is configured to read the version before", nil
	}
	prev, err := k.o.Registry.Previous(ctx, Ref{Repo: b.Ref.Repo, Version: b.Version})
	if err != nil {
		return VerdictNotRun, "reading the version before " + b.Ref.String() + ": " + err.Error(), nil
	}
	if prev.Digest == "" {
		return VerdictNotApplicable, b.Ref.String() + " is the first version, with nothing to roll back to", nil
	}
	old, rerr := k.resolve(ctx, prev)
	if rerr != nil {
		return VerdictNotRun, "the version before could not be read", []refusal.Refusal{*rerr}
	}
	var renders [2][]Object
	for i, blk := range []Block{b, old} {
		objs, err := k.o.Renderer.Render(ctx, blk, defaultValues(blk))
		if verdict, why, refs := portErr(err, "rendering "+blk.Ref.String()); verdict != "" {
			return verdict, why, refs
		}
		renders[i] = objs
	}
	for _, step := range [][2][]Object{{renders[0], renders[1]}, {renders[1], renders[0]}} {
		_, err := k.o.Applier.DryRun(ctx, step[0], step[1])
		if verdict, why, refs := portErr(err, "dry-running the rollback of "+b.Ref.String()); verdict != "" {
			return verdict, why, refs
		}
	}
	return "", "", nil
}

// labelsCheck (14): every object the render of b's defaults writes carries
// the block's labels and says what deleting it does to its data.
func labelsCheck(ctx context.Context, k *Kernel, b Block) (string, string, []refusal.Refusal) {
	if k.o.Renderer == nil {
		return VerdictNotRun, noRenderer, nil
	}
	objs, err := k.o.Renderer.Render(ctx, b, defaultValues(b))
	if verdict, why, refs := portErr(err, "rendering "+b.Ref.String()); verdict != "" {
		return verdict, why, refs
	}
	objs = written(specOf(b.Kind), objs)
	out := CheckLabels(objs, blockLabels(b))
	for _, o := range objs {
		meta, _ := o["metadata"].(map[string]any)
		annotations, _ := meta["annotations"].(map[string]any)
		if policy, _ := annotations[AnnotationDeletionPolicy].(string); policy == "" {
			at := fmt.Sprintf("%v/%v/%v", o["kind"], meta["namespace"], meta["name"])
			out = append(out, *refusal.New(refusal.ObjectNotLabeled, at, "The object "+at+" lacks the annotation "+AnnotationDeletionPolicy+", so what deleting it does to its data is unknown"))
		}
	}
	return "", "", out
}
