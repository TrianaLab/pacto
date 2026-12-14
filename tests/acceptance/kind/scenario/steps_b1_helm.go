package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// helmStep installs, upgrades or uninstalls a Helm release, always with
// --wait (exactly one of install, upgrade, uninstall):
//
//	helm:
//	  install: CHART            or upgrade: CHART, or uninstall: true
//	  release: pacto-operator   the default
//	  namespace: NS
//	  createNamespace: true
//	  reuseValues: true
//	  values: [FILE, ...]       -f, in order
//	  set: [K=V, ...]
//	  setFrom: [FILE, ...]      every non-empty line of each a --set, after set
//	  setFile: [K=PATH, ...]
//	  timeout: 180s             the default
//
// Without expect it claims helm exits 0.
type helmStep struct {
	Install         string   `yaml:"install,omitempty"`
	Upgrade         string   `yaml:"upgrade,omitempty"`
	Uninstall       bool     `yaml:"uninstall,omitempty"`
	Release         string   `yaml:"release,omitempty"`
	Namespace       string   `yaml:"namespace"`
	CreateNamespace bool     `yaml:"createNamespace,omitempty"`
	ReuseValues     bool     `yaml:"reuseValues,omitempty"`
	Values          []string `yaml:"values,omitempty"`
	SetFrom         []string `yaml:"setFrom,omitempty"`
	Set             []string `yaml:"set,omitempty"`
	SetFile         []string `yaml:"setFile,omitempty"`
	Timeout         string   `yaml:"timeout,omitempty"`
}

func init() { register("helm", func() Typed { return &helmStep{} }) }

func (h *helmStep) Validate() []error {
	n := 0
	for _, set := range []bool{h.Install != "", h.Upgrade != "", h.Uninstall} {
		if set {
			n++
		}
	}
	var errs []error
	if n != 1 {
		errs = append(errs, errors.New("helm takes exactly one of install, upgrade or uninstall"))
	}
	if h.Namespace == "" {
		errs = append(errs, errors.New("helm needs the namespace"))
	}
	if h.Uninstall && (len(h.Values)+len(h.SetFrom)+len(h.Set)+len(h.SetFile) > 0 || h.CreateNamespace || h.ReuseValues) {
		errs = append(errs, errors.New("helm uninstall takes no values"))
	}
	return errs
}

func (h *helmStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{h.Install, h.Upgrade, orDefault(h.Release, "pacto-operator"), h.Namespace, orDefault(h.Timeout, "180s")})
	if err != nil {
		return err
	}
	verb, chart := "uninstall", ""
	switch {
	case f[0] != "":
		verb, chart = "install", f[0]
	case f[1] != "":
		verb, chart = "upgrade", f[1]
	}
	argv := []string{"helm", verb, f[2]}
	if chart != "" {
		argv = append(argv, chart)
	}
	argv = append(argv, "-n", f[3])
	if argv, err = h.valueArgs(s, argv); err != nil {
		return err
	}
	argv = append(argv, "--wait", "--timeout", f[4])
	c, err := r.command(ctx, s, nil, false, "", a.Cluster, "", a.Env)
	if err != nil {
		return err
	}
	c.Argv = argv
	res := r.cmd.Run(ctx, c)
	if a.Expect == nil && !res.ok() {
		return fail("helm %s of %s in %s succeeds", res.combined(), verb, strings.TrimSpace(f[2]+" "+chart), f[3])
	}
	return r.finish(s, a, res)
}

// valueArgs appends the namespace creation, reuse and every value flag.
func (h *helmStep) valueArgs(s *scope, argv []string) ([]string, error) {
	if h.CreateNamespace {
		argv = append(argv, "--create-namespace")
	}
	if h.ReuseValues {
		argv = append(argv, "--reuse-values")
	}
	lists := make([][]string, 4)
	for i, l := range [][]string{h.Values, h.Set, h.SetFrom, h.SetFile} {
		v, err := s.expandAll(l)
		if err != nil {
			return nil, err
		}
		lists[i] = v
	}
	for _, v := range lists[0] {
		argv = append(argv, "-f", v)
	}
	for _, v := range lists[1] {
		argv = append(argv, "--set", v)
	}
	for _, file := range lists[2] {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		for _, l := range lines(string(b)) {
			argv = append(argv, "--set", l)
		}
	}
	for _, v := range lists[3] {
		argv = append(argv, "--set-file", v)
	}
	return argv, nil
}

// releaseGoneStep: none of the objects a release ran is left once the
// timeout passes (checked at once, then every 3s until then): namespaced
// TYPE/NAME in namespace, cluster-scoped TYPE/NAME in clusterObjects. It
// names every object still there.
//
//	releaseGone:
//	  namespace: NS
//	  objects: [deployment/pacto-operator, ...]
//	  clusterObjects: [clusterrolebinding/pacto-dashboard, ...]
//	  timeout: 2m
type releaseGoneStep struct {
	Namespace      string   `yaml:"namespace,omitempty"`
	Objects        []string `yaml:"objects,omitempty"`
	ClusterObjects []string `yaml:"clusterObjects,omitempty"`
	Timeout        Duration `yaml:"timeout"`
}

func init() { register("releaseGone", func() Typed { return &releaseGoneStep{} }) }

func (g *releaseGoneStep) Validate() []error {
	var errs []error
	if len(g.Objects)+len(g.ClusterObjects) == 0 {
		errs = append(errs, errors.New("releaseGone names at least one object"))
	}
	if len(g.Objects) > 0 && g.Namespace == "" {
		errs = append(errs, errors.New("releaseGone objects need the namespace"))
	}
	if g.Timeout <= 0 {
		errs = append(errs, errors.New("releaseGone needs a timeout"))
	}
	return errs
}

func (g *releaseGoneStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	ns, err := s.Expand(g.Namespace)
	if err != nil {
		return err
	}
	objs, err := s.expandAll(g.Objects)
	if err != nil {
		return err
	}
	cluster, err := s.expandAll(g.ClusterObjects)
	if err != nil {
		return err
	}
	queries := make([][]string, 0, len(objs)+len(cluster))
	for _, o := range objs {
		queries = append(queries, []string{"get", o, "-n", ns, "-o", "name"})
	}
	for _, o := range cluster {
		queries = append(queries, []string{"get", o, "-o", "name"})
	}
	what := fmt.Sprintf("nothing of %s is left", strings.Join(append(append([]string{}, objs...), cluster...), ", "))
	return r.poll(ctx, time.Duration(g.Timeout), 3*time.Second, what, func() (bool, string, error) {
		var left []string
		for _, q := range queries {
			// An error reads as gone, as lib.sh's exists did (2>/dev/null).
			res := r.kubectl(ctx, s, a.Cluster, "", q...)
			if out := strings.TrimSpace(res.Stdout); res.ok() && out != "" {
				left = append(left, out)
			}
		}
		return len(left) == 0, "left: " + strings.Join(left, " "), nil
	})
}
