package delivery

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MaxProvisionChanges is the most resource changes one provision plan
// carries; a plan with more is refused (refusal.ProvisionTooLarge).
const MaxProvisionChanges = 20

// The actions of a provision change.
const (
	ProvisionCreate  = "create"
	ProvisionUpdate  = "update"
	ProvisionReplace = "replace"
	ProvisionDelete  = "delete"
	// ProvisionRestore is the one change of a restore operation: the
	// resource stays and its offering restores data (ProvisionChange.Restore).
	ProvisionRestore = "restore"
	// ProvisionBackup is the one change of a backup operation: the resource
	// stays and its offering takes a backup now.
	ProvisionBackup = "backup"
	// ProvisionDeleteData is the one change of a delete-data operation:
	// the adapter deletes the objects a retire kept (ProvisionChange.Kept).
	ProvisionDeleteData = "delete-data"
)

// WrapManage is the Wrap of the update that moves a wrapped workload the
// provider adopted read-only to managed.
const WrapManage = "manage"

// The deletion policies of a provisioned resource.
const (
	DeletionOrphan = "Orphan" // the resource's data outlives the delete
	DeletionDelete = "Delete"
)

// ProvisionChange is one resource the running revision of a consumer asks
// the provider's adapter to create, update, replace or delete in one
// environment. It carries no values: it is Operation status, and the values
// travel only on the signed provision intent.
type ProvisionChange struct {
	// +kubebuilder:validation:Enum=create;update;replace;delete;restore;backup;delete-data
	Action string `json:"action" enum:"create,update,replace,delete,restore,backup,delete-data" doc:"What happens to the resource: create, update, replace (a class or contract-tier change), delete, restore (a restore operation's), backup (a backup operation's) or delete-data (a delete-data operation's)"`
	// Kind is the resource kind the provider's adapter last reported for
	// this offering; empty before its first report.
	// +optional
	Kind          string `json:"kind,omitempty" doc:"The resource kind the provider's adapter last reported for this offering; empty before its first report, when the adapter sets it"`
	Namespace     string `json:"namespace" doc:"The namespace of the resource: the Stage's namespace"`
	Name          string `json:"name" doc:"The name of the resource and of its connection Secret"`
	Configuration string `json:"configuration" doc:"The consumer configuration that names the offering"`
	Offering      string `json:"offering" doc:"The offering kind (service.offering of the offering contract)"`
	// +optional
	OfferingRepository string `json:"offeringRepository,omitempty" doc:"The repository of the offering contract"`
	// +optional
	OfferingDigest string `json:"offeringDigest,omitempty" doc:"The offering contract digest the change renders; empty when the reference pins none"`
	// Class is the class the consumer requests; for an offering that
	// implements an interface, the Composition the bound adapter picks for
	// it (its classes entry, the default one for an absent class).
	// +optional
	Class string `json:"class,omitempty" doc:"The class the consumer requests; for an offering that implements an interface, the Composition the bound adapter picks for it"`
	// Adapter is the repository of the adapter the offering binds for this
	// change's environment and class, and AdapterDigest its digest; both
	// empty for an offering that implements no interface, so the plan
	// digests of those are unchanged.
	// +optional
	Adapter string `json:"adapter,omitempty" doc:"The repository of the adapter the offering binds for this environment and class; empty for an offering that implements no interface"`
	// AdapterDigest is the digest of that adapter: an existing resource
	// keeps it until a person approves a move to another adapter.
	// +optional
	AdapterDigest string `json:"adapterDigest,omitempty" doc:"The digest of the adapter the change renders through; an existing resource keeps it until a person approves a move"`
	// DroppedExtensions are the extension keys the consumer sets for
	// adapters not bound in this environment, sorted: the change renders
	// without them (EXTENSION_NOT_APPLIED), so a reviewer sees what the
	// environment does not get.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	DroppedExtensions []string `json:"droppedExtensions,omitempty" maxItems:"16" doc:"The extension keys the consumer sets for adapters not bound in this environment, which the change renders without"`
	// Filled are the values a use's x-pacto-fills wrote from the signed
	// provisioning report of the service it names, by value path: the plan
	// digest covers them, so an intent renders only values a person or the
	// gates approved.
	// +optional
	Filled map[string]string `json:"filled,omitempty" doc:"The values a use filled from the signed report of the service it names, by value path"`
	// Trust are the (cluster, subject) pairs and tenants the planner wrote
	// beside the allow list of what the configuration serves
	// (AdmittedTrust), from the placement of each admitted service: the plan
	// digest covers them, so a cluster move changes the approved claim.
	// +optional
	// +kubebuilder:validation:MaxItems=512
	Trust []IngestTrust `json:"trust,omitempty" maxItems:"512" doc:"The cluster and subject pairs, and their tenants, an ingest trusts from the placement of each admitted service"`
	// PartOf is the head configuration this change is a part of
	// (block.PartsOf), derived from the needs of the revision: it labels
	// the change and never names the resource.
	// +optional
	PartOf string `json:"partOf,omitempty" doc:"The head configuration this change is a part of; empty for a head"`
	// SharedBy are the heads, sorted, of a part two or more heads need: it
	// folds under none of them.
	// +optional
	// +kubebuilder:validation:MaxItems=8
	SharedBy []string `json:"sharedBy,omitempty" maxItems:"8" doc:"The heads, sorted, of a part two or more heads need; it folds under none of them"`
	// +optional
	Fields []string `json:"fields,omitempty" doc:"The changed value paths of an update or replace, sorted; offering when the offering digest changed"`
	// +optional
	Stateful bool `json:"stateful,omitempty" doc:"True when the offering declares stateful state"`
	// +optional
	Destructive bool `json:"destructive,omitempty" doc:"True for a delete, replace or shrink of a stateful offering, or a move to another adapter: a person decides"`
	// +kubebuilder:validation:Enum=Orphan;Delete
	// DeletionPolicy is Orphan for a stateful offering, whose data outlives
	// a delete, and for an offering that adopts a workload that already
	// runs (a wrapped workload or an observed producer), whatever its state
	// type: a removal never deletes what Pacto adopted. Delete otherwise.
	DeletionPolicy string `json:"deletionPolicy" enum:"Orphan,Delete" doc:"Orphan for a stateful offering, whose data outlives a delete, and for one that adopts a workload that already runs, which a removal never deletes; Delete otherwise"`
	// DeletesNamespace is true on a person's retire of an environment
	// created temporary: once the adapter deletes the composite, the
	// promoter deletes the environment's namespace, which Pacto created,
	// with every volume claim in it.
	// +optional
	DeletesNamespace bool `json:"deletesNamespace,omitempty" doc:"True on a person's retire of an environment created temporary: the promoter then deletes the environment's namespace, which Pacto created, with every volume claim in it"`
	// Wrap is manage on the update that moves a wrapped workload from
	// observe-only to managed, planned only once the provider's newest
	// verified report says its render matches what runs.
	// +optional
	// +kubebuilder:validation:Enum=manage
	Wrap string `json:"wrap,omitempty" enum:"manage" doc:"manage on the update that moves a wrapped workload from observe-only to managed, once the provider's newest signed report says its render matches what runs"`
	// Produces is cluster on the change of an environment, whose offering
	// produces a cluster; empty for every other change.
	// +optional
	// +kubebuilder:validation:Enum=cluster
	Produces string `json:"produces,omitempty" enum:"cluster" doc:"cluster on the change of an environment, whose offering produces a cluster; empty for every other change"`
	// Reason says why the change happens when the action alone does not:
	// expired temporary environment on the delete of an expired one.
	// +optional
	Reason string `json:"reason,omitempty" doc:"Why the change happens when the action alone does not, such as expired temporary environment"`
	// Expires is when a sandbox instance's resource is deleted (RFC 3339);
	// empty for every other change, so their plan digests are unchanged.
	// +optional
	Expires string `json:"expires,omitempty" format:"date-time" doc:"When the adapter deletes this sandbox instance's resource (RFC 3339); empty for a resource that does not expire"`
	// RendersOn is where the offering's claims render, from its producers
	// file: workload (the cluster of the consumer's Stage) or control-plane
	// (the hub). Empty for an offering whose producers file names no
	// producer (producer.Binding.NamesProducer), so the plan digests of
	// those are unchanged.
	// +optional
	// +kubebuilder:validation:Enum=workload;control-plane
	RendersOn string `json:"rendersOn,omitempty" enum:"workload,control-plane" doc:"Where the offering's claims render, from its producers file: workload (the cluster of the consumer's Stage) or control-plane (the hub); empty for an offering whose producers file names no producer"`
	// Cluster is the uid of the cluster the change renders on; empty when
	// the offering ships no producers file or Pacto cannot tell the hub.
	// +optional
	Cluster string `json:"cluster,omitempty" doc:"The uid of the cluster the change renders on; empty when the offering ships no producers file or Pacto cannot tell the hub"`
	// Restore is what a restore change brings back; nil on every other
	// change, so their plan digests are unchanged.
	// +optional
	Restore *RestoreParams `json:"restore,omitempty" doc:"What a restore change brings back and where; absent on every other change"`
	// Connection is what the change gives the consumer's workload: the
	// Secret its offering's outputs declare and the keys read from it; nil
	// when they declare none, for a delete and for a restore.
	// +optional
	Connection *Connection `json:"connection,omitempty" doc:"The Secret the offering's outputs declare and the keys the workload reads from it; absent when they declare none"`
	// Replaces lists, on a restore, the objects in the target namespace
	// the restore would replace.
	// +optional
	// +kubebuilder:validation:MaxItems=50
	Replaces []string `json:"replaces,omitempty" doc:"On a restore, the objects in the target namespace it would replace"`
	// Kept lists, as Kind[.group]/name in Namespace, on a delete with
	// deletionPolicy Orphan the objects the resource composed, which the
	// delete keeps on purpose (from the provider's newest report; empty
	// before one), and on a delete-data the objects the retire kept, which
	// it deletes.
	// +optional
	// +kubebuilder:validation:MaxItems=50
	Kept []string `json:"kept,omitempty" maxItems:"50" doc:"On a delete with deletionPolicy Orphan, the objects the resource composed that the delete keeps on purpose; on a delete-data, the objects the retire kept that it deletes. Each is Kind[.group]/name in the namespace"`
}

