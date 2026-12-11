package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// uninstallLog collects the lines Uninstall logs.
type uninstallLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *uninstallLog) all() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// uninstallOf is an Uninstall over c whose clock moves one second per read
// and that polls at once.
func uninstallOf(c client.Client, wait time.Duration) (*Uninstall, *uninstallLog) {
	l := &uninstallLog{}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	return &Uninstall{Client: c, Namespace: "pacto-delivery", Wait: wait, Poll: time.Millisecond,
		Log: funcr.New(func(_, args string) {
			l.mu.Lock()
			l.lines = append(l.lines, args)
			l.mu.Unlock()
		}, funcr.Options{}),
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			now = now.Add(time.Second)
			return now
		}}, l
}

func recordedOp(name string, concluded bool, seq int64) *dv1.Operation {
	op := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: name, Finalizers: []string{dv1.RecordFinalizer, "keep.example/other"}}}
	op.Spec.Type, op.Spec.Stage, op.Spec.Facet = delivery.TypePromote, "prod", delivery.FacetPointer
	op.Status.Seq = seq
	if concluded {
		op.Status.Phase = delivery.PhaseConcluded
	}
	return op
}

func finalizersOf(t *testing.T, c client.Client, name string) []string {
	t.Helper()
	op := &dv1.Operation{}
	must(t, c.Get(context.Background(), types.NamespacedName{Namespace: "payments", Name: name}, op))
	return op.Finalizers
}

func stateConfigMap(t *testing.T, objs ...managedObject) *corev1.ConfigMap {
	t.Helper()
	b, err := json.Marshal(managedState{Objects: objs})
	must(t, err)
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto-delivery", Name: delivery.PlacementsConfigMap},
		Data: map[string]string{stateKey: string(b)}}
}

func liveNamespace(name string, uid types.UID, labelled bool) *corev1.Namespace {
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, UID: uid}}
	if labelled {
		ns.Labels = map[string]string{delivery.ManagedLabel: "pacto"}
		ns.Annotations = map[string]string{delivery.KeepAnnotation: "true"}
	}
	return ns
}

func namespaceExists(t *testing.T, c client.Client, name string) bool {
	t.Helper()
	err := c.Get(context.Background(), types.NamespacedName{Name: name}, &corev1.Namespace{})
	if err != nil && !apierrors.IsNotFound(err) {
		t.Fatal(err)
	}
	return err == nil
}

// TestUninstallWaitsForRecorder: an operation the recorder records while the
// hook waits is left to it: the hook releases nothing.
func TestUninstallWaitsForRecorder(t *testing.T) {
	base := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(recordedOp("a", true, 3)).Build()
	lists := 0
	c := interceptor.NewClient(base, interceptor.Funcs{List: func(ctx context.Context, w client.WithWatch, l client.ObjectList, o ...client.ListOption) error {
		if lists++; lists == 2 {
			op := &dv1.Operation{}
			must(t, w.Get(ctx, types.NamespacedName{Namespace: "payments", Name: "a"}, op))
			op.Finalizers = []string{"keep.example/other"}
			must(t, w.Update(ctx, op))
		}
		return w.List(ctx, l, o...)
	}, Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
		t.Fatal("the hook patched an operation the recorder recorded")
		return nil
	}})
	u, log := uninstallOf(c, time.Minute)
	rep, err := u.Run(context.Background())
	must(t, err)
	if lists < 2 || len(rep.Released) != 0 || strings.Contains(log.all(), "released") {
		t.Fatalf("lists %d, report %+v, log %s", lists, rep, log.all())
	}
}

