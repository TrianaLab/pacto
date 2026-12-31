package adapterkit

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// withInterface is a copy of b whose canonical interface edit changes.
func withInterface(b Bundle, edit func(*contract.CanonicalInterface)) Bundle {
	c := *b.Contract
	ci := *c.Interface
	ci.Outputs.Status = slices.Clone(ci.Outputs.Status)
	edit(&ci)
	c.Interface = &ci
	return Bundle{Ref: b.Ref, Contract: &c, Files: b.Files, Signer: b.Signer}
}

// liveRig is the brownfield adapter, its interface, the XRD the cluster
// serves and a run over a fake cluster.
func liveRig(t *testing.T) (Bundle, Bundle, map[string]any, func(context.Context, *fakeLive, Bundle, Bundle, map[string]any) LiveReport) {
	t.Helper()
	in, ad := liveAdapter(t)
	var xrd map[string]any
	if err := yaml.Unmarshal([]byte(brownfieldXRD), &xrd); err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context, f *fakeLive, iface, adapter Bundle, platform map[string]any) LiveReport {
		return Live(ctx, f, LiveInput{Interface: iface, Adapter: adapter, Platform: platform, Namespace: "team-shop", Poll: time.Millisecond, Timeout: 20 * time.Millisecond})
	}
	return in.Interface, ad, xrd, run
}

// liveCodes is every refusal of rep as "<code> <path>".
func liveCodes(rep LiveReport) []string { return refusalCodes(rep.Refusals) }

// TestLiveReadRefusals: an adapter of no interface and a target the cluster
// serves no XRD of (none found or a read error) run nothing.
func TestLiveReadRefusals(t *testing.T) {
	iface, ad, xrd, run := liveRig(t)
	if rep := run(t.Context(), &fakeLive{xrd: xrd}, Bundle{}, ad, nil); rep.Result != ResultFailed || !slices.Equal(liveCodes(rep), []string{"AdapterInterfaceMismatch target"}) || rep.Platform != "" {
		t.Errorf("no interface: %+v", rep)
	}
	f := &fakeLive{}
	if rep := run(t.Context(), f, iface, ad, nil); len(rep.Refusals) != 1 || !strings.HasSuffix(rep.Refusals[0].Message, ": none found.") || len(f.created) > 0 {
		t.Errorf("no XRD: %+v", rep)
	}
	f = &fakeLive{xrd: xrd, targetErr: errors.New("forbidden")}
	if rep := run(t.Context(), f, iface, ad, nil); len(rep.Refusals) != 1 || !strings.HasSuffix(rep.Refusals[0].Message, ": forbidden.") {
		t.Errorf("unread XRD: %+v", rep)
	}
}

// TestLiveVerifiesTheRestoreEcho: a restorable core with a status echo asks
// the composite to restore and verifies restore when it echoes back, and an
// interface with no connection keys reads no Secret.
func TestLiveVerifiesTheRestoreEcho(t *testing.T) {
	iface, ad, xrd, run := liveRig(t)
	iface = with(iface, "configuration/provisioning.schema.json", `"required"`, `"x-pacto-restore": ["snapshot"], "required"`)
	iface = withInterface(iface, func(ci *contract.CanonicalInterface) {
		ci.Outputs.Keys = nil
		for i := range ci.Outputs.Status {
			if ci.Outputs.Status[i].Path == "restored" {
				ci.Outputs.Status[i].Echoes = "restore.snapshot"
			}
		}
	})
	f := &fakeLive{xrd: xrd, ready: true, status: map[string]any{"restored": liveEcho}}
	rep := run(t.Context(), f, iface, ad, map[string]any{"team": "shop"})
	if rep.Result != ResultPassed || !slices.Equal(rep.Verified, []string{"restore"}) || f.secretReq != "" {
		t.Fatalf("%+v secret read %q", rep, f.secretReq)
	}
	// A Secret comes only through outputs.keys: with none, a composed one fails.
	secret := []any{map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "x"}}
	f = &fakeLive{xrd: xrd, ready: true, refs: secret, status: map[string]any{"restored": liveEcho}}
	if rep := run(t.Context(), f, iface, ad, map[string]any{"team": "shop"}); rep.Result != ResultFailed ||
		len(rep.Refusals) == 0 || rep.Refusals[0].Code != refusal.ProducerResourceNotAllowed {
		t.Errorf("a Secret beside no outputs.keys: %+v", rep)
	}
	if valueAt(f.created[0], []string{"spec", "restore", "snapshot"}) != liveEcho {
		t.Errorf("the composite asks no restore: %v", f.created[0]["spec"])
	}
}