// ProvisionPlan is the resource changes a consumer's running revision asks
// for in one environment.
type ProvisionPlan struct {
	Environment string `json:"environment" doc:"The environment the changes apply in"`
	// Revision is the consumer contract reference the changes render.
	// +optional
	Revision string `json:"revision,omitempty" doc:"The consumer contract reference the changes render"`
	// +optional
	// +kubebuilder:validation:MaxItems=20
	Changes []ProvisionChange `json:"changes,omitempty" doc:"The resource changes, by configuration"`
	// Unknown says why the changes may be incomplete.
	// +optional
	Unknown []string `json:"unknown,omitempty" doc:"Why the changes may be incomplete; empty when Pacto read both revisions"`
	// Notes are what the plan says beside the changes, never a refusal:
	// each changed configuration whose offering declares nothing it gives
	// the workload (ConnectionOutputsUndeclared).
	// +optional
	// +kubebuilder:validation:MaxItems=20
	Notes []ProvisionNote `json:"notes,omitempty" doc:"What the plan says beside the changes, never a refusal"`
}

// ProvisionNote is one note of a provision plan: a catalog code of family
// info, the configuration it is about, what it says and the next step.
type ProvisionNote struct {
	Code          string `json:"code" doc:"The catalog code, of family info"`
	Configuration string `json:"configuration" doc:"The consumer configuration the note is about"`
	Message       string `json:"message" doc:"What the note says"`
	Next          string `json:"next,omitempty" doc:"The next step"`
}

