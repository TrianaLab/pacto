package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const defaultTimeout = 10 * time.Minute

func (r *Runner) dispatch(ctx context.Context, cur *cursor, s *scope, a Action) error {
	switch {
	case a.Harness != "":
		return r.harness(ctx, s, a, nil)
	case len(a.Run) > 0, len(a.Pacto) > 0, a.Get != nil:
		res, err := r.source(ctx, s, sourceOf(a))
		if err != nil {
			return err
		}
		if cur.echo {
			r.printf("%s\n", res.combined())
		}
		return r.finish(s, a, res)
	case a.Apply != nil:
		return r.apply(ctx, s, a)
	case a.Write != nil:
		return r.write(s, a)
	case a.Use != "":
		params, err := s.expandMap(a.With)
		if err != nil {
			return err
		}
		return r.actions(ctx, cur, s.with(params), r.sc.Macros[a.Use])
	case a.Pass != "":
		msg, err := s.Expand(a.Pass)
		if err != nil {
			return err
		}
		r.printf("  PASS: %s\n", msg)
		cur.report.Passes = append(cur.report.Passes, msg)
		return nil
	case a.Check != nil:
		return r.holds(ctx, s, *a.Check)
	case a.Wait != nil:
		return r.wait(ctx, s, a.Wait)
	case a.Always != nil:
		return r.always(ctx, s, a.Always)
	}
	return r.dispatchTyped(ctx, cur, s, a)
}

// dispatchTyped runs the domain steps.
func (r *Runner) dispatchTyped(ctx context.Context, cur *cursor, s *scope, a Action) error {
	switch {
	case len(a.Parallel) > 0:
		return r.parallel(ctx, cur, s, a.Parallel)
	case a.Typed != nil:
		return a.Typed.Run(ctx, r, s, a)
	case a.Stop != "":
		return r.stop(s, a.Stop)
	case a.Artifact != nil:
		return r.artifact(ctx, s, a)
	case a.Sign != nil:
		return r.sign(ctx, s, a.Sign)
	case a.Deliver != nil:
		return r.deliver(ctx, s, a)
	case a.Pod != nil:
		res, err := r.pod(ctx, s, a.Pod, a.Cluster)
		if err != nil {
			return err
		}
		return r.finish(s, a, res)
	case len(a.Kill) > 0:
		return r.kill(ctx, s, a.Kill)
	case a.PortForward != nil:
		return r.portForward(ctx, s, a.PortForward, a.Cluster)
	case a.Retired != nil:
		return r.retired(ctx, s, a.Retired)
	case a.DeleteKept != nil:
		return r.deleteKept(ctx, s, a.DeleteKept)
	}
	return fmt.Errorf("action has no kind")
}

// sourceOf is the check an action that reads something is.
func sourceOf(a Action) Check {
	return Check{Run: a.Run, Pacto: a.Pacto, Get: a.Get, As: a.As, Cluster: a.Cluster, Dir: a.Dir, Env: a.Env, Stdin: a.Stdin, Timeout: a.Timeout, Expect: a.Expect, Because: a.Because}
}

// finish checks an action's output against its expectation and saves it.
func (r *Runner) finish(s *scope, a Action, res Result) error {
	if err := expectIn(s, a.Expect, res); err != nil {
		return err
	}
	return r.save(s, a.Save, res)
}

// save puts an output into the var Save names.
func (r *Runner) save(s *scope, sv *Save, res Result) error {
	if sv == nil {
		return nil
	}
	f, err := s.expandAll([]string{sv.Var, sv.Regex, sv.Path, sv.Inner, sv.Format})
	if err != nil {
		return err
	}
	name, re, path, inner, format := f[0], f[1], f[2], f[3], f[4]
	from := sv.From
	if from == "" && re != "" {
		from = "combined"
	}
	text := map[string]string{"": res.Stdout, "stdout": res.Stdout, "stderr": res.Stderr, "combined": res.combined()}[from]
	v := strings.TrimSpace(text)
	switch {
	case re != "":
		rx, err := regexp.Compile(re)
		if err != nil {
			return fmt.Errorf("save %s: the expanded regex %q: %w", name, re, err)
		}
		m := rx.FindStringSubmatch(text)
		if m == nil {
			return fail("the output holds a match of %s to save as %s", text, re, name)
		}
		v = m[len(m)-1]
	case path != "":
		if v, err = jsonPathOf(text, path); err != nil {
			return err
		}
		if inner != "" {
			if v, err = jsonPathOf(v, inner); err != nil {
				return err
			}
		}
	}
	if format != "" {
		v = strings.ReplaceAll(format, "{}", v)
	}
	s.saved[name] = v
	return nil
}

