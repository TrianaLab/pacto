package cli

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
)

// newEvidenceCommand builds the `pacto evidence` command group: produce, verify,
// serve and send signed evidence envelopes. keygen mints an Ed25519 or ML-DSA signing
// keypair, sign wraps an EvidenceSet in a signed envelope, verify checks one
// against a trust store, serve runs the ingestion host and send posts an
// envelope to one.
func newEvidenceCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "evidence",
		Short: "Sign, verify, serve and send external evidence envelopes",
		Long: "Produce and verify the signed, versioned envelopes that carry a Pacto " +
			"EvidenceSet from a remote or disconnected environment to a platform that " +
			"ingests it. Keys are Ed25519; the wire format is defined by pkg/evidenceenvelope.",
	}
	cmd.AddCommand(newEvidenceKeygenCommand(svc, v))
	cmd.AddCommand(newEvidenceSignCommand(svc, v))
	cmd.AddCommand(newEvidenceVerifyCommand(svc, v))
	cmd.AddCommand(newEvidenceServeCommand(svc, v))
	cmd.AddCommand(newEvidenceSendCommand(svc, v))
	cmd.AddCommand(newEvidenceProvisionedCommand(svc, v))
	cmd.AddCommand(newEvidenceUsageCommand(svc, v))
	return cmd
}

func newEvidenceProvisionedCommand(svc *app.Service, _ *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "provisioned",
		Short: "Write an EvidenceSet that reports a resource's provisioning state",
		Long: "Writes an EvidenceSet that reports the provisioning state of the resource a " +
			"consumer's configuration reference or dependency asked for. Sign it with pacto " +
			"evidence sign and post it with pacto evidence send. Any adapter (a CI job, a " +
			"controller, a script) can run it; Pacto keeps no provider-specific code. The " +
			"subject defaults to <repository>/<environment or default>/<kind>/<name>, so each " +
			"resource keeps its own latest report. Prints the EvidenceSet JSON.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := app.ProvisionedOptions{}
			opts.ContractRef, _ = cmd.Flags().GetString("contract")
			opts.Configuration, _ = cmd.Flags().GetString("configuration")
			opts.Dependency, _ = cmd.Flags().GetString("dependency")
			opts.Provider, _ = cmd.Flags().GetString("provider")
			opts.Phase, _ = cmd.Flags().GetString("phase")
			opts.ExternalRef, _ = cmd.Flags().GetString("external-ref")
			opts.Environment, _ = cmd.Flags().GetString("environment")
			opts.Subject, _ = cmd.Flags().GetString("subject")
			opts.Outcome, _ = cmd.Flags().GetString("outcome")
			opts.Collector, _ = cmd.Flags().GetString("collector")
			opts.UsageNotReported, _ = cmd.Flags().GetBool("usage-not-reported")
			opts.Mismatches, _ = cmd.Flags().GetStringArray("mismatch-path")
			opts.Reason, _ = cmd.Flags().GetString("reason")
			opts.Status, _ = cmd.Flags().GetStringToString("status")
			opts.Cluster = producedClusterFlags(cmd)
			var err error
			if opts.ObservedAt, err = observedAtFlag(cmd); err != nil {
				return err
			}
			if at, _ := cmd.Flags().GetString("expires-at"); at != "" {
				t, err := time.Parse(time.RFC3339, at)
				if err != nil {
					return fmt.Errorf("invalid --expires-at: %w", err)
				}
				opts.ExpiresAt = &t
			}
			set, err := svc.ProvisionedEvidence(opts)
			if err != nil {
				return err
			}
			// A wire artifact for sign: always JSON, like sign's envelope.
			return printJSON(cmd, set)
		},
	}
	cmd.Flags().String("contract", "", "consumer contract revision: oci://<repo>@sha256:<digest>")
	cmd.Flags().String("configuration", "", "consumer configuration (with a ref) that asked for the resource")
	cmd.Flags().String("dependency", "", "consumer dependency that asked for the resource")
	cmd.Flags().String("provider", "", "provider slug (lowercase letters, digits and hyphens)")
	cmd.Flags().String("phase", "", "provisioning phase: Requested, Provisioning, Ready, Failed or Deleting")
	cmd.Flags().String("external-ref", "", "opaque handle of the resource at the provider (at most 253 printable bytes)")
	cmd.Flags().String("environment", "", "consumer environment the resource serves")
	cmd.Flags().String("subject", "", "EvidenceSet subject (defaults to <repository>/<environment or default>/<kind>/<name>)")
	cmd.Flags().String("outcome", "Observed", "collection outcome: Observed, Unsupported, Failed, Stale or Insufficient; anything but Observed carries no phase")
	cmd.Flags().String("observed-at", "", "observation timestamp (RFC3339; defaults to now)")
	cmd.Flags().String("collector", "", "collector id recorded as provenance (defaults to pacto)")
	cmd.Flags().Bool("usage-not-reported", false, "state that this adapter reports no usage for the resource, so readers tell it apart from a gap")
	cmd.Flags().String("expires-at", "", "when the resource stops being usable unless renewed, such as a certificate's end of validity (RFC3339); within 14 days it raises PROVISIONING_EXPIRING")
	cmd.Flags().String("reason", "", "why the resource is not Ready, in the provider's words (at most 256 printable bytes, never a URL with credentials)")
	cmd.Flags().StringArray("mismatch-path", nil, "dot path where the resource observed after apply differs from the request (repeatable, at most 20; paths only, a value with a colon, an equals sign or a space is refused)")
	cmd.Flags().StringToString("status", nil, "status value at a path the offering's interface declares in outputs.status, as path=value (at most 16 values of 512 bytes, never a URL with credentials); a use's x-pacto-fills reads it")
	cmd.Flags().String("cluster-uid", "", "for an environment whose offering produces a cluster: the produced cluster's uid")
	cmd.Flags().String("cluster-oidc-issuer", "", "the OIDC issuer of the produced cluster's service account tokens")
	cmd.Flags().String("cluster-member-key", "", "the id of the key the produced cluster's member Pacto signs with")
	cmd.Flags().String("cluster-kubeconfig-secret", "", "namespace/name of the Secret holding the produced cluster's kubeconfig (named, never read)")
	_ = cmd.MarkFlagRequired("contract")
	return cmd
}

