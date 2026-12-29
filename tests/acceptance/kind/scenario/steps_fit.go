package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/trianalab/pacto/v5/pkg/words"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"
)

// The fit check (C.1 phase A0): a kind cluster capped to the shape of a
// small VM, then what its node used.

// nodeLimitsStep caps every node container of a kind cluster to a VM shape,
// right after the cluster exists and before anything is loaded into it:
//
//	nodeLimits: {memory: 4g, cpus: "2", cluster: NAME}   cluster: default ${CLUSTER}
//
// Swap is capped at the memory too, so the node cannot page its way past it.
type nodeLimitsStep struct {
	Memory  string `yaml:"memory"`
	CPUs    string `yaml:"cpus"`
	Cluster string `yaml:"cluster,omitempty"`
}

func init() { register("nodeLimits", func() Typed { return &nodeLimitsStep{} }) }

func (n *nodeLimitsStep) Validate() []error {
	if n.Memory == "" || n.CPUs == "" {
		return []error{errors.New("nodeLimits needs memory and cpus")}
	}
	return nil
}

func (n *nodeLimitsStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{n.Memory, n.CPUs, orDefault(n.Cluster, "${CLUSTER}")})
	if err != nil {
		return err
	}
	nodes, err := r.kindNodes(ctx, s, f[2])
	if err != nil {
		return err
	}
	for _, node := range nodes {
		if err := r.op(ctx, s, op{argv: []string{"docker", "update", "--memory", f[0], "--memory-swap", f[0], "--cpus", f[1], node},
			what: fmt.Sprintf("docker caps node %s at %s and %s CPUs", node, f[0], f[1])}); err != nil {
			return err
		}
	}
	r.printf("  PASS: every node of %s is capped at %s and %s CPUs\n", f[2], f[0], f[1])
	return nil
}

func (r *Runner) kindNodes(ctx context.Context, s *scope, cluster string) ([]string, error) {
	res := r.runIn(ctx, s, "", nil, "", "kind", "get", "nodes", "--name", cluster)
	nodes := lines(res.Stdout)
	if !res.ok() || len(nodes) == 0 {
		return nil, fail("kind lists the nodes of %s", res.combined(), cluster)
	}
	return nodes, nil
}

// memoryPeakStep reads what the cluster's nodes used and writes it to Out:
// the node cgroup's memory.peak (cgroup v2) and its limit, its working set
// at the end (memory.current less inactive_file, what the kubelet counts),
// the containers OOMKilled, the pod restarts (since the report at Since,
// when set) and each namespace's working set from metrics-server. With Max
// it fails when the peak goes past Max, a container was OOMKilled or a pod
// restarted; the report is written first either way.
//
//	memoryPeak: {max: 3400Mi, out: FILE, since: FILE, cluster: NAME}   cluster: default ${CLUSTER}
//
// With several nodes it reports the one with the highest peak.
type memoryPeakStep struct {
	Max     string `yaml:"max,omitempty"`
	Out     string `yaml:"out"`
	Since   string `yaml:"since,omitempty"`
	Cluster string `yaml:"cluster,omitempty"`
}

func init() { register("memoryPeak", func() Typed { return &memoryPeakStep{} }) }

// fitReport is fit.json.
type fitReport struct {
	LimitBytes        int64            `json:"limitBytes"`
	PeakBytes         int64            `json:"peakBytes"`
	WorkingSetBytes   int64            `json:"workingSetBytes"`
	OOMKilled         int              `json:"oomKilled"`
	Restarts          int              `json:"restarts"`
	PerNamespaceBytes map[string]int64 `json:"perNamespaceBytes"`
}

func (m *memoryPeakStep) Validate() []error {
	if m.Out == "" {
		return []error{errors.New("memoryPeak needs out")}
	}
	return nil
}

func (m *memoryPeakStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{m.Max, m.Out, m.Since, orDefault(m.Cluster, "${CLUSTER}")})
	if err != nil {
		return err
	}
	ceiling, out, since, cluster := f[0], f[1], f[2], f[3]
	var maxBytes int64
	if ceiling != "" {
		q, err := resource.ParseQuantity(ceiling)
		if err != nil {
			return fmt.Errorf("memoryPeak: max is a Kubernetes quantity: %w", err)
		}
		maxBytes = q.Value()
	}
	rep, err := r.nodeMemory(ctx, s, cluster)
	if err != nil {
		return err
	}
	if err := r.podHealth(ctx, s, &rep); err != nil {
		return err
	}
	if since != "" {
		var before fitReport
		b, err := os.ReadFile(since)
		if err == nil {
			err = json.Unmarshal(b, &before)
		}
		if err != nil {
			return fmt.Errorf("memoryPeak reads since: %w", err)
		}
		rep.Restarts -= before.Restarts
	}
	rep.PerNamespaceBytes = r.namespaceMemory(ctx, s)
	b, _ := json.MarshalIndent(rep, "", "  ") // ints and a map of ints always encode
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	r.printf("  memory: peak %s of %s, working set %s, %d OOMKilled, %s (%s)\n",
		mib(rep.PeakBytes), mib(rep.LimitBytes), mib(rep.WorkingSetBytes), rep.OOMKilled, words.Count(rep.Restarts, "restart", "restarts"), out)
	if ceiling == "" {
		return nil
	}
	switch {
	case rep.PeakBytes > maxBytes:
		return fail("the node's memory peak stays within %s", fmt.Sprintf("%s (%s) of a %s limit", mib(rep.PeakBytes), words.Count(rep.PeakBytes, "byte", "bytes"), mib(rep.LimitBytes)), ceiling)
	case rep.OOMKilled > 0:
		return fail("no container was OOMKilled", fmt.Sprintf("%d OOMKilled", rep.OOMKilled))
	case rep.Restarts > 0:
		return fail("no pod restarted", fmt.Sprintf("%d restart(s)", rep.Restarts))
	}
	r.printf("  PASS: the node's memory peak %s stays within %s, nothing was OOMKilled and no pod restarted\n", mib(rep.PeakBytes), ceiling)
	return nil
}

