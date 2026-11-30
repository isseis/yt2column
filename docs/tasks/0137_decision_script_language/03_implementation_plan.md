# 実装計画書：判定のシェルスクリプトを、origin/main からビルドする Go の判定のツールに移す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書）と [02_architecture.md](02_architecture.md)（アーキテクチャ設計書。以下、設計書）に基づく実装計画である。用語は両書に従う。

## 1. 実装概要 (Implementation Overview)

**目的:** `.claude/commands/_lib/` の 3 つの判定のスクリプト（`review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh`）の判定を、解決した `origin/main` のコミットから起動スクリプト（`.claude/commands/_lib/decide-launcher.sh`）でビルドして走らせる Go の判定のツール（`cmd/decide`・`internal/decide`・`internal/planmarker`）へ移す。その後、呼び出し元の手順を切り替え、3 つのスクリプトとシェルのための規則を撤去し、最後に `chief` の計画書の読み取りを `internal/planmarker` に切り替える。

**実装方針:**

-   設計書 §8 の 4 本の PR（PR-1〜PR-4）の順序に従い、判定のツールを先に `main` に入れてから呼び出し元を切り替える（AC-16）。
-   PR-1・PR-2 では、既存の判定のスクリプトのテスト表を使ってスクリプトと `decide.Run` の出力・終了コード区分の一致を確かめ、PR-3 でスクリプトを削除した後は同じ表を `decide.Run` のテストとして残す（AC-08）。
-   Go のソースのコメント・識別子・文字列リテラルは英語とする。計画書の見出し・欄名・チェックボックスと一致させる日本語リテラルは `internal/planmarker` だけに置く（設計書 3.3.1・3.6.2、AC-22）。
-   テストを削除するコミット（PR-3 のスクリプトテスト削除、PR-4 の一致テスト削除）は単独のコミットとし、`make coverage-compare BASE=<親のコミット>` の結果をコミットメッセージと PR 説明に記録する（設計書 7.4）。
-   各テストが述べた理由で失敗することを、実装を壊して確かめ、コミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

### 1.1. 既存コード調査結果

`origin/main`（commit `7f287eb7`）で既存コードと文書を調査した結果を以下に示す。

-   **タスク 0131 の完了状況（AC-24）:** `docs/tasks/0131_cross_check_light_role/03_implementation_plan.md`（`:183-199`・`:322-338`）で PR-1（#1226）と PR-2（#1235）がともにマージ済みであり、`.claude/commands/crosscheck.md` も `origin/main` に存在する。AC-24 の前提は満たされている。
-   **再利用する既存パッケージ:**
    -   `internal/cmdrunner`（`git.go:19` `GitHardening`、`runner.go:25` `Runner`、`:96` `NewOS`、`:67` `ExitError`）は標準ライブラリのみに依存し、`decide` からそのまま再利用できる。
    -   `internal/tasknaming`（`tasknaming.go:97` `ParseADRFile`）も標準ライブラリのみに依存し、`adr-candidates` から再利用できる。
    -   `internal/godepstest`（`godepstest.go:121` `List`、`:270` `Check`）は起動スクリプトの取り出しパッケージ一覧と `./cmd/decide` の依存の一致検査に再利用できる。
-   **`go.mod` の状態:** `go.mod:1-5` は `go 1.26.5` で `require` を持たず、外部モジュールは 0 件である。
-   **既存の判定テストとテストヘルパー:**
    -   `cmd/yt2column/high_review_decision_test.go`（`TestHighReviewDecision`・`TestHighReviewDecisionCallSite`）、`cmd/yt2column/adr_candidates_docs_test.go`（`TestADRCorrectionCandidates`・`TestADRCorrectionCandidatesCallSite`）、`cmd/yt2column/review_records_test.go`（`TestReviewRecordsCoverage`・`TestReviewRecordsUnreviewed`・`TestReviewRecordsMode`・`TestReviewRecordsCrossCheck`・`TestReviewRecordsFableAlias`・`TestReviewRecordsReviewRange`・`TestReviewRecordsCallSite` ほか）、`cmd/yt2column/harness_mapping_cases_test.go`。
    -   `cmd/yt2column/test_helpers_bash.go`（`requireBash4`・`scriptBashes`・`bash3AllEnabled`）と `cmd/yt2column/test_helpers_gitfixture.go`（`newGitFixture`・`runScript`）。`cross_check_state_docs_test.go` も `scriptBashes` と `runScript` を使うため、PR-3 では `requireBash4` とスクリプト固有の補助のみを削除する。
    -   `internal/pipeline/pipeline_test.go:556` の `TestFakesCarryBuildTag` は `testutil/` のファイル数を固定値（22 件）で検査し、`test_helpers*.go` の先頭行に `//go:build test` を要求する。本タスクでは新規 `testutil/` は作成しない。
    -   `internal/pipeline/pipeline_test.go:632` の `TestPackageReferenceListsPackages` は `cmd/`・`internal/` 配下のすべてのプロダクションパッケージが `docs/dev/conventions/package_reference.md` に 1 行ずつ載ることを要求する。そのため PR-1 で `cmd/decide`・`internal/decide`・`internal/planmarker` の 3 行を追加する必要がある（設計書 3.6.2 は `internal/` の 2 パッケージのみ記載しているが、`cmd/decide` も必要）。
