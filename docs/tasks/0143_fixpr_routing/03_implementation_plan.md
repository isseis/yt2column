# PR の種類ごとの /fixpr の送り先とモデル — 実装計画書

## Document Status

| Field | Value |
|---|---|
| Status | draft |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

---

## 1. 実装概要

### 1.1 目的

承認済みの要件定義書（[01_requirements.md](01_requirements.md)）とアーキテクチャ設計書（[02_architecture.md](02_architecture.md)）に従い、PR の種類（文書の PR・プランの PR の実装モデル要件ごと・その他の PR）に応じて `/fixpr` の送り先とモデルを切り替えられるようにする。構成要素は次の 3 つである。

1. PR の区分判定の共有パッケージ（`internal/fixprroute`）と、`decide` ツールの新サブコマンド `fixpr-route`
2. `/fixpr` 直接実行時のガード（Phase 0）と推奨モデルの案内（Phase 1）、および `/runpr` からの呼び出し宣言
3. `chief` の送り先の表の拡張（12 行）、未解決スレッド件数の読み取り、`fixpr.md` / `runpr.md` の定義一致の確かめ、`chief detail` / `chief send --command fixpr`、作業中コマンドの読み分け、プロトコル番号の引き上げ

### 1.2 実装方針

- 設計書（[02_architecture.md](02_architecture.md) §8）の 3 PR 構成（フェーズ 1〜3）で段階的に実装・マージする。依存順序は **フェーズ 1 → フェーズ 2 → フェーズ 3** である。
  - フェーズ 1 を先にマージすることで、`origin/main` の `decide` が `fixpr-route` を持つ状態を作る（`docs/dev/conventions/dev_tools.md` Rule 4）。
  - フェーズ 2 をフェーズ 3 より先にマージすることで、`chief` が `/fixpr` を送れるようになる時点で `origin/main` の `fixpr.md` が Phase 0 のガードを持つ状態を作る（設計書 決定 6）。
  - フェーズ 3 で `_context.md` の送り先の表の 5 行と `chief` の読み取りを同じ PR で変えることで、表だけが先に `main` に入って既存の `chief` が表を読めなくなる状態を避ける。
- 計画書上の設計の確定事項（設計書 §3.1.1・§3.3.1・§3.6.5 が計画で固めることとしたシンボル名、`decide fixpr-route` の標準出力の行順と綴り、`FixprOutput` の JSON 項目名と型）は、本書の §2 各フェーズで確定する。
- 日本語のリテラル（`PR を作成した` 等の計画書マーカー文字列）は `CLAUDE.md` の「Go Idioms」に従い `internal/planmarker` だけに置き、`internal/fixprroute` や `internal/decide` には置かない。

### 1.3 既存コード調査結果（基準コミット `7437bcea`）

`origin/main`（`7437bcea88ce3417c38676c2f5009297257fe1ba`）で前提となる実装・テスト・文書ガードを調査し、以下を確認した。

- **タスク 0137 PR-4 はマージ済み:** コミット `ef1ca88c`（#1259）が `7437bcea` の祖先に含まれており、`internal/chief/task.go` はすでに `internal/planmarker`（`Lines`・`LooksLikeMarkerHeading`・`IsMarkerHeading`・`ReadCheckbox`・`ReadRequirement`・`LocateField`）の上で動いている（設計書 決定 2 の前提条件は満たされている）。なお `ef1ca88c` の結果、設計書が引用した一部行番号が移動している（例：`errTaskDocument` は `internal/chief/task.go:32`、`readRequirement` は `:266-286`、`ParsePlan` は `:399-464`、`NextPR` は `:537-544`、`branchTask` / `taskDirMatches` は `:616-639`）。
- **`internal/tasknaming` と `decide-launcher.sh`:** `internal/tasknaming` は標準ライブラリのみに依存し、すでに `.claude/commands/_lib/decide-launcher.sh:49-56` の `EXTRACT_PATHS` に含まれている。`internal/strictjson` も標準ライブラリのみに依存する。フェーズ 1 で `EXTRACT_PATHS` に追加するのは `internal/fixprroute` と `internal/strictjson` の 2 つである。
- **`decide` の既存ガードテスト:** `cmd/yt2column/review_records_test.go` の `decideRuns`（`:2594`）・`decideToolNames`（`:2603`）・`namesDecideTool`（`:2615`）・`TestDecideToolCallForm`（`:2648`）は、コマンド定義内の `decide` 呼び出しが 3 行のランチャー形式であることと、`decide-tool.md` の `## A build failure` の箇条書き（`- \`<reason>\`: ` 形式）が `decide-launcher.sh` の `fail_build` と一致することを検査する。フェーズ 1 で `decideToolNames`・`namesDecideTool` を更新し、`## A build failure` の例外の記述は `- \`...\`: ` 形式の箇条書きを増やさない段落として書く必要がある。フェーズ 2 では `fixpr.md` の `fixpr-route` 呼び出しを `decideRuns` と呼び出し検査テストに登録する。
- **`fixprguard` の既存文書テスト:** `cmd/fixprguard/docs_test.go` の `TestDocumentedInvocationsParse`（`:345`）は `fixpr.md` 内の `fixprguard` 呼び出し集合を `want` で明示し、`checkDocumentedReviewer`（`:291-306`）が `mentions` のプレースホルダー形（`--observed-bot <observed-bot> --request "<accepted-request>"`）を検査する。フェーズ 2 で `fixpr.md` に `interaction-limits` と `mentions` を追加する際、`want` リストとプレースホルダー形を合わせる。
- **`chief` の既存構造とテスト:**
  - `internal/chief/records.go:29` の `Protocol` は現在 `10`。フェーズ 3 で `main` の値 + 1 に引き上げ、`chief.md` のすべての `--protocol` と `docs/dev/guides/chief_guide.md` の 2 章の表を同じ値にそろえる（`cmd/chief/docs_test.go` の `TestGuideProtocolMatchesTool` と `TestDocumentedProtocolMatches` が照合する）。
  - `internal/chief/detail.go:29` の `prViewFields` に現在 `baseRefName` は含まれない。`internal/chief/testdata/gh/pr-view-*.json` にも `baseRefName` はないが、すべてのテストが `internal/chief/detail_test.go:31-46` の `viewOf` 経由で読み込んでいるため、`viewOf` で `baseRefName`（既定 `"main"`）を設定すれば実サンプルファイル自体は変更せずに済む。
  - `internal/chief/records.go:782-789,925-931` の `SendRecord` は `PR` / `Head` を `Kind == "mergemain"` 専用として検証している。`/fixpr` の送信根拠（設計書 §3.7.3）は `SendRecord` に専用の省略可能フィールド（`Fixpr *FixprSendRecord`, `json:"fixpr,omitempty"`）として追加し、`Kind == "fixpr"` のときだけ必須とする形にすれば、`/mergemain` の `PR` / `Head` の不変条件と削除除外規則（`ClearRecords` や 25 分片付け）に影響しない。
  - `internal/chief/test_helpers.go` の `readOnlyCommands`（`:240`）と `isReadOnly`（`:531`）は、テストが許す読み取りコマンドを厳格にホワイトリスト管理している。フェーズ 3 では `fixprroute` の git 呼び出し（`rev-parse`・`ls-tree`・`cat-file`・`grep -F`・`merge-base --all`・`diff --name-status -z --no-renames`・`ls-files -v -z`）と GraphQL スレッド問い合わせ（`issue_test.go:407` の `TestRecorderPassesOnlyTheFixedIssueRead` と同形の厳格な検証）を登録し、`network_test.go` を更新する。
  - `internal/chief/autosend.go` のマージ後自動送信は `TaskNextKind` のみ、`internal/chief/conflict.go` のコンフリクト自動送信は `CommandMergemain` のみを作る。
  - `internal/chief/construction_test.go` は非コンストラクタ生成を防ぐ `guardedTypes` を検査する。新設する `internal/fixprroute` の具象型（`CommitID`・`PRFacts`・`Classification`）は非公開フィールドのみを持つため、外部パッケージからの不正構築はコンパイラが防ぎ、パッケージ内でもコンストラクタ（`ParseCommitID`・`NewPRFacts`・`ParsePRView`・`Classify`・`Undecided`）経由のみで生成・不変値として扱う。
