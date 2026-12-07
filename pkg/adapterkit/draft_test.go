package adapterkit

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// brownfieldXRD is a platform's own XRD: a claim kind, the core fields
// under spec.parameters (one renamed, one a string with a unit), a field
// the core does not know with a default and one required with none, and
// the status the interface reads under another name.
const brownfieldXRD = `apiVersion: apiextensions.crossplane.io/v1
kind: CompositeResourceDefinition
metadata: {name: xpostgres.platform.acme.io}
spec:
  group: platform.acme.io
  names: {kind: XPostgres, plural: xpostgres}
  claimNames: {kind: Postgres, plural: postgres}
  versions:
    - name: v1alpha1
      served: true
      referenceable: true
      schema:
        openAPIV3Schema:
          type: object
          properties:
            spec:
              type: object
              required: [team]
              properties:
                team: {type: string}
                parameters:
                  type: object
                  properties:
                    storage: {type: string}
                    pgVersion: {type: string, enum: ["17"]}
                    tier: {type: string, default: bronze}
                compositionRef: {type: object, properties: {name: {type: string}}}
            status:
              type: object
              properties:
                connection: {type: object, properties: {secretName: {type: string}}}
`

func draftIn(t *testing.T) DraftInput {
	t.Helper()
	iface := load(t, "interface")
	iface.Ref = ifaceRef
	return DraftInput{Interface: iface, ImplementsRef: "oci://" + ifaceRef, Name: "acme-xpostgres", Owner: "platform", Key: "acmeXpostgres",
		XRD: []byte(brownfieldXRD), Compositions: []string{"pg-small", "pg-large"},
		SecretKeys: []string{"host", "port", "username", "password"}, SecretName: "{name}-conn"}
}

func refusalCodes(rs []refusal.Refusal) []string {
	var out []string
	for _, r := range rs {
		out = append(out, string(r.Code)+" "+r.Path)
	}
	return out
}

// TestDraftAdapter: the draft targets the claim kind, matches core fields
// by name, camelCase suffix and unit stem under spec.parameters, maps
// user through keyMap and secretName by suffix, declares the connection
// Secret the Compositions name, serves small and large
// from pg-small and pg-large, makes the rest platform-owned extensions
// (the required one with no default required) and passes the static leg,
// which notes the class it leaves out.
func TestDraftAdapter(t *testing.T) {
	in := draftIn(t)
	d := DraftAdapter(in)
	if len(d.Refusals) > 0 {
		t.Fatalf("refusals %v", refusalCodes(d.Refusals))
	}
	doc, err := producer.ParseBinding(d.Files[AdapterFile])
	if err != nil {
		t.Fatal(err)
	}
	if *doc.Target != (producer.AdapterTarget{APIVersion: "platform.acme.io/v1alpha1", Kind: "Postgres"}) {
		t.Errorf("target %+v", doc.Target)
	}
	want := map[string]producer.AdapterField{
		"storageGi":                     {To: "spec.parameters.storage", Format: "{}Gi"},
		"version":                       {To: "spec.parameters.pgVersion"},
		"extensions.acmeXpostgres.team": {To: "spec.team"},
		"extensions.acmeXpostgres.tier": {To: "spec.parameters.tier"},
	}
	for k, v := range want {
		if doc.Fields[k] != v {
			t.Errorf("fields[%s] = %+v, want %+v", k, doc.Fields[k], v)
		}
	}
	if len(doc.Fields) != len(want) || doc.Outputs.KeyMap["user"] != "username" ||
		doc.Outputs.Status["secretName"] != "connection.secretName" || doc.Outputs.Secret != "{name}-conn" {
		t.Errorf("fields %v outputs %+v", doc.Fields, doc.Outputs)
	}
	if doc.Classes["small"] != "pg-small" || doc.Classes["large"] != "pg-large" || len(doc.Classes) != 2 {
		t.Errorf("classes %v", doc.Classes)
	}
	checkDraftFiles(t, in, d)
}

// checkDraftFiles checks the extensions, the annotated XRD copy and the
// static leg over the draft d of in.
func checkDraftFiles(t *testing.T, in DraftInput, d Draft) {
	t.Helper()
	var ext map[string]any
	if err := json.Unmarshal(d.Files[DraftExtensionsFile], &ext); err != nil {
		t.Fatal(err)
	}
	props, _ := ext["properties"].(map[string]any)
	tier, _ := props["tier"].(map[string]any)
	if tier["x-pacto-owner"] != "platform" || tier["default"] != "bronze" || !slices.Equal(anyList(ext["required"]), []any{"team"}) {
		t.Errorf("extensions %s", d.Files[DraftExtensionsFile])
	}
	if !strings.Contains(string(d.Files[DraftXRDFile]), AnnotationImplements+": postgresql") {
		t.Errorf("the XRD copy is not annotated: %s", d.Files[DraftXRDFile])
	}
	c, err := contract.Parse(bytes.NewReader(d.Files["pacto.yaml"]))
	if err != nil {
		t.Fatalf("pacto.yaml: %v\n%s", err, d.Files["pacto.yaml"])
	}
	rep := Static(in.Interface, Bundle{Contract: c, Files: d.Files})
	if len(rep.Refusals) > 0 || len(rep.Notes) != 1 || rep.Notes[0].Code != refusal.AdapterPartialCoverage {
		t.Errorf("static leg over the draft: %v notes %+v", codes(rep), rep.Notes)
	}
}

