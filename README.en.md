<div align="center">

# CDT-ECS — Alibaba Cloud ECS · SWAS & CDT Smart Traffic Guard & Multi-Node Orchestrator

**4-Tier Official Live FX · Dual-Stack IPv6 & AAAA DDNS · SWAS Unified Control · CDT Self-Check & Trap Audit · Scheduled Bandwidth & Daily Cost Guard · Interactive RAM Policy Generator · 12 Themes**

<p>
  <a href="README.MD">🇨🇳 简体中文</a> &nbsp;|&nbsp;
  <b>🇺🇸 English</b> &nbsp;|&nbsp;
  <a href="README.ja.md">🇯🇵 日本語</a>
</p>

[![Docker Image](https://img.shields.io/badge/GHCR-ghcr.io%2Fclawpai%2Fcdt--ecs-0ea5e9?style=for-the-badge&logo=docker&logoColor=white)](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)
[![Platform](https://img.shields.io/badge/Arch-linux%2Famd64%20%7C%20linux%2Farm64-10b981?style=for-the-badge&logo=linux&logoColor=white)](https://github.com/clawpai/CDT-ecs/actions)
[![Stack](https://img.shields.io/badge/Go%201.26%20%2B%20SQLite%20%2B%20Vue%203-f59e0b?style=for-the-badge&logo=go&logoColor=white)](#full-feature-matrix)
[![Themes](https://img.shields.io/badge/Themes-12%20Studio%20Styles-ec4899?style=for-the-badge)](#7-unified-pixel-locked-topbar-12-distinct-themes-bespoke-privacy-mosaics--global-umaru-logo)
[![Prometheus](https://img.shields.io/badge/Prometheus-%2Fmetrics-e6522c?style=for-the-badge&logo=prometheus&logoColor=white)](#4-costtraffic-guard-upgrades-telegram-inline-controls-batch-import-sanitized-diagnostics--prometheus-metrics)
[![License](https://img.shields.io/badge/License-MIT-8b5cf6?style=for-the-badge)](LICENSE)

<p>
  <a href="#live-screenshots--12-theme-studio">Screenshots</a> ·
  <a href="#whats-new-in-v4">What's New (v4)</a> ·
  <a href="#full-feature-matrix">Features</a> ·
  <a href="#quick-deploy--upgrade">Quick Deploy</a> ·
  <a href="#alibaba-cloud-ram-least-privilege-policies">RAM Policies</a> ·
  <a href="#usage--interpretation-disclaimers">Disclaimers</a> ·
  <a href="#environment-variables">Env Vars</a> ·
  <a href="#upstream-credits--open-source-attributions">Credits</a>
</p>

</div>

---

> ### Overview
> **CDT-ECS** is a **single-container, zero-external-dependency, self-hosted operations console** purpose-built for Alibaba Cloud Pay-As-You-Go / Spot **ECS**, **Simple Application Server (SWAS)**, and **Cloud Data Transfer (CDT)** free/tiered traffic pools.
>
> Powered by **pure static Go 1.26 (`CGO_ENABLED=0`) + embedded SQLite + Vue 3 + ECharts**, it runs with just tens of megabytes of RAM and stays **compatible with existing SQLite volumes and legacy rotation configurations**. From protecting **China Mainland 20 GB (CNY, no round-down)** and **Non-Mainland / International 200 GB (USD)** free CDT pools to 4-tier official live FX conversions, dual-stack IPv6 & `AAAA`/`BOTH` DDNS sync, SWAS monthly traffic-package auto-stop guards, ECS lifecycle OpenAPI extensions, multi-account International monthly budget relays, 4-step lossless EIP swaps, and hidden cost & traffic-trap audits — everything runs inside one cohesive, multi-theme console.

<table>
  <tr>
    <td width="50%" valign="top">
      <h4>💱 4-Tier Official Live FX · Dual-Stack IPv6 &amp; AAAA DDNS</h4>
      Priority live FX chain (<b>CFETS → ECB → Frankfurter → ExchangeRate-API</b>) with site-wide <code>USD</code>/<code>CNY</code> codes &amp; live conversions; auto-discovers primary ENI <b>IPv6</b> with privacy masking and supports <b><code>A</code> / <code>AAAA</code> / <code>BOTH</code></b> across all 4 DNS providers plus dual-resolver DoH <code>AAAA</code> verification.
    </td>
    <td width="50%" valign="top">
      <h4>🌐 CDT Activation Check · SWAS Unified Control &amp; Trap Audit</h4>
      One-click <b>CDT status self-check/activation</b>, per-region GB traffic breakdown &amp; high-cost trap audit for <b>Non-CDT <code>PayByTraffic</code></b> and <b><code>PayByBandwidth</code></b> instances; adds unified <b>Alibaba Cloud SWAS</b> sub-view with monthly traffic-package auto-stop guard, power controls &amp; firewall rules.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🛡️ Tri-Source Guard · Custom Reset Day · Cost &amp; Bandwidth Tiers</h4>
      Combines <b>CDT Ledger + CMS Hybrid Windows + 15s POSIX Probes + 6s Fast-Confirm</b>; adds <b>custom traffic cycle reset day (1–28)</b>, <b>daily cost spike auto-throttle (5 Mbps) / <code>StopCharging</code> guard</b>, <b>time-of-day scheduled bandwidth tiers</b>, and Composite OR/AND &amp; Budget Relay rotation.
    </td>
    <td width="50%" valign="top">
      <h4>⚙️ ECS Lifecycle OpenAPIs · RAM Policy Generator &amp; Stock Radar</h4>
      Supports Pay-As-You-Go <b>Spec Resize</b>, <b>Online/Offline Disk Resize</b>, <b>SSH KeyPairs</b> (one-time PEM never logged) &amp; <b>Custom Images / Cross-Region Copy</b>; built-in <b>modular RAM Policy JSON Generator</b>, 180-day AK age audit &amp; <b>Spot / Hot Stock &amp; Price Active Radar subscriptions</b>.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🤖 TG Inline Controls · Batch Import · Diagnostics &amp; Prometheus</h4>
      Telegram Bot adds interactive <b><code>/status</code> &amp; <code>/fx</code> inline keyboards</b> with two-step token-confirmed Stop / EIP Swap; adds <b>CSV/JSON batch account import</b>, <b>strictly allowlisted sanitized diagnostics export</b> &amp; Bearer-authenticated, anonymized <b>Prometheus <code>/metrics</code></b>.
    </td>
    <td width="50%" valign="top">
      <h4>🎨 Unified Pixel-Locked Topbar · 12 Themes &amp; Plan A Release Check</h4>
      Led by the default <b>Cozy Warm (Umaru)</b> theme, including the 12th <b>Shadcn UI</b> theme contributed by <a href="https://github.com/AiLi1337">@AiLi1337</a> (PR #2); 0px-shift pixel-locked topbar across 12 themes × 6 tabs, 11 bespoke SVG privacy mosaics, 16 Umaru avatars &amp; zero-privilege <b>Plan A GHCR release check</b>.
    </td>
  </tr>
</table>

> **Open-Source Lineage & Attribution (Fork Notice)**
> - **Original Foundation**: Traces back to **[`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)** (the pioneering Alibaba Cloud CDT traffic monitor & ECS automation console on NodeSeek) — created by **Qingning / 青柠** (NodeSeek `@qning` / GitHub [`@wang4386`](https://github.com/wang4386)), with contributors [`@xiamiyu123`](https://github.com/xiamiyu123), [`@260yinpan`](https://github.com/260yinpan), [`@GGBondHere`](https://github.com/GGBondHere), [`@imengying`](https://github.com/imengying), and [`@kfqkfy`](https://github.com/kfqkfy). v4 also referenced its CDT traffic-guard concepts and IPv6 network interface discovery inspirations.
> - **Direct Fork Branch**: Forked directly from **`main` of [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller)** (evolved from `wang4386/CDT-Monitor`) — authored by [`@Kori1c`](https://github.com/Kori1c) and contributor [`@xixi-zhao`](https://github.com/xixi-zhao), preserving its single-binary Go + SQLite core, dual-source verification model, high-precision billing alignment, and one-click crystal-sand privacy masking.
> - **Multi-Node Orchestration Integration**: Deeply integrates core innovations from **`main` of [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management)** — authored by [`@BeacherZ`](https://github.com/BeacherZ) and contributor [`@PyGuy2`](https://github.com/PyGuy2) (4-step lossless EIP replacement with Shared Bandwidth Package re-enrollment, daily/monthly shift schedules with idle gap shutdown, single-node keep-alive windows, explicit multi-domain DNS bindings, pure POSIX probes, and standalone Bark notifications).
> - **Community Theme Contribution**: Special thanks to [`@AiLi1337`](https://github.com/AiLi1337) for contributing the 12th **Shadcn UI (Neutral Zinc)** theme design via PR #2.
> - [Alibaba Cloud OpenAPI](https://next.api.aliyun.com/) and the [official SDKs](https://github.com/alibabacloud-go) inform the contract checks. Of 89 RAM actions, 79 match published authorization rows, 4 use CDT event and policy references, and 6 are compatibility entries. Tests use simulated responses.
> - **Consolidation & Security Hardening**: [`@clawpai`](https://github.com/clawpai) (see the full [Upstream Credits & Open-Source Attributions](#upstream-credits--open-source-attributions) table below). Sincere gratitude to all three upstream creators (**青柠 `@wang4386`**, **`@Kori1c`**, **`@BeacherZ`**) and every community contributor. This project remains open-source under the [MIT License](LICENSE).

---

### Overview, wallboard and troubleshooting

![Anonymous watch view with synthetic data](image/16-watch-wall.webp)

[Expanded traffic sources and threshold details](image/17-traffic-sources.webp)

- Expand protection status for source readings, pool coverage and last sample times. The dashboard sums the greater valid CMS or probe reading for each instance, then compares the sum with the pool’s CDT ledger. With 146 GB used out of 200 GB at 95%, there are 54 GB left but only 44 GB before the protection threshold.
- Compare pools or open the read-only wallboard. The gauge shows the valid pool with the least headroom or greatest overrun. The chart covers the selected instance history. Time ranges are 24 hours, 7 days and 30 days. Rotation, throttling and traffic stop requests come from retained state, with up to 24 recent events and 5 chart markers. This is a partial history.
- The wallboard requires an admin session and uses anonymous indices. Press Escape or Exit to return. On mobile, drag down from the instance sheet handle or use Close. Reduced motion, the in-app animation switch and privacy mode remain available. Screenshots use synthetic data.
- Check bill dates, access, account site and resource state before adding permissions. A submitted CDT order requires a valid status read before it is shown as active. Diagnostics cache separately by credential for 15 minutes, or one minute on error or pending status. Manual refresh bypasses the cache. Previous-month breakdowns are hidden.
- The security group breaker verifies exclusive use and [checks all attached interfaces](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describenetworkinterfaces). An incomplete list, a missing primary interface or an interface outside the group blocks the change. Details report IPv4 and detected IPv6 rule checks separately. Recovery only revokes newly created rules with matching IDs, descriptions and content. Review legacy states without receipts, unrelated rules, edits and partial dual-stack results in the cloud console before recovery. Pending does not confirm isolation.
- SWAS auto-stop requires an authoritative inventory and a valid current-cycle package in the same poll. Missing data stays historical and may delay protection. A first confirmed absence hides the row, a second archives it. Resyncing the original region can recover its policy. Use `ecs_controller_swas_sample_current` to check sample freshness.

#### Telegram notifications and polling

- For alerts only, keep Telegram enabled under Notifications, turn off **接收 Telegram 控机指令** (receive commands) and save. Existing installations retain command polling by default. After enabling it again, wait a second and send `/status` for fresh buttons. Queued commands and old keyboards are skipped. Group chats require an explicit list of allowed user IDs.
- The client reuses connections and asks [getUpdates](https://core.telegram.org/bots/api#getupdates) to wait 15 seconds. An occasional EOF or TLS handshake timeout triggers backoff at the same offset. A warning appears after three consecutive transient failures, repeats at most every five minutes and clears with a single recovery log. Progress is saved before dispatch. If the process stops during execution, check cloud state before resubmitting.
- For persistent timeouts, check outbound connectivity, the proxy certificate and the reverse proxy read timeout. A test notification verifies sending only. Check the token and proxy path on 401/403/404, another poller or an active webhook on 409. On 429 the client honors [retry_after](https://core.telegram.org/bots/api#responseparameters). Remove tokens and proxy credentials before sharing logs.

## Live Screenshots & 12-Theme Studio

> **Privacy Notice**: Every screenshot below was rendered locally using **RFC 5737 / RFC 2606 documentation addresses** (`203.0.113.x`, `198.51.100.x`, `example.com`) with all image metadata stripped. Zero real cloud credentials, IPs, or personal data are exposed.

### 1. Default Featured Theme (Cozy Warm · Umaru) & 12-Theme Studio Gallery

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/01-dashboard-dark.png" alt="Default Theme: Cozy Warm Umaru Dark Command Deck" />
      <br /><sub><b>Default Theme #1: Cozy Warm (Umaru · Dark)</b> · Independent pool guards, 24h/30d trends &amp; multi-currency summary</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/02-dashboard-masked-light.png" alt="Default Theme: Cozy Warm Umaru Light with Privacy Mask" />
      <br /><sub><b>Default Theme #1: Cozy Warm (Umaru · Light + Privacy Mask)</b> · One-click crystal-sand mask hides all IPs, keys &amp; remarks</sub>
    </td>
  </tr>
</table>

<p align="center">
  <img src="image/08-theme-studio-gallery.webp" alt="12-Theme Visual Studio Gallery" width="96%" />
  <br /><sub>Switch themes from the top bar or browse all twelve scenes in Settings.</sub>
</p>

### 2. Three New Studio Themes & Flagship Capabilities

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/09-theme-botanical-light.webp" alt="Bamboo Grove" />
      <br /><sub><b>Bamboo Grove</b> · A fine-brush painting of a crane, bamboo and red sun</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/10-theme-oceanic-dark.webp" alt="Blue Passage" />
      <br /><sub><b>Blue Passage</b> · Underwater portrait of a humpback whale and calf</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/11-theme-sakura-light.webp" alt="Hanami" />
      <br /><sub><b>Hanami</b> · Woodblock scene with Mount Fuji, cherry blossoms and a torii gate</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/12-budget-relay-rotation.webp" alt="Multi-Account Monthly Budget Relay & Health Probe" />
      <br /><sub><b>Monthly Budget Relay ($0.50 Line)</b> · Deduplicated pool &amp; bill runway forecast, official round-down preview &amp; live probes</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/13-rotation-wizard.webp" alt="4-Step One-Click Rotation & Budget Relay Wizard" />
      <br /><sub><b>4-Step One-Click Rotation Wizard (5 Templates)</b> · Includes Composite OR/AND, Budget Relay, CDT Balance, Shift &amp; HA with zero-disruption protection for legacy groups</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/14-orphan-resource-audit.webp" alt="Hidden Cloud Cost Audit & Guarded Cleanup" />
      <br /><sub><b>Hidden Cloud Cost Audit</b> · Detects idle EIPs, unattached disks, orphan snapshots, KeepCharging stops &amp; Non-CDT / PayByBandwidth traps</sub>
    </td>
  </tr>
</table>

<details>
<summary><b>Click to expand: More Operational Views (Instance Cards / 4-Step EIP Swap / Shift Schedules / Explicit DNS / Bark)</b></summary>
<br />
<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/03-instances-cards.png" alt="Instance Card View" />
      <br /><sub><b>Instance Cards</b> · Ownership badges, bound domains, StopCharging alerts, old-IP rollback &amp; drag-to-sort</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/04-eip-wizard.png" alt="4-Step Lossless EIP Replacement Wizard" />
      <br /><sub><b>4-Step Lossless EIP Wizard</b> · 12-attribute cloud verification, Shared Bandwidth Package re-join &amp; rollback</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/05-rotation-keepalive.png" alt="Shift Timetable & Hourly Traffic Balance" />
      <br /><sub><b>Shift Schedules &amp; Traffic Balance</b> · 24h timetables, 1–31 day calendars, keep/stop off-duty rules &amp; keep-alive</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/06-dns-bindings.png" alt="Explicit Multi-Domain DNS Bindings" />
      <br /><sub><b>Explicit Multi-Domain DNS</b> · Dual-stack A / AAAA / BOTH bindings &amp; DoH verification; never writes empty records during transitions</sub>
    </td>
  </tr>
</table>
<p align="center">
  <img src="image/07-bark-notifications.png" alt="Multi-Channel Notification Matrix & Bark" width="92%" />
  <br /><sub><b>4-Channel Event Matrix &amp; Standalone Bark</b> · SMTP / Telegram / Webhook / Bark routing with quiet hours &amp; critical alert bypass</sub>
</p>
</details>

---

## What's New in v4

### 1. 4-Tier Official Live FX Engine & Dual-Stack IPv6 / `AAAA` & `BOTH` DDNS Sync
- **4-Tier Official Live FX Fallback Engine**: Fetches validated live `USD/CNY` rates in strict priority order: **① CFETS (China Foreign Exchange Trade System `ccpr.json`) → ② ECB (European Central Bank `eurofxref-daily.xml`) → ③ Frankfurter (ECB) → ④ ExchangeRate-API**, guarded by finite range validation (`1 < rate < 20`) and safe 5s HTTP timeouts. Seamlessly auto-upgrades untouched legacy default databases, supports manual rate lock (`fx_manual`), and provides **one-click FX refresh** in both the Web UI and Telegram `/fx`.
- **Full-Site Currency Codes & Live RMB/USD Conversions**: Every monetary readout across dashboards, account balances, monthly bills, budget relay, live price quotes, and spot radar explicitly renders ISO currency codes (`USD` / `CNY`) alongside live dual-currency conversions, rate provenance, and quote date.
- **Dual-Stack IPv6 Discovery & Privacy Masking**: Automatically passes `AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP` when reconciling ECS instances to extract primary ENI `Ipv6Sets`, displaying IPv6 addresses cleanly across instance views with full **Privacy Mask** protection (including copy-blocking when masked).
- **`A` / `AAAA` / `BOTH` DDNS & Dual-Resolver DoH `AAAA` Verification**: All four DNS providers (**Cloudflare, Alibaba Cloud DNS, Tencent Cloud DNSPod, Huawei Cloud DNS**) support `A` (IPv4), `AAAA` (IPv6), and `BOTH` (automatically partitioning mixed public IPs to update both `A` and `AAAA` sets while preserving `TXT`/`CNAME` records). Built-in **AliDNS + Cloudflare DoH propagation verification** now verifies both `A` and `AAAA` records.

### 2. CDT Activation Self-Check, Per-Region Breakdown, Trap Audit & SWAS Unified Control
- CDT diagnostics distinguish active, inactive and unconfirmed states. Status and regional traffic have separate timestamps. An unknown cross-border state is marked separately.
- **Per-Region & Per-Product CDT Traffic Breakdown**: Parses `ListCdtInternetTraffic` `TrafficDetails` and `ProductTrafficDetails` into a descending GiB breakdown by region (distinguishing China Mainland vs Overseas regions) so traffic spikes are isolated instantly.
- **Non-CDT & `PayByBandwidth` High-Cost Traffic Trap Audit**: Integrated directly into the Hidden Cloud Cost Audit and Telegram `/orphans` as read-only diagnostic findings — flagging running `PayByTraffic` public instances on accounts where **CDT is not enabled** (incurring standard high traffic rates with no 200 GB / 20 GB free tier) and running **`PayByBandwidth` (≥ 5 Mbps)** fixed-bandwidth instances (excluded from CDT free pools with steep hourly bandwidth fees).
- SWAS syncs the selected region or each account’s default region with `ListInstances`. `ListInstancesTrafficPackages` reads monthly usage. Managed regions are checked about every ten minutes. Power, reboot, firewall and threshold controls are available.

### 3. ECS Lifecycle OpenAPI Extensions, Interactive RAM Policy Generator & Stock/Spot Radar
- **ECS Lifecycle OpenAPI Extensions**:
  - [ModifyInstanceSpec](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-modifyinstancespec) changes one setting at a time. A pay-as-you-go instance must be stopped for a type change. Its ordinary public bandwidth can be changed while running or stopped, from 0 to 100 Mbps. Zero may interrupt access.
  - [ResizeDisk](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-resizedisk) depends on disk role, class and performance level. Basic system disks support up to 500 GiB, common alternatives up to 2048 GiB and certain ESSD data disks up to 65536 GiB. Verify the partition scheme beyond 2 TiB. Offline resize requires a restart. Extend partitions and filesystems separately.
  - **SSH KeyPair Management**: `DescribeKeyPairs`, `CreateKeyPair` (one-time downloadable PEM `PrivateKeyBody`, **never written to logs**), `ImportKeyPair`, `AttachKeyPair`, and `DetachKeyPair`.
  - **Custom Images & Cross-Region Copy**: `DescribeImages`, `CreateImage`, `CopyImage` (cross-region image copy), and `DeleteImage`.
- **Interactive RAM Minimum-Privilege JSON Generator & 180-Day AK Audit**:
  - The generator, budget wizard and examples share a single action catalog. When you enter a UID or regions, the generator highlights actions that still use all resources.
  - Built-in `ram:ListAccessKeys` (`Ram 2015-05-01`) **AccessKey Age Security Audit** flags keys `≥ 180 days` old for proactive key rotation.
- Stock watches run about every five minutes. Combined alerts match stock and the latest quote from the same zone and instance type in the configured currency. Quotes older than six hours are ignored. Price-only alerts do not imply availability. If [Alibaba Cloud](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeavailableresource) reports only zone availability, stock remains unconfirmed. Stock alerts require a saleable entry for the requested instance type.

### 4. Cost/Traffic Guard Upgrades, Telegram Inline Controls, Batch Import, Sanitized Diagnostics & Prometheus `/metrics`
- **Cost & Traffic Guard Enhancements**:
  - **Custom Traffic Cycle Reset Day (`1–28`, UTC+8)**: Supports standard calendar months (`1` → `YYYY-MM`) or custom billing reset days (`2–28` → `YYYY-MM-DD`, February-safe).
  - [Instance bills](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describeinstancebill) can lag by about 24 hours. Only current-day posted costs in UTC+8 can trigger a throttle or stop. Historical and cached report views do not control instances. Completion is tracked per owner, date, currency, action and instance. Simulations do not consume a live action. Definite failures may retry. Ambiguous results require verification.
  - Manual and scheduled bandwidth changes share validation. The usual public IP limit is 100 Mbps, or 200 for subscription instances billed by bandwidth. Standalone EIP limits are 200 for traffic billing and 500 for bandwidth billing. Manage shared packages separately. Disabling a schedule keeps the current rate unless you confirm restoration. Emergency limits take precedence.
- **Telegram Inline Keyboard Interactive Controls**: `/status` and `/fx` provide clickable inline keyboards with live refresh, plus **two-step time-limited single-use action-token confirmation** (bound to requesting `userID` + `chatID`, respecting Dry-Run) for Stop (`StopCharging`) and Lossless EIP Swap (retaining old IP for rollback/release).
- **Multi-Account CSV / JSON Batch Import**: Bulk onboard Alibaba Cloud account groups via CSV text or JSON `items` array (`batch_import_accounts`) with strict row-level validation, optional overwrite mode, and placeholder-secret rejection.
- **Strictly Sanitized Diagnostic Bundle Export**: Exports `ecs-controller-diagnostics.json` (`ecs-controller-diagnostics/v1`) from a strict metadata allowlist ONLY (app version/deployMode, Go runtime, counts, aggregate pool stats, FX metadata, engine settings, log histograms & sanitized error codes) — **zero AccessKeys, Secrets, IPs, Domains, Instance IDs, Emails, or Tokens**.
- **Prometheus `/metrics` Endpoint**: `GET /metrics` exposes Prometheus text format (`0.0.4`), strictly gated by admin session or **Bearer API Key (`widget` / `read` / `control` scopes)** with auth-failure rate limiting (`429`) and **anonymized labels** (`version`, `status`, `pool_index`, `overseas`, `index`) covering `ecs_controller_info`, `ecs_controller_fx_usd_cny_rate`, `ecs_controller_instances_total`, `ecs_controller_pool_traffic_used_gb`, `ecs_controller_pool_traffic_quota_gb`, `ecs_controller_swas_instances_total`, `ecs_controller_swas_traffic_used_gb`, `ecs_controller_swas_traffic_total_gb`, and `ecs_controller_stock_watches_enabled`.

### 5. Composite OR/AND Rotation (`composite`), Budget Relay (`budget`) & 4-Step Wizard
Built for Alibaba Cloud International small-bill cost control (commonly referenced around the `< $0.50 USD` monthly round-down reference line) and flexible multi-account rotation across traffic, duty duration, and spend — featuring 5 turnkey wizard scenarios:
- **100% Non-Destructive to Existing Setups**: The wizard exclusively creates a new, independent rotation group and never modifies or overwrites existing groups, keep-alive windows, or DNS records. Instances already in active groups are automatically locked against accidental conflicts.
- **Composite Condition Rotation (`composite` · OR / AND)**: Freely combine **Monthly Traffic Cap (N GB)**, **Consecutive Duty Duration** (seamless day/hour conversion, up to 31 days / 744h), and **Monthly Spend Cap** with either **OR (rotate & `StopCharging` when any enabled condition triggers)** or **AND (rotate only when all enabled conditions are met)**; supports `stop_all` or `keep_lowest` fallback when every member reaches its monthly ceiling.
- **Two Smart Budgeting Strategies (`budget`)**:
  - **Relay (`relay`, recommended)**: Set a per-account threshold (recommended `0.40–0.45 USD` to absorb 1–3h BSS billing lag). As the active account approaches the line, the controller automatically brings up the next healthy standby node, switches bound DNS smoothly, and stops the off-duty node with `StopCharging`.
  - **Equalize (`equalize`)**: Evaluates deduplicated monthly bills across accounts at hourly intervals and shifts duty to the lowest-spend account once the spread exceeds your hysteresis gap.
- **High-Precision Billing & End-of-Month Protection**: Automatically deduplicates bills under the same Alibaba Cloud parent account, supports conservative unposted-usage estimation, displays 4-decimal `RoundDownDiscount` & product breakdowns, lets you choose between `stop_all` (hard budget lock) or `keep_lowest` (availability fallback) when all members reach the cap, and resets automatically on the 1st of each month (UTC+8).

### 6. Hidden Cost Audit, Health Probes & Deep Dual-Site Alibaba Cloud Ops Matrix
Built against official verified Alibaba Cloud OpenAPIs across both **China Mainland (`CNY`, 20 GB domestic free CDT pool, no `$0.50` round-down)** and **Non-Mainland / International (`USD`, 200 GB free CDT pool)** accounts:
- **Hidden Cloud Cost Audit & Guarded Cleanup**: Detects **idle unassociated EIPs**, **unattached disks (`Available`)**, **stale non-image orphan snapshots**, **`KeepCharging` stopped ECS instances**, and **Non-CDT / `PayByBandwidth` traffic traps** with monthly waste estimates; enforces region ownership, deletion protection, active EIP-swap retention locks, and explicit confirmation before cleanup.
- **Periodic Service Health Probes (`TCP / HTTP / HTTPS`) & Auto-Failover**: Custom port/path checks with latency metrics and built-in public IPv4 SSRF protection (blocking private, loopback, and metadata ranges), failing over cleanly to healthy standby nodes while refreshing bound DNS records.
- **15s Pure POSIX Probes + 6s Dual-Evidence Fast-Confirm & Opt-In Pre-Cutoff Auto-Throttle**: Local traffic probes report every **15 seconds** with **6-second dual-evidence fast-confirm (`fast_confirm`)** upon threshold breach; opt-in **Pre-Cutoff Auto-Bandwidth Throttling** (default OFF; default **85% → 50 Mbps**) skips Shared Bandwidth Packages and fixed-bandwidth instances and auto-restores on the 1st of next month (UTC+8) or via 1-click manual restore.
- **Plan A Read-Only GHCR Container Release Detection & Deployment-Aware Upgrade Guide**: Strictly **zero-privilege single-container design** (**no `docker.sock`, no online self-updater**). Queries GHCR OCI Registry v2 digests read-only, displays a red-dot link to the [GHCR container package page](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs), auto-detects **7 deployment modes** plus persistent volume status, and outputs tailored lossless upgrade commands (`ECS_DISABLE_RELEASE_CHECK=1` for air-gapped hosts).
- **Local Labeling, Batch Bandwidth, SG JIT, Coupons & Opt-In Cloud Assistant**: Local aliases (no cloud write IAM needed, sync-safe), 8 color swatches, tags, ops notes, **Group by Account**, **batch bandwidth (`modify_bandwidth`)**, **1-click `ssh root@IP` copy**, Security Group Quick-Allow + `1–24h` JIT auto-revoke + 5-min Home DDNS whitelist, Cash Coupons / Resource Packages / PrePaid Expiry & `DescribeInstanceHistoryEvents` alerts, live `DescribePrice` quotes, `/proc` host telemetry, and **default-OFF** 3-template Cloud Assistant whitelist.

### 7. Twelve themes with original artwork

Use the top bar or Settings → Appearance & Backup to switch themes. The sign-in page and dashboard use the active 1983 × 793 illustration. The gallery loads 720 × 288 previews on demand. Classic has separate day and night scenes. Saved preferences, 16 avatars, custom logos and privacy patterns are retained.

| Theme | ID | Illustration |
| --- | --- | --- |
| **Cozy Warm** | `classic` | Anime illustrations of cocoa by day and gaming by night |
| **Solstice** | `minimal` | A sunlit architectural study in vermilion and blue |
| **Uplink** | `tech` | Orbital satellite above the illuminated curve of Earth |
| **Air Mail** | `flat` | Aviation poster with a yellow plane and summer clouds |
| **Cloud Glass** | `apple` | Frosted glass cloud and prismatic reflections |
| **Polar Lake** | `aurora` | Gouache snow peaks and a lakeside cabin under the northern lights |
| **After Hours** | `cyber` | Retro cel animation with a coupe in a neon city |
| **Koi Atelier** | `inkgold` | Gold leaf and two koi in black lacquer |
| **Bamboo Grove** | `botanical` | A fine-brush painting of a crane, bamboo and red sun |
| **Blue Passage** | `oceanic` | Underwater portrait of a humpback whale and calf |
| **Hanami** | `sakura` | Woodblock scene with Mount Fuji, cherry blossoms and a torii gate |
| **Zinc & Jade** | `shadcn` | Graphite server rack and an emerald crystal processor |

---

## Full Feature Matrix

| Category | Capabilities |
| :--- | :--- |
| **4-Tier Live FX & Dual-Currency Display** | **CFETS → ECB → Frankfurter → ExchangeRate-API** priority chain with finite range validation, site-wide `USD`/`CNY` codes, live RMB/USD conversions, one-click refresh & manual rate lock. |
| **Tri-Source Traffic & Custom Reset Day** | **CDT Official Billing** + **CMS Hybrid Window (`3600s` + `60s`)** + **15s Pure POSIX Probes + 6s Dual-Evidence Fast-Confirm**; auto-splits **China Mainland 20 GB (CNY)** vs **Non-Mainland 200 GB (USD)** pools, supports **custom traffic reset day (`1–28`, UTC+8)** & Shared Bandwidth `max(rx, tx)` mode. |
| **CDT Self-Check, Breakdown & Trap Audit** | `GetCdtServiceStatus` / `OpenCdtService` activation check & enablement, `ListCdtInternetTraffic` per-region & per-product GiB breakdown, plus read-only **Non-CDT `PayByTraffic` & `PayByBandwidth` (≥ 5 Mbps)** high-cost trap alerts. |
| **SWAS** | Sync a selected or default region, evaluate fresh monthly usage and manage power and firewall rules. |
| **Multi-Tier Breaker, Cost Guard & Bandwidth Tiers** | **Stop & Notify**, **Soft Breaker** (unbind EIP / outbound SG block), **Pre-Cutoff Auto-Throttle** (default OFF, 85% → 50 Mbps), **Daily Cost Spike Guard** (`notify_only` / `throttle_5m` / `stop_charging`) & **Time-of-Day Scheduled Bandwidth Tiers** (never overrides active emergency throttles). |
| **Dual-Stack IPv6 & Multi-Domain DNS / DoH** | Primary ENI **IPv6** discovery (`AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP`) with privacy masking; **`A` / `AAAA` / `BOTH`** sync across **Cloudflare / AliDNS / DNSPod / HuaweiDNS** + **AliDNS & Cloudflare DoH `A`/`AAAA`** propagation verification. |
| **ECS Lifecycle OpenAPI Ops** | **Pay-As-You-Go Spec Resize (`ModifyInstanceSpec`)**, **Online/Offline Disk Resize (`ResizeDisk`)**, **SSH KeyPairs (`CreateKeyPair` one-time PEM / `ImportKeyPair` / `AttachKeyPair`)**, **Custom Images & Cross-Region Copy (`CreateImage` / `CopyImage`)**, plus rename, password reset, snapshots, OS reinstall & opt-in 3-template Cloud Assistant. |
| **RAM policies and AK audit** | Compose policies by feature, review resource scope and flag keys aged 180 days or more with `ram:ListAccessKeys`. |
| **Stock and spot alerts** | Independent or combined checks with same-zone matching. |
| **4-Step Lossless EIP Swap** | Inspects **12 cloud attributes** (`CommonBandwidthPackage`, billing, deletion protection) with strict instance-ownership validation; auto-enrolls new EIP, syncs DNS & retains old IP for 1-click rollback. |
| **Shift, Composite OR/AND & Budget Relay** | **Shift** (`0–24h` / `1–31` days / gap stop), **Balance** (hourly grid), **Composite** (Traffic / Duty / Spend with OR / AND), **Budget Relay / Equalize** (`RoundDownDiscount`, 4-step zero-disruption wizard) & cross-midnight **Single-Node Keep-Alive**. |
| **Health Probes & Hidden Cost Cleanup** | **TCP/HTTP/HTTPS Probes** with SSRF protection & auto-failover; **Hidden Cost Audit** for idle EIPs, unattached disks, orphan snapshots, `KeepCharging` stops & traffic traps with guarded cleanup. |
| **Batch Import, Diagnostics & Prometheus** | **Multi-Account CSV/JSON Batch Import**, **strictly allowlisted sanitized diagnostics (`ecs-controller-diagnostics.json`)**, and **Bearer-authenticated (`widget`/`read`/`control`), anonymized Prometheus `/metrics`**. |
| **Notifications, TG Inline Bot & Backups** | **SMTP**, **Two-Way Telegram Bot** (`/status` & `/fx` inline keyboards, two-step token-confirmed Stop / EIP Swap, `/rotations`, `/billing`, `/orphans`, `/probe`), **Bark**, **Webhook**, **Quiet Hours**, **Passkey** & **Argon2id + SecretBox** backups (`.ecsbkp` dry-run preview + SHA-256 verification). |

---

## Quick Deploy & Upgrade

The [published image](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs) supports Linux AMD64 and ARM64. Successful builds on main publish `ghcr.io/clawpai/cdt-ecs:latest` and `sha-<first-eight-commit-characters>`. To pin a build, set `ECS_IMAGE=ghcr.io/clawpai/cdt-ecs:sha-<first-eight-commit-characters>` in the Compose directory’s `.env`. Replace the entire placeholder with the first eight characters of the commit. Confirm publication in the [build history](https://github.com/clawpai/CDT-ecs/actions). Source builds require Go 1.26.12 or later.

Run initial setup on a trusted network. For public access use HTTPS through a reverse proxy, restrict access to port 43211 and enable `ECS_COOKIE_SECURE=1`. Keep initial logs private because they contain the setup token.

### Option 1: Docker Compose (Recommended · Single Container)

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
      ECS_COOKIE_SECURE: "${ECS_COOKIE_SECURE:-0}"          # Set to "1" behind HTTPS reverse proxy
      ECS_MONITOR_INTERVAL: "60"      # Background polling interval (seconds)
      ECS_DEPLOY_MODE: docker-compose # Deployment hint for upgrade guide (leave empty to auto-detect)
      ECS_DISABLE_RELEASE_CHECK: "0"  # Set to "1" to disable read-only GHCR release check
    security_opt:
      - no-new-privileges=true

volumes:
  controller_data:
EOF

docker compose up -d
```

Inspect the one-time setup token (`ECS_SETUP_TOKEN`) and open `http://<SERVER_IP>:43211` to set your admin password:

```bash
docker logs ecs-controller
```

### Option 2: Clone & Build Locally

```bash
git clone https://github.com/clawpai/CDT-ecs.git
cd CDT-ecs

# Optional: copy env template to customize ports, image ref, or proxy settings
cp -n .env.example .env

# Pull prebuilt multi-arch GHCR image
./deploy.sh

# Or build directly from Go source
# ./deploy.sh --build
```

### Upgrade with existing data

Use the original Compose directory, project name, configuration files, volumes and environment. The service briefly stops during replacement.

```bash
docker compose pull ecs-controller
docker compose up -d --no-deps ecs-controller
docker compose ps ecs-controller
```

### Check service health

Before the first monitoring cycle finishes, `/readyz` may return 503. Check the monitoring log if this persists.

```bash
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
```

To collect Prometheus metrics, use a panel key with `widget` or `read` scope.

```bash
curl -fsS -H "Authorization: Bearer <API_KEY>" http://127.0.0.1:43211/metrics
```

### Reset the administrator password on the host

```bash
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password
```

<details>
<summary><b>Only for intentionally deleting all local data</b></summary>

This removes named volumes including account settings, keys and history. Never use it during upgrades. If a legacy mount still contains `data.sqlite`, a new empty volume can import that old database at startup.

```bash
docker compose down -v
```

</details>

---

## Alibaba Cloud RAM Least-Privilege Policies

Create a dedicated [RAM user](https://ram.console.aliyun.com/) with programmatic access. Under **Permissions → Policies → Create Policy → JSON**, paste one complete policy, save it and attach it to the user whose AccessKey the panel uses. For an existing policy, set the new version as default and review older grants. Keep root keys out of the controller.

**If a previously copied policy still fails**, replace it with the appropriate example below. Several RPC names differ from their RAM actions. The three consecutive c’s in `Acccount` match the official spelling for balance queries. Both the mainland and international billing sites use the following mappings.

| OpenAPI | RAM Action |
| --- | --- |
| `DescribeMetricList` / `DescribeMetricLast` | `cms:QueryMetricList` / `cms:QueryMetricLast` |
| `QueryAccountBalance` / `QueryBillOverview` | `bss:DescribeAcccount` / `bss:DescribeBillList` |
| `DescribeInstanceBill` / `DescribeSplitItemBill` | `bssapi:DescribeInstanceBill` / `bssapi:DescribeSplitItemBill` |
| `QueryCashCoupons` / `QueryResourcePackageInstances` | `bss:DescribeCoupons` / `bss:DescribeInstances` |

### Copy a policy

Start with read-only monitoring. Choose B for existing instances with power controls and billing. A also permits purchases, release and OS replacement. These JSON examples match the presets in **Accounts & Billing → RAM Policy Generator**. Each example is a separate policy allowing the listed actions on all resources. Use the generator to combine modules or restrict resources.

![RAM generator with Plan B](image/15-ram-policy.webp)

<details>
<summary><b>Plan A · ECS operations including purchases, password resets, release and cleanup. SWAS, DNS, AK audit, CDT activation and Cloud Assistant are separate</b></summary>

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
<summary><b>Plan B · Monitoring, power, reboot and billing for existing instances. No creation, deletion, bandwidth changes or EIP writes</b></summary>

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
<summary><b>Read-only monitoring without billing or VNC</b></summary>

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
<summary><b>Billing, balances, coupons and resource packages</b></summary>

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
<summary><b>Budget wizard · Monthly overview only. Switching instances also requires power operations</b></summary>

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
<summary><b>SWAS · Sync, traffic packages, power and firewall</b></summary>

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
<summary><b>AliDNS · A / AAAA updates, re-enabling records and deleting old records</b></summary>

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
<summary><b>RAM · Key metadata for the current or a specified user</b></summary>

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
<summary><b>CDT activation · Changes billing service</b></summary>

Replace the previous standalone grant with the complete script below. It includes three reads and one activation action. A fresh check prevents activation when CDT is already enabled, status is unknown or an earlier request is pending.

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
<summary><b>Cloud Assistant · High privilege, disabled by default. Panel templates do not restrict direct use of the key</b></summary>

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

### Feature coverage

Start ECS monitoring with `readonly` and add the modules below. Local labels, settings, cached reports, manual probe installation, notifications, backups and diagnostic exports require no extra Alibaba Cloud RAM actions. Attach the DNS policy to the key configured for DNS. Other DNS providers and remote storage use their own credentials.

| Module | Feature |
| --- | --- |
| `readonly` | Inventory, pools, CMS trends and host metrics, CDT diagnostics, orphan scan, events |
| `control` | Power, keepalive, hard stop, schedules, rotations, Telegram and API control |
| `budget` / `billing` / `assets` | Monthly relay / full billing including overview / coupons and packages. Daily cost uses instance bills |
| `pricing` / `bandwidth` / `vnc` | Price and stock radar / fixed IP and EIP bandwidth / Web VNC |
| `eip` / `sg` | Swap, package membership, detach and restore / security group cutoff and JIT. Stop fallback requires control |
| `create_ops` / `attributes` | Creation, release, Spot rebuild, networking and rollback (add eip for elastic IPs) / name, password, resize and scheduled release |
| `storage` / `cleanup` | Resize disk, snapshots, rollback, reinstall / orphan disk, snapshot and EIP deletion |
| `keypairs` / `images` | SSH key pairs / custom images and cross-region copy |
| `swas` / `swas_control` / `swas_firewall` | Sync and traffic / power / firewall. Auto-stop needs the first two |
| `alidns` / `ram_audit` / `cdt_open` / `assistant` | DNS sync / 180-day key audit / CDT activation / Cloud Assistant |

**Common combinations.** Monitoring, B and A contain 13, 20 and 70 distinct actions. For automatic daily cost throttling on existing ECS instances, select `readonly`, `billing` and `bandwidth`, or add `bandwidth` to B. Auto-stop needs `control`, already in B. Add `sg` for outbound blocking or `eip` for EIP detachment. SWAS auto-stop needs both `swas` and `swas_control`. Neither A nor B includes these modules. See the [fix and verification index in Chinese](docs/audit-fixes.md).

### Scope and troubleshooting

- Optional account UID and region filters apply to resource-level ECS, VPC and SWAS operations using `acs:<service>:<region>:<uid>:*`. For image copies include both regions. Creating a security group and detaching an EIP from ECS involve both namespaces. AliDNS and RAM user resources support the UID filter only.
- **Region filters do not cover every operation.** CMS, billing, CDT, STS, SWAS traffic packages, some ECS queries, `RunInstances`, security group authorizations and `RunCommand` still use `*`. Review the list before copying. Some discovery APIs publish no separate authorization mapping and retain same-name read actions for compatibility. Split policies longer than [6,144 characters](https://help.aliyun.com/zh/ram/product-overview/limits).
- Single and batch checks default to monitoring (4 checks, covering region and instance discovery, CMS, CDT traffic and EIP). Monitoring plus power adds start and stop DryRun (6). Plan B adds balance, overview, instance and split bills (10). Plan A adds VPC creation and instance deletion DryRun (12). Unselected checks are skipped. Power checks without an eligible instance remain unconfirmed. A passing sample does not validate every action.
- For denials check `AccessDeniedDetail.AuthAction`, the actual identity, resource, region, explicit denies and organization controls. Verify the billing site and service activation. [Split billing](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describesplititembill) requires separate activation and data may arrive late. The budget wizard tests only the monthly overview.

### Panel API keys

Panel keys are separate from Alibaba Cloud AccessKeys. Send `Authorization: Bearer <API_KEY>` or `X-API-Key`. Revocation invalidates the key. Admin sessions also allow `/metrics`. The v1 endpoints require a key. Panel management requires login and writes also check CSRF.

Read access exposes account and instance details. Only the widget summary is anonymized. Use the local numeric instance ID from the instance list. Legacy group keys containing credential identifiers are replaced with stable opaque IDs.

| Scope | HTTP |
| --- | --- |
| `widget` | `GET /api/v1/widget/summary` · `GET /metrics` |
| `read` | `GET /api/v1/summary` · `GET /api/v1/instances` · `GET /metrics` |
| `control` → `read,control` | `read` + `POST /api/v1/instances/{id}/action` (`start`, `stop`, `reboot`) |

Alibaba Cloud references · [Per-API action, scope and module matrix](docs/ram-actions.md) · [CMS](https://help.aliyun.com/zh/cms/cloudmonitor-1-0/developer-reference/api-cms-2019-01-01-ram) · [BSS CN](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-ram) · [BSS Intl](https://www.alibabacloud.com/help/en/user-center/developer-reference/api-bssopenapi-2017-12-14-ram) · [ECS](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-ram) · [VPC](https://help.aliyun.com/zh/vpc/developer-reference/api-vpc-2016-04-28-ram) · [EIP](https://help.aliyun.com/zh/eip/developer-reference/api-vpc-2016-04-28-ram-eips) · [CBWP](https://help.aliyun.com/zh/internet-shared-bandwidth/developer-reference/api-vpc-2016-04-28-ram-brandwidths) · [CDT](https://help.aliyun.com/zh/actiontrail/product-overview/audit-events-of-cdt) · [SWAS](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-ram) · [AliDNS](https://help.aliyun.com/zh/dns/api-alidns-2015-01-09-ram) · [RAM](https://help.aliyun.com/zh/ram/developer-reference/api-ram-2015-05-01-listaccesskeys)

---

## Usage & Interpretation Disclaimers

- **Independent CDT Pool Protection (China Mainland 20 GB vs Non-Mainland / International 200 GB) & Custom Reset Day**
  - The dashboard grand total is purely an aggregate overview; every pool is guarded independently by `effective_pool_usage >= pool_quota * cutoff_percent` (e.g., `200 GB × 95% = 190 GB` for Non-Mainland / International, `20 GB × 95% = 19 GB` for China Mainland). Parent account fingerprints (`sts:GetCallerIdentity`, stored hashed only) automatically split **China Mainland 20 GB domestic free CDT pools (CNY billing, no `$0.50` round-down)** and **Non-Mainland / International 200 GB free CDT pools (USD billing)**. Defaults to the 1st of each calendar month (UTC+8), with optional custom cycle reset days (`1–28`).
  - Collection and shutdown delays can cause overage. Keep a safety margin, use probes and check the provider’s bill.
- **Pre-Cutoff Auto-Throttle, Daily Cost Guard & Scheduled Bandwidth Precedence**
  - Pre-cutoff throttling is off by default. Daily costs default to notifications with optional 5 Mbps throttling or a preferred economical stop. Recheck unsupported restoration values and changed EIP bindings.
- **Alibaba Cloud International `$0.50 USD` Round-Down Non-Guarantee Disclaimer**
  - **Important Disclaimer**: Alibaba Cloud's billing round-down (`RoundDownDiscount`) behavior is dynamically governed by Alibaba Cloud's own billing rules. **This console does NOT guarantee that any account will receive `$0.50 USD` or any other bill round-down**, and **China Mainland (CNY) accounts do not have a `$0.50` round-down mechanism**. The core purpose of budget relay is to enforce your per-account spend cap and automatically rotate across standby accounts; pairing a `0.40–0.45 USD` threshold with conservative unposted estimation, `StopCharging`, and end-of-month Hidden Cloud Cost Audits provides the strongest cost control.
- **15s Pure POSIX Local Probes & Shared Bandwidth Mode**
  - Generate one-click install/uninstall commands under **Instances → Details → Local Traffic Probe** (15s periodic reporting + 6s dual-evidence fast-confirm). When running behind a reverse-proxy subpath, configure `public_url` under **Settings → Collection & Billing** for accurate install commands.
  - Standalone EIPs default to **outbound `tx` only**; instances inside a Shared Bandwidth Package can switch to **`max(rx, tx)` bidirectional peak**, with interactive mid-month calibration against live cloud traffic.
- **Plan A Read-Only GHCR Release Detection & Security Boundary**
  - CDT-ECS stays strictly zero-privilege: **it never mounts `docker.sock` and never runs an in-container online updater**. **Settings → About** checks GHCR OCI manifest digests read-only, surfaces a red-dot link to the GHCR package page when a newer image is published, detects 7 deployment modes plus persistent volume status (warning if ephemeral storage is detected), and outputs tailored lossless upgrade commands. Set `ECS_DISABLE_RELEASE_CHECK=1` to disable outbound release checks completely in air-gapped environments.
- **4-Step Lossless EIP Swap & Explicit Dual-Stack DNS Protection**
  - Only standalone Pay-As-You-Go (`PostPaid`) EIPs support one-click EIP swap (fixed public IPs and PrePaid EIPs are safely blocked), with backend instance-ownership verification. Choose **"Retain Old IP"** to verify connectivity and DNS updates (`A` / `AAAA` / `BOTH`) before releasing the old EIP (note that idle unassociated EIPs accrue minor hourly holding fees until released).
- **One-Click Privacy Mask, Sanitized Diagnostics, Anonymized Metrics & Encrypted Backups**
  - The top-right **Privacy Mask** obscures all IPv4/IPv6 addresses, key prefixes, instance IDs, domains, upgrade commands, and notes with bespoke theme-matched SVG mosaics for safe sharing (still watch your browser URL bar).
  - Exported `ecs-controller-diagnostics.json` bundles and Prometheus `/metrics` enforce **strict privacy sanitization and label anonymization**, containing zero credentials, IPs, domains, or instance IDs.
  - **Settings → Appearance & Backup** exports Argon2id + SecretBox encrypted `.ecsbkp` archives (with dry-run preview & SHA-256 tamper verification) and supports scheduled S3 / WebDAV uploads; restoring on a new host automatically re-encrypts all secrets under the new instance master key.

---

## Environment Variables

A clean, zero-secret [`.env.example`](.env.example) template is included at the repository root:

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ECS_IMAGE` | `ghcr.io/clawpai/cdt-ecs:latest` | Container image ref used by Compose / `deploy.sh` and Plan A GHCR release detection |
| `ECS_BIND_HOST` | `0.0.0.0` | Host bind address (use `127.0.0.1` behind local Nginx/OpenResty) |
| `ECS_PORT` | `43211` | Host exposed port |
| `ECS_DATA_DIR` | `/var/lib/ecs-controller` | Persistent container directory for SQLite database and encryption master key |
| `ECS_HTTP_ADDR` | `:8080` | Internal HTTP server listen address inside the container |
| `ECS_COOKIE_SECURE` | `0` | Set to `1` when serving strictly over HTTPS |
| `ECS_SETUP_TOKEN` | Auto-generated | One-time initialization token (active only before first setup) |
| `ECS_MONITOR_INTERVAL` | `60` | Background polling interval in seconds (min `30`) |
| `ECS_TRUSTED_PROXIES` | `127.0.0.1/8,::1/128` | Comma-separated proxy IPs/CIDRs trusted for `X-Forwarded-*` headers |
| `ECS_DEPLOY_MODE` | Auto-detect (Compose: `docker-compose`) | Deployment hint for the upgrade guide (`docker-compose`, `deploy-script`, `docker-run`, `podman`, `kubernetes`, `systemd`, `source`) |
| `ECS_DISABLE_RELEASE_CHECK` | `0` | Set to `1` to disable Plan A read-only GHCR container release checks (for offline/air-gapped hosts) |
| `TZ` | `Asia/Shanghai` | Container timezone (Alibaba Cloud CDT/BSS monthly cycles align to UTC+8) |

---

## Development, Security Hardening & Verification

Every release undergoes full-stack security and regression verification — including **orphan EIP/disk pre-cleanup guards & EIP swap ownership checks**, **round-robin DDNS health filtering**, **cross-midnight keep-alive boundary fixes**, **global Dry-Run enforcement**, **public IPv4 SSRF blocking**, **two-step Telegram single-use confirmation tokens**, **allowlisted sanitized diagnostics & anonymized Prometheus `/metrics`**, and multi-viewport accessibility & privacy-mask audits.

```bash
# Go vet & race detector across all 8 packages (including v4 OpenAPI, FX, storage, worker & API security tests)
go generate ./internal/cloud  # RAM JSON → README.MD, README.en.md, README.ja.md
go vet ./...
go test -race -count=1 ./...

# Frontend logic, FX/billing display, 12-theme contract, global Umaru logo & privacy mask tests
node --test tests/*.cjs

# Multi-viewport headless Chrome privacy & responsive layout audit
node tests/browser/privacy.cjs
```

---

## Upstream Credits & Open-Source Attributions

This project builds upon the open-source work, architecture, official OpenAPI specifications, and libraries below. Deepest thanks to every original author, maintainer, and contributor:

### 1. Upstream Core Projects & Technical References

| Repository / Specification | Original Authors & Contributors | License | Lineage & Reference Attribution |
| :--- | :--- | :---: | :--- |
| [`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor) (`main`) | **青柠** (NodeSeek `@qning` / [`@wang4386`](https://github.com/wang4386)), [`@xiamiyu123`](https://github.com/xiamiyu123), [`@260yinpan`](https://github.com/260yinpan), [`@GGBondHere`](https://github.com/GGBondHere), [`@imengying`](https://github.com/imengying), [`@kfqkfy`](https://github.com/kfqkfy) | MIT | Pioneering single-binary Go + SQLite Alibaba Cloud CDT monitor & ECS automation console (first CDT panel on NodeSeek); laid the foundation for shared-pool deduplication, `KeepCharging`/`StopCharging`, CNY/USD billing cache, scoped API keys, S3/WebDAV backups & multi-channel notifications; **also referenced in v4 for CDT traffic-guard concepts and IPv6 network interface discovery inspirations** |
| [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller) (`main`) | [`@Kori1c`](https://github.com/Kori1c), [`@xixi-zhao`](https://github.com/xixi-zhao) | MIT | Evolved from `wang4386/CDT-Monitor` with dual CMS + CDT verification, ECS creation wizard & managed EIP swaps, Passkey login, 6-decimal billing precision alignment, journal log motion & one-click crystal-sand privacy masking |
| [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management) (`main`) | [`@BeacherZ`](https://github.com/BeacherZ), [`@PyGuy2`](https://github.com/PyGuy2) | MIT | 4-step lossless EIP replacement (Shared Bandwidth Package re-join & old-IP rollback), shift schedules (`0–24h` / `1–31` days / gap stop / stuck-boot failover), hourly traffic balancing, single-node keep-alive windows, explicit multi-domain DNS bindings, `vnStat` minute probe calibration & standalone Bark alerts |
| Community PR #2 Theme | [`@AiLi1337`](https://github.com/AiLi1337) | MIT | Contributed the 12th **Shadcn UI (Neutral Zinc)** grayscale theme palette, 1px hairline border spec & dual-ring focus system |
| [OpenAPI Explorer](https://next.api.aliyun.com/) · [Alibaba Cloud Go SDK](https://github.com/alibabacloud-go) | Alibaba Cloud | Apache-2.0 | Reference for API names, fields and types. |

### 2. Third-Party Open-Source Libraries

| Library | Author / Maintainer | License | Purpose |
| :--- | :--- | :---: | :--- |
| [`vuejs/core` (Vue.js v3.5.28)](https://github.com/vuejs/core) | Yuxi (Evan) You & Vue contributors | MIT | Frontend reactive UI runtime (`static/vue.global.prod.js`) |
| [`apache/echarts` (v5.4.3)](https://github.com/apache/echarts) & [`zrender`](https://github.com/ecomfe/zrender) | Apache Software Foundation & Baidu ECOMFE | Apache-2.0 / BSD-3-Clause | Traffic & billing visualization charts (`static/echarts.min.js`) |
| [`modernc.org/sqlite`](https://gitlab.com/cznic/sqlite) | Jan Mercl & The Sqlite Authors | BSD-3-Clause / Public Domain | Pure-Go (`CGO_ENABLED=0`) embedded SQLite driver |
| [`go-webauthn/webauthn`](https://github.com/go-webauthn/webauthn) | go-webauthn contributors | BSD-3-Clause | WebAuthn / Passkey biometric & hardware key authentication |
| [`libdns`](https://github.com/libdns/libdns) (`alidns` / `tencentcloud` / `huaweicloud`) | Matthew Holt & libdns contributors | MIT | Alibaba Cloud DNS, Tencent DNSPod & Huawei Cloud DNS record sync |
| [`aws/aws-sdk-go-v2`](https://github.com/aws/aws-sdk-go-v2) (`signer/v4`) | Amazon Web Services | Apache-2.0 | Offline SigV4 signing for encrypted S3-compatible backups |
| [`golang.org/x/crypto`](https://cs.opensource.google/go/x/crypto) & [`golang.org/x/net`](https://cs.opensource.google/go/x/net) | The Go Authors | BSD-3-Clause | Argon2id, NaCl SecretBox (`XSalsa20-Poly1305`), bcrypt & SOCKS5 proxy |

---

## License

Licensed under the [MIT License](LICENSE).
