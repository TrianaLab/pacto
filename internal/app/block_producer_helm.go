package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	pgperrors "github.com/ProtonMail/go-crypto/openpgp/errors"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/boundio"
	"github.com/trianalab/pacto/v5/pkg/netguard"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// What a Helm https import reads at most, charged before the bytes are
// kept: a repository index, a packaged chart and its provenance file.
const (
	helmIndexLimit = 32 << 20
	helmChartLimit = 16 << 20
	helmProvLimit  = 64 << 10
)

// errHelmNotFound is what a helm fetch returns when the server answered
// that the file does not exist, which for a .prov means unsigned.
var errHelmNotFound = errors.New("the server holds no such file")

// helmChart is an imported chart as the OCI Helm chart a publish pushes:
// its repository under the registry, its version and the image.
type helmChart struct {
	repo, version string
	image         v1.Image
}

// helmEntry is one chart version of a Helm repository index.
type helmEntry struct {
	Version string   `yaml:"version"`
	URLs    []string `yaml:"urls"`
	Digest  string   `yaml:"digest"`
}

// imported is c with the chart its import start names as a digest-pinned
// OCI chart in the values, the start dropped, at the chart's version
// unless c sets one; the chart a publish pushes; and the provenance gate.
// The https URL is only where the chart was read: the declaration names
// oci://<registry>/platform/charts/<chart>@sha256 alone. A change with no
// import start is c as it is.
func (pl producerPlanner) imported(ctx context.Context, c block.Change) (block.Change, *helmChart, *block.GateResult, error) {
	if c.Start.Name() != "import" {
		return c, nil, nil, nil
	}
	index, chart, version, ok := helmSource(c.Start.Import)
	if !ok {
		return c, nil, nil, refusal.New(refusal.ArgumentInvalid, "start", "a producer imports a chart from import:https://<repository>/<chart>@<version>")
	}
	entry, chartURL, err := pl.helmEntry(ctx, index, chart, version)
	if err != nil {
		return c, nil, nil, err
	}
	tgz, err := pl.fetch(ctx, chartURL, helmChartLimit)
	if err != nil {
		return c, nil, nil, refusal.New(refusal.RegistryUnreadable, "start", "reading "+chartURL+": "+err.Error())
	}
	if sum := sha256Hex(tgz); entry.Digest != "" && entry.Digest != sum {
		return c, nil, nil, refusal.New(refusal.BlockSignatureUnverified, "start", "The chart "+chartURL+" is sha256:"+sum+", not the "+entry.Digest+" its index lists")
	}
	gate, err := pl.helmProvenance(ctx, chartURL, tgz)
	if err != nil {
		return c, nil, nil, err
	}
	img, err := publish.ChartArtifact(tgz, nil)
	if err != nil {
		return c, nil, nil, refusal.New(refusal.ContractInvalid, "start", "The address "+chartURL+" serves no packaged chart").WithCause(err)
	}
	digest, _ := img.Digest() // a chart artifact describes itself
	repo := path.Join(c.Registry, "platform", "charts", chart)
	values := maps.Clone(valuesOf(c))
	if values == nil {
		values = map[string]any{}
	}
	values["type"], values["package"] = producer.TypeChart, "oci://"+repo+"@"+digest.String()
	var edit block.Edit
	if c.Edit != nil {
		edit = *c.Edit
	}
	edit.Values, c.Edit, c.Start = values, &edit, nil
	c.Version = cmp.Or(c.Version, entry.Version)
	return c, &helmChart{repo: repo, version: entry.Version, image: img}, &gate, nil
}

// helmSource is the index URL, chart and version of an import start's
// ref: import:https://<repository>/<chart>@<version>, whose version the
// start parser reads as the part after @. Only https names a chart.
func helmSource(r *block.Ref) (index, chart, version string, ok bool) {
	u, err := url.Parse(r.Repo)
	version = cmp.Or(r.Version, r.Digest)
	if err != nil || u.Scheme != "https" || u.Host == "" || version == "" {
		return "", "", "", false
	}
	chart = path.Base(u.Path)
	if chart == "." || chart == "/" {
		return "", "", "", false
	}
	u.Path = path.Join(path.Dir(u.Path), "index.yaml")
	return u.String(), chart, version, true
}

