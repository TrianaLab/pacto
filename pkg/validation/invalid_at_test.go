package validation

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

func TestFieldOf(t *testing.T) {
	c := &contract.Contract{Configurations: []contract.Configuration{{Name: "db"}, {Name: "http-route-gw-api"}}}
	for _, tc := range []struct{ path, msg, want string }{
		{"configurations[1].values.host", "", "http-route-gw-api.host"},
		{"configurations[0]", "", "db"},
		{"environments[0].file", "environment prod: http-route-gw-api.host is contract-tier in offering http-route 2.1.0", "http-route-gw-api.host"},
		{"configurations[0].values", "db: storage out of range", "db"},
		{"configurations[9].values.x", "", ""},
		{"service.name", "name is required", ""},
	} {
		if got := FieldOf(c, tc.path, tc.msg); got != tc.want {
			t.Errorf("FieldOf(%q, %q) = %q, want %q", tc.path, tc.msg, got, tc.want)
		}
	}
	if FieldOf(nil, "environments[0].file", "environment prod: db.x is") != "" {
		t.Error("no contract names no block")
	}
	if InvalidAt("a", "p", "m") != "the contract a is not valid at p: m" {
		t.Error(InvalidAt("a", "p", "m"))
	}
}
