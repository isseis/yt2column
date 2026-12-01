# 実装計画書：判定のシェルスクリプトを、origin/main からビルドする Go の判定のツールに移す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書）と [02_architecture.md](02_architecture.md)（アーキテクチャ設計書。以下、設計書）に基づく実装計画である。用語は両書に従う。

## 1. 実装概要 (Implementation Overview)

**目的:** `.claude/commands/_lib/` の 3 つの判定のスクリプト（`review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh`）の判定を、解決した `origin/main` のコミットから起動スクリプト（`.claude/commands/_lib/decide-launcher.sh`）でビルドして走らせる Go の判定のツール（`cmd/decide`・`internal/decide`・`internal/planmarker`）へ移す。その後、呼び出し元の手順を切り替え、3 つのスクリプトとシェルのための規則を撤去し、最後に `chief` の計画書の読み取りを `internal/planmarker` に切り替える。

**実装方針:**

-   設計書 §8 の 4 本の PR（PR-1〜PR-4）の順序に従い、判定のツールを先に `main` に入れてから呼び出し元を切り替える（AC-16）。
-   PR-1・PR-2 では、既存の判定のスクリプトのテスト表を使ってスクリプトと `decide.Run` の出力・終了コード区分の一致を確かめる。PR-3 でスクリプトを削除する前に、表の同期テストを移行してスクリプト実行側のテストを削除し、同じ表を `decide.Run` のテストとして残す（AC-08）。
-   Go のソースのコメント・識別子・文字列リテラルは英語とする。計画書の見出し・欄名・チェックボックスと一致させる日本語リテラルは `internal/planmarker` だけに置き、テスト用の日本語計画書は `testdata/` に置く（設計書 3.3.1・3.6.2、AC-22）。PR-1 で `CLAUDE.md`「Go Idioms」に `internal/planmarker` を追加し、PR-3 で削除した 2 スクリプトの例外を除く。
-   テストを削除するコミット（PR-3 のスクリプトテスト削除、PR-4 の一致テスト削除）は単独のコミットとし、親コミットで全テストが通る状態で `make coverage-compare BASE=<親のコミット>` を実行し、結果をコミットメッセージと PR 説明に記録する（設計書 7.4）。
-   各テストが述べた理由で失敗することを、実装を壊して確かめ、コミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

### 1.1. 既存コード調査結果

`origin/main`（commit `7f287eb7`）で既存コードと文書を調査した結果を以下に示す。

-   **タスク 0131 の完了状況（AC-24）:** `docs/tasks/0131_cross_check_light_role/03_implementation_plan.md`（`:183-199`・`:322-338`）で PR-1（#1226）と PR-2（#1235）がともにマージ済みであり、`.claude/commands/crosscheck.md` も `origin/main` に存在する。AC-24 の前提は満たされている。
-   **再利用する既存パッケージ:**
    -   `internal/cmdrunner`（`git.go:19` `GitHardening`、`runner.go:25` `Runner`、`:96` `NewOS`、`:67` `ExitError`）は標準ライブラリのみに依存し、`decide` からそのまま再利用できる。
    -   `internal/tasknaming`（`tasknaming.go:97` `ParseADRFile`）も標準ライブラリのみに依存し、`adr-candidates` から再利用できる。
    -   `internal/godepstest`（`godepstest.go:121` `List`、`:235` `Require`、`:253` `Forbid`）は `Deps` のフィールドが非公開であり、リポジトリ内依存の厳密一致を検証するメソッドをまだ持たない。PR-1 で `Deps` に非標準パッケージ一覧を返す（または許可リストと一致検査する）メソッドを足して再利用する。
-   **`go.mod` の状態:** `go.mod:1-5` は `go 1.26.5` で `require` を持たず、外部モジュールは 0 件である。
-   **既存の判定テストとテストヘルパー:**
    -   `cmd/yt2column/high_review_decision_test.go`（`TestHighReviewDecision`・`TestHighReviewDecisionCallSite`）、`cmd/yt2column/adr_candidates_docs_test.go`（`TestADRCorrectionCandidates`・`TestADRCorrectionCandidatesCallSite`）、`cmd/yt2column/review_records_test.go`（`TestReviewRecordsCoverage`・`TestReviewRecordsUnreviewed`・`TestReviewRecordsMode`・`TestReviewRecordsCrossCheck`・`TestReviewRecordsFableAlias`・`TestReviewRecordsReviewRange`・`TestCrossCheckKindTable`・`TestReviewRecordsCallSite` ほか）、`cmd/yt2column/harness_mapping_cases_test.go`。
    -   `cmd/yt2column/test_helpers_bash.go`（`requireBash4`・`scriptBashes`・`bash3AllEnabled`）と `cmd/yt2column/test_helpers_gitfixture.go`（`newGitFixture`・`runScript`）。`cross_check_state_docs_test.go` も `scriptBashes` と `runScript` を使うため、PR-3 では `requireBash4`・`bash3AllEnabled` とスクリプト固有の補助のみを削除する。
    -   `internal/pipeline/pipeline_test.go:556` の `TestFakesCarryBuildTag` は `testutil/` のファイル数を固定値（22 件）で検査し、`test_helpers*.go` の先頭行に `//go:build test` を要求する。本タスクでは新規 `testutil/` は作成しない。
    -   `internal/pipeline/pipeline_test.go:632` の `TestPackageReferenceListsPackages` は `cmd/`・`internal/` 配下のすべてのプロダクションパッケージが `docs/dev/conventions/package_reference.md` に 1 行ずつ載ることを要求する。そのため PR-1 で `cmd/decide`・`internal/decide`・`internal/planmarker` の 3 行を追加する必要がある（設計書 3.6.2 は `internal/` の 2 パッケージのみ記載しているが、`cmd/decide` も必要）。
-   **`chief` と計画書読み取り:**
    -   `internal/chief/task.go`（`fencedLines:193`、`ParseOldValues:284`、`locateField:365`、`readRequirement:438`、`progress:630`）、`internal/chief/routing.go:57`（`ParseRouting`）、`internal/chief/snapshot.go:381`（`ParseOldValues` 呼び出し）、`internal/chief/test_helpers.go:585`（`testOldValues` リテラル）が計画書・`_context.md` を扱う。
    -   `internal/chief/markers_parity_test.go:43`（`TestMarkerReadingMatchesDecisionScript`）は `high-review-decision.sh` と `chief` の読み取り区分を比較し、bash 4 を要求する（`:50-63`）。
    -   `internal/chief/test_helpers.go:32-39,63-65` の `testBash`（および `testTools` 内の `high-review-decision.sh` 専用ユーティリティ）は `markers_parity_test.go` だけが参照する。PR-3 で `markers_parity_test.go` を Go 同士に改めるときに `testBash` 等も削除しないと `golangci-lint` の `unused` が失敗する。`internal/chief/task.go`（`:23`・`:184`・`:273`・`:280`・`:332`・`:363`）のコメントも `high-review-decision.sh` を参照している。
-   **呼び出し元・文書・ADR の参照箇所（commit `7f287eb7`）:**
    -   呼び出し元 7 箇所: `.claude/commands/_lib/task-pr-handoff.md`（`:288`・`:405`）、`_lib/cross-check-review.md:138`、`_lib/high-review.md:202`、`runpr.md:602`、`fixpr.md:729`、`crosscheck.md:93`。
    -   スクリプト名の説明参照: `.claude/commands/_context.md`（`:97`・`:158`・`:170`・`:202`・`:222`・`:240`・`:243`）、`_lib/pr-review-escalation.md:64`、`_lib/local-cli-review.md:332`、`_lib/cross-check-review.md:217`、`_lib/high-review.md:52`、`fixpr.md`（`:693`・`:706`）、`crosscheck.md:29`、`runplan.md`（`:137`・`:173`・`:310`）、`CLAUDE.md`（`:255`・`:313`）。
    -   `bash 4` 要件の記述: `CLAUDE.md:978-983` に加え、`docs/dev/chief_architecture.md:403` にも「`jq` と bash 4 以上を要る」の記述がある。PR-3 で合わせて更新する。
    -   `Rule 6` の参照: `docs/dev/conventions/dev_tools.md:170` と `docs/dev/adr/0014-deterministic-checks-in-go.md:34` のみ（`internal/fixprguard/scope_test.go:100` の `Rule 6` は `fixprguard` の範囲規則であり別物）。
    -   ADR の参照箇所: `ADR-0014:34` と `ADR-0035:29`（食い違いの記述を PR-3 で削除）、`ADR-0013`（`:56`・`:61`）と `ADR-0050`（`:100`・`:102`・`:113`・`:116`・`:150`）のスクリプト名・`判定のスクリプト` 表記を PR-3 で編集上の訂正として改める（設計書 3.6.3）。
    -   `internal/ciskip/git_test.go:296` の `.claude/commands/_lib/review-records.sh` は非コードパスの例であり、設計書 3.7 のとおり変更しない。

### 1.2. 計画の際に決めたこと（2026-11-30）

設計書の決定を覆す項目はなく、既存コード調査で判明した実装上の細目を次のように決めた。いずれも主要決定に当たらないため、本計画 PR で ADR の作成・更新は行わない。

1.  `internal/godepstest` に非標準パッケージ一覧（または許可リスト一致検査）のメソッドを追加する。
    -   **理由:** 設計書 7.2 は `internal/godepstest` で `./cmd/decide` のリポジトリ内依存と起動スクリプトの取り出し一覧の一致を確かめると定めるが、現在の `Deps` は `Require`/`Forbid` のみを持つため。
    -   **ADR:** なし（テスト専用パッケージの補助メソッド追加）。
2.  `CLAUDE.md`「Go Idioms」への `internal/planmarker` 例外追加を PR-1 で行い、2 スクリプトの例外削除を PR-3 で行う。
    -   **理由:** PR-1 から `internal/planmarker` に日本語リテラルが入るため、PR-1 の時点で `CLAUDE.md` に例外を記載しておかないと `/runplan` のコミット前チェックや上位モデルのレビューで規則違反になるため。
    -   **ADR:** なし（ADR-0035 は要件 PR で更新済みで、例外一覧の段階的移行の順序のみ）。
3.  起動スクリプトのテストファイル名は `cmd/yt2column/decide_launcher_test.go` とし、PR-1 で `package_reference.md` に 3 パッケージ（`cmd/decide`・`internal/decide`・`internal/planmarker`）を追加する。
    -   **理由:** 設計書 3.7 のとおり `doc-guard` CI ジョブが実行する `cmd/yt2column` に置き、`TestPackageReferenceListsPackages` の検査を満たすため。
    -   **ADR:** なし（ファイル名選択と既存ガードへの適合）。
4.  PR-3 で `docs/dev/chief_architecture.md:403` の bash 4 要件と、`CLAUDE.md:255`・`crosscheck.md:29`・`fixpr.md:693`・`_context.md:222`・`ADR-0013:61`・`ADR-0050:100,113,116` の参照も、設計書 3.6.3 の対象（`ADR-0050:150` を含む）に加えて更新する。
    -   **理由:** 既存コード調査で、設計書（`c2348bc3` 時点）の列挙から漏れていた参照箇所（0131 PR-2 で追加された箇所を含む）を確認したため。
    -   **ADR:** なし（既存文書の追随と編集上の訂正）。
5.  PR-3 の `diff` 検証は、スクリプト撤去と残留確認（AC-01・AC-13・AC-17・AC-18）に一時スクリプト `_checks/check-migration-diff.sh` を用い、文書差分（AC-09・AC-12・AC-19〜AC-23）は記録付き diff 読み取りを用いる。
    -   **理由:** `.claude/commands/` 全体の残留参照と 3 スクリプト削除の確認は機械検査が簡潔であり、各規約・コマンド文書の限定差分は小規模で PR レビューでの直接確認が適切なため（`requirements_process.md` §4）。
    -   **ADR:** なし（検証手段の選択）。

### 1.3. 実装の際に決めたこと（2026-12-01）

PR-3 の実装で、次のことを人と決めた（`/runplan` のセッションで尋ね、答えを得た）。設計書 1.6 の決定 1〜3（テストのケースの削除、実行の名前の乱数、Antigravity のワークツリーでの昇格）も同じ日に決め、本計画のステップ 3-2・3-3 と §7 はそれに従う。

1.  **レビューの関門の一覧（`pr-review-escalation.md` の基準 4）に入れる判定のツールの範囲を、判定に効く部分に絞る。**
    -   **決めたこと:** 基準 4 の一覧は、`review-records` サブコマンド（`internal/decide`・`cmd/decide`、計画書の PR マーカーと進み具合のチェックボックスを読む `internal/planmarker`）、起動スクリプト、`_lib/decide-tool.md` とする。起動スクリプトが取り出す `go.mod`・`internal/cmdrunner`・`internal/tasknaming` は入れない。
    -   **理由:** スクリプトの名前を置き換えるだけでは、スクリプトが自分で持っていた計画書の読み取りが一覧から抜ける。一方、ほかのツールと共有するパッケージまで入れると、それらを変える後の PR がすべて手動の PR レビューの推奨になり、共有のレビューの枠を使う。
    -   **ADR:** なし（ADR-0013 の「判定のツールとその呼び方」の範囲の中）。

PR-4 の実装で、次のことを人と決めた（`/runplan` のセッションで尋ね、答えを得た）。

2.  **`chief` の `Requirement`・`RequirementReading` は、`planmarker` の型に置き換えず、`chief` の分類として残す。**
    -   **決めたこと:** ステップ 4-1 で置き換えるのは読み取りの型（古い値の表など）とし、`chief` がモデルの振り分けに使う 5 区分の `Requirement` と `RequirementReading` は残して、`planmarker.ReadRequirement` の `Reading` から作る（設計書 1.6 の決定 4）。
    -   **理由:** `Reading` は振り分けが使う 5 区分を持たず、型を置き換えると、場所から値なし・読めないへの写像を振り分けの側へ移す変更が広がるため。
    -   **ADR:** なし（`chief` の内部の型の形）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 起動スクリプト・共有の読み取り・`high-review`・`adr-candidates`（PR-1）

#### ステップ 1-1: `internal/planmarker` の実装とテスト（設計書 3.3）

**変更するファイル:** `internal/planmarker/planmarker.go`（新規）、`internal/planmarker/planmarker_test.go`（新規）、`CLAUDE.md`

-   [x] フェンス追跡の行分割（`Line`・`Lines`）、対象指定（`Target`・`ParseTarget`）、節と欄の探索（`Place`・`LocateField`）、古い値の表（`OldValues`・`ParseOldValues`）、実装モデル要件の読み取り（`Reading`・`ReadRequirement`）、PR 進み具合のチェックボックス行の読み取り（`Checkbox`・`ReadCheckbox`）を実装する（設計書 3.3.1・3.3.2）。標準ライブラリのみに依存させ、日本語リテラルは計画書照合用の定数に限定する。
-   [x] `CLAUDE.md`「Go Idioms」に `internal/planmarker` の日本語リテラル例外を追加する（2 スクリプトの記述は PR-3 で削除するまで残す）。
-   [x] 閉じないフェンス、CRLF・不正な UTF-8・64 KiB 超の長い行、古い値の表の重複・空白・他節の無視、`Place` の 4 区分、`ReadCheckbox` の全種別と印の状態を確かめる単体テストを書く（AC-11）。

**完了条件:** `go test -tags test -race ./internal/planmarker` が通る。

#### ステップ 1-2: `internal/decide` の共通基盤と `high-review`・`adr-candidates` の実装（設計書 3.2）

**変更するファイル:** `internal/decide/decide.go`（新規）、`internal/decide/git.go`（新規）、`internal/decide/harness_mapping.go`（新規）、`internal/decide/high_review.go`（新規）、`internal/decide/adr_candidates.go`（新規）、`internal/decide/decide_test.go`（新規）、`internal/decide/harness_mapping_test.go`（新規）、`internal/decide/high_review_test.go`（新規）、`internal/decide/adr_candidates_test.go`（新規）

-   [x] `Invocation`・`Run` とパッケージ内の番兵エラー（`errUsage`・`errGit`・`errContextDoc`・`errPlan`）を実装する（設計書 3.2.2・4.2）。`os.Environ` を読まず、`Invocation` の `Path`・`Home`・`TmpDir` と固定環境変数から git 子プロセス環境を組み、`cmdrunner.GitHardening` と `MaxOutput: 0` で実行する（設計書 3.2.3、AC-10・AC-11・AC-14）。
-   [x] 「Harness model mapping」の表の構文解析と厳格文法検査を `harness_mapping.go` に 1 か所で実装する（設計書 3.2.4）。
-   [x] `high-review` と `adr-candidates` を実装し、各ソース冒頭に既存スクリプトと同じ契約の注記を置く（設計書 3.2.1、決定 17）。`high-review` は `OriginMain` を使い `refs/remotes/origin/main` を読み直さない（決定 15）。`adr-candidates` は `tasknaming.ParseADRFile` と `GIT_ATTR_SOURCE`・`info/attributes` の守りを移し、可変パスの `os.ReadFile` には理由コメント付きの最小範囲 `//nolint:gosec` を付ける（設計書 3.2.3）。
-   [x] 単体テストで、未知サブコマンド（`--protocol` を含む。AC-06）の拒否、replace ref・graft 無視、`OriginMain` 固定、部分クローンでの `GIT_NO_LAZY_FETCH=1`（AC-04）、`.gitattributes`・`info/attributes`、不正 UTF-8・CR・64 KiB 超の行、git 終了コード 128 時の契約の失敗を確かめる（設計書 7.1）。

**完了条件:** `go test -tags test -race ./internal/decide` が通る。

#### ステップ 1-3: `cmd/decide`・起動スクリプト・一致テスト・起動テストの追加（設計書 3.1・3.7・7.1・7.2）

**変更するファイル:** `cmd/decide/main.go`（新規）、`.claude/commands/_lib/decide-launcher.sh`（新規）、`internal/godepstest/godepstest.go`、`internal/godepstest/godepstest_test.go`、`cmd/yt2column/decide_launcher_test.go`（新規）、`cmd/yt2column/high_review_decision_test.go`、`cmd/yt2column/adr_candidates_docs_test.go`、`internal/config/envaccess_test.go`、`docs/dev/conventions/package_reference.md`、本計画書

-   [x] `cmd/decide/main.go` を作成し、起動スクリプトからの内部引数（解決したコミット C）と `PATH`・`HOME`・`TMPDIR` を `decide.Run` に渡して終了する（設計書 3.2.2）。あわせて `internal/config/envaccess_test.go` の許可一覧に `cmd/decide/main.go`（`os.Getenv` 3 箇所）を追加する。
-   [x] `.claude/commands/_lib/decide-launcher.sh` を bash 3.2 互換で作成する（設計書 3.1）。`env -i` での再実行、引数と `--run <run-id>` の検証、`go` の有無確認（相対 `PATH` 解決を含む）、一時ディレクトリの作成前からの作業ツリー・`.git` 外検証、キャッシュの根（`${TMPDIR:-/tmp}/decide-launcher-cache-<uid>`）の検証・実行ディレクトリの更新・24 時間超過分の片付けを実装する。続けて `ls-tree --full-tree` と `cat-file blob` による取り出し（`GIT_NO_LAZY_FETCH=1`・空の `GIT_ALLOW_PROTOCOL=` を含む）、隔離環境（隔離 `HOME` の telemetry `mode=off` 事前配置を含む）での `go build`、`decide` の実行、終了コード `0`・`1`・`2`・`3` の正規化と全経路での後始末を実装する。
-   [x] `internal/godepstest` に非標準依存パッケージ一覧の厳密一致を検証できるメソッドと単体テストを追加する（§1.2 決定 1）。
-   [x] `cmd/yt2column/high_review_decision_test.go` と `cmd/yt2column/adr_candidates_docs_test.go` に、既存テスト表の各ケースでスクリプトと `decide.Run` の標準出力・終了コード区分の一致を確かめる検証を足す（AC-08）。
-   [x] `cmd/yt2column/decide_launcher_test.go` を作成し、設計書 7.2 の次の項目を実装する。
    -   本物の `decide` のビルドと実行、`godepstest` による取り出し一覧と依存・非 Go ファイル・`go.mod` `require` の検査。
    -   小さなモジュールによるツリー隔離（`info/attributes`・`core.attributesFile`・replace ref・作業ツリー変更）、作業ツリーと `PATH` の非汚染、作業ツリー・`.git` 内 `TMPDIR` の拒否。
    -   環境変数（`GOFLAGS`・`GOTOOLCHAIN`・`GOENV`・`GOCACHEPROG`・`GOWORK`・`GOCACHE`・`GIT_*`）・`go.work`・キャッシュの隔離と 24 時間超過キャッシュの片付け、部分クローンでのオフライン動作。
    -   終了コード `0/1/2/3`（`3` のときは標準出力が空）と `TERM` シグナル、bash 3.2 での実行、`internal/decide` に `Protocol` がなく `Makefile` に `install-decide` がないことの静的確認。
