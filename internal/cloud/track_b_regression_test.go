package cloud

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestCurrentMonthTrafficForRegionRoutesExplicitRegion(t *testing.T) {
	var seenHosts []string
	svc := permissionService(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Get("Action") != "DescribeMetricList" {
			return nil, fmt.Errorf("unexpected action %s", q.Get("Action"))
		}
		seenHosts = append(seenHosts, r.URL.Host)
		start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		if q.Get("Period") == "3600" {
			return permissionResponse(200, map[string]any{
				"Datapoints": fmt.Sprintf(`[{"timestamp":%d,"Average":8000}]`, start+3600*1000),
			})
		}
		return permissionResponse(200, map[string]any{"Datapoints": `[]`})
	})
	svc.Region = "cn-hongkong"

	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	endMS := monthStart + 2*3600*1000 + 5*60*1000

	total, _, n, err := svc.CurrentMonthTrafficForRegion(context.Background(), "ap-southeast-1", "i-sg-1", "", monthStart, endMS)
	if err != nil || n == 0 || total <= 0 {
		t.Fatalf("CurrentMonthTrafficForRegion = (%v, %d, %v), want positive bytes", total, n, err)
	}
	if len(seenHosts) == 0 {
		t.Fatal("expected CMS requests to be recorded")
	}
	for _, host := range seenHosts {
		if host != "metrics.ap-southeast-1.aliyuncs.com" {
			t.Fatalf("expected ap-southeast-1 CMS host, got %q (all=%v)", host, seenHosts)
		}
	}

	// Default CurrentMonthTraffic still delegates using s.Region.
	seenHosts = nil
	if _, _, _, err := svc.CurrentMonthTraffic(context.Background(), "i-hk-1", "", monthStart, endMS); err != nil {
		t.Fatalf("CurrentMonthTraffic failed: %v", err)
	}
	for _, host := range seenHosts {
		if host != "metrics.cn-hongkong.aliyuncs.com" {
			t.Fatalf("expected default s.Region cn-hongkong CMS host, got %q", host)
		}
	}
}

func TestIsStopChargingUnsupportedAdditionalAliyunErrorCodes(t *testing.T) {
	supportedFallbacks := []error{
		&APIError{Code: "InvalidInstanceChargeType", Message: "The specified InstanceChargeType does not support this operation."},
		&APIError{Code: "InstanceWithLocalDiskNotSupported", Message: "Instance with local disk does not support StopCharging."},
		errors.New("InvalidInstanceChargeType: prepaid cannot stop charging"),
		errors.New("InstanceWithLocalDiskNotSupported: local disk"),
	}
	for _, err := range supportedFallbacks {
		if !IsStopChargingUnsupported(err) {
			t.Fatalf("IsStopChargingUnsupported(%v) = false, want true", err)
		}
	}
	nonFallbacks := []error{
		nil,
		context.DeadlineExceeded,
		context.Canceled,
		&APIError{Code: "Throttling.User", Message: "Request was denied due to user flow control."},
		errors.New("connection reset by peer"),
	}
	for _, err := range nonFallbacks {
		if IsStopChargingUnsupported(err) {
			t.Fatalf("IsStopChargingUnsupported(%v) = true, want false", err)
		}
	}
}
