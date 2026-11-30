# 実装計画書：製品側と開発側のテストの分離

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書）と [02_architecture.md](02_architecture.md)（設計書）に基づく実装計画である。用語（起点、製品側と開発側のパッケージ、共有のパッケージ、テストの補助のパッケージ、スクリプトのテスト、文書ガード、各ジョブのパッケージの一覧、各ジョブを走らせるディレクトリ、製品側と開発側をまたいで読むテスト）と規則 R1〜R7 は両書のとおりに使う。

## 1. 実装概要 (Implementation Overview)

**目的:** 変更したファイルを規則 R1〜R7 で分類する開発ツール `testsplit` を作り、CI の Go のテストのジョブを製品側（`Test (product)`）と開発側（`Test (dev)`）に分ける。`cmd/yt2column` の開発プロセスのテストを `internal/devguard`（文書ガード）と `internal/devscripts`（スクリプトのテスト）へ移し、`internal/ciskip` の非コードの規則とジョブの一覧をそろえる。製品側と開発側の手元用と CI 用の make のターゲットを足し、境界のテストで製品側と開発側の境界を守る。

**実装方針:**

- 設計書 §8 の順序（1〜7）をフェーズの順序とし、5 本の PR に分ける（3.2）。スクリプトのテストの移動だけは、設計書 §8 が許す「先に移す」形をとり、文書ガードの移動と同じ PR に入れる（1.2 の決定 1）。
- テストを移すコミットは、移動だけを含む単独のコミットにする。各コミットで、その親を BASE とする `make coverage-compare` を走らせ、出力をコミットのメッセージと PR の説明に残す（AC-28、`CLAUDE.md` の「Testing Strategy」）。
- 移したテストの関数の中身は、AC-27 が許す直し（パッケージの宣言、import、補助の名前の参照、読むファイルの相対パス）のほかは変えない。新しい確かめは、新しいテストの関数に置く（設計書 3.7）。
- 各 PR は、自分が変えたものを述べる文書と、ADR の決定の下の食い違いの文のうち解消した部分を、その PR で直す（1.2 の決定 4）。
- Go のソースのコメント・識別子・文字列リテラルは英語にする。計画書の本文は日本語で書く。

### 1.1. 既存コード調査結果

調べた時点は `origin/main`（`a6ddad14`）である。タスク 0137 の PR-3・PR-4 はまだ入っていない（`docs/tasks/0137_decision_script_language/03_implementation_plan.md:232-233` が未チェック）。0137 は、判定のスクリプトの削除と、スクリプトのテストの書き換えを残している。本計画の実装は 0137 の完了の後に始めるので、下の調査はステップ 1-1 と 3-1 で、そのときの `origin/main` に当てはめ直す。

- **`cmd/yt2column` のテストのファイル:** 設計書 付録 A.1 の一覧に加え、0137 の PR-1 が足した `decide_launcher_test.go` がある（`ls cmd/yt2column`、`a6ddad14`）。これは `.claude/commands/_lib/decide-launcher.sh` を走らせるスクリプトのテストで、`internal/devscripts` へ移す（設計書 3.7 の「タスク 0137 の後の当てはめ」）。
- **新しいパッケージ:** `internal/testsplit`・`cmd/testsplit`・`internal/devguard`・`internal/devscripts` は、まだない。`cmd/` の下のコマンドは、`chief`・`ciskip`・`coveragecompare`・`decide`・`fixprguard`・`mergepr`・`numreserve`・`yt2column`・`yt2column-extjob`・`yt2column-wasm`・`yt2column-wasm-dev` の 11 個である（`ls cmd`、`a6ddad14`）。`DevCommands` には `cmd/decide` と `cmd/testsplit` も入れる。
- **`_test.go` だけのパッケージと `package_reference.md`:** `internal/pipeline/pipeline_test.go:632` の `TestPackageReferenceListsPackages` は、`_test.go` でない Go のファイルを持つパッケージと `testutil` だけを「行が要るパッケージ」として数え、それ以外の行を古い行（stale）として失敗させる（`pipeline_test.go:640-643`・`:662-669`、`a6ddad14`）。今は `_test.go` だけのパッケージがないので、この扱いが問題になったことはない。`internal/devguard` と `internal/devscripts` の行（AC-35）を足すには、このガードが `_test.go` だけのパッケージも数えるように直す必要がある（ステップ 3-6）。
- **共有の補助:** 付録 A.4 の補助は、決定 2 のとおり扱う。
  - **写すもの:** パスの定数・正規表現の変数などの値（`repositoryRoot`・`codeSpanRE`・`markdownLinkRE`・`numberedStep`・`mentionCheckCommand`・各文書のパスの定数）
  - **`internal/doctestutil` に公開して置くもの:** 文書を読む関数（`codeTexts`・`firstCodeSpan`・`markdownLinkTargets`・`checkLinkCount`・`linkOpenerCount`・`docPathRefs` とその仲間・`requireSection`・`procedureStep`・`flat`・`headingSection`・`itemSection` など）
  - **写すもの（取り込めないため）:** `cmd/yt2column/test_helpers.go` の `allowlistedEnv`・`childEnvAllowlist`・`requireSerial`・`serialEnv`。このファイルは製品のパッケージを取り込むので、`internal/devguard` からは使わない（設計書 3.7）。
  - **`makeDryRun`・`firstGoTestArguments`（`makefile_test.go:221`・`:326`）:** `internal/maketestutil` に似た補助（`RunTarget` など、`internal/maketestutil/make.go:155`）があるので、重なる部分はそちらを使う。重ならない部分は、文書を読む関数と同じく `internal/doctestutil` に置く。
  - 実際の一覧は、0137 の後のテストでステップ 3-1 が決め直す。
- **`internal/doctestutil` の取り込みの制約:** 補助を足した後も、`internal/doctestutil` は製品側と開発側のどちらの `_test.go` でないファイルからも取り込まない（設計書 3.7）。今は `_test.go` だけが取り込む。
- **`internal/llm/devfake/deps_test.go`:** `:12` で `internal/privatefile` を取り込み、`:32` で型からパッケージのパスを得る。`internal/godepstest/godepstest.go:219` の `MustPackagePath` で置き換える（設計書 3.2）。
- **`TestEnvAccessConfined` の許可の一覧:** `internal/config/envaccess_test.go:66` は、`cmd/yt2column` のうち `main.go` だけを名指す。移すテストのファイルは許可の一覧になく、移動で一覧を直す必要はない（`a6ddad14`）。
- **ワークフローを読むテスト:** `internal/ciskip/workflow_pin_test.go` が `ci.yml` を読む補助（`readWorkflow`、`:1282` で使用）と、手順のシェルを偽の `go`・`git` で走らせる仕組み（`TestCIWorkflowCheckStepExecution`、`:987`）を持つ。新しいジョブの中身の確かめ（AC-11・AC-12・AC-14・AC-18）と、R1 のパスの固定の一覧の確かめも、このファイルに置き、`ci.yml` を読む補助を再利用する。新しい YAML の読み取りは作らない。
- **`ci.yml` を名指すほかのテスト:** `internal/transcript/makefile_test.go:130` の `TestCIRunsParseNorace`、`internal/ghci/workflows_test.go:44`・`:50`、`extension/test/repository.test.ts:213-235`（「Classify changed files」の手順の形の固定）がある。ステップ 5-3 で、変更の後の手順に合わせる。
- **`make -n` の補助:** `internal/maketestutil` は、make のターゲットを偽のコマンドで走らせる補助（`RunTarget`）と、テストの時間の判定の補助を持つ。新しいターゲットのフラグの固定のテスト（ステップ 4-2）で再利用する。
- **移すテストを名指すコードのコメント:** `internal/decide/review_records.go` と `.claude/commands/_lib/` の各スクリプト（0137 の後も残るもの）が、`cmd/yt2column` のテストのファイルを名指す（`rg 'cmd/yt2column/(review_records|high_review|adr_candidates|decide_launcher)'`、`a6ddad14`）。ステップ 3-6 で直す。`internal/chief/testdata/plans/` の試料は過去の計画書の写しなので直さない。
- **具体的な型への振り分け:** 本タスクの設計は、具体的な型による例外を設けない。`PackageDirs` は非公開のフィールドを持ち、`ComputePackageDirs` と `ParsePackageDirs` だけが作る（設計書 3.3）。同じパッケージの中で合成リテラルを使わないことは、ステップ 1-3 の実装で守る。

