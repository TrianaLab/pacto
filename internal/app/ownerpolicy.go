package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// OwnerPolicy is the owner policy that decides who may set the owner of a
// service whose bundle is ref (repository path), and when there is none, why.
// A server with OwnerPolicyPath reads its mount. Anyone else reads the
// ownerPolicy section of the signed target snapshots beside ref, verified
// with the trust config at trust (else the process's, s.TrustPath, else
// $PACTO_DELIVERY_TRUST): only
// snapshots a key scoped to their cluster signed, complete and fresh, count,
// and only when every one carries the same policy. Every root beside ref
// that holds target snapshots is read and must carry that one policy, so a
// copy of older snapshots pushed at a deeper path beside a repository never
// stands in for the installation's; and a cluster's snapshot older than one
// already read never counts (asOfMarks). Anything less is no policy:
// unknown, never an empty one.
func (s *Service) OwnerPolicy(ctx context.Context, ref, trust string) (*delivery.OwnerPolicy, string) {
	if s.OwnerPolicyPath != "" {
		return delivery.ReadOwnerPolicy(s.OwnerPolicyPath)
	}
	tc, err := DeliveryTrust(cmp.Or(trust, s.TrustPath))
	switch {
	case err != nil:
		return nil, "trust unreadable: " + err.Error()
	case tc == nil:
		return nil, "trust missing: no delivery trust config verifies the target snapshots that carry it"
	}
	var policy *delivery.OwnerPolicy
	var canonical []byte
	var first string
	why := s.eachTargetSnapshot(ctx, ref, tc, func(root string, snap *delivery.TargetSnapshot) string {
		switch {
		case snap.Completeness != fleet.CompletenessComplete:
			return "partial: the target snapshot of cluster " + snap.Cluster + " is " + string(snap.Completeness)
		case snap.OwnerPolicy == nil:
			return "the target snapshot of cluster " + snap.Cluster + " carries no owner policy"
		}
		c, _ := json.Marshal(snap.OwnerPolicy) // ponytail: encoding/json sorts map keys, so equal policies marshal equal
		switch {
		case canonical == nil:
			policy, canonical, first = snap.OwnerPolicy, c, root
		case bytes.Equal(c, canonical):
		case root == first:
			return "clusters disagree on the owner policy"
		default:
			return "the target snapshots at " + first + " and " + root + " carry different owner policies, so which is the installation's is unknown"
		}
		return ""
	})
	if why != "" {
		return nil, why
	}
	return policy, ""
}

// snapshotMark is the newest version of repo the installation's signed
// target snapshots carry as accepted (delivery.TargetSnapshot.Accepted),
// the highest any cluster's snapshot holds: the floor an edit's base never
// falls below, which no registry writer lowers (R7-2). configured says the
// installation's snapshots are expected: s reads its owner policy from
// them (no OwnerPolicyPath) and its delivery trust scopes a key to a
// cluster. Configured, a snapshot that does not count, or none found, is
// why the mark is unknown; unconfigured, there is no mark and no why.
func (s *Service) snapshotMark(ctx context.Context, repo string) (mark string, configured bool, why string) {
	if s.OwnerPolicyPath != "" {
		return "", false, ""
	}
	tc, err := DeliveryTrust(s.TrustPath)
	switch {
	case err != nil:
		return "", true, "trust unreadable: " + err.Error()
	case tc == nil || len(delivery.TargetSnapshotClusters(tc)) == 0:
		return "", false, ""
	}
	key := contract.CanonicalOCIRepository(repo)
	why = s.eachTargetSnapshot(ctx, repo, tc, func(_ string, snap *delivery.TargetSnapshot) string {
		if v := snap.Accepted[key]; v != "" && (mark == "" || semver.Compare(v, mark) > 0) {
			mark = v
		}
		return ""
	})
	if why != "" {
		return "", true, why
	}
	return mark, true, ""
}

