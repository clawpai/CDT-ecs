package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

type Instance struct {
	Charge             string  `json:"charge,omitempty"`
	Allocation         string  `json:"allocation,omitempty"`
	Reclaim            bool    `json:"reclaim,omitempty"`
	ID                 string  `json:"instanceId"`
	Name               string  `json:"instanceName"`
	Status             string  `json:"status"`
	PublicIP           string  `json:"publicIp"`
	PublicIPv6         string  `json:"publicIpv6,omitempty"`
	PrivateIP          string  `json:"privateIp"`
	InstanceType       string  `json:"instanceType"`
	InstanceChargeType string  `json:"instanceChargeType,omitempty"`
	InternetChargeType string  `json:"internetChargeType,omitempty"`
	SpotStrategy       string  `json:"spotStrategy,omitempty"`
	SpotPriceLimit     float64 `json:"spotPriceLimit,omitempty"`
	VPCID              string  `json:"vpcId,omitempty"`
	VSwitchID          string  `json:"vswitchId,omitempty"`
	SecurityGroupID    string  `json:"securityGroupId,omitempty"`
	ZoneID             string  `json:"zoneId,omitempty"`
	CPU                int     `json:"cpu"`
	Memory             int     `json:"memory"`
	OSName             string  `json:"osName"`
	StoppedMode        string  `json:"stoppedMode,omitempty"`
	InternetBandwidth  int     `json:"internetMaxBandwidthOut"`
	ExpiredTime        string  `json:"expiredTime,omitempty"`
	AutoReleaseTime    string  `json:"autoReleaseTime,omitempty"`
	DeletionProtection bool    `json:"deletionProtection,omitempty"`
	SpotDuration       int     `json:"spotDuration,omitempty"`
}

type RunRequest struct {
	RegionID, ZoneID, InstanceType, ImageID, InstanceName string
	VPCID, VSwitchID, SecurityGroupID                     string
	Bandwidth, DiskSize, LoginPort                        int
	DiskCategory, PublicIPMode, Password, ClientToken     string
	SpotStrategy                                          string
	SpotPriceLimit                                        float64
	SpotDuration                                          int
}

type RunResult struct{ InstanceID, PublicIP string }

type Client interface {
	DescribeRegions(context.Context) ([]map[string]any, error)
	DescribeZones(context.Context, string) ([]map[string]any, error)
	DescribeInstances(context.Context, string) ([]Instance, error)
	DescribeInstance(context.Context, string, string) (*Instance, error)
	StartInstance(context.Context, string, string) error
	StopInstance(context.Context, string, string, string) error
	DeleteInstance(context.Context, string, string) error
	RunInstances(context.Context, RunRequest) (RunResult, error)
	AllocateEIP(context.Context, string) (string, string, error)
	AssociateEIP(context.Context, string, string, string) error
	UnassociateEIP(context.Context, string, string) error
	ReleaseEIP(context.Context, string, string) error
	PrepareNetwork(context.Context, string, string, string, string) (vpcID, vswitchID, securityGroupID string, err error)
	CleanupNetwork(context.Context, string, string, string, string) error
	GetTraffic(context.Context, string) (float64, error)
	GetOutboundTrafficDelta(context.Context, string, string, string, int64, int64) (bytes float64, lastSampleMS int64, points int, metric string, err error)
	GetBilling(context.Context, string, string, string) (balance float64, monthlyCost float64, currency string, err error)
}

type PreflightClient interface {
	DescribeInstanceType(context.Context, string, string) (map[string]any, error)
	DescribeAvailableZones(context.Context, string, string, string) ([]map[string]any, error)
	DescribeImagesForArchitecture(context.Context, string, string, string) ([]map[string]any, error)
	GetSystemDiskOptions(context.Context, string, string, string) ([]map[string]any, error)
}

type SpotPreflightClient interface {
	DescribeAvailableZonesWithSpot(context.Context, string, string, string, string) ([]map[string]any, error)
	GetSystemDiskOptionsWithSpot(context.Context, string, string, string, string) ([]map[string]any, error)
}

type AdvancedInstanceClient interface {
	StopInstanceWithOptions(context.Context, string, string, string, bool) error
	RebootInstance(context.Context, string, string, bool) error
	ModifyBandwidth(context.Context, string, string, string, string, int) error
	DescribeInstanceVncURL(context.Context, string, string) (string, error)
	BlockSecurityGroupEgress(context.Context, string, string) error
	UnblockSecurityGroupEgress(context.Context, string, string) error
	WaitEIPStatus(context.Context, string, string, string, time.Duration) error
	WaitInstanceReady(context.Context, string, string, time.Duration) error
}

type BillingClient interface {
	GetAccountBalance(context.Context, string) (float64, string, error)
	GetBillOverview(context.Context, string, string) (float64, string, error)
}

type BillOverviewSummary struct {
	Currency          string             `json:"currency"`
	PretaxGrossAmount float64            `json:"pretaxGrossAmount"`
	InvoiceDiscount   float64            `json:"invoiceDiscount"`
	DeductedByCoupons float64            `json:"deductedByCoupons"`
	RoundDownDiscount float64            `json:"roundDownDiscount"`
	PretaxAmount      float64            `json:"pretaxAmount"`
	AfterTaxAmount    float64            `json:"afterTaxAmount"`
	PaymentAmount     float64            `json:"paymentAmount"`
	OutstandingAmount float64            `json:"outstandingAmount"`
	ByProduct         map[string]float64 `json:"byProduct,omitempty"`
	FetchedAt         int64              `json:"fetchedAt"`
}

type BillOverviewSummaryClient interface {
	GetBillOverviewSummary(context.Context, string, string) (*BillOverviewSummary, error)
}

type BillingDetail struct {
	CostType          string           `json:"cost_type,omitempty"`
	ResourceType      string           `json:"resource_type,omitempty"`
	Date              string           `json:"date"`
	ProductName       string           `json:"product_name"`
	ProductCode       string           `json:"product_code,omitempty"`
	ProductDetail     string           `json:"product_detail,omitempty"`
	BillingItem       string           `json:"billing_item,omitempty"`
	BillingItemCode   string           `json:"billing_item_code,omitempty"`
	BillingType       string           `json:"billing_type,omitempty"`
	SubscriptionType  string           `json:"subscription_type,omitempty"`
	InstanceID        string           `json:"instance_id,omitempty"`
	Amount            float64          `json:"amount"`
	Currency          string           `json:"currency"`
	Usage             float64          `json:"usage,omitempty"`
	Unit              string           `json:"unit,omitempty"`
	InstanceConfig    string           `json:"instance_config,omitempty"`
	ServicePeriod     int64            `json:"service_period_seconds,omitempty"`
	ServicePeriodUnit string           `json:"service_period_unit,omitempty"`
	CurrentResource   *BillingResource `json:"current_resource,omitempty"`
}

type BillingResource struct {
	InstanceID string             `json:"instance_id,omitempty"`
	SystemDisk *BillingSystemDisk `json:"system_disk,omitempty"`
	EIP        *BillingEIP        `json:"eip,omitempty"`
}

type BillingSystemDisk struct {
	Size     int    `json:"size_gib,omitempty"`
	Category string `json:"category,omitempty"`
	Status   string `json:"status,omitempty"`
}

type BillingEIP struct {
	AllocationID string `json:"allocation_id,omitempty"`
	Status       string `json:"status,omitempty"`
	Bandwidth    int    `json:"bandwidth_mbps,omitempty"`
	Count        int    `json:"count,omitempty"`
}

type InstancePublicNetwork struct {
	AllocationID string
	Address      string
	Bandwidth    int
}

type BillingDetailClient interface {
	GetBillingDetails(context.Context, string, string, string) ([]BillingDetail, error)
}

type BillingResourceClient interface {
	DescribeBillingResources(context.Context, string, []string) (map[string]BillingResource, error)
}

type InstancePublicNetworkClient interface {
	DescribeInstancePublicNetworks(context.Context, string, []string) (map[string]InstancePublicNetwork, error)
}

type MonthlyTrafficClient interface {
	GetInstanceMonthlyTraffic(context.Context, string, string, string, int64, int64) (bytes float64, points int, err error)
}

type DailyTrafficClient interface {
	GetInstanceDailyTraffic(context.Context, string, string, string, int64, int64) (bytes float64, points int, err error)
}

type NetworkClient interface {
	PrepareNetworkForPort(context.Context, string, string, string, string, int) (string, string, string, error)
}

type BandwidthEIPClient interface {
	AllocateEIPWithBandwidth(context.Context, string, int) (string, string, error)
}

const softBreakerSGDescription = "ecs-controller-soft-breaker"

type Service struct {
	Region                            string
	ECS, VPC, EIP, CMS, CDT, BSS, RAM *RPCClient
	SWASEndpoint                      string
}

// ValidateRegion validates an Alibaba Cloud region identifier before using it
// to build regional OpenAPI endpoints.
func ValidateRegion(region string) error {
	trimmed := strings.TrimSpace(region)
	if !app.ValidRegionID(trimmed) {
		return fmt.Errorf("无效的阿里云地域标识: %q", region)
	}
	return nil
}

func NewRPCService(accessKey, secret, region string) *Service {
	trimmedRegion := strings.TrimSpace(region)
	var regionErr error
	ecsEndpoint := ""
	vpcEndpoint := ""
	cmsEndpoint := "https://metrics.aliyuncs.com/"
	validRegion := ""
	if !app.ValidRegionID(trimmedRegion) {
		regionErr = fmt.Errorf("无效的阿里云地域标识: %q", region)
	} else {
		validRegion = trimmedRegion
		ecsEndpoint = "https://ecs." + trimmedRegion + ".aliyuncs.com/"
		vpcEndpoint = "https://vpc." + trimmedRegion + ".aliyuncs.com/"
		cmsEndpoint = "https://metrics." + trimmedRegion + ".aliyuncs.com/"
	}
	noRedirect := func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	base := func(product, version, endpoint, prefix string, regionalErr error) *RPCClient {
		hc := &http.Client{Timeout: 30 * time.Second, CheckRedirect: noRedirect}
		return &RPCClient{
			HTTPClient:        hc,
			Endpoint:          endpoint,
			Version:           version,
			Product:           product,
			AccessKey:         accessKey,
			Secret:            secret,
			defaultEndpoint:   endpoint,
			defaultPrefix:     prefix,
			defaultHTTPClient: hc,
			initErr:           regionalErr,
		}
	}
	return &Service{
		Region: validRegion,
		ECS:    base("Ecs", "2014-05-26", ecsEndpoint, "ecs", regionErr),
		VPC:    base("Vpc", "2016-04-28", vpcEndpoint, "vpc", regionErr),
		EIP:    base("Vpc", "2016-04-28", vpcEndpoint, "vpc", regionErr),
		CMS:    base("Cms", "2019-01-01", cmsEndpoint, "metrics", nil),
		CDT:    base("CDT", "2021-08-13", "https://cdt.aliyuncs.com/", "", nil),
		BSS:    base("BssOpenApi", "2017-12-14", "https://business.aliyuncs.com/", "", nil),
		RAM:    base("Ram", "2015-05-01", "https://ram.aliyuncs.com/", "", nil),
	}
}