// ProvisionInput is what PlanProvision reads: the consumer revision that ran
// in Environment before (From, empty for none) and the one running now
// (To), the namespace the resources live in and the operational graph the
// adapter's reports come from.
type ProvisionInput struct {
	Environment, Namespace string
	Service                ServiceRef
	From, To               Revision
	Snapshot               *fleet.FleetSnapshot
	// ReportsUnread is why the provisioning reports were not read in whole
	// ("" when they were): a wrapped workload's switch to managed is then
	// unknown, never silently left out.
	ReportsUnread string
	// Reports are the provisioning reports read beside Snapshot, those it
	// drops included: a use fills from the report of a service whose
	// revision the snapshot does not hold.
	Reports []fleet.RawProvisioning
	// Place is where the Stage's claims can render.
	Place RenderPlace
	// Stage is the Stage the plan provisions for, named in the next step of
	// what a delete keeps; empty for an environment's plan.
	Stage string
}

// RenderPlace is where a provision's claims render: the uid of the cluster
// of the Stage (Cluster) and of the hub it joined (Hub, the same uid on a
// hub; "" when Pacto cannot tell), and the producer packages each cluster
// reports installed, by cluster uid (nil when the inventory was not read,
// which leaves every producer's presence unknown, never installed).
// Package reads the package digest a producer artifact ref declares (its
// spec.package's digest, "" for none); nil when Pacto reads no producer
// artifacts, which leaves a package producer's presence unknown. Unread
// says why the inventory was not read when the reader knows ("" for no
// reason), so the unknown names who can read it. ReadOnPropose says the
// promoter reads what this reader does not (the producer inventory and the
// conformance proofs) once the operation is proposed, so such an unknown's
// next step is to propose (ProposeNext).
type RenderPlace struct {
	Cluster, Hub string
	// Ingest is what the trust of an ingest's allow list reads.
	Ingest        IngestPlace
	Producers     map[string][]block.InstalledProducer
	Package       func(ref string) (string, error)
	Unread        string
	ReadOnPropose bool
}

// ProposeNext is the next step of an unknown the promoter reads once the
// operation is proposed: it never counts as Pass, so the operation is Held
// and a person decides.
const ProposeNext = "propose: the promoter reads the conformance proofs and the producer inventory, and a person accepts what stays unknown"

// unreadNext is the next step of an unknown that comes of what this reader
// did not read: propose when the promoter reads it, else next.
func (p RenderPlace) unreadNext(next string) string {
	if p.ReadOnPropose {
		return ProposeNext
	}
	return next
}

// renderCluster is the uid of the cluster an offering whose claims render
// on rendersOn renders on, "" when Pacto cannot tell.
func (p RenderPlace) renderCluster(rendersOn string) string {
	if rendersOn == producer.RendersOnControlPlane {
		return p.Hub
	}
	return p.Cluster
}

// dnsInvalid is every run of characters a DNS-1123 label does not allow.
var dnsInvalid = regexp.MustCompile(`[^a-z0-9-]+`)

// ResourceName names the resource, and its connection Secret, that one
// configuration of a service asks for in one environment:
// <service>-<configuration>-<environment>, plus an 8-hex hash of
// domain/service when the service has a domain, so two services named alike
// in one namespace never collide. With no domain, a service or
// configuration name holding a dash adds an 8-hex hash of
// service/configuration, so orders-db/main and orders/db-main never render
// one name. A name over 63 characters keeps its first 54 and an 8-hex hash
// of the whole.
func ResourceName(domain, service, configuration, environment string) string {
	label := func(s string) string { return dnsInvalid.ReplaceAllString(strings.ToLower(s), "-") }
	name := strings.Trim(label(service+"-"+configuration+"-"+environment), "-")
	switch {
	case domain != "":
		name += "-" + hex8(domain+"/"+service)
	case strings.Contains(label(service), "-") || strings.Contains(label(configuration), "-"):
		name += "-" + hex8(service+"/"+configuration)
	}
	if len(name) > 63 {
		name = strings.TrimRight(name[:54], "-") + "-" + hex8(name)
	}
	return name
}

// ClusterResourceName names the cluster-scoped resource that stands for the
// resource name (ResourceName) in namespace ns, such as the composite of an
// offering whose XRD is cluster-scoped: <ns>-<name> and an 8-hex hash of
// ns/name, so it stays unique per namespace, service, configuration and
// environment, cut to 54 characters before the hash so it fits a label value
// (Crossplane labels what a composite composes with its name).
func ClusterResourceName(ns, name string) string {
	base := ns + "-" + name
	if len(base) > 54 {
		base = strings.TrimRight(base[:54], "-")
	}
	return base + "-" + hex8(ns+"/"+name)
}

func hex8(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:4])
}

