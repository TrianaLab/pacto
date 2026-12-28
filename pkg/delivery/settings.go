package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/predicate"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The signed settings declaration: the installation's whole values
// document, signed by who published it, pushed as one artifact per
// settings-<n> tag of <registry>/pacto-settings. The operator reconciles the
// newest one it verifies.
const (
	PredicateSettings    = predicate.Settings
	SettingsArtifactType = "application/vnd.pacto.settings.v1+yaml"
	SettingsTagPrefix    = "settings-"
	// LadderTagPrefix tags each platform map declaration, ladder-<n> of
	// <registry>/pacto-ladder, signed the same way.
	LadderTagPrefix = "ladder-"
	// AgentAccessTagPrefix tags each agent-access grant, agent-access-<n>
	// of <registry>/pacto-agent-access.
	AgentAccessTagPrefix = "agent-access-"
	// MaxSettingsBytes bounds a declaration's values document.
	MaxSettingsBytes = 256 << 10
)

// SettingsDeclaration is the predicate: the values document (YAML) and who
// published it. RollbackOf names the digest of the declaration whose values
// it publishes again, "" for a new document.
type SettingsDeclaration struct {
	Values     string `json:"values"`
	Agent      bool   `json:"agent,omitempty"`
	OnBehalfOf string `json:"onBehalfOf,omitempty"`
	RollbackOf string `json:"rollbackOf,omitempty"`
	// Kind is the block kind a declaration of another installation
	// document carries (ladder, policy), "" for the settings: a reader of
	// one kind refuses another's, so a signed platform map is never read as
	// settings.
	Kind string `json:"kind,omitempty"`
	// Tag is the <prefix><n> tag the declaration is published under, which
	// names the document (a gate or placement name) and its sequence: a
	// reader refuses it under any other tag, so an older or another
	// document's declaration re-tagged as the newest is never read
	// (sec-c p12 F1, F5).
	Tag string `json:"tag"`
}

// ErrDeclarationRetagged is a declaration read under a tag it was not
// signed for.
var ErrDeclarationRetagged = errors.New(string(refusal.DeclarationReplayed) + ": the declaration was signed for another tag")

// CheckDeclarationTag refuses bundle, read under tag, unless the
// declaration it carries was signed for tag. It does not verify the
// signature: the reader verifies the same bytes next (OpenDeclaration).
func CheckDeclarationTag(bundle []byte, tag string) error {
	var st SettingsStatement
	if _, err := openStatement(bundle, PredicateSettings, &st); err != nil {
		return err
	}
	if st.Predicate.Tag != tag {
		return fmt.Errorf("%w: %s holds the declaration signed for %q", ErrDeclarationRetagged, tag, st.Predicate.Tag)
	}
	return nil
}

// TagSeq is the sequence n of a <prefix><n> tag, 0 when it ends in none.
func TagSeq(tag string) int {
	n, err := strconv.Atoi(tag[strings.LastIndex(tag, "-")+1:])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// SettingsStatement is a signed settings declaration; its one subject is
// settings.yaml with the sha256 of the values.
type SettingsStatement = PredicateStatement[SettingsDeclaration]

// settingsSubject is the subject a declaration of values names.
func settingsSubject(values string) []Subject {
	return []Subject{{Name: "settings.yaml", Digest: map[string]string{"sha256": strings.TrimPrefix(sha256Hex([]byte(values)), "sha256:")}}}
}

// SignSettings signs d and returns the bundle.
func SignSettings(ctx context.Context, s Signer, d SettingsDeclaration) ([]byte, error) {
	if len(d.Values) > MaxSettingsBytes {
		return nil, fmt.Errorf("the values document is %s, more than %d", words.Count(len(d.Values), "byte", "bytes"), MaxSettingsBytes)
	}
	bundle, _, err := signStatement(ctx, s, SettingsStatement{Type: StatementType, Subject: settingsSubject(d.Values),
		PredicateType: PredicateSettings, Predicate: d})
	return bundle, err
}

// OpenDeclaration verifies the declaration bundle of kind ("" for the
// settings) with verify and returns it, once its subject is the digest of
// its values: one that declares another kind is refused, and so is one
// whose values carry a credential (block.SecretInBlock), so a declaration
// pushed around the block kernel is never applied with a secret in it.
func OpenDeclaration(bundle []byte, kind string, verify func(bundle []byte) error) (SettingsDeclaration, error) {
	var st SettingsStatement
	if _, err := openStatement(bundle, PredicateSettings, &st); err != nil {
		return SettingsDeclaration{}, err
	}
	if st.Predicate.Kind != kind {
		return SettingsDeclaration{}, fmt.Errorf("it declares %s, not %s", cmp.Or(st.Predicate.Kind, "settings"), cmp.Or(kind, "settings"))
	}
	if err := verify(bundle); err != nil {
		return SettingsDeclaration{}, fmt.Errorf("signature: %w", err)
	}
	want := settingsSubject(st.Predicate.Values)[0]
	if len(st.Subject) != 1 || st.Subject[0].Name != want.Name || st.Subject[0].Digest["sha256"] != want.Digest["sha256"] {
		return SettingsDeclaration{}, errors.New("its subject is not the digest of the values it carries")
	}
	if r := block.RefuseSecrets(block.ScanSecrets(map[string][]byte{"settings.yaml": []byte(st.Predicate.Values)}, time.Now(), nil)); r != nil { // a declaration carries no exception
		return SettingsDeclaration{}, r
	}
	return st.Predicate, nil
}

// NewestSettingsTag is the settings-<n> tag with the highest n among tags
// and that n, ("", 0) when none is one.
func NewestSettingsTag(tags []string) (string, int) { return NewestTag(tags, SettingsTagPrefix) }

// NewestTag is the <prefix><n> tag with the highest n among tags and that
// n, ("", 0) when none is one.
func NewestTag(tags []string, prefix string) (string, int) {
	newest, high := "", 0
	for _, t := range tags {
		rest, ok := strings.CutPrefix(t, prefix)
		n, err := strconv.Atoi(rest)
		if ok && err == nil && n > high && strconv.Itoa(n) == rest {
			newest, high = t, n
		}
	}
	return newest, high
}

// SettingsValuesTag tags the values of the newest verified settings
// declaration the operator pushes to <registry>/pacto-settings-values, the
// artifact a GitOps tool that applies Pacto's release reads.
const SettingsValuesTag = "values"

// SettingsGitOpsPath is how the GitOps tool product ("Argo CD" or "Flux")
// that applies Pacto's release reads the settings Pacto publishes (OCIOps),
// so a published change reaches the release with no helm upgrade and no
// Git commit. The operator applies the newest verified declaration to the
// <deployment>-settings ConfigMap, which Flux watches through a
// HelmRelease's valuesFrom, and pushes its values to valuesRepo (an OCI
// repository) at SettingsValuesTag, which Argo CD reads as a values source.
func SettingsGitOpsPath(product, namespace, deployment, valuesRepo string) string {
	if product == "Argo CD" {
		return "the Application reads the chart values from a second source {repoURL: oci://" + valuesRepo + ", targetRevision: " +
			SettingsValuesTag + ", ref: values} with helm.valueFiles [$values/values.yaml], which the operator pushes from the signed declaration in OCI; Git holds no setting"
	}
	return "a Flux HelmRelease reads the chart keys from spec.valuesFrom [{kind: ConfigMap, name: " + deployment +
		"-settings, valuesKey: values.yaml}] in " + namespace + ", which the operator writes from the signed declaration in OCI and Flux watches, " +
		"so a published change upgrades the release; Git holds no setting"
}
