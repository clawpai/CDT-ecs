package notify

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

const (
	defaultAliDNSEndpoint = "https://alidns.aliyuncs.com/"
	alidnsAPIVersion      = "2015-01-09"
	alidnsPageSize        = 500
	alidnsMaxPages        = 20
)

type alidnsRecord struct {
	RecordId string `json:"RecordId"`
	RR       string `json:"RR"`
	Type     string `json:"Type"`
	Value    string `json:"Value"`
	TTL      int64  `json:"TTL"`
	Line     string `json:"Line"`
	Status   string `json:"Status"`
}

type alidnsDescribeResponse struct {
	TotalCount    int `json:"TotalCount"`
	PageNumber    int `json:"PageNumber"`
	PageSize      int `json:"PageSize"`
	DomainRecords struct {
		Record []alidnsRecord `json:"Record"`
	} `json:"DomainRecords"`
}

type alidnsAPIError struct {
	Code       string
	Message    string
	HTTPStatus int
}

func (e *alidnsAPIError) Error() string {
	if e.Code != "" && e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	if e.Code != "" {
		return e.Code
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("HTTP %d", e.HTTPStatus)
}

type alidnsClient struct {
	accessKeyID     string
	accessKeySecret string
	endpoint        string
	httpCli         *http.Client
}

func (c *alidnsClient) do(ctx context.Context, action string, params map[string]string) ([]byte, error) {
	if c == nil || strings.TrimSpace(c.accessKeyID) == "" || strings.TrimSpace(c.accessKeySecret) == "" {
		return nil, fmt.Errorf("AliDNS 凭据未配置")
	}
	ep := strings.TrimSpace(c.endpoint)
	if ep == "" {
		ep = defaultAliDNSEndpoint
	}
	u, err := url.Parse(ep)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid endpoint", action)
	}
	if u.Path == "" {
		u.Path = "/"
	}

	values := url.Values{}
	values.Set("AccessKeyId", strings.TrimSpace(c.accessKeyID))
	values.Set("Action", action)
	values.Set("Format", "JSON")
	values.Set("SignatureMethod", "HMAC-SHA1")
	values.Set("SignatureNonce", alidnsNonce())
	values.Set("SignatureVersion", "1.0")
	values.Set("Timestamp", time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	values.Set("Version", alidnsAPIVersion)
	for k, v := range params {
		if v != "" {
			values.Set(k, v)
		}
	}

	canonical := alidnsCanonicalQuery(values)
	method := http.MethodGet
	if len(canonical) > 2048 {
		method = http.MethodPost
	}
	stringToSign := method + "&" + alidnsPercentEncode(u.Path) + "&" + alidnsPercentEncode(canonical)
	mac := hmac.New(sha1.New, []byte(strings.TrimSpace(c.accessKeySecret)+"&"))
	_, _ = mac.Write([]byte(stringToSign))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	signedQuery := canonical + "&Signature=" + alidnsPercentEncode(sig)

	var req *http.Request
	if method == http.MethodPost {
		u.RawQuery = ""
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(signedQuery))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	} else {
		u.RawQuery = signedQuery
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, unwrapURLError(err))
	}

	hc := c.httpCli
	if hc == nil {
		hc = app.NewSafeHTTPClient(15*time.Second, false)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, unwrapURLError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("%s: unexpected redirect response (HTTP %d)", action, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var errEnv struct {
		Code    string `json:"Code"`
		Message string `json:"Message"`
	}
	if err := json.Unmarshal(body, &errEnv); err != nil {
		return nil, fmt.Errorf("%s: invalid AliDNS response (HTTP %d): %w", action, resp.StatusCode, err)
	}
	code := strings.TrimSpace(errEnv.Code)
	if resp.StatusCode >= 400 || (code != "" && !strings.EqualFold(code, "200") && !strings.EqualFold(code, "OK") && !strings.EqualFold(code, "Success")) {
		return nil, &alidnsAPIError{
			Code:       code,
			Message:    strings.TrimSpace(errEnv.Message),
			HTTPStatus: resp.StatusCode,
		}
	}
	return body, nil
}

func (c *alidnsClient) describeDomainRecordsPage(ctx context.Context, zone, rrKeyWord, typeKeyWord string, pageNumber, pageSize int) (*alidnsDescribeResponse, error) {
	domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(zone)), ".")
	params := map[string]string{
		"DomainName": domain,
		"PageNumber": strconv.Itoa(pageNumber),
		"PageSize":   strconv.Itoa(pageSize),
	}
	if rrKeyWord != "" {
		params["RRKeyWord"] = rrKeyWord
	}
	if typeKeyWord != "" {
		params["TypeKeyWord"] = typeKeyWord
	}
	body, err := c.do(ctx, "DescribeDomainRecords", params)
	if err != nil {
		return nil, err
	}
	var out alidnsDescribeResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("DescribeDomainRecords: %w", err)
	}
	return &out, nil
}

