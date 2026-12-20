package worker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
)

// TelegramControl polls only while the feature is configured. An unconfigured
// installation sleeps between checks, so the optional worker cannot spin at
// 100% CPU before the first setup.
func (w *Worker) TelegramControl(ctx context.Context) {
	for {
		if !w.telegramConfigured() {
			if !sleepContext(ctx, 30*time.Second) {
				return
			}
			continue
		}
		client, err := w.telegramClient()
		if err != nil {
			w.Store.AddLog("error", "Telegram 控制客户端初始化失败: "+err.Error())
			if !sleepContext(ctx, 30*time.Second) {
				return
			}
			continue
		}
		offset := w.telegramOffset(w.telegramToken())
		updates, err := client.GetUpdates(ctx, offset+1)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			w.Store.AddLog("error", "Telegram 控制拉取消息失败: "+err.Error())
			if !sleepContext(ctx, 5*time.Second) {
				return
			}
			continue
		}
		_ = w.Store.CleanupTelegramActionTokens()
		for _, update := range updates {
			if id := int64(numberValue(update["update_id"])); id > 0 {
				// Advance before handling so a restart cannot repeat a destructive
				// callback after the Bot API has delivered it once.
				_ = w.Store.SetTelegramState("last_update_id", strconv.FormatInt(id, 10))
			}
			if err := w.handleTelegramUpdate(ctx, client, update); err != nil {
				w.Store.AddLog("error", "Telegram 控制指令处理失败: "+err.Error())
			}
		}
	}
}

func (w *Worker) telegramOffset(token string) int64 {
	fingerprint := telegramTokenFingerprint(token)
	if w.Store.GetTelegramState("token_fingerprint", "") != fingerprint {
		// Update IDs are scoped to a bot. Never reuse an offset from a previous
		// token, otherwise a newly configured bot can skip all incoming messages.
		_ = w.Store.SetTelegramState("token_fingerprint", fingerprint)
		_ = w.Store.SetTelegramState("last_update_id", "0")
		return 0
	}
	offset, _ := strconv.ParseInt(w.Store.GetTelegramState("last_update_id", "0"), 10, 64)
	return offset
}

func telegramTokenFingerprint(token string) string {
	// Include the parser version so upgrades that change update handling get a
	// clean polling offset once instead of silently losing new messages.
	sum := sha256.Sum256([]byte("v2:" + strings.TrimSpace(token)))
	return fmt.Sprintf("%x", sum[:])
}

func (w *Worker) telegramConfigured() bool {
	settings := w.Store.Settings()
	return telegramSettingEnabled(settings["notify_tg_enabled"]) && strings.TrimSpace(settings["notify_tg_chat_id"]) != "" && strings.TrimSpace(w.telegramToken()) != ""
}

func telegramSettingEnabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func (w *Worker) telegramToken() string {
	value, _ := w.Store.OpenSecret(w.Store.GetSetting("notify_tg_token", ""))
	return value
}

func (w *Worker) telegramClient() (*notify.TelegramClient, error) {
	settings := w.Store.Settings()
	proxyPass, _ := w.Store.OpenSecret(settings["notify_tg_proxy_pass"])
	return notify.NewTelegramClient(w.telegramToken(), settings["notify_tg_proxy_type"], settings["notify_tg_proxy_url"], settings["notify_tg_proxy_ip"], settings["notify_tg_proxy_port"], settings["notify_tg_proxy_user"], proxyPass)
}

func (w *Worker) handleTelegramUpdate(ctx context.Context, client *notify.TelegramClient, update map[string]any) error {
	if callback, ok := update["callback_query"].(map[string]any); ok {
		return w.handleTelegramCallback(ctx, client, callback)
	}
	if message, ok := update["message"].(map[string]any); ok {
		return w.handleTelegramMessage(ctx, client, message)
	}
	return nil
}

func (w *Worker) handleTelegramMessage(ctx context.Context, client *notify.TelegramClient, message map[string]any) error {
	chatID := stringValue(messageMap(message, "chat", "id"))
	userID := stringValue(messageMap(message, "from", "id"))
	if !w.telegramAllowed(chatID, userID) {
		return nil
	}
	text := strings.TrimSpace(stringValue(message["text"]))
	command := ""
	if text == "" {
		command = ""
	} else {
		command = strings.ToLower(strings.TrimSpace(strings.Split(strings.Fields(text)[0], "@")[0]))
	}
	var body string
	var keyboard any
	switch command {
	case "/status", "状态":
		body, keyboard = w.telegramStatus(), w.statusKeyboard()
	case "/fx", "汇率":
		body, keyboard = w.telegramFX(ctx), fxKeyboard()
	case "/traffic", "流量":
		body, keyboard = w.telegramTraffic(ctx), trafficKeyboard()
	case "/instances", "实例":
		body, keyboard = w.telegramInstances(1), w.instancesKeyboard(1)
	case "/rotations", "编排", "轮换":
		body, keyboard = w.telegramRotations(), w.rotationsKeyboard()
	case "/billing", "账单", "费用":
		body, keyboard = w.telegramBilling(), billingKeyboard()
	case "/orphans", "体检", "清理":
		body, keyboard = w.telegramOrphans(ctx, userID, chatID)
	case "/probe", "探针":
		body, keyboard = w.telegramProbes(), w.probesKeyboard()
	default:
		body, keyboard = w.telegramHome(), w.mainKeyboard()
	}
	return w.sendTelegramMessageWithMarkup(ctx, client, chatID, body, keyboard)
}

func (w *Worker) sendTelegramMessageWithMarkup(ctx context.Context, client *notify.TelegramClient, chatID, text string, markup any) error {
	return client.SendMessage(ctx, chatID, text, markup)
}

func (w *Worker) answerCallbackQuery(ctx context.Context, client *notify.TelegramClient, callbackID, text string) error {
	return client.AnswerCallback(ctx, callbackID, text)
}

