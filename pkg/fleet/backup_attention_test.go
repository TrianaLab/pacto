package fleet_test

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestNoBackupIsOneRule: a database that keeps no backup raises NoBackup on
// its service's Fix list, naming where it runs, and its Backups answer says
// noBackup from the same rule; a backup policy, or a bucket it records its
// changes in, keeps it off both, and a box whose offering keeps no backups
// (queue) or whose schema Pacto cannot read (lost) never raises it.
func TestNoBackupIsOneRule(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		configs string
		want    bool
	}{
		"no backup":   {"  - {name: db, required: true, ref: \"$PG\", values: {class: medium}}\n  - {name: queue, required: false, ref: \"$QU\"}\n  - {name: lost, required: false, ref: \"oci://registry.acme.io/gone@sha256:" + "6666666666666666666666666666666666666666666666666666666666666666" + "\"}\n", true},
		"a policy":    {testutil.CanonicalBackupsConfigs, false},
		"a bucket":    {"  - {name: db, required: true, ref: \"$PG\", values: {class: medium, backupBucket: archive, owner: db}}\n  - {name: archive, required: false, ref: \"$BU\"}\n", false},
		"other value": {"  - {name: db, required: true, ref: \"$PG\", values: {class: medium, peer: queue}}\n  - {name: queue, required: false, ref: \"$QU\"}\n", true},
	} {
		q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalBackupsBucket(t, tc.configs)))
		v, err := q.Backups(ctx, fleet.BackupsQuery{Service: "orders", Configuration: "db"}, nil, backupsNow)
		if err != nil || v.NoBackup != tc.want {
			t.Errorf("%s: backups noBackup = %v, %v; want %v", name, v.NoBackup, err, tc.want)
		}
		var raised []fleet.AttentionItem
		l, err := q.Attention(fleet.AttentionFilter{Category: "provisioning", Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range l.Items {
			if it.Code == string(refusal.NoBackup) {
				raised = append(raised, it)
			}
		}
		if got := len(raised) == 1; got != tc.want {
			t.Fatalf("%s: NoBackup items = %+v, want %v", name, raised, tc.want)
		}
		if tc.want && (raised[0].Label != "orders: db keeps no backup where it runs" || raised[0].Severity != "warning" || raised[0].Field != "db.backup" || raised[0].NextAction == nil || raised[0].NextAction.Verb != "edit-contract") {
			t.Fatalf("%s: item = %+v", name, raised[0])
		}
	}
}
