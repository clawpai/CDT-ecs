package worker

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
)

// GB is the monotonic ledger. RawGB and At are the latest independent
// measurement, used for confirmation so a saved peak cannot confirm itself.
type TrafficReading struct {
	GB, RawGB float64
	At        int64
}
type measuredMonth interface {
	CurrentMonthTraffic(context.Context, string, string, int64, int64) (float64, int64, int, error)
}
type measuredMonthByRegion interface {
	CurrentMonthTrafficForRegion(context.Context, string, string, string, int64, int64) (float64, int64, int, error)
}

func validTraffic(n float64) bool { return n >= 0 && !math.IsNaN(n) && !math.IsInf(n, 0) }

// accountTrafficCycle returns the Beijing-time start and cycle key for an account's
// traffic billing window. Default resetDay (0 or 1) is 100% identical to calendar
// month 1st ("YYYY-MM"); resetDay in 2..28 uses app.CycleStartForResetDay ("YYYY-MM-DD").
func accountTrafficCycle(now time.Time, resetDay int) (time.Time, string) {
	bj := app.BillingNow(now)
	if resetDay >= 2 && resetDay <= 28 {
		return app.CycleStartForResetDay(bj, resetDay)
	}
	start := time.Date(bj.Year(), bj.Month(), 1, 0, 0, 0, 0, bj.Location())
	return start, start.Format("2006-01")
}

func probeMatchesAccountCycle(p app.TrafficProbe, acc app.Account, now time.Time) bool {
	if !p.Enabled || !p.Online || p.LastReportAt <= 0 {
		return false
	}
	cycleStart, cycleKey := accountTrafficCycle(now, acc.TrafficResetDay)
	if acc.TrafficResetDay >= 2 && acc.TrafficResetDay <= 28 {
		if p.LastReportAt < cycleStart.Unix() {
			return false
		}
		calMonth := app.BillingNow(now).Format("2006-01")
		return p.BillingMonth == cycleKey || p.BillingMonth == calMonth
	}
	return p.BillingMonth == cycleKey && app.BillingNow(time.Unix(p.LastReportAt, 0)).Format("2006-01") == cycleKey
}

func sameTrafficCycle(unix int64, now time.Time, resetDay int) bool {
	if unix <= 0 {
		return false
	}
	_, prevKey := accountTrafficCycle(time.Unix(unix, 0), resetDay)
	_, curKey := accountTrafficCycle(now, resetDay)
	return prevKey == curKey
}

// SampleTraffic is shared by the monitor and the manual refresh endpoint.
// It only reads CMS and updates the ledger. It cannot issue a cloud write.
func (w *Worker) SampleTraffic(ctx context.Context, c cloud.Client, a app.Account, now time.Time) (TrafficReading, error) {
	var empty TrafficReading
	cycleStart, cycleKey := accountTrafficCycle(now, a.TrafficResetDay)
	monthStart := cycleStart.UnixMilli()
	end := now.UnixMilli()
	sample, err := w.Store.InstanceTrafficUsage(a.ID, a.InstanceID, cycleKey)
	if err != nil {
		return empty, err
	}
	var raw float64
	var at int64
	var n int
	if m, ok := c.(measuredMonthByRegion); ok {
		raw, at, n, err = m.CurrentMonthTrafficForRegion(ctx, a.RegionID, a.InstanceID, a.PublicIP, monthStart, end)
	} else if m, ok := c.(measuredMonth); ok {
		raw, at, n, err = m.CurrentMonthTraffic(ctx, a.InstanceID, a.PublicIP, monthStart, end)
	} else if m, ok := c.(cloud.MonthlyTrafficClient); ok {
		raw, n, err = m.GetInstanceMonthlyTraffic(ctx, a.RegionID, a.InstanceID, a.PublicIP, monthStart, end)
		at = end
	}
	if n > 0 && err == nil {
		if !validTraffic(raw) || at <= monthStart || at > end {
			return empty, fmt.Errorf("CMS 月流量或时间无效")
		}
		sample, err = w.Store.SetInstanceTraffic(a.ID, a.InstanceID, cycleKey, raw, at)
	} else {
		// On a failed monthly read, append only buckets after the last real point.
		start := sample.LastSampleMS
		if start >= end {
			return empty, cloud.ErrMetricNoData
		}
		if start <= 0 {
			start = max(monthStart, end-10*time.Minute.Milliseconds())
		}
		delta, last, count, _, deltaErr := c.GetOutboundTrafficDelta(ctx, a.RegionID, a.InstanceID, a.PublicIP, start, end)
		if deltaErr != nil {
			return empty, deltaErr
		}
		if count <= 0 || last <= start || last > end || !validTraffic(delta) {
			return empty, cloud.ErrMetricNoData
		}
		sample, err = w.Store.AddInstanceTraffic(a.ID, a.InstanceID, cycleKey, delta, last)
		raw, at = sample.TrafficBytes, last
	}
	if err != nil {
		return empty, err
	}
	return TrafficReading{GB: sample.TrafficBytes / (1 << 30), RawGB: raw / (1 << 30), At: at / 1000}, nil
}