// TestDraftAdapterRefuses: a core input, key or status path with no
// source, an XRD annotated for another interface, a restorable core over
// an XRD with no spec.restore, and no Composition naming a class.
func TestDraftAdapterRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*DraftInput)
		want []string
	}{
		"core input": {func(in *DraftInput) {
			in.XRD = []byte(strings.Replace(brownfieldXRD, "pgVersion", "engine", 1))
		}, []string{"AdapterCoreUnmapped version"}},
		"output key": {func(in *DraftInput) { in.SecretKeys = []string{"host", "port", "password"} }, []string{"AdapterOutputMissing outputs.keys.user"}},
		"status": {func(in *DraftInput) {
			in.XRD = []byte(strings.Replace(brownfieldXRD, "secretName: {type: string}", "name: {type: string}", 1))
		}, []string{"AdapterOutputMissing outputs.status.secretName"}},
		"annotation": {func(in *DraftInput) {
			in.XRD = []byte(strings.Replace(brownfieldXRD, "metadata: {name: xpostgres.platform.acme.io}", "metadata: {name: x, annotations: {pacto.trianalab.io/implements: mysql}}", 1))
		}, []string{"AdapterInterfaceMismatch target"}},
		"restore": {func(in *DraftInput) {
			in.Interface = with(in.Interface, "configuration/provisioning.schema.json", `"required"`, `"x-pacto-restore": ["snapshot"], "required"`)
		}, []string{"AdapterCoreUnmapped restore"}},
		"classes": {func(in *DraftInput) { in.Compositions = []string{"dev", "prod"} }, []string{"ClassNotOffered classes"}},
	} {
		t.Run(name, func(t *testing.T) {
			in := draftIn(t)
			tc.edit(&in)
			if got := refusalCodes(DraftAdapter(in).Refusals); !slices.Equal(got, tc.want) {
				t.Errorf("refusals %v, want %v", got, tc.want)
			}
		})
	}
}

// TestDraftAdapterOverFixtures: the kind fixtures' XRDs. The managed
// fixture declares no schema, so every core input is unmapped; the
// brownfield fixture covers the core under its own names (D17, BF1).
func TestDraftAdapterOverFixtures(t *testing.T) {
	in := draftIn(t)
	raw, err := os.ReadFile("../../tests/acceptance/kind/fixtures/managed/xrd.yaml")
	if err != nil {
		t.Fatal(err)
	}
	in.XRD = raw
	if got := refusalCodes(DraftAdapter(in).Refusals); !slices.Contains(got, "AdapterCoreUnmapped storageGi") || !slices.Contains(got, "AdapterCoreUnmapped version") {
		t.Errorf("managed fixture refusals %v", got)
	}
	raw, err = os.ReadFile("../../tests/acceptance/kind/fixtures/brownfield/xrd.yaml")
	if err != nil {
		t.Fatal(err)
	}
	in.XRD, in.SecretKeys = raw, []string{"host", "port", "dbname", "username", "password", "uri"}
	d := DraftAdapter(in)
	if len(d.Refusals) > 0 {
		t.Fatalf("brownfield fixture refusals %v", refusalCodes(d.Refusals))
	}
	doc, _ := producer.ParseBinding(d.Files[AdapterFile])
	if doc.Target.Kind != "XPostgres" || doc.Outputs.KeyMap["user"] != "username" {
		t.Errorf("brownfield draft %s", d.Files[AdapterFile])
	}
}

// TestDraftAdapterCreatesNoSecret: a ceiling that names a Secret drafts
// creates without it, since a Secret comes only through outputs.keys.
func TestDraftAdapterCreatesNoSecret(t *testing.T) {
	in := draftIn(t)
	in.Interface = withInterface(in.Interface, func(ci *contract.CanonicalInterface) {
		ci.Creates = append(ci.Creates, contract.InterfaceResource{Kind: "Secret"},
			contract.InterfaceResource{Group: "rds.aws.upbound.io", Kind: "Instance"})
	})
	doc, err := producer.ParseBinding(DraftAdapter(in).Files[AdapterFile])
	if err != nil {
		t.Fatal(err)
	}
	if want := []producer.GVK{{Group: "rds.aws.upbound.io", Kind: "Instance"}}; !slices.Equal(doc.Creates, want) {
		t.Errorf("creates %+v, want %+v", doc.Creates, want)
	}
}
