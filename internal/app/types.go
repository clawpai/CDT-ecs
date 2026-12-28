package app

import (
	"strings"
	"time"
)

// ValidColorTag returns a normalized palette token or empty string.
func NormalizeColorTag(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "emerald", "sky", "amber", "rose", "violet", "cyan", "slate":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

// TruncateRunes trims surrounding whitespace and caps a string at maxRunes Unicode code points.
func TruncateRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || s == "" {
		return ""
	}
	rs := []rune(s)
	if len(rs) > maxRunes {
		return strings.TrimSpace(string(rs[:maxRunes]))
	}
	return s
}

// SplitTags parses a comma/Chinese-comma separated tag list into up to 8 unique normalized tags.
func SplitTags(raw string) []string {
	raw = strings.ReplaceAll(raw, "，", ",")
	raw = strings.ReplaceAll(raw, "、", ",")
	raw = strings.ReplaceAll(raw, ";", ",")
	raw = strings.ReplaceAll(raw, "；", ",")
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		tag := TruncateRunes(p, 20)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, tag)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// JoinTags normalizes a slice of tags back into comma-separated storage format.
func JoinTags(tags []string) string {
	return strings.Join(SplitTags(strings.Join(tags, ",")), ",")
}

// BeijingLocation is Alibaba Cloud CDT's billing timezone (UTC+8).
var BeijingLocation = time.FixedZone("Asia/Shanghai", 8*3600)

func BillingNow(now time.Time) time.Time {
	return now.In(BeijingLocation)
}

type ScheduleWindow struct {
	Days  string `json:"days"`
	Start string `json:"start"`
	End   string `json:"end"`
}
type AccountGroup struct {
	Owner                    string           `json:"-"`
	Windows                  []ScheduleWindow `json:"windows,omitempty"`
	PoolAlias                string           `json:"poolAlias,omitempty"`
	GroupKey                 string           `json:"groupKey"`
	AccessKeyID              string           `json:"AccessKeyId"`
	AccessKeySecret          string           `json:"AccessKeySecret"`
	RegionID                 string           `json:"regionId"`
	SiteType                 string           `json:"siteType"`
	MaxTraffic               float64          `json:"maxTraffic"`
	Remark                   string           `json:"remark"`
	ColorTag                 string           `json:"colorTag,omitempty"`
	Note                     string           `json:"note,omitempty"`
	ScheduleEnabled          bool             `json:"scheduleEnabled"`
	ScheduleMode             string           `json:"scheduleMode,omitempty"` // "daily" (default) or "cron"
	ScheduleStartEnabled     bool             `json:"scheduleStartEnabled"`
	ScheduleStopEnabled      bool             `json:"scheduleStopEnabled"`
	StartTime                string           `json:"startTime"`
	StopTime                 string           `json:"stopTime"`
	ScheduleWeekdays         string           `json:"scheduleWeekdays,omitempty"` // comma-separated 0(Sun)..6(Sat), empty = all days
	StartCron                string           `json:"startCron,omitempty"`
	StopCron                 string           `json:"stopCron,omitempty"`
	ScheduleBlockedByTraffic bool             `json:"scheduleBlockedByTraffic"`
	BalanceAlertThreshold    float64          `json:"balanceAlertThreshold,omitempty"`
	MonthlyBudgetLimit       float64          `json:"monthlyBudgetLimit,omitempty"`
	BudgetAction             string           `json:"budgetAction,omitempty"` // notify_only, stop_and_notify, budget_unbind_eip or budget_block_sg
	BudgetExtrapolate        bool             `json:"budgetExtrapolate,omitempty"`
}