-   [x] `docs/dev/conventions/package_reference.md` に `cmd/decide`・`internal/decide`（Development Tools）と `internal/planmarker`（Shared Parts）の 3 行を追加する。
-   [x] 設計書 1.4 と同じ条件で `decide` 本体のビルド時間（初回空キャッシュ・2 回目以降キャッシュ共有）を実測し、§7「実地確認の記録」に記録する（設計書 7.5）。あわせて PR-1 の `CLAUDE.md` 差分を §7 の `Diff record (AC-22)` に記録する。

**完了条件:** `make test && make lint && make deadcode` が通る。手順の文書と既存 3 スクリプトは変更しない。

### PR-1 作成ポイント: launcher script, planmarker, and high-review / adr-candidates subcommands

**対象ステップ**: 1-1 / 1-2 / 1-3

**推奨タイトル**: `feat(0137): 起動スクリプトと判定のツール（high-review・adr-candidates）を追加`

**レビュー観点**: `decide-launcher.sh` の plumbing 取り出し・環境隔離・キャッシュの片付け・終了コード `0/1/2/3` / `internal/planmarker` と `internal/decide` のバイト列比較・`OriginMain` 固定・git 失敗時の契約エラー / 既存スクリプトとの出力・終了コード一致テストと `decide_launcher_test.go` の網羅性

**実装モデル要件**: high

**判定理由**: ステップ 1-2・1-3 が開発ツールの信頼の境界（plumbing 取り出し、環境・キャッシュ隔離、replace ref・graft・属性防御）を新設するセキュリティの関門に当たるステップに該当し、上位モデル未満では隔離漏れや終了コード正規化の誤り、bash 3.2 非互換を見落とすおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1244
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: `review-records`（PR-2）

#### ステップ 2-1: `internal/decide` の `review-records` 実装と一致テスト（設計書 3.2・7.1）

**変更するファイル:** `internal/decide/decide.go`、`internal/decide/git.go`、`internal/decide/review_records.go`（新規）、`internal/decide/review_records_test.go`（新規）、`internal/decide/testdata/markers_high_created.md`（新規）、`internal/planmarker/planmarker.go`、`internal/planmarker/planmarker_test.go`、`internal/planmarker/testdata/marker_headings.txt`（新規）、`cmd/yt2column/review_records_test.go`、`cmd/yt2column/test_helpers_gitfixture.go`、`cmd/yt2column/high_review_decision_test.go`、`cmd/yt2column/adr_candidates_docs_test.go`

-   [x] 実装開始時の `origin/main` の `.claude/commands/_lib/review-records.sh` の全モード・規則を確認し、設計書記載との差分があれば本計画に記録する（設計書 3.4）。
-   [x] `internal/decide/review_records.go` に `coverage`・`unreviewed`・`cross-check`・`fable`（別名）・`review-range` の 5 モードを実装し、冒頭に契約の注記を置く（設計書 3.2.1、決定 17）。`decide.Run` から振り分け、計画書のチェックボックスの印の照合に使う PR マーカーの見出しとチェックボックスのラベルは `internal/planmarker`（`IsMarkerHeading`・`CheckboxLabel`）から読み、`OriginMain` 固定・replace ref/graft 無視・バイト列比較・git 失敗時の契約エラー（`merge-base --is-ancestor` 終了コード 128 を含む）を守る（AC-10・AC-11・AC-14）。
-   [x] `internal/decide/review_records_test.go` に境界値・バイト列（不正 UTF-8・CR・64 KiB 超）・部分クローン `GIT_NO_LAZY_FETCH=1`・git 128 失敗・`OriginMain` 固定の単体テストを追加する（設計書 7.1）。
-   [x] `cmd/yt2column/review_records_test.go` の既存テスト表（`TestReviewRecordsCoverage`・`…Unreviewed`・`…Mode`・`…CrossCheck`・`…FableAlias`・`…ReviewRange`・`TestCrossCheckKindTable`）の各ケースで、`review-records.sh` と `decide.Run` の標準出力・終了コード区分の一致を確かめる検証を足す（AC-08）。`decide.Run` を走らせる補助は `cmd/yt2column/test_helpers_gitfixture.go` に 1 つにまとめ、PR-1 の `high_review_decision_test.go`・`adr_candidates_docs_test.go` もそれを使う。

**完了条件:** `make test && make lint && make deadcode` が通る。手順の文書と既存 3 スクリプトは変更しない。

### PR-2 作成ポイント: review-records subcommand and parity tests

**対象ステップ**: 2-1

**推奨タイトル**: `feat(0137): 判定のツールに review-records サブコマンドを追加`

**レビュー観点**: `coverage`・`unreviewed`・`cross-check`・`fable`・`review-range` 全 5 モードの契約一致 / `merge-base --is-ancestor` 終了コード 128 等の git 失敗時の契約の失敗としての扱い / `TestReviewRecords*`・`TestCrossCheckKindTable` のスクリプト一致テスト

**実装モデル要件**: high

**判定理由**: ステップ 2-1 がローカルの CLI レビューとクロスチェックの部分レビューの有効性の判定を Go へ移植するセキュリティの関門に当たるステップに該当し、上位モデル未満ではマージコミットの境界や記録の行の読み取り・git 失敗区分の細部で誤判定を生むおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1246
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 呼び出し元の切り替え・スクリプト削除・規則と文書の更新（PR-3）

#### ステップ 3-1: PR-3 開始前の事前確認（設計書 3.4・7.5、決定 19）

**変更するファイル:** 本計画書（実地確認の記録のみ）

-   [x] PR-1 マージ後・PR-3 の `/runplan` 開始前に、利用者が 2 ハーネス（Antigravity の標準サンドボックスとサンドボックス有効の Claude Code）で `origin/main` の起動スクリプトを手動実行した結果が、§7「実地確認の記録」に揃っていることを確認する（`自動送信: hold` の前提）。いずれかが未実施または失敗の場合は PR-3 を始めず人に尋ねる（決定 19）。
-   [x] PR-3 の基点の `origin/main` で 3 つのスクリプト・呼び出し元・テスト入力を再確認する。PR-1・PR-2 の実装と差分がある場合は、PR-3 の中で `decide` を変えず（AC-16）PR-3 を止めて人に尋ね、計画の変更として先行する同期 PR を先に `main` にマージするかを決める（設計書 3.4）。基点 `5d784a7d` で確かめた結果、3 つのスクリプトとスクリプトを走らせる 4 つのテストのファイルは、PR-1 の基点 `96a8863a` の後には本タスクの PR-1・PR-2 でしか変わっておらず、スクリプトは変わっていない。呼び出し元の文書の変更は、タスク 0139（#1243）の `make doc-guard` の 2 行だけで、判定の呼び出しには及ばない。

**完了条件:** 2 ハーネスのサンドボックス検証が通り、基点スクリプトとの差分がないことが確認されている。

#### ステップ 3-2: テスト移行とスクリプトテストの単独削除コミット（3 スクリプト削除の前）（設計書 3.7・7.4）

**変更するファイル:** `cmd/yt2column/review_records_test.go`、`cmd/yt2column/high_review_decision_test.go`、`cmd/yt2column/adr_candidates_docs_test.go`、`cmd/yt2column/harness_mapping_cases_test.go`（削除）、`internal/decide/harness_mapping_test.go`、`cmd/yt2column/test_helpers_bash.go`、`internal/chief/markers_parity_test.go`、`internal/chief/test_helpers.go`、`internal/chief/task.go`

-   [x] 3 つのシェルスクリプトが残っている状態で、`cmd/yt2column/harness_mapping_cases_test.go` の表テストケースを `internal/decide/harness_mapping_test.go` へ移し、`internal/chief/markers_parity_test.go` の比較対象を `internal/planmarker.ReadRequirement` へ改め、テストの名前を `TestMarkerReadingMatchesDecisionTool` に改める（bash 4 検査を除去）。あわせて `internal/chief/test_helpers.go` から不要になる `testBash` と `testTools` 内の未使用ユーティリティを削除し、`internal/chief/test_helpers.go:32` と `internal/chief/task.go` のコメントを `internal/planmarker` 参照に改めてコミットする（設計書 3.7）。
-   [x] **単独のテスト削除コミット:** 上のコミットを親（`BASE` で全テスト通過）として、3 つのテスト（`review_records_test.go`（`TestCrossCheckKindTable` を含む）・`high_review_decision_test.go`・`adr_candidates_docs_test.go`）のスクリプト実行側、`cmd/yt2column/test_helpers_bash.go` の `requireBash4`・`bash3AllEnabled` とスクリプト固有補助、および `cmd/yt2column/harness_mapping_cases_test.go` を単独コミットで削除する。続けて `make coverage-compare BASE=<親のコミット>` を実行し、結果をコミットメッセージと PR 説明に記録する（設計書 7.4）。

**完了条件:** `make coverage-compare` でカバレッジ低下がなく、`make test && make lint && make deadcode` が通る。

#### ステップ 3-3: 呼び出し元の切り替え・3 スクリプト削除・文書ガード更新（設計書 3.5・3.2.1・7.3、AC-01・AC-09・AC-15・AC-17）

**変更するファイル:** `.claude/commands/_lib/decide-tool.md`（新規）、`.claude/commands/_lib/task-pr-handoff.md`、`.claude/commands/_lib/cross-check-review.md`、`.claude/commands/_lib/high-review.md`、`.claude/commands/runpr.md`、`.claude/commands/fixpr.md`、`.claude/commands/crosscheck.md`、`.claude/commands/_context.md`、`.claude/commands/_lib/pr-review-escalation.md`、`.claude/commands/_lib/local-cli-review.md`、`.claude/commands/runplan.md`、`.claude/commands/_lib/review-records.sh`（削除）、`.claude/commands/_lib/high-review-decision.sh`（削除）、`.claude/commands/_lib/adr-correction-candidates.sh`（削除）、`cmd/yt2column/review_records_test.go`、`cmd/yt2column/high_review_decision_test.go`、`cmd/yt2column/adr_candidates_docs_test.go`

-   [x] `.claude/commands/_lib/decide-tool.md` を作成し、3 行の呼び出し形、`--run <command-run>` の命名と 1 回のコマンド実行内での共有規則、終了コード `3` の停止規則と 4 つの理由（`no-go`・`temp-dir`・`exec`・`go-build`）の対処を記載する（設計書 3.5.1・3.5.2）。
-   [x] 7 つの呼び出し元（`task-pr-handoff.md` 2 箇所、`cross-check-review.md`、`high-review.md`、`runpr.md`、`fixpr.md`、`crosscheck.md`）を設計書 3.5.1・3.5.2 のとおり切り替える（差分は AC-09 の 4 種類に限り、`fixpr.md` には `--no-replace-objects` を足す）。
-   [x] `_context.md`（`:97`・`:158`・`:170`・`:202`・`:222`・`:240`・`:243`）・`pr-review-escalation.md:64`・`local-cli-review.md:332`・`runplan.md`（`:137`・`:173`・`:310`）・`cross-check-review.md:217`・`high-review.md:52`・`fixpr.md`（`:693`・`:706`）・`crosscheck.md:29` のスクリプト名・契約注記の参照先を `decide` サブコマンドと `internal/decide` ソースへ改める（設計書 3.2.1・3.8、§1.2 決定 4）。
-   [x] `.claude/commands/_lib/review-records.sh` を削除する。
-   [x] `.claude/commands/_lib/high-review-decision.sh` を削除する。
-   [x] `.claude/commands/_lib/adr-correction-candidates.sh` を削除する。
-   [x] 同じコミット（または緑を保つ一体の変更）で、`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite` を、3 行の起動スクリプト呼び出し形（`--run <command-run>` 含む）、`_lib/decide-tool.md` 参照、終了コード `3` と 4 理由の対処、`/fixpr` の `--no-replace-objects` を検証する形に改める（設計書 7.3）。

**完了条件:** `make test && make lint && make deadcode` が通り、macOS の `/bin/bash`（3.2）のみが `PATH` にある環境でも `make test` が通る（AC-21）。

#### ステップ 3-4: 規則・文書・ADR の更新と `diff` 検証（設計書 3.6、AC-18〜AC-23）

**変更するファイル:** `docs/dev/conventions/dev_tools.md`、`CLAUDE.md`、`AGENTS.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/translation_glossary.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/chief_architecture.md`、`docs/dev/adr/0014-deterministic-checks-in-go.md`、`docs/dev/adr/0035-language-policy.md`、`docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0050-fable-partial-review.md`、`docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh`（新規）、本計画書

-   [x] `docs/dev/conventions/dev_tools.md` を更新する：「Kinds of tools」に main ビルド型ツールを追加、Rule 4 に契約変更の例外と契約一覧を追加、Rule 5 に「Main-built tools」を追加し「Cloud sessions」の範囲を限定、Rule 6 を削除（設計書 3.6.1、AC-19）。
-   [x] 次の規約・文書を更新する（設計書 3.6.2、§1.2 決定 4、AC-19・AC-21〜AC-23）。
    -   `CLAUDE.md`（Tool Execution Safety、Development Notes の bash 4 要件撤去、Go Idioms の 2 スクリプト削除と `chief` 項目の `internal/planmarker` 参照への更新、Declare, don't infer 例外追加、`:255`・`:313` の参照更新）。
    -   `AGENTS.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/translation_glossary.md`、`docs/dev/chief_architecture.md:403`。
    -   `docs/dev/conventions/package_reference.md`（`cmd/decide`・`internal/decide` の行を `dev_tools.md` の main ビルド型ツール節へリンク）。
-   [x] `ADR-0014:34` と `ADR-0035:29` の食い違い記述を削除する（AC-20）。`ADR-0013`（`:56`・`:61`）と `ADR-0050`（`:100`・`:102`・`:113`・`:116`。`:150` は採らなかった案の当時の理由なので残す）のスクリプト名を編集上の訂正として `decide` / 判定のツールに改め、コミットメッセージに `Editorial correction:` 行を、PR-3 の説明に `**編集上の訂正（PR の作成、YYYY-MM-DD）:**` 段落を記録する（設計書 3.6.3、`requirements_process.md` §0）。
-   [x] `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` を作成し、壊し確認と実行結果を §7 の一時スクリプト記録に記録する。あわせて AC-09・AC-19〜AC-23 の記録付き diff 読み取りを §7 に記録する。
-   [x] PR-3 の説明に、古いブランチの対処（`origin/main` を取り込む、AC-18）、`main` の `decide` が壊れたときの復旧手順（決定 18）、要件書 4.2 の注記読み替え（決定 17）を記載し、PR-3 の `/runplan` 通し実行を §7「実地確認の記録」に残す（AC-16）。

**完了条件:** `make test && make lint && make deadcode` が通り、§7 の一時スクリプト記録と diff 記録が揃っている。

### PR-3 作成ポイント: switch callers, remove decision scripts, and update conventions

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `refactor(0137): 呼び出し元を判定のツールへ切り替え、判定のスクリプトを撤去し規則を更新`

**レビュー観点**: 3 スクリプト削除前の単独テスト削除コミットと `make coverage-compare` 結果 / 呼び出し元 7 箇所の差分限定（AC-09）と終了コード `3` の停止規則 / `dev_tools.md`・`CLAUDE.md`・`AGENTS.md`・ADR・ガードテストの整合と `_checks/check-migration-diff.sh` 結果

**実装モデル要件**: high

**判定理由**: ステップ 3-2〜3-4 がテスト削除とカバレッジ比較・7 呼び出し元の切り替え・3 スクリプト撤去・信頼の境界規則の同時改定（移行とセキュリティの関門に当たるステップ）に該当し、上位モデル未満ではコミット順序の破綻や呼び出し元・規則の取りこぼしを起こすおそれがあるため

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1251
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: `chief` の切り替え（PR-4）

#### ステップ 4-1: `internal/chief` の計画書読み取りを `internal/planmarker` へ切り替え（設計書 3.3.3・3.7）

**変更するファイル:** `internal/chief/task.go`、`internal/chief/routing.go`、`internal/chief/snapshot.go`、`internal/chief/task_test.go`、`internal/chief/test_helpers.go`、`internal/chief/markers_parity_test.go`、`cmd/chief/docs_test.go`、`internal/planmarker/planmarker.go`・`planmarker_test.go`・`testdata/marker_headings.txt`（`LooksLikeMarkerHeading` の追加）、`.claude/commands/_context.md`、`docs/dev/conventions/package_reference.md`、`CLAUDE.md`

-   [x] `internal/chief/task.go` と `internal/chief/routing.go` のフェンス行読み取り・古い値の表・節と欄の探索・PR マーカーの見出しの判定・実装モデル要件読み取り・チェックボックス判定を `internal/planmarker` 呼び出しに置き換え、`snapshot.go` と `test_helpers.go`（`testOldValues`）を `planmarker.OldValues` に合わせる（設計書 3.3.1）。`chief` の `Requirement`・`RequirementReading` はモデルの振り分けに使う分類として残し、`planmarker.ReadRequirement` の `Reading` から作る（§1.3 の決定 2）。`chief` から `作成ポイント` のリテラルを除くため、見出しが PR マーカーの見出しに見えるかの判定を `planmarker.LooksLikeMarkerHeading` として公開する。既存の `chief` テストが通らない食い違いが出た場合は止めて人に尋ねる（決定 4）。
-   [x] `CLAUDE.md` の「Go Idioms」における `internal/chief/task.go` の日本語リテラル例外を、`chief` に残るリテラルのみに狭める（設計書 3.3.3、AC-22）。

**完了条件:** `go test -tags test -race ./internal/chief ./cmd/chief` が通る。`chief` のプロトコル番号は変更しない。

#### ステップ 4-2: 一致テストの単独削除コミットと `chief` 再インストール案内（設計書 7.4・3.3.3）

**変更するファイル:** `internal/chief/markers_parity_test.go`（削除）、本計画書（AC-22 の diff 記録）

-   [x] **単独のテスト削除コミット:** `internal/chief/markers_parity_test.go`（PR-3 で `TestMarkerReadingMatchesDecisionScript` から改名した `TestMarkerReadingMatchesDecisionTool`）を単独コミットで削除し、`make coverage-compare BASE=<親のコミット>` の結果をコミットメッセージと PR 説明に記録する（設計書 7.4）。
-   [x] PR-4 の AC-22 に関する `CLAUDE.md` の記録付き diff 読み取りを §7 に追記する。
-   [x] マージ後の案内として、利用者に `make install-chief` の再実行を依頼する旨を PR 説明と最終報告に記載する（設計書 3.3.3）。

**完了条件:** `make test && make lint && make deadcode` が通る。

