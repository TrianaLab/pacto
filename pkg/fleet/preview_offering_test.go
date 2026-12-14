package fleet

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// clusterOffering is offering name at version, producing a cluster.
func clusterOffering(name, version string) RawRevision {
	c := svc24(name, version, name)
	c.Capabilities = []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}
	return ociRev(acme, c, nil)
}

// TestPreviewOffering: the default is vcluster's newest revision that
// produces a cluster, pinned by digest with its major's range; another name
// is read the same way, and one the view lacks, or one producing no cluster,
// is NotFound.
func TestPreviewOffering(t *testing.T) {
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{
		clusterOffering("vcluster", "1.0.0"), clusterOffering("vcluster", "2.1.0"), clusterOffering("eks", "3.0.0"), ociRev(acme, svc24("postgres", "1.0.0", "postgres"), nil)}}))
	if err != nil {
		t.Fatal(err)
	}
	q := NewQuery(snap)
	o, err := q.PreviewOffering("")
	if err != nil || o.Ref != "oci://"+acme+"/vcluster@"+testDigest(acme, "vcluster", "2.1.0") || o.Compatibility != "^2.0.0" {
		t.Fatalf("%v %+v", err, o)
	}
	if o, err := q.PreviewOffering("eks"); err != nil || o.Compatibility != "^3.0.0" {
		t.Fatalf("%v %+v", err, o)
	}
	for _, name := range []string{"postgres", "gke"} {
		if _, err := q.PreviewOffering(name); err == nil {
			t.Errorf("%s: no error", name)
		} else if r, ok := refusal.As(err); !ok || r.Code != refusal.NotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
}