-   **`make deadcode` と PR-1 の到達可能性:** `make deadcode` はモジュール全体の到達可能性を検査する（`cmd/yt2column/deadcode_test.go:687`）。`internal/planmarker` の `ReadCheckbox` は `review-records`（PR-2）と `chief`（PR-4）のみが呼ぶため、PR-1 で追加すると `make deadcode` が失敗する。`ReadCheckbox` は PR-2 で追加する。
-   **`chief` と計画書読み取り:**
    -   `internal/chief/task.go`（`fencedLines:193`、`ParseOldValues:284`、`locateField:365`、`readRequirement:438`、`progress:630`）と `internal/chief/routing.go:57`（`ParseRouting`）が計画書・`_context.md` を読む。
    -   `internal/chief/markers_parity_test.go:43`（`TestMarkerReadingMatchesDecisionScript`）は `high-review-decision.sh` と `chief` の読み取り区分を比較し、bash 4 を要求する（`:50-63`）。
    -   `internal/chief/test_helpers.go:32` と `internal/chief/task.go`（`:23`・`:184`・`:273`・`:280`・`:332`・`:363`）のコメントが `high-review-decision.sh` を参照している。
-   **呼び出し元・文書・ADR の参照箇所（commit `7f287eb7`）:**
    -   呼び出し元 7 箇所: `.claude/commands/_lib/task-pr-handoff.md`（`:288`・`:405`）、`_lib/cross-check-review.md:138`、`_lib/high-review.md:202`、`runpr.md:602`、`fixpr.md:729`、`crosscheck.md:93`。
    -   スクリプト名の説明参照: `.claude/commands/_context.md`（`:97`・`:158`・`:170`・`:202`・`:240`・`:243`）、`_lib/pr-review-escalation.md:64`、`_lib/local-cli-review.md:332`、`_lib/cross-check-review.md:217`、`_lib/high-review.md:52`、`fixpr.md:706`、`runplan.md`（`:137`・`:173`・`:310`）、`CLAUDE.md:313`。
    -   `bash 4` 要件の記述: `CLAUDE.md:978-983` に加え、`docs/dev/chief_architecture.md:403` にも「`jq` と bash 4 以上を要る」の記述がある。PR-3 で合わせて更新する。
    -   `Rule 6` の参照: `docs/dev/conventions/dev_tools.md:170` と `docs/dev/adr/0014-deterministic-checks-in-go.md:34` のみ（`internal/fixprguard/scope_test.go:100` の `Rule 6` は `fixprguard` の範囲規則であり別物）。
    -   ADR の参照箇所: `ADR-0014:34` と `ADR-0035:29`（食い違いの記述を PR-3 で削除）、`ADR-0013:56` と `ADR-0050:102`・`:113`（決定本文中のスクリプト名を PR-3 で編集上の訂正として改める；`ADR-0050:150` は「採らなかった案」の履歴記述のため履歴として残す）。
    -   `internal/ciskip/git_test.go:296` の `.claude/commands/_lib/review-records.sh` は非コードパスの例であり、設計書 3.7 のとおり変更しない。

### 1.2. 計画の際に決めたこと（2026-11-30）

設計書の決定を覆す項目はなく、既存コード調査で判明した実装上の細目を次のように決めた。いずれも主要決定に当たらないため、本計画 PR で ADR の作成・更新は行わない。

1.  **`internal/planmarker.ReadCheckbox` は PR-2 で追加する。**
    -   **理由:** PR-1 時点で `ReadCheckbox` の呼び出し元が存在せず、`make deadcode` が未到達関数として失敗するため。PR-2 で `review-records` とともに追加すれば全 PR で `make deadcode` が通る。
    -   **ADR:** なし（PR 間の実装順序の細目）。
2.  **起動スクリプトのテストファイル名は `cmd/yt2column/decide_launcher_test.go` とする。**
    -   **理由:** 設計書 3.7・3.8 のとおり `doc-guard` CI ジョブが実行する `cmd/yt2column` に置き、責務が明瞭な名前にする。
    -   **ADR:** なし（テストファイル名の選択）。
3.  **PR-1 で `docs/dev/conventions/package_reference.md` に `cmd/decide`・`internal/decide`・`internal/planmarker` の 3 行を追加する。**
    -   **理由:** `TestPackageReferenceListsPackages` が `cmd/` 配下も検査するため。
    -   **ADR:** なし（既存ガードへの適合）。
4.  **PR-3 で `docs/dev/chief_architecture.md:403` の bash 4 要件の記述も更新し、`ADR-0050` の編集上の訂正は決定本文の `:102`・`:113` とする。**
    -   **理由:** 既存コード調査で、`CLAUDE.md:978-983` 以外にも `chief_architecture.md:403` に bash 4 要件の記述があることと、`ADR-0050:113` にも決定本文中の `review-records.sh` 参照があることを確認したため（`:150` は「採らなかった案」の過去の検討記録）。
    -   **ADR:** なし（既存文書の追随と編集上の訂正）。
5.  **PR-3 の `diff` 検証は、スクリプト撤去と残留確認（AC-01・AC-13・AC-17）に一時スクリプト `_checks/check-migration-diff.sh` を用い、文書差分（AC-09・AC-19〜AC-23）は記録付き diff 読み取りを用いる。**
    -   **理由:** `.claude/commands/` 全体の残留参照と 3 スクリプト削除の確認は機械検査が簡潔であり、各規約・コマンド文書の限定差分は小規模で PR レビューでの直接確認が適切なため（`requirements_process.md` §4）。
    -   **ADR:** なし（検証手段の選択）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 起動スクリプト・共有の読み取り・`high-review`・`adr-candidates`（PR-1）

#### ステップ 1-1: `internal/planmarker` の実装とテスト（設計書 3.3）

**変更するファイル:** `internal/planmarker/planmarker.go`（新規）、`internal/planmarker/planmarker_test.go`（新規）

