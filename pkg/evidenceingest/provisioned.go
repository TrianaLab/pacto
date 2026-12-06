package evidenceingest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// ProvisionedReader reads the provisioning reports of the Evidence Server at
// url from its targets projection, for a delivery plan: the promoter and every
// client that plans, so both plan one provision alike. A server it cannot
// read, or one that reads in part, says why: the reports are then unread or
// partial, never a complete empty answer.
func ProvisionedReader(url string, c *http.Client) func(ctx context.Context) ([]fleet.RawProvisioning, string) {
	return func(ctx context.Context) ([]fleet.RawProvisioning, string) {
		data, err := getTargets(ctx, c, strings.TrimRight(url, "/")+TargetsPath)
		if err != nil {
			return nil, "the Evidence Server " + url + " could not be read (" + err.Error() + ")"
		}
		col, err := TargetsCollection("evidence", data)
		if err != nil {
			return nil, "the Evidence Server " + url + " answered what Pacto cannot read (" + err.Error() + ")"
		}
		why := make([]string, 0, len(col.Limitations))
		for _, l := range col.Limitations {
			why = append(why, l.Message)
		}
		return col.Provisioning, strings.Join(why, "; ")
	}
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
	return io.ReadAll(io.LimitReader(resp.Body, MaxTargetsBodyBytes))
}
