# 実装計画書：別のエージェントによる追加の PR レビューを、ファイルの受け渡しで行う /relayreview コマンド

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-04 |
| Review date | - |
| Reviewer | - |
| Comments | - |

---

## 1. 実装概要

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次の 3 つを実装する。

1.  プロンプトのフェーズの材料を読む `decide relay-inputs` と、その出力の形を定める `internal/relayinputs`、`_context.md` の「Model families」の表（設計書 3.2〜3.4）。
2.  受け渡しの検査とすべての書き込みを行う `fixprguard` の `relay-*` サブコマンド（設計書 3.1・3.5〜3.8）。
3.  手順の正本 `.claude/commands/relayreview.md` と、その入口・承認・文書（設計書 3.9〜3.12）。

本書の用語（受け渡しのレビュー、プロンプトのフェーズ、結果のフェーズ、プロンプトのファイル、結果のファイル、先頭の宣言、head のずれ、必要・任意・棄却・未検証、系列）は要件書 6 章のとおりである。受け渡しの識別子とプロンプトの識別子は設計書 1.3・3.1 のとおりである。

### 1.2 実装方針

-   **PR の分け方:** 設計書 8 章の 3 つの PR のうち、`fixprguard` の PR（設計書の 2 つ目）を、本書では PR-2 と PR-3 に分ける（1.4 の決定 1）。設計書 8 章の項目と本書の PR は、次のとおり対応する。

    | 本書 | 設計書 8 章 | 中身 |
    |---|---|---|
    | PR-1 | 1 | `internal/relayinputs`、`decide relay-inputs`、「Model families」の表、`decide` の文書 |
    | PR-2 | 2 の検査の側 | 識別子、受け渡しのファイルの読み書き、プロンプトのファイルの書き出し、結果のファイルの検査、`relay-check`・`relay-take` の確かめの順。`internal/fixprguard` の中だけで、`cmd/fixprguard` には配線しない |
    | PR-3 | 2 の書き込みの側 | 既存の処理に足すもの、`relay-changes`・`relay-finish`・`relay-record`・`relay-push`・`relay-section`、`cmd/fixprguard` の配線、プロトコル番号、ガイド |
    | PR-4 | 3 | 手順の正本と入口、`CLAUDE.md`、`review_system.md`、用語集、規約、ADR-0060 の食い違いの段落の削除、結合の確かめ |

-   **ツールと手順の順序:** `decide` は main ビルド型ツールなので、PR-1 を手順（PR-4）より先に `main` に入れる（`docs/dev/conventions/dev_tools.md` の Rule 4）。`fixprguard` はインストール型ツールなので、PR-3 の後、利用者が `main` から入れ直してから PR-4 を始める。
-   **プロトコル番号:** `fixprguard` の番号を上げるのは PR-3 の 1 回だけである。PR-2 は `cmd/fixprguard` を変えず、道具の引数・出力・終了コードの契約を変えない。番号は、PR-3 の実装の時点の `origin/main` の値 + 1 にする（`CLAUDE.md` の「Protocol numbers」）。
-   **設計の詳細は設計書を参照する:** 型と関数の形は設計書 3.14、検査の規則は 3.6.1〜3.6.5、節の規則は 3.8、止まる種類は 4 章のとおりとし、本書では繰り返さない。名前は設計書の例を使うが、実装で変えてよい（設計書 3.14）。名前を変えたときは、本書の該当箇所も同じ commit で直す。
-   **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは、節の見出しの文字列 `## 受け渡しのレビュー`（設計書 3.12。`CLAUDE.md` の「Go Idioms」に例外を足す）と、それを確かめるテストのものだけである。
-   **テストの名前:** 7.1 の表の検証の列は、テストを置くファイルで書いてある。`/runplan` は、各 PR を作る前に、その PR の行を `path::TestName` の形に直す。
-   **テストの書き方:** テストは、守る処理を壊して失敗することを確かめ、そのことを commit メッセージに書く（`CLAUDE.md` の「Every test must be able to fail for its stated reason」）。結果のファイルの規則ごとのテストは、その規則だけが当たる入力を使い、ほかの規則が当たらないことも確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」、設計書 7 章）。

### 1.3 既存コード調査結果（基準コミット `7fd6efa3`）

`origin/main`（`7fd6efa3`）で確かめた。設計書の行番号は `57976e1a` の時点のものである。下に挙げた箇所は、`7fd6efa3` でも設計書の行番号のとおりにあった。違ったのは `Push` の 1 か所だけである。

-   **`decide` で使い回すもの:**
    -   サブコマンドの振り分けは `internal/decide/decide.go:65-77` の `switch` で、今は `high-review`・`adr-candidates`・`review-records`・`fixpr-route` の 4 つである。
    -   記録の行の読み取り: `parseImplRecordLine`（`internal/decide/high_review.go:551`）。記録の行の接頭辞は `internal/decide/review_records.go:324-338` に並ぶ（`Local CLI reviewed: `、`Cross-check review: run `、`Fable review: run ` など）。上位モデルのレビューの記録の行は `high_review.go:502-504`（`High review: done `・`Opus review: done `）である。`Relay review: ` は、このどれとも前方一致しない。
    -   中身のないコミットの規則: `review_records.go:175-178`（`cross-check` モードの規則 1）。
    -   モデルの ID の照合: `modelPattern`（`internal/decide/harness_mapping.go:65`）と `patternsOverlap`（`review_records.go:1275`）。表の読み取りは `parseHarnessMapping`（`harness_mapping.go:111`）。
    -   値の引用: `escapeValue`（`internal/decide/fixpr_route.go:225`）。
    -   テストの補助: `newRepoFixture`（`internal/decide/test_helpers.go:43`）が一時リポジトリを作る。
-   **起動スクリプト:** `EXTRACT_PATHS`（`.claude/commands/_lib/decide-launcher.sh:49-58`）は 8 つのパスを持ち、`internal/devscripts/decide_launcher_test.go`（`:295` の照合）が `./cmd/decide` の依存と比べる。`internal/relayinputs` を `decide` が読み込むと、足すまでこのテストが落ちる。
-   **`fixprguard` で使い回すもの:**
    -   基準値と比べ: `Worktree.Begin`（`internal/fixprguard/worktree.go:102`）、`Worktree.CheckState`（`gitstate.go:583`）、`compareState`（`gitstate.go:951`）。HEAD の規則は `headRuleKind`（`gitstate.go:835-846`。`headIsCommit`・`headFollowsPhase4`）である。
    -   監視の対象のファイルの記録: `WriteBeginRecord`（`ignored.go:667`）は名前の決まった記録 `fixprguard-ignored-begin`（`ignored.go:646`）を書き、`CheckState` は `fixprguard-ignored-stop`（`ignored.go:647`、`gitstate.go:629`）を書く。どちらも名前を引数でとらないので、プロンプトの識別子ごとの名前にするには、名前を引数で渡す形に変える（設計書 3.1）。
    -   変更の数え上げ: `Worktree.Inspect`（`worktree.go:158`）と `JudgedSetID`（`changes.go:84`）。
    -   実行関連ファイル: `isExecutionRelated`（`scope.go:142`）。
    -   コミット: `Worktree.Finish`（`worktree.go:247`）、`FinishRequest`（`worktree.go:216`。`PR` と `BodyFile` の 2 つの欄）、`checkCommit`（`worktree.go:472`）。
    -   push: `Worktree.Push`（`worktree.go:631`。設計書の `:655` からずれている）。
    -   本文の検査と読み書き: `readTextFile`（`write.go:28`）、`checkCommitBody`（`write.go:125`）、`AppendPR`（`write.go:396`）、`appendParagraph`（`write.go:430`）、上限 `maxTextFileBytes`（`write.go:18`、64 KiB）。
    -   区切りのブロック: `Fence`（`fence.go:33`）。
    -   PR の番号: `ParsePRNumber`（`types.go:134`）。
    -   監視の一覧（`ignored.go:52-62`）は、`relayreview-` で始まる名前に当たらない（設計書 3.1）。
    -   置き換えの ref: `fixprguard` の git は `--no-replace-objects` を付ける（`internal/cmdrunner/git.go:22`）。
