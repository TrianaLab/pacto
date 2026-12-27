package fleet

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// BackupFamily is the interface family of a backup offering.
const BackupFamily = prereq.BackupFamily

// The statuses of a BackupRun.
const (
	BackupSucceeded = "succeeded"
	BackupFailed    = "failed"
)

// MaxBackupRuns bounds the runs one Backups answer lists, newest first.
const MaxBackupRuns = 20

// BackupsQuery names one data box: a configuration of a service that claims
// a data offering (PostgreSQL, a bucket, a volume), in one environment
// (empty: the one its targets run in).
type BackupsQuery struct {
	Service, Configuration, Environment string
	// StageNamespace is where the service's Stage in Environment delivers it,
	// as the delivery API names it: the namespace the runs are read in when
	// the fleet holds no target of the service there yet (a box a Stage
	// delivers that no snapshot observed; Back up now ran there all the same).
	StageNamespace string
}

// BackupsView is what a data box's Backups section reads: the backup policy
// attached to it (nil for none), the restores its offering offers, the
// backup runs in the namespace it runs in and the range a restore reaches.
// Unread says why Pacto cannot tell the runs or the restores; runs it
// cannot read are never listed.
type BackupsView struct {
	Service       string        `json:"service"`
	Configuration string        `json:"configuration"`
	Environment   string        `json:"environment,omitempty" doc:"The environment the runs were read in"`
	Namespace     string        `json:"namespace,omitempty" doc:"The namespace the runs were read in"`
	Policy        *BackupPolicy `json:"policy" doc:"The backup policy attached to the data box; null for none"`
	Restore       []string      `json:"restore" doc:"What the data box's offering restores (x-pacto-restore): snapshot, pointInTime or namespace; empty when it declares none"`
	Runs          []BackupRun   `json:"runs" doc:"The backup runs of the data box, newest first, at most 20"`
	Range         *BackupRange  `json:"range" doc:"The range a restore can return to; null when no backup is kept"`
	Unread        string        `json:"unread,omitempty" doc:"Why Pacto cannot tell the runs or the restores"`
	// NoBackup is the one rule for a box that keeps no backup
	// (keepsNoBackup), which the service's NoBackup attention item reads too.
	NoBackup bool `json:"noBackup,omitempty" doc:"True when the data box keeps no backup: its offering keeps backups, no backup policy is attached and it records its changes in no bucket. The service's NoBackup attention item reads the same rule"`
	// NotDelivered is set when the version running in Environment lacks
	// the data box: no run, range or action belongs to it there yet.
	NotDelivered *BackupsNotDelivered `json:"notDelivered,omitempty" doc:"Set when the version running in the environment does not have the data box yet: the newest version adds it and is not delivered there. No run or range is read"`
	// Pending is filled by the dashboard from the delivery API (cold test 7,
	// blocker 1): the restores and backups of this data box that are asked
	// for and not done, read from their operation records.
	Pending []PendingOperation `json:"pending,omitempty" doc:"The restores and backups of the data box asked for and not done yet, newest first, from their operation records"`
	// Ended is filled the same way (cold test 12 B3): the restores and
	// backups of this data box that ended without running (superseded,
	// expired, withdrawn, refused or failed), so a request never vanishes:
	// it stays listed with why it ended.
	Ended []PendingOperation `json:"ended,omitempty" doc:"The restores and backups of the data box that ended without succeeding (superseded, expired, withdrawn, refused, failed), newest first, at most 5, each with its outcome and why"`
}

// PendingOperation is a restore or a backup of a data box that was asked
// for and is not done: its operation record, as every page names it.
type PendingOperation struct {
	Namespace string `json:"namespace" doc:"The namespace of the operation record"`
	Name      string `json:"name" doc:"The operation record's name"`
	Type      string `json:"type" enum:"restore,backup" doc:"What was asked"`
	Phase     string `json:"phase" doc:"Where it is: Held when it waits for a person"`
	Question  string `json:"question,omitempty" doc:"What a person is asked, and of whom, when it waits"`
	// Owners are the teams Question asks, its plan's floor (R15-fields): a
	// reader names who is asked from here, never from the question's words.
	Owners   []string `json:"owners,omitempty" doc:"The teams that may answer while it waits; empty means no team is declared: nobody may answer when identities.requireOwnerTeam is true (the default), else any person"`
	By       string   `json:"by,omitempty" doc:"Who asked for it"`
	Created  string   `json:"created,omitempty" doc:"When it was asked for, RFC 3339"`
	Outcome  string   `json:"outcome,omitempty" doc:"How it ended, for an ended one: Superseded, Expired, Cancelled, Rejected, Failed or Errored"`
	Reason   string   `json:"reason,omitempty" doc:"Why it ended, for an ended one"`
	Finished string   `json:"finished,omitempty" doc:"When it ended, RFC 3339, for an ended one"`
}

