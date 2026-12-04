package architecture

import (
	"bytes"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// installGroups are the Crossplane groups whose writes install a producer.
var installGroups = []string{"pkg.crossplane.io", "apiextensions.crossplane.io", "*"}

// configResources are Crossplane kinds that hold data and install nothing:
// the operator writes the member baseline EnvironmentConfig.
var configResources = []string{"environmentconfigs"}

// installerRole is the one Pacto role that may write them (KB-S5-2).
const installerRole = "pacto-operator-producer-installer"

type rbacRole struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Rules []struct {
		APIGroups []string `yaml:"apiGroups"`
		Resources []string `yaml:"resources"`
		Verbs     []string `yaml:"verbs"`
	} `yaml:"rules"`
}

// TestCoreHoldsNoInstallRBAC renders the chart under every profile and
// fails on any Pacto ClusterRole or Role but the producer installer's that
// may write a Crossplane package or composition. The roles the upstream
// Crossplane install renders (platform.crossplane.install) are Crossplane's own.
func TestCoreHoldsNoInstallRBAC(t *testing.T) {
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm not on PATH") // CI's chart legs install Helm
	}
	base := []string{"template", "pacto-operator", "../../integrations/kubernetes/charts/pacto-operator", "-n", "pacto-system",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy", "--set", "registry=ghcr.io/acme",
		"--set", "delivery.recorder.signing.kms=awskms:///alias/recorder"}
	sawInstaller := false
	for name, extra := range map[string][]string{
		"default":                     nil,
		"platform":                    {"--set", "profile=platform"},
		"platform with crossplane":    {"--set", "profile=platform", "--set", "platform.crossplane.install=true"},
		"platform at scope namespace": {"--set", "profile=platform", "--set", "scope=namespace", "--set", "controller.watchNamespaces={payments}"},
	} {
		out, err := exec.Command(helm, append(slices.Clone(base), extra...)...).Output()
		if err != nil {
			t.Fatalf("%s: helm template: %v", name, err)
		}
		dec := yaml.NewDecoder(bytes.NewReader(out))
		for {
			var r rbacRole
			if err := dec.Decode(&r); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if (r.Kind != "ClusterRole" && r.Kind != "Role") || strings.HasPrefix(r.Metadata.Name, "crossplane") {
				continue
			}
			for _, rule := range r.Rules {
				if !slices.ContainsFunc(rule.APIGroups, func(g string) bool { return slices.Contains(installGroups, g) }) ||
					!slices.ContainsFunc(rule.Verbs, func(v string) bool { return v != "get" && v != "list" && v != "watch" }) ||
					len(rule.Resources) > 0 && !slices.ContainsFunc(rule.Resources, func(r string) bool { return !slices.Contains(configResources, r) }) {
					continue
				}
				if r.Metadata.Name == installerRole && r.Kind == "ClusterRole" {
					sawInstaller = true
					continue
				}
				t.Errorf("%s: %s %s may %v %v of %v: only the producer installer installs", name, r.Kind, r.Metadata.Name, rule.Verbs, rule.Resources, rule.APIGroups)
			}
		}
	}
	if !sawInstaller {
		t.Error("no profile rendered the producer installer's ClusterRole")
	}
}
