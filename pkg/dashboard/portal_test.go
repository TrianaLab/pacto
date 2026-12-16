package dashboard

import (
	"strings"
	"testing"
)

// A configured portal reaches the frontend as one name and one URL template;
// an unconfigured one is left out, so no page links anywhere.
func TestCapabilitiesPortal(t *testing.T) {
	if got := capabilitiesOf(t, Options{}).Body.Portal; got != nil {
		t.Errorf("no portal configured, capabilities say %+v", got)
	}
	p := &Portal{Name: "Catalog", EntityURL: "https://catalog.example/{kind}/{namespace}/{name}"}
	if got := capabilitiesOf(t, Options{Portal: p}).Body.Portal; got == nil || *got != *p {
		t.Errorf("portal = %+v, want %+v", got, p)
	}
}

// The template is checked once, at start: a placeholder the dashboard cannot
// fill would send every reader to a broken page.
func TestPortalTemplatePlaceholders(t *testing.T) {
	ok := []Portal{{}, {Name: "Catalog", EntityURL: "https://catalog.example/catalog/{namespace}/{kind}/{name}?owner={owner}&k={key}"},
		{Name: "Portal", EntityURL: "http://portal.local/entities"}}
	for _, p := range ok {
		if err := CheckPortal(p); err != nil {
			t.Errorf("CheckPortal(%+v) = %v", p, err)
		}
	}
	bad := map[string]Portal{
		"unknown placeholder {team}":  {Name: "Catalog", EntityURL: "https://catalog.example/{team}/{name}"},
		"unknown placeholder {}":      {Name: "Catalog", EntityURL: "https://catalog.example/{}"},
		"needs --portal-name":         {EntityURL: "https://catalog.example/{name}"},
		"needs --portal-entity-url":   {Name: "Catalog"},
		"absolute http or https URL":  {Name: "Catalog", EntityURL: "javascript:alert(1)//{name}"},
		"absolute http or https URL ": {Name: "Catalog", EntityURL: "/relative/{name}"},
	}
	for want, p := range bad {
		err := CheckPortal(p)
		if err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("CheckPortal(%+v) = %v, want %q", p, err, want)
		}
	}
}
