package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/predicate"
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
}

// SettingsStatement is a signed settings declaration; its one subject is
// settings.yaml with the sha256 of the values.
type SettingsStatement struct {
	Type          string              `json:"_type"`
	Subject       []Subject           `json:"subject"`
	PredicateType string              `json:"predicateType"`
	Predicate     SettingsDeclaration `json:"predicate"`
}

// settingsSubject is the subject a declaration of values names.
func settingsSubject(values string) []Subject {
	return []Subject{{Name: "settings.yaml", Digest: map[string]string{"sha256": strings.TrimPrefix(sha256Hex([]byte(values)), "sha256:")}}}
}

// SignSettings signs d and returns the bundle.
func SignSettings(ctx context.Context, s Signer, d SettingsDeclaration) ([]byte, error) {
	if len(d.Values) > MaxSettingsBytes {
		return nil, fmt.Errorf("the values document is %d bytes, more than %d", len(d.Values), MaxSettingsBytes)
	}
	bundle, _, err := signStatement(ctx, s, SettingsStatement{Type: StatementType, Subject: settingsSubject(d.Values),
		PredicateType: PredicateSettings, Predicate: d})
	return bundle, err
}

// OpenDeclaration verifies the declaration bundle of kind ("" for the
// settings) with verify and returns it, once its subject is the digest of
// its values: one that declares another kind is refused.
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
