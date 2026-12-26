package facts

import "testing"

// TestDraftInBuildScope (unified audit R14-08, RC46): Build's scope
// ("!<kinds another page lists>") counts a nameless draft and a new service
// started from a golden path, which has no page of its own until it
// publishes, as the dashboard's listing files them under Build; a named
// draft of a kind with its own page is counted on that page only.
func TestDraftInBuildScope(t *testing.T) {
	build := "!service,interface,adapter,settings"
	for _, c := range []struct {
		d    Draft
		want bool
	}{
		{Draft{Kind: "service", Name: "orders"}, false},
		{Draft{Kind: "service", Name: "orders", Origin: "http-postgres"}, true},
		{Draft{Kind: "service"}, true},
		{Draft{Kind: "ladder", Name: "platform-map"}, true},
	} {
		if got := draftIn(c.d, build); got != c.want {
			t.Errorf("%+v in Build = %v, want %v", c.d, got, c.want)
		}
	}
	if !draftIn(Draft{Kind: "service", Name: "orders", Origin: "x"}, "service/orders") {
		t.Error("a new service's draft left its own object's scope")
	}
}