// RunningRevision is the consumer contract reference running in the Stage's
// environment: the contract of the Stage's pointer when Pacto's applier
// moved it (pointerRev is that pointer resolved), else the one revision the
// Pactos of the service labelled with that environment in the Stage's
// namespace evaluated, and none ("") on a Stage whose environment retires.
// Why says why it is unknown: no Pacto, an unevaluated one, or two that
// disagree.
func RunningRevision(stage StageObject, pointerRev Revision, pactos []PactoView) (ref, why string) {
	if _, retiring := stage.Metadata.Annotations[RetiringSinceAnnotation]; retiring {
		return "", "" // nothing runs once the environment retires, so every resource is planned for delete
	}
	if a := stage.Status.Applier; stage.Status.Pointer != "" && (a == nil || a.State == ApplierAdopted || a.State == ApplierUnmanaged) {
		if pointerRev.ContractRef == "" {
			return "", "the revision " + short(stage.Status.Pointer) + " on the Stage names no readable contract: " + cmp.Or(pointerRev.Err, "it was not published by pacto publish")
		}
		return pointerRev.ContractRef, ""
	}
	return labelledRevision(stage, pactos)
}

// labelledRevision is the one contract revision the Pactos of the Stage's
// service labelled with its environment in its namespace evaluated.
func labelledRevision(stage StageObject, pactos []PactoView) (ref, why string) {
	svc, env, ns := stage.Spec.Service.Name, stage.Spec.Environment, stage.Metadata.Namespace
	refs := map[string]bool{}
	for _, p := range pactos {
		if p.Metadata.Namespace != ns || p.Metadata.Labels[EnvironmentLabel] != env || p.Status.Contract == nil || p.Status.Contract.ServiceName != svc {
			continue
		}
		if p.Status.EvaluatedRevision == nil || p.Status.EvaluatedRevision.ContractDigest == "" {
			return "", "Pacto " + ns + "/" + p.Metadata.Name + " of " + svc + " has not evaluated a revision yet"
		}
		// The operator writes resolvedRef with no scheme, by tag or digest; the
		// pointer path names oci://repo@digest refs, and one revision must read
		// the same either way or each spelling raises, and supersedes, its own
		// provision.
		repo := contract.OCIRepository(p.Status.Contract.ResolvedRef)
		refs["oci://"+repo+"@"+p.Status.EvaluatedRevision.ContractDigest] = true
	}
	switch len(refs) {
	case 0:
		return "", "no Pacto of " + svc + " labelled with environment " + env + " in namespace " + ns + " reports an evaluated revision"
	case 1:
		for r := range refs {
			return r, ""
		}
	}
	return "", "the Pactos of " + svc + " in " + env + " disagree on the running revision: " + strings.Join(slices.Sorted(maps.Keys(refs)), ", ")
}

// request is what one configuration asks of an offering in one environment.
type request struct {
	config, offering, provider string
	repo, digest, class        string
	partOf                     string // the claim of a composed offering the configuration is a part of (D3)
	values                     map[string]any
	env                        map[string]string // the configuration's env: the name the workload reads each connection key as
	doc                        any               // the offering's configuration schema, nil when unreadable
	stateful                   bool
	binding                    *producer.Binding // the offering's producers file (its bound adapter's for an implementing offering), nil when it ships none
	// adapter and adapterDigest name the adapter an implementing offering
	// binds for the request, and composition the Composition it picks.
	adapter, adapterDigest, composition string
	ext                                 map[string]any            // the bound adapter's extensions schema
	extKey                              string                    // the bound adapter's key under extensions
	dropped                             []string                  // the consumer's extension keys of adapters not bound here
	status                              map[string]string         // the XR status path of each status value the adapter reports (intentStatus)
	filled                              map[string]string         // the values its uses filled (fillUses), by value path
	serves                              []contract.InterfaceServe // what the canonical interface it implements serves
	trust                               []IngestTrust             // the ingest trust the planner wrote (ingestRequests)
}

// tierAt is the tier of the value at path in r's values: a field under
// extensions.<key> takes the tier the bound adapter's extensions schema
// gives it, any other the offering schema's.
func (r *request) tierAt(path []string) string {
	if len(path) > 2 && path[0] == schemax.ExtensionsProperty && r.ext != nil {
		tier, _ := schemax.TierAt(r.ext, path[2:])
		return tier
	}
	tier, _ := schemax.TierAt(r.doc, path)
	return tier
}

// renderClass is the class a change of r carries: the Composition the
// bound adapter picks, else the class the consumer requests.
func (r *request) renderClass() string {
	if r.adapter != "" {
		return r.composition
	}
	return r.class
}

// moved reports whether cur renders through another adapter than old.
func moved(old, cur *request) bool {
	return old.adapter != cur.adapter || old.adapterDigest != cur.adapterDigest
}

