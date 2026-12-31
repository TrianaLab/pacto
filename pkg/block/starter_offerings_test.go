package block

import (
	"os"
	"strings"
	"testing"
)

// TestStarterOfferingsNameTheCatalog (cold test r3 M25): StarterOfferings
// names every offering the starter catalog publishes, in its order.
func TestStarterOfferingsNameTheCatalog(t *testing.T) {
	entries, err := os.ReadDir("../../catalog/starter/offerings")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	want := strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	if StarterOfferings != want {
		t.Errorf("StarterOfferings = %q, want %q", StarterOfferings, want)
	}
}
