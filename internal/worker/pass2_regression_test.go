package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type orderedEIPCloud struct {
	fakeCloud
	mu              sync.Mutex
	calls           []string
	unassocErr      error
	waitStatus      string
	releaseErr      error
	associateErr    error
	describeStatusV string
}

func (c *orderedEIPCloud) DescribeInstance(_ context.Context, _ string, id string) (*cloud.Instance, error) {
	st := c.describeStatusV
	if st == "" {
		st = "Stopped"
	}
	return &cloud.Instance{ID: id, Status: st}, nil
}

func (c *orderedEIPCloud) StopInstanceWithOptions(context.Context, string, string, string, bool) error {
	return nil
}
func (c *orderedEIPCloud) RebootInstance(context.Context, string, string, bool) error { return nil }
func (c *orderedEIPCloud) ModifyBandwidth(context.Context, string, string, string, string, int) error {
	return nil
}
func (c *orderedEIPCloud) DescribeInstanceVncURL(context.Context, string, string) (string, error) {
	return "", nil
}
func (c *orderedEIPCloud) BlockSecurityGroupEgress(context.Context, string, string) error   { return nil }
func (c *orderedEIPCloud) UnblockSecurityGroupEgress(context.Context, string, string) error { return nil }
func (c *orderedEIPCloud) WaitInstanceReady(context.Context, string, string, time.Duration) error {
	return nil
}

func (c *orderedEIPCloud) UnassociateEIP(_ context.Context, _, allocID string) error {
	c.mu.Lock()
	c.calls = append(c.calls, "unassoc:"+allocID)
	c.mu.Unlock()
	return c.unassocErr
}

func (c *orderedEIPCloud) WaitEIPStatus(_ context.Context, _, allocID, targetStatus string, _ time.Duration) error {
	c.mu.Lock()
	c.calls = append(c.calls, "wait:"+allocID+":"+targetStatus)
	c.waitStatus = targetStatus
	c.mu.Unlock()
	return nil
}

func (c *orderedEIPCloud) ReleaseEIP(_ context.Context, _, allocID string) error {
	c.mu.Lock()
	c.calls = append(c.calls, "release:"+allocID)
	c.mu.Unlock()
	return c.releaseErr
}

func (c *orderedEIPCloud) DeleteInstance(_ context.Context, _, id string) error {
	c.mu.Lock()
	c.calls = append(c.calls, "delete:"+id)
	c.mu.Unlock()
	return nil
}

func (c *orderedEIPCloud) DescribeZones(context.Context, string) ([]map[string]any, error) {
	return []map[string]any{{"ZoneId": "cn-hongkong-b"}}, nil
}

func (c *orderedEIPCloud) PrepareNetwork(context.Context, string, string, string, string) (string, string, string, error) {
	return "vpc-1", "vsw-1", "sg-1", nil
}

func (c *orderedEIPCloud) RunInstances(context.Context, cloud.RunRequest) (cloud.RunResult, error) {
	return cloud.RunResult{InstanceID: "i-rb-1"}, nil
}

func (c *orderedEIPCloud) AllocateEIP(context.Context, string) (string, string, error) {
	return "eip-rb-1", "198.51.100.77", nil
}

func (c *orderedEIPCloud) AssociateEIP(context.Context, string, string, string) error {
	return c.associateErr
}

