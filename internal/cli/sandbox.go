package cli

import (
	"context"
	"io"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/sandbox"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/plugin"
)

// SandboxCommand is the one line that starts the sandbox, every flag at its
// default.
const SandboxCommand = "pacto sandbox --addr 127.0.0.1:5055 --org acme"

func newSandboxCommand() *cobra.Command {
	var o sandbox.Options
	cmd := &cobra.Command{
		Use:   "sandbox",
		Short: "Serve a local registry that holds the starter catalog, to try a plan with no installation",
		Long: "Serves a local OCI registry, in memory, that already holds the starter catalog imported into an organization, " +
			"beside the services the pacto block plan --help worked example names, so an agent or a person can list offerings " +
			"and plan a change with no cluster, no Docker and no registry of their own.\n\n" +
			"It prints the environment and every command that uses the registry, then serves until Ctrl+C. " +
			"The starter catalog's packages are placeholders, so a plan works and an install does not. " +
			"The registry forgets everything when the command stops.",
		Example: "  " + SandboxCommand,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			o.Pacto = InProcess
			return sandbox.Run(ctx, o, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&o.Addr, "addr", "127.0.0.1:5055", "the address the registry listens on")
	cmd.Flags().StringVar(&o.Org, "org", "acme", "the organization path the starter catalog is imported under")
	cmd.Flags().StringVar(&o.Keys, "keys", "", "where the vendor, installation and agent keys and the built catalog are written (default: pacto-seed under the temporary directory)")
	return cmd
}

// InProcess runs one pacto command in this process, wired as cmd/pacto
// wires it, with the organization index on: the sandbox imports and
// publishes through it, as a person does.
func InProcess(ctx context.Context, out io.Writer, args ...string) error {
	c := oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(oci.EnvInsecureRegistries()...))
	svc := app.NewService(oci.NewCachedStore(c), &plugin.SubprocessRunner{})
	svc.RegistryIndex = true
	root := NewRootCommand(svc, VersionInfo{Version: "dev"})
	root.SetOut(out)
	root.SetErr(out)
	return Execute(oci.WithPingCache(ctx), root, args)
}
