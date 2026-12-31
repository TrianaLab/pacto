package delivery

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// NamespaceView is what a reader sees of a restore's target namespace:
// whether it exists and the objects a restore would replace there, or why
// it could not tell. Unreadable is never empty.
type NamespaceView struct {
	Exists  bool
	Objects []string
	Why     string
}

// RestoreKind is one kind a restore replaces, as an API resource.
type RestoreKind struct{ Group, Version, Resource, Kind string }

// RestoreKinds are the kinds PlanSources.Namespace lists: workloads and the
// volumes their data lives on.
// ponytail: these four; list more kinds if an offering restores others.
var RestoreKinds = []RestoreKind{
	{"apps", "v1", "deployments", "Deployment"},
	{"apps", "v1", "statefulsets", "StatefulSet"},
	{"apps", "v1", "daemonsets", "DaemonSet"},
	{"", "v1", "persistentvolumeclaims", "PersistentVolumeClaim"},
}

// restoreRefusal is why a restore is rejected before any gate runs, or "".
func restoreRefusal(spec OperationSpec) string {
	r := spec.Params.Restore
	switch {
	case spec.Type == TypeBackup && r != nil && (r.Snapshot != "" || r.PointInTime != "" || r.TargetNamespace != ""):
		return "NoBackup: a backup names only the configuration it backs up (params.restore.configuration)"
	case spec.Type != TypeRestore:
		return ""
	case r == nil:
		return "NoRestore: a restore names what it restores (params.restore)"
	case r.Snapshot != "" && r.PointInTime != "":
		return "NoRestore: a restore takes a snapshot or a point in time, not both"
	case r.TargetNamespace != "" && !k8sname.Label(r.TargetNamespace):
		return "NoRestore: the target namespace " + r.TargetNamespace + " is no DNS label"
	}
	if r.PointInTime != "" {
		if _, err := time.Parse(time.RFC3339, r.PointInTime); err != nil {
			return "NoRestore: the point in time " + r.PointInTime + " is no RFC 3339 time"
		}
	}
	return ""
}

// BackupInventory is the backups and continuous logs in a namespace as a
// reader lists them, or why it could not (Why, never empty then).
type BackupInventory struct {
	Runs []Backup
	Logs []fleet.ContinuousLog
	Why  string
}

// BackupSource is the PlanSources that also lists the backups and the
// continuous logs in a namespace: the restore gate reads the same
// inventory the restore dialog lists (fleet.BoxRuns and fleet.BoxLogs over
// it, into one recovery record, fleet.Recovery).
type BackupSource interface {
	Backups(ctx context.Context, namespace string) ([]Backup, error)
	ContinuousLogs(ctx context.Context, namespace string) ([]fleet.ContinuousLog, error)
}

// ReadBackups is the inventory of namespace through src, nil when src lists
// no backups.
func ReadBackups(ctx context.Context, src any, namespace string) *BackupInventory {
	bs, ok := src.(BackupSource)
	if !ok {
		return nil
	}
	runs, err := bs.Backups(ctx, namespace)
	if err != nil {
		return &BackupInventory{Why: err.Error()}
	}
	logs, err := bs.ContinuousLogs(ctx, namespace)
	if err != nil {
		return &BackupInventory{Why: err.Error()}
	}
	return &BackupInventory{Runs: runs, Logs: logs}
}

// assembleRestore gathers a restore's input: the revision running in the
// Stage's environment, read only when the restore names it, and the target
// namespace as the reader sees it.
func assembleRestore(ctx context.Context, src PlanSources, in PlanInput, stage StageObject) PlanInput {
	in.From, in.To = Revision{}, Revision{}
	pactos, listErr := src.Pactos(ctx)
	var pointer Revision
	if stage.Status.Pointer != "" {
		_, pointer = src.Revisions(ctx, stage, stage.Status.Pointer, stage.Status.Pointer)
	}
	in.Running, in.RunningWhy, in.RunningCause = runningRevision(ctx, stage, pointer, pactos, listErr)
	if to := in.Spec.Params.To; to != "" {
		in.To = Revision{ContractRef: to, Err: "not read: only the revision running in " + stage.Spec.Environment + " is"}
		if in.RunningWhy == "" && sameRef(to, in.Running) {
			in.To = src.Contract(ctx, stage, to)
		}
	}
	if r := in.Spec.Params.Restore; r != nil && in.Spec.Type == TypeRestore {
		v := src.Namespace(ctx, cmp.Or(r.TargetNamespace, stage.Metadata.Namespace))
		in.RestoreTarget = &v
		in.Backups = ReadBackups(ctx, src, stage.Metadata.Namespace)
	}
	return in
}

