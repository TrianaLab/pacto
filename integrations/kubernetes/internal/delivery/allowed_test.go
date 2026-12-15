/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"flag"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestBindAllowed: no --allowed-* flag leaves the lists unread; one given
// reads them all, the others empty (allowing nothing), blanks dropped.
func TestBindAllowed(t *testing.T) {
	parse := func(args ...string) *validation.AllowedLists {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		var l *validation.AllowedLists
		BindAllowed(fs, &l)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		return l
	}
	if l := parse(); l != nil {
		t.Fatalf("no flag: %+v", l)
	}
	l := parse("--allowed-domains=apps.acme.io, ,internal.acme.io", "--allowed-identity-providers=corp", "--allowed-models=small", "--allowed-storage-locations=default")
	if l == nil || !slices.Equal(l.Domains, []string{"apps.acme.io", "internal.acme.io"}) || l.Issuers == nil || len(l.Issuers) != 0 ||
		!slices.Equal(l.IdentityProviders, []string{"corp"}) || !slices.Equal(l.Models, []string{"small"}) ||
		!slices.Equal(l.StorageLocations, []string{"default"}) {
		t.Fatalf("lists: %+v", l)
	}
	if l := parse("--allowed-issuers="); l == nil || l.Issuers == nil || len(l.Issuers) != 0 {
		t.Fatalf("an empty value allows nothing: %+v", l)
	}
}