// TestUninstallReleasesAndListsUnrecorded: once the wait passes, the hook
// releases every record finalizer left, keeps other finalizers, logs each
// operation and one summary naming those that concluded unrecorded.
func TestUninstallReleasesAndListsUnrecorded(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme()).
		WithObjects(recordedOp("a", true, 3), recordedOp("b", false, 0), recordedOp("c", true, 4)).Build()
	u, log := uninstallOf(c, 3*time.Second)
	rep, err := u.Run(context.Background())
	must(t, err)
	for _, n := range []string{"a", "b", "c"} {
		if f := finalizersOf(t, c, n); len(f) != 1 || f[0] != "keep.example/other" {
			t.Fatalf("%s kept %v", n, f)
		}
	}
	if strings.Join(rep.Released, ",") != "payments/a,payments/b,payments/c" || strings.Join(rep.Unrecorded, ",") != "payments/a,payments/c" {
		t.Fatalf("report %+v", rep)
	}
	got := log.all()
	for _, want := range []string{
		"uninstall: released payments/a (promote, seq 3): concluded unrecorded",
		"uninstall: released payments/b (promote, seq 0): not concluded",
		"uninstall: 2 operations concluded but unrecorded (payments/a, payments/c); finalizers released",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("log misses %q:\n%s", want, got)
		}
	}
}

// TestUninstallDoesNotWaitOnHeldOperations: a Held operation waits on a
// person, so with nothing else left to record the hook releases it at once
// instead of sitting through the whole wait.
func TestUninstallDoesNotWaitOnHeldOperations(t *testing.T) {
	op := recordedOp("h", false, 0)
	op.Status.Phase = delivery.PhaseHeld
	base := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(op).Build()
	lists := 0
	c := interceptor.NewClient(base, interceptor.Funcs{List: func(ctx context.Context, w client.WithWatch, l client.ObjectList, o ...client.ListOption) error {
		lists++
		return w.List(ctx, l, o...)
	}})
	u, _ := uninstallOf(c, time.Hour)
	rep, err := u.Run(context.Background())
	must(t, err)
	if lists != 1 || strings.Join(rep.Released, ",") != "payments/h" || len(rep.Unrecorded) != 0 {
		t.Fatalf("lists %d, report %+v", lists, rep)
	}
}

// TestUninstallKeepsNamespacesByDefault: without DeleteNamespaces no
// namespace is read or deleted, even one the private state records.
func TestUninstallKeepsNamespacesByDefault(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(liveNamespace("payments-staging", "u1", true),
		stateConfigMap(t, managedObject{Kind: kindNamespace, Name: "payments-staging", UID: "u1"})).Build()
	u, _ := uninstallOf(c, time.Second)
	rep, err := u.Run(context.Background())
	must(t, err)
	if !namespaceExists(t, c, "payments-staging") || len(rep.DeletedNamespaces) != 0 {
		t.Fatalf("report %+v", rep)
	}
}

// TestUninstallDeletesOnlyNamespacesInState: with DeleteNamespaces the hook
// deletes a namespace the private state records with its live UID, with that
// UID as precondition, and never a Stage or another kind it records.
func TestUninstallDeletesOnlyNamespacesInState(t *testing.T) {
	var precondition *types.UID
	base := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(liveNamespace("payments-staging", "u1", true), liveNamespace("other", "u2", false),
		stateConfigMap(t, managedObject{Kind: kindNamespace, Name: "payments-staging", UID: "u1"},
			managedObject{Kind: kindServiceAccount, Namespace: "other", Name: "other", UID: "u2"})).Build()
	c := interceptor.NewClient(base, interceptor.Funcs{Delete: func(ctx context.Context, w client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
		do := &client.DeleteOptions{}
		do.ApplyOptions(opts)
		if do.Preconditions != nil {
			precondition = do.Preconditions.UID
		}
		return w.Delete(ctx, o, opts...)
	}})
	u, log := uninstallOf(c, time.Second)
	u.DeleteNamespaces = true
	rep, err := u.Run(context.Background())
	must(t, err)
	if namespaceExists(t, c, "payments-staging") || !namespaceExists(t, c, "other") {
		t.Fatal("deleted the wrong namespaces")
	}
	if precondition == nil || *precondition != "u1" || strings.Join(rep.DeletedNamespaces, ",") != "payments-staging" {
		t.Fatalf("precondition %v, report %+v", precondition, rep)
	}
	if !strings.Contains(log.all(), "uninstall: deleted namespace payments-staging") {
		t.Fatal(log.all())
	}
}

