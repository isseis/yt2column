# アーキテクチャ設計書：/fixpr の長いコマンドを呼び出し元の制限時間に止められない形で実行する

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-004 を実現する設計を定める。`/fixpr` が実行する長いコマンドは、次の 4 種類である。

- Phase 4 の `fixprguard finish`。
- Phase 4.5 の `git commit`。
- Phase 4.5 のビルドチェック（`make fmt`・`make test`・`make lint`）。
- Phase 4.5 の CodeRabbit CLI（`coderabbit review`）。

本書は、これらを、どのハーネスでも呼び出し元の制限時間に止められない形で実行し、終わるのを待ってから結果を読むようにする。そのために、ハーネスの抽象操作に 11 番目の操作 **`long-run`**（長いコマンドの実行）を足し、各ハーネスでの実現をアダプタに書く。

本書の行番号は、コミット `bc0da671`（`origin/main`）で確かめた。

**現状の仕組み:**

- **ハーネスの抽象操作:** コマンドの定義は、ハーネスに固有のツールを直接呼ばず、`.claude/commands/_lib/harness.md` の 10 の抽象操作で書く（[ADR-0055](../../dev/adr/0055-harness-independent-commands.md)）。シェルの実行は `shell-run`（操作 4）である。Claude Code のアダプタは、`shell-run` を `Bash` に対応させ、制限時間の扱いは書いていない（`.claude/commands/_lib/harness-claude.md:35-48`）。Antigravity のアダプタも、`shell-run` を `run_command` に対応させ、制限時間と非同期の扱いは書いていない（`.claude/commands/_lib/harness-antigravity.md:38-92`）。`timer-wait`（操作 9）だけが、Claude Code ではバックグラウンドの `sleep`（`harness-claude.md:122-128`）、Antigravity では `schedule`（`harness-antigravity.md:335-339`）を使う。
- **Phase 4:** `/fixpr` のセッションが `fixprguard finish` を 1 回実行する（`.claude/commands/fixpr.md:860-861`）。実行の方法（前景かバックグラウンドか、制限時間）は書かれていない。`finish` は標準出力に JSON を 1 つ書き、終了コード `0`・`1`・`2` で結果を示す（`fixpr.md:72-78`）。止まったときは、`git log -1` の件名と HEAD を基準値の commit と比べて、commit ができたかを見分ける（`fixpr.md:877-880`）。
- **Phase 4.5:** `/fixpr` のセッションが、ローカルの CLI のレビューの手順（`.claude/commands/_lib/local-cli-review.md`）を GUARD と ROOT を渡して実行する（`fixpr.md:948-955`）。手順の中で、CodeRabbit CLI（`local-cli-review.md:120-121`）、ビルドチェックと修正の commit（`local-cli-review.md:151`）、記録の commit（`local-cli-review.md:223-235`）を実行する。README の同期の commit は `fixpr.md` 自身が実行する（`fixpr.md:961-966`）。どれも制限時間は書かれていない。時間切れかシグナルで終わった `git commit` は、commit の数を「少なくとも」と数える（`fixpr.md:944-946`）。
- **`fixprguard` の内部の制限時間:** `make` の各ターゲットは 30 分（`internal/fixprguard/worktree.go:25`）、`git` の呼び出しは 2 分（`internal/fixprguard/gitstate.go:26`）で、0144 の後は `finish` の `git commit` だけが 30 分である（[0144 の 02_architecture.md](../0144_fixprguard_commit_timeout/02_architecture.md) の 1 章）。そのため、`finish` は外から止められなければいずれ自分で終わる。

**設計原則:**

- **止められない実行は 1 つの操作に閉じる:** バックグラウンドでの実行、終わりの知り方、出力の受け取り方、上限の掛け方は、抽象操作 `long-run` の契約とアダプタの実現に閉じる。`fixpr.md` と `local-cli-review.md` は「このコマンドを `long-run` で実行する」と書くだけで、ハーネスに固有の語を書かない（要件書 4.5 節）。
- **結果はハーネスによらない形で受け取る:** 標準出力・標準エラー・終了コードは、実行ごとに新しく作る作業ツリーの外のディレクトリのファイルに、コマンドの行そのものが書く。ハーネスの通知の文言や形の違いには、「終わったか」「止められたか」の判定でだけ頼る（3.2 節）。
- **判断を外に出さない:** `long-run` の結果は、宣言した 4 つの種類（`finished`・`stopped`・`capped`・`unknown`）のどれかで返す。呼び出し元は種類で分岐し、ハーネスの表示の文言を読み直さない（`CLAUDE.md` の「Declare, don't infer」）。
- **待つ間は何も変えない:** `long-run` が終わるまで、セッションは作業ツリー・git の状態・GitHub を変えず、手順の次に進まない（AC-04、AC-12）。`fixprguard` に頼る経路（Phase 4 の `finish`、Phase 4.5 の GUARD）は、セッションがその間に作業ツリーを変えないことを前提にしているからである（要件書 4.2 節）。
- **`fixprguard` は変えない:** サブコマンド・引数・出力・終了コード・プロトコル番号は変えない（要件書 2.3 節、4.4 節）。`finish` の呼び出しの引数は今と同じで、変わるのは実行の方法と出力の受け取り方だけである。

**設計の際に決めたこと（2026-12-01）:**

- **ハーネスの振る舞いの確かめ方:** Claude Code は本書を書いたセッションで実測した。OpenCode と Antigravity は、このセッションから非対話のモード（`opencode run`・`agy --print`）で起動して実測した（1.2 節）。
  - 理由: 要件書の「前提の確かめ方」は設計の段階での実測を求めている。非対話のモードは、利用者がプロンプトを貼る手間なしに、同じ試験をハーネスごとに並べて実行できる。
  - 限り: 非対話のモードと対話のモードで振る舞いが違いうる。違いが出うる点（ターンの終わり方と Herdr の表示）は 1.2 節に記録する。
  - 採らなかった案: 利用者が各ハーネスの pane で実測する案（2 時間を超える試験の間、pane を占める）。本体のコードと説明文を読んだ結果だけで書く案（AC-10 と H-01 に反する）。
  - 人が選んだ。
  - ADR: なし。本タスクの検証の進め方の選択で、ほかのタスクを縛らない。