// harness runs one line of the bash toolbox with the scenario's libs
// sourced, under set -euo pipefail, and reads the exported vars back. args
// reach the line as "$@", as argv: a value is never quoted into the script.
func (r *Runner) harness(ctx context.Context, s *scope, a Action, args []string) error {
	f, err := os.CreateTemp("", "scenario-exports-")
	if err != nil {
		return err
	}
	_ = f.Close()
	defer func() { _ = os.Remove(f.Name()) }()
	// The libs, the export names and the exports file reach the script
	// through its environment, never quoted into it.
	libs := make([]string, len(r.sc.Harness.Libs))
	for i, lib := range r.sc.Harness.Libs {
		libs[i] = filepath.Join(r.kindDir, lib)
	}
	script := "set -euo pipefail\n" +
		"while IFS= read -r __l; do [ -z \"$__l\" ] || source \"$__l\"; done <<< \"$SCENARIO_LIBS\"\n" +
		a.Harness + "\n" +
		"for __v in $SCENARIO_EXPORT_NAMES; do printf '%s\\0%s\\0' \"$__v\" \"${!__v-}\"; done > \"$SCENARIO_EXPORTS\"\n"
	env := append(s.environ(), "SCENARIO_LIBS="+strings.Join(libs, "\n"),
		"SCENARIO_EXPORT_NAMES="+strings.Join(r.sc.Harness.Exports, " "), "SCENARIO_EXPORTS="+f.Name())
	r.printf("  harness: %s\n", a.Harness)
	res := r.cmd.Run(ctx, Cmd{Argv: append([]string{"bash", "-c", script, "scenario"}, args...), Env: env, Stream: true})
	if !res.ok() {
		c := &claim{what: fmt.Sprintf("the harness line `%s` exits 0", a.Harness), got: fmt.Sprintf("exit %d: %s", res.Exit, reasonLines(res))}
		c.infra = res.Exit == 75 || strings.Contains(res.Stderr, "INFRASTRUCTURE FAILED")
		return c
	}
	raw, _ := os.ReadFile(f.Name())
	parts := strings.Split(string(raw), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		s.saved[parts[i]] = parts[i+1]
	}
	return r.save(s, a.Save, res)
}

// reasonLines are the FAIL, ERR and INFRASTRUCTURE lines of a harness
// output, or its tail.
func reasonLines(res Result) string {
	var keep []string
	for _, l := range strings.Split(res.combined(), "\n") {
		if strings.Contains(l, "FAIL") || strings.Contains(l, "ERR:") || strings.Contains(l, "INFRASTRUCTURE") {
			keep = append(keep, strings.TrimSpace(l))
		}
	}
	if len(keep) == 0 {
		return tail(res.combined(), 1500)
	}
	return strings.Join(keep, " | ")
}