// planRestoreOp plans a restore or a backup: pacto.restore judges what a
// restore brings back and where and pacto.destructive asks a person when it
// replaces data, pacto.backup judges what a backup takes, and the plan
// carries the one change the adapter receives.
func planRestoreOp(in PlanInput, p *Plan) {
	backup := in.Spec.Type == TypeBackup
	if in.Spec.Params.Restore == nil { // a backup that names no configuration
		in.Spec.Params.Restore = &RestoreParams{}
	}
	changeOf, verb := restoreChange, "restore"
	if backup {
		changeOf, verb = backupChange, "backup"
	}
	change, notes := changeOf(in)
	if change != nil {
		p.Provision = &ProvisionPlan{Environment: in.Stage.Environment, Revision: in.Spec.Params.To, Changes: []ProvisionChange{*change}}
		if want := in.Spec.Params.PlanDigest; want != "" && want != ProvisionPlanDigest(p.Provision.Changes) {
			notes = append(notes, note{Fail, refusal.PlanStale, "plan the " + verb + " again and review it",
				"the " + verb + " differs from the one this operation was raised and approved for (" + short(want) + ")"})
		}
	}
	what := cmp.Or(in.Spec.Params.Restore.Configuration, "the configuration that keeps a backup")
	if change != nil {
		what = change.Configuration
	}
	gate, pass := GateRestore, "the backup of "+what+" may be restored as asked"
	if backup {
		gate, pass = GateBackup, "a backup of "+protectedBy(in.To, what)+" may be taken now"
	}
	v := gateVerdict(gate, pass, notes)
	if v.Result == Unknown {
		v.Cause = keptCause(in)
	}
	p.Verdicts = append(p.Verdicts, v)
	if !backup {
		p.Verdicts = append(p.Verdicts, restoreDestructive(change))
	}
	if slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Result == Unknown }) {
		p.Floor = Floor{Human: true, Decision: Approve, Owners: serviceTeam(in)}
		if slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Result == Unknown && v.Gate != GateDestructive }) {
			p.Floor.Decision = AcceptUnknown
		}
		p.Question = restoreQuestion(in, change, p.Verdicts)
	}
}

// keptRequest is the configuration conf names (none: the one whose offering
// keeps a backup) of the revision running in the Stage's environment and
// its request, or nil and the notes of the verb's gate when it cannot be
// told.
func keptRequest(in PlanInput, conf, verb string) (string, *request, []note) {
	env, stage := in.Stage.Environment, in.Spec.Stage
	switch {
	case in.RunningWhy != "":
		return "", nil, []note{{result: Unknown, msg: "Pacto cannot tell the revision running in " + env + ": " + in.RunningWhy}}
	case !sameRef(in.Spec.Params.To, in.Running):
		return "", nil, []note{{Fail, refusal.ProvisionNotRunning, "pacto delivery plan --type " + verb + " --stage " + stage,
			short(in.Spec.Params.To) + " is not the revision running in " + env + " (" + short(in.Running) + "); a " + verb + " acts on the running revision's backup"}}
	}
	reqs, unknown := provisionRequests(in.To, env)
	if conf == "" {
		// none named: the one configuration whose offering keeps a backup
		var kept []string
		for name, q := range reqs {
			if keepsBackup(q) {
				kept = append(kept, name)
			}
		}
		slices.Sort(kept)
		switch {
		case len(kept) == 1:
			conf = kept[0]
		case len(kept) > 1:
			return "", nil, []note{{Fail, refusal.ParameterRequired, "name the configuration to " + verb + ": one of " + strings.Join(kept, ", "),
				"several configurations of " + short(in.Spec.Params.To) + " keep a backup"}}
		case len(unknown) > 0 || reqs == nil:
			return "", nil, []note{{result: Unknown, msg: "Pacto could not read the offerings of " + short(in.Spec.Params.To) + ", so it cannot tell which configuration keeps a backup"}}
		default:
			return "", nil, []note{{Fail, keptRefusal(verb), "add a configuration whose offering keeps a backup",
				"no configuration of " + short(in.Spec.Params.To) + " keeps a backup a " + verb + " can act on"}}
		}
	}
	req := reqs[conf]
	switch {
	case req == nil && (len(unknown) > 0 || reqs == nil):
		return "", nil, []note{{result: Unknown, msg: "Pacto could not read the " + verb + " offering of configuration " + conf}}
	case req == nil:
		return "", nil, notKept(in, conf, verb)
	}
	return conf, req, nil
}