- **抽象操作の形:** `harness.md` に 11 番目の操作 `long-run` を足し、`harness-claude.md` と `harness-antigravity.md` に同じ番号と名前の節を、OpenCode Fallback Rules に 11 項を足す（3.2 節〜3.4 節）。
  - 理由: 長いコマンドの契約（実行ごとの出力のディレクトリ、待つ間に何もしないこと、結果の 4 つの種類、任意の上限）は、短いコマンドの `shell-run` と性質が違う。1 つの節に混ぜると、短いコマンドにも長いコマンドの規則が掛かるように読める。
  - 採らなかった案: `shell-run` の説明を広げる案（操作の数は 10 のまま保てるが、上の混同が起きる）。
  - 人が選んだ。
  - ADR: [ADR-0055](../../dev/adr/0055-harness-independent-commands.md) を更新する。決定 1 が列挙する抽象操作に `long-run` を足し、経緯に 1 行足す。手順の正本と抽象操作で書くという決定そのものは変えない。
- **Phase 4.5 の 30 分の上限の置き場所と数え方:** `local-cli-review.md` に任意の入力 **LONG_RUN** を足す。`/fixpr` の Phase 4.5 だけがそれを渡す。上限は、CodeRabbit CLI の 1 回の実行、ビルドチェックの各ターゲット（`make fmt`・`make test`・`make lint` のそれぞれ）、`git commit` の 1 回のそれぞれに 30 分とする（3.3 節）。
  - 理由: 対象のコマンドは共有の手順の中で実行されるので、手順に入力を足さないと外から包めない。GUARD と同じ形の任意の入力にすれば、渡さない呼び出し元（`/runplan`・`/runpr`・タスクの文書のコマンドなど）は今のままで、要件書 2.3 節の範囲に収まる。ターゲットごとに数えるのは、`fixprguard` の `makeTimeout` の数え方（`worktree.go:25`）と同じにするためである。
  - 採らなかった案: ビルドチェックの 3 つをまとめて 30 分とする案（`make test` だけで 30 分近くかかると、`make lint` が上限に掛かる）。`fixpr.md` だけに書く案（手順の中のコマンドを外から包めず、手順の中身を `fixpr.md` に写すことになる）。
  - 人が選んだ。
  - ADR: なし。`/fixpr` の手順の中で閉じる。
- **`chief` が待っている `/fixpr` の pane を待機中と示す危険:** 待ち始めの表示と `docs/dev/guides/chief_guide.md` に注意を書く。`chief` が待っている pane を作業中と示す対応は、別の issue にする。issue は実装の PR を作る前に作り、実装計画に番号を書く（1.2 節の Herdr の記録、5 章）。
  - 理由: `chief` を変えると、範囲が `chief` に広がる（要件書 2.3 節）。注意を書けば、人が送信を選ぶ前に気づける。
  - 採らなかった案: 注意だけ書いて issue を作らない案（危険が追跡されない）。記録だけにする案（人が気づく手がかりがない）。
  - 人が選んだ。
  - ADR: なし。本タスクの範囲の選択である。
- **Phase 4.5 の `git commit` が止められたときの案内:** `/fixpr` の最終報告が、最後に通った `check` の `head` と、その後にこのフェーズで作った commit の数（「少なくとも」）を示す。`git log <head>..HEAD` にその数より多い commit があれば、それは検証されていない commit なので取り消すよう書く。フックのプロセスが終わったことの確かめ方だけは、ガイドの止められた後の確かめ方（0144 が書く箇所）を示す。ガイドは本タスクで変えない（4.2 節、[design_handoff.md](design_handoff.md) H-04）。
  - 理由: 0144 がガイドに書く確かめ方は、`HEAD` を基準値の commit と比べ、最新の commit の件名をラウンドの件名と比べる（0144 の 02_architecture.md の 3.4 節の 5 項）。Phase 4.5 では、ラウンドの commit と修正の commit がすでにあり、`HEAD` が進んでいることが正常なので、この比べ方は当てはまらない。比べる基準になる `head` と commit の数は、Phase 4.5 の「Stops」が今も持っている値なので（`fixpr.md:984-1012`）、新しい仕組みは要らない。
  - 採らなかった案: ガイドに Phase 4.5 用の段落を足す案（ガイドの変更が本タスクに入る）。
  - 人が選んだ。
  - ADR: なし。`/fixpr` の手順の中で閉じる。
- **外から止められた後に commit の有無を比べない:** `long-run` が `finish` について `stopped` か `unknown` を返したとき（AC-07）、`/fixpr` は、今の停止の規則にある `git log -1` と HEAD の比べ方（`fixpr.md:877-880`）を行わない。代わりに、ガイドの確かめ方を案内する（4.1 節）。
  - 理由: 外から止められた後は、残った `git commit` とフックのプロセスがまだ動いていることがある。その間に比べると、「commit はできていない」と報告した直後に commit が現れうる（H-04）。AC-08 も、止まった後に `/fixpr` が自分で片付けないことを求めている。
  - 採らなかった案: 比べたうえで、結果を参考として示す案（参考の値を確かめ方の代わりに使われる危険が残る）。
  - ADR: なし。`/fixpr` の手順の中で閉じる。

### 1.1. 申し送りへの対応

