package dashboard

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// RemoteDelivery is the delivery of a cluster other than the dashboard's own,
// as the host reads it for one request. A remote only reads: every write on
// it is refused with RemoteClusterReadOnly and the command that acts there.
type RemoteDelivery struct {
	Cluster fleet.Cluster
	// API reads the cluster; nil when Err or Hidden is set.
	API DeliveryAPI
	// Err says why the cluster could not be read: its listing is partial
	// and shows none of its objects.
	Err error
	// AsOf is when the cluster's objects were recorded, when they are
	// records; nil means read now.
	AsOf *time.Time
	// Hidden is a cluster the reader may not see, or one with no live
	// channel: counted, never named.
	Hidden bool
	// Context is the kubeconfig context that reaches the cluster, which the
	// command that acts there switches to; empty when none does.
	Context string
	// Act says how to act on the cluster when no context reaches it, such
	// as a member whose held requests a person decides on the hub.
	Act string
}

// namespacesHidden is a remote API that left out the namespaces the reader
// may not list there: it says how many, never which.
type namespacesHidden interface{ HiddenNamespaces() int }

// partlyUnreadable is a remote API that says what of the cluster it could
// not read or verify, such as a member's records.
type partlyUnreadable interface{ Unreadable() []string }

// next is command (a pacto delivery command) run in r's cluster: pacto
// delivery reads the current kubeconfig context, so it first switches to the
// one that reaches the cluster.
func (r RemoteDelivery) next(command string) string {
	if r.Act != "" {
		return r.Act
	}
	if r.Context == "" {
		return command + " (in cluster " + cmp.Or(r.Cluster.Name, r.Cluster.ID) + ")"
	}
	return "kubectl config use-context " + r.Context + " && " + command
}

// approveCommand is the command that answers operation namespace/name.
func approveCommand(namespace, name string) string {
	return "pacto delivery approve " + name + " -n " + namespace + " --decision approve"
}

// remotes are the other clusters the request reads delivery from, and the
// dashboard's own cluster; none when the host configures no remote.
func (s *Server) remotes(ctx context.Context) (fleet.Cluster, []RemoteDelivery) {
	if s.opts.DeliveryRemotes == nil {
		return fleet.Cluster{}, nil
	}
	return s.opts.DeliveryRemotes(requestFrom(ctx))
}

// deliveryAt is the caller's delivery API in cluster: the dashboard's own for
// "", else a remote the caller may see, which only reads. A cluster the
// caller may not see answers as one that does not exist.
func (s *Server) deliveryAt(ctx context.Context, cluster string) (DeliveryAPI, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil || cluster == "" {
		return api, err
	}
	home, remotes := s.remotes(ctx)
	if cluster == home.ID {
		return api, nil
	}
	for _, r := range remotes {
		switch {
		case r.Cluster.ID != cluster || r.Hidden:
		case r.Err != nil:
			return nil, Refuse(http.StatusServiceUnavailable, refusal.ClusterUnreachable, "cluster "+cmp.Or(r.Cluster.Name, r.Cluster.ID)+" could not be read: "+r.Err.Error())
		default:
			return readOnly{r.API}, nil
		}
	}
	return nil, Refuse(http.StatusNotFound, refusal.ClusterUnknown, "no cluster "+cluster+" is read here")
}

// refuseRemote refuses a write in a cluster other than the dashboard's own,
// with command (the pacto delivery command of the write) run there; nil for
// the dashboard's own ("" or its id, as listings name it).
func (s *Server) refuseRemote(ctx context.Context, cluster, command string) error {
	if cluster == "" {
		return nil
	}
	home, remotes := s.remotes(ctx)
	if cluster == home.ID {
		return nil
	}
	r := RemoteDelivery{Cluster: fleet.Cluster{ID: cluster}}
	for _, rd := range remotes {
		if rd.Cluster.ID == cluster && !rd.Hidden {
			r = rd
		}
	}
	return Refuse(http.StatusConflict, refusal.RemoteClusterReadOnly, "this dashboard only reads cluster "+cmp.Or(r.Cluster.Name, r.Cluster.ID)+
		": act there with "+r.next(command))
}

// namedCluster are the listing rows of the dashboard's own cluster and of
// remote cluster, so a one-Stage answer says which cluster it read; none for
// the dashboard's own ("").
func (s *Server) namedCluster(ctx context.Context, cluster string) []delivery.ClusterListing {
	home, remotes := s.remotes(ctx)
	asOf := s.now().UTC().Format(time.RFC3339)
	for _, r := range remotes {
		if r.Cluster.ID == cluster && cluster != "" {
			return []delivery.ClusterListing{{ID: home.ID, Name: home.Name, Completeness: "complete", AsOf: asOf}, clusterRow(r, asOf)}
		}
	}
	return nil
}