// TestLiveJudgesTheReadyComposite: the Secret outputs.secret declares is
// read whatever status field reports it (vcluster's kubeconfigSecret); an
// adapter declaring none is read at its secretName status, else its
// writeConnectionSecretToRef. A status missing its required path and naming
// no Secret, a Secret that does not read and a mapping the platform values
// break each fail the class.
func TestLiveJudgesTheReadyComposite(t *testing.T) {
	iface, ad, xrd, run := liveRig(t)
	keys := []string{"host", "port", "username", "password"}
	noConn := map[string]any{"connection": nil}

	vcluster := withInterface(iface, func(ci *contract.CanonicalInterface) {
		ci.Outputs.Status = []contract.InterfaceStatus{{Path: "kubeconfigSecret", Required: true}}
	})
	kubeconfig := map[string]any{"connection": nil, "kubeconfigSecret": "pacto-live-small-conn"}
	f := &fakeLive{xrd: xrd, ready: true, keys: keys, status: kubeconfig}
	rep := run(t.Context(), f, vcluster, ad, nil)
	if rep.Result != ResultPassed || f.secretReq != "team-shop/pacto-live-small-conn" {
		t.Errorf("the declared Secret: read %q, %+v", f.secretReq, rep)
	}

	undeclared := with(ad, AdapterFile, "secret: '{name}-conn'", "")
	f = &fakeLive{xrd: xrd, ready: true, keys: keys, status: noConn}
	rep = run(t.Context(), f, iface, undeclared, nil)
	if rep.Result != ResultFailed || len(rep.Refusals) != 4 || !strings.Contains(rep.Refusals[0].Message, "does not hold connection.secretName") ||
		!strings.Contains(rep.Refusals[1].Message, "names no connection Secret that could be read: none found") {
		t.Errorf("no secretName: %+v", rep)
	}

	f = &fakeLive{xrd: xrd, ready: true, keys: keys, status: noConn, secretRef: map[string]any{"name": "conn", "namespace": "ops"}, keysErr: errors.New("secrets forbidden")}
	rep = run(t.Context(), f, iface, undeclared, nil)
	if f.secretReq != "ops/conn" || !strings.Contains(rep.Refusals[1].Message, "could be read: secrets forbidden") {
		t.Errorf("writeConnectionSecretToRef: read %q, %+v", f.secretReq, rep)
	}

	broken := with(ad, AdapterFile, "spec.parameters.tier", "spec.team.tier")
	f = &fakeLive{xrd: xrd, ready: true, keys: keys}
	rep = run(t.Context(), f, iface, broken, map[string]any{"team": "shop", "tier": "gold"})
	if got := liveCodes(rep); len(got) != 2 || got[0] != string(refusal.AdapterFieldTargetInvalid)+" classes.large" || len(f.created) > 0 {
		t.Errorf("a mapping under a string: %v created %d", got, len(f.created))
	}
}

// TestLiveStopsWaitingWhenCancelled: a run whose context ends while it
// waits for Ready stops waiting and reads the class as never Ready.
func TestLiveStopsWaitingWhenCancelled(t *testing.T) {
	iface, ad, xrd, _ := liveRig(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	f := &fakeLive{xrd: xrd}
	rep := Live(ctx, f, LiveInput{Interface: iface, Adapter: ad, Poll: time.Hour, Timeout: time.Hour})
	if rep.Result != ResultFailed || rep.Refusals[0].Code != refusal.ExtensionRequired || len(f.deleted) != len(f.created) {
		t.Errorf("%+v created %d deleted %d", rep, len(f.created), len(f.deleted))
	}
}
