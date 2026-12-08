package delivery

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// keptDeclarations is the newest verified platform map and, by gate block
// name, the newest verified gate block reference: what stays when the
// registry is unreachable or a newer declaration does not verify.
type keptDeclarations struct {
	mu        sync.Mutex
	platform  *block.PlatformMap
	mapDigest string
	gates     map[string]string
	// tags is, by document (ladder, gate/<name>, placement/<name>), the
	// tag of the newest declaration that verified. The pass keeps them in
	// the private state (managedState.DeclarationTags), and loaded says they
	// were read back from it, so a restart forgets none (sec-c p12 F1, F5).
	tags   map[string]string
	loaded bool
}

// older is why a verified declaration of doc, signed for tag, is not used:
// a lower sequence than one verified before, by this promoter or one before
// a restart (the newer tags deleted, so an older declaration reads as the
// newest), or the kept tags could not be read back from the private state;
// "" when it is the newest, which it then remembers (sec-c p12 F1, F5).
func (k *keptDeclarations) older(ctx context.Context, load func(context.Context) (map[string]string, error), doc, tag string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.loaded {
		stored, err := load(ctx)
		if err != nil {
			return string(refusal.DeclarationReplayed) + ": the newest declaration tags kept in " + delivery.PlacementsConfigMap + " could not be read (" + err.Error() + "), so no declaration is taken as newer"
		}
		k.tags, k.loaded = newestTags(k.tags, stored), true
	}
	if last := k.tags[doc]; delivery.TagSeq(tag) < delivery.TagSeq(last) {
		return string(refusal.DeclarationReplayed) + ": it is " + tag + ", older than " + last + " read before: a rollback publishes the old declaration again at a higher number"
	}
	if k.tags == nil {
		k.tags = map[string]string{}
	}
	k.tags[doc] = tag
	return ""
}

// keptTags is the newest tag of each document k verified merged with
// stored, the ones the private state kept.
func (k *keptDeclarations) keptTags(stored map[string]string) map[string]string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return newestTags(stored, k.tags)
}

// newestTags is, by document, the tag of the higher sequence of a and b.
func newestTags(a, b map[string]string) map[string]string {
	out := maps.Clone(a)
	for doc, tag := range b {
		if out == nil {
			out = map[string]string{}
		}
		if delivery.TagSeq(tag) >= delivery.TagSeq(out[doc]) {
			out[doc] = tag
		}
	}
	return out
}

// loadTags reads the declaration tags the private state kept; none with no
// API reader (a reconciler that keeps no state).
func (r *EnvironmentReconciler) loadTags(ctx context.Context) (map[string]string, error) {
	if r.APIReader == nil {
		return nil, nil
	}
	s, err := r.store().readState(ctx)
	return s.DeclarationTags, err
}

// keepMap remembers m, the map of declaration dgst, as the last verified.
func (k *keptDeclarations) keepMap(m *block.PlatformMap, dgst string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.platform, k.mapDigest = m, dgst
}

// lastMap is the last verified map and why it stays after unread, which is
// then said with it; nil and unread when none verified yet.
func (k *keptDeclarations) lastMap(unread string) (*block.PlatformMap, string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.platform == nil {
		return nil, unread
	}
	return k.platform, unread + "; the last verified platform map " + k.mapDigest + " stays and every promotion waits"
}

// gate remembers ref as the last verified declaration of the gate block
// name when ok, and says which one stays after unread otherwise.
func (k *keptDeclarations) gate(name, ref, unread string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if unread == "" {
		if k.gates == nil {
			k.gates = map[string]string{}
		}
		k.gates[name] = ref
		return ""
	}
	if last := k.gates[name]; last != "" && last != ref {
		return unread + "; the last verified gate block " + last + " stays and the step holds"
	}
	return unread
}

// platformReader reads the platform map and the placements published for this installation and verifies them
// under the approver signers, keeping the newest that verified.
type platformReader struct {
	platform    func(context.Context) ([]byte, string, error)
	placements  func(context.Context) (map[string][]byte, error)
	policy      delivery.ClassPolicy
	clusterName string
	kept        *keptDeclarations
	loadTags    func(context.Context) (map[string]string, error)
}

// platformReader is the reconciler's platform map and placements reader, keeping what verified in r.kept.
func (r *EnvironmentReconciler) platformReader() platformReader {
	return platformReader{platform: r.Platform, placements: r.Placements, policy: r.Policy, clusterName: r.ClusterName,
		kept: &r.kept, loadTags: r.loadTags}
}

// readPlatform is the newest platform map a person published, verified
// under the approver signers; nil when none is published or none is read
// (Platform nil). The chart ladder (Ladder) only seeds the installation
// until a map is published: the map is then the one store of the ladders. unread says why a published map is not used: an
// unread map plans no service, since its path is unknown. A map that
// cannot be read or does not verify returns the last one that did, with
// unread said: the cluster keeps hosting its steps, never the chart
// ladder's, while every promotion waits.
func (r platformReader) readPlatform(ctx context.Context) (*block.PlatformMap, string) {
	m, dgst, unread := r.readNewestPlatform(ctx)
	switch {
	case m != nil:
		r.kept.keepMap(m, dgst)
		return m, ""
	case unread != "":
		return r.kept.lastMap(unread)
	}
	return nil, ""
}

