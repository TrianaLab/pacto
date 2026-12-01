package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

var installDoc = producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.14.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: awsPackage,
	Install: []producer.Install{{Member: "hub", Identity: "key-hub"}, {Member: "eu-prod", Identity: "key-eu"}},
	Identity: []producer.Identity{{Member: "eu-prod", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod"},
		{Member: "hub", Cloud: "aws", Source: producer.SourceSecret, SecretRef: "secrets-store/platform/aws-hub"}}}}

// producerInstall reads ref's install detail through svc's kernel.
func producerInstall(ctx context.Context, svc *Service, ref, cluster string) (block.InstallDetail, error) {
	return svc.BlockKernel().Install(ctx, block.ParseRef(ref), cluster, time.Now())
}

func TestBlockGetInstallDetailPerCluster(t *testing.T) {
	t.Parallel()
	e, ctx, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/provider-aws"
	files := map[string][]byte{producer.File: producerYAML(installDoc)}
	digest, err := e.reg.Write(ctx, repo, publish.FilesArtifact(producer.MediaType, files, func(string) string { return producer.MediaType }))
	if err != nil {
		t.Fatal(err)
	}
	in, err := producerInstall(ctx, e.svc, "oci://"+repo+":1.14.0@"+digest, "eu-prod")
	if err != nil || len(in.Clusters) != 1 || in.Clusters[0].Member != "eu-prod" || !strings.Contains(in.Clusters[0].Manifests, "skipDependencyResolution: true") ||
		in.Clusters[0].Identity == nil || in.Clusters[0].Identity.Source != "IRSA" {
		t.Fatalf("detail %+v, %v", in, err)
	}
	// Until the members' inventory is read, a member is unread, never installed.
	if in.Clusters[0].State != block.InstallUnread || in.Clusters[0].Code != "" || in.Completeness != string(fleet.CompletenessPartial) {
		t.Fatalf("an unread inventory read as %+v", in)
	}
	for name, ref := range map[string]string{"not a producer": "oci://" + e.host + "/acme/offerings/pg:1.0.0@" + digest, "unpinned": "oci://" + repo + ":1.14.0"} {
		if _, err := producerInstall(ctx, e.svc, ref, ""); !isCodeErr(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := producerInstall(ctx, e.svc, "oci://"+repo+":1.14.0@sha256:"+strings.Repeat("0", 64), ""); err == nil {
		t.Fatal("a missing producer read")
	}
}
