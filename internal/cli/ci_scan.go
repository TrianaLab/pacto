package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
)

// newCIScanCommand builds `pacto ci scan [root]`: keep the scans of every
// published service fresh, from their signed SBOMs.
func newCIScanCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scan [root]",
		Short: "Rescan the published images of every service from their signed SBOMs",
		Long: "Walks root (default .) for pacto.yaml and, for every contract with a publish section, reads its newest published version " +
			"and, with --running-from, the versions a Pacto dashboard's fleet snapshot shows running anywhere. " +
			"For each image those versions deploy it reads the newest SBOM signed by the configured identity and, when the newest " +
			"signed scan is older than --max-scan-age, runs a scanner on PATH against the SBOM (grype, else trivy, else osv-scanner; " +
			"no image is pulled) and attaches and signs the result. It also attaches the VEX documents of the checkout's vex/ folder " +
			"an image lacks, so a statement written after a release covers what runs.\n\n" +
			"Pacto never scans itself. An image with no signed SBOM, or no scanner on PATH, is a note: it reads Unknown. " +
			"Run it on a daily schedule, so new vulnerabilities in what runs show up. --output-format json lists every action and note.\n\n" +
			"To plan a folder named scan, run pacto ci ./scan.",
		Example: `  # Rescan the newest version of every service
  pacto ci scan

  # Also rescan the versions running anywhere, keeping scans younger than 12 hours
  pacto ci scan --running-from https://pacto.acme.internal --max-scan-age 12h`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := app.CIScanOptions{Root: "."}
			if len(args) == 1 {
				opts.Root = args[0]
			}
			opts.RunningFrom, _ = cmd.Flags().GetString("running-from")
			opts.MaxScanAge, _ = cmd.Flags().GetDuration("max-scan-age")
			if opts.MaxScanAge <= 0 {
				return errors.New("--max-scan-age must be positive")
			}
			res, err := svc.CIScan(cmd.Context(), opts)
			if err != nil {
				return err
			}
			return formatResult(cmd, v.GetString(outputFormatKey), res, func() error { printCIScan(cmd, res); return nil }, nil)
		},
	}
	cmd.Flags().String("running-from", "", "base URL of a Pacto dashboard whose fleet snapshot names the versions running anywhere; default rescans the newest version only")
	cmd.Flags().Duration("max-scan-age", app.DefaultMaxScanAge, "rescan an image whose newest signed scan is older than this")
	return cmd
}

// printCIScan writes what pacto ci scan did as text.
func printCIScan(cmd *cobra.Command, res *app.CIScanResult) {
	w := cmd.OutOrStdout()
	for _, n := range res.Notes {
		_, _ = fmt.Fprintf(w, "note: %s\n", n)
	}
	if len(res.Services) == 0 {
		_, _ = fmt.Fprintln(w, "no published service found")
	}
	for _, s := range res.Services {
		_, _ = fmt.Fprintf(w, "%s (%s) %s\n", s.Service, s.Dir, strings.Join(s.Versions, ", "))
		for _, a := range s.Actions {
			_, _ = fmt.Fprintf(w, "  %s\n", a)
		}
		for _, n := range s.Notes {
			_, _ = fmt.Fprintf(w, "  note: %s\n", n)
		}
	}
}