type Account struct {
	ID                       int64
	AccessKeyID              string
	AccessKeySecret          string
	RegionID                 string
	InstanceID               string
	MaxTraffic               float64
	ScheduleEnabled          bool
	ScheduleMode             string
	ScheduleStartEnabled     bool
	ScheduleStopEnabled      bool
	StartTime                string
	StopTime                 string
	ScheduleWeekdays         string
	StartCron                string
	StopCron                 string
	TrafficUsed              float64
	TrafficBillingMonth      string
	InstanceStatus           string
	UpdatedAt                int64
	LastKeepAliveAt          int64
	AutoStartBlocked         bool
	ScheduleLastStartDate    string
	ScheduleLastStopDate     string
	ScheduleStopActive       bool
	ScheduleBlockedByTraffic bool
	Remark                   string
	SiteType                 string
	GroupKey                 string
	InstanceName             string
	InstanceType             string
	InstanceChargeType       string
	SpotStrategy             string
	SpotPriceLimit           float64
	InternetBandwidth        int
	PublicIP                 string
	PublicIPMode             string
	EIPAllocationID          string
	EIPAddress               string
	EIPManaged               bool
	PrivateIP                string
	VPCID                    string
	VSwitchID                string
	SecurityGroupID          string
	ZoneID                   string
	CPU                      int
	Memory                   int
	OSName                   string
	StoppedMode              string
	HealthStatus             string
	TrafficAPIStatus         string
	TrafficAPIMessage        string
	ProtectionSuspended      bool
	ProtectionSuspendReason  string
	ProtectionNotifiedAt     int64
	SoftBreakerState         string
	SoftBreakerMeta          string
	BalanceAlertedAt         int64
	BudgetAlertedAt          int64
	LastSeenAt               int64
	MissingCount             int
	MissingSince             int64
	CloudPresence            string
	IsDeleted                int
	PreferredStopMode        string
	SortOrder                int
	ExpiredTime              string
	AutoReleaseTime          string
	DeletionProtection       bool
	CustomName               string
	CustomTags               string
	CustomNote               string
	ColorTag                 string
	PublicIPv6               string `json:"publicIpv6,omitempty"`
	InternetChargeType       string `json:"internetChargeType,omitempty"`
	TrafficResetDay          int    `json:"trafficResetDay,omitempty"`
	BwScheduleEnabled        bool   `json:"bwScheduleEnabled"`
	BwScheduleLowStart       string `json:"bwScheduleLowStart,omitempty"`
	BwScheduleLowEnd         string `json:"bwScheduleLowEnd,omitempty"`
	BwScheduleLowMbps        int    `json:"bwScheduleLowMbps,omitempty"`
	BwScheduleNormalMbps     int    `json:"bwScheduleNormalMbps,omitempty"`
	BwScheduleActive         bool   `json:"bwScheduleActive"`
}

// DisplayName returns the operator's local alias when set, falling back to
// Alibaba Cloud's instance name and finally the instance ID.
func (a Account) DisplayName() string {
	if s := strings.TrimSpace(a.CustomName); s != "" {
		return s
	}
	if s := strings.TrimSpace(a.InstanceName); s != "" {
		return s
	}
	return strings.TrimSpace(a.InstanceID)
}

type KeepaliveRule struct {
	AccountID   int64  `json:"accountId"`
	Enabled     bool   `json:"enabled"`
	StartTime   string `json:"startTime"`
	EndTime     string `json:"endTime"`
	StartDay    int    `json:"startDay"`
	EndDay      int    `json:"endDay"`
	LastCheckAt int64  `json:"lastCheckAt"`
	LastStartAt int64  `json:"lastStartAt"`
	LastStopAt  int64  `json:"lastStopAt"`
	LastNote    string `json:"lastNote"`
	UpdatedAt   int64  `json:"updatedAt"`
	InWindow    bool   `json:"inWindow,omitempty"`
	YieldedTo   string `json:"yieldedTo,omitempty"`
}

type InstanceOwner struct {
	Kind         string `json:"kind"` // "free" | "keepalive" | "shift" | "balance" | "failover" | "runtime"
	GroupID      int64  `json:"groupId,omitempty"`
	GroupName    string `json:"groupName,omitempty"`
	GroupEnabled bool   `json:"groupEnabled,omitempty"`
	Duty         bool   `json:"duty,omitempty"`
	Label        string `json:"label"`
}