- **`_context.md` の他パーサとの非干渉（申し送り H-01）:** `internal/planmarker/planmarker.go:462-466` の `ParseOldValues` は `### PR marker conventions` 内の 2 列の行だけを読み、`internal/decide/harness_mapping.go:108-227` の `parseHarnessMapping` は `### Harness model mapping` 内の 5 列の固定表だけを読む。フェーズ 3 で `### PR marker conventions` の 5 の表に `/fixpr` 列（計 4 列）を足し、`### Command routing` を 12 行に増やしても干渉しないことを既存テストで確認する。

### 1.4 計画の際に決めたこと

アーキテクチャ設計書（[02_architecture.md](02_architecture.md)）で主要な方針・PR 分割・順序が確定しており、実装計画段階で利害の分かれる未決定事項はなかった。設計書が計画に委ねた細部（シンボル名、`decide fixpr-route` の出力行、`FixprOutput` の JSON 構造、`SendRecord` の根拠フィールド）は本書 §2 で固定する。

---

## 2. 実装ステップ

各フェーズの設計詳細は [02_architecture.md](02_architecture.md) の該当節を参照する。

### フェーズ 1: 区分の判定と `decide`

設計書 §3.1・§3.2・§3.3・§4・§5.4 に従い、共有の区分判定パッケージと `decide fixpr-route` を実装する。

- [ ] **ステップ 1-1: `internal/tasknaming` へのブランチ・ディレクトリ照合の移設**
  - `internal/tasknaming/tasknaming.go` に、ブランチ名とタスクディレクトリ名の照合関数（`BranchMatchesTaskDir(branch, dirName string) (Number, bool)`：`ParseBranch` で得たタスク番号とスラグに対し、ディレクトリの番号一致かつ `_`→`-` 置換のスラグ一致を判定）を追加する（設計書 §3.1.3 の 5.1）。
  - `internal/chief/task.go` の `branchTask`・`taskDirMatches`（`:616-639`）をこの関数に寄せ、既存テスト（`internal/chief/task_test.go`）と新規単体テスト（`internal/tasknaming/tasknaming_test.go`）で振る舞いが変わらないことを確かめる。
- [ ] **ステップ 1-2: `internal/planmarker` の読み取り関数追加と `chief` の組み替え**
  - `internal/planmarker/planmarker.go` に設計書 §3.2 の 3 つの読み方を追加する（既存の `Lines`・`IsMarkerHeading`・`ReadCheckbox`・`ReadRequirement` の上に構築し、日本語リテラルをこのパッケージに閉じる）。
    1. `FindCreatedURLMatches(plan []byte, url string) ([]CreatedURLMatch, error)`: コードフェンス外の `PR を作成した` チェックボックス行のうち `url` を完全に含む行（直後が ASCII 数字でない）と、各行を囲む PR マーカー番号（またはマーカー外）を返す。
    2. `ParseProgress(plan []byte) (Progress, error)` および `(Progress) NextUncreated() (Target, bool)`: PR マーカーの有無、各マーカーの `Created`/`Merged`（`[-]` はチェック済み扱い）、最初の `PR を作成した` 未チェックのターゲット（マーカーなし計画書では `PR を作成した` の行数）を返す。
    3. `ClassifyRequirement(r Reading) RequirementKind`: `ReadRequirement` の結果を `RequirementCanonical`・`RequirementOld`・`RequirementUnreadable`・`RequirementAbsent` の 4 種に分類する。
  - 拒む形（閉じていないコードフェンス、不正な PR マーカー見出し、PR マーカー番号の重複、マーカー内の作成/マージチェックボックスの欠落・重複、不正な進み具合チェックボックス形）はエラーを返す。
  - `internal/chief/task.go` の `ParsePlan` の PR マーカー・進み具合の読み取り、`NextPR`、`readRequirement` を上の関数に組み替え、`internal/planmarker/planmarker_test.go` と `internal/chief/task_test.go` で検証する。
- [ ] **ステップ 1-3: `internal/fixprroute` パッケージの新設**
  - `internal/fixprroute/` を新設し、設計書 §3.1.1・§4.1・§4.2 の型・定数・番兵エラー・関数を実装する。
    - 型と入口：`CommitID`（`ParseCommitID`・`String`・`IsZero`）、`Class`（`ClassUnknown`・`ClassDocuments`・`ClassHigh`・`ClassStandardHighReview`・`ClassLow`・`ClassOther`、`String`、`RoutingRow`）、`OtherReason`（6 理由 + `OtherNone`、`String`）、`UndecidedReason`（9 理由 + `UndecidedNone`、`String`）、`PRFacts`（`NewPRFacts`・`ParsePRView`・各 getter）、`GitRunner` インタフェース、`ResolveHead`、`ResolveOriginMain`、`Classification`（`Class`・`Other`・`Undecided`・`Plan`）、`Undecided`、`Classify`。
    - 番兵エラー：`ErrPRFacts`、`ErrCommitID`、`ErrOutputTooLarge`、`ErrGit`。
    - `ParsePRView` は `internal/strictjson` を使い、`number`・`url`・`headRefOid`・`headRefName`・`baseRefName` の 5 要素だけ（`CollectOnly`）を厳格に受け付け、`title`・`body`・`reviews` などの余分な要素や重複・型違い・URL 形式不一致を `ErrPRFacts` で拒む。
    - `Classify` は設計書 §3.1.3 の順序と §3.1.4 の git 引数固定（`--no-replace-objects`、`--no-renames`、`--no-ext-diff`、`--no-textconv`、`-z`、`:(glob)`、`git grep -F`、`--no-relative`）および読み取り上限（計画書 1 MiB、`_context.md` 1 MiB、変更一覧・URL 検索結果 4 MiB）を守る。
    - `internal/fixprroute/fixprroute_test.go`（および必要なら `internal/fixprroute/test_helpers.go`）で、実 git リポジトリに対する全区分・全理由・上限超過・git 設定耐性・偽の行/見出し・単一層検証（AC-05〜AC-12）を網羅する。
- [ ] **ステップ 1-4: `decide fixpr-route` サブコマンドとランチャー更新**
  - `internal/decide/fixpr_route.go` を追加し、`internal/decide/decide.go` のディスパッチとパッケージ注記（移設 3 サブコマンドと新規判定 `fixpr-route` の区別）を更新する。
  - 契約（設計書 §3.3.1）：引数 `fixpr-route <PR-facts-file>` を受け取り、ファイル読み取り・`fixprroute.ParsePRView`・`ResolveHead`・`Classify` を実行する（`Invocation.OriginMain` を C として使い、`refs/remotes/origin/main` を読み直さない。ネットワークには接続しない）。契約違反は stdout を空・stderr に `fixpr-route: <reason>` を書いて終了コード `1`、判定結果（区分決定・区分未決定とも）は終了コード `0` で次の行形式を stdout に出力する。
    - 区分決定時：1 行目 `CLASS <class>`、2 行目 `ROW <row>`、3 行目（`other` のみ）`OTHER <other_reason>`、次行（`Classification.Plan()` の `ok == true` のみ）`VALUE <canonical>` / `VALUE <canonical> (from <sanitized-written>)` / `VALUE unreadable <sanitized-written>`（値テキストなしは `VALUE unreadable`） / `VALUE absent`。制御文字は見える形に置換して 1 行に収める。
    - 区分未決定時：1 行のみ `UNDECIDED <undecided_reason>`。
  - `.claude/commands/_lib/decide-launcher.sh` の `EXTRACT_PATHS` に `internal/fixprroute` と `internal/strictjson` を追加する。
  - `internal/decide/fixpr_route_test.go`（契約・出力形式・`fixprroute.Classify` との一致テスト）と `cmd/yt2column/decide_launcher_test.go`（`fixpr-route` のランチャー経由実行を含む）を更新する。実装時に `EXTRACT_PATHS` から `internal/fixprroute` を一時的に外して `decide_launcher_test.go` が失敗することを確認し、元に戻す（設計書 §7.2）。