// BackupsNotDelivered names the version that brings a data box to the
// environment, the one it was added in when that is older and the one that
// runs instead in the environment.
type BackupsNotDelivered struct {
	Version string `json:"version" doc:"The newest version that has the data box: the version a delivery brings it with. A version a newer publish replaced never arrives"`
	Added   string `json:"added,omitempty" doc:"The oldest version newer than what runs that has the data box, when it is older than version: the version it was added in"`
	Running string `json:"running" doc:"The version running in the environment, which does not have it"`
}

// BackupPolicy is the configuration of a backup offering attached to a data
// box, and the schedule, retention and kind it declares.
type BackupPolicy struct {
	Offering      string `json:"offering" doc:"The backup offering"`
	Configuration string `json:"configuration" doc:"The configuration of the service that claims it"`
	Schedule      string `json:"schedule,omitempty" doc:"When a backup runs, as a cron expression"`
	Retention     string `json:"retention,omitempty" doc:"How long a backup is kept, such as 30d"`
	Kind          string `json:"kind,omitempty" doc:"How it backs up: databaseNative, fileCopy or csiSnapshot"`
}

// BackupRun is one backup that completed or failed.
type BackupRun struct {
	Name   string `json:"name" doc:"What a restore names as its snapshot"`
	Kind   string `json:"kind" doc:"The object that holds it, as Kind.group"`
	At     string `json:"at,omitempty" doc:"When it completed or failed (RFC 3339)"`
	Status string `json:"status" enum:"succeeded,failed"`
	Reason string `json:"reason,omitempty" doc:"Why it failed"`
}

// BackupRange is the recovery record of a data box in one environment
// (cold test 11 B3): the earliest and the latest moment a restore can
// return to, and whether any moment between them is reachable (a
// continuous log) or only the moments its backups were taken. The data
// page, its summary, the restore dialog and the restore gate all read
// this one record (Recovery), and a moment outside it is refused by each
// (Refusal).
type BackupRange struct {
	From       string `json:"from,omitempty" doc:"The earliest moment a restore reaches (RFC 3339)"`
	To         string `json:"to,omitempty" doc:"The latest moment a restore reaches (RFC 3339): now for a continuous log, else the newest backup"`
	Continuous bool   `json:"continuous" doc:"Any moment from from to to is reachable through a continuous log; false: only the moments of the backups"`
	Since      string `json:"since,omitempty" enum:"created,retention,backup" doc:"What from is: when the database's log starts (created), the start of its log's retention (retention) or the oldest kept backup (backup)"`
	Days       int32  `json:"days,omitempty" doc:"How many days the continuous log keeps; 0 without one"`
	Via        string `json:"via,omitempty" doc:"What keeps the continuous log, as Kind name"`
}

// ContinuousLog is a continuous archive a point-in-time restore replays,
// such as a CloudNativePG cluster's WAL archive: the object that keeps it,
// how many days it keeps and its first recoverability point, else when the
// object was created ("" when unknown).
type ContinuousLog struct {
	Name  string `json:"name" doc:"The object that keeps the log"`
	Days  int32  `json:"days" doc:"How many days the log keeps"`
	Since string `json:"since,omitempty" doc:"The first moment the log can return to, else when its object was created (RFC 3339); absent when unknown"`
	Via   string `json:"via,omitempty" doc:"What keeps it, as Kind name and its retention"`
}

// BackupReader reads, as the caller, the backups in namespace that completed
// or failed and the continuous logs a point-in-time restore there replays.
type BackupReader func(ctx context.Context, namespace string) ([]BackupRun, []ContinuousLog, error)

