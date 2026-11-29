package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// producerPublishEnv is a declare env whose person logs in as ana, a
// caller context signing with the env's Sigstore, and a kernel planning
// and publishing producers through the env's registry.
func producerPublishEnv(t *testing.T) (*declareEnv, context.Context, *block.Kernel) {
	t.Helper()
	e := newDeclareEnv(t)
	e.login(personToken("ana@acme.com"))
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: e.req().Signing}})
	reg := blockRegistry{e.svc}
	pl := producerPlanner{reg: reg, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return joined(), true }, publish: e.svc.publishProducer}
	return e, ctx, block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindProducer: pl}, Registry: reg})
}

func TestProducerPublishSignsOneArtifact(t *testing.T) {
	t.Parallel()
	e, ctx, k := producerPublishEnv(t)
	c := installAws(awsPackage, "eu-dev")
	c.Registry = e.host + "/acme"
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := k.Publish(ctx, p, block.Approval{})
	repo := e.host + "/acme/platform/producers/provider-aws"
	if err != nil || ref.Repo != repo || ref.Version != "1.14.0" || !strings.HasPrefix(ref.Digest, "sha256:") {
		t.Fatal(err, ref)
	}
	wantPublished(ctx, t, e, ref, p.Declarations)
	// The head moved: the same plan publishes nothing.
	if _, err := k.Publish(ctx, p, block.Approval{}); !isCodeErr(err, refusal.PlanStale) {
		t.Fatal(err)
	}
	// A plan from the new head at the version it holds is a conflict.
	if p, err = k.PlanChange(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Publish(ctx, p, block.Approval{}); !isCodeErr(err, refusal.VersionConflict) {
		t.Fatal(err)
	}
}

// wantPublished fails t unless ref is tagged, is one producer artifact
// holding decl, carries ana's signature alone and reads back as a block.
func wantPublished(ctx context.Context, t *testing.T, e *declareEnv, ref block.Ref, decl []byte) {
	t.Helper()
	head, _ := e.reg.Head(ctx, ref.Repo+":"+ref.Version)
	if head == nil || head.Digest != ref.Digest {
		t.Fatal(head)
	}
	mt, files, err := e.reg.Files(ctx, ref.Repo, ref.Digest, 1<<20)
	if err != nil || mt != producer.MediaType || len(files) != 1 || string(files[producer.File]) != string(decl) {
		t.Fatal(err, mt, files)
	}
	if got := e.signers(t, ref.Repo+"@"+ref.Digest); len(got) != 1 || got[0].Subject != "ana@acme.com" {
		t.Fatal(got)
	}
	b, err := blockRegistry{e.svc}.Resolve(ctx, ref)
	if err != nil || b.Kind != block.KindProducer || b.Name != "provider-aws" || b.Version != "1.14.0" || b.Ref != ref {
		t.Fatal(err, b)
	}
}

func TestProducerPublishNeedsAPerson(t *testing.T) {
	t.Parallel()
	e, ctx, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/provider-aws"
	files := map[string][]byte{producer.File: []byte("x")}
	if _, err := e.svc.publishProducer(ctx, repo, "1.0.0", files, block.Approval{Agent: true}); !isCodeErr(err, refusal.PersonSigningUnavailable) {
		t.Fatal(err)
	}
	keyed := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: "/no/such/cosign.key"}}})
	if _, err := e.svc.publishProducer(keyed, repo, "1.0.0", files, block.Approval{}); err == nil || !strings.Contains(err.Error(), "signing key") {
		t.Fatal(err)
	}
	if _, err := e.svc.publishProducer(ctx, "BAD REF", "1.0.0", files, block.Approval{}); !isCodeErr(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
}

// producerStoreFails fails the write, the signers read or the tag it names.
type producerStoreFails struct {
	publish.Registry
	fail string
}

func (f producerStoreFails) Write(ctx context.Context, repo string, a publish.Artifact) (string, error) {
	if f.fail == "write" {
		return "", errors.New("write refused")
	}
	return f.Registry.Write(ctx, repo, a)
}

func (f producerStoreFails) Referrers(ctx context.Context, repo, digest, artifactType string) ([]string, error) {
	if f.fail == "signers" {
		return nil, nil
	}
	return f.Registry.Referrers(ctx, repo, digest, artifactType)
}

func (f producerStoreFails) Tag(ctx context.Context, repo, digest, tag string) error {
	if f.fail == "tag" {
		return errors.New("tag refused")
	}
	return f.Registry.Tag(ctx, repo, digest, tag)
}

func TestProducerPublishWriteFailures(t *testing.T) {
	t.Parallel()
	e, _, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/provider-aws"
	files := map[string][]byte{producer.File: []byte("x"), "xrd.yaml": []byte("y")}
	for fail, want := range map[string]string{"write": "write refused", "signers": "nothing was tagged", "tag": "tag refused"} {
		ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: e.req().Signing, Store: producerStoreFails{e.reg, fail}}})
		if _, err := e.svc.publishProducer(ctx, repo+"-"+fail, "1.0.0", files, block.Approval{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(fail, err)
		}
	}
}

func TestProducerRegistryReadsOnlyProducers(t *testing.T) {
	t.Parallel()
	e, ctx, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/provider-aws"
	reg := blockRegistry{e.svc}
	if _, err := reg.Resolve(ctx, block.Ref{Repo: repo, Digest: "sha256:" + strings.Repeat("0", 64)}); !errors.Is(err, block.ErrNotFound) {
		t.Fatal(err)
	}
	decl := producerYAML(producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.0.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: awsPackage}})
	for name, art := range map[string]map[string][]byte{"another type": {producer.File: decl}, "no declaration": {"x.yaml": decl}} {
		mt := "application/x.other"
		if name == "no declaration" {
			mt = producer.MediaType
		}
		d, err := e.reg.Write(ctx, repo, publish.FilesArtifact(mt, art, func(string) string { return mt }))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reg.Resolve(ctx, block.Ref{Repo: repo, Digest: d}); err == nil || !strings.Contains(err.Error(), "holds no producer") {
			t.Error(name, err)
		}
	}
}

func TestProducerPublishReplans(t *testing.T) {
	t.Parallel()
	var wrote map[string][]byte
	pl := producerPlanner{reg: producerReg{}, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return joined(), true },
		publish: func(_ context.Context, repo, version string, files map[string][]byte, _ block.Approval) (block.Ref, error) {
			wrote = files
			return block.Ref{Repo: repo, Version: version}, nil
		}}
	c := installAws(awsPackage, "eu-dev")
	p, err := pl.Plan(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change, p.Declarations = c, []byte("kind: Forged\n")
	if ref, err := pl.Publish(t.Context(), p, block.Approval{}); err != nil || ref.Version != "1.14.0" || strings.Contains(string(wrote[producer.File]), "Forged") {
		t.Fatal(err, ref)
	}
	p.IntentDigest = "sha256:other"
	if _, err := pl.Publish(t.Context(), p, block.Approval{}); !isCodeErr(err, refusal.PlanStale) {
		t.Fatal(err)
	}
	p.Change = block.Change{Kind: block.KindProducer, Name: "provider-aws", Registry: "reg.io/acme"}
	if _, err := pl.Publish(t.Context(), p, block.Approval{}); !isCodeErr(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	p.Change.Action = block.ActionDelete
	if _, err := pl.Publish(t.Context(), p, block.Approval{}); !isCodeErr(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "delete") {
		t.Fatal(err)
	}
}