| 項目 | 採った方法 |
|---|---|
| H-01（ハーネスの振る舞いの実測の方法） | 試験ごとに 1 つのセッションを起動し、`date +%s` の開始と終了の記録をコマンド自身にファイルへ書かせた。ハーネスの生の出力（OpenCode と Antigravity は JSON の出来事の列）も保存した。2 時間を超える `sleep 7500` で、バックグラウンドの実行が `finish` の最悪の時間以上止められないことを確かめた。結果と版と方法は 1.2 節に記録する |
| H-02（抽象操作を足すか、`shell-run` を広げるか） | 11 番目の操作 `long-run` を足す（「設計の際に決めたこと」、3.2 節）。ほかのコマンド（`/runplan` の `make test` など）への適用は、本タスクでは行わない（9 章） |
| H-03（出力の受け取り方） | `long-run` は、実行ごとに `mktemp -d` で作業ツリーの外（セッションのスクラッチパッド）に新しいディレクトリを作る。コマンドの行は、標準出力・標準エラー・終了コードをそのディレクトリのファイルに書く。結果はそのディレクトリのファイルからだけ読み、前の実行のファイルを読まない（3.2 節） |
| H-04（止められたことの見分け方と最終報告の文面） | 見分け方は `long-run` の結果の 4 つの種類で宣言する（3.2 節）。ハーネスごとの表示の違いはアダプタが種類に直す（3.4 節）。最終報告の文面の要素は 4 章に定める。ガイドの示す先の節の番号と見出しは、0144 のガイドの変更が `main` に入った後に実装計画で決める。Phase 4.5 の `git commit` は、上の「設計の際に決めたこと」のとおり `/fixpr` の報告で示す。外から止められた後に commit の有無を比べることはしない |
| H-05（呼び出し箇所のガードテストと検証の方法） | `finish` の呼び出しの引数は変えず、`TestFixprguardCallSites`（`cmd/yt2column/fixpr_docs_test.go:255-289`）が確かめる `fixprguard finish ` は Phase 4 に残る。AC-05 は記録した差分の読み取り（`diff`）、AC-10 は本書の記録の読み取り、ほかの手順の文言は PR レビュー（`manual`）で確かめる（7 章） |
| H-06（待つ間の表示と入力、`chief` の見え方） | 待ち始めに、実行中のコマンドと、終わるまで作業ツリーに触れずセッションを終えないことを利用者に示す。待つ間の利用者の入力には、待っていることを答えるだけで、ほかの操作をしない（3.2 節）。Herdr の表示は 1.2 節に記録し、`chief_guide.md` に注意を書き、`chief` の対応は別の issue にする（「設計の際に決めたこと」） |
| H-07（Phase 4.5 の 30 分の上限の掛け方） | `local-cli-review.md` の任意の入力 LONG_RUN で、コマンドごと・ターゲットごとに 30 分を掛ける（3.3 節）。止め方は `long-run` の上限（CAP）で、アダプタがハーネスの停止の手段に対応させる（3.4 節）。`timeout` などのコマンドで包む方法は採らない。macOS には GNU の `timeout` がなく（要件書 4.4 節）、ハーネスごとに手段がそろっているからである |

### 1.2. ハーネスの振る舞いの記録（AC-10）

実測はすべて 2026-12-01 に、macOS（Darwin 25.6.0、arm64）で行った。各試験は、作業ツリーの外のスクラッチパッドで実行した。

| 項目 | Claude Code | OpenCode | Antigravity |
|---|---|---|---|
| 版 | 2.1.333 | v2.4.2 | 1.5.21 |
| 1. 前景の制限時間の既定値と最大値 | 既定 2 分、最大 10 分（Bash ツールの説明）。`sleep 130` は 120 秒でバックグラウンドに移った（C1） | 既定 2 分（O1）。最大値の制限は見つからなかった。`timeout` に 15 分を指定した `sleep 700` は前景のまま終わった（O2） | 前景で待ち続ける実行はない。`run_command` は `WaitMsBeforeAsync`（必須、500〜10000 ms）だけ待ち、終わらなければバックグラウンドの task に移す（A1） |
| 2. バックグラウンド実行と、その制限時間 | `run_in_background` で実行できる。制限時間は掛からない（C2）【PENDING-C2】 | `background: true` で実行できる。`timeout` を省くと制限時間は掛からない（O4）【PENDING-O4】。`timeout` を指定すると、その時間で止める（O3） | `WaitMsBeforeAsync` を過ぎたコマンドは、バックグラウンドの task になる。制限時間は掛からない（A2b）【PENDING-A2b】 |
| 3. 制限時間に達したとき | 前景はバックグラウンドに移す（止めない） | 前景はバックグラウンドに移す（O1）。バックグラウンドは SIGTERM で止める（終了コード 143、O3） | 止める制限時間はない。`NotificationTimeoutSeconds` は「まだ動いている」と知らせるだけで、止めない（本体の説明文） |
| 4. 終わった・止められた・移されたことの知り方 | 終わると、終了コードを添えた task の通知が届く（C1・C2）。移されたときは、ツールの結果がバックグラウンドの task の ID を示す（C1）。止める手段はセッション自身の `TaskStop` だけである | 移されたときは、結果が `Command moved to the background` と `did not finish within its timeout of 120 seconds and was moved to the background` を示す（O1）。終わると `<background-result kind="shell" ... state="completed">` の通知が届く（O1）。制限時間で止められたときも `state="completed"` で、本文に `Command timed out after 20 seconds` と `Exit code: 143 (SIGTERM)` が書かれる（O3） | 移されたときは、結果が `Tool is running as a background task with task id: <ID>` を示す（A4）。状態は `manage_task` の `status`（`RUNNING`・`CANCELED` など）で読める。`manage_task` の `kill` で止めると `CANCELED` になり、`was canceled` のシステムメッセージが届く（A4）。終わったときの通知は A2b で確かめた【PENDING-A2b-notice】 |
| 5. AC-01 と AC-02 のどちらか | AC-01 | AC-01 | AC-01 |

**試験の方法:** どの試験も、コマンドの行そのものが開始と終了の時刻（`date +%s`）をスクラッチパッドのファイルに書く形にした。止められたときは終了の時刻のファイルが書かれないので、ハーネスの表示によらず止められたかが分かる。OpenCode と Antigravity は、このセッションから非対話のモードで試験ごとに 1 つのセッションを起動し、ハーネスの生の出力（`opencode run --format json`・`agy --output-format stream-json` の出来事の列）を保存した。

