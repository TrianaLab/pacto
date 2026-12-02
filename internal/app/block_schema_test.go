package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestBlockSchemaDetail: an offering's field reads with its bounds and its
// reference, stamped with when it was read and complete; a block whose
// parameters were not read whole is partial; a path naming no field is
// ParameterNotDeclared.
func TestBlockSchemaDetail(t *testing.T) {
	e := newCreateEnv(t, nil)
	pg := e.host + "/acme/postgresql:17.0.0@" + e.pg
	page, err := e.svc.BlockKernel().SchemaDetail(t.Context(), block.ParseRef("oci://"+pg), "storageGi", block.Page{}, time.Now())
	if err != nil || len(page.Fields) != 1 || *page.Fields[0].Maximum != 500 || page.Fields[0].Reference != "none" ||
		page.AsOf == "" || page.Completeness != string(fleet.CompletenessComplete) || page.Next != "" {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := e.svc.BlockKernel().SchemaDetail(t.Context(), block.ParseRef(pg), "storage", block.Page{}, time.Now()); err == nil {
		t.Fatal("an unknown field was explained")
	} else if r, _ := refusal.As(err); r.Code != refusal.ParameterNotDeclared || r.Closest != "storageGi" {
		t.Fatalf("%+v", r)
	}
	d := e.publishBundle(t, e.host+"/acme/two", "1.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: two, version: 1.0.0, offering: two}\nconfigurations:\n  - {name: a, ref: \"oci://reg.io/a:1\"}\n  - {name: b, ref: \"oci://reg.io/b:1\"}\n"}, nil)
	page, err = e.svc.BlockKernel().SchemaDetail(t.Context(), block.ParseRef(e.host+"/acme/two:1.0.0@"+d), "", block.Page{}, time.Now())
	if err != nil || page.Completeness != string(fleet.CompletenessPartial) || page.Partial == "" {
		t.Fatalf("%+v %v", page, err)
	}
}

// blockSchemaBudget is the most bytes the default page of BlockSchema may
// weigh as JSON: twice the contract schema's fields (about 12 KB), the
// largest a kernel kind explains today.
const blockSchemaBudget = 24_000

// TestBlockSchemaBudget: the default page over the largest schema stays
// within the budget an agent's context affords.
func TestBlockSchemaBudget(t *testing.T) {
	e := newCreateEnv(t, nil)
	d := e.publishBundle(t, e.host+"/acme/api", "1.0.0", map[string]string{"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: api, version: 1.0.0}\n"}, nil)
	page, err := e.svc.BlockKernel().SchemaDetail(t.Context(), block.ParseRef(e.host+"/acme/api:1.0.0@"+d), "", block.Page{}, time.Now())
	if err != nil || len(page.Fields) == 0 {
		t.Fatalf("%v", err)
	}
	b, _ := json.Marshal(page)
	t.Logf("default page: %d fields, %d bytes", len(page.Fields), len(b))
	if len(b) > blockSchemaBudget {
		t.Fatalf("the default page is %d bytes, over %d", len(b), blockSchemaBudget)
	}
}
