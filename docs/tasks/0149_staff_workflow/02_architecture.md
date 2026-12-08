# アーキテクチャ設計書：宣言したワークフローを staff が進め、手順ごとにワーカーへ依頼を送る

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-04 |
| Review date | 2026-12-04 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `13b7ee71`（`origin/main`。タスク 0143 の PR-5 までを含み、PR-6 を含まない）で確かめた。`file:line` の行番号は、この commit での行番号である。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。

本書は、要件書 6 章の用語（staff、ワーカー、ワークフロー、ワークフローの手順、依頼、依頼の記録、runpr のワークフロー、staff の `/runpr`、staff 稼働中）を、要件書と同じ意味で使う。そのほかに、次の用語を使う。

-   **staff のサブコマンド:** `chief` の道具に足す 3 つのサブコマンド `staff-start`・`staff-next`・`staff-release`（3.2）。本書で「staff の道具」と書くときは、この 3 つを指す。
-   **依頼の処理と送信の処理:** 依頼の処理は `staff-next` が 1 つの依頼で行うフェーズの並び（3.10）、送信の処理は chief と staff が共有する、pane へ入力を打って確かめる部分（`internal/chief/send.go`）である。どちらも、ワークフローの手順（runpr の手順・fixpr の手順）とは別の語である。
-   **staff のコマンド:** 人が staff の pane で打つ `/staff <PR>`。定義は `.claude/commands/staff.md` に置く（3.8）。
-   **staff の pane のプロセス:** staff の pane の前面のプロセスグループの ID。Herdr の `herdr pane process-info` が `foreground_process_group_id` として返す値で、staff の pane で動く Claude Code のプロセスにあたる（3.3）。
-   **祖先の照合:** staff のサブコマンドが、自分を呼んだプロセスの親をたどり、その中に決まったプロセスがあることを確かめること（3.3）。
-   **worktree の排他:** chief が送る間に持つ、worktree ごとの排他（`.yt2column.lock` の `flock`。`internal/chief/records.go:664-673`）。本タスクでは、staff もこれを取る（3.5）。
-   **`staff-next` の排他:** `staff-next` が呼び出しの間持つ、worktree ごとの別の排他（3.2.1）。
-   **run:** 1 回の `staff-start` から staff 稼働中を解くまでの、1 回のワークフローの実行。`staff-start` が乱数の run の ID を作り、記録を結びつける（3.6）。
-   **staff 稼働中の記録:** staff 稼働中であることを示す、worktree ごとのディレクトリの記録（3.6）。
-   **staff の pane の記録:** どの pane が staff の pane かを示す、worktree ごとのディレクトリの記録。staff 稼働中を解いた後も残る（3.6）。
-   **起動の定義:** `staff-start` が確かめた PR の head のコミットの `.claude/commands/runpr.md`・`.claude/commands/fixpr.md`・`.claude/settings.json` の内容（git の blob の ID）。依頼を送る前の比べる相手である（AC-11、3.4）。
-   **C と H:** タスク 0143 の設計書（[0143 設計書](../0143_fixpr_routing/02_architecture.md)）と同じ意味である。C は判定の初めに解いた `origin/main` のコミット、H は判定の初めに解いた worktree の `HEAD` のコミットである。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **判定と送信と待つことは道具に置く:** 次の手順の決定、送る前の確かめ、送信、依頼の終わりの待ち受けは、すべて `chief` の道具の staff のサブコマンドが行う。staff のセッションは、サブコマンドを呼び、その出力を示すだけである（要件書 F-002、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。
-   **既存の部品を使い回す:** 送信の処理（pane の確かめ、`/clear`・`/model`・`/new`、入力の後の確かめ）、画面と transcript の読み取り、送り先の表の読み取り、PR の振り分けの区分（`internal/fixprroute`）、スレッドの状態の読み取り（`internal/chief/threads.go`）、定義の一致の確かめ（タスク 0143 の PR-6 で入る）は、`internal/chief` の今のものを呼ぶ。新しく作るのは、ワークフローの定義、staff の記録、祖先の照合、effort の切り替えと照合である。
-   **送る入力は型から組み立てる:** staff が送る入力は、`paneinput` の型（手順の種類、検証した PR の番号、送り先の表の effort）からだけ組み立てる。staff のセッションは送る文字列を道具に渡さない（AC-19）。
-   **ハーネスに依存しない守りにする:** 起動の後の呼び出しの守り（3.3）、chief との排他（3.5）、staff の pane の見分け方（3.6.2）は、Herdr と OS が宣言する値だけで行い、Claude Code の transcript には頼らない。後で staff をほかのハーネスで動かすときに、守りを作り直さずに済むようにするためである。Claude Code に頼るのは、要件書が決めた 2 つ（起動と解除の `ask` の規則、Claude Code のワーカーの transcript の読み取り）だけである。
-   **止める側に倒す:** 読めない値、確かめられない状態、送れたかが分からない送信では、送らずにワークフローを止める（AC-17・AC-28）。止めた後に送り続けることはない。
-   **chief の守りを弱めない:** chief が送る条件には、staff 稼働中を読む条件を足す（AC-35〜AC-37）。送り先の候補から staff の pane を外すことは、記録で候補を変える点で ADR-0046 の「記録」の例外になるので、記録を Herdr の値で確かめ直してから使う（3.6.2）。

### 1.2. 設計の際に決めたこと（2026-12-04）

以下をレビュアーと確認して決めた（決定 9〜11 は、設計のレビューの後にレビュアーに確かめた）。

-   **決定 1. staff の道具の置き場所（H-04・H-05）:**
    -   **決定と理由:** staff の道具は、`chief` の道具のサブコマンド（`staff-start`・`staff-next`・`staff-release`）として `internal/chief` に置く。画面と transcript の読み取り、送信の処理、送り先の表の読み取り、区分の判定の呼び出しを、そのまま使えるためである。新しい読み取り（effort の記録と状態行の effort）も `screen` で始まるファイルに置くので、`CLAUDE.md` の「Declare, don't infer」の chief の画面の読み取りの例外の範囲（ファイルの範囲）は変えずに済む（例外の文に読む中身を足すだけ。3.11）。プロトコル番号は chief と共有する。
    -   **採らなかった案:** 別の道具（`cmd/staff`）にする案。入れる手順、利用ガイド、プロトコル番号、許可の規則がすべて新しく必要になり、画面の読み取りの例外の範囲も別のパッケージへ広げることになる。
    -   **ADR の判断:** [ADR-0058](../../dev/adr/0058-staff-workflow.md) を更新する（決定 9）。
-   **決定 2. 起動の後の呼び出しの守り（H-05・AC-39）:**
    -   **決定と理由:** `staff-next` は、呼んだプロセスの祖先に、`staff-start` が staff 稼働中の記録に書いた staff の pane のプロセスがあり、その pane の今の前面のプロセスグループが同じプロセスであるときだけ通す（祖先の照合。3.3）。ワーカーは別の pane のプロセスの子孫なので、確認なしに `chief staff-next` を呼んでも依頼を送れない。ワーカーは自分のプロセスの親を変えられないので、環境変数（`HERDR_PANE_ID`）と違って偽れない。親の一覧は、macOS では `PATH` から探さない絶対パスの `ps` で、Linux では `/proc` で読む（3.3）。Herdr と OS の値だけを使うので、ハーネスに依存しない。この方法が成り立つことは、本書を書くときに、Claude Code の Bash から前面とバックグラウンドの実行で呼んだプロセスのどちらの祖先にも、その pane の前面のプロセスグループ（Claude Code のプロセス）とその pane のシェルが並ぶことで確かめた（`ps -o pid=,ppid=` でたどった親と `herdr pane process-info --pane <pane>` の出力と照合した）。
    -   **採らなかった案:** ワークフロー全体を起動の 1 回の長い呼び出しの中で進める案。人の答えを待っていることを staff の pane に示すには呼び出しを終える必要があり、続けるたびに `ask` の確認をもう一度通ることになる。また、起動のときに合言葉を発行して後の呼び出しに渡させる案。合言葉は状態のディレクトリや transcript から読まれうる。
    -   **ADR の判断:** ADR-0058 を更新する（決定 9）。
-   **決定 3. chief との競合（H-10）:**
    -   **決定と理由:** staff は、staff 稼働中の記録を作るときと消すときと、依頼の入力を送るたびに、chief と同じ worktree の排他を取る。chief は、送るたびに取る worktree の排他の中で staff 稼働中の記録を読み直す。2 つが同じ排他の下で読み書きするので、chief が「staff 稼働中でない」を読んでから送るまでの間に staff が稼働中になる隙は残らない（3.5）。
    -   **採らなかった案:** chief が送る直前に読み直すだけにし、残る隙を ADR-0058 に残る危険として書く案。
    -   **ADR の判断:** ADR-0058 を更新する（決定 9。「結果」の送信の競合の項を直す）。
-   **決定 4. chief が staff の pane を見分ける方法（H-12・AC-36a）:**
    -   **決定と理由:** `staff-start` が、祖先の照合で決めた staff の pane の ID と、その pane のプロセスを、staff の pane の記録に書く。この記録は staff 稼働中を解いた後も残す。chief は、記録の pane の今の前面のプロセスグループが記録のプロセスと同じときだけ、その pane を送り先とリセットの候補から外す。記録の pane がないか、その pane にエージェントがいないときは、記録を無視する。その pane に別のプロセスのエージェントがいるとき（staff の pane で Claude Code を起動し直したとき）は、その workspace には送らずに行を要確認にする（3.6.2）。Herdr と OS の値だけを使うので、ハーネスに依存しない。記録で送り先の候補を変えるので、ADR-0046 の「記録」の例外になる（3.6.2）。
    -   **残る危険:** 同じ利用者のプロセスが記録を偽って書くと、ワーカーの pane が候補から外され、chief が staff の pane へ送りうる。これは ADR-0058 がすでに受け入れている「記録は同じ利用者のプロセスが書ける」と同じ種類の危険であり、chief もこれを守らない（`docs/dev/guides/chief_guide.md` の 5.2）。
    -   **採らなかった案:** Claude Code の transcript で、人の入力の最後のコマンドが `/staff` である pane を staff の pane とする案。ワーカーは人の入力の行を作れないので偽りに強いが、Claude Code の transcript に依存し、staff をほかのハーネスに替えるときに作り直すことになる。chief のロックの持ち主（`lock.json`）と同じく、pane と Herdr のエージェントのセッションで示す案。祖先の照合にはプロセスが必要なので、2 つの照合で同じ値を使うほうが、記録と照合が食い違わない。申し送りの「記録の pane がワーカーの種類の pane なら送らない」案は 3.6.2 で扱う。
    -   **ADR の判断:** ADR-0058 を更新する（決定 9。「結果」の記録と残る危険の項を直す）。ADR-0046 の「記録」と決定 5 も更新する（例外の追加）。
-   **決定 5. 待ち受けの時間の上限（H-09・AC-08a・AC-25a）:**
    -   **決定と理由:** runpr の手順の依頼の終わりを待つ上限は 120 分、fixpr の手順の依頼の終わりを待つ上限は 60 分、送る前に staff 以外のエージェントが入力を待つ状態になるのを待つ上限は 30 分、依頼の始まり（送り先のエージェントが動いている状態）を見るまでの上限は 60 秒とする。どの上限も、workspace のエージェントが質問で止まっている時間を数えない。`/runpr` は CI を 60 分、CI のない間を 5 分、メンションの読み直しを 15 分まで待ち（`.claude/commands/runpr.md:712`・`:478`）、手動の PR レビューの依頼の間も待つので、runpr の手順の上限はこれらより長くする。fixpr の手順は CI を待たないので短くし、固まったワーカーで chief の送信が止まったままになる時間を短くする。
    -   **上限を超えるとき:** `/runpr` の待ちが重なる最悪の場合（CI の 60 分、`call-failed` の読み直しの 15 分、手動の PR レビューの待ち、head が変わった後の CI の待ち直し）は 120 分を超えうる。そのときは時間切れで止まり、staff 稼働中は残るので、人が `/runpr` の pane を見てから解く。止める側に倒れるので、よくある場合に合わせた値とする。待ちの時間は待ちの記録に残し、`waiting_human` の後も続けて数える（3.10）。
    -   **採らなかった案:** すべての上限を 120 分にする案。固まったワーカーに気づくのが遅れる。
    -   **ADR の判断:** ADR なし（値の選択で、タスクの中で閉じるため）。
-   **決定 6. 送り先の表の Effort の列の最初の値（H-14）:**
    -   **決定と理由:** Claude Code の行は `medium`、OpenCode の行は状態行が今示す `high`、staff の行は `-` とする。今の送り先の pane の状態に合わせ、Effort の列を足すことで送り先の振る舞いを変えないためである。Claude Code のワーカーは利用者の既定の effort で動く。本書を書くときに、利用者の `~/.claude/settings.json` の `effortLevel` と、モデルごとの `modelSettings` の Opus と Sonnet の `effortLevel` が `medium` であることを確かめた。OpenCode は `internal/chief/testdata/screens/` の状態行が `Build · DeepSeek V4.1 Flash 1017 OpenCode Go · high` である。
    -   **`/effort` の既定の書き換え:** `/effort` は、多くの場合に利用者の既定の effort を書き換える（3.11.1）。要件書の AC-13・AC-14 は `/effort` を送ることを求めるので、本タスクでは送り、`/model` と同じ既知の制限として利用ガイドに書く。Claude Code を `claude --model <model> --effort <effort>` で起動し直してそのセッションに限る案は、要件の変更（送る入力の種類と、シェルへの入力という新しい信頼の境界）になるので、別の issue で扱う（2026-12-04 にレビュアーに確かめた）。
    -   **採らなかった案:** `fixpr-*` の Claude Code の行だけ `xhigh` にする案。直しの質は上がりうるが、費用も上がり、本タスクの目的（区分に見合うモデルで直すこと）を超える。
    -   **ADR の判断:** ADR なし（表の値で、表の直しで変えられるため）。
-   **決定 7. staff の行の Model の列（H-08・H-11）:**
    -   **決定と理由:** staff の行の Model の列には、`_context.md` の「Harness model mapping」の照合パターンと同じ文法のモデルの ID のパターン（最初は `claude-haiku-*`）を書く。staff は人が起動し、`/model` で切り替えないので、表に必要なのは staff のセッションが自分のモデルの ID を照合する相手だけである。パターンの文法は Claude のモデルの名前に限らない。そのため、Claude Code の接続先を Anthropic 互換の API に替えてほかのサービスのモデルで動かすときも、表の直しだけで差し替えられる。たとえば DeepSeek は Anthropic 互換の API を `https://api.deepseek.com/anthropic` で案内しており、そのモデルの ID は `claude-` で始まらない（公開の文書で確かめただけで、実際には動かしていない）。V4.1 Flash がこの API で使えるかは確かめていない。
    -   **採らなかった案:** `/model` の引数（`haiku`）を書き、照合パターンは「Harness model mapping」に staff の役割の行を足して持つ案。値を 2 か所で直すことになる。
    -   **ADR の判断:** ADR なし（表の書き方で、タスクの中で閉じるため）。
-   **決定 8. 依頼の記録を残す期間（F-007・AC-34）:**
    -   **決定と理由:** chief の `start` が、終わりの記録があり 14 日より古い依頼の記録を消す。終わりの記録のない依頼の記録は消さない（AC-33）。PR の詳細の控えと報告の控えと同じ期間（`docs/dev/chief_architecture.md` の 6.5）で、#930 が近い過去の依頼を読むには足りる。
    -   **採らなかった案:** 消さない案。記録が増え続け、人が消すことになる。
    -   **ADR の判断:** ADR なし（期間の値で、タスクの中で閉じるため）。

-   **決定 9. staff の `/runpr` の形（H-03）:**
    -   **決定と理由:** staff の `/runpr` は `/runpr <PR> --staff` とし、`paneinput` の別の構築子で作る。`runpr.md` は、`--staff` の付いた実行を staff mode とする。staff mode の実行は、`fixpr.md` を走らせる箇所の直前で止まる（3.7）。chief の作業中のコマンドの読み取りは、この形も `/runpr` として読む。引数の形は、chief の道具・`runpr.md`・chief の読み取りの 3 つが合わせる約束である。
    -   **採らなかった案:** 環境変数や別のコマンド名（`/runpr-staff`）で区別する案。pane へ送る入力はコマンドの文字列だけで、環境変数は渡せない。別のコマンド名は、`runpr.md` の手順を 2 つの定義に分けることになる。
    -   **ADR の判断:** ADR-0058 の決定 6 を更新する（形を足す）。
