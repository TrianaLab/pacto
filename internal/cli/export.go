package cli

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/backstage"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// newExportCommand builds `pacto export`, the parent of one subcommand per
// format another tool reads.
func newExportCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Write what Pacto knows in another tool's format",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newExportBackstageCommand(svc), newExportHelmCommand(svc, v, d))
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
	return readsSource(cmd, sourceFleet)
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
func newExportHelmCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "helm",
		Short: "Write what Pacto installed and governs as one Helm chart",
		Long: "Read what Pacto installed and governs on the hub (the current kubeconfig context) and on each member named with --context, " +
			"and write it as one umbrella Helm chart with one subchart per cluster. Pacto lists objects only through its ownership labels: " +
			"app.kubernetes.io/managed-by pacto, pacto-operator or pacto-delivery-recorder, the pacto-operator chart's own labels, " +
			"app.kubernetes.io/part-of pacto and delivery.pacto.trianalab.io/managed-by pacto. It leaves out runtime state its controllers write again " +
			"and objects a controller owns, and strips status, uid, resourceVersion, managedFields, generation, creationTimestamp, " +
			"generateName and owner references. Secret values are never exported: where the cluster holds an External Secrets store of Pacto's, " +
			"a Secret becomes an ExternalSecret reading a store path; otherwise each key becomes a required value the installer supplies. " +
			"The objects keep their ownership labels, so a Pacto that comes up against a cluster installed from the chart adopts them; only app.kubernetes.io/managed-by is left to Helm, which sets it on everything it installs.\n\n" +
			"The chart is versioned by the installation revision, a digest of what it holds, unless --version names one. " +
			"It also reads the hub's approved members, through the operator detection the hub holds or the registry --registry or --detected names, " +
			"and reaches each through the kubeconfig context that reaches it. " +
			"Without --push it writes a folder; --push pushes it as an OCI Helm chart, signs it with --sign-key, or keyless with a fresh login in your " +
			"browser under the hub's approver signer when no key is named, and attaches one audit record per chart digest naming everyone who exported it. " +
			"A kind Pacto writes that you may not list and get in a namespace where Pacto's objects live refuses with ExportNeedsPerson; " +
			"a person whose namespaced Roles cover those namespaces is not refused. A cluster-scoped kind Pacto writes that you may not list also " +
			"refuses with ExportNeedsPerson, since the chart could not reinstall it, unless --allow-partial, which names it in NOTES.txt. A cluster that cannot be read, or an approved member no context reaches, refuses with ExportClusterUnreachable " +
			"unless --allow-partial, which lists it in the chart's NOTES.txt.",
		Example: "  pacto export helm -o pacto-installation\n" +
			"  pacto export helm --context member-eu --context member-us --push oci://ghcr.io/acme/charts --sign-key ~/.pacto/keys/export.key\n" +
			"  pacto export helm --context member-eu --cluster member-eu --allow-partial\n" +
			"  pacto export helm --registry ghcr.io/acme --pacto-namespace pacto --push oci://ghcr.io/acme/charts",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return runExportHelm(cmd, svc, v, d) },
	}
	f := cmd.Flags()
	f.StringArray("context", nil, "kubeconfig context of a member cluster to export beside the hub, the current context (repeatable)")
	f.String("cluster", "", "export only the cluster of this name or context")
	f.Bool("allow-partial", false, "write the chart without the clusters that could not be read and the cluster-scoped kinds you may not list, listed in its NOTES.txt")
	f.String("name", "", "the umbrella chart's name (default pacto-installation)")
	f.String("version", "", "the chart's version (default: the installation revision, 1.0.0-r<12 hex of its content>)")
	f.StringP("output", "o", "", "the folder to write the chart to (default ./<name>, unless --push)")
	f.String("push", "", "push the chart as an OCI Helm chart to oci://<registry>/<path>, as <path>/<name>:<version>")
	f.String("sign-key", "", "sign the pushed chart with the `file` key: a PEM private key or a seed pacto key generate --purpose evidence wrote (default: keyless with your login)")
	f.String("issuer", "", "the approver signer's OIDC issuer a keyless signature uses, when the hub lists several")
	f.StringArray("pacto-namespace", nil, "a namespace where Pacto's objects live, read one by one when you may not list a kind cluster-wide (repeatable; the namespaces of the objects found are added)")
	f.String("registry", "", "the registry the members publish to, or its pacto-targets repository: read for the hub's approved members (default: the one the hub's detection advertises)")
	f.String("detected", "", "what the hub's operator detected, k8s:<namespace>/<name> of its <release>-detected ConfigMap: read for the registry it advertises (default: the one detection the hub holds)")
	f.String("delivery-namespace", delivery.PolicyNamespace, "namespace of the hub's delivery identities ConfigMap, which lists the approver signers")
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
func runExportHelm(cmd *cobra.Command, svc *app.Service, v *viper.Viper, d deps) error {
	f := cmd.Flags()
	push, _ := f.GetString("push")
	out, _ := f.GetString("output")
	var sign func() (publish.Signer, publish.BundleVerifier, error)
	if push != "" {
		var err error
		if sign, err = exportSigning(cmd, v, d); err != nil {
			return err
		}
	}
	opts := app.ExportHelmOptions{Members: exportMembers(cmd, svc, d)}
	opts.Contexts, _ = f.GetStringArray("context")
	opts.Cluster, _ = f.GetString("cluster")
	opts.AllowPartial, _ = f.GetBool("allow-partial")
	opts.Name, _ = f.GetString("name")
	opts.Version, _ = f.GetString("version")
	opts.Namespaces, _ = f.GetStringArray("pacto-namespace")
	res, err := svc.ExportHelm(cmd.Context(), opts)
	if r, ok := refusal.As(err); ok && r.Code == refusal.ExportClusterUnreachable {
		// R17-29 (RC18): the step past a cluster no context reaches is the caller's own command with --allow-partial,
		// every flag they set kept (fixing the context is the person's other way)
		c := *r
		c.CLI = callerStep(cmd, strings.TrimSpace(cmd.CommandPath()+" --allow-partial"), "")
		return &c
	}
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
		signer, verify, err := sign()
		if err != nil {
			return err
		}
		if o.Push, err = svc.PushExport(cmd.Context(), res, app.ExportPushOptions{Ref: push, Signer: signer, Verify: verify}); err != nil {
			return err
		}
	}
	if cmd.Flag(outputFormatKey).Value.String() == "json" {
		return printJSON(cmd, o)
	}
	printExportHelm(cmd, o)
	return nil
}

