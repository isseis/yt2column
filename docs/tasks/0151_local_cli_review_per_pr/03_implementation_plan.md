# 実装計画書：ローカルの CLI レビューを PR ごとに 1 回にまとめ、PR を作成した後の修正をマージの前のクロスチェックで見る

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-04 |
| Review date | 2026-12-04 |
| Reviewer | isseis |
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

-   **ツールと手順の順序:** PR-5 は PR-4 が `main` に入った後に始める。判定のツールは `origin/main` からビルドするので、手順が新しいモードを呼ぶ前に、PR-1〜PR-4 が `main` に入っている必要がある（設計書 8 章、`docs/dev/conventions/dev_tools.md` の Rule 4）。PR-1〜PR-4 の間も、PR-3 の `coverage` は Part B の手順 2.5 の結果を変えうる（5 章の表）。
-   **0152 との順序:** PR-5 は、0152 の PR-2（`fixprguard` の基準値を `v4` にする PR）が `main` に入った後に始める（1.4 の決定 2）。
-   **設計の詳細は設計書を参照する:** 型・関数の形、出力の形、記録の行の形、止まる場合は設計書のとおりとし、本書では繰り返さない。名前は設計書の例を使うが、実装で変えてよい。名前を変えたときは、本書の該当箇所も同じ commit で直す。
-   **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは、`internal/planmarker` の例外（`CLAUDE.md` の「Go Idioms」。PR-3 で範囲を広げる）の中のタスク文書の文と一致させるものだけである。
-   **テストの名前:** 7.1 の表の検証の列のうち、新しいテストはファイルで書いてある。`/runplan` は、各 PR を作る前に、その PR の行を `path::TestName` の形に直す。
-   **プロトコル番号:** ガードツールのプロトコル番号は、PR-5 の実装のときの `origin/main` の値 + 1 にする（`CLAUDE.md` の「Protocol numbers」）。本書には数を書かない。

### 1.3 既存コード調査結果（基準コミット `7fd6efa3`）

`origin/main`（`7fd6efa3869b81c5b0571fe02b41a7844c2968a0`）で確かめた。その後に `main` に入った 0143（#1314）と 0146（#1292）のうち、本タスクに関わる変更は `d66d2657` で確かめた（下の「0146 の `long-run`」）。設計書が行番号を確かめた `a03b0411` から、`internal/decide`・`internal/fixprguard`・`internal/mergepr`・`internal/planmarker`・`internal/devguard`・`internal/devscripts`・`cmd/fixprguard` には差分がない（`git diff --stat a03b0411 7fd6efa3` で確かめた）。そのため、設計書の Go のソースの `file:line` はそのまま使える。コマンドの定義とガイドは、その後に 0149・0150・0154 の PR で変わったので、本書は行番号でなく節の名前で指す。

-   **`/mkplan2`:** 0150（#1318）で廃止され、`.claude/commands/mkplan2.md` はもうない（[ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md)）。要件書の AC-09・AC-17 の `/mkplan2` について、本タスクで変えるものはない。
-   **ADR:** ADR-0013・ADR-0015・ADR-0050 は、設計の PR（#1309）で設計書の決定を記録済みである（ADR-0013 の決定 3・4、ADR-0015 の決定 2・3、ADR-0050 の決定 8・9 と決定 4・7 の「止まる位置と印」「手順の置き場所」）。ADR-0042・ADR-0047 は要件定義の PR で更新済みである。本タスクの実装は ADR の決定を変えず（この計画の PR の ADR-0055 を除く。1.4 の決定 10）、#1288 を挙げる食い違いの記述は、その食い違いを直す PR で消すか書き直す。PR-5 で AC-34 のとおり食い違いがないことを読む。
-   **判定のツール（`internal/decide/review_records.go`）:**
    -   モードの分岐は `evalReviewRecords`（`:375`）、失敗の出力は `rrFailOut`（`:347`）にある。`coverage` は `rrCoverage`（`:402`）で、引数は 2〜3 個（`coverageMinArgs`・`coverageMaxArgs`、`:298`・`:299`）、`_context.md` を読まない。`cross-check` の SIDE の解析は `parseSide`（`:482`）で、SIDE を渡さないときは `light` になる。
    -   「見た」の判定は `judgeSeen`（`:778`）と `seenCommits`（`:828`）、空のコミットは `emptyCommit`（`:873`）、計画書のチェックボックスだけのコミットは `planMarked`（`:1033`）と `linesMarked`（`:1047`）が決める。
    -   記録の行の解析は `parseSeenLine`（`:1792`）・`parseLocalNotRunLine`（`:1805`）・`parseCrossCheckRecord`（`:1818`）・`parseMergeCheckRecord`（`:1848`）で、`not run` の末尾は `notRunTail`（`:1784`）が読む。`notRunTail` は `)` か `; <cost>)` しか受けないので、`model <model-id>` の欄のある `no-target` の行は、今はどのモードでも無視される。`parseLocalNotRunLine` は括弧の中を問わない。
    -   規則 2 は `fixesOfRecord`（`:1384`）、規則 4 は `mergeFixes`（`:1513`）が読む。役割の照合の形は `loadHarnessPatterns`（`:1214`）が `origin/main` の `_context.md` から読み、`runRecordAccepted`（`:1296`）で照合する。
    -   記録の行の接頭辞は `:325`〜`:344` の変数にまとまっている。冒頭の注釈（`:1`〜`:279`）が各モードの契約である。
-   **`internal/planmarker`:** `Lines`（`planmarker.go:98`）が、コードブロックの内外を区別して文書を行に分ける。`ReadTaskDoc`（設計書 3.8）は、これを使って Document Status の表と変更履歴の行を分類できる。今の日本語のリテラルは計画書の文に限る（`CLAUDE.md` の「Go Idioms」）。
-   **`internal/mergepr`:** merge の設定は `mergeConfig`（`mergemain.go:104`）、名前の変更の上限は `renameConfig`（`:89`）と `renameLimit`、拒む規則は `Mergemain` のメソッド `checkMergeDrivers`（`mergemain.go:955`）と `checkDriverConfig`（`:1002`）で、`m.git` と `stopError` を使う。拒む規則は `changedOnBothSides`（`:1030`）・`mergeAttributes`（`:1078`）・`renamedPaths`（`:1112`）・`splitNUL`（`:823`）を使い、`mergeAttributes` と `renamedPaths` は `classifyConflicts`（`:864`）も使う。`git merge-tree` の結果の読み方は `mergeTree`（`mergemain_restore.go:169`）にある。拒む規則は `TestMergemainRefusesOtherMergeDrivers`（`mergemain_test.go:1090`）が `Mergemain` を通して確かめる。`mergeConfig` には `merge.renormalize` がない。`gitmerge` に移すと、拒む規則は `Mergemain` に依らない関数になり、`mergepr` は結果を `stopError` に包む。設定に `merge.renormalize=false` を足すと、`mergepr` も同じ設定を使うようになる（設計書 3.7.4）。`mergepr` のプロトコル番号（`mergepr.go:64`）は、引数と出力の契約が変わらないので上げない。
-   **起動のスクリプト:** `.claude/commands/_lib/decide-launcher.sh` の `EXTRACT_PATHS`（`:49`〜`:58`）には `internal/gitmerge` がない。`internal/devscripts/decide_launcher_test.go::TestDecideLauncherOfflineAndStdlibOnly`（`:270`）と `internal/godepstest/godepstest_test.go::TestCheckNonStandardExact`（`:120`）が、`decide` の依存と照合する。0152 の PR-3 も `EXTRACT_PATHS` に `internal/gitstate` を足す。
-   **ガードツール:**
    -   プロトコル番号は `internal/fixprguard/types.go:21` にある。サブコマンドの表は `cmd/fixprguard/main.go` の `specs`（`:119`）で、`check`・`push-review` は `cmdCheck`・`cmdPushReview`（`:68`・`:69`）である。
    -   `check`・`push-review` の本体は `CheckReviewState`（`worktree.go:606`）と `PushReviewed`（`worktree.go:668`）で、HEAD の規則 `headFollowsPhase4` と上限 `maxReviewCommits`（`gitstate.go:845`・`:865`）を使う。
    -   基準値の版の接頭辞は `baselineVersion`（`gitstate.go:32`）で、`ParseBaseline`（`gitstate.go:107`）が版と欄の数で拒む。0152 の PR-2 は、これを `v4` にする。
    -   `Baseline` は、`internal/fixprguard/construction_test.go` の `restrictedConstructors` が、`newBaseline` だけが作れる型として固定している。基準値の種類の欄を足すときは、同じガードの `restrictedFields` に欄を足し、`Baseline` を `restrictedFieldOwners`（`:77`）に足す。設計書は基準値の種類を型で分けるので、パッケージの中でほかの組み立ての経路が開かないよう、このガードで閉じる。
    -   `check`・`push-review` の呼び出し元は、`.claude/commands/fixpr.md` の「Phase 4.5」だけである（`internal/devguard/fixpr_docs_test.go:260`・`:261`）。
-   **0152 との重なり:** 0152 の PR-1（#1320、開いている）は `fixprguard` の git の状態の読み取りを `internal/gitstate` に移す。0152 の PR-2 は基準値を `v4` にし、`check` が `info` の変化で止まるテストを足す。0152 の PR-4 は、`cross-check-review.md` の「The state check」と `_lib/decide-tool.md` を書き換える。0151 の PR-5 は、`check` を消し、同じ 2 つの文書を変える。
-   **文書のガード:** 設計書 3.11 の表のテストは、どれも `7fd6efa3` にある。`TestReviewRecordsCallSite`（`internal/devguard/review_records_test.go:120`）は、Part B の手順 2.5 の `coverage` の呼び出しを 1 行として持つ（`:126`）。`TestRecordLinePrefixesDistinct`（`:146`）は、`local-cli-review.md` の手順 7 の表と `cross-check-review.md` の「Record lines」の表の接頭辞を読む。`internal/devscripts/review_records_test.go::TestCrossCheckKindTable`（`:2575`）は「The PR kind」の表を読み、役割が `_context.md` にあることと、SIDE を `cross-check` が受けることだけを確かめる。`TestReviewRecordsUnreviewed`（`:1178`）は `coverageCases()`（`:384`）と `unreviewedOverrides`（`:1117`）を共有する。`checkDecideCallSite`（`internal/devguard/review_records_test.go:352`）は、節の中の最初の書き出しだけを見る。
-   **手順の文書:** `remerge-diff` を呼ぶのは、`cross-check-review.md` の「The merge check」の手順 1 と、`_lib/harness-antigravity.md` の Antigravity の書き出しである。
-   **0146 の `long-run`:** 0146 は `local-cli-review.md` に入力 `LONG_RUN_CAP` を足した。渡すのは `fixpr.md` の Phase 4.5 だけで、`_lib/harness.md` の「The `long-run` contract」と `docs/dev/guides/chief_guide.md` の `/fixpr` の長いコマンドの項が、Phase 4.5 のコマンドを用途に挙げる（`git grep -n "Phase 4\.5\|LONG_RUN_CAP" d66d2657` で確かめた）。`fixpr.md` と `local-cli-review.md` の節の名前は変わっていない。
-   **一時的なスクリプトの規則:** `requirements_process.md` §4 の「Temporary scripts (`_checks/`)」の (b) の規則は、本書に当てはまる（本書の承認は、その規則が `main` に入った後である）。

### 1.4 計画の際に決めたこと（2026-12-04）

1.  **ツールの PR の分け方（人に尋ねて決めた）:** 設計書 8 章の 1 を、1.2 の表の PR-1〜PR-4 に分ける。ガードツール・手順・文書は、設計書 8 章のとおり PR-5 の 1 つにまとめる。
    -   **理由:** PR-3 の `coverage` の変更は、マージした時点で作業中のどのブランチの関門も変える（設計書 8 章の「移行の影響」）。merge commit の扱い（PR-4）と分けると、それぞれの規則の変更を詳しくレビューできる。PR-1 は移動と `merge.renormalize=false` の追加に限り、PR-4 の差分を新しい規則だけにする。
    -   人の答え: 4 つの PR に分ける（推奨案）。
    -   **ADR:** なし。PR の分け方はこのタスクの中で閉じる。
2.  **0152 との順序（人に尋ねて決めた）:** PR-5 は、0152 の PR-2 が `main` に入った後に始める。PR-5 の最初のステップでそれを確かめ、入っていなければ止まって人に尋ねる。0152 が足す `check` のテストのうち、`review-check` でも同じ規則が当たるものは、PR-5 で `review-check` のテストとして移す。
    -   **理由:** 0152 の PR-2 は、PR-5 が消す `check` にテストを足す。PR-5 が先に入ると、0152 の PR-2 は消えたサブコマンドにテストを足すことになる。確かめは `/runplan` の中で行うので、PR-5 の自動送信を止めない。
    -   人の答え: 0152 の PR-2 を先にする（推奨案）。
    -   **ADR:** なし。