-   **プロトコル番号:** `const Protocol = 9`（`internal/fixprguard/types.go:21`）。`--protocol 9` を書く今の仕様の文書は、`.claude/commands/fixpr.md`、`.claude/commands/runpr.md`、`docs/dev/guides/fixprguard_guide.md` である（`rg -l -- "--protocol 9" .claude docs` を `7fd6efa3` で走らせた。ほかに当たったのは過去のタスク文書 3 つで、`TestDocumentedProtocolMatches` の対象ではない）。
-   **文書のガード:**
    -   `TestDocumentedProtocolMatches`（`cmd/fixprguard/docs_test.go:506`）は、コマンドの文書とガイドの `--protocol` を `fixprguard.Protocol` と比べる。
    -   `TestGuideCoversStopKindsAndScope`（`:57`）と `TestDocumentedInvocationsParse`（`:339`）は、ガイドとコードの止まる種類と呼び出しを比べる。
    -   `TestFixprguardCallSites`（`internal/devguard/fixpr_docs_test.go:246`）は、`fixpr.md` と `runpr.md` の節ごとの `fixprguard` の呼び出しを確かめる。
    -   `TestSkillsMatchCommands`（`internal/devguard/skills_docs_test.go:201`）は、`.claude/commands/` の `_` で始まらないコマンド（`chief` を除く）ごとに、`.agents/skills/<command>/SKILL.md` がちょうど 1 つあることを求める。そのため、`relayreview.md` と `SKILL.md` は同じ commit で足す。
    -   `TestPackageReferenceListsPackages`（`internal/pipeline/pipeline_test.go:629` のコメント）は、`package_reference.md` に行のないパッケージで失敗する。そのため、`internal/relayinputs` の行は、パッケージを足す commit で足す。
-   **ほかのタスクとの関係:**
    -   **タスク 0151:** `origin/main` には要件と設計だけがあり、計画書はない（`docs/tasks/0151_local_cli_review_per_pr/`）。マージの前のクロスチェックはまだ入っていない。要件書 5 章と設計書 8 章により、本タスクの実装はその後に始める（ステップ 1-1）。0151 は `review_system.md`、ADR-0013・ADR-0050、`/fixpr` の手順を変えるので、PR-4 はその後の文を読んで書く。
    -   **タスク 0152:** 計画書が承認済みで、`fixprguard` の関数を `internal/gitstate` に移し、基準値の版を `v4` にする。0152 が先に入ると、上の `fixprguard` の `file:line` の多く（`openRegular`、監視の一覧、`WriteBeginRecord` など）が移る。設計書 8 章のとおり、どちらが先でもよく、後から入る側が合わせる。
-   **`build/` の下の安全な書き込み:** 設計書 3.1 は、`build/` をリンクをたどらずに開き、その中に一時のファイルを作ってから、既存の名前を置き換えない形で付け替えることを求める。標準ライブラリだけで書く（`CLAUDE.md` の「Dependencies」）。候補は `os.Root`（`OpenRoot`・`OpenFile`・`Link`）と、`syscall` の `O_NOFOLLOW`・`O_DIRECTORY` での開き方である。`go doc os.Root` を `go1.27.1` で走らせ、`Root.Link` があることを確かめた。`go.mod` の版は `go 1.26.5` である。`OpenRoot` は名前の最後の要素のリンクをたどるので、`build/` 自身がリンクでないことの確かめは別に要る。どの組み合わせにするかは実装で決め、`go.mod` の版で使えることを確かめる（ステップ 2-2）。
-   **作り方の経路（`CLAUDE.md` の「Enforce invariants with the type」）:** 新しい型（`relayinputs.Series`、`RelayPromptID`、`RelayToken`）は、設計書 3.14 のとおり、公開しない欄と、必須の構築の関数だけで作る。`relayinputs` は葉のパッケージなので、`Series` はほかのパッケージから欄を書き換えられない。`internal/fixprguard` の中の型は、同じパッケージの中で合成リテラルで作れる。この計画は、構築の関数のほかに作る経路がないことを、ステップ 2-1 のテストで確かめる（`internal/fixprguard/construction_test.go` の既存の確かめと同じ形）。

### 1.4 計画の際に決めたこと（2026-12-04）

1.  **`fixprguard` の PR の分け方（人に尋ねて決めた）:** 1.2 の表のとおり、検査の側（PR-2）と書き込みの側（PR-3）に分ける。
    -   **理由:** 設計書の 2 つ目の PR は、信頼しない入力の検査（結果のファイルの解析、識別子、リンクをたどらない書き込み）と書き込みの道（コミット、push、PR 本文）の両方を含み、どちらも信頼の境界に当たる。分けると、各 PR のレビューを 1 つの関心に絞れる。PR-2 は `cmd/fixprguard` に配線しないので、プロトコル番号を上げるのは PR-3 の 1 回で済む。PR-2 のコードはテストからだけ届くが、`make deadcode` はテストを含めて見る（`Makefile:496` の `-test -tags test,integration`）。
    -   **設計書との関係:** 設計書 8 章は 3 つの PR を挙げ、「PR の境界とモデルの要件は、計画書で決める」とする。フェーズの順（材料の読み取り → `fixprguard` → 手順と文書）は変えない。
    -   **ADR:** なし。PR の分け方はこのタスクの中で閉じる。
2.  **結合の確かめの対象（人に尋ねて決めた）:** 設計書 7 章の結合の確かめは、PR-4 そのものに対して行う。`/runplan` が PR-4 を開いた後、`/runpr` の前に、人が作成者と違う系統のレビュアーで 2 つのフェーズを走らせる。結果のフェーズは、PR-4 の本文に節を書き、直すものがあれば PR-4 に push する（3.1、7.3）。
    -   **理由:** 記録が PR の本文に自然に残り、別の PR の本文とブランチを変えずに済む。手順を書いた PR に、その手順で直したものが入る。
    -   **ADR:** なし。
3.  **PR-1 と PR-4 の自動送信を `hold` にする:** PR-1 は、タスク 0151 のマージの前のクロスチェックが `main` に入るのを人が確かめてから始める（要件書 5 章）。PR-4 は、PR-3 の後に利用者が `fixprguard` を `main` から入れ直してから始める。どちらも `/runplan` の外の作業を前に置く。
    -   **ADR:** なし。