### 1.2. 計画の際に決めたこと（2026-12-01）

1. **スクリプトのテストを、文書ガードと同じ PR で `internal/devscripts` へ移す:**
   - PR-2 で両方を移し、`./internal/devscripts` は PR-4（CI の変更）までの間だけ `DOC_GUARD_PKGS` に入れておく。PR-4 で外す（設計書 §8 の「先に移す場合」）。
   - **理由:** 最もリスクの高い PR-4（ワークフロー・`ciskip`・`testsplit` の結線）が、テストの移動の差分を含まずに済む。`coverage-compare` の実行も PR-2 にまとまる。
   - 人がこの推奨のとおりに選んだ。ADR: なし（PR の切り方で、タスクの中で閉じる）。
2. **2 つ以上のパッケージが使う補助は、値を写し、関数を `internal/doctestutil` に置く:**
   - パスや正規表現などの値は、各パッケージに写す。文書を読む関数は、`internal/doctestutil` に公開して置く。`cmd/yt2column/test_helpers.go` の補助は写す（1.1）。
   - **理由:** 値は写しても食い違いの害が小さく、関数は 1 か所に置けば DRY を保てる。`internal/doctestutil` は文書を読むテストの補助のパッケージとして既にある。
   - 人がこの推奨のとおりに選んだ。ADR: なし。
3. **本物の CI での確かめは、使い捨ての PR を作らず、ログを読んで記録する:**
   - AC-02〜AC-06・AC-15 は、一時的なリポジトリでの `testsplit classify` の結合テストと、ワークフローの手順を偽の `go`・`git` で走らせるテストで確かめる。
   - 本物の CI は、PR-4 と、PR-4 と PR-5 の間にマージされた PR の `check-changes` のログを、PR-5 の `/runplan` が読んで §7「実地確認の記録」に記録する。
   - **理由:** 使い捨ての PR は、CI の時間と人の手間がかかるうえ、結合テストが確かめる以上のことをほとんど足さない。
   - 人がこの推奨のとおりに選んだ。ADR: なし。
4. **文書と ADR の食い違いの文は、各 PR で直す:**
   - 各 PR は、自分が変えたものを述べる文書（`CLAUDE.md`・`dev_tools.md`・`package_reference.md` など）を直す。ADR-0057・ADR-0054・ADR-0038・ADR-0016 の食い違いの文は、その PR で解消した部分を削る。PR-5 は、残りの棚卸しと AC-39 の確かめを行う。
   - **理由:** 設計書 3.6・5.3 は、`CLAUDE.md` の例外を実装と同じ PR で直すと定めている。最後にまとめると、その間 `main` の文書が実態と食い違う。
   - 人がこの推奨のとおりに選んだ。ADR: なし（ADR-0057 などの決定を変えない）。
5. **#1208（タスク 0141）との順序:** 0141 の要件定義書（`origin/isseis/0141-test-spawn-reduction-01`、`draft`）は、着手の前に 0137 と 0140 の完了を待つと定めている。そのため、本タスクが先に進む。人に尋ねる未決事項ではないので、事実として記録する。ADR: なし。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: `internal/testsplit` と `cmd/testsplit`（PR-1、設計書 §8 の 1）

#### ステップ 1-1: 着手の前の確かめ

- [ ] `git fetch origin main` の後、`origin/main` でタスク 0137 の最後の PR（PR-4）がマージ済みであることを、0137 の計画書の `PR がマージされた` で確かめる。済んでいなければ、何も変えずに止まり、人に報告する。
- [ ] そのときの `cmd/` の下のコマンドを `go list ./cmd/...`（ホストと `GOOS=js GOARCH=wasm`）で列挙し、§1.1 の一覧との違いを §7「実地確認の記録」に書く。

#### ステップ 1-2: 宣言と、製品側と開発側とジョブの一覧の計算（設計書 3.1・3.2）

**変更するファイル:** `internal/testsplit/`（新規）

- [ ] `ProductRoots`・`ProductWasmRoots`・`DevTestPackages`・`DevCommands`・`ClassifierDirs` を、呼ぶたびに新しいスライスを返す関数として置く。`DevTestPackages` は、この PR では空にする（パッケージを作るステップ 3-5 で加える）。
- [ ] `go list` の呼び出しを 1 か所にまとめる。`-e` を付けず、環境の値（`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`）を渡し、ルートとディレクトリをシンボリックリンクを解決して比べる。ホストの構成（`linux`・`darwin` と `race` のタグの有無）と `js/wasm` の構成を、設計書 3.2 のとおりに作る。
- [ ] 製品側と開発側のパッケージ、すべてのパッケージ、ジョブへの割り当て、各ジョブを走らせるディレクトリを、設計書 3.2 の手順 1〜5 のとおりに求める。

**完了条件:** ステップ 1-5 の単体のテストと結合のテストが通る。

#### ステップ 1-3: 規則と、パッケージのディレクトリの一覧（設計書 3.3）

**変更するファイル:** `internal/testsplit/`

- [ ] `Rule`・`PackageDirs`（`ComputePackageDirs`・`ParsePackageDirs`・`Rule`・`MarshalHead`・`MarshalDeleted`）・`Triggers`・`Jobs`・`Decision`・`ErrPackageDirs` を、設計書 3.3 のとおりに置く。`PackageDirs` と `Triggers` を作るのは構築の関数だけにし、パッケージの中でも合成リテラルで作らない。
- [ ] HEAD のパッケージのディレクトリを 3 つの `go list` の和で、消したパッケージのディレクトリを `git ls-tree -r -z --name-only <merge-base>` から求める（Go が無視するディレクトリを除く）。
- [ ] `ParsePackageDirs` の検証の規則（64 KiB、NUL と CR、行の形、重複、HEAD の一覧は空でない）を、設計書 3.6 のとおりに置く。

#### ステップ 1-4: `cmd/testsplit` の 2 つのサブコマンド（設計書 3.4・§4・5.2）

**変更するファイル:** `cmd/testsplit/main.go`（新規）、`internal/testsplit/`

- [ ] `classify` を、設計書 3.4 の入力・時間の上限・出力のファイル（書く順序と、一時ファイルからの名前の変更）・ログのとおりに作る。git は `cmdrunner.GitHardening` を付けて起動する。
- [ ] 入力の上限と拒否（変更したファイルの一覧と `git ls-tree` は 16 MiB と 100,000 件、`go list` の 1 回の出力は 16 MiB と 10,000 行）と、`Reason` の値を、設計書 §4・5.2 のとおりに置く。`ReasonNone` 以外では 2 つの一覧を空にする。
- [ ] 宣言にないコマンドがあるときは、`undeclared_command` で両方を走らせる。
- [ ] `packages product|dev` を、設計書 3.4 のとおりに作る（ホストの `GOOS` の `go list -tags test ./...` が列挙するものだけに絞り、失敗と空の一覧では標準出力に何も書かずに `1` で終わる）。
- [ ] 終了コードは、引数を読めないとき `2`、そのほかの失敗のとき `1` にする。

