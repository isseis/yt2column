# アーキテクチャ設計書：/fixpr の長いコマンドを呼び出し元の制限時間に止められない形で実行する

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-01 |
| Review date | 2026-12-02 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-004 を実現する設計を定める。対象は、`/fixpr` が実行する次の長いコマンドである。

- Phase 4 の `fixprguard finish`。
- Phase 4.5 の `git commit`。
- Phase 4.5 のビルドチェック（`make fmt`・`make test`・`make lint`）。
- Phase 4.5 の CodeRabbit CLI（`coderabbit review`）。

本書は、これらを、どのハーネスでも呼び出し元の制限時間に止められない形で実行し、終わるのを待ってから結果を読むようにする。そのために、ハーネスの抽象操作に 11 番目の操作 **`long-run`**（長いコマンドの実行）を足し、各ハーネスでの実現をアダプタに書く。

本書の「AC-NN」は要件書の受け入れ基準を、「H-NN」は [design_handoff.md](design_handoff.md) の申し送りの項目を指す。本書の行番号は、コミット `bc0da671`（`origin/main`）で確かめた。

**現状の仕組み:**

- **ハーネスの抽象操作:** コマンドの定義は、ハーネスに固有のツールを直接呼ばず、`.claude/commands/_lib/harness.md` の 10 の抽象操作で書く（[ADR-0055](../../dev/adr/0055-harness-independent-commands.md)）。シェルの実行は `shell-run`（操作 4）である。Claude Code のアダプタは、`shell-run` を `Bash` に対応させ、制限時間の扱いは書いていない（`.claude/commands/_lib/harness-claude.md:35-48`）。Antigravity のアダプタも、`shell-run` を `run_command` に対応させ、制限時間と非同期の扱いは書いていない（`.claude/commands/_lib/harness-antigravity.md:38-92`）。`timer-wait`（操作 9）は 30 分のタイマーで、Claude Code ではバックグラウンドの `sleep`（`harness-claude.md:122-128`）、Antigravity では `schedule`（`harness-antigravity.md:335-339`）を使う。
- **Phase 4:** `/fixpr` のセッションが `fixprguard finish` を 1 回実行する（`.claude/commands/fixpr.md:860-861`）。実行の方法（前景かバックグラウンドか、制限時間）は書かれていない。`finish` は標準出力に JSON を 1 つ書き、終了コード `0`・`1`・`2` で結果を示す（`fixpr.md:72-78`）。止まったときは、`git log -1` の件名と HEAD を基準値の commit と比べて、commit ができたかを見分ける（`fixpr.md:877-880`）。
- **Phase 4.5:** `/fixpr` のセッションが、ローカルの CLI のレビューの手順（`.claude/commands/_lib/local-cli-review.md`）を GUARD と ROOT を渡して実行する（`fixpr.md:948-955`）。手順の中で、CodeRabbit CLI（`local-cli-review.md:120-121`）、ビルドチェックと修正の commit（`local-cli-review.md:151`）、記録の commit（`local-cli-review.md:223-235`）を実行する。README の同期の commit は `fixpr.md` 自身が実行する（`fixpr.md:961-966`）。どれも制限時間は書かれていない。時間切れかシグナルで終わった `git commit` は、commit の数を「少なくとも」と数える（`fixpr.md:944-946`）。CodeRabbit CLI の失敗は、その試みを `none` と記録して手順を続ける（`local-cli-review.md:132-139`）。
- **`fixprguard` の内部の制限時間と子のプロセス:** `make` の各ターゲットは 30 分（`internal/fixprguard/worktree.go:25`）、`git` の呼び出しは 2 分（`internal/fixprguard/gitstate.go:26`）で、0144 の後は `finish` の `git commit` だけが 30 分である（[0144 の 02_architecture.md](../0144_fixprguard_commit_timeout/02_architecture.md) の 1 章）。そのため、`finish` は外から止められなければいずれ自分で終わる。`fixprguard` は `make` と `git` を、プロセスグループを分けずに起動する（`cmd/fixprguard/main.go:207-210` の runner は `ProcessGroup` を指定しないので、`internal/cmdrunner/runner.go` の `runDirect` で起動する）。そのため、`finish` を外から止めたときにそれらも止まるかは、ハーネスが `finish` のプロセスだけを止めるか、プロセスグループごと止めるかによる。これは測っていない。

**設計原則:**

- **止められない実行は 1 つの操作に閉じる:** バックグラウンドでの実行、終わりの知り方、出力の受け取り方、上限の掛け方は、抽象操作 `long-run` の契約とアダプタの実現に閉じる。`fixpr.md` と `local-cli-review.md` は、今と同じコマンドの行に「`long-run` で実行する」と添えるだけにし、ハーネスに固有の語も出力の振り分けも含めない（要件書 4.5 節）。
- **結果はハーネスによらない形で受け取る:** 標準出力・標準エラー・終了コードは、`long-run` が実行ごとに作る作業ツリーの外のディレクトリのファイル（`stdout`・`stderr`・`status`。3.2 節の規則 1）に書かせる。結果の種類は、そのファイルと、セッション自身が止めたかどうかで決める。ハーネスの表示は「止めた」という止まる側の表示だけを使い、「終わった」という通知の状態には頼らない（3.2 節）。
- **判断を外に出さない:** `long-run` の結果は、宣言した 3 つの種類（`finished`・`capped`・`interrupted`）のどれかで返す。呼び出し元は種類で分岐し、ハーネスの表示の文言を読み直さない（`CLAUDE.md` の「Declare, don't infer」）。
- **待つ間は何も変えない:** `long-run` が終わるまで、セッションは作業ツリー・git の状態・GitHub を変えず、手順の次に進まず、コマンドを止めない（AC-04、AC-06、AC-12）。`fixprguard` に頼る経路（Phase 4 の `finish`、Phase 4.5 の GUARD）は、セッションがその間に作業ツリーを変えないことを前提にしているからである（要件書 4.2 節）。
- **`fixprguard` は変えない:** サブコマンド・引数・出力・終了コード・プロトコル番号は変えない（要件書 2.3 節、4.4 節）。`finish` の呼び出しの行は今と同じで、変わるのは実行の方法と出力の受け取り方だけである。

**設計の際に決めたこと（2026-12-01）:**

- **ハーネスの振る舞いの確かめ方:** Claude Code は本書を書いたセッションで実測した。OpenCode と Antigravity は、このセッションから非対話のモード（`opencode run`・`agy --print`）で起動して実測した（1.2 節）。対話のモードで通知によって応答が再開することは、実装の前に確かめる（8 章）。
  - 理由: 要件書の「前提の確かめ方」は設計の段階での実測を求めている。非対話のモードは、同じ試験をハーネスごとに並べて実行できる。
  - 限界: 非対話のモードと対話のモードで振る舞いが違いうる。違いが出うる点は 1.2 節に書く。
  - 採らなかった案: 利用者が各ハーネスの pane で実測する案（2 時間を超える試験の間、pane を占める）。本体のコードと説明文を読んだ結果だけで書く案（AC-10 と H-01 に反する）。
  - 人が選んだ。
  - ADR: なし。本タスクの検証の進め方の選択で、ほかのタスクを縛らない。
- **抽象操作の形:** `harness.md` に 11 番目の操作 `long-run` を足し、`harness-claude.md` と `harness-antigravity.md` に同じ番号と名前の節を、OpenCode Fallback Rules に 11 項を足す（3.2 節〜3.4 節）。
  - 理由: 長いコマンドの契約（実行ごとの出力のディレクトリ、待つ間に何もしないこと、結果の 3 つの種類、任意の上限）は、短いコマンドの `shell-run` と性質が違う。1 つの節に混ぜると、短いコマンドにも長いコマンドの規則が掛かるように読める。
  - 採らなかった案: `shell-run` の説明を広げる案（操作の数は 10 のまま保てるが、上の混同が起きる）。
  - 人が選んだ。
  - ADR: [ADR-0055](../../dev/adr/0055-harness-independent-commands.md) を更新する。決めることと選択肢に「長いコマンドの実行を `shell-run` に含めるか、別の操作にするか」を、決定に「4. 長いコマンドの実行を別の抽象操作にする」を、採らなかった案に `shell-run` を広げる案を足し、経緯に 1 行足す。決定 4 には、Antigravity で `long-run` が足す部分を決定 3 の「昇格したコマンドに連結しない」と「前方一致で承認しやすい形を保つ」の両方の例外とすることと、外部の worktree では `long-run` のコマンドをすべて、作業ツリーの中に `.git` があるときは CodeRabbit CLI だけを、最初から昇格すること（3.4 節）も書く。
- **Phase 4.5 の 30 分の上限の置き場所と数え方:** `local-cli-review.md` に任意の入力 **LONG_RUN_CAP** を足す。値は `long-run` に渡す上限（CAP。コマンドを止める時間で、`none` か 30 分。3.2 節で定義）である。`/fixpr` の Phase 4.5 だけがそれを渡す。上限は、CodeRabbit CLI の 1 回の実行、ビルドチェックの各ターゲット（`make fmt`・`make test`・`make lint` のそれぞれ）、`git commit` の 1 回のそれぞれに 30 分とする（3.3 節）。
  - 理由: 対象のコマンドは共有の手順の中で実行されるので、手順に入力を足さないと外から包めない。GUARD と同じ形の任意の入力にすれば、渡さない呼び出し元（`/runplan`・`/runpr`・タスクの文書のコマンドなど）は今のままで、要件書 2.3 節の範囲に収まる。ターゲットごとに数えるのは、`fixprguard` の `makeTimeout` の数え方（`worktree.go:25`）と同じにするためである。
  - 採らなかった案: ビルドチェックの 3 つをまとめて 30 分とする案（`make test` だけで 30 分近くかかると、`make lint` が上限に掛かる）。`fixpr.md` だけに書く案（手順の中のコマンドを外から包めず、手順の中身を `fixpr.md` に写すことになる）。
  - 人が選んだ。
  - ADR: なし。`/fixpr` の手順の中で閉じる。
- **`chief` が待っている `/fixpr` の pane を待機中と示す危険:** 待ち始めの表示と `docs/dev/guides/chief_guide.md` に注意を書く。待っている pane を `chief` が作業中と示し、人が選ぶ送信も自動の送信（コンフリクトの `/mergemain`）もしないようにする対応は、別の issue にする。issue は実装の PR を作る前に作り、実装計画に番号を書く（1.2 節の Herdr の記録、5 章）。
  - 理由: `chief` を変えると、範囲が `chief` に広がる（要件書 2.3 節）。注意を書けば、人が送信を選ぶ前に気づける。
  - 採らなかった案: 注意だけ書いて issue を作らない案（危険が追跡されない）。記録だけにする案（人が気づく手がかりがない）。
  - 人が選んだ。
  - ADR: なし。本タスクの範囲の選択である。
