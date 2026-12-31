package fleet

import (
	"slices"
	"testing"
)

// TestExceptionCovers (R16-09): the one scope of an exception is the service's revisions the advisory finds affected,
// sorted and once each; a withdrawal's is the revisions an exception covers now.
func TestExceptionCovers(t *testing.T) {
	it := func(svc, v, status string, exc bool) AffectedItem {
		x := AffectedItem{Service: svc, Revision: AffectedRevision{Version: v}, Status: status}
		if exc {
			x.Exception = &AffectedException{}
		}
		return x
	}
	items := []AffectedItem{it("pay", "1.2.0", "affected", false), it("pay", "1.1.0", "affected", true), it("pay", "1.2.0", "affected", false),
		it("pay", "1.3.0", "notFound", false), it("pay", "2.0.0", "unknown", false), it("pay", "", "affected", false), it("orders", "1.0.0", "affected", true)}
	if got := ExceptionCovers(items, "pay", false); !slices.Equal(got, []string{"1.1.0", "1.2.0"}) {
		t.Errorf("accept covers %v", got)
	}
	if got := ExceptionCovers(items, "pay", true); !slices.Equal(got, []string{"1.1.0"}) {
		t.Errorf("withdraw covers %v", got)
	}
	if got := ExceptionCovers(items, "none", false); got != nil {
		t.Errorf("no service covers %v", got)
	}
}
