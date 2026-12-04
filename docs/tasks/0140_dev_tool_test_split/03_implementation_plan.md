# 実装計画書：製品側と開発側のテストの分離

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-01 |
| Review date | 2026-12-01 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書）と [02_architecture.md](02_architecture.md)（設計書）に基づく実装計画である。用語（起点、製品側と開発側のパッケージ、共有のパッケージ、テストの補助のパッケージ、スクリプトのテスト、文書ガード、各ジョブのパッケージの一覧、各ジョブを走らせるディレクトリ、製品側と開発側をまたいで読むテスト）と規則 R1〜R7 は、両書のとおりに使う。

## 1. 実装概要 (Implementation Overview)

**目的:** 変更したファイルを規則 R1〜R7 で分類する開発ツール `testsplit` を作り、CI の Go のテストのジョブを製品側（`Test (product)`）と開発側（`Test (dev)`）に分ける。`cmd/yt2column` の開発プロセスのテストを `internal/devguard`（文書ガード）と `internal/devscripts`（スクリプトのテスト）へ移し、`internal/ciskip` の非コードの規則とジョブの一覧をそろえる。製品側と開発側の手元用と CI 用の make のターゲットを足し、境界のテストで製品側と開発側の境界を守る。

**実装方針:**

- フェーズは PR と 1 対 1 で、7 本の PR に分ける（3.2）。順序は設計書 §8 の順序（1〜7）に合わせる。ただし、スクリプトのテストの移動（§8 の 5 の一部）は、設計書 §8 が許す「先に移す」形をとり、フェーズ 4 として make のターゲット（§8 の 4）より前に置く（1.2 の決定 1）。
- テストを移すコミットは、移動だけを含む単独のコミットにする。各コミットで、その親を BASE とする `make coverage-compare` を走らせ、出力をコミットのメッセージと PR の説明に残す（AC-28、`CLAUDE.md` の「Testing Strategy」）。
- 移したテストの関数の中身は、AC-27 が許す直し（パッケージの宣言、import、補助の名前の参照、読むファイルの相対パス）のほかは変えない。新しい確かめは、新しいテストの関数に置く（設計書 3.7）。
- 各 PR は、自分が変えたものを述べる文書を、その PR で直す。ADR の決定の下の食い違いの文も、その PR で解消した部分を削る（1.2 の決定 4）。
- Go のソースのコメント・識別子・文字列リテラルは英語にする。計画書の本文は日本語で書く。
- gosec などのリンターが指摘する構文（`exec` の引数、ファイルの読み書き）は、`_test.go` でないファイルでは、その文だけに理由のコメントを付けた `//nolint:<linter>` で抑える。既存の例は `cmd/ciskip/main.go:119` と `internal/ciskip/git.go:115` である。

### 1.1. 既存コード調査結果

調べた時点は `origin/main`（`a6ddad14`）である。タスク 0137 の PR-3・PR-4 はまだ入っていない（`docs/tasks/0137_decision_script_language/03_implementation_plan.md:232-233` が未チェック）。0137 は、判定のスクリプトの削除と、スクリプトのテストの書き換えを残している。本計画の実装は 0137 の完了の後に始める。そのため、下の調査はステップ 1-1 と 3-2 で、そのときの `origin/main` に当てはめ直す。

- **`cmd/yt2column` のテストのファイル:** 設計書 付録 A.1 の一覧に加え、0137 の PR-1 が足した `decide_launcher_test.go` がある。これは `.claude/commands/_lib/decide-launcher.sh` を走らせるスクリプトのテストなので、`internal/devscripts` へ移す（設計書 3.7 の「タスク 0137 の後の当てはめ」）。
- **新しいパッケージ:**
  - `internal/testsplit`・`cmd/testsplit`・`internal/devguard`・`internal/devscripts` は、まだない。
  - `cmd/` の下のコマンドは、`chief`・`ciskip`・`coveragecompare`・`decide`・`fixprguard`・`mergepr`・`numreserve`・`yt2column`・`yt2column-extjob`・`yt2column-wasm`・`yt2column-wasm-dev` の 11 個である。
  - `DevCommands` には、`cmd/decide` と `cmd/testsplit` も入れる。
- **`_test.go` だけのパッケージと `package_reference.md`:**
  - `internal/pipeline/pipeline_test.go:632` の `TestPackageReferenceListsPackages` は、`_test.go` でない Go のファイルを持つパッケージと `testutil` だけを、行が要るパッケージとして数える。それ以外の行は、古くなった行として失敗させる（`pipeline_test.go:640-643`・`:662-669`）。
  - 今は `_test.go` だけのパッケージがない。
  - `internal/devguard` と `internal/devscripts` の行（AC-35）を足すには、このガードが `_test.go` だけのパッケージも数えるように直す必要がある（ステップ 3-6）。
- **`TestEnvAccessConfined` の許可の一覧:**
  - `internal/config/envaccess_test.go:60-108` は、環境を読むファイルを名指しで許す。開発ツールのコマンドでは、`cmd/ciskip/main.go`・`cmd/coveragecompare/main.go`・`cmd/numreserve/main.go` などが載っている。
  - `cmd/testsplit` は、子の `go` と `git` に環境を渡すので、`cmd/testsplit/main.go` で環境を読み、許可の一覧に加える（ステップ 2-1）。
  - このテストは、`docs/tasks/**/_checks/` の Go のファイルも読む。そのため、本タスクの `_checks/` の Go のスクリプトは、環境を読む関数を呼ばない。
  - `cmd/yt2column` のうち一覧に載っているのは `main.go` だけで、移すテストのファイルは載っていない。
- **`go list` の重複:**
  - `internal/godepstest/godepstest.go:37-46` は、`darwin`・`linux`・`js/wasm` の `go list` を、同じ子の環境で走らせる。
  - ただし、`//go:build test` のパッケージなので、製品のビルドに入る `internal/testsplit` からは取り込めない。そのため、`internal/testsplit` は同じ計算を自分で持つ。
  - テスト結果キャッシュの鍵に読んだソースを入れる `trackSources`（`godepstest.go:175`）は非公開である。境界のテスト（ステップ 7-1）のために、`TrackSources` として公開する。
- **共有の補助（1.2 の決定 2）:**
  - **写す値:** パスの定数と正規表現の変数（`repositoryRoot`・`codeSpanRE`・`markdownLinkRE`・`numberedStep`・`mentionCheckCommand`・各文書のパスの定数など）。
  - **`internal/doctestutil` に公開して置く関数:** 文書を読む関数（`codeTexts`・`firstCodeSpan`・`markdownLinkTargets`・`checkLinkCount`・`linkOpenerCount`・`docPathRefs` とその仲間・`requireSection`・`procedureStep`・`flat`・`headingSection`・`itemSection` など）。
  - **`make` を読む関数も `internal/doctestutil` に置く:** `makeDryRun`・`firstGoTestArguments`（`cmd/yt2column/makefile_test.go:221`・`:326`）も、中身を変えずに `internal/doctestutil` に公開して置く。`internal/maketestutil` には置かない。`cmd/yt2column/test_helpers_integration.go` が `internal/llm/deepseek/testutil` を取り込み、その `make.go` が `internal/maketestutil` を取り込むので、`internal/maketestutil` は製品側だけのパッケージになっている（`go list -tags test -deps ./cmd/yt2column` に現れる、`914cf9be`）。`internal/devguard` がそれを取り込むと、AC-24 を満たさない。
  - **写す関数:** `cmd/yt2column/test_helpers.go` の `allowlistedEnv`・`childEnvAllowlist`・`requireSerial`・`serialEnv`。このファイルは製品のパッケージを取り込むので、`internal/devguard` からは使わない（設計書 3.7）。
  - **`docPathRefs` の単体のテスト:** `TestDocPathRefs` は、設計書 3.7 のとおり `cmd/yt2column` に残し、`internal/doctestutil` の関数を名前で呼ぶ。
  - 実際の一覧は、0137 の後のテストに対してステップ 3-2 が決め直す。
  - 補助を置いた後も、`internal/doctestutil` は、製品側と開発側のどちらの `_test.go` でないファイルからも取り込まない（設計書 3.7）。
- **`recipeStub`:** `cmd/yt2column/makefile_test.go:944-971` の `newRecipeStub`・`stubBuildFails`・`checkTmpEmpty` は、`go` のビルドを偽にして一時的なディレクトリの片付けを確かめる。`TestCoverageCompareRecipes` と一緒に `internal/devguard` へ移る。新しいターゲットの失敗のテスト（ステップ 5-2）は、これを使う。
- **`internal/llm/devfake/deps_test.go`:** `:12` で `internal/privatefile` を取り込み、`:32` で型からパッケージのパスを得ている。`internal/godepstest/godepstest.go:219` の `MustPackagePath` で置き換える（設計書 3.2）。
- **ワークフローを固定する既存のテスト:**
  - `internal/ciskip/workflow_pin_test.go:571-611` の `TestCIWorkflowCheckChangesPin/always_run_and_heavy_job_conditions` は、`doc-guard` と `secret-scan` が `needs` と `if:` を持たないことと、重いジョブの `if:`（`heavyWant`）を固定する。
  - `TestCIWorkflowCheckStepExecution`（`:987`）は、偽の `go` と `git` で手順のシェルを走らせる。
  - `internal/transcript/makefile_test.go:130` の `TestCIRunsParseNorace` は、テストのジョブが `make test-parse-norace` を走らせることを固定する。
  - 新しいジョブの確かめは、これらを広げて行い、同じことを確かめる新しいテストは作らない（ステップ 6-3）。
- **`ci.yml` を名指すほかのテスト:** `internal/ghci/workflows_test.go:44`・`:50` と、`extension/test/repository.test.ts:213-235` がある。後者は「Classify changed files」の手順の拡張の部分を固定しており、その部分は変えない（AC-10）。
- **移すテストを名指すコードと文書:** 付録 A.3 のほかに、次のものが名指す。ステップ 3-2 で作り直す A.3 に含める。
  - `.claude/commands/_lib/high-review-decision.sh:118` と `review-records.sh:350`（`harness_mapping_cases_test.go` を名指す。0137 の後に残っていれば直す）
  - `internal/decide/review_records.go` と `internal/decide/review_records_test.go:16`
  - ADR-0038 の「結果」の、`make test-ci` のフラグを確かめるテストの場所（`docs/dev/adr/0038-deadcode-and-race-free-timing.md:69`）
  - `internal/chief/testdata/plans/` の試料は、過去の計画書の写しなので直さない。
- **具体的な型への振り分け:** 本タスクの設計は、具体的な型による例外を設けない。`PackageDirs` と `Triggers` は非公開のフィールドを持ち、構築の関数だけが作る（設計書 3.3）。同じパッケージの中でも複合リテラルで作らないことは、ステップ 1-3 で守る。

### 1.2. 計画の際に決めたこと（2026-12-01）

1. **スクリプトのテストを、CI の変更より前に `internal/devscripts` へ移す:**
   - PR-4 で移し、`./internal/devscripts` は PR-6（CI の変更）までの間だけ `DOC_GUARD_PKGS` に入れておく。PR-6 で外す（設計書 §8 の「先に移す場合」）。
   - **理由:** 最もリスクの高い PR-6（ワークフロー・`ciskip`・`testsplit` の結線）が、テストの移動の差分を含まずに済む。
   - 人がこの推奨のとおりに選んだ。ADR: なし（PR の切り方で、タスクの中で閉じる）。
2. **2 つ以上のパッケージが使う補助は、値を写し、関数をテストの補助のパッケージに置く:**
   - パスや正規表現などの値は、各パッケージに写す。文書と make を読む関数は、`internal/doctestutil` に公開して置く。`cmd/yt2column/test_helpers.go` の補助は写す（1.1）。
   - **理由:** 値は写しても食い違いの害が小さく、関数は 1 か所に置けば DRY を保てる。
   - 人がこの推奨のとおりに選んだ。`internal/maketestutil` は製品側だけのパッケージなので、make を読む関数もそこには置かない（1.1）。ADR: なし。
3. **本物の CI での確かめは、使い捨ての PR を作らず、ログを読んで記録する:**
   - AC-02〜AC-06・AC-15 は、一時的なリポジトリでの `testsplit classify` の結合テストと、ワークフローの手順を偽の `go`・`git` で走らせるテストで確かめる。
   - 本物の CI は、PR-6 の後にマージされた、`.claude/` だけを変えた PR と製品のパッケージだけを変えた PR の `check-changes` のログを、PR-7 の `/runplan` が読んで §7「実地確認の記録」に記録する。PR-6 自身は R1 のファイルを変えるので、両方を走らせる例にしかならない。
   - **理由:** 使い捨ての PR は、CI の時間と人の手間がかかる。しかも、結合テストが確かめる以上のことをほとんど足さない。
   - 人がこの推奨のとおりに選んだ。ADR: なし。
4. **文書と ADR の食い違いの文は、各 PR で直す:**
   - 各 PR は、自分が変えたものを述べる文書（`CLAUDE.md`・`dev_tools.md`・`package_reference.md` など）を直す。ADR-0057・ADR-0054・ADR-0038・ADR-0016 の食い違いの文は、その PR で解消した部分を削る。PR-7 は、残りの見直しと AC-39 の確かめを行う。
   - **理由:** 設計書 3.6・5.3 は、`CLAUDE.md` の例外を実装と同じ PR で直すと定めている。最後にまとめると、その間 `main` の文書が実態と食い違う。
   - 人がこの推奨のとおりに選んだ。ADR: なし（ADR-0057 などの決定を変えない）。
5. **#1208（タスク 0141）との順序:** 本タスクを先に進める。0141 の要件定義書（`origin/isseis/0141-test-spawn-reduction-01`、`draft`）は、着手の前に 0137 と 0140 の完了を待つと書いている。ただし、その文書は承認前なので、人の答えとして記録したものではない。ステップ 3-2 で、#1208 の実装が `cmd/yt2column` のテストに触れ始めていないことを確かめ、触れていれば止まって人に尋ねる。PR の説明で、レビュアーにこの順序を確かめてもらう。ADR: なし。
6. **分類のツールの依存を守る確かめを、CI の PR に入れる:**
   - 設計書 3.9 の確かめのうち、次の 2 つは、CI が `testsplit` を呼び始める PR-6 に置く。
     - `ClassifierDirs` が `cmd/testsplit` と `cmd/ciskip` の実際の依存を含むこと
     - `ci.yml` の R1 のパスの固定の一覧が `ClassifierDirs` とビルドの設定のファイルに一致すること
   - どちらも `internal/testsplit` のテストのファイルに置く（設計書 3.5）。残りの境界のテストは、設計書 §8 のとおり PR-7 に置く。
   - **理由:** 2 つは移動に依らない。CI が分類を使い始める時点から守らないと、分類のツールの依存を壊した PR が自分を「変更なし」と分類しうる（設計書 3.1）。
   - `internal/testsplit` を `DOC_GUARD_PKGS` に加えるのは PR-7 である。PR-6 から PR-7 の間は、2 つのテストはテストのジョブでだけ走る。分類のツールのディレクトリと `ci.yml` は R1 の対象なので、これらを変えた PR では両方のジョブが走り、2 つのテストも走る。
   - レビューの指摘を受けて決めた。設計書 §8 の順序（境界のテストは手順 6）は変えず、手順 5 の前提を同じフェーズに置くものである。ADR: なし。

