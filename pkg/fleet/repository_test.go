package fleet

import "testing"

// TestRepositoryKey: one comparable form of a repository URL: no scheme, no
// .git suffix, no trailing slash and a lowercase host; the path keeps its
// case.
func TestRepositoryKey(t *testing.T) {
	for in, want := range map[string]string{
		"https://GitHub.com/Acme/payments.git/": "github.com/Acme/payments",
		"https://GitHub.com/Acme/x.git/":        "github.com/Acme/x",
		"http://github.com/acme/payments":       "github.com/acme/payments",
		"github.com":                            "github.com",
		"GITHUB.COM":                            "github.com",
	} {
		if got := RepositoryKey(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