// Backups answers bq from the service's newest revision: its configuration
// bq names is the data box; a value at any input of it that names another
// configuration whose offering's interface family is backup is its policy,
// and the box's offering schema says what it restores. With a policy and a
// restore, or a restore of a point in time (a box with no policy can keep
// its own WAL archive, cold test 11 B3), read (nil reads none) lists the
// runs and the continuous logs, in the namespace the service runs in, whose name holds <service>-<configuration>-<environment>
// of the box or the policy: how the resource name of its claim starts.
func (q *Query) Backups(ctx context.Context, bq BackupsQuery, read BackupReader, now time.Time) (*BackupsView, error) {
	s, err := q.resolveService(bq.Service)
	if err != nil {
		return nil, err
	}
	rev := NewestRevision(q.snap, s, readableRevision)
	if rev == nil || !slices.ContainsFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == bq.Configuration }) {
		return nil, &NotFoundError{Kind: "configuration", ID: bq.Service + "/" + bq.Configuration}
	}
	v := &BackupsView{Service: s.Name, Configuration: bq.Configuration, Restore: []string{}, Runs: []BackupRun{}}
	v.Policy = q.backupPolicy(rev, bq.Configuration)
	box, ok := q.configurationSchema(rev, bq.Configuration)
	if !ok {
		v.Unread = "Pacto cannot read the offering schema of configuration " + bq.Configuration + ", so it cannot tell what it restores"
		return v, nil
	}
	v.Restore = append(v.Restore, schemax.Restores(box)...)
	v.NoBackup = q.keepsNoBackup(rev, bq.Configuration)
	// a box with no policy is read only when it can keep its own log
	if len(v.Restore) == 0 || v.Policy == nil && !slices.Contains(v.Restore, schemax.RestorePointInTime) {
		return v, nil
	}
	v.Environment, v.Namespace = q.backupTarget(s, bq.Environment)
	if v.Namespace == "" {
		v.Namespace = bq.StageNamespace
	}
	if v.NotDelivered = q.notDelivered(s, rev, v.Environment, bq.Configuration); v.NotDelivered != nil {
		return v, nil
	}
	switch {
	case v.Namespace == "":
		v.Unread = s.Name + " runs in no namespace Pacto knows, so its backups cannot be read"
		return v, nil
	case read == nil:
		v.Unread = "this server reads no backups from the cluster"
		return v, nil
	}
	runs, logs, err := read(ctx, v.Namespace)
	if err != nil {
		v.Unread = "the backups in " + v.Namespace + " could not be read: " + err.Error()
		return v, nil
	}
	confs := []string{bq.Configuration}
	if v.Policy != nil {
		confs = append(confs, v.Policy.Configuration)
	}
	v.Runs = BoxRuns(runs, s.Name, v.Environment, confs...)
	v.Range = Recovery(v.Runs, BoxLogs(logs, s.Name, v.Environment, confs...), v.Restore, now)
	return v, nil
}

// notDelivered names rev's version and the one running in env when that
// one lacks configuration box: rev adds it and is not delivered there.
// Nil when the running revision has it or Pacto cannot tell which runs.
// What runs is the one revision every target in env is linked to, by
// digest or by version, as the service page names what each environment
// runs: one lifecycle for both.
func (q *Query) notDelivered(s *ServiceRecord, rev *ContractRevision, env, box string) *BackupsNotDelivered {
	run := q.runningIn(s, env)
	has := func(r *ContractRevision) bool {
		return r.Contract != nil && slices.ContainsFunc(r.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == box })
	}
	if run == nil || has(run) {
		return nil
	}
	// cold test 14 C9: it arrives with the newest version, since a newer
	// publish replaces an older one that waits; the version it was added
	// in (cold test 13 C5), the oldest revision newer than what runs that
	// has it, is named apart when it is older
	first := rev.Version
	for _, k := range s.Revisions {
		if r := q.snap.Revisions[k]; r != nil && has(r) && semver.Compare(r.Version, run.Version) > 0 && semver.Compare(r.Version, first) < 0 {
			first = r.Version
		}
	}
	nd := &BackupsNotDelivered{Version: rev.Version, Running: run.Version}
	if first != rev.Version {
		nd.Added = first
	}
	return nd
}

// runningIn is the one revision every target of s in env is linked to; nil
// when none is or they differ.
func (q *Query) runningIn(s *ServiceRecord, env string) *ContractRevision {
	var run *ContractRevision
	for _, k := range s.Targets {
		t := q.snap.Targets[k]
		if t == nil || t.Environment != env {
			continue
		}
		r := q.snap.Revisions[t.ContractRevision]
		if r == nil || run != nil && run.Key != r.Key {
			return nil
		}
		run = r
	}
	return run
}