// keptCause is the raw reason keptRequest could not read the offerings of
// the running revision, kept apart from the verdict's plain words (its
// Cause), "" when it read them or never got that far.
func keptCause(in PlanInput) string {
	if in.RunningWhy != "" {
		return ""
	}
	_, unknown := provisionRequests(in.To, in.Stage.Environment)
	return strings.Join(unknown, "; ")
}

// notKept is why configuration conf of the running revision has no
// request: the revision lacks it, as when the version that adds it is
// published and not delivered to the environment yet, or it names no
// offering.
func notKept(in PlanInput, conf, verb string) []note {
	env := in.Stage.Environment
	if in.To.Bundle != nil && !slices.ContainsFunc(in.To.Bundle.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == conf }) {
		then := map[string]string{"backup": "back it up", "restore": "restore it"}[verb]
		return []note{{Fail, keptRefusal(verb), "deliver the version that adds " + conf + " to " + env + " first, then " + then,
			"configuration " + conf + " is not in " + in.Stage.Service.Name + " " + in.To.Bundle.Contract.Service.Version + ", the version running in " + env}}
	}
	return []note{{Fail, keptRefusal(verb), "name a configuration whose offering keeps a backup",
		"configuration " + conf + " names no offering in " + short(in.Spec.Params.To)}}
}

// keptRefusal is the code of verb's refusal: a backup has its own.
func keptRefusal(verb string) refusal.Code {
	if verb == "backup" {
		return refusal.BackupNotAllowed
	}
	return refusal.RestoreNotAllowed
}

// keepsBackup reports whether q's offering keeps a backup: it lists a
// snapshot or a point in time under x-pacto-restore.
func keepsBackup(q *request) bool {
	return slices.ContainsFunc(schemax.Restores(q.doc), func(s string) bool { return s != schemax.RestoreNamespace })
}

// keptChange is the change of action on configuration conf, asked of req.
func keptChange(in PlanInput, action, conf string, req *request) *ProvisionChange {
	env := in.Stage.Environment
	c := &ProvisionChange{Action: action, Namespace: in.Namespace,
		Name:          ResourceName(in.Stage.Service.Domain, in.Stage.Service.Name, conf, env),
		Configuration: conf, Offering: req.offering, OfferingRepository: req.repo, OfferingDigest: req.digest,
		Class: req.renderClass(), Adapter: req.adapter, AdapterDigest: req.adapterDigest,
		Stateful: req.stateful, DeletionPolicy: DeletionDelete}
	if c.Stateful {
		c.DeletionPolicy = DeletionOrphan
	}
	return c
}

// backupChange is the backup change in asks for, nil when it cannot be
// told, and the notes of pacto.backup.
func backupChange(in PlanInput) (*ProvisionChange, []note) {
	conf, req, notes := keptRequest(in, in.Spec.Params.Restore.Configuration, "backup")
	switch {
	case req == nil:
		return nil, notes
	case !keepsBackup(req):
		return nil, []note{{Fail, refusal.BackupNotAllowed, "name a configuration whose offering keeps a backup",
			"offering " + req.offering + " of configuration " + conf + " keeps no backup a backup can take"}}
	}
	return keptChange(in, ProvisionBackup, conf, req), nil
}

// restoreChange is the restore change in asks for, nil when it cannot be
// told, and the notes of pacto.restore.
func restoreChange(in PlanInput) (*ProvisionChange, []note) {
	r := *in.Spec.Params.Restore
	conf, req, notes := keptRequest(in, r.Configuration, "restore")
	if req == nil {
		return nil, notes
	}
	r.Configuration = conf
	r.TargetNamespace = cmp.Or(r.TargetNamespace, in.Namespace)
	notes = append(restoreSourceNotes(req, r, in.Namespace), restoreInventoryNotes(in, r, schemax.Restores(req.doc))...)
	c := keptChange(in, ProvisionRestore, conf, req)
	c.Restore = &r
	return c, append(notes, restoreTargetNotes(in, c)...)
}