// command builds a process: argv expanded, the identity's kubectl flags or
// kubeconfig, the cluster's kubeconfig, and for pacto the registry proxy
// (the reg wrapper: the forwarded registry reached as the host the cluster
// reads).
func (r *Runner) command(ctx context.Context, s *scope, argv []string, pacto bool, as, cluster, dir string, extra map[string]string) (Cmd, error) {
	cluster, err := s.Expand(cluster) // a macro parameter may name it
	if err != nil {
		return Cmd{}, err
	}
	if _, ok := r.sc.Clusters[cluster]; cluster != "" && !ok {
		return Cmd{}, fmt.Errorf("no cluster %s (clusters names the kubeconfig of each)", cluster)
	}
	head, err := s.expandAll([]string{dir, r.sc.Clusters[cluster]})
	if err != nil {
		return Cmd{}, err
	}
	if argv, err = r.acceptFlags(ctx, s, cluster, argv); err != nil {
		return Cmd{}, err
	}
	args, err := s.expandAll(argv)
	if err != nil {
		return Cmd{}, err
	}
	env, err := s.expandMap(extra)
	if err != nil {
		return Cmd{}, err
	}
	if pacto {
		reg, err := s.expandAll([]string{"${PACTO}", "${LREG}", "${REG_HOST}"})
		if err != nil {
			return Cmd{}, err
		}
		args = append([]string{reg[0]}, args...)
		env["HTTP_PROXY"], env["NO_PROXY"], env["no_proxy"], env["PACTO_INSECURE_REGISTRIES"] = "http://"+reg[1], "", "", reg[2]
	}
	if cluster != "" {
		env["KUBECONFIG"] = head[1]
	}
	if args, err = r.as(ctx, s, as, cluster, args, env); err != nil {
		return Cmd{}, err
	}
	if head[0] != "" {
		if err := os.MkdirAll(head[0], 0o755); err != nil {
			return Cmd{}, err
		}
	}
	all := s.environ()
	for _, k := range sortedKeys(env) {
		all = append(all, k+"="+env[k])
	}
	return Cmd{Argv: args, Env: all, Dir: head[0]}, nil
}

// onCluster is s with KUBECONFIG naming the kubeconfig of cluster, so a
// step whose every command reads the default cluster runs on cluster; s
// itself for none.
func (r *Runner) onCluster(s *scope, cluster string) (*scope, error) {
	name, err := s.Expand(cluster)
	if err != nil || name == "" {
		return s, err
	}
	path, ok := r.sc.Clusters[name]
	if !ok {
		return nil, fmt.Errorf("no cluster %s (clusters names the kubeconfig of each)", name)
	}
	kc, err := s.Expand(path)
	if err != nil {
		return nil, err
	}
	return s.with(map[string]string{"KUBECONFIG": kc}), nil
}

// kubectl runs kubectl with args (already expanded) on the default cluster
// or cluster.
func (r *Runner) kubectl(ctx context.Context, s *scope, cluster, stdin string, args ...string) Result {
	return r.exec(ctx, s, cluster, stdin, append([]string{"kubectl"}, args...)...)
}

// acceptFlags splats every argv element that is exactly
// ${acceptFlags:NS/OP/DECISION} into the --accept-unknown flags decision on
// the Operation NS/OP in cluster names (floorAccepts), none when it accepts
// nothing: a command line holds a list no ${...} value can.
func (r *Runner) acceptFlags(ctx context.Context, s *scope, cluster string, argv []string) ([]string, error) {
	const open = "${acceptFlags:"
	var out []string
	for _, a := range argv {
		if !strings.HasPrefix(a, open) || closing(a, 2) != len(a)-1 {
			out = append(out, a)
			continue
		}
		arg, err := s.Expand(a[len(open) : len(a)-1])
		if err != nil {
			return nil, err
		}
		ns, op, decision, err := acceptsRef(arg)
		if err != nil {
			return nil, err
		}
		us, err := r.opAccepts(ctx, s, cluster, ns, op, decision)
		if err != nil {
			return nil, err
		}
		for _, f := range acceptArgs(us) {
			out = append(out, strings.ReplaceAll(f, "$", "$$")) // literal: expandAll reads it next
		}
	}
	return out, nil
}

// exec runs argv (already expanded) with the scope's environment; a cluster
// whose kubeconfig does not expand is a failed run.
func (r *Runner) exec(ctx context.Context, s *scope, cluster, stdin string, argv ...string) Result {
	c, err := r.command(ctx, s, nil, false, "", cluster, "", nil)
	if err != nil {
		return Result{Exit: -1, Err: err, Stderr: err.Error()}
	}
	c.Argv, c.Stdin = argv, stdin
	return r.cmd.Run(ctx, c)
}

