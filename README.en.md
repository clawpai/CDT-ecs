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
> Powered by **pure static Go 1.26 (`CGO_ENABLED=0`) + embedded SQLite + Vue 3 + ECharts**, it runs with just tens of megabytes of RAM and stays **100% backward-compatible with existing SQLite volumes and legacy rotation configurations**. From protecting **China Mainland 20 GB (CNY, no round-down)** and **Non-Mainland / International 200 GB (USD)** free CDT pools to 4-tier official live FX conversions, dual-stack IPv6 & `AAAA`/`BOTH` DDNS sync, SWAS monthly traffic-package auto-stop guards, ECS lifecycle OpenAPI extensions, multi-account International monthly budget relays, 4-step lossless EIP swaps, and hidden cost & traffic-trap audits — everything runs inside one cohesive, multi-theme console.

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
> - **Official OpenAPI Contracts**: All v4 cloud capabilities were verified against **[Alibaba Cloud Official OpenAPI Explorer](https://next.api.aliyun.com/) & [`alibabacloud-go`](https://github.com/alibabacloud-go) SDKs** (`CDT 2021-08-13`, `SWAS-OPEN 2020-06-01`, `Ecs 2014-05-26`, `BssOpenApi 2017-12-14`, `Vpc 2016-04-28`, `Cms 2019-01-01`, `Ram 2015-05-01`, `Alidns 2015-01-09`) across both China and International sites.
> - **Consolidation & Security Hardening**: [`@clawpai`](https://github.com/clawpai) (see the full [Upstream Credits & Open-Source Attributions](#upstream-credits--open-source-attributions) table below). Sincere gratitude to all three upstream creators (**青柠 `@wang4386`**, **`@Kori1c`**, **`@BeacherZ`**) and every community contributor. This project remains open-source under the [MIT License](LICENSE).

---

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
  <br /><sub><b>12-Theme Visual Studio Gallery</b> · Instant live switching across Cozy Warm (Umaru), Swiss Minimal, Orbital HUD, Pure Bauhaus, Liquid Glass, Aurora Prism, Cyber Neon, Atelier Gold, Nordic Sage, Abyssal Tide, Washi Sakura &amp; Shadcn UI</sub>
</p>

### 2. Three New Studio Themes & Flagship Capabilities

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/09-theme-botanical-light.webp" alt="New Theme: Nordic Sage Botanical Light" />
      <br /><sub><b>New Theme: Nordic Sage (Light)</b> · Botanical rice-paper surfaces, jade leaf veins &amp; warm cedar accents</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/10-theme-oceanic-dark.webp" alt="New Theme: Abyssal Tide Oceanic Dark" />
      <br /><sub><b>New Theme: Abyssal Tide (Dark)</b> · Mariana abyssal blue, sonar ripples &amp; bioluminescent cyan telemetry</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/11-theme-sakura-light.webp" alt="New Theme: Washi Sakura Light" />
      <br /><sub><b>New Theme: Washi Sakura (Light)</b> · Echizen washi warmth, nocturnal gold-leaf sakura hero &amp; high-contrast legibility</sub>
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
- **CDT Service Activation Self-Check & One-Click Enablement**: Queries `CDT 2021-08-13` `GetCdtServiceStatus` (plus best-effort `GetCdtCbServiceStatus` for cross-border CDT), caches results in SQLite (`cdt_status_cache`), and supports one-click account activation via `OpenCdtService` (strictly respecting Dry-Run mode).
- **Per-Region & Per-Product CDT Traffic Breakdown**: Parses `ListCdtInternetTraffic` `TrafficDetails` and `ProductTrafficDetails` into a descending GiB breakdown by region (distinguishing China Mainland vs Overseas regions) so traffic spikes are isolated instantly.
- **Non-CDT & `PayByBandwidth` High-Cost Traffic Trap Audit**: Integrated directly into the Hidden Cloud Cost Audit and Telegram `/orphans` as read-only diagnostic findings — flagging running `PayByTraffic` public instances on accounts where **CDT is not enabled** (incurring standard high traffic rates with no 200 GB / 20 GB free tier) and running **`PayByBandwidth` (≥ 5 Mbps)** fixed-bandwidth instances (excluded from CDT free pools with steep hourly bandwidth fees).
- **Alibaba Cloud Simple Application Server (SWAS) Unified Sub-View**: Manage SWAS instances right alongside ECS with multi-region discovery (`ListRegions` / `ListInstances`), official monthly traffic-package telemetry (`ListInstancesTrafficPackages` in GiB: used / total / remaining / overflow / %), per-instance **Auto-Stop Guard** (zero extra API calls unless SWAS instances exist; 10-minute background sync when active; respects Dry-Run), power actions (`Start` / `Stop` / `Reboot`), and **SWAS Firewall Rule management** (`ListFirewallRules`, `CreateFirewallRule`, `DeleteFirewallRule`).

### 3. ECS Lifecycle OpenAPI Extensions, Interactive RAM Policy Generator & Stock/Spot Radar
- **ECS Lifecycle OpenAPI Extensions**:
  - **Pay-As-You-Go Spec Resize (`ModifyInstanceSpec`)**: Upgrade/downgrade instance type and/or outbound bandwidth ceiling (`0–200 Mbps`) with idempotent `ClientToken`.
  - **Online / Offline Disk Resize (`ResizeDisk`)**: Expand ECS system/data disks (`20–32768 GiB`) online or offline.
  - **SSH KeyPair Management**: `DescribeKeyPairs`, `CreateKeyPair` (one-time downloadable PEM `PrivateKeyBody`, **never written to logs**), `ImportKeyPair`, `AttachKeyPair`, and `DetachKeyPair`.
  - **Custom Images & Cross-Region Copy**: `DescribeImages`, `CreateImage`, `CopyImage` (cross-region image copy), and `DeleteImage`.
- **Interactive RAM Minimum-Privilege JSON Generator & 180-Day AK Audit**:
  - Generates formatted Alibaba Cloud RAM Policy JSON (`"Version": "1"`) from **9 modular feature toggles** (`readonly`, `control`, `billing`, `eip`, `create_ops`, `sg`, `swas`, `alidns`, `ram_audit`) with optional **Account UID & Region Resource Scoping** (`acs:<service>:<region>:<account-uid>:*` for regional namespaces `ecs`/`vpc`/`swas`, keeping global namespaces on `*`).
  - Built-in `ram:ListAccessKeys` (`Ram 2015-05-01`) **AccessKey Age Security Audit** flags keys `≥ 180 days` old for proactive key rotation.
- **Spot & Hot Stock/Price Active Radar Subscriptions**: Persistent `stock_watches` evaluated every 5 minutes (only when enabled watches exist) combining `DescribeAvailableResource` (`WithStock`/`Available`) and `DescribeSpotPriceHistory` (latest lowest hourly Spot price). Pushes proactive hit alerts with configurable cooldowns to Telegram, Bark, SMTP, and Webhook.

### 4. Cost/Traffic Guard Upgrades, Telegram Inline Controls, Batch Import, Sanitized Diagnostics & Prometheus `/metrics`
- **Cost & Traffic Guard Enhancements**:
  - **Custom Traffic Cycle Reset Day (`1–28`, UTC+8)**: Supports standard calendar months (`1` → `YYYY-MM`) or custom billing reset days (`2–28` → `YYYY-MM-DD`, February-safe).
  - **Daily Cost Spike Auto-Throttle / `StopCharging` Guard**: Independent `USD` / `CNY` daily spend caps plus 7-day average anomaly triggers with opt-in actions: `notify_only`, `throttle_5m` (caps running standalone instances to `5 Mbps` while preserving original bandwidth for 1-click/monthly restore), or `stop_charging` (auto-stops via `StopCharging` and pauses keep-alive), firing at most once per owner per day and respecting Dry-Run.
  - **Time-of-Day Scheduled Bandwidth Tiers**: Per-instance off-peak/normal bandwidth schedules (e.g. night `10 Mbps` anti-flood / day `200 Mbps` normal; supports cross-midnight UTC+8 windows like `23:00–07:00`), skips Shared Bandwidth Packages, and **never raises bandwidth over an active emergency traffic/cost throttle**.
- **Telegram Inline Keyboard Interactive Controls**: `/status` and `/fx` provide clickable inline keyboards with live refresh, plus **two-step time-limited single-use action-token confirmation** (bound to requesting `userID` + `chatID`, respecting Dry-Run) for Stop (`StopCharging`) and Lossless EIP Swap (retaining old IP for rollback/release).
- **Multi-Account CSV / JSON Batch Import**: Bulk onboard Alibaba Cloud account groups via CSV text or JSON `items` array (`batch_import_accounts`) with strict row-level validation, optional overwrite mode, and placeholder-secret rejection.
- **Strictly Sanitized Diagnostic Bundle Export**: Exports `ecs-controller-diagnostics.json` (`ecs-controller-diagnostics/v1`) from a strict metadata allowlist ONLY (app version/deployMode, Go runtime, counts, aggregate pool stats, FX metadata, engine settings, log histograms & sanitized error codes) — **zero AccessKeys, Secrets, IPs, Domains, Instance IDs, Emails, or Tokens**.
- **Prometheus `/metrics` Endpoint**: `GET /metrics` exposes Prometheus text format (`0.0.4`), strictly gated by admin session or **Bearer API Key (`widget` / `read` / `control` scopes)** with auth-failure rate limiting (`429`) and **anonymized labels** (`pool_index`, `overseas`, `index`) covering `ecs_controller_info`, `ecs_controller_fx_usd_cny_rate`, `ecs_controller_instances_total`, `ecs_controller_pool_traffic_used_gb`, `ecs_controller_pool_traffic_quota_gb`, `ecs_controller_swas_instances_total`, `ecs_controller_swas_traffic_used_gb`, `ecs_controller_swas_traffic_total_gb`, and `ecs_controller_stock_watches_enabled`.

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

### 7. Unified Pixel-Locked Topbar, 12 Distinct Themes, Bespoke Privacy Mosaics & Global Umaru Logo
All 12 themes share a **unified pixel-locked topbar skeleton** (guaranteeing **0px layout shift** on logo, navigation, and toolbar buttons across all 12 themes × 6 tabs) while delivering 12 distinct palettes, surface materials, card geometries, typography treatments, and GPU composite-only motion — keeping the default **Cozy Warm (Umaru)** theme completely faithful. All 11 custom themes include **tailored lightweight SVG privacy mosaics** (`< 16 KB` combined), and the entire console + multi-resolution `/favicon.ico` (`9.5 KB`) defaults globally to the first Umaru portrait (`元气小埋`), with all **16 Umaru avatars** selectable globally across all 12 themes:

| # | Theme Name | Style ID | Visual Direction |
| :-: | :--- | :--- | :--- |
| **01** | **Cozy Warm (Default · Umaru)** | `classic` | Default featured theme · warm apricot journal, Umaru illustrations & crystal-sand badges |
| **02** | **Swiss Minimal** | `minimal` | Architectural Swiss grid, crisp 1px rules & vermilion precision accents |
| **03** | **Orbital HUD** | `tech` | Deep-space holographic grid, corner reticles & pulsed telemetry readouts |
| **04** | **Pure Bauhaus** | `flat` | Zero-shadow geometric color blocking & bold Bauhaus cutouts |
| **05** | **Liquid Glass** | `apple` | macOS translucent glassmorphism, squircle corners & optical refraction |
| **06** | **Aurora Prism** | `aurora` | Polar gradient iridescence, prism borders & soft starlight ambience |
| **07** | **Cyber Neon** | `cyber` | Chamfered cybernetic chassis, dual-tone neon accents & scanline texture |
| **08** | **Atelier Gold** | `inkgold` | Obsidian matte black paired with 18K brushed champagne gold details |
| **09** | **Nordic Sage** | `botanical` | Kyoto bamboo paper surfaces, botanical jade veining & warm cedar tones |
| **10** | **Abyssal Tide** | `oceanic` | Mariana abyssal indigo, sonar wave motifs & luminous ocean cyan |
| **11** | **Washi Sakura** | `sakura` | Echizen washi warmth, nocturnal gold-leaf sakura hero & crisp rose accents |
| **12** | **Shadcn UI (PR #2 · [`@AiLi1337`](https://github.com/AiLi1337))** | `shadcn` | Classic Shadcn/ui Neutral Zinc grayscale, crisp 1px borders, Lucide stroke icons & dual-ring focus states |

---

## Full Feature Matrix

| Category | Capabilities |
| :--- | :--- |
| **4-Tier Live FX & Dual-Currency Display** | **CFETS → ECB → Frankfurter → ExchangeRate-API** priority chain with finite range validation, site-wide `USD`/`CNY` codes, live RMB/USD conversions, one-click refresh & manual rate lock. |
| **Tri-Source Traffic & Custom Reset Day** | **CDT Official Billing** + **CMS Hybrid Window (`3600s` + `60s`)** + **15s Pure POSIX Probes + 6s Dual-Evidence Fast-Confirm**; auto-splits **China Mainland 20 GB (CNY)** vs **Non-Mainland 200 GB (USD)** pools, supports **custom traffic reset day (`1–28`, UTC+8)** & Shared Bandwidth `max(rx, tx)` mode. |
| **CDT Self-Check, Breakdown & Trap Audit** | `GetCdtServiceStatus` / `OpenCdtService` activation check & enablement, `ListCdtInternetTraffic` per-region & per-product GiB breakdown, plus read-only **Non-CDT `PayByTraffic` & `PayByBandwidth` (≥ 5 Mbps)** high-cost trap alerts. |
| **SWAS (Simple Application Server)** | Unified SWAS sub-view with multi-region discovery, monthly traffic-package telemetry (`ListInstancesTrafficPackages`) & **auto-stop guard** (10-min sync when active, zero overhead otherwise), power controls & firewall rule management. |
| **Multi-Tier Breaker, Cost Guard & Bandwidth Tiers** | **Stop & Notify**, **Soft Breaker** (unbind EIP / outbound SG block), **Pre-Cutoff Auto-Throttle** (default OFF, 85% → 50 Mbps), **Daily Cost Spike Guard** (`notify_only` / `throttle_5m` / `stop_charging`) & **Time-of-Day Scheduled Bandwidth Tiers** (never overrides active emergency throttles). |
| **Dual-Stack IPv6 & Multi-Domain DNS / DoH** | Primary ENI **IPv6** discovery (`AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP`) with privacy masking; **`A` / `AAAA` / `BOTH`** sync across **Cloudflare / AliDNS / DNSPod / HuaweiDNS** + **AliDNS & Cloudflare DoH `A`/`AAAA`** propagation verification. |
| **ECS Lifecycle OpenAPI Ops** | **Pay-As-You-Go Spec Resize (`ModifyInstanceSpec`)**, **Online/Offline Disk Resize (`ResizeDisk`)**, **SSH KeyPairs (`CreateKeyPair` one-time PEM / `ImportKeyPair` / `AttachKeyPair`)**, **Custom Images & Cross-Region Copy (`CreateImage` / `CopyImage`)**, plus rename, password reset, snapshots, OS reinstall & opt-in 3-template Cloud Assistant. |
| **RAM Policy Generator & 180-Day AK Audit** | **9-module interactive RAM Minimum-Privilege JSON Generator** with Account UID & Region resource ARN scoping (`acs:<service>:<region>:<uid>:*`) + `ram:ListAccessKeys` 180-day rotation audit. |
| **Spot & Hot Stock/Price Active Radar** | Persistent `DescribeAvailableResource` + `DescribeSpotPriceHistory` subscriptions evaluated every 5 min with cooldowns, proactively notifying Telegram / Bark / SMTP / Webhook. |
| **4-Step Lossless EIP Swap** | Inspects **12 cloud attributes** (`CommonBandwidthPackage`, billing, deletion protection) with strict instance-ownership validation; auto-enrolls new EIP, syncs DNS & retains old IP for 1-click rollback. |
| **Shift, Composite OR/AND & Budget Relay** | **Shift** (`0–24h` / `1–31` days / gap stop), **Balance** (hourly grid), **Composite** (Traffic / Duty / Spend with OR / AND), **Budget Relay / Equalize** (`RoundDownDiscount`, 4-step zero-disruption wizard) & cross-midnight **Single-Node Keep-Alive**. |
| **Health Probes & Hidden Cost Cleanup** | **TCP/HTTP/HTTPS Probes** with SSRF protection & auto-failover; **Hidden Cost Audit** for idle EIPs, unattached disks, orphan snapshots, `KeepCharging` stops & traffic traps with guarded cleanup. |
| **Batch Import, Diagnostics & Prometheus** | **Multi-Account CSV/JSON Batch Import**, **strictly allowlisted sanitized diagnostics (`ecs-controller-diagnostics.json`)**, and **Bearer-authenticated (`widget`/`read`/`control`), anonymized Prometheus `/metrics`**. |
| **Notifications, TG Inline Bot & Backups** | **SMTP**, **Two-Way Telegram Bot** (`/status` & `/fx` inline keyboards, two-step token-confirmed Stop / EIP Swap, `/rotations`, `/billing`, `/orphans`, `/probe`), **Bark**, **Webhook**, **Quiet Hours**, **Passkey** & **Argon2id + SecretBox** backups (`.ecsbkp` dry-run preview + SHA-256 verification). |

---

## Quick Deploy & Upgrade

### Option 1: Docker Compose (Recommended · Single Container)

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
      ECS_COOKIE_SECURE: "0"          # Set to "1" behind HTTPS reverse proxy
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
cp .env.example .env

# Pull prebuilt multi-arch GHCR image
./deploy.sh

# Or build directly from Go source
./deploy.sh --build
```

### Lossless Upgrade, Password Reset, Prometheus Scrape & Clean Reinstall

```bash
# Seamless in-place upgrade (auto-migrates SQLite while preserving all data, SWAS, watches & groups)
docker compose pull && docker compose up -d

# Reset forgotten admin password on host (without losing data)
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password

# Full removal including the controller_data volume (use this for a completely fresh reinstall)
docker compose down -v
# If a legacy ./data/data.sqlite exists in the cloned repo directory, remove it too so it is not re-migrated:
# rm -rf ./data/data.sqlite ./data/.secret_encryption.key

# Liveness, readiness & Prometheus /metrics scrape check (using a widget/read-scoped API Key)
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
curl -fsS -H "Authorization: Bearer <API_KEY>" http://127.0.0.1:43211/metrics
```

---

## Alibaba Cloud RAM Least-Privilege Policies

Never use your root account AccessKey. Create a dedicated RAM user in the [Alibaba Cloud RAM Console](https://ram.console.aliyun.com/) and attach a least-privilege policy.

> **✨ Built-In Interactive RAM Minimum-Privilege Policy Generator (Recommended in v4)**
> No need to assemble JSON manually! Open **Accounts & Billing / Security Audit → RAM Policy Generator** inside the console, toggle only the modules you need (`readonly`, `control`, `billing`, `eip`, `create_ops`, `sg`, `swas`, `alidns`, `ram_audit`), optionally scope regional services (`ecs`, `vpc`, `swas`) to your **Account UID & Regions** (`acs:<service>:<region>:<uid>:*`), copy the generated JSON directly into Alibaba Cloud RAM, and run the built-in `ram:ListAccessKeys` **180-day AK rotation audit**.

If you prefer creating policies before first login, use the static templates below:

### Plan A: Full-Featured Custom Policy JSON (Recommended)

<details open>
<summary><b>Click to collapse/expand Plan A JSON (Monitoring, CDT Status Check, Auto-Stop, Budget Relay, Orphan Cleanup, EIP Swap, Spot &amp; BSS)</b></summary>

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

</details>

<details>
<summary><b>Plan B: Minimal Guard Policy JSON (Monitoring + Start/Stop + Budget Relay only; blocks instance creation/deletion &amp; EIP purchase)</b></summary>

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
<summary><b>v3 &amp; v4 Optional Least-Privilege Add-On Tiers (Attach Only What You Use, or Use the Built-In Generator)</b></summary>
<br />

- **Tier 1 · Read-Only Insights, Radar & AK Audit** (Coupons/Resource Packages, Live Price Quote, Spot & Stock Radar, System Events, CMS Last Metrics, 180-Day RAM AK Audit):
  - `bssapi:QueryCashCoupons`, `bssopenapi:QueryCashCoupons`, `bssapi:QueryResourcePackageInstances`, `bssopenapi:QueryResourcePackageInstances`
  - `ecs:DescribePrice`, `ecs:DescribeSpotPriceHistory`, `ecs:DescribeInstanceHistoryEvents`, `cms:DescribeMetricLast`
  - `ram:ListAccessKeys`, `ram:GetUser`
- **Tier 2 · Security Group JIT & ECS Lifecycle Ops** (SG revoke, rename/password/auto-release, spec/disk resize, SSH KeyPairs, custom images/cross-region copy, snapshots/reinstall, or one-click CDT activation):
  - `ecs:DescribeSecurityGroups`, `ecs:RevokeSecurityGroup`, `ecs:ModifyInstanceAttribute`, `ecs:ModifyInstanceAutoReleaseTime`
  - `ecs:ModifyInstanceSpec`, `ecs:ResizeDisk`, `ecs:CreateSnapshot`, `ecs:ResetDisk`, `ecs:ReplaceSystemDisk`
  - `ecs:DescribeKeyPairs`, `ecs:CreateKeyPair`, `ecs:ImportKeyPair`, `ecs:AttachKeyPair`, `ecs:DetachKeyPair`
  - `ecs:CreateImage`, `ecs:CopyImage`, `ecs:DeleteImage`, `cdt:OpenCdtService`
- **Tier 3 · Simple Application Server (SWAS)** (Attach only if managing Alibaba Cloud SWAS instances, traffic packages & firewall rules):
  - `swas-open:ListRegions`, `swas-open:ListInstances`, `swas-open:ListInstancesTrafficPackages`
  - `swas-open:StartInstance`, `swas-open:StopInstance`, `swas-open:RebootInstance`
  - `swas-open:ListFirewallRules`, `swas-open:CreateFirewallRule`, `swas-open:CreateFirewallRules`, `swas-open:DeleteFirewallRule`
- **Tier 4 · Opt-In Cloud Assistant (High-Privilege Warning — Disabled by Default, Not Required Otherwise)**:
  - `ecs:DescribeCloudAssistantStatus`, `ecs:RunCommand`, `ecs:DescribeInvocationResults`
  - ⚠️ **Security Note**: `ecs:RunCommand` is high-privilege. Only grant it if you explicitly enable Cloud Assistant in System Settings; the backend enforces a strict 3-template built-in whitelist and rejects arbitrary shell commands.

</details>

---

## Usage & Interpretation Disclaimers

- **Independent CDT Pool Protection (China Mainland 20 GB vs Non-Mainland / International 200 GB) & Custom Reset Day**
  - The dashboard grand total is purely an aggregate overview; every pool is guarded independently by `effective_pool_usage >= pool_quota * cutoff_percent` (e.g., `200 GB × 95% = 190 GB` for Non-Mainland / International, `20 GB × 95% = 19 GB` for China Mainland). Parent account fingerprints (`sts:GetCallerIdentity`, stored hashed only) automatically split **China Mainland 20 GB domestic free CDT pools (CNY billing, no `$0.50` round-down)** and **Non-Mainland / International 200 GB free CDT pools (USD billing)**. Defaults to the 1st of each calendar month (UTC+8), with optional custom cycle reset days (`1–28`).
  - **Physical Non-Zero-Overshoot Boundary Disclaimer**: Effective usage takes `max(CDT official ledger, deduplicated CMS pool total, online 15s local probe)` and runs **6s dual-evidence fast-confirm** on threshold breach to filter isolated spikes. Because Alibaba Cloud CDT provides no native hard traffic cap and cloud-side telemetry has inherent propagation delay, **physical absolute zero-overshoot under extreme sustained high-bandwidth bursts cannot be guaranteed**, even with 15s probes and pre-cutoff auto-throttling. Reserve `90%–95%` headroom for `≤ 200 Mbps` links, or `85%–88%` + **15s POSIX probe + opt-in pre-cutoff auto-throttle** for `500–1000 Mbps` links.
- **Pre-Cutoff Auto-Throttle, Daily Cost Guard & Scheduled Bandwidth Precedence**
  - **Pre-Cutoff Auto-Bandwidth Throttling** defaults to OFF (`85% → 50 Mbps`), and **Daily Cost Spike Guard** defaults to `notify_only` (opt-in `throttle_5m` → `5 Mbps` or `stop_charging`). Whenever an emergency traffic or daily-cost throttle is active, **time-of-day scheduled bandwidth tiers will NEVER raise bandwidth above it**. All throttles automatically skip Shared Bandwidth Packages and fixed-bandwidth instances and restore cleanly on monthly reset or via 1-click manual restore.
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
| [Alibaba Cloud Official OpenAPI Explorer](https://next.api.aliyun.com/) & [`alibabacloud-go`](https://github.com/alibabacloud-go) SDKs | Alibaba Cloud | Apache-2.0 | Authoritative API contracts verified across both China and International sites: `CDT 2021-08-13`, `SWAS-OPEN 2020-06-01`, `Ecs 2014-05-26`, `BssOpenApi 2017-12-14`, `Vpc 2016-04-28`, `Cms 2019-01-01`, `Ram 2015-05-01`, `Alidns 2015-01-09` |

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
