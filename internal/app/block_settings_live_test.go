package app

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// helmSecret is a deployed Helm release record of release at version
// carrying config, encoded as Helm and the apiserver store it.
func helmSecret(release, version, status, config string) *unstructured.Unstructured {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte(`{"name":"` + release + `","config":` + config + `}`))
	_ = w.Close()
	data := base64.StdEncoding.EncodeToString([]byte(base64.StdEncoding.EncodeToString(z.Bytes())))
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
		"metadata": map[string]any{"name": "sh.helm.release.v1." + release + ".v" + version, "namespace": "pacto-system",
			"labels": map[string]any{"owner": "helm", "name": release, "status": status, "version": version}},
		"data": map[string]any{"release": data}}}
	return u
}

// TestSettingsShowDeclaredVersusLiveDrift: the settings plan reads the
// values the deployed release runs with, names their source and lists each
// key the newest declaration sets differently, with a fix.
func TestSettingsShowDeclaredVersusLiveDrift(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(),
		helmSecret("pacto", "1", "superseded", `{"profile":"observe"}`),
		helmSecret("pacto", "2", "deployed", `{"profile":"platform","dashboard":{"replicas":2}}`))
	live, err := ReadLiveValues(t.Context(), dyn, "pacto-system", "pacto")
	if err != nil || live.Source != "Helm release pacto-system/pacto v2" || live.Values["profile"] != "platform" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	d := liveDrift(map[string]any{"profile": "govern", "dashboard": map[string]any{"replicas": float64(2)}}, live)
	if d == nil || len(d.Keys) != 1 || d.Keys[0].Key != "profile" || d.Keys[0].Declared != "govern" || d.Keys[0].Live != "platform" || d.Fix == "" {
		t.Fatalf("drift = %+v", d)
	}
	if liveDrift(nil, live) != nil || liveDrift(map[string]any{}, nil) != nil {
		t.Fatal("an unread side is unknown, never no drift")
	}
	if _, err := ReadLiveValues(t.Context(), dyn, "pacto-system", "other"); err == nil {
		t.Fatal("a release with no deployed record reads")
	}
}

// TestSettingsAdoptTheLiveValues: a settings plan with no values adopts the
// values Pacto's release runs with and names their source. They are
// inferred, so an agent's publish is SettingNeedsPerson and a person's
// signs them as settings-1; with no live values read the plan says how to
// read them.
func TestSettingsAdoptTheLiveValues(t *testing.T) {
	e := newSettingsEnv(t)
	live := &LiveValues{Values: map[string]any{"profile": "govern", "replicaCount": float64(2)}, Source: "Helm release pacto-system/pacto v3"}
	person, agent := e.person, e.agent
	person.Live, agent.Live = live, live
	p, _, err := e.publish(t, agent, block.Approval{Agent: true, OnBehalfOf: "ana"}, block.Change{})
	if codeOf(err) != refusal.SettingNeedsPerson {
		t.Fatalf("an agent published inferred settings: %v", err)
	}
	if d := p.Detail.(DocumentPlan); d.AdoptedFrom != live.Source || len(d.NeedsPerson) != 2 || !slices.Contains(p.NeedsPerson, refusal.SettingNeedsPerson) {
		t.Fatalf("plan = %+v", p)
	}
	_, r, err := e.publish(t, person, block.Approval{}, block.Change{})
	if err != nil || r.Version != "settings-1" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, d := e.declarationAt(t, "settings-1"); !strings.Contains(d.Values, "replicaCount: 2") || d.Agent {
		t.Fatalf("declared %+v", d)
	}
	if _, _, err := e.publish(t, e.person, block.Approval{}, block.Change{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("no live values read: %v", err)
	}
}

// TestReadLiveValuesRefusesWhatItCannotDecode: a list that fails, a
// record that does not decode at any layer (base64, Helm's base64, gzip,
// JSON) is an error; a record with no config reads as no values; a key
// only the release sets is drift too.
func TestReadLiveValuesRefusesWhatItCannotDecode(t *testing.T) {
	b64 := func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
	twice := func(b []byte) string { return b64([]byte(b64(b))) }
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte(`{"config":{"a":1}}`))
	_ = w.Close()
	for name, data := range map[string]string{
		"base64":      "%%%",
		"helm base64": b64([]byte("%%%")),
		"gzip header": twice([]byte{0x1f, 0x8b, 0x00}),
		"gzip body":   twice(z.Bytes()[:z.Len()-6]),
		"json":        twice([]byte("{")),
	} {
		if _, err := decodeHelmRelease(data); err == nil {
			t.Errorf("%s: decoded", name)
		}
	}
	if v, err := decodeHelmRelease(twice([]byte(`{"name":"pacto"}`))); err != nil || v == nil || len(v) != 0 {
		t.Errorf("no config: %v %v", v, err)
	}
	bad := helmSecret("pacto", "1", "deployed", `{}`)
	bad.Object["data"] = map[string]any{"release": "%%%"}
	if _, err := ReadLiveValues(t.Context(), dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), bad), "pacto-system", "pacto"); err == nil || !strings.Contains(err.Error(), "decoding") {
		t.Errorf("an undecodable record: %v", err)
	}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), bad)
	dyn.PrependReactor("list", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if _, err := ReadLiveValues(t.Context(), dyn, "pacto-system", "pacto"); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("a list that fails: %v", err)
	}
	d := liveDrift(map[string]any{}, &LiveValues{Values: map[string]any{"replicaCount": float64(2)}, Source: "s"})
	if d == nil || len(d.Keys) != 1 || d.Keys[0].Key != "replicaCount" || d.Keys[0].Declared != nil {
		t.Errorf("a key only the release sets: %+v", d)
	}
}