4.  **`CLAUDE.md` の「Declare, don't infer」の例外を書く PR:** `decide` の例外（パスから PR の種類と周りのファイルを決め、モデルの ID を表で引くこと）は、そのコードを足す PR-1 で書く。`fixprguard` の例外は、結果のファイルの部分を PR-2 で、PR 本文の節の部分を PR-3 で書く。`internal/fixprguard` の節の見出しの文字列の「Go Idioms」の例外は、その文字列を足す PR-3 で書く（どの例外の項目として書くかは、設計書 3.12 のとおり、その PR で決める）。
    -   **理由:** 内容で振る舞いを選ぶコードが入る PR に、その例外を置くためである。
    -   **ADR:** なし。`CLAUDE.md` の規則の本文の範囲の書き足しで、判断の仕組みは変えない。
5.  **テストの補助の置き場所:** `internal/relayinputs`・`internal/decide`・`internal/fixprguard` の新しいテストの補助は、それぞれのパッケージの既存の補助（`internal/decide/test_helpers.go`、`internal/fixprguard/test_helpers*.go`、`cmd/fixprguard/test_helpers.go`）に足すか、同じ形の `test_helpers_<category>.go`（`//go:build test`）に置く。`testutil/` は作らない。
    -   **理由:** 補助はどれも、そのパッケージの公開しない名前を使う（`test_organization.md` の Classification B）。
    -   **ADR:** なし。
6.  **一時的なスクリプトと `diff` の検証:** 使わない。要件書には、変更の前と後の関係を述べる AC がない。文書の AC（AC-34・AC-35・AC-37・AC-40 など）は、文の中身を定めるので、PR のレビューで読む（`manual`）。
    -   **ADR:** なし。

### 1.5 実装の際に決めたこと

（`/runplan` が、実装の際に人と決めたことをここに記録する。）

---

## 2. 実装ステップ

各ステップの設計の詳細は、括弧の中の設計書の節を参照する。テストを書くときは 1.2 の「テストの書き方」に従う。テストやその表の行を消すときは、削除だけの commit にして `make coverage-compare` の結果を記録する（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。

### フェーズ 1: 材料の読み取り

プロンプトのフェーズの材料を読む `decide relay-inputs` を足す（設計書 3.2〜3.4、8 章 1）。

- [ ] **ステップ 1-1: 始める前の確かめ**
  - `git fetch origin main` の後、`origin/main` で次のことを確かめ、1.5 に記録する。
    -   タスク 0151 の計画書があり、その最後の PR の `PR がマージされた` に印があること（マージの前のクロスチェックが入っていること）。入っていなければ、実装を始めずに止まり、人に報告する。
    -   タスク 0152 が `main` に入ったか。入っていれば、1.3 の `fixprguard` の `file:line` を読み直し、移った先を 1.5 に書く。
    -   1.3 の `decide` と起動スクリプトの `file:line` が、`origin/main` でも同じ箇所を指すこと。違えば、読み直した箇所を 1.5 に書く。
- [ ] **ステップ 1-2: `internal/relayinputs` を足す**（設計書 2.1・3.2・3.14）
  - 対象: `internal/relayinputs/*.go`・`*_test.go`（新規）、`docs/dev/conventions/package_reference.md`
  - `Family`（5 つの値だけ）・`Series`（1〜32 文字の英数字と `-`）・`PRKind`、`relay-inputs` の出力の行（1 行目の `OK v1` と設計書 3.2 の表の行）と答えのファイルの行の書き出しと読み取りを書く。モデルの値は、答えのファイルでは行の最後に置き、行の終わりまでを値とする（設計書 3.5）。
  - テスト: 系統と系列の形、出力の行と答えの行の往復、知らない版・知らない行・形の誤り・過不足の拒否（設計書 7 章）。
  - 同じ commit で `package_reference.md` に `internal/relayinputs` の行を足す。
- [ ] **ステップ 1-3: 「Model families」の表と、その読み取りを足す**（設計書 3.3）
  - 対象: `.claude/commands/_context.md`、`internal/decide/model_families.go`・`model_families_test.go`（新規）
  - `_context.md` の「Harness model mapping」の後に `### Model families` の節を足し、設計書 3.3 の初めの行を書く。
  - 表を読み、全体を検査する関数を書く。モデルの ID の照合と重なりの検査は `modelPattern` と `patternsOverlap` を使い回す。表にない ID は `unknown` を返す。
  - テスト: 正しい表、形の誤り、同じパターン、重なるパターンの組、表にない ID。`_context.md` の既存の読み手のテスト（`internal/planmarker`・`internal/chief`・`internal/decide`・`internal/devguard`・`cmd/fixprguard`）が、表を足した後も通ることを `make test` で確かめる。
- [ ] **ステップ 1-4: `decide relay-inputs` を足す**（設計書 3.2・3.4）
  - 対象: `internal/decide/relay_inputs.go`・`relay_inputs_test.go`（新規）、`internal/decide/decide.go`
  - 契約（入力、出力の行、失敗、安全側の結果がないこと）をソースの冒頭の注記に書く（`dev_tools.md` の Rule 4）。`decide.go` の振り分けに `relay-inputs` を足す。
  - 記録の行の形と範囲の確かめ、古い形の行は、既存の `review-records` と `high-review` の読み取りを使い回す。中身のないコミットは `cross-check` モードの規則 1 と同じ規則で決め、計画書のパスが 2 つ以上当たるときは中身のあるコミットとする（設計書 3.2）。
  - PR の種類は設計書 3.4 の表、周りのファイルは同じ節の規則（100 件の上限と `nearby-truncated`）で決める。パスとモデルの ID は `escapeValue` と同じ規則で引用して出す。
  - テスト（設計書 7 章）: 範囲、作成者の記録（複数の ID を持つ行を含む）と `author missing`、中身のないコミットの除き方（計画書のチェックボックスと、ほかの行の変更）、クロスチェックの `run` と `not run`、`scope-in` と `must-see`、古い形の行、PR の種類（表のすべての行）、周りのファイルと上限、表にない ID の `unknown`、表の形の誤りでの `FAIL`、引数の誤り。
- [ ] **ステップ 1-5: `decide` が受け渡しのレビューの記録の行を数えないことを固定する**（設計書 3.7・7 章）
  - 対象: `internal/decide/review_records_test.go`、`internal/decide/high_review_test.go`
  - 同じ枝に、`Relay review: run …`（設計書 3.7 の形）の行を持つ空のコミットを足しても、`review-records` の各モードと `high-review` の出力が変わらないことを確かめる。修正のコミットに当たる中身のあるコミットは、ローカルの CLI が見ていないコミットとして数えられることも確かめる（要件書 AC-30）。
