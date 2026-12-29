package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ambientPerson matches a SIGSTORE_ID_TOKEN given a value, in YAML, shell or
// Go: the ambient token a kind run would hand a person.
var ambientPerson = regexp.MustCompile(`SIGSTORE_ID_TOKEN(?:=|:[ \t]*)(?:"[^"\s,}]|'[^'\s]|[^"'\s,}])|SIGSTORE_ID_TOKEN=" *\+`)

// TestNoPersonSignsWithAnAmbientToken: a person signs only through their own
// login (keylesssign -serve -person, then keylesssign -as or
// platformAsPerson). An ambient OIDC token is never a person (block.Decide,
// SignerToken), so a person-gated publish it signs is held as a draft and a
// scenario that models a person with one fails on kind. Every kind
// scenario, harness and runner step is held to it: none gives
// SIGSTORE_ID_TOKEN a value (blanking it stays allowed).
func TestNoPersonSignsWithAnAmbientToken(t *testing.T) {
	for _, bad := range []string{`SIGSTORE_ID_TOKEN: ${PERSON_TOKEN}`, `env SIGSTORE_ID_TOKEN="$token" pacto`, `[]string{"SIGSTORE_ID_TOKEN=" + f[0]}`, `SIGSTORE_ID_TOKEN=tok`} {
		if !ambientPerson.MatchString(bad) {
			t.Errorf("the rule misses %s", bad)
		}
	}
	for _, good := range []string{`SIGSTORE_ID_TOKEN: ""`, `"SIGSTORE_ID_TOKEN=", "X="`, `-u SIGSTORE_ID_TOKEN \`, `SIGSTORE_ID_TOKEN: "", X: ""`, `SIGSTORE_ID_TOKEN= ACTIONS_ID_TOKEN_REQUEST_URL=`} {
		if ambientPerson.MatchString(good) {
			t.Errorf("the rule flags %s", good)
		}
	}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return err
		}
		switch filepath.Ext(path) {
		case ".yaml", ".yml", ".sh", ".go":
		default:
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, l := range strings.Split(string(raw), "\n") {
			if ambientPerson.MatchString(l) {
				t.Errorf("%s:%d hands a person an ambient token (a person signs only through their own login): %s", path, i+1, strings.TrimSpace(l))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