// clusterRow is r's listing row, read completely at asOf unless r says when
// its objects were recorded.
func clusterRow(r RemoteDelivery, asOf string) delivery.ClusterListing {
	cl := delivery.ClusterListing{ID: r.Cluster.ID, Name: r.Cluster.Name, Completeness: "complete", AsOf: asOf}
	if r.AsOf != nil {
		cl.AsOf = r.AsOf.UTC().Format(time.RFC3339)
	}
	return cl
}

// readOnly is a remote cluster's API: it offers no action, since this
// dashboard acts only in its own cluster.
type readOnly struct{ DeliveryAPI }

func (readOnly) Can(context.Context, string, string, string) (bool, error) { return false, nil }

// fanned is the dashboard's own API plus the remotes a listing read: what
// needs a Stage reads it in the Stage's own cluster.
type fanned struct {
	DeliveryAPI
	by   map[string]DeliveryAPI
	next map[string]func(command string) string
}

// at is the API of cluster; the dashboard's own for "".
func (f fanned) at(cluster string) DeliveryAPI {
	if a := f.by[cluster]; a != nil {
		return a
	}
	return f.DeliveryAPI
}

func (f fanned) Describe(ctx context.Context, st *delivery.StageObject, digest string) delivery.Revision {
	return f.at(st.Metadata.Cluster).Describe(ctx, st, digest)
}

func (f fanned) History(ctx context.Context, namespace, stage string, listed *delivery.StageObject) (*delivery.History, error) {
	api := f.DeliveryAPI
	if listed != nil {
		api = f.at(listed.Metadata.Cluster)
	}
	return api.History(ctx, namespace, stage, listed)
}

// access answers, per cluster, the caller's access to the workload of each
// of stages there, one review per workload.
func (f fanned) access(stages []delivery.StageObject) func(cluster string) delivery.StageAccess {
	byCluster := map[string][]delivery.StageObject{}
	for _, st := range stages {
		byCluster[st.Metadata.Cluster] = append(byCluster[st.Metadata.Cluster], st)
	}
	memo := map[string]delivery.StageAccess{}
	for c, sts := range byCluster {
		memo[c] = delivery.AccessMemo(sts, f.at(c).WorkloadAccess)
	}
	return func(cluster string) delivery.StageAccess {
		if a := memo[cluster]; a != nil {
			return a
		}
		return delivery.AccessMemo(nil, f.at(cluster).WorkloadAccess)
	}
}

// readOnlyItems marks each item of a remote cluster read-only, with the
// command that acts there.
func (f fanned) readOnlyItems(items []InboxItem) {
	for i, it := range items {
		if it.Cluster != "" {
			items[i].ReadOnly, items[i].Next = true, f.next[it.Cluster](approveCommand(it.Namespace, it.Name))
		}
	}
}

// listsAll is lists plus the Stages and, with ops, Operations of every remote
// the caller may see, each stamped with its cluster. With remotes the
// listing says how completely each cluster was read: a remote that could not
// be read is partial and shows nothing, a hidden one is only counted, and
// the whole listing is partial when any cluster is.
func (s *Server) listsAll(ctx context.Context, api DeliveryAPI, withOps bool) ([]delivery.StageObject, []delivery.OperationObject, Listing, fanned, error) {
	m, _ := ctx.Value(listsMemoKey{}).(*listsMemo)
	if m == nil {
		return s.listsAll0(ctx, api, withOps)
	}
	a := m.of(withOps, func() listsAnswer {
		st, ops, l, f, err := s.listsAll0(ctx, api, withOps)
		return listsAnswer{st, ops, l, f, err}
	})
	// clipped: a reader that appends gets its own array, never one the next reader of the request shares
	return slices.Clip(a.stages), slices.Clip(a.ops), a.l, a.f, a.err
}

// listsMemoKey marks a context whose delivery lists are read once (withListsMemo): the facts of one request read the Stages
// and Operations of every service's step, environments and decisions from one listing, never one listing per service (R17,
// TestScaleRoutesKeepTheEngine: a To do over 1000 services listed every Stage and Operation once per service, 4.4 GiB).
type listsMemoKey struct{}

type listsAnswer struct {
	stages []delivery.StageObject
	ops    []delivery.OperationObject
	l      Listing
	f      fanned
	err    error
}

// listsMemo is one request's listings, one per withOps.
type listsMemo struct {
	mu sync.Mutex
	by map[bool]func() listsAnswer
}

func (m *listsMemo) of(withOps bool, read func() listsAnswer) listsAnswer {
	m.mu.Lock()
	f := m.by[withOps]
	if f == nil {
		f = sync.OnceValue(read)
		m.by[withOps] = f
	}
	m.mu.Unlock()
	return f()
}

