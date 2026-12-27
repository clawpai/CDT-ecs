package worker

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/notify"
)

type telegramPollConfig struct {
	enabled                                                      bool
	since                                                        int64
	token, chat, mode, base, host, port, user, password, allowed string
}

func (w *Worker) pollConfig() (telegramPollConfig, error) {
	var cfg telegramPollConfig
	// Do not load all historical settings on every long poll.
	rows, err := w.Store.DB.Query("SELECT key,value FROM settings WHERE key GLOB 'notify_tg_*'")
	if err != nil {
		return cfg, err
	}
	defer rows.Close()
	vals := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return cfg, err
		}
		vals[strings.TrimPrefix(key, "notify_tg_")] = value
	}
	if err := rows.Err(); err != nil {
		return cfg, err
	}
	cfg.chat = strings.TrimSpace(vals["chat_id"])
	if !telegramSettingEnabled(vals["enabled"]) || (vals["control"] != "" && !telegramSettingEnabled(vals["control"])) || cfg.chat == "" {
		return cfg, nil
	}
	cfg.token, err = w.Store.OpenSecret(vals["token"])
	if err != nil {
		return cfg, err
	}
	cfg.token = strings.TrimSpace(cfg.token)
	if cfg.token == "" {
		return cfg, nil
	}
	cfg.password, err = w.Store.OpenSecret(vals["proxy_pass"])
	if err != nil {
		return cfg, err
	}
	if raw := vals["control_since"]; raw != "" {
		cfg.since, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || cfg.since < 0 {
			return cfg, fmt.Errorf("Telegram 控制起始时间无效")
		}
	}
	cfg.enabled = true
	cfg.mode, cfg.base, cfg.host, cfg.port, cfg.user, cfg.allowed = vals["proxy_type"], vals["proxy_url"], vals["proxy_ip"], vals["proxy_port"], vals["proxy_user"], vals["allowed_user_ids"]
	return cfg, nil
}

// Telegram keeps updates while polling is off. A callback has no date of
// its own, so require a keyboard sent after the setting was re-enabled.
func telegramCurrentUpdate(update map[string]any, since int64) bool {
	if since == 0 {
		return true
	}
	message, _ := update["message"].(map[string]any)
	if callback, ok := update["callback_query"].(map[string]any); ok {
		message, _ = callback["message"].(map[string]any)
	}
	return int64(numberValue(message["date"])) > since
}

type pollHealth struct {
	fails      int
	lastLog    time.Time
	lastReason string
}

func (h *pollHealth) failure(e notify.PollError, now time.Time) (time.Duration, string) {
	h.fails++
	delay := time.Duration(min(60, 1<<min(h.fails-1, 6))) * time.Second
	if !e.Transient {
		delay = time.Minute
	}
	delay = max(delay, e.RetryAfter)
	if e.Transient && h.fails < 3 {
		return delay, ""
	}
	if !h.lastLog.IsZero() && now.Sub(h.lastLog) < 5*time.Minute && (e.Transient || e.Reason == h.lastReason) {
		return delay, ""
	}
	h.lastLog, h.lastReason = now, e.Reason
	return delay, fmt.Sprintf("%s。连续失败 %d 次，%s 后重试", e.Reason, h.fails, delay)
}

func (h *pollHealth) recovered() string {
	msg := ""
	if !h.lastLog.IsZero() {
		msg = fmt.Sprintf("Telegram 控制连接已恢复，之前连续失败 %d 次", h.fails)
	}
	*h = pollHealth{}
	return msg
}

// TelegramControl never retries side-effecting requests. getUpdates is
// retried at the same offset until a complete response is received.
func (w *Worker) TelegramControl(ctx context.Context) {
	var active telegramPollConfig
	var client *notify.TelegramClient
	var health pollHealth
	var retryAt time.Time
	closeClient := func() {
		if client != nil {
			client.HTTPClient.CloseIdleConnections()
			client = nil
		}
	}
	defer closeClient()
	for ctx.Err() == nil {
		cfg, err := w.pollConfig()
		if err == nil && active != cfg {
			closeClient()
			if cfg.token != active.token {
				retryAt = time.Time{}
			}
			active = cfg
			health = pollHealth{}
		}
		if err == nil && !cfg.enabled {
			if !sleepContext(ctx, 15*time.Second) {
				return
			}
			continue
		}
		if wait := time.Until(retryAt); wait > 0 {
			if !sleepContext(ctx, min(wait, 10*time.Second)) {
				return
			}
			continue
		}
		var problem notify.PollError
		if err != nil {
			problem.Reason = "Telegram 控制配置读取失败，请检查存储与凭据"
		}
		if err == nil && client == nil {
			client, err = notify.NewTelegramPollClient(cfg.token, cfg.mode, cfg.base, cfg.host, cfg.port, cfg.user, cfg.password)
			if err != nil {
				problem.Reason = "Telegram 控制客户端初始化失败，请检查代理配置"
			}
		}
		var updates []map[string]any
		started := time.Now()
		var offset int64
		if err == nil {
			offset, err = w.Store.TelegramCursor(telegramTokenFingerprint(cfg.token))
			if err != nil {
				problem.Reason = "Telegram 消息游标读取失败，已暂停本轮处理"
			}
		}
		if err == nil {
			updates, err = client.GetUpdates(ctx, offset+1)
			if ctx.Err() != nil {
				return
			}
			latest, readErr := w.pollConfig()
			if readErr != nil || latest != cfg {
				if readErr != nil {
					sleepContext(ctx, time.Second)
				}
				continue
			}
			if err != nil {
				problem = notify.PollFailure(err)
			}
		}
		if err != nil {
			closeClient()
			delay, msg := health.failure(problem, time.Now())
			if msg != "" {
				level := "warning"
				if !problem.Transient {
					level = "error"
				}
				w.Store.AddLog(level, msg)
			}
			retryAt = time.Now().Add(delay + time.Duration(rand.IntN(400))*time.Millisecond)
			continue
		}
		if msg := health.recovered(); msg != "" {
			w.Store.AddLog("info", msg)
		}
		_ = w.Store.CleanupTelegramActionTokens()
		startOffset := offset
		for _, update := range updates {
			id := int64(numberValue(update["update_id"]))
			if id <= offset {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			if latest, e := w.pollConfig(); e != nil || latest != cfg {
				break
			}
			// Persist first. Do not execute an uncheckpointed command.
			if e := w.Store.SetTelegramState("last_update_id", strconv.FormatInt(id, 10)); e != nil {
				w.Store.AddLog("error", "Telegram 消息游标保存失败，本次未执行指令")
				retryAt = time.Now().Add(10 * time.Second)
				break
			}
			offset = id
			if !telegramCurrentUpdate(update, cfg.since) {
				continue
			}
			if e := w.handleTelegramUpdate(ctx, client, update); e != nil && ctx.Err() == nil {
				w.Store.AddLog("error", "Telegram 控制指令处理失败: "+e.Error())
			}
		}
		if offset == startOffset && time.Since(started) < time.Second {
			if !sleepContext(ctx, time.Second-time.Since(started)) {
				return
			}
		}
	}
}
