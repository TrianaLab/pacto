package fleet_test

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestOfferingConnection: what a claim gives the workload is read from the
// adapter an implementing offering binds in the environment (awsRds by
// default, with its Secret and keyMap; acmeXpostgres in staging, which
// declares no Secret), else from a plain offering's own producers file; an
// adapter not in view, an offering not in view or a producers file that
// does not read is unread, and outputs that land outside the namespace say
// so. An offering of an interface says the keys its interface declares
// (Declared), so the panel never asks the owner what it hands over.
func TestOfferingConnection(t *testing.T) {
	col := testutil.CanonicalCollection(t)
	aws := col.Revisions[testutil.CanonicalAwsRdsRev].Bundle
	aws.FS = testutil.Overlay(aws.FS, map[string]string{"producers.yaml": "producer: oci://ghcr.io/trianalab/pacto/catalog/crossplane/postgresql-aws-rds@sha256:5e1c000000000000000000000000000000000000000000000000000000000001\n" +
		"target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\nclasses: {small: postgresql-aws-rds-small, medium: postgresql-aws-rds-medium, large: postgresql-aws-rds-large}\n" +
		"creates: [{group: rds.aws.upbound.io, kind: Instance}]\noutputs: {keys: [host, password], secret: '{name}-conn', keyMap: {password: pass}}\n"})
	cache := *col.Revisions[4].Bundle
	q := func(files map[string]string) *fleet.Query {
		b, fsys := cache, fstest.MapFS{"pacto.yaml": {Data: cache.RawYAML}}
		for k, v := range files {
			fsys[k] = &fstest.MapFile{Data: []byte(v)}
		}
		b.FS = fsys
		col.Revisions[4].Bundle = &b
		return fleet.NewQuery(testutil.BuildCanonical(t, col))
	}
	plain := q(nil)
	declared := []string{"host", "port", "user", "password"} // the interface's outputs.keys, said even where its adapter is unread
	for _, tc := range []struct {
		name, offering, env string
		q                   *fleet.Query
		want                fleet.OfferingConnection
	}{
		{"default adapter", "postgresql", "", plain, fleet.OfferingConnection{Secret: "{name}-conn", Keys: []fleet.OfferingConnectionKey{
			{Key: "host", SecretKey: "host", Env: "host"}, {Key: "password", SecretKey: "pass", Env: "password"}}, Declared: declared}},
		{"staging adapter", "postgresql", "staging", plain, fleet.OfferingConnection{Keys: []fleet.OfferingConnectionKey{},
			None: "its producers.yaml declares keys but no outputs.secret they land in", Declared: declared}},
		{"adapter not in view", "postgresql", "dev", plain, fleet.OfferingConnection{Keys: []fleet.OfferingConnectionKey{},
			Unread: "the adapter offering postgresql binds in dev is not in your view", Declared: declared}},
		{"no offering", "ghost", "", plain, fleet.OfferingConnection{Keys: []fleet.OfferingConnectionKey{}, Unread: "no offering named ghost is in your view"}},
		{"plain, no file", "cache", "", plain, fleet.OfferingConnection{Keys: []fleet.OfferingConnectionKey{}, None: "its producers.yaml declares no outputs"}},
		{"plain", "cache", "", q(map[string]string{"producers.yaml": "outputs: {keys: [uri], secret: '{name}-valkey'}\n"}),
			fleet.OfferingConnection{Secret: "{name}-valkey", Keys: []fleet.OfferingConnectionKey{{Key: "uri", SecretKey: "uri", Env: "uri"}}}},
		{"identity", "cache", "", q(map[string]string{"producers.yaml": "outputs: {identity: {serviceAccountField: sa}}\n"}),
			fleet.OfferingConnection{Keys: []fleet.OfferingConnectionKey{}, None: "its outputs land outside the workload's namespace, in an identity or a secrets store"}},
		{"unreadable", "cache", "", q(map[string]string{"producers.yaml": "outputs: [\n"}),
			fleet.OfferingConnection{Keys: []fleet.OfferingConnectionKey{}, Unread: "the producers file of offering cache does not read: "}},
	} {
		got := tc.q.OfferingConnection(tc.offering, tc.env)
		if tc.name == "unreadable" && len(got.Unread) > len(tc.want.Unread) {
			got.Unread = got.Unread[:len(tc.want.Unread)]
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
