package evidenceingest

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/boundio"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// ProvisionedReader reads the provisioning reports of the Evidence Servers at
// urls from their targets projections, for a delivery plan: the promoter and
// every client that plans, so all plan one provision alike. A server it
// cannot read, or one that reads in part, says why: the reports are then
// unread or partial, never a complete empty answer. nil for no url.
func ProvisionedReader(c *http.Client, urls ...string) func(ctx context.Context) ([]fleet.RawProvisioning, string) {
	if len(urls) == 0 {
		return nil
	}
	return func(ctx context.Context) ([]fleet.RawProvisioning, string) {
		var raws []fleet.RawProvisioning
		var why []string
		for _, url := range urls {
			r, w := readProvisioned(ctx, c, url)
			raws = append(raws, r...)
			if w != "" {
				why = append(why, w)
			}
		}
		return raws, strings.Join(why, "; ")
	}
}

// readProvisioned reads the provisioning reports of the Evidence Server at
// url, and why they are unread or partial.
func readProvisioned(ctx context.Context, c *http.Client, url string) ([]fleet.RawProvisioning, string) {
	data, err := getTargets(ctx, c, strings.TrimRight(url, "/")+TargetsPath)
	if err != nil {
		return nil, "the Evidence Server " + url + " could not be read (" + refusal.Cause(ctx, err) + ")"
	}
	col, err := TargetsCollection("evidence", data)
	if err != nil {
		return nil, "the Evidence Server " + url + " answered what Pacto cannot read (" + refusal.Cause(ctx, err) + ")"
	}
	why := make([]string, 0, len(col.Limitations))
	for _, l := range col.Limitations {
		why = append(why, l.Message)
	}
	return col.Provisioning, strings.Join(why, "; ")
}

// getTargets GETs u and returns its body, bounded by MaxTargetsBodyBytes;
// any status but 200 is an error.
func getTargets(ctx context.Context, c *http.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return boundio.ReadAll(resp.Body, MaxTargetsBodyBytes)
}