- [ ] **ステップ 1-6: 起動スクリプトと `decide` の文書を合わせる**（設計書 2.2・3.12）
  - 対象: `.claude/commands/_lib/decide-launcher.sh`、`.claude/commands/_lib/decide-tool.md`、`docs/dev/conventions/dev_tools.md`、`docs/dev/conventions/package_reference.md`、`CLAUDE.md`
  - `EXTRACT_PATHS` に `internal/relayinputs` を足す。`internal/devscripts/decide_launcher_test.go` が通ることを確かめる。
  - `decide-tool.md` のサブコマンドの一覧に `relay-inputs` を足し、終了コードの表の「Reading」に、`relay-inputs` では終了コード `2` でも止まることを書く（設計書 3.2）。`dev_tools.md` の Rule 4 の契約の置き場所の一覧と、`package_reference.md` の `internal/decide` の行に `relay-inputs` を足す。
  - `CLAUDE.md` の「Declare, don't infer」の判定のツールの例外に、`relay-inputs` が読むもの（変えたファイルのパスから PR の種類と周りのファイルを決めること、モデルの ID を「Model families」の表で引くこと）と、その境界（表にない ID は `unknown` にし、推し量らない）を足す（1.4 の決定 4）。

### PR-1 作成ポイント: decide relay-inputs and the model families table

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6

**推奨タイトル**: `feat(0154): 受け渡しのレビューの材料を読む decide relay-inputs を足す`

**レビュー観点**: 作成者の記録がないコミットと must-see の求め方が要件書 AC-10・AC-12 に合うこと / Model families の表の検査が重なりと形の誤りを拒むこと / Relay review の行を decide が数えないことのテスト / 起動スクリプトの EXTRACT_PATHS と decide の文書

**実装モデル要件**: standard+high-review

**判定理由**: 記録の行から作成者の記録がないコミットと必ず見る範囲を求めるステップ（1-4）が、中身のないコミットの規則と複数の記録の範囲を組み合わせる込み入った処理で、上位のモデルより軽いモデルでは、範囲の端や古い形の行を取り違え、プロンプトの材料を黙って誤るおそれがある

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: `fixprguard` の `relay-*`

受け渡しの検査とすべての書き込みを `fixprguard` に足す（設計書 3.1・3.5〜3.8、8 章 2）。PR-2 は検査の側を `internal/fixprguard` の中だけに足し、PR-3 は書き込みの側と `cmd/fixprguard` の配線を足す（1.4 の決定 1）。

- [ ] **ステップ 2-1: 識別子と、基準値の外の git の状態**（設計書 3.1・3.6.1・3.14）
  - 対象: `internal/fixprguard/relay_token.go`・`relay_token_test.go`（新規）、`internal/fixprguard/errors.go`
  - プロンプトの識別子（暗号論的な乱数から作る）と受け渡しの識別子（版、プロンプトの識別子、プロンプトのファイルの SHA-256、`fixprguard` の基準値、基準値の外の git の状態の SHA-256）の組み立てと読み取りを書く。文字と長さの上限は設計書 3.1 のとおりである。
  - 基準値の外の git の状態（置き換えの ref、進行中の操作のファイル、`info/grafts`・`info/sparse-checkout`）の要約値を書く（設計書 3.6.1）。
  - 4 章の番兵の誤りのうち、この PR で使うものを `errors.go` に足す。
  - テスト: 往復、形の誤り（文字、長さ、欠けた部分）、版の違いと基準値の版の違いの `token-stale`、基準値の外の各部分の変化で要約値が変わること、構築の関数のほかに作る経路がないこと（1.3 の「作り方の経路」）。
- [ ] **ステップ 2-2: 受け渡しのファイルの読み書き**（設計書 3.1）
  - 対象: `internal/fixprguard/relay_files.go`・`relay_files_test.go`（新規）
  - `build/` の下の書き込み（リンクをたどらない開き方、一時のファイル、既存の名前を置き換えない付け替え、`build/` がないときの作成）と、リンクをたどらない読み取りを書く。`--findings-out` のファイルは、同じ名前があれば止まる形で新しく作る。標準ライブラリのどの機能で作るかを決め、`go.mod` の版で使えることと、macOS と Linux で同じ振る舞いになることを確かめて、1.5 に記録する（1.3 の「`build/` の下の安全な書き込み」）。
  - テスト: `build/` がリンク・ディレクトリでないもの、書く名前にリンクやファイルが先にあるとき、読むファイルがリンク・通常のファイルでないとき、`--findings-out` のファイルが先にあるとき。
- [ ] **ステップ 2-3: プロンプトのファイルの書き出し**（設計書 3.1・3.5）
  - 対象: `internal/fixprguard/relay_prompt.go`・`relay_prompt_test.go`（新規）、`internal/fixprguard/ignored.go`・`gitstate.go`
  - `relay-prompt` の中身を、`cmd` から呼べる関数として書く。入力（`relay-inputs` の出力の版、`range` の求め直し、答えの過不足、モデルの値の文字）の確かめ、観点を変えたかの決定、値の区画、禁止事項と約束の区画、結果のファイルの形の区画、材料の検査、要約値と識別子を出すまでである。結果のファイルの形の区画は、ステップ 2-4 の検査と同じ定義（宣言の項目、欄の見出し、重大度の値、場所の種類、上限）から書く。
  - 前のプロンプトの窓（ほかのプロンプトの記録があれば一覧を返して止まり、`--accept-open` で許す）と、プロンプトごとの記録を書く。`WriteBeginRecord` と `CheckState` を、記録の名前を引数でとる形にし、既存の呼び出しは今の名前を渡す（既存のテストを期待を変えずに通す）。
  - テスト（設計書 7 章）: 区画の順と値の区画の形、観点を変えたか（`Other` の扱いを含む）、値の出どころの照合の各規則、材料の検査、前のプロンプトの窓、プロンプトごとの記録が前のプロンプトの記録を消さないこと。
- [ ] **ステップ 2-4: 結果のファイルの検査**（設計書 3.6.2）
  - 対象: `internal/fixprguard/relay_result.go`・`relay_result_test.go`（新規）
  - 宣言、宣言の値の照合、宣言の後、指摘の区切りと欄、知らない欄、指摘の中の宣言と「指摘なし」、コードブロック、場所の欄の形を、設計書 3.6.2 のとおりに書く。拒否は要件書 AC-18 の規則の名前で、形の合わない指摘は番号で返す。系統と系列の比べ（要件書 AC-13、設計書 3.3）を書く。指摘の本文を `Fence` と同じ区切りのブロックで指摘のファイルに書く。
  - テスト: 規則ごとに、その規則だけが当たる入力（1.2）。コードブロックの中の区切り・欄・宣言、閉じないコードブロック、30 件と 1 MiB の境界、場所の 4 つの種類と範囲の外のコミット・追跡されないパス、系統と系列の比べの表、ステップ 2-3 が書いた形の区画に従って作った結果のファイルが受け付けられること。