func (w *Worker) handleTelegramCallback(ctx context.Context, client *notify.TelegramClient, callback map[string]any) error {
	message, _ := callback["message"].(map[string]any)
	chatID := stringValue(messageMap(message, "chat", "id"))
	userID := stringValue(messageMap(callback, "from", "id"))
	callbackID := stringValue(callback["id"])
	if !w.telegramAllowed(chatID, userID) {
		return w.answerCallbackQuery(ctx, client, callbackID, "没有权限执行该操作")
	}
	rawData := strings.TrimSpace(stringValue(callback["data"]))
	data := strings.Split(rawData, ":")
	messageID := strconv.FormatInt(int64(numberValue(message["message_id"])), 10)
	edit := func(body string, keyboard any) error {
		if messageID != "" && messageID != "0" {
			if err := client.EditMessage(ctx, chatID, messageID, body, keyboard); err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
					return nil
				}
				return w.sendTelegramMessageWithMarkup(ctx, client, chatID, body, keyboard)
			}
			return nil
		}
		return w.sendTelegramMessageWithMarkup(ctx, client, chatID, body, keyboard)
	}
	if handled, err := w.handleTelegramInteractiveCallback(ctx, client, chatID, userID, callbackID, rawData, data, edit); handled {
		return err
	}
	if len(data) < 2 || data[0] != "m" {
		return w.answerCallbackQuery(ctx, client, callbackID, "")
	}
	action := data[1]
	answer := ""
	if action == "traffic" || action == "listrefresh" || action == "refreshall" || action == "refresh" || action == "start" || action == "stop" || action == "reboot" || action == "confirm" || action == "rotact" || action == "recover" || action == "billingrefresh" || action == "orphans" || action == "orphanclean" || action == "probecal" || action == "eiprel" || action == "eiprb" || action == "swapeip" {
		answer = "正在处理..."
	}
	_ = w.answerCallbackQuery(ctx, client, callbackID, answer)
	switch action {
	case "home":
		return edit(w.telegramHome(), w.mainKeyboard())
	case "help":
		return edit("📘 使用说明\n\n支持命令：\n/status · 查看实时状态总览与快捷停机/换 EIP 按钮\n/fx · 查询实时 USD/CNY 参考汇率与官方来源\n/traffic · 查看账号流量总览\n/instances · 管理与启停实例（含保留旧 EIP 释放/回退）\n/rotations · 查看编排组与一键换班/预算评估\n/billing · 查看余额、本月消费与账单明细\n/orphans · 扫描云端闲置 EIP/云盘/快照及高费流量陷阱\n/probe · 查看本地 15s 探针流量与主机 CPU/内存及一键校准\n\n危险操作均需二次确认，保障云端资源安全。", w.mainKeyboard())
	case "orphans":
		body, kb := w.telegramOrphans(ctx, userID, chatID)
		return edit(body, kb)
	case "orphanask":
		if len(data) < 3 {
			return edit("⏱️ 清理请求已失效，请重新扫描。", w.mainKeyboard())
		}
		record, err := w.Store.UseTelegramActionToken(data[2], userID, chatID)
		if err != nil || record == nil || record.Action != "orphan_ask" {
			return edit("⏱️ 扫描条目已过期，请点击重新扫描。", map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🔍 重新扫描", "callback_data": "m:orphans"}, {"text": "🏠 主菜单", "callback_data": "m:home"}}}})
		}
		var req OrphanCleanupRequest
		if json.Unmarshal([]byte(record.Payload), &req) != nil {
			return edit("❌ 清理参数无效。", w.mainKeyboard())
		}
		confirmTok := randomActionToken()
		ttl := w.telegramConfirmTTL()
		_ = w.Store.CreateTelegramActionToken(confirmTok, userID, chatID, "orphan_clean", req.AccountID, record.Payload, ttl)
		body := fmt.Sprintf("⚠️ 二次确认清理云端闲置资源？\n\n类型：%s\n资源 ID：%s\n区域：%s\n\n操作将实时核对云端状态后执行，清理后不可撤销。请在 %d 秒内确认。", req.Kind, req.ResourceID, req.RegionID, int(ttl/time.Second))
		kb := map[string]any{"inline_keyboard": [][]map[string]string{
			{{"text": "⚠️ 确认安全清理", "callback_data": "m:orphanclean:" + confirmTok}, {"text": "取消", "callback_data": "m:cancel:" + confirmTok}},
			{{"text": "🔍 返回体检", "callback_data": "m:orphans"}},
		}}
		return edit(body, kb)
	case "orphanclean":
		if len(data) < 3 {
			return edit("⏱️ 清理确认已过期，请重新扫描。", w.mainKeyboard())
		}
		record, err := w.Store.UseTelegramActionToken(data[2], userID, chatID)
		if err != nil || record == nil || record.Action != "orphan_clean" {
			return edit("⏱️ 清理确认已失效或已执行。", map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🔍 重新扫描", "callback_data": "m:orphans"}, {"text": "🏠 主菜单", "callback_data": "m:home"}}}})
		}
		var req OrphanCleanupRequest
		if json.Unmarshal([]byte(record.Payload), &req) != nil {
			return edit("❌ 清理参数损坏。", w.mainKeyboard())
		}
		msg, cErr := CleanupOrphanResource(ctx, w.Store, w.Cloud, w.CloudFactory, req)
		if cErr != nil {
			return edit("❌ 清理失败："+cErr.Error(), map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🔍 重新扫描", "callback_data": "m:orphans"}, {"text": "🏠 主菜单", "callback_data": "m:home"}}}})
		}
		return edit("✅ "+msg, map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🔍 重新扫描", "callback_data": "m:orphans"}, {"text": "🏠 主菜单", "callback_data": "m:home"}}}})
	case "probes":
		return edit(w.telegramProbes(), w.probesKeyboard())
	case "probecal":
		id := int64AtDefault(data, 2, 0)
		if id <= 0 {
			return edit("❌ 无效的探针实例 ID。", w.probesKeyboard())
		}
		acc, err := w.Store.Account(id, false)
		if err != nil || acc == nil {
			return edit("❌ 实例不存在。", w.probesKeyboard())
		}
		month := app.BillingNow(time.Now()).Format("2006-01")
		applied, effectiveGB, err := w.Store.ManualCalibrateProbe(acc.ID, month, acc.TrafficUsed*(1<<30), false)
		if err != nil {
			return edit("❌ 校准失败："+err.Error(), w.probesKeyboard())
		}
		if !applied {
			return edit(fmt.Sprintf("ℹ️ %s 探针当前读数 (%.2f GB) 已不低于云端记录 (%.2f GB)，无需上调。\n\n%s", instanceDisplayName(*acc), effectiveGB, acc.TrafficUsed, w.telegramProbes()), w.probesKeyboard())
		}
		return edit(fmt.Sprintf("✅ 已将 %s 探针基准对齐至云端当前 %.2f GB。\n\n%s", instanceDisplayName(*acc), acc.TrafficUsed, w.telegramProbes()), w.probesKeyboard())
	case "eiprel":
		id := int64AtDefault(data, 2, 0)
		page := maxInt(1, intValueAt(data, 3))
		if id <= 0 {
			return edit("❌ 无效的实例 ID。", w.mainKeyboard())
		}
		if _, err := w.ReleaseRetainedOldEIP(ctx, id, false); err != nil {
			return edit("❌ 释放旧 EIP 失败："+err.Error(), w.instanceKeyboard(id, page))
		}
		return edit("✅ 已提交释放保留旧 EIP 任务，稍后将完成释放。\n\n"+w.telegramInstance(id), w.instanceKeyboard(id, page))
	case "eiprb":
		id := int64AtDefault(data, 2, 0)
		page := maxInt(1, intValueAt(data, 3))
		if id <= 0 {
			return edit("❌ 无效的实例 ID。", w.mainKeyboard())
		}
		if _, err := w.RollbackEIPReplacement(ctx, id, false); err != nil {
			return edit("❌ 回退旧 EIP 失败："+err.Error(), w.instanceKeyboard(id, page))
		}
		return edit("✅ 已提交一键回退至旧 EIP 任务，稍后自动恢复绑定与 DNS。\n\n"+w.telegramInstance(id), w.instanceKeyboard(id, page))
	case "swapeip":
		if len(data) < 3 {
			return edit("⏱️ 换 IP 确认已失效。", w.mainKeyboard())
		}
		record, err := w.Store.UseTelegramActionToken(data[2], userID, chatID)
		if err != nil || record == nil || record.Action != "swap_eip" {
			return edit("⏱️ 该换 IP 确认已过期或已执行。", w.mainKeyboard())
		}
		prev, pErr := w.PreviewEIPReplacement(ctx, record.AccountID)
		if pErr != nil || prev == nil || !prev.CanReplace {
			reason := ""
			if pErr != nil {
				reason = pErr.Error()
			} else if prev != nil {
				reason = prev.BlockReason
			}
			return edit("❌ 换 IP 预检未通过："+reason, w.mainKeyboard())
		}
		if _, sErr := w.StartEIPReplacement(ctx, record.AccountID, true, prev.ConfirmToken, false); sErr != nil {
			return edit("❌ 发起换 IP 失败："+sErr.Error(), w.mainKeyboard())
		}
		return edit("✅ 已发起无损更换新 EIP 任务（已启用保留旧 IP，可在实例详情中随时回退或释放）。", w.instanceKeyboard(record.AccountID, 1))
	case "rotations":
		return edit(w.telegramRotations(), w.rotationsKeyboard())
	case "rotact":
		gid := int64AtDefault(data, 2, 0)
		if gid <= 0 {
			return edit("❌ 无效的编排组 ID。", w.rotationsKeyboard())
		}
		if rg, gErr := w.Store.GetRotationGroup(gid); gErr != nil || rg == nil {
			return edit("❌ 编排组不存在。", w.rotationsKeyboard())
		} else if !rg.Enabled {
			return edit("⏸️ 该编排组已暂停，请先在控制台启用后再触发。", w.rotationsKeyboard())
		}
		mode := ""
		if len(data) >= 4 {
			mode = data[3]
		}
		var msg string
		var rErr error
		switch mode {
		case "balance":
			msg, rErr = w.BalanceRotationNow(ctx, gid)
		case "budget":
			msg, rErr = w.EvaluateBudgetRotationNow(ctx, gid)
		default:
			msg, rErr = w.SwitchRotationNow(ctx, gid)
		}
		if rErr != nil {
			return edit("❌ 编排执行失败："+rErr.Error()+"\n\n"+w.telegramRotations(), w.rotationsKeyboard())
		}
		return edit("✅ "+msg+"\n\n"+w.telegramRotations(), w.rotationsKeyboard())
	case "billing":
		return edit(w.telegramBilling(), billingKeyboard())
	case "billingrefresh":
		if _, err := w.RefreshGroupBillingNow(ctx, ""); err != nil {
			return edit("⚠️ 刷新账单部分失败："+err.Error()+"\n\n"+w.telegramBilling(), billingKeyboard())
		}
		return edit("✅ 账单已刷新\n\n"+w.telegramBilling(), billingKeyboard())
	case "recover":
		id := int64AtDefault(data, 2, 0)
		page := maxInt(1, intValueAt(data, 3))
		if id <= 0 {
			return edit("❌ 无效的实例 ID。", w.mainKeyboard())
		}
		if w.DryRun() {
			return edit("❌ 当前处于模拟演练模式，暂不解除软熔断。", w.instanceKeyboard(id, page))
		}
		w.Store.ActionMu.Lock()
		a, err := w.Store.Account(id, false)
		if err != nil {
			w.Store.ActionMu.Unlock()
			return edit("❌ 实例不存在。", w.mainKeyboard())
		}
		if a.CloudPresence == "missing" || a.InstanceStatus == "Releasing" || w.Store.AccountHasCriticalEIPSwitch(a.ID) {
			w.Store.ActionMu.Unlock()
			return edit("❌ 实例当前处于缺失、释放或换 IP 锁定状态，暂不支持解除软熔断。", w.instanceKeyboard(id, page))
		}
		cli := w.clientForAccount(*a)
		if cli == nil {
			w.Store.ActionMu.Unlock()
			return edit("❌ 云客户端未配置，暂无法解除软熔断。", w.instanceKeyboard(id, page))
		}
		recErr := RecoverSoftBreaker(ctx, w.Store, cli, a)
		w.Store.ActionMu.Unlock()
		if recErr != nil {
			return edit("❌ 解除软熔断失败："+recErr.Error(), w.instanceKeyboard(id, page))
		}
		return edit("✅ 已解除软熔断并恢复网络。\n\n"+w.telegramInstance(id), w.instanceKeyboard(id, page))
	case "traffic":
		if err := w.refreshAllTelegramData(ctx); err != nil {
			w.Store.AddLog("warning", "Telegram 刷新流量失败: "+err.Error())
		}
		return edit(w.telegramTraffic(ctx), trafficKeyboard())
	case "refreshall":
		if err := w.refreshAllTelegramData(ctx); err != nil {
			w.Store.AddLog("warning", "Telegram 刷新数据失败: "+err.Error())
		}
		return edit(w.telegramHome(), w.mainKeyboard())
	case "list":
		return edit(w.telegramInstances(maxInt(1, intValueAt(data, 2))), w.instancesKeyboard(maxInt(1, intValueAt(data, 2))))
	case "listrefresh":
		if err := w.refreshAllTelegramData(ctx); err != nil {
			w.Store.AddLog("warning", "Telegram 刷新实例失败: "+err.Error())
		}
		page := maxInt(1, intValueAt(data, 2))
		return edit(w.telegramInstances(page), w.instancesKeyboard(page))
	case "inst":
		id := int64AtDefault(data, 2, 0)
		if id <= 0 {
			return edit("❌ 无效的实例 ID。", w.mainKeyboard())
		}
		return edit(w.telegramInstance(id), w.instanceKeyboard(id, maxInt(1, intValueAt(data, 3))))
	case "refresh":
		id := int64AtDefault(data, 2, 0)
		page := maxInt(1, intValueAt(data, 3))
		if id <= 0 {
			return edit("❌ 无效的实例 ID。", w.mainKeyboard())
		}
		if err := w.refreshTelegramAccount(ctx, id); err != nil {
			return edit("❌ 刷新失败："+err.Error(), w.instanceKeyboard(id, page))
		}
		return edit(w.telegramInstance(id), w.instanceKeyboard(id, page))
	case "start", "stop", "reboot":
		id := int64AtDefault(data, 2, 0)
		page := maxInt(1, intValueAt(data, 3))
		if id <= 0 {
			return edit("❌ 无效的实例 ID。", w.mainKeyboard())
		}
		if err := w.controlTelegramAccount(ctx, id, action); err != nil {
			return edit("❌ "+actionLabel(action)+"失败："+err.Error(), w.instanceKeyboard(id, page))
		}
		return edit("✅ "+actionLabel(action)+"指令已提交。", w.instanceKeyboard(id, page))
	case "release":
		id := int64AtDefault(data, 2, 0)
		page := maxInt(1, intValueAt(data, 3))
		if id <= 0 {
			return edit("❌ 无效的实例 ID。", w.mainKeyboard())
		}
		if _, err := w.Store.Account(id, false); err != nil {
			return edit("❌ 实例不存在或已被清理。", w.mainKeyboard())
		}
		token := randomActionToken()
		ttl := w.telegramConfirmTTL()
		if err := w.Store.CreateTelegramActionToken(token, userID, chatID, "release", id, "", ttl); err != nil {
			return err
		}
		return edit(w.telegramReleaseConfirm(id, ttl), releaseKeyboard(token, id, page))
	case "confirm":
		if len(data) < 3 {
			return edit("⏱️ 释放确认已失效，请重新发起释放。", w.mainKeyboard())
		}
		record, err := w.Store.UseTelegramActionToken(data[2], userID, chatID)
		if err != nil {
			return err
		}
		if record == nil || record.Action != "release" {
			return edit("⏱️ 释放确认已失效，请重新发起释放。", w.mainKeyboard())
		}
		if err := w.enqueueTelegramDelete(record.AccountID); err != nil {
			return edit("❌ 释放指令提交失败："+err.Error(), w.mainKeyboard())
		}
		return edit("🗑️ 释放指令已提交\n\n后台队列会继续回收 ECS、EIP 和 DDNS。", w.mainKeyboard())
	case "cancel":
		msg := "已取消操作。"
		if len(data) >= 3 {
			if rec, _ := w.Store.UseTelegramActionToken(data[2], userID, chatID); rec != nil {
				switch rec.Action {
				case "release":
					msg = "已取消释放操作。"
				case "orphan_clean", "orphan_ask":
					msg = "已取消清理操作。"
				case "swap_eip":
					msg = "已取消更换 EIP 操作。"
				}
			}
		}
		return edit(msg, w.mainKeyboard())
	default:
		return nil
	}
}

func (w *Worker) telegramAllowed(chatID, userID string) bool {
	configured := strings.TrimSpace(w.Store.GetSetting("notify_tg_chat_id", ""))
	if configured == "" || chatID != configured {
		return false
	}
	allowed := splitIDs(w.Store.GetSetting("notify_tg_allowed_user_ids", ""))
	if len(allowed) > 0 {
		for _, id := range allowed {
			if id == userID {
				return true
			}
		}
		return false
	}
	return chatID != "" && !strings.HasPrefix(chatID, "-") && chatID == userID
}

func (w *Worker) telegramHome() string {
	groups, _ := w.Store.LoadGroups()
	accounts, _ := w.Store.LoadAccounts(false)
	running, starting, stopped, other := 0, 0, 0, 0
	for _, account := range accounts {
		switch account.InstanceStatus {
		case "Running":
			running++
		case "Starting", "Stopping", "Releasing":
			starting++
		case "Stopped":
			stopped++
		default:
			other++
		}
	}

	lines := []string{
		"🛡️ ECS 控制台",
		"",
		fmt.Sprintf("资源总览  ·  %d 个账号  ·  %d 台实例", len(groups), len(accounts)),
		fmt.Sprintf("🟢 运行 %d    ⏸️ 停止 %d    🔄 处理中 %d", running, stopped, starting),
	}
	if other > 0 {
		lines = append(lines, fmt.Sprintf("⚪ 待确认/未知 %d", other))
	}
	if repls, err := w.Store.ListActiveOrKeptEIPReplacements(); err == nil {
		keptCount := 0
		for _, r := range repls {
			if r.State == "old_kept" {
				keptCount++
			}
		}
		if keptCount > 0 {
			lines = append(lines, fmt.Sprintf("⚠️ 当前有 %d 个保留中的旧 EIP 待释放/回退（请进入对应实例处理避免占压费）", keptCount))
		}
	}
	lines = append(lines, "", "选择要进入的区域：")
	return strings.Join(lines, "\n")
}

func (w *Worker) telegramTraffic(ctx context.Context) string {
	groups, _ := w.Store.LoadGroups()
	accounts, _ := w.Store.LoadAccounts(false)
	instanceUsed, instanceAvailable := w.telegramInstanceTraffic(accounts, time.Now())
	cdtUsed := w.telegramCDTTraffic(ctx, groups, accounts, time.Now())
	if len(groups) == 0 {
		return "📊 账号概览\n\n暂无账号数据。"
	}
	threshold := numberValue(w.Store.GetSetting("traffic_threshold", "95"))
	lines := []string{"📊 账号概览"}
	for _, group := range groups {
		key := group.GroupKey
		if key == "" {
			key = group.AccessKeyID + "|" + group.RegionID
		}
		limit := w.Store.PoolLimit(app.Account{GroupKey: group.GroupKey, MaxTraffic: group.MaxTraffic})
		if limit <= 0 {
			limit = group.MaxTraffic
		}
		instanceTraffic := instanceUsed[key]
		cdtTraffic, hasCDT := cdtUsed[key]
		percentTraffic := instanceTraffic
		if hasCDT && cdtTraffic > percentTraffic {
			percentTraffic = cdtTraffic
		}
		percent := 0.0
		if limit > 0 {
			percent = percentTraffic / limit * 100
		}
		status := "正常"
		if percent >= 100 {
			status = "已超量"
		} else if percent >= threshold {
			status = "接近阈值"
		}
		cdtLine := "📡 CDT 流量：暂不可用"
		if hasCDT {
			cdtLine = fmt.Sprintf("📡 CDT 流量：%.2f GB / %.2f GB", cdtTraffic, limit)
		}
		instanceLine := "🖥️ 实例流量：暂不可用"
		if instanceAvailable[key] {
			instanceLine = fmt.Sprintf("🖥️ 实例流量：%.2f GB / %.2f GB", instanceTraffic, limit)
		}
		lines = append(lines, "", "👤 "+firstNonEmpty(group.Remark, "未命名账号"), "📍 "+group.RegionID, cdtLine, instanceLine, fmt.Sprintf("📈 使用率：%.0f%%（取两者较高值）", percent), statusIconForTraffic(status)+" "+status)
		if w.Store.GetSetting("enable_billing", "0") == "1" {
			scopeKey := app.BillingScopeKey(group.AccessKeyID, group.SiteType)
			cycle := app.BillingNow(time.Now()).Format("2006-01")
			defaultCurr := map[bool]string{true: "USD", false: "CNY"}[app.NormalizeSiteType(group.SiteType) == "international"]
			balText := "--"
			costText := "--"
			hasBal, hasCost := false, false
			if cached, ok := w.Store.GetSharedBillingCache(scopeKey, "balance", "", 24*time.Hour); ok && cached["balance"] != nil {
				balCurrency := firstNonEmpty(stringValue(cached["currency"]), defaultCurr)
				balText = fmt.Sprintf("%.2f %s", numberValue(cached["balance"]), balCurrency)
				hasBal = true
			}
			if cached, ok := w.Store.GetSharedBillingCache(scopeKey, "bill_overview", cycle, 24*time.Hour); ok && ValidBillingOverviewCache(cached, group.SiteType) {
				costCurrency := firstNonEmpty(stringValue(cached["cost_currency"]), stringValue(cached["currency"]), defaultCurr)
				costText = fmt.Sprintf("%.3f %s", numberValue(cached["monthly_cost"]), costCurrency)
				hasCost = true
			}
			if hasBal || hasCost {
				lines = append(lines, fmt.Sprintf("💰 余额：%s  ·  本月：%s", balText, costText))
			}
		}
	}
	return strings.Join(lines, "\n")
}

func (w *Worker) telegramCDTTraffic(ctx context.Context, groups []app.AccountGroup, accounts []app.Account, now time.Time) map[string]float64 {
	result := make(map[string]float64, len(groups))
	cycle := app.BillingNow(now).Format("2006-01")
	for _, group := range groups {
		key := group.GroupKey
		if key == "" {
			key = group.AccessKeyID + "|" + group.RegionID
		}
		var account *app.Account
		for i := range accounts {
			if accounts[i].CloudPresence != "missing" && (accounts[i].GroupKey == key || (accounts[i].AccessKeyID == group.AccessKeyID && accounts[i].RegionID == group.RegionID)) {
				account = &accounts[i]
				break
			}
		}
		cdtScope := group.PoolID()
		if cdtScope == "" && account != nil {
			cdtScope = w.Store.PoolKeyForAccount(*account)
		}
		if cdtScope != "" {
			if cached, ok := w.Store.GetSharedBillingCache(cdtScope, "cdt_traffic", cycle, 5*time.Minute); ok {
				if n, valid := cacheTraffic(cached); valid {
					result[key] = n
					continue
				}
			}
		}
		if account != nil {
			if cached, ok := w.Store.GetBillingCache(account.ID, "cdt_traffic", cycle, 5*time.Minute); ok {
				if n, valid := cacheTraffic(cached); valid {
					result[key] = n
					continue
				}
			}
		}
		var client cloud.Client
		if account != nil {
			client = w.clientForAccount(*account)
		} else if w.CloudFactory != nil && group.AccessKeyID != "" && group.AccessKeySecret != "" {
			client = w.CloudFactory(group)
		} else if w.Cloud != nil && group.AccessKeyID != "" {
			client = w.Cloud
		}
		if client == nil {
			continue
		}
		traffic, err := client.GetTraffic(ctx, group.RegionID)
		if err != nil || !validTraffic(traffic) {
			continue
		}
		result[key] = traffic
		if cdtScope != "" {
			_ = w.Store.SetSharedBillingCache(cdtScope, "cdt_traffic", cycle, map[string]any{"traffic": traffic})
		}
		if account != nil {
			_ = w.Store.SetBillingCache(account.ID, "cdt_traffic", cycle, map[string]any{"traffic": traffic})
		}
	}
	return result
}

func (w *Worker) telegramInstanceTraffic(accounts []app.Account, now time.Time) (map[string]float64, map[string]bool) {
	used := map[string]float64{}
	available := map[string]bool{}
	for _, account := range accounts {
		if account.CloudPresence == "missing" {
			continue
		}
		key := account.GroupKey
		if key == "" {
			key = account.AccessKeyID + "|" + account.RegionID
		}
		_, cycleKey := accountTrafficCycle(now, account.TrafficResetDay)
		traffic := account.TrafficUsed
		isAvailable := account.TrafficAPIStatus != "fallback_cdt"
		if account.TrafficAPIStatus == "fallback_cdt" && account.InstanceID != "" {
			if sample, err := w.Store.InstanceTrafficUsage(account.ID, account.InstanceID, cycleKey); err == nil && sample.LastSampleMS > 0 {
				traffic = sample.TrafficBytes / (1024 * 1024 * 1024)
				isAvailable = true
			} else {
				traffic = 0
			}
		}
		used[key] += traffic
		available[key] = available[key] || isAvailable
	}
	return used, available
}

func (w *Worker) telegramInstances(page int) string {
	accounts, _ := w.Store.LoadAccounts(false)
	if len(accounts) == 0 {
		return "🖥️ 实例管理\n\n暂无实例数据。"
	}
	pageSize := 6
	page, total := pageBounds(page, len(accounts), pageSize)
	running, starting, stopped, other := instanceStatusCounts(accounts)
	lines := []string{
		"🖥️ 实例管理",
		fmt.Sprintf("共 %d 台  ·  🟢 %d 运行  ·  ⏸️ %d 停止", len(accounts), running, stopped),
	}
	if starting+other > 0 {
		lines = append(lines, fmt.Sprintf("🔄 %d 台处理中/待同步", starting+other))
	}
	lines = append(lines, "", fmt.Sprintf("选择实例  ·  第 %d/%d 页", page, total))
	for _, account := range accounts[(page-1)*pageSize : minInt(page*pageSize, len(accounts))] {
		lines = append(lines, "", statusIcon(account.InstanceStatus)+" "+instanceDisplayName(account), "📍 "+firstNonEmpty(account.RegionID, "未知区域"), "📦 "+formatTraffic(account.TrafficUsed, account.MaxTraffic), "🌐 "+firstNonEmpty(account.PublicIP, "暂无公网 IP"))
	}
	return strings.Join(lines, "\n")
}

func (w *Worker) telegramInstance(id int64) string {
	a, err := w.Store.Account(id, false)
	if err != nil {
		return "🖥️ 实例不存在或已被清理。"
	}
	extra := ""
	if tags := app.SplitTags(a.CustomTags); len(tags) > 0 {
		extra += "\n🏷️ 标签：" + strings.Join(tags, " · ")
	}
	if note := strings.TrimSpace(a.CustomNote); note != "" {
		extra += "\n📝 备注：" + note
	}
	return fmt.Sprintf("🖥️ 实例详情\n\n%s\n%s %s  ·  %s\n\n🌐 公网 IP：%s\n⚙️ 规格：%s\n📦 实例流量：%s\n🆔 实例 ID：%s\n🕒 最后同步：%s%s", instanceDisplayName(*a), statusIcon(a.InstanceStatus), statusLabel(a.InstanceStatus), firstNonEmpty(a.RegionID, "未知区域"), firstNonEmpty(a.PublicIP, "暂无"), firstNonEmpty(a.InstanceType, "未知"), formatTraffic(a.TrafficUsed, a.MaxTraffic), firstNonEmpty(a.InstanceID, "未知"), telegramUpdatedAt(a.UpdatedAt), extra)
}

func (w *Worker) telegramReleaseConfirm(id int64, ttl time.Duration) string {
	return fmt.Sprintf("⚠️ 确认释放实例？\n\n%s\n\n释放后 ECS 将被删除，托管 EIP 和 DDNS 会同步清理，操作不可恢复。\n请在 %d 秒内确认。", w.telegramInstance(id), int(ttl/time.Second))
}

func (w *Worker) refreshTelegramAccount(ctx context.Context, id int64) error {
	a, err := w.Store.Account(id, false)
	if err != nil {
		return fmt.Errorf("实例不存在")
	}
	if a.CloudPresence == "missing" {
		return fmt.Errorf("云端实例不存在，正在等待全量对账确认")
	}
	client := w.clientForAccount(*a)
	if client == nil {
		return fmt.Errorf("云客户端未配置")
	}
	instance, err := client.DescribeInstance(ctx, a.RegionID, a.InstanceID)
	if err != nil {
		if cloud.IsNotFound(err) {
			if w.passive(a.ID, time.Now()) {
				return fmt.Errorf("云端未找到实例（当前处于模拟演练或维护模式，已保留本地记录）")
			}
			if purgeErr := w.purgeMissingAccount(ctx, *a); purgeErr != nil {
				return purgeErr
			}
			return fmt.Errorf("云端实例不存在，已从面板移除")
		}
		return err
	}
	a.InstanceStatus, a.PublicIP, a.PrivateIP, a.InstanceType, a.UpdatedAt, a.HealthStatus = instance.Status, instance.PublicIP, instance.PrivateIP, instance.InstanceType, time.Now().Unix(), "ok"
	if instance.PublicIPv6 != "" {
		a.PublicIPv6 = instance.PublicIPv6
	}
	if instance.InternetChargeType != "" {
		a.InternetChargeType = instance.InternetChargeType
	} else if instance.Charge != "" {
		a.InternetChargeType = instance.Charge
	}
	if a.PublicIPMode == "eip" && a.EIPAddress != "" && (instance.PublicIP == "" || a.SoftBreakerState == "eip_unbound") {
		a.PublicIP = a.EIPAddress
	}
	now := time.Now()
	a.LastSeenAt, a.MissingCount, a.MissingSince, a.CloudPresence = now.Unix(), 0, 0, "present"
	_, cycleKey := accountTrafficCycle(now, a.TrafficResetDay)
	if a.TrafficBillingMonth != "" && a.TrafficBillingMonth != cycleKey {
		a.TrafficUsed = 0
	}
	a.TrafficBillingMonth = cycleKey
	traffic, trafficStatus, trafficMessage, trafficErr := w.refreshTraffic(ctx, client, *a, now)
	stoppedNoData := false
	if trafficErr != nil && cloud.IsMetricNoDataError(trafficErr) && a.InstanceStatus == "Stopped" {
		if ledger, lErr := w.Store.InstanceTrafficUsage(a.ID, a.InstanceID, cycleKey); lErr == nil {
			traffic = ledger.TrafficBytes / (1 << 30)
			trafficStatus = "ok"
			trafficMessage = ""
			trafficErr = nil
			stoppedNoData = true
		}
	}
	if trafficErr == nil {
		a.TrafficUsed = traffic
		a.TrafficAPIStatus = trafficStatus
		a.TrafficAPIMessage = trafficMessage
		if a.ProtectionSuspended {
			a.ProtectionNotifiedAt = 0
		}
		a.ProtectionSuspended = false
		a.ProtectionSuspendReason = ""
		if !stoppedNoData {
			_ = w.Store.AddTrafficHistory(a.ID, traffic, now)
		}
	} else {
		a.TrafficAPIStatus = "error"
		a.TrafficAPIMessage = cmsTrafficErrorMessage(trafficErr)
		a.ProtectionSuspended = true
		a.ProtectionSuspendReason = "traffic_api_error"
	}
	if err := w.Store.SaveObservation(*a); err != nil {
		return err
	}
	if trafficErr != nil {
		return fmt.Errorf("%s", cmsTrafficErrorMessage(trafficErr))
	}
	return nil
}

func (w *Worker) refreshAllTelegramData(ctx context.Context) error {
	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return err
	}
	var failures []string
	for _, account := range accounts {
		if account.InstanceID == "" || account.CloudPresence == "missing" {
			continue
		}
		if err := w.refreshTelegramAccount(ctx, account.ID); err != nil {
			failures = append(failures, account.InstanceID+": "+err.Error())
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%s", strings.Join(failures, "; "))
	}
	return nil
}

func groupTrafficUsed(accounts []app.Account) map[string]float64 {
	type metric struct {
		used         float64
		fallbackUsed float64
		hasFallback  bool
	}
	metrics := map[string]*metric{}
	for _, account := range accounts {
		if account.CloudPresence == "missing" {
			continue
		}
		key := account.GroupKey
		if key == "" {
			key = account.AccessKeyID + "|" + account.RegionID
		}
		m := metrics[key]
		if m == nil {
			m = &metric{}
			metrics[key] = m
		}
		if account.TrafficAPIStatus == "fallback_cdt" {
			m.hasFallback = true
			if account.TrafficUsed > m.fallbackUsed {
				m.fallbackUsed = account.TrafficUsed
			}
		} else {
			m.used += account.TrafficUsed
		}
	}
	used := make(map[string]float64, len(metrics))
	for key, metric := range metrics {
		used[key] = metric.used
		if metric.hasFallback {
			used[key] = metric.fallbackUsed
		}
	}
	return used
}

func (w *Worker) controlTelegramAccount(ctx context.Context, id int64, action string) error {
	if w.DryRun() {
		return fmt.Errorf("当前处于模拟演练模式 (Dry-Run)，已禁止实例开关机操作")
	}
	w.Store.ActionMu.Lock()
	defer w.Store.ActionMu.Unlock()
	a, err := w.Store.Account(id, false)
	if err != nil {
		return fmt.Errorf("实例不存在")
	}
	if a.CloudPresence == "missing" {
		return fmt.Errorf("云端实例不存在，正在等待全量对账确认")
	}
	if a.InstanceStatus == "Releasing" || w.Store.AccountHasCriticalEIPSwitch(a.ID) {
		return fmt.Errorf("实例正在释放或更换公网 IP，暂不支持此操作")
	}
	client := w.clientForAccount(*a)
	if client == nil {
		return fmt.Errorf("云客户端未配置")
	}
	if action == "start" {
		if a.InstanceStatus != "Stopped" {
			return fmt.Errorf("当前状态为 %s", statusLabel(a.InstanceStatus))
		}
		err = client.StartInstance(ctx, a.RegionID, a.InstanceID)
		if err == nil {
			a.InstanceStatus = "Starting"
			_ = w.Store.ClearTrafficStop(*a)
		}
	} else if action == "reboot" {
		if a.InstanceStatus != "Running" {
			return fmt.Errorf("当前状态为 %s", statusLabel(a.InstanceStatus))
		}
		adv, ok := client.(cloud.AdvancedInstanceClient)
		if !ok {
			return fmt.Errorf("当前云客户端不支持重启")
		}
		err = adv.RebootInstance(ctx, a.RegionID, a.InstanceID, false)
		if err == nil {
			a.InstanceStatus = "Starting"
		}
	} else {
		if a.InstanceStatus != "Running" {
			return fmt.Errorf("当前状态为 %s", statusLabel(a.InstanceStatus))
		}
		shutdownMode := w.Store.GetSetting("shutdown_mode", "KeepCharging")
		forceStop := w.Store.GetSetting("force_stop", "0") == "1"
		_, err = w.stopInstancePreferred(ctx, client, a, shutdownMode, forceStop)
		if err == nil {
			a.InstanceStatus = "Stopping"
		}
	}
	if err != nil {
		return err
	}
	if action != "reboot" {
		a.AutoStartBlocked = action == "stop"
		if err := w.Store.SetAutoStartBlocked(a.ID, a.AutoStartBlocked); err != nil {
			return err
		}
		a.ScheduleStopActive = false
	}
	return w.Store.SaveObservation(*a)
}

func (w *Worker) enqueueTelegramDelete(id int64) error {
	if w.DryRun() {
		return fmt.Errorf("当前处于模拟演练模式 (Dry-Run)，已禁止释放实例")
	}
	w.Store.ActionMu.Lock()
	defer w.Store.ActionMu.Unlock()
	a, err := w.Store.Account(id, false)
	if err != nil {
		return fmt.Errorf("实例不存在")
	}
	if a.CloudPresence == "missing" {
		return fmt.Errorf("云端实例不存在，系统将自动归档本地记录")
	}
	if w.Store.AccountHasCriticalEIPSwitch(a.ID) {
		return fmt.Errorf("实例正在更换公网 IP，请等待完成后再释放")
	}
	if a.InstanceStatus == "Releasing" {
		return nil
	}
	if err := w.Store.MarkReleasing(id); err != nil {
		return err
	}
	if err := w.Store.EnqueueJob(randomActionToken(), "delete_instance", strconv.FormatInt(id, 10), map[string]any{"accountId": id}); err != nil {
		_ = w.Store.SetInstanceStatus(id, a.InstanceStatus)
		return err
	}
	return nil
}

func (w *Worker) clientForAccount(a app.Account) cloud.Client {
	client := w.Cloud
	if w.CloudFactory != nil {
		client = w.CloudFactory(app.AccountGroup{AccessKeyID: a.AccessKeyID, AccessKeySecret: a.AccessKeySecret, RegionID: a.RegionID, SiteType: a.SiteType})
	}
	return client
}

func (w *Worker) telegramConfirmTTL() time.Duration {
	seconds := int(numberValue(w.Store.GetSetting("notify_tg_confirm_ttl", "60")))
	if seconds < 30 {
		seconds = 30
	}
	return time.Duration(seconds) * time.Second
}

func randomActionToken() string {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func messageMap(m map[string]any, key, nested string) any {
	child, _ := m[key].(map[string]any)
	return child[nested]
}

func numberValue(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	}
	return 0
}

func stringValue(v any) string {
	if v == nil {
		return ""
	}
	if number, ok := v.(float64); ok {
		// Telegram IDs arrive as JSON numbers. Format integer IDs in decimal;
		// fmt.Sprint can turn large values into scientific notation.
		return strconv.FormatFloat(number, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func intValueAt(parts []string, index int) int {
	if index >= len(parts) {
		return 1
	}
	n, _ := strconv.Atoi(parts[index])
	return n
}

func int64AtDefault(parts []string, index int, def int64) int64 {
	if index < 0 || index >= len(parts) {
		return def
	}
	n, err := strconv.ParseInt(strings.TrimSpace(parts[index]), 10, 64)
	if err != nil {
		return def
	}
	return n
}

func maxInt(value, minimum int) int {
	if value < minimum {
		return minimum
	}
	return value
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
func splitIDs(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || r == '，' || r == '；' || r == ' ' || r == '\t' })
}
func statusLabel(status string) string {
	if label, ok := map[string]string{"Running": "运行中", "Starting": "启动中", "Stopping": "停机中", "Stopped": "已停止", "Releasing": "释放中", "Released": "已释放", "Missing": "云端已不存在，待确认"}[status]; ok {
		return label
	}
	return "未知"
}
func statusIcon(status string) string {
	switch status {
	case "Running":
		return "🟢"
	case "Starting", "Stopping", "Releasing":
		return "🔄"
	case "Stopped":
		return "⏸️"
	case "Released":
		return "⚫"
	case "Missing":
		return "☁️"
	default:
		return "⚪"
	}
}
func statusIconForTraffic(status string) string {
	switch status {
	case "正常":
		return "✅"
	case "接近阈值":
		return "⚠️"
	default:
		return "🛑"
	}
}
func instanceStatusCounts(accounts []app.Account) (running, processing, stopped, other int) {
	for _, account := range accounts {
		switch account.InstanceStatus {
		case "Running":
			running++
		case "Starting", "Stopping", "Releasing":
			processing++
		case "Stopped":
			stopped++
		default:
			other++
		}
	}
	return
}
func instanceDisplayName(account app.Account) string {
	name := account.DisplayName()
	remark := strings.TrimSpace(account.Remark)
	if name == "" {
		return firstNonEmpty(remark, "未命名实例")
	}
	if remark != "" && !strings.EqualFold(remark, name) {
		return fmt.Sprintf("[%s] %s", remark, name)
	}
	return name
}
func formatTraffic(used, max float64) string {
	if max > 0 {
		return fmt.Sprintf("实例流量 %.2f / %.2f GB", used, max)
	}
	return fmt.Sprintf("实例流量 %.2f GB", used)
}
func telegramUpdatedAt(timestamp int64) string {
	if timestamp <= 0 {
		return "未同步"
	}
	return app.BillingNow(time.Unix(timestamp, 0)).Format("01-02 15:04")
}
func actionLabel(action string) string {
	switch action {
	case "start":
		return "开机"
	case "reboot":
		return "重启"
	default:
		return "停机"
	}
}
func pageBounds(page, count, size int) (int, int) {
	total := (count + size - 1) / size
	if total < 1 {
		total = 1
	}
	if page < 1 {
		page = 1
	}
	if page > total {
		page = total
	}
	return page, total
}

func (w *Worker) telegramRotations() string {
	groups, err := w.Store.ListRotationGroups()
	if err != nil || len(groups) == 0 {
		return "🔁 编排组总览\n\n尚未创建编排组。"
	}
	lines := []string{"🔁 编排组总览"}
	for _, rg := range groups {
		state := "🟢 启用"
		if !rg.Enabled {
			state = "⏸️ 暂停"
		} else if rg.Phase == "budget_exhausted" {
			if rg.Mode == "composite" {
				state = "🛑 全员达月度红线"
			} else {
				state = "🛑 全员达预算红线"
			}
		} else if rg.Phase == "gap" || rg.Phase == "window_off" {
			state = "🌙 窗口外待机"
		}
		activeName := "无"
		for _, m := range rg.Members {
			if m.AccountID == rg.ActiveAccountID {
				label := firstNonEmpty(m.CustomName, m.InstanceName, m.InstanceID, fmt.Sprintf("#%d", m.AccountID))
				if remark := strings.TrimSpace(m.Remark); remark != "" && !strings.EqualFold(remark, label) {
					label = fmt.Sprintf("[%s] %s", remark, label)
				}
				activeName = label
				break
			}
		}
		extra := ""
		if rg.Mode == "budget" && rg.Plan.BudgetLimit > 0 {
			curr := strings.ToUpper(strings.TrimSpace(rg.Plan.BudgetCurrency))
			if curr != "USD" && curr != "CNY" {
				curr = "USD"
				for _, m := range rg.Members {
					if !m.Disabled {
						if app.NormalizeSiteType(m.SiteType) == "china" {
							curr = "CNY"
						}
						break
					}
				}
			}
			extra = fmt.Sprintf(" · 单号红线 %.2f %s", rg.Plan.BudgetLimit, curr)
		} else if rg.Mode == "composite" {
			logicCN := "或"
			if strings.EqualFold(strings.TrimSpace(rg.Plan.TriggerLogic), "and") {
				logicCN = "并"
			}
			parts := make([]string, 0, 3)
			if rg.Plan.TriggerTrafficGB > 0 {
				parts = append(parts, fmt.Sprintf("流量≥%sGB", strconv.FormatFloat(rg.Plan.TriggerTrafficGB, 'f', -1, 64)))
			}
			if rg.Plan.TriggerDurationHours > 0 {
				if rg.Plan.TriggerDurationHours >= 24 && math.Mod(rg.Plan.TriggerDurationHours, 24) < 1e-6 {
					parts = append(parts, fmt.Sprintf("值班≥%.0f天", rg.Plan.TriggerDurationHours/24))
				} else {
					parts = append(parts, fmt.Sprintf("值班≥%sh", strconv.FormatFloat(rg.Plan.TriggerDurationHours, 'f', -1, 64)))
				}
			}
			if rg.Plan.TriggerBudgetLimit > 0 {
				curr := strings.ToUpper(strings.TrimSpace(rg.Plan.BudgetCurrency))
				if curr != "USD" && curr != "CNY" {
					curr = "USD"
					for _, m := range rg.Members {
						if !m.Disabled {
							if app.NormalizeSiteType(m.SiteType) == "china" {
								curr = "CNY"
							}
							break
						}
					}
				}
				parts = append(parts, fmt.Sprintf("月费≥%.2f %s", rg.Plan.TriggerBudgetLimit, curr))
			}
			if len(parts) > 0 {
				extra = fmt.Sprintf(" · %s(%s)", strings.Join(parts, "/"), logicCN)
			}
		}
		lines = append(lines, "", fmt.Sprintf("📌 %s [%s]%s", rg.Name, app.OwnerLabel(rg.Mode), extra), fmt.Sprintf("状态：%s  ·  值班：%s  ·  成员 %d 台", state, activeName, len(rg.Members)))
		if rg.LastSwitchNote != "" {
			lines = append(lines, "最近："+rg.LastSwitchNote)
		}
	}
	return strings.Join(lines, "\n")
}

func (w *Worker) rotationsKeyboard() map[string]any {
	groups, _ := w.Store.ListRotationGroups()
	keyboard := [][]map[string]string{}
	for _, rg := range groups {
		if !rg.Enabled {
			continue
		}
		if len(keyboard) >= 20 {
			break
		}
		act := "switch"
		label := "立即换班"
		if rg.Mode == "balance" {
			act = "balance"
			label = "立即均衡"
		} else if rg.Mode == "budget" {
			act = "budget"
			label = "预算评估"
		} else if rg.Mode == "composite" {
			act = "budget"
			label = "🔄 复合评估"
		}
		keyboard = append(keyboard, []map[string]string{{"text": fmt.Sprintf("⚡ %s · %s", rg.Name, label), "callback_data": fmt.Sprintf("m:rotact:%d:%s", rg.ID, act)}})
	}
	keyboard = append(keyboard, []map[string]string{{"text": "🔄 刷新编排", "callback_data": "m:rotations"}, {"text": "🏠 主菜单", "callback_data": "m:home"}})
	return map[string]any{"inline_keyboard": keyboard}
}

func (w *Worker) telegramBilling() string {
	groups, err := w.Store.LoadGroups()
	if err != nil || len(groups) == 0 {
		return "💰 账号账单与预算\n\n暂无账号组。"
	}
	cycle := app.BillingNow(time.Now()).Format("2006-01")
	seen := map[string]bool{}
	lines := []string{fmt.Sprintf("💰 账号账单与预算（%s）", cycle)}
	for _, g := range groups {
		id := app.AccountBillingIdentity(g.Owner, g.AccessKeyID, g.SiteType)
		if seen[id] {
			continue
		}
		seen[id] = true
		scopeKey := app.BillingScopeKey(g.AccessKeyID, g.SiteType)
		defaultCurr := map[bool]string{true: "USD", false: "CNY"}[app.NormalizeSiteType(g.SiteType) == "international"]
		balCurrency := defaultCurr
		costCurrency := defaultCurr
		balText := "待获取"
		if cached, ok := w.Store.GetSharedBillingCache(scopeKey, "balance", "", 24*time.Hour); ok && cached["balance"] != nil {
			if c := stringValue(cached["currency"]); c != "" {
				balCurrency = c
			}
			balText = fmt.Sprintf("%.2f %s", numberValue(cached["balance"]), balCurrency)
		}
		spendText := "待获取"
		extra := ""
		if cached, ok := w.Store.GetSharedBillingCache(scopeKey, "bill_overview", cycle, 24*time.Hour); ok && ValidBillingOverviewCache(cached, g.SiteType) {
			sum := SummaryFromBillingCacheForSite(cached, g.SiteType)
			if sum != nil {
				if sum.Currency != "" {
					costCurrency = sum.Currency
				}
				spendText = fmt.Sprintf("%.3f %s", sum.PretaxAmount, costCurrency)
				if sum.RoundDownDiscount != 0 {
					extra += fmt.Sprintf(" · 抹零 %.4f", sum.RoundDownDiscount)
				}
				if sum.OutstandingAmount > 0 {
					extra += fmt.Sprintf(" · 待付 %.3f", sum.OutstandingAmount)
				}
			}
		}
		budgetLine := ""
		if g.MonthlyBudgetLimit > 0 {
			budgetLine = fmt.Sprintf("（预算上限 %.2f %s）", g.MonthlyBudgetLimit, costCurrency)
		}
		lines = append(lines, "", "👤 "+firstNonEmpty(g.Remark, g.AccessKeyID), fmt.Sprintf("余额：%s", balText), fmt.Sprintf("本月：%s%s%s", spendText, extra, budgetLine))
	}
	return strings.Join(lines, "\n")
}

func billingKeyboard() map[string]any {
	return map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🔄 刷新账单", "callback_data": "m:billingrefresh"}, {"text": "🔁 编排组", "callback_data": "m:rotations"}}, {{"text": "🏠 主菜单", "callback_data": "m:home"}}}}
}

func (w *Worker) mainKeyboard() map[string]any {
	return map[string]any{"inline_keyboard": [][]map[string]string{
		{{"text": "📊 流量总览", "callback_data": "m:traffic"}, {"text": "🖥️ 实例管理", "callback_data": "m:list:1"}},
		{{"text": "🔁 编排组", "callback_data": "m:rotations"}, {"text": "💰 账单预算", "callback_data": "m:billing"}},
		{{"text": "🧹 隐形扣费体检", "callback_data": "m:orphans"}, {"text": "📡 探针状态", "callback_data": "m:probes"}},
		{{"text": "🔄 刷新全部", "callback_data": "m:refreshall"}, {"text": "❔ 使用说明", "callback_data": "m:help"}},
	}}
}

func (w *Worker) telegramOrphans(ctx context.Context, userID, chatID string) (string, map[string]any) {
	scanCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	res, err := ScanOrphanResources(scanCtx, w.Store, w.Cloud, w.CloudFactory)
	if err != nil {
		return "❌ 扫描云端闲置资源失败：" + err.Error(), map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🏠 主菜单", "callback_data": "m:home"}}}}
	}
	if len(res.Items) == 0 {
		return "✅ 云端隐形扣费体检\n\n所有已配置账号和区域均未发现闲置 EIP、未挂载云盘、孤儿快照或停机继续计费实例！", map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🔄 重新扫描", "callback_data": "m:orphans"}, {"text": "🏠 主菜单", "callback_data": "m:home"}}}}
	}
	var wasteParts []string
	for cur, amt := range res.WasteByCurrency {
		wasteParts = append(wasteParts, fmt.Sprintf("%.2f %s/月", amt, cur))
	}
	lines := []string{
		fmt.Sprintf("🧹 云端隐形扣费体检（发现 %d 项）", len(res.Items)),
		"估算月度浪费：" + strings.Join(wasteParts, " + "),
	}
	keyboard := [][]map[string]string{}
	limit := minInt(len(res.Items), 8)
	for i := 0; i < limit; i++ {
		it := res.Items[i]
		lines = append(lines, "", fmt.Sprintf("%d. [%s] %s (%s)\n   %s · 约 %.2f %s/月", i+1, it.Kind, it.Name, it.RegionID, it.Detail, it.EstMonthlyWaste, it.Currency))
		if it.CanCleanup {
			reqJSON, _ := json.Marshal(OrphanCleanupRequest{
				Kind:       it.Kind,
				GroupKey:   it.GroupKey,
				RegionID:   it.RegionID,
				ResourceID: it.ResourceID,
				AccountID:  it.AccountID,
			})
			tok := randomActionToken()
			_ = w.Store.CreateTelegramActionToken(tok, userID, chatID, "orphan_ask", it.AccountID, string(reqJSON), 5*time.Minute)
			keyboard = append(keyboard, []map[string]string{{"text": fmt.Sprintf("🗑️ 清理 #%d · %s (%s)", i+1, it.CleanupLabel, it.Name), "callback_data": "m:orphanask:" + tok}})
		} else if it.CleanupBlockedMsg != "" {
			lines = append(lines, "   🔒 "+it.CleanupBlockedMsg)
		}
	}
	if len(res.Items) > limit {
		lines = append(lines, "", fmt.Sprintf("... 另有 %d 项，请在 Web 控制台查看完整列表。", len(res.Items)-limit))
	}
	keyboard = append(keyboard, []map[string]string{{"text": "🔄 重新扫描", "callback_data": "m:orphans"}, {"text": "🏠 主菜单", "callback_data": "m:home"}})
	return strings.Join(lines, "\n"), map[string]any{"inline_keyboard": keyboard}
}

func (w *Worker) telegramProbes() string {
	probes, err := w.Store.ListProbes()
	if err != nil || len(probes) == 0 {
		return "📡 本地流量探针\n\n尚未安装任何实例探针，可在 Web 控制台实例详情中一键复制 60 秒 POSIX 安装命令。"
	}
	accounts, _ := w.Store.LoadAccounts(false)
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	lines := []string{fmt.Sprintf("📡 本地流量探针（共 %d 个）", len(probes))}
	for _, p := range probes {
		name := p.InstanceID
		cloudGB := 0.0
		if acc, ok := accMap[p.AccountID]; ok {
			name = instanceDisplayName(acc)
			cloudGB = acc.TrafficUsed
		}
		state := "🟢 在线"
		if !p.Online {
			state = "🔴 离线"
		}
		tele := ""
		if p.CPUPct >= 0 || p.MemPct >= 0 || p.DiskPct >= 0 {
			loadText := ""
			if p.Load1 >= 0 {
				loadText = fmt.Sprintf(" · 负载 %.2f", p.Load1)
			}
			tele = fmt.Sprintf("\n   🖥️ CPU %.0f%% · 内存 %.0f%% · 磁盘 %.0f%%%s", max(0, p.CPUPct), max(0, p.MemPct), max(0, p.DiskPct), loadText)
		}
		lines = append(lines, "", fmt.Sprintf("%s %s\n   📦 探针 %.2f GB · 云端 %.2f GB · 上报 %s%s", state, name, p.EffectiveGB, cloudGB, telegramUpdatedAt(p.LastReportAt), tele))
	}
	return strings.Join(lines, "\n")
}

func (w *Worker) probesKeyboard() map[string]any {
	probes, _ := w.Store.ListProbes()
	accounts, _ := w.Store.LoadAccounts(false)
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	keyboard := [][]map[string]string{}
	for i, p := range probes {
		if i >= 8 {
			break
		}
		name := p.InstanceID
		if acc, ok := accMap[p.AccountID]; ok {
			name = instanceDisplayName(acc)
		}
		keyboard = append(keyboard, []map[string]string{{"text": "🎯 校准 " + name, "callback_data": fmt.Sprintf("m:probecal:%d", p.AccountID)}})
	}
	keyboard = append(keyboard, []map[string]string{{"text": "🔄 刷新探针", "callback_data": "m:probes"}, {"text": "🏠 主菜单", "callback_data": "m:home"}})
	return map[string]any{"inline_keyboard": keyboard}
}
func trafficKeyboard() map[string]any {
	return map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "🔄 刷新流量", "callback_data": "m:traffic"}, {"text": "🖥️ 实例管理", "callback_data": "m:list:1"}}, {{"text": "🏠 主菜单", "callback_data": "m:home"}}}}
}
func releaseKeyboard(token string, id int64, page ...int) map[string]any {
	currentPage := 1
	if len(page) > 0 {
		currentPage = maxInt(1, page[0])
	}
	return map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "⚠️ 确认释放", "callback_data": "m:confirm:" + token}, {"text": "取消", "callback_data": "m:cancel:" + token}}, {{"text": "↩️ 返回详情", "callback_data": fmt.Sprintf("m:inst:%d:%d", id, currentPage)}}}}
}

