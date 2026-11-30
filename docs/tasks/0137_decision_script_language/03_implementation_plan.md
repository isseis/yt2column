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

-   [x] `.claude/commands/_lib/decide-tool.md` を作成し、3 行の呼び出し形、`--run <run-id>` の命名と 1 回のコマンド実行内での共有規則、終了コード `3` の停止規則と 4 つの理由（`no-go`・`temp-dir`・`exec`・`go-build`）の対処を記載する（設計書 3.5.1・3.5.2）。
-   [x] 7 つの呼び出し元（`task-pr-handoff.md` 2 箇所、`cross-check-review.md`、`high-review.md`、`runpr.md`、`fixpr.md`、`crosscheck.md`）を設計書 3.5.1・3.5.2 のとおり切り替える（差分は AC-09 の 4 種類に限り、`fixpr.md` には `--no-replace-objects` を足す）。
-   [x] `_context.md`（`:97`・`:158`・`:170`・`:202`・`:222`・`:240`・`:243`）・`pr-review-escalation.md:64`・`local-cli-review.md:332`・`runplan.md`（`:137`・`:173`・`:310`）・`cross-check-review.md:217`・`high-review.md:52`・`fixpr.md`（`:693`・`:706`）・`crosscheck.md:29` のスクリプト名・契約注記の参照先を `decide` サブコマンドと `internal/decide` ソースへ改める（設計書 3.2.1・3.8、§1.2 決定 4）。
-   [x] `.claude/commands/_lib/review-records.sh` を削除する。
-   [x] `.claude/commands/_lib/high-review-decision.sh` を削除する。
-   [x] `.claude/commands/_lib/adr-correction-candidates.sh` を削除する。
-   [x] 同じコミット（または緑を保つ一体の変更）で、`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite` を、3 行の起動スクリプト呼び出し形（`--run <run-id>` 含む）、`_lib/decide-tool.md` 参照、終了コード `3` と 4 理由の対処、`/fixpr` の `--no-replace-objects` を検証する形に改める（設計書 7.3）。

**完了条件:** `make test && make lint && make deadcode` が通り、macOS の `/bin/bash`（3.2）のみが `PATH` にある環境でも `make test` が通る（AC-21）。

#### ステップ 3-4: 規則・文書・ADR の更新と `diff` 検証（設計書 3.6、AC-18〜AC-23）

**変更するファイル:** `docs/dev/conventions/dev_tools.md`、`CLAUDE.md`、`AGENTS.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/translation_glossary.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/chief_architecture.md`、`docs/dev/adr/0014-deterministic-checks-in-go.md`、`docs/dev/adr/0035-language-policy.md`、`docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0050-fable-partial-review.md`、`docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh`（新規）、本計画書

-   [ ] `docs/dev/conventions/dev_tools.md` を更新する：「Kinds of tools」に main ビルド型ツールを追加、Rule 4 に契約変更の例外と契約一覧を追加、Rule 5 に「Main-built tools」を追加し「Cloud sessions」の範囲を限定、Rule 6 を削除（設計書 3.6.1、AC-19）。
-   [ ] 次の規約・文書を更新する（設計書 3.6.2、§1.2 決定 4、AC-19・AC-21〜AC-23）。
    -   `CLAUDE.md`（Tool Execution Safety、Development Notes の bash 4 要件撤去、Go Idioms の 2 スクリプト削除と `chief` 項目の `internal/planmarker` 参照への更新、Declare, don't infer 例外追加、`:255`・`:313` の参照更新）。
    -   `AGENTS.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/translation_glossary.md`、`docs/dev/chief_architecture.md:403`。
    -   `docs/dev/conventions/package_reference.md`（`cmd/decide`・`internal/decide` の行を `dev_tools.md` の main ビルド型ツール節へリンク）。
-   [ ] `ADR-0014:34` と `ADR-0035:29` の食い違い記述を削除する（AC-20）。`ADR-0013`（`:56`・`:61`）と `ADR-0050`（`:100`・`:102`・`:113`・`:116`・`:150`）のスクリプト名を編集上の訂正として `decide` / 判定のツールに改め、コミットメッセージに `Editorial correction:` 行を、PR-3 の説明に `**編集上の訂正（PR の作成、YYYY-MM-DD）:**` 段落を記録する（設計書 3.6.3、`requirements_process.md` §0）。
-   [ ] `docs/tasks/0137_decision_script_language/_checks/check-migration-diff.sh` を作成し、壊し確認と実行結果を §7 の一時スクリプト記録に記録する。あわせて AC-09・AC-19〜AC-23 の記録付き diff 読み取りを §7 に記録する。
-   [ ] PR-3 の説明に、古いブランチの対処（`origin/main` を取り込む、AC-18）、`main` の `decide` が壊れたときの復旧手順（決定 18）、要件書 4.2 の注記読み替え（決定 17）を記載し、PR-3 の `/runplan` 通し実行を §7「実地確認の記録」に残す（AC-16）。

**完了条件:** `make test && make lint && make deadcode` が通り、§7 の一時スクリプト記録と diff 記録が揃っている。

### PR-3 作成ポイント: switch callers, remove decision scripts, and update conventions

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `refactor(0137): 呼び出し元を判定のツールへ切り替え、判定のスクリプトを撤去し規則を更新`

**レビュー観点**: 3 スクリプト削除前の単独テスト削除コミットと `make coverage-compare` 結果 / 呼び出し元 7 箇所の差分限定（AC-09）と終了コード `3` の停止規則 / `dev_tools.md`・`CLAUDE.md`・`AGENTS.md`・ADR・ガードテストの整合と `_checks/check-migration-diff.sh` 結果

