package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"k8s.io/client-go/rest"
)

// maxLogBytes bounds one pod's log read.
const maxLogBytes = 1 << 20

// logTimeout bounds one pod's log read.
const logTimeout = 30 * time.Second

// podLogReader reads a pod's newest lines through its log subresource with
// cfg, the caller's own credentials: the dynamic client decodes JSON only,
// and a log is plain text.
func podLogReader(cfg *rest.Config) func(ctx context.Context, ns, pod string, tail int) (string, error) {
	return func(ctx context.Context, ns, pod string, tail int) (string, error) {
		hc, err := rest.HTTPClientFor(cfg)
		if err != nil {
			return "", err
		}
		ctx, cancel := context.WithTimeout(ctx, logTimeout)
		defer cancel()
		u := strings.TrimRight(cfg.Host, "/") + "/api/v1/namespaces/" + url.PathEscape(ns) + "/pods/" + url.PathEscape(pod) + "/log?tailLines=" + fmt.Sprint(tail)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return "", err
		}
		res, err := hc.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(io.LimitReader(res.Body, maxLogBytes))
		if err != nil {
			return "", err
		}
		if res.StatusCode != http.StatusOK {
			return "", fmt.Errorf("reading the log of %s: %s", pod, res.Status)
		}
		return string(b), nil
	}
}
