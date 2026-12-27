package server

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/clawpai/CDT-ecs/internal/app"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var defaultUSDRateStr = fmt.Sprintf("%.4f", app.DefaultUSDRate)

func (s *Server) fx() map[string]any {
	return map[string]any{
		"usd":    numberFloat(s.Store.GetSetting("usd_rate", defaultUSDRateStr)),
		"date":   s.Store.GetSetting("fx_date", app.DefaultFXDate),
		"source": s.Store.GetSetting("fx_source", app.DefaultFXSource),
		"auto":   app.AutoRateEffective(s.Store.GetSetting),
	}
}

func (s *Server) fetchFXQuote(ctx context.Context, now time.Time) (app.FXQuote, error) {
	if s.FXFetcher != nil {
		return s.FXFetcher(ctx, now)
	}
	return app.FetchLiveUSDToCNY(ctx, now)
}

func (s *Server) refreshFXRate(w http.ResponseWriter, r *http.Request) {
	if !s.allowRate("fx_refresh:"+s.remoteIP(r), 6, time.Minute) {
		s.error(w, http.StatusTooManyRequests, "刷新汇率过于频繁，请稍后再试")
		return
	}
	now := time.Now()
	fetchCtx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	q, err := s.fetchFXQuote(fetchCtx, now)
	if err != nil {
		s.error(w, http.StatusBadGateway, "暂无法连接官方汇率源，已沿用当前参考汇率")
		return
	}
	updates := map[string]string{
		"usd_rate":  fmt.Sprintf("%.4f", q.Rate),
		"fx_date":   q.Date,
		"fx_source": q.Source,
		"fx_try":    fmt.Sprint(now.Unix()),
		"fx_fail":   "0",
	}
	s.Store.ActionMu.Lock()
	if app.AutoRateEffective(s.Store.GetSetting) && strings.TrimSpace(s.Store.GetSetting("auto_rate", "")) != "1" {
		updates["auto_rate"] = "1"
	}
	err = s.Store.SetSettings(updates)
	rate := s.fx()
	s.Store.ActionMu.Unlock()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "保存汇率失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"rate":    rate,
		"message": fmt.Sprintf("已更新为最新官方汇率：1 USD ≈ %.4f CNY（%s · %s）", q.Rate, q.Source, q.Date),
	})
}

func (s *Server) triggerAsyncFXRefresh() {
	if s == nil || s.Store == nil {
		return
	}
	if !s.fxRefreshInFlight.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.fxRefreshInFlight.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()
		now := time.Now()
		q, err := s.fetchFXQuote(ctx, now)
		if err != nil {
			return
		}
		s.Store.ActionMu.Lock()
		defer s.Store.ActionMu.Unlock()
		if !app.AutoRateEffective(s.Store.GetSetting) {
			return
		}
		updates := map[string]string{
			"usd_rate":  fmt.Sprintf("%.4f", q.Rate),
			"fx_date":   q.Date,
			"fx_source": q.Source,
			"fx_try":    fmt.Sprint(now.Unix()),
			"fx_fail":   "0",
		}
		if strings.TrimSpace(s.Store.GetSetting("auto_rate", "")) != "1" {
			updates["auto_rate"] = "1"
		}
		_ = s.Store.SetSettings(updates)
	}()
}

var preferenceDefaults = map[string]string{
	"monitor_alerts": "0", "auto_rate": "1", "dry_run": "0", "burst_mbps": "0", "spot_notice": "0", "spot_failover": "0", "cost_history": "0", "cost_alerts": "0", "usd_rate": defaultUSDRateStr, "hour_price": "0", "event_format": "", "tg_extra": "",
	"route_traffic": "mail,tg,web,bark", "route_ops": "mail,tg,web,bark", "route_cost": "mail,tg,web,bark", "route_spot": "mail,tg,web,bark",
	"quiet_hours_enabled": "0", "quiet_hours_start": "23:00", "quiet_hours_end": "08:00",
	"cost_guard_action": "", "cost_guard_daily_usd": "0", "cost_guard_daily_cny": "0",
}

