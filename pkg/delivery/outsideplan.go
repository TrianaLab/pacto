package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/predicate"
)

// PredicateOutsidePlan is a cluster's signed record of a write that did not
// come through a published block: the change recorder, a record-only
// admission webhook on every cluster Pacto manages, writes one when it sees
// the write and another once the cluster shows it.
const PredicateOutsidePlan = predicate.OutsidePlan

// Outcomes of an outside-plan record.
const (
	// OutsidePlanAttempted: admission saw the write; whether it persisted
	// is not known yet.
	OutsidePlanAttempted = "attempted"
	// OutsidePlanApplied: the recorder read the object back and it shows
	// the change.
	OutsidePlanApplied = "applied"
	// OutsidePlanNotRecorded: Count writes were seen but not recorded
	// since Since, because the recorder's queue was full.
	OutsidePlanNotRecorded = "not-recorded"
	// OutsidePlanDelayed: the cluster could not reach the registry since
	// Since and kept Count records, written next.
	OutsidePlanDelayed = "delayed"
)

// OutsidePlanActionPrefix starts the io.pacto.action of every outside-plan
// record, so a reader badges them "outside a plan" (IsOutsidePlan).
const OutsidePlanActionPrefix = "outsidePlan"

// MaxOutsidePlanFields bounds the field paths one record names.
const MaxOutsidePlanFields = 16

// OutsidePlan is one record of a write made outside a plan. It names field
// paths, never values, so a Secret's record carries no secret.
type OutsidePlan struct {
	// Cluster is the cluster id (the kube-system namespace UID) and
	// ClusterName its display name.
	Cluster     string `json:"cluster"`
	ClusterName string `json:"clusterName,omitempty"`
	// Environment is the environment the object belongs to, when the
	// object or its namespace's Stage names one.
	Environment string `json:"environment,omitempty"`
	Outcome     string `json:"outcome"`
	At          string `json:"at"`
	// User is who wrote, as the apiserver authenticated them. Agent is set
	// for a service account, a system user or an agent group member; for a
	// known agent (one an agent-access grant names) OnBehalfOf is the
	// person the grant was published for.
	User       string `json:"user,omitempty"`
	Agent      bool   `json:"agent,omitempty"`
	OnBehalfOf string `json:"onBehalfOf,omitempty"`
	// Operation is the admission operation: CREATE, UPDATE, DELETE or
	// CONNECT.
	Operation string `json:"operation,omitempty"`
	Group     string `json:"group,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name,omitempty"`
	// Fields are the changed field paths of an update, sorted, at most
	// MaxOutsidePlanFields; More counts the ones left out.
	Fields []string `json:"fields,omitempty"`
	More   int      `json:"more,omitempty"`
	// Attempted is where the attempted record an applied one confirms is
	// (<repository>@<digest>).
	Attempted string `json:"attempted,omitempty"`
	// Count and Since describe a not-recorded or delayed record.
	Count int    `json:"count,omitempty"`
	Since string `json:"since,omitempty"`
}

// OutsidePlanStatement is the signed statement of an OutsidePlan.
type OutsidePlanStatement = PredicateStatement[OutsidePlan]

// OutsidePlanStream is the stream of cluster uid's outside-plan records in
// its pacto-targets repository.
func OutsidePlanStream(uid string) string {
	return uid + "/" + TargetSnapshotRepository + "/outside-plan"
}

// NewOutsidePlanStatement builds the statement of p: its subject is the
// cluster's stream, by the sha256 of the object it is about.
func NewOutsidePlanStatement(p OutsidePlan) OutsidePlanStatement {
	sum := sha256.Sum256([]byte(p.Object()))
	return OutsidePlanStatement{Type: StatementType,
		Subject:       []Subject{{Name: OutsidePlanStream(p.Cluster), Digest: map[string]string{"sha256": hex.EncodeToString(sum[:])}}},
		PredicateType: PredicateOutsidePlan, Predicate: p}
}

// SignOutsidePlan signs the statement of p and returns the bundle.
func SignOutsidePlan(ctx context.Context, s Signer, p OutsidePlan) ([]byte, error) {
	bundle, _, err := signStatement(ctx, s, NewOutsidePlanStatement(p))
	return bundle, err
}

// OpenOutsidePlan verifies an outside-plan bundle with verify and returns
// its record once Check accepts it and its subject is the one it names.
func OpenOutsidePlan(bundle []byte, verify func(bundle []byte) error) (OutsidePlan, error) {
	st, _, err := openVerified(bundle, PredicateOutsidePlan, bundleVerifier[OutsidePlan](bundle, verify))
	if err != nil {
		return OutsidePlan{}, err
	}
	if err := st.Predicate.Check(); err != nil {
		return OutsidePlan{}, err
	}
	if !sameSubject(st.Subject, NewOutsidePlanStatement(st.Predicate).Subject) {
		return OutsidePlan{}, errors.New("its subject is not the object it records")
	}
	return st.Predicate, nil
}

