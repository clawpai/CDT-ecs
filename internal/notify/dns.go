package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/libdns/huaweicloud"
	"github.com/libdns/libdns"
	"github.com/libdns/tencentcloud"
)

var docTestIPv6Prefix = netip.MustParsePrefix("2001:db8::/32")

// DNSProvider syncs IPv4 A records for a target hostname.
type DNSProvider interface {
	SyncA(ctx context.Context, host string, ips []string) error
}

// AAAAProvider syncs IPv6 AAAA records for a target hostname.
type AAAAProvider interface {
	SyncAAAA(ctx context.Context, host string, ipv6s []string) error
}

// DualStackDNSProvider supports synchronizing both A (IPv4) and AAAA (IPv6) records.
type DualStackDNSProvider interface {
	DNSProvider
	AAAAProvider
}

var (
	_ DualStackDNSProvider = (*CloudflareClient)(nil)
	_ DualStackDNSProvider = (*AliDNS)(nil)
	_ DualStackDNSProvider = (*DNSPod)(nil)
	_ DualStackDNSProvider = (*HuaweiDNS)(nil)
)

func isAllowedPublicIPv6(addr netip.Addr) bool {
	if !addr.IsValid() || !addr.Is6() || addr.Is4In6() || addr.Zone() != "" {
		return false
	}
	if app.IsPublicRoutableIP(net.IP(addr.AsSlice())) {
		return true
	}
	return docTestIPv6Prefix.Contains(addr)
}

func normalizePublicIPv4(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	addr, err := netip.ParseAddr(s)
	if err != nil || !addr.Is4() || addr.Zone() != "" || !app.IsPublicRoutableIP(net.IP(addr.AsSlice())) {
		return "", fmt.Errorf("解析目标必须是公网 IPv4")
	}
	return addr.String(), nil
}

func normalizePublicIPv6(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	addr, err := netip.ParseAddr(s)
	if err != nil || !isAllowedPublicIPv6(addr) {
		return "", fmt.Errorf("解析目标必须是公网 IPv6")
	}
	return addr.String(), nil
}

func normalizePublicIPv4List(ips []string) ([]string, error) {
	unique := make([]string, 0, len(ips))
	for _, rawIP := range ips {
		ip, err := normalizePublicIPv4(rawIP)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(unique, ip) {
			unique = append(unique, ip)
		}
	}
	return unique, nil
}

func normalizePublicIPv6List(ips []string) ([]string, error) {
	unique := make([]string, 0, len(ips))
	for _, rawIP := range ips {
		ip, err := normalizePublicIPv6(rawIP)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(unique, ip) {
			unique = append(unique, ip)
		}
	}
	return unique, nil
}

func canonicalRecordIP(recordType, raw string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || addr.Zone() != "" {
		return "", false
	}
	switch strings.ToUpper(strings.TrimSpace(recordType)) {
	case "A":
		if !addr.Is4() {
			return "", false
		}
		return addr.String(), true
	case "AAAA":
		if !addr.Is6() || addr.Is4In6() {
			return "", false
		}
		return addr.String(), true
	default:
		return "", false
	}
}

func splitPublicDualStackIPs(ips []string) (ipv4s, ipv6s []string, err error) {
	ipv4s = make([]string, 0, len(ips))
	ipv6s = make([]string, 0, len(ips))
	for _, raw := range ips {
		s := strings.TrimSpace(raw)
		addr, parseErr := netip.ParseAddr(s)
		if parseErr != nil || addr.Zone() != "" {
			return nil, nil, fmt.Errorf("解析目标必须是公网 IPv4 或 IPv6")
		}
		if addr.Is4() {
			if !app.IsPublicRoutableIP(net.IP(addr.AsSlice())) {
				return nil, nil, fmt.Errorf("解析目标必须是公网 IPv4")
			}
			canon := addr.String()
			if !slices.Contains(ipv4s, canon) {
				ipv4s = append(ipv4s, canon)
			}
			continue
		}
		if addr.Is6() && !addr.Is4In6() {
			if !isAllowedPublicIPv6(addr) {
				return nil, nil, fmt.Errorf("解析目标必须是公网 IPv6")
			}
			canon := addr.String()
			if !slices.Contains(ipv6s, canon) {
				ipv6s = append(ipv6s, canon)
			}
			continue
		}
		return nil, nil, fmt.Errorf("解析目标必须是公网 IPv4 或 IPv6")
	}
	return ipv4s, ipv6s, nil
}

