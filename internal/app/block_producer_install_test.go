package app

import (
	"encoding/json"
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

var installRef = block.Ref{Repo: "zot.local/acme/platform/producers/provider-aws", Version: "1.14.0", Digest: "sha256:" + strings.Repeat("1", 64)}

func TestBlockGetInstallDetailPerCluster(t *testing.T) {
	t.Parallel()
	e, ctx, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/provider-aws"
	files := map[string][]byte{producer.File: producerYAML(installDoc)}
	digest, err := e.reg.Write(ctx, repo, publish.FilesArtifact(producer.MediaType, files, func(string) string { return producer.MediaType }))
	if err != nil {
		t.Fatal(err)
	}
	in, err := e.svc.ProducerInstallDetail(ctx, "oci://"+repo+":1.14.0@"+digest, "eu-prod")
	if err != nil || len(in.Clusters) != 1 || in.Clusters[0].Member != "eu-prod" || !strings.Contains(in.Clusters[0].Manifests, "skipDependencyResolution: true") ||
		!strings.Contains(in.Clusters[0].Identity, "IRSA arn:aws:iam") {
		t.Fatalf("detail %+v, %v", in, err)
	}
	// Until the members' inventory is read, a member is unread, never installed.
	if in.Clusters[0].State != installUnread || in.Clusters[0].Code != "" || in.Completeness != fleet.CompletenessPartial {
		t.Fatalf("an unread inventory read as %+v", in)
	}
	for name, ref := range map[string]string{"not a producer": "oci://" + e.host + "/acme/offerings/pg:1.0.0@" + digest, "unpinned": "oci://" + repo + ":1.14.0"} {
		if _, err := e.svc.ProducerInstallDetail(ctx, ref, ""); !isCodeErr(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := e.svc.ProducerInstallDetail(ctx, "oci://"+repo+":1.14.0@sha256:"+strings.Repeat("0", 64), ""); err == nil {
		t.Fatal("a missing producer read")
	}
}

func TestProducerNotInstalledPerCluster(t *testing.T) {
	t.Parallel()
	_, digest, _ := strings.Cut(awsPackage, "@")
	installed := map[string][]block.InstalledProducer{"hub": {{Name: "provider-aws", Digest: digest}}, "eu-prod": {{Name: "provider-gcp", Digest: "sha256:other"}}}
	in, err := installDetail(installDoc, nil, installRef, installed, "", time.Unix(0, 0))
	if err != nil || len(in.Clusters) != 2 {
		t.Fatal(in, err)
	}
	if in.Clusters[0].State != installInstalled || in.Clusters[1].State != installMissing || in.Clusters[1].Code != string(refusal.ProducerNotInstalled) ||
		strings.Join(in.Suggestions, ",") != "eu-prod" || in.Completeness != fleet.CompletenessComplete {
		t.Fatalf("detail %+v", in)
	}
	if !strings.Contains(in.Clusters[1].Next, "--detail install --cluster eu-prod") {
		t.Fatalf("next %q", in.Clusters[1].Next)
	}
}

func TestProducerNotInstalledUnreadIsUnknown(t *testing.T) {
	t.Parallel()
	in, _ := installDetail(installDoc, nil, installRef, map[string][]block.InstalledProducer{"hub": nil}, "", time.Unix(0, 0))
	if in.Clusters[0].State != installMissing || in.Clusters[1].State != installUnread || in.Clusters[1].Code != "" || in.Completeness != fleet.CompletenessPartial {
		t.Fatalf("an unread member read as %+v", in)
	}
}

func TestInstallDetailHostedByName(t *testing.T) {
	t.Parallel()
	d := producer.Doc{Name: "team-queue", Version: "0.1.0", Spec: producer.Spec{Type: producer.TypeHosted, Hosted: &producer.Hosted{Base: "composition", Files: []string{"x.yaml"}},
		Install: []producer.Install{{Member: "hub"}}}}
	files := map[string][]byte{"x.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: queue}\n")}
	in, err := installDetail(d, files, installRef, map[string][]block.InstalledProducer{"hub": {{Name: "team-queue"}}}, "hub", time.Unix(0, 0))
	if err != nil || in.Clusters[0].State != installInstalled || in.Clusters[0].Identity != "" {
		t.Fatalf("detail %+v, %v", in, err)
	}
	files["x.yaml"] = []byte("kind: ClusterRole\n")
	if _, err := installDetail(d, files, installRef, nil, "", time.Unix(0, 0)); !isCodeErr(err, refusal.ContractInvalid) {
		t.Fatal(err)
	}
	if _, err := installDetail(installDoc, nil, installRef, nil, "eu-dev", time.Unix(0, 0)); !isCodeErr(err, refusal.NotAMember) {
		t.Fatal(err)
	}
}

func TestInstallDetailNeverHoldsCredential(t *testing.T) {
	t.Parallel()
	in, _ := installDetail(installDoc, nil, installRef, nil, "", time.Unix(0, 0))
	raw, _ := json.Marshal(in)
	for _, s := range []string{"secrets-store/platform/aws-hub", "secretRef", "password", "token", "BEGIN", "accessKey"} {
		if strings.Contains(string(raw), s) {
			t.Fatalf("the install detail holds %q: %s", s, raw)
		}
	}
}
