/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package detection

import (
	"fmt"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// ParseProfile reads the --profile and --scope values the chart rendered: one
// write level (observe, govern or platform; empty is govern) and the scope
// (cluster or namespace; empty is cluster). It answers the level, and
// namespace beside it under scope namespace, as the installation advertises
// its profile. The old names fail with their new spelling, as the chart
// refuses them.
func ParseProfile(level, scope string) ([]string, error) {
	level = strings.TrimSpace(level)
	switch level {
	case "":
		level = "govern"
	case "observe", "govern", "platform":
	case "default":
		return nil, fmt.Errorf("profile default is now govern: set --profile=govern")
	case "hardened":
		return nil, fmt.Errorf("profile hardened is now scope namespace: set --scope=namespace")
	default:
		return nil, fmt.Errorf("profile takes observe, govern or platform: got %s", level)
	}
	switch strings.TrimSpace(scope) {
	case "", "cluster":
		return []string{level}, nil
	case fleet.ScopeNamespace:
		return []string{level, fleet.ScopeNamespace}, nil
	}
	return nil, fmt.Errorf("scope takes cluster or namespace: got %s", scope)
}
