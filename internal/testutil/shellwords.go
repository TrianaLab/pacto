package testutil

import "github.com/trianalab/pacto/v5/pkg/refusal"

// ShellWords splits a command line as a POSIX shell does (refusal.ShellWords).
// A test runs each printed command through it.
func ShellWords(s string) []string { return refusal.ShellWords(s) }