### PR-4 作成ポイント: share planmarker in chief and remove parity test

**対象ステップ**: 4-1 / 4-2

**推奨タイトル**: `refactor(0137): chief の計画書読み取りを internal/planmarker へ切り替え`

**レビュー観点**: `internal/chief` の読み取り置き換えで既存テストと振る舞いが変わらないこと / プロトコル番号を変更しないこと / `markers_parity_test.go` 単独削除コミットの `make coverage-compare` 結果と `CLAUDE.md` 例外縮小

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-1・4-2 が `chief` のモデル振り分けと `**自動送信**`（`hold` の関門）を読む実装を置き換えたうえで唯一の一致テストを削除する段階的移行の最終段に当たり、上位モデル未満では `PlaceAbsent`/`PlaceNoSection` の写像を誤って `hold` を `auto` と読み違えるおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1259
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

1.  **M1（PR-1 マージ完了）:** `internal/planmarker`・`internal/decide`（`high-review`・`adr-candidates`）・`cmd/decide`・起動スクリプト `.claude/commands/_lib/decide-launcher.sh` が `main` に入り、スクリプトとの一致テストと起動テストが通る。ビルド時間の実測が完了している。
2.  **M2（PR-2 マージ完了）:** `review-records` の全 5 モードが `main` に入り、スクリプトとの一致テストが通る。
3.  **M3（PR-3 マージ完了）:** サンドボックス検証を経て、全呼び出し元が起動スクリプト経由へ切り替わり、3 つのスクリプトと Rule 6・bash 4 要件が撤去され、規則・ADR・ガードテストが整合する。
4.  **M4（PR-4 マージ完了）:** `internal/chief` が `internal/planmarker` を共有し、一致テストが撤去される。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 | `internal/planmarker`、`internal/decide`（`high-review`・`adr-candidates`）、`cmd/decide`、起動スクリプト、一致テスト・起動テスト、`godepstest` 拡張、`package_reference.md`、`CLAUDE.md` 例外追加 | high | auto |
| PR-2 | 2-1 | `internal/decide` の `review-records`（全 5 モード）と一致テスト | high | auto |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 | サンドボックス実地検証の確認、テスト移行とスクリプトテスト単独削除、呼び出し元 7 箇所の切り替え、`_lib/decide-tool.md` 追加、3 スクリプト削除、`*CallSite` ガード更新、規則・文書・ADR 更新（サンドボックス手動検証を挟むため `hold`） | high | hold |
| PR-4 | 4-1 / 4-2 | `internal/chief` の `internal/planmarker` 切り替え、`CLAUDE.md` 例外縮小、`markers_parity_test.go` 単独削除 | standard+high-review | auto |

## 4. テスト戦略 (Test Strategy)

-   **単体テストと契約一致テスト（PR-1・PR-2 → PR-3）:** `internal/planmarker/*_test.go` と `internal/decide/*_test.go` で仕様境界（バイト列・不正 UTF-8・CR・64 KiB 超・replace ref/graft 無視・`OriginMain` 固定・部分クローン `GIT_NO_LAZY_FETCH=1`・git 128 失敗・表文法・`--protocol` 拒否）を単体テストする。テスト用の日本語計画書は `testdata/` に置き、`internal/decide/*_test.go` に日本語リテラルを書かない。PR-1・PR-2 では既存の 3 つのテスト表（`TestCrossCheckKindTable` を含む）でスクリプトと `decide.Run` の出力・終了コード区分の一致を確かめ、PR-3 でスクリプト側を除いた後も全ケースを `decide.Run` テストとして維持する（設計書 7.1）。
-   **起動スクリプトのテスト（PR-1）:** `cmd/yt2column/decide_launcher_test.go` に置き、`doc-guard` CI ジョブと `make test` の両方で実行する（設計書 3.7・7.2）。全サブテストで `TMPDIR` を `t.TempDir()` に隔離して実キャッシュの汚染と並列競合を防ぎ、`TERM` シグナル試験で起動した子プロセスは `t.Cleanup`/`defer` で確実に回収する。`exec.Command` を直接呼ぶ箇所には最小範囲の `//nolint:gosec` と理由コメントを付ける。
-   **文書ガードテスト（PR-3）:** 3 つの `*CallSite` テストを起動スクリプトの 3 行形・`_lib/decide-tool.md` 参照・終了コード `3` と 4 理由対処・`/fixpr` の `--no-replace-objects` 検査へ更新する（設計書 7.3）。散文の検証は文書テストに書かず、PR-3 の `diff` 記録とレビューで行う（`CLAUDE.md`「Document tests」）。
-   **テストヘルパー構成（`docs/dev/conventions/test_organization.md` 準拠）:** 新規の `testutil/` パッケージは作らない。`cmd/yt2column/test_helpers_bash.go` と `test_helpers_gitfixture.go` を再利用し、PR-3 では `requireBash4`・`bash3AllEnabled` とスクリプト固有補助のみを削る。各パッケージ内で補助が必要な場合は `//go:build test` 付きの `test_helpers.go` を置く。
-   **テスト削除のカバレッジ比較（PR-3・PR-4）:** 3 スクリプト削除より前（親コミットで全テストが通る状態）に削除コミットを単独で作り、`make coverage-compare BASE=<親のコミット>` で Go 関数のカバレッジ低下がないことを確認し、出力全文をコミットメッセージと PR 説明に残す（設計書 7.4）。
-   **実地の確かめ（PR-1・PR-3 前）:** PR-1 で `decide` のビルド時間を実測し、PR-1 マージ後に Antigravity と Claude Code のサンドボックス内で起動スクリプトを手動実行して結果を §7 に記録する（設計書 7.5）。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| サンドボックス内で `go build` またはビルド済みバイナリの実行が拒否される | PR-3 切り替え後に手順が止まる | PR-1 マージ後・PR-3 開始前に Antigravity と Claude Code のサンドボックスで手動検証する。失敗時は PR-3 を始めず人に尋ねる（決定 19） |
| PR-1〜PR-3 の間に `origin/main` の 3 スクリプトが他タスクで更新される | `decide` とスクリプトの契約がずれる | PR-2 開始時と PR-3 開始前に `origin/main` のスクリプト・呼び出し元・テスト入力を再確認し、PR-3 前に差分が見つかった場合は PR-3 を止めて人に尋ね、計画の変更として先行する同期 PR を先に `main` へマージするかを決める（AC-16、設計書 3.4） |
| `internal/chief` と `internal/planmarker` の計画書読み取りに微差がある | PR-4 で `chief` のテストが失敗する | `planmarker` はスクリプト契約に合わせ、PR-4 で食い違いが出たら止めて人に尋ねる（決定 4） |
| macOS の `/bin/bash`（3.2）で起動スクリプトが bash 4 構文を踏む | macOS 環境で判定がすべて失敗する | `decide-launcher.sh` を bash 3.2 互換で書き、`decide_launcher_test.go` で `/bin/bash` でも実行して検証する |

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3）
-   [x] PR-2 マージ済み（対象ステップ: 2-1）
-   [x] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4）
-   [x] PR-4 マージ済み（対象ステップ: 4-1 / 4-2）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 種別 | 検証箇所・方法 | 対象フェーズ |
|---|---|---|---|
| AC-01 | `test` / `diff` | `cmd/yt2column/high_review_decision_test.go::TestHighReviewDecision`・`adr_candidates_docs_test.go::TestADRCorrectionCandidates`・`review_records_test.go::TestReviewRecords*`・`TestCrossCheckKindTable`（全モード実行）；`docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` と下の一時スクリプト記録（手順にスクリプト実行が残らないこと） | 1, 2, 3 |
| AC-02 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherTreeIsolation`（解決コミットのみ取り出し、replace ref・graft・`info/attributes`・`core.attributesFile`・作業ツリー変更の影響を受けないこと）；`cmd/yt2column/adr_candidates_docs_test.go::TestADRCorrectionCandidatesCallSite`（`/fixpr` の ref 再確認維持と `--no-replace-objects`） | 1, 3 |
| AC-03 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherNoWorktreeOrPathWrite`（作業ツリー非変更、`GOPATH/bin` 非配置、作業ツリー・`.git` 内 `TMPDIR` 拒否） | 1 |
| AC-04 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherOfflineAndStdlibOnly`・`internal/decide/high_review_test.go`・`review_records_test.go`（部分クローン `GIT_NO_LAZY_FETCH=1`、`GOPROXY=off`・`GOTOOLCHAIN=local`・`HOME` 隔離、`go.mod` `require` なし） | 1, 2 |
| AC-05 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherEnvAndCacheIsolation`（呼び出し元環境変数（`GOENV`・`GOCACHEPROG` 含む）と `go.work` 隔離、実行ごとキャッシュ共有、一時ディレクトリ後始末、24 時間超過キャッシュの片付け） | 1 |
| AC-06 | `test` / `static` / `manual` | `internal/decide/decide_test.go::TestRunRejectsProtocolFlag`（`--protocol` 引数の拒否）；`cmd/yt2column/decide_launcher_test.go::TestDecideHasNoProtocolOrInstallTarget`（`internal/decide` に `Protocol` 定数がなく、`Makefile` に `install-decide` がないこと）；PR-3 の `dev_tools.md` レビュー | 1, 3 |
| AC-07 | `test` | `cmd/yt2column/high_review_decision_test.go::TestHighReviewDecision`・`adr_candidates_docs_test.go::TestADRCorrectionCandidates`・`review_records_test.go::TestReviewRecords*`（全モードの引数・出力・終了コード契約） | 1, 2, 3 |
| AC-08 | `test` | PR-1・PR-2 の `cmd/yt2column/high_review_decision_test.go::TestHighReviewDecision`・`adr_candidates_docs_test.go::TestADRCorrectionCandidates`・`review_records_test.go::TestReviewRecords*`・`TestCrossCheckKindTable` 内のスクリプトと `decide.Run` の一致検査 | 1, 2 |
| AC-09 | `diff` | 下の `Diff record (AC-09)`（呼び出し元 6 文書の差分が 4 種類に限られること） | 3 |
| AC-10 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherEnvAndCacheIsolation`（`GIT_*` 環境変数隔離）；`internal/decide/high_review_test.go`・`adr_candidates_test.go`・`review_records_test.go`（replace ref・graft・`.gitattributes`・`info/attributes`・`OriginMain` 固定。`review-records` の replace ref・graft は `cmd/yt2column/review_records_test.go` のスクリプトとの一致の表が確かめる） | 1, 2 |
| AC-11 | `test` | `internal/planmarker/planmarker_test.go`・`internal/decide/high_review_test.go`・`adr_candidates_test.go`・`review_records_test.go`（不正 UTF-8・CR 行末・64 KiB 超の長い行のバイト列比較） | 1, 2 |
| AC-12 | `test` / `diff` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherExitCodes`（起動/実行失敗・パニック・シグナルの終了コード `2` 正規化）；下の `Diff record (AC-09)` と PR-3 レビュー（呼び出し元での安全側の判定と標準エラー報告の維持） | 1, 3 |
| AC-13 | `diff` / `manual` | `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` と下の `Diff record (AC-09)`（作業ツリー代替実行やスクリプト残留がないこと）；PR-3 の `dev_tools.md` レビュー | 3 |
| AC-14 | `test` | `internal/decide/high_review_test.go`・`adr_candidates_test.go`・`review_records_test.go`（git 終了コード 128 時に判定値へ流用せず契約の失敗で終えること） | 1, 2 |
| AC-15 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherExitCodes`（`no-go`・`temp-dir`・`go-build`・`exec` の終了コード `3`・空標準出力・標準エラー 1 行目）；3 つの `*CallSite` テスト（各呼び出し元の 3 行と `_lib/decide-tool.md` の参照）と `review_records_test.go::TestDecideToolCallForm`（`_lib/decide-tool.md` の 4 理由の対処が起動スクリプトの理由と一致すること）；呼び出し元の終了コード `3` での停止の文は `Diff record (AC-09)` と PR-3 レビュー | 1, 3 |
| AC-16 | `test` / `manual` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherRealDecide`（起動スクリプトがコミットから本物の `decide` をビルド・実行すること）；下の「実地確認の記録」で PR-1・PR-2 のマージ後に PR-3 の `/runplan` が `origin/main` のツールで判定した記録を確認 | 1, 2, 3 |
| AC-17 | `diff` | `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` と下の一時スクリプト記録（3 スクリプト削除と判定を行うシェルスクリプトの残留なし；補助として `cmd/yt2column/docpaths_test.go::TestInstructionDocPaths` でリンク切れがないことを確認） | 3 |
| AC-18 | `diff` / `manual` | `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh`（`deleted-scripts-diff` により旧手順の取り出しが失敗すること）；PR-3 説明と ADR-0014 の古いブランチ対処記述のレビュー | 3 |
| AC-19 | `diff` / `manual` | 下の `Diff record (AC-19)`（`dev_tools.md`・`CLAUDE.md`・`AGENTS.md`・`harness-antigravity.md`・`translation_glossary.md` の差分限定）；PR-3 の文書レビュー | 3 |
| AC-20 | `diff` | 下の `Diff record (AC-20)`（`ADR-0014`・`ADR-0035` から食い違い記述が除かれたこと） | 3 |
| AC-21 | `test` / `diff` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherBash32` と PR-3 後の `make test`（bash 3.2 環境での実行）；下の `Diff record (AC-21)`（`CLAUDE.md`・`chief_architecture.md` の bash 4 要件撤去） | 1, 3 |
| AC-22 | `diff` / `manual` | 下の `Diff record (AC-22)`（PR-1・PR-3・PR-4 の `CLAUDE.md`「Go Idioms」差分）；日本語リテラルが `internal/planmarker` と `chief` 固有分に限られることのレビュー | 1, 3, 4 |
| AC-23 | `diff` / `manual` | 下の `Diff record (AC-23)`（`CLAUDE.md`「Declare, don't infer」例外の差分）；範囲・理由・境界のレビュー | 3 |
| AC-24 | `manual` | commit `7f287eb7` で `rg -n "PR を作成した|PR がマージされた|### PR-" docs/tasks/0131_cross_check_light_role/03_implementation_plan.md` を実行し、PR-1（#1226）・PR-2（#1235）がともに `[x] PR がマージされた` であることを確認済み（出力は下の「実地確認の記録」に記載）。PR-1 開始時に基点が 0131 マージ後であることを再確認 | 1 |

### 一時スクリプト記録（`docs/tasks/0137_decision_script_language/_checks/`）

-   **Script:** `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` — `<merge-base>` と `<compared-commit>` の 2 コミットを受け取り、PR-3 における 3 つの判定のスクリプトの削除差分と、`.claude/commands/` 配下にスクリプト取り出し・実行手順が残っていないことを検証する（AC-01・AC-13・AC-17・AC-18）。
-   **Checks:**
    -   `deleted-scripts-diff`: `<merge-base>` に存在した `.claude/commands/_lib/` の 3 つの判定のスクリプトが `<merge-base>..<compared-commit>` の差分で削除され、`<compared-commit>` に残っていないこと。
    -   `no-residual-script-calls`: `<compared-commit>` の `.claude/commands/` 配下に 3 つのスクリプト名を取り出す・実行する記述が残っていないこと。
    -   `no-other-decision-shell`: `<compared-commit>` の `.claude/commands/_lib/` 配下のシェルスクリプトが `decide-launcher.sh` のみであること。
    -   各チェックが対象を少なくとも 1 箇所壊したときに失敗することを、`/runplan` の壊し確認で確かめる。
-   **Planned runs:** PR-3 の実装完了後・PR 作成前に `/runplan` が実行し、比較した両コミット ID（`<merge-base>`・`<compared-commit>`）と出力全文を下の Run record に記す（AC-01・AC-13・AC-17・AC-18 の検証行はこの記録を参照する）。
-   **Breakage record:** 確かめた内容: `d0938230`（`docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh`。`e8eaf4ca` の後、`d19347a9` で `no-residual-script-calls` が `git grep` の失敗を一致なしと読まないようにし、`d0938230` で作業ツリーの最上位から走るようにしたので、壊し確認をすべてやり直した）。壊した比べるコミットは、`HEAD` のツリーを一時的なインデックス（`GIT_INDEX_FILE`）に読んで 1 か所を変え、`git commit-tree` で作ったもので、作業ツリーとブランチは変えていない。各確かめの壊し方と結果:
    -   `deleted-scripts-diff`: 比べるコミットに、基点の `.claude/commands/_lib/high-review-decision.sh` を戻した。`FAIL deleted-scripts-diff: the diff does not delete .claude/commands/_lib/high-review-decision.sh`、`exit 1`（ほかの 2 つの確かめも失敗）。
    -   `no-residual-script-calls`（作業ツリーの名前の一致）: 比べるコミットに、`git show X:.claude/commands/_lib/review-records.sh > s` の 1 行だけの `.claude/commands/_lib/note.md` を足し、`internal/decide` から走らせた。`FAIL no-residual-script-calls: review-records.sh is named: …note.md:1:…`、`exit 1`（ほかの 2 つは `PASS`）。
    -   `no-residual-script-calls`（`git grep` の失敗）: `grep` のときだけ終了コード `2` で終わる `git` の包みを `PATH` の先頭に置き、比べるコミットを `HEAD` にして走らせた。`FAIL no-residual-script-calls: git grep for adr-correction-candidates.sh failed with exit status 2`、`exit 1`（ほかの 2 つは `PASS`）。
    -   `no-other-decision-shell`: 比べるコミットに、`#!/bin/sh` の 1 行だけの `.claude/commands/_lib/state-check.sh` を足した。`FAIL no-other-decision-shell: the shell scripts are: .claude/commands/_lib/decide-launcher.sh .claude/commands/_lib/state-check.sh`、`exit 1`（ほかの 2 つは `PASS`）。
-   **Run record:** 予定する実行（PR を作る前）: スクリプト `d0938230`、`<merge-base>` = `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`、`<compared-commit>` = `1088667b7d745688c479418a04c7a8329d3e8122`（PR-3 のチェックポイントの印のコミット）、`exit 0`（`e8eaf4ca` での実行はスクリプトの変更の前なので数えない。`11f937c2` での実行の後に手順の文書が変わったので、走らせ直した）。出力の全文:

    ```text
    merge-base 5d784a7ddb81f2d5446399e7402f09c4ebc21f4e
    compared   1088667b7d745688c479418a04c7a8329d3e8122
    PASS deleted-scripts-diff
    PASS no-residual-script-calls
    PASS no-other-decision-shell
    ```

### Diff records（PR-1・PR-3・PR-4 で `/runplan` が記入）

Diff record (AC-09):

-   Compared paths: `.claude/commands/_lib/task-pr-handoff.md` `.claude/commands/_lib/cross-check-review.md` `.claude/commands/_lib/high-review.md` `.claude/commands/runpr.md` `.claude/commands/fixpr.md` `.claude/commands/crosscheck.md`
-   Merge-base: `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`
-   Compared commit: `1088667b7d745688c479418a04c7a8329d3e8122`

Path diff:

````text
diff --git a/.claude/commands/_lib/cross-check-review.md b/.claude/commands/_lib/cross-check-review.md
index ef80ad3ea8f0149e955ed8a85d2a6d8dbc88e306..750da73c82cd9ab7053c656bff8c19316d791692 100644
--- a/.claude/commands/_lib/cross-check-review.md
+++ b/.claude/commands/_lib/cross-check-review.md
@@ -74,7 +74,7 @@ run no validity decision, write no record, and stop the calling command,
 reporting the value; never read it as either side.

 Every entry looks COMMAND up in this table first, before the validity
-decision, so a COMMAND outside it never reaches the script.
+decision, so a COMMAND outside it never reaches the decision tool.

 In this file, "the PR kind's role" is the Role of COMMAND's row, and "the
 PR kind's role row" is this harness's row of `_context.md`, "Harness model
