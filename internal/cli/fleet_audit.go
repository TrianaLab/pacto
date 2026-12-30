package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"oras.land/oras-go/v2/errdef"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// auditSource is the Audit log over a set of repositories: the registry
// index (registry.Registry through the shared keychain), the reader every
// surface answers through and the checker that re-reads one event.
type auditSource struct {
	index  *ociindex.Index
	reader *auditlog.Reader
	check  auditlog.Checker
}

// auditRegistry reaches the registries for the Audit log; tests swap it.
var auditRegistry = defaultAuditRegistry

func defaultAuditRegistry() ociindex.Registry {
	return registry.New(ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
}

// newAuditSource indexes paths ("<registry>/<repository>", deduplicated),
// judging every signature with verdict.
func newAuditSource(paths []string, verdict func(ctx context.Context, path, digest string) string) *auditSource {
	slices.Sort(paths)
	paths = slices.Compact(paths)
	reg := auditRegistry()
	ix := ociindex.New(reg, ociindex.Options{Verdict: func(ctx context.Context, path string, d ociindex.Descriptor) string {
		return verdict(ctx, path, judged(d.ArtifactType, d.Digest, d.Subject))
	}})
	return &auditSource{index: ix, reader: &auditlog.Reader{Index: ix, Paths: paths}, check: func(ctx context.Context, e auditlog.Event) (auditlog.Recheck, error) {
		path := e.Registry + "/" + e.Repository
		d, err := reg.Manifest(ctx, path, e.Digest)
		if errors.Is(err, errdef.ErrNotFound) {
			return auditlog.Recheck{}, nil
		} else if err != nil {
			return auditlog.Recheck{}, err
		}
		r := auditlog.Recheck{Present: true, Verdict: verdict(ctx, path, judged(e.Kind, e.Digest, e.Subject))}
		if d.Annotations[deliveryrecord.AnnPredicateType] == delivery.PredicateApproval {
			r.Signed = true
			if r.Accepted, r.ApprovedPast, err = auditApprovalAccepted(ctx, path, e.Digest); err != nil {
				return auditlog.Recheck{}, err
			}
		}
		return r, nil
	}}
}

// auditApprovalAccepted is what the signed approval record at path@digest accepts and approves past, read from its statement (the
// verdict judges its signature apart): the truth an exported row's accepted is checked against. Tests swap it.
var auditApprovalAccepted = func(ctx context.Context, path, digest string) (accepted, approvedPast []string, err error) {
	repo, err := ocireferrer.Open(path, ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
	if err != nil {
		return nil, nil, err
	}
	return app.ApprovalAcceptedAt(ctx, repo, digest)
}

// judged is the digest whose signatures an Audit log entry's verdict reads: a
// signature bundle is the signature of its subject, so it reads its subject's
// verdict and never its own (a bundle carries no signature of itself).
func judged(kind, digest, subject string) string {
	if kind == delivery.BundleMediaType && subject != "" {
		return subject
	}
	return digest
}

// auditVerdict is the verdict pacto fleet audit judges with; tests swap it.
var auditVerdict = func() func(ctx context.Context, path, digest string) string {
	return provenanceVerdict(app.NewProvenanceChecker())
}

// provenanceVerdict is the Audit log verdict of path@digest from the
// installation's trust verifier, the one fleet provenance judges with.
func provenanceVerdict(p *app.ProvenanceChecker) func(ctx context.Context, path, digest string) string {
	return p.AuditVerdict
}

// auditPaths are the repositories of oci:// references.
func auditPaths(refs []string) []string {
	var out []string
	for _, r := range refs {
		if r = strings.TrimSpace(r); r != "" && !slices.Contains(out, contract.OCIRepository(r)) {
			out = append(out, contract.OCIRepository(r))
		}
	}
	return out
}

// auditRepositories are the repositories the dashboard's Audit log reads
// beside its sources (--audit-repositories, PACTO_DASHBOARD_AUDIT_REPOSITORIES):
// the block, settings and catalog repositories it never reads as contracts.
// Each value may hold several, comma-separated.
func auditRepositories(v *viper.Viper) []string {
	var out []string
	for _, s := range v.GetStringSlice("dashboard.audit-repositories") {
		for _, r := range strings.Split(s, ",") {
			if r = strings.TrimSpace(r); r != "" {
				out = append(out, r)
			}
		}
	}
	return out
}

func newFleetAuditCommand(v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Read the Audit log: every artifact and referrer Pacto stored in the registries",
		Long: "Reads the history of everything Pacto stored in the repositories --oci names: artifacts (contracts, blocks, settings, " +
			"producers, catalogs) and their referrers (signatures, decisions, holds, promotions, evidence), newest first, with each " +
			"event's digest, actor and signature verdict from the installation's trust verifier. A repository that cannot be read is " +
			"unknown, never empty. --format writes every event the filters select as NDJSON or CSV; pacto fleet audit verify re-checks such a file.",
		Example: "  pacto fleet audit --oci oci://ghcr.io/acme/payments --action promoted --since 7d\n" +
			"  pacto fleet audit --oci oci://ghcr.io/acme/payments --verdict invalid,dangling --format ndjson > audit.ndjson",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			refs, _ := cmd.Flags().GetStringArray("oci")
			if len(refs) == 0 {
				return errors.New("name the repositories to read with --oci")
			}
			f, err := auditFilterFlags(cmd, time.Now())
			if err != nil {
				return err
			}
			src := newAuditSource(auditPaths(refs), auditVerdict())
			_ = src.index.SyncAll(cmd.Context(), src.reader.Paths) // a repository that fails reads as unknown in the answer
			if format, _ := cmd.Flags().GetString("format"); format != "" {
				events, _, err := src.reader.Collect(f, nil)
				if err != nil {
					return err
				}
				return auditlog.Write(cmd.OutOrStdout(), format, events)
			}
			p, err := src.reader.Read(f, nil)
			if err != nil {
				return err
			}
			return formatResult(cmd, v.GetString(outputFormatKey), p, func() error { printAuditPage(cmd, p); return nil }, nil)
		},
	}
	fl := cmd.Flags()
	for _, n := range []string{"registry", "repository", "kind", "action", "actor", "object", "verdict"} {
		fl.StringSlice(n, nil, "keep only these "+n+" values, comma-separated or repeated")
	}
	fl.StringSlice("env", nil, "keep only the events about these environments (a Stage decision into one), comma-separated or repeated")
	fl.StringSlice("did", nil, "keep only the events a person asks about as who did them ("+auditlog.VerbNames()+"), comma-separated or repeated")
	fl.String("since", "", "start of the range, inclusive: days (7d), a duration (12h), a date or an RFC 3339 time; empty reads everything")
	fl.String("until", "", "end of the range, exclusive, in the same forms; empty is now")
	fl.String("match", "", "keep the events whose digest, or name@version, contains this")
	fl.Int("limit", auditlog.DefaultLimit, "events per page")
	fl.String("cursor", "", "the next cursor of the previous page")
	fl.String("format", "", "write every event the filters select, past every page, as ndjson or csv")
	cmd.AddCommand(newFleetAuditVerifyCommand(v))
	return cmd
}

