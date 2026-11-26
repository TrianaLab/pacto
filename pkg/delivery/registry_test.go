package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// mapRegistry serves r/consumer@c1 as the contract of every artifact and
// pulls the bundles it holds by ref.
type mapRegistry map[string]*contract.Bundle

func (mapRegistry) Annotations(context.Context, string) (map[string]string, error) {
	return map[string]string{ContractAnnotation: "oci://r/consumer@" + c1}, nil
}

func (mapRegistry) Layer(context.Context, string, int64) (string, []byte, error) {
	return "", nil, errors.New("no layers")
}

func (m mapRegistry) Pull(_ context.Context, ref string) (*contract.Bundle, error) {
	if b := m[ref]; b != nil {
		return b, nil
	}
	return nil, errors.New("not found: " + ref)
}

// platformBundle declares configuration app, whose schema needs an integer
// replicas.
func platformBundle() *contract.Bundle {
	b := bundle("platform", "1.0.0")
	b.Contract.Configurations = []contract.Configuration{{Name: "app", Schema: "app.json"}}
	b.FS = fstest.MapFS{"app.json": {Data: []byte(`{"type":"object","properties":{"replicas":{"type":"integer"}}}`)}}
	return b
}

func TestResolveRevisionConfigRefs(t *testing.T) {
	consumer := bundle("consumer", "1.0.0")
	consumer.Contract.Configurations = []contract.Configuration{{Name: "local", Ref: "../platform"}, {Name: "app", Ref: "oci://r/platform:1.0.0"}}
	r := ResolveRevision(t.Context(), mapRegistry{"r/consumer@" + c1: consumer, "r/platform:1.0.0": platformBundle()}, "r/a", dA)
	if r.ConfigRefs["app"].Schema == nil || r.ConfigRefs["app"].ProviderName != "platform" {
		t.Errorf("oci ref = %+v", r.ConfigRefs["app"])
	}
	if l := r.ConfigRefs["local"]; l.Schema != nil || l.Err == nil || !strings.Contains(l.Err.Error(), "oci:// refs only") {
		t.Errorf("local ref = %+v", l)
	}
}

// annRegistry answers fixed annotations and serves one bundle for any ref.
type annRegistry map[string]string

func (a annRegistry) Annotations(context.Context, string) (map[string]string, error) { return a, nil }

func (annRegistry) Layer(context.Context, string, int64) (string, []byte, error) {
	return "", nil, errors.New("no layers")
}

func (annRegistry) Pull(context.Context, string) (*contract.Bundle, error) {
	return bundle("consumer", "1.0.0"), nil
}

// The source revision pacto publish stamped is read whether or not the
// artifact names a contract.
func TestResolveRevisionSourceRevision(t *testing.T) {
	with := ResolveRevision(t.Context(), annRegistry{ContractAnnotation: "oci://r/consumer@" + c1, SourceRevisionAnnotation: "abc1234"}, "r/a", dA)
	if with.SourceRevision != "abc1234" || with.Bundle == nil {
		t.Errorf("with a contract: %+v", with)
	}
	without := ResolveRevision(t.Context(), annRegistry{SourceRevisionAnnotation: "def5678"}, "r/a", dA)
	if without.SourceRevision != "def5678" || !without.NoContract {
		t.Errorf("without a contract: %+v", without)
	}
}

// TestResolveContract reads a consumer contract by its own reference, with
// its configuration references resolved; an unpinned reference or a pull
// that fails says why.
func TestResolveContract(t *testing.T) {
	consumer := bundle("consumer", "1.0.0")
	consumer.Contract.Configurations = []contract.Configuration{{Name: "app", Ref: "oci://r/platform:1.0.0"}}
	reg := mapRegistry{"r/consumer@" + c1: consumer, "r/platform:1.0.0": platformBundle()}
	r := ResolveContract(t.Context(), reg, "oci://r/consumer@"+c1)
	if r.Bundle != consumer || r.Digest != c1 || r.ConfigRefs["app"].Schema == nil || r.Err != "" {
		t.Fatalf("got %+v", r)
	}
	if r := ResolveContract(t.Context(), reg, "oci://r/consumer:1.0.0"); r.Bundle != nil || !strings.Contains(r.Err, "pins no digest") {
		t.Errorf("unpinned: got %+v", r)
	}
	if r := ResolveContract(t.Context(), reg, "oci://r/other@"+c2); r.Bundle != nil || !strings.Contains(r.Err, "not found") {
		t.Errorf("missing: got %+v", r)
	}
}
