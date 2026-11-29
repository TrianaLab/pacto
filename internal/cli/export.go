package cli

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/backstage"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// newExportCommand builds `pacto export`, the parent of one subcommand per
// format another tool reads.
func newExportCommand(svc *app.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Write what Pacto knows in another tool's format",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newExportBackstageCommand(svc), newExportHelmCommand(svc))
	return cmd
}

// newExportBackstageCommand builds `pacto export backstage`: the fleet, read
// from the shared source flags, as one file of Backstage catalog entities.
func newExportBackstageCommand(svc *app.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "backstage",
		Short: "Write the services Pacto knows as Backstage catalog entities",
		Long: "Write the services Pacto knows as one multi-document YAML file of Backstage catalog entities: " +
			"a Component per service, an API per interface, a Resource per external system, a System per business " +
			"domain and a stub Component, tagged pacto-observed, per observed caller with no contract. Every entity " +
			"says how Pacto knows it (pacto.trianalab.io/provenance), when (as-of) and how completely (completeness); " +
			"an inferred value never fills spec.owner, spec.system, spec.dependsOn or spec.consumesApis.\n\n" +
			"The export reads the same sources as pacto fleet, except that it scans no local directory unless " +
			"--local is set. When a source could not be read, or the fleet is empty, it writes nothing and exits 2, " +
			"so a scheduled sync never drops the services that source holds; --allow-partial writes the file anyway. " +
			"A --namespace scope whose namespaces were all read is not a failure: the file is written and each " +
			"entity says partial. With --index it reads every service the organization index lists, pulled by digest, " +
			"and the inferred contracts they name; add --target-snapshot for the inferred services the clusters published.",
		Example: "  pacto export backstage --oci ghcr.io/acme/payments --oci ghcr.io/acme/ledger > catalog/pacto-entities.yaml\n" +
			"  pacto export backstage --root oci://ghcr.io/acme/platform --k8s -o catalog/pacto-entities.yaml\n" +
			"  pacto export backstage --index oci://ghcr.io/acme/pacto-index --target-snapshot oci://ghcr.io/acme/pacto-targets > catalog/pacto-entities.yaml",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return runExportBackstage(cmd, svc) },
	}
	// Declared before the shared flags so it wins: the shared default scans the
	// working directory, which would publish drafts and fixtures as services.
	cmd.Flags().StringArray("local", nil, "local bundle root(s) to scan (repeatable; none unless set)")
	addFleetSourceFlags(cmd.Flags())
	cmd.Flags().StringP("output", "o", "", "write the entities to this file instead of standard output")
	cmd.Flags().Bool("allow-partial", false, "write the file even when the fleet is partial or empty")
	return cmd
}

// runExportBackstage builds the snapshot, refuses a partial or empty one unless
// --allow-partial is set, and writes the entities.
func runExportBackstage(cmd *cobra.Command, svc *app.Service) error {
	noteK8sScope(cmd)
	q, err := buildQuery(cmd, svc)
	if err != nil {
		return err
	}
	warnProductPartial(cmd, q.ProductMeta())
	if reason, ok := dashboard.BackstageServable(q.SnapshotForSerialization()); !ok {
		if allow, _ := cmd.Flags().GetBool("allow-partial"); !allow {
			msg := "error: " + reason + ", so no file was written; pass --allow-partial to write it anyway"
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), msg)
			return &ExitError{Code: 2, Reason: msg}
		}
	}
	path, _ := cmd.Flags().GetString("output")
	var buf bytes.Buffer
	w := cmd.OutOrStdout()
	if path != "" {
		w = &buf
	}
	if err := backstage.Encode(w, backstage.Map(q)); err != nil {
		return err
	}
	if path == "" {
		return nil
	}
	return writeFileAtomic(path, buf.Bytes())
}

// writeFileAtomic replaces path with data through a temporary file in the
// same directory, so a failed write leaves the existing file as it was.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pacto-export-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_ = f.Close()
	defer func() { _ = os.Remove(tmp) }()
	// CreateTemp opens 0600 and WriteFile keeps an existing file's mode.
	err = cmp.Or(os.WriteFile(tmp, data, 0o644), os.Chmod(tmp, 0o644))
	if err == nil {
		err = os.Rename(tmp, path)
	}
	return err
}

