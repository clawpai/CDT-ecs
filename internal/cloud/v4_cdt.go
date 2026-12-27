package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const bytesPerGiB = 1024 * 1024 * 1024

// CDTServiceStatus describes whether Cloud Data Transfer (CDT) and optionally
// CDT cross-border transfer are enabled on the Alibaba Cloud account.
type CDTServiceStatus struct {
	Enabled            bool  `json:"enabled"`
	CrossBorderEnabled bool  `json:"crossBorderEnabled"`
	CrossBorderKnown   bool  `json:"crossBorderKnown"`
	CheckedAt          int64 `json:"checkedAt"`
}

// CDTProductTraffic reports CDT internet outbound traffic attributed to a
// specific Alibaba Cloud product within a region.
type CDTProductTraffic struct {
	Product   string  `json:"product"`
	TrafficGB float64 `json:"trafficGb"`
}

// CDTRegionTraffic reports CDT internet outbound traffic for a single region.
type CDTRegionTraffic struct {
	RegionID  string              `json:"regionId"`
	TrafficGB float64             `json:"trafficGb"`
	Overseas  bool                `json:"overseas"`
	Products  []CDTProductTraffic `json:"products,omitempty"`
}

// GetCDTServiceStatus queries CDT activation status via GetCdtServiceStatus and
// best-effort checks cross-border status via GetCdtCbServiceStatus (ignoring
// cross-border errors when the RAM policy only allows base CDT read access).
func (s *Service) GetCDTServiceStatus(ctx context.Context) (*CDTServiceStatus, error) {
	if s == nil || s.CDT == nil {
		return nil, fmt.Errorf("CDT client is not configured")
	}
	res, err := s.CDT.Call(ctx, "GetCdtServiceStatus", nil)
	if err != nil {
		return nil, err
	}
	enabled, valid := res["Enabled"].(bool)
	if !valid {
		return nil, fmt.Errorf("CDT 开通状态未知，响应缺少布尔型 Enabled")
	}
	status := &CDTServiceStatus{
		Enabled:   enabled,
		CheckedAt: time.Now().Unix(),
	}
	if cbRes, cbErr := s.CDT.Call(ctx, "GetCdtCbServiceStatus", nil); cbErr == nil && cbRes != nil {
		status.CrossBorderEnabled, status.CrossBorderKnown = cbRes["Enabled"].(bool)
	}
	return status, nil
}

// OpenCDTService activates Cloud Data Transfer (CDT) for the account and
// returns the resulting OrderId.
func (s *Service) OpenCDTService(ctx context.Context) (string, error) {
	if s == nil || s.CDT == nil {
		return "", fmt.Errorf("CDT client is not configured")
	}
	res, err := s.CDT.Call(ctx, "OpenCdtService", nil)
	if err != nil {
		return "", err
	}
	return idStringValue(res["OrderId"]), nil
}

func idStringValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return ""
		}
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return strings.TrimSpace(x.String())
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

// GetCDTTrafficBreakdown returns per-region (and optional per-product) CDT
// internet outbound traffic in GiB, sorted by TrafficGB descending.
func (s *Service) GetCDTTrafficBreakdown(ctx context.Context) ([]CDTRegionTraffic, error) {
	if s == nil || s.CDT == nil {
		return nil, fmt.Errorf("CDT client is not configured")
	}
	result, err := s.CDT.Call(ctx, "ListCdtInternetTraffic", nil)
	if err != nil {
		return nil, err
	}
	rawDetails, exists := result["TrafficDetails"]
	if !exists || rawDetails == nil {
		return nil, fmt.Errorf("CDT response missing TrafficDetails")
	}
	details, ok := rawDetails.([]any)
	if !ok {
		if raw, isString := rawDetails.(string); isString {
			if unmarshalErr := json.Unmarshal([]byte(raw), &details); unmarshalErr != nil {
				return nil, fmt.Errorf("CDT TrafficDetails invalid JSON: %w", unmarshalErr)
			}
			if details == nil {
				return nil, fmt.Errorf("CDT response missing TrafficDetails")
			}
			ok = true
		}
	}
	if !ok {
		return nil, fmt.Errorf("CDT response missing TrafficDetails")
	}
	if len(details) == 0 {
		return []CDTRegionTraffic{}, nil
	}

	type regionAgg struct {
		bytes    float64
		products map[string]float64
	}
	byRegion := make(map[string]*regionAgg, len(details))

	for _, raw := range details {
		item, valid := raw.(map[string]any)
		region := strings.TrimSpace(stringValue(item["BusinessRegionId"]))
		n, parseErr := strconv.ParseFloat(fmt.Sprint(item["Traffic"]), 64)
		if !valid || region == "" || !strings.Contains(region, "-") || parseErr != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) || n > 9e18 {
			return nil, fmt.Errorf("CDT 流量明细异常，等待有效采样")
		}
		agg, found := byRegion[region]
		if !found {
			agg = &regionAgg{}
			byRegion[region] = agg
		}
		agg.bytes += n

		for _, prod := range parseCDTProductTrafficDetails(item["ProductTrafficDetails"]) {
			if agg.products == nil {
				agg.products = make(map[string]float64)
			}
			agg.products[prod.product] += prod.bytes
		}
	}

	out := make([]CDTRegionTraffic, 0, len(byRegion))
	for region, agg := range byRegion {
		entry := CDTRegionTraffic{
			RegionID:  region,
			TrafficGB: agg.bytes / bytesPerGiB,
			Overseas:  overseasRegion(region),
		}
		if len(agg.products) > 0 {
			prods := make([]CDTProductTraffic, 0, len(agg.products))
			for name, b := range agg.products {
				prods = append(prods, CDTProductTraffic{
					Product:   name,
					TrafficGB: b / bytesPerGiB,
				})
			}
			sort.Slice(prods, func(i, j int) bool {
				if prods[i].TrafficGB != prods[j].TrafficGB {
					return prods[i].TrafficGB > prods[j].TrafficGB
				}
				return prods[i].Product < prods[j].Product
			})
			entry.Products = prods
		}
		out = append(out, entry)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].TrafficGB != out[j].TrafficGB {
			return out[i].TrafficGB > out[j].TrafficGB
		}
		return out[i].RegionID < out[j].RegionID
	})
	return out, nil
}

type rawProductTraffic struct {
	product string
	bytes   float64
}

func parseCDTProductTrafficDetails(raw any) []rawProductTraffic {
	if raw == nil {
		return nil
	}
	var rows []any
	switch v := raw.(type) {
	case []any:
		rows = v
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" || trimmed == "[]" || trimmed == "null" {
			return nil
		}
		if err := json.Unmarshal([]byte(trimmed), &rows); err != nil {
			return nil
		}
	default:
		return nil
	}
	out := make([]rawProductTraffic, 0, len(rows))
	for _, entry := range rows {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		prod := strings.TrimSpace(firstString(m, "Product", "ProductCode"))
		if prod == "" {
			continue
		}
		n, err := strconv.ParseFloat(fmt.Sprint(m["Traffic"]), 64)
		if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) || n > 9e18 {
			continue
		}
		out = append(out, rawProductTraffic{product: prod, bytes: n})
	}
	return out
}