@@ -127,20 +127,21 @@ state check" finds one after the fact and stops.
 ## The validity decision

 The launch, checkpoint, and pre-push entries decide whether the branch has a
-valid record. `git fetch origin main` first. Run `origin/main`'s copy of the
-review records script, never the work tree's, so a change on the branch under
-review cannot change the decision. Run these three lines as separate commands,
-writing the script to a new file in the scratchpad (`<records-script>`),
-outside the work tree:
+valid record. `git fetch origin main` first. Run the decision tool through
+`origin/main`'s copy of the launcher, which builds the tool from that commit
+(`_lib/decide-tool.md`), never the work tree's, so a change on the branch
+under review cannot change the decision. Run these three lines as separate
+commands, writing the launcher to a new file in the scratchpad
+(`<launcher>`), outside the work tree:

 ```bash
 git rev-parse --verify 'refs/remotes/origin/main^{commit}'
-git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/review-records.sh > <records-script>
-bash <records-script> cross-check <ENTRY> <HEAD> <PLAN> <SIDE>
+git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
+bash <launcher> --run <command-run> <origin-main-commit> review-records cross-check <ENTRY> <HEAD> <PLAN> <SIDE>
 ```

 `<origin-main-commit>` is the commit ID the first line printed;
-`--no-replace-objects` keeps a replace ref from substituting another script.
+`--no-replace-objects` keeps a replace ref from substituting another launcher.
 `<ENTRY>` is `launch` for the launch entry and `checkpoint` for the
 checkpoint and pre-push entries; `<HEAD>` is `git rev-parse HEAD`; `<PLAN>`
 is TASK_DIR's `03_implementation_plan.md`, repository-relative; `<SIDE>` is
@@ -159,19 +160,24 @@ third line exits `0`, the output is one of:
   confirmable merge commits, listed oldest first
   (`git rev-list --reverse --topo-order`).

+When the third line exits `3` (a build failure), stop at whichever entry
+ran the decision: run no remedy, make no commit, push nothing, do not open
+the PR, and report as `_lib/decide-tool.md`, "A build failure", says. It is
+not read as `MISSING` and is not a handoff.
+
 Read any other outcome — the first or second line fails, the third exits
-with another status, the first line is of another form, or `MERGE <n>`'s
+with a status other than `0` or `3`, the first line is of another form, or `MERGE <n>`'s
 line count or commit-ID lines do not match — as `MISSING <merge-base>`, with
 `<merge-base>` = `git merge-base origin/main HEAD` (on the second decision
 of Entry 3 and the final stage of Entry 4, stop and report as those entries
 say). Keep, with the result read this way, that the decision failed, the
 reason (which line failed, or the exit status), the first line of the
-output, and what the script wrote to standard error: "The handoff stop"
+output, and what the third line wrote to standard error: "The handoff stop"
 reports them.

-The script carries out the rules below, which "Reading the record lines"
-reads from the cross-check records; when the script and these rules
-disagree, this file is right and the script is fixed. The last cross-check
+The tool carries out the rules below, which "Reading the record lines"
+reads from the cross-check records; when the tool and these rules
+disagree, this file is right and the tool is fixed. The last cross-check
 record of
 `origin/main..HEAD` is valid when every commit after its END that
 `origin/main` does not reach is one of:
@@ -214,7 +220,8 @@ confirmable merge commit no record names is left, the record waits for the
 merge check (`MERGE`, the commits listed); otherwise it is valid.

 A record whose START and END do not pass the checks of a seen-range line
-(`_lib/review-records.sh`, its header) is ignored, with one widening, which
+(the `review-records` subcommand of the decision tool, the comment at the top
+of `internal/decide/review_records.go`) is ignored, with one widening, which
 applies also to the ranges of rules 2 and 4: START passes when it is a
 commit `origin/main` reaches and the range holds no commit `origin/main`
 reaches, so a record made before a merge of `origin/main` still counts. With
@@ -356,10 +363,11 @@ Takes CROSS_CHECK (`COMMAND`, `TASK_DIR`, `SELF_REJECTED`) from its caller.
    `ENTRY_HEAD` (`git log --format='%h %s' <ENTRY_HEAD>..HEAD`).
    Then run "The validity decision" again with `<ENTRY>` = `checkpoint`.
    When it prints `VALID`, go on. Otherwise (`MISSING`, `MERGE`, or a
-   failure: a command failed, the script exited with another status, or the
+   failure: a command failed, the third line exited with a status other than
+   `0` or `3`, or the
    output was of another form), push nothing, do not open the PR, and stop
    and report: the stop reason, the first line of the decision output, what
-   the script wrote to standard error when it failed, the current `HEAD`,
+   the third line wrote to standard error when it failed, the current `HEAD`,
    and the commits created since `ENTRY_HEAD`
    (`git log --format='%h %s' <ENTRY_HEAD>..HEAD`).
 3. On `VALID`, make an empty commit whose message holds the checkpoint mark
@@ -383,8 +391,8 @@ them, the caller runs its re-checks (AFTER_REMEDY, README sync, and CHECKS).
      and run "The validity decision" with `<ENTRY>` = `checkpoint` and
      `<HEAD>` = `ENTRY_HEAD`.
   2. On `VALID`, return `D` = `ENTRY_HEAD` (the exact `<HEAD>` passed to the
-     script, never re-read afterwards), the `origin/main` commit ID from
-     which the script was extracted, and `REMEDY` = `none`. Run no remedy
+     tool, never re-read afterwards), the `origin/main` commit ID from
+     which the launcher was extracted, and `REMEDY` = `none`. Run no remedy
      and make no commit.
   3. Otherwise, run the remedy as Entry 3 step 2 does: on `MISSING <START>`
      (including a failure read as `MISSING <merge-base>`) when the PR kind's
@@ -407,12 +415,13 @@ them, the caller runs its re-checks (AFTER_REMEDY, README sync, and CHECKS).
      and run "The validity decision" with `<ENTRY>` = `checkpoint` and
      `<HEAD>` = `FINAL_HEAD`.
   2. On `VALID`, return `D` = `FINAL_HEAD` and the `origin/main` commit ID
-     from which the script was extracted.
+     from which the launcher was extracted.
   3. Otherwise (`MISSING`, `MERGE`, or a failure: a command failed, the
-     script exited with another status, or the output was of another form),
+     third line exited with a status other than `0` or `3`, or the output was
+     of another form),
      run no second remedy, push nothing, do not open the PR, and stop and
      report: the stop reason, the first line of the decision output, what
-     the script wrote to standard error when it failed, the current `HEAD`,
+     the third line wrote to standard error when it failed, the current `HEAD`,
      and the commits created since `ENTRY_HEAD`
      (`git log --format='%h %s' <ENTRY_HEAD>..HEAD`).

@@ -439,7 +448,7 @@ has `Launch` `none` (launch entry step 2, its first row):
 always, on this harness's `high` row. A failure of the validity decision is
 read as `MISSING <merge-base>` and is handed off too, and the report then
 also gives what "The validity decision" kept: that the decision failed, its
-reason, the first line of the output, and what the script wrote to standard
+reason, the first line of the output, and what the third line wrote to standard
 error, so the user can look at the cause before running `/crosscheck`.

 **Stops that are not a handoff.** The second decision of the checkpoint
@@ -880,7 +889,7 @@ a form inside a sentence, is not one. Never start a line of a commit
 message's prose with one of these prefixes.

 The table gives the forms this procedure writes. Every reader (the review
-records script, `_lib/task-pr-handoff.md`, and `runpr.md`) also reads the
+records subcommand of the decision tool, `_lib/task-pr-handoff.md`, and `runpr.md`) also reads the
 legacy lines older branches wrote with the same meaning: `Fable review:` in
 place of `Cross-check review:`, `Fable scope:` in place of `Cross-check
 scope:`, `Fable finding:` in place of `Cross-check finding:`, the reason
@@ -1040,8 +1049,8 @@ stands for:
   `git --no-replace-objects log --reverse origin/main..<D>` (or
   `origin/main..HEAD` when no `D` is set), so a replace ref cannot show
   another message.
-- Whether the last record is valid is decided only by the review records
-  script ("The validity decision"), never by reading these lines.
+- Whether the last record is valid is decided only by the decision tool
+  ("The validity decision"), never by reading these lines.

 ## Unconfirmed behavior

diff --git a/.claude/commands/_lib/high-review.md b/.claude/commands/_lib/high-review.md
index 7a6bef2c58bb6c57a1be810b82c84055800bdfab..2f7ef75d1d5b9cfc8bdb2952defd21e526f901da 100644
--- a/.claude/commands/_lib/high-review.md
+++ b/.claude/commands/_lib/high-review.md
@@ -49,9 +49,10 @@ column, in one of the forms below. A line that is indented, or that mentions
 a form inside a sentence, is not a record line. Never start a line of a
 commit message's prose with one of these prefixes. Only a line in the full
 form is read; a line that starts with a prefix but does not match its form is
-read as no record. `_lib/high-review-decision.sh` is the executable form that
-reads the implementation and done records ("Entry 1"); when it and this
-section disagree, this section is right and the script is fixed.
+read as no record. The `high-review` subcommand of the decision tool
+(`_lib/decide-tool.md`) is the executable form that reads the implementation
+and done records ("Entry 1"); when it and this section disagree, this
+section is right and the tool is fixed.

 In the forms below, `<START12>..<END12>` is a commit range given by the first
 12 hexadecimal characters of each commit ID; a commit is inside it when it is
@@ -171,7 +172,7 @@ copy a subagent's text into a commit message, fix commits included.
 ## Entry 1: whether the review runs

 Only `runplan.md` uses this entry, before it opens a PR. The session that is
-about to be reviewed does not decide by reading prose: a fixed script decides,
+about to be reviewed does not decide by reading prose: a fixed tool decides,
 and the session only reads its output.

 ### Inputs the calling command must supply
@@ -192,32 +193,33 @@ and the session only reads its output.

 ### Running the decision

-Run `origin/main`'s copy of the script, never the work tree's, so a change
-made on the branch under review does not change the decision. Run these
-three lines as separate commands, writing the script to a new file in the
-scratchpad (`<decision-script>`), outside the work tree:
+Run the decision tool through `origin/main`'s copy of the launcher, which
+builds the tool from that commit (`_lib/decide-tool.md`), never the work
+tree's, so a change made on the branch under review does not change the
+decision. Run these three lines as separate commands, writing the launcher
+to a new file in the scratchpad (`<launcher>`), outside the work tree:

 ```bash
 git rev-parse --verify 'refs/remotes/origin/main^{commit}'
-git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/high-review-decision.sh > <decision-script>
-bash <decision-script> <PLAN> <TARGET> <BASE>
+git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
+bash <launcher> --run <command-run> <origin-main-commit> high-review <PLAN> <TARGET> <BASE>
 ```

 `<origin-main-commit>` is the commit ID the first line printed;
-`--no-replace-objects` keeps a replace ref from substituting another script.
-Read the output's first line. The output is `RUN` whenever the first or second
-line fails, the third exits with a status other than `0`, or the first line is
-not exactly `RUN`, `NONE value-low`, `NONE value-absent`, `NONE all-high`, or
-`SKIP ` followed by a done record (`High review: done ...` or legacy
-`Opus review: done ...`). Before the script exists on `origin/main`,
-the second line fails, so the output is `RUN`. When the output is `RUN`, also
-show what the script wrote to standard error: a failure (for example a `bash`
-older than 4, which the script requires) reads as `RUN` too, and its reason
-is only there.
-
-### What the script decides
-
-The script carries out these rules; this list is their definition.
+`--no-replace-objects` keeps a replace ref from substituting another launcher.
+When the third line exits `3` (a build failure), run no high-model review,
+do not open the PR, and stop, reporting as `_lib/decide-tool.md`, "A build
+failure", says. Otherwise read the output's first line. The output is `RUN`
+whenever the first or second line fails, the third exits with a status other
+than `0` or `3`, or the first line is not exactly `RUN`, `NONE value-low`,
+`NONE value-absent`, `NONE all-high`, or `SKIP ` followed by a done record
+(`High review: done ...` or legacy `Opus review: done ...`). When the output
+is `RUN`, also show what the third line wrote to standard error: a failure
+reads as `RUN` too, and its reason is only there.
+
+### What the tool decides
+
+The tool carries out these rules; this list is their definition.

 1. **The value.** Validate `origin/main`'s `_context.md` and its entire
    `### Harness model mapping` table first, then read PLAN from both
diff --git a/.claude/commands/_lib/task-pr-handoff.md b/.claude/commands/_lib/task-pr-handoff.md
index a50d8ac06262634b8351085021250c7e07a09a7d..7ac12e5a17bff9b69fc82e7f8d8781dcdac8817c 100644
--- a/.claude/commands/_lib/task-pr-handoff.md
+++ b/.claude/commands/_lib/task-pr-handoff.md
@@ -278,20 +278,24 @@ Run this after the calling command's last commit, with a clean working tree.
 2. Run CHECKS. If they fail, fix, commit, and run them again; do not go on to
    the push until they pass.
 2.5. Check the commits still awaiting local CLI review. Resolve HEAD and the
-   merge-base with origin/main. Run these commands separately, using a new
-   scratchpad file outside the work tree and the full ID from the first
-   command. Supply PLAN only for runplan.
+   merge-base with origin/main. Run these commands separately, as
+   `_lib/decide-tool.md` says, writing the launcher to a new scratchpad file
+   outside the work tree and using the full ID from the first command.
+   Supply PLAN only for runplan.

    ```bash
    git rev-parse --verify 'refs/remotes/origin/main^{commit}'
-   git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/review-records.sh > <records-script>
-   bash <records-script> coverage none <HEAD> [<PLAN>]
+   git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
+   bash <launcher> --run <command-run> <origin-main-commit> review-records coverage none <HEAD> [<PLAN>]
    ```

-   On success with `ALL`, continue to step 2.6. For `PARTIAL <n>`, take
+   When the third command exits `3` (a build failure), stop before step 2.6
+   and push nothing, reporting as `_lib/decide-tool.md`, "A build failure",
+   says. On success with `ALL`, continue to step 2.6. For `PARTIAL <n>`, take
    BASE as the first parent of the oldest listed commit if that parent
    belongs to origin/main..HEAD, otherwise use the merge-base. If any
-   command fails or its result is unreadable, use the merge-base.
+   other command fails, the third exits with a status other than `0` or
+   `3`, or its result is unreadable, use the merge-base.
    Run `_lib/local-cli-review.md` once with this BASE, SCOPE = commits
    awaiting review before the PR, SUMMARY = REPORT and RECORD = commit.
    Pass no CROSS_CHECK. Its two-attempt cap applies. When `_lib/local-cli-review.md`
@@ -303,7 +307,7 @@ Run this after the calling command's last commit, with a clean working tree.
    (`Entry 4`) of `.claude/commands/_lib/cross-check-review.md` with **CROSS_CHECK**.
    1. Run Entry 4's first stage. On `VALID`, keep the returned `D` (the
       exact commit ID passed as `<HEAD>`) and the `origin/main` commit ID
-      from which the script was extracted, and continue to step 3. When it
+      from which the launcher was extracted, and continue to step 3. When it
       stops, a stop for the handoff ("The handoff stop") included, write its
       stop report in REPORT and stop: push nothing and do not open the PR.
    2. When the first stage ran a remedy (`REMEDY` = `done`), run the
@@ -392,23 +396,27 @@ Run this after the calling command's last commit, with a clean working tree.
      your own summary, as the record line does, never with the
      cross-check worker's text;
    - names the commits of this PR that the local CLI did not review, if any,
-     by running `origin/main`'s review records script in `unreviewed` mode
+     by running the decision tool built from `origin/main`'s launcher
+     (`_lib/decide-tool.md`) in the `unreviewed` mode of `review-records`
      with `<HEAD>` = `<D>` and `<PLAN>` = `TASK_DIR`'s
      `03_implementation_plan.md` (repository-relative, even when the plan
      does not exist yet). Run these three commands separately, writing the
-     script to a new scratchpad file outside the work tree and using the full
-     commit ID from the first command:
+     launcher to a new scratchpad file outside the work tree and using the
+     full commit ID from the first command:

      ```bash
      git rev-parse --verify 'refs/remotes/origin/main^{commit}'
-     git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/review-records.sh > <records-script>
-     bash <records-script> unreviewed <HEAD> <PLAN>
+     git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
+     bash <launcher> --run <command-run> <origin-main-commit> review-records unreviewed <HEAD> <PLAN>
      ```

-     On exit `0` with `ALL` alone, no commit is unreviewed. On exit `0` with
+     When the third command exits `3` (a build failure), stop while writing
+     the body: push nothing and create no PR, and report as
+     `_lib/decide-tool.md`, "A build failure", says. On exit `0` with `ALL`
+     alone, no commit is unreviewed. On exit `0` with
      `PARTIAL <n>` followed by exactly `<n>` lines each of the form
      `<12-hex-id> <subject>`, list those commits. On any other outcome
-     (command failure, non-zero exit, unexpected first line, mismatched line
+     (command failure, a non-zero exit other than `3`, unexpected first line, mismatched line
      count, or a line of another form), list every commit of
      `origin/main..<D>` and state that the unreviewed list could not be
      determined;
@@ -422,9 +430,9 @@ Run this after the calling command's last commit, with a clean working tree.
      seen-range lines do not go into the body):
      - the heading `## クロスチェックの部分レビュー`, and under it, first one line for
        the pre-push validity check:
-       `push の直前の判定: VALID（判定のスクリプト: origin/main <12-hex>、D: <12-hex>、側: <side>）`
+       `push の直前の判定: VALID（判定のツール: origin/main <12-hex>、D: <12-hex>、側: <side>）`
        (using the `origin/main` commit ID from which step 2.6 extracted the
-       script and `<D>`, each cut to 12 hex characters, and `<side>` = the
+       launcher and `<D>`, each cut to 12 hex characters, and `<side>` = the
        side passed to the validity decision that returned `<D>`, `heavy` or
        `light`, or `なし` when a procedure passed none), or
        `push の直前の判定: なし` when step 2.6 did not run (such as `runpr.md`
diff --git a/.claude/commands/crosscheck.md b/.claude/commands/crosscheck.md
index dd7ad57ae71ac2bc2eec2328c8e108b368412d18..16d3e3645398ba57777d0344b3ff369ee452fdda 100644
--- a/.claude/commands/crosscheck.md
+++ b/.claude/commands/crosscheck.md
@@ -26,8 +26,8 @@ Use it on a branch where the cross-check partial review did not run: a
 branch an Antigravity `/mkreq` or `/mkarch` left at the handoff
 (`_lib/cross-check-review.md`, "The handoff stop"), or a branch whose last
 record is `not run`. Whether the review is needed, and over which range, is
-decided only by `origin/main`'s review records script, never by reading the
-record lines.
+decided only by the decision tool built from `origin/main`
+(`_lib/decide-tool.md`), never by reading the record lines.

 ## Arguments

@@ -83,24 +83,27 @@ and what to run next.
    when `HEAD` is an ancestor of `origin/main`
    (`git merge-base --is-ancestor HEAD origin/main` exits `0`): the branch
    has no commit of its own to review; an exit status other than `0` or `1`
-   is a failure of the decision too. Then run `origin/main`'s
-   copy of the review records script, never the work tree's, as these three
-   separate commands, writing the script to a new file in the scratchpad
-   (`<records-script>`), outside the work tree:
+   is a failure of the decision too. Then run the decision tool through
+   `origin/main`'s copy of the launcher, which builds the tool from that
+   commit (`_lib/decide-tool.md`), never the work tree's, as these three
+   separate commands, writing the launcher to a new file in the scratchpad
+   (`<launcher>`), outside the work tree:

    ```bash
    git rev-parse --verify 'refs/remotes/origin/main^{commit}'
-   git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/review-records.sh > <records-script>
-   bash <records-script> review-range <HEAD> <PLAN> <SIDE>
+   git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
+   bash <launcher> --run <command-run> <origin-main-commit> review-records review-range <HEAD> <PLAN> <SIDE>
    ```

    `<origin-main-commit>` is the commit ID the first line printed, `<HEAD>`
-   is `ENTRY_HEAD`, and `<SIDE>` is the SIDE of COMMAND's row. The output is
+   is `ENTRY_HEAD`, and `<SIDE>` is the SIDE of COMMAND's row. When the
+   third line exits `3` (a build failure), run no review and stop, reporting
+   as `_lib/decide-tool.md`, "A build failure", says. Otherwise the output is
    read only when the third line exits `0` and prints exactly one line,
    either `SKIP` or `REVIEW <START>` (`<START>` 40 lowercase hex
-   characters). Any other outcome (a line that fails, another exit status,
+   characters). Any other outcome (a line that fails, an exit status other than `0` or `3`,
    `FAIL`, another form, or more lines) is a failure of the decision: stop,
-   and report the first line and what the script wrote to standard error.
+   and report the first line and what the third line wrote to standard error.
 7. **`SKIP`.** The last record counted is a valid run record (a merge commit
    after it may still wait for the merge check, which the command run again
    does at its checkpoint). Make no review and no commit, and report that
diff --git a/.claude/commands/fixpr.md b/.claude/commands/fixpr.md
index dbd1e714804328525a72fc35272ea0e9cc180a5a..601c15b95b266cdc7702fceae4496c7f97d799bb 100644
--- a/.claude/commands/fixpr.md
+++ b/.claude/commands/fixpr.md
@@ -690,7 +690,7 @@ and the third:
   its status is `approved` both at `HEAD` (`git show HEAD:<path>`) and in the
   work tree (a document this round returned to `draft` has no editorial
   correction);
-- it is an ADR item, and the candidates script below printed
+- it is an ADR item, and the `adr-candidates` check below printed
   `match <listed path>` for it; Phase 4 uses that listed path, never the
   item's `path`;
 - its `description` is one line of at most 300 characters with no `@`, `<`,
@@ -702,43 +702,50 @@ and the third:
 Phase 4 writes the remaining items as correction lines.

 **ADR items.** When the items taken above include an ADR item, after the Migration check
-and before Phase 3.5, check them with `origin/main`'s copy of
-`.claude/commands/_lib/adr-correction-candidates.sh`, never the work tree's:
-the Fix agent can change the work tree. The script lists the ADR files that
+and before Phase 3.5, check them with the decision tool's `adr-candidates`
+subcommand, built by `origin/main`'s copy of the launcher from that commit
+(`_lib/decide-tool.md`), never the work tree's:
+the Fix agent can change the work tree. The tool lists the ADR files that
 the work tree changed in content, that have the ADR file name form, and that
 `refs/remotes/origin/main` has, and compares each file it is given with that
 list byte for byte. An item's `path` never reaches a command: write each ADR
 item's `path` with the `file-io` operation (`_lib/harness.md`) into its own file in this session's
 scratchpad (a `<path-file>`), holding exactly the path's characters with no
-newline added, then write out the script into the scratchpad and run it with
+newline added, then write out the launcher into the scratchpad and run it with
 the `<path-file>`s in the order of the items, keeping its standard error in
 `<error-file>`. Use new file names in each round, such as a new directory in
 the scratchpad, since a file left from an earlier round may not be
-overwritten. The script is trusted only while `refs/remotes/origin/main` is
+overwritten. The tool is trusted only while `refs/remotes/origin/main` is
 where it was before the Fix agent ran: the agent is told not to write under
-`.git`, but nothing else stops it from moving the ref to a commit whose script
+`.git`, but nothing else stops it from moving the ref to a commit whose tool
 says what the agent wants. So the first line below reads the ref again, and
 what it prints must equal the round's `origin/main` commit; the second line
-writes out the script from that recorded commit ID (`<origin-main-commit>`),
+writes out the launcher from that recorded commit ID (`<origin-main-commit>`),
 not from the ref, so a ref moved after the first line does not choose the
-script either. Run the three lines as separate commands, so each one's exit
+tool either, and `--no-replace-objects` keeps a replace ref from substituting
+another launcher. Run the three lines as separate commands, so each one's exit
 status is seen:

 ```bash
 git rev-parse --verify 'refs/remotes/origin/main^{commit}'
-git show <origin-main-commit>:.claude/commands/_lib/adr-correction-candidates.sh > <candidates-script>
-bash <candidates-script> <path-file>... 2> <error-file>
+git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
+bash <launcher> --run <command-run> <origin-main-commit> adr-candidates <path-file>... 2> <error-file>
 ```

-The output is what the script prints on standard output. Its first line is
+When the third line exits `3` (a build failure), do not go on to Phase 3.5:
+run no build checks, make no commit, push nothing, post no reply, and resolve
+no thread; leave the fixes in the work tree and stop, reporting as
+`_lib/decide-tool.md`, "A build failure", says. Otherwise the output is what
+the tool prints on standard output. Its first line is
 `origin-main <commit>`, the commit whose tree was read; then there is one line
 per `<path-file>`, in order. An item whose line
 is `match <listed path>` passes the second bullet with that listed path; an
 item whose line is `no-match`, or has any other form, fails it. Drop every
 ADR item instead when no round's `origin/main` commit was recorded, when the
 `git rev-parse` fails or prints anything other than that commit (then do not
-run the other two lines), when the `git show` or the script exits with a
-status other than 0 (even when it printed `match` lines), when the first line
+run the other two lines), when the `git show` exits with a status other
+than 0, or the third line with a status other than 0 and 3 (even when it
+printed `match` lines), when the first line
 does not have the form above or names a commit other than the round's
 `origin/main` commit, or when the output does not have exactly one line more
 than the number of `<path-file>`s. Do not run `git fetch` for this check.
@@ -752,8 +759,8 @@ task-document item):
   the Fix agent may have written under `.git`, so the user examines the
   repository before trusting the round; the reviewer may add the correction
   by hand after that.
-- **The script could not be written out, failed, or printed output that
-  could not be read**, including when it is not on `origin/main` yet; the
+- **The launcher could not be written out, the tool failed, or it printed output that
+  could not be read**; the
   reviewer may add the correction by hand.
 - **Not in the list** (its line is `no-match` or has another form), with the
   commit of the first line: the item names an
diff --git a/.claude/commands/runpr.md b/.claude/commands/runpr.md
index e2d8d60dafe134c2d5cb64903860e5c50ddfc2fe..5d83eb161f5860b0e61a5856cb3aed339546641e 100644
--- a/.claude/commands/runpr.md
+++ b/.claude/commands/runpr.md
@@ -591,28 +591,32 @@ posts a PR review request on its own.
   - **COVERAGE.** Run `git fetch origin main`. Read the PR's head with
     `gh pr view <number> --json headRefOid --jq .headRefOid` and compare it
     with `git rev-parse HEAD`. When they differ, COVERAGE is `PARTIAL`, and
-    the script below is not run. Otherwise run `origin/main`'s copy of the
-    review records script, never the work tree's, so a change on the branch
-    under review cannot change the decision. Run these three lines as
-    separate commands, writing the script to a new file in the scratchpad
-    (`<records-script>`), outside the work tree:
+    the decision tool below is not run. Otherwise run the decision tool
+    through `origin/main`'s copy of the launcher, which builds the tool from
+    that commit (`_lib/decide-tool.md`), never the work tree's, so a change
+    on the branch under review cannot change the decision. Run these three
+    lines as separate commands, writing the launcher to a new file in the
+    scratchpad (`<launcher>`), outside the work tree:

     ```bash
     git rev-parse --verify 'refs/remotes/origin/main^{commit}'
-    git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/review-records.sh > <records-script>
-    bash <records-script> coverage <LAST_REVIEWED> <HEAD> [<PLAN>]
+    git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
+    bash <launcher> --run <command-run> <origin-main-commit> review-records coverage <LAST_REVIEWED> <HEAD> [<PLAN>]
     ```

     `<origin-main-commit>` is the commit ID the first line printed.
     `<LAST_REVIEWED>` is LAST_REVIEWED's full ID, or `none`; `<HEAD>` is the
     head's full ID; `<PLAN>` is, for a plan PR (step 2), the task's
-    `03_implementation_plan.md`, and is left out for any other PR. COVERAGE is
+    `03_implementation_plan.md`, and is left out for any other PR. When the
+    third line exits `3` (a build failure), do not go on to the merge
+    question: stop, reporting as `_lib/decide-tool.md`, "A build failure",
+    says. Otherwise COVERAGE is
     the output's first line when the third line exits `0` and that line is
     `ALL` or `PARTIAL <n>`; it is `PARTIAL` (no count) when the first or
-    second line fails, the third exits with another status, or the first line
-    is of another form. Keep the output's first line, or that it failed, for
+    second line fails, the third exits with another status than `0` or `3`,
+    or the first line is of another form. Keep the output's first line, or that it failed, for
     step 4's summary, and for `PARTIAL <n>` the `<n>` lines after it, the
