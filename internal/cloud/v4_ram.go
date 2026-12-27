package cloud

import (
	"context"
	"strings"
	"time"
)

// RAMAccessKeyInfo summarizes an Alibaba Cloud RAM AccessKey for age/rotation auditing.
type RAMAccessKeyInfo struct {
	AccessKeyID string `json:"accessKeyId"`
	Status      string `json:"status"`
	CreateDate  string `json:"createDate"`
	AgeDays     int    `json:"ageDays"`
	AgeKnown    bool   `json:"ageKnown"`
	OldWarning  bool   `json:"oldWarning"`
}

// ListRAMAccessKeys calls RAM 2015-05-01 ListAccessKeys (passing UserName only
// when non-empty) and computes key age in days with OldWarning flagged at >= 180 days.
func (s *Service) ListRAMAccessKeys(ctx context.Context, userName string) ([]RAMAccessKeyInfo, error) {
	ram, err := s.RAMClient()
	if err != nil {
		return nil, err
	}
	params := map[string]string{}
	if u := strings.TrimSpace(userName); u != "" {
		params["UserName"] = u
	}
	res, err := ram.Call(ctx, "ListAccessKeys", params)
	if err != nil {
		return nil, err
	}
	rows := mapsAt(res, "AccessKeys.AccessKey")
	now := time.Now().UTC()
	out := make([]RAMAccessKeyInfo, 0, len(rows))
	for _, row := range rows {
		akID := firstString(row, "AccessKeyId")
		if akID == "" {
			continue
		}
		rawDate := firstString(row, "CreateDate")
		createDate := normalizeAliyunTime(rawDate)
		if createDate == "" {
			createDate = rawDate
		}
		ageDays := 0
		t, valid := ParseAliyunTime(rawDate)
		known := valid && !t.After(now)
		if known {
			days := int(now.Sub(t).Hours() / 24)
			if days > 0 {
				ageDays = days
			}
		}
		out = append(out, RAMAccessKeyInfo{
			AccessKeyID: akID,
			Status:      firstString(row, "Status"),
			CreateDate:  createDate,
			AgeDays:     ageDays,
			AgeKnown:    known, OldWarning: known && ageDays >= 180,
		})
	}
	return out, nil
}
