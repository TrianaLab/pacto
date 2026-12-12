package contract

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"
)

// BindingsFile is the bundle file that says where a service's running
// pieces are on a Kubernetes platform: its Service, its workload, the port
// each interface is served on and the ConfigMap or Secret each
// configuration is read from. The promoter writes the Pacto resource of each
// environment a service with no deploy artifact runs in from it, so a
// service published only through its block is checked too. It lives beside
// pacto.yaml and changes through the service block (pacto_edit
// set_bindings), never in the contract: the contract stays platform-free.
const BindingsFile = "bindings.yaml"

// Bindings is BindingsFile: the target of a Pacto resource, field for field.
type Bindings struct {
	// Service is the Kubernetes Service the interfaces are served through;
	// empty is the service's name.
	Service        string                 `yaml:"service,omitempty" json:"service,omitempty"`
	Workload       *WorkloadBinding       `yaml:"workload,omitempty" json:"workload,omitempty"`
	Interfaces     []InterfaceBinding     `yaml:"interfaces,omitempty" json:"interfaces,omitempty"`
	Configurations []ConfigurationBinding `yaml:"configurations,omitempty" json:"configurations,omitempty"`
}

// WorkloadBinding names the workload; an empty kind is a Deployment.
type WorkloadBinding struct {
	Name string `yaml:"name" json:"name"`
	Kind string `yaml:"kind,omitempty" json:"kind,omitempty"`
}

// InterfaceBinding is the Service port, a number or a port name, an
// interface is served on.
type InterfaceBinding struct {
	Interface   string `yaml:"interface" json:"interface"`
	ServicePort string `yaml:"servicePort" json:"servicePort"`
}

// ConfigurationBinding is the ConfigMap or Secret a configuration is read
// from, the key that holds it and its format (yaml or json).
type ConfigurationBinding struct {
	Configuration string `yaml:"configuration" json:"configuration"`
	Kind          string `yaml:"kind" json:"kind"`
	Name          string `yaml:"name" json:"name"`
	Key           string `yaml:"key,omitempty" json:"key,omitempty"`
	Format        string `yaml:"format,omitempty" json:"format,omitempty"`
}

// workloadKinds are the workload kinds a Pacto resource reads.
var workloadKinds = []string{"Deployment", "StatefulSet", "ReplicaSet", "Job", "CronJob"}

// ReadBindings reads BindingsFile from fsys: nil when the bundle has none.
func ReadBindings(fsys fs.FS) (*Bindings, error) {
	raw, err := fs.ReadFile(fsys, BindingsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b Bindings
	if err := yaml.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("%s: %w", BindingsFile, err)
	}
	return &b, nil
}

// Check says what in b does not fit c: an interface or configuration c does
// not declare, a binding named twice, an empty port or name, a kind other
// than ConfigMap or Secret, a format other than yaml or json, a workload kind
// a Pacto resource does not read.
func (b Bindings) Check(c *Contract) error {
	if w := b.Workload; w != nil && (w.Name == "" || w.Kind != "" && !slices.Contains(workloadKinds, w.Kind)) {
		return fmt.Errorf("workload: name %q kind %q: a name, and a kind among %v", w.Name, w.Kind, workloadKinds)
	}
	if err := b.checkInterfaces(c); err != nil {
		return err
	}
	return b.checkConfigurations(c)
}

// checkInterfaces is Check of the interface bindings.
func (b Bindings) checkInterfaces(c *Contract) error {
	seen := map[string]bool{}
	for _, i := range b.Interfaces {
		switch {
		case !slices.ContainsFunc(c.Interfaces, func(d Interface) bool { return d.Name == i.Interface }):
			return fmt.Errorf("interfaces: the contract declares no interface %q", i.Interface)
		case seen[i.Interface]:
			return fmt.Errorf("interfaces: %q is bound twice", i.Interface)
		case i.ServicePort == "":
			return fmt.Errorf("interfaces: %q has no servicePort", i.Interface)
		}
		if n, err := strconv.Atoi(i.ServicePort); err == nil && (n < 1 || n > 65535) {
			return fmt.Errorf("interfaces: servicePort %d of %q is not a port", n, i.Interface)
		}
		seen[i.Interface] = true
	}
	return nil
}

// checkConfigurations is Check of the configuration bindings.
func (b Bindings) checkConfigurations(c *Contract) error {
	seen := map[string]bool{}
	for _, cb := range b.Configurations {
		switch {
		case !slices.ContainsFunc(c.Configurations, func(d Configuration) bool { return d.Name == cb.Configuration }):
			return fmt.Errorf("configurations: the contract declares no configuration %q", cb.Configuration)
		case seen[cb.Configuration]:
			return fmt.Errorf("configurations: %q is bound twice", cb.Configuration)
		case cb.Kind != "ConfigMap" && cb.Kind != "Secret":
			return fmt.Errorf("configurations: %q has kind %q, not ConfigMap or Secret", cb.Configuration, cb.Kind)
		case cb.Name == "":
			return fmt.Errorf("configurations: %q names no %s", cb.Configuration, cb.Kind)
		case cb.Format != "" && cb.Format != "yaml" && cb.Format != "json":
			return fmt.Errorf("configurations: %q has format %q, not yaml or json", cb.Configuration, cb.Format)
		}
		seen[cb.Configuration] = true
	}
	return nil
}