// noteK8sScope says, with --k8s, which namespaces the export reads: everyone
// who reads the file sees what the exporter's credentials could.
func noteK8sScope(cmd *cobra.Command) {
	if k8s, _ := cmd.Flags().GetBool("k8s"); !k8s {
		return
	}
	scope := "all namespaces"
	if ns := flagNamespaces(cmd); len(ns) > 0 {
		scope = "namespaces " + strings.Join(ns, ", ")
	}
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
		"note: reading Pacto CRs from %s with your Kubernetes credentials; everyone who reads the file sees what they hold\n", scope)
}

// newExportHelmCommand builds `pacto export helm`: what Pacto installed and
// governs on the hub and its members, as one umbrella chart.
func newExportHelmCommand(svc *app.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "helm",
		Short: "Write what Pacto installed and governs as one Helm chart",
		Long: "Read what Pacto installed and governs on the hub (the current kubeconfig context) and on each member named with --context, " +
			"and write it as one umbrella Helm chart with one subchart per cluster. Pacto lists objects only through its ownership labels: " +
			"app.kubernetes.io/managed-by pacto-operator or pacto-delivery-recorder, the pacto-operator chart's own labels, " +
			"app.kubernetes.io/part-of pacto and delivery.pacto.trianalab.io/managed-by pacto. It leaves out runtime state its controllers write again " +
			"and objects a controller owns, and strips status, uid, resourceVersion, managedFields, generation, creationTimestamp, " +
			"generateName and owner references. Secret values are never exported: each key becomes a required value the installer supplies. " +
			"The objects keep their ownership labels, so a Pacto that comes up against a cluster installed from the chart adopts them.\n\n" +
			"The chart is versioned by the installation revision, a digest of what it holds, unless --version names one. " +
			"Without --push it writes a folder; --push pushes it as an OCI Helm chart, signs it with --sign-key and attaches an audit record " +
			"naming who exported it. A cluster your credentials may not read in full refuses with ExportNeedsPerson; " +
			"one that cannot be read refuses with ExportClusterUnreachable unless --allow-partial, which lists it in the chart's NOTES.txt.",
		Example: "  pacto export helm -o pacto-installation\n" +
			"  pacto export helm --context member-eu --context member-us --push oci://ghcr.io/acme/charts --sign-key ~/.pacto/keys/export.key\n" +
			"  pacto export helm --context member-eu --cluster member-eu --allow-partial",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return runExportHelm(cmd, svc) },
	}
	f := cmd.Flags()
	f.StringArray("context", nil, "kubeconfig context of a member cluster to export beside the hub, the current context (repeatable)")
	f.String("cluster", "", "export only the cluster of this name or context")
	f.Bool("allow-partial", false, "write the chart without the clusters that could not be read, listed in its NOTES.txt")
	f.String("name", "", "the umbrella chart's name (default pacto-installation)")
	f.String("version", "", "the chart's version (default: the installation revision, 1.0.0-r<12 hex of its content>)")
	f.StringP("output", "o", "", "the folder to write the chart to (default ./<name>, unless --push)")
	f.String("push", "", "push the chart as an OCI Helm chart to oci://<registry>/<path>, as <path>/<name>:<version>")
	f.String("sign-key", "", "sign the pushed chart with the `file` key: a PEM private key or a seed pacto evidence keygen wrote (required with --push)")
	return cmd
}

// exportHelmOutput is what pacto export helm answers.
type exportHelmOutput struct {
	*app.ExportHelmResult
	Path string                `json:"path,omitempty"`
	Push *app.ExportPushResult `json:"push,omitempty"`
}

