# F01–F21 修复与验收索引

## 如何判断权限是否够用

先按需要选择[三语文档中的权限脚本](../README.MD#快捷复制)，再核对[89 个接口、RAM Action 和限域范围](ram-actions.md)。网页生成器和三份文档的十套脚本由同一清单校验。仅监控、B、A 分别包含 13、20、70 个不同的 Action。A 没有默认加入轻量、云助手、开通 CDT、DNS 或密钥体检。确实需要某项功能时使用相应模块。

遇到拒绝，请先看云端返回的 `AccessDeniedDetail.AuthAction`。云监控查询和余额查询分别使用 `cms:QueryMetricList`、`bss:DescribeAcccount`。[云监控授权表](https://help.aliyun.com/zh/cms/cloudmonitor-1-0/developer-reference/api-cms-2019-01-01-describemetriclist)与[账户余额授权表](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-queryaccountbalance)列出了对应关系。再确认 RAM 用户实际使用的密钥、已绑定的默认策略版本、资源范围、站点、服务开通情况与显式拒绝。无需为排错授予管理员权限。

## 逐项核对

下表链接到相关官方接口说明或事件表。重试间隔、显示规则、降级处理和操作确认方式是本项目的实现选择。F16、F17 涉及本地交互，关联 API 仅用于说明数据来源。

| 编号 | 处理方式 | 验收重点与边界 | 官方接口 | 相关测试 |
| --- | --- | --- | --- | --- |
| F01 | 本轮完整清单和当月有效样本缺一即暂停该实例自动停机。执行前复核时间、身份、开关、阈值与状态。 | 缺包、拒绝、空清单、请求失败、新低值和演练均不提交停机。新高值可触发。 | [ListInstancesTrafficPackages](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-listinstancestrafficpackages) | [用例](../internal/worker/guard_audit_test.go) |
| F02 | 每次变更先保存基线和唯一标识，回读新增规则 ID。恢复只移除凭据与规则属性均匹配的规则。 | 既有人工规则、修改过的描述或无法证明所有权时停止自动撤销。 | [RevokeSecurityGroupEgress](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-revokesecuritygroupegress) | [用例](../internal/cloud/guard_audit_test.go) |
| F03 | 通知去重和动作记录分开。按主体、日期、币种、动作、实例记录执行结果。 | 演练后仍可真执行。已知失败可重试。超时先查云端，证据不足暂停，避免重复提交。 | [DescribeInstanceBill](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describeinstancebill) | [用例](../internal/worker/guard_audit_test.go) |
| F04 | 校验总数、重复项、分页与地域。缺失一次隐藏，连续两次确认缺失后归档。 | 不接受残页。重新同步原地域时保留人工设定。主动删除账号仍会清理关联数据。 | [ListInstances](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-listinstances) | [用例](../internal/store/swas_snapshot_test.go) |
| F05 | 分别验证主网卡和辅助网卡，确认全覆盖后逐项回读 IPv4 与需要的 IPv6 规则。 | 主网卡 IPv6 前缀、单栈、部分失败、共享及未覆盖网卡分别测试。确认的是规则状态，实际链路还受其他网络策略影响。 | [AuthorizeSecurityGroupEgress](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-authorizesecuritygroupegress) | [用例](../internal/cloud/guard_audit_test.go) |
| F06 | 各页校验成功且下一页令牌正常推进后才累计。 | 重复令牌和环形分页拒绝整批结果。不同账单条目即使同额也保留。 | [DescribeInstanceBill](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describeinstancebill) | [用例](../internal/cloud/guard_audit_test.go) |
| F07 | 变更规格和普通公网带宽互斥。按量改规格要求已停止。 | 带宽区分空值和 0，允许 0–100 Mbps。0 可能中断公网。 | [ModifyInstanceSpec](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-modifyinstancespec) | [用例](../internal/cloud/guard_audit_test.go) |
| F08 | 普通公网一般上限 100，包年包月且固定带宽时 200。独立 EIP 按流量 200、按带宽 500 Mbps。 | 不静默截断。修改 EIP 前复查归属、计费与共享包。地域、账号配额仍由云端决定。 | [ModifyEipAddressAttribute](https://help.aliyun.com/zh/eip/developer-reference/api-vpc-2016-04-28-modifyeipaddressattribute-eips) | [用例](../internal/cloud/guard_audit_test.go) |
| F09 | 手动和定时检查均对齐可用区、规格、币种和报价时间。[仅可用区有货](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeavailableresource)不能确认目标规格可售。 | 排除其他可用区、超过六小时和币种不同的报价。无有效报价时历史报价仅作参考。 | [DescribeSpotPriceHistory](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describespotpricehistory) | [用例](../internal/worker/guard_audit_test.go) |
| F10 | 主服务和跨境服务区分已开通、未开通与未知。 | 只有 RequestId 或布尔字段无效时，禁止推断为未开通。 | [GetCdtServiceStatus 事件](https://help.aliyun.com/zh/actiontrail/product-overview/audit-events-of-cdt) | [用例](../internal/cloud/guard_audit_test.go) |
| F11 | 提交前复读状态，写入待确认记录再下单，提交后复查。单独的开通脚本也包含状态、跨境状态和流量诊断权限。 | 常规缓存 15 分钟，错误或待确认 1 分钟。错误可见，上一月明细不作为当月数据。 | [OpenCdtService 事件](https://help.aliyun.com/zh/actiontrail/product-overview/audit-events-of-cdt) | [用例](../internal/server/guard_audit_test.go) |
| F12 | 关闭低谷计划时默认维持当前带宽。单独确认后才尝试恢复常规带宽。 | 应急限速期间禁止提速。计划与重置日一起保存，定时切换的带宽和状态一起记录。 | [ModifyInstanceNetworkSpec](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-modifyinstancenetworkspec) | [用例](../internal/server/v4_apis_test.go) |
| F13 | 只在北京时间当日已出账金额触发费用动作。回补和查看历史不下发云端操作。 | 实例账单可能延迟约 24 小时，不能承诺当日拦截。需要实时保护请同时配置流量阈值和探针。 | [DescribeInstanceBill](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describeinstancebill) | [用例](../internal/worker/v4_features_test.go) |
| F14 | 按云盘用途、类型和性能等级校验扩容，检查在线与离线条件。 | 超过 2 TiB 提醒分区表风险。云盘容量改变后操作系统内仍可能需要扩分区和文件系统。 | [ResizeDisk](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-resizedisk) | [用例](../internal/cloud/guard_audit_test.go) |
| F15 | 单个与批量体检按使用目标发起检查，展示已通过、被拒、未确认与未抽检。 | 仅监控、监控与启停、B、A 分别抽检 4、6、10、12 项。不会为验证全部权限而创建或删除资源。 | [DescribeMetricList](https://help.aliyun.com/zh/cms/cloudmonitor-1-0/developer-reference/api-cms-2019-01-01-describemetriclist) | [用例](../internal/cloud/guard_audit_test.go) |
| F16 | 同步操作与列表加载使用独立序号。 | 并发刷新、成功和失败返回后检查按钮是否恢复可用。 | [ListInstances](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-listinstances) | [用例](../tests/v4-features.test.cjs) |
| F17 | 编辑中的轻量阈值和开关保留草稿，提交时比对原值。 | 后台刷新和其他会话变更不静默覆盖本地编辑。冲突时核对后重试。 | [ListInstancesTrafficPackages](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-listinstancestrafficpackages) | [用例](../tests/v4-features.test.cjs) |
| F18 | 无法解析创建日期时将密钥年龄标为未知。 | 年龄未知不参与正常或过期结论，请先核对时间字段。 | [ListAccessKeys](https://help.aliyun.com/zh/ram/developer-reference/api-ram-2015-05-01-listaccesskeys) | [用例](../internal/cloud/guard_audit_test.go) |
| F19 | 文档与实际调用统一为手动选择或使用默认地域。 | 未使用自动地域发现，基础轻量策略不需要额外加入 ListRegions。 | [ListInstances](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-listinstances) | [用例](../internal/cloud/ram_policy_test.go) |
| F20 | 按北京时间日期分别记录最近四天的抓取与持久化进度，同一主体不会静默切换凭据。 | 明确失败半小时后重试，成功通常六小时。跨北京时间 08:00 不改变日期槽位，跳过时不刷新成功时间。 | [DescribeInstanceBill](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describeinstancebill) | [用例](../internal/worker/guard_audit_test.go) |
| F21 | 保留 RPC 原始数字的十进制表示。 | 测试 9007199254740993，订单号按字符串传递，避免二次取整。 | [OpenCdtService 事件](https://help.aliyun.com/zh/actiontrail/product-overview/audit-events-of-cdt) | [用例](../internal/cloud/guard_audit_test.go) |

在 F05 中，[按安全组查询网卡](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describenetworkinterfaces)只覆盖辅助网卡。程序通过 [DescribeInstances](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeinstances) 确认主实例，再按实例读取所挂网卡，避免遗漏主网卡 IPv6。查看详情时只展示各地址族上次核验结果。

## Telegram 用户反馈

旧实现每轮更换连接池，短暂 EOF 和 TLS 握手超时都会立刻记为错误。截图不能定位哪一段网络主动断开。新实现区分连接问题、凭据错误、轮询冲突与限流，沿用 [getUpdates](https://core.telegram.org/bots/api#getupdates) 游标语义，遵守 [retry_after](https://core.telegram.org/bots/api#responseparameters)。网络问题从 1 秒开始退避，通常最长 60 秒，另加少量随机等待。服务端要求更久时遵从其要求。

- 在[本地模拟接口](../internal/notify/telegram_poll_test.go)中验证 TLS 握手超时、401、409、429、502 与错误信息脱敏。
- 在[轮询测试](../internal/worker/telegram_poll_test.go)中模拟首次断流、重复更新、连接复用、告警合并、恢复和旧指令隔离。保存消息位置后再分发，若进程中途退出，先核对实际操作结果。
- 仅需推送时，保留 Telegram 通知，关闭「接收 Telegram 控机指令」。重新启用后请使用新按钮。收发方向不同，发送测试不验证长轮询。

## 界面和回归

[流量来源](../image/17-traffic-sources.webp)按数据源给出覆盖池数、最近时间和用量。每个池独立判断。匿名[值守大屏](../image/16-watch-wall.webp)使用保留的事件状态，不能用作完整的操作日志。界面保留十二套主题、减少动态效果和打码开关。[浏览器用例](../tests/browser/privacy.cjs)覆盖手机详情、抽屉手势、键盘退出、时间切换和隐私字段检查。

回归使用临时数据库、模拟服务和虚构账号。不会通过真实释放资源、改价、停机或发送 Telegram 消息来测试权限。正式账号的可用性还取决于实际策略、服务开通与资源状态。

- `go test -mod=readonly -shuffle=on -count=1 ./...` 检查后端行为。
- `go test -mod=readonly -race -shuffle=on -count=1 ./...` 检查并发访问。
- `go vet ./...` 和 `node --test tests/*.cjs` 检查静态问题与前端逻辑。
- `node tests/browser/privacy.cjs` 使用本机 Chromium 和 playwright-core，所有接口均由测试拦截。
- 更新模块后执行 `go generate ./internal/cloud` 重新生成三语文档脚本，再运行 `go test ./internal/cloud -run TestRAMPolicy` 核对调用、策略和文档。

## 发布与镜像

构建使用 Go 1.26.12 或更新版本。依赖清单升级了 `golang.org/x/crypto`、`golang.org/x/net` 及其依赖 `golang.org/x/sys`。可通过 `go mod verify` 与 [govulncheck](https://go.dev/doc/security/vuln/) 检查模块校验值和官方数据库已公开的通告。检查结果以所用平台和数据库更新时间为准。

工作流先运行后端检查和前端单元测试，再发布 Linux AMD64 和 ARM64 镜像。使用提交标签可明确指定版本。升级命令和清空数据卷的命令已在各语言文档中分开，避免误复制。
