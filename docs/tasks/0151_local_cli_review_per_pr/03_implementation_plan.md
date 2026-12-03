# 実装計画書：ローカルの CLI レビューを PR ごとに 1 回にまとめ、PR を作成した後の修正をマージの前のクロスチェックで見る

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

承認済みの [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次を実装する。

1.  判定のツール `decide` に、記録の行の新しい形、`coverage` の新しい「見た」の規則、新しいモード（`cli-attempts`・`cross-check-fixes`・`merge-reference`・`merge-gate`）を足す（設計書 3.7）。merge の設定と拒む規則を `internal/gitmerge` に移し（設計書 3.7.4）、タスク文書の行の分類を `internal/planmarker` に足す（設計書 3.8）。
2.  ガードツールに `review-begin`・`review-check`・`review-push` を足し、`check`・`push-review` を消す（設計書 3.9）。
3.  ローカルの CLI レビューの呼び出し元を 2 つにし、試行を 1 回にし、`/runpr` にマージの前のクロスチェックを置く（設計書 3.1〜3.6）。
4.  ガイド・規約・`CLAUDE.md`・翻訳の用語集を、変えた後の形に合わせる（設計書 3.10）。

本書の用語（判定のツール、ガードツール、CLI の共有の手順、クロスチェックの共有の手順、`merge-gate`、試行の記録、修正の範囲の行、merge-gate の印、数える記録、問う merge commit、記帳のコミット、SIDE と COMMAND、B1、規則 2・規則 4、`LAST_REVIEWED`・`MERGE_GATE_DONE`）と記号（F-NNN・AC-NN・H-NN・I-NN）は、設計書の冒頭のとおりである。

### 1.2 実装方針

-   **PR の分け方:** 5 つの PR に分ける（1.4 の決定 1）。設計書 8 章の優先順位との対応は次のとおりである。

    | 本書 | 設計書 8 章 | 中身 |
    |---|---|---|
    | PR-1 | 1 の一部 | `internal/gitmerge` を作り、`mergepr` の merge の設定と拒む規則を移す |
    | PR-2 | 1 の一部 | 記録の行の解析、`cross-check` の規則 2・4、`cli-attempts`・`cross-check-fixes`、「Record lines」と「The validity decision」の文 |
    | PR-3 | 1 の一部 | `coverage` の SIDE、クロスチェックの数える記録、記帳のコミット、`internal/planmarker` の `ReadTaskDoc` |
    | PR-4 | 1 の一部 | merge の計算、`merge-reference`、`coverage` の merge commit の分け方、`merge-gate`、起動のスクリプトの `EXTRACT_PATHS` |
    | PR-5 | 2〜5 | ガードツール、クロスチェックと CLI の共有の手順、呼び出し元のコマンド、文書 |

-   **ツールと手順の順序:** PR-5 は PR-4 が `main` に入った後に始める。判定のツールは `origin/main` からビルドするので、手順が新しいモードを呼ぶ前に、PR-1〜PR-4 が `main` に入っている必要がある（設計書 8 章、`docs/dev/conventions/dev_tools.md` の Rule 4）。PR-1〜PR-4 の間、手順は今のまま変わらない。
-   **0152 との順序:** PR-5 は、0152 の PR-2（`fixprguard` の基準値を `v4` にする PR）が `main` に入った後に始める（1.4 の決定 2）。
-   **設計の詳細は設計書を参照する:** 型・関数の形、出力の形、記録の行の形、止まる場合は設計書のとおりとし、本書では繰り返さない。名前は設計書の例を使うが、実装で変えてよい。名前を変えたときは、本書の該当箇所も同じ commit で直す。
-   **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは、`internal/planmarker` の例外（`CLAUDE.md` の「Go Idioms」。PR-3 で範囲を広げる）の中のタスク文書の文と一致させるものだけである。
-   **テストの名前:** 7.1 の表の検証の列のうち、新しいテストはファイルで書いてある。`/runplan` は、各 PR を作る前に、その PR の行を `path::TestName` の形に直す。
-   **プロトコル番号:** ガードツールのプロトコル番号は、PR-5 の実装のときの `origin/main` の値 + 1 にする（`CLAUDE.md` の「Protocol numbers」）。本書には数を書かない。

### 1.3 既存コード調査結果（基準コミット `7fd6efa3`）

`origin/main`（`7fd6efa3869b81c5b0571fe02b41a7844c2968a0`）で確かめた。設計書が行番号を確かめた `a03b0411` から、`internal/decide`・`internal/fixprguard`・`internal/mergepr`・`internal/planmarker`・`internal/devguard`・`internal/devscripts`・`cmd/fixprguard` には差分がない（`git diff --stat a03b0411 7fd6efa3` で確かめた）。そのため、設計書の Go のソースの `file:line` はそのまま使える。コマンドの定義とガイドは、その後に 0149・0150・0154 の PR で変わったので、本書は行番号でなく節の名前で指す。

-   **`/mkplan2`:** 0150（#1318）で廃止され、`.claude/commands/mkplan2.md` はもうない（[ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md)）。要件書の AC-09・AC-17 の `/mkplan2` について、本タスクで変えるものはない。
-   **ADR:** ADR-0013・ADR-0015・ADR-0050 は、設計の PR（#1309）で設計書の決定を記録済みである（ADR-0013 の決定 3・4、ADR-0015 の決定 2・3、ADR-0050 の決定 8・9 と決定 4・7 の「止まる位置と印」「手順の置き場所」）。ADR-0042・ADR-0047 は要件定義の PR で更新済みである。本タスクの実装は ADR を変えず、PR-5 で AC-34 のとおり食い違いがないことを読む。
-   **判定のツール（`internal/decide/review_records.go`）:**
    -   モードの分岐は `evalReviewRecords`（`:375`）、失敗の出力は `rrFailOut`（`:347`）にある。`coverage` は `rrCoverage`（`:402`）で、引数は 2〜3 個（`coverageMinArgs`・`coverageMaxArgs`、`:298`・`:299`）、`_context.md` を読まない。`cross-check` の SIDE の解析は `parseSide`（`:482`）で、SIDE を渡さないときは `light` になる。
    -   「見た」の判定は `judgeSeen`（`:778`）と `seenCommits`（`:828`）、空のコミットは `emptyCommit`（`:873`）、計画書のチェックボックスだけのコミットは `planMarked`（`:1033`）と `linesMarked`（`:1047`）が決める。
    -   記録の行の解析は `parseSeenLine`（`:1792`）・`parseLocalNotRunLine`（`:1805`）・`parseCrossCheckRecord`（`:1818`）・`parseMergeCheckRecord`（`:1848`）で、`not run` の末尾は `notRunTail`（`:1784`）が読む。`notRunTail` は `)` か `; <cost>)` しか受けないので、`model <model-id>` の欄のある `no-target` の行は、今はどのモードでも無視される。`parseLocalNotRunLine` は括弧の中を問わない。
    -   規則 2 は `fixesOfRecord`（`:1384`）、規則 4 は `mergeFixes`（`:1513`）が読む。役割の照合の形は `loadHarnessPatterns`（`:1214`）が `origin/main` の `_context.md` から読み、`runRecordAccepted`（`:1296`）で照合する。
    -   記録の行の接頭辞は `:325`〜`:344` の変数にまとまっている。冒頭の注釈（`:1`〜`:279`）が各モードの契約である。
-   **`internal/planmarker`:** `Lines`（`planmarker.go:98`）が、コードブロックの内外を区別して文書を行に分ける。`ReadTaskDoc`（設計書 3.8）は、これを使って Document Status の表と変更履歴の行を分類できる。今の日本語のリテラルは計画書の文に限る（`CLAUDE.md` の「Go Idioms」）。
-   **`internal/mergepr`:** merge の設定は `mergeConfig`（`mergemain.go:104`）、名前の変更の上限は `renameConfig`（`:89`）と `renameLimit`、拒む規則は `Mergemain` のメソッド `checkMergeDrivers`（`mergemain.go:955`）と `checkDriverConfig`（`:1002`）で、`m.git` と `stopError` を使う。`git merge-tree` の結果の読み方は `mergeTree`（`mergemain_restore.go:169`）にある。`mergeConfig` には `merge.renormalize` がない。`gitmerge` に移すと、拒む規則は `Mergemain` に依らない関数になり、`mergepr` は結果を `stopError` に包む。設定に `merge.renormalize=false` を足すと、`mergepr` も同じ設定を使うようになる（設計書 3.7.4）。`mergepr` のプロトコル番号（`mergepr.go:64`）は、引数と出力の契約が変わらないので上げない。
-   **起動のスクリプト:** `.claude/commands/_lib/decide-launcher.sh` の `EXTRACT_PATHS`（`:49`〜`:58`）には `internal/gitmerge` がない。`internal/devscripts/decide_launcher_test.go::TestDecideLauncherOfflineAndStdlibOnly`（`:270`）と `internal/godepstest/godepstest_test.go::TestCheckNonStandardExact`（`:120`）が、`decide` の依存と照合する。0152 の PR-3 も `EXTRACT_PATHS` に `internal/gitstate` を足す。
-   **ガードツール:**
    -   プロトコル番号は `internal/fixprguard/types.go:21` にある。サブコマンドの表は `cmd/fixprguard/main.go` の `specs`（`:119`）で、`check`・`push-review` は `cmdCheck`・`cmdPushReview`（`:68`・`:69`）である。
    -   `check`・`push-review` の本体は `CheckReviewState`（`worktree.go:606`）と `PushReviewed`（`worktree.go:668`）で、HEAD の規則 `headFollowsPhase4` と上限 `maxReviewCommits`（`gitstate.go:845`・`:865`）を使う。
    -   基準値の版の接頭辞は `baselineVersion`（`gitstate.go:32`）で、`ParseBaseline`（`gitstate.go:107`）が版と欄の数で拒む。0152 の PR-2 は、これを `v4` にする。
    -   `Baseline` は、`internal/fixprguard/construction_test.go` の `restrictedConstructors` が、`newBaseline` だけが作れる型として固定している。基準値の種類の欄を足すときは、同じガードの `restrictedFields` に加える（設計書が型で分ける形をとるので、パッケージの中の組み立ての経路は、このガードで閉じる）。
    -   `check`・`push-review` の呼び出し元は、`.claude/commands/fixpr.md` の「Phase 4.5」だけである（`internal/devguard/fixpr_docs_test.go:260`・`:261`）。
-   **0152 との重なり:** 0152 の PR-1（#1320、開いている）は `fixprguard` の git の状態の読み取りを `internal/gitstate` に移す。0152 の PR-2 は基準値を `v4` にし、`check` が `info` の変化で止まるテストを足す。0152 の PR-4 は、`cross-check-review.md` の「The state check」と `_lib/decide-tool.md` を書き換える。0151 の PR-5 は、`check` を消し、同じ 2 つの文書を変える。
-   **文書のガード:** 設計書 3.11 の表のテストは、どれも `7fd6efa3` にある。`TestReviewRecordsCallSite`（`internal/devguard/review_records_test.go:120`）は、Part B の手順 2.5 の `coverage` の呼び出しを 1 行として持つ（`:126`）。`TestRecordLinePrefixesDistinct`（`:146`）は、`local-cli-review.md` の手順 7 の表と `cross-check-review.md` の「Record lines」の表の接頭辞を読む。`internal/devscripts/review_records_test.go:2577` は「The PR kind」の表を読む。
-   **手順の文書:** `remerge-diff` を呼ぶのは、`cross-check-review.md` の「The merge check」の手順 1 と、`_lib/harness-antigravity.md` の Antigravity の書き出しの 1 か所である（`rg -n remerge-diff .claude/commands` で確かめた）。`LOCAL_REVIEW` は `.claude/commands` に 5 か所、`fixprguard` の `--protocol` の値はコマンドの定義とガイドに 49 か所ある（`rg -c` で数えた）。
-   **一時的なスクリプトの規則:** `requirements_process.md` §4 の「Temporary scripts (`_checks/`)」の (b) の規則は、本書に当てはまる（本書の承認は、その規則が `main` に入った後である）。

### 1.4 計画の際に決めたこと（2026-12-04）

1.  **ツールの PR の分け方（人に尋ねて決めた）:** 設計書 8 章の 1 を、1.2 の表の PR-1〜PR-4 に分ける。ガードツール・手順・文書は、設計書 8 章のとおり PR-5 の 1 つにまとめる。
    -   **理由:** PR-3 の `coverage` の変更は、マージした時点で作業中のどのブランチの関門も変える（設計書 8 章の「移行の影響」）。merge commit の扱い（PR-4）と分けると、それぞれの規則の変更を詳しくレビューできる。PR-1 は振る舞いを変えない移動で、PR-4 の差分を新しい規則だけにする。
    -   人の答え: 4 つの PR に分ける（推奨案）。
    -   **ADR:** なし。PR の分け方はこのタスクの中で閉じる。
2.  **0152 との順序（人に尋ねて決めた）:** PR-5 は、0152 の PR-2 が `main` に入った後に始める。PR-5 の最初のステップでそれを確かめ、入っていなければ止まって人に尋ねる。0152 が足す `check` のテストのうち、`review-check` でも同じ規則が当たるものは、PR-5 で `review-check` のテストとして移す。
    -   **理由:** 0152 の PR-2 は、PR-5 が消す `check` にテストを足す。PR-5 が先に入ると、0152 の PR-2 は消えたサブコマンドにテストを足すことになる。確かめは `/runplan` の中で行うので、PR-5 の自動送信を止めない。
    -   人の答え: 0152 の PR-2 を先にする（推奨案）。
    -   **ADR:** なし。
3.  **I-01 の戻し方（人に尋ねて決めた）:** 申し送りの「方針の候補」のとおり、ガイドの止まったときの対処に書く（1.5）。
    -   人の答え: 候補どおり（推奨案）。
    -   **ADR:** なし。ガイドの手順で、設計書 3.10 の範囲の中である。
4.  **`local-cli-review.md` の手順 7 の表に、新しい 2 つの行を PR-2 で足す:** 試行の開始の行（`Local CLI review: attempt started`）と、理由が `fixes after the attempt` の `Local CLI review: not run` の行の形を、`cli-attempts` を足す PR-2 で手順 7 の表に足す。書く手順（手順 6 と呼び出し元）は PR-5 で変える。
    -   **理由:** 判定のツールの冒頭の注釈は、記録の行の形の正本を手順 7 の表とする（`internal/decide/review_records.go:255`〜`:275` の「Where the rules are defined」）。設計書 8 章が「Record lines」を PR-1 の側で変える理由（ツールと正本が食い違う期間を作らない）は、手順 7 の表にも当たる。書く手順はまだないので、振る舞いは変わらない。
    -   **ADR:** なし。
5.  **`_context.md` の「Harness model mapping」の、表を確かめるモードの一覧:** `coverage` を PR-3 で、`merge-gate` を PR-4 で足す。表を読むようになるモードと同じ PR で直す。`_lib/decide-tool.md` の `review-records` の説明は、手順の使い方を述べるので PR-5 で直す。
    -   **ADR:** なし。
6.  **`CLAUDE.md` の例外の範囲を、コードと同じ PR で直す:** `mergepr` の取り込みの例外に `internal/gitmerge` を足すのは PR-1、`internal/planmarker` の「Go Idioms」の例外と判定のツールの例外（記帳の行の読み取り）は PR-3、判定のツールの例外（PR の変えたファイルの内容の照合と merge の計算の tree の比較）は PR-4 で直す。「Claude Commands」と「Tool Execution Safety」は PR-5 で直す。
    -   **理由:** 例外の範囲は、その内容を読むコードと同じ PR で変えないと、レビューする人が範囲とコードを突き合わせられない。
    -   **ADR:** なし。`CLAUDE.md` の規則の範囲の書き足しである。
7.  **`check`・`push-review` を消す commit を、手順の変更の後に置く:** PR-5 では、ガードツールに新しいサブコマンドを足し（フェーズ 5）、手順を書き換えて `fixpr.md` の Phase 4.5 を消し（フェーズ 6）、その後に `check`・`push-review` とそのテストを消す（フェーズ 7）。
    -   **理由:** 先に消すと、Phase 4.5 を読む文書のガード（`TestFixprguardCallSites` など）が通らない。テストを消す commit は、`CLAUDE.md` の「Deleting a test is a claim that must be checked」に従い、削除だけにする。
    -   **ADR:** なし。
8.  **AC-04・AC-14・AC-30 の `diff` の確かめは、1 つのスクリプトにする:** `_checks/section_diff.sh`（7.2）が、3 つの文書の決まった節を、マージベースと PR の commit から取り出して比べる。
    -   **理由:** どの AC も、ファイルの一部の節の差分を問う。差分の記録の読み取り（決まったコマンド）はファイルの単位でしか比べられず、`runplan.md`・`fixpr.md`・`runpr.md` のファイルの差分は大きいので、読む量が節の差分の量に見合わない。
    -   **ADR:** なし。
9.  **手順の文書の振る舞いを述べる AC の検証:** コマンドの定義は、エージェントが従う文である。値や構造（判定のツールの呼び出しの形、ガードツールの呼び出し、記録の行の形、節の差分）があるものは、文書のガードか `_checks/` で確かめる。指示の文の中身（試行の回数、手順の順序、要約に書くこと）は、PR のレビューで読む（`manual`）。
    -   **理由:** 文の意味を語で照合するテストは、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」が禁じる。
    -   **ADR:** なし。

### 1.5 実装への申し送りの扱い

| 項目 | 対応 |
|---|---|
| I-01: マージの前のクロスチェックが止まった後の戻し方 | ステップ 7-3 で、`fixprguard_guide.md` の止まったときの対処に、申し送りの「方針の候補」の手順を書く（1.4 の決定 3）。未コミットの変更が残ったときは、利用者が中身を確かめて退避するか破棄し、作業ツリーをきれいにしてから `/runpr` を走らせ直す。push の結果が分からないときは、リモートの head のブランチの OID を確かめてから戻す先を決める。どの場合も、手で `git push` せず、`/fixpr` も走らせない |

設計への申し送り（H-01〜H-03）は、設計書 10 章がすべて扱っている。

### 1.6 実装の際に決めたこと

（`/runplan` が、実装の際に人と決めたことをここに記録する。）

---

## 2. 実装ステップ

各ステップの設計の詳細は、括弧の中の設計書の節を参照する。テストを書くときは、確かめるものを壊して失敗することを確かめ、そのことを commit メッセージに書く（`CLAUDE.md` の Testing Strategy）。テストやその表の行を消すときは、削除だけの commit にして `make coverage-compare BASE=<親の commit>` の結果を、その commit のメッセージと PR の説明に残す。判定のツールの規則を変えるステップは、同じ commit で冒頭の注釈（契約）を直す。

### フェーズ 1: `internal/gitmerge`

`mergepr` の merge の設定と拒む規則を新しいパッケージに移す（設計書 3.7.4、7.2）。

- [ ] **ステップ 1-1: `internal/gitmerge` を作る**
  - 対象: `internal/gitmerge/`（新規）
  - merge の設定（`attr.tree`、`merge.directoryRenames=false`、`rerere.enabled=false`、`core.attributesFile=/dev/null`、名前の変更の上限）に `merge.renormalize=false` を足した設定を返す関数と、拒む規則（text 以外の merge driver、`info/attributes`、`merge.default`）を、`Mergemain` に依らない形で書く。git の実行は、呼び出し元が渡す実行の関数で行う。
  - 拒む規則の各形と設定の中身を確かめるテストを、`internal/mergepr` の今のテストから移して書く。テストの補助が要れば、パッケージの `test_helpers.go`（`//go:build test`）に置く。
- [ ] **ステップ 1-2: `mergepr` を `internal/gitmerge` に替える**
  - 対象: `internal/mergepr/mergemain.go` ほか
  - `mergeConfig`・`renameConfig`・`checkMergeDrivers`・`checkDriverConfig` の中身を `gitmerge` の呼び出しに替え、止まる理由と報告（`stopError` と止まる種類）は今のまま保つ。`mergepr` の止まり方を確かめる今のテストは残し、通ることを確かめる。
  - 移したテストのうち `mergepr` に残る重複は、削除だけの commit で消し、`make coverage-compare` を走らせる。
- [ ] **ステップ 1-3: 文書を合わせる**
  - 対象: `docs/dev/conventions/package_reference.md`、`CLAUDE.md`
  - `package_reference.md` に `internal/gitmerge` の行を足す（`TestPackageReferenceListsPackages`）。`CLAUDE.md` の「Key Design Patterns」の `mergepr` の取り込みの例外の範囲に、`merge` 属性・`info/attributes`・`merge.default` を読む `internal/gitmerge` を足す（設計書 3.7.4）。

**完了条件:** グリーンゲート（`make test && make lint`）と `make deadcode` が通る。`mergepr` の今のテストが変えずに通る。

### PR-1 作成ポイント: gitmerge package extraction

**対象ステップ**: 1-1 / 1-2 / 1-3

**推奨タイトル**: `refactor(0151): mergepr の merge の設定と拒む規則を internal/gitmerge に移す`

**レビュー観点**: 移した設定と拒む規則が `mergepr` の今の振る舞いと同じか / `merge.renormalize=false` を足した影響 / 消したテストの比較の結果 / `CLAUDE.md` の例外の範囲

**実装モデル要件**: low

**判定理由**: 振る舞いを変えない移動で、パネルの条件にも Conditional checks の 2 つ以上にも当たらない

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: 記録の行と、PR を開く前の判定

記録の行の解析を 1 つにし、`cross-check` の規則 2・4 を変え、2 つの新しいモードを足す（設計書 3.1.3、3.5.4、3.5.5、3.7 の冒頭、3.7.2、3.7.7、3.7.8）。

- [ ] **ステップ 2-1: 記録の行の解析を足す**
  - 対象: `internal/decide/review_records.go`
  - `no-target` の `not run` の行の `; model <model-id>` の欄（モデルのある形とない形）、`Cross-check fixes:`・`Merge gate fixes:` の行、merge-gate の印、試行の開始の行を、今の解析の関数を変えて読む。`coverage`・`cross-check`・`review-range` のどのモードも、同じ関数を使う（設計書 3.7 の冒頭）。
  - テスト: `no-target` の新しい形と古い形を、`cross-check`・`review-range` の両方が記録として読むこと。欄の形が違う行を読まないこと。
- [ ] **ステップ 2-2: `cross-check` の規則 2・4 を変える**
  - 対象: `internal/decide/review_records.go`（`fixesOfRecord`・`mergeFixes` と冒頭の注釈）
  - 規則 2 は `Cross-check fixes:` の行を同じ実行の修正の範囲として読み、`Merge gate fixes:` の行は読まない。規則 4 は `Cross-check fixes:` の行も受け、`Local CLI review: not run` の行は今と同じく受けない（設計書 3.5.4）。
  - テスト: 設計書 7.1 の「`cross-check` の規則 2・4」の場合。規則 2 が受けない行では `MISSING` になることも確かめる。
- [ ] **ステップ 2-3: `cli-attempts` を足す**
  - 対象: `internal/decide/review_records.go`（新しいモードと冒頭の注釈）
  - 出力と失敗は設計書 3.7.2 のとおり。
  - テスト: 試行の記録の 3 つの形でそれぞれ `SOME`、修正の範囲の行と理由が `fixes after the attempt` の行だけのときに `NONE`、引数の誤りで `FAIL`。
- [ ] **ステップ 2-4: `cross-check-fixes` を足す**
  - 対象: `internal/decide/review_records.go`（新しいモードと冒頭の注釈）
  - 出力・範囲の確かめ・失敗は設計書 3.7.8 のとおり。
  - テスト: 設計書 7.1 の「`cross-check-fixes`」の場合。
- [ ] **ステップ 2-5: 記録の行の正本の文を合わせる**
  - 対象: `.claude/commands/_lib/cross-check-review.md` の「Record lines」と「The validity decision」、`.claude/commands/_lib/local-cli-review.md` の手順 7 の表
  - 「Record lines」に、`no-target` の行の `; model <model-id>` の欄、`Cross-check fixes:`・`Merge gate fixes:` の行、merge-gate の印を足す（設計書 3.1.3、3.5.5）。「The validity decision」の規則 2・4 を、ステップ 2-2 のとおりに直す。手順 7 の表に、試行の開始の行と理由が `fixes after the attempt` の行を足す（1.4 の決定 4）。
  - `TestRecordLinePrefixesDistinct` が新しい接頭辞を読み、ほかの接頭辞と重ならないことを確かめる。テストの下限の数が新しい行の数に合わなければ、直す。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### PR-2 作成ポイント: record lines and cross-check rules 2 and 4

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5

**推奨タイトル**: `feat(0151): decide に修正の範囲の行と no-target のモデルの読み方、cli-attempts と cross-check-fixes を足す`

**レビュー観点**: 新しい行の形が「Record lines」と手順 7 の表に合うか / 規則 2 が `Merge gate fixes:` を読まないこと / 形の違う行を読まないこと / 冒頭の注釈と実装の一致

**実装モデル要件**: standard+high-review

**判定理由**: 規則 2・4 は PR を開く前のクロスチェックの有効かの判定（関門）を変える孤立した高リスクのステップで、軽いモデルでは形の違う行を受けて範囲を広く読む誤りが起きやすい

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: `coverage` の「見た」の規則

`coverage` に SIDE、クロスチェックの数える記録、記帳のコミットを足す。merge commit の扱いは、記録の範囲の中のものを「見た」とすることだけを変え、問わない merge commit はフェーズ 4 で足す（設計書 3.7.1、3.7.4 の「数えるクロスチェックの記録」、3.7.5、3.8）。

- [ ] **ステップ 3-1: `internal/planmarker` にタスク文書の行の分類を足す**
  - 対象: `internal/planmarker/planmarker.go`、`internal/planmarker/testdata/`
  - `DocLineKind`・`DocLine`・`ReadTaskDoc` を足す（設計書 3.8）。`Lines` を使い、コードブロックの中の行は既知の種類として読まない。
  - テスト: 設計書 7.2 の表のテスト。サンプルの文書は `testdata/` に置く。
- [ ] **ステップ 3-2: `coverage` に SIDE とクロスチェックの数える記録を足す**
  - 対象: `internal/decide/review_records.go`
  - 引数に SIDE を足し、渡さないときは `heavy` とする（設計書 3.7.1）。`coverage` は `origin/main` の `_context.md` の役割の照合の形を読む。読めないときは失敗（`PARTIAL`）とする。
  - 数える記録（`run` の行と `no-target` の行）、SIDE ごとの役割の規則、広げた START の確かめ、記録の範囲の中の merge commit を「見た」とすることは、設計書 3.7.1・3.7.4 のとおりにする。
  - テスト: 設計書 7.1 の「`coverage`」の場合のうち、merge commit の分け方と取り込む前の記録を除くもの。SIDE ごとに、`run` の行と `no-target` の行（モデルあり・なし）を数えるかが変わることを確かめる。
- [ ] **ステップ 3-3: 記帳のコミットを足す**
  - 対象: `internal/decide/review_records.go`
  - 設計書 3.7.5 の条件（変えたファイル、PR が触れた文書、記帳の行、位置、含まないもの）で、記帳のコミットを「見た」とする。行の分類は `planmarker.ReadTaskDoc` を使う。
  - テスト: 設計書 7.1 の「記帳のコミット」の場合（承認、変更履歴の作成、`#未記入` の置き換え、含まない変更、PR が触れていない文書、途中に挟まった承認）。空のコミットや計画書のチェックボックスのコミットの層だけでは「見た」にならない入力で確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。
- [ ] **ステップ 3-4: 文書を合わせる**
  - 対象: `CLAUDE.md`、`docs/dev/conventions/package_reference.md`、`.claude/commands/_context.md`
  - `CLAUDE.md` の「Go Idioms」の `internal/planmarker` の例外の範囲を、タスク文書の Document Status の表と変更履歴に広げる（設計書 3.8）。「Key Design Patterns」の判定のツールの例外の範囲に、タスク文書の記帳の行の読み取りを足す。
  - `package_reference.md` の `internal/planmarker` の行に `DocLineKind`・`ReadTaskDoc` を足す。`_context.md` の「Harness model mapping」の、表を確かめるモードの一覧に `coverage` を足す（1.4 の決定 5）。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### PR-3 作成ポイント: coverage counts cross-check records and bookkeeping commits

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `feat(0151): coverage がクロスチェックの記録と記帳のコミットを「見た」に数える`

**レビュー観点**: SIDE の既定が `heavy` であることと役割の規則 / 記帳の行の範囲が設計書 3.7.5 より広くないか / マージした時点で作業中のブランチに当たる影響 / `planmarker` の日本語のリテラルと例外の範囲

**実装モデル要件**: high

**判定理由**: エスカレーションの関門（`coverage`）を変え、マージした時点で作業中のどのブランチにも当たる（パネルの条件の security-gate と migration）。軽いモデルでは、数える記録や記帳の行を広く読んで関門を緩める誤りが起きやすい

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: merge commit と `merge-gate`

merge の計算、`merge-reference`、`coverage` の merge commit の分け方、`merge-gate` を足す（設計書 3.7.3、3.7.4、3.7.6）。

- [ ] **ステップ 4-1: merge の計算を足す**
  - 対象: `internal/decide/`（merge の計算のファイル）、`.claude/commands/_lib/decide-launcher.sh`
  - `gitmerge` の拒む規則と設定で、`git merge-tree --write-tree -z` を一時的な object の格納先で走らせる（設計書 3.7.4）。結果の読み方は `mergepr` の `mergeTree` と同じにする。
  - `EXTRACT_PATHS` に `internal/gitmerge` を足し、`TestDecideLauncherOfflineAndStdlibOnly` と `TestCheckNonStandardExact` の依存の一覧を合わせる。
  - テスト: 設計書 7.1 の「merge の計算」の場合（拒む規則に当たる設定、リポジトリの object の格納先に書かないこと、linked worktree）。
- [ ] **ステップ 4-2: `merge-reference` を足す**
  - 対象: `internal/decide/review_records.go` ほか
  - 入力・求めるもの・読まないもの・出力は設計書 3.7.6 のとおり。照合する語と区切りは決定 12 のとおり。
  - テスト: 設計書 7.1 の「`merge-reference`」の場合。
- [ ] **ステップ 4-3: `coverage` で merge commit を分ける**
  - 対象: `internal/decide/review_records.go`
  - 確かめられないもの・問わないもの・問うものを設計書 3.7.4 のとおり分け、問わない merge commit を判定するコミットから外す。取り込む前の記録を、広げた START の確かめで数える。
  - テスト: 設計書 7.1 の「`coverage`」の場合のうち、問わない・問う・確かめられない merge commit と、取り込む前の記録。
- [ ] **ステップ 4-4: `merge-gate` を足す**
  - 対象: `internal/decide/review_records.go`
  - `coverage` と同じ判定の関数で、設計書 3.7.3 の出力（`SKIP`・`REVIEW`・`WHOLE`・`FAIL`）、自身の修正、見る対象の一覧、記録の START、上限、出力の順を実装する。
  - テスト: 設計書 7.1 の「`merge-gate`」の場合。
- [ ] **ステップ 4-5: 文書を合わせる**
  - 対象: 判定のツールの冒頭の注釈、`CLAUDE.md`、`.claude/commands/_context.md`
  - 冒頭の注釈の「writes no file」と「no attribute applies」を、設計書 3.7.4 のとおり書き直す。`CLAUDE.md` の判定のツールの例外の範囲に、PR の変えたファイルの内容の照合と merge の計算の tree の比較を足す（設計書 3.7.6）。`_context.md` の表を確かめるモードの一覧に `merge-gate` を足す。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。起動のスクリプトのテストが、`internal/gitmerge` を取り出してビルドできることを確かめる。

### PR-4 作成ポイント: merge-gate and merge-reference modes

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4 / 4-5

**推奨タイトル**: `feat(0151): decide に merge の計算と merge-reference・merge-gate のモードを足す`

**レビュー観点**: merge の計算がリポジトリに書かず外部の driver を起動しないこと / 問わない merge commit の条件が設計書 3.7.4 より広くないか / `merge-gate` の START と対象の一覧が `main` の変更を含まないこと / `WHOLE` に倒れる場合

**実装モデル要件**: high

**判定理由**: 一時的な object の格納先と `attr.tree` を使う merge の計算は前例のない設計で、関門を変える（パネルの条件の security-gate）。軽いモデルでは、git の設定の取り違えでリポジトリに書くか、merge commit を広く問わない誤りが起きやすい

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 5: ガードツールの新しいサブコマンド

`review-begin`・`review-check`・`review-push` を足し、プロトコル番号を上げる（設計書 3.9.1〜3.9.3、7.3）。

- [ ] **ステップ 5-1: 0152 の PR-2 が入っていることを確かめる**
  - `git fetch origin main` の後、`origin/main` の `internal/fixprguard` の基準値の版の接頭辞が、0152 の PR-2 の値（`v4`）であることを確かめる。違えば、何も変えずに止まり、人に尋ねる（1.4 の決定 2）。
- [ ] **ステップ 5-2: 基準値の種類と `review-begin` を足す**
  - 対象: `internal/fixprguard/`、`internal/fixprguard/construction_test.go`
  - `review-begin` の基準値に、`begin` の基準値と違う版の接頭辞を与え、解析した後は型の欄（零値は受け付けない種類）で区別する。新しい欄は `restrictedFields` に加える。
  - `review-begin` の順序、記録のファイルの名前、出力は設計書 3.9.1 のとおり。
- [ ] **ステップ 5-3: `review-check`・`review-push` を足す**
  - 対象: `internal/fixprguard/`、`cmd/fixprguard/main.go`
  - HEAD の規則 `headFollowsBaseline` と、push 先の確かめを設計書 3.9.2 のとおり足す。`specs` に 3 行を足す。各サブコマンドは、ほかの種類の基準値を入力の誤りとして拒む。0152 が `check` に足したテストのうち、比べ方が同じものは `review-check` のテストとして書く（1.4 の決定 2）。
  - テスト: 設計書 7.3 の場合（未コミットの変更、fork、push していないコミット、別の名前の記録のファイル、HEAD の規則の 0 個・32 個・33 個・merge commit・根のコミット、push 先の確かめ、基準値の種類の取り違えの両方向）。
- [ ] **ステップ 5-4: プロトコル番号を上げ、ガイドに新しいサブコマンドを書く**
  - 対象: `internal/fixprguard/types.go`、`.claude/commands/` と `docs/dev/guides/` の `--protocol`、`docs/dev/guides/fixprguard_guide.md`
  - プロトコル番号を `origin/main` の値 + 1 にし、コマンドの定義とガイドの `--protocol` をすべて同じ値にする。ガイドに 3 つのサブコマンドの節を足す。
  - `cmd/fixprguard/docs_test.go` の `TestGuideTable`・`TestDocumentedInvocationsParse`・`TestDocumentedProtocolMatches` と `cmd/fixprguard/main_test.go` を、新しい節と番号に合わせる。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### フェーズ 6: 手順

CLI の呼び出し元を 2 つにし、マージの前のクロスチェックを置く（設計書 3.1〜3.6）。手順の文の詳細は設計書の各節のとおりとし、ここでは変える節と確かめるものを挙げる。

- [ ] **ステップ 6-1: CLI の共有の手順を変える**
  - 対象: `.claude/commands/_lib/local-cli-review.md`
  - 手順 6 を 1 回の試行にし、Terms・呼び出し元の一覧・RECORD の表を設計書 3.1.1〜3.1.3 のとおりにする。修正の範囲の行を書く。GUARD・ROOT・出力 `HANDOFF` とその扱いを消す。「Triage rules」の冒頭の一覧に「Entry 5: merge gate」を足す。
- [ ] **ステップ 6-2: クロスチェックの共有の手順を変える**
  - 対象: `.claude/commands/_lib/cross-check-review.md`
  - 「The PR kind」に `standalone` の行を足す（設計書 3.5.1）。「Entry 5: merge gate」と「Launch alone」を足す（3.5.2、3.5.3）。
  - 「The standalone path」「The merge check」は CLI を呼ばず、修正を `Cross-check fixes:` の行で書く。「The merge check」の手順 1 は `main-reference` を `merge-reference` モードで得て、`git show --remerge-diff` に設計書 3.5.3 の設定を渡す。
  - 冒頭の説明、入口の表、「What the entries take and return」、「Entry 3: checkpoint」、「The handoff stop」、「Scope criteria」、「The prompt」、「Reading the record lines」を設計書 3.5.3・3.5.5 のとおりに直す。
- [ ] **ステップ 6-3: `/runplan` と Part B を変える**
  - 対象: `.claude/commands/runplan.md`、`.claude/commands/_lib/task-pr-handoff.md`
  - `runplan.md` の手順 4・4.5・7.7・7.8・5a・8 と「Before the PR」の B1・B3 を設計書 3.2 のとおりに直し、`LOCAL_REVIEW` を渡さない。手順 7 と手順 7.5 は、手順 7.7 を指す記述だけを変える（AC-04）。
  - Part B の入力 `LOCAL_REVIEW` を消し、手順 1・1.5・2.5・3 と「Continuing after the handoff」を設計書 3.3 のとおりに直す。
- [ ] **ステップ 6-4: `/fixpr` の Phase 4.5 を消す**
  - 対象: `.claude/commands/fixpr.md`
  - 「Phase 4.5」と、その止まり方の報告を消す。「Phase 4」は Phase 4.5 を指す記述だけを変える（AC-14）。Phase 4.5 を指すほかの記述を、マージの前のクロスチェックが見る形に直す（設計書 3.4）。
- [ ] **ステップ 6-5: `/runpr` を変える**
  - 対象: `.claude/commands/runpr.md`
  - 「Authorization」、手順 1（単独の変更）、手順 2（PR の種類）、手順 3（順序、マージの前のクロスチェック、守りと push、止まる場合、エスカレーションの判定の SIDE）、手順 4（要約の kind 13、マージの前のクロスチェックの行、戻し）を、設計書 3.6 のとおりに直す。「The recommendation」の写し方は変えない（AC-30）。
- [ ] **ステップ 6-6: ほかの手順の文書を合わせる**
  - 対象: `.claude/commands/crosscheck.md`、`_lib/harness-antigravity.md`、`_lib/pr-review-escalation.md`、`_lib/triage-pattern.md`、`_lib/simple-process.md`、`_context.md` の「Guard tool」の行、`_lib/decide-tool.md`
  - 設計書 2.2 の表と 3.10 のとおりに直す。`pr-review-escalation.md` は「Criteria」の基準 4 の関門の一覧に AC-31 の 4 つを足すだけで、ほかの基準は変えない（AC-30）。
- [ ] **ステップ 6-7: 文書のガードを合わせる**
  - 対象: `internal/devguard/fixpr_docs_test.go`、`internal/devguard/review_records_test.go`、`internal/devscripts/review_records_test.go`
  - 設計書 3.11 の表の文書のガードを、変えた後の呼び出しの形に合わせる。`TestReviewRecordsCallSite` に、`cli-attempts`（`runplan.md` の手順 7.7 と B1）、`cross-check-fixes` と `coverage`（Part B の手順 3）、`merge-gate` と SIDE を渡す `coverage`（`runpr.md` の手順 3）、`unreviewed`（`runpr.md` の手順 1）、`merge-reference`（「The merge check」）の呼び出しを足す。`TestRemovedCommandLiterals` に、`runpr.md` の「Entry 5: merge gate」を呼ぶ節が `git push` を使わないことを足す。

**完了条件:** グリーンゲートと `make doc-guard` が通る。

### フェーズ 7: 古いサブコマンドの削除と文書

- [ ] **ステップ 7-1: `check`・`push-review` を消す**
  - 対象: `internal/fixprguard/`、`cmd/fixprguard/`
  - 2 つのサブコマンドと、それだけが使うコード（`headFollowsPhase4` など）を消す（設計書 3.9.4）。
  - 2 つのサブコマンドだけを確かめるテストは、削除だけの commit で消し、`make coverage-compare` を走らせる。
- [ ] **ステップ 7-2: ガイドとレビュー体制のガイドを直す**
  - 対象: `docs/dev/guides/fixprguard_guide.md`、`docs/dev/guides/review_system.md`
  - `fixprguard_guide.md` から `check`・`push-review` の節を消し、Phase 4.5 の記述をマージの前のクロスチェックに直す。`TestGuideIgnoredCommands` が走らせる照合の手順を、`review-begin` の基準値の記録のファイルも選ぶ形にする（設計書 3.10）。
  - `review_system.md` の図 1.1〜1.4、表 2.3〜2.7、節 2.1・3.1・3.3・3.4・3.6、4 章を直す（AC-35、AC-37）。
- [ ] **ステップ 7-3: 止まったときの対処を書く**
  - 対象: `docs/dev/guides/fixprguard_guide.md` の止まったときの対処の章
  - 設計書 3.10 の 5 つの場合と、1.5 の I-01 の戻し方を書く。
- [ ] **ステップ 7-4: 規約・`CLAUDE.md`・用語集を直す**
  - 対象: `docs/dev/conventions/requirements_process.md`、`docs/dev/conventions/adr.md`、`CLAUDE.md`、`docs/translation_glossary.md`
  - 設計書 3.10 のとおりに直す（AC-37、AC-38）。`CLAUDE.md` は「Claude Commands」と「Tool Execution Safety」の `coderabbit review` の記述である。
- [ ] **ステップ 7-5: ADR と文書の食い違いを読む**
  - ADR-0013・ADR-0015・ADR-0042・ADR-0047・ADR-0050 の決定を読み、この PR の手順と食い違わないことを確かめる（AC-34）。食い違いがあれば、決定の変更として人に尋ねる。
- [ ] **ステップ 7-6: 一時的なスクリプトを書いて走らせる**
  - 対象: `docs/tasks/0151_local_cli_review_per_pr/_checks/section_diff.sh`
  - 7.2 のスクリプトを書き、各検査が少なくとも 1 つの壊し方で失敗することを確かめて、壊し方の記録を書く。PR を作る前に走らせ、実行の記録と出力を 7.1 の表の後に書く。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### PR-5 作成ポイント: guard tool, merge gate, and procedures

**対象ステップ**: 5-1 / 5-2 / 5-3 / 5-4 / 6-1 / 6-2 / 6-3 / 6-4 / 6-5 / 6-6 / 6-7 / 7-1 / 7-2 / 7-3 / 7-4 / 7-5 / 7-6

**推奨タイトル**: `feat(0151): ローカルの CLI レビューを PR ごとに 1 回にし、/runpr にマージの前のクロスチェックを置く`

**レビュー観点**: `review-begin` の基準値の種類と HEAD の規則 / マージの前のクロスチェックの守りと push の経路 / CLI の呼び出し元が 2 つに減ったこと / 文書と ADR の食い違い

**実装モデル要件**: high

**判定理由**: ガードツールの守りとプロトコル番号を変え、手順の関門を同時に変える（パネルの条件の security-gate と migration）。軽いモデルでは、守りの抜けた push の経路や、消し残した CLI の呼び出しを生みやすい

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   PR-1 → PR-4: `merge-gate` と `coverage` の merge の計算は、`internal/gitmerge` を使う。
-   PR-2 → PR-3: `coverage` は、PR-2 の記録の行の解析（`no-target` のモデルの欄）を使う。
-   PR-3 → PR-4: `merge-gate` は、`coverage` と同じ判定の関数を使う。
-   PR-4 と 0152 の PR-2 → PR-5: 手順が新しいモードを呼ぶ前に、ツールが `main` に入っている必要がある。PR-5 は `check` を消すので、0152 の PR-2 を先にする（1.4 の決定 2）。
-   PR-5 のマージの後: 利用者がガードツールを入れ直す（`docs/dev/conventions/dev_tools.md` の Rule 5）。作業中の PR のブランチは古い `--protocol` を書いているので、`/mergemain` で `main` を取り込むまで、`/fixpr`・`/runpr` がプロトコルの不一致で止まる（設計書 8 章の「移行の影響」）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 | `internal/gitmerge` の切り出し | low | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 | 記録の行、`cross-check` の規則 2・4、`cli-attempts`・`cross-check-fixes` | standard+high-review | auto |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 | `coverage` の SIDE、クロスチェックの記録、記帳のコミット | high | auto |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 / 4-5 | merge の計算、`merge-reference`、`merge-gate` | high | auto |
| PR-5 | 5-1〜5-4 / 6-1〜6-7 / 7-1〜7-6 | ガードツール、手順、文書 | high | auto |

### 3.3 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1（PR-1〜PR-2） | merge の設定の共有。PR を開く前の判定が、修正の範囲の行を読む |
| M2（PR-3〜PR-4） | エスカレーションの判定がクロスチェックの記録・記帳・取り込みの merge を扱い、`merge-gate` が対象を返す |
| M3（PR-5） | CLI が PR ごとに 1 回になり、`/runpr` がマージの前のクロスチェックを走らせる |

---

## 4. テスト戦略

### 4.1 単体テスト

-   **判定のツール:** `internal/decide` のテストと `internal/devscripts/review_records_test.go` に、今の作り方（`internal/devscripts/gitfixture_helpers_test.go`、`internal/decide/test_helpers.go`）で設計書 7.1 の場合を足す。各 PR は、その PR で足す規則の場合だけを足す。
-   **`internal/planmarker`・`internal/gitmerge`:** 設計書 7.2 のとおり。
-   **ガードツール:** `internal/fixprguard/review_test.go` の今の作り方で、設計書 7.3 の場合を足す。

各テストは、確かめる規則を外すと失敗することを確かめ、commit メッセージに書く。

### 4.2 結合テスト

-   **起動のスクリプト:** `internal/devscripts/decide_launcher_test.go` が、`internal/gitmerge` を取り出してビルドした判定のツールを起動する（PR-4）。
-   **ガードツール:** `cmd/fixprguard/main_test.go` が、`specs` の新しいサブコマンドを本物の git のリポジトリで走らせる（PR-5）。

### 4.3 文書のガードのテスト

設計書 3.11 の表のテストを、変えた後の呼び出しの形と値に合わせる（ステップ 6-7、5-4、7-2）。新しい文書の値（サブコマンド、プロトコル番号、記録の行の接頭辞、判定のツールの呼び出しの形）は、今のガードの作り方で確かめる。文の意味は確かめない（1.4 の決定 9）。

### 4.4 テストの削除

PR-1（`mergepr` から移したテスト）と PR-5（`check`・`push-review` のテスト）でテストを消す。どちらも削除だけの commit にし、`make coverage-compare BASE=<親の commit>` の結果を commit メッセージと PR の説明に残す（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。

### 4.5 互換性

-   **すでにブランチにある記録:** 2 回の試行の記録とフェーズグループごとの記録は、今と同じく読める（要件書 4.4）。PR-2・PR-3 のテストに、今の形の行が今と同じく読めることを確かめる場合を含める。
-   **古い手順のブランチ:** SIDE を渡さない `coverage` の呼び出しを、重い側として判定することを PR-3 のテストで確かめる（AC-40）。

---

## 5. リスク管理

| リスク | 影響 | 対策 |
|---|---|---|
| PR-3 の `coverage` の変更が、マージした時点で作業中のブランチの推奨を変える | PR レビューの推奨が増えるか減る | SIDE の既定を重い側にし（AC-40）、関門を緩めない側に倒す。PR の説明に移行の影響を書く |
| `_context.md` の表が壊れた `main` で、`coverage` がどの PR でも失敗する | どの PR でも PR レビューが勧められる | 今も `cross-check` が同じ表で止まるので、新しい依存ではない（設計書 8 章） |
| PR-5 の実装中に、`/runplan` のセッションが書き換えている手順の文書を読む | 古い手順と新しい手順が混ざる | 判定のツールは PR-4 までで両方の形を受ける。どちらの形で進んでも、CLI は多くても 1 回である（`cli-attempts` が試行の記録を見る） |
| PR-5 のマージの後、作業中の PR がプロトコルの不一致で止まる | `/fixpr`・`/runpr` が進まない | 3.1 の順序（ガードツールの入れ直し、`/mergemain` での取り込み）を PR の説明に書く |
| 0152 との衝突 | `fixprguard` と `cross-check-review.md` の衝突 | PR-5 は 0152 の PR-2 の後に始める（ステップ 5-1）。文書の衝突は `/mergemain` で解く |
| PR-5 が大きい | レビューの量が多い | フェーズ 5〜7 に分け、各フェーズグループでコードのレビューとテストのレビューを走らせる。設計書 8 章が、ガードツールと手順と文書を同じ PR に入れると決めている |

---

## 6. 実装チェックリスト

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3）
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5）
- [ ] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4）
- [ ] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4 / 4-5）
- [ ] PR-5 マージ済み（対象ステップ: 5-1〜5-4 / 6-1〜6-7 / 7-1〜7-6）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

`test` は `make test` が走らせるテスト、`static` は `make doc-guard` が走らせる文書のガード、`diff` は 7.2 のスクリプト、`manual` は PR のレビューで読むことを表す。新しいテストのファイルは、`/runplan` が PR を作る前に `path::TestName` に直す（1.2）。

| AC | 種別 | 検証の対象と方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `static`、`manual` | `internal/devguard/review_records_test.go::TestReviewRecordsCallSite`（`cli-attempts` の呼び出しが `runplan.md` の手順 7.7 と B1 にある）。最後でないフェーズグループで CLI を呼ばない文は PR のレビューで読む | 6-3、6-7 |
| AC-02 | `test`、`static`、`manual` | `cli-attempts` のテスト（`internal/decide`・`internal/devscripts/review_records_test.go`）。`TestReviewRecordsCallSite`（手順 7.7）。範囲と並行のクロスチェックの文は PR のレビューで読む | 2-3、6-3、6-7 |
| AC-03 | `test` | `internal/devscripts/review_records_test.go` の `coverage` の場合: ブランチ全体の `Local CLI reviewed:` の行が、記録のない前のフェーズグループのコミットを「見た」とする | 3-2 |
| AC-04 | `diff` | `_checks/section_diff.sh` の `runplan` の検査（7.2）。出力を読み、手順 7・7.5 の差分が手順 7.7 を指す記述に限ることを確かめる | 6-3、7-6 |
| AC-05 | `manual` | `local-cli-review.md` の手順 6 の文を PR のレビューで読む（1.4 の決定 9） | 6-1 |
| AC-06 | `manual` | `local-cli-review.md` の手順 6 の失敗の扱いの文を PR のレビューで読む | 6-1 |
| AC-07 | `test`、`static`、`manual` | `cross-check-fixes` のテスト。`TestReviewRecordsCallSite`（Part B の手順 3 の `unreviewed`・`cross-check-fixes`・`coverage`、`runpr.md` の手順 1 の `unreviewed`）。説明に書く文は PR のレビューで読む | 2-4、6-3、6-5、6-7 |
| AC-08 | `static`、`manual` | `TestReviewRecordsCallSite`（Part B の手順 2.5 の行を除き、手順 7.7 と B1 の `cli-attempts` を足す）。B1 が `not run` を拾い直さない文は PR のレビューで読む | 6-3、6-7 |
| AC-09 | `test`、`manual` | `coverage` のテスト（タスク文書の PR のクロスチェックの `run`・`no-target` の記録を数える）と、`cross-check` の規則 2 のテスト（`Cross-check fixes:` の行）。Part B が CLI を呼ばない文と引き継ぎの文は PR のレビューで読む | 2-2、3-2、6-2、6-3 |
| AC-10 | `manual` | `runpr.md` の手順 1 の文を PR のレビューで読む | 6-5 |
| AC-11 | `manual` | 「The standalone path」「The merge check」と `crosscheck.md` の文を PR のレビューで読む | 6-2、6-6 |
| AC-12 | `manual` | `runpr.md` の手順 4 の戻しと `simple-process.md` の文を PR のレビューで読む | 6-5、6-6 |
| AC-39 | `test` | `cross-check` の規則 2・4 のテスト（`internal/devscripts/review_records_test.go`） | 2-2 |
| AC-13 | `static`、`manual` | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（`fixpr.md` に `check`・`push-review` の呼び出しがない一覧）。Phase 4.5 を消した文は PR のレビューで読む | 6-4、6-7 |
| AC-14 | `diff` | `_checks/section_diff.sh` の `fixpr` の検査（7.2）。出力を読み、Phase 4 の差分が Phase 4.5 を指す記述に限ることを確かめる | 6-4、7-6 |
| AC-15 | `test`、`static`、`manual` | `merge-gate` のテスト（`SKIP none`・`SKIP own-fixes`・`REVIEW`）。`TestReviewRecordsCallSite`（`runpr.md` の手順 3 の `merge-gate`）。PR レビューの待ち・`MERGE_GATE_DONE`・エスカレーションの判定より前に走ることは PR のレビューで読む | 4-4、6-5、6-7 |
| AC-16 | `test`、`manual` | `merge-gate` のテスト（START・form・対象の行・`WHOLE`）と `merge-reference` のテスト。「Entry 5: merge gate」が差分を渡す文は PR のレビューで読む | 4-2、4-4、6-2 |
| AC-17 | `test`、`manual` | `internal/devscripts/review_records_test.go` の「The PR kind」の表を読むテスト（`standalone` の行の SIDE）。`runpr.md` の手順 2 の求め方は PR のレビューで読む | 6-2、6-5、6-7 |
| AC-18 | `manual` | 「Entry 5: merge gate」のトリアージの文を PR のレビューで読む | 6-2 |
| AC-19 | `test`、`static`、`manual` | `internal/fixprguard/review_test.go` と `cmd/fixprguard/main_test.go` の `review-begin`・`review-check`・`review-push` のテスト。`TestFixprguardCallSites`（`runpr.md` の 3 つの呼び出し）と `TestRemovedCommandLiterals`（マージの前のクロスチェックの節に `git push` がない）。git の起動の前に GUARD を走らせる文は PR のレビューで読む | 5-2、5-3、6-5、6-7 |
| AC-20 | `manual` | `runpr.md` の手順 3 の順序の文を PR のレビューで読む | 6-5 |
| AC-21 | `manual` | 「Entry 5: merge gate」と `runpr.md` の手順 3 の `not run` の文を PR のレビューで読む | 6-2、6-5 |
| AC-22 | `manual` | `runpr.md` の手順 4 の要約の文を PR のレビューで読む | 6-5 |
| AC-23 | `test`、`manual` | `merge-gate` の失敗のテスト（`FAIL` と終了コード 1）。`runpr.md` の手順 3 の扱いと要約の文は PR のレビューで読む | 4-4、6-5 |
| AC-24 | `test` | `coverage` のテスト（クロスチェックの記録、`no-target` の記録、記帳のコミット）と `internal/planmarker` の `ReadTaskDoc` のテスト | 3-1、3-2、3-3 |
| AC-25 | `test` | `coverage` のテスト（理由が `no-target` 以外の `not run` の記録を数えない） | 3-2 |
| AC-26 | `test` | `coverage` のテスト（記録の形、範囲の確かめ、SIDE ごとの役割、モデルのない `no-target` の行） | 3-2 |
| AC-27 | `test` | `coverage` と `merge-gate` のテスト（`Merge gate fixes:` の範囲を「見た」としない） | 3-2、4-4 |
| AC-28 | `test` | `coverage` と `merge-gate` のテスト（問わない・問う・確かめられない merge commit、取り込む前の記録）と `internal/gitmerge` のテスト | 1-1、4-1、4-3、4-4 |
| AC-29 | `test` | `coverage` のテスト（CLI の `not run` の範囲が、クロスチェックの `run` の記録の範囲に入る） | 3-2 |
| AC-30 | `diff`、`manual` | `_checks/section_diff.sh` の `escalation` と `recommendation` の検査（7.2）。出力を読み、基準の差分が基準 4 の一覧への追加に限り、推奨への写し方に差分がないことを確かめる | 6-5、6-6、7-6 |
| AC-31 | `manual` | `pr-review-escalation.md` の関門の一覧と ADR-0013 の信頼の境界の一覧を PR のレビューで読む | 6-6、7-5 |
| AC-40 | `test` | `coverage` のテスト（SIDE を渡さないときに重い側の記録だけを数える）と `merge-gate` のテスト（SIDE の `heavy`） | 3-2、4-4 |
| AC-32 | `manual` | 「Entry 5: merge gate」の起動できないハーネスの文と `runpr.md` の手順 3 の文を PR のレビューで読む | 6-2、6-5 |
| AC-33 | `manual` | `runpr.md` の手順 4 の要約の文を PR のレビューで読む | 6-5 |
| AC-34 | `manual` | 5 つの ADR の決定を PR のレビューで読む（ステップ 7-5） | 7-5 |
| AC-35 | `manual` | `review_system.md` の図・表・節を PR のレビューで読む | 7-2 |
| AC-36 | `static`、`manual` | `TestReviewRecordsCallSite` と `internal/devguard/fixpr_docs_test.go::TestLocalReviewGuard`（GUARD が「Entry 5: merge gate」に移ったこと）。呼び出し元の一覧と RECORD の表の文は PR のレビューで読む | 6-1、6-2、6-3、6-7 |
| AC-37 | `static`、`manual` | `cmd/fixprguard/docs_test.go::TestGuideTable`・`TestDocumentedInvocationsParse`・`TestDocumentedProtocolMatches`（ガイドのサブコマンドと番号）。`CLAUDE.md`・ガイド・`_context.md`・`simple-process.md`・`task-pr-handoff.md` の文は PR のレビューで読む | 5-4、6-3、6-6、7-2、7-4 |
| AC-38 | `manual` | 翻訳の用語集の 5 行を PR のレビューで読む | 7-4 |

### 7.2 一時的なスクリプト

**スクリプト:** `docs/tasks/0151_local_cli_review_per_pr/_checks/section_diff.sh`

-   **目的:** マージベースと PR の commit から、文書の決まった節を取り出し、その差分を出す。AC-04・AC-14・AC-30 を確かめる。
-   **検査:**
    -   `runplan`: `.claude/commands/runplan.md` の手順 7 と手順 7.5 の節
    -   `fixpr`: `.claude/commands/fixpr.md` の「Phase 4」の節
    -   `escalation`: `.claude/commands/_lib/pr-review-escalation.md` の「Criteria」の節
    -   `recommendation`: `.claude/commands/runpr.md` の「The recommendation」の項
    -   どの検査も、少なくとも 1 つの壊し方で失敗することを確かめる。節が見つからないときは、差分を出さずに失敗する。
-   **予定の実行:** PR-5 を作る前に `/runplan` が走らせる。PR のレビューの修正で 4 つの文書のどれかが変わったときは、変えた人が走らせ直す。
-   **テスト:** commit しない。
-   **壊し方の記録:**（`/runplan` が書く）
-   **実行の記録:**（`/runplan` が書く。出力と 2 つの commit ID を含める）

---

## 8. 完了基準

-   **機能:** 要件書の AC-01〜AC-40 が、7.1 の表の検証で確かめられている。
-   **品質:** 各 PR でグリーンゲート、`make deadcode`、`make doc-guard` が通る。テストを消した commit は `make coverage-compare` が `PASS` である。
-   **セキュリティ:** マージの前のクロスチェックの修正と記録の commit を、ガードツールの `review-push` だけが push する（AC-19）。判定のツールの merge の計算は、リポジトリに書かず、設定された外部の driver を起動しない（設計書 5.2）。
-   **文書:** ガイド・規約・`CLAUDE.md`・用語集が、変えた後の形を述べる（AC-34〜AC-38）。

---

## 9. 次のステップ

-   PR-5 のマージの後、利用者がガードツールを `main` から入れ直す（`make install-fixprguard`）。作業中の PR は、`/mergemain` で `main` を取り込む。
-   タスクの最後の PR のマージの後、issue #1288 を閉じるかを人が決める。
