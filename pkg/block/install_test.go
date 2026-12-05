package block

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const installPackage = "xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a"

var installDoc = producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.14.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: installPackage,
	Install: []producer.Install{{Member: "hub", Identity: "key-hub"}, {Member: "eu-prod", Identity: "key-eu"}},
	Identity: []producer.Identity{{Member: "eu-prod", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod"},
		{Member: "hub", Cloud: "aws", Source: producer.SourceSecret, SecretRef: "secrets-store/platform/aws-hub"}}}}

var installRef = Ref{Repo: awsRepo, Version: "1.14.0", Digest: "sha256:" + strings.Repeat("1", 64)}

// installKernel is a kernel whose registry holds installDoc at installRef,
// signed, and the pg offering that uses it, with the facts f.
func installKernel(t *testing.T, f Facts) *Kernel {
	t.Helper()
	raw := []byte("kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n  package: " + installPackage + "\n" +
		"  install:\n    - {member: hub, identity: key-hub}\n    - {member: eu-prod, identity: key-eu}\n" +
		"  identity:\n    - {member: eu-prod, cloud: aws, source: IRSA, principal: \"arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod\"}\n" +
		"    - {member: hub, cloud: aws, source: Secret, secretRef: secrets-store/platform/aws-hub}\n")
	p := Block{Ref: installRef, Kind: KindProducer, Name: "provider-aws", Files: map[string][]byte{producer.File: raw}, Provenance: Provenance{Signer: "oidc:alice@acme.example"}}
	reg := (&fakeRegistry{}).add(p).add(bindingOffering("pg", installRef.String(), rdsCreates))
	return NewKernel(Options{Registry: reg, Facts: func(context.Context) Facts { return f }})
}

func TestKernelInstallDetailPerCluster(t *testing.T) {
	_, digest, _ := strings.Cut(installPackage, "@")
	k := installKernel(t, Facts{Producers: map[string][]InstalledProducer{"hub": {{Name: "provider-aws", Digest: digest}}, "eu-prod": {}}})
	in, err := k.Install(t.Context(), installRef, "", time.Unix(0, 0))
	if err != nil || in.Name != "provider-aws" || in.Signer != "oidc:alice@acme.example" || strings.Join(in.UsedBy, ",") != "pg" || in.Level != LevelGovern ||
		in.Completeness != completenessComplete || len(in.Clusters) != 2 || in.AsOf != "1970-01-01T00:00:00Z" {
		t.Fatalf("%+v %v", in, err)
	}
	if why := euProdMissing(in); why != "" {
		t.Fatalf("%s: %+v", why, in)
	}
	one, err := k.Install(t.Context(), installRef, "eu-prod", time.Unix(0, 0))
	if err != nil || len(one.Clusters) != 1 || one.Clusters[0].Member != "eu-prod" {
		t.Fatalf("%+v %v", one, err)
	}
}

// euProdMissing is what is wrong with in, where provider-aws is installed
// on hub and missing on eu-prod under an IRSA role; "" when nothing is.
func euProdMissing(in InstallDetail) string {
	eu := in.Clusters[1]
	switch {
	case eu.State != InstallMissing || eu.Code != string(refusal.ProducerNotInstalled):
		return "eu-prod is not missing"
	case !strings.Contains(eu.Manifests, "skipDependencyResolution: true") || !strings.Contains(eu.Prompt, "own credentials"):
		return "no manifests at the govern level"
	case eu.Identity == nil || eu.Identity.Source != "IRSA" || !strings.Contains(string(eu.Identity.Policy), "rds:CreateDBInstance"):
		return "no generated policy"
	case !strings.Contains(eu.Identity.Check, "--cluster eu-prod --attached-policy"):
		return "no check command"
	case in.Clusters[0].State != InstallInstalled || strings.Join(in.Suggestions, ",") != "eu-prod":
		return "hub is not installed"
	}
	return ""
}

