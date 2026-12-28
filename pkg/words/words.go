// Package words spells counts in plain English.
package words

import "strconv"

// Integer is every integer type a count may be held in.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

// Plural is one when n is 1, else many.
func Plural[N Integer](n N, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Count is n followed by its noun in the matching number: "1 member",
// "3 members". Given a verb's two forms after the noun's, it agrees the verb
// too: Count(n, "referrer", "referrers", "was", "were") is "1 referrer was",
// "3 referrers were". It is the one way a count and its noun are written: the
// architecture test TestCountsSpellTheirNoun fails on a format string that
// writes a count verb before a fixed plural noun, and TestCountsAgreeTheirVerb
// on a fixed verb after a counted subject.
func Count[N Integer](n N, one, many string, verb ...string) string {
	var s string
	if n < 0 {
		s = strconv.FormatInt(int64(n), 10) + " " + many
	} else {
		s = strconv.FormatUint(uint64(n), 10) + " " + Plural(n, one, many)
	}
	if len(verb) == 2 {
		s += " " + Plural(n, verb[0], verb[1])
	}
	return s
}
