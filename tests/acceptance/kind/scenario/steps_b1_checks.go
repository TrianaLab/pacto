package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// canIStep: an identity may do each of allow and may not do each of deny,
// in namespace (kubectl auth can-i VERB RESOURCE --as AS -n NS). An entry
// is "VERB RESOURCE".
//
//	canI:
//	  as: system:serviceaccount:NS:pacto-operator
//	  namespace: demo
//	  allow: [get deployments, get endpointslices.discovery.k8s.io]
//	  deny: [get secrets]
type canIStep struct {
	As        string   `yaml:"as"`
	Namespace string   `yaml:"namespace"`
	Allow     []string `yaml:"allow,omitempty"`
	Deny      []string `yaml:"deny,omitempty"`
}

func init() { register("canI", func() Typed { return &canIStep{} }) }

func (c *canIStep) Validate() []error {
	var errs []error
	if c.As == "" || c.Namespace == "" {
		errs = append(errs, errors.New("canI needs as and namespace"))
	}
	if len(c.Allow)+len(c.Deny) == 0 {
		errs = append(errs, errors.New("canI names at least one allow or deny"))
	}
	for _, e := range append(append([]string{}, c.Allow...), c.Deny...) {
		if len(strings.Fields(e)) != 2 {
			errs = append(errs, fmt.Errorf("canI entry %q is VERB RESOURCE", e))
		}
	}
	return errs
}

func (c *canIStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{c.As, c.Namespace})
	if err != nil {
		return err
	}
	for _, list := range []struct {
		entries []string
		want    bool
	}{{c.Allow, true}, {c.Deny, false}} {
		entries, err := s.expandAll(list.entries)
		if err != nil {
			return err
		}
		for _, e := range entries {
			vr := strings.Fields(e)
			res := r.kubectl(ctx, s, a.Cluster, "", "auth", "can-i", vr[0], vr[1], "--as="+f[0], "-n", f[1])
			if yes := strings.TrimSpace(res.Stdout) == "yes"; yes != list.want {
				return fail("%s may%s %s %s in %s", res.combined(), f[0], map[bool]string{true: "", false: " not"}[list.want], vr[0], vr[1], f[1])
			}
			r.printf("  can-i %s %s in %s as %s: %t\n", vr[0], vr[1], f[1], f[0], list.want)
		}
	}
	return nil
}

// pactoStatusStep waits for a Pacto's status.contractStatus: Status, or any
// once Status is empty. Saves the status read. On timeout it names the last
// status seen and the tail of the CR.
//
//	pactoStatus: {namespace: NS, name: NAME, status: Compliant, timeout: 3m}
//	save: VAR
type pactoStatusStep struct {
	Namespace string   `yaml:"namespace"`
	Name      string   `yaml:"name"`
	Status    string   `yaml:"status,omitempty"`
	Timeout   Duration `yaml:"timeout,omitempty"`
}

func init() { register("pactoStatus", func() Typed { return &pactoStatusStep{} }) }

func (p *pactoStatusStep) Validate() []error {
	if p.Namespace == "" || p.Name == "" {
		return []error{errors.New("pactoStatus needs namespace and name")}
	}
	return nil
}

func (p *pactoStatusStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{p.Namespace, p.Name, p.Status})
	if err != nil {
		return err
	}
	ns, name, want := f[0], f[1], f[2]
	timeout := time.Duration(p.Timeout)
	if timeout <= 0 {
		timeout = 3 * time.Minute // lib.sh wait_pacto_status: 60 rounds, 3s apart
	}
	last := ""
	what := fmt.Sprintf("the Pacto %s/%s reads contractStatus %s", ns, name, orDefault(want, "(any)"))
	err = r.poll(ctx, timeout, 3*time.Second, what, func() (bool, string, error) {
		last = strings.TrimSpace(r.kubectl(ctx, s, a.Cluster, "", "-n", ns, "get", "pacto", name, "-o", "jsonpath={.status.contractStatus}").Stdout)
		if last == want || (want == "" && last != "") {
			return true, "", nil
		}
		cr := r.kubectl(ctx, s, a.Cluster, "", "-n", ns, "get", "pacto", name, "-o", "yaml").combined()
		return false, fmt.Sprintf("last saw %q; the CR ends:\n%s", last, tailLines(cr, 30)), nil
	})
	if err != nil {
		return err
	}
	r.printf("  PASS: %s/%s contractStatus=%s\n", ns, name, last)
	return r.save(s, a.Save, Result{Stdout: last})
}

// tailLines keeps the last n lines of out.
func tailLines(out string, n int) string {
	l := strings.Split(strings.TrimRight(out, "\n"), "\n")
	return strings.Join(l[max(0, len(l)-n):], "\n")
}
