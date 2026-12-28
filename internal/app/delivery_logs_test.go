package app

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestLogs (cold test 13 C16): each pod of the service with its newest lines,
// a pod whose log is refused with why, none read without a log reader, and a
// pod list that fails is the error.
func TestLogs(t *testing.T) {
	pod := func(name, app string) runtime.Object {
		o := obj("v1", "Pod", "preview-1", name, nil)
		o.SetLabels(map[string]string{"app.kubernetes.io/name": app})
		return o
	}
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{podsResource: "PodList"},
		pod("web-0", "web"), pod("web-1", "web"), pod("other-0", "other"))
	d := &Delivery{Dynamic: c, PodLog: func(_ context.Context, ns, p string, tail int) (string, error) {
		if p == "web-1" {
			return "", errors.New("forbidden")
		}
		return ns + " " + p + "\nready\n", nil
	}}
	got, err := d.Logs(t.Context(), "preview-1", "web", 50)
	if err != nil || len(got) != 2 || !reflect.DeepEqual(got[0].Lines, []string{"preview-1 web-0", "ready"}) || got[1].Why != "forbidden" || len(got[1].Lines) != 0 {
		t.Fatalf("Logs = %+v, %v", got, err)
	}
	// SEC-C2-WEB-03: a remote caller never reads the transport error, which names the apiserver
	d.PodLog = func(context.Context, string, string, int) (string, error) {
		return "", &url.Error{Op: "Get", URL: "https://10.0.0.1:6443/api/v1/namespaces/preview-1/pods/web-0/log", Err: errors.New("dial tcp: refused")}
	}
	if got, _ = d.Logs(refusal.Remote(t.Context()), "preview-1", "web", 50); got[0].Why != refusal.CauseHidden {
		t.Fatalf("a remote caller read %q", got[0].Why)
	}
	d.PodLog = nil
	if got, _ = d.Logs(t.Context(), "preview-1", "web", 50); got[0].Why == "" {
		t.Fatalf("no reader: %+v", got)
	}
	c.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("down") })
	if _, err := d.Logs(t.Context(), "preview-1", "web", 50); err == nil {
		t.Fatal("a failed list read logs")
	}
}
