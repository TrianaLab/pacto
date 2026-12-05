package impact

import (
	"cmp"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/finding"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// PortabilityImpact is what a change does to the portability of consumers
// of a canonical interface (D12): on an implementing offering, each binding
// path whose adapter changes with the live resources it holds, and a line
// per consumer configuration that is not portable or that the rebinding
// reaches; on an adapter, a line per consumer that sets an extension field
// the change narrows or removes; on the removal of an offering accepted
// from an inferred one, the canonical offering its consumers move to.
// Consumers are read through the fleet's interface resolver, so an
// interface reference the platform map resolves to the offering counts.
type PortabilityImpact struct {
	Offering string            `json:"offering,omitempty" doc:"The implementing offering the change is about, or whose adapter it is"`
	MovesTo  string            `json:"movesTo,omitempty" doc:"On the removal of an offering accepted from an inferred one: the canonical offering its consumers move to"`
	Rebinds  []Rebind          `json:"rebinds,omitempty"`
	Lines    []PortabilityLine `json:"lines,omitempty"`
}

// Rebind is one producers.yaml path whose adapter the change replaces, and
// the live resources it holds there: rebinding over one is breaking, since
// an existing resource keeps its adapter until a person moves it.
type Rebind struct {
	At   string                     `json:"at" doc:"The producers.yaml path that binds the adapter"`
	From string                     `json:"from,omitempty"`
	To   string                     `json:"to,omitempty"`
	Live []fleet.ProvisioningStatus `json:"live,omitempty" doc:"The live resources (requested, provisioning or ready) the old adapter holds there"`
}

// PortabilityLine is one consumer configuration the change reaches: the
// code (EXTENSION_NOT_APPLIED and ADAPTER_PARTIAL_COVERAGE are warnings),
// whether it breaks that consumer, and why.
type PortabilityLine struct {
	Code          string `json:"code" enum:"OFFERING_NOT_PORTABLE,EXTENSION_NOT_PORTABLE,EXTENSION_NOT_APPLIED,ADAPTER_PARTIAL_COVERAGE"`
	Consumer      string `json:"consumer" doc:"The consumer's service key"`
	Configuration string `json:"configuration"`
	Breaking      bool   `json:"breaking,omitempty"`
	Message       string `json:"message"`
}

// portabilityOf is the portability section of the change old to new (each
// read with its bundle files), nil for a contract that is neither an
// implementing offering nor an adapter. It may make res BREAKING: a
// rebinding over live resources, or a narrowed extension a consumer sets.
func portabilityOf(q *fleet.Query, new *contract.Contract, oldFS, newFS fs.FS, res *Result) *PortabilityImpact {
	im := new.Service.Implements
	switch {
	case im != nil && im.Adapter != "":
		return adapterNarrowing(q, im.Adapter, res)
	case im != nil && new.Service.Offering != "":
		return offeringRebinding(q, new.Service.Offering, oldFS, newFS, res)
	}
	return nil
}

// offeringRebinding is the section of a change of offering whose producers
// file goes from the one in oldFS to the one in newFS.
func offeringRebinding(q *fleet.Query, offering string, oldFS, newFS fs.FS, res *Result) *PortabilityImpact {
	out := &PortabilityImpact{Offering: offering}
	consumers := q.OfferingConsumers(offering)
	for _, c := range consumers {
		for _, r := range c.Reasons {
			out.add(PortabilityLine{Code: r.Code, Consumer: c.Consumer.Key, Configuration: c.Configuration, Message: r.Message})
		}
	}
	olds, news := bindingIn(oldFS).AdapterRefs(), bindingIn(newFS).AdapterRefs()
	live := liveResources(q, offering)
	for _, at := range slices.Sorted(maps.Keys(union(olds, news))) {
		from, to := olds[at], news[at]
		if sameAdapter(from, to) {
			continue
		}
		env, class := bindingPlace(at)
		r := Rebind{At: at, From: from, To: to, Live: liveIn(live, env, news)}
		out.Rebinds = append(out.Rebinds, r)
		if len(r.Live) > 0 {
			res.BreakingChanges = append(res.BreakingChanges, diff.Change{Path: "producers.yaml " + at, Type: diff.Modified, OldValue: from, NewValue: to,
				Classification: diff.Breaking, Reason: "it rebinds " + at + " over " + strconv.Itoa(len(r.Live)) +
					" live resources: each keeps its adapter until a person moves it in a provision Operation"})
		}
		for _, c := range consumers {
			if reaches(c, env) {
				out.rebound(q, c, class, from, to)
			}
		}
	}
	res.reclassify()
	return out
}

// rebound adds what moving the class (every class when "") of c from the
// adapter from to the adapter to does: extensions set for from are dropped
// there, a class to does not serve loses coverage, and output keys only
// from writes stop being written.
func (p *PortabilityImpact) rebound(q *fleet.Query, c fleet.ConfigurationPortability, class, from, to string) {
	values := consumerValues(q, c)
	set, _ := values[schemax.ClassProperty].(string)
	if class != "" && set != class {
		return
	}
	was, _ := q.BoundAdapter(from)
	is, read := q.BoundAdapter(to)
	line := func(code string, breaking bool, msg string) {
		p.add(PortabilityLine{Code: code, Consumer: c.Consumer.Key, Configuration: c.Configuration, Breaking: breaking, Message: msg})
	}
	if ext, _ := values[schemax.ExtensionsProperty].(map[string]any); was.Key != "" && was.Key != is.Key && ext[was.Key] != nil {
		line(string(finding.CodeExtensionNotApplied), false, "it sets extensions of adapter "+was.Key+", which the rebinding drops: "+to+" does not read them")
	}
	if read && set != "" && !slices.Contains(is.Classes, set) {
		line(string(finding.CodeAdapterPartialCoverage), false, "class "+set+" is not one the new adapter "+is.Key+" serves ("+strings.Join(is.Classes, ", ")+")")
	}
	for _, r := range c.Reasons {
		if was.Key != "" && was.Key != is.Key && r.Field == "workloads" && strings.Contains(r.Message, "adapter "+was.Key+" writes") {
			line(r.Code, true, r.Message+"; the new adapter does not write them")
		}
	}
}

// adapterNarrowing is the section of a change of the adapter key: an
// extension field the change narrows or removes breaks only the consumers
// that set it (D12), so such a change is BREAKING when one does and
// NON_BREAKING when none does.
func adapterNarrowing(q *fleet.Query, key string, res *Result) *PortabilityImpact {
	narrowed := map[string]bool{}
	for _, ch := range slices.Concat(res.BreakingChanges, res.PotentiallyBreakingChanges) {
		if f := extensionField(ch); f != "" {
			narrowed[f] = true
		}
	}
	if len(narrowed) == 0 {
		return nil
	}
	out := &PortabilityImpact{}
	users := map[string]int{}
	for _, offering := range offeringsBinding(q, key) {
		out.Offering = offering
		for _, c := range q.OfferingConsumers(offering) {
			ext, _ := consumerValues(q, c)[schemax.ExtensionsProperty].(map[string]any)
			set, _ := ext[key].(map[string]any)
			for _, f := range slices.Sorted(maps.Keys(set)) {
				if narrowed[f] {
					users[f]++
					out.add(PortabilityLine{Code: string(finding.CodeExtensionNotPortable), Consumer: c.Consumer.Key, Configuration: c.Configuration, Breaking: true,
						Message: "it sets extensions." + key + "." + f + ", which the change narrows or removes"})
				}
			}
		}
	}
	var breaking, potential []diff.Change
	for _, ch := range slices.Concat(res.BreakingChanges, res.PotentiallyBreakingChanges) {
		f := extensionField(ch)
		switch {
		case f == "" && ch.Classification == diff.Breaking:
			breaking = append(breaking, ch)
		case f == "":
			potential = append(potential, ch)
		case users[f] > 0:
			ch.Classification, ch.Reason = diff.Breaking, ch.Reason+"; "+strconv.Itoa(users[f])+" consumer configurations set it"
			breaking = append(breaking, ch)
		default:
			ch.Classification, ch.Reason = diff.NonBreaking, ch.Reason+"; no consumer sets it"
			res.NonBreakingChanges = append(res.NonBreakingChanges, ch)
		}
	}
	res.BreakingChanges, res.PotentiallyBreakingChanges = breaking, potential
	res.reclassify()
	return out
}

// extensionField is the extension field a change of an adapter's
// extensions schema narrows or removes (schema.properties.<field>...), ""
// for any other change or an added field.
func extensionField(ch diff.Change) string {
	rest, ok := strings.CutPrefix(ch.Path, "schema.properties.")
	if !ok || ch.Type == diff.Added && !strings.Contains(rest, ".") {
		return ""
	}
	f, _, _ := strings.Cut(rest, ".")
	return f
}

// offeringsBinding is every offering whose implementation binds an adapter
// of key, sorted.
func offeringsBinding(q *fleet.Query, key string) []string {
	names := map[string]bool{}
	for _, s := range q.SnapshotForSerialization().Services {
		names[s.Offering] = s.Offering != ""
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if im := q.OfferingImplementation(name); names[name] && im != nil && slices.ContainsFunc(im.Adapters, func(a fleet.AdapterBinding) bool { return a.Adapter == key }) {
			out = append(out, name)
		}
	}
	return out
}

// add appends l once.
func (p *PortabilityImpact) add(l PortabilityLine) {
	if !slices.Contains(p.Lines, l) {
		p.Lines = append(p.Lines, l)
	}
}

// reclassify sets r's classification from its change lists, after the
// portability section moved changes between them.
func (r *Result) reclassify() {
	switch {
	case len(r.BreakingChanges) > 0:
		r.Classification = diff.Breaking.String()
	case len(r.PotentiallyBreakingChanges) > 0:
		r.Classification = diff.PotentialBreaking.String()
	case r.Classification == diff.Breaking.String() || r.Classification == diff.PotentialBreaking.String():
		r.Classification = diff.NonBreaking.String()
	}
}

// bindingIn is the producers file fsys holds; none, or one that does not
// read, binds nothing.
func bindingIn(fsys fs.FS) producer.Binding {
	if fsys == nil {
		return producer.Binding{}
	}
	data, _ := fs.ReadFile(fsys, producer.OfferingFile)
	b, _ := producer.ParseBinding(data)
	return b
}

// union is every key of a and b.
func union(a, b map[string]string) map[string]string {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}

// sameAdapter reports whether refs a and b name one adapter repository: a
// new digest of the same adapter is no rebinding.
func sameAdapter(a, b string) bool {
	return block.ParseRef(contract.TrimOCIScheme(a)).Repo == block.ParseRef(contract.TrimOCIScheme(b)).Repo
}

// bindingPlace is the environment ("" for every one) and class ("" for
// every one) the producers.yaml path at binds.
func bindingPlace(at string) (env, class string) {
	parts := strings.Split(at, ".")
	switch {
	case parts[0] == "adapterByClass":
		return "", parts[1]
	case parts[0] == "adapters" && len(parts) == 3:
		return parts[1], ""
	case parts[0] == "adapters":
		return parts[1], parts[3]
	}
	return "", ""
}

// liveResources is every provisioning status of a consumer of offering
// that holds a resource: requested, provisioning or ready.
func liveResources(q *fleet.Query, offering string) []fleet.ProvisioningStatus {
	d, err := q.EntityDetail(fleet.KindOffering, offering)
	if err != nil {
		return nil
	}
	var out []fleet.ProvisioningStatus
	for _, u := range d.Offering.Consumers.Items {
		for _, p := range u.Provisioning {
			switch evidence.ProvisionPhase(p.Phase) {
			case evidence.PhaseRequested, evidence.PhaseProvisioning, evidence.PhaseReady:
				out = append(out, p)
			}
		}
	}
	return out
}

// liveIn is the live resources of env; "" is every environment the new
// binding news does not give an adapter of its own.
func liveIn(live []fleet.ProvisioningStatus, env string, news map[string]string) []fleet.ProvisioningStatus {
	var out []fleet.ProvisioningStatus
	for _, p := range live {
		if p.Environment == env || env == "" && news["adapters."+p.Environment+".ref"] == "" {
			out = append(out, p)
		}
	}
	return out
}

// reaches reports whether a rebinding in env ("" for every environment)
// reaches c: an interface reference resolved there, or a reference to the
// offering, which provisions wherever its consumer does.
func reaches(c fleet.ConfigurationPortability, env string) bool {
	return env == "" || c.Via == fleet.ViaOffering || slices.Contains(c.Environments, env)
}

// consumerValues is the inline values of c's configuration in its consumer's
// current revision.
func consumerValues(q *fleet.Query, c fleet.ConfigurationPortability) map[string]any {
	rev := q.ProviderCurrentRevision(fleet.ServiceKey(c.Consumer.Key))
	if rev == nil || rev.Contract == nil {
		return nil
	}
	for _, cfg := range rev.Contract.Configurations {
		if cfg.Name == c.Configuration {
			return cfg.Values
		}
	}
	return nil
}

// Text is p as the lines pacto impact prints: what consumers move to, each
// rebinding with its live resources and each line with its code; none for
// a nil section.
func (p *PortabilityImpact) Text() []string {
	if p == nil {
		return nil
	}
	out := []string{"Portability of " + p.Offering + ":"}
	if p.MovesTo != "" {
		out = append(out, "  consumers move to the canonical offering "+p.MovesTo)
	}
	for _, r := range p.Rebinds {
		line := "  rebinds " + r.At + ": " + cmp.Or(r.From, "none") + " -> " + cmp.Or(r.To, "none")
		if len(r.Live) > 0 {
			line += ", over " + strconv.Itoa(len(r.Live)) + " live resources (breaking)"
		}
		out = append(out, line)
	}
	for _, l := range p.Lines {
		line := "  [" + l.Code + "] " + l.Consumer + " " + l.Configuration + ": " + l.Message
		if l.Breaking {
			line += " (breaking)"
		}
		out = append(out, line)
	}
	return out
}
