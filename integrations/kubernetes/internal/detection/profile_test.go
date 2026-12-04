/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package detection

import (
	"slices"
	"testing"
)

func TestParseProfile(t *testing.T) {
	for _, tc := range []struct {
		level, scope, err string
		want              []string
	}{
		{want: []string{"govern"}},
		{level: "govern", scope: "cluster", want: []string{"govern"}},
		{level: " platform ", want: []string{"platform"}},
		{level: "observe", want: []string{"observe"}},
		{level: "platform", scope: "namespace", want: []string{"platform", "namespace"}},
		{level: "observe", scope: "namespace", want: []string{"observe", "namespace"}},
		{level: "default", err: "profile default is now govern: set --profile=govern"},
		{level: "hardened", err: "profile hardened is now scope namespace: set --scope=namespace"},
		{level: "secure", err: "profile takes observe, govern or platform: got secure"},
		{level: "govern", scope: "tenant", err: "scope takes cluster or namespace: got tenant"},
	} {
		got, err := ParseProfile(tc.level, tc.scope)
		if tc.err != "" {
			if err == nil || err.Error() != tc.err {
				t.Errorf("ParseProfile(%q, %q) error = %v, want %q", tc.level, tc.scope, err, tc.err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("ParseProfile(%q, %q) = %v, %v; want %v", tc.level, tc.scope, got, err, tc.want)
		}
	}
}
