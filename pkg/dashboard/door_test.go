package dashboard

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/door"
)

// TestDoorRoute: GET /api/door answers door.Answers for where and budget;
// with no Recipes it is not served, a Where it does not know is refused and
// a recipe that does not read is a 503.
func TestDoorRoute(t *testing.T) {
	expectStatus(t, mapServer(t, Options{})+"/api/door", http.StatusNotFound)
	reads := 0
	base := mapServer(t, Options{Recipes: func(context.Context) ([]block.Block, error) { reads++; return nil, nil }})
	var all []door.Answer
	getJSON(t, base+"/api/door", http.StatusOK, &all)
	if len(all) != 3 || all[0].Where != door.Laptop || all[0].Doors[0].Primary != "pacto init my-service --from http-postgres --owner my-team" || all[2].Budget != 0 || reads != 1 {
		t.Fatalf("%+v reads %d", all, reads)
	}
	var one []door.Answer
	getJSON(t, base+"/api/door?where=credits&budget=25", http.StatusOK, &one)
	if len(one) != 1 || one[0].Where != door.Credits || one[0].Budget != 25 || one[0].Currency != "USD" || one[0].Graduate != door.GraduateCommand {
		t.Fatalf("%+v", one)
	}
	expectStatus(t, base+"/api/door?where=moon", http.StatusUnprocessableEntity)
	broken := mapServer(t, Options{Recipes: func(context.Context) ([]block.Block, error) { return nil, errors.New("no registry") }})
	expectStatus(t, broken+"/api/door?where=free-cloud", http.StatusServiceUnavailable)
}
