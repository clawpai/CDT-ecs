package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/notify"
)

// --- One-Click EIP Replacement Wizard ---

func (s *Server) previewEIPReplace(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], number(r.URL.Query().Get("accountId"), 0)))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "请选择实例")
		return
	}
	res, err := s.helperWorker().PreviewEIPReplacement(r.Context(), id)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": res})
}

func (s *Server) startEIPReplace(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "请选择实例")
		return
	}
	keepOld := truthy(data["keepOld"])
	confirmToken := stringValue(data["confirmToken"])
	syncMode := truthy(data["sync"])
	hw := s.helperWorker()
	task, err := hw.StartEIPReplacement(rctx(), id, keepOld, confirmToken, syncMode)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": task})
}

func (s *Server) getEIPReplace(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], number(r.URL.Query().Get("accountId"), 0)))
	if id <= 0 {
		list, err := s.Store.ListActiveOrKeptEIPReplacements()
		if err != nil {
			s.error(w, http.StatusInternalServerError, "读取换 IP 任务失败")
			return
		}
		s.json(w, http.StatusOK, map[string]any{"success": true, "data": list})
		return
	}
	task, _, err := s.Store.GetLatestEIPReplacement(id)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取换 IP 状态失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": task})
}

func (s *Server) rollbackEIPReplace(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	syncMode := truthy(data["sync"])
	hw := s.helperWorker()
	task, err := hw.RollbackEIPReplacement(rctx(), id, syncMode)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": task})
}

func (s *Server) retryEIPReplace(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	syncMode := truthy(data["sync"])
	hw := s.helperWorker()
	task, err := hw.RetryEIPReplacement(rctx(), id, syncMode)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": task})
}

func (s *Server) releaseOldEIP(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	syncMode := truthy(data["sync"])
	hw := s.helperWorker()
	task, err := hw.ReleaseRetainedOldEIP(rctx(), id, syncMode)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": task})
}

// --- Per-Instance Keepalive, Preferred Stop Mode & Reorder ---

func (s *Server) getKeepalives(w http.ResponseWriter) {
	rules, err := s.Store.ListKeepalives()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取单机保活配置失败")
		return
	}
	accounts, _ := s.Store.LoadAccounts(false)
	groups, _ := s.Store.ListRotationGroups()
	owners := app.ComputeInstanceOwners(accounts, groups, rules, s.Store.GetSetting("keep_alive", "0") == "1")
	list := make([]app.KeepaliveRule, 0, len(rules))
	for _, r := range rules {
		if own, ok := owners[r.AccountID]; ok && own.Kind != "keepalive" && own.Kind != "free" && own.GroupEnabled {
			r.YieldedTo = own.Label + " · " + own.GroupName
		}
		list = append(list, r)
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": list, "owners": owners})
}

