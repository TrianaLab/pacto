package main

import (
	"net/http"
	"strings"
	"testing"
)

const dayOnePushesStep = "      - dayOneB: {pushes: {budget: bc, host: h, prefixes: '[p]', log: L, loopback: [acme/a, acme/b]}}\n"

// referrers serves acme/r@sha256:good with a subject and anything else
// without.
var referrers = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "sha256:good") {
		_, _ = w.Write([]byte(`{"subject":{"digest":"sha256:s"}}`))
		return
	}
	_, _ = w.Write([]byte(`{}`))
})

func TestDayOnePushes(t *testing.T) {
	good := "checked 3 cluster-side writes\nloopback acme/a\nloopback acme/b\nreferrer? acme/r@sha256:good\n"
	f := (&fake{}).on("bc pushes --host h --prefixes [p] L", ok(good))
	tr := newRawRunner(t, steps(dayOnePushesStep), f, referrers)
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "PASS: 3 cluster-side writes sit under [p]") ||
		!strings.Contains(tr.out.String(), "referrer acme/r@sha256:good names a subject") {
		t.Fatalf("%v %s", fl, tr.out.String())
	}
	for name, tc := range map[string]struct {
		out  Result
		reg  http.Handler
		step string
		want string
	}{
		"fails":     {bad("push outside prefixes: x"), referrers, dayOnePushesStep, "budgetcheck pushes holds every cluster-side write under [p]"},
		"none":      {ok("checked 0 cluster-side writes\n"), referrers, dayOnePushesStep, "checks a cluster-side write"},
		"loopback":  {ok("checked 1 cluster-side writes\nloopback acme/a\n"), referrers, dayOnePushesStep, "wrote only the harness's own acme/a acme/b"},
		"subject":   {ok("checked 1 cluster-side writes\nloopback acme/a\nloopback acme/b\nreferrer? acme/r@sha256:bad\n"), referrers, dayOnePushesStep, "push outside prefixes: acme/r (referrer without subject sha256:bad)"},
		"registry":  {ok("checked 1 cluster-side writes\nloopback acme/a\nloopback acme/b\nreferrer? acme/r@sha256:bad\n"), nil, dayOnePushesStep, "undefined variable LREG"},
		"expand":    {ok(good), referrers, "      - dayOneB: {pushes: {budget: '${NOPE}', loopback: []}}\n", "undefined variable NOPE"},
		"expandLbk": {ok(good), referrers, "      - dayOneB: {pushes: {budget: b, loopback: ['${NOPE}']}}\n", "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("pushes", tc.out)
			if fl := newRawRunner(t, steps(tc.step), f, tc.reg).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

const dayOneTouchedStep = "      - dayOneB: {touched: {pacto: pc}}\n"

// fluxLists answers the three Flux lists: two objects Pacto labels and one
// it does not; HelmReleases are not installed.
func fluxLists(f *fake) *fake {
	return f.on("get ocirepositories", ok(`{"items":[{"kind":"OCIRepository","metadata":{"namespace":"s","name":"a","labels":{"delivery.pacto.trianalab.io/managed-by":"pacto"}}},{"kind":"OCIRepository","metadata":{"namespace":"s","name":"x"}}]}`)).
		on("get kustomizations", ok(`{"items":[{"kind":"Kustomization","metadata":{"namespace":"s","name":"a","labels":{"app.kubernetes.io/managed-by":"pacto-operator"}}}]}`)).
		on("get helmreleases", bad("the server doesn't have a resource type"))
}

func TestDayOneTouched(t *testing.T) {
	page1 := `{"objects":[{"relation":"managed","gvk":{"kind":"Kustomization"},"namespace":"s","name":"a"}],"next":"c1"}`
	page2 := `{"objects":[{"relation":"managed","gvk":{"kind":"OCIRepository"},"namespace":"s","name":"a"}],"partial":"partial"}`
	f := fluxLists(&fake{}).on("--cursor c1", ok(page2)).on("block list", ok(page1))
	tr := newRawRunner(t, steps(dayOneTouchedStep), f, nil)
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "paged 2 times by cursor over the 2 Flux objects Pacto manages (partial)") {
		t.Fatalf("%v %s", fl, tr.out.String())
	}
	endless := `{"objects":[],"next":"c"}`
	for name, tc := range map[string]struct {
		f    *fake
		step string
		want string
	}{
		"expand":   {&fake{}, "      - dayOneB: {touched: {pacto: '${NOPE}'}}\n", "undefined variable NOPE"},
		"list":     {(&fake{}).on("get ocirepositories", ok("not json")), dayOneTouchedStep, "answered no JSON"},
		"page":     {fluxLists(&fake{}).on("block list", bad("boom")), dayOneTouchedStep, "pacto block list --touched answers a page"},
		"two":      {fluxLists(&fake{}).on("block list", ok(`{"objects":[{},{}]}`)), dayOneTouchedStep, "holds at most one object"},
		"relation": {fluxLists(&fake{}).on("block list", ok(`{"objects":[{"relation":"observed"}]}`)), dayOneTouchedStep, "every object of a touched page is managed"},
		"endless":  {fluxLists(&fake{}).on("block list", ok(endless)), dayOneTouchedStep, "reaches its last page"},
		"few":      {(&fake{}).on("block list", ok(`{"objects":[]}`)).on(" get ", ok(`{"items":[]}`)), dayOneTouchedStep, "at least two Flux objects"},
		"differ":   {fluxLists(&fake{}).on("block list", ok(`{"objects":[]}`)), dayOneTouchedStep, "the touched pages list the Flux objects the cluster holds"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := newRawRunner(t, steps(tc.step), tc.f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestDayOneValidate(t *testing.T) {
	for _, body := range []string{"      - dayOneB: {}\n", "      - dayOneB: {touched: {pacto: p}, pushes: {budget: b}}\n"} {
		if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps(body))); err == nil || !strings.Contains(err.Error(), "exactly one of pushes or touched") {
			t.Errorf("Load: %v", err)
		}
	}
	if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps(dayOneTouchedStep))); err != nil {
		t.Errorf("Load: %v", err)
	}
}