3.  **I-01 の戻し方（人に尋ねて決めた）:** 申し送りの「方針の候補」のとおり、ガイドの止まったときの対処に書く（1.5）。
    -   人の答え: 候補どおり（推奨案）。
    -   **ADR:** なし。ガイドの手順で、設計書 3.10 の範囲の中である。
4.  **記録の行の文を、ツールと同じ PR-2 で変える（人に尋ねて決めた）:** 設計書 8 章のとおり、新しい行（`no-target` の行のモデルの欄、`Cross-check fixes:`・`Merge gate fixes:`、試行の開始の行と理由が `fixes after the attempt` の行）を、読むツールと同じ PR-2 で「Record lines」と `local-cli-review.md` の手順 7 の表に足す。各行を書く手順の欄は、PR-5 で入る書き手を指す。merge-gate の印は、読むツールの入る PR-4 で足す。書く手順（各入口、手順 6、呼び出し元）は PR-5 で変える。
    -   **理由:** 判定のツールの冒頭の注釈は、記録の行の形の正本を文書の表とする（`internal/decide/review_records.go:255`〜`:275` の「Where the rules are defined」）。ツールと正本が食い違う期間を作らない。`no-target` の行には今も書く手順があるので、「What the entries take and return」も同じ PR で変える。
    -   **検討した案:** 書く手順のない行を PR-5 まで表に足さない案。今の手順（CLI を呼ぶ「The standalone path」など）と表は食い違わないが、その間「The validity decision」が表にない行を名指しし、設計書 8 章とも違う。
    -   人の答え: 設計書どおり PR-2（推奨案）。
    -   **ADR:** なし。
5.  **`_context.md` の「Harness model mapping」の、表を確かめるモードの一覧:** `coverage` を PR-3 で、`merge-gate` を PR-4 で足す。表を読むようになるモードと同じ PR で直す。`_lib/decide-tool.md` の `review-records` の説明は、手順の使い方を述べるので PR-5 で直す。
    -   **ADR:** なし。
6.  **`CLAUDE.md` の例外の範囲を、コードと同じ PR で直す:** `mergepr` の取り込みの例外に `internal/gitmerge` を足すのは PR-1、`internal/planmarker` の「Go Idioms」の例外と判定のツールの例外（記帳の行の読み取り）は PR-3、判定のツールの例外（PR の変えたファイルの内容の照合と merge の計算の tree の比較）は PR-4 で直す。「Claude Commands」と「Tool Execution Safety」は PR-5 で直す。
    -   **理由:** 例外の範囲は、その内容を読むコードと同じ PR で変えないと、レビューする人が範囲とコードを突き合わせられない。
    -   **ADR:** なし。`CLAUDE.md` の規則の範囲の書き足しである。
7.  **`check`・`push-review` を消す commit を、手順の変更の後に置く:** PR-5 では、ガードツールに新しいサブコマンドを足し（フェーズ 5）、手順を書き換えて `fixpr.md` の Phase 4.5 を消し（フェーズ 6）、その後に `check`・`push-review` とそのテストを消す（フェーズ 7）。
    -   **理由:** 先に消すと、Phase 4.5 を読む文書のガード（`TestFixprguardCallSites` など）が通らない。設計書 8 章の優先順位 2〜5 は同じ PR に入るので、この並べ替えは PR の中の commit の順序だけを変え、設計書の決定を変えない。削除の commit の作り方は 4.4 のとおりである。
    -   **ADR:** なし。
8.  **AC-04・AC-14・AC-30 の `diff` の確かめは、1 つのスクリプトにする:** `_checks/section_diff.sh`（7.2）が、3 つの文書の決まった節を、マージベースと PR の commit から取り出して比べる。
    -   **理由:** どの AC も、ファイルの一部の節の差分を問う。差分の記録の読み取り（決まったコマンド）はファイルの単位でしか比べられず、`runplan.md`・`fixpr.md`・`runpr.md` のファイルの差分は大きいので、読む量が節の差分の量に見合わない。
    -   **ADR:** なし。
9.  **手順の文書の振る舞いを述べる AC の検証:** コマンドの定義は、エージェントが従う文である。値や構造（判定のツールの呼び出しの形、ガードツールの呼び出し、記録の行の形、CLI の共有の手順を呼ぶ節の集まり、節の差分）があるものは、文書のガードか `_checks/` で確かめる。CLI の共有の手順を呼ぶ節の集まりは、新しいガード `TestLocalCLIReviewCallers`（ステップ 6-7）が、手順が宣言する呼び出しの形で集め、呼び出し元の一覧と RECORD の表に照らす。指示の文の中身（試行の回数、手順の順序、要約に書くこと）は、PR のレビューで読む（`manual`）。
    -   **理由:** 文の意味を語で照合するテストは、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」が禁じる。呼び出し元の集まりは AC-08〜AC-13・AC-36 が定める構造なので、ガードで確かめられる。今の文書には宣言の形でない呼び出し（`_lib/task-pr-handoff.md` の手順 2.5 の「Run `_lib/local-cli-review.md` once」）もあるので、ガードは、手順を名指す節を宣言の形かどうかによらず集め、名指しの直前と直後の形で、参照・宣言の形の呼び出し・宣言の形でない呼び出しに分け、最後のものを失敗とする（ステップ 6-7）。説明の文や表のセルの中の名指しは参照として許す。今の文書にそうした名指しが多く（`runpr.md:9`、`_lib/triage-pattern.md:7` など）、節の参照の形だけを許すと、正当な名指しで失敗するためである。
    -   **ADR:** なし。