// restoreSourceNotes judges whether the offering of req offers restore r:
// a backup at all, the snapshot or point in time asked, and another
// namespace than the backup came from (ns).
func restoreSourceNotes(req *request, r RestoreParams, ns string) []note {
	var notes []note
	sources := schemax.Restores(req.doc)
	switch {
	case !keepsBackup(req):
		notes = append(notes, note{Fail, refusal.RestoreNotAllowed, "name a configuration whose offering keeps a backup",
			"offering " + req.offering + " of configuration " + r.Configuration + " keeps no backup a restore can bring back"})
	case r.PointInTime != "" && !slices.Contains(sources, schemax.RestorePointInTime):
		notes = append(notes, note{Fail, refusal.RestoreNotAllowed, "restore a snapshot of it instead",
			"offering " + req.offering + " restores no point in time"})
	case r.Snapshot != "" && !slices.Contains(sources, schemax.RestoreSnapshot):
		notes = append(notes, note{Fail, refusal.RestoreNotAllowed, "restore a point in time instead",
			"offering " + req.offering + " restores no snapshot"})
	}
	if r.TargetNamespace != ns && !slices.Contains(sources, schemax.RestoreNamespace) {
		notes = append(notes, note{Fail, refusal.RestoreNotAllowed, "restore into " + ns + "; the restored data lands beside the running one",
			"offering " + req.offering + " restores only into the namespace the backup came from (" + ns + ")"})
	}
	return notes
}

// restoreInventoryNotes judges whether what a restore asks for exists,
// from the recovery record the restore dialog reads (fleet.Recovery over
// fleet.BoxRuns and fleet.BoxLogs): a named snapshot must be a completed
// backup of the box, a point in time must fall inside the record (cold
// test 11 B3), and a restore that names neither needs one completed
// backup. An inventory not read is not judged, and one that could not be
// read is unknown.
func restoreInventoryNotes(in PlanInput, r RestoreParams, restore []string) []note {
	if in.Backups == nil {
		return nil
	}
	if in.Backups.Why != "" {
		return []note{{result: Unknown, msg: "Pacto could not read the backups of " + r.Configuration + ", so it cannot tell whether one exists"}}
	}
	runs := make([]fleet.BackupRun, 0, len(in.Backups.Runs))
	for _, b := range Completed(in.Backups.Runs) {
		runs = append(runs, fleet.BackupRun{Name: b.Name, Kind: b.Kind, At: b.Taken, Status: fleet.BackupSucceeded})
	}
	// the box and the configurations its values attach (its backup policy), as fleet.Backups reads them
	confs, cfgs := []string{r.Configuration}, in.To.Bundle.Contract.Configurations
	box := cfgs[slices.IndexFunc(cfgs, func(x contract.Configuration) bool { return x.Name == r.Configuration })]
	for _, v := range fleet.ValueStrings(box.Values) {
		if v != r.Configuration && slices.ContainsFunc(cfgs, func(x contract.Configuration) bool { return x.Name == v }) {
			confs = append(confs, v)
		}
	}
	svc, env := in.Stage.Service.Name, in.Stage.Environment
	mine := fleet.BoxRuns(runs, svc, env, confs...)
	if r.PointInTime != "" && in.Now.IsZero() {
		return []note{{result: Unknown, msg: "Pacto cannot tell the time, so it cannot tell whether " + r.PointInTime + " is inside the range " + r.Configuration + " can return to"}}
	}
	if r.PointInTime != "" {
		at, _ := time.Parse(time.RFC3339, r.PointInTime) // restoreRefusal admitted it
		if why := fleet.Recovery(mine, fleet.BoxLogs(in.Backups.Logs, svc, env, confs...), restore, in.Now).Refusal(at); why != "" {
			return []note{{Fail, refusal.RestoreNotAllowed, "pick a moment inside the range " + r.Configuration + " can return to, or one of its backups",
				"pointInTime: The configuration " + r.Configuration + " cannot return to " + r.PointInTime + ": " + why}}
		}
		return nil
	}
	switch {
	case len(mine) == 0:
		return []note{{Fail, refusal.RestoreNotAllowed, "back it up first, or restore a point in time",
			"no backup to restore from: " + r.Configuration + " has no completed backup in " + env}}
	case r.Snapshot != "" && !slices.ContainsFunc(mine, func(b fleet.BackupRun) bool { return b.Name == r.Snapshot }):
		return []note{{Fail, refusal.RestoreNotAllowed, "pick one of the completed backups of " + r.Configuration,
			"no backup " + r.Snapshot + " to restore from: it is not a completed backup of " + r.Configuration}}
	}
	return nil
}