func (w *Worker) instancesKeyboard(page int) map[string]any {
	accounts, _ := w.Store.LoadAccounts(false)
	page, total := pageBounds(page, len(accounts), 6)
	keyboard := [][]map[string]string{}
	for _, account := range accounts[(page-1)*6 : minInt(page*6, len(accounts))] {
		keyboard = append(keyboard, []map[string]string{{"text": statusIcon(account.InstanceStatus) + " " + instanceDisplayName(account), "callback_data": fmt.Sprintf("m:inst:%d:%d", account.ID, page)}})
	}
	pager := []map[string]string{}
	if page > 1 {
		pager = append(pager, map[string]string{"text": "⬅️ 上一页", "callback_data": fmt.Sprintf("m:list:%d", page-1)})
	}
	if page < total {
		pager = append(pager, map[string]string{"text": "下一页 ➡️", "callback_data": fmt.Sprintf("m:list:%d", page+1)})
	}
	if len(pager) > 0 {
		keyboard = append(keyboard, pager)
	}
	keyboard = append(keyboard, []map[string]string{{"text": "📊 流量总览", "callback_data": "m:traffic"}, {"text": "🏠 主菜单", "callback_data": "m:home"}})
	return map[string]any{"inline_keyboard": keyboard}
}

func (w *Worker) instanceKeyboard(id int64, page ...int) map[string]any {
	a, err := w.Store.Account(id, false)
	if err != nil {
		return map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "↩️ 返回实例列表", "callback_data": "m:list:1"}}}}
	}
	currentPage := 1
	if len(page) > 0 {
		currentPage = maxInt(1, page[0])
	}
	keyboard := [][]map[string]string{}
	if a.CloudPresence == "missing" {
		// Missing instances are read-only until inventory reconciliation either
		// restores them or archives their local records.
	} else if a.InstanceStatus == "Stopped" {
		keyboard = append(keyboard, []map[string]string{{"text": "🚀 开机", "callback_data": fmt.Sprintf("m:start:%d:%d", id, currentPage)}, {"text": "🔄 刷新", "callback_data": fmt.Sprintf("m:refresh:%d:%d", id, currentPage)}})
	} else if a.InstanceStatus == "Running" {
		keyboard = append(keyboard, []map[string]string{{"text": "🛑 停机", "callback_data": fmt.Sprintf("m:stop:%d:%d", id, currentPage)}, {"text": "🔁 重启", "callback_data": fmt.Sprintf("m:reboot:%d:%d", id, currentPage)}, {"text": "🔄 刷新", "callback_data": fmt.Sprintf("m:refresh:%d:%d", id, currentPage)}})
	} else {
		keyboard = append(keyboard, []map[string]string{{"text": "🔄 刷新状态", "callback_data": fmt.Sprintf("m:refresh:%d:%d", id, currentPage)}})
	}
	if a.SoftBreakerState != "" && a.CloudPresence != "missing" {
		keyboard = append(keyboard, []map[string]string{{"text": "🔓 解除软熔断恢复网络", "callback_data": fmt.Sprintf("m:recover:%d:%d", id, currentPage)}})
	}
	if repl, _, _ := w.Store.GetLatestEIPReplacement(id); repl != nil && repl.State == "old_kept" {
		keyboard = append(keyboard, []map[string]string{
			{"text": "🗑️ 释放旧 EIP (" + repl.OldIP + ")", "callback_data": fmt.Sprintf("m:eiprel:%d:%d", id, currentPage)},
			{"text": "↩️ 回退旧 EIP", "callback_data": fmt.Sprintf("m:eiprb:%d:%d", id, currentPage)},
		})
	}
	if a.CloudPresence != "missing" && a.InstanceStatus != "Releasing" {
		keyboard = append(keyboard, []map[string]string{{"text": "🗑️ 释放实例", "callback_data": fmt.Sprintf("m:release:%d:%d", id, currentPage)}})
	}
	keyboard = append(keyboard, []map[string]string{{"text": "↩️ 实例列表", "callback_data": fmt.Sprintf("m:list:%d", currentPage)}, {"text": "🏠 主菜单", "callback_data": "m:home"}})
	return map[string]any{"inline_keyboard": keyboard}
}

