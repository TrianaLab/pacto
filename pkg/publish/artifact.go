package publish

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/vuln"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Media types of the artifacts Pacto packages itself.
const (
	FluxConfigType types.MediaType = "application/vnd.cncf.flux.config.v1+json"
	FluxLayerType                  = types.MediaType(delivery.FluxContentMediaType)
	HelmConfigType types.MediaType = "application/vnd.cncf.helm.config.v1+json"
	HelmLayerType                  = types.MediaType(delivery.HelmChartMediaType)
	// SPDXType and CycloneDXType are the artifactTypes of the SBOM referrers
	// publish attaches: an SPDX JSON (.spdx.json) or CycloneDX JSON (.cdx.json)
	// file the build wrote.
	SPDXType      = "application/spdx+json"
	CycloneDXType = "application/vnd.cyclonedx+json"
	// ImagesType is the artifactType of the images record: the images a
	// published bundle deploys, as a signed referrer of the bundle.
	ImagesType = "application/vnd.pacto.images.v1+json"
	// ScanType is the artifactType of a scan result: the scanner's raw
	// output as the one layer, its format detected when read.
	ScanType = "application/vnd.pacto.scan.v1+json"
	// OpenVEXType is the artifactType of an OpenVEX document; a CycloneDX
	// VEX document is CycloneDXType.
	OpenVEXType = "application/vnd.openvex+json"
)

// Annotations on every SBOM, scan and VEX referrer Pacto attaches: what it
// did, who signed it, the service it speaks for and the tool that made it.
// AnnotationAction is the key the registry index reads an entry's action
// from.
const (
	AnnotationAction = ociindex.AnnAction
	AnnotationActor  = ociindex.AnnActor
	AnnotationObject = ociindex.AnnObject
	AnnotationTool   = "io.pacto.tool"
)

// The io.pacto.action values of the evidence referrers.
const (
	ActionSBOMAttached = "sbomAttached"
	ActionScanAttached = "scanAttached"
	ActionVEXAttached  = "vexAttached"
)

// SourceBuilt is the source of an image this publish built.
const SourceBuilt = "built"

// ImageRecord is one image a published bundle deploys.
type ImageRecord struct {
	// Name is the image artifact's name, or the image a derived section
	// deploys.
	Name       string `json:"name"`
	Repository string `json:"repository"`
	Digest     string `json:"digest"`
	// Source is how the image is had: SourceBuilt, flag:--image, or the
	// <manifest>:<line> that pins it by digest.
	Source string `json:"source"`
}

// ImageRefs names each image as <repository>@<digest>.
func ImageRefs(images []ImageRecord) []string {
	var refs []string
	for _, i := range images {
		refs = append(refs, i.Repository+"@"+i.Digest)
	}
	return refs
}

// imagesRecord is the body of the images record.
type imagesRecord struct {
	Images []ImageRecord `json:"images"`
}

// maxImagesRecordBytes bounds one images record read back.
const maxImagesRecordBytes = 64 << 10

// DecodeImages decodes an images record strictly: within its bound, no
// unknown field and every digest sha256:<64 hex>.
func DecodeImages(b []byte) ([]ImageRecord, error) {
	if len(b) > maxImagesRecordBytes {
		return nil, fmt.Errorf("the images record is %s, over the %d-byte bound", words.Count(len(b), "byte", "bytes"), maxImagesRecordBytes)
	}
	var r imagesRecord
	if err := strictjson.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("the images record: %w", err)
	}
	for _, i := range r.Images {
		if !digest.Valid(i.Digest) {
			return nil, fmt.Errorf("the images record names image %q with digest %q: want sha256:<64 hex>", i.Name, i.Digest)
		}
	}
	return r.Images, nil
}

// sbomType is the referrer type of the SBOM file at path. The schema allows
// only the two extensions.
func sbomType(path string) string {
	if strings.HasSuffix(path, ".cdx.json") {
		return CycloneDXType
	}
	return SPDXType
}

// checkSBOM refuses a file that is not the SBOM format its name says, so a
// wrong path is never attached and signed as an SBOM.
func checkSBOM(path, mt string, b []byte) error {
	var d struct {
		SPDXVersion string `json:"spdxVersion"`
		BOMFormat   string `json:"bomFormat"`
	}
	if json.Unmarshal(b, &d) != nil || (mt == SPDXType && !strings.HasPrefix(d.SPDXVersion, "SPDX-")) ||
		(mt == CycloneDXType && d.BOMFormat != "CycloneDX") {
		return fmt.Errorf("%s is not an SBOM of type %s", path, mt)
	}
	return nil
}

// checkScan refuses a file that is not a scan result Pacto reads (OSV,
// osv-scanner, Trivy, Grype or SARIF), so nothing else is attached and
// signed as one.
func checkScan(what string, b []byte) error {
	v, _, err := vuln.Parse(b)
	if _, ok := v.(*vuln.Report); !ok {
		return errors.Join(fmt.Errorf("%s is not a scan result Pacto reads (OSV, Trivy, Grype or SARIF JSON)", what), err)
	}
	return nil
}