func TestKernelInstallRefusals(t *testing.T) {
	k := installKernel(t, Facts{})
	for name, r := range map[string]Ref{"not a producer": {Repo: "reg.io/acme/pg", Digest: installRef.Digest}, "unpinned": {Repo: awsRepo, Version: "1.14.0"}} {
		if _, err := k.Install(t.Context(), r, "", time.Now()); codeOf(err) != refusal.ArgumentInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := k.Install(t.Context(), Ref{Repo: awsRepo, Digest: "sha256:none"}, "", time.Now()); codeOf(err) != refusal.NotFound {
		t.Fatal(err)
	}
	bad := NewKernel(Options{Registry: (&fakeRegistry{}).add(producerAt(installRef.Digest, []byte("kind: x"), nil))})
	if _, err := bad.Install(t.Context(), installRef, "", time.Now()); codeOf(err) != refusal.ContractInvalid {
		t.Fatal(err)
	}
	if _, err := k.Install(t.Context(), installRef, "eu-dev", time.Now()); codeOf(err) != refusal.NotAMember {
		t.Fatal(err)
	}
	// A member the producer names no cloud identity on shows none.
	plain := NewKernel(Options{Registry: (&fakeRegistry{}).add(producerAt(installRef.Digest,
		[]byte("kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n  package: "+pkgOld+"\n  install:\n    - member: hub\n"), nil))})
	if in, err := plain.Install(t.Context(), installRef, "", time.Now()); err != nil || in.Clusters[0].Identity != nil || len(in.UsedBy) != 0 {
		t.Fatalf("%+v %v", in, err)
	}
	// Offerings that could not be listed leave the detail partial and the
	// policy unknown, never generated.
	stale := NewKernel(Options{Registry: listing{fakeRegistry: (&fakeRegistry{}).add(producerAt(installRef.Digest, producerDoc("provider", "1.14.0", pkgOld), nil)), partial: "stale"}})
	in, err := stale.Install(t.Context(), installRef, "", time.Now())
	if err != nil || in.Completeness != completenessPartial || !strings.Contains(in.Partial, "stale") || in.Clusters[0].Identity.Policy != nil {
		t.Fatalf("%+v %v", in, err)
	}
}

// TestInstallDetailByLevel (Decision 7): platform answers the plan that
// publishes, govern the manifests, observe the prompt only.
func TestInstallDetailByLevel(t *testing.T) {
	for profile, want := range map[string]string{"platform": LevelPlatform, "idp": LevelPlatform, "hardened": LevelObserve, "": LevelGovern,
		// the chart's own spellings since 511-S9, alone or in a list
		"observe": LevelObserve, "govern": LevelGovern, "govern,platform": LevelPlatform} {
		in, err := installKernel(t, Facts{Read: true, Profile: profile}).Install(t.Context(), installRef, "eu-prod", time.Now())
		if err != nil || in.Level != want {
			t.Fatalf("%s: %+v %v", profile, in, err)
		}
		c := in.Clusters[0]
		switch want {
		case LevelPlatform:
			if c.Manifests != "" || c.Identity == nil || !strings.Contains(c.Prompt, "pacto block plan producer/provider-aws") {
				t.Errorf("platform %+v", c)
			}
		case LevelObserve:
			if c.Manifests != "" || c.Identity != nil || !strings.Contains(c.Prompt, "lets Pacto write nothing") {
				t.Errorf("observe %+v", c)
			}
		default:
			if c.Manifests == "" || c.Identity == nil {
				t.Errorf("govern %+v", c)
			}
		}
	}
}

// TestLevelOfUnreadFacts: facts not read whole are no observe level.
func TestLevelOfUnreadFacts(t *testing.T) {
	for _, profile := range []string{"hardened", "observe"} {
		if LevelOf(Facts{Profile: profile}) != LevelGovern {
			t.Fatalf("%s: facts not read whole are no observe level", profile)
		}
	}
}

func TestProducerNotInstalledUnreadIsUnknown(t *testing.T) {
	in, _ := installDetail(installDoc, nil, installRef, map[string][]InstalledProducer{"hub": nil}, "", time.Unix(0, 0))
	if in.Clusters[0].State != InstallMissing || in.Clusters[1].State != InstallUnread || in.Clusters[1].Code != "" || in.Completeness != completenessPartial {
		t.Fatalf("an unread member read as %+v", in)
	}
}

// TestInstallDetailHostedByContent: a hosted producer is installed only
// when the inventory lists it with the pinned artifact as its Source (its
// objects hold that artifact's content); one of the same name with no
// Source, or another artifact's, is missing.
func TestInstallDetailHostedByContent(t *testing.T) {
	d := producer.Doc{Name: "team-queue", Version: "0.1.0", Spec: producer.Spec{Type: producer.TypeHosted, Hosted: &producer.Hosted{Base: "composition", Files: []string{"x.yaml"}},
		Install: []producer.Install{{Member: "hub"}}}}
	files := map[string][]byte{"x.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: queue}\n")}
	src := installRef.Repo + "@" + installRef.Digest
	in, err := installDetail(d, files, installRef, map[string][]InstalledProducer{"hub": {{Name: "team-queue", Source: src}}}, "hub", time.Unix(0, 0))
	if err != nil || in.Clusters[0].State != InstallInstalled {
		t.Fatalf("detail %+v, %v", in, err)
	}
	for _, spoof := range []InstalledProducer{{Name: "team-queue"}, {Name: "team-queue", Source: installRef.Repo + "@sha256:other"}} {
		in, err := installDetail(d, files, installRef, map[string][]InstalledProducer{"hub": {spoof}}, "hub", time.Unix(0, 0))
		if err != nil || in.Clusters[0].State != InstallMissing {
			t.Fatalf("%+v read as %+v, %v", spoof, in, err)
		}
	}
	files["x.yaml"] = []byte("kind: ClusterRole\n")
	if _, err := installDetail(d, files, installRef, nil, "", time.Unix(0, 0)); codeOf(err) != refusal.ContractInvalid {
		t.Fatal(err)
	}
}

