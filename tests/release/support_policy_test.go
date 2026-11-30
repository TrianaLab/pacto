package release

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// The support-policy gate: docs/support-policy.md, SECURITY.md, the contract
// reference index and the installation page state which pactoVersions, CRD
// versions and release lines Pacto supports. supportPolicyFindings compares
// each statement with the code (contract.SupportedVersions, the generated
// CRDs) and with the release the pending changesets produce, so a change that
// adds a pactoVersion or bumps a major fails until its row is written.

// oldVersion is the deprecated CRD version, split so no tracked file spells
// the deprecated group/version pair the v1 guard forbids.
const oldVersion = "v1" + "alpha1"

// crdRemovalChartMajor is the chart major the deprecationWarning names for the
// removal of oldVersion. The change that removes it updates or deletes this.
const crdRemovalChartMajor = 8

// releasedPactoVersions lists every pactoVersion released or shipping in the
// pending release. A released version leaves SupportedVersions only in a core
// major after the date its policy row commits to; a new version appends itself.
var releasedPactoVersions = []string{"2.0", "2.1", "2.2", "2.3", "2.4", "2.5", "2.6"}

// TestSupportPolicy: the repository's support statements agree with the code,
// the generated CRDs and the release the pending changesets produce.
func TestSupportPolicy(t *testing.T) {
	root := repoRoot(t)
	var findings []string
	doc := func(rel string) string {
		text, f := readDoc(root, rel)
		findings = append(findings, f...)
		return text
	}
	in := supportInputs{
		Policy:        doc("docs/support-policy.md"),
		Security:      doc("SECURITY.md"),
		ContractIndex: doc("docs/contract-reference/index.md"),
		Install:       doc("docs/support-policy.md"),
		Compat:        doc("integrations/kubernetes/docs/generated/_compatibility.md"),
		Supported:     contract.SupportedVersions,
		Now:           time.Now(),
	}
	var err error
	if in.CRDs, err = readCRDRows(filepath.Join(root, "integrations/kubernetes/config/crd/bases")); err != nil {
		t.Fatal(err)
	}
	if in.NextCore, in.NextK8s, err = nextVersions(root); err != nil {
		t.Fatal(err)
	}
	var chart struct{ Version string }
	if err := yaml.Unmarshal([]byte(readFile(t, root, "integrations/kubernetes/charts/pacto-operator/Chart.yaml")), &chart); err != nil {
		t.Fatal(err)
	}
	manifest := loadManifestVersions(t, root)
	parse := func(name, s string) relver {
		v, err := parseSemver(s)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return v
	}
	in.ChartMajor = parse("Chart.yaml version", chart.Version).Major
	in.ManifestCore = parse("manifest core", manifest["core"])
	in.ManifestK8s = parse("manifest k8s-module", manifest["k8s-module"])
	in.ManifestChartMajor = parse("manifest operator-chart", manifest["operator-chart"]).Major
	if findings = append(findings, supportPolicyFindings(in)...); len(findings) > 0 {
		t.Errorf("the support statements disagree with the repository:\n%s", strings.Join(findings, "\n"))
	}
}

func validInputs() supportInputs {
	return supportInputs{
		Policy:        fixturePolicy(),
		Security:      fixtureSecurity,
		ContractIndex: fixtureIndex([]string{"2.0", "2.1", "2.2", "2.3", "2.4", "2.5", "2.6"}),
		Install:       fixtureInstall,
		Compat:        fixtureCompat,
		Supported:     []string{"2.0", "2.1", "2.2", "2.3", "2.4", "2.5", "2.6"},
		CRDs: append(fixtureCRDs("pacto.trianalab.io", "pactos"),
			fixtureCRDs("delivery.pacto.trianalab.io", "approvals", "stages")...),
		NextCore:           relver{4, 7, 0},
		NextK8s:            relver{7, 0, 0},
		ManifestCore:       relver{4, 6, 1},
		ManifestK8s:        relver{6, 6, 0},
		ChartMajor:         6,
		ManifestChartMajor: 6,
		Now:                time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC),
	}
}

func fixturePolicy() string {
	return "# Support policy\n\n## Contract versions\n\n" +
		"| pactoVersion | Status | Read by | Window |\n|---|---|---|---|\n" +
		"| `\"2.0\"` | supported | core 4.x | at least until 2027-10-28 |\n" +
		"| `\"2.1\"` | supported | core 4.x | at least until 2027-10-29 |\n" +
		"| `\"2.2\"` | supported | core 4.x | at least until 2027-10-30 |\n" +
		"| `\"2.3\"` | supported | core 4.x | at least until 2027-11-16 |\n" +
		"| `\"2.4\"` | supported | core 4.x | at least until 2027-11-21 |\n" +
		"| `\"2.5\"` | supported | core 4.x | 12 months after core 4.7.0 |\n" +
		"| `\"2.6\"` | current | core 4.x | - |\n" +
		"| `1.x` | manual migration | none | see MIGRATION.md |\n\n" +
		"## CRD versions\n\n" +
		"| Group | Version | Served | Storage | Deprecated | Removed in |\n|---|---|---|---|---|---|\n" +
		"| `pacto.trianalab.io` | `v1` | yes | yes | no | - |\n" +
		fmt.Sprintf("| `pacto.trianalab.io` | `%s` | yes | no | yes | chart 8.0 |\n", oldVersion) +
		"| `delivery.pacto.trianalab.io` | `v1` | yes | yes | no | - |\n" +
		fmt.Sprintf("| `delivery.pacto.trianalab.io` | `%s` | yes | no | yes | chart 8.0 |\n\n", oldVersion) +
		"## Release lines\n\n| Line | Current major | Security fixes |\n|---|---|---|\n" +
		"| Pacto core | `v4.x` | latest release only |\n" +
		"| Kubernetes operator and chart | `7.x` | latest release only |\n"
}

const fixtureSecurity = "# Security Policy\n\n## Supported Versions\n\n| Component | Supported |\n|---|---|\n" +
	"| Pacto CLI and core library (`v4.x`) | latest release only |\n" +
	"| Kubernetes operator, Helm chart and Go module (`7.x`) | latest release only |\n\n" +
	"See the [support policy](docs/support-policy.md).\n"

const fixtureInstall = "# Installation\n\n## Versions\n\n| Version | What it versions | Current major |\n|---|---|---|\n" +
	"| `pactoVersion` | The contract format | `\"2.0\"` to `\"2.6\"` |\n" +
	"| Pacto core | The CLI and library | 4.x |\n" +
	"| Kubernetes integration | The operator and chart | 7.x |\n\n" +
	"A contract with `pactoVersion: \"2.5\"` needs Pacto core 4.6.0 or later and\noperator 6.6.0 or later. " +
	"A contract with `pactoVersion: \"2.6\"` needs Pacto core 4.7.0 or later and\noperator 7.0.0 or later.\n\n" +
	"## Verify the installation\n"

const fixtureCompat = "## Version compatibility\n\n" +
	"Contracts with `pactoVersion: \"2.5\"` need Pacto core 4.6.0 or later and operator 6.6.0 or later. " +
	"Contracts with `pactoVersion: \"2.6\"` need Pacto core 4.7.0 or later and operator 7.0.0 or later.\n"