- **Phase 4.5 の `git commit` が止められたときの案内:** `/fixpr` の最終報告が、最後に通った `check` の `head` と、その後にこのフェーズで成功した `git commit` の数を「少なくとも」を添えて示す。止められた `git commit` はこの数に入れない（`fixpr.md:942-946` の数え方のとおり）。`git log <head>..HEAD` にその数より多い commit があれば、それは止められた `git commit` かフックが作った、検証されていない commit なので確かめて取り消すよう書く。プロセスが終わったことの確かめ方だけは、ガイドの止められた後の確かめ方（0144 が書く箇所）を示す。ガイドは本タスクで変えない（4.2 節、[design_handoff.md](design_handoff.md) H-04）。
  - 理由: 0144 がガイドに書く確かめ方は、`HEAD` を基準値の commit と比べ、最新の commit の件名をラウンドの件名と比べる（0144 の 02_architecture.md の 3.4 節の 5 項）。Phase 4.5 では、ラウンドの commit と修正の commit がすでにあり、`HEAD` が進んでいることが正常なので、この比べ方は当てはまらない。比べる基準になる `head` と commit の数は、Phase 4.5 の「Stops」が今も持っている値なので（`fixpr.md:984-1012`）、新しい仕組みは要らない。
  - 採らなかった案: ガイドに Phase 4.5 用の段落を足す案（ガイドの変更が本タスクに入る）。
  - 人が選んだ。
  - ADR: なし。`/fixpr` の手順の中で閉じる。
- **`interrupted` の後に commit の有無を比べない:** `long-run` が `finish` について `interrupted` を返したとき（AC-07）、`/fixpr` は、今の停止の規則にある `git log -1` と HEAD の比べ方（`fixpr.md:877-880`）を行わない。代わりに、ガイドの確かめ方を案内する（4.1 節）。
  - 理由: 外から止められた後は、`finish` が起動した `make`・`git` とフックのプロセスがまだ動いていることがある。その間に比べると、「commit はできていない」と報告した直後に commit が現れうる（H-04）。AC-08 も、止まった後に `/fixpr` が自分で片付けないことを求めている。
  - 採らなかった案: 比べたうえで、結果を参考として示す案（参考の値を確かめ方の代わりに使われる危険が残る）。
  - 人が選んだ。
  - ADR: なし。`/fixpr` の手順の中で閉じる。
- **待つ間に利用者がコマンドを止めるよう求めたとき:** `/fixpr` は自分ではコマンドを止めない。まだ動いていることと、利用者が自分で止める方法（3.4 節の表）と、止めたときは止まった後の確かめ方に従う必要があることを答え、待ち続ける。利用者が止めた結果は `interrupted` になり、セッションが残っていれば AC-07 の案内を出す。
  - 理由: AC-04 と AC-06 は、`finish` が終わるか外から止められるまで、待つこと以外に何もしないことを求めている。要件書は、移されたコマンドを止める案を、commit の途中で止めると 0144 の危険をそのまま起こすとして採らなかった。エージェントが止めると、この危険をエージェントの判断で起こすことになる。
  - 採らなかった案: 利用者が求めたら、エージェントがハーネスの停止の手段で止める案。`make` と CodeRabbit CLI だけをエージェントが止める案。
  - 人が選んだ。
  - ADR: なし。`/fixpr` の手順の中で閉じる。

**実装の際に決めたこと（2026-12-02）:**

- **手動停止の操作と通知表示を設計に取り込む（ステップ 1-1 の観測に基づく）:** 3 ハーネスの対話モードで、利用者がバックグラウンドのコマンドを 1 つだけ止める画面の操作と、止めたときにセッションが受け取る知らせを実測した（1.2 節の「対話モードでの追確認」）。結果に合わせて、3.4 節の表の「外から止めたことの表示（規則 9 の 2）」と「利用者が自分で止める方法（規則 7）」と Antigravity の「終わりの知り方」を直した。
  - Claude Code: 利用者は状態バーから詳細画面を開いて `x` で止める。画面に文言は出ない。セッションは、止められた task の出力か状態で知る（`x` で止めたときも、task の出力は `[killed]`、終了通知は `status: killed` と `stopped by the user` だった。2026-12-03 の実地検証）。
  - OpenCode: 利用者はタスク管理画面で `ctrl+d` で止める。通知は `state="error"` と `Shell.NotFoundError` で、規則 9 の 2 の表示に加える。ハーネスの制限時間による停止（`state="completed"`、`Command timed out`）とは区別できる。利用者の停止手段は、セッションを止める方法から「タスク管理画面の `ctrl+d`」に変える（セッションを止めると、そのセッションのバックグラウンドのシェルも止まるが、1 つだけ止める手段ではない）。
  - Antigravity: 利用者は `/tasks` で選んで `k` で止める。`was canceled`（優先度 LOW）の通知は、止めた時点では待っているセッションを再開させず、次のターンの開始時に届く。そのため、待っているセッションは、30 分ごとの `idle for 30m` の通知のたびに `manage_task` の `status`（読み取りだけ）を読み、`CANCELED` なら規則 9 の 2 の `interrupted` とする。3.4 節の表の「受けても待ち続ける」はこの読み取りを足した形に変える。
  - 理由: 規則 7 は利用者が自分で止める方法を答えることを求め、規則 9 の 2 は止める側の表示だけで `interrupted` を決める。観測で、OpenCode の利用者による停止の通知が制限時間による停止と形が違うこと、Antigravity の利用者による停止が待っているセッションを再開させないことが分かったので、設計の前提だった表示と答えを実測に合わせる必要がある。
  - 採らなかった案: Antigravity の `idle` 通知で `status` を読まず、次のターンの開始時に届く `was canceled` で知る案（待っている間は止められたことに気づかず、30 分を超えて待ち続けうる）。
  - 人が選んだ（2026-12-02、セッション中の再承認）。
  - ADR: なし。アダプタの実現と案内の文言の変更で、ADR-0055 の決定は変わらない。
  - OpenCode の `timeout: 1800000` が 30 分ちょうどで止めることは、観測で確かめた（1.2 節の A2）。3.4 節の「確かめていない」の記述を直した。

**実装の際に決めたこと（2026-12-03）:**