// CheckVEX is the referrer type of the VEX document b, named what:
// OpenVEXType or CycloneDXType. Anything that is not an OpenVEX or
// CycloneDX VEX document is refused.
func CheckVEX(what string, b []byte) (string, error) {
	v, format, err := vuln.Parse(b)
	if _, ok := v.(*vuln.VEX); !ok {
		return "", errors.Join(fmt.Errorf("%s is not an OpenVEX or CycloneDX VEX document", what), err)
	}
	if format == vuln.FormatOpenVEX {
		return OpenVEXType, nil
	}
	return CycloneDXType, nil
}

// rawImage is an OCI image manifest Pacto writes byte by byte: one config, one
// layer, annotations and an optional subject. Flux artifacts, Helm charts and
// SBOM referrers are all this shape.
type rawImage struct {
	manifest, config []byte
	layer            v1.Layer
}

func (r rawImage) RawConfigFile() ([]byte, error)                         { return r.config, nil }
func (r rawImage) MediaType() (types.MediaType, error)                    { return types.OCIManifestSchema1, nil }
func (r rawImage) RawManifest() ([]byte, error)                           { return r.manifest, nil }
func (r rawImage) LayerByDigest(v1.Hash) (partial.CompressedLayer, error) { return r.layer, nil }

func describe(mt types.MediaType, b []byte) v1.Descriptor {
	h, size, _ := v1.SHA256(bytes.NewReader(b))
	return v1.Descriptor{MediaType: mt, Size: size, Digest: h}
}

// newArtifact builds the one-layer image. The config blob is never asked for
// through LayerByDigest (remote writes it from RawConfigFile), so the one
// layer answers every digest.
func newArtifact(artifactType string, configType types.MediaType, config []byte, layerType types.MediaType, layer []byte,
	annotations map[string]string, subject *v1.Descriptor) v1.Image {
	m := v1.Manifest{SchemaVersion: 2, MediaType: types.OCIManifestSchema1, ArtifactType: artifactType,
		Config: describe(configType, config), Layers: []v1.Descriptor{describe(layerType, layer)},
		Annotations: annotations, Subject: subject}
	b, _ := json.Marshal(m)
	img, _ := partial.CompressedToImage(rawImage{manifest: b, config: config, layer: static.NewLayer(layer, layerType)})
	return img
}

// newReferrer is newArtifact for a referrer of subject, also as the same
// bytes the write-once writer pushes under a pacto-sig tag.
func newReferrer(artifactType string, configType types.MediaType, config []byte, layerType types.MediaType, layer []byte,
	annotations map[string]string, subject v1.Descriptor) (v1.Image, ocireferrer.Artifact) {
	img := newArtifact(artifactType, configType, config, layerType, layer, annotations, &subject)
	m, _ := img.RawManifest() // a rawImage returns its bytes
	return img, ocireferrer.Artifact{
		Payload: layer, PayloadDesc: ocireferrer.Descriptor(string(layerType), layer),
		Config: config, ConfigDesc: ocireferrer.Descriptor(string(configType), config),
		Manifest: m, ManifestDesc: ocireferrer.Descriptor(string(types.OCIManifestSchema1), m),
	}
}

// Blob is body as a standalone artifact of artifactType with annotations,
// for a small signed record such as a data source.
func Blob(artifactType string, body []byte, annotations map[string]string) Artifact {
	return newArtifact(artifactType, types.MediaType(artifactType), []byte("{}"), types.MediaType(artifactType), body, annotations, nil)
}

// referrerArtifact is body (an SBOM, the images record) as a referrer of
// subject. The config media type is the artifact type too, so a registry
// that reports a referrer's type from its config (older ones do) lists it
// the same way.
func referrerArtifact(mt string, body []byte, subject v1.Descriptor, annotations map[string]string) (v1.Image, ocireferrer.Artifact) {
	return newReferrer(mt, types.MediaType(mt), []byte("{}"), types.MediaType(mt), body, annotations, subject)
}

// load turns what a builder wrote to dir into the artifact Pacto pushes, with
// annotations on its top-level manifest.
func load(kind, dir string, annotations map[string]string) (Artifact, error) {
	switch kind {
	case contract.ArtifactImage:
		return loadImage(dir, annotations)
	case contract.ArtifactChart:
		return loadChart(dir, annotations)
	}
	return loadManifests(dir, annotations)
}