func (w *Worker) handleTelegramInteractiveCallback(ctx context.Context, client *notify.TelegramClient, chatID, userID, callbackID, rawData string, data []string, edit func(string, any) error) (bool, error) {
	switch rawData {
	case "status:refresh":
		_ = w.answerCallbackQuery(ctx, client, callbackID, "正在刷新状态...")
		if err := w.refreshAllTelegramData(ctx); err != nil {
			w.Store.AddLog("warning", "Telegram 刷新状态失败: "+err.Error())
		}
		return true, edit(w.telegramStatus(), w.statusKeyboard())
	case "fx:now":
		_ = w.answerCallbackQuery(ctx, client, callbackID, "正在获取实时汇率...")
		return true, edit(w.telegramFX(ctx), fxKeyboard())
	}

	if len(data) < 2 || data[0] != "act" {
		return false, nil
	}
	switch data[1] {
	case "ask":
		if len(data) < 4 || (data[2] != "stop" && data[2] != "eip") {
			_ = w.answerCallbackQuery(ctx, client, callbackID, "无效操作")
			return true, nil
		}
		sub := data[2]
		id := int64AtDefault(data, 3, 0)
		if id <= 0 {
			_ = w.answerCallbackQuery(ctx, client, callbackID, "无效实例 ID")
			return true, w.sendTelegramMessageWithMarkup(ctx, client, chatID, "❌ 无效的实例 ID。", w.statusKeyboard())
		}
		acc, err := w.Store.Account(id, false)
		if err != nil || acc == nil {
			_ = w.answerCallbackQuery(ctx, client, callbackID, "实例不存在")
			return true, w.sendTelegramMessageWithMarkup(ctx, client, chatID, "❌ 实例不存在或已被清理。", w.statusKeyboard())
		}
		_ = w.answerCallbackQuery(ctx, client, callbackID, "请在确认卡片中二次确认")
		token := randomActionToken()
		ttl := w.telegramConfirmTTL()
		if err := w.Store.CreateTelegramActionToken(token, userID, chatID, "act_"+sub, id, "", ttl); err != nil {
			return true, err
		}
		var body string
		if sub == "stop" {
			body = fmt.Sprintf("⚠️ 确认执行省钱停机？\n\n实例：%s (%s)\n区域：%s\n当前状态：%s %s\n\n将优先按 StopCharging 节省停机执行（不支持时自动回退 KeepCharging），并暂停自动保活。请在 %d 秒内确认。",
				instanceDisplayName(*acc), acc.InstanceID, firstNonEmpty(acc.RegionID, "未知区域"), statusIcon(acc.InstanceStatus), statusLabel(acc.InstanceStatus), int(ttl/time.Second))
		} else {
			body = fmt.Sprintf("⚠️ 确认执行无损换 EIP？\n\n实例：%s (%s)\n区域：%s\n当前公网 IP：%s\n\n将申请同规格新 EIP 并切换绑定（保留旧 IP 便于回退或释放），同步更新已绑定 DNS。请在 %d 秒内确认。",
				instanceDisplayName(*acc), acc.InstanceID, firstNonEmpty(acc.RegionID, "未知区域"), firstNonEmpty(acc.PublicIP, "暂无"), int(ttl/time.Second))
		}
		kb := map[string]any{"inline_keyboard": [][]map[string]string{
			{{"text": "✅ 确认执行", "callback_data": "act:confirm:" + token}, {"text": "❌ 取消", "callback_data": "act:cancel:" + token}},
			{{"text": "↩️ 返回状态", "callback_data": "status:refresh"}},
		}}
		return true, w.sendTelegramMessageWithMarkup(ctx, client, chatID, body, kb)

	case "cancel":
		_ = w.answerCallbackQuery(ctx, client, callbackID, "已取消")
		if len(data) >= 3 {
			_, _ = w.Store.UseTelegramActionToken(data[2], userID, chatID)
		}
		return true, edit("❌ 已取消操作。", w.statusKeyboard())

	case "confirm":
		_ = w.answerCallbackQuery(ctx, client, callbackID, "正在执行...")
		if len(data) < 3 {
			return true, edit("⏱️ 操作确认已失效，请重新发起。", w.statusKeyboard())
		}
		rec, err := w.Store.UseTelegramActionToken(data[2], userID, chatID)
		if err != nil {
			return true, err
		}
		if rec == nil {
			return true, edit("⏱️ 操作确认已过期或已执行，请重新发起。", w.statusKeyboard())
		}
		switch rec.Action {
		case "act_stop":
			if w.DryRun() {
				return true, edit("🧪 当前处于模拟演练模式 (Dry-Run)，已拦截省钱停机操作，未对云端实例执行真实停机。", w.statusKeyboard())
			}
			actualMode, stopErr := w.controlTelegramStopCharging(ctx, rec.AccountID)
			if stopErr != nil {
				return true, edit("❌ 省钱停机失败："+stopErr.Error(), w.statusKeyboard())
			}
			return true, edit(fmt.Sprintf("✅ 已提交省钱停机指令（模式：%s）。\n\n%s", actualMode, w.telegramStatus()), w.statusKeyboard())
		case "act_eip":
			if w.DryRun() {
				return true, edit("🧪 当前处于模拟演练模式 (Dry-Run)，已拦截更换 EIP 操作，未对云端资源执行真实变更。", w.statusKeyboard())
			}
			prev, pErr := w.PreviewEIPReplacement(ctx, rec.AccountID)
			if pErr != nil || prev == nil || !prev.CanReplace {
				reason := ""
				if pErr != nil {
					reason = pErr.Error()
				} else if prev != nil {
					reason = prev.BlockReason
				}
				return true, edit("❌ 换 EIP 预检未通过："+reason, w.statusKeyboard())
			}
			if _, sErr := w.StartEIPReplacement(ctx, rec.AccountID, true, prev.ConfirmToken, false); sErr != nil {
				return true, edit("❌ 发起换 EIP 失败："+sErr.Error(), w.statusKeyboard())
			}
			return true, edit("✅ 已发起无损更换新 EIP 任务（已启用保留旧 IP，可在实例详情中随时回退或释放）。", w.statusKeyboard())
		default:
			return true, edit("⏱️ 无效的操作确认令牌。", w.statusKeyboard())
		}
	default:
		return false, nil
	}
}