// producedClusterFlags is the produced cluster the --cluster-* flags name,
// nil when none is set; validation refuses one with a field missing.
func producedClusterFlags(cmd *cobra.Command) *evidence.ProducedCluster {
	var c evidence.ProducedCluster
	c.UID, _ = cmd.Flags().GetString("cluster-uid")
	c.OIDCIssuer, _ = cmd.Flags().GetString("cluster-oidc-issuer")
	c.MemberKeyID, _ = cmd.Flags().GetString("cluster-member-key")
	c.KubeconfigSecret, _ = cmd.Flags().GetString("cluster-kubeconfig-secret")
	if c == (evidence.ProducedCluster{}) {
		return nil
	}
	return &c
}

// observedAtFlag parses --observed-at; empty means now.
func observedAtFlag(cmd *cobra.Command) (time.Time, error) {
	at, _ := cmd.Flags().GetString("observed-at")
	if at == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --observed-at: %w", err)
	}
	return t, nil
}

func newEvidenceUsageCommand(svc *app.Service, _ *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Write an EvidenceSet that reports a resource's usage and cost",
		Long: "Writes an EvidenceSet that reports how much of the resource a consumer's " +
			"configuration reference or dependency asked for is used, and what it costs. Sign it " +
			"with pacto evidence sign and post it with pacto evidence send; the signing key needs " +
			"ResourceUsage in allowedObservationKinds. Pacto never sums or converts the figures. " +
			"The subject defaults to <repository>/<environment or default>/usage/<kind>/<name>, so " +
			"a usage report never replaces the resource's provisioning report. Prints the EvidenceSet JSON.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := app.UsageOptions{}
			opts.ContractRef, _ = cmd.Flags().GetString("contract")
			opts.Configuration, _ = cmd.Flags().GetString("configuration")
			opts.Dependency, _ = cmd.Flags().GetString("dependency")
			opts.Provider, _ = cmd.Flags().GetString("provider")
			opts.ExternalRef, _ = cmd.Flags().GetString("external-ref")
			opts.Environment, _ = cmd.Flags().GetString("environment")
			opts.Subject, _ = cmd.Flags().GetString("subject")
			opts.Outcome, _ = cmd.Flags().GetString("outcome")
			opts.Collector, _ = cmd.Flags().GetString("collector")
			var err error
			if opts.ObservedAt, err = observedAtFlag(cmd); err != nil {
				return err
			}
			metrics, _ := cmd.Flags().GetStringArray("metric")
			for _, m := range metrics {
				um, err := parseUsageMetric(m)
				if err != nil {
					return err
				}
				opts.Metrics = append(opts.Metrics, um)
			}
			if c, _ := cmd.Flags().GetString("cost"); c != "" {
				parts := strings.Split(c, ":")
				if len(parts) != 3 {
					return fmt.Errorf("invalid --cost %q: want amount:CURRENCY:period, such as 212.40:USD:P30D", c)
				}
				opts.Cost = &evidence.UsageCost{Amount: parts[0], Currency: parts[1], Period: parts[2]}
			}
			set, err := svc.UsageEvidence(opts)
			if err != nil {
				return err
			}
			return printJSON(cmd, set)
		},
	}
	cmd.Flags().String("contract", "", "consumer contract revision: oci://<repo>@sha256:<digest>")
	cmd.Flags().String("configuration", "", "consumer configuration (with a ref) that asked for the resource")
	cmd.Flags().String("dependency", "", "consumer dependency that asked for the resource")
	cmd.Flags().String("provider", "", "provider slug (lowercase letters, digits and hyphens)")
	cmd.Flags().String("external-ref", "", "opaque handle of the resource at the provider (at most 253 printable bytes)")
	cmd.Flags().String("environment", "", "consumer environment the resource serves")
	cmd.Flags().StringArray("metric", nil, "a measured quantity as name=value[:unit], such as storage-used=31:Gi (repeatable, at most 16)")
	cmd.Flags().String("cost", "", "cost as amount:CURRENCY:period, such as 212.40:USD:P30D (ISO 4217 code, ISO 8601 period from P1D to P1Y)")
	cmd.Flags().String("subject", "", "EvidenceSet subject (defaults to <repository>/<environment or default>/usage/<kind>/<name>)")
	cmd.Flags().String("outcome", "Observed", "collection outcome: Observed, Unsupported, Failed, Stale or Insufficient; anything but Observed carries no figures")
	cmd.Flags().String("observed-at", "", "observation timestamp (RFC3339; defaults to now)")
	cmd.Flags().String("collector", "", "collector id recorded as provenance (defaults to pacto)")
	_ = cmd.MarkFlagRequired("contract")
	return cmd
}