- [ ] **ステップ 2-5: `relay-check` と `relay-take` の確かめの順**（設計書 3.6.1・3.6）
  - 対象: `internal/fixprguard/relay_take.go`・`relay_take_test.go`（新規）、`internal/fixprguard/errors.go`、`CLAUDE.md`、`docs/dev/conventions/package_reference.md`
  - `relay-check`（要件書 AC-01 の条件、PR の引数の形）と `relay-take`（設計書 3.6.1 の 6 つの確かめの順、違った部分の振り分け、止まった時点の記録、出力）を、`cmd` から呼べる関数として書く。
  - テスト（偽の `gh` で）: 確かめの順（git の状態を GitHub とファイルより先に比べること、プロンプトのファイルの書き換えより git の状態の変化を先に報告すること）、`wrong-branch`・`head-drift`・`git-state-changed`（`parts`）・`dirty-work-tree`・`missing-file`・`not-regular`・`prompt-changed`・`pr-closed`・`base-not-main`・`cross-repository`・別のリポジトリの URL、標準出力に結果のファイルの本文が出ないこと。
  - `CLAUDE.md` の「Declare, don't infer」の `fixprguard` の例外に、結果のファイルの部分（宣言・区切り・欄・場所の形・コードブロック）を足す（1.4 の決定 4）。`package_reference.md` の `internal/fixprguard` の行を合わせる。

### PR-2 作成ポイント: fixprguard relay checks of the handoff files

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5

**推奨タイトル**: `feat(0154): fixprguard に受け渡しのファイルの検査と書き出しを足す`

**レビュー観点**: 結果のファイルの規則ごとのテストがその規則だけに当たる入力を使うこと / build/ の下でリンクをたどらず既存の名前を置き換えない書き込み / relay-take が git の状態をファイルと GitHub より先に比べる順 / 既存の begin・inspect の記録の名前と振る舞いが変わらないこと

**実装モデル要件**: high

**判定理由**: 信頼しない結果のファイルの解析とリンクをたどらない書き込みを足すステップ（2-2・2-4）がセキュリティの関門で（`mkplan.md` の panel-mode の trigger）、上位のモデルより軽いモデルでは、規則の抜けや読み替えで形の崩れた結果を受け付け、レビュアーが置いたリンクに書くおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

- [ ] **ステップ 2-6: 既存の処理に足すもの**（設計書 3.6.5）
  - 対象: `internal/fixprguard/gitstate.go`・`worktree.go`・`errors.go` と、それぞれのテスト
  - HEAD の規則に `relay-fixed` と `relay-recorded` を足す。`FinishRequest` にコミットメッセージの種類を宣言する欄を足し、ゼロ値を今の `finish` の規則にする。commit の後の確かめの違いを、受け渡しのレビューでは `git-state-changed` に振り分ける。
  - テスト: 2 つの HEAD の規則（親の数と親、push 先）、メッセージの種類のゼロ値で今の `finish` の振る舞いが変わらないこと（既存のテストを期待を変えずに通す）。
- [ ] **ステップ 2-7: `relay-changes` と `relay-finish`**（設計書 3.6.3）
  - 対象: `internal/fixprguard/relay_finish.go`・`relay_finish_test.go`（新規）
  - 確かめる変更の判定（直す指摘の場所の外、`README.md` があるときの `README.en.md`、実行関連ファイル、通常のファイルでないもの）、`--accept-execution`、判定のやり直し、`Finish` の順の使い回し、件名と本文の行の形と文字の規則（`@`、`<`、言及、close・fix・resolve の語形に issue の参照が続く形）を書く。
  - テスト: 確かめる変更の判定の各行、`--accept-execution` の有無と値の違い、本文の各規則（記録の行を本文に書けないことを含む）、`--fix` の番号の確かめ、build checks の失敗、結果のファイルの照合（`result-changed`）。
- [ ] **ステップ 2-8: `relay-record`**（設計書 3.7）
  - 対象: `internal/fixprguard/relay_record.go`・`relay_record_test.go`（新規）
  - 記録の行の組み立て（値はプロンプトのファイルの値の区画と結果のファイルの宣言から道具が得る）、区分ごとの数の和の照合、`--fixed` と修正のコミットの `F<n>: ` の行の照合、空の commit とその後の確かめを書く。
  - テスト: 記録の行の形（比べの結果の強さの順を含む）、数の和の違い、`--fixed` の集合の違い、作業ツリーか index に変更があるとき、commit の後にメッセージ・親・ツリーが変わったときの `git-state-changed`、プロンプトのファイルの照合（`prompt-changed`）。
- [ ] **ステップ 2-9: `relay-push` と `relay-section`**（設計書 3.6.4・3.8）
  - 対象: `internal/fixprguard/relay_section.go`・`relay_section_test.go`（新規）、`internal/fixprguard/relay_take.go`
  - push の直前の確かめと push、節の見出し `## 受け渡しのレビュー` と小見出しの規則、置き換えの表、訂正の段落の位置と重ねないこと、書く前の検査、`--check`、`--expect-head` の規則、書き込みを終えたときのプロンプトの 2 つの記録の削除を書く。
  - テスト（偽の `gh` で）: push の前の各確かめ（記録のコミットの親と木、結果のファイルの照合、GitHub と `git ls-remote` の head）、置き換えの表のすべての行、置き換える小見出しの外のバイトが変わらないこと、CRLF の行、コードブロックの中の見出し、訂正の段落の位置と重複、今の本文の言及（`current-body-mention`）、64 KiB（`body-too-large`）、`--expect-head` の組み合わせ、push の前に本文を書かないこと。
- [ ] **ステップ 2-10: `cmd/fixprguard` の配線、プロトコル番号、ガイド**（設計書 3.6・3.12・3.13）
  - 対象: `cmd/fixprguard/main.go`・`main_test.go`・`docs_test.go`、`internal/fixprguard/types.go`、`.claude/commands/fixpr.md`、`.claude/commands/runpr.md`、`docs/dev/guides/fixprguard_guide.md`、`CLAUDE.md`、`docs/dev/conventions/package_reference.md`
  - 7 つの `relay-*` の引数と出力（1 行の JSON、`stop` の JSON、終了コード）を配線する。
  - `const Protocol` を、実装の時点の `origin/main` の値 + 1 にし、`fixpr.md`・`runpr.md`・ガイドの `--protocol` を同じ値にする。
  - ガイドの 5 章に `relay-*`、7 章に保証すること・しないこと、8 章に止まる種類と対処、8.1 に記録の名前と `baseline` の取り方を足す（設計書 3.12）。受け渡しの識別子は、不透明な文字列であることと長さの上限だけを書く。
  - `CLAUDE.md` の「Declare, don't infer」の `fixprguard` の例外に PR 本文の節の部分を足し、「Go Idioms」に節の見出しの文字列の例外を足す（1.4 の決定 4）。
  - テスト: `cmd` の引数の形の誤り（終了コード `2`）、各サブコマンドの成功と代表の止まり方の JSON。`TestGuideCoversStopKindsAndScope`・`TestDocumentedInvocationsParse`・`TestDocumentedProtocolMatches` を、ガイドとコマンドの文書を合わせて通す。

### PR-3 作成ポイント: fixprguard relay writes and command wiring

**対象ステップ**: 2-6 / 2-7 / 2-8 / 2-9 / 2-10

**推奨タイトル**: `feat(0154): fixprguard に受け渡しのレビューのコミット・push・PR 本文の節を足す`

