// Package secretshape is the one list of value shapes that look like a
// credential: a private key block, credentials in a URL, a bearer token, a
// JWT, well-known token prefixes and password-style pairs. Delivery records
// refuse a value that matches it and kept MCP feedback redacts one, so both
// catch the same secrets.
//
// ponytail: a fixed pattern list; it misses secrets with no telltale shape.
package secretshape

import "regexp"

var pattern = regexp.MustCompile(
	`(?s:-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z))` +
		`|\b[a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]+:[^\s/@]+@\S*` +
		// A bearer token: 20 token characters, or fewer with a digit or a
		// punctuation mark, so "the bearer of bad news" is prose.
		`|(?i:\bbearer)\s+(?:[A-Za-z0-9._~+/=-]{20,}|[A-Za-z0-9._~+/=-]*[0-9._~+/=-][A-Za-z0-9._~+/=-]*)` +
		`|\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*` +
		`|\b(?:gh[pousr]_|github_pat_|glpat-|xox[abprs]-|sk-|pmcp_|AKIA)[A-Za-z0-9_-]{8,}` +
		`|(?i:\b(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key))"?\s*[:=]\s*"?[^\s",}]{4,}`)

// Find is the location of every value in b that looks like a credential.
func Find(b []byte) [][]int { return pattern.FindAllIndex(b, -1) }

// Redact replaces every value in s that looks like a credential with
// [redacted].
func Redact(s string) string { return pattern.ReplaceAllString(s, "[redacted]") }