-   **決定 10. 起動の定義に含めるファイル（要件書 4.2）:**
    -   **決定と理由:** 起動の定義に、`runpr.md` と `fixpr.md` に加えて `.claude/settings.json` を含め、依頼を送る前に比べる。staff のセッションはワーカーと同じ worktree の `settings.json` の許可の規則に従うので、ワーカーが依頼の作業中に書き換えて push すると、`ask` の規則が人の読んでいないものになりうるためである（3.4）。
    -   **採らなかった案:** `.claude/commands/staff.md` も含める案。staff のセッションは `/staff` を起動したときに定義を読み、ファイルを読み直さない。次の `/staff` は新しい起動の定義を作るので、比べても守りは増えない。`CLAUDE.md` と `_lib/*` も含める案。これらは 0143 のガードも比べず、staff の振る舞いを直接決めないので、ADR-0058 の「結果」の残る危険のとおりとする。
    -   **ADR の判断:** ADR-0058 の決定 6 を更新する。
-   **決定 11. staff の pane がなくなった後の解除（AC-05）:**
    -   **決定と理由:** 記録の staff の pane が Herdr にもうないときと、staff 稼働中の記録も staff の pane の記録もなく終わりのない依頼の記録だけが残っているときは、`staff-release` を、その workspace の、Herdr がエージェントを示さない pane（人がシェルで打つ pane）から呼んだときだけ通す。このときは、呼んだ pane を staff の pane として記録しない（3.3・3.9）。ワーカーの pane からの呼び出しは、規則の外の書き方で `ask` の確認が出なくても、エージェントのいる pane なので通らない。
    -   **採らなかった案:** その workspace のどの Claude Code の pane からも解ける案。レビューの文に誘われたワーカーが、規則の外の書き方で、動いている自分を除いて解き、自分の pane を staff の pane として記録しうる。
    -   **ADR の判断:** ADR-0058 の決定 9 を更新する。

### 1.3. なぜ今の仕組みでは足りないか

-   **chief の道具のロック:** `chief` の道具は、`start` 以外のサブコマンドで、呼び出し元が chief のロック（`lock.json`）の持ち主であることを確かめる（`cmd/chief/main.go:215`、`internal/chief/records.go:380`）。staff は chief のセッションではないので、staff のサブコマンドにはこの確かめを当てられず、別の守り（祖先の照合）が必要である。
-   **入力を書く口:** `PaneWriter`（`internal/chief/herdr.go:465-520`）は、chief 自身の workspace の pane へ書くことを拒み、ほかの workspace の pane へ書く。staff は自分の workspace の、staff の pane でない pane へ書くので、拒む pane の決め方が違う。
-   **送信の記録と停止:** 今の送信の処理（`internal/chief/send.go:409-444` の `sendCommand`）は、送信の記録（`send-<ID>-start.json`・`-end.json`）を書き、入力の後に失敗すると workspace の送信の停止（`stop.json`）を書く（`internal/chief/send.go:579-591`）。staff の失敗は、送信の停止ではなく、staff 稼働中と終わりのない依頼の記録として残す（AC-04・AC-05）ので、記録の書き手を差し替えられる形が必要である。
-   **effort:** 送り先の表に Effort の列がなく（`internal/chief/routing.go:21-23`）、chief は `/effort` を送らず、Claude Code の transcript の effort の切り替えの記録も、OpenCode の状態行の effort も返さない（`internal/chief/screen_opencode.go:380-394` は最後の ` · ` の後を捨てる）。
-   **送り先の表の行:** chief は、Claude Code の行のモデルを `opus` か `sonnet` に限り（`internal/chief/paneinput/paneinput.go:250-259`）、知らない行の名前のある表を拒む（`internal/chief/routing.go:89` から呼ぶ `parseRoutingRow`、行の重なりと欠けは `:94-103`）。staff の行を足すには読み方を変える必要がある。
-   **`/runpr` の中の `/fixpr`:** `runpr.md` は、未解決のスレッドがある間、自分のセッションで `fixpr.md` を走らせる（`.claude/commands/runpr.md:564-575`）。staff の `/runpr` では止まる振る舞いが必要である。
-   **chief が staff 稼働中を知る口:** chief の行の組み方（`internal/chief/state.go:517-590`）、送信（`internal/chief/request.go:410` の `holdWorkspace` の下）、自動送信（`internal/chief/autosend.go:710-774`）、リセット、削除の候補（`internal/chief/removal.go:225` の `checkRemoval`）のどれも、staff 稼働中を読まない。

### 1.4. 概念モデル

図 1-1 は、本設計の主な概念と、その間の関係を示す。矢印 A → B は「A が B を決めるか、A が B を書く」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    DEF["ワークフローの定義<br>(runpr のワークフロー)"]
    STATE[("git・GitHub・pane の状態")]
    TABLE[("送り先の表<br>(origin/main)")]
    STEP["次の手順"]
    ROUTE["送り先"]
    ASSIGN["依頼"]
    AREC[("依頼の記録")]
    ACTIVE[("staff 稼働中の記録")]
    SPANE[("staff の pane の記録")]
    CHIEF["chief の送信"]

    DEF --> STEP
    STATE --> STEP
    STEP --> ROUTE
    TABLE --> ROUTE
    ROUTE --> ASSIGN
    ASSIGN --> AREC
    ACTIVE --> CHIEF
    SPANE --> CHIEF

    class STATE,TABLE,AREC,ACTIVE,SPANE data
    class DEF,STEP,ASSIGN newpkg
    class ROUTE,CHIEF enhanced
```

**凡例（図 1-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("読み書きする値と記録")]
    L3["今の部品を広げるもの"]
    L4["新しく作る概念"]

    class L1 data
    class L3 enhanced
    class L4 newpkg
```

-   次の手順は、ワークフローの定義と、git・GitHub・pane の状態だけから決まる。staff のセッションの判断は入らない（F-002）。
-   送り先（エージェント・モデル・effort）は、手順の種類（runpr の手順なら表の `runpr` の行、fixpr の手順なら区分の行）と送り先の表から決まる（AC-10・AC-12）。
-   chief の送信は、staff 稼働中の記録と staff の pane の記録を読んで、送るかと、どの pane を候補にするかを決める（F-008）。

### 1.5. 実装の際に決めたこと（2026-12-08）

-   **依頼の終わりの判定（AC-08a、3.10 のフェーズ 11）:**
    -   **決定と理由:** 依頼が終わったとするのは、送り先のエージェントが入力を待つ状態に戻り、質問で止まっておらず、そのエージェントが始めたバックグラウンドの実行が 1 つも残っていないときとする。Claude Code の pane では、送ったセッションの transcript で、ハーネスが書くバックグラウンドの実行の始まりのすべてに、終わりの通知か止めた記録があることを確かめる。OpenCode の pane では、バックグラウンドの実行が残っていることを示す画面の表示を、PR-6 の実装の前に人が見本を採って確かめ、その表示で判定する。理由は、Claude Code も OpenCode も、長い実行（`fixprguard finish`、CI の待ち、ビルドの確かめ）をバックグラウンドで動かし、その間は応答を終えて入力を待つ状態に戻るためである（`.claude/commands/_lib/harness-claude.md` の 11、`.claude/commands/_lib/harness.md` の OpenCode の 11）。入力を待つ状態だけで判定すると、コマンドの途中を終わりと読み、`/fixpr` の途中で止めて staff 稼働中を解くか、まだ動いているセッションに次の依頼を打つ。transcript の記録はハーネスが書くもので、ワーカーの報告の文ではないので、結果の種類を報告の文で決めないこと（ADR-0058）と食い違わない。記録の形が読めないときは、終わったとしない（上限で時間切れとして止める。止める側）。
    -   **採らなかった案:** コマンドの最後の報告の形（`/runpr` の NEXT、`/fixpr` の Final report）で判定する案。ワーカーの報告の文で終わりを決めることになり、`fixpr.md` に決まった行を足す必要もある。先に Herdr の状態を観測してから方式を決める案。
    -   **ADR の判断:** [ADR-0058](../../dev/adr/0058-staff-workflow.md) を更新する（依頼の終わりの読み方は、staff の振る舞いと chief の読み取りの範囲を縛るため）。
-   **依頼の途中のセッションの交代（AC-08a、3.10 のフェーズ 11）:**
    -   **決定と理由:** 依頼の終わりを待つ間に、送り先の pane のセッションが送ったときのものから替わったとき（人の `/clear` など）は、終わりとせず「人の入力」を理由に止め、staff 稼働中と依頼の始めの記録を残す。送ったときのセッションが分かる送り先（Claude Code）で確かめる。理由は、新しいセッションの入力待ちを元の依頼の終わりと読むと、人が途中で取り消した依頼を終わったものとしてワークフローを進めるためである。
    -   **採らなかった案:** セッションが替わっても終わりと読み、PR の状態から次を決める案。
    -   **ADR の判断:** ADR-0058 を更新する（上と同じ決定の一部）。
-   **送る前のバックグラウンドの実行（AC-15、3.10 のフェーズ 7 と 9）:**
    -   **決定と理由:** フェーズ 7 の待ちとフェーズ 9 の送る直前の読み直しでも、staff の pane を除くエージェントのそれぞれで、そのエージェントが始めたバックグラウンドの実行が残っていないことを、フェーズ 11 と同じ読み方で確かめる。実行が残るか読めないエージェントがあれば送らずに待ち、送る前の待ち受けの上限（30 分）で時間切れとして止める。Claude Code ではセッションの transcript がまだないとき、OpenCode では新しいセッションの画面のときは、会話がまだないので残りなしとする。Claude Code と OpenCode 以外のエージェントは、実行を読めず staff も送らないので、今のとおり状態だけで数える。理由は、人が先に走らせたコマンド（`/runplan` など）の長い実行が残る間もエージェントは入力を待つ状態に戻るので、状態だけで送ると、まだ動いているセッションに `/clear` や `/new` と次の依頼を打つか、同じ worktree で別のエージェントの実行と並べて依頼を走らせるためである。`staff-release`（3.9）には課さない。人が pane を見て行う回復の操作で、transcript や画面を読めないときに解けなくなるのを避けるためである。
    -   **採らなかった案:** `staff-release` でも確かめる案。確かめずに、残る危険として 5.4 に書く案。
    -   **ADR の判断:** ADR-0058 を更新する（依頼の終わりの読み方を、送る前にも使うため）。
-   **終わりの通知の後のターン（AC-08a・AC-15、3.10 のフェーズ 7・9・11）:**
    -   **決定と理由:** Claude Code の transcript で、届けられた終わりの通知の後に、ターンの終わりの記録（`type` が `system` で `subtype` が `turn_duration` の行）がまだないときは、実行が残るものとして読む。理由は、通知を届けた行は、エージェントが通知を受けて動き出す前に transcript に書かれるので、Herdr の状態がまだ入力待ちのままの間に読むと、通知を受けたターンの始まりを終わりと読むためである。見本（`internal/chief/testdata/transcript/claude-recap-notification.jsonl`）では、通知の行の後にターンの行が続き、`turn_duration` の行で終わる。
    -   **採らなかった案:** フェーズ 11 の送り先の読み直し（同じセッション・同じ状態の番号）だけで閉じる案。Herdr の状態の更新が transcript の書き込みより遅れると閉じられない。
    -   **ADR の判断:** 更新しない（決定 4 の読み方の細部で、仕様は `docs/dev/chief_architecture.md` の 5.4.37 が持つ）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

図 2-1 は、staff の構成要素と、その間の呼び出しを示す。実線の矢印 A → B は、A が B を呼ぶか、B に書くか、B を読むことを表す。点線の矢印 A -.-> B は、A の信頼できない文字列が B に入ることを表す。緑の部品は本タスクで変えるか足すもの、紫の部品は新しく作るものである。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    HUMAN["人"]
    STAFFDEF[(".claude/commands/staff.md")]
    STAFFS["staff のセッション<br>(Claude Code)"]
    SETTINGS[(".claude/settings.json<br>(ask の規則)")]
    TOOL["chief の道具<br>(staff のサブコマンド)"]
    WF["ワークフローの定義<br>(internal/chief)"]
    SEND["送信の処理<br>(internal/chief/send.go)"]
    READ["画面と transcript の読み取り<br>(internal/chief/screen*.go)"]
    ROUTE["区分の判定<br>(internal/fixprroute)"]
    STATEDIR[("状態のディレクトリ<br>(staff の記録・依頼の記録)")]
    MAIN[("origin/main<br>(送り先の表・計画書)")]
    HERDR["Herdr"]
    GH["gh・git"]
    WORKER["ワーカーの pane<br>(Claude Code・OpenCode)"]
    CHIEFT["chief の道具<br>(chief のサブコマンド)"]

    HUMAN -->|"/staff PR"| STAFFS
    STAFFDEF --> STAFFS
    SETTINGS --> STAFFS
    STAFFS -->|"staff-start・staff-next・staff-release"| TOOL
    TOOL --> WF
    TOOL --> SEND
    TOOL --> READ
    TOOL --> ROUTE
    TOOL --> STATEDIR
    TOOL --> GH
    ROUTE --> MAIN
    TOOL --> MAIN
    SEND --> HERDR
    READ --> HERDR
    HERDR --> WORKER
    CHIEFT --> STATEDIR
    WORKER -.->|"画面・transcript"| READ

    class STAFFDEF,SETTINGS,STATEDIR,MAIN data
    class HERDR,GH,ROUTE process
    class STAFFS,WF newpkg
    class TOOL,SEND,READ,CHIEFT enhanced
    class WORKER process
```

**凡例（図 2-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("定義・設定・記録")]
    L2["今のまま使う部品と外の道具"]
    L3["本タスクで変えるか足す部品"]
    L4["新しく作る部品"]

    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

色のない「人」は、部品ではなく staff のコマンドを打つ利用者である。

### 2.2. コンポーネント配置

| 部品 | 置き場所 | 役割 |
|---|---|---|
| staff のコマンドの定義 | `.claude/commands/staff.md`（新） | 引数の形の確かめ、モデルの照合、サブコマンドの呼び出し、出力の提示 |
| staff のサブコマンドの入口 | `cmd/chief/main.go`（変更） | `staff-start`・`staff-next`・`staff-release` の引数の確かめと振り分け。chief のロックの持ち主の確かめを当てない |
| staff の本体 | `internal/chief` の `staff` で始まるファイル（新） | ワークフローの定義、次の手順の決定、送る前の確かめ、依頼、待ち受け、記録、祖先の照合、解除 |
| 送信の処理 | `internal/chief/send.go`（変更） | 記録の書き手と入力の書き手を受け取る形にし（3.10.1）、`/effort` の入力を足す |
| 入力を打つ口と Herdr の読み取り | `internal/chief/staff_send.go`（新）・`internal/chief/herdr.go`（変更） | `StaffPaneWriter`（`staff_send.go`）、`pane process-info` の読み取りの使い回し |
| 外部のコマンドの実行 | `internal/chief/runner.go`（変更） | 絶対パスの `ps` を走らせる口を足す（今は herdr・git・gh だけ）。macOS の親の一覧だけが使う |
| 出力の型 | `internal/chief/output.go`（変更） | `StaffStartOutput`・`StaffNextOutput`・`StaffReleaseOutput` |
| 画面と transcript の読み取り | `internal/chief/screen.go`・`screen_transcript.go`・`screen_opencode.go`（変更） | `Screen.OpenCodeEffort`、effort の切り替えの記録、状態行の effort、質問への答えの見分け |
| 作業中のコマンドの読み取り | `internal/chief/running.go`（変更） | `/runpr <PR> --staff` の形 |
| 送り先の表の読み取りと入力の型 | `internal/chief/routing.go`・`internal/chief/paneinput`（変更） | Effort の列と staff の行（`StaffRoute`）、`ClaudeEffort`・`SwitchEffort`・`NewStaffRunpr` |
| chief の送信と表 | `internal/chief` の `state.go`・`snapshot.go`・`request.go`・`relay.go`・`autosend.go`・`conflict.go`・`reset.go`・`removal.go`・`pending.go`・`table.go`・`send.go`（変更） | staff 稼働中の workspace に送らない、staff の pane を候補に数えない |
| 記録 | `internal/chief/records.go`（変更）と新しい `staff` の記録のファイル | 記録の作成、読み取り、片付け。`Protocol` |
| `/runpr` の定義 | `.claude/commands/runpr.md`（変更） | staff の `/runpr` で止まる振る舞い |

### 2.3. データの流れ

図 2-2 は、1 回の依頼で値がどこからどこへ流れるかを示す。矢印 A → B は、A の値が B に入ることを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    GHSTATE[("PR の状態・head・ベース<br>未解決のスレッドの数")]
    GITSTATE[("worktree のブランチ・HEAD<br>変更の有無")]
    PANESTATE[("エージェントの状態<br>画面・transcript")]
    TABLE[("送り先の表 (C)")]
    DECIDE["次の手順の決定"]
    BUILD["入力の組み立て<br>(paneinput)"]
    AREC[("依頼の記録")]
    OUT[("道具の出力<br>(宣言した種類・ID・数・時刻)")]

    GHSTATE --> DECIDE
    GITSTATE --> DECIDE
    PANESTATE --> DECIDE
    TABLE --> BUILD
    DECIDE --> BUILD
    DECIDE --> AREC
    DECIDE --> OUT

    class GHSTATE,GITSTATE,PANESTATE,TABLE,AREC,OUT data
    class DECIDE newpkg
    class BUILD enhanced
```