func fixtureIndex(versions []string) string {
	var b strings.Builder
	b.WriteString("# Contract Reference\n\n## Schemas\n\n| pactoVersion | Schema | Support |\n|---|---|---|\n")
	for _, v := range versions {
		fmt.Fprintf(&b, "| `\"%s\"` | `pacto-v%s.schema.json` | [window](../support-policy.md#contract-versions) |\n", v, v)
	}
	return b.String()
}

// fixtureCRDs returns the 512-S4 version rows for each named CRD of group.
func fixtureCRDs(group string, plurals ...string) []crdRow {
	var rows []crdRow
	for _, p := range plurals {
		rows = append(rows,
			crdRow{Group: group, Name: p, Version: "v1", Served: true, Storage: true},
			crdRow{Group: group, Name: p, Version: oldVersion, Served: true, Deprecated: true, RemovedIn: "chart 8.0"})
	}
	return rows
}

// swap replaces old with new in *s and panics when old is absent, so a
// fixture mutation that stops matching fails loudly instead of testing nothing.
func swap(s *string, old, new string) {
	if !strings.Contains(*s, old) {
		panic(fmt.Sprintf("fixture has no %q", old))
	}
	*s = strings.Replace(*s, old, new, 1)
}

func dropRow(s *string, prefix string) {
	lines := strings.Split(*s, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			*s = strings.Join(append(lines[:i:i], lines[i+1:]...), "\n")
			return
		}
	}
	panic(fmt.Sprintf("fixture has no row %q", prefix))
}

