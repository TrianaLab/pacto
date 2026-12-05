package dashboard

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// quotaDelivery is fakeDelivery that reads one namespace's pod quota and is
// refused another's.
type quotaDelivery struct{ *fakeDelivery }

func (quotaDelivery) Quota(_ context.Context, ns string, w delivery.WorkloadRef) (*delivery.NamespaceQuota, error) {
	if ns == "denied" {
		return nil, errors.New("forbidden")
	}
	return &delivery.NamespaceQuota{Name: ns + "/" + w.Name, Namespace: ns, Pods: 40, Used: 30}, nil
}

func (quotaDelivery) Backups(_ context.Context, ns string) ([]delivery.Backup, error) {
	if ns == "denied" {
		return nil, errors.New("forbidden")
	}
	return []delivery.Backup{{Name: ns + "-daily", Kind: "Backup.velero.io"}}, nil
}

// TestQuotasFillThisClusterRows: each row of this cluster carries its
// namespace's quota or why it could not be read; another cluster's row and a
// host that reads no quota carry none.
func TestQuotasFillThisClusterRows(t *testing.T) {
	st := func(ns, cluster string) delivery.StageObject {
		var s delivery.StageObject
		s.Metadata.Namespace, s.Metadata.Cluster, s.Spec.Service.Name = ns, cluster, "billing"
		return s
	}
	shown := []delivery.StageObject{st("prod", ""), st("denied", ""), st("prod", "eu")}
	rows := make([]EnvironmentRow, len(shown))
	quotas(t.Context(), quotaDelivery{}, shown, rows)
	if q := rows[0].Quota; q == nil || q.Name != "prod/billing" || q.Room() != 10 {
		t.Errorf("this cluster's row: %+v", q)
	}
	if len(rows[0].Backups) != 1 || rows[0].Backups[0].Name != "prod-daily" {
		t.Errorf("this cluster's backups: %+v", rows[0].Backups)
	}
	if rows[1].Quota != nil || rows[1].QuotaUnread != "forbidden" || rows[1].BackupsUnread != "forbidden" {
		t.Errorf("a refused read says why: %+v", rows[1])
	}
	if rows[2].Quota != nil || rows[2].QuotaUnread != "" {
		t.Errorf("another cluster's row: %+v", rows[2])
	}
	plain := make([]EnvironmentRow, 1)
	quotas(t.Context(), &fakeDelivery{}, shown[:1], plain)
	if plain[0].Quota != nil {
		t.Error("a host that reads no quota shows none")
	}
}