| 試験 | ハーネス | 実行したもの | 結果 |
|---|---|---|---|
| C1 | Claude Code | 前景・制限時間の指定なしで `sleep 130` | 120 秒でバックグラウンドに移り、130 秒で終了コード `0` の通知が届いた（要件書の背景） |
| C2 | Claude Code | `run_in_background` で `sleep 7500` | 【PENDING-C2-row】 |
| O1 | OpenCode | 前景・`timeout` なしで `sleep 150` | 120 秒でバックグラウンドに移り、150 秒で終わって通知が届いた |
| O2 | OpenCode | 前景・`timeout` 900000 で `sleep 700` | 前景のまま 700 秒で終わり、結果に終了コード `0` が含まれた |
| O3 | OpenCode | `background: true`・`timeout` 20000 で `sleep 60` | 20 秒で SIGTERM で止められ、`state="completed"` の通知に `Command timed out after 20 seconds` と終了コード 143 が書かれた。終了の時刻のファイルは書かれなかった |
| O4 | OpenCode | `background: true`・`timeout` なしで `sleep 7500` | 【PENDING-O4-row】 |
| A1 | Antigravity | `Blocking` を指定した `run_command` | 実行されなかった。エージェントが、`run_command` には `Blocking` の引数がなく、`WaitMsBeforeAsync`（500〜10000）が必須であると答えた |
| A2b | Antigravity | `WaitMsBeforeAsync` 500 で `sleep 7500`、終わりの通知を待つ | 【PENDING-A2b-row】 |
| A4 | Antigravity | `WaitMsBeforeAsync` 500 で `sleep 300`、`manage_task` の `kill` で止める | `kill` の後に状態が `CANCELED` になり、`sleep` のプロセスも消えた。終了の時刻のファイルは書かれなかった |

試験の途中で、端末の操作による SIGINT で非対話のセッションが止まったことがある。そのときの観測は次のとおりで、上の表には入れていない。OpenCode は、セッションが止まると、そのセッションのバックグラウンドのシェルも止めた。Antigravity は、セッションが止まっても、バックグラウンドの task のプロセスが動き続けた。どちらも、待つ間にセッションが止まった場合の振る舞い（5 章の残余リスク）の参考である。

**非対話のモードの限り:** OpenCode の非対話のモードは、バックグラウンドのコマンドが終わるまで待ち（出来事の列に `background_wait` が出る）、通知でエージェントの応答を再開した。Antigravity の非対話のモードも、`waiting for 1 background task(s) to finish` と表示して待った。対話のモードでは、エージェントの応答が終わった後に通知で再開する（Claude Code は C1 で確かめた）。OpenCode と Antigravity の対話のモードでの再開は確かめていない。両者のツールの結果の文言（OpenCode の `If you have nothing else to do, end your response; you will be resumed automatically`）は、対話のモードでも通知で再開することを示している。

**待つ間の Herdr の表示（H-06）:** 【PENDING-HERDR】

### 1.3. 概念モデル

矢印 A → B は「A が B を使う」を表す。緑のノードが本タスクで足すか変えるもの、橙のノードが変えないものである。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    FIXPR["fixpr.md<br>Phase 4・Phase 4.5"]
    LCR["local-cli-review.md<br>（LONG_RUN）"]
    OP["抽象操作 long-run"]
    ADP["アダプタ<br>（Claude Code・Antigravity・OpenCode Fallback Rules）"]
    CMD["長いコマンド<br>（finish・git commit・make・coderabbit）"]
    RUN[("実行ごとのディレクトリ<br>（stdout・stderr・status）")]
    GUARD["fixprguard"]

    FIXPR --> LCR
    FIXPR --> OP
    LCR --> OP
    OP --> ADP
    ADP --> CMD
    CMD --> RUN
    CMD --> GUARD

    class FIXPR,LCR,OP,ADP enhanced
    class CMD,GUARD process
    class RUN data

    subgraph Legend["Legend"]
        L1["本タスクで足すか変えるもの"]
        L2["変えないもの"]
        L3[("作業ツリーの外のファイル")]
    end
    class L1 enhanced
    class L2 process
    class L3 data
```

- **`long-run` の結果:** `finished`（終わり、終了コードを得た）・`stopped`（ハーネスか利用者に外から止められた）・`capped`（呼び出し元が渡した上限を超え、止めた）・`unknown`（終わったが終了コードを得られない）の 4 つである。
- **待つことの範囲:** ハーネスの状態の読み取り、終わった後の実行ごとのディレクトリのファイルの読み取り、利用者への表示だけである（AC-04）。

## 2. システム構成

### 2.1. 全体構成

新しいパッケージやプログラムは足さない。変わるのは、コマンドの定義（`.claude/commands/`）のうち 5 つのファイルと、ガイド 1 つと、ADR 1 つである（3.1 節）。

次の図は、Phase 4 で `finish` を待つ間のやり取りを示す。矢印 A → B は「A が B に要求か通知を送る」を表す。

```mermaid
sequenceDiagram
    participant U as 利用者
    participant S as /fixpr のセッション
    participant H as ハーネス
    participant F as fixprguard finish

    S->>S: 実行ごとのディレクトリを作る（作業ツリーの外）
    S->>H: long-run で finish を起動（呼び出し元の制限時間なし）
    H->>F: 起動（標準出力・標準エラー・終了コードはディレクトリへ）
    S->>U: 実行中であることと、終わるまで作業ツリーに触れないことを示す
    Note over S: 待つ間は読み取りと表示だけ（AC-04）
    U-->>S: （入力があれば）待っていることだけを答える
    F-->>H: 終了
    H-->>S: 終わったことの通知
    S->>S: ディレクトリの status と stdout を読む
    S->>S: 今の規則で JSON と終了コードを読む（AC-05）