func (w *Worker) controlTelegramStopCharging(ctx context.Context, id int64) (string, error) {
	if w.DryRun() {
		return "", fmt.Errorf("当前处于模拟演练模式 (Dry-Run)，已禁止实例停机操作")
	}
	w.Store.ActionMu.Lock()
	defer w.Store.ActionMu.Unlock()
	a, err := w.Store.Account(id, false)
	if err != nil {
		return "", fmt.Errorf("实例不存在")
	}
	if a.CloudPresence == "missing" {
		return "", fmt.Errorf("云端实例不存在，正在等待全量对账确认")
	}
	if a.InstanceStatus == "Releasing" || w.Store.AccountHasCriticalEIPSwitch(a.ID) {
		return "", fmt.Errorf("实例正在释放或更换公网 IP，暂不支持此操作")
	}
	if a.InstanceStatus != "Running" {
		return "", fmt.Errorf("当前状态为 %s", statusLabel(a.InstanceStatus))
	}
	client := w.clientForAccount(*a)
	if client == nil {
		return "", fmt.Errorf("云客户端未配置")
	}
	forceStop := w.Store.GetSetting("force_stop", "0") == "1"
	actualMode, err := w.stopInstancePreferred(ctx, client, a, "StopCharging", forceStop)
	if err != nil {
		return "", err
	}
	a.InstanceStatus = "Stopping"
	a.AutoStartBlocked = true
	a.ScheduleStopActive = false
	if err := w.Store.SetAutoStartBlocked(a.ID, true); err != nil {
		return actualMode, err
	}
	return actualMode, w.Store.SaveObservation(*a)
}

