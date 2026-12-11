package delivery

import "testing"

func TestNamespaceQuotaBounds(t *testing.T) {
	three := 3
	q := NamespaceQuota{Pods: 40, Used: 29, Running: &three}
	if q.Room() != 11 || q.MaxReplicas() != 14 {
		t.Fatalf("room %d max %d, want 11 and 14", q.Room(), q.MaxReplicas())
	}
	if (NamespaceQuota{Pods: 40, Used: 45}).Room() != 0 {
		t.Error("an exceeded quota has no room")
	}
	if (NamespaceQuota{Pods: 5000}).MaxReplicas() != MaxReplicas || (NamespaceQuota{Pods: 40}).MaxReplicas() != 40 {
		t.Error("with no running count the bound is the pod limit, within MaxReplicas")
	}
	l := LeastRoom([]NamespaceQuota{{Name: "a", Pods: 40, Used: 10}, {Name: "b", Pods: 20, Used: 15}})
	if l == nil || l.Name != "b" || LeastRoom(nil) != nil {
		t.Errorf("least room: %+v", l)
	}
}

func TestNewestBackupsFirst(t *testing.T) {
	bs := NewestBackups([]Backup{{Name: "old", Taken: "2026-11-01T06:00:00Z"}, {Name: "none"}, {Name: "new", Taken: "2026-11-03T06:00:00Z"}})
	if bs[0].Name != "new" || bs[1].Name != "old" || bs[2].Name != "none" {
		t.Errorf("order: %+v", bs)
	}
	many := make([]Backup, MaxBackups+5)
	if len(NewestBackups(many)) != MaxBackups {
		t.Error("bounded")
	}
}