func mib(b int64) string { return strconv.FormatInt(b>>20, 10) + "Mi" }

// nodeMemory reads each node's cgroup: memory.peak, memory.max ("max" is no
// limit, 0), memory.current and memory.stat.
func (r *Runner) nodeMemory(ctx context.Context, s *scope, cluster string) (fitReport, error) {
	var rep fitReport
	nodes, err := r.kindNodes(ctx, s, cluster)
	if err != nil {
		return rep, err
	}
	for _, node := range nodes {
		res := r.runIn(ctx, s, "", nil, "", "docker", "exec", node, "cat",
			"/sys/fs/cgroup/memory.peak", "/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory.current", "/sys/fs/cgroup/memory.stat")
		l := lines(res.Stdout)
		if !res.ok() || len(l) < 3 {
			return rep, fail("%s reads its cgroup memory", res.combined(), node)
		}
		peak, err1 := strconv.ParseInt(l[0], 10, 64)
		limit, err2 := strconv.ParseInt(strings.Replace(l[1], "max", "0", 1), 10, 64)
		current, err3 := strconv.ParseInt(l[2], 10, 64)
		if err := errors.Join(err1, err2, err3); err != nil {
			return rep, fail("%s's cgroup reads as numbers", res.Stdout, node)
		}
		if peak < rep.PeakBytes {
			continue
		}
		rep.PeakBytes, rep.LimitBytes, rep.WorkingSetBytes = peak, limit, current
		for _, kv := range l[3:] {
			if v, ok := strings.CutPrefix(kv, "inactive_file "); ok {
				n, _ := strconv.ParseInt(v, 10, 64)
				rep.WorkingSetBytes = max(current-n, 0)
			}
		}
	}
	return rep, nil
}

// podHealth counts the containers whose last or current termination was
// OOMKilled and the restarts of every container, init containers too.
func (r *Runner) podHealth(ctx context.Context, s *scope, rep *fitReport) error {
	type status struct {
		RestartCount int `json:"restartCount"`
		State        struct {
			Terminated *struct{ Reason string } `json:"terminated"`
		} `json:"state"`
		LastState struct {
			Terminated *struct{ Reason string } `json:"terminated"`
		} `json:"lastState"`
	}
	var pods struct {
		Items []struct {
			Status struct {
				Init       []status `json:"initContainerStatuses"`
				Containers []status `json:"containerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}
	res := r.runIn(ctx, s, "", nil, "", "kubectl", "get", "pods", "-A", "-o", "json")
	if !res.ok() || json.Unmarshal([]byte(res.Stdout), &pods) != nil {
		return fail("kubectl lists the pods", res.combined())
	}
	for _, p := range pods.Items {
		for _, c := range append(p.Status.Init, p.Status.Containers...) {
			rep.Restarts += c.RestartCount
			for _, t := range []*struct{ Reason string }{c.State.Terminated, c.LastState.Terminated} {
				if t != nil && t.Reason == "OOMKilled" {
					rep.OOMKilled++
					break
				}
			}
		}
	}
	return nil
}

// namespaceMemory sums each namespace's container working sets from
// metrics-server; empty, and said so, when it does not answer.
func (r *Runner) namespaceMemory(ctx context.Context, s *scope) map[string]int64 {
	out := map[string]int64{}
	var list struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Containers []struct {
				Usage struct {
					Memory string `json:"memory"`
				} `json:"usage"`
			} `json:"containers"`
		} `json:"items"`
	}
	res := r.runIn(ctx, s, "", nil, "", "kubectl", "get", "--raw", "/apis/metrics.k8s.io/v1beta1/pods")
	if !res.ok() || json.Unmarshal([]byte(res.Stdout), &list) != nil {
		r.printf("  note: metrics-server is unavailable, no per-namespace memory: %s\n", tail(res.combined(), 300))
		return out
	}
	for _, p := range list.Items {
		for _, c := range p.Containers {
			if q, err := resource.ParseQuantity(c.Usage.Memory); err == nil {
				out[p.Metadata.Namespace] += q.Value()
			}
		}
	}
	return out
}
