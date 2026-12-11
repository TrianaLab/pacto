package dashboard

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestEntityDetailCarriesStatus: every entity detail the dashboard serves
// carries the strip StatusOf computes, five parts for a service, a revision,
// a target and an owner; a source has none.
func TestEntityDetailCarriesStatus(t *testing.T) {
	q := genQuery(t, 40)
	base := mapServer(t, Options{Fleet: fleetOf(q)})
	var refs []fleet.EntityRef
	for _, k := range []fleet.EntityKind{fleet.KindService, fleet.KindRevision, fleet.KindTarget, fleet.KindOwner} {
		l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{k}, Limit: 1})
		if err != nil || len(l.Entities) != 1 {
			t.Fatalf("%s: %+v, %v", k, l, err)
		}
		refs = append(refs, l.Entities[0])
	}
	for _, ref := range refs {
		var d ProductEntityDetail
		getJSON(t, base+"/api/fleet/entities/"+string(ref.Kind)+"?key="+url.QueryEscape(ref.Key), http.StatusOK, &d)
		if want := q.StatusOf(ref.Kind, ref.Key); want == nil || !reflect.DeepEqual(d.EntityStatus, want) || d.EntityStatus.Parts[4].Name != fleet.PartReadiness {
			t.Errorf("%s %s: entityStatus %+v, want %+v", ref.Kind, ref.Key, d.EntityStatus, want)
		}
	}
	var src ProductEntityDetail
	getJSON(t, base+"/api/fleet/entities/source?key=fleetgen", http.StatusOK, &src)
	if src.EntityStatus != nil {
		t.Errorf("source strip = %+v", src.EntityStatus)
	}
}
