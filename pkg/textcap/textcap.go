// Package textcap bounds text for display without splitting a character.
package textcap

import "unicode/utf8"

// Runes is s cut to its first n runes with suffix appended, or s itself when
// it holds n runes or fewer. The cut never splits a UTF-8 sequence.
func Runes(s string, n int, suffix string) string {
	if len(s) <= n || utf8.RuneCountInString(s) <= n { // n bytes hold at most n runes
		return s
	}
	return string([]rune(s)[:n]) + suffix
}