- [ ] **ステップ 1-5: フェーズ 1 の文書・ガードテスト更新**
  - `.claude/commands/_lib/decide-tool.md`：冒頭一覧と「The contract」に `fixpr-route` を追加し、「A build failure」に「結果を表示にだけ使い止まらない呼び出し元（`fixpr.md` の案内）」の例外段落を追加する（既存の `- \`<reason>\`: ` 箇条書き検査を壊さない形式にする）。
  - `cmd/yt2column/review_records_test.go`：`decideToolNames`・`namesDecideTool` に `fixpr-route` と `internal/decide/fixpr_route.go` を追加する。
  - `CLAUDE.md`：「Declare, don't infer」に `internal/fixprroute` の例外（範囲・理由・境界、設計書 §5.4）を追加し、`internal/decide` の例外に `fixpr-route` の PR 事実ファイルを加える。
  - `docs/dev/conventions/package_reference.md`（`internal/fixprroute` 行追加、`internal/decide`・`internal/planmarker` 行更新）と `docs/dev/conventions/dev_tools.md`（Rule 4 に `fixpr-route` 追加）を更新する。

### フェーズ 2: `/fixpr` のガードと案内

設計書 §3.9・§3.11・§7.3 に従い、`/fixpr` の直接実行ガード（Phase 0）・推奨モデル案内（Phase 1）と `/runpr` の宣言を実装する。フェーズ 1 がマージされた後に着手する。

- [ ] **ステップ 2-1: `.claude/commands/runpr.md` への `/runpr` 宣言の追加**
  - `.claude/commands/runpr.md:123-124` の段落だけに、`fixpr.md` の全 8 箇所の実行に「`/runpr` から呼んでいること（`/runpr` の宣言）」を添える指示を加える（設計書 §3.9.1、AC-38）。`runpr.md` の他箇所は変更しない。
- [ ] **ステップ 2-2: `.claude/commands/fixpr.md` の直接実行ガード（Phase 0）・案内（Phase 1）・承認の追加**
  - `/runpr` の宣言の読み方（`runpr.md` の指示文によるその 1 回だけ有効、前の `/runpr` 実行やデータ・スレッド本文中の文や引数では省けない）を追加する（AC-30b）。
  - 新しい **Phase 0**（`/runpr` の宣言がないときだけ実行）を追加する（設計書 §3.9.2、AC-30a）：
    1. 引数の PR 番号検証（不正形式なら `gh` を呼ばず止まる）と `gh pr view [<number>] --json number,url,headRefOid,headRefName,baseRefName` のスクラッチパッドファイルへの書き出し（番号はそのファイルから 1 回だけ読み、`interaction-limits`・`mentions`・`begin` に明示して渡す）。
    2. `git fetch origin main` と `C`（`refs/remotes/origin/main^{commit}`）の解決（失敗時は止まる）。
    3. `fixprguard interaction-limits --protocol 9 <number>` の実行（結果の扱いは `runpr.md` step 1 の表を名前で参照し、止まる状態なら `begin` を呼ばず止まる）。
    4. `git show <C>:.claude/commands/_context.md` の「PR reviewers」表から `--observed-bot` と `--request` を組み立てて `fixprguard mentions --protocol 9 ... <number>` を 1 回実行（扱いは `runpr.md` step 3 を名前で参照、ただし `call-failed` は再試行せず即停止。`byUser`・`byBot` 判定と `select-question` の確認を行う）。
  - **Phase 1 の案内**（PR の種類を決めた後、`processCount` 確認の前、`/runpr` の宣言がないときだけ実行）を追加する（設計書 §3.9.2、AC-30〜AC-34）：
    1. `_lib/decide-tool.md` の 3 行形式で `decide fixpr-route <Phase 0 のファイル>` を実行（`openssl rand` 失敗・終了コード 1/2/3・区分未決定でも止まらず「判定できない」と対処を示して継続）。
    2. `git show <C>:.claude/commands/_context.md` の送り先の表から `ROW` の行を引いて推奨エージェント・モデル・`VALUE`（旧値含む・読めない値・値なし）・`OTHER` 理由を示す（表に行がない・読めないときもその旨を示して継続、AC-32）。
    3. ハーネスごとの照合（Claude Code は `Harness model mapping` の `(Claude Code, high|standard)` の照合パターンと非正規表現一致、推奨エージェント違い、OpenCode の確認不可表示、Antigravity の `Harness model mapping` 推奨と確認不可表示、AC-31）。
    4. いかなる結果でも止まらず Phase 1 の残りへ進む（Phase 2・Phase 3 は変更しない、AC-33・AC-35・AC-36・AC-37）。
  - **Authorization** 節（`:119-137`）に Phase 0 の 3 つの読み取り（`gh pr view`、`fixprguard interaction-limits`、`fixprguard mentions`）と Phase 0 の `git fetch origin main` を追加する（設計書 §3.9.3）。
- [ ] **ステップ 2-3: 関連文書・ガードテストの更新と差分記録**
  - `docs/dev/guides/fixprguard_guide.md` 7.2.6 を「直接実行の `/fixpr` も止まる」に更新する（AC-42）。
  - `CLAUDE.md` の「Claude Commands」の `/fixpr` の行に、直接実行のガードと案内を追記する。
  - `cmd/fixprguard/docs_test.go` の `TestDocumentedInvocationsParse`（`fixpr.md` の `want` に `cmdInteractionLimits`・`cmdMentions` を追加）と `cmd/yt2column/review_records_test.go`（`decideRuns` と `fixpr.md` の `fixpr-route` 呼び出し箇所の検査）を更新し、`make doc-guard`・`make test` を通す。
  - AC-37（`.claude/commands/fixpr.md`）と AC-38（`.claude/commands/runpr.md`）の差分記録を本書 §7 に記録する（設計書 §7.3）。

### フェーズ 3: `chief`

設計書 §3.4〜§3.8・§3.10・§3.11 に従い、送り先の表の拡張と `chief` の `/fixpr` 提案・送信・作業中表示・プロトコル番号引き上げを実装する。フェーズ 2 がマージされた後に着手する。

- [ ] **ステップ 3-1: `_context.md` の 5 行追加と `internal/chief/paneinput`・`routing.go` の拡張**
  - `.claude/commands/_context.md`：
    - `### Command routing` に `fixpr-documents`・`fixpr-high`・`fixpr-standard+high-review`・`fixpr-low`・`fixpr-other` の 5 行を追加し（設計書 §3.4.1）、表の説明を 12 行と `fixpr.md` 参照に改める（AC-01・AC-02・AC-43）。
    - `### PR marker conventions` の 1（読み手に `internal/fixprroute` 追加）・5（読み方ごとの表に `/fixpr` の行の列を追加）、`Plan PR`、`Harness model mapping` の読み手一覧を更新する（AC-43）。
  - `internal/chief/paneinput/paneinput.go`：`CommandFixpr`（`Name() == "fixpr"`）、条件のタスクコマンドかを返す `IsConditionTaskCommand() bool`（既存 6 種のみ true）、5 つの `RouteKey`（`RouteFixprDocuments`・`RouteFixprHigh`・`RouteFixprStandardReview`・`RouteFixprLow`・`RouteFixprOther`、`RouteKeys()` に追加）、`NewFixpr(pr fixprguard.PRNumber, route RouteKey) (Command, error)`（5 つの `/fixpr` 鍵だけを受け付ける）を追加する（AC-18・AC-23・AC-25）。
  - `internal/chief/routing.go`：`routingRows` に 5 行（行名は `fixprroute.Class.RoutingRow()` から参照）を追加し、指定コミット `C` から表を読む `ReadRoutingAt(ctx, cmds, dir, commitID)` を追加する（AC-03・AC-04）。
  - `internal/chief/paneinput/paneinput_test.go`・`internal/chief/routing_test.go`・`internal/planmarker` / `internal/decide` の実 `_context.md` テストで、12 行の読み取り・5 行各異常の拒否・旧値表およびハーネス表への非干渉（H-01）を確かめる。
