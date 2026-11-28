package dashboard

import (
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// The credentials internal/authn's guard middleware checks, declared in the
// API document so a client reads what a state-changing route needs.
// internal/authn's tests hold the names to the guard's own and send every
// declared route through it.
const (
	SecuritySession = "session"
	SecurityLaunch  = "launch"
	SecurityCSRF    = "csrf"
)

func securitySchemes() map[string]*huma.SecurityScheme {
	return map[string]*huma.SecurityScheme{
		SecuritySession: {Type: "apiKey", In: "cookie", Name: "__Host-pacto-session",
			Description: "A shared dashboard's sign-in session (OIDC or a pasted Kubernetes token). A shared dashboard answers every /api route but /api/session, and /metrics, only with it."},
		SecurityLaunch: {Type: "apiKey", In: "cookie", Name: "pacto-launch",
			Description: "A local dashboard's per-launch token, set from the URL pacto dashboard prints. A local dashboard answers /api/delivery routes only with it, and only on a loopback address."},
		SecurityCSRF: {Type: "apiKey", In: "header", Name: "X-Pacto-CSRF",
			Description: "The session's CSRF token. A state-changing request that carries a session or launch cookie also needs it and a same-origin Origin header."},
	}
}

// declareSecurity sets the security requirement of every state-changing
// operation: a session with its CSRF token on a shared dashboard; a launch
// token with its CSRF token on a local one for delivery routes. A local or
// open dashboard answers the other state-changing routes without sign-in
// (the empty requirement).
func declareSecurity(api huma.API) {
	for path, item := range api.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			op.Security = []map[string][]string{{SecuritySession: {}, SecurityCSRF: {}}}
			if strings.HasPrefix(path, "/api/delivery/") {
				op.Security = append(op.Security, map[string][]string{SecurityLaunch: {}, SecurityCSRF: {}})
			} else {
				op.Security = append(op.Security, map[string][]string{})
			}
		}
	}
}