// PlanProvision lists the resource changes the running revision To asks for
// in the environment, against what From asked for: per configuration that
// names an offering by ref, the request is the configuration defaults with
// the environment's values merged over them. A side Pacto cannot read plans
// nothing and says why in Unknown.
func PlanProvision(in ProvisionInput) ProvisionPlan {
	p := ProvisionPlan{Environment: in.Environment, Revision: in.To.ContractRef}
	from, fromUnknown := stageRequests(in.From, in.Service, in.Environment)
	to, toUnknown := stageRequests(in.To, in.Service, in.Environment)
	if p.Unknown = append(fromUnknown, toUnknown...); from == nil || to == nil {
		return p
	}
	// ponytail: the running side reads today's report too, so an unchanged
	// revision plans nothing; a moved endpoint renders with the next change.
	// a use names a service of the consumer's own registry, the domain its reports carry (contract.OCIDomain)
	domain := contract.OCIDomain(in.To.ContractRef)
	fillRequests(from, in.Environment, domain, in.Snapshot, in.Reports)
	p.Unknown = append(p.Unknown, fillRequests(to, in.Environment, domain, in.Snapshot, in.Reports)...)
	ingestPlan(in, from, to)
	fromParts, toParts := partsOf(from), partsOf(to)
	p.Notes = append(p.Notes, nowPartNotes(in, from, fromParts, toParts)...)
	for _, name := range unionKeys(from, to) {
		old, oldSeen := from[name]
		cur, curSeen := to[name]
		if oldSeen && old == nil || curSeen && cur == nil {
			continue
		}
		c, changed := classifyChange(old, cur)
		c.Namespace, c.Name = in.Namespace, ResourceName(in.Service.Domain, in.Service.Name, name, in.Environment)
		if !changed {
			var hold string
			changed, hold = planWrap(in, &c, cmp.Or(cur, old))
			if hold != "" {
				p.Unknown = append(p.Unknown, hold)
			}
		}
		if !changed {
			continue
		}
		side := cmp.Or(to[name], from[name])
		c.Kind = changeKind(in.Snapshot, side.provider)
		if c.Action == ProvisionDelete && c.DeletionPolicy == DeletionOrphan {
			c.Kept = composedOf(in.Snapshot, in.Reports, c.Namespace+"/"+c.Name, in.Environment, name)
			p.Notes = append(p.Notes, keptNote(in, c))
		}
		if b := side.binding; b.NamesProducer() {
			c.RendersOn, c.Cluster = b.RendersOn, in.Place.renderCluster(b.RendersOn)
		}
		p.Notes = append(p.Notes, connect(&c, cur, name, fromParts, toParts)...)
		p.Changes = append(p.Changes, c)
	}
	if n := len(p.Changes); n > MaxProvisionChanges {
		p.Unknown = append(p.Unknown, fmt.Sprintf("%s: %s, at most %d per plan; split the contract's configurations or ask a person to provision them%s",
			refusal.ProvisionTooLarge, words.Count(n, "change", "changes"), MaxProvisionChanges, originHint(in.To.Bundle.Contract.Service.Origin)))
		p.Changes = p.Changes[:MaxProvisionChanges]
	}
	return p
}

// originHint is the ProvisionTooLarge hint for a service created from a
// golden path (the last segment of its origin's repository): another
// service from it holds what does not fit. "" with no origin.
func originHint(o *contract.Origin) string {
	if o == nil {
		return ""
	}
	return "; create another service from the " + path.Base(contract.OCIRepository(o.Ref)) + " golden path"
}

// connect labels c with the head it is a part of (PartOf, SharedBy) in the
// parts of the revision that asks for it (toParts, fromParts for a delete),
// sets the connection c gives the workload of the configuration name, which
// cur asks for (nil for a delete), and is the note it gets when its binding
// reads outputs the offering does not declare. A part gives the workload no
// connection: its keys reach only its head's adapter.
func connect(c *ProvisionChange, cur *request, name string, fromParts, toParts block.PartIndex) []ProvisionNote {
	if cur == nil {
		c.PartOf, c.SharedBy = fromParts.Head[name], fromParts.Shared[name]
		return nil
	}
	if c.PartOf, c.SharedBy = toParts.Head[name], toParts.Shared[name]; isPart(toParts, name) {
		return nil
	}
	c.Connection = connectionOf(cur.binding, c.Name, name, cur.env)
	msg := cur.binding.UndeclaredOutputsNote(name, cur.provider)
	if msg == "" {
		return nil
	}
	e, _ := refusal.Lookup(refusal.ConnectionOutputsUndeclared)
	return []ProvisionNote{{Code: string(e.Code), Configuration: name, Message: msg, Next: e.Next}}
}

// unionKeys is every key of a or b, sorted.
func unionKeys[V any](a, b map[string]V) []string {
	keys := slices.AppendSeq(slices.Collect(maps.Keys(a)), maps.Keys(b))
	slices.Sort(keys)
	return slices.Compact(keys)
}

// provisionRequests is every offering request of rev in env, by
// configuration name: empty for no revision, nil when rev or its values
// cannot be read. A configuration whose ref did not resolve says why in
// unknown and maps to nil, so neither side plans it.
func provisionRequests(rev Revision, env string) (map[string]*request, []string) {
	if rev.Digest == "" && rev.ContractRef == "" {
		return map[string]*request{}, nil
	}
	if rev.Bundle == nil || rev.Bundle.Contract == nil {
		return nil, []string{"the revision " + short(cmp.Or(rev.Digest, rev.ContractRef)) + " could not be read: " + cmp.Or(rev.Err, "no contract")}
	}
	c := *rev.Bundle.Contract
	c.Environments = []contract.Environment{environment(rev, env)} // only env's file is read: another environment's never makes env unknown
	claims, err := contract.ClaimsOf(&c, rev.Bundle.FS)
	if err != nil {
		return nil, []string{err.Error() + " (" + short(rev.Digest) + ")"}
	}
	out, unknown := map[string]*request{}, []string(nil)
	for _, claim := range claims {
		r, ok := rev.ConfigRefs[claim.Configuration]
		if !ok {
			continue
		}
		req, why := renderRequest(claim, r, env)
		if req != nil {
			interfacePorts(req.values, req.doc, c.Interfaces)
			req.partOf = partOfConfig(c.Configurations, claim.Configuration)
		}
		if why != "" {
			unknown = append(unknown, why)
		}
		if req != nil || why != "" {
			out[claim.Configuration] = req // nil when unknown: left out on both sides
		}
	}
	routeBackends(out, c.Service.Domain, c.Service.Name, env)
	return out, unknown
}