#### ステップ 1-5: テスト（設計書 7.1・7.2）

**変更するファイル:** `internal/testsplit/*_test.go`・`cmd/testsplit/main_test.go`（新規）

- [ ] 規則の表のテスト（`TestPackageDirsRule`・`TestTriggersJobs`）を、合成した `PackageDirs` と `Triggers` で書く。各規則は、より下の規則にも当たる入力で、下の規則だけでは別の結果になることを先に確かめてから確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。設計書 7.1 の入力の場合（境界の比べ方、最も深いパッケージ、パッケージでないサブディレクトリ、制御文字、名前の変更の両方の名前、どの `go list` も列挙しない `.go` のディレクトリ）を含める。
- [ ] 一覧の往復と拒否のテスト（`TestPackageDirsRoundTrip`・`TestParsePackageDirsRejects`）を書く。
- [ ] 偽の `git` と `go` で、拒否する形・上限の超過・時間の超過・空の差分（ツリーが同じときと違うとき）が、宣言した理由と両方を走らせる結果になり、一覧のファイルが空になることを確かめる（`TestClassifyFallback`）。ログの 1〜3 行目、`%q`、1,000 行の上限も確かめる（`TestClassifyLog`）。
- [ ] 一時的なリポジトリでの結合のテスト（`TestClassifyTempRepo`）を書く。製品側の起点・開発側の起点・共有のパッケージ・テストの補助のパッケージを持つリポジトリで、AC-02〜AC-06・AC-09・AC-15〜AC-17 の代表の変更と、R3（変更の前のコミットにだけあるパッケージ）を確かめる。一時的なディレクトリのシンボリックリンク（macOS の `/var`）でのルートの解決もここで確かめる。
- [ ] `packages` のテスト（`TestPackagesCommand`）と、`cmd/testsplit` の引数と終了コードのテストを書く。
- [ ] 各テストについて、確かめるものを壊すと失敗することを確かめ、コミットのメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

#### ステップ 1-6: 文書（設計書 3.11・5.3）

- [ ] `CLAUDE.md` の「Declare, don't infer」に、`internal/testsplit` の例外（範囲・理由・境界）を設計書 5.3 のとおりに足す。
- [ ] `docs/dev/conventions/package_reference.md` に `cmd/testsplit` と `internal/testsplit` の行を足す（`TestPackageReferenceListsPackages` が求める）。
- [ ] ADR-0057 の食い違いの文から、「分類のツール `testsplit` はまだない」を削り、「CI はまだ呼ばない」に改める。

### PR-1 作成ポイント: testsplit classifier tool

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6

**推奨タイトル**: `feat(0140): 製品側と開発側を分類する開発ツール testsplit を追加`

**レビュー観点**: 規則 R1〜R7 の順序と前方一致の比べ方（ディレクトリの境界、最も深いパッケージ、正規化しないこと） / 信頼できない入力（差分・ls-tree・go list）の上限と拒否が、すべて両方を走らせる結果になること / go list のビルドの構成（linux・darwin・race・js/wasm）とルートの解決 / 出力のファイルを書く順序と、失敗のときの空の一覧

**実装モデル要件**: high

**判定理由**: ステップ 1-3・1-4 が、PR の作者が決める入力を読む CI の分類の関門（mkplan の panel-mode の、セキュリティの関門と重い CI の面）に当たり、上位モデル未満では入力の拒否の漏れや規則の順序の誤りで、テストの押し漏れを生むおそれがあるため

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: `internal/llm/devfake` の取り込みの除去（PR-2、設計書 §8 の 2）

#### ステップ 2-1: `deps_test.go` の直し（設計書 3.2）

**変更するファイル:** `internal/llm/devfake/deps_test.go`

- [ ] `internal/privatefile` の取り込みを除き、禁止の依存のパスを `godepstest.MustPackagePath(t, "./internal/privatefile")` で得る。`TestDependencies` の名前と確かめる内容は変えない。
- [ ] 禁止の依存を足す変更（`internal/privatefile` を取り込む）で、`TestDependencies` が失敗することを確かめ、コミットのメッセージに書く。
- [ ] `./internal/llm/devfake` を `DOC_GUARD_PKGS` に加えるのはステップ 3-5 で行う。

### フェーズ 3: テストの移動（PR-2、設計書 §8 の 3 と、1.2 の決定 1）

#### ステップ 3-1: 棚卸しの作り直し（設計書 付録 A、H-01）

- [ ] そのときの `origin/main` の `cmd/yt2column` の各テストの関数に、残す・`internal/devguard`・`internal/devscripts` の行き先を、要件定義書 §6 と設計書 3.7 の定めで決め直す。0137 が変えたテスト（`decide_launcher_test.go` を含む）を含める。
- [ ] 付録 A.1 の表（行き先と、外で読むファイル）と A.4 の表（共有の補助と、1.2 の決定 2 による扱い）を作り直し、§7「実地確認の記録」に書く。付録 A.2（`doc-guard` の外のパッケージで、ディレクトリの外を読むテスト）も、そのときのモジュールで作り直す。
- [ ] 一時スクリプト `_checks/testmap/` と `_checks/doc_guard_tests.sh` が使う、スクリプトのテストの一覧と、行き先の一覧をこの表から作る（§7 の一時スクリプト記録）。

#### ステップ 3-2: 共有の補助を `internal/doctestutil` へ置く

**変更するファイル:** `internal/doctestutil/`、`cmd/yt2column/*_test.go`

- [ ] 1.2 の決定 2 で `internal/doctestutil` に置く関数を公開して移し、`cmd/yt2column` のテストの参照をその名前に改める。関数の中身は変えない。移動の前と同じテストが通ることを確かめる。
- [ ] `internal/doctestutil` に置いた関数に、既存のテストのない分岐が生まれた場合だけ、`internal/doctestutil` のテストを足す。
- [ ] このコミットはテストを消さない。`internal/doctestutil` を取り込むのが `_test.go` のファイルだけであることを確かめる。

#### ステップ 3-3: `internal/devguard` の作成と、文書ガードの移動（設計書 3.7）

**変更するファイル:** `internal/devguard/*_test.go`（新規）、`cmd/yt2column/*_test.go`

- [ ] ステップ 3-1 の表で `internal/devguard` に行くテストを、1 つのコミットで移す。ファイルの一部を移すもの（`docpaths_test.go`・`makefile_test.go`・スクリプトのテストのファイルに同居する呼び出しの箇所のガードなど）は、関数ごとに移す。写す値と `test_helpers.go` の補助は、`internal/devguard` の `_test.go` に写す。
- [ ] `internal/devguard` は `_test.go` だけを持ち、製品のパッケージを取り込まない（AC-24）。
- [ ] このコミットで、その親を BASE とする `make coverage-compare` を走らせ（10 分以上の時間の上限か、バックグラウンドで）、最後の行が `coverage-compare: PASS` であることを確かめて、出力をコミットのメッセージに書く（AC-28）。
- [ ] `internal/devguard` のテストを `go test -tags test -race ./internal/devguard` で走らせ、すべて通ることを確かめる。

#### ステップ 3-4: `internal/devscripts` の作成と、スクリプトのテストの移動（設計書 3.7）

**変更するファイル:** `internal/devscripts/*_test.go`・`internal/devscripts/testdata/`（新規）、`cmd/yt2column/`

- [ ] ステップ 3-1 の表で `internal/devscripts` に行くテスト、補助（`test_helpers_bash.go`・`test_helpers_gitfixture.go` は `_test.go` のファイルにする）、`testdata/review_records/` を、1 つのコミットで移す。
- [ ] `cmd/yt2column/main_test.go` の `TestMain` からフィクスチャの写しの部分を除き、`internal/devscripts` の新しい `TestMain` に置く（設計書 3.7）。
- [ ] ステップ 3-3 と同じく `make coverage-compare` を走らせ、出力をコミットのメッセージに書く（AC-28）。

