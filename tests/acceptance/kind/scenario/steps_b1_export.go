package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// exportSecretsStep reads the Secret values a `pacto export helm` chart
// leaves out (each subchart's values.secrets: {NS/NAME: [KEY, ...]}) from
// the cluster, writes them to supplied as the values file a reinstall
// passes, and claims no rendered file of the chart holds any of them (a
// value of 8 bytes or more, base64 or plain, that is no public material).
//
//	exportSecrets: {chart: ${WORK}/first, supplied: ${WORK}/supplied.yaml}
type exportSecretsStep struct {
	Chart    string `yaml:"chart"`
	Supplied string `yaml:"supplied"`
}

func init() { register("exportSecrets", func() Typed { return &exportSecretsStep{} }) }

func (e *exportSecretsStep) Validate() []error {
	if e.Chart == "" || e.Supplied == "" {
		return []error{errors.New("exportSecrets needs chart and supplied")}
	}
	return nil
}

func (e *exportSecretsStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{e.Chart, e.Supplied})
	if err != nil {
		return err
	}
	chart, supplied := f[0], f[1]
	raw, err := os.ReadFile(filepath.Join(chart, "values.yaml"))
	if err != nil {
		return err
	}
	var values map[string]exportedSub
	if err := yaml.Unmarshal(raw, &values); err != nil {
		return fail("the exported values.yaml reads as subcharts with secrets", err.Error())
	}
	out, secrets, err := e.read(ctx, r, s, a, values)
	if err != nil {
		return err
	}
	b, _ := yaml.Marshal(out)
	if err := os.WriteFile(supplied, b, 0o600); err != nil {
		return err
	}
	leaked, err := filesHolding(chart, secrets)
	if err != nil {
		return err
	}
	if len(leaked) > 0 {
		return fail("no Secret value is in any rendered file of the exported chart", "a Secret value is in "+strings.Join(leaked, ", "))
	}
	r.printf("  PASS: no Secret value is in any rendered file (%s checked)\n", words.Count(len(secrets), "value", "values"))
	return nil
}

// exportedSub is what an exported subchart's values say of its Secrets.
type exportedSub struct {
	Secrets map[string]secretKeys `yaml:"secrets"`
}

// secretKeys are one Secret's key names: the chart writes a map of key to an
// empty value (chartexport), a list reads the same.
type secretKeys []string

func (k *secretKeys) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.SequenceNode {
		return n.Decode((*[]string)(k))
	}
	var m map[string]any
	if err := n.Decode(&m); err != nil {
		return err
	}
	*k = sortedKeys(m)
	return nil
}

// read reads every Secret value the subcharts name: the supplied values
// (subchart -> secrets -> NS/NAME -> key -> plain value) and the values to
// look for (8 bytes or more, base64 and plain).
func (e *exportSecretsStep) read(ctx context.Context, r *Runner, s *scope, a Action, values map[string]exportedSub) (map[string]map[string]map[string]map[string]string, []string, error) {
	out := map[string]map[string]map[string]map[string]string{}
	var secrets []string
	for _, sub := range sortedKeys(values) {
		for _, ref := range sortedKeys(values[sub].Secrets) {
			ns, name, _ := strings.Cut(ref, "/")
			res := r.kubectl(ctx, s, a.Cluster, "", "-n", ns, "get", "secret", name, "-o", "json")
			var sec struct {
				Data map[string]string `json:"data"`
			}
			if !res.ok() || json.Unmarshal([]byte(res.Stdout), &sec) != nil {
				return nil, nil, fail("the Secret %s the export names is readable", res.combined(), ref)
			}
			if out[sub] == nil {
				out[sub] = map[string]map[string]map[string]string{"secrets": {}}
			}
			out[sub]["secrets"][ref] = map[string]string{}
			for _, k := range values[sub].Secrets[ref] {
				plain, _ := base64.StdEncoding.DecodeString(sec.Data[k])
				out[sub]["secrets"][ref][k] = string(plain)
				for _, v := range []string{sec.Data[k], string(plain)} {
					if len(v) >= 8 && !publicKey(k) {
						secrets = append(secrets, v)
					}
				}
			}
		}
	}
	return out, secrets, nil
}

// publicKey says the Secret key k holds public material a rendered file may
// carry: a CA or serving certificate (a webhook's caBundle) or a public key
// (the installation's snapshotKey).
// ponytail: by key name; read the value's PEM type if a Secret names a
// private key public.
func publicKey(k string) bool {
	return k == "ca.crt" || k == "tls.crt" || strings.HasPrefix(k, "public.") || strings.HasSuffix(k, ".pub")
}

// filesHolding are the files under dir that hold any of values.
func filesHolding(dir string, values []string) ([]string, error) {
	var hits []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, v := range values {
			if bytes.Contains(b, []byte(v)) {
				hits = append(hits, p)
				break
			}
		}
		return nil
	})
	sort.Strings(hits)
	return hits, err
}
