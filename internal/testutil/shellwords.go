package testutil

import "strings"

// ShellWords splits a command line as a POSIX shell does for the lines
// block.CallOf, the task index and the help print: fields apart by blanks, a
// single-quoted run kept whole, a backslash at a line's end joining lines.
// A test runs each printed command through it.
func ShellWords(s string) []string {
	var out []string
	var b strings.Builder
	in, quoted, escaped := false, false, false
	for _, r := range strings.ReplaceAll(s, "\\\n", " ") {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped = false
		case r == '\\' && !quoted:
			escaped, in = true, true
		case r == '\'':
			quoted, in = !quoted, true
		case !quoted && (r == ' ' || r == '\n'):
			if in {
				out, in = append(out, b.String()), false
				b.Reset()
			}
		default:
			b.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}