func (w *Worker) telegramStatus() string {
	accounts, _ := w.Store.LoadAccounts(false)
	running, processing, stopped, other := instanceStatusCounts(accounts)
	lines := []string{
		"📊 ECS 实例状态总览",
		fmt.Sprintf("共 %d 台  ·  🟢 运行 %d  ·  ⏸️ 停止 %d", len(accounts), running, stopped),
	}
	if processing+other > 0 {
		lines = append(lines, fmt.Sprintf("🔄 处理中/待同步 %d", processing+other))
	}
	if len(accounts) == 0 {
		lines = append(lines, "", "暂无受控实例。")
		return strings.Join(lines, "\n")
	}
	limit := minInt(len(accounts), 10)
	for i := 0; i < limit; i++ {
		acc := accounts[i]
		ipLine := firstNonEmpty(acc.PublicIP, "暂无 IPv4")
		if v6 := accountIPv6(acc); v6 != "" {
			ipLine += " / " + v6
		}
		lines = append(lines, "",
			fmt.Sprintf("%s %s (%s)", statusIcon(acc.InstanceStatus), instanceDisplayName(acc), firstNonEmpty(acc.RegionID, "未知区域")),
			fmt.Sprintf("   🌐 %s  ·  ⚡ %d Mbps", ipLine, acc.InternetBandwidth),
			fmt.Sprintf("   📦 %s  ·  🕒 %s", formatTraffic(acc.TrafficUsed, acc.MaxTraffic), telegramUpdatedAt(acc.UpdatedAt)),
		)
	}
	if len(accounts) > limit {
		lines = append(lines, "", fmt.Sprintf("… 另有 %d 台实例，发送 /instances 分页查看。", len(accounts)-limit))
	}
	return strings.Join(lines, "\n")
}

