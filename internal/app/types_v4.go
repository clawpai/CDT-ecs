package app

import "time"

// SWASInstance represents an Alibaba Cloud Simple Application Server (SWAS / 轻量应用服务器)
// instance synced into the controller together with its local traffic guard policy.
type SWASInstance struct {
	ID                 int64   `json:"id"`
	GroupKey           string  `json:"groupKey"`
	AccountRemark      string  `json:"accountRemark,omitempty"`
	SiteType           string  `json:"siteType,omitempty"`
	RegionID           string  `json:"regionId"`
	InstanceID         string  `json:"instanceId"`
	InstanceName       string  `json:"instanceName,omitempty"`
	Status             string  `json:"status"`
	PublicIP           string  `json:"publicIp,omitempty"`
	InnerIP            string  `json:"innerIp,omitempty"`
	PlanID             string  `json:"planId,omitempty"`
	ChargeType         string  `json:"chargeType,omitempty"`
	ExpiredTime        string  `json:"expiredTime,omitempty"`
	CPU                int     `json:"cpu"`
	MemoryGB           float64 `json:"memoryGb"`
	DiskGB             int     `json:"diskGb"`
	BandwidthMbps      int     `json:"bandwidthMbps"`
	TrafficUsedGB      float64 `json:"trafficUsedGb"`
	TrafficTotalGB     float64 `json:"trafficTotalGb"`
	TrafficRemainingGB float64 `json:"trafficRemainingGb"`
	TrafficOverflowGB  float64 `json:"trafficOverflowGb"`
	ThresholdPercent   float64 `json:"thresholdPercent"`
	AutoStopEnabled    bool    `json:"autoStopEnabled"`
	AutoStoppedAt      int64   `json:"autoStoppedAt,omitempty"`
	SampleAt           int64   `json:"sampleAt"`
	SampleCycle        string  `json:"sampleCycle"`
	SampleValid        bool    `json:"sampleValid"`
	LastSyncAt         int64   `json:"lastSyncAt"`
}

// StockWatchRule defines a watch rule for ECS instance stock / spot price alerts.
type StockWatchRule struct {
	ID              int64   `json:"id"`
	GroupKey        string  `json:"groupKey"`
	SiteType        string  `json:"siteType,omitempty"`
	RegionID        string  `json:"regionId"`
	ZoneID          string  `json:"zoneId,omitempty"`
	InstanceType    string  `json:"instanceType"`
	SpotStrategy    string  `json:"spotStrategy,omitempty"`
	MaxHourlyPrice  float64 `json:"maxHourlyPrice,omitempty"`
	Currency        string  `json:"currency,omitempty"`
	AlertOnStock    bool    `json:"alertOnStock"`
	Enabled         bool    `json:"enabled"`
	CooldownMinutes int     `json:"cooldownMinutes"`
	LastStatus      string  `json:"lastStatus,omitempty"`
	LastPrice       float64 `json:"lastPrice,omitempty"`
	LastAlertAt     int64   `json:"lastAlertAt,omitempty"`
	LastCheckedAt   int64   `json:"lastCheckedAt,omitempty"`
	CreatedAt       int64   `json:"createdAt"`
}

// CDTStatusCache caches Alibaba Cloud CDT activation status per owner identity.
type CDTStatusCache struct {
	StatusKnown        bool   `json:"statusKnown"`
	RegionsAt          int64  `json:"regionsAt"`
	AttemptAt          int64  `json:"attemptAt"`
	DiagnosticError    string `json:"error,omitempty"`
	Pending            bool   `json:"pending"`
	OwnerKey           string `json:"ownerKey"`
	Enabled            bool   `json:"enabled"`
	CrossBorderEnabled bool   `json:"crossBorderEnabled"`
	CrossBorderKnown   bool   `json:"crossBorderKnown"`
	RegionsJSON        string `json:"regionsJson"`
	CheckedAt          int64  `json:"checkedAt"`
}

// CycleStartForResetDay returns the Beijing-time (UTC+8) start of the current
// traffic cycle and its cycle key for resetDay in 1..28.
//
// When resetDay <= 1 or > 28, it uses the standard calendar month starting on
// day 1 at 00:00:00 +08:00 with cycle key "YYYY-MM".
// For resetDay in 2..28, if now (in Beijing time) is on or after resetDay, the
// cycle starts this month on resetDay; otherwise it starts on resetDay of the
// previous month, with cycle key "YYYY-MM-DD".
func CycleStartForResetDay(now time.Time, resetDay int) (time.Time, string) {
	b := BillingNow(now)
	if resetDay <= 1 || resetDay > 28 {
		start := time.Date(b.Year(), b.Month(), 1, 0, 0, 0, 0, BeijingLocation)
		return start, start.Format("2006-01")
	}
	if b.Day() >= resetDay {
		start := time.Date(b.Year(), b.Month(), resetDay, 0, 0, 0, 0, BeijingLocation)
		return start, start.Format("2006-01-02")
	}
	// Go's time.Date normalizes month 0 (January - 1) to December of year - 1,
	// and resetDay <= 28 is valid for every month including February.
	start := time.Date(b.Year(), b.Month()-1, resetDay, 0, 0, 0, 0, BeijingLocation)
	return start, start.Format("2006-01-02")
}

// BillingCycleKey returns the Beijing-time (UTC+8) billing cycle key for now
// and resetDay: "YYYY-MM" when resetDay <= 1 || resetDay > 28, and "YYYY-MM-DD"
// for custom reset days in 2..28.
func BillingCycleKey(now time.Time, resetDay int) string {
	_, key := CycleStartForResetDay(now, resetDay)
	return key
}

// ValidBillingCycleKey reports whether s is either a valid "YYYY-MM" calendar
// month key or a valid "YYYY-MM-DD" custom reset-day cycle key.
func ValidBillingCycleKey(s string) bool {
	if len(s) == 7 {
		if s[4] != '-' {
			return false
		}
		for i := 0; i < 7; i++ {
			if i == 4 {
				continue
			}
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		_, err := time.Parse("2006-01", s)
		return err == nil
	}
	if len(s) == 10 {
		if s[4] != '-' || s[7] != '-' {
			return false
		}
		for i := 0; i < 10; i++ {
			if i == 4 || i == 7 {
				continue
			}
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		_, err := time.Parse("2006-01-02", s)
		return err == nil
	}
	return false
}