// exportSigning is how a pushed chart is signed: with --sign-key, else
// keyless with the person's fresh login under the hub's approver signer
// (--issuer picks one). What it can check is checked before any cluster is
// read; the returned func logs in.
func exportSigning(cmd *cobra.Command, v *viper.Viper, d deps) (func() (publish.Signer, publish.BundleVerifier, error), error) {
	f := cmd.Flags()
	if key, _ := f.GetString("sign-key"); key != "" {
		kp, err := loadTargetsKey(key)
		if err != nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--sign-key", err.Error())
		}
		return func() (publish.Signer, publish.BundleVerifier, error) {
			s, verify := app.KeyedExportSigning(kp)
			return s, verify, nil
		}, nil
	}
	ns, _ := f.GetString("delivery-namespace")
	issuer, _ := f.GetString("issuer")
	var p delivery.ClassPolicy
	dyn, err := d.newDynamic()
	if err == nil {
		p, err = (&app.Delivery{Dynamic: dyn, PolicyNamespace: ns, Now: time.Now}).ClassPolicy(cmd.Context())
	}
	signer, ok := pickSigner(p, issuer)
	switch {
	case err != nil:
		return nil, refusal.New(refusal.ArgumentInvalid, "--sign-key", "the hub's approver signers could not be read for a keyless signature ("+err.Error()+"): name --sign-key")
	case !ok && len(p.Signers) > 1:
		return nil, refusal.New(refusal.ArgumentInvalid, "--issuer", "pick the approver signer a keyless signature uses with --issuer, or name --sign-key")
	case !ok:
		return nil, refusal.New(refusal.ArgumentInvalid, "--sign-key", "every chart Pacto pushes is signed, and the hub lists no approver signer for a keyless signature "+
			"(delivery.identities.signers): name --sign-key")
	}
	return func() (publish.Signer, publish.BundleVerifier, error) {
		s, email, err := keylessLogin(cmd, v, d, signer, "an export", "the installation chart")
		if err != nil {
			return nil, nil, err
		}
		tr, _ := root.NewTrustedRootFromJSON([]byte(signer.TrustedRoot)) // keylessLogin parsed it
		return s, publish.PolicyVerifier(signing.Policy{Identity: email, Issuer: signer.Issuer, Root: tr}), nil
	}, nil
}