#### ステップ 3-5: `DOC_GUARD_PKGS` と `DevTestPackages`（設計書 3.10）

**変更するファイル:** `Makefile`、`internal/testsplit/`

- [ ] `DOC_GUARD_PKGS` に `./internal/devguard`・`./internal/config`・`./internal/coveragecompare`・`./internal/llm/devfake` を加える。`./internal/devscripts` は PR-4 まで一時的に加え、その旨と外す PR を Makefile のコメントに書く。
- [ ] `Makefile:129` の `doc-guard` の前のコメントを、設計書 3.10 の定め（文書ガードと、製品側と開発側をまたいで読むテスト）に改める。
- [ ] `testsplit.DevTestPackages` に `./internal/devguard` と `./internal/devscripts` を加える。

#### ステップ 3-6: 文書とガードの直し（設計書 3.11、付録 A.3）

- [ ] `internal/pipeline/pipeline_test.go` の `TestPackageReferenceListsPackages` を、`_test.go` だけのパッケージも行が要るパッケージとして数えるように改める。`internal/devguard` の行を消すと失敗することを確かめる。
- [ ] `package_reference.md` に `internal/devguard` と `internal/devscripts` の行を足す（AC-35）。
- [ ] 付録 A.3 の箇所（ステップ 3-1 で作り直したもの）のうち、移したテストのパッケージを名指す箇所を直す。`CLAUDE.md`（`make doc-guard` の項と、`TestGitIsNotXcrunStub` などのパッケージ）、`docs/dev/conventions/adr.md`、`docs/dev/guides/fixprguard_guide.md`、ADR-0046・ADR-0037、0137 の後も残る `.claude/commands/_lib/` のスクリプトのコメント、`internal/decide/review_records.go` のコメントを含む。タスクの文書は直さない。
- [ ] ADR-0057 の食い違いの文から、「開発プロセスのテストは `cmd/yt2column` にある」を削る。ADR-0016 の食い違いの文を、移動の後の状態（スクリプトのテストは `internal/devscripts` にあるが、PR-4 まで `doc-guard` が走らせる。境界のテストはまだない）に改める。

#### ステップ 3-7: 一時スクリプトと、移動の確かめ

- [ ] §7 の一時スクリプト記録のとおりに、`_checks/testmap/`・`_checks/doc_guard_tests.sh`・`_checks/unchanged.sh`・`_checks/test_cache.sh` を書く。各確かめが少なくとも 1 つの壊し方で失敗することを確かめ、壊した記録を書く。
- [ ] PR-2 の計画された実行を行い、実行の記録を書く。`_checks/testmap/` が出す、移したテストの関数の中身の差分を PR の説明に添える。

### PR-2 作成ポイント: move development-process tests out of cmd/yt2column

**対象ステップ**: 2-1 / 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7

**推奨タイトル**: `refactor(0140): 開発プロセスのテストを internal/devguard と internal/devscripts へ移す`

**レビュー観点**: 各テストの行き先が棚卸しの表と一致し、信頼の境界のガードと呼び出しの箇所のガードが doc-guard に残ること / 移したテストの関数の中身の差分が AC-27 の許す直しに限られること（testmap の出力） / 移動の各コミットの coverage-compare の PASS / internal/doctestutil に置いた補助と、_test.go だけのパッケージへのガードの直し

**実装モデル要件**: high

**判定理由**: ステップ 3-3・3-4 が多数のテストを移す移行（mkplan の panel-mode の、多数のテストの更新を伴う移行）に当たり、上位モデル未満ではテストの中身を許されない形で変えたり、テストや信頼の境界のガードを落としたりするおそれがあるため

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: make のターゲット（PR-3、設計書 §8 の 4）

#### ステップ 4-1: 4 つのターゲット（設計書 3.8）

**変更するファイル:** `Makefile`

- [ ] `test-product`・`test-dev`・`test-product-ci`・`test-dev-ci` を、設計書 3.8 の表のとおりに足す。各レシピは、`make coverage-compare` と同じく、`COVERAGE_COMPARE_GOENV` の環境で `testsplit` を一時的なディレクトリへビルドし、`testsplit packages <product|dev>` の出力をシェルの変数に受けてから `go test` に渡す。ビルドかコマンドが失敗したら、`go test` を走らせずに `0` 以外で終わる。一時的なディレクトリは、どの終わり方でも消す。
- [ ] `test-product` の `$(MAKE) --no-print-directory test-parse-norace` は、`make test` と同じく、レシピの別の行に置く。
- [ ] `test` と `test-ci` のレシピは変えない（AC-30）。

#### ステップ 4-2: フラグの固定と失敗のテスト（設計書 3.8、AC-31・AC-32）

**変更するファイル:** `internal/devguard/product_dev_targets_test.go`（新規）

- [ ] `TestProductDevMakeTargets` を足す。`make -n` で読んだ 4 つのターゲットの `go test` の引数が設計書 3.8 の表のフラグを持つこと、手元用のフラグが `make test` の 1 つ目の `go test` と同じであること、パッケージの一覧に `testsplit packages <product|dev>` の出力を使うこと、`CLAUDE.md` の「Test Commands」に 4 つのターゲットの項目があることを確かめる。`internal/maketestutil` と、ステップ 3-2 で置いた補助を使う。
- [ ] `TestProductDevMakeTargetsStopOnFailure` を足す。偽の `go` で、`testsplit` のビルドの失敗と `packages` の失敗のそれぞれで、`go test` が走らずに `0` 以外で終わることを確かめる。
- [ ] 各確かめを壊すと失敗することを確かめ、コミットのメッセージに書く。

#### ステップ 4-3: 文書

- [ ] `CLAUDE.md` の「Test Commands」に 4 つのターゲットの項目を足し、`make test-ci` の項を「CI と同じフラグとカバレッジで全体を走らせる手元のターゲット」に改める（AC-33、設計書 3.8）。
- [ ] `docs/dev/conventions/dev_tools.md` の「Kinds of tools」の都度ビルド型ツールに `testsplit` を加える。
- [ ] ADR-0057 と ADR-0038 の食い違いの文から、make のターゲットがないことを述べる部分を削る。

### PR-3 作成ポイント: product and dev make targets

**対象ステップ**: 4-1 / 4-2 / 4-3

**推奨タイトル**: `build(0140): 製品側と開発側のテストの make のターゲットを追加`

**レビュー観点**: 一覧の取得が失敗したときに go test が走らないこと / make -n が $(MAKE) の行を実行しない置き方 / 4 つのターゲットのフラグと、make test・make test-ci が変わらないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-1 が、失敗の伝わり方と make -n の振る舞いに依る、2 つ以上の条件を持つシェルのレシピ（mkplan の Conditional checks のスクリプトの分岐と、繰り返す CLI の起動の検証）に当たり、上位モデル未満では空の一覧で go test が今のディレクトリを走らせる誤りを見落とすおそれがあるため

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 5: CI と `internal/ciskip`（PR-4、設計書 §8 の 5）

#### ステップ 5-1: `internal/ciskip` と `cmd/ciskip`（設計書 3.6、F-003）

**変更するファイル:** `internal/ciskip/git.go`・`ciskip.go`・`github.go`、`cmd/ciskip/main.go` とそれぞれのテスト