// eachTargetSnapshot calls each with every target snapshot beside ref that
// counts (snapshotsAt) and the root it was read at, until each says why
// one does not. Every root beside ref that holds target snapshots is read,
// so a copy of older snapshots pushed at a deeper path beside a repository
// never stands in for the installation's. None found, a root that cannot
// be read, or one that does not count, is why.
func (s *Service) eachTargetSnapshot(ctx context.Context, ref string, tc *delivery.TrustConfig, each func(root string, snap *delivery.TargetSnapshot) string) string {
	found, look, failing := s.findTargetSnapshots(ctx, true, "oci://"+ref)
	switch {
	case failing != nil:
		return "the target snapshots beside " + ref + " could not be read"
	case len(found) == 0:
		return notFoundReason(ref, look)
	}
	for _, f := range found {
		root := contract.TrimOCIScheme(f)
		if why := s.snapshotsAt(ctx, root, tc, func(snap *delivery.TargetSnapshot) string { return each(root, snap) }); why != "" {
			return why
		}
	}
	return ""
}

// asOfMarks is, per cluster (its kube-system uid, unique across
// installations), the newest asOf of a target snapshot whose owner policy
// counted. With file set it is kept there too (beside the bundle cache), so
// a fresh process never takes a snapshot older than one an earlier process
// on this machine read (owner-policy-replay-window-fresh-process).
type asOfMarks struct {
	mu   sync.Mutex
	m    map[string]time.Time
	file string
	read bool
}

// see records asOf for cluster and reports whether it is no older than the
// newest already seen, and that newest. A file that cannot be read or
// written keeps the marks in memory alone.
func (a *asOfMarks) see(cluster string, asOf time.Time) (time.Time, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.read && a.file != "" {
		a.read = true
		if raw, err := os.ReadFile(a.file); err == nil {
			_ = json.Unmarshal(raw, &a.m) // a corrupt file is no mark
		}
	}
	newest, ok := a.m[cluster]
	switch {
	case ok && asOf.Before(newest):
		return newest, false
	case ok && asOf.Equal(newest):
		return asOf, true
	}
	if a.m == nil {
		a.m = map[string]time.Time{}
	}
	a.m[cluster] = asOf
	if a.file != "" {
		// ponytail: last writer wins between concurrent processes; a lost
		// mark is the in-memory window again, never a wrong policy.
		raw, _ := json.Marshal(a.m)
		_ = os.WriteFile(a.file, raw, 0o600)
	}
	return asOf, true
}

// versionMarks is, per repository (in its one form), the newest final
// version an edit's base read accepted, kept beside the bundle cache like
// asOfMarks: a registry writer who deletes, overwrites or hides that tag
// never lowers it (R7-2, R7-binding-base-rollback-residual).
type versionMarks struct {
	mu   sync.Mutex
	m    map[string]string
	file string
	read bool
}

// raise records version for repo when it is newer than the mark, and
// returns the mark when it is newer than version ("" otherwise). A file that cannot be read or
// written keeps the marks in memory alone.
func (v *versionMarks) raise(file, repo, version string) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.read {
		v.read, v.file = true, file
		if raw, err := os.ReadFile(file); err == nil {
			_ = json.Unmarshal(raw, &v.m) // a corrupt file is no mark
		}
	}
	key := contract.CanonicalOCIRepository(repo)
	switch was := v.m[key]; {
	case was != "" && semver.Compare(version, was) < 0:
		return was
	case was == version:
		return ""
	}
	if v.m == nil {
		v.m = map[string]string{}
	}
	v.m[key] = version
	if v.file != "" {
		// ponytail: last writer wins between concurrent processes, as
		// asOfMarks; a lost mark is the fleet view's check alone.
		raw, _ := json.Marshal(v.m)
		_ = os.WriteFile(v.file, raw, 0o600)
	}
	return ""
}

// acceptedMarksFile is where s keeps its versionMarks, beside the owner
// policy's marks; "" keeps them in memory.
func (s *Service) acceptedMarksFile() string {
	if f := s.policyMarksFile(); f != "" {
		return filepath.Join(filepath.Dir(f), "accepted-marks.json")
	}
	return ""
}

// policyMarksFile is where s keeps its asOfMarks: beside its bundle cache
// (pacto's cache directory), "" for a Service with none, which keeps them
// in memory.
func (s *Service) policyMarksFile() string {
	if dir := bundleStoreCacheDir(s.BundleStore); dir != "" {
		return filepath.Join(filepath.Dir(dir), "owner-policy-marks.json")
	}
	return ""
}

