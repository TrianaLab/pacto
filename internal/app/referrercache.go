package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"golang.org/x/sync/singleflight"

	"github.com/trianalab/pacto/v4/pkg/publish"
)

// referrerCache is the referrers of each subject one read listed, by
// repository@digest, and the small layers it read, by the digest of their
// manifest. The provenance check, the publisher and owner verifications,
// the key hint and the import record each listed a revision's referrers
// again, about seven listings a revision, and read each signature up to
// three times; over a slow registry they spent the read's budget.
type referrerCache struct {
	group  singleflight.Group
	mu     sync.Mutex
	lists  map[string]referrerList
	layers map[string]cachedLayer
}

// cachedLayer is one small layer and its manifest's annotations.
type cachedLayer struct {
	body        []byte
	annotations map[string]string
}

// referrerList is one listing: every referrer, and ErrReferrersPartial when
// the registry served only the first page.
type referrerList struct {
	descs []v1.Descriptor
	err   error
}

type referrerCacheKey struct{}

// withReferrerCache is ctx with an empty referrer cache: one per fleet read,
// so a later read lists again.
func withReferrerCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, referrerCacheKey{}, &referrerCache{lists: map[string]referrerList{}, layers: map[string]cachedLayer{}})
}

// uncached is ctx with no referrer cache, for the read a cache entry makes:
// a registry under it that shares the cache too (a cachingRegistry wrapped
// again) would wait inside the entry's singleflight call on that same call,
// forever, and hang the whole read.
func uncached(ctx context.Context) context.Context {
	return context.WithValue(ctx, referrerCacheKey{}, (*referrerCache)(nil))
}

// list is repo@digest's listing, read from reg once per cache. A failed
// listing is not kept: the next caller asks again.
func (c *referrerCache) list(ctx context.Context, reg provenanceRegistry, repo, digest string) (referrerList, error) {
	key := repo + "@" + digest
	v, err, _ := c.group.Do(key, func() (any, error) {
		c.mu.Lock()
		l, ok := c.lists[key]
		c.mu.Unlock()
		if ok {
			return l, nil
		}
		descs, err := reg.ReferrerDescriptors(uncached(ctx), repo, digest)
		if err != nil && !errors.Is(err, publish.ErrReferrersPartial) {
			return nil, err
		}
		l = referrerList{descs: descs, err: err}
		c.mu.Lock()
		c.lists[key] = l
		c.mu.Unlock()
		return l, nil
	})
	if err != nil {
		return referrerList{}, err
	}
	return v.(referrerList), nil
}

// cachingRegistry is a provenanceRegistry whose referrer listings come from
// the cache of the fleet read in ctx, when ctx carries one.
type cachingRegistry struct{ provenanceRegistry }

// ReferrerDescriptors lists repo@digest's referrers once per read.
func (r cachingRegistry) ReferrerDescriptors(ctx context.Context, repo, digest string) ([]v1.Descriptor, error) {
	c, _ := ctx.Value(referrerCacheKey{}).(*referrerCache)
	if c == nil {
		return r.provenanceRegistry.ReferrerDescriptors(ctx, repo, digest)
	}
	l, err := c.list(ctx, r.provenanceRegistry, repo, digest)
	if err != nil {
		return nil, err
	}
	return slices.Clone(l.descs), l.err
}

// Referrers is the digests of repo@digest's referrers of artifactType, the
// read's one listing filtered as the registry filters it. A first page may
// miss what the filtered listing holds, so a paginated subject is asked
// again with the filter.
func (r cachingRegistry) Referrers(ctx context.Context, repo, digest, artifactType string) ([]string, error) {
	c, _ := ctx.Value(referrerCacheKey{}).(*referrerCache)
	if c == nil {
		return r.provenanceRegistry.Referrers(ctx, repo, digest, artifactType)
	}
	l, err := c.list(ctx, r.provenanceRegistry, repo, digest)
	if err != nil {
		return nil, err
	}
	if l.err != nil {
		return r.provenanceRegistry.Referrers(ctx, repo, digest, artifactType)
	}
	var out []string
	for _, d := range l.descs {
		if d.ArtifactType == artifactType {
			out = append(out, d.Digest.String())
		}
	}
	return out, nil
}

// Layer is repo@digest's one small layer, read once per read: a manifest
// digest names the same bytes every time. A failed read is not kept.
func (r cachingRegistry) Layer(ctx context.Context, repo, digest string) ([]byte, map[string]string, error) {
	c, _ := ctx.Value(referrerCacheKey{}).(*referrerCache)
	if c == nil {
		return r.provenanceRegistry.Layer(ctx, repo, digest)
	}
	key := repo + "@" + digest
	v, err, _ := c.group.Do("layer "+key, func() (any, error) {
		c.mu.Lock()
		l, ok := c.layers[key]
		c.mu.Unlock()
		if ok {
			return l, nil
		}
		body, ann, err := r.provenanceRegistry.Layer(uncached(ctx), repo, digest)
		if err != nil {
			return nil, err
		}
		l = cachedLayer{body: body, annotations: ann}
		c.mu.Lock()
		c.layers[key] = l
		c.mu.Unlock()
		return l, nil
	})
	if err != nil {
		return nil, nil, err
	}
	l := v.(cachedLayer)
	return slices.Clone(l.body), maps.Clone(l.annotations), nil
}

// referrersOnce is reg sharing the read's referrer listings, when it can
// list them unfiltered; else reg.
func referrersOnce(reg publish.Registry) publish.Registry {
	if pr, ok := reg.(provenanceRegistry); ok {
		return cachingRegistry{pr}
	}
	return reg
}