-   [ ] フェンス追跡の行分割（`Line`・`Lines`）、対象指定（`Target`・`ParseTarget`）、節と欄の探索（`Place`・`LocateField`）、古い値の表（`OldValues`・`ParseOldValues`）、実装モデル要件の読み取り（`Reading`・`ReadRequirement`）を実装する（設計書 3.3.1・3.3.2）。標準ライブラリのみに依存させ、日本語リテラルは計画書照合用の定数に限定する。
-   [ ] 閉じないフェンス、CRLF・不正な UTF-8・64 KiB 超の長い行、古い値の表の重複・空白・他節の無視、`Place` の 4 区分を確かめる単体テストを書く（AC-11）。

**完了条件:** `go test -tags test -race ./internal/planmarker` が通る。

#### ステップ 1-2: `internal/decide` の共通基盤と `high-review`・`adr-candidates` の実装（設計書 3.2）

**変更するファイル:** `internal/decide/decide.go`（新規）、`internal/decide/git.go`（新規）、`internal/decide/harness_mapping.go`（新規）、`internal/decide/high_review.go`（新規）、`internal/decide/adr_candidates.go`（新規）、`internal/decide/decide_test.go`（新規）、`internal/decide/harness_mapping_test.go`（新規）、`internal/decide/high_review_test.go`（新規）、`internal/decide/adr_candidates_test.go`（新規）

-   [ ] `Invocation`・`Run` とパッケージ内の番兵エラー（`errUsage`・`errGit`・`errContextDoc`・`errPlan`）を実装する（設計書 3.2.2・4.2）。`os.Environ` を読まず、`Invocation` の `Path`・`Home`・`TmpDir` と固定環境変数から git 子プロセス環境を組み、`cmdrunner.GitHardening` と `MaxOutput: 0` で実行する（設計書 3.2.3、AC-10・AC-11・AC-14）。
-   [ ] 「Harness model mapping」の表の構文解析と厳格文法検査を `harness_mapping.go` に 1 か所で実装する（設計書 3.2.4）。
-   [ ] `high-review` と `adr-candidates` を実装し、各ソース冒頭に既存スクリプトと同じ契約の注記を置く（設計書 3.2.1、決定 17）。`high-review` は `OriginMain` を使い `refs/remotes/origin/main` を読み直さない（決定 15）。`adr-candidates` は `tasknaming.ParseADRFile` と `GIT_ATTR_SOURCE`・`info/attributes` の守りを移す（設計書 3.2.3）。
-   [ ] 単体テストで、replace ref・graft 無視、`OriginMain` 固定、`.gitattributes`・`info/attributes`、不正 UTF-8・CR・64 KiB 超の行、git 終了コード 128 時の安全側失敗を確かめる（設計書 7.1）。

**完了条件:** `go test -tags test -race ./internal/decide` が通る。

#### ステップ 1-3: `cmd/decide`・起動スクリプト・一致テスト・起動テストの追加（設計書 3.1・3.7・7.1・7.2）

**変更するファイル:** `cmd/decide/main.go`（新規）、`.claude/commands/_lib/decide-launcher.sh`（新規）、`cmd/yt2column/decide_launcher_test.go`（新規）、`cmd/yt2column/high_review_decision_test.go`、`cmd/yt2column/adr_candidates_docs_test.go`、`docs/dev/conventions/package_reference.md`

-   [ ] `cmd/decide/main.go` を作成し、起動スクリプトからの内部引数（解決したコミット C）と `PATH`・`HOME`・`TMPDIR` を `decide.Run` に渡して終了する（設計書 3.2.2）。
-   [ ] `.claude/commands/_lib/decide-launcher.sh` を bash 3.2 互換で作成する（設計書 3.1）。`env -i` 再実行、引数と `--run <run-id>` 検証、`go` 有無確認、一時ディレクトリ作成と作業ツリー外検証、キャッシュの根（`${TMPDIR:-/tmp}/decide-launcher-cache-<uid>`）の検証・実行ディレクトリ更新・24 時間超過の片付け、`ls-tree --full-tree` と `cat-file blob` による取り出し、隔離環境での `go build`、`decide` 実行、終了コード `0`・`1`・`2`・`3` 正規化と全経路の後始末を実装する。
-   [ ] `cmd/yt2column/high_review_decision_test.go` と `cmd/yt2column/adr_candidates_docs_test.go` に、既存テスト表の各ケースでスクリプトと `decide.Run` の標準出力・終了コード区分の一致を確かめる検証を足す（AC-08）。
-   [ ] `cmd/yt2column/decide_launcher_test.go` を作成し、設計書 7.2 の項目（本物の `decide` ビルドと実行、`godepstest` による取り出し一覧と依存・非 Go ファイル・`go.mod` `require` の検査、小モジュールによるツリー隔離・作業ツリー/PATH 非汚染・環境/キャッシュ隔離・24 時間 GC・部分クローンオフライン・終了コード `0/1/2/3` とシグナル・bash 3.2、および `decide` がプロトコル番号と `install-decide` を持たないことの静的確認）を実装する。
-   [ ] `docs/dev/conventions/package_reference.md` に `cmd/decide`・`internal/decide`・`internal/planmarker` の行を追加する。
-   [ ] 設計書 1.4 と同じ条件で `decide` 本体のビルド時間（初回空キャッシュ・2 回目以降キャッシュ共有）を実測し、本計画書に記録する（設計書 7.5）。

**完了条件:** `make test && make lint && make deadcode` が通る。手順の文書と既存 3 スクリプトは変更しない。

