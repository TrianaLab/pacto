package evidenceingest

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/boundio"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
)

// ProvisionedReader reads the provisioning reports of the Evidence Servers at
// urls from their targets projections, for a delivery plan: the promoter and
// every client that plans, so all plan one provision alike. A server it
// cannot read, or one that reads in part, says why: the reports are then
// unread or partial, never a complete empty answer. nil for no url.
func ProvisionedReader(c *http.Client, urls ...string) func(ctx context.Context) ([]fleet.RawProvisioning, string) {
	return provisionedReader(urls, func(ctx context.Context, url string) ([]fleet.RawProvisioning, string) {
		return readProvisioned(ctx, c, url)
	})
}

// VerifiedProvisionedReader is ProvisionedReader that takes no server's word:
// it reads the signed envelopes of the reports of the Evidence Servers at
// urls (ReportsPath) and accepts each as an Evidence Server would, under the
// trust store trust loads at every read and the contracts resolver resolves,
// so the identity a report names is its signed contract's. A report that does
// not verify or is not accepted here is ignored: an unsigned field, or a
// server saying a report verified, never makes one.
func VerifiedProvisionedReader(c *http.Client, trust func() (evidenceenvelope.TrustStore, error), resolver ContractResolver,
	urls ...string) func(ctx context.Context) ([]fleet.RawProvisioning, string) {
	return provisionedReader(urls, func(ctx context.Context, url string) ([]fleet.RawProvisioning, string) {
		ts, err := trust()
		if err != nil {
			return nil, "the evidence trust could not be read (" + err.Error() + "), so the reports of " + url + " are unread"
		}
		return readVerified(ctx, c, NewAcceptor(ts, resolver, acceptAll{}, nil), url)
	})
}

// provisionedReader reads the provisioning reports of every url with read,
// nil for no url.
func provisionedReader(urls []string, read func(ctx context.Context, url string) ([]fleet.RawProvisioning, string)) func(ctx context.Context) ([]fleet.RawProvisioning, string) {
	if len(urls) == 0 {
		return nil
	}
	return func(ctx context.Context) ([]fleet.RawProvisioning, string) {
		var raws []fleet.RawProvisioning
		var why []string
		for _, url := range urls {
			r, w := read(ctx, url)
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

// readVerified reads the signed reports of the Evidence Server at url and
// keeps the provisioning ones a accepts, projected as the server projects
// them, and why they are unread or partial.
// ponytail: every read resolves each report's contract again; cache by
// digest if the registry calls show.
func readVerified(ctx context.Context, c *http.Client, a *Acceptor, url string) ([]fleet.RawProvisioning, string) {
	data, err := getTargets(ctx, c, strings.TrimRight(url, "/")+ReportsPath)
	if err != nil {
		return nil, "the Evidence Server " + url + " could not be read (" + refusal.Cause(ctx, err) + ")"
	}
	var body ReportsResponse
	if err := strictjson.Decode(bytes.NewReader(data), &body); err != nil {
		return nil, "the Evidence Server " + url + " answered what Pacto cannot read (" + refusal.Cause(ctx, err) + ")"
	}
	var out TargetsResponse
	for _, env := range body.Envelopes {
		// Only a resource report projects as one, whatever the server sent.
		if !isResourceReport(env.EvidenceSet) || evidenceenvelope.Verify(env, a.trust, a.now()) != nil {
			continue
		}
		if rec, err := a.accept(ctx, env); err == nil {
			appendResourceReports(&out, rec, len(env.EvidenceSet.Observations))
		}
	}
	_, why := targetsDegraded(TargetsResponse{Health: body.Health, Truncated: body.Truncated})
	return provisioningRecords(out.Provisioning), why
}

// acceptAll is the Store of a reader that verifies reports another server
// stored: it holds nothing, so every subject the trust allows is read.
type acceptAll struct{}

func (acceptAll) AuthorizeSubject(string) error        { return nil }
func (acceptAll) Commit(context.Context, Record) error { return nil }
func (acceptAll) List(context.Context) ListResult      { return ListResult{} }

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
