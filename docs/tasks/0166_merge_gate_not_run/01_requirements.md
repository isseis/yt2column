# 要件定義書：マージの前のクロスチェックを起動できない文脈の /runpr を止め、Claude Code で走らせる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-16 |
| Review date | - |
| Reviewer | - |
| Comments | 決定の変更で draft に戻した：staff の Claude Code の runpr の手順に進む条件を、判定のツールの `merge-gate` でなく、runpr の手順の依頼の間に人への質問がなかったことで決め、起動できるかをどちらかの役割で決める（AC-10） |

## 1. 概要 (Overview)

**目的:** 本書は、PR を作成した後の修正のラウンドで書かれた範囲を、マージの前にクロスチェックの部分レビューへ通すための要件を定める（判定の失敗と head の違い、起動できる文脈でマージの前のクロスチェックが `not run` になったときを除く。2.1 節）。具体的には、次の 3 点を定める。

-   マージの前のクロスチェック（merge gate）のワーカーを起動できない文脈（3.1 節で定義）で走る `/runpr` が、見ていないコミットがあるときに、マージの前のクロスチェックに入る前に止まること。
-   Claude Code で走る `/runpr` のマージの前のクロスチェックは今のとおり走り、走らなかったときも今のとおり記録して進むこと。
-   staff が、止まった `/runpr` の後に、Claude Code の pane へ `/runpr` を送ること。

