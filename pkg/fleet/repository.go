package fleet

import "strings"

// RepositoryKey is a repository URL in one comparable form: no scheme, no
// .git suffix, no trailing slash and a lowercase host. The path keeps its
// case.
func RepositoryKey(url string) string {
	s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://"), "/")
	s = strings.TrimSuffix(s, ".git")
	host, rest, ok := strings.Cut(s, "/")
	if !ok {
		return strings.ToLower(s)
	}
	return strings.ToLower(host) + "/" + rest
}
