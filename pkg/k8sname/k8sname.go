// Package k8sname holds the RFC 1123 name rules Kubernetes applies to object
// names, which Pacto also uses for its own slugs (service names, business
// domains, provider slugs).
package k8sname

import "regexp"

// The RFC 1123 bounds.
const (
	MaxLabel     = 63
	maxSubdomain = 253
)

// LabelPattern is the shape of an RFC 1123 label, its length aside (at most
// MaxLabel): the pattern a schema field holding one states.
const LabelPattern = `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`

var (
	labelRE     = regexp.MustCompile(LabelPattern)
	subdomainRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)
)

// Label reports whether s is an RFC 1123 label: at most 63 lowercase
// alphanumerics or '-', starting and ending with an alphanumeric.
func Label(s string) bool { return len(s) <= MaxLabel && labelRE.MatchString(s) }

// Subdomain reports whether s is an RFC 1123 subdomain: dot-separated labels,
// at most 253 characters in all.
func Subdomain(s string) bool { return len(s) <= maxSubdomain && subdomainRE.MatchString(s) }
