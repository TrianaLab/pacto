package delivery

import (
	"cmp"
	"slices"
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
// namespace, or a Velero Backup that includes it.
type Backup struct {
	Name  string `json:"name" doc:"What a restore names as its snapshot"`
	Kind  string `json:"kind" enum:"VolumeSnapshot,Backup.velero.io,Backup.postgresql.cnpg.io"`
	Taken string `json:"taken,omitempty" doc:"When it completed (RFC 3339); absent when the object does not say"`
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