### フェーズ 2: `review-records`（PR-2）

#### ステップ 2-1: `internal/planmarker.ReadCheckbox` と `internal/decide` の `review-records` 実装（設計書 3.2・3.3）

**変更するファイル:** `internal/planmarker/planmarker.go`、`internal/planmarker/planmarker_test.go`、`internal/decide/decide.go`、`internal/decide/review_records.go`（新規）、`internal/decide/review_records_test.go`（新規）、`cmd/yt2column/review_records_test.go`

-   [ ] 実装開始時の `origin/main` の `.claude/commands/_lib/review-records.sh` の全モード・規則を確認し、設計書記載との差分があれば本計画に記録する（設計書 3.4）。
-   [ ] `internal/planmarker` に PR 進み具合のチェックボックス行の読み取り（`Checkbox`・`ReadCheckbox`）と単体テストを追加する（設計書 3.3.1・3.3.2）。
-   [ ] `internal/decide/review_records.go` に `coverage`・`unreviewed`・`cross-check`・`fable`（別名）・`review-range` の 5 モードを実装し、冒頭に契約の注記を置く（設計書 3.2.1、決定 17）。`decide.Run` から振り分け、`OriginMain` 固定・replace ref/graft 無視・バイト列比較・git 失敗時の契約エラー（`merge-base --is-ancestor` 終了コード 128 を含む）を守る（AC-10・AC-11・AC-14）。
-   [ ] `internal/decide/review_records_test.go` に境界値・バイト列（不正 UTF-8・CR・64 KiB 超）・git 128 失敗・`OriginMain` 固定の単体テストを追加する（設計書 7.1）。
-   [ ] `cmd/yt2column/review_records_test.go` の既存テスト表の各ケースで、`review-records.sh` と `decide.Run` の標準出力・終了コード区分の一致を確かめる検証を足す（AC-08）。

**完了条件:** `make test && make lint && make deadcode` が通る。手順の文書と既存 3 スクリプトは変更しない。

### フェーズ 3: 呼び出し元の切り替え・スクリプト削除・規則と文書の更新（PR-3）

#### ステップ 3-0: PR-3 開始前の事前確認（設計書 3.4・7.5、決定 19）

**変更するファイル:** 本計画書（実地確認の記録のみ）

-   [ ] PR-1 マージ後の `origin/main` の起動スクリプトを、Antigravity の標準サンドボックスとサンドボックス有効の Claude Code で手動実行し、一時ディレクトリへの書き込み・`go build`・ビルド済みバイナリの実行が通ることを確かめて本計画に記録する。通らない場合は PR-3 を始めず人に尋ねる（決定 19）。
-   [ ] PR-3 の基点の `origin/main` で 3 つのスクリプト・呼び出し元・テスト入力を再確認し、PR-1・PR-2 の実装と差分があれば先に `decide` へ反映する（設計書 3.4）。

**完了条件:** サンドボックス検証が通り、基点スクリプトとの差分がないことが確認されている。

#### ステップ 3-1: 呼び出し元の切り替えと 3 スクリプトの削除（設計書 3.5・3.2.1、AC-01・AC-09・AC-15・AC-17）

**変更するファイル:** `.claude/commands/_lib/decide-tool.md`（新規）、`.claude/commands/_lib/task-pr-handoff.md`、`.claude/commands/_lib/cross-check-review.md`、`.claude/commands/_lib/high-review.md`、`.claude/commands/runpr.md`、`.claude/commands/fixpr.md`、`.claude/commands/crosscheck.md`、`.claude/commands/_context.md`、`.claude/commands/_lib/pr-review-escalation.md`、`.claude/commands/_lib/local-cli-review.md`、`.claude/commands/runplan.md`、`.claude/commands/_lib/review-records.sh`（削除）、`.claude/commands/_lib/high-review-decision.sh`（削除）、`.claude/commands/_lib/adr-correction-candidates.sh`（削除）

-   [ ] `.claude/commands/_lib/decide-tool.md` を作成し、3 行の呼び出し形、`--run <run-id>` の命名と 1 回のコマンド実行内での共有規則、終了コード `3` の停止規則と 4 つの理由（`no-go`・`temp-dir`・`exec`・`go-build`）の対処を記載する（設計書 3.5.1・3.5.2）。
-   [ ] 7 つの呼び出し元（`task-pr-handoff.md` 2 箇所、`cross-check-review.md`、`high-review.md`、`runpr.md`、`fixpr.md`、`crosscheck.md`）を設計書 3.5.1・3.5.2 のとおり切り替える（差分は AC-09 の 4 種類に限り、`fixpr.md` には `--no-replace-objects` を足す）。
-   [ ] `_context.md`・`pr-review-escalation.md`・`local-cli-review.md`・`runplan.md`・`cross-check-review.md`・`high-review.md`・`fixpr.md` のスクリプト名・契約注記の参照先を `decide` サブコマンドと `internal/decide` ソースへ改める（設計書 3.2.1・3.8）。
-   [ ] `.claude/commands/_lib/review-records.sh` を削除する。
-   [ ] `.claude/commands/_lib/high-review-decision.sh` を削除する。
-   [ ] `.claude/commands/_lib/adr-correction-candidates.sh` を削除する。

**完了条件:** 3 つのスクリプトが削除され、全呼び出し元が起動スクリプト経由で `decide` を呼ぶ形になっている。

#### ステップ 3-2: テストの移行とスクリプトテストの単独削除コミット（設計書 3.7・7.3・7.4）

