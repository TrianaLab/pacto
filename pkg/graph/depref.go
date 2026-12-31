package graph

import (
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// Scheme represents the type of a dependency reference.
type Scheme int

const (
	// SchemeLocal indicates a local filesystem reference (no scheme or file://).
	SchemeLocal Scheme = iota
	// SchemeOCI indicates an OCI registry reference (oci://).
	SchemeOCI
)

// String returns the scheme as a human-readable string.
func (s Scheme) String() string {
	switch s {
	case SchemeOCI:
		return "oci"
	case SchemeLocal:
		return "local"
	default:
		return "unknown"
	}
}

const (
	ociPrefix  = contract.OCIScheme
	filePrefix = "file://"
)

// DependencyRef is a parsed, normalized dependency reference.
type DependencyRef struct {
	Scheme   Scheme
	Location string // Registry ref (OCI) or filesystem path (local)
	Original string // Original unparsed reference
}

// ParseDependencyRef parses a raw dependency reference string into a
// structured DependencyRef. The scheme is detected as follows:
//   - "oci://" prefix → OCI registry reference
//   - "file://" prefix → local filesystem reference
//   - no scheme → local filesystem reference
func ParseDependencyRef(raw string) DependencyRef {
	if loc, ok := strings.CutPrefix(raw, ociPrefix); ok {
		return DependencyRef{
			Scheme:   SchemeOCI,
			Location: loc,
			Original: raw,
		}
	}
	if loc, ok := strings.CutPrefix(raw, filePrefix); ok {
		return DependencyRef{
			Scheme:   SchemeLocal,
			Location: loc,
			Original: raw,
		}
	}
	return DependencyRef{
		Scheme:   SchemeLocal,
		Location: raw,
		Original: raw,
	}
}

// IsLocal reports whether the reference points to the local filesystem.
func (r DependencyRef) IsLocal() bool {
	return r.Scheme == SchemeLocal
}

// IsOCI reports whether the reference points to an OCI registry.
func (r DependencyRef) IsOCI() bool {
	return r.Scheme == SchemeOCI
}

// LocalRef is one reference of a contract that names a local path: Path
// is its field (dependencies[orders], configurations[db] or policies[0])
// and Ref the reference as written.
type LocalRef struct {
	Path, Ref string
}

// LocalRefs are every local reference of c: its dependencies, then its
// configurations, then its policies. pacto publish refuses each, so the
// one rule both publish and pacto_check read is here (cold test 9, C25).
func LocalRefs(c *contract.Contract) []LocalRef {
	var out []LocalRef
	local := func(ref string) bool { return ref != "" && ParseDependencyRef(ref).IsLocal() }
	for _, d := range c.Dependencies {
		if local(d.Ref) {
			out = append(out, LocalRef{Path: "dependencies[" + d.Name + "]", Ref: d.Ref})
		}
	}
	for _, cfg := range c.Configurations {
		if local(cfg.Ref) {
			out = append(out, LocalRef{Path: "configurations[" + cfg.Name + "]", Ref: cfg.Ref})
		}
	}
	for i, p := range c.Policies {
		if local(p.Ref) {
			out = append(out, LocalRef{Path: "policies[" + strconv.Itoa(i) + "]", Ref: p.Ref})
		}
	}
	return out
}