func TestDeleteInstanceAndCreateRollbackWaitEIPAvailableBeforeRelease(t *testing.T) {
	// 1. deleteInstance: tolerates IncorrectEipStatus on UnassociateEIP, waits Available, then releases EIP.
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-del-eip", InstanceStatus: "Releasing",
		PublicIPMode: "eip", EIPAllocationID: "eip-123", EIPAddress: "198.51.100.10", EIPManaged: true,
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(true)
	id := accs[0].ID
	if err := st.EnqueueJob("del-1", "delete_instance", fmt.Sprint(id), map[string]any{"accountId": id}); err != nil {
		t.Fatal(err)
	}
	job, err := st.ClaimJob(time.Minute)
	if err != nil || job == nil {
		t.Fatalf("ClaimJob failed: %v", err)
	}
	cli := &orderedEIPCloud{
		unassocErr:      errors.New("IncorrectEipStatus: EIP is already Available"),
		releaseErr:      &cloud.APIError{Code: "InvalidAllocationId.NotFound", HTTPStatus: 404},
		describeStatusV: "Stopped",
	}
	w := &Worker{Store: st, Cloud: cli}
	if err := w.deleteInstance(context.Background(), job); err != nil {
		t.Fatalf("deleteInstance failed: %v", err)
	}
	wantOrder := []string{"unassoc:eip-123", "wait:eip-123:Available", "release:eip-123", "delete:i-del-eip"}
	if strings.Join(cli.calls, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("unexpected EIP release call order: got %v, want %v", cli.calls, wantOrder)
	}

	// 2. createECS rollback: when AssociateEIP fails after AllocateEIP, rollback waits Available before ReleaseEIP.
	st2, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	_ = st2.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200}})
	taskID := "task-rb-eip"
	if err := st2.CreateTask(taskID, "prev-rb", "g1", "cn-hongkong", "ecs.t6-c1m1.large", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	rbCli := &orderedEIPCloud{
		unassocErr:   errors.New("IncorrectEipStatus"),
		associateErr: errors.New("associate boom"),
	}
	w2 := &Worker{Store: st2, Cloud: rbCli}
	payloadRaw, _ := json.Marshal(map[string]any{
		"zoneId":                  "cn-hongkong-b",
		"imageId":                 "img-1",
		"publicIpMode":            "eip",
		"internetMaxBandwidthOut": 100,
		"systemDiskSize":          40,
	})
	if err := w2.createECS(context.Background(), &store.Job{JobID: "j-rb", EntityKey: taskID, Payload: string(payloadRaw)}); err == nil {
		t.Fatal("expected createECS to fail and roll back")
	}
	gotJoined := strings.Join(rbCli.calls, ",")
	if !strings.Contains(gotJoined, "unassoc:eip-rb-1,wait:eip-rb-1:Available,release:eip-rb-1,delete:i-rb-1") {
		t.Fatalf("createECS rollback did not wait EIP Available before ReleaseEIP: calls=%v", rbCli.calls)
	}
}

func TestCleanupMissingReleaseFailedPurgesAfterFailedDeleteJob(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-rf-gone", InstanceStatus: "ReleaseFailed",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	id := accs[0].ID
	if err := st.EnqueueJob("del-rf", "delete_instance", fmt.Sprint(id), map[string]any{"accountId": id}); err != nil {
		t.Fatal(err)
	}
	if err := st.FailJob("del-rf", "exhausted"); err != nil {
		t.Fatal(err)
	}
	w := &Worker{Store: st}
	removed, err := w.cleanupMissingReleaseFailed(accs[0], &cloud.APIError{Code: "InvalidInstanceId.NotFound", HTTPStatus: 404})
	if err != nil || !removed {
		t.Fatalf("cleanupMissingReleaseFailed blocked by terminal failed job: removed=%v err=%v", removed, err)
	}
	if rows, _ := st.LoadAccounts(true); len(rows) != 0 {
		t.Fatalf("expected row purged, got %+v", rows)
	}
}