// testConnection validates credentials and domain-record permissions using
// DescribeDomainRecords directly so RAM users without alidns:DescribeDomains still pass.
func (c *alidnsClient) testConnection(ctx context.Context, zone string) (int, error) {
	resp, err := c.describeDomainRecordsPage(ctx, zone, "", "", 1, 1)
	if err != nil {
		return 0, err
	}
	return resp.TotalCount, nil
}

func testAliDNSConnection(ctx context.Context, c *alidnsClient, zone string) (string, error) {
	domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(zone)), ".")
	total, err := c.testConnection(ctx, domain)
	if err != nil {
		return "", fmt.Errorf("阿里云 DNS 连接验证失败，请检查 AccessKey 权限与域名归属: %w", err)
	}
	return fmt.Sprintf("阿里云 DNS 连通成功 · 域名 %s（当前共 %d 条记录）", domain, total), nil
}

// AliDNS synchronizes A and AAAA records against Alibaba Cloud DNS RPC v1.
type AliDNS struct {
	AccessKeyID     string
	AccessKeySecret string
	Zone            string
	TTL             int
	Endpoint        string
	HTTPClient      *http.Client
}

func NewAliDNS(accessKeyID, accessKeySecret, zone string) *AliDNS {
	return &AliDNS{
		AccessKeyID:     strings.TrimSpace(accessKeyID),
		AccessKeySecret: strings.TrimSpace(accessKeySecret),
		Zone:            normalizeDomain(zone),
		Endpoint:        defaultAliDNSEndpoint,
	}
}

func (a *AliDNS) client() *alidnsClient {
	return &alidnsClient{
		accessKeyID:     strings.TrimSpace(a.AccessKeyID),
		accessKeySecret: strings.TrimSpace(a.AccessKeySecret),
		endpoint:        strings.TrimSpace(a.Endpoint),
		httpCli:         a.HTTPClient,
	}
}

func (a *AliDNS) SyncA(ctx context.Context, host string, ips []string) error {
	return a.SyncAWithTTL(ctx, host, ips, a.TTL)
}

func (a *AliDNS) SyncAWithTTL(ctx context.Context, host string, ips []string, ttl int) error {
	if a == nil || strings.TrimSpace(a.AccessKeyID) == "" || strings.TrimSpace(a.AccessKeySecret) == "" {
		return fmt.Errorf("AliDNS 凭据未配置")
	}
	normZone, _, sub, err := resolveHostInZone(a.Zone, host)
	if err != nil {
		return err
	}
	unique, err := normalizePublicIPv4List(ips)
	if err != nil {
		return err
	}
	return syncAliDNS(ctx, a.client(), normZone, sub, unique, ttl)
}

// SyncAAAA manages only Type == "AAAA" records for host with exact-RR filtering
// and full pagination, preserving A, TXT, CNAME, and sibling hosts.
func (a *AliDNS) SyncAAAA(ctx context.Context, host string, ipv6s []string) error {
	return a.SyncAAAAWithTTL(ctx, host, ipv6s, a.TTL)
}

func (a *AliDNS) SyncAAAAWithTTL(ctx context.Context, host string, ipv6s []string, ttl int) error {
	if a == nil || strings.TrimSpace(a.AccessKeyID) == "" || strings.TrimSpace(a.AccessKeySecret) == "" {
		return fmt.Errorf("AliDNS 凭据未配置")
	}
	normZone, _, sub, err := resolveHostInZone(a.Zone, host)
	if err != nil {
		return err
	}
	unique, err := normalizePublicIPv6List(ipv6s)
	if err != nil {
		return err
	}
	return syncAliDNSAAAA(ctx, a.client(), normZone, sub, unique, ttl)
}

func (c *alidnsClient) listDomainRecords(ctx context.Context, zone, sub string) ([]alidnsRecord, error) {
	return c.listDomainRecordsByType(ctx, zone, sub, "A")
}