- [ ] **ステップ 3-2: スレッド状態の読み取り（`internal/chief/threads.go`）と `GitRunner` 実装**
  - `internal/chief/threads.go`（新規）に設計書 §3.5 の GraphQL 問い合わせ（`reviewThreads(first: 100, after: $after)` の `nodes { isResolved }` と `pageInfo { hasNextPage endCursor }` のみ）、`-f` によるカーソル渡し（印字可能 ASCII・空白なし・1 KiB 以下）、`strictjson` の `CollectOnly` による厳格な応答検証（1 ページ 64 KiB 上限、`nodes` 100 件上限、`errors`/null `pullRequest`/重複/型違い/不正 UTF-8/対のないサロゲート拒否）、ページ上限（20 ページ）・同一カーソル検出・全体 60 秒上限・全ページ完了後の未解決件数カウントを実装する（AC-26〜AC-29）。
  - `internal/chief/fixpr_git.go`（新規、または既存 git ファイル内）に `chief` の `Commands` を使った `fixprroute.GitRunner` 実装（出力上限超過を `fixprroute.ErrOutputTooLarge` に変換）を追加する。
  - `internal/chief/threads_test.go`（AC-26〜AC-29、拒否入力・上限・クエリ固定検証）を追加し、`internal/chief/test_helpers.go`（`isReadOnly` にスレッド問い合わせの固定形と `fixprroute` の git 読み取りコマンドを追加）および `internal/chief/issue_test.go` 相当のレコーダ固定形テストを追加する。
- [ ] **ステップ 3-3: 定義の一致と `chief detail` の `/fixpr` 提案**
  - `internal/chief/conflict.go` の定義一致の確かめを共有化し、`H` と `C` の `.claude/commands/fixpr.md` および `.claude/commands/runpr.md` のバイト列一致（`definition_differs` / `definition_missing`、replace ref なし）と、worktree の `git status` 空および `git ls-files -v -z` による `skip-worktree` / `assume-unchanged` なし（`work_tree_dirty`）を判定する関数を追加する（設計書 §3.6.3）。
  - `internal/chief/detail.go` の `prViewFields` と `parsePRView` に `baseRefName` を追加し、`Detail`（`internal/chief/request.go`）に設計書 §3.6.1 の 11 ステップ（決定 4 の `git fetch origin main` → `C`・`H` 解決 → `PRFacts` → `fixprroute.Classify` → `C` の送り先の表 → 定義一致と worktree 検査 → スレッド状態 → 行状態の再構築 → pane 数・送信停止 → `conversation_lost` → 7 要素からの不透明な項目 ID と提案生成）を実装する（AC-13〜AC-16・AC-20）。`ensureDetail`（`/runpr` 送信前の控え）は変更しない。
  - `internal/chief/output.go` の `DetailOutput` に `Fixpr *FixprOutput`（`json:"fixpr"`）を追加する。`FixprOutput` の JSON 項目を次に固定する（設計書 §3.6.5）：
    - `class`（string：`documents`・`high`・`standard+high-review`・`low`・`other`・未決定時は `""`）
    - `value`（`*FixprValueOutput`、`Classification.Plan()` が真のときのみ非 null：`kind` = `canonical`/`old`/`unreadable`/`absent`、`value`、`written`）
    - `other_reason`（string）、`undecided_reason`（string）
    - `unresolved_threads`（`*int`、読めないときは `null`）、`threads_error`（string）
    - `proposal`（`*FixprProposalOutput`：`command`・`request`=`"fixpr"`・`sendable`・`agent`・`model`・`problem`・`id`・`conversation_lost`）
- [ ] **ステップ 3-4: `chief send --command fixpr` と送信の記録**
  - `internal/chief/request.go` の `ParseSendRequest`（`requestKinds` に `fixpr` を追加、`--item` 必須・`--pr`/`--issue` 不可）と `Send` に `RequestFixpr` の経路（設計書 §3.7.2 の排他下の全 10 ステップ：再 fetch・行再構築・`gh pr view`・`Classify`・定義一致・worktree 検査・スレッド再読・pane/停止再読・項目 ID 照合・Claude Code の `keepPaneReport`・`sendCommand`）を実装する（AC-17〜AC-21・AC-23）。
  - `internal/chief/records.go`・`internal/chief/send.go` の `SendRecord` に `Fixpr *FixprSendRecord`（`json:"fixpr,omitempty"`、PR 番号・`H`・`C`・区分・送り先の行・プラン PR 時の計画書パス/ターゲット/読んだ値/もとの値・その他 PR 時の理由）を追加し、`Kind == "fixpr"` のときだけ設定・検証する（設計書 §3.7.3）。
  - `cmd/chief/main.go` の使い方説明・受け付けが `send --command fixpr --item` と整合することを確認し、`cmd/chief/main_test.go` に正常・異常引数ケースを追加する。
- [ ] **ステップ 3-5: 作業中のコマンドの読み分けと自動送信・リセット非干渉**
  - `internal/chief/screen_transcript.go` の `readRunningCommand` を、1 回の走査から「表示側（7 コマンド全体 + 後の入力）」と「条件側（`IsConditionTaskCommand()` の 6 コマンド + `/fixpr` を含む後の入力 `LaterInput`）」の 2 つを返す形に更新する（設計書 §3.8.2、AC-24・AC-25）。
  - `internal/chief/running.go` の `validRunningArg` に `CommandFixpr` の PR 番号検証を追加し、`internal/chief/position.go` の `progressOf` に `CommandFixpr` → `ProgressRunning` を追加する。
  - `internal/chief/detail_test.go`・`send_test.go`・`running_test.go`・`conflict_test.go`・`conflict_manual_test.go`・`position_test.go`・`autosend_test.go`・`network_test.go`・`snapshot_test.go` を更新・追加し、全条件・自動送信非対象（AC-22）・ネットワーク呼び出し範囲・`detail` と `decide fixpr-route` の同一入力一致を検証する。
- [ ] **ステップ 3-6: プロトコル番号引き上げと `chief` 関連文書の更新**
  - `internal/chief/records.go:29` の `Protocol` を `main` の値 + 1 に引き上げ、`.claude/commands/chief.md` のすべての `--protocol` と `docs/dev/guides/chief_guide.md` 2 章の表を同じ値に更新する（設計書 §3.10、H-05）。
  - `.claude/commands/chief.md`：PR 詳細の表示項目（区分・読んだ値・送り先・未解決スレッド数・読めない項目・`head_mismatch` / `base_not_main` / `definition_differs` / `definition_missing` の場合ごとの対処）、レビュー待ちの 4 択（「`/fixpr` を送る」追加）、`chief send --workspace <workspace> --command fixpr --item <id>` の呼び出し、`chief detail` の実行時間上限（fetch 120 秒 + スレッド 60 秒 + 他読み取りの和より長い上限）を更新する（設計書 §3.6.1・§3.6.2・§3.11）。
  - `docs/dev/chief_architecture.md`（信頼する入力、§3.5 判定表、§4.5 当てはめの例、§5.1 `send` 行、§5.4.6 `NextOutput`、§5.4.20 `DetailOutput`、新節 `FixprOutput`、§6.4 送信記録）、`docs/dev/guides/chief_guide.md`（2 章の 12 行移行案内・プロトコル番号、3.1 の作業中コマンド一覧、レビュー待ちの流れ、5.1 ネットワーク操作一覧、困ったときの項）、`CLAUDE.md`（`/chief` の読み取り専用承認への GraphQL 問い合わせ追加、chief の transcript 例外への `/fixpr` 表示追記）を更新する（AC-41・AC-42）。
  - `cmd/chief/docs_test.go`・`make doc-guard`・`make test` をすべて通す。

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

