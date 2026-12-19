package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestPurgeMissingAccountExplicitlyReleasingSpotDoesNotRebuildOrHold(t *testing.T) {
	for _, status := range []string{"ReleaseFailed", "Releasing"} {
		t.Run(status, func(t *testing.T) {
			st, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()

			if err := st.UpsertAccount(app.Account{
				AccessKeyID:     "ak",
				AccessKeySecret: "sk",
				RegionID:        "cn-hongkong",
				GroupKey:        "g-spot",
				InstanceID:      "i-worker-spot",
				InstanceStatus:  "Running",
				PublicIP:        "198.51.100.40",
			}); err != nil {
				t.Fatal(err)
			}
			accs, err := st.LoadAccounts(false)
			if err != nil || len(accs) != 1 {
				t.Fatalf("LoadAccounts: %+v err=%v", accs, err)
			}
			acc := accs[0]

			if _, err := st.SaveSpotTemplate(app.SpotTemplate{
				AccountID:    acc.ID,
				GroupKey:     "g-spot",
				InstanceID:   "i-worker-spot",
				Enabled:      true,
				RegionID:     "cn-hongkong",
				InstanceType: "ecs.t6-c1m1.large",
			}); err != nil {
				t.Fatal(err)
			}
			dnsRec, err := st.SaveDNSRecord(app.DNSRecord{
				Record:     "worker-spot.example.com",
				TargetKind: "account",
				TargetID:   acc.ID,
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.SaveRotationGroup(app.RotationGroup{
				Name:    "rot-worker-spot",
				Mode:    "failover",
				Enabled: false,
				Members: []app.RotationMember{{AccountID: acc.ID, Priority: 1}},
			}); err != nil {
				t.Fatal(err)
			}

			if _, err := st.DB.Exec(`UPDATE accounts SET instance_status=? WHERE id=?`, status, acc.ID); err != nil {
				t.Fatal(err)
			}
			acc.InstanceStatus = status

			w := &Worker{Store: st}
			if err := w.purgeMissingAccount(context.Background(), acc); err != nil {
				t.Fatalf("purgeMissingAccount(%s) failed: %v", status, err)
			}

			var rebuildJobs int
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM jobs WHERE kind='rebuild_spot'`).Scan(&rebuildJobs); err != nil {
				t.Fatal(err)
			}
			if rebuildJobs != 0 {
				t.Fatalf("purgeMissingAccount(%s) unexpectedly enqueued %d rebuild_spot job(s)", status, rebuildJobs)
			}

			var lastStatus string
			var targetID int64
			if err := st.DB.QueryRow(`SELECT target_id, last_status FROM dns_records WHERE id=?`, dnsRec.ID).Scan(&targetID, &lastStatus); err != nil {
				t.Fatal(err)
			}
			if targetID != 0 || lastStatus != "unbound" {
				t.Fatalf("purgeMissingAccount(%s) held DNS: targetID=%d status=%q", status, targetID, lastStatus)
			}

			var handoffCount int
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM handoff_members WHERE account_id=?`, acc.ID).Scan(&handoffCount); err != nil {
				t.Fatal(err)
			}
			if handoffCount != 0 {
				t.Fatalf("purgeMissingAccount(%s) created %d handoff_members row(s)", status, handoffCount)
			}
		})
	}
}

type blockingAllocateCloud struct {
	fakeCloud
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (c *blockingAllocateCloud) AllocateEIP(ctx context.Context, _ string) (string, string, error) {
	c.once.Do(func() { close(c.started) })
	<-c.release
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	return "", "", errors.New("canceled")
}

func TestWorkerBackgroundWaitsForChildGoroutinesOnCancel(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID:     "ak",
		AccessKeySecret: "sk",
		RegionID:        "cn-hongkong",
		GroupKey:        "g1",
		InstanceID:      "i-bg-wait",
		InstanceStatus:  "Running",
		PublicIP:        "198.51.100.50",
		PublicIPMode:    "eip",
		EIPAllocationID: "eip-old-bg",
		EIPAddress:      "198.51.100.50",
		EIPManaged:      true,
	}); err != nil {
		t.Fatal(err)
	}
	accs, err := st.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("LoadAccounts: %+v err=%v", accs, err)
	}

	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:       accs[0].ID,
		InstanceID:      "i-bg-wait",
		RegionID:        "cn-hongkong",
		State:           "allocating",
		OldAllocationID: "eip-old-bg",
		OldIP:           "198.51.100.50",
	}, nil); err != nil {
		t.Fatal(err)
	}

	cli := &blockingAllocateCloud{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	w := &Worker{Store: st, Cloud: cli}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Background(ctx)
	}()

	// Wait until the watchEIPReplacements child goroutine is actively blocked inside AllocateEIP.
	select {
	case <-cli.started:
	case <-time.After(3 * time.Second):
		cancel()
		close(cli.release)
		t.Fatal("timed out waiting for watchEIPReplacements child goroutine to start")
	}

	// Cancel context while child goroutine is still executing.
	cancel()

	// Background MUST NOT return while watchEIPReplacements is still running.
	select {
	case <-done:
		close(cli.release)
		t.Fatal("Worker.Background returned before child goroutines finished")
	case <-time.After(80 * time.Millisecond):
	}

	// Unblock child goroutine; Background must now wait for all 6 children and return cleanly.
	close(cli.release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Worker.Background hung waiting for child goroutines after ctx cancel")
	}
}

func TestIsAlreadyUnassociatedEIPError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: true},
		{name: "cloud_not_found", err: &cloud.APIError{Code: "InvalidAllocationId.NotFound", HTTPStatus: 404}, want: true},
		{name: "incorrect_eip_status", err: errors.New("IncorrectEipStatus"), want: true},
		{name: "incorrect_eip_status_available", err: errors.New("IncorrectEipStatus: EIP is already Available"), want: true},
		{name: "available_status", err: errors.New("EIP status is Available"), want: true},
		{name: "not_found_text", err: errors.New("InvalidAllocationId.NotFound"), want: true},
		{name: "service_unavailable_code", err: &cloud.APIError{Code: "ServiceUnavailable", Message: "temporary server failure", HTTPStatus: 503}, want: false},
		{name: "service_unavailable_plain", err: errors.New("ServiceUnavailable"), want: false},
		{name: "lowercase_unavailable", err: errors.New("service temporarily unavailable"), want: false},
		{name: "unavailable_with_available", err: errors.New("ServiceUnavailable: resource not available"), want: false},
		{name: "throttling", err: errors.New("Throttling"), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isAlreadyUnassociatedEIPError(tc.err); got != tc.want {
				t.Fatalf("isAlreadyUnassociatedEIPError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}

	// Verify unassociateAndReleaseEIP aborts instead of proceeding to ReleaseEIP on ServiceUnavailable.
	cli := &orderedEIPCloud{
		unassocErr: &cloud.APIError{Code: "ServiceUnavailable", Message: "temporary outage", HTTPStatus: 503},
	}
	if err := unassociateAndReleaseEIP(context.Background(), cli, "cn-hongkong", "eip-503"); err == nil {
		t.Fatal("expected unassociateAndReleaseEIP to fail on ServiceUnavailable")
	}
	if len(cli.calls) != 1 || cli.calls[0] != "unassoc:eip-503" {
		t.Fatalf("unassociateAndReleaseEIP proceeded after ServiceUnavailable: calls=%v", cli.calls)
	}
}
