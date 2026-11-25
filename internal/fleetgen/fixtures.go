package fleetgen

import (
	"fmt"
	"strings"
	"testing/fstest"
)

// wideAPI is an OpenAPI document of 300 operations: 100 paths of three
// methods each.
var wideAPI = func() []byte {
	var b strings.Builder
	b.WriteString("openapi: 3.0.3\ninfo:\n  title: api\n  version: 1.0.0\npaths:\n")
	for p := range 100 {
		fmt.Fprintf(&b, "  /resources/r%03d:\n", p)
		for _, m := range []string{"get", "put", "delete"} {
			fmt.Fprintf(&b, "    %s:\n      responses:\n        \"200\":\n          description: ok\n", m)
		}
	}
	return []byte(b.String())
}()

// wideSchema is a configuration schema of 100 keys.
var wideSchema = func() []byte {
	keys := make([]string, 100)
	for k := range keys {
		keys[k] = fmt.Sprintf("%q:{\"type\":\"string\"}", fmt.Sprintf("key%03d", k))
	}
	return []byte(`{"type":"object","properties":{` + strings.Join(keys, ",") + "}}")
}()

// wideSBOM is an SPDX SBOM of 40 packages under 40 licences.
var wideSBOM = func() []byte {
	pkgs := make([]string, 40)
	for k := range pkgs {
		pkgs[k] = fmt.Sprintf(`{"name":"lib-%02d","versionInfo":"1.0.%d","licenseConcluded":"LicenseRef-fleet-%02d"}`, k, k, k)
	}
	return []byte(`{"spdxVersion":"SPDX-2.3","packages":[` + strings.Join(pkgs, ",") + "]}")
}()

// widen writes the wide revision's configuration and 200 metadata keys and
// adds its schema and SBOM to files.
func widen(b *strings.Builder, files fstest.MapFS) {
	files["config/schema.json"] = &fstest.MapFile{Data: wideSchema}
	files["sbom/app.spdx.json"] = &fstest.MapFile{Data: wideSBOM}
	b.WriteString("configurations:\n  - name: app\n    schema: config/schema.json\n    required: false\nmetadata:\n")
	for k := range 200 {
		fmt.Fprintf(b, "  key%03d: value-%03d\n", k, k)
	}
}
