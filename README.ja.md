<div align="center">

# CDT-ECS — Alibaba Cloud ECS · SWAS & CDT スマート通信量ガード＆マルチノード編排コンソール

**4段階公式リアルタイム為替 · デュアルスタック IPv6 & AAAA DDNS · SWAS 統合管理 · CDT 自己診断＆高課金罠監査 · 時間帯別帯域＆日次費用ガード · 対話型 RAM ポリシー生成 · 12テーマ**

<p>
  <a href="README.MD">🇨🇳 简体中文</a> &nbsp;|&nbsp;
  <a href="README.en.md">🇺🇸 English</a> &nbsp;|&nbsp;
  <b>🇯🇵 日本語</b>
</p>

[![Docker Image](https://img.shields.io/badge/GHCR-ghcr.io%2Fclawpai%2Fcdt--ecs-0ea5e9?style=for-the-badge&logo=docker&logoColor=white)](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)
[![Platform](https://img.shields.io/badge/Arch-linux%2Famd64%20%7C%20linux%2Farm64-10b981?style=for-the-badge&logo=linux&logoColor=white)](https://github.com/clawpai/CDT-ecs/actions)
[![Stack](https://img.shields.io/badge/Go%201.26%20%2B%20SQLite%20%2B%20Vue%203-f59e0b?style=for-the-badge&logo=go&logoColor=white)](#全機能一覧マトリクス)
[![Themes](https://img.shields.io/badge/Themes-12%20Studio%20Styles-ec4899?style=for-the-badge)](#7-統一ピクセル固定トップバー12種類のテーマ専用マスク模様グローバルうまるアイコン)
[![Prometheus](https://img.shields.io/badge/Prometheus-%2Fmetrics-e6522c?style=for-the-badge&logo=prometheus&logoColor=white)](#4-費用通信量ガード強化telegram-インライン操作一括インポート匿名診断と-prometheus-metrics)
[![License](https://img.shields.io/badge/License-MIT-8b5cf6?style=for-the-badge)](LICENSE)

<p>
  <a href="#実機スクリーンショット--12テーマスタジオ">実機画面</a> ·
  <a href="#v4-主要新機能ハイライト">v4 新機能</a> ·
  <a href="#全機能一覧マトリクス">全機能一覧</a> ·
  <a href="#クイックデプロイ--無停止アップグレード">導入手順</a> ·
  <a href="#alibaba-cloud-ram-最小権限ポリシー">RAM 権限</a> ·
  <a href="#ご利用と判読上の注意事項">注意事項・免責</a> ·
  <a href="#環境変数リファレンス">環境変数</a> ·
  <a href="#ソースコード帰属とオープンソース謝辞">著作権・謝辞</a>
</p>

</div>

---

> ### プロジェクト概要
> **CDT-ECS** は、Alibaba Cloud（アリババクラウド）の従量課金 / スポット **ECS**、**Simple Application Server（SWAS / 軽量応用サーバー）** および **CDT（Cloud Data Transfer）** 無料・段階制トラフィック枠向けに開発された、**単一コンテナ・外部依存ゼロのセルフホスト運用コンソール**です。
>
> **純 Go 1.26（CGO レス静的バイナリ）＋組み込み SQLite ＋ Vue 3 ＋ ECharts** で構築されており、わずか数十 MB のメモリで軽快に動作。**既存の SQLite データボリュームや旧ローテーション設定と 100% 後方互換**を保ちます。**中国本土 20 GB（CNY・端数切捨てなし）**と**非中国本土 / 国際版 200 GB（USD）**の無料 CDT 枠の超過防止から、4段階公式リアルタイム為替換算、デュアルスタック IPv6＆`AAAA`/`BOTH` DDNS 同期、SWAS 月次通信量パック自動停止、ECS ライフサイクル拡張、国際版複数アカウントの月額予算リレー、4ステップ無損失 EIP 交換、隠れ課金＆高単価トラフィック罠監査まで、洗練されたマルチテーマ UI で一元管理できます。

<table>
  <tr>
    <td width="50%" valign="top">
      <h4>💱 4段階公式為替 · デュアルスタック IPv6 &amp; AAAA DDNS</h4>
      <b>CFETS（中国外貨取引センター）→ ECB（欧州中央銀行）→ Frankfurter → ExchangeRate-API</b> の4段階フォールバックで全画面に <code>USD</code>/<code>CNY</code> 通貨コード＆リアルタイム換算を表示；ECS 主 ENI の <b>IPv6</b> を自動検出し、4社 DNS の <b><code>A</code> / <code>AAAA</code> / <code>BOTH</code></b> 同期と DoH <code>AAAA</code> 検証に対応。
    </td>
    <td width="50%" valign="top">
      <h4>🌐 CDT 開通自己診断 · SWAS 統合管理＆高課金罠監査</h4>
      <b>CDT サービス開通状態の自己診断/ワンクリック有効化</b>・リージョン別通信量内訳に加え、<b>未開通 CDT 課金</b>や <b><code>PayByBandwidth</code> 固定帯域の罠</b>を検出；<b>SWAS 軽量応用サーバー</b>統合サブビューで月次通信量パック自動停止・電源操作・ファイアウォール規則を管理。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🛡️ 3系統ガード · 任意リセット日 · 日次費用＆時間帯帯域</h4>
      <b>CDT 台帳 ＋ CMS ハイブリッド窓 ＋ 15秒純 POSIX プローブ ＋ 6秒二重確認</b>を統合；<b>カスタム集計リセット日（1〜28日）</b>、<b>日次費用急増時の自動帯域制限（5 Mbps）/ <code>StopCharging</code> 停止</b>、<b>時間帯別帯域スケジュール</b>、複合条件＆予算リレーを搭載。
    </td>
    <td width="50%" valign="top">
      <h4>⚙️ ECS ライフサイクル拡張 · RAM ポリシー生成＆在庫レーダー</h4>
      従量 ECS の<b>スペック変更</b>・<b>ディスク拡張（オンライン/オフライン）</b>・<b>SSH キーペア</b>（使い切り PEM はログ非保存）・<b>カスタムイメージ/別リージョン複製</b>に対応；<b>対話型 RAM 最小権限 JSON 生成器</b>、180日 AK 監査、<b>Spot / 人気構成の在庫・低価格能動レーダー</b>を内蔵。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🤖 TG インライン操作 · 一括導入 · 匿名診断＆Prometheus</h4>
      Telegram Bot に <b><code>/status</code>・<code>/fx</code> インラインキーボード</b>を追加（停止・EIP 交換は期限付き使い切りトークンで二段階確認）；<b>複数アカウント CSV / JSON 一括インポート</b>、<b>厳格ホワイトリスト脱敏診断バンドル出力</b>、Bearer 認証＆ラベル匿名化 <b>Prometheus <code>/metrics</code></b> に対応。
    </td>
    <td width="50%" valign="top">
      <h4>🎨 統一固定トップバー · 12テーマ · Plan A 版検知</h4>
      デフォルトの<b>クラシック暖色（うまる）</b>を筆頭に、コミュニティ PR #2（<a href="https://github.com/AiLi1337">@AiLi1337</a>）提供の第 12 テーマ <b>Shadcn UI</b> を収録。全 12 テーマ × 6 タブで 0px ずれの統一トップバー、11 種専用 SVG マスク、16 種うまるアバター、ゼロ特権 <b>Plan A GHCR 更新検知</b>を搭載。
    </td>
  </tr>
</table>

> **オープンソース系譜と謝辞（Fork 宣言・著作権表記）**
> - **初代オープンソース基盤**：**[`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)**（NodeSeek 初のアリババクラウド CDT 監視＆ECS 自動制御パネル）に由来 — 原作者 **青柠**（NodeSeek `@qning` / GitHub [`@wang4386`](https://github.com/wang4386)）、および貢献者 [`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy)。v4 でも同リポジトリの CDT トラフィック保護コンセプトおよび IPv6 ネットワークインターフェース検出の着想を参照しています。
> - **直接 Fork ブランチ**：本プロジェクトは **[`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller) の `main` ブランチから直接 Fork**（`wang4386/CDT-Monitor` をベースに発展）— 作者 [`@Kori1c`](https://github.com/Kori1c) および貢献者 [`@xixi-zhao`](https://github.com/xixi-zhao)。単一バイナリ Go + SQLite 構成、多系統検証モデル、高精度請求書整合、ワンクリック晶砂プライバシーマスクを継承しています。
> - **マルチノード編排の統合**：さらに **[`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management) の `main` ブランチ**の中核機能を深く統合 — 原作者 [`@BeacherZ`](https://github.com/BeacherZ) および貢献者 [`@PyGuy2`](https://github.com/PyGuy2)（共有帯域パッケージ自動再加入付き4ステップ無損失 EIP 交換、日次/月次シフト表＆空き時間停止、単機キープアライブ時間帯、明示的マルチドメイン DNS 紐付け、純 POSIX プローブ、独立 Bark 通知）。
> - **コミュニティテーマ貢献**：PR #2 にて第 12 テーマ **Shadcn UI（Neutral Zinc）** のデザインを提供いただいた [`@AiLi1337`](https://github.com/AiLi1337) に感謝いたします。
> - **公式 OpenAPI 仕様準拠**：v4 の新規クラウド機能はすべて **[Alibaba Cloud 公式 OpenAPI Explorer](https://next.api.aliyun.com/) および [`alibabacloud-go`](https://github.com/alibabacloud-go) SDK**（`CDT 2021-08-13`、`SWAS-OPEN 2020-06-01`、`Ecs 2014-05-26`、`BssOpenApi 2017-12-14`、`Vpc 2016-04-28`、`Cms 2019-01-01`、`Ram 2015-05-01`、`Alidns 2015-01-09`）の中国版・国際版双方の公式仕様に基づき検証しています。
> - **統合リファクタリング＆セキュリティ強化**：[`@clawpai`](https://github.com/clawpai)（詳細は末尾の[ソースコード帰属とオープンソース謝辞](#ソースコード帰属とオープンソース謝辞)をご参照ください）。3名の上流原作者（**青柠 `@wang4386`**、**`@Kori1c`**、**`@BeacherZ`**）および全コミュニティ貢献者に心より感謝申し上げます。本プロジェクトは引き続き [MIT License](LICENSE) の下で公開されます。

---

## 実機スクリーンショット & 12テーマスタジオ

> **プライバシー保護について**：以下のスクリーンショットはすべて **RFC 5737 / RFC 2606 のドキュメント用アドレス**（`203.0.113.x`、`198.51.100.x`、`example.com`）を用いてローカル生成し、画像メタデータを完全削除しています。実在のクラウド情報や個人情報は一切含まれていません。

### 1. デフォルト第1テーマ（クラシック暖色 · うまる）＆ 12テーマギャラリー

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/01-dashboard-dark.png" alt="デフォルトテーマ：クラシック暖色（うまる・ダーク）" />
      <br /><sub><b>デフォルトテーマ #1：クラシック暖色（うまる · ダーク）</b> · プール別ガード、24h/30d 推移、多通貨請求サマリー</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/02-dashboard-masked-light.png" alt="デフォルトテーマ：クラシック暖色（うまる・ライト＋ワンクリックマスク）" />
      <br /><sub><b>デフォルトテーマ #1：クラシック暖色（うまる · ライト＋晶砂マスク）</b> · IP・キー・備考を一括モザイク保護</sub>
    </td>
  </tr>
</table>

<p align="center">
  <img src="image/08-theme-studio-gallery.webp" alt="12種類の独立テーマスタジオ一覧" width="96%" />
  <br /><sub><b>12種類の独立テーマビジュアルスタジオ</b> · クラシック暖色（うまる）、スイスミニマル、軌道 HUD、純バウハウス、リキッドグラス、オーロラプリズム、サイバーネオン、アトリエゴールド、翠竹和紙、深海潮汐、桜霧和紙、Shadcn UI をリロードなしで即時切替</sub>
</p>

### 2. 新規追加3テーマ ＆ 主要機能プレビュー

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/09-theme-botanical-light.webp" alt="新テーマ：翠竹林風 Nordic Sage ライト" />
      <br /><sub><b>新テーマ：翠竹林風（Nordic Sage · ライト）</b> · 京都の翠竹と宣紙の質感、翡翠の葉脈とシダーの温もり</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/10-theme-oceanic-dark.webp" alt="新テーマ：深海潮汐 Abyssal Tide ダーク" />
      <br /><sub><b>新テーマ：深海潮汐（Abyssal Tide · ダーク）</b> · マリアナ海溝ブルー、ソナー波紋と高視認シアンチャート</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/11-theme-sakura-light.webp" alt="新テーマ：桜霧和紙 Washi Sakura ライト" />
      <br /><sub><b>新テーマ：桜霧和紙（Washi Sakura · ライト）</b> · 越前和紙の温調、夜桜金箔漆器のヒーローと高コントラスト配色</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/12-budget-relay-rotation.webp" alt="複数アカウント月額予算リレー＆ヘルスプローブ" />
      <br /><sub><b>月額予算リレー（$0.50 ライン対応）</b> · 重複除外プール＆請求残日数予測、公式端数切捨て表示、業務プローブ状態</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/13-rotation-wizard.webp" alt="4ステップ一括ローテーション設定ウィザード" />
      <br /><sub><b>4ステップ一括ローテーションウィザード（5大テンプレート）</b> · 複合条件(OR/AND)・予算リレー・流量均等化・シフト・HA に対応し既存設定を完全保護</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/14-orphan-resource-audit.webp" alt="クラウド隠れ課金ヘルスチェック＆安全クリーンアップ" />
      <br /><sub><b>クラウド隠れ課金ヘルスチェック</b> · 遊休 EIP・未マウントディスク・孤立スナップショット・通常停止課金・未開通 CDT / 固定帯域罠を一括検出</sub>
    </td>
  </tr>
</table>

<details>
<summary><b>クリックして展開：その他の定番運用画面（インスタンスカード / 4ステップ EIP 交換 / シフト表 / 明示的 DNS / Bark 通知）</b></summary>
<br />
<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/03-instances-cards.png" alt="インスタンスカード表示" />
      <br /><sub><b>インスタンスカード表示</b> · 所属ラベル、関連ドメイン、節約停止警告、旧 IP ロールバック、ドラッグ並び替え</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/04-eip-wizard.png" alt="4ステップ無損失 EIP 交換ウィザード" />
      <br /><sub><b>4ステップ無損失 EIP 交換</b> · 12項目のクラウド属性照合、共有帯域パッケージ自動再加入、旧 IP 保持ロールバック</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/05-rotation-keepalive.png" alt="シフト表＆毎時トラフィック均等化" />
      <br /><sub><b>シフト表 &amp; トラフィック均等化</b> · 24時間シフト表、1〜31日カレンダー、待機時ポリシー、単機キープアライブ</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/06-dns-bindings.png" alt="明示的マルチドメイン DNS バインディング" />
      <br /><sub><b>明示的マルチドメイン DNS</b> · デュアルスタック A / AAAA / BOTH 紐付け＆DoH 検証に対応し、停止/切替時も空書きを防止</sub>
    </td>
  </tr>
</table>
<p align="center">
  <img src="image/07-bark-notifications.png" alt="4チャネル通知マトリクスと独立 Bark 設定" width="92%" />
  <br /><sub><b>4チャネルイベント配信マトリクス &amp; 独立 Bark 通知</b> · メール / Telegram / Webhook / Bark 配信と夜間おやすみモード</sub>
</p>
</details>

---

## v4 主要新機能ハイライト

### 1. 4段階公式リアルタイム為替エンジン ＆ デュアルスタック IPv6 / `AAAA`・`BOTH` DDNS 同期
- **4段階公式為替フォールバックエンジン**：優先順に **① CFETS（中国外貨取引センター `ccpr.json`） → ② ECB（欧州中央銀行 `eurofxref-daily.xml`） → ③ Frankfurter (ECB) → ④ ExchangeRate-API** から `USD/CNY` 実勢レートを取得（`1 < rate < 20` 妥当性検証・5秒安全タイムアウト内蔵）。未変更の既存 DB を自動有効化し、手動レート固定（`fx_manual`）および画面 / Telegram `/fx` からの**ワンクリック為替更新**に対応。
- **全画面の通貨コード明示＆リアルタイム人民元/米ドル換算**：ダッシュボード・残高・明細・予算リレー・リアルタイム見積・価格レーダーの全金額に `USD` / `CNY` を明記し、レート出典・日付と双方向換算額を同時表示。
- **デュアルスタック IPv6 自動検出＆プライバシーマスク保護**：ECS 同期時に `AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP` を自動付与して主 ENI の `Ipv6Sets` を取得し、一覧・詳細ドロワーへ表示（プライバシーマスク中は IPv6 も自動モザイク＆コピー防止）。
- **4社 DNS の `A` / `AAAA` / `BOTH` 同期＆DoH `AAAA` 伝播検証**：**Cloudflare・Alibaba Cloud DNS・Tencent Cloud DNSPod・Huawei Cloud DNS** の全社で `A`（IPv4）・`AAAA`（IPv6）・`BOTH`（公衆 IPv4/IPv6 を自動仕分けし `TXT`/`CNAME` 等を保持したまま同時同期）に対応。内蔵の **AliDNS + Cloudflare DoH 伝播検証**も `A`・`AAAA` 両方をサポート。

### 2. CDT サービス自己診断・リージョン別内訳・高課金罠監査 ＆ SWAS 軽量応用サーバー統合管理
- **CDT 開通状態自己診断＆ワンクリック開通**：公式 `CDT 2021-08-13` の `GetCdtServiceStatus`（およびクロスボーダー `GetCdtCbServiceStatus`）で開通状態を検査・キャッシュ（`cdt_status_cache`）し、未開通アカウントはパネル内から `OpenCdtService` でワンクリック開通可能（Dry-Run モード完全遵守）。
- **リージョン別 / プロダクト別 CDT 通信量ブレークダウン**：`ListCdtInternetTraffic` の `TrafficDetails`・`ProductTrafficDetails` を GiB 単位でリージョン別（中国本土 / 海外区分付き）に降順表示し、急増リージョンを即座に特定。
- **未開通 CDT ＆ `PayByBandwidth` 高単価トラフィック罠監査**：「クラウド隠れ課金ヘルスチェック」および Telegram `/orphans` に読み取り専用の罠診断を統合 — **CDT 未開通アカウント上の `PayByTraffic` 稼働インスタンス**（200 GB / 20 GB 無料枠対象外で通常従量高単価課金）および **`PayByBandwidth`（`≥ 5 Mbps`）固定帯域稼働インスタンス**（CDT 無料枠非適用＆高額時間課金）を自動警告。
- **Alibaba Cloud SWAS（軽量応用サーバー）統合サブビュー**：インスタンス画面に SWAS サブビューを統合し、マルチリージョン自動検出（`ListRegions` / `ListInstances`）、`ListInstancesTrafficPackages` による月次通信量パック監視（使用済/合計/残量/超過/使用率）＆**閾値超過時自動停止ガード**（SWAS 未登録時は追加 API 呼び出しゼロ、同期済インスタンス存在時のみ10分毎巡回・Dry-Run 遵守）、起動/停止/再起動および**ファイアウォール規則管理**（`ListFirewallRules` / `CreateFirewallRule` / `DeleteFirewallRule`）を提供。

### 3. ECS ライフサイクル OpenAPI 拡張・対話型 RAM ポリシー生成器 ＆ 在庫/低価格能動レーダー
- **ECS ライフサイクル OpenAPI 拡張**：
  - **従量 ECS スペック変更（`ModifyInstanceSpec`）**：冪等 `ClientToken` 付きでインスタンスタイプおよび送信帯域上限（`0–200 Mbps`）を昇降格。
  - **オンライン / オフライン ディスク拡張（`ResizeDisk`）**：システム/データディスクを `20–32768 GiB` の範囲でオンラインまたはオフライン拡張。
  - **SSH キーペア管理**：`DescribeKeyPairs`、`CreateKeyPair`（使い切り PEM `PrivateKeyBody` をダウンロード提供・**ログ非保存**）、`ImportKeyPair`、`AttachKeyPair`、`DetachKeyPair`。
  - **カスタムイメージ＆別リージョン複製**：`DescribeImages`、`CreateImage`、`CopyImage`（リージョン間コピー）、`DeleteImage`。
- **対話型 RAM 最小権限 JSON 生成器 ＆ 180日 AK セキュリティ監査**：
  - **9種の機能モジュール**（`readonly`・`control`・`billing`・`eip`・`create_ops`・`sg`・`swas`・`alidns`・`ram_audit`）をチェックするだけで最小権限 JSON（`"Version": "1"`）を即時生成。任意の **親アカウント UID ＆ リージョン制限** によりリージョン依存サービス（`ecs`/`vpc`/`swas`）を `acs:<service>:<region>:<uid>:*` へ厳格スコープ可能。
  - `ram:ListAccessKeys`（`Ram 2015-05-01`）による **AccessKey 経過日数監査**を内蔵し、**180日以上未ローテーションの古い AK** を自動警告。
- **Spot ＆ 人気構成の在庫・低価格能動レーダー購読**：`DescribeAvailableResource`（`WithStock`/`Available` 在庫判定）と `DescribeSpotPriceHistory`（最新最安時間単価）を組み合わせた永続ウォッチ（`stock_watches`）を5分毎に評価し、在庫復活または目標時間単価以下に達した際にクールダウン制御付きで Telegram / Bark / SMTP / Webhook へ能動通知。

### 4. 費用・通信量ガード強化、Telegram インライン操作、一括インポート、匿名診断と Prometheus `/metrics`
- **費用＆トラフィックガードの3大強化**：
  - **カスタム通信量リセット日（`1〜28` 日・UTC+8）**：通常の毎月1日（`YYYY-MM`）に加え、任意の課金サイクル開始日 `2〜28` 日（`YYYY-MM-DD`・2月安全対応）での集計切替に対応。
  - **日次費用急増の自動帯域制限 / `StopCharging` ガード**：通貨別（`USD`/`CNY`）の日次上限または直近7日平均比の異常急増を検知した際、オプトインで **`notify_only`**・**`throttle_5m`（`5 Mbps` へ自動制限し元帯域を復元用保存）**・**`stop_charging`（節約停止＆自動保活一時停止）** を自動実行（同一親アカウント1日最大1回・Dry-Run 遵守）。
  - **時間帯別帯域スケジュール**：インスタンスごとに低速帯域時間帯（例：夜間 `23:00–07:00` は `10 Mbps` で異常流出防御、日中は `200 Mbps` 復帰；日付跨ぎ対応）を設定可能。共有帯域パッケージは自動スキップし、**稼働中の緊急通信量/費用帯域制限を上書き昇速しない安全設計**。
- **Telegram インラインキーボード対話制御**：`/status`・`/fx` にクリック可能な更新＆操作ボタンを装備。**節約停止（`StopCharging`）**および**無損失 EIP 交換（旧 IP 保持）**は、操作ユーザーの `userID`・`chatID` に紐づく**期限付き使い切りトークンによる二段階確認**と Dry-Run 保護を強制。
- **複数アカウント CSV / JSON 一括インポート**：CSV テキストまたは JSON `items` 配列から複数アカウントグループを一括登録（`batch_import_accounts`）。行単位の厳格検証・任意上書き・ダミーシークレット拒否に対応。
- **厳格脱敏診断バンドル出力**：`ecs-controller-diagnostics.json`（`ecs-controller-diagnostics/v1`）を**厳格ホワイトリストの集計メタデータのみ**（バージョン/配備方式・Go ランタイム・リソース件数・プール集計・為替情報・エンジン設定・ログ分布と脱敏エラーコード）で出力。**AccessKey・Secret・IP・ドメイン・インスタンス ID・メール・トークンは一切含みません**。
- **Prometheus `/metrics` エンドポイント**：`GET /metrics` が Prometheus テキスト形式（`0.0.4`）を出力。管理者セッションまたは **Bearer API Key（`widget` / `read` / `control` スコープ）** 認証必須（認証失敗連続時は `429` レート制限）で、全ラベルを厳格匿名化（`pool_index`・`overseas`・`index`）。インスタンス稼働数、USD/CNY レート、プール使用量/上限、SWAS 通信量パック、在庫レーダー有効数を Grafana 等へ安全に連携可能。

### 5. 複合条件ローテーション（`composite` · OR / AND）・月額予算リレー＆4ステップウィザード
Alibaba Cloud 国際版の少額月額コスト管理（`< $0.50 USD` 目安ライン）から、通信量・稼働日数・月額予算を組み合わせた柔軟な多アカウント運用まで対応（ウィザードは 5 種のテンプレートを内蔵）：
- **既存設定に 100% 無影響**：ウィザードは常に独立した新規グループのみを作成し、すでに構築済みの旧ローテーション・キープアライブ・DNS 設定を一切変更しません。稼働中グループに属するインスタンスは自動ロックされ衝突を防ぎます。
- **複合条件ローテーション（`composite` · OR / AND）**：**「当月通信量上限（N GB）」**・**「連続稼働時間（日/時間シームレス換算・最大 31 日 / 744 時間）」**・**「月額費用上限」** を自由に組み合わせ、**「いずれか到達で節約停止切替（OR）」** または **「選択条件すべて達成で切替（AND）」** を選択可能。全員が月次上限に達した際のフォールバック（全停止 / 余裕最大ノード維持）も指定できます。
- **2つの予算制御戦略（`budget`）**：
  - **リレー制御（`relay`・推奨）**：1アカウントあたりの上限（BSS の 1〜3 時間反映遅延を見込んだ `0.40–0.45 USD` を推奨）に近づくと、自動で次の待機ノードを起動し DNS をシームレス切替、退勤ノードを `StopCharging` で節約停止します。
  - **コスト均等化（`equalize`）**：毎時評価で各アカウントの当月有効請求額を比較し、最小差額を超えた際に最も消費の少ないアカウントへ自動切替します。
- **高精度請求集計と月末セーフティ**：同一親アカウントの請求を自動重複除外、未計上分の保守的見積もり、小数第4位までの `RoundDownDiscount`・製品別内訳表示、全メンバー上限到達時の挙動選択（全停止 / 最低額1台維持）、翌月1日（UTC+8）の自動リセットを備えます。

### 6. 隠れ課金ヘルスチェック、定期プローブ ＆ Alibaba Cloud 高度運用マトリクス
**中国本土（CNY・無料 CDT 枠 20 GB・`$0.50` 端数切捨てなし）**および**非中国本土 / 国際版（USD・無料 CDT 枠 200 GB）**の日常運用とリスク管理を包括カバー：
- **クラウド隠れ課金ヘルスチェック＆安全整理**：**遊休 EIP・未マウントディスク（`Available`）・孤立スナップショット・`KeepCharging` 停止インスタンス・未開通 CDT / 固定帯域高課金罠**を一括検出し通貨別に月額ロスを試算。実行前にリージョン・削除保護・EIP 保持ロック・二次確認を強制。
- **定期業務ヘルスプローブ（TCP / HTTP / HTTPS）＆自動フェイルオーバー**：カスタムポート/パス検査、遅延計測、SSRF 防御内蔵で連続失敗時に健全待機ノードへ自動切替＆全関連 DNS 同期。
- **15秒純 POSIX プローブ ＋ 6秒二重確認 ＆ 閾値前自動帯域制限（オプトイン）**：15秒周期報告＋6秒二重確認（`fast_confirm`）でバースト超過幅を圧縮；既定オフの**閾値前自動帯域制限（85% → 50 Mbps）**は共有帯域＆固定帯域を自動スキップし翌月1日（UTC+8）自動復帰・手動ワンクリック復帰に対応。
- **Plan A 読み取り専用 GHCR 版検知＆配備別アップグレードガイド**：ゼロ特権単一コンテナ徹底（**`docker.sock` 非マウント・自動更新器なし**）。GHCR OCI ダイジェストを読み取り専用確認し赤ドットから[GHCR パッケージページ](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)へ直結、7種配備環境と永続ボリューム状態を判定して無損失更新コマンドを生成（オフライン環境では `ECS_DISABLE_RELEASE_CHECK=1`）。
- **ローカル注釈・一括帯域変更・SG JIT・クーポン期限＆Cloud Assistant 白リスト**：クラウド書込権限不要のローカル別名・8色タグ・最大8タグ・運用メモ・**アカウント別ワンクリックグループ化・一括帯域変更（`modify_bandwidth`）・`ssh root@IP` コピー**、SG クイック許可＆`1–24h` JIT 自動失効＆5分毎自宅 DDNS、クーポン/リソースパック/PrePaid 期限＆`DescribeInstanceHistoryEvents` 事前警告、`DescribePrice` 見積、`/proc` テレメトリ、**デフォルト無効**の3テンプレート限定 Cloud Assistant を搭載。

### 7. 統一ピクセル固定トップバー・12種類のテーマ・専用マスク模様・グローバルうまるアイコン
全12テーマは**統一ピクセル固定トップバー骨格**を共有し（全12テーマ × 6タブ間の切替でもロゴ・ナビゲーション・ツールボタンの **0px ずれ**を保証）、テーマごとに独自のカラー設計・カード質感・タイポグラフィ・GPU 合成アニメーションを提供しつつ、デフォルトの**クラシック暖色（うまる）**はそのまま保持。非クラシック11テーマには**テーマ別軽量 SVG プライバシーマスク**（計 `< 16 KB`）を備え、全テーマ共通のロゴ＆多解像度 `/favicon.ico`（`9.5 KB`）は標準で第1うまるアイコン（元气小埋）を採用。全12テーマから16種のうまるアバター・カスタム画像・ローカル GIF をグローバル切替可能です：

| # | テーマ名 | スタイル ID | デザインコンセプト |
| :-: | :--- | :--- | :--- |
| **01** | **クラシック暖色（デフォルト・うまる）** | `classic` | デフォルト第1テーマ · 暖かいアプリコット手帳調、うまるイラストと晶砂バッジ |
| **02** | **スイスミニマル** | `minimal` | スイス建築グリッド、1px 細線と朱色の精密アクセント |
| **03** | **軌道 HUD（テック）** | `tech` | 深宇宙ホログラムグリッド、四隅照準マークとパルス計器 |
| **04** | **純バウハウス（フラット）** | `flat` | 影・グラデーションなしの幾何学カラーブロックと大胆な切欠き |
| **05** | **リキッドグラス（Apple 風）** | `apple` | macOS 半透明すりガラス、スーパー楕円角丸と光学屈折 |
| **06** | **オーロラプリズム** | `aurora` | 極光グラデーション境界、プリズム発色と柔らかな星明かり |
| **07** | **サイバーネオン** | `cyber` | 斜めカット装甲パネル、2色ネオン発光と走査線テクスチャ |
| **08** | **アトリエゴールド（黒金）** | `inkgold` | 黒曜石マットブラックに 18K シャンパンゴールドの高級時計意匠 |
| **09** | **翠竹林風** | `botanical` | 京都の翠竹と宣紙の質感、翡翠の葉脈とシダーの穏やかな調和 |
| **10** | **深海潮汐** | `oceanic` | マリアナ海溝インディゴ、ソナー波紋と生物発光シアン |
| **11** | **桜霧和紙** | `sakura` | 越前和紙の温かみ、夜桜金箔漆器の主ビジュアルと鮮やかな桜色 |
| **12** | **Shadcn UI（PR #2 · [`@AiLi1337`](https://github.com/AiLi1337)）** | `shadcn` | 定番 Shadcn/ui Neutral Zinc 無彩色パレット、1px 繊細ボーダー、Lucide ラインアイコンと二重リングフォーカス |

---

## 全機能一覧マトリクス

| カテゴリ | 主な機能 |
| :--- | :--- |
| **4段階リアルタイム為替＆通貨表示** | **CFETS → ECB → Frankfurter → ExchangeRate-API** 自動フォールバック、全画面 `USD`/`CNY` コード明示＆リアルタイム双方向換算、ワンクリック更新・手動レート固定。 |
| **3系統トラフィック & 任意リセット日** | **CDT 公式請求** ＋ **CMS 混合窓（3600s + 60s）** ＋ **15秒純 POSIX プローブ + 6秒二重確認**；中国本土 20 GB（CNY）/ 非中国本土 200 GB（USD）自動分離、**カスタム通信量リセット日（1〜28日・UTC+8）**・共有帯域 `max(rx, tx)` 対応。 |
| **CDT 自己診断・内訳 & 高課金罠監査** | `GetCdtServiceStatus` / `OpenCdtService` 開通診断＆ワンクリック有効化、`ListCdtInternetTraffic` リージョン・製品別 GiB 内訳、**未開通 CDT `PayByTraffic` ＆ `PayByBandwidth`（≥ 5 Mbps）高課金罠**の自動警告。 |
| **SWAS 軽量応用サーバー統合管理** | インスタンス配下に SWAS サブビューを統合：マルチリージョン検出、月次通信量パック監視（`ListInstancesTrafficPackages`）＆**閾値自動停止ガード**（SWAS 存在時のみ10分巡回）、電源操作・ファイアウォール規則管理。 |
| **多段階遮断・日次費用＆時間帯別帯域** | **停止＋通知**・**ソフト遮断**・**閾値前自動帯域制限（85% → 50 Mbps）**・**日次費用急増ガード（`notify_only` / `throttle_5m` / `stop_charging`）**・**時間帯別帯域スケジュール**（稼働中の緊急制限を絶対上書きしない安全仕様）。 |
| **デュアルスタック IPv6 & DNS / DoH** | 主 ENI の **IPv6** 自動取得（`AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP`・マスク保護）；**Cloudflare / AliDNS / DNSPod / HuaweiDNS** すべてで **`A` / `AAAA` / `BOTH`** 同期＆**AliDNS + Cloudflare DoH（`A`/`AAAA`）検証**に対応。 |
| **ECS ライフサイクル OpenAPI 運用** | **従量スペック変更（`ModifyInstanceSpec`）**・**ディスクオンライン/オフライン拡張（`ResizeDisk`）**・**SSH キーペア（`CreateKeyPair` 使い切り PEM / `ImportKeyPair` / `AttachKeyPair`）**・**カスタムイメージ＆別リージョン複製（`CreateImage` / `CopyImage`）**・改名・パスワード再設定・スナップショット・OS 再導入・Cloud Assistant（既定オフ）。 |
| **RAM ポリシー生成器 & 180日 AK 監査** | **9モジュール対話型 RAM 最小権限 JSON 生成器**（親アカウント UID・リージョン指定による ARN 厳格化）および `ram:ListAccessKeys` 180日ローテーション監査。 |
| **Spot・人気構成在庫/低価格能動レーダー** | `DescribeAvailableResource` ＋ `DescribeSpotPriceHistory` の永続購読を5分毎に自動評価し、在庫復活・目標価格到達を Telegram / Bark / SMTP / Webhook へ能動通知。 |
| **4ステップ無損失 EIP 交換** | 交換前に **12項目のクラウド属性**（共有帯域パッケージ等）とインスタンス所有権を厳格照合；自動再加入＆全 DNS 更新、旧 IP 一時保持ロールバック対応。 |
| **シフト・複合 OR/AND・予算リレー** | **Shift**（日次/月次表・空き停止）・**Balance**（毎時均等化）・**Composite**（通信量/稼働時間/月額予算の OR / AND）・**Budget**（リレー/均等化・`RoundDownDiscount`・4ステップ既存無影響ウィザード）・日付跨ぎ**単機キープアライブ**。 |
| **ヘルスプローブ & 隠れ課金安全整理** | **TCP/HTTP/HTTPS プローブ**（SSRF 防御・自動フェイルオーバー）および遊休 EIP・未マウントディスク・孤立スナップショット・`KeepCharging` 停止・トラフィック罠の一括診断＆安全整理。 |
| **一括導入・匿名診断 & Prometheus** | **複数アカウント CSV / JSON 一括インポート**、**厳格ホワイトリスト脱敏診断バンドル（`ecs-controller-diagnostics.json`）出力**、セッション / Bearer API Key（`widget`/`read`/`control`）認証＆ラベル匿名化 **Prometheus `/metrics`**。 |
| **おやすみ通知・TG インライン操作・バックアップ** | **SMTP**・**双方向 Telegram Bot**（`/status`・`/fx` インラインキーボード、期限付き使い切りトークン二段階確認の停止/EIP 交換、`/rotations`・`/billing`・`/orphans`・`/probe`）・**Bark**・**Webhook**・**Passkey**・**Argon2id + SecretBox** 暗号化バックアップ（`.ecsbkp` プレビュー＆SHA-256 検証）。 |

---

## クイックデプロイ & 無停止アップグレード

### 方法 1：Docker Compose ワンコマンド導入（推奨・単一コンテナ）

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
      ECS_COOKIE_SECURE: "0"          # HTTPS リバースプロキシ配下では "1" を推奨
      ECS_MONITOR_INTERVAL: "60"      # バックグラウンド監視間隔（秒）
      ECS_DEPLOY_MODE: docker-compose # アップグレード案内の配備識別子（空欄で自動判定）
      ECS_DISABLE_RELEASE_CHECK: "0"  # "1" で読み取り専用 GHCR 更新確認を無効化
    security_opt:
      - no-new-privileges=true

volumes:
  controller_data:
EOF

docker compose up -d
```

初回セットアップトークン（`ECS_SETUP_TOKEN`）をログで確認し、`http://サーバーIP:43211` にアクセスして管理者パスワードを設定します：

```bash
docker logs ecs-controller
```

### 方法 2：リポジトリをクローンして起動 / ソースからビルド

```bash
git clone https://github.com/clawpai/CDT-ecs.git
cd CDT-ecs

# 任意：環境変数テンプレートをコピーしてポート・イメージ・プロキシ設定を調整
cp .env.example .env

# GHCR のマルチアーキテクチャ済みイメージを取得して起動
./deploy.sh

# または Go ソースからローカルビルドして起動
./deploy.sh --build
```

### 無停止アップグレード・パスワード初期化・Prometheus 取得・完全アンインストール

```bash
# データ完全保持アップグレード（SQLite スキーマを自動マイグレーション、SWAS・レーダー・編排も保持）
docker compose pull && docker compose up -d

# 管理者パスワードを忘れた場合のリセット（データは保持されます）
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password

# コンテナおよびデータボリューム（controller_data）を完全削除して初期化やり直し
docker compose down -v
# クローンディレクトリに旧 ./data/data.sqlite が残っている場合は再移行防止のため併せて削除：
# rm -rf ./data/data.sqlite ./data/.secret_encryption.key

# 死活・稼働準備・Prometheus /metrics 取得確認（widget / read スコープの API Key を使用）
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
curl -fsS -H "Authorization: Bearer <API_KEY>" http://127.0.0.1:43211/metrics
```

---

## Alibaba Cloud RAM 最小権限ポリシー

ルートアカウントの AccessKey は絶対に使用せず、[Alibaba Cloud RAM コンソール](https://ram.console.aliyun.com/) で専用の RAM ユーザーを作成し、最小権限ポリシーを付与してください。

> **✨ v4 内蔵・対話型 RAM 最小権限ポリシー生成器（推奨）**
> JSON を手組みする必要はありません！ログイン後 **「アカウントと費用 / セキュリティ監査 → RAM ポリシー生成器」** を開き、必要なモジュール（`readonly`・`control`・`billing`・`eip`・`create_ops`・`sg`・`swas`・`alidns`・`ram_audit`）にチェックを入れるだけで最小権限 JSON を即時生成。任意の **親アカウント UID・リージョン指定** で `ecs`/`vpc`/`swas` のリソース範囲を `acs:<service>:<region>:<uid>:*` に絞り込め、内蔵の `ram:ListAccessKeys` による **180日 AK 経過日数監査**もワンクリックで実行できます。

導入前に手動作成する場合は以下の静的テンプレートをご利用ください：

### プラン A：全機能対応カスタムポリシー JSON（推奨）

<details open>
<summary><b>クリックして開閉：プラン A JSON（監視・CDT 開通診断・自動停止・予算リレー・隠れ課金整理・EIP 交換・Spot・BSS 対応）</b></summary>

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
<summary><b>プラン B：最小限ガードポリシー JSON（監視・起動停止・予算リレーのみ、インスタンス新規作成や EIP 購入を禁止）</b></summary>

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
<summary><b>v3 &amp; v4 オプション拡張 RAM 権限（最小権限の原則に基づき必要な層のみ追加、または内蔵生成器を使用）</b></summary>
<br />

- **第1層 · 読み取り専用インサイト・レーダー＆AK 監査**（クーポン/リソースパック、リアルタイム見積、Spot・在庫レーダー、保守イベント、CMS 最新メトリクス、180日 AK 経過日数監査）：
  - `bssapi:QueryCashCoupons`、`bssopenapi:QueryCashCoupons`、`bssapi:QueryResourcePackageInstances`、`bssopenapi:QueryResourcePackageInstances`
  - `ecs:DescribePrice`、`ecs:DescribeSpotPriceHistory`、`ecs:DescribeInstanceHistoryEvents`、`cms:DescribeMetricLast`
  - `ram:ListAccessKeys`、`ram:GetUser`
- **第2層 · セキュリティグループ JIT＆ECS ライフサイクル運用**（SG 取消、改名/パスワード/自動解放、スペック変更/ディスク拡張、SSH キーペア、カスタムイメージ/別リージョン複製、スナップショット復元/OS 再導入、CDT ワンクリック開通を使う場合のみ）：
  - `ecs:DescribeSecurityGroups`、`ecs:RevokeSecurityGroup`、`ecs:ModifyInstanceAttribute`、`ecs:ModifyInstanceAutoReleaseTime`
  - `ecs:ModifyInstanceSpec`、`ecs:ResizeDisk`、`ecs:CreateSnapshot`、`ecs:ResetDisk`、`ecs:ReplaceSystemDisk`
  - `ecs:DescribeKeyPairs`、`ecs:CreateKeyPair`、`ecs:ImportKeyPair`、`ecs:AttachKeyPair`、`ecs:DetachKeyPair`
  - `ecs:CreateImage`、`ecs:CopyImage`、`ecs:DeleteImage`、`cdt:OpenCdtService`
- **第3層 · SWAS（軽量応用サーバー）モジュール**（SWAS インスタンス監視・流量パック自動停止・ファイアウォール規則を管理する場合のみ）：
  - `swas-open:ListRegions`、`swas-open:ListInstances`、`swas-open:ListInstancesTrafficPackages`
  - `swas-open:StartInstance`、`swas-open:StopInstance`、`swas-open:RebootInstance`
  - `swas-open:ListFirewallRules`、`swas-open:CreateFirewallRule`、`swas-open:CreateFirewallRules`、`swas-open:DeleteFirewallRule`
- **第4層 · Cloud Assistant 独立 Opt-In 権限（高権限注意・デフォルト無効のため通常は付与不要）**：
  - `ecs:DescribeCloudAssistantStatus`、`ecs:RunCommand`、`ecs:DescribeInvocationResults`
  - ⚠️ **セキュリティ注意**：`ecs:RunCommand` は高権限 API です。システム設定で Cloud Assistant を明示的に有効化する場合のみ付与してください（バックエンドは内蔵3テンプレートのみ許可し、任意のシェル実行は不可）。

</details>

---

## ご利用と判読上の注意事項

- **トラフィックプール独立保護ロジック（中国本土 20 GB vs 非中国本土 / 国際版 200 GB）＆カスタムリセット日**
  - ダッシュボードの合計使用量は俯瞰表示用であり、各プールは独立して `当該プール有効使用量 >= プール上限 × 遮断率` で判定されます（例：非中国本土 `200 GB × 95% = 190 GB`、中国本土 `20 GB × 95% = 19 GB`）。`sts:GetCallerIdentity` による同一親アカウント指紋（ハッシュ化保存のみ）に基づき、**中国本土 20 GB 無料 CDT プール（CNY 課金・`$0.50` 端数切捨てなし）** と **非中国本土 / 国際版 200 GB 無料 CDT プール（USD 課金）** を自動分離します。既定は毎月1日（UTC+8）リセットですが、設定からカスタムリセット日（`1〜28` 日）も指定可能です。
  - **物理的ゼロ超過非保証の境界に関する免責**：有効使用量は `max(CDT 公式台帳, プール内重複除外 CMS 累計, オンライン 15 秒ローカルプローブ)` を採用し、閾値到達時は **6 秒間隔の二重確認** で一時スパイクを排除します。ただし Alibaba Cloud CDT にはネイティブの強制通信量上限がなくクラウド側計測にも遅延が存在するため、15 秒プローブや自動帯域制限を有効化しても**極端な高帯域バースト下での物理的ゼロ超過は保証できません**。`≤ 200 Mbps` 回線では `90%–95%`、`500–1000 Mbps` 高速回線では `85%–88%` ＋ **15 秒プローブ ＋ 閾値前自動帯域制限** の併用を推奨します。
- **閾値前自動帯域制限・日次費用ガード・時間帯別帯域の優先順位**
  - **閾値到達前の自動帯域制限**は既定オフ（`85% → 50 Mbps`）、**日次費用急増ガード**は既定 `notify_only`（オプトインで `throttle_5m` → `5 Mbps` または `stop_charging`）です。緊急の通信量・日次費用帯域制限が発動中の場合、**時間帯別帯域スケジュールが帯域を引き上げて上書きすることはありません**。すべての帯域制限は共有帯域パッケージ・固定帯域インスタンスを自動スキップし、翌月リセットまたはワンクリック手動復帰で元帯域に戻ります。
- **国際版 `$0.50 USD` 端数切捨て非保証に関する免責と予算リレー**
  - **重要な免責事項**：Alibaba Cloud の請求端数切捨て（`RoundDownDiscount`）はクラウド事業者の課金ルールにより動的に決定されます。**本コンソールはいかなるアカウントに対しても `$0.50 USD` やその他金額の端数切捨て適用を保証しません**。また**中国本土（CNY）アカウントには `$0.50` 端数切捨て制度はありません**。本機能の主目的は各アカウントの月額消費を設定上限内に抑えつつ複数アカウントを自動リレーすることにあります。`0.40–0.45 USD` 閾値、未計上分の保守的見積もり、`StopCharging` 節約停止、月末の隠れ課金ヘルスチェックとの併用を推奨します。
- **15秒純 POSIX ローカルプローブと共有帯域計測モード**
  - 「インスタンス → 詳細 → ローカル通信量プローブ」から導入/削除コマンドをワンクリック生成できます（**15 秒周期報告 ＋ 6 秒二重確認**）。リバースプロキシのサブパス配下で運用する場合は「設定 → 収集と費用」に `public_url` を設定してください。
  - 独立 EIP は既定で **送信（`tx`）のみ**、共有帯域パッケージ参加インスタンスは **送受信最大値（`max(rx, tx)`）** へ切替可能で、月途中導入時のクラウド実績値による初期オフセット補正にも対応します。
- **Plan A 読み取り専用 GHCR 版検知とセキュリティ境界**
  - 本コンソールは単一コンテナ・ゼロ特権を堅持し、**`docker.sock` のマウントやコンテナ内オンライン自動更新は一切行いません**。「設定 → バージョン情報」から GHCR のマニフェストを読み取り専用で確認し、新イメージがある場合は赤ドット通知＋パッケージページ直結リンクを表示、7 種の配備環境と永続ボリューム状態（一時ストレージ時は警告）を自動判定して無損失アップグレードコマンドを案内します。完全オフライン環境では `ECS_DISABLE_RELEASE_CHECK=1` で無効化できます。
- **4ステップ無損失 EIP 交換とマルチドメイン・デュアルスタック DNS 保護**
  - 従量課金（`PostPaid`）の独立 EIP のみワンクリック交換に対応し（固定パブリック IP や PrePaid EIP は安全にブロック）、バックエンドでインスタンス所有権を厳格検証します。交換時は **「旧 IP を保持」** を選び、疎通と DNS（`A` / `AAAA` / `BOTH`）反映を確認してから旧 EIP を解放してください（未紐付け EIP 保持中は少額の時間課金が発生するため確認後は速やかに解放してください）。
- **ワンクリックマスク・匿名診断・Prometheus 匿名化・暗号化バックアップ**
  - 右上の「プライバシーマスク」は全 IPv4/IPv6・キー先頭・インスタンス ID・ドメイン・アップグレードコマンド・備考をテーマ別 SVG モザイクで遮蔽します（共有時はブラウザの URL バーにもご留意ください）。
  - 出力される `ecs-controller-diagnostics.json` および Prometheus `/metrics` は**厳格なプライバシー脱敏とラベル匿名化**を徹底し、クラウド認証情報・IP・ドメイン・インスタンス ID を一切含みません。
  - 「設定 → 外観とバックアップ」から Argon2id + SecretBox 暗号化 `.ecsbkp` の出力（復元前プレビュー＆SHA-256 改ざん検証付き）および S3 / WebDAV 定期アップロードが可能で、別サーバーへの復元時は新インスタンスのマスターキーで全機密情報を自動再暗号化します。

---

## 環境変数リファレンス

リポジトリ直下にシークレットを含まないテンプレート [`.env.example`](.env.example) を同梱しています：

| 変数名 | デフォルト値 | 説明 |
| :--- | :--- | :--- |
| `ECS_IMAGE` | `ghcr.io/clawpai/cdt-ecs:latest` | Compose / `deploy.sh` および Plan A GHCR 更新検知が参照するコンテナイメージ |
| `ECS_BIND_HOST` | `0.0.0.0` | ホスト待ち受けアドレス（ローカル Nginx/OpenResty 配下では `127.0.0.1` 推奨） |
| `ECS_PORT` | `43211` | ホスト公開ポート |
| `ECS_DATA_DIR` | `/var/lib/ecs-controller` | コンテナ内の SQLite データベースおよび暗号化マスターキー永続ディレクトリ |
| `ECS_HTTP_ADDR` | `:8080` | コンテナ内 HTTP サーバーの待ち受けアドレス・ポート |
| `ECS_COOKIE_SECURE` | `0` | HTTPS 経由で公開する場合は `1` を設定 |
| `ECS_SETUP_TOKEN` | 自動ランダム生成 | 初回初期化用ワンタイムトークン（初期化完了前のみ有効） |
| `ECS_MONITOR_INTERVAL` | `60` | バックグラウンド監視周期（秒、最小 `30`） |
| `ECS_TRUSTED_PROXIES` | `127.0.0.1/8,::1/128` | `X-Forwarded-*` ヘッダーを信頼するプロキシ IP/CIDR（カンマ区切り） |
| `ECS_DEPLOY_MODE` | 自動判定（Compose 既定 `docker-compose`） | アップグレード案内用の配備方式指定（`docker-compose` / `deploy-script` / `docker-run` / `podman` / `kubernetes` / `systemd` / `source`） |
| `ECS_DISABLE_RELEASE_CHECK` | `0` | `1` を設定すると Plan A 読み取り専用 GHCR イメージ更新検知を無効化（オフライン環境向け） |
| `TZ` | `Asia/Shanghai` | コンテナタイムゾーン（Alibaba Cloud CDT / BSS 月次集計は UTC+8 基準） |

---

## 開発・セキュリティ強化と回帰テスト

本プロジェクトは全層でセキュリティと安定性の回帰検証を強化しています — **孤立 EIP・ディスク削除前保護と EIP 交換所有権検証**、**ラウンドロビン DDNS の健全性フィルタ**、**日付跨ぎキープアライブ窓の境界修正**、**全操作の Dry-Run 防御**、**公衆 IPv4 SSRF 遮断**、**Telegram 期限付き使い切りトークン二段階確認**、**ホワイトリスト脱敏診断＆ラベル匿名化 Prometheus `/metrics`**、およびマルチビューポートのアクセシビリティ＆プライバシーマスク監査を実施済みです。

```bash
# Go 静的解析および全8パッケージ競合検出テスト（v4 OpenAPI・為替・ストレージ・ワーカー・API セキュリティ含む）
go vet ./...
go test -race -count=1 ./...

# フロントエンドロジック・為替/請求表示・12テーマ契約・グローバルうまるロゴ・プライバシーマスク単体テスト
node --test tests/*.cjs

# マルチビューポート ヘッドレス Chrome プライバシー＆レスポンシブ検証
node tests/browser/privacy.cjs
```

---

## ソースコード帰属とオープンソース謝辞

本プロジェクトは以下の上流オープンソースプロジェクトのソースコード・設計、公式 OpenAPI 仕様およびサードパーティ製ライブラリを活用しています。すべての原作者・メンテナー・コミュニティ貢献者に深く感謝いたします：

### 1. 上流コアプロジェクト署名および技術参照

| リポジトリ / 公式仕様 | 原作者・貢献者 | ライセンス | ソース・参照の由来 |
| :--- | :--- | :---: | :--- |
| [`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)（`main`） | **青柠**（NodeSeek `@qning` / [`@wang4386`](https://github.com/wang4386)）、[`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy) | MIT | NodeSeek 初となる単一 Go + SQLite アリババクラウド CDT 監視＆ECS 自動制御基盤。共有プール重複除外、`KeepCharging`/`StopCharging`、CNY/USD 請求キャッシュ、API キー、WebDAV/S3 暗号化バックアップ、多チャネル通知の礎を構築；**v4 でも CDT トラフィック保護コンセプトおよび IPv6 ネットワークインターフェース検出の着想を参照** |
| [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller)（`main`） | [`@Kori1c`](https://github.com/Kori1c)、[`@xixi-zhao`](https://github.com/xixi-zhao) | MIT | `wang4386/CDT-Monitor` を基盤に CMS + CDT 二重検証、ECS 作成ウィザード＆管理 EIP 交換、Passkey ログイン、小数6桁請求精度整合、ログアニメーション、ワンクリック晶砂プライバシーマスクへ発展 |
| [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management)（`main`） | [`@BeacherZ`](https://github.com/BeacherZ)、[`@PyGuy2`](https://github.com/PyGuy2) | MIT | 4ステップ無損失 EIP 交換（共有帯域パッケージ再加入・旧 IP ロールバック）、シフト表（`0–24h` / `1–31` 日 / 空き停止 / 起動停滞繰上げ）、毎時トラフィック均等化、単機キープアライブ時間帯、明示的マルチドメイン DNS、`vnStat` 分単位プローブ補正、独立 Bark 通知 |
| コミュニティ PR #2 テーマ貢献 | [`@AiLi1337`](https://github.com/AiLi1337) | MIT | 第 12 テーマ **Shadcn UI（Neutral Zinc）** の無彩色パレット、1px ボーダー仕様、二重リングフォーカス設計を提供 |
| [Alibaba Cloud 公式 OpenAPI Explorer](https://next.api.aliyun.com/) & [`alibabacloud-go`](https://github.com/alibabacloud-go) SDK | Alibaba Cloud | Apache-2.0 | 中国版・国際版双方で検証済みの公式 API 仕様・パラメータ契約参照：`CDT 2021-08-13`、`SWAS-OPEN 2020-06-01`、`Ecs 2014-05-26`、`BssOpenApi 2017-12-14`、`Vpc 2016-04-28`、`Cms 2019-01-01`、`Ram 2015-05-01`、`Alidns 2015-01-09` |

### 2. 内蔵・利用サードパーティ製オープンソースライブラリ

| ライブラリ | 作者 / メンテナー | ライセンス | 用途 |
| :--- | :--- | :---: | :--- |
| [`vuejs/core` (Vue.js v3.5.28)](https://github.com/vuejs/core) | Yuxi (Evan) You & Vue contributors | MIT | フロントエンドリアクティブ UI ランタイム（`static/vue.global.prod.js`） |
| [`apache/echarts` (v5.4.3)](https://github.com/apache/echarts) & [`zrender`](https://github.com/ecomfe/zrender) | Apache Software Foundation & Baidu ECOMFE | Apache-2.0 / BSD-3-Clause | 通信量・費用推移グラフ描画エンジン（`static/echarts.min.js`） |
| [`modernc.org/sqlite`](https://gitlab.com/cznic/sqlite) | Jan Mercl & The Sqlite Authors | BSD-3-Clause / Public Domain | 純 Go（`CGO_ENABLED=0`）組み込み SQLite ドライバ |
| [`go-webauthn/webauthn`](https://github.com/go-webauthn/webauthn) | go-webauthn contributors | BSD-3-Clause | WebAuthn / Passkey 生体・ハードウェアキー認証実装 |
| [`libdns`](https://github.com/libdns/libdns)（`alidns` / `tencentcloud` / `huaweicloud`） | Matthew Holt & libdns contributors | MIT | Alibaba Cloud DNS・Tencent DNSPod・Huawei Cloud DNS 同期ドライバ |
| [`aws/aws-sdk-go-v2`](https://github.com/aws/aws-sdk-go-v2) (`signer/v4`) | Amazon Web Services | Apache-2.0 | S3 互換オブジェクトストレージ向け暗号化バックアップの SigV4 署名 |
| [`golang.org/x/crypto`](https://cs.opensource.google/go/x/crypto) & [`golang.org/x/net`](https://cs.opensource.google/go/x/net) | The Go Authors | BSD-3-Clause | Argon2id、NaCl SecretBox（`XSalsa20-Poly1305`）、bcrypt、SOCKS5 プロキシ |

---

## ライセンス

本プロジェクトは [MIT License](LICENSE) の下でオープンソース公開されています。
