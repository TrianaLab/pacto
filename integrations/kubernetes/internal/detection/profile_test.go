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
		in, err string
		want    []string
	}{
		{in: "", want: []string{"default"}},
		{in: "default", want: []string{"default"}},
		{in: "hardened", want: []string{"hardened"}},
		{in: "platform", want: []string{"platform"}},
		{in: "platform,hardened", want: []string{"hardened", "platform"}},
		{in: "platform,platform", want: []string{"platform"}},
		{in: " hardened , ", want: []string{"hardened"}},
		{in: "observe", want: []string{"observe"}},
		{in: "observe,hardened", want: []string{"hardened", "observe"}},
		{in: "secure", err: "profile takes default, hardened, platform or observe: got secure"},
		{in: "observe,platform", err: "profile observe is read-only and platform turns delivery on: choose one"},
		{in: "default,observe", err: "profile default stands alone"},
		{in: "default,platform", err: "profile default stands alone"},
	} {
		got, err := ParseProfile(tc.in)
		if tc.err != "" {
			if err == nil || err.Error() != tc.err {
				t.Errorf("ParseProfile(%q) error = %v, want %q", tc.in, err, tc.err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("ParseProfile(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}
}
