package fleet

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// BackupFamily is the interface family of a backup offering.
const BackupFamily = "backup"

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
	// NotDelivered is set when the version running in Environment lacks
	// the data box: no run, range or action belongs to it there yet.
	NotDelivered *BackupsNotDelivered `json:"notDelivered,omitempty" doc:"Set when the version running in the environment does not have the data box yet: the newest version adds it and is not delivered there. No run or range is read"`
	// Pending is filled by the dashboard from the delivery API (cold test 7,
	// blocker 1): the restores and backups of this data box that are asked
	// for and not done, read from their operation records.
	Pending []PendingOperation `json:"pending,omitempty" doc:"The restores and backups of the data box asked for and not done yet, newest first, from their operation records"`
}

// PendingOperation is a restore or a backup of a data box that was asked
// for and is not done: its operation record, as every page names it.
type PendingOperation struct {
	Namespace string `json:"namespace" doc:"The namespace of the operation record"`
	Name      string `json:"name" doc:"The operation record's name"`
	Type      string `json:"type" enum:"restore,backup" doc:"What was asked"`
	Phase     string `json:"phase" doc:"Where it is: Held when it waits for a person"`
	Question  string `json:"question,omitempty" doc:"What a person is asked, and of whom, when it waits"`
	By        string `json:"by,omitempty" doc:"Who asked for it"`
	Created   string `json:"created,omitempty" doc:"When it was asked for, RFC 3339"`
}

// BackupsNotDelivered names the version that adds a data box and the one
// that runs instead in the environment.
type BackupsNotDelivered struct {
	Version string `json:"version" doc:"The newest version, which adds the data box"`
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

// BackupRange is the range a restore can return to: from the oldest kept
// backup, or the start of the continuous log, to the newest.
type BackupRange struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// BackupReader reads, as the caller, the backups in namespace that completed
// or failed and how many days back a point-in-time restore there reaches
// (0 for none).
type BackupReader func(ctx context.Context, namespace string) ([]BackupRun, int32, error)

// Backups answers bq from the service's newest revision: its configuration
// bq names is the data box; a value at any input of it that names another
// configuration whose offering's interface family is backup is its policy,
// and the box's offering schema says what it restores. With a policy and a
// restore, read (nil reads none) lists the runs, in the namespace the
// service runs in, whose name holds <service>-<configuration>-<environment>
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
	if v.Policy == nil || len(v.Restore) == 0 {
		return v, nil
	}
	v.Environment, v.Namespace = q.backupTarget(s, bq.Environment)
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
	runs, days, err := read(ctx, v.Namespace)
	if err != nil {
		v.Unread = "the backups in " + v.Namespace + " could not be read: " + err.Error()
		return v, nil
	}
	v.Runs = BoxRuns(runs, s.Name, v.Environment, bq.Configuration, v.Policy.Configuration)
	v.Range = backupRange(v.Runs, v.Restore, days, now)
	sinceCreated(v.Range, q.boxCreated(s, bq.Configuration, v.Environment))
	return v, nil
}

// sinceCreated starts r no earlier than created, when the box was first
// reported: nothing before it existed can come back (cold test 10 C9). A
// nil range or a zero created leaves r as it is.
func sinceCreated(r *BackupRange, created time.Time) {
	if c := created.UTC().Format(time.RFC3339); r != nil && !created.IsZero() && r.From < c {
		r.From = c
	}
}

// boxCreated is when configuration box of s was first reported in env: the
// earliest provider report on it there, zero when none is.
func (q *Query) boxCreated(s *ServiceRecord, box, env string) time.Time {
	var at time.Time
	for i := range q.snap.Provisioning {
		r := &q.snap.Provisioning[i]
		if r.ServiceKey == s.Key && r.Kind == "configuration" && r.Name == box && r.Environment == env && (at.IsZero() || r.ObservedAt.Before(at)) {
			at = r.ObservedAt
		}
	}
	return at
}

// notDelivered names rev's version and the one running in env when that
// one lacks configuration box: rev adds it and is not delivered there.
// Nil when the running revision has it or Pacto cannot tell which runs.
// What runs is the one revision every target in env is linked to, by
// digest or by version, as the service page names what each environment
// runs: one lifecycle for both.
func (q *Query) notDelivered(s *ServiceRecord, rev *ContractRevision, env, box string) *BackupsNotDelivered {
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
	if run == nil || slices.ContainsFunc(run.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == box }) {
		return nil
	}
	return &BackupsNotDelivered{Version: rev.Version, Running: run.Version}
}

// backupPolicy is the policy attached to configuration box of rev: the
// first configuration, in value order, that a value of box names and whose
// offering's interface family is backup; nil for none.
func (q *Query) backupPolicy(rev *ContractRevision, box string) *BackupPolicy {
	cfgs := rev.Contract.Configurations
	for _, name := range valueStrings(cfgs[slices.IndexFunc(cfgs, func(c contract.Configuration) bool { return c.Name == box })].Values) {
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

// valueStrings are the string values of values, depth first in key order.
func valueStrings(values any) []string {
	switch v := values.(type) {
	case string:
		return []string{v}
	case map[string]any:
		var out []string
		for _, k := range slices.Sorted(maps.Keys(v)) {
			out = append(out, valueStrings(v[k])...)
		}
		return out
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, valueStrings(e)...)
		}
		return out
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

// backupRange is the range runs and a continuous log of days (with restore
// listing pointInTime) let a restore return to; nil when neither keeps one.
func backupRange(runs []BackupRun, restore []string, days int32, now time.Time) *BackupRange {
	if days > 0 && slices.Contains(restore, schemax.RestorePointInTime) {
		return &BackupRange{From: now.Add(-time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339), To: now.UTC().Format(time.RFC3339)}
	}
	var r *BackupRange
	for _, run := range runs { // newest first
		if run.Status != BackupSucceeded || run.At == "" {
			continue
		}
		if r == nil {
			r = &BackupRange{To: run.At}
		}
		r.From = run.At
	}
	return r
}

// BoxRuns is the backup inventory of a data box: the runs of runs, at most
// MaxBackupRuns, whose name holds <service>-<configuration>-<env> of one of
// configurations (the box and the backup policy attached to it). The
// Backups answer, and so the restore dialog, and the restore gate read a
// box's backups through this one rule.
func BoxRuns(runs []BackupRun, service, env string, configurations ...string) []BackupRun {
	mine := make([]string, len(configurations))
	for i, c := range configurations {
		mine[i] = claimPrefix(service, c, env)
	}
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
func ValueStrings(values any) []string { return valueStrings(values) }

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
