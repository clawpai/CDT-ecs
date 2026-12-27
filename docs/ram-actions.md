# 阿里云 API 与 RAM 授权逐项核对

核对日期为 2026-12-27。表中 89 项覆盖当前面板和后台任务的阿里云调用，点击接口名可查看官方依据。79 项可在官方授权表直接核对。另有以下情况需要区分。

- CDT 的四个接口按[官方事件表][CDT]、[只读策略](https://help.aliyun.com/zh/ram/developer-reference/aliyuncdtreadonlyaccess)和[服务关联角色策略](https://help.aliyun.com/zh/ram/developer-reference/aliyunservicerolepolicyforgacdt)核对。CDT 服务开通权限单独勾选。
- ECS 的地域、可用区、实例规格、可用资源和抢占价历史查询以及 STS 身份查询，单接口文档未列独立授权表。兼容脚本沿用同名只读 Action，参考 [ECS 系统策略](https://help.aliyun.com/zh/ram/developer-reference/aliyuncsmanagedautoscalerrolepolicy)和 [STS 系统策略](https://help.aliyun.com/zh/ram/developer-reference/aliyunooschatopsdefaultrolepolicy)。不将它们视为已证实必须单独授予的动作。
- SWAS 同步使用所选地域，当前面板和后台任务未调用 [ListRegions](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-listregions)。未为这个客户端辅助函数授予权限。费用中心已对照[国际站授权表](https://www.alibabacloud.com/help/en/user-center/developer-reference/api-bssopenapi-2017-12-14-ram)。

“限域组”表示同时填写 UID 和地域时生成器的 Resource 选择。`*` 表示全部资源，`ecs+vpc` 表示同时写入两类 ARN，`ram` 和 `alidns` 仅按 UID 限制。模块列是直接包含该操作的选项。组合功能需取并集，策略示例及使用说明见 [README](../README.MD#阿里云-ram-子账号权限配置可直接复制)。

| API | RAM Action | 限域组 | 模块 |
| --- | --- | --- | --- |
| [AddDomainRecord][DNS] | `alidns:AddDomainRecord` | `alidns` | `alidns` |
| [DeleteDomainRecord][DNS] | `alidns:DeleteDomainRecord` | `alidns` | `alidns` |
| [DescribeDomainRecords][DNS] | `alidns:DescribeDomainRecords` | `alidns` | `alidns` |
| [SetDomainRecordStatus][DNS] | `alidns:SetDomainRecordStatus` | `alidns` | `alidns` |
| [UpdateDomainRecord][DNS] | `alidns:UpdateDomainRecord` | `alidns` | `alidns` |
| [QueryAccountBalance][BSS] | `bss:DescribeAcccount` | `*` | `billing` |
| [QueryBillOverview][BSS] | `bss:DescribeBillList` | `*` | `billing`, `budget` |
| [QueryCashCoupons][BSS] | `bss:DescribeCoupons` | `*` | `assets` |
| [QueryResourcePackageInstances][BSS] | `bss:DescribeInstances` | `*` | `assets` |
| [DescribeInstanceBill][BSS] | `bssapi:DescribeInstanceBill` | `*` | `billing` |
| [DescribeSplitItemBill][BSS] | `bssapi:DescribeSplitItemBill` | `*` | `billing` |
| [GetCdtCbServiceStatus][CDT] | `cdt:GetCdtCbServiceStatus` | `*` | `cdt_open`, `readonly` |
| [GetCdtServiceStatus][CDT] | `cdt:GetCdtServiceStatus` | `*` | `cdt_open`, `readonly` |
| [ListCdtInternetTraffic][CDT] | `cdt:ListCdtInternetTraffic` | `*` | `cdt_open`, `readonly` |
| [OpenCdtService][CDT] | `cdt:OpenCdtService` | `*` | `cdt_open` |
| [DescribeMetricLast][CMS] | `cms:QueryMetricLast` | `*` | `readonly` |
| [DescribeMetricList][CMS] | `cms:QueryMetricList` | `*` | `readonly` |
| [AttachKeyPair][ECS] | `ecs:AttachKeyPair` | `ecs` | `keypairs` |
| [AuthorizeSecurityGroup][ECS] | `ecs:AuthorizeSecurityGroup` | `*` | `create_ops`, `sg` |
| [AuthorizeSecurityGroupEgress][ECS] | `ecs:AuthorizeSecurityGroupEgress` | `*` | `sg` |
| [CopyImage][ECS] | `ecs:CopyImage` | `ecs` | `images` |
| [CreateImage][ECS] | `ecs:CreateImage` | `ecs` | `images` |
| [CreateKeyPair][ECS] | `ecs:CreateKeyPair` | `ecs` | `keypairs` |
| [CreateSecurityGroup][ECS] | `ecs:CreateSecurityGroup` | `ecs+vpc` | `create_ops` |
| [CreateSnapshot][ECS] | `ecs:CreateSnapshot` | `ecs` | `storage` |
| [DeleteDisk][ECS] | `ecs:DeleteDisk` | `ecs` | `cleanup` |
| [DeleteImage][ECS] | `ecs:DeleteImage` | `ecs` | `images` |
| [DeleteInstance][ECS] | `ecs:DeleteInstance` | `ecs` | `create_ops` |
| [DeleteSecurityGroup][ECS] | `ecs:DeleteSecurityGroup` | `ecs` | `create_ops` |
| [DeleteSnapshot][ECS] | `ecs:DeleteSnapshot` | `ecs` | `cleanup` |
| [DescribeAvailableResource][DescribeAvailableResource] | `ecs:DescribeAvailableResource` | `*` | `create_ops`, `pricing` |
| [DescribeCloudAssistantStatus][ECS] | `ecs:DescribeCloudAssistantStatus` | `ecs` | `assistant` |
| [DescribeDisks][ECS] | `ecs:DescribeDisks` | `ecs` | `cleanup`, `readonly`, `storage` |
| [DescribeImages][ECS] | `ecs:DescribeImages` | `ecs` | `create_ops`, `images`, `storage` |
| [DescribeInstanceHistoryEvents][ECS] | `ecs:DescribeInstanceHistoryEvents` | `*` | `readonly` |
| [DescribeInstanceTypes][DescribeInstanceTypes] | `ecs:DescribeInstanceTypes` | `*` | `create_ops`, `pricing`, `storage` |
| [DescribeInstanceVncUrl][ECS] | `ecs:DescribeInstanceVncUrl` | `ecs` | `vnc` |
| [DescribeInstances][ECS] | `ecs:DescribeInstances` | `ecs` | `bandwidth`, `create_ops`, `eip`, `readonly`, `sg` |
| [DescribeInvocationResults][ECS] | `ecs:DescribeInvocationResults` | `ecs` | `assistant` |
| [DescribeKeyPairs][ECS] | `ecs:DescribeKeyPairs` | `ecs` | `keypairs` |
| [DescribeNetworkInterfaces][ECS] | `ecs:DescribeNetworkInterfaces` | `ecs` | `sg` |
| [DescribePrice][ECS] | `ecs:DescribePrice` | `*` | `create_ops`, `pricing` |
| [DescribeRegions][DescribeRegions] | `ecs:DescribeRegions` | `*` | `readonly` |
| [DescribeSecurityGroupAttribute][ECS] | `ecs:DescribeSecurityGroupAttribute` | `ecs` | `sg` |
| [DescribeSnapshots][ECS] | `ecs:DescribeSnapshots` | `ecs` | `cleanup`, `readonly`, `storage` |
| [DescribeSpotPriceHistory][DescribeSpotPriceHistory] | `ecs:DescribeSpotPriceHistory` | `*` | `create_ops`, `pricing` |
| [DescribeZones][DescribeZones] | `ecs:DescribeZones` | `*` | `create_ops`, `pricing` |
| [DetachKeyPair][ECS] | `ecs:DetachKeyPair` | `ecs` | `keypairs` |
| [ImportKeyPair][ECS] | `ecs:ImportKeyPair` | `ecs` | `keypairs` |
| [ModifyInstanceAttribute][ECS] | `ecs:ModifyInstanceAttribute` | `ecs` | `attributes` |
| [ModifyInstanceAutoReleaseTime][ECS] | `ecs:ModifyInstanceAutoReleaseTime` | `ecs` | `attributes` |
| [ModifyInstanceNetworkSpec][ECS] | `ecs:ModifyInstanceNetworkSpec` | `ecs` | `bandwidth` |
| [ModifyInstanceSpec][ECS] | `ecs:ModifyInstanceSpec` | `ecs` | `attributes` |
| [RebootInstance][ECS] | `ecs:RebootInstance` | `ecs` | `control` |
| [ReplaceSystemDisk][ECS] | `ecs:ReplaceSystemDisk` | `ecs` | `storage` |
| [ResetDisk][ECS] | `ecs:ResetDisk` | `ecs` | `storage` |
| [ResizeDisk][ECS] | `ecs:ResizeDisk` | `ecs` | `storage` |
| [RevokeSecurityGroup][ECS] | `ecs:RevokeSecurityGroup` | `ecs` | `sg` |
| [RevokeSecurityGroupEgress][ECS] | `ecs:RevokeSecurityGroupEgress` | `ecs` | `sg` |
| [RunCommand][ECS] | `ecs:RunCommand` | `*` | `assistant` |
| [RunInstances][ECS] | `ecs:RunInstances` | `*` | `create_ops` |
| [StartInstance][ECS] | `ecs:StartInstance` | `ecs` | `control` |
| [StopInstance][ECS] | `ecs:StopInstance` | `ecs` | `control` |
| [ListAccessKeys][RAM] | `ram:ListAccessKeys` | `ram` | `ram_audit` |
| [GetCallerIdentity][STS] | `sts:GetCallerIdentity` | `*` | `readonly` |
| [CreateFirewallRule][SWAS] | `swas-open:CreateFirewallRule` | `swas-open` | `swas_firewall` |
| [CreateFirewallRules][SWAS] | `swas-open:CreateFirewallRules` | `swas-open` | `swas_firewall` |
| [DeleteFirewallRule][SWAS] | `swas-open:DeleteFirewallRule` | `swas-open` | `swas_firewall` |
| [ListFirewallRules][SWAS] | `swas-open:ListFirewallRules` | `swas-open` | `swas_firewall` |
| [ListInstances][SWAS] | `swas-open:ListInstances` | `swas-open` | `swas` |
| [ListInstancesTrafficPackages][SWAS] | `swas-open:ListInstancesTrafficPackages` | `*` | `swas` |
| [RebootInstance][SWAS] | `swas-open:RebootInstance` | `swas-open` | `swas_control` |
| [StartInstance][SWAS] | `swas-open:StartInstance` | `swas-open` | `swas_control` |
| [StopInstance][SWAS] | `swas-open:StopInstance` | `swas-open` | `swas_control` |
| [AddCommonBandwidthPackageIp][CBWP] | `vpc:AddCommonBandwidthPackageIp` | `vpc` | `eip` |
| [AllocateEipAddress][EIP] | `vpc:AllocateEipAddress` | `vpc` | `eip` |
| [AssociateEipAddress][EIP] | `vpc:AssociateEipAddress` | `vpc` | `eip` |
| [CreateVSwitch][VPC] | `vpc:CreateVSwitch` | `vpc` | `create_ops` |
| [CreateVpc][VPC] | `vpc:CreateVpc` | `vpc` | `create_ops` |
| [DeleteVSwitch][VPC] | `vpc:DeleteVSwitch` | `vpc` | `create_ops` |
| [DeleteVpc][VPC] | `vpc:DeleteVpc` | `vpc` | `create_ops` |
| [DescribeCommonBandwidthPackages][CBWP] | `vpc:DescribeCommonBandwidthPackages` | `vpc` | `eip`, `readonly` |
| [DescribeEipAddresses][EIP] | `vpc:DescribeEipAddresses` | `vpc` | `bandwidth`, `cleanup`, `eip`, `readonly` |
| [DescribeVSwitches][VPC] | `vpc:DescribeVSwitches` | `vpc` | `create_ops` |
| [DescribeVpcs][VPC] | `vpc:DescribeVpcs` | `vpc` | `create_ops` |
| [ModifyEipAddressAttribute][EIP] | `vpc:ModifyEipAddressAttribute` | `vpc` | `bandwidth` |
| [ReleaseEipAddress][EIP] | `vpc:ReleaseEipAddress` | `vpc` | `cleanup`, `eip` |
| [RemoveCommonBandwidthPackageIp][CBWP] | `vpc:RemoveCommonBandwidthPackageIp` | `vpc` | `eip` |
| [UnassociateEipAddress][EIP] | `vpc:UnassociateEipAddress` | `ecs+vpc` | `eip` |

[ECS]: https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-ram
[VPC]: https://help.aliyun.com/zh/vpc/developer-reference/api-vpc-2016-04-28-ram
[EIP]: https://help.aliyun.com/zh/eip/developer-reference/api-vpc-2016-04-28-ram-eips
[CBWP]: https://help.aliyun.com/zh/internet-shared-bandwidth/developer-reference/api-vpc-2016-04-28-ram-brandwidths
[CMS]: https://help.aliyun.com/zh/cms/cloudmonitor-1-0/developer-reference/api-cms-2019-01-01-ram
[BSS]: https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-ram
[DNS]: https://help.aliyun.com/zh/dns/api-alidns-2015-01-09-ram
[SWAS]: https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-ram
[RAM]: https://help.aliyun.com/zh/ram/developer-reference/api-ram-2015-05-01-listaccesskeys
[CDT]: https://help.aliyun.com/zh/actiontrail/product-overview/audit-events-of-cdt
[STS]: https://help.aliyun.com/zh/ram/developer-reference/api-sts-2015-04-01-getcalleridentity
[DescribeAvailableResource]: https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeavailableresource
[DescribeInstanceTypes]: https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeinstancetypes
[DescribeRegions]: https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeregions
[DescribeSpotPriceHistory]: https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describespotpricehistory
[DescribeZones]: https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describezones