func resolveHostInZone(zone, host string) (normZone, normHost, sub string, err error) {
	normZone = normalizeDomain(zone)
	normHost = normalizeDomain(host)
	if normZone == "" || normHost == "" || (normHost != normZone && !strings.HasSuffix(normHost, "."+normZone)) {
		return "", "", "", fmt.Errorf("请检查解析域名和凭据")
	}
	if normHost == normZone {
		return normZone, normHost, "@", nil
	}
	return normZone, normHost, strings.TrimSuffix(normHost, "."+normZone), nil
}

// NewDNSProvider builds a DualStackDNSProvider for any supported DNS provider.
func NewDNSProvider(provider, id, secret, zoneID, zone string, proxied bool, ttl int) (DualStackDNSProvider, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" {
		p = "cloudflare"
	}
	secret = strings.TrimSpace(secret)
	id = strings.TrimSpace(id)
	zoneID = strings.TrimSpace(zoneID)
	normZone := normalizeDomain(zone)
	if secret == "" || normZone == "" {
		return nil, fmt.Errorf("请检查解析域名和凭据")
	}
	switch p {
	case "cloudflare":
		cli := NewCloudflareClient(secret, zoneID, normZone)
		cli.Proxied = proxied
		cli.TTL = ttl
		return cli, nil
	case "alidns":
		if id == "" {
			return nil, fmt.Errorf("缺少 DNS 服务商账号")
		}
		cli := NewAliDNS(id, secret, normZone)
		cli.TTL = ttl
		return cli, nil
	case "dnspod":
		if id == "" {
			return nil, fmt.Errorf("缺少 DNS 服务商账号")
		}
		cli := NewDNSPod(id, secret, normZone)
		cli.TTL = ttl
		return cli, nil
	case "huawei":
		if id == "" {
			return nil, fmt.Errorf("缺少 DNS 服务商账号")
		}
		cli := NewHuaweiDNS(id, secret, normZone)
		cli.TTL = ttl
		return cli, nil
	default:
		return nil, fmt.Errorf("不支持该解析服务商")
	}
}

// SyncDNSRecordType synchronizes DNS records for a hostname according to recordType:
// "A" (or empty) syncs IPv4 A records via SyncA,
// "AAAA" syncs IPv6 AAAA records via AAAAProvider.SyncAAAA,
// "BOTH" partitions mixed public IPs into IPv4 and IPv6 sets and syncs both A and AAAA.
func SyncDNSRecordType(ctx context.Context, provider DNSProvider, host, recordType string, ips []string) error {
	if provider == nil {
		return fmt.Errorf("DNS 服务商不能为空")
	}
	rt := strings.ToUpper(strings.TrimSpace(recordType))
	if rt == "" {
		rt = "A"
	}
	switch rt {
	case "A":
		return provider.SyncA(ctx, host, ips)
	case "AAAA":
		p, ok := provider.(AAAAProvider)
		if !ok {
			return fmt.Errorf("当前 DNS 服务商不支持 AAAA (IPv6) 解析")
		}
		return p.SyncAAAA(ctx, host, ips)
	case "BOTH":
		p, ok := provider.(AAAAProvider)
		if !ok {
			return fmt.Errorf("当前 DNS 服务商不支持 AAAA (IPv6) 解析")
		}
		ipv4s, ipv6s, err := splitPublicDualStackIPs(ips)
		if err != nil {
			return err
		}
		if err := provider.SyncA(ctx, host, ipv4s); err != nil {
			return err
		}
		return p.SyncAAAA(ctx, host, ipv6s)
	default:
		return fmt.Errorf("不支持的 DNS 记录类型: %s", recordType)
	}
}

type dnsAPI interface {
	libdns.RecordGetter
	libdns.RecordAppender
	libdns.RecordDeleter
}

