<div align="center">

<img src="image/hero-banner.jpg" alt="CDT-ECS Hero Banner" width="100%" />

# CDT-ECS — 阿里云 ECS & CDT 智能流量守卫与多机编排控制台

**三口径流量熔断（15s 探针 + 6s 双证快确）· 临近阈值自动限速 · 复合条件轮换（或/并）与月费预算接力 · 批量调带宽与本地标注 · 安全组 JIT / 家庭 DDNS · Plan A 只读版本检测 · 统一像素锁定顶栏与 12 套主题工坊**

<p>
  <b>🇨🇳 简体中文</b> &nbsp;|&nbsp;
  <a href="README.en.md">🇺🇸 English</a> &nbsp;|&nbsp;
  <a href="README.ja.md">🇯🇵 日本語</a>
</p>

[![Docker Image](https://img.shields.io/badge/GHCR-ghcr.io%2Fclawpai%2Fcdt--ecs-0ea5e9?style=for-the-badge&logo=docker&logoColor=white)](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)
[![Platform](https://img.shields.io/badge/Arch-linux%2Famd64%20%7C%20linux%2Farm64-10b981?style=for-the-badge&logo=linux&logoColor=white)](https://github.com/clawpai/CDT-ecs/actions)
[![Stack](https://img.shields.io/badge/Go%201.26%20%2B%20SQLite%20%2B%20Vue%203-f59e0b?style=for-the-badge&logo=go&logoColor=white)](#核心功能全景)
[![Themes](https://img.shields.io/badge/Themes-12%20Studio%20Styles-ec4899?style=for-the-badge)](#5-十二套视觉主题统一像素锁定顶栏专属打码肌理与全局小埋图标)
[![License](https://img.shields.io/badge/License-MIT-8b5cf6?style=for-the-badge)](LICENSE)

<p>
  <a href="#界面实机预览与十二套主题工坊">实机预览</a> ·
  <a href="#核心新特性深度解析">新特性详解</a> ·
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
> **CDT-ECS** 是面向阿里云按量付费 / 抢占式 ECS 与云数据传输（CDT）免费 / 阶梯流量场景打造的**单容器、零外部依赖、全栈自托管运维控制台**。
>
> 基于 **Go 1.26（纯静态编译，无 CGO）+ 嵌入式 SQLite + Vue 3 + ECharts** 构建，内存占用低至数十 MB，**100% 向下兼容既有 SQLite 数据卷与老编排配置**。无论是中国内地 **20 GB（CNY，无抹零）** 与非中国内地 / 国际站 **200 GB（USD）** 免费 CDT 流量池防超额熔断，还是多号国际站小额月费接力控费、多域名显式 DNS 联动、4 步无损换 EIP、云端隐形扣费体检，均可在一个清爽美观的多主题面板内闭环完成。

<table>
  <tr>
    <td width="50%" valign="top">
      <h4>🛡️ 三口径流量护栏 · 自动限速 &amp; 复合/预算轮换</h4>
      融合 <b>CDT 官方账本 + CMS 混合窗口 + 15 秒纯 POSIX 本地探针 + 超限 6 秒双证快确</b>；支持 <b>临近阈值自动限速缓冲</b>（默认关闭，85% → 50 Mbps）、多号月费预算接力（识别 <code>RoundDownDiscount</code> 抹零）与 <b>复合条件轮换（或 OR / 并 AND）</b>。
    </td>
    <td width="50%" valign="top">
      <h4>✨ 5 场景一键向导 · 本地标注 &amp; 批量调带宽</h4>
      4 步向导零侵入保护老配置；支持 <b>实例本地改名、色标、多标签、运维便签、全局账号胶囊、按账号一键分组</b>（免云端写权限、不被同步覆盖），以及 <b>批量调带宽（<code>modify_bandwidth</code>）</b>、批量打标签与一键复制 <code>ssh root@IP</code>。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🔍 隐形扣费体检 · 周期探活 &amp; Plan A 只读版本检测</h4>
      一键扫描闲置 EIP、未挂载云盘、孤儿快照与普通停机扣费实例；支持 <b>TCP / HTTP / HTTPS</b> 周期探活与自动故障转移；内置 <b>Plan A 只读 GHCR 镜像更新检测</b>（无 <code>docker.sock</code>），自动识别 7 种部署方式并生成无损升级命令。
    </td>
    <td width="50%" valign="top">
      <h4>🎨 统一像素锁定顶栏 · 12 套主题 · 专属打码 &amp; 小埋 Logo</h4>
      <b>默认经典暖系（小埋主题）</b>领衔，含社区 PR #2（<a href="https://github.com/AiLi1337">@AiLi1337</a>）贡献的第 12 套 <b>Shadcn UI</b> 主题；全站统一像素锁定顶栏骨架（0px 偏移）、12 套风格 × 24 明暗模式 + 11 套专属 SVG 打码肌理与 16 款全局小埋头像。
    </td>
  </tr>
</table>

> **开源溯源与致谢（Fork 声明与项目谱系）**
> - **初代开源底座**：溯源自 **[`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)**（NodeSeek 站内首个阿里云 CDT 流量监控与 ECS 自动化控制面板）— 原作者 **青柠**（NodeSeek `@qning` / GitHub [`@wang4386`](https://github.com/wang4386)），以及贡献者 [`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy)。
> - **直接 Fork 分支**：本项目 **Fork 自 [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller) 的 `main` 主分支**（基于 `wang4386/CDT-Monitor` 演进）— 作者 [`@Kori1c`](https://github.com/Kori1c) 及贡献者 [`@xixi-zhao`](https://github.com/xixi-zhao)，保留其单二进制 Go + SQLite 架构、三口径校验模型、费用中心精度对齐与一键晶砂打码设计。
> - **多机编排融合**：同时深度融合吸收了 **[`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management) 的 `main` 主分支**核心特性 — 原作者 [`@BeacherZ`](https://github.com/BeacherZ) 及贡献者 [`@PyGuy2`](https://github.com/PyGuy2)（4 步向导无损换 IP 与共享带宽包入组、一日一轮/一月一轮排班与空档停机、单机保活运行窗口、显式多域名 DNS 绑定、纯 POSIX 探针与独立 Bark 推送）。
> - **社区主题贡献**：感谢 [`@AiLi1337`](https://github.com/AiLi1337) 通过社区 PR #2 贡献第 12 套 **Shadcn UI（Neutral Zinc）** 主题设计与中性锌灰视觉规范。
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

### 2. 新增三大主题与核心新功能实机展示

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
      <br /><sub><b>云端隐形扣费体检</b> · 一键检出闲置 EIP、未挂载云盘、孤儿快照与普通停机扣费实例，按币种估算月损</sub>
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
      <br /><sub><b>显式多域名 DNS 绑定</b> · 多域名自由绑定单机或编排组，停机 / 换 IP 期间绝不写空</sub>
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

### 1. 复合条件轮换（`composite` · 或 OR / 并 AND）、月费预算接力与 4 步向导
针对阿里云国际站小额月费控费（社区常参考的 `< $0.50 USD` 账单截尾参考线）及多账号按流量/时长/预算灵活轮值的需求，提供 `composite` 与 `budget` 编排模式及 4 步可视化向导（内置 5 大场景模板）：
- **老配置 100% 零侵入**：向导永远只创建全新独立编排组，绝不改动或覆盖您已经配置好的旧轮换组、单机保活与 DNS 绑定；已加入活跃编排组的实例自动加锁防止冲突。
- **复合条件轮换（`composite` · 或 OR / 并 AND）**：支持按 **「本月流量红线 N GB」**、**「本轮连续值班时长（天/小时无缝换算，上限 31 天 / 744 小时）」** 与 **「单号月费红线」** 自由勾选组合，可选 **「满足任一即省钱停机轮换（或 · OR）」** 或 **「全部勾选同时满足才轮换（并 · AND）」**；全员触及月度硬红线时支持全组省钱停机保护或保留余量最充裕节点继续服役。
- **双控费策略（`budget`）**：
  - **接力控费（`relay`，推荐）**：推荐单号红线设为 `0.40–0.45 USD`（预留 1–3 小时 BSS 出账延迟缓冲），当前值班账号接近红线时自动拉起下一台健康备用节点、完成 DNS 平滑切换并将下班实例按 `StopCharging` 省钱停机。
  - **费用均摊（`equalize`）**：按整点间隔比较各账号当月有效账单，超过最小差值自动切至消费最低的账号，让多号开销保持均衡。
- **高精度账单融合与防误判**：同阿里云主账号自动去重；支持开启**保守模式（含在途未出账估算）**；账单总览以四位小数精准呈现折前金额、优惠、官方截尾抹零（`RoundDownDiscount`）与产品构成；全员达到红线时可自选「全员停机严格锁预算」或「保留消费最低一台保业务」，次月 1 日（北京时间）自动重置。

### 2. 云端隐形扣费体检与一键安全清理
停机后依然莫名扣费，往往源于遗留的按小时占压资源。在「账号与费用 → 云端隐形扣费体检」中可一键全账号扫描：
- 自动识别 **闲置未绑定 EIP**、**未挂载独立云盘（Available）**、**非镜像超期孤儿快照** 以及 **处于 `KeepCharging` 普通停机仍在扣费的 ECS 实例**，按币种（USD / CNY）估算潜在月损。
- 清理前强制校验**地域归属、删除保护状态、换 EIP 保留回退锁**，并要求二次明确确认，彻底避免误删业务资产。

### 3. 周期性业务探活（TCP / HTTP / HTTPS）与自动故障转移
- 每个多机编排组均可开启周期性业务探活，支持 **TCP 端口连通** 或 **HTTP / HTTPS 状态码校验**（自定义端口与路径，内置公网 IPv4 SSRF 安全防护，拒绝探测私网 / 回环 / 元数据地址）。
- 实时记录最近探测延迟与状态，达到连续失败阈值时自动触发告警并无缝故障转移至健康备机，同时同步刷新全部关联域名解析。

### 4. 阿里云双站深度运维矩阵、实时防超额与 Plan A 只读版本检测（v3 新增）
全面覆盖阿里云中国站（CNY，中国内地 20 GB 免费 CDT 池且无 `$0.50` 抹零）与国际站（USD，非中国内地 200 GB 免费 CDT 池）日常高频实操与风控，**所有云端接口均按官方 OpenAPI 实测核验**：
- **15 秒纯 POSIX 本地探针 + 6 秒双证快确 & 临近阈值自动限速缓冲**：
  - 本地探针升级至 **15 秒高频上报**，单次触发超限时自动发起 **6 秒间隔双证快确（`fast_confirm`）**，显著压缩高速突发流量窗口。
  - 新增**默认关闭（Opt-In）的临近阈值自动限速缓冲**：默认触发线 **85% → 降速至 50 Mbps**（须低于熔断阈值，例如 1000 Mbps → 50 Mbps 可将最后剩余流量缓冲时间拉长约 20 倍），自动跳过**共享带宽包**与**固定带宽实例**；次月 1 日（北京时间 UTC+8）自动恢复原带宽，亦支持在实例详情**一键手动恢复**。
- **Plan A 只读 GHCR 容器版本检测 & 部署感知无损升级引导**：
  - 严守**单容器零特权**底线：**不挂载 `docker.sock`、不内置在线更新器**；仅只读查询 GHCR OCI Registry v2 镜像摘要与 GitHub Actions 构建记录，发现新镜像时在「设置 / 关于」亮起红点并支持一键直达 [GHCR 容器镜像页](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)。
  - 自动探测 **7 种部署模式**（`docker_compose`、`deploy_script`、`docker_run`、`podman`、`kubernetes`、`systemd`、`source`）及**持久化数据卷挂载状态**（若检测到临时存储会主动警告），一键生成对应环境的无损升级命令（离线 / 内网主机可设 `ECS_DISABLE_RELEASE_CHECK=1` 关闭）。
- **实例本地改名 / 色标 / 多标签 / 运维便签、多号分组与批量调带宽**：无需云端写权限即可在面板本地为实例设置别名（支持中文/Emoji，绝不被云端同步覆盖，亦可选同步云端名称）、8 色视觉色标、最多 8 个自定义标签与 300 字运维便签；列表、卡片与编排视图全局展示彩色**账号区分胶囊**，支持**按账号一键分组**、按标签筛选、**批量打标签/设色标**、**批量调带宽（`modify_bandwidth`）**、快捷改账号备注色标（免重填 AccessKey）、**一键复制 `ssh root@IP`**，以及账号 / DNS 记录 / 编排组用途备注（隐私打码模式自动隐藏）。
- **卡券 / 资源包 / 包年包月到期看板与系统运维预警**：统一汇总代金券（含试用金）余量、生效资源包额度与 14 天内到期包年包月 ECS，自动推送 `14/7/3` 天到期与 `<10%` 余量预警；周期轮询 `DescribeInstanceHistoryEvents`，主动预警硬件故障、计划重启与抢占回收事件。
- **建机前实时询价与抢占低价雷达**：创建实例前直连 `DescribePrice` 精准测算折后实付价；一键扫描区域多可用区近 1 小时 `DescribeSpotPriceHistory` 现价并自动优先最便宜有库存可用区重建。
- **安全组快捷放行、JIT 临时端口与家庭 DDNS 白名单**：支持一键放行本机公网 IP、设置 `1h / 3h / 24h` 到期自动撤销（JIT）、绑定家庭 DDNS 域名每 5 分钟自动更新白名单，并自动标红高危 `0.0.0.0/0` 端口。
- **ECS 高频运维箱与云助手严格白名单（默认关闭）**：面板内一站式完成改名、POST 安全重置密码、释放保护开关、按量定时自动释放、自动过期防失误临时快照（含系统盘回滚 / 按架构安全重装）；另提供**默认关闭**的阿里云云助手（Cloud Assistant）通道，手动开启后仅允许执行 3 项内置只读/探针白名单模板（免 SSH 安装/卸载 15s 探针、只读主机体检），绝不接受任意 Shell 输入。
- **轻量主机遥测与全链路提效工具**：实例详情内置 CPU / 内存 / 磁盘 / 负载看板（优先读取本地 15s 探针 `/proc` 零 API 成本，缺失时补采 CMS `DescribeMetricLast`）；支持**月费接力时间轴干跑推演**、**全账号批量权限体检**、**DoH 双通道 DNS 生效核验（AliDNS + Cloudflare）**、**一键单点复制域名 / 解析 IP（隐私打码模式自动防复制）**、**备份 `.ecsbkp` 恢复前预检与 SHA-256 防篡改校验**、**账单日消费环比突增预警**、**告警风暴合并去重**，以及**换 EIP 后端口自动验活（TCP/HTTP）与探针离线告警/校准**。

### 5. 十二套视觉主题、统一像素锁定顶栏、专属打码肌理与全局小埋图标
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
| **09** | **翠竹林风（新增）** | `Nordic Sage` | 京都翠竹宣纸质感、翡翠叶脉线条与雪松温润配色 |
| **10** | **深海潮汐（新增）** | `Abyssal Tide` | 马里亚纳渊蓝、声呐波纹动效与高可读生物荧光青 |
| **11** | **樱雾和纸** | `Washi Sakura` | 京都越前和纸肌理、月影樱瓣深色主视觉与金箔漆器点缀 |
| **12** | **Shadcn UI（社区 PR #2 · [`@AiLi1337`](https://github.com/AiLi1337)）** | `Neutral Zinc` | 经典 Shadcn/ui Neutral/Zinc 中性灰阶、1px 精细边框、Lucide 线性图标与双环焦点交互 |

---

## 核心功能全景

| 模块分类 | 核心能力说明 |
| :--- | :--- |
| **三口径流量监测 & POSIX 探针** | 融合 **CDT 账号官方账单口径** + **CMS 实例混合窗口（3600s + 60s）** + **15 秒纯 POSIX 本地探针 + 超限 6 秒双证快确**（`#!/bin/sh` 零 Bash 依赖，兼容 Debian / Ubuntu / Alpine / RHEL；自动分池识别中国内地 20 GB / 非中国内地 200 GB 免费 CDT 配额，自动配置 `vnstat` 1 分钟落盘与北京时间自然月对齐，支持独立 EIP 出站与共享带宽包 `max(rx, tx)` 口径切换、初始偏移校准、峰值账本防重置与异常尖峰护栏）。 |
| **多级熔断、自动限速 & 智能节省停机** | 支持 **停机并通知**、**不断电软熔断（解绑 EIP / 独占安全组拦截出站）**、**仅告警**，以及 **临近阈值自动限速缓冲**（默认关闭，默认 85% 触发降速至 50 Mbps，自动跳过共享带宽包与固定带宽实例，次月 1 日 UTC+8 自动恢复或手动一键恢复）；支持全局及实例级独立设置 `StopCharging`（节省停机）或 `KeepCharging`，不支持节省停机时自动回退普通停机并显示「停机仍计费」提醒，网络超时绝不盲目重放。 |
| **4 步向导无损更换 EIP** | 先读取云端 **12 项配置**（`BGP`/`BGP_PRO` 线路、计费方式、独立基准带宽、资源组、删除保护、共享带宽包 `CommonBandwidthPackage`）生成签名核对单；新 EIP 绑定后自动加入原共享带宽包并同步全部关联 DNS；支持 **先保留旧 IP（可一键无损回退或确认后释放）** 与 **换完立即释放**，断点可续。 |
| **联合换班 & 整点流量均衡** | **联合换班（Shift）**：支持一日一轮 `00:00–24:00` 时刻表、一月一轮 `1–31` 日排班（可叠加每日运行窗）与固定小时轮换，支持一键平摊、空档期全组停机待命、连续 3 次且超 180 秒启动卡死自动顺延接替。<br>**流量均衡（Balance）**：支持 `1/3/6/12/24` 小时整点网格评估、「立即均衡」及每成员下班策略（`keep` 只停不拉 / `stop` 自动停机），启停过渡期每 10 秒快轮询收敛。 |
| **单机保活 & 运行窗口** | 按单台实例独立设置每日时间窗口（支持 `24:00` 与跨零点如 `20:00–06:00`）和每月日期窗口（`1–31` 日，小月自动对齐月末）的交集运行；窗口外静默停机不误报异常告警，入编排组自动让位防互搏。 |
| **实例本地标注 & 多号分组提效** | 支持 **实例本地改名（免云端写权限、不被同步覆盖）**、8 色视觉色标、最多 8 个自定义标签、运维便签与 **批量打标签/设色标**；全局展示彩色 **账号胶囊（点击直达筛选）** 与 **按账号一键分组**，支持 **一键复制 `ssh root@IP`**，以及账号 / DNS 记录 / 编排组用途备注（打码自动隐藏）。 |
| **复合条件轮换（或 OR / 并 AND）** | 自由组合 **流量红线 N GB / 连续值班 N 天（天/小时无缝换算，≤ 744h）/ 单号月费红线**，支持 **「满足任一即省钱停机轮换（或 OR）」** 与 **「全部同时满足才轮换（并 AND）」**，全员达月度红线可选全组省钱停机或保余量最充裕节点，内置向导第 5 场景模板。 |
| **月费预算接力 & 一键向导** | 多号月费预算接力（`budget` 模式）与 4 步一键轮换向导（100% 不修改既有老编排组）：支持国际站 `0.50 USD` 参考线接力控费（`relay`）与多号费用均摊（`equalize`）、同阿里云主账号账单去重、在途未出账估算、官方截尾抹零（`RoundDownDiscount`）与产品构成展示、全员达红线停机/保业务兜底、次月 1 日自动重置，以及总池剩余流量与覆盖天数预测。 |
| **周期探活 & 隐形扣费体检** | **周期性业务探活（TCP/HTTP/HTTPS）**：自定义端口 / 路径、延迟追踪与连续失败自动告警或故障转移（内置公网 IPv4 SSRF 防护）。<br>**隐形扣费体检与安全清理**：一键扫描闲置未绑定 EIP、未挂载云盘、超期孤儿快照及普通停机仍计费（`KeepCharging`）实例，清理前强制校验地域、删除保护与换 IP 保留锁。 |
| **显式多域名 DNS 绑定 & DoH 核验** | 支持 **Cloudflare / 阿里云 DNS / 腾讯云 DNSPod / 华为云 DNS**（含只读一键连通性验证）；多条子域名或根域名 `@` 可绑定至任意单机或编排组，支持拖拽排序、**一键单点复制域名与解析 IP**（隐私打码模式自动拦截复制）及 **AliDNS + Cloudflare DoH 双通道生效核验**；停机、空档或换 IP 过渡期间自动保持原有效解析，绝不写入空记录。 |
| **安全组 JIT / ECS 高频运维 / 云助手** | **安全组快捷放行**：一键放行本机 IP、1–24h 临时端口自动撤销（JIT）、家庭 DDNS 每 5 分钟动态白名单与高危 `0.0.0.0/0` 端口标红。<br>**ECS 运维箱**：改名、POST 重置密码、释放保护、按量定时自动释放、自动过期防失误临时快照 / 回滚、按 CPU 架构安全重装系统；支持**默认关闭的云助手严格白名单**（仅内置免 SSH 装/卸探针与只读体检）。 |
| **卡券/资源包、实时询价与主机遥测** | 汇总 **代金券（试用金）/ 资源包 / 包年包月到期看板** 与 `DescribeInstanceHistoryEvents` 计划运维预警；建机前 **实时询价（`DescribePrice`）** 与 **抢占低价多可用区雷达（`DescribeSpotPriceHistory`）**；轻量 **CPU/内存/磁盘遥测**（本地探针 `/proc` 优先，缺失回退 CMS）、**账单日消费环比突增预警** 与 **全账号一键批量权限体检**。 |
| **批量操作 & 抢占式多规格兜底** | 实例支持列表 / 卡片多选 **批量开机 / 省钱停机 / 重启 / 批量调带宽（`modify_bandwidth`）/ 停机偏好 / 维护接管**，以及一键导出 `SSH Config` 与 `CSV`。<br>抢占式（Spot）重建模板支持 **备选规格（`FallbackInstanceTypes`）与跨可用区按实时低价雷达自动降级兜底**，同区复用并自动回收未用网络资源。 |
| **Plan A 只读版本检测 & 升级引导** | 严守单容器零特权（不挂载 `docker.sock`、无在线更新器）；只读检测 GHCR 容器镜像摘要并在「设置 / 关于」红点提示、直达 GHCR 镜像页；自动识别 **7 种部署模式**（`docker_compose` / `deploy_script` / `docker_run` / `podman` / `kubernetes` / `systemd` / `source`）与数据卷持久化状态，生成对应无损升级命令（支持 `ECS_DISABLE_RELEASE_CHECK=1` 关闭）。 |
| **费用中心（BSS）与预算风控** | 支持中国站（CNY）与国际站（USD）余额查询、月度消费、目录折前 / 优惠 / 官方抹零 / 已付待付总览、近 7/14/30 天账单明细、同主账号多密钥自动去重、余额低告警、月度预算上限、日消费突增预警与月费接力时间轴干跑推演。 |
| **免打扰通知、Passkey & TG Bot** | 支持 **SMTP 邮件**、**Telegram 双向控机 Bot**（支持 `/rotations`、`/billing` 与内联换班 / 预算评估 / 解除软熔断 / 探针校准）、**独立 Bark 推送**、**企业微信 / 钉钉 / 飞书 / Server酱 Webhook**、**告警风暴合并去重（紧急优先）** 与 **夜间免打扰时段**；支持 **多设备 Passkey**、分级 API Key 及 **Argon2id + SecretBox 加密备份（恢复前体检 + SHA-256 摘要校验）**。 |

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

### 平滑升级、重置密码与彻底卸载重装

```bash
# 无损升级（自动迁移 SQLite 表结构，保留全部账号、历史流量、编排组与加密凭据）
docker compose pull && docker compose up -d

# 忘记管理员密码时在宿主机重置（不丢失数据，需以容器内 ecs-controller 用户执行）
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password

# 彻底删除容器并清空数据卷重装（解决 docker rm 后仍保留旧数据的问题）
docker compose down -v
# 若仓库目录下曾有旧 ./data/data.sqlite 需一并清理，避免空卷启动时自动迁移：
# rm -rf ./data/data.sqlite ./data/.secret_encryption.key

# 存活与巡检就绪检查（可接入 Uptime Kuma 等监控）
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
```

---

## 阿里云 RAM 子账号权限配置（可直接复制）

强烈建议**不要使用阿里云主账号 AccessKey**，请前往阿里云控制台创建专用 RAM 子账号并按需授予最小权限：

1. 登录 [阿里云 RAM 访问控制控制台](https://ram.console.aliyun.com/)（国际站同样适用）。
2. 进入 **权限管理 → 权限策略 → 创建权限策略 → 脚本编辑**，复制下方对应 JSON 粘贴保存（例如命名为 `CDTECSControllerPolicy`）。
3. 进入 **身份管理 → 用户 → 创建用户**，勾选 **使用永久 AccessKey 访问**，保存生成的 `AccessKey ID` 与 `AccessKey Secret`。
4. 为该 RAM 用户点击 **添加权限**，勾选刚刚创建的自定义策略 `CDTECSControllerPolicy` 即可在面板中添加并点击「开始检测」验证权限。

### 方案 A：全功能推荐版自定义策略 JSON（直接复制）

> 适用场景：完整使用 **流量监控、自动关机 / 开机保活、联合换班、月费预算接力、隐形扣费体检与清理、4 步无损换 EIP（含共享带宽包自动出入包）、不断电软熔断、在线改带宽、Web VNC、Spot 实例创建 / 多规格兜底重建、BSS 余额与账单明细** 全部功能。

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
        "cdt:GetCdtService"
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
| `AliyunECSFullAccess` | **必选** | 查询实例、自动关机熔断、开机保活、换班、安全组熔断、创建 / 释放实例 |
| `AliyunCloudMonitorReadOnlyAccess` | **必选** | 读取云监控 CMS 实例公网出站速率与累计流量 |
| `AliyunCDTReadOnlyAccess` | **必选** | 读取云数据传输 CDT 官方月度流量账本 |
| `AliyunVPCReadOnlyAccess` | **必选**（若已勾 `AliyunVPCFullAccess` 可省） | 查询实例绑定的弹性公网 IP 与共享带宽包属性 |
| `AliyunEIPFullAccess` | 按需（换 IP 必选） | 一键无损更换 EIP、解绑 EIP 软熔断、在线调整 EIP 带宽 |
| `AliyunVPCFullAccess` | 按需（共享带宽包出入包 / 建机必选） | 将新 EIP 自动移入 / 移出共享带宽包（`CommonBandwidthPackage`）、自动创建 VPC / 交换机 |
| `AliyunBSSReadOnlyAccess` | 按需（查账单 / 预算接力必选） | 查询账户余额、月度消费概览与近 7/14/30 天实例账单明细 |
| `AliyunDNSFullAccess` | 按需（仅使用阿里云 DNS 时可选） | 若「域名解析」服务商选择阿里云云解析 DNS 且共用同一把密钥时勾选 |

</details>

<details>
<summary><b>v3 可选扩展权限包（按最小权限分三层按需追加，无需全部授予）</b></summary>
<br />

- **第 1 层 · 只读增强权限**（卡券/资源包看板、实时询价、抢占低价雷达、系统运维事件、CMS 最新指标）：
  - `bssapi:QueryCashCoupons`、`bssopenapi:QueryCashCoupons`、`bssapi:QueryResourcePackageInstances`、`bssopenapi:QueryResourcePackageInstances`
  - `ecs:DescribePrice`、`ecs:DescribeSpotPriceHistory`、`ecs:DescribeInstanceHistoryEvents`
  - `cms:DescribeMetricLast`
- **第 2 层 · 安全组 JIT 与实例高频运维权限**（仅需在面板快捷管理安全组 / 改名重置密码 / 定时释放 / 防失误快照回滚 / 重装系统时追加）：
  - `ecs:RevokeSecurityGroup`、`ecs:ModifyInstanceAttribute`、`ecs:ModifyInstanceAutoReleaseTime`
  - `ecs:CreateSnapshot`、`ecs:ResetDisk`、`ecs:ReplaceSystemDisk`
- **第 3 层 · 云助手免 SSH 独立 Opt-In 权限（高权限提示，默认关闭且无需授予）**：
  - `ecs:DescribeCloudAssistantStatus`、`ecs:RunCommand`、`ecs:DescribeInvocationResults`
  - ⚠️ **安全提示**：`ecs:RunCommand` 属于高权限接口，仅建议在确需免 SSH 安装探针或只读体检时单独授予；面板后端默认关闭云助手且严格锁死 3 项内置白名单模板，不接受任意命令行参数。

</details>

---

## 使用与判读要点

- **流量池独立保护逻辑（中国内地 20 GB vs 非中国内地 / 国际站 200 GB）**
  - 首页总用量仅作汇总展示；每个流量池独立按 `本池有效用量 ≥ 本池配额 × 熔断百分比` 判定（如非中国内地 `200 GB × 95% = 190 GB`，中国内地 `20 GB × 95% = 19 GB`）。通过 `sts:GetCallerIdentity` 识别同主账号指纹（仅存脱敏指纹），自动拆分为 **中国内地 20 GB 免费 CDT 池（CNY 计费，无 `$0.50` 抹零）** 与 **非中国内地 / 国际站 200 GB 免费 CDT 池（USD 计费）**；同一主账号下若使用多把 RAM 密钥，可在账号组填写相同的「共享池名称」合并计池，不同阿里云账号切勿合并。
  - **物理非零超额边界说明**：有效用量取本月 **CDT 官方值**、**池内去重 CMS 累计值** 与 **在线 15 秒本地探针值** 中的最大值，并在超限时执行 **6 秒间隔双证快确** 过滤孤立尖峰；由于阿里云 CDT 无原生硬限额且云端采样存在客观延迟，即使启用 15 秒探针与自动限速缓冲，**仍无法在物理上承诺极端高带宽持续突发下绝对零超额**。建议 `≤ 200 Mbps` 带宽预留 `90%–95%` 余量，`500–1000 Mbps` 高速带宽建议设置 `85%–88%` 阈值并开启 **15 秒本地探针 + 临近阈值自动限速缓冲**。
- **临近阈值自动限速缓冲（默认关闭）**
  - 在系统设置中可按需启用（默认关闭；默认 `85%` 触发临时降速至 `50 Mbps`，触发比例必须严格低于熔断阈值）。该机制仅作用于支持在线调速的独立公网 / 独立 EIP 实例，**自动跳过共享带宽包与固定带宽实例**；次月 1 日（北京时间 UTC+8）账单周期重置时**自动恢复原带宽**，也可在实例详情中**一键手动恢复**。
- **国际站 `$0.50 USD` 小额月费抹零不保证声明与预算接力说明**
  - **重要免责声明**：阿里云账单抹零（`RoundDownDiscount`）属于云厂商动态账务策略，**本面板不保证任何账号必然触发 `$0.50 USD` 或任何额度的账单抹零**，且**中国内地（CNY）账号不存在 `$0.50` 抹零机制**。本功能的核心价值在于**将单号月消费尽量控制在您设定的预算红线内并自动多号接力**；建议配合 `0.40–0.45 USD` 阈值、保守模式（含未出账在途估算）、`StopCharging` 节省停机与月底隐形扣费体检，兼顾控费精度与业务连续性。
- **15 秒纯 POSIX 本地探针与共享带宽口径**
  - 在「实例 → 详情 → 本地流量探针」可一键生成安装与卸载命令（默认 **15 秒周期上报 + 超限 6 秒双证快确**）。若控制台部署在反向代理子路径下，可在「设置 → 采集与费用」填写「面板公网访问地址（`public_url`）」自动生成准确安装命令。
  - 普通独立 EIP 默认选择 **独立 EIP（仅计出站 `tx`）**；加入阿里云共享带宽包的实例可切换为 **共享带宽包（`max(rx, tx)` 双向取大）**，安装脚本支持交互式读取面板当前云端流量作为月中初始校准偏移。
- **Plan A 只读 GHCR 版本检测与安全边界**
  - 本项目坚持单容器零特权，**绝不挂载 `docker.sock`、绝不执行容器内自更新**；「设置 → 关于」仅以只读方式检测 GHCR 官方新镜像并在有更新时提供红点提示与直达镜像页链接，自动识别 7 种常见部署环境与数据卷持久化状态（若未挂载持久卷将发出数据丢失警告）。离线或严格内网环境可设置 `ECS_DISABLE_RELEASE_CHECK=1` 完全关闭检测。
- **4 步无损换 IP 与多域名 DNS 保护**
  - 仅绑定独立弹性公网 IP（按量付费 `PostPaid`）的实例支持一键换 IP（实例固定公网 IP 或包年包月 EIP 会自动拦截提示）。推荐选择 **「先保留旧 IP」**，新 IP 绑定、自动加入原共享带宽包并同步关联域名后，测试满意再点「释放旧 IP」，不满意可一键无损回退原 IP（注意保留未绑定的空置 EIP 期间阿里云会收取少量占压费，测试完请及时释放）。
- **一键打码与安全备份**
  - 右上角「一键打码」使用晶砂 / 主题专属 SVG 图案遮盖所有 IP、密钥编号、实例 ID、域名、升级命令与备注，适合社区截图交流（截图前仍请留意浏览器地址栏）。
  - 「设置 → 外观与备份」支持导出 Argon2id + SecretBox 加密 `.ecsbkp` 备份文件，以及定时上传至 S3 / WebDAV；跨服务器导入恢复时会自动使用新实例主密钥重加密全部凭据。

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

## 开发与回归验证

```bash
# Go 静态检查与竞态单测（8 个核心包全量通过）
go vet ./...
go test -race -count=1 ./...

# 前端逻辑、12 套主题视觉合约、全局小埋图标与隐私遮罩单测（129 项全量通过）
node --test tests/*.cjs

# 多视口无头浏览器隐私泄露与响应式布局测试（需安装 playwright-core 与本地 Chrome）
node tests/browser/privacy.cjs
```

---

## 源码署名与第三方开源组件致谢

本项目在开发与演进过程中使用了以下上游开源项目的源码 / 设计及第三方开源库，谨向所有原作者与社区贡献者致谢：

### 1. 上游核心项目署名

| 项目仓库 | 原作者与贡献者 | 开源协议 | 源码与特性溯源说明 |
| :--- | :--- | :--- | :--- |
| [`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)（`main`） | **青柠**（NodeSeek `@qning` / [`@wang4386`](https://github.com/wang4386)）、[`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy) | MIT | 初代单机 Go + SQLite 阿里云 CDT 流量监控与 ECS 自动化控制底座（NodeSeek 站内首个 CDT 面板），奠定同账号流量池共享去重、`KeepCharging`/`StopCharging` 停机策略、CNY/USD 账单余额缓存、分级 API Key、WebDAV/S3 加密备份与多渠道通知基础架构 |
| [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller)（`main`） | [`@Kori1c`](https://github.com/Kori1c)、[`@xixi-zhao`](https://github.com/xixi-zhao) | MIT | 基于 `wang4386/CDT-Monitor` 演进扩展 CMS + CDT 双口径校验、ECS 实例向导创建与托管 EIP 更换、Passkey 登录、费用明细六位精度对齐、日志交互动效与一键晶砂隐私打码设计 |
| [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management)（`main`） | [`@BeacherZ`](https://github.com/BeacherZ)、[`@PyGuy2`](https://github.com/PyGuy2) | MIT | 4 步向导无损更换 EIP（含共享带宽包入组与旧 IP 保留回退）、联合换班（`0–24h` 时刻表 / `1–31` 日轮值 / 空档停机 / 启动故障顺延）、整点流量均衡、单机保活运行窗口、显式多域名 DNS 绑定、`vnStat` 分钟级探针校准与独立 Bark 推送方案 |
| 社区 PR #2 主题贡献 | [`@AiLi1337`](https://github.com/AiLi1337) | MIT | 贡献第 12 套 **Shadcn UI（Neutral Zinc）** 主题配色体系、1px 边框规范与双环焦点交互设计 |

### 2. 内置与引用的第三方开源库署名

| 组件 / 依赖库 | 作者 / 维护组织 | 开源协议 | 用途说明 |
| :--- | :--- | :--- | :--- |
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
