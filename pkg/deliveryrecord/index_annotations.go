package deliveryrecord

import (
	"maps"
	"path"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// IndexAnnotations are the registry index's shared annotations of an
// operation record (pkg/ociindex): the operation type as the action, the
// user who asked as the actor, the service (else the Stage) as the object,
// with the owner owners serves for it (ociindex.Record), and the time it
// finished as the created time, so the audit log lists a delivery operation
// like any other record. Unsigned conveniences, as the dev.pacto ones: the
// signed statement stays the truth. A value the statement does not carry is
// left out.
func IndexAnnotations(st delivery.Statement, owners ociindex.Owners) map[string]string {
	p := st.Predicate
	object, action, outcome, actor := p.Intent.Stage.Name, "", "", ""
	if p.Policy != nil && p.Policy.Service.Name != "" {
		object = p.Policy.Service.Name
	}
	if p.Type != nil {
		action = path.Base(p.Type.ID)
	}
	if p.Outcome != nil {
		outcome = string(p.Outcome.Result)
	}
	if p.Actor != nil {
		actor = p.Actor.User
	}
	// the run record of the operation carries its uid as its id (runrecord.FromOperation): the run opens this record by it
	return ociindex.Record(owners, map[string]string{ociindex.AnnObject: object, ociindex.AnnAction: action, ociindex.AnnRun: p.Intent.UID,
		ociindex.AnnOutcome: outcome, ociindex.AnnActor: actor, ociindex.AnnCreated: p.Time.Finished})
}

// indexFields names a record [Push] writes with the index's shared keys:
// its kind, in lowerCamelCase, as the action unless the caller named one,
// and AnnAt, when the caller set it, as the created time. The actor stays
// inside the signed statement. The object, when the record has one, is the
// caller's, already owned (ociindex.Record).
func indexFields(a map[string]string, kind string) {
	if a[ociindex.AnnAction] == "" { // the caller's action stays as it named it; the kind's is the one this writes
		maps.Copy(a, ociindex.Record(ociindex.NoOwner, map[string]string{ociindex.AnnCreated: a[AnnAt], ociindex.AnnAction: KindAction(kind)}))
		return
	}
	maps.Copy(a, ociindex.Record(ociindex.NoOwner, map[string]string{ociindex.AnnCreated: a[AnnAt]}))
}

// KindAction is the action a record of kind is indexed under when its
// writer names none: the kind in lowerCamelCase (publish-refusal reads
// publishRefusal).
func KindAction(kind string) string {
	head, tail, _ := strings.Cut(kind, "-")
	if tail != "" {
		tail = strings.ToUpper(tail[:1]) + tail[1:]
	}
	return head + tail
}

// ApprovalAnnotations are the annotations [Push] is given for an approval
// record: its operation's uid and its decision as the action (approve,
// reject), so the Audit log tells an approval from a rejection
// (auditlog.Verbs); a statement that names no decision keeps the kind's
// action (approval).
func ApprovalAnnotations(st delivery.ApprovalStatement) map[string]string {
	return ociindex.Record(ociindex.NoOwner, map[string]string{AnnUID: st.Predicate.Operation.UID, ociindex.AnnAction: string(st.Predicate.Decision)})
}