**レビュー観点**: 修正のコミットの本文が記録の行・言及・閉じるキーワードを書けないこと / push と PR 本文の書き込みの直前の確かめ（head・親・結果のファイル） / 節の置き換えが節の外のバイトを変えないこと / プロトコル番号と文書の --protocol とガイドの止まる種類

**実装モデル要件**: high

**判定理由**: コミット・push・PR 本文の書き換えという GitHub への書き込みの守りを足し、プロトコル番号を上げるステップ（2-7・2-9・2-10）がセキュリティの関門で（`mkplan.md` の panel-mode の trigger）、上位のモデルより軽いモデルでは、確かめの抜けで push の前に本文を書くか、レビュアーの書き換えた状態のまま push するおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 手順と文書

手順の正本と入口を置き、承認とレビュー体制の文書を整える（設計書 3.9〜3.12、8 章 3）。

- [ ] **ステップ 3-1: 始める前の確かめ**
  - 利用者が PR-3 のマージの後に `fixprguard` を `main` から入れ直したことを、人に確かめる（エージェントは入れない。`CLAUDE.md` の「Tool Execution Safety」）。
  - タスク 0151 が変えた `review_system.md`、ADR-0013・ADR-0050、`/fixpr` と `/runpr` の手順を読み、マージの前のクロスチェックの名前と呼ばれ方を 1.5 に記録する。ステップ 3-2 と 3-4 は、その名前で書く。
- [ ] **ステップ 3-2: 手順の正本を書く**（設計書 2.3・3.3・3.5・3.9〜3.11・6 章）
  - 対象: `.claude/commands/relayreview.md`（新規）、`.agents/skills/relayreview/SKILL.md`（新規）
  - 設計書 3.11 の節（引数と承認、PR の確かめ、材料と問い、プロンプトの書き出し、結果の検査、判定と修正のコミットと記録の行、push と PR 本文の節）に分けて、英語で書く。ハーネスに固有の操作は `_lib/harness.md` の抽象操作で書き、上位モデルの役割もモデルを固定したワーカーも使わない（要件書 AC-32）。
  - 承認するネットワークの操作と、承認しない操作を挙げる（要件書 AC-33）。
  - 結果のフェーズは、`fixprguard relay-take` より前に git も `gh` も起動しない（設計書 1.1）。判定は `_lib/triage-pattern.md` の名前で指し、写さない。止まったときの報告は設計書 3.10 の表と 4 章の報告の形、小見出しの本文は設計書 3.8 の項目で書く。PR の種類ごとの役割と観点の文、同じ系統のときの勧めの書き分けを書く（設計書 3.4）。
  - `fixprguard` の呼び出しの `--protocol` は、PR-3 の後の `main` の番号にする。
  - `SKILL.md` は `.agents/skills/crosscheck/SKILL.md` と同じ形で、正本を指すだけにする。2 つのファイルは同じ commit で足す（1.3 の `TestSkillsMatchCommands`）。
- [ ] **ステップ 3-3: 呼び出しの場所のガードと、`_context.md`・`CLAUDE.md`**（設計書 3.12・3.13）
  - 対象: `internal/devguard/fixpr_docs_test.go`、`.claude/commands/_context.md`、`CLAUDE.md`
  - `TestFixprguardCallSites` に、`relayreview.md` の節ごとの `relay-*` の呼び出しの行を足す。`internal/doctestutil` の `TestProtocolCallers`・`TestCommandDocs` が、新しい文書の `--protocol` を `fixprguard` のものと読むことを確かめる。
  - `_context.md` の「Guard tool」の行に、`/relayreview` の呼び出しを足す。
  - `CLAUDE.md` の「Claude Commands」に `/relayreview <PR> [take <識別子>]` の行を、「Tool Execution Safety」に `/mergemain` の項目と同じ形の承認を足す（要件書 AC-33・AC-34）。
- [ ] **ステップ 3-4: レビュー体制と規約と ADR の文書**（設計書 3.12）
  - 対象: `docs/dev/guides/review_system.md`、`docs/translation_glossary.md`、`docs/dev/conventions/requirements_process.md`、`docs/dev/conventions/adr.md`、`docs/dev/adr/0060-relay-review.md`
  - `review_system.md` を要件書 AC-35 の各章のとおりに直す。用語集に要件書 6 章の語と、受け渡しの識別子・プロンプトの識別子を足す（要件書 AC-37）。`requirements_process.md` の訂正の段落の `<書いた手順>` と、`adr.md` の「After the PR is created」に `/relayreview` を足す（要件書 AC-40）。
  - ADR-0060 の「食い違い」の段落を消し、経緯に実装を記録する（設計書 8 章 3）。

### PR-4 作成ポイント: relayreview command and review documents

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `feat(0154): /relayreview コマンドの手順と文書を加える`

**レビュー観点**: 結果のフェーズが relay-take より前に git と gh を起動しない手順の順 / 承認するネットワークの操作の一覧が要件書 AC-33 と CLAUDE.md で一致すること / 結果のファイルの文を GitHub とコミットメッセージに写さない指示 / 結合の確かめの記録（7.3）

**実装モデル要件**: standard+high-review

**判定理由**: 信頼しない結果のファイルを扱う手順の順序と承認の範囲を書くステップ（3-2）が単独の高リスクの手順で、上位のモデルより軽いモデルでは、relay-take の前に git を起動する手順や、結果のファイルの文を PR 本文に写す手順を書くおそれがある

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   PR-1 → PR-2 → PR-3 → PR-4 の順に、前の PR が `main` に入ってから次を始める。
-   PR-1 は、タスク 0151 のマージの前のクロスチェックが `main` に入った後に始める（要件書 5 章、ステップ 1-1）。
-   PR-2 は PR-1 の `internal/relayinputs` を読む。PR-3 は PR-2 の識別子・受け渡しのファイル・結果のファイルの検査を使う。
-   PR-3 の `/runpr` の前に、利用者は PR-3 のブランチから `fixprguard` を入れ直す（プロトコル番号を上げる PR）。PR-3 のマージの後、PR-4 の `/runplan` の前に、`main` から入れ直す（ステップ 3-1）。
-   **結合の確かめ:** PR-4 を開いた後、`/runpr` の前に、人が PR-4 に対して `/relayreview <PR-4>` と `/relayreview <PR-4> take <識別子>` を走らせる（1.4 の決定 2）。レビュアーは、作成者（PR-4 を実装したモデル）と違う系統にする。結果は PR-4 の本文の節に残り、7.3 に記録する。
-   タスク 0152 とは順序を決めない。後から入る側が合わせる（設計書 8 章）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6 | `internal/relayinputs`、「Model families」の表、`decide relay-inputs`、起動スクリプトと `decide` の文書 | standard+high-review | hold |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 | 識別子、受け渡しのファイル、プロンプトのファイル、結果のファイルの検査、`relay-check`・`relay-take` の確かめ（`internal/fixprguard` だけ） | high | auto |
| PR-3 | 2-6 / 2-7 / 2-8 / 2-9 / 2-10 | 既存の処理に足すもの、`relay-changes`〜`relay-section`、`cmd` の配線、プロトコル番号、ガイド | high | auto |
| PR-4 | 3-1 / 3-2 / 3-3 / 3-4 | `relayreview.md` と入口、`_context.md`・`CLAUDE.md`、`review_system.md`、用語集、規約、ADR-0060、結合の確かめ | standard+high-review | hold |