// TestDNSConnection validates credentials and root domain access for any supported
// DNS provider without mutating live records.
func TestDNSConnection(ctx context.Context, provider, id, secret, zoneID, zone string) (string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		provider = "cloudflare"
	}
	zone = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(zone)), ".")
	secret = strings.TrimSpace(secret)
	id = strings.TrimSpace(id)
	zoneID = strings.TrimSpace(zoneID)
	if zone == "" {
		return "", fmt.Errorf("请先填写根域名（如 example.com）")
	}
	if secret == "" {
		return "", fmt.Errorf("请先填写 DNS 服务商密钥或 Token")
	}
	switch provider {
	case "cloudflare":
		cli := NewCloudflareClient(secret, zoneID, zone)
		resolvedID, err := cli.resolveZone(ctx)
		if err != nil {
			return "", fmt.Errorf("Cloudflare 连接验证失败: %w", err)
		}
		if _, err := cli.records(ctx, resolvedID, zone); err != nil {
			return "", fmt.Errorf("Cloudflare Zone 可达但读取解析记录失败（请确认 Token 具备 DNS:Read/Edit 权限）: %w", err)
		}
		return fmt.Sprintf("Cloudflare 连通成功 · 域名 %s（Zone: %s）", zone, resolvedID), nil
	case "alidns":
		if id == "" {
			return "", fmt.Errorf("请先填写阿里云 DNS AccessKey ID")
		}
		return testAliDNSConnection(ctx, &alidnsClient{accessKeyID: id, accessKeySecret: secret}, zone)
	case "dnspod":
		if id == "" {
			return "", fmt.Errorf("请先填写腾讯云 SecretId")
		}
		cli := &dnspodClient{secretID: id, secretKey: secret}
		raw, code, err := cli.do(ctx, "DescribeRecordList", map[string]any{
			"Domain":     zone,
			"RecordType": "A",
			"Limit":      20,
		})
		if err != nil && code != "ResourceNotFound.NoDataOfRecord" {
			return "", fmt.Errorf("腾讯云 DNSPod 连接验证失败: %w", err)
		}
		count := 0
		if err == nil {
			var listResp struct {
				RecordList []dnspodRecord `json:"RecordList"`
			}
			if json.Unmarshal(raw, &listResp) == nil {
				count = len(listResp.RecordList)
			}
		}
		return fmt.Sprintf("腾讯云 DNSPod 连通成功 · 域名 %s（已检出 %d 条 A 记录）", zone, count), nil
	case "huawei":
		if id == "" {
			return "", fmt.Errorf("请先填写华为云 AccessKey ID")
		}
		cli := huaweicloud.NewClient(id, secret, "")
		recs, err := cli.GetRecords(ctx, zone)
		if err != nil {
			return "", fmt.Errorf("华为云 DNS 连接验证失败: %w", err)
		}
		return fmt.Sprintf("华为云 DNS 连通成功 · 域名 %s（当前共 %d 条记录）", zone, len(recs)), nil
	default:
		return "", fmt.Errorf("不支持的 DNS 服务商: %s", provider)
	}
}

// SyncA manages only the selected hostname's A set. Preserve TXT, AAAA and other hosts.
func SyncA(ctx context.Context, provider, id, secret, zoneID, zone, host string, ips []string, proxied bool) error {
	return SyncAWithTTL(ctx, provider, id, secret, zoneID, zone, host, ips, proxied, 0)
}

func SyncAWithTTL(ctx context.Context, provider, id, secret, zoneID, zone, host string, ips []string, proxied bool, ttl int) error {
	normZone, normHost, sub, err := resolveHostInZone(zone, host)
	if strings.TrimSpace(secret) == "" || err != nil {
		return fmt.Errorf("请检查解析域名和凭据")
	}
	unique, err := normalizePublicIPv4List(ips)
	if err != nil {
		return err
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" || provider == "cloudflare" {
		return CloudflareSyncMultiAWithTTL(ctx, secret, zoneID, normZone, normHost, unique, proxied, ttl)
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("缺少 DNS 服务商账号")
	}
	switch provider {
	case "alidns":
		return syncAliDNS(ctx, &alidnsClient{accessKeyID: id, accessKeySecret: secret}, normZone, sub, unique, ttl)
	case "dnspod":
		return syncDNSPod(ctx, &dnspodClient{secretID: id, secretKey: secret}, normZone, sub, unique, ttl)
	case "huawei":
		return syncHuaweiWithTTL(ctx, huaweicloud.NewClient(id, secret, ""), normZone, normHost, unique, ttl)
	default:
		return fmt.Errorf("不支持该解析服务商")
	}
}

// SyncAAAA manages only the selected hostname's AAAA set. Preserve A, TXT, CNAME and other hosts.
func SyncAAAA(ctx context.Context, provider, id, secret, zoneID, zone, host string, ipv6s []string, proxied bool) error {
	return SyncAAAAWithTTL(ctx, provider, id, secret, zoneID, zone, host, ipv6s, proxied, 0)
}

