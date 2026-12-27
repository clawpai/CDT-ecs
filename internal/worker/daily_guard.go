package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type guardAttempt struct {
	Day        string
	Phase      string
	Original   int
	Allocation string
}

// applyDailyGuard records intent before a write, and records completion only
// after success. An interrupted attempt is reconciled against the remote
// resource, never blindly replayed from the last local inventory.
func (w *Worker) applyDailyGuard(ctx context.Context, a app.Account, owner, day, currency, action string, now time.Time) (string, error) {
	st := w.Store
	st.ActionMu.Lock()
	defer st.ActionMu.Unlock()
	if w.DryRun() || ctx.Err() != nil || day != app.BillingNow(time.Now()).Format("2006-01-02") {
		return "", nil
	}
	if w.costGuardAction() != action {
		return "", nil
	}
	cur, err := st.Account(a.ID, false)
	if err != nil {
		return "", err
	}
	if cur == nil || cur.AccessKeyID != a.AccessKeyID || cur.InstanceID != a.InstanceID || cur.RegionID != a.RegionID || cur.CloudPresence == "missing" || cur.SoftBreakerState != "" || st.Paused(a.ID, now) || st.AccountHasCriticalEIPSwitch(a.ID) {
		return "", nil
	}
	key := "guard_receipt_" + store.Fingerprint(strings.Join([]string{owner, currency, action, cur.RegionID, cur.InstanceID}, "|"))
	var raw string
	if err = st.DB.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&raw); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	var rec guardAttempt
	if raw != "" && json.Unmarshal([]byte(raw), &rec) != nil {
		return "", fmt.Errorf("费用护栏回执损坏，请人工核对")
	}
	if rec.Day != day {
		rec = guardAttempt{Day: day}
	}
	if rec.Phase == "done" {
		return "", nil
	}
	save := func(phase string) error {
		rec.Phase = phase
		buf, _ := json.Marshal(rec)
		return st.SetSetting(key, string(buf))
	}
	cli := w.clientForAccount(*cur)
	if cli == nil {
		return "", fmt.Errorf("云服务不可用")
	}
	applied := false
	if rec.Phase == "checking" {
		if rec.Allocation != cur.EIPAllocationID {
			return "", fmt.Errorf("绑定已变，原动作待复核")
		}
		if action == "throttle_5m" && rec.Allocation != "" {
			svc, ok := cli.(*cloud.Service)
			if !ok {
				return "", fmt.Errorf("等待核对 EIP 带宽")
			}
			profile, e := svc.InspectEIPProfile(ctx, cur.RegionID, rec.Allocation)
			if e != nil || profile == nil || profile.InstanceID != cur.InstanceID || profile.BandwidthPackageID != "" {
				return "", fmt.Errorf("无法复核 EIP 归属和带宽")
			}
			bw, _ := strconv.Atoi(profile.Bandwidth)
			applied = bw == costGuardThrottleMbps
			if !applied {
				return "", fmt.Errorf("上次变更结果未知，等待确认 EIP 带宽")
			}
		} else {
			live, e := cli.DescribeInstance(ctx, cur.RegionID, cur.InstanceID)
			if e != nil || live == nil || live.ID != cur.InstanceID {
				return "", fmt.Errorf("上次变更待云端复核")
			}
			applied = action == "throttle_5m" && live.InternetBandwidth == costGuardThrottleMbps || action == "stop_charging" && (live.Status == "Stopped" || live.Status == "Stopping")
			if !applied {
				return "", fmt.Errorf("未确认上次变更结果，请人工复核，未重复提交")
			}
		}
	}
	if !applied && cur.InstanceStatus != "Running" {
		return "", nil
	}
	failed := func(e error) (string, error) {
		var api *cloud.APIError
		_, remote := cli.(*cloud.Service)
		if (!remote && !errors.Is(e, context.DeadlineExceeded) && !errors.Is(e, context.Canceled)) || (errors.As(e, &api) && api.HTTPStatus >= 400 && api.HTTPStatus < 500 && api.HTTPStatus != 408) {
			if err := save("retry"); err != nil {
				return "", err
			}
		}
		return "", e
	}
	if !applied {
		rec.Allocation = cur.EIPAllocationID
		rec.Original = cur.InternetBandwidth
	}
	var msg string
	if action == "throttle_5m" {
		adv, ok := cli.(cloud.AdvancedInstanceClient)
		if !ok {
			return "", fmt.Errorf("不支持带宽调整")
		}
		if !applied {
			if strings.HasPrefix(st.Observation(a.ID).Mode, "共享带宽") || ReadThrottleRecord(st, a.ID) != nil {
				return "", nil
			}
			if rec.Original <= 0 {
				return "", fmt.Errorf("原带宽未知，未下发限速")
			}
			if rec.Original <= costGuardThrottleMbps {
				return "", nil
			}
			if strings.EqualFold(cur.PublicIPMode, "eip") && rec.Allocation == "" {
				return "", fmt.Errorf("未确认 EIP 归属")
			}
			if err = save("checking"); err != nil {
				return "", err
			}
			rpc, cancel := context.WithTimeout(ctx, 12*time.Second)
			e := adv.ModifyBandwidth(rpc, cur.RegionID, cur.InstanceID, cur.PublicIPMode, rec.Allocation, costGuardThrottleMbps)
			cancel()
			if e != nil {
				return failed(e)
			}
		}
		if ReadThrottleRecord(st, a.ID) == nil {
			data, _ := json.Marshal(ThrottleRecord{OrigBandwidth: rec.Original, ThrottledTo: costGuardThrottleMbps, Month: day[:7], At: now.Unix(), Source: "cost_guard", EIPAllocationID: rec.Allocation})
			if err = st.SetSetting(ThrottleKey(a.ID), string(data)); err != nil {
				return "", err
			}
		}
		if err = st.UpdateNetwork(a.ID, map[string]any{"internet_max_bandwidth_out": costGuardThrottleMbps}); err != nil {
			return "", err
		}
		msg = fmt.Sprintf("%s (%d→%d Mbps)", accountLabel(*cur), rec.Original, costGuardThrottleMbps)
	} else {
		mode := "云端已停机或停机中"
		if !applied {
			if err = save("checking"); err != nil {
				return "", err
			}
			rpc, cancel := context.WithTimeout(ctx, 15*time.Second)
			mode, _, err = cloud.StopWithPreferredMode(rpc, cli, cur.RegionID, cur.InstanceID, "StopCharging", "StopCharging", st.GetSetting("force_stop", "0") == "1")
			cancel()
			if err != nil {
				return failed(err)
			}
			if err = st.SetInstanceStatus(cur.ID, "Stopping"); err != nil {
				return "", err
			}
		}
		if err = st.SetAutoStartBlocked(cur.ID, true); err != nil {
			return "", err
		}
		msg = fmt.Sprintf("%s (%s)", accountLabel(*cur), mode)
	}
	if err = save("done"); err != nil {
		return "", err
	}
	return msg, nil
}
