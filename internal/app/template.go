package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ignore"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/override"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// InitFrom is the golden path a service is created from and what the caller
// gives it.
type InitFrom struct {
	// From is an oci:// reference, a directory or the name of a starter
	// catalog golden path, such as http-postgres.
	From string
	// Trust holds the template keys the path's signature is verified with.
	// Nil, or a config with no template key, leaves the signature unchecked.
	Trust     *delivery.TrustConfig
	Overrides override.Overrides
	// RunPlugins are the plugins the path names that the caller asked to run.
	RunPlugins []string
	// Variables are the values of the path's template variables
	// (block.VariablesFile), checked against it before anything is read.
	Variables map[string]any
	// ConfirmSensitive asks a person to confirm the sensitive files the
	// creation writes; nil writes none (TemplateFileSensitive).
	ConfirmSensitive func(files []string) bool
	// Skeleton is the skeleton id (--language) among the path's skeletons;
	// empty picks the only one.
	Skeleton string
	// Without are the offerings the path requests that the service leaves
	// out (--without), named as the path bundles them.
	Without []string
}

// localOrigin is the Unknown line of a service whose origin is a local path.
const localOrigin = "The field origin.ref is a local path; publish the golden path and use its oci:// reference so others can resolve it"

// publishedOrigin is the Unknown line of a service created from a local
// folder whose contract names where the path is published.
const publishedOrigin = "origin.ref is the coordinate the golden path's contract names, read from a local folder: Pacto did not check that the published revision holds these files, so origin.digest may match no published revision"

// InitFrom creates a service from a golden path: it reads the path from a
// directory or a registry, verifies its signature when the trust config names
// a template key, then plans the folder like Init, validating strictly with
// the resolver before anything is written.
func (s *Service) InitFrom(ctx context.Context, opts InitOptions, from InitFrom) (*InitResult, error) {
	opts.Template = &pactify.Template{}
	if err := pactify.TemplateOptions(opts); err != nil { // refused before anything is pulled
		return nil, err
	}
	dir := opts.Dir
	if dir == "" {
		dir = opts.Name
	}
	absDir, err := s.env().absPath(dir)
	if err != nil {
		return nil, err
	}
	if from.From, err = s.starterTemplate(ctx, from.From); err != nil {
		return nil, err
	}
	t, err := s.resolveTemplate(ctx, from.From, absDir, from.Trust)
	if err != nil {
		return nil, err
	}
	files := filesOf(t.FS)
	if err := s.fetchSkeleton(ctx, files, files[DefaultContractPath], from.Skeleton, from.Trust, true); err != nil {
		return nil, err
	}
	t.FS = mapFS(files)
	notes, err := renderVariables(t, from.Variables)
	if err != nil {
		return nil, err
	}
	t.Overrides, t.ConfirmSensitive, t.Skeleton, t.Without = from.Overrides, from.ConfirmSensitive, from.Skeleton, from.Without
	t.Validate = s.templateValidator(absDir)
	t.RunPlugins = from.RunPlugins
	t.TrustConfigured = from.Trust != nil && from.Trust.HasTemplateKeys()
	t.Find = plugin.Find
	t.Now = s.env().now()
	if s.PluginRunner != nil {
		t.Run = s.PluginRunner.Run
	}
	opts.Template = t
	r, err := s.Init(ctx, opts)
	if r != nil {
		r.Unknown = append(r.Unknown, notes...)
	}
	switch {
	case r == nil || strings.HasPrefix(from.From, contract.OCIScheme):
	case strings.HasPrefix(t.Ref, contract.OCIScheme):
		r.Unknown = append(r.Unknown, publishedOrigin)
	default:
		r.Unknown = append(r.Unknown, localOrigin)
	}
	return r, err
}

// starterTemplate is from as an oci:// reference when it is a bare name,
// such as http-postgres, that names no folder here: the starter catalog's
// golden path of that name at this binary's version. Any other from is
// returned as is.
func (s *Service) starterTemplate(ctx context.Context, from string) (string, error) {
	if from == "" || strings.ContainsAny(from, `/\:.`) {
		return from, nil
	}
	abs, err := s.env().absPath(from)
	if err != nil {
		return from, nil
	}
	if _, err := os.Stat(abs); !errors.Is(err, fs.ErrNotExist) {
		return from, nil
	}
	r, err := s.starterEntry(ctx, catalogpack.KindGoldenPath, from, "--from")
	if err != nil {
		return "", err
	}
	return contract.OCIScheme + r.String(), nil
}

