package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// starterAuthor is who a proposed starter catalog upgrade's pending draft
// names: the installation, never a person.
const starterAuthor = "Pacto"

func newBlockStarterCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	var req app.DeclareRequest
	var run app.RunTrust
	var catalog, output string
	var noCluster bool
	var seedLadder []string
	cmd := &cobra.Command{
		Use:   "starter",
		Short: "Import the starter catalog into the installation registry, once",
		Long: `Imports the starter catalog Pacto's release publishes (its canonical
interfaces, adapters, offerings, golden paths, gates and ladder) into
--registry. It is the one way to import it: the operator runs it once per
version on install (starterCatalog.import), signed with the installation
key. Underneath it runs the catalog start of the offering kind (pacto block
plan offering --start catalog, then pacto block publish --plan). With no --catalog it imports the starter catalog of this
Pacto version, ghcr.io/trianalab/pacto/starter-catalog:<version>, which
the release of that version publishes; a development build names none, so
pass --catalog. Like pacto block plan it reads the fleet through the
current kubeconfig context to tell which blocks are in use; --no-cluster
skips that read, for a registry no cluster uses yet.

To try Pacto with no installation, start on your laptop: ` + positioning.StartPage + `.

With no import recorded in <registry>/pacto-starter-catalog it copies the
catalog by digest, keeping every entry whose repository already holds a
version (what the platform published under a name always wins), and
records "Pacto imported the starter catalog <version>" for the Audit log.
A copied golden path keeps naming the canonical interfaces it requires at
the catalog's own registry: an interface is the identity consumers
reference, and the platform map resolves it to the offering each
environment runs from your registry.

The catalog's gates and its ladder are published as the installation's own
gates and path to production, signed with the installation key: a gate
only when none of its name exists, the ladder only when no path to
production exists and, with --seed-ladder, only when it names the same
environments in the same order.

Once a version was imported, a newer one is stored as a pending draft a
person reviews and publishes (pacto block drafts); it is never published
by itself. A gate or the path to production the import published and
nobody changed since takes the newer catalog's values in that draft. Running it again for the same version does nothing.`,
		Example: `  # Import the starter catalog of this Pacto version, signed with the installation key
  pacto block starter --registry ghcr.io/acme --sign-key installation.pem

  # Import from a mirror re-signed by your organization
  pacto block starter --registry ghcr.io/acme --sign-key installation.pem \
    --catalog registry.acme.io/mirror/starter-catalog:4.7.0 --trust-key mirror.pub`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c := block.Change{Kind: block.KindOffering, Registry: req.Registry, Start: &block.Start{Catalog: new(block.ParseRef(catalog))}}
			var bc app.BlockCaller
			var err error
			if noCluster {
				bc, err = blockCallerOn(cmd.Context(), svc, req, c, run, cmd.ErrOrStderr(), nil)
			} else {
				bc, err = blockCallerFor(cmd.Context(), svc, req, c, run, cmd.ErrOrStderr())
			}
			bc.SeedLadder = seedLadder
			var res app.StarterResult
			if err == nil {
				res, err = svc.ImportStarter(app.WithBlockCaller(cmd.Context(), bc), d.blockKernel(svc), c)
			}
			if err == nil && res.Outcome == app.StarterNone {
				// The operator reads StarterNone as nothing to do; a person who
				// ran the command expected an import (flow audit C17).
				err = refusal.New(refusal.ArgumentInvalid, "--catalog", "this build of Pacto publishes no starter catalog of its own, so nothing was imported: "+
					"name one with --catalog <repository>:<version>")
			}
			var draft *blockdraft.Draft
			if err == nil && res.Outcome == app.StarterProposed {
				draft, err = proposeStarter(cmd, req.Registry, *res.Plan)
			}
			if blockJSON(v, output) {
				return printJSONExit(cmd, struct {
					app.StarterResult
					Draft string `json:"draft,omitempty"`
				}{res, draftID(draft)}, err)
			}
			if err == nil {
				printStarter(cmd.OutOrStdout(), res, draft)
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&req.Registry, "registry", "", "the installation registry the catalog is copied into, as host/path")
	f.StringVar(&catalog, "catalog", "", "the catalog pack, as <repository>:<version> (default: the Pacto starter catalog of this version)")
	f.StringVar(&req.Signing.Key, "sign-key", "", "the installation key file the import and what it rewrites are signed with")
	f.StringVar(&req.Signing.RekorURL, "rekor-url", "", "a Rekor transparency log the key signatures are recorded in (default: none)")
	f.StringVar(&req.Signing.TrustedRoot, "trusted-root", "", "Sigstore trusted root JSON the catalog's keyless signatures are verified with (default: public-good Sigstore)")
	f.StringVar(&run.Key, "trust-key", "", "a PEM public key or trust config the catalog is signed with, in place of the Pacto release workflow")
	f.StringVar(&run.Publisher, "trust-publisher", "", "a keyless identity the catalog is signed by (default the Pacto release workflow)")
	f.StringVar(&run.Issuer, "trust-issuer", "", "the OIDC issuer of --trust-publisher (default GitHub Actions)")
	f.BoolVar(&noCluster, "no-cluster", false, "skip reading the fleet through the current kubeconfig context")
	f.StringSliceVar(&seedLadder, "seed-ladder", nil, "the installation's seed ladder, in promotion order (the chart's delivery.environments.ladder): the catalog's ladder is published only when it names these environments")
	f.StringVarP(&output, "output", "o", "text", "output: text or json")
	return cmd
}

// proposeStarter stores p, the plan of a newer starter catalog, as a
// pending draft a person publishes, unless one with its intent digest is
// pending already.
func proposeStarter(cmd *cobra.Command, registry string, p block.Plan) (*blockdraft.Draft, error) {
	s, err := openDrafts(registry)
	var ds []blockdraft.Draft
	if err == nil {
		ds, err = s.List(cmd.Context())
	}
	if err != nil {
		return nil, err
	}
	for i := range ds {
		if ds[i].IntentDigest == p.IntentDigest {
			return &ds[i], nil
		}
	}
	dr, err := s.Put(cmd.Context(), blockdraft.Draft{Kind: p.Change.Kind, Name: p.Name, Change: p.Change, IntentDigest: p.IntentDigest,
		Author: starterAuthor, AuthorSource: "installation", ActorClass: "agent"})
	return &dr, err
}

func draftID(d *blockdraft.Draft) string {
	if d == nil {
		return ""
	}
	return d.ID
}

// printStarter prints what the import did.
func printStarter(w io.Writer, res app.StarterResult, draft *blockdraft.Draft) {
	switch res.Outcome {
	case app.StarterImported:
		for _, c := range res.Entries {
			_, _ = fmt.Fprintf(w, "%s %s: %s\n", c.Action, c.Name, c.Target)
		}
		_, _ = fmt.Fprintf(w, "imported %s, recorded as %s\n", res.Catalog, res.Record)
	case app.StarterProposed:
		_, _ = fmt.Fprintf(w, "%s was imported; %s waits for a person as pending draft %s: pacto block publish --pending %s --registry <registry>\n",
			res.Imported, res.Catalog, draftID(draft), draftID(draft))
	default:
		_, _ = fmt.Fprintf(w, "%s was imported already: nothing to do\n", res.Imported)
	}
}
