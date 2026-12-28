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
// "3 members". It is the one way a count and its noun are written: the
// architecture test TestCountsSpellTheirNoun fails on a format string that
// writes a count verb before a fixed plural noun.
func Count[N Integer](n N, one, many string) string {
	if n < 0 {
		return strconv.FormatInt(int64(n), 10) + " " + many
	}
	return strconv.FormatUint(uint64(n), 10) + " " + Plural(n, one, many)
}
