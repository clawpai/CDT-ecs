<div align="center">

<img src="image/hero-banner.jpg" alt="CDT-ECS Hero Banner" width="100%" />

# CDT-ECS — Alibaba Cloud ECS & CDT Smart Traffic Guard & Multi-Node Orchestrator

**Tri-Source Guard (15s Probe + 6s Fast-Confirm) · Pre-Cutoff Auto-Throttle · Composite OR/AND & Budget Relay · Batch Bandwidth & Local Labeling · SG JIT & Home DDNS · Plan A GHCR Release Check · Unified Topbar & 12 Themes**

<p>
  <a href="README.MD">🇨🇳 简体中文</a> &nbsp;|&nbsp;
  <b>🇺🇸 English</b> &nbsp;|&nbsp;
  <a href="README.ja.md">🇯🇵 日本語</a>
</p>

[![Docker Image](https://img.shields.io/badge/GHCR-ghcr.io%2Fclawpai%2Fcdt--ecs-0ea5e9?style=for-the-badge&logo=docker&logoColor=white)](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)
[![Platform](https://img.shields.io/badge/Arch-linux%2Famd64%20%7C%20linux%2Farm64-10b981?style=for-the-badge&logo=linux&logoColor=white)](https://github.com/clawpai/CDT-ecs/actions)
[![Stack](https://img.shields.io/badge/Go%201.26%20%2B%20SQLite%20%2B%20Vue%203-f59e0b?style=for-the-badge&logo=go&logoColor=white)](#full-feature-matrix)
[![Themes](https://img.shields.io/badge/Themes-12%20Studio%20Styles-ec4899?style=for-the-badge)](#5-unified-pixel-locked-topbar-12-distinct-themes-bespoke-privacy-mosaics--global-umaru-logo)
[![License](https://img.shields.io/badge/License-MIT-8b5cf6?style=for-the-badge)](LICENSE)

<p>
  <a href="#live-screenshots--12-theme-studio">Screenshots</a> ·
  <a href="#whats-new-in-v3">New Features</a> ·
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
> **CDT-ECS** is a **single-container, zero-external-dependency, self-hosted operations console** purpose-built for Alibaba Cloud Pay-As-You-Go / Spot ECS instances and Cloud Data Transfer (CDT) free/tiered traffic pools.
>
> Powered by **pure static Go 1.26 (`CGO_ENABLED=0`) + embedded SQLite + Vue 3 + ECharts**, it runs with just tens of megabytes of RAM and stays **100% backward-compatible with existing SQLite volumes and legacy rotation configurations**. From protecting **China Mainland 20 GB (CNY, no round-down)** and **Non-Mainland / International 200 GB (USD)** free CDT pools to orchestrating multi-account International monthly budget relays, explicit multi-domain DNS bindings, 4-step lossless EIP swaps, and hidden cloud cost audits — everything runs inside one cohesive, multi-theme console.

<table>
  <tr>
    <td width="50%" valign="top">
      <h4>🛡️ Tri-Source Guard · Auto-Throttle &amp; Composite/Budget Relay</h4>
      Combines <b>CDT Ledger + CMS Hybrid Windows + 15s Pure POSIX Probes + 6s Dual-Evidence Fast-Confirm</b>. Supports opt-in <b>pre-cutoff auto-bandwidth throttling</b> (default off, 85% → 50 Mbps), multi-account monthly budget relay (<code>RoundDownDiscount</code>), and <b>Composite OR/AND Rotation</b>.
    </td>
    <td width="50%" valign="top">
      <h4>✨ 5-Scenario Wizard · Local Labeling &amp; Batch Bandwidth</h4>
      Zero-disruption 4-step wizard never overwrites legacy groups. Adds <b>local instance aliases, color dots, multi-tags, ops notes, global account pills, group-by-account view</b> (no cloud write permission needed, sync-safe), <b>batch bandwidth control (<code>modify_bandwidth</code>)</b>, batch tagging &amp; 1-click <code>ssh root@IP</code> copy.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🔍 Cost Audit · Health Probes &amp; Plan A GHCR Release Check</h4>
      One-click scan for idle EIPs, unattached disks, orphan snapshots &amp; <code>KeepCharging</code> stops; <b>TCP / HTTP / HTTPS</b> health probes with failover; plus <b>Plan A read-only GHCR release detection</b> (zero-privilege, no <code>docker.sock</code>) auto-detecting 7 deployment modes with lossless upgrade commands.
    </td>
    <td width="50%" valign="top">
      <h4>🎨 Unified Pixel-Locked Topbar · 12 Themes &amp; Global Umaru Logo</h4>
      Led by the default <b>Cozy Warm (Umaru)</b> theme, including the 12th <b>Shadcn UI</b> theme contributed by <a href="https://github.com/AiLi1337">@AiLi1337</a> (PR #2); unified pixel-locked topbar skeleton (0px shift across all 12 themes × 6 tabs), 24 light/dark modes, 11 bespoke SVG privacy mosaics &amp; 16 global Umaru avatars.
    </td>
  </tr>
</table>

> **Open-Source Lineage & Attribution (Fork Notice)**
> - **Original Foundation**: Traces back to **[`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)** (the pioneering Alibaba Cloud CDT traffic monitor & ECS automation console on NodeSeek) — created by **Qingning / 青柠** (NodeSeek `@qning` / GitHub [`@wang4386`](https://github.com/wang4386)), with contributors [`@xiamiyu123`](https://github.com/xiamiyu123), [`@260yinpan`](https://github.com/260yinpan), [`@GGBondHere`](https://github.com/GGBondHere), [`@imengying`](https://github.com/imengying), and [`@kfqkfy`](https://github.com/kfqkfy).
> - **Direct Fork Branch**: Forked directly from **`main` of [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller)** (evolved from `wang4386/CDT-Monitor`) — authored by [`@Kori1c`](https://github.com/Kori1c) and contributor [`@xixi-zhao`](https://github.com/xixi-zhao), preserving its single-binary Go + SQLite core, dual-source verification model, high-precision billing alignment, and one-click crystal-sand privacy masking.
> - **Multi-Node Orchestration Integration**: Deeply integrates core innovations from **`main` of [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management)** — authored by [`@BeacherZ`](https://github.com/BeacherZ) and contributor [`@PyGuy2`](https://github.com/PyGuy2) (4-step lossless EIP replacement with Shared Bandwidth Package re-enrollment, daily/monthly shift schedules with idle gap shutdown, single-node keep-alive windows, explicit multi-domain DNS bindings, pure POSIX probes, and standalone Bark notifications).
> - **Community Theme Contribution**: Special thanks to [`@AiLi1337`](https://github.com/AiLi1337) for contributing the 12th **Shadcn UI (Neutral Zinc)** theme design via PR #2.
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
      <br /><sub><b>Hidden Cloud Cost Audit</b> · Detects idle EIPs, unattached disks, orphan snapshots &amp; KeepCharging stops with monthly waste estimate</sub>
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
      <br /><sub><b>Explicit Multi-Domain DNS</b> · Bind multiple records to any node or group; never writes empty records during transitions</sub>
    </td>
  </tr>
</table>
<p align="center">
  <img src="image/07-bark-notifications.png" alt="Multi-Channel Notification Matrix & Bark" width="92%" />
  <br /><sub><b>4-Channel Event Matrix &amp; Standalone Bark</b> · SMTP / Telegram / Webhook / Bark routing with quiet hours &amp; critical alert bypass</sub>
</p>
</details>

---

## What's New in v3

### 1. Composite OR/AND Rotation (`composite`), Budget Relay (`budget`) & 4-Step Wizard
Built for Alibaba Cloud International small-bill cost control (commonly referenced around the `< $0.50 USD` monthly round-down reference line) and flexible multi-account rotation across traffic, duty duration, and spend — featuring 5 turnkey wizard scenarios:
- **100% Non-Destructive to Existing Setups**: The wizard exclusively creates a new, independent rotation group and never modifies or overwrites existing groups, keep-alive windows, or DNS records. Instances already in active groups are automatically locked against accidental conflicts.
- **Composite Condition Rotation (`composite` · OR / AND)**: Freely combine **Monthly Traffic Cap (N GB)**, **Consecutive Duty Duration** (seamless day/hour conversion, up to 31 days / 744h), and **Monthly Spend Cap** with either **OR (rotate & `StopCharging` when any enabled condition triggers)** or **AND (rotate only when all enabled conditions are met)**; supports `stop_all` or `keep_lowest` fallback when every member reaches its monthly ceiling.
- **Two Smart Budgeting Strategies (`budget`)**:
  - **Relay (`relay`, recommended)**: Set a per-account threshold (recommended `0.40–0.45 USD` to absorb 1–3h BSS billing lag). As the active account approaches the line, the controller automatically brings up the next healthy standby node, switches bound DNS smoothly, and stops the off-duty node with `StopCharging`.
  - **Equalize (`equalize`)**: Evaluates deduplicated monthly bills across accounts at hourly intervals and shifts duty to the lowest-spend account once the spread exceeds your hysteresis gap.
- **High-Precision Billing & End-of-Month Protection**: Automatically deduplicates bills under the same Alibaba Cloud parent account, supports conservative unposted-usage estimation, displays 4-decimal `RoundDownDiscount` & product breakdowns, lets you choose between `stop_all` (hard budget lock) or `keep_lowest` (availability fallback) when all members reach the cap, and resets automatically on the 1st of each month (UTC+8).

### 2. Hidden Cloud Cost Audit & Guarded One-Click Cleanup
Unexpected bills after stopping an instance usually come from forgotten hourly-billed resources. Under **Accounts & Billing → Hidden Cloud Cost Audit**, scan every configured account in one click:
- Detects **unassociated idle EIPs**, **unattached standalone disks (`Available`)**, **stale non-image orphan snapshots**, and **stopped ECS instances still in `KeepCharging` mode**, summarizing estimated monthly waste by currency (`USD` / `CNY`).
- Enforces strict pre-cleanup safety checks (region ownership, deletion protection flags, active EIP-swap retention locks) plus explicit user confirmation.

### 3. Periodic Service Health Probes (`TCP / HTTP / HTTPS`) & Auto-Failover
- Each rotation group can enable periodic **TCP**, **HTTP**, or **HTTPS** health checks with custom port/path, latency tracking, and built-in public IPv4 SSRF protection (blocking private, loopback, and cloud metadata ranges).
- Once consecutive failures hit your threshold, the controller alerts immediately and fails over cleanly to the next healthy standby node while refreshing all bound DNS records.

### 4. Deep Alibaba Cloud Ops Matrix, Real-Time Anti-Overshoot & Plan A Release Check (v3)
Built against official verified Alibaba Cloud OpenAPIs across both **China Mainland (`CNY`, 20 GB domestic free CDT pool, no `$0.50` round-down)** and **Non-Mainland / International (`USD`, 200 GB free CDT pool)** accounts:
- **15s Pure POSIX Probes + 6s Dual-Evidence Fast-Confirm & Opt-In Pre-Cutoff Auto-Throttle**:
  - Local traffic probes report every **15 seconds**, and immediately trigger a **6-second dual-evidence fast-confirm (`fast_confirm`)** upon threshold breach to sharply narrow burst overshoot windows.
  - **Opt-In Pre-Cutoff Auto-Bandwidth Throttling (default OFF)**: Defaults to **85% trigger → 50 Mbps cap** (must stay strictly below the cutoff threshold; e.g., throttling 1000 Mbps → 50 Mbps stretches remaining buffer runway ~20×). Automatically skips **Shared Bandwidth Packages** and **fixed-bandwidth** instances; auto-restores original peak bandwidth on the **1st of next month (UTC+8)** or via **1-click manual restore** in the instance drawer.
- **Plan A Read-Only GHCR Container Release Detection & Deployment-Aware Upgrade Guide**:
  - Strictly **zero-privilege single-container design** (**no `docker.sock` mount, no in-container online self-updater**). Queries GHCR OCI Registry v2 manifest digests + GitHub Actions builds read-only, displays a red-dot alert in **Settings / About** with a direct link to the [GHCR container package page](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs), auto-detects **7 deployment modes** (`docker_compose`, `deploy_script`, `docker_run`, `podman`, `kubernetes`, `systemd`, `source`) plus persistent volume status (flagging ephemeral storage warnings), and generates tailored lossless upgrade commands (disable for air-gapped hosts with `ECS_DISABLE_RELEASE_CHECK=1`).
- **Local Instance Labeling, Group-by-Account & Batch Bandwidth Control**: Set local display aliases (Unicode/Emoji supported, zero cloud write permission required, never overwritten by cloud sync, optional cloud rename sync), 8 color swatches, up to 8 custom tags, and 300-char ops notes; global color-coded **account pills** across table/card/rotation views with one-click **Group by Account**, tag filter chips, **batch tagging/coloring**, **batch bandwidth modification (`modify_bandwidth`)**, quick account remark/color edits without touching AccessKeys, **one-click `ssh root@IP` copy**, and purpose notes on accounts, DNS records, and rotation groups (auto-hidden in privacy mode).
- **Coupons, Resource Packages, PrePaid Expiry & System Events**: Unified dashboard for cash coupons (including trial credits), active resource packages, and PrePaid ECS instances expiring within 14 days (automated `14/7/3`-day and `<10%` alerts), plus `DescribeInstanceHistoryEvents` proactive alerts for planned reboots, hardware faults, and spot preemption notices.
- **Pre-Creation Real-Time Price Quote & Multi-Zone Spot Radar**: Live `DescribePrice` quotes before provisioning; scans 1-hour `DescribeSpotPriceHistory` across zones and automatically prioritizes the cheapest in-stock zone during Spot rebuilds.
- **Security Group Quick-Allow, JIT Auto-Revoke & Home DDNS Whitelist**: One-click allow current client IP, set `1h / 3h / 24h` auto-revoking temporary rules (JIT), sync a home DDNS hostname every 5 minutes, and highlight risky `0.0.0.0/0` rules.
- **ECS High-Frequency Ops Box & Opt-In Cloud Assistant (Default OFF)**: Rename instance, POST password reset, toggle `DeletionProtection`, schedule `AutoReleaseTime`, create auto-expiring temporary rollback snapshots, or safely reinstall OS matching CPU architecture; optional Cloud Assistant channel is **disabled by default** and strictly locked to 3 built-in safe templates (install/uninstall 15s probe, read-only host check) — zero arbitrary shell execution.
- **Lightweight Host Telemetry & Workflow Boosters**: CPU / Memory / Disk / Load panel in the instance drawer (reads zero-API local 15s probe `/proc` first, falls back to CMS `DescribeMetricLast`); **Budget Relay Dry-Run timeline simulator**, **batch account permission audit**, **dual-resolver DoH DNS propagation verifier (AliDNS + Cloudflare)**, **single-click Domain & Resolved IP copy (privacy-mask protected)**, **non-destructive `.ecsbkp` restore preview with SHA-256 tamper verification**, **daily spend spike alerts**, **alert storm coalescing (critical first)**, and **post-EIP-swap port probe & probe offline calibration**.

### 5. Unified Pixel-Locked Topbar, 12 Distinct Themes, Bespoke Privacy Mosaics & Global Umaru Logo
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
| **Tri-Source Traffic & POSIX Probe** | Combines **CDT Official Billing** + **CMS Hybrid Window (`3600s` + `60s`)** + **15s Pure POSIX Probes + 6s Dual-Evidence Fast-Confirm** (`#!/bin/sh`, zero Bash dependency, works on Debian/Ubuntu/Alpine/RHEL; auto-splits **China Mainland 20 GB CNY** vs **Non-Mainland / International 200 GB USD** free CDT pools; auto-configures `vnstat` 1-min flush aligned to UTC+8 calendar months; supports EIP `tx`-only and Shared Bandwidth Package `max(rx, tx)` modes with mid-month calibration and spike guards). |
| **Multi-Tier Breaker, Auto-Throttle & StopCharging** | Supports **Stop & Notify**, **Non-Disruptive Soft Breaker** (unbind EIP / exclusive outbound-blocking SG rule with 1st-of-month auto-recovery), **Alert Only**, and **Opt-In Pre-Cutoff Auto-Bandwidth Throttling** (default OFF; default 85% → 50 Mbps, skips Shared Bandwidth Packages & fixed-bandwidth instances, auto-restores on 1st of next month UTC+8 or via 1-click manual restore). Supports global and per-instance `StopCharging` vs `KeepCharging`. |
| **4-Step Lossless EIP Replacement** | Inspects **12 cloud attributes** (`BGP`/`BGP_PRO`, billing type, bandwidth, resource group, deletion protection, `CommonBandwidthPackage`) before swapping; auto-enrolls the new EIP into the original Shared Bandwidth Package and updates all bound DNS records; supports retaining the old IP for one-click lossless rollback. |
| **Shift Schedules & Traffic Balancing** | **Shift**: `00:00–24:00` daily timetables, `1–31` monthly calendars (stackable with daily windows), fixed-hour rotation, idle gap full-stop, and automatic skip on stuck startup (`3×` / `180s`).<br>**Balance**: `1/3/6/12/24h` top-of-hour evaluation, manual trigger, per-member off-duty policy (`keep`/`stop`), and 10s fast-poll convergence. |
| **Single-Node Keep-Alive Windows** | Independent daily time window (supports `24:00` and cross-midnight ranges like `20:00–06:00`) intersected with monthly day range (`1–31`); silent off-window stops without false alerts; automatically yields when joining a rotation group. |
| **Local Labeling & Account Grouping** | **Local instance aliases** (no cloud write IAM needed, sync-safe), 8 color tags, up to 8 custom tags, ops notes & **batch tagging/coloring**; global color-coded **account pills**, one-click **Group by Account**, **one-click `ssh root@IP` copy**, and privacy-masked notes for accounts, DNS records & rotation groups. |
| **Composite Rotation (OR / AND)** | Combine **Traffic Cap (N GB)**, **Consecutive Duty Duration** (day/hour conversion, ≤ 744h) & **Monthly Budget Cap** with **OR (rotate on any)** or **AND (rotate when all met)** logic, `StopCharging` handoff, exhaustion fallback (`stop_all`/`keep_lowest`) & 5th wizard scenario. |
| **Budget Relay & 4-Step Wizard** | Multi-account `budget` mode (`relay` / `equalize`) + 4-step wizard; deduplicated parent-account billing, unposted estimate, 4-decimal `RoundDownDiscount`, exhaustion policy (`stop_all` / `keep_lowest`), monthly reset, and multi-pool runway forecasts. |
| **Health Probes & Orphan Cost Audit** | **TCP/HTTP/HTTPS Health Probes** with SSRF guard, latency metrics, and auto-failover.<br>**Hidden Cost Audit** for idle EIPs, unattached disks, orphan snapshots, and `KeepCharging` stops with guarded cleanup. |
| **Explicit Multi-Domain DNS & DoH** | Supports **Cloudflare / Alibaba Cloud DNS / Tencent DNSPod / Huawei Cloud DNS** with read-only connectivity tests; bind multiple subdomains or `@` to any instance or group, **single-click copy domains & resolved IPs** (blocked in privacy mode), and verify propagation via **AliDNS + Cloudflare DoH**; never writes empty records during transitions. |
| **SG JIT, ECS Ops & Cloud Assistant** | **Security Group Quick-Allow**: one-click client IP allow, `1–24h` JIT auto-revoke, 5-min Home DDNS whitelist & risky `0.0.0.0/0` alerts.<br>**ECS Ops**: rename, POST password reset, `DeletionProtection`, `AutoReleaseTime`, auto-expiring snapshots / rollback, arch-matched OS reinstall; **Opt-In Cloud Assistant** (default OFF, strict 3-template safe whitelist). |
| **Coupons, Price Quotes & Telemetry** | **Cash Coupons / Resource Packages / PrePaid Expiry** dashboard & `DescribeInstanceHistoryEvents` alerts; live **`DescribePrice`** quotes & **Spot Price Radar**; lightweight **CPU/Mem/Disk telemetry** (probe `/proc` first, CMS fallback), **daily bill spike alerts**, and **batch account permission audit**. |
| **Batch Ops & Multi-Spec Spot Rebuild** | Multi-select **Start / StopCharging / Reboot / Batch Modify Bandwidth (`modify_bandwidth`) / Stop Pref / Maintenance Takeover**, plus one-click `SSH Config` & `CSV` export. Spot rebuild templates support **fallback instance types (`FallbackInstanceTypes`) & Spot-radar-guided cheapest-zone failover**. |
| **Plan A Read-Only GHCR Release Check** | Zero-privilege single-container architecture (no `docker.sock`, no online updater); read-only GHCR digest check with red-dot jump to the GHCR package page, auto-detects **7 deployment modes** (`docker_compose` / `deploy_script` / `docker_run` / `podman` / `kubernetes` / `systemd` / `source`) + persistent volume status, and generates tailored lossless upgrade commands (`ECS_DISABLE_RELEASE_CHECK=1` to opt out). |
| **Billing Center (BSS)** | China (`CNY`) & International (`USD`) balance, monthly overview, pretax/discount/round-down/outstanding breakdown, 7/14/30-day item bills, cross-region deduplication, low-balance alerts, daily spike alerts & **Budget Relay Dry-Run simulator**. |
| **Quiet Hours, Passkey, TG Bot & Backups** | **SMTP**, **Two-Way Telegram Bot** (`/rotations`, `/billing`, inline actions & probe calibration), **Standalone Bark**, **Webhook**, **Alert Storm Coalescing** & **Quiet Hours**; **Multi-Device Passkey**, scoped API keys & **Argon2id + SecretBox** backups (`.ecsbkp` with **dry-run preview & SHA-256 tamper guard**). |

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

### Lossless Upgrade, Password Reset & Full Uninstall / Clean Reinstall

```bash
# Seamless in-place upgrade (auto-migrates SQLite while preserving all data & groups)
docker compose pull && docker compose up -d

# Reset forgotten admin password on host (without losing data)
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password

# Full removal including the controller_data volume (use this for a completely fresh reinstall)
docker compose down -v
# If a legacy ./data/data.sqlite exists in the cloned repo directory, remove it too so it is not re-migrated:
# rm -rf ./data/data.sqlite ./data/.secret_encryption.key

# Liveness & readiness probes (compatible with Uptime Kuma)
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
```

---

## Alibaba Cloud RAM Least-Privilege Policies

Never use your root account AccessKey. Create a dedicated RAM user in the [Alibaba Cloud RAM Console](https://ram.console.aliyun.com/) and attach one of the policies below:

### Plan A: Full-Featured Custom Policy JSON (Recommended)

<details open>
<summary><b>Click to collapse/expand Plan A JSON (Monitoring, Auto-Stop, Budget Relay, Orphan Cleanup, EIP Swap, Spot &amp; BSS)</b></summary>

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
<summary><b>v3 Optional Least-Privilege Add-On Tiers (Attach Only What You Use)</b></summary>
<br />

- **Tier 1 · Read-Only Insights** (Coupons/Resource Packages, Live Price Quote, Spot Radar, System Maintenance Events, CMS Last Metrics):
  - `bssapi:QueryCashCoupons`, `bssopenapi:QueryCashCoupons`, `bssapi:QueryResourcePackageInstances`, `bssopenapi:QueryResourcePackageInstances`
  - `ecs:DescribePrice`, `ecs:DescribeSpotPriceHistory`, `ecs:DescribeInstanceHistoryEvents`
  - `cms:DescribeMetricLast`
- **Tier 2 · Security Group JIT & ECS Ops** (Attach only if using SG quick-revoke, rename/password/auto-release, snapshots/rollback, or OS reinstall):
  - `ecs:RevokeSecurityGroup`, `ecs:ModifyInstanceAttribute`, `ecs:ModifyInstanceAutoReleaseTime`
  - `ecs:CreateSnapshot`, `ecs:ResetDisk`, `ecs:ReplaceSystemDisk`
- **Tier 3 · Opt-In Cloud Assistant (High-Privilege Warning — Disabled by Default, Not Required Otherwise)**:
  - `ecs:DescribeCloudAssistantStatus`, `ecs:RunCommand`, `ecs:DescribeInvocationResults`
  - ⚠️ **Security Note**: `ecs:RunCommand` is high-privilege. Only grant it if you explicitly enable Cloud Assistant in System Settings; the backend enforces a strict 3-template built-in whitelist and rejects arbitrary shell commands.

</details>

---

## Usage & Interpretation Disclaimers

- **Independent CDT Pool Protection (China Mainland 20 GB vs Non-Mainland / International 200 GB)**
  - The dashboard grand total is purely an aggregate overview; every pool is guarded independently by `effective_pool_usage >= pool_quota * cutoff_percent` (e.g., `200 GB × 95% = 190 GB` for Non-Mainland / International, `20 GB × 95% = 19 GB` for China Mainland). Parent account fingerprints (`sts:GetCallerIdentity`, stored hashed only) automatically split **China Mainland 20 GB domestic free CDT pools (CNY billing, no `$0.50` round-down)** and **Non-Mainland / International 200 GB free CDT pools (USD billing)**. Multiple RAM keys under the same parent account can share a custom Pool Name; never merge distinct Alibaba Cloud accounts.
  - **Physical Non-Zero-Overshoot Boundary Disclaimer**: Effective usage takes `max(CDT official ledger, deduplicated CMS pool total, online 15s local probe)` and runs **6s dual-evidence fast-confirm** on threshold breach to filter isolated spikes. Because Alibaba Cloud CDT provides no native hard traffic cap and cloud-side telemetry has inherent propagation delay, **physical absolute zero-overshoot under extreme sustained high-bandwidth bursts cannot be guaranteed**, even with 15s probes and pre-cutoff auto-throttling. Reserve `90%–95%` headroom for `≤ 200 Mbps` links, or `85%–88%` + **15s POSIX probe + opt-in pre-cutoff auto-throttle** for `500–1000 Mbps` links.
- **Opt-In Pre-Cutoff Auto-Bandwidth Throttling (Default OFF)**
  - Disabled by default (`auto_throttle_enabled = 0`); defaults to triggering at **85%** (strictly below the cutoff line) and temporarily capping bandwidth to **50 Mbps**. Applies only to standalone public IP / standalone EIP instances and **automatically skips Shared Bandwidth Packages and fixed-bandwidth instances**. Original peak bandwidth is **automatically restored on the 1st of next month (UTC+8)** or anytime via **1-click manual restore** in the instance drawer.
- **Alibaba Cloud International `$0.50 USD` Round-Down Non-Guarantee Disclaimer**
  - **Important Disclaimer**: Alibaba Cloud's billing round-down (`RoundDownDiscount`) behavior is dynamically governed by Alibaba Cloud's own billing rules. **This console does NOT guarantee that any account will receive `$0.50 USD` or any other bill round-down**, and **China Mainland (CNY) accounts do not have a `$0.50` round-down mechanism**. The core purpose of budget relay is to enforce your per-account spend cap and automatically rotate across standby accounts; pairing a `0.40–0.45 USD` threshold with conservative unposted estimation, `StopCharging`, and end-of-month Hidden Cloud Cost Audits provides the strongest cost control.
- **15s Pure POSIX Local Probes & Shared Bandwidth Mode**
  - Generate one-click install/uninstall commands under **Instances → Details → Local Traffic Probe** (15s periodic reporting + 6s dual-evidence fast-confirm). When running behind a reverse-proxy subpath, configure `public_url` under **Settings → Collection & Billing** for accurate install commands.
  - Standalone EIPs default to **outbound `tx` only**; instances inside a Shared Bandwidth Package can switch to **`max(rx, tx)` bidirectional peak**, with interactive mid-month calibration against live cloud traffic.
- **Plan A Read-Only GHCR Release Detection & Security Boundary**
  - CDT-ECS stays strictly zero-privilege: **it never mounts `docker.sock` and never runs an in-container online updater**. **Settings → About** checks GHCR OCI manifest digests read-only, surfaces a red-dot link to the GHCR package page when a newer image is published, detects 7 deployment modes plus persistent volume status (warning if ephemeral storage is detected), and outputs tailored lossless upgrade commands. Set `ECS_DISABLE_RELEASE_CHECK=1` to disable outbound release checks completely in air-gapped environments.
- **4-Step Lossless EIP Swap & Explicit Multi-Domain DNS Protection**
  - Only standalone Pay-As-You-Go (`PostPaid`) EIPs support one-click EIP swap (fixed public IPs and PrePaid EIPs are safely blocked). Choose **"Retain Old IP"** to verify connectivity and DNS updates before releasing the old EIP (note that idle unassociated EIPs accrue minor hourly holding fees until released).
- **One-Click Privacy Mask & Encrypted Backups**
  - The top-right **Privacy Mask** obscures all IPs, key prefixes, instance IDs, domains, upgrade commands, and notes with bespoke theme-matched SVG mosaics for safe sharing (still watch your browser URL bar).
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

## Development & Verification

```bash
# Go vet & race detector across all 8 packages
go vet ./...
go test -race -count=1 ./...

# Frontend logic, 12-theme contract, global Umaru logo & privacy mask tests (129 tests)
node --test tests/*.cjs

# Multi-viewport headless Chrome privacy & responsive layout audit
node tests/browser/privacy.cjs
```

---

## Upstream Credits & Open-Source Attributions

This project builds upon the open-source work, architecture, and libraries below. Deepest thanks to every original author and contributor:

### 1. Upstream Core Projects

| Repository | Original Authors & Contributors | License | Lineage & Feature Attribution |
| :--- | :--- | :---: | :--- |
| [`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor) (`main`) | **青柠** (NodeSeek `@qning` / [`@wang4386`](https://github.com/wang4386)), [`@xiamiyu123`](https://github.com/xiamiyu123), [`@260yinpan`](https://github.com/260yinpan), [`@GGBondHere`](https://github.com/GGBondHere), [`@imengying`](https://github.com/imengying), [`@kfqkfy`](https://github.com/kfqkfy) | MIT | Pioneering single-binary Go + SQLite Alibaba Cloud CDT monitor & ECS automation console (first CDT panel on NodeSeek); laid the foundation for shared-pool deduplication, `KeepCharging`/`StopCharging`, CNY/USD billing cache, scoped API keys, S3/WebDAV backups & multi-channel notifications |
| [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller) (`main`) | [`@Kori1c`](https://github.com/Kori1c), [`@xixi-zhao`](https://github.com/xixi-zhao) | MIT | Evolved from `wang4386/CDT-Monitor` with dual CMS + CDT verification, ECS creation wizard & managed EIP swaps, Passkey login, 6-decimal billing precision alignment, journal log motion & one-click crystal-sand privacy masking |
| [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management) (`main`) | [`@BeacherZ`](https://github.com/BeacherZ), [`@PyGuy2`](https://github.com/PyGuy2) | MIT | 4-step lossless EIP replacement (Shared Bandwidth Package re-join & old-IP rollback), shift schedules (`0–24h` / `1–31` days / gap stop / stuck-boot failover), hourly traffic balancing, single-node keep-alive windows, explicit multi-domain DNS bindings, `vnStat` minute probe calibration & standalone Bark alerts |
| Community PR #2 Theme | [`@AiLi1337`](https://github.com/AiLi1337) | MIT | Contributed the 12th **Shadcn UI (Neutral Zinc)** grayscale theme palette, 1px hairline border spec & dual-ring focus system |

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