func TestSupportPolicyGateFindings(t *testing.T) {
	old := oldVersion
	coreLines := []string{
		"SECURITY.md names core v4.x but the next release is core 5.0.0",
		"support-policy.md: Release lines name core v4.x but the next release is core 5.0.0",
	}
	cases := map[string]struct {
		mutate func(*supportInputs)
		want   []string
	}{
		"baseline": {func(*supportInputs) {}, nil},
		"pactoVersion_added": {
			func(in *supportInputs) { in.Supported = append(in.Supported, "2.7") },
			[]string{
				"support-policy.md lists pactoVersion 2.0-2.6 but contract.SupportedVersions has 2.0-2.7",
				"pactoVersion 2.7 is supported but missing from releasedPactoVersions",
				"contract-reference/index.md has no Schemas row for pactoVersion 2.7",
			},
		},
		"chart_major_pending": {
			func(in *supportInputs) {
				in.NextK8s, in.ManifestCore, in.ManifestK8s = relver{8, 0, 0}, relver{4, 7, 0}, relver{7, 0, 0}
				in.ChartMajor, in.ManifestChartMajor = 7, 7
			},
			[]string{
				"SECURITY.md names operator 7.x but the next release is operator 8.0.0",
				"support-policy.md: Release lines name operator 7.x but the next release is operator 8.0.0",
				"support-policy.md: Versions names Kubernetes integration 7.x but the next release is operator 8.0.0",
				"support-policy.md: pacto.trianalab.io " + old + " is removed in chart 8.0, and the next release is chart 8.0.0: remove it first or move its removal to chart 9.0",
				"support-policy.md: delivery.pacto.trianalab.io " + old + " is removed in chart 8.0, and the next release is chart 8.0.0: remove it first or move its removal to chart 9.0",
				"chart 8.0.0 is pending but the manifest has chart 7.0.0: the CRD window needs chart 7.2.0 released first",
			},
		},
		"core_major_pending": {
			func(in *supportInputs) { in.NextCore = relver{5, 0, 0} },
			append(append([]string{}, coreLines...),
				"support-policy.md: pactoVersion rows 2.0, 2.1, 2.2, 2.3, 2.4, 2.5 name core 4.x but the next release is core 5.0.0",
				"support-policy.md: Versions names Pacto core 4.x but the next release is core 5.0.0",
				"support-policy.md: pactoVersion 2.6 needs core 4.7.0 but the next release is core 5.0.0",
				"_compatibility.md: pactoVersion 2.6 needs core 4.7.0 but the next release is core 5.0.0",
			),
		},
		"pactoVersion_removed_row": {
			func(in *supportInputs) { dropRow(&in.Policy, "| `\"2.3\"`") },
			[]string{"support-policy.md lists pactoVersion 2.0, 2.1, 2.2, 2.4, 2.5, 2.6 but contract.SupportedVersions has 2.0-2.6"},
		},
		"current_row_not_current": {
			func(in *supportInputs) { swap(&in.Policy, "| current |", "| supported |") },
			[]string{"support-policy.md: pactoVersion 2.6 is current but its row says supported"},
		},
		"old_row_wrong_core_line": {
			func(in *supportInputs) {
				swap(&in.Policy, "supported | core 4.x | at least until 2027-10-29", "supported | core 3.x | at least until 2027-10-29")
			},
			[]string{"support-policy.md: pactoVersion rows 2.1 name core 3.x but the next release is core 4.7.0"},
		},
		"old_row_no_core_line": {
			func(in *supportInputs) {
				swap(&in.Policy, "supported | core 4.x | at least until 2027-10-29", "supported | every release | at least until 2027-10-29")
			},
			[]string{"support-policy.md: pactoVersion rows 2.1 name no core major; the next release is core 4.7.0"},
		},
		"release_line_without_major": {
			func(in *supportInputs) {
				swap(&in.Security, "(`v4.x`)", "")
				swap(&in.Policy, "| Pacto core | `v4.x` |", "| Pacto core | latest |")
			},
			[]string{
				"SECURITY.md names core no core major; the next release is core 4.7.0",
				"support-policy.md: Release lines name core no core major; the next release is core 4.7.0",
			},
		},
		"release_line_missing": {
			func(in *supportInputs) {
				dropRow(&in.Security, "| Kubernetes operator")
				dropRow(&in.Policy, "| Kubernetes operator")
			},
			[]string{
				"SECURITY.md has no operator row; the next release is operator 7.0.0",
				"support-policy.md: Release lines has no operator row; the next release is operator 7.0.0",
			},
		},
		"install_rows_missing_or_without_major": {
			func(in *supportInputs) {
				dropRow(&in.Install, "| Pacto core |")
				swap(&in.Install, "| The operator and chart | 7.x |", "| The operator and chart | latest |")
			},
			[]string{
				"support-policy.md: Versions has no Pacto core row; the next release is core 4.7.0",
				"support-policy.md: Versions names Kubernetes integration no operator major; the next release is operator 7.0.0",
			},
		},
		"crd_row_short": {
			func(in *supportInputs) {
				swap(&in.Policy, "| `pacto.trianalab.io` | `v1` | yes | yes | no | - |", "| `pacto.trianalab.io` | `v1` | yes | yes | no |")
			},
			[]string{"support-policy.md: CRD versions row \"`pacto.trianalab.io` | `v1` | yes | yes | no\" has 5 cells, want 6"},
		},
		"no_1x_row": {
			func(in *supportInputs) { dropRow(&in.Policy, "| `1.x`") },
			[]string{"support-policy.md has no 1.x row that says the migration is manual"},
		},
		"pactoVersion_dropped_in_minor": {
			func(in *supportInputs) {
				in.Supported = in.Supported[1:]
				swap(&in.Policy, "| `\"2.0\"` | supported |", "| `\"2.0\"` | dropped in core 5.0 |")
				swap(&in.Policy, "at least until 2027-10-28", "at least until 2026-01-01")
			},
			[]string{"support-policy.md: pactoVersion 2.0 is dropped in core 5.0 but the next release is core 4.7.0: drop it only in a core major"},
		},
		"pactoVersion_dropped_shipped_ok": {
			func(in *supportInputs) {
				droppedInCore5(in)
				in.ManifestCore = relver{5, 0, 0}
				in.ContractIndex = fixtureIndex(in.Supported)
				in.Now = time.Date(2027, 11, 1, 0, 0, 0, 0, time.UTC)
			},
			// No drop finding: only the fixture docs still naming core 4.x.
			append(append([]string{}, coreLines...),
				"support-policy.md: pactoVersion rows 2.1, 2.2, 2.3, 2.4, 2.5 name core 4.x but the next release is core 5.0.0",
				"support-policy.md: Versions names Pacto core 4.x but the next release is core 5.0.0",
			),
		},
		"pactoVersion_dropped_before_date": {
			func(in *supportInputs) { droppedInCore5(in) },
			append(append([]string{}, coreLines...),
				"support-policy.md: pactoVersion rows 2.1, 2.2, 2.3, 2.4, 2.5 name core 4.x but the next release is core 5.0.0",
				"support-policy.md: pactoVersion 2.0 is dropped before 2027-10-28, the date its row commits to",
				"support-policy.md: Versions names Pacto core 4.x but the next release is core 5.0.0",
				"support-policy.md: pactoVersion 2.6 needs core 4.7.0 but the next release is core 5.0.0",
				"_compatibility.md: pactoVersion 2.6 needs core 4.7.0 but the next release is core 5.0.0",
			),
		},
		"pactoVersion_dropped_ok": {
			func(in *supportInputs) {
				droppedInCore5(in)
				in.ContractIndex = fixtureIndex(in.Supported)
				in.Now = time.Date(2027, 11, 1, 0, 0, 0, 0, time.UTC)
			},
			append(append([]string{}, coreLines...),
				"support-policy.md: pactoVersion rows 2.1, 2.2, 2.3, 2.4, 2.5 name core 4.x but the next release is core 5.0.0",
				"support-policy.md: Versions names Pacto core 4.x but the next release is core 5.0.0",
				"support-policy.md: pactoVersion 2.6 needs core 4.7.0 but the next release is core 5.0.0",
				"_compatibility.md: pactoVersion 2.6 needs core 4.7.0 but the next release is core 5.0.0",
			),
		},
		"pactoVersion_dropped_silently": {
			func(in *supportInputs) {
				in.Supported = in.Supported[1:]
				in.ContractIndex = fixtureIndex(in.Supported)
				dropRow(&in.Policy, "| `\"2.0\"`")
			},
			[]string{"support-policy.md: pactoVersion 2.0 left contract.SupportedVersions but its row does not say dropped in core N.0"},
		},
		"crd_served_flipped": {
			func(in *supportInputs) {
				swap(&in.Policy, "| `pacto.trianalab.io` | `v1` | yes |", "| `pacto.trianalab.io` | `v1` | no |")
			},
			[]string{
				"support-policy.md: CRD versions has no row for pacto.trianalab.io v1 (served yes, storage yes, deprecated no)",
				"support-policy.md: CRD versions row pacto.trianalab.io v1 (served no, storage yes, deprecated no) matches no generated CRD",
			},
		},
		"crd_new_version": {
			func(in *supportInputs) {
				in.CRDs = append(in.CRDs, crdRow{Group: "pacto.trianalab.io", Name: "pactos", Version: "v2", Served: true})
			},
			[]string{"support-policy.md: CRD versions has no row for pacto.trianalab.io v2 (served yes, storage no, deprecated no)"},
		},
		"crd_group_disagrees": {
			func(in *supportInputs) { in.CRDs = in.CRDs[:len(in.CRDs)-1] },
			[]string{"stages.delivery.pacto.trianalab.io differs from its group: list it on its own row"},
		},
		"crd_group_tie_goes_to_first": {
			func(in *supportInputs) { in.CRDs = slices.Delete(in.CRDs, 3, 4) },
			[]string{
				"stages.delivery.pacto.trianalab.io differs from its group: list it on its own row",
				"support-policy.md: CRD versions row delivery.pacto.trianalab.io " + old + " (served yes, storage no, deprecated yes) matches no generated CRD",
			},
		},
		"crd_own_row_accepted": {
			func(in *supportInputs) {
				in.CRDs = in.CRDs[:len(in.CRDs)-1]
				swap(&in.Policy, "\n\n## Release lines", "\n| `stages.delivery.pacto.trianalab.io` | `v1` | yes | yes | no | - |\n\n## Release lines")
			},
			nil,
		},
		"crd_removed_in_mismatch": {
			func(in *supportInputs) {
				swap(&in.Policy, "| yes | no | yes | chart 8.0 |", "| yes | no | yes | chart 9.0 |")
			},
			[]string{"support-policy.md: pacto.trianalab.io " + old + " is removed in chart 9.0 but its deprecationWarning says chart 8.0"},
		},
		"crd_warning_names_other_major": {
			func(in *supportInputs) {
				for i := range in.CRDs {
					if in.CRDs[i].Group == "pacto.trianalab.io" && in.CRDs[i].Deprecated {
						in.CRDs[i].RemovedIn = "chart 9.0"
					}
				}
				swap(&in.Policy, "| yes | no | yes | chart 8.0 |", "| yes | no | yes | chart 9.0 |")
			},
			[]string{"support-policy.md: pacto.trianalab.io " + old + ": the deprecationWarning removes it in chart 9.0 but crdRemovalChartMajor is 8"},
		},
		"chart_major_before_two_minors": {
			func(in *supportInputs) {
				in.NextK8s, in.ManifestK8s = relver{8, 0, 0}, relver{7, 1, 0}
				var kept []crdRow
				for _, r := range in.CRDs {
					if r.Version != oldVersion {
						kept = append(kept, r)
					}
				}
				in.CRDs = kept
				dropRow(&in.Policy, "| `pacto.trianalab.io` | `"+old+"`")
				dropRow(&in.Policy, "| `delivery.pacto.trianalab.io` | `"+old+"`")
			},
			[]string{
				"SECURITY.md names operator 7.x but the next release is operator 8.0.0",
				"support-policy.md: Release lines name operator 7.x but the next release is operator 8.0.0",
				"support-policy.md: Versions names Kubernetes integration 7.x but the next release is operator 8.0.0",
				"chart 8.0.0 is pending but the manifest has chart 7.1.0: the CRD window needs chart 7.2.0 released first",
				"support-policy.md: pactoVersion 2.6 needs operator 7.0.0 but the next release is operator 8.0.0",
				"_compatibility.md: pactoVersion 2.6 needs operator 7.0.0 but the next release is operator 8.0.0",
			},
		},
		"chart_yaml_lags_manifest": {
			func(in *supportInputs) { in.ManifestChartMajor = 7 },
			[]string{"Chart.yaml is at chart major 6 but the manifest operator-chart is at 7"},
		},
		"security_link_missing": {
			func(in *supportInputs) {
				swap(&in.Security, "[support policy](docs/support-policy.md)", "support policy")
			},
			[]string{"SECURITY.md has no link to docs/support-policy.md"},
		},
		"newest_compat_stale_operator": {
			func(in *supportInputs) { swap(&in.Install, "operator 7.0.0 or later", "operator 6.7.0 or later") },
			[]string{"support-policy.md: pactoVersion 2.6 needs operator 6.7.0 but the next release is operator 7.0.0"},
		},
		"newest_compat_released_ok": {
			func(in *supportInputs) {
				swap(&in.Install, "core 4.7.0 or later and\noperator 7.0.0", "core 4.6.0 or later and\noperator 6.1.0")
			},
			[]string{
				"support-policy.md: pactoVersion 2.6 needs core 4.6.0, not later than 2.5's 4.6.0",
				"support-policy.md: pactoVersion 2.6 needs operator 6.1.0, not later than 2.5's 6.6.0",
			},
		},
		"contract_index_stale_newest": {
			func(in *supportInputs) {
				swap(&in.ContractIndex, "`pacto-v2.5.schema.json` |", "`pacto-v2.5.schema.json` the newest |")
			},
			[]string{"contract-reference/index.md: a Schemas row other than the current pactoVersion's says newest"},
		},
		"contract_index_current_newest_ok": {
			func(in *supportInputs) {
				swap(&in.ContractIndex, "`pacto-v2.6.schema.json` |", "`pacto-v2.6.schema.json` the newest |")
			},
			nil,
		},
		"newest_compat_missing_sentence": {
			func(in *supportInputs) {
				swap(&in.Install, " A contract with `pactoVersion: \"2.6\"` needs Pacto core 4.7.0 or later and\noperator 7.0.0 or later.", "")
			},
			nil,
		},
		"contract_index_row_unlinked": {
			func(in *supportInputs) {
				swap(&in.ContractIndex, "`pacto-v2.4.schema.json` | [window](../support-policy.md#contract-versions)", "`pacto-v2.4.schema.json` | window")
			},
			[]string{"contract-reference/index.md: the Schemas row for pactoVersion 2.4 has no link to ../support-policy.md#contract-versions"},
		},
		"heading_renamed": {
			func(in *supportInputs) { swap(&in.Policy, "## CRD versions", "## Custom resource versions") },
			[]string{"support-policy.md has no table under ## CRD versions"},
		},
		"empty_crd_list": {
			func(in *supportInputs) { in.CRDs = nil },
			[]string{"integrations/kubernetes/config/crd/bases has no CRD to compare with support-policy.md"},
		},
		"missing_docs": {
			func(in *supportInputs) { in.Security, in.Install = "", "" },
			[]string{
				"SECURITY.md has no table under ## Supported Versions",
				"SECURITY.md has no link to docs/support-policy.md",
				"support-policy.md has no table under ## Versions",
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := validInputs()
			tc.mutate(&in)
			if got := supportPolicyFindings(in); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("findings:\n  got  %q\n  want %q", got, tc.want)
			}
		})
	}
}