// runExportHelm checks the push flags before reading any cluster, renders
// the chart, then writes and pushes it.
func runExportHelm(cmd *cobra.Command, svc *app.Service) error {
	f := cmd.Flags()
	push, _ := f.GetString("push")
	key, _ := f.GetString("sign-key")
	out, _ := f.GetString("output")
	var popts app.ExportPushOptions
	if push != "" {
		if key == "" {
			return refusal.New(refusal.ArgumentInvalid, "--sign-key", "--push needs --sign-key: every chart Pacto pushes is signed")
		}
		kp, err := loadTargetsKey(key)
		if err != nil {
			return refusal.New(refusal.ArgumentInvalid, "--sign-key", err.Error())
		}
		popts = app.ExportPushOptions{Ref: push, Signer: signing.Keyed(kp, ""), Verify: publish.PolicyVerifier(signing.Policy{Key: kp.GetPublicKey()})}
	}
	opts := app.ExportHelmOptions{}
	opts.Contexts, _ = f.GetStringArray("context")
	opts.Cluster, _ = f.GetString("cluster")
	opts.AllowPartial, _ = f.GetBool("allow-partial")
	opts.Name, _ = f.GetString("name")
	opts.Version, _ = f.GetString("version")
	res, err := svc.ExportHelm(cmd.Context(), opts)
	if err != nil {
		return err
	}
	o := exportHelmOutput{ExportHelmResult: res}
	if out != "" || push == "" {
		o.Path = cmp.Or(out, res.Name)
		if err := writeChartDir(o.Path, res.Files); err != nil {
			return err
		}
	}
	if push != "" {
		if o.Push, err = svc.PushExport(cmd.Context(), res, popts); err != nil {
			return err
		}
	}
	if cmd.Flag(outputFormatKey).Value.String() == "json" {
		return printJSON(cmd, o)
	}
	printExportHelm(cmd, o)
	return nil
}

// writeChartDir writes files under dir, which must be absent or empty: an
// export never mixes with files already there.
func writeChartDir(dir string, files map[string][]byte) error {
	if entries, _ := os.ReadDir(dir); len(entries) > 0 {
		return refusal.New(refusal.ArgumentInvalid, "--output", dir+" is not empty: name a new folder")
	}
	for p, b := range files {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := cmp.Or(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, b, 0o644)); err != nil {
			return err
		}
	}
	return nil
}

// printExportHelm says what was written and pushed and the values to supply.
func printExportHelm(cmd *cobra.Command, o exportHelmOutput) {
	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(w, "%s%s %s: %d cluster(s), %d object(s), %d Secret(s); asOf %s completeness %s, read as %s\n", okGlyph(w), o.Name, o.Version,
		len(o.Clusters), o.Objects, o.Secrets, o.AsOf.Format("2006-01-02T15:04:05Z"), o.Completeness, o.Actor)
	for _, m := range o.Missing {
		_, _ = fmt.Fprintf(w, "  left out %s: %s\n", m.Name, m.Reason)
	}
	src := o.Path
	if o.Path != "" {
		_, _ = fmt.Fprintf(w, "wrote %s\n", o.Path)
	}
	if o.Push != nil {
		_, _ = fmt.Fprintf(w, "pushed %s@%s, signed; export recorded as %s\n", o.Push.Ref, o.Push.Digest, o.Push.Record)
		src = "oci://" + strings.TrimSuffix(o.Push.Ref, ":"+o.Version) + " --version " + o.Version
	}
	var sets []string
	for _, v := range o.SecretValues {
		sets = append(sets, " --set-file '"+v+"=<file>'")
	}
	_, _ = fmt.Fprintf(w, "install: helm install %s %s%s\n", o.Name, src, strings.Join(sets, ""))
}

// mcpExport answers pacto_export over stdio, read as this process's user;
// an HTTP server's callers are not that user, so it serves none.
func mcpExport(svc *app.Service, transport string) pactomcp.ExportProvider {
	if transport != "stdio" {
		return nil
	}
	return func(ctx context.Context, a pactomcp.ExportArgs) (any, error) {
		res, err := svc.ExportHelm(ctx, app.ExportHelmOptions{Contexts: a.Context, Cluster: a.Cluster, AllowPartial: a.AllowPartial, Name: a.Name, Version: a.Version})
		if err != nil {
			return nil, err
		}
		files := map[string]string{}
		for p, b := range res.Files {
			files[p] = string(b)
		}
		return struct {
			*app.ExportHelmResult
			Format string            `json:"format"`
			Files  map[string]string `json:"files"`
		}{res, a.Format, files}, nil
	}
}