func (s *Service) ecsURL(region string) (string, error) {
	if s != nil && s.ECS != nil && s.ECS.hasCustomEndpoint() {
		return s.ECS.Endpoint, nil
	}
	if s != nil && s.ECS != nil && s.ECS.initErr != nil {
		return "", s.ECS.initErr
	}
	if !app.ValidRegionID(region) {
		return "", fmt.Errorf("无效的阿里云地域标识: %q", region)
	}
	return "https://ecs." + strings.TrimSpace(region) + ".aliyuncs.com/", nil
}

func (s *Service) vpcURL(region string) (string, error) {
	if s != nil && s.VPC != nil && s.VPC.hasCustomEndpoint() {
		return s.VPC.Endpoint, nil
	}
	if s != nil && s.VPC != nil && s.VPC.initErr != nil {
		return "", s.VPC.initErr
	}
	if !app.ValidRegionID(region) {
		return "", fmt.Errorf("无效的阿里云地域标识: %q", region)
	}
	return "https://vpc." + strings.TrimSpace(region) + ".aliyuncs.com/", nil
}

func (s *Service) ecsClient(region string) (*RPCClient, error) {
	if s == nil || s.ECS == nil {
		return nil, fmt.Errorf("cloud client is not configured")
	}
	if s.ECS.hasCustomEndpoint() {
		return s.ECS, nil
	}
	ep, err := s.ecsURL(region)
	if err != nil {
		return nil, err
	}
	clone := *s.ECS
	clone.Endpoint = ep
	clone.defaultEndpoint = ep
	return &clone, nil
}

func (s *Service) vpcClient(region string) (*RPCClient, error) {
	if s == nil || s.VPC == nil {
		return nil, fmt.Errorf("vpc client is not configured")
	}
	if s.VPC.hasCustomEndpoint() {
		return s.VPC, nil
	}
	ep, err := s.vpcURL(region)
	if err != nil {
		return nil, err
	}
	clone := *s.VPC
	clone.Endpoint = ep
	clone.defaultEndpoint = ep
	return &clone, nil
}

func (s *Service) eipClient(region string) (*RPCClient, error) {
	if s == nil || s.EIP == nil {
		return nil, fmt.Errorf("eip client is not configured")
	}
	if s.EIP.hasCustomEndpoint() {
		return s.EIP, nil
	}
	ep, err := s.vpcURL(region)
	if err != nil {
		return nil, err
	}
	clone := *s.EIP
	clone.Endpoint = ep
	clone.defaultEndpoint = ep
	return &clone, nil
}

// RAMClient returns an RPCClient targeting Alibaba Cloud RAM (2015-05-01,
// https://ram.aliyuncs.com/), preserving custom endpoint/HTTPClient overrides
// for unit tests.
func (s *Service) RAMClient() (*RPCClient, error) {
	if s == nil {
		return nil, fmt.Errorf("cloud client is not configured")
	}
	const defaultRAMEndpoint = "https://ram.aliyuncs.com/"
	ramCustomized := s.RAM != nil && (s.RAM.hasCustomEndpoint() || (s.RAM.HTTPClient != nil && s.RAM.HTTPClient != s.RAM.defaultHTTPClient))
	ecsCustomized := s.ECS != nil && (s.ECS.hasCustomEndpoint() || (s.ECS.HTTPClient != nil && s.ECS.HTTPClient != s.ECS.defaultHTTPClient))
	if s.RAM != nil && (ramCustomized || !ecsCustomized) {
		clone := *s.RAM
		if clone.Product == "" {
			clone.Product = "Ram"
		}
		if clone.Version == "" {
			clone.Version = "2015-05-01"
		}
		if clone.Endpoint == "" {
			clone.Endpoint = defaultRAMEndpoint
			clone.defaultEndpoint = defaultRAMEndpoint
		}
		clone.initErr = nil
		clone.defaultPrefix = ""
		return &clone, nil
	}
	base := s.ECS
	if base == nil {
		base = s.RAM
	}
	if base == nil {
		return nil, fmt.Errorf("cloud client is not configured")
	}
	clone := *base
	clone.Product = "Ram"
	clone.Version = "2015-05-01"
	clone.initErr = nil
	clone.defaultPrefix = ""
	if !base.hasCustomEndpoint() {
		clone.Endpoint = defaultRAMEndpoint
		clone.defaultEndpoint = defaultRAMEndpoint
	}
	return &clone, nil
}

// SWAS returns a regional RPCClient targeting Alibaba Cloud Simple Application
// Server (SWAS-OPEN, 2020-06-01, https://swas.<region>.aliyuncs.com/),
// validating region and preserving SWASEndpoint/custom endpoint overrides.
func (s *Service) SWAS(region string) (*RPCClient, error) {
	if s == nil {
		return nil, fmt.Errorf("cloud client is not configured")
	}
	base := s.ECS
	if base == nil {
		base = s.VPC
	}
	if base == nil {
		base = s.CDT
	}
	if base == nil {
		base = s.RAM
	}
	if base == nil || base.AccessKey == "" || base.Secret == "" {
		return nil, fmt.Errorf("cloud client is not configured")
	}
	trimmedRegion := strings.TrimSpace(region)
	if trimmedRegion == "" {
		trimmedRegion = strings.TrimSpace(s.Region)
	}
	if err := ValidateRegion(trimmedRegion); err != nil {
		return nil, err
	}
	defaultEP := "https://swas." + trimmedRegion + ".aliyuncs.com/"
	ep := defaultEP
	prefix := "swas"
	if custom := strings.TrimSpace(s.SWASEndpoint); custom != "" {
		ep = custom
		prefix = ""
	} else if base.hasCustomEndpoint() {
		ep = base.Endpoint
		prefix = ""
	}
	clone := *base
	clone.Product = "SWAS-OPEN"
	clone.Version = "2020-06-01"
	clone.Endpoint = ep
	clone.defaultEndpoint = defaultEP
	clone.defaultPrefix = prefix
	clone.initErr = nil
	return &clone, nil
}

func (s *Service) WithSite(siteType string) *Service {
	copyService := *s
	if s.BSS != nil && !s.BSS.hasCustomEndpoint() {
		ep := "https://business.aliyuncs.com/"
		if app.NormalizeSiteType(siteType) == "international" {
			ep = "https://business.ap-southeast-1.aliyuncs.com/"
		}
		copyService.BSS = &RPCClient{
			HTTPClient:      s.BSS.HTTPClient,
			Endpoint:        ep,
			Version:         "2017-12-14",
			Product:         "BssOpenApi",
			AccessKey:       s.BSS.AccessKey,
			Secret:          s.BSS.Secret,
			defaultEndpoint: ep,
			initErr:         s.BSS.initErr,
		}
	}
	return &copyService
}

func (s *Service) DescribeRegions(ctx context.Context) ([]map[string]any, error) {
	result, err := s.ECS.Call(ctx, "DescribeRegions", nil)
	if err != nil {
		return nil, err
	}
	return mapsAt(result, "Regions.Region"), nil
}

func (s *Service) DescribeZones(ctx context.Context, region string) ([]map[string]any, error) {
	result, err := s.ECS.Call(ctx, "DescribeZones", map[string]string{"RegionId": region})
	if err != nil {
		return nil, err
	}
	return mapsAt(result, "Zones.Zone"), nil
}

func (s *Service) DescribeImages(ctx context.Context, region, osKey string) ([]map[string]any, error) {
	return s.describeImages(ctx, region, osKey, "")
}

func (s *Service) DescribeImagesForArchitecture(ctx context.Context, region, osKey, architecture string) ([]map[string]any, error) {
	return s.describeImages(ctx, region, osKey, architecture)
}

func (s *Service) describeImages(ctx context.Context, region, osKey, architecture string) ([]map[string]any, error) {
	key := strings.ToLower(osKey)
	out := make([]map[string]any, 0)
	for page := 1; page <= 5; page++ {
		params := map[string]string{
			"RegionId":        region,
			"Status":          "Available",
			"ImageOwnerAlias": "system",
			"PageNumber":      strconv.Itoa(page),
			"PageSize":        "100",
		}
		if architecture != "" {
			params["Architecture"] = architecture
		}
		if strings.Contains(key, "windows") {
			params["OSType"] = "windows"
		} else if key != "" {
			params["OSType"] = "linux"
		}
		result, err := s.ECS.Call(ctx, "DescribeImages", params)
		if err != nil {
			if page > 1 {
				break
			}
			return nil, err
		}
		images := mapsAt(result, "Images.Image")
		for _, image := range images {
			text := strings.ToLower(stringValue(image["OSName"]) + " " + stringValue(image["OSNameEn"]) + " " + stringValue(image["ImageName"]))
			if key == "" || ((strings.Contains(key, "debian") && strings.Contains(text, "debian")) || (strings.Contains(key, "ubuntu") && strings.Contains(text, "ubuntu")) || (strings.Contains(key, "windows") && strings.Contains(text, "windows")) || (strings.Contains(key, "alibaba") && strings.Contains(text, "alibaba")) || (strings.Contains(key, "centos") && strings.Contains(text, "centos")) || (strings.Contains(key, "alpine") && strings.Contains(text, "alpine"))) {
				out = append(out, image)
			}
		}
		if len(images) < 100 {
			break
		}
	}
	return out, nil
}

func (s *Service) DescribeInstanceType(ctx context.Context, region, instanceType string) (map[string]any, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	result, err := ecs.Call(ctx, "DescribeInstanceTypes", map[string]string{"InstanceTypes.1": instanceType})
	if err != nil {
		return nil, err
	}
	types := mapsAt(result, "InstanceTypes.InstanceType")
	for _, item := range types {
		if stringValue(item["InstanceTypeId"]) == instanceType {
			return item, nil
		}
	}
	if len(types) == 0 {
		return nil, fmt.Errorf("实例规格 %s 不存在或当前账号不可用", instanceType)
	}
	return nil, fmt.Errorf("云端未返回所选规格 %s，取消预检", instanceType)
}

func normalizedSpotStrategy(spotStrategy string) string {
	switch strings.TrimSpace(spotStrategy) {
	case "SpotAsPriceGo", "SpotWithPriceLimit":
		return strings.TrimSpace(spotStrategy)
	default:
		return "NoSpot"
	}
}

func (s *Service) DescribeAvailableZones(ctx context.Context, region, instanceType, diskCategory string) ([]map[string]any, error) {
	return s.DescribeAvailableZonesWithSpot(ctx, region, instanceType, diskCategory, "NoSpot")
}

