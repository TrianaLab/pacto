/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package goldentest compares a rendered object with a golden file.
package goldentest

import (
	"encoding/json"
	"os"
	"testing"
)

// UpdateEnv rewrites every golden when set to 1.
const UpdateEnv = "PACTO_UPDATE_GOLDEN"

// Assert compares v, as indented JSON, with the file at path.
func Assert(t testing.TB, path string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv(UpdateEnv) == "1" {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(got) {
		t.Errorf("%s drifted from its golden (%s=1 rewrites it):\n%s", path, UpdateEnv, got)
	}
}