対応 issue: [#1427](https://github.com/isseis/yt2column/issues/1427)（関連: [#1104](https://github.com/isseis/yt2column/issues/1104)・[#1326](https://github.com/isseis/yt2column/issues/1326)・[#1288](https://github.com/isseis/yt2column/issues/1288)（タスク 0151）・[#1360](https://github.com/isseis/yt2column/issues/1360)・[#1433](https://github.com/isseis/yt2column/issues/1433)（直した後の測定））

**背景:**

issue #1427 は、CodeRabbit が Web でレビューした 24 PR（#1322〜#1422）で、直した指摘 86 件のうち 11〜12 件が、修正のラウンドで書かれた後にどのレビューも見ていない範囲にあったと報告する。その範囲は、マージの前のクロスチェック（`.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」）が見るはずだったが、記録は `not run` だった。9 PR に `not run` の範囲があった。

本書を書くにあたって、issue の「やること 1」（原因を調べる）を次のとおり下調べした。

-   **`agent-cannot-call` の経路:** 送り先の表の `runpr` の行は、OpenCode（`DeepSeek V4.1 Flash 1017 OpenCode Go`）である（`.claude/commands/_context.md:191`）。staff も、この行の pane へ `/runpr` を送る（[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の F-002）。OpenCode には `pinned-worker` がない（`.claude/commands/_lib/harness.md:259`）。そのため、OpenCode で走る `/runpr` のマージの前のクロスチェックは、起動の手順のステップ 2 の表の 2 行目に当たり、必ず `not run agent-cannot-call` になる（`.claude/commands/_lib/cross-check-review.md:261`・`:789-791`）。`/runpr` は、その記録の commit を push して進む（`.claude/commands/runpr.md:909-915`）。これは [ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定 8 が「起動できないハーネスでは引き継がない」と決めた振る舞いである。
-   **記録を書いたエージェント:** issue の表にある `not run` の記録の commit（#1350・#1352・#1353・#1358・#1373・#1389・#1397・#1413 のマージの前のクロスチェックの記録）には、どれも `Co-Authored-By: Claude …` の行がない。一方、同じ PR で後からマージの前のクロスチェックが `run` になった commit（#1350 の `11535e97df`、#1373 の `732adea6ac`、#1413 の `daf990b8c0`）には、どれもその行がある。このリポジトリの Claude Code のセッションは commit にその行を付けて書くので、`not run` の記録はすべて Claude Code でないエージェント（送り先の表から見て OpenCode）が書いたと推せる。
-   **`unavailable` が 0〜8 秒で返った記録:** #1351・#1352・#1353 の `unavailable` の記録（`0s`・`2s`・`8s`）にも、`Co-Authored-By` の行がない。`unavailable` は、モデルがないか割り当てを使い切ったとき、または起動を 2 回試みてどちらもエラーか利用上限で終わったときの理由である（`.claude/commands/_lib/cross-check-review.md` の「Entry 2: collection」のステップ 3 と「Record lines」）。OpenCode は起動できないので、本来は `agent-cannot-call` と記録するはずである。理由を誤って記録した可能性が高い。ただし、OpenCode のセッションの記録（`~/.local/share/opencode` の DB とログ）には当時の会話が残っておらず、確かめられなかった。設計で確かめる（[design_handoff.md](design_handoff.md) の H-01）。設計での確かめでは、突き合わせた記録は Antigravity の軽い側のワーカーが書いたもので、理由は正しかった。#1352 の記録は Claude の利用上限で起動に失敗したときのもので、#1353 の記録を書いたセッションは特定していない（[02_architecture.md](02_architecture.md) の 1.2 節、[#1439](https://github.com/isseis/yt2column/issues/1439)）。
-   **人が Claude Code で走らせ直した PR:** #1350・#1373・#1413 では、`not run` の後に人が Claude Code で `/runpr` を走らせ、マージの前のクロスチェックが `run` になった。#1373 では 6 件、#1413 では 6 件を直した。

**本書の記述範囲:** 本書は、次の事項を定める。

-   起動できない文脈の `/runpr` が止まる条件、止まるときにしないこと、報告。
-   Claude Code で走る `/runpr` のマージの前のクロスチェックで、変えないこと。
-   staff が Claude Code の pane へ `/runpr` を送る条件、送り先、止まる条件。
-   送り先の表に足す行。

次の事項は `02_architecture.md` で決める。

-   起動できない文脈を `/runpr` がどう見分けるか（判定を `runpr.md` の手順に置くか、判定のツールに置くか）。
-   staff のツールが、Claude Code の runpr の手順の条件を、ワーカーの報告の文でなく、ツールが読める状態からどう決めるか。
-   送り先の表に足す行の名前、chief と staff の表の読み取りの変え方。
-   `/runpr` の報告と、staff の止まった理由の種類の名前と形。

設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1427 で決めたこと:**

-   **修正のラウンドの範囲を、マージの前に確実にクロスチェックへ通す:** 走らせないか、止めるか、`/crosscheck` を促すか、`unavailable` で走らせ直すかを、このタスクで決める。
    -   理由: CodeRabbit の PR レビューには 1 時間 5 回の上限があり、すべての修正には走らせられない。そのため、`not run` の範囲はレビューされないまま残りやすい。
-   **範囲外:** CodeRabbit（Web）のレビューの使い方と、幅を見るレビューの追加。文書の PR を開く前の Antigravity の引き継ぎ（今のとおり `/crosscheck` で埋める）。

**要件定義の際に決めたこと（2026-12-16）:**

-   **プロセス:** 完全プロセスをとる。
    -   理由: [ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定と [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定を変え、`/runpr`・マージの前のクロスチェック・staff のツール・送り先の表の 4 か所に及ぶためである。staff の Claude Code への送信は新しい仕組みであり、`unavailable` の原因の確かめも設計に残る。
    -   除外の判断: 除外に当たらない。`docs/dev/security.md` の規則と前提、`fixprguard`・`mergepr` の信頼境界、外部の依存のどれも変えないためである。staff が送る入力は、[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-13 の範囲から広げない（F-003）。
    -   レビューの関門との関係: この変更は、マージの前のクロスチェックを走らせる条件を変えるので、[ADR-0013](../../dev/adr/0013-review-setup.md) のレビューの関門（PR レビューを勧めるかを決める仕組み）の一覧に当たる。除外の判断が見る開発ツールの信頼境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）とは別のものである。関門に当たる変更の PR については、マージの質問が PR レビューを勧める（エスカレーションの基準）。
    -   ADR: なし。プロセスの選択はこのタスクの中で閉じるためである。
-   **起動できない文脈の `/runpr` は、マージの前のクロスチェックの前で止まる（F-001）:** 見ていないコミットがあるときは、マージの質問に進まず、Claude Code で `/runpr` を走らせるよう示して止まる。
    -   理由: 記録して進む今の形では、ふだんの送り先である OpenCode の `/runpr` で、修正のラウンドの範囲が必ず見られないまま残る。ADR-0050 がこの形を退けた理由は、2 つあった。1 つ目の「ほぼすべての PR で止まる」は、issue #1427 の結果をもって受け入れる。2 つ目の「引き継ぎ先でも `not run` なら抜け出せない」は、Claude Code での `not run` では止まらない（F-002）ことで避ける。
    -   採らなかった案: 送り先の表の `runpr` の行を Claude Code に変える案は、`/runpr` の全体（待機、スレッドの処理）が Claude の枠を使い、staff の前提（ADR-0058 の背景の「`/runpr` は OpenCode・Flash で進める」）も変わる。止めずにマージの質問で `/crosscheck` か Claude Code の `/runpr` を勧める案は、今の表示を強めるだけで、確実にならない。
    -   ADR: [ADR-0050](../../dev/adr/0050-fable-partial-review.md) を更新する（論点 12、決定 10）。決定 8 の「走らないとき」を変えるためである。同じ振る舞いを述べる [ADR-0013](../../dev/adr/0013-review-setup.md) の決定 3 と「結果」、[ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 1（OpenCode でクロスチェックを `not run` と記録する）も更新する。ADR-0055 には論点 3 と決定 6 を足す。同じ振る舞いを前提にする [ADR-0042](../../dev/adr/0042-implementation-model-tiers.md) の記述も直す。
-   **止める文脈は、起動できない文脈のすべてとする（F-001）:** OpenCode と、重い側の PR を Antigravity で走らせた `/runpr` の両方で止まる。決めるのは、起動の手順のステップ 2 の表に当たるかであり、ハーネスの名前ではない。
    -   理由: 表の行だけで決まり、どちらの文脈でも修正のラウンドの範囲を見ずに残すことは同じだからである。
    -   ADR: ADR-0050 の更新に含める。
-   **止まるときは、記録の commit を作らず、push もしない（F-001）:** 今の `not run agent-cannot-call` の記録は範囲を「見た」に数えないので、作っても次の判定は変わらない。
    -   理由: 記録を作ると、push と CI の 1 回が増える。この文脈で `unavailable` を誤って記録することもなくなる。
    -   ADR: ADR-0050 の更新に含める。
-   **起動できない文脈でも、判定の失敗と head の違いでは今のとおり進む（F-001 の AC-03）:** `merge-gate` の判定が失敗したとき（ビルドの失敗を除く）と、作業ツリーの `HEAD` が PR の head と違うときは、止まらずに今のとおりエスカレーションとマージの質問に進む。このとき COVERAGE は `PARTIAL` になる。OpenCode ではエスカレーションの判定が走らないので、マージの質問は PR レビューを勧める。エスカレーションの判定が走る文脈（重い側の PR の Antigravity）では、判定が `skip` を返すと PR レビューを勧めずに `マージ` を勧めうる。
    -   理由: Claude Code でもこの 2 つではマージの前のクロスチェックを走らせないので、止めて Claude Code で走らせ直しても、多くは同じ結果になる（判定の失敗が起動できない文脈のセッションに由来するときは、Claude Code では走りうる）。見ていないコミットが PR レビューを勧められずにマージの質問に進みうる危険を受け入れる（4.3 節）。
    -   ADR: ADR-0050 の更新に含める（[ADR-0013](../../dev/adr/0013-review-setup.md) の「結果」にも書く）。
-   **Claude Code で走るマージの前のクロスチェックが `not run` になったときは、今のとおり記録して進む（F-002）:** モデルがない、時間切れ、別のモデル、読めない出力、当たる箇所がない、のどれでも止まらない。
    -   理由: 止めると、ADR-0050 が退けた「抜け出せない」状態に戻る。
    -   ADR: ADR-0050 の更新に含める。
-   **staff は、止まった `/runpr` の後に、Claude Code の pane へ `/runpr` を送る（F-003）:** 人が pane を移らずに済むようにする。
    -   理由: staff の `/runpr` は OpenCode の pane へ送られるので、見ていないコミットがある PR のほとんどで止まる。そのたびにワークフローを止めて人に渡すと、staff の利点（人の往復を減らす）が失われる。
    -   採らなかった案: staff がワークフローを止めて、Claude Code で `/runpr` を走らせるよう示す案は、staff の作りを変えずに済むが、人の手間が残る。
    -   ADR: [ADR-0058](../../dev/adr/0058-staff-workflow.md) を更新する（論点 13、決定 10）。staff の runpr のワークフローの手順と送り先を変えるためである。
-   **Claude Code の runpr の手順の送り先は、Claude Code の `opus`・effort `medium` とし、送り先の表に行を足す（F-003）:**
    -   理由: このセッションは、待機、トリアージ、直し、マージの質問を行う。重い側の PR と `high` の PR では、Fable か Opus のワーカーの指摘を判断して直すことになる。[ADR-0042](../../dev/adr/0042-implementation-model-tiers.md) の決定 3 は、`high` と `standard+high-review` の PR の指摘を上位役割のモデルで直すと決めており、`/fixpr` の送り先の表でも、それらの PR と文書の PR は `opus` である。この手順は見ていないコミットがあるときだけ走るので、増える費用は限られる。初めは `sonnet` としたが、クロスチェックの部分レビューの指摘を受けて改めた。
    -   採らなかった案: `sonnet` は費用が少ないが、上位役割でない標準役割のモデルがそれらの指摘を判断して直すことになる。PR の種類で行を分けて重い側と `high` の PR だけを `opus` にする案は、表の行が 2 つになり、chief と staff の読み取りが増える。
    -   ADR: ADR-0058 の更新に含める。行の値は `_context.md` が持つ。
-   **Claude Code の runpr の手順の後に再び `/runpr` を送るときも、毎回まず `runpr` の行へ送る（F-003）:** Claude Code へ送るのは、`runpr` の行の pane の `/runpr` が F-001 のとおり止まったときだけである。
    -   理由: 見ていないコミットがない `/runpr` は、OpenCode の費用で済むためである。
    -   採らなかった案: 一度 Claude Code へ送った PR の以後の `/runpr` をすべて Claude Code へ送る案は、費用が増える。
    -   ADR: ADR-0058 の更新に含める。
-   **`runpr` の行の `/runpr` がほかの理由でマージせずに終わったときも、Claude Code の runpr の手順に進みうることを受け入れる（F-003 の AC-10）:** CI の失敗、CI の待機の上限、判定のツールのビルドの失敗などで止まったときも、AC-10 の条件が成り立てば、staff は Claude Code へ `/runpr` を送る。その `/runpr` も同じ理由で止まる。
    -   理由: staff はワーカーの報告の文を読まないので、状態から見分けるには PR の head の CI などを読む必要があり、staff が読む GitHub の状態と `/staff` が承認する操作を広げることになる。続けて Claude Code へは送らない（AC-11）ので、無駄は Claude Code の `/runpr` の 1 回に限られ、ほかの理由で止まる場合はどのみち人の手当てが必要である。
    -   ADR: ADR-0058 の更新に含める（「結果」に書く）。
-   **人がマージの質問で「マージしない」と答えた後の扱い（F-003 の AC-10）:** 設計の際に変えた。今の決定は、下の「設計の際の決定変更（2026-12-17）」のとおり、質問の待ちの記録があれば送らない。
-   **chief が人の選択で送る `/runpr` が F-001 で止まり続けることを受け入れる（2.3 節）:** chief は F-001 で止まった PR にも、`runpr` の行の pane への `/runpr` を勧め続ける。
    -   理由: staff と違い、送るかどうかを人がその場で決めるので、自動で Claude Code へ送る必要が小さい。staff を使えば人の手間は減る。chief を変えると、このタスクの範囲が chief の提案の規則まで広がる。
    -   ADR: なし。chief の提案の規則を変えず、このタスクの中で閉じるためである。
-   **送れる Claude Code の pane がないときは、staff はワークフローを止めて理由を示す（F-003）:**
    -   理由: [0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-18 の「送り先の pane を選べない」と同じ形にし、止まる理由の種類を増やさないためである。
    -   採らなかった案: pane が送れる状態になるまで待ち続ける案は、pane を作るのが人なので、待っても人が手を動かすまで状況が変わらない。
    -   ADR: ADR-0058 の更新に含める。
-   **直した後の測定（issue の「やること 3」）は、別の issue（[#1433](https://github.com/isseis/yt2column/issues/1433)）で扱う:** このタスクの最後の PR の後、マージされた数本の PR で、マージの前のクロスチェックが `not run` になった範囲の数を数えて比べる。
    -   理由: 測定は実装が `main` に入った後の PR を待つので、このタスクを実装の完了で閉じられるようにするためである。
    -   ADR: なし。測定はプロセスの判断に影響せず、ほかのタスクを縛らないためである。
    -   起こし方: 要件定義の PR を開いた後に、人の承認を得て起こした。

**設計の際の決定変更（2026-12-17）:**

-   **staff は、判定のツールを呼ばず、runpr の手順の依頼の間に人への質問がなかったことで Claude Code の runpr の手順に進む（F-003 の AC-10）:** staff の依頼の送り先が起動できない文脈のエージェントかは、PR の種類の役割でなく、重い側と軽い側のどちらかの役割のワーカーを起動できないかで決める。
    -   理由: F-001 で止まる `/runpr` は、人に質問をしない（AC-01）。一方、マージの質問に人が「マージしない」と答えた `/runpr` は、質問をしている。staff は、ワーカーが質問で止まるたびに、自分で待ちの記録を書く（[0149 設計書](../0149_staff_workflow/02_architecture.md) の 3.6 節）。そのため、この記録から、止まった `/runpr` をふつうは送り漏らさず、人が断ったマージをふつうは聞き直さない判定ができる。例外は下の「余分に送るとき」と「送り漏れるとき」に挙げる。判定のツールを使う案には、次の問題がある。
        -   `runpr.md` と同じ元から引数を求めると、手動の PR レビューの状態（GitHub）、計画書の PR、PR の種類を Go で読み直すことになり、`runpr.md` の文と実装が二重になる。
        -   最も保守的な引数（`LAST_REVIEWED` は `none`、PLAN は空、SIDE は `heavy`）で呼ぶと、軽い側の PR と実装の PR では条件がほとんど常に成り立つ。人が断ったマージを、そのたびに Claude Code で聞き直すことになる。PLAN を空にすると、記録だけの commit の数え方が変わり、送るべきときに送らない場合も狭く残る。
        -   どちらの案でも、インストールされた staff のツールが判定のツールをビルドして走らせることになる。今の規則（`docs/dev/conventions/dev_tools.md` の「Main-built tools」）は、それを手順にしか認めていない。
    -   採らなかった案: 判定のツールの `merge-gate` のモードの出力で決める案（この変更の前の AC-10、`runpr.md` と同じ元の引数でも、最も保守的な引数でも）。
    -   余分に送るとき: `runpr` の行の `/runpr` が、質問をせずにマージしないまま終わったとき（CI の失敗などで止まったとき）。Claude Code の `/runpr` も同じ理由で止まり、続けては送らない（AC-11）。staff が pane を読む間隔（5 秒）より早く人がマージの質問に答えたときと、OpenCode のセッションが質問を番号つきの選択肢の平文で尋ねて手番を終えたとき（`.claude/commands/_lib/harness.md` の「OpenCode Fallback Rules」の 1）も、待ちの記録が残らず送る。後者では、OpenCode の pane の質問が答えられないまま、Claude Code の `/runpr` が同じ PR で走る。
    -   送り漏れるとき: 同じ依頼の間に、F-001 で止まる前に別の質問（ワークスペースのほかの pane の質問を含む）があったとき。staff は今のとおり `runpr_no_merge` で止まり、人が Claude Code で `/runpr <PR>` を走らせる。
    -   ADR: [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 10 を更新する。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   PR を作成した後の修正のラウンドで書かれ、どのレビューも見ていないコミットが、マージの前のクロスチェックを経ずにマージの質問へ進まないようにする。ただし、`merge-gate` の判定が失敗したときと、作業ツリーの `HEAD` が PR の head と違うときは除く。また、起動できる文脈（Claude Code など）でマージの前のクロスチェックが `not run` になったときは、今のとおり記録してマージの質問へ進む（AC-08）。どちらも 1 節の「要件定義の際に決めたこと」による。
-   staff のワークフローでは、人が pane を移らずに、Claude Code でマージの前のクロスチェックを走らせる。

### 2.2. スコープ (In Scope)

-   `runpr.md` と `_lib/cross-check-review.md` の、起動できない文脈でのマージの前のクロスチェックの扱い（F-001・F-002）。
-   staff の runpr のワークフローの、Claude Code の pane への `/runpr` の送信（F-003）。
-   送り先の表への行の追加と、それを読む chief と staff のツール（F-003）。
-   今の振る舞いを述べる文書の更新（F-004）。

### 2.3. スコープ外 (Out of Scope)

-   **CodeRabbit（Web）のレビューの使い方と、幅を見るレビューの追加。** issue #1427 が別の issue で扱うとするためである。
-   **文書の PR を開く前の Antigravity の引き継ぎ。** 今のとおり `/crosscheck` で埋める（issue #1427 の範囲外）。
-   **直した後の測定。** 別の issue（[#1433](https://github.com/isseis/yt2column/issues/1433)）で扱う（1 節の「要件定義の際に決めたこと」）。
-   **Claude Code の `unavailable` の走らせ直しを増やすこと。** 今の手順は、1 回の起動がエラーか利用上限で終わると、同じ 30 分の中でもう 1 回起動する（`.claude/commands/_lib/cross-check-review.md` の「Entry 2: collection」のステップ 3）。設計での確かめでは、突き合わせた 0〜8 秒の `unavailable` は Antigravity の軽い側の記録と分かった（1 節の背景）。F-001 で、起動できない文脈の `/runpr` はマージの前のクロスチェックの記録を書かなくなる。PR を開く前の部分レビューの記録は変わらない。Claude Code の記録ではなかったので、走らせ直しは増やさない。Antigravity の軽い側の範囲は [#1439](https://github.com/isseis/yt2column/issues/1439) で扱う。
-   **chief が人の選択で送る `/runpr`。** chief の PR の詳細で人が `/runpr` を送ると選んだとき、送り先は今のとおり `runpr` の行である。その `/runpr` が F-001 で止まったら、人は報告に従って Claude Code で `/runpr` を走らせる。chief が同じ PR に再び `runpr` の行への `/runpr` を提案し、人が選べば同じく止まる。この繰り返しを受け入れる（1 節の「要件定義の際に決めたこと」）。
-   **送り先の表の `runpr` の行の値。** 変えない（1 節の「要件定義の際に決めたこと」）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

本書の「起動できない文脈」とは、`/runpr` を走らせているハーネスとセッションが、PR の種類の役割のマージの前のクロスチェックのワーカーを起動できない文脈をいう。起動の手順のステップ 2 の表（`.claude/commands/_lib/cross-check-review.md:260-261`）のどちらかの行に当たる文脈であり、OpenCode の `/runpr`、重い側の PR（`/mkreq`・`/mkarch` の PR）を Antigravity で走らせた `/runpr`、アダプタがワーカーを起動できない文脈（入れ子の `invoke_subagent` など）の `/runpr` がこれに当たる。

本書の「見ていないコミットがある」とは、`/runpr` のステップ 3 の「Merge gate」の条件（`.claude/commands/runpr.md:842-876`）がすべて成り立ち、マージの前のクロスチェックを走らせる場面に当たることをいう。判定のツールの `merge-gate` のモードが `REVIEW` か `WHOLE` を出し、ほかの条件（待っている手動の PR レビューがない、`LAST_REVIEWED` が head より前、この実行でまだ走らせていない、作業ツリーの `HEAD` が PR の head と一致）も成り立つときである。

#### F-001: 起動できない文脈の `/runpr` は、マージの前のクロスチェックの前で止まる

**Acceptance Criteria**:
- **AC-01**: 起動できない文脈で走る `/runpr` は、見ていないコミットがあるとき、マージの前のクロスチェックの基準をとる前（`fixprguard review-begin` を呼ぶ前）に止まる。止まるときは、記録の commit を作らず、push せず、マージの質問を尋ねず、マージしない。PR の説明、スレッド、コメントに何も書き込まない。
- **AC-02**: AC-01 で止まった `/runpr` の報告は、次の 3 つを示す。この文脈ではマージの前のクロスチェックのワーカーを起動できないこと。見ていないコミットがあるので止まったこと。Claude Code で `/runpr <PR>` を走らせるとマージの前のクロスチェックが走ること。報告の `NEXT` の行は、chief がそれを読んで自動送信を止めたり誤った命令を送ったりしない形にする（今の `NEXT` は、マージの後に勧める命令か `なし` だけを示す。`.claude/commands/runpr.md` の NEXT の定義）。形は設計で決める（H-05）。
- **AC-03**: 起動できない文脈で走る `/runpr` でも、見ていないコミットがないときの振る舞いは今と変わらない。`merge-gate` のモードが `SKIP none` か `SKIP own-fixes` を出したとき、ステップ 3 の「Merge gate」のほかの条件が成り立たないとき、`merge-gate` の判定が失敗したとき（ビルドの失敗を除く）は、今のとおりエスカレーションとマージの質問に進む。
- **AC-04**: staff の `/runpr`（`/runpr <PR> --staff`）も、AC-01 と AC-02 のとおり止まる。
- **AC-05**: 起動できない文脈に当たらない `/runpr`（Claude Code の `/runpr`、軽い側の PR を `swarm` でワーカーを起動できる Antigravity で走らせた `/runpr` など）の振る舞いは、AC-01 では変わらない。
- **AC-06**: 起動できない文脈の `/runpr` は、どの経路でも、マージの前のクロスチェックの `not run … (agent-cannot-call)` の記録と、ワーカーを起動していない `unavailable` の記録を書かない。`fixprguard review-begin` の後にワーカーを起動できないと分かったとき（`.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」のステップ 3）も、記録の commit を作らず、push もマージの質問もせずに、AC-02 のとおり報告して止まる。

#### F-002: 起動できる文脈のマージの前のクロスチェックは今のとおり走り、走らなかったときも進む

**Acceptance Criteria**:
- **AC-07**: AC-01 で止まった後に、同じ PR の head で、判定に使うレビューの状態（`LAST_REVIEWED` と、待っている手動の PR レビュー）も止まる前と変わらないまま Claude Code の `/runpr` を走らせると、マージの前のクロスチェックは、止まった `/runpr` が見るはずだった範囲を見る。止まった `/runpr` が記録を残さないので、`merge-gate` のモードが出す範囲は、止まる前と同じである。止まった後に別の手動の PR レビューが終わって `LAST_REVIEWED` が進んだときは、この AC の対象外であり、マージの前のクロスチェックを走らせるかは 3.1 節の「見ていないコミットがある」の条件のとおりに決まる。
- **AC-08**: 起動できない文脈に当たらない `/runpr`（Claude Code など）で走るマージの前のクロスチェックが `not run` になったとき（理由が `unavailable`・`timeout`・`wrong-model`・`unreadable`・`no-target` のどれでも）、`/runpr` は今のとおり記録の commit を作って push し、エスカレーションとマージの質問に進む。止まらない。

#### F-003: staff は、止まった `/runpr` の後に、Claude Code の pane へ `/runpr` を送る

**Acceptance Criteria**:
- **AC-09**: 送り先の表（`.claude/commands/_context.md` の「Command routing」）に、Claude Code の runpr の手順の行が 1 行足される。エージェントは Claude Code、モデルは `opus`、effort は `medium` である。足した後の表を、chief と staff のツールは読める。行が欠けているか 2 回現れる表は、今のほかの行と同じく読めないものとして扱い、chief と staff は何も送らない。
- **AC-10**: staff の runpr の手順の依頼が終わったとき（終わったことの定義は [0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-08a）、次のすべてに当たれば、staff の次の手順は、AC-09 の行の pane への staff の `/runpr` の依頼（以下、Claude Code の runpr の手順）になる。
    -   その依頼の記録の送り先のエージェント（`agent`）のハーネスが、`_context.md` の「Harness model mapping」で、重い側（`cross-check`）と軽い側（`cross-check-light`）のどちらかの役割のワーカーを起動できない（その役割の行がないか、`Launch` が `none`）。
    -   PR が開いていて、未解決のスレッドがない。
    -   その依頼の間に、staff がワーカーの質問で止まったことの記録（待ちの記録、[0149 設計書](../0149_staff_workflow/02_architecture.md) の 3.6 節）がない（1 節の「設計の際の決定変更」）。記録を読めないときは、「読めない」でワークフローを止める（[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-28）。

    staff のツールは、この判定を GitHub の状態、`origin/main` の `_context.md`、staff の記録から行い、ワーカーの報告の文では決めない。`runpr` の行の `/runpr` が F-001 と違う理由（CI の失敗など）で、質問をせずにマージしないまま終わったときも、条件が成り立てば Claude Code の runpr の手順になる（1 節の「設計の際の決定変更」）。当たらないときは、[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-09 のとおりに次の手順を決める。
- **AC-11**: Claude Code の runpr の手順の依頼が終わったときの次の手順は、[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-09 のとおりに決まる。Claude Code の runpr の手順の直後に、もう一度 Claude Code の runpr の手順になることはない。
- **AC-12**: fixpr の手順の後に runpr の手順へ進むときは、Claude Code の runpr の手順の後であっても、今のとおり `runpr` の行の pane へ送る。
- **AC-13**: Claude Code の runpr の手順の送信には、[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の F-003 の規則（送る入力の範囲、pane を空にしてモデルと effort を確かめること、送る前の待ち受け、人の入力の確かめ、送れたかが分からない送信、送り先の pane の選び方）と 0149 の AC-11 のガード（起動の後に定義が変わっていないこと、worktree に変更がないこと）をそのまま当てる。送る入力は、0149 の AC-13 の範囲（`/clear`・`/model`・`/effort <effort>`・staff の `/runpr`）を超えない。
- **AC-14**: Claude Code の runpr の手順で、送れる Claude Code の pane を選べないとき（staff の pane を除いて Claude Code の pane がちょうど 1 つでない）は、staff は送らずに、[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-27 の「送り先の pane を選べない」を理由にワークフローを止め、staff の pane に、Claude Code で `/runpr <PR>` を走らせるよう示す。
- **AC-15**: staff の pane の表示と依頼の記録（[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の F-007）で、Claude Code の runpr の手順の依頼は、runpr の手順の依頼と見分けられる。
- **AC-16**: 1 回のワークフローで送る Claude Code の runpr の手順の依頼は、[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-24 の `/fixpr` の上限には数えない。Claude Code の runpr の手順は runpr の手順の後にしか来ず（AC-10）、続けて 2 回にはならないので（AC-11）、その回数は runpr の手順の回数を超えない。

#### F-004: 今の振る舞いを述べる文書

**Acceptance Criteria**:
- **AC-17**: 次の文書の、起動できない文脈でのマージの前のクロスチェックと staff の runpr のワークフローの記述が、F-001〜F-003 の振る舞いに合う。
    -   `docs/dev/guides/review_system.md`（レビューの概要。`CLAUDE.md` の「Review System」が、概要の事実を変える PR に同じ PR での更新を求める）。
    -   `docs/dev/guides/chief_guide.md` の staff の章。
    -   [ADR-0050](../../dev/adr/0050-fable-partial-review.md) の「結果」の「OpenCode」の項、[ADR-0013](../../dev/adr/0013-review-setup.md) の決定 3 と「結果」、[ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 1、[ADR-0042](../../dev/adr/0042-implementation-model-tiers.md) の、上位モデルのレビューの直しを見るレビューについての記述。
    -   `CLAUDE.md` の「Claude Commands」の、起動できないハーネスでマージの前のクロスチェックが `not run` を記録するという記述。
    -   `.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」のステップ 3 の `agent-cannot-call` の扱い、`.claude/commands/_lib/harness.md` の「OpenCode Fallback Rules」の 8、`.claude/commands/_lib/harness-antigravity.md` の merge gate で起動できないときの扱い（重い側の `Launch` `none` と、`swarm` を宣言していないセッション）。
    -   `.claude/commands/_lib/cross-check-review.md` の起動の手順のステップ 2 の表（マージの前のクロスチェックがそこに来るという記述）と「Record lines」の `agent-cannot-call` の説明。
    -   staff の仕様と手順: `docs/dev/chief_architecture.md` の staff のワークフローの手順、`next` の値、止まる理由、staff が読む入力の記述と、`.claude/commands/staff.md` の止まる理由の表。
    -   送り先の表の行の数を述べる記述: `.claude/commands/_context.md` の「Command routing」の注記と、`docs/dev/guides/chief_guide.md` の同じ記述。
    -   [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 3 の、ワークフローの手順を述べる記述。
    -   `docs/translation_glossary.md`: 「起動できない文脈」と「Claude Code の runpr の手順」を足し、「runpr のワークフロー」の項を 3 つの手順に改める。
- **AC-18**: `runpr.md` のステップ 3 の「Merge gate」の「Back」の、起動できないハーネスで記録して進むという記述（`.claude/commands/runpr.md:912-915`）は、F-001 の振る舞いに置き換わる。マージの質問の要約の `未実施・agent-cannot-call` の表示（`.claude/commands/runpr.md:1455-1464`）は、ブランチに残る古い記録を示すために残してよい。種類 17 の「Claude Code で /runpr を走らせると実行される」の添え書き（`.claude/commands/runpr.md:1470-1472`）は、F-001 で止まる今の実行には当たらなくなるので、F-001 に合わせる。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   見ていないコミットがある PR では、`runpr` の行の `/runpr` が止まった後に、Claude Code の `/runpr`（`opus`）がもう 1 回走る。待機とマージの質問の分だけ、Claude の枠の消費が増える。マージの前のクロスチェックのワーカーの費用は、今の Claude Code での実行と変わらない。この費用を受け入れる。

### 4.2. セキュリティ (Security)

-   `docs/dev/security.md` の条件付きの指針の対象（製品が外部のコマンドを起動する、API キーを扱う、キャッシュを読み書きする、LLM API へ送る、信頼できない文を埋め込む）には当たらない。変えるのは開発のコマンドと staff のツールだけで、製品のコードは変えない。開発ツールについて、次のことを求める。
-   **staff が送る入力:** [0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-13 の範囲から広げず、送る前の確かめと定義のガードもそのまま当てる（AC-13）。
-   **staff のツールが読む値:** Claude Code の runpr の手順の判定のために読む値（GitHub の応答、`_context.md` の「Harness model mapping」、staff の記録）は、0149 の 4.2 節の受け付ける形に従う。形に合わない値は広く解釈せずに「読めない」でワークフローを止める（0149 の AC-28）。「Harness model mapping」は、送り先の表と同じく `origin/main` の版を読み、作業ツリーの版を使わない。レビューされるブランチの変更で判定を変えられないようにするためである。
-   **ネットワークの操作の承認:** staff のツールが Claude Code の runpr の手順の判定のために、今の `/staff` が承認する操作（`CLAUDE.md` の「Tool Execution Safety」の `/staff` の項）の外のネットワークの読み取りを必要とするときは、同じ PR でその項に足す。書き込みは足さない。
-   **レビューの関門:** この変更は [ADR-0013](../../dev/adr/0013-review-setup.md) のレビューの関門の一覧（マージの前のクロスチェックを走らせる条件）に当たる。関門を変えるこのタスクの PR は、マージの質問で PR レビューを勧められる対象になる（エスカレーションの基準 4）。
-   **マージの前のクロスチェックのガード:** `review-begin`・`review-check`・`review-push` は変えない。AC-01 で止まる `/runpr` は、それらを呼ぶ前に止まる。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   **見分けの誤り:** 起動できない文脈を誤って「起動できる」と読むと、`/runpr` は `fixprguard review-begin` に進むが、ワーカーを起動する段で起動できないと分かり、AC-06 のとおり記録せずに止まる。誤って「起動できない」と読むと、`/runpr` が止まり、Claude Code での実行を求める。後者は人の手間を増やすが、見ていないコミットを残さない。`/runpr` は、ハーネスの判定（`.claude/commands/_lib/harness.md` の「Deterministic Harness Detection」）と「Harness model mapping」から決める。staff は、依頼の記録の送り先のエージェント（`agent`）と「Harness model mapping」から決める。どちらも推しはかって広げない。
-   **残る穴:** `merge-gate` の判定が失敗したときと、作業ツリーの `HEAD` が PR の head と違うときは、起動できない文脈でもマージの前のクロスチェックを経ずにマージの質問へ進む。OpenCode では PR レビューを勧めるが、エスカレーションの判定が走る文脈では勧めないこともある。この危険を受け入れる（1 節の「要件定義の際に決めたこと」）。
-   **staff の無駄な実行:** `runpr` の行の `/runpr` が F-001 と違う理由で、質問をせずにマージしないまま終わったとき（CI の失敗など）も、Claude Code の runpr の手順に進む。無駄は 1 回の `/runpr` に限られる（AC-11）。人がマージの質問で「マージしない」と答えたときは、質問の待ちの記録があるので進まない。ただし、staff が pane を読む間隔（5 秒）より早く人が答えたときと、OpenCode のセッションが質問を番号つきの選択肢の平文で尋ねて手番を終えたとき（`.claude/commands/_lib/harness.md` の「OpenCode Fallback Rules」の 1）は、記録が残らず進む。後者では、OpenCode の pane の質問が答えられないまま、Claude Code の `/runpr` が同じ PR で走る（1 節の「設計の際の決定変更」）。
-   **staff の送り漏れ:** 同じ runpr の手順の依頼の間に、F-001 で止まる前に別の質問があったとき（ワークスペースのほかの pane の質問を含む）は、Claude Code の runpr の手順に進まず、`runpr_no_merge` で止まる。人が Claude Code で `/runpr <PR>` を走らせる（1 節の「設計の際の決定変更」）。

### 4.4. 互換性 (Compatibility)

-   **この変更を取り込んでいないブランチ:** `/runpr` は PR の head の `runpr.md` で走るので、起動できない文脈の `/runpr` は今のとおり `not run agent-cannot-call` を記録して進む。その記録は範囲を見たものに数えないので、その `/runpr` がマージせずに終わると、質問をせずに終わったときは、`main` から入れた staff のツールが AC-10 の条件を満たして Claude Code の runpr の手順に進む。Claude Code の `/runpr` は古い `runpr.md` でもマージの前のクロスチェックを走らせる。マージの質問に人が答えた後は、今のとおり `runpr_no_merge` で止まる。
-   **新しい `runpr.md` と古い staff のツール:** ブランチが変更を取り込み、staff のツールを入れ直す前は、`/runpr` が F-001 で止まると、staff は今の規則で「`/runpr` がマージせずに終わった」を理由に止まる。人が Claude Code で `/runpr` を走らせれば続けられる。
-   **送り先の表の行:** 行を足すと、入れ直す前の chief と staff のツール（行の数を検査する）は表を読めず、何も送らない。変更がマージされてから利用者がツールを入れ直すまでの間、chief の自動送信と staff は止まる。staff の行を足したとき（[ADR-0058](../../dev/adr/0058-staff-workflow.md) の「結果」）と同じく、この間を受け入れる。
-   **古い記録:** ブランチに残る古い `not run agent-cannot-call` の記録は、今のとおり読める。判定のツールの記録の読み方は変えない。

### 4.5. 保守性 (Maintainability)

-   送り先の行は送り先の表の 1 か所に持ち、`runpr.md`・staff のツール・chief のツールは、エージェントとモデルの値を書き写さない（ADR-0046 の「送り先の表」）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   staff の作り（[ADR-0058](../../dev/adr/0058-staff-workflow.md)）の、判定と送信はツールが行い、結果はツールが読める状態（git、GitHub、staff 自身の記録）から決め、ワーカーの報告の文で決めない規則に従う。
-   `runpr.md` の staff mode の差分を、staff の `/runpr` の振る舞いに限る規則（[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-22）は、F-001 には及ばない。F-001 は、staff の `/runpr` でない `/runpr` も変えるためである。

## 6. 用語集 (Glossary)

-   用語は `docs/translation_glossary.md` と統一する。
-   **起動できない文脈:** `/runpr` を走らせているハーネスとセッションが、PR の種類の役割のマージの前のクロスチェックのワーカーを起動できない文脈（3.1 節）。用語集に足す（AC-17）。
-   **Claude Code の runpr の手順:** staff の runpr のワークフローで、起動できない文脈の `/runpr` が止まった後に、Claude Code の pane へ staff の `/runpr` を送る手順（F-003）。用語集に足す（AC-17）。
-   「引き継ぎ」（handoff）は、用語集では Antigravity の重い側の部分レビューの流れ（`/crosscheck`）を指すので、本書の止まる振る舞いと Claude Code の runpr の手順には使わない。

## 変更履歴

- 2026-12-17 承認（isseis、#1432）
- 2026-12-17 draft への戻し：staff の Claude Code の runpr の手順に進む条件を、runpr の手順の依頼の間に人への質問がなかったことで決め、起動できるかをどちらかの役割で決める（AC-10）（#未記入）