func (s *Service) DescribeAvailableZonesWithSpot(ctx context.Context, region, instanceType, diskCategory, spotStrategy string) ([]map[string]any, error) {
	params := map[string]string{
		"RegionId":            region,
		"DestinationResource": "Zone",
		"InstanceType":        instanceType,
		"InstanceChargeType":  "PostPaid",
		"SpotStrategy":        normalizedSpotStrategy(spotStrategy),
		"NetworkCategory":     "vpc",
		"IoOptimized":         "optimized",
	}
	if diskCategory != "" {
		params["SystemDiskCategory"] = diskCategory
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	result, err := ecs.Call(ctx, "DescribeAvailableResource", params)
	if err != nil {
		return nil, err
	}
	zones := mapsAt(result, "AvailableZones.AvailableZone")
	if len(zones) == 0 {
		zones = mapsAt(result, "Zones.Zone")
	}
	out := make([]map[string]any, 0, len(zones))
	for _, zone := range zones {
		status := strings.ToLower(stringValue(zone["Status"]))
		if status != "" && status != "available" && status != "stock" {
			continue
		}
		cat := strings.ToLower(stringValue(zone["StatusCategory"]))
		if cat == "withoutstock" || cat == "soldout" || cat == "closedwithstock" || cat == "closedwithoutstock" {
			continue
		}
		out = append(out, zone)
	}
	return out, nil
}

func (s *Service) DescribeImagesWithArchitecture(ctx context.Context, region, osKey, architecture string) ([]map[string]any, error) {
	return s.describeImages(ctx, region, osKey, architecture)
}

func (s *Service) GetSystemDiskOptions(ctx context.Context, region, zone, instanceType string) ([]map[string]any, error) {
	return s.GetSystemDiskOptionsWithSpot(ctx, region, zone, instanceType, "NoSpot")
}

func (s *Service) GetSystemDiskOptionsWithSpot(ctx context.Context, region, zone, instanceType, spotStrategy string) ([]map[string]any, error) {
	result, err := s.ECS.Call(ctx, "DescribeAvailableResource", map[string]string{
		"RegionId":            region,
		"ZoneId":              zone,
		"DestinationResource": "SystemDisk",
		"InstanceType":        instanceType,
		"InstanceChargeType":  "PostPaid",
		"SpotStrategy":        normalizedSpotStrategy(spotStrategy),
		"NetworkCategory":     "vpc",
		"IoOptimized":         "optimized",
	})
	if err != nil {
		return nil, err
	}
	return diskOptionsFromResponse(result), nil
}

func (s *Service) DescribeInstances(ctx context.Context, region string) ([]Instance, error) {
	const pageSize = 100
	const maxPages = 10000
	instances := make([]Instance, 0)
	for page := 1; page <= maxPages; page++ {
		result, err := s.ECS.Call(ctx, "DescribeInstances", map[string]string{
			"RegionId":               region,
			"PageNumber":             strconv.Itoa(page),
			"PageSize":               strconv.Itoa(pageSize),
			"AdditionalAttributes.1": "NETWORK_PRIMARY_ENI_IP",
		})
		if err != nil {
			return nil, err
		}
		items := mapsAt(result, "Instances.Instance")
		total := intValue(result["TotalCount"])
		if total > 0 && len(items) == 0 && len(instances) < total {
			return nil, fmt.Errorf("DescribeInstances returned an incomplete page")
		}
		for _, item := range items {
			instances = append(instances, instanceFromMap(item))
		}
		if total > 0 && len(instances) >= total {
			return instances, nil
		}
		if len(items) < pageSize {
			return instances, nil
		}
	}
	return nil, fmt.Errorf("DescribeInstances exceeded the pagination safety limit")
}

func (s *Service) DescribeInstance(ctx context.Context, region, id string) (*Instance, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("查询实例必须指定实例 ID")
	}
	ids, _ := json.Marshal([]string{id})
	result, err := s.ECS.Call(ctx, "DescribeInstances", map[string]string{
		"RegionId":               region,
		"InstanceIds":            string(ids),
		"AdditionalAttributes.1": "NETWORK_PRIMARY_ENI_IP",
	})
	if err != nil {
		return nil, err
	}
	container, ok := result["Instances"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("DescribeInstances 响应缺少实例列表，无法确认 %s", id)
	}
	items, ok := container["Instance"].([]any)
	if !ok {
		return nil, fmt.Errorf("DescribeInstances 实例列表格式异常，无法确认 %s", id)
	}
	for _, raw := range items {
		item, valid := raw.(map[string]any)
		if valid && stringValue(item["InstanceId"]) == id {
			v := instanceFromMap(item)
			return &v, nil
		}
	}
	if len(items) == 0 && fmt.Sprint(result["TotalCount"]) == "0" {
		return nil, &APIError{Code: "InvalidInstanceId.NotFound", Message: fmt.Sprintf("instance %s not found", id)}
	}
	return nil, fmt.Errorf("DescribeInstances 未返回目标实例 %s，响应无法用于确认实例不存在", id)
}

func (s *Service) DescribeInstancePublicNetworks(ctx context.Context, region string, instanceIDs []string) (map[string]InstancePublicNetwork, error) {
	resources := make(map[string]InstancePublicNetwork, len(instanceIDs))
	seen := make(map[string]struct{}, len(instanceIDs))
	failures := make([]string, 0)
	for _, instanceID := range instanceIDs {
		instanceID = strings.TrimSpace(instanceID)
		if instanceID == "" {
			continue
		}
		if _, ok := seen[instanceID]; ok {
			continue
		}
		seen[instanceID] = struct{}{}
		eips, err := s.EIP.Call(ctx, "DescribeEipAddresses", map[string]string{
			"RegionId":               region,
			"AssociatedInstanceId":   instanceID,
			"AssociatedInstanceType": "EcsInstance",
			"PageSize":               "100",
		})
		if err != nil {
			failures = append(failures, instanceID+": "+err.Error())
			continue
		}
		items := boundEIPs(eips, instanceID)
		if len(items) == 0 {
			if len(mapsAt(eips, "EipAddresses.EipAddress")) > 0 {
				failures = append(failures, instanceID+": EIP 返回绑定对象不匹配")
			}
			continue
		}
		if len(items) != 1 {
			failures = append(failures, instanceID+": EIP 绑定不唯一")
			continue
		}
		first := items[0]
		allocationID := stringValue(first["AllocationId"])
		if allocationID == "" {
			continue
		}
		resources[instanceID] = InstancePublicNetwork{
			AllocationID: allocationID,
			Address:      firstString(first, "IpAddress", "EipAddress", "Address"),
			Bandwidth:    intValue(first["Bandwidth"]),
		}
	}
	if len(failures) > 0 {
		return resources, fmt.Errorf("current EIP lookup: %s", strings.Join(failures, "; "))
	}
	return resources, nil
}

func (s *Service) DescribeBillingResources(ctx context.Context, region string, instanceIDs []string) (map[string]BillingResource, error) {
	resources := make(map[string]BillingResource, len(instanceIDs))
	seen := make(map[string]struct{}, len(instanceIDs))
	failures := make([]string, 0)

	for _, instanceID := range instanceIDs {
		instanceID = strings.TrimSpace(instanceID)
		if instanceID == "" {
			continue
		}
		if _, ok := seen[instanceID]; ok {
			continue
		}
		seen[instanceID] = struct{}{}

		resource := BillingResource{InstanceID: instanceID}
		disks, diskErr := s.ECS.Call(ctx, "DescribeDisks", map[string]string{
			"RegionId":   region,
			"InstanceId": instanceID,
			"MaxResults": "100",
		})
		if diskErr != nil {
			failures = append(failures, "DescribeDisks: "+diskErr.Error())
		} else {
			for _, disk := range mapsAt(disks, "Disks.Disk") {
				if !strings.EqualFold(stringValue(disk["Type"]), "system") {
					continue
				}
				resource.SystemDisk = &BillingSystemDisk{
					Size:     intValue(disk["Size"]),
					Category: stringValue(disk["Category"]),
					Status:   stringValue(disk["Status"]),
				}
				break
			}
		}

		eips, eipErr := s.EIP.Call(ctx, "DescribeEipAddresses", map[string]string{
			"RegionId":               region,
			"AssociatedInstanceId":   instanceID,
			"AssociatedInstanceType": "EcsInstance",
			"PageSize":               "100",
		})
		if eipErr != nil {
			failures = append(failures, "DescribeEipAddresses: "+eipErr.Error())
		} else {
			eipItems := boundEIPs(eips, instanceID)
			if len(eipItems) > 0 {
				first := eipItems[0]
				resource.EIP = &BillingEIP{
					AllocationID: stringValue(first["AllocationId"]),
					Status:       stringValue(first["Status"]),
					Bandwidth:    intValue(first["Bandwidth"]),
					Count:        len(eipItems),
				}
			}
			for _, eip := range eipItems {
				allocationID := stringValue(eip["AllocationId"])
				if allocationID == "" {
					continue
				}
				resources[allocationID] = BillingResource{
					InstanceID: instanceID,
					EIP: &BillingEIP{
						AllocationID: allocationID,
						Status:       stringValue(eip["Status"]),
						Bandwidth:    intValue(eip["Bandwidth"]),
						Count:        1,
					},
				}
			}
		}
		resources[instanceID] = resource
	}

	if len(failures) > 0 {
		return resources, fmt.Errorf("current billing resource lookup: %s", strings.Join(failures, "; "))
	}
	return resources, nil
}

func (s *Service) StartInstance(ctx context.Context, region, id string) error {
	_, err := s.ECS.Call(ctx, "StartInstance", map[string]string{"RegionId": region, "InstanceId": id})
	return err
}

func (s *Service) StopInstance(ctx context.Context, region, id, mode string) error {
	return s.StopInstanceWithOptions(ctx, region, id, mode, false)
}

func (s *Service) StopInstanceWithOptions(ctx context.Context, region, id, mode string, forceStop bool) error {
	params := map[string]string{"RegionId": region, "InstanceId": id, "StoppedMode": mode}
	if forceStop {
		params["ForceStop"] = "true"
	}
	response, err := s.ECS.Call(ctx, "StopInstance", params)
	if err != nil {
		return err
	}
	if requestID, ok := response["RequestId"].(string); !ok || strings.TrimSpace(requestID) == "" {
		return fmt.Errorf("StopInstance 返回缺少 RequestId，停机结果待核实")
	}
	return nil
}

func (s *Service) RebootInstance(ctx context.Context, region, id string, forceStop bool) error {
	params := map[string]string{"RegionId": region, "InstanceId": id}
	if forceStop {
		params["ForceStop"] = "true"
	}
	_, err := s.ECS.Call(ctx, "RebootInstance", params)
	return err
}

func (s *Service) ModifyBandwidth(ctx context.Context, region, id, publicIPMode, eipAllocID string, bandwidth int) error {
	if bandwidth < 1 || bandwidth > 500 {
		return fmt.Errorf("带宽峰值必须在 1 到 500 Mbps 之间")
	}
	if strings.EqualFold(strings.TrimSpace(publicIPMode), "eip") {
		allocID := strings.TrimSpace(eipAllocID)
		if allocID == "" {
			return fmt.Errorf("该实例使用弹性公网 IP (EIP) 模式，但尚未获取到 EIP AllocationId，请先同步实例后再调整带宽")
		}
		profile, err := s.InspectEIPProfile(ctx, region, allocID)
		if err != nil {
			return fmt.Errorf("无法核对 EIP 计费和绑定：%w", err)
		}
		if profile == nil || profile.InstanceID != id || profile.BandwidthPackageID != "" {
			return fmt.Errorf("EIP 绑定已变化或使用共享带宽，请先同步")
		}
		if err := ValidateBandwidth(app.Account{PublicIPMode: "eip", EIPAllocationID: allocID, InternetChargeType: profile.InternetChargeType}, bandwidth, ""); err != nil {
			return err
		}
		_, err = s.EIP.Call(ctx, "ModifyEipAddressAttribute", map[string]string{
			"RegionId":     region,
			"AllocationId": allocID,
			"Bandwidth":    strconv.Itoa(bandwidth),
		})
		if err != nil {
			var apiErr *APIError
			if errors.As(err, &apiErr) && (strings.Contains(strings.ToLower(apiErr.Code), "bandwidthpackage") || strings.Contains(strings.ToLower(apiErr.Message), "bandwidth package")) {
				return fmt.Errorf("该 EIP 已加入共享带宽包，请前往阿里云共享带宽包调整带宽峰值 (%s)", apiErr.Code)
			}
			return err
		}
		return nil
	}
	if bandwidth > 100 {
		if bandwidth > 200 {
			return fmt.Errorf("ECS 普通公网带宽超出 200 Mbps")
		}
		live, err := s.DescribeInstance(ctx, region, id)
		if err != nil || live == nil || live.InstanceChargeType != "PrePaid" || live.InternetChargeType != "PayByBandwidth" {
			return fmt.Errorf("仅已确认包年包月且按固定带宽计费的普通公网可超过 100 Mbps")
		}
	}
	params := map[string]string{
		"RegionId":                region,
		"InstanceId":              id,
		"InternetMaxBandwidthOut": strconv.Itoa(bandwidth),
	}
	_, err := s.ECS.Call(ctx, "ModifyInstanceNetworkSpec", params)
	return err
}

func isTrustedAliyunVNCURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "wss") || u.User != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return false
	}
	return host == "aliyuncs.com" ||
		strings.HasSuffix(host, ".aliyuncs.com") ||
		host == "alibabacloud.com" ||
		strings.HasSuffix(host, ".alibabacloud.com") ||
		host == "vncproxy.aliyun.com" ||
		strings.HasSuffix(host, "-vncproxy.aliyun.com") ||
		strings.HasSuffix(host, ".vnc.aliyun.com")
}

func (s *Service) DescribeInstanceVncURL(ctx context.Context, region, id string) (string, error) {
	return s.DescribeInstanceVncURLForOS(ctx, region, id, "")
}

func (s *Service) DescribeInstanceVncURLForOS(ctx context.Context, region, id, osName string) (string, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return "", err
	}
	result, err := ecs.Call(ctx, "DescribeInstanceVncUrl", map[string]string{
		"RegionId":   region,
		"InstanceId": id,
	})
	if err != nil {
		return "", err
	}
	vncURL := strings.TrimSpace(stringValue(result["VncUrl"]))
	if vncURL == "" {
		return "", fmt.Errorf("阿里云未返回 VNC 地址")
	}
	if !isTrustedAliyunVNCURL(vncURL) {
		return "", fmt.Errorf("阿里云返回的 VNC 地址不受信任或格式无效")
	}
	isWin := "false"
	if strings.Contains(strings.ToLower(osName), "windows") {
		isWin = "true"
	}
	// Official Alibaba Cloud Web Workbench VNC console URL wrapper (15s TTL; never cache).
	return "https://g.alicdn.com/aliyun/ecs-console-vnc2/0.0.8/index.html?vncUrl=" + url.QueryEscape(vncURL) + "&instanceId=" + url.QueryEscape(id) + "&isWindows=" + isWin, nil
}

// Group-only calls cannot prove ownership. Production uses the receipt API.
func (s *Service) BlockSecurityGroupEgress(context.Context, string, string) error {
	return fmt.Errorf("安全组操作需要实例与持久化凭据")
}
func (s *Service) UnblockSecurityGroupEgress(context.Context, string, string) error {
	return fmt.Errorf("缺少本次熔断凭据，已拒绝撤销安全组规则")
}

func (s *Service) WaitEIPStatus(ctx context.Context, region, allocID, wantStatus string, timeout time.Duration) error {
	if strings.TrimSpace(allocID) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		res, err := s.EIP.Call(ctx, "DescribeEipAddresses", map[string]string{
			"RegionId":     region,
			"AllocationId": allocID,
		})
		if err != nil {
			return err
		}
		items := mapsAt(res, "EipAddresses.EipAddress")
		if len(items) == 0 {
			return fmt.Errorf("未查到目标 EIP，无法确认状态")
		}
		if id := stringValue(items[0]["AllocationId"]); id != "" && id != allocID {
			return fmt.Errorf("EIP 查询响应与目标不符")
		}
		status := stringValue(items[0]["Status"])
		if strings.EqualFold(status, wantStatus) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待 EIP %s 状态变为 %s 超时（当前 %s）", allocID, wantStatus, status)
		}
		timer := time.NewTimer(1500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Service) WaitInstanceReady(ctx context.Context, region, id string, timeout time.Duration) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		inst, err := s.DescribeInstance(ctx, region, id)
		if err != nil {
			if time.Now().After(deadline) {
				return err
			}
		} else if inst != nil && (inst.Status == "Running" || inst.Status == "Stopped") {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待实例 %s 就绪超时", id)
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Service) WaitInstanceRunning(ctx context.Context, region, id string, timeout time.Duration) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		inst, err := s.DescribeInstance(ctx, region, id)
		if err != nil {
			if time.Now().After(deadline) {
				return err
			}
		} else if inst != nil && inst.Status == "Running" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待实例 %s 进入 Running 状态超时", id)
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func sanitizeClientToken(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b.WriteByte(c)
		}
	}
	out := b.String()
	if out == "" {
		out = "tok-" + nonce()
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

func (s *Service) DeleteInstance(ctx context.Context, region, id string) error {
	_, err := s.ECS.Call(ctx, "DeleteInstance", map[string]string{"RegionId": region, "InstanceId": id, "Force": "true"})
	return err
}

func (s *Service) RunInstances(ctx context.Context, req RunRequest) (RunResult, error) {
	bandwidth := req.Bandwidth

	if req.PublicIPMode == "eip" {
		bandwidth = 0

	}
	clientToken := sanitizeClientToken(req.ClientToken)
	if clientToken == "" {
		clientToken = sanitizeClientToken(req.InstanceName)
	}
	p := map[string]string{
		"RegionId":                req.RegionID,
		"ZoneId":                  req.ZoneID,
		"InstanceType":            req.InstanceType,
		"ImageId":                 req.ImageID,
		"InstanceName":            req.InstanceName,
		"VSwitchId":               req.VSwitchID,
		"SecurityGroupId":         req.SecurityGroupID,
		"InternetMaxBandwidthOut": strconv.Itoa(bandwidth),

		"InternetChargeType": "PayByTraffic",
		"InstanceChargeType": "PostPaid",
		"Password":           req.Password,
		"Amount":             "1",
		"ClientToken":        clientToken,
		"IoOptimized":        "optimized",
		"DeletionProtection": "false",
	}

	if req.DiskCategory != "" {
		p["SystemDisk.Category"] = req.DiskCategory
		if req.DiskCategory == "cloud_essd" {
			p["SystemDisk.PerformanceLevel"] = "PL0"
		}
	}
	if req.DiskSize > 0 {
		p["SystemDisk.Size"] = strconv.Itoa(req.DiskSize)
	}
	spot := normalizedSpotStrategy(req.SpotStrategy)
	if spot != "NoSpot" {
		p["SpotStrategy"] = spot
		if spot == "SpotWithPriceLimit" && req.SpotPriceLimit > 0 {
			p["SpotPriceLimit"] = strconv.FormatFloat(req.SpotPriceLimit, 'f', 3, 64)
		}
		if req.SpotDuration >= 0 && req.SpotDuration <= 1 {
			p["SpotDuration"] = strconv.Itoa(req.SpotDuration)
		}
	}
	ecsClient, err := s.ecsClient(req.RegionID)
	if err != nil {
		return RunResult{}, err
	}
	if req.VSwitchID != "" && s.VPC != nil {
		if vpcClient, vErr := s.vpcClient(req.RegionID); vErr == nil {
			_ = s.waitVSwitchAvailable(ctx, vpcClient, req.RegionID, req.VSwitchID)
		}
	}
	retryWaits := []time.Duration{
		1500 * time.Millisecond,
		2 * time.Second,
		2500 * time.Millisecond,
		3 * time.Second,
		3 * time.Second,
		4 * time.Second,
		4 * time.Second,
		5 * time.Second,
	}
	var result map[string]any
	for attempt := 0; ; attempt++ {
		result, err = ecsClient.Call(ctx, "RunInstances", p)
		if err == nil || attempt >= len(retryWaits) || !isTransientNetworkNotReadyErr(err) {
			break
		}
		wait := retryWaits[attempt]
		if networkRetryInterval < 1500*time.Millisecond {
			wait = networkRetryInterval
		}
		if !sleepWithContext(ctx, wait) {
			return RunResult{}, ctx.Err()
		}
	}
	if err != nil {
		return RunResult{}, err
	}
	id := strings.TrimSpace(stringValue(result["InstanceId"]))
	if sets, ok := result["InstanceIdSets"].(map[string]any); ok {
		if ids, ok := sets["InstanceIdSet"].([]any); ok && len(ids) == 1 {
			if value, ok := ids[0].(string); ok {
				id = strings.TrimSpace(value)
			}
		}
	}
	if id == "" {
		if ids := mapsAt(result, "InstanceIdSet.InstanceId"); len(ids) > 0 {
			id = stringValue(ids[0]["InstanceId"])
		}
	}
	if id == "" {
		return RunResult{}, fmt.Errorf("创建结果缺少实例 ID，请先核对云端库存，勿重复创建（请求 %s）", stringValue(result["RequestId"]))
	}
	return RunResult{InstanceID: id, PublicIP: stringValue(result["PublicIpAddress"])}, nil
}

func (s *Service) AllocateEIP(ctx context.Context, region string) (string, string, error) {
	return s.AllocateEIPWithBandwidth(ctx, region, 100)
}

func (s *Service) AllocateEIPWithBandwidth(ctx context.Context, region string, bandwidth int) (string, string, error) {
	if bandwidth < 1 {
		bandwidth = 1
	}
	result, err := s.EIP.Call(ctx, "AllocateEipAddress", map[string]string{"RegionId": region, "InternetChargeType": "PayByTraffic", "Bandwidth": strconv.Itoa(bandwidth)})
	return stringValue(result["AllocationId"]), stringValue(result["EipAddress"]), err
}

func (s *Service) AssociateEIP(ctx context.Context, region, allocationID, instanceID string) error {
	_, err := s.EIP.Call(ctx, "AssociateEipAddress", map[string]string{"RegionId": region, "AllocationId": allocationID, "InstanceId": instanceID, "InstanceType": "EcsInstance"})
	return err
}

func (s *Service) UnassociateEIP(ctx context.Context, region, allocationID string) error {
	_, err := s.EIP.Call(ctx, "UnassociateEipAddress", map[string]string{"RegionId": region, "AllocationId": allocationID})
	return err
}

func (s *Service) ReleaseEIP(ctx context.Context, region, allocationID string) error {
	_, err := s.EIP.Call(ctx, "ReleaseEipAddress", map[string]string{"RegionId": region, "AllocationId": allocationID})
	return err
}

func (s *Service) GetTraffic(ctx context.Context, targetRegion string) (float64, error) {
	result, err := s.CDT.Call(ctx, "ListCdtInternetTraffic", nil)
	if err != nil {
		return 0, err
	}
	rawDetails, exists := result["TrafficDetails"]
	if !exists || rawDetails == nil {
		return 0, fmt.Errorf("CDT response missing TrafficDetails")
	}
	details, ok := rawDetails.([]any)
	if !ok {
		if raw, isString := rawDetails.(string); isString {
			if unmarshalErr := json.Unmarshal([]byte(raw), &details); unmarshalErr != nil {
				return 0, fmt.Errorf("CDT TrafficDetails invalid JSON: %w", unmarshalErr)
			}
			if details == nil {
				return 0, fmt.Errorf("CDT response missing TrafficDetails")
			}
			ok = true
		}
	}
	if !ok {
		return 0, fmt.Errorf("CDT response missing TrafficDetails")
	}
	if len(details) == 0 {
		return 0, nil
	}
	targetOverseas := overseasRegion(targetRegion)
	var bytes float64
	for _, raw := range details {
		item, valid := raw.(map[string]any)
		region := strings.TrimSpace(stringValue(item["BusinessRegionId"]))
		n, parseErr := strconv.ParseFloat(fmt.Sprint(item["Traffic"]), 64)
		if !valid || region == "" || !strings.Contains(region, "-") || parseErr != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) || n > 9e18 {
			return 0, fmt.Errorf("CDT 流量明细异常，等待有效采样")
		}
		if overseasRegion(region) == targetOverseas {
			bytes += n
		}
	}
	return bytes / (1024 * 1024 * 1024), nil
}

