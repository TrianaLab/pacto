package ociindex

// Owners answers the owner key (contract.Owner.KeyString, team:payments) the
// fleet serves for an object now, or "" when it serves none: the resolver a
// writer of audit records is given, since most writers hold no fleet.
type Owners func(object string) string

// NoOwner is the resolver of a writer whose objects belong to no team (the
// platform's own: a starter catalog import, a source, a fleet export). Its
// records stay in the whole-fleet log.
func NoOwner(string) string { return "" }

// Record is the one constructor of an audit record's index annotations:
// ann, holding the record's action, actor and object (AnnAction, AnnActor,
// AnnObject) and whatever else the writer adds, with the owner key the
// fleet serves for the object stamped at write time (AnnOwner, from owners),
// so the record keeps the team it belonged to once its object is retired
// and the fleet forgets it. A value left empty is dropped. Every writer
// builds its annotations here (TestAuditRecordsAreBuiltByRecord): a record
// that bypasses it would leave a retired service's history out of its team's
// log.
func Record(owners Owners, ann map[string]string) map[string]string {
	if obj := ann[AnnObject]; obj != "" && ann[AnnOwner] == "" {
		ann[AnnOwner] = owners(obj)
	}
	for k, v := range ann {
		if v == "" {
			delete(ann, k)
		}
	}
	return ann
}
