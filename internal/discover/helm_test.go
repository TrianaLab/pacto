package discover

import (
	"bytes"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

const (
	helmLockedDir   = "testdata/helm/locked"
	helmUnlockedDir = "testdata/helm/unlocked"
	helmValuesDir   = "testdata/helm/values"
	helmCredsDir    = "testdata/helm/creds"
	helmLockDigest  = "sha256:3f1b0c2d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9"
)

// findingsOf are the findings of r with code.
func findingsOf(r Reading, code string) []contract.InferredFinding {
	var out []contract.InferredFinding
	for _, f := range r.Findings {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

func TestChartLockedDependencyInputs(t *testing.T) {
	r := readFixture(t, helmLockedDir)
	want := []contract.InferredChartDependency{{Chart: "chart", Name: "redis", Version: "19.0.2", Repository: "https://charts.bitnami.com/bitnami", Digest: helmLockDigest}}
	if !slices.Equal(r.ChartDependencies, want) {
		t.Errorf("chart dependencies = %+v, want %+v", r.ChartDependencies, want)
	}
	if got := findingsOf(r, CodeChartDependencyUnlocked); len(got) != 0 {
		t.Errorf("findings = %+v", got)
	}
	rec, err := CompleteIn(helmLockedDir, helmLockedDir, nil, contract.InferredInputs{Pacto: "4.6.0"}, nil)
	if err != nil || rec == nil || !slices.Equal(rec.Inputs.ChartDependencies, want) {
		t.Fatalf("record = %+v, %v", rec, err)
	}
}

func TestUnlockedChartDependencyFinding(t *testing.T) {
	r := readFixture(t, helmUnlockedDir)
	want := []contract.InferredFinding{
		{Code: CodeChartDependencyUnlocked, Source: "chart/Chart.yaml:5", Message: "chart dependency 'postgresql' has no Chart.lock digest, not read"},
		{Code: CodeChartDependencyUnlocked, Source: "chart/Chart.yaml:8", Message: "chart dependency 'redis' has no Chart.lock digest, not read"},
	}
	if got := findingsOf(r, CodeChartDependencyUnlocked); !slices.Equal(got, want) {
		t.Errorf("findings = %+v, want %+v", got, want)
	}
	if len(r.ChartDependencies) != 0 {
		t.Errorf("chart dependencies = %+v", r.ChartDependencies)
	}
}

func TestChartLockMissingEntry(t *testing.T) {
	chart := "name: payments\ndependencies:\n  - name: postgresql\n    version: 15.x\n  - name: redis\n    version: 19.x\n"
	for name, lock := range map[string]string{
		"entry missing":  "dependencies:\n- name: postgresql\n  version: 15.1.0\ndigest: " + helmLockDigest + "\n",
		"digest missing": "dependencies:\n- name: postgresql\n  version: 15.1.0\n- name: redis\n  version: 19.0.2\n",
	} {
		r := readFixture(t, writeFiles(t, map[string]string{"Chart.yaml": chart, "Chart.lock": lock}))
		got := findingsOf(r, CodeChartDependencyUnlocked)
		switch name {
		case "entry missing":
			if len(got) != 1 || got[0].Source != "Chart.yaml:5" || !strings.Contains(got[0].Message, "'redis'") ||
				len(r.ChartDependencies) != 1 || r.ChartDependencies[0].Chart != "." || r.ChartDependencies[0].Version != "15.1.0" {
				t.Errorf("%s: findings %+v, dependencies %+v", name, got, r.ChartDependencies)
			}
		default:
			if len(got) != 2 || len(r.ChartDependencies) != 0 {
				t.Errorf("%s: findings %+v, dependencies %+v", name, got, r.ChartDependencies)
			}
		}
	}
}

func TestChartLockUnreadable(t *testing.T) {
	r := readFixture(t, writeFiles(t, map[string]string{"Chart.yaml": "name: x\ndependencies:\n  - name: redis\n", "Chart.lock": ": [\n"}))
	if got := findingsOf(r, CodeUnreadable); len(got) != 1 || got[0].Source != "Chart.lock" {
		t.Errorf("unreadable = %+v", got)
	}
	if got := findingsOf(r, CodeChartDependencyUnlocked); len(got) != 1 {
		t.Errorf("unlocked = %+v", got)
	}
}

// openLog is a folder that records every path opened in it.
type openLog struct {
	fs.FS
	opened *[]string
}

func (o openLog) Open(name string) (fs.File, error) {
	*o.opened = append(*o.opened, name)
	return o.FS.Open(name)
}

func TestChartDependencyNeverFetched(t *testing.T) {
	var opened []string
	r := Read(Input{Folder: openLog{FS: os.DirFS(helmLockedDir), opened: &opened}, FolderPath: ".", Name: "payments"})
	if slices.ContainsFunc(opened, func(p string) bool { return strings.HasSuffix(p, ".tgz") }) {
		t.Errorf("a vendored chart was opened: %q", opened)
	}
	if len(r.Findings) != 0 || len(r.ChartDependencies) != 1 {
		t.Errorf("findings %+v, dependencies %+v", r.Findings, r.ChartDependencies)
	}
}

func TestValuesImageAndPort(t *testing.T) {
	r := readFixture(t, helmValuesDir)
	img := field(t, r.Fields, "image")
	if img.Value != "ghcr.io/acme/payments:2.0.1" || img.Source != "chart/values.yaml:2" || img.Confidence != contract.ConfidenceLikely || img.Declare != "" {
		t.Errorf("image = %+v", img)
	}
	for name, want := range map[string]string{"ports[80]": "80/tcp @ chart/values.yaml:5", "ports[8080]": "8080/tcp @ chart/values.yaml:7", "ports[9090]": "9090/udp @ chart/values.yaml:9"} {
		if f := field(t, r.Fields, name); f.Value+" @ "+f.Source != want || f.Declare != "" {
			t.Errorf("%s = %+v, want %s", name, f, want)
		}
	}
	if slices.ContainsFunc(r.Fields, func(f contract.Inferred) bool { return strings.Contains(f.Value, "http") }) {
		t.Errorf("a named targetPort was read as a port: %+v", r.Fields)
	}
	for _, values := range []string{
		"image: ghcr.io/acme/plain:1\nservice: {port: 0}\ncontainerPort: '8080'\n",
		"image: {repository: ghcr.io/acme/plain}\nports: [{containerPort: 53, protocol: SCTP}]\n",
	} {
		got := readFixture(t, writeFiles(t, map[string]string{"Chart.yaml": "name: x\n", "values.yaml": values}))
		if f := field(t, got.Fields, "image"); !strings.HasPrefix(f.Value, "ghcr.io/acme/plain") || f.Source != "values.yaml:1" {
			t.Errorf("image = %+v", f)
		}
		if slices.ContainsFunc(got.Fields, func(f contract.Inferred) bool { return strings.HasPrefix(f.Field, "ports[") }) {
			t.Errorf("%q: ports read: %+v", values, got.Fields)
		}
	}
}

func TestValuesEnvKeysOnly(t *testing.T) {
	r := readFixture(t, helmValuesDir)
	got := map[string]string{}
	for _, f := range r.Fields {
		if strings.HasPrefix(f.Field, "configuration.") {
			got[f.Field] = f.Source + " " + strings.Join(f.Outranks, ",")
		}
	}
	want := map[string]string{
		"configuration.API_TOKEN":   "chart/values.yaml:15 ",
		"configuration.DB_PASSWORD": "chart/values.yaml:12 ",
		"configuration.LOG_LEVEL":   "chart/values.yaml:13 chart/values-prod.yaml:2",
		"configuration.REGION":      "chart/values-prod.yaml:3 ",
	}
	if len(got) != len(want) {
		t.Fatalf("configuration = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if f := field(t, r.Fields, "configuration.LOG_LEVEL"); f.Value != "string" || f.Declare != `"LOG_LEVEL": {"type":"string"}` {
		t.Errorf("LOG_LEVEL = %+v", f)
	}
}

func TestValuesSensitiveKeyWriteOnly(t *testing.T) {
	r := readFixture(t, helmValuesDir)
	for _, key := range []string{"DB_PASSWORD", "API_TOKEN"} {
		if f := field(t, r.Fields, "configuration."+key); f.Value != "string, writeOnly" || !strings.Contains(f.Declare, `"writeOnly":true`) {
			t.Errorf("%s = %+v", key, f)
		}
	}
}

func TestDiscoveryNeverRecordsEnvValues(t *testing.T) {
	rec, err := CompleteIn(helmValuesDir, helmValuesDir, nil, contract.InferredInputs{Pacto: "4.6.0"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := findingsOf(Reading{Findings: rec.Findings}, CodeUnreadable); len(got) != 1 || got[0].Source != "chart/values-broken.yaml" {
		t.Errorf("unreadable = %+v", got)
	}
	out := rec.Marshal()
	for _, leak := range []string{"hunter2", "s3cr3t-values", "eu-west-1", "warn"} {
		if bytes.Contains(out, []byte(leak)) {
			t.Errorf("the record holds %q:\n%s", leak, out)
		}
	}
	if _, err := contract.ParseInferredRecord(out); err != nil {
		t.Error(err)
	}
}

func TestChartDeeperThanTwoIgnored(t *testing.T) {
	r := readFixture(t, helmValuesDir)
	if slices.ContainsFunc(r.Fields, func(f contract.Inferred) bool { return strings.HasPrefix(f.Source, "a/") }) {
		t.Errorf("a chart three folders deep was read: %+v", r.Fields)
	}
	r = readFixture(t, writeFiles(t, map[string]string{"a/b/Chart.yaml": "name: x\n", "a/b/values.yaml": "image: ghcr.io/acme/two:1\n", "values.yaml": "image: ghcr.io/acme/nochart:1\n"}))
	if f := field(t, r.Fields, "image"); f.Value != "ghcr.io/acme/two:1" || len(f.Outranks) != 0 {
		t.Errorf("image = %+v", f)
	}
}

// A subchart unpacked under the chart's charts/ folder is a dependency: its
// image and ports never join the service's. A charts/ folder that is no
// chart's holds charts of their own.
func TestUnpackedSubchartIgnored(t *testing.T) {
	r := readFixture(t, writeFiles(t, map[string]string{
		"Chart.yaml":                "name: svc\n",
		"values.yaml":               "image: ghcr.io/acme/svc:1\n",
		"charts/redis/Chart.yaml":   "name: redis\n",
		"charts/redis/values.yaml":  "image: redis:7\nservice:\n  port: 6379\n",
		"other/charts/x/Chart.yaml": "name: x\n",
	}))
	if f := field(t, r.Fields, "image"); f.Value != "ghcr.io/acme/svc:1" || len(f.Outranks) != 0 || slices.ContainsFunc(r.Fields, func(f contract.Inferred) bool { return f.Field == "ports[6379]" }) {
		t.Errorf("fields = %+v", r.Fields)
	}
	r = readFixture(t, writeFiles(t, map[string]string{"charts/api/Chart.yaml": "name: api\n", "charts/api/values.yaml": "image: ghcr.io/acme/api:1\n"}))
	if f := field(t, r.Fields, "image"); f.Value != "ghcr.io/acme/api:1" {
		t.Errorf("image = %+v", f)
	}
}

func TestValuesKeysRespectDeclaredFilter(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(helmValuesDir)); err != nil {
		t.Fatal(err)
	}
	writeTree(t, dir, map[string]string{"schema.json": `{"properties": {"LOG_LEVEL": {"type": "string"}}}`})
	for name, cfg := range map[string]contract.Configuration{
		"listed":   {Name: "env", Schema: "schema.json", Values: map[string]any{"API_TOKEN": "x"}},
		"unlisted": {Name: "base", Ref: "oci://reg/platform/base-config"},
	} {
		rec, err := CompleteIn(dir, dir, &contract.Contract{Configurations: []contract.Configuration{cfg}}, contract.InferredInputs{Pacto: "4.6.0"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range rec.Fields {
			if strings.HasPrefix(f.Field, "configuration.") {
				got = append(got, f.Field)
			}
		}
		want := map[string][]string{"listed": {"configuration.DB_PASSWORD", "configuration.REGION"}}[name]
		if !slices.Equal(got, want) {
			t.Errorf("%s: configuration = %q, want %q", name, got, want)
		}
	}
}

// A folder that is itself a chart still has its catalog file, Compose file
// and overlays read; its values and subcharts stay the chart's.
func TestChartAtFolderRoot(t *testing.T) {
	r := readFixture(t, writeFiles(t, map[string]string{
		"Chart.yaml":                       "apiVersion: v2\nname: svc\nversion: 0.1.0\n",
		"values.yaml":                      "image:\n  repository: r/svc\n  tag: \"1\"\n",
		"catalog-info.yaml":                "apiVersion: backstage.io/v1alpha1\nkind: Component\nmetadata: {name: svc}\nspec: {owner: group:team-a, system: shop}\n",
		"compose.yaml":                     "services:\n  svc:\n    image: r/svc:compose\n    ports: [\"80\"]\n",
		"overlays/prod/kustomization.yaml": "resources: []\n",
		"charts/sub/Chart.yaml":            "apiVersion: v2\nname: sub\nversion: 0.1.0\n",
		"charts/sub/catalog-info.yaml":     "not: read\n",
	}))
	for _, name := range []string{"service.owner", "service.domain", "ports[80]", "environments[prod].file"} {
		field(t, r.Fields, name)
	}
	if f := field(t, r.Fields, "image"); f.Value != "r/svc:1" || !slices.Equal(f.Outranks, []string{"compose.yaml:3"}) {
		t.Errorf("image = %+v", f)
	}
}

// A placeholder values-<env>.yaml still names its environment.
func TestEmptyValuesFileNamesEnvironment(t *testing.T) {
	r := readFixture(t, writeFiles(t, map[string]string{
		"chart/Chart.yaml":             "apiVersion: v2\nname: svc\nversion: 0.1.0\n",
		"chart/values-production.yaml": "replicas: 3\n",
		"chart/values-staging.yaml":    "# staging overrides\n",
	}))
	for _, name := range []string{"environments[production].file", "environments[staging].file"} {
		field(t, r.Fields, name)
	}
}

// A wrapper chart sets its dependencies' values under their key: the alias,
// else the name. Each key's image, service.port and environment keys are
// read; two keys with an image are two components, a finding.
func TestValuesUnderDependencyKey(t *testing.T) {
	chart := "apiVersion: v2\nname: wrap\nversion: 0.1.0\ndependencies:\n  - name: base-app\n    alias: api\n    version: 1.0.0\n    repository: oci://registry.example/charts\n"
	r := readFixture(t, writeFiles(t, map[string]string{
		"Chart.yaml":  chart,
		"values.yaml": "api:\n  image:\n    repository: registry.example/api\n    tag: 2.1.0\n  service:\n    port: 8443\n  env:\n    FEATURE_FLAGS: \"on\"\n",
	}))
	if f := field(t, r.Fields, "image"); f.Value != "registry.example/api:2.1.0" || f.Source != "values.yaml:3" {
		t.Errorf("image = %+v", f)
	}
	field(t, r.Fields, "ports[8443]")
	field(t, r.Fields, "configuration.FEATURE_FLAGS")
	if got := findingsOf(r, CodeAmbiguous); len(got) != 0 {
		t.Errorf("one component is no finding: %+v", got)
	}

	two := chart + "  - name: worker\n    version: 1.0.0\n    repository: oci://registry.example/charts\n"
	r = readFixture(t, writeFiles(t, map[string]string{
		"Chart.yaml":  two,
		"values.yaml": "api:\n  image: registry.example/api:2.1.0\nworker:\n  image: registry.example/worker:2.1.0\n",
	}))
	got := findingsOf(r, CodeAmbiguous)
	if len(got) != 1 || !strings.Contains(got[0].Message, "2 components: one contract per component") || got[0].Source != "values.yaml" {
		t.Errorf("findings = %+v", got)
	}
}
