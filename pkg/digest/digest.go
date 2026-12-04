// Package digest is Pacto's content identity: a sha256 digest written
// sha256:<64 lowercase hex>. Third-party OCI refs may carry other algorithms;
// those are parsed by contract.ValidOCIRefDigest, never joined on.
package digest

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Prefix is the algorithm part of every digest Pacto computes.
const Prefix = "sha256:"

// Valid reports whether s is a complete sha256 digest in lowercase hex.
func Valid(s string) bool {
	h, ok := strings.CutPrefix(s, Prefix)
	return ok && len(h) == sha256.Size*2 && strings.Trim(h, "0123456789abcdef") == ""
}

// Of is the digest of b.
func Of(b []byte) string {
	sum := sha256.Sum256(b)
	return Prefix + hex.EncodeToString(sum[:])
}

// Hex is d without its algorithm prefix: everything after the first ':'.
func Hex(d string) string {
	_, h, ok := strings.Cut(d, ":")
	if !ok {
		return d
	}
	return h
}

// ShortLen is how many hex characters [Short] keeps.
const ShortLen = 12

// Short is d cut to its algorithm and first 12 hex characters with an
// ellipsis, so sha256:0123456789abcdef... reads sha256:0123456789ab…; a
// digest already that short, or text with no algorithm, stays as it is.
func Short(d string) string {
	if algo, h, ok := strings.Cut(d, ":"); ok && len(h) > ShortLen {
		return algo + ":" + h[:ShortLen] + "…"
	}
	return d
}