**変更するファイル:** `cmd/yt2column/review_records_test.go`、`cmd/yt2column/high_review_decision_test.go`、`cmd/yt2column/adr_candidates_docs_test.go`、`cmd/yt2column/harness_mapping_cases_test.go`（削除または移行）、`internal/decide/harness_mapping_test.go`、`cmd/yt2column/test_helpers_bash.go`、`internal/chief/markers_parity_test.go`、`internal/chief/test_helpers.go`、`internal/chief/task.go`

-   [ ] `TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite` を、3 行の起動スクリプト呼び出し形（`--run <run-id>` 含む）、`_lib/decide-tool.md` 参照、終了コード `3` の停止と 4 理由の対処、`/fixpr` の `--no-replace-objects` を検証する形に改める（設計書 7.3）。
-   [ ] `cmd/yt2column/harness_mapping_cases_test.go` の表テストケースを `internal/decide/harness_mapping_test.go` へ移す。
-   [ ] `internal/chief/markers_parity_test.go` の比較対象を `high-review-decision.sh` から `internal/planmarker.ReadRequirement` へ改め、bash 4 検査を除く。`internal/chief/test_helpers.go:32` と `internal/chief/task.go` のスクリプト名コメントを `internal/planmarker` 参照に改める（設計書 3.7）。
-   [ ] **単独のテスト削除コミット:** スクリプトを bash で走らせるテスト部分（`review_records_test.go`・`high_review_decision_test.go`・`adr_candidates_docs_test.go` のスクリプト実行側）、`cmd/yt2column/test_helpers_bash.go` の `requireBash4` とスクリプト固有補助、`cmd/yt2column/harness_mapping_cases_test.go` の同期部分を単独コミットで削除し、`make coverage-compare BASE=<親のコミット>` を実行して結果をコミットメッセージと PR 説明に記録する（設計書 7.4）。

**完了条件:** `make test && make lint && make deadcode` が通り、macOS の `/bin/bash`（3.2）のみが `PATH` にある環境でも `make test` が通る（AC-21）。

#### ステップ 3-3: 規則・文書・ADR の更新と `diff` 検証（設計書 3.6、AC-18〜AC-23）

**変更するファイル:** `docs/dev/conventions/dev_tools.md`、`CLAUDE.md`、`AGENTS.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/translation_glossary.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/chief_architecture.md`、`docs/dev/adr/0014-deterministic-checks-in-go.md`、`docs/dev/adr/0035-language-policy.md`、`docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0050-fable-partial-review.md`、`docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh`（新規）、本計画書

-   [ ] `docs/dev/conventions/dev_tools.md` を更新する：「Kinds of tools」に main ビルド型ツールを追加、Rule 4 に契約変更の例外と契約一覧を追加、Rule 5 に「Main-built tools」を追加し「Cloud sessions」の範囲を限定、Rule 6 を削除（設計書 3.6.1、AC-19）。
-   [ ] `CLAUDE.md`・`AGENTS.md`・`.claude/commands/_lib/harness-antigravity.md`・`docs/translation_glossary.md`・`docs/dev/conventions/package_reference.md`・`docs/dev/chief_architecture.md:403` を設計書 3.6.2 と §1.2 決定 4 のとおり更新する（AC-19・AC-21〜AC-23）。
-   [ ] `ADR-0014:34` と `ADR-0035:29` の食い違い記述を削除する（AC-20）。`ADR-0013:56` と `ADR-0050:102`・`:113` のスクリプト名を編集上の訂正として `decide` に改め、訂正行をコミットメッセージに記録する（設計書 3.6.3）。
-   [ ] `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` を作成し、破壊確認と実行結果を §7 の一時スクリプト記録に記録する。あわせて AC-09・AC-19〜AC-23 の記録付き diff 読み取りを §7 に記録する。
-   [ ] PR-3 の説明に、古いブランチの対処（`origin/main` を取り込む、AC-18）、`main` の `decide` が壊れたときの復旧手順（決定 18）、要件書 4.2 の注記読み替え（決定 17）を記載する。

**完了条件:** `make test && make lint && make deadcode` が通り、§7 の一時スクリプト記録と diff 記録が揃っている。

### フェーズ 4: `chief` の切り替え（PR-4）

#### ステップ 4-1: `internal/chief` の計画書読み取りを `internal/planmarker` へ切り替え（設計書 3.3.3・3.7）

**変更するファイル:** `internal/chief/task.go`、`internal/chief/routing.go`、`internal/chief/snapshot.go`、`internal/chief/task_test.go`、`CLAUDE.md`

-   [ ] `internal/chief/task.go` と `internal/chief/routing.go` のフェンス行読み取り・古い値の表・節と欄の探索・実装モデル要件読み取り・チェックボックス判定を `internal/planmarker` 呼び出しに置き換える（設計書 3.3.1）。既存の `chief` テストが通らない食い違いが出た場合は止めて人に尋ねる（決定 4）。
-   [ ] `CLAUDE.md` の「Go Idioms」における `internal/chief/task.go` の日本語リテラル例外を、`chief` に残るリテラルのみに狭める（設計書 3.3.3、AC-22）。

**完了条件:** `go test -tags test -race ./internal/chief ./cmd/chief` が通る。`chief` のプロトコル番号は変更しない。

#### ステップ 4-2: 一致テストの単独削除コミットと `chief` 再インストール案内（設計書 7.4・3.3.3）

**変更するファイル:** `internal/chief/markers_parity_test.go`（削除）、本計画書（AC-22 の diff 記録）

