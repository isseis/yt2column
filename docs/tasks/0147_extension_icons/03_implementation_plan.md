# 実装計画書：拡張機能のアイコン（公開用のビルドと開発用のビルド）

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-02 |
| Review date | 2026-12-02 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要

**目的:** [01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-005 と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、公開用のビルドと開発用のビルドのそれぞれに形と色の違うアイコンを付け、PNG とハッシュの記録を作る開発ツール・成果物の検査・テスト・開発者向けの文書を整える。

**実装方針:**

- 設計書の 8 章と同じ 3 つのフェーズ（開発ツール → アイコンとビルドと検査 → 文書）で進める。
- 拡張のビルドとテストがコミットの間で壊れないよう、設計書 8 章で同じコミットに入れると定めた組を守る。
- Go と TypeScript のソースコード（コメント・識別子・文字列リテラル）は英語で書く（`CLAUDE.md` の「Go Idioms」の例外を除く）。
- 新しい npm パッケージと Go モジュールは追加しない（AC-18）。

### 1.1. 既存コード調査結果

既存のファイルと行番号は、コミット `f62b651d`（`origin/main`）で確かめた。設計書が確かめたコミット `54dc0779` から `f62b651d` までの変更は `docs/tasks/0147_extension_icons/`・`docs/dev/adr/0026-extension-platform.md`・`internal/fixprguard/`・関連ガイドのみであり、本タスクが変更する既存コードの行番号は設計書とすべて一致する。

- **申し送り:** [design_handoff.md](design_handoff.md) の H-01〜H-09 はすべて設計書 1.1 節に記録済みである。`implementation_handoff.md` はない。
- **manifest とビルド・検査:**
  - `extension/static/manifest.json:1-25` に `icons` はなく、`action` は `default_popup` のみ持つ（`manifest.json:13-15`）。
  - `extension/scripts/build-variant.ts:1-94` がビルドの種類ごとの違いを 1 か所に集めている。`devManifest`（`build-variant.ts:79-94`）は `key` を除き `name` を変えるだけで、アイコンの参照はそのまま引き継げる。
  - `extension/scripts/build.ts:265-281` が `static/` を写した後に開発用の `manifest.json` と `buildKind.js` を上書きしている。開発用のアイコンの上書きは同じ分岐に足す。
  - `extension/scripts/check-dist.ts:108-123` の `expectedFiles` は変えない。`staticCopyViolations`（`check-dist.ts:314-336`）に上書きされるアイコンの除外を足し、`checkDist`（`check-dist.ts:462-507`）にアイコンの参照・形式・寸法・上書き・混入・`.svg` 禁止の検査を足す。`referenceViolations`（`check-dist.ts:221`）と同じく、`iconReferenceViolations` は `actual.has("manifest.json")` のときだけ走らせる。
- **拡張のテスト・ESLint・Node 標準ライブラリ:**
  - `extension/eslint.config.js:273-275` が `DOMParser` を全ファイル（`test/` を含む）で禁止している。元の SVG の XML 解析（`iconSvg.test.ts`）では `DOMParser` を使わず、`new JSDOM(svgText, { contentType: "image/svg+xml" })` を使う（`check-dist.ts:165`・`style.test.ts:82` と同じ `jsdom` を再利用する）。
  - `extension/test/style.test.ts:212-236` の WCAG コントラスト計算（`channel`・`linear`・`luminance`・`contrast`）を `extension/test/helpers/contrast.ts` に移し、`style.test.ts` と `iconSvg.test.ts` から再利用する。`extension/test/helpers/paths.ts:5-12` の `extensionDir` も再利用する。
  - 既存の `manifest.test.ts:108-128,160-162`・`checkDist.test.ts:28-46,105-114,116-145,150-154,271-289,443-454,678-690`・`build.test.ts:170-190,347-371`・`buildVariant.test.ts` は、設計書 3.7 節のとおり更新する。特に `checkDist.test.ts` では `writeManifest`（`28-46`）・`writeManifestWithKey`（`105-114`）にもアイコンを加え、`accepts a tree without static/`（`150-154`）と `reports only the set violation...`（`271-289`）の前提を壊さない構成にする。
  - `extension/scripts/has-extension-changes.sh:47` は `extension/*` と `Makefile` と `docs/dev/guides/development.md` をすでに拾うので、CI の変更判定スクリプトの変更は不要である。
  - Node.js v24.21.0 で `node:zlib` の `crc32` 関数と `inflateSync(buf, { info: true }).engine.bytesWritten` による zlib ストリーム末尾の余剰バイト検出が動作することを手元で確かめた（外部前提の検証元: Node.js v24.21.0 実測）。
- **Go 開発ツール・Makefile・ガードテスト:**
  - `internal/cmdrunner/runner.go:25-60,96` の `cmdrunner.NewOS`（`ProcessGroup`・`GroupStopGrace`・`WaitDelay`・`MaxOutput`・`Env`・`Dir`）と `internal/signalrun/signalrun.go:42` の `signalrun.Run` をそのまま再利用する。`cmd/iconpng` は `cmd/coveragecompare/main.go:65-72` の `heldSignals` と同じくシグナルを保持する（1.3 節。`make icons` のレシピの転送で 2 回目のシグナルが届いても、Chrome の停止と一時ファイルの削除の前にプロセスが死なないため）。
  - `Makefile:175,194-226` と `internal/devguard/makefile_test.go:167-390` が都度ビルド型ツールのレシピとテストの既存パターンである。
  - `cmd/yt2column/extension_docs_test.go:31,37` の `extTargetRE`・`claudeExtTargetRE` は `ext-` で始まるターゲットだけを対象とするため、`make icons` の追加と衝突しない。
  - `internal/config/envaccess_test.go:65-114` の `allowedEnvRefs` に `cmd/iconpng/main.go`（`call:os.Environ`: 1）を足す必要がある。
  - `internal/testsplit/declare.go:36-47` の `DevCommands` に `./cmd/iconpng` を足す必要がある。
  - `internal/pipeline/pipeline_test.go:632-671` の `TestPackageReferenceListsPackages` と `docs/dev/conventions/package_reference.md:5-6` は、新しいパッケージを追加するコミットと同じコミットで `package_reference.md` に行を足すことを求める。
  - `docs/dev/conventions/dev_tools.md:20-23`（「Kinds of tools」の `per-run tool` 段落）が都度ビルド型ツールの一覧であり、Rule 5 の `### Per-run tools`（`161-163`）は一覧を持たない。
  - `cmd/yt2column/devbuild_docs_test.go`・`extension/test/jobCodes.test.ts`・`extension/test/manifest.test.ts:141-151` が `docs/dev/guides/development.md` の変数表・ジョブ記録の表・最小 Chrome 版を読む。これらは変更しない。
- **Chrome の起動スイッチ（外部前提: Chromium ソースの `headless/app/headless_shell_switches.cc` およびブラウザ層スイッチ定義・Chrome for Testing 文書に基づく候補。手元の `chrome-headless-shell` での受理・挙動と `file://` URL 復号は未実測であり、ステップ 1-1 の実装前ゲートで確かめる）:**
  - 設計書 3.3 節の 6 つの性質に対応するスイッチは次の組とする（ステップ 1-1 で `chrome-headless-shell` の実際の受理と副作用なしを確認する）。
    - ヘッドレス・倍率・寸法・出力: `--headless`、`--force-device-scale-factor=1`、`--window-size=<N>,<N>`、`--screenshot=<出力パス>`
    - 透明背景・スクロールバー非表示: `--default-background-color=00000000`、`--hide-scrollbars`
    - 色プロファイル固定: `--force-color-profile=srgb`
    - 一時プロファイル・初回画面・拡張・同期の抑止: `--user-data-dir=<一時プロファイル>`、`--no-first-run`、`--no-default-browser-check`、`--disable-extensions`、`--disable-sync`
    - バックグラウンド通信・更新・クラッシュ報告の抑止: `--disable-background-networking`、`--disable-component-update`、`--disable-crash-reporter`
    - OS のキーチェーン・秘密ストア抑止: `--use-mock-keychain`（macOS）、`--password-store=basic`（Linux）
  - 末尾の位置引数には、`url.URL{Scheme: "file", Path: <一時 HTML の絶対パス>}` で組み立てた `file://` URL を渡す（Go の `url.URL` が空白や `#`・`?`・`%` をパーセント符号化することを前提とし、Chrome での読み込みもステップ 1-1 で確かめる）。
- **元の SVG の幾何値と外形の地の色の検証点（issue #1161 の合意したプロトタイプ SVG、設計書 3.3 節・3.4 節）:**
  - `viewBox="0 0 128 128" width="128" height="128"` とし、外形（`id="ground"`）はプロトタイプを中心 `(64, 64)` から 120/112 倍に拡大して、縁取りの色の `stroke`（公開用は `#4285F4`、開発用は `#D4700A`、設計書 3.4 節）と `stroke-width="8"` を付ける。
    - 公開用（`release.svg`）: `<rect id="ground" x="4" y="4" width="120" height="120" rx="25.7143" .../>`（`rx` は `24 × 120 / 112 = 180 / 7`）
    - 開発用（`dev.svg`）: `<polygon id="ground" points="34,4 94,4 124,34 124,94 94,124 34,124 4,94 4,34" .../>`
  - 中の 10 要素の描く順・タグ・幾何属性（両 SVG 共通。塗りの色は要件書 F-001・F-002 の表による）:

    | 描く順 | `id` | 要素 | 幾何属性 |
    |---|---|---|---|
    | 2 | `video-circle` | `circle` | `cx="40" cy="40" r="19"` |
    | 3 | `play` | `polygon` | `points="35.5,31 50,40 35.5,49"` |
    | 4 | `arrow-stem` | `rect` | `x="33" y="64" width="6.5" height="22" rx="3"` |
    | 5 | `arrow-foot` | `rect` | `x="33" y="79.5" width="20" height="6.5" rx="3"` |
    | 6 | `arrow-head` | `polygon` | `points="48,73 60,82.75 48,92.5"` |
    | 7 | `page` | `rect` | `x="64" y="42" width="44" height="64" rx="7"` |
    | 8 | `heading` | `rect` | `x="71" y="52" width="30" height="9" rx="2.5"` |
    | 9 | `line-1` | `rect` | `x="71" y="67" width="30" height="6.5" rx="2"` |
    | 10 | `line-2` | `rect` | `x="71" y="79" width="30" height="6.5" rx="2"` |
    | 11 | `line-3` | `rect` | `x="71" y="91" width="20" height="6.5" rx="2"` |

  - **外形の地の色を確かめる 1 点の `viewBox` 座標:** `(76, 28)` とする。16×16（画素 `(9, 3)`、`viewBox` 上の `[72, 80] × [24, 32]`）でも上辺の縁取り内端（`y=8`）から 16 単位、`page` 上端（`y=42`）から 10 単位、`video-circle` から約 14 単位、開発用の右上斜辺内端（`x - y ≈ 84.34`）から 20 単位以上離れており、4 つのサイズすべてで純粋に外形の地になる。128×128 では 96×96 描画領域の開始点 `(16, 16)` を足して対応画素（`(73, 37)`）を求める。

### 1.2. 計画の際に決めたこと（2026-12-02）

- **`chrome-headless-shell` の動作の事前確認の時期:** フェーズ 1 の実装前ゲート（ステップ 1-1）に置き、PR-1 の `自動送信` を `hold` にする。
  - 理由: 計画書は一次資料で確認した Chromium のスイッチ名で作成し、コードを書く前に利用者が手元で 1 回だけ `chrome-headless-shell` の描画とアップデータ・キーチェーン非使用を確かめることで、計画作成時の準備コストを抑えつつ実装着手前に前提を検証できるため。確かめられないときは実装に入らず設計を見直す。
  - 人が選んだ。ADR の判断: なし（前提確認の時期という計画手順の選択であり、他タスクを縛らないため）。
- **外形の地の色を確かめる 1 点の `viewBox` 座標:** 利用者の承認を得て `gh issue view 1161` でプロトタイプ SVG を読み、`(76, 28)` に固定した（1.1 節）。
  - 理由: 設計書 3.3 節の「点の位置は計画で決め、`viewBox` の座標で宣言する」に従い、16×16 を含む全サイズで他要素や縁取りのアンチエイリアシングに掛からない点を数値で確定するため。あわせて中の 10 要素の幾何属性も 1.1 節に転記し、フェーズ 2 の実装時にネットワークアクセスを不要にした。
  - 人が選んだ。ADR の判断: なし（本タスク内で閉じる検査定数の決め方のため）。
- **`diff` 検証（AC-03・AC-18・AC-23）の方式:** 3 つとも「記録した差分の読み取り（recorded diff reading）」にする。
  - 理由: AC-03 は約 12 行の追加、AC-18 は空差分、AC-23 は `development.md` の 1 箇所周辺への 40〜60 行程度の変更見込みであり、`_checks/` スクリプトより変更規模に見合うため（[ADR-0016](../../dev/adr/0016-document-test-policy.md)）。`requirements_process.md` §4「Recorded diff reading」は文書の小さな差分を想定した記載だが、AC-03（`manifest.json`）と AC-18（依存定義 4 ファイル）は差分が極めて小さいため本タスクでは記録した差分の読み取りを選ぶ。PR レビューで異議がある場合、または実装時に `development.md` の差分が想定を超えて大きいときは、`requirements_process.md` §4 に従い `_checks/` スクリプトへ切り替える。
  - 人が選んだ。ADR の判断: なし（本タスク限りの検証方式の選択であり、規約自体は変更しないため）。
- **実装 PR の分割構成:** 4 PR 構成（フェーズ 1 を PR-1、フェーズ 2 を部品・SVG の PR-2 と PNG の生成とビルド・成果物の検査への組み込みの PR-3 に分割、フェーズ 3 を PR-4）とする。
  - 理由: フェーズ 2 に新規 PNG パーサ（`png.ts`）・SVG 検証テストと、`make icons` の実行とビルド・成果物の検査への組み込みが同居して規模が大きくなるため、前半（`chrome-headless-shell` 不要、`自動送信: auto`）と後半（`make icons` 実行が必要、`自動送信: hold`）に分けてレビュー負荷を下げる。どの PR も単独でグリーンゲート（`_context.md` の "Green gate" 参照）と `make ext-check` を通せる。
  - 人が選んだ。ADR の判断: なし（本タスク内の実装分割順であり、他タスクを縛らないため）。

### 1.3. 実装の際に決めたこと（2026-12-02）

- **`cmd/iconpng` はシグナルを保持する:** `cmd/coveragecompare/main.go` の `heldSignals` と同じく、SIGTERM・SIGINT・SIGHUP を `signalrun.Run` の外で購読し続け、2 回目のシグナルでプロセスが即死しないようにする。以前の「通常の `signalrun.Run` を使う」という決定を改める。
  - 理由: `make icons` のレシピは受けたシグナルを tool へ転送する。端末を閉じたときや `timeout make icons` のようにプロセスグループへシグナルが送られると、tool には直接の 1 回とレシピの転送の 1 回で SIGTERM が 2 回届く。通常の `signalrun.Run` は 2 回目で即死するため、Chrome（別のプロセスグループ）が上限なしの孤児で残り、一時ディレクトリと途中のファイルも残る。クロスチェックの指摘で、GNU make 3.81 で再現を確かめた。保持すれば、Chrome の停止は `GroupStopGrace` で時間の上限があり、停止しないときは強制終了される。
  - 採らなかった案: レシピで tool を別のプロセスグループに置く案（ジョブ制御の副作用の確認が要る）、既知の制限として残す案（孤児の Chrome が残りうる）。
  - 人が選んだ（`/runplan` のセッション内の質問）。ADR の判断: なし（開発ツール 1 つの終了処理であり、他タスクを縛らないため）。

### 1.4. 実装の際に決めたこと（2026-12-03）

- **実機での見え方の確認は、Brave だけで行う:** ステップ 3-1 の目で確かめる確認を、Brave のライト・ダーク両テーマで行い、Chrome は省略する。以前の「Chrome と Brave の両方で確かめる」という計画を改める。
  - 理由: 両ブラウザのツールバーの背景の色は、ライトがどちらも `#FFFFFF`、ダークが Chrome `#3C3C3C`・Brave `#39393B` と近い（設計書 3.4 節）。Brave で形と色の区別を確かめれば、Chrome のツールバーでも同じ意匠がほぼ同じ背景の上で見える（背景の色は近いが同じではない。拡張機能の管理画面の背景の色は Chrome と Brave で比べていないので、Chrome の管理画面は確認しないままにする）。AC-21 のコントラストは、設計書 3.4 節の 4 つのツールバーの色のすべてに対して `iconSvg.test.ts` が確かめている。
  - 採らなかった案: Chrome でも同じ確認を行う案（利用者の判断で、確認の手間に対して得られる情報が少ない）。
  - 人が選んだ（`/runplan` のセッション内の質問）。ADR の判断: なし（AC の検証に含めない手での確認の範囲であり、他タスクを縛らないため）。
- **`chrome-headless-shell` の取得手順は、macOS の実測だけを具体的に書く:** `development.md` には、macOS（Apple Silicon）で実際に使った取得と展開、実行ファイルの場所を書き、ほかの OS は展開したディレクトリの実行ファイルを使うという一般則にとどめる。以前の「OS ごとの実行ファイルの場所を書く」という計画を改める。
  - 理由: 実測したのは macOS だけで、ほかの OS の実行ファイルの場所を確かめていない。確かめていないパスを書かない（`CLAUDE.md` の「Reject, don't normalize」の考え方に合わせる）。
  - 採らなかった案: ほかの OS のパスも一次資料から書く案（このセッションでは実測で確かめられない）。
  - 人が選んだ（`/runplan` のセッション内の質問）。ADR の判断: なし（開発者向けの文書の記述範囲であり、他タスクを縛らないため）。

## 2. 実装ステップ

### フェーズ 1: 開発ツール

設計書 3.3 節・4 章・5 章・6.1 節・7.1 節・7.3 節・8 章の「1. 開発ツール」に従い、Go の都度ビルド型ツール `iconpng` と `make icons`、および関連する登録・一覧を実装する。

#### ステップ 1-1: `chrome-headless-shell` の動作の事前確認（実装前の手動ゲート）

- **対象:** 利用者の手元環境（リポジトリのファイルは変更しない）
- **作業内容:**
  - [x] 利用者が PR-1 の `/runplan 0147` 着手前に `chrome-headless-shell` を手元に用意し、1.1 節の起動スイッチ・環境変数 allowlist（`HOME`・`TMPDIR` のみ）・一時 `--user-data-dir` で 16×16 の透過 PNG を 1 枚描かせ、アップデータも macOS キーチェーンも動かないことを確かめる（設計書 1 章「描かせる Chrome」・7.2 節）。
  - [x] `/runplan 0147` はステップ 1-2 を始める前に、利用者から確認結果（検証した `chrome-headless-shell` の版・OS と副作用なしの確認）を受け取って本ステップに印を付ける。想定どおりに描けない、または副作用がある場合はステップ 1-2 に進まず停止し、設計書と計画書を見直す。
- **完了条件:** 16×16 の透過 PNG が得られ、アップデータの起動やキーチェーンへのアクセスが起きないことを利用者が確認済みであること。
- **確認結果（2026-12-02、利用者の報告）:** Google Chrome for Testing 158.0.8127.91 の `chrome-headless-shell`、macOS 26.6.2（25G83）で、16×16 の透過 PNG を描け、アップデータ・キーチェーンの副作用がないことを確認した（利用者の報告は「OK」）。

#### ステップ 1-2: `internal/iconpng` の実装・ユニットテストと `package_reference.md` の更新

- **変更・作成するファイル:** `internal/iconpng/iconpng.go`（および責務分割した同パッケージのファイル）、`internal/iconpng/iconpng_test.go`、`docs/dev/conventions/package_reference.md`
- **作業内容:**
  - [x] 設計書 3.3 節の `Options`・`Run(ctx, opts)` と 4 章の 5 つの sentinel error（`ErrUsage`・`ErrPrepare`・`ErrChrome`・`ErrRender`・`ErrWrite`）を実装する。検証済みのリポジトリ／一時パスに対するファイル I/O で `gosec` の指摘が出る場合は、最小の行だけに理由コメント付きの `//nolint:gosec` を付ける。
  - [x] 入力検証（`--root`・`--chrome` の絶対パス検査）、元の SVG 2 ファイルの 1 回読み込み、事前の置き場所検査（既存 8 PNG・2 SVG 以外の `.svg`/`.png` があれば `ErrPrepare` で中止）を実装する。
  - [x] `cmdrunner.Options`（`HOME`/`TMPDIR` のみの非 nil allowlist `Env`、`ProcessGroup` 有効、非ゼロの `GroupStopGrace`・`WaitDelay`、十分な `MaxOutput`、一時 `Dir`）、60 秒の起動制限時間、CSP 付き一時 HTML 生成（128×128 は 96×96 + 余白 16px、他サイズは全面）、1.1 節の起動スイッチと `url.URL` による `file://` URL の組み立てを実装する。
  - [x] Chrome 出力の検証（ファイルサイズ上限、IEND の後の余剰バイト検査、寸法・透過画素形式、4 つの角の透明、128×128 の外周 16px 帯の透明、`viewBox` `(76, 28)` に対応する画素の不透明・外形の地の色の一致）を実装し、全 8 枚検証後にのみ同ディレクトリの一時ファイル経由で PNG → `SHA256SUMS` の順に書き込む（設計書 3.3 節・4 章・6.1 節）。
  - [x] Chrome を起動しない偽 `cmdrunner.Runner` によるユニットテストを書き、設計書 7.1 節・7.3 節の全観点を確かめる。対象は、`ErrUsage`、環境変数 allowlist と非 nil・秘密変数遮断、起動スイッチ、128×128 余白ページ、`ErrChrome`（起動失敗・非ゼロ終了・タイムアウト・`ErrOutputTooLarge`）と `ErrRender` の区別、各異常時に何も書き込まないこと、キャンセル時の後始末、余剰ファイル検出、ハッシュの記録の形式と単一読み込みの一貫性、および `ErrWrite` 時の報告である。
  - [x] `docs/dev/conventions/package_reference.md` の「Development Tools」に `internal/iconpng` の行を同じコミットで追加する（`package_reference.md:5-6`、AC-25）。壊し確認の結果をコミットメッセージに記録する。
- **完了条件:** `go test -tags test -race -v ./internal/iconpng ./internal/pipeline` が通り、`make lint` で指摘がないこと。

#### ステップ 1-3: `cmd/iconpng` の実装・テストと、関連ガード・一覧の更新

- **変更・作成するファイル:** `cmd/iconpng/main.go`、`cmd/iconpng/main_test.go`、`internal/config/envaccess_test.go`、`internal/testsplit/declare.go`、`docs/dev/conventions/package_reference.md`
- **作業内容:**
  - [x] `cmd/iconpng/main.go` を作成し、`--root`・`--chrome` の引数解析、シグナルを保持した `signalrun.Run` 下での `iconpng.Run` 呼び出し（`ParentEnv: os.Environ()`、`cmdrunner.NewOS` のアダプタ渡し）、および終了コード（成功 0・一般失敗 1・`ErrUsage` 2）を実装する（設計書 3.3 節・4 章）。
  - [x] `cmd/iconpng/main_test.go` を作成し、正常系・`ErrUsage`（終了コード 2）・他エラー（終了コード 1）・シグナル取り消しを偽実行関数でテストする。
  - [x] `internal/config/envaccess_test.go:65-114` の `allowedEnvRefs` に `cmd/iconpng/main.go`（`call:os.Environ`: 1）を追加する。
  - [x] `internal/testsplit/declare.go:36-47` の `DevCommands` に `./cmd/iconpng` を追加する。
  - [x] `docs/dev/conventions/package_reference.md` の「Development Tools」に `cmd/iconpng` の行を同じコミットで追加する（AC-25）。
- **完了条件:** `make test`・`make lint`・`make deadcode`・`make doc-guard` がすべて通ること。

#### ステップ 1-4: `Makefile` の `icons` ターゲット・テスト、および `CLAUDE.md`・`dev_tools.md` の更新

- **変更するファイル:** `Makefile`、`internal/devguard/makefile_test.go`、`CLAUDE.md`、`docs/dev/conventions/dev_tools.md`
- **作業内容:**
  - [x] `Makefile` の `.PHONY` に `icons` を加え、`icons` ターゲットを実装する（`CHROME` を環境変数・コマンド行のどちらでも受け取り、未設定または空なら案内を出して失敗させ、値をレシピ文字列に展開せず引用して渡し、`COVERAGE_COMPARE_GOENV` 相当の環境で一時ディレクトリへビルド・実行し、シグナル転送と終了時の一時ディレクトリ削除を行う。設計書 3.3 節）。
  - [x] `internal/devguard/makefile_test.go` に `TestIconsRecipe` と `TestIconsRecipeForwardsSignal` を追加し、偽 `go` を使って `CHROME` 未設定・空文字列の拒否、環境変数・コマンド行の両経路、値渡し（シェル構文展開の抑止と `make -n` に値が出ないこと）、ビルド環境、シグナル転送、一時ディレクトリ削除を確かめる（`TestIconsRecipeForwardsSignal` では子プロセス・待機スタブの起動直後に `t.Cleanup` で停止を登録する）。
  - [x] `CLAUDE.md` の `### Extension Commands` に `make icons CHROME=<path>`（エージェントは利用者の承認を得て実行する旨を含む）を、`docs/dev/conventions/dev_tools.md:20-23`（「Kinds of tools」の `per-run tool` 段落）に `make icons` を追加する（AC-25）。
  - [x] AC-18 の差分記録（PR-1 分）を §7 に記入し、壊し確認の結果をコミットメッセージに記録する。
- **完了条件:** `make test`・`make lint`・`make deadcode`・`make doc-guard` がすべて通ること。

### PR-1 作成ポイント: iconpng developer tool and make icons target

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `feat(0147): アイコンの PNG とハッシュの記録を作る開発ツール iconpng と make icons を追加する`

**レビュー観点**: `internal/iconpng` の外部プロセス隔離（allowlist 環境変数・プロセスグループ・CSP 付き HTML・出力検証と無変更保証） / `cmd/iconpng` の終了コードとシグナル処理 / `Makefile` の `icons` レシピにおける `CHROME` 値渡しと一時ディレクトリ掃除 / `envaccess_test.go`・`testsplit`・一覧文書の整合

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-2（外部コマンドの隔離・信頼できない PNG の検証・一時ファイル経由の原子的書き込みとキャンセル後始末）と PR 末尾のステップ 1-4（POSIX シェルのシグナル転送と子プロセス後始末）が高リスクな処理を含むため（下位モデルでは空の allowlist で `Env` が nil になる誤り・IEND の後の余剰バイト検査漏れ・一部失敗時に置き場所を変更してしまう不具合やシグナル待機漏れが起きやすい）。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1283
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: アイコンとビルドと検査

設計書 3.1 節・3.2 節・3.4 節〜3.7 節・4 章・6.2 節・7.1 節・8 章の「2. アイコンとビルドと検査」に従い、独立してテストできる部品と元の SVG を先に整え、続いて PNG の生成と、ビルド・成果物の検査への組み込みを行う。

#### ステップ 2-1: WCAG コントラスト計算ヘルパーの抽出

- **作成・変更するファイル:** `extension/test/helpers/contrast.ts`、`extension/test/style.test.ts`
- **作業内容:**
  - [x] `extension/test/style.test.ts:212-236` の WCAG 相対輝度・コントラスト比の計算を `extension/test/helpers/contrast.ts` に移して公開する。
  - [x] `extension/test/style.test.ts` が `helpers/contrast.ts` から読み込むように変更する（既存の検証内容は変えない）。
- **完了条件:** `make ext-check` が通ること。

#### ステップ 2-2: `extension/scripts/build-variant.ts` の拡張とテスト更新

- **変更するファイル:** `extension/scripts/build-variant.ts`、`extension/test/buildVariant.test.ts`
- **作業内容:**
  - [x] `extension/scripts/build-variant.ts` に設計書 3.2 節の `IconSize`・`iconSizes`・`iconFile`・`Replacement`・`iconReplacements`・`devIconSources` を追加し、冒頭コメントに共有するアイコンのパスの宣言を追記する。
  - [x] `extension/test/buildVariant.test.ts` に `iconReplacements("release")`・`iconReplacements("dev")`・`devIconSources()` の検証と、`devManifest` が `icons` と `action.default_icon` をそのまま保持する検証（AC-08）を追加する。
- **完了条件:** `make ext-check` が通ること。

#### ステップ 2-3: 元の SVG・`.gitattributes`・`extension/test/iconSvg.test.ts` の作成

- **作成・変更するファイル:** `extension/icons/release.svg`、`extension/icons/dev.svg`、`.gitattributes`、`extension/test/iconSvg.test.ts`
- **作業内容:**
  - [x] 1.1 節の幾何値と設計書 3.4 節に従い、`extension/icons/release.svg` と `extension/icons/dev.svg` を作成する。
  - [x] `.gitattributes` に設計書 3.6 節の 3 規則（`extension/icons/*.svg text eol=lf`、`extension/icons/SHA256SUMS text eol=lf`、`extension/icons/dev/*.png -text`・`extension/static/icons/*.png -text`）を追加する。
  - [x] `extension/test/iconSvg.test.ts` を作成し、`new JSDOM(svg, { contentType: "image/svg+xml" })` と `helpers/contrast.ts` を使って設計書 7.1 節の全条件（許可要素・許可属性の制限、11 要素の描く順、外形の拡大縮小・平行移動、`viewBox` 内収まり、中の 10 要素の幾何値、F-001/F-002 の配色、縁取りの色と太さ下限、AC-21 のツールバー背景コントラスト、AC-22 の要素間コントラスト）を確かめる。
- **完了条件:** `make ext-check` が通ること。

#### ステップ 2-4: `extension/scripts/png.ts` とユニットテストの作成

- **作成するファイル:** `extension/scripts/png.ts`、`extension/test/png.test.ts`
- **作業内容:**
  - [x] 設計書 3.5 節の `PngSize`・`PngFormatError`・`readPngSize(bytes)` を `node:zlib`（`crc32` と `inflateSync(..., { info: true })`）だけで実装する。AC-12 の全条件（シグネチャ、チャンク長と CRC、IHDR と IEND の位置と IEND の後の余剰バイトなし、IHDR のカラータイプ・ビット深度・圧縮・フィルタ・インターレース・パレット PLTE の妥当性、IDAT の存在と完全展開と余剰バイトなし、Adam7 の 7 パスを含む走査線長の一致、フィルタ種別 0〜4）を確かめる。
  - [x] `extension/test/png.test.ts` を作成し、`node:zlib` で組み立てた正常 PNG（非インターレース・Adam7 インターレース・透過あり）の受理と、設計書 7.1 節が挙げる全異常ケースの `PngFormatError` 拒否を確かめる。
  - [x] AC-18 の差分記録（PR-2 分）を §7 に記入し、壊し確認の結果をコミットメッセージに記録する。
- **完了条件:** `make ext-check`・`make test && make lint`・`make deadcode`・`make doc-guard` がすべて通ること。

### PR-2 作成ポイント: variant declarations, source SVGs, and PNG validator

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4

**推奨タイトル**: `feat(0147): アイコンのパス宣言・元の SVG・PNG の検査部品とそのテストを追加する`

**レビュー観点**: `build-variant.ts` の 1 か所宣言と `devManifest` の保持 / 元の SVG 2 ファイルの幾何値・配色・コントラスト比（AC-04・AC-09・AC-21・AC-22）と `.gitattributes` の改行固定 / `png.ts` のチャンク・CRC・zlib 末尾余剰バイト・走査線長（Adam7 を含む）・フィルタ種別の検証

**実装モデル要件**: standard+high-review

**判定理由**: PR 末尾に置いたステップ 2-4 の PNG パーサが独立した高複雑度処理（カラータイプ×ビット深度の妥当性・Adam7 の 7 パス走査線長計算・zlib 末尾余剰バイト検出）を含むため（下位モデルではサブバイト深度の行端数切り上げや Adam7 の各パス寸法・末尾余剰バイトの判定を誤りやすい）。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1293
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 2-5: `make icons` の実行による PNG・`SHA256SUMS` の生成と `iconRecord.test.ts` の作成

- **作成するファイル:** `extension/static/icons/icon-{16,32,48,128}.png`、`extension/icons/dev/icon-{16,32,48,128}.png`、`extension/icons/SHA256SUMS`、`extension/test/iconRecord.test.ts`
- **作業内容:**
  - [x] PR-3 の `/runplan 0147` は対話セッションで開始する（`make icons` の実行には利用者の承認と手元の `chrome-headless-shell` のパスが要るため、`自動送信: hold` とする）。利用者の承認を得て（または事前に利用者が手元で実行して）`make icons CHROME=<chrome-headless-shell の絶対パス>` により公開用・開発用の PNG 計 8 枚と `extension/icons/SHA256SUMS` を生成する（AC-24）。
  - [x] `extension/test/iconRecord.test.ts` を作成し、設計書 3.6 節の全条件（書式・重複パス禁止・置き場所の未記録 `.svg`/`.png` 検出・欠損検出・SHA-256 照合・`build-variant.ts` とのパス集合一致）を確かめる（AC-15・AC-17）。壊した記録・欠損・余剰ファイルに対する失敗も一時ツリーまたは関数単位で確かめる。
  - [x] ここではまだコミットせず、ステップ 2-6 の変更とまとめて同一コミットに入れる（設計書 8 章の同じコミットに入れる組をそのまま守るため）。
- **完了条件:** `make ext-check`（`iconRecord.test.ts` を含む）が通ること。

#### ステップ 2-6: manifest・ビルド・成果物の検査の更新、既存テスト更新、および ADR-0026 の部分更新

- **変更するファイル:** `extension/static/manifest.json`、`extension/scripts/build.ts`、`extension/scripts/check-dist.ts`、`extension/test/manifest.test.ts`、`extension/test/checkDist.test.ts`、`extension/test/build.test.ts`、`docs/dev/adr/0026-extension-platform.md`
- **作業内容:**
  - [x] `extension/static/manifest.json` に `icons`（`16`・`32`・`48`・`128`）と `action.default_icon`（`16`・`32`・`48`）だけを追加する（AC-01〜AC-03）。
  - [x] `extension/scripts/build.ts` の開発用のビルド分岐（`build.ts:270-281`）で、`iconReplacements("dev")` の各ファイルを上書きコピーする。
  - [x] `extension/scripts/check-dist.ts` に設計書 3.5 節・4 章の検査（`actual.has("manifest.json")` で守った `iconReferenceViolations`、`iconReplacementViolations`、成果物内の `.svg` 禁止、`staticCopyViolations` での開発用上書きアイコンの除外）を実装する（AC-05〜AC-07、AC-10〜AC-14、AC-16）。
  - [x] 設計書 3.7 節・7.1 節と 1.1 節の調査結果に従い、既存テストを更新する。`manifest.test.ts` には `icons`・`action.default_icon` の検証を追加する。`checkDist.test.ts` では `beforeEach`・`writeManifest`・`writeManifestWithKey`・`makeDevTree` をアイコン対応にしつつ `accepts a tree without static/` と `reports only the set violation...` の前提を維持し、AC-05〜AC-07・AC-10〜AC-14・AC-16 と元ファイル欠損の受理・拒否ケースを追加する。`build.test.ts` には開発用のアイコン上書きと公開用の非上書きの検証を追加する。
  - [x] ステップ 2-5 の生成物・`SHA256SUMS`・`iconRecord.test.ts` と、本ステップの `manifest.json`・`build.ts`・`check-dist.ts`・テスト更新を同一コミットに入れる（設計書 8 章）。
  - [x] 続けて別コミットで、`docs/dev/adr/0026-extension-platform.md` の「食い違い」からコード側の記述を除き、`development.md` の残りだけを述べる形に改め（`docs/dev/conventions/adr.md`「Discrepancy statements」）、コミットメッセージに `Editorial correction:` 行を記録する。
  - [x] AC-03 と AC-18（PR-3 分）の差分記録を §7 に記入し、壊し確認の結果をコミットメッセージに記録する。
- **完了条件:** `make ext-check`・`make test && make lint`・`make deadcode`・`make doc-guard` がすべて通ること。

### PR-3 作成ポイント: generated icon PNGs, manifest, build overwrite, and dist check

**対象ステップ**: 2-5 / 2-6

**推奨タイトル**: `feat(0147): 生成したアイコンの PNG・ハッシュの記録・manifest・ビルドと成果物の検査を組み込む`

**レビュー観点**: `make icons` の生成物と `iconRecord.test.ts` の照合 / `manifest.json` の最小差分（AC-03） / `build.ts` の開発用のアイコン上書きと `check-dist.ts` の参照・混入・`.svg` 検査（AC-05〜AC-16） / 既存テスト（`manifest.test.ts`・`checkDist.test.ts`・`build.test.ts`）の前提維持と ADR-0026 の部分更新

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 2-6 が公開用の成果物への混入防止と厳格な manifest 検証を担う高リスクな検査変更（欠損ファイルのフェイルクローズ・パスを正規化せず拒否すること・既存テスト基盤の整合）を含むため（下位モデルでは欠損時の素通しやパスの緩い受理、既存 `checkDist.test.ts` 前提の破壊が起きやすい）。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1304
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 文書

設計書 3.1 節・7.2 節・8 章の「3. 文書」に従い、実ブラウザでの見え方を手で確かめたうえで、`development.md` を更新し、ADR-0026 の「食い違い」を除く。

#### ステップ 3-1: 実ブラウザでの見え方の手動確認（AC 対象外）

- **対象:** 利用者の手元の Brave（ライトテーマ・ダークテーマのツールバーおよび拡張機能の管理画面）
- **作業内容:**
  - [x] PR-3 のマージ後（PR-4 の `/runplan` 着手前）に、利用者が公開用のビルド（`extension/dist/`）と開発用のビルド（`extension/dist-dev/`）を Brave に並べて読み込み、ライト・ダーク両テーマのツールバーおよび拡張機能の管理画面で形と色が見分けられることを目で確かめる（設計書 7.2 節。AC の検証には含めない）。
  - [x] `/runplan 0147` はステップ 3-2 を始める前に、利用者から実機見え方確認の結果と、`development.md` に記載する `chrome-headless-shell` の取得方法・実行ファイルの場所（ステップ 1-1・2-5 の実測で確かめた手順）を受け取って本ステップに印を付け、PR-4 の説明に結果を記録する。
- **完了条件:** Brave のライト・ダーク両テーマで視認・区別できることを利用者が確認済みであること（Chrome は、ツールバーの背景の色が Brave と近いため、2026-12-03 の利用者の判断で確認を省略した）。
- **確認結果（2026-12-03、利用者の報告）:** Brave のライト・ダーク両テーマのツールバーと拡張機能の管理画面で、公開用（角丸のスクエアの UI Blue 系）と開発用（八角形の Amber 系）を形と色で見分けられた。Chrome は Brave と色が近いため、利用者の判断で確認を省略した。`chrome-headless-shell` は、Chrome for Testing の `chrome-headless-shell-mac-arm64` を `~/tools` に展開した実行ファイル（`~/tools/chrome-headless-shell-mac-arm64/chrome-headless-shell`）を使った実測手順による。

#### ステップ 3-2: `development.md` の更新と ADR-0026 の「食い違い」削除

- **変更するファイル:** `docs/dev/guides/development.md`、`docs/dev/adr/0026-extension-platform.md`
- **作業内容:**
  - [x] `docs/dev/guides/development.md:116-120` の開発用のビルドの見分け方一覧にアイコンの項目（開発用のビルドは八角形の Amber 系、公開用は角丸のスクエアの UI Blue 系で形で見分けられること）を追加する（AC-19）。
  - [x] `docs/dev/guides/development.md:122` の成果物の検査の説明を、開発用のビルドが公開用のアイコンを開発用のアイコンで上書きする構成とアイコンの検査を含む記述に更新する（AC-20）。
  - [x] `docs/dev/guides/development.md` に、元の SVG・公開用/開発用 PNG・`SHA256SUMS` の置き場所、`chrome-headless-shell` の取得方法と実行ファイルの場所（macOS の実測と、ほかの OS では展開したディレクトリの実行ファイルを使う旨）、元の SVG を直したときだけ `make icons CHROME=<path>` で作り直し `make ext-check` で確かめてコミットする手順、および Chrome の版や OS 差でバイトが変わる注意を追加する（AC-20、設計書 3.3 節・8 章）。記載したこれらのパス・コマンド例・取得手順は、`build-variant.ts`・`Makefile` およびステップ 1-1・2-5・3-1 で利用者が確認・提供した実測手順と照合し、利用者の明示承認なしに外部 Web 検索を行わない。
  - [x] `docs/dev/adr/0026-extension-platform.md` から「食い違い」の項目を削除し、コミットメッセージに `Editorial correction:` 行を記録する。
  - [x] AC-23 と AC-18（PR-4 分）の差分記録を §7 に記入する。
- **完了条件:** `make doc-guard`・`make ext-check`・`make test && make lint`・`make deadcode` がすべて通り、AC-23 の差分が AC-19・AC-20 の範囲に限られていること。

### PR-4 作成ポイント: developer guide update and ADR-0026 cleanup

**対象ステップ**: 3-1 / 3-2

**推奨タイトル**: `docs(0147): 開発の手順にアイコンの記述を加え ADR-0026 の食い違いを除く`

**レビュー観点**: Brave での実機見え方確認の結果（Chrome は 1.4 節の判断で省略） / `development.md` の差分が AC-19・AC-20 の範囲に限られること（AC-23） / `chrome-headless-shell` 取得手順・パス・`make icons` コマンド例と `build-variant.ts`・`Makefile`・実測手順の一致 / ADR-0026 の「食い違い」削除と編集上の訂正記録

**実装モデル要件**: low

**判定理由**: いずれのトリガにも該当しない（実機確認結果の記録・既存ガイドの追記・ADR の食い違い削除と差分記録であり、高リスクな設計判断や複雑なロジックを含まない）。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1311
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン

### 3.1. マイルストーン

1. **M1（開発ツール完了 — フェーズ 1）:** `chrome-headless-shell` の事前確認を終え、`cmd/iconpng`・`internal/iconpng`・`make icons`・レシピテスト・関連登録と一覧文書がグリーンゲートを通る状態。
2. **M2（アイコン部品と元の SVG 完了 — フェーズ 2 前半）:** `helpers/contrast.ts`・`build-variant.ts` 拡張・元の SVG 2 つ・`.gitattributes`・`png.ts` とそれらのテストが `make ext-check` を通る状態。
3. **M3（アイコン生成とビルド・成果物の検査の組み込み完了 — フェーズ 2 後半）:** `make icons` で作った PNG 8 枚と `SHA256SUMS`、`manifest.json`・`build.ts`・`check-dist.ts` と全テストが `make ext-check` を通る状態。
4. **M4（実機確認と文書更新完了 — フェーズ 3）:** Brave での見え方確認（Chrome は 1.4 節の判断で省略）が終わり、`development.md` と `ADR-0026` が更新された状態。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | `chrome-headless-shell` 事前確認、`internal/iconpng`・`cmd/iconpng`、`make icons` とテスト、関連ガード・一覧更新 | standard+high-review | hold |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 | `helpers/contrast.ts` 移行、`build-variant.ts` 拡張とテスト、元の SVG 2 ファイル・`.gitattributes`・`iconSvg.test.ts`、`png.ts` とテスト | standard+high-review | auto |
| PR-3 | 2-5 / 2-6 | `make icons` で生成した PNG 8 枚・`SHA256SUMS`・`iconRecord.test.ts`、`manifest.json`・`build.ts`・`check-dist.ts`・既存テスト更新、ADR-0026 部分更新 | standard+high-review | hold |
| PR-4 | 3-1 / 3-2 | Brave での見え方確認（Chrome は 1.4 節の判断で省略）、`development.md` 更新、ADR-0026「食い違い」削除 | low | hold |

## 4. テスト戦略

- **ユニットテスト:**
  - Go（`internal/iconpng`・`cmd/iconpng`・`internal/devguard/makefile_test.go`）: 偽 `cmdrunner.Runner`・偽実行関数・偽 `go` を使い、Chrome を起動せずに全エラー種別・境界条件・シグナル後始末・Makefile レシピ契約を検証する（設計書 7.1 節）。
  - 拡張（`png.test.ts`・`iconSvg.test.ts`・`iconRecord.test.ts`・`buildVariant.test.ts`・`manifest.test.ts`・`checkDist.test.ts`・`build.test.ts`）: 正常系に加えて形式違反・寸法不一致・欠損・混入・`.svg` 混入・SVG の不正要素/属性/配置/コントラストを網羅する（設計書 7.1 節）。
- **統合テスト:**
  - `make ext-check`（`ext-typecheck`・`ext-lint`・`ext-fmt-check`・`ext-test`・`ext-build`・`ext-build-dev`）で公開用・開発用の両ビルドと成果物の検査を通す（AC-14）。
  - ステップ 2-5 で手元の `chrome-headless-shell` により `make icons` を実際に実行し、生成物で `make ext-test` と `make ext-check` が通ることを確かめる（AC-24）。CI では Chrome を起動しない。
- **セキュリティテスト:**
  - `internal/iconpng` のテストで、`cmdrunner.Options.Env` に allowlist 外の秘密変数（例: `ANTHROPIC_API_KEY`）が含まれず空環境でも非 nil であること、`--user-data-dir` が一時ディレクトリであること、模擬キーチェーンとバックグラウンド通信抑止スイッチが付くことを確かめる（設計書 7.3 節）。
- **後方互換性・既存テストへの影響:**
  - 既存テスト（`manifest.test.ts`・`checkDist.test.ts`・`build.test.ts`・`style.test.ts`・`devbuild_docs_test.go`・`extension_docs_test.go`・`envaccess_test.go`・`pipeline_test.go`）を壊さず、設計書 3.7 節の変更点だけを更新する。既存のテスト関数は削除しない。
- **テストヘルパー構成（`docs/dev/conventions/test_organization.md`）:**
  - Go 側: 複数パッケージで共有する新規モックはなく、パッケージ内部のテスト補助も各 `_test.go` 内で閉じるため、`testutil/` や `//go:build test` の `test_helpers.go` は新設しない。
  - 拡張側: `style.test.ts` と `iconSvg.test.ts` の 2 ファイルで共有する WCAG コントラスト計算のみ `extension/test/helpers/contrast.ts` に切り出す。
- **壊し確認の義務:** 新規または変更したテストは、実装時に検証対象の実装・条件を意図的に壊してそのテストが失敗することを確かめ、確認内容をコミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

## 5. リスク管理

| リスク | 影響 | 軽減策 |
|---|---|---|
| `chrome-headless-shell` が 1.1 節のスイッチ・allowlist 環境で透過 PNG を描けない、またはアップデータ/キーチェーンに触れる | 開発ツール `iconpng` の設計前提が崩れる | ステップ 1-1 を実装前の手動ゲートとして最初に検証し、問題があればコードを書く前に設計を戻す |
| OS や Chrome の版差により `make icons` の出力 PNG バイトが変わる | 不要な差分や環境依存の失敗が起きる | `make icons` は元の SVG を変えたときだけ実行する運用とし、CI ではハッシュ照合（`iconRecord.test.ts`）のみ行う。`development.md` にも注意を書く |
| `extension/eslint.config.js:273` の `DOMParser` 禁止に抵触する | `make ext-lint` が失敗する | `iconSvg.test.ts` では `DOMParser` を使わず `new JSDOM(svg, { contentType: "image/svg+xml" })` を使う |
| コミット間で `manifest.json`・PNG・`check-dist.ts`・`SHA256SUMS` の整合が崩れる | `make ext-build` / `make ext-test` が途中で失敗する | 設計書 8 章で定めた同じコミットに入れる組に従い、ステップ 2-5 とステップ 2-6 の変更を 1 つのコミットにまとめる |
| `development.md` の変更が既存の文書ガード（`devbuild_docs_test.go`・`jobCodes.test.ts`・`manifest.test.ts`）に抵触する | `make doc-guard` または `make ext-test` が失敗する | 変数表・ジョブ記録表・最小 Chrome 版の記述には触れず、変更後に `make doc-guard` と `make ext-check` を実行する |
| Go の新しい `cmd/iconpng`・`internal/iconpng` が `envaccess_test.go`・`testsplit`・`package_reference.md` のガードに抵触する | `make test`・`make doc-guard` が失敗する | ステップ 1-2 とステップ 1-3 のそれぞれのコミットで、対応するガード・一覧を同時に更新する |

## 6. 実装チェックリスト

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4）
- [x] PR-3 マージ済み（対象ステップ: 2-5 / 2-6）
- [x] PR-4 マージ済み（対象ステップ: 3-1 / 3-2）

## 7. 受け入れ基準の検証

すべての受け入れ基準（AC-01〜AC-25）の検証対応を示す。

| AC | 対象ステップ | 種別 | 検証箇所 | 検証内容 |
|---|---|---|---|---|
| AC-01 | 2-5, 2-6 | `test` | `extension/test/manifest.test.ts`、`extension/test/checkDist.test.ts`、`make ext-check` | `manifest.json` の `icons` がキー `16`・`32`・`48`・`128` のみを持ち、各値が `iconFile(size)` かつ `dist/` 内の同サイズ PNG であることを確認 |
| AC-02 | 2-6 | `test` | `extension/test/manifest.test.ts`、`extension/test/checkDist.test.ts`、`make ext-check` | `action` が `default_popup` と `default_icon`（`16`・`32`・`48`）を持ち、各値が `icons` の同じキーの値と一致することを確認 |
| AC-03 | 2-6 | `diff` | 下の `Diff record (AC-03)`（記録した差分の読み取り） | `extension/static/manifest.json` の差分が `icons` と `action.default_icon` の追加に限られることを確認 |
| AC-04 | 2-3 | `test` | `extension/test/iconSvg.test.ts` | `release.svg` の外形（角丸のスクエアの相似・平行移動）・`viewBox` 収まり・11 要素と描く順・F-001 配色・縁取り以外の色禁止・不透明度低下なしを確認 |
| AC-05 | 2-2, 2-5, 2-6 | `test` | `extension/test/checkDist.test.ts`、`extension/test/build.test.ts`、`extension/test/manifest.test.ts`、`make ext-check` | `dist-dev/manifest.json` のアイコン参照先が `icons/dev/icon-*.png` とバイト一致し、ビルドが開発用のアイコンを上書きすることを確認 |
| AC-06 | 2-5, 2-6 | `test` | `extension/test/checkDist.test.ts`、`make ext-check` | `dist-dev/` のアイコンが公開用のアイコンのどれともバイト一致せず、一致させた場合に違反を報告することを確認 |
| AC-07 | 2-6 | `test` | `extension/test/checkDist.test.ts`、`make ext-check` | `dist/` に開発用のアイコンとバイト一致するファイルがなく、混入させた場合に違反を報告することを確認 |
| AC-08 | 2-2, 2-6 | `test` | `extension/test/buildVariant.test.ts`、`extension/test/checkDist.test.ts` | `devManifest` が `key` 削除と `name` 置換だけを行い、アイコン参照を含む他メンバーを保持し、検査で一致が確かめられることを確認 |
| AC-09 | 2-3 | `test` | `extension/test/iconSvg.test.ts` | `dev.svg` の外形（8 頂点多角形の相似・平行移動）・`viewBox` 収まり・11 要素と描く順・F-002 配色・縁取り以外の色禁止・不透明度低下なしを確認 |
| AC-10 | 2-6 | `test` | `extension/test/checkDist.test.ts` | `icons`・`action.default_icon` の欠損・非オブジェクト・不正キー・不正パス・不一致のそれぞれで項目名付き違反を報告することを確認 |
| AC-11 | 2-6 | `test` | `extension/test/checkDist.test.ts` | 参照先ファイルが成果物にないとき、項目名とパス付きの違反を報告することを確認 |
| AC-12 | 2-4, 2-6 | `test` | `extension/test/png.test.ts`、`extension/test/checkDist.test.ts` | シグネチャ・チャンク長・CRC・IHDR/IEND・IDAT 展開・末尾余剰バイト・走査線長・フィルタ種別の各不正を拒否し、項目名とパス付きで報告することを確認 |
| AC-13 | 2-4, 2-6 | `test` | `extension/test/checkDist.test.ts`、`make ext-check` | 宣言サイズと PNG 寸法が異なるとき、項目・パス・実寸法・期待寸法付きの違反を報告することを確認 |
| AC-14 | 2-6 | `test` | `extension/test/checkDist.test.ts`、`make ext-check` | 正しい公開用・開発用の成果物で検査が違反 0 件であることを確認 |
| AC-15 | 2-3, 2-5 | `test` | `extension/test/iconRecord.test.ts`、`extension/test/iconSvg.test.ts` | リポジトリに公開用・開発用の元の SVG 2 ファイルが存在し、それぞれ AC-04・AC-09 を満たすことを確認 |
| AC-16 | 2-6 | `test` | `extension/test/checkDist.test.ts`、`make ext-check` | 成果物に `.svg` がないこと、および `.svg` を置いた場合に違反を報告することを確認 |
| AC-17 | 2-5 | `test` | `extension/test/iconRecord.test.ts` | `SHA256SUMS` の書式・重複なし・未記録 `.svg`/`.png` なし・欠損なし・全 10 ファイルの SHA-256 一致・`build-variant.ts` 宣言との集合一致を確認 |
| AC-18 | 1-4, 2-4, 2-6, 3-2 | `diff` | 下の `Diff record (AC-18)`（記録した差分の読み取り、PR-1〜PR-4 の各 PR で記録） | `extension/package.json`・`extension/package-lock.json`・`go.mod`・`go.sum` に差分がないことを確認 |
| AC-19 | 3-2 | `manual` | PR レビューでの確認（`docs/dev/guides/development.md`） | 開発用のビルドの見分け方一覧にアイコン項目（八角形の Amber 系と角丸のスクエアの UI Blue 系の形による区別）があることを確認（自然言語の記述のみを定める AC） |
| AC-20 | 3-2 | `manual` | PR レビューでの確認（`docs/dev/guides/development.md`） | アイコン関連ファイルの置き場所、`make icons` による再生成とハッシュの記録の更新手順、成果物の検査の説明の更新内容を確認（自然言語の記述のみを定める AC。パス・コマンド・`chrome-headless-shell` 取得手順は `build-variant.ts`・`Makefile` および利用者の実測手順と照合） |
| AC-21 | 2-3 | `test` | `extension/test/iconSvg.test.ts` | 両 SVG の外形の境界の色（縁取り色）・縁取り太さ下限（`stroke-width >= 8`）が、設計書 3.4 節の Chrome/Brave ライト・ダークツールバー色に対し AC-21 の条件（3:1 以上）を満たすことを確認 |
| AC-22 | 2-3 | `test` | `extension/test/iconSvg.test.ts` | 両 SVG の内部要素間の全 5 組のコントラスト比が WCAG 1.4.11 の 3:1 以上であることを確認 |
| AC-23 | 3-2 | `diff` | 下の `Diff record (AC-23)`（記録した差分の読み取り） | `docs/dev/guides/development.md` の差分が AC-19 の項目追加と AC-20 の置き場所・作り直し手順追加・成果物の検査の説明変更に限られることを確認 |
| AC-24 | 1-2, 1-3, 1-4, 2-5 | `test` | `internal/iconpng/iconpng_test.go`、`cmd/iconpng/main_test.go`、`internal/devguard/makefile_test.go::TestIconsRecipe`、`internal/devguard/makefile_test.go::TestIconsRecipeForwardsSignal`、およびステップ 2-5 での `make icons` の手元での実行と `make ext-test` | 正常時の 8 PNG・`SHA256SUMS` 生成と AC-13/AC-17 通過、異常時（Chrome 起動不可・失敗・不正出力）の非ゼロ終了と置き場所を変更しないこと、`ErrRender` と `ErrChrome` の区別・SVG/サイズ明示を確認 |
| AC-25 | 1-2, 1-3, 1-4 | `test`・`manual` | `internal/pipeline/pipeline_test.go::TestPackageReferenceListsPackages`（`test`）、PR レビュー（`manual`: `CLAUDE.md`・`docs/dev/conventions/dev_tools.md`） | `package_reference.md` の `cmd/iconpng`・`internal/iconpng` 行、`CLAUDE.md` の `make icons` 記載、`dev_tools.md` の都度ビルド型ツール一覧記載を確認 |

#### 記録した差分の読み取り（枠）

`requirements_process.md` §4「`diff` verification」に従い、各対象 PR の実装後に `/runplan` が固定コマンドの出力とコミット ID を記入する。

PR-1:

Diff record (AC-18):

- Compared paths: `extension/package.json`, `extension/package-lock.json`, `go.mod`, `go.sum`
- Merge-base: `892c07672bed947274e7377ac360e99ebe1f3131`
- Compared commit: `7d5599b28234182c61d2cb862a05b5aa4dfee7d5`

Path diff:

````text
````

PR-2:

Diff record (AC-18):

- Compared paths: `extension/package.json`, `extension/package-lock.json`, `go.mod`, `go.sum`
- Merge-base: `720142acc54ce4605130164a00a7444febe3140a`
- Compared commit: `31c3be7eb34eab0d5a5e1a43f9e07b9904dc4422`

Path diff:

````text
````

PR-3:

Diff record (AC-03):

- Compared paths: `extension/static/manifest.json`
- Merge-base: `9b245308a59826cc198018207ea4b8cde0667f0d`
- Compared commit: `9760e9c590f9127f3ae7fc24b1664c99ac2059ee`

Path diff:

````text
diff --git a/extension/static/manifest.json b/extension/static/manifest.json
index 0badedb341e4dc6ebafd6f6c4d466a2f10b442fb..3005869dc94974cd21f1c6529504317d983daf93 100644
--- a/extension/static/manifest.json
+++ b/extension/static/manifest.json
@@ -10,8 +10,19 @@
     "service_worker": "background.js",
     "type": "module"
   },
