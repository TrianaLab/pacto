package adapterkit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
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
		h.Write(pinnedRef.ReplaceAll(files[p], []byte("$5")))
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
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