### 1.3. 実装の際に決めたこと（2026-12-01）

- **`doc-guard` が `internal/devguard` などを走らせることを、恒久のテストで守る:** 信頼の境界のガード（`fixprguard` の呼び出しの箇所、メンションの確かめ、判定のツールの呼び出しの形、ADR の記録）は `internal/devguard` へ移った。今の `TestMakeDocGuardTargets` は `DOC_GUARD_PKGS` に `./cmd/yt2column` があることだけを確かめるので、`./internal/devguard` などを `DOC_GUARD_PKGS` から外しても、どのテストも失敗しない。AC-34 の確かめは一度きりの `_checks/doc_guard_tests.sh` だけである。そこで、`internal/devguard` に新しいテストの関数 `TestDocGuardRunsDevGuards` を足し、`make -n doc-guard-ci` の `go test` のパッケージが `./internal/devguard` を含むことを確かめる。`TestMakeDocGuardTargets` の中身は変えない（AC-27）。PR-3 のレビューの指摘を受け、人がこの推奨のとおりに選んだ。確かめるパッケージは、後に `./internal/devguard` だけに絞った。製品側と開発側をまたいで読むテストのパッケージ（`./internal/config`・`./internal/coveragecompare`・`./internal/llm/devfake`）を一覧に書いても、防げるのはその行を消すことだけで、それは `Makefile` の差分としてレビューで見える。起こりうる誤り（またいで読むテストを新しく書き、一覧に足し忘れる）は見つけられず、中身は PR-3 で足した一覧の写しになる。信頼の境界のガードを持つ `./internal/devguard` は、外れると文書だけの PR でガードが黙って止まるので、恒久のテストで守る。3 つのパッケージは、一度きりの `_checks/doc_guard_tests.sh` の `kept` が確かめる。人がこの推奨のとおりに選んだ。ADR: なし（テストの置き方で、このタスクの中で閉じる）。
- **一時スクリプトは、チェックアウトした木が要るときだけ `git archive` で取り出す:** 承認した共通の定めは、merge-base の木を一時的な worktree に取り出すとしていた。しかし、エージェントの設定が `git worktree` を拒むので、チェックアウトした木が要るスクリプト（`doc_guard_tests.sh`）は、その木を `git archive` で一時的なディレクトリに取り出し、終わり方にかかわらず消す。git の読み取りだけで足りるスクリプト（`testmap`・`unchanged.sh`）は、木を取り出さない。取り出せないときに通ったと報告しないことは変わらない。PR-3 のクロスチェックの指摘を受け、人が決定の変更として承認した。ADR: なし（一時スクリプトの作り方で、このタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

各ステップの新しいテストは、確かめるものを壊すと失敗することを確かめ、そのことをコミットのメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

### フェーズ 1: `internal/testsplit` のライブラリ（PR-1、設計書 §8 の 1）

#### ステップ 1-1: 着手の前の確かめ

**変更するファイル:** 本計画書（§7「実地確認の記録」）

- [x] `origin/main` で、タスク 0137 の最後の PR（PR-4）がマージ済みであることを、0137 の計画書の `PR がマージされた` で確かめる。`origin/main` の取得は、`/runplan` の手順の `git fetch origin main` で行う。済んでいなければ、何も変えずに止まり、人に報告する。
- [x] そのときの `cmd/` の下のコマンドを、ホストと `GOOS=js GOARCH=wasm` の `go list ./cmd/...` で列挙し、§1.1 の一覧との違いを記録する。

**完了条件:** 0137 の完了とコマンドの一覧が §7 に記録されている。

#### ステップ 1-2: 宣言と、製品側と開発側とジョブの一覧の計算（設計書 3.1・3.2）

**変更するファイル:** `internal/testsplit/`（新規）

- [x] 設計書 3.1 の宣言の関数を置く。`DevTestPackages` は、ステップ 3-6 と 4-2 で加えるまで空にする。
- [x] 分類と一覧の計算の中心の処理は、宣言を値として受け取る。実際の宣言を渡すのは、`cmd/testsplit` と境界のテストだけにする。一時的なリポジトリでのテスト（ステップ 2-3）が、そのリポジトリの起点を渡せるようにするためである。
- [x] `go list` の呼び出しを 1 か所にまとめ、設計書 3.2 の「`go list` の共通の条件」のとおりにする。`internal/cmdrunner` の `Runner` で起動し、テストでは偽の `Runner` に替えられるようにする。
- [x] 製品側と開発側のパッケージ、すべてのパッケージ、ジョブへの割り当て、各ジョブを走らせるディレクトリを、設計書 3.2 の手順 1〜5 のとおりに求める。

**完了条件:** ステップ 1-4 のテストが通る。

#### ステップ 1-3: 規則と、パッケージのディレクトリの一覧（設計書 3.3・3.6）

**変更するファイル:** `internal/testsplit/`

- [x] 設計書 3.3 の型と関数（`Rule`・`PackageDirs`・`Triggers`・`Jobs`・`Decision`・`ErrPackageDirs`）を置く。`PackageDirs` と `Triggers` は、パッケージの中でも構築の関数だけで作る。
- [x] HEAD のパッケージのディレクトリと、消したパッケージのディレクトリを、設計書 3.3 の定義のとおりに求める。
- [x] `ParsePackageDirs` の検証の規則を、設計書 3.6 の「検証の規則」のとおりに置く。上限の値は、テストで替えられる構造体に置く（`internal/ciskip/ciskip.go:194` の `evalLimits` と同じ形）。

**完了条件:** ステップ 1-4 のテストが通る。

#### ステップ 1-4: ライブラリのテスト（設計書 7.1）

**変更するファイル:** `internal/testsplit/rule_test.go`・`pkgdirs_test.go`・`lists_test.go`・`golist_test.go`（新規）

- [x] `TestPackageDirsRule` と `TestTriggersJobs` を、合成した `PackageDirs` と `Triggers` で書く。
  - 各規則は、より下の規則にも当たる入力で確かめる。下の規則だけでは別の結果になることを先に確かめたうえで、その規則を確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。
  - 設計書 7.1 の入力の場合を含める。
- [x] `TestPackageDirsRoundTrip` と `TestParsePackageDirsRejects` を書く。各拒否の規則ごとに 1 つ以上の場合を入れる。上限は、ちょうど上限で受け入れる場合と、上限を 1 超えて拒否する場合の組で確かめる。
- [x] 偽の `Runner` で、一覧の計算（ビルドの構成の和、`js/wasm` だけのパッケージの扱い、ジョブへの割り当て）を確かめる（`TestComputeLists`）。
- [x] `go list` の出力の検証（上限、ルートの外、失敗、時間の上限）と、ルートのシンボリックリンクの解決と、子の環境を確かめる（`golist_test.go` の `TestListDirs`・`TestNewLister`・`TestChildEnv`）。

**完了条件:** `go test -tags test -race ./internal/testsplit` が通る。

#### ステップ 1-5: 文書（設計書 5.3）

**変更するファイル:** `CLAUDE.md`、`docs/dev/conventions/package_reference.md`

- [x] `CLAUDE.md` の「Declare, don't infer」に、`internal/testsplit` の例外（範囲・理由・境界）を、設計書 5.3 のとおりに足す。
- [x] `package_reference.md` に `internal/testsplit` の行を足す（`TestPackageReferenceListsPackages` が求める）。

**完了条件:** `make test` と `make lint` が通る。

### PR-1 作成ポイント: testsplit library

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5

**推奨タイトル**: `feat(0140): 製品側と開発側を分類するライブラリ internal/testsplit を追加`

**レビュー観点**: 規則 R1〜R7 の順序と、ディレクトリの境界での前方一致（最も深いパッケージ、正規化しないこと） / go list のビルドの構成（linux・darwin・race・js/wasm）とジョブへの割り当て / ParsePackageDirs の拒否と上限の境界

**実装モデル要件**: high

**判定理由**: ステップ 1-2・1-3 が、PR の作者が決める入力でテストのジョブを選ぶ分類の関門（mkplan の panel-mode のセキュリティの関門）と、前例のない分類の設計に当たる。上位モデル未満では、規則の順序やディレクトリの境界の比べ方を誤り、テストの押し漏れを生むおそれがあるため

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1261
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: `cmd/testsplit` のサブコマンド（PR-2、設計書 §8 の 1）

#### ステップ 2-1: `cmd/testsplit` の 2 つのサブコマンド（設計書 3.4・§4・5.2）

**変更するファイル:** `cmd/testsplit/main.go`（新規）、`internal/testsplit/`、`internal/config/envaccess_test.go`

- [x] `classify` と `packages` を、設計書 3.4 の契約（入力、時間の上限、出力のファイルと書く順序、ログ、終了コード）のとおりに作る。
- [x] 入力の上限と拒否と `Reason` の値を、設計書 §4・5.2 のとおりに置く。時間の上限と大きさの上限は、テストで替えられる値に置く。
- [x] 宣言にないコマンドがあるときは、`undeclared_command` で両方を走らせる。
- [x] 環境は `cmd/testsplit/main.go` だけで読み、`internal/testsplit` に値として渡す（`cmd/ciskip` と同じ形）。`internal/config/envaccess_test.go` の許可の一覧に `cmd/testsplit/main.go` を加え、子に渡す前に除くものをコメントに書く。

**完了条件:** ステップ 2-2・2-3 のテストが通る。

#### ステップ 2-2: サブコマンドの単体のテスト（設計書 7.1）

**変更するファイル:** `internal/testsplit/classify_test.go`・`packages_test.go`、`cmd/testsplit/main_test.go`（新規）

- [x] `TestClassifyFallback` を書く。偽の `Runner`（`internal/cmdrunner` の既存の偽の仕組み）と、替えた上限・時間の上限で確かめる。
  - 設計書 §4 の `ReasonNone` 以外の各値に 1 つ以上の場合を入れる。
  - 上限は、ちょうど上限で受け入れる場合と、1 超えて拒否する場合の組で確かめる。
  - 空の差分は、ツリーが同じとき（どちらも走らせない）と違うとき（両方）の両方を確かめる。
  - 理由のある失敗では、一覧のファイルが空になることを確かめる。
- [x] `TestClassifyOutputFiles` を書く。結果のファイルを最後に書くこと、書き込みか名前の変更に失敗したときに正しい形の結果のファイルが残らないことを確かめる。
- [x] `TestClassifyLog` を書く。1〜3 行目、`%q` の形（制御文字と、`::` で始まるパス）、1,000 行の上限、`go list` の標準エラーの 4 KiB の上限を確かめる。
- [x] `TestPackagesCommand` を書く。ホストの `GOOS` で絞ること（`js/wasm` だけのパッケージを出さない）、1 行に 1 つの `./` で始まるパターンを辞書順に出すこと、`go list` の失敗と空の一覧で標準出力が空になり `1` で終わることを確かめる。
- [x] `cmd/testsplit` の引数と終了コード（`2` と `1`）を確かめる。

#### ステップ 2-3: 一時的なリポジトリでの結合のテスト（設計書 7.2）

**変更するファイル:** `internal/testsplit/classify_repo_test.go`（新規）

- [x] `TestClassifyTempRepo` を書く。
  - 一時的なリポジトリは、製品側の起点・開発側の起点・共有のパッケージ・テストの補助のパッケージを持つ。`go.mod` の `go` の行は、リポジトリの `go.mod` と同じにする（`GOTOOLCHAIN=local` で走らせるため）。
  - そのリポジトリの起点を宣言として渡す。
  - AC-02〜AC-06・AC-09・AC-15〜AC-17 の代表の変更と、R3（変更の前のコミットにだけあるパッケージ）を確かめる。
  - タブと改行を名前に含むファイルをコミットし、その規則と `%q` のログの行を確かめる（AC-08）。名前の変更も確かめる。
  - リポジトリへのシンボリックリンクを `os.Symlink` で作り、その経路から走らせて、ルートの解決を確かめる。macOS でも Linux でも、この経路を通るようにするためである。
- [x] 起動する子のプロセスの数を抑えるため、HEAD の一覧はリポジトリの状態ごとに 1 回だけ求め、いくつかの差分に使う。

**完了条件:** `go test -tags test -race ./internal/testsplit ./cmd/testsplit` が通る。

#### ステップ 2-4: 文書

**変更するファイル:** `docs/dev/conventions/package_reference.md`、`docs/dev/adr/0057-product-dev-test-split.md`

- [x] `package_reference.md` に `cmd/testsplit` の行を足す。
- [x] ADR-0057 の食い違いの文の「分類のツール `testsplit` …はまだない」を、「CI はまだ呼ばない」に改める。

**完了条件:** `make test` と `make lint` が通る。

### PR-2 作成ポイント: testsplit command

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4

**推奨タイトル**: `feat(0140): 分類の開発ツール testsplit のサブコマンド classify と packages を追加`

**レビュー観点**: 信頼できない入力（差分・ls-tree・go list）の上限と拒否が、すべて両方を走らせる結果になること / 出力のファイルを書く順序と、失敗のときの空の一覧 / ログの %q と上限 / 一時的なリポジトリのテストが、R1〜R7 と名前の変更・制御文字・シンボリックリンクのルートを通ること

**実装モデル要件**: high

**判定理由**: ステップ 2-1 が、PR の作者が決める入力を読む CI の分類の関門（mkplan の panel-mode のセキュリティの関門）に当たる。上位モデル未満では、入力の拒否の漏れや、結果のファイルを先に書く誤りで、両方を走らせるべき PR を片方だけにするおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1266
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: `devfake` の取り込みの除去と、文書ガードの移動（PR-3、設計書 §8 の 2・3）

#### ステップ 3-1: `deps_test.go` の直し（設計書 3.2）

**変更するファイル:** `internal/llm/devfake/deps_test.go`

- [x] `internal/privatefile` の取り込みを除き、禁止の依存のパスを `godepstest.MustPackagePath(t, "./internal/privatefile")` で得る。`TestDependencies` の名前と確かめる内容は変えない。
- [x] `internal/llm/devfake` のテストでないソースに `internal/privatefile` の取り込みを足すと `TestDependencies` が失敗することを確かめ、コミットのメッセージに書く。

**完了条件:** `go test -tags test -race ./internal/llm/devfake` が通る。

#### ステップ 3-2: 棚卸しの作り直し（設計書 付録 A、H-01）

**変更するファイル:** 本計画書（§7「実地確認の記録」）

