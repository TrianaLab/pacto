/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package producerinstaller

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/sigstore/sigstore-go/pkg/root"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/xpkg"
)

// maxProducers bounds one listing of the producer repositories.
const maxProducers = 1000

// UseRegistry points r at the producers published under registry
// (host/org), reached with keychain and over plain HTTP for hosts, whose
// signatures verify under tm.
func (r *Runner) UseRegistry(registry string, keychain authn.Keychain, hosts []string, tm root.TrustedMaterial) error {
	prefix := producer.Repository(registry, "")
	listing, err := ocireferrer.Open(prefix, ocireferrer.Options{Keychain: keychain, Insecure: hosts})
	if err != nil {
		return err
	}
	host, path, _ := strings.Cut(prefix, "/")
	reg := publish.NewClient(keychain, hosts...)
	r.Registry = reg
	r.List = func(ctx context.Context) ([]string, error) {
		names, err := ocireferrer.Catalog(ctx, listing, path, maxProducers)
		for i := range names {
			names[i] = host + "/" + names[i]
		}
		return names, err
	}
	r.Kept = func(ctx context.Context, pkg string) ([]string, error) {
		return xpkg.Compositions(ctx, pkg, hosts, keychain)
	}
	r.Signers = func(ctx context.Context, repo, digest string) ([]delivery.PublisherIdentity, error) {
		return publish.SignersOf(ctx, reg, tm, len(tm.RekorLogs()) > 0, repo, digest)
	}
	return nil
}

// ParsePublishers reads the signers trusted for producer, a YAML list of
// {name, issuer, subject}; no bytes trust none.
func ParsePublishers(raw []byte) ([]delivery.SignerRule, error) {
	var rules []delivery.SignerRule
	if err := yaml.UnmarshalStrict(raw, &rules); err != nil {
		return nil, fmt.Errorf("the producer publishers: %w", err)
	}
	return rules, nil
}