// parseUsageMetric parses name=value[:unit].
func parseUsageMetric(s string) (evidence.UsageMetric, error) {
	name, rest, ok := strings.Cut(s, "=")
	if !ok {
		return evidence.UsageMetric{}, fmt.Errorf("invalid --metric %q: want name=value[:unit], such as storage-used=31:Gi", s)
	}
	value, unit, _ := strings.Cut(rest, ":")
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return evidence.UsageMetric{}, fmt.Errorf("invalid --metric %q: the value must be a number", s)
	}
	return evidence.UsageMetric{Name: name, Value: v, Unit: unit}, nil
}

func newEvidenceServeCommand(svc *app.Service, _ *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the evidence ingestion host",
		Long: "Starts an HTTP host that accepts signed evidence envelopes at " +
			"POST /api/evidence/v1/envelopes, verifies them against --trust, evaluates " +
			"the carried evidence against its resolved contract and publishes accepted " +
			"records to the contract registry: as OCI 1.1 referrers of the exact contract " +
			"revision each report is about where the registry serves them, as write-once " +
			"tags in <prefix>pacto-evidence otherwise. Every --subject is an immutable " +
			"oci://<repo>@sha256:<digest> reference; every --subject-prefix " +
			"(oci://<registry>/<path>/) accepts evidence for any immutable revision " +
			"published under it, with no restart, and records each subject in " +
			"<prefix>pacto-evidence. Set --subject or --subject-prefix. The registry is the only durable " +
			"store, so the host keeps no local state and survives restarts. GET " +
			".../health is an always-200 liveness probe; .../ready reports 503 while an " +
			"exact subject cannot be resolved, a prefix ledger cannot be listed or a " +
			"registry cannot be probed (a prefix with an empty ledger is probed at its " +
			"first commit); .../producers " +
			"advertises trusted producer ids; .../targets exposes the latest accepted " +
			"targets. Registry credentials come from the same sources as `pacto pull`. " +
			"Exactly one server may write to a subject set. Serves until interrupted.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := app.ServeOptions{}
			opts.TrustPath, _ = cmd.Flags().GetString("trust")
			opts.TrustManagedPath, _ = cmd.Flags().GetString("trust-managed")
			opts.Subjects, _ = cmd.Flags().GetStringArray("subject")
			opts.SubjectPrefixes, _ = cmd.Flags().GetStringArray("subject-prefix")
			if len(opts.Subjects) == 0 && len(opts.SubjectPrefixes) == 0 {
				return errors.New("set --subject or --subject-prefix")
			}
			opts.Producers, _ = cmd.Flags().GetStringArray("producer")
			cluster, err := serveClusterFlags(cmd)
			if err != nil {
				return err
			}
			opts.Cluster = cluster
			addr := listenAddress(cmd)
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "evidence ingestion host listening on http://%s\n", addr)
			return svc.ServeEvidenceOnListener(cmd.Context(), ln, opts)
		},
	}
	cmd.Flags().Int("port", 8686, "port to listen on (127.0.0.1); superseded by --listen-address")
	cmd.Flags().String("listen-address", "", "host:port to listen on (supersedes --port)")
	cmd.Flags().String("trust", "", "trust store: a public-key file or a directory of <keyId>.pub files")
	cmd.Flags().String("trust-managed", "", "directory of the trust config Pacto writes for the keys it issues (trust.yaml), merged with --trust; a key id in both is refused")
	cmd.Flags().StringArray("subject", nil, "exact contract revision evidence is stored on: oci://<repo>@sha256:<digest> (repeatable; set --subject or --subject-prefix)")
	cmd.Flags().StringArray("subject-prefix", nil, "registry prefix whose immutable revisions evidence may be stored on: oci://<registry>/<path>/ (repeatable)")
	cmd.Flags().StringArray("producer", nil, "advertised trusted producer id (repeatable)")
	cmd.Flags().String("cluster-id", "", "the kube-system namespace UID of the cluster this server runs in; the operator sets it")
	cmd.Flags().String("cluster-name", "", "display name of that cluster (needs --cluster-id)")
	cmd.Flags().String("cluster-name-source", "", "how the name was found: node-label, context, file or uid (needs --cluster-id)")
	_ = cmd.MarkFlagRequired("trust")
	return cmd
}

