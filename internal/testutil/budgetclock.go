package testutil

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"math"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// MaxMachineFactor is the most a machine's speed widens a time budget: a
// machine more than four times slower than the reference fails the budgets.
const MaxMachineFactor = 4.0

// MachineFactor is how many times slower than the reference machine this
// one runs the reference workload, clamped to [1, MaxMachineFactor]: a
// faster machine never tightens a budget, a slow one widens it at most four
// times.
func MachineFactor(measured, reference time.Duration) float64 {
	if reference <= 0 || measured <= 0 {
		return 1
	}
	return min(max(float64(measured)/float64(reference), 1), MaxMachineFactor)
}

// ScaleBudget is budget widened by factor, to the microsecond.
func ScaleBudget(budget time.Duration, factor float64) time.Duration {
	return time.Duration(math.Round(float64(budget)*factor/float64(time.Microsecond))) * time.Microsecond
}

// referenceRuns is how many timed runs of the reference workload the
// calibration takes the fastest of.
const referenceRuns = 15

// ReferenceWorkload is the fixed work budgets.json's reference timing
// measures, the two costs a fleet read pays: on one core it hashes,
// formats, sorts, indexes and encodes 20000 records, and then it collects
// the garbage over heap, as a read that allocates past the collector's
// trigger marks the whole snapshot on every core it has. A machine with
// fewer or slower cores, or one busy with other jobs, runs both slower. It
// calls only the standard library, so a slower fleet read never slows the
// reference and so never hides its own regression.
func ReferenceWorkload(heap *ReferenceHeap) int {
	type rec struct {
		Key  string `json:"key"`
		Hash string `json:"hash"`
		N    int    `json:"n"`
	}
	recs := make([]rec, 20000)
	index := make(map[string]int, len(recs))
	for i := range recs {
		key := "domain-" + strconv.Itoa(i%97) + "/service-" + strconv.Itoa(i)
		sum := sha256.Sum256([]byte(key))
		recs[i] = rec{Key: key, Hash: strconv.FormatUint(uint64(sum[0])<<8|uint64(sum[1]), 16), N: i}
		index[key] = i
	}
	slices.SortFunc(recs, func(a, b rec) int { return cmp.Or(cmp.Compare(a.Hash, b.Hash), cmp.Compare(a.Key, b.Key)) })
	b, _ := json.Marshal(recs)
	runtime.GC()
	runtime.KeepAlive(heap)
	return len(b) + len(index)
}

// ReferenceHeap is the live heap the reference workload collects over: a
// graph of 100000 nodes, each with a name, two peers and a map, the shape
// of a snapshot's services.
type ReferenceHeap struct{ nodes []*refNode }

type refNode struct {
	name  string
	peers []*refNode
	attrs map[string]string
}

// NewReferenceHeap builds the reference heap.
func NewReferenceHeap() *ReferenceHeap {
	h := &ReferenceHeap{nodes: make([]*refNode, 100000)}
	for i := range h.nodes {
		h.nodes[i] = &refNode{name: "service-" + strconv.Itoa(i), attrs: map[string]string{"domain": strconv.Itoa(i % 97)}}
	}
	for i, n := range h.nodes {
		n.peers = []*refNode{h.nodes[(i*7+1)%len(h.nodes)], h.nodes[(i*13+5)%len(h.nodes)]}
	}
	return h
}

// calibration is this process's reference timing, measured once: the
// fastest of referenceRuns after one warm-up, the garbage of earlier runs
// collected before each clock starts. The heap is dropped after.
var calibration = sync.OnceValue(func() time.Duration {
	heap := NewReferenceHeap()
	ReferenceWorkload(heap)
	fastest := time.Duration(math.MaxInt64)
	for range referenceRuns {
		runtime.GC()
		start := time.Now()
		ReferenceWorkload(heap)
		fastest = min(fastest, time.Since(start))
	}
	return fastest
})

// BudgetFactor is this machine's factor against budgets.json's reference
// timing, measured once per test binary and logged on t, so a read whose
// time grows against the reference still shows as a regression.
func BudgetFactor(t testing.TB) float64 {
	t.Helper()
	ref := time.Duration(fleet.Budgets().Reference.Micros) * time.Microsecond
	measured := calibration()
	f := MachineFactor(measured, ref)
	t.Logf("machine factor %.2f: reference workload %v here, %v on the reference machine", f, measured.Round(time.Microsecond), ref)
	return f
}