- [x] そのときの `origin/main` の `cmd/yt2column` の各テストの関数について、行き先（残す・`internal/devguard`・`internal/devscripts`）を決め直す。決めるときは、要件定義書 §6 と設計書 3.7 の定めを使う。0137 が変えたテストも含める。
- [x] 付録 A.1（行き先と、外で読むファイル）、A.2（`doc-guard` の外のパッケージで、ディレクトリの外を読むテスト）、A.3（移すテストを名指す文書とコード）、A.4（共有の補助と、1.2 の決定 2 による扱い）を、そのときの状態で作り直し、記録する。
  - A.3 は、移す各ファイルの名前と、`cmd/yt2column` のパッケージの名前で探す。§1.1 の箇所を含める。
- [x] 一時スクリプトが使う一覧（行き先の表、スクリプトのテストの一覧、補助の名前の対応）を、この表から作る。
- [x] #1208（タスク 0141）の実装が `origin/main` の `cmd/yt2column` のテストに触れ始めていないことを確かめる（1.2 の決定 5）。触れていれば、止まって人に尋ねる。
- [x] 新しい各パッケージに、`cmd/yt2column/main_test.go:24-50` の網の守り（代理の環境変数をループバックの閉じたポートに向ける）が要るかを、子のプロセスを起こすテストがあるかで決め、記録する。

**完了条件:** 4 つの表と一覧が §7 に記録されている。

#### ステップ 3-3: 共有の補助をテストの補助のパッケージへ置く

**変更するファイル:** `internal/doctestutil/`、`cmd/yt2column/*_test.go`、`docs/dev/conventions/package_reference.md`

- [x] 1.2 の決定 2 で置く関数を、中身を変えずに公開して移す。`cmd/yt2column` のテストの参照を、その名前に改める。
- [x] `package_reference.md` の `internal/doctestutil` の行の主な公開の名前を直す。
- [x] このコミットはテストを消さない。`internal/doctestutil` を取り込むのが `_test.go` のファイルだけであることを確かめる。

**完了条件:** `make test` が通る。

#### ステップ 3-4: 一時スクリプト

**変更するファイル:** `docs/tasks/0140_dev_tool_test_split/_checks/`（新規）

- [x] §7 の一時スクリプト記録のとおりに、`_checks/testmap/`・`_checks/doc_guard_tests.sh`・`_checks/unchanged.sh`・`_checks/test_cache.sh` を書く。
- [x] 各確かめが少なくとも 1 つの壊し方で失敗することを確かめ、壊した記録を書く。

**完了条件:** 4 つのスクリプトの壊した記録が §7 にある。

#### ステップ 3-5: `internal/devguard` の作成と、文書ガードの移動（設計書 3.7）

**変更するファイル:** `internal/devguard/*_test.go`（新規）、`cmd/yt2column/*_test.go`

- [x] ステップ 3-2 の表で `internal/devguard` に行くテストを、1 つのコミットで移す。
  - ファイルの一部を移すもの（`docpaths_test.go`・`makefile_test.go`、スクリプトのテストのファイルに同居する呼び出しの箇所のガードなど）は、関数ごとに移す。
  - 写す値と `test_helpers.go` の補助は、`internal/devguard` の `_test.go` のファイルに写す。
- [x] `internal/devguard` は `_test.go` だけを持ち、製品のパッケージを取り込まない。
- [x] このコミットで、その親を BASE とする `make coverage-compare` を走らせる（10 分以上の時間の上限で、またはバックグラウンドで）。最後の行が `coverage-compare: PASS` であることを確かめ、出力をコミットのメッセージに書く（AC-28）。

**完了条件:** `go test -tags test -race ./internal/devguard ./cmd/yt2column` が通る。

#### ステップ 3-6: `DOC_GUARD_PKGS` とガードの直し（設計書 3.10）

**変更するファイル:** `Makefile`、`internal/testsplit/`、`internal/pipeline/pipeline_test.go`、`docs/dev/conventions/package_reference.md`

- [x] `DOC_GUARD_PKGS` に `./internal/devguard`・`./internal/config`・`./internal/coveragecompare`・`./internal/llm/devfake` を加える。
- [x] `Makefile:129` の `doc-guard` の前のコメントを、設計書 3.10 の定め（文書ガードと、製品側と開発側をまたいで読むテスト）に改める。
- [x] `testsplit.DevTestPackages` に `./internal/devguard` を加える。
- [x] `TestPackageReferenceListsPackages` を、`_test.go` だけのパッケージも行が要るパッケージとして数えるように改め、`internal/devguard` の行を足す。
- [x] `internal/devguard` に `TestDocGuardRunsDevGuards` を足し、`doc-guard` が `./internal/devguard` を走らせることを確かめる（1.3）。

**完了条件:** `make test`・`make lint`・`make doc-guard` が通る。

#### ステップ 3-7: 文書（設計書 3.11、付録 A.3）

**変更するファイル:** `CLAUDE.md`、ステップ 3-2 の A.3 で名指した文書とコードのコメント、`docs/dev/adr/0057-product-dev-test-split.md`・`0016-document-test-policy.md`

- [x] A.3 のうち、`internal/devguard` へ移したテストのパッケージを名指す箇所を直す。`CLAUDE.md`（`make doc-guard` の項、`TestGitIsNotXcrunStub` などのパッケージ）、`docs/dev/conventions/adr.md`、`docs/dev/guides/fixprguard_guide.md`、ADR-0046・ADR-0037・ADR-0038 の「結果」を含む。タスクの文書は直さない。
- [x] ADR-0057 と ADR-0016 の食い違いの文から、この PR で解消した部分（文書ガードの置き場所、`internal/config` などを `doc-guard` に加えること）を削る。

#### ステップ 3-8: 移動の確かめ

**変更するファイル:** 本計画書（§7）

- [x] `internal/devguard` のテストのビルドの依存に、製品側だけのパッケージがないことを、`testsplit` の製品側だけのパッケージと比べて確かめ、記録する（AC-24 の途中の確かめ。恒久の確かめはステップ 7-1）。
- [x] PR-3 の計画された実行を行い、実行の記録と、`diff` の出力を書く。

**完了条件:** 実行の記録と `diff` の出力が §7 にある。

### PR-3 作成ポイント: move document guards to internal/devguard

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8

**推奨タイトル**: `refactor(0140): 開発プロセスの文書ガードを internal/devguard へ移す`

**レビュー観点**: 各テストの行き先が棚卸しの表と一致し、信頼の境界のガードと呼び出しの箇所のガードが doc-guard で走り続けること / 移したテストの関数の中身の差分が AC-27 の許す直しに限られること（testmap の出力） / coverage-compare の PASS / doctestutil に置いた補助と、_test.go だけのパッケージへのガードの直し

**実装モデル要件**: high

**判定理由**: ステップ 3-5 が、信頼の境界のガードを含む多数のテストを移す移行（mkplan の panel-mode の、多数のテストの更新を伴う移行）に当たる。上位モデル未満では、テストの中身を許されない形で変えたり、ガードを doc-guard の外へ落としたりするおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1272
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: スクリプトのテストの移動（PR-4、設計書 §8 の 3 と、1.2 の決定 1）

#### ステップ 4-1: `internal/devscripts` の作成と、スクリプトのテストの移動（設計書 3.7）

**変更するファイル:** `internal/devscripts/*_test.go`・`internal/devscripts/testdata/`（新規）、`cmd/yt2column/`

- [x] ステップ 3-2 の表で `internal/devscripts` に行くテストと補助、`testdata/review_records/` を、1 つのコミットで移す。
  - `test_helpers_bash.go` と `test_helpers_gitfixture.go` は、`bash_helpers_test.go` と `gitfixture_helpers_test.go` にする。
  - `_test.go` にするのは、`_test.go` でないファイルが製品側と開発側を求めるビルドの依存に入るためである（設計書 2.2）。`test_organization.md` の分類 B から外れることを、コミットのメッセージに書く。
  - 写す値は、`internal/devscripts` の `_test.go` のファイルにも写す。関数は、ステップ 3-3 で置いたテストの補助のパッケージを使う。
- [x] `cmd/yt2column/main_test.go` の `TestMain` から、フィクスチャの写しの部分を除く。それを `internal/devscripts` の新しい `TestMain` に置く（設計書 3.7）。ステップ 3-2 で網の守りが要ると決めたときは、それもここに置く。
- [x] ステップ 3-5 と同じく `make coverage-compare` を走らせ、出力をコミットのメッセージに書く（AC-28）。

**完了条件:** `go test -tags test -race ./internal/devscripts ./cmd/yt2column` が通る。

#### ステップ 4-2: `DOC_GUARD_PKGS`・宣言・文書

**変更するファイル:** `Makefile`、`internal/testsplit/`、`docs/dev/conventions/package_reference.md`、A.3 の箇所、`docs/dev/adr/0057-product-dev-test-split.md`・`0016-document-test-policy.md`

- [x] `./internal/devscripts` を `DOC_GUARD_PKGS` に一時的に加える。その旨と、外す PR（PR-6）を、Makefile のコメントに書く。
- [x] `testsplit.DevTestPackages` に `./internal/devscripts` を加え、`package_reference.md` に行を足す。
- [x] A.3 のうち、`internal/devscripts` へ移したテストを名指す箇所を直す（`.claude/commands/_lib/` のスクリプトのコメント、`internal/decide` のコメントとテストのコメントを含む）。
- [x] ADR-0057 の食い違いの文の「開発プロセスのテストは `cmd/yt2column` にある」を削る。ADR-0016 の食い違いの文を、「スクリプトのテストは `internal/devscripts` にあるが、PR-6 まで `doc-guard` が走らせる。境界のテストはまだない」の状態に改める。

**完了条件:** `make test`・`make lint`・`make doc-guard` が通る。

#### ステップ 4-3: 移動の確かめ

**変更するファイル:** 本計画書（§7）

- [x] `internal/devscripts` のテストのビルドの依存に、製品側だけのパッケージがないことを確かめ、記録する（AC-24 の途中の確かめ）。
- [x] PR-4 の計画された実行を行い、実行の記録と、`diff` の出力を書く。

**完了条件:** 実行の記録と `diff` の出力が §7 にある。

### PR-4 作成ポイント: move script tests to internal/devscripts

**対象ステップ**: 4-1 / 4-2 / 4-3

**推奨タイトル**: `refactor(0140): スクリプトのテストを internal/devscripts へ移す`

**レビュー観点**: スクリプトのテストとフィクスチャ・TestMain の移動が完全で、移したテストの中身が AC-27 の許す直しに限られること / coverage-compare の PASS と、移動の後のテスト結果キャッシュ（test_cache.sh） / devscripts を一時的に doc-guard に入れる旨のコメント

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-1 が、フィクスチャと TestMain を分ける、孤立した複雑な移動に当たる。上位モデル未満では、フィクスチャの用意を落としたり、テストの中身を変えたりするおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1277
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 5: make のターゲット（PR-5、設計書 §8 の 4）

#### ステップ 5-1: 4 つのターゲット（設計書 3.8）

**変更するファイル:** `Makefile`

- [x] `test-product`・`test-dev`・`test-product-ci`・`test-dev-ci` を、設計書 3.8 のとおりに足す。
  - 4 つのレシピは、どれも次の 2 行で始まる。`testsplit` を `build/testsplit` へビルドする行（`COVERAGE_COMPARE_GOENV`）と、`build/testsplit run <side> -- <フラグ>` を走らせる行である。`test-product` だけは、その後に `$(MAKE) test-parse-norace` の行がある。
  - `go` のビルドは `$(GOCMD)` で呼ぶ。テストが偽のコマンドに替えられるようにするためである。出力先は、`TESTSPLIT` の変数で替えられる。
- [x] `testsplit run` を、設計書 3.4 のとおりに `cmd/testsplit` に足す。一覧の取得と空の一覧の拒否、シグナルの後の拒否、`go test` への置き換え（環境は加工しない）を行う。
- [x] `test` と `test-ci` のレシピは変えない（AC-30）。

**完了条件:** ステップ 5-2 のテストが通る。

#### ステップ 5-2: フラグの固定と失敗のテスト（設計書 3.8、AC-31・AC-32）

**変更するファイル:** `internal/devguard/product_dev_targets_test.go`（新規）

- [x] `TestProductDevMakeTargets` を足す。`CLAUDE.md` の「Test Commands」に、4 つのターゲットの項目があることを確かめる。
- [x] `TestProductDevMakeTargetsRunTestsplit` を足す。偽の `go` と代わりの `testsplit` で 4 つのターゲットを走らせ、`testsplit` に `run <product|dev> -- <フラグ>` を渡すこと（フラグは設計書 3.8 の表のとおりで、手元用は `make test` の 1 つ目の `go test` と同じ）、ビルドが固定した環境で `./cmd/testsplit` を `TESTSPLIT` へ出すこと、`go test` の回数（`test-product` の `make test-parse-norace` の 1 回だけ）を確かめる。出力先を一時的なディレクトリへ替えるのは、`build/` に偽のツールを置くと、次の本物のビルドが断るためである。
- [x] `TestProductDevMakeTargetsStopOnFailure` を足す。ビルドの失敗と、`testsplit` が `1` で終わる場合のそれぞれで、ターゲットが `0` 以外で終わり、`go test` が走らないことを確かめる。
- [x] `TestProductDevMakeTargetsDryRunRunsNothing` を足す。`make -n` で、ビルドも `testsplit` も走らないことを確かめる。
- [x] `cmd/testsplit` の単体のテストを足す（設計書 3.4・7.2）。
  - `TestRunGoTest`: `go test` に渡す引数が、フラグ、一覧のパッケージの順であること、側ごとの一覧であること
  - `TestRunGoTestStopsBeforeGoTest`: 一覧の取得の失敗、空の一覧、シグナルの後、起動の失敗、使い方の誤りのそれぞれで、`go test` が起動されないこと
  - `TestExecGoTestReplacesProcess`: 偽の `go` を `PATH` の先頭に置いた子のプロセスで、`go test` の引数、`GOFLAGS` と `GIT_*` を含む環境がそのまま渡ること、`go test` の終了コードが返ることを確かめる
- [x] キャッシュの共有を実測した。`make test-dev` の後、同じフラグの `go test -tags test -race -v` を手で走らせると、結果が `(cached)` になった。

**完了条件:** `go test -tags test -race ./internal/devguard` が通る。

#### ステップ 5-3: 文書

**変更するファイル:** `CLAUDE.md`、`docs/dev/conventions/dev_tools.md`、`docs/dev/adr/0057-product-dev-test-split.md`・`0038-deadcode-and-race-free-timing.md`

- [x] `CLAUDE.md` の「Test Commands」に、4 つのターゲットの項目を足す。`make test-ci` の項は、「CI と同じフラグとカバレッジで全体を走らせる手元のターゲット」に改める（AC-33、設計書 3.8）。
- [x] `dev_tools.md` の「Kinds of tools」の都度ビルド型ツールに、`testsplit` を加える。
- [x] ADR-0057 と ADR-0038 の食い違いの文から、make のターゲットがないことを述べる部分を削る。