**凡例（図 2-2）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("読む値と書く記録")]
    L2["本タスクで変えるか足す部品"]
    L3["新しく作る部品"]

    class L1 data
    class L2 enhanced
    class L3 newpkg
```

-   画面と transcript からは、エージェントの状態、質問で止まっているか、人の入力、モデルと effort の切り替えの結果だけを取り出し、文字列は依頼の記録にも道具の出力にも入れない（AC-32、要件書 4.2）。
-   入力は手順の種類、PR の番号、送り先の表の値だけから組み立てる（AC-19）。

## 3. コンポーネント設計 (Component Design)

### 3.1. ワークフローの定義（F-002、AC-12）

ワークフローの定義は、`internal/chief` の 1 つのファイルに、型と値で宣言する。手順、手順ごとに送るコマンドと送り先の行の決め方、次の手順へ進む条件（`/fixpr` の回数の上限を含む）を、この 1 か所が持つ（AC-12）。chief にすでにある名前（送信の到達点を表す `SentStep` とその値 `StepUnknown`・`StepClear` など、送信の結果の `ActionOutcome`、GitHub Actions のワークフローを指す `Check.Workflow`）と取り違えないよう、型と値の名前には `Workflow`・`Assignment`・`Staff` を付ける。

```go
// WorkflowKind names a workflow. The zero value is no workflow.
type WorkflowKind int

const (
	WorkflowUnknown WorkflowKind = iota
	WorkflowRunpr                 // the runpr workflow
)

// WorkflowStep names a step of a workflow. The zero value is the point
// before the first step of a run, which the transition table also lists.
type WorkflowStep int

const (
	WorkflowStepNone  WorkflowStep = iota // before the first step
	WorkflowStepRunpr                     // sends the staff /runpr
	WorkflowStepFixpr                     // sends /fixpr
)

// AssignmentOutcome is what the tool read after an assignment ended, from
// git and GitHub only. The zero value is unreadable.
type AssignmentOutcome int

const (
	AssignmentOutcomeUnreadable AssignmentOutcome = iota
	AssignmentOutcomeMerged                       // the PR is merged
	AssignmentOutcomeClosed                       // the PR is closed without a merge
	AssignmentOutcomeThreads                      // open, one or more unresolved threads
	AssignmentOutcomeNoThreads                    // open, no unresolved thread
)

// RouteSource says how a step finds its routing table row. The zero value
// finds none.
type RouteSource int

const (
	RouteSourceUnknown RouteSource = iota
	RouteSourceRow                 // the fixed row of StepSpec.row
	RouteSourceClass               // the row of the PR's routing class (fixprroute)
)

// StepSpec declares what one step sends and where it sends it.
type StepSpec struct {
	command paneinput.CommandKind
	source  RouteSource
	row     paneinput.RouteKey // used only when source is RouteSourceRow
}

// TransitionKind is what a transition does. The zero value stops the
// workflow as unreadable.
type TransitionKind int

const (
	TransitionStop TransitionKind = iota
	TransitionNext
	TransitionEnd
)

// Transition is what the workflow does after a step ends with an outcome.
// next is read only for TransitionNext and stop only for TransitionStop. A
// cap turns a TransitionNext into a stop when the run already holds capLimit
// assignments of the next step.
type Transition struct {
	kind     TransitionKind
	next     WorkflowStep
	stop     StaffStopReason
	capLimit int // 0: no cap
	capStop  StaffStopReason
}

// stepOutcome is the key of the transition table: a step and the outcome
// it ended with.
type stepOutcome struct {
	step    WorkflowStep
	outcome AssignmentOutcome
}

// StaffWorkflow declares the steps of one workflow and the transition for
// each pair of a step and an outcome, the start included as WorkflowStepNone.
// A pair the declaration does not list stops the workflow as unreadable.
type StaffWorkflow struct {
	kind  WorkflowKind
	steps map[WorkflowStep]StepSpec
	table map[stepOutcome]Transition
}
```

runpr のワークフローの宣言は次の 2 つの表のとおりである。遷移の表にない組は「読めない」で止める。

| 手順 | 送るコマンド | 送り先の行 |
|---|---|---|
| runpr の手順 | staff の `/runpr`（3.7） | 送り先の表の `runpr` の行 |
| fixpr の手順 | `/fixpr <PR>` | PR の振り分けの区分の行（`fixprroute.Class.RoutingRow` が返す 0143 の 5 行のどれか） |

| 手順 | 結果 | 次 |
|---|---|---|
| 手順の前 | マージされた・閉じられた | 終わり（AC-03） |
| 手順の前 | 未解決のスレッドが 1 つ以上 | fixpr の手順（AC-07） |
| 手順の前 | 未解決のスレッドがない | runpr の手順（AC-07） |
| fixpr の手順 | マージされた・閉じられた | 終わり（AC-08・AC-03） |
| fixpr の手順 | 未解決のスレッドがある | 止める：人の判断が必要なスレッドが残る（AC-08・AC-23） |
| fixpr の手順 | 未解決のスレッドがない | runpr の手順（AC-08） |
| runpr の手順 | マージされた・閉じられた | 終わり（AC-09・AC-03） |
| runpr の手順 | 未解決のスレッドがある | fixpr の手順（AC-09）。ただし上限は 3 で、この run の fixpr の手順の依頼がすでに 3 つあれば、止める：`/fixpr` の上限（AC-24） |
| runpr の手順 | 未解決のスレッドがない | 止める：`/runpr` がマージせずに終わった（AC-09） |

-   **次の手順の決め方:** `staff-next` は、この run の最後の依頼の記録の手順（なければ手順の前）と、その呼び出しで読み直した PR の状態から決めた結果を、遷移の表に当てて次を決める（3.10 のフェーズ 4）。依頼の記録の終わりに書く次の手順（3.6.3 の `Next`）は、その時点の判定を残す監査のための値で、次の呼び出しは読まない。依頼が終わった後に PR の状態が変わったときは、読み直した状態が勝つ。
-   **回数の数え方（AC-24）:** その run の依頼の記録のうち、手順が fixpr の手順のものの数で数える。数を別の変わる値として持たない（3.6.3）。
-   **送り先（AC-12）:** 行のエージェントとモデルと effort は、その呼び出しの判定の初めに解いた C の送り先の表から読む。
-   **送るコマンド:** `paneinput` の型で組み立てる。runpr の手順は `paneinput.NewStaffRunpr`（3.7）、fixpr の手順は `paneinput.NewFixpr`（0143 の PR-6 で入る）である。

### 3.2. staff のサブコマンド（F-001、AC-38・AC-39、決定 1）

#### 3.2.1. サブコマンドと引数

| サブコマンド | 必須のフラグ | 何をするか | 許可の規則 |
|---|---|---|---|
| `staff-start` | `--protocol`、`--pr` | 起動の確かめ（3.4）をして、staff 稼働中の記録と staff の pane の記録を作る。依頼は送らない | `ask`（毎回確認） |
| `staff-next` | `--protocol` | 次の手順を決め、送り、依頼の終わりまで待ち、結果を返す。人の答えを待つ状態になったら、そのことを返す | `allow`（`Bash(chief *)`）。祖先の照合で守る |
| `staff-release` | `--protocol` | 解く操作（3.9）。staff 稼働中を解き、終わりの記録のない依頼の記録を「人が解いた」で閉じる | `ask`（毎回確認） |

-   **`--pr` の形（F-001）:** ASCII の 10 進の数字だけで、先頭が `0` でなく、9 桁以下のものだけを受け付ける。今の `--pr` の形の確かめ（`fixprguard.PRNumber`。`internal/fixprguard/types.go:27` の上限は 9 桁）を使い、合わなければ使い方の誤り（終了コード `2`）とする。staff のコマンドの定義も、道具を呼ぶ前に同じ形を確かめて「引数が不正」を示す。要件書の F-001 は 10 桁以下とするが、`paneinput` も同じ型で PR の番号を持ち、10 桁の番号の PR はないので、9 桁に揃える（要件書との違い）。
-   **`staff-next` は PR を引数に取らない:** PR は staff 稼働中の記録から読む。ワーカーの文に誘導されたセッションが別の PR を渡す余地をなくすためである。
-   **確かめの順:** `docs/dev/chief_architecture.md` の 5.3 の 1〜6 をそのまま行う。7（`HERDR_PANE_ID` の pane を呼んだ pane として Herdr から読む）と 8（chief のロックの持ち主の確かめ）は行わず、代わりに祖先の照合（3.3）を行う。4 の `HERDR_PANE_ID` は、Herdr の中にいることの確かめにだけ使い、呼んだ pane を決めることには使わない。chief のロックがあってもなくても動く（chief を動かしていない workspace でも staff を使えるようにするため）。worktree は、今のとおり作業ディレクトリの `CanonicalWorktree` で決める。3.3 はその worktree の pane だけを探し、祖先の照合で決めた pane が同じ worktree で動いていなければ拒む。
-   **`staff-next` の排他:** `staff-next` は、祖先の照合（3.3）に通った後、呼び出しの終わりまで、worktree ごとの、chief とは別の排他（worktree のディレクトリの下の専用のディレクトリに取る `cachelock` の排他。`internal/chief/records.go` の `creationDir` と同じ形で、worktree の排他と同じく待たずに失敗する。名前は計画で決める）を持つ。取れなければ、何も書かずに拒む（理由 `staff_next_running`、終了コード `3`）。2 つの `staff-next` が同時に送ることと、解いた後に残った `staff-next` が送ることを防ぐためである。照合の後に取るのは、ワーカーが `chief staff-next` を呼んで排他を握り、staff 自身の呼び出しを拒ませることを防ぐためである。`staff-release` も、この排他を取れなければ解かない（3.9）。`flock` なので、プロセスが終われば放される。
-   **終了コード:** 今の意味（`docs/dev/chief_architecture.md` の 5.2）に従う。ワークフローを止めたことは、送らなかった判断なので終了コード `0` で、出力が理由を持つ。祖先の照合に通らないときは、何もせずに拒む（終了コード `3`、理由 `not_staff_pane`）。

#### 3.2.2. 出力

出力は、ほかのサブコマンドと同じく標準出力の 1 つの JSON とする。項目の名前と型は計画で固める。持つものは次のとおりである。ワーカーの画面・質問・報告の文、PR のタイトルと説明、スレッドの本文は持たない（要件書 4.2 の道具の出力）。

| 型 | 持つもの | 定義の使い方 |
|---|---|---|
| `StaffStartOutput` | 起動できたか、起動できなかった条件（AC-01 の 1〜9 の番号と理由の種類）、PR の番号、staff の行のモデルのパターン（AC-06） | 起動できたかで分岐し、パターンでモデルを照合する |
| `StaffNextOutput` | 種類（`assigned`・`waiting_human`・`ended`・`stopped`）、手順、送り先の pane とエージェントとモデルと effort、依頼の記録の番号、結果の種類、PR の状態と head のコミットと未解決のスレッドの数、止めた理由の種類と細かい理由、人の答えを待つ pane の ID、staff 稼働中を解いたか | 種類で分岐し、ほかは示す |
| `StaffReleaseOutput` | 解いたか、解けなかった理由、動いているか質問で止まっているか読めない pane の ID | 示す |

-   **`not_staff_pane` の細かい理由:** 祖先にない（`not_ancestor`）、staff の pane のプロセスが記録と違う（`process_changed`）、照合に必要な値を読めない（`unverifiable`）を出力に添える。人が、ワーカーからの呼び出しか、staff のセッションの起動し直しかを見分けられるようにするためである。
-   **`assigned`:** 依頼が終わり、次の手順へ進む。セッションは示して、もう一度 `staff-next` を呼ぶ。
-   **`waiting_human`:** workspace のエージェントが質問で止まっている（AC-25）。セッションは、どの pane が人の答えを待っているかを示して、もう一度 `staff-next` を呼ぶ。次の `staff-next` は、質問が消えるまで上限なしに待ってから続ける。
-   **`ended`・`stopped`:** ワークフローが終わったか止まった。セッションは示して終わる。

#### 3.2.3. 呼び方と待ち方（AC-29）

-   `staff-start` と `staff-release` は前面で呼ぶ（読み取りと記録だけで、長く待たない）。
-   `staff-next` は、Claude Code の Bash のバックグラウンドの実行（`run_in_background`）で呼ぶ。待つ間、セッションはモデルを呼ばず、呼び出しが終わったときの通知で動き出す。前面の呼び出しの時間の上限（10 分）は、runpr の手順の待ち受けに足りないためである。chief の `wait` と同じ使い方である（`.claude/commands/chief.md:620`）。本書を書くときに、バックグラウンドの実行で走らせたプロセスの祖先にも、その pane の前面のプロセスグループ（Claude Code のプロセス）とその pane のシェルがあることを確かめた。
-   `staff-next` は、1 回の呼び出しで高々 1 つの依頼を送る。送ってから終わりまで待ち、結果を返す。

### 3.3. 祖先の照合（AC-39、決定 2、H-05・H-12）

```go
// staffProcess identifies the agent process of the staff pane: the pane and
// the foreground process group Herdr reported for it when the record was
// written.
type staffProcess struct {
	pane PaneID
	pgid int64
}
```

-   **読むもの:**
    -   道具の親のプロセスは `os.Getppid()` で取る。
    -   その先の親は、プロセスの ID から親のプロセスの ID への一覧を 1 回作って読む。一覧の作り方は OS ごとに分け、たどり方と照合は共有する。どちらも、呼んだ者が変えられる `PATH` や環境変数から読む場所を決めない。1 回の一覧から読むので、たどる途中でプロセスの ID が使い回される隙は、一覧を作る間に限られる。
    -   **macOS:** OS の決まった絶対パスの `ps`（`/bin/ps`）を 1 回呼び、`ps -A -o pid=,ppid=` の出力から一覧を作る。`PATH` から探さないのは、呼んだ者が `PATH` に偽の `ps` を置いても通らないようにするためである。各行は、`ps` が右に揃えるための先頭の空白と、空白で区切った 2 つの 10 進の整数だけを受け付ける。この空白は `ps` が宣言する列の形であって、直すものではない。ほかの形の行があれば読めないとする。
    -   **Linux:** 外部のコマンドを走らせず、Go の標準ライブラリで `/proc` を読む。`/proc` の 10 進の名前のディレクトリを 1 回なめ、それぞれの `/proc/<pid>/status` の `PPid:` の行から一覧を作る（Linux の `ps` も同じ読み方をする）。`ps` を使わないのは、procps が入っていない環境や `ps` が busybox の環境でも動かすためである。`PPid:` の行がちょうど 1 つで、値が 10 進の整数でなければ読めないとする。なめた後に終わったプロセス（`status` を開けない）は一覧に入れず、たどる途中でそのプロセスに当たれば、一覧にない PID として読めないとする。`hidepid` で他人のプロセスを隠す環境で祖先に他人のプロセスがあるときも、同じく読めないとする（止める側）。
    -   **ほかの OS:** 一覧を作れないので、照合に必要な値を読めない（`unverifiable`）で拒む。
    -   Herdr からは、`herdr pane process-info --pane <pane>` の `foreground_process_group_id` と `shell_pid` を、今の `parsePaneProcessInfo`（`internal/chief/herdr.go:749-801`）の形で読む。
-   **たどり方:** 親をたどって PID 1 か 0 に着くまで進む。一覧にない PID に当たるか、同じ PID に 2 度当たれば読めないとする。
-   **`staff-start` での決め方:** workspace の pane のうち、その pane の `shell_pid` か `foreground_process_group_id` が祖先にある pane を、呼んだ pane とする。ちょうど 1 つでなければ拒む。その pane のエージェントが Claude Code であることを Herdr のエージェントの種類で確かめ（AC-06）、前面のプロセスグループの ID を staff 稼働中の記録と staff の pane の記録に書く。
-   **`staff-next` での照合:** staff 稼働中の記録の pane の今の前面のプロセスグループが、記録のプロセスと同じで、そのプロセスが祖先にあるときだけ通す。どちらかが違えば、何もせずに拒む（`not_staff_pane`）。staff のセッションを起動し直した後（記録のプロセスがもういないとき）も拒むので、人は 3.9 の解く操作で解いてから起動し直す。
-   **`staff-release` での照合:** 記録の staff の pane（staff 稼働中の記録があればその pane、なければ staff の pane の記録の pane）の `shell_pid` か今の前面のプロセスグループが祖先にあるときだけ通す。落ちたセッションの代わりに同じ pane で始めたセッションから呼べるようにするため、記録のプロセスとの一致は求めない（AC-05）。次の 2 つのときは、その workspace の、Herdr がエージェントを示さない pane の `shell_pid` が祖先にあるときだけ通す（決定 11）。1 つは、記録の pane が Herdr にもうないとき（pane を閉じた、Herdr を起動し直した）である。もう 1 つは、staff 稼働中の記録も staff の pane の記録もなく、終わりのない依頼の記録だけが残っているときである。そうしないと誰も解けず、chief がその workspace に送れないままになるためである。人はシェルの pane で `chief staff-release` を打つ。ワーカーの pane はエージェントがいるので通らない。
-   **待つ間の照合:** `staff-next` は、3.10 のフェーズ 7 とフェーズ 11 の待ちの間、状態を読み直すたびに祖先の照合をやり直し、フェーズ 9 では排他の中で、送る直前にもう一度行う。フェーズ 10 の始まりの待ちでは送らないので、照合をやり直さない。staff のセッションが終わるか起動し直されると、バックグラウンドの実行で残った `staff-next` は、記録のプロセスがいなくなるか親が別のプロセスに付け替わるので照合に通らず、何も送らず何も書かずに終わる。これで、残った `staff-next` が人の答えの後に送ることを防ぎ、`staff-release` を拒む `staff-next` の排他も放される。
-   **照合の失敗に副作用はない:** 祖先の照合に通らないときも、照合に必要な値を読めないときも、記録に何も書かず、何も消さずに拒む（4.2）。
-   **守れないもの:**
    -   同じ pane の中のプロセス（staff のセッション自身が走らせるもの）は照合を通る。staff のセッションが道具の出力をデータとして扱うこと（3.8）と、送る入力が型で限られること（AC-13・AC-19）で守る。
    -   道具を通さずに staff の pane へ入力を打てる者（OpenCode のワーカー、規則の外の書き方の herdr の呼び出し）は、staff のセッションに `staff-next` や `staff-release` を呼ばせうる。これは [ADR-0058](../../dev/adr/0058-staff-workflow.md) の「結果」が受け入れている、staff の pane への直接の入力の危険と同じである。
    -   `PATH` の `herdr` を偽った呼び出しは守らない。偽の `herdr` は送ることもできないので、本物の `herdr` に中継する偽物を置いたときだけ成り立つ。chief の道具の今の前提（Herdr の出力を信じる）と同じく、残る危険とする（5.4）。

### 3.4. 起動の確かめ（AC-01・AC-02・AC-06）

`staff-start` は、次の順に確かめる。どれかに当たれば何も作らず、当たった条件を返す。

1.  呼んだ pane を祖先の照合で決め、エージェントが Claude Code であることを確かめる（AC-06。違えば起動の確かめの失敗）。
2.  `git fetch origin main` を行い、C を解き、C の送り先の表を読む。読めないか、staff の行のエージェントが Claude Code でなければ、起動の確かめの失敗とする（AC-06・AC-12）。
3.  `gh pr view <PR> --json state,baseRefName,headRefOid,headRefName,isCrossRepository,mergeable` を読み、条件 1〜3（開いている、ベースが `main`、head がこのリポジトリのブランチ）を確かめる。
4.  worktree のブランチと `HEAD` を読み、条件 4・5 を確かめる。
5.  条件 6（追跡していないファイルを含めて変更がなく、`skip-worktree`・`assume-unchanged` のフラグもない）を、0143 の PR-6 が足す `work_tree_dirty` の確かめで確かめる。
6.  worktree の排他を取る（取れなければ、chief が送っている途中なので条件 9 の失敗）。
7.  排他の中で、条件 7（staff 稼働中の記録がない）、条件 8（終わりの記録のない依頼の記録がない）、条件 9（送信の停止 `stop.json` がなく、終わりの記録のない送信の記録もない）を確かめる。
8.  排他の中で、起動の定義（H の `.claude/commands/runpr.md`・`.claude/commands/fixpr.md`・`.claude/settings.json` の blob の ID）を読み、乱数の run の ID を作り、staff 稼働中の記録を、同じ名前があれば作らない形で作る（AC-02）。続けて staff の pane の記録を置き換える（3.6.2）。
9.  排他を放す。

-   **起動の定義に `settings.json` を含める理由:** staff のセッションは、ワーカーと同じ worktree の `.claude/settings.json`（`ask` と herdr の拒否の規則）に従う。ワーカーが依頼の作業中にこれを書き換えて push しても、送る前の比較（3.10 のフェーズ 6）で止まるようにするためである。要件書の AC-11 が求めるのは `runpr.md` と `fixpr.md` だけで、これは本書が足す守りである。`staff.md` は含めない（決定 10）。
-   **モデル（AC-06）:** 道具は staff のセッションのモデルを知らないので、出力に staff の行のモデルのパターンを入れ、セッションが自分のモデルの ID をパターンと照合して、合わなければ推奨を示して続ける（3.8）。照合のしかたは `harness-claude.md` の「pinned-worker」と同じく正規表現にしない。

### 3.5. chief との排他（H-10、決定 3、AC-36b）

図 3-1 は、staff と chief が worktree の排他の下で何を読み書きするかを示す。矢印 A → B は、A が B を、排他の中で読むか書くことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    LOCK[("worktree の排他<br>(.yt2column.lock)")]
    ACTIVE[("staff 稼働中の記録")]
    SPANE[("staff の pane の記録")]
    SEND[("送信の記録・送信の停止")]
    STAFF["staff のサブコマンド"]
    CHIEF["chief の送信<br>(send・relay・reset・自動送信)"]

    STAFF -->|"取る"| LOCK
    CHIEF -->|"取る"| LOCK
    STAFF -->|"作る・消す"| ACTIVE
    STAFF -->|"置き換える"| SPANE
    STAFF -->|"読む"| SEND
    CHIEF -->|"読む"| ACTIVE
    CHIEF -->|"読む・消す"| SPANE
    CHIEF -->|"書く"| SEND

    class LOCK,ACTIVE,SPANE,SEND data
    class STAFF,CHIEF enhanced
```

