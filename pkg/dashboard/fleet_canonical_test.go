package dashboard

import (
	"context"
	"net/http"
	"testing"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDashboardCanonicalEntities: category alone lists the interfaces,
// adapters and implementing offerings so classified, and an implementing
// offering's detail carries its implementation.
func TestDashboardCanonicalEntities(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	var list struct {
		Total int `json:"total"`
	}
	getJSON(t, base+"/api/fleet/entities?category=database", http.StatusOK, &list)
	if list.Total != 4 {
		t.Errorf("category database = %d rows, want 4", list.Total)
	}
	var d struct {
		Entity fleet.EntityRef `json:"entity"`
	}
	getJSON(t, base+"/api/fleet/entities/offering?key=postgresql", http.StatusOK, &d)
	if d.Entity.Implementation == nil || d.Entity.Family != "relational" {
		t.Errorf("offering = %+v", d.Entity)
	}
	expectStatus(t, base+"/api/fleet/entities?category=databases", http.StatusUnprocessableEntity)
}