// Interfaces is the reader a provision resolves interface references with
// (Cluster.Interfaces): the platform map readPlatform verifies and the
// offerings published under Registry, read through reg, the reader every
// client builds the same way (delivery.RegistryInterfaces).
func (r *EnvironmentReconciler) Interfaces(ctx context.Context, reg delivery.OfferingRegistry) delivery.InterfaceReader {
	m, unread := r.platformReader().readPlatform(ctx)
	return delivery.RegistryInterfaces(m, unread, r.Registry, reg)
}

// readNewestPlatform is readPlatform for the newest declaration alone.
func (r platformReader) readNewestPlatform(ctx context.Context) (m *block.PlatformMap, dgst, unread string) {
	if r.platform == nil {
		return nil, "", ""
	}
	bundle, dgst, err := r.platform(ctx)
	switch {
	case err != nil:
		return nil, "", "the platform map could not be read: " + err.Error()
	case dgst == "":
		return nil, "", ""
	case len(r.policy.Signers) == 0:
		return nil, dgst, "the platform map " + dgst + " is not used: no approver signer is configured to verify it"
	}
	d, err := settings.Verified(bundle, string(block.KindLadder), r.policy)
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	var pm block.PlatformMap
	if err == nil {
		pm, err = block.ParsePlatformMap(values)
	}
	switch {
	case err != nil:
		return nil, dgst, "the platform map " + dgst + " does not verify: " + err.Error()
	case d.Agent:
		return nil, dgst, "the platform map " + dgst + " was published by an agent, and only a person changes it"
	}
	if rs := pm.Check(); len(rs) > 0 {
		return nil, dgst, "the platform map " + dgst + " does not check: " + string(rs[0].Code) + ": " + rs[0].Message
	}
	if why := r.kept.older(ctx, r.loadTags, "ladder", d.Tag); why != "" {
		return nil, dgst, "the platform map " + dgst + " is not used: " + why
	}
	return &pm, dgst, ""
}

// usePlatform reads the platform map into st: its rungs as the ladder the
// cluster hosts when one is used, else why a published one is not, added
// to unread.
func (r platformReader) usePlatform(ctx context.Context, st *placementState, unread []string) []string {
	st.platform, st.platformUnread = r.readPlatform(ctx)
	if st.platform != nil {
		st.ladder = mapRungs(st.platform) // each service follows its own ladder (rungsFor)
	}
	if st.platformUnread != "" {
		unread = append(unread, st.platformUnread)
	}
	return unread
}

// mapRungs is every environment the ladders of m step through, as rungs
// in an order each ladder keeps: a step first seen goes right after the
// step before it on its ladder.
// ponytail: the order serves hosting and Stage order only; each service
// promotes along its own ladder's rungs (rungsFor).
func mapRungs(m *block.PlatformMap) []delivery.LadderRung {
	var names []string
	for _, l := range m.Ladders {
		for i, step := range l.Path {
			if slices.Contains(names, step) {
				continue
			}
			at := 0
			if i > 0 {
				at = slices.Index(names, l.Path[i-1]) + 1
			}
			names = slices.Insert(names, at, step)
		}
	}
	out := make([]delivery.LadderRung, 0, len(names))
	for _, n := range names {
		out = append(out, delivery.LadderRung{Name: n, Source: platformSource, Provenance: delivery.RungDeclared})
	}
	return out
}

// declaredLadder is the declared ladder the view publishes and the seed draft:
// the platform map's steps once one is used, the chart ladder (seeded,
// its rungs) with the platform map it seeds while none is published, and
// nothing while a published map cannot be read and none verified before.
func (st *placementState) declaredLadder(seeded []delivery.LadderRung, ladder []string) ([]delivery.LadderRung, map[string]any) {
	switch {
	case st.platform != nil:
		return mapDeclared(st.platform), nil
	case st.platformUnread != "":
		return nil, nil
	}
	return seeded, seedMap(ladder).Values()
}

// rungNames are the names of rungs, in order.
func rungNames(rungs []delivery.LadderRung) []string {
	out := make([]string, 0, len(rungs))
	for _, r := range rungs {
		out = append(out, r.Name)
	}
	return out
}

// mapDeclared is every step of m's ladders as a rung fed by the step
// before it on that ladder: a step two ladders reach from different steps
// is one rung per upstream, so the rungs that end a ladder are production.
func mapDeclared(m *block.PlatformMap) []delivery.LadderRung {
	var out []delivery.LadderRung
	for _, l := range m.Ladders {
		for i, step := range l.Path {
			rung := delivery.LadderRung{Name: step, Source: platformSource, Provenance: delivery.RungDeclared}
			if i > 0 {
				rung.Upstream = l.Path[i-1]
			}
			if !slices.Contains(out, rung) {
				out = append(out, rung)
			}
		}
	}
	return out
}