```

### 2.2. コンポーネント配置

| 置き場所 | 置くもの |
|---|---|
| `.claude/commands/_lib/harness.md` | `long-run` の契約（ハーネスによらない部分）と、OpenCode Fallback Rules の 11 項 |
| `.claude/commands/_lib/harness-claude.md`・`harness-antigravity.md` | `11. long-run` の節（そのハーネスでの実現） |
| `.claude/commands/fixpr.md` | Phase 4 と Phase 4.5 から `long-run` を使うこと、結果の種類ごとの扱い、最終報告 |
| `.claude/commands/_lib/local-cli-review.md` | 入力 LONG_RUN と、それを渡されたときに `long-run` で実行するコマンド |
| `docs/dev/guides/chief_guide.md` | 待っている `/fixpr` の pane についての注意 |
| `docs/dev/adr/0055-harness-independent-commands.md` | 抽象操作の列挙と経緯 |

## 3. コンポーネント設計

### 3.1. 変更するファイルと責務

| ファイル | 変更 | 関係する要件 |
|---|---|---|
| `.claude/commands/_lib/harness.md` | 「Abstract Operation Catalog」に 11 番目の `long-run` を足し、その契約（3.2 節）を書く。「10」と書いた箇所（9・38・75 行目）を「11」にする。OpenCode Fallback Rules に 11 項を足す | AC-01〜AC-04、AC-06、AC-12、4.5 節 |
| `.claude/commands/_lib/harness-claude.md` | `## 11. long-run` を足す。説明（2・7 行目）の「10」を「11」にする | 同上 |
| `.claude/commands/_lib/harness-antigravity.md` | `## 11. long-run` を足す。説明（2・7 行目）の「10」を「11」にする | 同上 |
| `.claude/commands/fixpr.md` | Phase 4 の 1 項で `finish` を `long-run`（上限なし）で実行し、結果の種類で分岐する（4.1 節）。Phase 4.5 の 2 項で LONG_RUN を渡し、4 項の README の同期の commit を `long-run`（30 分）で実行する。「Stops」と最終報告に、上限を超えたコマンドと止められたコマンドの扱いを足す（4.2 節）。Final report の 1 項に停止の名前を足す | AC-01〜AC-09、AC-12〜AC-14 |
| `.claude/commands/_lib/local-cli-review.md` | 入力 LONG_RUN を足す。渡されたとき、step 2 の CodeRabbit CLI、step 5 のビルドチェックの各ターゲットと修正の commit、step 7 の記録の commit を `long-run`（30 分）で実行し、`capped`・`stopped`・`unknown` を手順の停止として返す（3.3 節） | AC-12〜AC-14 |
| `docs/dev/guides/chief_guide.md` | 待っている `/fixpr` の pane を待機中と示すことがあり、送信を選ぶと待っている会話が消えることを書く（5 章） | 4.2 節、H-06 |
| `docs/dev/adr/0055-harness-independent-commands.md` | 決定 1 の抽象操作の列挙に「長いコマンドの実行」を足し、経緯に 1 行足す | H-02 |

`.agents/skills/fixpr/SKILL.md` は、コマンドの定義とアダプタを指すだけなので変えない。`fixprguard` と、その利用ガイド `fixprguard_guide.md` も変えない。

### 3.2. `long-run` の契約

`harness.md` に、ハーネスによらない契約として次を書く。

**入力:**

| 入力 | 値 |
|---|---|
| COMMAND | 実行するコマンドの行。呼び出し元が書いたとおりで、引数を変えない |
| CAP | `none`、または上限の時間。Phase 4 の `finish` は `none`、Phase 4.5 の対象は 30 分 |

**結果:** 次の 4 つの種類のどれか 1 つと、種類に応じた値を返す。

| 種類 | 意味 | 値 |
|---|---|---|
| `finished` | コマンドが終わり、終了コードを得た | 終了コード、標準出力のファイル、標準エラーのファイル |
| `stopped` | コマンドが、上限より前に外から止められた（ハーネスの制限時間、利用者の操作など）。終わったと示されたのに status のファイルがない場合も含む | ハーネスが示した停止の理由（あれば） |
| `capped` | CAP を超え、`long-run` がコマンドを止めた（ハーネスが CAP の制限時間で止めた場合を含む） | 超えた上限 |
| `unknown` | ハーネスが終わったと示し、status のファイルはあるが、終了コードとして読めない | なし |

**規則:**

1. **実行ごとのディレクトリ:** 起動の前に、作業ツリーの外（`scratchpad` 操作の場所）に `mktemp -d` で新しいディレクトリを作る。前の実行のディレクトリを使わない。コマンドの行は、標準出力・標準エラー・終了コードを、そのディレクトリの 3 つのファイル（`stdout`・`stderr`・`status`）に書く。終了コードは、コマンドの後に同じ行で `status` に書く。結果はこのディレクトリのファイルからだけ読む（要件書 4.2 節、H-03）。
2. **呼び出し元の制限時間なしで起動する:** ハーネスの、制限時間を掛けない実行の方法で起動する（AC-01）。そのような方法がないハーネスでは、そのハーネスで使える最も長い制限時間で起動する（AC-02）。具体的な方法はアダプタに書く。
3. **二重に起動しない:** 同じ COMMAND を、前の起動が終わったことを確かめる前に起動し直さない。ハーネスのサンドボックスに拒まれて起動し直す場合（Antigravity の「Sandbox Elevation Rules」）も、最初の起動が終わったことを確かめてからにする（要件書 4.3 節）。
4. **移されても待つ:** ハーネスが「バックグラウンドに移した」と示しても、それは終わりではない。終わりの通知を待つ（AC-03）。
5. **待つ間にすること:** ハーネスの状態の読み取り（終わったかどうか）と、利用者への表示だけをする。作業ツリー・git の状態・GitHub を変える操作をせず、呼び出し元の手順の次に進まない（AC-04、AC-12）。待ち始めに、実行中のコマンドと、終わるまで作業ツリーに触れずセッションを終えないことを利用者に示す（H-06）。
6. **待つ間の利用者の入力:** 待っていることと、実行中のコマンドを答えるだけで、ほかの操作をしない。利用者がはっきりコマンドを止めるよう求めたときだけ、ハーネスの停止の手段で止め、`stopped` を返す（要件書 4.2 節の残余リスク。利用者の判断で止めた場合も、AC-07 の案内が出る）。
7. **自分の上限は CAP だけ:** CAP が `none` のとき、`long-run` は自分で上限を持たず、終わるか外から止められるまで待つ（AC-06）。CAP があるときは、超えたらコマンドを止めて `capped` を返す（AC-13）。
8. **種類の決め方:** ハーネスが止めたと示したか（制限時間・強制終了の表示）、CAP を超えたか、status のファイルがあり整数として読めるかで決める。status のファイルの終了コードが 143 などのシグナルによる値でも、種類は `finished` で、その値の扱いは呼び出し元が決める（`finish` なら AC-07 の 4 つ目の条件）。

**ハーネスの通知に頼らない理由:** OpenCode は、制限時間で止めたコマンドも `state="completed"` の通知で知らせる（1.2 節）。通知の状態だけで分けると、止められた `finish` を終わったものと読み違える。コマンドの行が自分で書く `status` のファイルは、シェルごと止められれば書かれず、コマンドだけが止められればシグナルの終了コードになるので、どのハーネスでも同じ規則で読める。

