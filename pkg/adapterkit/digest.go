package adapterkit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// pinnedRef is an OCI reference pinned by digest, with or without its
// scheme and tag. ponytail: the tag is unbounded here (a reference only
// ever names a valid one), so the pattern stays shallow for the WASM demo.
var pinnedRef = regexp.MustCompile(`(oci://)?[a-z0-9.-]+(:[0-9]+)?(/[a-z0-9._-]+)+(:[A-Za-z0-9_][A-Za-z0-9._-]*)?(@sha256:[a-f0-9]{64})`)

// CanonicalDigest is the digest of files, by path, with every OCI
// reference pinned by digest reduced to @sha256:<hex>: a registry rewrite
// of the references (a catalog import) keeps it, any other change moves
// it. A conformance proof names an adapter by it.
func CanonicalDigest(files map[string][]byte) string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		h.Write([]byte(p))
		h.Write([]byte{0})
		h.Write(unpinned(files[p]))
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// unpinned is pinnedRef.ReplaceAll(b, "$5"), run only on the runs of characters a reference is made of that hold
// "@sha256:": a match never spans another character and always holds it, so the answer is the same, and the pattern no
// longer backtracks at every lowercase run of a whole file (the costliest step of the WASM demo's boot).
func unpinned(b []byte) []byte {
	sha := []byte("@sha256:")
	if !bytes.Contains(b, sha) {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		j := i
		for j < len(b) && refByte(b[j]) {
			j++
		}
		if j == i {
			out = append(out, b[i])
			i++
			continue
		}
		if tok := b[i:j]; bytes.Contains(tok, sha) {
			out = append(out, pinnedRef.ReplaceAll(tok, []byte("$5"))...)
		} else {
			out = append(out, tok...)
		}
		i = j
	}
	return out
}

// refByte reports whether c can stand in a reference pinnedRef matches.
func refByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("._-:/@", c) >= 0
}

// CoreDigest is the canonical digest of what every adapter of iface
// honours: its core schema, its interface block (outputs, conditions,
// ceiling), its guarantees (state, readiness claims, interfaces) and its
// conformance fixtures; its docs and anything else are left out, so a
// docs fix keeps every adapter's proof.
func CoreDigest(iface Bundle) string {
	c := iface.Contract
	if c == nil {
		return ""
	}
	guarantees, _ := json.Marshal(struct {
		Interface  *contract.CanonicalInterface `json:"interface"`
		State      *contract.State              `json:"state"`
		Claims     []contract.ReadinessClaim    `json:"claims"`
		Interfaces []contract.Interface         `json:"interfaces"`
	}{c.Interface, c.State, claims(c), c.Interfaces})
	files := map[string][]byte{"guarantees.json": guarantees}
	if p := c.SchemaOf(contract.CoreConfiguration); p != "" {
		files[p] = iface.Files[p]
	}
	for p, b := range iface.Files {
		if strings.HasPrefix(p, "conformance/") {
			files[p] = b
		}
	}
	return CanonicalDigest(files)
}

// claims are c's readiness claims: its expiry and history are no guarantee.
func claims(c *contract.Contract) []contract.ReadinessClaim {
	if c.Readiness == nil {
		return nil
	}
	return c.Readiness.Claims
}