**実装モデル要件**: high

**判定理由**: ステップ 3-2〜3-4 がテスト削除とカバレッジ比較・7 呼び出し元の切り替え・3 スクリプト撤去・信頼の境界規則の同時改定（移行とセキュリティの関門に当たるステップ）に該当し、上位モデル未満ではコミット順序の破綻や呼び出し元・規則の取りこぼしを起こすおそれがあるため

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: `chief` の切り替え（PR-4）

#### ステップ 4-1: `internal/chief` の計画書読み取りを `internal/planmarker` へ切り替え（設計書 3.3.3・3.7）

**変更するファイル:** `internal/chief/task.go`、`internal/chief/routing.go`、`internal/chief/snapshot.go`、`internal/chief/task_test.go`、`internal/chief/test_helpers.go`（必要に応じ `internal/chief/request.go`・`resetoffer.go`）、`CLAUDE.md`

-   [ ] `internal/chief/task.go` と `internal/chief/routing.go` のフェンス行読み取り・古い値の表・節と欄の探索・実装モデル要件読み取り・チェックボックス判定を `internal/planmarker` 呼び出しに置き換え、`snapshot.go` と `test_helpers.go`（`testOldValues`）を `planmarker.OldValues` / `planmarker.Reading` に合わせる（設計書 3.3.1）。既存の `chief` テストが通らない食い違いが出た場合は止めて人に尋ねる（決定 4）。
-   [ ] `CLAUDE.md` の「Go Idioms」における `internal/chief/task.go` の日本語リテラル例外を、`chief` に残るリテラルのみに狭める（設計書 3.3.3、AC-22）。

**完了条件:** `go test -tags test -race ./internal/chief ./cmd/chief` が通る。`chief` のプロトコル番号は変更しない。

#### ステップ 4-2: 一致テストの単独削除コミットと `chief` 再インストール案内（設計書 7.4・3.3.3）

**変更するファイル:** `internal/chief/markers_parity_test.go`（削除）、本計画書（AC-22 の diff 記録）

-   [ ] **単独のテスト削除コミット:** `internal/chief/markers_parity_test.go`（PR-3 で `TestMarkerReadingMatchesDecisionScript` から改名した `TestMarkerReadingMatchesDecisionTool`）を単独コミットで削除し、`make coverage-compare BASE=<親のコミット>` の結果をコミットメッセージと PR 説明に記録する（設計書 7.4）。
-   [ ] PR-4 の AC-22 に関する `CLAUDE.md` の記録付き diff 読み取りを §7 に追記する。
-   [ ] マージ後の案内として、利用者に `make install-chief` の再実行を依頼する旨を PR 説明と最終報告に記載する（設計書 3.3.3）。

**完了条件:** `make test && make lint && make deadcode` が通る。

### PR-4 作成ポイント: share planmarker in chief and remove parity test

**対象ステップ**: 4-1 / 4-2

**推奨タイトル**: `refactor(0137): chief の計画書読み取りを internal/planmarker へ切り替え`

**レビュー観点**: `internal/chief` の読み取り置き換えで既存テストと振る舞いが変わらないこと / プロトコル番号を変更しないこと / `markers_parity_test.go` 単独削除コミットの `make coverage-compare` 結果と `CLAUDE.md` 例外縮小

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-1・4-2 が `chief` のモデル振り分けと `**自動送信**`（`hold` の関門）を読む実装を置き換えたうえで唯一の一致テストを削除する段階的移行の最終段に当たり、上位モデル未満では `PlaceAbsent`/`PlaceNoSection` の写像を誤って `hold` を `auto` と読み違えるおそれがあるため

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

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
-   [ ] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4）
-   [ ] PR-4 マージ済み（対象ステップ: 4-1 / 4-2）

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
| AC-15 | `test` | `cmd/yt2column/decide_launcher_test.go::TestDecideLauncherExitCodes`（`no-go`・`temp-dir`・`go-build`・`exec` の終了コード `3`・空標準出力・標準エラー 1 行目）；3 つの `*CallSite` テスト（終了コード `3` での停止と 4 理由の対処記述） | 1, 3 |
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
-   **Breakage record:** （PR-3 の `/runplan` が記入）
-   **Run record:** （PR-3 の `/runplan` が記入）

### Diff records（PR-1・PR-3・PR-4 で `/runplan` が記入）

Diff record (AC-09):

-   Compared paths: `.claude/commands/_lib/task-pr-handoff.md` `.claude/commands/_lib/cross-check-review.md` `.claude/commands/_lib/high-review.md` `.claude/commands/runpr.md` `.claude/commands/fixpr.md` `.claude/commands/crosscheck.md`

Diff record (AC-19):

-   Compared paths: `docs/dev/conventions/dev_tools.md` `CLAUDE.md` `AGENTS.md` `.claude/commands/_lib/harness-antigravity.md` `docs/translation_glossary.md`

Diff record (AC-20):

-   Compared paths: `docs/dev/adr/0014-deterministic-checks-in-go.md` `docs/dev/adr/0035-language-policy.md`

Diff record (AC-21):

-   Compared paths: `CLAUDE.md` `docs/dev/chief_architecture.md`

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
-   PR-4:
    -   Compared paths: `CLAUDE.md`

Diff record (AC-23):

-   Compared paths: `CLAUDE.md`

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
-   **AC-16（PR-1・PR-2 マージと PR-3 `/runplan` 通し実行）:** （PR-3 の `/runplan` が PR-1・PR-2 のマージコミットと実行結果を記入）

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
