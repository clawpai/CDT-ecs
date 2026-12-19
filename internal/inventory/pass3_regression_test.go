package inventory

import (
	"context"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestSyncGroupReleaseFailedSpotDoesNotRebuildHoldDNSOrCreateHandoff(t *testing.T) {
	for _, status := range []string{"ReleaseFailed", "Releasing"} {
		t.Run(status, func(t *testing.T) {
			st, group := newInventoryStore(t)
			defer st.Close()

			if err := st.UpsertAccount(app.Account{
				AccessKeyID:     "ak",
				AccessKeySecret: "sk",
				RegionID:        "cn-test",
				GroupKey:        group.GroupKey,
				InstanceID:      "i-spot-gone",
				InstanceStatus:  "Running",
				PublicIP:        "198.51.100.30",
				PublicIPMode:    "eip",
				EIPAllocationID: "eip-spot-gone",
				EIPAddress:      "198.51.100.30",
				EIPManaged:      true,
			}); err != nil {
				t.Fatal(err)
			}
			accs, err := st.LoadAccounts(false)
			if err != nil || len(accs) != 1 {
				t.Fatalf("LoadAccounts: %+v err=%v", accs, err)
			}
			accID := accs[0].ID

			if _, err := st.SaveSpotTemplate(app.SpotTemplate{
				AccountID:    accID,
				GroupKey:     group.GroupKey,
				InstanceID:   "i-spot-gone",
				Enabled:      true,
				RegionID:     "cn-test",
				InstanceType: "ecs.t6-c1m1.large",
			}); err != nil {
				t.Fatal(err)
			}

			dnsRec, err := st.SaveDNSRecord(app.DNSRecord{
				Record:     "rel-spot.example.com",
				TargetKind: "account",
				TargetID:   accID,
			})
			if err != nil {
				t.Fatal(err)
			}

			if _, err := st.SaveKeepalive(app.KeepaliveRule{AccountID: accID, Enabled: true}); err != nil {
				t.Fatal(err)
			}

			rg, err := st.SaveRotationGroup(app.RotationGroup{
				Name:    "rot-rel-spot",
				Mode:    "failover",
				Enabled: false,
				Members: []app.RotationMember{{AccountID: accID, Priority: 1}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB.Exec(`UPDATE rotation_groups SET active_account_id=? WHERE id=?`, accID, rg.ID); err != nil {
				t.Fatal(err)
			}

			// Mark account as ReleaseFailed / Releasing with no blocking delete_instance job.
			if _, err := st.DB.Exec(`UPDATE accounts SET instance_status=? WHERE id=?`, status, accID); err != nil {
				t.Fatal(err)
			}

			now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
			res, err := SyncGroup(context.Background(), st, group, &fakeClient{}, now, nil)
			if err != nil || res.Purged != 1 {
				t.Fatalf("SyncGroup(%s) = %+v, err=%v; want Purged=1", status, res, err)
			}

			// Must NOT enqueue rebuild_spot.
			var rebuildJobs int
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM jobs WHERE kind='rebuild_spot'`).Scan(&rebuildJobs); err != nil {
				t.Fatal(err)
			}
			if rebuildJobs != 0 {
				t.Fatalf("SyncGroup(%s) unexpectedly enqueued %d rebuild_spot job(s)", status, rebuildJobs)
			}

			// DNS must be unbound, NOT held.
			var targetKind, lastStatus string
			var targetID int64
			if err := st.DB.QueryRow(`SELECT target_kind, target_id, last_status FROM dns_records WHERE id=?`, dnsRec.ID).Scan(&targetKind, &targetID, &lastStatus); err != nil {
				t.Fatal(err)
			}
			if targetKind != "" || targetID != 0 || lastStatus != "unbound" {
				t.Fatalf("SyncGroup(%s) held DNS: kind=%q id=%d status=%q", status, targetKind, targetID, lastStatus)
			}

			// No handoff_members created.
			var handoffCount int
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM handoff_members WHERE account_id=?`, accID).Scan(&handoffCount); err != nil {
				t.Fatal(err)
			}
			if handoffCount != 0 {
				t.Fatalf("SyncGroup(%s) created %d handoff_members row(s)", status, handoffCount)
			}

			// Keepalive must be cleaned up.
			var kaCount int
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM keepalives WHERE account_id=?`, accID).Scan(&kaCount); err != nil {
				t.Fatal(err)
			}
			if kaCount != 0 {
				t.Fatalf("SyncGroup(%s) left %d keepalive row(s)", status, kaCount)
			}
		})
	}

	// Control check: Running Spot instance missing from cloud still triggers rebuild_spot, holds DNS, and creates handoff.
	t.Run("RunningSpotStillTriggersRebuild", func(t *testing.T) {
		st, group := newInventoryStore(t)
		defer st.Close()

		if err := st.UpsertAccount(app.Account{
			AccessKeyID:     "ak",
			AccessKeySecret: "sk",
			RegionID:        "cn-test",
			GroupKey:        group.GroupKey,
			InstanceID:      "i-spot-reclaimed",
			InstanceStatus:  "Running",
			PublicIP:        "198.51.100.31",
		}); err != nil {
			t.Fatal(err)
		}
		accs, _ := st.LoadAccounts(false)
		accID := accs[0].ID

		if _, err := st.SaveSpotTemplate(app.SpotTemplate{
			AccountID:    accID,
			GroupKey:     group.GroupKey,
			InstanceID:   "i-spot-reclaimed",
			Enabled:      true,
			RegionID:     "cn-test",
			InstanceType: "ecs.t6-c1m1.large",
		}); err != nil {
			t.Fatal(err)
		}
		dnsRec, err := st.SaveDNSRecord(app.DNSRecord{
			Record:     "reclaimed-spot.example.com",
			TargetKind: "account",
			TargetID:   accID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "rot-reclaimed-spot",
			Mode:    "failover",
			Enabled: false,
			Members: []app.RotationMember{{AccountID: accID, Priority: 1}},
		}); err != nil {
			t.Fatal(err)
		}

		now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
		res, err := SyncGroup(context.Background(), st, group, &fakeClient{}, now, nil)
		if err != nil || res.Purged != 1 {
			t.Fatalf("SyncGroup(Running) = %+v, err=%v", res, err)
		}

		var rebuildJobs int
		if err := st.DB.QueryRow(`SELECT COUNT(*) FROM jobs WHERE kind='rebuild_spot'`).Scan(&rebuildJobs); err != nil {
			t.Fatal(err)
		}
		if rebuildJobs != 1 {
			t.Fatalf("expected 1 rebuild_spot job for Running spot, got %d", rebuildJobs)
		}

		var lastStatus string
		if err := st.DB.QueryRow(`SELECT last_status FROM dns_records WHERE id=?`, dnsRec.ID).Scan(&lastStatus); err != nil {
			t.Fatal(err)
		}
		if lastStatus != "held" {
			t.Fatalf("expected DNS held for Running spot, got %q", lastStatus)
		}

		var handoffCount int
		if err := st.DB.QueryRow(`SELECT COUNT(*) FROM handoff_members WHERE account_id=?`, accID).Scan(&handoffCount); err != nil {
			t.Fatal(err)
		}
		if handoffCount != 1 {
			t.Fatalf("expected 1 handoff_members row for Running spot, got %d", handoffCount)
		}
	})
}