// Check refuses a record with no cluster, time or known outcome, a write
// record that names no object, and a summary that counts nothing.
func (p OutsidePlan) Check() error {
	if p.Cluster == "" {
		return errors.New("an outside-plan record needs its cluster")
	}
	if _, err := time.Parse(time.RFC3339, p.At); err != nil {
		return fmt.Errorf("at %q: want RFC 3339", p.At)
	}
	switch p.Outcome {
	case OutsidePlanAttempted, OutsidePlanApplied:
		if p.Kind == "" || p.Name == "" || p.Operation == "" {
			return errors.New("a write record needs its operation, kind and name")
		}
	case OutsidePlanNotRecorded, OutsidePlanDelayed:
		if p.Count <= 0 {
			return errors.New("a " + p.Outcome + " record needs a count")
		}
	default:
		return fmt.Errorf("outcome %q is not attempted, applied, not-recorded or delayed", p.Outcome)
	}
	return nil
}

// Action is the record's io.pacto.action: OutsidePlanActionPrefix and its
// outcome in lowerCamelCase, such as outsidePlanAttempted.
func (p OutsidePlan) Action() string {
	var b strings.Builder
	b.WriteString(OutsidePlanActionPrefix)
	for w := range strings.SplitSeq(p.Outcome, "-") {
		if w != "" {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	return b.String()
}

// IsOutsidePlan reports whether action is an outside-plan record's.
func IsOutsidePlan(action string) bool {
	return strings.HasPrefix(action, OutsidePlanActionPrefix)
}

// Actor is who wrote: the user, or a known agent "for" the person.
func (p OutsidePlan) Actor() string {
	if p.Agent && p.OnBehalfOf != "" {
		return p.User + " for " + p.OnBehalfOf
	}
	return p.User
}

// Object is what the record is about: "<kind> <namespace>/<name>", the
// kind alone for a cluster-scoped object's namespace, or the cluster for a
// summary.
func (p OutsidePlan) Object() string {
	switch {
	case p.Kind == "":
		return "cluster " + p.where()
	case p.Namespace == "":
		return p.Kind + " " + p.Name
	}
	return p.Kind + " " + p.Namespace + "/" + p.Name
}

// Where is the environment and cluster: "<environment>/<cluster>", the
// cluster alone when no environment is known.
func (p OutsidePlan) Where() string {
	if p.Environment == "" {
		return p.where()
	}
	return p.Environment + "/" + p.where()
}

func (p OutsidePlan) where() string {
	if p.ClusterName != "" {
		return p.ClusterName
	}
	return p.Cluster
}

// Line is the Audit log line of the record.
func (p OutsidePlan) Line() string {
	switch p.Outcome {
	case OutsidePlanNotRecorded:
		return "some changes were not recorded: " + strconv.Itoa(p.Count) + " on " + p.where() + " since " + p.Since + ", while the recorder's queue was full"
	case OutsidePlanDelayed:
		return "records from " + p.where() + " are delayed: " + strconv.Itoa(p.Count) + " waited since " + p.Since + " for the registry"
	}
	line := p.Actor() + " " + strings.ToLower(p.Operation) + " " + p.Object() + " on " + p.Where() + " outside a plan (" + p.Outcome + ")"
	if len(p.Fields) > 0 {
		line += ": " + strings.Join(p.Fields, ", ")
		if p.More > 0 {
			line += " and " + strconv.Itoa(p.More) + " more"
		}
	}
	return line
}

// ignoredFields are the paths a write changes that say nothing about what
// runs: the apiserver's bookkeeping and the status controllers write.
var ignoredFields = []string{"metadata.resourceVersion", "metadata.generation", "metadata.managedFields", "metadata.uid",
	"metadata.creationTimestamp", "metadata.annotations.kubectl.kubernetes.io/last-applied-configuration", "status"}

// ChangedFields are the field paths where the JSON objects old and new
// differ, sorted, at most MaxOutsidePlanFields, and how many more there
// are. A list counts as one path; values are never named. Bookkeeping and
// status paths are left out. Either side that is not an object yields none.
func ChangedFields(old, new []byte) ([]string, int) {
	var a, b map[string]any
	if json.Unmarshal(old, &a) != nil || json.Unmarshal(new, &b) != nil || a == nil || b == nil {
		return nil, 0
	}
	var out []string
	diffPaths("", a, b, &out)
	out = slices.DeleteFunc(out, func(p string) bool {
		return slices.ContainsFunc(ignoredFields, func(i string) bool { return p == i || strings.HasPrefix(p, i+".") })
	})
	slices.Sort(out)
	if len(out) > MaxOutsidePlanFields {
		return out[:MaxOutsidePlanFields], len(out) - MaxOutsidePlanFields
	}
	return out, 0
}

func diffPaths(prefix string, a, b map[string]any, out *[]string) {
	visit := func(k string) {
		p := k
		if prefix != "" {
			p = prefix + "." + k
		}
		x, xok := a[k].(map[string]any)
		y, yok := b[k].(map[string]any)
		switch {
		case xok && yok:
			diffPaths(p, x, y, out)
		case !reflect.DeepEqual(a[k], b[k]):
			*out = append(*out, p)
		}
	}
	for k := range a {
		visit(k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			visit(k)
		}
	}
}
