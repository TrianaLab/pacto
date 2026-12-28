package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/predicate"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// PredicateProvisionIntent is a signed provision intent: the resource changes
// a provision operation was approved for, handed to the provider's adapter.
// It is the only thing an adapter acts on.
const PredicateProvisionIntent = predicate.ProvisionIntent

// ProvisionIntentChange is one planned change with the values the consumer
// renders for it: contract values, never Secret data. It is never part of a
// custom resource: only ProvisionChange is.
type ProvisionIntentChange struct {
	ProvisionChange
	// Values are the rendered request: the configuration defaults with the
	// environment's values merged over them. Empty for a delete.
	Values map[string]any `json:"values,omitempty"`
	// Creates is the offering's resource allowlist, from its producers file:
	// the object kinds, as group/kind (the kind alone for the core group), a
	// claim may compose. The adapter compares what it composed with it once
	// it is Ready. Empty for an offering that ships no producers file.
	Creates []string `json:"creates,omitempty"`
	// ServiceAccount is the consuming workload's ServiceAccount, set only
	// for an offering whose producers file gives an identity output: the
	// adapter sets the bound field to it and injects nothing.
	ServiceAccount string `json:"serviceAccount,omitempty"`
	// ConnectionSecret is the Secret, in the Stage's namespace, the
	// resource's connection keys land in (ResourceName), set only when the
	// offering gives its keys to the workload. The adapter reports it so the
	// fleet can read whether the workload references it.
	ConnectionSecret string `json:"connectionSecret,omitempty"`
	// Status is the XR status path, by core status path, of each status
	// value the adapter reports once Ready: the paths the offering's
	// interface declares in outputs.status, through the binding's
	// projection, never one its core marks secret. A use's x-pacto-fills
	// reads them from the signed report.
	Status map[string]string `json:"status,omitempty"`
}

// ProvisionIntent is delivery.pacto.trianalab.io/provision-intent/v1: the
// changes one provision operation hands to the provider's adapter in one
// cluster, on the stream [ProvisionIntentStream] of that cluster.
type ProvisionIntent struct {
	// Cluster is the uid of the cluster whose recorder signed it.
	Cluster string `json:"cluster"`
	// Hub, when set, is the uid of the hub this intent is handed to: the
	// hub's adapter applies its control-plane changes, read from the stream
	// ProvisionHandoffStream(Hub, Cluster). Empty: the signer's own adapter
	// applies it, from ProvisionIntentStream(Cluster).
	Hub string `json:"hub,omitempty"`
	// Seq is the intent's place on the cluster's intent stream, from 1 with
	// no gap: an adapter applies intents in seq order.
	Seq int64 `json:"seq"`
	// Stage, Namespace and Environment name the Stage the operation ran on.
	Stage       string `json:"stage"`
	Namespace   string `json:"namespace"`
	Environment string `json:"environment"`
	// Service is the consumer.
	Service ServiceRef `json:"service"`
	// Revision is the consumer contract reference the changes render; empty
	// while the environment retires.
	Revision string `json:"revision,omitempty"`
	// PlanDigest is the digest of the changes without their values
	// (ProvisionPlanDigest): the one the approval covered.
	PlanDigest string                  `json:"planDigest"`
	Changes    []ProvisionIntentChange `json:"changes"`
	// RequestedBy is who caused an environment provision: the verified
	// publisher of the revision that declares it.
	RequestedBy *PublisherIdentity `json:"requestedBy,omitempty"`
	// Record is the id of the operation record of the provision.
	Record string `json:"record"`
	// Operation is the name of the provision operation.
	Operation string `json:"operation"`
	// At is when the operation concluded (RFC 3339).
	At string `json:"at"`
}

// Verify checks the intent's changes hash, without their values, to its
// plan digest, and that they fit one plan.
func (p ProvisionIntent) Verify() error {
	changes := make([]ProvisionChange, len(p.Changes))
	for i, c := range p.Changes {
		changes[i] = c.ProvisionChange
	}
	switch {
	case len(changes) == 0:
		return errors.New("the provision intent names no change")
	case len(changes) > MaxProvisionChanges:
		return fmt.Errorf("the provision intent names %s, more than the %d of one plan", words.Count(len(changes), "change", "changes"), MaxProvisionChanges)
	case ProvisionPlanDigest(changes) != p.PlanDigest:
		return fmt.Errorf("the provision intent's changes do not hash to its plan digest %s", short(p.PlanDigest))
	}
	return p.checkStageless(changes)
}