var errBillingPagination = errors.New("账单分页不完整，拒绝使用部分金额")

func billingPageRows(result map[string]any) ([]map[string]any, error) {
	data, _ := result["Data"].(map[string]any)
	items := data["Items"]
	if wrapper, ok := items.(map[string]any); ok {
		items = wrapper["Item"]
	}
	raw, ok := items.([]any)
	if !ok {
		return nil, errBillingPagination
	}
	rows := anyMaps(raw)
	if len(rows) != len(raw) {
		return nil, errBillingPagination
	}
	for _, r := range rows {
		amount := r["PretaxAmount"]
		if amount == nil {
			amount = r["PretaxGrossAmount"]
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(stringValue(amount)), ",", ""), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, fmt.Errorf("账单金额缺失或无效：%w", errBillingPagination)
		}
	}
	return rows, nil
}

func billingPageToken(result map[string]any, seen map[string]bool) (string, error) {
	data, ok := result["Data"].(map[string]any)
	if !ok {
		return "", errBillingPagination
	}
	raw, exists := data["NextToken"]
	if !exists || raw == nil {
		return "", nil
	}
	tok, ok := raw.(string)
	if !ok || seen[tok] || tok != strings.TrimSpace(tok) {
		return "", errBillingPagination
	}
	if tok != "" {
		seen[tok] = true
	}
	return tok, nil
}

func (s *Service) GetBilling(ctx context.Context, siteType, instanceID, billingCycle string) (float64, float64, string, error) {
	bss := s.WithSite(siteType).BSS
	balance, currency, err := s.GetAccountBalance(ctx, siteType)
	if err != nil {
		return 0, 0, "", err
	}
	params := map[string]string{
		"BillingCycle": billingCycle,
		"InstanceID":   instanceID,
		"Granularity":  "MONTHLY",
		"MaxResults":   "300",
	}
	var total float64
	seenTokens := map[string]bool{}
	for page := 0; page < 50; page++ {
		billResult, err := bss.Call(ctx, "DescribeInstanceBill", params)
		if err != nil {
			return balance, 0, currency, err
		}
		nextToken, err := billingPageToken(billResult, seenTokens)
		if err != nil {
			return balance, 0, currency, err
		}
		items, err := billingPageRows(billResult)
		if err != nil {
			return balance, 0, currency, err
		}
		for _, item := range items {
			if code := firstString(item, "Currency"); code != "" && !strings.EqualFold(currency, code) {
				return balance, 0, currency, fmt.Errorf("账单币种与账户不符")
			}
			total += billingDetailFromMap(item, instanceID, currency, "").Amount
		}
		if nextToken == "" {
			return balance, total, currency, nil
		}
		params["NextToken"] = nextToken
	}
	return balance, 0, currency, fmt.Errorf("DescribeInstanceBill pagination exceeded 50 pages")
}

func (s *Service) GetBillingDetails(ctx context.Context, siteType, billingCycle, requestedDate string) ([]BillingDetail, error) {
	if _, err := time.Parse("2006-01", billingCycle); err != nil {
		return nil, fmt.Errorf("invalid billing cycle %q", billingCycle)
	}
	if parsedDate, err := time.Parse("2006-01-02", requestedDate); err != nil || parsedDate.Format("2006-01") != billingCycle {
		return nil, fmt.Errorf("invalid billing date %q for billing cycle %q", requestedDate, billingCycle)
	}

	splitDetails, splitErr := s.getSplitItemBillingDetails(ctx, siteType, billingCycle, requestedDate)
	if errors.Is(splitErr, errBillingPagination) {
		return nil, splitErr
	}
	if splitErr == nil && len(splitDetails) > 0 {
		return splitDetails, nil
	}

	details, instanceErr := s.getInstanceBillingItemDetails(ctx, siteType, billingCycle, requestedDate)
	if instanceErr == nil && len(details) > 0 {
		return details, nil
	}
	if instanceErr != nil {
		return nil, instanceErr
	}
	return details, nil
}

func (s *Service) getInstanceBillingItemDetails(ctx context.Context, siteType, billingCycle, requestedDate string) ([]BillingDetail, error) {
	return s.getPagedBillingDetails(ctx, siteType, "DescribeInstanceBill", map[string]string{
		"BillingCycle":     billingCycle,
		"BillingDate":      requestedDate,
		"Granularity":      "DAILY",
		"IsBillingItem":    "true",
		"IsHideZeroCharge": "true",
		"MaxResults":       "300",
	}, requestedDate)
}

func (s *Service) getSplitItemBillingDetails(ctx context.Context, siteType, billingCycle, requestedDate string) ([]BillingDetail, error) {
	return s.getPagedBillingDetails(ctx, siteType, "DescribeSplitItemBill", map[string]string{
		"BillingCycle":     billingCycle,
		"BillingDate":      requestedDate,
		"Granularity":      "DAILY",
		"IsHideZeroCharge": "true",
		"MaxResults":       "300",
	}, requestedDate)
}

func (s *Service) getPagedBillingDetails(ctx context.Context, siteType, action string, baseParams map[string]string, fallbackDate string) ([]BillingDetail, error) {
	bss := s.WithSite(siteType).BSS
	params := make(map[string]string, len(baseParams)+1)
	for k, v := range baseParams {
		params[k] = v
	}
	details := make([]BillingDetail, 0)
	seenTokens := map[string]bool{}
	for page := 0; page < 100; page++ {
		result, err := bss.Call(ctx, action, params)
		if err != nil {
			return nil, err
		}
		nextToken, err := billingPageToken(result, seenTokens)
		if err != nil {
			return nil, err
		}
		items, err := billingPageRows(result)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			details = append(details, billingDetailFromMap(item, "", billingCurrency(siteType), fallbackDate))
		}

		if nextToken == "" {
			return sortBillingDetails(details), nil
		}
		params["NextToken"] = nextToken
	}
	return nil, fmt.Errorf("%s pagination exceeded 100 pages: %w", action, errBillingPagination)
}

func billingCurrency(siteType string) string {
	if app.NormalizeSiteType(siteType) == "international" {
		return "USD"
	}
	return "CNY"
}

func sortBillingDetails(details []BillingDetail) []BillingDetail {
	sort.SliceStable(details, func(i, j int) bool {
		if details[i].Date == details[j].Date {
			if details[i].ProductName == details[j].ProductName {
				return details[i].BillingItem < details[j].BillingItem
			}
			return details[i].ProductName < details[j].ProductName
		}
		return details[i].Date > details[j].Date
	})
	return details
}

func billingDetailFromMap(item map[string]any, fallbackInstanceID, fallbackCurrency, fallbackDate string) BillingDetail {
	amount := floatValue(item["PretaxAmount"])
	if _, exists := item["PretaxAmount"]; !exists {
		amount = floatValue(item["PretaxGrossAmount"])
	}
	productCode := firstString(item, "ProductCode", "ProductCodeId")
	productName := firstString(item, "ProductName", "ProductNameEn", "ProductNameZh", "BillingItemName", "BillingItem")
	if productName == "" {
		productName = productCode
	}
	if productName == "" {
		productName = "其他费用"
	}
	instanceID := firstString(item, "InstanceID", "InstanceId")
	if instanceID == "" {
		instanceID = fallbackInstanceID
	}
	currency := firstString(item, "Currency")
	if currency == "" {
		currency = fallbackCurrency
	}
	if currency == "" {
		currency = "CNY"
	}
	productDetail := firstString(item, "SplitProductDetail", "ProductDetail")
	billingItem := firstString(item, "BillingItem", "BillingItemName")
	billingItemCode := firstString(item, "BillingItemCode")
	billingType := firstString(item, "BillingType")
	subscriptionType := firstString(item, "SubscriptionType")
	usage := floatValue(item["Usage"])
	if usage == 0 {
		usage = floatValue(item["UsageAmount"])
	}
	if usage == 0 {
		usage = floatValue(item["Quantity"])
	}
	date := billingDate(firstString(item, "SplitBillingDate", "BillingDate", "BillingDateString", "Date"))
	if date == "" {
		date = fallbackDate
	}
	return BillingDetail{
		CostType: firstString(item, "CostType", "FeeType", "ItemName", "Item", "BillType"), ResourceType: firstString(item, "ResourceType", "ProductType", "InstanceType"),
		Date:              date,
		ProductName:       productName,
		ProductCode:       productCode,
		ProductDetail:     productDetail,
		BillingItem:       billingItem,
		BillingItemCode:   billingItemCode,
		BillingType:       billingType,
		SubscriptionType:  subscriptionType,
		InstanceID:        instanceID,
		Amount:            amount,
		Currency:          currency,
		Usage:             usage,
		Unit:              firstString(item, "Unit", "UsageUnit"),
		InstanceConfig:    firstString(item, "InstanceConfig"),
		ServicePeriod:     int64(floatValue(item["ServicePeriod"])),
		ServicePeriodUnit: firstString(item, "ServicePeriodUnit"),
	}
}

func billingDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	for _, layout := range []string{
		"2006-01-02",
		"2006-01-02 15:04:05",
		time.RFC3339,
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format("2006-01-02")
		}
	}
	if len(value) >= len("2006-01-02") {
		candidate := value[:len("2006-01-02")]
		if _, err := time.Parse("2006-01-02", candidate); err == nil {
			return candidate
		}
	}
	return value
}

func (s *Service) GetAccountBalance(ctx context.Context, siteType string) (float64, string, error) {
	bss := s.WithSite(siteType).BSS
	result, err := bss.Call(ctx, "QueryAccountBalance", nil)
	if err != nil {
		return 0, "", err
	}
	data, ok := result["Data"].(map[string]any)
	if !ok || data == nil {
		return 0, "", fmt.Errorf("余额接口未返回 Data 数据")
	}
	rawAvail, exists := data["AvailableAmount"]
	if !exists || rawAvail == nil {
		return 0, "", fmt.Errorf("余额接口未返回 AvailableAmount 字段")
	}
	var avail float64
	switch v := rawAvail.(type) {
	case float64:
		avail = v
	case int:
		avail = float64(v)
	case int64:
		avail = float64(v)
	case json.Number:
		n, parseErr := v.Float64()
		if parseErr != nil {
			return 0, "", fmt.Errorf("余额接口返回的 AvailableAmount 无效: %w", parseErr)
		}
		avail = n
	case string:
		clean := strings.ReplaceAll(strings.TrimSpace(v), ",", "")
		if clean == "" {
			return 0, "", fmt.Errorf("余额接口返回的 AvailableAmount 为空")
		}
		n, parseErr := strconv.ParseFloat(clean, 64)
		if parseErr != nil {
			return 0, "", fmt.Errorf("余额接口返回的 AvailableAmount 无效: %q", v)
		}
		avail = n
	default:
		return 0, "", fmt.Errorf("余额接口返回的 AvailableAmount 类型无效")
	}
	if math.IsNaN(avail) || math.IsInf(avail, 0) {
		return 0, "", fmt.Errorf("余额接口返回的 AvailableAmount 数值无效")
	}
	currency := stringValue(data["Currency"])
	if currency == "" {
		currency = billingCurrency(siteType)
	}
	return avail, currency, nil
}