func (c *alidnsClient) listDomainRecordsByType(ctx context.Context, zone, sub, recordType string) ([]alidnsRecord, error) {
	domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(zone)), ".")
	targetSub := strings.TrimSpace(sub)
	if targetSub == "" {
		targetSub = "@"
	}
	recordType = strings.ToUpper(strings.TrimSpace(recordType))
	var matched []alidnsRecord
	fetched := 0
	for page := 1; page <= alidnsMaxPages; page++ {
		resp, err := c.describeDomainRecordsPage(ctx, domain, targetSub, recordType, page, alidnsPageSize)
		if err != nil {
			return nil, err
		}
		records := resp.DomainRecords.Record
		fetched += len(records)
		for _, rec := range records {
			line := strings.TrimSpace(rec.Line)
			if strings.EqualFold(strings.TrimSpace(rec.RR), targetSub) &&
				strings.EqualFold(strings.TrimSpace(rec.Type), recordType) &&
				(line == "" || strings.EqualFold(line, "default")) {
				matched = append(matched, rec)
			}
		}
		if len(records) == 0 {
			if resp.TotalCount > 0 && fetched < resp.TotalCount {
				return nil, fmt.Errorf("AliDNS 查询分页不完整（已获取 %d/%d）", fetched, resp.TotalCount)
			}
			return matched, nil
		}
		if resp.TotalCount > 0 && fetched >= resp.TotalCount {
			return matched, nil
		}
		if resp.TotalCount <= 0 && len(records) < alidnsPageSize {
			return matched, nil
		}
	}
	return nil, fmt.Errorf("AliDNS 查询记录超过最大分页上限（%d 页）", alidnsMaxPages)
}

func (c *alidnsClient) addDomainRecord(ctx context.Context, domain, rr, ip string, ttl int64) error {
	return c.addDomainRecordByType(ctx, domain, rr, "A", ip, ttl)
}

func (c *alidnsClient) addDomainRecordByType(ctx context.Context, domain, rr, recordType, ip string, ttl int64) error {
	_, err := c.do(ctx, "AddDomainRecord", map[string]string{
		"DomainName": domain,
		"RR":         rr,
		"Type":       strings.ToUpper(strings.TrimSpace(recordType)),
		"Value":      ip,
		"TTL":        strconv.FormatInt(ttl, 10),
		"Line":       "default",
	})
	return err
}

func (c *alidnsClient) updateDomainRecord(ctx context.Context, rec alidnsRecord, rr string, ttl int64) error {
	return c.updateDomainRecordByType(ctx, rec, rr, "A", ttl)
}

func (c *alidnsClient) updateDomainRecordByType(ctx context.Context, rec alidnsRecord, rr, recordType string, ttl int64) error {
	params := map[string]string{
		"RecordId": rec.RecordId,
		"RR":       rr,
		"Type":     strings.ToUpper(strings.TrimSpace(recordType)),
		"Value":    strings.TrimSpace(rec.Value),
		"TTL":      strconv.FormatInt(ttl, 10),
	}
	if line := strings.TrimSpace(rec.Line); line != "" {
		params["Line"] = line
	}
	_, err := c.do(ctx, "UpdateDomainRecord", params)
	return err
}

func (c *alidnsClient) setDomainRecordStatus(ctx context.Context, recordID, status string) error {
	_, err := c.do(ctx, "SetDomainRecordStatus", map[string]string{
		"RecordId": recordID,
		"Status":   status,
	})
	return err
}

func (c *alidnsClient) deleteDomainRecord(ctx context.Context, recordID string) error {
	_, err := c.do(ctx, "DeleteDomainRecord", map[string]string{
		"RecordId": recordID,
	})
	return err
}

// syncAliDNS talks directly to Alibaba Cloud DNS RPC v1 with full pagination,
// exact RR/Type filtering, create-before-delete ordering, in-place TTL/status updates,
// and exact RecordId deletion.
func syncAliDNS(ctx context.Context, c *alidnsClient, zone, sub string, ips []string, ttl int) error {
	return syncAliDNSByType(ctx, c, zone, sub, "A", ips, ttl)
}

func syncAliDNSAAAA(ctx context.Context, c *alidnsClient, zone, sub string, ipv6s []string, ttl int) error {
	unique, err := normalizePublicIPv6List(ipv6s)
	if err != nil {
		return err
	}
	return syncAliDNSByType(ctx, c, zone, sub, "AAAA", unique, ttl)
}