// kubeJSON reads kubectl get ARGS -o json; nil when it is not there.
func (r *Runner) kubeJSON(ctx context.Context, s *scope, args ...string) (map[string]any, error) {
	res := r.kubectl(ctx, s, "", "", append(append([]string{"get"}, args...), "-o", "json")...)
	if res.Err != nil {
		return nil, res.Err
	}
	if !res.ok() {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &m); err != nil {
		return nil, fmt.Errorf("kubectl get %s answered no JSON: %w", strings.Join(args, " "), err)
	}
	return m, nil
}

func (r *Runner) apply(ctx context.Context, s *scope, a Action) error {
	body, err := r.render(s, a.Apply.Manifest, a.Apply.Template, a.With)
	if err != nil {
		return err
	}
	c, err := r.command(ctx, s, []string{"kubectl", "apply", "-f", "-"}, false, a.As, a.Cluster, "", a.Env)
	if err != nil {
		return err
	}
	c.Stdin = body
	res := r.cmd.Run(ctx, c)
	if a.Expect == nil && !res.ok() {
		return fail("kubectl apply of the manifest succeeds", res.combined())
	}
	return r.finish(s, a, res)
}

// render expands inline content, or the named template with params.
func (r *Runner) render(s *scope, inline, template string, with map[string]string) (string, error) {
	params, err := s.expandMap(with)
	if err != nil {
		return "", err
	}
	if template != "" {
		inline = r.sc.Templates[template]
	}
	return s.with(params).Expand(inline)
}

func (r *Runner) write(s *scope, a Action) error {
	body, err := r.render(s, a.Write.Content, a.Write.Template, a.With)
	if err != nil {
		return err
	}
	path, err := s.Expand(a.Write.Path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o644)
}

// pod runs a data-path probe: a pod of image running script under sh -c,
// reading envFrom (secret:NAME, configmap:NAME); its log is the output and
// it succeeds when the pod does. A pod that never finishes fails.
func (r *Runner) pod(ctx context.Context, s *scope, p *Pod, cluster string) (Result, error) {
	ns, err := s.Expand(p.Namespace)
	if err != nil {
		return Result{}, err
	}
	fields, err := s.expandAll([]string{p.Name, p.Image, p.Script})
	if err != nil {
		return Result{}, err
	}
	name, image, script := fields[0], fields[1], fields[2]
	from, err := r.envFrom(s, p.EnvFrom)
	if err != nil {
		return Result{}, err
	}
	pod := map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": name, "namespace": ns, "labels": map[string]string{"e2e.pacto.trianalab.io/data-path": "true"}},
		"spec": map[string]any{"restartPolicy": "Never", "automountServiceAccountToken": false,
			"containers": []any{map[string]any{"name": "check", "image": image, "command": []string{"sh", "-c", script}, "envFrom": from}}},
	}
	manifest, _ := json.Marshal(pod)
	r.kubectl(ctx, s, cluster, "", "-n", ns, "delete", "pod", name, "--ignore-not-found", "--wait=true")
	if res := r.kubectl(ctx, s, cluster, string(manifest), "apply", "-f", "-"); !res.ok() {
		return Result{}, fail("the data-path pod %s/%s is created", res.combined(), ns, name)
	}
	phase := ""
	deadline := r.now().Add(5 * time.Minute)
	for phase != "Succeeded" && phase != "Failed" {
		if r.now().After(deadline) {
			res := r.kubectl(ctx, s, cluster, "", "-n", ns, "describe", "pod", name)
			return Result{}, fail("the data-path pod %s/%s finishes within 5m", res.combined(), ns, name)
		}
		if err := r.sleep(ctx, 3*time.Second); err != nil {
			return Result{}, err
		}
		res := r.kubectl(ctx, s, cluster, "", "-n", ns, "get", "pod", name, "-o", "jsonpath={.status.phase}")
		phase = strings.TrimSpace(res.Stdout)
	}
	logs := r.kubectl(ctx, s, cluster, "", "-n", ns, "logs", name)
	r.kubectl(ctx, s, cluster, "", "-n", ns, "delete", "pod", name, "--wait=false")
	out := Result{Stdout: logs.Stdout, Stderr: logs.Stderr}
	if phase == "Failed" {
		out.Exit = 1
	}
	return out, nil
}

