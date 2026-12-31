package fleet

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/finding"
)

// TestWorkloadReadsSecretConformance pins the wired value of a keys output:
// yes when a workload of the consumer references the Secret the signed report
// names, no when its workloads were read and none does (raising the
// provisioning attention), unknown when they could not be read in full, and
// nothing when no signed report names a Secret.
func TestWorkloadReadsSecretConformance(t *testing.T) {
	ordersKey := NewServiceKeyDomain(acme, "orders")
	withSecret := func(r *RawProvisioning) { r.ConnectionSecret = "orders-db-production" }
	cases := []struct {
		name    string
		reading *secretReading
		capped  bool
		mod     func(*RawProvisioning)
		want    string
	}{
		{name: "references it", reading: &secretReading{secrets: map[string]bool{"orders-db-production": true}, read: true}, mod: withSecret, want: wiredYes},
		{name: "read and none does", reading: &secretReading{secrets: map[string]bool{"other": true}, read: true}, mod: withSecret, want: wiredNo},
		{name: "refs capped", reading: &secretReading{secrets: map[string]bool{}, read: true}, capped: true, mod: withSecret, want: wiredUnknown},
		{name: "workloads unread", mod: withSecret, want: wiredUnknown},
		{name: "no Secret named", reading: &secretReading{read: true}, want: ""},
		{name: "unsigned report states nothing", reading: &secretReading{read: true}, mod: func(r *RawProvisioning) {
			withSecret(r)
			r.Verified, r.AcceptedAt = false, nil
		}, want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mods := []func(*RawProvisioning){}
			if c.mod != nil {
				mods = append(mods, c.mod)
			}
			snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(mods...)})
			snap.secretReaders, snap.secretRefsCapped = map[ServiceKey]*secretReading{}, c.capped
			if c.reading != nil {
				snap.secretReaders[ordersKey] = c.reading
			}
			q := NewQuery(snap)
			u, _ := use(t, q, "orders", "postgresql", RelationshipConfigRef)
			st := u.Provisioning[0]
			if st.Wired != c.want {
				t.Fatalf("wired = %q, want %q (%+v)", st.Wired, c.want, st)
			}
			// the Secret a request's result names is the signed report's, never an unsigned one's
			if want := map[bool]string{true: "orders-db-production"}[c.want != ""]; st.Secret != want {
				t.Errorf("secret = %q, want %q", st.Secret, want)
			}
			if c.want != "" && !strings.Contains(st.Text(), "wired: "+c.want) {
				t.Errorf("text = %q", st.Text())
			}
			items := provisioningItems(t, q)
			if c.want != wiredNo {
				if len(items) != 0 {
					t.Errorf("items = %+v", items)
				}
				return
			}
			if len(items) != 1 || items[0].Code != codeProvisioningNonconformant ||
				items[0].Label != "orders: postgresql in production is Ready, and no workload of orders references its connection Secret" {
				t.Errorf("items = %+v", items)
			}
			catalogWords(t, items[0])
		})
	}
}

// catalogWords fails t unless it reads in the finding catalog's sentence
// and fix, which the CLI, MCP and dashboard all read, with a contract edit
// as its action.
func catalogWords(t *testing.T, it AttentionItem) {
	t.Helper()
	if w, _ := finding.CaseWords(codeProvisioningNonconformant, it.Summary, "orders"); it.Reason != w.Say || it.NextStep != w.Fix ||
		w.Say == "" || it.NextAction == nil || it.NextAction.Verb != "edit-contract" {
		t.Errorf("words = %q / %q, action %+v", it.Reason, it.NextStep, it.NextAction)
	}
}

// TestUnwiredNeverHidesAnExpiry: a resource that expires soon and whose
// Secret no workload reads raises PROVISIONING_EXPIRING, the more urgent
// item, in place of the unwired one.
func TestUnwiredNeverHidesAnExpiry(t *testing.T) {
	ordersKey := NewServiceKeyDomain(acme, "orders")
	snap := provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) {
		r.ConnectionSecret = "orders-db-production"
		at := fixedNow().Add(5 * 24 * time.Hour)
		r.ExpiresAt = &at
	})})
	snap.secretReaders = map[ServiceKey]*secretReading{ordersKey: {secrets: map[string]bool{}, read: true}}
	items := provisioningItems(t, NewQuery(snap))
	if len(items) != 1 || items[0].Code != codeProvisioningExpiring {
		t.Errorf("items = %+v", items)
	}
}

// TestIndexSecretReaders reads the Secret refs of each service's workloads,
// marks a service read only where a reader reported refs on its cluster and
// notes a capped reader.
func TestIndexSecretReaders(t *testing.T) {
	ref := ordersRef("uid-a", "orders")
	snap := buildManaged(t, managedK8s("k8s-a", mClusterA(), "shop", "orders"), managedK8s("k8s-b", mClusterB(), "shop", "billing"),
		managedSource("det", nil, []RawSecretRef{ref, {Cluster: "uid-a", Namespace: "shop", Kind: "Deployment", Name: "nobody", Secret: "x"}}))
	if got := snap.wired(NewServiceKey("orders"), "orders-db-conn"); got != wiredYes {
		t.Errorf("orders = %q", got)
	}
	if got := snap.wired(NewServiceKey("orders"), "other"); got != wiredNo {
		t.Errorf("orders other = %q", got)
	}
	// billing runs on a cluster no reader reported refs for.
	if got := snap.wired(NewServiceKey("billing"), "orders-db-conn"); got != wiredUnknown {
		t.Errorf("billing = %q", got)
	}
	capped := buildManaged(t, managedK8s("k8s-a", mClusterA(), "shop", "orders"),
		NewMemorySource("det", SourceKindDetection, &Collection{SecretRefs: []RawSecretRef{ref},
			Limitations: []Limitation{{Code: LimitationSecretRefsCapped, Message: "capped"}}}))
	if !capped.secretRefsCapped || capped.wired(NewServiceKey("orders"), "other") != wiredUnknown {
		t.Errorf("capped = %v %q", capped.secretRefsCapped, capped.wired(NewServiceKey("orders"), "other"))
	}
}
