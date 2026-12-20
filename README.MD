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
> 基于 **Go 1.26（纯静态编译，无 CGO）+ 嵌入式 SQLite + Vue 3 + ECharts** 构建，内存占用低至数十 MB，**100% 向下兼容既有 SQLite 数据卷与老编排配置**。无论是中国内地 **20 GB（CNY，无抹零）** 与非中国内地 / 国际站 **200 GB（USD）** 免费 CDT 流量池防超额熔断，还是 4 级官方实时汇率换算、双栈 IPv6 与 `AAAA`/`BOTH` DDNS 联动、SWAS 轻量流量包自动停机、ECS 变配 / 扩容 / 密钥对 / 跨区镜像、多号国际站小额月费接力控费、4 步无损换 EIP、云端隐形扣费与高费流量陷阱审计，均可在一个清爽美观的多主题面板内闭环完成。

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
      融合 <b>CDT 账本 + CMS 混合窗口 + 15s POSIX 探针 + 6s 双证快确</b>；支持 <b>自定义流量重置日（1–28 日）</b>、<b>日费用突增自动限速（5 Mbps）/ 省钱停机</b>、<b>分时带宽档位</b>（如夜间 10 Mbps 防刷 / 日间 200 Mbps）与复合条件 / 月费预算接力轮换。
    </td>
    <td width="50%" valign="top">
      <h4>⚙️ ECS 全生命周期 · RAM 策略生成器 &amp; 低价库存雷达</h4>
      支持按量 <b>ECS 在线变配</b>、<b>云盘在线/离线扩容</b>、<b>SSH 密钥对</b>（一次性 PEM 绝不落日志）与<b>自定义镜像/跨区复制</b>；内置 <b>交互式 RAM 最小权限 JSON 生成器</b>、180 天 AK 轮换审计与 <b>Spot / 热门规格库存与低价主动雷达订阅</b>。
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
> - **官方 OpenAPI 契约核验**：v4 新增全部云端能力均严格对照 **[阿里云官方 OpenAPI Explorer](https://next.api.aliyun.com/) 与 [`alibabacloud-go`](https://github.com/alibabacloud-go) SDK**（`CDT 2021-08-13`、`SWAS-OPEN 2020-06-01`、`Ecs 2014-05-26`、`BssOpenApi 2017-12-14`、`Vpc 2016-04-28`、`Cms 2019-01-01`、`Ram 2015-05-01`、`Alidns 2015-01-09`）完成中国站与国际站双站契约校验。
> - **整合重构与安全加固**：[`@clawpai`](https://github.com/clawpai)（详见文末[完整源码署名清单](#源码署名与第三方开源组件致谢)）。在此向三位上游项目原作者（**青柠 `@wang4386`**、**`@Kori1c`**、**`@BeacherZ`**）及所有社区贡献者致以诚挚感谢，本项目继续遵循 [MIT License](LICENSE) 开源共享。

---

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
  <br /><sub><b>十二套独立主题视觉工坊（Theme Studio）</b> · 经典暖系（小埋）、极简风、科技风、扁平风、苹果风、极光风、赛博风、黑金风、翠竹林风、深海潮汐、樱雾和纸、Shadcn UI 一键无刷新切换</sub>
</p>

### 2. 新增三大主题与核心功能实机展示

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/09-theme-botanical-light.webp" alt="新主题：翠竹林风 Nordic Sage" />
      <br /><sub><b>新增主题：翠竹林风（Nordic Sage · 亮色）</b> · 京都翠竹宣纸质感、翡翠叶脉与雪松暖韵</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/10-theme-oceanic-dark.webp" alt="新主题：深海潮汐 Abyssal Tide" />
      <br /><sub><b>新增主题：深海潮汐（Abyssal Tide · 暗色）</b> · 马里亚纳渊蓝、声呐波纹与荧光蓝绿图表</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/11-theme-sakura-light.webp" alt="新主题：樱雾和纸 Washi Sakura" />
      <br /><sub><b>新增主题：樱雾和纸（Washi Sakura · 亮色）</b> · 越前和纸暖调、夜樱金箔漆器与高对比排版</sub>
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
- **CDT 开通状态自检与一键开通**：调用官方 `CDT 2021-08-13` 的 `GetCdtServiceStatus`（并尽最大努力探测跨境 `GetCdtCbServiceStatus`）检测账号是否已开通云数据传输，未开通时支持面板内一键提交 `OpenCdtService` 开通（严格遵守 Dry-Run 演练拦截），结果缓存入 SQLite（`cdt_status_cache`）。
- **按地域 / 产品 CDT 流量明细拆解**：解析 `ListCdtInternetTraffic` 返回的 `TrafficDetails` 与 `ProductTrafficDetails`，按地域从高到低直观展示各地域（区分中国内地与非中国内地）GiB 消耗构成，快速定位突发跑流地域。
- **未开 CDT & `PayByBandwidth` 高费流量陷阱审计**：在「云端隐形扣费体检」与 Telegram `/orphans` 中自动叠加只读高费陷阱检测——精准预警 **「账号未开 CDT 却有按流量付费（`PayByTraffic`）公网运行实例」**（按普通按量高价计费且无 200 GB / 20 GB 免费额度）以及 **「固定带宽 `PayByBandwidth`（`≥ 5 Mbps`）运行实例」**（不享 CDT 免费池且按小时产生高额带宽费）。
- **阿里云轻量应用服务器（SWAS）统一管控**：在实例视图下新增 **SWAS 轻量应用服务器**统一子视图，支持多地域发现（`ListRegions` / `ListInstances`）、基于官方 `ListInstancesTrafficPackages` 的月度流量包精准统计（已用 / 总额 / 剩余 / 超额 / 使用率）与**超阈值自动停机护栏**（无 SWAS 数据时零额外 API 请求，存在同步实例后每 10 分钟后台巡检且尊重 Dry-Run）；内置轻量**开机 / 关机 / 重启**及**防火墙规则增删查**（`ListFirewallRules` / `CreateFirewallRule` / `DeleteFirewallRule`）。

### 3. ECS 生命周期 OpenAPI 扩展、交互式 RAM 策略生成器与低价库存雷达（v4 新增）
- **ECS 全生命周期高频 OpenAPI 扩展**：
  - **按量实例在线变配（`ModifyInstanceSpec`）**：面板内按幂等 `ClientToken` 升降配目标实例规格及公网出带宽上限（`0–200 Mbps`）。
  - **云盘在线 / 离线扩容（`ResizeDisk`）**：支持 `20–32768 GiB` 系统盘/数据盘在线（`online`）或离线（`offline`）一键扩容。
  - **SSH 密钥对全流程管理**：支持 `DescribeKeyPairs` 列表、`CreateKeyPair` 创建（仅一次性下发 PEM 私钥供下载，**严禁落盘日志**）、`ImportKeyPair` 导入公钥与 `AttachKeyPair` / `DetachKeyPair` 批量绑定解绑。
  - **自定义镜像与跨地域复制**：支持 `DescribeImages` 查看自有镜像、`CreateImage` 创建自定义镜像、`CopyImage` 跨地域镜像复制与 `DeleteImage` 清理。
- **交互式 RAM 最小权限 JSON 生成器 & 180 天 AK 安全审计**：
  - 内置 **9 大模块化权限勾选项**（`readonly`、`control`、`billing`、`eip`、`create_ops`、`sg`、`swas`、`alidns`、`ram_audit`），支持选填**阿里云主账号 UID 与受限地域列表**，自动将区域性命名空间（`ecs` / `vpc` / `swas`）收紧为 `acs:<service>:<region>:<uid>:*` 精准资源范围（全局服务自动保留 `*`），一键复制合规策略 JSON。
  - 集成 `ram:ListAccessKeys`（`Ram 2015-05-01`）**AccessKey 账龄安全审计**，自动计算密钥创建天数并对 **超过 180 天未轮换** 的老旧 AK 给出安全预警。
- **热门规格库存 & 抢占式低价主动雷达订阅**：基于 `DescribeAvailableResource`（库存状态 `WithStock` / `Available`）与 `DescribeSpotPriceHistory`（实时最低小时竞价）构建持久化订阅规则（`stock_watches`）；存在启用规则时每 5 分钟后台自动巡检，满足有货或低于目标小时价且度过冷却期后，主动向 Telegram / Bark / SMTP / Webhook 推送命中告警。

### 4. 费用/流量护栏进阶、TG 内联控机、批量导入、脱敏诊断与 Prometheus `/metrics`（v4 新增）
- **三项费用与流量护栏进阶**：
  - **自定义流量账期重置日（`1–28` 日，UTC+8）**：支持按自然月 `1` 日（`YYYY-MM`）或按自定义账单日 `2–28` 日（`YYYY-MM-DD`，兼容二月）自动切分统计周期。
  - **日费用突增自动限速 / 省钱停机护栏**：按 `USD` / `CNY` 独立设定单日消费红线或叠加近 7 日日均异常突增判定，触发后可选 **仅通知（`notify_only`）**、**自动降速至 `5 Mbps`（`throttle_5m`，保留原带宽以便一键/次月恢复）** 或 **自动按 `StopCharging` 省钱停机并暂停保活（`stop_charging`）**，同主账号每日最多触发一次且严格遵守 Dry-Run。
  - **分时带宽档位计划**：按实例独立配置低谷限速时段与常规恢复带宽（如夜间 `23:00–07:00` 降为 `10 Mbps` 防异常刷流、日间自动恢复 `200 Mbps`，原生支持跨午夜时间窗），自动跳过共享带宽包，且**绝不覆盖正在生效的应急流量/费用限速**。
- **Telegram 内联键盘交互控机**：`/status` 与 `/fx` 均带可点击内联刷新与快捷操作按钮，**省钱停机**与**无损换 EIP**（保留旧 IP 以便回退或释放）全部强制经过**限时一次性令牌二次确认**（绑定操作人 `userID` 与 `chatID`）并遵守 Dry-Run 安全拦截。
- **多账号 CSV / JSON 批量导入**：支持通过 CSV 文本或 JSON 数组（`items`）一键批量导入多个阿里云账号组，逐行校验 AK/SK、地域合法性、站点类型（`international` / `china`）、流量配额与阈值，支持可选覆盖更新并拦截占位符假密钥。
- **严格脱敏诊断包导出**：一键下载 `ecs-controller-diagnostics.json`（`ecs-controller-diagnostics/v1`），仅导出**严格白名单聚合元数据**（版本/部署模式、Go 运行时、资源计数、流量池汇总、汇率元信息、引擎参数、日志级别/分类分布与脱敏错误码），**零 AccessKey、零 Secret、零 IP、零域名、零实例 ID、零邮箱与令牌**，可放心用于社区排障反馈。
- **Prometheus `/metrics` 监控端点**：`GET /metrics` 输出标准 Prometheus 文本格式，**必须通过管理员会话或 Bearer API Key（`widget` / `read` / `control` 权限）认证**（连续鉴权失败自动限流 `429`），所有指标标签严格匿名化（仅含 `pool_index`、`overseas`、`index`，不泄露真实备注/IP/实例 ID），暴露实例状态计数、实时 USD/CNY 汇率、流量池用量/配额、SWAS 流量包用量/配额及库存雷达规则数，开箱接入 Grafana。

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

### 7. 十二套视觉主题、统一像素锁定顶栏、专属打码肌理与全局小埋图标
所有 12 套主题均共享**统一像素锁定顶栏骨架**（跨 12 套主题 × 6 大标签页无缝切换，保证 Logo、导航与工具按钮 **0px 偏移**），同时各自拥有独立的多色调视觉语言、材质卡片、排版与 GPU 合成层动效，**保留默认经典小埋主题原汁原味**；11 套非经典主题各配**独立 SVG 主题专属隐私打码肌理**（如极简批注条、科技遥测脉冲、包豪斯色块、苹果液态磨砂、极光霓虹、赛博警戒条、黑金菱纹、翠竹叶脉、深海声呐、樱雾花瓣、Shadcn 中性锌灰斜纹，合计 `< 16 KB`）；全站默认统一使用「元气小埋」Logo 与多分辨率压缩网站图标（`/favicon.ico` 仅 **9.5 KB**），全部 12 套主题均可在「设置 → 外观与备份」一键全局切换 16 款小埋头像、上传自定义图片或本地 GIF：

| # | 主题名称 | 英文代号 | 风格定位与视觉特征 |
| :-: | :--- | :--- | :--- |
| **01** | **经典暖系（默认·小埋）** | `Cozy Warm` | 默认首推主题 · 暖杏手账质感、小埋插画导航与晶砂打码徽章 |
| **02** | **极简风** | `Swiss Minimal` | 瑞士建筑网格、1px 细线排版与朱砂重点刻度 |
| **03** | **科技风** | `Orbital HUD` | 深空全息网格、四角战术准星与脉冲仪表格栅 |
| **04** | **扁平风** | `Pure Bauhaus` | 零阴影零渐变、包豪斯高饱和几何色块与利落切角 |
| **05** | **苹果风** | `Liquid Glass` | macOS 液态毛玻璃、超椭圆圆角与通透光学折射 |
| **06** | **极光风** | `Aurora Prism` | 北极流光幻彩边框、棱镜渐变晕染与柔光星芒 |
| **07** | **赛博风** | `Cyber Neon` | 夜之城斜切机能面板、霓虹双色故障与扫描线质感 |
| **08** | **黑金风** | `Atelier Gold` | 曜石黑基底搭配 18K 拉丝香槟金与高定腕表细纹 |
| **09** | **翠竹林风** | `Nordic Sage` | 京都翠竹宣纸质感、翡翠叶脉线条与雪松温润配色 |
| **10** | **深海潮汐** | `Abyssal Tide` | 马里亚纳渊蓝、声呐波纹动效与高可读生物荧光青 |
| **11** | **樱雾和纸** | `Washi Sakura` | 京都越前和纸肌理、月影樱瓣深色主视觉与金箔漆器点缀 |
| **12** | **Shadcn UI（社区 PR #2 · [`@AiLi1337`](https://github.com/AiLi1337)）** | `Neutral Zinc` | 经典 Shadcn/ui Neutral/Zinc 中性灰阶、1px 精细边框、Lucide 线性图标与双环焦点交互 |

---

## 核心功能全景

| 模块分类 | 核心能力说明 |
| :--- | :--- |
| **4 级实时汇率 & 全站多币种换算** | **CFETS 中国外汇交易中心 → ECB 欧洲央行 → Frankfurter → ExchangeRate-API** 四级自动兜底，全站统一标注 `USD`/`CNY` 货币代码与实时人民币/美元折算，支持一键刷新与手动锁定汇率。 |
| **三口径流量监测 & 自定义账期重置** | 融合 **CDT 账号官方账单口径** + **CMS 实例混合窗口（3600s + 60s）** + **15 秒纯 POSIX 本地探针 + 超限 6 秒双证快确**（`#!/bin/sh` 零 Bash 依赖）；自动分池保护中国内地 20 GB / 非中国内地 200 GB 免费 CDT 配额，支持 **自定义流量重置日（1–28 日，UTC+8）**、共享带宽包 `max(rx, tx)` 口径切换与初始偏移校准。 |
| **CDT 自检、地域拆解 & 高费陷阱审计** | 支持 `GetCdtServiceStatus` / `OpenCdtService` 开通自检与一键开通、`ListCdtInternetTraffic` 按地域与产品 GiB 拆解；在隐形扣费体检与 TG `/orphans` 中自动检出**未开 CDT 按量公网高费实例**与 **`PayByBandwidth`（≥ 5 Mbps）固定带宽陷阱**。 |
| **SWAS 轻量应用服务器统一管控** | 实例模块内置 **SWAS 轻量应用服务器**子视图：多地域发现、月度流量包精准监测（`ListInstancesTrafficPackages`）与**超阈值自动停机护栏**、开关机/重启控制，以及防火墙规则增删查管理。 |
| **多级熔断、日费护栏 & 分时带宽** | 支持 **停机并通知**、**不断电软熔断（解绑 EIP / 独占安全组拦截出站）**、**仅告警**、**临近阈值自动限速缓冲**（默认关闭，85% → 50 Mbps）、**日费用突增自动限速（5 Mbps）/ `StopCharging` 护栏**，以及 **分时带宽档位**（夜间低谷限速 / 日间自动恢复，不覆盖应急限速）。 |
| **双栈 IPv6 & 显式多域名 DNS / DoH** | ECS 主网卡自动发现 **IPv6**（`AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP`，隐私打码保护）；**Cloudflare / 阿里云 DNS / 腾讯云 DNSPod / 华为云 DNS** 全面支持 **`A` / `AAAA` / `BOTH`** 同步与 **AliDNS + Cloudflare 双通道 DoH（`A`/`AAAA`）核验**；停机或换 IP 期间绝不写空。 |
| **ECS 全生命周期 OpenAPI 运维箱** | 涵盖 **按量变配（`ModifyInstanceSpec`）**、**云盘在线/离线扩容（`ResizeDisk`）**、**SSH 密钥对（`CreateKeyPair` 一次性 PEM / `ImportKeyPair` / `AttachKeyPair`）**、**自定义镜像与跨区复制（`CreateImage` / `CopyImage`）**，以及改名、POST 重置密码、释放保护、自动释放、临时快照回滚、按架构重装与默认关闭的 3 模板云助手白名单。 |
| **RAM 策略生成器 & 180 天 AK 审计** | 内置 **9 模块交互式 RAM 最小权限 JSON 生成器**（支持按主账号 UID + 地域收紧 `ecs`/`vpc`/`swas` 资源 ARN），并集成 `ram:ListAccessKeys` 180 天轮换账龄审计预警。 |
| **热门库存 & 抢占低价主动雷达** | 基于 `DescribeAvailableResource` + `DescribeSpotPriceHistory` 的持久化订阅规则，每 5 分钟巡检并在有货或低于目标小时价时通过 TG / Bark / SMTP / Webhook 主动推送（支持冷却间隔防刷屏）。 |
| **4 步向导无损更换 EIP** | 读取云端 **12 项配置**（含 `CommonBandwidthPackage`）生成签名核对单；严格校验实例归属，新 EIP 绑定后自动入包并同步关联 DNS；支持保留旧 IP 一键无损回退或释放。 |
| **联合换班、复合轮换 & 月费预算接力** | 覆盖 **Shift 排班**（日/月排班、空档停机、卡死顺延）、**Balance 整点流量均衡**、**Composite 复合条件（或 OR / 并 AND）**、**Budget 月费接力 / 均摊**（识别 `RoundDownDiscount`、4 步向导零侵入保护老配置）与 **单机跨午夜保活运行窗口**。 |
| **周期探活 & 隐形扣费安全清理** | **TCP/HTTP/HTTPS 业务探活**（SSRF 防护、延迟监控、自动故障转移）；**隐形扣费体检**扫描闲置 EIP、未挂载云盘、孤儿快照、`KeepCharging` 停机与高费流量陷阱，清理前严检保护锁。 |
| **批量导入、脱敏诊断 & Prometheus** | 支持 **多账号 CSV / JSON 批量导入**、**严格白名单脱敏诊断包（`ecs-controller-diagnostics.json`）导出**，以及受会话或 Bearer API Key（`widget`/`read`/`control`）保护、标签匿名化的 **Prometheus `/metrics`** 端点。 |
| **免打扰通知、TG 内联控机 & 加密备份** | 支持 **SMTP**、**Telegram 双向控机 Bot**（`/status` & `/fx` 内联键盘、限时一次性令牌二次确认停机/换 EIP、`/rotations`、`/billing`、`/orphans`、`/probe`）、**独立 Bark**、**Webhook**、**告警风暴合并**与夜间免打扰；支持 **Passkey**、分级 API Key 与 **Argon2id + SecretBox 加密备份（恢复前预检 + SHA-256 校验）**。 |

---

## 快速部署与升级

### 方式一：Docker Compose 一键部署（推荐，单容器单数据卷）

在服务器上新建目录并创建 `docker-compose.yml`：

```bash
mkdir -p ~/cdt-ecs && cd ~/cdt-ecs
cat > docker-compose.yml <<'EOF'
services:
  ecs-controller:
    image: ghcr.io/clawpai/cdt-ecs:latest
    container_name: ecs-controller
    restart: unless-stopped
    ports:
      - "43211:8080"
    volumes:
      - controller_data:/var/lib/ecs-controller
    environment:
      TZ: Asia/Shanghai
      ECS_IMAGE: ghcr.io/clawpai/cdt-ecs:latest
      ECS_DATA_DIR: /var/lib/ecs-controller
      ECS_HTTP_ADDR: :8080
      ECS_COOKIE_SECURE: "0"          # 若通过 HTTPS 反向代理访问可改为 "1"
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
cp .env.example .env

# 直接拉取 GHCR 预构建多架构镜像启动
./deploy.sh

# 或在本地直接从 Go 源码编译构建镜像启动
./deploy.sh --build
```

### 平滑升级、重置密码、Prometheus 抓取与彻底卸载重装

```bash
# 无损升级（自动迁移 SQLite 表结构，保留全部账号、历史流量、SWAS/雷达配置、编排组与加密凭据）
docker compose pull && docker compose up -d

# 忘记管理员密码时在宿主机重置（不丢失数据，需以容器内 ecs-controller 用户执行）
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password

# 彻底删除容器并清空数据卷重装（解决 docker rm 后仍保留旧数据的问题）
docker compose down -v
# 若仓库目录下曾有旧 ./data/data.sqlite 需一并清理，避免空卷启动时自动迁移：
# rm -rf ./data/data.sqlite ./data/.secret_encryption.key

# 存活、巡检就绪与 Prometheus /metrics 抓取检查（使用面板生成的 widget/read 作用域 API Key）
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
curl -fsS -H "Authorization: Bearer <API_KEY>" http://127.0.0.1:43211/metrics
```

---

## 阿里云 RAM 子账号权限配置（可直接复制）

强烈建议**不要使用阿里云主账号 AccessKey**，请前往阿里云控制台创建专用 RAM 子账号并按需授予最小权限。

> **✨ v4 内置交互式 RAM 最小权限策略生成器（推荐）**
> 无需手动拼装权限！登录面板后进入 **「账号与费用 / 安全审计 → RAM 策略生成器」**，自由勾选所需功能模块（`只读监测`、`开关机与调速`、`账单费用`、`无损换 EIP`、`建机与变配/扩容/密钥/镜像`、`安全组 JIT`、`SWAS 轻量`、`阿里云 DNS`、`RAM 密钥审计`），可选填入 **主账号 UID 与受限地域列表**，即可一键生成按 `acs:<service>:<region>:<uid>:*` 精准限域的最小权限策略 JSON，并支持调用 `ram:ListAccessKeys` 一键审查老旧 AK（`≥ 180 天` 预警）。

如需部署前先在控制台手工配置，可按以下步骤复制下方静态模板：

1. 登录 [阿里云 RAM 访问控制控制台](https://ram.console.aliyun.com/)（国际站同样适用）。
2. 进入 **权限管理 → 权限策略 → 创建权限策略 → 脚本编辑**，复制下方对应 JSON 粘贴保存（例如命名为 `CDTECSControllerPolicy`）。
3. 进入 **身份管理 → 用户 → 创建用户**，勾选 **使用永久 AccessKey 访问**，保存生成的 `AccessKey ID` 与 `AccessKey Secret`。
4. 为该 RAM 用户点击 **添加权限**，勾选刚刚创建的自定义策略 `CDTECSControllerPolicy` 即可在面板中添加并点击「开始检测」验证权限。

### 方案 A：全功能推荐版自定义策略 JSON（直接复制）

> 适用场景：完整使用 **流量监控、CDT 开通自检、自动关机 / 开机保活、联合换班、月费预算接力、隐形扣费体检与清理、4 步无损换 EIP（含共享带宽包自动出入包）、不断电软熔断、在线改带宽、Web VNC、Spot 实例创建 / 多规格兜底重建、BSS 余额与账单明细** 核心功能。

```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeRegions",
        "ecs:DescribeZones",
        "ecs:DescribeImages",
        "ecs:DescribeInstanceTypes",
        "ecs:DescribeAvailableResource",
        "ecs:DescribeInstances",
        "ecs:DescribeDisks",
        "ecs:DeleteDisk",
        "ecs:DescribeSnapshots",
        "ecs:DeleteSnapshot",
        "ecs:DescribeNetworkInterfaces",
        "ecs:DescribeSecurityGroupAttribute",
        "ecs:DescribeInstanceVncUrl",
        "ecs:StartInstance",
        "ecs:StopInstance",
        "ecs:RebootInstance",
        "ecs:ModifyInstanceNetworkSpec",
        "ecs:AuthorizeSecurityGroup",
        "ecs:AuthorizeSecurityGroupEgress",
        "ecs:RevokeSecurityGroupEgress",
        "ecs:CreateSecurityGroup",
        "ecs:DeleteSecurityGroup",
        "ecs:RunInstances",
        "ecs:DeleteInstance"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "vpc:DescribeEipAddresses",
        "vpc:AllocateEipAddress",
        "vpc:AssociateEipAddress",
        "vpc:UnassociateEipAddress",
        "vpc:ReleaseEipAddress",
        "vpc:ModifyEipAddressAttribute",
        "vpc:DescribeCommonBandwidthPackages",
        "vpc:AddCommonBandwidthPackageIp",
        "vpc:RemoveCommonBandwidthPackageIp",
        "vpc:DescribeVpcs",
        "vpc:DescribeVSwitches",
        "vpc:CreateVpc",
        "vpc:CreateVSwitch",
        "vpc:DeleteVpc",
        "vpc:DeleteVSwitch"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "cms:DescribeMetricList",
        "cms:QueryMetricList",
        "cdt:ListCdtInternetTraffic",
        "cdt:GetCdtService",
        "cdt:GetCdtServiceStatus",
        "cdt:GetCdtCbServiceStatus"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "bss:DescribeBillOverview",
        "bss:DescribeCashDetail",
        "bssapi:QueryAccountBalance",
        "bssapi:QueryBillOverview",
        "bssapi:DescribeInstanceBill",
        "bssapi:DescribeSplitItemBill",
        "bssapi:QueryInstanceBill",
        "bssopenapi:QueryAccountBalance",
        "bssopenapi:QueryBillOverview",
        "bssopenapi:DescribeInstanceBill",
        "bssopenapi:DescribeSplitItemBill",
        "sts:GetCallerIdentity"
      ],
      "Resource": "*"
    }
  ]
}
```

<details>
<summary><b>方案 B：极简风控版自定义策略 JSON（仅监控 + 开关机保活 / 换班 / 预算接力，不含买机器 / 换 IP / 删实例）</b></summary>

> 适用场景：机器已经开好，**仅需面板监控 CDT / CMS / 账单流量并在超限时自动关机、执行单机保活或存量机器排班换班**，从根源禁止密钥购买新资源或释放实例。

```json
{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeRegions",
        "ecs:DescribeZones",
        "ecs:DescribeInstances",
        "ecs:DescribeDisks",
        "ecs:DescribeSnapshots",
        "ecs:DescribeNetworkInterfaces",
        "ecs:DescribeSecurityGroupAttribute",
        "ecs:StartInstance",
        "ecs:StopInstance",
        "ecs:RebootInstance"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "vpc:DescribeEipAddresses",
        "vpc:DescribeCommonBandwidthPackages"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "cms:DescribeMetricList",
        "cms:QueryMetricList",
        "cdt:ListCdtInternetTraffic",
        "cdt:GetCdtService",
        "cdt:GetCdtServiceStatus",
        "bss:DescribeBillOverview",
        "bss:DescribeCashDetail",
        "bssapi:QueryAccountBalance",
        "bssapi:QueryBillOverview",
        "bssapi:DescribeInstanceBill",
        "bssapi:DescribeSplitItemBill",
        "bssapi:QueryInstanceBill",
        "bssopenapi:QueryAccountBalance",
        "bssopenapi:QueryBillOverview",
        "bssopenapi:DescribeInstanceBill",
        "bssopenapi:DescribeSplitItemBill",
        "sts:GetCallerIdentity"
      ],
      "Resource": "*"
    }
  ]
}
```

</details>

<details>
<summary><b>方案 C：懒人勾选官方系统策略对照表</b></summary>
<br />

| 系统策略名称 | 是否必选 | 用途说明 |
| :--- | :---: | :--- |
| `AliyunECSFullAccess` | **必选** | 查询实例、自动关机熔断、开机保活、换班、安全组熔断、变配扩容、密钥镜像、创建 / 释放实例 |
| `AliyunCloudMonitorReadOnlyAccess` | **必选** | 读取云监控 CMS 实例公网出站速率与累计流量 |
| `AliyunCDTReadOnlyAccess` | **必选** | 读取云数据传输 CDT 官方月度流量账本与开通状态自检 |
| `AliyunVPCReadOnlyAccess` | **必选**（若已勾 `AliyunVPCFullAccess` 可省） | 查询实例绑定的弹性公网 IP 与共享带宽包属性 |
| `AliyunEIPFullAccess` | 按需（换 IP 必选） | 一键无损更换 EIP、解绑 EIP 软熔断、在线调整 EIP 带宽 |
| `AliyunVPCFullAccess` | 按需（共享带宽包出入包 / 建机必选） | 将新 EIP 自动移入 / 移出共享带宽包（`CommonBandwidthPackage`）、自动创建 VPC / 交换机 |
| `AliyunBSSReadOnlyAccess` | 按需（查账单 / 预算接力必选） | 查询账户余额、月度消费概览与近 7/14/30 天实例账单明细 |
| `AliyunDNSFullAccess` | 按需（仅使用阿里云 DNS 时可选） | 若「域名解析」服务商选择阿里云云解析 DNS 且共用同一把密钥时勾选 |

</details>

<details>
<summary><b>v3 &amp; v4 可选扩展权限包（按最小权限分层按需追加，亦可直接使用面板内 RAM 策略生成器）</b></summary>
<br />

- **第 1 层 · 只读增强与雷达权限**（卡券/资源包看板、实时询价、抢占低价与库存雷达、系统运维事件、CMS 最新指标、RAM AK 账龄审计）：
  - `bssapi:QueryCashCoupons`、`bssopenapi:QueryCashCoupons`、`bssapi:QueryResourcePackageInstances`、`bssopenapi:QueryResourcePackageInstances`
  - `ecs:DescribePrice`、`ecs:DescribeSpotPriceHistory`、`ecs:DescribeInstanceHistoryEvents`、`cms:DescribeMetricLast`
  - `ram:ListAccessKeys`、`ram:GetUser`（仅用于 180 天老旧 AccessKey 安全审计）
- **第 2 层 · 安全组 JIT 与 ECS 生命周期扩展权限**（仅需在面板使用安全组撤销、改名/重置密码/定时释放、变配/云盘扩容、SSH 密钥对、自定义镜像/跨区复制、快照回滚/重装系统或一键开通 CDT 时追加）：
  - `ecs:DescribeSecurityGroups`、`ecs:RevokeSecurityGroup`、`ecs:ModifyInstanceAttribute`、`ecs:ModifyInstanceAutoReleaseTime`
  - `ecs:ModifyInstanceSpec`、`ecs:ResizeDisk`、`ecs:CreateSnapshot`、`ecs:ResetDisk`、`ecs:ReplaceSystemDisk`
  - `ecs:DescribeKeyPairs`、`ecs:CreateKeyPair`、`ecs:ImportKeyPair`、`ecs:AttachKeyPair`、`ecs:DetachKeyPair`
  - `ecs:CreateImage`、`ecs:CopyImage`、`ecs:DeleteImage`、`cdt:OpenCdtService`
- **第 3 层 · 轻量应用服务器（SWAS）模块权限**（仅当需要纳管阿里云 SWAS 实例、流量包自动停机及防火墙规则时追加）：
  - `swas-open:ListRegions`、`swas-open:ListInstances`、`swas-open:ListInstancesTrafficPackages`
  - `swas-open:StartInstance`、`swas-open:StopInstance`、`swas-open:RebootInstance`
  - `swas-open:ListFirewallRules`、`swas-open:CreateFirewallRule`、`swas-open:CreateFirewallRules`、`swas-open:DeleteFirewallRule`
- **第 4 层 · 云助手免 SSH 独立 Opt-In 权限（高权限提示，默认关闭且无需授予）**：
  - `ecs:DescribeCloudAssistantStatus`、`ecs:RunCommand`、`ecs:DescribeInvocationResults`
  - ⚠️ **安全提示**：`ecs:RunCommand` 属于高权限接口，仅建议在确需免 SSH 安装探针或只读体检时单独授予；面板后端默认关闭云助手且严格锁死 3 项内置白名单模板，不接受任意命令行参数。

</details>

---

## 使用与判读要点

- **流量池独立保护逻辑（中国内地 20 GB vs 非中国内地 / 国际站 200 GB）与自定义重置日**
  - 首页总用量仅作汇总展示；每个流量池独立按 `本池有效用量 ≥ 本池配额 × 熔断百分比` 判定（如非中国内地 `200 GB × 95% = 190 GB`，中国内地 `20 GB × 95% = 19 GB`）。通过 `sts:GetCallerIdentity` 识别同主账号指纹（仅存脱敏指纹），自动拆分为 **中国内地 20 GB 免费 CDT 池（CNY 计费，无 `$0.50` 抹零）** 与 **非中国内地 / 国际站 200 GB 免费 CDT 池（USD 计费）**；默认按北京时间自然月 1 日重置，也可在设置中为非自然月场景配置自定义重置日（`1–28` 日）。
  - **物理非零超额边界说明**：有效用量取本周期 **CDT 官方值**、**池内去重 CMS 累计值** 与 **在线 15 秒本地探针值** 中的最大值，并在超限时执行 **6 秒间隔双证快确** 过滤孤立尖峰；由于阿里云 CDT 无原生硬限额且云端采样存在客观延迟，即使启用 15 秒探针与自动限速缓冲，**仍无法在物理上承诺极端高带宽持续突发下绝对零超额**。建议 `≤ 200 Mbps` 带宽预留 `90%–95%` 余量，`500–1000 Mbps` 高速带宽建议设置 `85%–88%` 阈值并开启 **15 秒本地探针 + 临近阈值自动限速缓冲**。
- **临近阈值自动限速缓冲、日费用护栏与分时带宽优先级**
  - **临近阈值自动限速缓冲**默认关闭（默认 `85%` 触发降至 `50 Mbps`），**日费用突增护栏**默认仅通知（可选 `throttle_5m` 降至 `5 Mbps` 或 `stop_charging` 省钱停机）。当应急流量/费用限速生效时，**分时带宽档位计划绝不会上调覆盖该限速**，保障极端场景下的防刷流安全；所有限速均自动跳过共享带宽包与固定带宽实例，支持次月重置自动恢复或实例详情一键恢复。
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
| [阿里云官方 OpenAPI Explorer](https://next.api.aliyun.com/) & [`alibabacloud-go`](https://github.com/alibabacloud-go) SDK | Alibaba Cloud（阿里云官方） | Apache-2.0 | 权威 API 契约与参数规范参考，覆盖中国站与国际站双站实测核验：`CDT 2021-08-13`、`SWAS-OPEN 2020-06-01`、`Ecs 2014-05-26`、`BssOpenApi 2017-12-14`、`Vpc 2016-04-28`、`Cms 2019-01-01`、`Ram 2015-05-01`、`Alidns 2015-01-09` |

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