func (r *Runner) envFrom(s *scope, list []string) ([]any, error) {
	from := []any{}
	for _, e := range list {
		e, err := s.Expand(e)
		if err != nil {
			return nil, err
		}
		kind, name, _ := strings.Cut(e, ":")
		switch kind {
		case "secret":
			from = append(from, map[string]any{"secretRef": map[string]string{"name": name}})
		case "configmap":
			from = append(from, map[string]any{"configMapRef": map[string]string{"name": name}})
		default:
			return nil, fmt.Errorf("envFrom entry %s is neither secret:NAME nor configmap:NAME", e)
		}
	}
	return from, nil
}

// kill deletes pods mid-way without waiting: a failure injection. A target
// that matches nothing is no error (the bash helpers ignored it too), but
// the deleted pods are printed.
func (r *Runner) kill(ctx context.Context, s *scope, targets []KillTarget) error {
	for _, t := range targets {
		f, err := s.expandAll([]string{t.Namespace, t.Selector, t.Names})
		if err != nil {
			return err
		}
		args := []string{"pods", "-n", f[0]}
		if t.AllNamespaces {
			args = []string{"pods", "-A"}
		}
		if f[1] != "" {
			args = append(args, "-l", f[1])
		}
		list, err := r.kubeJSON(ctx, s, args...)
		if err != nil {
			return err
		}
		names := regexp.MustCompile(f[2])
		for _, it := range items(list) {
			ns, name := str(it, "metadata", "namespace"), str(it, "metadata", "name")
			if !names.MatchString(name) {
				continue
			}
			r.kubectl(ctx, s, "", "", "-n", ns, "delete", "pod", name, "--wait=false")
			r.printf("  killed %s/%s\n", ns, name)
		}
	}
	return nil
}

// portForward keeps kubectl port-forward running until the run ends,
// unless the local port answers already.
func (r *Runner) portForward(ctx context.Context, s *scope, p *PortForward, cluster string) error {
	f, err := s.expandAll([]string{p.Namespace, p.Target, p.Local, p.Remote})
	if err != nil {
		return err
	}
	name, err := s.Expand(p.Name)
	if err != nil {
		return err
	}
	addr := "127.0.0.1:" + f[2]
	if r.dial(addr) {
		r.keep(name, func() {}) // someone else's: a stop of it is a no-op
		return nil
	}
	// A forward of the runner's own that stopped answering (the registry's
	// drops under a large push) is replaced, not left holding the port.
	if stop := r.forwards[addr]; stop != nil {
		stop()
	}
	c, err := r.command(ctx, s, nil, false, "", cluster, "", nil)
	if err != nil {
		return err
	}
	c.Argv = []string{"kubectl", "-n", f[0], "port-forward", f[1], f[2] + ":" + f[3]}
	stop, err := r.cmd.Start(c)
	if err != nil {
		return err
	}
	r.forwards[addr] = r.keep(name, stop)
	for i := 0; i < 30; i++ {
		if r.dial(addr) {
			return nil
		}
		if err := r.sleep(ctx, time.Second); err != nil {
			return err
		}
	}
	return fail("the port-forward to %s/%s answers on %s", "nothing answered after 30s", f[0], f[1], addr)
}

// as applies an identity to a command: its kubectl flags, or its
// kubeconfig in env.
func (r *Runner) as(ctx context.Context, s *scope, as, cluster string, args []string, env map[string]string) ([]string, error) {
	flags, kubeconfig, err := r.identity(ctx, s, as, cluster)
	if err != nil {
		return nil, err
	}
	if kubeconfig != "" {
		env["KUBECONFIG"] = kubeconfig
	}
	if len(flags) > 0 && len(args) > 0 && args[0] == "kubectl" {
		args = append(append([]string{"kubectl"}, flags...), args[1:]...)
	}
	return args, nil
}

