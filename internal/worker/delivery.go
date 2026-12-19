package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func targets(cfg notify.EventConfig, extra string) map[string]notify.EventConfig {
	out := map[string]notify.EventConfig{}
	single := cfg
	single.TelegramEnabled = false
	single.EmailEnabled = false
	single.WebhookEnabled = false
	single.BarkEnabled = false
	if cfg.EmailEnabled && cfg.SMTPHost != "" && cfg.Email != "" {
		c := single
		c.EmailEnabled = true
		out["mail:"+store.Fingerprint(c.Email)] = c
	}
	if cfg.WebhookEnabled && cfg.WebhookURL != "" {
		c := single
		c.WebhookEnabled = true
		out["web:"+store.Fingerprint(c.WebhookURL)] = c
	}
	if baseURL, barkKey := notify.NormalizeBarkEndpoint(cfg.BarkServerURL, cfg.BarkDeviceKey); cfg.BarkEnabled && barkKey != "" {
		c := single
		c.BarkEnabled = true
		out["bark:"+store.Fingerprint(baseURL+"|"+barkKey)] = c
	}
	if cfg.TelegramEnabled && cfg.TelegramToken != "" {
		for _, id := range strings.FieldsFunc(cfg.TelegramChatID+","+extra, func(r rune) bool { return strings.ContainsRune(",， \n", r) }) {
			c := single
			c.TelegramEnabled = true
			c.TelegramChatID = id
			out["tg:"+store.Fingerprint(id)] = c
		}
	}
	return out
}
func eventKind(title string) string {
	switch {
	case strings.Contains(title, "流量") || strings.Contains(title, "速率"):
		return "traffic"
	case strings.Contains(title, "预算") || strings.Contains(title, "费用") || strings.Contains(title, "余额"):
		return "cost"
	case strings.Contains(title, "回收") || strings.Contains(title, "库存") || strings.Contains(title, "重建"):
		return "spot"
	default:
		return "ops"
	}
}
func isCriticalAlert(title string) bool {
	for _, kw := range []string{"熔断", "超限", "达额", "回收", "失败", "异常", "回滚", "断网", "欠费", "余额不足", "预警", "探活", "流量保护", "停机未确认", "访问受限", "未完成", "库存不足", "告警", "突增"} {
		if strings.Contains(title, kw) {
			return true
		}
	}
	return false
}

func (w *Worker) quietHoursDeferredUntil(title string, now time.Time) (int64, bool) {
	if w.Store == nil || w.Store.GetSetting("quiet_hours_enabled", "0") != "1" {
		return 0, false
	}
	if isCriticalAlert(title) {
		return 0, false
	}
	start := strings.TrimSpace(w.Store.GetSetting("quiet_hours_start", "23:00"))
	end := strings.TrimSpace(w.Store.GetSetting("quiet_hours_end", "08:00"))
	if start == "" || end == "" || start == end {
		return 0, false
	}
	if !app.InClockWindow(now, start, end) {
		return 0, false
	}
	return nextClockBoundaryUnix(now, end, true), true
}