func (s *Server) saveInsights(w http.ResponseWriter, data map[string]any) {
	updates := map[string]string{}
	for k := range preferenceDefaults {
		val, ok := data[k]
		if !ok {
			continue
		}
		v := strings.TrimSpace(fmt.Sprint(val))
		switch k {
		case "burst_mbps", "usd_rate", "hour_price", "cost_guard_daily_usd", "cost_guard_daily_cny":
			if (k == "cost_guard_daily_usd" || k == "cost_guard_daily_cny") && v == "" {
				v = "0"
			}
			x, err := strconv.ParseFloat(v, 64)
			if err != nil || !(x >= 0 && x <= 1000000) || (k == "usd_rate" && !app.ValidUSDRate(x)) {
				s.error(w, 400, "请检查速率、汇率或单价")
				return
			}
		case "cost_guard_action":
			switch v {
			case "", "notify_only", "throttle_5m", "stop_charging":
			default:
				s.error(w, 400, "无效的每日费用保护动作")
				return
			}
		case "event_format":
			if len([]rune(v)) > 1000 {
				s.error(w, 400, "模板最多 1000 字")
				return
			}
		case "tg_extra":
			v = strings.ReplaceAll(v, "，", ",")
			if len(v) > 255 {
				s.error(w, 400, "接收人过多")
				return
			}
			for _, id := range strings.Split(v, ",") {
				if id != "" {
					if _, e := strconv.ParseInt(strings.TrimSpace(id), 10, 64); e != nil {
						s.error(w, 400, "请输入数字聊天 ID，以逗号分隔")
						return
					}
				}
			}
		case "route_traffic", "route_ops", "route_cost", "route_spot":
			if v == "" {
				updates[k] = "off"
				continue
			}
			if v == "off" {
				updates[k] = "off"
				continue
			}
			for _, ch := range strings.Split(v, ",") {
				if ch != "" && ch != "mail" && ch != "web" && ch != "tg" && ch != "bark" {
					s.error(w, 400, "无效通知渠道")
					return
				}
			}
		case "quiet_hours_start", "quiet_hours_end":
			if strings.TrimSpace(v) == "" {
				s.error(w, 400, "免打扰时段不能为空，应为 HH:MM")
				return
			}
			if _, err := app.ParseClockMinutes(v, k == "quiet_hours_end"); err != nil {
				s.error(w, 400, "免打扰时段格式错误，应为 HH:MM")
				return
			}
		default:
			if v != "0" && v != "1" {
				s.error(w, 400, "设置无效")
				return
			}
		}
		updates[k] = v
	}
	if updates["spot_failover"] == "1" && updates["spot_notice"] != "1" {
		s.error(w, 400, "请先开启回收预警")
		return
	}
	triggerFXRefresh := false
	s.Store.ActionMu.Lock()
	wasAuto := app.AutoRateEffective(s.Store.GetSetting)
	if updates["auto_rate"] == "1" {
		delete(updates, "usd_rate")
		updates["fx_manual"] = "0"
		nowUnix := time.Now().Unix()
		lastTry, _ := strconv.ParseInt(strings.TrimSpace(s.Store.GetSetting("fx_try", "0")), 10, 64)
		curSource := strings.TrimSpace(s.Store.GetSetting("fx_source", ""))
		curDate := strings.TrimSpace(s.Store.GetSetting("fx_date", ""))
		rateIsDefaultOrManual := curSource == "" || curSource == app.DefaultFXSource || curSource == "手动" || curDate == "" || curDate == app.DefaultFXDate
		rateIsStale := lastTry <= 0 || nowUnix < lastTry || nowUnix-lastTry >= 21600
		if !wasAuto || rateIsDefaultOrManual || rateIsStale {
			updates["fx_try"] = "0"
			updates["fx_fail"] = "0"
			triggerFXRefresh = true
		}
	} else {
		if updates["auto_rate"] == "0" {
			updates["fx_manual"] = "1"
		}
		if v, ok := updates["usd_rate"]; ok && v != s.Store.GetSetting("usd_rate", defaultUSDRateStr) {
			updates["fx_date"] = app.BillingNow(time.Now()).Format("2006-01-02")
			updates["fx_source"] = "手动"
			updates["fx_manual"] = "1"
			updates["auto_rate"] = "0"
		}
	}
	err := s.Store.SetSettings(updates)
	s.Store.ActionMu.Unlock()
	if err != nil {
		s.error(w, 500, "保存未完成")
		return
	}
	if triggerFXRefresh {
		s.triggerAsyncFXRefresh()
	}
	s.json(w, 200, map[string]any{"success": true})
}
func (s *Server) maintenance(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	minutes := number(data["minutes"], -99)
	if _, err := s.Store.Account(id, false); err != nil {
		s.error(w, 404, "实例已移除")
		return
	}
	var until int64
	var durLabel string
	switch minutes {
	case -1:
		until = -1
		durLabel = "长期"
	case 0:
		durLabel = "已取消"
	case 30:
		until = time.Now().Unix() + int64(minutes*60)
		durLabel = "30 分钟"
	case 120:
		until = time.Now().Unix() + int64(minutes*60)
		durLabel = "2 小时"
	case 1440:
		now := app.BillingNow(time.Now())
		until = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Unix()
		durLabel = "1 天（至明日零点）"
	default:
		s.error(w, 400, "请选择接管时长")
		return
	}
	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()
	if err := s.Store.SetSetting(fmt.Sprint("paused_", id), fmt.Sprint(until)); err != nil {
		s.error(w, 500, "未能更新维护状态")
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("实例 #%d 已修改手动接管时长（%s）", id, durLabel))
	s.json(w, 200, map[string]any{"success": true, "until": until})
}
func (s *Server) ready(w http.ResponseWriter) {
	age := time.Now().Unix() - s.Store.LastRun()
	interval := int64(numberFloat(s.Store.GetSetting("cycle_interval", "60")))
	ok := age >= 0 && age <= max(180, 3*interval) && s.Store.GetSetting("cycle_bad", "-1") == "0" && s.Store.DB.Ping() == nil
	status := 503
	if ok {
		status = 200
	}
	s.json(w, status, map[string]any{"ok": ok})
}
func (s *Server) widget(w http.ResponseWriter) {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, 503, "数据不可用")
		return
	}
	accounts, err := s.Store.LoadAccounts(false)
	if err != nil {
		s.error(w, 503, "数据不可用")
		return
	}
	probes, err := s.Store.ListProbes()
	if err != nil {
		s.error(w, 503, "数据不可用")
		return
	}
	idx := map[int64]app.TrafficProbe{}
	for _, p := range probes {
		idx[p.AccountID] = p
	}
	data := []map[string]any{}
	for i, p := range s.pools(groups, accounts, idx, time.Now()) {
		data = append(data, map[string]any{"pool": i + 1, "available": p.Available, "used": p.Used, "quota": p.Max, "remaining": p.Remaining, "today": p.Today})
	}
	rows := []map[string]any{}
	for i, a := range accounts {
		if a.InstanceID == "" || a.CloudPresence == "missing" {
			continue
		}
		rows = append(rows, map[string]any{"node": i + 1, "status": a.InstanceStatus, "bandwidth": a.InternetBandwidth, "outbound": a.TrafficUsed})
	}
	s.json(w, 200, map[string]any{"pools": data, "nodes": rows, "updated": s.Store.LastRun()})
}
func (s *Server) insights(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days != 90 && days != 180 && days != 365 {
		days = 30
	}
	now := app.BillingNow(time.Now())
	from := now.AddDate(0, 0, 1-days).Format("2006-01-02")
	opts := map[string]string{}
	for k, d := range preferenceDefaults {
		opts[k] = s.Store.GetSetting(k, d)
	}
	if app.AutoRateEffective(s.Store.GetSetting) {
		opts["auto_rate"] = "1"
	} else {
		opts["auto_rate"] = "0"
	}
	var pending, failed int
	_ = s.Store.DB.QueryRow("SELECT count(*) FROM deliveries WHERE done=0").Scan(&pending)
	_ = s.Store.DB.QueryRow("SELECT count(*) FROM deliveries WHERE done=-1").Scan(&failed)
	rows, err := s.Store.DB.Query(`SELECT t.day,t.account_id,t.region,t.archived,t.runtime,t.observed,t.stopped,CASE WHEN substr(t.day,9)='01' THEN t.total WHEN t.total>=p.total THEN t.total-p.total END,t.total FROM history_days t LEFT JOIN history_days p ON p.account_id=t.account_id AND p.day=date(t.day,'-1 day') WHERE t.day>=? ORDER BY t.day DESC,t.account_id`, from)
	if err != nil {
		s.error(w, 500, "历史读取失败")
		return
	}
	traffic := []map[string]any{}
	for rows.Next() {
		var day, region string
		var id, archived, run, obs, stopped int64
		var gb, total *float64
		if rows.Scan(&day, &id, &region, &archived, &run, &obs, &stopped, &gb, &total) != nil {
			rows.Close()
			s.error(w, 500, "用量记录异常")
			return
		}
		traffic = append(traffic, map[string]any{"day": day, "node": id, "region": region, "archived": archived, "runtime": run, "observed": obs, "stopped": stopped, "gb": gb, "total": total})
	}
	rows.Close()
	costs := []map[string]any{}
	rows, err = s.Store.DB.Query("SELECT day,owner,currency,cost,details,COALESCE(updated,0) FROM cost_days WHERE day>=? ORDER BY day DESC,owner", from)
	if err != nil {
		s.error(w, 500, "费用历史不可用")
		return
	}
	for rows.Next() {
		var day, owner, code, raw string
		var amount float64
		var updatedAt int64
		if rows.Scan(&day, &owner, &code, &amount, &raw, &updatedAt) == nil {
			parts := map[string]float64{}
			_ = json.Unmarshal([]byte(raw), &parts)
			if parts == nil {
				parts = map[string]float64{}
			}
			costs = append(costs, map[string]any{"day": day, "owner": owner, "currency": code, "amount": amount, "parts": parts, "updatedAt": updatedAt})
		}
	}
	rows.Close()

	s.json(w, 200, map[string]any{"options": opts, "rate": s.fx(), "costs": costs, "traffic": traffic, "pending": pending, "failed": failed, "lastRun": s.Store.LastRun(), "good": s.Store.GetSetting("cycle_good", "0"), "bad": s.Store.GetSetting("cycle_bad", "-1")})
}
