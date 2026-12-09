package schemax

import "strings"

// privileged is the path classes of a field that grants access, as
// patterns over dotted paths: a leading "*." matches any segments before
// the rest (none included) and a trailing "*" anything after it.
var privileged = []string{
	"*.serviceAccount*", "*.iam*", "*.policy*", "*.role*", "*.rbac*", "*.securityContext*", "*.hostNetwork", "*.hostPath*",
	"*.privileged", "*.capabilities*", "*.service.type", "*.ingressClassName", "*.loadBalancer*",
	// Pod fields that reach the node or the API like hostNetwork, and the
	// metadata maps whose keys grant (a role ARN annotation, a Pod Security
	// or NetworkPolicy label).
	"*.hostPID", "*.hostIPC", "*.automountServiceAccountToken", "*.annotations*", "*.labels*",
	// What a provider-kubernetes Object composes: a parameter that picks the
	// wrapped manifest's kind or namespace picks what Pacto creates and where.
	"*.manifest.kind", "*.manifest.apiVersion", "*.manifest.metadata.namespace",
}

// Privileged is whether the field at path grants access: it matches one of
// the privileged classes or a pattern of extra, the list a producer ships.
// Case is ignored and an index or bracketed key reads as a segment.
func Privileged(path string, extra []string) bool {
	p := strings.ToLower(strings.NewReplacer("[", ".", "]", "").Replace(path))
	for _, pat := range append(privileged[:len(privileged):len(privileged)], extra...) {
		if matchPath(p, strings.ToLower(pat)) {
			return true
		}
	}
	return false
}

// matchPath is whether the dotted path p matches pat.
// ponytail: prefix and suffix wildcards only; a "*" inside a pattern is
// literal, as no class needs one.
func matchPath(p, pat string) bool {
	rest, anyPrefix := strings.CutPrefix(pat, "*.")
	rest, anySuffix := strings.CutSuffix(rest, "*")
	for {
		if anySuffix && strings.HasPrefix(p, rest) || p == rest {
			return true
		}
		_, after, more := strings.Cut(p, ".")
		if !anyPrefix || !more {
			return false
		}
		p = after
	}
}