-   [ ] **単独のテスト削除コミット:** `internal/chief/markers_parity_test.go`（`TestMarkerReadingMatchesDecisionScript`）を単独コミットで削除し、`make coverage-compare BASE=<親のコミット>` の結果をコミットメッセージと PR 説明に記録する（設計書 7.4）。
-   [ ] PR-4 の AC-22 に関する `CLAUDE.md` の記録付き diff 読み取りを §7 に追記する。
-   [ ] マージ後の案内として、利用者に `make install-chief` の再実行を依頼する旨を PR 説明と最終報告に記載する（設計書 3.3.3）。

**完了条件:** `make test && make lint && make deadcode` が通る。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

1.  **M1（PR-1 マージ完了）:** `internal/planmarker`・`internal/decide`（`high-review`・`adr-candidates`）・`cmd/decide`・起動スクリプト `.claude/commands/_lib/decide-launcher.sh` が `main` に入り、スクリプトとの一致テストと起動テストが通る。ビルド時間の実測が完了している。
2.  **M2（PR-2 マージ完了）:** `review-records` の全 5 モードが `main` に入り、スクリプトとの一致テストが通る。
3.  **M3（PR-3 マージ完了）:** サンドボックス検証を経て、全呼び出し元が起動スクリプト経由へ切り替わり、3 つのスクリプトと Rule 6・bash 4 要件が撤去され、規則・ADR・ガードテストが整合する。
4.  **M4（PR-4 マージ完了）:** `internal/chief` が `internal/planmarker` を共有し、一致テストが撤去される。

## 4. テスト戦略 (Test Strategy)

-   **単体テストと契約一致テスト（PR-1・PR-2 → PR-3）:** `internal/planmarker/*_test.go` と `internal/decide/*_test.go` で仕様境界（バイト列・不正 UTF-8・CR・64 KiB 超・replace ref/graft 無視・`OriginMain` 固定・git 128 失敗・表文法）を単体テストする。PR-1・PR-2 では既存の 3 つのテスト表でスクリプトと `decide.Run` の出力・終了コード区分の一致を確かめ、PR-3 でスクリプト側を除いた後も全ケースを `decide.Run` テストとして維持する（設計書 7.1）。
-   **起動スクリプトのテスト（PR-1）:** `cmd/yt2column/decide_launcher_test.go` に置き、`doc-guard` CI ジョブと `make test` の両方で実行する（設計書 3.7・7.2）。本物の `decide` ビルドと小モジュールテストを組み合わせ、AC-02〜AC-05・AC-10・AC-12・AC-15・AC-21・決定 11・決定 21 を検証する。
-   **文書ガードテスト（PR-3）:** 3 つの `*CallSite` テストを起動スクリプトの 3 行形・`_lib/decide-tool.md` 参照・終了コード `3` の停止と 4 理由対処・`/fixpr` の `--no-replace-objects` 検査へ更新する（設計書 7.3）。
-   **テストヘルパー構成（`docs/dev/conventions/test_organization.md` 準拠）:** 新規の `testutil/` パッケージは作らない。`cmd/yt2column/test_helpers_bash.go` と `test_helpers_gitfixture.go` を再利用し、PR-3 では `requireBash4` とスクリプト固有補助のみを削る。各パッケージ内で補助が必要な場合は `//go:build test` 付きの `test_helpers.go` を置く。
-   **テスト削除のカバレッジ比較（PR-3・PR-4）:** 削除コミットを単独にし、`make coverage-compare BASE=<親のコミット>` で Go 関数のカバレッジ低下がないことを確認し、出力全文をコミットメッセージと PR 説明に残す（設計書 7.4）。
-   **実地の確かめ（PR-1・PR-3 前）:** PR-1 で `decide` のビルド時間を実測し、PR-1 マージ後に Antigravity と Claude Code のサンドボックス内で起動スクリプトを手動実行して結果を本計画に記録する（設計書 7.5）。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| サンドボックス内で `go build` またはビルド済みバイナリの実行が拒否される | PR-3 切り替え後に手順が止まる | PR-1 マージ後・PR-3 開始前に Antigravity と Claude Code のサンドボックスで手動検証する。失敗時は PR-3 を始めず人に尋ねる（決定 19） |
| PR-1〜PR-3 の間に `origin/main` の 3 スクリプトが他タスクで更新される | `decide` とスクリプトの契約がずれる | PR-2 開始時と PR-3 開始前に `origin/main` のスクリプト・呼び出し元・テスト入力を再確認し、差分を先に `decide` へ取り込む（設計書 3.4） |
| `internal/chief` と `internal/planmarker` の計画書読み取りに微差がある | PR-4 で `chief` のテストが失敗する | `planmarker` はスクリプト契約に合わせ、PR-4 で食い違いが出たら止めて人に尋ねる（決定 4） |
| macOS の `/bin/bash`（3.2）で起動スクリプトが bash 4 構文を踏む | macOS 環境で判定がすべて失敗する | `decide-launcher.sh` を bash 3.2 互換で書き、`decide_launcher_test.go` で `/bin/bash` でも実行して検証する |
| 共有パッケージの未呼出関数が `make deadcode` で失敗する | PR-1 の CI が落ちる | `ReadCheckbox` は呼び出し元が入る PR-2 で追加し、各 PR の完了条件に `make deadcode` を含める |

## 6. 実装チェックリスト (Implementation Checklist)

### フェーズ 1（PR-1）
-   [ ] ステップ 1-1: `internal/planmarker` の実装とテスト
-   [ ] ステップ 1-2: `internal/decide` の共通基盤と `high-review`・`adr-candidates`
-   [ ] ステップ 1-3: `cmd/decide`・起動スクリプト・一致テスト・起動テスト・`package_reference.md`・ビルド時間実測