// TestUninstallIgnoresLabelledNamespaceNotInState: the managed label and the
// keep annotation never decide ownership.
func TestUninstallIgnoresLabelledNamespaceNotInState(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(liveNamespace("payments-prod", "u9", true), stateConfigMap(t)).Build()
	u, _ := uninstallOf(c, time.Second)
	u.DeleteNamespaces = true
	rep, err := u.Run(context.Background())
	must(t, err)
	if !namespaceExists(t, c, "payments-prod") || len(rep.DeletedNamespaces) != 0 {
		t.Fatalf("report %+v", rep)
	}
}

// TestUninstallSkipsRecreatedNamespace: a namespace of the recorded name
// with another UID, or one already gone, is kept and logged.
func TestUninstallSkipsRecreatedNamespace(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(liveNamespace("payments-staging", "new", true),
		stateConfigMap(t, managedObject{Kind: kindNamespace, Name: "payments-staging", UID: "old"},
			managedObject{Kind: kindNamespace, Name: "gone", UID: "g"})).Build()
	u, log := uninstallOf(c, time.Second)
	u.DeleteNamespaces = true
	rep, err := u.Run(context.Background())
	must(t, err)
	if !namespaceExists(t, c, "payments-staging") || len(rep.DeletedNamespaces) != 0 {
		t.Fatalf("report %+v", rep)
	}
	if !strings.Contains(log.all(), "uninstall: kept namespace payments-staging: it was created again") {
		t.Fatal(log.all())
	}
}

// TestUninstallStateUnreadableDeletesNothing: a state that cannot be read or
// decoded deletes nothing and says why; a namespace that cannot be read or
// deleted is kept and logged.
func TestUninstallStateUnreadableDeletesNothing(t *testing.T) {
	broken := stateConfigMap(t)
	broken.Data[stateKey] = "{"
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(liveNamespace("payments-staging", "u1", true), broken).Build()
	u, log := uninstallOf(c, time.Second)
	u.DeleteNamespaces = true
	rep, err := u.Run(context.Background())
	must(t, err)
	if !namespaceExists(t, c, "payments-staging") || len(rep.DeletedNamespaces) != 0 || !strings.Contains(log.all(), "uninstall: deleted no namespace: the private state could not be read") {
		t.Fatalf("report %+v, log %s", rep, log.all())
	}

	boom := errors.New("boom")
	for _, funcs := range []interceptor.Funcs{
		{Get: func(ctx context.Context, w client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if _, ns := o.(*corev1.Namespace); ns {
				return boom
			}
			return w.Get(ctx, k, o, opts...)
		}},
		{Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error { return boom }},
	} {
		base := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(liveNamespace("payments-staging", "u1", true),
			stateConfigMap(t, managedObject{Kind: kindNamespace, Name: "payments-staging", UID: "u1"})).Build()
		u, log := uninstallOf(interceptor.NewClient(base, funcs), time.Second)
		u.DeleteNamespaces = true
		rep, err := u.Run(context.Background())
		must(t, err)
		if !namespaceExists(t, base, "payments-staging") || len(rep.DeletedNamespaces) != 0 || !strings.Contains(log.all(), "uninstall: kept namespace payments-staging: boom") {
			t.Fatalf("report %+v, log %s", rep, log.all())
		}
	}
}