type DNSRecord struct {
	ID         int64  `json:"id"`
	Record     string `json:"record"`
	TargetKind string `json:"targetKind"` // "" | "account" | "group"
	TargetID   int64  `json:"targetId"`
	TargetName string `json:"targetName,omitempty"`
	Note       string `json:"note,omitempty"`
	Proxied    bool   `json:"proxied"`
	TTL        int    `json:"ttl"`
	RecordType string `json:"recordType,omitempty"` // "A" (default/empty), "AAAA", or "BOTH"
	LastIP     string `json:"lastIp"`
	LastIPv6   string `json:"lastIpv6,omitempty"`
	LastStatus string `json:"lastStatus"`
	LastError  string `json:"lastError,omitempty"`
	LastAt     int64  `json:"lastAt"`
	SortOrder  int    `json:"sortOrder"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type EIPProfile struct {
	AllocationID               string `json:"allocationId"`
	IPAddress                  string `json:"ipAddress"`
	RegionID                   string `json:"regionId"`
	ISP                        string `json:"isp"`
	InternetChargeType         string `json:"internetChargeType"`
	ChargeType                 string `json:"chargeType"`
	Bandwidth                  string `json:"bandwidth"`
	AllocBandwidth             string `json:"allocBandwidth"`
	Netmode                    string `json:"netmode"`
	Name                       string `json:"name"`
	ResourceGroupID            string `json:"resourceGroupId"`
	DeletionProtection         bool   `json:"deletionProtection"`
	Status                     string `json:"status"`
	InstanceID                 string `json:"instanceId"`
	InstanceType               string `json:"instanceType"`
	BandwidthPackageID         string `json:"bandwidthPackageId"`
	BandwidthPackageName       string `json:"bandwidthPackageName"`
	BandwidthPackageBandwidth  string `json:"bandwidthPackageBandwidth"`
	BandwidthPackageChargeType string `json:"bandwidthPackageChargeType"`
	HasReservationData         bool   `json:"hasReservationData"`
}

type EIPStep struct {
	Time    int64  `json:"time"`
	Stage   string `json:"stage"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

type EIPReplacement struct {
	ID                 int64      `json:"id"`
	AccountID          int64      `json:"accountId"`
	InstanceID         string     `json:"instanceId"`
	RegionID           string     `json:"regionId"`
	State              string     `json:"state"`
	KeepOld            bool       `json:"keepOld"`
	OldAllocationID    string     `json:"oldAllocationId"`
	OldIP              string     `json:"oldIp"`
	NewAllocationID    string     `json:"newAllocationId"`
	NewIP              string     `json:"newIp"`
	BandwidthPackageID string     `json:"bandwidthPackageId"`
	OldLeftPackage     bool       `json:"oldLeftPackage"`
	NewJoinedPackage   bool       `json:"newJoinedPackage"`
	ClientToken        string     `json:"-"`
	Profile            EIPProfile `json:"profile"`
	Steps              []EIPStep  `json:"steps"`
	LastError          string     `json:"lastError"`
	Attempts           int        `json:"attempts"`
	RetryAt            int64      `json:"retryAt"`
	CreatedAt          int64      `json:"createdAt"`
	UpdatedAt          int64      `json:"updatedAt"`
}

type TrafficProbe struct {
	ID                     int64   `json:"id"`
	AccountID              int64   `json:"accountId"`
	InstanceID             string  `json:"instanceId"`
	TokenHash              string  `json:"-"`
	TokenEncrypted         string  `json:"-"`
	Token                  string  `json:"token,omitempty"`
	Enabled                bool    `json:"enabled"`
	NetMode                string  `json:"netMode"`
	InterfaceName          string  `json:"iface"`
	BillingMonth           string  `json:"billingMonth"`
	TxBytes                float64 `json:"txBytes"`
	RxBytes                float64 `json:"rxBytes"`
	MonthlyBytes           float64 `json:"monthlyBytes"`
	PeakBytes              float64 `json:"peakBytes"`
	CalibrationOffsetBytes float64 `json:"calibrationOffsetBytes"`
	EffectiveGB            float64 `json:"effectiveGb"`
	OutlierIgnored         bool    `json:"outlierIgnored,omitempty"`
	LastRateBps            float64 `json:"lastRateBps"`
	Hostname               string  `json:"hostname"`
	Source                 string  `json:"source"`
	LastReportAt           int64   `json:"lastReportAt"`
	Online                 bool    `json:"online"`
	OfflineAlertedAt       int64   `json:"offlineAlertedAt,omitempty"`
	CPUPct                 float64 `json:"cpuPct"`
	MemPct                 float64 `json:"memPct"`
	DiskPct                float64 `json:"diskPct"`
	Load1                  float64 `json:"load1"`
	UptimeSec              int64   `json:"uptimeSec"`
	CreatedAt              int64   `json:"createdAt"`
	UpdatedAt              int64   `json:"updatedAt"`
}

type SGTempRule struct {
	ID              int64  `json:"id"`
	AccountID       int64  `json:"accountId"`
	RegionID        string `json:"regionId"`
	SecurityGroupID string `json:"securityGroupId"`
	RuleID          string `json:"ruleId"`
	Direction       string `json:"direction"`
	IPProtocol      string `json:"ipProtocol"`
	PortRange       string `json:"portRange"`
	CIDR            string `json:"cidr"`
	DDNSDomain      string `json:"ddnsDomain,omitempty"`
	Description     string `json:"description,omitempty"`
	ExpiresAt       int64  `json:"expiresAt"` // 0 = DDNS persistent sync rule
	LastSyncedAt    int64  `json:"lastSyncedAt,omitempty"`
	CreatedAt       int64  `json:"createdAt"`
}

type BackupPreview struct {
	Valid             bool           `json:"valid"`
	ArchiveBytes      int64          `json:"archiveBytes"`
	ArchiveSHA256     string         `json:"archiveSha256"`
	CreatedAt         string         `json:"createdAt,omitempty"`
	AppVersion        string         `json:"appVersion,omitempty"`
	KeyMatchesCurrent bool           `json:"keyMatchesCurrent"`
	BackupCounts      map[string]int `json:"backupCounts"`
	CurrentCounts     map[string]int `json:"currentCounts"`
	Logos             []string       `json:"logos,omitempty"`
	Warnings          []string       `json:"warnings,omitempty"`
}

type SpotTemplate struct {
	ID                int64   `json:"id"`
	AccountID         int64   `json:"accountId"`
	GroupKey          string  `json:"groupKey"`
	InstanceID        string  `json:"instanceId"`
	Enabled           bool    `json:"enabled"`
	RegionID          string  `json:"regionId"`
	ZoneID            string  `json:"zoneId"`
	InstanceType          string   `json:"instanceType"`
	FallbackInstanceTypes []string `json:"fallbackInstanceTypes,omitempty"`
	ImageID               string   `json:"imageId"`
	OSKey             string  `json:"osKey"`
	InstanceName      string  `json:"instanceName"`
	VPCID             string  `json:"vpcId"`
	VSwitchID         string  `json:"vswitchId"`
	SecurityGroupID   string  `json:"securityGroupId"`
	DiskCategory      string  `json:"systemDiskCategory"`
	DiskSize          int     `json:"systemDiskSize"`
	Bandwidth         int     `json:"internetMaxBandwidthOut"`
	PublicIPMode      string  `json:"publicIpMode"`
	EIPAllocationID   string  `json:"eipAllocationId"`
	SpotStrategy      string  `json:"spotStrategy"`
	SpotPriceLimit    float64 `json:"spotPriceLimit"`
	SpotDuration      int     `json:"spotDuration"`
	LoginPort         int     `json:"loginPort"`
	ClientCIDR        string  `json:"clientCidrIp"`
	LoginPassword     string  `json:"-"`
	CooldownSeconds   int     `json:"cooldownSeconds"`
	MaxRebuildsPerDay int     `json:"maxRebuildsPerDay"`
	RebuildsToday     int     `json:"rebuildsToday"`
	LastRebuildDate   string  `json:"lastRebuildDate"`
	LastRebuildAt     int64   `json:"lastRebuildAt"`
	LastError         string  `json:"lastError"`
	CreatedAt         int64   `json:"createdAt"`
	UpdatedAt         int64   `json:"updatedAt"`
}

type RotationHealthCheck struct {
	Enabled       bool   `json:"enabled,omitempty"`
	Protocol      string `json:"protocol,omitempty"`      // "tcp" | "http" | "https"
	Port          int    `json:"port,omitempty"`          // 1..65535
	Path          string `json:"path,omitempty"`          // for http/https, default "/"
	IntervalSec   int    `json:"intervalSec,omitempty"`   // 30..3600, default 60
	TimeoutSec    int    `json:"timeoutSec,omitempty"`    // 2..30, default 5
	FailThreshold int    `json:"failThreshold,omitempty"` // 1..10, default 3
	Action        string `json:"action,omitempty"`        // "alert_only" | "failover"
}

type RotationHealthStatus struct {
	State           string `json:"state"` // "ok" | "degraded" | "failed" | "unknown" | "paused"
	TargetAccountID int64  `json:"targetAccountId,omitempty"`
	TargetIP        string `json:"targetIp,omitempty"`
	LatencyMS       int64  `json:"latencyMs,omitempty"`
	ConsecutiveFail int    `json:"consecutiveFail,omitempty"`
	FailThreshold   int    `json:"failThreshold,omitempty"`
	LastCheckAt     int64  `json:"lastCheckAt,omitempty"`
	LastOKAt        int64  `json:"lastOkAt,omitempty"`
	LastError       string `json:"lastError,omitempty"`
}

type RotationPoolSummary struct {
	TrafficPoolCount      int      `json:"trafficPoolCount"`
	TrafficAvailable      bool     `json:"trafficAvailable"`
	TotalTrafficUsedGB    float64  `json:"totalTrafficUsedGb"`
	TotalTrafficMaxGB     float64  `json:"totalTrafficMaxGb"`
	TotalTrafficRemainGB  float64  `json:"totalTrafficRemainingGb"`
	DailyTrafficBurnGB    *float64 `json:"dailyTrafficBurnGb,omitempty"`
	TrafficDaysLeft       *float64 `json:"trafficDaysLeft,omitempty"`
	CoversMonthEndTraffic *bool    `json:"coversMonthEndTraffic,omitempty"`
	BillingAccountCount   int      `json:"billingAccountCount"`
	BillingAvailable      bool     `json:"billingAvailable"`
	BudgetCurrency        string   `json:"budgetCurrency,omitempty"`
	MixedCurrency         bool     `json:"mixedCurrency,omitempty"`
	TotalSpent            float64  `json:"totalSpent"`
	TotalUnpostedEst      float64  `json:"totalUnpostedEst,omitempty"`
	TotalRoundDown        float64  `json:"totalRoundDown"`
	TotalOutstanding      float64  `json:"totalOutstanding"`
	TotalBudgetCap        float64  `json:"totalBudgetCap,omitempty"`
	TotalBudgetRemaining  float64  `json:"totalBudgetRemaining,omitempty"`
	DailyCostBurn         *float64 `json:"dailyCostBurn,omitempty"`
	CostDaysLeft          *float64 `json:"costDaysLeft,omitempty"`
	CoversMonthEndBudget  *bool    `json:"coversMonthEndBudget,omitempty"`
	RemainingDaysInMonth  int      `json:"remainingDaysInMonth"`
}

type RotationPlan struct {
	Port        int     `json:"port"`
	Grace       int     `json:"grace"`
	Warm        int     `json:"warm"`
	Cooldown    int     `json:"cooldown"`
	Hours       []int64 `json:"hours"`
	Simulate    bool    `json:"simulate"`
	Cycle       string  `json:"cycle,omitempty"`       // "day" | "month"
	WindowStart string  `json:"windowStart,omitempty"` // "HH:MM"
	WindowEnd   string  `json:"windowEnd,omitempty"`   // "HH:MM" (supports 24:00 & cross-midnight)
	// Daily running window for fixed 24h-cycle shift groups (default off;
	// absent in old plans = disabled, existing behavior unchanged).
	RunWindowEnabled         bool                 `json:"runWindowEnabled,omitempty"`
	RunWindowStart           string               `json:"runWindowStart,omitempty"`           // "HH:MM"
	RunWindowEnd             string               `json:"runWindowEnd,omitempty"`             // "HH:MM" (supports 24:00 & cross-midnight)
	RunWindowAnchorDate      string               `json:"runWindowAnchorDate,omitempty"`      // Beijing date the anchor duty window starts
	RunWindowAnchorAccountID int64                `json:"runWindowAnchorAccountId,omitempty"` // duty member on the anchor date
	EvalIntervalHours        int                  `json:"evalIntervalHours,omitempty"`
	FailoverEnabled          *bool                `json:"failoverEnabled,omitempty"`
	BudgetLimit              float64              `json:"budgetLimit,omitempty"`           // per-account monthly switching threshold
	BudgetCurrency           string               `json:"budgetCurrency,omitempty"`        // "" (auto) | "USD" | "CNY"
	BudgetStrategy           string               `json:"budgetStrategy,omitempty"`        // "relay" (default) | "equalize"
	BudgetDiff               float64              `json:"budgetDiff,omitempty"`            // min gap for equalize
	BudgetIncludeUnposted    *bool                `json:"budgetIncludeUnposted,omitempty"` // default true for budget mode
	BudgetBasis              string               `json:"budgetBasis,omitempty"`           // "pretax" (default) | "outstanding"
	BudgetExhaustedAction    string               `json:"budgetExhaustedAction,omitempty"` // "stop_all" (default) | "keep_lowest"
	BudgetRefreshMinutes     int                  `json:"budgetRefreshMinutes,omitempty"`  // default 15
	HealthCheck              *RotationHealthCheck `json:"healthCheck,omitempty"`
	Note                     string               `json:"note,omitempty"`
	// Composite OR/AND trigger mode ("composite"):
	TriggerLogic             string  `json:"triggerLogic,omitempty"`             // "or" (default) | "and"
	TriggerTrafficGB         float64 `json:"triggerTrafficGb,omitempty"`         // monthly pool traffic redline (GB)
	TriggerDurationHours     float64 `json:"triggerDurationHours,omitempty"`     // continuous duty duration (hours; N days = N*24)
	TriggerBudgetLimit       float64 `json:"triggerBudgetLimit,omitempty"`       // monthly account spend redline
	CompositeExhaustedAction string  `json:"compositeExhaustedAction,omitempty"` // "stop_all" (default) | "keep_lowest"
}
type RotationGroup struct {
	Plan              RotationPlan          `json:"plan"`
	FallbackIP        string                `json:"fallbackIp,omitempty"`
	ID                int64                 `json:"id"`
	Name              string                `json:"name"`
	Mode              string                `json:"mode"` // "shift" | "balance" | "failover" | "runtime" | "budget"
	Enabled           bool                  `json:"enabled"`
	ShiftHours        int                   `json:"shiftHours"`
	BalanceDiffGB     float64               `json:"balanceDiffGb"`
	Cycle             string                `json:"cycle,omitempty"`
	WindowStart       string                `json:"windowStart,omitempty"`
	WindowEnd         string                `json:"windowEnd,omitempty"`
	RunWindowEnabled  bool                  `json:"runWindowEnabled,omitempty"`
	RunWindowStart    string                `json:"runWindowStart,omitempty"`
	RunWindowEnd      string                `json:"runWindowEnd,omitempty"`
	RunWindowInside   bool                  `json:"runWindowInside,omitempty"` // evaluated at list time
	RunWindowNextAt   int64                 `json:"runWindowNextAt,omitempty"` // next window start/end (unix)
	EvalIntervalHours int                   `json:"evalIntervalHours,omitempty"`
	DomainRecord      string                `json:"domainRecord"`
	DNSMode           string                `json:"dnsMode"` // "single_active" | "round_robin"
	DNSProxied        bool                  `json:"dnsProxied"`
	ActiveAccountID   int64                 `json:"activeAccountId"`
	LastSwitchAt      int64                 `json:"lastSwitchAt"`
	LastSwitchNote    string                `json:"lastSwitchNote"`
	NextSwitchAt      int64                 `json:"nextSwitchAt,omitempty"`
	NextEvalAt        int64                 `json:"nextEvalAt,omitempty"`
	DutyElapsedHours  float64               `json:"dutyElapsedHours,omitempty"`
	Phase             string                `json:"phase,omitempty"`
	BoundDomains      []string              `json:"boundDomains,omitempty"`
	PoolSummary       *RotationPoolSummary  `json:"poolSummary,omitempty"`
	HealthStatus      *RotationHealthStatus `json:"healthStatus,omitempty"`
	Members           []RotationMember      `json:"members"`
	CreatedAt         int64                 `json:"createdAt"`
	UpdatedAt         int64                 `json:"updatedAt"`
}

type RotationMember struct {
	ID                  int64    `json:"id"`
	RotationID          int64    `json:"rotationId"`
	AccountID           int64    `json:"accountId"`
	Priority            int      `json:"priority"`
	SlotName            string   `json:"slotName,omitempty"`
	Hours               float64  `json:"hours,omitempty"`
	StartTime           string   `json:"startTime,omitempty"`
	EndTime             string   `json:"endTime,omitempty"`
	StartDay            int      `json:"startDay,omitempty"`
	EndDay              int      `json:"endDay,omitempty"`
	OffAction           string   `json:"offAction,omitempty"` // "keep" | "stop"
	Disabled            bool     `json:"disabled,omitempty"`
	Enabled             *bool    `json:"enabled,omitempty"`
	InstanceID          string   `json:"instanceId,omitempty"`
	InstanceName        string   `json:"instanceName,omitempty"`
	CustomName          string   `json:"customName,omitempty"`
	ColorTag            string   `json:"colorTag,omitempty"`
	AccountColor        string   `json:"accountColor,omitempty"`
	CustomTags          []string `json:"customTags,omitempty"`
	Remark              string   `json:"remark,omitempty"`
	RegionID            string   `json:"regionId,omitempty"`
	SiteType            string   `json:"siteType,omitempty"`
	SpotStrategy        string   `json:"spotStrategy,omitempty"`
	PreferredStopMode   string   `json:"preferredStopMode,omitempty"`
	PublicIP            string   `json:"publicIp,omitempty"`
	Status              string   `json:"status,omitempty"`
	TrafficUsed         float64  `json:"trafficUsed,omitempty"`
	MaxTraffic          float64  `json:"maxTraffic,omitempty"`
	InstanceTrafficUsed float64  `json:"instanceTrafficUsed,omitempty"`
	PoolTrafficUsed     float64  `json:"poolTrafficUsed,omitempty"`
	PoolTrafficMax      float64  `json:"poolTrafficMax,omitempty"`
	PoolRemaining       float64  `json:"poolRemaining,omitempty"`
	PoolAvailable       bool     `json:"poolAvailable,omitempty"`
	PoolShared          bool     `json:"poolShared,omitempty"`
	TrafficLocked       bool     `json:"trafficLocked,omitempty"`
	CostAvailable       bool     `json:"costAvailable,omitempty"`
	CostShared          bool     `json:"costShared,omitempty"`
	CostCurrency        string   `json:"costCurrency,omitempty"`
	AccountSpent        float64  `json:"accountSpent,omitempty"`
	AccountUnpostedEst  float64  `json:"accountUnpostedEst,omitempty"`
	AccountEffective    float64  `json:"accountEffectiveCost,omitempty"`
	AccountRoundDown    float64  `json:"accountRoundDown,omitempty"`
	AccountOutstanding  float64  `json:"accountOutstanding,omitempty"`
	AccountDailyBurn    *float64 `json:"accountDailyBurn,omitempty"`
	AccountDaysLeft     *float64 `json:"accountDaysLeft,omitempty"`
	CostFetchedAt       int64    `json:"costFetchedAt,omitempty"`
	BudgetExhausted     bool     `json:"budgetExhausted,omitempty"`
	CompositeExhausted  bool     `json:"compositeExhausted,omitempty"`
	TrafficReached      bool     `json:"trafficReached,omitempty"`
	BudgetReached       bool     `json:"budgetReached,omitempty"`
}

type PasskeyMeta struct {
	ID           int64  `json:"id"`
	CredentialID string `json:"credentialId"`
	Name         string `json:"name"`
	CreatedAt    int64  `json:"createdAt"`
	LastUsedAt   int64  `json:"lastUsedAt"`
}

type APIKeyRecord struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	KeyPrefix  string `json:"keyPrefix"`
	Scopes     string `json:"scopes"` // "read" or "read,control"
	LastUsedAt int64  `json:"lastUsedAt"`
	CreatedAt  int64  `json:"createdAt"`
	RevokedAt  int64  `json:"revokedAt"`
}