**凡例（図 3-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    L1[("排他と記録")]
    L2["本タスクで変えるか足す部品"]

    class L1 data
    class L2 enhanced
```

-   **chief の側:** `holdWorkspace`（`internal/chief/request.go:410`）で排他を取った後、送るかを確かめる今の手順（`settleHeld`。`internal/chief/request.go:437-458`）の中で、エージェントを読み直した後に staff 稼働中の記録と staff の pane の記録を読む。staff 稼働中の記録があれば `staff_active`、読めなければ `staff_unreadable` で送らない（AC-35・AC-36b・AC-37）。staff の pane の記録の扱いは 3.6.2 による。自動送信の `recheck`（`internal/chief/autosend.go:781-826`）と、コンフリクトの解消の自動送信も、同じ確かめを通る。
-   **staff の側:** staff 稼働中の記録を作るとき（3.4 の 6〜9）、依頼の入力を送る間（3.10 のフェーズ 9）、staff 稼働中の記録を消すとき（3.10 の止めたときの記録、3.9）は、排他を持つ。依頼の終わりを待つ間は持たない（chief の `start` の片付けと状況の表の組み立てを止めないため）。排他は待たずに失敗する形（`internal/cachelock/cachelock.go:72-100`）なので、送る前に取れなければ、送る前の待ち受け（30 分の上限）の中で取り直す。
-   **残る隙がないこと:** chief が送るのは、排他の中で staff 稼働中の記録がないと読んだときだけで、staff が記録を作るのも排他の中なので、2 つは重ならない。staff の側は、フェーズ 9 で排他を取った後に、staff 稼働中の記録の run の ID が自分のものであることを読み直す。解いた後に残った `staff-next` が送ることは、`staff-next` の排他（3.2.1）と、この読み直しの 2 つで防ぐ。staff 稼働中が解かれた後に chief が送り始めることは、要件書が求める振る舞いである（AC-36）。

### 3.6. 記録（F-007、AC-02・AC-30〜AC-34、H-06・H-12・H-13、決定 4・決定 8）

記録はすべて、chief の状態のディレクトリの worktree ごとのディレクトリに置く（`docs/dev/chief_architecture.md` の 6.4）。作り方は今の記録と同じで、`0600` で作り、同じ名前があれば作らず上書きしない（`privatefile.Create`）。ただし staff の pane の記録だけは、一時の名前で作ってから rename で置き換える（3.6.2）。読むときは、利用者のものでないファイル・`0600` でないファイル・シンボリックリンクを読まない。

-   **JSON の読み方:** 今の記録の読み方（`internal/chief/records.go:161-175`）は、`encoding/json` の知らない項目の拒否と、後ろに続くデータの拒否だけを行い、重なった項目は後のものを採り、UTF-8 でない文字列は直して読む。要件書 4.2 は staff の記録にこれらの拒否を求めるので、staff の記録は `internal/strictjson` で読み、知らない項目・重なった項目・UTF-8 でない文字列のある記録を読めないものとする。chief の今の記録の読み方は変えない。
-   **大きさ:** 1 つの記録の大きさの上限は今の `recordLimit`（512 KiB）とする。

| 記録 | ファイル | 中身 | 書くとき | 消えるとき |
|---|---|---|---|---|
| staff 稼働中の記録 | `staff-active.json` | run の ID、ワークフローの種類、PR の番号、staff の pane とそのプロセス、起動の定義、起動した時刻 | `staff-start`（排他の中） | 3.6.1 |
| staff の pane の記録 | `staff-pane.json` | staff の pane の ID、そのプロセス、書いた時刻 | `staff-start` と `staff-release`（どちらも排他の中で置き換える） | 3.6.2 |
| 依頼の記録 | `assign-<run の ID>-<番号>-start.json`・`assign-<run の ID>-<番号>-end.json` | 3.6.3 | 始めは最初の入力の前、終わりは依頼の終わりか止めたとき | 終わりがあり 14 日より古く、run が今の staff 稼働中の記録の run でないものを chief の `start` が消す（決定 8）。終わりのないものは消さない |
| 待ちの記録 | `staff-wait-<run の ID>-<番号>.json` | 待っていたフェーズ（送る前・依頼の終わり）、作った時点のその run の依頼の記録の最大の番号（依頼の前は 0）、終わりを待っていた依頼の番号と、その依頼の `Session` と `Inputs`（3.6.3）、質問で止まっていた時間を除いて数えた待ちの時間、作った時刻 | `waiting_human` を返すとき | 作った時刻が 14 日より古く、今の staff 稼働中の記録の run のものでないものを、chief の `start` が消す |
| run の終わりの記録 | `staff-end-<run の ID>.json` | run の ID、PR の番号、終わったか止めたか解いたか、止めた理由の種類、時刻 | staff 稼働中の記録を消す直前（排他の中） | 14 日より古いものを chief の `start` が消す |

-   **run の ID:** `staff-start` が作る乱数の ID で、記録を結びつけるためだけに使う。順序も意味も持たず、読み手は中身を解かない。
-   **run の終わりの記録:** 依頼を 1 つも送らずに止めた run（フェーズ 3〜6 で止めたなど）にも、止めた理由を残すための記録である。
-   **待ちの記録の番号と使い方:** `<番号>` は run の中の通し番号で、待ちの記録を作るたびに 1 つ増やす。使う待ちの記録は、次の条件をすべて満たすものだけである。その run の最後の待ちの記録であること。その後に、どの依頼の記録の始めも作られていないこと（記録が持つ依頼の記録の最大の番号が、今もその run の最大であること）。依頼の終わりを待っていたものでは、その依頼の記録にまだ終わりがないこと。続けた呼び出しがもう一度 `waiting_human` を返すときは、次の番号の待ちの記録を作り、`Session`・`Inputs` と待ちの時間を引き継ぐ。終わりを待っていた依頼の記録の終わりを書くときは、待ちの記録の `Session` と `Inputs` を書き込む。`staff-next` が終わると、まだ終わりを書いていない依頼の `Session` と `Inputs` は待ちの記録にしか残らないためである。

#### 3.6.1. staff 稼働中の記録（AC-02・AC-05、H-06・H-13）

-   **結びつける単位（H-13）:** workspace（worktree）に結びつける。PR の番号は中身の 1 つで、ファイルの名前には入れない。後で 1 つのタスクを通して進めるワークフロー（#1306）を足すときに、マージをまたいで staff 稼働中を保てるようにするためである。
-   **chief の送信の停止と分ける（H-06）:** 送信の停止（`stop.json`）とは別の記録にする。停止は「送れたかが分からない chief の送信がある」、staff 稼働中は「staff がワークフローを進めている」で、解き方も解く者も違う。記録を作り、解くのは staff のサブコマンドだけである。chief の `release` は staff 稼働中の記録を解かない。
-   **解き方:** 排他の中で、記録の run の ID が自分の run のものであることを読み直してから消す。違えば消さない。消す前に、run の終わりの記録を作る。その run の終わりの記録がすでにあるとき（前の解き方が、終わりの記録を作った後で staff 稼働中の記録を消す前に失敗したとき）は、作り直さずに、そのまま消すところから続ける。
-   **workspace の削除:** staff 稼働中の workspace は削除の候補にしない（AC-35）。

#### 3.6.2. staff の pane の記録（AC-36a、H-01・H-12、決定 4）

-   **chief の読み方:** chief は、workspace の pane を読むたび（状況の表の組み立て、送信、リセット、自動送信）に、この記録を読む。送るときは、排他の中でエージェントを読み直した後に読む（3.5）。
    -   記録の pane が Herdr にあり、その pane にエージェントがいて、その pane の今の前面のプロセスグループが記録のプロセスと同じとき: その pane を、送り先とリセットの候補にも、作業中のコマンドを読む pane にも数えない（AC-36a）。
    -   記録の pane が Herdr にないとき（pane を閉じたなど）: 記録を無視し、今のとおり振る舞う。送るときは、排他の中で記録を消す。pane がないとするのは、`herdr pane list`（エージェントのいない pane も返す）の読み取りが成り立ち、その一覧に記録の pane がないときだけである。`herdr agent list` はエージェントのいない pane を返さないので、これでは決めない。一覧を読めないときは、その workspace に何も送らず、行を要確認にし、記録を消さない。
    -   記録の pane にエージェントがいないとき（staff のセッションを終えたなど）: 記録を無視し、今のとおり振る舞う。エージェントのいない pane は、もともと候補にならないためである。記録は消さない。後でその pane で Claude Code を起動し直したときに、下の「前面のプロセスグループが記録と違うとき」に当て、送らない側に倒すためである（申し送りの H-12 は、pane が閉じたことを確かめたときに消すとする）。
    -   記録の pane にエージェントがいて、前面のプロセスグループが記録と違うとき（staff の pane で Claude Code を起動し直したなど）: そのエージェントが staff か人の会話か分からないので、その workspace には何も送らず、行を要確認にする。人がすることとして、その pane を staff の pane として使い続けるなら、その pane で `staff-release` を呼ぶ（記録をその pane の今のプロセスに置き換える。3.9）よう示す。ワーカーの pane として使うなら、その pane を閉じて作り直すよう示す。
    -   記録を読めないとき: その workspace に何も送らず、行を要確認にする（AC-37 と同じ扱い）。
    -   AC-36a の読み方: AC-36a は、staff の pane が残る間、ほかの pane を staff の pane がないときと同じに選ぶことを求める。記録の pane に別のプロセスのエージェントがいるときは、その pane が staff の pane かどうか分からないので、止める側に倒して送らない。これは本書の AC-36a の読み方である。
-   **置き換え方:** `staff-start` と `staff-release` は、排他の中で、一時の名前の記録を作ってから rename で `staff-pane.json` を置き換える。消してから作ると、その間に落ちたときに staff の pane の記録がなくなり、chief が staff の pane を候補に数えうるためである。
-   **ADR-0046 の例外:** [ADR-0046](../../dev/adr/0046-chief-of-staff.md) の「記録」は、送ることに関して記録を使う場面を、送ることを止める条件と、確かめ直す候補を名指す条件に限っている。「pane の選び方とリセット」は、送り先の種類のエージェントの pane がちょうど 1 つのときだけ選ぶ。staff の pane の記録はその pane を候補から外すので、Claude Code の pane が staff の pane を含めて 2 つあるときに「pane を選べない」だった workspace が、残る 1 つへ送れるようになる。これは「記録」の決定の例外である。例外にする理由は、staff の pane は Claude Code の pane で、Herdr のエージェントの種類でも画面でもワーカーと見分けられず、記録で示すほかないためである。記録は Herdr の前面のプロセスで確かめ直してから使う。ADR-0046 は本 PR で更新する。今の振る舞いを確かめているテスト（`internal/chief/send_test.go` の `targetPane` の pane の選び方、`reset_test.go` のリセットの候補、`running_test.go` の作業中のコマンドの pane、`autosend_test.go` の自動送信の pane）は、記録がないときの場合として残り、記録があるときの場合を足す。
-   **申し送りの案を採らない理由（H-12）:** 申し送りは「記録の pane がワーカーの種類の pane なら送らない」を挙げた。staff の pane は Claude Code の pane で、ワーカーの種類と同じなので、この条件はいつも当たり、chief はどの staff の workspace にも送れなくなる。そのため採らない。
-   **記録のない staff の pane:** 人が staff の pane を作ってから一度も `staff-start` を通していない間は記録がないので、chief はその pane をほかの pane と同じに数える。ほかに Claude Code のワーカーの pane があれば、Claude Code の pane が 2 つになるので、chief は「pane を選べない」で送らない（`internal/chief/send.go:372-385` の `targetPane`）。ほかのワーカーが OpenCode だけのときは、Claude Code の pane が staff の pane の 1 つだけになるので、chief は送りうる。そのときは、chief の今の送る条件（人の入力の確かめ）に当たらなければ、`/clear` で staff の pane の会話を消しうる。利用ガイドには、staff の pane を作ったらすぐに `/staff` を打つことと、この場合を書く（H-12）。
-   **偽った記録:** 1.2 の決定 4 の残る危険のとおりである。
-   **workspace の削除:** chief が workspace を消し終えて worktree ごとの記録を消すとき（ADR-0046「記録」）、staff の pane の記録も消す。同じパスに作り直した workspace に古い記録が残らないようにするためである。

#### 3.6.3. 依頼の記録（AC-30〜AC-34、H-13）

```go
// AssignmentStart is written before the first input of an assignment. The
// string fields that name a kind hold one of the names chief_architecture.md
// chapter 6 lists for that kind.
type AssignmentStart struct {
	Version  int    // the record's form; a version the tool does not know is unreadable
	Run      string // the run ID of the staff-active record; opaque
	Seq      int    // 1, 2, ... within the run
	Workflow string // a WorkflowKind name: "runpr"
	Step     string // a WorkflowStep name: "runpr" or "fixpr"
	Branch   string // the worktree's branch
	PR       *int   // the PR number; nil for a step of a later workflow with no PR
	Command  string // a paneinput.CommandKind name (never text from a screen)
	Pane     string
	Agent    string // a paneinput.AgentKind name
	Model    string
	Effort   string
	Head     string  // the PR's head commit just before the send
	Threads  int     // unresolved threads just before the send
	Class    *string // the routing class; set for the fixpr step only
	SentAt   time.Time
}