func TestTelegramDeleteAndRecoverOperationLockParity(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSettings(map[string]string{
		"notify_tg_enabled": "1",
		"notify_tg_chat_id": "10001",
	})
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-tg-lock", InstanceStatus: "Running",
		PublicIPMode: "eip", EIPAllocationID: "eip-1", EIPAddress: "198.51.100.2",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	// Create critical EIP replacement lock first, then seed soft-breaker state to test recover lock parity.
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID: accID, InstanceID: "i-tg-lock", RegionID: "cn-hongkong", State: "switching",
		OldAllocationID: "eip-1", OldIP: "198.51.100.2",
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSoftBreaker(accID, "eip_unbound", `{"kind":"eip_unbound","eipAllocationId":"eip-1","eipAddress":"198.51.100.2"}`); err != nil {
		t.Fatal(err)
	}

	stub := &advancedStubClient{}
	w := &Worker{Store: st, Cloud: stub}

	// 1. enqueueTelegramDelete must reject during critical EIP switch.
	if err := w.enqueueTelegramDelete(accID); err == nil || !strings.Contains(err.Error(), "更换公网 IP") {
		t.Fatalf("expected enqueueTelegramDelete rejected during EIP switch, got: %v", err)
	}

	// 2. Telegram recover callback must reject during critical EIP switch (and never call AssociateEIP).
	var editedTexts []string
	tgSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if strings.HasSuffix(r.URL.Path, "/editMessageText") || strings.HasSuffix(r.URL.Path, "/sendMessage") {
			editedTexts = append(editedTexts, r.FormValue("text"))
		}
		_, _ = rw.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer tgSrv.Close()
	tgClient := &notify.TelegramClient{Token: "tok", BaseURL: tgSrv.URL, HTTPClient: tgSrv.Client()}

	cb := map[string]any{
		"id":      "cb-1",
		"data":    fmt.Sprintf("m:recover:%d:1", accID),
		"from":    map[string]any{"id": float64(10001)},
		"message": map[string]any{"message_id": float64(99), "chat": map[string]any{"id": float64(10001)}},
	}
	if err := w.handleTelegramCallback(context.Background(), tgClient, cb); err != nil {
		t.Fatalf("handleTelegramCallback returned error: %v", err)
	}
	if len(stub.associated) != 0 {
		t.Fatalf("recover callback must NOT call AssociateEIP during critical EIP switch: %v", stub.associated)
	}
	if len(editedTexts) == 0 || !strings.Contains(editedTexts[len(editedTexts)-1], "锁定状态") {
		t.Fatalf("expected lock rejection message in Telegram response, got: %v", editedTexts)
	}

	// Also verify Releasing state rejects recover callback.
	_, _ = st.DB.Exec(`DELETE FROM eip_replacements`)
	_ = st.SetInstanceStatus(accID, "Releasing")
	editedTexts = nil
	if err := w.handleTelegramCallback(context.Background(), tgClient, cb); err != nil {
		t.Fatalf("handleTelegramCallback (Releasing) returned error: %v", err)
	}
	if len(stub.associated) != 0 || len(editedTexts) == 0 || !strings.Contains(editedTexts[len(editedTexts)-1], "锁定状态") {
		t.Fatalf("expected Releasing state to block recover: associated=%v texts=%v", stub.associated, editedTexts)
	}
}