- **昇格の行の決め方と、止める前の状態の読みとタイマーの停止（実装の際のレビューの指摘に基づく）:** Antigravity の `long-run` を最初から昇格するかの行を、「Phase 1 の `begin` が拒まれたか」ではなく、`git rev-parse --git-common-dir` が示す場所が作業ツリーの根の下にあるかで決める。理由は、`begin` は GitHub と `git ls-remote` を読むのでどのセッションでも昇格され、`.git` の置き場所を見分けられないためである。あわせて、CAP で止める前に task の状態を読み、利用者がすでに止めていれば `interrupted` とすること（利用者の停止が CAP の停止と取り違えられない）と、タイマーをどの終わり方でも結果が分かった時点で止めることを、規則 8 と 3.4 節の CAP の行に足した。ADR-0055 の決定 4 の同じ記述も直した。
  - 採らなかった案: `begin` の結果で決め続ける案（昇格の行が決まらず、すべてを昇格するか、外部の `.git` で失敗するかの当て推量になる）。
  - 人が選んだ（2026-12-03、セッション中の再承認）。
  - ADR: [ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 4 を更新した。

### 1.1. 申し送りへの対応

| 項目 | 採った方法 |
|---|---|
| H-01（ハーネスの振る舞いの実測の方法） | 試験ごとに 1 つのセッションを起動し、`date +%s` の開始と終了の記録をコマンド自身にファイルへ書かせた。ハーネスの生の出力（OpenCode と Antigravity は JSON の出来事の列）も保存した。2 時間を超える `sleep 7500` で、バックグラウンドの実行が 125 分の間止められないことを確かめた。`finish` の最悪の時間（`git commit` の 120 分に、ほかの `git` の呼び出しの 2 分ずつを足したもの）はこれより長い。それでも足りるとするのは、どのハーネスにもバックグラウンドの実行を時間で止める仕組みが見つからず（1.2 節の項目 2・3）、125 分を過ぎてから止める理由がないためである。結果と版と方法は 1.2 節に記録する |
| H-02（抽象操作を足すか、`shell-run` を広げるか） | 11 番目の操作 `long-run` を足す（「設計の際に決めたこと」、3.2 節）。ほかのコマンド（`/runplan` の `make test` など）への適用は、本タスクでは行わない（9 章） |
| H-03（出力の受け取り方） | `long-run` は、実行ごとに `mktemp -d` で作業ツリーの外（セッションのスクラッチパッド）に新しいディレクトリを作り、コマンドの行に、標準出力・標準エラー・終了コードをそのディレクトリのファイルに書く部分を足す。結果はそのディレクトリのファイルからだけ読み、前の実行のファイルを読まない（3.2 節） |
| H-04（止められたことの見分け方と最終報告の文面） | 見分け方は `long-run` の結果の 3 つの種類で宣言し、種類を決める順を契約に定める（3.2 節）。ハーネスごとの違いはアダプタが吸収する（3.4 節）。最終報告の要素は 4 章に定める。ガイドの示す先の節の番号と見出しと、停止の名前の英語の文言は、実装計画で決める。Phase 4.5 の `git commit` は、上の「設計の際に決めたこと」のとおり `/fixpr` の報告で示す。`interrupted` の後に commit の有無を比べることはしない |
| H-05（呼び出し箇所のガードテストと検証の方法） | `fixpr.md` の Phase 4 には、今と同じ `fixprguard finish ...` の行が残り、`TestFixprguardCallSites`（`internal/devguard/fixpr_docs_test.go:245-277`）がそのまま確かめる。AC-05 は記録した差分の読み取り（`diff`）、AC-10 は本書の記録の読み取り、ほかの手順の文言は PR レビュー（`manual`）で確かめる。`long-run` の種類の決め方は、実装の後に各ハーネスで `sleep` を使って実際に確かめる（7 章） |
| H-06（待つ間の表示と入力、`chief` の見え方） | 待ち始めに、実行中のコマンド、実行ごとのディレクトリ、終わるまで作業ツリーに触れずセッションを終えずほかのコマンドを打たないことを利用者に示す。待つ間の利用者の入力には、待っていることを答えるだけで、ほかの操作をしない（3.2 節）。Herdr の表示は 1.2 節に記録し、`chief_guide.md` に注意を書き、`chief` の対応は別の issue にする（「設計の際に決めたこと」） |
| H-07（Phase 4.5 の 30 分の上限の掛け方） | `local-cli-review.md` の任意の入力 LONG_RUN_CAP で、コマンドごと・ターゲットごとに 30 分を掛ける（3.3 節）。止め方は `long-run` の上限（CAP）で、アダプタがハーネスの手段に対応させる（3.4 節）。`timeout` などのコマンドで包む方法は採らない。要件書 4.4 節は macOS と Linux の両方で動くことを求めるが、macOS の標準の環境には `timeout` のコマンドがない（本書を書いたセッションで `command -v timeout` が何も返さないことを確かめた）。ハーネスには、どれも上限を掛ける手段がある |

### 1.2. ハーネスの振る舞いの記録（AC-10）

実測は、C3・C4 を除いて 2026-12-01 に、C3・C4 は 2026-12-02 に、macOS（Darwin 25.6.0、arm64）で行った。各試験は、作業ツリーの外のスクラッチパッドで実行した。

| 項目 | Claude Code | OpenCode | Antigravity |
|---|---|---|---|
| 版 | 2.1.333 | v2.4.2 | 1.5.21 |
| 1. 前景の制限時間の既定値と最大値 | 既定 2 分、最大 10 分（Bash ツールの説明）。`sleep 130` は 120 秒でバックグラウンドに移った（C1） | 既定 2 分（O1）。最大値の制限は見つからなかった。`timeout` に 15 分を指定した `sleep 700` は前景のまま終わった（O2） | 前景で待ち続ける実行はない。`run_command` は `WaitMsBeforeAsync`（必須、500〜10000 ms）だけ待ち、終わらなければバックグラウンドの task に移す（A1） |
| 2. バックグラウンド実行と、その制限時間 | `run_in_background` で実行できる。制限時間は掛からない（C2） | `background: true` で実行できる。`timeout` を省くと制限時間は掛からない（O4）。`timeout` を指定すると、その時間で止める（O3） | `WaitMsBeforeAsync` を過ぎたコマンドは、バックグラウンドの task になる。制限時間は掛からない（A2b） |
| 3. 制限時間に達したとき | 前景はバックグラウンドに移す（止めない） | 前景はバックグラウンドに移す（O1）。バックグラウンドは SIGTERM で止める（終了コード 143、O3） | 止める制限時間はない。`NotificationTimeoutSeconds` は「まだ動いている」と知らせるだけで、止めない（本体の説明文） |
| 4. 終わった・止められた・移されたことの知り方 | 終わると、終了コードを添えた task の通知が届く（C1・C2）。移されたときは、ツールの結果がバックグラウンドの task の ID を示す（C1）。セッションが止める手段は `TaskStop` で、成功すると `Successfully stopped task` を返し、task の出力に `[killed]` が書かれる。`TaskStop` はシェルのプロセスグループごと止め、子がシグナルを捕まえて終わっても、外側のシェルは `status` を書かずに止まった（C3・C4）。利用者が画面から止めたときは、画面に文言は出ない（追確認 C3）。そのときも、task の出力は `[killed]`、終了通知は `status: killed` と `stopped by the user` だった（2026-12-03 の実地検証） | 移されたときは、結果が `Command moved to the background` と `did not finish within its timeout of 120 seconds and was moved to the background` を示す（O1）。終わると `<background-result kind="shell" ... state="completed">` の通知が届く（O1）。制限時間で止められたときも `state="completed"` で、本文に `Command timed out after 20 seconds` と `Exit code: 143 (SIGTERM)` が書かれる（O3） | 移されたときは、結果が `Tool is running as a background task with task id: <ID>` を示す（A4）。状態は `manage_task` の `status`（`RUNNING`・`CANCELED` など）で読める。`manage_task` の `kill` で止めると `CANCELED` になり、`was canceled` のシステムメッセージが届く（A4）。終わると、`Task id "<ID>" finished with result:` と `Command exited with code 0.` を含むシステムメッセージが届く（A2b）。待つ間、30 分ごとに `The conversation has been idle for 30m with background tasks or subagents still running.` の通知が届くが、コマンドは止めない（A2b） |
| 5. AC-01 と AC-02 のどちらか | AC-01 | AC-01 | AC-01 |

**試験の方法:** どの試験も、コマンドの行そのものが開始と終了の時刻（`date +%s`）をスクラッチパッドのファイルに書く形にした。止められたときは終了の時刻のファイルが書かれないので、ハーネスの表示によらず止められたかが分かる。OpenCode と Antigravity は、このセッションから非対話のモードで試験ごとに 1 つのセッションを起動し、ハーネスの生の出力（`opencode run --format json`・`agy --output-format stream-json` の出来事の列）を保存した。

| 試験 | ハーネス | 実行したもの | 結果 |
|---|---|---|---|
| C1 | Claude Code | 前景・制限時間の指定なしで `sleep 130` | 120 秒でバックグラウンドに移り、130 秒で終了コード `0` の通知が届いた（要件書の背景） |
| C2 | Claude Code | `run_in_background` で `sleep 7500` | 止められずに 7500 秒で終わり、終了の時刻のファイルが書かれた。終了コード `0` の task の通知が届き、エージェントの応答が再開した。待つ間、エージェントの応答は終わっていた |
| C3 | Claude Code | `run_in_background` で `sleep 600 > <dir>/stdout 2> <dir>/stderr; echo $? > <dir>/status` を起動し、`TaskStop` で止める | `TaskStop` は成功を返した。`sleep` のプロセスは消え、`status` は書かれなかった。task の出力には `[killed]` だけが書かれた |
| C4 | Claude Code | C3 と同じ形で、SIGTERM・SIGINT・SIGHUP を捕まえて終了コード `1` で終わるスクリプト（中で `sleep 600` を起動して待つ）を起動し、`TaskStop` で止める | スクリプトはシグナルを捕まえて `stderr` に書いたが、外側のシェルも止まり、`status` は書かれなかった。孫の `sleep` も消えた |
| O1 | OpenCode | 前景・`timeout` なしで `sleep 150` | 120 秒でバックグラウンドに移り、150 秒で終わって通知が届いた |
| O2 | OpenCode | 前景・`timeout` 900000 で `sleep 700` | 前景のまま 700 秒で終わり、結果に終了コード `0` が含まれた |
| O3 | OpenCode | `background: true`・`timeout` 20000 で `sleep 60` | 20 秒で SIGTERM で止められ、`state="completed"` の通知に `Command timed out after 20 seconds` と終了コード 143 が書かれた。終了の時刻のファイルは書かれなかった |
| O4 | OpenCode | `background: true`・`timeout` なしで `sleep 7500` | 止められずに 7500 秒で終わり、終了の時刻のファイルが書かれた。終わると通知でエージェントの応答が再開した |
| O5 | OpenCode | `background: true`・`timeout` 1800000 で `sleep 700` | 止められずに 700 秒で終わり、終了の時刻のファイルが書かれた。終わると通知でエージェントの応答が再開した |
| A1 | Antigravity | `Blocking` を指定した `run_command` | 実行されなかった。エージェントが、`run_command` には `Blocking` の引数がなく、`WaitMsBeforeAsync`（500〜10000）が必須であると答えた |
| A2b | Antigravity | `WaitMsBeforeAsync` 500 で `sleep 7500`、終わりの通知を待つ | すぐにバックグラウンドの task に移り、止められずに 7500 秒で終わった。終了の時刻のファイルが書かれ、終了コード `0` を示す終わりの通知でエージェントの応答が再開した。待つ間に 30 分ごとの通知が 4 回届き、エージェントはそのたびに待ち続けた |
| A4 | Antigravity | `WaitMsBeforeAsync` 500 で `sleep 300`、`manage_task` の `kill` で止める | `kill` の後に状態が `CANCELED` になり、`sleep` のプロセスも消えた。終了の時刻のファイルは書かれなかった |

試験の途中で、端末の操作による SIGINT で非対話のセッションが止まったことがある。そのときの観測は次のとおりで、上の表には入れていない。OpenCode は、セッションが止まると、そのセッションのバックグラウンドのシェルも止めた。Antigravity は、セッションが止まっても、バックグラウンドの task のプロセスが動き続けた。どちらも、待つ間にセッションが止まった場合の振る舞い（5 章の残余リスク）の参考である。

**非対話のモードで確かめられる範囲:** OpenCode の非対話のモードは、バックグラウンドのコマンドが終わるまで待ち（出来事の列に `background_wait` が出る）、通知でエージェントの応答を再開した。Antigravity の非対話のモードも、`waiting for 1 background task(s) to finish` と表示して待った。対話のモードでは、エージェントの応答が終わった後に通知で再開する（Claude Code は C1 で確かめた）。OpenCode と Antigravity の対話のモードでの再開は、追確認 A1・B1・B2 で確かめた。両者のツールの結果の文言（OpenCode の `If you have nothing else to do, end your response; you will be resumed automatically`）は、対話のモードでも通知で再開することを示している。

**待つ間の Herdr の表示（H-06）:** この設計書を書いた Claude Code のセッションの pane を、`herdr agent list` で 30 秒ごとに読んだ。

- サブエージェントが動いている間: `working` と示した。
- 応答を終え、バックグラウンドのシェル（C2 の `sleep 7500` など）だけが動いている間: 応答を終えた直後から約 15 分は `done`、その後は `idle` と示した。コマンドが動いていることは表示に出なかった。

したがって、`long-run` で待っている pane は、`chief` から見ると、作業を終えて待機している pane と区別できない。`chief` の対応は、「設計の際に決めたこと」のとおり別の issue にする。

**対話モードでの追確認（2026-12-02、ステップ 1-1。AC-10 の項目 4）:** 実測は 2026-12-02 に macOS（Darwin 25.6.0）で、Claude Code v2.1.334、OpenCode v2.4.3、Antigravity CLI 1.5.21 の対話モード（Herdr の pane）で行った。コマンドの行そのものが開始と終了の時刻（`date +%s`）をスクラッチパッドのファイルに書く形にした（止められたときは `end` が書かれない）。pane の状態は `herdr agent list` を 30 秒ごとに読んで記録した。

| 試験 | ハーネス | 実行したもの | 結果 |
|---|---|---|---|
| A1 | OpenCode | `background: true`、`timeout` なしで `sleep 150` | 止められずに 150 秒で終わり、応答を終えた状態で待ったあと、`↳ Shell finished` の通知で応答が自動で再開した |
| A2 | OpenCode | `background: true`、`timeout: 1800000` で `sleep 1900` | 通知の生成時刻は開始のちょうど 1800 秒後で、`state="completed"`、`Command timed out after 1800 seconds`、終了コード 143 だった（3.4 節の前提が成り立った） |
| B1・B2 | Antigravity | `WaitMsBeforeAsync` 500 で `sleep 150`（2 回） | 止められずに 150 秒で終わり、`Task id "<ID>" finished with result:` と `Command exited with code 0.` の通知（優先度 HIGH）で応答が自動で再開した。承認の画面は出なかった |
| C1 | Antigravity | `sleep 600` を起動し、`/tasks` で選んで `k` で止める | 止まり、`end` は書かれなかった。`was canceled` の通知（優先度 LOW）は、止めた時点では応答を再開せず、次のターンの開始時に届いた。`manage_task` の `status` は `CANCELED` を返した |
| C2 | OpenCode | `sleep 600` を起動し、タスク管理画面で選んで `ctrl+d` で止める | 止まり、`end` は書かれなかった。`state="error"`、本文 `Shell.NotFoundError` の通知が届いた。管理画面は止めた後も開いたままで、`Esc` で閉じると応答が再開した（通知の時点で再開したか、閉じた時点で再開したかは区別していない） |
| C3 | Claude Code | `run_in_background` で `sleep 600` を起動し、状態バーから詳細画面を開いて `x` で止める | 止まり、`end` は書かれなかった。詳細画面は自動で閉じ、応答が再開した。画面に通知の文言は出なかった |

3 ハーネスとも、バックグラウンドのコマンドの終わりの通知で、応答を終えた対話モードのセッションが自動で再開した。バックグラウンド実行に有限の制限時間は見つからなかった。待つ間の Herdr の表示は、OpenCode と Claude Code が `idle`、Antigravity が `done` で、`working` にならなかった（終わりの通知で状態の値は変わらなかった）。この節の試験名 A1 などは、上の非対話の試験の表の名前とは別である。

利用者が 1 つだけ止める画面の操作と、止めたときの知らせ:

| ハーネス | 画面の操作 | 止めたときにセッションが受け取る知らせ |
|---|---|---|
| Claude Code | 状態バーの `1 shell` などから下で選び、`Enter` で詳細画面を開き、`x` | 画面に文言は出ない。詳細画面が閉じ、応答が再開する（task の出力は `[killed]`、終了通知は `status: killed` と `stopped by the user`。2026-12-03 に観測） |
| OpenCode | 下を押して `Subagents / Shell / Terminals` の画面を開き、タスクを選んで `ctrl+d` | `state="error"` と `Shell.NotFoundError`（制限時間による停止は `state="completed"` と `Command timed out`、終了コード 143 で、形が違う） |
| Antigravity | `/tasks` でタスク一覧を開き、タスクを選んで `k` | `was canceled`（優先度 LOW）。止めた時点では応答が再開せず、次のターンの開始時に届く。`manage_task` の `status` は `CANCELED` |

### 1.3. 概念モデル

矢印 A → B は「A が B を使う」を表し、点線の矢印 A -.-> B は「A が B に書く」を表す。緑のノードが本タスクで足すか変えるもの、橙のノードが変えないものである。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    FIXPR["fixpr.md<br>Phase 4・Phase 4.5"]
    LCR["local-cli-review.md"]
    OP["抽象操作 long-run"]
    TIMER["抽象操作 timer-wait"]
    ADP["アダプタ"]
    FINISH["fixprguard finish"]
    OTHER["Phase 4.5 の長いコマンド<br>（git commit・make・coderabbit）"]
    GUARD["fixprguard<br>（check・push・push-review）"]
    RUN[("実行ごとのディレクトリ")]

    FIXPR --> LCR
    FIXPR --> OP
    FIXPR --> GUARD
    LCR --> OP
    OP --> TIMER
    OP --> ADP
    ADP --> FINISH
    ADP --> OTHER
    FINISH -.-> RUN
    OTHER -.-> RUN

    class FIXPR,LCR,OP,ADP enhanced
    class TIMER,FINISH,OTHER,GUARD process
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

- **`long-run` の結果:** `finished`（終わり、終了コードを得た）・`capped`（上限を超え、`long-run` かハーネスが上限で止めた）・`interrupted`（それ以外の理由で、外から止められたとハーネスが示したか、終了コードを得られないか、シグナルで終わった）の 3 つである。決め方は 3.2 節に定める。
- **待つことの範囲:** ハーネスの状態の読み取り、終わった後の実行ごとのディレクトリのファイルの読み取り、利用者への表示だけである（AC-04）。

## 2. システム構成

### 2.1. 全体構成

新しいパッケージやプログラムは足さない。変わるのは、コマンドの定義（`.claude/commands/`）のうち 5 つのファイルと、ガイド 1 つと、ADR 1 つである（3.1 節）。

次の図は、Phase 4 で `finish` を待つ間のやり取りを示す。実線の矢印 A → B は「A が B に要求か表示を送る」を、破線の矢印（`-->>`）A → B は「A が B に応答か通知を返す」を表す。A から A への矢印は、A が自分で行う処理である。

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
    S->>S: ディレクトリの status・stdout・stderr を読む
    S->>S: 今の規則で JSON と終了コードを読む（AC-05）
```

### 2.2. コンポーネント配置

| 置き場所 | 置くもの |
|---|---|
| `.claude/commands/_lib/harness.md` | `long-run` の契約（ハーネスによらない部分）と、OpenCode Fallback Rules の 11 項 |
| `.claude/commands/_lib/harness-claude.md`・`harness-antigravity.md` | `11. long-run` の節（そのハーネスでの実現） |
| `.claude/commands/fixpr.md` | Phase 4 と Phase 4.5 から `long-run` を使うこと、結果の種類ごとの扱い、最終報告 |
| `.claude/commands/_lib/local-cli-review.md` | 入力 LONG_RUN_CAP と、それを渡されたときに `long-run` で実行するコマンド |
| `docs/dev/guides/chief_guide.md` | 待っている `/fixpr` の pane についての注意 |
| `docs/dev/adr/0055-harness-independent-commands.md` | 抽象操作 `long-run` を足す決定と経緯 |

## 3. コンポーネント設計

### 3.1. 変更するファイルと責務

| ファイル | 変更 | 関係する要件 |
|---|---|---|
| `.claude/commands/_lib/harness.md` | 「Abstract Operation Catalog」に 11 番目の `long-run` を足し、その契約（3.2 節）を書く。「10」と書いた箇所（9・38・40・75 行目）を「11」にする。OpenCode Fallback Rules に 11 項を足す | AC-01〜AC-04、AC-06、AC-12、4.5 節 |
| `.claude/commands/_lib/harness-claude.md` | `## 11. long-run` を足す。説明（2・7 行目）の「10」を「11」にする | 同上 |
| `.claude/commands/_lib/harness-antigravity.md` | `## 11. long-run` を足す。説明（2・7 行目）の「10」を「11」にする。「Sandbox Elevation Rules」の規則 1・3・4 に、`long-run` の例外（`.git` の置き場所ごとに決めた実行を最初から昇格すること、足す部分を連結と形の規則から外すこと）を書く（3.4 節） | 同上 |
| `.claude/commands/fixpr.md` | Phase 4 の 1 項で `finish` を `long-run`（上限なし）で実行し、結果の種類で分岐する（4.1 節）。終了コード `2` の後に `--body-file` なしで実行し直す `finish` も、新しい `long-run` で実行する。Phase 4.5 の 2 項で LONG_RUN_CAP を渡し、4 項の README の同期の commit を `long-run`（30 分）で実行する。「Stops」と最終報告に、上限を超えたコマンドと止められたコマンドの扱いを足し、「少なくとも」の数え方を手順から返された値に当てはめる（4.2 節）。Final report の 1 項に停止の名前を足し、7 項と 10 項に Phase 4.5 の `capped`・`interrupted` の停止を足す（4.2 節） | AC-01〜AC-09、AC-12〜AC-14 |
| `.claude/commands/_lib/local-cli-review.md` | 入力 LONG_RUN_CAP を足す。渡されたとき、step 2 の CodeRabbit CLI、step 5 のビルドチェックの各ターゲットと修正の commit、step 7 の記録の commit を `long-run` で実行し、`capped`・`interrupted` を手順の停止として返す（3.3 節） | AC-12〜AC-14 |
| `docs/dev/guides/chief_guide.md` | 待っている `/fixpr` の pane を待機中と示すことがあり、人が送信を選ぶと待っている会話が消えることを書く（5 章） | 4.2 節、H-06 |
| `docs/dev/adr/0055-harness-independent-commands.md` | 決定 1 の抽象操作の列挙に「長いコマンドの実行」を足す。決めることと選択肢・決定 4・採らなかった案（決定 4）・経緯を足す | H-02 |

`.agents/skills/fixpr/SKILL.md` は、コマンドの定義とアダプタを指すだけなので変えない。`fixprguard` と、その利用ガイド `fixprguard_guide.md` も変えない。`timer-wait` の 30 分は Phase 4.5 の上限と同じ値なので、`timer-wait` の契約は変えない。

### 3.2. `long-run` の契約

`harness.md` に、ハーネスによらない契約として次を書く。

**入力:**

| 入力 | 値 |
|---|---|
| COMMAND | 実行する 1 つのコマンドと、その引数。呼び出し元の文書に書かれたとおりで、引数を変えない。出力の振り分け・`&&`・`;`・パイプ・ヒアドキュメントを含まない。`git commit` は、メッセージをスクラッチパッドのファイルに書いて `-F <file>` で渡し、stage（`git add`）は前に別の `shell-run` で実行する |
| CAP | `none`、または 30 分。Phase 4 の `finish` は `none`、Phase 4.5 の対象は 30 分 |

**結果:** 次の 3 つの種類のどれか 1 つと、種類に応じた値を返す。

| 種類 | 意味 | 値 |
|---|---|---|
| `finished` | コマンドが終わり、シグナルによらない終了コードを得た | 終了コード、実行ごとのディレクトリ（`stdout` がコマンドの標準出力、`stderr` が標準エラー） |
| `capped` | CAP を超え、`long-run` かハーネスが CAP でコマンドを止めた。止める操作が失敗し、コマンドがまだ動いている場合を含む | 実行ごとのディレクトリ、止める操作が失敗したか |
| `interrupted` | `finished` でも `capped` でもない終わり方をした。外から止められたとハーネスが示した、終わったと示されたのに終了コードを得られない、終了コードがシグナルによる値（128 より大きい値）である、のどれか | どれに当たったか、実行ごとのディレクトリ |

**規則:**

1. **実行ごとのディレクトリ:** 起動の前に、作業ツリーの外（`scratchpad` 操作の場所）に新しいディレクトリを作る。スクラッチパッドのディレクトリがなければ先に作り、その中に `mktemp -d "<scratchpad>/long-run.XXXXXX"` の形で作る（場所を渡さない `mktemp -d` は `$TMPDIR` に作るので使わない）。前の実行のディレクトリを使わない。結果はこのディレクトリのファイルからだけ読む。
   - 読み方: `finished` のとき、呼び出し元は `stdout` をコマンドの標準出力として、`stderr` を標準エラーとして、今の規則で読む。今の規則が標準エラーを読む箇所（`finish` の終了コード `2` の診断、`git-failed` の無視されたファイルの規則の名前、ビルドチェックと `git commit` の失敗の内容）は、`stderr` を読む。
   - 足す部分: `long-run` は、COMMAND の後ろに、標準出力・標準エラーをそのディレクトリの `stdout`・`stderr` に送る振り分けと、COMMAND の終了コードを `status` に書く部分を足して起動する。呼び出し元の文書は、この部分を書かない。
   - 規則の例外: 足す部分は、`finish` の呼び出しを書かれたとおりに実行する `fixpr.md` の規則（`fixpr.md:53`）の例外として、`harness.md` に書く。例外は `long-run` で実行する COMMAND に限り、`check`・`push-review`・GUARD をそれぞれ 1 回の呼び出しとして実行する規則（`fixpr.md:931-933`、`local-cli-review.md:48-49`）には及ばない。足すのは、出力の振り分けと、COMMAND の後に `;` でつなぐ終了コードの書き込み（`echo $?` を `status` に送るもの）だけで、ほかのコマンドはつながない。
   - 許可の規則: Claude Code の許可の規則が、足した部分を含む行をどう判定するかは、実装の際に `.claude/settings.json` で確かめる。規則を変える必要があるときは、信頼の境界の変更なので実装計画で人に確かめ、許可の範囲を `long-run` の形に限る。`echo` と出力の振り分けを広く許す規則は足さない。変えるときは 3.1 節の表に `.claude/settings.json` を足す。
   - 後始末: ディレクトリは消さず、止まったときの最終報告に場所を示す（要件書 4.2 節、H-03）。
2. **呼び出し元の制限時間なしで起動する:** ハーネスの、制限時間を掛けない実行の方法で起動する（AC-01）。そのような方法がないハーネスでは、そのハーネスで使える最も長い制限時間で起動する（AC-02）。具体的な方法はアダプタに書く。
3. **二重に起動しない:** 同じ COMMAND を、前の起動が終わったことを確かめる前に起動し直さない。ハーネスのサンドボックスに拒まれて起動し直す場合も、最初の起動が終わったことを確かめてからにする（要件書 4.3 節）。
4. **その場で返ったら終わっている:** ハーネスがバックグラウンドの task を作らずに結果をその場で返したときは、コマンドは終わっている。すぐに `status` を読む。
5. **移されても待つ:** ハーネスが「バックグラウンドに移した」と示しても、それは終わりではない。終わりの通知を待つ（AC-03）。
6. **待つ間にすること:** ハーネスの状態の読み取り（終わったかどうか）と、利用者への表示だけをする。作業ツリー・git の状態・GitHub を変える操作をせず、呼び出し元の手順の次に進まず、コマンドを止めない（AC-04、AC-06、AC-12）。CAP による停止だけが例外である（規則 8）。待ち始めに、実行中のコマンド、実行ごとのディレクトリ、終わるまで作業ツリーに触れずセッションを終えずほかのコマンドを打たないことを利用者に示す（H-06）。
7. **待つ間の利用者の入力:** 待っていることと、実行中のコマンドを答えるだけで、ほかの操作をしない。利用者がコマンドを止めるよう求めても、自分では止めない。利用者が自分で止める方法と、止めた後は止まった後の確かめ方に従う必要があることを答えて、待ち続ける（「設計の際に決めたこと」）。待つ間に新しいコマンド（`/fixpr` など）が打たれた場合の振る舞いは定めない。打たないよう、規則 6 の表示で知らせる。
8. **上限は CAP だけ:** CAP が `none` のとき、`long-run` は自分で上限を持たず、終わるか外から止められるまで待つ（AC-06）。CAP が 30 分のときは、30 分を超えたらコマンドを止める（AC-13）。
   - 起動の順: 先に COMMAND を起動する。ハーネスがその場で結果を返したら（規則 4）、タイマーを起動しない。バックグラウンドの task になったときだけ、その task の ID と実行ごとのディレクトリに結びつけたタイマーを起動する。
   - 止める前: タイマーが終わったとき、`status` に終了コードがあれば止めない（コマンドが先に終わった）。規則 9 の 2 以降で種類を決める。ハーネスの状態が、コマンドがすでに外から止められたこと（利用者の停止を含む）を示しているときも止めない。結果は `capped` ではなく `interrupted`（規則 9 の 2）とする。
   - 止めた後: 止める操作が成功したら、その後に `status` が現れても、結果は `capped` とする。止める操作とシェルの終わりの間に、止める操作そのものが原因の終了コード（シグナルを捕まえたコマンドの `1` など）が書かれうるからである。止める操作が失敗したときは、ハーネスの状態で task が終わっているかを読む。終わったと確かめられたときだけ、`status` を読み直して規則 9 の 2 以降で種類を決める。まだ動いているとき、または状態を読めないときは、`capped` とし、止める操作が失敗してコマンドがまだ動いているかもしれないことを結果に添える。どちらでも待ち続けない。
   - タイマーの結びつけ: どの終わり方でも（コマンドが先に終わった、`capped` または `interrupted` になった、段階の最後の `long-run` だった）、結果が分かったらすぐにタイマーを止め、遅くとも次の `long-run` を始める前に止める。終わった実行のタイマーが後から終わっても、何も止めない。タイマーが止めてよいのは、自分の実行のコマンドだけである。
9. **種類の決め方:** 次の順に調べ、最初に当たった種類にする。
   1. 規則 8 が `capped` とした（止める操作が成功したか、失敗してコマンドがまだ動いている）、またはハーネスが CAP（30 分）に達してコマンドを止めたと示した → `capped`。
   2. ハーネスが、コマンドを外から止めた、取り消した、または制限時間で止めたと示した → `interrupted`（外から止められた）。`status` に整数があっても、この種類にする。
   3. `status` がない → `interrupted`（終了コードを得られない）。
   4. `status` が整数として読めない → `interrupted`（終了コードを得られない）。
   5. `status` の整数が 128 より大きい → `interrupted`（シグナルによる終了）。
   6. それ以外 → `finished`。

   ハーネスの表示を読むのは 1 と 2 だけで、どの表示が当たるかはアダプタに閉じる（3.4 節）。CAP が `none` のとき、1 は当たらない。表示は止まる側にだけ使い、「終わった」という表示を `finished` の根拠にはしない。

**「終わった」という通知に頼らない理由:** OpenCode は、制限時間で止めたコマンドも `state="completed"` の通知で知らせる（1.2 節の O3）。通知の状態だけで分けると、止められた `finish` を終わったものと読み違える。`status` は、シェルごと止められれば書かれず（1.2 節の C3・C4・A4）、コマンドだけが止められればシグナルによる値になるので、どちらの止め方でも規則 9 の 3 か 5 で `interrupted` になる。ただし、コマンドがシグナルを捕まえて `128` 以下の値で終わり、外側のシェルが残れば、`status` には普通の失敗の値が書かれる。規則 9 の 2 は、この場合をハーネスの「止めた」という表示で `interrupted` にする。止める側の表示だけを使うので、表示を読み違えても手順が先に進む側には倒れない。

**シグナルによる値を `interrupted` にする理由:** 対象のコマンド（`fixprguard`・`git`・`make`・`coderabbit`）は、シグナルで止められない限り 128 より大きい終了コードを返さない（`fixprguard` の終了コードは `0`〜`3`、`fixpr.md:72-78`。`git` は致命的な失敗に `128` を、`make` は失敗に `2` を返す）。`coderabbit` の終了コードの範囲は確かめていない。128 より大きい値を自分から返す場合も `interrupted` になり、手順が止まる側に倒れる。シグナルによる値を `finished` にすると、コマンドだけが止められた場合に、Phase 4.5 の今の規則がそれを普通の失敗として扱い、手順を続けてしまう。たとえば CodeRabbit CLI は `none` として続ける（`local-cli-review.md:132-139`）。止め方によって結果が変わらないよう、契約で `interrupted` にそろえる。

### 3.3. `local-cli-review.md` の入力 LONG_RUN_CAP

GUARD と同じ形の任意の入力として、次を足す。

- **LONG_RUN_CAP（任意）:** 値は `long-run` の CAP（`/fixpr` は 30 分）。渡されたとき、次のコマンドを、それぞれ CAP をその値とする `long-run` で 1 つずつ実行する。
  - step 2 の CodeRabbit CLI の 1 回の実行。COMMAND は、今の行から `> "<scratchpad>/coderabbit-<BASE>.txt"` の振り分けを除いたものとし、出力は実行ごとのディレクトリの `stdout` から読む。
  - step 5 のビルドチェック。`_context.md` の「Build checks」の 3 つのターゲットを、1 つずつ別の `long-run` で実行する。
  - step 5 の修正の `git commit` と、step 7 の記録の `git commit`。どちらも、stage（`git add`）を前の別の `shell-run` で行い、メッセージをスクラッチパッドのファイルに書いて `git commit -F <file>` の形で実行する（3.2 節の COMMAND）。step 7 の今の形（`git commit --allow-empty -F <file>`）はこれに当たる。
- **`capped`・`interrupted` は手順の停止:** `long-run` が `capped` か `interrupted` を返したら、この手順と呼び出し元を止め、それ以降の git を実行しない。どのコマンドで（ビルドチェックならターゲットの名前も）、どの種類だったかと、実行ごとのディレクトリを SUMMARY に返す。commit の数は数えない。数えるのは呼び出し元である（`fixpr.md:942-946`）。
- **step 2 の失敗の扱いの例外:** 今の step 2 は、CodeRabbit CLI のどの失敗も試みの結果 `none` として記録し、手順を続ける（`local-cli-review.md:132-139`）。LONG_RUN_CAP を渡されたときは、`capped` と `interrupted` だけはこの規則の例外とし、手順を止める。理由は、AC-13 と AC-14 が、30 分を超えたときと外から止められたときに Phase 4.5 の「Stops」の規則で止まることを求めるからである。`finished` で終了コードが `0` でない場合は、今の規則のまま `none` として続ける。この例外は、LONG_RUN_CAP を渡さない呼び出し元には掛からない。
- **`finished` のとき:** 今の規則で終了コードと出力を読む（step 2 の成功の 3 条件、ビルドチェックの成否、commit の成否）。
- **GUARD との関係:** GUARD と LONG_RUN_CAP はともに渡されうる。GUARD を実行してから git を実行するまでの規則（step 5 の「between that last GUARD and the commit, run no git but the staging and the commit」）は変えない。`long-run` で待つことは git の実行ではないからである。
- 渡さない呼び出し元には、今の手順がそのまま当てはまる。

`fixpr.md` の Phase 4.5 は、2 項で LONG_RUN_CAP = 30 分を渡す。4 項の README の同期の commit は `fixpr.md` 自身が実行するので、同じく CAP 30 分の `long-run` で、`README.en.md` の stage を前の別の `shell-run` で行い、`git commit -F <file>` の形で実行する。手順が `capped` か `interrupted` で止まったとき、`fixpr.md` は、それが `git commit` なら「少なくとも」と数え（`fixpr.md:944-946`）、「Stops」の規則で止まる（4.2 節）。

### 3.4. 各ハーネスでの実現

アダプタの `11. long-run` には、1.2 節の実測に基づいて次を書く。

| 契約の部分 | Claude Code（`harness-claude.md`） | OpenCode（Fallback Rules） | Antigravity（`harness-antigravity.md`） |
|---|---|---|---|
| 起動（規則 2） | `Bash` を `run_in_background` で起動する | シェルのツールを `background: true` で起動する。CAP が `none` なら `timeout` を渡さない | `run_command` を `WaitMsBeforeAsync` 500 で起動する |
| 終わりの知り方 | task の終わりの通知を待つ。通知までは応答を終えてよい | `<background-result kind="shell">` の通知を待つ。通知までは応答を終えてよい | task の終わりの通知を待つ。結果に task の ID がなければ、その場で終わっている（規則 4）。状態は `manage_task` の `status` で読める（読み取りだけ）。30 分ごとに届く `idle for 30m` の通知は、終わりの通知でも CAP のタイマーの終わりでもない。受けたら `manage_task` の `status`（読み取りだけ）を読み、`CANCELED` なら利用者が止めたものとして規則 9 の 2 の `interrupted` とし、そうでなければ待ち続ける（A2b、1.2 節の追確認 C1） |
| CAP の掛け方（規則 8、規則 9 の 1） | コマンドの task の ID を得てから、`timer-wait`（操作 9）で 30 分のタイマーを起動する。タイマーが先に終わり、`status` がなければ、まず task の状態を読み、利用者がすでに止めていれば `interrupted` として止めない。そうでなければコマンドを `TaskStop` で止める。どの終わり方でも、結果が分かったらタイマーを止める | `timeout` に 1800000 を渡す。ハーネスが止めると、通知の本文に `Command timed out` が書かれる。CAP を渡したときだけ、これを規則 9 の 1 に当てる | `run_command` が task の ID を返したときだけ、その ID と実行ごとのディレクトリを書いた `timer-wait`（`schedule`）で 30 分のタイマーを起動する。その場で返ったときはタイマーを起動しない（規則 4）。タイマーが先に終わり、`status` がなければ、まず `manage_task` の `status`（読み取りだけ）を読み、`CANCELED` なら利用者が止めたものとして `interrupted` とし、止めない。そうでなければ `manage_task` の `kill` で止める。どちらで終わってもタイマーを止める |
| 外から止めたことの表示（規則 9 の 2） | task の出力の `[killed]`（`TaskStop` と、利用者が画面の `x` で止めたときの両方で観測。画面に文言は出ない。1.2 節の追確認 C3 と、2026-12-03 の実地検証） | CAP が `none` のときの `Command timed out`、および利用者が止めたときの `state="error"` と `Shell.NotFoundError`（追確認 C2）。セッションが止まったときは結果を受け取る側がない | `manage_task` の `status` の `CANCELED` と、`was canceled` のシステムメッセージ（A4、追確認 C1）。利用者が止めたときは、待っている間は `idle` の通知で `status` を読んで知る |
| 利用者が自分で止める方法（規則 7） | 状態バーの `1 shell` などから task を選び、`Enter` で詳細画面を開いて `x`（追確認 C3） | タスク管理画面（下を押して開く `Subagents / Shell / Terminals`）で task を選んで `ctrl+d`（追確認 C2）。セッションを止めると、そのセッションのバックグラウンドのシェルも止まる（1.2 節の観測）が、1 つだけ止める手段としては示さない | `/tasks` でタスク一覧を開き、task を選んで `k`（追確認 C1）。セッションを止めても task のプロセスは止まらないので、止める方法として示さない（1.2 節の観測） |
| 当たる AC | AC-01 | AC-01 | AC-01 |

- **Antigravity のサンドボックス:** `long-run` が足す `; echo $? > "<dir>/status"` のため、シェル全体の終了コードは `echo` の `0` になり、Antigravity はサンドボックスに拒まれたことを示す通知を出さない。規則 1 の「先に試し、拒まれた種類だけを昇格する」と規則 2 の再試行は、拒まれたことが見えないと成り立たない。そのため、`long-run` で実行するコマンドのうち、拒まれたことが隠れると手順が先に進みうるものは、サンドボックスの中で先に試さず、最初から昇格して起動する。どれを最初から昇格するかは、`.git` の置き場所で次のように決める（`harness-antigravity.md:46-56` の規則 1・2）。

  | `.git` の置き場所 | 最初から昇格する `long-run` の実行 | サンドボックスの中で起動する `long-run` の実行 |
  |---|---|---|
  | 作業ツリーの外（Herdr の worktree のような外部の worktree。`git rev-parse --git-common-dir` が示す場所が、作業ツリーの根の下にない） | すべて（`finish`・ビルドチェックの各ターゲット・`git commit`・CodeRabbit CLI） | なし |
  | 作業ツリーの中（`git rev-parse --git-common-dir` が示す場所が、作業ツリーの根の下にある） | CodeRabbit CLI | `finish`・ビルドチェックの各ターゲット・`git commit` |

  - **外部の worktree ですべてを昇格する理由:** `finish` と Phase 4.5 の `git commit` は外部の `.git` に書くので、もともと昇格の対象である。ビルドチェックも、サンドボックスの中では失敗を隠して成功しうる。`make fmt` は、変更されたファイルを `git diff` で集める部分の失敗を `|| true` で隠す（`Makefile:358-368`）ので、外部の `.git` を読めないと、整形をせずに `No changed Go files to format` で成功する。
  - **CodeRabbit CLI を `.git` の置き場所によらず昇格する理由:** CodeRabbit CLI はネットワークを使うので、規則 2 が挙げる昇格の種類（`coderabbit review`）に当たる。サンドボックスの中で起動してネットワークを拒まれると、拒まれたことが見えないまま、step 2 の今の規則（`local-cli-review.md:132-139`）が失敗を `none` と記録して手順を続ける。これは手順が先に進む側に倒れる。最初から昇格すれば、サンドボックスによる拒否は起きず、`finished` で終了コードが `0` でない場合は、ネットワークそのものの失敗などの、今の規則が `none` として扱う失敗だけになる。
  - **作業ツリーの中でサンドボックスの中で起動するものが先に進む側に倒れない理由:** `.git` が作業ツリーの中にあれば、`finish`・ビルドチェック・`git commit` はネットワークも外部の `.git` も使わない。それでもサンドボックスに拒まれたときは、`0` でない終了コードで終わり、今の規則どおり失敗として扱われる（`finish` は停止、ビルドチェックと `git commit` は修正の失敗）。これらには、CodeRabbit CLI の `none` のように失敗を記録して続ける規則がないので、手順が先に進む側には倒れない。
- **Antigravity の規則 1・3・4 の例外:** 昇格したコマンドに `;` で `status` の書き込みをつなぐので、規則 3 の「昇格したコマンドに `&&` や `;` でつながない」に当たる。また、終了コードを書く部分はシェルの変数（`$?`）を使い、行には実行ごとに変わるディレクトリの場所が入るので、規則 4 の「前方一致で承認しやすい形を保ち、シェルの変数の展開を避ける」に当たる。そのため、昇格した `long-run` の起動は、実行のたびに利用者の承認を求められうる。`harness-antigravity.md` の規則 3 と 4 に、`long-run` が足すこの部分だけを例外として書き、規則 1 に上の表の最初から昇格する実行を例外として書く。ADR-0055 の決定 4 にも、決定 3 の「連結しない」「前方一致で承認しやすい形を保つ」「標準のサンドボックスで先に試す」の 3 つの例外として書く。理由は、終了コードを受け取るほかの手段では、止められたかを規則 9 のようにハーネスによらず決められないからである。
- **Claude Code の `TaskStop`:** `TaskStop` がプロセスグループごと止め、`status` を書かせないことは 1.2 節の C3・C4 で確かめた。`TaskStop` は遅延読み込みのツールなので、`timer-wait` と同じく、最初に使う前に `ToolSearch` で読み込む（`harness-claude.md:126-128`）。
- **OpenCode の 30 分の `timeout`:** `timeout` に 1800000 を渡したバックグラウンドの実行が受け付けられ、700 秒より短く切り詰められないことを確かめた（1.2 節の O5）。30 分ちょうどで止めることは、対話モードで確かめた（1.2 節の追確認 A2）。
- **AC-11:** 3 つのハーネスとも AC-01 に当たるので、AC-02 に当たるハーネスはない。AC-11 が求める記述は要らない。ハーネスの版が変わって AC-02 に当たるようになったときは、9 章のとおり試験をやり直し、AC-11 の記述を足す。

### 3.5. 既存のテストとの関係

- `TestFixprguardCallSites`（`internal/devguard/fixpr_docs_test.go:245-277`）は、Phase 4 に `fixprguard finish ` が、Phase 4.5 に `fixprguard check `・`fixprguard push-review ` があることを確かめる。本設計は呼び出しの行を変えず、振り分けを足すのは `long-run` なので（3.2 節の規則 1）、そのまま通る。
- `local-cli-review.md` の GUARD の配線を確かめるテスト（`internal/devguard/fixpr_docs_test.go:843-866`の `TestLocalReviewGuard`）は、入力の一覧に `**GUARD**` があることと、steps 1・5・6・7 が GUARD を実行することを確かめる。LONG_RUN_CAP を足しても GUARD の文は変えないので、そのまま通る。
- `TestRemovedCommandLiterals`（`internal/devguard/fixpr_docs_test.go:818-836`）は、`fixpr.md` に `git commit -m` などの書き方がないことを確かめる。4 項の README の同期の commit を `long-run` で実行すると書くときも、この書き方を使わない。
- `internal/devguard/skills_docs_test.go:201-256`（`TestSkillsMatchCommands`） は、Antigravity のスキルの入口が `harness.md` と `harness-antigravity.md` を指すことを確かめる。ファイルの名前は変えないので、そのまま通る。
- 抽象操作の数（10）を確かめるテストはない（`*_test.go` を `harness.md`・`Abstract Operation` で検索して確かめた。当たるのは `skills_docs_test.go` のパスの参照だけである）。

## 4. エラーハンドリング設計

新しいエラー型や停止の種類は足さない。`long-run` の結果の種類ごとに、`/fixpr` の扱いを定める。停止の名前は、`fixpr.md` の Final report の今の名前と同じく英語で書く。文言は実装計画で決める（例: `stopped: finish was interrupted or its result could not be read`、`stopped: a Phase 4.5 command exceeded 30 minutes`）。

### 4.1. Phase 4（`finish`）

| `long-run` の結果 | `/fixpr` の扱い |
|---|---|
| `finished`、終了コード `2` | 今の規則で読む（`fixpr.md:881-892`。AC-05）。一行の診断は `stderr` から読む。`--body-file` なしで実行し直すときは、新しい実行ごとのディレクトリで、もう一度 `long-run`（上限なし）を使う |
| `finished`、終了コード `0` か `1` で、`stdout` が JSON として読めた | 今の規則で読む（`fixpr.md:862-880`、push は `fixpr.md:893-917`。AC-05）。`git-failed` が無視されたファイルの規則によるかは、`stderr` の一行の診断で見分ける（`fixpr.md:94-96`） |
| `finished`、終了コード `0` か `1` で、`stdout` が JSON として読めない | AC-07 で止まる（`finish` は終わっている。commit の有無は今の規則で比べる） |
| `finished`、終了コードが `0`・`1`・`2` のどれでもない | AC-07 で止まる（同上） |
| `interrupted` | AC-07 で止まる（commit の有無を比べない） |
| `capped` | 起きない（`finish` は CAP `none`） |

起動の指示は、Phase 4 の 1 項の `finish` の行の前に置き、出力を読んだ後の手順（AC-05 の差分の範囲）には入れない。指示は 1 項のすべての `finish` の呼び出し（終了コード `2` の後の実行し直しを含む）に掛かると書く。

**AC-07 の停止:** どの場合も、push・Phase 4.5・5・6 を実行せず、stage の取り消しや `git reset` も行わず、作業ツリーと git の状態をそのまま残す（AC-08）。commit の有無の比べ方は、`finish` が終わったかどうかで分ける。

- **`finished` で止まった場合**（出力を読めない、または終了コードが想定の外）: `finish` のプロセスは終わっているので、今の停止の規則（`fixpr.md:877-880`）のとおり、`git log -1` と HEAD を基準値の commit と比べ、commit ができていれば利用者に確かめて取り消すよう伝える。
- **`interrupted` で止まった場合:** この比べ方を行わない（「設計の際に決めたこと」）。

**最終報告（日本語）の要素:**

1. 停止の名前（Final report の 1 項に足す）と、当たった条件（`interrupted` のどれか、読めなかった出力、または終了コード）。
2. どの場合も: `finish` が起動した `make`・`git` のプロセスと、`git commit` のフックのプロセスが残っている可能性があり、それらが後から stage や commit を作りうること。ハーネスが `finish` のプロセスだけを止めたときは、それらは止まらない（1 章の「`fixprguard` の内部の制限時間と子のプロセス」）。
3. 次に `/fixpr` を実行する前に、ガイドの止められた後の確かめ方と片付け方に従って確かめ、片付けること。報告は、その箇所の節の番号と見出しを示す。節の番号と見出しは、0144 のガイドの変更（0144 の 02_architecture.md の 3.4 節。`finish` の節の 5 項と、8 章の表の `git-failed` の行）が `main` に入った後に実装計画で決める（要件書の「0144 との順序」）。
4. 基準値（`baseline`）の commit。利用者が確かめ方で比べるのに使う。
5. 実行ごとのディレクトリ。`finish` の標準エラーの診断が残っていれば、止まった時点を調べるのに使える。

`/runpr` から呼ばれたときは、`/runpr` が今の規則（`.claude/commands/runpr.md:572-576`）で、`/fixpr` が止まったものとして止まる（AC-09）。`runpr.md` は変えない。

### 4.2. Phase 4.5（`git commit`・ビルドチェック・CodeRabbit CLI）

| `long-run` の結果 | `/fixpr` の扱い |
|---|---|
| `finished` | 今の規則（`fixpr.md:919-1012`、`local-cli-review.md`）で読む（AC-12）。標準エラーを読む箇所は `stderr` を読む |
| `capped` | そのコマンドで Phase 4.5 の「Stops」の規則で止まる（AC-13）。その後の git・Phase 5・6 を実行しない |
| `interrupted` | 同じく「Stops」の規則で止まる（AC-14） |

**最終報告の要素（「Stops」の報告に足す）:**

1. 停止の名前と、どのコマンドか（CodeRabbit CLI、ビルドチェックのどのターゲット、どの `git commit`）、種類、実行ごとのディレクトリ。`capped` のときは、その値の「止める操作が失敗したか」（3.2 節）も示す。止める操作が失敗したときは、そのことと、止められなかったコマンド自体がまだ動いているかもしれないことを示し、次に `/fixpr` を実行する前に、そのコマンド自体のプロセスが終わったことを確かめるよう求める。2 と 3 のプロセスの確かめは、この確かめを含む。
2. 止まったのが `git commit` のとき:
   - 今の数え方（`fixpr.md:942-946`）のとおり、成功した `git commit` だけを数え、止められた `git commit` があるので数に「少なくとも」を添える。この値を今の「Unpushed commits of this phase」に使う（`fixpr.md:987-989`）。
   - 最後に通った `check` の `head` と、その後にこのフェーズで成功した `git commit` の数（止められたものを入れない。GUARD の直後に止められたときは `0`）を「少なくとも」を添えて示す。
   - フックのプロセスが残っている可能性があること（止める操作が失敗したときは、`git commit` 自体も。1 項）と、次に `/fixpr` を実行する前に、それらが終わったことを確かめること。確かめ方は、ガイドの止められた後の確かめ方（4.1 節の 3 項と同じ箇所）のうち、プロセスの確かめ方を示す。
   - `git commit` 自体とフックのプロセスが終わった後に `git log <head>..HEAD` を見て、示した数より多い commit があれば、その多い分は止められた `git commit` かフックが作った、検証されていない commit なので、確かめて取り消すこと。
   - 同じくプロセスが終わった後に、あわせて `git status` を見ること。止められた `git commit` は、stage した変更や、フックが書いた変更を作業ツリーに残しうる。残っていれば、次の `/fixpr` は `dirty-work-tree` で止まるので、確かめて取り消すか commit すること。
3. 止まったのがビルドチェックのとき: 作業ツリーに、修正のほかに、止められたターゲットが途中まで書いた変更（`make fmt` の整形など）が残りうること。今の「A fix left uncommitted」の報告（`fixpr.md:1003-1006`）に足す。あわせて、止められたターゲットが起動した子孫のプロセス（止める操作が失敗したときは、ターゲット自体も。1 項）が残り、後からファイルを書きうることと、次に `/fixpr` を実行する前にそれらが終わったことを確かめることを示す（どのプロセスが残るかは確かめていない。5 章）。
4. `long-run` を使うのは最初の `check` が通った後なので、最初の `check` より前に止まることはない。

**`fixpr.md` の「Stops」と Final report への足し方:** 「Stops」が挙げる停止（`check`・GUARD・`push-review` の停止、手順の停止、README の同期の停止、数の確かめの失敗）に、`long-run` の `capped`・`interrupted` を足す。手順（`local-cli-review.md`）の中のコマンドのものと、4 項の README の同期の `git commit` のものの両方である。Final report の 7 項（Stops to act on）は、この停止について、上の 1〜3 の要素と、今の「Unpushed commits of this phase」「The point that stopped」を示す。10 項（Local CLI review）は、この停止についても「Range the CLI did not review」を示す。

**`git commit` を数え直さない理由:** commit の数を `/fixpr` が止まった後に git で数え直すと、今の「Stops」の「Report without running git」（`fixpr.md:984-986`）に反する。hooks や config が書き換えられているかもしれない状態で git を実行しないためで、本設計もこれに従う。

## 5. セキュリティ考慮事項

- **`docs/dev/security.md` の適用:** N/A（要件書 4.2 節）。
- **新しい信頼の境界:** なし。`/fixpr` が読む `finish` の出力と終了コードは今と同じで、読む規則も変えない（AC-05）。実行ごとのディレクトリのファイルは、そのセッションが作り、そのコマンドの振り分けだけが書く。
- **開発ツールのガード（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）の維持:**
  - `finish` を待つ間、セッションは作業ツリーと git の状態を変えない（3.2 節の規則 6）。`finish` の、作業ツリーと判定した集合の一致の確認（`fixprguard_guide.md` の 7.1 節の表）の前提を保つ。
  - 実行ごとのディレクトリは作業ツリーの外に置く（`fixpr.md:110-115` の、ツールのために書くファイルの規則と同じ）。作業ツリーの中に置くと、`finish` の照合が `judged-set-changed` で止まる。
  - 前の実行のファイルを読まない（3.2 節の規則 1）。止められた `finish` の結果を、前の実行が残した成功の出力と読み違えることを防ぐ。
  - push は今までどおり `fixprguard push` と `push-review` だけで行う。
- **残余リスク:**
  - **Antigravity の外部の worktree での昇格:** `long-run` のビルドチェック（`make test` など）も、サンドボックスの外で動く（3.4 節）。`finish` は今もサンドボックスの外で同じ `make` を動かすので、サンドボックスの外で動くコードの範囲は広がらないが、承認を求められる回数は増える。
  - **外から止められた後に残るプロセス:** `finish` が `interrupted` になったとき、`finish` が起動した `make`・`git` と、`git commit` のフックのプロセスは動き続けうる。後から stage や commit を作り、その commit は `fixprguard` の commit の検証を通っていない。最終報告で知らせ、ガイドの確かめ方と片付け方へ案内する（4.1 節）。Phase 4.5 で `capped` か `interrupted` になったときも、止めるのはハーネスの停止の手段が届くプロセスだけで、子孫のプロセスは残りうる。`capped` で止める操作が失敗したときは、コマンド自体も動き続けうる（4.2 節）。どのプロセスが残るかは、ハーネスごとには確かめていない。
  - **`finish` が自分の制限時間で止まったとき:** 0144 の後、`finish` が `git commit` の 30 分で自分から止まり、終了コード `1`（`git-failed`）を返したときも、フックのプロセスが残りうる。この経路は AC-05 で今の規則のまま読むので、`git log -1` と HEAD の比べ方（`fixpr.md:877-880`）をすぐに行い、`interrupted` の場合と同じ競合が残る。0144 がガイドに書く確かめ方（0144 の 02_architecture.md の 3.4 節の 3 項）がこの場合を扱う。
  - **待つ間のセッションの終わり:** 待つ間にエージェントの応答が終わると、利用者がセッションを終えたり会話を消したり（`/clear` など）しうる。そのとき、コマンドが止められるか、結果を受け取る側がなくなり、`/fixpr` は AC-07 の案内を出せない。OpenCode では、セッションを止めると、そのセッションのバックグラウンドのシェルも止まる（1.2 節）。利用者がこれで止めたときは、案内なしにガイドの確かめ方に従う必要がある。待ち始めの表示で知らせる（3.2 節の規則 6）が、防ぎきれない。
  - **`chief` の送信:** `chief` は、待っている pane を待機中と示しうる（1.2 節の Herdr の記録）。そう示すと、人が選ぶ送信（`/runpr`、0143 の後は `/fixpr`）のほかに、自動の送信もありうる。`chief` は、PR がコンフリクトしており、全エージェント待機中で、ブランチと HEAD が PR と一致し変更がないなどの条件がそろうと、`/clear`・`/model`・`/mergemain` を自動で送る（`docs/dev/guides/chief_guide.md:135`）。
    - 条件がそろう場面: Phase 4.5 で、修正の前に CodeRabbit CLI を待つ間と、修正がなかったときの空の記録の commit の間は、作業ツリーに変更がなく HEAD が push 済みの PR の head と一致するので、この条件がそろいうる。ビルドチェックと修正の commit の間は、作業ツリーに変更があるか HEAD が PR の head より先にあるので、そろわない。
    - 起きうること: 待っている会話と記録の行が消える。空の記録の commit の間に送られたときは、`git commit` が動いている間に `/mergemain` の merge と push が走りうる。
    - 対応: `chief_guide.md` の注意は人が選ぶ送信にしか効かないので、別の issue で、自動の送信も含めて `chief` が待っている pane に送らないようにする（「設計の際に決めたこと」）。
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
    KIND -->|"interrupted"| STOPI["AC-07 で止まる<br>（比べない・片付けない）"]
    KIND -->|"finished"| CODE{"終了コードと出力"}
    CODE -->|"0・1・2 以外"| STOPF["AC-07 で止まる<br>（今の規則で commit を比べる）"]
    CODE -->|"0・1 で JSON が読めない"| STOPF
    CODE -->|"0・1 で JSON を読めた、または 2"| READ["今の規則で読む<br>（AC-05）"]
    READ --> NEXT(["push、または今の停止"])
    STOPI --> REPORT(["最終報告<br>（ガイドへの案内）"])
    STOPF --> REPORT

    class RUN,WAIT,KIND,STOPI,STOPF enhanced
    class CODE,READ,NEXT,REPORT process

    subgraph Legend["Legend"]
        L1["本タスクで足す処理"]
        L2["今の処理"]
    end
    class L1 enhanced
    class L2 process
```

Phase 4.5 は、対象のコマンドのそれぞれで同じ形になる。違いは、CAP が 30 分であることと、`capped`・`interrupted` が「Stops」の規則につながることだけなので、図は省く。

## 7. テスト戦略

### 7.1. ユニットテスト戦略

Go のコードを変えないので、新しいユニットテストはない。既存の文書テスト（3.5 節）がそのまま通ることを `make test` で確かめる。

文書テストは足さない。`CLAUDE.md` の「Testing Strategy」は、`fixprguard` の呼び出し箇所を例外として文書テストの対象にしているが、本設計は呼び出しの行を変えず、既存の `TestFixprguardCallSites` が確かめ続ける。`long-run` と LONG_RUN_CAP の文言は、文の意味を確かめることになるので文書テストにしない。

### 7.2. 統合テスト戦略

実装の後、次を実際に動かして確かめる（`manual`）。結果は実装計画の検証の記録に書く。

- **`long-run` の種類の決め方:** Claude Code・OpenCode・Antigravity のそれぞれで、手順の文言に従って `long-run` で `sleep` を実行し、3 つの種類になることを確かめる。
  - `finished`: すぐ終わる `sleep`（Antigravity ではその場で返る場合と、task になる場合の両方）。
  - `capped`: CAP を短くした場合に当たる形（試すときだけ CAP を数分に置き換える）で、CAP を超える `sleep`。
  - `interrupted`: 別の端末から `sleep` のプロセスにシグナルを送る。
- **`/fixpr` の通しの実行:** Claude Code で `/fixpr` を 1 回実行し、Phase 4 の `finish` がバックグラウンドで実行され、終わりの通知の後に push に進むことを確かめる。テスト用の PR の用意は実装計画で決める。

### 7.3. セキュリティテスト戦略

実行ごとのディレクトリが作業ツリーの外にあることと、前の実行のファイルを読まないことは、手順の文言を PR レビューで読んで確かめる（`manual`）。

### 7.4. 検証の対応

| AC | 確かめ方 |
|---|---|
| AC-01・AC-02 | 1.2 節の記録と、アダプタの `long-run` の節を読む（`manual`） |
| AC-03・AC-04・AC-06 | `harness.md` の `long-run` の規則 5〜8 を読み、7.2 節の試験の記録を読む（`manual`） |
| AC-05 | `fixpr.md` の Phase 4 のうち `finish` の出力を読んだ後の手順の差分を記録して読む（`diff`、記録した差分の読み取り。比べるパスは `.claude/commands/fixpr.md`） |
| AC-07・AC-08・AC-09 | `fixpr.md` の Phase 4 の停止と最終報告を読み、7.2 節の `interrupted` の試験の記録を読む（`manual`） |
| AC-10 | 本書の 1.2 節を読む（`manual`） |
| AC-11 | AC-02 に当たるハーネスがないこと（3.4 節）を読む（`manual`） |
| AC-12・AC-13・AC-14 | `local-cli-review.md` の LONG_RUN_CAP と、`fixpr.md` の Phase 4.5 を読み、7.2 節の `capped` の試験の記録を読む（`manual`） |
| 要件書 4.1 節 | 手順が足す遅れが終わりの通知までだけであることを読む（`manual`） |

## 8. 実装優先順位

本タスクの実装は、0144 がガイドに止められた後の確かめ方と片付け方を足し、それが `main` に入った後に行う（要件書 5 章）。実装は 1 つの PR とする。変更は文書だけで、互いに参照し合うからである。

1. **前提の確かめ:** OpenCode と Antigravity の対話のモード（pane）で、2 分を超えるバックグラウンドのコマンドを実行し、エージェントの応答が終わった後に、終わりの通知で応答が再開することを確かめる。あわせて、待つ間の Herdr の表示を記録する。再開しないハーネスがあれば、実装を止め、本書をそのハーネスについて設計し直す（1.2 節の「非対話のモードで確かめられる範囲」）。バックグラウンドの実行に有限の制限時間があると分かったハーネスも同じく、AC-02 に当たるものとして設計し直し、AC-11 の記述を足す。OpenCode では、`timeout` に 1800000 を渡したバックグラウンドの `sleep 1900` が、30 分で止められ `Command timed out` が示されることを確かめる。止められなければ、CAP の掛け方を Claude Code と同じタイマーの形に設計し直す。あわせて、各ハーネスで、利用者がバックグラウンドのコマンドを 1 つだけ止める画面の操作と、止めたときにセッションが受け取る知らせを確かめ、規則 9 の 2 の表示に足し、3.4 節の表の「利用者が自分で止める方法」を直す。そうした操作のないハーネスでは、規則 7 の答えに、止める方法がないことを書く。
2. `chief` の対応の issue を作る（「設計の際に決めたこと」）。
3. `harness.md` に `long-run` の契約と OpenCode Fallback Rules の 11 項を足し、`harness-claude.md`・`harness-antigravity.md` に `11. long-run` と規則 3・4 の例外を足す。
4. `local-cli-review.md` に LONG_RUN_CAP を足す。
5. `fixpr.md` の Phase 4・Phase 4.5・Final report を変える。ガイドの示す先の節を、0144 が足した見出しで書く。
6. `chief_guide.md` に注意を書く（ADR-0055 は本 PR で更新済み）。
7. AC-05 の差分を記録し、7.2 節の試験を行う。

## 9. 将来の拡張性

- `long-run` は、`/fixpr` 以外のコマンドも使える契約にしてある。`/mergemain` の step 7 は、`make ext-install` を前景で実行し、移されたらハーネスの停止の操作で止める形を持っており（`.claude/commands/mergemain.md:278-284`）、CAP 付きの `long-run` に置き換える候補である。`/runplan` の `make test` も候補である。適用は、必要が生じたタスクで行う（YAGNI、要件書 2.3 節）。CAP に 30 分以外の値が要るときは、そのタスクで `timer-wait` の契約とあわせて広げる。
- `chief` が待っている pane を作業中と示す対応は、別の issue で扱う。[#930](https://github.com/isseis/yt2column/issues/930) の統括エージェントと型付きの報告の仕組みでも扱いうる。
- ハーネスの版が上がって振る舞いが変わったときは、1.2 節と同じ試験をやり直し、アダプタの `long-run` を直す。

## 変更履歴

- 2026-12-02 承認（isseis、#1273）
- 2026-12-02 セッション中の再承認：3 ハーネスの手動停止の操作と通知表示（1.2 節の追確認）を 3.4 節の表に反映し、Antigravity は `idle` の通知で `status` を読んで `CANCELED` を `interrupted` とする（isseis、#1292）
- 2026-12-03 セッション中の再承認：Antigravity の最初から昇格する行を `git rev-parse --git-common-dir` で決め、CAP で止める前に利用者の停止を読み、タイマーをどの終わり方でも止める（3.2 節の規則 8、3.4 節の表）（isseis、#1292）