### フェーズ 2（PR-2）
-   [ ] ステップ 2-1: `internal/planmarker.ReadCheckbox` と `internal/decide` の `review-records` 実装・一致テスト

### フェーズ 3（PR-3）
-   [ ] ステップ 3-0: サンドボックス実地検証と基点スクリプト再確認
-   [ ] ステップ 3-1: 呼び出し元切り替え・`_lib/decide-tool.md` 追加・3 スクリプト削除
-   [ ] ステップ 3-2: 文書ガード更新・表テスト移行・スクリプトテスト単独削除コミット（`coverage-compare` 記録）
-   [ ] ステップ 3-3: 規則・文書・ADR 更新・`_checks/check-migration-diff.sh` と diff 記録

### フェーズ 4（PR-4）
-   [ ] ステップ 4-1: `internal/chief` を `internal/planmarker` へ切り替え・`CLAUDE.md` 例外縮小
-   [ ] ステップ 4-2: `markers_parity_test.go` 単独削除コミット（`coverage-compare` 記録）・`chief` 再インストール案内

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 種別 | 検証箇所・方法 | 対象フェーズ |
|---|---|---|---|
| AC-01 | `test` / `diff` | `cmd/yt2column/high_review_decision_test.go::TestHighReviewDecision`・`adr_candidates_docs_test.go::TestADRCorrectionCandidates`・`review_records_test.go::TestReviewRecords*`（全モード実行）；`docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` と下の一時スクリプト記録（手順にスクリプト実行が残らないこと） | 1, 2, 3 |
| AC-02 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherTreeIsolation`（解決コミットのみ取り出し、replace ref・graft・`info/attributes`・作業ツリー変更の影響を受けないこと）；`cmd/yt2column/adr_candidates_docs_test.go::TestADRCorrectionCandidatesCallSite`（`/fixpr` の ref 再確認維持と `--no-replace-objects`） | 1, 3 |
| AC-03 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherNoWorktreeOrPathWrite`（作業ツリー非変更、`GOPATH/bin` 非配置、作業ツリー内 `TMPDIR` 拒否） | 1 |
| AC-04 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherOfflineAndStdlibOnly`（部分クローン `GIT_NO_LAZY_FETCH=1`、`GOPROXY=off`・`GOTOOLCHAIN=local`・`HOME` 隔離、`go.mod` `require` なし） | 1 |
| AC-05 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherEnvAndCacheIsolation`（呼び出し元環境変数と `go.work` 隔離、実行ごとキャッシュ共有、一時ディレクトリ後始末、24 時間超過キャッシュの GC） | 1 |
| AC-06 | `static` / `manual` | `cmd/yt2column/decide_launcher_test.go::TestDecideHasNoProtocolOrInstallTarget`（`internal/decide` に `Protocol` 定数がなく、`Makefile` に `install-decide` がないこと）；PR-3 の `dev_tools.md` レビュー（利用者インストール不要の明記） | 1, 3 |
| AC-07 | `test` | `cmd/yt2column/high_review_decision_test.go::TestHighReviewDecision`・`adr_candidates_docs_test.go::TestADRCorrectionCandidates`・`review_records_test.go::TestReviewRecords*`（全モードの引数・出力・終了コード契約） | 1, 2, 3 |
| AC-08 | `test` | PR-1・PR-2 の `cmd/yt2column/high_review_decision_test.go::TestHighReviewDecision`・`adr_candidates_docs_test.go::TestADRCorrectionCandidates`・`review_records_test.go::TestReviewRecords*` 内のスクリプト vs `decide.Run` 一致検査 | 1, 2 |
| AC-09 | `diff` | 下の `Diff record (AC-09)`（呼び出し元 6 文書の差分が 4 種類に限られること） | 3 |
| AC-10 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherEnvAndCacheIsolation`（`GIT_*` 環境変数隔離）；`internal/decide/high_review_test.go`・`adr_candidates_test.go`・`review_records_test.go`（replace ref・graft・`.gitattributes`・`info/attributes`・`OriginMain` 固定） | 1, 2 |
| AC-11 | `test` | `internal/planmarker/planmarker_test.go`・`internal/decide/high_review_test.go`・`adr_candidates_test.go`・`review_records_test.go`（不正 UTF-8・CR 行末・64 KiB 超の長い行のバイト列比較） | 1, 2 |
| AC-12 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherExitCodes`（起動/実行失敗・panic・シグナルの終了コード `2` 正規化）；`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`（失敗時の安全側読み取りと標準エラー報告の維持） | 1, 3 |
| AC-13 | `diff` / `manual` | `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` と下の `Diff record (AC-09)`（作業ツリー代替実行やスクリプト残留がないこと）；PR-3 の `dev_tools.md` レビュー | 3 |
| AC-14 | `test` | `internal/decide/high_review_test.go`・`adr_candidates_test.go`・`review_records_test.go`（git 終了コード 128 時に判定値へ流用せず契約の失敗で終えること） | 1, 2 |
| AC-15 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherExitCodes`（`no-go`・`temp-dir`・`go-build`・`exec` の終了コード `3` と標準エラー 1 行目）；3 つの `*CallSite` テスト（終了コード `3` での停止と 4 理由の対処記述） | 1, 3 |
| AC-16 | `test` / `manual` | PR-1・PR-2 が先に `main` に入り、PR-3 の `/runplan` 自身が `origin/main` の起動スクリプトと `decide` で判定すること（PR マージ順序と PR-3 の実行記録で確認） | 1, 2, 3 |
| AC-17 | `diff` / `static` | `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` と下の一時スクリプト記録（3 スクリプト削除と判定シェルスクリプト残留なし）；`cmd/yt2column/docpaths_test.go::TestDocPathRefs` | 3 |
| AC-18 | `test` / `manual` | 既存の欠落ファイル失敗時の安全側動作（`cmd/yt2column/decide_launcher_test.go` ほか）と PR-3 説明・ADR-0014 の古いブランチ対処記述のレビュー | 3 |
| AC-19 | `diff` / `manual` | 下の `Diff record (AC-19)`（`dev_tools.md`・`AGENTS.md`・`harness-antigravity.md`・`translation_glossary.md` の差分限定）；PR-3 の文書レビュー | 3 |
| AC-20 | `diff` | 下の `Diff record (AC-20)`（`ADR-0014`・`ADR-0035` から食い違い記述が除かれたこと） | 3 |
| AC-21 | `test` / `diff` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherBash32` と PR-3 後の `make test`（bash 3.2 環境での実行）；下の `Diff record (AC-21)`（`CLAUDE.md`・`chief_architecture.md` の bash 4 要件撤去） | 1, 3 |
| AC-22 | `diff` / `manual` | 下の `Diff record (AC-22)`（PR-3・PR-4 の `CLAUDE.md`「Go Idioms」差分）；日本語リテラルが `internal/planmarker` と `chief` 固有分に限られることのレビュー | 3, 4 |
| AC-23 | `diff` / `manual` | 下の `Diff record (AC-23)`（`CLAUDE.md`「Declare, don't infer」例外の差分）；範囲・理由・境界のレビュー | 3 |
| AC-24 | `static` / `manual` | commit `7f287eb7` で `docs/tasks/0131_cross_check_light_role/03_implementation_plan.md` の PR-1（#1226）・PR-2（#1235）がともにマージ済みであることを確認済み；PR-1 作成時に基点が 0131 マージ後であることを再確認 | 1 |