- [ ] `isNonCodePath` を、`testsplit.PackageDirs.Rule` が `RuleNonCode` を返すかどうかに置き換える。
- [ ] `--pkg-dirs`・`--deleted-pkg-dirs`・`--pkg-dirs-ok` を足し、2 つのファイルを今の `validateDepDirsFile` と同じく読んでから `testsplit.ParsePackageDirs` で検証する。読めない・検証で拒否した・`--pkg-dirs-ok` がちょうど `true` でないときは、`ReasonPkgDirsFailed`（`pkg_dirs_failed`）でスキップしない。
- [ ] `requiredJobNames` の `Test` を `Test (product)` と `Test (dev)` に置き換える。
- [ ] テストを直す。`git_test.go` の非コードの表を R6 に合わせ、設計書 7.1 の 4 つの場合（`.claude/`、パッケージのディレクトリの `.md`、消したパッケージのディレクトリの `.md`、`js/wasm` だけのパッケージの `.md`）がスキップしないことを加える。`ciskip_test.go` と `cmd/ciskip/main_test.go` に 3 つの引数と各拒否を、`github_test.go` に 2 つのテストのジョブのどちらかが欠けるとスキップしないことを加える。
- [ ] 各確かめを壊すと失敗することを確かめ、コミットのメッセージに書く。

#### ステップ 5-2: ワークフロー（設計書 3.5）

**変更するファイル:** `.github/workflows/ci.yml`

- [ ] 「Classify changed files」の `grep` の分類を `go run ./cmd/testsplit classify` に置き換え、手順の環境に `GOTOOLCHAIN: local` を置く。分類のツールの外での R1 の確かめ（`case` のパターン）、`go run` の失敗と結果のファイルの形の誤りのときの両方 `true` と 1 行のログ、`pkg-dirs-ok` の決め方を、設計書 3.5 のとおりに書く。拡張の分類の部分は変えない。
- [ ] 出力を `has-product-changes`・`has-dev-changes`・`has-extension-changes` にし、「Finalize change classification」の ciskip を呼ぶ条件と引数と、`skip=true` のときの 3 つの出力を設計書 3.5 のとおりにする。
- [ ] `test` を `test-product`（`Test (product)`）と `test-dev`（`Test (dev)`）に分け、lint のジョブの `if:` を 2 つの出力の和にする。checkout と Go のセットアップは今の `Test` と同じアクションと版を使う。権限は変えない。

#### ステップ 5-3: ワークフローを読むテスト（設計書 3.12、7.2）

**変更するファイル:** `internal/ciskip/workflow_pin_test.go`、`internal/transcript/makefile_test.go`、`internal/ghci/workflows_test.go`（必要なとき）、`extension/test/repository.test.ts`

- [ ] `TestCIWorkflowCheckChangesPin` と `TestCIWorkflowCheckStepExecution` を、新しい手順に合わせる。偽の `go` と `git` で、`go run` の失敗、結果のファイルの形の誤り、R1 のパスの固定の一覧に当たる変更、ciskip の `skip=true` のそれぞれで、出力と `pkg-dirs-ok` が設計書 3.5 のとおりになることを確かめる。
- [ ] `TestCIWorkflowGoTestJobs` を足す。製品側のジョブが `make test-product-ci`・`make test-parse-norace`・`make build` をこの順に別々の手順で走らせ、開発側のジョブが `make test-dev-ci` を走らせること（AC-11・AC-12・AC-32）、lint のジョブの `if:` が 2 つの出力の和であること（AC-14）、`doc-guard` と `secret-scan` のジョブが `needs` も `if:` も持たないこと（AC-18）を確かめる。
- [ ] `TestCIWorkflowClassifierPathsMatch` を足す。「Classify changed files」の R1 のパスの固定の一覧が、`testsplit.ClassifierDirs` とビルドの設定のファイル（設計書 3.3 の R1 のファイル）に一致することを確かめる。
- [ ] `TestCIRunsParseNorace`、`internal/ghci` のワークフローのテスト、`extension/test/repository.test.ts` の「Classify changed files」の固定を、新しい手順とジョブの名前に合わせる。`make ext-check` を走らせる。
- [ ] 足したテストの各確かめを壊すと失敗することを確かめ、コミットのメッセージに書く。

#### ステップ 5-4: `DOC_GUARD_PKGS` から `internal/devscripts` を外す

- [ ] `DOC_GUARD_PKGS` から `./internal/devscripts` を外し、ステップ 3-5 で書いた一時的な旨のコメントを消す（AC-25）。

#### ステップ 5-5: 文書（設計書 3.6・3.11）

- [ ] `CLAUDE.md` の「Development Notes」と「Commands」の CI のジョブの説明（`Test` ジョブ、`check-changes` が非コードとする範囲）を、変更の後のジョブと分類に改める（AC-36）。
- [ ] `CLAUDE.md` の「Declare, don't infer」の `internal/ciskip` の例外の「the non-code path rule」の範囲を、`internal/testsplit` の分類を使うものに改める（設計書 3.6）。
- [ ] `dev_tools.md` の CI 専用ツールに `testsplit` を加える（「The only one today is `ciskip`」の文を含む）。
- [ ] ADR-0054 と ADR-0038 の食い違いの文を削る。ADR-0057 と ADR-0016 の食い違いの文から、PR-4 で解消した部分（CI のジョブと分類、スクリプトのテストを `doc-guard` が走らせること）を削る。

#### ステップ 5-6: 一時スクリプトの実行

- [ ] `_checks/ciskipdecl/` を、§7 の一時スクリプト記録のとおりに書き、壊した記録を書く。
- [ ] PR-4 の計画された実行（`_checks/ciskipdecl/`・`_checks/unchanged.sh`・`_checks/doc_guard_tests.sh`・`_checks/testmap/`）を行い、実行の記録を書く。

### PR-4 作成ポイント: split CI test jobs and align ciskip

**対象ステップ**: 5-1 / 5-2 / 5-3 / 5-4 / 5-5 / 5-6

**推奨タイトル**: `ci(0140): CI のテストのジョブを製品側と開発側に分け、ciskip をそろえる`

**レビュー観点**: check-changes の失敗・形の誤り・R1 の固定の一覧で、両方のジョブが走ること / ciskip がパッケージのディレクトリの一覧を読めないときと、親コミットにどちらかのテストのジョブがないときにスキップしないこと / ciskip のテストでないコードの差分が AC-22 の 3 つに限られること（ciskipdecl の出力） / 拡張のジョブ・doc-guard・secret-scan の条件が変わらないこと

**実装モデル要件**: high

**判定理由**: ステップ 5-1・5-2 が、CI のワークフローと ciskip のスキップの関門を変える（mkplan の panel-mode の、重い CI の面とセキュリティの関門）ステップに当たり、上位モデル未満ではフェイルセーフの経路の漏れで、テストのジョブを走らせない PR を生むおそれがあるため

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 6: 境界のテスト（PR-5、設計書 §8 の 6）

#### ステップ 6-1: 境界のテスト（設計書 3.9）

**変更するファイル:** `internal/testsplit/boundary_test.go`（新規）、`Makefile`

- [ ] 実際のモジュールで、設計書 3.9 の項目を確かめるテストを足す。境界（AC-16・AC-17・AC-24）、分割（AC-13 と、`.go` のファイルを持つディレクトリと HEAD のパッケージのディレクトリの一致）、宣言との一致（共有のパッケージ、起点の存在、`cmd/` の下のコマンドの宣言、`ClassifierDirs` が実際の依存を含むこと）、AC-16・AC-17 の例のディレクトリ、コンパイルの依存に現れない読み取り（シンボリックリンクと埋め込みのファイル）である。
- [ ] 共有のパッケージの宣言を、`internal/testsplit` のテストのファイルに、移動の後の値で置く。値は `go list` で求め直し、§7「実地確認の記録」に書く。
- [ ] 読んだソースをテスト結果キャッシュの鍵に含める（`internal/godepstest/godepstest.go:175` の `trackSources` と同じ仕組み）。
- [ ] `./internal/testsplit` を `DOC_GUARD_PKGS` に加える。
- [ ] 各確かめについて、確かめるものを壊す変更（例えば、製品側のテストに開発側だけのパッケージの取り込みを足す、宣言からコマンドを 1 つ除く）で失敗することを確かめ、コミットのメッセージに書く。