// serveClusterFlags reads the --cluster-* flags; nil when --cluster-id is unset.
func serveClusterFlags(cmd *cobra.Command) (*evidenceingest.ClusterDTO, error) {
	id, _ := cmd.Flags().GetString("cluster-id")
	name, _ := cmd.Flags().GetString("cluster-name")
	source, _ := cmd.Flags().GetString("cluster-name-source")
	switch {
	case id != "":
		return &evidenceingest.ClusterDTO{ID: id, Name: name, NameSource: source}, nil
	case name != "" || source != "":
		return nil, fmt.Errorf("--cluster-name and --cluster-name-source need --cluster-id")
	}
	return nil, nil
}

// listenAddress resolves the serve bind address: --listen-address wins; else
// 127.0.0.1:<port> keeps --port working.
func listenAddress(cmd *cobra.Command) string {
	if addr, _ := cmd.Flags().GetString("listen-address"); addr != "" {
		return addr
	}
	port, _ := cmd.Flags().GetInt("port")
	return fmt.Sprintf("127.0.0.1:%d", port)
}

func newEvidenceSendCommand(svc *app.Service, _ *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "send <envelope.json>",
		Short: "Post a signed envelope to an ingestion host",
		Long: "Reads a signed envelope JSON file and POSTs it to an ingestion host's " +
			"--url. Prints the host's JSON response and exits non-zero on a non-2xx status.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			url, _ := cmd.Flags().GetString("url")
			res, err := svc.SendEvidence(cmd.Context(), url, args[0])
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), res.Body)
			if res.StatusCode < 200 || res.StatusCode >= 300 {
				return fmt.Errorf("ingestion host returned status %d", res.StatusCode)
			}
			return nil
		},
	}
	cmd.Flags().String("url", "", "ingestion host envelope endpoint URL")
	_ = cmd.MarkFlagRequired("url")
	return cmd
}

func newEvidenceKeygenCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "keygen",
		Short: "Generate an Ed25519 or ML-DSA signing keypair",
		Long: "Writes the private key to <keyId>.key (0600) and the public key " +
			"into --out. --algorithm ed25519 (the default) writes a base64 seed; mlDsa44, " +
			"mlDsa65 or mlDsa87 writes a post-quantum ML-DSA key (FIPS 204) as a PKCS#8 PEM, " +
			"with larger keys and signatures. With --producer, the public key is written as " +
			"<producer>__<keyId>.pub, which binds the key to that producer in the trust " +
			"store. Hand that file to the platform. Sign with the SAME --producer and " +
			"--key-id. With no --producer, a bare <keyId>.pub binds the key to a producer " +
			"named after the key id (the single-producer default).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, _ := cmd.Flags().GetString("out")
			keyID, _ := cmd.Flags().GetString("key-id")
			producer, _ := cmd.Flags().GetString("producer")
			force, _ := cmd.Flags().GetBool("force")
			alg, _ := cmd.Flags().GetString("algorithm")
			kp, err := svc.GenerateKey(dir, producer, keyID, alg, force)
			if err != nil {
				return err
			}
			return printEvidenceKeygen(cmd, kp, v.GetString(outputFormatKey))
		},
	}
	cmd.Flags().String("out", ".", "directory to write the keypair into")
	cmd.Flags().String("key-id", "", "key id (defaults to a fingerprint of the public key)")
	cmd.Flags().String("producer", "", "producer id to bind the key to (writes <producer>__<keyId>.pub)")
	cmd.Flags().Bool("force", false, "overwrite existing key files instead of failing")
	cmd.Flags().String("algorithm", "ed25519", "key algorithm: "+strings.Join(app.EvidenceKeyAlgorithms(), ", "))
	return cmd
}

func newEvidenceSignCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sign <evidence.json>",
		Short: "Sign an EvidenceSet into a signed envelope",
		Long: "Reads an EvidenceSet JSON file (- reads stdin), wraps it in an envelope signed with --key (Ed25519 or ML-DSA) and " +
			"prints the envelope JSON. Only --issued-at is non-deterministic (it defaults " +
			"to now), so pinning it is enough to make re-signing the same evidence produce " +
			"a byte-identical envelope.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := app.SignOptions{EvidencePath: args[0], Stdin: cmd.InOrStdin()}
			opts.KeyPath, _ = cmd.Flags().GetString("key")
			opts.KeyID, _ = cmd.Flags().GetString("key-id")
			opts.ProducerID, _ = cmd.Flags().GetString("producer")
			opts.ProducerVersion, _ = cmd.Flags().GetString("producer-version")
			opts.ID, _ = cmd.Flags().GetString("id")
			seq, _ := cmd.Flags().GetUint64("sequence")
			opts.Sequence = seq
			opts.TTL, _ = cmd.Flags().GetDuration("ttl")
			if issued, _ := cmd.Flags().GetString("issued-at"); issued != "" {
				t, err := time.Parse(time.RFC3339, issued)
				if err != nil {
					return fmt.Errorf("invalid --issued-at: %w", err)
				}
				opts.IssuedAt = t
			}
			env, err := svc.SignEvidence(opts)
			if err != nil {
				return err
			}
			// The signed envelope is a wire artifact — always emit exact JSON so it
			// stays verifiable regardless of --output-format.
			return printJSON(cmd, env)
		},
	}
	cmd.Flags().String("key", "", "path to the private key file")
	cmd.Flags().String("key-id", "", "producer key id (must match the trust-store entry)")
	cmd.Flags().String("producer", "", "producer id")
	cmd.Flags().String("producer-version", "", "producer version (optional)")
	cmd.Flags().String("id", "", "envelope id (defaults to a hash over the API version, producer id, sequence and evidence, so two producers reporting identical evidence never collide)")
	cmd.Flags().Uint64("sequence", 0, "producer-scoped monotonic sequence; each report must be strictly greater than the producer's last")
	cmd.Flags().String("issued-at", "", "issued-at timestamp (RFC3339; defaults to now)")
	cmd.Flags().Duration("ttl", 24*time.Hour, "validity window; 0 disables expiry")
	_ = cmd.MarkFlagRequired("key")
	return cmd
}

func newEvidenceVerifyCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verify <envelope.json>",
		Short: "Verify a signed evidence envelope against a trust store",
		Long: "Decodes an envelope and verifies its signature, freshness and trust against " +
			"a --trust public-key file or directory of <keyId>.pub files. Exits non-zero " +
			"when verification fails.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			trust, _ := cmd.Flags().GetString("trust")
			format := v.GetString(outputFormatKey)
			result, err := svc.VerifyEnvelope(app.VerifyOptions{EnvelopePath: args[0], TrustPath: trust})
			if err != nil {
				return err
			}
			if err := printEvidenceVerify(cmd, result, format); err != nil {
				return err
			}
			if !result.OK {
				return fmt.Errorf("verification failed: %s", result.Reason)
			}
			return nil
		},
	}
	cmd.Flags().String("trust", "", "trust store: a public-key file or a directory of <keyId>.pub files")
	_ = cmd.MarkFlagRequired("trust")
	return cmd
}

func printEvidenceKeygen(cmd *cobra.Command, kp app.KeyPair, format string) error {
	return formatResult(cmd, format, kp, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(w, "key id:      %s\n", kp.KeyID)
		_, _ = fmt.Fprintf(w, "private key: %s\n", kp.PrivateKeyPath)
		_, _ = fmt.Fprintf(w, "public key:  %s\n", kp.PublicKeyPath)
		_, _ = fmt.Fprintf(w, "algorithm:   %s\n", kp.Algorithm)
		return nil
	}, nil)
}

func printEvidenceVerify(cmd *cobra.Command, r app.VerifyResult, format string) error {
	return formatResult(cmd, format, r, func() error {
		w := cmd.OutOrStdout()
		if r.OK {
			_, _ = fmt.Fprintf(w, "ok: envelope %s from %s (key %s) is valid\n", r.ID, r.Producer, r.KeyID)
		} else {
			_, _ = fmt.Fprintf(w, "FAILED: %s\n", r.Reason)
		}
		return nil
	}, nil)
}
