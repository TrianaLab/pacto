/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package goldentest

import (
	"os"
	"path/filepath"
	"testing"
)

// recorder is a testing.TB that records instead of failing; Fatal stops
// the call as the real one does.
type recorder struct {
	testing.TB
	fatal, errored bool
}

func (r *recorder) Helper()               {}
func (r *recorder) Fatal(...any)          { r.fatal = true; panic(r) }
func (r *recorder) Errorf(string, ...any) { r.errored = true }

func assert(r *recorder, path string, v any) {
	defer func() {
		if p := recover(); p != nil && p != r {
			panic(p)
		}
	}()
	Assert(r, path, v)
}

// TestAssert: a matching golden passes, a drifted one is an error, the
// update rewrites it, and a value or file that cannot be read is fatal.
func TestAssert(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "g.json")
	if err := os.WriteFile(path, []byte("{\n  \"a\": 1\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		path, update   string
		v              any
		fatal, errored bool
	}{
		"matches":       {path: path, v: map[string]int{"a": 1}},
		"drifted":       {path: path, v: map[string]int{"a": 2}, errored: true},
		"no file":       {path: filepath.Join(dir, "none.json"), v: 1, fatal: true},
		"unmarshalable": {path: path, v: make(chan int), fatal: true},
		"cannot write":  {path: filepath.Join(dir, "no", "g.json"), update: "1", v: 1, fatal: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(UpdateEnv, c.update)
			r := &recorder{}
			assert(r, c.path, c.v)
			if r.fatal != c.fatal || r.errored != c.errored {
				t.Fatalf("fatal %v errored %v", r.fatal, r.errored)
			}
		})
	}
	t.Setenv(UpdateEnv, "1")
	r := &recorder{}
	if assert(r, path, map[string]int{"a": 3}); r.fatal || r.errored {
		t.Fatal("the update did not rewrite the golden")
	}
}