func (s *Service) GetBillOverview(ctx context.Context, siteType, billingCycle string) (float64, string, error) {
	summary, err := s.GetBillOverviewSummary(ctx, siteType, billingCycle)
	if err != nil {
		return 0, "", err
	}
	return summary.PretaxAmount, summary.Currency, nil
}

func (s *Service) GetBillOverviewSummary(ctx context.Context, siteType, billingCycle string) (*BillOverviewSummary, error) {
	bss := s.WithSite(siteType).BSS
	result, err := bss.Call(ctx, "QueryBillOverview", map[string]string{"BillingCycle": billingCycle})
	if err != nil {
		return nil, err
	}
	return billOverviewSummary(result, siteType)
}

// QueryBillOverview supplies Currency alongside PretaxAmount, RoundDownDiscount,
// OutstandingAmount, coupons and product breakdown on each line.
func billOverviewSummary(result map[string]any, siteType string) (*BillOverviewSummary, error) {
	data, ok := result["Data"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("账单缺少数据")
	}
	currency := strings.ToUpper(strings.TrimSpace(stringValue(data["Currency"])))
	items := mapsAt(result, "Data.Items.Item")
	if list, ok := data["Items"].([]any); ok {
		items = anyMaps(list)
	}
	for _, item := range items {
		code := strings.ToUpper(strings.TrimSpace(stringValue(item["Currency"])))
		if code == "" {
			continue
		}
		if currency != "" && code != currency {
			return nil, fmt.Errorf("账单包含不同币种，无法直接合计")
		}
		currency = code
	}
	if currency == "" {
		currency = billingCurrency(siteType)
	}
	amount := func(raw any) (float64, error) {
		clean := strings.ReplaceAll(strings.TrimSpace(stringValue(raw)), ",", "")
		n, err := strconv.ParseFloat(clean, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, fmt.Errorf("账单金额无效")
		}
		return n, nil
	}
	optAmount := func(raw any) float64 {
		if raw == nil {
			return 0
		}
		n, err := amount(raw)
		if err != nil {
			return 0
		}
		return n
	}
	isIntl := app.NormalizeSiteType(siteType) == "international"
	summary := &BillOverviewSummary{
		Currency:  currency,
		ByProduct: map[string]float64{},
		FetchedAt: time.Now().Unix(),
	}
	for _, k := range []string{"TotalCost", "TotalAmount"} {
		if data[k] != nil {
			n, err := amount(data[k])
			if err != nil {
				return nil, err
			}
			summary.PretaxAmount = n
			summary.AfterTaxAmount = n
			summary.OutstandingAmount = optAmount(data["OutstandingAmount"])
			if isIntl {
				summary.RoundDownDiscount = optAmount(data["RoundDownDiscount"])
			}
			return summary, nil
		}
	}
	if len(items) == 0 {
		// Empty successful lists are distinct from a malformed response.
		if list, ok := data["Items"].([]any); ok && len(list) == 0 {
			return summary, nil
		}
		if container, ok := data["Items"].(map[string]any); ok {
			if list, ok := container["Item"].([]any); ok && len(list) == 0 {
				return summary, nil
			}
		}
		return nil, fmt.Errorf("账单未返回金额")
	}
	for _, item := range items {
		pretax, err := amount(item["PretaxAmount"])
		if err != nil {
			return nil, err
		}
		summary.PretaxAmount += pretax
		summary.PretaxGrossAmount += optAmount(item["PretaxGrossAmount"])
		summary.InvoiceDiscount += optAmount(item["InvoiceDiscount"])
		summary.DeductedByCoupons += optAmount(item["DeductedByCoupons"]) + optAmount(item["DeductedByCashCoupons"]) + optAmount(item["DeductedByPrepaidCard"])
		if isIntl {
			summary.RoundDownDiscount += optAmount(item["RoundDownDiscount"])
		}
		if item["AfterTaxAmount"] != nil {
			summary.AfterTaxAmount += optAmount(item["AfterTaxAmount"])
		} else {
			summary.AfterTaxAmount += pretax
		}
		summary.PaymentAmount += optAmount(item["PaymentAmount"])
		summary.OutstandingAmount += optAmount(item["OutstandingAmount"])

		cat := BillingDetail{
			ProductCode:   stringValue(item["ProductCode"]),
			ProductName:   stringValue(item["ProductName"]),
			ProductDetail: stringValue(item["ProductDetail"]),
			Amount:        pretax,
		}.Category()
		if pretax != 0 {
			summary.ByProduct[cat] += pretax
		}
	}
	return summary, nil
}

func billOverviewTotal(result map[string]any, siteType string) (float64, string, error) {
	summary, err := billOverviewSummary(result, siteType)
	if err != nil {
		return 0, "", err
	}
	return summary.PretaxAmount, summary.Currency, nil
}

// Sum each (start,end] bucket once. Maximum and Minimum are not average
// rates and cannot be multiplied by an hour to infer transferred bytes.
func metricTotal(points []map[string]any, startMS, endMS, period int64) (float64, int64, int, error) {
	rates := map[int64]float64{}
	var last int64
	var total float64
	for _, point := range points {
		stamp, err := strconv.ParseFloat(fmt.Sprint(point["timestamp"]), 64)
		ts := int64(stamp)
		if err != nil || ts <= 0 || float64(ts) != stamp {
			return 0, 0, 0, fmt.Errorf("CMS 数据点时间无效")
		}
		if ts <= startMS || ts > endMS {
			continue
		}
		rate, err := strconv.ParseFloat(fmt.Sprint(point["Average"]), 64)
		if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 || rate > 1e15 {
			return 0, 0, 0, fmt.Errorf("CMS 平均出站速率无效")
		}
		if prev, seen := rates[ts]; seen {
			if prev != rate {
				return 0, 0, 0, fmt.Errorf("CMS 同一时间点返回冲突值")
			}
			continue
		}
		rates[ts] = rate
		total += rate * float64(period) / 8
		last = max(last, ts)
	}
	return total, last, len(rates), nil
}

func (s *Service) GetOutboundTrafficDelta(ctx context.Context, region, instanceID, publicIP string, startMS, endMS int64) (float64, int64, int, string, error) {
	return s.trafficWindowForRegion(ctx, region, instanceID, publicIP, startMS, endMS, 60, "1440")
}

func (s *Service) GetInstanceMonthlyTraffic(ctx context.Context, region, instanceID, publicIP string, startMS, endMS int64) (float64, int, error) {
	total, _, n, _, err := s.trafficWindowForRegion(ctx, region, instanceID, publicIP, startMS, endMS, 3600, "1440")
	return total, n, err
}

func (s *Service) GetInstanceDailyTraffic(ctx context.Context, region, instanceID, publicIP string, startMS, endMS int64) (float64, int, error) {
	total, _, n, _, err := s.trafficWindowForRegion(ctx, region, instanceID, publicIP, startMS, endMS, 3600, "48")
	return total, n, err
}

// Completed hours and subsequent minutes have disjoint windows. The cursor is
// the most recent data point, never the API request time. If the last hourly
// bucket is late, use minutes to bridge the gap at the top of the hour.
func (s *Service) CurrentMonthTraffic(ctx context.Context, instanceID, publicIP string, monthStart, endMS int64) (float64, int64, int, error) {
	return s.CurrentMonthTrafficForRegion(ctx, s.Region, instanceID, publicIP, monthStart, endMS)
}

// CurrentMonthTrafficForRegion queries current-month outbound CMS traffic for
// the given region (falling back to s.Region when region is empty).
func (s *Service) CurrentMonthTrafficForRegion(ctx context.Context, region, instanceID, publicIP string, monthStart, endMS int64) (float64, int64, int, error) {
	targetRegion := strings.TrimSpace(region)
	if targetRegion == "" {
		targetRegion = s.Region
	}
	boundary := time.UnixMilli(endMS).Truncate(time.Hour).UnixMilli()
	var total float64
	var last int64
	var count int
	if boundary > monthStart {
		var err error
		total, last, count, _, err = s.trafficWindowForRegion(ctx, targetRegion, instanceID, publicIP, monthStart, boundary, 3600, "1440")
		if err != nil && !IsMetricNoDataError(err) {
			return 0, 0, 0, err
		}
	}
	start := max(monthStart, last, endMS-24*3600*1000)
	if start < endMS {
		minutes, at, n, _, err := s.trafficWindowForRegion(ctx, targetRegion, instanceID, publicIP, start, endMS, 60, "1440")
		if err == nil && n > 0 {
			total += minutes
			last = at
			count += n
		} else if count == 0 {
			return 0, 0, 0, err
		}
	}
	if count == 0 {
		return 0, 0, 0, ErrMetricNoData
	}
	return total, last, count, nil
}

func (s *Service) trafficWindow(ctx context.Context, instanceID, publicIP string, startMS, endMS, period int64, length string) (float64, int64, int, string, error) {
	return s.trafficWindowForRegion(ctx, s.Region, instanceID, publicIP, startMS, endMS, period, length)
}

func (s *Service) trafficWindowForRegion(ctx context.Context, region, instanceID, publicIP string, startMS, endMS, period int64, length string) (float64, int64, int, string, error) {
	if endMS <= startMS {
		return 0, startMS, 0, "", nil
	}
	targetRegion := strings.TrimSpace(region)
	if targetRegion == "" {
		targetRegion = s.Region
	}
	cms, err := s.cmsClient(targetRegion)
	if err != nil {
		return 0, startMS, 0, "", err
	}
	type candidate struct{ name, dimensions string }
	dim1, _ := json.Marshal(map[string]string{"instanceId": instanceID})
	candidates := []candidate{{"InternetOutRate", string(dim1)}}
	if publicIP != "" {
		dim2, _ := json.Marshal(map[string]string{"instanceId": instanceID, "ip": publicIP})
		candidates = append([]candidate{{"VPC_PublicIP_InternetOutRate", string(dim2)}}, candidates...)
	}
	var lastErr error
	var best float64
	var latest int64
	var points int
	var name string
	for _, c := range candidates {
		allPoints := make([]map[string]any, 0)
		nextToken := ""
		var candErr error
		truncated := false
		for page := 0; page < 10; page++ {
			params := map[string]string{
				"Namespace": "acs_ecs_dashboard", "MetricName": c.name, "Period": strconv.FormatInt(period, 10),
				"StartTime": strconv.FormatInt(startMS, 10), "EndTime": strconv.FormatInt(endMS, 10), "Dimensions": c.dimensions, "Length": length,
			}
			if nextToken != "" {
				params["NextToken"] = nextToken
			}
			result, err := cms.Call(ctx, "DescribeMetricList", params)
			if err != nil {
				candErr = err
				break
			}
			data, err := metricPoints(result["Datapoints"])
			if err != nil {
				candErr = err
				break
			}
			allPoints = append(allPoints, data...)
			nt := firstString(result, "NextToken")
			if nt == "" || nt == nextToken {
				nextToken = ""
				break
			}
			nextToken = nt
			if page == 9 {
				truncated = true
			}
		}
		if candErr != nil {
			lastErr = candErr
			continue
		}
		if truncated || nextToken != "" {
			lastErr = fmt.Errorf("CMS metric %s pagination exceeded 10 pages", c.name)
			continue
		}
		total, at, n, err := metricTotal(allPoints, startMS, endMS, period)
		if err != nil {
			lastErr = err
			continue
		}
		if n == 0 {
			if lastErr == nil {
				lastErr = fmt.Errorf("%w: CMS metric %s returned no datapoints", ErrMetricNoData, c.name)
			}
			continue
		}
		// Both views can cover the same bytes. Compare them, never add them.
		if points == 0 || total > best || total == best && at > latest {
			best, latest, points, name = total, at, n, c.name
		}
	}
	if points == 0 {
		return 0, startMS, 0, "", lastErr
	}
	return best, latest, points, name, nil
}