// partOfConfig is the partOf of the configuration name of cfgs.
func partOfConfig(cfgs []contract.Configuration, name string) string {
	if i := slices.IndexFunc(cfgs, func(c contract.Configuration) bool { return c.Name == name }); i >= 0 {
		return cfgs[i].PartOf
	}
	return ""
}

// stageRequests is provisionRequests of rev with each part route's backend
// naming its head as the plan names the head's resource: by the Stage's
// service identity svc, which may name another domain than the contract.
func stageRequests(rev Revision, svc ServiceRef, env string) (map[string]*request, []string) {
	reqs, unknown := provisionRequests(rev, env)
	routeBackends(reqs, svc.Domain, svc.Name, env)
	return reqs, unknown
}

// routeBackends sets, in each route a serves[].route of another request of
// reqs names (a part route), backend: the head's claim, the served name and
// its port, which also replaces the port the route's x-pacto-interface
// sibling would derive. The flow is one-way, from head to route. A route
// backend (an object) a consumer wrote itself is dropped: only Pacto sets
// it, so a route never selects another configuration's Service by hand.
func routeBackends(reqs map[string]*request, domain, service, env string) {
	for _, r := range reqs {
		if r == nil {
			continue
		}
		if _, written := r.values[schemax.BackendProperty].(map[string]any); written {
			delete(r.values, schemax.BackendProperty) // a use named backend is a string and stays
		}
	}
	for _, head := range slices.Sorted(maps.Keys(reqs)) {
		h := reqs[head]
		if h == nil {
			continue
		}
		for _, s := range h.serves {
			name, _ := leaf(h.values, s.Route).(string)
			r := reqs[name]
			if s.Route == "" || r == nil || name == head {
				continue
			}
			r.values[schemax.BackendProperty] = map[string]any{"claim": ResourceName(domain, service, head, env), "serves": s.Name, "port": s.Port}
			for _, sibling := range schemax.InterfaceSiblings(r.doc) {
				r.values[sibling] = s.Port
			}
		}
	}
}

// environment is the entry of rev's contract for env: the one it declares,
// else one with no values file.
func environment(rev Revision, env string) contract.Environment {
	c := rev.Bundle.Contract
	if i := slices.IndexFunc(c.Environments, func(x contract.Environment) bool { return x.Name == env }); i >= 0 {
		return c.Environments[i]
	}
	return contract.Environment{Name: env}
}

// renderRequest is what claim asks of the offering r resolved to in env:
// nil for a ref that names no offering, and why when the request cannot be
// told.
func renderRequest(claim contract.Claim, r validation.ResolvedConfigRef, env string) (*request, string) {
	switch {
	case r.Err != nil:
		if re, ok := refusal.As(r.Err); ok && slices.Contains(interfaceRefusals, re.Code) {
			return nil, string(re.Code) + ": " + re.Error()
		}
		return nil, r.Err.Error()
	case referencesInterface(r):
		// Unresolved: the caller read no platform map (ResolveInterfaces).
		return nil, "configuration " + claim.Configuration + " references the interface " + r.Ref + ": the offering that serves it in " + env +
			" resolves through the platform map, which this plan did not read"
	case r.Offering == nil:
		return nil, ""
	}
	values := claimValues(claim, env)
	repo, _, digest := contract.SplitOCIRef(r.Ref)
	req := &request{config: claim.Configuration, offering: r.Offering.Service.Offering, provider: r.Offering.Service.Name,
		repo: repo, digest: digest, values: values, env: claim.Env, stateful: r.Offering.State != nil && r.Offering.State.Type == contract.StateStateful}
	req.class, _ = values[schemax.ClassProperty].(string)
	var why string
	if req.binding, why = offeringBinding(r.OfferingFS); why != "" {
		return req, "offering " + req.provider + ": " + why
	}
	if r.Adapters != nil {
		if why := bindAdapter(req, r, env); why != "" {
			return nil, why
		}
	}
	data, err := fs.ReadFile(r.ProviderFS, r.SchemaPath)
	if err == nil {
		err = json.Unmarshal(data, &req.doc)
	}
	if err != nil {
		// ponytail: an unreadable schema reads every field as contract tier,
		// the safe direction; P2's pacto.parameters gate turns it Unknown.
		return req, fmt.Sprintf("cannot read the schema %s of offering %s: %v", r.SchemaPath, req.provider, err)
	}
	if r.Interface != nil && r.Interface.Contract != nil {
		req.status = intentStatus(r.Interface.Contract.Interface, req.binding, req.doc)
		req.serves = r.Interface.Contract.Interface.Serves
	}
	return req, ""
}

// interfacePorts sets, in values, the sibling each root property of doc
// closed with x-pacto-interface names to the port of the interface of
// ifaces its value names: a route's port derives from the interface it
// serves. A name no interface with a port answers sets nothing; the check
// refuses it (RoutePortNotAnInterface).
func interfacePorts(values map[string]any, doc any, ifaces []contract.Interface) {
	root, _ := doc.(map[string]any)
	props, _ := root["properties"].(map[string]any)
	for k, node := range props {
		n, _ := node.(map[string]any)
		sibling, ok := schemax.Interface(n)
		name, set := values[k].(string)
		if !ok || !set {
			continue
		}
		if i := slices.IndexFunc(ifaces, func(x contract.Interface) bool { return x.Name == name && x.Port > 0 }); i >= 0 {
			values[sibling] = ifaces[i].Port
		}
	}
}

