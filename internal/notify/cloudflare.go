package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

const cloudflareMaxPages = 20

type CloudflareClient struct {
	Token      string
	ZoneID     string
	ZoneName   string
	BaseURL    string
	HTTPClient *http.Client
	Proxied    bool
	TTL        int
}

func NewCloudflareClient(token, zoneID, zoneName string) *CloudflareClient {
	return &CloudflareClient{
		Token:    strings.TrimSpace(token),
		ZoneID:   strings.TrimSpace(zoneID),
		ZoneName: normalizeDomain(zoneName),
		BaseURL:  "https://api.cloudflare.com/client/v4",
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func CloudflareUpdate(ctx context.Context, token, zoneID, name, address string, proxied bool) error {
	return CloudflareUpdateRecord(ctx, token, zoneID, "", name, address, proxied)
}

func CloudflareUpdateRecord(ctx context.Context, token, zoneID, zoneName, name, address string, proxied bool) error {
	client := NewCloudflareClient(token, zoneID, zoneName)
	return client.Update(ctx, name, address, proxied)
}

func CloudflareDelete(ctx context.Context, token, zoneID, name string) error {
	return CloudflareDeleteRecord(ctx, token, zoneID, "", name)
}

func CloudflareDeleteRecord(ctx context.Context, token, zoneID, zoneName, name string) error {
	client := NewCloudflareClient(token, zoneID, zoneName)
	return client.Delete(ctx, name)
}

// CloudflareSyncMultiA synchronizes one hostname to match an exact set of IPv4
// addresses, supporting multi-instance DNS round-robin and failover eviction.
func CloudflareSyncMultiA(ctx context.Context, token, zoneID, zoneName, name string, addresses []string, proxied bool) error {
	return CloudflareSyncMultiAWithTTL(ctx, token, zoneID, zoneName, name, addresses, proxied, 0)
}

func CloudflareSyncMultiAWithTTL(ctx context.Context, token, zoneID, zoneName, name string, addresses []string, proxied bool, ttl int) error {
	client := NewCloudflareClient(token, zoneID, zoneName)
	return client.SyncMultiAWithTTL(ctx, name, addresses, proxied, ttl)
}

// CloudflareSyncMultiAAAA synchronizes one hostname to match an exact set of
// IPv6 (AAAA) addresses without touching A, TXT, CNAME, or sibling hosts.
func CloudflareSyncMultiAAAA(ctx context.Context, token, zoneID, zoneName, name string, addresses []string, proxied bool) error {
	return CloudflareSyncMultiAAAAWithTTL(ctx, token, zoneID, zoneName, name, addresses, proxied, 0)
}

func CloudflareSyncMultiAAAAWithTTL(ctx context.Context, token, zoneID, zoneName, name string, addresses []string, proxied bool, ttl int) error {
	client := NewCloudflareClient(token, zoneID, zoneName)
	return client.SyncMultiAAAAWithTTL(ctx, name, addresses, proxied, ttl)
}

func (c *CloudflareClient) Update(ctx context.Context, name, address string, proxied bool) error {
	if err := c.validate(name, address); err != nil {
		return err
	}
	zoneID, err := c.resolveZone(ctx)
	if err != nil {
		return err
	}
	records, err := c.records(ctx, zoneID, name)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"type":    "A",
		"name":    strings.ToLower(strings.TrimSuffix(name, ".")),
		"content": address,
		"ttl":     1,
		"proxied": proxied,
		"comment": "Managed by ECS 控制台",
	}
	method, endpoint := http.MethodPost, c.endpoint(zoneID, "/dns_records")
	if len(records) > 0 {
		method = http.MethodPut
		endpoint = c.endpoint(zoneID, "/dns_records/"+url.PathEscape(records[0].ID))
	}
	var response apiResponse
	if err := c.requestJSON(ctx, method, endpoint, payload, &response); err != nil {
		return err
	}
	if !response.Success {
		return fmt.Errorf("Cloudflare 更新记录失败: %s", response.errorText())
	}
	return nil
}

func (c *CloudflareClient) SyncA(ctx context.Context, host string, ips []string) error {
	return c.SyncMultiAWithTTL(ctx, host, ips, c.Proxied, c.TTL)
}

// SyncAAAA manages only AAAA records for host, preserving A, TXT, CNAME, and sibling hosts.
func (c *CloudflareClient) SyncAAAA(ctx context.Context, host string, ipv6s []string) error {
	return c.SyncMultiAAAAWithTTL(ctx, host, ipv6s, c.Proxied, c.TTL)
}

func (c *CloudflareClient) SyncMultiA(ctx context.Context, name string, addresses []string, proxied bool) error {
	return c.SyncMultiAWithTTL(ctx, name, addresses, proxied, 0)
}

func (c *CloudflareClient) SyncMultiAWithTTL(ctx context.Context, name string, addresses []string, proxied bool, ttl int) error {
	return c.syncMultiRecordsWithTTL(ctx, "A", name, addresses, proxied, ttl)
}

func (c *CloudflareClient) SyncMultiAAAA(ctx context.Context, name string, addresses []string, proxied bool) error {
	return c.SyncMultiAAAAWithTTL(ctx, name, addresses, proxied, 0)
}

func (c *CloudflareClient) SyncMultiAAAAWithTTL(ctx context.Context, name string, addresses []string, proxied bool, ttl int) error {
	return c.syncMultiRecordsWithTTL(ctx, "AAAA", name, addresses, proxied, ttl)
}

func (c *CloudflareClient) syncMultiRecordsWithTTL(ctx context.Context, recordType, name string, addresses []string, proxied bool, ttl int) error {
	if c == nil || strings.TrimSpace(c.Token) == "" {
		return fmt.Errorf("Cloudflare token 不能为空")
	}
	normalizedName := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	if normalizedName == "" {
		return fmt.Errorf("Cloudflare 记录名不能为空")
	}
	recordType = strings.ToUpper(strings.TrimSpace(recordType))
	if recordType != "A" && recordType != "AAAA" {
		return fmt.Errorf("不支持的 Cloudflare 记录类型: %s", recordType)
	}
	effectiveTTL := 1
	if !proxied && ttl >= 60 {
		effectiveTTL = ttl
		if effectiveTTL > 86400 {
			effectiveTTL = 86400
		}
	}
	desired := make(map[string]bool)
	ordered := make([]string, 0, len(addresses))
	for _, raw := range addresses {
		rawTrimmed := strings.TrimSpace(raw)
		if recordType == "A" && rawTrimmed == "" {
			continue
		}
		var canon string
		if recordType == "AAAA" {
			v, err := normalizePublicIPv6(rawTrimmed)
			if err != nil {
				return err
			}
			canon = v
		} else {
			if err := c.validate(normalizedName, rawTrimmed); err != nil {
				return err
			}
			canon = rawTrimmed
		}
		if desired[canon] {
			continue
		}
		desired[canon] = true
		ordered = append(ordered, canon)
	}
	zoneID, err := c.resolveZone(ctx)
	if err != nil {
		return err
	}
	existing, err := c.recordsByType(ctx, zoneID, normalizedName, recordType)
	if err != nil {
		return err
	}
	var stale []string
	var toUpdate []cloudflareRecord
	present := make(map[string]cloudflareRecord, len(existing))
	for _, rec := range existing {
		canonContent, ok := canonicalRecordIP(recordType, rec.Content)
		if ok && desired[canonContent] {
			if _, dup := present[canonContent]; dup {
				stale = append(stale, rec.ID)
			} else {
				rec.Content = canonContent
				present[canonContent] = rec
				ttlMismatch := !proxied && ttl > 0 && rec.TTL != effectiveTTL
				if rec.Proxied != proxied || ttlMismatch {
					toUpdate = append(toUpdate, rec)
				}
			}
			continue
		}
		stale = append(stale, rec.ID)
	}
	// 1. Create missing records first (zero-downtime).
	for _, addr := range ordered {
		if _, ok := present[addr]; ok {
			continue
		}
		payload := map[string]any{
			"type":    recordType,
			"name":    normalizedName,
			"content": addr,
			"ttl":     effectiveTTL,
			"proxied": proxied,
			"comment": "Managed by ECS 控制台",
		}
		var createResp apiResponse
		if err := c.requestJSON(ctx, http.MethodPost, c.endpoint(zoneID, "/dns_records"), payload, &createResp); err != nil {
			return err
		}
		if !createResp.Success {
			return fmt.Errorf("Cloudflare 创建记录失败: %s", createResp.errorText())
		}
	}
	// 2. Update proxied/TTL on kept records in-place.
	for _, rec := range toUpdate {
		payload := map[string]any{
			"type":    recordType,
			"name":    normalizedName,
			"content": rec.Content,
			"ttl":     effectiveTTL,
			"proxied": proxied,
			"comment": "Managed by ECS 控制台",
		}
		var putResp apiResponse
		if err := c.requestJSON(ctx, http.MethodPut, c.endpoint(zoneID, "/dns_records/"+url.PathEscape(rec.ID)), payload, &putResp); err != nil {
			return err
		}
		if !putResp.Success {
			return fmt.Errorf("更新解析失败: %s", putResp.errorText())
		}
	}
	// 3. Delete stale/duplicate records of recordType only.
	for _, id := range stale {
		var resp apiResponse
		if err := c.requestJSON(ctx, http.MethodDelete, c.endpoint(zoneID, "/dns_records/"+url.PathEscape(id)), nil, &resp); err != nil {
			return err
		}
		if !resp.Success {
			return fmt.Errorf("清理旧解析失败: %s", resp.errorText())
		}
	}
	return nil
}

func (c *CloudflareClient) Delete(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("Cloudflare 记录名不能为空")
	}
	zoneID, err := c.resolveZone(ctx)
	if err != nil {
		return err
	}
	records, err := c.records(ctx, zoneID, name)
	if err != nil {
		return err
	}
	for _, record := range records {
		var response apiResponse
		if err := c.requestJSON(ctx, http.MethodDelete, c.endpoint(zoneID, "/dns_records/"+url.PathEscape(record.ID)), nil, &response); err != nil {
			return err
		}
		if !response.Success {
			return fmt.Errorf("Cloudflare 删除记录失败: %s", response.errorText())
		}
	}
	return nil
}

type cloudflareRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl"`
}

type apiResponse struct {
	Success bool             `json:"success"`
	Errors  []map[string]any `json:"errors"`
	Result  json.RawMessage  `json:"result"`
}

func (r apiResponse) errorText() string {
	if len(r.Errors) == 0 {
		return "未知错误"
	}
	items := make([]string, 0, len(r.Errors))
	for _, item := range r.Errors {
		if message, ok := item["message"].(string); ok {
			items = append(items, message)
		}
	}
	if len(items) == 0 {
		return "未知错误"
	}
	return strings.Join(items, "; ")
}

func (c *CloudflareClient) records(ctx context.Context, zoneID, name string) ([]cloudflareRecord, error) {
	return c.recordsByType(ctx, zoneID, name, "A")
}

func (c *CloudflareClient) recordsByType(ctx context.Context, zoneID, name, recordType string) ([]cloudflareRecord, error) {
	normalizedName := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	recordType = strings.ToUpper(strings.TrimSpace(recordType))
	var matched []cloudflareRecord
	for page := 1; page <= cloudflareMaxPages; page++ {
		var response struct {
			apiResponse
			Result     []cloudflareRecord `json:"result"`
			ResultInfo struct {
				Page       int `json:"page"`
				PerPage    int `json:"per_page"`
				TotalPages int `json:"total_pages"`
			} `json:"result_info"`
		}
		query := "/dns_records?type=" + url.QueryEscape(recordType) + "&name=" + url.QueryEscape(normalizedName) + "&per_page=100"
		if page > 1 {
			query += "&page=" + strconv.Itoa(page)
		}
		endpoint := c.endpoint(zoneID, query)
		if err := c.requestJSON(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
			return nil, err
		}
		if !response.Success {
			return nil, fmt.Errorf("Cloudflare 查询记录失败: %s", response.errorText())
		}
		for _, rec := range response.Result {
			if rec.Type != "" && !strings.EqualFold(strings.TrimSpace(rec.Type), recordType) {
				continue
			}
			if rec.Name != "" && !strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(rec.Name), "."), normalizedName) {
				continue
			}
			matched = append(matched, rec)
		}
		if response.ResultInfo.TotalPages <= page {
			return matched, nil
		}
	}
	return nil, fmt.Errorf("Cloudflare 查询记录超过最大分页上限（%d 页）", cloudflareMaxPages)
}