// restoreTargetNotes judges where c restores to and fills what it replaces:
// the namespace the backup came from, whose objects it replaces, or a new
// namespace a person names. Any other namespace is refused, and a target
// Pacto cannot read is unknown, never a pass.
func restoreTargetNotes(in PlanInput, c *ProvisionChange) []note {
	tn, view := c.Restore.TargetNamespace, in.RestoreTarget
	if tn != in.Namespace && in.Class != ClassHuman && in.Class != ClassBreakGlass {
		return []note{{Fail, refusal.RestoreNotAllowed, "ask a person to name the new namespace, or restore into " + in.Namespace,
			"only a person names a new namespace to restore into, and a " + string(in.Class) + " raised this restore into " + tn}}
	}
	switch {
	case view == nil || view.Why != "":
		why := "it was not read"
		if view != nil {
			why = view.Why
		}
		return []note{{result: Unknown, msg: "Pacto cannot read namespace " + tn + ", so it cannot tell what the restore replaces: " + why}}
	case tn != in.Namespace && view.Exists:
		return []note{{Fail, refusal.RestoreNotAllowed, "restore into " + in.Namespace + ", the namespace the backup came from, or into a new namespace",
			"namespace " + tn + " exists and is not the one the backup came from (" + in.Namespace + ")"}}
	}
	c.Replaces = view.Objects[:min(len(view.Objects), MaxListedObjects)]
	c.Destructive = len(view.Objects) > 0
	return nil
}

// restoreDestructive asks a person for a restore that replaces data,
// listing what it replaces; it never passes one.
func restoreDestructive(c *ProvisionChange) Verdict {
	if c == nil || !c.Destructive {
		return gateVerdict(GateDestructive, "the restore replaces no object", nil)
	}
	return gateVerdict(GateDestructive, "", []note{{Unknown, refusal.DestructiveNeedsPerson, "approve it as a person",
		restoreReplaces(c)}})
}

// restoreReplaces names what a destructive restore replaces by its target
// and its mode (cold test 11 C11): the data the service reads there comes
// back from the backup or the moment asked, in the words the restore
// dialog uses. The objects it replaces stay in the change (Replaces) for
// the record, never as raw kinds in the sentence.
func restoreReplaces(c *ProvisionChange) string {
	return "restoring " + cmp.Or(c.Configuration, "its configuration") + " from " + restoreFrom(*c.Restore) + " replaces the data in " + c.Restore.TargetNamespace +
		"; the current data is snapshotted before anything changes, so you can go back to it"
}

// restoreFrom names where restore r starts from: the backup or the moment
// asked, else the newest backup.
func restoreFrom(r RestoreParams) string {
	switch {
	case r.Snapshot != "":
		return "backup " + r.Snapshot
	case r.PointInTime != "":
		return "the moment " + r.PointInTime
	}
	return "the newest backup"
}

// restoreQuestion asks a person about the restore and why Pacto cannot
// answer.
func restoreQuestion(in PlanInput, c *ProvisionChange, verdicts []Verdict) string {
	r := in.Spec.Params.Restore
	conf := r.Configuration
	if c != nil {
		conf = c.Configuration
	}
	svc := in.Stage.Service.Name
	if in.Spec.Type == TypeBackup {
		what := "the data of " + svc
		if conf != "" {
			what = protectedBy(in.To, conf) + " of " + svc
		}
		return unknownsQuestion("Back up "+what+" now.", verdicts)
	}
	what := "the data of " + svc
	if conf != "" {
		what = conf + " of " + svc
	}
	q := "Restore " + what + " from " + restoreFrom(*r) + " into " + cmp.Or(r.TargetNamespace, in.Namespace) + "."
	if c != nil && c.Destructive {
		q = strings.TrimSuffix(q, ".") + ", replacing the data " + in.Stage.Service.Name + " reads there."
	}
	return unknownsQuestion(q, verdicts)
}

// unknownsQuestion is q, why Pacto cannot answer each gate it left unknown
// but pacto.destructive, and "Approve?".
func unknownsQuestion(q string, verdicts []Verdict) string {
	for _, v := range verdicts {
		if v.Result == Unknown && v.Gate != GateDestructive {
			q += " " + v.Gate + ": " + v.Message + "."
		}
	}
	return q + " Approve?"
}

// HandsOffIntent reports whether an operation of type typ succeeds by
// handing a signed intent to the provider's adapter: a provision, a
// restore, a backup or a delete-data. None moves the pointer.
func HandsOffIntent(typ string) bool {
	return typ == TypeProvision || typ == TypeRestore || typ == TypeBackup || typ == TypeDeleteData
}

// protectedBy is what a backup of configuration conf of rev protects, as
// a person names it (cold test 12 C10): the configurations whose values
// name conf (a backup policy attached to a database), else conf itself.
func protectedBy(rev Revision, conf string) string {
	if rev.Bundle == nil || rev.Bundle.Contract == nil {
		return conf
	}
	var by []string
	for _, c := range rev.Bundle.Contract.Configurations {
		for _, v := range c.Values {
			if s, _ := v.(string); s == conf && c.Name != conf {
				by = append(by, c.Name)
				break
			}
		}
	}
	if len(by) == 0 {
		return conf
	}
	return strings.Join(by, " and ")
}