// claimValues is what claim sets in env: its values with env's over them.
func claimValues(claim contract.Claim, env string) map[string]any {
	var given any
	if v, ok := claim.Environments[env]; ok {
		given = v
	}
	values, _ := validation.EffectiveValues(claim.Values, given).(map[string]any) // both sides are objects or unset
	return values
}

// offeringBinding is the producers file an offering bundle ships, nil when
// it ships none, and why when it cannot be read.
func offeringBinding(fsys fs.FS) (*producer.Binding, string) {
	b, err := producer.ReadBinding(fsys)
	if err != nil {
		return nil, err.Error()
	}
	return b, ""
}

// deletionPolicy is Orphan for a request whose data outlives a delete (a
// stateful offering) or whose offering adopts a workload that already runs:
// a removal never deletes what Pacto adopted, whatever the state type.
// Delete otherwise.
func deletionPolicy(r *request) string {
	if r.stateful || r.binding.Adopted() {
		return DeletionOrphan
	}
	return DeletionDelete
}

// classifyChange is the change from what one configuration asked for before
// (old, nil for nothing) to what it asks for now (cur, nil for nothing), and
// false when nothing changed.
func classifyChange(old, cur *request) (ProvisionChange, bool) {
	side := cmp.Or(cur, old)
	c := ProvisionChange{Configuration: side.config, Offering: side.offering, OfferingRepository: side.repo,
		OfferingDigest: side.digest, Class: side.renderClass(), Adapter: side.adapter, AdapterDigest: side.adapterDigest,
		Stateful: side.stateful, DeletionPolicy: deletionPolicy(side)}
	if cur != nil {
		c.DroppedExtensions, c.Filled, c.Trust = cur.dropped, cur.filled, cur.trust
	}
	switch {
	case old == nil:
		c.Action = ProvisionCreate
	case cur == nil:
		c.Action, c.Destructive = ProvisionDelete, c.Stateful
	default:
		c.Fields = changedPaths(old.values, cur.values, "")
		if moved(old, cur) {
			c.Fields = append([]string{"adapter"}, c.Fields...)
		}
		if old.digest != cur.digest {
			c.Fields = append([]string{"offering"}, c.Fields...)
		}
		if len(c.Fields) == 0 {
			return c, false
		}
		c.Action = ProvisionUpdate
		if replaces(old, cur, c.Fields) || moved(old, cur) {
			c.Action = ProvisionReplace
		}
		// A rebinding moves an existing resource only through a provision a
		// person approves (D18): the move is destructive whatever the state.
		c.Destructive = moved(old, cur) || c.Stateful && (c.Action == ProvisionReplace || shrinks(old, cur, c.Fields))
		c.Fields = c.Fields[:min(len(c.Fields), MaxListedObjects)]
	}
	return c, true
}

// replaces reports whether moving from old to cur rebuilds the resource: a
// different class, a changed contract-tier value or, on a new offering
// digest, a class the new offering no longer lists or a changed
// contract-tier node of its schema.
func replaces(old, cur *request, fields []string) bool {
	if old.class != cur.class {
		return true
	}
	for _, f := range fields {
		if f != "offering" && f != "adapter" && cur.tierAt(strings.Split(f, ".")) == schemax.TierContract {
			return true
		}
	}
	return old.digest != cur.digest && (!slices.Contains(classes(cur.doc), any(cur.class)) || contractNodeChanged(old.doc, cur.doc))
}

// classes is the class enum of an offering's configuration schema.
func classes(doc any) []any {
	m, _ := doc.(map[string]any)
	props, _ := m["properties"].(map[string]any)
	class, _ := props[schemax.ClassProperty].(map[string]any)
	enum, _ := class["enum"].([]any)
	return enum
}

// contractNodeChanged reports whether a top-level property of the schema
// other than class, of contract tier on either side, differs between old
// and cur.
//
// ponytail: top-level properties only; compare nested contract-tier nodes
// if offerings nest them.
func contractNodeChanged(old, cur any) bool {
	props := func(doc any) map[string]any {
		m, _ := doc.(map[string]any)
		p, _ := m["properties"].(map[string]any)
		return p
	}
	a, b := props(old), props(cur)
	for _, k := range unionKeys(a, b) {
		ta, _ := schemax.TierAt(old, []string{k})
		tb, _ := schemax.TierAt(cur, []string{k})
		if k != schemax.ClassProperty && (ta == schemax.TierContract || tb == schemax.TierContract) && !reflect.DeepEqual(a[k], b[k]) {
			return true
		}
	}
	return false
}

// changedPaths is the dot path of every leaf value that differs between a
// and b, sorted.
func changedPaths(a, b map[string]any, prefix string) []string {
	var out []string
	for _, k := range unionKeys(a, b) {
		va, oka := a[k]
		vb, okb := b[k]
		ma, isMapA := va.(map[string]any)
		mb, isMapB := vb.(map[string]any)
		switch {
		case (isMapA || !oka) && (isMapB || !okb): // an object on one side, absent or an object on the other
			out = append(out, changedPaths(ma, mb, prefix+k+".")...)
		case oka != okb || !reflect.DeepEqual(va, vb):
			out = append(out, prefix+k)
		}
	}
	slices.Sort(out)
	return out
}