func SyncAAAAWithTTL(ctx context.Context, provider, id, secret, zoneID, zone, host string, ipv6s []string, proxied bool, ttl int) error {
	normZone, normHost, sub, err := resolveHostInZone(zone, host)
	if strings.TrimSpace(secret) == "" || err != nil {
		return fmt.Errorf("请检查解析域名和凭据")
	}
	unique, err := normalizePublicIPv6List(ipv6s)
	if err != nil {
		return err
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" || provider == "cloudflare" {
		return CloudflareSyncMultiAAAAWithTTL(ctx, secret, zoneID, normZone, normHost, unique, proxied, ttl)
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("缺少 DNS 服务商账号")
	}
	switch provider {
	case "alidns":
		return syncAliDNSAAAA(ctx, &alidnsClient{accessKeyID: id, accessKeySecret: secret}, normZone, sub, unique, ttl)
	case "dnspod":
		return syncDNSPodAAAA(ctx, &dnspodClient{secretID: id, secretKey: secret}, normZone, sub, unique, ttl)
	case "huawei":
		return syncHuaweiAAAAWithTTL(ctx, huaweicloud.NewClient(id, secret, ""), normZone, normHost, unique, ttl)
	default:
		return fmt.Errorf("不支持该解析服务商")
	}
}

func syncRecords(ctx context.Context, c dnsAPI, zone, sub string, ips []string) error {
	return syncRecordsWithTTL(ctx, c, zone, sub, ips, 0)
}

func syncRecordsWithTTL(ctx context.Context, c dnsAPI, zone, sub string, ips []string, ttl int) error {
	effectiveTTL := 600
	if ttl >= 60 {
		effectiveTTL = ttl
		if effectiveTTL > 86400 {
			effectiveTTL = 86400
		}
	}
	current, err := c.GetRecords(ctx, zone)
	if err != nil {
		return fmt.Errorf("DNS 查询失败，请检查域名和权限")
	}
	present := map[string]bool{}
	var add, remove, update []libdns.Record
	for _, rec := range current {
		rr := rec.RR()
		if rr.Type != "A" || !strings.EqualFold(rr.Name, sub) {
			continue
		}
		if slices.Contains(ips, rr.Data) && !present[rr.Data] {
			present[rr.Data] = true
			curTTL := int(rr.TTL.Seconds())
			// Update TTL in place instead of appending a duplicate IP (AliDNS rejects DomainRecordDuplicate),
			// and avoid fighting AliDNS Free Edition's 600s minimum TTL floor.
			if ttl > 0 && curTTL != effectiveTTL && !(effectiveTTL < 600 && curTTL == 600) {
				update = append(update, libdns.RR{Type: "A", Name: sub, TTL: time.Duration(effectiveTTL) * time.Second, Data: rr.Data})
			}
		} else {
			remove = append(remove, rec)
		}
	}
	for _, v := range ips {
		if !present[v] {
			add = append(add, libdns.RR{Type: "A", Name: sub, TTL: time.Duration(effectiveTTL) * time.Second, Data: v})
		}
	}
	setHandled := false
	if len(update) > 0 {
		if setter, ok := c.(libdns.RecordSetter); ok {
			buildSet := func(t int) []libdns.Record {
				full := make([]libdns.Record, 0, len(ips))
				for _, ip := range ips {
					full = append(full, libdns.RR{Type: "A", Name: sub, TTL: time.Duration(t) * time.Second, Data: ip})
				}
				return full
			}
			if _, err := setter.SetRecords(ctx, zone, buildSet(effectiveTTL)); err != nil {
				if effectiveTTL < 600 && strings.Contains(strings.ToLower(err.Error()), "ttl") {
					if _, retryErr := setter.SetRecords(ctx, zone, buildSet(600)); retryErr == nil {
						setHandled = true
					} else {
						return fmt.Errorf("更新解析记录失败，请检查记录权限或服务商最低 TTL 限制: %s", app.RedactLogMessage(retryErr.Error()))
					}
				} else {
					return fmt.Errorf("更新解析记录失败，请检查记录权限或服务商最低 TTL 限制: %s", app.RedactLogMessage(err.Error()))
				}
			} else {
				setHandled = true
			}
		}
	}
	if !setHandled && len(add) > 0 {
		if items, err := c.AppendRecords(ctx, zone, add); err != nil || len(items) != len(add) {
			if err != nil && effectiveTTL < 600 && strings.Contains(strings.ToLower(err.Error()), "ttl") {
				fallbackAdd := make([]libdns.Record, 0, len(add))
				for _, r := range add {
					rr := r.RR()
					rr.TTL = 600 * time.Second
					fallbackAdd = append(fallbackAdd, rr)
				}
				if items2, err2 := c.AppendRecords(ctx, zone, fallbackAdd); err2 == nil && len(items2) == len(fallbackAdd) {
					add = nil
				} else {
					detail := ""
					if err2 != nil {
						detail = ": " + app.RedactLogMessage(err2.Error())
					}
					return fmt.Errorf("添加解析未成功，已保留旧地址%s", detail)
				}
			} else {
				detail := ""
				if err != nil {
					detail = ": " + app.RedactLogMessage(err.Error())
				}
				return fmt.Errorf("添加解析未成功，已保留旧地址%s", detail)
			}
		}
	}
	if len(remove) > 0 {
		toDelete := remove
		if setHandled {
			// Some libdns RecordSetter implementations only create/update passed records
			// without deleting removed members of the RRset. Re-check live records and
			// delete any stale A records that survived SetRecords.
			after, err := c.GetRecords(ctx, zone)
			if err != nil {
				return fmt.Errorf("DNS 核对旧解析失败，请检查域名和权限")
			}
			seenAfter := map[string]bool{}
			toDelete = nil
			for _, rec := range after {
				rr := rec.RR()
				if rr.Type != "A" || !strings.EqualFold(rr.Name, sub) {
					continue
				}
				if slices.Contains(ips, rr.Data) && !seenAfter[rr.Data] {
					seenAfter[rr.Data] = true
				} else {
					toDelete = append(toDelete, rec)
				}
			}
		}
		if len(toDelete) > 0 {
			if items, err := c.DeleteRecords(ctx, zone, toDelete); err != nil || len(items) != len(toDelete) {
				detail := ""
				if err != nil {
					detail = ": " + app.RedactLogMessage(err.Error())
				}
				return fmt.Errorf("清理旧解析失败，请检查记录%s", detail)
			}
		}
	}
	return nil
}

