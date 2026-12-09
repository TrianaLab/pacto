package ci

import "github.com/trianalab/pacto/v4/pkg/logging"

// Redact drops the userinfo, the query and the fragment of every URL in s,
// which may hold credentials, and marks each URL it shortened "(redacted)".
// A plan's summary can be public, so every source name and error passes
// through it. Logs redact with the same function.
func Redact(s string) string { return logging.RedactURLs(s) }
