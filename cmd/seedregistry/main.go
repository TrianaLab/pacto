// Command seedregistry is the contributor's pacto sandbox (internal/sandbox):
// it seeds a local registry from a starter catalog tree in a Pacto checkout,
// so a catalog change can be tried before it ships.
//
//	go run ./cmd/seedregistry [--addr 127.0.0.1:5055] [--org acme] [--dir catalog/starter] [--keys dir]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/internal/sandbox"
)

// SeedCommand is the one line that seeds a registry, every flag at its
// default, as --help opens with it so a brief can quote it (cold test r18
// R18-9).
const SeedCommand = "go run ./cmd/seedregistry --addr 127.0.0.1:5055 --org acme --dir catalog/starter"

// stdout and exit are where main prints and how it ends (a test's).
var (
	stdout io.Writer = os.Stdout
	exit             = os.Exit
)

func main() {
	o := sandbox.Options{Pacto: cli.InProcess}
	fs := flag.NewFlagSet("seedregistry", flag.ContinueOnError)
	fs.StringVar(&o.Addr, "addr", "127.0.0.1:5055", "the address the registry listens on")
	fs.StringVar(&o.Org, "org", "acme", "the organization path the starter catalog is imported under")
	fs.StringVar(&o.Dir, "dir", "catalog/starter", "the starter catalog source tree")
	fs.StringVar(&o.Keys, "keys", "", "where the vendor and installation keys and the built catalog are written (default: pacto-seed under the temporary directory)")
	fs.SetOutput(stdout)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(stdout, "Seed a local registry with the starter catalog, from the repository root:\n  %s\n\nIt prints the environment and every command that uses it, then serves until Ctrl+C.\n\nFlags:\n", SeedCommand)
		fs.PrintDefaults()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := fs.Parse(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return // --help printed the usage
	}
	if err == nil {
		err = sandbox.Run(ctx, o, stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		exit(1)
	}
}