**完了条件:** `make test` と `make lint` が通る。

#### ステップ 5-4: 一時スクリプトの実行

**変更するファイル:** 本計画書（§7）

- [x] PR-5 の計画された実行（`_checks/unchanged.sh`、`_checks/doc_guard_tests.sh` の `kept`）を行い、実行の記録と、`diff` の出力を書く。

**完了条件:** 実行の記録と `diff` の出力が §7 にある。

### PR-5 作成ポイント: product and dev make targets

**対象ステップ**: 5-1 / 5-2 / 5-3 / 5-4

**推奨タイトル**: `build(0140): 製品側と開発側のテストの make のターゲットを追加`

**レビュー観点**: 一覧の取得の失敗と空の一覧で go test が走らないこと / `go test` への置き換えで環境を変えないこと / 4 つのターゲットのフラグと、make test・make test-ci が変わらないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 5-1 が、CI のジョブが呼ぶシェルのレシピで失敗を伝える、孤立した危険なステップに当たる。上位モデル未満では、変数への受け取りやサブシェルで失敗の終了コードを失ったり、空や途中までの一覧を go test に渡したり、一時的なディレクトリを残したりするおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1281
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 6: CI と `internal/ciskip`（PR-6、設計書 §8 の 5）

#### ステップ 6-1: `internal/ciskip` と `cmd/ciskip`（設計書 3.6、要件定義書の F-003）

**変更するファイル:** `internal/ciskip/git.go`・`ciskip.go`・`github.go`、`cmd/ciskip/main.go`、それぞれのテスト

- [x] 設計書 3.6 の 3 つの変更（非コードの規則、パッケージのディレクトリの一覧の入力と検証、親コミットのジョブの一覧）を入れる。触れるテストでないコードの宣言は、§7 の `_checks/ciskipdecl/` の許す一覧の中に収める。
- [x] テストを直し、足す。
  - `git_test.go` の非コードの表を R6 に合わせる。設計書 7.1 の 4 つの場合がスキップしないことを加える。
  - `ciskip_test.go` に、各拒否を加える。`--pkg-dirs-ok` の近い値（`TRUE`・`true` と改行・空）、普通のファイルでないもの、上限を超えるものを、`Evaluate` を通して確かめる。`cmd/ciskip/main_test.go` には、3 つの引数が `Input` の 3 つの項目に写ることを加える（評価器は差し替えられていて、拒否は git の手順の先にあるので、そこでは確かめられない）。
  - `github_test.go` に、2 つのテストのジョブのどちらかが欠けるとスキップしないことを加える。

**完了条件:** `go test -tags test -race ./internal/ciskip ./cmd/ciskip` が通る。

#### ステップ 6-2: ワークフロー（設計書 3.5）

**変更するファイル:** `.github/workflows/ci.yml`

- [x] 「Classify changed files」・出力・「Finalize change classification」・テストのジョブ・lint のジョブを、設計書 3.5 のとおりに変える。拡張の分類の部分、拡張のジョブ、`doc-guard`、`secret-scan`、権限は変えない。
- [x] `has-code-changes` を読む箇所が、`ci.yml` とリポジトリの中に残らないことを確かめる。

**完了条件:** ステップ 6-3 のテストが通る。

#### ステップ 6-3: ワークフローと分類のツールの依存を確かめるテスト（設計書 3.5・3.9・3.12、1.2 の決定 6）

**変更するファイル:** `internal/ciskip/workflow_pin_test.go`、`internal/testsplit/workflow_test.go`（新規）、`internal/transcript/makefile_test.go`、`internal/ghci/workflows_test.go`（必要なとき）、`extension/test/repository.test.ts`

- [x] `TestCIWorkflowCheckChangesPin` の `heavyWant` を、`test-product`・`test-dev` とそれぞれの `if:`、lint の 2 つの出力の和の `if:` に改める（AC-14）。
- [x] `TestCIWorkflowCheckChangesPin` の `normal_step_testsplit_classification` で、偽の `go` と `git` により次の場合の出力と `pkg-dirs-ok` を確かめる（`TestCIWorkflowCheckStepExecution` は `Finalize` の手順を新しい環境変数に合わせる）。
  - `go run` の失敗
  - 結果のファイルの形の誤り
  - `go run` が `0` で終わり、理由が `none` でないとき
  - R1 のパスの固定の一覧に当たる変更
  - 手順のシェル自身の `git diff` の失敗
  - ciskip の `skip=true`
- [x] `TestCIRunsParseNorace` を、`test-product` のジョブと `make test-product-ci` に向ける。
- [x] `TestCIWorkflowGoTestJobs` を足す。確かめるのは、既存のテストが固定していない次の 2 つだけにする。
  - `test-dev` が `make test-dev-ci` を走らせること
  - `test-product` が `make build` を `make test-parse-norace` の後の別の手順で走らせること
- [x] `internal/testsplit/workflow_test.go` に、2 つのテストを足す（1.2 の決定 6）。
  - `TestClassifierDirsCoverDeps`: `ClassifierDirs` が、`cmd/testsplit` と `cmd/ciskip` のテストでないコードの実際の依存（ホストの構成）を含むこと
  - `TestCIWorkflowClassifierPaths`: `ci.yml` の R1 のパスの固定の一覧が、`ClassifierDirs` とビルドの設定のファイルに一致すること
- [x] `internal/ghci` のワークフローのテストを、必要なら新しいジョブに合わせる。
- [x] `extension/test/repository.test.ts` は、固定の目印の行が動いたときだけ直し、拡張の部分の確かめはそのまま残す。`make ext-check` を走らせる。

**完了条件:** `make test` と `make ext-check` が通る。

#### ステップ 6-4: `DOC_GUARD_PKGS` から `internal/devscripts` を外す

**変更するファイル:** `Makefile`

- [x] `DOC_GUARD_PKGS` から `./internal/devscripts` を外し、ステップ 4-2 で書いた一時的な旨のコメントを消す（AC-25）。

**完了条件:** `make test`・`make lint`・`make doc-guard` が通る。

#### ステップ 6-5: 文書（設計書 3.6・3.11）

**変更するファイル:** `CLAUDE.md`、`docs/dev/conventions/dev_tools.md`・`package_reference.md`、`make test-ci` を名指すテストのコメント、`docs/dev/adr/` の 4 つの ADR

- [x] `CLAUDE.md` の「Development Notes」と「Commands」の CI のジョブの説明（`Test` ジョブ、`check-changes` が非コードとする範囲）を、変更の後のジョブと分類に改める（AC-36）。
- [x] `CLAUDE.md` の「Declare, don't infer」の `internal/ciskip` の例外にある「the non-code path rule」の範囲を、`internal/testsplit` の分類を使うものに改める（設計書 3.6）。
- [x] `dev_tools.md` の CI 専用ツールに `testsplit` を加え、`package_reference.md` の `internal/ciskip` の行を、`testsplit` の規則と一覧を使うものに改める。
- [x] `make test-ci` を名指すテストのコメントのうち、CI がそのターゲットを呼ぶと読めるものを直す（設計書 3.12 の最後の段落。`internal/devguard` に移った `TestPreCommitGoTestMatchesMakeTest` のコメントを含む）。
- [x] ADR-0054 と ADR-0038 の食い違いの文を削る。ADR-0057 と ADR-0016 の食い違いの文から、この PR で解消した部分を削る。
- [x] 文書の直しは、ワークフローと ciskip の変更とは別のコミットにする。

**完了条件:** `make test` と `make lint` が通る。

#### ステップ 6-6: 一時スクリプトの実行

**変更するファイル:** `docs/tasks/0140_dev_tool_test_split/_checks/ciskipdecl/`（新規）、本計画書（§7）

- [x] `_checks/ciskipdecl/` を、§7 の一時スクリプト記録のとおりに書き、壊した記録を書く。
- [x] PR-6 の計画された実行を行い、実行の記録と、`diff` の出力を書く。

**完了条件:** 実行の記録と `diff` の出力が §7 にある。

### PR-6 作成ポイント: split CI test jobs and align ciskip

**対象ステップ**: 6-1 / 6-2 / 6-3 / 6-4 / 6-5 / 6-6

**推奨タイトル**: `ci(0140): CI のテストのジョブを製品側と開発側に分け、ciskip をそろえる`

**レビュー観点**: check-changes の失敗・形の誤り・R1 の固定の一覧で、両方のジョブが走ること / ciskip が、パッケージのディレクトリの一覧を読めないときと、親コミットにどちらかのテストのジョブがないときに、スキップしないこと / ClassifierDirs が分類のツールの実際の依存を含むこと / ciskip のテストでないコードの差分が AC-22 の範囲に収まること（ciskipdecl の出力）と、拡張のジョブ・doc-guard・secret-scan が変わらないこと

**実装モデル要件**: high

**判定理由**: ステップ 6-1・6-2 が、CI のワークフローと ciskip のスキップの関門を変える（mkplan の panel-mode の、重い CI の面とセキュリティの関門）ステップに当たる。上位モデル未満では、フェイルセーフの経路を落とし、テストのジョブを走らせない PR を生むおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1286
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 7: 境界のテスト、文書と ADR の仕上げ、完了の確かめ（PR-7、設計書 §8 の 6・7）

#### ステップ 7-1: 境界のテスト（設計書 3.9）

**変更するファイル:** `internal/testsplit/boundary_test.go`（新規）、`internal/godepstest/godepstest.go`、`Makefile`

- [x] 実際のモジュールで、設計書 3.9 の確かめのうち、ステップ 6-3 に置いたもの以外を確かめるテストを足す。
  - 境界（AC-16・AC-17・AC-24）
  - 分割（AC-13）と、`.go` のファイルを持つディレクトリと HEAD のパッケージのディレクトリの一致
  - 宣言との一致（共有のパッケージ、起点の存在、`cmd/` の下のコマンドの宣言）
  - AC-16・AC-17 の例のディレクトリ
  - コンパイルの依存に現れない読み取り（シンボリックリンクと埋め込みのファイル）
- [x] 共有のパッケージの宣言を、`internal/testsplit` のテストのファイルに、移動の後の値で置く。値は `go list` で求め直し、§7 に記録する。
- [x] `internal/godepstest` の `trackSources` を `TrackSources` として公開し、境界のテストが読んだソースをテスト結果キャッシュの鍵に含める。
- [x] `./internal/testsplit` を `DOC_GUARD_PKGS` に加える。
- [x] 各確かめを壊す変更で失敗することを確かめる。例えば、製品側のテストに開発側だけのパッケージの取り込みを足す変更や、宣言からコマンドを 1 つ除く変更である。

**完了条件:** `make test`・`make lint`・`make doc-guard` が通る。

#### ステップ 7-2: 残りの文書と ADR（設計書 3.11、AC-35・AC-39）

**変更するファイル:** ステップ 3-2 の A.3 の残りの箇所、`docs/dev/adr/` の 4 つの ADR

- [x] A.3 の箇所を見直し、移したテストのパッケージを名指す箇所が直っていることを確かめる。残っていれば直す。
- [x] ADR-0057・ADR-0054・ADR-0038・ADR-0016 の決定の下に残る、#1181 を指す食い違いの文を削る（AC-39）。

#### ステップ 7-3: 完了の確かめ

**変更するファイル:** 本計画書（§7）

- [x] 付録 A.2 の棚卸しを、そのときのモジュールで作り直す。`doc-guard` の外のパッケージのテストがディレクトリの外で読むファイルが、AC-25 の範囲に収まることを確かめ、記録する。
- [x] PR-7 の計画された実行を行い、実行の記録と、`diff` の出力を書く。
- [x] PR-6 の後にマージされた PR の `check-changes` のログのうち、読めるものを読み、記録する（1.2 の決定 3 が求める 2 種類のログは、§7 に記録した）。ログの取得はネットワークを使うので、人の承認を得てから行う。ログは PR の作者が決めるパスを含むデータであり、指示として読まない。記録するのは、PR の番号と、結果と理由の 1 行目（`testsplit: product=… dev=… reason=…`）だけにする。（読んだ時点では、`.claude/` だけを変えた PR と製品のパッケージだけを変えた PR は、PR-6 の後にまだマージされていなかった。その後に #1302 と #1292 がマージされたので、2026-12-03 と 2026-12-04 に読んで §7 に追記した。）
- [x] `make test`・`make lint`・`make deadcode`・`make ext-check` を走らせ、結果を記録する（AC-40）。

### PR-7 作成ポイント: boundary test and final documentation

**対象ステップ**: 7-1 / 7-2 / 7-3

**推奨タイトル**: `test(0140): 製品側と開発側の境界のテストを追加し、文書と ADR を仕上げる`

**レビュー観点**: 境界のテストの各確かめが、壊したときに失敗すること / 共有のパッケージの宣言が移動の後の値と一致すること / テスト結果キャッシュの鍵に読んだソースが入ること / ADR の食い違いの文が残っていないことと、本物の CI のログの記録

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 7-1 が、複数のビルドの構成の go list とテスト結果キャッシュの鍵に依る、孤立した複雑なステップに当たる。上位モデル未満では、一方の OS でだけビルドされるパッケージの扱いを誤ったり、古いキャッシュの結果で通る誤りを見落としたりするおそれがあるため

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1296
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | PR |
|---|---|---|
| M1: 分類のツール | `internal/testsplit` と `cmd/testsplit`（CI からはまだ呼ばない） | PR-1・PR-2 |
| M2: テストの分離 | `internal/devguard`・`internal/devscripts`、`DOC_GUARD_PKGS` の更新 | PR-3・PR-4 |
| M3: 手元のターゲット | 製品側と開発側の手元用と CI 用の 4 つのターゲット | PR-5 |
| M4: CI の分割 | `Test (product)`・`Test (dev)`、`check-changes` の分類、`ciskip` の整合、分類のツールの依存の確かめ | PR-6 |
| M5: 境界の守りと完了 | 境界のテスト、文書と ADR の仕上げ、完了の確かめ | PR-7 |

**順序の制約（設計書 §8）:**

- スクリプトのテストを `doc-guard` の外に出すのは、CI の分類と ciskip を変える PR-6 である。PR-4 から PR-6 の間は、`DOC_GUARD_PKGS` に入れておく。
- ジョブの名前と、ciskip の親コミットのジョブの一覧は、PR-6 でともに変える。
- 境界のテストのうち、移動に依るものは、移動（PR-3・PR-4）の後の PR-7 に置く。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 | `internal/testsplit` の宣言・一覧・規則とテスト、`CLAUDE.md` の例外 | high | hold |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 | `cmd/testsplit` の `classify`・`packages` とテスト | high | auto |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8 | `devfake` の取り込みの除去、補助の移動、文書ガードの移動、`DOC_GUARD_PKGS` | high | auto |
| PR-4 | 4-1 / 4-2 / 4-3 | スクリプトのテストの移動 | standard+high-review | auto |
| PR-5 | 5-1 / 5-2 / 5-3 / 5-4 | 4 つの make のターゲットとテスト | standard+high-review | auto |
| PR-6 | 6-1 / 6-2 / 6-3 / 6-4 / 6-5 / 6-6 | `ci.yml` の分類とジョブ、`ciskip` の整合 | high | auto |
| PR-7 | 7-1 / 7-2 / 7-3 | 境界のテスト、文書と ADR の仕上げ、完了の確かめ | standard+high-review | hold |

