/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package loader

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"sync"

	"github.com/google/go-containerregistry/pkg/authn"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v5/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
)

// OCIPuller pulls Pacto contract bundles from OCI registries.
type OCIPuller struct {
	keychain   authn.Keychain
	clientOpts []oci.ClientOption
	insecure   []string // the hosts clientOpts reaches over plain HTTP
	// secretApprover answers who may grant the secret exceptions a pulled
	// bundle carries (settingsdecl.SecretApprover); nil is nobody, so an
	// exception never covers a secret.
	secretApprover func(ctx context.Context, repo, digest string) string

	indexOnce sync.Once
	index     *ociindex.Index
}

// revisionIndexEntries caps the shared index the operator reads contract
// revisions through. ponytail: one entry is a tagged bundle or one of its
// referrers (about 0.6 KiB), so 100,000 is about 60 MiB; raise it with the
// operator's memory limit for a fleet past that.
const revisionIndexEntries = 100_000

// Index is the registry index the operator reads contract revisions through
// (pkg/ociindex, #637 27j), built once over the puller's own keychain: one
// walk of a repository, then a delta per read instead of a full listing.
func (p *OCIPuller) Index() *ociindex.Index {
	p.indexOnce.Do(func() {
		reg := ociregistry.New(ocireferrer.Options{Keychain: p.keychain, Insecure: p.insecure})
		p.index = ociindex.New(reg, ociindex.Options{MaxEntries: revisionIndexEntries})
	})
	return p.index
}

// NewOCIPuller creates an OCIPuller with credentials resolved via the Pacto
// library keychain (env vars, pacto config, gh CLI, Docker config). The cloud
// workload-identity sources are skipped: a tenant's contract ref never rides
// on the operator's cloud identity.
func NewOCIPuller() *OCIPuller {
	creds := oci.EnvCredentialOptions()
	creds.SkipCloud = true
	p := &OCIPuller{keychain: oci.NewKeychain(creds)}
	if hosts := oci.EnvInsecureRegistries(); len(hosts) > 0 {
		p.clientOpts = []oci.ClientOption{oci.WithInsecureRegistries(hosts...)}
		p.insecure = hosts
	}
	return p
}

// InsecureRegistriesEnvVar names the comma-separated list of registry hosts to
// reach over plain HTTP (oci.EnvInsecureRegistries reads it). The operator
// passes the same variable on to the workloads it manages, so one chart value
// configures the controller and those workloads identically.
const InsecureRegistriesEnvVar = "PACTO_INSECURE_REGISTRIES"

// Pull fetches a Pacto bundle from an OCI registry reference.
// The ref may have an "oci://" prefix which is stripped.
// If the ref has no explicit tag or digest, the highest semver tag is resolved.
// An optional authOverride provides per-call credentials (e.g. from a K8s Secret).
func (p *OCIPuller) Pull(ctx context.Context, ref string, authOverride *authn.AuthConfig) (*LoadResult, error) {
	return p.pullWith(ctx, contract.TrimOCIScheme(ref), p.effectiveKeychain(authOverride))
}

// pullWith is [OCIPuller.Pull] with exactly the keychain kc: no default keychain is added behind it.
// opts add to the puller's own client options.
func (p *OCIPuller) pullWith(ctx context.Context, ref string, kc authn.Keychain, opts ...oci.ClientOption) (*LoadResult, error) {
	client := oci.NewClient(kc, slices.Concat(p.clientOpts, opts)...)

	// Resolve tag if not explicitly specified
	resolvedRef, err := oci.ResolveRef(ctx, client, ref, "")
	if err != nil {
		logging.LoggerFromContext(ctx).Warn("Tag resolution failed, using original ref", "ref", ref, "error", err)
		resolvedRef = ref
	} else if resolvedRef != ref {
		logging.LoggerFromContext(ctx).Info("Resolved OCI tag", "original", ref, "resolved", resolvedRef)
	}

	bundle, err := client.Pull(ctx, resolvedRef)
	if err != nil {
		return nil, fmt.Errorf("failed to pull %q: %w", resolvedRef, err)
	}

	// Resolve the OCI manifest digest for immutable identity tracking.
	var digest string
	if d, resolveErr := client.Resolve(ctx, resolvedRef); resolveErr == nil {
		digest = d
	} else {
		logging.LoggerFromContext(ctx).Warn("Failed to resolve OCI digest", "ref", resolvedRef, "error", resolveErr)
	}

	// A bundle pushed around the block kernel is never applied with a
	// credential in it; an exception counts only when a person the
	// installation trusts to approve signed the bundle.
	approve := func() string {
		if p.secretApprover == nil || digest == "" {
			return ""
		}
		return p.secretApprover(ctx, contract.OCIRepository(resolvedRef), digest)
	}
	if r := block.SecretsIn(bundle.FS, approve); r != nil {
		return nil, fmt.Errorf("refusing %q: %s: %w", resolvedRef, r.Code, r)
	}

	// Populate RawYAML from bundle FS if the client didn't set it
	rawYAML := bundle.RawYAML
	if len(rawYAML) == 0 && bundle.FS != nil {
		if data, readErr := fs.ReadFile(bundle.FS, "pacto.yaml"); readErr == nil {
			rawYAML = data
		}
	}

	return &LoadResult{
		Contract:       bundle.Contract,
		RawYAML:        rawYAML,
		BundleFS:       bundle.FS,
		ResolvedRef:    resolvedRef,
		ResolvedDigest: digest,
	}, nil
}

// ListTags returns all semver tags for an OCI repository, sorted descending.
// With the puller's own credentials the tags are read through its shared
// Index (a delta after the first walk); a repository the index cannot answer
// completely, or a Pacto's own pull secret (credentials the shared index
// does not hold), lists the repository directly.
func (p *OCIPuller) ListTags(ctx context.Context, ref string, authOverride *authn.AuthConfig) ([]string, error) {
	ref = contract.OCIRepository(ref)
	if authOverride == nil {
		ix := p.Index()
		if err := ix.Sync(ctx, ref); err == nil {
			if tags, c := ix.Tags(ref); c.Complete {
				return oci.FilterSemverTags(tags), nil
			}
		} else {
			logging.LoggerFromContext(ctx).Debug("The registry index could not read the repository, listing it directly", "ref", ref, "error", err)
		}
	}

	kc := p.effectiveKeychain(authOverride)
	client := oci.NewClient(kc, p.clientOpts...)

	tags, err := client.ListTags(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("failed to list tags for %q: %w", ref, err)
	}

	return oci.FilterSemverTags(tags), nil
}

// effectiveKeychain returns a keychain that prepends the override credentials (if any)
// before the default keychain configured at OCIPuller construction time.
func (p *OCIPuller) effectiveKeychain(authOverride *authn.AuthConfig) authn.Keychain {
	if authOverride == nil {
		return p.keychain
	}
	return authn.NewMultiKeychain(
		staticKeychain{auth: authOverride},
		p.keychain,
	)
}

// staticKeychain returns fixed credentials for all registries.
type staticKeychain struct {
	auth *authn.AuthConfig
}

func (k staticKeychain) Resolve(_ authn.Resource) (authn.Authenticator, error) {
	return authn.FromConfig(*k.auth), nil
}