// droppedInCore5 drops 2.0 in a pending core 5.0.0 with its dated row kept.
func droppedInCore5(in *supportInputs) {
	in.Supported = in.Supported[1:]
	in.NextCore = relver{5, 0, 0}
	swap(&in.Policy, "| `\"2.0\"` | supported | core 4.x |", "| `\"2.0\"` | dropped in core 5.0 | core 4.x |")
}

func TestReaders(t *testing.T) {
	t.Run("CRD rows", func(t *testing.T) {
		dir := t.TempDir()
		crd := "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nspec:\n  group: pacto.trianalab.io\n" +
			"  names:\n    plural: pactos\n  versions:\n  - name: v1\n    served: true\n    storage: true\n" +
			"  - deprecated: true\n    deprecationWarning: >-\n      pacto.trianalab.io/" + oldVersion + " is deprecated; use v1\n      (removed in chart 8.0)\n" +
			"    name: " + oldVersion + "\n    served: true\n    storage: false\n" +
			"  - deprecated: true\n    name: v1beta1\n    served: false\n    storage: false\n"
		writeTree(t, dir, map[string]string{"pactos.yaml": crd, "README.md": "not a CRD"})
		rows, err := readCRDRows(dir)
		if err != nil {
			t.Fatal(err)
		}
		want := []crdRow{
			{Group: "pacto.trianalab.io", Name: "pactos", Version: "v1", Served: true, Storage: true},
			{Group: "pacto.trianalab.io", Name: "pactos", Version: oldVersion, Served: true, Deprecated: true, RemovedIn: "chart 8.0"},
			{Group: "pacto.trianalab.io", Name: "pactos", Version: "v1beta1", Deprecated: true},
		}
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("rows:\n  got  %+v\n  want %+v", rows, want)
		}
	})
	t.Run("empty CRD directory", func(t *testing.T) {
		if _, err := readCRDRows(t.TempDir()); err == nil {
			t.Error("an empty CRD directory read without error")
		}
	})
	t.Run("unparsable CRD", func(t *testing.T) {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"bad.yaml": "spec: [unclosed"})
		if _, err := readCRDRows(dir); err == nil {
			t.Error("an unparsable CRD read without error")
		}
	})
	t.Run("missing doc", func(t *testing.T) {
		text, findings := readDoc(t.TempDir(), "docs/support-policy.md")
		if text != "" || !reflect.DeepEqual(findings, []string{"docs/support-policy.md is missing"}) {
			t.Errorf("readDoc = %q, %q", text, findings)
		}
	})
	t.Run("unreadable doc", func(t *testing.T) {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"docs/support-policy.md/x": ""})
		if text, findings := readDoc(dir, "docs/support-policy.md"); text != "" || len(findings) != 1 {
			t.Errorf("readDoc on a directory = %q, %q", text, findings)
		}
	})
	t.Run("present doc", func(t *testing.T) {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"SECURITY.md": "x"})
		if text, findings := readDoc(dir, "SECURITY.md"); text != "x" || findings != nil {
			t.Errorf("readDoc = %q, %q", text, findings)
		}
	})
}

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNextVersionsFollowFixedGroups(t *testing.T) {
	config := readFile(t, repoRoot(t), ".changeset", "config.json")
	cases := map[string]struct {
		changesets map[string]string
		core, k8s  relver
	}{
		"sibling in the core group":   {map[string]string{"a.md": "---\n\"@pacto/cli\": minor\n---\nx\n"}, relver{1, 3, 0}, relver{6, 6, 0}},
		"operator major":              {map[string]string{"a.md": "---\n\"@pacto/operator-chart\": major\n---\n"}, relver{1, 2, 3}, relver{7, 0, 0}},
		"second major adds nothing":   {map[string]string{"a.md": "---\n\"@pacto/k8s-module\": major\n---\n", "b.md": "---\n'@pacto/operator-chart': major\n---\n"}, relver{1, 2, 3}, relver{7, 0, 0}},
		"strongest wins across files": {map[string]string{"a.md": "---\n\"@pacto/core\": patch\n---\n", "b.md": "---\n\"@pacto/dashboard-image\": minor\n---\n"}, relver{1, 3, 0}, relver{6, 6, 0}},
		"patch alone":                 {map[string]string{"a.md": "---\n\"@pacto/delivery-image\": patch\n---\n"}, relver{1, 2, 3}, relver{6, 6, 1}},
		"body text is not frontmatter": {map[string]string{"a.md": "---\n\"@pacto/k8s-module\": minor\n---\n\"@pacto/core\": major\n"},
			relver{1, 2, 3}, relver{6, 7, 0}},
		"no frontmatter":  {map[string]string{"a.md": "\"@pacto/core\": major\n"}, relver{1, 2, 3}, relver{6, 6, 0}},
		"nothing pending": {nil, relver{1, 2, 3}, relver{6, 6, 0}},
		"README.md is ignored": {map[string]string{"README.md": "---\n\"@pacto/core\": major\n---\n", "notes.txt": "---\n\"@pacto/core\": major\n---\n"},
			relver{1, 2, 3}, relver{6, 6, 0}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{
				".changeset/config.json":                config,
				"release/units/pacto-core/package.json": `{"version":"1.2.3"}`,
				"release/units/k8s-module/package.json": `{"version":"6.6.0"}`,
			}
			for f, body := range tc.changesets {
				files[".changeset/"+f] = body
			}
			writeTree(t, dir, files)
			core, k8s, err := nextVersions(dir)
			if err != nil {
				t.Fatal(err)
			}
			if core != tc.core || k8s != tc.k8s {
				t.Errorf("next = core %s, k8s %s; want core %s, k8s %s", core, k8s, tc.core, tc.k8s)
			}
		})
	}
}

func TestNextVersionsErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"missing core package": {".changeset/config.json": "{}", "release/units/k8s-module/package.json": `{"version":"6.6.0"}`},
		"missing k8s package":  {".changeset/config.json": "{}", "release/units/pacto-core/package.json": `{"version":"1.2.3"}`},
		"bad version": {".changeset/config.json": "{}", "release/units/pacto-core/package.json": `{"version":"one"}`,
			"release/units/k8s-module/package.json": `{"version":"6.6.0"}`},
		"bad package json": {".changeset/config.json": "{}", "release/units/pacto-core/package.json": `{`,
			"release/units/k8s-module/package.json": `{"version":"6.6.0"}`},
		"missing config": {"release/units/pacto-core/package.json": `{"version":"1.2.3"}`, "release/units/k8s-module/package.json": `{"version":"6.6.0"}`},
		"bad config": {".changeset/config.json": "{", "release/units/pacto-core/package.json": `{"version":"1.2.3"}`,
			"release/units/k8s-module/package.json": `{"version":"6.6.0"}`},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, files)
			if _, _, err := nextVersions(dir); err == nil {
				t.Error("nextVersions returned no error")
			}
		})
	}
}

// TestNextCoreMatchesVerifyStandalone: the Go reader and the release script
// compute the same next core version from the same inputs on the real repo.
func TestNextCoreMatchesVerifyStandalone(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not on PATH; CI always has it")
	}
	root := repoRoot(t)
	out, err := exec.Command("bash", filepath.Join(root, "release/scripts/verify-standalone.sh"), "--next").CombinedOutput()
	if err != nil {
		t.Fatalf("verify-standalone.sh --next: %v\n%s", err, out)
	}
	core, _, err := nextVersions(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); core.String() != got {
		t.Errorf("nextVersions core = %s, verify-standalone.sh --next = %s", core, got)
	}
}

// ---- the checker ----

// relver is a release version (named so it does not shadow the semver import
// in compose_native_test.go).
type relver struct{ Major, Minor, Patch int }

// parseSemver validates with semverRE and drops any prerelease suffix.
func parseSemver(s string) (relver, error) {
	if !semverRE.MatchString(s) {
		return relver{}, fmt.Errorf("%q is not a relver", s)
	}
	var v relver
	core, _, _ := strings.Cut(s, "-")
	_, err := fmt.Sscanf(core, "%d.%d.%d", &v.Major, &v.Minor, &v.Patch)
	return v, err
}

func (v relver) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

func (v relver) less(o relver) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Patch < o.Patch
}

// bump applies a changesets rank: 3 major, 2 minor, 1 patch, 0 none.
func (v relver) bump(rank int) relver {
	switch rank {
	case 3:
		return relver{v.Major + 1, 0, 0}
	case 2:
		return relver{v.Major, v.Minor + 1, 0}
	case 1:
		return relver{v.Major, v.Minor, v.Patch + 1}
	}
	return v
}

var (
	frontmatterRE = regexp.MustCompile(`^---\n([\s\S]*?)\n---`)
	bumpEntryRE   = regexp.MustCompile(`(?m)^\s*["']?([^"':]+)["']?\s*:\s*(major|minor|patch)\s*$`)
	bumpRank      = map[string]int{"patch": 1, "minor": 2, "major": 3}
)

// nextVersions is the Go twin of verify-standalone.sh --next, for the core and
// the k8s-module fixed groups: each group moves once, by its strongest entry.
func nextVersions(root string) (core, k8s relver, err error) {
	if core, err = unitVersion(root, "pacto-core"); err != nil {
		return
	}
	if k8s, err = unitVersion(root, "k8s-module"); err != nil {
		return
	}
	var cfg struct{ Fixed [][]string }
	b, err := os.ReadFile(filepath.Join(root, ".changeset", "config.json"))
	if err == nil {
		err = json.Unmarshal(b, &cfg)
	}
	if err != nil {
		return
	}
	pending := pendingBumps(root)
	return core.bump(groupBump("@pacto/core", cfg.Fixed, pending)), k8s.bump(groupBump("@pacto/k8s-module", cfg.Fixed, pending)), nil
}