// withListsMemo is ctx whose delivery lists are read once, by every reader that asks them.
func withListsMemo(ctx context.Context) context.Context {
	if _, ok := ctx.Value(listsMemoKey{}).(*listsMemo); ok {
		return ctx
	}
	return context.WithValue(ctx, listsMemoKey{}, &listsMemo{by: map[bool]func() listsAnswer{}})
}

func (s *Server) listsAll0(ctx context.Context, api DeliveryAPI, withOps bool) ([]delivery.StageObject, []delivery.OperationObject, Listing, fanned, error) {
	f := fanned{DeliveryAPI: api, by: map[string]DeliveryAPI{}, next: map[string]func(string) string{}}
	stages, ops, l, err := s.lists(ctx, api, withOps)
	home, remotes := s.remotes(ctx)
	if err != nil || len(remotes) == 0 {
		return stages, ops, l, f, err
	}
	l.Clusters = []delivery.ClusterListing{{ID: home.ID, Name: home.Name, Completeness: l.Completeness, AsOf: l.AsOf, Unreadable: l.Unreadable}}
	l.whole, l.seen = map[string]bool{}, map[string]remoteSeen{}
	read := make([]remoteRead, len(remotes))
	var g errgroup.Group
	g.SetLimit(delivery.DescribeParallel)
	for i, r := range remotes {
		if !r.Hidden && r.Err == nil {
			g.Go(func() error { read[i] = readRemote(ctx, r, s.opts.DeliveryNamespace, withOps); return nil })
		}
	}
	_ = g.Wait()
	for i, r := range remotes {
		if r.Hidden {
			l.HiddenClusters++
			continue
		}
		cl := clusterRow(r, l.AsOf)
		switch got := read[i]; {
		case r.Err != nil:
			cl.Completeness, cl.Why = "partial", refusal.Cause(ctx, r.Err)
		case got.err != nil:
			cl.Completeness, cl.Why = "partial", refusal.Cause(ctx, got.err)
		default:
			stages, ops = append(stages, got.stages...), append(ops, got.ops...)
			f.by[r.Cluster.ID], f.next[r.Cluster.ID] = readOnly{r.API}, r.next
			if cl.Hidden, cl.Unreadable = got.hidden, got.unreadable; cl.Hidden > 0 || len(cl.Unreadable) > 0 {
				cl.Completeness = "partial"
			}
			l.whole[r.Cluster.ID] = cl.Hidden == 0
			l.seen[r.Cluster.ID] = remoteSeen{renew: got.renew, duration: got.duration, asOf: r.AsOf, denied: got.heartbeatDenied}
		}
		l.Clusters = append(l.Clusters, cl)
	}
	for _, cl := range l.Clusters {
		if cl.Completeness != "complete" || l.HiddenClusters > 0 {
			l.Completeness = "partial"
		}
	}
	return stages, ops, l, f, nil
}

// remoteRead is what one remote listed, stamped with its cluster.
type remoteRead struct {
	stages     []delivery.StageObject
	ops        []delivery.OperationObject
	hidden     int
	unreadable []string
	// renew and duration are the remote's promoter heartbeat; nil when it
	// reads none.
	renew    *time.Time
	duration *int32
	// heartbeatDenied: the person may not read the remote's heartbeat.
	heartbeatDenied bool
	err             error
}

// readRemote lists r's Stages and, with ops, Operations in namespace ns (""
// every namespace the caller may list there). What the host returns may be
// shared, so the stamped objects are copies.
func readRemote(ctx context.Context, r RemoteDelivery, ns string, withOps bool) remoteRead {
	sts, err := r.API.Stages(ctx, ns)
	if err != nil {
		return remoteRead{err: err}
	}
	oss, err := operations(ctx, r.API, ns, withOps)
	if err != nil {
		return remoteRead{err: err}
	}
	out := remoteRead{stages: make([]delivery.StageObject, len(sts)), ops: make([]delivery.OperationObject, len(oss))}
	for i, st := range sts {
		st.Metadata.Cluster = r.Cluster.ID
		out.stages[i] = st
	}
	for i, o := range oss {
		o.Metadata.Cluster = r.Cluster.ID
		out.ops[i] = o
	}
	if h, ok := r.API.(namespacesHidden); ok {
		out.hidden = h.HiddenNamespaces()
	}
	if u, ok := r.API.(partlyUnreadable); ok {
		out.unreadable = u.Unreadable()
	}
	// A heartbeat the remote does not read leaves its promoter unheard of;
	// one the person may not read is a status they cannot see.
	renew, duration, err := r.API.Heartbeat(ctx)
	switch {
	case err == nil:
		out.renew, out.duration = renew, duration
	case forbidden(err):
		out.heartbeatDenied = true
	}
	return out
}