// backupPolicy is the policy attached to configuration box of rev: the
// first configuration, in value order, that a value of box names and whose
// offering's interface family is backup; nil for none.
func (q *Query) backupPolicy(rev *ContractRevision, box string) *BackupPolicy {
	cfgs := rev.Contract.Configurations
	for _, name := range prereq.ValueStrings(cfgs[slices.IndexFunc(cfgs, func(c contract.Configuration) bool { return c.Name == box })].Values) {
		i := slices.IndexFunc(cfgs, func(c contract.Configuration) bool { return c.Name == name && name != box })
		if i < 0 {
			continue
		}
		to, _ := q.claimed(rev, name)
		if to == nil || q.family(to) != BackupFamily {
			continue
		}
		vals := cfgs[i].Values
		p := &BackupPolicy{Offering: to.Contract.Service.Name, Configuration: name}
		p.Schedule, _ = vals["schedule"].(string)
		p.Kind, _ = vals["method"].(string)
		if days, ok := vals["retentionDays"]; ok {
			p.Retention = fmt.Sprint(days) + "d"
		}
		return p
	}
	return nil
}

// family is the interface family of the offering rev, or of the interface
// it implements; "" when Pacto cannot tell.
func (q *Query) family(rev *ContractRevision) string {
	if impl := rev.Contract.Service.Implements; rev.Contract.Interface == nil && impl != nil {
		rev = q.revisionAt(impl.Ref)
	}
	if rev == nil || rev.Contract.Interface == nil {
		return ""
	}
	return rev.Contract.Interface.Family
}

// configurationSchema is the offering schema configuration name of rev
// selects, parsed; false when it cannot be read.
func (q *Query) configurationSchema(rev *ContractRevision, name string) (map[string]any, bool) {
	to, path := q.claimed(rev, name)
	if to == nil {
		return nil, false
	}
	data, why := readBundleFile(to, path, maxSchemaBytes)
	doc, err := schemax.Parse(data, path)
	return doc, why == "" && err == nil
}

// ConfigurationOffering is the offering schema configuration name of key's
// revision digest selects, parsed, and that offering's interface family
// ([Query.family]); false when the snapshot holds no such revision or its
// schema does not read. The host rule judges a holder of another offering
// of the same family by it (sec-c SEC-C3-SUPPLY-02).
func (q *Query) ConfigurationOffering(key ServiceKey, digest, name string) (map[string]any, string, bool) {
	for _, rev := range q.snap.Revisions {
		if rev.ServiceKey != key || rev.Digest != digest || rev.Contract == nil ||
			!slices.ContainsFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == name }) {
			continue
		}
		to, path := q.claimed(rev, name)
		if to == nil {
			return nil, "", false
		}
		data, why := readBundleFile(to, path, maxSchemaBytes)
		doc, err := schemax.Parse(data, path)
		if why != "" || err != nil {
			return nil, "", false
		}
		return doc, q.family(to), true
	}
	return nil, "", false
}

// claimed is the offering revision configuration name of rev claims and
// the path of the schema it selects there (refSchemaFile), else the
// revision its ref pins by digest, which an import that rewrote the
// repository keeps; nil when neither is in the view.
func (q *Query) claimed(rev *ContractRevision, name string) (*ContractRevision, string) {
	if to, path := refSchemaFile(q.snap, rev, name); to != nil {
		return to, path
	}
	cfg := rev.Contract.Configurations[slices.IndexFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == name })]
	to := q.revisionAt(cfg.Ref)
	if to == nil {
		return nil, ""
	}
	sel, _, _ := validation.SelectConfiguration(cfg, to.Contract)
	return to, sel.Schema
}

// backupTarget is the environment and namespace s runs in: its first
// target, by key, in env (any environment when env is empty).
func (q *Query) backupTarget(s *ServiceRecord, env string) (string, string) {
	for _, k := range slices.Sorted(slices.Values(s.Targets)) {
		if t := q.snap.Targets[k]; env == "" || t.Environment == env {
			return cmp.Or(env, t.Environment), t.Scope
		}
	}
	return env, ""
}