// ProvisionIntentStream is the stream a cluster's provision intents are
// attached to: provisions/<cluster uid>.
func ProvisionIntentStream(clusterUID string) string {
	return "provisions/" + url.PathEscape(clusterUID)
}

// ProvisionHandoffStream is the stream the recorder of member memberUID
// hands the control-plane changes of its provisions to the hub hubUID on:
// provisions/<hub uid>/<member uid>. One stream per member keeps one writer
// per seq: the hub's own recorder writes provisions/<hub uid> alone.
func ProvisionHandoffStream(hubUID, memberUID string) string {
	return ProvisionIntentStream(hubUID) + "/" + url.PathEscape(memberUID)
}

// Stream is the stream p is attached to: its signer's own intent stream, or
// its hand-off stream when it is handed to a hub.
func (p ProvisionIntent) Stream() string {
	if p.Hub != "" {
		return ProvisionHandoffStream(p.Hub, p.Cluster)
	}
	return ProvisionIntentStream(p.Cluster)
}

// RendersAt reports whether change c of p renders on the cluster cluster: a
// change of an offering with no producers file renders where its signer
// runs, any other on the cluster it names.
func (p ProvisionIntent) RendersAt(c ProvisionChange, cluster string) bool {
	if c.RendersOn == "" {
		return p.Cluster == cluster
	}
	return c.Cluster == cluster
}