func (w *Worker) Dispatch(ctx context.Context, e notify.Event) error {
	cfg := notify.ConfigFromSettings(w.Store.Settings(), w.Store.OpenSecret)
	dest := targets(cfg, w.Store.GetSetting("tg_extra", ""))
	if len(dest) == 0 {
		return nil
	}
	nowTime := time.Now()
	now := nowTime.Unix()
	// Semantic dedup cooldown (opt-in via alert_dedup_seconds > 0): suppress identical
	// non-forced repeated alerts within window without dropping legitimate post-recovery alerts.
	if e.Fields == nil || e.Fields["force"] != "1" {
		dedupSec, _ := strconv.ParseInt(strings.TrimSpace(w.Store.GetSetting("alert_dedup_seconds", "0")), 10, 64)
		if dedupSec > 0 {
			reason := ""
			if e.Fields != nil {
				reason = e.Fields["reason"]
			}
			sig := store.Fingerprint(e.Title + "|" + e.AccountID + "|" + e.Summary + "|" + reason)
			if !w.Store.AlertOnce("dedup_"+sig, dedupSec, nowTime) {
				return nil
			}
		}
	}
	pattern := w.Store.GetSetting("event_format", "")
	if pattern != "" {
		e.Text = strings.NewReplacer("{title}", e.Title, "{summary}", e.Summary, "{text}", e.Text, "{account}", e.AccountID).Replace(pattern)
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	encrypted, err := w.Store.Seal(string(raw))
	if err != nil {
		return err
	}
	deliverAt := now
	deferred := false
	if until, ok := w.quietHoursDeferredUntil(e.Title, nowTime); ok && until > now {
		deliverAt = until
		deferred = true
	}
	// Repeated patrols are suppressed by policy. A new failure after recovery needs a new delivery.
	key := store.Fingerprint(fmt.Sprint(now, "|", nowTime.UnixNano(), "|", string(raw)))
	route := w.Store.GetSetting("route_"+eventKind(e.Title), "mail,tg,web,bark")
	tx, err := w.Store.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for ch := range dest {
		if !strings.Contains(","+route+",", ","+strings.Split(ch, ":")[0]+",") {
			continue
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO deliveries(event_key,channel,payload,created,next_at) VALUES(?,?,?,?,?)", key, ch, encrypted, now, deliverAt); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	// Delivery is durable before any network I/O. Only failed destinations are retried.
	if deferred {
		return nil
	}
	if !w.AsyncNotifications {
		w.flush(ctx, key, dest)
	} else {
		select {
		case deliveryWake <- struct{}{}:
		default:
		}
	}
	return nil
}
func (w *Worker) flush(ctx context.Context, key string, dest map[string]notify.EventConfig) {
	now := time.Now().Unix()
	rows, err := w.Store.DB.Query(`SELECT id,channel,payload,attempts FROM deliveries WHERE done=0 AND next_at<=? AND (?='' OR event_key=?) ORDER BY next_at,id LIMIT 48`, now, key, key)
	if err != nil {
		return
	}
	type job struct {
		id               int64
		channel, payload string
		attempt          int
	}
	byChannel := map[string][]job{}
	for rows.Next() {
		var j job
		if rows.Scan(&j.id, &j.channel, &j.payload, &j.attempt) == nil {
			byChannel[j.channel] = append(byChannel[j.channel], j)
		}
	}
	rows.Close()
	if len(byChannel) == 0 {
		return
	}
	stormThreshold, _ := strconv.Atoi(strings.TrimSpace(w.Store.GetSetting("alert_storm_threshold", "3")))
	if stormThreshold < 0 {
		stormThreshold = 0
	}

	// Process each channel independently in parallel so a stalled SMTP/Webhook
	// cannot delay Telegram or Bark delivery.
	var wg sync.WaitGroup
	for ch, chJobs := range byChannel {
		wg.Add(1)
		go func(channel string, jobs []job) {
			defer wg.Done()
			cfg, hasCfg := dest[channel]
			if !hasCfg {
				for _, j := range jobs {
					_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=-1,payload='' WHERE id=?", j.id)
				}
				return
			}
			// Claim all due jobs for this channel atomically.
			type claimedJob struct {
				job
				event notify.Event
			}
			claimed := make([]claimedJob, 0, len(jobs))
			for _, j := range jobs {
				if ctx.Err() != nil {
					return
				}
				ts := time.Now().Unix()
				res, err := w.Store.DB.Exec("UPDATE deliveries SET next_at=? WHERE id=? AND done=0 AND next_at<=?", ts+120, j.id, ts)
				if err != nil {
					continue
				}
				if n, _ := res.RowsAffected(); n != 1 {
					continue
				}
				var e notify.Event
				data, err := w.Store.OpenSecret(j.payload)
				if err != nil || json.Unmarshal([]byte(data), &e) != nil {
					_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=-1,payload='' WHERE id=?", j.id)
					continue
				}
				claimed = append(claimed, claimedJob{job: j, event: e})
			}
			if len(claimed) == 0 {
				return
			}

			// Alert storm coalescing: if >= stormThreshold due events are queued for one
			// channel (when flushing the backlog), merge them into one critical-first digest!
			if key == "" && stormThreshold >= 2 && len(claimed) >= stormThreshold {
				sort.SliceStable(claimed, func(i, j int) bool {
					return isCriticalAlert(claimed[i].event.Title) && !isCriticalAlert(claimed[j].event.Title)
				})
				var lines []string
				lines = append(lines, fmt.Sprintf("【告警汇总】本次合并 %d 条待发送告警（紧急事件优先）：", len(claimed)))
				for idx, cj := range claimed {
					prefix := "ℹ️"
					if isCriticalAlert(cj.event.Title) {
						prefix = "🚨"
					}
					summary := strings.TrimSpace(cj.event.Summary)
					if summary == "" {
						summary = strings.TrimSpace(cj.event.Text)
					}
					if rs := []rune(summary); len(rs) > 80 {
						summary = string(rs[:80]) + "..."
					}
					lines = append(lines, fmt.Sprintf("%d. %s %s — %s", idx+1, prefix, cj.event.Title, summary))
				}
				digest := notify.Event{
					Title:   fmt.Sprintf("【告警汇总】共 %d 条事件", len(claimed)),
					Summary: fmt.Sprintf("合并发送 %d 条告警（含紧急告警优先展示）", len(claimed)),
					Text:    strings.Join(lines, "\n"),
				}
				inner, cancel := context.WithTimeout(ctx, 15*time.Second)
				err := (notify.Dispatcher{Config: cfg}).Dispatch(inner, digest)
				cancel()
				ts := time.Now().Unix()
				if err == nil {
					for _, cj := range claimed {
						_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=1,payload='',attempts=attempts+1 WHERE id=?", cj.id)
					}
					return
				}
				for _, cj := range claimed {
					state := 0
					if cj.attempt >= 6 {
						state = -1
					}
					_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=?,attempts=attempts+1,next_at=? WHERE id=?", state, ts+(30<<min(6, cj.attempt)), cj.id)
				}
				w.Store.AddLog("warning", fmt.Sprintf("%s 汇总通知未送达（共 %d 条）", strings.Split(channel, ":")[0], len(claimed)))
				return
			}

			for _, cj := range claimed {
				if ctx.Err() != nil {
					return
				}
				inner, cancel := context.WithTimeout(ctx, 15*time.Second)
				err := (notify.Dispatcher{Config: cfg}).Dispatch(inner, cj.event)
				cancel()
				ts := time.Now().Unix()
				if err == nil {
					_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=1,payload='',attempts=attempts+1 WHERE id=?", cj.id)
					continue
				}
				state := 0
				if cj.attempt >= 6 {
					state = -1
				}
				_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=?,attempts=attempts+1,next_at=? WHERE id=?", state, ts+(30<<min(6, cj.attempt)), cj.id)
				w.Store.AddLog("warning", fmt.Sprintf("%s 通知未送达，第 %d 次尝试", strings.Split(channel, ":")[0], cj.attempt+1))
			}
		}(ch, chJobs)
	}
	wg.Wait()
}

var deliveryWake = make(chan struct{}, 1)

func (w *Worker) Background(ctx context.Context) {
	var wg sync.WaitGroup
	spawn := func(fn func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(ctx)
		}()
	}
	spawn(w.processOutbox)
	spawn(w.watchTrafficStops)
	spawn(w.watchHighSamples)
	spawn(w.watchEIPReplacements)
	spawn(w.watchAwaitingRotations)
	spawn(w.watchRotationHealth)
	defer wg.Wait()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			w.refreshCosts(ctx, now)
		}
	}
}
func (w *Worker) processOutbox(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-deliveryWake:
		}
		if ctx.Err() != nil {
			return
		}
		if w.Store == nil {
			continue
		}
		w.flush(ctx, "", targets(notify.ConfigFromSettings(w.Store.Settings(), w.Store.OpenSecret), w.Store.GetSetting("tg_extra", "")))
	}
}