type SessionRecord struct {
	ID        string `json:"id"`
	IDPrefix  string `json:"idPrefix"`
	IP        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	CreatedAt int64  `json:"createdAt"`
	ExpiresAt int64  `json:"expiresAt"`
	Current   bool   `json:"current"`
}

type EcsTask struct {
	TaskID        string         `json:"task_id"`
	PreviewID     string         `json:"preview_id"`
	GroupKey      string         `json:"account_group_key"`
	RegionID      string         `json:"region_id"`
	InstanceType  string         `json:"instance_type"`
	Status        string         `json:"status"`
	Step          string         `json:"step"`
	ErrorMessage  string         `json:"error_message"`
	InstanceID    string         `json:"instance_id"`
	PublicIP      string         `json:"public_ip"`
	LoginUser     string         `json:"login_user"`
	LoginPassword string         `json:"login_password,omitempty"`
	Payload       map[string]any `json:"payload,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type EcsPreview struct {
	Account           map[string]any `json:"account"`
	RegionID          string         `json:"regionId"`
	ZoneID            string         `json:"zoneId"`
	InstanceType      string         `json:"instanceType"`
	InstanceName      string         `json:"instanceName"`
	OSKey             string         `json:"osKey"`
	OSLabel           string         `json:"osLabel"`
	ImageID           string         `json:"imageId"`
	LoginUser         string         `json:"loginUser"`
	LoginPort         int            `json:"loginPort"`
	ClientCIDR        string         `json:"clientCidrIp"`
	InternetBandwidth int            `json:"internetMaxBandwidthOut"`
	PublicIPMode      string         `json:"publicIpMode"`
	PublicIPModeLabel string         `json:"publicIpModeLabel"`
	SystemDisk        map[string]any `json:"systemDisk"`
	Network           map[string]any `json:"network"`
	Pricing           map[string]any `json:"pricing"`
	Warnings          []string       `json:"warnings"`
}
