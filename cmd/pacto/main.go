package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Build-time variables set via ldflags.
var (
	version   = "dev"
	gitCommit = "unknown"
	buildDate = "unknown"
)

func main() {
	if err := run(); err != nil {
		// pacto run ends with its command's exit code, having said all there is to say.
		var exit *cli.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.Code)
		}
		_, _ = fmt.Fprintln(os.Stderr, errorText(err))
		os.Exit(1)
	}
}

// errorText is how main prints a failure: a refusal as its text with the
// next step (the wrapping context, when there is one, in place of path:
// message), any other error as it is.
func errorText(err error) string {
	r, ok := refusal.As(err)
	switch {
	case !ok:
		return err.Error()
	case err.Error() == r.Error():
		return r.Text()
	}
	return refusal.Redact(err.Error() + "\n  Next: " + r.CLI)
}

// signalContext returns a context cancelled on SIGINT/SIGTERM so a Ctrl+C aborts
// in-flight work (OCI pulls, plugin runs) instead of being ignored until completion.
func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// releaseVersion is the version this binary was built at: the ldflags one
// the release build sets, else the module version go install stamps
// (go install .../cmd/pacto@v5.1.0 reads v5.1.0), so a binary installed
// from a release tag reads that release's starter catalog as the
// downloaded one does. A pseudo-version or a dirty checkout is no release:
// it stays dev.
func releaseVersion(ldflags string, info *debug.BuildInfo, ok bool) string {
	if ldflags != "dev" || !ok {
		return ldflags
	}
	v := info.Main.Version
	if !semver.IsValid(v) || module.IsPseudoVersion(v) || strings.Contains(v, "+") {
		return ldflags
	}
	return v
}

func run() error {
	info, ok := debug.ReadBuildInfo()
	v := releaseVersion(version, info, ok)
	ctx, stop := signalContext()
	defer stop()
	ctx = oci.WithPingCache(ctx) // one command: each registry's version check is answered once

	keychain := oci.NewKeychain(oci.EnvCredentialOptions())
	var clientOpts []oci.ClientOption
	if hosts := oci.EnvInsecureRegistries(); len(hosts) > 0 {
		clientOpts = append(clientOpts, oci.WithInsecureRegistries(hosts...))
	}
	store := oci.NewCachedStore(oci.NewClient(keychain, clientOpts...))

	svc := app.NewService(store, &plugin.SubprocessRunner{})
	svc.RegistryIndex = true
	svc.Version = v
	svc.GitCommit = gitCommit
	root := cli.NewRootCommand(svc, cli.VersionInfo{
		Version:   v,
		GitCommit: gitCommit,
		BuildDate: buildDate,
	})

	return cli.Execute(ctx, root, os.Args[1:])
}