func TestInstallDetailNeverHoldsCredential(t *testing.T) {
	for _, profile := range []string{"platform", ""} {
		in, err := installKernel(t, Facts{Profile: profile}).Install(t.Context(), installRef, "", time.Now())
		raw, _ := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		// A static credential shows as its secrets-store reference and a
		// warning, never its value.
		if !strings.Contains(in.Clusters[0].Identity.ProviderConfig, "# warning: a static credential") {
			t.Fatalf("%+v", in.Clusters[0].Identity)
		}
		for _, s := range []string{"password", "token", "BEGIN", "accessKey", "secretAccessKey", "aws_secret"} {
			if strings.Contains(string(raw), s) {
				t.Fatalf("the install detail holds %q: %s", s, raw)
			}
		}
	}
}

// TestKernelSchemaDetail: a page of field details stamped with when it was
// read, partial when a branch was not walked.
func TestKernelSchemaDetail(t *testing.T) {
	b := detailBlock(t)
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(b)})
	d, err := k.SchemaDetail(t.Context(), b.Ref, "storageGi", Page{}, time.Unix(0, 0))
	if err != nil || len(d.Fields) != 1 || d.Completeness != completenessComplete || d.AsOf != "1970-01-01T00:00:00Z" {
		t.Fatalf("%+v %v", d, err)
	}
	b.Params["properties"].(map[string]any)["auth"] = map[string]any{"oneOf": []any{}}
	k = NewKernel(Options{Registry: (&fakeRegistry{}).add(b)})
	if d, err := k.SchemaDetail(t.Context(), b.Ref, "", Page{}, time.Now()); err != nil || d.Completeness != completenessPartial || d.Partial == "" {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := k.SchemaDetail(t.Context(), Ref{Repo: b.Ref.Repo}, "", Page{}, time.Now()); err == nil {
		t.Fatal("an unpinned block was explained")
	}
}

// TestKernelInstallReadsTheLiveInstallation: facts that hold no producer
// inventory or no profile take each from the live installation; facts that
// hold one keep it.
func TestKernelInstallReadsTheLiveInstallation(t *testing.T) {
	_, digest, _ := strings.Cut(installPackage, "@")
	k := installKernel(t, Facts{})
	k.o.Installation = func(context.Context) Facts {
		return Facts{Producers: map[string][]InstalledProducer{"hub": {{Name: "provider-aws", Digest: digest}}}, Profile: ProfilePlatform}
	}
	in, err := k.Install(t.Context(), installRef, "hub", time.Unix(0, 0))
	if err != nil || in.Level != LevelPlatform || in.Clusters[0].State != InstallInstalled {
		t.Fatalf("the live installation read as %+v, %v", in, err)
	}
	k = installKernel(t, Facts{Producers: map[string][]InstalledProducer{"hub": {}}, Profile: "default"})
	k.o.Installation = func(context.Context) Facts {
		return Facts{Producers: map[string][]InstalledProducer{}, Profile: ProfilePlatform}
	}
	if in, err = k.Install(t.Context(), installRef, "hub", time.Unix(0, 0)); err != nil || in.Level == LevelPlatform || in.Clusters[0].State != InstallMissing {
		t.Fatalf("facts that hold both read as %+v, %v", in, err)
	}
}