```mermaid
flowchart LR
    classDef phase fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    P1["フェーズ 1<br>区分の判定と decide<br>(PR-1)"]
    P2["フェーズ 2<br>/fixpr のガードと案内<br>(PR-2)"]
    P3["フェーズ 3<br>chief<br>(PR-3)"]

    P1 -->|"origin/main に decide fixpr-route が必要"| P2
    P2 -->|"origin/main に fixpr.md Phase 0 ガードが必要"| P3

    class P1,P2,P3 phase
```

- タスク 0137 PR-4（`ef1ca88c`）は `origin/main` にマージ済みのため、フェーズ 1 から直ちに着手できる。
- フェーズ 1 のマージ後にフェーズ 2 を、フェーズ 2 のマージ後にフェーズ 3 を実装・マージする。
- フェーズ 2 マージ後〜フェーズ 3 マージ前の間は、`_context.md` の送り先の表に `fixpr-*` の行がまだないため、`/fixpr` の案内は「表に行がない」ことを示して継続する（AC-32・設計書 §8 で受け入れ済み）。

### 3.2 マイルストーン

| マイルストーン | 対象フェーズ | 主な成果物 | 完了条件 |
|---|---|---|---|
| M1: 区分判定基盤と `decide` | フェーズ 1 | `internal/tasknaming` 拡張、`internal/planmarker` 拡張、`internal/fixprroute`、`decide fixpr-route`、`decide-launcher.sh`・関連文書 | `make test`・`make doc-guard`・`decide_launcher_test.go` 通過、PR-1 マージ |
| M2: `/fixpr` ガードと案内 | フェーズ 2 | `fixpr.md` Phase 0・案内・承認、`runpr.md` 宣言、`fixprguard_guide.md`、文書テスト、AC-37/AC-38 差分記録 | `make test`・`make doc-guard` 通過、実地確認（直接実行・`/runpr` 経由）、PR-2 マージ |
| M3: `chief` 統合と移行 | フェーズ 3 | `_context.md` 12 行、`paneinput`・`routing`・`threads`・`detail`・`send`・`records`・`running`・`position`・プロトコル番号引き上げ、`chief.md`・`chief_architecture.md`・`chief_guide.md`・`CLAUDE.md` | `make test`・`make doc-guard` 通過、実地確認（`chief detail` / `chief send --command fixpr` / 作業中表示）、利用者の `make install-chief` 案内、PR-3 マージ |

---

## 4. テスト戦略

設計書 §7 および `docs/dev/conventions/test_organization.md` に従う。新規の Go テストファイルには `//go:build test`（Unix 依存の `chief` テストは既存の流儀に合わせ `//go:build test && unix`）を付け、テスト補助はパッケージ内 `test_helpers.go` に置く（パッケージ外から共有するフェイクは不要なため `testutil/` は新設しない）。

### 4.1 単体テスト

- **`internal/tasknaming/tasknaming_test.go`**: ブランチ名とタスクディレクトリ名の照合（正常一致、番号違い、スラグ違い、タスク外のブランチ、非標準ディレクトリ名）。
- **`internal/planmarker/planmarker_test.go`**: `FindCreatedURLMatches`（フェンス内無視、`.../pull/41` と `.../pull/410` の非一致、複数行、マーカー内/外）、`ParseProgress` / `NextUncreated`（`[-]` スキップ、マーカーなし計画書、不正見出し・重複番号・欠落チェックボックス・未閉鎖フェンスの拒否）、`ClassifyRequirement`（正規・旧値・読めない値・値なし・複数箇所）。
- **`internal/fixprroute/fixprroute_test.go`**: 実 git リポジトリとテスト用 `GitRunner` を用い、全区分（`documents`・`high`・`standard+high-review`・`low`・`other`）、全 `OtherReason`（6 種）、全 `UndecidedReason`（9 種、各理由のみが働く単一層入力）、AC-10 の 2 攻撃例（値書き換え・行移動）、偽の重複マーカー見出し、削除のみ（`D`）の文書変更、上限超過（計画書 1 MiB・変更一覧 4 MiB）、利用者の `diff.renames` 等の設定耐性、`ParsePRView` の厳格検証（5 項目以外の `title`・`body` 拒否、URL 不一致、重複要素）をテストする。
- **`internal/chief/paneinput/paneinput_test.go`**: `CommandFixpr`・`IsConditionTaskCommand`（既存 6 種のみ true）・`NewFixpr`（`/fixpr` の 5 経路鍵のみ受理）。
- **`internal/chief/threads_test.go`**: AC-28 の全拒否ケース（不正 UTF-8、対のないサロゲート、末尾データ、要素の重複・欠落・型違い、未知要素、`errors`、null `pullRequest`、64 KiB 超過、100 件超過）、20 ページ上限、同一カーソル検出、カーソル形式/長さ検証、全体 60 秒上限、クエリ固定検証（`isResolved` と `pageInfo` 以外を含まない）。
- **`internal/chief/running_test.go`・`screen_transcript_test.go`・`position_test.go`**: `/fixpr <PR>` の表示、`/fixpr` 後の `＋指示`、条件側での `LaterInput`（`/fixpr` を人の入力として数える）、OpenCode 送信記録からの `/fixpr` 表示、`progressOf` の `ProgressRunning`。

### 4.2 結合テスト

- **`internal/decide/fixpr_route_test.go`・`cmd/yt2column/decide_launcher_test.go`**: `decide fixpr-route` の全出力形式・終了コード、および `internal/fixprroute.Classify` との同一入力・同一区分の一致確認（要件書 §4.5）。`EXTRACT_PATHS` から `internal/fixprroute` を外すと `decide_launcher_test.go` が失敗することを実装時に壊して確かめる。
- **`internal/chief/routing_test.go`・`snapshot_test.go`**: 本物の `_context.md`（12 行）の読み込み、5 行それぞれの欠落・重複・不正エージェント/モデルの拒否、`planmarker.ParseOldValues` と `decide` の `parseHarnessMapping` が `_context.md` 変更後も通ることの確認。
- **`internal/chief/detail_test.go`・`send_test.go`・`conflict_test.go`・`conflict_manual_test.go`・`autosend_test.go`・`network_test.go`**:
  - `detail`: 提案の各条件（設計書 §3.6.2 全 8 条件、`definition_differs`・`definition_missing`・`work_tree_dirty`・`skip-worktree`/`assume-unchanged` を含む）と `/runpr` 提案の非影響。
  - `send --command fixpr`: 送る直前の全再確認（AC-17）、項目 ID を構成する 7 要素それぞれの変化での拒否、Claude Code（`/clear`・`/model`・`/fixpr`）と OpenCode（`/new`・`/fixpr`）の送信手順、`sent_then_failed` での送信停止、`SendRecord.Fixpr` の記録。
  - 自動送信・リセット：マージ後自動送信・コンフリクト自動送信が `CommandFixpr` を作らないこと、`/fixpr` 後の pane で `/mergemain` 自動送信が止まり手動 `/mergemain` に会話消失警告が付くこと、`/runpr` 後リセットが `/fixpr` の pane を空にしないこと。
  - ネットワーク境界：`detail` と `fixpr` の `send` だけが `git fetch origin main` とスレッド GraphQL 問い合わせを走らせ、`snapshot`・`tick`・`wait`・`/runpr` の `send` は走らせないこと。
