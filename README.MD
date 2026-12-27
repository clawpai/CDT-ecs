<div align="center">

# CDT-ECS — 阿里云 ECS · SWAS & CDT 智能流量守卫与多机编排控制台

**4 级官方实时汇率 · 双栈 IPv6 & AAAA DDNS · SWAS 轻量统一管控 · CDT 自检与高费陷阱审计 · 分时带宽 / 日费用护栏 · 交互式 RAM 策略生成器 · 12 套主题工坊**

<p>
  <b>🇨🇳 简体中文</b> &nbsp;|&nbsp;
  <a href="README.en.md">🇺🇸 English</a> &nbsp;|&nbsp;
  <a href="README.ja.md">🇯🇵 日本語</a>
</p>

[![Docker Image](https://img.shields.io/badge/GHCR-ghcr.io%2Fclawpai%2Fcdt--ecs-0ea5e9?style=for-the-badge&logo=docker&logoColor=white)](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)
[![Platform](https://img.shields.io/badge/Arch-linux%2Famd64%20%7C%20linux%2Farm64-10b981?style=for-the-badge&logo=linux&logoColor=white)](https://github.com/clawpai/CDT-ecs/actions)
[![Stack](https://img.shields.io/badge/Go%201.26%20%2B%20SQLite%20%2B%20Vue%203-f59e0b?style=for-the-badge&logo=go&logoColor=white)](#核心功能全景)
[![Themes](https://img.shields.io/badge/Themes-12%20Studio%20Styles-ec4899?style=for-the-badge)](#7-十二套视觉主题统一像素锁定顶栏专属打码肌理与全局小埋图标)
[![Prometheus](https://img.shields.io/badge/Prometheus-%2Fmetrics-e6522c?style=for-the-badge&logo=prometheus&logoColor=white)](#4-费用流量护栏进阶tg-内联控机批量导入脱敏诊断与-prometheus-metricsv4-新增)
[![License](https://img.shields.io/badge/License-MIT-8b5cf6?style=for-the-badge)](LICENSE)

<p>
  <a href="#界面实机预览与十二套主题工坊">实机预览</a> ·
  <a href="#核心新特性深度解析">v4 新特性</a> ·
  <a href="#核心功能全景">功能全景</a> ·
  <a href="#快速部署与升级">快速部署</a> ·
  <a href="#阿里云-ram-子账号权限配置可直接复制">RAM 权限</a> ·
  <a href="#使用与判读要点">使用与判读</a> ·
  <a href="#环境变量参考">环境变量</a> ·
  <a href="#源码署名与第三方开源组件致谢">开源署名</a>
</p>

</div>

---

> ### 项目简介
> **CDT-ECS** 是面向阿里云按量付费 / 抢占式 **ECS**、**轻量应用服务器（SWAS）** 与 **云数据传输（CDT）** 免费 / 阶梯流量场景打造的**单容器、零外部依赖、全栈自托管运维控制台**。
>
> 基于 **Go 1.26（纯静态编译，无 CGO）+ 嵌入式 SQLite + Vue 3 + ECharts** 构建，内存占用低至数十 MB，**支持沿用既有 SQLite 数据卷与老编排配置**。无论是中国内地 **20 GB（CNY，无抹零）** 与非中国内地 / 国际站 **200 GB（USD）** 免费 CDT 流量池防超额熔断，还是 4 级官方实时汇率换算、双栈 IPv6 与 `AAAA`/`BOTH` DDNS 联动、SWAS 轻量流量包自动停机、ECS 变配 / 扩容 / 密钥对 / 跨区镜像、多号国际站小额月费接力控费、4 步无损换 EIP、云端隐形扣费与高费流量陷阱审计，均可在一个清爽美观的多主题面板内闭环完成。

<table>
  <tr>
    <td width="50%" valign="top">
      <h4>💱 4 级官方实时汇率 · 双栈 IPv6 &amp; AAAA DDNS</h4>
      内置 <b>CFETS 中国外汇交易中心 → ECB 欧洲央行 → Frankfurter → ExchangeRate-API</b> 四级兜底实时汇率与全站 <code>USD</code>/<code>CNY</code> 人民币折算；自动发现 ECS 主网卡 <b>IPv6</b>，全面支持四家 DNS 的 <b><code>A</code> / <code>AAAA</code> / <code>BOTH</code></b> 解析与双通道 DoH <code>AAAA</code> 生效核验。
    </td>
    <td width="50%" valign="top">
      <h4>🌐 CDT 开通自检 · SWAS 轻量管控 &amp; 隐形高费审计</h4>
      一键检查/开通 <b>CDT 服务</b>与按地域流量拆解，检出<b>未开 CDT 高价流量</b>与 <b><code>PayByBandwidth</code> 固定带宽陷阱</b>；新增 <b>SWAS 轻量应用服务器</b>统一子视图、月度流量包超限自动停机、电源启停与防火墙规则管理。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🛡️ 三口径护栏 · 自定义重置日 · 日费护栏 &amp; 分时带宽</h4>
      融合 <b>CDT 账本 + CMS 混合窗口 + 15s POSIX 探针 + 6s 双证快确</b>；支持 <b>自定义流量重置日（1–28 日）</b>、<b>日费用突增自动限速（5 Mbps）/ 省钱停机</b>、<b>分时带宽档位</b>（如夜间 10 Mbps 防刷 / 日间 100 Mbps）与复合条件 / 月费预算接力轮换。
    </td>
    <td width="50%" valign="top">
      <h4>⚙️ ECS 全生命周期 · RAM 策略生成器 &amp; 低价库存雷达</h4>
      支持按量 <b>ECS 停机变配</b>、<b>云盘在线/离线扩容</b>、<b>SSH 密钥对</b>（一次性 PEM 绝不落日志）与<b>自定义镜像/跨区复制</b>；内置 <b>交互式 RAM 最小权限 JSON 生成器</b>、180 天 AK 轮换审计与 <b>Spot / 热门规格库存与低价主动雷达订阅</b>。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🤖 TG 内联控机 · 批量导入 · 脱敏诊断 &amp; Prometheus</h4>
      Telegram Bot 新增 <b><code>/status</code> 与 <code>/fx</code> 内联键盘按钮</b>（停机 / 换 EIP 均需限时一次性令牌二次确认）；支持 <b>多账号 CSV / JSON 批量导入</b>、<b>严格白名单脱敏诊断包导出</b>，以及受 Bearer API Key 保护且标签匿名化的 <b>Prometheus <code>/metrics</code></b>。
    </td>
    <td width="50%" valign="top">
      <h4>🎨 统一像素锁定顶栏 · 12 套主题 · Plan A 只读版检</h4>
      <b>默认经典暖系（小埋主题）</b>领衔，含社区 PR #2（<a href="https://github.com/AiLi1337">@AiLi1337</a>）贡献的第 12 套 <b>Shadcn UI</b> 主题；全站 12 套主题 × 6 大标签页 0px 偏移、11 套专属 SVG 打码肌理、16 款小埋头像，以及零特权 <b>Plan A 只读 GHCR 版本检测</b>。
    </td>
  </tr>
</table>

> **开源溯源与致谢（Fork 声明与项目谱系）**
> - **初代开源底座**：溯源自 **[`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)**（NodeSeek 站内首个阿里云 CDT 流量监控与 ECS 自动化控制面板）— 原作者 **青柠**（NodeSeek `@qning` / GitHub [`@wang4386`](https://github.com/wang4386)），以及贡献者 [`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy)。v4 演进中亦参考了其在 CDT 流量守护思路与 IPv6 网卡信息发现方面的启发。
> - **直接 Fork 分支**：本项目 **Fork 自 [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller) 的 `main` 主分支**（基于 `wang4386/CDT-Monitor` 演进）— 作者 [`@Kori1c`](https://github.com/Kori1c) 及贡献者 [`@xixi-zhao`](https://github.com/xixi-zhao)，保留其单二进制 Go + SQLite 架构、三口径校验模型、费用中心精度对齐与一键晶砂打码设计。
> - **多机编排融合**：同时深度融合吸收了 **[`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management) 的 `main` 主分支**核心特性 — 原作者 [`@BeacherZ`](https://github.com/BeacherZ) 及贡献者 [`@PyGuy2`](https://github.com/PyGuy2)（4 步向导无损换 IP 与共享带宽包入组、一日一轮/一月一轮排班与空档停机、单机保活运行窗口、显式多域名 DNS 绑定、纯 POSIX 探针与独立 Bark 推送）。
> - **社区主题贡献**：感谢 [`@AiLi1337`](https://github.com/AiLi1337) 通过社区 PR #2 贡献第 12 套 **Shadcn UI（Neutral Zinc）** 主题设计与中性锌灰视觉规范。
> - [阿里云 OpenAPI](https://next.api.aliyun.com/) 和[官方 SDK](https://github.com/alibabacloud-go) 用于核对接口。89 项 RAM 操作中有 79 项可直接核对授权行、4 项使用 CDT 事件与策略、6 项保留兼容声明。测试使用模拟响应，不涵盖所有账号和地域的实际写入。
> - **整合重构与安全加固**：[`@clawpai`](https://github.com/clawpai)（详见文末[完整源码署名清单](#源码署名与第三方开源组件致谢)）。在此向三位上游项目原作者（**青柠 `@wang4386`**、**`@Kori1c`**、**`@BeacherZ`**）及所有社区贡献者致以诚挚感谢，本项目继续遵循 [MIT License](LICENSE) 开源共享。

---

### 总览、值守与故障排查

![匿名值守大屏，使用演示数据](image/16-watch-wall.webp)

[展开流量来源和保护线的总览示例](image/17-traffic-sources.webp)

- 在总览点击保护状态，展开每个来源的读数、覆盖池数与最近时间。每台取有效 CMS 和探针的较大值，再按池求和，与整池 CDT 取大。剩余额度按配额算，保护余量按保护线算。200 GB 额度、95% 保护线、已用 146 GB 时，剩余额度 54 GB，距保护线 44 GB。
- 选择「对比流量池」查看各池读数。进入「值守大屏」后只显示匿名编号。多池时仪表展示距保护线最近或超线最多的有效池，折线是所选范围的实例历史。切换 24 小时、7 天或 30 天查看同一时间段内的换班、限速与流量停机请求。标记来自留存的最近状态，最多 24 条事件和 5 个图上标记，不是完整审计日志。
- 值守大屏仍需管理员登录。按 Esc 或退出按钮返回，手机可下拉实例详情顶部的把手关闭。浏览器减少动态效果、面板动效开关和隐私打码继续生效。截图和样本均为演示数据。
- 在「账号与费用」查看费用日期和诊断结果。查询受限时先检查授权、站点、资源状态与数据时效。已提交的开通请求需重新读到有效状态才可视为开通。诊断按凭据分开缓存，常规有效期 15 分钟，出错或待确认时 1 分钟，手动刷新跳过缓存。跨月不展示上一周期明细。
- 安全组熔断先核验实例和辅助网卡的独占性，再[按实例查询全部网卡](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describenetworkinterfaces)。缺少主网卡信息、存在未覆盖的网卡或清单不完整时不下发。详情按 IPv4 和检测到的 IPv6 分别显示规则核验结果。仅撤销本次新增且规则 ID、描述和内容均能验证的规则。旧版本缺少回执、发现外部规则、双栈部分失败或内容已变化时，请在云端核对后再恢复。不要把“待复核”理解成已经断网。
- 轻量实例仅在本轮清单和本月有效流量包均可核实时触发停机。缺少样本时保留历史并标记，保护可能延迟。完整清单连续两次缺失才归档，第一次缺失先隐藏。重新同步原地域后可以恢复原有设置。监控端可用 `ecs_controller_swas_sample_current` 判断最近一次采集是否有效。

#### Telegram 只收通知与轮询排查

- 只需要推送时，在「消息通知 → Telegram 机器人」保留通知总开关，关闭「接收 Telegram 控机指令」并保存。旧配置默认保留控机。重新开启后，请等一秒再发 `/status` 获取新按钮。停用期间积压的指令和旧键盘会被跳过。群聊须填写允许操作的用户 ID。
- 轮询复用连接，每次向 [getUpdates](https://core.telegram.org/bots/api#getupdates) 请求等待 15 秒。偶发 EOF 或 TLS 握手超时按原消息位置退避重连，连续 3 次才告警，持续故障每 5 分钟最多提醒一次，恢复后记录一次。分发指令前先保存消息进度，已记录的控机操作不会因重连自动重放。若执行中进程中断，请先核对云端状态。
- 持续超时请检查部署主机的出口、代理证书和反代读取超时。发送测试成功只能证明推送可用。401/403/404 请核对 Token 与反代路径，409 请排查同一机器人重复轮询或已有 Webhook，429 按 [retry_after](https://core.telegram.org/bots/api#responseparameters) 等待。分享日志前隐藏 Token 和代理凭据。

## 界面实机预览与十二套主题工坊

> **隐私安全声明**：以下全部实机截图均基于 **RFC 5737 / RFC 2606 标准演示地址**（`203.0.113.x`、`198.51.100.x`、`example.com`）本地渲染并剔除全部图像元数据，不含任何真实云账号或服务器隐私信息。

### 1. 默认首推主题（小埋 · 经典暖系）与主题工坊总览

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/01-dashboard-dark.png" alt="默认主题：小埋经典暖系暗夜指挥台" />
      <br /><sub><b>默认主题 #1：经典暖系（小埋 · 暗夜指挥台）</b> · 多流量池护栏、24h/30d 趋势与跨币种汇总</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/02-dashboard-masked-light.png" alt="默认主题：小埋经典暖系亮色与一键晶砂打码" />
      <br /><sub><b>默认主题 #1：经典暖系（小埋 · 暖昼亮色 + 一键打码）</b> · 晶砂遮罩自动隐藏全部 IP、密钥与备注</sub>
    </td>
  </tr>
</table>

<p align="center">
  <img src="image/08-theme-studio-gallery.webp" alt="十二套独立主题视觉工坊总览" width="96%" />
  <br /><sub>从顶部菜单切换 12 套主题，设置页可浏览各套主图。</sub>
</p>

### 2. 新增三大主题与核心功能实机展示

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/09-theme-botanical-light.webp" alt="竹影白鹤" />
      <br /><sub><b>竹影白鹤</b> · 工笔白鹤、竹影与朱日</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/10-theme-oceanic-dark.webp" alt="鲸落深蓝" />
      <br /><sub><b>鲸落深蓝</b> · 深海里并肩洄游的座头鲸</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/11-theme-sakura-light.webp" alt="春日富士" />
      <br /><sub><b>春日富士</b> · 木版画中的富士、鸟居与落樱</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/12-budget-relay-rotation.webp" alt="多号月费预算接力与业务探活" />
      <br /><sub><b>多号月费预算接力（0.50 USD 红线）</b> · 全组去重账单与流量池覆盖天数预测、官方抹零预览与业务探活</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/13-rotation-wizard.webp" alt="4 步一键配置多机轮换与预算接力向导" />
      <br /><sub><b>4 步一键轮换向导（5 大场景模板）</b> · 国际站 0.5 USD 控费接力 / 复合条件轮换(或/并) / 流量均衡 / 定时排班 / 主备高可用，零侵入保护老配置</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/14-orphan-resource-audit.webp" alt="云端隐形扣费体检与一键安全清理" />
      <br /><sub><b>云端隐形扣费体检</b> · 一键检出闲置 EIP、未挂载云盘、孤儿快照、普通停机扣费及未开 CDT / 固定带宽高费陷阱</sub>
    </td>
  </tr>
</table>

<details>
<summary><b>点击展开查看：更多经典运维模块实机预览（实例卡片 / 4 步换 EIP / 联合换班 / 显式多域名 DNS / 独立 Bark 推送）</b></summary>
<br />
<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/03-instances-cards.png" alt="实例卡片视图与归属状态" />
      <br /><sub><b>实例卡片视图</b> · 归属标签、关联域名、节省停机告警、旧 IP 一键回退与拖拽排序</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/04-eip-wizard.png" alt="4 步向导式无损更换 EIP" />
      <br /><sub><b>4 步无损换 EIP 向导</b> · 12 项云端属性核对、共享带宽包自动入包与旧 IP 保留回退</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/05-rotation-keepalive.png" alt="联合换班时刻表与流量整点均衡" />
      <br /><sub><b>联合换班 &amp; 整点流量均衡</b> · 24h 时刻表、1–31 日排班、只停不拉与单机保活</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/06-dns-bindings.png" alt="显式多域名 DNS 绑定管理" />
      <br /><sub><b>显式多域名 DNS 绑定</b> · 支持 A / AAAA / BOTH 双栈绑定与 DoH 生效核验，停机 / 换 IP 期间绝不写空</sub>
    </td>
  </tr>
</table>
<p align="center">
  <img src="image/07-bark-notifications.png" alt="通知分发矩阵与 Bark 独立通道" width="92%" />
  <br /><sub><b>四通道事件分发矩阵与独立 Bark 推送</b> · 邮件 / Telegram / Webhook / Bark 独立编排，支持夜间免打扰与高危告警实时穿透</sub>
</p>
</details>

---

## 核心新特性深度解析

### 1. 4 级官方实时汇率引擎与双栈 IPv6 / `AAAA` & `BOTH` DDNS 同步（v4 新增）
- **4 级官方实时汇率兜底引擎**：按优先级依次拉取 **① CFETS（中国外汇交易中心 `ccpr.json`） → ② ECB（欧洲央行 `eurofxref-daily.xml`） → ③ Frankfurter (ECB) → ④ ExchangeRate-API**，内置有限区间合法性校验（`1 < rate < 20`）与安全 HTTP 超时控制；支持未改动历史库无感升级自动刷新、手动锁定汇率覆盖及面板/Telegram **一键刷新实时汇率**。
- **全站货币代码与实时人民币/美元双向折算**：在总览、余额、账单明细、预算接力、实时询价与雷达告警全链路显式标注货币代码（`USD` / `CNY`）并同步呈现折合人民币 / 美元参考值，同时展示汇率来源与生效日期，跨站多号核算一目了然。
- **双栈 IPv6 自动发现与隐私打码**：在同步 ECS 实例时自动携带官方参数 `AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP` 读取主网卡 `Ipv6Sets`，在列表与详情抽屉内清晰展示并自动接入全站**隐私打码遮罩**（打码开启时同样拦截一键复制）。
- **四家 DNS 全面支持 `A` / `AAAA` / `BOTH` 与 DoH `AAAA` 核验**：**Cloudflare、阿里云 DNS（AliDNS）、腾讯云 DNSPod、华为云 DNS** 均已支持 `A`（仅 IPv4）、`AAAA`（仅 IPv6）及 `BOTH`（自动分离公网 IPv4 / IPv6 双栈同步，绝不误删 `TXT`/`CNAME` 等其他记录）；内置 **AliDNS + Cloudflare 双通道 DoH 核验**同步升级支持 `A` 与 `AAAA` 解析生效校验。

### 2. CDT 服务自检、按地域流量拆解、高费陷阱审计与 SWAS 轻量管控（v4 新增）
- CDT 开通状态有已开通、未开通、待复核三类。状态和流量明细分别保留采集时间，跨境状态未知时单独标记。
- **按地域 / 产品 CDT 流量明细拆解**：解析 `ListCdtInternetTraffic` 返回的 `TrafficDetails` 与 `ProductTrafficDetails`，按地域从高到低直观展示各地域（区分中国内地与非中国内地）GiB 消耗构成，快速定位突发跑流地域。
- **已确认未开 CDT & `PayByBandwidth` 高费流量陷阱审计**：在「云端隐形扣费体检」与 Telegram `/orphans` 中自动叠加只读高费陷阱检测——精准预警 **「账号未开 CDT 却有按流量付费（`PayByTraffic`）公网运行实例」**（按普通按量高价计费且无 200 GB / 20 GB 免费额度）以及 **「固定带宽 `PayByBandwidth`（`≥ 5 Mbps`）运行实例」**（不享 CDT 免费池且按小时产生高额带宽费）。
- SWAS 使用 `ListInstances` 同步选定地域或各账号默认地域，未自动遍历所有地域。通过 `ListInstancesTrafficPackages` 读取月流量包。已纳管地域约每 10 分钟巡检，支持启停、重启、防火墙和阈值保护。

### 3. ECS 生命周期 OpenAPI 扩展、交互式 RAM 策略生成器与低价库存雷达（v4 新增）
- **ECS 全生命周期高频 OpenAPI 扩展**：
  - [ModifyInstanceSpec](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-modifyinstancespec) 每次只改一项。按量实例改规格须先停止，改普通公网出带宽要求运行中或已停止。带宽范围 0–100 Mbps，明确填 0 可能中断网络。
  - [ResizeDisk](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-resizedisk) 按用途、盘型和性能层校验。普通系统盘上限 500 GiB，其他常见系统盘 2048 GiB，部分 ESSD 数据盘可达 65536 GiB。超过 2 TiB 先确认分区兼容性。离线扩容后须重启，分区和文件系统需另行扩展。
  - **SSH 密钥对全流程管理**：支持 `DescribeKeyPairs` 列表、`CreateKeyPair` 创建（仅一次性下发 PEM 私钥供下载，**严禁落盘日志**）、`ImportKeyPair` 导入公钥与 `AttachKeyPair` / `DetachKeyPair` 批量绑定解绑。
  - **自定义镜像与跨地域复制**：支持 `DescribeImages` 查看自有镜像、`CreateImage` 创建自定义镜像、`CopyImage` 跨地域镜像复制与 `DeleteImage` 清理。
- **交互式 RAM 最小权限 JSON 生成器 & 180 天 AK 安全审计**：
  - 按功能组合权限，生成器、预算向导和本文脚本共享同一份清单。填写 UID 或地域后，会标出仍需对所有资源授权的操作。
  - 集成 `ram:ListAccessKeys`（`Ram 2015-05-01`）**AccessKey 账龄安全审计**，自动计算密钥创建天数并对 **超过 180 天未轮换** 的老旧 AK 给出安全预警。
- 库存雷达约每 5 分钟检查启用的规则。库存与价格同时设定时，要求同一可用区、同一规格及相符币种。取最近 6 小时内各区最新报价，过期或缺失报价不触发低价提醒。仅价格模式不代表有货。 [阿里云库存接口](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeavailableresource)只返回可用区整体可售时，面板显示“库存待确认”。只有明确匹配目标规格的可售记录才触发到货提醒。

### 4. 费用/流量护栏进阶、TG 内联控机、批量导入、脱敏诊断与 Prometheus `/metrics`（v4 新增）
- **三项费用与流量护栏进阶**：
  - **自定义流量账期重置日（`1–28` 日，UTC+8）**：支持按自然月 `1` 日（`YYYY-MM`）或按自定义账单日 `2–28` 日（`YYYY-MM-DD`，兼容二月）自动切分统计周期。
  - [实例账单](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describeinstancebill) 可能延迟约 24 小时。只对北京时间当日已出账数据执行配置的限速或停机，回补和查看缓存明细不执行控制。按主体、日期、币种、动作和实例去重，模拟不消耗机会。明确失败后重试，结果不明先复核，未确认时不重复写。
  - 手动与分时调速共用校验。普通公网一般上限 100 Mbps，包年包月且按固定带宽时为 200。独立 EIP 按流量上限 200，按固定带宽上限 500。共享包另行管理。低谷中关闭计划默认保持当前带宽，可另选恢复常规值。应急限速时禁止计划提速。
- **Telegram 内联键盘交互控机**：`/status` 与 `/fx` 均带可点击内联刷新与快捷操作按钮，**省钱停机**与**无损换 EIP**（保留旧 IP 以便回退或释放）全部强制经过**限时一次性令牌二次确认**（绑定操作人 `userID` 与 `chatID`）并遵守 Dry-Run 安全拦截。
- **多账号 CSV / JSON 批量导入**：支持通过 CSV 文本或 JSON 数组（`items`）一键批量导入多个阿里云账号组，逐行校验 AK/SK、地域合法性、站点类型（`international` / `china`）、流量配额与阈值，支持可选覆盖更新并拦截占位符假密钥。
- **严格脱敏诊断包导出**：一键下载 `ecs-controller-diagnostics.json`（`ecs-controller-diagnostics/v1`），仅导出**严格白名单聚合元数据**（版本/部署模式、Go 运行时、资源计数、流量池汇总、汇率元信息、引擎参数、日志级别/分类分布与脱敏错误码），**零 AccessKey、零 Secret、零 IP、零域名、零实例 ID、零邮箱与令牌**，可放心用于社区排障反馈。
- **Prometheus `/metrics` 监控端点**：`GET /metrics` 输出标准 Prometheus 文本格式，**必须通过管理员会话或 Bearer API Key（`widget` / `read` / `control` 权限）认证**（连续鉴权失败自动限流 `429`），所有指标标签严格匿名化（仅含 `version`, `status`, `pool_index`、`overseas`、`index`，不泄露真实备注/IP/实例 ID），暴露实例状态计数、实时 USD/CNY 汇率、流量池用量/配额、SWAS 流量包用量/配额及库存雷达规则数，开箱接入 Grafana。

### 5. 复合条件轮换（`composite` · 或 OR / 并 AND）、月费预算接力与 4 步向导
针对阿里云国际站小额月费控费（社区常参考的 `< $0.50 USD` 账单截尾参考线）及多账号按流量/时长/预算灵活轮值的需求，提供 `composite` 与 `budget` 编排模式及 4 步可视化向导（内置 5 大场景模板）：
- **老配置 100% 零侵入**：向导永远只创建全新独立编排组，绝不改动或覆盖您已经配置好的旧轮换组、单机保活与 DNS 绑定；已加入活跃编排组的实例自动加锁防止冲突。
- **复合条件轮换（`composite` · 或 OR / 并 AND）**：支持按 **「本月流量红线 N GB」**、**「本轮连续值班时长（天/小时无缝换算，上限 31 天 / 744 小时）」** 与 **「单号月费红线」** 自由勾选组合，可选 **「满足任一即省钱停机轮换（或 · OR）」** 或 **「全部勾选同时满足才轮换（并 · AND）」**；全员触及月度硬红线时支持全组省钱停机保护或保留余量最充裕节点继续服役。
- **双控费策略（`budget`）**：
  - **接力控费（`relay`，推荐）**：推荐单号红线设为 `0.40–0.45 USD`（预留 1–3 小时 BSS 出账延迟缓冲），当前值班账号接近红线时自动拉起下一台健康备用节点、完成 DNS 平滑切换并将下班实例按 `StopCharging` 省钱停机。
  - **费用均摊（`equalize`）**：按整点间隔比较各账号当月有效账单，超过最小差值自动切至消费最低的账号，让多号开销保持均衡。
- **高精度账单融合与防误判**：同阿里云主账号自动去重；支持开启**保守模式（含在途未出账估算）**；账单总览以四位小数精准呈现折前金额、优惠、官方截尾抹零（`RoundDownDiscount`）与产品构成；全员达到红线时可自选「全员停机严格锁预算」或「保留消费最低一台保业务」，次月 1 日（北京时间）自动重置。

### 6. 云端隐形扣费体检、周期性业务探活与双站高频运维矩阵
全面覆盖阿里云中国站（CNY，中国内地 20 GB 免费 CDT 池且无 `$0.50` 抹零）与国际站（USD，非中国内地 200 GB 免费 CDT 池）日常高频实操与风控：
- **云端隐形扣费体检与一键安全清理**：自动识别 **闲置未绑定 EIP**、**未挂载独立云盘（`Available`）**、**非镜像超期孤儿快照**、**`KeepCharging` 普通停机扣费实例** 及 **未开 CDT / `PayByBandwidth` 高费流量陷阱**，按币种估算潜在月损；清理前强制校验地域归属、删除保护、换 EIP 保留回退锁与二次确认。
- **周期性业务探活（TCP / HTTP / HTTPS）与自动故障转移**：每个多机编排组可配置自定义端口/路径探活（内置公网 IPv4 SSRF 安全防护，拒绝私网/回环/元数据地址），连续失败自动告警并无缝切至健康备机，同步刷新全部关联域名解析。
- **15 秒纯 POSIX 本地探针 + 6 秒双证快确 & 临近阈值自动限速缓冲**：本地探针每 **15 秒高频上报**，单次超限即启动 **6 秒间隔双证快确（`fast_confirm`）** 压缩突发窗口；提供默认关闭（Opt-In）的**临近阈值自动限速缓冲**（默认 `85% → 50 Mbps`，自动跳过共享带宽包与固定带宽实例，次月 1 日 UTC+8 自动恢复或一键手动恢复）。
- **Plan A 只读 GHCR 容器版本检测 & 部署感知无损升级引导**：严守**单容器零特权**底线（**不挂载 `docker.sock`、无在线自更新器**）；只读检测 GHCR OCI Registry v2 摘要并在「设置 / 关于」亮红点直达 [GHCR 容器镜像页](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)，自动识别 7 种部署方式与数据卷持久化状态并生成无损升级命令（离线主机可设 `ECS_DISABLE_RELEASE_CHECK=1` 关闭）。
- **实例本地标注、批量调带宽、安全组 JIT、卡券到期看板与云助手白名单**：支持免云端写权限的**本地别名 / 8 色色标 / 多标签 / 300 字运维便签 / 按账号一键分组 / 批量调带宽（`modify_bandwidth`）/ 一键复制 `ssh root@IP`**；涵盖安全组本机放行、`1h/3h/24h` JIT 临时规则、家庭 DDNS 白名单、代金券/资源包/包年包月到期看板、`DescribeInstanceHistoryEvents` 运维预警、建机前 `DescribePrice` 实时询价与多可用区抢占低价重建、轻量主机 `/proc` 遥测，以及**默认关闭**的 3 模板只读/探针云助手白名单。

### 7. 十二套主题与独立插画

在顶栏或「设置 → 外观与备份」切换主题。每套主题有独立主图，经典暖系分日夜两幅。登录页和仪表盘加载当前主题的 1983 × 793 主图，主题工坊按需加载 720 × 288 预览图。原有主题偏好、16 款头像、自定义 Logo 与打码纹理继续可用。

| 主题 | ID | 主图 |
| --- | --- | --- |
| **经典暖系** | `classic` | 晨光里的热可可与月夜游戏时光 |
| **日照构成** | `minimal` | 朱砂球、蓝拱门与几何日影 |
| **轨道通信** | `tech` | 卫星掠过地球，海岸亮起信标 |
| **晴空邮局** | `flat` | 柠黄邮机穿过夏日积云 |
| **云端玻璃** | `apple` | 磨砂水晶云与虹彩折光 |
| **极光山居** | `aurora` | 极光下的暖灯木屋与雪山倒影 |
| **夜驰霓城** | `cyber` | 霓虹都市、雨夜与跑车尾灯 |
| **金池锦鲤** | `inkgold` | 黑漆金箔、双锦鲤与金色涟漪 |
| **竹影白鹤** | `botanical` | 工笔白鹤、竹影与朱日 |
| **鲸落深蓝** | `oceanic` | 深海里并肩洄游的座头鲸 |
| **春日富士** | `sakura` | 木版画中的富士、鸟居与落樱 |
| **Shadcn UI** | `shadcn` | 石墨机架、翡翠晶体与电路 |

---

## 核心功能全景

| 模块分类 | 核心能力说明 |
| :--- | :--- |
| **4 级实时汇率 & 全站多币种换算** | **CFETS 中国外汇交易中心 → ECB 欧洲央行 → Frankfurter → ExchangeRate-API** 四级自动兜底，全站统一标注 `USD`/`CNY` 货币代码与实时人民币/美元折算，支持一键刷新与手动锁定汇率。 |
| **三口径流量监测 & 自定义账期重置** | 融合 **CDT 账号官方账单口径** + **CMS 实例混合窗口（3600s + 60s）** + **15 秒纯 POSIX 本地探针 + 超限 6 秒双证快确**（`#!/bin/sh` 零 Bash 依赖）；自动分池保护中国内地 20 GB / 非中国内地 200 GB 免费 CDT 配额，支持 **自定义流量重置日（1–28 日，UTC+8）**、共享带宽包 `max(rx, tx)` 口径切换与初始偏移校准。 |
| **CDT 自检、地域拆解 & 高费陷阱审计** | 支持 `GetCdtServiceStatus` / `OpenCdtService` 开通自检与一键开通、`ListCdtInternetTraffic` 按地域与产品 GiB 拆解；在隐形扣费体检与 TG `/orphans` 中自动检出**未开 CDT 按量公网高费实例**与 **`PayByBandwidth`（≥ 5 Mbps）固定带宽陷阱**。 |
| **SWAS** | 按指定或默认地域同步，按本轮有效流量包判断自动停机，支持电源与防火墙操作。 |
| **多级熔断、日费护栏 & 分时带宽** | 支持 **停机并通知**、**不断电软熔断（解绑 EIP / 独占安全组拦截出站）**、**仅告警**、**临近阈值自动限速缓冲**（默认关闭，85% → 50 Mbps）、**日费用突增自动限速（5 Mbps）/ `StopCharging` 护栏**，以及 **分时带宽档位**（夜间低谷限速 / 日间自动恢复，不覆盖应急限速）。 |
| **双栈 IPv6 & 显式多域名 DNS / DoH** | ECS 主网卡自动发现 **IPv6**（`AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP`，隐私打码保护）；**Cloudflare / 阿里云 DNS / 腾讯云 DNSPod / 华为云 DNS** 全面支持 **`A` / `AAAA` / `BOTH`** 同步与 **AliDNS + Cloudflare 双通道 DoH（`A`/`AAAA`）核验**；停机或换 IP 期间绝不写空。 |
| **ECS 全生命周期 OpenAPI 运维箱** | 涵盖 **按量变配（`ModifyInstanceSpec`）**、**云盘在线/离线扩容（`ResizeDisk`）**、**SSH 密钥对（`CreateKeyPair` 一次性 PEM / `ImportKeyPair` / `AttachKeyPair`）**、**自定义镜像与跨区复制（`CreateImage` / `CopyImage`）**，以及改名、POST 重置密码、释放保护、自动释放、临时快照回滚、按架构重装与默认关闭的 3 模板云助手白名单。 |
| **RAM 策略与 AK 审计** | 按功能组合权限，预览限域范围，使用 `ram:ListAccessKeys` 检查满 180 天的密钥。 |
| **库存和低价** | 库存与价格可独立或联合检测，联合条件匹配同一可用区。 |
| **4 步向导无损更换 EIP** | 读取云端 **12 项配置**（含 `CommonBandwidthPackage`）生成签名核对单；严格校验实例归属，新 EIP 绑定后自动入包并同步关联 DNS；支持保留旧 IP 一键无损回退或释放。 |
| **联合换班、复合轮换 & 月费预算接力** | 覆盖 **Shift 排班**（日/月排班、空档停机、卡死顺延）、**Balance 整点流量均衡**、**Composite 复合条件（或 OR / 并 AND）**、**Budget 月费接力 / 均摊**（识别 `RoundDownDiscount`、4 步向导零侵入保护老配置）与 **单机跨午夜保活运行窗口**。 |
| **周期探活 & 隐形扣费安全清理** | **TCP/HTTP/HTTPS 业务探活**（SSRF 防护、延迟监控、自动故障转移）；**隐形扣费体检**扫描闲置 EIP、未挂载云盘、孤儿快照、`KeepCharging` 停机与高费流量陷阱，清理前严检保护锁。 |
| **批量导入、脱敏诊断 & Prometheus** | 支持 **多账号 CSV / JSON 批量导入**、**严格白名单脱敏诊断包（`ecs-controller-diagnostics.json`）导出**，以及受会话或 Bearer API Key（`widget`/`read`/`control`）保护、标签匿名化的 **Prometheus `/metrics`** 端点。 |
| **免打扰通知、TG 内联控机 & 加密备份** | 支持 **SMTP**、**Telegram 双向控机 Bot**（`/status` & `/fx` 内联键盘、限时一次性令牌二次确认停机/换 EIP、`/rotations`、`/billing`、`/orphans`、`/probe`）、**独立 Bark**、**Webhook**、**告警风暴合并**与夜间免打扰；支持 **Passkey**、分级 API Key 与 **Argon2id + SecretBox 加密备份（恢复前预检 + SHA-256 校验）**。 |

---

## 快速部署与升级

[官方镜像](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)支持 Linux AMD64 和 ARM64。主分支通过测试并完成构建后，发布 `ghcr.io/clawpai/cdt-ecs:latest` 和 `sha-<提交号前八位>` 两种标签。若要固定版本，在 Compose 同目录的 `.env` 中设置 `ECS_IMAGE=ghcr.io/clawpai/cdt-ecs:sha-<提交号前八位>`，把尖括号及其内容换成实际提交号前八位。请在[构建记录](https://github.com/clawpai/CDT-ecs/actions)确认目标版本已发布。源码构建要求 Go 1.26.12 或更高版本。

请在受信任的网络上初始化。公网访问请使用 HTTPS 反代，限制 43211 的来源，并启用 `ECS_COOKIE_SECURE=1`。首次日志含初始化口令，请勿公开。

### 方式一：Docker Compose 一键部署（推荐，单容器单数据卷）

在服务器上新建目录并创建 `docker-compose.yml`：

```bash
mkdir -p ~/cdt-ecs && cd ~/cdt-ecs
cat > docker-compose.yml <<'EOF'
services:
  ecs-controller:
    image: ${ECS_IMAGE:-ghcr.io/clawpai/cdt-ecs:latest}
    container_name: ecs-controller
    restart: unless-stopped
    ports:
      - "43211:8080"
    volumes:
      - controller_data:/var/lib/ecs-controller
    environment:
      TZ: Asia/Shanghai
      ECS_IMAGE: ${ECS_IMAGE:-ghcr.io/clawpai/cdt-ecs:latest}
      ECS_DATA_DIR: /var/lib/ecs-controller
      ECS_HTTP_ADDR: :8080
      ECS_COOKIE_SECURE: "${ECS_COOKIE_SECURE:-0}"          # 若通过 HTTPS 反向代理访问可改为 "1"
      ECS_MONITOR_INTERVAL: "60"      # 后台巡检周期（秒）
      ECS_DEPLOY_MODE: docker-compose # 升级引导部署方式标识（留空则自动探测）
      ECS_DISABLE_RELEASE_CHECK: "0"  # 设为 "1" 可关闭只读 GHCR 版本检测
    security_opt:
      - no-new-privileges=true

volumes:
  controller_data:
EOF

docker compose up -d
```

启动后查看首次初始化口令（`ECS_SETUP_TOKEN`），打开浏览器访问 `http://服务器IP:43211` 完成管理员密码设置：

```bash
docker logs ecs-controller
```

### 方式二：克隆仓库安装或本地源码构建

```bash
git clone https://github.com/clawpai/CDT-ecs.git
cd CDT-ecs

# 可选：复制环境变量模板自定义端口 / 镜像 / 反代参数
cp -n .env.example .env

# 直接拉取 GHCR 预构建多架构镜像启动
./deploy.sh

# 或在本地直接从 Go 源码编译构建镜像启动
# ./deploy.sh --build
```

### 保留数据升级

在原 Compose 项目目录执行，保留原项目名、配置文件、数据卷和环境变量。替换容器时服务会短暂中断。

```bash
docker compose pull ecs-controller
docker compose up -d --no-deps ecs-controller
docker compose ps ecs-controller
```

### 检查运行状态

首次巡检完成前，`/readyz` 可能暂时返回 503。若持续失败，请检查面板里的巡检记录。

```bash
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
```

要采集 Prometheus 指标，请另外使用 `widget` 或 `read` 作用域的面板密钥。

```bash
curl -fsS -H "Authorization: Bearer <API_KEY>" http://127.0.0.1:43211/metrics
```

### 在宿主机重置管理员密码

```bash
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password
```

<details>
<summary><b>仅在明确要丢弃全部本地数据时使用</b></summary>

以下操作会删除当前项目的命名卷，包括账号配置、密钥和历史记录。升级时不要执行。若旧版挂载目录仍含 `data.sqlite`，下次启动可能重新迁移旧数据。

```bash
docker compose down -v
```

</details>

---

## 阿里云 RAM 子账号权限配置（可直接复制）

先为程序创建专用 [RAM 用户](https://ram.console.aliyun.com/)，使用 AccessKey 访问。在 **权限管理 → 权限策略 → 创建权限策略 → 脚本编辑** 粘贴下面一份完整的 JSON，保存并授权给面板实际使用的 RAM 用户。更新已有策略时，确认新版本已设为默认版本，且旧的过宽策略已按需要移除。请勿使用主账号密钥。

**旧策略仍报权限不足时**，请重新复制对应方案，重点检查云监控和费用中心。阿里云的 RPC 名称与授权 Action 可能不同。余额权限中的 `Acccount` 有三个连续的 c，和官方表一致。中国站和国际站均使用下表。

| OpenAPI | RAM Action |
| --- | --- |
| `DescribeMetricList` / `DescribeMetricLast` | `cms:QueryMetricList` / `cms:QueryMetricLast` |
| `QueryAccountBalance` / `QueryBillOverview` | `bss:DescribeAcccount` / `bss:DescribeBillList` |
| `DescribeInstanceBill` / `DescribeSplitItemBill` | `bssapi:DescribeInstanceBill` / `bssapi:DescribeSplitItemBill` |
| `QueryCashCoupons` / `QueryResourcePackageInstances` | `bss:DescribeCoupons` / `bss:DescribeInstances` |

### 快捷复制

默认建议只监控，已有机器需要自动开关机和账单时用 B。需要购买、释放或重装资源时再考虑 A。面板 **账号与费用 → RAM 权限生成器** 的预设与下方同名脚本一致。以下每份脚本独立使用，`Resource: "*"` 允许该操作访问全部资源。要组合模块或限制资源，请用生成器，勿直接拼接多个 JSON。

![RAM 权限生成器与方案 B](image/15-ram-policy.webp)

<details>
<summary><b>方案 A · ECS 运维，含下单、改密、释放和清理。SWAS、DNS、AK 审计、开通 CDT、云助手单独授权</b></summary>

<!-- ram:A -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeRegions",
        "ecs:DescribeInstances",
        "ecs:DescribeDisks",
        "ecs:DescribeSnapshots",
        "ecs:DescribeInstanceHistoryEvents",
        "vpc:DescribeEipAddresses",
        "vpc:DescribeCommonBandwidthPackages",
        "cms:QueryMetricList",
        "cms:QueryMetricLast",
        "cdt:ListCdtInternetTraffic",
        "cdt:GetCdtServiceStatus",
        "cdt:GetCdtCbServiceStatus",
        "sts:GetCallerIdentity",
        "ecs:StartInstance",
        "ecs:StopInstance",
        "ecs:RebootInstance",
        "bss:DescribeAcccount",
        "bss:DescribeBillList",
        "bssapi:DescribeInstanceBill",
        "bssapi:DescribeSplitItemBill",
        "bss:DescribeCoupons",
        "bss:DescribeInstances",
        "ecs:DescribeZones",
        "ecs:DescribeInstanceTypes",
        "ecs:DescribeAvailableResource",
        "ecs:DescribePrice",
        "ecs:DescribeSpotPriceHistory",
        "ecs:ModifyInstanceNetworkSpec",
        "vpc:ModifyEipAddressAttribute",
        "ecs:DescribeInstanceVncUrl",
        "vpc:AllocateEipAddress",
        "vpc:AssociateEipAddress",
        "vpc:UnassociateEipAddress",
        "vpc:ReleaseEipAddress",
        "vpc:AddCommonBandwidthPackageIp",
        "vpc:RemoveCommonBandwidthPackageIp",
        "ecs:DescribeSecurityGroupAttribute",
        "ecs:DescribeNetworkInterfaces",
        "ecs:AuthorizeSecurityGroup",
        "ecs:AuthorizeSecurityGroupEgress",
        "ecs:RevokeSecurityGroup",
        "ecs:RevokeSecurityGroupEgress",
        "ecs:DescribeImages",
        "ecs:RunInstances",
        "ecs:DeleteInstance",
        "vpc:DescribeVpcs",
        "vpc:DescribeVSwitches",
        "vpc:CreateVpc",
        "vpc:CreateVSwitch",
        "vpc:DeleteVSwitch",
        "vpc:DeleteVpc",
        "ecs:CreateSecurityGroup",
        "ecs:DeleteSecurityGroup",
        "ecs:ModifyInstanceAttribute",
        "ecs:ModifyInstanceSpec",
        "ecs:ModifyInstanceAutoReleaseTime",
        "ecs:ResizeDisk",
        "ecs:CreateSnapshot",
        "ecs:ResetDisk",
        "ecs:ReplaceSystemDisk",
        "ecs:DeleteDisk",
        "ecs:DeleteSnapshot",
        "ecs:DescribeKeyPairs",
        "ecs:CreateKeyPair",
        "ecs:ImportKeyPair",
        "ecs:AttachKeyPair",
        "ecs:DetachKeyPair",
        "ecs:CreateImage",
        "ecs:CopyImage",
        "ecs:DeleteImage"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>方案 B · 存量守护，监控、开关机、重启和账单，不授予创建、删除、带宽和 EIP 写权限</b></summary>

<!-- ram:B -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeRegions",
        "ecs:DescribeInstances",
        "ecs:DescribeDisks",
        "ecs:DescribeSnapshots",
        "ecs:DescribeInstanceHistoryEvents",
        "vpc:DescribeEipAddresses",
        "vpc:DescribeCommonBandwidthPackages",
        "cms:QueryMetricList",
        "cms:QueryMetricLast",
        "cdt:ListCdtInternetTraffic",
        "cdt:GetCdtServiceStatus",
        "cdt:GetCdtCbServiceStatus",
        "sts:GetCallerIdentity",
        "ecs:StartInstance",
        "ecs:StopInstance",
        "ecs:RebootInstance",
        "bss:DescribeAcccount",
        "bss:DescribeBillList",
        "bssapi:DescribeInstanceBill",
        "bssapi:DescribeSplitItemBill"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>仅监控 · 不含账单、VNC 或写操作</b></summary>

<!-- ram:readonly -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeRegions",
        "ecs:DescribeInstances",
        "ecs:DescribeDisks",
        "ecs:DescribeSnapshots",
        "ecs:DescribeInstanceHistoryEvents",
        "vpc:DescribeEipAddresses",
        "vpc:DescribeCommonBandwidthPackages",
        "cms:QueryMetricList",
        "cms:QueryMetricLast",
        "cdt:ListCdtInternetTraffic",
        "cdt:GetCdtServiceStatus",
        "cdt:GetCdtCbServiceStatus",
        "sts:GetCallerIdentity"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>费用中心 · 余额、账单、代金券和资源包</b></summary>

<!-- ram:billing,assets -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "bss:DescribeAcccount",
        "bss:DescribeBillList",
        "bssapi:DescribeInstanceBill",
        "bssapi:DescribeSplitItemBill",
        "bss:DescribeCoupons",
        "bss:DescribeInstances"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>预算向导 · 仅月度概览，执行换班另需启停</b></summary>

<!-- ram:budget -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "bss:DescribeBillList"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>SWAS · 同步、流量包、启停、重启和防火墙</b></summary>

<!-- ram:swas,swas_control,swas_firewall -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "swas-open:ListInstances",
        "swas-open:ListInstancesTrafficPackages",
        "swas-open:StartInstance",
        "swas-open:StopInstance",
        "swas-open:RebootInstance",
        "swas-open:ListFirewallRules",
        "swas-open:CreateFirewallRule",
        "swas-open:CreateFirewallRules",
        "swas-open:DeleteFirewallRule"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>阿里云 DNS · A / AAAA 同步，含重新启用及删除旧记录</b></summary>

<!-- ram:alidns -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "alidns:DescribeDomainRecords",
        "alidns:AddDomainRecord",
        "alidns:UpdateDomainRecord",
        "alidns:SetDomainRecordStatus",
        "alidns:DeleteDomainRecord"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>RAM · 当前或指定用户的密钥元数据</b></summary>

<!-- ram:ram_audit -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ram:ListAccessKeys"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>开通 CDT · 会更改计费服务</b></summary>

已单独复制过旧版开通脚本的用户，请改用下面的完整脚本。包含三项读取和一项开通权限。开通前会再次读取状态，已开通、状态未知或上次提交待确认时会阻止重复提交。

<!-- ram:cdt_open -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "cdt:GetCdtServiceStatus",
        "cdt:GetCdtCbServiceStatus",
        "cdt:ListCdtInternetTraffic",
        "cdt:OpenCdtService"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>云助手 · 高权限，默认关闭。面板的三个命令模板无法限制直接使用密钥的人</b></summary>

<!-- ram:assistant -->
```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeCloudAssistantStatus",
        "ecs:RunCommand",
        "ecs:DescribeInvocationResults"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

### 功能与模块

以 `readonly` 为 ECS 监控基础，按下表追加。修改面板设置、改本地别名、看缓存报表、手动安装探针、通知、备份及导出诊断无需新增阿里云 RAM 权限。使用单独的 DNS 密钥时，请将 DNS 策略授给那把密钥。非阿里云 DNS 和远端备份使用各自服务商的凭据。

| 模块 | 功能 |
| --- | --- |
| `readonly` | 实例与流量池、CMS 趋势和主机指标、CDT 诊断、孤立资源扫描和运维事件 |
| `control` | 开关机、保活、硬停机、定时/轮换、TG 与 API 控机 |
| `budget` / `billing` / `assets` | 月费接力 / 全部账单（含月度概览） / 卡券资源包。日费用使用实例账单 |
| `pricing` / `bandwidth` / `vnc` | 询价与库存雷达 / 固定公网和 EIP 调速 / Web VNC |
| `eip` / `sg` | 换 IP、出入共享带宽包、解绑恢复 / 安全组熔断与 JIT。停机兜底需 control |
| `create_ops` / `attributes` | 创建、释放、Spot 重建、建网及回滚（弹性 IP 另选 eip） / 改名、改密、变配、定时释放 |
| `storage` / `cleanup` | 扩容、快照、回滚和重装 / 删除孤立盘、快照和 EIP |
| `keypairs` / `images` | SSH 密钥对 / 自定义镜像与跨区复制 |
| `swas` / `swas_control` / `swas_firewall` | 轻量同步与流量包 / 启停重启 / 防火墙。自动停机选前两项 |
| `alidns` / `ram_audit` / `cdt_open` / `assistant` | 解析同步 / 180 天密钥审计 / CDT 开通 / 云助手 |

**常用组合。** 仅监控、B、A 分别包含 13、20、70 个不同的 Action。已有 ECS 需要按日费用自动限速时，选择 `readonly`、`billing`、`bandwidth`，或在 B 上加 `bandwidth`。自动停机需要 `control`，B 已包含。安全组出站拦截另加 `sg`，解绑 EIP 另加 `eip`。轻量实例自动停机需要 `swas` 与 `swas_control`，A 和 B 均未包含。详见[逐项修复与验收索引](docs/audit-fixes.md)。

### 限域与排错

- 可选填主账号 UID 和地域 ID。支持资源级授权的 ECS、VPC、SWAS 操作按 `acs:<service>:<region>:<uid>:*` 限制。跨地域复制镜像需包含源和目标地域。创建安全组、解绑 ECS 的 EIP 涉及两个命名空间。AliDNS 和 RAM 用户资源只按 UID 限制。
- **地域限制并非全局边界。** 云监控、费用中心、CDT、STS、SWAS 流量包、部分 ECS 查询以及 `RunInstances`、安全组授权、`RunCommand` 等仍使用 `*`。生成器会列出这些操作。请在复制前核对，尽量不授予不需要的写权限。部分发现类 API 未公开单独授权信息，清单保守保留同名只读操作。超过 [6144 字符](https://help.aliyun.com/zh/ram/product-overview/limits)时分开生成。
- 单账号与批量体检默认仅监控。可选「仅监控」4 项、「监控与启停」6 项、B 方案 10 项、A 方案 12 项。4 项包括实例清单（含地域）、CMS 趋势、CDT 流量和 EIP 查询。启停增加 2 项 DryRun，B 再加余额、概览、实例和分账，A 再加创建 VPC 和释放实例 DryRun。未选择项不请求，没有合适实例时标记未确认。抽检通过不能代替对全部 Action 的验证。
- 如仍有拒绝，核对返回的 `AccessDeniedDetail.AuthAction`、账号、资源、地域、显式拒绝和资源目录管控策略。核对中国站/国际站选择及服务开通状态。[分账账单](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describesplititembill)需另行开通且有数据延迟。预算向导只检测月度概览。

### 面板 API 密钥

面板密钥与阿里云 AccessKey 分开管理。请求使用 `Authorization: Bearer <API_KEY>` 或 `X-API-Key`，吊销后失效。管理员会话也可读取 `/metrics`，不能替代下列 v1 密钥。面板管理操作需登录，写操作还需 CSRF 校验。

外部查询包含账号与实例信息，只有 `widget` 的摘要脱敏。路径中的 `id` 取自实例列表中的本地数字编号。旧版含密钥标识的组键会转换成一致的匿名标识。

| 范围 | HTTP |
| --- | --- |
| `widget` | `GET /api/v1/widget/summary` · `GET /metrics` |
| `read` | `GET /api/v1/summary` · `GET /api/v1/instances` · `GET /metrics` |
| `control` → `read,control` | `read` + `POST /api/v1/instances/{id}/action` (`start`, `stop`, `reboot`) |

阿里云官方参考 · [逐项核对表（接口、Action、资源范围与模块）](docs/ram-actions.md) · [CMS](https://help.aliyun.com/zh/cms/cloudmonitor-1-0/developer-reference/api-cms-2019-01-01-ram) · [BSS CN](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-ram) · [BSS Intl](https://www.alibabacloud.com/help/en/user-center/developer-reference/api-bssopenapi-2017-12-14-ram) · [ECS](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-ram) · [VPC](https://help.aliyun.com/zh/vpc/developer-reference/api-vpc-2016-04-28-ram) · [EIP](https://help.aliyun.com/zh/eip/developer-reference/api-vpc-2016-04-28-ram-eips) · [CBWP](https://help.aliyun.com/zh/internet-shared-bandwidth/developer-reference/api-vpc-2016-04-28-ram-brandwidths) · [CDT](https://help.aliyun.com/zh/actiontrail/product-overview/audit-events-of-cdt) · [SWAS](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-ram) · [AliDNS](https://help.aliyun.com/zh/dns/api-alidns-2015-01-09-ram) · [RAM](https://help.aliyun.com/zh/ram/developer-reference/api-ram-2015-05-01-listaccesskeys)

---

## 使用与判读要点

- **流量池独立保护逻辑（中国内地 20 GB vs 非中国内地 / 国际站 200 GB）与自定义重置日**
  - 首页总用量仅作汇总展示；每个流量池独立按 `本池有效用量 ≥ 本池配额 × 熔断百分比` 判定（如非中国内地 `200 GB × 95% = 190 GB`，中国内地 `20 GB × 95% = 19 GB`）。通过 `sts:GetCallerIdentity` 识别同主账号指纹（仅存脱敏指纹），自动拆分为 **中国内地 20 GB 免费 CDT 池（CNY 计费，无 `$0.50` 抹零）** 与 **非中国内地 / 国际站 200 GB 免费 CDT 池（USD 计费）**；默认按北京时间自然月 1 日重置，也可在设置中为非自然月场景配置自定义重置日（`1–28` 日）。
  - 监控存在采集和执行延迟，不能保证零超额。高速出口应预留足够流量缓冲，并结合探针、告警与云端账单核对。
- **临近阈值自动限速缓冲、日费用护栏与分时带宽优先级**
  - 临近阈值自动限速默认关闭。日费用护栏默认仅通知，可选 5 Mbps 限速或优先节省停机。临时限速记录仅在支持的带宽范围内恢复，超出范围或 EIP 已变时请核对。
- **国际站 `$0.50 USD` 小额月费抹零不保证声明与预算接力说明**
  - **重要免责声明**：阿里云账单抹零（`RoundDownDiscount`）属于云厂商动态账务策略，**本面板不保证任何账号必然触发 `$0.50 USD` 或任何额度的账单抹零**，且**中国内地（CNY）账号不存在 `$0.50` 抹零机制**。本功能的核心价值在于**将单号月消费尽量控制在您设定的预算红线内并自动多号接力**；建议配合 `0.40–0.45 USD` 阈值、保守模式（含未出账在途估算）、`StopCharging` 节省停机与月底隐形扣费体检，兼顾控费精度与业务连续性。
- **15 秒纯 POSIX 本地探针与共享带宽口径**
  - 在「实例 → 详情 → 本地流量探针」可一键生成安装与卸载命令（默认 **15 秒周期上报 + 超限 6 秒双证快确**）。若控制台部署在反向代理子路径下，可在「设置 → 采集与费用」填写「面板公网访问地址（`public_url`）」自动生成准确安装命令。
  - 普通独立 EIP 默认选择 **独立 EIP（仅计出站 `tx`）**；加入阿里云共享带宽包的实例可切换为 **共享带宽包（`max(rx, tx)` 双向取大）**，安装脚本支持交互式读取面板当前云端流量作为月中初始校准偏移。
- **Plan A 只读 GHCR 版本检测与安全边界**
  - 本项目坚持单容器零特权，**绝不挂载 `docker.sock`、绝不执行容器内自更新**；「设置 → 关于」仅以只读方式检测 GHCR 官方新镜像并在有更新时提供红点提示与直达镜像页链接，自动识别 7 种常见部署环境与数据卷持久化状态（若未挂载持久卷将发出数据丢失警告）。离线或严格内网环境可设置 `ECS_DISABLE_RELEASE_CHECK=1` 完全关闭检测。
- **4 步无损换 IP 与多域名双栈 DNS 保护**
  - 仅绑定独立弹性公网 IP（按量付费 `PostPaid`）的实例支持一键换 IP（实例固定公网 IP 或包年包月 EIP 会自动拦截提示），后端严格校验 EIP 实例归属防误操作。推荐选择 **「先保留旧 IP」**，新 IP 绑定、自动加入原共享带宽包并同步关联域名（含 `A` / `AAAA` / `BOTH`）后，测试满意再点「释放旧 IP」，不满意可一键无损回退原 IP（注意保留未绑定的空置 EIP 期间阿里云会收取少量占压费，测试完请及时释放）。
- **一键打码、脱敏诊断、Prometheus 匿名化与加密备份**
  - 右上角「一键打码」使用晶砂 / 主题专属 SVG 图案遮盖所有 IPv4 / IPv6、密钥编号、实例 ID、域名、升级命令与备注，适合社区截图交流（截图前仍请留意浏览器地址栏）。
  - 导出的 `ecs-controller-diagnostics.json` 与 Prometheus `/metrics` 均实施**严格隐私脱敏与标签匿名化**，绝不包含任何云凭据、IP、域名或实例 ID。
  - 「设置 → 外观与备份」支持导出 Argon2id + SecretBox 加密 `.ecsbkp` 备份文件（恢复前干跑预览 + SHA-256 校验），以及定时上传至 S3 / WebDAV；跨服务器导入恢复时会自动使用新实例主密钥重加密全部凭据。

---

## 环境变量参考

仓库根目录提供可直接复制使用的 [`.env.example`](.env.example) 模板（零密钥安全默认值）：

| 变量名 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `ECS_IMAGE` | `ghcr.io/clawpai/cdt-ecs:latest` | 容器镜像地址（用于 Compose / `deploy.sh` 拉取及 Plan A GHCR 版本检测） |
| `ECS_BIND_HOST` | `0.0.0.0` | 宿主机监听地址（本机 Nginx / OpenResty 反代可设为 `127.0.0.1`） |
| `ECS_PORT` | `43211` | 宿主机映射端口 |
| `ECS_DATA_DIR` | `/var/lib/ecs-controller` | 容器内 SQLite 数据库与加密主密钥持久化目录 |
| `ECS_HTTP_ADDR` | `:8080` | 容器内 HTTP 服务监听地址与端口 |
| `ECS_COOKIE_SECURE` | `0` | 全站启用 HTTPS 访问时建议设为 `1` |
| `ECS_SETUP_TOKEN` | 自动随机生成 | 首次部署初始化口令（仅未初始化前生效，可在 `docker logs` 查看） |
| `ECS_MONITOR_INTERVAL` | `60` | 后台主巡检周期（秒，最低 `30`），可在面板设置 `0–59` 秒错峰起始偏移 |
| `ECS_TRUSTED_PROXIES` | `127.0.0.1/8,::1/128` | 允许解析 `X-Forwarded-*` 头的受信任反向代理 IP/CIDR（逗号分隔） |
| `ECS_DEPLOY_MODE` | 自动探测（Compose 默认 `docker-compose`） | 升级引导部署模式标识（可选 `docker-compose` / `deploy-script` / `docker-run` / `podman` / `kubernetes` / `systemd` / `source`） |
| `ECS_DISABLE_RELEASE_CHECK` | `0` | 设为 `1` 可关闭 Plan A 只读 GHCR 镜像更新检测（适用于离线 / 严格内网环境） |
| `TZ` | `Asia/Shanghai` | 容器时区（阿里云 CDT / BSS 自然月账期按北京时间 UTC+8 对齐） |

---

## 开发、安全加固与回归验证

本项目已通过全栈安全与稳定性回归加固，包括：**孤儿 EIP / 云盘删除前置保护与实例归属核验**、**轮询 DDNS 健康状态过滤**、**跨午夜保活窗口边界修正**、**全链路 Dry-Run 演练拦截**、**公网 IPv4 SSRF 阻断**、**Telegram 限时一次性令牌二次确认**、**严格白名单脱敏诊断包与匿名化 Prometheus `/metrics`**，以及全站无障碍（a11y）与多视口隐私打码审查。

```bash
# Go 静态检查与竞态单测（覆盖全部 8 个核心包，含 v4 OpenAPI / 存储 / 调度 / 汇率 / 路由安全测试）
go generate ./internal/cloud  # RAM JSON → README.MD, README.en.md, README.ja.md
go vet ./...
go test -race -count=1 ./...

# 前端逻辑、汇率与账单显示、12 套主题视觉合约、全局小埋图标与隐私遮罩全量单测
node --test tests/*.cjs

# 多视口无头浏览器隐私泄露与响应式布局测试（需安装 playwright-core 与本地 Chrome）
node tests/browser/privacy.cjs
```

---

## 源码署名与第三方开源组件致谢

本项目在开发与演进过程中使用了以下上游开源项目的源码 / 设计、官方 OpenAPI 契约及第三方开源库，谨向所有原作者、维护团队与社区贡献者致谢：

### 1. 上游核心项目署名与技术参考

| 项目仓库 / 官方规范 | 原作者与贡献者 | 开源协议 | 源码溯源与参考说明 |
| :--- | :--- | :---: | :--- |
| [`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)（`main`） | **青柠**（NodeSeek `@qning` / [`@wang4386`](https://github.com/wang4386)）、[`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy) | MIT | 初代单机 Go + SQLite 阿里云 CDT 流量监控与 ECS 自动化控制底座（NodeSeek 站内首个 CDT 面板），奠定同账号流量池共享去重、`KeepCharging`/`StopCharging` 停机策略、CNY/USD 账单余额缓存、分级 API Key、WebDAV/S3 加密备份与多渠道通知基础架构；**v4 同时参考其在 CDT 流量守护设计思路与 IPv6 网卡信息发现方面的灵感启发** |
| [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller)（`main`） | [`@Kori1c`](https://github.com/Kori1c)、[`@xixi-zhao`](https://github.com/xixi-zhao) | MIT | 基于 `wang4386/CDT-Monitor` 演进扩展 CMS + CDT 双口径校验、ECS 实例向导创建与托管 EIP 更换、Passkey 登录、费用明细六位精度对齐、日志交互动效与一键晶砂隐私打码设计 |
| [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management)（`main`） | [`@BeacherZ`](https://github.com/BeacherZ)、[`@PyGuy2`](https://github.com/PyGuy2) | MIT | 4 步向导无损更换 EIP（含共享带宽包入组与旧 IP 保留回退）、联合换班（`0–24h` 时刻表 / `1–31` 日轮值 / 空档停机 / 启动故障顺延）、整点流量均衡、单机保活运行窗口、显式多域名 DNS 绑定、`vnStat` 分钟级探针校准与独立 Bark 推送方案 |
| 社区 PR #2 主题贡献 | [`@AiLi1337`](https://github.com/AiLi1337) | MIT | 贡献第 12 套 **Shadcn UI（Neutral Zinc）** 主题配色体系、1px 边框规范与双环焦点交互设计 |
| [OpenAPI Explorer](https://next.api.aliyun.com/) · [Alibaba Cloud Go SDK](https://github.com/alibabacloud-go) | Alibaba Cloud | Apache-2.0 | 接口名称、字段及类型参考。 |

### 2. 内置与引用的第三方开源库署名

| 组件 / 依赖库 | 作者 / 维护组织 | 开源协议 | 用途说明 |
| :--- | :--- | :---: | :--- |
| [`vuejs/core` (Vue.js v3.5.28)](https://github.com/vuejs/core) | Yuxi (Evan) You & Vue contributors | MIT | 前端响应式视图运行时（内置于 `static/vue.global.prod.js`） |
| [`apache/echarts` (v5.4.3)](https://github.com/apache/echarts) & [`zrender`](https://github.com/ecomfe/zrender) | Apache Software Foundation & Baidu ECOMFE | Apache-2.0 / BSD-3-Clause | 流量趋势与用量可视化图表引擎（内置于 `static/echarts.min.js`） |
| [`modernc.org/sqlite`](https://gitlab.com/cznic/sqlite) | Jan Mercl & The Sqlite Authors | BSD-3-Clause / Public Domain | 纯 Go（`CGO_ENABLED=0`）嵌入式 SQLite 数据库驱动 |
| [`go-webauthn/webauthn`](https://github.com/go-webauthn/webauthn) | go-webauthn contributors | BSD-3-Clause | WebAuthn / Passkey 硬件密钥与生物识别认证协议实现 |
| [`libdns`](https://github.com/libdns/libdns)（[`alidns`](https://github.com/libdns/alidns) / [`tencentcloud`](https://github.com/libdns/tencentcloud) / [`huaweicloud`](https://github.com/libdns/huaweicloud)） | Matthew Holt & libdns contributors | MIT | 阿里云 DNS、腾讯云 DNSPod、华为云 DNS 记录同步驱动 |
| [`aws/aws-sdk-go-v2`](https://github.com/aws/aws-sdk-go-v2) (`signer/v4`) | Amazon Web Services | Apache-2.0 | 远程 S3 兼容对象存储加密备份离线 SigV4 签名 |
| [`golang.org/x/crypto`](https://cs.opensource.google/go/x/crypto) & [`golang.org/x/net`](https://cs.opensource.google/go/x/net) | The Go Authors | BSD-3-Clause | Argon2id、NaCl SecretBox（XSalsa20-Poly1305）、bcrypt 及 SOCKS5 代理 |

---

## 开源许可

本项目基于 [MIT License](LICENSE) 开源。