func (s *Server) saveKeepalive(w http.ResponseWriter, data map[string]any) {
	raw, _ := json.Marshal(data)
	var rule app.KeepaliveRule
	if err := json.Unmarshal(raw, &rule); err != nil {
		s.error(w, http.StatusBadRequest, "单机保活参数无效")
		return
	}
	modeRaw, hasMode := data["preferredStopMode"]
	var preferredStopMode string
	if hasMode {
		preferredStopMode = strings.TrimSpace(stringValue(modeRaw))
		switch preferredStopMode {
		case "", "StopCharging", "KeepCharging":
		default:
			s.error(w, http.StatusBadRequest, "无效的停机模式: "+preferredStopMode)
			return
		}
	}
	saved, err := s.Store.SaveKeepalive(rule)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	if hasMode {
		if err := s.Store.SetPreferredStopMode(rule.AccountID, preferredStopMode); err != nil {
			s.error(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": saved})
}

func (s *Server) deleteKeepalive(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	if err := s.Store.DeleteKeepalive(id); err != nil {
		s.error(w, http.StatusInternalServerError, "移除单机保活配置失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) setPreferredStopMode(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "实例 ID 无效")
		return
	}
	mode := stringValue(data["preferredStopMode"])
	if err := s.Store.SetPreferredStopMode(id, mode); err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "preferredStopMode": mode})
}

func (s *Server) reorderInstances(w http.ResponseWriter, data map[string]any) {
	ids := parseInt64Slice(data["ids"])
	if len(ids) == 0 {
		s.error(w, http.StatusBadRequest, "排序列表不能为空")
		return
	}
	if err := s.Store.ReorderAccounts(ids); err != nil {
		s.error(w, http.StatusInternalServerError, "保存实例排序失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

// --- Immediate Balance Evaluation ---

func (s *Server) balanceRotationGroup(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	note, err := s.helperWorker().BalanceRotationNow(rctx(), id)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": note})
}

// --- Explicit Multi-Record DNS Management ---

func (s *Server) getDNSRecords(w http.ResponseWriter) {
	list, err := s.Store.ListDNSRecords()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取 DNS 域名绑定列表失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": list, "domain": s.Store.GetSetting("ddns_domain", ""), "provider": fallback(s.Store.GetSetting("ddns_provider", ""), "cloudflare")})
}

func (s *Server) saveDNSRecord(w http.ResponseWriter, data map[string]any) {
	raw, _ := json.Marshal(data)
	var rec app.DNSRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		s.error(w, http.StatusBadRequest, "DNS 记录参数无效")
		return
	}
	if rawNote, hasNote := data["note"]; hasNote {
		rec.Note = app.TruncateRunes(stringValue(rawNote), 120)
	} else if rec.ID > 0 {
		if existing, err := s.Store.GetDNSRecord(rec.ID); err == nil && existing != nil {
			rec.Note = existing.Note
		}
	}
	saved, err := s.Store.SaveDNSRecord(rec)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	var syncWarn string
	if saved.TargetKind != "" && saved.TargetID > 0 {
		if updated, sErr := s.helperWorker().SyncDNSRecordByID(rctx(), saved.ID, true); sErr != nil {
			syncWarn = sErr.Error()
			if updated != nil {
				saved = updated
			}
		} else if updated != nil {
			saved = updated
		}
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": saved, "warning": syncWarn})
}

func (s *Server) bindDNSRecord(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	targetKind := strings.TrimSpace(stringValue(data["targetKind"]))
	targetID := int64(number(data["targetId"], 0))
	saved, err := s.Store.BindDNSRecord(id, targetKind, targetID)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	var syncWarn string
	if saved.TargetKind != "" && saved.TargetID > 0 {
		if updated, sErr := s.helperWorker().SyncDNSRecordByID(rctx(), saved.ID, true); sErr != nil {
			syncWarn = sErr.Error()
			if updated != nil {
				saved = updated
			}
		} else if updated != nil {
			saved = updated
		}
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": saved, "warning": syncWarn})
}

func (s *Server) deleteDNSRecord(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	if err := s.Store.DeleteDNSRecord(id); err != nil {
		s.error(w, http.StatusInternalServerError, "删除 DNS 记录失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) reorderDNSRecords(w http.ResponseWriter, data map[string]any) {
	ids := parseInt64Slice(data["ids"])
	if len(ids) == 0 {
		s.error(w, http.StatusBadRequest, "排序列表不能为空")
		return
	}
	if err := s.Store.ReorderDNSRecords(ids); err != nil {
		s.error(w, http.StatusInternalServerError, "保存域名排序失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) syncDNSRecord(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	updated, err := s.helperWorker().SyncDNSRecordByID(rctx(), id, true)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": updated, "message": "解析已校验并同步"})
}

func (s *Server) syncAllDNSRecords(w http.ResponseWriter) {
	count, err := s.helperWorker().SyncAllDNSRecords(rctx(), true)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "synced": count, "message": "已完成全部绑定域名的解析同步"})
}

func (s *Server) verifyDNSRecord(w http.ResponseWriter, r *http.Request, data map[string]any) {
	domain := strings.TrimSpace(stringValue(data["domain"]))
	proxied := truthy(data["proxied"])
	var expectedIPs []string
	if rawIPs, ok := data["expectedIps"].([]any); ok {
		for _, v := range rawIPs {
			if ip := strings.TrimSpace(stringValue(v)); ip != "" {
				expectedIPs = append(expectedIPs, ip)
			}
		}
	}
	if id := int64(number(data["id"], 0)); id > 0 {
		recs, err := s.Store.ListDNSRecords()
		if err == nil {
			for _, rec := range recs {
				if rec.ID == id {
					domain = rec.Record
					proxied = rec.Proxied
					if len(expectedIPs) == 0 && strings.TrimSpace(rec.LastIP) != "" {
						for _, part := range strings.Split(rec.LastIP, ",") {
							if ip := strings.TrimSpace(part); ip != "" {
								expectedIPs = append(expectedIPs, ip)
							}
						}
					}
					break
				}
			}
		}
	}
	if domain == "" {
		s.error(w, http.StatusBadRequest, "缺少待校验的域名")
		return
	}
	vCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := notify.VerifyDNSOverDoH(vCtx, domain, expectedIPs, proxied)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": res})
}

// --- Manual Full Monitor Patrol Trigger ---

func (s *Server) runMonitorNow(w http.ResponseWriter) {
	s.helperWorker().TriggerMonitorNow()
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": "已唤醒后台巡检引擎立即执行"})
}

func parseInt64Slice(raw any) []int64 {
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	if len(arr) > 1000 {
		arr = arr[:1000]
	}
	out := make([]int64, 0, len(arr))
	for _, item := range arr {
		id := int64(number(item, 0))
		if id > 0 {
			out = append(out, id)
		}
	}
	return out
}
