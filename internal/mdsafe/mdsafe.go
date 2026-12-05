// Package mdsafe renders text a pull request, a registry or a person shaped
// as Markdown that cannot escape its span: a code span nothing in the text
// can close, a table cell a pipe cannot end and a code fence the text cannot
// close. Text inside a code span is never a mention, a link, a heading or
// HTML.
package mdsafe

import (
	"strings"

	"github.com/trianalab/pacto/v4/pkg/textcap"
)

// Code is s as one inline code span that nothing in s can close: the fence
// is one backtick longer than the longest run in s, line breaks become
// spaces and a span that starts or ends with a backtick is padded. An empty
// s is "—".
func Code(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	if s == "" {
		return "—"
	}
	f := strings.Repeat("`", longestRun(s)+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return f + s + f
}

// Cell is Code for a table cell: a pipe is escaped, so it cannot end the
// cell.
func Cell(s string) string {
	return strings.ReplaceAll(Code(s), "|", `\|`)
}

// Cap is Code over s cut to at most n runes.
func Cap(s string, n int) string {
	return Code(textcap.Runes(s, n, ""))
}

// Fence is a code fence for a block holding s: three backticks, or one more
// than the longest run in s, so s cannot close the block.
func Fence(s string) string {
	return strings.Repeat("`", max(3, longestRun(s)+1))
}

// longestRun is the length of the longest run of backticks in s.
func longestRun(s string) int {
	n, best := 0, 0
	for i := range len(s) {
		if s[i] != '`' {
			n = 0
			continue
		}
		n++
		best = max(best, n)
	}
	return best
}
