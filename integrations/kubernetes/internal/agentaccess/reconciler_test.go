/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package agentaccess

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/v5/pkg/block"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

const issuer = "https://accounts.google.com"

// agentWidens, first among grantOf's namespaces, makes an agent's grant add
// a tool.
const agentWidens = "+tool"

// apiServer starts an envtest API server, or skips without one.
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
	for _, ns := range []string{"shop", "pay"} {
		if err := c.Create(t.Context(), &corev1.Namespace{ObjectMeta: objectMeta(ns)}); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

// grantOf is an agent-access grant signed keyless by email (an agent's on
// behalf of email when agent is set) for tag; an agent's grant may add
// the pacto_block_plan tool (agentWidens), which widens any grant here.
func grantOf(t *testing.T, ss *testutil.Sigstore, email, tag string, agent bool, namespaces ...string) []byte {
	t.Helper()
	tok := testutil.TokenWith(map[string]string{"sub": email, "email": email, "email_verified": "true", "iss": issuer})
	signer, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) { return tok, nil }, ss.Root)
	if err != nil {
		t.Fatal(err)
	}
	tools := "pacto_fleet_get"
	if agent && namespaces[0] == agentWidens {
		tools, namespaces = "pacto_fleet_get, pacto_block_plan", namespaces[1:]
	}
	values := "identities: [agent@acme.com]\ntools: [" + tools + "]\nnamespaces: ['" + strings.Join(namespaces, "', '") + "']\n"
	b, err := core.SignSettings(t.Context(), signer, core.SettingsDeclaration{Values: values, Kind: string(block.KindAgentAccess), Tag: tag, Agent: agent})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// bindings are the labelled bindings by namespace ("" for a cluster one).
func bindings(t *testing.T, c client.Client) []string {
	t.Helper()
	sel := client.MatchingLabels{block.LabelBlock: string(block.KindAgentAccess)}
	var rbs rbacv1.RoleBindingList
	var crbs rbacv1.ClusterRoleBindingList
	if err := c.List(t.Context(), &rbs, sel); err != nil {
		t.Fatal(err)
	}
	if err := c.List(t.Context(), &crbs, sel); err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(rbs.Items)+len(crbs.Items))
	for _, b := range rbs.Items {
		if b.RoleRef.Name != "pacto-operator-agent-read" || len(b.Subjects) != 1 || b.Subjects[0].Name != "agent@acme.com" {
			t.Fatalf("binding %+v", b)
		}
		out = append(out, b.Namespace)
	}
	for range crbs.Items {
		out = append(out, "*")
	}
	sort.Strings(out)
	return out
}

func state(t *testing.T, c client.Client) string {
	t.Helper()
	cm := &corev1.ConfigMap{}
	if err := c.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "pacto-operator-agent-access"}, cm); err != nil {
		t.Fatal(err)
	}
	return cm.Annotations[settings.StateAnnotation]
}

// On a real API server: a person's grant binds its identities in each
// namespace it names, a newer one prunes what it drops, a binding deleted
// by hand comes back, and an agent's widening, an older grant, one no
// approver signed and an unreadable registry keep the applied grant.
func TestAgentAccessReconcilerBindsAndPrunes(t *testing.T) {
	c := apiServer(t)
	ctx := t.Context()
	ss := testutil.New(t)
	policy := core.ClassPolicy{Signers: []core.PersonSigner{{Issuer: issuer, Subjects: `.*@acme\.com`, TrustedRoot: string(ss.RootJSON)}}}
	var bundle []byte
	digest := ""
	var readErr error
	r := &Reconciler{Reader: c, Writer: c, Namespace: "default", Deployment: "pacto-operator",
		Newest: func(context.Context) ([]byte, string, error) { return bundle, digest, readErr },
		Policy: func(context.Context) (core.ClassPolicy, error) { return policy, nil }}
	sync := func(b []byte, d string) {
		t.Helper()
		bundle, digest = b, d
		if err := r.Sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(name, want, stateHas string) {
		t.Helper()
		if got := strings.Join(bindings(t, c), ","); got != want || !strings.Contains(state(t, c), stateHas) {
			t.Fatalf("%s: %v %q", name, got, state(t, c))
		}
	}
	sync(nil, "")
	expect("no grant", "", "no agent-access grant")
	sync(grantOf(t, ss, "ana@acme.com", "agent-access-1", false, "shop", "pay"), "sha256:a")
	expect("first grant", "pay,shop", "applied sha256:a")
	cm := &corev1.ConfigMap{}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "default", Name: "pacto-operator-agent-access"}, cm); err != nil || cm.Data[ForKey] != "ana@acme.com" {
		t.Fatalf("the grant's person: %v %v", cm.Data, err)
	}
	sync(grantOf(t, ss, "ana@acme.com", "agent-access-2", false, "shop", "*"), "sha256:b")
	expect("a newer grant", "*,shop", "applied sha256:b")
	if err := c.Delete(ctx, &rbacv1.RoleBinding{ObjectMeta: objectMetaIn("shop", block.AgentAccessBinding)}); err != nil {
		t.Fatal(err)
	}
	sync(bundle, digest)
	expect("deleted by hand", "*,shop", "applied sha256:b")
	for want, b := range map[string][]byte{
		"SettingNeedsPerson":  grantOf(t, ss, "ana@acme.com", "agent-access-3", true, agentWidens, "shop"),
		"DeclarationReplayed": grantOf(t, ss, "ana@acme.com", "agent-access-1", false, "pay"),
		"is no approver":      grantOf(t, ss, "eve@evil.io", "agent-access-4", false, "pay"),
	} {
		sync(b, "sha256:"+want)
		expect(want, "*,shop", want)
		expect(want, "*,shop", "keeping sha256:b")
	}
	sync(grantOf(t, ss, "ana@acme.com", "agent-access-5", true, "shop"), "sha256:c")
	expect("an agent narrows alone", "shop", "applied sha256:c")
	readErr = errors.New("registry down")
	sync(bundle, digest)
	expect("unreadable", "shop", "unknown:")
}

func objectMeta(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name} }

func objectMetaIn(ns, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Namespace: ns, Name: name}
}

// TestAgentAccessEdges: the runnable syncs once and stops with its context;
// a grant with no approver signer configured is refused; an unreadable
// state waits; a failed binding list and a failed state write are logged.
func TestAgentAccessEdges(t *testing.T) {
	var getErr, listErr, applyErr error
	c := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if getErr != nil {
				return getErr
			}
			return c.Get(ctx, key, obj, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if listErr != nil {
				return listErr
			}
			return c.List(ctx, list, opts...)
		},
		Apply: func(ctx context.Context, c client.WithWatch, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
			if applyErr != nil {
				return applyErr
			}
			return c.Apply(ctx, obj, opts...)
		},
	}).Build()
	r := &Reconciler{Reader: c, Writer: c, Namespace: "default", Deployment: "pacto-operator",
		Newest: func(context.Context) ([]byte, string, error) { return []byte("x"), "sha256:x", nil }}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if st := state(t, c); !strings.Contains(st, "no approver signer is configured") {
		t.Fatalf("%q", st)
	}
	getErr = errors.New("api down")
	if err := r.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	getErr = nil
	listErr, applyErr = errors.New("list refused"), errors.New("apply refused")
	r.Newest = func(context.Context) ([]byte, string, error) { return nil, "", errors.New("registry down") }
	if err := r.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := state(t, c); !strings.Contains(st, "no approver signer is configured") {
		t.Fatalf("a failed state write changed the state: %q", st)
	}
}
