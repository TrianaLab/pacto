package catalogsrc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
)

// TestRetryTransientRetriesOnlyNetworkErrors: a TLS handshake timeout
// pulling a function is retried and the second attempt's output answers;
// a render error, or a renderer that cannot run, fails at once.
func TestRetryTransientRetriesOnlyNetworkErrors(t *testing.T) {
	t.Parallel()
	waits := []time.Duration{0, 0}
	for _, tc := range []struct {
		name      string
		first     error
		wantCalls int
		wantErr   bool
	}{
		{"transient", errors.New("crossplane render: exit status 1\ncannot pull xpkg.crossplane.io/crossplane-contrib/function-auto-ready: net/http: TLS handshake timeout"), 2, false},
		{"network name drawn twice", errors.New(`crossplane render: exit status 1
crossplane: error: cannot create Docker network for rendering: cannot create Docker network "crossplane-render-9kk7cj59": Error response from daemon: network with name crossplane-render-9kk7cj59 already exists`), 2, false},
		{"pull deadline", errors.New(`crossplane render: exit status 1
crossplane: error: cannot render composite resource: crossplane internal render in Docker returned error with output: : failed to read image pull output for "xpkg.crossplane.io/crossplane/crossplane:stable": context deadline exceeded`), 2, false},
		{"render error", errors.New("crossplane render: exit status 1\ncannot render composite resource: validation failed"), 1, true},
		{"unavailable", adapterkit.ErrRendererUnavailable, 1, true},
	} {
		calls := 0
		run := retryTransient(func(context.Context, ...string) ([]byte, error) {
			calls++
			if calls == 1 {
				return nil, tc.first
			}
			return []byte("ok"), nil
		}, waits)
		out, err := run(t.Context(), "render")
		if calls != tc.wantCalls || (err != nil) != tc.wantErr || (!tc.wantErr && string(out) != "ok") {
			t.Errorf("%s: %d calls, out %q, err %v", tc.name, calls, out, err)
		}
	}
	calls := 0
	_, err := retryTransient(func(context.Context, ...string) ([]byte, error) {
		calls++
		return nil, errors.New("read: connection reset by peer")
	}, waits)(t.Context(), "render")
	if calls != len(waits)+1 || err == nil {
		t.Errorf("always transient: %d calls, err %v; want %d calls and the error", calls, err, len(waits)+1)
	}
}