// seedMap is the platform map the chart ladder seeds: each rung an
// environment, on one ladder named default.
func seedMap(ladder []string) block.PlatformMap {
	m := block.PlatformMap{Ladders: []block.MapLadder{{Name: "default", Path: ladder}}}
	for _, name := range ladder {
		m.Environments = append(m.Environments, block.MapEnvironment{Name: name})
	}
	return m
}

// withProduction is p with the rungs that end the declared ladder the view
// publishes added to its production environments: the platform map's, or
// the chart seed's until a person publishes one. The readiness gate and
// every production check read it, never the chart value beside a map.
func (r *EnvironmentReconciler) withProduction(ctx context.Context, p delivery.ClassPolicy) delivery.ClassPolicy {
	if r == nil || r.APIReader == nil { // no environments reconciler reads the view
		return p
	}
	prod, _ := r.ladder(ctx)
	p.ProductionEnvironments = slices.Concat(p.ProductionEnvironments, prod)
	return p
}

// platformSource is where a rung of the platform map comes from.
const platformSource = "the platform map in <registry>/pacto-ladder"

// rungsFor is the ladder the service s describes promotes along: the
// installation ladder with no platform map, else the path of the ladder
// the map assigns it, each step fed by the one before. why says why there
// is none, and the service then waits.
func (st *placementState) rungsFor(s contract.Service) ([]delivery.LadderRung, string) {
	switch {
	case st.platformUnread != "":
		return nil, "waiting: " + st.platformUnread
	case st.platform == nil:
		return st.ladder, ""
	}
	l, by := st.platform.LadderOf(block.LadderSubjectOf(s))
	if l.Name == "" {
		return nil, "waiting: no ladder of the platform map applies (" + by + ")"
	}
	out := make([]delivery.LadderRung, 0, len(l.Path))
	for i, step := range l.Path {
		rung := delivery.LadderRung{Name: step, Source: "ladder " + l.Name + " of the platform map (" + by + ")", Provenance: delivery.RungDeclared}
		if i > 0 {
			rung.Upstream = l.Path[i-1]
		}
		out = append(out, rung)
	}
	return out, ""
}

// usePlacements puts the rules of the placements a person published for
// this cluster before the placement policy's in st: each placement whose
// target is a namespace on the member named like this cluster
// (ClusterName) places every service of its environment there, declared.
// A placement that cannot be read, does not verify, was published by an
// agent or names no environment is said in unread and leaves the policy
// step unknown: it might have placed a service elsewhere.
func (r platformReader) usePlacements(ctx context.Context, st *placementState) {
	if r.placements == nil {
		return
	}
	rules, why := r.placementRules(ctx)
	st.policy = append(rules, st.policy...)
	if why != "" {
		st.unread = append(st.unread, why)
		st.unreadSteps[delivery.PlacementFromPolicy] = why
	}
}

// placementRules are the rules of the published placements for this
// cluster, by name, and why any could not be used.
func (r platformReader) placementRules(ctx context.Context) ([]delivery.PlacementRule, string) {
	bundles, err := r.placements(ctx)
	switch {
	case err != nil:
		return nil, "the published placements could not be read: " + err.Error()
	case len(bundles) > 0 && len(r.policy.Signers) == 0:
		return nil, "the published placements are not used: no approver signer is configured to verify them"
	}
	var rules []delivery.PlacementRule
	var why []string
	for _, name := range slices.Sorted(maps.Keys(bundles)) {
		p, err := r.verifiedPlacement(ctx, name, bundles[name])
		switch {
		case err != nil:
			why = append(why, "placement "+name+" is not used: "+err.Error())
		case p.Target.Cluster == r.clusterName && p.Target.Namespace != "":
			rules = append(rules, delivery.PlacementRule{Name: "placement/" + name, Environments: []string{p.Environment}, Namespace: p.Target.Namespace})
		}
	}
	return rules, strings.Join(why, "; ")
}

// verifiedPlacement is the placement name's bundle declares, signed by a
// person the approver signers name, no older than one read before.
func (r platformReader) verifiedPlacement(ctx context.Context, name string, bundle []byte) (block.Placement, error) {
	d, err := settings.Verified(bundle, string(block.KindPlacement), r.policy)
	if err == nil && !d.Agent {
		if why := r.kept.older(ctx, r.loadTags, "placement/"+name, d.Tag); why != "" {
			err = errors.New(why)
		}
	}
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	var p block.Placement
	switch {
	case err != nil:
		return p, err
	case d.Agent:
		return p, errors.New("an agent published it, and only a person places an environment")
	}
	if p, err = block.ParsePlacement(values); err == nil && p.Environment == "" {
		err = errors.New("it names no environment")
	}
	return p, err
}
