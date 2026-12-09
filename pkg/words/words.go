// Package words spells counts in plain English.
package words

import "strconv"

// Plural is one when n is 1, else many.
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Count is n followed by its noun in the matching number: "1 member",
// "3 members".
func Count(n int, one, many string) string { return strconv.Itoa(n) + " " + Plural(n, one, many) }
