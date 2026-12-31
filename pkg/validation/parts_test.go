package validation

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestComposedOfferingParts (D3): a composed offering names two or more
// pinned parts in place of implements. Parts beside implements, an
// unpinned part, a repeated part name and a 2.5 contract are refused, and
// a configuration's partOf parses beside a ref only.
func TestComposedOfferingParts(t *testing.T) {
	pin := func(n string) string { return "oci://registry.acme.io/" + n + "@sha256:" + strings.Repeat("a", 64) }
	doc := func(version, extra, parts string) string {
		return "pactoVersion: \"" + version + "\"\nservice:\n  name: data-stack\n  version: 1.0.0\n  owner: {team: platform}\n  offering: data-stack\n" + extra +
			"  parts:\n" + parts
	}
	two := "    - {name: db, ref: " + pin("postgresql") + ", values: {storageGi: 20}, open: [storageGi]}\n    - {name: route, ref: " + pin("http-route") + "}\n"
	for name, tc := range map[string]struct {
		raw  string
		code string
	}{
		"valid":      {doc("2.6", "", two), ""},
		"implements": {doc("2.6", "  implements: {ref: "+pin("iface")+"}\n", two), "SCHEMA_VIOLATION"},
		"unpinned":   {doc("2.6", "", "    - {name: db, ref: oci://registry.acme.io/postgresql:1.0.0}\n    - {name: route, ref: "+pin("http-route")+"}\n"), "SCHEMA_VIOLATION"},
		"duplicate":  {doc("2.6", "", "    - {name: db, ref: "+pin("postgresql")+"}\n    - {name: db, ref: "+pin("http-route")+"}\n"), "DUPLICATE_PART_NAME"},
		"one part":   {doc("2.6", "", "    - {name: db, ref: "+pin("postgresql")+"}\n"), "SCHEMA_VIOLATION"},
		"needs 2.6":  {doc("2.5", "", two), "NEEDS_PACTO_2_6"},
	} {
		c, err := contract.Parse(strings.NewReader(tc.raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		res := Validate(c, []byte(tc.raw), nil)
		if tc.code == "" {
			if !res.IsValid() || len(c.Service.Parts) != 2 || c.Service.Parts[0].Open[0] != "storageGi" {
				t.Errorf("%s: %+v %+v", name, res.Errors, c.Service.Parts)
			}
			continue
		}
		if !errHas(res, tc.code) {
			t.Errorf("%s: want %s, got %+v", name, tc.code, res.Errors)
		}
	}
	part := func(version, entry string) string {
		return "pactoVersion: \"" + version + "\"\nservice: {name: shop, version: 1.0.0, owner: {team: t}}\nconfigurations:\n  - " + entry + "\n"
	}
	for raw, code := range map[string]string{
		part("2.6", "{name: data-db, ref: "+pin("postgresql")+", partOf: data, required: true}"):       "",
		part("2.6", "{name: data-db, schema: s.json, partOf: data, required: true}"):                   "SCHEMA_VIOLATION",
		part("2.5", "{name: data-db, ref: "+pin("postgresql")+", partOf: data, required: true}"):       "NEEDS_PACTO_2_6",
		part("2.6", "{name: data-db, ref: "+pin("postgresql")+", partOf: Not_A_Name, required: true}"): "SCHEMA_VIOLATION",
	} {
		c, err := contract.Parse(strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		res := Validate(c, []byte(raw), nil)
		if code == "" && (!res.IsValid() || c.Configurations[0].PartOf != "data") || code != "" && !errHas(res, code) {
			t.Errorf("%s: want %q, got %+v", raw, code, res.Errors)
		}
	}
}

// errHas reports whether res holds an error with code.
func errHas(res ValidationResult, code string) bool {
	return slices.ContainsFunc(res.Errors, func(e contract.ValidationError) bool { return e.Code == code })
}