// auditFilterFlags reads the filter flags of pacto fleet audit.
func auditFilterFlags(cmd *cobra.Command, now time.Time) (auditlog.Filter, error) {
	list := func(n string) []string { l, _ := cmd.Flags().GetStringSlice(n); return l }
	f := auditlog.Filter{Registries: list("registry"), Repositories: list("repository"), Kinds: list("kind"), Actions: list("action"),
		Actors: list("actor"), Objects: list("object"), Verdicts: list("verdict"), Environments: list("env"), Verbs: list("did")}
	if err := auditlog.CheckVerbs(f.Verbs); err != nil {
		return f, err
	}
	f.Match, _ = cmd.Flags().GetString("match")
	f.Limit, _ = cmd.Flags().GetInt("limit")
	f.Cursor, _ = cmd.Flags().GetString("cursor")
	since, _ := cmd.Flags().GetString("since")
	until, _ := cmd.Flags().GetString("until")
	if since == "" && until == "" {
		return f, nil
	}
	if since == "" {
		since = "36500d"
	}
	w, err := stats.ParseWindow(since, until, now)
	f.Since, f.Until = w.Since, w.Until
	return f, err
}

func printAuditPage(cmd *cobra.Command, p auditlog.Page) {
	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(w, "asOf %s  completeness %s  %s", p.AsOf.Format(time.RFC3339), p.Completeness, words.Count(p.Total, "event", "events"))
	if p.Hidden > 0 {
		_, _ = fmt.Fprintf(w, " (%d hidden)", p.Hidden)
	}
	_, _ = fmt.Fprintln(w)
	for _, r := range p.Registries {
		if r.State == auditlog.RegistryUnknown {
			_, _ = fmt.Fprintf(w, "Unknown: %s: %s\n", r.Registry, strings.Join(r.Reasons, "; "))
		}
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "TIME\tACTOR\tACTION\tOBJECT\tVERDICT\tDIGEST")
	for _, e := range p.Events {
		verdict := e.Verdict
		if e.Dangling {
			verdict += ", dangling"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s/%s@%s\n", e.Time.Format(time.RFC3339), e.Actor, e.Action, e.Object, verdict, e.Registry, e.Repository, e.Digest)
	}
	_ = tw.Flush()
	if p.Next != "" {
		_, _ = fmt.Fprintf(w, "Next page: --cursor %s\n", p.Next)
	}
}

func newFleetAuditVerifyCommand(v *viper.Viper) *cobra.Command {
	return &cobra.Command{
		Use:   "verify <file>",
		Short: "Re-check an Audit log export against the registries",
		Long: "Reads an export pacto fleet audit --format or the dashboard wrote (NDJSON or CSV) and re-reads every row from its " +
			"registry: the manifest must still be there with the same signature verdict. A registry that cannot answer is unknown " +
			"and fails the check. Exits non-zero when any row no longer holds.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fh, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer func() { _ = fh.Close() }()
			events, err := auditlog.ReadExport(fh)
			if err != nil {
				return fmt.Errorf("%s: %w", args[0], err)
			}
			src := newAuditSource(nil, auditVerdict())
			found := auditlog.Verify(cmd.Context(), events, src.check)
			res := struct {
				Rows     int                `json:"rows"`
				Findings []auditlog.Finding `json:"findings"`
			}{len(events), found}
			_ = formatResult(cmd, v.GetString(outputFormatKey), res, func() error { // the findings also decide the exit status below
				for _, f := range found {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "row %d %s: %s\n", f.Row, f.Digest, f.Why)
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%d of %s %s\n", len(events)-len(found), words.Count(len(events), "row", "rows"), words.Plural(len(events)-len(found), "holds", "hold"))
				return nil
			}, nil)
			if len(found) > 0 {
				return fmt.Errorf("%d of %s no longer hold", len(found), words.Count(len(events), "row", "rows"))
			}
			return nil
		},
	}
}

