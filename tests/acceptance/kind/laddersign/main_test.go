package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

// The record the kind scenario writes is one the promoter reads as it does:
// listed on the cluster's ladder stream, verified under the root the command
// wrote as the person it names, confirming the declared chain and the
// proposed rung as a leaf bound to the proposal digest.
func TestRunWritesWhatThePromoterReads(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	repoPath := strings.TrimPrefix(srv.URL, "http://") + "/acme/pacto-delivery-approvals"
	proposal := delivery.LadderProposal{{Name: "preview", Source: "namespaces *-preview, 2 found", Provenance: delivery.RungInferred}}
	view := delivery.EnvironmentsView{
		Declared: []delivery.LadderRung{{Name: "staging", Provenance: delivery.RungDeclared},
			{Name: "production", Upstream: "staging", Provenance: delivery.RungDeclared}},
		Proposal: proposal, ProposalDigest: delivery.ProposalDigest(proposal), Repository: repoPath}
	dir := t.TempDir()
	viewFile, rootFile := filepath.Join(dir, "view.json"), filepath.Join(dir, "trusted_root.json")
	b, _ := json.Marshal(view)
	if err := os.WriteFile(viewFile, b, 0o600); err != nil {
		t.Fatal(err)
	}
	req := request{root: rootFile, view: viewFile, cluster: "cluster-uid", email: "alice@acme.test", issuer: "https://idp.acme.test"}

	var out bytes.Buffer
	if err := run(t.Context(), testutil.New(t), req, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "confirmed 3 rungs of cluster-uid as alice@acme.test; recorded ") {
		t.Errorf("output %q", out.String())
	}
	repo, _ := ocireferrer.Open(repoPath, ocireferrer.Options{})
	recs, cut, _, err := (&deliveryrecord.Reader{}).ListLadder(t.Context(), repo, "cluster-uid")
	if err != nil || cut || len(recs) != 1 {
		t.Fatalf("ListLadder: %d records, cut %v, %v", len(recs), cut, err)
	}
	root, _ := os.ReadFile(rootFile)
	var signer delivery.PublisherIdentity
	st, at, err := delivery.OpenLadderRecord(recs[0].Bundle, func(b []byte) (time.Time, error) {
		id, t, err := signing.VerifyPerson(b, req.issuer, string(root))
		signer = id
		return t, err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Predicate.Check(at); err != nil {
		t.Fatal(err)
	}
	p := st.Predicate
	if signer.Subject != req.email || p.Signer != signer || p.ClusterID != "cluster-uid" || p.ProposalDigest != view.ProposalDigest {
		t.Fatalf("record %+v signed by %+v", p, signer)
	}
	rungs, _, _ := delivery.ConfirmedLadder([]delivery.VerifiedLadder{{Record: p, SignedAt: at}}, "cluster-uid", []string{"staging", "production"})
	if len(rungs) != 1 || rungs[0].Name != "preview" || rungs[0].Provenance != delivery.RungConfirmed || rungs[0].Upstream != "" {
		t.Fatalf("confirmed %+v", rungs)
	}

	// Once preview is confirmed, a second record lets Pacto create the
	// namespace it waits on: no proposal is left, the namespaces digest binds.
	view.Confirmed, view.Proposal, view.ProposalDigest = []delivery.LadderRung{{Name: "preview", Provenance: delivery.RungConfirmed}}, nil, ""
	b, _ = json.Marshal(view)
	_ = os.WriteFile(viewFile, b, 0o600)
	allow := req
	allow.namespaces = "preview"
	if err := run(t.Context(), testutil.New(t), allow, io.Discard); err != nil {
		t.Fatal(err)
	}
	if recs, _, _, _ = (&deliveryrecord.Reader{}).ListLadder(t.Context(), repo, "cluster-uid"); len(recs) != 2 {
		t.Fatalf("ListLadder after the namespaces record: %d records", len(recs))
	}
	root, _ = os.ReadFile(rootFile)
	var allowed *delivery.LadderRecord
	for _, f := range recs {
		st, at, err := delivery.OpenLadderRecord(f.Bundle, func(b []byte) (time.Time, error) {
			_, t, err := signing.VerifyPerson(b, req.issuer, string(root))
			return t, err
		})
		if err == nil && st.Predicate.Check(at) == nil {
			allowed = &st.Predicate
		}
	}
	if allowed == nil || allowed.NamespacesDigest != delivery.NamespacesDigest([]string{"preview"}) || allowed.ProposalDigest != "" {
		t.Fatalf("the namespaces record: %+v", allowed)
	}

	for _, bad := range []request{{}, {root: rootFile, view: filepath.Join(dir, "missing.json"), cluster: "c", email: "e"}} {
		if err := run(t.Context(), testutil.New(t), bad, io.Discard); err == nil {
			t.Errorf("%+v ran", bad)
		}
	}
	view.Repository = ""
	b, _ = json.Marshal(view)
	_ = os.WriteFile(viewFile, b, 0o600)
	if err := run(t.Context(), testutil.New(t), req, io.Discard); err == nil || !strings.Contains(err.Error(), "no approvals repository") {
		t.Errorf("a view with no repository: %v", err)
	}
}

// With -map the command publishes the platform map as the promoter reads it:
// the next ladder-<n> of <registry>/pacto-ladder, a ladder declaration a
// person signed under the root it wrote; a map that does not check is never
// pushed.
func TestRunPublishesThePlatformMap(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	reg := strings.TrimPrefix(srv.URL, "http://") + "/acme"
	dir := t.TempDir()
	mapFile, rootFile := filepath.Join(dir, "ladder.yaml"), filepath.Join(dir, "trusted_root.json")
	doc := "environments: [{name: dev}, {name: qa}, {name: production}]\nladders: [{name: data, path: [dev, qa, production]}]\n"
	if err := os.WriteFile(mapFile, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	req := request{root: rootFile, platformMap: mapFile, registry: reg, email: "alice@acme.test", issuer: "https://idp.acme.test"}
	var out bytes.Buffer
	if err := run(t.Context(), testutil.New(t), req, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "/acme/pacto-ladder:ladder-1 (sha256:") {
		t.Errorf("output %q", out.String())
	}
	repo, _ := ocireferrer.Open(reg+"/pacto-ladder", ocireferrer.Options{})
	bundle, _, err := ocireferrer.Fetch(t.Context(), repo, "ladder-1", delivery.SettingsArtifactType, 2*delivery.MaxSettingsBytes)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := os.ReadFile(rootFile)
	d, err := delivery.OpenDeclaration(bundle, "ladder", func(b []byte) error {
		_, _, err := signing.VerifyPerson(b, req.issuer, string(root))
		return err
	})
	if err != nil || d.Values != doc || d.Agent {
		t.Fatalf("declaration %+v: %v", d, err)
	}
	if err := run(t.Context(), testutil.New(t), req, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ocireferrer.Fetch(t.Context(), repo, "ladder-2", delivery.SettingsArtifactType, 2*delivery.MaxSettingsBytes); err != nil {
		t.Errorf("a second publish is not ladder-2: %v", err)
	}

	_ = os.WriteFile(mapFile, []byte("environments: [{name: dev, upstreams: [dev]}]\nladders: [{name: d, path: [dev]}]\n"), 0o600)
	if err := run(t.Context(), testutil.New(t), req, io.Discard); err == nil || !strings.Contains(err.Error(), "EnvironmentSelfUpstream") {
		t.Errorf("a map that does not check: %v", err)
	}
	if err := run(t.Context(), testutil.New(t), request{platformMap: mapFile}, io.Discard); err == nil {
		t.Error("-map with no registry ran")
	}
}

// With -placement the command publishes the placement after the map, in the
// same run so one root verifies both: the next <name>-<n> of
// <registry>/pacto-placements, a placement declaration a person signed; a
// placement the map refuses publishes neither.
func TestRunPublishesThePlacement(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	reg := strings.TrimPrefix(srv.URL, "http://") + "/acme"
	dir := t.TempDir()
	mapFile, plFile, rootFile := filepath.Join(dir, "ladder.yaml"), filepath.Join(dir, "sandbox.yaml"), filepath.Join(dir, "trusted_root.json")
	_ = os.WriteFile(mapFile, []byte("environments: [{name: dev}, {name: sandbox, limits: {defaultDeny: true}}]\nladders: [{name: lab, path: [dev, sandbox]}]\n"), 0o600)
	doc := "environment: sandbox\ntarget: {cluster: kind, namespace: team-a}\n"
	_ = os.WriteFile(plFile, []byte(doc), 0o600)
	req := request{root: rootFile, platformMap: mapFile, placement: plFile, registry: reg, email: "alice@acme.test", issuer: "https://idp.acme.test"}
	var out bytes.Buffer
	if err := run(t.Context(), testutil.New(t), req, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "published the placement as "+reg+"/pacto-placements:sandbox-1 (sha256:") {
		t.Errorf("output %q", out.String())
	}
	repo, _ := ocireferrer.Open(reg+"/pacto-placements", ocireferrer.Options{})
	bundle, _, err := ocireferrer.Fetch(t.Context(), repo, "sandbox-1", delivery.SettingsArtifactType, 2*delivery.MaxSettingsBytes)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := os.ReadFile(rootFile)
	d, err := delivery.OpenDeclaration(bundle, "placement", func(b []byte) error {
		_, _, err := signing.VerifyPerson(b, req.issuer, string(root))
		return err
	})
	if err != nil || d.Values != doc || d.Agent {
		t.Fatalf("declaration %+v: %v", d, err)
	}
	_ = os.WriteFile(plFile, []byte("environment: qa\ntarget: {cluster: kind, namespace: team-a}\n"), 0o600)
	if err := run(t.Context(), testutil.New(t), req, io.Discard); err == nil || !strings.Contains(err.Error(), "does not check") {
		t.Errorf("a placement the map refuses: %v", err)
	}
	if _, _, err := ocireferrer.Fetch(t.Context(), repo, "sandbox-2", delivery.SettingsArtifactType, 2*delivery.MaxSettingsBytes); err == nil {
		t.Error("a refused placement was published")
	}
}

// TestRunPublishesTheStage: -stage publishes the Stage block as the next
// <name>-<n> of <registry>/pacto-stages, signed as the person the promoter
// verifies, and a Stage the document refuses publishes nothing.
func TestRunPublishesTheStage(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	reg := strings.TrimPrefix(srv.URL, "http://") + "/acme"
	dir := t.TempDir()
	stFile, rootFile := filepath.Join(dir, "scanner.yaml"), filepath.Join(dir, "trusted_root.json")
	doc := "namespace: vulns\nspec:\n  service: {name: scanner}\n  environment: vulns\n  applyRef: {name: scanner}\n  gates: {vulnerabilities: {minSeverity: medium}}\n"
	_ = os.WriteFile(stFile, []byte(doc), 0o600)
	req := request{root: rootFile, stage: stFile, registry: reg, email: "alice@acme.test", issuer: "https://idp.acme.test"}
	var out bytes.Buffer
	if err := run(t.Context(), testutil.New(t), req, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "published the stage as "+reg+"/pacto-stages:scanner-1 (sha256:") {
		t.Errorf("output %q", out.String())
	}
	repo, _ := ocireferrer.Open(reg+"/pacto-stages", ocireferrer.Options{})
	bundle, _, err := ocireferrer.Fetch(t.Context(), repo, "scanner-1", delivery.SettingsArtifactType, 2*delivery.MaxSettingsBytes)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := os.ReadFile(rootFile)
	d, err := delivery.OpenDeclaration(bundle, "stage", func(b []byte) error {
		_, _, err := signing.VerifyPerson(b, req.issuer, string(root))
		return err
	})
	if err != nil || d.Values != doc || d.Tag != "scanner-1" {
		t.Fatalf("declaration %+v: %v", d, err)
	}
	_ = os.WriteFile(stFile, []byte(strings.Replace(doc, "medium", "severe", 1)), 0o600)
	if err := run(t.Context(), testutil.New(t), req, io.Discard); err == nil || !strings.Contains(err.Error(), "does not check") {
		t.Errorf("a Stage the document refuses: %v", err)
	}
}
