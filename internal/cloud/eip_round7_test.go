package cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestAddCommonBandwidthPackageIPValidationAndIdempotency(t *testing.T) {
	newTestService := func(t *testing.T, handler http.HandlerFunc) *Service {
		t.Helper()
		srv := httptest.NewServer(handler)
		t.Cleanup(srv.Close)
		rpc := &RPCClient{
			HTTPClient: srv.Client(),
			Endpoint:   srv.URL + "/",
			Version:    "2016-04-28",
			Product:    "Vpc",
			AccessKey:  "ak-test",
			Secret:     "sk-test",
		}
		return &Service{VPC: rpc, EIP: rpc}
	}

	t.Run("not_found_api_error_never_swallowed", func(t *testing.T) {
		var describeCalls atomic.Int32
		svc := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("Action") {
			case "AddCommonBandwidthPackageIp":
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"Code":    "InvalidBandwidthPackageId.NotFound",
					"Message": "The specified BandwidthPackageId does not exist.",
				})
			case "DescribeEipAddresses":
				describeCalls.Add(1)
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]any{"EipAddresses": map[string]any{"EipAddress": []any{}}})
			}
		})
		err := svc.AddCommonBandwidthPackageIP(context.Background(), "cn-hongkong", "cbwp-missing", "eip-1")
		if err == nil {
			t.Fatal("expected NotFound error to be returned, got nil")
		}
		if describeCalls.Load() != 0 {
			t.Fatalf("expected InspectEIPProfile not to be called on NotFound, called %d times", describeCalls.Load())
		}
	})

	for _, tc := range []struct {
		name string
		code string
		msg  string
	}{
		{"not_exist_phrase", "OperationDenied", "BandwidthPackage does not exist"},
		{"doesnt_exist_phrase", "OperationDenied", "IpInstanceId doesn't exist"},
		{"notexist_token", "ResourceNotExist", "Target resource NotExist"},
		{"other_package", "OperationFailed", "EIP is already associated with other bandwidth package"},
		{"another_package", "OperationFailed", "EIP is already in another bandwidth package"},
	} {
		t.Run(tc.name+"_never_swallowed", func(t *testing.T) {
			var describeCalls atomic.Int32
			svc := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Query().Get("Action") {
				case "AddCommonBandwidthPackageIp":
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"Code":    tc.code,
						"Message": tc.msg,
					})
				case "DescribeEipAddresses":
					describeCalls.Add(1)
					w.WriteHeader(http.StatusOK)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"EipAddresses": map[string]any{
							"EipAddress": []any{
								map[string]any{"AllocationId": "eip-1", "BandwidthPackageId": "cbwp-target"},
							},
						},
					})
				}
			})
			err := svc.AddCommonBandwidthPackageIP(context.Background(), "cn-hongkong", "cbwp-target", "eip-1")
			if err == nil {
				t.Fatalf("expected error for %s (%s), got nil", tc.code, tc.msg)
			}
			if describeCalls.Load() != 0 {
				t.Fatalf("expected no DescribeEipAddresses verification for excluded error %s, got %d", tc.name, describeCalls.Load())
			}
		})
	}

	t.Run("already_succeeds_only_when_profile_confirms_target_package", func(t *testing.T) {
		var describeCalls atomic.Int32
		svc := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("Action") {
			case "AddCommonBandwidthPackageIp":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"Code":    "OperationUnsupported.AlreadyInPackage",
					"Message": "The specified EIP is already in this bandwidth package.",
				})
			case "DescribeEipAddresses":
				describeCalls.Add(1)
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"EipAddresses": map[string]any{
						"EipAddress": []any{
							map[string]any{"AllocationId": "eip-1", "IpAddress": "203.0.113.10", "BandwidthPackageId": "cbwp-target"},
						},
					},
				})
			case "DescribeCommonBandwidthPackages":
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]any{"CommonBandwidthPackages": map[string]any{"CommonBandwidthPackage": []any{}}})
			}
		})
		if err := svc.AddCommonBandwidthPackageIP(context.Background(), "cn-hongkong", "cbwp-target", "eip-1"); err != nil {
			t.Fatalf("expected idempotent nil when profile confirms target package, got: %v", err)
		}
		if describeCalls.Load() != 1 {
			t.Fatalf("expected 1 DescribeEipAddresses call, got %d", describeCalls.Load())
		}
	})

	t.Run("duplicate_returns_original_err_when_profile_mismatch_or_empty", func(t *testing.T) {
		for _, actualPkg := range []string{"", "cbwp-wrong"} {
			svc := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Query().Get("Action") {
				case "AddCommonBandwidthPackageIp":
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"Code":    "Duplicate.IpInstance",
						"Message": "Duplicate IP binding.",
					})
				case "DescribeEipAddresses":
					w.WriteHeader(http.StatusOK)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"EipAddresses": map[string]any{
							"EipAddress": []any{
								map[string]any{"AllocationId": "eip-1", "IpAddress": "203.0.113.10", "BandwidthPackageId": actualPkg},
							},
						},
					})
				case "DescribeCommonBandwidthPackages":
					w.WriteHeader(http.StatusOK)
					_ = json.NewEncoder(w).Encode(map[string]any{"CommonBandwidthPackages": map[string]any{"CommonBandwidthPackage": []any{}}})
				}
			})
			err := svc.AddCommonBandwidthPackageIP(context.Background(), "cn-hongkong", "cbwp-target", "eip-1")
			if err == nil {
				t.Fatalf("expected original error when actual package=%q != target, got nil", actualPkg)
			}
		}
	})
}
