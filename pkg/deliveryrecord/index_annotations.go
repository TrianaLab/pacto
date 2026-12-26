package deliveryrecord

import (
	"path"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// IndexAnnotations are the registry index's shared annotations of an
// operation record (pkg/ociindex): the operation type as the action, the
// user who asked as the actor, the service (else the Stage) as the object
// and the time it finished as the created time, so the audit log lists a
// delivery operation like any other record. Unsigned conveniences, as the
// dev.pacto ones: the signed statement stays the truth. A value the
// statement does not carry is left out.
func IndexAnnotations(st delivery.Statement) map[string]string {
	p := st.Predicate
	a := map[string]string{ociindex.AnnObject: p.Intent.Stage.Name}
	if p.Policy != nil && p.Policy.Service.Name != "" {
		a[ociindex.AnnObject] = p.Policy.Service.Name
	}
	if p.Type != nil {
		a[ociindex.AnnAction] = path.Base(p.Type.ID)
	}
	// the run record of the operation carries its uid as its id (runrecord.FromOperation): the run opens this record by it
	a[ociindex.AnnRun] = p.Intent.UID
	if p.Outcome != nil {
		a[ociindex.AnnOutcome] = string(p.Outcome.Result)
	}
	if p.Actor != nil && p.Actor.User != "" {
		a[ociindex.AnnActor] = p.Actor.User
	}
	if p.Time.Finished != "" {
		a[ociindex.AnnCreated] = p.Time.Finished
	}
	for k, v := range a {
		if v == "" {
			delete(a, k)
		}
	}
	return a
}

// indexFields names a record [Push] writes with the index's shared keys:
// its kind, in lowerCamelCase, as the action unless the caller named one,
// and AnnAt, when the caller set it, as the created time. The actor stays
// inside the signed statement.
func indexFields(a map[string]string, kind string) {
	if a[ociindex.AnnAction] == "" {
		head, tail, _ := strings.Cut(kind, "-")
		if tail != "" {
			tail = strings.ToUpper(tail[:1]) + tail[1:]
		}
		a[ociindex.AnnAction] = head + tail
	}
	if at := a[AnnAt]; at != "" {
		a[ociindex.AnnCreated] = at
	}
}