func unitVersion(root, unit string) (relver, error) {
	b, err := os.ReadFile(filepath.Join(root, "release", "units", unit, "package.json"))
	if err != nil {
		return relver{}, err
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(b, &pkg); err != nil {
		return relver{}, fmt.Errorf("%s package.json: %w", unit, err)
	}
	return parseSemver(pkg.Version)
}

// pendingBumps maps each package named in a changeset frontmatter to its
// strongest rank. An unreadable .changeset directory means nothing pending.
func pendingBumps(root string) map[string]int {
	out := map[string]int{}
	files, _ := filepath.Glob(filepath.Join(root, ".changeset", "*.md"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if filepath.Base(f) == "README.md" || err != nil {
			continue
		}
		front := frontmatterRE.FindStringSubmatch(string(b))
		if front == nil {
			continue
		}
		for _, m := range bumpEntryRE.FindAllStringSubmatch(front[1], -1) {
			out[m[1]] = max(out[m[1]], bumpRank[m[2]])
		}
	}
	return out
}

func groupBump(pkg string, fixed [][]string, pending map[string]int) int {
	group := []string{pkg}
	for _, g := range fixed {
		if slices.Contains(g, pkg) {
			group = g
		}
	}
	rank := 0
	for _, p := range group {
		rank = max(rank, pending[p])
	}
	return rank
}

type crdRow struct {
	Group, Name, Version        string
	Served, Storage, Deprecated bool
	RemovedIn                   string
}

var removedInRE = regexp.MustCompile(`removed in chart (\d+)\.0`)

// readCRDRows returns one row per version of every generated CRD in dir.
func readCRDRows(dir string) ([]crdRow, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if len(files) == 0 {
		return nil, fmt.Errorf("no CRD in %s", dir)
	}
	var rows []crdRow
	for _, f := range files {
		var crd struct {
			Spec struct {
				Group    string
				Names    struct{ Plural string }
				Versions []struct {
					Name                        string
					DeprecationWarning          string `yaml:"deprecationWarning"`
					Served, Storage, Deprecated bool
				}
			}
		}
		b, err := os.ReadFile(f)
		if err == nil {
			err = yaml.Unmarshal(b, &crd)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		for _, v := range crd.Spec.Versions {
			r := crdRow{Group: crd.Spec.Group, Name: crd.Spec.Names.Plural, Version: v.Name, Served: v.Served, Storage: v.Storage, Deprecated: v.Deprecated}
			if m := removedInRE.FindStringSubmatch(v.DeprecationWarning); m != nil {
				r.RemovedIn = "chart " + m[1] + ".0"
			}
			rows = append(rows, r)
		}
	}
	return rows, nil
}

// readDoc returns the text of rel, or "" plus a finding when it cannot be read.
func readDoc(root, rel string) (string, []string) {
	b, err := os.ReadFile(filepath.Join(root, rel))
	if os.IsNotExist(err) {
		return "", []string{rel + " is missing"}
	}
	if err != nil {
		return "", []string{fmt.Sprintf("%s: %v", rel, err)}
	}
	return string(b), nil
}

type supportInputs struct {
	Policy, Security, ContractIndex, Install, Compat string
	Supported                                        []string
	CRDs                                             []crdRow
	NextCore, NextK8s, ManifestCore, ManifestK8s     relver
	ChartMajor, ManifestChartMajor                   int
	Now                                              time.Time
}

// section returns the text under "## heading" up to the next "## " heading.
func section(doc, heading string) (string, bool) {
	_, rest, ok := strings.Cut("\n"+doc, "\n## "+heading+"\n")
	if !ok {
		return "", false
	}
	if i := strings.Index(rest, "\n## "); i >= 0 {
		rest = rest[:i]
	}
	return rest, true
}

// mdTable returns the body rows (cells trimmed, backticks kept) of the first
// pipe table under "## heading", and false when the heading or table is absent.
func mdTable(doc, heading string) ([][]string, bool) {
	text, ok := section(doc, heading)
	if !ok {
		return nil, false
	}
	var rows [][]string
	seen := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			if seen {
				break
			}
			continue
		}
		seen = true
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		rows = append(rows, cells)
	}
	if len(rows) < 2 {
		return nil, seen
	}
	return rows[2:], true
}

func noTable(file, heading string) string {
	return fmt.Sprintf("%s has no table under ## %s", file, heading)
}

// supportPolicyFindings lists every statement that disagrees with the code or
// the next release, in a fixed order.
func supportPolicyFindings(in supportInputs) []string {
	var out []string
	for _, check := range []func(supportInputs) []string{
		checkReleaseLines, checkContractVersions, checkContractDrops, checkInstallMajors,
		checkCRDVersions, checkNewestCompat, checkContractIndex,
	} {
		out = append(out, check(in)...)
	}
	return out
}

var (
	pactoVersionCellRE = regexp.MustCompile("^`\"(2\\.\\d+)\"`$")
	coreLineRE         = regexp.MustCompile(`core (\d+)\.x`)
	lineMajorRE        = regexp.MustCompile(`v?\d+\.x`)
	droppedRE          = regexp.MustCompile(`dropped in core (\d+)\.0`)
	untilRE            = regexp.MustCompile(`at least until (\d{4}-\d{2}-\d{2})`)
)

// contractRows maps each 2.x row of the policy's Contract versions table by
// version, and returns the non-dropped versions in table order.
func contractRows(policy string) (map[string][]string, []string, bool) {
	rows, ok := mdTable(policy, "Contract versions")
	byVersion := map[string][]string{}
	var listed []string
	for _, r := range rows {
		m := pactoVersionCellRE.FindStringSubmatch(r[0])
		if m == nil || len(r) < 3 {
			continue
		}
		byVersion[m[1]] = r
		if !strings.Contains(r[1], "dropped") {
			listed = append(listed, m[1])
		}
	}
	return byVersion, listed, ok
}

// versionSpan writes a contiguous 2.x list as "first-last", any other list in full.
func versionSpan(vs []string) string {
	if len(vs) == 0 {
		return "none"
	}
	var first int
	_, _ = fmt.Sscanf(vs[0], "2.%d", &first)
	for i, v := range vs {
		if v != fmt.Sprintf("2.%d", first+i) {
			return strings.Join(vs, ", ")
		}
	}
	if len(vs) == 1 {
		return vs[0]
	}
	return vs[0] + "-" + vs[len(vs)-1]
}

func checkContractVersions(in supportInputs) []string {
	byVersion, listed, ok := contractRows(in.Policy)
	if !ok {
		return []string{noTable("support-policy.md", "Contract versions")}
	}
	if !slices.Equal(listed, in.Supported) {
		return []string{fmt.Sprintf("support-policy.md lists pactoVersion %s but contract.SupportedVersions has %s", versionSpan(listed), versionSpan(in.Supported))}
	}
	var out []string
	current := in.Supported[len(in.Supported)-1]
	if status := byVersion[current][1]; status != "current" {
		out = append(out, fmt.Sprintf("support-policy.md: pactoVersion %s is current but its row says %s", current, status))
	}
	want := fmt.Sprintf("core %d.x", in.NextCore.Major)
	var wrong []string
	named := ""
	for _, v := range in.Supported[:len(in.Supported)-1] {
		if cell := byVersion[v][2]; !strings.Contains(cell, want) {
			if wrong = append(wrong, v); len(wrong) == 1 {
				named = coreLineRE.FindString(cell)
			}
		}
	}
	if wrong != nil {
		out = append(out, majorFinding("support-policy.md: pactoVersion rows "+strings.Join(wrong, ", ")+" name", named, "core", in.NextCore))
	}
	return append(out, check1xRow(in.Policy)...)
}

func check1xRow(policy string) []string {
	rows, _ := mdTable(policy, "Contract versions")
	for _, r := range rows {
		if strings.Contains(r[0], "1.x") && len(r) > 1 && strings.Contains(r[1], "manual") {
			return nil
		}
	}
	return []string{"support-policy.md has no 1.x row that says the migration is manual"}
}

// checkContractDrops: a released pactoVersion leaves SupportedVersions only in
// a pending core major its row names, after the date the row commits to.
func checkContractDrops(in supportInputs) []string {
	byVersion, _, _ := contractRows(in.Policy)
	var out []string
	for _, v := range in.Supported {
		if !slices.Contains(releasedPactoVersions, v) {
			out = append(out, fmt.Sprintf("pactoVersion %s is supported but missing from releasedPactoVersions", v))
		}
	}
	for _, v := range releasedPactoVersions {
		if slices.Contains(in.Supported, v) {
			continue
		}
		row := strings.Join(byVersion[v], " | ")
		m := droppedRE.FindStringSubmatch(row)
		if m == nil {
			out = append(out, fmt.Sprintf("support-policy.md: pactoVersion %s left contract.SupportedVersions but its row does not say dropped in core N.0", v))
			continue
		}
		// A drop is valid while its core major is pending, and stays valid once
		// that major has shipped (its row keeps saying dropped in core N.0).
		// ponytail: a shipped major is read from the manifest, not git history,
		// so a row that falsely names an already-shipped major is caught only by
		// its date; read the tag's SupportedVersions if that ever matters.
		n, _ := strconv.Atoi(m[1])
		pending := in.NextCore.Major > in.ManifestCore.Major && n == in.NextCore.Major
		if !pending && n > in.ManifestCore.Major {
			out = append(out, fmt.Sprintf("support-policy.md: pactoVersion %s is dropped in core %s.0 but the next release is core %s: drop it only in a core major", v, m[1], in.NextCore))
			continue
		}
		d := untilRE.FindStringSubmatch(row)
		if d == nil {
			out = append(out, fmt.Sprintf("support-policy.md: pactoVersion %s is dropped but its row commits to no date", v))
		} else if until, err := time.Parse(time.DateOnly, d[1]); err != nil || !until.Before(in.Now) {
			out = append(out, fmt.Sprintf("support-policy.md: pactoVersion %s is dropped before %s, the date its row commits to", v, d[1]))
		}
	}
	return out
}

// majorFinding says that subject names the major named (or none) while the
// next release is label next.
func majorFinding(subject, named, label string, next relver) string {
	if named == "" {
		return fmt.Sprintf("%s no %s major; the next release is %s %s", subject, label, label, next)
	}
	return fmt.Sprintf("%s %s but the next release is %s %s", subject, named, label, next)
}

// lineFinding compares the "<n>.x" a table row names with the next release;
// where names the table and verb agrees with it ("names" or "name").
func lineFinding(rows [][]string, keyword, prefix, label string, next relver, where, verb string) []string {
	for _, r := range rows {
		if strings.Contains(strings.ToLower(strings.Join(r, " ")), keyword) {
			named := lineMajorRE.FindString(strings.Join(r[1:], " ") + " " + r[0])
			if named == fmt.Sprintf("%s%d.x", prefix, next.Major) {
				return nil
			}
			return []string{majorFinding(where+" "+verb+" "+label, named, label, next)}
		}
	}
	return []string{fmt.Sprintf("%s has no %s row; the next release is %s %s", where, label, label, next)}
}

func checkReleaseLines(in supportInputs) []string {
	var out []string
	if rows, ok := mdTable(in.Security, "Supported Versions"); ok {
		out = append(out, lineFinding(rows, "core", "v", "core", in.NextCore, "SECURITY.md", "names")...)
		out = append(out, lineFinding(rows, "operator", "", "operator", in.NextK8s, "SECURITY.md", "names")...)
	} else {
		out = append(out, noTable("SECURITY.md", "Supported Versions"))
	}
	if rows, ok := mdTable(in.Policy, "Release lines"); ok {
		out = append(out, lineFinding(rows, "core", "v", "core", in.NextCore, "support-policy.md: Release lines", "name")...)
		out = append(out, lineFinding(rows, "operator", "", "operator", in.NextK8s, "support-policy.md: Release lines", "name")...)
	} else {
		out = append(out, noTable("support-policy.md", "Release lines"))
	}
	if !regexp.MustCompile(`\]\([^)]*docs/support-policy\.md[^)]*\)`).MatchString(in.Security) {
		out = append(out, "SECURITY.md has no link to docs/support-policy.md")
	}
	if in.ChartMajor != in.ManifestChartMajor {
		out = append(out, fmt.Sprintf("Chart.yaml is at chart major %d but the manifest operator-chart is at %d", in.ChartMajor, in.ManifestChartMajor))
	}
	return out
}

func checkInstallMajors(in supportInputs) []string {
	rows, ok := mdTable(in.Install, "Versions")
	if !ok {
		return []string{noTable("support-policy.md", "Versions")}
	}
	var out []string
	for _, line := range []struct {
		cell, label string
		next        relver
	}{{"Pacto core", "core", in.NextCore}, {"Kubernetes integration", "operator", in.NextK8s}} {
		i := slices.IndexFunc(rows, func(r []string) bool { return r[0] == line.cell })
		if i < 0 {
			out = append(out, fmt.Sprintf("support-policy.md: Versions has no %s row; the next release is %s %s", line.cell, line.label, line.next))
			continue
		}
		named := regexp.MustCompile(`\d+\.x`).FindString(rows[i][len(rows[i])-1])
		if named != fmt.Sprintf("%d.x", line.next.Major) {
			out = append(out, majorFinding("support-policy.md: Versions names "+line.cell, named, line.label, line.next))
		}
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// crdKey is one CRD versions row: the group (or a CRD name listed on its own
// row) plus the version and its flags.
func crdKey(key, version, served, storage, deprecated string) string {
	return fmt.Sprintf("%s %s (served %s, storage %s, deprecated %s)", key, version, served, storage, deprecated)
}

// crdExpected groups the generated CRD versions by spec.group. A CRD whose
// versions differ from its group's majority must have rows of its own, keyed
// by its name; it maps each expected row to its CRD's removal chart.
func crdExpected(crds []crdRow, ownRows map[string]bool) ([]string, map[string]string, []string) {
	var names []string
	byName, sigs := map[string][]crdRow{}, map[string]string{}
	for _, r := range crds {
		n := r.Name + "." + r.Group
		if byName[n] == nil {
			names = append(names, n)
		}
		byName[n] = append(byName[n], r)
		sigs[n] += crdKey("", r.Version, yesNo(r.Served), yesNo(r.Storage), yesNo(r.Deprecated))
	}
	majority := crdMajority(names, byName, sigs)
	var want, findings []string
	removedIn, emitted := map[string]string{}, map[string]bool{}
	for _, n := range names {
		key := byName[n][0].Group
		if sigs[n] != majority[key] {
			if !ownRows[n] {
				findings = append(findings, n+" differs from its group: list it on its own row")
				continue
			}
			key = n
		}
		for _, r := range byName[n] {
			k := crdKey(key, r.Version, yesNo(r.Served), yesNo(r.Storage), yesNo(r.Deprecated))
			if !emitted[k] {
				emitted[k] = true
				want = append(want, k)
				removedIn[k] = r.RemovedIn
			}
		}
	}
	return want, removedIn, findings
}

// crdMajority returns, per group, the version signature most of its CRDs
// share; a tie goes to the CRD listed first.
func crdMajority(names []string, byName map[string][]crdRow, sigs map[string]string) map[string]string {
	majority, count := map[string]string{}, map[string]int{}
	for _, n := range names {
		g := byName[n][0].Group
		if count[g+sigs[n]]++; count[g+sigs[n]] > count[g+majority[g]] {
			majority[g] = sigs[n]
		}
	}
	return majority
}

func checkCRDVersions(in supportInputs) []string {
	out := crdWindow(in)
	rows, ok := mdTable(in.Policy, "CRD versions")
	if !ok {
		return append([]string{noTable("support-policy.md", "CRD versions")}, out...)
	}
	if len(in.CRDs) == 0 {
		return append([]string{"integrations/kubernetes/config/crd/bases has no CRD to compare with support-policy.md"}, out...)
	}
	ownRows, got := map[string]bool{}, map[string][]string{}
	var order []string
	var malformed []string
	for _, r := range rows {
		cells := append(r, make([]string, 6)...)
		if len(r) != 6 {
			malformed = append(malformed, fmt.Sprintf("support-policy.md: CRD versions row %q has %d cells, want 6", strings.Join(r, " | "), len(r)))
		}
		k := crdKey(strings.Trim(cells[0], "`"), strings.Trim(cells[1], "`"), cells[2], cells[3], cells[4])
		ownRows[strings.Trim(cells[0], "`")] = true
		got[k], order = cells, append(order, k)
	}
	want, removedIn, findings := crdExpected(in.CRDs, ownRows)
	for _, k := range want {
		if got[k] == nil {
			findings = append(findings, "support-policy.md: CRD versions has no row for "+k)
		}
	}
	for _, k := range order {
		if _, known := removedIn[k]; !known {
			findings = append(findings, "support-policy.md: CRD versions row "+k+" matches no generated CRD")
		} else if got[k][4] == "yes" {
			findings = append(findings, crdRemoval(got[k], removedIn[k], in.NextK8s)...)
		}
	}
	return append(append(malformed, findings...), out...)
}

// crdRemoval: a deprecated row names the chart its deprecationWarning names,
// that chart is crdRemovalChartMajor, and it comes after the next chart major.
func crdRemoval(cells []string, removedIn string, next relver) []string {
	label := strings.Trim(cells[0], "`") + " " + strings.Trim(cells[1], "`")
	if cells[5] != removedIn {
		return []string{fmt.Sprintf("support-policy.md: %s is removed in %s but its deprecationWarning says %s", label, cells[5], cmp.Or(removedIn, "nothing"))}
	}
	var n int
	_, _ = fmt.Sscanf(removedIn, "chart %d.0", &n)
	if n != crdRemovalChartMajor {
		return []string{fmt.Sprintf("support-policy.md: %s: the deprecationWarning removes it in %s but crdRemovalChartMajor is %d", label, removedIn, crdRemovalChartMajor)}
	}
	if n <= next.Major {
		return []string{fmt.Sprintf("support-policy.md: %s is removed in %s, and the next release is chart %s: remove it first or move its removal to chart %d.0", label, removedIn, next, next.Major+1)}
	}
	return nil
}

// crdWindow holds the "2 chart minors" half of the CRD window independently of
// the CRD rows, so it also holds in the change that removes them.
func crdWindow(in supportInputs) []string {
	floor := relver{crdRemovalChartMajor - 1, 2, 0}
	if in.NextK8s.Major >= crdRemovalChartMajor && in.ManifestK8s.less(floor) {
		return []string{fmt.Sprintf("chart %s is pending but the manifest has chart %s: the CRD window needs chart %s released first", in.NextK8s, in.ManifestK8s, floor)}
	}
	return nil
}

var compatRE = regexp.MustCompile("`pactoVersion: \"2\\.(\\d+)\"` needs? Pacto core (\\S+) or later and operator (\\S+) or later")

// checkNewestCompat: the newest pactoVersion sentence that names an unreleased
// core names exactly the next core and operator releases.
func checkNewestCompat(in supportInputs) []string {
	install, _ := section(in.Install, "Versions")
	var out []string
	for _, doc := range []struct{ file, text string }{{"support-policy.md", install}, {"_compatibility.md", in.Compat}} {
		ms := compatRE.FindAllStringSubmatch(strings.Join(strings.Fields(doc.text), " "), -1)
		minor := func(m []string) int { n, _ := strconv.Atoi(m[1]); return n }
		slices.SortStableFunc(ms, func(a, b []string) int { return minor(a) - minor(b) })
		out = append(out, checkCompatRises(doc.file, ms)...)
		if len(ms) == 0 {
			continue
		}
		newest := ms[len(ms)-1]
		core, err := parseSemver(newest[2])
		if err != nil || !in.ManifestCore.less(core) {
			continue
		}
		if newest[2] != in.NextCore.String() {
			out = append(out, fmt.Sprintf("%s: pactoVersion 2.%s needs core %s but the next release is core %s", doc.file, newest[1], newest[2], in.NextCore))
		}
		if newest[3] != in.NextK8s.String() {
			out = append(out, fmt.Sprintf("%s: pactoVersion 2.%s needs operator %s but the next release is operator %s", doc.file, newest[1], newest[3], in.NextK8s))
		}
	}
	return out
}

// checkCompatRises: each newer pactoVersion sentence names a core and an
// operator later than the sentence before it, so a released sentence cannot
// name a release that rejects its version.
func checkCompatRises(file string, ms [][]string) []string {
	var out []string
	for i := 1; i < len(ms); i++ {
		for _, k := range []struct {
			idx   int
			label string
		}{{2, "core"}, {3, "operator"}} {
			prev, err1 := parseSemver(ms[i-1][k.idx])
			cur, err2 := parseSemver(ms[i][k.idx])
			if err1 == nil && err2 == nil && !prev.less(cur) {
				out = append(out, fmt.Sprintf("%s: pactoVersion 2.%s needs %s %s, not later than 2.%s's %s", file, ms[i][1], k.label, ms[i][k.idx], ms[i-1][1], ms[i-1][k.idx]))
			}
		}
	}
	return out
}

func checkContractIndex(in supportInputs) []string {
	rows, ok := mdTable(in.ContractIndex, "Schemas")
	if !ok {
		return []string{noTable("contract-reference/index.md", "Schemas")}
	}
	var out []string
	for _, v := range in.Supported {
		i := slices.IndexFunc(rows, func(r []string) bool { return strings.Contains(strings.Join(r, "|"), "pacto-v"+v+".schema.json") })
		switch {
		case i < 0:
			out = append(out, "contract-reference/index.md has no Schemas row for pactoVersion "+v)
		case !strings.Contains(strings.Join(rows[i], "|"), "](../support-policy.md#contract-versions)"):
			out = append(out, "contract-reference/index.md: the Schemas row for pactoVersion "+v+" has no link to ../support-policy.md#contract-versions")
		}
	}
	for _, r := range rows {
		row := strings.Join(r, "|")
		if strings.Contains(row, "newest") && (len(in.Supported) == 0 || !strings.Contains(row, "pacto-v"+in.Supported[len(in.Supported)-1]+".schema.json")) {
			out = append(out, "contract-reference/index.md: a Schemas row other than the current pactoVersion's says newest")
		}
	}
	return out
}