// loadImage reads the one image or image index of an OCI image layout, or
// the one docker-save tarball (*.tar) the build wrote instead.
func loadImage(dir string, annotations map[string]string) (Artifact, error) {
	if _, err := os.Stat(filepath.Join(dir, "index.json")); err != nil {
		if tars, _ := filepath.Glob(filepath.Join(dir, "*.tar")); len(tars) == 1 {
			img, err := tarball.ImageFromPath(tars[0], nil)
			if err != nil {
				return nil, fmt.Errorf("the build wrote %s, which is not a docker-save tarball of one image: %w", filepath.Base(tars[0]), err)
			}
			return mutate.Annotations(img, annotations).(v1.Image), nil
		}
	}
	idx, err := layout.ImageIndexFromPath(dir)
	if err != nil {
		return nil, fmt.Errorf("the build did not write an OCI image layout to $PACTO_OUT: %w", err)
	}
	m, err := idx.IndexManifest()
	if err != nil {
		return nil, err
	}
	if len(m.Manifests) != 1 {
		return nil, fmt.Errorf("the OCI image layout holds %s; publish needs exactly one image or image index", words.Count(len(m.Manifests), "manifest", "manifests"))
	}
	d := m.Manifests[0]
	if d.MediaType.IsIndex() {
		child, err := idx.ImageIndex(d.Digest)
		if err != nil {
			return nil, err
		}
		return mutate.Annotations(child, annotations).(v1.ImageIndex), nil
	}
	img, err := idx.Image(d.Digest)
	if err != nil {
		return nil, err
	}
	return mutate.Annotations(img, annotations).(v1.Image), nil
}

// loadChart packages the one chart .tgz in dir as a Helm OCI chart, its
// Chart.yaml as the config.
func loadChart(dir string, annotations map[string]string) (Artifact, error) {
	tgzs, _ := filepath.Glob(filepath.Join(dir, "*.tgz"))
	if len(tgzs) != 1 {
		return nil, fmt.Errorf("the chart build wrote %d .tgz files to $PACTO_OUT; publish needs exactly one", len(tgzs))
	}
	tgz, err := os.ReadFile(tgzs[0])
	if err != nil {
		return nil, err
	}
	img, err := ChartArtifact(tgz, annotations)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(tgzs[0]), err)
	}
	return img, nil
}

// ChartArtifact is the packaged chart tgz as an OCI Helm chart: its
// Chart.yaml as the config, the tgz as the one layer, annotations on the
// manifest. The same tgz always gives the same digest.
func ChartArtifact(tgz []byte, annotations map[string]string) (v1.Image, error) {
	meta, err := chartMetadata(tgz)
	if err != nil {
		return nil, err
	}
	return newArtifact("", HelmConfigType, meta, HelmLayerType, tgz, annotations, nil), nil
}

// chartMetadata is the chart's Chart.yaml as JSON.
func chartMetadata(tgz []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("no Chart.yaml in the chart")
		}
		if err != nil {
			return nil, err
		}
		if parts := strings.Split(h.Name, "/"); len(parts) != 2 || parts[1] != "Chart.yaml" {
			continue
		}
		var meta map[string]any
		if err := yaml.NewDecoder(tr).Decode(&meta); err != nil {
			return nil, fmt.Errorf("reading the chart's Chart.yaml: %w", err)
		}
		return json.Marshal(meta)
	}
}

// loadManifests packages dir as a Flux artifact: one deterministic tar.gz, so
// the same files always publish under the same digest.
func loadManifests(dir string, annotations map[string]string) (Artifact, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, errors.New("the manifests build wrote nothing to $PACTO_OUT")
	}
	tgz, err := oci.BundleToTarGz(os.DirFS(dir))
	if err != nil {
		return nil, err
	}
	return newArtifact("", FluxConfigType, []byte("{}"), FluxLayerType, tgz, annotations, nil), nil
}

// maxImagesRecords is how many images records attached to one bundle are
// tried for the one a trusted publisher signed.
const maxImagesRecords = 4

// errNoTrustedImages is why a bundle's images are unknown.
var errNoTrustedImages = errors.New("no images record signed by a publisher this installation trusts is attached")

// TrustedImages is what repo@digest, the bundle of c, deploys: nothing when
// c declares no image artifact (publish attaches no images record then),
// else the images of the first images record attached to it that trusted
// accepts, among the first four. None accepted is an error, never "deploys
// nothing": an untrusted record could name no image at all. A nil c is read
// as one that declares images.
func TrustedImages(ctx context.Context, reg Registry, c *contract.Contract, repo, digest string, trusted func(record string) bool) ([]ImageRecord, error) {
	if c != nil && !declaresImage(c) {
		return nil, nil
	}
	records, err := reg.Referrers(ctx, repo, digest, ImagesType)
	if err != nil {
		return nil, err
	}
	for _, rd := range records[:min(len(records), maxImagesRecords)] {
		if !trusted(rd) {
			continue
		}
		body, _, err := reg.Layer(ctx, repo, rd)
		if err != nil {
			return nil, err
		}
		return DecodeImages(body)
	}
	return nil, errNoTrustedImages
}

// declaresImage reports whether c publishes an image artifact.
func declaresImage(c *contract.Contract) bool {
	return c.Publish != nil && slices.ContainsFunc(c.Publish.Artifacts, func(a contract.PublishArtifact) bool { return a.Type == contract.ArtifactImage })
}
