package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
)

// pagedBlocks is installParityBlocks whose newest version cannot be read,
// with 0.9.0 published below every version, and whose missing repository
// resolves to nothing.
type pagedBlocks struct{ installParityBlocks }

func (pagedBlocks) Head(context.Context, string) (string, error) {
	return "", errors.New("registry down")
}

func (pagedBlocks) Previous(_ context.Context, r block.Ref) (block.Ref, error) {
	if r.Version == "0.9.0" {
		return block.Ref{}, nil
	}
	return block.Ref{Repo: r.Repo, Version: "0.9.0", Digest: "sha256:old"}, nil
}

func (b pagedBlocks) Resolve(ctx context.Context, r block.Ref) (block.Block, error) {
	if strings.Contains(r.Repo, "missing") {
		return block.Block{}, errors.New("no such block")
	}
	return b.installParityBlocks.Resolve(ctx, r)
}

// pagedDeps reads blocks through a kernel over pagedBlocks whose uses are
// uses, or fail with usesErr.
func pagedDeps(uses []block.Use, usesErr error) deps {
	k := block.NewKernel(block.Options{Registry: pagedBlocks{}, Uses: func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
		return uses, usesErr
	}})
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel { return k }
	return d
}

// TestBlockGetPagedDetailText: consumers and history print one row each,
// a behind revision marked, the hidden uses counted, what was not read and
// the next page's cursor; a use list that cannot be read is partial.
func TestBlockGetPagedDetailText(t *testing.T) {
	const ref = "oci://reg.io/acme/offerings/pg:1.0.0@sha256:pg"
	d := pagedDeps([]block.Use{{Place: "hub", Revision: "0.9.0"}, {Service: "orders", Environment: "production"}, {Hidden: true}}, nil)
	out, _, err := runRoot(t, d, nil, "block", "get", ref, "--detail", "consumers", "--limit", "1")
	if err != nil || !strings.Contains(out, "hub\t\t0.9.0\tbehind\n") || strings.Contains(out, "orders") ||
		!strings.Contains(out, "1 you cannot see\n") || !strings.Contains(out, "next page: --cursor 1\n") {
		t.Fatalf("consumers: %v\n%s", err, out)
	}
	out, _, err = runRoot(t, d, nil, "block", "get", ref, "--detail", "history", "--limit", "1")
	if err != nil || !strings.Contains(out, "1.0.0\tsha256:pg\n") || !strings.Contains(out, "partial: the newest version of reg.io/acme/offerings/pg: registry down\n") ||
		!strings.Contains(out, "next page: --cursor 1.0.0\n") {
		t.Fatalf("history: %v\n%s", err, out)
	}
	out, _, err = runRoot(t, pagedDeps(nil, errors.New("index down")), nil, "block", "get", ref, "--detail", "consumers")
	if err != nil || !strings.Contains(out, "partial: what uses reg.io/acme/offerings/pg could not be read: index down") {
		t.Fatalf("unread uses: %v\n%s", err, out)
	}
}

// TestBlockGetPagedDetailRefused: a block that does not resolve and a
// --path on consumers or history are refused.
func TestBlockGetPagedDetailRefused(t *testing.T) {
	const ref = "oci://reg.io/acme/offerings/pg:1.0.0@sha256:pg"
	d := pagedDeps([]block.Use{{Service: "orders", Environment: "production"}}, nil)
	for _, detail := range []string{"consumers", "history"} {
		if _, _, err := runRoot(t, d, nil, "block", "get", "oci://reg.io/acme/offerings/missing:1.0.0@sha256:x", "--detail", detail); err == nil {
			t.Fatalf("%s of a block that does not resolve read", detail)
		}
		if _, _, err := runRoot(t, d, nil, "block", "get", ref, "--detail", detail, "--path", "x"); err == nil || !strings.Contains(err.Error(), "--path narrows") {
			t.Fatalf("%s with --path: %v", detail, err)
		}
	}
}

// TestPrintRender: one line per object, namespaced where it has one.
func TestPrintRender(t *testing.T) {
	var b bytes.Buffer
	printRender(&b, []block.Object{{"kind": "Namespace", "metadata": map[string]any{"name": "team"}},
		{"kind": "ConfigMap", "metadata": map[string]any{"name": "c", "namespace": "team"}}})
	if b.String() != "renders: Namespace team\nrenders: ConfigMap team/c\n" {
		t.Fatalf("%q", b.String())
	}
}