// TestUninstallConflictRetries: a conflicting patch is retried on a fresh
// read; a list or a patch that keeps failing is returned.
func TestUninstallConflictRetries(t *testing.T) {
	base := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(recordedOp("a", true, 3)).Build()
	patches := 0
	c := interceptor.NewClient(base, interceptor.Funcs{Patch: func(ctx context.Context, w client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
		if patches++; patches == 1 {
			return apierrors.NewConflict(schema.GroupResource{Group: "delivery.pacto.trianalab.io", Resource: "operations"}, o.GetName(), errors.New("changed"))
		}
		return w.Patch(ctx, o, p, opts...)
	}})
	u, _ := uninstallOf(c, time.Second)
	rep, err := u.Run(context.Background())
	must(t, err)
	if patches != 2 || len(rep.Released) != 1 || len(finalizersOf(t, base, "a")) != 1 {
		t.Fatalf("patches %d, report %+v", patches, rep)
	}

	gone := interceptor.NewClient(fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(recordedOp("a", true, 3)).Build(),
		interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return apierrors.NewNotFound(schema.GroupResource{Resource: "operations"}, "a")
		}})
	u, _ = uninstallOf(gone, time.Second)
	if rep, err := u.Run(context.Background()); err != nil || len(rep.Released) != 1 {
		t.Fatalf("an operation deleted meanwhile: %+v %v", rep, err)
	}

	boom := errors.New("boom")
	for _, funcs := range []interceptor.Funcs{
		{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error { return boom }},
		{Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return boom
		}},
	} {
		base := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(recordedOp("a", true, 3)).Build()
		u, _ := uninstallOf(interceptor.NewClient(base, funcs), time.Second)
		if _, err := u.Run(context.Background()); !errors.Is(err, boom) {
			t.Fatalf("err %v", err)
		}
	}
}

// TestUninstallStopsWithContext: a cancelled context ends the wait.
func TestUninstallStopsWithContext(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(recordedOp("a", true, 3)).Build()
	u, _ := uninstallOf(c, time.Hour)
	u.Poll = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := u.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

// TestUninstallDeletesStageBlocks: the hook deletes the Stage a Stage
// block created, by the UID the private state records, and keeps one
// created again since and every other Stage.
func TestUninstallDeletesStageBlocks(t *testing.T) {
	stage := func(name string, uid types.UID) *dv1.Stage {
		return &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: name, UID: uid}}
	}
	b, err := json.Marshal(managedState{StageBlocks: []stageBlock{{Block: "a", Namespace: "payments", Name: "a", UID: "ua"},
		{Block: "b", Namespace: "payments", Name: "b", UID: "old"}}})
	must(t, err)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto-delivery", Name: delivery.PlacementsConfigMap}, Data: map[string]string{stateKey: string(b)}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(cm, stage("a", "ua"), stage("b", "new"), stage("hand", "uh")).Build()
	u, _ := uninstallOf(c, time.Second)
	rep, err := u.Run(context.Background())
	must(t, err)
	exists := func(name string) bool {
		return c.Get(context.Background(), types.NamespacedName{Namespace: "payments", Name: name}, &dv1.Stage{}) == nil
	}
	if exists("a") || !exists("b") || !exists("hand") || strings.Join(rep.DeletedStages, ",") != "payments/a" {
		t.Fatalf("report %+v", rep)
	}
}

// TestUninstallKeepsAStageBlockItCannotDelete: a Stage block whose Stage is
// gone is skipped, and a Stage the API refuses to delete is kept and said.
func TestUninstallKeepsAStageBlockItCannotDelete(t *testing.T) {
	b, err := json.Marshal(managedState{StageBlocks: []stageBlock{{Block: "gone", Namespace: "payments", Name: "gone", UID: "ug"},
		{Block: "a", Namespace: "payments", Name: "a", UID: "ua"}}})
	must(t, err)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto-delivery", Name: delivery.PlacementsConfigMap}, Data: map[string]string{stateKey: string(b)}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(cm, &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "a", UID: "ua"}}).
		WithInterceptorFuncs(interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
			if _, ok := o.(*dv1.Stage); ok {
				return errors.New("delete refused")
			}
			return c.Delete(ctx, o, opts...)
		}}).Build()
	u, l := uninstallOf(c, time.Second)
	if deleted := u.deleteStageBlocks(context.Background()); len(deleted) != 0 || !strings.Contains(l.all(), "kept the Stage payments/a: delete refused") {
		t.Fatalf("deleted %v, log %v", deleted, l.lines)
	}
}