-    commits not known to be seen, for the report below. The script carries out
+    commits not known to be seen, for the report below. The tool carries out
     the reading of the seen-range lines (`_lib/local-cli-review.md`, "Reading
     the record lines").
   - **The recommendation.** Follow `.claude/commands/_lib/pr-review-escalation.md`
@@ -644,12 +648,12 @@ posts a PR review request on its own.

   Report the escalation file's reason, COVERAGE, the rule that decided, and the
   resulting recommendation (`PR レビュー` or `マージ`). When COVERAGE is
-  `PARTIAL <n>`, also report each commit the script listed, oldest first: its
-  ID and subject as the script printed them, the files it changes
+  `PARTIAL <n>`, also report each commit the tool listed, oldest first: its
+  ID and subject as the tool printed them, the files it changes
   (`git --no-replace-objects diff --ignore-submodules=none --stat <id>^1 <id>`),
   and one line, in your own words, of what it changes, read from
   `git --no-replace-objects diff --ignore-submodules=none <id>^1 <id>`, so
-  that, as in the script, no replace ref or submodule setting hides a change;
+  that, as in the tool, no replace ref or submodule setting hides a change;
   for a merge commit, say what the merged side brings in. The user reads these
   before answering the merge question, which shows only their count. Never post
   a PR review request here: carry the recommendation and its reason into step 4.
@@ -1147,7 +1151,7 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
        round's head, with the fetch and the `headRefOid` comparison:
        `ローカル CLI 済` for `ALL`, `ローカル CLI 未 <n> 件` for
        `PARTIAL <n>`, and `ローカル CLI 不明` for `PARTIAL` with no count
-       (the script failed, or the PR's head is not the local one). Its second
+       (the decision failed, or the PR's head is not the local one). Its second
        half is the record of the cross-check partial review made before the
        PR opened (`PR 前`: it did not see the changes after the PR opened),
        from the cross-check records (`Cross-check review:` lines and legacy
````


Diff record (AC-19):

-   Compared paths: `docs/dev/conventions/dev_tools.md` `CLAUDE.md` `AGENTS.md` `.claude/commands/_lib/harness-antigravity.md` `docs/translation_glossary.md`
-   Merge-base: `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`
-   Compared commit: `11f937c2529d57bbb1228d5f0fe889fda13197ea`

Path diff:

```text
diff --git a/.claude/commands/_lib/harness-antigravity.md b/.claude/commands/_lib/harness-antigravity.md
index 2fd80e6772219c7434dc838455244845740f9a84..7b6ae4dd3d2c7bfb63795b939df2474ab98dbf44 100644
--- a/.claude/commands/_lib/harness-antigravity.md
+++ b/.claude/commands/_lib/harness-antigravity.md
@@ -55,7 +55,8 @@ Use `run_command`. Antigravity runs commands inside an OS sandbox by default
    subsequent single commands of that kind may set `BypassSandbox: true`
    directly while all other kinds remain `BypassSandbox: false`.
 3. **One command per elevation:** a single repository decision or state-check
-   script invoked as `bash <script>` counts as one command. Never chain file
+   script invoked as `bash <script>` counts as one command; a run of the
+   decision tool's launcher (`_lib/decide-tool.md`) is one too. Never chain file
    edits, builds, or tests onto an elevated command with `&&` or `;`.
 4. **Prefix-matchable shapes and `toolSummary` consistency:** when retrying a
    command with `BypassSandbox: true`, keep `toolSummary` identical to the
@@ -77,6 +78,8 @@ accepted per `docs/dev/adr/0055-harness-independent-commands.md` and
 1. **No installing or building installed developer tools:** never install or
    build `fixprguard`, `mergepr`, `chief`, or `numreserve`, except under the
    development exception in `docs/dev/conventions/dev_tools.md` Rule 5.
+   Running the main-built decision tool through `origin/main`'s launcher, as
+   `_lib/decide-tool.md` says, is not such a build.
 2. **No mutating workspace/worktree operations:** never run mutating, writing,
    creating, or deleting `herdr` subcommands, and never add, remove, or move
    git worktrees (see the full list in `docs/dev/guides/chief_guide.md`
diff --git a/AGENTS.md b/AGENTS.md
index cbb06e5d294fc689bb47d296ed186d52fa921aa7..a1e68bcd38716cff7491961eabd63b6e51d06aea 100644
--- a/AGENTS.md
+++ b/AGENTS.md
@@ -6,7 +6,7 @@ Guidance for automated agents, including code reviewers, working on this reposit

 These prohibitions apply to every harness that works in this repository, Antigravity CLI and OpenCode as well as Claude Code. They repeat the rules of [CLAUDE.md](CLAUDE.md), "Tool Execution Safety", [dev_tools.md](docs/dev/conventions/dev_tools.md) Rule 5, and [chief_guide.md](docs/dev/guides/chief_guide.md) section 6 (the `herdr` and `git worktree` rule), which are the authority. The Antigravity adapter, [harness-antigravity.md](.claude/commands/_lib/harness-antigravity.md), names the harness-specific rules (its sandbox and its prohibited commands) that apply on top of them.

-- Never install or build an installed developer tool (`make install-<name>`, `go install`, `go build ./cmd/<name>`, `go run ./cmd/<name>`), except under the development exception of dev_tools.md Rule 5. When a step needs one, or a command fails because a tool is missing or its protocol number does not match, stop, ask the user, and show the command to run.
+- Never install or build an installed developer tool (`make install-<name>`, `go install`, `go build ./cmd/<name>`, `go run ./cmd/<name>`), except under the development exception of dev_tools.md Rule 5. When a step needs one, or a command fails because a tool is missing or its protocol number does not match, stop, ask the user, and show the command to run. A main-built tool (today `decide`) is not under this prohibition: a procedure builds and runs it at every call through `origin/main`'s launcher script, as [decide-tool.md](.claude/commands/_lib/decide-tool.md) says, and never from the work tree.
 - Never run a mutating `herdr` subcommand, and never add, remove, or move a `git worktree`.
 - Never create, change, or delete a record tag (a ref under `refs/tags/task-number/` or `refs/tags/adr-number/`), or change or disable the record ruleset that protects them, without the user's explicit approval (except through the `numreserve` calls CLAUDE.md allows without approval), and never run without the user's explicit approval a command that touches the network (other than the operations CLAUDE.md allows without approval), merges a pull request, or calls a real service (an LLM API).

diff --git a/CLAUDE.md b/CLAUDE.md
index 958a95bf3a858617ffee64304a2e681066e8c9e5..efdc1d97c1724658a8c27a14f70a5fae9d16075f 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -254,7 +254,7 @@ prohibitions of this file and `AGENTS.md`, and copies no procedure.
 - `/weakreview [range | PR] [--no-fix | --fix]` - High-model review of a commit range: a correctness review and a weak-model failure review run on the harness's high-role model in one pass; by default it fixes the Critical and Major findings and commits the fixes on the current branch without pushing, and `--no-fix` only reports
 - `/fixpr [PR]` - Resolve unresolved PR review threads
 - `/mergepr [PR]` - Squash-merge a PR with a generated commit message and clean up its branch
-- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): origin/main's review records script decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
+- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): the decision tool built from origin/main decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
 - `/mergemain <PR>` - Merge `origin/main` into a PR's branch through `mergepr`, resolve allowed conflicts (`.md` files and protocol-number declarations), apply take-in rules, run checks, and push to the PR's head branch (or restore and report on stop)
 - `/japrose <file>` - Japanese prose-quality pass
 - `/mktrans README.md` - Carry `README.md` changes into `README.en.md` (the only translation pair)
@@ -312,8 +312,8 @@ reviewer's request comment
 ([pr-review-escalation.md](.claude/commands/_lib/pr-review-escalation.md)).
 For a change that falls only under the escalation's other criteria, the
 local review stands in when the branch's records show it saw every commit
-since the last completed review (`_lib/review-records.sh`, run from
-`origin/main`); otherwise the merge question recommends the PR review.
+since the last completed review (the `review-records` subcommand of the
+decision tool, built from `origin/main`: `_lib/decide-tool.md`); otherwise the merge question recommends the PR review.

 ### Extension Commands

@@ -765,6 +765,25 @@ its security rules in `docs/dev/security.md` §8.
   its `app` is read; a GraphQL failure is permanent only when every error
   matches the allowlists, and any other stays `call-failed`; standard error
   and an error's `message` are never read.
+  Exception: the decision tool (`internal/decide`, with the plan reading of
+  `internal/planmarker`) chooses behavior by inspecting the content of
+  commit messages, implementation plans, `_context.md`, git's output, the
+  argument files of `adr-candidates`, and ADR file names. Scope: the record
+  lines of the commit messages (the forms of `_lib/local-cli-review.md`,
+  `_lib/cross-check-review.md`, and `_lib/high-review.md`, "Record lines"),
+  the PR markers, implementation model requirement, and PR progress
+  checkboxes of a plan (`_context.md`, "PR marker conventions"), the
+  old-value table and the "Harness model mapping" table of `_context.md`,
+  the output of the git commands the subcommands run (`rev-list`,
+  `diff-tree`, `ls-files`, `ls-tree`, `cat-file`, and the like), the paths
+  `/fixpr` writes into the argument files, and the names of the ADR files;
+  this is the only place their content selects behavior, and a procedure
+  receives only the subcommand's output. Reason: these are values agents,
+  git, and humans write, external values the tool cannot express in a type,
+  and reading them is the decision itself. Boundary: an input of a form the
+  tool does not accept is a failure of the tool or the safe-side result its
+  contract defines (the comment at the top of each subcommand's source),
+  compared as bytes and never repaired.
 - **Enforce invariants with the type, not with convention**: if a value must pass
   validation before use (e.g. a video ID), make the compiler the thing that
   guarantees it — unexported fields plus a mandatory constructor — rather than
@@ -980,12 +999,6 @@ See [Test Organization Guide](docs/dev/conventions/test_organization.md) for tes
 - `make test` needs `jq` on `PATH`: `TestFixprPhase6CountFilter` runs the
   `--jq` filter of `fixpr.md` Phase 6 with it, and fails instead of skipping
   when it is missing. The `doc-guard` CI job runs this test too.
-- `make test` needs bash 4 or later as the first `bash` on `PATH` (macOS's
-  `/bin/bash` is 3.2): `TestMarkerReadingMatchesDecisionScript` in
-  `internal/chief` runs `.claude/commands/_lib/high-review-decision.sh`, which
-  requires it, and fails instead of skipping when bash is missing or older.
-  The `doc-guard` CI job runs this test too, because `internal/chief` reads
-  `_context.md` and the plans' PR markers.
 - On macOS, `make test` needs a real git binary as the first `git` on `PATH`,
   not `/usr/bin/git`: that file is an xcrun stub that looks up the developer
   directory's git on every call, and the tests start tens of thousands of git
@@ -1120,22 +1133,6 @@ Only the conventions a linter does not check are worth stating:
   there, the kinds are not limited, because a task's check has to compare
   words, fragments, and sentences of a document, and limiting the kinds would
   keep the `data.json` file this extension exists to remove.
-- The same exception covers two scripts outside the guard tests and
-  `_checks/`: the high-model review's decision script
-  `.claude/commands/_lib/high-review-decision.sh` and the review records
-  script `.claude/commands/_lib/review-records.sh`. Scope: a literal that has
-  to equal a heading's text or a fixed part of it, a field label, a value
-  line's prefix, or a checkbox's text in an implementation plan (such as
-  `作成ポイント`, `**実装モデル要件**: `, `PR 構成`, and `PR を作成した`),
-  which the decision script reads to find the plan's implementation model
-  requirement and the records script reads to tell a commit that only marks
-  the plan's PR progress checkboxes. Comments, identifiers, the scripts'
-  arguments, and the literals of the lines they print stay English.
-  Reason: the plan is a Japanese document, so the literal has to equal its
-  text, as for a guard test; passing the labels in from an English command
-  document instead would make a mistyped label read as no value, which skips
-  the review, or as no checkbox, which makes every such commit look unseen.
-  Boundary: no other `.claude/commands/` script takes this exception.
 - The same exception covers `internal/planmarker`: a literal that has to equal
   a heading's text or a fixed part of it, a field label, a value line's prefix,
   or a checkbox's text in an implementation plan (such as `作成ポイント`,
@@ -1176,7 +1173,7 @@ Only the conventions a linter does not check are worth stating:
   `internal/chief/testdata/plans/` and `internal/chief/testdata/requirements/`,
   not Go literals. Reason: the plan and the requirements document are
   Japanese documents, so the literal has to equal their text, as for
-  `high-review-decision.sh`, whose reading the tool's must match for a plan.
+  `internal/planmarker`, whose reading the tool's must match for a plan.
 - The second exception, the status table exception: the chief tool prints
   its status table in Japanese, so the table's fixed words are Japanese
   literals. Scope: the literals of `internal/chief/table.go` that are the
@@ -1287,7 +1284,10 @@ for the agents that read it, and the Antigravity skill entries point here.
   up-to-date `main` checkout; ask the user to reinstall from the PR's branch
   only when that PR raises the tool's protocol number. The development exception and
   the details are in [Developer Tools](docs/dev/conventions/dev_tools.md),
-  Rule 5
+  Rule 5. A main-built tool (today `decide`) is not under this prohibition: a
+  procedure builds and runs it at every call through `origin/main`'s launcher
+  script, as `.claude/commands/_lib/decide-tool.md` says, and never from the
+  work tree
 - Creating, changing, or deleting a record tag (a ref under
   `refs/tags/task-number/` or `refs/tags/adr-number/`) other than through the
   two calls above, by `git push`, `gh api`, or any other means, requires the
diff --git a/docs/dev/conventions/dev_tools.md b/docs/dev/conventions/dev_tools.md
index 0d14825974a2155a9d7627d21dd07381774fbad0..ec8627dc02376d0926ff52fef459879cb75a5aab 100644
--- a/docs/dev/conventions/dev_tools.md
+++ b/docs/dev/conventions/dev_tools.md
@@ -27,6 +27,13 @@ the checked-out tree with `go run`, not one a user installs. The only one today
 is `ciskip`, a CI-only tool for the `check-changes` job of
 `.github/workflows/ci.yml`.

+A **main-built tool** is a developer tool that a procedure builds and runs at
+every call through a launcher script it extracts from the resolved
+`origin/main` commit, which builds the tool from the same commit's tree. The
+only one today is `decide`, the decision tool, with its launcher script
+`.claude/commands/_lib/decide-launcher.sh`; how a procedure calls it is in
+[decide-tool.md](../../../.claude/commands/_lib/decide-tool.md).
+
 ## Rule 1: Write a tool in Go, with tests

 Write a tool that makes a decision and has a side effect in Go, with tests.
@@ -63,13 +70,25 @@ tool, the documents that call it, and the guards in the same PR. Change the
 documents and the tool in an order that keeps both working while the PR is
 open ([fixprguard_guide.md](../guides/fixprguard_guide.md), chapter 9).

+A main-built tool is the exception to changing the tool and the documents in
+the same PR. The procedures read the branch's documents, but the tool is
+built from `origin/main`, so a PR that changes both cannot get a decision in
+its own procedure. Merge the tool's change into `main` first, in a PR whose
+tool keeps accepting the old form of the call that open branches still
+write, or fails it on the safe side; change the documents in a later PR. The
+reason is in [ADR-0014](../adr/0014-deterministic-checks-in-go.md).
+
 The contract is written in `CLAUDE.md` ("Build Commands", "Test Commands",
 "Development Notes"), in the "Guard tool" row of
 [_context.md](../../../.claude/commands/_context.md), and in the guides of the
 installed tools: [fixprguard_guide.md](../guides/fixprguard_guide.md),
 [mergepr_guide.md](../guides/mergepr_guide.md),
 [chief_architecture.md](../chief_architecture.md), and
-[numreserve_guide.md](../guides/numreserve_guide.md).
+[numreserve_guide.md](../guides/numreserve_guide.md). A main-built tool's
+contract is in the comment at the top of the source of each subcommand
+(`internal/decide/review_records.go`, `internal/decide/high_review.go`, and
+`internal/decide/adr_candidates.go`) and at the top of its launcher script
+(`.claude/commands/_lib/decide-launcher.sh`).

 ## Rule 5: Install tools from main; agents never install or build them

@@ -143,6 +162,39 @@ procedure, not by this document.

 A per-run tool is not subject to this section.

+### Main-built tools
+
+A main-built tool is not subject to the rules above for installed tools. No
+user installs it, and it carries no `--protocol` number: the procedure builds
+it, at every call, from the resolved `origin/main` commit, so there is no
+installed copy whose version could differ.
+
+An agent builds and runs a main-built tool inside a procedure only through
+its launcher script, as
+[decide-tool.md](../../../.claude/commands/_lib/decide-tool.md) says: the
+launcher is extracted from the resolved `origin/main` commit and run outside
+the work tree. For a procedure, the agent never builds the tool from the work
+tree, the branch, or another commit, and never runs another tool or script in
+place of a failed call.
+
+A launcher script meets five conditions:
+
+1. It makes no decision.
+2. It is extracted from the `origin/main` commit and runs outside the work
+   tree.
+3. It tells a build failure apart from the other failures.
+4. Its other failures are the safe verdict.
+5. A permanent Go test verifies these conditions, and the test is confirmed
+   to fail when the launcher is broken.
+
+To develop a main-built tool, or to investigate one, an agent may build the
+work tree's copy and run it on tests or on local input, under the conditions
+of the development exception above.
+
+When `origin/main`'s tool cannot be built or is broken, every call fails the
+same way, and no procedure can get a decision. The user fixes it by hand in a
+PR and merges it with `/mergepr`.
+
 ### CI-only tools

 A CI-only tool is not subject to this section. A GitHub Actions workflow runs
@@ -159,30 +211,16 @@ match). It also covers `go install` of an outside Go tool.

 ### Cloud sessions

-In a cloud session an agent also installs or builds nothing. It stops and
-asks the user, and the user runs the command in a local clone.
+In a cloud session an agent also installs or builds no installed tool. It
+stops and asks the user, and the user runs the command in a local clone. A
+main-built tool is built through its launcher there too; in a session with no
+Go, the first call stops with a build failure.

 ### Links

 - [CLAUDE.md](../../../CLAUDE.md), "Tool Execution Safety"
 - [CLAUDE.md](../../../CLAUDE.md), "Protocol numbers"

-## Rule 6: Exception: a side-effect-free record check may be a shell script
-
-A decision that only reads record lines and has no side effect may be a shell
-script independent of the command definitions, under four conditions:
-
-1. It is placed under `.claude/commands/_lib/`.
-2. The procedure that calls it fetches it from an `origin/main` commit and runs
-   it from outside the work tree.
-3. A failure is the safe verdict.
-4. The whole of the rule is verified by a permanent Go test, and the test is
-   confirmed to fail when the rule is broken.
-
-Condition 4 applies to scripts added after this exception existed. The
-treatment of the scripts that existed before it is in
-[ADR-0014](../adr/0014-deterministic-checks-in-go.md).
-
 ## Not covered here

 These rules live elsewhere:
diff --git a/docs/translation_glossary.md b/docs/translation_glossary.md
index 8c14e9bc35e35e52ddd79b95fb64ed4ed3960f4f..81ecf6ce6222325ee883d84a536c2736770ef182 100644
--- a/docs/translation_glossary.md
+++ b/docs/translation_glossary.md
@@ -138,6 +138,8 @@
 | 開発ツール | developer tool | `cmd/<名前>` と `internal/<名前>` の組で作る、開発手順のための Go 製 CLI ツール（実行コマンド・バイナリ）。製品のバイナリには入らない（`docs/dev/conventions/dev_tools.md`）。旧称: 開発の道具（ADR の経緯と終わったタスクの文書には、旧称が記録として残る） |
 | インストール型ツール | installed tool | 開発ツールのうち、利用者が `make install-<名前>` で `main` からローカルにインストールして使う CLI ツール。旧称: 入れる道具（ADR の経緯と終わったタスクの文書には、旧称が記録として残る） |
 | 都度ビルド型ツール | per-run tool | 開発ツールのうち、make のターゲットが実行のたびに一時ディレクトリへビルドして使う CLI ツール。旧称: そのつどビルドする道具（ADR の経緯と終わったタスクの文書には、旧称が記録として残る） |
+| main ビルド型ツール | main-built tool | 開発ツールのうち、手順が呼び出しのたびに、解決した `origin/main` のコミットから取り出した起動スクリプトで、同じコミットのツリーからビルドして走らせる CLI ツール（例: 判定のツール `decide`）。利用者はインストールせず、プロトコル番号を持たない（`docs/dev/conventions/dev_tools.md`） |
+| 起動スクリプト | launcher script | main ビルド型ツールを、解決した `origin/main` のコミットから取り出してビルドし、走らせるシェルスクリプト（`.claude/commands/_lib/decide-launcher.sh`）。判定はしない |
 | CI 専用ツール | CI tool | 開発ツールのうち、GitHub Actions ワークフロー内から `go run` で直接実行する CLI ツール（例: `ciskip`）。ローカルへのインストール（`make install-*`）やプロトコル番号の対象外 |
 | 区切りのブロック | fenced block | 信頼できないテキストを、実行ごとの乱数（nonce）を含む `BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだもの |
 | 指紋 | fingerprint | スレッドの ID と、コメントの ID・著者・時刻、コメントの数、続きのページの有無から作る識別子。コメントの追加・編集・削除で変わる |
```


Diff record (AC-20):

-   Compared paths: `docs/dev/adr/0014-deterministic-checks-in-go.md` `docs/dev/adr/0035-language-policy.md`
-   Merge-base: `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`
-   Compared commit: `e8eaf4ca826dba3479e92f473f6c6e5ca022a712`

Path diff:

```text
diff --git a/docs/dev/adr/0014-deterministic-checks-in-go.md b/docs/dev/adr/0014-deterministic-checks-in-go.md
index fda14411c7b2c61a64a141efec23c8d9334975bd..660972bb273a91f5a97c43211612d14de8214f64 100644
--- a/docs/dev/adr/0014-deterministic-checks-in-go.md
+++ b/docs/dev/adr/0014-deterministic-checks-in-go.md
@@ -31,7 +31,6 @@
 -   **`/mergemain` の取り込みの判定:** `/mergemain` が `main` を取り込むときの決定的な判定と確かめは、`mergepr` のサブコマンドに置く。判定し、確かめるのは、手元と PR の前提、衝突の分類（解消してよい衝突か）、戻してよい状態か、push の先、merge コミットの親、2 つの親の間の衝突の分類、および git の自動の合わせと違うパスの範囲である。エージェントに残すのは、`.md` の両側の変更を保てるかの判断と解消、README と ADR の規則の当てはめと文書の `--protocol` の書き換え、merge コミットの作成、検査、報告だけである。基準の head は、ほかの道具と同じく、サブコマンドの出力をセッションが次の呼び出しの引数で渡し、道具が GitHub と手元の git で確かめ直す。取り込む `main` は、`mergemain-begin` が取得した値を git の ref に残し、後のサブコマンドが引数と照合する。引数だけを確かめると、取得した `main` の祖先を渡した取り込みが、push の前の確かめを通ってしまうためである。push のときは、`origin` から `main` を取り直し、記録した値がその祖先であることも確かめる。ref は書き換えられるので、ref との一致だけでは、`origin/main` の履歴の外のコミットを親にした merge コミットが通るためである。chief が人に尋ねずに送るコマンドが、手順の読み違いで範囲の外の衝突を解消したり、範囲の外の変更を push したり、人の作業を消したりしないためである。`mergepr` に置くのは、プロトコル番号の行の読み方がすでにあり、新しい道具では入れる手順と許可の規則がすべて新しく要るためである。費用として、`mergemain-` のサブコマンドを変えるたびに `mergepr` の番号が上がって入れ直しが要り、確認なしに許すサブコマンドが `merge` と同じバイナリに入る（[0115 設計書](../../tasks/0115_chief_conflict_resolution/02_architecture.md)「設計の際に決めたこと（2026-11-19）」、[ADR-0046](0046-chief-of-staff.md)）。
 -   **拡張の関数の範囲を求める TypeScript の補助:** 拡張の関数の範囲だけは、TypeScript の補助に求める。`coveragecompare` は Go と拡張の両方の比較を受け持つが、拡張の関数の終わりの行は node の lcov が出さないので、`extension/scripts/function-ranges.ts` が入っている `typescript` の構文木から求める。新しい npm のパッケージは加えない。拡張の関数の終わりの行を、lcov からは求められないためである。規則は [0055 設計書](../../tasks/0055_coverage_compare/02_architecture.md) の 3.5「拡張の測り方」にある。
 -   **`origin/main` からビルドする判定のツール:** 副作用を持たない 3 つの判定、すなわち、上位モデルのレビューの判断、「ローカルの CLI レビューが見たか」と「クロスチェックの部分レビューの記録が有効か」の判定、`/fixpr` の ADR の訂正の候補の照合は、テストのある Go の判定のツールに置く。判定を呼ぶ手順は、呼び出しのたびに、`refs/remotes/origin/main` から解決したコミットのツリーからツールをビルドして走らせ、作業ツリーやブランチのコードはビルドしない。それぞれが何を決めるかは、[ADR-0042](0042-implementation-model-tiers.md)、[ADR-0013](0013-review-setup.md)、[ADR-0050](0050-fable-partial-review.md)、[ADR-0039](0039-adr-writing-criteria.md)（ADR の訂正）が定める。`origin/main` から取り出して走らせることで、判定の対象のブランチが自分の判定を変えられず、利用者による入れ直しも要らないうえ、Markdown の表の構文解析や、失敗を安全側の判定にする処理を、テストのある Go で書けるためである。このツールはインストール型ツールではなく、エージェントが手順の中でビルドして走らせる。インストールされた写しがなく、文書と版が食い違う写しもないので、プロトコル番号を持たない。ビルドのキャッシュは、利用者の共有のビルドキャッシュを使わず、コマンドの 1 回の実行ごとのものを、その実行の中だけで共有する。実行ごとのキャッシュは利用者ごとの 1 か所に置き、24 時間使われなかったものは、起動スクリプトが呼ばれるたびに自動で消す。1 回の実行で 115 MB ほどになり、残したままではディスクを使い切りうるためである。利用者の共有のキャッシュは、作業ツリーの外に書けるエージェントが書き換えたものを、いつまでも使いうるためである。実行の中で共有するのは、呼び出しごとに空のキャッシュでは 1 回に数秒かかり、PR を開く手順が判定を 5〜10 回呼ぶためである。実行の間にエージェントがキャッシュを書き換えうる窓は、スクラッチパッドに書き出した手順の写しや、手順の文書を書き換えうるのと同じ種類の危険として受け入れた。呼び出し元の環境変数のうちビルドに届くのは `PATH`・`HOME`・`TMPDIR` だけで、Go の環境の設定にも左右されない。git の replace ref と graft は、取り出すツリーにもツールの読む内容にも効かない。取り出しか実行が失敗したときは、判定を呼ぶ手順は安全側の判定に進む。ビルドできないとき（`go` がない、手元の Go が `go.mod` の版より古い、書けない）は、環境が原因で呼び直しても直らないので、手順はその呼び出しで止まって対処を示す。安全側の判定に進むと、PR を開く手順がレビューを無駄に走らせた後で止まるためである。Go の toolchain の自動取得もしない。判定の契約（モード・引数・出力・終了コード）は、移す前のシェルスクリプトのものを保つ。移し替えの誤りと仕様の変更を区別できるようにするためである。契約を変えるときは、ツールを先に `main` に入れ、開いているブランチの古い呼び出しの形を受け付け続けるか、安全側で失敗させる。手順はブランチの文書を読み、ツールは `origin/main` からビルドするので、ツールと文書を同じ PR で変えると、その PR 自身の手順が判定を得られないためである（[0137 要件定義書](../../tasks/0137_decision_script_language/01_requirements.md)「要件定義の際に決めたこと（2026-11-30）」）。ツールの種類は「main ビルド型ツール」とし、`make` のターゲットが実行のたびにビルドする都度ビルド型ツールとは分ける。判定のツールを作業ツリーからビルドしてよいと読み違えないようにするためである。取り出し・環境の隔離・ビルド・実行・後始末は、判定をしない小さな起動スクリプトが行う。起動をスクリプトに分けるのは、Go のツールは自分自身をビルドできず、かといって手順の文書にコマンドを並べると、取り出しと後始末をエージェントの手で正しく書かなければならなくなるためである。手順は、解決したコミットから起動スクリプトを取り出して走らせ、起動スクリプトは同じコミットのツリーだけを、git の plumbing でファイルごとに取り出してビルドする。ビルドの失敗は専用の終了コードで返し、ほかの失敗は安全側の判定になる終了コードで返す。判定のツールも `refs/remotes/origin/main` を読み直さず、解決したコミットを `origin/main` の内容として扱って判定する。ビルドの間に ref が動いても、ビルドしたコードと判定の入力が同じコミットのものになるようにするためである（[0137 設計書](../../tasks/0137_decision_script_language/02_architecture.md)「設計の際に決めたこと（2026-11-30）」）。種類の名前と規則の本文は [dev_tools.md](../conventions/dev_tools.md) に置く。
-    -   **食い違い:** 今は、3 つの判定はまだシェルスクリプト（`.claude/commands/_lib/review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh`）として動いており、[dev_tools.md](../conventions/dev_tools.md) にも「Rule 6: Exception: a side-effect-free record check may be a shell script」が残っている。Go の判定のツールへの移し替えは [#1227](https://github.com/isseis/yt2column/issues/1227) で行う。

 ### 2. 基準値と順序の守り方

diff --git a/docs/dev/adr/0035-language-policy.md b/docs/dev/adr/0035-language-policy.md
index a4f13b10cc14b8abf5600ca4806cafd6136dfed7..dfd1c08e9963b0f34a1c005b1192dd4aaeb32ab5 100644
--- a/docs/dev/adr/0035-language-policy.md
+++ b/docs/dev/adr/0035-language-policy.md
@@ -26,7 +26,7 @@ GitHub に置くものは日本語で書く。一方、squash のコミットは
 - **会話・リポジトリ・プロンプト・GitHub の言語:** 対話型エージェント（Claude Code・Antigravity CLI 等）のセッションの会話と GitHub に置くものは日本語、コード・コミットのメッセージ・プロンプトは英語とする。
   - **理由:** 元々の会話の言語を選んだ理由は記録されていない。特定のハーネス名への限定を外したのは、複数のハーネスで同じ対話運用を行うためである（[0120 要件定義書](../../tasks/0120_harness_independent_commands/01_requirements.md) の F-008）。
   - **規則:** [CLAUDE.md](../../../CLAUDE.md) の「Language」に従う。
-- **ソースの文字列リテラルの英語原則と例外:** ソースのコメント・識別子・文字列リテラルは英語とし、日本語のリテラルを置いてよい場所は例外として範囲を限る（`origin/main` からビルドする Go の判定のツールを含む。このツールは、上位モデルのレビューの判断とローカルの CLI レビューの記録の判定を行う。[ADR-0014](0014-deterministic-checks-in-go.md) の決定 1）。ただし今は、この 2 つの判定はまだ `.claude/commands/_lib/` のシェルスクリプト（`high-review-decision.sh`・`review-records.sh`）であり、`CLAUDE.md` の「Go Idioms」の例外もスクリプトを対象にしている。この 2 つのスクリプトの Go の判定のツールへの移し替えは、issue [#1227](https://github.com/isseis/yt2column/issues/1227) で行う。現在、例外に当たらない日本語の文字列リテラルも製品のコードに 2 か所ある（記事本文に出力する出典ブロックの見出しと、YouTube の文字起こしパネルの文字列と照合する字幕パーサの単位・操作ラベル）。どちらもコメントで日本語にする理由を述べている。この 2 か所のずれは issue [#726](https://github.com/isseis/yt2column/issues/726) で扱う。拡張の UI を 2 言語にすることは [ADR-0029](0029-extension-ui-languages.md) が定める。
+- **ソースの文字列リテラルの英語原則と例外:** ソースのコメント・識別子・文字列リテラルは英語とし、日本語のリテラルを置いてよい場所は例外として範囲を限る（`origin/main` からビルドする Go の判定のツールを含む。このツールは、上位モデルのレビューの判断とローカルの CLI レビューの記録の判定を行う。[ADR-0014](0014-deterministic-checks-in-go.md) の決定 1）。現在、例外に当たらない日本語の文字列リテラルも製品のコードに 2 か所ある（記事本文に出力する出典ブロックの見出しと、YouTube の文字起こしパネルの文字列と照合する字幕パーサの単位・操作ラベル）。どちらもコメントで日本語にする理由を述べている。この 2 か所のずれは issue [#726](https://github.com/isseis/yt2column/issues/726) で扱う。拡張の UI を 2 言語にすることは [ADR-0029](0029-extension-ui-languages.md) が定める。
   - **理由:** エージェントの実行を制御する指示とコードは英語で書くという原則による。
   - **規則:** 例外の一覧と範囲・理由・境界は [CLAUDE.md](../../../CLAUDE.md) の「Go Idioms」に従う。

```


Diff record (AC-21):

-   Compared paths: `CLAUDE.md` `docs/dev/chief_architecture.md`
-   Merge-base: `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`
-   Compared commit: `e8eaf4ca826dba3479e92f473f6c6e5ca022a712`

Path diff:

```text
diff --git a/CLAUDE.md b/CLAUDE.md
index 958a95bf3a858617ffee64304a2e681066e8c9e5..efdc1d97c1724658a8c27a14f70a5fae9d16075f 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -254,7 +254,7 @@ prohibitions of this file and `AGENTS.md`, and copies no procedure.
 - `/weakreview [range | PR] [--no-fix | --fix]` - High-model review of a commit range: a correctness review and a weak-model failure review run on the harness's high-role model in one pass; by default it fixes the Critical and Major findings and commits the fixes on the current branch without pushing, and `--no-fix` only reports
 - `/fixpr [PR]` - Resolve unresolved PR review threads
 - `/mergepr [PR]` - Squash-merge a PR with a generated commit message and clean up its branch
-- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): origin/main's review records script decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
+- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): the decision tool built from origin/main decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
 - `/mergemain <PR>` - Merge `origin/main` into a PR's branch through `mergepr`, resolve allowed conflicts (`.md` files and protocol-number declarations), apply take-in rules, run checks, and push to the PR's head branch (or restore and report on stop)
 - `/japrose <file>` - Japanese prose-quality pass
 - `/mktrans README.md` - Carry `README.md` changes into `README.en.md` (the only translation pair)
@@ -312,8 +312,8 @@ reviewer's request comment
 ([pr-review-escalation.md](.claude/commands/_lib/pr-review-escalation.md)).
 For a change that falls only under the escalation's other criteria, the
 local review stands in when the branch's records show it saw every commit
-since the last completed review (`_lib/review-records.sh`, run from
-`origin/main`); otherwise the merge question recommends the PR review.
+since the last completed review (the `review-records` subcommand of the
+decision tool, built from `origin/main`: `_lib/decide-tool.md`); otherwise the merge question recommends the PR review.

 ### Extension Commands

@@ -765,6 +765,25 @@ its security rules in `docs/dev/security.md` §8.
   its `app` is read; a GraphQL failure is permanent only when every error
   matches the allowlists, and any other stays `call-failed`; standard error
   and an error's `message` are never read.
+  Exception: the decision tool (`internal/decide`, with the plan reading of
+  `internal/planmarker`) chooses behavior by inspecting the content of
+  commit messages, implementation plans, `_context.md`, git's output, the
+  argument files of `adr-candidates`, and ADR file names. Scope: the record
+  lines of the commit messages (the forms of `_lib/local-cli-review.md`,
+  `_lib/cross-check-review.md`, and `_lib/high-review.md`, "Record lines"),
+  the PR markers, implementation model requirement, and PR progress
+  checkboxes of a plan (`_context.md`, "PR marker conventions"), the
+  old-value table and the "Harness model mapping" table of `_context.md`,
+  the output of the git commands the subcommands run (`rev-list`,
+  `diff-tree`, `ls-files`, `ls-tree`, `cat-file`, and the like), the paths
+  `/fixpr` writes into the argument files, and the names of the ADR files;
+  this is the only place their content selects behavior, and a procedure
+  receives only the subcommand's output. Reason: these are values agents,
+  git, and humans write, external values the tool cannot express in a type,
+  and reading them is the decision itself. Boundary: an input of a form the
+  tool does not accept is a failure of the tool or the safe-side result its
+  contract defines (the comment at the top of each subcommand's source),
+  compared as bytes and never repaired.
 - **Enforce invariants with the type, not with convention**: if a value must pass
   validation before use (e.g. a video ID), make the compiler the thing that
   guarantees it — unexported fields plus a mandatory constructor — rather than
@@ -980,12 +999,6 @@ See [Test Organization Guide](docs/dev/conventions/test_organization.md) for tes
 - `make test` needs `jq` on `PATH`: `TestFixprPhase6CountFilter` runs the
   `--jq` filter of `fixpr.md` Phase 6 with it, and fails instead of skipping
   when it is missing. The `doc-guard` CI job runs this test too.
-- `make test` needs bash 4 or later as the first `bash` on `PATH` (macOS's
-  `/bin/bash` is 3.2): `TestMarkerReadingMatchesDecisionScript` in
-  `internal/chief` runs `.claude/commands/_lib/high-review-decision.sh`, which
-  requires it, and fails instead of skipping when bash is missing or older.
-  The `doc-guard` CI job runs this test too, because `internal/chief` reads
-  `_context.md` and the plans' PR markers.
 - On macOS, `make test` needs a real git binary as the first `git` on `PATH`,
   not `/usr/bin/git`: that file is an xcrun stub that looks up the developer
   directory's git on every call, and the tests start tens of thousands of git
@@ -1120,22 +1133,6 @@ Only the conventions a linter does not check are worth stating:
   there, the kinds are not limited, because a task's check has to compare
   words, fragments, and sentences of a document, and limiting the kinds would
   keep the `data.json` file this extension exists to remove.
-- The same exception covers two scripts outside the guard tests and
-  `_checks/`: the high-model review's decision script
-  `.claude/commands/_lib/high-review-decision.sh` and the review records
-  script `.claude/commands/_lib/review-records.sh`. Scope: a literal that has
-  to equal a heading's text or a fixed part of it, a field label, a value
-  line's prefix, or a checkbox's text in an implementation plan (such as
-  `作成ポイント`, `**実装モデル要件**: `, `PR 構成`, and `PR を作成した`),
-  which the decision script reads to find the plan's implementation model
-  requirement and the records script reads to tell a commit that only marks
-  the plan's PR progress checkboxes. Comments, identifiers, the scripts'
-  arguments, and the literals of the lines they print stay English.
-  Reason: the plan is a Japanese document, so the literal has to equal its
-  text, as for a guard test; passing the labels in from an English command
-  document instead would make a mistyped label read as no value, which skips
-  the review, or as no checkbox, which makes every such commit look unseen.
-  Boundary: no other `.claude/commands/` script takes this exception.
 - The same exception covers `internal/planmarker`: a literal that has to equal
   a heading's text or a fixed part of it, a field label, a value line's prefix,
   or a checkbox's text in an implementation plan (such as `作成ポイント`,
@@ -1176,7 +1173,7 @@ Only the conventions a linter does not check are worth stating:
   `internal/chief/testdata/plans/` and `internal/chief/testdata/requirements/`,
   not Go literals. Reason: the plan and the requirements document are
   Japanese documents, so the literal has to equal their text, as for
-  `high-review-decision.sh`, whose reading the tool's must match for a plan.
+  `internal/planmarker`, whose reading the tool's must match for a plan.
 - The second exception, the status table exception: the chief tool prints
   its status table in Japanese, so the table's fixed words are Japanese
   literals. Scope: the literals of `internal/chief/table.go` that are the
@@ -1287,7 +1284,10 @@ for the agents that read it, and the Antigravity skill entries point here.
   up-to-date `main` checkout; ask the user to reinstall from the PR's branch
   only when that PR raises the tool's protocol number. The development exception and
   the details are in [Developer Tools](docs/dev/conventions/dev_tools.md),
-  Rule 5
+  Rule 5. A main-built tool (today `decide`) is not under this prohibition: a
+  procedure builds and runs it at every call through `origin/main`'s launcher
+  script, as `.claude/commands/_lib/decide-tool.md` says, and never from the
+  work tree
 - Creating, changing, or deleting a record tag (a ref under
   `refs/tags/task-number/` or `refs/tags/adr-number/`) other than through the
   two calls above, by `git push`, `gh api`, or any other means, requires the
diff --git a/docs/dev/chief_architecture.md b/docs/dev/chief_architecture.md
index a31429aff610afd48c360afb1663899a9d34f1bd..333729314689f40fc18fc9ee9d999c0195b0f07f 100644
--- a/docs/dev/chief_architecture.md
+++ b/docs/dev/chief_architecture.md
@@ -400,7 +400,7 @@ flowchart TD

 `TestArchitectureValuesMatchTool` は、3 つの値をそれぞれ見出しの節の中で探す。ほかの表や節にある同じ名前は読まない。`TestGuideProtocolMatchesTool` は、今と同じく chief_guide の全体から値の表を探す。出力の JSON の項目とフラグを照らすテストは置かない。それらの値は、本書を直す PR のレビューで読んで確かめる。

-**`make test` に要るもの。** chief のテストは、[CLAUDE.md](../../CLAUDE.md) の「Development Notes」に挙げた `jq` と bash 4 以上を要る。要るものそのものは、そこが持つ。
+**`make test` に要るもの。** chief のテストは、[CLAUDE.md](../../CLAUDE.md) の「Development Notes」に挙げた `jq` を要る。要るものそのものは、そこが持つ。

 ---

```


Diff record (AC-22):

-   PR-1:
    -   Compared paths: `CLAUDE.md`
    -   Merge-base: `96a8863ac3ffa1b95f18e89f52fc275dd8d5a8e1`
    -   Compared commit: `43e004ac96c502933ee2433ac22df62d26e7f6cd`

Path diff:

````text
diff --git a/CLAUDE.md b/CLAUDE.md
index f2167d06f53226998b39083ab680820b9ffb1180..90e5992d76e193803a6a19212932ce49ba471806 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -1131,6 +1131,17 @@ Only the conventions a linter does not check are worth stating:
   document instead would make a mistyped label read as no value, which skips
   the review, or as no checkbox, which makes every such commit look unseen.
   Boundary: no other `.claude/commands/` script takes this exception.
+- The same exception covers `internal/planmarker`: a literal that has to equal
+  a heading's text or a fixed part of it, a field label, a value line's prefix,
+  or a checkbox's text in an implementation plan (such as `作成ポイント`,
+  `**実装モデル要件**: `, `PR 構成`, `グリーンゲート`, `PR を作成した`,
+  `PR がマージされた`, and `次のブランチへ切り替えた`), which the package reads
+  to locate a plan's PR markers, implementation model requirement, and PR
+  progress checkboxes. Comments, identifiers, and error messages stay English,
+  and Japanese sample plans for tests live under `testdata/`, not as Go
+  literals. Reason: the plan is a Japanese document, so the literal has to
+  equal its text, as for a guard test. Boundary: `internal/decide` does not
+  carry Japanese literals; all plan-text literals live in `internal/planmarker`.
 - The same exception covers the chief tool's screen readers: a literal in a
   file of `internal/chief` whose name starts with `screen` (its tests
   included) that has to equal the fixed text an agent draws on its pane
````

-   PR-3:
    -   Compared paths: `CLAUDE.md`
    -   Merge-base: `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`
    -   Compared commit: `e8eaf4ca826dba3479e92f473f6c6e5ca022a712`

Path diff:

```text
diff --git a/CLAUDE.md b/CLAUDE.md
index 958a95bf3a858617ffee64304a2e681066e8c9e5..efdc1d97c1724658a8c27a14f70a5fae9d16075f 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -254,7 +254,7 @@ prohibitions of this file and `AGENTS.md`, and copies no procedure.
 - `/weakreview [range | PR] [--no-fix | --fix]` - High-model review of a commit range: a correctness review and a weak-model failure review run on the harness's high-role model in one pass; by default it fixes the Critical and Major findings and commits the fixes on the current branch without pushing, and `--no-fix` only reports
 - `/fixpr [PR]` - Resolve unresolved PR review threads
 - `/mergepr [PR]` - Squash-merge a PR with a generated commit message and clean up its branch
-- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): origin/main's review records script decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
+- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): the decision tool built from origin/main decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
 - `/mergemain <PR>` - Merge `origin/main` into a PR's branch through `mergepr`, resolve allowed conflicts (`.md` files and protocol-number declarations), apply take-in rules, run checks, and push to the PR's head branch (or restore and report on stop)
 - `/japrose <file>` - Japanese prose-quality pass
 - `/mktrans README.md` - Carry `README.md` changes into `README.en.md` (the only translation pair)
@@ -312,8 +312,8 @@ reviewer's request comment
 ([pr-review-escalation.md](.claude/commands/_lib/pr-review-escalation.md)).
 For a change that falls only under the escalation's other criteria, the
 local review stands in when the branch's records show it saw every commit
-since the last completed review (`_lib/review-records.sh`, run from
-`origin/main`); otherwise the merge question recommends the PR review.
+since the last completed review (the `review-records` subcommand of the
+decision tool, built from `origin/main`: `_lib/decide-tool.md`); otherwise the merge question recommends the PR review.

 ### Extension Commands

@@ -765,6 +765,25 @@ its security rules in `docs/dev/security.md` §8.
   its `app` is read; a GraphQL failure is permanent only when every error
   matches the allowlists, and any other stays `call-failed`; standard error
   and an error's `message` are never read.
+  Exception: the decision tool (`internal/decide`, with the plan reading of
+  `internal/planmarker`) chooses behavior by inspecting the content of
+  commit messages, implementation plans, `_context.md`, git's output, the
+  argument files of `adr-candidates`, and ADR file names. Scope: the record
+  lines of the commit messages (the forms of `_lib/local-cli-review.md`,
+  `_lib/cross-check-review.md`, and `_lib/high-review.md`, "Record lines"),
+  the PR markers, implementation model requirement, and PR progress
+  checkboxes of a plan (`_context.md`, "PR marker conventions"), the
+  old-value table and the "Harness model mapping" table of `_context.md`,
+  the output of the git commands the subcommands run (`rev-list`,
+  `diff-tree`, `ls-files`, `ls-tree`, `cat-file`, and the like), the paths
+  `/fixpr` writes into the argument files, and the names of the ADR files;
+  this is the only place their content selects behavior, and a procedure
+  receives only the subcommand's output. Reason: these are values agents,
+  git, and humans write, external values the tool cannot express in a type,
+  and reading them is the decision itself. Boundary: an input of a form the
+  tool does not accept is a failure of the tool or the safe-side result its
+  contract defines (the comment at the top of each subcommand's source),
+  compared as bytes and never repaired.
 - **Enforce invariants with the type, not with convention**: if a value must pass
   validation before use (e.g. a video ID), make the compiler the thing that
   guarantees it — unexported fields plus a mandatory constructor — rather than
@@ -980,12 +999,6 @@ See [Test Organization Guide](docs/dev/conventions/test_organization.md) for tes
 - `make test` needs `jq` on `PATH`: `TestFixprPhase6CountFilter` runs the
   `--jq` filter of `fixpr.md` Phase 6 with it, and fails instead of skipping
   when it is missing. The `doc-guard` CI job runs this test too.
-- `make test` needs bash 4 or later as the first `bash` on `PATH` (macOS's
-  `/bin/bash` is 3.2): `TestMarkerReadingMatchesDecisionScript` in
-  `internal/chief` runs `.claude/commands/_lib/high-review-decision.sh`, which
-  requires it, and fails instead of skipping when bash is missing or older.
-  The `doc-guard` CI job runs this test too, because `internal/chief` reads
-  `_context.md` and the plans' PR markers.
 - On macOS, `make test` needs a real git binary as the first `git` on `PATH`,
   not `/usr/bin/git`: that file is an xcrun stub that looks up the developer
   directory's git on every call, and the tests start tens of thousands of git
@@ -1120,22 +1133,6 @@ Only the conventions a linter does not check are worth stating:
   there, the kinds are not limited, because a task's check has to compare
   words, fragments, and sentences of a document, and limiting the kinds would
   keep the `data.json` file this extension exists to remove.
-- The same exception covers two scripts outside the guard tests and
-  `_checks/`: the high-model review's decision script
-  `.claude/commands/_lib/high-review-decision.sh` and the review records
-  script `.claude/commands/_lib/review-records.sh`. Scope: a literal that has
-  to equal a heading's text or a fixed part of it, a field label, a value
-  line's prefix, or a checkbox's text in an implementation plan (such as
-  `作成ポイント`, `**実装モデル要件**: `, `PR 構成`, and `PR を作成した`),
-  which the decision script reads to find the plan's implementation model
-  requirement and the records script reads to tell a commit that only marks
-  the plan's PR progress checkboxes. Comments, identifiers, the scripts'
-  arguments, and the literals of the lines they print stay English.
-  Reason: the plan is a Japanese document, so the literal has to equal its
-  text, as for a guard test; passing the labels in from an English command
-  document instead would make a mistyped label read as no value, which skips
-  the review, or as no checkbox, which makes every such commit look unseen.
-  Boundary: no other `.claude/commands/` script takes this exception.
 - The same exception covers `internal/planmarker`: a literal that has to equal
   a heading's text or a fixed part of it, a field label, a value line's prefix,
   or a checkbox's text in an implementation plan (such as `作成ポイント`,
@@ -1176,7 +1173,7 @@ Only the conventions a linter does not check are worth stating:
   `internal/chief/testdata/plans/` and `internal/chief/testdata/requirements/`,
   not Go literals. Reason: the plan and the requirements document are
   Japanese documents, so the literal has to equal their text, as for
-  `high-review-decision.sh`, whose reading the tool's must match for a plan.
+  `internal/planmarker`, whose reading the tool's must match for a plan.
 - The second exception, the status table exception: the chief tool prints
   its status table in Japanese, so the table's fixed words are Japanese
   literals. Scope: the literals of `internal/chief/table.go` that are the
@@ -1287,7 +1284,10 @@ for the agents that read it, and the Antigravity skill entries point here.
   up-to-date `main` checkout; ask the user to reinstall from the PR's branch
   only when that PR raises the tool's protocol number. The development exception and
   the details are in [Developer Tools](docs/dev/conventions/dev_tools.md),
-  Rule 5
+  Rule 5. A main-built tool (today `decide`) is not under this prohibition: a
+  procedure builds and runs it at every call through `origin/main`'s launcher
+  script, as `.claude/commands/_lib/decide-tool.md` says, and never from the
+  work tree
 - Creating, changing, or deleting a record tag (a ref under
   `refs/tags/task-number/` or `refs/tags/adr-number/`) other than through the
   two calls above, by `git push`, `gh api`, or any other means, requires the
```

-   PR-4:
    -   Compared paths: `CLAUDE.md`
    -   Merge-base: `fde12bd38e526afa5f9194725d914011dc8dc619`
    -   Compared commit: `7e7d0895205597da36309c4ebe23330c332c845d`

Path diff:

````text
diff --git a/CLAUDE.md b/CLAUDE.md
index 78110faaa908b15d53470187f5adf9543e69f5b2..b8980fa9e6689598d55440f9fff36ea46371bea2 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -1147,7 +1147,9 @@ Only the conventions a linter does not check are worth stating:
   and Japanese sample plans for tests live under `testdata/`, not as Go
   literals. Reason: the plan is a Japanese document, so the literal has to
   equal its text, as for a guard test. Boundary: `internal/decide` does not
-  carry Japanese literals; all plan-text literals live in `internal/planmarker`.
+  carry Japanese literals; the plan-text literals of the shared reading live in
+  `internal/planmarker`, and those only `chief` reads stay under the task
+  reader's exception below.
 - The same exception covers the chief tool's screen readers: a literal in a
   file of `internal/chief` whose name starts with `screen` (its tests
   included) that has to equal the fixed text an agent draws on its pane
@@ -1160,16 +1162,18 @@ Only the conventions a linter does not check are worth stating:
   Reason: the screen is drawn in that text, so the literal has to equal it,
   as for a guard test.
 - The same exception covers the chief tool's task reader,
-  `internal/chief/task.go`: a literal that has to equal a heading's text or a
-  fixed part of it, a field label, a value line's prefix, the start of a
-  step's bold line, or a checkbox's text in an implementation plan (such as
-  `作成ポイント`, `**実装モデル要件**: `, `**自動送信**: `, `PR 構成`,
-  `PR を作成した`, and `ステップ`), which it reads to find a plan's PRs,
-  their values and progress, and its steps and their progress; and the
-  start of the line of a requirements document that names its issue
-  (`対応 issue: `) with the full-width parenthesis (`（`) that ends the part
-  of the line it reads, which it reads to find the task that answers an
-  issue. Comments,
+  `internal/chief/task.go`: a literal that has to equal a field label only
+  the tool reads in an implementation plan (`**自動送信**: ` and
+  `**対象ステップ**: `), or a fixed part of a step's heading, bold line, or
+  checkbox (`ステップ` and the full-width colon `：` after a step ID), which
+  it reads to find a PR's auto-send value and target steps and the plan's
+  steps and their progress; and the start of the line of a requirements
+  document that names its issue (`対応 issue: `) with the full-width
+  parenthesis (`（`) that ends the part of the line it reads, which it reads
+  to find the task that answers an issue. The plan's PR marker headings,
+  its implementation model requirement and the section that holds it, and
+  its PR progress checkboxes are read through `internal/planmarker`, whose
+  exception above holds their literals. Comments,
   identifiers, and the text the tool prints, other than the status table's
   fixed words (the status table exception below), stay English, and the
   plans and
@@ -1177,7 +1181,7 @@ Only the conventions a linter does not check are worth stating:
   `internal/chief/testdata/plans/` and `internal/chief/testdata/requirements/`,
   not Go literals. Reason: the plan and the requirements document are
   Japanese documents, so the literal has to equal their text, as for
-  `internal/planmarker`, whose reading the tool's must match for a plan.
+  `internal/planmarker`.
 - The second exception, the status table exception: the chief tool prints
   its status table in Japanese, so the table's fixed words are Japanese
   literals. Scope: the literals of `internal/chief/table.go` that are the
````

Diff record (AC-23):

-   Compared paths: `CLAUDE.md`
-   Merge-base: `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`
-   Compared commit: `e8eaf4ca826dba3479e92f473f6c6e5ca022a712`

Path diff:

```text
diff --git a/CLAUDE.md b/CLAUDE.md
index 958a95bf3a858617ffee64304a2e681066e8c9e5..efdc1d97c1724658a8c27a14f70a5fae9d16075f 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -254,7 +254,7 @@ prohibitions of this file and `AGENTS.md`, and copies no procedure.
 - `/weakreview [range | PR] [--no-fix | --fix]` - High-model review of a commit range: a correctness review and a weak-model failure review run on the harness's high-role model in one pass; by default it fixes the Critical and Major findings and commits the fixes on the current branch without pushing, and `--no-fix` only reports
 - `/fixpr [PR]` - Resolve unresolved PR review threads
 - `/mergepr [PR]` - Squash-merge a PR with a generated commit message and clean up its branch
-- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): origin/main's review records script decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
+- `/crosscheck <command> <task>` - Run the cross-check partial review alone on the current task branch, for the PR kind `<command>` names (`mkreq`, `mkarch`, `mkplan`, `mkplan2`, `runplan`): the decision tool built from origin/main decides whether it is needed and over which range, and the run triages, fixes, has the local CLI review see the fixes, and commits the record without pushing. It is how a branch Antigravity left at the handoff gets its heavy-role review
 - `/mergemain <PR>` - Merge `origin/main` into a PR's branch through `mergepr`, resolve allowed conflicts (`.md` files and protocol-number declarations), apply take-in rules, run checks, and push to the PR's head branch (or restore and report on stop)
 - `/japrose <file>` - Japanese prose-quality pass
 - `/mktrans README.md` - Carry `README.md` changes into `README.en.md` (the only translation pair)
@@ -312,8 +312,8 @@ reviewer's request comment
 ([pr-review-escalation.md](.claude/commands/_lib/pr-review-escalation.md)).
 For a change that falls only under the escalation's other criteria, the
 local review stands in when the branch's records show it saw every commit
-since the last completed review (`_lib/review-records.sh`, run from
-`origin/main`); otherwise the merge question recommends the PR review.
+since the last completed review (the `review-records` subcommand of the
+decision tool, built from `origin/main`: `_lib/decide-tool.md`); otherwise the merge question recommends the PR review.

 ### Extension Commands

@@ -765,6 +765,25 @@ its security rules in `docs/dev/security.md` §8.
   its `app` is read; a GraphQL failure is permanent only when every error
   matches the allowlists, and any other stays `call-failed`; standard error
   and an error's `message` are never read.
+  Exception: the decision tool (`internal/decide`, with the plan reading of
+  `internal/planmarker`) chooses behavior by inspecting the content of
+  commit messages, implementation plans, `_context.md`, git's output, the
+  argument files of `adr-candidates`, and ADR file names. Scope: the record
+  lines of the commit messages (the forms of `_lib/local-cli-review.md`,
+  `_lib/cross-check-review.md`, and `_lib/high-review.md`, "Record lines"),
+  the PR markers, implementation model requirement, and PR progress
+  checkboxes of a plan (`_context.md`, "PR marker conventions"), the
+  old-value table and the "Harness model mapping" table of `_context.md`,
+  the output of the git commands the subcommands run (`rev-list`,
+  `diff-tree`, `ls-files`, `ls-tree`, `cat-file`, and the like), the paths
+  `/fixpr` writes into the argument files, and the names of the ADR files;
+  this is the only place their content selects behavior, and a procedure
+  receives only the subcommand's output. Reason: these are values agents,
+  git, and humans write, external values the tool cannot express in a type,
+  and reading them is the decision itself. Boundary: an input of a form the
+  tool does not accept is a failure of the tool or the safe-side result its
+  contract defines (the comment at the top of each subcommand's source),
+  compared as bytes and never repaired.
 - **Enforce invariants with the type, not with convention**: if a value must pass
   validation before use (e.g. a video ID), make the compiler the thing that
   guarantees it — unexported fields plus a mandatory constructor — rather than
@@ -980,12 +999,6 @@ See [Test Organization Guide](docs/dev/conventions/test_organization.md) for tes
 - `make test` needs `jq` on `PATH`: `TestFixprPhase6CountFilter` runs the
   `--jq` filter of `fixpr.md` Phase 6 with it, and fails instead of skipping
   when it is missing. The `doc-guard` CI job runs this test too.
-- `make test` needs bash 4 or later as the first `bash` on `PATH` (macOS's
-  `/bin/bash` is 3.2): `TestMarkerReadingMatchesDecisionScript` in
-  `internal/chief` runs `.claude/commands/_lib/high-review-decision.sh`, which
-  requires it, and fails instead of skipping when bash is missing or older.
-  The `doc-guard` CI job runs this test too, because `internal/chief` reads
-  `_context.md` and the plans' PR markers.
 - On macOS, `make test` needs a real git binary as the first `git` on `PATH`,
   not `/usr/bin/git`: that file is an xcrun stub that looks up the developer
   directory's git on every call, and the tests start tens of thousands of git
@@ -1120,22 +1133,6 @@ Only the conventions a linter does not check are worth stating:
   there, the kinds are not limited, because a task's check has to compare
   words, fragments, and sentences of a document, and limiting the kinds would
   keep the `data.json` file this extension exists to remove.
-- The same exception covers two scripts outside the guard tests and
-  `_checks/`: the high-model review's decision script
-  `.claude/commands/_lib/high-review-decision.sh` and the review records
-  script `.claude/commands/_lib/review-records.sh`. Scope: a literal that has
-  to equal a heading's text or a fixed part of it, a field label, a value
-  line's prefix, or a checkbox's text in an implementation plan (such as
-  `作成ポイント`, `**実装モデル要件**: `, `PR 構成`, and `PR を作成した`),
-  which the decision script reads to find the plan's implementation model
-  requirement and the records script reads to tell a commit that only marks
-  the plan's PR progress checkboxes. Comments, identifiers, the scripts'
-  arguments, and the literals of the lines they print stay English.
-  Reason: the plan is a Japanese document, so the literal has to equal its
-  text, as for a guard test; passing the labels in from an English command
-  document instead would make a mistyped label read as no value, which skips
-  the review, or as no checkbox, which makes every such commit look unseen.
-  Boundary: no other `.claude/commands/` script takes this exception.
 - The same exception covers `internal/planmarker`: a literal that has to equal
   a heading's text or a fixed part of it, a field label, a value line's prefix,
   or a checkbox's text in an implementation plan (such as `作成ポイント`,
@@ -1176,7 +1173,7 @@ Only the conventions a linter does not check are worth stating:
   `internal/chief/testdata/plans/` and `internal/chief/testdata/requirements/`,
   not Go literals. Reason: the plan and the requirements document are
   Japanese documents, so the literal has to equal their text, as for
-  `high-review-decision.sh`, whose reading the tool's must match for a plan.
+  `internal/planmarker`, whose reading the tool's must match for a plan.
 - The second exception, the status table exception: the chief tool prints
   its status table in Japanese, so the table's fixed words are Japanese
   literals. Scope: the literals of `internal/chief/table.go` that are the
@@ -1287,7 +1284,10 @@ for the agents that read it, and the Antigravity skill entries point here.
   up-to-date `main` checkout; ask the user to reinstall from the PR's branch
   only when that PR raises the tool's protocol number. The development exception and
   the details are in [Developer Tools](docs/dev/conventions/dev_tools.md),
-  Rule 5
+  Rule 5. A main-built tool (today `decide`) is not under this prohibition: a
+  procedure builds and runs it at every call through `origin/main`'s launcher
+  script, as `.claude/commands/_lib/decide-tool.md` says, and never from the
+  work tree
 - Creating, changing, or deleting a record tag (a ref under
   `refs/tags/task-number/` or `refs/tags/adr-number/`) other than through the
   two calls above, by `git push`, `gh api`, or any other means, requires the
```


### 実地確認の記録

-   **AC-24（タスク 0131 完了確認、commit `7f287eb7`、2026-11-30）:**
    ```text
    183:### PR-1 作成ポイント: decision scripts and mapping table for the light role
    198:- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1226
    199:- [x] PR がマージされた
    322:### PR-2 作成ポイント: cross-check procedures, handoff, and the crosscheck command
    337:- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1235
    338:- [x] PR がマージされた
    ```
-   **PR-1 ビルド時間実測（設計書 7.5、2026-11-30、Apple シリコン macOS / Go 1.27.1、負荷平均 3.75〜4.02、commit `43e004ac` 相当の作業ツリーから 5 パッケージ + `go.mod` を隔離ビルド）:**
    -   **空キャッシュ（3 回）:** 1 回目 実時間 2.16 秒（user 6.41 秒、sys 1.43 秒、45 MB）、2 回目 実時間 2.05 秒（user 6.81 秒、sys 1.46 秒、45 MB）、3 回目 実時間 2.68 秒（user 7.90 秒、sys 2.05 秒、45 MB）。
    -   **キャッシュ共有（4 回）:** 1 回目 実時間 1.78 秒（user 6.33 秒、sys 1.55 秒、45 MB）、2〜4 回目 実時間 0.10〜0.12 秒（user 0.11〜0.12 秒、sys 0.11 秒、45 MB 固定）。
    -   あわせて PR-1 開始時の基点 `96a8863ac3ff` でもタスク 0131 の PR-1（#1226）・PR-2（#1235）がともにマージ済みであることを再確認した（AC-24）。
    -   **Go 1.27 telemetry 補足（設計書 決定 9・3.1.4 反映済み）:** Go 1.27 では既定の `local` モードで初回起動時にデタッチした telemetry 子プロセスが一時 `HOME` へ書き込み `rm -rf` 後始末と競合しうるため、隔離 `HOME` 配下の macOS/Linux 双方の telemetry `mode` ファイルへ事前に `off` を書き子プロセス起動を抑止している（AC-04・AC-05 を満たす）。
-   **PR-3 開始前サンドボックス検証（設計書 7.5、決定 19、2026-11-30、`origin/main` = `5d784a7ddb81f2d5446399e7402f09c4ebc21f4e`）:** 利用者が 2 つのハーネスで、サンドボックスを外さずに、呼び出しの 3 行（`git rev-parse --verify 'refs/remotes/origin/main^{commit}'`、`git --no-replace-objects show <commit>:.claude/commands/_lib/decide-launcher.sh > <file>`、`bash <file> --run sandboxcheck-<UTC 時刻> <commit> high-review <PLAN> <TARGET> <BASE>`）を 1 つずつ走らせた。どちらでも、起動スクリプトが `decide` を一時ディレクトリにビルドし、ビルドしたバイナリを走らせた（終了コード `3` にならなかった）。
    -   **Claude Code v2.1.332（サンドボックス有効、`dangerouslyDisableSandbox` なし、ワークツリー `issue-1227`）:** 3 行とも終了コード `0`、標準エラーは空。3 行目（`--run sandboxcheck-20261130T134448Z`、PLAN = 本計画書、TARGET = `3`、BASE = `5d784a7d…`）の標準出力は `NONE all-high`。
    -   **Antigravity CLI 1.5.20（標準のサンドボックス、`BypassSandbox: false`、一時ディレクトリは `/tmp`）:**
        -   **1 回目（ワークツリー `issue-1227`）:** 1 行目と 2 行目が終了コード `128`（`fatal: not a git repository: /Users/issei/git/yt2column/.git/worktrees/issue-1227`、サンドボックスのエラーあり）で、起動スクリプトの検証にならなかった。ワークツリーの git の管理領域が作業ディレクトリの外にあり、標準のサンドボックスが読めないためで、起動スクリプトに限らず、今のスクリプトの取り出しの行も同じところで失敗する。3 行目は、2 行目が作った空のファイルを走らせて終了コード `0` になっただけである。
        -   **2 回目（本体のチェックアウト `/Users/issei/git/yt2column`、`HEAD` = `c3f73dbe`）:** 1 行目と 2 行目は終了コード `0`。3 行目（`--run sandboxcheck-20261130T135210Z`、PLAN = 本計画書、TARGET = `3`、BASE = `5d784a7d…`）は終了コード `0` で、出力（標準出力と標準エラーをまとめたもの）は `RUN` と `high-review-decision: BASE is not the merge-base of origin/main and HEAD` だった。この標準エラーの文は `decide` が書くもの（`internal/decide/high_review.go:176`）で、BASE がその `HEAD` との merge-base でないための契約の失敗（安全側の `RUN`）である。`decide` がビルドされ、走ったことを示す。
    -   **ワークツリーでの扱い（2026-12-01、設計書 1.6 の決定 3）:** Antigravity のワークツリーでは、起動スクリプトの呼び出しを「external git worktree `.git` access」の種類として昇格して走らせることを、人が受け入れた。
-   **AC-21（PR-3 の `make test` を bash 3.2 で、2026-11-30、commit `2f728d94`。2026-12-01 に PR-3 のテストを直した後の `ba3ec5b1` でも同じ方法で走らせ、終了コード `0`）:** スクラッチパッドのディレクトリに `/bin/bash`（`3.2.57(1)-release`）へのシンボリックリンク `bash` を置き、それを `PATH` の先頭にして `make test` を走らせた（`PATH=<dir>:$PATH make test`、`command -v bash` がそのリンクを返すことを確かめた）。終了コード `0`。`cmd/yt2column`（121.6 秒）・`internal/chief`（85.5 秒）・`internal/decide`（7.3 秒）はキャッシュを使わずに走った。
-   **AC-16（PR-1・PR-2 マージと PR-3 `/runplan` 通し実行）:** PR-1（#1244）はマージコミット `d7ba32c4`、PR-2（#1246）は `5d784a7d` で `main` に入った。PR-3 の `/runplan` は、判定をすべて `origin/main` の起動スクリプトがビルドした `decide` で得た（実行の名前 `runplan-20261130T152930Z`）。
    -   **上位モデルのレビューの見込み（ステップ 4.2、`origin/main` = `5d784a7d`）:** `high-review` が `NONE all-high`。
    -   **クロスチェックの起動の入口（`origin/main` = `a6ddad14`）:** `review-records cross-check launch` が `MISSING 5d784a7d…`。
    -   **チェックポイントの入口（`origin/main` = `c4d54fce`）:** 1 回目は `MISSING eb3858dd…`（単独の経路を走らせた）、2 回目は `VALID`。
    -   **「Before the PR」B2（`origin/main` = `c4d54fce`）:** `high-review` が `RUN`。
    -   どの呼び出しも終了コード `0` で、ビルドの失敗（終了コード `3`）はなかった。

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

## 変更履歴

- 2026-11-30 承認（isseis、#1242）
- 2026-12-01 セッション中の再承認：レビューの関門の一覧に入れる判定のツールの範囲を、判定に効く部分に絞ることを決めた（isseis、#1251）
- 2026-12-01 セッション中の再承認：PR-4 で、`chief` の `Requirement`・`RequirementReading` を `planmarker` の型に置き換えず、モデルの振り分けの分類として残すことを決めた（isseis、#1259）