// resolveTemplate reads the golden path from, a directory or an oci://
// reference, and what service.origin records of it. An inferred golden path
// (template:<namespace>/<name>) is refused: it is never offered for creation
// until a person accepts it.
func (s *Service) resolveTemplate(ctx context.Context, from, absTarget string, trust *delivery.TrustConfig) (*pactify.Template, error) {
	if strings.HasPrefix(from, fleet.TemplateSubjectPrefix) {
		return nil, fmt.Errorf("%s is an inferred golden path: open it in Backstage, or accept it first with pacto block plan golden-path/<name> --start inferred:%s", from, strings.TrimPrefix(from, "template:"))
	}
	if strings.HasPrefix(from, contract.OCIScheme) {
		return s.ociTemplate(ctx, from, trust)
	}
	absFrom, err := s.env().absPath(from)
	if err != nil {
		return nil, err
	}
	return dirTemplate(from, absFrom, absTarget)
}

// dirTemplate reads a golden path from a directory: the files a bundle of it
// would hold, their content hash as the origin digest, and as the origin ref
// its published coordinate or a path relative to the created contract, so no
// host path is recorded.
func dirTemplate(from, absFrom, absTarget string) (*pactify.Template, error) {
	fsys, err := readTemplateDir(absFrom)
	if err != nil {
		return nil, fmt.Errorf("reading the golden path %s: %w", from, err)
	}
	raw, err := fs.ReadFile(fsys, "pacto.yaml")
	if err != nil {
		return nil, fmt.Errorf("reading the golden path %s: %w", from, err)
	}
	c, err := goldenPath(from, raw)
	if err != nil {
		return nil, err
	}
	digest, _ := lock.HashFS(fsys) // ponytail: a MapFS reads every file it holds
	ref := localRef(absFrom, absTarget)
	if c.Publish != nil && c.Publish.Bundle != "" && c.Service.Version != "" {
		ref = c.Publish.Bundle + ":" + c.Service.Version
	}
	return &pactify.Template{FS: fsys, Ref: ref, Digest: digest,
		Signature: fleet.CreationStep{Step: fleet.StepSignature, Status: fleet.StepStatusUnknown, Detail: "a directory carries no signature"}}, nil
}

// localRef is absFrom relative to absTarget. When the two share no parent
// below the filesystem root or the home folder, that path would spell out
// host folders such as /Users/<name>, so only the path's folder name is kept.
func localRef(absFrom, absTarget string) string {
	ref, _ := filepath.Rel(absTarget, absFrom) // ponytail: two absolute paths always have a relative path
	common := absTarget
	for _, part := range strings.Split(ref, string(filepath.Separator)) {
		if part == ".." {
			common = filepath.Dir(common)
		}
	}
	home, _ := os.UserHomeDir()
	if filepath.Dir(common) == common || home != "" && common != home && strings.HasPrefix(home, common+string(filepath.Separator)) {
		return filepath.Base(absFrom)
	}
	return filepath.ToSlash(ref)
}

// readTemplateDir reads the files a bundle of the directory would hold into
// memory, within the limits a pulled bundle is read with. A symlink or any
// other entry that is not a regular file is refused: os.DirFS follows a link
// out of the folder, to a secret or to a device that never ends.
func readTemplateDir(abs string) (fstest.MapFS, error) {
	if info, err := os.Lstat(filepath.Join(abs, ignore.IgnoreFileName)); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", ignore.IgnoreFileName)
	}
	dirFS := os.DirFS(abs)
	matcher, err := ignore.Load(dirFS)
	if err != nil {
		return nil, err
	}
	out := fstest.MapFS{}
	var total int64
	err = fs.WalkDir(ignore.FS(dirFS, matcher), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file: a golden path holds only files and folders", name)
		}
		f, err := dirFS.Open(name)
		var data []byte
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(f, oci.MaxFileSize+1))
			_ = f.Close()
		}
		if err != nil {
			return err
		}
		if total += int64(len(data)); len(data) > oci.MaxFileSize || total > oci.MaxTotalSize {
			return fmt.Errorf("%s is over the size a bundle may hold (%s a file, %d in all)", name, words.Count(oci.MaxFileSize, "byte", "bytes"), oci.MaxTotalSize)
		}
		out[name] = &fstest.MapFile{Data: data}
		return nil
	})
	return out, err
}

