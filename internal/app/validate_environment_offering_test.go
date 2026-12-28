package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// envOfferingService validates against a registry whose every reference
// pulls the offering written to a folder: one that produces a cluster
// unless plain, whose host field is closed against an installation list.
func envOfferingService(t *testing.T, plain bool) *Service {
	t.Helper()
	dir := t.TempDir()
	caps := "capabilities:\n  - {type: extension, ref: pacto.trianalab.io/cluster}\n"
	if plain {
		caps = ""
	}
	for name, body := range map[string]string{
		"pacto.yaml": "pactoVersion: \"2.6\"\nservice:\n  name: environment-vcluster\n  version: 1.0.0\n  offering: environment-vcluster\n" + caps +
			"configurations:\n  - {name: environment, schema: schema.json, required: false}\n",
		"schema.json": `{"type":"object","additionalProperties":false,"properties":{"size":{"type":"integer","maximum":4},"host":{"type":"string","x-pacto-allowed":"domains"}}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return loadLocalBundle(dir) }}, nil)
}

// envOfferingConsumer is a folder with an environment staging and an
// environment pr-482 that sets values on the offering.
func envOfferingConsumer(t *testing.T, values string) string {
	t.Helper()
	return writeDir(t, map[string]string{"pacto.yaml": "pactoVersion: \"2.6\"\nservice: {name: payments, version: 0.9.0}\nenvironments:\n  - name: staging\n" +
		"  - name: pr-482\n    offering:\n      ref: oci://reg.example/offerings/environment-vcluster:1.0.0@sha256:e\n      compatibility: ^1.0.0\n      values: " + values + "\n"})
}

// TestValidateEnvironmentOfferingValuesWithBlockCheck: pacto validate
// judges an environment's offering values with block.Check: a value out of
// range is ParameterOutOfRange at its field with the next step, a field
// closed against an unread list a warning, and an offering that produces no
// cluster or does not resolve gets no value check.
func TestValidateEnvironmentOfferingValuesWithBlockCheck(t *testing.T) {
	res, err := envOfferingService(t, false).Validate(t.Context(), ValidateOptions{Path: envOfferingConsumer(t, "{size: 9, host: a.example.com}")})
	if err != nil || res.Valid || len(res.Errors) != 1 || res.Errors[0].Code != "ParameterOutOfRange" ||
		res.Errors[0].Path != "environments[1].offering.values.size" || !strings.Contains(res.Errors[0].Message, "environment pr-482 offering environment-vcluster 1.0.0") {
		t.Fatalf("%v %+v", err, res)
	}
	if !hasWarning(res.Warnings, "ALLOWED_LIST_UNCHECKED", "environments[1].offering.values.host") {
		t.Fatalf("%+v", res.Warnings)
	}
	res, err = envOfferingService(t, true).Validate(t.Context(), ValidateOptions{Path: envOfferingConsumer(t, "{size: 9}")})
	if err != nil || len(res.Errors) != 1 || res.Errors[0].Code != "ENVIRONMENT_OFFERING_NOT_CLUSTER" {
		t.Fatalf("not a cluster: %v %+v", err, res.Errors)
	}
	res, err = NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, os.ErrNotExist }}, nil).Validate(t.Context(), ValidateOptions{Path: envOfferingConsumer(t, "{size: 9}")})
	if err != nil || len(res.Errors) != 1 || res.Errors[0].Code != "CONFIG_REF_UNRESOLVED" {
		t.Fatalf("unresolved: %v %+v", err, res.Errors)
	}
}

// hasWarning reports whether ws holds code at path.
func hasWarning(ws []contract.ValidationWarning, code, path string) bool {
	for _, w := range ws {
		if w.Code == code && w.Path == path {
			return true
		}
	}
	return false
}

// TestValidateHostsDisagree: pacto validate refuses a route whose
// certificate names another host, in the environment whose file sets it.
func TestValidateHostsDisagree(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"pacto.yaml": "pactoVersion: \"2.6\"\nservice:\n  name: net\n  version: 1.0.0\n  offering: net\nconfigurations:\n  - {name: net, schema: schema.json, required: false}\n",
		"schema.json": `{"type":"object","additionalProperties":false,"properties":{"host":{"type":"string"},` +
			`"tls":{"type":"object","additionalProperties":false,"properties":{"certificate":{"type":"string","x-pacto-dependency":"net"}}}}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return loadLocalBundle(dir) }}, nil)
	ref := "oci://reg.example/offerings/net:1.0.0@sha256:" + strings.Repeat("a", 64)
	path := writeDir(t, map[string]string{
		"pacto.yaml": "pactoVersion: \"2.6\"\nservice: {name: shop, version: 0.9.0}\nenvironments:\n  - {name: prod, file: prod.yaml}\nconfigurations:\n" +
			"  - {name: route, ref: '" + ref + "', required: true, values: {host: shop.example.io, tls: {certificate: cert}}}\n" +
			"  - {name: cert, ref: '" + ref + "', required: true, values: {host: shop.example.io}}\n",
		"prod.yaml": "cert: {host: other.example.io}\n",
	})
	res, err := svc.Validate(t.Context(), ValidateOptions{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range res.Errors {
		if e.Code == "HostsDisagree" && e.Path == "configurations[cert].values.host" &&
			strings.Contains(e.Message, "route route serves shop.example.io in environment prod, and cert sets host other.example.io") {
			return
		}
	}
	t.Fatalf("%+v", res.Errors)
}
