package delivery

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// NamespaceQuota is the pod headroom a temporary replica override has in a
// Stage's namespace, read from the platform: the ResourceQuota that bounds
// pods there (spec.hard.pods and status.used.pods) and the replicas the
// Stage's workload runs. The contract declares no scaling range, so the
// quota is what bounds a scale-override beyond the promoter's 0 to
// MaxReplicas.
type NamespaceQuota struct {
	Name      string `json:"name" doc:"The ResourceQuota that bounds pods in the namespace: of several, the one with the least room"`
	Namespace string `json:"namespace"`
	Pods      int    `json:"pods" doc:"spec.hard.pods"`
	Used      int    `json:"used" doc:"status.used.pods: every pod of the namespace, the workload's included"`
	Running   *int   `json:"running,omitempty" doc:"The replicas the Stage's workload runs now (spec.replicas); absent when Pacto cannot read the workload"`
}

// MaxReplicas is the replica bound delivery.AdmitDay2 judges a
// scale-override within.
const MaxReplicas = 1000

// Room is how many more pods the quota admits.
func (q NamespaceQuota) Room() int { return max(0, q.Pods-q.Used) }

// MaxReplicas is the most replicas the workload can run inside the quota:
// what it runs plus the room left, within 0 and MaxReplicas. With no running
// count read, the quota's whole pod limit, which it can never pass.
func (q NamespaceQuota) MaxReplicas() int {
	n := q.Pods
	if q.Running != nil {
		n = *q.Running + q.Room()
	}
	return min(max(n, 0), MaxReplicas)
}

// LeastRoom is the quota of qs that bounds pods tightest, nil with none.
func LeastRoom(qs []NamespaceQuota) *NamespaceQuota {
	var out *NamespaceQuota
	for i := range qs {
		if out == nil || qs[i].Room() < out.Room() {
			out = &qs[i]
		}
	}
	return out
}

// Backup is one backup a restore can name as its snapshot, as the cluster
// lists it: a VolumeSnapshot or a CloudNativePG Backup in the Stage's
// namespace, or a Velero Backup that includes it. A failed one carries why
// in Failed, and a restore never names it.
type Backup struct {
	Name   string `json:"name" doc:"What a restore names as its snapshot"`
	Kind   string `json:"kind" enum:"VolumeSnapshot,Backup.velero.io,Backup.postgresql.cnpg.io"`
	Taken  string `json:"taken,omitempty" doc:"When it completed or failed (RFC 3339); absent when the object does not say"`
	Failed string `json:"failed,omitempty" doc:"Why it failed; absent on a backup that completed"`
}

// Completed is the backups of bs that completed, the ones a restore names.
func Completed(bs []Backup) []Backup {
	return slices.DeleteFunc(slices.Clone(bs), func(b Backup) bool { return b.Failed != "" })
}

// BackupReader reads the backups of a namespace through day2 (a
// Day2Facts read with no Stage), as the fleet's Backups answer reads them:
// a backup that failed is a failed run, and Runs Pacto could not read is
// the error Why says.
func BackupReader(day2 func(ctx context.Context, namespace, stage string) (Day2Facts, error)) fleet.BackupReader {
	return func(ctx context.Context, ns string) ([]fleet.BackupRun, int32, error) {
		f, err := day2(ctx, ns, "")
		switch {
		case err != nil:
			return nil, 0, err
		case f.Runs == nil:
			return nil, 0, errors.New(f.Why)
		}
		runs := make([]fleet.BackupRun, len(f.Runs))
		for i, b := range f.Runs {
			runs[i] = fleet.BackupRun{Name: b.Name, Kind: b.Kind, At: b.Taken, Status: fleet.BackupSucceeded, Reason: b.Failed}
			if b.Failed != "" {
				runs[i].Status = fleet.BackupFailed
			}
		}
		var days int32
		if f.PointInTimeDays != nil {
			days = *f.PointInTimeDays
		}
		return runs, days, nil
	}
}

// MaxBackups bounds the backups one Stage row lists, newest first.
const MaxBackups = 20

// NewestBackups sorts bs newest first, those with no time last, and keeps
// MaxBackups.
func NewestBackups(bs []Backup) []Backup {
	slices.SortStableFunc(bs, func(a, b Backup) int {
		switch {
		case a.Taken == "" && b.Taken != "":
			return 1
		case b.Taken == "" && a.Taken != "":
			return -1
		}
		return cmp.Compare(b.Taken, a.Taken)
	})
	return bs[:min(len(bs), MaxBackups)]
}