### フェーズ 7: 文書と ADR の仕上げ、完了の確かめ（PR-5、設計書 §8 の 7）

#### ステップ 7-1: 残りの文書と ADR（設計書 3.11、AC-35・AC-39）

- [ ] 付録 A.3 の箇所と、ステップ 3-1 の棚卸しの残りを見直し、移したテストのパッケージを名指す箇所が直っていることを確かめる。
- [ ] `make test-ci` を名指すテストのコメントのうち、CI がそのターゲットを呼ぶと読めるものを直す（設計書 3.12 の最後の段落）。
- [ ] ADR-0057・ADR-0054・ADR-0038・ADR-0016 の決定の下に残る、#1181 を指す食い違いの文を削る（AC-39）。

#### ステップ 7-2: 完了の確かめ

- [ ] 付録 A.2 の棚卸しを、そのときのモジュールで作り直し、`doc-guard` の外のパッケージのテストがディレクトリの外で読むファイルが AC-25 の範囲に収まることを確かめて、§7「実地確認の記録」に書く。
- [ ] PR-5 の計画された実行（`_checks/test_cache.sh`・`_checks/doc_guard_tests.sh`・`_checks/unchanged.sh`）を行い、実行の記録を書く。
- [ ] PR-4 と、PR-4 と PR-5 の間にマージされた PR の `check-changes` のログ（分類の結果と理由の行）を読み、§7「実地確認の記録」に書く（1.2 の決定 3）。ログの取得はネットワークを使うので、人の承認を得てから行う。
- [ ] `make test`・`make lint`・`make deadcode`・`make ext-check` を走らせ、結果を §7 に書く（AC-40）。

### PR-5 作成ポイント: boundary test and final documentation

**対象ステップ**: 6-1 / 7-1 / 7-2

**推奨タイトル**: `test(0140): 製品側と開発側の境界のテストを追加し、文書と ADR を仕上げる`

**レビュー観点**: 境界のテストの各確かめが、壊したときに失敗すること / 共有のパッケージの宣言が移動の後の値と一致すること / テスト結果キャッシュの鍵に読んだソースが入ること / ADR の食い違いの文が残っていないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 6-1 が、複数のビルドの構成の go list とテスト結果キャッシュの鍵に依る、孤立した複雑なステップに当たり、上位モデル未満では一方の OS でだけビルドされるパッケージの扱いや、古いキャッシュの結果で通る誤りを見落とすおそれがあるため

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | PR |
|---|---|---|
| M1: 分類のツール | `testsplit` の 2 つのサブコマンドとテスト（CI からはまだ呼ばない） | PR-1 |
| M2: テストの分離 | `internal/devguard`・`internal/devscripts`、`DOC_GUARD_PKGS` の更新 | PR-2 |
| M3: 手元のターゲット | 製品側と開発側の手元用と CI 用の 4 つのターゲット | PR-3 |
| M4: CI の分割 | `Test (product)`・`Test (dev)`、`check-changes` の分類、`ciskip` の整合 | PR-4 |
| M5: 境界の守りと完了 | 境界のテスト、文書と ADR の仕上げ、完了の確かめ | PR-5 |

**順序の制約（設計書 §8）:** スクリプトのテストを `doc-guard` の外に出すのは、CI の分類と ciskip を変える PR-4 と同じ PR である（PR-2 から PR-4 の間は `DOC_GUARD_PKGS` に入れておく）。ジョブの名前と ciskip の親コミットのジョブの一覧は、PR-4 でともに変える。境界のテストは、移動（PR-2）と CI の変更（PR-4）の後の PR-5 に置く。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6 | `internal/testsplit`・`cmd/testsplit` とテスト、`CLAUDE.md` の例外 | high | hold |
| PR-2 | 2-1 / 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 | `devfake` の取り込みの除去、テストの移動、`DOC_GUARD_PKGS` | high | auto |
| PR-3 | 4-1 / 4-2 / 4-3 | 4 つの make のターゲットとフラグの固定のテスト | standard+high-review | auto |
| PR-4 | 5-1 / 5-2 / 5-3 / 5-4 / 5-5 / 5-6 | `ci.yml` の分類とジョブ、`ciskip` の整合 | high | auto |
| PR-5 | 6-1 / 7-1 / 7-2 | 境界のテスト、文書と ADR の仕上げ、完了の確かめ | standard+high-review | auto |

**分け方の理由:**

- PR-1 は、CI から呼ばない新しいツールだけを入れる。ほかの PR の前提で、単独でレビューできる。タスク 0137 の完了を人が確かめてから始めるので `hold` にする。
- PR-2 は、テストの移動とその確かめ（`coverage-compare`・`testmap`）を 1 つにまとめる。`devfake` の直しは、`DOC_GUARD_PKGS` の変更と同じ PR に置く。
- PR-3 は、`internal/devguard`（PR-2）にフラグの固定のテストを置くので、PR-2 の後にする。
- PR-4 は、最もリスクの高い CI の変更を、テストの移動の差分なしでレビューできるようにする。
- PR-5 の境界のテストは、PR-2 と PR-4 の後でないと通らない（設計書 §8 の 6）。

## 4. テスト戦略 (Test Strategy)

- **単体のテスト:** `internal/testsplit` の規則・一覧の読み書き・入力の検証と上限と時間（ステップ 1-5）、`internal/ciskip` の非コードの規則・一覧の入力・ジョブの一覧（ステップ 5-1）。偽の `git` と `go` を使い、本物の外部のサービスを呼ばない。
- **結合のテスト:** 一時的なリポジトリでの `testsplit classify`（ステップ 1-5）、偽の `go`・`git` でのワークフローの手順（ステップ 5-3）、偽の `go` での make のターゲットの失敗（ステップ 4-2）、実際のモジュールでの境界のテスト（ステップ 6-1、`doc-guard` で走る）。
- **移動の確かめ:** テストの関数の対応（`_checks/testmap/`）、移動の各コミットの `make coverage-compare`、`doc-guard` が走らせるテストの比較（`_checks/doc_guard_tests.sh`）、テスト結果キャッシュ（`_checks/test_cache.sh`）。
- **後方互換:** `make test` と pre-commit の `go-test` フックは変えない（AC-30、`_checks/unchanged.sh`）。拡張のジョブの条件は変えない（AC-10）。ジョブを分ける前から開いていた PR は、ciskip が 1 回だけスキップしない（設計書 3.5）。これは安全な方へ倒れるので、確かめない。
- **壊して失敗することの確かめ:** 新しいテストは、確かめるものを壊すと失敗することを確かめ、コミットのメッセージに書く。一時スクリプトの確かめは、§7 の一時スクリプト記録に書く。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| タスク 0137 の完了の前に PR-1 を始める | PR-1 を `hold` にし、ステップ 1-1 で 0137 の最後の PR のマージを確かめる |
| 0137 の後のテストが付録 A と違う | ステップ 3-1 で棚卸しを作り直し、行き先を要件定義書 §6 の振る舞いの定めで決める |
| `coverage-compare` が時間に依る揺れで FAIL を返す（例: `internal/cmdrunner` の `signalGroup`） | 作業ツリーがきれいな状態で走らせ直し、走らせたすべての結果を PR の説明に書く |
| 並行するタスクが `cmd/yt2column` のテストを変え、PR-2 が衝突する | PR-2 は `origin/main` を取り込んでから棚卸しを確かめ直し、衝突は `/mergemain` で取り込む |
| `make -n` がフラグの固定のテストで本物のビルドとテストを走らせる | `$(MAKE)` を含む行をレシピの別の行に置く（ステップ 4-1）。テストは `make -n` の出力だけを読む |
| `-race` の `go list` がホストと違う `GOOS` で失敗する | `-race` のフラグを使わず、`race` のタグで求める（設計書 3.2） |
| PR-4 の後、ジョブを分ける前から開いていた PR で ciskip が 1 回スキップしない | 安全な方へ倒れるので受け入れる（設計書 3.5） |
| 分類の誤りで、テストのジョブが走らない PR が生まれる | 判定できないときと失敗のときは両方を走らせ、R1 をワークフローのシェルでも確かめる（設計書 3.5）。境界のテストを `doc-guard` で走らせる |