func (c *CloudflareClient) resolveZone(ctx context.Context) (string, error) {
	if c.ZoneID != "" {
		return c.ZoneID, nil
	}
	if c.ZoneName == "" {
		return "", fmt.Errorf("Cloudflare Zone ID 或 DDNS 根域名不能为空")
	}
	var response struct {
		apiResponse
		Result []struct {
			ID string `json:"id"`
		} `json:"result"`
	}
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/zones?name=" + url.QueryEscape(c.ZoneName) + "&status=active&per_page=1"
	if err := c.requestJSON(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return "", err
	}
	if !response.Success || len(response.Result) == 0 || response.Result[0].ID == "" {
		return "", fmt.Errorf("Cloudflare 未找到域名 %s 对应的 Zone", c.ZoneName)
	}
	c.ZoneID = response.Result[0].ID
	return c.ZoneID, nil
}

func (c *CloudflareClient) requestJSON(ctx context.Context, method, endpoint string, payload any, output any) error {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = app.NewSafeHTTPClient(15*time.Second, false)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("Cloudflare unexpected redirect HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("Cloudflare HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if err := json.Unmarshal(raw, output); err != nil {
		return err
	}
	return nil
}

func (c *CloudflareClient) endpoint(zoneID, path string) string {
	return strings.TrimRight(c.BaseURL, "/") + "/zones/" + url.PathEscape(zoneID) + path
}

func (c *CloudflareClient) validate(name, address string) error {
	if c.Token == "" {
		return fmt.Errorf("Cloudflare token 不能为空")
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("Cloudflare 记录名不能为空")
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(address))
	if err != nil || !addr.Is4() || !app.IsPublicRoutableIP(net.IP(addr.AsSlice())) {
		return fmt.Errorf("公网 IP 为空或不是公网 IPv4")
	}
	return nil
}

func normalizeDomain(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, "http://")
	value = strings.TrimPrefix(value, "https://")
	if index := strings.IndexByte(value, '/'); index >= 0 {
		value = value[:index]
	}
	return strings.Trim(value, ".")
}
