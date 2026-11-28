package block

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// countingSpec is a kind whose schema answers the target's version and
// counts the reads.
func countingSpec(reads *int) KindSpec {
	return KindSpec{Kind: "fixture", Schema: func(_ context.Context, _ *Kernel, t Target) ([]byte, string, error) {
		*reads++
		return []byte(t.Ref.Version), t.Ref.Version, nil
	}}
}

func TestSchemaCacheKeyedByVersion(t *testing.T) {
	var reads int
	k, spec := NewKernel(Options{}), countingSpec(&reads)
	for _, v := range []string{"1", "2", "1", "2"} {
		doc, ver, err := k.schemaOf(context.Background(), spec, Target{Ref: Ref{Repo: "r", Version: v}})
		if err != nil || string(doc) != v || ver != v {
			t.Fatalf("%s: %q %q %v", v, doc, ver, err)
		}
	}
	if reads != 2 {
		t.Fatalf("reads = %d, want one per version", reads)
	}
}

func TestSchemaCacheBounded(t *testing.T) {
	var reads int
	k, spec := NewKernel(Options{}), countingSpec(&reads)
	at := func(i int) Target { return Target{Ref: Ref{Repo: "r", Version: strconv.Itoa(i)}} }
	for i := range maxSchemas + 1 {
		_, _, _ = k.schemaOf(context.Background(), spec, at(i))
	}
	if len(k.schemas) != maxSchemas || len(k.order) != maxSchemas {
		t.Fatalf("cache holds %d (%d in order), want %d", len(k.schemas), len(k.order), maxSchemas)
	}
	_, _, _ = k.schemaOf(context.Background(), spec, at(maxSchemas))
	_, _, _ = k.schemaOf(context.Background(), spec, at(0))
	if reads != maxSchemas+2 {
		t.Fatalf("reads = %d: the newest stays, the oldest was evicted", reads)
	}
}

func TestSchemaErrorIsNotCached(t *testing.T) {
	reads := 0
	spec := KindSpec{Kind: "fixture", SchemaSource: SchemaProducerCRD, Schema: func(context.Context, *Kernel, Target) ([]byte, string, error) {
		reads++
		return nil, "", errors.New("no CRD")
	}}
	k := NewKernel(Options{})
	for range 2 {
		got := k.schemaRead(context.Background(), spec, Change{Kind: "fixture"})
		if len(got) != 1 || got[0].Code != refusal.ClusterUnreachable {
			t.Fatalf("%+v", got)
		}
	}
	spec.SchemaSource = SchemaChartValues
	if got := k.schemaRead(context.Background(), spec, Change{Kind: "fixture"}); got[0].Code != refusal.RegistryUnreadable || reads != 3 {
		t.Fatalf("%+v after %d reads", got, reads)
	}
	if got := k.schemaRead(context.Background(), KindSpec{}, Change{}); got != nil {
		t.Fatalf("a kind with no schema refused %+v", got)
	}
}

func TestContractSchemaIsTheNewest(t *testing.T) {
	doc, v, err := contractSchema(context.Background(), nil, Target{})
	if err != nil || v != contract.Current() || string(doc) != string(validation.SchemaBytes()) {
		t.Fatalf("%q %v", v, err)
	}
}