func metricPoints(value any) ([]map[string]any, error) {
	if raw, ok := value.(string); ok {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return []map[string]any{}, nil
		}
		var points []map[string]any
		if err := json.Unmarshal([]byte(trimmed), &points); err != nil {
			return nil, err
		}
		return points, nil
	}
	if raw, ok := value.([]any); ok {
		points := make([]map[string]any, 0, len(raw))
		for _, item := range raw {
			if point, ok := item.(map[string]any); ok {
				points = append(points, point)
			}
		}
		return points, nil
	}
	return nil, fmt.Errorf("CMS response missing Datapoints")
}

func overseasRegion(region string) bool {
	region = strings.ToLower(strings.TrimSpace(region))
	if region == "" {
		return false
	}
	return region == "cn-hongkong" || !strings.HasPrefix(region, "cn-")
}

func floatValue(value any) float64 {
	switch v := value.(type) {
	case json.Number:
		n, _ := v.Float64()
		return n
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		clean := strings.ReplaceAll(strings.TrimSpace(v), ",", "")
		n, _ := strconv.ParseFloat(clean, 64)
		return n
	}
	return 0
}

func deriveVSwitchCIDR(vpcCIDR string) string {
	_, ipNet, err := net.ParseCIDR(strings.TrimSpace(vpcCIDR))
	if err != nil || ipNet == nil {
		return "192.168.0.0/24"
	}
	ip4 := ipNet.IP.To4()
	if ip4 == nil {
		return "192.168.0.0/24"
	}
	ones, _ := ipNet.Mask.Size()
	if ones >= 24 {
		return ipNet.String()
	}
	return fmt.Sprintf("%d.%d.%d.0/24", ip4[0], ip4[1], ip4[2])
}

var networkRetryInterval = 1500 * time.Millisecond

func isTransientNetworkNotReadyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, code := range []string{
		"incorrectvswitchstatus",
		"invalidvswitchid.notfound",
		"incorrectvpcstatus",
		"invalidvpcid.notfound",
		"invalidsecuritygroupid.notfound",
		"invalidsecuritygroupstatus",
		"operationconflict",
		"taskconflict",
		"dependencyviolation",
	} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func callWithNetworkRetry(ctx context.Context, attempts int, fn func() (map[string]any, error)) (map[string]any, error) {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		res, err := fn()
		if err == nil {
			return res, nil
		}
		lastErr = err
		if i+1 >= attempts || !isTransientNetworkNotReadyErr(err) {
			return nil, err
		}
		if !sleepWithContext(ctx, networkRetryInterval) {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (s *Service) PrepareNetwork(ctx context.Context, region, cidr, zone, clientCIDR string) (string, string, string, error) {
	return s.PrepareNetworkForPort(ctx, region, cidr, zone, clientCIDR, 22)
}

func (s *Service) PrepareNetworkForPort(ctx context.Context, region, cidr, zone, clientCIDR string, port int) (string, string, string, error) {
	vpcClient, err := s.vpcClient(region)
	if err != nil {
		return "", "", "", err
	}
	ecsClient, err := s.ecsClient(region)
	if err != nil {
		return "", "", "", err
	}
	if strings.TrimSpace(cidr) == "" {
		cidr = "192.168.0.0/16"
	}
	vswitchCIDR := deriveVSwitchCIDR(cidr)
	vpc, err := vpcClient.Call(ctx, "CreateVpc", map[string]string{"RegionId": region, "CidrBlock": cidr, "VpcName": "ecs-controller"})
	if err != nil {
		return "", "", "", err
	}
	vpcID := stringValue(vpc["VpcId"])
	if err := s.waitVPCAvailable(ctx, vpcClient, region, vpcID); err != nil {
		return vpcID, "", "", err
	}
	vs, err := callWithNetworkRetry(ctx, 8, func() (map[string]any, error) {
		return vpcClient.Call(ctx, "CreateVSwitch", map[string]string{"RegionId": region, "VpcId": vpcID, "ZoneId": zone, "CidrBlock": vswitchCIDR, "VSwitchName": "ecs-controller"})
	})
	if err != nil {
		return vpcID, "", "", err
	}
	vsID := stringValue(vs["VSwitchId"])
	if err := s.waitVSwitchAvailable(ctx, vpcClient, region, vsID); err != nil {
		return vpcID, vsID, "", err
	}
	sg, err := callWithNetworkRetry(ctx, 6, func() (map[string]any, error) {
		return ecsClient.Call(ctx, "CreateSecurityGroup", map[string]string{"RegionId": region, "VpcId": vpcID, "SecurityGroupName": "ecs-controller"})
	})
	if err != nil {
		return vpcID, vsID, "", err
	}
	sgID := stringValue(sg["SecurityGroupId"])
	if port <= 0 {
		port = 22
	}
	trimmedCIDR := strings.TrimSpace(clientCIDR)
	if trimmedCIDR != "" && trimmedCIDR != "0.0.0.0/0" && trimmedCIDR != "::/0" {
		ip, ipNet, parseErr := net.ParseCIDR(trimmedCIDR)
		if parseErr != nil {
			return vpcID, vsID, sgID, fmt.Errorf("无效的客户端来源 CIDR: %q", clientCIDR)
		}
		normalizedCIDR := ipNet.String()
		if normalizedCIDR != "0.0.0.0/0" && normalizedCIDR != "::/0" {
			authParams := map[string]string{
				"RegionId":        region,
				"SecurityGroupId": sgID,
				"IpProtocol":      "tcp",
				"PortRange":       strconv.Itoa(port) + "/" + strconv.Itoa(port),
				"Policy":          "accept",
				"Priority":        "1",
				"Description":     "ecs-controller remote access",
			}
			if ip.To4() == nil {
				authParams["Ipv6SourceCidrIp"] = normalizedCIDR
			} else {
				authParams["SourceCidrIp"] = normalizedCIDR
			}
			if _, authErr := callWithNetworkRetry(ctx, 5, func() (map[string]any, error) {
				return ecsClient.Call(ctx, "AuthorizeSecurityGroup", authParams)
			}); authErr != nil {
				return vpcID, vsID, sgID, authErr
			}
		}
	}
	return vpcID, vsID, sgID, nil
}

func (s *Service) waitVPCAvailable(ctx context.Context, vpcClient *RPCClient, region, vpcID string) error {
	if vpcID == "" || vpcClient == nil {
		return nil
	}
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		res, err := vpcClient.Call(ctx, "DescribeVpcs", map[string]string{"RegionId": region, "VpcId": vpcID})
		if err != nil {
			return nil
		}
		if _, hasKey := res["Vpcs"]; !hasKey {
			return nil
		}
		vpcs := mapsAt(res, "Vpcs.Vpc")
		if len(vpcs) > 0 && strings.EqualFold(stringValue(vpcs[0]["Status"]), "Available") {
			return nil
		}
		if !sleepWithContext(ctx, networkRetryInterval) {
			return ctx.Err()
		}
	}
	return fmt.Errorf("等待专有网络 %s 就绪超时，请稍后重试", vpcID)
}

func (s *Service) waitVSwitchAvailable(ctx context.Context, vpcClient *RPCClient, region, vswitchID string) error {
	if vswitchID == "" || vpcClient == nil {
		return nil
	}
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		res, err := vpcClient.Call(ctx, "DescribeVSwitches", map[string]string{"RegionId": region, "VSwitchId": vswitchID})
		if err != nil {
			return nil
		}
		if _, hasKey := res["VSwitches"]; !hasKey {
			return nil
		}
		vswitches := mapsAt(res, "VSwitches.VSwitch")
		if len(vswitches) > 0 && strings.EqualFold(stringValue(vswitches[0]["Status"]), "Available") {
			return nil
		}
		if !sleepWithContext(ctx, networkRetryInterval) {
			return ctx.Err()
		}
	}
	return fmt.Errorf("等待交换机 %s 就绪超时（状态仍为 Pending），请稍后重试", vswitchID)
}

