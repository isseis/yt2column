# 実装計画書：宣言したワークフローを staff が進め、手順ごとにワーカーへ依頼を送る

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-04 |
| Review date | 2026-12-04 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

[01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）を、レビューできる大きさの PR に分けて実装する。F-NNN・AC-NN は要件書の項番、「設計書 3.10」などは設計書の節を指す。本書は、要件書 6 章と設計書の冒頭で定めた用語（staff のサブコマンド、祖先の照合、worktree の排他、`staff-next` の排他、run、staff 稼働中の記録、staff の pane の記録、起動の定義、依頼の処理、送信の処理）を、同じ意味で使う。

既存のコードの `file:line` は、commit `ee2d1bbe2b6bebc40b708c36bacbf34c93901c8c`（`origin/main`。タスク 0143 の PR-6 までを含む）で確かめた。設計書の `file:line` は commit `13b7ee71` のもので、行番号がずれている箇所がある。

### 1.2. 実装の原則

-   **設計書を正とする:** 型の形、依頼の処理のフェーズの並び、記録の形、止めた理由の種類は設計書のとおりに作る。本書は、どの PR で何を作り、何で確かめるかを定める。
-   **chief の今の振る舞いを変える PR と、変えない PR を分ける:** 送信の処理の差し替えは、chief の送る入力・記録・停止を変えない PR（PR-4）に置く。送信の処理を通る既存のテストが、期待する値を変えずに通ることを、その確かめとする（ステップ 4-1）。
-   **ガードのテストが求める文書は同じ PR で直す:** `cmd/chief/docs_test.go` の `TestArchitectureValuesMatchTool`（`docs/dev/chief_architecture.md` の 5.1 のサブコマンドの表）、`TestDocumentedProtocolMatches`・`TestGuideProtocolMatchesTool`（`--protocol` とガイドの値の表）、`internal/pipeline/pipeline_test.go` の `TestPackageReferenceListsPackages`、`internal/devguard/skills_docs_test.go` の `skillCommands` は、コードと同じ PR で直さないと落ちる。`TestDocumentedProtocolMatches` は `staff.md` を含むすべてのコマンドの文書の `--protocol` を読むので、PR-7 の `staff.md` の番号は、PR-7 のマージのときの chief の番号と合っていなければならない。文書の直しは、それを求めるコードの PR に置く。
-   **`CLAUDE.md` の例外は、その例外の対象とするコードと同じ PR で直す:** 判定のツールの例外（`internal/modelpattern`）は PR-1、状況の表の例外の固定の語（ステップ 2-3）は PR-2、chief の画面の読み取りの例外の読む中身は PR-4 で直す。
-   **プロトコル番号:** chief の番号は PR-2 と PR-6 で、それぞれその時点の `origin/main` の値に 1 を足す（`CLAUDE.md` の「Protocol numbers」。本書は番号そのものを書かない）。PR-1・PR-3・PR-4・PR-5・PR-7・PR-8 で上げない理由は 1.3 の「PR の分け方」に書く。

### 1.3. 計画の際に決めたこと（2026-12-04）

次のうち、レビュアーと確認したものはそう書き、ほかは本書で決めた。

-   **PR の分け方:**
    -   **決定と理由:** レビュアーとは、設計書 8 章の 3 番目（staff の道具）を 2 つに分けることを決めた。1 つは送信の処理の差し替えと effort・質問への答えの読み取り（PR-4）、もう 1 つは staff のサブコマンドと `ask` の規則である。送信の処理の差し替えは、chief の今の送信すべてに効く変更なので、staff のサブコマンドと分けてレビューできるようにするためである。PR-4 は送信の処理の差し替え（ステップ 4-1）を先頭に置き、その後の読み取りと `/effort` の入力は呼び手が求めたときだけ働く。その後、PR の境界のレビューの指摘を受けて、次の 2 つをさらに分けた。のちに、実地の確かめの記録を PR-8 として足した（下の「実地の確かめ」）。PR は全部で 8 つになる。
        -   **モデルの ID のパターンの読み取りの移動（PR-1）:** 判定のツールだけを変え、振る舞いを変えない移動なので、chief の側（PR-2）から分けて先に置く。
        -   **staff の道具の部品（PR-5）とサブコマンド（PR-6）:** 祖先の照合、記録、`privatefile` の規則の変更、ワークフローの定義、入力の書き手は、サブコマンドがなくてもテストで確かめられる。セキュリティのゲートの部品を、12 のフェーズを持つ `staff-next` と分けてレビューできるようにする。`ask` の規則はサブコマンドと同じ PR-6 に置く（AC-39）。
    -   **プロトコル番号への当てはめ:** 設計書 3.14 は、staff のサブコマンドを足す PR が番号を上げる理由を、chief の送信と共有する送信の処理を変えることと、新しいサブコマンドと出力の型を足すことの 2 つとする。分けた後の PR-4 は、送信の処理の形を変えるが、約束も chief の副作用の条件（送る入力・記録・停止）も変えないので、`docs/dev/chief_architecture.md` の 4.4 により上げない。chief の送信が `step` に `effort` を書かず、新しい止めた理由を返さないことは、ステップ 4-3 のテストで確かめる。PR-5 はサブコマンドを足さず、約束を変えないので上げない。PR-5 が足す `paneinput.NewStaffRunpr` は chief が作りも送りもせず、`start` の片付けに足す記録の削除は 4.4 の副作用の条件（送る、自動で送る、workspace と worktree を作る、消す）に当たらない。PR-6 は、新しいサブコマンドだけなら 4.3 の 3 つの条件がそろうので上げなくてもよいが、設計書 3.14 の決定のとおり上げる。上げると、古い chief は番号の不一致で止まるので、人は `/staff` を使う PR-7 の前に新しい chief を入れ直すことになる。PR-1・PR-3・PR-7・PR-8 は chief の道具を変えない。
    -   **採らなかった案:** 設計書のとおり staff の道具を 1 つの PR にする案。PR が非常に大きくなり、送信の処理の差し替えとセキュリティのゲートの確かめが staff の新しい処理に埋もれる。パターンの読み取りの移動を chief の側の PR に入れ、staff の部品とサブコマンドを 1 つの PR にする 5 つの PR の案。chief の側の PR に振る舞いを変えない移動とリスクの高い送る口の変更が混ざり、staff の PR に祖先の照合と 12 のフェーズを持つ `staff-next` が混ざって、どちらもレビューできる大きさを超える。
    -   **ADR の判断:** ADR なし（PR の分け方で、タスクの中で閉じるため）。
-   **モデルの ID のパターンの読み取りを `internal/modelpattern` に移す（設計書 3.12。レビュアーと確認した）:**
    -   **決定と理由:** `internal/decide/harness_mapping.go` のパターンの型と照合（`:65-104` の `modelPattern`・`newModelPattern`・`matches`・`matchesAnyPattern`）、パターンの形の確かめ（`:334-352` の `isValidPatternCore`・`isLowerAlnum`・`isPatternBodyChar` と、`:256-278` の `validateMappingPattern` のうちリテラルと前方一致の形の確かめだけ）、長さの定数（`:16-18` の `maxLiteralPatternLen`・`maxPrefixPatternLen`・`maxSuffixLen`）を、依存のない新しいパッケージ `internal/modelpattern` に移し、判定のツールと chief が共有する。`validateMappingPattern` の表に固有の規則（`launchNone`・`-` の扱い・`errContextDoc`）は `internal/decide` に残す。`internal/decide/review_records.go:308` の `maxOverlapLenDiff` は、`internal/modelpattern` が公開する長さの定数から作る。依存がなく、判定のツールの launcher の `EXTRACT_PATHS`（`.claude/commands/_lib/decide-launcher.sh:49-58`）に 1 行足すだけで済むためである。
    -   **採らなかった案:** `internal/planmarker` に入れる案。計画書の読み取りという責務と合わない。
    -   **ADR の判断:** ADR なし（パッケージの置き場所で、タスクの中で閉じるため）。
-   **`git fetch` の取り直し（設計書 3.10。レビュアーと確認した）:**
    -   **決定と理由:** `staff-start` と `staff-next` の `git fetch origin main` が失敗したときは、5 秒おいて 2 回まで取り直し、それでも失敗したら「読めない」で止める。chief やワーカーの取得と ref のロックが重なる一時的な失敗で、ワークフローを止めないためである。
    -   **採らなかった案:** 取り直さずにすぐ止める案。
    -   **ADR の判断:** ADR なし（回数の値で、タスクの中で閉じるため）。

-   **設計書の決定の ADR-0055 への反映:**
    -   **決定と理由:** 設計書 3.8 は `staff.md` を Claude Code だけのコマンドとし、`.agents/skills/` に入口を作らないと決めた。これは、`chief` を除くすべての開発コマンドに入口を置くという [ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 2 を変えるのに、設計書の PR は ADR-0055 を直しておらず、設計書は理由を書いていない。本書で理由を記録し、ADR-0055 に論点 2・決定 5・採らなかった案・経緯を足し、決定 1 と決定 2 の対象から `staff` を除いた。理由は、staff の守り（`staff-start`・`staff-release` の `ask` の規則と、herdr の直接の呼び出しの拒否）が Claude Code の `.claude/settings.json` に頼り、Antigravity はこのファイルを読まないことである。
    -   **採らなかった案:** `staff` にもほかの開発コマンドと同じく入口を置く案。Antigravity から `/staff` を呼べるが、起動と解除の確かめと herdr の直接の呼び出しの拒否が効かない。
    -   **ADR の判断:** ADR-0055 を更新した（既存の ADR の決定を変えるため）。

-   **祖先の照合の親の一覧を OS ごとに分ける（設計書 3.3 を変えた。レビュアーと確認した）:**
    -   **決定と理由:** プロセスの ID から親への一覧は、macOS では絶対パスの `/bin/ps -A -o pid=,ppid=` で、Linux では外部のコマンドを走らせずに `/proc/<pid>/status` の `PPid:` の行で作る。たどり方と照合は共有する。本ツールは macOS での動作を第一とし、Linux でも動かすことを保つためである。Linux で `ps` を使うと、procps の入っていない環境や `ps` が busybox の環境で、staff が「照合に必要な値を読めない」（`unverifiable`）で起動を拒み、使えなくなる。`/proc` は標準ライブラリで読め、外部の依存を足さない。macOS では `/bin/ps -A -o pid=,ppid=` が、先頭の空白と空白で区切った 2 つの 10 進の整数の行を返すことを、本書を書くときに確かめた（`/bin/ps` は `-rwsr-xr-x root wheel`）。ほかの OS では `unverifiable` で拒む。
    -   **採らなかった案:** どの OS でも `/bin/ps` を使い、Linux では procps を入れた環境を前提として利用ガイドに書く案（procps のない環境で使えない。Ubuntu noble の procps の file list には `/usr/bin/ps` だけがあり、`/bin/ps` が読めるのは `/bin` が `/usr/bin` へのリンクの環境に限られる）。`golang.org/x/sys/unix` で macOS の `sysctl` を読む案（外部のモジュールを初めて足すことになり、ADR と depguard の変更が必要になるが、守りの強さは `/bin/ps` と変わらない）。標準ライブラリの `syscall` と `unsafe` で `sysctl` を呼ぶ案（`kinfo_proc` の配置を自分で定義することになり、壊れたときに気づきにくい）。
    -   **ADR の判断:** ADR なし（祖先の照合の読み方で、タスクの中で閉じるため）。

次の事項は、設計書が計画に委ねたもので、上の問いに当たらないものとして本書で決めた。

-   **`staff-next` の排他のディレクトリの名前:** 状態のディレクトリの下にある、worktree ごとのディレクトリのさらに下の `staff-next`（`internal/chief/records.go:1664-1690` の `creationDir` と同じ形）。
-   **出力の項目の名前:** 設計書 3.2.2 の表の「持つもの」を、そのまま英語の snake_case の項目にする。名前は PR-6 の実装で決め、`docs/dev/chief_architecture.md` の 5.1 に書き、ガードのテストでコードと比べる（ステップ 6-3）。
-   **実地の確かめ（設計書 7.4）の時期と対象（レビュアーと確認した）:**
    -   **決定と理由:** PR-7 のマージの後に、PR-6 のマージの後に入れ直した chief で、人が行う（ステップ 8-1）。対象は、次に開く実際のタスクの PR とし、マージまで進める。結果は PR-8 で本書の 7 章に書く。PR-7 の前に PR-7 のブランチから作った PR で確かめると、マージしたときに PR-7 の変更がレビューの前に `main` に入り、閉じて終えると設計書 7.4 の「マージまで」を満たさないためである。PR-7 は実地の確かめの前にマージされるので、確かめで見つかった不具合は別の PR で直す。
    -   **採らなかった案:** PR-7 のブランチから作った使い捨ての PR で確かめ、マージせずに閉じる案（設計書 7.4 と食い違う）。設計書 7.4 を閉じる形に直す案（マージの経路を実地で確かめられない）。

### 1.4. 既存コード調査結果

**使い回すもの（変えずに呼ぶ）:**

| 部品 | 場所 | 使い方 |
|---|---|---|
| PR の振り分けの区分 | `internal/fixprroute/classify.go:136` の `Classify` | fixpr の手順の送り先（設計書 3.10 のフェーズ 5） |
| 定義の一致の確かめ | `internal/chief/conflict.go:623` の `compareDefinitions`、`internal/chief/fixpr.go:19` の `fixprDefinitionPaths` | fixpr の手順のガード（設計書 3.10 のフェーズ 6） |
| 変更のない worktree の確かめ | `internal/chief/fixpr.go:229` の `workTreeUnchanged`（`work_tree_dirty`） | AC-01 の条件 6、設計書 3.10 のフェーズ 6 |
| 未解決のスレッドの数 | `internal/chief/threads.go:64` の `ReadUnresolvedThreads` | 設計書 3.10 のフェーズ 3・12、AC-07 |
| `/fixpr` の入力 | `internal/chief/paneinput/paneinput.go:424` の `NewFixpr` | fixpr の手順のコマンド |
| PR の番号の型 | `internal/fixprguard/types.go:128` の `PRNumber`（9 桁まで。`:27`） | `--pr` の形、`NewStaffRunpr` |
| Herdr の pane の一覧とプロセス | `internal/chief/herdr.go:679` の `parsePaneList`、`:751` の `parsePaneProcessInfo`、`:805` の `processes` | 祖先の照合、staff の pane の記録の確かめ |
| 報告の控え | `internal/chief/detail.go:662` の `keepPaneReport` | Claude Code の pane への `/clear` の前（AC-14） |
| モデルの切り替えの確かめ | `internal/chief/send.go:685` の `awaitModel`、`internal/chief/screen_transcript.go:46` の `readModelSwitch` | `/effort` の確かめの手本 |
| 排他 | `internal/cachelock`（`internal/chief/records.go:1690` で使用）、`internal/chief/records.go:664` の `WorkspaceRecords.Lock` | `staff-next` の排他、worktree の排他 |
| 記録の作成と読み取り | `internal/privatefile/privatefile.go:314` の `Create`・`:226` の `Read`、`internal/strictjson` | staff の記録（strict に読む） |

**変えるもの:**

| 場所 | 今 | 変えること | PR |
|---|---|---|---|
| `internal/decide/harness_mapping.go`（1.3 の範囲） | パターンの読み取りと照合を持つ | `internal/modelpattern` へ移し、そこを呼ぶ | PR-1 |
| `internal/chief/routing.go:21-24`・`:79-128` の `ParseRouting`・`:130-170` の `parseRoutingRow` | 4 列の見出し | 5 列、Effort、staff の行（`StaffRoute`） | PR-2 |
| `internal/chief/paneinput/paneinput.go:239-360`（Claude のモデルを `opus`・`sonnet` に限るのは `:252-275`） | `ClaudeModel`・`Route` に effort がない | `ClaudeEffort`、`Route` の effort、`/runpr` の引数の読み取り（PR-2）、`SwitchEffort`（PR-4）、`NewStaffRunpr`（PR-5） | PR-2・4・5 |
| `internal/chief/send.go:265-291` の `sendContext` | `PaneWriter` と `HeldWorkspace` を直に持ち、送信の処理（`:518`〜`:604`）がそれを直に呼ぶ | 送信の処理が `sendRecorder`・`promptWriter` を通す形（ステップ 4-1） | PR-4 |
| `internal/chief/send.go:188-203` の `SentStep` | `/effort` の入力がない | `StepEffort` | PR-4 |
| `internal/chief/send.go:251-255` の `pollAttempts` | 15 秒をすべての入力の待ちで共有 | コマンドの後の始まりの待ちだけ、送信の処理に渡す値の項目にする（設計書 3.10.1 の「引数」。ステップ 4-1） | PR-4 |
| `internal/chief/screen_opencode.go:340-401` の `openCodePrompt` | 最後の ` · ` の後を捨てる | `Screen.OpenCodeEffort` に返す | PR-4 |
| `internal/chief/screen_transcript.go` | effort の記録、答えの見分けを読まない | 読み取りを足す（設計書 3.11.1・3.11.2） | PR-4 |
| `internal/chief/running.go:51-65` の `validRunningArg` | `/runpr` の引数は PR の番号だけ | `paneinput` の `/runpr` の引数の読み取りを呼び、`<PR> --staff` も受け付ける | PR-2 |
| `internal/chief/send.go:380` の `targetPane`、`running.go`、`conflict.go` の `anyMergemainRunning`、リセットの対象 | staff の pane を知らない | 確かめた staff の pane を外す | PR-2 |
| `internal/chief/request.go:448` の `settleHeld` | 排他の中でエージェントを読み直す | その後で staff 稼働中を読み直し、あれば送らない。送る口（`request.go:253` の送信、`relay.go:199`、`resetoffer.go:133`、`autosend.go:714`、`conflict.go:679`、`request.go:512` の作成の後の送信）はどれも `holdWorkspace` か `settleHeld` を通る | PR-2 |
| `state.go`・`snapshot.go`・`pending.go`・`table.go`・`removal.go` | 同上 | 行の印、選択肢を作らない、削除の候補にしない | PR-2 |
| `internal/chief/records.go:1086` の `cleanup` | staff の記録を知らない | 依頼の記録・待ちの記録・run の終わりの記録の片付け | PR-5 |
| `internal/chief/runner.go:78-136` | herdr・git・gh だけ | 絶対パスの `ps` を走らせる口（macOS の親の一覧だけが使う） | PR-5 |
| `internal/chief/herdr.go:465-520` の `PaneWriter` | chief の workspace を拒む | `StaffPaneWriter` を新しい `internal/chief/staff_send.go` に足す | PR-5 |
| `internal/privatefile` | 上書きしない作成（`Create`）だけ | 所有者だけが読める一時のファイルからの rename による置き換え（`Replace`） | PR-5 |
| `internal/chief/construction_test.go:20` の `guardedTypes` | 今の型だけ | 新しい型を、その型を足す PR で足す（下の「型の構築の経路」） | PR-2・5 |
| `cmd/chief/main.go:163-230` | どのサブコマンドも `ResolveOwner` を通り、`start` 以外はロックの持ち主を確かめる | staff のサブコマンドはその前で振り分け、どちらも行わない（設計書 3.2.1） | PR-6 |
| `.claude/commands/runpr.md` | staff mode がない | 設計書 3.7.2 | PR-3 |

**ガードのテストへの影響（同じ PR で直すもの）:**

-   `cmd/chief/docs_test.go:334` の `TestDocumentedInvocationsParse` は、コマンドの文書の chief の呼び出しが読めることと、`/chief` の定義（`chief.md`）が `subcommandFlags` のすべてのサブコマンドを呼ぶことを求める。`:538` の `TestSettingsAsksBeforeRemove` は、chief の `ask` の規則を `remove` の 1 つに限る。PR-6 で staff のサブコマンドと 2 つの `ask` の規則を足すので、この 2 つのテストを直す（ステップ 6-2）。PR-7 で、`staff.md` と利用ガイドの呼び出しを確かめる形を足す（ステップ 7-1）。
-   `cmd/chief/docs_test.go:600` の `TestArchitectureValuesMatchTool` は、`chief_architecture.md` の 5.1 の表とサブコマンドの一覧を比べるので、PR-6 で 5.1 に 3 行を足す。
-   `internal/devguard/skills_docs_test.go:29` の `skillCommands` は、`chief` だけを Antigravity の入口の対象から外す。PR-7 で `staff` も外す。
-   `internal/devguard/settings_test.go:22-35` の `unpromptedWords` は、chief が herdr・git・gh だけを走らせることを前提に `chief` を確認なしで許す。PR-6 で chief のサブコマンドが macOS では `/bin/ps` も走らせるので、その前提の説明に `ps` が読み取りだけで絶対パスで走ること（Linux では走らせず `/proc` を読むこと）を足し、`network_test.go` のサブコマンドごとのコマンドの確かめに `ps` を足す（許す語は変えない）。
-   `internal/chief/network_test.go` は、サブコマンドごとに走らせてよい外部のコマンドを確かめる。PR-6 で staff のサブコマンドと `ps` を足す。
-   `internal/pipeline/pipeline_test.go:633` の `TestPackageReferenceListsPackages` は、PR-1 で `internal/modelpattern` の行を求める。
-   `internal/devscripts/decide_launcher_test.go` は、launcher の `EXTRACT_PATHS` と判定のツールの依存を合わせる。PR-1 で `internal/modelpattern` を足す。
-   `internal/chief/running_test.go:77` の `TestRunningCommandTextMatchesThePaneInput` は、作業中のコマンドの読み取りと `paneinput` の構築子の文を合わせる。PR-5 で `NewStaffRunpr` の行を足す。
-   `internal/chief/construction_test.go:20` の `guardedTypes` は、構築子だけが作ってよい型を挙げ、その型を足す変更で足す決まりである（下の「型の構築の経路」）。
-   `internal/godepstest/godepstest_test.go:120` の `TestCheckNonStandardExact` は、`internal/decide` の非標準の依存の一覧を固定して比べる。PR-1 で `internal/modelpattern` を足す。

**型の構築の経路（設計書 3.1 の型での振り分け）:** 振り分けに使う新しい型は `internal/chief` に置き、葉のパッケージへは移さない。型が `internal/chief` の記録・Herdr・送信の処理と結びつくためである。代わりに、パッケージの中のすべての複合リテラルと項目への代入を調べる今のガード（`internal/chief/construction_test.go` の `guardedTypes`）に、それぞれの型とその唯一の構築子を足す。対象は、staff の行（`StaffRoute`。ステップ 2-1）、staff の pane の記録の確かめの結果（ステップ 2-2）、祖先の照合の結果を型で表すときはその型（ステップ 5-1）、ワークフローの定義の型（`StaffWorkflow`・`StepSpec`・`Transition`。ステップ 5-3）、`StaffPaneWriter` と staff の記録の書き手（ステップ 5-4。送信の間に変わる値は守らない別の型に持たせる）である。`paneinput.Command` と `paneinput.Prompt` は今のとおり葉のパッケージの構築子だけで作られ、`StaffPaneWriter` は `paneinput.Prompt` だけを受け取る（設計書 3.10.1）。

### 1.5. 実装の際に決めたこと（2026-12-08）

-   **依頼の終わりの判定（AC-08a、設計書 3.10 のフェーズ 11。ステップ 6-4）:**
    -   **決定と理由:** 依頼が終わったとするのは、送り先のエージェントが入力を待つ状態に戻り、質問で止まっておらず、そのエージェントが始めたバックグラウンドの実行が 1 つも残っていないときとする。Claude Code の pane では、送ったセッションの transcript で、ハーネスが書くバックグラウンドの実行の始まりのすべてに、終わりの通知か止めた記録があることを確かめる。OpenCode の pane では、バックグラウンドの実行が残っていることを示す画面の表示を、PR-6 の実装の前に人が見本を採って確かめ、その表示で判定する。理由は、Claude Code も OpenCode も、長い実行（`fixprguard finish`、CI の待ち、ビルドの確かめ）をバックグラウンドで動かし、その間は応答を終えて入力を待つ状態に戻るためである（`.claude/commands/_lib/harness-claude.md` の 11、`.claude/commands/_lib/harness.md` の OpenCode の 11）。入力を待つ状態だけで判定すると、コマンドの途中を終わりと読み、`/fixpr` の途中で止めて staff 稼働中を解くか、まだ動いているセッションに次の依頼を打つ。transcript の記録はハーネスが書くもので、ワーカーの報告の文ではないので、結果の種類を報告の文で決めないこと（ADR-0058）と食い違わない。記録の形が読めないときは、終わったとしない（上限で時間切れとして止める。止める側）。
    -   **採らなかった案:** コマンドの最後の報告の形（`/runpr` の NEXT、`/fixpr` の Final report）で判定する案。ワーカーの報告の文で終わりを決めることになり、`fixpr.md` に決まった行を足す必要もある。先に Herdr の状態を観測してから方式を決める案。
    -   **ADR の判断:** [ADR-0058](../../dev/adr/0058-staff-workflow.md) を更新する（依頼の終わりの読み方は、staff の振る舞いと chief の読み取りの範囲を縛るため）。
-   **依頼の途中のセッションの交代（AC-08a、設計書 3.10 のフェーズ 11。ステップ 6-4）:**
    -   **決定と理由:** 依頼の終わりを待つ間に、送り先の pane のセッションが送ったときのものから替わったとき（人の `/clear` など）は、終わりとせず「人の入力」を理由に止め、staff 稼働中と依頼の始めの記録を残す。送ったときのセッションが分かる送り先（Claude Code）で確かめる。理由は、新しいセッションの入力待ちを元の依頼の終わりと読むと、人が途中で取り消した依頼を終わったものとしてワークフローを進めるためである。
    -   **採らなかった案:** セッションが替わっても終わりと読み、PR の状態から次を決める案。
    -   **ADR の判断:** ADR-0058 を更新する（上と同じ決定の一部）。
-   **送る前のバックグラウンドの実行（AC-15、設計書 3.10 のフェーズ 7 と 9。ステップ 6-4）:**
    -   **決定と理由:** 設計書 1.5 の同じ名前の項目のとおり、送る前にも staff の pane を除くエージェントのバックグラウンドの実行の残りを確かめ、`staff-release` には課さない。PR #1365 のレビューで、人が先に走らせたコマンドの実行が残るセッションに staff が `/clear` と次の依頼を打つことが見つかったためである。
    -   **採らなかった案:** `staff-release` でも確かめる案。確かめずに、残る危険として書く案。
    -   **ADR の判断:** ADR-0058 を更新する。
-   **終わりの通知の後のターン（AC-08a・AC-15。ステップ 6-4）:**
    -   **決定と理由:** 設計書 1.5 の同じ名前の項目のとおり、届けられた終わりの通知の後に `turn_duration` の行がまだないときは、実行が残るものとして読む。
    -   **採らなかった案:** 送り先の読み直しだけで閉じる案。
    -   **ADR の判断:** 更新しない（読み方の細部）。

## 2. 実装の手順 (Implementation Steps)

### フェーズ 1: モデルの ID のパターンの読み取りを共有のパッケージへ移す

判定のツールの振る舞いを変えない移動だけを、chief の変更の前に置く（1.3 の決定）。

#### ステップ 1-1：モデルの ID のパターンの読み取りを共有のパッケージへ移す

-   **変えるファイル:** `internal/modelpattern/`（新）、`internal/decide/harness_mapping.go`・`harness_mapping_test.go`・`high_review.go`、`internal/decide/review_records.go`（`maxOverlapLenDiff`）、`internal/godepstest/godepstest_test.go`、`.claude/commands/_lib/decide-launcher.sh`、`docs/dev/conventions/package_reference.md`、`CLAUDE.md`（判定のツールの例外）
-   [x] `internal/decide/harness_mapping.go` のパターンの形の確かめと照合（1.3 の範囲）を `internal/modelpattern` に移し、`internal/decide` から呼ぶ。`internal/decide` の振る舞いは変えない。
-   [x] パターンの形と照合のテストを `internal/modelpattern` へ移す。`internal/decide/harness_mapping_test.go` には表の読み方のテストを残す。移動は 2 つのコミットに分ける。coverage-compare は、HEAD にだけある関数（`internal/coveragecompare/classify.go:93-102`）と、書き換えた行を持つ関数（`:159-164`）があると `STOP unmatched` で終わり、`PASS` にならないためである（`judge.go:115-117`）。
    -   **1 つ目のコミット:** `internal/modelpattern` とそのテストを足し、`internal/decide` の呼び出しをそこへ向ける。`internal/decide` のテストは消さない。そのテストが直に呼ぶ unexported の関数は、`internal/modelpattern` を呼ぶだけの薄い関数として `internal/decide` に残す。
    -   **2 つ目のコミット:** 移した重複のテストと、1 つ目のコミットで残した薄い関数だけを消す。関数をまるごと消す差分は、coverage-compare が消えた関数として挙げる（`classify.go:110-111` の `rangeDeleted`）。`make coverage-compare BASE=<1 つ目のコミット>` の通った出力を、このコミットのメッセージと PR の説明に書く（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。
    -   coverage-compare は移した関数を移す前と後で比べないので、移す前と後のテストの場合の名前を対にした一覧を 2 つ目のコミットのメッセージに書き、落とした場合がないことを示す。
-   [x] launcher の `EXTRACT_PATHS` に `internal/modelpattern` を足す。
-   [x] `package_reference.md` に行を足す。`CLAUDE.md` の「Declare, don't infer」の判定のツールの例外に、パターンの読み取りが `internal/modelpattern` にあることを書く。
-   **完了の条件:** `make test` と `make lint` が通る（`TestPackageReferenceListsPackages` と launcher のテストを含む）。2 つ目のコミットの coverage-compare が `PASS` で終わる。

### PR-1 作成ポイント: model pattern package

**対象ステップ**: 1-1

**推奨タイトル**: `refactor(0149): モデルの ID のパターンの読み取りを internal/modelpattern へ移す`

**レビュー観点**: 移した後も判定のツールの「Harness model mapping」の読み方と照合が変わらないこと / テストの移動を coverage-compare で確かめたこと / launcher の `EXTRACT_PATHS` と `package_reference.md` に新しいパッケージがあること

**実装モデル要件**: low

**判定理由**: どのトリガーにも当たらない。ステップ 1-1 は振る舞いを変えない移動で、手順も決まっている。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1338
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: chief の側（送り先の表、staff の記録の読み取り、chief が送らない条件）

設計書 8 章の 1 番目。staff が送り始める前に、chief が staff 稼働中の workspace に送らないことを入れる。リスクの高い送る口の変更（ステップ 2-4・2-5）を、表と状況の表の変更の後に置く。

#### ステップ 2-1：送り先の表に Effort の列と staff の行を足す

-   **変えるファイル:** `internal/chief/paneinput/paneinput.go`・`paneinput_test.go`、`internal/chief/routing.go`・`routing_test.go`、`.claude/commands/_context.md`、送り先の表の 4 列の行を書き換える今のテスト（`internal/chief/send_test.go:868`、`snapshot_test.go:296`・`:470`、`fixpr_test.go:408`、`autosend_test.go:211` の `claudeRunprContext`）と、行の欄を差し替える `routing_test.go:31-45` の `rowWithCell`（`conflict_test.go:1233`、`conflict_manual_test.go:90`・`:281`・`:291` が呼ぶ）
-   [x] 今のテストのうち、`_context.md` の 4 列の行を `strings.Replace` で書き換えるもの（上の 5 か所）を 5 列の行に合わせる。書き換えで文が実際に変わったことを確かめる処理は、`snapshot_test.go:470` だけが持たないので、そこに足す（書き換える行が見つからず、元の表のまま通ってしまうのを防ぐため。ほかの 4 か所はすでに持つ）。`rowWithCell` は 5 つの欄を受け付け、最後の欄（Effort）の後に ` |` を付ける形にする。これは型と形だけの書き換えで、期待する値は変えない。
-   [x] `paneinput` に `ClaudeEffort`（`low`・`medium`・`high`・`xhigh`・`max`）を足し、`Route` に effort を持たせる（OpenCode は状態行と比べる語か「なし」）。
-   [x] `ParseRouting` を 5 列の見出しと区切りだけを受け付ける形にし、Effort の値と staff の行（`StaffRoute`。Model は `internal/modelpattern` の文法）を設計書 3.12 のとおり読む。staff の行のエージェントが Claude Code でないことは表を読めない理由にしない。
-   [x] `_context.md` の「Command routing」の表に Effort の列（決定 6 の値）と staff の行（`claude-haiku-*`、`-`）を足し、説明の行の数を 13 に改め、Effort の列と staff の行の Model の文法を書く。
-   [x] 変えた `_context.md` に対して、`internal/planmarker`・`internal/decide` の旧値の読み方と「Harness model mapping」の読み方のテストが通ることを確かめる（設計書 3.12 の最後の項）。
-   [x] `StaffRoute` を `guardedTypes` に足す。
-   [x] `_context.md` の差分が、表の見出し・区切り・Effort の欄・staff の行・説明の行に限られることを、7 章の「差分の記録（AC-06a）」に書く。
-   **完了の条件:** `routing_test.go` に、5 列の表、Effort の値（Claude Code の行の `-` を拒むこと、OpenCode の行と staff の行の `-` を受け付けること、staff の行の `-` 以外の値を拒むことを含む）、staff の行の文法、知らない値の拒み、chief の行の送り先が変わらないこと（staff の行の Model が `haiku` の形でも）の場合がある。

#### ステップ 2-2：staff 稼働中の記録と staff の pane の記録を読む

-   **変えるファイル:** `internal/chief/staff_records.go`（新）・`staff_records_test.go`（新）
-   [x] `staff-active.json`・`staff-pane.json` の形（設計書 3.6 の表）を型にし、`internal/strictjson` で読む読み取りを作る。利用者のものでないファイル、`0600` でないファイル、シンボリックリンク、知らない項目・重なった項目・UTF-8 でない文字列、`recordLimit` を超えるものは読めないとする。
-   [x] chief の側の判定を作る。staff 稼働中（ある・ない・読めない）と、staff の pane の記録の確かめ（設計書 3.6.2 の 5 つの場合：外す・pane がない・エージェントがいない・プロセスが違う・読めない）。`herdr pane list` が読めないときは、pane がないとしない。
-   [x] staff の pane の記録の確かめの結果の型を `guardedTypes` に足す。
-   **完了の条件:** 読み取りと判定のテストが、設計書 3.6.2 の各場合と、読めない記録の各形（`recordLimit` ちょうどと 1 バイト超えを含む）を持つ。

#### ステップ 2-3：行、状況の表、人の判断を待つもの、削除

-   **変えるファイル:** `internal/chief/state.go`・`snapshot.go`・`table.go`・`pending.go`・`removal.go`・`output.go`・`records.go`（`isRecordFile`・`ClearRecords`。staff の pane の記録を消す記録に加える）と、それぞれのテスト、`CLAUDE.md`（状況の表の例外の固定の語）
-   [x] 設計書 3.13 の表のうち、行の組み方、状況の表、人の判断を待つもの（自動送信が提案に戻したものを含む）、削除の候補と削除、実行中の示し方を実装する。workspace を消し終えたら、staff の pane の記録も消す。実行中の示し方のうち、ワーカーの `/runpr <PR> --staff` を作業中のコマンドとして読むことと staff の pane を読む pane から外すことは、ステップ 2-5 で作る。
-   [x] `table.go` に足す日本語の固定の語（「staff 稼働中」、実行中の欄で staff の pane だけが動いていることを示す語、staff の pane のプロセスが記録と違うことを示す語）を挙げ、それぞれを `CLAUDE.md` の「Go Idioms」の状況の表の例外のどの種類（状態の語、凡例、実行中のコマンドを決められない理由など）に当たるかを決める。どれにも当たらない語があれば、例外の一覧に足す。日本語の語は `table.go` と `table_test.go` だけに置く。
-   **完了の条件:** `table_test.go`・`pending_test.go`・`removal_test.go` に staff 稼働中の行の場合がある。質問で止まったワーカーの行は今のとおり急ぎの行になる。

#### ステップ 2-4：chief が staff 稼働中の workspace に送らない

-   **変えるファイル:** `internal/chief/request.go`（`settleHeld`）と、送る口のテスト（`send_test.go`・`relay_test.go`・`resetoffer_test.go`・`autosend_test.go`・`conflict_test.go`・`create_send_test.go`）
-   [x] `settleHeld`（`request.go:448`）で、worktree の排他の中でエージェントを読み直した後に、staff 稼働中を読み直す。あれば `staff_active`、読めなければ `staff_unreadable` で送らない（AC-35〜AC-37、設計書 3.5）。送る口（1.4 の表）はどれもここを通るので、読み直しは 1 か所に置き、自動送信とコンフリクトの自動送信にほかの呼び出しを足さない（どちらも `autosend.go:714`・`conflict.go:679` で `holdWorkspace` を通る）。
-   [x] staff の pane の記録の pane が Herdr にないときは、同じ場所で記録を消す（設計書 3.6.2）。
-   **完了の条件:** 6 つの送る口（送信、中継、リセット、自動送信、コンフリクトの自動送信、作成の後の送信）のそれぞれに、staff 稼働中で送らない場合と、読めない記録で送らない場合のテストがある。記録がないときの今のテストは変えずに通る。

#### ステップ 2-5：staff の pane を候補と作業中のコマンドの読み取りから外す

-   **変えるファイル:** `internal/chief/send.go`（`targetPane`）・`running.go`・`conflict.go`（`anyMergemainRunning`・`recheck`）・`request.go`（`settleHeld`・手動の `/mergemain`）・`fixpr_send.go`・`reset.go`（リセットの対象）・`paneinput/paneinput.go` と、それぞれのテスト
-   [x] ステップ 2-2 の判定で「外す」になった pane を、送り先とリセットの候補にも、作業中のコマンドを読む pane にも数えない（AC-36a）。プロセスが違うとき、staff の pane の記録を読めないときは、その workspace に送らず、行を要確認にする（設計書 3.6.2）。記録とプロセスの確かめは、送る口ではステップ 2-4 の排他の中の読み直しの後に読む（設計書 3.5）。
-   [x] 外す pane は、`targetPane` などが最後に使うエージェントの一覧に当てる。`settleHeld` の後にエージェントの一覧を読み直す送る口が 3 つあり（`request.go:384-390` の手動の `/mergemain`、`fixpr_send.go:65-70` の `/fixpr`、`conflict.go:730-737` のコンフリクトの自動送信の `recheck` が `loc.ws` を置き換える）、`settleHeld` で外しただけでは読み直しが staff の pane を候補に戻すためである。エージェントの一覧を読んで staff の pane の確かめを当てる 1 つの関数を作り、`settleHeld` とこの 3 か所はそれを呼ぶ。確かめの結果（外す・プロセスが違う・読めない）は読み直すたびに作り直し、前の結果を使い回さない。
-   [x] `/runpr` の引数（PR の番号か `<PR> --staff`）を読んで PR と種類の型を返す読み取りを `paneinput` に足し、`validRunningArg` がそれを呼んで、作業中のコマンドとして `/runpr` を示すようにする（設計書 3.7.1）。文字列を読む処理を `running.go` に置かず、PR-5 の `NewStaffRunpr` と同じパッケージに置くためである。
-   **完了の条件:** `send_test.go`・`reset_test.go`・`running_test.go`・`autosend_test.go` に、記録がある場合（外す、プロセスが違う）と記録を読めない場合を足す。上の 3 つの送る口（手動の `/mergemain`、`/fixpr`、コンフリクトの自動送信）には、確かめた Claude Code の staff の pane があり、Claude Code のワーカーの pane がない workspace で、staff の pane に何も打たない場合を `conflict_manual_test.go`・`fixpr_test.go`・`conflict_test.go` に足す。今の場合は変えずに通る。

#### ステップ 2-6：プロトコル番号と文書

-   **変えるファイル:** `internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/chief_architecture.md`
-   [x] chief の `Protocol` を `origin/main` の値 + 1 にし、`chief.md` のすべての `--protocol` とガイドの値の表を合わせる。
-   [x] `chief.md` に、staff 稼働中の行の示し方と、送る選択肢がないことを書く。
-   [x] `chief_architecture.md` の 3.5 の判定の表に chief の送らない条件を、6.4 の記録の表に staff 稼働中の記録と staff の pane の記録の行を足す。5.4.4 の `RowOutput` に staff 稼働中と staff の pane のプロセスの項目と、staff の pane だけが動くときの実行中の値を、5.4.16 の `ActionOutput` の `reason` に `staff_active` と `staff_unreadable` を、6.6 の `remove` が消す記録に staff の pane の記録を足す（`chief_architecture.md` の冒頭の、述べる事柄を変える PR は同じ PR で直すという規則）。
-   [x] ガイドに、新しい chief を入れ直すまで新しい表を読めないことを書く（要件書 4.4）。
-   **完了の条件:** `make test`・`make lint`・`make deadcode` が通る。

### PR-2 作成ポイント: chief side of staff

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6

**推奨タイトル**: `feat(0149): chief が staff 稼働中の workspace に送らず、送り先の表に Effort の列と staff の行を足す`

**レビュー観点**: 6 つの送る口がどれも排他の中で staff 稼働中を読み直すこと / staff の pane の記録を Herdr の前面のプロセスで確かめてから候補を外すこと / 5 列の表で chief の行の送り先が変わらないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 2-4・2-5 は排他の中の読み直しと記録で候補を変える判定で、並行と状態の組み合わせの危険が高く、軽いモデルでは送る口の 1 つの漏れや、読めない記録を送る側に倒す誤りが起きやすい。表の形の変更（ステップ 2-1）は入れ直すまで古い chief を止めるが、段階的な移行の手順を持たず入れ直しだけで済むので、`high` のトリガーには当たらない。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1343
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: `/runpr` の staff mode

設計書 8 章の 2 番目と 3.7.2。

#### ステップ 3-1：`fixpr` を名指す行を挙げて分ける

-   **変えるファイル:** 本書（7 章の記録）
-   [x] 実装のときの `runpr.md` から、(1) `fixpr` を含むすべての行と、(2) AC-20 が挙げる場面（未解決のスレッドの直し、deferred・除外・変わったスレッド、想定外の著者のスレッドの名指し）を扱う節のすべての行を挙げる。(2) の節は見出しで決める。行番号は merge-base の `runpr.md` のもので、merge-base の commit の ID と、挙げるのに使ったコマンドとその出力の行数を記録する。`main` を取り込んで merge-base が動いたときは、挙げ直す。
-   [x] 挙げた行ごとに「staff mode の規則で止まる箇所」「止まる箇所ではない」のどちらかと、その理由を、7 章の「差分の記録（AC-20）」に書く（設計書 3.7.2 の「当たる箇所」は、この分類を `diff` の確かめで記録すると定める）。
-   **完了の条件:** 記録の表に、挙げたすべての行がある。

#### ステップ 3-2：`runpr.md` に staff mode を足す

-   **変えるファイル:** `.claude/commands/runpr.md`
-   [x] step 1 の引数の解き方に `<PR 番号> --staff` の形を足す。
-   [x] `/runpr` の宣言の段落の後に、staff mode の段落を 1 つ足す（設計書 3.7.2 の「止まる 1 つの規則」）。マージの質問は今のとおり人に尋ねる（AC-21）。
-   [x] ステップ 3-1 で「止まる箇所」とした行のうち、段落の規則だけでは止まる場所が読み取れない行があれば、その行から段落への参照を足す。
-   **完了の条件:** `make doc-guard` が通る。7 章の「差分の記録（AC-20）」と「差分の記録（AC-22）」を書く。

### PR-3 作成ポイント: runpr staff mode

**対象ステップ**: 3-1 / 3-2

**推奨タイトル**: `feat(0149): /runpr に staff mode を足し、未解決のスレッドで fixpr を走らせずに止める`

**レビュー観点**: `fixpr.md` を走らせる箇所と `fixpr` の報告から扱う箇所を 1 つも漏らさず止めること / staff mode でない実行の手順の文が変わっていないこと / マージの質問は今のとおり人に尋ねること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 3-1・3-2 は、止まる箇所を 1 つでも挙げ漏らすと、staff のワークフローの中で軽いワーカーがスレッドを直してしまう。リスクが高く、軽いモデルでは deferred の質問や除外の扱いの見落としが起きやすい。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1346
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-3 の自動送信を `hold` にするのは、PR-2 のマージの後に、人が新しい chief を `main` から入れ直す必要があるためである。

### フェーズ 4: 送信の処理の差し替えと、effort と質問への答えの読み取り

設計書 8 章の 3 番目のうち、chief の送る入力を変えない部分（1.3 の決定）。送信の処理の差し替え（ステップ 4-1）を先頭に置き、その後に staff だけが使う読み取りと `/effort` の入力を足す。

#### ステップ 4-1：送信の処理を、記録の書き手と入力の書き手を受け取る形にする

-   **変えるファイル:** `internal/chief/send.go` と、そのテスト
-   [x] 設計書 3.10.1 の `sendRecorder` と `promptWriter` を足し、送信の処理（`send.go` の `run`・`prompt`・`fail` と、待ちの処理）が、記録と入力をこの 2 つだけを通して書く形にする。送信の処理が今 `HeldWorkspace` と `PaneWriter` を直に呼ぶ箇所は次の表のとおりに移す（commit `ee2d1bbe`）。

    | 今の呼び出し | 移す先 |
    |---|---|
    | `send.go:518` の `BeginSend` | `sendRecorder` の始め |
    | `send.go:564` の `Prompt` | `promptWriter` |
    | `send.go:587` の `removePaneSkips`（最初の入力の後） | chief の書き手の `Prompt`（`promptWriter`）。最初の入力が通った直後に行い、今と同じく待ちの前に消す。`StaffPaneWriter` は行わない |
    | `send.go:570` の `EndSend`（最初の入力の前に書き手が拒んだとき） | `sendRecorder` の取りやめ（`abort`） |
    | `send.go:600` の `Stop` と `:604` の `EndSend`（`fail` の中） | `sendRecorder` の失敗 |
    | `send.go:550` の `EndSend` と、終わりを書けないときの `:554` の `Stop` | `sendRecorder` の終わり |

-   [x] 表にない新しい呼び出しとして、各入力の待ち（`send.go:537` の `s.await`）が入力を確かめた後に、`sendRecorder` の `typed` を、その入力の種類と、そのときの pane のエージェントのセッションを渡して呼ぶ（設計書 3.10.1）。staff の書き手は、これで `/clear` の後のセッションと打った入力の並びを依頼の記録に残す。chief の書き手の `typed` は何も書かない。`removePaneSkips` を `typed` へ移さないのは、`Prompt` が通って待ちが失敗した送信でも、今は打たれた pane の飛ばしたリセットを消しており、PR-4 でこれを変えないためである。

-   [x] `sendContext` は、送信の処理の外の chief の処理（`relay.go:218` の中継、`reset.go:274` の `offerSkip`、`request.go:528` の `resetMaker`、`autosend.go:871` の読み直し）のために、今のとおり `HeldWorkspace` と `PaneWriter` を持つ。送信の処理を呼ぶときに、`HeldWorkspace` と `PaneWriter` を包んだ chief の書き手を渡す。中継は今の `BeginSend`・`SendKeys`・`EndSend` をそのまま使い、失敗のときに呼ぶ `fail`（`relay.go` の `StepKey` の失敗）には chief の書き手を渡して、停止を書いてから終わりを書く今の順を保つ。このため `sendContext` を作る箇所（`request.go:299`・`:410`・`:519`、`fixpr_send.go:110`、`relay.go:208`、`resetoffer.go:191`、`autosend.go:734`、`conflict.go:699`）は変えない。
-   [x] コマンドを送った後、作業の開始を待つ時間を、送信の処理に渡す値の項目にし、chief は今の 15 秒を渡す。関数の引数にしない（`unparam` が、chief のすべての呼び出しが同じ値を渡すことを指摘するため）。
-   **完了の条件:** 送信の処理を通る今のテスト（`send_test.go`・`autosend_test.go`・`conflict_test.go`・`conflict_manual_test.go`・`reset_test.go`・`resetoffer_test.go`・`relay_test.go`・`create_send_test.go`・`fixpr_test.go`・`network_test.go`）が、期待する値を変えずに通る。停止を書いてから終わりを書く順を確かめる今のテスト（`send_test.go:445` の `TestSendFailureAfterInputStops`、`:930` の `TestSendStopUnwritten`）も変えずに通る。中継の失敗でこの順を確かめるテストが `relay_test.go` になければ足す。テストの書き換えが必要なときは型の差し替えだけに限り、書き換えた行を PR の説明に挙げる。

#### ステップ 4-2：effort の読み取り

-   **変えるファイル:** `internal/chief/screen_transcript.go`・`transcript_test.go`、`internal/chief/screen_opencode.go`・`screen.go`・`screen_test.go`、`internal/chief/testdata/transcript/`
-   [x] transcript の `Set effort level to <値> (...)` の行の読み取りを、`readModelSwitch` と同じ形で足す（設計書 3.11.1）。括弧の中の 2 つの形を受け付け、値は `ClaudeEffort` の 5 つのどれかと完全に一致するときだけ受け付ける。
-   [x] `openCodePrompt` が最後の ` · ` の後の文字列を `Screen.OpenCodeEffort` として返し、区切りが 1 つの状態行は effort なしを返す。
-   [x] `/effort` の 2 つの形と、`/effort` の行が人の `origin` を持たないことの標本を、人が `/runplan` の前に対話のセッションで作った transcript（PR-4 の印の後の段落）から採り、`testdata/transcript/` に置く（`internal/chief/testdata/README.md` の標本の規則に従う）。標本の元がないときは、`/runplan` は止めて人に尋ねる。
-   **完了の条件:** 標本と既存の OpenCode の画面の標本（`opencode-model-no-effort.ansi` を含む）で読み取りのテストが通る。

#### ステップ 4-3：`/effort` の入力と確かめ

-   **変えるファイル:** `internal/chief/paneinput/paneinput.go`・`paneinput_test.go`、`internal/chief/send.go`・`send_test.go`、`internal/chief/records.go`（`recordStepName`・`parseRecordStep`）
-   [x] `paneinput.SwitchEffort` と `SentStep` の `StepEffort` を足す。
-   [x] Claude Code の送信で、呼び手が求めたときだけ `/model` の後に `/effort` を打ち、transcript の effort の切り替えの記録（ステップ 4-2）を `awaitModel` と同じ読み直しで確かめる処理を足す。chief は求めないので、chief の送る入力は変わらない（H-14）。
-   [x] OpenCode の送信で、呼び手が求めたときだけ、モデルを確かめるところで状態行の effort も表と比べる。
-   [x] `/effort` と OpenCode の effort を求めるかは、送信の処理に渡す値の項目にする（ステップ 4-1 と同じ理由）。chief は求めないので、chief の送信が `step` に `effort` を書かないことと、新しい止めた理由を返さないことのテストを足す。
-   **完了の条件:** `send_test.go` に、`/effort` の入力の確かめ（切り替わった、別の値、記録がない）と OpenCode の effort の照合（合う、合わない、effort のない状態行と `-`）の場合がある。

#### ステップ 4-4：質問への答えと人の入力の行の読み取り

-   **変えるファイル:** `internal/chief/screen_transcript.go`・`transcript_test.go`、`internal/chief/testdata/transcript/`
-   [x] 設計書 3.11.2 の「質問への答え」の見分けを足す。宣言した選択肢と完全に一致する答え、許可、文のない拒否だけを人の入力に数えず、自由な文の答え、注記のある答え、文のある拒否、確かめられない形の答えは人の入力に数える。chief の今の送る条件は変えない（この読み取りは PR-6 の staff だけが使う）。
-   [x] staff 自身が送った入力の照合（設計書 3.11.2）を `screen_transcript.go` に置く。依頼の記録の終わりの `Session` のセッションの transcript と、依頼の記録の始めが持つ送ったコマンドを受け取り、そのセッションで人の入力と判定されたもの（人の `origin` を持つ行と、質問・権限への答えのうち人の入力に数えるもの。`origin` を持たない注記つきの答えも含む）のすべてが「staff が送ったコマンドだけ」「ほかの人の入力がある」「読めない」のどれかを型で返す。`origin` を持たない注記つきの答えがあるときも「ほかの人の入力がある」（`StaffSessionInputOther`）を返す。transcript の中身を比べる処理を `screen` で始まるファイルの外に置かないためである（`CLAUDE.md` の画面の読み取りの例外）。
-   [x] それぞれの形の標本（AskUserQuestion の選択の答え、どの単一の label とも一致しない答え、注記のある答え、権限の許可、設定で自動許可された通常のツール呼び出し、文のない拒否、文のある拒否）を、人が `/runplan` の前に対話のセッションで作った transcript から採り、`internal/chief/testdata/README.md` の標本の規則に従って置く（単一選択の自由な文の答えは合成テストで確かめる）。選択肢の日本語の文は標本にだけ置き、`transcript_test.go` の Go のリテラルにしない。
-   [x] AskUserQuestion の `toolUseResult` は、標本のすべてが持つ `answers`・`annotations`・`questions` の 3 つのメンバーだけを受け付け、ほかのメンバーを持つ答えは人の入力に数える（クロスレビューの指摘。未知のメンバーに人の文が入っても、宣言した選択肢の答えと見誤らないため）。
-   **完了の条件:** 標本の形ごとの読み取りのテストと、照合の 3 つの結果のテストがある。`make test`・`make lint` が通る。

#### ステップ 4-5：画面の読み取りの例外の文

-   **変えるファイル:** `CLAUDE.md`、`docs/dev/chief_architecture.md`
-   [x] 「Declare, don't infer」の chief の画面の読み取りの例外の、読む中身の一覧に「OpenCode の状態行の effort」「transcript の effort の切り替えの記録」「質問への答えが宣言した選択肢か、人の文や注記を持つか」と「staff が `/clear` の後に確かめたセッションの人の `origin` を持つ行と、依頼の記録が持つ staff が送ったコマンドとの照合（合わない行と読めない行は人の入力とする）」を足す。ファイルの範囲は変えない（設計書 3.11.3）。
-   [x] `docs/dev/chief_architecture.md` の 3.2 の取り出す内容の表に effort の切り替えの記録、質問への答え、staff が送った入力との照合を、3.3 の `Screen` に `OpenCodeEffort` を足す（ADR-0046 の、述べる事柄を変える PR は同じ PR で直すという規則）。
-   **完了の条件:** `make test`・`make lint`・`make deadcode`・`make doc-guard` が通る。

### PR-4 作成ポイント: send path recorder split and effort readers

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4 / 4-5

**推奨タイトル**: `feat(0149): 送信の処理の記録と入力の書き手を差し替えられる形にし、effort と質問への答えを読む`

**レビュー観点**: 送信の処理の差し替えで chief の送る入力・記録・停止が変わらないこと / `/effort` の入力は呼び手が求めたときだけ打つこと / 新しい読み取りが標本の形だけを受け付け、確かめられない答えを人の入力に数えること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-1 は chief のすべての送信に効き、停止を書いてから終わりを書く順を崩すと送れたかが分からない送信を送り直しうる。ステップ 4-4 は自由な文や注記のある答えを人の入力でないと見誤ると staff が人の上に送る。軽いモデルでは、この順の取り違えと答えの見分けの誤りが起きやすい。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1351
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-4 の自動送信を `hold` にするのは、`/runplan` の前に、人が対話のセッションで標本の元になる transcript を作る必要があるためである（ステップ 4-2・4-4）。標本の元は、2026-12-06 に下の「PR-4 の標本の元」のとおりにそろえた。`/runplan` は、ステップ 4-2・4-4 の標本をこの表の行から採る。標本にするのは必要な行だけで、`testdata/README.md` の規則（識別できる情報を含めない）に従う。

**PR-4 の標本の元。** 既存の transcript（`~/.claude/projects/` の下）にある形はそこから選び、ない形だけを人が作った。人が作ったのは、注記つきの答え（このタスクの対話のセッションで、エージェントが出した AskUserQuestion に人が注記を付けた）と、引数つきの `/effort` と文つきの権限の拒否（`~/tmp/staff-sample` で `claude --permission-mode default` を起動した採取用のセッション）の 3 つである。Claude Code が古い transcript を消しても採れるように、下の 8 つの元のファイルを、リポジトリの外の `~/tmp/staff-sample/sources/` に名前を変えずに写した（権限は `700` のディレクトリ）。表の「ファイル」はそのファイル名の先頭 8 文字、「行」は 1 から数えた行の番号である。

| 形 | ファイル | 行 | 版 | 読んで確かめたこと |
|---|---|---|---|---|
| `/effort` の引数つき・`saved as your default for new sessions` | `f89f8767`（採取用のセッション） | 6〜8、11〜13 | 2.1.337 | `<command-args>` が `medium`・`high`。staff が打つ形である。stdout は `Set effort level to medium (saved as your default for new sessions): <説明>`。`/effort` の行も stdout の行も `origin` を持たない |
| `/effort` の引数なし・`this session only` | `50f8b0ee`（タスクの worktree の対話のセッション） | 5〜7 | 2.1.333 | 選択の画面で選んだ形（`<command-args></command-args>`）。引数つきでこの形になる記録はなく、どちらの形になるかの条件は確かめていない。`origin` を持たない |
| 人が打った文（上の 2 つとの対比） | `f89f8767` | 16、55 | 2.1.337 | `origin.kind` が `human` |
| AskUserQuestion の選択の答え | `176418f2` | 227 | 2.1.336 | `toolUseResult.answers` の値が選択肢の `label` のどれかと全体で同じ。`annotations` は空。`permissionDecision.source` は `user_temporary`。`origin` を持たない |
| AskUserQuestion のどの単一の label とも一致しない答え | `b78f8bf6` | 1318、1325 | 2.1.336 | 複数選択（`multiSelect: true`）のカンマ結合で、`answers` の値の 1 つがどの `label` とも一致しない。`annotations` は空。ほかは選択の答えと同じ形（単一選択の自由な文の答えは合成テストで確かめる） |
| AskUserQuestion の注記つきの答え | `c3d13ff1`（このタスクの対話のセッション） | 213 | 2.1.337 | `answers` の値は `label` と同じで、`annotations` の問いの値が `preview` と `notes`（人の打った文）を持つ |
| 権限の許可（Bash） | `65ef5e80` | 259 | 2.1.335 | `permissionDecision` が `accept`・`user_temporary`（`ruleSource` は `projectSettings` の `ask` の規則）。`toolUseResult` は Bash の結果の object |
| 設定で自動許可された通常のツール呼び出し（Bash） | `65ef5e80` | 66〜67 | 2.1.335 | `permissionDecision` が `accept`・`config`。`toolUseResult` は Bash の結果の object |
| 権限の文のない拒否（Bash） | `f89f8767` | 44 | 2.1.337 | `toolUseResult` が文字列 `User rejected tool use`、`toolDenialKind` が `user-rejected`、`is_error` が真。`permissionDecision` を持たない |
| 権限の文のある拒否（Bash） | `f89f8767` | 61 | 2.1.337 | `permissionDecision` が `reject`・`user_reject`、`toolDenialKind` が `user-rejected`。tool_result の文は `the user said:\n` の後に人の文を持つ。今の版の確認の画面に、文つきで拒否する選択肢はない。`No` に合わせて Tab を押すと文を打てる |
| AskUserQuestion の文のない拒否（Esc） | `0b28f75d` | 309 | 2.1.334 | Bash の文のない拒否と同じ形 |
| AskUserQuestion の文のある拒否（`Chat about this`） | `02051ca8` | 677 | 2.1.336 | Bash の文のある拒否と同じ形で、人の文の代わりに Claude Code の決まった文と問いの一覧を持つ |

どの答えの行も `origin` を持たない。文のない拒否が `permissionDecision` を持たず、文のある拒否が持つことは、2.1.337 の同じセッション（44 行と 61 行）で確かめた。

### フェーズ 5: staff の道具の部品（祖先の照合、記録、ワークフローの定義、入力の書き手）

設計書 8 章の 3 番目のうち、サブコマンドを持たない部品。約束を変えないので、chief の番号は上げない。

#### ステップ 5-1：祖先の照合

-   **変えるファイル:** `internal/chief/runner.go`・`runner_test.go`・`test_helpers.go`、`internal/chief/staff_ancestry.go`（新）・`staff_ancestry_test.go`（新）、OS ごとの既定の一覧の作り方を選ぶファイル（新。`staff_ancestry_darwin.go`・`staff_ancestry_linux.go`・`staff_ancestry_other.go`）
-   [x] `/bin/ps -A -o pid=,ppid=` を絶対パスで走らせる口を `Commands` に足す（`PATH` から探さない）。
-   [x] 親の一覧の作り方を 2 つ作る（設計書 3.3）。`ps` の出力から作るものと、`fs.FS` として渡した `/proc` から作るもの（本番は `os.DirFS("/proc")`）である。どちらもビルドタグのないファイルに置き、OS によらずテストで走らせる。ビルドタグのファイルには、その OS の既定の作り方を選ぶ 1 つの関数だけを置く（macOS は `ps`、Linux は `/proc`、ほかの OS は `unverifiable` を返すもの）。テストと結合のテストは、既定に頼らず作り方を明示して渡す。
-   [x] 設計書 3.3 の読み方、たどり方、`staff-start`・`staff-next`・`staff-release` の照合を作る。照合に通らないときと値を読めないときは、記録に何も書かない。
-   [x] `ps` の口にも、今の herdr・git・gh の口と同じ守り（決まった環境、出力の上限、時間の上限）を当てる。
-   [x] 照合に通ったことを、後の処理が値として受け取る型（照合の結果）で表すときは、その型を `guardedTypes` に足し、照合の関数だけを構築子にする。
-   **完了の条件:** 設計書 7.1 の「祖先の照合」の場合（祖先である、`HERDR_PANE_ID` を偽る、`PATH` の `ps` を偽る、前面のプロセスグループが違う、輪、一覧にない PID、形の違う行、先頭の空白のある正しい行、照合に通らないときに記録が変わらない）と、`/proc` の読み取りの場合（正しい `status`、`PPid:` の行がない・2 つある・数でない、なめた後に消えたプロセス、10 進でない名前のディレクトリを読まない）のテストがある。`PATH` を偽るテストは、偽の runner で走らせるパスが `/bin/ps` であることを確かめ、本物の `ps` を走らせない。`runner_test.go` に `ps` の口の環境・出力の上限・時間の上限の場合がある。`GOOS=linux` と `GOOS=darwin` のどちらでも `go build ./cmd/chief` と `go vet -tags test ./internal/chief/` が通る。

#### ステップ 5-2：staff の記録の書き込みと片付け

-   **変えるファイル:** `internal/chief/staff_records.go`・`staff_records_test.go`、`internal/chief/records.go`（`cleanup`）、`internal/privatefile/privatefile.go`・`privatefile_test.go`、`docs/dev/security.md`（8.2）、`docs/dev/conventions/package_reference.md`、`docs/dev/chief_architecture.md`
-   [x] 依頼の記録（`AssignmentStart`・`AssignmentEnd`）、待ちの記録、run の終わりの記録の形と、上書きしない作成と strict な読み取りを足す。staff 稼働中の記録を上書きしない形で作り、staff の pane の記録を一時の名前から rename で置き換える書き込みを足す（設計書 3.6）。rename での置き換えは `internal/privatefile` に `Replace` として足す。同じディレクトリに `0600` の一時のファイルを上書きせずに作って書き、置き換える先がシンボリックリンクや所有者の違うファイルなら拒み、rename で置き換える。`security.md` の 8.2 の「上書きしない」の規則に置き換えの規則を足し、`package_reference.md` の `internal/privatefile` の行に `Replace` を足す。
-   [x] chief の `start` の片付けに、設計書 3.13 の「片付け」の行のとおり staff の記録の片付けを足す（14 日、今の run と終わりのない記録は消さない、始めを先に消す）。`start` の出力の項目は変えない。`docs/dev/chief_architecture.md` の `start` の説明と 6 章の記録の片付けの説明に、staff の記録の片付けを足す。
-   **完了の条件:** 上書きしないこと、rename での置き換え（`privatefile_test.go` を含む）、strict な読み取りの拒み、片付けが残すもの（14 日ちょうどと超えた場合を含む）のテストがある。

#### ステップ 5-3：ワークフローの定義

-   **変えるファイル:** `internal/chief/staff_workflow.go`（新）・`staff_workflow_test.go`（新）
-   [x] 設計書 3.1 の型と、runpr のワークフローの 2 つの表を 1 か所の値として宣言する。`/fixpr` の回数は依頼の記録の数で数える。
-   [x] `StaffWorkflow`・`StepSpec`・`Transition` を `guardedTypes` に足し、宣言する関数だけを構築子にする。
-   **完了の条件:** 遷移の表のすべての組、表にない組が「読めない」で止めること、3 回で止まり 4 回目を送らないことのテストがある。

#### ステップ 5-4：staff の入力の書き手と記録の書き手

-   **変えるファイル:** `internal/chief/herdr_test.go`、`internal/chief/paneinput/paneinput.go`・`paneinput_test.go`、`internal/chief/staff_send.go`（新）・`staff_send_test.go`（新）
-   [x] `StaffPaneWriter`（staff の pane とほかの workspace の pane を拒み、キーを押す口を持たない）と、`paneinput.NewStaffRunpr` を足す。
-   [x] staff の記録の書き手（`sendRecorder`。依頼の記録の始めを書き、送信の停止を書かない）を足す。
-   [x] `StaffPaneWriter` と staff の記録の書き手を `guardedTypes` に足す。このガードは、構築子の外での項目への代入をメソッドの中でも拒む（`construction_test.go:86-111`）。staff の記録の書き手が送信の間に変える値（打った入力の並び、`/clear` の後のセッション）は、書き手が指す別の守らない型に持たせ、書き手の型の項目には構築子の外で代入しない。`running_test.go` の `TestRunningCommandTextMatchesThePaneInput` に `NewStaffRunpr` の行を足す。
-   **完了の条件:** `herdr_test.go` に拒む pane の場合、`paneinput_test.go` に `/runpr <PR> --staff` の組み立ての場合がある。staff の記録の書き手のテストが、停止の記録（`stop.json`）を書かないことと、偽の Herdr が最初の入力を受け取った時点で依頼の記録の始めがすでにあることを確かめる（AC-30）。`make test`・`make lint`・`make deadcode` が通る。

### PR-5 作成ポイント: staff building blocks

**対象ステップ**: 5-1 / 5-2 / 5-3 / 5-4

**推奨タイトル**: `feat(0149): staff の道具の部品（祖先の照合、記録、ワークフローの定義、入力の書き手）を足す`

**レビュー観点**: 祖先の照合がワーカーからの呼び出しを拒み、照合の失敗に副作用がないこと / `privatefile.Replace` が所有者・`0600`・シンボリックリンクの守りを保つこと / staff の入力の書き手が staff の pane とほかの workspace の pane を拒み、キーを押さないこと

**実装モデル要件**: high

**判定理由**: ステップ 5-1 の祖先の照合と 5-2 の `privatefile` の規則の変更は、開発ツールの信頼の境界のセキュリティのゲートに当たる。軽いモデルでは、照合の抜けやファイルの守りの漏れで、ワーカーが staff の道具を呼べる穴が生じやすい。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1353
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 6: staff のサブコマンド

設計書 8 章の 3 番目のうち、サブコマンドと `ask` の規則（1.3 の決定）。

#### ステップ 6-1：`staff-start`・`staff-next`・`staff-release`

-   **変えるファイル:** `internal/chief/staff.go`（新）・`staff_test.go`（新）・`staff_next_test.go`（新）、`internal/chief/output.go`
-   [x] `staff-start` を設計書 3.4 の順に作る。`git fetch` は 1.3 の決定のとおり取り直す。
-   [x] `staff-next` を設計書 3.10 のフェーズ 1〜12 と「止めたときの記録」のとおりに作る。待つ上限は決定 5 の値（runpr の手順 120 分、fixpr の手順 60 分、送る前 30 分、始まり 60 秒）。人の入力の確かめは、ステップ 4-4 の読み取りと依頼の記録の `Session` で、staff 自身の入力を除く（設計書 3.11.2）。
-   [x] `staff-release` を設計書 3.9 の順に作る。
-   [x] 出力の型（`StaffStartOutput`・`StaffNextOutput`・`StaffReleaseOutput`）を設計書 3.2.2 のとおり作り、ワーカーの文、PR のタイトル・説明、スレッドの本文を持たない。
-   **完了の条件:** 設計書 7.1 の「依頼の処理」「送信」の場合と、AC-27 の止めた理由の種類ごとに止まる場合のテストがある。次の境界の場合を含む。`git fetch` が 3 回目で通る場合と 3 回目も失敗する場合（待ちは差し替えられる時計で、テストは眠らない）、待つ上限のちょうどと超えた場合（差し替えられる時計）、ワーカーの pane から呼んだ `staff-release` が拒まれて記録が変わらない場合、OpenCode の pane から呼んだ `staff-start` が拒まれる場合、ほかの pane から呼んだ `staff-next` が入力を 1 つも打たず、状態のディレクトリの記録がバイトで変わらない場合。AC-32 は、偽の画面・transcript・報告・PR のタイトルと説明・スレッドの本文のそれぞれに固有の文字列（`encoding/json` がエスケープしない ASCII の英数字だけのもの）を入れ、それが記録のバイトと各サブコマンドの出力の JSON にないことで確かめる。`staff_next_running` の場合は、排他を `cachelock.Acquire` で取り、`t.Cleanup` で解く。拒まれる場合の「記録がバイトで変わらない」は、状態のディレクトリの下のファイルの名前の一覧と中身の両方を比べる（新しいファイルや排他のディレクトリができないことを含む）。

#### ステップ 6-2：入口、許可の規則、ガードのテスト

-   **変えるファイル:** `cmd/chief/main.go`・`main_test.go`・`docs_test.go`、`.claude/settings.json`、`internal/chief/network_test.go`、`internal/devguard/settings_test.go`
-   [x] staff のサブコマンドを、`ResolveOwner` とロックの持ち主の確かめの前で振り分ける。`--pr` は `fixprguard.PRNumber` で確かめ、合わなければ終了コード `2`。拒む理由 `not_staff_pane`（細かい理由つき）・`staff_next_running` を足す。
-   [x] `.claude/settings.json` の `ask` に `Bash(chief staff-start *)` と `Bash(chief staff-release *)` を足す。
-   [x] `TestSettingsAsksBeforeRemove` を直し、(a) `Bash(chief staff-start *)` と `Bash(chief staff-release *)` の両方があることを求め、(b) chief の `ask` の規則がこの 2 つと `remove` の規則のほかにないこと（`Bash(chief staff-*)` のような広い規則を含めて拒む）を確かめる。
-   [x] `TestDocumentedInvocationsParse` を直し、staff のサブコマンドには `chief.md` での呼び出しを求めない形にする。
-   [x] `network_test.go` に staff のサブコマンドと `ps` を足し、`settings_test.go` の前提の説明に `ps` を足す（1.4）。
-   [x] `.claude/settings.json` の差分が 2 つの `ask` の規則の追加に限られることを、7 章の「差分の記録（AC-39）」に書く。
-   **完了の条件:** `main_test.go` の `TestRunUsageErrors` に `--pr` の形の誤り（10 桁、先頭の `0`、符号、`#`）と 9 桁を受け付ける場合がある。`make test` が通る。

#### ステップ 6-3：結合のテスト、プロトコル番号、文書

-   **変えるファイル:** `internal/chief/staff_integration_test.go`（新）・`staff_doc_test.go`（新）、`internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/chief_architecture.md`
-   [x] 設計書 7.2 の結合のテストを、今の `recorder`（偽の Herdr・git・gh・`ps`）の形で、今の chief のテストと同じビルドタグ（`test`。`integration` は使わない）で作る。各サブコマンドの呼び出しが、偽の `ps` と Herdr の状態で祖先の照合を通るように組む。作る場面は次のとおりである。起動から終わりまで（fixpr の手順 → runpr の手順 → マージ）、スレッドが残って止まる場面、質問で止まって続ける場面、chief と staff が排他を取り合う場面、解いた後に残った `staff-next` が送らない場面。
-   [x] chief の `Protocol` をその時点の `origin/main` の値 + 1 にし、`chief.md` とガイドの値の表を合わせる。
-   [x] `chief_architecture.md` の 1 章の構成要素、2 章の信頼の境界（祖先の照合）、3.5 の staff の判定、5.1 のサブコマンドの表と出力の型、6.4 の記録の表と依頼の記録の項目と種類の名前の一覧（AC-34）を書く。あわせて、5.2 の終了コード `3` の拒む場合と 5.4.2 の `result` の `reason`（`not_staff_pane`・`staff_next_running` など）、5.3 の引数の確かめの順（staff のサブコマンドが chief のロックの持ち主の確かめを通らず、祖先の照合を行うこと）、6.1 の作成の規則（staff の pane の記録の rename による置き換え）、6.3 の排他（`staff-next` の排他のディレクトリ）、6.7 の書き出すもの（staff の記録）を直す。
-   [x] `internal/chief/staff_doc_test.go` に、6.4 の依頼の記録の項目の表が記録の型の JSON の項目名と等しいこと、6.4 の種類の名前の一覧と 5.1 の `staff-next` の出力の種類と止めた理由の種類がコードの値の一覧と等しいことを確かめるガードのテストを足す。
-   [x] PR-3 のマージの後なので、`runpr.md` の step 1 が示す `--staff` の引数の形が `NewStaffRunpr` の文と等しいことを確かめる文書の値のテストを足す（`internal/chief/runpr_next_doc_test.go` と同じく `runpr.md` を読む）。
-   **完了の条件:** `make test`・`make lint`・`make deadcode` が通る。

#### ステップ 6-4：依頼の終わりの判定（1.5 の決定）

-   **変えるファイル:** `internal/chief/screen_transcript_background.go`（新）・`screen_transcript_background_test.go`（新）、OpenCode の画面の読み取り（`screen.go`・`screen_opencode.go`・`screen_test.go`）、`internal/chief/testdata/screens/` の見本とその `README.md`、`internal/chief/staff.go`・`staff_next_test.go`、`CLAUDE.md`、`docs/dev/adr/0058-staff-workflow.md`、`docs/dev/chief_architecture.md`
-   [x] Claude Code の transcript から、セッションが始めたバックグラウンドの実行（`Bash` の結果の `backgroundTaskId`、非同期のサブエージェントの結果の `agentId`、`Monitor` とバックグラウンドのワークフローの結果の `taskId`）のうち、終わりの通知（`origin` が `task-notification` の行とアタッチメントで、`<status>` の要素を持つもの。`Monitor` の途中のイベントは終わりではない）も止めた記録（`TaskStop` の結果の `task_id`）もないものがあるかを読む読み取りを足す。見本の行は、ハーネスが書く記録の形を写して、テストの中で組む。
-   [x] OpenCode の画面で、バックグラウンドの実行が残っていることを示す表示を、人が採った見本で確かめ、その読み取りを足す。
-   [x] フェーズ 11 で、入力を待つ状態に加えて、上の読み取りで残りがないときだけ終わりとし、読めないときは終わりとしない。送ったときのセッションが分かる送り先で、セッションが替わったら「人の入力」で止め、staff 稼働中と依頼の始めの記録を残す。
-   [x] `CLAUDE.md` の chief の画面の読み取りの例外、ADR-0058、`chief_architecture.md` を合わせる。
-   [x] フェーズ 7 とフェーズ 9 の読み直しで、staff の pane を除くエージェントのそれぞれに、上の読み取りで実行が残っていないことを確かめる。transcript のないセッションと OpenCode の新しいセッションは残りなしとし、ほかのエージェントは状態だけで数える。
-   [x] 届けられた終わりの通知の後に `turn_duration` の行がまだない transcript を、実行が残るものとして読む。
-   **完了の条件:** 実行が残る間は終わりとしない場合、すべての実行に終わりの通知か止めた記録があれば終わりとする場合、読めない行があれば終わりとしない場合、セッションが替わって止まる場合のテストがある。`make test`・`make lint`・`make deadcode` が通る。

### PR-6 作成ポイント: staff subcommands

**対象ステップ**: 6-1 / 6-2 / 6-3 / 6-4

**推奨タイトル**: `feat(0149): staff のサブコマンド staff-start・staff-next・staff-release を足す`

**レビュー観点**: 入力を 1 つでも打った後に止めたときに staff 稼働中と依頼の記録を残すこと / 設計書 3.10 のフェーズ 9 で排他の中で読み直し、送れたかが分からない送信を送り直さないこと / 道具の出力と記録にワーカーの文や PR の本文が入らないこと / `ask` の規則がサブコマンドと同時に入ること

**実装モデル要件**: high

**判定理由**: ステップ 6-2 の `ask` の規則はセキュリティのゲートで、ステップ 6-3 は結合テストの比重が大きく、ステップ 6-1 は 12 のフェーズと止めたときの記録を持つ状態機械である。軽いモデルでは、止めた後の記録の残し方の誤りや規則の広げすぎで、人の確かめなしに送る穴が生じやすい。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1365
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 7: staff のコマンド、承認、利用ガイド

設計書 8 章の 4 番目。

#### ステップ 7-1：`/staff` の定義

-   **変えるファイル:** `.claude/commands/staff.md`（新）、`cmd/chief/docs_test.go`、`internal/chief/staff_doc_test.go`、`internal/devguard/skills_docs_test.go`
-   [x] 設計書 3.8 の手順で `staff.md` を書く。`staff-next` はバックグラウンドの実行で呼ぶ（設計書 3.2.3）。道具の出力をデータとして扱い、種類と理由の種類だけで分岐する。
-   [x] `cmd/chief/docs_test.go` に、次を確かめる形を足す。`staff.md` が `staff-start` と `staff-next` を呼び、どちらの呼び出しも `subcommandFlags` で読めること。`staff-start` の呼び出しが `matchesRule` で `Bash(chief staff-start *)` に当たること。`staff-next` の呼び出しがどの `ask` の規則にも当たらないこと（バックグラウンドで走り、確かめを求めてはならないため）。`staff.md` が、人に示す解く操作の手順に `chief staff-release` の呼び出しを、ほかの呼び出しと同じく chief の今の番号の `--protocol` を付けて書き、その呼び出しが読め、`Bash(chief staff-release *)` に当たること。呼び出しを `staff.md` に置くのは、`doctestutil.CommandDocs` が読むコマンドの文書の中にあれば、今の `TestDocumentedInvocationsParse` と `TestDocumentedProtocolMatches` がその形と番号を確かめるためである。利用ガイドは、`--protocol` のない呼び出しの例を持ち、どちらのテストも読まないので、利用ガイドの staff の章は `staff.md` の呼び出しを参照し、番号を持つ呼び出しを書かない。`staff.md` が名指す出力の種類と理由の種類が、道具の値の一覧にあること（この確かめは、すでにある `internal/chief/staff_doc_test.go` に足す。止めた理由は表と一覧が等しいこと、出力の種類は道具のそれぞれに分岐があることを確かめる）。
-   [x] `skillCommands` で `staff` を Antigravity の入口の対象から外す（1.3 の ADR-0055 への反映）。
-   **完了の条件:** `make test`・`make doc-guard` が通る。

#### ステップ 7-2：`CLAUDE.md`

-   **変えるファイル:** `CLAUDE.md`
-   [x] 「Tool Execution Safety」に、`/staff` の起動による承認の項を `/mergemain` の項と同じ形で足す（設計書 3.15）。
-   [x] 「Claude Commands」に `/staff` の行を足し、Antigravity の入口を持たないコマンドに加える。同じ節の、`chief.md` だけが Claude Code に残りハーネスによらずに書かれないとする文に、`staff.md` を加える（ADR-0055 の決定 5）。
-   [x] `staff.md` が利用ガイドを手順として読ませるときは、「Japanese guides an agent reads」の例外の一覧に `staff.md` から `chief_guide.md` への参照を足す。
-   **完了の条件:** `make doc-guard` が通る。

#### ステップ 7-3：利用ガイド

-   **変えるファイル:** `docs/dev/guides/chief_guide.md`、`docs/dev/chief_architecture.md`
-   [x] staff の章を設計書 3.15 の `chief_guide.md` の行のとおり書き、6 章に 2 つの `ask` の規則を足す。
-   [x] ガイドの 2 章のプロトコル番号と入れ直す順の説明に、`/staff` の定義も `--protocol` で道具と照合することと、入れ直す前に動いている `/staff` のセッションも終えることを足す。
-   [x] `chief_architecture.md` の 4.1 の約束の相手と 4.7 の番号を上げる PR が変える場所に、`/staff` の定義（`staff.md`）の `--protocol` を足す。
-   **完了の条件:** `make doc-guard` が通る。

### PR-7 作成ポイント: staff command, approval, and guide

**対象ステップ**: 7-1 / 7-2 / 7-3

**推奨タイトル**: `feat(0149): /staff コマンドと起動による承認、利用ガイドを足す`

**レビュー観点**: `staff.md` が道具の出力を指示ではなくデータとして扱い、種類だけで分岐すること / 承認の範囲が staff の道具の読み取りと staff が送るコマンドの定義どおりの操作に限られること / 利用ガイドの解く操作と、止めた理由ごとの対処が道具の振る舞いと合うこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 7-1・7-2 は開発ツールの信頼の境界の規則を書く、リスクの高いステップで、軽いモデルでは承認の範囲の広げすぎや、出力の中身で手順を選ぶ書き方が起きやすい。承認を守る仕組み（`ask` の規則と祖先の照合）は PR-5・PR-6 にあり、本 PR は `/mergemain` の項の形に倣う文なので、`high` にはしない。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1371
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-7 の自動送信を `hold` にするのは、PR-6 のマージの後に、人が新しい chief を `main` から入れ直す必要があるためである。

### フェーズ 8: 実地の確かめの記録

設計書 7.4。PR-7 のマージの後に、人が実際のタスクの PR で確かめ、その結果を書く（1.3 の決定）。

#### ステップ 8-1：実地の確かめ

-   **変えるファイル:** 本書（7 章の「実地の確かめの記録」）
-   [x] 人が、PR-7 のマージの後に、PR-6 のマージの後に入れ直した chief で、設計書 7.4 の確かめを行う。対象は、次に開く実際のタスクの PR とし、マージまで進める（1.3）。
    -   **対象の PR:** タスクのブランチの名前の形（`_context.md` の "Feature branch name"）で、base が `main` の PR。名前の形が違うと、fixpr の手順の区分が決まらずに止まる（AC-10）。
    -   **スレッド:** 人が PR にレビューのスレッドを開き、fixpr の手順を通す。fixpr の手順の送り先は `decide fixpr-route` で前もって確かめ、runpr の手順の Claude Code の pane に加えて、OpenCode の pane へも依頼が送られる区分にする。OpenCode へ送られる区分にならないときは、その旨を記録に書く。
    -   **ワーカーからの呼び出し:** ワーカーの pane から `chief staff-next` を呼んで拒まれることを確かめる。
    -   **終わり:** マージの質問で人はマージを選び、staff がマージされた PR で終わることを確かめる。
-   [x] `/runplan` はこのステップの確かめを行わない。人から渡された結果を 7 章の「実地の確かめの記録」に書いて PR を作る。結果が渡されていないときは、止めて人に尋ねる。
-   **完了の条件:** 7 章の「実地の確かめの記録」が、設計書 7.4 のすべての項目の結果を持つ。

### PR-8 作成ポイント: staff field check record

**対象ステップ**: 8-1

**推奨タイトル**: `docs(0149): staff の実地の確かめの結果を記録する`

**レビュー観点**: 記録が設計書 7.4 のすべての項目の結果を持つこと / 対象の PR と、使った chief のプロトコル番号が書かれていること

**実装モデル要件**: low

**判定理由**: どのトリガーにも当たらない。ステップ 8-1 は人が行った確かめの結果を書き写すだけで、コードを変えない。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1393
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-8 の自動送信を `hold` にするのは、`/runplan` の前に、人が実際のタスクの PR で実地の確かめを行う必要があるためである（ステップ 8-1）。

## 3. 実装の順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 終わりの条件 |
|---|---|---|
| M0 パターンの読み取りの共有 | PR-1 | 判定のツールが `internal/modelpattern` を使う |
| M1 chief が staff 稼働中を守る | PR-2 | chief が staff 稼働中の workspace に送らず、送り先の表の 5 列を読める。人が新しい chief を入れ直した |
| M2 `/runpr` の staff mode | PR-3 | `/runpr <PR> --staff` が未解決のスレッドで止まる |
| M3 送信の処理の準備 | PR-4 | chief の送る入力を変えずに、staff が使う送信と読み取りがそろう |
| M4 staff の道具の部品 | PR-5 | 祖先の照合、記録、ワークフローの定義、入力の書き手がそろう |
| M5 staff の道具 | PR-6 | 3 つのサブコマンドが動く。人が新しい chief を入れ直した |
| M6 staff を使える | PR-7 | `/staff` で 1 つの PR の runpr のワークフローを進められる |
| M7 実地の確かめ | PR-8 | 実際のタスクの PR で、staff がマージまで進めたことを確かめた |

### 3.2. PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 | `internal/modelpattern` へのパターンの読み取りの移動 | low | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 | 送り先の表の 5 列と staff の行、staff の記録の読み取り、状況の表、chief が staff 稼働中に送らない、staff の pane を候補から外す、プロトコル番号 | standard+high-review | auto |
| PR-3 | 3-1 / 3-2 | `runpr.md` の staff mode | standard+high-review | hold |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 / 4-5 | 送信の処理の差し替え、effort と質問への答えの読み取り、`/effort` の入力 | standard+high-review | hold |
| PR-5 | 5-1 / 5-2 / 5-3 / 5-4 | 祖先の照合、staff の記録と `privatefile.Replace`、ワークフローの定義、staff の入力の書き手 | high | auto |
| PR-6 | 6-1 / 6-2 / 6-3 | 3 つのサブコマンド、`ask` の規則、結合のテスト、プロトコル番号 | high | auto |
| PR-7 | 7-1 / 7-2 / 7-3 | `staff.md`、`CLAUDE.md` の承認、利用ガイド | standard+high-review | hold |
| PR-8 | 8-1 | 実地の確かめの記録 | low | hold |

-   PR-1 を最初に置くのは、PR-2 の送り先の表の読み方が `internal/modelpattern` を使うためである。
-   PR-2 を staff の PR より先にするのは、staff が送り始める前に、chief が staff 稼働中の workspace に送らないことを入れておくためである（設計書 8 章）。
-   送り先の表の変更と chief の読み方の変更は、どちらも PR-2 に入れる（設計書 3.12、要件書 4.4）。
-   `ask` の規則は、サブコマンドと同じ PR-6 に入れる（設計書 8 章、AC-39）。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計書 7.1 の項目を、各ステップの完了の条件のとおりに置く。偽の Herdr・git・gh・`ps` は、`internal/chief` の今の `recorder` と `test_helpers.go` の形を使い、新しいテストの補助は必要なときだけ `internal/chief/test_helpers.go`（`//go:build test`）に足す。`testutil/` は作らない（パッケージの外から使わないため）。
-   **結合テスト:** 設計書 7.2 をステップ 6-3 で作る。
-   **文書のガードのテスト:** 設計書 7.3 の項目を、ステップ 6-2・6-3・7-1 で今のガードのテストに足す。`_context.md`・`runpr.md`・`.claude/settings.json` の差分は `diff` の確かめ（7 章の差分の記録）で確かめる。
-   **今の振る舞いを保つこと:** chief の今のテスト（記録がないときの場合）は、PR-2 と PR-4 で期待する値を変えずに通す。PR-4 で型の差し替えのためにテストを書き換えるときは、期待する値を変えない。
-   **構築の経路:** 振り分けに使う新しい型は、足す PR で `guardedTypes` に足す（1.4 の「型の構築の経路」）。
-   **セキュリティのテスト:** 設計書 7.5 の T1・T2 と読めない記録の T4 を、ステップ 5-1・6-1 の単体テストで再現する。
-   **壊して確かめる:** 各テストは、守るものを壊して落ちることを確かめ、そのことをコミットのメッセージに書く（`CLAUDE.md` の「Every test must be able to fail for its stated reason」）。
-   **実地の確かめ:** ステップ 8-1。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| PR-2 のマージの後、古い chief が 5 列の表を読めず、自動送信を含めて何も送らない | 入れ直すまで chief が止まる | PR-2 の説明とガイドに入れ直すことを書く。PR-3 の自動送信を `hold` にする（PR-6 の後も同じく、PR-7 を `hold` にする） |
| PR-6 の後、PR-7 より先に chief の番号を上げる PR が `main` に入る | PR-7 の `staff.md` の `--protocol` が合わず、`TestDocumentedProtocolMatches` が落ちる | PR-7 は `origin/main` を取り込み、`staff.md` の番号をその時点の chief の番号に合わせる |
| 送信の処理の差し替え（PR-4）で、入力の後の失敗の記録の順が崩れる | chief が送れたかが分からない送信を送り直しうる | 今の送信のテストを期待する値を変えずに通す。上位モデルのレビューを当てる |
| `/effort` と質問への答えの transcript の形が標本と違う | effort を確かめられずに止まるか、人の入力を見誤る | 実際の transcript の標本で確かめ、確かめられない形は止める側に倒す（設計書 3.11） |
| 人が答えていない形のツールの結果（`permissionDecision` のないツールのエラー、設定の拒否の規則や auto mode による拒否）を、答えの読み取りが人の入力に数える | 人が何もしていないのに、PR-6 の staff が「人の入力がある」として止まる（2026-12-06 のローカルの transcript では、設定による許可 約 6,900 件に対し 10 件） | 止める側に倒れる誤りなので PR-4 では受け入れる。PR-6 で staff がこの読み取りに頼る前に、これらの形の標本を採り、人の入力に数えないかを決める |
| 祖先の照合が、バックグラウンドの実行や Linux で成り立たない | staff が自分の呼び出しを拒む | 設計書が macOS の Claude Code の前面とバックグラウンドで確かめた。Linux では `ps` に頼らず `/proc` を読み（1.3）、読めなければ `unverifiable` で拒み、送らない。Linux の実機での確かめは実地の確かめ（ステップ 8-1）の対象外で、Linux の利用者が最初に使うときに確かめる |
| `runpr.md` の止まる箇所の漏れ | staff のワークフローの中で、軽いモデルのワーカーがスレッドを直してしまう | ステップ 3-1 で全行を挙げて分け、PR のレビューで読む |
| 実装の途中で `main` の chief のプロトコル番号が先に上がる | マージのときに番号の確かめで止まる | `mergepr_guide.md` の 7 章のとおり、`origin/main` を取り込んで番号を合わせ直す |
| 予定の遅れ | 8 つの PR のどれかが長引く | PR は順に依存するので、前の PR のマージを待って次を始める。PR の印は順に読まれ、chief は前の PR のマージの後に次の PR の `/runplan` を送るので、並べて作業しない |

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1）
- [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6）
- [x] PR-2 のマージの後、新しい chief を入れ直した
- [x] PR-3 マージ済み（対象ステップ: 3-1 / 3-2）
- [x] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4 / 4-5）
- [x] PR-5 マージ済み（対象ステップ: 5-1 / 5-2 / 5-3 / 5-4）
- [x] PR-6 マージ済み（対象ステップ: 6-1 / 6-2 / 6-3）
- [x] PR-6 のマージの後、新しい chief を入れ直した
- [x] PR-7 マージ済み（対象ステップ: 7-1 / 7-2 / 7-3）
- [x] PR-7 のマージの後、人が実際のタスクの PR で実地の確かめを行った
- [x] PR-8 マージ済み（対象ステップ: 8-1）

## 7. 受け入れ基準の確認 (Acceptance Criteria Verification)

テストの場所は予定の名前で、実装のときに変えたら本表も直す。`internal/chief/` は `chief/` と略す（`cmd/chief/` は略さない）。

| AC | 種類 | 確かめ | PR |
|---|---|---|---|
| AC-01 | test | `chief/staff_test.go::TestStaffStartConditions`（9 つの条件のそれぞれが成り立たない場合に何も作らず、その条件を返す） | PR-6 |
| AC-01・AC-08・AC-14・AC-27 | manual | `staff.md` が staff の pane に示すもの（成り立たない条件、`/runpr` を直接使うこと、OpenCode の pane の切り替え、止めた理由）を PR-7 のレビューで読む | PR-7 |
| AC-02 | test | `chief/staff_test.go::TestStaffStartCreatesActiveOnce`、`chief/staff_records_test.go::TestStaffActiveNotOverwritten` | PR-5・PR-6 |
| AC-03 | test | `chief/staff_test.go::TestStaffNextEndsOnMergedOrClosed`（worktree が `main` に移った後も止めずに終わる場合を含む） | PR-6 |
| AC-04 | test | `chief/staff_test.go::TestStaffNextStopReasons`（入力の前に止めたときは解く）、`::TestStaffNextAssignmentOutcomeStops`（終わりを確かめた後は解く）、`::TestStaffNextKeepsRecordsAfterInput`（入力の後は残す） | PR-6 |
| AC-05 | test | `chief/staff_test.go::TestStaffRelease`（決定 11 の場合と、エージェントが動いている pane で解かない場合を含む） | PR-6 |
| AC-05 | manual | 利用ガイドの解く操作の章を PR-7 のレビューで読む | PR-7 |
| AC-06 | test | `chief/staff_test.go::TestStaffStartRefusesNonClaudeStaffRow`、`chief/routing_test.go::TestRoutingStaffRow` | PR-2・PR-6 |
| AC-06 | manual | `staff.md` のモデルの照合と推奨の提示を PR-7 のレビューで読む | PR-7 |
| AC-06a | test | `chief/routing_test.go::TestRoutingChiefRowsUnchanged`（staff の行の Model が今の文法にない値でも、chief の 12 行の送り先が変わらない） | PR-2 |
| AC-06a | diff | 下の「差分の記録（AC-06a）」（記録した差分の読み取り。`_context.md` のほかの行の Agent と Model が変わらない） | PR-2 |
| AC-07・AC-08・AC-09・AC-23・AC-24 | test | `chief/staff_workflow_test.go::TestRunprWorkflowTransitions`、`::TestRunprWorkflowFixprCap` | PR-5 |
| AC-08a | test | `chief/staff_next_test.go::TestStaffNextCommandStartWait`（60 秒の内に始まらない）、`chief/send_test.go::TestSendStopsBetweenInputs` の `the agent starts working after /clear`（`/clear` 後の状態の変化を始まりと読まない）、`chief/screen_transcript_background_test.go::TestReadBackgroundRuns`（Claude Code のバックグラウンドの実行の残り）、`chief/screen_test.go::TestParseScreenSamples` の `opencode-background-shell.ansi`・`opencode-background-ended.ansi`（OpenCode のシェルの残り）、`chief/staff_next_test.go::TestStaffNextWaitsForBackgroundRuns`・`TestStaffNextWaitsForOpenCodeShell`（実行が残る間は終わりとせず、読めなければ時間切れ）・`TestStaffNextEndRereadsTheAgent`（通知で動き始めたところを終わりと読まない）・`TestStaffNextSessionChanged`（セッションが替われば人の入力で止まる） | PR-6 |
| AC-10 | test | `chief/staff_next_test.go::TestStaffNextNoClass`（区分を決められない）、`chief/staff_test.go::TestStaffNextStopReasons` の `no destination`（pane を選べない） | PR-6 |
| AC-11 | test | `chief/staff_test.go::TestStaffNextStopReasons` の `start definition changed`・`fixpr definition differs from C`・`work tree changed`（起動の定義との違い、C との違い、`work_tree_dirty`） | PR-6 |
| AC-12 | test | `chief/staff_workflow_test.go::TestRunprWorkflowRoutes`、`chief/staff_test.go::TestStaffNextStopReasons` の `routing table unreadable` | PR-5・PR-6 |
| AC-13・AC-19 | test | `chief/herdr_test.go::TestStaffPaneWriterRefuses`、`chief/paneinput/paneinput_test.go::TestNewStaffRunpr`、`chief/staff_integration_test.go::TestStaffIntegrationFixprRunprMerge`（送った入力が 6 種類だけ）、`chief/network_test.go::TestStaffRunsOnlyReadsInTheRightPlaces`（入力はワーカーの pane にだけ送り、staff の pane へ送らない） | PR-5・PR-6 |
| AC-14 | test | `chief/send_test.go::TestSendEffortStep`、`::TestSendOpenCodeEffortMatch`、`chief/transcript_test.go::TestReadEffortSwitch`、`chief/screen_test.go::TestOpenCodeEffort` | PR-4 |
| AC-14 | test | `chief/staff_test.go::TestStaffNextModelOrEffortStops`、`chief/staff_next_test.go::TestStaffNextKeepsPaneReport`（報告の控えを `/clear` の前に作る） | PR-6 |
| AC-15・AC-18 | test | `chief/staff_test.go::TestStaffNextTimeouts` の `before the send`（エージェントが待つまで送らない）、`chief/staff_next_test.go::TestStaffNextWaitsForWorkersBackgroundRuns`（ほかのエージェントにバックグラウンドの実行が残る間は送らない）、`::TestStaffNextStopReasons` の `input left` と `no destination` | PR-6 |
| AC-16 | test | `chief/transcript_test.go::TestAnswerIsHumanInput`、`::TestHumanOriginLines` | PR-4 |
| AC-16 | test | `chief/staff_test.go::TestStaffNextStopReasons` の `human input`、`chief/staff_next_test.go::TestStaffNextSecondAssignmentToSamePane`（staff 自身の入力を除き、ほかの人の入力で止まる） | PR-6 |
| AC-17・AC-33 | test | `chief/staff_test.go::TestStaffNextKeepsRecordsAfterInput`（届いたか分からない送信で止まる）、`chief/staff_records_test.go::TestAssignmentRecordNotOverwritten` | PR-5・PR-6 |
| AC-20 | diff | 下の「差分の記録（AC-20）」（記録した差分の読み取りと、挙げた行の分類。設計書 3.7.2） | PR-3 |
| AC-20 | manual | `runpr.md` の staff mode の段落を PR-3 のレビューで読む | PR-3 |
| AC-21 | manual | `runpr.md` の staff mode でもマージの質問を尋ねることを PR-3 のレビューで読む | PR-3 |
| AC-22 | diff | 下の「差分の記録（AC-22）」（記録した差分の読み取り） | PR-3 |
| AC-25・AC-25a | test | `chief/staff_test.go::TestStaffNextWaitingHuman`（質問で止まっている時間を数えない、待ちの記録の引き継ぎ、人を待つ pane の ID を出力に持つ）、`::TestStaffNextTimeouts`（上限のちょうどと超えた場合） | PR-6 |
| AC-25 | manual | `staff.md` の `waiting_human` の提示を PR-7 のレビューで読む | PR-7 |
| AC-26 | manual | `staff.md` がワーカーの質問に答えず、出力の中身で手順を選ばないことを PR-7 のレビューで読む | PR-7 |
| AC-26 | static | `cmd/chief/docs_test.go::TestNoDirectHerdrInvocation`（`staff.md` を含むコマンドの文書が herdr を直接呼ばない） | PR-7 |
| AC-27 | test | `chief/staff_test.go::TestStaffNextStopReasons`（止めた理由の種類ごと） | PR-6 |
| AC-27 | static | `chief/staff_doc_test.go::TestStaffDefinitionNamesToolValues`（`staff.md` の止めた理由の表が道具の止めた理由の一覧と等しく、道具の出力の種類のそれぞれに `staff.md` の分岐がある） | PR-7 |
| AC-28 | test | `chief/staff_records_test.go::TestStaffRecordsStrictRead`、`chief/staff_ancestry_test.go::TestAncestryUnreadable`、`chief/staff_test.go::TestStaffNextStopReasons` の `PR unreadable`・`threads unreadable`、`chief/staff_next_test.go::TestStaffNextResultUnreadable` | PR-2・PR-5・PR-6 |
| AC-29 | manual | `staff.md` が `staff-next` をバックグラウンドの実行で呼ぶことを PR-7 のレビューで読む | PR-7 |
| AC-30・AC-31 | test | `chief/staff_test.go::TestStaffNextAssignmentStartAndEnd`（始めと終わりの項目）、`chief/staff_next_test.go::TestStaffNextResultUnreadable`（読めなかった項目）、`chief/staff_send_test.go::TestStaffRecorderWritesStartBeforeInput`（最初の入力の時点で始めの記録がある）、`::TestStaffRecorderNeverWritesStop` | PR-5・PR-6 |
| AC-32 | test | `chief/staff_test.go::TestStaffOutputsCarryNoWorkerText`（偽の入力に入れた固有の文字列が、記録のバイトと各サブコマンドの出力にない） | PR-6 |
| AC-34 | test | `chief/staff_doc_test.go` の 6.4 と 5.4.37 のガードのテスト（ステップ 6-3。記録の項目名と種類の名前がコードと等しい） | PR-6 |
| AC-34 | manual | `chief_architecture.md` の 6.4 の依頼の記録の説明の文を PR-6 のレビューで読む | PR-6 |
| AC-35・AC-36b | test | `send_test.go`・`relay_test.go`・`resetoffer_test.go`・`autosend_test.go`・`conflict_test.go`・`create_send_test.go` の staff 稼働中と読めない記録の場合（`chief/send_test.go::TestSendBlockedByStaffAndRemovesStaleStaffPane` など）、`table_test.go`・`pending_test.go`・`removal_test.go` の staff 稼働中の行 | PR-2 |
| AC-37 | test | `chief/send_test.go::TestTargetPaneStaffProcessChanged`（staff の pane のプロセスが記録と違うときに送らない）、`chief/table_test.go` の要確認の行 | PR-2 |
| AC-35・AC-36b | test | `chief/staff_integration_test.go::TestStaffIntegrationFixprRunprMerge`（staff 稼働中は chief が送らず、終われば送る）、`::TestStaffIntegrationExclusionContention`（worktree の排他を分け合う） | PR-6 |
| AC-36 | test | `chief/autosend_test.go::TestAutoSendAfterStaffReleased` | PR-2 |
| AC-36a | test | `chief/send_test.go::TestTargetPaneSkipsStaffPane`、`reset_test.go`・`running_test.go`・`autosend_test.go` の記録がある場合 | PR-2 |
| AC-38・AC-40 | manual | `CLAUDE.md` の「Tool Execution Safety」の `/staff` の項を PR-7 のレビューで読む | PR-7 |
| AC-38 | test | `chief/network_test.go` の staff のサブコマンドの場合（読み取りだけを走らせ、書き込みの `gh` を走らせない） | PR-6 |
| AC-39 | static | `cmd/chief/docs_test.go::TestSettingsAsksBeforeRemove`（2 つの規則があり、ほかの chief の `ask` の規則がない）、`::TestStaffDefinitionInvocations`（PR-7 で、`staff-start`・`staff-release` の呼び出しが規則に当たり、`staff-next` の呼び出しがどの規則にも当たらない）、`::TestSettingsDeniesPaneInput` | PR-6・PR-7 |
| AC-39 | test | `chief/staff_ancestry_test.go::TestStaffNextRefusesOtherPane`、`chief/staff_test.go::TestStaffNextFromOtherPaneTypesNothing`、`::TestStaffRelease`（ワーカーの pane からの `staff-release` を拒む）、`::TestStaffStartFromOpenCodePane` | PR-5・PR-6 |
| AC-39 | diff | 下の「差分の記録（AC-39）」（記録した差分の読み取り。`.claude/settings.json` の差分が 2 つの `ask` の規則の追加に限られる） | PR-6 |
| AC-41 | manual | 要件書の PR（#1285）で `docs/translation_glossary.md` に入った 9 行を、そのレビューで読んだ（本計画では足さない） | - |

-   **AC-41:** 9 行はすでに `docs/translation_glossary.md:211-219` にある（commit `ee2d1bbe`）。中身は要件書の PR のレビューで読んだので、本計画では確かめを足さない。
-   **F-001 の「引数が不正」:** `cmd/chief/main_test.go::TestRunUsageErrors` に `--pr` の不正な形（10 桁、先頭の `0`、符号、`#`）を足し、9 桁を受け付ける場合を確かめる（PR-6）。`staff.md` の側は PR-7 のレビューで読む（manual）。
-   **`/runpr <PR> --staff` の形:** `paneinput` の構築子（PR-5）、作業中のコマンドの読み取り（PR-2）、`runpr.md` の step 1（PR-3）の 3 か所が同じ形を持つ。`chief/running_test.go::TestRunningCommandTextMatchesThePaneInput` と、ステップ 6-3 の `runpr.md` の文書の値のテストで確かめる（PR-6）。

### 差分の記録（AC-06a）

記録した差分の読み取りとする。`_context.md` の差分は、「Command routing」の表の見出し・区切り・Effort の欄・staff の行と、その説明の行に限られ、小さいためである。比べるパスは `.claude/commands/_context.md` だけとする。

Diff record (AC-06a):

- Compared paths: `.claude/commands/_context.md`
- Merge-base: `1ded4e94baf066cb2db4fae81627b19e118ea5e0`
- Compared commit: `8034ed77a411a046048aa002a52f5c65c5cfe151`

Path diff:

````text
diff --git a/.claude/commands/_context.md b/.claude/commands/_context.md
index 75e5b421126a14edc0f65ecef2958e897a8a5386..650af19e40746c6adb31e15f7485195f13d3898b 100644
--- a/.claude/commands/_context.md
+++ b/.claude/commands/_context.md
@@ -181,23 +181,24 @@ command to another agent or model, edit its row here; nothing else changes.
 This section stays outside "PR marker conventions", whose two-cell rows
 the decision tool reads as old values.

-| Row | Command | Agent | Model |
-|---|---|---|---|
-| `task-documents` | `/mkreq`, `/mkarch`, `/mkplan` | Claude Code | `opus` |
-| `runplan-high` | `/runplan` for the requirement `high` | Claude Code | `opus` |
-| `runplan-standard+high-review` | `/runplan` for the requirement `standard+high-review` | Claude Code | `sonnet` |
-| `runplan-low` | `/runplan` for the requirement `low` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` |
-| `runplan-takeover` | `/runplan` handed back to open the PR after an OpenCode run stopped before it | Claude Code | `sonnet` |
-| `runpr` | `/runpr` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` |
-| `mergemain` | `/mergemain` | Claude Code | `opus` |
-| `fixpr-documents` | `/fixpr` for a documents PR | Claude Code | `opus` |
-| `fixpr-high` | `/fixpr` for a plan PR of the requirement `high` | Claude Code | `opus` |
-| `fixpr-standard+high-review` | `/fixpr` for a plan PR of the requirement `standard+high-review` | Claude Code | `opus` |
-| `fixpr-low` | `/fixpr` for a plan PR of the requirement `low` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` |
-| `fixpr-other` | `/fixpr` for any other PR | Claude Code | `opus` |
+| Row | Command | Agent | Model | Effort |
+|---|---|---|---|---|
+| `task-documents` | `/mkreq`, `/mkarch`, `/mkplan` | Claude Code | `opus` | `medium` |
+| `runplan-high` | `/runplan` for the requirement `high` | Claude Code | `opus` | `medium` |
+| `runplan-standard+high-review` | `/runplan` for the requirement `standard+high-review` | Claude Code | `sonnet` | `medium` |
+| `runplan-low` | `/runplan` for the requirement `low` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` | `high` |
+| `runplan-takeover` | `/runplan` handed back to open the PR after an OpenCode run stopped before it | Claude Code | `sonnet` | `medium` |
+| `runpr` | `/runpr` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` | `high` |
+| `mergemain` | `/mergemain` | Claude Code | `opus` | `medium` |
+| `fixpr-documents` | `/fixpr` for a documents PR | Claude Code | `opus` | `medium` |
+| `fixpr-high` | `/fixpr` for a plan PR of the requirement `high` | Claude Code | `opus` | `medium` |
+| `fixpr-standard+high-review` | `/fixpr` for a plan PR of the requirement `standard+high-review` | Claude Code | `opus` | `medium` |
+| `fixpr-low` | `/fixpr` for a plan PR of the requirement `low` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` | `high` |
+| `fixpr-other` | `/fixpr` for any other PR | Claude Code | `opus` | `medium` |
+| `staff` | `/staff` | Claude Code | `claude-haiku-*` | `-` |

 - **Row** is the name the other tables and `chief` use for the row; `chief`
-  reads every row, so each of the twelve rows above must stay, once. The
+  reads every row, so each of the thirteen rows above must stay, once. The
   definition of the classes the five `fixpr-` rows name is not copied here:
   it lives in `internal/fixprroute` and in the architecture document of the
   task that added them, and `fixprroute.Class.RoutingRow` is the only place
@@ -208,13 +209,23 @@ the decision tool reads as old values.
   row is the one exception to "edit its row here; nothing else changes":
   with OpenCode in it, the table is still read, and `chief` is to send no
   `/mergemain`.
+- **The `staff` row** names the agent and model ID pattern for `/staff`. With
+  OpenCode in it, the table is still read so `chief`'s other rows keep working,
+  and `staff` does not start.
 - **Agent** is `Claude Code` or `OpenCode`.
 - **Model** is, for Claude Code, the argument of `/model` (`opus` or
   `sonnet`); for OpenCode, the whole text its status line shows between the
   first and the last ` · ` (after the only ` · ` for a model with no
-  reasoning effort), printable ASCII words separated by single spaces.
+  reasoning effort), printable ASCII words separated by single spaces; for the
+  `staff` row, a model ID pattern in the grammar of `Verification pattern` in
+  "Harness model mapping" below (a literal model ID or a trailing-`*` prefix,
+  never `-`).
+- **Effort** is, for Claude Code rows, one of `low`, `medium`, `high`, `xhigh`,
+  or `max`; for OpenCode rows, a single printable ASCII word matching the text
+  after the last ` · ` of its status line, or `-` for a model with no reasoning
+  effort; for the `staff` row, `-`.
 - A table `chief` cannot read (a missing or repeated row, another column, an
-  agent or a model outside these sets) makes it send nothing.
+  agent, model, or effort outside these sets) makes it send nothing.

 ### Harness model mapping

````

### 差分の記録（AC-20）

記録した差分の読み取りに、挙げた行の分類を添える。比べるパスは `.claude/commands/runpr.md` だけとする。分類は、ステップ 3-1 で挙げた行（`fixpr` を含む行と、AC-20 の場面を扱う節の行）ごとに、merge-base の `runpr.md` の行番号、止まる箇所か、その理由を書く。merge-base の commit の ID と、挙げるのに使ったコマンドとその出力の行数も書く。分類の表はコードブロックに入れ、下の `Diff record (AC-20):` の行より前に置く（計画の印の語をコードブロックの外に書かないためと、記録の確かめ直しが `Diff record` の行の後のコードブロックを記録の出力として読むため）。

- Merge-base: `0893827b588133c30747a046b1e75b76c9b15012`
- 抽出 (1)（`fixpr` を含むすべての行。出力 93 行）:
  ````bash
  git --no-replace-objects show 0893827b588133c30747a046b1e75b76c9b15012:.claude/commands/runpr.md | grep -n 'fixpr'
  ````
- 抽出 (2)（AC-20 の場面を扱う節を見出しで選んだすべての行：`- **While any thread is unresolved**`〜`- **Escalation.**` の手前、`- When no manual PR review is \`waiting\` and no unseen thread is left, look at`〜`- Wait for the repository's GitHub Actions CI checks` の手前、`1. **Deferred question**`〜`2. Run \`.claude/commands/mergepr.md\`` の手前、`   - **Free-text answers.**`〜`   Each time this question is asked again` の手前。出力 245 行）:
  ````bash
  git --no-replace-objects show 0893827b588133c30747a046b1e75b76c9b15012:.claude/commands/runpr.md | awk '/^- \*\*While any thread is unresolved\*\*/ { on=1 } /^- \*\*Escalation\.\*\*/ { on=0 } /^- When no manual PR review is `waiting` and no unseen thread is left, look at/ { on=1 } /^- Wait for the repository'\''s GitHub Actions CI checks/ { on=0 } /^1\. \*\*Deferred question\*\*/ { on=1 } /^2\. Run `\.claude\/commands\/mergepr\.md`/ { on=0 } /^   - \*\*Free-text answers\.\*\*/ { on=1 } /^   Each time this question is asked again/ { on=0 } on { printf "%d:%s\n", NR, $0 }'
  ````
- 和集合の行数: 301 行（`staff mode の規則で止まる箇所` 212 行、`止まる箇所ではない` 89 行）

````text
| 行番号 | 抽出元 | 分類 | 理由 |
|---|---|---|---|
| 7 | (1) | 止まる箇所ではない | 冒頭の参照（fixpr.md と mergepr.md の所在） |
| 18 | (1) | 止まる箇所ではない | 冒頭のガードツール fixprguard の説明 |
| 23 | (1) | 止まる箇所ではない | 冒頭の不信データ規則（fixpr 報告の扱い説明） |
| 25 | (1) | 止まる箇所ではない | 冒頭の fixprguard --protocol 規則の説明 |
| 29 | (1) | 止まる箇所ではない | 冒頭の fixprguard --reviewer 規則の説明 |
| 30 | (1) | 止まる箇所ではない | 冒頭の fixprguard --reviewer 対象サブコマンドの説明 |
| 36 | (1) | 止まる箇所ではない | 冒頭の _context.md を読み直さない理由説明 |
| 38 | (1) | 止まる箇所ではない | 冒頭の fixprguard 異常終了時の停止規則 |
| 102 | (1) | 止まる箇所ではない | Authorization の fixprguard 操作一覧 |
| 115 | (1) | 止まる箇所ではない | Authorization の fixprguard edit-pr 操作一覧 |
| 119 | (1) | 止まる箇所ではない | Authorization の fixpr.md・mergepr.md 承認範囲の説明 |
| 123 | (1) | 止まる箇所ではない | /runpr の宣言の段落（渡す PR 番号の規則） |
| 125 | (1) | 止まる箇所ではない | /runpr の宣言の段落（fixpr.md 呼び出し時の宣言） |
| 126 | (1) | 止まる箇所ではない | /runpr の宣言の段落（fixpr.md の宣言の節への参照） |
| 228 | (1) | 止まる箇所ではない | step 1: fixprguard head 呼び出し（staff mode でも実行） |
| 235 | (1) | 止まる箇所ではない | step 1: fork 拒否時の停止説明（すでに fixpr を走らせずに止まる） |
| 243 | (1) | 止まる箇所ではない | step 1: fixprguard プロトコル不一致時の再インストール案内 |
| 246 | (1) | 止まる箇所ではない | step 1: fixprguard_guide.md への参照 |
| 253 | (1) | 止まる箇所ではない | step 1: fixprguard interaction-limits 呼び出し（staff mode でも実行） |
| 258 | (1) | 止まる箇所ではない | step 1: interaction-limits は 1 回だけ読む説明 |
| 274 | (1) | 止まる箇所ではない | step 1: 操作制限停止時の説明（すでに fixpr を走らせずに止まる） |
| 277 | (1) | 止まる箇所ではない | step 1: fixprguard_guide.md 10 章への参照 |
| 310 | (1) | 止まる箇所ではない | step 1: gh pr checkout の理由説明 |
| 372 | (1) | 止まる箇所ではない | step 2: PRE_MERGE Approvals の対象説明（draft に戻された文書の例示） |
| 435 | (1) | 止まる箇所ではない | step 3 の見出し行（本文の 564 行の直前で止まる） |
| 441 | (1) | 止まる箇所ではない | step 3 冒頭: fixprguard review-state の autoReview 無視の説明 |
| 445 | (1) | 止まる箇所ではない | step 3 冒頭: ローカルレビュー（fixpr Phase 4.5）の背景説明 |
| 450 | (1) | 止まる箇所ではない | step 3: 不信入力を fixprguard 経由で読む規則 |
| 459 | (1) | 止まる箇所ではない | step 3: fixprguard mentions 呼び出し（staff mode でも実行） |
| 468 | (1) | 止まる箇所ではない | step 3: fixprguard review-state 呼び出し（staff mode でも実行） |
| 474 | (1) | 止まる箇所ではない | step 3: fixprguard mentions の結果を読む記述 |
| 481 | (1) | 止まる箇所ではない | step 3: mentions unreadable 停止時の説明（すでに fixpr を走らせずに止まる） |
| 487 | (1) | 止まる箇所ではない | step 3: 他人メンション停止時の説明（すでに fixpr を走らせずに止まる） |
| 555 | (1) | 止まる箇所ではない | step 3: fixprguard list 呼び出し（未解決スレッド確認のため staff mode でも実行） |
| 564 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 565 | (2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 566 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 567 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 568 | (2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 569 | (2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 570 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 571 | (2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 572 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 573 | (2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 574 | (2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 575 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 576 | (2) | staff mode の規則で止まる箇所 | step 3: 未解決スレッドへの fixpr.md 実行（trusted 偽も含み、564 行の直前で止まる） |
| 577 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 578 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 579 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 580 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 581 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 582 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 583 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 584 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 585 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 586 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 587 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 停止時の扱い（実装 PR の除外スレッドを含む。564 行で止まるため入らない） |
| 665 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 666 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 667 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 668 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 669 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 670 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 671 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 672 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 673 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 674 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 675 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 676 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 677 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 678 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 679 | (1)(2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 680 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 681 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 682 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 683 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 684 | (2) | staff mode の規則で止まる箇所 | step 3: fixpr 報告の deferred・除外・想定外の著者・変わったスレッドの扱いと再実行（564 行で止まり、到達しても直前で止まる） |
| 685 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 686 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 687 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 688 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 689 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 690 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 691 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 692 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 693 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 694 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 695 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 696 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 697 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 698 | (1)(2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 699 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 700 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 701 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 702 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 703 | (2) | staff mode の規則で止まる箇所 | step 3: 想定外の著者のスレッドの名指しと fixpr.md 実行（564 行で止まり、到達しても直前で止まる） |
| 708 | (1) | 止まる箇所ではない | step 3: fixprguard ci-checks 呼び出し（未解決スレッドがないときに実行） |
| 721 | (1) | 止まる箇所ではない | step 3: CI 失敗後の説明（後から push した修正は fixpr がレビューする説明） |
| 745 | (1) | 止まる箇所ではない | step 4: 質問前の fixprguard mentions 呼び出し（staff mode でも実行） |
| 746 | (1) | 止まる箇所ではない | step 4: 質問前の fixprguard review-state 呼び出し（staff mode でも実行） |
| 784 | (1) | staff mode の規則で止まる箇所 | step 4: review-state 変化時に準備を捨てて step 3 へ戻り fixpr を走らせる箇所（step 3 で未解決スレッドがあれば 564 行の直前で止まる） |
| 837 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 838 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 839 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 840 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 841 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 842 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 843 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 844 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 845 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 846 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 847 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 848 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 849 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 850 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 851 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 852 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 853 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 854 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 855 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 856 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 857 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 858 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 859 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 860 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 861 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 862 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 863 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 864 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 865 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 866 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 867 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 868 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 869 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 870 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 871 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 872 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 873 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 874 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 875 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 876 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 877 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 878 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 879 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 880 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 881 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 882 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 883 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 884 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 885 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 886 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 887 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 888 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 889 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 890 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 891 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 892 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 893 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 894 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 895 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 896 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 897 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 898 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 899 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 900 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 901 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 902 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 903 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 904 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 905 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 906 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 907 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 908 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 909 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 910 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 911 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 912 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 913 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 914 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 915 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 916 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 917 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 918 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 919 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの質問と選択肢（step 3 で止まり、到達しても直前で止まる） |
| 920 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 921 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 922 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 923 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 924 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 925 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 926 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 927 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 928 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 929 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 930 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 931 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 932 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 933 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 934 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 935 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 936 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 937 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 938 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 939 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 940 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 941 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 942 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 943 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 944 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 945 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 946 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 947 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 948 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 949 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 950 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 951 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 952 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 953 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 954 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 955 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 956 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 957 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 958 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 959 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 960 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 961 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 962 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 963 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 964 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 965 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 966 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 967 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 968 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 969 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 970 | (2) | staff mode の規則で止まる箇所 | step 4 item 1: deferred スレッドの追跡 issue への移動と返信・解決（到達しても直前で止まり何も書き込まない） |
| 971 | (2) | 止まる箇所ではない | step 4 item 1 末尾の区切り空行 |
| 1057 | (1) | 止まる箇所ではない | step 4 item 3: 詳細ファイルの項目（fixpr の未追記訂正。staff mode では該当なし） |
| 1074 | (1) | 止まる箇所ではない | step 4 item 3: 詳細ファイルに fixprguard review-state の結果を書く記述 |
| 1265 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述回答全体の導入文（drop とメッセージ修正は staff mode でも有効） |
| 1266 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述回答全体の導入文（drop とメッセージ修正は staff mode でも有効） |
| 1267 | (2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1268 | (2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1269 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1270 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1271 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1272 | (2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1273 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1274 | (1)(2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1275 | (2) | staff mode の規則で止まる箇所 | step 4 item 3: 3 文書 PR の除外スレッドの番号上書きと fixpr.md 実行（step 3 で止まり、到達しても直前で止まる） |
| 1276 | (2) | 止まる箇所ではない | step 4 item 3: 番号回答にならない数字入力の再質問（fixpr.md を走らせず書き込みもしない） |
| 1277 | (2) | 止まる箇所ではない | step 4 item 3: 番号回答にならない数字入力の再質問（fixpr.md を走らせず書き込みもしない） |
| 1278 | (2) | 止まる箇所ではない | step 4 item 3: 番号回答にならない数字入力の再質問（fixpr.md を走らせず書き込みもしない） |
| 1279 | (2) | 止まる箇所ではない | step 4 item 3: 番号回答にならない数字入力の再質問（fixpr.md を走らせず書き込みもしない） |
| 1280 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1281 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1282 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1283 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1284 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1285 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1286 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1287 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1288 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1289 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1290 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1291 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1292 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1293 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1294 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1295 | (2) | 止まる箇所ではない | step 4 item 3: 訂正の行の drop 回答（スレッドや fixpr と無関係で staff mode でも有効） |
| 1296 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1297 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1298 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1299 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1300 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1301 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1302 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1303 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1304 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1305 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1306 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1307 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1308 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1309 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1310 | (2) | 止まる箇所ではない | step 4 item 3: 自由記述によるマージメッセージ修正（スレッドや fixpr と無関係で staff mode でも有効） |
| 1311 | (2) | 止まる箇所ではない | step 4 item 3 の Free-text answers 末尾の区切り空行 |
| 1350 | (1) | 止まる箇所ではない | step 4 item 3: 手動 PR レビュー依頼前の fixprguard review-state 再読み取り（AC-21） |
| 1374 | (1) | 止まる箇所ではない | step 4 item 3: 手動 PR レビュー待ちの fixprguard review-state ポーリング（AC-21） |
| 1375 | (1) | 止まる箇所ではない | step 4 item 3: 手動 PR レビュー待ちの fixprguard mentions ポーリング（AC-21） |
| 1391 | (1) | staff mode の規則で止まる箇所 | step 4 item 3: 手動 PR レビュー完了後に step 3 へ戻り fixpr を走らせる箇所（AC-21。未解決スレッドが開いていれば 564 行の直前で止まる） |
| 1410 | (1) | 止まる箇所ではない | step 4 item 3: 手動 PR レビュー停止表の fixprguard 更新案内 |
| 1433 | (1) | 止まる箇所ではない | step 4 item 3: 通常の進め方へ戻す手順 1（THREADS は fixpr 報告由来のため staff mode では空） |
| 1435 | (1) | 止まる箇所ではない | step 4 item 3: 通常の進め方へ戻す手順 1（fixprguard list で未解決に絞る説明） |
| 1439 | (1) | 止まる箇所ではない | step 4 item 3: 通常の進め方へ戻す手順 1 の fixprguard list 呼び出し |
| 1474 | (1) | 止まる箇所ではない | step 4 item 3: 通常の進め方へ戻す手順 5（fixprguard edit-pr の末尾改行拒否の説明） |
| 1488 | (1) | 止まる箇所ではない | step 4 item 3: 通常の進め方へ戻す手順 5 の fixprguard edit-pr 呼び出し |
| 1498 | (1) | staff mode の規則で止まる箇所 | step 4 item 3: 通常の進め方へ戻す手順 6（step 2 の戻し再開経路で Returned thread の未解決スレッドを fixprguard list で絞る箇所。staff mode では未解決があれば戻し手順 3〜6 の前に止まる） |
| 1506 | (1) | staff mode の規則で止まる箇所 | step 4 item 3: 通常の進め方へ戻す手順 6 の fixprguard reply 呼び出し（step 2 の戻し再開経路で未解決スレッドへ返信しうるため、staff mode では未解決があれば戻し手順 3〜6 の前に止まり書き込まない） |
| 1524 | (1) | staff mode の規則で止まる箇所 | step 4 item 3: 通常の進め方へ戻す手順 7 で step 3 へ戻り除外スレッドに fixpr を再実行する記述（step 3 で未解決スレッドがあれば 564 行の直前で止まる） |
| 1554 | (1) | 止まる箇所ではない | step 4 item 4: PRE_MERGE push 後の fixprguard list 呼び出し（新スレッド検知のため staff mode でも実行） |
| 1557 | (1) | staff mode の規則で止まる箇所 | step 4 item 4: 新スレッド検知時に準備を捨てて step 3 へ戻り fixpr 等で扱う記述（step 3 で 564 行の直前で止まる） |
````

Diff record (AC-20):

- Compared paths: `.claude/commands/runpr.md`
- Merge-base: `0893827b588133c30747a046b1e75b76c9b15012`
- Compared commit: `526153eb05765b351edc5c5e7efa0fbe0f00f877`

Path diff:

````text
diff --git a/.claude/commands/runpr.md b/.claude/commands/runpr.md
index 3c7b68a40be6caefe9d96a252b523e04093e6741..0851a9a205fc6caa46f51c4db5bccf24d71aa159 100644
--- a/.claude/commands/runpr.md
+++ b/.claude/commands/runpr.md
@@ -128,10 +128,43 @@ declaration"), so it skips its Phase 0 and its routing guidance: step 1 and
 step 3 of this command have already checked the interaction limits and the
 mentions. The declaration holds for that one run only.

+**Staff mode.** When invoked with `<number> --staff` (step 1), this command runs
+in **staff mode** (separate from the `/runpr` declaration above). In staff mode,
+never run `fixpr.md`, and never enter any place below that fixes unresolved
+threads or asks the user about or acts on `fixpr`-reported or untrusted threads
+(fixing unresolved threads, `deferred` / excluded / changed threads, naming
+untrusted threads, moving deferred threads to a tracking issue, or overriding
+excluded threads). Whenever `fixprguard list` reports one or more unresolved
+threads (`trusted` true or false) — or execution would enter any of those places
+— stop immediately before entering it, report in Japanese that `/runpr` stopped
+because unresolved review threads exist, and write nothing to the PR or to any
+review thread. When step 2 finds "A return in progress" whose return commit
+lists any `Returned thread:` entry that `fixprguard list` still shows
+unresolved, stop before running return steps 3–6, report the same in Japanese,
+and write nothing to the PR or to any review thread (never run `fixprguard
+reply` in return step 6 on an unresolved thread). When a step in step 4 returns
+to step 2 or step 3 (after a manual PR review completes, `review-state` changes,
+a return to the full process finishes, or a new thread appears after PRE_MERGE),
+discard any remaining `mergepr` preparation as that step says and return first,
+and stop in step 3 under this rule if `fixprguard list` finds any unresolved
+thread. When no unresolved thread exists, staff mode still checks CI and asks
+the merge question in step 4 as usual; if the user requests a manual PR review
+and threads open afterward, returning to step 3 stops under this rule once
+`fixprguard list` finds them. When `--staff` is not passed, this paragraph does
+not apply and every step runs unchanged.
+
 ## 1. Resolve the PR, and create it for a standalone change

 - `git fetch origin main`.
 - Resolve the PR:
+  - a PR number with `--staff` (staff mode: `/runpr <number> --staff`, where
+    `<number>` is ASCII decimal digits only, with no sign, no leading `0`, no
+    `#`, and at most 9 digits, separated from `--staff` by a single ASCII
+    space): resolve with `gh pr view <number> --json number,url,state,headRefName`
+    and run in staff mode (see "Staff mode" above); if no such PR exists, stop
+    and report rather than treating it as a standalone change. `--staff` pairs
+    only with a PR number, never with a task ID, a branch, `#<number>`, or no
+    PR number; stop and report on any other use of `--staff`;
   - a task ID: the current branch's PR when its head branch is named for that
     task, otherwise the open PR whose head branch is
     (`gh pr list --state open --json number,headRefName,url`, then match the
@@ -574,6 +607,9 @@ posts a PR review request on its own.
   `list`, Escalation, and CI are checked again on the new head.
   The set includes the untrusted threads (`trusted` false in `list`): `fixpr`
   reports them without processing them.
+  In staff mode, do not run `fixpr.md`: stop before entering this item whenever
+  `fixprguard list` reports any unresolved thread (`trusted` true or false; see
+  "Staff mode" above).
 - **When `fixpr` stops.** When `fixpr` stops without finishing its round —
   out-of-scope changes the user chose not to continue with, `judged-set-changed`
   (changes appeared after the judgment), `git-state-changed`, a work tree with
@@ -701,6 +737,8 @@ posts a PR review request on its own.
     command proceed to the merge.
   - When another reason to stop also holds, do not ask: stop and report every
     reason, the untrusted threads with their URLs and reasons included.
+  In staff mode, do not enter this item; stop before it as "Staff mode" above
+  says.
 - Wait for the repository's GitHub Actions CI checks on `<head>` (the agreed
   `head` from `review-state`) to finish, ignoring external reviewer CheckRuns:

````

### 差分の記録（AC-22）

記録した差分の読み取りとする。`runpr.md` の差分は、step 1 の引数の形と staff mode の段落とそこからの参照に限られ、小さいためである。比べるパスは `.claude/commands/runpr.md` だけとする。

Diff record (AC-22):

- Compared paths: `.claude/commands/runpr.md`
- Merge-base: `0893827b588133c30747a046b1e75b76c9b15012`
- Compared commit: `526153eb05765b351edc5c5e7efa0fbe0f00f877`

Path diff:

````text
diff --git a/.claude/commands/runpr.md b/.claude/commands/runpr.md
index 3c7b68a40be6caefe9d96a252b523e04093e6741..0851a9a205fc6caa46f51c4db5bccf24d71aa159 100644
--- a/.claude/commands/runpr.md
+++ b/.claude/commands/runpr.md
@@ -128,10 +128,43 @@ declaration"), so it skips its Phase 0 and its routing guidance: step 1 and
 step 3 of this command have already checked the interaction limits and the
 mentions. The declaration holds for that one run only.

+**Staff mode.** When invoked with `<number> --staff` (step 1), this command runs
+in **staff mode** (separate from the `/runpr` declaration above). In staff mode,
+never run `fixpr.md`, and never enter any place below that fixes unresolved
+threads or asks the user about or acts on `fixpr`-reported or untrusted threads
+(fixing unresolved threads, `deferred` / excluded / changed threads, naming
+untrusted threads, moving deferred threads to a tracking issue, or overriding
+excluded threads). Whenever `fixprguard list` reports one or more unresolved
+threads (`trusted` true or false) — or execution would enter any of those places
+— stop immediately before entering it, report in Japanese that `/runpr` stopped
+because unresolved review threads exist, and write nothing to the PR or to any
+review thread. When step 2 finds "A return in progress" whose return commit
+lists any `Returned thread:` entry that `fixprguard list` still shows
+unresolved, stop before running return steps 3–6, report the same in Japanese,
+and write nothing to the PR or to any review thread (never run `fixprguard
+reply` in return step 6 on an unresolved thread). When a step in step 4 returns
+to step 2 or step 3 (after a manual PR review completes, `review-state` changes,
+a return to the full process finishes, or a new thread appears after PRE_MERGE),
+discard any remaining `mergepr` preparation as that step says and return first,
+and stop in step 3 under this rule if `fixprguard list` finds any unresolved
+thread. When no unresolved thread exists, staff mode still checks CI and asks
+the merge question in step 4 as usual; if the user requests a manual PR review
+and threads open afterward, returning to step 3 stops under this rule once
+`fixprguard list` finds them. When `--staff` is not passed, this paragraph does
+not apply and every step runs unchanged.
+
 ## 1. Resolve the PR, and create it for a standalone change

 - `git fetch origin main`.
 - Resolve the PR:
+  - a PR number with `--staff` (staff mode: `/runpr <number> --staff`, where
+    `<number>` is ASCII decimal digits only, with no sign, no leading `0`, no
+    `#`, and at most 9 digits, separated from `--staff` by a single ASCII
+    space): resolve with `gh pr view <number> --json number,url,state,headRefName`
+    and run in staff mode (see "Staff mode" above); if no such PR exists, stop
+    and report rather than treating it as a standalone change. `--staff` pairs
+    only with a PR number, never with a task ID, a branch, `#<number>`, or no
+    PR number; stop and report on any other use of `--staff`;
   - a task ID: the current branch's PR when its head branch is named for that
     task, otherwise the open PR whose head branch is
     (`gh pr list --state open --json number,headRefName,url`, then match the
@@ -574,6 +607,9 @@ posts a PR review request on its own.
   `list`, Escalation, and CI are checked again on the new head.
   The set includes the untrusted threads (`trusted` false in `list`): `fixpr`
   reports them without processing them.
+  In staff mode, do not run `fixpr.md`: stop before entering this item whenever
+  `fixprguard list` reports any unresolved thread (`trusted` true or false; see
+  "Staff mode" above).
 - **When `fixpr` stops.** When `fixpr` stops without finishing its round —
   out-of-scope changes the user chose not to continue with, `judged-set-changed`
   (changes appeared after the judgment), `git-state-changed`, a work tree with
@@ -701,6 +737,8 @@ posts a PR review request on its own.
     command proceed to the merge.
   - When another reason to stop also holds, do not ask: stop and report every
     reason, the untrusted threads with their URLs and reasons included.
+  In staff mode, do not enter this item; stop before it as "Staff mode" above
+  says.
 - Wait for the repository's GitHub Actions CI checks on `<head>` (the agreed
   `head` from `review-state`) to finish, ignoring external reviewer CheckRuns:

````

### 差分の記録（AC-39）

記録した差分の読み取りとする。`.claude/settings.json` の差分は 2 つの `ask` の規則の追加に限られ、小さいためである。比べるパスは `.claude/settings.json` だけとする。

Diff record (AC-39):

- Compared paths: `.claude/settings.json`
- Merge-base: `7f35a273318095fc8a75f262540b5ed3730829af`
- Compared commit: `b373d20ea81d22098e48ca47fa1a3fb6121ed49e`

Path diff:

````text
diff --git a/.claude/settings.json b/.claude/settings.json
index 1079acfdfea8215d6f9e84b3a8f1ff69af1dfdb3..8e814cdb57e3bb5f26f74fa583670ff3548bfbb9 100644
--- a/.claude/settings.json
+++ b/.claude/settings.json
@@ -11,6 +11,8 @@
     ],
     "ask": [
       "Bash(chief remove *)",
+      "Bash(chief staff-start *)",
+      "Bash(chief staff-release *)",
       "Bash(mergepr mergemain-restore *)"
     ],
     "deny": [
````

### 実地の確かめの記録

人が行った確かめの結果である（ステップ 8-1）。run の値（run、手順、送り先、モデル、effort、`outcome`、`stop`）は、状態のディレクトリ（`~/.local/state/yt2column/chief/`）の staff の記録から、PR の状態は GitHub から、`/effort` は Claude Code の transcript から、読み取りだけで取った。次の項目は、人が画面で見て報告した値で、ファイルでは確かめていない。`chief staff-next` を呼んだときの拒否の応答（`outcome`・`reason`・`detail`）、`staff-release` と `staff-next` の出力の `released: true`（標準出力にだけ出て、記録のファイルには残らない）、#1386 の `/clear` と staff の結果の喪失、#1386 のマージ時刻、OpenCode の状態行の標本、ワーカーの画面の表示である。時刻は JST である。

**使った道具。**

-   **chief:** プロトコル番号 `14`、`vcs.revision=8a905c8de5d580ee588c79df37395bf5c68fac59`（`vcs.modified=false`）。この revision は `main` のコミットではなく、PR #1385 のブランチの head で、PR-6（#1365）と PR-7（#1371）を含む。`docs/` の外は、その PR のマージ後の `origin/main`（`cdb2441d`）と同じである（`git diff 8a905c8d origin/main -- . ':!docs'` が空だった）。PR-7（#1371）のマージの時点の `13` から、タスク 0157 の PR（#1377）が上げた。`origin/main` の `staff.md` の `--protocol` と `internal/chief/records.go` は、どちらも `14` である。
-   **記録に番号がない run:** #1385 の run は、当時の番号を記録していない。成功したことから、その時点の `staff.md` と道具の番号が合っていたことだけが言える。
-   **実施日:** 2026-12-09〜2026-12-10。

**対象の PR と run。**

| PR | タスク | run | 最初の依頼の送信 | 手順と送り先 | 終わり |
|---|---|---|---|---|---|
| #1385 | 0159 | `c5c9f550…` | 12-09 17:24 | `runpr` → OpenCode | `ended`・`merged`（`staff-end` あり、17:39） |
| #1386 | 0158 | `f2763fd6…` | 12-09 17:36 | `runpr` → OpenCode | PR は 17:50 にマージ。staff のセッションを誤って `/clear` して staff の結果を失い、人が `staff-release` で解放した（`staff-end` は `released`） |
| #1389 | 0158 | `1fb9c47e…` | 12-10 06:42 | `runpr` → OpenCode（`threads`）→ `fixpr` → Claude Code（`no_threads`）→ `runpr` → OpenCode | `ended`・`merged`（`staff-end` あり、07:28） |
| #1373 | 0141 | `37b09adf…` | 12-10 06:52 | `runpr` → OpenCode（`threads`）→ `fixpr` → Claude Code（スレッド 3 件が残る） | `stopped`・`threads_left`、`released: true`（07:38）。マージは人が後で行う |

-   モデルと effort は、OpenCode が `DeepSeek V4.1 Flash 1017 OpenCode Go`・`high`、Claude Code の `fixpr` が `opus`・`medium` である。`fixpr` の区分は、#1389 が `documents`、#1373 が `high` だった。
-   どの依頼も、staff が打った入力は AC-13 が許すものだけだった（`inputs` は `new`・`command`、または `clear`・`model`・`effort`・`command`）。`inputs` は staff が打った入力の記録で、人の入力があったかどうかは示さない。`inputs` から人の入力は分からない。ただし、人の入力で止まった run は停止の値 `human_input` で記録されるので（`internal/chief/staff_workflow.go`）、上の表の `outcome`・`stop` から、結果を失った #1386 を除く run は人の入力で止まっていないと読める。OpenCode の pane は人の入力を確かめない（AC-16）。

**設計書 7.4 の項目ごとの結果。**

| 項目 | 結果 | 根拠 |
|---|---|---|
| staff の pane から起動する | 確認 | 4 つの run すべてで `staff-start` が通り、`staff-active.json` ができた |
| Claude Code のワーカーへ依頼を送る | 確認 | #1389 と #1373 の `fixpr`。`/clear`、`/model opus`、`/effort medium`、`/fixpr` の順で送られ、記録の `agent`・`model`・`effort`・`class` がワーカーの画面と一致した |
| OpenCode のワーカーへ依頼を送る | 確認 | 4 つの run すべての `runpr` |
| マージまで進める | 確認 | #1385 と #1389 は `staff-end` の `ended` と PR の `MERGED`。#1386 は PR の `MERGED` のみ（staff 側の結果は上の表のとおり失った） |
| ワーカーの pane から `chief staff-next` を呼ぶと拒まれる | 確認（人の報告） | #1386 と #1373。人が貼った応答は `outcome: refused`、`reason: not_staff_pane`、`detail: not_ancestor`。拒否はファイルに残らないので、応答は人の報告による。呼び出しの直後に、この記録を書いたセッションが、staff の記録のファイル（`staff-active.json`、`staff-pane.json`、依頼の記録）の中身と更新時刻が、その run の起動の時や送信の時のままであることを読み取りで確かめた。その時点の記録は後の run で上書きされ、解放で消えたので、今は再現できない。コードでは、`StaffNext` が `checkStaffNextCaller`（`internal/chief/staff.go:612`）を、ロックの取得（同 624 行）や書き込みより前に呼ぶ。ワーカーの種類（Claude Code か OpenCode か）は記録していない |
| `/effort` の記録 | 確認 | #1389 の transcript の `/effort medium` と、その応答 `Set effort level to medium (saved as your default for new sessions)`。`internal/chief/testdata/transcript/claude-effort-switch.jsonl` と同じ文言である。Claude Code のバージョンは `2.1.340`（標本は `2.1.337`） |
| 状態行の effort の標本 | 一部確認（OpenCode、今回の確かめでは標本を採っていない） | 人が画面から読んだ値は `Build · DeepSeek V4.1 Flash 1017 OpenCode Go · high` で、依頼の記録の `effort: high` と一致する。マウスでコピーしたときに空白が落ちたので、この値は貼り付けた文字列ではなく、すでにリポジトリにある標本と照らした。標本はタスク 0088（#870、2026-11-13）で採ったもので、今回の確かめより約 1 か月前の OpenCode の画面である。今回の確かめで画面から標本は採っていない。`internal/chief/testdata/screens/` の `opencode-done.ansi`・`opencode-after-new.ansi`・`opencode-input-left.ansi` が、その行をそのまま持つ。設計書の H-14 は、Claude Code を `/effort` の記録と、OpenCode だけを状態行と照合するので、Claude Code の画面は使わない |

7.4 の外で、staff の pane から二重に `chief staff-next` を呼ぶと、祖先の照合を通ったうえで `reason: staff_next_running` で拒まれることも確かめた（#1373、人の報告）。

**`fixpr` の送り先についての断り。** ステップ 8-1 は、「`runpr` の手順の Claude Code の pane に加えて、OpenCode の pane へも依頼が送られる区分」にするよう求めた。送り先の表（`_context.md`、「Command routing」）では、`runpr` はいつも OpenCode へ送られ、OpenCode へ送られる `fixpr` は区分 `low` だけである。そのため、ステップの文言は表と合わない。今回の `fixpr` はどれも Claude Code へ送られる区分（`documents`、`high`）で、`low` は走らせていない。OpenCode と Claude Code の両方への依頼は、`runpr`（OpenCode）と `fixpr`（Claude Code）で確かめた。`decide fixpr-route` による前もっての確かめを行った記録はない。

**観察したこと。** 次の 5 点は、道具の不具合と判断していない。直す対象かは、人が決める。

1.  **staff が送る `/model` と `/effort` は、利用者の既定を書き換える。** 応答がどちらも `saved as your default for new sessions` だった。`chief_guide.md` 3.5 の注意書きのとおりである。
2.  **staff のセッションを `/clear` すると、`staff-next` の結果を失い、記録が残る。** #1386 で、人が誤って `/clear` した。`staff-active.json` が残り、`staff-end` と依頼の終わりの記録がなく、`staff-next` のプロセスもなかった。`chief staff-release` で `released: true` になり、記録は消えた。結果は `ended` ではなく `released` で終わった。`chief_guide.md` の解く操作で復旧できた。staff 稼働中の記録が残っている間、chief はその workspace へ送らない設計で、#1386 の記録は解放（12-09 23:26）まで残った。`chief_guide.md` 3.5 の注意書きは、staff の pane を閉じないことだけを求め、`/clear` には触れていない。issue は起票していない。
3.  **`model_or_effort` で止まった run がある。** #1373 の直前の run（`5cf0bf1a…`、12-10 06:51）が `stop: model_or_effort` で止まった。直後に、人が OpenCode の pane を直したと見られ、次の run では `high` が送られた。モデルか effort のどちらがずれていたかを含め、止まった原因は記録から分からない。issue は起票していない。
4.  **OpenCode が `runpr` を走らせると、マージ前のクロスチェックは実行されない。** #1373 の報告に「未実施・呼べない」とある。`chief_guide.md` の 8 章（既知の制限）の記述どおりである。
5.  **マウスの範囲選択でコピーすると、空白が落ちる。** 標本を採るときは、画面をそのまま保存する。

**未確認。**

-   Linux での祖先の照合（5 章のリスクの表のとおり、この確かめの対象外である）。
-   `fixpr` を OpenCode へ送る区分（`low`）。
-   OpenCode の状態行の標本を、今回の確かめで画面そのままの形で採ること（既存の標本は 2026-11-13 のものである）。
-   ワーカーの種類ごとの、`chief staff-next` の拒否（ワーカーの種類を記録していない）。

## 8. 成功基準 (Success Criteria)

-   **機能:** 要件書の AC-01〜AC-41 が 7 章の確かめで通る。
-   **品質:** 各 PR で `make test`・`make lint`・`make deadcode` が通る。chief の今のテストは期待する値を変えずに通る。
-   **セキュリティ:** 設計書 5.2 の T1・T2 と読めない記録の T4 がテストで止まる。道具の出力と記録にワーカーの文や PR の本文が入らない。
-   **文書:** `chief_architecture.md`・`chief_guide.md`・`CLAUDE.md`・`_context.md`・`runpr.md`・`staff.md` が、それぞれの PR で道具の振る舞いと合う。

## 9. 次の手順 (Next Steps)

-   PR-1 から順に `/runplan 0149` で実装する。PR-2 と PR-6 のマージの後は、人が新しい chief を `main` から入れ直す（`make install-chief`）。
-   PR-7 のマージの後、人が実際のタスクの PR で実地の確かめを行い、その結果を渡して PR-8 の `/runplan 0149` を始める。
-   すべての PR のマージの後、タスクを通して進めるワークフロー（#1306）と chief への報告（#930）の作業に進む。

## 変更履歴

- 2026-12-04 承認（isseis、#1332）
- 2026-12-08 セッション中の再承認：依頼の終わりの判定に、バックグラウンドの実行が残っていないことと、送り先のセッションが替わっていないことを加え、ステップ 6-4 を足した（isseis、#1365）
- 2026-12-08 セッション中の再承認：送る前の確かめにバックグラウンドの実行の残りを加え、ステップ 6-4 に 2 項目を足した（isseis、#1365）
