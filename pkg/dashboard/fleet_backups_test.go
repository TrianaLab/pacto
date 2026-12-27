package dashboard

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFleetBackupsRoute: the route answers orders' db with its policy and
// the runs the caller's day-2 facts read in shop, and an unknown
// configuration is 404.
func TestFleetBackupsRoute(t *testing.T) {
	q, api := backupsFixture(t)
	path := backupsPath
	var v fleet.BackupsView
	getJSON(t, startDeliveryAPI(t, api, Options{Fleet: fleetOf(q)})+path, http.StatusOK, &v)
	if v.Policy == nil || v.Policy.Offering != "backup" || len(v.Runs) != 2 || v.Runs[0].Status != fleet.BackupFailed || v.Range == nil || v.Unread != "" {
		t.Fatalf("backups = %+v", v)
	}
	// cold test 7, blocker 1: a restore asked for and not done is listed from its operation record; an unread list
	// leaves the runs as they are
	held := delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: v.Namespace, Name: "shop-restore-1"}}
	held.Spec.Type, held.Status.Phase = delivery.TypeRestore, delivery.PhaseHeld
	held.Status.Plan = &delivery.Plan{Floor: delivery.Floor{Human: true, Owners: []string{"payments"}}} // R15-fields: who is asked is served as a field
	// cold test 10 C9: Back up now names the policy attached to the box, and its record is listed on the box too
	now := delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: v.Namespace, Name: "shop-backup-1"}}
	now.Spec.Type, now.Status.Phase, now.Spec.Params.Restore = delivery.TypeBackup, delivery.PhaseHeld, &delivery.RestoreParams{Configuration: v.Policy.Configuration}
	api.ops = []delivery.OperationObject{held, now}
	getJSON(t, startDeliveryAPI(t, api, Options{Fleet: fleetOf(q)})+path, http.StatusOK, &v)
	if len(v.Pending) != 2 || v.Pending[0].Name != "shop-restore-1" || v.Pending[0].Type != "restore" || v.Pending[1].Type != "backup" ||
		!slices.Equal(v.Pending[0].Owners, []string{"payments"}) || v.Pending[1].Owners != nil {
		t.Fatalf("pending = %+v", v.Pending)
	}
	api.opsErr = errors.New("down")
	v = fleet.BackupsView{}
	if getJSON(t, startDeliveryAPI(t, api, Options{Fleet: fleetOf(q)})+path, http.StatusOK, &v); len(v.Pending) != 0 || len(v.Runs) != 2 {
		t.Fatalf("unread operations = %+v", v)
	}
	api.ops, api.opsErr = nil, nil
	expectStatus(t, startDeliveryAPI(t, api, Options{Fleet: fleetOf(q)})+"/api/fleet/backups?service=orders&configuration=nope", http.StatusNotFound)
}

// TestFleetBackupsRouteUnread: a dashboard that reads no backups, a namespace
// out of scope or no delivery client says why in unread.
func TestFleetBackupsRouteUnread(t *testing.T) {
	q, api := backupsFixture(t)
	path := backupsPath
	for name, tc := range map[string]struct {
		api DeliveryAPI
		o   Options
	}{
		"reads no backups": {&fakeDelivery{}, Options{Fleet: fleetOf(q)}},
		"out of scope":     {api, Options{Fleet: fleetOf(q), DeliveryNamespace: "other"}},
		"no client":        {nil, Options{Fleet: fleetOf(q)}},
	} {
		var got fleet.BackupsView
		if getJSON(t, startDeliveryAPI(t, tc.api, tc.o)+path, http.StatusOK, &got); got.Unread == "" || len(got.Runs) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

const backupsPath = "/api/fleet/backups?service=orders&configuration=db"

// backupsFixture is the canonical fleet with orders' db and a delivery client
// whose day-2 facts read one failed and one succeeded backup in shop.
func backupsFixture(t *testing.T) (*fleet.Query, *signingDelivery) {
	t.Helper()
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalBackups(t, "")))
	return q, &signingDelivery{fakeDelivery: &fakeDelivery{}, facts: delivery.Day2Facts{Runs: []delivery.Backup{
		{Name: "orders-db-1", Kind: "Backup.postgresql.cnpg.io", Taken: "2026-12-14T02:00:00Z", Failed: "WAL archive unreachable"},
		{Name: "orders-db-0", Kind: "Backup.postgresql.cnpg.io", Taken: "2026-12-13T02:00:00Z"}}}}
}

// TestStageNamespaceReadsTheStageThatDeliversTheBox: a box a Stage delivers
// reads its namespace from that Stage (R5-17), and every read that cannot
// answer (no environment, no delivery, a failed list, no matching Stage)
// reads as no namespace.
func TestStageNamespaceReadsTheStageThatDeliversTheBox(t *testing.T) {
	ctx := context.Background()
	f := &fakeDelivery{stages: []delivery.StageObject{stage("dev", "orders-dev", "other", delivery.StageStatus{}), stage("prod", "orders", "orders", delivery.StageStatus{})}}
	srv := func(installed bool) *Server {
		return NewServer(Options{DeliveryInstalled: func(context.Context) (bool, error) { return installed, nil },
			Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	}
	if got := srv(true).stageNamespace(ctx, "shop/orders", "prod"); got != "prod" {
		t.Fatalf("delivered box: %q", got)
	}
	for name, got := range map[string]string{
		"no environment":    srv(true).stageNamespace(ctx, "orders", ""),
		"no delivery":       srv(false).stageNamespace(ctx, "orders", "prod"),
		"no Stage delivers": srv(true).stageNamespace(ctx, "orders", "dev"),
	} {
		if got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	f.listErr = errors.New("down")
	if got := srv(true).stageNamespace(ctx, "orders", "prod"); got != "" {
		t.Fatalf("failed list: %q", got)
	}
}

// TestStageEnvironmentsOfAService (R14-04): the environments a service has a Stage in, sorted, each once; [""] (the one
// it runs in) when no Stage is read for it.
func TestStageEnvironmentsOfAService(t *testing.T) {
	ctx := context.Background()
	f := &fakeDelivery{stages: []delivery.StageObject{stage("prod", "orders", "orders", delivery.StageStatus{}), stage("dev", "orders-dev", "orders", delivery.StageStatus{}),
		stage("prod", "orders-eu", "orders", delivery.StageStatus{}), stage("test", "other", "other", delivery.StageStatus{})}}
	s := NewServer(Options{DeliveryInstalled: func(context.Context) (bool, error) { return true, nil }, Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	if got := s.stageEnvironments(ctx, "orders"); !slices.Equal(got, []string{"dev", "prod"}) {
		t.Errorf("orders: %v", got)
	}
	if got := s.stageEnvironments(ctx, "nobody"); !slices.Equal(got, []string{""}) {
		t.Errorf("a service with no Stage: %v", got)
	}
}