// identity is how an action reaches the API server: kubectl flags (hand,
// break-glass) or a kubeconfig impersonating a person who logged in now.
func (r *Runner) identity(ctx context.Context, s *scope, as, cluster string) ([]string, string, error) {
	switch as {
	case "":
		return nil, "", nil
	case "hand":
		return []string{"--as=kind-break-glass", "--as-group=pacto:break-glass", "--as-group=system:masters"}, "", nil
	case "break-glass":
		res := r.kubectl(ctx, s, cluster, "", "auth", "whoami", "-o", "json")
		var who struct {
			Status struct {
				UserInfo struct {
					Username string   `json:"username"`
					Groups   []string `json:"groups"`
				} `json:"userInfo"`
			} `json:"status"`
		}
		if json.Unmarshal([]byte(res.Stdout), &who) != nil {
			return nil, "", fail("kubectl auth whoami names the admin", res.combined())
		}
		flags := []string{"--as=" + who.Status.UserInfo.Username, "--as-group=pacto:break-glass"}
		for _, g := range who.Status.UserInfo.Groups {
			if g != "system:authenticated" {
				flags = append(flags, "--as-group="+g)
			}
		}
		return flags, "", nil
	}
	spec, err := s.Expand(strings.TrimPrefix(as, "person:"))
	if err != nil {
		return nil, "", err
	}
	user, group, _ := strings.Cut(spec, ":")
	kc, err := r.personKubeconfig(ctx, s, cluster, user, group)
	return nil, kc, err
}

// personKubeconfig writes a kubeconfig impersonating user in group, logged
// in now, through the admin's client certificate.
func (r *Runner) personKubeconfig(ctx context.Context, s *scope, cluster, user, group string) (string, error) {
	res := r.kubectl(ctx, s, cluster, "", "config", "view", "--raw", "--minify", "-o", "json")
	var cfg struct {
		Clusters []struct {
			Cluster map[string]any `json:"cluster"`
		} `json:"clusters"`
		Users []struct {
			User map[string]any `json:"user"`
		} `json:"users"`
	}
	if json.Unmarshal([]byte(res.Stdout), &cfg) != nil || len(cfg.Clusters) == 0 || len(cfg.Users) == 0 {
		return "", fail("kubectl config view names a cluster and a user to impersonate %s through", res.combined(), user)
	}
	groups := []string{}
	if group != "" {
		groups = append(groups, group)
	}
	u := map[string]any{
		"client-certificate-data": cfg.Users[0].User["client-certificate-data"],
		"client-key-data":         cfg.Users[0].User["client-key-data"],
		"as":                      user, "as-groups": groups,
		"as-user-extra": map[string][]string{"delivery.pacto.trianalab.io/auth-time": {r.now().UTC().Format("2006-01-02T15:04:05Z")}},
	}
	kc := map[string]any{
		"apiVersion": "v1", "kind": "Config", "current-context": "c",
		"clusters": []any{map[string]any{"name": "kind", "cluster": cfg.Clusters[0].Cluster}},
		"users":    []any{map[string]any{"name": user, "user": u}},
		"contexts": []any{map[string]any{"name": "c", "context": map[string]string{"cluster": "kind", "user": user}}},
	}
	b, _ := json.Marshal(kc)
	work, err := s.Expand("${WORK}")
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp(work, "person-"+user+"-")
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	_, err = f.Write(b)
	return f.Name(), err
}

// items are the objects of a kubectl list.
func items(list map[string]any) []map[string]any {
	raw, _ := list["items"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, it := range raw {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// holds reports whether some string under the field at path (the field itself, a list item or a nested value) is
// value: a match on the decoded value, never a search for a quoted string in its JSON.
func holds(m map[string]any, value string, path ...string) bool {
	var cur any = m
	for _, p := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		cur = mm[p]
	}
	var walk func(any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case string:
			return x == value
		case []any:
			for _, e := range x {
				if walk(e) {
					return true
				}
			}
		case map[string]any:
			for _, e := range x {
				if walk(e) {
					return true
				}
			}
		}
		return false
	}
	return walk(cur)
}

// str reads a nested string field, empty when it is not one.
func str(m map[string]any, path ...string) string {
	var cur any = m
	for _, p := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = mm[p]
	}
	switch v := cur.(type) {
	case string:
		return v
	case nil:
		return ""
	}
	b, _ := json.Marshal(cur)
	return string(bytes.TrimSpace(b))
}