// Recovery is the recovery record of a data box (BackupRange) from its
// runs (BoxRuns, newest first), its continuous logs (BoxLogs) and what its
// offering restores, at now; nil when it keeps neither a log nor a
// completed backup. With a log and an offering that restores a point in
// time, any moment from the later of the log's first point and the start
// of its retention, to now, is reachable; else only the backups' moments.
func Recovery(runs []BackupRun, logs []ContinuousLog, restore []string, now time.Time) *BackupRange {
	if slices.Contains(restore, schemax.RestorePointInTime) {
		var r *BackupRange
		for _, l := range logs {
			if l.Days <= 0 {
				continue
			}
			from, since := now.Add(-time.Duration(l.Days)*24*time.Hour).UTC(), "retention"
			if t, err := time.Parse(time.RFC3339, l.Since); err == nil && t.After(from) {
				from, since = t.UTC(), "created"
			}
			if f := from.Format(time.RFC3339); r == nil || f < r.From {
				r = &BackupRange{From: f, To: now.UTC().Format(time.RFC3339), Continuous: true, Since: since, Days: l.Days, Via: l.Via}
			}
		}
		if r != nil {
			return r
		}
	}
	var r *BackupRange
	for _, run := range runs { // newest first
		if run.Status != BackupSucceeded || run.At == "" {
			continue
		}
		if r == nil {
			r = &BackupRange{To: run.At, Since: "backup"}
		}
		r.From = run.At
	}
	return r
}

// Refusal is why a restore to the moment at cannot be done from r, "" when
// it can: a moment outside the record, or any moment but a backup's when
// it keeps no continuous log. The restore dialog and the restore gate both
// judge a point in time by it.
func (r *BackupRange) Refusal(at time.Time) string {
	switch {
	case r == nil:
		return "there is nothing to restore from: no backup yet, and point-in-time restore needs a backup bucket"
	case !r.Continuous:
		return "it returns only to one of its backups: point-in-time restore needs a backup bucket"
	}
	from, _ := time.Parse(time.RFC3339, r.From)
	to, _ := time.Parse(time.RFC3339, r.To)
	switch {
	case at.Before(from):
		why := map[string]string{"created": "it recorded no changes before then", "retention": "it keeps changes for " + fmt.Sprint(r.Days) + " days"}[r.Since]
		return "the earliest moment it can return to is " + r.From + ": " + why
	case at.After(to):
		return "the latest moment it can return to is " + r.To
	}
	return ""
}

// BoxLogs is the continuous logs of logs that belong to a data box: those
// whose object's name holds <service>-<configuration>-<env> of one of
// configurations, the rule BoxRuns reads runs by.
func BoxLogs(logs []ContinuousLog, service, env string, configurations ...string) []ContinuousLog {
	mine := claimPrefixes(service, env, configurations)
	return slices.DeleteFunc(slices.Clone(logs), func(l ContinuousLog) bool {
		return !slices.ContainsFunc(mine, func(n string) bool { return strings.Contains(l.Name, n) })
	})
}

// claimPrefixes is claimPrefix of each of configurations.
func claimPrefixes(service, env string, configurations []string) []string {
	mine := make([]string, len(configurations))
	for i, c := range configurations {
		mine[i] = claimPrefix(service, c, env)
	}
	return mine
}

// BoxRuns is the backup inventory of a data box: the runs of runs, at most
// MaxBackupRuns, whose name holds <service>-<configuration>-<env> of one of
// configurations (the box and the backup policy attached to it). The
// Backups answer, and so the restore dialog, and the restore gate read a
// box's backups through this one rule.
func BoxRuns(runs []BackupRun, service, env string, configurations ...string) []BackupRun {
	mine := claimPrefixes(service, env, configurations)
	out := []BackupRun{}
	for _, r := range runs {
		if len(out) < MaxBackupRuns && slices.ContainsFunc(mine, func(n string) bool { return strings.Contains(r.Name, n) }) {
			out = append(out, r)
		}
	}
	return out
}

// ValueStrings is every string in values, a configuration's values, in key
// order: the configuration names a box's values attach.
func ValueStrings(values any) []string { return prereq.ValueStrings(values) }

// claimPrefix is how the resource name of the claim of service's
// configuration in env starts (delivery.ResourceName): a DNS label.
func claimPrefix(service, configuration, env string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, strings.ToLower(service+"-"+configuration+"-"+env))
}
