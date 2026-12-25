package cli

import (
	"cmp"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func newValidateCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate [dir | oci://ref]",
		Short: "Validate a pacto contract",
		Long: "Validates a pacto.yaml in the given directory (or oci:// reference) against the specification, running the three validation layers: structural, cross-field and policy.\n\n" +
			"The output has one PASS, FAIL or SKIP line per stage, in order: load, lock, structural, cross-field, policy, configuration-refs, environments, guarantees, readiness and closure. " +
			"The configuration-refs stage fetches the contract each configuration ref names and checks the values against its configuration schema; a ref that cannot be fetched fails it when values depend on it. " +
			"The environments stage checks each environment's file against the schema of every configuration it names. " +
			"Each error sits under its stage with its file:line:column when Pacto can locate it. A failed load or lock stage skips every stage after it, and a failed structural, cross-field or policy stage skips the stages after it up to environments. A failed configuration-refs stage skips nothing. The guarantees, readiness and closure stages run even when an earlier stage fails. " +
			"The last line, Next:, names the one command to run now. With --output-format json the same comes as stages and next.",
		Example: `  # Validate a local contract
  pacto validate my-service

  # Validate from current directory
  pacto validate

  # Validate from an OCI registry
  pacto validate oci://ghcr.io/acme/my-service-pacto:1.0.0

  # JSON output
  pacto validate --output-format json my-service

  # Also check the readiness gate (fail if score < minScore)
  pacto validate --readiness my-service

  # Also check every dependency against this contract's policies
  pacto validate --closure my-service

  # Check for an installation in profile platform: every offering reference must pin a digest
  pacto validate --profile platform my-service`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := optionalArg(args)
			checkReadiness, _ := cmd.Flags().GetBool("readiness")
			closure, _ := cmd.Flags().GetBool("closure")
			profile, _ := cmd.Flags().GetString("profile")
			if why := block.ProfileError(profile); why != "" {
				return refusal.New(refusal.ArgumentInvalid, "--profile", why)
			}
			format := v.GetString(outputFormatKey)

			sp := startSpinner(cmd, format, "Validating")
			result, err := svc.Validate(cmd.Context(), app.ValidateOptions{
				Path:      path,
				Overrides: getOverrides(cmd),
				Readiness: checkReadiness,
				Closure:   closure,
				Profile:   profile,
			})
			sp.Stop()
			if err != nil {
				return err
			}

			var failed error
			if !result.Valid {
				failed = fmt.Errorf("validation failed with %d error(s)", len(result.Errors))
			}
			if agentPromptAsked(cmd) {
				// a prompt that cannot be printed first, then the validation's own failure
				return cmp.Or(printAgentPrompts(cmd, validateAsks(result)), failed)
			}
			if format == "json" {
				return printJSONExit(cmd, result, failed)
			}
			_ = printValidateResult(cmd, result, format) // ponytail: text and markdown output never fail
			return failed
		},
	}

	cmd.Flags().Bool("readiness", false, "also check the readiness gate: fail if the derived readiness score is below the declared (or default 100) minScore. Opt-in because gate evaluation is time-dependent (check expiry is compared against the run time), which would otherwise make plain validation non-deterministic")
	cmd.Flags().Bool("closure", false, "also check every contract in the dependency closure against the policies this contract resolves. Fails when a dependency cannot be resolved and warns about deprecated interfaces of direct dependencies. Fetches each dependency once")
	cmd.Flags().String("profile", "", "the installation profile the contract is checked for: observe, govern or platform, and namespace beside it for scope namespace, comma separated; under platform an offering reference that names no digest is an error, under the others a warning")
	addOverrideFlags(cmd)
	addAgentPromptFlag(cmd)

	return cmd
}
