/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package producerinstaller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/tick"
	"github.com/trianalab/pacto/v5/pkg/xpkg"
)

// DefaultInterval is how often the installer reads the producers.
const DefaultInterval = time.Minute

// IdentityKey is the key of the accepted ConfigMap holding this cluster's
// installation identity, which the operator (the holder of the
// installation key) writes; until it does, the installer installs nothing.
const IdentityKey = "identity"

// Registry is what the installer reads of the installation registry.
// *publish.Client implements it.
type Registry interface {
	Tags(ctx context.Context, repo string) ([]string, error)
	Head(ctx context.Context, ref string) (*publish.Remote, error)
	Files(ctx context.Context, repo, digest string, limit int64) (string, map[string][]byte, error)
}

// Runner installs the verified producers that name its cluster. It reads
// only the registry, the accepted ConfigMap and the six resources it
// writes. Start makes it a manager.Runnable.
type Runner struct {
	Registry Registry
	// List lists the producer repositories (producer.Repository).
	List func(ctx context.Context) ([]string, error)
	// Signers is every identity whose signature of repo@digest verifies.
	Signers func(ctx context.Context, repo, digest string) ([]delivery.PublisherIdentity, error)
	// Publishers are the signers trusted for the kind producer; none
	// trusts no producer.
	Publishers []delivery.SignerRule
	// Client reads the accepted ConfigMap Namespace/Accepted.
	Client              client.Reader
	Namespace, Accepted string
	Dynamic             dynamic.Interface
	// Kept is the Compositions the pinned Crossplane package pkg ships
	// (xpkg.Compositions): a Configuration update that drops one a
	// composite resource still names is held (D21).
	Kept     func(ctx context.Context, pkg string) ([]string, error)
	Interval time.Duration
	Log      logr.Logger
}

// Start ticks every Interval until ctx ends. A failed tick is logged and
// retried on the next one.
func (r *Runner) Start(ctx context.Context) error {
	once := func(ctx context.Context) {
		if err := r.Tick(ctx); err != nil {
			r.Log.Error(err, "producers not installed; retrying on the next tick")
		}
	}
	once(ctx)
	tick.Every(ctx, cmp.Or(r.Interval, DefaultInterval), nil, nil, once)
	return nil
}

// Tick installs, or removes on a published delete or retire, each verified
// producer whose newest declaration names this cluster's identity. A
// producer that cannot be read is an error and is read again next tick; one
// that is held is logged with its refusal code and never written.
func (r *Runner) Tick(ctx context.Context) error {
	id, err := r.identity(ctx)
	if err != nil || id == "" {
		return err
	}
	repos, err := r.List(ctx)
	if err != nil {
		return fmt.Errorf("list the producers: %w", err)
	}
	var errs []error
	for _, repo := range repos {
		errs = append(errs, r.one(ctx, repo, id))
	}
	return errors.Join(errs...)
}

// one installs or removes the producer of repo.
func (r *Runner) one(ctx context.Context, repo, id string) error {
	d, held, err := r.Read(ctx, repo)
	switch {
	case err != nil:
		return err
	case held != nil:
		r.Log.Info("producer held", "repository", repo, "code", held.Code, "why", held.Message)
		return nil
	case !Names(d.Doc, id):
		return nil
	}
	installed, err := r.installed(ctx, d.Doc.Name)
	switch {
	case err != nil:
		return err
	case r.older(d, installed):
		return nil
	case d.Removal != "":
		return r.remove(ctx, installed)
	}
	objs, err := Render(d)
	if err != nil {
		r.Log.Info("producer held", "repository", repo, "why", err.Error())
		return nil
	}
	for _, u := range objs {
		if err := r.write(ctx, u); err != nil {
			return fmt.Errorf("install %s %s: %w", u.GetKind(), u.GetName(), err)
		}
	}
	return nil
}

// Names reports whether d installs on the cluster whose installation
// identity is id.
func Names(d producer.Doc, id string) bool {
	return slices.ContainsFunc(d.Spec.Install, func(in producer.Install) bool { return in.Identity == id })
}

// identity is this cluster's installation identity, "" until the operator
// wrote it.
func (r *Runner) identity(ctx context.Context) (string, error) {
	cm := &corev1.ConfigMap{}
	err := r.Client.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: r.Accepted}, cm)
	if apierrors.IsNotFound(err) || err == nil && cm.Data[IdentityKey] == "" {
		r.Log.Info("waiting for the operator to write this cluster's installation identity", "configmap", r.Accepted)
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the accepted producers: %w", err)
	}
	return cm.Data[IdentityKey], nil
}

