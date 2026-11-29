/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"maps"
	"testing"

	"k8s.io/apimachinery/pkg/labels"
)

func TestLabels(t *testing.T) {
	if got := Labels("dashboard", "pacto-dashboard"); !maps.Equal(got, map[string]string{
		"app.kubernetes.io/managed-by": "pacto", "app.kubernetes.io/component": "dashboard", "app.kubernetes.io/name": "pacto-dashboard"}) {
		t.Errorf("Labels = %v", got)
	}
	if got := SelectorLabels("dashboard", "pacto-dashboard"); !maps.Equal(got, map[string]string{
		"app.kubernetes.io/component": "dashboard", "app.kubernetes.io/name": "pacto-dashboard"}) {
		t.Errorf("SelectorLabels = %v", got)
	}
}

func TestOwnedSelectsBothValues(t *testing.T) {
	owned := Owned("dashboard")
	for value, want := range map[string]bool{"pacto": true, "pacto-operator": true, "helm": false, "": false} {
		set := labels.Set{"app.kubernetes.io/managed-by": value, "app.kubernetes.io/component": "dashboard"}
		if got := owned.Matches(set); got != want {
			t.Errorf("Owned matches managed-by %q = %v, want %v", value, got, want)
		}
	}
	if owned.Matches(labels.Set{"app.kubernetes.io/managed-by": "pacto", "app.kubernetes.io/component": "evidence"}) {
		t.Error("Owned must not match another component")
	}
	if got := Selector(map[string]string{LabelName: "x"}).String(); got != "app.kubernetes.io/name in (x)" {
		t.Errorf("Selector keeps every other label exact, got %q", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("an invalid label key must panic")
		}
	}()
	Selector(map[string]string{"not a key!": "x"})
}

func TestLabelsWriteNewValue(t *testing.T) {
	if got := Labels("evidence", "pacto-evidence")[LabelManagedBy]; got != "pacto" {
		t.Errorf("components write managed-by %q, want pacto", got)
	}
}

func TestRestrictedContainerSecurityContext(t *testing.T) {
	sc := RestrictedContainerSecurityContext()
	if !*sc.ReadOnlyRootFilesystem || *sc.AllowPrivilegeEscalation || len(sc.Capabilities.Drop) != 1 || sc.Capabilities.Drop[0] != "ALL" {
		t.Errorf("security context = %+v", sc)
	}
}