### 3.3. `local-cli-review.md` の入力 LONG_RUN

GUARD と同じ形の任意の入力として、次を足す。

- **LONG_RUN**（任意）— 値は上限の時間（`/fixpr` は 30 分）。渡されたとき、次のコマンドを、それぞれ CAP をその値とする `long-run` で 1 つずつ実行する。
  - step 2 の CodeRabbit CLI の 1 回の実行。
  - step 5 のビルドチェック。`_context.md` の「Build checks」の 3 つのターゲットを、1 つずつ別の `long-run` で実行する。
  - step 5 の修正の `git commit` と、step 7 の記録の `git commit`。
- `long-run` が `capped`・`stopped`・`unknown` を返したら、この手順と呼び出し元を止める。どのコマンドで、どの種類だったかを SUMMARY に書く。ビルドチェックで止まったときは、そのターゲットの名前も書く。`git commit` で止まったときは、その commit を「少なくとも」と数える（呼び出し元の数え方。`fixpr.md:944-946`）。
- `finished` のときは、今の規則で終了コードと出力を読む（step 2 の成功の 3 条件、ビルドチェックの成否、commit の成否）。CodeRabbit CLI の出力は、今の `> "<scratchpad>/coderabbit-<BASE>.txt"` の代わりに、実行ごとのディレクトリの `stdout` から読む。
- GUARD と LONG_RUN はともに渡されうる。GUARD を実行してから git を実行するまでの規則（step 5 の「between that last GUARD and the commit, run no git but the staging and the commit」）は変えない。`long-run` で待つことは git の実行ではないからである。
- 渡さない呼び出し元には、今の手順がそのまま当てはまる。

`fixpr.md` の Phase 4.5 は、2 項で LONG_RUN = 30 分を渡す。4 項の README の同期の commit は `fixpr.md` 自身が実行するので、同じく CAP 30 分の `long-run` で実行する。

### 3.4. 各ハーネスでの実現

アダプタの `11. long-run` には、1.2 節の実測に基づいて次を書く。

| 契約の部分 | Claude Code（`harness-claude.md`） | OpenCode（Fallback Rules） | Antigravity（`harness-antigravity.md`） |
|---|---|---|---|
| 起動（規則 2） | `Bash` を `run_in_background` で起動する | シェルのツールを `background: true` で起動する。CAP が `none` なら `timeout` を渡さない | `run_command` を `WaitMsBeforeAsync` 500 で起動する |
| 終わりの知り方 | task の終わりの通知を待つ。通知までは応答を終えてよい | `<background-result kind="shell">` の通知を待つ。通知までは応答を終えてよい | task の終わりの通知を待つ。状態は `manage_task` の `status` で読める（読み取りだけ） |
| 止められたことの知り方（規則 8） | 通知が終わりを示し、`status` のファイルがない | 通知の本文が `Command timed out` を示すか、`status` のファイルがない | `status` が `CANCELED` か、`status` のファイルがない |
| CAP の掛け方（規則 7） | `timer-wait`（操作 9）で CAP の秒数のタイマーを並べて起動する。タイマーが先に終わったら、コマンドを `TaskStop` で止め、`capped` とする。どちらで終わってもタイマーを止める | `timeout` に CAP のミリ秒を渡す。ハーネスが CAP で止め、通知の本文が `Command timed out` を示したら `capped` とする | `timer-wait`（`schedule`）で CAP の秒数のタイマーを起動する。タイマーが先に終わったら、`manage_task` の `kill` で止め、`capped` とする |
| 利用者の求めで止める（規則 6） | `TaskStop` | シェルのツールの停止の手段（なければ止めずに待ち、そのことを答える） | `manage_task` の `kill` |
| 当たる AC | AC-01 | AC-01 | AC-01 |

- **OpenCode の利用者の求めで止める手段:** OpenCode のバックグラウンドのシェルをエージェントから止めるツールは、本タスクでは確かめていない。見つからないときは、止めずに待ち続けることを答える。利用者は、OpenCode の画面の操作でセッションを止められる（そのときは、上の観測のとおりシェルも止まる）。
- **Antigravity の終了コードを `status` に書くこと:** `run_command` のコマンドの行に、`; echo $? > <dir>/status` のように終了コードを書く部分が付く。Antigravity の「Sandbox Elevation Rules」の規則 3 は、昇格したコマンドに「編集・ビルド・テスト」を `&&` や `;` でつなぐことを禁じている。終了コードを実行ごとのディレクトリに書くことはそのどれでもないので、アダプタの `11. long-run` にその旨を書く。
- **Claude Code の `TaskStop`:** `TaskStop` は遅延読み込みのツールなので、`timer-wait` と同じく、最初に使う前に `ToolSearch` で読み込む（`harness-claude.md:126-128`）。
- **AC-11:** 3 つのハーネスとも AC-01 に当たるので、AC-02 に当たるハーネスはない。AC-11 が求める記述は要らない。ハーネスの版が変わって AC-02 に当たるようになったときは、9 章のとおり試験をやり直し、AC-11 の記述を足す。

### 3.5. 既存のテストとの関係

- `TestFixprguardCallSites`（`cmd/yt2column/fixpr_docs_test.go:255-289`）は、Phase 4 に `fixprguard finish ` が、Phase 4.5 に `fixprguard check `・`fixprguard push-review ` があることを確かめる。本設計は呼び出しの引数を変えず、出力の振り分け（`> <dir>/stdout` など）を後ろに足すだけなので、そのまま通る。
- `local-cli-review.md` の GUARD の配線を確かめるテスト（`fixpr_docs_test.go:875-895`）は、入力の一覧に `**GUARD**` があることと、steps 1・5・6・7 が GUARD を実行することを確かめる。LONG_RUN を足しても GUARD の文は変えないので、そのまま通る。
- `cmd/yt2column/skills_docs_test.go:199-245` は、Antigravity のスキルの入口が `harness.md` と `harness-antigravity.md` を指すことを確かめる。ファイルの名前は変えないので、そのまま通る。
- 抽象操作の数（10）を確かめるテストはない（`*_test.go` を `harness.md`・`Abstract Operation` で検索して確かめた。当たるのは `skills_docs_test.go` のパスの参照だけである）。