// notFoundReason says why no target snapshot beside ref was read: a
// repository that refused the read credentials is named first, since the
// remedy there is a read grant, not an operator that publishes.
func notFoundReason(ref string, look *impact.RegistryLookup) string {
	var denied []string
	for _, r := range look.Tried {
		if r.Outcome == impact.RegistryDenied {
			denied = append(denied, r.Repository)
		}
	}
	if len(denied) > 0 {
		return "the registry refused these credentials a read of " + strings.Join(denied, ", ") + ", so no target snapshot beside " + ref + " was read"
	}
	return "no target snapshot was found beside " + ref
}

// snapshotsAt calls each with every cluster's snapshot in the
// pacto-targets repository path, each one counted (counted), until each
// says why one does not: every cluster trust scopes a key to must have one
// (delivery.TargetSnapshotClusters), so dropping a cluster's tag never
// leaves only the most permissive snapshot to read.
func (s *Service) snapshotsAt(ctx context.Context, path string, trust *delivery.TrustConfig, each func(*delivery.TargetSnapshot) string) string {
	repo, err := ocireferrer.Open(path, ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
	var tags []string
	truncated := false
	if err == nil {
		tags, truncated, err = deliveryrecord.ListTargetSnapshotTags(ctx, repo)
	}
	if err != nil || truncated {
		return "the clusters in " + path + " could not all be listed"
	}
	s.policyMarks.mu.Lock()
	s.policyMarks.file = s.policyMarksFile()
	s.policyMarks.mu.Unlock()
	r := &snapshotReader{cache: &s.snapshots, trust: trust, now: s.env().now(), marks: &s.policyMarks}
	for _, tag := range tags {
		snap, why := r.counted(ctx, repo, path, tag)
		if snap == nil {
			return why
		}
		if why := each(snap); why != "" {
			return why
		}
	}
	for _, c := range delivery.TargetSnapshotClusters(trust) {
		if !slices.Contains(tags, delivery.TargetSnapshotTagPrefix+c) {
			return "the target snapshot of cluster " + c + ", whose key the trust config scopes to it, is missing, so the clusters' snapshots cannot all be read"
		}
	}
	return ""
}

// counted is the snapshot tagged tag, when it counts: signed by a key
// scoped to its cluster, named for the cluster of its tag, fresh and no
// older than one already read. Complete or not: a scoped operator's
// snapshot reads its namespaces alone, which leaves its accepted marks
// whole; the owner policy asks for a complete one itself.
func (r *snapshotReader) counted(ctx context.Context, repo *remote.Repository, path, tag string) (*delivery.TargetSnapshot, string) {
	cluster := strings.TrimPrefix(tag, delivery.TargetSnapshotTagPrefix)
	b, _, err := r.fetch(ctx, repo, path, tag)
	if err != nil {
		return nil, "the target snapshot of cluster " + cluster + " could not be read: " + err.Error()
	}
	st, v, err := delivery.OpenTargetSnapshot(b, r.trust, signing.OpenKey)
	snap := st.Predicate
	asOf, _ := time.Parse(time.RFC3339, snap.AsOf)
	switch {
	case err != nil:
		return nil, "the target snapshot of cluster " + cluster + " does not verify: " + err.Error()
	case !v.Scoped:
		return nil, "unscoped: the target snapshot of cluster " + cluster + " is signed by a key not scoped to it"
	case snap.Cluster != cluster:
		return nil, "the target snapshot under the tag of cluster " + cluster + " names cluster " + snap.Cluster
	case r.now.Sub(asOf) > delivery.TargetSnapshotFreshness || asOf.After(r.now.Add(targetSnapshotSkew)):
		return nil, "stale: the target snapshot of cluster " + cluster + " is from " + snap.AsOf
	}
	if newest, ok := r.marks.see(cluster, asOf); !ok {
		return nil, "replayed: the target snapshot of cluster " + cluster + " is from " + snap.AsOf + ", older than the one from " + newest.UTC().Format(time.RFC3339) + " already read"
	}
	return &snap, ""
}