// dashboardAudit is the dashboard's Audit log over the repositories it reads
// (its oci:// sources, --audit-repositories and the stats repository), kept current until ctx ends;
// nil without a repository. With a checkpoint store the index starts from
// its newest verified checkpoint plus the delta and saves one every
// ociindex.DefaultCheckpointEvery; without one a restart walks the
// repositories again.
func dashboardAudit(ctx context.Context, refs []string, statsRepo string, verdict func(ctx context.Context, path, digest string) string, store ociindex.CheckpointStore) (*auditlog.Reader, auditlog.Checker) {
	paths := auditPaths(refs)
	if statsRepo != "" {
		paths = append(paths, contract.OCIRepository(statsRepo))
	}
	if len(paths) == 0 {
		return nil, nil
	}
	src := newAuditSource(paths, verdict)
	go func() { _ = src.index.Run(ctx, ociindex.Maintenance{Paths: src.reader.Paths, Store: store}) }() // Run returns only when ctx ends
	return src.reader, src.check
}

// auditCheckpoints is the store the dashboard's Audit log index checkpoints
// to: the repository --audit-checkpoints names, each checkpoint signed with
// the key --audit-checkpoint-key reads (a PEM private key or a
// pacto evidence keygen seed) and loaded only when that key's signature
// verifies. Nil when neither is set; one without the other is refused.
func auditCheckpoints(v *viper.Viper) (ociindex.CheckpointStore, error) {
	repo, keyPath := contract.OCIRepository(strings.TrimSpace(v.GetString("dashboard.audit-checkpoints"))), v.GetString("dashboard.audit-checkpoint-key")
	switch {
	case repo == "" && keyPath == "":
		return nil, nil
	case repo == "" || keyPath == "":
		return nil, errors.New("--audit-checkpoints and --audit-checkpoint-key go together: the repository checkpoints are kept in and the key that signs them")
	}
	kp, err := loadTargetsKey(keyPath)
	if err != nil {
		return nil, fmt.Errorf("--audit-checkpoint-key: %w", err)
	}
	reg := registry.New(ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
	store := reg.Checkpoints(repo, signing.Keyed(kp, ""), publish.PolicyVerifier(signing.Policy{Key: kp.GetPublicKey()}))
	// Installations sharing the repository each prune only their own.
	store.Writer = "pacto-dashboard-" + signing.Hint(kp.GetPublicKey())[:16]
	return store, nil
}