// AssignmentEnd is written when the assignment ended or the workflow
// stopped with the assignment's inputs settled.
type AssignmentEnd struct {
	Version int
	Run     string
	Seq     int
	EndedAt time.Time
	Session *string  // the destination's agent session after /clear or /new was confirmed; nil when not reached
	Inputs  []string // the SentStep names of the inputs typed, in order
	State   *string  // the PR's state after the assignment; nil when unreadable
	Head    *string  // nil when unreadable
	Threads *int     // nil when unreadable
	Result  string   // "outcome", "stopped", or "released"
	Outcome *string  // an AssignmentOutcome name; set when Result is "outcome"
	Stop    *string  // a StaffStopReason name; set when Result is "stopped"
	Next    *string  // a WorkflowStep name, "end", or "stop": the decision then, for audit only
}
```

-   **2 つのファイルで 1 つの記録:** 同じ run の ID と番号を持つ始めと終わりの 2 つのファイルを、1 つの依頼の記録とする（chief の送信の記録と同じ形）。上書きしない作成で、要件書の「同じ依頼の記録に加える」を満たす。
-   **始めを書くとき:** 送り先の pane に最初の入力（`/clear`・`/new`）を打つ前に書く。始めを書けなければ、何も送らずに止める。
-   **終わりのない記録:** 送れたかが分からない送信として扱い、送り直さない（AC-17・AC-33）。`staff-start` で見つけたら、AC-01 の条件 8 の失敗とする。
-   **#1306 を妨げない形（H-13）:** `Workflow`・`Step`・`Branch` を必ず持ち、`PR` は値がないこともある形にする。申し送りは手順の種類ごとの欄を持つ形も挙げたが、今の手順はどれも PR を持つので、種類ごとの欄はまだ必要ない。PR のない手順（`/runplan` など）を足すときに、`Step` の値と、その手順に必要な欄を足す。
-   **含めないもの（AC-32）:** ワーカーの画面、transcript、報告の本文、PR の説明、スレッドの本文、PR のタイトル。`Command` はコマンドの種類の名前だけを持つ。
-   **形を書く場所（AC-34）:** `docs/dev/chief_architecture.md` の 6.4 の記録の表に staff の記録の行を足し、依頼の記録の項目と、種類の名前の一覧を 6 章に書く。記録の形は今の記録と同じく、`chief` の道具と定義の間の約束に含めない（同 4.1）。#930 は、この節を読む形を決める。

### 3.7. staff の `/runpr`（F-004、AC-20〜AC-22、H-03、決定 9）

#### 3.7.1. 区別して送る形

-   **形:** `/runpr <PR> --staff` とする。`paneinput` に、`CommandRunpr` の種類で引数に `--staff` を持つ `Command` を作る構築子（`NewStaffRunpr(pr)`）を足す。chief の `/runpr` は今の `NewRunpr` で作るので、型の構築子で 2 つが分かれる（H-03）。
-   **0143 の宣言と取り違えない:** 0143 の「`/runpr` の宣言」は、`runpr.md` が `fixpr.md` を走らせるときに、その実行に与える指示の文である（`.claude/commands/runpr.md:123-129`）。staff の `/runpr` は、`/runpr` の引数の決まった語である。`runpr.md` では「staff mode」と呼び、「`/runpr` declaration」とは別の段落に置く。
-   **chief の読み方:** chief の作業中のコマンドの読み取り（`validRunningArg`。`internal/chief/running.go:51-64`）は、`/runpr` の引数に `<PR> --staff` の形も受け付け、作業中のコマンドとして `/runpr` を示す。自動送信とリセットの条件の読み方は、コマンドの名前で読むので変えない。

#### 3.7.2. `runpr.md` の変え方

-   **引数:** step 1 の引数の解き方に、`<PR 番号> --staff` の形を足す。`--staff` の付いた実行を staff mode とする。`--staff` は PR の番号とだけ組み、ブランチやタスクとは組まない。ほかの形は今のとおり解く。
-   **止まる 1 つの規則（H-03）:** `runpr.md:123-129` の段落の後に、staff mode の段落を 1 つ足す。中身は、「staff mode では、下の `fixpr.md` を走らせるどの箇所にも、`fixpr` の報告のスレッドを人に尋ねるどの箇所にも入らず、その箇所の直前で止まる。止まるときは、未解決のスレッドがあるために止まったことを報告し、PR にもスレッドにも何も書き込まない」である。箇所を 1 つずつ書き換えず、1 つの段落の規則でまとめて扱う。
-   **当たる箇所:** 例として、step 3 の未解決のスレッドの直し（`:564-583`）、`fixpr` の報告のスレッドの扱い（`:665-684`）、想定外の著者のスレッドの扱い（`:685-703`）、step 4 の中で step 3 のスレッドの読み取りと `fixpr` に戻る箇所（`:784`）、deferred の質問とその選択肢（`:837-910`）、deferred のスレッドへの返信（`:942-948`）、除外を覆す扱い（`:1265-1275`）がある。計画で、`runpr.md` の `fixpr` を名指すすべての行を挙げ、規則に当たるかを 1 行ずつ `diff` の確かめで記録する。
-   **マージの質問（AC-21）:** staff mode でも、未解決のスレッドがないときのマージの質問は今のとおり人に尋ねる。人が PR レビューの依頼を選び、その後にスレッドが開けば、step 3 に戻ったところで規則のとおり止まる。
-   **差分の範囲（AC-22）:** `runpr.md` の差分は、step 1 の引数の形と、staff mode の段落と、そこからの参照に限る。staff mode でない実行の手順の文は変えない。計画で `diff` の確かめを行う。

### 3.8. staff のコマンドの定義（F-001・F-006、AC-06・AC-25・AC-26）

`.claude/commands/staff.md` は、`chief.md` と同じく Claude Code だけのコマンドとする（`.agents/skills/` の入口を作らない）。`CLAUDE.md` の「Claude Commands」の、Antigravity の入口を持たないコマンドに `/staff` を加える。手順は次のとおりである。

1.  引数が F-001 の形でなければ「引数が不正」を示して終わる。道具を呼ばない。
2.  `chief staff-start --protocol <N> --pr <PR>` を前面で呼ぶ。起動できなければ、成り立たなかった条件を示して終わる。
3.  自分のモデルの ID を、出力の staff の行のパターンと照合する。合わなければ推奨を示して続ける（AC-06）。
4.  `chief staff-next --protocol <N>` をバックグラウンドの実行で呼び、終わるのを待つ。
5.  出力の種類で分岐する。`assigned` と `waiting_human` は示して 4 へ戻る。`ended` と `stopped` は示して終わる。
6.  道具が拒んだ（終了コード `3`）か失敗した（終了コード `1`）ときは、示して終わる。送り直さない。

-   **データとして扱う（要件書 4.2）:** 定義は、道具の出力を示すだけのデータとし、その中身で手順を選ばない（種類で分岐するだけ）。ワーカーの pane を読まず、ワーカーの質問に答えず、質問の中身を道具にも別のワーカーにも渡さない（AC-26）。herdr を直接呼ばない（`.claude/settings.json` の拒否のまま。AC-39）。
-   **示すこと:** 止めた理由の種類ごとに、人がすることを示す（解く操作が必要なときは 3.9 の手順、OpenCode の pane のモデルか effort が表と合わないときはその pane で切り替えてから起動し直すこと（AC-14）、人の判断が必要なスレッドが残るときは人が直接 `/runpr` を実行すること（AC-08）など）。staff 稼働中の間は staff の pane を閉じないことも示す。`staff-release` が `staff_next_running` で拒んだときは、staff のセッションを終えてから少し待って解き直すよう示す（残った `staff-next` は照合に通らなくなって終わる。3.3）。示す文は定義に書き、道具の出力からは理由の種類だけを読む。

### 3.9. 解く操作（AC-05、H-06）

`staff-release` は次の順に行う。

1.  祖先の照合（3.3 の `staff-release` の照合）を行う。
2.  `staff-next` の排他を取る。取れなければ、`staff-next` が動いているので解かずに `staff_next_running` を返す。取れたら、終わるまで持つ。
3.  workspace のエージェントを Herdr から読み、呼んだ staff の pane を除くすべてのエージェントが入力を待っている（動いておらず、質問で止まってもいない）ことを確かめる。当たらないか読めなければ、解かずに、その pane の ID を返す。
4.  worktree の排他を取る。排他の中で staff 稼働中の記録と staff の pane の記録を読み直し、フェーズ 1 で読んだもの（run の ID か、ないこと。pane とプロセス）と同じときだけ続ける。違えば、何も書かず何も消さずに拒む（フェーズ 1 とフェーズ 4 の間に `staff-start` が新しい run を作ったときに、その記録を消さないため）。staff の pane の記録を、呼んだ pane が記録の staff の pane のとき（3.3 の通常の場合）は、その pane とその今のプロセスで置き換える（staff のセッションを起動し直した後でも、chief が staff の pane を候補から外し続けるため。3.6.2）。決定 11 の場合（記録の pane がないとき）は、staff の pane の記録を消す。呼んだ pane は staff の pane として記録しない。
5.  同じ排他の中で、終わりの記録のない依頼の記録に、結果を「人が解いた」とする終わりを書き、run の終わりの記録を作り、staff 稼働中の記録を消す。staff 稼働中の記録がなく、終わりのない依頼の記録だけが残っているときも、同じく閉じる。その依頼の終わりを待っていた有効な待ちの記録があれば、その `Session` と `Inputs` を終わりに書き込む（3.11.2 の照合が、次の run でも staff 自身の入力を見分けられるようにするため）。有効な待ちの記録がないとき（質問で止まらずに時間切れになったなど）は、`Session` と `Inputs` のない終わりを書く。そのときは、次の run がその pane の人の入力で止まりうるので、人はその pane の会話を確かめてから `/clear` する（利用ガイドに書く）。

-   **書く順:** staff の pane の記録を、staff 稼働中の記録を消すより先に書く。フェーズ 5 の途中で失敗しても、staff 稼働中の記録が残るので chief は送らず、人が解き直せる。フェーズ 4 で失敗したときも、staff 稼働中の記録は残る（4.2）。

-   **読めない記録:** staff 稼働中の記録か staff の pane の記録を読めないときは、どのサブコマンドも記録を変えずに止まる。人は、staff とワーカーのコマンドが動いていないことを確かめてから、そのファイルを手で消す（今の `stop.json` と同じ扱い。利用ガイドに書く）。
-   **確かめられないこと:** 送った依頼が、解いた後に遅れて始まらないこと。人は解く前に送り先の pane を見て確かめる。利用ガイドに書き、ADR-0058 の「結果」の残る危険のとおりとする。

### 3.10. 依頼の処理（F-002・F-003、AC-07〜AC-19・AC-25・AC-25a・AC-27）

`staff-next` の 1 回の呼び出しは、フェーズ 1 の祖先の照合に通った後に `staff-next` の排他（3.2.1）を取り、次のフェーズを順に行う。

| フェーズ | すること | 止める理由（AC-27 の種類） |
|---|---|---|
| 1. 照合 | 祖先の照合。staff 稼働中の記録を読む | 拒む（`not_staff_pane`）、読めない |
| 2. 前の依頼 | この run の最後の依頼の記録に終わりがなく、その依頼の終わりを待っていた待ちの記録もないときは、送れたかが分からないので止める | 送れたかが分からない |
| 3. 状態 | `git fetch origin main`、C と H を解き、`gh pr view` と未解決のスレッドの数を読む。PR がマージされたか閉じられていれば、worktree の確かめをせずにフェーズ 4 へ進む（AC-03。マージの後は worktree が `main` に移るため）。開いていれば、worktree のブランチと `HEAD` と PR のベースが起動のときの条件を外れていれば止める（AC-27 の最後の項の除外のうち、ワーカーの commit と push は、ブランチが PR の head のブランチで、`HEAD` が PR の head と同じで、前の依頼の `Head` がその祖先であることで確かめる） | 読めない、起動のときの条件を外れた、マージコンフリクト（`mergeable` が `CONFLICTING`） |
| 4. 次の手順 | ワークフローの定義（3.1）で次の手順を決める。終わりなら、フェーズ 12 の後と同じく終える | 定義が止めるもの |
| 5. 送り先 | 手順の行を C の送り先の表から引く。fixpr の手順は `fixprroute.Classify` で区分を決める（0143 の判定をそのまま呼ぶ。H-07） | 送り先の表が読めない、区分を決められない |
| 6. ガード | H の起動の定義の 3 つのファイルの blob の ID が起動のときと同じであることを確かめる。fixpr の手順ではさらに、H の `fixpr.md`・`runpr.md` が C と同じであることを確かめる（0143 の PR-6 の定義の一致の確かめ）。どちらの手順も、worktree に変更も変更を隠す index のフラグもないことを確かめる（`work_tree_dirty`）（AC-11） | 定義が違う |
| 7. 送る前の待ち | staff の pane を除く workspace のエージェントがすべて入力を待ち、どのエージェントにも始めたバックグラウンドの実行が残っていなくなるまで待つ（1.5。30 分。質問で止まっている間は数えず、`waiting_human` を返す）（AC-15・AC-25・AC-25a） | 時間切れ |
| 8. 送り先の pane | staff の pane を除いて、送り先の種類のエージェントの pane がちょうど 1 つ（AC-18） | 送り先の pane を選べない |
| 9. 送る | worktree の排他を取り、祖先の照合をやり直し、staff 稼働中の記録の run の ID が自分のものであること、chief の送信の停止と終わりのない送信の記録がないことを確かめる。続けてフェーズ 3・5・6 を読み直し、決めた手順・送り先・区分が変わっていないことを確かめる。フェーズ 7 とフェーズ 8 の条件（staff の pane を除くエージェントがすべて入力を待ち、バックグラウンドの実行が残っていないこと、送り先の pane がちょうど 1 つ）も、送る直前に読み直す（AC-15・AC-18）。これらの読み直しの後、記録を書くか入力を送る前に、祖先の照合をもう一度行う（3.3）。どれかが変わっていれば、排他を放してフェーズ 3 へ戻る。戻った後の待ちも、フェーズ 7 の 30 分の上限に数える。送り先の pane を確かめ（入力欄・質問・人の入力：3.11.2）、依頼の記録の始めを書き、入力を送る（3.10.1） | 入力が残っている、人の入力がある、モデルか effort を確かめられない・合わない、送れたかが分からない |
| 10. 始まり | 最後の入力（依頼のコマンド）を送った後に、送り先のエージェントが動いている状態か質問で止まっている状態になったことを、60 秒の内に見る（AC-08a）。今の `sendCommand` がコマンドの後に行う確かめ（`internal/chief/send.go:609-616`）と同じ条件で、入力を待つ状態に戻っただけでは始まりとしない。`/clear`・`/model`・`/effort` の後の状態の変化を始まりと読まないためである。コマンドがこの間に始まって終わると「依頼が始まらない」で止まる（止める側） | 依頼が始まらない |
| 11. 終わりの待ち | 入力を待つ状態に戻り、質問で止まっておらず、送り先が始めたバックグラウンドの実行が残っていないことを見る（Claude Code は送ったセッションの transcript の、ハーネスが書く実行の始まりと、その終わりの通知か止めた記録。OpenCode は画面の表示。1.5）。送ったときのセッションが分かる送り先で、セッションが替わっていれば「人の入力」で止める。runpr の手順は 120 分、fixpr の手順は 60 分（質問で止まっている間は数えず、`waiting_human` を返す）。staff の pane は、質問で止まっているかを見る pane に数えない。この間は、worktree のブランチと `HEAD` を確かめない（AC-27） | 時間切れ、読めない、人の入力 |
| 12. 結果 | PR の状態と head と未解決のスレッドの数を読み、結果の種類を決め、依頼の記録の終わりを書く | 読めない（読めなかった項目は記録に残す） |

-   **フェーズ 9 で run が違うとき:** staff 稼働中の記録の run の ID が自分のものでないか、記録がないときは、何も書かず何も消さずに、`StaffStopDrift`（細かい理由 `run_changed`）で終わる。
-   **フェーズ 9 で読み直す理由:** フェーズ 3〜6 の確かめの後に、フェーズ 7 で最長 30 分待つ。その間にほかのエージェントが commit・push・マージをしうるので、入力の直前に、排他の中でもう一度確かめる（AC-11・AC-27 の「直前」）。
-   **質問で止まった後に戻るとき:** `waiting_human` を返した後の次の `staff-next` は、フェーズ 1 と 2 の後、質問が消えるまで上限なしに待つ。待ちの記録が、送る前に止まったことを示すときはフェーズ 3 から行い直す。依頼の終わりを待っていたことを示すときはフェーズ 11 から続け、その後のフェーズ 12 で状態を読む。どちらも、待ちの記録の待ちの時間から数え続けるので、質問を繰り返しても時間の上限は延びない。
-   **止めたときの記録（AC-04・AC-05）:**
    -   祖先の照合の前と、照合に必要な値を読めないときは、記録に何も書かず、何も消さない。
    -   依頼の記録の終わりを書くのは、その依頼の始めを書いた後で最初の入力の前に止めたときと、フェーズ 12 で結果を読んだ後だけである。フェーズ 2 で見つけた終わりのない依頼の記録には、何も書かない。
    -   staff 稼働中の記録を消すのは、worktree の排他の中で、この run の依頼の記録に終わりのないものがなく、staff 稼働中の記録の run の ID がこの run のものであるときだけである。消す前に run の終わりの記録を作る。それ以外の止め方では、staff 稼働中の記録も依頼の記録もそのまま残し、人の解く操作に任せる。
    -   道具の失敗（終了コード `1`）でも、記録はそのまま残す。
-   **`git fetch` の失敗:** chief や worktree のワーカーの取得と重なって失敗したときは、読めないとして止める（止める側）。止める前に取り直すかと、その回数は計画で決める。

#### 3.10.1. 送る入力（AC-13・AC-14・AC-19）

| 送り先 | 送る入力の順 | 確かめ |
|---|---|---|
| Claude Code | `/clear` → `/model <model>` → `/effort <effort>` → コマンド | `/model` の後に transcript のモデルの切り替えの記録（今の `awaitModel`）、`/effort` の後に transcript の effort の切り替えの記録（3.11.1）を、今の `awaitModel` と同じ読み直しで確かめる |
| OpenCode | `/new` → コマンド | 今の送信の処理がモデルを確かめるところ（`/new` の前と、`/new` の後のコマンドの前）で、状態行のモデルと effort が表と同じこと（3.11.1） |

-   **組み立て:** `paneinput` に effort の型（`ClaudeEffort`。`low`・`medium`・`high`・`xhigh`・`max` の 5 つ）と `SwitchEffort` の入力を足し、送信の到達点 `SentStep` に `StepEffort` を足す。OpenCode の effort は状態行と比べるだけで、送らない。
-   **報告の控え（AC-14）:** Claude Code の pane に `/clear` を送る前に、chief と同じく `keepPaneReport`（`internal/chief/detail.go:657-683`）で pane の報告の控えを作れるだけ作る。作れなくても送る。
-   **送信の処理の使い回し:** 今の `sendCommand` の処理（pane の確かめ、入力の後の確かめ）を使う。コマンドの後に始まりを待つ時間（今は `internal/chief/send.go:252-255` の 15 秒）は送信の処理の引数にし、chief は 15 秒、staff は 60 秒（決定 5）を渡す。今の `sendContext`（`internal/chief/send.go:265`）は、chief の `PaneWriter` と、送信の記録と送信の停止を書く `HeldWorkspace` を直に持つ。これを、記録の書き手と入力の書き手を次の型で受け取る形に分ける。chief の書き手は今の振る舞いのままで、staff の書き手は送信の停止を書かない。

```go
// sendRecorder writes the records of one send: chief's send record and
// stop, or staff's assignment record. The send path calls it and writes no
// record itself.
type sendRecorder interface {
	// begin runs after the check before the first input passed and before
	// that input; an error sends nothing.
	begin(ctx context.Context) error
	// abort runs when the send stopped after begin and before the first
	// input was typed (the writer refused it, for example).
	abort(ctx context.Context, reason NotSentReason) error
	// typed runs after an input was confirmed, with the agent session the
	// pane had then.
	typed(ctx context.Context, step SentStep, session string) error
	// fail runs when the send stopped after its first input, with the last
	// input confirmed and the failure (the exact fields are the plan's).
	fail(ctx context.Context, last SentStep, reason NotSentReason) error
	// end runs when the command was typed and confirmed to start. staff's
	// recorder writes no assignment end here: stage 12 writes it.
	end(ctx context.Context) error
}