### 3.3 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1: PR-1 のマージ | `origin/main` の `decide` が `relay-inputs` を持ち、`_context.md` に「Model families」の表がある |
| M2: PR-2 のマージ | `internal/fixprguard` が受け渡しのファイルを検査し、プロンプトのファイルを書ける |
| M3: PR-3 のマージ | `fixprguard` の `relay-*` が使え、ガイドに書かれている |
| M4: PR-4 のマージ | `/relayreview` が手順として使え、結合の確かめの記録が PR-4 の本文にある |

---

## 4. テスト戦略

設計書 7 章のとおりとする。テストは git と一時ディレクトリと偽の `gh` を使い、ネットワークに接続しない。

### 4.1 単体テスト

-   **`internal/relayinputs`（PR-1）:** 系統と系列の形、出力の行と答えの行の往復、形の誤りの拒否。
-   **`decide relay-inputs`（PR-1）:** 一時リポジトリでの記録の行の読み取り、PR の種類、周りのファイル、表の検査（ステップ 1-4）。
-   **`decide` が記録の行を数えないこと（PR-1）:** ステップ 1-5。
-   **`fixprguard` の検査の側（PR-2）:** 識別子、受け渡しのファイル、プロンプトのファイル、結果のファイルの規則ごと、`relay-take` の確かめの順（ステップ 2-1〜2-5）。
-   **`fixprguard` の書き込みの側（PR-3）:** HEAD の規則、確かめる変更、本文の規則、記録の行、push の前の確かめ、節の置き換え（ステップ 2-6〜2-9）。

### 4.2 結合テスト

-   **`cmd/fixprguard`（PR-3）:** 引数・出力・終了コードを、偽の `gh` と一時リポジトリで確かめる（ステップ 2-10）。
-   **結合の確かめ（PR-4）:** 実際の PR（PR-4）に対して、2 つのフェーズを手で走らせる（3.1、7.3）。自動のテストではない。

### 4.3 文書のガードのテスト

