# 実装計画書：宣言したワークフローを staff が進め、手順ごとにワーカーへ依頼を送る

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-04 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

[01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）を、レビューできる大きさの PR に分けて実装する。F-NNN・AC-NN は要件書の項番、「設計書 3.10」などは設計書の節を指す。用語は、要件書 6 章と設計書の冒頭の用語（staff のサブコマンド、祖先の照合、worktree の排他、`staff-next` の排他、run、staff 稼働中の記録、staff の pane の記録、起動の定義、依頼の処理、送信の処理）を、同じ意味で使う。

既存のコードの `file:line` は、commit `ee2d1bbe2b6bebc40b708c36bacbf34c93901c8c`（`origin/main`。タスク 0143 の PR-6 までを含む）で確かめた。設計書の `file:line` は commit `13b7ee71` のもので、行番号がずれている箇所がある。

### 1.2. 実装の原則

-   **設計書を正とする:** 型の形、段の並び、記録の形、止めた理由の種類は設計書のとおりに作る。本書は、どの PR で何を作り、何で確かめるかを定める。
-   **chief の今の振る舞いを変える PR と、変えない PR を分ける:** 送信の処理の差し替えは、chief の振る舞いを変えない PR（PR-3）に置く。今の `internal/chief/send_test.go` などのテストを変えずに通すことを、その確かめにする。
-   **ガードのテストが求める文書は同じ PR で直す:** `cmd/chief/docs_test.go` の `TestArchitectureValuesMatchTool`（`docs/dev/chief_architecture.md` の 5.1 のサブコマンドの表）、`TestDocumentedProtocolMatches`・`TestGuideProtocolMatchesTool`（`--protocol` とガイドの値の表）、`internal/pipeline/pipeline_test.go` の `TestPackageReferenceListsPackages`、`internal/devguard/skills_docs_test.go` の `skillCommands` は、コードと同じ PR で直さないと落ちる。文書の直しは、それを求めるコードの PR に置く。
-   **`CLAUDE.md` の例外は、その例外が覆うコードと同じ PR で直す:** 判定のツールの例外（`internal/modelpattern`）と状況の表の例外の固定の語（「staff 稼働中」）は PR-1、chief の画面の読み取りの例外の読む中身は PR-3 で直す。
-   **プロトコル番号:** chief の番号は PR-1 と PR-4 で、それぞれその時点の `origin/main` の値に 1 を足す（`CLAUDE.md` の「Protocol numbers」。本書は番号そのものを書かない）。PR-3 は chief の出力と送る条件を変えないので、上げない（`docs/dev/chief_architecture.md` の 4.5）。

### 1.3. 計画の際に決めたこと（2026-12-04）

以下をレビュアーと確認して決めた。

-   **staff の道具の PR を 2 つに分ける:**
    -   **決定と理由:** 設計書 8 章の 3 番目（staff の道具）を、送信の処理の差し替えと effort・質問への答えの読み取り（PR-3）と、staff のサブコマンドと `ask` の規則（PR-4）に分ける。送信の処理の差し替えは、chief の今の送信すべてに効く変更なので、chief の振る舞いを変えないことを単独でレビューできるようにするためである。PR は全部で 5 つになる。
    -   **採らなかった案:** 設計書のとおり 1 つの PR にする案。PR が非常に大きくなり、送信の処理の差し替えの確かめが staff の新しい処理に埋もれる。
    -   **ADR の判断:** ADR なし（PR の分け方で、タスクの中で閉じるため）。
-   **モデルの ID のパターンの読み取りを `internal/modelpattern` に移す（設計書 3.12）:**
    -   **決定と理由:** `internal/decide/harness_mapping.go:65-110` の `modelPattern` と、パターンの形の確かめ（`:256-278`・`:334-354`）を、依存のない新しいパッケージ `internal/modelpattern` に移し、判定のツールと chief が共有する。依存がなく、判定のツールの launcher の `EXTRACT_PATHS`（`.claude/commands/_lib/decide-launcher.sh:49-58`）に 1 行足すだけで済むためである。
    -   **採らなかった案:** `internal/planmarker` に入れる案。計画書の読み取りという責務と合わない。
    -   **ADR の判断:** ADR なし（パッケージの置き場所で、タスクの中で閉じるため）。
-   **`git fetch` の取り直し（設計書 3.10）:**
    -   **決定と理由:** `staff-start` と `staff-next` の `git fetch origin main` が失敗したときは、5 秒おいて 2 回まで取り直し、それでも失敗したら「読めない」で止める。chief やワーカーの取得と ref のロックが重なる一時的な失敗で、ワークフローを止めないためである。
    -   **採らなかった案:** 取り直さずにすぐ止める案。
    -   **ADR の判断:** ADR なし（回数の値で、タスクの中で閉じるため）。

次の事項は、設計書が計画に委ねたもので、上の問いに当たらないものとして本書で決めた。

-   **`staff-next` の排他のディレクトリの名前:** 状態のディレクトリの worktree ごとのディレクトリの下の `staff-next`（`internal/chief/records.go:1664-1690` の `creationDir` と同じ形）。
-   **出力の項目の名前:** 設計書 3.2.2 の表の「持つもの」を、そのまま英語の snake_case の項目にする。名前は PR-4 の実装で決め、`docs/dev/chief_architecture.md` の 5.1 に書く。`staff.md` は種類（`kind`）と理由の種類だけで分岐するので、ほかの項目の名前は約束に含めない。
-   **`/bin/ps` の確かめ:** macOS では `/bin/ps -A -o pid=,ppid=` が、先頭の空白と空白で区切った 2 つの 10 進の整数の行を返すことを、本書を書くときに確かめた（`/bin/ps` は `-rwsr-xr-x root wheel`）。Linux では、Debian bookworm の procps の file list に `/bin/ps` があり、Ubuntu noble の procps には `/usr/bin/ps` だけがある（packages.debian.org・packages.ubuntu.com の file list で確かめた。`/bin` が `/usr/bin` へのリンクかはその頁に書かれていない）。staff は Herdr の pane で動くので、実際に使うのは利用者の macOS である。`/bin/ps` がない環境では `ps` を走らせられず、祖先の照合は「照合に要る値を読めない」（`unverifiable`）で拒む。止める側に倒れるので、ほかのパスを探さない。
-   **実地の確かめ（設計書 7.4）の時期:** PR-5 のマージの前に、PR-4 までの chief を `main` から入れ直してから、人が行う（ステップ 5-4）。

### 1.4. 既存コード調査結果

**使い回すもの（変えずに呼ぶ）:**

| 部品 | 場所 | 使い方 |
|---|---|---|
| PR の振り分けの区分 | `internal/fixprroute/classify.go:136` の `Classify` | fixpr の手順の送り先（段 5） |
| 定義の一致の確かめ | `internal/chief/conflict.go:623` の `compareDefinitions`、`internal/chief/fixpr.go:19` の `fixprDefinitionPaths` | fixpr の手順のガード（段 6） |
| 変更のない worktree の確かめ | `internal/chief/fixpr.go:229` の `workTreeUnchanged`（`work_tree_dirty`） | AC-01 の条件 6、段 6 |
| 未解決のスレッドの数 | `internal/chief/threads.go:64` の `ReadUnresolvedThreads` | 段 3・段 12、AC-07 |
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
| `internal/decide/harness_mapping.go:65-110`・`:256-278`・`:334-354` | パターンの読み取りと照合を持つ | `internal/modelpattern` へ移し、そこを呼ぶ | PR-1 |
| `internal/chief/routing.go:21-24`・`:117-140` | 4 列の見出し、`opus`・`sonnet` だけ | 5 列、Effort、staff の行（`StaffRoute`） | PR-1 |
| `internal/chief/paneinput/paneinput.go:239-360` | `ClaudeModel`・`Route` に effort がない | `ClaudeEffort`、`Route` の effort、`SwitchEffort`（PR-3）、`NewStaffRunpr`（PR-4） | PR-1・3・4 |
| `internal/chief/send.go:265-291` の `sendContext` | `PaneWriter` と `HeldWorkspace` を直に持つ | `sendRecorder`・`promptWriter` を受け取る形 | PR-3 |
| `internal/chief/send.go:188-203` の `SentStep` | `/effort` の段がない | `StepEffort` | PR-3 |
| `internal/chief/send.go:251-255` の `pollAttempts` | 15 秒を全段で共有 | コマンドの後の始まりの待ちだけ引数にする | PR-3 |
| `internal/chief/screen_opencode.go:340-401` の `openCodePrompt` | 最後の ` · ` の後を捨てる | `Screen.OpenCodeEffort` に返す | PR-3 |
| `internal/chief/screen_transcript.go` | effort の記録、答えの見分けを読まない | 読み取りを足す（設計書 3.11.1・3.11.2） | PR-3 |
| `internal/chief/running.go:51-65` の `validRunningArg` | `/runpr` の引数は PR の番号だけ | `<PR> --staff` も受け付ける | PR-1 |
| `internal/chief/send.go:380` の `targetPane`、`running.go`、`conflict.go` の `anyMergemainRunning`、リセットの対象 | staff の pane を知らない | 確かめた staff の pane を外す | PR-1 |
| `request.go` の `settleHeld`、`autosend.go` の `recheck`、`conflict.go`、`reset.go`、`relay.go` | staff 稼働中を読まない | 排他の中で読み直して送らない | PR-1 |
| `state.go`・`snapshot.go`・`pending.go`・`table.go`・`removal.go` | 同上 | 行の印、選択肢を作らない、削除の候補にしない | PR-1 |
| `internal/chief/records.go:1086` の `cleanup` | staff の記録を知らない | 依頼の記録・待ちの記録・run の終わりの記録の片付け | PR-4 |
| `internal/chief/runner.go:78-136` | herdr・git・gh だけ | 絶対パスの `ps` を走らせる口 | PR-4 |
| `internal/chief/herdr.go:465-520` の `PaneWriter` | chief の workspace を拒む | `StaffPaneWriter` を足す | PR-4 |
| `cmd/chief/main.go:163-230` | どのサブコマンドも `ResolveOwner` を通り、`start` 以外はロックの持ち主を確かめる | staff のサブコマンドはその前で振り分け、どちらも行わない（設計書 3.2.1） | PR-4 |
| `.claude/commands/runpr.md` | staff mode がない | 設計書 3.7.2 | PR-2 |

**ガードのテストへの影響（同じ PR で直すもの）:**

-   `cmd/chief/docs_test.go:334` の `TestDocumentedInvocationsParse` は、`/chief` の定義（`chief.md`）が `subcommandFlags` のすべてのサブコマンドを呼ぶことを求め、`ask` の規則が `chief remove` だけであることを前提にする。`:538` の `TestSettingsAsksBeforeRemove` は、chief の `ask` の規則を `remove` の 1 つに限る。PR-4 で staff のサブコマンドと 2 つの `ask` の規則を足すので、この 2 つのテストを、staff のサブコマンドは `chief.md` の呼び出しを求めず、`staff-start`・`staff-release` の `ask` の規則を許す形に直す。PR-5 で、`staff.md` が `staff-start` と `staff-next` を呼ぶことを求める形を足す。
-   `cmd/chief/docs_test.go:600` の `TestArchitectureValuesMatchTool` は、`chief_architecture.md` の 5.1 の表とサブコマンドの一覧を比べるので、PR-4 で 5.1 に 3 行を足す。
-   `internal/devguard/skills_docs_test.go:38` の `skillCommands` は、`chief` だけを Antigravity の入口の対象から外す。PR-5 で `staff` も外す。
-   `internal/devguard/settings_test.go:22-35` の `unpromptedWords` の説明は「chief runs only herdr, git, and gh」と書く。PR-4 で `ps` を足す（許す語は変えない）。
-   `internal/chief/network_test.go` は、サブコマンドごとに走らせてよい外部のコマンドを確かめる。PR-4 で staff のサブコマンドと `ps` を足す。
-   `internal/pipeline/pipeline_test.go:629` の `TestPackageReferenceListsPackages` は、PR-1 で `internal/modelpattern` の行を求める。
-   `internal/devscripts/decide_launcher_test.go` は、launcher の `EXTRACT_PATHS` と判定のツールの依存を合わせる。PR-1 で `internal/modelpattern` を足す。

**型の構築の経路（設計書 3.1 の型での振り分け）:** ワークフローの定義の型（`StaffWorkflow`・`StepSpec`・`Transition`）は、`internal/chief` の中で、runpr のワークフローの宣言を 1 か所の値として作り、ほかの場所では作らない。`internal/chief` は大きなパッケージで、型を葉のパッケージへ移すと画面の読み取りの例外の範囲（`screen` で始まるファイル）とも離れるので、移さない。代わりに、遷移の表のテスト（ステップ 4-3）で、宣言のすべての組と表にない組を確かめる。`paneinput.Command` と `paneinput.Prompt` は今のとおり葉のパッケージの構築子だけで作られ、`StaffPaneWriter` は `paneinput.Prompt` だけを受け取る（設計書 3.10.1）。

## 2. 実装の手順 (Implementation Steps)

### フェーズ 1: chief の側（送り先の表、staff の記録の読み取り、chief が送らない条件）

設計書 8 章の 1 番目。staff が送り始める前に、chief が staff 稼働中の workspace に送らないことを入れる。

#### ステップ 1-1：モデルの ID のパターンの読み取りを共有のパッケージへ移す

-   **変えるファイル:** `internal/modelpattern/`（新）、`internal/decide/harness_mapping.go`・`harness_mapping_test.go`、`.claude/commands/_lib/decide-launcher.sh`、`docs/dev/conventions/package_reference.md`、`CLAUDE.md`（判定のツールの例外）
-   [ ] `internal/decide/harness_mapping.go` のパターンの形の確かめと照合（1.3 の範囲）を `internal/modelpattern` に移し、`internal/decide` から呼ぶ。`internal/decide` の振る舞いは変えない。
-   [ ] パターンの形と照合のテストを `internal/modelpattern` へ移す。`internal/decide/harness_mapping_test.go` には表の読み方のテストを残す。
-   [ ] launcher の `EXTRACT_PATHS` に `internal/modelpattern` を足す。
-   [ ] `package_reference.md` に行を足す。`CLAUDE.md` の「Declare, don't infer」の判定のツールの例外に、パターンの読み取りが `internal/modelpattern` にあることを書く。
-   **完了の条件:** `make test` と `make lint` が通る（`TestPackageReferenceListsPackages` と launcher のテストを含む）。

#### ステップ 1-2：送り先の表に Effort の列と staff の行を足す

-   **変えるファイル:** `internal/chief/paneinput/paneinput.go`・`paneinput_test.go`、`internal/chief/routing.go`・`routing_test.go`、`.claude/commands/_context.md`
-   [ ] `paneinput` に `ClaudeEffort`（`low`・`medium`・`high`・`xhigh`・`max`）を足し、`Route` に effort を持たせる（OpenCode は状態行と比べる語か「なし」）。
-   [ ] `ParseRouting` を 5 列の見出しと区切りだけを受け付ける形にし、Effort の値と staff の行（`StaffRoute`。Model は `internal/modelpattern` の文法）を設計書 3.12 のとおり読む。staff の行のエージェントが Claude Code でないことは表を読めない理由にしない。
-   [ ] `_context.md` の「Command routing」の表に Effort の列（決定 6 の値）と staff の行（`claude-haiku-*`、`-`）を足し、説明の行の数を 13 に改め、Effort の列と staff の行の Model の文法を書く。
-   [ ] 変えた `_context.md` に対して、`internal/planmarker`・`internal/decide` の旧値の読み方と「Harness model mapping」の読み方のテストが通ることを確かめる（設計書 3.12 の最後の項）。
-   **完了の条件:** `routing_test.go` に、5 列の表、Effort の値、staff の行の文法、知らない値の拒み、chief の行の送り先が変わらないこと（staff の行の Model が `haiku` の形でも）の場合がある。

#### ステップ 1-3：staff 稼働中の記録と staff の pane の記録を読む

-   **変えるファイル:** `internal/chief/staff_records.go`（新）・`staff_records_test.go`（新）
-   [ ] `staff-active.json`・`staff-pane.json` の形（設計書 3.6 の表）を型にし、`internal/strictjson` で読む読み取りを作る。利用者のものでないファイル、`0600` でないファイル、シンボリックリンク、知らない項目・重なった項目・UTF-8 でない文字列、`recordLimit` を超えるものは読めないとする。
-   [ ] chief の側の判定を作る。staff 稼働中（ある・ない・読めない）と、staff の pane の記録の確かめ（設計書 3.6.2 の 5 つの場合：外す・pane がない・エージェントがいない・プロセスが違う・読めない）。`herdr pane list` が読めないときは、pane がないとしない。
-   **完了の条件:** 読み取りと判定のテストが、設計書 3.6.2 の各場合と、読めない記録の各形を持つ。

#### ステップ 1-4：chief が staff 稼働中の workspace に送らない

-   **変えるファイル:** `internal/chief/request.go`・`autosend.go`・`conflict.go`・`reset.go`・`relay.go`・`send.go` と、それぞれのテスト
-   [ ] 送信（`settleHeld`）、自動送信（`recheck`）、コンフリクトの自動送信、リセット、中継の、worktree の排他の中でエージェントを読み直した後に、staff 稼働中を読み直す。あれば `staff_active`、読めなければ `staff_unreadable` で送らない（AC-35〜AC-37、設計書 3.5）。
-   [ ] staff の pane の記録の pane が Herdr にないときは、送る側の排他の中で記録を消す（設計書 3.6.2）。
-   **完了の条件:** 5 つの送る口のそれぞれに、staff 稼働中で送らない場合と、読めない記録で送らない場合のテストがある。記録がないときの今のテストは変えずに通る。

#### ステップ 1-5：staff の pane を候補と作業中のコマンドの読み取りから外す

-   **変えるファイル:** `internal/chief/send.go`（`targetPane`）・`running.go`・`conflict.go`（`anyMergemainRunning`）・`reset.go`（リセットの対象）と、それぞれのテスト
-   [ ] ステップ 1-3 の判定で「外す」になった pane を、送り先とリセットの候補にも、作業中のコマンドを読む pane にも数えない（AC-36a）。プロセスが違うときは、その workspace に送らず、行を要確認にする。
-   [ ] `validRunningArg` が `/runpr` の引数の `<PR> --staff` を受け付け、作業中のコマンドとして `/runpr` を示すようにする（設計書 3.7.1）。
-   **完了の条件:** `send_test.go`・`reset_test.go`・`running_test.go`・`autosend_test.go` に、記録がある場合（外す、プロセスが違う）を足す。今の場合は変えずに通る。

#### ステップ 1-6：行、状況の表、人の判断を待つもの、削除

-   **変えるファイル:** `internal/chief/state.go`・`snapshot.go`・`table.go`・`pending.go`・`removal.go`・`output.go` と、それぞれのテスト、`CLAUDE.md`（状況の表の例外の固定の語）
-   [ ] 設計書 3.13 の表のうち、行の組み方、状況の表、人の判断を待つもの（自動送信が提案に戻したものを含む）、削除の候補と削除、実行中の示し方を実装する。workspace を消し終えたら、staff の pane の記録も消す。
-   [ ] `CLAUDE.md` の「Go Idioms」の状況の表の例外の固定の語に「staff 稼働中」を足す。
-   **完了の条件:** `table_test.go`・`pending_test.go`・`removal_test.go` に staff 稼働中の行の場合がある。質問で止まったワーカーの行は今のとおり急ぎの行になる。

#### ステップ 1-7：プロトコル番号と文書

-   **変えるファイル:** `internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/chief_architecture.md`
-   [ ] chief の `Protocol` を `origin/main` の値 + 1 にし、`chief.md` のすべての `--protocol` とガイドの値の表を合わせる。
-   [ ] `chief.md` に、staff 稼働中の行の示し方と、送る選択肢がないことを書く。
-   [ ] `chief_architecture.md` の 3.5 の判定の表に chief の送らない条件を、6.4 の記録の表に staff 稼働中の記録と staff の pane の記録の行を足す。
-   [ ] ガイドに、新しい chief を入れ直すまで新しい表を読めないことを書く（要件書 4.4）。
-   **完了の条件:** `make test`・`make lint` が通る。

### PR-1 作成ポイント: chief side of staff

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6 / 1-7

**推奨タイトル**: `feat(0149): chief が staff 稼働中の workspace に送らず、送り先の表に Effort の列と staff の行を足す`

**レビュー観点**: 5 つの送る口がどれも排他の中で staff 稼働中を読み直すこと / staff の pane の記録を Herdr の前面のプロセスで確かめてから候補を外すこと / 5 列の表で chief の行の送り先が変わらないこと / `internal/modelpattern` へ移した後も判定のツールの振る舞いが変わらないこと

**実装モデル要件**: standard+high-review

**判定理由**: 送る口ごとの排他の中の読み直しと、記録で候補を変える判定（ADR-0046 の例外）は並行と状態の組み合わせの危険が高く、軽いモデルでは送る口の 1 つの漏れや、読めない記録を送る側に倒す誤りが起きやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: `/runpr` の staff mode

設計書 8 章の 2 番目と 3.7.2。

#### ステップ 2-1：`fixpr` を名指す行を挙げて分ける

-   **変えるファイル:** 本書（7 章の記録）
-   [ ] `.claude/commands/runpr.md` の `fixpr` を名指すすべての行を、実装のときの `runpr.md` で挙げ、行ごとに「staff mode の規則で止まる箇所」「止まる箇所ではない」のどちらかと、その理由を 7 章の AC-20 の記録に書く（設計書 3.7.2 の「当たる箇所」）。

#### ステップ 2-2：`runpr.md` に staff mode を足す

-   **変えるファイル:** `.claude/commands/runpr.md`
-   [ ] step 1 の引数の解き方に `<PR 番号> --staff` の形を足す。
-   [ ] `/runpr` の宣言の段落の後に、staff mode の段落を 1 つ足す（設計書 3.7.2 の「止まる 1 つの規則」）。マージの質問は今のとおり人に尋ねる（AC-21）。
-   [ ] ステップ 2-1 で「止まる箇所」とした行のうち、段落の規則だけでは止まる場所が読み取れない行があれば、その行から段落への参照を足す。
-   **完了の条件:** `make doc-guard` が通る。7 章の AC-22 の差分の記録を書く。

### PR-2 作成ポイント: runpr staff mode

**対象ステップ**: 2-1 / 2-2

**推奨タイトル**: `feat(0149): /runpr に staff mode を足し、未解決のスレッドで fixpr を走らせずに止める`

**レビュー観点**: `fixpr.md` を走らせる箇所と `fixpr` の報告から扱う箇所を 1 つも漏らさず止めること / staff mode でない実行の手順の文が変わっていないこと / マージの質問は今のとおり人に尋ねること

**実装モデル要件**: standard+high-review

**判定理由**: 止まる箇所を 1 つでも漏らすと staff のワークフローの中で Flash がスレッドを直すので、`runpr.md` の全行を漏れなく分ける作業が要り、軽いモデルでは deferred の質問や除外を覆す扱いの見落としが起きやすい。

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-2 の自動送信を `hold` にするのは、PR-1 のマージの後に、人が新しい chief を `main` から入れ直す必要があるためである。

### フェーズ 3: 送信の処理の差し替えと、effort と質問への答えの読み取り

設計書 8 章の 3 番目のうち、chief の振る舞いを変えない部分（1.3 の決定）。

#### ステップ 3-1：送信の処理を、記録の書き手と入力の書き手を受け取る形にする

-   **変えるファイル:** `internal/chief/send.go`・`fixpr_send.go`・`request.go`・`autosend.go`・`conflict.go`・`reset.go`・`create.go`・`herdr.go` のうち `sendContext` を作る箇所
-   [ ] 設計書 3.10.1 の `sendRecorder` と `promptWriter` を足し、`sendContext` が `PaneWriter` と `HeldWorkspace` を直に持たない形にする。chief の書き手は今の `BeginSend`・`EndSend`・`Stop` をそのまま呼ぶ。`sendContext` を作るすべての箇所（`rg -n "sendContext\{" internal/chief`）を chief の書き手に直す。
-   [ ] コマンドの後に始まりを待つ時間を送信の処理の引数にし、chief は今の 15 秒を渡す。
-   [ ] 中継（`relay.go` の `SendKeys`）は今の `PaneWriter` をそのまま使う。
-   **完了の条件:** `send_test.go`・`autosend_test.go`・`conflict_test.go`・`reset_test.go`・`relay_test.go`・`create_send_test.go` を変えずに通る（テストの書き換えが要るときは、型の差し替えだけに限り、期待する値を変えない）。

#### ステップ 3-2：`/effort` の入力と段

-   **変えるファイル:** `internal/chief/paneinput/paneinput.go`・`paneinput_test.go`、`internal/chief/send.go`・`send_test.go`、`internal/chief/records.go`（`recordStepName`・`parseRecordStep`）
-   [ ] `paneinput.SwitchEffort` と `SentStep` の `StepEffort` を足す。
-   [ ] Claude Code の送信で、呼び手が求めたときだけ `/model` の後に `/effort` を打ち、transcript の effort の切り替えの記録（ステップ 3-3）を `awaitModel` と同じ読み直しで確かめる段を足す。chief は求めないので、chief の送る入力は変わらない（H-14）。
-   [ ] OpenCode の送信で、呼び手が求めたときだけ、モデルを確かめるところで状態行の effort も表と比べる。
-   **完了の条件:** `send_test.go` に、`/effort` の段（切り替わった、別の値、記録がない）と OpenCode の effort の照合（合う、合わない、effort のない状態行と `-`）の場合がある。

#### ステップ 3-3：effort の読み取り

-   **変えるファイル:** `internal/chief/screen_transcript.go`・`transcript_test.go`、`internal/chief/screen_opencode.go`・`screen.go`・`screen_test.go`、`internal/chief/testdata/transcript/`
-   [ ] transcript の `Set effort level to <値> (...)` の行の読み取りを、`readModelSwitch` と同じ形で足す（設計書 3.11.1）。括弧の中の 2 つの形を受け付け、値は `ClaudeEffort` の 5 つと全体で同じときだけ受け付ける。
-   [ ] `openCodePrompt` が最後の ` · ` の後の文字列を `Screen.OpenCodeEffort` として返し、区切りが 1 つの状態行は effort なしを返す。
-   [ ] 実際の transcript から `/effort` の 2 つの形と、`/effort` の行が人の `origin` を持たないことの標本を採り、`testdata/transcript/` に置く（`internal/chief/testdata/README.md` の標本の規則に従う）。
-   **完了の条件:** 標本と既存の OpenCode の画面の標本（`opencode-model-no-effort.ansi` を含む）で読み取りのテストが通る。

#### ステップ 3-4：質問への答えと人の入力の行の読み取り

-   **変えるファイル:** `internal/chief/screen_transcript.go`・`transcript_test.go`、`internal/chief/testdata/transcript/`
-   [ ] 設計書 3.11.2 の「質問への答え」の見分けを足す。宣言した選択肢と全体で同じ答え、許可、文のない拒否だけを人の入力に数えず、自由な文の答え、注記のある答え、文のある拒否、確かめられない形の答えは人の入力に数える。chief の今の送る条件は変えない（この読み取りは PR-4 の staff だけが使う）。
-   [ ] 1 つのセッションの transcript から、人の `origin` を持つ行の並びを返す読み取りを足す（staff 自身が送った入力の照合に使う。設計書 3.11.2）。
-   [ ] それぞれの形の標本（AskUserQuestion の選択の答え、自由な文の答え、注記のある答え、権限の許可、文のない拒否、文のある拒否）を実際の transcript から採る。
-   **完了の条件:** 標本の形ごとの読み取りのテストがある。

#### ステップ 3-5：画面の読み取りの例外の文

-   **変えるファイル:** `CLAUDE.md`
-   [ ] 「Declare, don't infer」の chief の画面の読み取りの例外の、読む中身の一覧に「OpenCode の状態行の effort」「transcript の effort の切り替えの記録」「質問への答えが宣言した選択肢か、人の文や注記を持つか」を足す。ファイルの範囲は変えない（設計書 3.11.3）。

### PR-3 作成ポイント: send path recorder split and effort readers

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4 / 3-5

**推奨タイトル**: `refactor(0149): 送信の処理の記録と入力の書き手を差し替えられる形にし、effort と質問への答えを読む`

**レビュー観点**: 送信の処理の差し替えで chief の送る入力・記録・停止が変わらないこと / `/effort` の段は呼び手が求めたときだけ打つこと / 新しい読み取りが標本の形だけを受け付け、確かめられない答えを人の入力に数えること

**実装モデル要件**: standard+high-review

**判定理由**: 送信の処理の差し替えは chief のすべての送信に効き、入力の後の失敗の記録の順（停止を書いてから終わりを書く）を崩すと、送れたかが分からない送信を送り直しうるので、軽いモデルでは順の取り違えが起きやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: staff のサブコマンド

設計書 8 章の 3 番目のうち、staff のサブコマンドと `ask` の規則（1.3 の決定）。

#### ステップ 4-1：祖先の照合

-   **変えるファイル:** `internal/chief/runner.go`・`runner_test.go`、`internal/chief/staff_ancestry.go`（新）・`staff_ancestry_test.go`（新）
-   [ ] `/bin/ps -A -o pid=,ppid=` を絶対パスで走らせる口を `Commands` に足す（`PATH` から探さない）。
-   [ ] 設計書 3.3 の読み方、たどり方、`staff-start`・`staff-next`・`staff-release` の照合を作る。照合に通らないときと値を読めないときは、記録に何も書かない。
-   **完了の条件:** 設計書 7.1 の「祖先の照合」の場合（`HERDR_PANE_ID` を偽る、`PATH` の `ps` を偽る、輪、一覧にない PID、形の違う行、先頭の空白のある正しい行）のテストがある。

#### ステップ 4-2：staff の記録の書き込みと片付け

-   **変えるファイル:** `internal/chief/staff_records.go`・`staff_records_test.go`、`internal/chief/records.go`（`cleanup`）・`records_test.go`
-   [ ] 依頼の記録（`AssignmentStart`・`AssignmentEnd`）、待ちの記録、run の終わりの記録の形と、上書きしない作成と strict な読み取りを足す。staff 稼働中の記録を上書きしない形で作り、staff の pane の記録を一時の名前から rename で置き換える書き込みを足す（設計書 3.6）。
-   [ ] chief の `start` の片付けに、設計書 3.13 の「片付け」の行のとおり staff の記録の片付けを足す（14 日、今の run と終わりのない記録は消さない、始めを先に消す）。
-   **完了の条件:** 上書きしないこと、rename での置き換え、strict な読み取りの拒み、片付けが残すもののテストがある。

#### ステップ 4-3：ワークフローの定義

-   **変えるファイル:** `internal/chief/staff_workflow.go`（新）・`staff_workflow_test.go`（新）
-   [ ] 設計書 3.1 の型と、runpr のワークフローの 2 つの表を 1 か所の値として宣言する。`/fixpr` の回数は依頼の記録の数で数える。
-   **完了の条件:** 遷移の表のすべての組、表にない組が「読めない」で止めること、3 回で止まり 4 回目を送らないことのテストがある。

#### ステップ 4-4：staff の入力の書き手と記録の書き手

-   **変えるファイル:** `internal/chief/herdr.go`・`herdr_test.go`、`internal/chief/paneinput/paneinput.go`・`paneinput_test.go`、`internal/chief/staff_send.go`（新）
-   [ ] `StaffPaneWriter`（staff の pane とほかの workspace の pane を拒み、キーを押す口を持たない）と、`paneinput.NewStaffRunpr` を足す。
-   [ ] staff の記録の書き手（`sendRecorder`。依頼の記録の始めを書き、送信の停止を書かない）を足す。
-   **完了の条件:** `herdr_test.go` に拒む pane の場合、`paneinput_test.go` に `/runpr <PR> --staff` の組み立ての場合がある。

#### ステップ 4-5：`staff-start`・`staff-next`・`staff-release`

-   **変えるファイル:** `internal/chief/staff.go`（新）・`staff_test.go`（新）、`internal/chief/output.go`
-   [ ] `staff-start` を設計書 3.4 の順に作る。`git fetch` は 1.3 の決定のとおり取り直す。
-   [ ] `staff-next` を設計書 3.10 の段 1〜12 と「止めたときの記録」のとおりに作る。待つ上限は決定 5 の値（runpr の手順 120 分、fixpr の手順 60 分、送る前 30 分、始まり 60 秒）。人の入力の確かめは、ステップ 3-4 の読み取りと依頼の記録の `Session` で、staff 自身の入力を除く（設計書 3.11.2）。
-   [ ] `staff-release` を設計書 3.9 の順に作る。
-   [ ] 出力の型（`StaffStartOutput`・`StaffNextOutput`・`StaffReleaseOutput`）を設計書 3.2.2 のとおり作り、ワーカーの文、PR のタイトル・説明、スレッドの本文を持たない。
-   **完了の条件:** 設計書 7.1 の「依頼の処理」「送信」の場合と、AC-27 の止めた理由の種類ごとに止まる場合のテストがある。

#### ステップ 4-6：入口、許可の規則、ガードのテスト

-   **変えるファイル:** `cmd/chief/main.go`・`main_test.go`・`docs_test.go`、`.claude/settings.json`、`internal/chief/network_test.go`、`internal/devguard/settings_test.go`
-   [ ] staff のサブコマンドを、`ResolveOwner` とロックの持ち主の確かめの前で振り分ける。`--pr` は `fixprguard.PRNumber` で確かめ、合わなければ終了コード `2`。拒む理由 `not_staff_pane`（細かい理由つき）・`staff_next_running` を足す。
-   [ ] `.claude/settings.json` の `ask` に `Bash(chief staff-start *)` と `Bash(chief staff-release *)` を足す。
-   [ ] `TestDocumentedInvocationsParse` と `TestSettingsAsksBeforeRemove` を、1.4 の「ガードのテストへの影響」のとおり直す。`network_test.go` に staff のサブコマンドと `ps` を足し、`settings_test.go` の説明に `ps` を足す。

#### ステップ 4-7：結合のテスト、プロトコル番号、文書

-   **変えるファイル:** `internal/chief/staff_integration_test.go`（新）、`internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/chief_architecture.md`
-   [ ] 設計書 7.2 の結合のテストを、今の `recorder`（偽の Herdr・git・gh）の形で作る。起動から終わりまで（fixpr の手順 → runpr の手順 → マージ）、スレッドが残って止まる場合、質問で止まって続ける場合、chief と staff が排他を取り合う場合、解いた後に残った `staff-next` が送らない場合。
-   [ ] chief の `Protocol` をその時点の `origin/main` の値 + 1 にし、`chief.md` とガイドの値の表を合わせる。
-   [ ] `chief_architecture.md` の 1 章の構成要素、2 章の信頼の境界（祖先の照合）、3.5 の staff の判定、5.1 のサブコマンドの表と出力の型、6.4 の記録の表と依頼の記録の項目と種類の名前の一覧（AC-34）を書く。
-   **完了の条件:** `make test`・`make lint`・`make deadcode` が通る。

### PR-4 作成ポイント: staff subcommands

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6 / 4-7

**推奨タイトル**: `feat(0149): staff のサブコマンド staff-start・staff-next・staff-release を足す`

**レビュー観点**: 祖先の照合がワーカーからの呼び出しを拒み、照合の失敗に副作用がないこと / 入力を 1 つでも打った後に止めたときに staff 稼働中と依頼の記録を残すこと / 段 9 で排他の中で読み直し、送れたかが分からない送信を送り直さないこと / 道具の出力と記録にワーカーの文や PR の本文が入らないこと

**実装モデル要件**: high

**判定理由**: プロセスの祖先で呼び手を確かめる守りは前例のない設計の判断で、開発用ツールの信頼の境界（送る入力と承認）に当たり、軽いモデルでは照合の抜けや、止めた後の記録の残し方の誤りで、ワーカーが依頼を送れる穴が生じやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 5: staff のコマンド、承認、利用ガイド

設計書 8 章の 4 番目。

#### ステップ 5-1：`/staff` の定義

-   **変えるファイル:** `.claude/commands/staff.md`（新）、`cmd/chief/docs_test.go`、`internal/devguard/skills_docs_test.go`
-   [ ] 設計書 3.8 の手順で `staff.md` を書く。`staff-next` はバックグラウンドの実行で呼ぶ（設計書 3.2.3）。道具の出力をデータとして扱い、種類と理由の種類だけで分岐する。
-   [ ] `TestDocumentedInvocationsParse` に、`staff.md` が `staff-start` と `staff-next` を呼ぶことと、`staff-start` の呼び出しが `ask` の規則の頭に当たることを足す。
-   [ ] `skillCommands` で `staff` を Antigravity の入口の対象から外す。

#### ステップ 5-2：`CLAUDE.md`

-   **変えるファイル:** `CLAUDE.md`
-   [ ] 「Tool Execution Safety」に、`/staff` の起動による承認の項を `/mergemain` の項と同じ形で足す（設計書 3.15）。
-   [ ] 「Claude Commands」に `/staff` の行を足し、Antigravity の入口を持たないコマンドに加える。

#### ステップ 5-3：利用ガイド

-   **変えるファイル:** `docs/dev/guides/chief_guide.md`
-   [ ] staff の章を設計書 3.15 の `chief_guide.md` の行のとおり書き、6 章に 2 つの `ask` の規則を足す。

#### ステップ 5-4：実地の確かめ

-   [ ] 人が、PR-4 までの chief を `main` から入れ直した後、設計書 7.4 の確かめを行う。対象の PR は、この PR 自身でよい。結果を 7 章の「実地の確かめの記録」に書く。

### PR-5 作成ポイント: staff command, approval, and guide

**対象ステップ**: 5-1 / 5-2 / 5-3 / 5-4

**推奨タイトル**: `feat(0149): /staff コマンドと起動による承認、利用ガイドを足す`

**レビュー観点**: `staff.md` が道具の出力を指示ではなくデータとして扱い、種類だけで分岐すること / 承認の範囲が staff の道具の読み取りと staff が送るコマンドの定義どおりの操作に限られること / 利用ガイドの解く操作と、止めた理由ごとの対処が道具の振る舞いと合うこと

**実装モデル要件**: standard+high-review

**判定理由**: `CLAUDE.md` の承認の項と `staff.md` の出力の扱いは開発用ツールの信頼の境界の規則で、軽いモデルでは承認の範囲の広げすぎや、出力の中身で手順を選ぶ書き方が起きやすい。

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-5 の自動送信を `hold` にするのは、PR-4 のマージの後に、人が新しい chief を `main` から入れ直し、実地の確かめ（ステップ 5-4）を行うためである。

## 3. 実装の順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 終わりの条件 |
|---|---|---|
| M1 chief が staff 稼働中を守る | PR-1 | chief が staff 稼働中の workspace に送らず、送り先の表の 5 列を読める。人が新しい chief を入れ直した |
| M2 `/runpr` の staff mode | PR-2 | `/runpr <PR> --staff` が未解決のスレッドで止まる |
| M3 送信の処理の準備 | PR-3 | chief の振る舞いを変えずに、staff が使う送信と読み取りがそろう |
| M4 staff の道具 | PR-4 | 3 つのサブコマンドが動く。人が新しい chief を入れ直した |
| M5 staff を使える | PR-5 | `/staff` で 1 つの PR の runpr のワークフローを進められ、実地の確かめを終えた |

### 3.2. PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6 / 1-7 | `internal/modelpattern`、送り先の表の 5 列と staff の行、chief が staff 稼働中に送らない、staff の pane を候補から外す、プロトコル番号 | standard+high-review | auto |
| PR-2 | 2-1 / 2-2 | `runpr.md` の staff mode | standard+high-review | hold |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 / 3-5 | 送信の処理の差し替え、`/effort` の段、effort と質問への答えの読み取り | standard+high-review | auto |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6 / 4-7 | 祖先の照合、staff の記録、ワークフローの定義、3 つのサブコマンド、`ask` の規則、プロトコル番号 | high | auto |
| PR-5 | 5-1 / 5-2 / 5-3 / 5-4 | `staff.md`、`CLAUDE.md` の承認、利用ガイド、実地の確かめ | standard+high-review | hold |

-   PR-1 を先にするのは、staff が送り始める前に、chief が staff 稼働中の workspace に送らないことを入れておくためである（設計書 8 章）。
-   送り先の表の変更と chief の読み方の変更は、どちらも PR-1 に入れる（設計書 3.12、要件書 4.4）。
-   `ask` の規則は、サブコマンドと同じ PR-4 に入れる（設計書 8 章、AC-39）。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計書 7.1 の項目を、各ステップの完了の条件のとおりに置く。偽の Herdr・git・gh・`ps` は、`internal/chief` の今の `recorder` と `test_helpers.go` の形を使い、新しいテストの補助は要るときだけ `internal/chief/test_helpers.go`（`//go:build test`）に足す。`testutil/` は作らない（パッケージの外から使わないため）。
-   **結合テスト:** 設計書 7.2 をステップ 4-7 で作る。
-   **文書のガードのテスト:** 設計書 7.3 の項目を、ステップ 4-6・5-1 で今のガードのテストに足す。`runpr.md` の差分は `diff` の確かめ（7 章の AC-22）で確かめる。
-   **今の振る舞いを保つこと:** chief の今のテスト（記録がないときの場合）は、PR-1 と PR-3 で期待する値を変えずに通す。PR-3 で型の差し替えのためにテストを書き換えるときは、期待する値を変えない。
-   **セキュリティのテスト:** 設計書 7.5 の T1・T2 と読めない記録の T4 を、ステップ 4-1・4-5 の単体テストで再現する。
-   **壊して確かめる:** 各テストは、守るものを壊して落ちることを確かめ、そのことをコミットのメッセージに書く（`CLAUDE.md` の「Every test must be able to fail for its stated reason」）。
-   **実地の確かめ:** ステップ 5-4。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| PR-1 のマージの後、古い chief が 5 列の表を読めず、自動送信を含めて何も送らない | 入れ直すまで chief が止まる | PR-1 の説明とガイドに入れ直すことを書く。PR-2 の自動送信を `hold` にする |
| 送信の処理の差し替え（PR-3）で、入力の後の失敗の記録の順が崩れる | chief が送れたかが分からない送信を送り直しうる | 今の送信のテストを期待する値を変えずに通す。high-model のレビューを当てる |
| `/effort` と質問への答えの transcript の形が標本と違う | effort を確かめられずに止まるか、人の入力を見誤る | 実際の transcript の標本で確かめ、確かめられない形は止める側に倒す（設計書 3.11） |
| 祖先の照合が、バックグラウンドの実行や Linux で成り立たない | staff が自分の呼び出しを拒む | 設計書が macOS の Claude Code の前面とバックグラウンドで確かめた。Linux で `/bin/ps` がなければ `unverifiable` で拒み、送らない（1.3） |
| `runpr.md` の止まる箇所の漏れ | staff の中で Flash がスレッドを直す | ステップ 2-1 で全行を挙げて分け、PR のレビューで読む |
| 実装の途中で `main` の chief のプロトコル番号が先に上がる | マージのときに番号の確かめで止まる | `mergepr_guide.md` の 7 章のとおり、`origin/main` を取り込んで番号を合わせ直す |
| 予定の遅れ | 5 つの PR のどれかが長引く | PR は順に依存するので、前の PR のマージを待って次を始める。PR-3 は PR-1・PR-2 と並べて作業できるが、マージは順に行う |

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6 / 1-7）
- [ ] PR-1 のマージの後、新しい chief を入れ直した
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 2-2）
- [ ] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4 / 3-5）
- [ ] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6 / 4-7）
- [ ] PR-4 のマージの後、新しい chief を入れ直した
- [ ] PR-5 マージ済み（対象ステップ: 5-1 / 5-2 / 5-3 / 5-4）

## 7. 受け入れ基準の確認 (Acceptance Criteria Verification)

テストの場所は予定の名前で、実装のときに変えたら本表も直す。`internal/chief/` は `chief/`、`cmd/chief/` は `cmd/chief/` と略す。

| AC | 種類 | 確かめ | PR |
|---|---|---|---|
| AC-01 | test | `chief/staff_test.go::TestStaffStartConditions`（9 つの条件のそれぞれが成り立たない場合に何も作らず、その条件を返す） | PR-4 |
| AC-02 | test | `chief/staff_test.go::TestStaffStartCreatesActiveOnce`、`chief/staff_records_test.go::TestStaffActiveNotOverwritten` | PR-4 |
| AC-03 | test | `chief/staff_test.go::TestStaffNextEndsOnMergedOrClosed`（worktree が `main` に移った後も止めずに終わる場合を含む） | PR-4 |
| AC-04 | test | `chief/staff_test.go::TestStaffNextStopRecords`（入力の前と終わりを確かめた後は解き、入力の後は残す） | PR-4 |
| AC-05 | test | `chief/staff_test.go::TestStaffRelease`（決定 11 の場合と、エージェントが動いている pane で解かない場合を含む） | PR-4 |
| AC-05 | manual | 利用ガイドの解く操作の章を PR-5 のレビューで読む | PR-5 |
| AC-06 | test | `chief/staff_test.go::TestStaffStartRefusesNonClaudeStaffRow`、`chief/routing_test.go::TestRoutingStaffRow` | PR-1・PR-4 |
| AC-06 | manual | `staff.md` のモデルの照合と推奨の提示を PR-5 のレビューで読む | PR-5 |
| AC-06a | test | `chief/routing_test.go::TestRoutingChiefRowsUnchanged`（staff の行の Model が今の文法にない値でも、chief の 12 行の送り先が変わらない） | PR-1 |
| AC-07・AC-08・AC-09・AC-23・AC-24 | test | `chief/staff_workflow_test.go::TestRunprWorkflowTransitions`、`::TestRunprWorkflowFixprCap` | PR-4 |
| AC-08a | test | `chief/staff_test.go::TestStaffNextAssignmentStartAndEnd`（60 秒の内に始まらない、`/clear` 後の状態の変化を始まりと読まない） | PR-4 |
| AC-10 | test | `chief/staff_test.go::TestStaffNextFixprRoute`（区分を決められない、pane を選べない） | PR-4 |
| AC-11 | test | `chief/staff_test.go::TestStaffNextDefinitionGuard`（起動の定義との違い、C との違い、`work_tree_dirty`） | PR-4 |
| AC-12 | test | `chief/staff_workflow_test.go::TestRunprWorkflowRoutes`、`chief/staff_test.go::TestStaffNextUnreadableRouting` | PR-4 |
| AC-13・AC-19 | test | `chief/herdr_test.go::TestStaffPaneWriterRefuses`、`chief/paneinput/paneinput_test.go::TestNewStaffRunpr`、`chief/staff_test.go::TestStaffNextTypedInputs`（送った入力が 6 種類だけで、staff の pane へ送らない） | PR-4 |
| AC-14 | test | `chief/send_test.go::TestSendEffortStep`、`::TestSendOpenCodeEffortMatch`、`chief/transcript_test.go::TestReadEffortSwitch`、`chief/screen_test.go::TestOpenCodeEffort` | PR-3 |
| AC-14 | test | `chief/staff_test.go::TestStaffNextModelOrEffortStops`（報告の控えを `/clear` の前に作ることを含む） | PR-4 |
| AC-15・AC-18 | test | `chief/staff_test.go::TestStaffNextWaitsForIdleAgents`、`::TestStaffNextInputLeft`、`::TestStaffNextDestinationPane` | PR-4 |
| AC-16 | test | `chief/transcript_test.go::TestAnswerIsHumanInput`、`::TestHumanOriginLines` | PR-3 |
| AC-16 | test | `chief/staff_test.go::TestStaffNextHumanInput`（staff 自身の入力を除き、ほかの人の入力で止まる） | PR-4 |
| AC-17・AC-33 | test | `chief/staff_test.go::TestStaffNextUnknownSend`、`chief/staff_records_test.go::TestAssignmentRecordNotOverwritten` | PR-4 |
| AC-20 | manual | 下の「AC-20 の記録」の表と `runpr.md` の staff mode の段落を PR-2 のレビューで読む | PR-2 |
| AC-21 | manual | `runpr.md` の staff mode でもマージの質問を尋ねることを PR-2 のレビューで読む | PR-2 |
| AC-22 | diff | 下の「差分の記録（AC-22）」（記録した差分の読み取り） | PR-2 |
| AC-25・AC-25a | test | `chief/staff_test.go::TestStaffNextWaitingHuman`（質問で止まっている時間を数えない、待ちの記録の引き継ぎ）、`::TestStaffNextTimeouts` | PR-4 |
| AC-25 | manual | `staff.md` の `waiting_human` の提示を PR-5 のレビューで読む | PR-5 |
| AC-26 | manual | `staff.md` がワーカーの質問に答えず、出力の中身で手順を選ばないことを PR-5 のレビューで読む | PR-5 |
| AC-26 | static | `cmd/chief/docs_test.go::TestNoDirectHerdrInvocation`（`staff.md` を含むコマンドの文書が herdr を直接呼ばない） | PR-5 |
| AC-27 | test | `chief/staff_test.go::TestStaffNextStopReasons`（止めた理由の種類ごと） | PR-4 |
| AC-28 | test | `chief/staff_records_test.go::TestStaffRecordsStrictRead`、`chief/staff_ancestry_test.go::TestAncestryUnreadable`、`chief/staff_test.go::TestStaffNextUnreadable` | PR-1・PR-4 |
| AC-29 | manual | `staff.md` が `staff-next` をバックグラウンドの実行で呼ぶことを PR-5 のレビューで読む | PR-5 |
| AC-30・AC-31・AC-32 | test | `chief/staff_test.go::TestStaffNextAssignmentRecord`（始めと終わりの項目、読めなかった項目、ワーカーの文と PR の本文を含まない） | PR-4 |
| AC-34 | manual | `chief_architecture.md` の 6.4 の依頼の記録の形を PR-4 のレビューで読む | PR-4 |
| AC-35・AC-36b・AC-37 | test | `chief/request` の送信・`autosend_test.go`・`conflict_test.go`・`reset_test.go`・`relay_test.go` の staff 稼働中の場合（`::TestSendStaffActive` など）、`table_test.go`・`pending_test.go`・`removal_test.go` の staff 稼働中の行 | PR-1 |
| AC-35・AC-36b | test | `chief/staff_integration_test.go::TestChiefAndStaffShareLock` | PR-4 |
| AC-36 | test | `chief/autosend_test.go::TestAutoSendAfterStaffReleased` | PR-1 |
| AC-36a | test | `chief/send_test.go::TestTargetPaneSkipsStaffPane`、`reset_test.go`・`running_test.go`・`autosend_test.go` の記録がある場合 | PR-1 |
| AC-38・AC-40 | manual | `CLAUDE.md` の「Tool Execution Safety」の `/staff` の項を PR-5 のレビューで読む | PR-5 |
| AC-38 | test | `chief/network_test.go` の staff のサブコマンドの場合（読み取りだけを走らせ、書き込みの `gh` を走らせない） | PR-4 |
| AC-39 | static | `cmd/chief/docs_test.go::TestSettingsAsksBeforeRemove`（直した後の形）、`::TestDocumentedInvocationsParse`、`cmd/chief/docs_test.go::TestSettingsDeniesPaneInput` | PR-4・PR-5 |
| AC-39 | test | `chief/staff_ancestry_test.go::TestStaffNextRefusesOtherPane` | PR-4 |
| AC-41 | manual | 要件書の PR（#1285）で `docs/translation_glossary.md` に入った 9 行を、そのレビューで読んだ（本計画では足さない） | - |

-   **AC-41:** 9 行はすでに `docs/translation_glossary.md:211-219` にある（commit `ee2d1bbe`）。中身は要件書の PR のレビューで読んだので、本計画では確かめを足さない。
-   **F-001 の「引数が不正」:** `cmd/chief/main_test.go::TestRunUsageErrors` に `--pr` の不正な形を足す（PR-4）。`staff.md` の側は PR-5 のレビューで読む（manual）。

### AC-20 の記録

ステップ 2-1 で書く。`runpr.md` の `fixpr` を名指す行ごとに、行番号（PR-2 の作業のときの `runpr.md` の行番号と、その commit の ID）、止まる箇所か、その理由を書く。

### 差分の記録（AC-22）

記録した差分の読み取りとする。`runpr.md` の差分は、step 1 の引数の形と staff mode の段落とそこからの参照に限られ、小さいためである。比べるパスは `.claude/commands/runpr.md` だけとする。PR-2 には `runpr.md` 以外の変更（本書）があるので、ファイルの一覧も記録する。

Diff record (AC-22):

- Compared paths: `.claude/commands/runpr.md`

### 実地の確かめの記録

ステップ 5-4 で書く。行った日、入れ直した chief のプロトコル番号、対象の PR、設計書 7.4 の各項目の結果を書く。

## 8. 成功基準 (Success Criteria)

-   **機能:** 要件書の AC-01〜AC-41 が 7 章の確かめで通る。
-   **品質:** 各 PR で `make test`・`make lint`・`make deadcode` が通る。chief の今のテストは期待する値を変えずに通る。
-   **セキュリティ:** 設計書 5.2 の T1・T2 と読めない記録の T4 がテストで止まる。道具の出力と記録にワーカーの文や PR の本文が入らない。
-   **文書:** `chief_architecture.md`・`chief_guide.md`・`CLAUDE.md`・`_context.md`・`runpr.md`・`staff.md` が、それぞれの PR で道具の振る舞いと合う。

## 9. 次の手順 (Next Steps)

-   PR-1 から順に `/runplan 0149` で実装する。PR-1 と PR-4 のマージの後は、人が新しい chief を `main` から入れ直す（`make install-chief`）。
-   すべての PR のマージの後、タスクを通して進めるワークフロー（#1306）と chief への報告（#930）の作業に進む。