// ociTemplate pulls a golden path by the manifest digest its tag resolves to,
// so the bytes read are the bytes the signature check names. With template
// keys the pull reads past the disk cache, which serves a digest-pinned entry
// without rehashing it.
func (s *Service) ociTemplate(ctx context.Context, from string, trust *delivery.TrustConfig) (*pactify.Template, error) {
	if err := s.requireBundleStore(); err != nil {
		return nil, err
	}
	location, err := oci.ResolveRef(ctx, s.BundleStore, contract.TrimOCIScheme(from), "")
	if err != nil {
		return nil, err
	}
	repo, _, digest := contract.SplitOCIRef(location)
	if digest == "" {
		if digest, err = s.BundleStore.Resolve(ctx, location); err != nil {
			return nil, fmt.Errorf("resolving the golden path %s: %w", from, err)
		}
	}
	b, err := s.pullTemplate(ctx, repo, digest, trust != nil && trust.HasTemplateKeys())
	if err != nil {
		return nil, fmt.Errorf("pulling the golden path %s: %w", from, err)
	}
	raw, err := b.Raw()
	if err != nil {
		return nil, fmt.Errorf("reading the golden path %s: %w", from, err)
	}
	if _, err := goldenPath(from, raw); err != nil {
		return nil, err
	}
	sig, err := s.verifyTemplate(ctx, repo, digest, trust)
	if err != nil {
		return nil, err
	}
	hash, err := lock.HashFS(b.FS)
	if err != nil {
		return nil, fmt.Errorf("hashing the golden path %s: %w", from, err)
	}
	ref := from
	if !oci.HasExplicitTag(contract.TrimOCIScheme(from)) {
		ref = contract.OCIScheme + location // the tag it resolved to
	}
	return &pactify.Template{FS: b.FS, Ref: ref, Digest: hash, Signature: sig}, nil
}

// pullTemplate pulls repo@digest. A pull whose signature is then checked
// reads past the disk cache and refuses bytes of another digest.
func (s *Service) pullTemplate(ctx context.Context, repo, digest string, verified bool) (*contract.Bundle, error) {
	pinned := repo + "@" + digest
	logging.LoggerFromContext(ctx).Debug("pulling golden path", "ref", pinned)
	if !verified {
		return s.BundleStore.Pull(ctx, pinned)
	}
	store := s.BundleStore
	if u, ok := store.(interface{ Uncached() oci.BundleStore }); ok {
		store = u.Uncached()
	}
	b, got, err := oci.PullPinned(ctx, store, pinned)
	if err == nil && got != digest {
		err = fmt.Errorf("the registry answered %s with %s", pinned, got)
	}
	return b, err
}

// goldenPath parses a golden path's contract and refuses one that declares no
// service.template.
func goldenPath(from string, raw []byte) (*contract.Contract, error) {
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("reading the golden path %s: %w", from, err)
	}
	if c.Service.Template == nil {
		return nil, fmt.Errorf("%s is not a golden path: its contract declares no service.template; to copy a service use pacto pull", from)
	}
	return c, nil
}

// noTemplateKey is the signature step when no template key is configured.
const noTemplateKey = "signature not checked: no trust config names a template key; pass --trust or add a role: template key to PACTO_DELIVERY_TRUST"

// verifyTemplate checks repo@digest's signature against the trust config's
// template keys for repo. With none configured the signature is unknown; with
// some, anything short of a signature one of them verifies refuses creation
// with BlockSignatureUnverified, a code only a person clears.
func (s *Service) verifyTemplate(ctx context.Context, repo, digest string, trust *delivery.TrustConfig) (fleet.CreationStep, error) {
	step := fleet.CreationStep{Step: fleet.StepSignature, Status: fleet.StepStatusUnknown, Detail: noTemplateKey}
	if trust == nil || !trust.HasTemplateKeys() {
		return step, nil
	}
	keys := trust.TemplateKeys(repo)
	if len(keys) == 0 {
		return step, refusal.New(refusal.BlockSignatureUnverified, repo+"@"+digest, fmt.Sprintf("the golden path %s is refused: no template key in the trust config may sign golden paths in %s", repo, repo))
	}
	var signer string
	if err := verifyDigest(ctx, s.env().publishRegistry(), keysVerifier(*trust, "", keys, &signer), repo, digest); err != nil {
		if r, ok := refusal.As(err); ok {
			return step, r
		}
		return step, refusal.New(refusal.BlockSignatureUnverified, repo+"@"+digest, fmt.Sprintf("the golden path %s@%s is refused: no template key the trust config names verifies its signature", repo, digest)).WithCause(err)
	}
	step.Status, step.Detail = fleet.StepStatusDone, "signed by "+signer+", a template key of the trust config"
	return step, nil
}