// promptWriter types a prompt into a task pane. PaneWriter and
// StaffPaneWriter implement it.
type promptWriter interface {
	Prompt(ctx context.Context, target Agent, p paneinput.Prompt) error
}

// StaffPaneWriter types into the worker panes of staff's own workspace.
// Contract: it has no method that presses a key, so a question cannot be
// answered through it; it takes a paneinput.Prompt and never a string; and
// it refuses the staff pane and every pane of another workspace.
type StaffPaneWriter struct{ /* unexported fields */ }
```

-   **chief の中継:** chief の質問の中継（`internal/chief/relay.go:262` の `SendKeys`）は、今の `PaneWriter` をそのまま持ち、`promptWriter` を通さない。
-   **送ってよい入力の範囲（AC-13）:** staff の組み立てが作れる入力は、`ClearSession`・`NewSession`・`SwitchModel`・`SwitchEffort`・`NewStaffRunpr`・`NewFixpr` の 6 つだけである。質問の選択肢を選ぶ入力（`RelayKey`）は、`StaffPaneWriter` がキーを押す口を持たないので、型の上で送れない。

### 3.11. 画面と transcript の読み取り（AC-14〜AC-16・AC-25・AC-28、H-02・H-04・H-14）

#### 3.11.1. 新しく読むもの（effort）

-   **Claude Code の effort の切り替えの記録:** `/effort <値>` の後の `<local-command-stdout>Set effort level to <値> (...)` の行を、今のモデルの切り替えの記録（`readModelSwitch`。`internal/chief/screen_transcript.go:46`）と同じ形で読む。本書を書くときに、手元の transcript にこの形の行があることを確かめた。括弧の中は `saved as your default for new sessions` か `this session only` の 2 つの形があり、括弧の後に `: <説明>` が続く。前者の形では、`/effort` も `/model` と同じく、新しいセッションの既定を書き換える。どちらの形になるかを決める条件は確かめていない。読み取りは括弧の中のどちらの形も受け付け、括弧の後の説明は読まない。値は、読んだ文字列が `ClaudeEffort` の 5 つのどれかと全体で同じときだけ受け付ける。実画面の標本を `internal/chief/testdata/transcript/` に採る。
-   **OpenCode の状態行の effort:** 今の `openCodePrompt`（`internal/chief/screen_opencode.go:340-401`）が区切って捨てている、最後の ` · ` の後の文字列を `Screen` の新しい項目（`OpenCodeEffort`）として返す。区切りが 1 つの状態行（effort のないモデル。標本 `opencode-model-no-effort.ansi`）は、effort がないことを返す。送り先の表の Effort が `-` の行は、effort がない状態行とだけ合う。
-   **既定の書き換え:** `/effort` が利用者の既定の effort を書き換えることは、`/model` と同じ既知の制限として利用ガイドに書く（`docs/dev/guides/chief_guide.md` の 8 章の `/model` の項と同じ扱い）。chief は `/effort` を送らないので、staff が書き換えた既定は、chief が `/clear` した後のセッションと、利用者がほかのプロジェクトで始めるセッションの effort になる。最初の表の値（決定 6）は、本書を書くときの利用者の既定と同じ `medium` にする。起動し直してセッションに限る案は別の issue で扱う（決定 6）。

#### 3.11.2. 人の入力（AC-16、H-02）

-   **基本の読み方:** chief の今の読み方を使う。人の入力の行は、Claude Code が `origin.kind` で人と宣言した行だけである（`internal/chief/screen_transcript.go:207`）。送る条件の側（`readRunningCommand` の `LaterInput`。`/fixpr` は人の入力として数える）は、`LaterInputAfter` か `LaterInputNoTaskInput` なら送らない。
-   **staff 自身が送った入力（H-02）:** 送り先の pane の今のエージェントのセッションが、その pane へ送った依頼の記録の終わりの `Session`（`/clear` の後に確かめたセッション）と同じときは、そのセッションの transcript の人の入力の行（`origin.kind` で人と宣言した行）は、同じ依頼の記録の始めの `Command` と `PR` が示すコマンド（runpr の手順では `/runpr <PR> --staff`）の 1 行だけでなければならない。`/clear`・`/model`・`/effort` は Claude Code の組み込みのコマンドで、transcript に人の `origin` を持たない（`internal/chief/testdata/transcript/claude-clear-model.jsonl` の `/clear` と `/model` の行）ので、比べない。ほかに人の入力の行が 1 つでもあれば、人の入力とする。`/effort` の行が人の `origin` を持たないことは、effort の標本（3.11.1）で確かめる。照合する相手は、run を問わず、その pane とセッションの最後の依頼の記録である。同じセッションの記録がないときは、上の基本の読み方による。
-   **質問への答え（H-02）:** 権限の確認の答えと、1 つを選ぶ問いの選択の答えは、transcript では `origin.kind` を持たない tool_result の行で、今の読み方は人の入力に数えない。本書を書くときに、手元の transcript の AskUserQuestion の答えの行が `origin` を持たず、`permissionDecision` を持つことを確かめた。ただし、質問の答えの中に人が自由に打った文（選択肢にない答え）があるときは、人の入力に数える。見分け方は、tool_result の `toolUseResult` が宣言する答えが、同じ tool_use の入力が宣言した選択肢のどれかと全体で同じかどうかで決める。権限の確認を人が拒んで文を打った答え（tool_result が人の文を持つ形。手元の transcript にある）と、AskUserQuestion の答えの `annotations` に人の打った注記があるものも、人の入力に数える。権限の確認では比べる選択肢がないので、許可と、文のない拒否だけを人の入力に数えない。これらの形は実画面の標本で確かめ、確かめられない形の答えは、人の入力に数える（止める側）。
-   **OpenCode の pane:** 人の入力を確かめず、入力欄に送っていない文字がないことだけを確かめる（AC-15・AC-16）。

#### 3.11.3. 例外の範囲（H-04）

新しい読み取りは、`internal/chief` の `screen` で始まるファイルに置く。`CLAUDE.md` の「Declare, don't infer」の chief の画面の読み取りの例外は、ファイルの範囲を変えず、読む中身の一覧に「OpenCode の状態行の effort」「transcript の effort の切り替えの記録」「質問への答えが宣言した選択肢か、人の文や注記を持つか」を足す。ほかのファイル（staff の本体を含む）は、読み取りが返す型だけで振る舞いを選ぶ。祖先の照合が読む `ps` の出力・`/proc` の `PPid:` の値と Herdr の値は、OS と Herdr が宣言する数で、文字列の中身で振る舞いを選ばないので、例外に当たらない。

### 3.12. 送り先の表（AC-06・AC-06a・AC-12、H-11・H-14、決定 6・決定 7）

0143 の PR-6 が 12 行にした表に、Effort の列と staff の行を足す。表の見出しの行は `| Row | Command | Agent | Model | Effort |` になる。

| Row | Command | Agent | Model | Effort |
|---|---|---|---|---|
| （今の 12 行） | （今のまま） | （今のまま） | （今のまま） | Claude Code の行は `medium`、OpenCode の行は `high` |
| `staff` | `/staff` | Claude Code | `claude-haiku-*` | `-` |

```go
// StaffRoute is the staff row: the agent staff runs on and the pattern its
// model ID must match. It is no paneinput.Route: chief never sends to it,
// and its Model cell is a pattern, not a /model argument.
type StaffRoute struct {
	agent   paneinput.AgentKind
	pattern ModelPattern
}

