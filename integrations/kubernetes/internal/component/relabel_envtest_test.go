/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// apiServer starts an envtest API server for the test, or skips it when no
// control plane is installed.
func apiServer(t *testing.T) client.Client {
	t.Helper()
	env := &envtest.Environment{}
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		dirs, _ := filepath.Glob(filepath.Join("..", "..", "bin", "k8s", "*"))
		if len(dirs) == 0 {
			t.Skip("no envtest control plane: run make setup-envtest")
		}
		sort.Strings(dirs)
		env.BinaryAssetsDirectory = dirs[len(dirs)-1]
	}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("envtest: %v", err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	c, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// On a real API server: an object an earlier release labelled pacto-operator
// is found by Owned, relabelled by a server-side apply that keeps every other
// field and reported in one Event.
func TestRelabelOnAPIServer(t *testing.T) {
	c := apiServer(t)
	ctx := context.Background()
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "old", Namespace: "default",
		Labels: map[string]string{LabelManagedBy: LegacyManagedByValue, LabelComponent: "dash", "keep": "me"}},
		Data: map[string]string{"k": "v"}}
	if err := c.Create(ctx, cm); err != nil {
		t.Fatal(err)
	}
	var found corev1.ConfigMapList
	if err := c.List(ctx, &found, client.InNamespace("default"), client.MatchingLabelsSelector{Selector: Owned("dash")}); err != nil || len(found.Items) != 1 {
		t.Fatalf("Owned finds the legacy object: %d items, %v", len(found.Items), err)
	}

	rec := record.NewFakeRecorder(10)
	key := client.ObjectKey{Namespace: "default", Name: "old"}
	Relabel(ctx, "dash", c, c, rec, "dash", []Resource{{Kind: "ConfigMap", Obj: &corev1.ConfigMap{}, Key: key}})

	got := &corev1.ConfigMap{}
	if err := c.Get(ctx, key, got); err != nil {
		t.Fatal(err)
	}
	if got.Labels[LabelManagedBy] != ManagedByValue || got.Labels["keep"] != "me" || got.Data["k"] != "v" {
		t.Errorf("relabelled object = labels %v, data %v", got.Labels, got.Data)
	}
	if !Owned("dash").Matches(labels.Set(got.Labels)) {
		t.Error("the relabelled object is still found by Owned")
	}
	if len(rec.Events) != 1 {
		t.Fatalf("one Event per batch, got %d", len(rec.Events))
	}
	if e := <-rec.Events; !strings.Contains(e, EventRelabeled) || !strings.Contains(e, "ConfigMap/default/old") {
		t.Errorf("Event = %q", e)
	}
}
