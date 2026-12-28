package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// signedPolicyStep signs one delivery policy statement as a security owner
// signs it with a role: policy key, and pushes it as the one layer of Ref
// (host/repository:tag, plain HTTP): the publisher policy at the tag the
// chart's delivery.publishers.policy names, or the placement policy at the
// tag placement beside it. The statement is of PredicateType, its predicate
// the YAML object Predicate with at set to now, signed with the Ed25519 key
// Key (PKCS#8 PEM) as the recorder signs. Saves the pushed digest.
//
//	signedPolicy: {ref: "${LREG}/acme/delivery-policy:placement", key: "${KEYS}/policy.key",
//	  predicateType: delivery.pacto.trianalab.io/placement/v1, predicate: "{rules: [...]}"}
type signedPolicyStep struct {
	Ref           string `yaml:"ref"`
	Key           string `yaml:"key"`
	PredicateType string `yaml:"predicateType"`
	Predicate     string `yaml:"predicate"`
}

func init() { register("signedPolicy", func() Typed { return &signedPolicyStep{} }) }

func (p *signedPolicyStep) Validate() []error {
	errs := need("signedPolicy", [2]string{"ref", p.Ref}, [2]string{"key", p.Key}, [2]string{"predicateType", p.PredicateType}, [2]string{"predicate", p.Predicate})
	if literal(p.Ref) && !strings.Contains(p.Ref[strings.LastIndex(p.Ref, "/")+1:], ":") {
		errs = append(errs, fmt.Errorf("signedPolicy ref %q names a tag", p.Ref))
	}
	return errs
}

// policyBundle is the signed bundle of the statement of predicateType
// whose predicate is the YAML object predicate with at set.
func policyBundle(key, predicateType, predicate, at string) ([]byte, error) {
	var pred map[string]any
	if err := yaml.Unmarshal([]byte(predicate), &pred); err != nil || pred == nil {
		return nil, fmt.Errorf("signedPolicy predicate is a YAML object: %v", err)
	}
	pred["at"] = at
	payload, err := json.Marshal(map[string]any{"_type": "https://in-toto.io/Statement/v1", "subject": []any{}, "predicateType": predicateType, "predicate": pred})
	if err != nil {
		return nil, err
	}
	doc, err := signedBundle(key, payload)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(doc) // strings and lists of strings always marshal
	return b, nil
}

func (p *signedPolicyStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{p.Ref, p.Key, p.PredicateType, p.Predicate})
	if err != nil {
		return err
	}
	b, err := policyBundle(f[1], f[2], f[3], r.now().UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("policy-%d.json", r.now().UnixNano()))
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	defer func() { _ = os.Remove(path) }()
	res := r.exec(ctx, s, "", "", "oras", "push", "--plain-http", "--disable-path-validation", "--format", "go-template={{.digest}}",
		f[0], path+":application/vnd.dev.sigstore.bundle.v0.3+json")
	if !res.ok() || !strings.HasPrefix(strings.TrimSpace(res.Stdout), "sha256:") {
		return fail("oras pushes the signed %s policy to %s", res.combined(), f[2], f[0])
	}
	r.printf("  the signed %s policy is %s@%s\n", f[2], f[0], strings.TrimSpace(res.Stdout))
	return r.save(s, a.Save, res)
}