func (w *Worker) statusKeyboard() map[string]any {
	keyboard := [][]map[string]string{
		{{"text": "🔄 刷新状态", "callback_data": "status:refresh"}, {"text": "💱 实时汇率", "callback_data": "fx:now"}},
	}
	accounts, _ := w.Store.LoadAccounts(false)
	added := 0
	for _, acc := range accounts {
		if acc.CloudPresence == "missing" || acc.InstanceStatus == "Releasing" {
			continue
		}
		if added >= 6 {
			break
		}
		short := app.TruncateRunes(instanceDisplayName(acc), 12)
		row := []map[string]string{}
		if acc.InstanceStatus == "Running" {
			row = append(row, map[string]string{"text": "⏸ 省钱停机 · " + short, "callback_data": fmt.Sprintf("act:ask:stop:%d", acc.ID)})
		}
		if acc.InstanceStatus == "Running" || strings.EqualFold(acc.PublicIPMode, "eip") || acc.EIPAllocationID != "" {
			row = append(row, map[string]string{"text": "🔀 换 EIP · " + short, "callback_data": fmt.Sprintf("act:ask:eip:%d", acc.ID)})
		}
		if len(row) > 0 {
			keyboard = append(keyboard, row)
			added++
		}
	}
	keyboard = append(keyboard, []map[string]string{{"text": "🏠 主菜单", "callback_data": "m:home"}})
	return map[string]any{"inline_keyboard": keyboard}
}

