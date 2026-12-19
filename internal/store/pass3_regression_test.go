package store

import (
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestPurgeCloudMissingExplicitlyReleasingSpotDoesNotHoldResourcesOrCreateHandoff(t *testing.T) {
	for _, status := range []string{"ReleaseFailed", "Releasing"} {
		t.Run(status, func(t *testing.T) {
			s, err := Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()

			if err := s.UpsertAccount(app.Account{
				AccessKeyID:     "ak",
				AccessKeySecret: "sk",
				RegionID:        "cn-hongkong",
				GroupKey:        "g-spot",
				InstanceID:      "i-spot-rel",
				InstanceStatus:  "Running",
				PublicIP:        "198.51.100.10",
				PublicIPMode:    "eip",
				EIPAllocationID: "eip-spot-rel",
				EIPAddress:      "198.51.100.10",
				EIPManaged:      true,
			}); err != nil {
				t.Fatal(err)
			}
			accs, err := s.LoadAccounts(false)
			if err != nil || len(accs) != 1 {
				t.Fatalf("LoadAccounts: %+v err=%v", accs, err)
			}
			accID := accs[0].ID

			if _, err := s.SaveSpotTemplate(app.SpotTemplate{
				AccountID:    accID,
				GroupKey:     "g-spot",
				InstanceID:   "i-spot-rel",
				Enabled:      true,
				RegionID:     "cn-hongkong",
				InstanceType: "ecs.t6-c1m1.large",
			}); err != nil {
				t.Fatal(err)
			}

			dnsRec, err := s.SaveDNSRecord(app.DNSRecord{
				Record:     "spot.example.com",
				TargetKind: "account",
				TargetID:   accID,
			})
			if err != nil {
				t.Fatal(err)
			}

			if _, err := s.SaveKeepalive(app.KeepaliveRule{
				AccountID: accID,
				Enabled:   true,
			}); err != nil {
				t.Fatal(err)
			}

			rg, err := s.SaveRotationGroup(app.RotationGroup{
				Name:    "rot-spot",
				Mode:    "failover",
				Enabled: false,
				Members: []app.RotationMember{{AccountID: accID, Priority: 1}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.DB.Exec(`UPDATE rotation_groups SET active_account_id=? WHERE id=?`, accID, rg.ID); err != nil {
				t.Fatal(err)
			}

			// Transition the Spot instance to an explicit release state with no active delete job.
			if _, err := s.DB.Exec(`UPDATE accounts SET instance_status=? WHERE id=?`, status, accID); err != nil {
				t.Fatal(err)
			}

			removed, err := s.PurgeCloudMissing("ak", "cn-hongkong", "i-spot-rel")
			if err != nil || !removed {
				t.Fatalf("PurgeCloudMissing(%s): removed=%v err=%v", status, removed, err)
			}

			// DNS record must be unbound, NOT held for spot rebuild.
			var targetKind, lastStatus string
			var targetID int64
			if err := s.DB.QueryRow(`SELECT target_kind, target_id, last_status FROM dns_records WHERE id=?`, dnsRec.ID).Scan(&targetKind, &targetID, &lastStatus); err != nil {
				t.Fatal(err)
			}
			if targetKind != "" || targetID != 0 || lastStatus != "unbound" {
				t.Fatalf("dns_records held for %s spot instance: kind=%q id=%d status=%q", status, targetKind, targetID, lastStatus)
			}

			// Keepalive must be deleted, NOT preserved.
			var kaCount int
			if err := s.DB.QueryRow(`SELECT COUNT(*) FROM keepalives WHERE account_id=?`, accID).Scan(&kaCount); err != nil {
				t.Fatal(err)
			}
			if kaCount != 0 {
				t.Fatalf("keepalives preserved for %s spot instance: count=%d", status, kaCount)
			}

			// No handoff_members row may be created.
			var handoffCount int
			if err := s.DB.QueryRow(`SELECT COUNT(*) FROM handoff_members WHERE account_id=?`, accID).Scan(&handoffCount); err != nil {
				t.Fatal(err)
			}
			if handoffCount != 0 {
				t.Fatalf("handoff_members created for %s spot instance: count=%d", status, handoffCount)
			}

			// Rotation active_account_id must be cleared.
			var activeID int64
			if err := s.DB.QueryRow(`SELECT active_account_id FROM rotation_groups WHERE id=?`, rg.ID).Scan(&activeID); err != nil {
				t.Fatal(err)
			}
			if activeID != 0 {
				t.Fatalf("rotation_groups.active_account_id not cleared for %s: got %d", status, activeID)
			}

			// Managed EIP setting must NOT be stashed for spot rebuild.
			if got := s.GetSetting("spot_eip_managed_eip-spot-rel", ""); got != "" {
				t.Fatalf("spot_eip_managed unexpectedly set for %s: %q", status, got)
			}
		})
	}

	// Control case: an active Running Spot instance reclaimed by cloud MUST still hold DNS/keepalives/handoff.
	t.Run("RunningControlStillHoldsSpotResources", func(t *testing.T) {
		s, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()

		if err := s.UpsertAccount(app.Account{
			AccessKeyID:     "ak",
			AccessKeySecret: "sk",
			RegionID:        "cn-hongkong",
			GroupKey:        "g-spot",
			InstanceID:      "i-spot-run",
			InstanceStatus:  "Running",
			PublicIP:        "198.51.100.11",
			PublicIPMode:    "eip",
			EIPAllocationID: "eip-spot-run",
			EIPAddress:      "198.51.100.11",
			EIPManaged:      true,
		}); err != nil {
			t.Fatal(err)
		}
		accs, _ := s.LoadAccounts(false)
		accID := accs[0].ID

		if _, err := s.SaveSpotTemplate(app.SpotTemplate{
			AccountID:    accID,
			GroupKey:     "g-spot",
			InstanceID:   "i-spot-run",
			Enabled:      true,
			RegionID:     "cn-hongkong",
			InstanceType: "ecs.t6-c1m1.large",
		}); err != nil {
			t.Fatal(err)
		}
		dnsRec, err := s.SaveDNSRecord(app.DNSRecord{
			Record:     "spot-run.example.com",
			TargetKind: "account",
			TargetID:   accID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveKeepalive(app.KeepaliveRule{AccountID: accID, Enabled: true}); err != nil {
			t.Fatal(err)
		}
		rg, err := s.SaveRotationGroup(app.RotationGroup{
			Name:    "rot-spot-run",
			Mode:    "failover",
			Enabled: false,
			Members: []app.RotationMember{{AccountID: accID, Priority: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB.Exec(`UPDATE rotation_groups SET active_account_id=? WHERE id=?`, accID, rg.ID); err != nil {
			t.Fatal(err)
		}

		removed, err := s.PurgeCloudMissing("ak", "cn-hongkong", "i-spot-run")
		if err != nil || !removed {
			t.Fatalf("PurgeCloudMissing(Running): removed=%v err=%v", removed, err)
		}

		var lastStatus string
		var targetID int64
		if err := s.DB.QueryRow(`SELECT target_id, last_status FROM dns_records WHERE id=?`, dnsRec.ID).Scan(&targetID, &lastStatus); err != nil {
			t.Fatal(err)
		}
		if targetID != accID || lastStatus != "held" {
			t.Fatalf("expected DNS held for reclaimed Running spot, got targetID=%d status=%q", targetID, lastStatus)
		}

		var handoffCount int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM handoff_members WHERE account_id=?`, accID).Scan(&handoffCount); err != nil {
			t.Fatal(err)
		}
		if handoffCount != 1 {
			t.Fatalf("expected 1 handoff_members row for Running spot, got %d", handoffCount)
		}

		var kaCount int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM keepalives WHERE account_id=?`, accID).Scan(&kaCount); err != nil {
			t.Fatal(err)
		}
		if kaCount != 1 {
			t.Fatalf("expected keepalive preserved for Running spot, got %d", kaCount)
		}

		if got := s.GetSetting("spot_eip_managed_eip-spot-run", ""); got != "1" {
			t.Fatalf("expected spot_eip_managed=1 for Running spot, got %q", got)
		}
	})
}
