package dashboard

import (
	"fmt"
	"net/url"
	"regexp"
)

// Portal is the organization's own portal each entity page links to: its name,
// as in Open in <name>, and one URL template the frontend fills per entity.
type Portal struct {
	Name      string `json:"name" doc:"The portal's name, as in Open in <name>"`
	EntityURL string `json:"entityURL" doc:"The portal's entity page as a URL template with the placeholders {kind}, {key}, {name}, {namespace} and {owner}, each filled URL-encoded; a page whose entity leaves a used placeholder empty shows no link"`
}

var (
	portalPlaceholder  = regexp.MustCompile(`\{[^{}]*\}`)
	portalPlaceholders = map[string]bool{"{kind}": true, "{key}": true, "{name}": true, "{namespace}": true, "{owner}": true}
)

// CheckPortal refuses, at start, a portal whose links could not work: a name
// without a template or the reverse, a placeholder the dashboard cannot fill,
// or a template that is no absolute http(s) URL once filled.
func CheckPortal(p Portal) error {
	switch {
	case p.Name == "" && p.EntityURL == "":
		return nil
	case p.Name == "":
		return fmt.Errorf("--portal-entity-url needs --portal-name, the name entity pages show as Open in <name>")
	case p.EntityURL == "":
		return fmt.Errorf("--portal-name needs --portal-entity-url, the URL template entity pages link to")
	}
	for _, ph := range portalPlaceholder.FindAllString(p.EntityURL, -1) {
		if !portalPlaceholders[ph] {
			return fmt.Errorf("--portal-entity-url: unknown placeholder %s; use {kind}, {key}, {name}, {namespace} or {owner}", ph)
		}
	}
	u, err := url.Parse(portalPlaceholder.ReplaceAllString(p.EntityURL, "x"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("--portal-entity-url must be an absolute http or https URL, got %q", p.EntityURL)
	}
	return nil
}
