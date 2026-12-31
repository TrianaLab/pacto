package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// dayOneStep is the two day-one reads a list drives (day-one.sh STEPS 14
// and 15), exactly one of:
//
//	dayOneB: {pushes: {budget: BIN, host: H, prefixes: P, log: L, loopback: [REPO, ...]}}
//	dayOneB: {touched: {pacto: BIN}}
//
// pushes runs budgetcheck pushes over the registry's request log L: it
// passes, checks at least one cluster-side write, names exactly Loopback as
// the runner's own writes (in its sorted order), and every referrer it
// could not place (a "referrer? REPO@DIGEST" line) names a subject in the
// forwarded registry.
//
// touched pages pacto block list --touched --relation managed one object a
// page by cursor (at most 500 pages, each object managed) and holds when
// the pages list exactly the Flux objects Pacto labels as its own, at least
// two.
type dayOneStep struct {
	Pushes  *dayOnePushes  `yaml:"pushes,omitempty"`
	Touched *dayOneTouched `yaml:"touched,omitempty"`
}

type dayOnePushes struct {
	Budget   string   `yaml:"budget"`
	Host     string   `yaml:"host"`
	Prefixes string   `yaml:"prefixes"`
	Log      string   `yaml:"log"`
	Loopback []string `yaml:"loopback"`
}

type dayOneTouched struct {
	Pacto string `yaml:"pacto"`
}

func init() { register("dayOneB", func() Typed { return &dayOneStep{} }) }

func (d *dayOneStep) Validate() []error {
	if (d.Pushes == nil) == (d.Touched == nil) {
		return []error{errors.New("dayOneB takes exactly one of pushes or touched")}
	}
	return nil
}

func (d *dayOneStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	if d.Pushes != nil {
		return d.Pushes.run(ctx, r, s)
	}
	return d.Touched.run(ctx, r, s)
}

func (p *dayOnePushes) run(ctx context.Context, r *Runner, s *scope) error {
	f, err := s.expandAll([]string{p.Budget, p.Host, p.Prefixes, p.Log})
	if err != nil {
		return err
	}
	want, err := s.expandAll(p.Loopback)
	if err != nil {
		return err
	}
	res := r.runIn(ctx, s, "", nil, f[3], f[0], "pushes", "--host", f[1], "--prefixes", f[2])
	if !res.ok() {
		return fail("budgetcheck pushes holds every cluster-side write under %s", res.combined(), f[2])
	}
	checked, loopback, referrers := 0, []string{}, []string{}
	for _, l := range strings.Split(res.Stdout, "\n") {
		if v, ok := strings.CutPrefix(l, "checked "); ok {
			_, _ = fmt.Sscanf(v, "%d", &checked)
		}
		if v, ok := strings.CutPrefix(l, "loopback "); ok {
			loopback = append(loopback, v)
		}
		if v, ok := strings.CutPrefix(l, "referrer? "); ok {
			referrers = append(referrers, v)
		}
	}
	if checked <= 0 {
		return fail("budgetcheck checks a cluster-side write (the operator's target snapshot alone is one)", res.Stdout)
	}
	if strings.Join(loopback, " ") != strings.Join(want, " ") {
		return fail("the runner wrote only the harness's own %s", strings.Join(loopback, " "), strings.Join(want, " "))
	}
	for _, ref := range referrers {
		if err := referrerHasSubject(ctx, r, s, ref); err != nil {
			return err
		}
		r.printf("  referrer %s names a subject\n", ref)
	}
	r.printf("  PASS: %d cluster-side writes sit under %s, every referrer outside them names a subject, and the runner wrote only %s\n", checked, f[2], strings.Join(loopback, " "))
	return nil
}

// referrerHasSubject: the manifest REPO@DIGEST names a subject.
func referrerHasSubject(ctx context.Context, r *Runner, s *scope, ref string) error {
	repo, digest, _ := strings.Cut(ref, "@")
	resp, body, err := r.registryGet(ctx, s, "/v2/"+repo+"/manifests/"+digest, map[string]string{"Accept": "application/vnd.oci.image.manifest.v1+json"})
	if err != nil {
		return err
	}
	var m struct {
		Subject struct {
			Digest string `json:"digest"`
		} `json:"subject"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &m) != nil || m.Subject.Digest == "" {
		return fail("push outside prefixes: %s (referrer without subject %s)", fmt.Sprintf("HTTP %d %s", resp.StatusCode, body), repo, digest)
	}
	return nil
}

// touchedKinds are the Flux kinds Pacto writes; one not installed holds
// nothing Pacto wrote.
var touchedKinds = []string{"ocirepositories.source.toolkit.fluxcd.io", "kustomizations.kustomize.toolkit.fluxcd.io", "helmreleases.helm.toolkit.fluxcd.io"}

func (t *dayOneTouched) run(ctx context.Context, r *Runner, s *scope) error {
	bin, err := s.Expand(t.Pacto)
	if err != nil {
		return err
	}
	want, err := managedFlux(ctx, r, s)
	if err != nil {
		return err
	}
	var got []string
	cursor, pages, partial := "", 0, ""
	for {
		argv := []string{bin, "block", "list", "--touched", "--relation", "managed", "--limit", "1"}
		if cursor != "" {
			argv = append(argv, "--cursor", cursor)
		}
		res := r.exec(ctx, s, "", "", append(argv, "-o", "json")...)
		var page struct {
			Objects []struct {
				Relation string `json:"relation"`
				GVK      struct {
					Kind string `json:"kind"`
				} `json:"gvk"`
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"objects"`
			Next    string `json:"next"`
			Partial string `json:"partial"`
		}
		if !res.ok() || json.Unmarshal([]byte(res.Stdout), &page) != nil {
			return fail("pacto block list --touched answers a page", res.combined())
		}
		if len(page.Objects) > 1 {
			return fail("a touched page holds at most one object", res.Stdout)
		}
		for _, o := range page.Objects {
			if o.Relation != "managed" {
				return fail("every object of a touched page is managed", res.Stdout)
			}
			got = append(got, o.GVK.Kind+" "+o.Namespace+"/"+o.Name)
		}
		pages, cursor, partial = pages+1, page.Next, page.Partial
		if cursor == "" {
			break
		}
		if pages >= 500 {
			return fail("pacto block list --touched reaches its last page", "500 pages")
		}
	}
	sort.Strings(got)
	if len(want) < 2 {
		return fail("the promoter manages at least two Flux objects to page", strings.Join(want, ", "))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		return fail("the touched pages list the Flux objects the cluster holds: %s", strings.Join(got, ", "), strings.Join(want, ", "))
	}
	r.printf("  PASS: pacto block list --touched --relation managed paged %s by cursor over the %d Flux objects Pacto manages (%s)\n", words.Count(pages, "time", "times"), len(want), orDefault(partial, "complete"))
	return nil
}

// managedFlux is every Flux object Pacto labels as its own, "Kind ns/name",
// sorted.
func managedFlux(ctx context.Context, r *Runner, s *scope) ([]string, error) {
	var out []string
	for _, k := range touchedKinds {
		list, err := r.kubeJSON(ctx, s, k, "-A")
		if err != nil {
			return nil, err
		}
		for _, it := range items(list) {
			own, app := str(it, "metadata", "labels", "delivery.pacto.trianalab.io/managed-by"), str(it, "metadata", "labels", "app.kubernetes.io/managed-by")
			if own == "pacto" || app == "pacto" || app == "pacto-operator" {
				out = append(out, str(it, "kind")+" "+str(it, "metadata", "namespace")+"/"+str(it, "metadata", "name"))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}