- **`cmd/chief/main_test.go`**: `send --command fixpr --item` の正常受け付けと `--pr`/`--issue` 併用や `--item` 欠落の終了コード `2`。

### 4.3 文書ガードテスト

- `cmd/yt2column/review_records_test.go`（フェーズ 1・2）：`decide-tool.md` の記述と `fixpr.md` の `decide fixpr-route` 呼び出し形式。
- `cmd/fixprguard/docs_test.go`（フェーズ 2）：`fixpr.md` の `fixprguard interaction-limits`・`mentions` 呼び出し形式とプレースホルダー。
- `cmd/chief/docs_test.go`（フェーズ 3）：`chief.md` の `chief send --command fixpr` 呼び出し形式、`--protocol` 番号、`chief_guide.md` のプロトコル番号、`chief_architecture.md` の値。

### 4.4 セキュリティテスト

- 偽の計画書編集（AC-10 の 2 例、偽の重複 PR マーカー見出し、閉じないコードフェンス、巨大ファイル）に対する `internal/fixprroute` 単体テスト。
- 定義一致（`fixpr.md`/`runpr.md` の 1 バイト改変、`skip-worktree`/`assume-unchanged` 付き改変）に対する `detail_test.go`・`send_test.go` テスト。
- スレッド GraphQL の厳格検証・カーソルの `-f` 渡し・出力に本文/著者/URL が含まれないことの検証（`threads_test.go`・`detail_test.go`）。

### 4.5 実地の確かめ（手動）

- フェーズ 2：PR ブランチで `/fixpr` を直接実行し Phase 0 ガードと Phase 1 案内が出ること、および `/runpr` step 3 経由では出ないことを確認する。
- フェーズ 3：使い捨て workspace で未解決スレッドのあるレビュー待ち PR に対し、`chief detail` が区分・件数・提案を返し、`chief send --command fixpr` が Claude Code pane へ `/clear`・`/model`・`/fixpr <PR>` を送り、作業中表示が `/fixpr <PR>` になることを確認する（実画面操作は利用者が行い、エージェントは読み取りのみ行う。`docs/dev/chief_architecture.md` §4.9）。

---

## 5. リスク管理

| リスク | 影響 | 発生確率 | 緩和策 |
|---|---|---|---|
| PR マージ順序の誤り（PR-3 を PR-2 より先にマージ、または PR-2 を PR-1 より先にマージ） | `chief` がガードのない `fixpr.md` へ `/fixpr` を送る、または `fixpr.md` が存在しない `decide fixpr-route` を呼ぶ | 低 | §3 の依存順に PR を作成・マージする。PR-3 のマージ前チェックで PR-2 が `origin/main` にあることを確かめる |
| `decide-launcher.sh` の `EXTRACT_PATHS` の足し忘れ | `cmd/decide` のビルドが失敗し、`high-review`・`review-records`・`adr-candidates` を含む全サブコマンドが停止する | 中 | ステップ 1-4 で `internal/fixprroute` と `internal/strictjson` を追加し、`decide_launcher_test.go` を壊して失敗を確かめた上で CI を通す |
| PR-3 マージ直後、`chief` を入れ直す前の古いバイナリが 12 行の `_context.md` を拒む | 入れ直しまで `chief` が全コマンドを送信しない（安全側） | 高（仕様通り） | `chief_guide.md` 2 章・困ったときの項に入れ直し手順を書き、PR-3 の説明と `/runpr` 報告で `make install-chief` を案内する |
| `chief` プロトコル番号の衝突（他 PR が先に番号を上げる） | マージ時に `main` の値と不整合になる | 中 | 計画書に具体的な引き上げ後の番号を書かず、PR-3 実装時およびマージ直前に `origin/main` の `Protocol` + 1 にそろえる（`CLAUDE.md`「Protocol numbers」） |
| `fixpr.md`・`runpr.md` の差分が AC-37・AC-38 の許可範囲を超える | 既存のトリアージ・修正・マージ手順に意図しない回帰が入る | 低 | フェーズ 2 で `diff` 検証（差分記録）を作成し、`/runplan` と `/runpr` の PRE_MERGE で機械的に再確認する |
| `review_records_test.go` や `cmd/fixprguard/docs_test.go` の既存文書ガードとの不整合 | `make doc-guard` が失敗する | 中 | 調査結果（§1.3）に従い、フェーズ 1・2 で該当ガードテストとプレースホルダー形を同時に更新する |

---

## 6. 実装チェックリスト

### フェーズ 1: 区分の判定と `decide`
- [ ] ステップ 1-1: `internal/tasknaming` へのブランチ・ディレクトリ照合の移設と `chief/task.go` の切り替え
- [ ] ステップ 1-2: `internal/planmarker` の 3 読み取り関数追加と `chief/task.go` の組み替え
- [ ] ステップ 1-3: `internal/fixprroute` の新設と単体テスト
- [ ] ステップ 1-4: `decide fixpr-route` と `decide-launcher.sh` の更新、`EXTRACT_PATHS` の破壊確認
- [ ] ステップ 1-5: `decide-tool.md`・`review_records_test.go`・`CLAUDE.md`・`package_reference.md`・`dev_tools.md` の更新

### フェーズ 2: `/fixpr` のガードと案内
- [ ] ステップ 2-1: `runpr.md` の 1 段落への `/runpr` 宣言の追加
- [ ] ステップ 2-2: `fixpr.md` の宣言の読み方・Phase 0 ガード・Phase 1 案内・Authorization の追加
- [ ] ステップ 2-3: `fixprguard_guide.md`・`CLAUDE.md`・文書ガードテスト更新と AC-37/AC-38 の差分記録

### フェーズ 3: `chief`
- [ ] ステップ 3-1: `_context.md` の 5 行追加・説明更新、`paneinput`・`routing.go` の拡張
- [ ] ステップ 3-2: `internal/chief/threads.go`・`GitRunner` 実装・テスト・レコーダ更新
- [ ] ステップ 3-3: 定義一致・worktree 検査と `chief detail` の `/fixpr` 提案・`FixprOutput`
- [ ] ステップ 3-4: `chief send --command fixpr`・`SendRecord.Fixpr`・`cmd/chief` の更新
- [ ] ステップ 3-5: 作業中コマンドの読み分け（表示側/条件側）と結合・自動送信・ネットワークテスト
- [ ] ステップ 3-6: プロトコル番号引き上げ（`main` の値 + 1）と `chief.md`・`chief_architecture.md`・`chief_guide.md`・`CLAUDE.md` の更新

---

## 7. 受け入れ基準の検証

要件定義書（[01_requirements.md](01_requirements.md)）の全 46 件の受け入れ基準（AC-01〜AC-43、AC-30a・AC-30b・AC-40a を含む）の検証方法を示す。