func (w *Worker) telegramFX(ctx context.Context) string {
	now := app.BillingNow(time.Now())
	fxCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	q, err := fetchLiveUSDToCNY(fxCtx, now)
	cancel()
	if err == nil && app.ValidUSDRate(q.Rate) {
		if w.Store != nil && w.autoRateEnabled() {
			w.Store.ActionMu.Lock()
			if w.autoRateEnabled() {
				_ = w.Store.SetSettings(map[string]string{
					"usd_rate":  fmt.Sprintf("%.4f", q.Rate),
					"fx_date":   q.Date,
					"fx_source": q.Source,
					"fx_try":    strconv.FormatInt(now.Unix(), 10),
					"fx_fail":   "0",
				})
			}
			w.Store.ActionMu.Unlock()
		}
		return fmt.Sprintf("💱 实时汇率 (USD/CNY)\n\n当前汇率：1 USD = %.4f CNY\n官方来源：%s\n报价日期：%s",
			q.Rate, firstNonEmpty(q.Source, app.DefaultFXSource), firstNonEmpty(q.Date, now.Format("2006-01-02")))
	}
	rate := app.DefaultUSDRate
	source := app.DefaultFXSource
	date := app.DefaultFXDate
	if w.Store != nil {
		if parsed, pErr := strconv.ParseFloat(strings.TrimSpace(w.Store.GetSetting("usd_rate", "")), 64); pErr == nil && app.ValidUSDRate(parsed) {
			rate = parsed
		}
		source = firstNonEmpty(w.Store.GetSetting("fx_source", ""), source)
		date = firstNonEmpty(w.Store.GetSetting("fx_date", ""), date)
	}
	return fmt.Sprintf("💱 参考汇率 (USD/CNY)\n\n当前汇率：1 USD = %.4f CNY\n官方来源：%s\n报价日期：%s\n⚠️ 实时拉取暂不可用，当前展示最近有效缓存值。",
		rate, source, date)
}

func fxKeyboard() map[string]any {
	return map[string]any{"inline_keyboard": [][]map[string]string{
		{{"text": "🔄 刷新汇率", "callback_data": "fx:now"}, {"text": "📊 状态总览", "callback_data": "status:refresh"}},
		{{"text": "🏠 主菜单", "callback_data": "m:home"}},
	}}
}
