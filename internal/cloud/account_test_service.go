package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// AccountTester checks access without changing cloud resources.
type AccountTester interface {
	TestAccount(context.Context, string, string) AccountTestResult
}

type PermissionCheck struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Required  bool   `json:"required"`
	Policy    string `json:"policy"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	ErrorCode string `json:"errorCode,omitempty"`
}

type AccountTestResult struct {
	Goal       string   `json:"goal,omitempty"`
	Connected  bool     `json:"connected"`
	Unverified []string `json:"unverified,omitempty"`
	Passed     int      `json:"passed"`
	Requested  int      `json:"requested"`
	// Success is retained for clients that accept unavailable power preflights
	// when no instance is in the right state. CoreVerified requires positive evidence.
	Success       bool              `json:"success"`
	CoreVerified  bool              `json:"coreVerified"`
	Status        string            `json:"status"`
	Message       string            `json:"message"`
	InstanceCount *int              `json:"instanceCount,omitempty"`
	Checks        []PermissionCheck `json:"checks"`
}

func (s *Service) TestAccount(parent context.Context, region, siteType string) AccountTestResult {
	return s.TestAccountGoal(parent, region, siteType, "")
}

// An empty goal preserves the original client contract. UI checks only test
// explicitly selected goals and distinguish probe coverage from the full policy.
func (s *Service) TestAccountGoal(parent context.Context, region, siteType, goal string) AccountTestResult {
	ctx, cancel := context.WithTimeout(parent, 40*time.Second)
	defer cancel()
	checks := []PermissionCheck{
		{ID: "ecs_read", Name: "查看实例", Required: true, Policy: "ecs:DescribeRegions, ecs:DescribeInstances"},
		{ID: "cms", Name: "实例流量（CMS）", Required: true, Policy: metricListAction},
		{ID: "cdt", Name: "账号流量（CDT）", Required: true, Policy: "cdt:ListCdtInternetTraffic"},
		{ID: "eip_read", Name: "弹性公网 IP 查询", Required: true, Policy: "vpc:DescribeEipAddresses"},
		{ID: "ecs_start", Name: "开机", Required: true, Policy: "ecs:StartInstance"},
		{ID: "ecs_stop", Name: "关机 / 流量超限自动关机", Required: true, Policy: "ecs:StopInstance"},
		{ID: "ecs_delete", Name: "释放实例", Policy: "ecs:DeleteInstance"},
		{ID: "ecs_create", Name: "创建实例和配置安全组", Policy: "ecs:RunInstances, ecs:CreateSecurityGroup, ecs:AuthorizeSecurityGroup"},
		{ID: "vpc_create", Name: "创建专用网络", Policy: "vpc:CreateVpc"},
		{ID: "vpc_manage", Name: "创建交换机和清理网络", Policy: "vpc:CreateVSwitch, vpc:DeleteVSwitch, vpc:DeleteVpc"},
		{ID: "eip_manage", Name: "创建 / 更换 / 释放 EIP", Policy: "vpc:AllocateEipAddress, vpc:AssociateEipAddress, vpc:UnassociateEipAddress, vpc:ReleaseEipAddress"},
		{ID: "balance", Name: "账户余额", Policy: balanceAction},
		{ID: "bill_overview", Name: "消费概览", Policy: BillOverviewAction},
		{ID: "instance_bill", Name: "实例账单", Policy: "bssapi:DescribeInstanceBill"},
		{ID: "split_bill", Name: "账单明细", Policy: "bssapi:DescribeSplitItemBill"},
	}
	for i := range checks {
		checks[i].Status = "unchecked"
		checks[i].Message = "未执行写操作，请在 RAM 中核对所列操作与资源范围"
	}
	result := AccountTestResult{Checks: checks, Goal: goal}
	if goal != "" {
		mods := ramPresets[goal]
		if goal == "protect" {
			mods = []string{"readonly", "control"}
		}
		if mods == nil {
			return AccountTestResult{Status: "error", Message: "不支持的体检目标"}
		}
		selected := map[string]bool{}
		for _, m := range ramModules {
			for _, id := range mods {
				if m.ID == id {
					for _, act := range m.Actions {
						selected[act] = true
					}
				}
			}
		}
		for i := range checks {
			c := &checks[i]
			included := false
			for _, act := range strings.Split(c.Policy, ", ") {
				included = included || selected[act]
			}
			c.Required = included && c.ID != "ecs_create" && c.ID != "vpc_manage" && c.ID != "eip_manage"
			if !included {
				c.Status = "skipped"
				c.Message = "此用途未选择，未请求"
			}
		}
		for _, m := range ramModules {
			for _, act := range m.Actions {
				if selected[act] {
					covered := false
					for _, c := range checks {
						if c.Required && strings.Contains(", "+c.Policy+", ", ", "+act+", ") {
							covered = true
							break
						}
					}
					if !covered {
						result.Unverified = append(result.Unverified, act)
					}
					delete(selected, act)
				}
			}
		}
	}

	discoveryCtx, discoveryCancel := context.WithTimeout(ctx, 12*time.Second)
	regions, regionErr := s.DescribeRegions(discoveryCtx)
	if invalidAccountCredentials(regionErr) {
		checks[0].Policy = "ecs:DescribeRegions"
		applyPermissionError(&checks[0], regionErr)
		for i := 1; i < len(checks); i++ {
			checks[i].Message = "账号验证失败，未继续检查"
		}
		discoveryCancel()
		result.Status, result.Message = "error", "账号密钥无效，请检查 AK ID 和 AK Secret"
		return result
	}
	instances, instanceErr := s.DescribeInstances(discoveryCtx, region)
	discoveryCancel()
	if regionErr != nil {
		checks[0].Policy = "ecs:DescribeRegions"
		applyPermissionError(&checks[0], regionErr)
	} else if instanceErr != nil {
		checks[0].Policy = "ecs:DescribeInstances"
		applyPermissionError(&checks[0], instanceErr)
	} else {
		found := false
		for _, item := range regions {
			if stringValue(item["RegionId"]) == region {
				found = true
				break
			}
		}
		if found {
			result.Connected = true
			checks[0].Status, checks[0].Message = "ok", "可以查看当前区域的实例"
		} else {
			checks[0].Status, checks[0].Message = "unavailable", "所选区域不可用，请检查区域设置"
		}
	}
	if instanceErr == nil {
		count := len(instances)
		result.InstanceCount = &count
	}
	if invalidAccountCredentials(instanceErr) {
		for i := 1; i < len(checks); i++ {
			checks[i].Message = "账号验证失败，未继续检查"
		}
		result.Status, result.Message = "error", "账号密钥无效，请检查 AK ID 和 AK Secret"
		return result
	}

	type probe struct {
		index  int
		client *RPCClient
		action string
		params map[string]string
		dryRun bool
	}
	end := time.Now().Add(-90 * time.Second).Truncate(time.Minute).UnixMilli()
	metricParams := map[string]string{
		"Namespace": "acs_ecs_dashboard", "MetricName": "InternetOutRate", "Period": "60",
		"StartTime": fmt.Sprint(end - 10*60*1000), "EndTime": fmt.Sprint(end), "Length": "10",
	}
	if len(instances) > 0 {
		dimensions, _ := json.Marshal(map[string]string{"instanceId": instances[0].ID})
		metricParams["Dimensions"] = string(dimensions)
	}
	bss := s.WithSite(siteType).BSS
	billingNow := app.BillingNow(time.Now())
	cycle := billingNow.Format("2006-01")
	cmsClient, cmsErr := s.cmsClient(region)
	probes := []probe{
		{index: 2, client: s.CDT, action: "ListCdtInternetTraffic"},
		{index: 3, client: s.EIP, action: "DescribeEipAddresses", params: map[string]string{"RegionId": region, "PageSize": "1"}},
		{index: 8, client: s.VPC, action: "CreateVpc", params: map[string]string{"RegionId": region, "CidrBlock": "192.168.0.0/16", "DryRun": "true"}, dryRun: true},
		{index: 11, client: bss, action: "QueryAccountBalance"},
		{index: 12, client: bss, action: "QueryBillOverview", params: map[string]string{"BillingCycle": cycle}},
		{index: 13, client: bss, action: "DescribeInstanceBill", params: map[string]string{"BillingCycle": cycle, "Granularity": "MONTHLY", "MaxResults": "1"}},
		{index: 14, client: bss, action: "DescribeSplitItemBill", params: map[string]string{"BillingCycle": cycle, "BillingDate": billingNow.Format("2006-01-02"), "Granularity": "DAILY", "MaxResults": "1"}},
	}
	if cmsErr != nil {
		applyPermissionError(&checks[1], cmsErr)
	} else {
		probes = append([]probe{{index: 1, client: cmsClient, action: "DescribeMetricList", params: metricParams}}, probes...)
	}
	for i, action := range []string{"StartInstance", "StopInstance", "DeleteInstance"} {
		index := 4 + i
		if checks[index].Status == "skipped" {
			continue
		}
		if len(instances) == 0 {
			checks[index].Message = "当前区域没有可供检查的实例，暂时无法验证此权限"
			continue
		}
		instance := instances[0]
		for _, candidate := range instances {
			if (action == "StartInstance" && candidate.Status == "Stopped") || (action == "StopInstance" && candidate.Status == "Running") {
				instance = candidate
				break
			}
		}
		params := map[string]string{"RegionId": region, "InstanceId": instance.ID, "DryRun": "true"}
		if action == "StopInstance" {
			params["StoppedMode"] = "KeepCharging"
		}
		if action == "DeleteInstance" {
			params["Force"] = "true"
		}
		probes = append(probes, probe{index: index, client: s.ECS, action: action, params: params, dryRun: true})
	}

	// Only documented DryRun APIs are allowed here. Never infer write access
	// from a read request or send DryRun to an API that may ignore it.
	var wg sync.WaitGroup
	limit := make(chan struct{}, 6)
	for _, p := range probes {
		if checks[p.index].Status == "skipped" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case limit <- struct{}{}:
				defer func() { <-limit }()
			case <-ctx.Done():
				applyPermissionError(&checks[p.index], ctx.Err())
				return
			}
			probeCtx, probeCancel := context.WithTimeout(ctx, 10*time.Second)
			defer probeCancel()
			response, err := p.client.Call(probeCtx, p.action, p.params)
			var apiErr *APIError
			if p.dryRun {
				if errors.As(err, &apiErr) && apiErr.Code == "DryRunOperation" {
					checks[p.index].Status, checks[p.index].Message = "ok", "权限预检通过，未执行实际操作"
				} else if err == nil {
					checks[p.index].Status, checks[p.index].Message = "unchecked", "接口未返回明确的预检结果，不能确认此权限"
				} else {
					applyPermissionError(&checks[p.index], err)
				}
				return
			}
			if err == nil {
				checks[p.index].Status, checks[p.index].Message = "ok", "接口可访问，未核验业务数据是否完整"
				if goal != "" {
					switch p.action {
					case "DescribeMetricList":
						if pts, e := metricPoints(response["Datapoints"]); e != nil || len(pts) == 0 {
							checks[p.index].Message = "请求成功，本次无可用指标样本"
						}
					case "ListCdtInternetTraffic":
						if response["TrafficDetails"] == nil {
							checks[p.index].Message = "请求成功，未返回流量明细"
						}
					case "DescribeInstanceBill", "DescribeSplitItemBill", "QueryAccountBalance", "QueryBillOverview":
						if response["Data"] == nil {
							checks[p.index].Message = "请求成功，未返回费用数据"
						}
					}
				}
			} else {
				applyPermissionError(&checks[p.index], err)
			}
		}()
	}
	wg.Wait()
	missing, pending := 0, 0
	result.Success, result.CoreVerified = true, true
	for _, check := range checks {
		if check.Required {
			result.Requested++
			if check.Status == "ok" {
				result.Passed++
			}
		}
		if goal != "" && !check.Required {
			continue
		}
		if check.Required && check.Status != "ok" {
			result.CoreVerified = false
			if check.Status != "unchecked" || (check.ID != "ecs_start" && check.ID != "ecs_stop") {
				result.Success = false
			}
		}
		if check.Status == "missing" {
			missing++
		} else if check.Status != "ok" {
			pending++
		}
	}
	result.Status = "warning"
	if missing > 0 {
		result.Status = "missing"
		result.Message = fmt.Sprintf("有 %d 项授权被拒，请核对下方操作和资源范围。未使用的可选功能可以忽略", missing)
	} else if pending > 0 {
		result.Message = "本次有项目未能确认，请按下方提示处理；未验证不代表没有权限"
	} else {
		result.Status, result.Message = "ok", "本次检查的权限均已通过"
	}
	if goal != "" {
		result.Success = result.CoreVerified
		result.Message = fmt.Sprintf("目标抽检 %d/%d 项通过，%d 项授权被拒，%d 项待复核。另有 %d 个操作未直接测试。", result.Passed, result.Requested, missing, pending, len(result.Unverified))
	}
	return result
}

func invalidAccountCredentials(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	code := strings.ToLower(apiErr.Code)
	return strings.Contains(code, "invalidaccesskey") || strings.Contains(code, "signature") || code == "accesskeydisabled"
}

func applyPermissionError(check *PermissionCheck, err error) {
	check.Status = "unavailable"
	check.Message = "暂时无法检查，请检查网络、服务开通情况后重试"
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return
	}
	check.ErrorCode = apiErr.Code
	if invalidAccountCredentials(err) {
		check.Message = "账号密钥无效，请检查 AK ID 和 AK Secret"
		return
	}
	code := strings.ToLower(apiErr.Code)
	message := strings.ToLower(apiErr.Message)
	if IsSiteMismatchError(err) {
		check.Status, check.Message = "unavailable", "账号归属站点（中国站/国际站）与所选站点不匹配，请检查账号站点设置"
		return
	}
	if apiErr.AuthAction != "" {
		check.Policy = apiErr.AuthAction
		check.Status, check.Message = "missing", "云端拒绝了此操作，请检查 RAM 策略、显式拒绝和资源范围"
		return
	}
	explicitForbidden := code == "forbidden" && (strings.Contains(message, "permission") || strings.Contains(message, "not authorized") || strings.Contains(message, "unauthorized") || strings.Contains(message, "access denied") || strings.Contains(message, "ram policy") || strings.Contains(message, "ram user"))
	if explicitForbidden || hasAPIErrorCode(err, "accessdenied", "unauthorizedoperation", "notauthorized", "nopermission", "unauthorized") || code == "forbidden.ram" || strings.HasPrefix(code, "forbidden.ram.") ||
		code == "forbidden.subuser" || code == "forbidden.unauthorized" ||
		strings.HasPrefix(code, "forbidden.nopermission") || strings.HasPrefix(code, "forbidden.accessdenied") {
		check.Status, check.Message = "missing", "缺少此操作权限，请添加对应权限；如已添加，请检查是否限制了区域或实例"
		return
	}
	if strings.Contains(code, "invalid") || strings.Contains(code, "incorrect") || strings.Contains(code, "notfound") {
		check.Status, check.Message = "unchecked", "当前资源或参数不满足预检条件，暂时无法确认权限"
	}
}
