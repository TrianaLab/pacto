package producerpkg

import (
	"context"

	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v4/pkg/xpkg"
)

// DroppedInUse is xpkg.DroppedInUse for the package pkg (pinned), pulled
// with r's keychain only when the Configuration owns a Composition.
func (r *Reader) DroppedInUse(ctx context.Context, dyn dynamic.Interface, configuration, pkg string) ([]string, error) {
	return xpkg.DroppedInUse(ctx, dyn, configuration, func(ctx context.Context) ([]string, error) {
		return xpkg.Compositions(ctx, pkg, r.Insecure, r.Keychain)
	})
}