// Read is the newest declaration of repo, verified: a declaration that
// does not parse, fails producer.Check, carries no verified signature or
// none by a publisher trusted for producer is held with the refusal that
// says why. An unreadable registry is an error.
func (r *Runner) Read(ctx context.Context, repo string) (Declaration, *refusal.Refusal, error) {
	tags, err := r.Registry.Tags(ctx, repo)
	if err != nil {
		return Declaration{}, nil, fmt.Errorf("list the versions of %s: %w", repo, err)
	}
	versions := semver.Filter(tags)
	if len(versions) == 0 {
		return Declaration{}, refusal.New(refusal.ProducerNotFound, repo, "The repository "+repo+" holds no version"), nil
	}
	head, err := r.Registry.Head(ctx, repo+":"+versions[0])
	if err == nil && head == nil {
		err = errors.New("the registry does not serve the version it lists")
	}
	if err != nil {
		return Declaration{}, nil, fmt.Errorf("read %s:%s: %w", repo, versions[0], err)
	}
	mt, files, err := r.Registry.Files(ctx, repo, head.Digest, producer.MaxBytes+producer.MaxHostedBytes)
	if err != nil {
		return Declaration{}, nil, fmt.Errorf("read %s@%s: %w", repo, head.Digest, err)
	}
	d := Declaration{Repo: repo, Digest: head.Digest, Files: files, Removal: producer.Removal(files)}
	if held := r.check(ctx, &d, mt, versions[0]); held != nil {
		return Declaration{}, held, nil
	}
	return d, nil, nil
}

// check parses and checks d's declaration, read under the version tag,
// and verifies who signed it. The signature covers the digest, so a
// declaration is held unless it names the producer of its repository and
// the version it was read under: an older signed declaration re-tagged as
// the newest, or one copied from another producer's repository, is a
// replay (sec-c p12 F6, F17).
func (r *Runner) check(ctx context.Context, d *Declaration, mt, tag string) *refusal.Refusal {
	doc, err := producer.Parse(d.Files[producer.File])
	if err == nil && mt != producer.MediaType {
		err = errors.New("it is a " + mt + " artifact")
	}
	if err != nil {
		// The parse error is a cause: the log reads it, Served hides it.
		return refusal.New(refusal.ContractInvalid, d.Source(), "The repository "+d.Source()+" holds no producer").WithCause(err)
	}
	if refs := producer.Check(doc); len(refs) > 0 {
		return &refs[0]
	}
	if doc.Name != path.Base(d.Repo) || doc.Version != tag {
		return refusal.New(refusal.DeclarationReplayed, d.Source(), fmt.Sprintf("The tag %s:%s holds the declaration of %s %s: a producer is read only under its own repository and version", d.Repo, tag, doc.Name, doc.Version))
	}
	d.Doc = doc
	return r.verify(ctx, *d)
}

// verify holds d unless a publisher trusted for producer signed it.
func (r *Runner) verify(ctx context.Context, d Declaration) *refusal.Refusal {
	signers, err := r.Signers(ctx, d.Repo, d.Digest)
	if len(signers) == 0 {
		why := "no signature verifies"
		if err != nil {
			why += ": " + err.Error()
		}
		return refusal.New(refusal.BlockSignatureUnverified, d.Source(), why)
	}
	for _, s := range signers {
		if slices.ContainsFunc(r.Publishers, func(p delivery.SignerRule) bool { return p.Matches(s) }) {
			return nil
		}
	}
	return refusal.New(refusal.BlockPublisherNotTrusted, d.Source(), "no publisher trusted for producer signed it")
}

// write creates u when absent, applies it over an object the installer
// wrote from another declaration and leaves alone one already up to date
// or one it did not write.
func (r *Runner) write(ctx context.Context, u *unstructured.Unstructured) error {
	ri := r.Dynamic.Resource(gvrOf(u))
	existing, err := ri.Get(ctx, u.GetName(), metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		_, err = ri.Create(ctx, u, metav1.CreateOptions{FieldManager: FieldManager})
		return err
	case err != nil:
		return err
	case !Ours(existing, u.GetLabels()[block.LabelBlock]):
		r.Log.Info("left alone: not installed by Pacto for this producer", "kind", u.GetKind(), "name", u.GetName())
		return nil
	case existing.GetAnnotations()[AnnotationSource] == u.GetAnnotations()[AnnotationSource]:
		return nil
	}
	if held, err := r.dropsInUse(ctx, u); err != nil || held {
		return err
	}
	_, err = ri.Apply(ctx, u.GetName(), u, metav1.ApplyOptions{FieldManager: FieldManager})
	return err
}