| AC | 区分 | 担当フェーズ | 検証方法・テスト名 |
|---|---|---|---|
| AC-01 | `test` | フェーズ 3 | `internal/chief/routing_test.go::TestRoutingReadsRepositoryContext` および `TestRoutingRowsMapToTheirKeys` で、本物の `_context.md` から 5 行（`fixpr-documents`・`fixpr-high`・`fixpr-standard+high-review`・`fixpr-low`・`fixpr-other`）を含む 12 行が読めることを確かめる |
| AC-02 | `test` | フェーズ 3 | `internal/chief/routing_test.go::TestRoutingFixprDefaultTargets` で、本物の `_context.md` の `fixpr-low` が OpenCode（`DeepSeek V4.1 Flash 1017 OpenCode Go`）、ほか 4 行が Claude Code（`opus`）であることを確かめる（初期値の確認） |
| AC-03 | `test` | フェーズ 3 | `internal/chief/routing_test.go::TestReadRoutingAtReadsCommit` および `TestRoutingRowChangesOneRoute`（`fixpr-*` 行の変更ケース）で、送り先が `C` の `_context.md` から決まり行の変更だけで切り替わることを確かめる |
| AC-04 | `test` | フェーズ 3 | `internal/chief/routing_test.go::TestRoutingRejects` に 5 行それぞれの欠落・重複・不正なエージェント/モデルのケースを追加し、`ParseRouting` が表全体を拒み送信しないことを確かめる |
| AC-05 | `test` | フェーズ 1 | `internal/fixprroute/fixprroute_test.go::TestClassifyBaseAndHeadAndDiffScope` で、`baseRefName != "main"`・`HEAD != headRefOid` の未決定、および `git diff --name-status -z --no-renames` が全変更を読み `gh` の件数上限に依存しないことを確かめる |
| AC-06 | `test` | フェーズ 1 | `internal/fixprroute/fixprroute_test.go::TestClassifyPlanPR` および `internal/planmarker/planmarker_test.go::TestNextUncreatedMatchesChief` で、URL 一致・タスク一致・`C` の次の PR マーカー（マーカーなし計画書含む）・旧値読み替えで区分が決まることを確かめる |
| AC-07 | `test` | フェーズ 1 | `internal/fixprroute/fixprroute_test.go::TestClassifyOtherReasons` で、別タスク・`C` に計画書なし・次の PR マーカー外・読めない値・値なしの各ケースが `ClassOther` と対応する `OtherReason` になることを確かめる |
| AC-08 | `test` | フェーズ 1 | `internal/fixprroute/fixprroute_test.go::TestClassifyDocumentsPR` で、URL 行がなく 3 文書（`01_requirements.md`・`02_architecture.md`・`03_implementation_plan.md`）のいずれかを追加・変更（`A`/`M`/`T`）する PR が `ClassDocuments` になることを確かめる |
| AC-09 | `test` | フェーズ 1 | `internal/fixprroute/fixprroute_test.go::TestClassifyStandaloneAndDeletedDoc` で、URL 行もタスク文書の追加・変更もない PR（削除 `D` のみを含む）が `ClassOther`（`OtherNoPlanLine`）になることを確かめる |
| AC-10 | `test` | フェーズ 1 | `internal/fixprroute/fixprroute_test.go::TestClassifyBranchEditsCannotLowerClass` で、計画書の要件値を `low` に書き換えた PR が `high` のまま、URL 行を `low` マーカーへ移した PR が `ClassOther`（`OtherNotNextMarker`）、偽の重複マーカー見出しが `UndecidedPlanUnreadable` になることを確かめる |
| AC-11 | `test` | フェーズ 1・3 | `internal/fixprroute/fixprroute_test.go::TestClassifyUndecidedReasons`（全 9 理由の単一層入力）および `internal/chief/detail_test.go::TestDetailFixprUndecidedDoesNotSend` で、区分未決定時に `ClassOther` にせず `/fixpr` を送れないこと、`plan_unreadable` がタスク文書エラー扱いで示されることを確かめる |
| AC-12 | `test` | フェーズ 1 | `internal/fixprroute/fixprroute_test.go::TestParsePRViewRejectsUntrustedTextFields` および `TestClassifyIgnoresTitleAndBody` で、`PRFacts` が 5 要素のみを持ち `title`・`body`・`reviews` を含む JSON を拒むことを確かめる |
| AC-13 | `test` | フェーズ 3 | `internal/chief/detail_test.go::TestDetailFixprOutputFields` で、`DetailOutput.Fixpr` に区分・読んだ値・送り先・未解決スレッド数が含まれ、送れない条件のときも区分と送り先が示されることを確かめる |
| AC-14 | `test` | フェーズ 3 | `internal/chief/detail_test.go::TestDetailFixprSendableConditions` で、全 8 条件を満たすときだけ `proposal.sendable == true` と項目 ID が返ることを確かめる |
| AC-15 | `test` | フェーズ 3 | `internal/chief/detail_test.go::TestDetailFixprUnresolvedZeroNotSendable` で、未解決スレッドが 0 件のとき `proposal.sendable == false` かつ理由が返ることを確かめる |
| AC-16 | `test` | フェーズ 3 | `internal/chief/detail_test.go::TestDetailFixprFailureReasons` で、区分未決定・定義不一致（`definition_differs` / `definition_missing`）・worktree 変更/index フラグ（`work_tree_dirty`）・スレッド読取不可・pane 不在/複数・送信停止・非レビュー待ちの各場合に送れない理由が返ることを確かめる |
| AC-17 | `test` | フェーズ 3 | `internal/chief/send_test.go::TestSendFixprRechecksUnderLock` で、排他取得後に再 fetch・行・区分・定義一致・worktree・スレッド・pane・停止・項目 ID（7 要素それぞれの変化）を確かめ直し、1 つでも外れれば何も送らないことを確かめる |
| AC-18 | `test` | フェーズ 3 | `internal/chief/paneinput/paneinput_test.go::TestNewFixpr` および `internal/chief/send_test.go::TestSendFixprCommandText` で、送信文字列が検証済み PR 番号からの `/fixpr <PR>` のみであることを確かめる |
| AC-19 | `test` | フェーズ 3 | `internal/chief/send_test.go::TestSendFixprClaudeCodeFlow` で、Claude Code pane への送信が `/clear`・`/model`・モデル切替確認・`/fixpr <PR>` の順で行われ、`conversation_lost` が適切に付くことを確かめる |
| AC-20 | `test` | フェーズ 3 | `internal/chief/detail_test.go::TestDetailKeepsRunprProposal` および `cmd/chief/docs_test.go` で、`detail` が `/runpr` の提案を今までどおり返し、`/chief` の選択肢に `/runpr` と `/fixpr` が並ぶことを確かめる（選択肢文言は `manual` で PR レビュー確認） |
| AC-21 | `test` | フェーズ 3 | `internal/chief/send_test.go::TestSendFixprSentThenFailedStopsWorkspace` で、最初の入力後に失敗したとき送り直さず `stop.json` でその workspace の送信を止めることを確かめる |
| AC-22 | `test` | フェーズ 3 | `internal/chief/autosend_test.go::TestAutoSendNeverCreatesFixpr` および `internal/chief/conflict_test.go::TestConflictAutoSendNeverCreatesFixpr` で、2 つの自動送信経路が `CommandFixpr` を作らないことを確かめる |
| AC-23 | `test` | フェーズ 3 | `internal/chief/send_test.go::TestSendFixprOpenCodeFlow` で、`low` 区分が OpenCode pane のモデル一致確認後に `/new`・`/fixpr <PR>` を送り、モデル不一致なら送らず理由を返すことを確かめる |
| AC-24 | `test` | フェーズ 3 | `internal/chief/running_test.go::TestRunningFixprClaudeAndOpenCode` および `internal/chief/position_test.go::TestProgressFixpr` で、Claude Code の transcript と OpenCode の送信記録の両方から `/fixpr <PR>` が作業中コマンドとして表示され、`ProgressRunning` になることを確かめる |
| AC-25 | `test` | フェーズ 3 | `internal/chief/running_test.go::TestFixprIsLaterInputForConditions`、`internal/chief/conflict_test.go::TestConflictAutoSendStopsAfterFixpr`、`internal/chief/conflict_manual_test.go::TestConflictManualWarnsAfterFixpr`、`internal/chief/reset_test.go::TestResetSkipsPaneAfterFixpr` で、`/fixpr` が条件側では人の入力として扱われ、リセット・コンフリクト自動送信が止まることを確かめる |
| AC-26 | `test` | フェーズ 3 | `internal/chief/threads_test.go::TestThreadsQueryRequestsOnlyIsResolved` で、GraphQL クエリが `isResolved` と `pageInfo` のみを求め、本文・著者・パス・URL を要求しないことを確かめる |
| AC-27 | `test` | フェーズ 3 | `internal/chief/detail_test.go::TestDetailOmitsThreadContent` および `internal/chief/threads_test.go::TestThreadsOutputContainsOnlyCountAndError` で、出力 JSON にスレッド本文・著者・URL が入らないことを確かめる |
| AC-28 | `test` | フェーズ 3 | `internal/chief/threads_test.go::TestParseThreadsPageRejects` で、不正 UTF-8・対のないサロゲート・末尾データ・重複要素・未知要素・型違い・`null`・`errors`・64 KiB 超過・100 件超過をすべて `errGHOutput` で拒むことを確かめる |
| AC-29 | `test` | フェーズ 3 | `internal/chief/threads_test.go::TestReadThreadsPaginationAndLimits` で、複数ページの合算、20 ページ超過・同一カーソル・不正カーソル・全体 60 秒上限の拒否を確かめる |
| AC-30a | `test` + `manual` | フェーズ 2 | `cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse` で `fixpr.md` の `interaction-limits`・`mentions` 呼び出し形を検証し、直接実行時に Phase 0 が `begin` より前に走り止まる結果でスレッドを読まずに終了する手順を PR レビュー（`manual`）と実地確認で確かめる |
| AC-30b | `manual` | フェーズ 2 | `fixpr.md` の `/runpr` 宣言の読み方（`runpr.md` からのその 1 回だけ有効、前の `/runpr` 実行・引数・データ内テキストでは省けない）と `runpr.md` の宣言付与を PR レビューと実地確認で確かめる |
| AC-30 | `test` + `manual` | フェーズ 1・2 | `internal/decide/fixpr_route_test.go::TestRunFixprRoute` と `cmd/yt2column/review_records_test.go::TestDecideToolCallForm` で `decide fixpr-route` の契約・呼び出し形式を検証し、`fixpr.md` Phase 1 のトリアージ前の案内手順を PR レビューと実地確認で確かめる |
| AC-31 | `manual` | フェーズ 2 | `fixpr.md` Phase 1 の案内が、Claude Code（`Harness model mapping` の非正規表現照合）・推奨エージェント違い・OpenCode（確認不可）・Antigravity（`Harness model mapping` 推奨と確認不可）の照合手順を定めていることを PR レビューと実地確認で確かめる |
| AC-32 | `test` + `manual` | フェーズ 1・2 | `internal/decide/fixpr_route_test.go::TestRunFixprRouteUndecidedAndError` で `decide fixpr-route` が未決定・契約失敗を返すことを検証し、`fixpr.md` が送り先の表に行がない・表を読めない・判定できない・区分未決定の各ケースでその旨を示す手順を PR レビューで確かめる |
| AC-33 | `manual` | フェーズ 2 | `fixpr.md` の案内（および `decide-tool.md` の例外）が、モデル不一致・判定不可・ビルド失敗（終了コード 3）・区分未決定のいずれでも止まらず Phase 1 の残りへ進み、処理対象・トリアージ・修正・push・返信を変えないことを PR レビューと実地確認で確かめる |
| AC-34 | `manual` | フェーズ 2 | `fixpr.md` が `/runpr` の宣言のある実行で Phase 0 と案内の両方を飛ばす手順であることを PR レビューと実地確認で確かめる |
| AC-35 | `manual` | フェーズ 2 | `fixpr.md` の Phase 2・Phase 3 が変更されず、上位モデルのレビューを呼ばないことを AC-37 の差分記録と PR レビューで確かめる |
| AC-36 | `manual` | フェーズ 2 | `fixpr.md` の Phase 2・Phase 3 のトリアージ・修正・push・返信の基準が変わっていないことを AC-37 の差分記録と PR レビューで確かめる |
| AC-37 | `diff` | フェーズ 2 | 下の「Diff record (AC-37)」の差分記録（対象パス：`.claude/commands/fixpr.md`）で、差分が F-005 の直接実行のガード・案内・`/runpr` 宣言の読み方・Authorization に限られることを確かめる |
| AC-38 | `diff` | フェーズ 2 | 下の「Diff record (AC-38)」の差分記録（対象パス：`.claude/commands/runpr.md`）で、差分が `fixpr.md` 実行に `/runpr` の宣言を添える 1 段落に限られることを確かめる |
| AC-39 | `manual` | 完了済み（#1254） | `docs/dev/adr/0042-implementation-model-tiers.md` の決定 3 が `origin/main` に記録済みであることを確認する |
| AC-40 | `manual` | 完了済み（#1254・#1260） | `docs/dev/adr/0046-chief-of-staff.md`（決定 3・4 を含む）および `docs/dev/adr/0014-deterministic-checks-in-go.md`（決定 5）が `origin/main` に記録済みであることを確認する |
| AC-40a | `manual` | 完了済み（#1254） | `docs/dev/adr/0015-untrusted-review-threads.md` の決定 1 が `origin/main` に記録済みであることを確認する |
| AC-41 | `test` + `manual` | フェーズ 1・3 | `internal/chief/network_test.go::TestDetailAndSendRunOnlyReadsInTheRightPlaces` で `chief` のネットワーク操作範囲を検証し、`CLAUDE.md` の `/chief` 承認一覧・「Declare, don't infer」例外および `chief_guide.md` のネットワーク操作一覧を PR レビュー（`manual`）で確かめる |
| AC-42 | `test` + `manual` | フェーズ 2・3 | `cmd/chief/docs_test.go::TestArchitectureValuesMatchTool`・`TestGuideProtocolMatchesTool` で `chief_architecture.md`・`chief_guide.md` の値を検証し、両文書および `fixprguard_guide.md` 7.2.6 の記述内容を PR レビュー（`manual`）で確かめる |
| AC-43 | `test` + `manual` | フェーズ 3 | `internal/chief/routing_test.go`・`internal/planmarker`・`internal/decide` の実 `_context.md` テストで構文と非干渉を検証し、`_context.md` の説明更新（送り先の表・PR marker conventions・Plan PR・Harness model mapping）を PR レビュー（`manual`）で確かめる |

