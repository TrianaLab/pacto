package dashboard

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/semver"
)

// versionOrderInput is the versions a page orders.
type versionOrderInput struct {
	Body struct {
		Versions []string `json:"versions" maxItems:"1000" doc:"The versions to order, as published (a leading v kept)"`
	}
}

// VersionOrder is the versions in semver precedence, newest first.
type VersionOrder struct {
	Versions []string `json:"versions" doc:"Each distinct version that is semver, newest first by semver precedence (a prerelease before its release); a version that is not semver is left out, so its order is unknown"`
	// Accepts is semver.Widen with no range (R15-fields): the range a
	// dependency that pins the version accepts, so the builder writes the
	// server's range, never one it builds.
	Accepts map[string]string `json:"accepts,omitempty" doc:"For each version in versions, the range a dependency that pins it accepts: its major (^2.0.0 for 2.3.1)"`
}

type versionOrderOutput struct{ Body VersionOrder }

// registerVersionOrder serves the one semver order (pkg/semver, what the
// CLI's resolver and every fleet read sort by), so no page compares two
// versions itself (R15-fields): which version is newer, the oldest one a
// service runs, a draft's base behind the newest and the versions a
// delivery carries all read this order.
func (s *Server) registerVersionOrder(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "version-order", Method: http.MethodPost, Path: "/api/versions/order", Tags: []string{"Fleet"},
		Summary:     "Order versions by semver",
		Description: "Orders versions by semver precedence, newest first, the order every Pacto read uses, with the range a dependency that pins each accepts. A version that is not semver is left out. Writes nothing.",
	}, func(_ context.Context, in *versionOrderInput) (*versionOrderOutput, error) {
		out, accepts := []string{}, map[string]string{}
		for _, v := range semver.Filter(in.Body.Versions) {
			if !slices.Contains(out, v) {
				out = append(out, v)
				accepts[v] = semver.Widen("", v)
			}
		}
		return &versionOrderOutput{Body: VersionOrder{Versions: out, Accepts: accepts}}, nil
	})
}