// dropsInUse holds the update u of a Configuration whose package drops a
// Composition a composite resource still names (BlockInUse, D21): each
// moves on its next provision Operation first. A composite list or a
// package not read is an error, so the update waits for the next tick.
func (r *Runner) dropsInUse(ctx context.Context, u *unstructured.Unstructured) (bool, error) {
	if u.GetKind() != "Configuration" {
		return false, nil
	}
	pkg, _, _ := unstructured.NestedString(u.Object, "spec", "package")
	xrs, err := xpkg.DroppedInUse(ctx, r.Dynamic, u.GetName(), func(ctx context.Context) ([]string, error) {
		if r.Kept == nil {
			return nil, errors.New("no registry reads the package " + pkg)
		}
		return r.Kept(ctx, pkg)
	})
	if err != nil {
		return true, fmt.Errorf("the composite resources that may name the Compositions of Configuration %s were not read: %w", u.GetName(), err)
	}
	if len(xrs) > 0 {
		r.Log.Info("producer held", "code", refusal.BlockInUse, "configuration", u.GetName(), "package", pkg,
			"why", "the update drops Compositions still in use: "+strings.Join(xrs, "; ")+"; move each with its next provision Operation")
		return true, nil
	}
	return false, nil
}

// older holds d, logged with DeclarationReplayed, when its version is
// below the highest block version installed for its producer, or when it
// removes the producer at a version not above it: a removal or an older
// version signed earlier, read as the newest once the newer tags are
// deleted, changes nothing installed.
func (r *Runner) older(d Declaration, installed []installedObject) bool {
	high := ""
	for _, o := range installed {
		if v := o.u.GetLabels()[block.LabelBlockVersion]; high == "" || semver.Compare(v, high) > 0 {
			high = v
		}
	}
	c := semver.Compare(d.Doc.Version, high)
	if high == "" || c > 0 || c == 0 && d.Removal == "" {
		return false
	}
	r.Log.Info("producer held", "repository", d.Repo, "code", refusal.DeclarationReplayed,
		"why", d.Doc.Version+" is not newer than the installed "+high+": publish a new version to change it")
	return true
}

// installedObject is one object the installer wrote, and its resource.
type installedObject struct {
	gvr schema.GroupVersionResource
	u   *unstructured.Unstructured
}

// installed is every object the installer wrote for the producer name.
func (r *Runner) installed(ctx context.Context, name string) ([]installedObject, error) {
	sel := labels.SelectorFromSet(labels.Set{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: name}).String()
	var out []installedObject
	for _, gvr := range Resources() {
		l, err := r.Dynamic.Resource(gvr).List(ctx, metav1.ListOptions{LabelSelector: sel})
		if err != nil {
			return nil, fmt.Errorf("list the %s of %s: %w", gvr.Resource, name, err)
		}
		for i := range l.Items {
			if Ours(&l.Items[i], name) {
				out = append(out, installedObject{gvr, &l.Items[i]})
			}
		}
	}
	return out, nil
}

// Ours reports whether the installer wrote u for the producer name: it
// carries Pacto's labels for name and a managedFields entry of
// FieldManager.
func Ours(u *unstructured.Unstructured, name string) bool {
	l := u.GetLabels()
	if l[block.LabelManagedBy] != block.ManagedBy || l[block.LabelBlock] != name {
		return false
	}
	return slices.ContainsFunc(u.GetManagedFields(), func(f metav1.ManagedFieldsEntry) bool { return f.Manager == FieldManager })
}

// remove deletes the objects the installer wrote for a producer.
func (r *Runner) remove(ctx context.Context, installed []installedObject) error {
	for _, o := range installed {
		if err := r.Dynamic.Resource(o.gvr).Delete(ctx, o.u.GetName(), metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("remove %s %s: %w", o.u.GetKind(), o.u.GetName(), err)
		}
	}
	return nil
}

// Packages is every package the verified producers naming the identity id
// install, sorted: what the operator writes to the accepted ConfigMap the
// installer's admission policy reads. A producer that cannot be read is an
// error, so a partial list is never written; a held one adds nothing.
func (r *Runner) Packages(ctx context.Context, id string) ([]string, error) {
	repos, err := r.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the producers: %w", err)
	}
	var out []string
	for _, repo := range repos {
		d, held, err := r.Read(ctx, repo)
		switch {
		case err != nil:
			return nil, err
		case held != nil || !Names(d.Doc, id) || d.Removal != "":
			continue
		}
		if d.Doc.Spec.Package != "" {
			out = append(out, d.Doc.Spec.Package)
		}
		for _, dep := range d.Doc.Spec.Dependencies {
			out = append(out, dep.Package)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