// keysVerifier verifies a signature with the first of keys, of trust config
// t, that verifies it under t's requirePostQuantum rule for kind (each
// key's own kind when empty) and names that key in *signer.
func keysVerifier(t delivery.TrustConfig, kind string, keys []delivery.TrustedKey, signer *string) publish.BundleVerifier {
	return func(b, d []byte) (string, error) {
		var errs []error
		for _, k := range keys {
			p, err := signing.PolicyOf(k)
			if err == nil {
				var pt string
				if pt, err = pqVerifier(t, cmp.Or(kind, k.Role, delivery.KindRecord), k, publish.PolicyVerifier(p))(b, d); err == nil {
					*signer = keyName(k)
					return pt, nil
				}
			}
			errs = append(errs, fmt.Errorf("%s: %w", keyName(k), err))
		}
		return "", errors.Join(errs...)
	}
}

// pqVerifier is v, the check of a signature by k, under rule's
// requirePostQuantum for kind (delivery.TrustConfig.PostQuantumAs): the
// one rule every key-based signature Pacto reads goes through.
func pqVerifier(rule delivery.TrustConfig, kind string, k delivery.TrustedKey, v publish.BundleVerifier) publish.BundleVerifier {
	return func(b, d []byte) (string, error) {
		var pt string
		err := rule.PostQuantumAs(kind, k, func(b []byte) (err error) { pt, err = v(b, d); return err })(b)
		return pt, err
	}
}

// verifyDigest is publish.VerifyDigest answering the
// PostQuantumSignatureRequired refusal a signature got, which VerifyDigest
// answers in words, in place of its error.
func verifyDigest(ctx context.Context, reg publish.Registry, verify publish.BundleVerifier, repo, digest string) error {
	var pq *refusal.Refusal
	err := publish.VerifyDigest(ctx, reg, func(b, d []byte) (string, error) {
		pt, err := verify(b, d)
		if r, ok := refusal.As(err); ok && r.Code == refusal.PostQuantumSignatureRequired {
			pq = r
		}
		return pt, err
	}, repo, digest)
	if err != nil && pq != nil {
		return pq
	}
	return err
}

// keyName names a trusted key for a person.
func keyName(k delivery.TrustedKey) string {
	switch {
	case k.Identity != "" && k.Name != "":
		return k.Name + " (" + k.Identity + " from " + k.Issuer + ")"
	case k.Identity != "":
		return k.Identity + " from " + k.Issuer
	case k.Name != "":
		return k.Name
	}
	return "the template key"
}

// templateValidator validates a created contract strictly, with the resolver
// rooted at the folder it is created in, so configuration and policy refs
// resolve. With no bundle store there is no resolver and a ref fails closed.
func (s *Service) templateValidator(dir string) func(context.Context, *contract.Contract, []byte, fs.FS) []validation.Stage {
	var resolver validation.BundleResolver
	if s.BundleStore != nil {
		resolver = s.PolicyResolver(dir)
	}
	return func(ctx context.Context, c *contract.Contract, raw []byte, fsys fs.FS) []validation.Stage {
		return validation.ValidateStagesWithResolverAt(ctx, c, raw, fsys, resolver, s.env().now())
	}
}

// renderVariables checks values against the golden path's template
// variables and renders them into t's files; the origin digest stays the
// one of the path as published. A value outside a variable is refused
// with its code; a rule that could not be judged is returned as an
// Unknown line. A path that declares no variables takes none.
func renderVariables(t *pactify.Template, values map[string]any) ([]string, error) {
	raw, err := fs.ReadFile(t.FS, block.VariablesFile)
	if err != nil {
		if len(values) > 0 {
			return nil, refusal.New(refusal.ParameterNotDeclared, "variables", "the golden path "+t.Ref+" declares no template variables ("+block.VariablesFile+"), so it takes none")
		}
		return nil, nil
	}
	doc := schemax.Doc{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, refusal.New(refusal.ContractInvalid, block.VariablesFile, "the golden path's "+block.VariablesFile+" is no JSON object: "+err.Error())
	}
	refused, notes := block.CheckVariables(doc, values)
	rendered, bad := block.RenderVariables(filesOf(t.FS), doc, values)
	if refused = append(refused, bad...); len(refused) > 0 {
		return nil, &refused[0]
	}
	t.FS = mapFS(rendered)
	lines := make([]string, len(notes))
	for i, n := range notes {
		lines[i] = n.Path + ": " + n.Message
	}
	return lines, nil
}

// filesOf is every file of fsys, a golden path read into memory, by path.
func filesOf(fsys fs.FS) map[string][]byte {
	files := map[string][]byte{}
	_ = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[name], _ = fs.ReadFile(fsys, name) // ponytail: the path was read into memory whole
		}
		return nil
	})
	return files
}