func TestAutoRecoverSoftBreakersRespectsLocksAndUnlocksBeforeDispatch(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	prevLoopback := app.IsAllowedOutboundAddr(netip.MustParseAddr("127.0.0.1"))
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(prevLoopback) })

	// Webhook handler proves Store.ActionMu is NOT held while dispatchEvent runs!
	lockFreeDuringDispatch := false
	whSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if st.ActionMu.TryLock() {
			lockFreeDuringDispatch = true
			st.ActionMu.Unlock()
		}
		rw.WriteHeader(200)
	}))
	defer whSrv.Close()

	_ = st.SetSettings(map[string]string{
		"monthly_auto_start":   "1",
		"notify_email_enabled": "0",
		"notify_wh_enabled":    "1",
		"notify_wh_url":        whSrv.URL,
	})

	// 1) Locked by critical EIP switch -> must skip.
	// 2) Locked by Releasing -> must skip.
	// 3) Healthy soft-broken -> must recover and dispatch with ActionMu unlocked.
	for _, a := range []app.Account{
		{
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
			InstanceID: "i-locked-eip", InstanceStatus: "Running", PublicIPMode: "eip",
			EIPAllocationID: "eip-lock",
		},
		{
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
			InstanceID: "i-releasing", InstanceStatus: "Releasing", PublicIPMode: "eip",
			EIPAllocationID: "eip-rel", SoftBreakerState: "eip_unbound",
			SoftBreakerMeta: `{"kind":"eip_unbound","eipAllocationId":"eip-rel"}`,
		},
		{
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
			InstanceID: "i-ok-recover", InstanceStatus: "Running", PublicIPMode: "eip",
			EIPAllocationID: "eip-ok", EIPAddress: "198.51.100.33", SoftBreakerState: "eip_unbound",
			SoftBreakerMeta: `{"kind":"eip_unbound","eipAllocationId":"eip-ok","eipAddress":"198.51.100.33"}`,
		},
	} {
		if err := st.UpsertAccount(a); err != nil {
			t.Fatal(err)
		}
	}
	accs, _ := st.LoadAccounts(false)
	var lockedID int64
	for _, a := range accs {
		if a.InstanceID == "i-locked-eip" {
			lockedID = a.ID
		}
	}
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID: lockedID, InstanceID: "i-locked-eip", RegionID: "cn-hongkong", State: "switching",
		OldAllocationID: "eip-lock",
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSoftBreaker(lockedID, "eip_unbound", `{"kind":"eip_unbound","eipAllocationId":"eip-lock"}`); err != nil {
		t.Fatal(err)
	}

	stub := &advancedStubClient{}
	w := &Worker{Store: st, Cloud: stub, AsyncNotifications: false}
	day1 := time.Date(2027, 1, 1, 0, 5, 0, 0, app.BeijingLocation)
	w.autoRecoverSoftBreakers(context.Background(), day1)

	if len(stub.associated) != 1 || stub.associated[0] != "eip-ok:i-ok-recover" {
		t.Fatalf("expected only i-ok-recover recovered, got associated=%v", stub.associated)
	}
	if !lockFreeDuringDispatch {
		t.Fatal("Store.ActionMu was still held during dispatchEvent!")
	}
}

func TestReconcileSGTempRulesRefusesToRevokeMismatchedPermanentRule(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var revoked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch q.Get("Action") {
		case "DescribeSecurityGroupAttribute":
			_, _ = w.Write([]byte(`{
				"RequestId": "req-desc",
				"Permissions": {
					"Permission": [
						{
							"SecurityGroupRuleId": "sgr-permanent-ssh",
							"Direction": "ingress",
							"Policy": "Accept",
							"IpProtocol": "TCP",
							"PortRange": "22/22",
							"SourceCidrIp": "203.0.113.10/32",
							"Description": "permanent-admin-ssh"
						}
					]
				}
			}`))
		case "RevokeSecurityGroup":
			revoked = append(revoked, q.Get("SecurityGroupRuleId.1"))
			_, _ = w.Write([]byte(`{"RequestId":"req-rev"}`))
		default:
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		}
	}))
	defer srv.Close()

	acc := app.Account{
		ID: 1, AccessKeyID: "AK", AccessKeySecret: "SK",
		RegionID: "cn-hongkong", InstanceID: "i-sg-perm", SecurityGroupID: "sg-1",
	}
	now := time.Now()
	// Expired temp rule with empty RuleID and explicit wantDesc != cloud permanent rule's Description.
	if _, err := st.AddSGTempRule(app.SGTempRule{
		AccountID: 1, RegionID: "cn-hongkong", SecurityGroupID: "sg-1",
		RuleID: "", Direction: "ingress", IPProtocol: "tcp", PortRange: "22/22",
		CIDR: "203.0.113.10/32", Description: "temp-ssh-window",
		ExpiresAt: now.Unix() - 10,
	}); err != nil {
		t.Fatal(err)
	}

	svc := cloud.NewRPCService("AK", "SK", "cn-hongkong")
	svc.ECS.Endpoint = srv.URL + "/"
	svc.ECS.HTTPClient = srv.Client()
	w := Worker{Store: st, Cloud: svc}
	w.reconcileSGTempRules(context.Background(), []app.Account{acc}, now)

	if len(revoked) != 0 {
		t.Fatalf("reconcileSGTempRules revoked permanent rule with disagreeing description: %v", revoked)
	}
}
