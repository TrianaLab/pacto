/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package flagx holds the flag parsing every operator binary shares: one
// split of a comma-separated value, so no flag keeps a blank item or a
// leading space another one trims.
package flagx

import (
	"flag"
	"strings"
)

// SplitList splits a comma-separated flag value, trimming each item and
// dropping blanks.
func SplitList(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// List binds a comma-separated flag on fs: each value given is split by
// SplitList and appended to dst, so the flag also repeats.
func List(fs *flag.FlagSet, dst *[]string, name, usage string) {
	fs.Func(name, usage, func(v string) error {
		*dst = append(*dst, SplitList(v)...)
		return nil
	})
}
