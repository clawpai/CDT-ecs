<div align="center">

<img src="image/hero-banner.jpg" alt="CDT-ECS Hero Banner" width="100%" />

# CDT-ECS — Alibaba Cloud ECS & CDT スマート通信量ガード＆マルチノード編排コンソール

**3系統遮断（15秒プローブ + 6秒二重確認）· 閾値前自動帯域制限 · 複合条件（OR/AND）＆予算リレー · 一括帯域変更＆ローカル注釈 · SG 一時開放 · Plan A 版検知 · 統一固定トップバー＆12テーマ**

<p>
  <a href="README.MD">🇨🇳 简体中文</a> &nbsp;|&nbsp;
  <a href="README.en.md">🇺🇸 English</a> &nbsp;|&nbsp;
  <b>🇯🇵 日本語</b>
</p>

[![Docker Image](https://img.shields.io/badge/GHCR-ghcr.io%2Fclawpai%2Fcdt--ecs-0ea5e9?style=for-the-badge&logo=docker&logoColor=white)](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)
[![Platform](https://img.shields.io/badge/Arch-linux%2Famd64%20%7C%20linux%2Farm64-10b981?style=for-the-badge&logo=linux&logoColor=white)](https://github.com/clawpai/CDT-ecs/actions)
[![Stack](https://img.shields.io/badge/Go%201.26%20%2B%20SQLite%20%2B%20Vue%203-f59e0b?style=for-the-badge&logo=go&logoColor=white)](#全機能一覧マトリクス)
[![Themes](https://img.shields.io/badge/Themes-12%20Studio%20Styles-ec4899?style=for-the-badge)](#5-統一ピクセル固定トップバー12種類のテーマ専用マスク模様グローバルうまるアイコン)
[![License](https://img.shields.io/badge/License-MIT-8b5cf6?style=for-the-badge)](LICENSE)

<p>
  <a href="#実機スクリーンショット--12テーマスタジオ">実機画面</a> ·
  <a href="#v3-主要新機能ハイライト">新機能詳細</a> ·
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
> **CDT-ECS** は、Alibaba Cloud（アリババクラウド）の従量課金 / スポット ECS および CDT（Cloud Data Transfer）無料・段階制トラフィック枠向けに開発された、**単一コンテナ・外部依存ゼロのセルフホスト運用コンソール**です。
>
> **純 Go 1.26（CGO レス静的バイナリ）＋組み込み SQLite ＋ Vue 3 ＋ ECharts** で構築されており、わずか数十 MB のメモリで軽快に動作。**既存の SQLite データボリュームや旧ローテーション設定と 100% 後方互換**を保ちます。**中国本土 20 GB（CNY・端数切捨てなし）**と**非中国本土 / 国際版 200 GB（USD）**の無料 CDT 枠の超過防止から、国際版複数アカウントの月額予算リレー、複数ドメイン DNS 同期、4ステップ無損失 EIP 交換、クラウド隠れ課金の自動監査まで、洗練されたマルチテーマ UI で一元管理できます。

<table>
  <tr>
    <td width="50%" valign="top">
      <h4>🛡️ 3系統ガード · 自動帯域制限 &amp; 複合/予算リレー</h4>
      <b>CDT 台帳 ＋ CMS ハイブリッド窓 ＋ 15秒純 POSIX プローブ ＋ 6秒二重確認</b>を統合。オプトインの<b>閾値到達前自動帯域制限</b>（既定オフ、85% → 50 Mbps）、月額予算リレー（<code>RoundDownDiscount</code>）、<b>複合条件ローテーション（OR / AND）</b>を搭載。
    </td>
    <td width="50%" valign="top">
      <h4>✨ 5シナリオウィザード · ローカル注釈＆一括帯域変更</h4>
      既存設定を一切破壊しない 4 ステップウィザード。<b>ローカル別名・色タグ・複数タグ・運用メモ・アカウント別ワンクリックグループ化</b>（クラウド書込権限不要・同期安全）、<b>一括帯域変更（<code>modify_bandwidth</code>）</b>、<code>ssh root@IP</code> ワンクリックコピーに対応。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🔍 隠れ課金監査 · 定期プローブ &amp; Plan A 版検知</h4>
      遊休 EIP・未マウントディスク・孤立スナップショット・<code>KeepCharging</code> 停止を一括検出。<b>TCP / HTTP / HTTPS</b> 自動フェイルオーバーに加え、<b>Plan A 読み取り専用 GHCR 更新検知</b>（<code>docker.sock</code> 不要）で 7 種の配備環境を自動判定し無損失アップグレードコマンドを提示。
    </td>
    <td width="50%" valign="top">
      <h4>🎨 統一固定トップバー · 12テーマ · 専用マスク＆うまる Logo</h4>
      デフォルトの<b>クラシック暖色（うまる）</b>を筆頭に、コミュニティ PR #2（<a href="https://github.com/AiLi1337">@AiLi1337</a>）提供の第 12 テーマ <b>Shadcn UI</b> を収録。全 12 テーマ × 6 タブで 0px ずれの統一ピクセル固定トップバー、24 明暗モード、11 種専用 SVG マスク＆16 種うまるアバターを搭載。
    </td>
  </tr>
</table>

> **オープンソース系譜と謝辞（Fork 宣言・著作権表記）**
> - **初代オープンソース基盤**：**[`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)**（NodeSeek 初のアリババクラウド CDT 監視＆ECS 自動制御パネル）に由来 — 原作者 **青柠**（NodeSeek `@qning` / GitHub [`@wang4386`](https://github.com/wang4386)）、および貢献者 [`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy)。
> - **直接 Fork ブランチ**：本プロジェクトは **[`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller) の `main` ブランチから直接 Fork**（`wang4386/CDT-Monitor` をベースに発展）— 作者 [`@Kori1c`](https://github.com/Kori1c) および貢献者 [`@xixi-zhao`](https://github.com/xixi-zhao)。単一バイナリ Go + SQLite 構成、多系統検証モデル、高精度請求書整合、ワンクリック晶砂プライバシーマスクを継承しています。
> - **マルチノード編排の統合**：さらに **[`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management) の `main` ブランチ**の中核機能を深く統合 — 原作者 [`@BeacherZ`](https://github.com/BeacherZ) および貢献者 [`@PyGuy2`](https://github.com/PyGuy2)（共有帯域パッケージ自動再加入付き4ステップ無損失 EIP 交換、日次/月次シフト表＆空き時間停止、単機キープアライブ時間帯、明示的マルチドメイン DNS 紐付け、純 POSIX プローブ、独立 Bark 通知）。
> - **コミュニティテーマ貢献**：PR #2 にて第 12 テーマ **Shadcn UI（Neutral Zinc）** のデザインを提供いただいた [`@AiLi1337`](https://github.com/AiLi1337) に感謝いたします。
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
      <br /><sub><b>クラウド隠れ課金ヘルスチェック</b> · 遊休 EIP・未マウントディスク・孤立スナップショット・通常停止課金を一括検出</sub>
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
      <br /><sub><b>明示的マルチドメイン DNS</b> · 単機やグループへ複数ドメインを自由に紐付け、停止/切替時も空レコードを書き込まない保護</sub>
    </td>
  </tr>
</table>
<p align="center">
  <img src="image/07-bark-notifications.png" alt="4チャネル通知マトリクスと独立 Bark 設定" width="92%" />
  <br /><sub><b>4チャネルイベント配信マトリクス &amp; 独立 Bark 通知</b> · メール / Telegram / Webhook / Bark 配信と夜間おやすみモード</sub>
</p>
</details>

---

## v3 主要新機能ハイライト

### 1. 複合条件ローテーション（`composite` · OR / AND）・月額予算リレー＆4ステップウィザード
Alibaba Cloud 国際版の少額月額コスト管理（`< $0.50 USD` 目安ライン）から、通信量・稼働日数・月額予算を組み合わせた柔軟な多アカウント運用まで対応（ウィザードは 5 種のテンプレートを内蔵）：
- **既存設定に 100% 無影響**：ウィザードは常に独立した新規グループのみを作成し、すでに構築済みの旧ローテーション・キープアライブ・DNS 設定を一切変更しません。稼働中グループに属するインスタンスは自動ロックされ衝突を防ぎます。
- **複合条件ローテーション（`composite` · OR / AND）**：**「当月通信量上限（N GB）」**・**「連続稼働時間（日/時間シームレス換算・最大 31 日 / 744 時間）」**・**「月額費用上限」** を自由に組み合わせ、**「いずれか到達で節約停止切替（OR）」** または **「選択条件すべて達成で切替（AND）」** を選択可能。全員が月次上限に達した際のフォールバック（全停止 / 余裕最大ノード維持）も指定できます。
- **2つの予算制御戦略（`budget`）**：
  - **リレー制御（`relay`・推奨）**：1アカウントあたりの上限（BSS の 1〜3 時間反映遅延を見込んだ `0.40–0.45 USD` を推奨）に近づくと、自動で次の待機ノードを起動し DNS をシームレス切替、退勤ノードを `StopCharging` で節約停止します。
  - **コスト均等化（`equalize`）**：毎時評価で各アカウントの当月有効請求額を比較し、最小差額を超えた際に最も消費の少ないアカウントへ自動切替します。
- **高精度請求集計と月末セーフティ**：同一親アカウントの請求を自動重複除外、未計上分の保守的見積もり、小数第4位までの `RoundDownDiscount`・製品別内訳表示、全メンバー上限到達時の挙動選択（全停止 / 最低額1台維持）、翌月1日（UTC+8）の自動リセットを備えます。

### 2. クラウド隠れ課金ヘルスチェック＆ワンクリック安全整理
インスタンス停止後も続く意図しない課金の原因を、「アカウントと費用 → クラウド隠れ課金ヘルスチェック」で一括診断：
- **未紐付け遊休 EIP**、**未マウントの独立ディスク（`Available`）**、**イメージ外の期限切れ孤立スナップショット**、**`KeepCharging` 状態で課金継続中の停止 ECS** を検出し、通貨別（USD / CNY）に月額ロスを試算。
- 実行前に**リージョン整合・削除保護フラグ・EIP 交換保持ロック**を厳格検証し、明示的な二次確認を必須とすることで誤削除を防止します。

### 3. 定期業務ヘルスプローブ（TCP / HTTP / HTTPS）＆自動フェイルオーバー
- 各編排グループで **TCP**・**HTTP**・**HTTPS** プローブを設定可能（任意ポート / パス、応答遅延記録、プライベート IP・ループバック・メタデータ IP を遮断する SSRF 防御内蔵）。
- 連続失敗回数がしきい値に達すると即時アラートを送信し、健全な待機ノードへ自動フェイルオーバー＆全関連 DNS を同期します。

### 4. Alibaba Cloud 高度運用マトリクス・リアルタイム超過防御＆Plan A 版検知（v3）
**中国本土（CNY・無料 CDT 枠 20 GB・`$0.50` 端数切捨てなし）**および**非中国本土 / 国際版（USD・無料 CDT 枠 200 GB）**の公式 OpenAPI に基づき、日常運用とリスク管理を大幅に強化：
- **15秒純 POSIX プローブ ＋ 6秒二重確認 ＆ 閾値到達前の自動帯域制限（オプトイン）**：
  - ローカルプローブを **15 秒周期**へ高速化し、閾値超過検知時は **6 秒間隔の二重確認（`fast_confirm`）** を即時実行して高速バースト時の超過幅を圧縮。
  - **オプトインの閾値到達前自動帯域制限（既定オフ）**：既定では使用率 **85% 到達時に 50 Mbps へ一時制限**（遮断閾値より低く設定、例：1000 Mbps → 50 Mbps で残余バッファ時間を約 20 倍に延長）。**共有帯域パッケージ**および**固定帯域インスタンスは自動スキップ**し、**翌月 1 日（UTC+8）に元の帯域へ自動復帰**（インスタンス詳細からの**ワンクリック手動復帰**にも対応）。
- **Plan A 読み取り専用 GHCR イメージ更新検知 ＆ 配備環境別アップグレードガイド**：
  - **ゼロ特権・単一コンテナ**を徹底（**`docker.sock` 非マウント・オンライン自動更新機能なし**）。GHCR OCI Registry v2 マニフェストダイジェストおよび GitHub Actions ビルドを読み取り専用で確認し、新イメージ公開時は「設定 / バージョン情報」に赤ドット通知＋[GHCR パッケージページ](https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs)直結リンクを表示。
  - **7 種の配備方式**（`docker_compose` / `deploy_script` / `docker_run` / `podman` / `kubernetes` / `systemd` / `source`）と永続ボリュームのマウント状態を自動判定（一時ストレージ時は警告表示）し、環境別の無損失アップグレードコマンドを生成（オフライン環境では `ECS_DISABLE_RELEASE_CHECK=1` で無効化可能）。
- **インスタンスのローカル改名・色タグ・グループ化＆一括帯域変更**：クラウド書込権限なしでパネル上に別名（日本語/Emoji 対応・同期で上書きされない、任意でクラウド名同期可）・8色カラータグ・最大8個のカスタムタグ・300文字運用メモを保存可能。一覧/カード/編排画面すべてに色分けされた**アカウント識別ピル**を表示し、**アカウント別ワンクリックグループ化**・タグ絞込・**一括タグ/色設定**・**一括帯域変更（`modify_bandwidth`）**・AccessKey 非変更のクイック備考編集・**`ssh root@IP` ワンクリックコピー**・アカウント/DNS/編排グループ用途メモ（マスク時は自動非表示）を備えます。
- **クーポン / リソースパック / サブスクリプション期限ボード＆システムイベント通知**：キャッシュクーポン（試用クレジット含む）・有効リソースパック・14日以内に満了する PrePaid ECS を一元管理（`14/7/3` 日前および残量 `<10%` 警告）。さらに `DescribeInstanceHistoryEvents` で計画再起動・ハードウェア障害・Spot 回収予兆を先回り通知。
- **作成前リアルタイム見積（`DescribePrice`）＆マルチゾーン Spot 最安レーダー**：インスタンス作成前に割引後の実支払見込額を照会。直近1時間の `DescribeSpotPriceHistory` を横断取得し、Spot 再構築時は在庫あり最安ゾーンを自動優先。
- **セキュリティグループ（SG）クイック許可・JIT 自動失効・自宅 DDNS 動的ホワイトリスト**：現在のクライアント IP をワンクリック許可、`1h / 3h / 24h` 後の自動取消（JIT）、自宅 DDNS の5分毎自動同期、`0.0.0.0/0` 高リスクポート警告に対応。
- **ECS 高頻度運用ボックス＆Cloud Assistant 厳格ホワイトリスト（デフォルト無効）**：リネーム・POST 安全パスワード再設定・削除保護切替・従量自動解放時刻・期限付き一時スナップショット＆ロールバック・CPU アーキテクチャ適合 OS 再インストールをパネル内で完結。オプションの Cloud Assistant は**デフォルト無効**で、有効化後も内蔵3テンプレート（15秒プローブ導入/削除・読み取り専用診断）のみ許可し任意コマンド実行を完全遮断。
- **軽量ホストテレメトリ＆運用効率化**：詳細ドロワーに CPU / メモリ / ディスク / 負荷を表示（ローカル15秒プローブ `/proc` 優先・CMS `DescribeMetricLast` 補完）；**月額予算リレーのドライラン試算**、**全アカウント一括権限診断**、**AliDNS + Cloudflare DoH 二重伝播検証**、**ドメイン＆解決 IP ワンクリックコピー（プライバシーマスク中は自動保護）**、**`.ecsbkp` 復元前プレビュー＆SHA-256 改ざん検証**、**日次課金急増アラート**、**アラート嵐の緊急優先マージ**、**EIP 交換後のポート疎通検証＆プローブオフライン監視・手動校正**を搭載。

### 5. 統一ピクセル固定トップバー・12種類のテーマ・専用マスク模様・グローバルうまるアイコン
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
| **3系統トラフィック & POSIX プローブ** | **CDT 公式請求** ＋ **CMS 混合窓（3600s + 60s）** ＋ **15秒純 POSIX プローブ + 6秒二重確認**（`#!/bin/sh`・Bash 不要、Debian/Ubuntu/Alpine/RHEL 対応；**中国本土 20 GB（CNY）**と**非中国本土 / 国際版 200 GB（USD）**の無料 CDT 枠を自動分離；`vnstat` 1分間隔＆UTC+8 自然月自動設定；独立 EIP `tx` 計測と共有帯域 `max(rx, tx)` 切替、月初補正、異常スパイク防御）。 |
| **多段階遮断・自動帯域制限 & 節約停止** | **停止＋通知**、**無電源断ソフト遮断（EIP 解除 / 専用 SG 送信ブロック＋毎月1日自動復旧）**、**通知のみ**に加え、**オプトイン閾値前自動帯域制限**（既定オフ、既定 85% → 50 Mbps、共有帯域パッケージ＆固定帯域インスタンスは自動スキップ、翌月 1 日 UTC+8 自動復帰またはワンクリック手動復帰）に対応。全体・個別に `StopCharging` / `KeepCharging` 設定可。 |
| **4ステップ無損失 EIP 交換** | 交換前に **12項目のクラウド属性**（`BGP`/`BGP_PRO`、課金方式、帯域、リソースグループ、削除保護、共有帯域パッケージ）を照合。新 EIP を元の共有帯域パッケージへ自動再加入＆全関連 DNS 更新；旧 IP を一時保持してワンクリック原状復帰も可能。 |
| **シフト表 & 毎時トラフィック均等化** | **シフト（Shift）**：`00:00–24:00` 日次表、`1–31` 日月次表（日次時間帯と併用可）、固定時間切替、空き時間帯の全停止、起動停滞（3回/180秒）時の自動繰上げ。<br>**均等化（Balance）**：`1/3/6/12/24` 時間毎時判定、即時均等化、メンバー別待機ポリシー（`keep`/`stop`）。 |
| **単機キープアライブ稼働窓** | インスタンスごとに日次時間帯（`24:00`・日付跨ぎ `20:00–06:00` 対応）と月次日付範囲（`1–31` 日）の積集合で稼働制御；時間外停止では誤報を出さず、編排グループ参加時は自動譲歩。 |
| **ローカル注釈＆アカウント別分類** | **インスタンスのローカル別名**（クラウド書込権限不要・同期で消えない）、8色タグ・最大8カスタムタグ・運用メモ・**一括タグ/色付与**；全画面で**アカウント識別ピル**＆**アカウント別グループ表示**、**`ssh root@IP` ワンクリックコピー**、アカウント/DNS/編排メモ（マスク時非表示）に対応。 |
| **複合条件ローテーション（OR / AND）** | **通信量 N GB / 連続稼働 N 日（日・時間換算、≤ 744h） / 月額予算**を自由に組合せ、**OR（いずれか達成で節約停止切替）**・**AND（全条件達成で切替）**を実行。全員到達時の安全停止/継続選択および第 5 ウィザードテンプレートに対応。 |
| **予算リレー & 4ステップウィザード** | 複数アカウント `budget` モード（`relay` / `equalize`）＆4ステップウィザード、親アカウント請求重複除外、未計上見積もり、4桁 `RoundDownDiscount`、上限到達時アクション、残量＆残日数予測。 |
| **ヘルスプローブ & 隠れ課金監査** | **TCP/HTTP/HTTPS プローブ**（SSRF 防止・応答時間記録・自動フェイルオーバー）および **隠れ課金一括スキャン＆安全クリーンアップ**。 |
| **明示的マルチドメイン DNS & DoH 検証** | **Cloudflare / Alibaba Cloud DNS / Tencent DNSPod / Huawei Cloud DNS** 対応（読み取り専用疎通テスト付き）；複数レコードを単機/グループに紐付け、**ドメイン＆IP ワンクリックコピー**（マスク中自動保護）および **AliDNS + Cloudflare DoH 二重検証**に対応。停止や切替中も有効な IP を保持して空書きを防止。 |
| **SG JIT / ECS 運用 / Cloud Assistant** | **セキュリティグループ**：クライアント IP 即時許可、`1–24h` JIT 自動取消、5分毎の自宅 DDNS 同期、`0.0.0.0/0` 警告。<br>**ECS 運用**：改名・POST パスワード再設定・削除保護・自動解放予約・期限付きスナップショット/復元・アーキテクチャ適合 OS 再インストール；**Cloud Assistant（デフォルト無効・3種内蔵テンプレート限定）**。 |
| **クーポン・リアルタイム見積・ホスト監視** | **クーポン / リソースパック / 期限管理**＆`DescribeInstanceHistoryEvents` 事前警告；作成前 **`DescribePrice` リアルタイム見積**＆**Spot 価格レーダー**；軽量 **CPU/メモリ/ディスク監視**（ローカルプローブ優先・CMS 補完）、**日次課金急増警告**、**一括アカウント権限診断**。 |
| **一括操作 & Spot 代替スペック復旧** | 複数選択での **起動 / 節約停止 / 再起動 / 一括帯域変更（`modify_bandwidth`） / 停止モード設定 / メンテ引継ぎ**、`SSH Config` / `CSV` 出力；Spot 再構築テンプレートは**代替スペック（`FallbackInstanceTypes`）＆Spot 価格レーダー連携の最安ゾーン自動フォールバック**に対応。 |
| **Plan A 読み取り専用 GHCR 版検知** | ゼロ特権単一コンテナ設計（`docker.sock` 不要・オンライン自動更新器なし）；GHCR マニフェストを読み取り専用で確認し赤ドットから GHCR ページへ直行、**7 種の配備方式**（`docker_compose` / `deploy_script` / `docker_run` / `podman` / `kubernetes` / `systemd` / `source`）と永続ボリューム状態を自動判定し、無損失アップグレードコマンドを生成（`ECS_DISABLE_RELEASE_CHECK=1` で無効化可）。 |
| **費用センター（BSS）& 予算保護** | 中国版（CNY）・国際版（USD）の残高・月額消費・割引/端数切捨て/未払内訳・7/14/30日明細・残高低下警告・日次課金急増警告・**予算リレードライラン試算**。 |
| **おやすみ通知・Passkey・TG Bot・暗号化バックアップ** | **SMTP**、**双方向 Telegram Bot**（`/rotations`、`/billing`、インライン操作＆プローブ校正）、**独立 Bark**、**Webhook**、**アラート嵐の緊急優先集約**、**夜間おやすみ時間帯**；**複数デバイス Passkey**、権限分離 API Key、**Argon2id + SecretBox** バックアップ（`.ecsbkp` **復元前プレビュー＆SHA-256 検証付き**）。 |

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

### 無停止アップグレード・パスワード初期化・完全アンインストール（ボリューム削除）

```bash
# データ完全保持アップグレード（SQLite スキーマを自動マイグレーション）
docker compose pull && docker compose up -d

# 管理者パスワードを忘れた場合のリセット（データは保持されます）
docker exec -it -u ecs-controller ecs-controller ecs-controller reset-password

# コンテナおよびデータボリューム（controller_data）を完全削除して初期化やり直し
docker compose down -v
# クローンディレクトリに旧 ./data/data.sqlite が残っている場合は再移行防止のため併せて削除：
# rm -rf ./data/data.sqlite ./data/.secret_encryption.key

# 死活・稼働準備チェック（Uptime Kuma 等の監視連携に対応）
curl -fsS http://127.0.0.1:43211/healthz
curl -fsS http://127.0.0.1:43211/readyz
```

---

## Alibaba Cloud RAM 最小権限ポリシー

ルートアカウントの AccessKey は絶対に使用せず、[Alibaba Cloud RAM コンソール](https://ram.console.aliyun.com/) で専用の RAM ユーザーを作成し、以下のカスタムポリシーを付与してください。

### プラン A：全機能対応カスタムポリシー JSON（推奨）

<details open>
<summary><b>クリックして開閉：プラン A JSON（監視・自動停止・予算リレー・隠れ課金整理・EIP 交換・Spot・BSS 対応）</b></summary>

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
<summary><b>v3 オプション拡張 RAM 権限（最小権限の原則に基づき3層から必要なもののみ追加）</b></summary>
<br />

- **第1層 · 読み取り専用インサイト**（クーポン/リソースパック、リアルタイム見積、Spot 価格レーダー、システム保守イベント、CMS 最新メトリクス）：
  - `bssapi:QueryCashCoupons`、`bssopenapi:QueryCashCoupons`、`bssapi:QueryResourcePackageInstances`、`bssopenapi:QueryResourcePackageInstances`
  - `ecs:DescribePrice`、`ecs:DescribeSpotPriceHistory`、`ecs:DescribeInstanceHistoryEvents`
  - `cms:DescribeMetricLast`
- **第2層 · セキュリティグループ JIT＆ECS 運用操作**（SG 取消・改名/パスワード/自動解放・一時スナップショット復元・OS 再インストールを使う場合のみ）：
  - `ecs:RevokeSecurityGroup`、`ecs:ModifyInstanceAttribute`、`ecs:ModifyInstanceAutoReleaseTime`
  - `ecs:CreateSnapshot`、`ecs:ResetDisk`、`ecs:ReplaceSystemDisk`
- **第3層 · Cloud Assistant 独立 Opt-In 権限（高権限注意・デフォルト無効のため通常は付与不要）**：
  - `ecs:DescribeCloudAssistantStatus`、`ecs:RunCommand`、`ecs:DescribeInvocationResults`
  - ⚠️ **セキュリティ注意**：`ecs:RunCommand` は高権限 API です。システム設定で Cloud Assistant を明示的に有効化する場合のみ付与してください（バックエンドは内蔵3テンプレートのみ許可し、任意のシェル実行は不可）。

</details>

---

## ご利用と判読上の注意事項

- **トラフィックプール独立保護ロジック（中国本土 20 GB vs 非中国本土 / 国際版 200 GB）**
  - ダッシュボードの合計使用量は俯瞰表示用であり、各プールは独立して `当該プール有効使用量 >= プール上限 × 遮断率` で判定されます（例：非中国本土 `200 GB × 95% = 190 GB`、中国本土 `20 GB × 95% = 19 GB`）。`sts:GetCallerIdentity` による同一親アカウント指紋（ハッシュ化保存のみ）に基づき、**中国本土 20 GB 無料 CDT プール（CNY 課金・`$0.50` 端数切捨てなし）** と **非中国本土 / 国際版 200 GB 無料 CDT プール（USD 課金）** を自動分離します。同一親アカウント配下の複数 RAM キーは同じ共有プール名で合算できますが、別アカウント同士は絶対に統合しないでください。
  - **物理的ゼロ超過非保証の境界に関する免責**：有効使用量は `max(CDT 公式台帳, プール内重複除外 CMS 累計, オンライン 15 秒ローカルプローブ)` を採用し、閾値到達時は **6 秒間隔の二重確認** で一時スパイクを排除します。ただし Alibaba Cloud CDT にはネイティブの強制通信量上限がなくクラウド側計測にも遅延が存在するため、15 秒プローブや自動帯域制限を有効化しても**極端な高帯域バースト下での物理的ゼロ超過は保証できません**。`≤ 200 Mbps` 回線では `90%–95%`、`500–1000 Mbps` 高速回線では `85%–88%` ＋ **15 秒プローブ ＋ 閾値前自動帯域制限** の併用を推奨します。
- **閾値到達前の自動帯域制限（オプトイン・既定オフ）**
  - システム設定から任意で有効化できます（既定オフ、既定トリガー **85% → 50 Mbps へ一時制限**、遮断閾値未満である必要があります）。独立パブリック IP / 独立 EIP インスタンスのみ対象で、**共有帯域パッケージおよび固定帯域インスタンスは自動スキップ**されます。**翌月 1 日（UTC+8）の月次リセット時に元の帯域へ自動復帰**するほか、インスタンス詳細からいつでも**ワンクリック手動復帰**できます。
- **国際版 `$0.50 USD` 端数切捨て非保証に関する免責と予算リレー**
  - **重要な免責事項**：Alibaba Cloud の請求端数切捨て（`RoundDownDiscount`）はクラウド事業者の課金ルールにより動的に決定されます。**本コンソールはいかなるアカウントに対しても `$0.50 USD` やその他金額の端数切捨て適用を保証しません**。また**中国本土（CNY）アカウントには `$0.50` 端数切捨て制度はありません**。本機能の主目的は各アカウントの月額消費を設定上限内に抑えつつ複数アカウントを自動リレーすることにあります。`0.40–0.45 USD` 閾値、未計上分の保守的見積もり、`StopCharging` 節約停止、月末の隠れ課金ヘルスチェックとの併用を推奨します。
- **15秒純 POSIX ローカルプローブと共有帯域計測モード**
  - 「インスタンス → 詳細 → ローカル通信量プローブ」から導入/削除コマンドをワンクリック生成できます（**15 秒周期報告 ＋ 6 秒二重確認**）。リバースプロキシのサブパス配下で運用する場合は「設定 → 収集と費用」に `public_url` を設定してください。
  - 独立 EIP は既定で **送信（`tx`）のみ**、共有帯域パッケージ参加インスタンスは **送受信最大値（`max(rx, tx)`）** へ切替可能で、月途中導入時のクラウド実績値による初期オフセット補正にも対応します。
- **Plan A 読み取り専用 GHCR 版検知とセキュリティ境界**
  - 本コンソールは単一コンテナ・ゼロ特権を堅持し、**`docker.sock` のマウントやコンテナ内オンライン自動更新は一切行いません**。「設定 → バージョン情報」から GHCR のマニフェストを読み取り専用で確認し、新イメージがある場合は赤ドット通知＋パッケージページ直結リンクを表示、7 種の配備環境と永続ボリューム状態（一時ストレージ時は警告）を自動判定して無損失アップグレードコマンドを案内します。完全オフライン環境では `ECS_DISABLE_RELEASE_CHECK=1` で無効化できます。
- **4ステップ無損失 EIP 交換とマルチドメイン DNS 保護**
  - 従量課金（`PostPaid`）の独立 EIP のみワンクリック交換に対応します（固定パブリック IP や PrePaid EIP は安全にブロック）。交換時は **「旧 IP を保持」** を選び、疎通と DNS 反映を確認してから旧 EIP を解放してください（未紐付け EIP 保持中は少額の時間課金が発生するため確認後は速やかに解放してください）。
- **ワンクリックマスクと暗号化バックアップ**
  - 右上の「プライバシーマスク」は全 IP・キー先頭・インスタンス ID・ドメイン・アップグレードコマンド・備考をテーマ別 SVG モザイクで遮蔽します（共有時はブラウザの URL バーにもご留意ください）。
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

## 開発と回帰テスト

```bash
# Go 静的解析および全8パッケージ競合検出テスト
go vet ./...
go test -race -count=1 ./...

# フロントエンドロジック・12テーマ契約・グローバルうまるロゴ・プライバシーマスク単体テスト（全129件）
node --test tests/*.cjs

# マルチビューポート ヘッドレス Chrome プライバシー＆レスポンシブ検証
node tests/browser/privacy.cjs
```

---

## ソースコード帰属とオープンソース謝辞

本プロジェクトは以下の上流オープンソースプロジェクトのソースコード・設計およびサードパーティ製ライブラリを活用しています。すべての原作者とコミュニティ貢献者に深く感謝いたします：

### 1. 上流コアプロジェクト署名

| リポジトリ | 原作者・貢献者 | ライセンス | ソース・機能の由来 |
| :--- | :--- | :---: | :--- |
| [`wang4386/CDT-Monitor`](https://github.com/wang4386/CDT-Monitor)（`main`） | **青柠**（NodeSeek `@qning` / [`@wang4386`](https://github.com/wang4386)）、[`@xiamiyu123`](https://github.com/xiamiyu123)、[`@260yinpan`](https://github.com/260yinpan)、[`@GGBondHere`](https://github.com/GGBondHere)、[`@imengying`](https://github.com/imengying)、[`@kfqkfy`](https://github.com/kfqkfy) | MIT | NodeSeek 初となる単一 Go + SQLite アリババクラウド CDT 監視＆ECS 自動制御基盤。共有プール重複除外、`KeepCharging`/`StopCharging`、CNY/USD 請求キャッシュ、API キー、WebDAV/S3 暗号化バックアップ、多チャネル通知の礎を構築 |
| [`Kori1c/ecs-controller`](https://github.com/Kori1c/ecs-controller)（`main`） | [`@Kori1c`](https://github.com/Kori1c)、[`@xixi-zhao`](https://github.com/xixi-zhao) | MIT | `wang4386/CDT-Monitor` を基盤に CMS + CDT 二重検証、ECS 作成ウィザード＆管理 EIP 交換、Passkey ログイン、小数6桁請求精度整合、ログアニメーション、ワンクリック晶砂プライバシーマスクへ発展 |
| [`BeacherZ/CDT-Management`](https://github.com/BeacherZ/CDT-Management)（`main`） | [`@BeacherZ`](https://github.com/BeacherZ)、[`@PyGuy2`](https://github.com/PyGuy2) | MIT | 4ステップ無損失 EIP 交換（共有帯域パッケージ再加入・旧 IP ロールバック）、シフト表（`0–24h` / `1–31` 日 / 空き停止 / 起動停滞繰上げ）、毎時トラフィック均等化、単機キープアライブ時間帯、明示的マルチドメイン DNS、`vnStat` 分単位プローブ補正、独立 Bark 通知 |
| コミュニティ PR #2 テーマ貢献 | [`@AiLi1337`](https://github.com/AiLi1337) | MIT | 第 12 テーマ **Shadcn UI（Neutral Zinc）** の無彩色パレット、1px ボーダー仕様、二重リングフォーカス設計を提供 |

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