// ModelPattern is a model ID pattern in the "Harness model mapping" grammar
// of _context.md, read by the reader moved out of internal/decide.
type ModelPattern struct{ /* unexported fields */ }
```

-   **読み方:** `ParseRouting`（`internal/chief/routing.go:57-105`）は、5 列の見出しと区切りだけを受け付ける。Effort は、Claude Code の行では `ClaudeEffort` の 5 つのどれか、OpenCode の行では印字できる ASCII の語か `-`、staff の行では `-` だけを受け付け、`paneinput.Route` の新しい項目として持つ（OpenCode の effort は状態行と比べるだけの語）。staff の行は `paneinput.Route` にせず、`StaffRoute` として別に返す（H-11）。
-   **staff の行の Model の文法:** 「Harness model mapping」の照合パターンの文法（`_context.md` の「Strict grammar」）で読み、`opus`・`sonnet` の決まりを当てない。この文法を読む今の実装（`internal/decide/harness_mapping.go`）を、chief と判定のツールが共有するパッケージへ移して使い回し、読み方を 2 つ作らない（置き場所は計画で決める）。
-   **staff の行の Agent（AC-06・AC-06a）:** Claude Code と OpenCode のどちらも読めるものとして受け付ける。staff の行のエージェントが Claude Code でないことは、chief が表を読めない理由にせず、`staff-start` の起動の確かめの失敗にする（3.4）。chief の行の送り先を変えないためである。`mergemain` の行と同じく、chief は読むが送らない行である。
-   **Model に役割の名前を書かない理由:** Model に `low` と書き、「Harness model mapping」の `(Claude Code, low)` の行から引く案もある。この案では staff の行だけを差し替えられず、サブエージェントなどほかの `low` の使い方も一緒に変わる。staff のモデルは staff の行の 1 か所で決める（決定 7）。
-   **chief が使うもの:** chief は Effort の列を読むが、送るときに使わない（H-14）。chief が使う行の送り先のエージェントとモデルは今と変わらない（AC-06a）。staff の行は chief の送り先にならない。
-   **表の説明:** `_context.md` の表の説明の「each of the ... rows above must stay, once」の行の数を 13 に改め、Effort の列と staff の行の Model の文法を書く。
-   **同じ PR で変える（要件書 4.4、H-11）:** 表の変更と chief の読み方の変更は同じ PR に入れる。表だけが先に `main` に入ると、どの chief も表を読めなくなるためである。
-   **ほかの読み手に入らないこと:** `ParseOldValues` と「Harness model mapping」の読み方は、0143 の設計書の 3.4.1 のとおり、見出しと列の数で表を探すので、5 列の表に入らない。計画で、変えた `_context.md` に対してこれらの読み方のテストを走らせて確かめる。

### 3.13. chief の変更（F-008、AC-35〜AC-37）

| 場所 | 変えること |
|---|---|
| 行の組み方（`state.go` の `classify`、`snapshot.go`） | staff 稼働中の workspace の行に staff 稼働中の印を付ける。行の状態と急ぎの度合いは今のとおり決める（質問で止まっていれば急ぎの行）。staff 稼働中を読めなければ要確認にする（AC-37）。動いている pane が確かめた staff の pane だけのときは、作業中のコマンドを「pane ごとに異なる」とせず、staff の pane だけが動いていることを示す |
| 状況の表（`table.go`） | 行に「staff 稼働中」を示す。状況の表の例外（`CLAUDE.md` の「Go Idioms」の status table exception）の固定の語に加える |
| 人の判断を待つもの（`pending.go`） | staff 稼働中の workspace の行には、送る選択肢（提案、コンフリクト、レビュー、リセット、質問の中継、削除）を作らない（AC-35）。自動送信が提案に戻したもの（`tick.go` の `applyAutoSends` から `pending.go` の `mergePending` に入るもの）にも当てる。質問は示すが、中継の選択肢を作らない |
| 送信（`request.go` の `settleHeld`）・自動送信（`autosend.go` の `recheck`）・コンフリクトの自動送信（`conflict.go`）・リセット（`reset.go`）・中継（`relay.go`） | 排他の中で staff 稼働中を読み直し、あれば送らない（3.5、AC-36b） |
| pane の選び方（`send.go` の `targetPane`、`running.go`、`conflict.go` の `anyMergemainRunning`、リセットの対象の選び方） | staff の pane の記録の pane を候補と作業中のコマンドの読み取りから外す（3.6.2、AC-36a）。ADR-0046 の「記録」の例外で、ADR-0046 を本 PR で更新する |
| 削除の候補と削除（`removal.go` の `checkRemoval`・`Remove`） | staff 稼働中の workspace と、staff 稼働中の記録か staff の pane の記録の読めない workspace を候補にせず、削除もしない（AC-35・AC-37）。workspace を消し終えたら staff の pane の記録も消す（3.6.2） |
| 片付け（`records.go` の `cleanup`） | 依頼の記録、待ちの記録、run の終わりの記録の片付け（決定 8）。今の staff 稼働中の記録の run のものは消さない。staff 稼働中の記録を読めなければ、その worktree の staff の記録を片付けない。依頼の記録は、送信の記録（`cleanupSendRecords`）と同じく始めを先に消す。staff 稼働中の記録と staff の pane の記録は片付けない |
| 実行中の示し方（`table.go`・`output.go`・`running.go`） | Claude Code のワーカーが staff の `/runpr <PR> --staff` か `/fixpr <PR>` を動かしているときは、今のとおり transcript から作業中のコマンドとして示す（3.7.1）。OpenCode のワーカーは、staff が chief の送信の記録を書かないので、作業中のコマンドを示さない。行には staff 稼働中と、staff の pane のプロセスが記録と同じかを示す |
| マージの後の自動送信（AC-36） | 変えない。PR が開いているのを見た記録は今のとおり書かれ、staff 稼働中が解かれた後の最初のラウンドで条件を満たせば送る |

### 3.14. プロトコル番号（H-05、要件書 4.4）

-   **`chief`:** 上げる。`origin/main` の値に 1 を足す（`CLAUDE.md` の「Protocol numbers」）。chief が送る条件（staff 稼働中で送らない、staff の pane を候補から外す）を変え、状況の表と出力に項目を足し、送り先の表の読み方を変えるためである（`docs/dev/chief_architecture.md` の 4.5 の「副作用の条件」「出力の JSON に項目を足す」）。新しい chief を入れ直す前に staff を使わないことを、利用ガイドと PR の説明に書く（要件書 4.4）。
-   **staff のサブコマンドを足す PR:** これも番号を上げる。chief の送信と共有する送信の処理（`sendCommand`・入力の書き手）を変え、新しいサブコマンドと出力の型を足すためである（`docs/dev/chief_architecture.md` の 4.5）。1 つ目の PR と別の PR なら、その PR の時点の `origin/main` の値に 1 を足す。
-   **`fixprguard`・`decide`:** 変えない。

### 3.15. 文書と設定（F-009・F-010、AC-34・AC-38〜AC-41）

| 文書・設定 | 直すこと |
|---|---|
| `.claude/settings.json` | `ask` に `Bash(chief staff-start *)` と `Bash(chief staff-release *)` を足す。差分はこの 2 行に限る（AC-39） |
| `CLAUDE.md` の「Tool Execution Safety」 | `/staff` の起動による承認の項を足す。承認する範囲は、staff の道具の読み取り（`git fetch origin main`、その PR の `gh pr view`、スレッドの状態を読む `gh api graphql` の 1 つの問い合わせ）と、その PR について staff が送る `/runpr` と `/fixpr` がその定義のとおりに行うネットワークの操作（マージは今のとおりマージの質問で人が選ぶ）とする。staff の道具自身は書き込みをしない（AC-38・AC-40）。`/mergemain` の項と同じ形にする |
| `CLAUDE.md` の「Claude Commands」 | `/staff` の行。Antigravity の入口を持たないコマンドに加える |
| `CLAUDE.md` の「Declare, don't infer」 | chief の画面の読み取りの例外の読む中身を足す（3.11.3） |
| `CLAUDE.md` の「Go Idioms」 | 状況の表の固定の語に「staff 稼働中」を加える |
| `CLAUDE.md` の「Declare, don't infer」の判定のツールの例外 | 「Harness model mapping」の表の読み取りを共有のパッケージへ移すので、例外の範囲にそのパッケージを書く（3.12） |
| `.claude/commands/staff.md`（新） | 3.8 |
| `.claude/commands/runpr.md` | 3.7.2 |
| `.claude/commands/_context.md` | 送り先の表（3.12） |
| `internal/decide/harness_mapping.go` | 照合パターンの文法の読み取りを共有のパッケージへ移す（3.12） |
| `.claude/commands/chief.md` | staff 稼働中の行の示し方、`--protocol` |
| `docs/dev/chief_architecture.md` | 1 章の構成要素に staff のサブコマンド、2 章の信頼の境界（祖先の照合）、3.5 の判定の表（staff の判定と chief の条件）、5.1 のサブコマンドの表と出力の型、6.4 の記録の表と依頼の記録の項目（AC-34） |
| `.claude/commands/_lib/decide-launcher.sh` | 「Harness model mapping」の読み取りを新しいパッケージへ移すときは、`EXTRACT_PATHS` にそのパッケージを同じ PR で足す（`internal/devscripts/decide_launcher_test.go` が合わせを確かめる） |
| `docs/dev/guides/chief_guide.md` | staff の章（使い方、staff の pane の作り方と記録のない間の振る舞い、解く操作と解く前に確かめること、止めた理由ごとの対処、`/effort` の既定の書き換え、読めない staff の記録の消し方、`Session` のない終わりの後の `/clear`、新しい chief を入れ直す前に使わないこと、許可の規則の外の書き方の残る危険）、6 章の `ask` の規則 |
| `docs/dev/adr/0058-staff-workflow.md` | 決定 9 を足し、決定 4・6 と「結果」の送信の競合と記録の項を直す（本 PR で行う） |
| `docs/dev/adr/0046-chief-of-staff.md` | 「記録」と決定 5 に、staff の pane の記録で候補を外す例外を足す（本 PR で行う） |
| `docs/translation_glossary.md` | 要件書の PR で 9 行が入っている（AC-41）。本書の新しい用語（staff のサブコマンド、祖先の照合など）は設計の中の語なので足さない |

### 3.16. 既存のテストへの影響

| テスト | 変わる理由 |
|---|---|
| `internal/chief/routing_test.go` | 表の見出しが 5 列になり、staff の行が足される |
| `internal/chief/network_test.go` | サブコマンドごとに走らせてよい外部のコマンドの一覧に、staff のサブコマンドを足す。staff のサブコマンドが macOS で走らせる `ps` を読み取りの一覧に足す |
| `internal/chief/herdr_test.go` の `PaneWriter` | `promptWriter` の形にし、`StaffPaneWriter` の拒む pane を足す |
| `internal/chief/send_test.go` | 記録の書き手を差し替える形にする。Claude Code の `/effort` の入力 |
| `internal/chief/autosend_test.go`・`conflict_test.go`・`reset_test.go`・`running_test.go`・`relay_test.go`・`request` の送信のテスト | staff 稼働中で送らない場合と、staff の pane を候補から外す場合を足す。記録がないときの今の場合は変わらない |
| `internal/chief/table_test.go`・`pending_test.go`・`removal_test.go` | staff 稼働中の行 |
| `internal/chief/screen_test.go`・`transcript_test.go` | 状態行の effort、effort の切り替えの記録、質問への答え |
| `cmd/chief/main_test.go` | サブコマンドとフラグの表 |
| `_context.md` を読むガード（`internal/planmarker` と `internal/decide` の旧値の読み方、「Harness model mapping」の読み方） | 変えた表で読み方が変わらないことを確かめる。照合パターンの読み取りを移すので、`internal/decide/harness_mapping_test.go` は移した先のテストになる |

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 止めた理由の種類（AC-27）

```go
// StaffStopReason is why the staff tool stopped a workflow. The zero value
// is unreadable, so a reason never set reads as a stop.
type StaffStopReason int

const (
	StaffStopUnreadable     StaffStopReason = iota // reading an external value failed (AC-28)
	StaffStopRunprNoMerge                          // /runpr ended without a merge (AC-09)
	StaffStopNoClass                               // no routing class (AC-10)
	StaffStopDefinition                            // a definition differs from the start or from C (AC-11)
	StaffStopNoPane                                // no single destination pane (AC-18)
	StaffStopRoutingTable                          // the routing table cannot be read (AC-12)
	StaffStopModelOrEffort                         // model or effort not confirmed or not matching (AC-14)
	StaffStopHumanInput                            // a human input after the last command (AC-16)
	StaffStopUnknownSend                           // a send whose arrival is unknown (AC-17)
	StaffStopThreadsLeft                           // unresolved threads after /fixpr (AC-08, AC-23)
	StaffStopFixprCap                              // the fourth /fixpr (AC-24)
	StaffStopInputLeft                             // unsent text in the destination's input line (AC-15)
	StaffStopNotStarted                            // the assignment did not start (AC-08a)
	StaffStopTimeout                               // a wait ran past its limit (AC-25a)
	StaffStopConflict                              // the PR has a merge conflict
	StaffStopDrift                                 // the branch, HEAD, or base left the start conditions
)
```

-   **細かい理由:** 種類ごとに、出力に細かい理由の名前（`pane_ambiguous`・`unreadable_threads` など）を添える。名前は今の chief の理由の名前と同じものを使う（0143 の設計書の 4.1）。
-   **起動の確かめの失敗（AC-01）:** 止めた理由の種類に入れず、`StaffStartOutput` の起動できなかった条件で返す（ワークフローが始まっていないため）。
-   **引数が不正（F-001）:** 道具の側では使い方の誤り（終了コード `2`）、定義の側では道具を呼ぶ前の拒みである。

### 4.2. エラーの型

-   **拒み:** 祖先の照合に通らないときは `not_staff_pane`、`staff-next` の排他を取れないときは `staff_next_running` で拒む（終了コード `3`）。今の拒みの理由（`not_in_herdr`・`protocol_mismatch`・`no_state_base`）は staff のサブコマンドにも当たる。拒むときは、記録に何も書かず、何も消さない。
-   **道具の失敗:** 記録を作れない、外部のコマンドの失敗は、今のとおり終了コード `1` とする。staff のセッションは送り直さずに示して終わる（3.8）。記録はそのまま残すので、staff 稼働中は残り、人が解く。依頼の記録の始めを書いた後の失敗は、記録の終わりを書かずに残すので、解くまで次の起動は AC-01 の条件 8 の失敗になる。
-   **読めない値:** 外部の値を読めないときは、今の `errHerdrOutput`・`errGHOutput` などで包み、止めた理由を `StaffStopUnreadable` にする。

### 4.3. 失敗の向き

-   どの読めない値も、送らない側に倒す。止めた後に送り続けない（AC-28）。
-   chief の側でも、staff 稼働中の記録と staff の pane の記録を読めないときは、送らない側に倒す（AC-37）。
-   終わりのない依頼の記録があるときは、staff 稼働中を解かず、記録を残し、人の解く操作に任せる（AC-04・AC-05、3.10 の止めたときの記録）。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。staff は製品（字幕、プロンプト、記事、API キー）を扱わない（要件書 4.2）。

### 5.2. 脅威モデル

図 5-1 は、開発用ツールの信頼の境界での脅威と、それを止める守りを示す。ワーカーは、信頼できないレビューの文と PR の説明を読むので、その指示に従いうる。実線の矢印 A → B は、A が B を試みうることを表す。点線の矢印 A -.-> B は、A が B を止めることを表す。

```mermaid
flowchart LR
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CCW["Claude Code のワーカー"]
    OCW["OpenCode のワーカー"]
    T1["T1 staff-next を呼んで<br>依頼を送らせる"]
    T2["T2 staff を起動するか<br>staff 稼働中を解く"]
    T3["T3 定義を書き換えて<br>push する"]
    T4["T4 状態のディレクトリの<br>記録を偽る"]
    G1["祖先の照合"]
    G2["ask の規則"]
    G3["起動の定義との比較<br>・定義の一致の確かめ"]
    G4["止める側に倒す読み方"]

    CCW --> T1
    CCW --> T2
    OCW --> T1
    OCW --> T2
    CCW --> T3
    OCW --> T3
    CCW --> T4
    OCW --> T4
    G1 -.-> T1
    G1 -.-> T2
    G2 -.-> T2
    G3 -.-> T3
    G4 -.-> T4

    class CCW,OCW,T1,T2,T3,T4 problem
    class G1,G2,G3,G4 enhanced
```

**凡例（図 5-1）**

```mermaid
flowchart LR
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    L1["脅威を起こしうるものと脅威"]
    L2["守り"]

    class L1 problem
    class L2 enhanced
