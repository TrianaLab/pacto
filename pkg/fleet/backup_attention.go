package fleet

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// ObjectFamily is the interface family of a bucket offering: the one a
// database records its changes in for a point-in-time restore.
const ObjectFamily = "object"

// keepsNoBackup is the one rule for a data box that keeps no backup (cold
// test 14 C5, 15): configuration box of rev claims an offering that keeps
// backups (its schema declares what it restores) and is no backup itself,
// no backup policy is attached to it and no value of it names a bucket it
// records its changes in. A box whose offering schema Pacto cannot read is unknown, never
// "no backup". The Backups answer (BackupsView.NoBackup) and the service's
// attention item both read it, so the data page, the Data section, the
// approve dialog and the Fix list name the same boxes.
func (q *Query) keepsNoBackup(rev *ContractRevision, box string) bool {
	sch, ok := q.configurationSchema(rev, box)
	if !ok || len(schemax.Restores(sch)) == 0 || q.backupPolicy(rev, box) != nil {
		return false
	}
	// a backup is what keeps one, never a box of its own
	if to, _ := q.claimed(rev, box); q.family(to) == BackupFamily {
		return false
	}
	cfgs := rev.Contract.Configurations
	for _, name := range valueStrings(cfgs[slices.IndexFunc(cfgs, func(c contract.Configuration) bool { return c.Name == box })].Values) {
		if name == box || !slices.ContainsFunc(cfgs, func(c contract.Configuration) bool { return c.Name == name }) {
			continue
		}
		if to, _ := q.claimed(rev, name); to != nil && q.family(to) == ObjectFamily {
			return false
		}
	}
	return true
}

// backupAttention raises NoBackup on each service whose newest revision
// has a data box that keeps no backup (keepsNoBackup), naming the
// environments it runs in: the item the service's Fix list shows beside the
// Data section's warning. A service that runs nowhere raises nothing yet;
// targets that name no environment read as where it runs.
func (q *Query) backupAttention() []AttentionItem {
	var out []AttentionItem
	for _, s := range q.snap.Services {
		rev := NewestRevision(q.snap, s, readableRevision)
		if s.Template || s.Inferred() || rev == nil {
			continue
		}
		if len(s.Targets) == 0 {
			continue
		}
		where := "where it runs"
		if envs := q.targetEnvironments(s); len(envs) > 0 {
			where = "in " + andWords(envs)
		}
		for _, c := range rev.Contract.Configurations {
			if c.Ref == "" || !q.keepsNoBackup(rev, c.Name) {
				continue
			}
			out = append(out, AttentionItem{
				Entity: serviceEntityRef(s), Service: string(s.Key), Label: s.Name + ": " + c.Name + " keeps no backup " + where,
				Severity: severityWarning, Code: string(refusal.NoBackup), Category: categoryProvisioning, Source: rev.Source, Field: c.Name + ".backup",
				Summary:    c.Name + " keeps no backup",
				Reason:     c.Name + " keeps no backup " + where + ": if its data is lost there, nothing can bring it back",
				NextStep:   "Attach a backup to " + c.Name + " in the contract of " + s.Name + ", or set a backup bucket for point-in-time restore",
				NextAction: editContract(),
			})
		}
	}
	return out
}

// targetEnvironments are the environments s has a target in, sorted.
func (q *Query) targetEnvironments(s *ServiceRecord) []string {
	var envs []string
	for _, k := range s.Targets {
		if t := q.snap.Targets[k]; t != nil && t.Environment != "" && !slices.Contains(envs, t.Environment) {
			envs = append(envs, t.Environment)
		}
	}
	slices.Sort(envs)
	return envs
}

// andWords joins words as a sentence lists them, with no serial comma.
func andWords(ws []string) string {
	if len(ws) < 2 {
		return strings.Join(ws, "")
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " and " + ws[len(ws)-1]
}