## 4. エラーハンドリング設計

新しいエラー型や停止の種類は足さない。`long-run` の結果の種類ごとに、`/fixpr` の扱いを定める。

### 4.1. Phase 4（`finish`）

| `long-run` の結果 | 状態 | `/fixpr` の扱い |
|---|---|---|
| `finished`、終了コード `0`・`1`・`2`、`0`・`1` なら `stdout` が JSON | 終わった | 今の規則で読む（`fixpr.md:862-917`。AC-05） |
| `finished`、終了コード `0` か `1` で、`stdout` が JSON として読めない | 結果を得られない | AC-07 で止まる |
| `finished`、終了コードが `0`・`1`・`2` のどれでもない（シグナルを含む） | 外から止められたか異常 | AC-07 で止まる |
| `stopped` | 外から止められた | AC-07 で止まる |
| `unknown` | 終了コードを得られない | AC-07 で止まる |
| `capped` | — | 起きない（`finish` は CAP `none`） |

**AC-07 の停止:** push・Phase 4.5・5・6 を実行しない。`git log -1` と HEAD の比べ方（`fixpr.md:877-880`）も、stage の取り消しや `git reset` も行わない（AC-08、「設計の際に決めたこと」）。作業ツリーと git の状態をそのまま残す。

**最終報告（日本語）の要素:**

1. 停止の名前（Final report の 1 項に足す）: 「`finish` が外から止められたか、その結果を得られなかった」。種類（`stopped`・`unknown`、または読めなかった出力・終了コード）を添える。
2. `git commit` とフックのプロセスが残っている可能性があり、それらが後から commit を作りうること。
3. 次に `/fixpr` を実行する前に、ガイドの止められた後の確かめ方と片付け方に従って確かめ、片付けること。報告は、その箇所の節の番号と見出しを示す。節の番号と見出しは、0144 のガイドの変更（0144 の 02_architecture.md の 3.4 節。`finish` の節の 5 項と、8 章の表の `git-failed` の行）が `main` に入った後に実装計画で決める（要件書の「0144 との順序」）。
4. 基準値（`baseline`）の commit。利用者が確かめ方で比べるのに使う。

`/runpr` から呼ばれたときは、`/runpr` が今の規則（`.claude/commands/runpr.md:572-576`）で、`/fixpr` が止まったものとして止まる（AC-09）。`runpr.md` は変えない。

### 4.2. Phase 4.5（`git commit`・ビルドチェック・CodeRabbit CLI）

| `long-run` の結果 | `/fixpr` の扱い |
|---|---|
| `finished` | 今の規則（`fixpr.md:919-1012`、`local-cli-review.md`）で読む（AC-12） |
| `capped` | そのコマンドで Phase 4.5 の「Stops」の規則で止まる（AC-13）。その後の git・Phase 5・6 を実行しない |
| `stopped`・`unknown` | 同じく「Stops」の規則で止まる（AC-14） |

**最終報告の要素（「Stops」の報告に足す）:**

1. 停止の名前: 「Phase 4.5 のコマンドが 30 分を超えた」（`capped`）、または「Phase 4.5 のコマンドが外から止められたか、その結果を得られなかった」（`stopped`・`unknown`）。どのコマンドか（CodeRabbit CLI、ビルドチェックのどのターゲット、どの `git commit`）を示す。
2. 止まったのが `git commit` のとき:
   - その commit を「少なくとも」として数え、今の「Unpushed commits of this phase」の値に入れる（`fixpr.md:987-989`）。
   - 最後に通った `check` の `head` と、その後にこのフェーズで作った commit の数（「少なくとも」）を示す。
   - フックのプロセスが残っている可能性があることと、次に `/fixpr` を実行する前に、それらが終わったことを確かめること。確かめ方は、ガイドの止められた後の確かめ方（4.1 節の 3 項と同じ箇所）のうち、プロセスの確かめ方を示す。
   - プロセスが終わった後に `git log <head>..HEAD` を見て、示した数より多い commit があれば、それは検証されていない commit なので取り消すこと。
3. 最初の `check` より前に止まることはない（`long-run` を使うのは `check` の後である）。

**外から止められた `git commit` を数え直さない理由:** commit の数を `/fixpr` が止まった後に git で数え直すと、今の「Stops」の「Report without running git」（`fixpr.md:984-986`）に反する。hooks や config が書き換えられているかもしれない状態で git を実行しないためで、本設計もこれに従う。

## 5. セキュリティ考慮事項

- **`docs/dev/security.md` の適用:** N/A（要件書 4.2 節）。
- **新しい信頼の境界:** なし。`/fixpr` が読む `finish` の出力と終了コードは今と同じで、読む規則も変えない（AC-05）。実行ごとのディレクトリのファイルは、そのセッションが作り、そのコマンドの行だけが書く。
- **開発ツールのガード（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）の維持:**
  - `finish` を待つ間、セッションは作業ツリーと git の状態を変えない（3.2 節の規則 5）。`finish` の、作業ツリーと判定した集合の一致の確認（`fixprguard_guide.md` の 7.1 節の表）の前提を保つ。
  - 実行ごとのディレクトリは作業ツリーの外に置く（`fixpr.md:110-115` の、ツールのために書くファイルの規則と同じ）。作業ツリーの中に置くと、`finish` の照合が `judged-set-changed` で止まる。
  - 前の実行のファイルを読まない（3.2 節の規則 1）。止められた `finish` の結果を、前の実行が残した成功の出力と読み違えることを防ぐ。
  - push は今までどおり `fixprguard push` と `push-review` だけで行う。
  - Antigravity では、`finish` はネットワークを使わないので、サンドボックスの中で実行する。CodeRabbit CLI はネットワークを使うので、今までどおり単独のコマンドとして昇格する。終了コードを `status` に書くことは、アダプタの規則 3 が禁じる「編集・ビルド・テストの連結」に当たらない（3.4 節）。