+  "icons": {
+    "16": "icons/icon-16.png",
+    "32": "icons/icon-32.png",
+    "48": "icons/icon-48.png",
+    "128": "icons/icon-128.png"
+  },
   "action": {
-    "default_popup": "popup.html"
+    "default_popup": "popup.html",
+    "default_icon": {
+      "16": "icons/icon-16.png",
+      "32": "icons/icon-32.png",
+      "48": "icons/icon-48.png"
+    }
   },
   "permissions": ["activeTab", "scripting", "storage"],
   "options_ui": {
````

Diff record (AC-18):

- Compared paths: `extension/package.json`, `extension/package-lock.json`, `go.mod`, `go.sum`
- Merge-base: `9b245308a59826cc198018207ea4b8cde0667f0d`
- Compared commit: `9760e9c590f9127f3ae7fc24b1664c99ac2059ee`

Path diff:

````text
````

PR-4:

Diff record (AC-23):

- Compared paths: `docs/dev/guides/development.md`
- Merge-base: `e157ebc6156501405cc6137a94c7e90323087f2d`
- Compared commit: `ee93448d16825df365dcb7d64355c3cb010c7300`

Path diff:

````text
diff --git a/docs/dev/guides/development.md b/docs/dev/guides/development.md
index b86c030391a36acaacf7ac3ea04dec4a570ef13e..ec1c8910eaa9b847cb13c26f113012c0d927836c 100644
--- a/docs/dev/guides/development.md
+++ b/docs/dev/guides/development.md
@@ -118,8 +118,9 @@ make ext-build-dev FAKE_ARTICLE=long FAKE_FAILURE=timeout FAKE_FAIL_AT=shorten
 -   manifest が `key` を持たないので、拡張の ID が公開用のビルドと違う。`chrome.storage.local` も別になり、開発用のビルドで保存した値が公開用のビルドの値を上書きしない。
 -   拡張機能のページでの名前が `ヨムドウガ（開発用のビルド）`（英語の画面では `YomuDoga (development build)`）である。
 -   ビルドの種類を宣言するモジュール（`buildKind.js`）が `dev` を宣言する。
+-   ツールバーと拡張機能の管理画面のアイコンが、開発用は八角形の Amber 系、公開用は角丸のスクエアの UI Blue 系で、形でも色でも見分けられる。

-どちらのビルドも、最後に成果物を検査する。成果物が `tsc` の出力、`static/` の写し、記事生成モジュール、`wasm_exec.js` だけであること、記事生成モジュールを Node.js で読み込んで呼んだ `buildInfo` の main のパッケージと Go の版と LLM の実装（開発用のビルドでは、ビルドに与えたシナリオ）が期待どおりであることを確かめ、合わなければビルドを失敗させる。
+開発用のビルドは、`static/` をコピーした後に、`icons/icon-<サイズ>.png` を `extension/icons/dev/` の開発用のアイコンで上書きする。どちらのビルドも、最後に成果物を検査する。成果物が `tsc` の出力、`static/` のコピー、記事生成モジュール、`wasm_exec.js` だけであること、記事生成モジュールを Node.js で読み込んで呼んだ `buildInfo` の main のパッケージと Go の版と LLM の実装（開発用のビルドでは、ビルドに与えたシナリオ）が期待どおりであること、manifest の `icons` と `action.default_icon` の形・参照先・PNG の形式・寸法が正しいこと、開発用の成果物のアイコンが開発用のアイコンと一致し、公開用の成果物に開発用のアイコンが入っていないこと、成果物に `.svg` がないことを確かめ、合わなければビルドを失敗させる。

 **Go のツールチェーン。** どちらのビルドも、記事生成モジュールを `go.mod` の `go` の行の版の Go で（`GOTOOLCHAIN` を与えて）ビルドし、そのツールチェーンの `wasm_exec.js` を成果物に写す。手元の Go がその版でないときは、初めのビルドが、その版のツールチェーンをダウンロードする（ネットワークを使う）。`GOFLAGS` が設定されているとき（`go env -w` の設定を含む）は、ビルドするものを変えうるので、ビルドは何もせずに失敗する。

@@ -141,6 +142,33 @@ make ext-build-dev FAKE_ARTICLE=long FAKE_FAILURE=timeout FAKE_FAIL_AT=shorten
 make ext-check     # typecheck, lint, format check, tests, then the release and development builds
 ```

+## アイコンの PNG を作り直す
+
+拡張のアイコンは、元の SVG から作った PNG をコミットして使う。ビルドは SVG を PNG に変換しない。
+
+| ファイル | 置き場所 |
+|---|---|
+| 元の SVG | `extension/icons/release.svg`（公開用）・`extension/icons/dev.svg`（開発用） |
+| 公開用のアイコンの PNG | `extension/static/icons/icon-16.png`・`icon-32.png`・`icon-48.png`・`icon-128.png` |
+| 開発用のアイコンの PNG | `extension/icons/dev/icon-16.png`・`icon-32.png`・`icon-48.png`・`icon-128.png` |
+| ハッシュの記録 | `extension/icons/SHA256SUMS` |
+
+PNG とハッシュの記録は、Chrome for Testing の `chrome-headless-shell` で元の SVG を描いて作る。`chrome-headless-shell` は [Chrome for Testing](https://googlechromelabs.github.io/chrome-for-testing/) の配布物で、開発者の手元に一度だけ用意する。
+
+1. 使用する版の `chrome-headless-shell` の、その OS 向けのアーカイブ（macOS の Apple Silicon では `chrome-headless-shell-mac-arm64.zip`）を取得し、任意のディレクトリに展開する。
+2. 展開したディレクトリの実行ファイルを `CHROME` に指定する。macOS の Apple Silicon で `~/tools` に展開したときは、`~/tools/chrome-headless-shell-mac-arm64/chrome-headless-shell` になる。`make icons` に渡すときは、`~` を使わずに絶対パスで書く（zsh は `CHROME=~/…` の `~` を展開せず、ツールは絶対パスでない値を拒否する）。ほかの OS でも、展開したディレクトリの実行ファイルをそのまま指定する。
+
+元の SVG を直したときだけ、リポジトリのルートで次を実行する。`CHROME` の既定の値はない。値は make のコマンド行か環境変数で与える。
+
+```sh
+make icons CHROME=<chrome-headless-shell の実行ファイルの絶対パス>
+make ext-check
+```
+
+`make icons` は、公開用と開発用の PNG を 4 サイズずつ作り、`extension/icons/SHA256SUMS` を書き直す。`make ext-check` は、作り直した PNG とハッシュの記録が合っていること（`extension/test/iconRecord.test.ts`）と、成果物の検査を通す。成功したら、変更した SVG・PNG・`SHA256SUMS` をコミットする。
+
+PNG のバイトは、Chrome の版や OS によって変わる。同じ SVG から作り直しても、別の環境では別のバイトになる。そのため、作り直すのは元の SVG を直したときだけにし、ほかの変更で `make icons` を走らせない。
+
 ## 拡張のログ

 集めたものと結果を見るには、ポップアップが開いた時点から、ポップアップのコンソールを開く。ツールバーのアイコンを右クリックし、
````

Diff record (AC-18):

- Compared paths: `extension/package.json`, `extension/package-lock.json`, `go.mod`, `go.sum`
- Merge-base: `e157ebc6156501405cc6137a94c7e90323087f2d`
- Compared commit: `ce719964ee0b7aefd86478acfb6c5b81998cce5d`

Path diff:

````text
````

## 8. 成功基準

- **機能完全性:** AC-01〜AC-25 がすべて §7 の検証方法で満たされていること。
- **品質ゲート:** すべての実装 PR で `make test && make lint`、`make deadcode`、`make doc-guard`、および拡張または `development.md` を変更する PR で `make ext-check` が通ること。
- **セキュリティ確認:** `internal/iconpng` の環境変数 allowlist（非 nil・秘密変数遮断）、一時プロファイル、模擬キーチェーン、バックグラウンド通信抑止、CSP 付き HTML、出力サイズ上限と検証がテストで確かめられていること。
- **文書完全性:** `CLAUDE.md`・`dev_tools.md`・`package_reference.md`・`development.md`・`ADR-0026` が更新され、既存の文書ガードがすべて通ること。

## 9. 次のステップ

1. 本実装計画書の PR を作成し、人間のレビューを受ける。
2. レビュー後、`/runpr <PR>` で本計画書を `approved` にしてマージする。
3. マージ後、ステップ 1-1（`chrome-headless-shell` の動作の事前確認）を手元で行った上で `/runplan 0147` により実装を進める。

## 変更履歴

- 2026-12-02 承認（isseis、#1276）
- 2026-12-02 セッション中の再承認：`cmd/iconpng` がシグナルを保持する（通常の `signalrun.Run` をやめる）（isseis、#1283）
- 2026-12-03 セッション中の再承認：実機確認を Brave だけで行い、`chrome-headless-shell` の取得手順は macOS の実測だけを書く（isseis、#1311）