// shrinks reports whether a changed field holds a lower number or quantity
// than before, or no value where it held one: the provider's default may be
// smaller, and Pacto cannot tell. A side that sets no value asks for its
// offering schema's default, so 10 by default then 5 shrinks.
func shrinks(old, cur *request, fields []string) bool {
	for _, f := range fields {
		va, vb := old.valueAt(f), cur.valueAt(f)
		if va != nil && vb == nil {
			return true
		}
		a, oka := quantity(va)
		b, okb := quantity(vb)
		if oka && okb && b < a {
			return true
		}
	}
	return false
}

// quantitySuffix is the multiplier of each Kubernetes quantity suffix.
var quantitySuffix = map[string]float64{"": 1, "m": 1e-3, "k": 1e3, "M": 1e6, "G": 1e9, "T": 1e12, "P": 1e15, "E": 1e18,
	"Ki": 1 << 10, "Mi": 1 << 20, "Gi": 1 << 30, "Ti": 1 << 40, "Pi": 1 << 50, "Ei": 1 << 60}

// quantity is v as a number: a JSON number, or a string holding a number
// with a Kubernetes quantity suffix (100Gi, 1.5T, 500m); false otherwise.
//
// ponytail: no exponent forms (1e3); add them if an offering writes them.
func quantity(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		i := strings.IndexFunc(x, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
		if i < 0 {
			i = len(x)
		}
		n, err := strconv.ParseFloat(x[:i], 64)
		mult, ok := quantitySuffix[x[i:]]
		return n * mult, err == nil && ok
	}
	return 0, false
}

// valueAt is the value r asks for at the dot path f: the one it sets, else
// the default its offering schema gives the field; nil for neither.
func (r *request) valueAt(f string) any {
	if v := leaf(r.values, f); v != nil {
		return v
	}
	return schemax.NodeAt(r.doc, strings.Split(f, "."))["default"]
}

func leaf(m map[string]any, path string) any {
	var v any = m
	for _, seg := range strings.Split(path, ".") {
		next, _ := v.(map[string]any)
		v = next[seg]
	}
	return v
}

// planWrap moves c, a configuration r asks for unchanged, to managed when
// it is a wrapped workload the newest verified, current report of the
// service about it says may move, and says why the plan holds for a person
// (hold): an observe-only Helm release reads no values, so its switch is
// offered only as unknown, and only while its render matches the values the
// draft captured; where it differs, that evidence keeps it observe-only and
// the hold names the way forward. Evidence only ever holds more: it never
// clears a switch. A report about any other use, or a newer one that says
// nothing of the wrap (the switch ran), plans nothing; with the reports
// unread, a wrapped workload's switch is unknown.
func planWrap(in ProvisionInput, c *ProvisionChange, r *request) (changed bool, hold string) {
	object := c.Namespace + "/" + c.Name
	rep := wrapReport(in.Snapshot, in.Service.Name, object)
	const evidenceOnly = " (evidence captured when the draft was made, not a verdict)"
	what := "the wrapped Helm release " + object + " of configuration " + c.Configuration
	switch {
	case rep == nil && in.ReportsUnread != "" && r.binding.Adopted():
		return false, "Pacto cannot tell whether the wrapped workload " + object + " is ready to manage: " + in.ReportsUnread
	case rep == nil:
		return false, ""
	case rep.Wrap == evidence.WrapReadyToManage:
		c.Action, c.Wrap = ProvisionUpdate, WrapManage
		return true, ""
	case rep.Wrap == evidence.WrapValuesUnobservable && len(rep.Mismatches) == 0:
		c.Action, c.Wrap = ProvisionUpdate, WrapManage
		return true, string(refusal.WrapValuesUnobservable) + ": " + what + " reports no values Pacto can read, so whether managing it " +
			"changes what runs is unknown; its render matches the values captured at draft" + evidenceOnly +
			"; approve once a person confirms the release runs these values"
	case rep.Wrap == evidence.WrapValuesUnobservable:
		return false, string(refusal.WrapValuesUnobservable) + ": " + what + " stays observe-only: its render differs from the values captured at draft at " +
			strings.Join(rep.Mismatches, ", ") + evidenceOnly + "; re-capture the draft from what runs now, or edit the wrap's values to match, " +
			"and the switch is offered for a person"
	}
	return false, ""
}

// wrapReport is the newest verified, current report of service about
// object, nil for none.
func wrapReport(snap *fleet.FleetSnapshot, service, object string) *fleet.ProvisioningRecord {
	if snap == nil {
		return nil
	}
	var newest *fleet.ProvisioningRecord
	for _, r := range currentReports(snap, object) {
		if r.Service == service && (newest == nil || r.ObservedAt.After(newest.ObservedAt)) {
			newest = &r
		}
	}
	return newest
}

// changeKind is the kind the newest verified, current Observed report from
// the offering provider names in its external reference, "" for none: the
// kind is the adapter's to say, never guessed.
func changeKind(snap *fleet.FleetSnapshot, provider string) string {
	if snap == nil {
		return ""
	}
	var newest *fleet.ProvisioningRecord
	for i := range snap.Provisioning {
		r := &snap.Provisioning[i]
		if r.Provider != provider || !r.Verified || r.Outcome != string(evidence.Observed) || r.ExternalRef == "" || snap.ReportStale(r.ObservedAt) {
			continue
		}
		if newest == nil || r.ObservedAt.After(newest.ObservedAt) {
			newest = r
		}
	}
	if newest == nil {
		return ""
	}
	kind, _, _ := strings.Cut(newest.ExternalRef, " ")
	return kind
}
