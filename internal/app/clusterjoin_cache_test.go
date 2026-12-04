package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/authn"
)

// A join verdict is remembered for a minute, an error never is, and a full
// cache starts over.
func TestJoinVerdictCache(t *testing.T) {
	t.Parallel()
	asks := 0
	review := func(context.Context, authn.Person, string, authn.ResourceAttributes) (bool, error) {
		asks++
		return true, nil
	}
	s, now := &Service{}, time.Unix(1000, 0)
	for range 2 {
		if ok, err := s.authorizeRecord(t.Context(), review, "ana", "uid", now); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if asks != 1 {
		t.Fatalf("a remembered verdict asked %d times", asks)
	}
	if _, _ = s.authorizeRecord(t.Context(), review, "ana", "uid", now.Add(joinVerdictTTL)); asks != 2 {
		t.Fatalf("an expired verdict was not asked again: %d", asks)
	}
	failing := func(context.Context, authn.Person, string, authn.ResourceAttributes) (bool, error) {
		asks++
		return false, fmt.Errorf("down")
	}
	_, _ = s.authorizeRecord(t.Context(), failing, "bob", "uid", now)
	_, _ = s.authorizeRecord(t.Context(), failing, "bob", "uid", now)
	if asks != 4 {
		t.Fatalf("an error was remembered: %d asks", asks)
	}
	for i := range maxJoinVerdicts {
		_, _ = s.authorizeRecord(t.Context(), review, fmt.Sprint(i), "uid", now)
	}
	asks = 0
	_, _ = s.authorizeRecord(t.Context(), review, "0", "uid", now)
	if asks != 1 {
		t.Fatal("a full cache kept its entries")
	}
}