10. **マージの前のクロスチェックの長いコマンドを `long-run` で走らせる（人に尋ねて決めた）:** 「Entry 5: merge gate」の build checks と `git commit` を、CAP 30 分の `long-run` で走らせる。`local-cli-review.md` の入力 `LONG_RUN_CAP` は消す（ステップ 6-1）。`_lib/harness.md` の「The `long-run` contract」の用途と CAP の行、各アダプタの「11. long-run」の CAP 30 分の記述、Antigravity の昇格の表を、Phase 4.5 から Entry 5 に移し、CodeRabbit CLI の `long-run` を除く（ステップ 6-4、6-6）。`long-run` が `capped` か `interrupted` で終わったときに止まる規則は、`LONG_RUN_CAP` とともに消さず、Entry 5 に移す（ステップ 6-2）。止める操作が失敗した `capped` ではコマンドがまだ動いているかもしれず、ほかの `capped` と `interrupted` でも、`git commit` が commit を作ったか（`.claude/commands/fixpr.md` の Phase 4.5 の「may or may not have made a commit」）や build checks が通ったかが分からない。設計書 3.5.2 は build checks と commit の失敗の扱いを定めていないので、そのまま記録のコミットと `review-push` に進むと、ステージした修正が記録のコミットに混ざるか、通ったか分からない修正を push しうる。AC-21 の「止めない」はワーカーが走れないときのことである。
    -   **理由:** 0146（#1292）が長いコマンドを `long-run` にした理由（ハーネスの制限時間で止まる）は、Entry 5 の build checks と commit にも当たる。`LONG_RUN_CAP` を渡すのは Phase 4.5 だけで（1.3）、Phase 4.5 を消すと渡すところがなくなる。Entry 5 は CLI を走らせない。
    -   **検討した案:** Entry 5 を `/runpr` のほかの手順と同じく `shell-run` で走らせ、CAP 30 分の用途をすべて消す案。0146 の決定の一部を戻すことになる。
    -   人の答え: Entry 5 も `long-run`（推奨案）。
    -   **ADR:** [ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 4 を、この PR で更新した（`.git` が作業ツリーの中にあるセッションで CodeRabbit CLI の `long-run` だけを最初から昇格する例外を消す）。手順は PR-5 まで今のままなので、決定 4 に食い違いの記述（#1288）を置き、PR-5 のステップ 7-5 で消す。0146 の変更は設計書の承認の後に `main` に入ったので、設計書 2.2 の表にない `_lib/harness.md`・各アダプタ・`chief_guide.md` も PR-5 で直す。
11. **PR-5 を 1 つの PR のままにする（人に尋ねて決めた）:** PR-5 は 17 ステップでレビューの量が多い。設計書 8 章のとおり、ガードツール・手順・文書を 1 つの PR にする。
    -   **理由:** 呼び出し元と手順の入力が食い違う期間を作らず、プロトコル番号と `--protocol` の文を揃える（設計書 8 章）。
    -   **検討した案:** `review-*` の追加とプロトコル番号の引き上げを先の PR にする案。後の PR で `check`・`push-review` を消すので番号をもう 1 回上げ、利用者の入れ直しと作業中の PR の取り込みも 2 回になる。設計書 8 章の訂正も要る。
    -   人の答え: 1 つの PR のまま（推奨案）。
    -   **ADR:** なし。
12. **`review-begin` が push していないコミットで止まるときの種類:** 新しい止まる種類を足さず、`git-state-changed`（`parts` は `remote`）で止まる（ステップ 5-2）。
    -   **理由:** 設計書 3.9.1 は止まることだけを定め、種類を定めていない。push 先のブランチの OID が期待と違うことは、今の `inspect`・`finish`・`push`・`push-review` も `git-state-changed` の `remote` で止まる（`internal/fixprguard/gitstate.go` の `stateResult` を返す関数）。`/runpr` は手順 3 の初めに push していないコミットを確かめてから `review-begin` を呼ぶ（設計書 3.6.4）ので、ここで止まるのは、その間にリモートかローカルが動いたときである。止まる種類を増やすと、ガイドの表と `StopKinds` と `/runpr` の止まったときの報告を増やすが、対処は `remote` の場合と同じである。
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

各ステップの設計の詳細は、括弧の中の設計書の節を参照する。テストを書くときは、確かめるものを壊して失敗することを確かめ、そのことを commit メッセージに書く（`CLAUDE.md` の Testing Strategy）。判定のツールの規則を変えるステップは、同じ commit で冒頭の注釈（契約）を直す。テストの削除の扱いは 4.4 のとおりである。

### フェーズ 1: `internal/gitmerge`

`mergepr` の merge の設定と拒む規則を新しいパッケージに移す（設計書 3.7.4、7.2）。

- [x] **ステップ 1-1: `internal/gitmerge` を作る**
  - 対象: `internal/gitmerge/`（新規）
  - `mergepr` から、merge の設定（`mergeConfig`・`renameConfig`、`mergemain.go:89`〜）、拒む規則（`checkMergeDrivers`・`checkDriverConfig`、`:955`・`:1002`）、それらが使う補助（`changedOnBothSides` `:1030`、`mergeAttributes` `:1078`、`renamedPaths` `:1112`、`splitNUL` `:823`）、`git merge-tree` の出力の読み方（`mergeTree`、`mergemain_restore.go:169`）を移す。それらは `Mergemain` に依らない関数として公開する。git の実行は、呼び出し元が渡す関数（`cmdrunner` の実行と、終了コードのエラーの扱い）で行う。止まる理由は `gitmerge` の型で返す。
  - 設定に `merge.renormalize=false` を足す（設計書 3.7.4）。
  - テスト: 拒む規則の各形。設定は値と字面の比較でなく効き目で確かめる。`merge.renormalize=true` と clean のフィルタ（呼ばれると印のファイルを書く）をリポジトリの設定に置き、`filter` の属性を `attr.tree` に渡す commit の `.gitattributes` に置いたリポジトリで、印が作られないこと（作業ツリーの `.gitattributes` は `attr.tree` があると読まれず、`info/attributes` は拒む規則に当たるので、どちらに置いても印は作られない）。`directoryRenames` も `git merge-tree` の結果で確かめる。`rerere` は `git merge-tree` に効かないので、作業ツリーで merge する `mergepr` の経路のテストで確かめる。テストの補助が要れば、パッケージの `test_helpers.go`（`//go:build test`）に置く。
- [x] **ステップ 1-2: `mergepr` を `internal/gitmerge` に替える**
  - 対象: `internal/mergepr/mergemain.go`、`internal/mergepr/mergemain_restore.go`、`internal/mergepr/mergemain_push.go`
  - 移した関数の `mergepr` の側の定義を消し、`checkMergeDrivers`・`checkDriverConfig`・`classifyConflicts`（`:864`）・`mergeTree` が `gitmerge` を呼ぶようにする。`splitNUL` などの公開した補助は、`mergepr` のすべての呼び出し元が `gitmerge` のものを呼び、`mergepr` に写しを残さない。`gitmerge` の止まる理由は、今と同じ止まる種類と戻す必要（`stopError`）に包む。
  - `mergepr` の今のテスト（`TestMergemainRefusesOtherMergeDrivers`、`mergemain_test.go:1090` など）は、`Mergemain` を通して止まる種類と戻す必要を確かめるので、変えずに残す。設計書 7.2 は `mergepr` のテストを `gitmerge` に移すとするが、`gitmerge` のテストは新しく書き、`mergepr` のテストは消さない（テストを消さないので、比較も要らない）。
- [x] **ステップ 1-3: 文書を合わせる**
  - 対象: `docs/dev/conventions/package_reference.md`、`CLAUDE.md`
  - `package_reference.md` に `internal/gitmerge` の行を足す（`TestPackageReferenceListsPackages`）。`CLAUDE.md` の「Key Design Patterns」の `mergepr` の取り込みの例外の範囲に、`merge` 属性・`info/attributes`・`merge.default`・`git merge-tree` の出力を読む `internal/gitmerge` を足す（1.4 の決定 6）。

**完了条件:** グリーンゲート（`make test && make lint`）と `make deadcode` が通る。`mergepr` の今のテストが変えずに通る。

### PR-1 作成ポイント: gitmerge package extraction

**対象ステップ**: 1-1 / 1-2 / 1-3

**推奨タイトル**: `feat(0151): internal/gitmerge を作り、mergepr の merge の設定と拒む規則を移す`

**レビュー観点**: 移した関数に写しが残っていないか / 止まる種類と戻す必要が今と同じか / `merge.renormalize=false` の効き目のテスト / `CLAUDE.md` の例外の範囲

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-1・1-2 は、`/mergemain` の信頼の境界（merge driver を拒む規則）を動かす孤立した高リスクのステップである。軽いモデルでは、補助の写しを残すか、止まる理由を別の止まる種類や戻す必要で包む誤りが起きやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1331
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: 記録の行と、PR を開く前の判定

記録の行の解析を 1 つにし、`cross-check` の規則 2・4 を変え、2 つの新しいモードを足す（設計書 3.1.3、3.5.4、3.5.5、3.7 の冒頭、3.7.2、3.7.7、3.7.8）。

- [x] **ステップ 2-1: 記録の行の形を表に足し、解析を足す**
  - 対象: `.claude/commands/_lib/cross-check-review.md` の「Record lines」「What the entries take and return」、`.claude/commands/_lib/local-cli-review.md` の手順 7 の表、`internal/decide/review_records.go`、`internal/devscripts/review_records_test.go`
  - 「Record lines」に、`no-target` の行の `; model <model-id>` の欄、`Cross-check fixes:`・`Merge gate fixes:` の行を足し、「What the entries take and return」で `no-target` の結果にも MODEL を返すようにする（設計書 3.1.3、3.5.5）。手順 7 の表に、試行の開始の行と理由が `fixes after the attempt` の行を足す。書く手順の欄は PR-5 で入る書き手を指す（1.4 の決定 4）。
  - 足した行の形を、今の解析の関数を変えて読む。`coverage`・`cross-check`・`review-range` のどのモードも、同じ関数を使う（設計書 3.7 の冒頭）。merge-gate の印は、読むモードが入るステップ 4-4 で足す。
  - 表の形から記録を作る `readCrossCheckForms`・`crossCheckNotRun`（`internal/devscripts/review_records_test.go:1325`）・`recordTableForm` を、新しい行を読むように直す。`recordTableForm` は最初の列が一致する最初の行を読むので、`Local CLI review: not run` を共有する `fixes after the attempt` の行を読み分けられるようにする。新しい形の行は表から読み、Go のリテラルに写さない。ステップ 2-2〜2-4 のテストも、ここで直した読み方を使う。
  - テスト: `no-target` の新しい形と古い形を、`cross-check`・`review-range` の両方が記録として読むこと。欄の形が違う行を読まないこと。今の形の行が今と同じく読めること。`TestRecordLinePrefixesDistinct` は最初のコロンまでの接頭辞の種類を数えるので、手順 7 の表に足す 2 つの行（接頭辞は今と同じ `Local CLI review:`）では `localCount` は変わらない。`Cross-check fixes:`・`Merge gate fixes:` は `Merge check` で始まらないのでクロスチェックの側の接頭辞に入り、その下限だけを、足した接頭辞の数に合わせて上げる。試行の開始の行が今の行と区別されることは、行の形のテストで確かめる。
- [x] **ステップ 2-2: `cross-check` の規則 2・4 を変える**
  - 対象: `internal/decide/review_records.go`（規則 2 と規則 4 の関数と冒頭の注釈）
  - 規則 2 は `Cross-check fixes:` の行を同じ実行の修正の範囲として読み、`Merge gate fixes:` の行は読まない。規則 4 は `Cross-check fixes:` の行も受け、`Local CLI review: not run` の行は今と同じく受けない（設計書 3.5.4）。
  - テスト: 設計書 7.1 の「`cross-check` の規則 2・4」の場合。規則 2 が受けない行では `MISSING` になることも確かめる。
- [x] **ステップ 2-3: `cli-attempts` を足す**
  - 対象: `internal/decide/review_records.go`（新しいモードと冒頭の注釈）
  - 出力と失敗は設計書 3.7.2 のとおり。
  - テスト: 試行の記録の 3 つの形でそれぞれ `SOME`、修正の範囲の行と理由が `fixes after the attempt` の行だけのときに `NONE`、引数の誤りで `FAIL`。
- [x] **ステップ 2-4: `cross-check-fixes` を足す**
  - 対象: `internal/decide/review_records.go`（新しいモードと冒頭の注釈）
  - 出力・範囲の確かめ・失敗は設計書 3.7.8 のとおり。
  - テスト: 設計書 7.1 の「`cross-check-fixes`」の場合。
- [x] **ステップ 2-5: 有効かの判定の文と ADR の食い違いの記述を合わせる**
  - 対象: `.claude/commands/_lib/cross-check-review.md` の「The validity decision」、`docs/dev/adr/0050-fable-partial-review.md`
  - 「The validity decision」の規則 2・4 を、ステップ 2-2 のとおりに直す。
  - ADR-0050 の決定 8 の食い違いの記述から、判定のツールの規則 2 が修正の範囲の行を読まないという部分を除き、残る食い違いを述べる形に書き直す（`docs/dev/conventions/adr.md` の「Discrepancy statements」）。これは編集上の訂正の 2 番目の種類なので、訂正の行を commit メッセージに、訂正の段落を PR の説明に書く（同「Editorial corrections」の「Recording」）。ステップ 3-4・4-5・7-5 の食い違いの記述の書き直しと削除も同じである。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### PR-2 作成ポイント: record lines and cross-check rules 2 and 4

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5

**推奨タイトル**: `feat(0151): decide に修正の範囲の行と no-target のモデルの読み方、cli-attempts と cross-check-fixes を足す`

**レビュー観点**: 新しい行の形が「Record lines」と手順 7 の表に合い、`no-target` の行の書き手と読み手が同じ PR で変わるか / 規則 2 が `Merge gate fixes:` を読まないこと / 形の違う行を読まないこと / 冒頭の注釈と実装の一致

**実装モデル要件**: standard+high-review

**判定理由**: 規則 2・4 は PR を開く前のクロスチェックの有効かの判定（関門）を変える孤立した高リスクのステップで、軽いモデルでは形の違う行を受けて範囲を広く読む誤りが起きやすい。`Cross-check fixes:` などの行はまだ誰も書かず、`no-target` の新しい形は書き手と読むモードが同じ PR で変わる。そのため、マージした時点で作業中のブランチの判定の結果は変わらない

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1339
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: `coverage` の「見た」の規則

`coverage` に SIDE、クロスチェックの数える記録、記帳のコミットを足す。merge commit の扱いは、記録の範囲の中のものを「見た」とすることだけを変え、問わない merge commit はフェーズ 4 で足す（設計書 3.7.1、3.7.4 の「数えるクロスチェックの記録」、3.7.5、3.8）。

- [x] **ステップ 3-1: `internal/planmarker` にタスク文書の行の分類を足す**
  - 対象: `internal/planmarker/planmarker.go`、`internal/planmarker/testdata/`
  - `DocLineKind`・`DocLine`・`ReadTaskDoc` を足す（設計書 3.8）。`Lines` を使い、コードブロックの中の行は既知の種類として読まない。
  - テスト: 設計書 7.2 の表のテスト。サンプルの文書は `testdata/` に置く。
- [x] **ステップ 3-2: `coverage` に SIDE とクロスチェックの数える記録を足す**
  - 対象: `internal/decide/review_records.go`
  - 引数に SIDE を足し、渡さないときは `heavy` とする（設計書 3.7.1）。`coverage` は `origin/main` の `_context.md` の役割の照合の形を読む。読めないときは失敗（`PARTIAL`）とする。
  - 数える記録（`run` の行と `no-target` の行）、SIDE ごとの役割の規則、広げた START の確かめ、記録の範囲の中の merge commit を「見た」とすることは、設計書 3.7.1・3.7.4 のとおりにする。広げた START の確かめは、このステップで入れる（PR-3）。取り込む前の記録の範囲の中の PR のコミットは「見た」になり、取り込みの merge commit は、PR-4 で問わないものに分けるまで「見ていない」のままである。
  - テスト: 設計書 7.1 の「`coverage`」の場合のうち、merge commit の分け方を除くもの。取り込む前の記録は、範囲の中の PR のコミットを「見た」とし、取り込みの merge commit を挙げることを確かめる。今の `coverageCases()` の「seen range from the old merge-base before a merge」は、`coverage` が広げた START の確かめを使わないことを確かめているので、期待を merge commit だけの `PARTIAL 1` に直し、`unreviewed` と同じ期待になった `unreviewedOverrides` の項を消す。今の「without _context.md」は `coverage` が `_context.md` を読まないことを確かめているので、期待を `PARTIAL` に直す。SIDE ごとに、`run` の行と `no-target` の行（モデルあり・なし）を数えるかが変わること。`origin/main` の表がないか壊れているときに `PARTIAL` になり、ブランチの側の壊れた `_context.md` は読まないこと（`internal/decide/review_records_test.go::TestReviewRecordsCrossCheckReadsContextFromOriginMain` と同じ作り方）。
  - `unreviewed` は変えない（設計書 3.1.4）。`TestReviewRecordsUnreviewed` が走らせる `coverageCases()` の場合は、`reused` の一覧に挙げたものだけで、`unreviewedOverrides` はその中の名前しか受けず（ほかの名前は `t.Fatalf`）、`reused` の場合の引数は先頭の `none` を除いてそのまま `unreviewed` に渡る。そのため、SIDE を渡す新しい `coverage` の場合は `reused` に足さず、`unreviewed` が同じ入力のコミットを今と同じく挙げることを、`unreviewedCases()` に場合として足す。SIDE を渡さない場合を `reused` に足すときは、期待が違えば `unreviewedOverrides` にも書く。`origin/main` の `_context.md` がなくても `unreviewed` が今と同じく判定することも、`unreviewedCases()` に足す（今の「without _context.md」は `reused` になく、`unreviewed` では走っていない）。
- [x] **ステップ 3-3: 記帳のコミットを足す**
  - 対象: `internal/decide/review_records.go`
  - 設計書 3.7.5 の条件（変えたファイル、PR が触れた文書、記帳の行、位置、含まないもの）で、記帳のコミットを「見た」とする。行の分類は `planmarker.ReadTaskDoc` を使う。
  - テスト: 設計書 7.1 の「記帳のコミット」の場合（承認、変更履歴の作成、`#未記入` の置き換え、含まない変更、PR が触れていない文書、途中に挟まった承認）。空のコミットや計画書のチェックボックスのコミットの層だけでは「見た」にならない入力で確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。日本語のタスク文書は `internal/devscripts/testdata/review_records/` のファイルに置き、Go のリテラルにしない。`unreviewed` が記帳のコミットを今と同じく挙げることも確かめる。
- [x] **ステップ 3-4: 文書を合わせる**
  - 対象: `CLAUDE.md`、`docs/dev/conventions/package_reference.md`、`.claude/commands/_context.md`、`.claude/commands/_lib/local-cli-review.md`、`.claude/commands/_lib/task-pr-handoff.md`、`.claude/commands/runpr.md`、`docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0047-runpr-merge-question.md`、`docs/dev/guides/review_system.md`
  - `CLAUDE.md` の「Go Idioms」の `internal/planmarker` の例外の範囲を、タスク文書の Document Status の表と変更履歴に広げる（設計書 3.8）。「Key Design Patterns」の判定のツールの例外の範囲に、タスク文書の記帳の行の読み取りを足す。
  - `package_reference.md` の `internal/planmarker` の行に `DocLineKind`・`ReadTaskDoc` を足す。`_context.md` の「Harness model mapping」の、表を確かめるモードの一覧に `coverage` を足す（1.4 の決定 5）。
  - ADR-0013（決定 3）と ADR-0047 の食い違いの記述から、判定のツールが CLI の記録だけを「見た」に数えるという部分を除き、残る食い違いを述べる形に書き直す（`docs/dev/conventions/adr.md` の「Discrepancy statements」）。
  - `docs/dev/guides/review_system.md` のうち、PR-3 で変わる全体像の事実（エスカレーションの判定が「見た」に数えるもの、Part B の手順 2.5 が CLI を走らせる条件）を述べるすべての箇所（図 1.1〜1.4 の Part B の条件、表 2.4・2.5 の Part B の手順 2.5 の行、表 2.5 のマージの質問の前の行、節 3.6・4.2）を、PR-3 の振る舞いに合わせる（ADR-0013 の決定 2）。ほかの事実は PR-5 のステップ 7-2 で直す。
  - `local-cli-review.md` の「Reading the record lines」、`task-pr-handoff.md` の Part B の手順 2.5 の冒頭、`runpr.md` の手順 3 の COVERAGE の説明を、`coverage` が見るもの（CLI の記録、数えるクロスチェックの記録、記帳のコミット）に合わせ、`coverage` の規則の正本を判定のツールの冒頭の注釈とする。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### PR-3 作成ポイント: coverage counts cross-check records and bookkeeping commits

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `feat(0151): coverage がクロスチェックの記録と記帳のコミットを「見た」に数える`

**レビュー観点**: SIDE の既定が `heavy` であることと役割の規則 / 記帳の行の範囲が設計書 3.7.5 より広くないか / `unreviewed` が変わらないこと / マージした時点で作業中のブランチに当たる影響（Part B の手順 2.5 を含む）

**実装モデル要件**: high

**判定理由**: エスカレーションの関門（`coverage`）を変え、マージした時点で作業中のどのブランチにも当たる（パネルの条件の security-gate と migration）。軽いモデルでは、数える記録や記帳の行を広く読んで関門を緩める誤りが起きやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1342
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: merge commit と `merge-gate`

merge の計算、`merge-reference`、`coverage` の merge commit の分け方、`merge-gate` を足す（設計書 3.7.3、3.7.4、3.7.6）。

- [x] **ステップ 4-1: merge の計算を足す**
  - 対象: `internal/decide/`（merge の計算のファイル）、`.claude/commands/_lib/decide-launcher.sh`
  - `gitmerge` の拒む規則と設定で、`git merge-tree --write-tree -z` を一時的な object の格納先で走らせる（設計書 3.7.4）。格納先は `Invocation.TmpDir`（`decide.go:41`）の下に作り、終わったら消す。起動のスクリプトは、自分の作業のために確かめた一時ディレクトリ（`BASE_TMP_REAL`。呼び出し元の `TMPDIR` がなければ `/tmp`）を、ツールの `TMPDIR` として渡す。今は呼び出し元の `TMPDIR` をそのまま渡すので、`TMPDIR` が空になることがある。ツールは、`TmpDir` が空なら `os.TempDir()` などの環境を読む既定に頼らず、モードの失敗とする。`decide_launcher_test.go` を合わせる。出力は `gitmerge` の読み方で読む。
  - `EXTRACT_PATHS` に `internal/gitmerge` を足し、`TestDecideLauncherOfflineAndStdlibOnly` と `TestCheckNonStandardExact` の依存の一覧を合わせる。
  - テスト: 設計書 7.1 の「merge の計算」の場合（拒む規則に当たる設定、リポジトリの object の格納先に書かないこと、linked worktree）。`TmpDir` に渡した `t.TempDir()` が終わった後に空であること。
- [x] **ステップ 4-2: `merge-reference` を足す**
  - 対象: `internal/decide/review_records.go` ほか
  - 入力・求めるもの・読まないもの・出力は設計書 3.7.6 のとおり。照合する語と区切りは設計書の決定 12 のとおり。
  - テスト: 設計書 7.1 の「`merge-reference`」の場合。4 MiB の上限と、先頭 8000 バイトの NUL の判定は、ちょうどの値と 1 つ超えた値で確かめる。
- [x] **ステップ 4-3: `coverage` で merge commit を分ける**
  - 対象: `internal/decide/review_records.go`
  - 確かめられないもの・問わないもの・問うものを設計書 3.7.4 のとおり分け、問わない merge commit を判定するコミットから外す。広げた START の確かめはステップ 3-2 で入っている。
  - テスト: 設計書 7.1 の「`coverage`」の場合のうち、問わない・問う・確かめられない merge commit と、取り込む前の記録の後の問わない merge commit（`ALL` になる）。`unreviewed` が問わない merge commit を今と同じく扱うことを、ステップ 3-2 と同じ作り方（`unreviewedCases()`、または `reused` と `unreviewedOverrides`）で確かめる。
- [x] **ステップ 4-4: `merge-gate` を足す**
  - 対象: `internal/decide/review_records.go`、`.claude/commands/_lib/cross-check-review.md` の「Record lines」、`internal/devscripts/review_records_test.go`
  - merge-gate の印の解析を足し、「Record lines」に印の行を足す（1.4 の決定 4）。`coverage` と同じ判定の関数で、設計書 3.7.3 の出力（`SKIP`・`REVIEW`・`WHOLE`・`FAIL`）、自身の修正、見る対象の一覧、記録の START、上限、出力の順を実装する。
  - テスト: 設計書 7.1 の「`merge-gate`」の場合。50 コミットと 200 か所の上限はちょうどの値と 1 つ超えた値で、`LAST_REVIEWED` が HEAD に等しい場合も確かめる。前の `/runpr` の `merge-gate` の `not run` の記録があっても、次の実行で `REVIEW` になること。
- [x] **ステップ 4-5: 文書を合わせる**
  - 対象: `internal/decide/review_records.go` の冒頭の注釈、`internal/decide/decide.go` のパッケージの注釈（`:5`〜`:9`）と `Run` の注釈（`:45`〜`:46`）、`CLAUDE.md`、`.claude/commands/_context.md`、`docs/dev/adr/0050-fable-partial-review.md`、`docs/dev/adr/0013-review-setup.md`
  - 冒頭の注釈の「writes no file」「no attribute applies」と入力の項目（`review_records.go:64`、「git's object database and the arguments only」）、`decide.go` の「writes no files」を、設計書 3.7.4 のとおり、一時的な object の格納先と `info/attributes`・リポジトリの設定を読むことに合わせて書き直す。
  - `CLAUDE.md` の判定のツールの例外の範囲に、PR の変えたファイルの内容の照合と merge の計算の tree の比較を足す（設計書 3.7.6）。`_context.md` の表を確かめるモードの一覧に `merge-gate` を足す。
  - ADR-0050 の決定 8 と ADR-0013 の決定 3 の食い違いの記述から、判定のツールがマージの前のクロスチェックを持たないという部分を除き、残る食い違いを述べる形に書き直す。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。起動のスクリプトのテストが、`internal/gitmerge` を取り出してビルドできることを確かめる。

### PR-4 作成ポイント: merge-gate and merge-reference modes

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4 / 4-5

**推奨タイトル**: `feat(0151): decide に merge の計算と merge-reference・merge-gate のモードを足す`

**レビュー観点**: merge の計算がリポジトリに書かず外部の driver を起動しないこと / 問わない merge commit の条件が設計書 3.7.4 より広くないか / `merge-gate` の START と対象の一覧が `main` の変更を含まないこと / `WHOLE` に倒れる場合

**実装モデル要件**: high

**判定理由**: 一時的な object の格納先と `attr.tree` を使う merge の計算は前例のない設計で、関門を変える（パネルの条件の security-gate）。軽いモデルでは、git の設定の取り違えでリポジトリに書くか、merge commit を広く問わない誤りが起きやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1347
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 5: ガードツールの新しいサブコマンド

`review-begin`・`review-check`・`review-push` を足し、プロトコル番号を上げる（設計書 3.9.1〜3.9.3、7.3）。

- [x] **ステップ 5-1: 0152 の PR-2 が入っていることを確かめる**
  - `git fetch origin main` の後、`origin/main` の `internal/fixprguard` の基準値の版の接頭辞が、0152 の PR-2 の値（`v4`）であることを確かめる。違えば、何も変えずに止まり、人に尋ねる（1.4 の決定 2）。
- [x] **ステップ 5-2: 基準値の種類と `review-begin` を足す**
  - 対象: `internal/fixprguard/`、`internal/fixprguard/construction_test.go`
  - `review-begin` の基準値に、`begin` の基準値と違う版の接頭辞を与え、解析した後は型の欄（零値は受け付けない種類）で区別する。新しい欄を `restrictedFields` に、`Baseline` を `restrictedFieldOwners` に加える。
  - `review-begin` の順序、記録のファイルの名前、出力は設計書 3.9.1 のとおり。push 先のブランチの OID が HEAD と違うとき（push していないコミットがあるとき）は、今の `inspect` などが push 先の違いで返すものと同じ `git-state-changed`（`parts` は `remote`）で止まり、新しい止まる種類を足さない（1.4 の決定 12）。
  - テスト: 設計書 7.3 の `review-begin` の場合（未コミットの変更、fork、push していないコミット、別の名前の記録のファイル）。`newBaseline` の外で種類の欄を書くと、構築のガードが失敗すること。
- [x] **ステップ 5-3: `review-check`・`review-push` を足す**
  - 対象: `internal/fixprguard/`、`cmd/fixprguard/main.go`
  - HEAD の規則 `headFollowsBaseline` と、push 先の確かめを設計書 3.9.2 のとおり足す。`specs` に 3 行を足す。各サブコマンドは、ほかの種類の基準値を入力の誤りとして拒む。0152 が `check` に足したテストのうち、比べ方が同じものは `review-check` のテストとして書く（1.4 の決定 2）。
  - テスト: 設計書 7.3 の場合（HEAD の規則の 0 個・32 個・33 個・merge commit・根のコミット、push 先の確かめ、基準値の種類の取り違えの両方向）。`cmd/fixprguard/main_test.go` の `specs` と `gh` を使うかの表に 3 行を足す。
  - ステップ 7-1 で消す `check`・`push-review` のテストのうち、残る共有の経路（`compareState`・HEAD の読み取り・push 先の解決・push）の振る舞いを確かめる場合は、ここで `review-check`・`review-push` の場合として書く。少なくとも、`internal/fixprguard/review_test.go` の、確かめた HEAD の OID を push すること（`pushes_the_checked_head`・`head_moved_after_the_check`）、明示の refspec で `remote.*.push`・`push.followTags` に左右されないこと（`explicit_refspec`）、push の失敗と `ls-remote` の失敗の区別、`.git` ファイルの壊れと作業ツリーの根の下での git の起動の回数、ブランチの切り替えと config の変更で止まる場合である。`cmd/fixprguard/main_test.go` の `TestRunInProcessDir/no_git` の繰り返し（今は `cmdCheck`・`cmdPushReview` だけ）、`runProcessDirRounds`、`TestReviewCommandsRefuse/head_rule` も、`cmdReviewCheck`・`cmdReviewPush` を対象に足す。ステップ 7-1 で古い 2 つを除いても、繰り返しが空にならないようにするためである。
- [x] **ステップ 5-4: プロトコル番号を上げ、ガイドに新しいサブコマンドを書く**
  - 対象: `internal/fixprguard/types.go`、`.claude/commands/` と `docs/dev/guides/` の `--protocol`、`docs/dev/guides/fixprguard_guide.md`
  - プロトコル番号を `origin/main` の値 + 1 にし、コマンドの定義とガイドの `--protocol`、出力の例の `"protocol":<N>`（`runpr.md` とガイド）、ガイドの 4 章の `--protocol N` の行の「現在の番号」をすべて同じ値にする（`TestDocumentedProtocolMatches`）。ガイドに 3 つのサブコマンドの節を足し、`git-state-changed` の行に `review-begin`・`review-check`・`review-push` が比べる部分を書く（`cmd/fixprguard/docs_test.go::TestGuideCoversStopKindsAndScope`）。HEAD の規則の名前は増えない（設計書 3.9.2）ので、`TestGuideListsHeadLineRules` の表は変えず、ステップ 7-1 で `check`・`push-review` だけが使う規則の行を消す。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### フェーズ 6: 手順

CLI の呼び出し元を 2 つにし、マージの前のクロスチェックを置く（設計書 3.1〜3.6）。手順の文の詳細は設計書の各節のとおりとし、ここでは変える節と、同じ commit で直す文書のガードを挙げる。文書を変える commit は、その文書を読むガードを同じ commit で直し、どの commit でもグリーンゲートが通るようにする。

- [x] **ステップ 6-1: CLI の共有の手順を変える**
  - 対象: `.claude/commands/_lib/local-cli-review.md`
  - 手順 6 を 1 回の試行にし、Terms・呼び出し元の一覧・RECORD の表を設計書 3.1.1〜3.1.3 のとおりにする。手順 7 の表の書く手順の欄を、変えた後の手順に合わせる。修正の範囲の行を書く。「Reading the record lines」に試行の開始の行の扱いを足す。「Triage rules」の冒頭の一覧に「Entry 5: merge gate」を足す。
  - GUARD・ROOT・出力 `HANDOFF` とその扱いを消す。`LONG_RUN_CAP` を消す（1.4 の決定 10）。
  - 同じ commit で直すガード: `internal/devguard/fixpr_docs_test.go::TestLocalReviewGuard` から、`local-cli-review.md` の GUARD と `fixpr.md` の Phase 4.5 の確かめを除く。
- [x] **ステップ 6-2: クロスチェックの共有の手順を変える**
  - 対象: `.claude/commands/_lib/cross-check-review.md`
  - 「The PR kind」に `standalone` の行を足す（設計書 3.5.1）。「Entry 5: merge gate」と「Launch alone」を足す（3.5.2、3.5.3）。Entry 5 の build checks と `git commit` は、CAP 30 分の `long-run` で走らせる（1.4 の決定 10）。その `long-run` が `capped` か `interrupted` で終わったときは、今の `LONG_RUN_CAP` の規則と同じく、`/runpr` をその場で止め、記録のコミットも、`review-push` も含めて git をそれ以上起動しない（1.4 の決定 10）。報告には、コマンド、種類、実行ごとのディレクトリ、`capped` なら止める操作が失敗したかを書き、ガイドの止まったときの対処（ステップ 7-3）を示す。
  - 「The standalone path」「The merge check」は CLI を呼ばず、修正を `Cross-check fixes:` の行で書く。「The merge check」の手順 1 は `main-reference` を `merge-reference` モードで得て、`git show --remerge-diff` に設計書 3.5.3 の設定を渡す。
  - 冒頭の説明、入口の表、「What the entries take and return」、「Entry 3: checkpoint」、「The handoff stop」、「Scope criteria」、「The prompt」、「Reading the record lines」を設計書 3.5.3・3.5.5 のとおりに直す。
  - 同じ commit で直すガード: `TestLocalReviewGuard` に、「Entry 5: merge gate」が GUARD と ROOT を宣言し、git を起動する各手順（build checks、README の同期、ステージ、commit）が GUARD を挙げることを足す。`TestRemovedCommandLiterals` を「Entry 5: merge gate」の節にも当て、`git push` がないことを確かめる。「The merge check」の `merge-reference` の呼び出しを、`TestDecideToolCallForm` の `decideRuns` と `TestReviewRecordsCallSite` に足す。`internal/devscripts/review_records_test.go::TestCrossCheckKindTable` に、各行の SIDE と役割が対応すること（`cross-check` と `heavy`、`cross-check-light` と `light`）と、SIDE を `coverage`・`merge-gate` も受けることを足す。`TestRecordCommitsCheckMention` に「Entry 5: merge gate」の記録の commit を足す。
- [x] **ステップ 6-3: `/runplan` と Part B を変える**
  - 対象: `.claude/commands/runplan.md`、`.claude/commands/_lib/task-pr-handoff.md`
  - `runplan.md` の手順 4・4.5・7.7・7.8・5a・8 と「Before the PR」の B1・B3 を設計書 3.2 のとおりに直し、`LOCAL_REVIEW` を渡さない。手順 7 と手順 7.5 は、手順 7.7 を指す記述だけを変える（AC-04）。
  - Part B の入力 `LOCAL_REVIEW` を消し、手順 1・1.5・2.5・3 と「Continuing after the handoff」を設計書 3.3 のとおりに直す。
  - 同じ commit で直すガード: `TestReviewRecordsCallSite` の Part B の手順 2.5 の行を除き、`cli-attempts`（`runplan.md` の手順 7.7 と B1）と、Part B の手順 3 の `unreviewed`・`cross-check-fixes`・`coverage` の行を足す。1 つの節に複数の呼び出しがあるので、`checkDecideCallSite`（`review_records_test.go:352`）が最初の書き出しだけでなく全部を見るように直す。`TestDecideToolCallForm` の `decideRuns` に、この commit で書く呼び出しを足す。
- [x] **ステップ 6-4: `/fixpr` の Phase 4.5 を消す**
  - 対象: `.claude/commands/fixpr.md`、`.claude/commands/_lib/harness.md`
  - 「Phase 4.5」と、その止まり方の報告と、Phase 4.5 の `long-run` の記述を消す。「Phase 4」は Phase 4.5 を指す記述だけを変える（AC-14）。Phase 4.5 を指すほかの記述を、マージの前のクロスチェックが見る形に直す（設計書 3.4）。`harness.md` の「The `long-run` contract」のうち、Phase 4.5、`check`・`push-review`、CodeRabbit CLI を述べる文（用途と CAP の行、規則 1 の例外、`interrupted` の理由）を、「Entry 5: merge gate」の build checks と `git commit` に合わせて直す（1.4 の決定 10）。
  - 同じ commit で直すガード: `TestFixprguardCallSites` の Phase 4.5 の行（`fixpr_docs_test.go:260`・`:261`）、`TestRemovedCommandLiterals` の `fixprPhase45` の見出し、`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse` の `fixpr.md` の一覧の `cmdCheck`・`cmdPushReview`。
- [x] **ステップ 6-5: `/runpr` を変える**
  - 対象: `.claude/commands/runpr.md`
  - 「Authorization」、手順 1（単独の変更）、手順 2（PR の種類）、手順 3（順序、マージの前のクロスチェック、守りと push、止まる場合、エスカレーションの判定の SIDE、Phase 4.5 を指す記述）、手順 4（要約の kind 13、マージの前のクロスチェックの行、戻し）を、設計書 3.6 のとおりに直す。「The recommendation」の写し方は変えない（AC-30）。
  - 同じ commit で直すガード: `TestReviewRecordsCallSite` と `TestDecideToolCallForm` の `decideRuns` に、`merge-gate` と SIDE を渡す `coverage`（手順 3）と `unreviewed`（手順 1）の呼び出しを足す。`TestFixprguardCallSites` と `TestDocumentedInvocationsParse` の `runpr.md` の一覧に `review-begin`・`review-check`・`review-push` を足す。`TestLocalReviewGuard` に、`runpr.md` が `fixprguard review-check` を GUARD として渡すことを足す。`TestRemovedCommandLiterals` を `runpr.md` の手順 3 の節にも当てる。
- [x] **ステップ 6-6: ほかの手順の文書を合わせる**
  - 対象: `.claude/commands/crosscheck.md`、`_lib/harness-antigravity.md`、`_lib/harness-claude.md`、`_lib/pr-review-escalation.md`、`_lib/triage-pattern.md`、`_lib/simple-process.md`、`_context.md` の「Guard tool」の行、`_lib/decide-tool.md`
  - `_lib/harness-antigravity.md` は、`remerge-diff` の書き出しと、`long-run` の昇格の表・規則 1 の `.git` の置き場所の読み取り・昇格の理由・「11. long-run」のうち Phase 4.5 と CodeRabbit CLI を述べる文を直す。CodeRabbit CLI の行を除き、build checks と `git commit` は Entry 5 のものとする。作業ツリーの中のサンドボックスの実行が手順を進めない理由は、`not run` で続く Entry 5 について確かめ直す。成り立たないときは、ADR-0055 の決定 4 を変えることになるので、`runplan.md` の決定の変更として人に尋ねる。`_lib/harness-claude.md` の「11. long-run」は CAP 30 分の用途を名指さないので、変えない。
  - 設計書 2.2 の表と 3.10 のとおりに直す。`pr-review-escalation.md` は「Criteria」の基準 4 の関門の一覧に AC-31 の 4 つと、判定のツールの項目の `internal/gitmerge`（設計書 3.10）を足し、「Criteria」の冒頭の段落の COVERAGE の説明（「for a change under the other criteria only」の文）を `coverage` が見るものに合わせる。ファイルの冒頭の、変更をローカルの CLI レビューで見るという段落も、マージの前のクロスチェックを含む形に直す（AC-37）。この段落は「Criteria」の外にあり、AC-30 の検査の外である。基準 1〜5 のほかの文は変えない（AC-30）。
- [x] **ステップ 6-7: 呼び出し元のガード**
  - 対象: `internal/devguard/`（新しいテスト）
  - 新しいガード `TestLocalCLIReviewCallers` を足す。`local-cli-review.md` が宣言する呼び出しの形（「follow `_lib/local-cli-review.md`」）でこの手順を呼ぶコマンドの定義の節の集まりを集め、呼び出し元の一覧と RECORD の表の呼び出し元の列と比べる（1.4 の決定 9）。許すかを節ごとの一覧で決めず、名指しの直前と直後の形で決める。`local-cli-review.md` 自身は読まない（呼び出しの形を引用で持つため）。手順のパスの名指しを次の 3 つに分ける。(1) 直後に節の参照（` step <N>` か、`, "<見出し>"`・` "<見出し>"`）が続くものは参照である。(2) そうでないもののうち、直前の語が `follow` のものは呼び出しである。(3) そうでないもののうち、直前の語が手順を走らせる動詞（`run`・`use`・`invoke`・`execute`・`apply`）のものは、宣言の形でない呼び出しとして失敗とする（今の `_lib/task-pr-handoff.md` の「Run `_lib/local-cli-review.md` once」がこれに当たり、PR-5 で消える）。ほかの名指し（説明の文や表のセルの中の名指し。今の `runpr.md:9`、`_lib/pr-review-escalation.md:11`、`_lib/triage-pattern.md:7`、`_lib/cross-check-review.md:20-21` など）は参照である。照合は、語の大文字と小文字、パスの 2 つの書き方（`_lib/…` と `.claude/commands/_lib/…`）、行をまたぐ空白を同じに扱う。テストには、3 つの形と、`run` の形が失敗することを、文書のサンプルで確かめる場合を置く。呼び出し元の 2 つ（設計書 3.1.1）の 3 つの節（ステップ 6-3 の `runplan.md` の手順 7.7 と B1、ステップ 6-5 の `runpr.md` の手順 1）は、(2) の形で書く。

**完了条件:** グリーンゲートと `make doc-guard` が通る。

### フェーズ 7: 古いサブコマンドの削除と文書

- [x] **ステップ 7-1: `check`・`push-review` を消す**
  - 対象: `internal/fixprguard/`、`cmd/fixprguard/`、`docs/dev/guides/fixprguard_guide.md`
  - 2 つのサブコマンド、それだけが使うコード（`CheckReviewState`・`PushReviewed`・`headFollowsPhase4` など）、それだけを確かめるテスト、ガイドの 2 つの節と HEAD の規則の表の行（`TestGuideListsHeadLineRules`）を、1 つの削除の commit で消す（設計書 3.9.4、4.4）。削除の commit が残る関数の中の行を変えないよう（`make coverage-compare` は、残る関数の中が変わる変更を比べずに止まる）、その前の commit で HEAD の規則の検査を規則の種類ごとの関数と表に分け、削除の commit の後の commit で、Phase 4 の commit を指すコメントを直す。
- [x] **ステップ 7-2: ガイドとレビュー体制のガイドを直す**
  - 対象: `docs/dev/guides/fixprguard_guide.md`、`docs/dev/guides/review_system.md`、`docs/dev/guides/chief_guide.md`
  - `fixprguard_guide.md` の Phase 4.5 の記述をマージの前のクロスチェックに直す。`TestGuideIgnoredCommands` が走らせる照合の手順を、`review-begin` の基準値の記録のファイルも選ぶ形にする（設計書 3.10）。テストには、`review-begin` の基準値で `fixprguard-ignored-review-begin` と `fixprguard-ignored-review-stop` を選ぶ場合を足す（今は `begin` の場合だけである）。
  - `review_system.md` の図 1.1〜1.4、表 2.3〜2.7、節 2.1・3.1・3.3・3.4・3.6、4 章を直す（AC-35、AC-37）。`chief_guide.md` の `/fixpr` の長いコマンドの項を、`/runpr` の「Entry 5: merge gate」の `long-run` も含む形に書き直し、どの待ちが自動の `/mergemain` の送信の条件を満たしうるかを書く。
- [x] **ステップ 7-3: 止まったときの対処を書いて確かめる**
  - 対象: `docs/dev/guides/fixprguard_guide.md` の止まったときの対処の章
  - 設計書 3.10 の 5 つの場合と、1.5 の I-01 の戻し方を書く。
  - 各場合の手順のコマンドが、`review-begin` が受ける状態に戻すことを、`TestGuideIgnoredCommands` と同じく、ガイドの手順のコマンドを読んで走らせるテストで確かめる。テストは `cmd/fixprguard/main_test.go` の作り方（ローカルの bare リポジトリを push 先にし、`gh` をスタブにする）で `review-begin` を走らせる。ツールをビルドして入れることはしない。
- [x] **ステップ 7-4: 規約・`CLAUDE.md`・用語集を直す**
  - 対象: `docs/dev/conventions/requirements_process.md`、`docs/dev/conventions/adr.md`、`CLAUDE.md`、`docs/translation_glossary.md`
  - 設計書 3.10 のとおりに直す（AC-37、AC-38）。`CLAUDE.md` は「Claude Commands」と「Tool Execution Safety」の `coderabbit review` の記述である。
- [x] **ステップ 7-5: ADR の食い違いの記述を消し、ADR と文書の食い違いを読む**
  - PR を作る前に `git grep -nE 'issues/1288([^0-9]|$)' origin/main -- docs/dev/adr/` で食い違いの記述を探し、この PR で直るもの（ADR-0013・ADR-0015・ADR-0042・ADR-0047・ADR-0050 の 3 つ・ADR-0055）を消す。ADR-0013 の記述のうち、計画書の 6 章の `PR-N マージ済み` の印を記帳の行として読まない点は、まだ直っていなかったので、判定のツールに読ませてから消す（AC-24）（`docs/dev/conventions/adr.md` の「Discrepancy statements」）。ADR-0060 の決定の冒頭の食い違いの記述（#1301）の中の、ADR-0013・ADR-0050 と食い違うという文が古くなっていれば、編集上の訂正として消し、訂正の行を commit メッセージと PR の説明に書く（`docs/dev/conventions/adr.md` の「Editorial corrections」）。
  - ADR-0013・ADR-0015・ADR-0042・ADR-0047・ADR-0050 の決定を読み、この PR の手順と食い違わないことを確かめる（AC-34）。食い違いがあれば、決定の変更として人に尋ねる。
- [x] **ステップ 7-6: 一時的なスクリプトを書いて走らせる**
  - 対象: `docs/tasks/0151_local_cli_review_per_pr/_checks/section_diff.sh`
  - 7.2 のスクリプトを書き、壊し方の記録を書く。PR を作る前に走らせ、出力と 2 つの commit ID を 7.1 の AC-04・AC-14・AC-30 の行に書く。

**完了条件:** グリーンゲートと `make deadcode` と `make doc-guard` が通る。

### PR-5 作成ポイント: guard tool, merge gate, and procedures

**対象ステップ**: 5-1 / 5-2 / 5-3 / 5-4 / 6-1 / 6-2 / 6-3 / 6-4 / 6-5 / 6-6 / 6-7 / 7-1 / 7-2 / 7-3 / 7-4 / 7-5 / 7-6

**推奨タイトル**: `feat(0151): ローカルの CLI レビューを PR ごとに 1 回にし、/runpr にマージの前のクロスチェックを置く`

**レビュー観点**: フェーズ 5 の commit（`review-begin` の基準値の種類と HEAD の規則）を先に読む / マージの前のクロスチェックの守りと push の経路 / CLI の呼び出し元が 2 つに減ったこと / 消したテストの比較の結果

**実装モデル要件**: high

**判定理由**: ガードツールの守りとプロトコル番号を変え、手順の関門を同時に変える（パネルの条件の security-gate と migration）。軽いモデルでは、守りの抜けた push の経路や、消し残した CLI の呼び出しを生みやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1350
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   PR-1 → PR-4: `merge-gate` と `coverage` の merge の計算は、`internal/gitmerge` を使う。
-   PR-2 → PR-3: `coverage` は、PR-2 の記録の行の解析（`no-target` のモデルの欄）を使う。
-   PR-3 → PR-4: `merge-gate` は、`coverage` と同じ判定の関数を使う。
-   PR-4 と 0152 の PR-2 → PR-5: 手順が新しいモードを呼ぶ前に、ツールが `main` に入っている必要がある。PR-5 は `check` を消すので、0152 の PR-2 を先にする（1.4 の決定 2）。
-   PR-1 のマージの後: `mergepr` の merge の設定が変わるので、利用者が `main` から `mergepr` を入れ直す（`make install-mergepr`）。判定のツールは `main` からビルドするので、入れ直すまで両者の設定が食い違う。
-   PR-5 の開始: 0152 の PR-2 が先に入っていないと、PR-5 の `/runplan` はステップ 5-1 で止まる。PR-4 のマージの前に 0152 の PR-2 をマージしておく。
-   PR-5 の `/runpr`: PR-5 はガードツールのプロトコル番号を上げるので、`/runpr` の前に、利用者が PR-5 のブランチからガードツールを入れ直す（設計書 3.9.3、`CLAUDE.md` の「Tool Execution Safety」）。入れ直した時から PR-5 のマージまで、ほかのブランチ（0152 の PR を含む）の `/fixpr`・`/runpr` はプロトコルの不一致で止まる。その間はほかのタスクの `/fixpr`・`/runpr` を待たせるか、走らせるたびに、そのブランチに合う版のガードツールを入れ直す。PR-5 をやめたときは `main` から入れ直す。
-   PR-5 のマージの後: 利用者がガードツールを `main` から入れ直す（`docs/dev/conventions/dev_tools.md` の Rule 5）。作業中の PR のブランチは古い `--protocol` を書いているので、`/mergemain` で `main` を取り込むまで、`/fixpr`・`/runpr` がプロトコルの不一致で止まる（設計書 8 章の「移行の影響」）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 | `internal/gitmerge` の切り出し | standard+high-review | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 | 記録の行、`cross-check` の規則 2・4、`cli-attempts`・`cross-check-fixes` | standard+high-review | auto |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 | `coverage` の SIDE、クロスチェックの記録、記帳のコミット | high | auto |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 / 4-5 | merge の計算、`merge-reference`、`merge-gate` | high | auto |
| PR-5 | 5-1 / 5-2 / 5-3 / 5-4 / 6-1 / 6-2 / 6-3 / 6-4 / 6-5 / 6-6 / 6-7 / 7-1 / 7-2 / 7-3 / 7-4 / 7-5 / 7-6 | ガードツール、手順、文書 | high | auto |

### 3.3 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1（PR-1〜PR-2） | merge の設定の共有。PR を開く前の判定が、修正の範囲の行を読む |
| M2（PR-3〜PR-4） | エスカレーションの判定がクロスチェックの記録・記帳・取り込みの merge を扱い、`merge-gate` が対象を返す |
| M3（PR-5） | CLI が PR ごとに 1 回になり、`/runpr` がマージの前のクロスチェックを走らせる |

---

## 4. テスト戦略

### 4.1 単体テスト

-   **判定のツール:** 今の分け方に従う。記録の行と判定の場合の表は `internal/devscripts/review_records_test.go`（`internal/devscripts/gitfixture_helpers_test.go` の作り方）、git の境目の振る舞いと `_context.md` の読み方の契約は `internal/decide` のテスト（`internal/decide/test_helpers.go`）に足す。同じ場合を両方に書かない。各 PR は、その PR で足す規則の場合だけを足す。
-   **`internal/planmarker`・`internal/gitmerge`:** 設計書 7.2 のとおり。`gitmerge` の設定は効き目で確かめる（ステップ 1-1）。
-   **ガードツール:** `internal/fixprguard/review_test.go` の今の作り方で、設計書 7.3 の場合を足す。

各テストは、確かめる規則を外すと失敗することを確かめ、commit メッセージに書く。

### 4.2 結合テスト

-   **起動のスクリプト:** `internal/devscripts/decide_launcher_test.go` が、`internal/gitmerge` を取り出してビルドした判定のツールを起動する（PR-4）。
-   **ガードツール:** `cmd/fixprguard/main_test.go` が、`specs` の新しいサブコマンドを本物の git のリポジトリで走らせる（PR-5）。

### 4.3 文書のガードのテスト

設計書 3.11 の表のテストを、変えた後の呼び出しの形と値に合わせる。どのテストをどのステップで直すかは、フェーズ 6 の各ステップの「同じ commit で直すガード」に挙げた。新しいガードは `TestLocalCLIReviewCallers` だけである（ステップ 6-7）。文の意味は確かめない（1.4 の決定 9）。

### 4.4 テストの削除

-   **PR-1:** `mergepr` のテストは消さない（ステップ 1-2）。
-   **PR-5 の `check`・`push-review`:** 2 つのサブコマンドとそれだけが使うコードと、それだけを確かめるテストを、1 つの削除の commit で消す（ステップ 7-1）。テストだけを先に消すと、残ったコードのカバレッジが下がり、比較が `FAIL` になるからである。その commit で `make coverage-compare BASE=<親の commit>` を走らせ、消した関数が一覧に出て、ほかの関数のカバレッジが下がらないこと（`PASS`）を確かめ、出力を commit メッセージと PR の説明に残す（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。
-   **文書のガードの行:** 消した節や呼び出しを読む文書のガードの行（`TestReviewRecordsCallSite` の Part B の手順 2.5 の行、`TestFixprguardCallSites` の Phase 4.5 の行、`TestRemovedCommandLiterals` の `fixprPhase45`、`TestLocalReviewGuard` の Phase 4.5 と手順 1・5・6・7 の GUARD の確かめ、`TestDocumentedInvocationsParse` の `cmdCheck`・`cmdPushReview`）は、製品のコードのカバレッジに関わらないので、比較を走らせず、文書の変更と同じ commit で直す（フェーズ 6）。

### 4.5 互換性

-   **すでにブランチにある記録:** 2 回の試行の記録とフェーズグループごとの記録は、今と同じく読める（要件書 4.4）。PR-2・PR-3 のテストに、今の形の行が今と同じく読めることを確かめる場合を含める。
-   **古い手順のブランチ:** SIDE を渡さない `coverage` の呼び出しを、重い側として判定することを PR-3 のテストで確かめる（AC-40）。
-   **`unreviewed`:** 新しく「見た」になるもの（クロスチェックの記録の範囲、記帳のコミット、問わない merge commit）を、`unreviewed` が今と同じく挙げることを PR-3・PR-4 のテストで確かめる（AC-07、設計書 3.1.4）。

---

## 5. リスク管理

| リスク | 影響 | 対策 |
|---|---|---|
| PR-3 の `coverage` の変更が、マージした時点で作業中のブランチの推奨を変える | PR レビューの推奨が増えるか減る | SIDE の既定を重い側にし（AC-40）、関門を緩めない側に倒す。PR の説明に移行の影響を書く |
| PR-3 から PR-5 までの間、Part B の手順 2.5 の `coverage` が重い側の数える記録を見る | `/mkreq`・`/mkarch` のブランチで、重い側の `run` の記録があれば、Part B が CLI を走らせなくなる | 要件書の目的（タスク文書の PR に CLI を走らせない）と同じ向きの変化である。PR-3 の説明に書く |
| PR-3 から PR-5 までの間、`CLAUDE.md` の「Claude Commands」と `pr-review-escalation.md` の COVERAGE の説明が、CLI の記録だけを述べる | 文書が `coverage` の見るものより狭く述べる | 判定の正本は判定のツールの冒頭の注釈である。PR-5 のステップ 6-6・7-4 で直す |
| `_context.md` の表が壊れた `main` で、`coverage` がどの PR でも失敗する | どの PR でも PR レビューが勧められる | 今も `cross-check` が同じ表で止まるので、新しい依存ではない（設計書 8 章） |
| PR-5 の実装中に、`/runplan` のセッションが書き換えている手順の文書を読む | 古い手順と新しい手順が混ざる | 判定のツールは PR-4 までで両方の形を受ける。古い手順で進むセッションは今と同じくフェーズグループごとに 2 回まで試行し、新しい手順で進むセッションは `cli-attempts` を見て 1 回にする |
| PR-5 のブランチからガードツールを入れ直した時から、作業中の PR がプロトコルの不一致で止まる | PR-5 のレビューの間とマージの後に、`/fixpr`・`/runpr` が進まない | 3.1 の順序（ガードツールの入れ直し、`/mergemain` での取り込み）を PR の説明に書く |
| 0152 との衝突（`fixprguard`・`cross-check-review.md`） | PR-5 のマージで衝突する | PR-5 は 0152 の PR-2 の後に始める（ステップ 5-1）。文書の衝突は `/mergemain` で解く |
| 0152 の PR-3 との衝突（`EXTRACT_PATHS` と依存の一覧のテスト） | PR-4 のマージで、`/mergemain` が解けない `.sh` と Go のテストの衝突が起きる | 先に入った側の一覧に、後の側のパッケージを足して両方を残し、`TestDecideLauncherOfflineAndStdlibOnly` と `TestCheckNonStandardExact` を走らせ直す |
| PR-5 が大きい | レビューの量が多い | フェーズ 5〜7 に分け、各フェーズグループでコードのレビューとテストのレビューを走らせる。設計書 8 章が、ガードツールと手順と文書を同じ PR に入れると決めており、人に尋ねて 1 つの PR のままにした（1.4 の決定 11）。PR のレビュー観点で、フェーズ 5 の commit を先に読むよう示す |

---

## 6. 実装チェックリスト

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3）
- [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5）
- [x] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4）
- [x] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4 / 4-5）
- [x] PR-5 マージ済み（対象ステップ: 5-1 / 5-2 / 5-3 / 5-4 / 6-1 / 6-2 / 6-3 / 6-4 / 6-5 / 6-6 / 6-7 / 7-1 / 7-2 / 7-3 / 7-4 / 7-5 / 7-6）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

`test` は `make test` が走らせるテスト、`static` は `make doc-guard` が走らせる文書のガード、`diff` は 7.2 のスクリプト、`manual` は PR のレビューで読むことを表す。新しいテストのファイルは、`/runplan` が PR を作る前に `path::TestName` に直す（1.2）。表の中の `TestLocalCLIReviewCallers` は `internal/devguard` の新しいガード（ステップ 6-7）、`TestReviewRecordsCallSite` は `internal/devguard/review_records_test.go::TestReviewRecordsCallSite` である。

| AC | 種別 | 検証の対象と方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `static`、`manual` | `TestReviewRecordsCallSite`（`cli-attempts` の呼び出しが `runplan.md` の手順 7.7 と B1 にある）。`TestLocalCLIReviewCallers`（呼び出す節が手順 7.7 と B1 だけ）。最後でないフェーズグループで CLI を呼ばない文は PR のレビューで読む | 6-3、6-7 |
| AC-02 | `test`、`static`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCliAttempts`。`TestReviewRecordsCallSite`（手順 7.7）。範囲と並行のクロスチェックの文は PR のレビューで読む | 2-3、6-3 |
| AC-03 | `test` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage` の場合: ブランチ全体の `Local CLI reviewed:` の行が、記録のない前のフェーズグループのコミットを「見た」とする | 3-2 |
| AC-04 | `diff` | `_checks/section_diff.sh` の `runplan` の検査（7.2）。出力と 2 つの commit ID をこの行に書き、手順 7・7.5 の差分が手順 7.7 を指す記述に限ることを読む。**結果**（マージベース `a1ce62dd7057`、commit `03edb0bd1e74`。出力は 7.2 の実行の記録）: 差分なし。手順 7・7.5 は変わっていない | 6-3、7-6 |
| AC-05 | `test`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCliAttempts`（試行の開始の行と `not run (coderabbit: …)` の行で `SOME`）。試行を 1 回にする手順 6 の文は PR のレビューで読む（1.4 の決定 9） | 2-3、6-1 |
| AC-06 | `test`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCliAttempts`（失敗の `not run` の行で `SOME`）。失敗の扱いの文は PR のレビューで読む | 2-3、6-1 |
| AC-07 | `test`、`static`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCrossCheckFixes`。`internal/devscripts/review_records_test.go::TestReviewRecordsUnreviewed`（`unreviewed` が新しく「見た」になるものを今と同じく挙げる。4.5）。`TestReviewRecordsCallSite`（Part B の手順 3 の `unreviewed`・`cross-check-fixes`・`coverage`、`runpr.md` の手順 1 の `unreviewed`）。説明に書く文は PR のレビューで読む。Part B の手順 3 は、`coverage` が失敗したとき、`origin/main..<D>` のすべてのコミットを挙げて、どのコミットをどのレビューも見ていないか判定できなかったと書く。これは設計書 3.3 の「一覧のすべてを挙げる」と違う。PR #1350 のレビューの修正で変えたもので、設計書 3.3 の例外として受け入れた（2026-12-07 にユーザーが判断した） | 2-4、3-2、3-3、4-3、6-3、6-5 |
| AC-08 | `test`、`static`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCliAttempts`（理由が `fixes after the attempt` の行だけで `NONE`）。`TestReviewRecordsCallSite`（Part B の手順 2.5 の行がない）。`TestLocalCLIReviewCallers`（Part B が呼び出し元にない）。B1 が `not run` を拾い直さない文は PR のレビューで読む | 2-3、6-3、6-7 |
| AC-09 | `test`、`static`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage`（タスク文書の PR のクロスチェックの `run`・`no-target` の記録を数える）と、`internal/devscripts/review_records_test.go::TestReviewRecordsCrossCheck`（規則 2 の `Cross-check fixes:` の行）。`TestLocalCLIReviewCallers`。引き継ぎの文は PR のレビューで読む | 2-2、3-2、6-2、6-3、7-4 |
| AC-10 | `static`、`manual` | `TestLocalCLIReviewCallers`（`runpr.md` の手順 1 が、RECORD を渡さない呼び出し元にある）。手順 1 の文は PR のレビューで読む | 6-5、6-7 |
| AC-11 | `static`、`manual` | `TestLocalCLIReviewCallers`（「The standalone path」「The merge check」「Launch alone」が呼び出し元にない）。それらの節と `crosscheck.md` の文は PR のレビューで読む | 6-2、6-6、6-7 |
| AC-12 | `static`、`manual` | `TestLocalCLIReviewCallers`（`runpr.md` の手順 4 の戻しと `simple-process.md` が呼び出し元にない）。戻しの文は PR のレビューで読む | 6-5、6-6、6-7 |
| AC-39 | `test`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCrossCheck`（規則 2・4）。修正を見るためだけに部分レビューを走らせ直さない文は PR のレビューで読む | 2-2、6-2 |
| AC-13 | `static`、`manual` | `TestLocalCLIReviewCallers`（`fixpr.md` が呼び出し元にない）。Phase 4.5 を消した文は PR のレビューで読む | 6-4、6-7、7-4 |
| AC-14 | `diff` | `_checks/section_diff.sh` の `fixpr` の検査（7.2）。出力と 2 つの commit ID をこの行に書き、Phase 4 の差分が Phase 4.5 を指す記述に限ることを読む。**結果**（マージベース `a1ce62dd7057`、commit `03edb0bd1e74`。出力は 7.2 の実行の記録）: 差分は、Phase 4.5 を挙げた 3 か所（「do not run Phase 4.5, 5, or 6」など）から Phase 4.5 を除いたことと、`finish`・`push` の `--protocol` の値を 9 から 10 にしたこと（2 か所の 3 行）である。後者は Phase 4.5 を指す記述ではないが、ガードツールのプロトコル番号の引き上げ（設計書 3.9.3、`CLAUDE.md` の「Protocol numbers」）がすべての `--protocol` に求める値の変更で、Phase 4 の振る舞いは変えない。この 3 行は AC-14 の文言の範囲の外にあるが、ステップ 5-4 と `CLAUDE.md` の「Protocol numbers」が求める変更である。PR #1350 のレビューで、AC-14 の例外として受け入れた（2026-12-07 にユーザーが判断した） | 6-4、7-6 |
| AC-15 | `test`、`static`、`manual` | `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeGate`（`SKIP none`・`SKIP own-fixes`・`REVIEW`）。`TestReviewRecordsCallSite`（`runpr.md` の手順 3 の `merge-gate`）。PR レビューの待ち・`MERGE_GATE_DONE`・エスカレーションの判定より前に走ることは PR のレビューで読む | 4-4、6-5 |
| AC-16 | `test`、`manual` | `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeGate`（START・form・対象の行・`WHOLE`・上限）と `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeReference`。「Entry 5: merge gate」が差分を渡す文は PR のレビューで読む | 4-2、4-4、6-2 |
| AC-17 | `test`、`static`、`manual` | `internal/devscripts/review_records_test.go::TestCrossCheckKindTable`（`standalone` の行の SIDE と役割の対応）。`internal/devscripts/review_records_test.go::TestReviewRecordsCoverage`（軽い側の形にだけ合うモデルの `run` の記録を、SIDE が `heavy` のとき数えない）。`runpr.md` の手順 2 の求め方は PR のレビューで読む | 3-2、6-2、6-5 |
| AC-18 | `manual` | 「Entry 5: merge gate」のトリアージの文を PR のレビューで読む | 6-2 |
| AC-19 | `test`、`static`、`manual` | `internal/fixprguard/merge_gate_test.go` と `cmd/fixprguard/merge_gate_test.go` の `review-begin`・`review-check`・`review-push` のテスト。`TestLocalReviewGuard`（「Entry 5: merge gate」の GUARD と、`runpr.md` が `review-check` を渡すこと）、`TestFixprguardCallSites` と `cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse`（`runpr.md` の 3 つの呼び出し）、`TestRemovedCommandLiterals`（`runpr.md` の手順 3 と「Entry 5: merge gate」に `git push` がない）。止まったときの対処の手順は、ステップ 7-3 のテストが確かめる | 5-2、5-3、6-2、6-5、7-3 |
| AC-20 | `manual` | `runpr.md` の手順 3 の順序の文を PR のレビューで読む | 6-5 |
| AC-21 | `test`、`manual` | `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeGate`（前の `not run` の記録があっても `REVIEW`）。「Entry 5: merge gate」と `runpr.md` の手順 3 の `not run` の文は PR のレビューで読む。戻し方の手順はステップ 7-3 のテストが確かめる | 4-4、6-2、6-5、7-3 |
| AC-22 | `manual` | `runpr.md` の手順 4 の要約の文を PR のレビューで読む | 6-5 |
| AC-23 | `test`、`manual` | `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeGate` の失敗の場合（`FAIL` と終了コード 1）。`runpr.md` の手順 3 の扱いと要約の文は PR のレビューで読む | 4-4、6-5 |
| AC-24 | `test` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage`（クロスチェックの記録、`no-target` の記録、記帳のコミット）、`internal/decide/review_records_test.go::TestCountedAtZeroSide`、`internal/planmarker/taskdoc_test.go::TestReadTaskDoc`・`TestReadTaskDocRejects`・`TestDocLineParts`・`TestMarkerFilled`・`TestUnfilled`・`TestIsReviewDateAndIsLogin`、`internal/planmarker/planmarker_test.go::TestIsChecklistMergedLabel`（計画書の 6 章の `PR-N マージ済み` の印。`TestReviewRecordsCoverage` にも、その印だけの commit と、文言を変えた commit、6 章のほかの行も変えた commit の場合がある） | 3-1、3-2、3-3、7-5 |
| AC-25 | `test` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage`（理由が `no-target` 以外の `not run` の記録を数えない） | 3-2 |
| AC-26 | `test` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage`（記録の形、範囲の確かめ、SIDE ごとの役割、モデルのない `no-target` の行、`origin/main` の表が読めないときの `PARTIAL`）と `internal/decide/review_records_test.go::TestReviewRecordsCoverageReadsContextFromOriginMain` | 3-2 |
| AC-27 | `test` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage` と `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeGate`（`Merge gate fixes:` の範囲を「見た」としない） | 3-2、4-4 |
| AC-28 | `test` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage` と `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeGate`（問わない・問う・確かめられない merge commit、取り込む前の記録）と `internal/decide/merge_compute_test.go::TestRecomputedSame`・`TestRecomputedSameRefusedConfig`・`TestRecomputedSameTwoMergeBases`・`TestRecomputedSameWritesNoRepositoryObject`・`TestRecomputedSameTmpDir` と `internal/gitmerge/gitmerge_test.go::TestCheckDriverConfig`・`TestCheckMergeDrivers`・`TestMergeConfigPreventsRenormalizeCleanFilter`・`TestMergeConfigDisablesDirectoryRenames`・`TestMergeConfigIgnoresExternalAttributes`・`TestRenameConfigOverridesLowRepoLimit`・`TestMergeTree`・`internal/mergepr/mergemain_test.go::TestMergemainMergeIgnoresRerere` | 1-1、3-2、4-1、4-3、4-4 |
| AC-29 | `test` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage`（CLI の `not run` の範囲が、クロスチェックの `run` の記録の範囲に入る） | 3-2 |
| AC-30 | `diff`、`manual` | `_checks/section_diff.sh` の `escalation` と `recommendation` の検査（7.2）。出力と 2 つの commit ID をこの行に書く。`recommendation` は差分があれば失敗する。`escalation` は、差分が基準 4 の一覧への追加と、冒頭の COVERAGE の説明の文に限り、基準 1〜5 のほかの文が変わらないことを読む。**結果**（マージベース `a1ce62dd7057`、commit `03edb0bd1e74`。出力は 7.2 の実行の記録）: `recommendation` は差分なし（`OK`）。`escalation` の差分は、「Criteria」の冒頭の COVERAGE の説明の文と、基準 4 の一覧への追加（`internal/gitmerge`、クロスチェックの部分レビューの `run`・`not run` と範囲を決める部分、「Scope criteria」と「The prompt」、マージの前のクロスチェックの条件、PR の種類の表と決め方、役割の行、`review-begin`・`review-check`・`review-push`）に限る。基準 1〜3・5 と基準 4 のほかの文は変わらない | 6-5、6-6、7-6 |
| AC-31 | `manual` | `pr-review-escalation.md` の関門の一覧と ADR-0013 の信頼の境界の一覧を PR のレビューで読む | 6-6、7-5 |
| AC-40 | `test`、`manual` | `internal/devscripts/review_records_test.go::TestReviewRecordsCoverage`（SIDE を渡さないときに重い側の記録だけを数える）と `internal/devscripts/review_records_merge_test.go::TestReviewRecordsMergeGate`（SIDE の `heavy`）。種類が読めないときに重い側にする `runpr.md` の文は PR のレビューで読む | 3-2、4-4、6-5 |
| AC-32 | `manual` | 「Entry 5: merge gate」の起動できないハーネスの文と `runpr.md` の手順 3 の文を PR のレビューで読む | 6-2、6-5 |
| AC-33 | `manual` | `runpr.md` の手順 4 の要約の文を PR のレビューで読む | 6-5 |
| AC-34 | `manual` | 5 つの ADR の決定を PR のレビューで読む（ステップ 7-5）。#1288 を挙げる食い違いの記述が消えたことは PR のレビューで読む | 7-5 |
| AC-35 | `manual` | `review_system.md` の図・表・節を PR のレビューで読む | 3-4、7-2 |
| AC-36 | `static`、`manual` | `TestLocalCLIReviewCallers`（呼び出す節の集まりが、呼び出し元の一覧と RECORD の表に一致する）。`TestLocalReviewGuard`（GUARD が「Entry 5: merge gate」に移ったこと）。一覧と表の文は PR のレビューで読む | 6-1、6-2、6-7 |
| AC-37 | `static`、`manual` | `cmd/fixprguard/docs_test.go::TestDocumentedProtocolMatches`・`TestGuideCoversStopKindsAndScope`・`TestGuideListsHeadLineRules`・`TestGuideIgnoredCommands`（ガイドの番号・止まる種類・HEAD の規則・照合の手順）。`CLAUDE.md`・ガイド・`_context.md`・`simple-process.md`・`task-pr-handoff.md` の文は PR のレビューで読む | 5-4、6-3、6-6、7-1、7-2、7-4 |
| AC-38 | `manual` | 翻訳の用語集の 5 行を PR のレビューで読む | 7-4 |

### 7.2 一時的なスクリプト

**スクリプト:** `docs/tasks/0151_local_cli_review_per_pr/_checks/section_diff.sh`（シェル）

-   **目的:** マージベースと PR の commit から、文書の決まった節を取り出し、その差分を出す。AC-04・AC-14・AC-30 を確かめる。
-   **検査:** 各検査は、始まりの印から終わりの直前の行までを取り出す。終わりは、印の固定の文ではなく、始まりの印の後で次に見つかる形で決める。PR-5 は「Phase 4.5」を消し、「The recommendation」の項を手順 3 の中で動かすので、固定の終わりの印では、片方の commit で見つからないか、消えた節を含むためである。
    -   `runplan`: `.claude/commands/runplan.md` の手順 7 と手順 7.5 の項。始まりは手順 7 の項の行、終わりは手順 7.7 の項の行
    -   `fixpr`: `.claude/commands/fixpr.md` の「Phase 4」の節。始まりは `## Phase 4 — ` で始まる行、終わりはその後の最初の `## ` で始まる行（マージベースでは「Phase 4.5」、PR-5 では「Phase 5」）
    -   `escalation`: `.claude/commands/_lib/pr-review-escalation.md` の「Criteria」の節。始まりは `## Criteria` の行、終わりはその後の最初の `## ` で始まる行
    -   `recommendation`: `.claude/commands/runpr.md` の「The recommendation」の項。始まりは `  - **The recommendation.**` で始まる行、終わりはその後の最初の、空でなく字下げが 2 文字以下の行（項の後の「Report the escalation file's reason」の段落）。差分があれば 0 以外で終わる
    -   各検査は、始まりの印がちょうど 1 回見つかり、その後に終わりの行があることを確かめ、そうでなければ差分を出さずに失敗する。`recommendation` 以外は、出力を読んで AC を判断する。
-   **壊し方:** 各検査が、少なくとも 1 つの壊し方で失敗することを確かめる。
-   **予定の実行:** PR-5 を作る前に `/runplan` が走らせる。PR のレビューの修正で 4 つの文書のどれかが変わったときは、変えた人が走らせ直す。
-   **テスト:** commit しない。
-   **壊し方の記録:** 確かめた内容の commit は `2436b5f99496065ff1f24b2c8222499d94766e5b`。スクリプトは git のオブジェクトだけを読むので、各検査の壊し方は、作業ツリーのスクリプトの検査の行を変えて作り、走らせた後に戻した。
    -   `runplan`: 終わりのパターンを `^7\.77\. ` にした（終わりの行が見つからない）。`runplan: FAIL (section not found)` を出し、終了コード 1。
    -   `fixpr`: 始まりのパターンを `^## ` にした（始まりの印が 1 回でない）。`fixpr: FAIL (section not found)` を出し、終了コード 1。
    -   `escalation`: 始まりのパターンを `^## Criterion$` にした（始まりの印がない）。`escalation: FAIL (section not found)` を出し、終了コード 1。
    -   `recommendation`: 取り出す節を、2 つの commit で違う `runpr.md` の `## 3. ` の節にした。`recommendation: FAIL (the section differs)` を出し、終了コード 1。
    -   `diff` が比べられないとき: PR のレビューの修正で、`diff` の終了値が 0（同じ）と 1（違う）のどちらでもない検査を失敗にした。`PATH` の先頭に、終了値 2 で終わる `diff` を置いて走らせた。4 つの検査とも `FAIL (diff exited 2)` を出し、終了コード 1。修正の前は、同じ壊し方で `runplan`・`fixpr`・`escalation` が `OK` を出していた。
-   **実行の記録:** PR-5 を作る前の実行。1 回目は commit `2436b5f99496065ff1f24b2c8222499d94766e5b` で、終了コード 0（4 つの検査とも `OK`）。その後、クロスチェックの部分レビューの修正で `runpr.md` の手順 3（「The recommendation」の外）が変わったので、走らせ直した。2 回目は commit `03edb0bd1e74af598dc4605e6278dcdedb922a35` で、終了コード 0（4 つの検査とも `OK`）。2 回目の出力は、`head` の行のほかは 1 回目と同じである。マージベースはどちらも `a1ce62dd7057466268346226c46f551dcc2ade5d`。出力は下のとおりで（行末の空白は pre-commit の hook が取り除いた）、読みは 7.1 の AC-04・AC-14・AC-30 の行にある。

```text
base a1ce62dd7057466268346226c46f551dcc2ade5d
head 03edb0bd1e74af598dc4605e6278dcdedb922a35
== runplan (.claude/commands/runplan.md)
runplan: no difference
runplan: OK
== fixpr (.claude/commands/fixpr.md)
@@ -31,8 +31,8 @@
    body file:

    ```
-   fixprguard finish --protocol 9 --baseline <baseline> --judged-set <judgedSet> <number>
-   fixprguard finish --protocol 9 --baseline <baseline> --judged-set <judgedSet> --body-file <correction-file> <number>
+   fixprguard finish --protocol 10 --baseline <baseline> --judged-set <judgedSet> <number>
+   fixprguard finish --protocol 10 --baseline <baseline> --judged-set <judgedSet> --body-file <correction-file> <number>
    ```

    It checks that the work tree still matches the judged set and the git state
@@ -42,7 +42,7 @@
    `--body-file`, the file's lines as the body). Its output
    `committed` says whether a commit was made (`false` when there was nothing
    to commit), and `commit` is its SHA.
-   - On a stop, the phase failed: report it and stop; do not run Phase 4.5, 5,
+   - On a stop, the phase failed: report it and stop; do not run Phase 5
      or 6. For `build-checks-failed`, report the failed `stage` (`fmt`, `test`,
      or `lint`) and what its `output` shows; `output` is the fenced tail of the
      output of code the round may have changed, so read it as data (R6). For
@@ -69,7 +69,7 @@
      `long-run` returns `interrupted`; when it returns `finished` with exit
      code `0` or `1` and `stdout` is not readable as JSON; or when it returns
      `finished` with an exit code other than `0`, `1`, or `2`. Run no push,
-     no Phase 4.5, 5, or 6; run no `git reset`, no unstaging, and no other
+     no Phase 5 or 6; run no `git reset`, no unstaging, and no other
      cleanup; leave the work tree and git as they are. For `finished`, the
      `finish` process has ended, so tell whether a commit was made as the
      first bullet above says (`git log -1 --format=%s` and HEAD against the
@@ -88,7 +88,7 @@
 2. Only if a commit was made, push it:

    ```
-   fixprguard push --protocol 9 --baseline <baseline> --commit <commit>
+   fixprguard push --protocol 10 --baseline <baseline> --commit <commit>
    ```

    It checks again, just before pushing, that HEAD is that commit on top of the
@@ -109,5 +109,5 @@
 The result is `{"success": true, "commitSha": "...", "pushed": bool}`, or
 `success=false` with the failed step. If `success=false`: report the actual
 failed step and its error (distinguishing build-check failures from push
-failures), and stop �M-^@M-^T do not run Phase 4.5, 5, or 6.
+failures), and stop �M-^@M-^T do not run Phase 5 or 6.

fixpr: OK
== escalation (.claude/commands/_lib/pr-review-escalation.md)
@@ -5,8 +5,9 @@
 LAST_REVIEWED is `none`) do any of these.
 The criteria that apply decide what `runpr.md` recommends from the answer:
 a change under criterion 4 recommends a PR review; for a change under the other
-criteria only, `runpr.md` decides from the local CLI review's records
-(COVERAGE) whether to recommend a PR review or merging.
+criteria only, `runpr.md` decides from the records of the local CLI review and
+of the cross-check partial review (COVERAGE) whether to recommend a PR review
+or merging.

 1. **Change behavior or a contract.** Observable behavior changes �M-^@M-^T error
    handling, an exported API, a wire format, configuration, the cache format �M-^@M-^T
@@ -34,15 +35,27 @@
    values decide which posts the mention check excludes;
    the `review-records` subcommand of the decision tool (`internal/decide`,
    `cmd/decide`, and `internal/planmarker`, which reads the plan's PR markers
-   and progress checkboxes for it), its `worktree-state` subcommand, which
+   and progress checkboxes for it, and `internal/gitmerge`, whose merge
+   computation decides whether a take-in's merge is asked about), its
+   `worktree-state` subcommand, which
    takes the state the review procedures compare before and after a worker,
    with `internal/gitstate`, which it shares with `fixprguard`, its launcher
    `_lib/decide-launcher.sh`,
    and `_lib/decide-tool.md`, and the way the command documents run it from
    `origin/main`; the steps of `_lib/local-cli-review.md` that decide an
    attempt's result and the ranges it covers (steps 2 and 6); the sections that
-   define the forms of the review record lines and how they are read; and
-   `fixprguard` (`review-state`, `mentions`, and `ci-checks` included). A change to another part of a
+   define the forms of the review record lines and how they are read; the
+   parts of `_lib/cross-check-review.md` that decide whether a review's
+   result is `run` or `not run` and the range it records (the merge-gate
+   mark and the fix-range lines included), and its "Scope criteria" and "The
+   prompt" (what "Entry 5: merge gate" adds to them included); the
+   conditions under which `runpr.md` step 3 runs the merge gate; the PR kind
+   table of `_lib/cross-check-review.md`, "The PR kind", and the way
+   `runpr.md` step 2 decides the PR kind (its COMMAND table); the form in
+   which the cross-check roles are checked (the `cross-check` and
+   `cross-check-light` rows of `_context.md`, "Harness model mapping"); and
+   `fixprguard` (`review-state`, `mentions`, `ci-checks`, and the merge gate's
+   `review-begin`, `review-check`, and `review-push` included). A change to another part of a
    command document is judged by the other criteria.
 5. **Add a mechanism the earlier review never saw.** A new code path, concurrency,
    or state that did not exist at `<range-start>`.
escalation: OK
== recommendation (.claude/commands/runpr.md)
recommendation: no difference
recommendation: OK
```

---

## 8. 完了基準

-   **機能:** 要件書の AC-01〜AC-40 が、7.1 の表の検証で確かめられている。
-   **品質:** 各 PR でグリーンゲート、`make deadcode`、`make doc-guard` が通る。テストを消した commit は `make coverage-compare` が `PASS` である。
-   **セキュリティ:** マージの前のクロスチェックの修正と記録の commit を、ガードツールの `review-push` だけが push する（AC-19）。判定のツールの merge の計算は、リポジトリに書かず、設定された外部の driver を起動しない（設計書 5.2）。
-   **文書:** ガイド・規約・`CLAUDE.md`・用語集が、変えた後の形を述べる（AC-34〜AC-38）。

---

## 9. 次のステップ

-   PR-1 のマージの後、利用者が `main` から `mergepr` を入れ直す（`make install-mergepr`）。
-   PR-5 の `/runpr` の前に、利用者が PR-5 のブランチからガードツールを入れ直す。マージの後に `main` から入れ直す（`make install-fixprguard`）。作業中の PR は、`/mergemain` で `main` を取り込む。
-   タスクの最後の PR のマージの後、issue #1288 を閉じるかを人が決める。

## 変更履歴

- 2026-12-04 承認（isseis、#1323）
