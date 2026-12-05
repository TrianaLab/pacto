package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// producerRegistry holds one producer, provider-aws, used by no offering.
type producerRegistry struct{ fakeRegistry }

const policyProducer = `kind: Producer
name: provider-aws
version: 1.14.0
spec:
  type: provider
  package: xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a000000000000000000000000000000000000000000000000000000000000
  install:
    - member: eu-prod
  identity:
    - member: eu-prod
      cloud: aws
      source: IRSA
      principal: arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod
`

func (producerRegistry) Resolve(_ context.Context, r block.Ref) (block.Block, error) {
	if r.Repo != "r/acme/platform/producers/provider-aws" || r.Digest != "sha256:p" {
		return block.Block{}, errors.New("not found")
	}
	return block.Block{Ref: r, Kind: block.KindProducer, Name: "provider-aws", Files: map[string][]byte{producer.File: []byte(policyProducer)}}, nil
}

func (producerRegistry) Head(context.Context, string) (string, error) { return "sha256:p", nil }

func (producerRegistry) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{}, nil
}

func policyDeps() deps {
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel { return block.NewKernel(block.Options{Registry: producerRegistry{}}) }
	return d
}

func TestBlockTestAttachedPolicy(t *testing.T) {
	run := func(args ...string) (string, error) {
		out, _, err := runRoot(t, policyDeps(), nil, append([]string{"block", "test"}, args...)...)
		return out, err
	}
	extra := writeFile(t, "attached.json", `{"Statement":[{"Effect":"Allow","Action":["iam:PassRole"]}]}`)
	out, err := run("producer/provider-aws", "--registry", "r/acme", "--cluster", "eu-prod", "--attached-policy", extra)
	if !isCode(err, refusal.ProducerResourceNotAllowed) || !strings.Contains(out, "cloud policy") || !strings.Contains(out, "iam:PassRole") {
		t.Fatalf("an extra action fails the check: %v %q", err, out)
	}
	exact := writeFile(t, "exact.json", `{}`)
	if out, err = run("oci://r/acme/platform/producers/provider-aws:1.14.0@sha256:p", "--cluster", "eu-prod", "--attached-policy", exact, "-o", "json"); err != nil ||
		!strings.Contains(out, `"Verdict": "passed"`) {
		t.Fatalf("%v %s", err, out)
	}
	for _, args := range [][]string{
		{"--cluster", "eu-prod", "--attached-policy", exact},
		{"producer/provider-aws", "--attached-policy", exact},
		{"producer/provider-aws", "--registry", "r/acme", "--cluster", "eu-prod", "--attached-policy", "/nonexistent/p.json"},
		{"producer/provider-aws", "--registry", "r/acme", "--cluster", "hub", "--attached-policy", exact},
	} {
		if _, err := run(args...); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}