func (s *Service) CleanupNetwork(ctx context.Context, region, vpcID, vswitchID, securityGroupID string) error {
	vpcClient, vErr := s.vpcClient(region)
	ecsClient, eErr := s.ecsClient(region)
	var firstErr error
	if securityGroupID != "" && eErr == nil {
		if _, err := callWithNetworkRetry(ctx, 4, func() (map[string]any, error) {
			return ecsClient.Call(ctx, "DeleteSecurityGroup", map[string]string{"RegionId": region, "SecurityGroupId": securityGroupID})
		}); err != nil && !IsNotFound(err) {
			firstErr = err
		}
	}
	if vswitchID != "" && vErr == nil {
		if _, err := callWithNetworkRetry(ctx, 4, func() (map[string]any, error) {
			return vpcClient.Call(ctx, "DeleteVSwitch", map[string]string{"RegionId": region, "VSwitchId": vswitchID})
		}); err != nil && !IsNotFound(err) && firstErr == nil {
			firstErr = err
		}
	}
	if vpcID != "" && vErr == nil {
		if _, err := callWithNetworkRetry(ctx, 4, func() (map[string]any, error) {
			return vpcClient.Call(ctx, "DeleteVpc", map[string]string{"RegionId": region, "VpcId": vpcID})
		}); err != nil && !IsNotFound(err) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func mapsAt(root map[string]any, path string) []map[string]any {
	var current any = root
	for _, part := range splitPath(path) {
		m, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current = m[part]
	}
	if m, ok := current.(map[string]any); ok {
		if items, ok := m["items"].([]any); ok {
			return anyMaps(items)
		}
		return []map[string]any{m}
	}
	if items, ok := current.([]any); ok {
		return anyMaps(items)
	}
	return nil
}

func splitPath(path string) []string {
	var out []string
	for _, p := range strings.Split(path, ".") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func anyMaps(items []any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, v := range items {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func diskOptionsFromResponse(root map[string]any) []map[string]any {
	options := make([]map[string]any, 0)
	seen := map[string]bool{}
	add := func(category string, min, max int, raw map[string]any) {
		category = strings.TrimSpace(category)
		if category == "" || seen[category] || !isDiskCategory(category) {
			return
		}
		if min <= 0 {
			min = 20
		}
		if max <= 0 {
			max = 32768
		}
		seen[category] = true
		options = append(options, map[string]any{"value": category, "label": diskCategoryLabel(category), "min": min, "max": max, "unit": "GB", "raw": raw})
	}
	for _, item := range collectMaps(root, "AvailableResource") {
		category := firstString(item, "Category", "Value", "SystemDiskCategory")
		if nested, ok := item["SystemDisk"].(map[string]any); ok && category == "" {
			category = stringValue(nested["Category"])
		}
		add(category, firstInt(item, "MinSystemDiskSize", "MinSize", "Min"), firstInt(item, "MaxSystemDiskSize", "MaxSize", "Max"), item)
	}
	for _, item := range collectMaps(root, "SupportedResource") {
		add(firstString(item, "Category", "Value", "Name"), firstInt(item, "MinSize", "MinSystemDiskSize", "Min"), firstInt(item, "MaxSize", "MaxSystemDiskSize", "Max"), item)
	}
	for _, item := range collectMaps(root, "DiskCategory") {
		category := firstString(item, "Category", "Value", "Name")
		add(category, firstInt(item, "MinSize", "MinSystemDiskSize", "Min"), firstInt(item, "MaxSize", "MaxSystemDiskSize", "Max"), item)
	}
	return options
}

func isDiskCategory(category string) bool {
	category = strings.ToLower(category)
	return category == "cloud" || strings.HasPrefix(category, "cloud_") || strings.HasPrefix(category, "ephemeral") || strings.Contains(category, "disk")
}

func collectMaps(value any, key string) []map[string]any {
	result := make([]map[string]any, 0)
	var visit func(any)
	visit = func(current any) {
		switch item := current.(type) {
		case map[string]any:
			for name, child := range item {
				if name == key {
					switch matched := child.(type) {
					case map[string]any:
						result = append(result, matched)
					case []any:
						for _, entry := range matched {
							if mapped, ok := entry.(map[string]any); ok {
								result = append(result, mapped)
							}
						}
					}
				}
				visit(child)
			}
		case []any:
			for _, child := range item {
				visit(child)
			}
		}
	}
	visit(value)
	return result
}

func firstString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if value := stringValue(m[key]); value != "" && value != "<nil>" {
			return value
		}
	}
	return ""
}

func firstInt(m map[string]any, keys ...string) int {
	for _, key := range keys {
		value := intValue(m[key])
		if value > 0 {
			return value
		}
	}
	return 0
}

func diskCategoryLabel(category string) string {
	labels := map[string]string{
		"cloud_essd_entry": "ESSD Entry",
		"cloud_essd":       "ESSD",
		"cloud_auto":       "ESSD AutoPL",
		"cloud_ssd":        "SSD 云盘",
		"cloud_efficiency": "高效云盘",
		"cloud":            "普通云盘",
	}
	if label := labels[category]; label != "" {
		return label
	}
	return category
}

func instanceFromMap(m map[string]any) Instance {
	publicIP := firstIP(m, "PublicIpAddress", "EipAddress", "EIPAddress")
	privateIP := firstNestedIP(m, "VpcAttributes", "PrivateIpAddress", "PrivateIpAddressSet")
	vpcID, vswitchID := "", ""
	if vpc, ok := m["VpcAttributes"].(map[string]any); ok {
		vpcID = firstString(vpc, "VpcId")
		vswitchID = firstString(vpc, "VSwitchId")
	}
	sgID := ""
	if sgContainer, ok := m["SecurityGroupIds"].(map[string]any); ok {
		if arr, ok := sgContainer["SecurityGroupId"].([]any); ok && len(arr) > 0 {
			sgID = stringValue(arr[0])
		}
	}
	rawInternetCharge := strings.TrimSpace(stringValue(m["InternetChargeType"]))
	charge := rawInternetCharge
	eip, _ := m["EipAddress"].(map[string]any)
	alloc := firstString(eip, "AllocationId")
	eipCharge := ""
	if alloc != "" {
		eipCharge = strings.TrimSpace(firstString(eip, "InternetChargeType"))
		charge = eipCharge
	}
	internetChargeType := rawInternetCharge
	if alloc != "" && eipCharge != "" {
		internetChargeType = eipCharge
	} else if internetChargeType == "" {
		internetChargeType = charge
	}
	publicIPv6 := extractPublicIPv6(m)
	reclaim := false
	for _, lock := range mapsAt(m, "OperationLocks.LockReason") {
		if firstString(lock, "LockReason") == "Recycling" {
			reclaim = true
		}
	}
	if locks, ok := m["OperationLocks"].(map[string]any); ok {
		if items, ok := locks["LockReason"].([]any); ok {
			for _, v := range items {
				if v == "Recycling" {
					reclaim = true
				}
			}
		}
	}
	chargeType := firstString(m, "InstanceChargeType")
	expiredTime := normalizeAliyunExpiredTime(firstString(m, "ExpiredTime"), chargeType)
	autoReleaseTime := normalizeAliyunTime(firstString(m, "AutoReleaseTime"))
	return Instance{Charge: charge, Allocation: alloc, Reclaim: reclaim,
		ID:                 stringValue(m["InstanceId"]),
		Name:               stringValue(m["InstanceName"]),
		Status:             stringValue(m["Status"]),
		PublicIP:           publicIP,
		PublicIPv6:         publicIPv6,
		PrivateIP:          privateIP,
		InstanceType:       firstString(m, "InstanceType", "InstanceTypeId"),
		InstanceChargeType: chargeType,
		InternetChargeType: internetChargeType,
		SpotStrategy:       firstString(m, "SpotStrategy"),
		SpotPriceLimit:     floatValue(m["SpotPriceLimit"]),
		SpotDuration:       firstInt(m, "SpotDuration"),
		VPCID:              vpcID,
		VSwitchID:          vswitchID,
		SecurityGroupID:    sgID,
		ZoneID:             firstString(m, "ZoneId"),
		CPU:                firstInt(m, "Cpu", "CpuCoreCount", "CPU", "CoreCount"),
		Memory:             firstInt(m, "Memory", "MemorySize", "MemoryMB", "MemorySizeInMB"),
		OSName:             firstString(m, "OSName", "OSNameEn", "OSNameZh"),
		StoppedMode:        firstString(m, "StoppedMode"),
		InternetBandwidth:  firstInt(m, "InternetMaxBandwidthOut"),
		ExpiredTime:        expiredTime,
		AutoReleaseTime:    autoReleaseTime,
		DeletionProtection: boolField(m["DeletionProtection"]),
	}
}

// ParseAliyunTime parses Alibaba Cloud ISO 8601 timestamps both with and without seconds.
func ParseAliyunTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04Z",
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func normalizeAliyunTime(raw string) string {
	t, ok := ParseAliyunTime(raw)
	if !ok {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func normalizeAliyunExpiredTime(raw, chargeType string) string {
	// Alibaba Cloud returns sentinel "2099-12-31T15:59Z" for PostPaid instances.
	if !strings.EqualFold(strings.TrimSpace(chargeType), "PrePaid") {
		return ""
	}
	t, ok := ParseAliyunTime(raw)
	if !ok || t.Year() >= 2099 {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func firstIP(root map[string]any, keys ...string) string {
	for _, key := range keys {
		if ip := ipValue(root[key]); ip != "" {
			return ip
		}
	}
	return ""
}

func extractPublicIPv6(m map[string]any) string {
	nics := mapsAt(m, "NetworkInterfaces.NetworkInterface")
	var primaryEntry, primaryNICFallback, anyFallback string
	for _, nic := range nics {
		nicPrimary := strings.EqualFold(firstString(nic, "Type"), "Primary") || boolField(nic["Primary"])
		ipv6Rows := mapsAt(nic, "Ipv6Sets.Ipv6Set")
		for _, row := range ipv6Rows {
			addr, ok := parsePublicIPv6(firstString(row, "Ipv6Address", "IPv6Address"))
			if !ok {
				continue
			}
			if boolField(row["Primary"]) {
				if nicPrimary {
					return addr
				}
				if primaryEntry == "" {
					primaryEntry = addr
				}
			}
			if nicPrimary && primaryNICFallback == "" {
				primaryNICFallback = addr
			}
			if anyFallback == "" {
				anyFallback = addr
			}
		}
		if len(ipv6Rows) == 0 {
			if sets, ok := nic["Ipv6Sets"].(map[string]any); ok {
				if arr, ok := sets["Ipv6Set"].([]any); ok {
					for _, item := range arr {
						if raw, ok := item.(string); ok {
							if addr, valid := parsePublicIPv6(raw); valid {
								if nicPrimary && primaryNICFallback == "" {
									primaryNICFallback = addr
								}
								if anyFallback == "" {
									anyFallback = addr
								}
							}
						}
					}
				}
			}
		}
	}
	if primaryEntry != "" {
		return primaryEntry
	}
	if primaryNICFallback != "" {
		return primaryNICFallback
	}
	return anyFallback
}

func parsePublicIPv6(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	addr, err := netip.ParseAddr(s)
	if err != nil || !addr.Is6() || addr.Is4In6() {
		return "", false
	}
	if !addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast() || addr.IsLoopback() || addr.IsPrivate() || addr.IsUnspecified() || addr.IsMulticast() {
		return "", false
	}
	return addr.String(), true
}

func firstNestedIP(root map[string]any, parent string, keys ...string) string {
	nested, ok := root[parent].(map[string]any)
	if !ok {
		return ""
	}
	return firstIP(nested, keys...)
}

func ipValue(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		for _, item := range v {
			if ip := ipValue(item); ip != "" {
				return ip
			}
		}
	case map[string]any:
		for _, key := range []string{"IpAddress", "EipAddress", "PublicIpAddress", "Address"} {
			if ip := ipValue(v[key]); ip != "" {
				return ip
			}
		}
	}
	return ""
}

func intValue(v any) int { n, _ := strconv.Atoi(stringValue(v)); return n }

// Require a dedicated group before installing a rule that affects every member.
func (s *Service) CheckDedicatedGroup(ctx context.Context, region, group, id string) error {
	_, err := s.dedicatedNetwork(ctx, region, group, id)
	return err
}
func (s *Service) dedicatedNetwork(ctx context.Context, region, group, id string) (bool, error) {
	result, err := s.ECS.Call(ctx, "DescribeSecurityGroupAttribute", map[string]string{"RegionId": region, "SecurityGroupId": group})
	if err != nil {
		return false, err
	}
	if stringValue(result["SecurityGroupId"]) != group {
		return false, fmt.Errorf("安全组信息不完整，已拒绝断网")
	}
	instances, err := s.ECS.Call(ctx, "DescribeInstances", map[string]string{"RegionId": region, "SecurityGroupId": group, "PageSize": "10"})
	if err != nil {
		return false, err
	}
	matches := mapsAt(instances, "Instances.Instance")
	if len(matches) != 1 || intValue(instances["TotalCount"]) != 1 || stringValue(matches[0]["InstanceId"]) != id {
		return false, fmt.Errorf("无法确认安全组仅关联目标实例，已拒绝断网")
	}
	members, err := s.ECS.Call(ctx, "DescribeNetworkInterfaces", map[string]string{"RegionId": region, "SecurityGroupId": group, "MaxResults": "100"})
	if err != nil {
		return false, err
	}
	// SecurityGroupId enumerates secondary ENIs only. The instance query
	// also includes the primary ENI and any additional egress paths.
	// MaxResults pagination uses NextToken, not the legacy TotalCount.
	if _, err := checkedGuardInterfaces(members, id, group, false); err != nil {
		return false, err
	}
	attached, err := s.ECS.Call(ctx, "DescribeNetworkInterfaces", map[string]string{"RegionId": region, "InstanceId": id, "MaxResults": "100"})
	if err != nil {
		return false, err
	}
	return checkedGuardInterfaces(attached, id, group, true)
}