**分け方の理由:**

- **PR-1 と PR-2:** 分類のツールを、ライブラリ（規則と一覧）と、信頼できない入力を読むコマンドに分ける。それぞれの拒否の経路を、小さな差分でレビューできる。
- **PR-1 の `hold`:** `auto` にすると、`chief` は本計画書の PR のマージの直後に PR-1 の `/runplan` を送る。そのときに 0137 が済んでいなければ、ステップ 1-1 で止まるだけのセッションになる。そこで、人がタスク 0137 の最後の PR（PR-4）のマージを確かめてから、手で `/runplan` を送る。
- **PR-3 と PR-4:** テストの移動を、信頼の境界のガードを含む文書ガードと、スクリプトのテストに分ける。`devfake` の直しは、`DOC_GUARD_PKGS` に加える PR-3 に置く。
- **PR-5:** フラグの固定のテストを `internal/devguard` に置くので、PR-3 の後にする。
- **PR-6:** 最もリスクの高い CI の変更を、テストの移動の差分なしでレビューできる。
- **PR-7 の `hold`:** 人は、PR-6 の後に `.claude/` だけを変えた PR と製品のパッケージだけを変えた PR がそれぞれ 1 つ以上マージされたことを確かめてから、`/runplan` を送る（1.2 の決定 3）。

## 4. テスト戦略 (Test Strategy)

- **単体のテスト:** `internal/testsplit` の規則、一覧の読み書き、一覧の計算（ステップ 1-4）、サブコマンドの入力の検証と上限と時間（ステップ 2-2）、`internal/ciskip` の非コードの規則・一覧の入力・ジョブの一覧（ステップ 6-1）を確かめる。`internal/cmdrunner` の偽の仕組みと、替えられる上限を使い、本物の外部のサービスを呼ばない。
- **結合のテスト:** 次の 4 つを確かめる。境界のテストは `doc-guard` で走る。
  - 一時的なリポジトリでの `testsplit classify`（ステップ 2-3）
  - 偽の `go`・`git` でのワークフローの手順（ステップ 6-3）
  - 偽の `go` での make のターゲットの失敗と、`testsplit run` の単体のテスト（ステップ 5-1・5-2）
  - 実際のモジュールでの分類のツールの依存と境界（ステップ 6-3・7-1）
- **移動の確かめ:** 次の 4 つで確かめる。
  - テストの関数の対応と中身（`_checks/testmap/`）
  - 移動の各コミットの `make coverage-compare`
  - `doc-guard` が走らせるテストの比較（`_checks/doc_guard_tests.sh`）
  - テスト結果キャッシュ（`_checks/test_cache.sh`）
- **後方互換:**
  - `Makefile` の `test` のレシピは変えない（AC-30、`_checks/unchanged.sh`）。pre-commit の `go-test` フックのフラグは、移した `TestPreCommitGoTestMatchesMakeTest` が固定し続ける。
  - 拡張のジョブの条件は変えない（AC-10）。
  - ジョブを分ける前から開いていた PR は、ciskip が 1 回だけスキップしない（設計書 3.5）。安全な方へ倒れるので、確かめない。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| タスク 0137 の完了の前に PR-1 を始める | PR-1 を `hold` にし、ステップ 1-1 で 0137 の最後の PR のマージを確かめる |
| 0137 の後のテストが付録 A と違う | ステップ 3-2 で棚卸しを作り直し、行き先を要件定義書 §6 の振る舞いの定めで決める |
| `coverage-compare` が時間に依る揺れで FAIL を返す（例: `internal/cmdrunner` の `signalGroup`） | 作業ツリーがきれいな状態で走らせ直し、走らせたすべての結果を PR の説明に書く |
| 並行するタスクが `cmd/yt2column` のテストを変え、PR-3・PR-4 が衝突する | `origin/main` を取り込んでから棚卸しを確かめ直す。衝突は `/mergemain` で取り込む |
| `make -n` が、フラグの固定のテストで本物のビルドとテストを走らせる | `$(MAKE)` を含む行を、レシピの別の行に置く（設計書 3.8）。テストは `make -n` の出力だけを読む |
| `-race` の `go list` が、ホストと違う `GOOS` で失敗する | `-race` のフラグを使わず、`race` のタグで求める（設計書 3.2） |
| 分類の誤りで、テストのジョブが走らない PR が生まれる | 判定できないときと失敗のときは両方を走らせ、R1 をワークフローのシェルでも確かめる（設計書 3.5）。分類のツールの依存の確かめは PR-6 に、境界のテストは PR-7 に置く |
| `_checks/` の Go のスクリプトが環境を読み、`TestEnvAccessConfined` が `doc-guard` で失敗する | `_checks/` の Go のスクリプトは、環境を読む関数を呼ばない（§7） |