**日程のリスク:** 実装は 0137 の完了を待つ。PR-2 は多数のテストを動かし、`coverage-compare` を 2 回以上走らせる（1 回で数分）ので、時間の余裕をとる。

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6）
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7）
- [ ] PR-3 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3）
- [ ] PR-4 マージ済み（対象ステップ: 5-1 / 5-2 / 5-3 / 5-4 / 5-5 / 5-6）
- [ ] PR-5 マージ済み（対象ステップ: 6-1 / 7-1 / 7-2）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

ラベルは `test`・`static`・`diff`・`manual` である（`requirements_process.md` §4）。テストの名前は、実装の際に同じ目的のまま変えてよい。変えたときは、この表を同じコミットで直す。

| AC | 確かめ | ラベル | 実装 |
|---|---|---|---|
| AC-01 | `internal/testsplit/rule_test.go::TestPackageDirsRule`・`::TestTriggersJobs`、`internal/testsplit/classify_test.go::TestClassifyTempRepo` | test | ステップ 1-2・1-3 |
| AC-02 | `TestClassifyTempRepo`（`.claude/` だけの変更）、`TestTriggersJobs` | test | ステップ 1-3 |
| AC-03 | `TestClassifyTempRepo`（パッケージの `testdata/` の `.md`）、`TestPackageDirsRule` | test | ステップ 1-3 |
| AC-04 | `TestClassifyTempRepo`（R6 だけの変更）、`internal/testsplit/classify_test.go::TestClassifyFallback`（空の差分でツリーが同じとき） | test | ステップ 1-4 |
| AC-05 | `TestClassifyTempRepo`（R1・R3・R7）、`internal/ciskip/workflow_pin_test.go::TestCIWorkflowCheckStepExecution`（R1 の固定の一覧） | test | ステップ 1-3・5-2 |
| AC-06 | `TestClassifyTempRepo`（`extension/` だけ、`extension/scripts/` の 2 つ） | test | ステップ 1-3 |
| AC-07 | `TestClassifyFallback`、`TestClassifyLog`、`TestCIWorkflowCheckStepExecution`（`go run` の失敗、結果のファイルの形の誤り） | test | ステップ 1-4・5-2 |
| AC-08 | `TestPackageDirsRule`（制御文字、名前の変更の両方の名前）、`TestClassifyTempRepo`（名前の変更） | test | ステップ 1-3・1-4 |
| AC-09 | `TestClassifyTempRepo`（共有のパッケージ） | test | ステップ 1-2 |
| AC-10 | `_checks/unchanged.sh` の `ext_job` | diff | ステップ 5-2 |
| AC-11 | `internal/ciskip/workflow_pin_test.go::TestCIWorkflowGoTestJobs`、`internal/devguard/product_dev_targets_test.go::TestProductDevMakeTargets` | test | ステップ 4-1・5-2 |
| AC-12 | `TestCIWorkflowGoTestJobs`、`TestProductDevMakeTargets` | test | ステップ 4-1・5-2 |
| AC-13 | `internal/testsplit/boundary_test.go`（分割の確かめ）、`TestClassifyTempRepo`（`js/wasm` だけのパッケージ） | test | ステップ 1-2・6-1 |
| AC-14 | `TestCIWorkflowGoTestJobs`（lint の `if:`）、`_checks/unchanged.sh` の `lint_job` | test・diff | ステップ 5-2 |
| AC-15 | `TestClassifyTempRepo`（`extension/src/` だけ）、拡張のジョブの条件は AC-10 | test | ステップ 1-3 |
| AC-16 | `boundary_test.go`（境界と例）、`TestClassifyTempRepo` | test | ステップ 3-3・3-4・6-1 |
| AC-17 | `boundary_test.go`（境界と例）、`TestClassifyTempRepo` | test | ステップ 2-1・6-1 |
| AC-18 | `TestCIWorkflowGoTestJobs`（`doc-guard` と `secret-scan` の条件）、`_checks/unchanged.sh` の `always_jobs` | test・diff | ステップ 5-2 |
| AC-19 | `internal/ciskip/git_test.go` の非コードの表のテスト | test | ステップ 5-1 |
| AC-20 | `internal/ciskip/ciskip_test.go`・`cmd/ciskip/main_test.go`（3 つの引数と各拒否）、`internal/testsplit/pkgdirs_test.go::TestParsePackageDirsRejects`・`::TestPackageDirsRoundTrip` | test | ステップ 1-3・5-1 |
| AC-21 | `internal/ciskip/github_test.go`（ジョブの一覧） | test | ステップ 5-1 |
| AC-22 | `_checks/ciskipdecl/` の `scope` | diff | ステップ 5-1 |
| AC-23 | `_checks/testmap/` の `names`（行き先の一覧）、出力の行き先の PR のレビューでの読み取り | diff・manual | ステップ 3-3・3-4 |
| AC-24 | `boundary_test.go`（開発側のジョブのパッケージの依存） | test | ステップ 3-3・3-4・6-1 |
| AC-25 | `_checks/doc_guard_tests.sh` の `no_scripts`（前半）、付録 A.2 の棚卸しの PR のレビューでの読み取り（後半、H-01） | test・manual | ステップ 3-5・5-4・7-2 |
| AC-26 | `_checks/doc_guard_tests.sh` の `kept` | test | ステップ 3-5 |
| AC-27 | `_checks/testmap/` の `names`、出力の中身の差分の PR のレビューでの読み取り | diff・manual | ステップ 3-3・3-4 |
| AC-28 | 移動の各コミットの `make coverage-compare BASE=<親>`、出力をコミットのメッセージと PR の説明に残す | test | ステップ 3-3・3-4 |
| AC-29 | `_checks/test_cache.sh` の `cached` | test | ステップ 3-3・3-4 |
| AC-30 | `_checks/unchanged.sh` の `make_test` | diff | ステップ 4-1 |
| AC-31 | `TestProductDevMakeTargets`、`internal/devguard/product_dev_targets_test.go::TestProductDevMakeTargetsStopOnFailure` | test | ステップ 4-1 |
| AC-32 | `TestProductDevMakeTargets`、`TestCIWorkflowGoTestJobs` | test | ステップ 4-1・5-2 |
| AC-33 | `TestProductDevMakeTargets`（4 つの項目があること）、項目の記述の PR のレビューでの読み取り | static・manual | ステップ 4-3 |
| AC-34 | `_checks/doc_guard_tests.sh` の `kept` | test | ステップ 3-5・6-1 |
| AC-35 | `internal/pipeline/pipeline_test.go::TestPackageReferenceListsPackages`（新しいパッケージの行）、名指す箇所の PR のレビューでの読み取り | static・manual | ステップ 1-6・3-6・7-1 |
| AC-36 | `CLAUDE.md` の CI の説明の PR のレビューでの読み取り | manual | ステップ 5-5 |
| AC-37 | `TestADRRecords`（ADR の状態と索引。PR-2 で `cmd/yt2column/adr_test.go` から `internal/devguard` へ移る）、決定の記述の PR のレビューでの読み取り | static・manual | 要件の PR で済み |
| AC-38 | ADR-0054・ADR-0038・ADR-0016 の決定と経緯の PR のレビューでの読み取り | manual | 要件・設計の PR で済み |
| AC-39 | 4 つの ADR の決定の下の記述の、PR-5 のレビューでの読み取り | manual | ステップ 3-6・4-3・5-5・7-1 |
| AC-40 | `make test`・`make lint`・`make deadcode`・`make ext-check`（結果を下の「実地確認の記録」に書く） | static | ステップ 7-2 |

