/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package settingsdecl reads and verifies the signed declarations the
// installation publishes to OCI (settings, agent access, adoption, the
// platform map and its gates) with nothing but the public pkg/ seams, so
// the Crossplane provider adapter seeds a child installation's settings
// without the operator's internals.
package settingsdecl

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v5/pkg/block"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// DigestAnnotation names the applied declaration on what it was applied to.
const DigestAnnotation = "pacto.trianalab.io/settings-digest"

// ClassPolicyFrom reads the delivery identity policy from the ConfigMap key
// names, as clients read it.
func ClassPolicyFrom(r client.Reader, key types.NamespacedName) func(context.Context) (core.ClassPolicy, error) {
	return func(ctx context.Context) (core.ClassPolicy, error) {
		var cm corev1.ConfigMap
		if err := r.Get(ctx, key, &cm); err != nil {
			return core.ClassPolicy{}, err
		}
		return core.ParseClassPolicy([]byte(cm.Data[core.PolicyKey]))
	}
}

// SecretApprover is who may grant the secret exceptions a block artifact
// carries, read from reg: a person the delivery identity policy read reads
// lets approve, whose keyless signature on repo@digest verifies
// (publish.SecretApprover). Nobody ("") when no policy is configured or it
// cannot be read, so an exception then covers nothing. The operator's
// contract loader and the Crossplane adapter ask it.
func SecretApprover(reg publish.Registry, read func(context.Context) (core.ClassPolicy, error)) func(ctx context.Context, repo, digest string) string {
	return func(ctx context.Context, repo, digest string) string {
		if read == nil {
			return ""
		}
		policy, err := read(ctx)
		if err != nil {
			return ""
		}
		return publish.SecretApprover(ctx, reg, repo, digest, policy)
	}
}

// Open verifies bundle under the approver signers read, as an approver the
// policy names, and decodes its values: the tag it was signed for, the keys
// they change against was, or why the declaration is not applied. An
// agent's declaration (signed by the approver it acts for) never changes a
// sensitive key.
func Open(ctx context.Context, read func(context.Context) (core.ClassPolicy, error), bundle []byte, was map[string]any) (map[string]any, string, []string, string) {
	var policy core.ClassPolicy
	var err error
	if read != nil {
		policy, err = read(ctx)
	}
	if err == nil && len(policy.Signers) == 0 {
		err = errors.New("no approver signer is configured")
	}
	if err != nil {
		return nil, "", nil, "the approver signers could not be read: " + err.Error()
	}
	d, err := Verified(bundle, "", policy)
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	if err != nil {
		return nil, "", nil, "it does not verify: " + err.Error()
	}
	changed := block.ChangedKeys(was, values)
	if needs := block.Covered(block.SensitiveKeys(block.DocumentOf(block.KindSettings)), changed); len(needs) > 0 && d.Agent {
		return nil, "", nil, string(refusal.SettingNeedsPerson) + ": only a person changes " + strings.Join(needs, ", ") + ", and an agent published it on behalf of " + cmp.Or(d.OnBehalfOf, "nobody")
	}
	return values, d.Tag, changed, ""
}

// Verified opens bundle as the declaration of kind ("" for the settings)
// once a signer of policy signed it as an approver the policy names.
func Verified(bundle []byte, kind string, policy core.ClassPolicy) (core.SettingsDeclaration, error) {
	d, _, err := VerifiedBy(bundle, kind, policy)
	return d, err
}

// VerifiedBy is Verified, also returning the approver who signed.
func VerifiedBy(bundle []byte, kind string, policy core.ClassPolicy) (core.SettingsDeclaration, string, error) {
	var who core.PublisherIdentity
	d, err := core.OpenDeclaration(bundle, kind, func(b []byte) error {
		var errs []error
		for _, s := range policy.Signers {
			id, _, err := signing.VerifyPerson(b, s.Issuer, s.TrustedRoot)
			if err == nil {
				who = id
				return nil
			}
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	})
	var source core.ClassSource
	if err == nil {
		_, source, err = core.ApproverIdentity(who.Issuer, who.Subject, policy)
	}
	if err == nil && source != core.ClassByUser {
		err = errors.New(who.Subject + " is no approver the policy names")
	}
	return d, who.Subject, err
}

// Newest reads the newest settings-<n> declaration of repo: its bundle and
// manifest digest, "" when the repository holds none.
func Newest(repo *remote.Repository) func(context.Context) ([]byte, string, error) {
	return NewestOf(repo, core.SettingsTagPrefix)
}

// NewestOf reads the newest <prefix><n> declaration in repo: its bundle
// and manifest digest, "" when none is published.
func NewestOf(repo *remote.Repository, prefix string) func(context.Context) ([]byte, string, error) {
	return func(ctx context.Context) ([]byte, string, error) {
		tags, err := ocireferrer.Tags(ctx, repo, prefix)
		if ocireferrer.RepositoryNotFound(err) {
			return nil, "", nil
		}
		tag, _ := core.NewestTag(tags, prefix)
		if err != nil || tag == "" {
			return nil, "", err
		}
		return FetchDeclaration(ctx, repo, tag)
	}
}

// FetchDeclaration reads the declaration tag names in repo: its bundle and
// manifest digest. A declaration signed for another tag (an older one, or
// another document's, re-tagged) is refused: the signature the reader
// checks next covers the tag it was published under.
func FetchDeclaration(ctx context.Context, repo *remote.Repository, tag string) ([]byte, string, error) {
	bundle, desc, err := ocireferrer.Fetch(ctx, repo, tag, core.SettingsArtifactType, 2*core.MaxSettingsBytes)
	if err == nil {
		err = core.CheckDeclarationTag(bundle, tag)
	}
	if err != nil {
		return nil, "", err
	}
	return bundle, desc.Digest.String(), nil
}

// Seed reads the settings another installation starts with: the newest
// declaration newest returns for its registry, verified under the approver
// signers of policy as the reconciler verifies its own. It returns the
// values and the declaration's digest, nil and "" when the registry holds
// none, or why a published declaration is not taken (it does not verify,
// or an agent set a sensitive key). The provider adapter seeds a child
// installation's chart values with it.
func Seed(newest func(ctx context.Context, registry string) ([]byte, string, error),
	policy func(context.Context) (core.ClassPolicy, error)) func(context.Context, string) (map[string]any, string, string, error) {
	return func(ctx context.Context, registry string) (map[string]any, string, string, error) {
		bundle, digest, err := newest(ctx, registry)
		if err != nil || digest == "" {
			return nil, "", "", err
		}
		values, _, _, why := Open(ctx, policy, bundle, nil)
		if why != "" {
			return nil, "", "the settings declaration " + digest + " in " + registry + " is not taken: " + why, nil
		}
		return values, digest, "", nil
	}
}