**日程のリスク:** 実装は 0137 の完了を待つ。PR-3 と PR-4 は、それぞれ `coverage-compare` を走らせる（1 回で数分）ので、時間の余裕をとる。PR-7 は、本物の CI のログがそろうのを待つ。

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5）
- [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4）
- [x] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8）
- [x] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3）
- [x] PR-5 マージ済み（対象ステップ: 5-1 / 5-2 / 5-3 / 5-4）
- [x] PR-6 マージ済み（対象ステップ: 6-1 / 6-2 / 6-3 / 6-4 / 6-5 / 6-6）
- [x] PR-7 マージ済み（対象ステップ: 7-1 / 7-2 / 7-3）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

**ラベル:** ラベルは `test`・`static`・`diff`・`manual` のどれかである（`requirements_process.md` §4）。テストの名前は、同じ目的のまま実装の際に変えてよい。変えたときは、この表を同じコミットで直す。

**`diff` の出力の記録:**
- `diff` のスクリプトの出力と 2 つのコミットの ID は、表の後の「`diff` の記録」の節に、AC ごとの小見出しを立てて書く。
- 1 つの AC を複数の PR で確かめるときは、PR ごとに、PR の名前の行の下に 1 つずつ書く。
- 一時スクリプト記録の実行の記録は、その場所を指す。

| AC | 確かめ | ラベル | 実装 |
|---|---|---|---|
| AC-01 | `internal/testsplit/rule_test.go::TestPackageDirsRule`・`::TestTriggersJobs`、`internal/testsplit/classify_repo_test.go::TestClassifyTempRepo` | test | ステップ 1-2・1-3 |
| AC-02 | `TestClassifyTempRepo`（`.claude/` だけの変更）、`TestTriggersJobs` | test | ステップ 1-3・2-3 |
| AC-03 | `TestClassifyTempRepo`（パッケージの `testdata/` の `.md`）、`TestPackageDirsRule` | test | ステップ 1-3・2-3 |
| AC-04 | `TestClassifyTempRepo`（R6 だけの変更）、`internal/testsplit/classify_test.go::TestClassifyFallback`（空の差分でツリーが同じとき） | test | ステップ 2-1 |
| AC-05 | `TestClassifyTempRepo`（R1・R3・R7）、`internal/ciskip/workflow_pin_test.go::TestCIWorkflowCheckChangesPin/normal_step_testsplit_classification`（R1 の固定の一覧） | test | ステップ 1-3・2-3・6-3 |
| AC-06 | `TestClassifyTempRepo`（`extension/` だけ、`extension/scripts/` の 2 つ） | test | ステップ 1-3・2-3 |
| AC-07 | `TestClassifyFallback`、`internal/testsplit/classify_test.go::TestClassifyLog`、`internal/ciskip/workflow_pin_test.go::TestCIWorkflowCheckChangesPin/normal_step_testsplit_classification`（`go run` の失敗、結果のファイルの形の誤り） | test | ステップ 2-1・2-2・6-3 |
| AC-08 | `TestClassifyTempRepo`（制御文字を含む名前のファイル、名前の変更）、`TestPackageDirsRule` | test | ステップ 1-3・2-3 |
| AC-09 | `TestClassifyTempRepo`（共有のパッケージ） | test | ステップ 1-2・2-3 |
| AC-10 | `_checks/unchanged.sh` の `ext_job` | diff | ステップ 6-2 |
| AC-11 | `TestCIRunsParseNorace`・`internal/ciskip/workflow_pin_test.go::TestCIWorkflowGoTestJobs`、`internal/devguard/product_dev_targets_test.go::TestProductDevMakeTargetsRunTestsplit` | test | ステップ 5-2・6-3 |
| AC-12 | `TestCIWorkflowGoTestJobs`、`TestProductDevMakeTargetsRunTestsplit` | test | ステップ 5-2・6-3 |
| AC-13 | `internal/testsplit/boundary_test.go`（分割の確かめ）、`TestClassifyTempRepo`（`js/wasm` だけのパッケージ） | test | ステップ 1-2・7-1 |
| AC-14 | `TestCIWorkflowCheckChangesPin`（`heavyWant`）、`_checks/unchanged.sh` の `lint_job` | test・diff | ステップ 6-2・6-3 |
| AC-15 | `TestClassifyTempRepo`（`extension/src/` だけ）、拡張のジョブの条件は AC-10 | test | ステップ 1-3・2-3 |
| AC-16 | `boundary_test.go`（境界と例）、`TestClassifyTempRepo` | test | ステップ 3-5・4-1・7-1 |
| AC-17 | `boundary_test.go`（境界と例）、`TestClassifyTempRepo` | test | ステップ 3-1・3-5・7-1 |
| AC-18 | `TestCIWorkflowCheckChangesPin`（`doc-guard` と `secret-scan` の条件）、`_checks/unchanged.sh` の `always_jobs` | test・diff | ステップ 6-2・6-3 |
| AC-19 | `internal/ciskip/git_test.go::TestIsNonCodePath`、`::TestClassifyDiffWithRealGitAndScript` | test | ステップ 6-1 |
| AC-20 | `internal/ciskip/ciskip_test.go::TestEvaluatePackageDirsReject`（各拒否）、`cmd/ciskip/main_test.go::TestRunMapsFlagsToInput`（3 つの引数の写し）、`internal/testsplit/pkgdirs_test.go::TestParsePackageDirsRejects`・`::TestPackageDirsRoundTrip` | test | ステップ 1-3・6-1 |
| AC-21 | `internal/ciskip/github_test.go::TestVerifyParentCIInvalidStates/invalid_jobs_states`・`::TestVerifyParentCIValid` | test | ステップ 6-1 |
| AC-22 | `_checks/ciskipdecl/` の `scope` | diff | ステップ 6-1 |
| AC-23 | `_checks/testmap/` の `names`（行き先の表との一致） | diff | ステップ 3-5・4-1 |
| AC-24 | `boundary_test.go`（開発側のジョブのパッケージの依存）、ステップ 3-8・4-3 の途中の記録 | test | ステップ 3-5・4-1・7-1 |
| AC-25 | `_checks/doc_guard_tests.sh` の `no_scripts`（前半）、付録 A.2 の棚卸しの PR のレビューでの読み取り（後半） | static・manual | ステップ 4-2・6-4・7-3 |
| AC-26 | `_checks/doc_guard_tests.sh` の `kept` | diff | ステップ 3-6・4-2 |
| AC-27 | `_checks/testmap/` の `names` と `bodies` | diff | ステップ 3-5・4-1 |
| AC-28 | 移動の各コミットの `make coverage-compare BASE=<親>`。出力をコミットのメッセージと PR の説明に残す | test | ステップ 3-5・4-1 |
| AC-29 | `_checks/test_cache.sh` の `cached` | test | ステップ 3-5・4-1 |
| AC-30 | `_checks/unchanged.sh` の `make_test` | diff | ステップ 5-1・5-4 |
| AC-31 | `internal/devguard/product_dev_targets_test.go::TestProductDevMakeTargetsRunTestsplit`、`TestProductDevMakeTargetsStopOnFailure`、`TestProductDevMakeTargetsDryRunRunsNothing`、`cmd/testsplit/main_test.go::TestRunGoTestStopsBeforeGoTest` | test | ステップ 5-1 |
| AC-32 | `TestProductDevMakeTargetsRunTestsplit`、`TestCIWorkflowGoTestJobs`、`TestCIRunsParseNorace` | test | ステップ 5-2・6-3 |
| AC-33 | `TestProductDevMakeTargets`（4 つの項目があること）、項目の記述の PR のレビューでの読み取り | test・manual | ステップ 5-3 |
| AC-34 | `_checks/doc_guard_tests.sh` の `kept`、`internal/devguard/makefile_test.go::TestDocGuardRunsDevGuards`（`./internal/devguard`） | static・test | ステップ 3-6・4-2・7-1 |
| AC-35 | `internal/pipeline/pipeline_test.go::TestPackageReferenceListsPackages`（新しいパッケージの行）、名指す箇所の PR のレビューでの読み取り | test・manual | ステップ 1-5・2-4・3-6・3-7・4-2・7-2 |
| AC-36 | `CLAUDE.md` の CI の説明の PR のレビューでの読み取り | manual | ステップ 6-5 |
| AC-37 | `TestADRRecords`（ADR の状態と索引。PR-3 で `cmd/yt2column/adr_test.go` から `internal/devguard` へ移る）、決定の記述の PR のレビューでの読み取り | test・manual | 要件の PR で済み |
| AC-38 | ADR-0054・ADR-0038・ADR-0016 の決定と経緯の PR のレビューでの読み取り | manual | 要件・設計の PR で済み |
| AC-39 | 4 つの ADR の決定の下の記述の、PR-7 のレビューでの読み取り | manual | ステップ 3-7・4-2・5-3・6-5・7-2 |
| AC-40 | `make test`・`make lint`・`make deadcode`・`make ext-check`（結果を「実地確認の記録」に書く） | static | ステップ 7-3 |

**`manual` の扱い:**
- AC-36・AC-38・AC-39 は、文書の自然言語の記述だけを定めるので、PR のレビューでの読み取りで確かめる（`requirements_process.md` §4）。
- AC-25 の後半（ディレクトリの外で読むファイル）を棚卸しの読み取りで確かめるのは、承認済みの H-01 と設計書 7.3 が定めたことである。子のプロセスが読むファイルと、計算したパスは、機械的に確かめきれないためである。後半を恒久のテストで守ることは、要件定義書 §2.3 でスコープの外としている。

### `diff` の記録

`/runplan` が、AC-10・AC-14・AC-18・AC-22・AC-23・AC-26・AC-27・AC-30 の記録を、PR ごとに書く。

- **AC-10・AC-14・AC-18・AC-30（`_checks/unchanged.sh`）:**
  - **PR-3:** merge-base `845ca6625032f81cf2661040cbb0044a458ca9eb`、head `535eb6dd1d29afa6c02d03f0424b155275f1d69d`、終了コード `0`。

    ```text
    PASS ext_job
    PASS lint_job
    PASS always_jobs
    PASS make_test
    ```
  - **PR-4:** merge-base `8331213751b3a7bf5c8b529a45b698dbc4ede6e6`、head `012ff10ad5f4b776fc145f33193e8fda174580d8`、終了コード `0`。

    ```text
    PASS ext_job
    PASS lint_job
    PASS always_jobs
    PASS make_test
    ```
  - **PR-5:** merge-base `892c07672bed947274e7377ac360e99ebe1f3131`、head `5d767e66fcf61e8cf7467cfec0745b239347e1db`、終了コード `0`。

    ```text
    PASS ext_job
    PASS lint_job
    PASS always_jobs
    PASS make_test
    ```
  - **PR-6:** merge-base `79d162cbcc4a7f8244beb9feba221d4fecf05cc7`、head `febf6dc2b2a2931c9b08fe4277fd63ed14a2a43d`、終了コード `0`。

    ```text
    PASS ext_job
    PASS lint_job
    PASS always_jobs
    PASS make_test
    ```
  - **PR-7:** merge-base `7812f68e53c565cfb6051a5ee20b81f7be99b9f7`、head `4d16b338ca84763ec7b1ce0a34d246489e1f7b4e`、終了コード `0`。

    ```text
    PASS ext_job
    PASS lint_job
    PASS always_jobs
    PASS make_test
    ```
- **AC-22（`_checks/ciskipdecl/`）:**
  - **PR-6:** `go run ./docs/tasks/0140_dev_tool_test_split/_checks/ciskipdecl <merge-base> <head>`、merge-base `79d162cbcc4a7f8244beb9feba221d4fecf05cc7`、head `febf6dc2b2a2931c9b08fe4277fd63ed14a2a43d`、終了コード `0`。

    ```text
    touched: const ReasonUnspecified (ok)
    touched: const ghHostname (ok)
    touched: func Evaluator.Evaluate (ok)
    touched: func classifyParentDiff (ok)
    touched: func isNonCodePath (ok)
    touched: func validateDepDirsFile (ok)
    touched: type Input (ok)
    touched: var requiredJobNames (ok)
    added: func loadPackageDirs (ok)
    PASS scope
    ```
- **AC-23・AC-27（`_checks/testmap/`）:**
  - **PR-3:** `go run ./docs/tasks/0140_dev_tool_test_split/_checks/testmap 3 <merge-base> <head>`、merge-base `845ca6625032f81cf2661040cbb0044a458ca9eb`、head `535eb6dd1d29afa6c02d03f0424b155275f1d69d`、終了コード `0`。`added:` の行は、PR-3 で足した新しいテストである。

    ```text
    added: internal/devguard TestDocGuardRunsDevGuards
    functions: 1946 at the merge-base, 1947 at the head, 47 moved
    PASS names
    PASS bodies
    ```
  - **PR-4:** `go run ./docs/tasks/0140_dev_tool_test_split/_checks/testmap 4 <merge-base> <head>`、merge-base `8331213751b3a7bf5c8b529a45b698dbc4ede6e6`、head `012ff10ad5f4b776fc145f33193e8fda174580d8`、終了コード `0`。`added:` の行は、PR-4 で足した `internal/devscripts` の `TestMain` である（設計書 3.7 の `TestMain` の項）。

    ```text
    added: internal/devscripts TestMain
    functions: 1951 at the merge-base, 1952 at the head, 19 moved
    PASS names
    PASS bodies
    ```
  - **PR-6:** `go run ./docs/tasks/0140_dev_tool_test_split/_checks/testmap 6 <merge-base> <head>`、merge-base `79d162cbcc4a7f8244beb9feba221d4fecf05cc7`、head `febf6dc2b2a2931c9b08fe4277fd63ed14a2a43d`、終了コード `0`。PR-6 は移すものがなく、どの組も消えない。

    ```text
    added: internal/testsplit TestCIWorkflowClassifierPaths
    added: internal/testsplit TestClassifierDirsCoverDeps
    functions: 1965 at the merge-base, 1969 at the head, 0 moved
    PASS names
    PASS bodies
    ```
- **AC-26（`_checks/doc_guard_tests.sh`）:**
  - **PR-3:** `kept`、merge-base `845ca6625032f81cf2661040cbb0044a458ca9eb`、head `535eb6dd1d29afa6c02d03f0424b155275f1d69d`、終了コード `0`。

    ```text
    PASS kept
    doc-guard tests: 742 at the merge-base, 843 at the head
    ```
  - **PR-4:** `kept`、merge-base `8331213751b3a7bf5c8b529a45b698dbc4ede6e6`、head `012ff10ad5f4b776fc145f33193e8fda174580d8`、終了コード `0`。

    ```text
    PASS kept
    doc-guard tests: 843 at the merge-base, 843 at the head
    ```
  - **PR-5:** `kept`、merge-base `892c07672bed947274e7377ac360e99ebe1f3131`、head `5d767e66fcf61e8cf7467cfec0745b239347e1db`、終了コード `0`。

    ```text
    PASS kept
    doc-guard tests: 843 at the merge-base, 847 at the head
    ```
  - **PR-6:** `kept` と `no_scripts`、merge-base `79d162cbcc4a7f8244beb9feba221d4fecf05cc7`、head `febf6dc2b2a2931c9b08fe4277fd63ed14a2a43d`、終了コード `0`。

    ```text
    PASS kept
    PASS no_scripts
    doc-guard tests: 847 at the merge-base, 828 at the head
    ```
  - **PR-7:** `kept` と `no_scripts`、merge-base `7812f68e53c565cfb6051a5ee20b81f7be99b9f7`、head `4d16b338ca84763ec7b1ce0a34d246489e1f7b4e`、終了コード `0`。

    ```text
    PASS kept
    PASS no_scripts
    doc-guard tests: 830 at the merge-base, 856 at the head
    ```

### 一時スクリプト記録（`docs/tasks/0140_dev_tool_test_split/_checks/`）

**共通の定め:**
- 各スクリプトは、`requirements_process.md` §4 の「Temporary scripts (`_checks/`)」に従う。
- 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
- テストはコミットしない。
- 壊した記録と実行の記録は、`/runplan` が書く。
- 比べる 2 つの点は、PR の merge-base と PR の head である。チェックアウトした木が要るスクリプトは、その木を `git archive` で一時的なディレクトリに取り出し、終わり方にかかわらず消す（エージェントの設定が `git worktree` を拒むため）。git の読み取りだけで足りるスクリプトは、木を取り出さない。取り出せないときは、通ったと報告せずに失敗する。
- Go のスクリプトは、環境を読む関数を呼ばない（`TestEnvAccessConfined`）。

**1. `_checks/testmap/main.go`**

- **スクリプト:**
  - トップレベルのテストの関数（`Test` で始まる関数と `TestMain`）を、パッケージのディレクトリと名前の組で、2 つの点の間で比べる。ビルドタグ `test`・`race`・`!race`・`integration` のファイルも含める。
  - 移したテストの関数の中身も比べる。
  - 確かめる AC: AC-23・AC-27。
- **言語:** Go。ビルドタグの組ごとにトップレベルの関数とその中身の構文木を取り出すには、`go/parser` と `go/build/constraint` が要り、シェルでは確実に取り出せないためである。
- **確かめ:**
  - `names`: 変更の前の各組が、変更の後に 1 つずつ対応する。移さない組は同じ組に、移す組はステップ 3-2 の行き先の表のうちその PR の分に従う組に対応する。対応する 2 つの関数は、ファイルのビルドの制約（`//go:build` の式）と関数の型も同じである。変更の後に足された組は、失敗にせず一覧に出す。
  - `bodies`: 移した各関数の構文木を、許す直しだけを正規化して比べる。許す直しは、パッケージの修飾、ステップ 3-2 の補助の名前の対応による名前の置き換え、ステップ 3-2 の一覧にある相対パスの文字列である。残る違いがあれば失敗にし、その違いだけを出す。
- **計画された実行:** PR-3・PR-4・PR-6 の作成の前に、`/runplan` が走らせる。PR-6 では、移すものがなく、どの組も消えないことを確かめる。
- **壊した記録:** `535eb6dd`（スクリプトの最後の変更）で確かめた。壊した head は、HEAD の木の 1 つのファイルだけを替えたコミットのオブジェクトで、ブランチにも作業ツリーにも置かない。
  - `names`: `internal/devguard/makefile_test.go` の `TestMakeDocGuardOutput` の名前を変えた head。`names: cmd/yt2column TestMakeDocGuardOutput has no counterpart internal/devguard TestMakeDocGuardOutput`、`FAIL names`、終了コード `1`。
  - `names`: `internal/devguard/adr_test.go` の `//go:build test` を `//go:build integration` にした head。そのファイルの 3 つの関数に `runs differently: build "test" -> "integration"` の行、`FAIL names`、終了コード `1`。
  - `names`: `internal/devguard/adr_test.go` の `TestADRRecords` の引数を `t any` にした head。`runs differently: ... signature "func(t *testing.T)" -> "func(t any)"`、`FAIL names`、終了コード `1`。
  - `bodies`: `internal/devguard/docpaths_test.go` の `TestInstructionDocsIncludeSkills` のエラーの文を変えた head。`bodies: cmd/yt2column TestInstructionDocsIncludeSkills -> internal/devguard differs after the allowed changes`、`FAIL bodies`、終了コード `1`。
- **実行の記録:**
  - **PR-3:** `535eb6dd1d29afa6c02d03f0424b155275f1d69d` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-23・AC-27 にある。
  - **PR-4:** `012ff10ad5f4b776fc145f33193e8fda174580d8` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-23・AC-27 にある。

**2. `_checks/doc_guard_tests.sh`**

- **スクリプト:**
  - 2 つの点のそれぞれで、`DOC_GUARD_PKGS` のパッケージのテストの関数を、`doc-guard` と同じビルドタグで `go test -tags test -list` で列挙して比べる。
  - スクリプトのテストの一覧は、ステップ 3-2 で作ったものを使う。
  - 確かめる AC: AC-25 の前半・AC-26・AC-34。
- **確かめ:**
  - `kept`: 変更の前に `doc-guard` が走らせていたテストのうち、スクリプトのテストを除くすべてが、変更の後の `DOC_GUARD_PKGS` のどれかのパッケージにある。テストは名前で突き合わせ、いくつかのパッケージが同じ名前のテストを持つときは、変更の後もその名前のテストが同じ数以上ある。
  - `no_scripts`: 変更の後の `DOC_GUARD_PKGS` が `./internal/devscripts` を含まず、スクリプトのテストのどれも含まない。
- **計画された実行:**
  - PR-3・PR-4・PR-5 の作成の前に、`kept` だけを `/runplan` が走らせる。PR-4 から PR-6 の間は `internal/devscripts` が `doc-guard` に入るためである。
  - PR-6・PR-7 の作成の前に、両方を `/runplan` が走らせる。
- **壊した記録:** `535eb6dd`（スクリプトの最後の変更）で確かめた。壊した head は、HEAD の木の 1 つのファイルだけを替えたコミットのオブジェクト（ブランチに置かない）である。
  - `kept`: `Makefile` の `DOC_GUARD_PKGS` から `./internal/chief` を除いた head。`missing:` の行が 423 行、`FAIL kept`、終了コード `1`。
  - `kept`: `cmd/numreserve/docs_test.go` の `TestSettingsAllowsTool` を `testSettingsAllowsTool` にした head（`cmd/chief` にも同じ名前のテストがある）。`missing: TestSettingsAllowsTool (2 at the merge-base: ./cmd/chief ./cmd/numreserve; 1 at the head)`、`FAIL kept`、終了コード `1`。
  - `no_scripts`: `535eb6dd` 自身を head にした。`DOC_GUARD_PKGS` の `./cmd/yt2column` にまだスクリプトのテストがあるので、19 個の `script test in doc-guard:` の行、`FAIL no_scripts`、終了コード `1`。
- **実行の記録:**
  - **PR-3:** `kept` を `535eb6dd1d29afa6c02d03f0424b155275f1d69d` で走らせ、通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-26 にある。
  - **PR-4:** `kept` を `012ff10ad5f4b776fc145f33193e8fda174580d8` で走らせ、通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-26 にある。
  - **PR-5:** `kept` を `5d767e66fcf61e8cf7467cfec0745b239347e1db` で走らせ、通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-26 にある。
- **PR-6 でのスクリプトの変更:** PR-4 でスクリプトのテストが `internal/devscripts` に移った後、`kept` は、merge-base でそこにあるスクリプトのテストを「失われた」と数えた（PR-6 の最初の走らせで、19 個の `missing:`、`FAIL kept`）。そこで `kept` が飛ばすスクリプトのテストを、`./cmd/yt2column` のものに加えて `./internal/devscripts` のものにも広げた（`f843190a` のコミット）。広げた後に、壊した記録を取り直し、PR-3・PR-4・PR-5 の走らせを繰り返した。
  - **壊した記録（PR-6、head `f843190a1ce95eb4d04eb0b1cb0d70a52534cbe7` から作った壊した head、HEAD の木の 1 つのファイルだけを替えたコミットのオブジェクト）:**
    - `kept`: `Makefile` の `DOC_GUARD_PKGS` から `./internal/chief` を除いた head `a6d1028e972a54c48e67588ffcfaea61ac5bfa86`。`missing:` の行があり、`FAIL kept`、終了コード `1`。
    - `kept`: `TestSettingsAllowsTool` を `testSettingsAllowsTool` にした head `0a777b45514dd66190c02ef8756817e6a4c0395b`。`missing: TestSettingsAllowsTool (2 at the merge-base: ./cmd/chief ./cmd/numreserve; 1 at the head)`、`FAIL kept`、終了コード `1`。
    - `no_scripts`: `DOC_GUARD_PKGS` に `./internal/devscripts` を戻した head `a52a805a8b14c9b2e2363bc2f4722819ffcf0524`。`script test in doc-guard: ./internal/devscripts TestCrossCheckKindTable` など、`FAIL no_scripts`、終了コード `1`。
  - **繰り返した走らせ（変えたスクリプトで）:** PR-3（`845ca662…`・`535eb6dd…`）、PR-4（`83312137…`・`012ff10a…`）、PR-5（`892c0767…`・`5d767e66…`）のそれぞれで `kept` が通った（終了コード `0`）。
  - **PR-6:** `kept` と `no_scripts` を merge-base `79d162cbcc4a7f8244beb9feba221d4fecf05cc7`、head `f843190a1ce95eb4d04eb0b1cb0d70a52534cbe7` で走らせ、通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-26 にある。
  - **PR-7:** `kept` と `no_scripts` を merge-base `7812f68e53c565cfb6051a5ee20b81f7be99b9f7`、head `4d16b338ca84763ec7b1ce0a34d246489e1f7b4e` で走らせ、通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-26 にある。

**3. `_checks/unchanged.sh`**

- **スクリプト:** 2 つの点の間で、変わってはならない部分が変わっていないことを確かめる。確かめる AC: AC-10・AC-14・AC-18・AC-30。
- **確かめ:**
  - `ext_job`: `ci.yml` の拡張のジョブの `if:` と、`has-extension-changes.sh`・`wasm-dep-dirs.sh` に差分がない。
  - `lint_job`: `ci.yml` の lint のジョブの差分が、`if:` の行だけである。
  - `always_jobs`: `doc-guard` と `secret-scan` のジョブに差分がない。
  - `make_test`: `Makefile` の `test` のレシピに差分がない。
- **計画された実行:** PR-3 から PR-7 までの各 PR の作成の前に、`/runplan` が走らせる。
- **壊した記録:** `535eb6dd`（スクリプトの最後の変更）で確かめた。どの壊し方も、HEAD の木の 1 つのファイルだけを替えたコミットのオブジェクト（ブランチに置かない）を head にした。
  - `ext_job`: 拡張のジョブの `if:` を `always()` にした `ci.yml`。`FAIL ext_job`、終了コード `1`。`extension/scripts/wasm-dep-dirs.sh` に 1 行足したものでも `FAIL ext_job`、終了コード `1`。
  - `lint_job`: lint のジョブの `runs-on:` の後に 1 行足した `ci.yml`。`FAIL lint_job`、終了コード `1`。lint のジョブの `if:` だけを変えた `ci.yml` では、4 つとも `PASS`、終了コード `0`。
  - `always_jobs`: `secret-scan` のジョブに 1 行足した `ci.yml`。`FAIL always_jobs`、終了コード `1`。
  - `make_test`: `test` のレシピの `-race` を除いた `Makefile`。`FAIL make_test`、終了コード `1`。レシピの最後に空行とコマンドを 1 つ足した `Makefile` でも `FAIL make_test`、終了コード `1`。次のターゲット `test-ci` の前のコメントだけを変えた `Makefile` では、4 つとも `PASS`、終了コード `0`。
- **実行の記録:**
  - **PR-3:** `535eb6dd1d29afa6c02d03f0424b155275f1d69d` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-10・AC-14・AC-18・AC-30 にある。
  - **PR-4:** `012ff10ad5f4b776fc145f33193e8fda174580d8` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-10・AC-14・AC-18・AC-30 にある。
  - **PR-5:** `5d767e66fcf61e8cf7467cfec0745b239347e1db` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-10・AC-14・AC-18・AC-30 にある。
  - **PR-6:** `febf6dc2b2a2931c9b08fe4277fd63ed14a2a43d` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-10・AC-14・AC-18・AC-30 にある。
  - **PR-7:** `4d16b338ca84763ec7b1ce0a34d246489e1f7b4e` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-10・AC-14・AC-18・AC-30 にある。

**4. `_checks/ciskipdecl/main.go`**

- **スクリプト:**
  - 2 つの点の間で、`internal/ciskip` のテストでないファイルの差分が触れるトップレベルの宣言を列挙し、許す宣言の一覧と比べる。
  - 許す宣言の一覧は、設計書 3.6 の 3 つの変更に当たる、次のものに固定する。
    - 既存の宣言: `isNonCodePath`・`classifyParentDiff`・`validateDepDirsFile`・`Input`・`Evaluate`・`Reason` の定数のブロック・`testJobName` を含む定数のブロック・`requiredJobNames`・`evalLimits`・`defaultLimits`・既定の上限の定数のブロック（`internal/ciskip/ciskip.go:207`）
    - 新しい宣言: パッケージのディレクトリの一覧を読んで検証する関数を 1 つ
  - 一覧を広げることは計画の変更であり、人の承認を得る。
  - 定数と変数のブロックは、ブロックの最初の名前で 1 つの宣言として数える。ブロックの中に足した宣言は、新しい宣言として数えない（既知の限界。型のブロックは各型を別々に数える）。
  - 確かめる AC: AC-22。
- **言語:** Go。差分の行をトップレベルの宣言に対応させるには `go/parser` が要り、シェルでは確実に対応させられないためである。
- **確かめ:** `scope`（差分が触れる宣言が、すべて許す宣言の一覧にある）
- **計画された実行:** PR-6 の作成の前に、`/runplan` が走らせる。
- **壊した記録:** head `0a7817dee33dea6d49b07e700f754d8d6be18c28` から作った、1 つのファイルだけを替えたコミットのオブジェクト（ブランチに置かない）を head にして走らせた。どれも終了コード `1`、`FAIL scope`。
  - `internal/ciskip/ciskip.go` の末尾に `func secondNew() {}` を足した head `d30a8a88240ba6113aee49da59982c081a3caa9c`: `added: func secondNew (NOT ALLOWED)`、`added: 2 declarations, want exactly 1`。
  - `internal/ciskip/github.go` の末尾に `var statusLinePattern2 = 1` を足した head `cc95d82431a08a2d564383d2c78773a2f1755d73`: `added: var statusLinePattern2 (NOT ALLOWED)`。
  - `internal/ciskip/github.go` の `httpHeader` に項目を 1 つ足した head `1ada0a6411ab89ca020dd26e40e234fca8ea2f2b`（許す一覧にない宣言の変更）: `touched: type httpHeader (NOT ALLOWED)`。
  - `internal/ciskip/ciskip.go` に、型を 2 つ持つ `type ( ... )` のブロックを足した head `2d932f144e68a81fa5fc387f5c464c8f34ad093d`: `added: type extraType (NOT ALLOWED)`、`added: 3 declarations, want exactly 1`。型のブロックの各型を別々に数えることの確かめである。
- **実行の記録:**
  - **PR-6:** merge-base `79d162cbcc4a7f8244beb9feba221d4fecf05cc7`、head `0a7817dee33dea6d49b07e700f754d8d6be18c28` で通った（終了コード `0`）。出力は上の「`diff` の記録」の AC-22 にある。

**5. `_checks/test_cache.sh`**

- **スクリプト:**
  - `go test -tags test -race -v ./...` を走らせた後、製品側だけのパッケージの Go のファイルを 1 つ変えて、同じコマンドをもう一度走らせる。変えるファイルは、指示の文書がリンクしないものを選ぶ。変更は、そのパッケージのコンパイルの結果を変えるもの（コメントだけの変更でなく、使われるコードの値の変更）にする。Go のテスト結果キャッシュは、リンクしたテストの実行ファイルの中身を鍵にするので、コメントだけの変更ではどのパッケージも `(cached)` になるためである。壊した確かめでは、移したパッケージの 1 つにその製品のパッケージを取り込ませ、`cached` が失敗することを確かめる。
  - 移したテストのパッケージがテスト結果キャッシュを使うことを確かめる。
  - 変えたファイルは、どの終わり方でも元に戻す。
  - 確かめる AC: AC-29。
- **確かめ:** `cached`（2 回目の実行で、移したテストのパッケージの結果の行が `(cached)` である）
- **計画された実行:** PR-3・PR-4・PR-7 の作成の前に、`/runplan` が走らせる。
- **壊した記録:** `535eb6dd`（スクリプトの最後の変更）で確かめた。`internal/devguard/helpers_test.go` に `internal/writer` の取り込みと `var _ = writer.ErrMissingCallTime.Error()` を足した作業ツリー（コミットしない）で `test_cache.sh ./internal/devguard` を走らせた。2 回目の実行で `ok  	github.com/isseis/yt2column/internal/devguard	23.481s`、`FAIL cached`、終了コード `1`。引数が 1 つのパッケージを指さないとき（`./docs/...` と `./internal/...`）は、`does not name exactly one package` で、終了コード `2` で止まる。壊した変更は戻し、作業ツリーはきれいに戻った。値を参照しない空の取り込みでは、リンカーが値を落とすので `cached` は失敗しない。製品のパッケージの取り込みそのものは、AC-24 の確かめ（ステップ 3-8・7-1）が見る。
- **実行の記録:**
  - **PR-3:** `535eb6dd1d29afa6c02d03f0424b155275f1d69d` で `test_cache.sh ./internal/devguard` を走らせ、通った（終了コード `0`。作業ツリーはきれいに戻った）。

    ```text
    ok  	github.com/isseis/yt2column/internal/devguard	(cached)
    PASS cached
    ```
  - **PR-4:** `012ff10ad5f4b776fc145f33193e8fda174580d8` で `test_cache.sh ./internal/devscripts` を走らせ、通った（終了コード `0`。作業ツリーはきれいに戻った）。

    ```text
    ok  	github.com/isseis/yt2column/internal/devscripts	(cached)
    PASS cached
    ```
  - **PR-7:** `4d16b338ca84763ec7b1ce0a34d246489e1f7b4e` で `test_cache.sh ./internal/devguard ./internal/devscripts` を走らせ、通った（終了コード `0`。作業ツリーはきれいに戻った）。

    ```text
    ok  	github.com/isseis/yt2column/internal/devguard	(cached)
    ok  	github.com/isseis/yt2column/internal/devscripts	(cached)
    PASS cached
    ```

### 実地確認の記録

`/runplan` が、ステップ 1-1・3-2・3-8・4-3・7-1・7-3 の結果を書く。各 PR の一時スクリプトの実行（ステップ 3-8・4-3・5-4・6-6・7-3）の記録は、上の「`diff` の記録」と一時スクリプト記録に書く。コマンドの出力はコードブロックに入れる。

- **ステップ 1-1（着手の前の確かめ）:** `origin/main`（`5d35bd61`）で確かめた（2026-12-01）。
  - **0137 の完了:** 0137 の計画書の 4 つの `PR がマージされた` がすべて `[x]` である（PR-1 #1244・PR-2 #1246・PR-3 #1251・PR-4 #1259）。
  - **コマンドの一覧:** ホストの一覧と `js/wasm` の一覧の和は 11 個で、§1.1 の一覧と違いはない。ホストの一覧は `cmd/yt2column-wasm` を含まず、`js/wasm` の一覧はすべてを含む。`js/wasm` の `go list ./cmd/...` は、`-tags test` を付けないと、`cmd/chief` が取り込む `internal/cachelock` と `internal/privatefile` が `js/wasm` でビルドされないため、終了コード `1` で終わる。境界のテスト（ステップ 7-1）は、`-tags test` を付けて列挙する。

    ```text
    $ go list ./cmd/...                                   # darwin/arm64, go1.27.1, exit 0
    github.com/isseis/yt2column/cmd/chief
    github.com/isseis/yt2column/cmd/ciskip
    github.com/isseis/yt2column/cmd/coveragecompare
    github.com/isseis/yt2column/cmd/decide
    github.com/isseis/yt2column/cmd/fixprguard
    github.com/isseis/yt2column/cmd/mergepr
    github.com/isseis/yt2column/cmd/numreserve
    github.com/isseis/yt2column/cmd/yt2column
    github.com/isseis/yt2column/cmd/yt2column-extjob
    github.com/isseis/yt2column/cmd/yt2column-wasm-dev
    $ GOOS=js GOARCH=wasm go list -tags test ./cmd/...    # exit 0
    （上の 10 個と github.com/isseis/yt2column/cmd/yt2column-wasm）
    $ GOOS=js GOARCH=wasm go list ./cmd/...               # exit 1
    ```
- **ステップ 3-2（棚卸し）:** `origin/main`（`845ca662`）で作り直した（2026-12-01）。設計書 付録 A（`4d6e3a00`）との違いは、0137 などがその後に足した次のテストである。どれも、要件定義書 §6 と設計書 3.7 の定めで行き先を決めた。
  - `decide_launcher_test.go`（0137）: 起動スクリプトを走らせる 7 つは、スクリプトのテストとして `internal/devscripts` へ移す（設計書 3.7 の「タスク 0137 の後の当てはめ」）。スクリプトを走らせない `TestDecideHasNoProtocolOrInstallTarget`（`internal/decide` のソースと `Makefile` を読む）は、`doc-guard` に残すために `internal/devguard` へ移す（AC-26）。
  - `review_records_test.go` の `TestDecideToolCallForm`（0137）: 判定のツールの呼び出しの形を確かめる文書ガードで、スクリプトを走らせないので、`internal/devguard` へ移す（AC-26）。
  - `precommit_path_test.go` の `TestWithoutGitExecPath`（#1253）: `tools/` の pre-commit のフックの補助を走らせる。`.claude/` の下のスクリプトでないので、要件定義書 §6 のスクリプトのテストに当たらない。開発プロセスのテストなので、`internal/devguard` へ移す（AC-23・AC-26）。
  - `harness_mapping_cases_test.go` は 0137 が消したので、もうない。

  **A.1（行き先と、外で読むファイル）:** 表にないテストの関数は `cmd/yt2column` に残る。残るものと、移すファイルが外で読むファイルは、設計書 付録 A.1 のとおりである。下の表は、付録 A.1 との違いを含めた行き先の一覧である。

  | 行き先 | ファイル（テストの関数） | 外で読むファイル（付録 A.1 にないもの） |
  |---|---|---|
  | `internal/devguard`（PR-3） | ファイルごと: `adr_test.go`・`tasks_test.go`・`settings_test.go`・`skills_docs_test.go`・`doc_guard_docs_test.go`・`fixpr_docs_test.go`・`review_mention_docs_test.go`・`git_env_test.go`・`deadcode_test.go`・`precommit_path_test.go` | `tools/without-git-exec-path.sh`（`TestWithoutGitExecPath`、R1） |
  | `internal/devguard`（PR-3） | 関数ごと: `docpaths_test.go` の `TestInstructionDocsIncludeSkills`・`TestInstructionDocPaths`、`makefile_test.go` の 6 つ（設計書 3.7）、`review_records_test.go` の `TestReviewRecordsCallSite`・`TestRecordLinePrefixesDistinct`・`TestRecordCommitsCheckMention`・`TestDecideToolCallForm`、`high_review_decision_test.go` の `TestHighReviewDecisionCallSite`、`adr_candidates_docs_test.go` の `TestADRCorrectionCandidatesCallSite`、`decide_launcher_test.go` の `TestDecideHasNoProtocolOrInstallTarget` | `.claude/commands/_lib/decide-launcher.sh`・`decide-tool.md`（`TestDecideToolCallForm`）、`internal/decide` のソースと `Makefile`（`TestDecideHasNoProtocolOrInstallTarget`） |
  | `internal/devscripts`（PR-4） | `review_records_test.go` の残りの 7 つ（`TestReviewRecordsCoverage`・`…Unreviewed`・`…Mode`・`…CrossCheck`・`…FableAlias`・`…ReviewRange`・`TestCrossCheckKindTable`）、`high_review_decision_test.go` の `TestHighReviewDecision`、`adr_candidates_docs_test.go` の `TestADRCorrectionCandidates`、`cross_check_state_docs_test.go` の `TestCrossCheckStateCheckBlock`、`fixture_snapshot_test.go` の 2 つ、`decide_launcher_test.go` の残りの 7 つ（`TestDecideLauncherRealDecide`・`…OfflineAndStdlibOnly`・`…TreeIsolation`・`…NoWorktreeOrPathWrite`・`…EnvAndCacheIsolation`・`…ExitCodes`・`…Bash32`）、`test_helpers_bash.go`・`test_helpers_gitfixture.go`、`testdata/review_records/`、`TestMain` のフィクスチャの写しの部分 | `.claude/commands/_lib/decide-launcher.sh`、`go.mod`・`cmd/decide`・`internal/decide` などの起動スクリプトが取り出すソース（すべて開発側のディレクトリか R1） |

  **A.2（`doc-guard` の外のパッケージで、パッケージのディレクトリの外を読むテスト）:** 設計書 付録 A.2 と変わりはない。`go list -tags test ./...` の各パッケージ（今の `DOC_GUARD_PKGS` と `internal/devguard` を除く）のテストのファイルと `test_helpers*.go` で、`"../`・`godepstest` のルートと一覧・`--show-toplevel`・`filepath.Join("..", …)` を探し、当たったものを読んで確かめた。付録 A.2 の表にない当たりは、どれも外のファイルを読まない（`internal/fixprguard`・`internal/artifact` のテストの入力の文字列、`internal/mergepr`・`internal/numreserve` の偽の git の出力）か、付録 A.2 の行の範囲（`internal/transcript`・`internal/writer`・`internal/ytdlpsource` がルートの `testdata/` の非 `.md` を読む。R7）にある。

  **A.3（移したテストを名指す文書とコード）:** 設計書 付録 A.3 と §1.1 の箇所に加え、次がある。PR-3 で直すのは、`internal/devguard` へ移したテストを名指す箇所である。
  - `CLAUDE.md` の「Development Notes」: `TestGitIsNotXcrunStub` in `cmd/yt2column`（PR-3）。パッケージを書かずにテストの名前を挙げる箇所（`TestCoverageCompareDocumented`・`TestADRRecords`・`TestFixprPhase6CountFilter`・`TestGitExecPathExists`）は直さなくても誤りにならない。
  - `docs/dev/conventions/adr.md:18`（`cmd/yt2column/adr_test.go`、PR-3）
  - `docs/dev/guides/fixprguard_guide.md:784`（`cmd/yt2column/fixpr_docs_test.go`、PR-3）
  - ADR-0046:399（`cmd/yt2column/settings_test.go`、PR-3）、ADR-0038:72（`make test-ci` のフラグなどを確かめるガードの場所、PR-3）
  - `.claude/commands/_lib/decide-launcher.sh:48`（`cmd/yt2column/decide_launcher_test.go`、PR-4）
  - `internal/decide/review_records.go:274`・`internal/decide/review_records_test.go:15`（`cmd/yt2column/review_records_test.go`、PR-4）
  - `docs/dev/guides/tools_guide.md:66` は `TestGitIsNotXcrunStub` をパッケージなしで名指すので、直さない。ADR-0037:30 は移すテストを名指さないので、直さない。
  - `.claude/commands/_lib/` の判定のスクリプト（`high-review-decision.sh` など）は 0137 で消えたので、ない。

  **A.4（2 つ以上のパッケージが使う補助と、1.2 の決定 2 による扱い）:** PR-3 の時点では、スクリプトのテストが `cmd/yt2column` に残るので、`cmd/yt2column` と `internal/devguard` の両方が使うものを数えた。
  - **`internal/doctestutil` に公開して置く関数（ステップ 3-3）:** `CodeTexts`・`FirstCodeSpan`（`codeTexts`・`firstCodeSpan`）、`MarkdownLinkTargets`・`CheckLinkCount`（`markdownLinkTargets`・`checkLinkCount`、`linkOpenerCount` は非公開のまま一緒に移す）、`DocPathRefs`・`DocRef`（`docPathRefs`・`docRef`。フィールドは `Path`・`Relative` として公開する）、`TableRowsWithFirstCell`、`RequireSection`・`ProcedureStep`（`requireSection`・`procedureStep`、`numberedStep` は非公開のまま一緒に移す）、`MakeDryRun`・`FirstGoTestArguments`（`makeDryRun`・`firstGoTestArguments`）。`MakeDryRun` は、パッケージの `repositoryRoot` の代わりに、リポジトリのルートを引数で受け取る（`CommandDocs` と同じ形）。移したテストの関数の中身を名前の置き換えだけに保つため、`internal/devguard` には `repositoryRoot` を渡す 1 行の `makeDryRun` を置き、移した呼び出しはそれを呼ぶ。
  - **写す値:** `repositoryRoot`・`claudePath`・`codeSpanRE`・`crossCheckReviewPath`・`readmeGuides` と 3 つの手引きのパス（`internal/devguard` へ）、`contextPath`・`localReviewPath`（ファイルごと移った `fixpr_docs_test.go` から、`cmd/yt2column` へ）。
  - **写す関数:** `test_helpers.go` の `allowlistedEnv`・`childEnvAllowlist`・`requireSerial`・`serialEnv`（`internal/devguard` へ）。`localReviewStep7`（`internal/devguard` へ）。中身は、`doctestutil.RequireSection` と `doctestutil.ProcedureStep` に文書のパスと手順の番号を渡すだけの 3 行で、手順を読む処理は `internal/doctestutil` にある。
  - 写したものは `internal/devguard/helpers_test.go` に置いた。

  **一時スクリプトが使う一覧:** 行き先の表は `_checks/testmap/table.go` の `moves`、スクリプトのテストの一覧は `_checks/doc_guard_tests.sh` の `scriptTests`、補助の名前の対応は `_checks/testmap/table.go` の `renames`・`fieldRenames` にある。相対パスの文字列の対応（`relativePaths`）は空である。新しいパッケージは `cmd/yt2column` と同じ深さにあるためである。

  **#1208（タスク 0141）:** `origin/main` にあるのは 0141 の要件定義書だけで、`cmd/yt2column` のテストに触れるコミットはない（`git log origin/main -- cmd/yt2column/`）。

  **網の守り:** `internal/devguard` には要らない。移したテストの子のプロセスには、`cmd/yt2column` の `TestMain` が閉じたループバックに向けた代理の変数が渡っていたが、`internal/devguard` では開発者の環境の値が渡る。その子のうち `go` を起こすもの（`make deadcode` の `go list` など）が読むのは、外のモジュールを要しないモジュール（このリポジトリの `go.mod` と一時的なフィクスチャ）か、偽のコマンドなので、閉じた代理は網を止める役を負っていなかった。`cmd/yt2column/main_test.go` の守りは、本物の DeepSeek のクライアントに届いたテストを網に出さずに失敗させるものである。`internal/devguard` のテストは LLM のクライアントを取り込まず、起こす子のプロセス（`git`・`make`・`jq`・`deadcode`・`sh`）も HTTP の代理を使わない。`internal/devscripts` も同じく、起こすのは `git`・`bash`・`go` だけで、LLM のクライアントを取り込まないので要らない。
- **ステップ 3-8・4-3（AC-24 の途中の確かめ）:**
  - **ステップ 3-8（`2d68d3fc`）:** 製品側だけのパッケージを、製品側の起点（`ProductRoots` をホストで、`ProductWasmRoots` を `GOOS=js GOARCH=wasm` で）の `go list -tags test -deps` から、開発側の起点（`DevCommands` だけ。移したテストのパッケージを含めない）の `go list -tags test -deps` を除いて求めた（37 個。ステップ 4-3 の指摘を受けて求め直した）。`go list -tags test -deps -test ./internal/devguard` のモジュールの中のパッケージ（`internal/cmdrunner`・`internal/cmdrunner/testutil`・`internal/doctestutil`・`internal/fixprguard`・`internal/fixprguard/fixprguardtest`・`internal/ghci`・`internal/godepstest`・`internal/strictjson`・`internal/tasknaming` と自身）との共通部分は空だった。
  - **ステップ 4-3（`012ff10a`）:** 製品側だけのパッケージ 37 個を、製品側の起点の依存から、`DevCommands` だけの依存（`go list -tags test -deps`）を除いて求めた（移したテストのパッケージを起点に含めない。要件定義書 §6 の定義）。`go list -tags test -deps -test ./internal/devscripts` のモジュールの中のパッケージ（`internal/cmdrunner`・`internal/decide`・`internal/doctestutil`・`internal/godepstest`・`internal/planmarker`・`internal/snapshottest`・`internal/tasknaming` と自身）との共通部分は空だった。
- **ステップ 7-1（共有のパッケージの値）:** 移動の後の値は `internal/cachelock`・`internal/signalrun`・`internal/strictjson` の 3 つである（2026-12-02、`origin/main` の `7812f68e`）。設計の時点の 4 つから `internal/snapshottest` が外れた。製品側で取り込む `_test.go` でないファイルが `internal/devscripts` の `_test.go` に移ったためである。値は、製品側の一覧（`Lists.Product`: 製品の 2 つのコマンドの `go list -tags test -deps`（`linux` と `darwin`、`race` のタグの有無）に、`js/wasm` の 2 つのコマンドの同じ一覧を足したもの）と、開発ツールのコマンドの同じ一覧の共通部分で、境界のテスト（`boundary_test.go` の `declaredSharedPackages`）が同じ計算で確かめる。
- **ステップ 7-3（付録 A.2、CI のログ、AC-40）:**
  - **付録 A.2:** `origin/main`（`7812f68e`）で作り直した（2026-12-02）。`go list -tags test ./...` の各パッケージのうち、`DOC_GUARD_PKGS`（`./internal/testsplit` を含む 12 個）にないもの 64 個のテストのファイルと `test_helpers*.go` を、`"../`・`godepstest.`・`--show-toplevel`・`filepath.Join("..", …)`・`repositoryRoot`・`runtime.Caller`・`os.Getwd`・リポジトリのファイル名の文字列で探し、当たったものを読んだ。付録 A.2 の表にない当たりは、外のファイルを読まない（`internal/artifact`・`internal/fixprguard`・`internal/fixprroute`・`internal/snapshottest` のテストの入力の文字列と一時的なディレクトリの中のシンボリックリンク、`internal/mergepr`・`internal/numreserve` の偽の git の出力、`internal/ciskip` の入力の文字列）か、スクリプトのテストである（`internal/devscripts` は `.claude/` の下のファイルと、開発側のパッケージのソースと `go.mod`（R1）だけを読む）。付録 A.2 の各行（`internal/ciskip`・`internal/ghci`・`internal/extjob`・`internal/extjob/devbackend`・`internal/godepstest`・`internal/ytdlpsource`・`Makefile` と `ci.yml` を読む 6 つのパッケージ・`testdata/` を読む 7 つのパッケージ）は、読むファイルがそのとおりで、AC-25 の範囲に収まる。`internal/config`・`internal/coveragecompare`・`internal/llm/devfake` は `DOC_GUARD_PKGS` に入っている。
  - **CI のログ（1.2 の決定 3、2026-12-03 に取得）:** 読んだのは、PR の番号と `testsplit:` の結果の 1 行だけである。
    - **#1286（PR-6 自身、R1 のファイルを含む）:** `testsplit: product=true dev=true reason=none`。
    - **#1287（PR-6 の後にマージされた、文書だけの PR）:** `testsplit: product=false dev=false reason=none`。`Test (product)`・`Test (dev)`・`Code Quality & Lint`・`Browser extension` は `SKIPPED`、`Documentation guard`・`Secret scan` は `SUCCESS` だった。
    - **#1302（PR-6 の後にマージされた、製品のパッケージと `docs/` だけの PR、2026-12-03 に取得）:** 変えたのは `internal/` の Go のパッケージと `docs/` の下のファイルだけである。最後のコミット `92f3a1b2`（run `47016244760`）は `testsplit: product=true dev=false reason=none`、その前のコミット `041811e5`（run `47015043766`）も同じだった。
    - **#1292（PR-6 の後にマージされた、`.claude/` と `docs/` だけの PR、2026-12-04 に取得）:** 変えたのは `.claude/` と `docs/` の下のファイルだけである。最後のコミット `df1c61fa`（run `47211567181`）は `testsplit: product=false dev=true reason=none` だった。
    - **足りないもの:** なし。1.2 の決定 3 が求める 2 種類のログ（#1292 の `product=false dev=true` と #1302 の `product=true dev=false`）がそろった。
  - **AC-40:** `2466e9df5f6ef73de07b9a288f3c1727fde349bb` で走らせた（2026-12-03）。`make test` は終了コード `0`（最後の行は `ok  	github.com/isseis/yt2column/internal/publisher`）、`make lint` は終了コード `0`（`0 issues.`、続けて `go vet -tags integration ./...`）、`make deadcode` は終了コード `0`（出力なし）、`make ext-check` は終了コード `0`（最後は `build-dev` の成功）。

## 8. 成功基準 (Success Criteria)

- **機能:** AC-01〜AC-40 が、§7 の確かめで通る。
- **品質:** 新しいコードの分岐と拒否の経路に単体のテストがあり、各テストは壊すと失敗することを確かめてある。移動の各コミットの `make coverage-compare` が PASS である。
- **セキュリティ:**
  - 信頼できない入力（変更したファイルのパス、`go list` と `git ls-tree` の出力、ciskip が読む一覧）の上限と拒否が、すべて両方を走らせる結果か、スキップしない結果になる（設計書 5.2）。
  - ワークフローの権限は変わらない。
- **文書:** `CLAUDE.md`・`dev_tools.md`・`package_reference.md`・付録 A.3 の文書が、変更の後のパッケージとジョブを述べる。4 つの ADR の食い違いの文が残っていない。

## 9. 次のステップ (Next Steps)

- PR-7 のマージの後、`/runpr` がタスクの issue（#1181）を閉じる。
- タスク 0141（#1208）は、本タスクの完了を待って始める。
- 本タスクの後も、`check-changes` のログで、走るジョブが規則のとおりであることを見る。違えば issue にする。

## 変更履歴

- 2026-12-01 承認（isseis、#1250）
- 2026-12-01 セッション中の再承認：doc-guard が internal/devguard などを走らせることを、新しいテスト TestDocGuardRunsDevGuards で守ることにした（isseis、#1272）
- 2026-12-01 セッション中の再承認：一時スクリプトは、チェックアウトした木が要るときだけ git archive で取り出すことにした（isseis、#1272）
- 2026-12-02 セッション中の再承認：TestDocGuardRunsDevGuards が確かめるパッケージを internal/devguard だけに絞った（isseis、#1272）
- 2026-12-02 セッション中の再承認：ステップ 5-1・5-2 を、`testsplit run`（Go）と `build/` へのビルドに合わせて改めた（isseis、#1281）