**`manual` だけの AC:** AC-36・AC-38・AC-39 は、文書の自然言語の記述だけを定めるので、PR のレビューでの読み取りで確かめる（`requirements_process.md` §4）。

### 一時スクリプト記録（`docs/tasks/0140_dev_tool_test_split/_checks/`）

各スクリプトは `requirements_process.md` §4 の「Temporary scripts (`_checks/`)」に従う。各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。テストは置かない。壊した記録と実行の記録は `/runplan` が書く。

**1. `_checks/testmap/main.go`**

- **スクリプト:** 移動の前（PR の merge-base）と後（PR の head）のトップレベルのテストの関数（`Test` で始まる関数と `TestMain`、ビルドタグ `test`・`race`・`!race`・`integration` のファイルを含む）を、パッケージと名前の組で比べる。移したテストの関数の中身の差分を、読むために出力する。確かめる AC: AC-23・AC-27。
- **言語:** Go。ビルドタグの組ごとにトップレベルの関数とその中身を取り出すには `go/parser` と `go/build/constraint` が要り、シェルでは確実に取り出せないためである。`go run ./docs/tasks/0140_dev_tool_test_split/_checks/testmap` で走らせる。
- **確かめ:** `names`（変更の前の各組に、変更の後の同じ名前の関数がちょうど 1 つ対応し、パッケージが変わるのは `cmd/yt2column` から `internal/devguard` か `internal/devscripts` への移動だけで、行き先がステップ 3-1 の表と一致する）
- **計画された実行:** PR-2 の作成の前と、PR-4 の作成の前に、`/runplan` が走らせる。
- **壊した記録:** （`/runplan` が記入）
- **実行の記録:** （`/runplan` が記入）

**2. `_checks/doc_guard_tests.sh`**

- **スクリプト:** merge-base と head のそれぞれで、`DOC_GUARD_PKGS` のパッケージのテストの関数を列挙して比べる。確かめる AC: AC-25 の前半・AC-26・AC-34。
- **確かめ:** `kept`（変更の前に `doc-guard` が走らせていたテストのうち、スクリプトのテストを除くすべてが、変更の後の `DOC_GUARD_PKGS` のどれかのパッケージにある）、`no_scripts`（変更の後の `DOC_GUARD_PKGS` が `./internal/devscripts` を含まず、スクリプトのテストのどれも含まない）
- **計画された実行:** PR-2 の作成の前に `kept` だけを（PR-2 から PR-4 の間は `internal/devscripts` が `doc-guard` に入るため）、PR-4 と PR-5 の作成の前に両方を、`/runplan` が走らせる。
- **壊した記録:** （`/runplan` が記入）
- **実行の記録:** （`/runplan` が記入）

**3. `_checks/unchanged.sh`**

- **スクリプト:** merge-base と head の間で、変わってはならない部分が変わっていないことを確かめる。確かめる AC: AC-10・AC-14・AC-18・AC-30。
- **確かめ:** `ext_job`（`ci.yml` の拡張のジョブの `if:` と、`has-extension-changes.sh`・`wasm-dep-dirs.sh` に差分がない）、`lint_job`（`ci.yml` の lint のジョブの差分が `if:` の行だけである）、`always_jobs`（`doc-guard` と `secret-scan` のジョブに差分がない）、`make_test`（`Makefile` の `test` のレシピに差分がない）
- **計画された実行:** PR-2・PR-3・PR-4・PR-5 の作成の前に、`/runplan` が走らせる。
- **壊した記録:** （`/runplan` が記入）
- **実行の記録:** （`/runplan` が記入）

**4. `_checks/ciskipdecl/main.go`**

- **スクリプト:** merge-base と head の間で、`internal/ciskip` のテストでないファイルの差分が触れるトップレベルの宣言を列挙し、許す宣言の一覧と比べる。許す宣言の一覧は、設計書 3.6 の 3 つの変更（非コードの規則、パッケージのディレクトリの一覧の入力と検証、親コミットのジョブの一覧）に当たる宣言として、実装の時に決めてスクリプトに書く。確かめる AC: AC-22。
- **言語:** Go。差分の行をトップレベルの宣言に対応させるには `go/parser` が要り、シェルでは確実に対応させられないためである。
- **確かめ:** `scope`（差分が触れる宣言が、すべて許す宣言の一覧にある）
- **計画された実行:** PR-4 の作成の前に、`/runplan` が走らせる。
- **壊した記録:** （`/runplan` が記入）
- **実行の記録:** （`/runplan` が記入）

**5. `_checks/test_cache.sh`**

- **スクリプト:** `go test -tags test -race -v ./...` を走らせた後、製品側だけのパッケージの Go のファイルを 1 つ変え（指示の文書がリンクしないファイルを選ぶ）、同じコマンドをもう一度走らせて、移したテストのパッケージがテスト結果キャッシュを使うことを確かめる。変えたファイルは、どの終わり方でも元に戻す。確かめる AC: AC-29。
- **確かめ:** `cached`（2 回目の実行で、`internal/devguard` と `internal/devscripts` の結果の行が `(cached)` である）
- **計画された実行:** PR-2 と PR-5 の作成の前に、`/runplan` が走らせる。
- **壊した記録:** （`/runplan` が記入）
- **実行の記録:** （`/runplan` が記入）

### 実地確認の記録

`/runplan` が、ステップ 1-1・3-1・6-1・7-2 の結果を書く（コマンドの出力はコードブロックに入れる）。

- **ステップ 1-1（着手の前の確かめ）:** （`/runplan` が記入）
- **ステップ 3-1（棚卸し）:** （`/runplan` が記入）
- **ステップ 6-1（共有のパッケージの値）:** （`/runplan` が記入）
- **ステップ 7-2（付録 A.2、CI のログ、AC-40）:** （`/runplan` が記入）

## 8. 成功基準 (Success Criteria)

- **機能:** AC-01〜AC-40 が §7 の確かめで通る。
- **品質:** 新しいコードの分岐と拒否の経路に単体のテストがあり、各テストは壊すと失敗することを確かめてある。移動の各コミットの `make coverage-compare` が PASS である。
- **セキュリティ:** 信頼できない入力（変更したファイルのパス、`go list` と `git ls-tree` の出力、ciskip が読む一覧）の上限と拒否が、すべて両方を走らせる結果かスキップしない結果になる（設計書 5.2）。ワークフローの権限は変わらない。
- **文書:** `CLAUDE.md`・`dev_tools.md`・`package_reference.md`・付録 A.3 の文書が、変更の後のパッケージとジョブを述べる。4 つの ADR の食い違いの文が残っていない。

## 9. 次のステップ (Next Steps)

- PR-5 のマージの後、`/runpr` がタスクの issue（#1181）を閉じる。
- タスク 0141（#1208）は、本タスクの完了を待って始める。
- 本タスクの後も、`.claude/` だけを変えた PR と製品のパッケージだけを変えた PR の `check-changes` のログで、走るジョブが規則のとおりであることを見る。違えば issue にする。
