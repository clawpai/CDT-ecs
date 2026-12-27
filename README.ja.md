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
  <a href="#クイックデプロイ--アップグレード">導入手順</a> ·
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
> **純 Go 1.26（CGO レス静的バイナリ）＋組み込み SQLite ＋ Vue 3 ＋ ECharts** で構築されており、わずか数十 MB のメモリで軽快に動作。**既存の SQLite データボリュームや旧ローテーション設定との互換性**を保ちます。**中国本土 20 GB（CNY・端数切捨てなし）**と**非中国本土 / 国際版 200 GB（USD）**の無料 CDT 枠の超過防止から、4段階公式リアルタイム為替換算、デュアルスタック IPv6＆`AAAA`/`BOTH` DDNS 同期、SWAS 月次通信量パック自動停止、ECS ライフサイクル拡張、国際版複数アカウントの月額予算リレー、4ステップ無損失 EIP 交換、隠れ課金＆高単価トラフィック罠監査まで、洗練されたマルチテーマ UI で一元管理できます。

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
> - [Alibaba Cloud OpenAPI](https://next.api.aliyun.com/) と[公式 SDK](https://github.com/alibabacloud-go) を照合しました。RAM 操作 89 件のうち 79 件は認可表、4 件は CDT イベントとポリシー、6 件は互換用です。テストは模擬応答を使います。
> - **統合リファクタリング＆セキュリティ強化**：[`@clawpai`](https://github.com/clawpai)（詳細は末尾の[ソースコード帰属とオープンソース謝辞](#ソースコード帰属とオープンソース謝辞)をご参照ください）。3名の上流原作者（**青柠 `@wang4386`**、**`@Kori1c`**、**`@BeacherZ`**）および全コミュニティ貢献者に心より感謝申し上げます。本プロジェクトは引き続き [MIT License](LICENSE) の下で公開されます。

---

### 概要、監視画面とトラブルシューティング

![デモデータによる匿名監視画面](image/16-watch-wall.webp)

[取得元と保護ラインの詳細を展開した例](image/17-traffic-sources.webp)

- 概要で保護状態を展開すると、取得元別の値、対象プール数、最終取得時刻を確認できます。インスタンスごとに有効な CMS とプローブの大きい方を合計し、プール単位で CDT と比較します。200 GB の 95% が保護ラインで使用量が 146 GB の場合、残容量は 54 GB、保護ラインまでは 44 GB です。
- プール比較と読み取り専用監視画面を利用できます。メーターには保護ラインまでの余裕が最小、または超過量が最大の有効なプールを表示します。グラフは選択範囲のインスタンス履歴です。24 時間、7 日、30 日を切り替えます。切替、帯域制限、通信量による停止要求の記録は保存中の状態に基づく最大 24 件、グラフ上は最大 5 件で、完全な監査ログではありません。
- 監視画面は管理者ログインが必要で、匿名の番号を表示します。Esc または終了ボタンで戻れます。スマートフォンでは詳細上部のハンドルを下げて閉じられます。モーション軽減、アプリ内の動きの設定、マスク機能も利用できます。画像はデモデータです。
- 権限を追加する前に請求日、サイト、リソース状態、データ取得時刻を確認します。CDT 開通要求は状態の再確認後に開通済みと表示します。診断キャッシュは認証情報別で、通常 15 分、エラーと確認待ちは 1 分です。手動更新ではキャッシュを使用せず、前月の内訳も表示しません。
- セキュリティグループの遮断は専用利用を確認し、[全ネットワークインターフェースを照合](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describenetworkinterfaces)します。一覧が不完全な場合、主インターフェースが見つからない場合、グループ外の接続がある場合は実行しません。詳細には IPv4 と検出した IPv6 の確認結果を個別に表示します。復元対象は新規作成した ID、説明、内容が一致するルールだけです。旧版で記録がない場合、他のルール、手動変更、片方の失敗がある場合はコンソールで確認してください。確認待ちでは完全な遮断を保証できません。
- SWAS の自動停止は同一巡回での完全な一覧と当月の有効な通信量が必要です。欠測時は履歴を保持し、保護が遅れる場合があります。完全な一覧で 1 回欠落すると非表示、連続 2 回でアーカイブします。元のリージョンを再同期すると設定を復元できます。`ecs_controller_swas_sample_current` でデータの有効性を確認できます。

#### Telegram の通知専用設定とポーリングの確認

- 通知だけを使う場合は「消息通知 → Telegram 机器人」の通知を有効にしたまま「接收 Telegram 控机指令」をオフにして保存します。既存の設定では操作機能が有効のままです。再開時は 1 秒待ってから `/status` を送信して新しいボタンを取得してください。停止中の指示と古いボタンは処理しません。グループでは許可するユーザー ID の指定が必要です。
- 接続を再利用し、[getUpdates](https://core.telegram.org/bots/api#getupdates) の待ち時間を 15 秒に設定します。単発の EOF や TLS ハンドシェイクのタイムアウトでは同じ位置から間隔を空けて再試行します。一時的な障害が 3 回続いたら警告し、継続中は 5 分に最大 1 回、復旧時は 1 回記録します。実行前に受信位置を保存します。処理中にプロセスが停止した場合は、再操作前にクラウドの状態を確認してください。
- タイムアウトが続く場合はサーバーからの通信、プロキシ証明書、リバースプロキシの読み取りタイムアウトを確認します。送信テストで確認できるのは通知だけです。401/403/404 はトークンと転送先、409 は別のポーリング処理や Webhook を確認してください。429 では [retry_after](https://core.telegram.org/bots/api#responseparameters) に従います。ログを共有するときはトークンとプロキシ認証情報を伏せてください。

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
  <br /><sub>トップバーで切り替え、設定で全 12 種類のイラストを確認できます。</sub>
</p>

### 2. 新規追加3テーマ ＆ 主要機能プレビュー

<table>
  <tr>
    <td width="50%" align="center">
      <img src="image/09-theme-botanical-light.webp" alt="竹林と白鶴" />
      <br /><sub><b>竹林と白鶴</b> · 竹と朱い太陽、白鶴の細密画</sub>
    </td>
    <td width="50%" align="center">
      <img src="image/10-theme-oceanic-dark.webp" alt="深海のクジラ" />
      <br /><sub><b>深海のクジラ</b> · 光が差し込む海中を泳ぐザトウクジラの親子</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="image/11-theme-sakura-light.webp" alt="春の富士" />
      <br /><sub><b>春の富士</b> · 富士山、鳥居、桜を描いた木版画</sub>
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
- CDT は開通済み、未開通、確認待ちを区別します。状態と地域別通信量の取得時刻は別々に記録し、越境サービスの不明状態も表示します。
- **リージョン別 / プロダクト別 CDT 通信量ブレークダウン**：`ListCdtInternetTraffic` の `TrafficDetails`・`ProductTrafficDetails` を GiB 単位でリージョン別（中国本土 / 海外区分付き）に降順表示し、急増リージョンを即座に特定。
- **未開通 CDT ＆ `PayByBandwidth` 高単価トラフィック罠監査**：「クラウド隠れ課金ヘルスチェック」および Telegram `/orphans` に読み取り専用の罠診断を統合 — **CDT 未開通アカウント上の `PayByTraffic` 稼働インスタンス**（200 GB / 20 GB 無料枠対象外で通常従量高単価課金）および **`PayByBandwidth`（`≥ 5 Mbps`）固定帯域稼働インスタンス**（CDT 無料枠非適用＆高額時間課金）を自動警告。
- SWAS は選択したリージョンまたは各アカウントの既定リージョンを `ListInstances` で同期します。月間使用量は `ListInstancesTrafficPackages` で取得し、管理中のリージョンを約 10 分ごとに検査します。起動、停止、再起動、ファイアウォール、閾値保護に対応します。

### 3. ECS ライフサイクル OpenAPI 拡張・対話型 RAM ポリシー生成器 ＆ 在庫/低価格能動レーダー
- **ECS ライフサイクル OpenAPI 拡張**：
  - [ModifyInstanceSpec](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-modifyinstancespec) は 1 回に 1 項目だけ変更します。従量インスタンスのタイプ変更は停止中のみ、通常のパブリック帯域は実行中または停止中に 0–100 Mbps を指定できます。0 では接続が切れる場合があります。
  - [ResizeDisk](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-resizedisk) は用途、種類、性能レベルで検証します。標準システムディスクは最大 500 GiB、その他の一般的なシステムディスクは 2048 GiB、一部の ESSD データディスクは 65536 GiB です。2 TiB 超はパーティション形式を確認し、オフライン拡張後は再起動します。パーティションとファイルシステムの拡張は別作業です。
  - **SSH キーペア管理**：`DescribeKeyPairs`、`CreateKeyPair`（使い切り PEM `PrivateKeyBody` をダウンロード提供・**ログ非保存**）、`ImportKeyPair`、`AttachKeyPair`、`DetachKeyPair`。
  - **カスタムイメージ＆別リージョン複製**：`DescribeImages`、`CreateImage`、`CopyImage`（リージョン間コピー）、`DeleteImage`。
- **対話型 RAM 最小権限 JSON 生成器 ＆ 180日 AK セキュリティ監査**：
  - 生成器、予算ウィザード、記載例は同じ権限一覧を使います。UID やリージョン指定後も全リソースが対象となる操作を表示します。
  - `ram:ListAccessKeys`（`Ram 2015-05-01`）による **AccessKey 経過日数監査**を内蔵し、**180日以上未ローテーションの古い AK** を自動警告。
- 在庫監視は約 5 分ごとです。複合条件では同じゾーン、タイプ、通貨の在庫と直近 6 時間以内の最新価格を照合します。価格のみの通知は在庫を保証しません。 [在庫 API](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-describeavailableresource) がゾーン全体の情報しか返さない場合は未確認とし、対象タイプが購入可能な場合のみ入荷を通知します。

### 4. 費用・通信量ガード強化、Telegram インライン操作、一括インポート、匿名診断と Prometheus `/metrics`
- **費用＆トラフィックガードの3大強化**：
  - **カスタム通信量リセット日（`1〜28` 日・UTC+8）**：通常の毎月1日（`YYYY-MM`）に加え、任意の課金サイクル開始日 `2〜28` 日（`YYYY-MM-DD`・2月安全対応）での集計切替に対応。
  - [インスタンス請求](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describeinstancebill) は約 24 時間遅れる場合があります。UTC+8 当日の計上済み費用だけが制限・停止の対象です。過去分の補完やキャッシュ閲覧では操作しません。主体、日付、通貨、操作、インスタンス別に成功を記録します。演習は実行枠を消費しません。明確な失敗は再試行し、不明な場合は再確認します。
  - 手動・時間帯帯域は共通の制限を使います。通常のパブリック IP は原則 100 Mbps、サブスクリプションかつ固定帯域課金では 200 です。単独 EIP は通信量課金で 200、固定帯域課金で 500 が上限です。共有帯域は別途管理します。低速時間帯に無効化すると原則現在値を維持し、復元は明示確認が必要です。緊急制限を優先します。
- **Telegram インラインキーボード対話制御**：`/status`・`/fx` にクリック可能な更新＆操作ボタンを装備。**節約停止（`StopCharging`）**および**無損失 EIP 交換（旧 IP 保持）**は、操作ユーザーの `userID`・`chatID` に紐づく**期限付き使い切りトークンによる二段階確認**と Dry-Run 保護を強制。
- **複数アカウント CSV / JSON 一括インポート**：CSV テキストまたは JSON `items` 配列から複数アカウントグループを一括登録（`batch_import_accounts`）。行単位の厳格検証・任意上書き・ダミーシークレット拒否に対応。
- **厳格脱敏診断バンドル出力**：`ecs-controller-diagnostics.json`（`ecs-controller-diagnostics/v1`）を**厳格ホワイトリストの集計メタデータのみ**（バージョン/配備方式・Go ランタイム・リソース件数・プール集計・為替情報・エンジン設定・ログ分布と脱敏エラーコード）で出力。**AccessKey・Secret・IP・ドメイン・インスタンス ID・メール・トークンは一切含みません**。
- **Prometheus `/metrics` エンドポイント**：`GET /metrics` が Prometheus テキスト形式（`0.0.4`）を出力。管理者セッションまたは **Bearer API Key（`widget` / `read` / `control` スコープ）** 認証必須（認証失敗連続時は `429` レート制限）で、全ラベルを厳格匿名化（`version`, `status`, `pool_index`・`overseas`・`index`）。インスタンス稼働数、USD/CNY レート、プール使用量/上限、SWAS 通信量パック、在庫レーダー有効数を Grafana 等へ安全に連携可能。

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

### 7. 12 種類のテーマと専用イラスト

トップバーまたは設定の外観とバックアップから切り替えます。ログインとダッシュボードでは選択中の 1983 × 793 画像、ギャラリーでは必要に応じて 720 × 288 のプレビューを読み込みます。クラシックは昼と夜の 2 枚です。保存済みテーマ、16 種のアバター、独自ロゴとマスク模様も引き続き使えます。

| テーマ | ID | イラスト |
| --- | --- | --- |
| **ぬくもりの部屋** | `classic` | 昼のココアと夜のゲームを描いた暖色のアニメイラスト |
| **陽光の構成** | `minimal` | 朱色の球と青いアーチを照らす日差し |
| **軌道通信** | `tech` | 地球の縁を飛ぶ低軌道通信衛星 |
| **青空郵便局** | `flat` | 夏雲と黄色い飛行機の航空ポスター |
| **ガラスの雲** | `apple` | すりガラスの雲と虹色の屈折光 |
| **オーロラの山荘** | `aurora` | 雪山と湖畔の山小屋を描いたガッシュ画 |
| **ネオン街の夜** | `cyber` | 雨の街を走るクーペを描いたレトロなセル画 |
| **金の錦鯉** | `inkgold` | 黒漆の水面に金箔で描いた二匹の鯉 |
| **竹林と白鶴** | `botanical` | 竹と朱い太陽、白鶴の細密画 |
| **深海のクジラ** | `oceanic` | 光が差し込む海中を泳ぐザトウクジラの親子 |
| **春の富士** | `sakura` | 富士山、鳥居、桜を描いた木版画 |
| **Shadcn UI** | `shadcn` | グラファイトのラックとエメラルドのプロセッサー |

---

## 全機能一覧マトリクス

| カテゴリ | 主な機能 |
| :--- | :--- |
| **4段階リアルタイム為替＆通貨表示** | **CFETS → ECB → Frankfurter → ExchangeRate-API** 自動フォールバック、全画面 `USD`/`CNY` コード明示＆リアルタイム双方向換算、ワンクリック更新・手動レート固定。 |
| **3系統トラフィック & 任意リセット日** | **CDT 公式請求** ＋ **CMS 混合窓（3600s + 60s）** ＋ **15秒純 POSIX プローブ + 6秒二重確認**；中国本土 20 GB（CNY）/ 非中国本土 200 GB（USD）自動分離、**カスタム通信量リセット日（1〜28日・UTC+8）**・共有帯域 `max(rx, tx)` 対応。 |
| **CDT 自己診断・内訳 & 高課金罠監査** | `GetCdtServiceStatus` / `OpenCdtService` 開通診断＆ワンクリック有効化、`ListCdtInternetTraffic` リージョン・製品別 GiB 内訳、**未開通 CDT `PayByTraffic` ＆ `PayByBandwidth`（≥ 5 Mbps）高課金罠**の自動警告。 |
| **SWAS** | 選択または既定地域の同期、当月の有効な使用量による保護、電源・ファイアウォール操作。 |
| **多段階遮断・日次費用＆時間帯別帯域** | **停止＋通知**・**ソフト遮断**・**閾値前自動帯域制限（85% → 50 Mbps）**・**日次費用急増ガード（`notify_only` / `throttle_5m` / `stop_charging`）**・**時間帯別帯域スケジュール**（稼働中の緊急制限を絶対上書きしない安全仕様）。 |
| **デュアルスタック IPv6 & DNS / DoH** | 主 ENI の **IPv6** 自動取得（`AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP`・マスク保護）；**Cloudflare / AliDNS / DNSPod / HuaweiDNS** すべてで **`A` / `AAAA` / `BOTH`** 同期＆**AliDNS + Cloudflare DoH（`A`/`AAAA`）検証**に対応。 |
| **ECS ライフサイクル OpenAPI 運用** | **従量スペック変更（`ModifyInstanceSpec`）**・**ディスクオンライン/オフライン拡張（`ResizeDisk`）**・**SSH キーペア（`CreateKeyPair` 使い切り PEM / `ImportKeyPair` / `AttachKeyPair`）**・**カスタムイメージ＆別リージョン複製（`CreateImage` / `CopyImage`）**・改名・パスワード再設定・スナップショット・OS 再導入・Cloud Assistant（既定オフ）。 |
| **RAM ポリシーと AK 監査** | 機能ごとに権限と範囲を選択し、`ram:ListAccessKeys` で経過 180 日以上のキーを検出します。 |
| **在庫と価格** | 個別条件または同一ゾーンでの複合条件に対応。 |
| **4ステップ無損失 EIP 交換** | 交換前に **12項目のクラウド属性**（共有帯域パッケージ等）とインスタンス所有権を厳格照合；自動再加入＆全 DNS 更新、旧 IP 一時保持ロールバック対応。 |
| **シフト・複合 OR/AND・予算リレー** | **Shift**（日次/月次表・空き停止）・**Balance**（毎時均等化）・**Composite**（通信量/稼働時間/月額予算の OR / AND）・**Budget**（リレー/均等化・`RoundDownDiscount`・4ステップ既存無影響ウィザード）・日付跨ぎ**単機キープアライブ**。 |
| **ヘルスプローブ & 隠れ課金安全整理** | **TCP/HTTP/HTTPS プローブ**（SSRF 防御・自動フェイルオーバー）および遊休 EIP・未マウントディスク・孤立スナップショット・`KeepCharging` 停止・トラフィック罠の一括診断＆安全整理。 |
| **一括導入・匿名診断 & Prometheus** | **複数アカウント CSV / JSON 一括インポート**、**厳格ホワイトリスト脱敏診断バンドル（`ecs-controller-diagnostics.json`）出力**、セッション / Bearer API Key（`widget`/`read`/`control`）認証＆ラベル匿名化 **Prometheus `/metrics`**。 |
| **おやすみ通知・TG インライン操作・バックアップ** | **SMTP**・**双方向 Telegram Bot**（`/status`・`/fx` インラインキーボード、期限付き使い切りトークン二段階確認の停止/EIP 交換、`/rotations`・`/billing`・`/orphans`・`/probe`）・**Bark**・**Webhook**・**Passkey**・**Argon2id + SecretBox** 暗号化バックアップ（`.ecsbkp` プレビュー＆SHA-256 検証）。 |

---

## クイックデプロイ & アップグレード

[公開イメージ](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)は Linux AMD64 と ARM64 に対応します。main のテストとビルドが成功すると `ghcr.io/clawpai/cdt-ecs:latest` と `sha-<コミットの先頭8文字>` が公開されます。バージョンを固定するには Compose と同じディレクトリの `.env` に `ECS_IMAGE=ghcr.io/clawpai/cdt-ecs:sha-<コミットの先頭8文字>` を設定します。山括弧を含めて実際の 8 文字に置き換え、[ビルド履歴](https://github.com/clawpai/CDT-ecs/actions)で公開を確認してください。ソースからのビルドには Go 1.26.12 以上が必要です。

初期設定は信頼できるネットワークで行ってください。外部公開時は HTTPS リバースプロキシを利用し、43211 番ポートへの接続元を制限して `ECS_COOKIE_SECURE=1` を有効にします。初回ログには初期化トークンが含まれるため、公開しないでください。

### 方法 1：Docker Compose ワンコマンド導入（推奨・単一コンテナ）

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
      ECS_COOKIE_SECURE: "${ECS_COOKIE_SECURE:-0}"          # HTTPS リバースプロキシ配下では "1" を推奨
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
cp -n .env.example .env

# GHCR のマルチアーキテクチャ済みイメージを取得して起動
./deploy.sh

# または Go ソースからローカルビルドして起動
# ./deploy.sh --build
```

### データを保持して更新

元の Compose ディレクトリで、プロジェクト名、設定ファイル、ボリュームと環境変数を維持して実行します。コンテナの交換中は一時的に停止します。

```bash
docker compose pull ecs-controller
docker compose up -d --no-deps ecs-controller
docker compose ps ecs-controller
```

### 稼働状況の確認

初回の監視が完了するまで `/readyz` が 503 を返す場合があります。続く場合は監視ログを確認してください。

```bash
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
```

Prometheus では `widget` または `read` 権限のパネルキーを使います。

```bash
curl -fsS -H "Authorization: Bearer <API_KEY>" http://127.0.0.1:43211/metrics
```

### ホストで管理者パスワードを再設定

```bash
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password
```

<details>
<summary><b>ローカルデータをすべて削除する場合のみ</b></summary>

次の操作でアカウント設定、鍵、履歴を含む名前付きボリュームが削除されます。更新時には実行しないでください。古いマウントに `data.sqlite` が残っている場合、起動時に再移行されることがあります。

```bash
docker compose down -v
```

</details>

---

## Alibaba Cloud RAM 最小権限ポリシー

[RAM コンソール](https://ram.console.aliyun.com/) でプログラム用の専用 RAM ユーザーを作成します。**権限管理 → ポリシー → ポリシーの作成 → スクリプト編集** で下記の JSON を一つ貼り付け、実際に利用する AccessKey のユーザーに付与します。更新時は新バージョンがデフォルトかどうか、既存の権限が広すぎないかも確認してください。ルートキーは使わないでください。

**既存の例で権限不足になる場合**は、用途に合う例を再度コピーしてください。RPC 名と RAM の Action が異なる場合があります。残高照会の `Acccount` は公式表どおり c が 3 個です。中国サイトと国際サイトの対応は共通です。

| OpenAPI | RAM Action |
| --- | --- |
| `DescribeMetricList` / `DescribeMetricLast` | `cms:QueryMetricList` / `cms:QueryMetricLast` |
| `QueryAccountBalance` / `QueryBillOverview` | `bss:DescribeAcccount` / `bss:DescribeBillList` |
| `DescribeInstanceBill` / `DescribeSplitItemBill` | `bssapi:DescribeInstanceBill` / `bssapi:DescribeSplitItemBill` |
| `QueryCashCoupons` / `QueryResourcePackageInstances` | `bss:DescribeCoupons` / `bss:DescribeInstances` |

### コピー用ポリシー

まず監視のみで開始し、既存インスタンスの電源操作と請求照会には B を選択します。購入、解放、OS の再インストールには A を検討してください。**アカウントと費用 → RAM ポリシー生成器** のプリセットと下記の JSON は共通です。各例は全リソースに対する独立したポリシーです。組み合わせや範囲の指定には生成器を使います。

![RAM ポリシー生成器とプラン B](image/15-ram-policy.webp)

<details>
<summary><b>プラン A · 購入、パスワード変更、解放、削除を含む ECS 運用。SWAS、DNS、AK 監査、CDT 開通、クラウドアシスタントは別途付与</b></summary>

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
<summary><b>プラン B · 既存機の監視、起動・停止、再起動と請求。作成、削除、帯域変更、EIP 書き込みは対象外</b></summary>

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
<summary><b>監視のみ · 請求、VNC、書き込みなし</b></summary>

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
<summary><b>残高、請求、クーポン、リソースパッケージ</b></summary>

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
<summary><b>予算ウィザード · 月次概要のみ。切替には電源操作も必要</b></summary>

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
<summary><b>SWAS · 同期、通信量、電源操作、ファイアウォール</b></summary>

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
<summary><b>AliDNS · A / AAAA 同期、再有効化、古いレコードの削除</b></summary>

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
<summary><b>RAM · 現在または指定ユーザーのキーのメタデータ</b></summary>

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
<summary><b>CDT 開通 · 課金サービスを変更</b></summary>

以前に開通用の権限だけをコピーした場合は、以下のスクリプトに更新してください。読み取り 3 件と開通 1 件が含まれます。開通直前に状態を確認し、開通済み、状態不明、前回の確認待ちの場合は再送信を防ぎます。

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
<summary><b>クラウドアシスタント · 強い権限のため初期状態では無効。キーを直接使う場合はパネルのテンプレート制限が及びません</b></summary>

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

### 機能とモジュール

ECS の基本監視は `readonly` です。必要な機能だけを追加してください。ローカルの別名、設定、キャッシュの表示、プローブの手動導入、通知、バックアップ、診断の出力に追加の RAM 権限は不要です。DNS 権限は DNS 設定で使用するキーに付与します。他社 DNS と外部ストレージには各サービスの認証情報を使います。

| モジュール | 機能 |
| --- | --- |
| `readonly` | 一覧、プール、CMS 推移とホスト指標、CDT 診断、孤立リソース検査、イベント |
| `control` | 電源操作、稼働維持、停止、スケジュール、切替、TG と API 操作 |
| `budget` / `billing` / `assets` | 月額リレー / 月次概要を含む請求 / クーポンとパッケージ。日額はインスタンス請求を使用 |
| `pricing` / `bandwidth` / `vnc` | 価格と在庫 / 固定 IP と EIP の帯域 / Web VNC |
| `eip` / `sg` | IP 交換、共有帯域、解除と復元 / セキュリティグループ遮断と JIT。停止には control も必要 |
| `create_ops` / `attributes` | 作成、解放、Spot 再構築、ネットワーク作成と復元（EIP は eip 追加） / 名前、パスワード、構成変更、解放予約 |
| `storage` / `cleanup` | ディスク拡張、スナップショット、復元、再導入 / 孤立ディスク、スナップショット、EIP の削除 |
| `keypairs` / `images` | SSH キーペア / カスタムイメージとリージョン間コピー |
| `swas` / `swas_control` / `swas_firewall` | 同期と通信量 / 電源 / ファイアウォール。自動停止には最初の二つが必要 |
| `alidns` / `ram_audit` / `cdt_open` / `assistant` | DNS 同期 / 180 日キー監査 / CDT 開通 / クラウドアシスタント |

**よく使う組み合わせ。** 監視のみ、B、A のアクション数はそれぞれ 13、20、70 件です。既存 ECS の日額による自動帯域制限には `readonly`、`billing`、`bandwidth` を選ぶか、B に `bandwidth` を追加します。自動停止には B に含まれる `control` が必要です。送信遮断には `sg`、EIP の関連付け解除には `eip` を追加してください。軽量サーバーの自動停止には `swas` と `swas_control` の両方が必要です。A と B にはいずれも含まれていません。[修正と検証の索引（中国語）](docs/audit-fixes.md)も参照してください。

### 適用範囲とトラブルシューティング

- 任意の親アカウント UID とリージョンで、リソース単位の認可に対応する ECS、VPC、SWAS 操作を `acs:<service>:<region>:<uid>:*` に制限できます。イメージの複製では両方のリージョンを指定します。セキュリティグループ作成と ECS の EIP 解除には両方の名前空間が関係します。AliDNS と RAM ユーザーは UID のみで絞ります。
- **すべての操作がリージョン指定に対応するわけではありません。** CMS、請求、CDT、STS、SWAS 通信量、一部 ECS 照会、`RunInstances`、セキュリティグループの許可、`RunCommand` などは `*` のままです。コピー前に対象を確認してください。個別の認可情報が未公開の一部の検索 API は、同名の読み取り操作を残しています。[6,144 文字](https://help.aliyun.com/zh/ram/product-overview/limits)を超える場合は分割します。
- 単体・一括検査の初期設定は監視のみの 4 項目（リージョンとインスタンス一覧、CMS、CDT 通信量、EIP）です。電源操作を加えると起動・停止の DryRun を含む 6 項目、プラン B は残高・概要・インスタンス請求・分割請求を加えた 10 項目、プラン A は VPC 作成と解放の DryRun を含む 12 項目です。未選択の操作にはアクセスしません。対象がない場合は未確認です。抽出検査の通過だけで全権限は確認できません。
- 拒否時は `AccessDeniedDetail.AuthAction`、実際のユーザー、リソース、リージョン、明示的な拒否、組織の制御ポリシーを確認します。利用サイトとサービスの開通状況も確認してください。[分割請求](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-describesplititembill)は別途有効化が必要で、表示に遅延があります。予算ウィザードの確認対象は月次概要だけです。

### パネルの API キー

Alibaba Cloud AccessKey とは別に管理します。`Authorization: Bearer <API_KEY>` または `X-API-Key` を使い、失効後はアクセスできません。管理者セッションでも `/metrics` を閲覧できます。v1 には専用キーが必要です。管理操作はログイン必須で、変更時には CSRF 検証も行います。

参照権限にはアカウントとインスタンスの詳細が含まれます。匿名化された概要は widget 専用です。パスにはインスタンス一覧のローカル数値 ID を使います。キー識別子を含む旧グループキーは一貫した匿名 ID に置き換えます。

| スコープ | HTTP |
| --- | --- |
| `widget` | `GET /api/v1/widget/summary` · `GET /metrics` |
| `read` | `GET /api/v1/summary` · `GET /api/v1/instances` · `GET /metrics` |
| `control` → `read,control` | `read` + `POST /api/v1/instances/{id}/action` (`start`, `stop`, `reboot`) |

Alibaba Cloud 公式資料 · [API ごとの Action・適用範囲・モジュール一覧](docs/ram-actions.md) · [CMS](https://help.aliyun.com/zh/cms/cloudmonitor-1-0/developer-reference/api-cms-2019-01-01-ram) · [BSS CN](https://help.aliyun.com/zh/user-center/developer-reference/api-bssopenapi-2017-12-14-ram) · [BSS Intl](https://www.alibabacloud.com/help/en/user-center/developer-reference/api-bssopenapi-2017-12-14-ram) · [ECS](https://help.aliyun.com/zh/ecs/developer-reference/api-ecs-2014-05-26-ram) · [VPC](https://help.aliyun.com/zh/vpc/developer-reference/api-vpc-2016-04-28-ram) · [EIP](https://help.aliyun.com/zh/eip/developer-reference/api-vpc-2016-04-28-ram-eips) · [CBWP](https://help.aliyun.com/zh/internet-shared-bandwidth/developer-reference/api-vpc-2016-04-28-ram-brandwidths) · [CDT](https://help.aliyun.com/zh/actiontrail/product-overview/audit-events-of-cdt) · [SWAS](https://help.aliyun.com/zh/simple-application-server/developer-reference/api-swas-open-2020-06-01-ram) · [AliDNS](https://help.aliyun.com/zh/dns/api-alidns-2015-01-09-ram) · [RAM](https://help.aliyun.com/zh/ram/developer-reference/api-ram-2015-05-01-listaccesskeys)

---

## ご利用と判読上の注意事項

- **トラフィックプール独立保護ロジック（中国本土 20 GB vs 非中国本土 / 国際版 200 GB）＆カスタムリセット日**
  - ダッシュボードの合計使用量は俯瞰表示用であり、各プールは独立して `当該プール有効使用量 >= プール上限 × 遮断率` で判定されます（例：非中国本土 `200 GB × 95% = 190 GB`、中国本土 `20 GB × 95% = 19 GB`）。`sts:GetCallerIdentity` による同一親アカウント指紋（ハッシュ化保存のみ）に基づき、**中国本土 20 GB 無料 CDT プール（CNY 課金・`$0.50` 端数切捨てなし）** と **非中国本土 / 国際版 200 GB 無料 CDT プール（USD 課金）** を自動分離します。既定は毎月1日（UTC+8）リセットですが、設定からカスタムリセット日（`1〜28` 日）も指定可能です。
  - 取得や停止の遅延で超過する可能性があります。余裕を確保し、プローブとクラウド請求で確認してください。
- **閾値前自動帯域制限・日次費用ガード・時間帯別帯域の優先順位**
  - 閾値前の制限は初期状態で無効です。日次費用は通知が既定で、5 Mbps 制限または節約停止を選べます。復元値が範囲外の場合や EIP 変更時は再確認してください。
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
go generate ./internal/cloud  # RAM JSON → README.MD, README.en.md, README.ja.md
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
| [OpenAPI Explorer](https://next.api.aliyun.com/) · [Alibaba Cloud Go SDK](https://github.com/alibabacloud-go) | Alibaba Cloud | Apache-2.0 | API 名、フィールド、型の参照資料。 |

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
