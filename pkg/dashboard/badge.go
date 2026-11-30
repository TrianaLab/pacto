package dashboard

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// ParseBadgeOptIn reads the badge setting: each entry is team:<name>,
// dri:<name> or service:<name>. It returns who is opted in, asked with a
// service's owner key (empty when no declared or attested owner is its only
// one) and its service key.
func ParseBadgeOptIn(entries []string) (func(ownerKey, service string) bool, error) {
	owners, services := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		if name, ok := strings.CutPrefix(e, "service:"); ok && name != "" && strings.TrimSpace(name) == name {
			services[name] = true
			continue
		}
		k, err := contract.ParseOwnerKey(e)
		if err != nil || strings.TrimSpace(k.Value) != k.Value {
			return nil, fmt.Errorf("badge entry %q: want team:<name>, dri:<name> or service:<name>", e)
		}
		owners[e] = true
	}
	return func(ownerKey, service string) bool { return owners[ownerKey] || services[service] }, nil
}

// registerBadges serves GET /badge/{service}/{metric}.svg when Badges opts
// anyone in; a setting that does not parse serves none (the CLI refuses it
// at start).
func (s *Server) registerBadges(mux *http.ServeMux) {
	optedIn, err := ParseBadgeOptIn(s.opts.Badges)
	if err != nil || len(s.opts.Badges) == 0 {
		return
	}
	mux.HandleFunc("GET /badge/{service}/{file}", func(w http.ResponseWriter, r *http.Request) {
		s.badge(w, r, optedIn)
	})
}

// badge answers one badge from the caller's view. Every name the view cannot
// show, or that is not opted in, gets the same 404; a fleet that is not
// available gets the same 503 for every name.
func (s *Server) badge(w http.ResponseWriter, r *http.Request, optedIn func(string, string) bool) {
	w.Header().Set("Cache-Control", "no-store")
	q, err := s.opts.Fleet(r.Context())
	if err == nil && q == nil {
		err = errors.New("no snapshot was published")
	}
	if err == nil {
		q, err = s.view(r.Context(), q)
	}
	if err != nil {
		http.Error(w, "badges are not available yet", http.StatusServiceUnavailable)
		return
	}
	metric, svg := strings.CutSuffix(r.PathValue("file"), ".svg")
	v, ok := q.Badge(r.PathValue("service"), metric, optedIn)
	if !ok || !svg {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/svg+xml")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	_, _ = w.Write(renderBadge(v))
}

// badgeFill is the colour of each tone; unknown is grey, never green.
var badgeFill = map[string]string{
	fleet.BadgeToneOK:      "#2e7d32",
	fleet.BadgeToneErr:     "#c62828",
	fleet.BadgeToneNeutral: "#3f5873",
	fleet.BadgeToneUnknown: "#6b6b6b",
}

// renderBadge is v as a flat two-part SVG badge whose title and aria-label
// hold the reason in words.
func renderBadge(v fleet.BadgeValue) []byte {
	// ponytail: 7px per character of 11px Verdana is close enough for these short words.
	lw, rw := 10+7*len(v.Text), 10+7*len(v.Word)
	label := html.EscapeString(v.Text + ": " + v.Word + ", " + v.Reason)
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s">`+
		`<title>%s</title>`+
		`<rect width="%d" height="20" fill="#555"/><rect x="%d" width="%d" height="20" fill="%s"/>`+
		`<g fill="#fff" font-family="Verdana,DejaVu Sans,sans-serif" font-size="11" text-anchor="middle">`+
		`<text x="%d" y="14">%s</text><text x="%d" y="14">%s</text></g></svg>`,
		lw+rw, label, label, lw, lw, rw, badgeFill[v.Tone],
		lw/2, html.EscapeString(v.Text), lw+rw/2, html.EscapeString(v.Word))
}
