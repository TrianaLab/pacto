package contract

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// TestClaimsOf: a claim is each configuration that names a ref, its values
// and per environment the values its file gives; an environment with no
// file, or one that sets nothing for it, gives none. A file that does not
// read, or values that are no object, tell no claim.
func TestClaimsOf(t *testing.T) {
	c := &Contract{
		Configurations: []Configuration{{Name: "local", Schema: "s.json"}, {Name: "db", Ref: "oci://r.io/pg:1.0.0", Values: map[string]any{"storageGi": 20}}},
		Environments:   []Environment{{Name: "prod", File: "prod.yaml"}, {Name: "dev"}},
	}
	got, err := ClaimsOf(c, fstest.MapFS{"prod.yaml": {Data: []byte("db: {class: large}\nlocal: null\n")}})
	want := []Claim{{Configuration: "db", Ref: "oci://r.io/pg:1.0.0", Values: map[string]any{"storageGi": 20}, Environments: map[string]map[string]any{"prod": {"class": "large"}}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	for data, msg := range map[string]string{"- x\n": "cannot read the values of environment prod", "db: 3\n": "the values of configuration db in prod are not an object"} {
		if _, err := ClaimsOf(c, fstest.MapFS{"prod.yaml": {Data: []byte(data)}}); err == nil || !strings.HasPrefix(err.Error(), msg) {
			t.Errorf("%q: %v", data, err)
		}
	}
}
