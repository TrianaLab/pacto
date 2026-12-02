package dashboard

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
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

// badgeOptIn is who the Badges setting opts in, nil when it opts nobody in
// or does not parse (the CLI refuses it at start).
func (s *Server) badgeOptIn() func(ownerKey, service string) bool {
	optedIn, err := ParseBadgeOptIn(s.opts.Badges)
	if err != nil || len(s.opts.Badges) == 0 {
		return nil
	}
	return optedIn
}

// registerBadges serves GET /badge/{service}/{metric}.svg when Badges opts
// anyone in.
func (s *Server) registerBadges(mux *http.ServeMux) {
	optedIn := s.badgeOptIn()
	if optedIn == nil {
		return
	}
	mux.HandleFunc("GET /badge/{service}/{file}", func(w http.ResponseWriter, r *http.Request) {
		s.badge(w, r, optedIn)
	})
}

// badgeRefusal writes one of the two constant refusals: the same status,
// headers and body for every name, so a badge never tells a hidden service
// from a missing one.
func badgeRefusal(w http.ResponseWriter, status int) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if status == http.StatusNotFound {
		_, _ = io.WriteString(w, "no such badge\n")
		return
	}
	_, _ = io.WriteString(w, "badges are not available yet\n")
}

// badge answers one badge from the caller's view, with the CI run records
// that view may see. Every name the view cannot show, or that is not opted
// in, gets the same 404; a fleet, view or run-record read that fails gets
// the same 503 for every name, and never falls back to the whole fleet.
func (s *Server) badge(w http.ResponseWriter, r *http.Request, optedIn func(string, string) bool) {
	ctx := r.Context()
	q, err := s.opts.Fleet(ctx)
	if err == nil && q == nil {
		err = errors.New("no snapshot was published")
	}
	if err == nil {
		q, err = s.view(ctx, q)
	}
	if err == nil {
		q, err = s.withRuns(ctx, q)
	}
	if err != nil {
		badgeRefusal(w, http.StatusServiceUnavailable)
		return
	}
	metric, svg := strings.CutSuffix(r.PathValue("file"), ".svg")
	v, ok := q.Badge(r.PathValue("service"), metric, optedIn)
	if !ok || !svg {
		badgeRefusal(w, http.StatusNotFound)
		return
	}
	body := renderBadge(v.Text, v.Word, v.Tone, v.Reason)
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	h := w.Header()
	// An open host shows the whole fleet to anyone, so a shared cache may
	// keep its badges; any other answer depends on who asks.
	cache := "private, max-age=60, must-revalidate"
	if s.authSummary(ctx).Mode == "open" {
		cache = "public, max-age=60, must-revalidate"
	}
	h.Set("Cache-Control", cache)
	h.Set("Vary", "Cookie")
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "image/svg+xml")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}

// badgeFill is the colour of each tone, each with at least 4.5:1 contrast
// under white text; unknown is grey, never green.
var badgeFill = map[string]string{
	fleet.BadgeToneOK:      "#1a7f37",
	fleet.BadgeToneErr:     "#cf222e",
	fleet.BadgeToneNeutral: "#0969da",
	fleet.BadgeToneUnknown: "#57606a",
}

// renderBadge is a flat two-segment SVG badge, label on the left and value
// on the right in the colour of tone, whose title and aria-label hold the
// reason in words.
func renderBadge(label, value, tone, reason string) []byte {
	// ponytail: 7px per character of 11px Verdana, no font metrics; widen when labels get long.
	lw, rw := 10+7*len(label), 10+7*len(value)
	title := html.EscapeString(label + ": " + value + ", " + reason)
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s">`+
		`<title>%s</title>`+
		`<rect width="%d" height="20" fill="#555"/><rect x="%d" width="%d" height="20" fill="%s"/>`+
		`<g fill="#fff" font-family="Verdana,DejaVu Sans,sans-serif" font-size="11" text-anchor="middle">`+
		`<text x="%d" y="14">%s</text><text x="%d" y="14">%s</text></g></svg>`,
		lw+rw, title, title, lw, lw, rw, badgeFill[tone],
		lw/2, html.EscapeString(label), lw+rw/2, html.EscapeString(value))
}