### 一時スクリプト記録（`docs/tasks/0137_decision_script_language/_checks/`）

-   **Script:** `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` — PR-3 における 3 つの判定シェルスクリプトの削除と、`.claude/commands/` 配下にスクリプト取り出し・実行手順が残っていないことを検証する（AC-01・AC-13・AC-17）。
-   **Checks:**
    -   `deleted-scripts-absent`: `.claude/commands/_lib/` から 3 つの判定シェルスクリプトが削除されていること。
    -   `no-residual-script-calls`: `.claude/commands/` 配下に 3 つのスクリプト名を取り出す・実行する記述が残っていないこと。
    -   `no-other-decision-shell`: `.claude/commands/_lib/` 配下のシェルスクリプトが `decide-launcher.sh` のみであること。
    -   各チェックは少なくとも 1 つの破壊で失敗することを `/runplan` で確かめる。
-   **Planned runs:** PR-3 の実装完了後・PR 作成前に `/runplan` が実行し、結果を下の実行記録に記す。
-   **Breakage record:** （PR-3 の `/runplan` が記入）
-   **Run record:** （PR-3 の `/runplan` が記入）

### Diff records（PR-3・PR-4 で `/runplan` が記入）

Diff record (AC-09):

-   Compared paths: `.claude/commands/_lib/task-pr-handoff.md` `.claude/commands/_lib/cross-check-review.md` `.claude/commands/_lib/high-review.md` `.claude/commands/runpr.md` `.claude/commands/fixpr.md` `.claude/commands/crosscheck.md`

Diff record (AC-19):

-   Compared paths: `docs/dev/conventions/dev_tools.md` `AGENTS.md` `.claude/commands/_lib/harness-antigravity.md` `docs/translation_glossary.md`

Diff record (AC-20):

-   Compared paths: `docs/dev/adr/0014-deterministic-checks-in-go.md` `docs/dev/adr/0035-language-policy.md`

Diff record (AC-21):

-   Compared paths: `CLAUDE.md` `docs/dev/chief_architecture.md`

Diff record (AC-22):

-   PR-3:
    -   Compared paths: `CLAUDE.md`
-   PR-4:
    -   Compared paths: `CLAUDE.md`

Diff record (AC-23):

-   Compared paths: `CLAUDE.md`

### 実地確認の記録（PR-1・PR-3 で `/runplan` が記入）

-   **PR-1 ビルド時間実測（設計書 7.5）:** （PR-1 の `/runplan` が記入）
-   **PR-3 開始前サンドボックス検証（設計書 7.5、決定 19）:** （PR-1 マージ後・PR-3 開始前に記入）

## 8. 成功基準 (Success Criteria)

-   全 4 PR（PR-1〜PR-4）の完了時点で AC-01〜AC-24 がすべて満たされ、§7 の検証記録が揃っている。
-   各 PR で `make test && make lint && make deadcode` が通り、CI の `doc-guard` と `test` が緑になる。
-   PR-3・PR-4 のテスト削除コミットで `make coverage-compare` による製品・ツールの Go 関数カバレッジ低下がない。
-   外部モジュールが `go.mod` に追加されていない。

## 9. 次のステップ (Next Steps)

1.  本実装計画書の PR をレビューし、`/runpr` で承認・マージする。
2.  承認後、`/runplan 0137` で PR-1（フェーズ 1）の実装から順に進める。
3.  PR-1 マージ後、PR-3 を始める前に Antigravity と Claude Code のサンドボックスで起動スクリプトを手動検証する（設計書 7.5、決定 19）。
4.  PR-4 マージ後、利用者が `make install-chief` で `chief` を再インストールする（設計書 3.3.3）。
