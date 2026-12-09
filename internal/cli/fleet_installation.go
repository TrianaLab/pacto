package cli

import (
	"cmp"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// installationFlagHelp is the --installation help of fleet search, get,
// graph and explain (A5).
const installationFlagHelp = "read one child installation this one reads (fleet status lists them): its services by domain, with its asOf and completeness"

// fleetInstallation answers a fleet command's --installation: one child
// installation's services by domain. detail marks a graph or an explain,
// which the parent answers partial (it reads a child service's status only).
func fleetInstallation(cmd *cobra.Command, q *fleet.Query, iq fleet.InstallationQuery, detail bool, format string) error {
	key := iq
	key.Offset, key.Limit = 0, 0
	p, offset, limit, err := cliPage(cmd, q, key, iq.Offset, iq.Limit)
	if err != nil {
		return err
	}
	iq.Offset, iq.Limit = offset, limit
	read := q.Installations
	if detail {
		read = q.InstallationDetail
	}
	res, err := read(iq)
	if err != nil {
		return err
	}
	if format == "json" {
		return printJSON(cmd, p.answer(res, offset+cmp.Or(limit, fleet.DefaultSearchLimit), res.More))
	}
	w := cmd.OutOrStdout()
	for _, g := range res.Items {
		_, _ = fmt.Fprintf(w, "installation %s: %s, %d service(s)", g.Name, g.Completeness, g.Total)
		if g.AsOf != nil {
			_, _ = fmt.Fprintf(w, ", as of %s", g.AsOf.UTC().Format(time.RFC3339))
		}
		if g.Error != nil {
			_, _ = fmt.Fprintf(w, ": %s %s", g.Error.Code, g.Error.Message)
		}
		_, _ = fmt.Fprintln(w)
		for _, d := range g.Domains {
			_, _ = fmt.Fprintf(w, "  %s\n", cmp.Or(d.Domain, "(no domain)"))
			for _, s := range d.Services {
				_, _ = fmt.Fprintf(w, "    %s %s\n", s.Name, cmp.Or(s.Status, "Unknown"))
			}
		}
	}
	for _, l := range res.Meta.Limitations {
		if l.Code == fleet.LimitationInstallationSummary {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "note: %s\n", l.Message)
		}
	}
	return nil
}