type dnspodRecord struct {
	RecordId uint64 `json:"RecordId"`
	Name     string `json:"Name"`
	Type     string `json:"Type"`
	Line     string `json:"Line"`
	Value    string `json:"Value"`
	TTL      int64  `json:"TTL"`
	Status   string `json:"Status"`
}

type dnspodClient struct {
	secretID  string
	secretKey string
	endpoint  string
	httpCli   *http.Client
}

func (c *dnspodClient) do(ctx context.Context, action string, reqBody any) (json.RawMessage, string, error) {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, "", err
	}
	ep := c.endpoint
	if ep == "" {
		ep = "https://dnspod.tencentcloudapi.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(string(raw)))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TC-Version", "2021-03-23")
	tencentcloud.SignRequest(c.secretID, c.secretKey, "", req, action, string(raw))
	hc := c.httpCli
	if hc == nil {
		hc = app.NewSafeHTTPClient(15*time.Second, false)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("unexpected redirect response (HTTP %d)", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", err
	}
	var env struct {
		Response json.RawMessage `json:"Response"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, "", err
	}
	var errInfo struct {
		Error *struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
	}
	_ = json.Unmarshal(env.Response, &errInfo)
	if errInfo.Error != nil {
		return env.Response, errInfo.Error.Code, fmt.Errorf("%s: %s", errInfo.Error.Code, errInfo.Error.Message)
	}
	if resp.StatusCode >= 400 {
		return env.Response, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return env.Response, "", nil
}

// DNSPod synchronizes A and AAAA records against Tencent Cloud DNSPod API v3.
type DNSPod struct {
	SecretID   string
	SecretKey  string
	Zone       string
	TTL        int
	Endpoint   string
	HTTPClient *http.Client
}

func NewDNSPod(secretID, secretKey, zone string) *DNSPod {
	return &DNSPod{
		SecretID:  strings.TrimSpace(secretID),
		SecretKey: strings.TrimSpace(secretKey),
		Zone:      normalizeDomain(zone),
	}
}

func (d *DNSPod) client() *dnspodClient {
	return &dnspodClient{
		secretID:  strings.TrimSpace(d.SecretID),
		secretKey: strings.TrimSpace(d.SecretKey),
		endpoint:  strings.TrimSpace(d.Endpoint),
		httpCli:   d.HTTPClient,
	}
}

func (d *DNSPod) SyncA(ctx context.Context, host string, ips []string) error {
	return d.SyncAWithTTL(ctx, host, ips, d.TTL)
}

func (d *DNSPod) SyncAWithTTL(ctx context.Context, host string, ips []string, ttl int) error {
	if d == nil || strings.TrimSpace(d.SecretID) == "" || strings.TrimSpace(d.SecretKey) == "" {
		return fmt.Errorf("缺少 DNS 服务商账号")
	}
	normZone, _, sub, err := resolveHostInZone(d.Zone, host)
	if err != nil {
		return err
	}
	unique, err := normalizePublicIPv4List(ips)
	if err != nil {
		return err
	}
	return syncDNSPod(ctx, d.client(), normZone, sub, unique, ttl)
}

func (d *DNSPod) SyncAAAA(ctx context.Context, host string, ipv6s []string) error {
	return d.SyncAAAAWithTTL(ctx, host, ipv6s, d.TTL)
}

func (d *DNSPod) SyncAAAAWithTTL(ctx context.Context, host string, ipv6s []string, ttl int) error {
	if d == nil || strings.TrimSpace(d.SecretID) == "" || strings.TrimSpace(d.SecretKey) == "" {
		return fmt.Errorf("缺少 DNS 服务商账号")
	}
	normZone, _, sub, err := resolveHostInZone(d.Zone, host)
	if err != nil {
		return err
	}
	unique, err := normalizePublicIPv6List(ipv6s)
	if err != nil {
		return err
	}
	return syncDNSPodAAAA(ctx, d.client(), normZone, sub, unique, ttl)
}

// syncDNSPod talks to DNSPod v3 directly so apex "@" records are matched and
// deleted by exact RecordId (libdns/tencentcloud turns "@" into "" and fails to
// find apex records during DeleteRecords/SetRecords).
func syncDNSPod(ctx context.Context, c *dnspodClient, zone, sub string, ips []string, ttl int) error {
	return syncDNSPodByType(ctx, c, zone, sub, "A", ips, ttl)
}

func syncDNSPodAAAA(ctx context.Context, c *dnspodClient, zone, sub string, ipv6s []string, ttl int) error {
	unique, err := normalizePublicIPv6List(ipv6s)
	if err != nil {
		return err
	}
	return syncDNSPodByType(ctx, c, zone, sub, "AAAA", unique, ttl)
}

func syncDNSPodByType(ctx context.Context, c *dnspodClient, zone, sub, recordType string, ips []string, ttl int) error {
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
	respRaw, code, err := c.do(ctx, "DescribeRecordList", map[string]any{
		"Domain":     domain,
		"Subdomain":  targetSub,
		"RecordType": recordType,
		"RecordLine": "默认",
		"Limit":      3000,
	})
	var current []dnspodRecord
	if err != nil {
		if code != "ResourceNotFound.NoDataOfRecord" {
			return fmt.Errorf("DNSPod 查询失败，请检查域名和权限")
		}
	} else {
		var listResp struct {
			RecordList []dnspodRecord `json:"RecordList"`
		}
		if uErr := json.Unmarshal(respRaw, &listResp); uErr != nil {
			return fmt.Errorf("DNSPod 返回解析失败")
		}
		current = listResp.RecordList
	}

	// Keep enabled records ahead of disabled duplicates so live traffic is preserved
	// while duplicate entries are cleaned up.
	ordered := make([]dnspodRecord, 0, len(current))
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
	var remove, modify []dnspodRecord
	for _, rec := range ordered {
		if !strings.EqualFold(strings.TrimSpace(rec.Type), recordType) || !strings.EqualFold(strings.TrimSpace(rec.Name), targetSub) {
			continue
		}
		if line := strings.TrimSpace(rec.Line); line != "" && line != "默认" {
			continue
		}
		val := strings.TrimSpace(rec.Value)
		if canon, ok := canonicalRecordIP(recordType, val); ok {
			val = canon
		}
		if slices.Contains(ips, val) && !present[val] {
			present[val] = true
			disabled := strings.EqualFold(strings.TrimSpace(rec.Status), "DISABLE")
			// Update TTL or re-enable in place via ModifyRecord instead of CreateRecord,
			// and avoid fighting DNSPod Free Edition's 600s minimum TTL floor.
			if disabled || (ttl > 0 && rec.TTL != effectiveTTL && !(effectiveTTL < 600 && rec.TTL == 600)) {
				rec.Value = val
				modify = append(modify, rec)
			}
		} else {
			remove = append(remove, rec)
		}
	}
	for _, ip := range ips {
		if present[ip] {
			continue
		}
		if _, _, cErr := c.do(ctx, "CreateRecord", map[string]any{
			"Domain":     domain,
			"SubDomain":  targetSub,
			"RecordType": recordType,
			"RecordLine": "默认",
			"Value":      ip,
			"TTL":        effectiveTTL,
		}); cErr != nil {
			// If free-tier rejected a sub-600 TTL, retry with 600s floor before failing.
			if effectiveTTL < 600 && strings.Contains(strings.ToLower(cErr.Error()), "ttl") {
				if _, _, retryErr := c.do(ctx, "CreateRecord", map[string]any{
					"Domain":     domain,
					"SubDomain":  targetSub,
					"RecordType": recordType,
					"RecordLine": "默认",
					"Value":      ip,
					"TTL":        int64(600),
				}); retryErr == nil {
					continue
				}
			}
			return fmt.Errorf("DNSPod 添加解析未成功，已保留旧地址")
		}
	}
	for _, rec := range modify {
		wasDisabled := strings.EqualFold(strings.TrimSpace(rec.Status), "DISABLE")
		if _, _, mErr := c.do(ctx, "ModifyRecord", map[string]any{
			"Domain":     domain,
			"SubDomain":  targetSub,
			"RecordType": recordType,
			"RecordLine": "默认",
			"Value":      rec.Value,
			"TTL":        effectiveTTL,
			"Status":     "ENABLE",
			"RecordId":   rec.RecordId,
		}); mErr != nil {
			if effectiveTTL < 600 && strings.Contains(strings.ToLower(mErr.Error()), "ttl") {
				if _, _, retryErr := c.do(ctx, "ModifyRecord", map[string]any{
					"Domain":     domain,
					"SubDomain":  targetSub,
					"RecordType": recordType,
					"RecordLine": "默认",
					"Value":      rec.Value,
					"TTL":        int64(600),
					"Status":     "ENABLE",
					"RecordId":   rec.RecordId,
				}); retryErr != nil && wasDisabled {
					return fmt.Errorf("DNSPod 重新启用解析失败，请检查记录")
				}
			} else {
				return fmt.Errorf("DNSPod 更新解析 TTL 失败，请检查记录")
			}
		}
	}
	for _, rec := range remove {
		if _, _, dErr := c.do(ctx, "DeleteRecord", map[string]any{
			"Domain":   domain,
			"RecordId": rec.RecordId,
		}); dErr != nil {
			return fmt.Errorf("DNSPod 清理旧解析失败，请检查记录")
		}
	}
	return nil
}

type hwDNS interface {
	GetRecords(context.Context, string) ([]huaweicloud.RecordSet, error)
	AppendRecord(context.Context, string, huaweicloud.RecordSet) (*huaweicloud.RecordSet, error)
	UpdateRecord(context.Context, string, huaweicloud.RecordSet) (*huaweicloud.RecordSet, error)
	DeleteRecord(context.Context, string, string) (*huaweicloud.RecordSet, error)
}

// HuaweiDNS synchronizes A and AAAA RRsets against Huawei Cloud DNS.
type HuaweiDNS struct {
	AccessKeyID     string
	SecretAccessKey string
	RegionID        string
	Zone            string
	TTL             int
	client          hwDNS
}

func NewHuaweiDNS(accessKeyID, secretAccessKey, zone string) *HuaweiDNS {
	return &HuaweiDNS{
		AccessKeyID:     strings.TrimSpace(accessKeyID),
		SecretAccessKey: strings.TrimSpace(secretAccessKey),
		Zone:            normalizeDomain(zone),
	}
}

func (h *HuaweiDNS) dnsClient() (hwDNS, error) {
	if h == nil {
		return nil, fmt.Errorf("缺少 DNS 服务商账号")
	}
	if h.client != nil {
		return h.client, nil
	}
	if strings.TrimSpace(h.AccessKeyID) == "" || strings.TrimSpace(h.SecretAccessKey) == "" {
		return nil, fmt.Errorf("缺少 DNS 服务商账号")
	}
	return huaweicloud.NewClient(strings.TrimSpace(h.AccessKeyID), strings.TrimSpace(h.SecretAccessKey), strings.TrimSpace(h.RegionID)), nil
}

func (h *HuaweiDNS) SyncA(ctx context.Context, host string, ips []string) error {
	return h.SyncAWithTTL(ctx, host, ips, h.TTL)
}

func (h *HuaweiDNS) SyncAWithTTL(ctx context.Context, host string, ips []string, ttl int) error {
	cli, err := h.dnsClient()
	if err != nil {
		return err
	}
	normZone, normHost, _, err := resolveHostInZone(h.Zone, host)
	if err != nil {
		return err
	}
	unique, err := normalizePublicIPv4List(ips)
	if err != nil {
		return err
	}
	return syncHuaweiWithTTL(ctx, cli, normZone, normHost, unique, ttl)
}

func (h *HuaweiDNS) SyncAAAA(ctx context.Context, host string, ipv6s []string) error {
	return h.SyncAAAAWithTTL(ctx, host, ipv6s, h.TTL)
}

func (h *HuaweiDNS) SyncAAAAWithTTL(ctx context.Context, host string, ipv6s []string, ttl int) error {
	cli, err := h.dnsClient()
	if err != nil {
		return err
	}
	normZone, normHost, _, err := resolveHostInZone(h.Zone, host)
	if err != nil {
		return err
	}
	unique, err := normalizePublicIPv6List(ipv6s)
	if err != nil {
		return err
	}
	return syncHuaweiAAAAWithTTL(ctx, cli, normZone, normHost, unique, ttl)
}

func syncHuawei(ctx context.Context, c hwDNS, zone, host string, ips []string) error {
	return syncHuaweiWithTTL(ctx, c, zone, host, ips, 0)
}

func syncHuaweiWithTTL(ctx context.Context, c hwDNS, zone, host string, ips []string, ttl int) error {
	return syncHuaweiByType(ctx, c, zone, host, "A", ips, ttl)
}

func syncHuaweiAAAAWithTTL(ctx context.Context, c hwDNS, zone, host string, ipv6s []string, ttl int) error {
	unique, err := normalizePublicIPv6List(ipv6s)
	if err != nil {
		return err
	}
	return syncHuaweiByType(ctx, c, zone, host, "AAAA", unique, ttl)
}

func syncHuaweiByType(ctx context.Context, c hwDNS, zone, host, recordType string, ips []string, ttl int) error {
	effectiveTTL := int32(300)
	if ttl >= 1 {
		effectiveTTL = int32(ttl)
		if effectiveTTL > 86400 {
			effectiveTTL = 86400
		}
	}
	normZone := normalizeDomain(zone)
	normHost := normalizeDomain(host)
	recordType = strings.ToUpper(strings.TrimSpace(recordType))
	records, err := c.GetRecords(ctx, normZone)
	if err != nil {
		return fmt.Errorf("华为云查询失败，请检查域名和权限")
	}
	item := huaweicloud.RecordSet{Name: normHost + ".", Type: recordType, Ttl: effectiveTTL, Records: ips}
	for _, r := range records {
		if !strings.EqualFold(strings.TrimSpace(r.Type), recordType) || !strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(r.Name), "."), normHost) {
			continue
		}
		if item.Id != "" || r.Id == "" {
			return fmt.Errorf("该主机的解析记录不唯一")
		}
		item.Id = r.Id
		curSorted := make([]string, 0, len(r.Records))
		for _, raw := range r.Records {
			v := strings.TrimSpace(raw)
			if canon, ok := canonicalRecordIP(recordType, v); ok {
				v = canon
			}
			curSorted = append(curSorted, v)
		}
		wantSorted := slices.Clone(ips)
		slices.Sort(curSorted)
		slices.Sort(wantSorted)
		if len(ips) > 0 && slices.Equal(curSorted, wantSorted) && (ttl <= 0 || r.Ttl == effectiveTTL) {
			return nil
		}
	}
	switch {
	case item.Id != "" && len(ips) == 0:
		_, err = c.DeleteRecord(ctx, normZone, item.Id)
	case item.Id != "":
		_, err = c.UpdateRecord(ctx, normZone, item)
	case len(ips) > 0:
		_, err = c.AppendRecord(ctx, normZone, item)
	}
	if err != nil {
		return fmt.Errorf("华为云解析变更失败，请核对记录与权限")
	}
	return nil
}