// helmEntry is chart's version in the repository index at index, and the
// https URL of its packaged chart, resolved against the index.
func (pl producerPlanner) helmEntry(ctx context.Context, index, chart, version string) (helmEntry, string, error) {
	raw, err := pl.fetch(ctx, index, helmIndexLimit)
	if err != nil {
		return helmEntry{}, "", refusal.New(refusal.RegistryUnreadable, "start", "reading "+index+": "+err.Error())
	}
	var idx struct {
		Entries map[string][]helmEntry `yaml:"entries"`
	}
	if err := yaml.Unmarshal(raw, &idx); err != nil {
		return helmEntry{}, "", refusal.New(refusal.ContractInvalid, "start", "The address "+index+" serves no Helm repository index").WithCause(err)
	}
	i := slices.IndexFunc(idx.Entries[chart], func(e helmEntry) bool { return e.Version == version && len(e.URLs) > 0 })
	if i < 0 {
		return helmEntry{}, "", refusal.New(refusal.ProducerVersionMissing, "start", "The Helm repository index "+index+" lists no "+chart+" "+version)
	}
	e := idx.Entries[chart][i]
	base, _ := url.Parse(index) // helmSource built it
	ref, err := url.Parse(e.URLs[0])
	if err != nil || base.ResolveReference(ref).Scheme != "https" {
		return helmEntry{}, "", refusal.New(refusal.ArgumentInvalid, "start", "The Helm repository index "+index+" serves "+chart+" "+version+" from "+e.URLs[0]+": a chart is imported over https only")
	}
	return e, base.ResolveReference(ref).String(), nil
}

// helmProvenance is the provenance gate of tgz, read from chartURL.prov:
// verified when its clearsigned files entry is tgz's sha256 and its signer
// is a publisher trusted for producer; held for a person when the chart
// ships no .prov (BlockSignatureUnverified) or when the trusted publishers
// were not read or the signer is none of them (BlockPublisherNotTrusted).
// A .prov that is malformed, covers another file or whose signature does
// not verify is refused.
func (pl producerPlanner) helmProvenance(ctx context.Context, chartURL string, tgz []byte) (block.GateResult, error) {
	held := func(code refusal.Code, why string) (block.GateResult, error) {
		return block.GateResult{Gate: "provenance", Verdict: "held for a person: " + why, Code: code}, nil
	}
	refused := func(why string) (block.GateResult, error) {
		return block.GateResult{}, refusal.New(refusal.BlockSignatureUnverified, "start", "The provenance file "+chartURL+".prov "+why)
	}
	prov, err := pl.fetch(ctx, chartURL+".prov", helmProvLimit)
	switch {
	case errors.Is(err, errHelmNotFound):
		return held(refusal.BlockSignatureUnverified, chartURL+" ships no .prov, so no publisher signed it")
	case err != nil:
		return block.GateResult{}, refusal.New(refusal.RegistryUnreadable, "start", "reading "+chartURL+".prov: "+err.Error())
	}
	b, _ := clearsign.Decode(prov)
	if b == nil {
		return refused("is no clearsigned message")
	}
	if why := provCovers(b.Plaintext, path.Base(chartURL), tgz); why != "" {
		return refused(why)
	}
	keys, read := pl.publisherKeys(ctx)
	if !read {
		return held(refusal.BlockPublisherNotTrusted, "the publishers trusted for producer were not read")
	}
	signer, err := b.VerifySignature(keys, nil)
	switch {
	case errors.Is(err, pgperrors.ErrUnknownIssuer):
		return held(refusal.BlockPublisherNotTrusted, "its signer is no publisher trusted for producer")
	case err != nil:
		return refused("does not verify: " + err.Error())
	}
	return block.GateResult{Gate: "provenance", Verdict: "verified: signed by " + signerName(signer)}, nil
}

// provCovers is why the plaintext of a .prov does not cover tgz as file,
// "" when its files section lists file at tgz's sha256.
func provCovers(plaintext []byte, file string, tgz []byte) string {
	_, files, found := bytes.Cut(plaintext, []byte("\n...\n"))
	var prov struct {
		Files map[string]string `yaml:"files"`
	}
	if !found || yaml.Unmarshal(files, &prov) != nil {
		return "holds no files section"
	}
	if got, want := prov.Files[file], "sha256:"+sha256Hex(tgz); got != want {
		return fmt.Sprintf("lists %s at %q, not the %s read", file, got, want)
	}
	return ""
}