```

| 脅威 | 守り | 残るもの |
|---|---|---|
| T1: ワーカーが `staff-next` を呼んで依頼を送らせる | 祖先の照合（3.3）。ワーカーは staff の pane のプロセスの子孫でない。環境変数や `PATH` の `ps` を偽っても通らない（Linux では `ps` を使わない） | 道具を通さずに staff の pane へ入力を打ち、staff のセッションに呼ばせること（ADR-0058 の「結果」の残る危険）。`PATH` の `herdr` を偽ること（5.4） |
| T2: ワーカーが staff を起動するか、staff 稼働中を解く | Claude Code のワーカー: `ask` の規則（AC-39）。どのワーカーも: 祖先の照合（`staff-start` は呼んだ pane を staff の pane とし、その pane のエージェントが Claude Code でなければ起動の確かめを通さないので、OpenCode のワーカーは起動できない。`staff-release` は記録の staff の pane の子孫でなければ拒む） | Claude Code のワーカーが、規則の外の書き方で自分の pane を staff の pane として起動しうる。記録の staff の pane がもうないときは、エージェントのいない pane からだけ解ける（3.3・決定 11）ので、ワーカーの pane からは解けない |
| T3: ワーカーが依頼の作業中に定義か staff の設定を書き換えて push し、次の依頼で人が読んでいない定義が走るか、staff の `ask` の規則が弱まる | 起動の定義（`runpr.md`・`fixpr.md`・`settings.json`）との比較（3.4・決定 10）、fixpr の手順の定義の一致、`work_tree_dirty`。どれも入力の直前に読み直す（3.10 のフェーズ 9） | 比べない参照先（`CLAUDE.md`、`_lib/*`）の書き換え（0143 と同じく受け入れる）。書き換えた `settings.json` を、動いている staff のセッションが読み込み直すこと（比較で次の依頼は止まるが、そのセッションの許可は弱まりうる） |
| T4: 記録を偽る | 読めない記録は止める側に倒す | 偽った staff 稼働中の記録は chief を止めるほか、祖先の照合の相手にもなる。ワーカーが自分の pane とプロセスを書いた記録を置いて `chief staff-next` を呼ぶと、`staff-start` の確認を通らずに照合を通り、ほかの pane へ依頼を送りうる。送る入力は型で限られ、道具を通さずに pane へ入力を打つこと（T1 の残るもの）と同じ範囲の危険として受け入れる（5.4）。偽った staff の pane の記録で chief が staff の pane へ送りうる（決定 4） |

### 5.3. 守ること

-   **送る入力:** AC-13 の 6 種類だけで、型から組み立てる（3.10.1）。
-   **出力と記録:** 宣言した種類、pane と PR の識別子、コミット、数、時刻だけで、ワーカーの文、PR のタイトルと説明、スレッドの本文を含まない（AC-32、要件書 4.2）。
-   **GitHub の応答:** chief と 0143 が今読む形だけを受け付ける。スレッドは解決済みかどうかだけを読む（`internal/chief/threads.go`）。
-   **秘密:** 読まず、出力にも記録にも含めない。
-   **ネットワーク:** staff の道具は読み取りだけ（AC-38）。

### 5.4. 残る危険

-   **規則の外の書き方での起動と解除:** パスで書いた呼び出しには `ask` の確認が出ない（要件書 4.2）。祖先の照合が、別の pane からの起動と解除を止めるので、残るのは「ワーカーが自分の pane で staff を起動する」ことだけになる。そのとき送り先の種類の pane がほかにあれば送りうる（Claude Code のワーカーの pane で staff を起動すると、その pane を除いた Claude Code の pane がもう 1 つあるときに送りうる）。起動はその PR の runpr のワークフローだけを進め、送る入力は型で限られる。
-   **偽った staff 稼働中の記録:** 同じ利用者のプロセスは staff 稼働中の記録を書けるので、自分の pane とプロセスを書いた記録で `staff-next` の照合を通りうる（5.2 の T4）。
-   **解いた後に遅れて始まる依頼:** 3.9。
-   **OpenCode の pane の会話:** 人がその pane で続けた会話は、次の依頼の `/new` で消えうる（要件書 1 節）。
-   **古いブランチの `/runpr`:** `--staff` を知らない `runpr.md` は、今の `/runpr` として走りうる（要件書 1 節）。
-   **偽った staff の pane の記録:** 決定 4。
-   **偽った `herdr`:** `PATH` に、本物に中継する偽の `herdr` を置いた呼び出しは、祖先の照合の値を偽れる。chief の道具も Herdr の出力を信じる前提に立つので、同じく守らない（3.3）。
-   **`/effort` の既定の書き換え:** 3.11.1・決定 6。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 起動から終わりまで

```mermaid
sequenceDiagram
    actor Human as 人
    participant Staff as "staff のセッション"
    participant Tool as "chief の道具<br>(staff のサブコマンド)"
    participant Herdr as Herdr
    participant Worker as "ワーカーの pane"
    participant GH as "git・gh"

    Human->>Staff: /staff PR
    Staff->>Tool: staff-start (ask の確認)
    Tool->>Herdr: pane とプロセスを読む
    Tool->>GH: fetch・PR
    Tool-->>Staff: 起動できた・staff の行のパターン
    loop ワークフローが終わるか止まるまで
        Staff->>Tool: staff-next (バックグラウンドの実行)
        Tool->>GH: 状態を読む・次の手順を決める
        Tool->>Herdr: 送る前の待ち・送り先の確かめ
        Tool->>Worker: /clear・/model・/effort・コマンド
        Tool->>Herdr: 始まりと終わりを待つ
        Tool->>GH: 結果を読む
        Tool-->>Staff: assigned・waiting_human・ended・stopped
        Staff-->>Human: 示す
    end
```

矢印 A → B は、A が B を呼ぶか、B に入力を送ることを表す。点線の矢印は、呼び出しの戻りを表す。

### 6.2. 人の答えを待つとき

```mermaid
sequenceDiagram
    actor Human as 人
    participant Staff as "staff のセッション"
    participant Tool as "staff-next"
    participant Worker as "ワーカーの pane"

    Tool->>Worker: 状態を読む
    Worker-->>Tool: 質問で止まっている
    Tool-->>Staff: waiting_human (pane の ID)
    Staff-->>Human: どの pane が答えを待つかを示す
    Staff->>Tool: staff-next (バックグラウンドの実行)
    Human->>Worker: 答える
    Tool->>Worker: 状態を読む
    Worker-->>Tool: 動いている → 入力を待つ
    Tool-->>Staff: assigned など
```

矢印の意味は 6.1 と同じである。

### 6.3. 解く操作

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    Start(["人が staff-release を呼ぶ"]) --> Ask{"ask の確認を許すか"}
    Ask -->|"許さない"| End1(["何もしない"])
    Ask -->|"許す"| Anc{"祖先の照合に通るか"}
    Anc -->|"通らない"| End2(["拒む"])
    Anc -->|"通る"| Busy{"staff-next が動いているか"}
    Busy -->|"動いている"| End5(["解かずに示す"])
    Busy -->|"動いていない"| Idle{"ほかのエージェントが<br>すべて入力を待つか"}
    Idle -->|"いいえ・読めない"| End3(["解かずに pane を示す"])
    Idle -->|"はい"| Close["排他の中で pane の記録を置き換えてから記録を閉じる"]
    Close --> End4(["解いた"])

    class Start,End1,End2,End3,End4,End5,Ask,Anc,Busy,Idle process
    class Close enhanced
```

**凡例（図 6-3）**

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    L1["始まり・終わり・確かめ"]
    L2["記録を書く処理"]

    class L1 process
    class L2 enhanced
```

矢印 A → B は、A の次に B を行うことを表す。「pane の記録を置き換えてから記録を閉じる」は、staff の pane の記録を置き換えるか消し、終わりのない依頼の記録を閉じ、run の終わりの記録を作り、staff 稼働中の記録を消すことである（3.9）。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **ワークフローの定義:** 3.1 の表のすべての組と、表にない組が止めることを、表のテストで確かめる。`/fixpr` の回数の上限（3 回で止まり、4 回目を送らない）。
-   **祖先の照合:** 偽の `ps` と Herdr の出力で、祖先にあるとき・ないとき・前面のプロセスグループが違うとき・輪になるとき・一覧にない PID に当たるとき・`ps` の出力の形が違うとき（先頭の空白のある正しい行は受け付けること）。偽の `/proc` で、正しい `status`・`PPid:` の行がない・2 つある・数でない・なめた後に消えたプロセス（Linux の読み取りは、OS によらずテストで走らせる）。`HERDR_PANE_ID` を偽っても通らないこと。`ps` を `PATH` から探さないこと。照合に通らないときに記録が変わらないこと。
-   **依頼の処理:** 3.10 のフェーズごとの止める理由と、`waiting_human` の後に続けるフェーズと待ちの時間の決め方。フェーズ 9 の読み直しで変わった状態に気づくこと。終わりのない依頼の記録があるときに staff 稼働中を解かず、ないときに解くこと（AC-04）。run の ID が違う staff 稼働中の記録を消さないこと。`staff-next` の排他を取れないときに何もせずに拒むこと。待つ間とフェーズ 9 で祖先の照合に通らなくなったときに、何も送らず書かずに終わること。`waiting_human` の後に書く依頼の記録の終わりが、待ちの記録の `Session` と `Inputs` を持つこと。終わりの書かれた依頼の待ちの記録を、次の呼び出しが使わないこと。2 度目の `waiting_human` が `Session`・`Inputs` と待ちの時間を引き継ぐこと。
-   **送信:** Claude Code の `/effort` の入力と確かめ、OpenCode の effort の照合、staff の pane へ書かないこと、送信の停止を書かないこと。
-   **読み取り:** 状態行の effort、effort の切り替えの記録、質問への答えの見分けを、実画面と実際の transcript の標本で確かめる。
-   **送り先の表:** 5 列の表、Effort の値、staff の行の Model の文法、知らない値の表を拒むこと、chief の行の送り先が変わらないこと（AC-06a）。
-   **chief の変更:** staff 稼働中で送らないこと（送信、自動送信、コンフリクト、リセット、中継）、staff の pane を候補から外すこと、古い記録で要確認になること、記録の pane がないときに消すこと、削除の候補にしないこと。
-   **記録:** 上書きしないこと（staff の pane の記録は rename で置き換えること）、知らない項目と重なった項目と UTF-8 でない文字列を拒むこと、片付けが終わりのない記録と今の run の記録を消さないこと。

各テストは、`CLAUDE.md` の「Every test must be able to fail for its stated reason」のとおり、守るものを壊して落ちることを確かめる。

### 7.2. 結合テスト

-   chief の今のテストの形（偽の Herdr・git・gh を記録して答える `recorder`）で、起動から終わりまで（fixpr の手順 → runpr の手順 → マージ）、スレッドが残って止まる場合、質問で止まって続ける場合を走らせる。
-   chief と staff が同じ worktree の排他を取り合う場合に、chief が staff 稼働中を読み直して送らないこと。解いた後に残った `staff-next` が送らないこと。

### 7.3. 文書のガードのテスト

-   `.claude/settings.json` の `ask` の規則と `staff.md` の呼び出しの形（`CLAUDE.md` の「Document tests」の例外の、信頼の境界で走らせるコマンド）。
-   `chief_guide.md` の値の表のプロトコル番号と `staff.md` の `--protocol`。
-   `runpr.md` の差分は、`diff` の確かめで記録する（AC-22）。

### 7.4. 実地の確かめ

-   実際の Herdr の workspace で、staff の pane から起動し、Claude Code と OpenCode のワーカーへ依頼を送り、マージまで進めること。ワーカーの pane から `chief staff-next` を呼んで拒まれること。
-   `/effort` の記録と状態行の effort の標本を採ること。

### 7.5. セキュリティのテスト

-   5.2 の T1・T2 と、T4 のうち読めない記録を、単体テストで再現して止まることを確かめる。T4 の残るもの（偽った有効な記録）は止まらないので、テストにしない。

## 8. 実装の優先順位 (Implementation Priorities)

実装は、タスク 0143 の PR-6（chief の `/fixpr` の送信、定義の一致の確かめ、`work_tree_dirty`、送り先の表の 5 行、`paneinput.NewFixpr`）がマージされてから始める（要件書 5 章）。PR の順は次のとおりとし、PR の境界は計画で決める。

1.  **chief の側:** 送り先の表の Effort の列と staff の行と、chief の読み方（同じ PR で）。staff 稼働中の記録と staff の pane の記録の読み方と、chief が送らない条件、状況の表、削除の候補。chief のプロトコル番号を上げる。この PR を入れたら、利用者は新しい chief を入れ直す（古い chief は新しい表を読めない）。
2.  **`/runpr` の staff mode:** `runpr.md` の変更と `diff` の確かめ。
3.  **staff の道具:** 祖先の照合、記録、ワークフローの定義、依頼の処理、effort の送信と読み取り、送信の処理の差し替え、`staff-release`。`.claude/settings.json` の `staff-start` と `staff-release` の `ask` の規則も、この PR に入れる。サブコマンドが `main` に入ってから `ask` の規則が入るまでの間、ワーカーが確認なしに起動や解除をできないようにするためである（AC-39）。chief のプロトコル番号をもう一度上げる（3.14）。新しい chief を入れ直すまで staff を使わない。
4.  **staff のコマンドと承認:** `staff.md`、`CLAUDE.md`、`chief_architecture.md`、`chief_guide.md`。

1 を先にするのは、staff が送り始める前に、chief が staff 稼働中の workspace に送らないことを入れておくためである。

## 9. 将来の拡張性 (Future Extensibility)

-   **タスクを通して進めるワークフロー（#1306）:** staff 稼働中の記録は workspace に結びつけ、依頼の記録は PR のない依頼を持てる形にしたので（3.6、H-13）、ワークフローの定義に手順（`/runplan` など）を足し、承認の範囲を変えるだけで済む。
-   **chief への報告（#930）:** chief は依頼の記録を 6 章の形で読める（AC-34）。
-   **ほかのハーネスの staff:** 起動の後の守り、chief との排他、staff の pane の見分け方はハーネスに依存しない（1.1）。Claude Code に依存して残るのは、`ask` の規則と staff の行のエージェントの決まりである。
-   **2 つ目のワークフロー:** 宣言ファイルを読む形にするかを、そのときに見直す（ADR-0058 の決定 2）。
-   **OpenCode の effort の切り替え（#1315）:** 今は照合だけで、切り替えは #1315 で扱う。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 採った方法 | 本書の場所 |
|---|---|---|
| H-01 staff の pane が chief の pane の選び方を崩さない | staff の pane の記録を chief が読み、pane のプロセスが合うときだけ候補から外す。記録の pane がないかエージェントがいなければ記録を無視する。記録を消すのは pane がないときだけである。ADR-0046 の「記録」の例外として ADR-0046 を更新する | 3.6.2・3.13 |
| H-02 人がワーカーの pane で答えた入力の見分け | 質問への答えは今の読み方で人の入力に数えない（origin のない tool_result）。自由に打った答えは、宣言した選択肢と比べて見分け、見分けられなければ数える。staff が送った入力は、`/clear` の後に確かめたセッションと送った入力の並びを依頼の記録に残し、同じセッションの人の入力の行と照合して除く | 3.11.2・3.6.3 |
| H-03 staff の `/runpr` の区別と止まる場面 | `/runpr <PR> --staff` を型の構築子で作る。`runpr.md` は 1 つの段落の規則で、`fixpr.md` を走らせる箇所と `fixpr` の報告から扱う箇所のすべての直前で止まる。当たる箇所は計画で 1 行ずつ確かめる | 3.7・決定 9 |
| H-04 画面と transcript の読み取りの例外の範囲 | 道具を `internal/chief` に置き、新しい読み取りを `screen` で始まるファイルに置く。例外の文には読む中身を足す | 3.11.3・決定 1 |
| H-05 道具の置き場所、コマンドの形、プロトコル番号 | `chief` のサブコマンド 3 つ。起動の後の守りは祖先の照合と `staff-next` の排他。`ask` は起動と解除だけ。規則の外の書き方の限りは 5.4 に書く。chief のプロトコル番号は、chief の側の PR と staff の道具の PR でそれぞれ上げる | 3.2・3.3・3.14・決定 1・決定 2 |
| H-06 staff 稼働中の記録と、残った記録の解き方 | 送信の停止と別の記録。作るのと解くのは staff のサブコマンドだけで、run の ID を読み直してから消す。解く操作は、`staff-next` が動いておらず、ほかのエージェントが入力を待つことを確かめてから解く。staff の pane がなくなったときは、同じ workspace のエージェントのいない pane から解ける（決定 11） | 3.3・3.6.1・3.9 |
| H-07 0143 の区分の判定とガードの使い方 | 区分は `fixprroute.Classify` をそのまま呼ぶ。エージェントの状態は送る前の待ち（AC-15）、コンフリクトは止める理由で満たし、人のレビューの終わりは起動が人のレビューの後であることで代える。0143 の PR-6 の後に実装する | 3.10・8 章 |
| H-08 staff のモデルの確かめ | staff の行の Model を照合パターンにし、セッションが自分のモデルの ID をパターンと照合して、合わなければ推奨を示して続ける。Claude のモデルの名前に限らない。DeepSeek の Anthropic 互換の API は公開の文書で確かめたが、V4.1 Flash がこの API で使えるかは確かめていない | 3.4・3.12・決定 7 |
| H-09 待ち受けの時間の上限の値 | runpr の手順 120 分、fixpr の手順 60 分、送る前 30 分、始まり 60 秒。質問で止まっている時間は数えず、それまでの待ちの時間を待ちの記録に持って、`waiting_human` の後も続けて数える | 決定 5・3.6・3.10 |
| H-10 staff 稼働中の排他と chief の送信の競合 | chief と同じ worktree の排他を共有し、隙を残さない | 3.5・決定 3 |
| H-11 送り先の表の staff の行と chief の表の文法 | 5 列の表と staff の行を、chief の読み方の変更と同じ PR に入れ、プロトコル番号を上げる。staff の行の Model は照合パターンの文法 | 3.12・3.14 |
| H-12 staff 自身の pane の見分け方 | 祖先の照合で決めた pane とプロセスを、staff 稼働中を解いた後も残る記録に持たせる。画面の文字列は使わない。偽った記録は残る危険。申し送りの「記録の pane がワーカーの種類なら送らない」はいつも当たるので採らない。記録のない間の振る舞いは利用ガイドに書く | 3.3・3.6.2・決定 4 |
| H-13 #1306 を妨げない形 | staff 稼働中を workspace に結ぶ。依頼の記録はワークフローの種類と手順とブランチを持ち、PR の番号を持たない記録も書ける。手順の種類ごとの欄は、PR のない手順を足すときに足す | 3.6.1・3.6.3 |
| H-14 effort の切り替えと照合 | Effort の列を全行に置き、effort のない行は `-`。Claude Code は `/effort` と transcript の記録、OpenCode は状態行の最後の ` · ` の後と照合。chief は列を読むだけ | 3.10.1・3.11.1・3.12・決定 6 |

## 付録 A. 受け入れ基準との対応

| AC | 本書の場所 |
|---|---|
| AC-01・AC-02 | 3.4、3.6.1、3.5 |
| AC-03・AC-04 | 3.1、3.10 の止めたときの記録 |
| AC-05 | 3.9、3.3、3.10 の止めたときの記録 |
| AC-06・AC-06a | 3.4、3.8、3.12 |
| AC-07〜AC-09 | 3.1 |
| AC-08a | 3.10 のフェーズ 10・11 |
| AC-10・AC-11 | 3.10 のフェーズ 5・6 |
| AC-12 | 3.1、3.12 |
| AC-13・AC-14・AC-19 | 3.10.1、3.11.1 |
| AC-15・AC-16 | 3.10 のフェーズ 7・9、3.11.2 |
| AC-17 | 3.6.3、3.10 のフェーズ 2 |
| AC-18 | 3.10 のフェーズ 8 |
| AC-20〜AC-22 | 3.7 |
| AC-23・AC-24 | 3.1 |
| AC-25・AC-25a | 3.2.2、3.6 の待ちの記録、3.10、決定 5 |
| AC-26 | 3.8 |
| AC-27 | 4.1、3.10 |
| AC-28 | 4.3、3.6 |
| AC-29 | 3.2.3 |
| AC-30〜AC-34 | 3.6.3 |
| AC-35〜AC-37 | 3.5、3.13、3.6.1、3.6.2 |
| AC-38〜AC-40 | 3.2、3.3、3.15 |
| AC-41 | 3.15（要件書の PR で入っている） |

## 変更履歴

- 2026-12-04 承認（isseis、#1324）
- 2026-12-04 祖先の照合の親の一覧を OS ごとに分け、Linux では `/proc` を読むことにした（Linux でも動かすため。[0149 実装計画書](03_implementation_plan.md)「計画の際に決めたこと（2026-12-04）」）
- 2026-12-08 セッション中の再承認：フェーズ 11 の依頼の終わりの判定に、バックグラウンドの実行が残っていないことと、送り先のセッションが替わっていないことを加えた（isseis、#1365）
- 2026-12-08 セッション中の再承認：フェーズ 7 とフェーズ 9 の確かめに、staff の pane を除くエージェントにバックグラウンドの実行が残っていないことを加え、届けられた終わりの通知の後のターンが終わるまでを実行が残るものとして読むことにした（isseis、#1365）