func syncAliDNSByType(ctx context.Context, c *alidnsClient, zone, sub, recordType string, ips []string, ttl int) error {
	effectiveTTL := int64(600)
	if ttl >= 60 {
		effectiveTTL = int64(ttl)
		if effectiveTTL > 86400 {
			effectiveTTL = 86400
		}
	}
	domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(zone)), ".")
	targetSub := strings.TrimSpace(sub)
	if targetSub == "" {
		targetSub = "@"
	}
	recordType = strings.ToUpper(strings.TrimSpace(recordType))
	current, err := c.listDomainRecordsByType(ctx, domain, targetSub, recordType)
	if err != nil {
		return fmt.Errorf("AliDNS 查询失败，请检查域名和权限: %s", app.RedactLogMessage(err.Error()))
	}

	// Keep enabled records ahead of disabled duplicates so live traffic is preserved
	// while duplicate entries are cleaned up.
	ordered := make([]alidnsRecord, 0, len(current))
	for _, rec := range current {
		if !strings.EqualFold(strings.TrimSpace(rec.Status), "DISABLE") {
			ordered = append(ordered, rec)
		}
	}
	for _, rec := range current {
		if strings.EqualFold(strings.TrimSpace(rec.Status), "DISABLE") {
			ordered = append(ordered, rec)
		}
	}

	present := map[string]bool{}
	var remove, updateTTL, enableRecs []alidnsRecord
	for _, rec := range ordered {
		if !strings.EqualFold(strings.TrimSpace(rec.Type), recordType) || !strings.EqualFold(strings.TrimSpace(rec.RR), targetSub) {
			continue
		}
		val := strings.TrimSpace(rec.Value)
		if canon, ok := canonicalRecordIP(recordType, val); ok {
			val = canon
		}
		if slices.Contains(ips, val) && !present[val] {
			present[val] = true
			rec.Value = val
			if ttl > 0 && rec.TTL != effectiveTTL && !(effectiveTTL < 600 && rec.TTL == 600) {
				updateTTL = append(updateTTL, rec)
			}
			if strings.EqualFold(strings.TrimSpace(rec.Status), "DISABLE") {
				enableRecs = append(enableRecs, rec)
			}
		} else {
			remove = append(remove, rec)
		}
	}

	// 1. Create missing IPs first (zero-downtime).
	for _, ip := range ips {
		if present[ip] {
			continue
		}
		if err := c.addDomainRecordByType(ctx, domain, targetSub, recordType, ip, effectiveTTL); err != nil {
			if effectiveTTL < 600 && isAliDNSTTLFloorError(err) {
				if retryErr := c.addDomainRecordByType(ctx, domain, targetSub, recordType, ip, 600); retryErr == nil {
					continue
				} else {
					return fmt.Errorf("AliDNS 添加解析未成功，已保留旧地址: %s", app.RedactLogMessage(retryErr.Error()))
				}
			}
			return fmt.Errorf("AliDNS 添加解析未成功，已保留旧地址: %s", app.RedactLogMessage(err.Error()))
		}
	}

	// 2. Update TTL and re-enable disabled records in-place by exact RecordId.
	for _, rec := range updateTTL {
		if err := c.updateDomainRecordByType(ctx, rec, targetSub, recordType, effectiveTTL); err != nil && !isAliDNSDuplicateError(err) {
			if effectiveTTL < 600 && isAliDNSTTLFloorError(err) {
				if rec.TTL == 600 {
					continue
				}
				if retryErr := c.updateDomainRecordByType(ctx, rec, targetSub, recordType, 600); retryErr == nil || isAliDNSDuplicateError(retryErr) {
					continue
				} else {
					return fmt.Errorf("AliDNS 更新解析 TTL 失败，请检查记录: %s", app.RedactLogMessage(retryErr.Error()))
				}
			}
			return fmt.Errorf("AliDNS 更新解析 TTL 失败，请检查记录: %s", app.RedactLogMessage(err.Error()))
		}
	}
	for _, rec := range enableRecs {
		if err := c.setDomainRecordStatus(ctx, rec.RecordId, "Enable"); err != nil {
			return fmt.Errorf("AliDNS 重新启用解析失败，请检查记录: %s", app.RedactLogMessage(err.Error()))
		}
	}

	// 3. Always delete obsolete records by exact RecordId.
	for _, rec := range remove {
		if err := c.deleteDomainRecord(ctx, rec.RecordId); err != nil {
			return fmt.Errorf("AliDNS 清理旧解析失败，请检查记录: %s", app.RedactLogMessage(err.Error()))
		}
	}
	return nil
}

func isAliDNSTTLFloorError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *alidnsAPIError
	if errors.As(err, &apiErr) {
		code := strings.ToLower(apiErr.Code)
		msg := strings.ToLower(apiErr.Message)
		return strings.Contains(code, "ttl") || strings.Contains(msg, "ttl")
	}
	return strings.Contains(strings.ToLower(err.Error()), "ttl")
}

func isAliDNSDuplicateError(err error) bool {
	var apiErr *alidnsAPIError
	return errors.As(err, &apiErr) && strings.EqualFold(apiErr.Code, "DomainRecordDuplicate")
}

func alidnsCanonicalQuery(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key != "Signature" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		vals := append([]string(nil), values[key]...)
		sort.Strings(vals)
		for _, value := range vals {
			parts = append(parts, alidnsPercentEncode(key)+"="+alidnsPercentEncode(value))
		}
	}
	return strings.Join(parts, "&")
}

func alidnsPercentEncode(value string) string {
	s := url.QueryEscape(value)
	s = strings.ReplaceAll(s, "+", "%20")
	s = strings.ReplaceAll(s, "*", "%2A")
	s = strings.ReplaceAll(s, "%7E", "~")
	return s
}

func unwrapURLError(err error) error {
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr.Err == nil {
			return err
		}
		err = urlErr.Err
	}
}

func alidnsNonce() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