- **残余リスク:**
  - 待つ間にエージェントの応答が終わると、利用者がセッションを終えたり会話を消したり（`/clear` など）しうる。そのとき、コマンドが止められるか、結果を受け取る側がなくなり、`/fixpr` は AC-07 の案内を出せない。待ち始めの表示で知らせる（3.2 節の規則 5）が、防ぎきれない。
  - `chief` は、待っている pane を待機中と示しうる（1.2 節の Herdr の記録）。人が送信を選ぶと、`chief` は送る前に `/clear` と `/model` を送り（0143 の AC-19）、待っている会話が消える。`chief_guide.md` に注意を書き、`chief` の対応は別の issue で扱う。
  - Phase 4.5 で `capped` のときに止めるのは、ハーネスの停止の手段が止めるプロセスだけである。`git commit` のフックが起動した子孫のプロセスは残りうる。最終報告で知らせる（4.2 節）。
  - ハーネスが止めたことを示さず、かつ status のファイルが書かれた場合（コマンドだけが止められ、シェルが残った場合）、終了コードはシグナルの値になる。`finish` では AC-07 の 4 つ目の条件で止まる。Phase 4.5 のコマンドでは失敗として今の規則で止まる。
  - 脅威の構成は変わらないので、脅威モデルの図は省く。

## 6. 処理フロー詳細

Phase 4 の `finish` の実行から、push に進むか止まるかまでを示す。矢印 A → B は「A の次に B を行う」を表し、分岐のラベルは前の処理の結果である。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    START(["Phase 4 の 1 項"]) --> RUN["long-run で finish を実行<br>（CAP なし）"]
    RUN --> WAIT["終わるまで待つ<br>（読み取りと表示だけ）"]
    WAIT --> KIND{"結果の種類"}
    KIND -->|"stopped・unknown"| STOP07["AC-07 で止まる<br>（比べない・片付けない）"]
    KIND -->|"finished"| CODE{"終了コード"}
    CODE -->|"0・1・2 以外"| STOP07
    CODE -->|"0・1 で JSON が読めない"| STOP07
    CODE -->|"0・1・2"| READ["今の規則で読む<br>（AC-05）"]
    READ --> NEXT(["push、または今の停止"])
    STOP07 --> REPORT(["最終報告<br>（ガイドへの案内）"])

    class RUN,WAIT,KIND,STOP07 enhanced
    class CODE,READ,NEXT,REPORT process

    subgraph Legend["Legend"]
        L1["本タスクで足す処理"]
        L2["今の処理"]
    end
    class L1 enhanced
    class L2 process
```

Phase 4.5 は、対象のコマンドのそれぞれで同じ形になる。違いは、CAP が 30 分であることと、`capped`・`stopped`・`unknown` が「Stops」の規則につながることだけなので、図は省く。

## 7. テスト戦略

### 7.1. ユニットテスト戦略

Go のコードを変えないので、新しいユニットテストはない。既存の文書テスト（3.5 節）がそのまま通ることを `make test` で確かめる。

文書テストは足さない。`CLAUDE.md` の「Testing Strategy」は、`fixprguard` の呼び出し箇所を例外として文書テストの対象にしているが、本設計は呼び出しの形を変えず、既存の `TestFixprguardCallSites` が確かめ続ける。`long-run` と LONG_RUN の文言は、文の意味を確かめることになるので文書テストにしない。

### 7.2. 統合テスト戦略

実装の後、Claude Code で `/fixpr` を 1 回実行し、Phase 4 の `finish` がバックグラウンドで実行され、終わりの通知の後に push に進むことを確かめる（`manual`）。テスト用の PR の用意は実装計画で決める。

### 7.3. セキュリティテスト戦略

実行ごとのディレクトリが作業ツリーの外にあることと、前の実行のファイルを読まないことは、手順の文言を PR レビューで読んで確かめる（`manual`）。

### 7.4. 検証の対応

| AC | 確かめ方 |
|---|---|
| AC-01・AC-02 | 1.2 節の記録と、アダプタの `long-run` の節を読む（`manual`） |
| AC-03・AC-04・AC-06 | `harness.md` の `long-run` の規則 4〜7 を読む（`manual`） |
| AC-05 | `fixpr.md` の Phase 4 のうち `finish` の出力を読んだ後の手順の差分を記録して読む（`diff`、記録した差分の読み取り。比べるパスは `.claude/commands/fixpr.md`） |
| AC-07・AC-08・AC-09 | `fixpr.md` の Phase 4 の停止と最終報告を読む（`manual`） |
| AC-10 | 本書の 1.2 節を読む（`manual`） |
| AC-11 | 1.2 節で AC-02 に当たるハーネスがあれば、その記述を読む（`manual`） |
| AC-12・AC-13・AC-14 | `local-cli-review.md` の LONG_RUN と、`fixpr.md` の Phase 4.5 を読む（`manual`） |
| 要件書 4.1 節 | 手順が足す遅れが終わりの通知までだけであることを読む（`manual`） |

## 8. 実装優先順位

本タスクの実装は、0144 がガイドに止められた後の確かめ方と片付け方を足し、それが `main` に入った後に行う（要件書 5 章）。実装は 1 つの PR とする。変更は文書だけで、互いに参照し合うからである。

1. `chief` の対応の issue を作る（「設計の際に決めたこと」）。
2. `harness.md` に `long-run` の契約と OpenCode Fallback Rules の 11 項を足し、`harness-claude.md`・`harness-antigravity.md` に `11. long-run` を足す。
3. `local-cli-review.md` に LONG_RUN を足す。
4. `fixpr.md` の Phase 4・Phase 4.5・Final report を変える。ガイドの示す先の節を、0144 が足した見出しで書く。
5. `chief_guide.md` に注意を書き、ADR-0055 を更新する（ADR は本 PR で更新済み）。
6. AC-05 の差分を記録し、Claude Code で `/fixpr` を 1 回実行して確かめる。

## 9. 将来の拡張性

- `long-run` は、`/fixpr` 以外のコマンド（`/runplan` の `make test`、`/mergemain` の `make ext-install` など）も使える契約にしてある。適用は、必要が生じたタスクで行う（YAGNI、要件書 2.3 節）。
- `chief` が待っている pane を作業中と示す対応は、別の issue で扱う。[#930](https://github.com/isseis/yt2column/issues/930) の統括エージェントと型付きの報告の仕組みでも扱いうる。
- ハーネスの版が上がって振る舞いが変わったときは、1.2 節と同じ試験をやり直し、アダプタの `long-run` を直す。

## 変更履歴