### 差分記録の枠（フェーズ 2 で記入）

Diff record (AC-37):

- Compared paths: `.claude/commands/fixpr.md`

Diff record (AC-38):

- Compared paths: `.claude/commands/runpr.md`

---

## 8. 完了基準

- [ ] 全 3 フェーズ（PR-1・PR-2・PR-3）が依存順（PR-1 → PR-2 → PR-3）にマージされている
- [ ] 全 46 件の受け入れ基準（§7）がすべて検証済みである（AC-37・AC-38 の差分記録が再確認済み）
- [ ] `make test`・`make doc-guard`・グリーンゲート（`CLAUDE.md` / `_context.md`）が全 PR で通過している
- [ ] `internal/fixprroute` と `internal/decide` の判定一致、`EXTRACT_PATHS` の破壊確認、`chief` のセキュリティテスト・ネットワーク境界テストが通過している
- [ ] フェーズ 2・フェーズ 3 の実地確認（§4.5）が完了している
- [ ] 関連文書（`CLAUDE.md`・`_context.md`・`decide-tool.md`・`fixpr.md`・`runpr.md`・`chief.md`・`chief_architecture.md`・`chief_guide.md`・`fixprguard_guide.md`・`package_reference.md`・`dev_tools.md`）がすべて最新実装と一致している

---

## 9. 次のステップ

1. 本実装計画書の PR をレビューし、指摘があれば修正する。
2. `/runpr <PR番号>` で本実装計画書を承認（`approved`）し、`main` へマージする。
3. `/runplan 0143` を実行し、フェーズ 1（PR-1）→ フェーズ 2（PR-2）→ フェーズ 3（PR-3）の順に実装とレビューを進める。
4. PR-3 のマージ後（およびプロトコル番号引き上げに伴う実地確認前）、利用者が `make install-chief` で `chief` を入れ直し、`/chief` を再起動する。