// Destinations are the uids of the clusters whose adapter applies a change
// of p, the signer's own first when one of them renders there.
func (p ProvisionIntent) Destinations() []string {
	var out []string
	for _, c := range p.Changes {
		at := p.Cluster
		if c.RendersOn != "" {
			at = c.Cluster
		}
		if !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	if i := slices.Index(out, p.Cluster); i > 0 {
		out[0], out[i] = out[i], out[0]
	}
	return out
}

// NoIntentAnnotation, on a succeeded provision operation, says why the
// recorder pushed no intent for it: the adapter was never asked, so the next
// provision plans from what was handed off before it.
const NoIntentAnnotation = "delivery.pacto.trianalab.io/no-intent"

// ProvisionIntentOf is the intent op, a provision of svc that concluded
// Succeeded, owes in cluster: the changes of its approved plan, which must
// hash to Params.PlanDigest, each with the values to, the revision it
// renders, asks for. A change to renders otherwise (another offering digest,
// class or adapter: a rebinding never moves a resource silently) is an error: no intent carries values its approval did not
// cover; so is a change whose render cluster Pacto could not tell, and a
// workload change that names a cluster other than this one. A control-plane
// change may name the hub: the recorder hands the intent to it too
// (Destinations). Each change carries its offering's allowlist and, for an
// identity output, serviceAccount, the consuming workload's ServiceAccount.
// A sandbox's to is its SandboxRevision, so its values are the ones
// Params.Sandbox carries, and its Revision is the offering. Seq, Record and
// Hub are left to the caller.
func ProvisionIntentOf(cluster string, svc ServiceRef, op OperationObject, to Revision, serviceAccount string) (ProvisionIntent, error) {
	if op.Status.Plan == nil || op.Status.Plan.Provision == nil {
		return ProvisionIntent{}, errors.New(op.Metadata.Name + " holds no provision plan")
	}
	plan := op.Status.Plan.Provision
	if got := ProvisionPlanDigest(plan.Changes); got != op.Spec.Params.PlanDigest {
		return ProvisionIntent{}, fmt.Errorf("the changes of %s (%s) are not the ones it was approved for (%s)", op.Metadata.Name, short(got), short(op.Spec.Params.PlanDigest))
	}
	reqs, unknown := stageRequests(to, svc, plan.Environment)
	p := ProvisionIntent{Cluster: cluster, Stage: op.Spec.Stage, Namespace: op.Metadata.Namespace, Environment: plan.Environment,
		Service: svc, Revision: cmp.Or(op.Spec.Params.To, to.ContractRef, plan.Revision), PlanDigest: op.Spec.Params.PlanDigest, Operation: op.Metadata.Name, At: op.Status.Times.Finished}
	for _, c := range plan.Changes {
		ic := ProvisionIntentChange{ProvisionChange: c}
		switch {
		case c.RendersOn != "" && c.Cluster == "":
			return ProvisionIntent{}, fmt.Errorf("configuration %s renders on the %s, and Pacto could not tell which cluster that is", c.Configuration, c.RendersOn)
		case c.RendersOn != "" && c.RendersOn != producer.RendersOnControlPlane && c.Cluster != cluster:
			return ProvisionIntent{}, fmt.Errorf("configuration %s renders on the workload's cluster %q, and this recorder runs on %q", c.Configuration, c.Cluster, cluster)
		}
		if c.Action != ProvisionDelete && c.Action != ProvisionDeleteData {
			r := reqs[c.Configuration]
			if err := rendersAsPlanned(r, c); err != nil {
				return ProvisionIntent{}, fmt.Errorf("%s %w: %s", short(p.Revision), err, strings.Join(unknown, "; "))
			}
			ic.Values = withTrust(withFilled(r.values, c.Filled), r.serves, c.Trust)
			ic.Creates, ic.ServiceAccount = intentOutputs(r.binding, serviceAccount)
			ic.Status = r.status
			if conn := connectionOf(r.binding, ResourceName(svc.Domain, svc.Name, c.Configuration, plan.Environment), c.Configuration, nil); conn != nil {
				ic.ConnectionSecret = conn.Secret
			}
		}
		p.Changes = append(p.Changes, ic)
	}
	return p, nil
}

// rendersAsPlanned is why r, what the revision asks for now, is not what
// the approved change c renders: no request, another offering digest,
// another adapter (a rebinding never moves a resource silently) or another
// class; nil when it is.
func rendersAsPlanned(r *request, c ProvisionChange) error {
	switch {
	case r == nil || r.digest != c.OfferingDigest:
		return fmt.Errorf("no longer renders configuration %s as planned", c.Configuration)
	case r.adapter != c.Adapter || r.adapterDigest != c.AdapterDigest:
		return fmt.Errorf("renders configuration %s through adapter %s@%s, and the approval covered %s@%s: a resource moves to another adapter only through a provision a person approves",
			c.Configuration, r.adapter, short(r.adapterDigest), c.Adapter, short(c.AdapterDigest))
	case r.renderClass() != c.Class:
		return fmt.Errorf("no longer renders configuration %s as planned", c.Configuration)
	}
	return nil
}

// intentOutputs is the allowlist, as group/kind, of an offering with the
// producers file b (nil for none), and serviceAccount when b gives an
// identity output.
func intentOutputs(b *producer.Binding, serviceAccount string) (creates []string, sa string) {
	if b == nil {
		return nil, ""
	}
	for _, g := range b.Creates {
		creates = append(creates, producer.KindName(g))
	}
	if b.Outputs.Identity != nil {
		sa = serviceAccount
	}
	return creates, sa
}

// intentStatus is the XR status path each status path the interface ci
// declares is read from: the binding b's projection, else the path itself.
// A path the core schema doc marks secret (schemax.SensitivePaths), or one
// under such a path, is left out. Nil when ci is nil or declares none.
func intentStatus(ci *contract.CanonicalInterface, b *producer.Binding, doc any) map[string]string {
	if ci == nil {
		return nil
	}
	root, _ := doc.(map[string]any)
	secret := schemax.SensitivePaths(root)
	var out map[string]string
	for _, s := range ci.Outputs.Status {
		if slices.ContainsFunc(secret, func(p string) bool { return s.Path == p || strings.HasPrefix(s.Path, p+".") }) {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		at := s.Path
		if b != nil {
			at = cmp.Or(b.Outputs.Status[s.Path], s.Path)
		}
		out[s.Path] = at
	}
	return out
}

// ProvisionIntentStatement is an in-toto Statement v1 carrying a provision
// intent. Its subject is the consumer contract the changes render.
type ProvisionIntentStatement = PredicateStatement[ProvisionIntent]

// contractSubject is the subject of a provision record about the contract
// reference ref.
func contractSubject(ref string) []Subject {
	_, _, digest := contract.SplitOCIRef(ref)
	return statement(RecordSubjects{Contract: digest}, RecordPredicate{}).Subject
}

// NewProvisionIntentStatement builds the statement of p.
func NewProvisionIntentStatement(p ProvisionIntent) ProvisionIntentStatement {
	return ProvisionIntentStatement{Type: StatementType, Subject: contractSubject(p.Revision), PredicateType: PredicateProvisionIntent, Predicate: p}
}

// SignProvisionIntent signs st and returns the bundle and its id, as
// SignRecord does.
func SignProvisionIntent(ctx context.Context, s Signer, st ProvisionIntentStatement) (bundle []byte, id string, err error) {
	return signStatement(ctx, s, st)
}

// OpenProvisionIntent verifies a provision intent bundle with verify, as a
// record at its seq of the stream it names (Stream), checks its
// changes hash to its plan digest, and returns its statement and id. A
// bundle that is not one signed provision-intent/v1 statement is an error.
func OpenProvisionIntent(bundle []byte, verify Verifier) (ProvisionIntentStatement, string, error) {
	st, id, err := openVerified(bundle, PredicateProvisionIntent, func(st ProvisionIntentStatement) error {
		return verify(st.Predicate.Stream(), st.Predicate.Seq, bundle)
	})
	if err != nil {
		return ProvisionIntentStatement{}, "", err
	}
	if err := st.Predicate.Verify(); err != nil {
		return ProvisionIntentStatement{}, "", err
	}
	return st, id, nil
}

// ProvisionTrust is the trust config an adapter verifies a cluster's
// provision intents with: the keys of signer, the recorder's own published
// identity, scoped to that cluster's intent stream, and the keys of
// recordTrust that list that stream explicitly (TrustConfig.ProvisionKeys),
// plus the member recorder keys of recordTrust scoped to one hand-off stream
// of that cluster (TrustConfig.HandoffKeys), which verify that stream only.
// Any other record key, another cluster's recorder or a key that signs
// every stream never mints an intent. Either may be empty, not both.
func ProvisionTrust(signer, recordTrust []byte, clusterUID string) (TrustConfig, error) {
	stream := ProvisionIntentStream(clusterUID)
	var out TrustConfig
	for i, raw := range [][]byte{signer, recordTrust} {
		if len(raw) == 0 {
			continue
		}
		t, err := ParseTrust(raw)
		if err != nil {
			return TrustConfig{}, err
		}
		if i == 1 {
			out.RequirePostQuantum = t.RequirePostQuantum
			out.Keys = append(out.Keys, t.HandoffKeys(clusterUID).Keys...)
			t = t.ProvisionKeys(clusterUID)
		}
		for _, k := range t.Keys {
			k.Streams = []string{stream}
			out.Keys = append(out.Keys, k)
		}
	}
	if len(out.Keys) == 0 {
		return TrustConfig{}, errors.New("no key may sign the provision intents of cluster " + clusterUID)
	}
	return out, nil
}

// PredicateProvisionRefusal is a signed provision refusal: a provision
// operation a gate refused, said once where a supervising person looks.
const PredicateProvisionRefusal = "delivery.pacto.trianalab.io/provision-refusal/v1"

// ProvisionRefusal is delivery.pacto.trianalab.io/provision-refusal/v1: one
// provision operation its gates refused, before anything reached an adapter.
type ProvisionRefusal struct {
	// Service is the consumer.
	Service ServiceRef `json:"service"`
	// Stage, Namespace and Environment name the Stage the provision was
	// refused on.
	Stage       string `json:"stage"`
	Namespace   string `json:"namespace"`
	Environment string `json:"environment,omitempty"`
	// Revision is the consumer contract reference the refused changes render.
	Revision string `json:"revision,omitempty"`
	// Codes are the catalog codes of every failed gate, once each; a code
	// this catalog does not hold is kept as written.
	Codes []refusal.Code `json:"codes"`
	// Refused are the failed gates and why, at most MaxListedObjects.
	Refused []string `json:"refused"`
	// Next is the command that unblocks it.
	Next string `json:"next,omitempty"`
	// Message is the operation's conclusion message.
	Message string `json:"message"`
	// Record is the id of the operation record of the refused provision.
	Record string `json:"record"`
	// Operation is the name of the refused operation.
	Operation string `json:"operation"`
	// At is when it was refused (RFC 3339).
	At string `json:"at"`
}

// ProvisionRefusalStatement is an in-toto Statement v1 carrying a provision
// refusal. Its subject is the consumer contract the refused changes render.
type ProvisionRefusalStatement = PredicateStatement[ProvisionRefusal]

// ProvisionRefusalStream is the stream a service's provision refusals are
// attached to: provision-refusals/<domain or ->/<name>.
func ProvisionRefusalStream(s ServiceRef) string {
	return "provision-refusals/" + url.PathEscape(cmp.Or(s.Domain, "-")) + "/" + s.Name
}

// ProvisionRefusalOf is the provision refusal op owes, and false when it owes
// none: only a provision that concluded Rejected with a failed gate citing a
// code. A person's reject cites none, and a sandbox's refusal is its
// tester's, never the consumer's. Record is left to the caller.
func ProvisionRefusalOf(svc ServiceRef, op OperationObject) (ProvisionRefusal, bool) {
	if op.Spec.Type != TypeProvision || op.Status.Outcome != Rejected || op.Spec.Params.Sandbox != nil {
		return ProvisionRefusal{}, false
	}
	r := ProvisionRefusal{Service: svc, Stage: op.Spec.Stage, Namespace: op.Metadata.Namespace, Revision: op.Spec.Params.To,
		Message: op.Status.Message, Operation: op.Metadata.Name, At: op.Status.Times.Finished}
	var nexts []string
	for _, v := range op.Status.Verdicts {
		cited := v.Citation["code"]
		if v.Result != Fail || cited == "" {
			continue
		}
		for c := range strings.SplitSeq(cited, ",") {
			if code := citedCode(c, refusal.FamilyProvision); !slices.Contains(r.Codes, code) {
				r.Codes = append(r.Codes, code)
			}
		}
		nexts = appendNew(nexts, v.Citation["next"])
		r.Refused = append(r.Refused, v.Gate+": "+v.Message)
	}
	if len(r.Codes) == 0 {
		return ProvisionRefusal{}, false
	}
	r.Next, r.Refused = strings.Join(nexts, "; "), r.Refused[:min(len(r.Refused), MaxListedObjects)]
	switch {
	case op.Status.Plan != nil && op.Status.Plan.Provision != nil:
		r.Environment = op.Status.Plan.Provision.Environment
	case op.Status.Policy != nil:
		r.Environment = op.Status.Policy.Environment
	}
	return r, true
}

// Refusals are p as refusals on its Stage, one per code, each with p's next
// step when it names one, else the catalog's.
func (p ProvisionRefusal) Refusals() []*refusal.Refusal {
	at, subject := p.Namespace+"/"+p.Stage, strings.TrimSpace(p.Service.Name+" "+p.Environment)
	out := make([]*refusal.Refusal, len(p.Codes))
	for i, c := range p.Codes {
		out[i] = refusal.Recorded(string(c), refusal.FamilyProvision, at, p.Message).WithSubject(subject).WithCLI(p.Next)
	}
	return out
}

// NewProvisionRefusalStatement builds the statement of r.
func NewProvisionRefusalStatement(r ProvisionRefusal) ProvisionRefusalStatement {
	return ProvisionRefusalStatement{Type: StatementType, Subject: contractSubject(r.Revision), PredicateType: PredicateProvisionRefusal, Predicate: r}
}

// SignProvisionRefusal signs st and returns the bundle and its id, as
// SignRecord does.
func SignProvisionRefusal(ctx context.Context, s Signer, st ProvisionRefusalStatement) (bundle []byte, id string, err error) {
	return signStatement(ctx, s, st)
}

// OpenProvisionRefusal verifies a provision refusal bundle with verify and
// returns its statement and id. A bundle that is not one signed
// provision-refusal/v1 statement is an error.
func OpenProvisionRefusal(bundle []byte, verify func(bundle []byte) error) (ProvisionRefusalStatement, string, error) {
	return openVerified(bundle, PredicateProvisionRefusal, bundleVerifier[ProvisionRefusal](bundle, verify))
}