// TestSelfAdoptionPublishesNoSecret pins S-06: adopting the values Pacto's
// release runs with never copies a credential into the registry. A literal
// where the chart takes a Secret reference, or a URL that carries one, is
// refused by the kernel's secret scan (SecretInBlock) and nothing is
// published.
func TestSelfAdoptionPublishesNoSecret(t *testing.T) {
	const canary = "adopt-canary-51f0"
	for name, values := range map[string]map[string]any{
		"credential literal": {"delivery": map[string]any{"gates": map[string]any{"providers": []any{
			map[string]any{"name": "checks", "type": "http", "url": "https://checks.example", "credential": canary}}}}},
		"URL with a password": {"delivery": map[string]any{"gates": map[string]any{"providers": []any{
			map[string]any{"name": "checks", "type": "http", "url": "https://ci:" + canary + "@checks.example"}}}}},
	} {
		e := newSettingsEnv(t)
		person := e.person
		person.Live = &LiveValues{Values: values, Source: "Helm release pacto-system/pacto v3"}
		_, r, err := e.publish(t, person, block.Approval{}, block.Change{})
		if codeOf(err) != refusal.SecretInBlock || r.Version != "" {
			t.Errorf("%s: adopted and published %+v: %v", name, r, err)
		}
		if err != nil && strings.Contains(err.Error(), canary) {
			t.Errorf("%s: the refusal repeats the secret: %v", name, err)
		}
	}
}

// TestLiveValuesLeaveHelmOnlyKeysToHelm: a release run with the solo
// profile sets zot's upstream chart values, which a settings declaration
// never holds; the live values keep zot.enabled and drop the rest, so the
// installation adopts its own release.
func TestLiveValuesLeaveHelmOnlyKeysToHelm(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(),
		helmSecret("pacto", "1", "deployed", `{"profile":"platform","zot":{"enabled":true,"configFiles":{"config.json":"{}"}}}`))
	live, err := ReadLiveValues(t.Context(), dyn, "pacto-system", "pacto")
	if err != nil || len(live.Values["zot"].(map[string]any)) != 1 || live.Values["profile"] != "platform" {
		t.Fatalf("live = %+v, %v", live, err)
	}
}