// signerName is the first identity of signer, its key id when it has none.
func signerName(signer *openpgp.Entity) string {
	if ids := slices.Sorted(maps.Keys(signer.Identities)); len(ids) > 0 {
		return ids[0]
	}
	return signer.PrimaryKey.KeyIdString()
}

// sha256Hex is the hex sha256 of b.
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// producerPublisherKeys are the PGP keys of the publishers the
// installation trusts for producer, and whether they were read.
// ponytail: none read until 515-S14's blocks.publishers[].kinds lands, so every
// signed chart is held for a person; read the entries that list producer then.
func producerPublisherKeys(context.Context) (openpgp.EntityList, bool) { return nil, false }

// errInternalHelmRepo refuses a Helm https address (the repository, a URL its
// index lists or a redirect) that resolves to a loopback, private,
// link-local or metadata address: a chart import runs at plan time, before a
// person approves anything (sec-c p12 F19). A person lists an internal
// repository in blocks.helmRepositories with allowPrivate.
var errInternalHelmRepo = errors.New("a chart is imported only from a public address: this one resolves to a loopback, private or link-local address, and blocks.helmRepositories lists it with no allowPrivate")

// helmClient fetches charts from Helm https repositories on public addresses.
var helmClient = helmClientFor(nil, nil)

// helmClientFor fetches charts over base (http.DefaultTransport when nil)
// on public addresses and the host:port pairs open lists, checked at dial
// time on every hop: a redirect is followed only to another https address,
// at most 10 hops.
func helmClientFor(base *http.Transport, open []string) *http.Client {
	return &http.Client{Timeout: time.Minute, Transport: netguard.Transport(base, errInternalHelmRepo, open),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing the redirect to %s: a chart is imported over https only", req.URL.Redacted())
			}
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			return nil
		}}
}

// helmFetch is the body at u through helmClient, or, when the caller's
// installation lists Helm repositories with allowPrivate, through a client
// that dials those alone on an internal address.
func helmFetch(ctx context.Context, u string, limit int64) ([]byte, error) {
	client := helmClient
	if open := blockFacts(ctx).Trust.PrivateHelmAddrs(); len(open) > 0 {
		client = helmClientFor(nil, open)
	}
	return helmFetcher(client)(ctx, u, limit)
}

// helmFetcher reads the body at u through client, at most limit bytes;
// errHelmNotFound when the server answers 404.
func helmFetcher(client *http.Client) func(ctx context.Context, u string, limit int64) ([]byte, error) {
	return func(ctx context.Context, u string, limit int64) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return nil, errHelmNotFound
		case resp.StatusCode != http.StatusOK:
			return nil, fmt.Errorf("%s answered %s", u, resp.Status)
		}
		b, err := boundio.ReadAll(resp.Body, limit)
		if errors.Is(err, boundio.ErrTooLarge) {
			err = fmt.Errorf("%s is over the %s Pacto reads", u, words.Count(limit, "byte", "bytes"))
		}
		return b, err
	}
}

// pushProducerChart writes an imported chart to its repository by digest
// and tags its version, unless that version already tags another chart.
func (s *Service) pushProducerChart(ctx context.Context, ch helmChart) error {
	reg := s.store(BlockCallerOf(ctx).Declare)
	head, err := reg.Head(ctx, ch.repo+":"+ch.version)
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, ch.repo, "reading "+ch.repo+":"+ch.version+": "+err.Error())
	}
	digest, err := reg.Write(ctx, ch.repo, ch.image)
	switch {
	case err != nil:
		return fmt.Errorf("writing %s: %w", ch.repo, err)
	case head == nil:
		return reg.Tag(ctx, ch.repo, digest, ch.version)
	case head.Digest != digest:
		return refusal.New(refusal.VersionConflict, "version", "The tag "+ch.repo+":"+ch.version+" already tags another chart, "+head.Digest)
	}
	return nil
}
