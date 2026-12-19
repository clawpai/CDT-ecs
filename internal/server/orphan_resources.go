package server

import (
	"net/http"
	"strings"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/worker"
)

type OrphanAuditItem = worker.OrphanAuditItem

func (s *Server) groupCloudFactory() func(app.AccountGroup) cloud.Client {
	if s.CloudFactory == nil {
		return nil
	}
	return func(g app.AccountGroup) cloud.Client {
		return s.CloudFactory(app.Account{
			AccessKeyID:     g.AccessKeyID,
			AccessKeySecret: g.AccessKeySecret,
			RegionID:        g.RegionID,
			SiteType:        g.SiteType,
		})
	}
}

func (s *Server) scanOrphanResources(w http.ResponseWriter, r *http.Request) {
	res, err := worker.ScanOrphanResources(r.Context(), s.Store, s.Cloud, s.groupCloudFactory())
	if err != nil {
		s.error(w, http.StatusInternalServerError, "扫描隐形扣费资源失败: "+err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":         true,
		"scannedAt":       res.ScannedAt,
		"count":           len(res.Items),
		"items":           res.Items,
		"wasteByCurrency": res.WasteByCurrency,
		"warnings":        res.Warnings,
	})
}

func (s *Server) cleanupOrphanResource(w http.ResponseWriter, r *http.Request, data map[string]any) {
	req := worker.OrphanCleanupRequest{
		Kind:       strings.TrimSpace(stringValue(data["kind"])),
		GroupKey:   strings.TrimSpace(stringValue(data["groupKey"])),
		RegionID:   strings.TrimSpace(stringValue(data["regionId"])),
		ResourceID: strings.TrimSpace(stringValue(data["resourceId"])),
		AccountID:  int64(number(data["accountId"], 0)),
	}
	if req.RegionID != "" && !app.ValidRegionID(req.RegionID) {
		s.error(w, http.StatusBadRequest, "地域 ID 格式无效")
		return
	}
	msg, err := worker.CleanupOrphanResource(r.Context(), s.Store, s.Cloud, s.groupCloudFactory(), req)
	if err != nil {
		status := http.StatusBadRequest
		errMsg := err.Error()
		for _, kw := range []string{
			"演练模式", "保留回退", "删除保护", "软熔断", "受控实例",
			"抢占式重建模板", "禁止直接释放", "禁止删除", "禁止修改",
			"不可直接释放", "正在释放", "缺失状态", "共享带宽包", "包年包月", "已绑定实例",
		} {
			if strings.Contains(errMsg, kw) {
				status = http.StatusConflict
				break
			}
		}
		s.error(w, status, errMsg)
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": msg})
}
