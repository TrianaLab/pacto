/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package loader

import (
	"slices"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
)

// TestListTagsReadsThroughTheSharedIndex (#637 27j): with the puller's own
// credentials the revisions of a contract are read through its registry
// index, which then answers the repository completely, a tag pushed later
// included; a Pacto's own pull secret lists the repository directly and
// leaves the shared index untouched.
func TestListTagsReadsThroughTheSharedIndex(t *testing.T) {
	reg := newRecordingRegistry(t, false)
	reg.push(t, "acme/orders:1.0.0")
	p := &OCIPuller{keychain: staticKeychain{auth: &authn.AuthConfig{Username: "operator", Password: "read"}}}
	repo := reg.host + "/acme/orders"
	if tags, err := p.ListTags(t.Context(), "oci://"+repo, nil); err != nil || !slices.Equal(tags, []string{"1.0.0"}) {
		t.Fatalf("ListTags = %v, %v", tags, err)
	}
	reg.push(t, "acme/orders:1.1.0")
	if tags, err := p.ListTags(t.Context(), "oci://"+repo+":1.0.0", nil); err != nil || !slices.Equal(tags, []string{"1.1.0", "1.0.0"}) {
		t.Fatalf("ListTags after a push = %v, %v", tags, err)
	}
	if tags, c := p.Index().Tags(repo); !c.Complete || !slices.Equal(tags, []string{"1.0.0", "1.1.0"}) {
		t.Fatalf("the index holds %v %+v", tags, c)
	}
	reg.push(t, "acme/private:2.0.0")
	secret := &authn.AuthConfig{Username: "tenant", Password: "own"}
	if tags, err := p.ListTags(t.Context(), "oci://"+reg.host+"/acme/private", secret); err != nil || !slices.Equal(tags, []string{"2.0.0"}) {
		t.Fatalf("ListTags with a pull secret = %v, %v", tags, err)
	}
	if _, c := p.Index().Tags(reg.host + "/acme/private"); c.Complete {
		t.Fatal("a Pacto's pull secret read the repository into the shared index")
	}
}
