package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
)

func parseLabelTags(raw any) []string {
	switch v := raw.(type) {
	case nil:
		return []string{}
	case string:
		return app.SplitTags(v)
	case []string:
		return app.SplitTags(strings.Join(v, ","))
	case []any:
		limit := len(v)
		if limit > 64 {
			limit = 64
		}
		parts := make([]string, 0, limit)
		for i := 0; i < limit; i++ {
			if s := stringValue(v[i]); s != "" {
				parts = append(parts, s)
			}
		}
		return app.SplitTags(strings.Join(parts, ","))
	default:
		return []string{}
	}
}

func akTail(key string) string {
	key = strings.TrimSpace(key)
	if len(key) >= 4 {
		return key[len(key)-4:]
	}
	return ""
}

func (s *Server) saveInstanceLabel(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], number(data["id"], 0)))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "请选择有效实例")
		return
	}
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}

	customName := acc.CustomName
	if rawName, hasName := data["customName"]; hasName {
		customName = app.TruncateRunes(stringValue(rawName), 60)
	}
	customTags := acc.CustomTags
	if rawTags, hasTags := data["customTags"]; hasTags {
		tags := parseLabelTags(rawTags)
		customTags = app.JoinTags(tags)
	}
	customNote := acc.CustomNote
	if rawNote, hasNote := data["customNote"]; hasNote {
		customNote = app.TruncateRunes(stringValue(rawNote), 300)
	}
	colorTag := acc.ColorTag
	if rawColor, hasColor := data["colorTag"]; hasColor {
		colorTag = app.NormalizeColorTag(stringValue(rawColor))
	}

	if err := s.Store.UpdateInstanceLabel(acc.ID, customName, customTags, customNote, colorTag); err != nil {
		s.error(w, http.StatusInternalServerError, "保存实例标识失败: "+err.Error())
		return
	}
	acc.CustomName = customName
	acc.CustomTags = customTags
	acc.CustomNote = customNote
	acc.ColorTag = colorTag

	cloudSynced := false
	cloudWarning := ""
	if truthy(data["syncCloudName"]) && customName != "" {
		if s.Store.GetSetting("dry_run", "0") == "1" {
			cloudWarning = "当前处于模拟演练模式，已保存面板别名但未同步修改云端实例名"
		} else if s.isOperationLocked(*acc) {
			cloudWarning = "实例当前处于缺失、释放或换 IP 锁定状态，已保存面板别名但未同步修改云端实例名"
		} else {
			svc := s.serviceForAccount(*acc)
			if svc == nil {
				cloudWarning = "面板别名已保存，但云端客户端未配置，未同步修改云端实例名"
			} else {
				ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
				syncErr := svc.ModifyInstanceAttribute(ctx, acc.RegionID, acc.InstanceID, cloud.ModifyInstanceAttrRequest{
					InstanceName: customName,
				})
				cancel()
				if syncErr != nil {
					cloudWarning = "面板别名已保存，但云端改名失败（可能缺少 ecs:ModifyInstanceAttribute 权限或名称不符阿里云规则）: " + app.RedactLogMessage(syncErr.Error())
				} else {
					cloudSynced = true
					acc.InstanceName = customName
					_ = s.Store.UpdateInstanceAttr(acc.ID, customName, nil)
				}
			}
		}
	}

	msg := "实例标识已保存"
	if cloudSynced {
		msg = "面板别名与云端实例名已同步保存"
	} else if cloudWarning != "" {
		msg = "面板标识已保存（云端实例名未同步）"
	}

	s.Store.AddLog("info", fmt.Sprintf("更新实例标识：%s（alias=%s, color=%s, tags=%s, cloudSynced=%v）",
		accountDisplay(*acc), fallback(customName, "-"), fallback(colorTag, "-"), fallback(customTags, "-"), cloudSynced))

	outTags := app.SplitTags(acc.CustomTags)
	if outTags == nil {
		outTags = []string{}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"accountId":    acc.ID,
			"customName":   acc.CustomName,
			"displayName":  acc.DisplayName(),
			"customTags":   outTags,
			"customNote":   acc.CustomNote,
			"colorTag":     acc.ColorTag,
			"instanceName": acc.InstanceName,
		},
		"cloudSynced":  cloudSynced,
		"cloudWarning": cloudWarning,
		"message":      msg,
	})
}

func (s *Server) batchLabelInstances(w http.ResponseWriter, data map[string]any) {
	ids := parseInt64Slice(data["accountIds"])
	if len(ids) == 0 {
		s.error(w, http.StatusBadRequest, "请至少选择一个实例")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(stringValue(data["mode"])))
	switch mode {
	case "add_tags", "set_tags", "clear_tags", "set_color":
	default:
		s.error(w, http.StatusBadRequest, "无效的批量标识操作模式")
		return
	}
	rawTags := data["tags"]
	if rawTags == nil {
		rawTags = data["customTags"]
	}
	tags := parseLabelTags(rawTags)
	if mode == "add_tags" && len(tags) == 0 {
		s.error(w, http.StatusBadRequest, "请至少输入一个有效标签")
		return
	}
	colorTag := app.NormalizeColorTag(stringValue(data["colorTag"]))

	updated, err := s.Store.BatchUpdateInstanceLabels(ids, mode, tags, colorTag)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("批量更新实例标识：mode=%s, updated=%d", mode, updated))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"updated": updated,
		"message": fmt.Sprintf("已更新 %d 台实例的标识信息", updated),
	})
}

func (s *Server) saveAccountGroupLabel(w http.ResponseWriter, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" {
		s.error(w, http.StatusBadRequest, "缺少账号组标识")
		return
	}
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取账号组失败: "+err.Error())
		return
	}
	var existing *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == groupKey {
			existing = &groups[i]
			break
		}
	}
	if existing == nil {
		s.error(w, http.StatusNotFound, "账号组不存在")
		return
	}
	remark := existing.Remark
	if rawRemark, hasRemark := data["remark"]; hasRemark {
		remark = app.TruncateRunes(stringValue(rawRemark), 40)
	}
	colorTag := existing.ColorTag
	if rawColor, hasColor := data["colorTag"]; hasColor {
		colorTag = app.NormalizeColorTag(stringValue(rawColor))
	}
	note := existing.Note
	if rawNote, hasNote := data["note"]; hasNote {
		note = app.TruncateRunes(stringValue(rawNote), 200)
	}

	group, err := s.Store.UpdateAccountGroupLabel(groupKey, remark, colorTag, note)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "不存在") {
			status = http.StatusNotFound
		}
		s.error(w, status, err.Error())
		return
	}
	group.AccessKeySecret = ""

	s.Store.AddLog("info", fmt.Sprintf("更新账号组标识：%s（remark=%s, color=%s）",
		group.GroupKey, fallback(group.Remark, "-"), fallback(group.ColorTag, "-")))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    group,
		"message": "账号标识已保存并同步至关联实例",
	})
}