// exportMembers lists the hub's member clusters: from where --registry or
// --detected says they publish, else from the operator detection the
// current context holds (none when it holds none the caller may read).
func exportMembers(cmd *cobra.Command, svc *app.Service, d deps) func(context.Context) delivery.ClusterJoinList {
	registry, _ := cmd.Flags().GetString("registry")
	detected, _ := cmd.Flags().GetString("detected")
	ns, _ := cmd.Flags().GetString("delivery-namespace")
	namespaces, _ := cmd.Flags().GetStringArray("pacto-namespace")
	return func(ctx context.Context) delivery.ClusterJoinList {
		return svc.ClusterJoins(ctx, app.JoinOptions{Resolve: func(ctx context.Context) (app.JoinOptions, error) {
			if registry == "" && detected == "" {
				return detectedJoins(ctx, d, namespaces, ns)
			}
			_, opts, err := hubJoins(ctx, d, "", registry, detected, ns)
			return opts, err
		}})
	}
}

// detectedJoins are the joins of the hub the current context reaches, read
// through the one operator detection it holds; none when it holds none.
func detectedJoins(ctx context.Context, d deps, namespaces []string, policyNS string) (app.JoinOptions, error) {
	dyn, err := d.newDynamic()
	if err != nil {
		return app.JoinOptions{}, nil // ponytail: the hub's own read reports an unreachable hub
	}
	ref, err := app.FindDetection(ctx, dyn, namespaces)
	if err != nil || ref == "" {
		return app.JoinOptions{}, err
	}
	return app.JoinsOn(ctx, dyn, "", ref, policyNS)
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
		_, _ = fmt.Fprintf(w, "pushed %s@%s, signed; export recorded as %s, exported by %s\n", o.Push.Ref, o.Push.Digest, o.Push.Record, strings.Join(o.Push.Actors, ", "))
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
// joins, when set, lists the hub's members.
func mcpExport(svc *app.Service, d deps, transport string, joins *app.JoinOptions) pactomcp.ExportProvider {
	if transport != "stdio" {
		return nil
	}
	return func(ctx context.Context, a pactomcp.ExportArgs) (any, error) {
		members := func(ctx context.Context) delivery.ClusterJoinList {
			if joins != nil {
				return svc.ClusterJoins(ctx, *joins)
			}
			return svc.ClusterJoins(ctx, app.JoinOptions{Resolve: func(ctx context.Context) (app.JoinOptions, error) {
				return detectedJoins(ctx, d, a.PactoNamespace, delivery.PolicyNamespace)
			}})
		}
		res, err := svc.ExportHelm(ctx, app.ExportHelmOptions{Contexts: a.Context, Cluster: a.Cluster, AllowPartial: a.AllowPartial, Name: a.Name,
			Version: a.Version, Namespaces: a.PactoNamespace, Members: members})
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