-   `internal/devscripts/decide_launcher_test.go` の `EXTRACT_PATHS` の照合（PR-1）。
-   `TestPackageReferenceListsPackages`（PR-1）。
-   `cmd/fixprguard/docs_test.go` の `TestGuideCoversStopKindsAndScope`・`TestDocumentedInvocationsParse`・`TestDocumentedProtocolMatches`（PR-3）。
-   `internal/devguard/fixpr_docs_test.go` の `TestFixprguardCallSites`、`internal/devguard/skills_docs_test.go` の `TestSkillsMatchCommands`、`internal/doctestutil/protocol_test.go`（PR-4）。
-   手順の文の意味はテストせず、PR のレビューで読む（`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。

### 4.4 互換性

-   既存の `fixprguard` のサブコマンドの振る舞いは変えない。記録の名前を引数にする変更（ステップ 2-3）と、HEAD の規則とメッセージの種類の追加（ステップ 2-6）は、既存のテストを期待を変えずに通すことで確かめる。
-   macOS と Linux の両方で動くことは、CI の Linux と手元の macOS でテストが通ることで確かめる。リンクをたどらない書き込み（ステップ 2-2）は、両方の OS でテストを走らせる。

---

## 5. リスク管理

| リスク | 対策 |
|---|---|
| タスク 0151 が入る前に始めてしまう | PR-1 を `hold` にし、ステップ 1-1 で確かめる |
| タスク 0152 と同じ `fixprguard` の箇所を変える | ステップ 1-1 で読み直し、後から入る側が合わせる。識別子は基準値の版を含むので、食い違いは `token-stale` で止まる（設計書 8 章） |
| 標準ライブラリで、リンクをたどらず既存の名前を置き換えない書き込みが OS によって違う | ステップ 2-2 で方法を決めて両方の OS で確かめ、1.5 に記録する |
| `relay-inputs` の出力の形と `relay-prompt` の読み取りがずれる | 出力の 1 行目の版と、`internal/relayinputs` の共有の定義（設計書 3.2） |
| 結果のファイルの形の説明と検査がずれる | 形の区画を検査と同じ定義から書き、その区画に従って作った結果のファイルが受け付けられることをテストで確かめる（ステップ 2-3・2-4） |
| プロトコル番号を上げたまま、手順の文書の番号が古い | `TestDocumentedProtocolMatches` が、コマンドの文書とガイドの番号を比べる（ステップ 2-10・3-2） |
| PR-4 の結合の確かめで不具合が見つかる | 結果のフェーズの修正として PR-4 に入れる。`fixprguard` の不具合なら、PR-4 では直さずに別の PR にし、人と扱いを決める |
| PR 本文の節が後の `/fixpr` や `/runpr` で落ちる | 受け入れる危険とする（設計書 1.2・5 章） |

---

## 6. 実装チェックリスト

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6）
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5）
- [ ] PR-3 マージ済み（対象ステップ: 2-6 / 2-7 / 2-8 / 2-9 / 2-10）
- [ ] PR-4 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4）
- [ ] 結合の確かめを行い、7.3 に記録した

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

`manual` は PR のレビューで読むことを表す。テストの名前は、1.2 の「テストの名前」のとおり、`/runplan` が各 PR を作る前に書き入れる。

| AC | 種類 | 検証 | PR |
|---|---|---|---|
| AC-01 | test | `internal/fixprguard/relay_take_test.go`（`relay-check` の引数の形と止まる条件）、`cmd/fixprguard/main_test.go`（引数の形の誤り） | PR-2・PR-3 |
| AC-01 | manual | `relayreview.md` の引数の数の確かめ | PR-4 |
| AC-02 | test | `internal/decide/relay_inputs_test.go`（範囲、変えたファイル、周りのファイル、作成者とクロスチェック、`scope-in`）、`internal/fixprguard/relay_prompt_test.go`（値の区画） | PR-1・PR-2 |
| AC-02 | manual | `relayreview.md` の材料（設計の節、`レビュー観点`、決まった事項）の書き方 | PR-4 |
| AC-03 | test | `internal/fixprguard/relay_prompt_test.go`（禁止事項の区画が値の区画の後にあり、材料の前にあること） | PR-2 |
| AC-03 | manual | 禁止事項の区画の文（`internal/fixprguard` の定数） | PR-2 |
| AC-04 | test | `internal/decide/relay_inputs_test.go`（PR の種類の表のすべての行） | PR-1 |
| AC-04 | manual | `relayreview.md` の種類ごとの役割と観点の文 | PR-4 |
| AC-05・AC-06・AC-07 | test | `internal/fixprguard/relay_prompt_test.go`・`relay_result_test.go`（形の区画に従って作った結果のファイルが受け付けられること） | PR-2 |
| AC-05・AC-06・AC-07 | manual | 形の区画の文 | PR-2 |
| AC-08 | test | `internal/fixprguard/relay_files_test.go`、`relay_prompt_test.go`（`build/` の条件、書くのはプロンプトのファイルだけであること） | PR-2 |
| AC-09 | test | `internal/fixprguard/relay_prompt_test.go`（識別子とパスの出力） | PR-2 |
| AC-09 | manual | `relayreview.md` の利用者に示すこと、7.3 の結合の確かめ | PR-4 |
| AC-10 | test | `internal/decide/relay_inputs_test.go`（記録の読み方、`author missing`、中身のないコミット、複数のモデル）、`internal/decide/model_families_test.go` | PR-1 |
| AC-11 | test | `internal/decide/relay_inputs_test.go`（PR の種類） | PR-1 |
| AC-11 | manual | `relayreview.md` の系統の問いと勧めの書き分け | PR-4 |
| AC-12 | test | `internal/decide/relay_inputs_test.go`（`scope-in`・`must-see`）、`internal/fixprguard/relay_prompt_test.go`（観点を変えたかの決定） | PR-1・PR-2 |
| AC-12 | manual | `relayreview.md` の材料の書き方 | PR-4 |
| AC-13 | test | `internal/fixprguard/relay_result_test.go`（系統と系列の比べ、`Other`、宣言の系統と選んだ系統の違い） | PR-2 |
| AC-14 | test | `internal/fixprguard/relay_token_test.go`（識別子の形）、`cmd/fixprguard/main_test.go`（`relay-take` の引数） | PR-2・PR-3 |
| AC-14 | manual | `relayreview.md` の 2 つ目の引数によるフェーズの選び方 | PR-4 |
| AC-15 | test | `internal/fixprguard/relay_take_test.go`（`missing-file`・`not-regular`・`prompt-changed`、AC-01 の条件） | PR-2 |
| AC-16 | test | `internal/fixprguard/relay_take_test.go`（`head-drift`）、`relay_section_test.go`（push と書き込みの直前の確かめ） | PR-2・PR-3 |
| AC-17・AC-18 | test | `internal/fixprguard/relay_result_test.go`（規則ごと） | PR-2 |
| AC-19 | test | `internal/fixprguard/relay_result_test.go`（形の合わない指摘） | PR-2 |
| AC-20 | test | `internal/fixprguard/relay_take_test.go`（標準出力に本文が出ないこと、指摘のファイルの区切り）、`relay_finish_test.go`（本文の行の形） | PR-2・PR-3 |
| AC-20 | manual | `relayreview.md` の写さない指示 | PR-4 |
| AC-21・AC-22 | manual | `relayreview.md` の反証と証拠と実験の写しの指示 | PR-4 |
| AC-23 | test | `internal/fixprguard/relay_record_test.go`（区分ごとの数の和） | PR-3 |
| AC-23 | manual | `relayreview.md` の区分への当て方 | PR-4 |
| AC-24 | test | `internal/fixprguard/relay_finish_test.go`（確かめる変更と `--accept-execution`） | PR-3 |
| AC-24 | manual | `relayreview.md` の利用者への確かめと選ばせ方 | PR-4 |
| AC-25 | test | `internal/fixprguard/relay_finish_test.go`（build checks、件名と本文、訂正の行） | PR-3 |
| AC-25 | manual | `relayreview.md` の直すものがないときの流れ | PR-4 |
| AC-26 | test | `internal/fixprguard/relay_section_test.go`（置き換えの表、節の外のバイト、訂正の段落） | PR-3 |
| AC-27 | test | `internal/fixprguard/relay_section_test.go`（小見出しの行） | PR-3 |
| AC-27 | manual | `relayreview.md` の小見出しの本文の項目 | PR-4 |
| AC-28 | test | `internal/fixprguard/relay_finish_test.go`・`relay_record_test.go`・`relay_section_test.go`（言及、`@`、`<`、閉じるキーワード、`current-body-mention`） | PR-3 |
| AC-29 | test | `internal/fixprguard/relay_section_test.go`（push の後に記録のコミットを `--expect-head` に渡して書けること） | PR-3 |
| AC-29 | manual | `relayreview.md` と `fixprguard_guide.md` の止まった後の仕上げ | PR-3・PR-4 |
| AC-30 | test | `internal/fixprguard/relay_record_test.go`（記録の行の形）、`internal/decide/review_records_test.go`・`high_review_test.go`（数えないこと） | PR-1・PR-3 |
| AC-31 | manual | `relayreview.md` の終わりの報告、7.3 の結合の確かめ | PR-4 |
| AC-32 | static | `internal/devguard/skills_docs_test.go::TestSkillsMatchCommands` | PR-4 |
| AC-32 | manual | `relayreview.md` が抽象操作だけで書かれていること | PR-4 |
| AC-33 | static | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（`relayreview.md` の呼び出しの場所） | PR-4 |
| AC-33 | manual | `relayreview.md` と `CLAUDE.md` の承認の一覧 | PR-4 |
| AC-34 | manual | `CLAUDE.md` の「Claude Commands」 | PR-4 |
| AC-35 | manual | `review_system.md` | PR-4 |
| AC-36 | static | `internal/devguard/adr_test.go::TestADRRecords`（要件定義の PR で満たされている） | - |
| AC-37 | manual | `translation_glossary.md` | PR-4 |
| AC-38 | manual | `CLAUDE.md` の「Declare, don't infer」の例外 | PR-1・PR-2・PR-3 |
| AC-39 | test | `internal/fixprguard/relay_finish_test.go`・`relay_section_test.go`（書く前の比べ、実行関連ファイルの検出と順序、本文のファイル、言及、上限） | PR-3 |
| AC-40 | manual | `requirements_process.md`・`adr.md` | PR-4 |

### 7.2 一時的なスクリプトと `diff` の検証

使わない（1.4 の決定 6）。

### 7.3 結合の確かめの記録（PR-4 の後で記入）

（PR-4 を開いた後、人が `/relayreview` を走らせてから、PR の番号、プロンプトの識別子、レビュアーの系統、区分ごとの数、修正のコミットの有無、止まったところがあればその種類を書く。）

---

## 8. 完了基準

-   **機能:** 7.1 の表のすべての AC が、記載の検証で確かめられている。
-   **品質:** 各 PR でグリーンゲート（`make test && make lint`）と `make deadcode` が通る。
-   **セキュリティ:** 結果のファイルの拒否の規則、リンクをたどらない書き込み、フェーズの間の git の状態の比べ、本文の行の形と文字の拒否、確かめる変更の判定、`decide` が記録の行を数えないことが、テストで確かめられている（設計書 7 章の「セキュリティのテスト」）。
-   **文書:** `fixprguard_guide.md`、`decide-tool.md`、`dev_tools.md`、`package_reference.md`、`_context.md`、`CLAUDE.md`、`review_system.md`、用語集、`requirements_process.md`、`adr.md`、ADR-0060 が、それぞれの PR で合わせてある。
-   **結合:** 7.3 に結合の確かめの記録がある。

---

## 9. 次のステップ

-   PR-4 のマージの後、issue #1301 を閉じる（`/runpr` が最後のプランの PR の後に扱う）。
-   受け渡しのレビューの記録の行から、効果を集計する（設計書 9 章）。
-   mk* や `/runplan` への組み込みは、別のタスクで行う（要件書 2.3、設計書 9 章）。
