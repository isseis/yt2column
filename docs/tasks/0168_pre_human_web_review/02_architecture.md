# アーキテクチャ設計書：PR を作るコマンドで手動の PR レビューの要否を判定し、人のレビューより前に済ませる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-20 |
| Review date | 2026-12-21 |
| Reviewer | isseis |
| Comments | - |

対応する要件定義書: [01_requirements.md](01_requirements.md)。設計への申し送り: [design_handoff.md](design_handoff.md)。

本書の `file:line` は、特に断らない限り commit `9cc1306e86b9`（本書を書き始めた時点の `origin/main`）で確かめた。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **判定の手順は 1 か所に置く:** 作成コマンド 4 つ（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）は、PR を開く手順を `_lib/task-pr-handoff.md` の Part B で共有している。要否の判定の結果は、(A) 人のレビューより前に CodeRabbit に手動の PR レビューを依頼する、(B) 依頼するかを人に問う、(C) 依頼しない、の 3 つである（要件定義書の F-002）。要否の判定と (A)・(B) の手順は、新しい共有の手順書 `_lib/pr-review-request.md` に置き、Part B から呼ぶ。4 つのコマンドの定義には、手順を書き写さない（要件定義書 4.5 節）。
-   **今ある守りと部品を、そのまま使う:** 判定のワーカーには `_lib/pr-review-escalation.md` の基準と「Procedure」を使い（その手順と基準とプロンプトは `origin/main` の版から読む。3.2 節）、依頼の前の確かめと待機には `fixprguard pr-state` と `fixprguard wait --for chosen-review` を使う。スレッドの処理と直すモデルの振り分けには `/fixpr` を使い、PR を開いた後のコミットの push には `fixprguard review-begin`・`review-check`・`review-push` を使う。どれも `/runpr` と `/fixpr` が今使っている形のまま呼ぶ。例外として、判定のワーカーの答えを (A)〜(C) に読み替える規則は、判定のツールに新しいモード `review-records request-decision` として足す（1.2 節）。`fixprguard` のコードは変えないので、プロトコル番号は上がらない（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 6）。
-   **`/runpr` から見た手順は変えない:** `runpr.md` で変えるのは、依頼のコメントを投稿してよい場所の記述だけである。`_lib/pr-review-escalation.md` の基準と「Procedure」の手順 1・2 も変えない（手順 3 には、求める呼び出し元へワーカーの答えそのものと起動の結果を返すことだけを足す。`/runpr` は求めない）。作成コマンドは、LAST_REVIEWED を `none`、FINDINGS を `none` として呼ぶ（AC-31）。
-   **PR を開く前に決めて、記録してから開く:** 要否の判定は push の前に終える。要否の判定の記録の行は、push するコミットに入れる。判定した範囲と push する範囲は一致させ、ずれたら push しない。PR を開いた後に行うのは、(A) の依頼と待機とスレッドの処理、(B) の問い、それらの結果の記録だけである。
-   **信頼しないものは読まずに足す:** PR を開いた後の PR の説明へは、`fixprguard append-pr` で末尾に足すだけで書き、今の本文を読まない（AC-23）。判定のワーカーの答えは、判定のツールが決まった形かを確かめ、形でなければ (B) にし、直して読まない（AC-07）。
-   **迷ったら直さない:** (A) でスレッドを直すモデルを決められないとき、起動できないとき、`/fixpr` が作成コマンドの宣言を受けたか分からないときは、スレッドを処理せずに人に渡すか止まる。セッションのモデルで直す側には倒さない（AC-13）。

### 1.2. 設計の際に決めたこと（2026-12-20）

-   **要否の判定と記録の行の置き場所（H-01）:** 要否の判定は、Part B の step 2.6（push の直前の判定）が push するコミット `D` を返した後、PR の本文を書く前に行う。要否の判定の記録の行（`Manual PR review decision:`）は、`D` だけを親とする空のコミット（要否の判定の記録のコミット `R`）に置き、push するコミットを `R` に置き換える。`CHECKS`（push の前に走らせる確かめ。`_lib/task-pr-handoff.md` の入力）と push の直前の判定はやり直さない。push の直前に `HEAD` が `R` でなくなっていたら、push せずに止まる。依頼の結果の記録の行（`Manual PR review outcome:`）は、PR を開いた後の空のコミット（依頼の結果の記録のコミット）に置く。ただし、(C) のときと、依頼が完了して修正のコミットがないときは、このコミットを作らず、PR の説明に足すだけにする。
    -   理由: 空のコミットは、クロスチェックの記録の有効性の判定で「中身のないコミット」に当たり、記録を無効にしない（`.claude/commands/_lib/cross-check-review.md:200-203`）。判定のツールの `coverage` も、空のコミットを見たコミットに数える（`internal/decide/review_records.go:79`）。そのため、`CHECKS` も push の直前の判定もやり直さずに push できる。`HEAD` が `R` から動いたときに止まるのは、`R` の後のコミットを要否の判定が見ていないためである（Part B の step 3 は、`HEAD` が `D` と違うと `CHECKS` と判定をやり直して push するが、要否の判定はやり直さない。`.claude/commands/_lib/task-pr-handoff.md:308-320`）。依頼が完了して修正がないときにコミットを足すと、head が手動の PR レビューの完了の印より先に進み、`/runpr` のエスカレーションがまた走る（`.claude/commands/runpr.md:1208-1216`）。依頼が完了しなかったときと (B) で頼まないと答えたときは、完了の印がないので、この問題は起きない。この 2 つの場合は結果を記録の行に残す。そうすれば、[#1234](https://github.com/isseis/yt2column/issues/1234) の `/runpr` が「頼まないと答えた」と「答えがない」を記録から見分けられる（AC-24）。
    -   採らなかった案: すべての記録の行を PR を開いた後の 1 つの記録のコミットに置く案は、(C) でも push と CI がもう 1 回走り、依頼が完了して修正がないときに上の問題が残る。
    -   ADR: [ADR-0013](../../dev/adr/0013-review-setup.md) の決定 5 を更新する。
-   **(A)〜(C) への読み替えを判定のツールに置く:** 判定のワーカーの答えから (A)〜(C) を決める規則（3.2 節の表）は、手順書に書いてセッションに当てはめさせず、判定のツールの新しいモード `review-records request-decision` に置く。セッションは、ワーカーが走ったかどうかを宣言し、ワーカーの答えをそのまま、照合したモデル ID とともにツールに渡す。ツールは、答えの形の確かめ、表の読み替え、必要なときの「見た」の数え方（`coverage` と同じ規則）を行い、結果と `cause` と要否の判定の記録の行を出す。セッションは、その記録の行をそのまま `R` のメッセージに書く。
    -   理由: 表の入力は、ワーカーが走ったかどうか、ワーカーの答え、「見た」の数え方の答えだけで、どれも形の決まった値である。そのため、表は決定的なプログラムにでき、各行をテストで固定できる。手順書の表をセッションが当てはめる形では、セッションのモデルが軽い `/runplan` が表を読み違えて (C) に倒す余地が残る。判定のツールは `origin/main` から作って走らせるので（`_lib/decide-tool.md`）、PR のブランチで表を緩めても、その PR の判定には効かない。信頼しない答えの読み取りも、Go の厳密な JSON の読み取り（`internal/strictjson`）に任せられる。ワーカーが走ったかどうかをセッションが宣言するのは、「Procedure」が走らなかった原因を `ask` の理由の文にまとめるので、その文から原因を読み分けると、文の中身で振る舞いを選ぶことになるためである（CLAUDE.md の「Declare, don't infer」）。
    -   採らなかった案: 表を `_lib/pr-review-request.md` に書き、セッションが当てはめる案は、上の読み違えの余地が残る。基準 4 の関門の一覧のうちファイルの名前で書かれた項目を、ワーカーの前にパスの照合で調べ、当たれば (A) にする案は、基準 4 の文とパスの一覧という 2 つの正本ができてずれやすく、決定的に言えるのも「当たれば (A)」の片側だけである。関門の一覧には、ファイルの中の節で書かれた項目（`runpr.md` の step 3 の規則など）もあり、パスでは決められない。基準 1・2・3・5 と基準 4 の前半（秘密の値、ネットワーク、信頼しない文字列）は差分の意味の判定なので、ワーカーに残す。
    -   ADR: ADR-0013 の決定 5 を更新する。
-   **判定のワーカーの基準とプロンプトを `origin/main` から読む:** 判定のワーカーに渡す `_lib/pr-review-escalation.md` の基準とプロンプトは、作業ツリーでなく `origin/main` の版から読む（3.2 節）。セッションが従う「Procedure」の手順 1〜3 も `origin/main` の版である。手順の中身と、状態の確かめは変えない。
    -   理由: 読み替えの表を `origin/main` のツールに置いても、ワーカーが作業ツリーの基準で判定すれば、基準 4 を緩めた PR はその基準で `skip` を得て (C) になりうる。手順と基準とプロンプトも `origin/main` から読めば、PR のブランチで変えた手順書の基準はその PR の判定に効かない（ワーカーが作業ツリーから読むほかの文書は効きうる。5.4 節）。比べる相手を分岐点でなく `origin/main` にするのは、ワーカーの答えを読む判定のツールと、`<MODEL>` を照合する「Harness model mapping」も `origin/main` から読むので、判定に使う版を 1 つにそろえるためである。分岐点を使う 1.2 節の「確かめの手順の定義の一致」と違い、`main` が先に進んでも人に渡ることはなく、新しい基準で判定するだけである。
    -   採らなかった案: 作業ツリーの基準を使い、`_lib/pr-review-escalation.md` を変えた PR を基準 4 に当たるものとして扱う案は、その判定自体を作業ツリーの基準が行うので、基準を緩めた PR を止められない。分岐点の版を読む案は、`main` より古いブランチで古い基準を当てる。
    -   ADR: ADR-0013 の決定 5 を更新する。
-   **スレッドの処理と直すモデル（H-02）:** (A) のスレッドの処理は、`/fixpr` を新しい「作成コマンドの宣言」付きで呼んで行う。宣言付きの実行は、Phase 1 の振り分けを案内ではなく決まりとして使い、振り分けが指すモデルで Triage と Fix のエージェントを起動する。起動できないときは、`/fixpr` はスレッドを読まずに終わり、作成コマンドはスレッドを処理せずに人に渡す（`not-processed`）。Phase 6 の説明の書き直しは飛ばす。Phase 0 を含むほかの Phase は、直接実行と同じである。
    -   理由: 守り（AC-13・AC-28）を `/fixpr` と同じにするには、同じ手順と同じガードツールの呼び出しを通すのが確かである。振り分けの仕組み（判定のツールの `fixpr-route`、送り先の表、モデルから役割への読み替え）はすでに `/fixpr` の Phase 1 にあり（`.claude/commands/fixpr.md:517-579`）、`fixpr-route` を走らせてよいのは `fixpr.md` だけである（`internal/devguard/review_records_test.go:372-393`）。振り分けを `/fixpr` の中に置けば、読み替えは 1 か所に残り、宣言は引数を持たずに済む（`/runpr` の宣言と同じ）。`fixprguard wait --for chosen-review` は、`runpr.md` の step 4 に固有の値を引数に取らず、`--approved-urls` と `--posted-request` は呼び出し元が保つ値なので、作成コマンドからそのまま呼べる（`docs/dev/guides/fixprguard_guide.md` の 5 章、`wait`）。Phase 0 を飛ばさないのは、待機が終わってから `begin` がスレッドを取るまでのあいだにも、interaction limits とメンションを確かめるためである。
    -   採らなかった案: 作成コマンドの手順書で振り分けを求め、起動の形を宣言で `/fixpr` に渡す案は、読み替えが 2 か所に生まれ、宣言に形の決まらない引数が生じる。`fixpr.md` の Phase 1〜5 を共有のファイルへ移す案は、変更が大きく、`/runpr` の中の `/fixpr` から見た手順も変わる。
    -   ADR: ADR-0013 の決定 5 と ADR-0015 の決定 6 を更新する。
-   **ファイルを直すエージェントを、モデルを固定して起動する形:** ハーネスの抽象操作 `subagent-role` に役割 `high` を足し、作成コマンドの宣言付きの `/fixpr` の Triage と Fix、`/runplan` の (A) の CLI の指摘のトリアージと修正に使う。Claude Code では `Agent` に `model` を渡して起動する。Antigravity では定めず、起動できないとする。
    -   理由: モデルを固定して `high` を起動する今の操作 `pinned-worker` は、作業ツリーが変わらないことを起動の前後で確かめる（`_lib/cross-check-review.md` の「The state check」）ので、ファイルを直すエージェントには使えない。`subagent-role` は今も `standard` と `low` を `Agent` の `model` で起動しており（`.claude/commands/_lib/harness-claude.md` の「7. subagent-role」）、`high` を足すのが変更として最小である。`subagent-role` はモデル ID を確かめないが、AC-13 は「振り分けが指すモデルで起動する」ことを求め、確かめることは求めない。モデル ID を確かめるのは、判定のワーカー（`pinned-worker`）だけである。
    -   採らなかった案: 作業ツリーを変えてよい `pinned-worker` の形を足す案は、状態の確かめの例外と、その守りが必要になる。
    -   ADR: [ADR-0055](../../dev/adr/0055-harness-independent-commands.md) に決定 7 を足す。抽象操作の一覧の契約を変え、2 つの手順と 2 つのアダプタを縛るためである。
-   **確かめの手順の定義の一致:** (A) でスレッドの処理を始める前に、PR の head の `docs/dev/guides/fixprguard_guide.md`・`docs/dev/conventions/requirements_process.md`・`docs/dev/conventions/adr.md` と、最上位の `CLAUDE.md`・`AGENTS.md` が、`origin/main` との分岐点（`git merge-base origin/main HEAD`）の同じパスのファイルとバイト列まで一致すること、つまり PR がこれらを変えていないことを確かめる。あわせて、分岐点から PR の head までに、どの階層でも指示ファイル（`fixprguard` が実行関連ファイルとする指示ファイルと同じ名前のファイル。`docs/dev/guides/fixprguard_guide.md` の「実行関連ファイル」）を足しも変えも消しもしていないこと、`.claude/` の下のファイル（処理が従う手順書の `.claude/commands/` と、`.claude/settings.json` の権限の規則、スキル、ルールなど、ハーネスが設定や指示として自動で読むもの）を足しも変えも消しもしていないことを確かめる（対象は 1.5 節で広げた）。違うか読めなければ、直すモデルを起動できないときと同じく、スレッドを処理せずに人に渡す（3.6 節）。
    -   理由: セッションは作業ツリー（PR のブランチ）の手順書を読んで実行する。これらのファイルを変える PR は基準 4 に当たって必ず (A) になり、chief が自動で送った `/runplan` でも、人の読んでいない確かめの手順で信頼できないスレッドを処理しうる。chief が送る `/fixpr` を同じ条件で止める [ADR-0046](../../dev/adr/0046-chief-of-staff.md) の決定 4 と同じ形にする。#1233 の実装の PR 自身も、`_lib/pr-review-request.md` が分岐点にないので人に渡る。比べる相手を `origin/main` の先端でなく分岐点にするのは、PR がこれらのファイルに触れていないのに `main` が先に進んだだけで人に渡り、依頼を使ってからスレッドを処理しない、ということを避けるためである。分岐点は `main` のコミットなので、PR のブランチから変えられない。`_lib/triage-pattern.md`・`_lib/decide-tool.md`・`fixprguard_guide.md` を比べるのは、`/fixpr` がトリアージの規則、`fixpr-route` の呼び方、ガードツールの止まり方ごとの扱いをそこから読んで従うためである。`_context.md` を比べるのは、`/fixpr` が「Automated reviewer list」と「Rejected mentions」を作業ツリーの `_context.md` から読むためである（`.claude/commands/fixpr.md:83-96`）。2 つのハーネスの手順書を比べるのは、(A) が `subagent-role` と `long-run` の定義をそこから読んで走らせるためである。`CLAUDE.md`・`AGENTS.md` とほかの指示ファイルを確かめるのは、ハーネスがそれらを作業ツリーから指示として自動で読むためである（`docs/dev/guides/fixprguard_guide.md` の「実行関連ファイル」）。セッションは起動のときにすでに最上位の 2 つを読んでいるので、この確かめは読み込みを防げない。それでも、PR 側の指示を読んだ状態で信頼できないスレッドを処理することは、PR がそれらを変えたと分かった時点で人に渡すことで防ぐ。分岐点の版だけを読ませる案は、ハーネスの自動の読み込みを手順書から止められないので採らない。下の階層の指示ファイルは、そのディレクトリのファイルを読むときに読まれうるので、名前の一覧で足しも変えも消しもしていないことを確かめる。`.claude/commands/` の外の `.claude/` の下のファイルを確かめるのも、ハーネスがそれらを作業ツリーから設定や指示として読むためである。`.claude/settings.json` の権限の規則を緩めた PR で信頼できないスレッドを処理すると、人の読んでいない権限の下で直すことになる。staff も同じ理由で `.claude/settings.json` を比べる（[ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 6）。chief が送る `/fixpr`（ADR-0046 の決定 4）が `_context.md` を比べないのと違い、(A) では PR の差分を人がまだ見ていないので、`_context.md` を変える PR は人に渡す。
    -   ADR: ADR-0015 の決定 6 を更新する。
-   **Antigravity での (A) の修正:** AC-13 のとおり振り分けは「Harness model mapping」の Antigravity の行（`low` か `high` の役割）を指すが、そのモデルを「起動できない」として扱い、AC-13 の後段のとおり、スレッドを処理せずに人に渡す。そのことを報告と PR の説明に示す。
    -   理由: Antigravity の `subagent-role` は、作業ツリーが変わらないことを起動の前後で確かめる読み取り専用の形である（`.claude/commands/_lib/harness-antigravity.md:248-288`）。そのため、ファイルを直すエージェントを、モデルを固定して起動できない。セッションのモデルで代えることは AC-13 が禁じる。
    -   採らなかった案: Antigravity のアダプタに、`swarm` でモデルを固定した編集用のワーカーを新しく足す案は、新しい起動の形とその守りが必要になる。Antigravity の `/mkreq`・`/mkarch` は、クロスチェックの引き継ぎで PR を開く前に止まるので、使う場面も少ない。
    -   ADR: ADR-0013 の決定 5 を更新する。
-   **直せないと分かっていても依頼する:** (A) では、スレッドを直すモデルを起動できるかを、依頼の前に確かめない。起動できないと分かるのは、依頼が完了した後に `/fixpr` が振り分けを求めたときである。
    -   理由: 依頼の目的には、手動の PR レビューの指摘を人のレビューより前に出しておくことも含まれ、指摘は直せなくても人が読める（AC-13 の後段は、起動できないときもスレッドを処理せずに渡すと定め、依頼を取りやめるとは定めない）。振り分けは PR の head を読むので（`internal/fixprroute/classify.go:124-134`）、依頼の前に求めるには `fixpr-route` を作成コマンドから呼ぶことになり、`fixpr-route` を `/fixpr` の中だけで走らせる上の決定と食い違う。CodeRabbit の割り当て（1 時間に 5 件で、利用者の `/runpr` の依頼と共有）を使うことは受け入れる。
    -   ADR: なし。AC-13 の適用であり、決定を変えないためである。
-   **`/fixpr` の Phase 6 と、足した節（H-09）:** Phase 6 の書き直しの規則に、要否の判定の節と依頼の結果の段落を残すことを足す。編集上の訂正の段落と同じく、今の本文と書き直した本文で、それらの見出しと段落の先頭の行の数を比べてから書き直す。
    -   理由: 要否の判定の節は、人が判定の理由を読む記録である（AC-22）。Phase 6 は、説明が大きく古くなったときに本文を書き直し、そのとき残すのは編集上の訂正の段落だけである（`.claude/commands/fixpr.md:1209-1213`）。今の規則のままでは、節が消えうる。
    -   採らなかった案: 節が消えることを受け入れ、記録の行と報告に頼る案は、人が判定の理由を PR の上で読めなくなる。
    -   ADR: なし。`/fixpr` の Phase 6 の手順の中で閉じ、ほかのタスクを縛らないためである。
-   **chief の読み取り（H-04）:** chief は変えない。(A) の待機（`fixprguard wait`）は、応答を終えずにフォアグラウンドで繰り返す。応答を終えずにバックグラウンドの処理を待つあいだに chief が pane を待ちと見る穴は、[#1290](https://github.com/isseis/yt2column/issues/1290) の既知の危険として残す（区間の一覧と残る状態は 5.4 節）。
    -   確かめた結果: chief は、GitHub の状態より先に pane の状態を見る。質問がある pane は「質問で停止」、エージェントが `working` の pane は「作業中」になり、どちらも PR が開いていてもそうなる（`internal/chief/state.go:537-601`）。質問の読み取りはコマンドを問わず、`/runplan` の単一選択の問いも中継できる問いとして読む（`internal/chief/screen_claude.go:274`、`internal/chief/pending.go:182-212`）。マージの後の自動送信は、PR が開いたことでは動かない（`internal/chief/autosend.go:115-139`）。`/runpr` と `/fixpr` の提案は「レビュー待ち」の行にだけ出て、送る前に pane が待ちで入力行が空であることを確かめる（`internal/chief/pending.go:186-188`、`internal/chief/send.go:497-511`）。
    -   残る穴: コマンドがバックグラウンドの処理の終わりを待つあいだは、pane が `done` や `idle` に見え、行は「レビュー待ち」になる（`docs/dev/guides/chief_guide.md:314`）。このあいだに人が chief の `/runpr` の提案を受けると、chief は `/clear` を送り、待っている会話が消える。作業ツリーがきれいで head が PR の head と同じなら、競合がある PR では chief が `/mergemain` を自動で送る条件にも当たりうる。
    -   理由: 依頼の待機は `fixprguard wait` の 1 回 9 分以内の呼び出しの繰り返しなので、応答を終えずに待てる。穴が開くのは、バックグラウンドの処理の数分ずつであり、chief を直すのは、要件定義書 2.3 節が対象外とした chief の振る舞いの変更になる。#1290 はこの穴を扱う issue である。
    -   採らなかった案: chief の行の判定に、staff が持つバックグラウンドの処理の読み取り（`internal/chief/staff.go:1703-1730`）を足す案は、対象外の chief の変更をこのタスクに含める。
    -   ADR: [ADR-0046](../../dev/adr/0046-chief-of-staff.md) の決定 6 を更新する。
-   **記録の行の形と読み取り（H-03）:** 記録の行の形は、本書の 3.4 節で 1 行の決まった形に定める。要否の判定の記録の行は、判定した範囲とワーカーのモデルを持ち、判定のツールの `request-decision` が出す（上の「(A)〜(C) への読み替えを判定のツールに置く」）。記録の行を読む仕組み（判定のツールへの追加）は、読む側が生まれる #1234 で足す。
    -   理由: 今は記録の行を読む判定がない（`/runpr` の `LAST_REVIEWED` は GitHub の完了の印から求める。`.claude/commands/runpr.md:873-880`）。形をこのタスクで定めれば、#1234 の前に作られた PR にも読める記録が残る。範囲とモデルを持たせるのは、ほかの関門の記録の行と同じく、古い行や違う役割の行を読む側が見分けられるようにするためである。
    -   採らなかった案: このタスクで判定のツールに読み取りのモードを足す案は、使う側のない読み取りのコードと、そのテストを持つことになる。
    -   ADR: ADR-0013 の決定 5 を更新する。
-   **fork の PR（AC-29）:** 作成コマンドが開く PR は、手順の作りの上で fork の PR にならない。Part B は、今のブランチを `origin` の同じ名前のブランチへ push し、`gh pr create --head <current-branch>` で PR を開くためである（`.claude/commands/_lib/task-pr-handoff.md` の Part B の step 3）。そのため、AC-29 の「fork の PR」に当たる実行はなく、要否の判定の前に fork かどうかを確かめる段は置かない。万一に備え、依頼の前の `pr-state`（3.3.1 節。(A) では始め、(B) では「頼む」の答えの後）の `head` が同じリポジトリのブランチでないと示したときは、依頼のコメントを投稿せずに止まり、fork の PR なので依頼しなかったことを報告と PR の説明に示す。
    -   ADR: ADR-0015 の決定 6 の fork の文を、この形に合わせる。

### 1.3. なぜ今の仕組みでは足りないか

今の作成コマンドは、PR を開いたら止まる（`.claude/commands/_lib/task-pr-handoff.md:499`）。手動の PR レビューを頼むのは `/runpr` の step 4 だけで、利用者がマージの質問で選んだときに限る（`.claude/commands/runpr.md:1990-2050`）。この形のままでは、人の指摘と手動の PR レビューの指摘を直す回が分かれ、手動の PR レビューの指摘は `/runpr` の中の OpenCode の Flash が直す（要件定義書 1 章の背景）。そのため、作成コマンドの中に、判定と依頼とスレッドの処理を足す必要がある。

ただし、新しく作るのは、判定を (A)〜(C) に読み替える規則（判定のツールのモード）、(A)・(B) の手順の順序、記録の行の形、`/fixpr` の新しい宣言だけである。判定、確かめ、待機、振り分け、スレッドの処理、push は、今ある部品を呼ぶ。

### 1.4. 概念モデル

矢印 A → B は「A が B を使う、または B を生む」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CMD["作成コマンド"]
    DEC["要否の判定"]
    WORKER["判定のワーカー"]
    COV[("見たコミットの記録")]
    RES{{"(A)・(B)・(C)"}}
    REQ["先行の依頼"]
    ASK["人への問い"]
    FIX["作成コマンドの宣言付きの /fixpr"]
    REC[("記録の行")]
    BODY[("PR の説明の節")]

    CMD --> DEC
    DEC --> WORKER
    DEC --> COV
    DEC --> RES
    RES -->|"(A)"| REQ
    RES -->|"(B)"| ASK
    ASK -->|"頼む"| REQ
    REQ --> FIX
    DEC --> REC
    REQ --> REC
    ASK --> REC
    DEC --> BODY
    REQ --> BODY
    ASK --> BODY

    class WORKER process
    class DEC,REQ,ASK,RES newpkg
    class CMD,FIX enhanced
    class COV,REC,BODY data

    subgraph Legend["Legend"]
        L1["今ある部品（変えない）"]
        L2["本タスクで足す手順"]
        L3["本タスクで変える部品"]
        L4[("記録")]
    end
    class L1 process
    class L2 newpkg
    class L3 enhanced
    class L4 data
```

-   **要否の判定:** 判定のワーカーの答えと見たコミットの記録から、決まった規則で (A)・(B)・(C) のどれかを決める（3.2 節）。
-   **先行の依頼:** 人のレビューより前に行う依頼で、(A) と、(B) で人が「頼む」と答えたときの流れである。依頼のコメントを投稿し、完了を待ち、完了したら作成コマンドの宣言付きの `/fixpr` でスレッドを処理する。
-   **記録の行:** 要否の判定の記録の行と、依頼の結果の記録の行の 2 種類である（3.4 節）。
-   **PR の説明の節:** 人が読む記録である（3.5 節）。

### 1.5. 実装の際に決めたこと（2026-12-23）

-   **確かめの手順の定義の一致の対象を広げる:** 1.2 節の「確かめの手順の定義の一致」の対象を、名指しの手順書の一覧から、`.claude/` の下のすべてのファイルに変え、規約の `docs/dev/conventions/requirements_process.md` と `docs/dev/conventions/adr.md` を足す。`docs/dev/guides/fixprguard_guide.md` と指示ファイルは、今のとおり対象とする。git の管理外のファイル（`.claude/settings.local.json` など）は、PR の差分に現れないので対象にならない。
    -   理由: 名指しの一覧には、スレッドの処理が従う `_lib/simple-process.md`（直してはいけないスレッド）、2 つの規約（人の承認が必要な変更）、`mktrans.md`、`_lib/cross-check-review.md`、`_lib/review-subagent-pattern.md` がなかった。これらを緩める PR では、人の読んでいない決まりで、信頼できないスレッドの修正と push が進みえた（PR-3 のクロスチェックの部分レビューの指摘）。`.claude/` の全体を対象にすれば、手順書が新しい手順書を参照しても漏れない。
    -   影響: 2026-11-20 以降の `origin/main` のコミット 295 件に当てはめると、人に渡るコミットは 94 件から 103 件ほどに増える。
    -   採らなかった案: 足りないファイルだけを一覧に足す案は、参照が増えるたびに同じ漏れが起きうる。今のまま既知の危険として受け入れる案は、確かめの目的を満たさない。
    -   ADR: [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 6 を更新する。
-   **分岐点の求め方:** 分岐点は、step 2.8 でワーカーの前に解決した `origin/main` のコミットから求め、ref を解決し直さない。分岐点が PR の head と同じなら、確かめを通さない。
    -   理由: その後に走ったワーカーが ref を動かすと、差分が空になり、確かめが誤って通りうるためである。
    -   ADR: なし。比べる相手は分岐点のままで、決定を変えないためである。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は「A が B を呼ぶ」を表し、設定の表への矢印は「A が B を読む」を表す。点線は、PR を開いた後にだけ通る呼び出しを表す。

```mermaid
flowchart TB
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CMDS["mkreq.md・mkarch.md・mkplan.md・runplan.md"]
    HANDOFF["_lib/task-pr-handoff.md<br>（Part B）"]
    PRR["_lib/pr-review-request.md"]
    ESC["_lib/pr-review-escalation.md<br>（基準と Procedure）"]
    DECIDE["判定のツール<br>（review-records request-decision・fixpr-route）"]
    GUARD["fixprguard<br>（pr-state・wait・append-pr・<br>review-begin・review-check・review-push）"]
    FIXPR["fixpr.md<br>（作成コマンドの宣言）"]
    CLI["_lib/local-cli-review.md"]
    HARNESS["_lib/harness.md とアダプタ<br>（subagent-role）"]
    RUNPR["runpr.md"]
    CTX[("_context.md<br>（PR reviewers・Command routing）")]

    CMDS --> HANDOFF
    HANDOFF --> PRR
    PRR --> ESC
    PRR --> DECIDE
    PRR -.-> GUARD
    PRR -.-> FIXPR
    PRR -.-> CLI
    PRR --> CTX
    FIXPR --> DECIDE
    FIXPR --> GUARD
    FIXPR --> HARNESS
    CLI --> HARNESS
    RUNPR --> ESC
    RUNPR --> FIXPR

    class GUARD process
    class CMDS,HANDOFF,ESC,DECIDE,FIXPR,CLI,HARNESS,RUNPR enhanced
    class PRR newpkg
    class CTX data

    subgraph Legend["Legend"]
        L1["今ある部品（変えない）"]
        L2["本タスクで変える文書"]
        L3["本タスクで足す文書"]
        L4[("設定の表")]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
    class L4 data
```

`runpr.md` と `_lib/pr-review-escalation.md` は変える文書に分けたが、変えるのは依頼のコメントを投稿してよい場所の記述、基準 4（信頼の境界・安全・耐久性に触れる変更）の関門の一覧（変えると基準 4 に当たる文書の一覧）、入力の PR を任意とする書き方、「Procedure」の手順 3 が求める呼び出し元へ答えそのものと起動の結果を返すことだけで、手順は変えない（3.8 節）。`_context.md` は、説明の文だけを変える。判定のツールは、`review-records` に `request-decision` のモードを足し、今あるモードは変えない（3.2 節）。

### 2.2. コンポーネント配置

| ファイル | 新規・変更 | 役割と変更の要旨 | 関係する要件 |
|---|---|---|---|
| `.claude/commands/_lib/pr-review-request.md` | 新規 | 要否の判定（ワーカーの起動と、判定のツールの `request-decision` の呼び出し）、(A) と (B) の手順、依頼の結果の記録の行の形、PR の説明の節の形を定める（3 章）。(A)〜(C) への読み替えと要否の判定の記録の行は、判定のツールが持つ | F-001〜F-007 |
| `.claude/commands/_lib/task-pr-handoff.md` | 変更 | Part B に、要否の判定（step 2.8）、PR の本文の節（step 3。step 2.8 を走らせた呼び出し元だけ）、(A)・(B) の手順の呼び出し（step 4.5）を足し、step 3 で `HEAD` が `R` と違えば止まる規則を足し、step 5・6 の知らせと報告を流れの後に移す。「Authorization」に (A)・(B) の操作を足す | AC-01〜AC-03・AC-27 |
| `.claude/commands/mkreq.md` | 変更 | 「Authorization」の段落に (A)・(B) の操作を足す。報告に判定の結果を足す | AC-27 |
| `.claude/commands/mkarch.md`・`mkplan.md`・`runplan.md` | 変更 | 報告に判定の結果と (A) の結果を足す。手順は Part B に任せる | AC-02・AC-16 |
| `.claude/commands/fixpr.md` | 変更 | 「作成コマンドの宣言」を足す（3.6 節）。Phase 1 の振り分けを、宣言付きの実行では決まりとして使う。Phase 6 の書き直しに、要否の判定の節を残す規則を足す（3.7 節）。「Convergence policy」の、手動の PR レビューを頼むのは `runpr.md` の step 4 だけ、という記述を直す | AC-13・AC-28、H-09 |
| `.claude/commands/_lib/simple-process.md` | 確認 | `fixpr.md` の Phase 1 を変えるので、同じ PR で読み合わせる（`fixpr.md` の冒頭の決まり）。簡易の進め方の PR の見分け方は変えない | — |
| `.claude/commands/_lib/local-cli-review.md` | 変更 | 任意の入力 FIXER（トリアージと修正をするエージェントの起動の形）、GUARD・ROOT・BEGIN_HEAD（`_lib/cross-check-review.md` の「Entry 5: merge gate」と同じ契約）を足し、呼び出し元の表に `_lib/pr-review-request.md` を足す | AC-14・AC-28 |
| `.claude/commands/_lib/pr-review-escalation.md` | 変更 | 冒頭の、依頼は `runpr.md` の step 4 で利用者が選んだときだけ、という記述と、答えを使う呼び出し元の記述を直す。入力の PR を任意とする。基準 4 の関門の一覧（3.8 節）に、作成コマンドの手順と記録の行と `request-decision` を足す。「Procedure」の手順 3 に、求める呼び出し元へワーカーの答えそのもの（1 行目のモデルの宣言より後）と起動の結果（`ran` か `not-run`）を返すことを足す。基準と手順 1・2 は変えない | AC-30・AC-31 |
| `.claude/commands/runpr.md` | 変更 | 依頼のコメントを投稿してよい場所の記述（`.claude/commands/runpr.md:2032-2034`）だけを直す | AC-26・AC-31 |
| `.claude/commands/_context.md` | 変更 | 「Rejected mentions」の行、「PR reviewers」の説明文、「Guard tool」の行に、(A) の手順を足す | AC-26 |
| `.claude/commands/_lib/harness.md`（OpenCode の規則を含む）・`harness-claude.md`・`harness-antigravity.md` | 変更 | `subagent-role` の役割に `high` を足す（3.9 節） | AC-13 |
| `internal/decide/review_records.go` | 変更 | `review-records` に `request-decision` のモードを足す（3.2 節）。今のモードは変えない | AC-05〜AC-08 |
| `internal/decide/review_records_test.go` | 変更 | `request-decision` の表の各行、答えの形の確かめ、引数の拒否、記録の行の形のテスト（7.1 節） | AC-06・AC-07 |
| `.claude/commands/_lib/decide-tool.md` | 変更 | 冒頭のサブコマンドの説明に、要否の判定の読み替え（`review-records request-decision`）を足す | — |
| `CLAUDE.md` | 変更 | 「Claude Commands」の、作成コマンドが PR を開いて止まること、`/runpr` だけが依頼を投稿すること、PR を作成した後の変更をマージの前のクロスチェックが見ることの記述を、新しい流れに合わせる。「Declare, don't infer」の判定のツールの例外の範囲に、`request-decision` が読むワーカーの答えのファイルを足す | 要件定義書 4.5 節 |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | 呼び出すコマンドに作成コマンドを足し、`review-begin`・`review-check`・`review-push` と `wait` の説明に (A) の使い方を足す | 要件定義書 2.2 節 |
| `docs/dev/guides/review_system.md` | 変更 | レビューが走る段階に、作成コマンドの要否の判定と (A) を足す | 要件定義書 4.5 節 |
| `docs/dev/guides/chief_guide.md` | 変更 | #1290 の既知の穴の項に、(A) のバックグラウンドの処理のあいだも当たることを足す | H-04 |
| `docs/dev/adr/0013-review-setup.md`・`0015-untrusted-review-threads.md`・`0046-chief-of-staff.md`・`0055-harness-independent-commands.md` | 変更 | 本書の決定を足し、経緯に記録する | 5 章（制約条件） |
| `docs/dev/conventions/requirements_process.md`・`docs/dev/conventions/adr.md` | 変更 | 編集上の訂正の段落の `<書いた手順>` に `手動の PR レビューの依頼` を足し、PR を作成した後の訂正を PR の説明へ運ぶ手順に (A) のローカルの CLI レビューを足す（3.5 節） | AC-14 |
| `docs/translation_glossary.md` | 変更 | 「作成コマンド」「要否の判定」「作成コマンドの宣言」を足す | 要件定義書 6 章 |
| `internal/devguard/review_mention_docs_test.go` | 変更 | 依頼の投稿の場所の規則と数を広げ、投稿する節の一覧に追記の節を足す（7.3 節） | AC-26 |
| `internal/devguard/review_records_test.go` | 変更 | 記録の行の接頭辞、記録のコミットのメンションの確かめ、判定のツールの呼び出しの場所に、新しい手順を足す（7.3 節） | AC-24・AC-25 |
| `internal/devguard/fixpr_docs_test.go` | 変更 | `TestFixprPhase6CountFilter` が走らせる Phase 6 の数の数え方を、新しい行の数え方に合わせる。`TestFixprguardCallSites` の場面の割り当てに `_lib/pr-review-request.md` を足す。`TestLocalReviewGuard` にならい、新しい GUARD の配線を確かめる（7.3 節） | H-09・AC-28 |
| `internal/devguard/local_cli_callers_test.go` | 変更 | `TestLocalCLIReviewCallers` に新しい呼び出し元を足す（7.3 節） | AC-14 |
| `cmd/fixprguard/docs_test.go` | 変更 | `TestDocumentedInvocationsParse` の文書の一覧に `_lib/pr-review-request.md` を足す | AC-28 |

変えないもの: `fixprguard` のコード（`cmd/fixprguard`・`internal/fixprguard`）、判定のツールの今のモード、chief と staff（`internal/chief`）、`runpr.md` の手順。

### 2.3. データの流れ

作成コマンドの Part B の流れを示す。`D` は push するコミット、`R` は要否の判定の記録のコミットである。

```mermaid
sequenceDiagram
    participant S as 作成コマンドのセッション
    participant W as 判定のワーカー
    participant T as 判定のツール
    participant G as fixprguard
    participant H as GitHub
    participant F as /fixpr（作成コマンドの宣言）

    S->>S: step 2.6 push の直前の判定（D）
    S->>W: 基準で merge-base..D を判定
    W-->>S: 答え（そのまま）
    S->>T: review-records request-decision（走ったか・答え・モデル）
    T-->>S: 結果・cause・要否の判定の記録の行
    S->>S: 記録の行で R を作る（D := R）
    S->>H: HEAD が R なら push、PR を作る（本文に判定の節）
    S->>S: AFTER_CREATE（/runplan だけ）
    alt (B)
        S->>S: 人に問う（頼む・頼まない）
    end
    alt (A)、または (B) で頼む
        S->>G: pr-state（head・interaction-limits・mentions・review-state）
        S->>H: 依頼のコメントを投稿
        loop 完了まで（1 回 9 分以内）
            S->>G: wait --for chosen-review
        end
        opt 完了
            S->>F: スレッドの処理
            F->>T: fixpr-route（振り分け）
            F->>G: pr-state・begin・finish・push・reply
        end
    end
    opt 依頼の結果の記録のコミットを作るとき
        S->>G: review-begin
        S->>S: （/runplan で修正があれば）ローカルの CLI レビュー
        S->>G: review-check
        S->>S: 依頼の結果の記録のコミット
        S->>G: review-push
    end
    S->>G: append-pr（依頼の結果の段落）
    S->>S: 人への知らせと報告
```

## 3. コンポーネント設計 (Component Design)

### 3.1. Part B の中の位置（F-001、AC-01〜AC-04、H-01）

Part B の今の手順（`.claude/commands/_lib/task-pr-handoff.md` の「Part B」）に、次の 3 か所を足す。

| 位置 | 足すもの | 止まったとき |
|---|---|---|
| step 2.6 の後（step 2.8） | 要否の判定（3.2 節）と、要否の判定の記録のコミット（3.4 節） | push せず、PR を開かない（AC-03） |
| step 3 | PR の本文の要否の判定の節（3.5 節）。`HEAD` が `R` と違えば止まる規則 | push せず、PR を開かない |
| step 4（AFTER_CREATE）の後（step 4.5） | (A)・(B) の手順（3.3 節）、依頼の結果の記録のコミット、PR の説明への追記 | 3.3.4 節の止まる規則 |

-   **step 2.8 の置き場所の理由:** 要否の判定は `CHECKS` と push の直前の判定の後に行う（AC-01）。step 2.6 の後に置けば、判定するコミットの範囲（`main` との分岐点から `D` まで）が push する範囲と一致する。要否の判定は PR を開く前のレビューを走らせ直さない。
-   **`D` の置き換え:** step 2.8 は、要否の判定の記録のコミット `R` を `git commit --allow-empty` で作る。作った後、`R` の親がちょうど 1 つで step 2.6 が返した `D` であること、`R` と `D` のツリーが同じであることを確かめ、`D` を `R` に置き換える。確かめが通らないときは、push せずに止まる。
-   **step 3 の `HEAD` の確かめ:** step 2.8 を走らせた実行では、step 3 の push の直前に `HEAD` が `R` と違えば、今の step 3 の立て直し（`CHECKS` と判定をやり直して push する）をせず、push せずに止まる。`R` の後のコミットを要否の判定が見ていないためである。報告は、`R`、今の `HEAD`、`R` から `HEAD` までのコミットを示す。`/runplan` は、走らせ直せば step 2.8 が新しい範囲で判定し直す。`/mkreq`・`/mkarch`・`/mkplan` は走らせ直せない（下の「走らせ直し」と 5.4 節）。PR の本文の「push の直前の判定」の行には、step 2.6 が返したコミットを書く。
-   **step 2.8 を走らせない呼び出し元:** Part B の step 3 は、step 2.6 を走らせない呼び出し元（`runpr.md` の step 4 の、通常の進め方へ戻す手順）にも本文の書き方として使われる（`.claude/commands/_lib/task-pr-handoff.md:295-296`、`.claude/commands/runpr.md:2143-2152`）。要否の判定の節を書くのは、step 2.8 を走らせた実行だけとする。通常の進め方へ戻す手順は本文を書き直すので、戻す前の PR の説明にあった要否の判定の節と依頼の結果の段落は消える。記録の行はコミットに残り、戻す手順は 3 つの文書の PR に限られて頻度が低いので、この損失は受け入れる（5.4 節）。
-   **(A)・(B) の置き場所の理由:** `/runplan` の AFTER_CREATE は、計画書に `PR を作成した` の行を書いて push する（`.claude/commands/_lib/task-pr-handoff.md` の step 4）。振り分けの区分は、PR の head の計画書にこの行があるときだけ実装モデル要件から決まる（`internal/fixprroute/classify.go:124-134`）。そのため、(A) の依頼と直すモデルの振り分けは、AFTER_CREATE の後に置く。
-   **知らせと報告:** step 5 の知らせと step 6 の報告は、step 4.5 の流れが止まらずに終わった後に行う（AC-02）。止まったときは、3.3.4 節の報告をする。
-   **走らせ直し:** 対象の PR がすでにあるときは、今のとおり Part A の step 3 で止まる（AC-04）。クロスチェックの引き継ぎで止まった後に走らせ直して PR を開くときは、Part B を step 1 から走らせるので、step 2.8 の判定もやり直す（AC-03）。step 2.8 から PR を開くまでのあいだで止まった後は、`/runplan` は走らせ直せば同じブランチで Part B を走らせ直し、step 2.8 が新しい範囲で判定し直す（`.claude/commands/_lib/task-pr-handoff.md:102-105`）。`/mkreq`・`/mkarch`・`/mkplan` は、今の step 2.6 で止まったときと同じく、コミットがあって PR のないブランチで Part A の step 3 が止まるので、走らせ直せない（5.4 節）。前の実行の `R` は branch に残る（3.4 節の「最新の行」）。

### 3.2. 要否の判定（F-002、AC-05〜AC-09、H-06）

-   **ワーカー:** `_lib/pr-review-escalation.md` の「Procedure」を、PR なし、LAST_REVIEWED = `none`、HEAD = `D`、FINDINGS = `none` で走らせる。手順 1 は `none` なので範囲の始まりを `git merge-base origin/main HEAD` にし、手順 2 で `high` の役割に固定したワーカーを、状態の確かめ（`_lib/cross-check-review.md` の「The state check」）の下で走らせる（AC-09）。基準とプロンプトは書き写さず、その手順を呼ぶ（H-06）。ただし、従う「Procedure」の手順 1〜3 と、手順 2 でワーカーに渡す基準とプロンプトは、作業ツリーでなく `origin/main` の版の `_lib/pr-review-escalation.md` から読む（1.2 節）。手順の中身と状態の確かめは変えない。`origin/main` の版が、手順 3 で答えそのものと起動の結果を返す手順をまだ持たないとき（#1233 の実装の PR 自身）は、ワーカーが走らなかったときとして `<WORKER>` を `not-run` にし、(B) にする。「Procedure」は PR の番号を使わないので、入力の PR を任意とする書き方に直すだけで走る。作成コマンドは、「Procedure」の手順 3 から、判定の代わりに、ワーカーの答えそのもの（アダプタが求める 1 行目のモデルの宣言より後の部分）と起動の結果を受け取る。
-   **読み替えの呼び出し:** 状態の確かめが通った後（ワーカーが走らなかったときも）、判定のツールの `review-records request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>` を、`origin/main` の起動スクリプトから 1 回走らせる（`_lib/decide-tool.md`）。
    -   `<WORKER>` は、ワーカーが走って答えを返したとき `ran`、下の表の 1 行目のどれかに当たったとき `not-run` である。セッションは、ハーネスの `pinned-worker` の結果からこれを宣言し、「Procedure」の理由の文を読み分けない。
    -   `<REPLY>` は、`ran` のときワーカーの答えをそのまま書いたスクラッチパッドのファイル、`not-run` のとき空の引数 `''` である。`<MODEL>` は、`ran` のとき `pinned-worker` が照合したモデル ID、`not-run` のとき `none` である。この組み合わせのほかは、ツールの失敗である。`ran` のときは、`<MODEL>` を `origin/main` の `_context.md` の「Harness model mapping」の役割 `high` のパターンと照合し、当たらなければ表の 1 行目と同じく (B) とする（`cause` は `not-run`、記録の行の `criteria` と `model` は `none`）。`pinned-worker` は作業ツリーの `_context.md` で照合するので、PR が `high` の行を変えたときや、ブランチが `main` より古いときに 2 つの照合が食い違いうる。そのときも止まらず、モデルの照合が合わないときとして (B) に倒す（AC-07）。
    -   `<HEAD>` は `D`、`<PLAN>` は `/runplan` では計画書、ほかの作成コマンドでは空の引数 `''`、`<SIDE>` は `_lib/cross-check-review.md` の「The PR kind」のコマンドの行の側である。この 3 つは `coverage` と同じ意味で、タスク文書の PR では Part B の step 3 が本文のために走らせる `coverage` の呼び出し（`.claude/commands/_lib/task-pr-handoff.md` の step 3 の COMMAND `mkreq`・`mkarch`・`mkplan` の項）と同じ値である。
-   **ツールの出力:** 終了コード `0` で、標準出力に 2 行を出す。1 行目は `<result> <cause>`（`<result>` は `A`・`B`・`C`、`<cause>` は下の表の値）、2 行目は要否の判定の記録の行（3.4 節）である。失敗では、標準出力に何も出さない。`review-records` の今のモードは失敗でも安全側の値（`PARTIAL`・`MISSING`・`FAIL`）を出すが、`request-decision` には安全側の結果がなく、失敗したセッションは止まるので、`fixpr-route`・`worktree-state` と同じく何も出さない。セッションは、2 行を読み替えずにそのまま使う。
-   **読み替え（ツールの契約）:** ツールは次の表で、上の行から順に最初に当たる行で結果を決める（AC-06・AC-07）。「答えの形」は、`decision`・`criteria`・`reason` の 3 つの項目だけを持つ 1 つの JSON のオブジェクトで、`decision` が `request`・`skip`・`ask` のどれか、`criteria` が 1〜5 の数の配列、`reason` が文字列であることをいう。

    | ワーカーの答えと見たコミット | 結果 | 記録の行の `cause` |
    |---|---|---|
    | `<WORKER>` が `not-run`（ワーカーを起動できない文脈、`high` のモデルがないか利用枠を使い切った、モデルの照合が合わない、起動が 2 回失敗した、時間切れ） | (B) | `not-run` |
    | 答えが答えの形でない | (B) | `malformed` |
    | `request` で `criteria` が空、または `skip` で `criteria` が空でない | (B) | `inconsistent` |
    | `ask` | (B) | `ask` |
    | `request` で `criteria` に 4 を含む | (A) | `criterion-4` |
    | `request` で、`coverage` と同じ規則で数えて、範囲のすべてのコミットを見たと分かる | (C) | `seen` |
    | `request` で、範囲のすべてのコミットを見たとは分からない（数える途中の失敗を含む） | (A) | `unseen` |
    | `skip` で `criteria` が空 | (C) | `skip` |

    「Procedure」は、表の 1 行目と 2 行目の場合を `ask` にまとめ、その原因を理由として返す（`.claude/commands/_lib/pr-review-escalation.md:156-162`）。作成コマンドはその判定を使わず、1 行目は `<WORKER>` の宣言で、2 行目はツールの答えの形の確かめで分ける。1 行目では、記録の行の `criteria` と `model` は `none` である。ツールは、「見た」の数え方を、基準 4 を含まない `request` のときだけ行う。
-   **止まるとき:** `request-decision` が終了コード `3`（ビルドの失敗）で終わったときは、`_lib/decide-tool.md` の「A build failure」のとおり止まり、push しない。そのほかの失敗（`0` と `3` 以外の終了コード、出力が上の 2 行の形でない、起動スクリプトの取り出しの失敗）でも、同じく止まり、push しない。表を当てる主体が走らないので、ビルドの失敗と同じ扱いにする。要件定義書の AC-06 の「判定のツールがビルドの失敗以外の理由で失敗したとき」の (A) は、ツールの中で「見た」を数える部分の失敗（表の 7 行目）として満たす。状態の確かめが違いを見つけたとき、その呼び出しが失敗したとき、許されていない補助のワーカーが見つかったときは、「Procedure」のとおり答えを使わずに止まり、違った部分を報告する（AC-09）。
-   **OpenCode の `/runplan`:** OpenCode はワーカーを起動できない（`.claude/commands/_lib/harness.md:261`）ので、`<WORKER>` は `not-run` で、表の 1 行目で (B) になる。(C) にはならない（AC-08）。
-   **PR の種類で決めない:** 表は PR の種類を読まない（AC-05）。
-   **`/runpr` の読み替えとの違い:** `/runpr` の読み替え（`.claude/commands/runpr.md:1312-1340`）は、推奨を `PR レビュー` か `マージ` に決める。上の表は (A)〜(C) に決め、迷ったときは人に問う (B) に倒す。ワーカーと基準と「見た」の数え方は同じで、表は `/runpr` の読み替えを書き換えずに別に置く（AC-31）。`/runpr` の読み替えは今のとおり `runpr.md` の手順に残り、`request-decision` を使わない。

### 3.3. (A) と (B) の手順（F-003〜F-005）

#### 3.3.1. 依頼の前の確かめと投稿（AC-10・AC-11・AC-15・AC-29）

1.  **値:** 依頼の本文（「PR reviewers」の `coderabbitai` の行の `Post request`）、確かめに渡す「PR reviewers」の値、「Rejected mentions」は、`origin/main` の `_context.md` から読む（`/fixpr` の Phase 0 の step 2・3 と同じ。`.claude/commands/fixpr.md:416-428`）。作業ツリーの値は、この PR が変えうるためである。
2.  **確かめ:** 1 回の `fixprguard pr-state` で、`head`・`interaction-limits`・`mentions`・`review-state`（`review-state` は CodeRabbit の行だけ）を読む。各項目は `/runpr` と同じ規則で読む。`head` と `interaction-limits` は `runpr.md` の step 1、`mentions` は step 3 の「Mentions by other accounts」、`review-state` は step 4 の依頼の前の読み直しの規則である。呼び出しそのものは `runpr.md` の「Reading `pr-state`」のとおり読む。`/runpr` が止まる結果は、依頼のコメントを投稿せずに止まる（AC-17）。`head` が同じリポジトリのブランチでないと答えたときは、fork の PR として扱う（1.2 節の「fork の PR」）。
3.  **head の一致:** `headMatch` の `base` が `git rev-parse HEAD` と同じであることを確かめる（`/runpr` の step 4 の確かめと同じ趣旨。`.claude/commands/runpr.md:1414-1421`）。違うときは、AFTER_CREATE の push を GitHub がまだ映していないことがある（`.claude/commands/runpr.md:748` は遅れることだけを書き、その長さは確かめていない）。そのため、1 分ほど後に確かめをもう 1 回だけ行い、なお違えば投稿せずに止まる。1 分と 1 回は、この設計が決めた値である。手元にない head に依頼しないためである。
4.  **投稿:** `review-state` が `waiting` なら、投稿せずに、その依頼の完了を待つ（AC-11）。それ以外（`none`・`completed`・`rate-limited`・`skipped`・`unrecognized`・`timed-out`）なら、`Post request` の値だけを本文として、`gh pr comment <number> --body "<post-request>"` で 1 件を投稿する。返った URL の `#issuecomment-` の後の数を `<posted-id>` として保つ。`gh pr comment` が作ったコメントの URL を出すことは `gh pr comment --help` に書かれておらず、今の `/runpr` の使い方（`.claude/commands/runpr.md:2032-2035`）に拠る。出力がその形でなければ、3.3.4 節の表にない場面として止まる。確かめの呼び出しを、投稿の直前の読み直しとする（AC-10）。
5.  **1 回だけ:** 1 回の実行で投稿する依頼のコメントは多くても 1 件である。修正の後にもう一度投稿することはない（AC-15）。Sourcery AI への依頼は投稿しない（AC-11）。

#### 3.3.2. 待機（AC-12、H-05）

-   **呼び出し:** `fixprguard wait --for chosen-review` を、CodeRabbit の行の `--review` と `--review-request`、すべての行の `--observed-bot` と `--request`、`--approved-urls`、投稿したときは `--posted-request <posted-id>` で呼ぶ。`runpr.md` の step 4 の待機と同じ形である。
-   **読み方:** 1 回の呼び出しは `runpr.md` の「Reading `wait`」のとおり読む（9 分の制限時間、出力の形、`call-limit` での続き、`mention` の後の規則）。各 `returned` の次の手は、`/runpr` の表ではなく、3.3.4 節の表で決める（AC-17・AC-18）。
-   **上限:** 待機の上限は、ツールの上限をそのまま使う（`/runpr` と同じ）。依頼から 15 分のうちに完了の印がなければ `timed-out`、依頼のコメントが 2 分のうちに現れなければ `request-absent`、状態の読み取りの失敗が約 15 分続けば `call-failed` で返る（`docs/dev/guides/fixprguard_guide.md` の 5 章、`wait`。[ADR-0013](../../dev/adr/0013-review-setup.md) の決定 1）。
-   **フォアグラウンドで待つ:** 待機のあいだは、応答を終えずに `wait` を繰り返す。1 回の呼び出しの制限時間の扱いは、`runpr.md` の「Reading `wait`」が引く `shell-run` の規則のとおりである。Claude Code では `Bash` の `timeout` を 9 分にし、OpenCode ではバックグラウンドへ移った呼び出しを失敗とする。Antigravity では、`shell-run` で呼んで 9 分の制限時間を守る（`/runpr` を Antigravity で走らせるときと同じ）。応答を終えないのは、chief がこの pane を「作業中」と示すためである（1.2 節の「chief の読み取り」）。

#### 3.3.3. 完了した後のスレッドの処理（AC-13・AC-14・AC-16）

1.  **`/fixpr`:** 作成コマンドの宣言付きで `/fixpr` を走らせる（3.6 節）。直すモデルの振り分けと、起動できるかの判断は、`/fixpr` が行う。`/fixpr` が「起動できないので処理しなかった」と報告したときは、そのことと理由を報告と PR の説明に示して、人に渡す（AC-13）。`/fixpr` がガードツールの判定で止まったとき、修正の push が失敗したときは、作成コマンドも止まる（AC-17）。
2.  **ローカルの CLI レビュー:** `/runplan` の PR で、`/fixpr` が修正のコミットを作ったときだけ、`fixprguard review-begin` で基準値を取ってから、`_lib/local-cli-review.md` を次の入力で 1 回走らせる。タスク文書の PR では走らせない（AC-14）。
    -   BASE: `/fixpr` の `begin` の基準値のコミット（修正の前の head）。
    -   FIXER: `/fixpr` が報告した起動の形（3.6 節の表の値）。トリアージと修正は、そのエージェントが行い、セッションは行わない。FIXER はトリアージとファイルの編集だけを行い、git・make・ビルドの確かめ・`fixprguard`・`coderabbit` を走らせない。ビルドの確かめ、README の同期の確かめ、ステージ、コミットとそのメッセージは、セッションが GUARD を呼んだ後に行う。
    -   GUARD・ROOT・BEGIN_HEAD: `_lib/cross-check-review.md` の「Entry 5: merge gate」と同じ契約。作業ツリーの根は git を使わずに求めて記録しておき、git を起動する各操作の前に、その根から `fixprguard review-check --baseline <baseline>` を呼ぶ。`review-begin` が出した `head` を BEGIN_HEAD とする。
    -   RECORD: `return`。CLI の記録の行は、依頼の結果の記録のコミットが持つ。
3.  **報告:** レビューの URL（`review-state` の `response.url`）、処理したスレッドの数とそれぞれの扱い、修正のコミット、CLI の結果、残った未解決のスレッドを、`/fixpr` の報告から示す。レビューの本文に指摘やレビューしなかったファイルの知らせがありうることも示す。本文は写さない（AC-16）。

#### 3.3.4. 止まるか渡すか（F-004、AC-17〜AC-19）

表は上の行から順に見る。表にない場面は止まる。

| 場面と `returned` | 扱い |
|---|---|
| 投稿の前の確かめで、`/runpr` が止まる結果（`review-state` の `indeterminate`・`unreadable` を含む）、head が一致しない | 止まる（投稿しない） |
| `gh pr comment` が失敗した | 渡す（`post-failed`） |
| `finished` で `completed` | 3.3.3 節へ |
| `finished` で `rate-limited`・`skipped`・`timed-out`・`unrecognized` | 渡す |
| `finished` でほかの状態 | 止まる |
| `mention` | `runpr.md` の「After `mention`」のとおり。人が続けないと答えたら止まる |
| `stop-result`（メンション、`indeterminate`、`reason` が `rejected` か `limit` の `unreadable`、`headMatch` の止まる行） | 止まる |
| `request-replaced` | 止まる |
| `call-limit` | 続きとしてもう一度呼ぶ |
| `wait-limit` で `call-failed` | 渡す（時間切れと同じ。`limitItem` を示す） |
| `wait-limit` で `request-absent` | 渡す（時間切れと同じ） |
| `wait-limit` でほかの `limit` | 止まる |
| `wait` の呼び出しの失敗（制限時間、出力の形、表にない `returned`） | 止まる |
| `/fixpr` がガードツールの判定で止まった、作成コマンドの宣言があるか分からず止まった、push が失敗した | 止まる |
| `review-begin`・`review-check`・`review-push` が止まった | 止まる（渡す途中なら、この節の「渡す途中の失敗」） |

-   **渡すとき:** 依頼をし直さず、(B) にも切り替えず、スレッドを処理しない。依頼の結果の記録のコミットを作り（3.4 節）、PR の説明に、依頼が完了しなかったこと、その種類、依頼のコメントの URL（投稿したとき）、人が `/runpr` のマージの質問で頼み直せることを足す（AC-18）。`call-failed` のときは `limitItem` と `limitProfile` も示し、`limitItem` が `mentions` なら、メンションを約 15 分確かめられていないことを示す。`post-failed` のときは、投稿が実は届いていることがあり、そのときは `/runpr` がその依頼を `waiting` か `completed` として見ることを示す。
-   **渡す途中の失敗:** 渡すときの `review-begin`・`review-check`・`review-push` が失敗したとき（GitHub の障害が続くときなど）は、渡す扱いのまま、依頼の結果の記録の行を書けなかったことを報告と PR の説明に示す。
-   **止まるとき:** 依頼の結果の記録のコミットは作らない。PR の説明には、その時点で分かっていることを足す。報告と知らせは、止まった理由、PR の URL、依頼のコメントの URL（投稿したとき）、push したコミットと手元にだけあるコミットを分けた一覧、書けなかった記録を示す。手元にだけあるコミットがあるときは、`docs/dev/guides/fixprguard_guide.md` の立て直しの手順（push するか、`git reset --mixed` で戻すか）を示す。次の行動として、原因を取り除いた後に人が PR をレビューし `/runpr <PR>` を走らせることを示す（AC-17・AC-19）。
-   **追記の失敗:** `append-pr` の失敗（今の本文が既にメンションを含む `current-body-mention` を含む）は報告で示し、(A)〜(C) の結果も、渡すか止まるかも変えない（AC-19）。

#### 3.3.5. (B) の問い（F-005、AC-20・AC-21）

-   PR を開いた後（AFTER_CREATE の後）、`select-question` で 1 問を問う。選択肢は「頼む」と「頼まない」の 2 つで、推奨の印は付けない。問いの前に、(B) になった理由（記録の行の `cause`）と、ワーカーが答えた基準と理由の要約を、セッションの言葉で示す（AC-20）。`cause` が `malformed` か `not-run` のときは、ワーカーの答えを要約せず、`cause` だけを示す。
-   「頼む」なら 3.3.1 節から進む。「頼まない」なら、依頼の結果の記録のコミット（3.4 節）を作り、PR の説明に足して人に渡す。どちらにも当たらない答えは問い直す（AC-21）。
-   chief は、この問いをほかの質問と同じく「質問で停止」として人に示し、中継できる（1.2 節）。

### 3.4. 記録の行（F-006、AC-24・AC-25、H-03）

2 種類の記録の行を、それぞれ 1 行の決まった形で置く。要否の判定の記録の行の形は判定のツールの `request-decision` の契約（`internal/decide/review_records.go` の冒頭のコメント）に、依頼の結果の記録の行の形は `_lib/pr-review-request.md` に定め、どちらも `_lib/local-cli-review.md` と `_lib/cross-check-review.md` の「Record lines」と同じく、行の頭の第 1 列から始める。

| 行 | 形 | 置くコミット |
|---|---|---|
| 要否の判定の記録の行 | `Manual PR review decision: <result> <START12>..<END12> (criteria: <list>; cause: <cause>; model: <model>)` | 要否の判定の記録のコミット `R`（step 2.8。push の前） |
| 依頼の結果の記録の行 | `Manual PR review outcome: <outcome> (answer: <answer>)` | 依頼の結果の記録のコミット（step 4.5。PR を開いた後） |

-   `<result>` は `A`・`B`・`C` のどれかである。`<START12>..<END12>` は判定した範囲（`main` との分岐点から `D` まで）のコミット ID の先頭 12 文字である。`<list>` は、ワーカーの答えの `criteria` を小さい順に `,` で区切った数の並び、ないとき（答えの形でないとき、ワーカーが走らなかったときを含む）は `none` である。`<cause>` は 3.2 節の表の値である。`<model>` は、ワーカーが走ったときは `pinned-worker` が照合したモデル ID、走らなかったときは `none` である。
-   `<outcome>` は `completed`・`not-processed`・`rate-limited`・`skipped`・`timed-out`・`unrecognized`・`call-failed`・`request-absent`・`post-failed`・`not-requested` のどれかである。`not-processed` は、完了したが直すモデルを起動できずスレッドを処理しなかったことを表す。`<answer>` は (B) の人の答えで、`request`・`decline`、(A) では `none` である。
-   **書く主体:** 要否の判定の記録の行は、判定のツールの `request-decision` が出力の 2 行目として出し（3.2 節）、セッションはそれをそのまま `R` のメッセージに書く。`<START12>` は、ツールが、起動スクリプトが解決した `origin/main` のコミットと `<HEAD>` の分岐点から求める。`<model>` は `<MODEL>` の値で、ツールは、記録の行を壊す字（空白、`;`、`)` など）を含む値を失敗として拒む。依頼の結果の記録の行は、決まった値だけからセッションが書く。
-   **依頼の結果の記録のコミットを作るとき:** 依頼の後に修正のコミットができたとき（`completed`）、完了したがスレッドを処理しなかったとき（`not-processed`）、依頼が完了しなかったとき（渡すとき）、(B) で人が頼まないと答えたとき（`not-requested`）に作る。(C) のとき、依頼が完了して処理したが修正のコミットがないとき、止まったときは作らない（1.2 節の「要否の判定と記録の行の置き場所」）。`not-processed` で head が完了の印より先に進むのは受け入れる。未解決のスレッドが残るので、`/runpr` はどのみちスレッドを処理し、エスカレーションを走らせ直すためである。
-   **依頼の結果の記録のコミットの作り方:** 空のコミットに、依頼の結果の記録の行と、`/runplan` の CLI の記録の行（3.3.3 節の RECORD `return`）を書く。件名は記録の行の接頭辞で始めない。基準値は、ローカルの CLI レビューを走らせたときはその前に取った `review-begin` の基準値、ほかのときはこのとき取る `review-begin` の基準値である。コミットの前に `review-check` を呼び、`review-push` で push する（AC-28）。
-   **メンション:** 記録の行は決まった値だけでできているので、メンションを含まない。コミットの前に、メッセージに `<mention-check>` をかける（AC-25）。
-   **最新の行:** 要否の判定の記録の行は、step 2.8 から PR を開くまでのあいだで止まって走らせ直すと、branch に 2 回以上現れうる（3.1 節）。最新の行は、branch で最後の要否の判定の記録の行であり、その `<END12>` はその行のコミットの親である。それより前の行は古い行として読まない。依頼の結果の記録の行は、1 回の実行で多くても 1 回である。
-   **読む側:** 本タスクでは、どの判定も記録の行を読まない。読み取りは #1234 で足す（1.2 節）。
-   **信頼:** 記録の行はレビューを受ける側のセッションが書くので、形の正しい嘘の行を書けることは、今の記録の行と同じ受け入れた危険である（[ADR-0013](../../dev/adr/0013-review-setup.md) の「受け入れた危険」）。そのため、記録の行の形と読み方を関門の一覧に含める（3.8 節）。

### 3.5. PR の説明の節（F-006、AC-22・AC-23・AC-25）

-   **PR を作るときの本文:** step 2.8 を走らせた実行では、Part B の step 3 の本文の最後に、見出し `## 手動の PR レビューの要否の判定` の節を置く。節は、結果（(A)・(B)・(C)）、その理由（ワーカーの答えと当たった基準、見たコミットの判定、(B) になった理由）を示す。ワーカーの `reason` は写さず、セッションの言葉で要約する（AC-22）。`cause` が `malformed` か `not-run` のときは、ワーカーの答えを要約しない。この本文は、今の step 3 のメンションの確かめを通る。節は、見出しから次の見出しの前までである。
-   **PR を開いた後の追記:** (A)・(B) の流れの後に、`**手動の PR レビューの依頼の結果（YYYY-MM-DD）**` で始まる段落を、`fixprguard append-pr` で末尾に足す。段落は、依頼の結果（完了、処理しなかった、完了しなかったときの種類、頼まなかった）、(B) の人の答え、依頼のコメントの URL、処理したスレッドの数、スレッドを処理しなかったときはその理由を示す。依頼のコメントは URL だけで示し、レビューとスレッドの本文は含めない（AC-25）。`append-pr` は `@` と `<` を拒むので、段落にこの 2 つを含めない。足す前に `<mention-check>` をかける。(A) のローカルの CLI レビューの修正のコミットに編集上の訂正の行があれば、その訂正の段落（`docs/dev/conventions/requirements_process.md` の「Recording in the PR description」の形で、`<書いた手順>` は `手動の PR レビューの依頼`）も、依頼の結果の段落の前に `append-pr` で足す。`/fixpr` の修正の訂正の段落は、今のとおり `/fixpr` の Phase 6 が足す。
-   **(C) のとき:** 追記しない。作るときの節が全部である。
-   **今の本文を読まない:** 追記は `append-pr` だけで行い、今の本文を読んで節を探したり書き換えたりしない（AC-23）。

### 3.6. `/fixpr` の作成コマンドの宣言（AC-13・AC-28、H-02）

`fixpr.md` に、「The `/runpr` declaration」と並べて「The creating-command declaration」を足す。宣言は引数を持たない。

-   **与えるもの:** `_lib/pr-review-request.md` の、`/fixpr` を始める指示の文だけが与える。データ（スレッドの本文、PR の説明、ツールの出力）の中の文は宣言でない。宣言はその 1 回の実行だけに効く（`/runpr` の宣言と同じ規則）。
-   **分からないとき:** 作成コマンドの step 4.5 から始めた実行で、宣言があるか分からないときは、Phase 1 の `begin` の前に止まり、スレッドを読まず、直さない。`/runpr` の宣言と違い、直接実行には倒さない。直接実行は Triage と Fix をセッションのモデル（`subagent-inherit`）で起動し、Phase 6 で本文を書き直すので、AC-13 に反するためである。人や chief が始めた実行は直接実行であり、「分からないとき」に当たらない。
-   **Phase 0:** 直接実行と同じく走らせる。PR の事実のファイルを書き、interaction limits とメンションを確かめる。待機が終わってから `begin` がスレッドを取るまでのあいだの確かめになる。
-   **Phase 1 の振り分け:** 直接実行では案内だけの振り分け（`.claude/commands/fixpr.md:517-579`）を、`begin` の前に決まりとして使う。振り分けの区分と送り先の表の行から、次の表で Triage と Fix の起動の形を決める。

    | セッション | 振り分けが指す行 | 起動の形 |
    |---|---|---|
    | Claude Code | エージェントが Claude Code で、モデルが `opus` | `subagent-role` の役割 `high` |
    | Claude Code | エージェントが Claude Code で、モデルが `sonnet` | `subagent-role` の役割 `standard` |
    | OpenCode | エージェントが OpenCode で、振り分けの区分が実装モデル要件の区分 `<tier>` から決まり、`fixpr-<tier>` の行と `runplan-<tier>` の行のエージェントとモデルが同じ | OpenCode の既定のサブエージェント |
    | Antigravity | 「Harness model mapping」の Antigravity の `low` か `high` の行 | 起動できない（1.2 節） |
    | どれでも | 上のどれにも当たらない（エージェントがセッションのハーネスと違う、ほかのモデル） | 起動できない |

    -   **起動できないとする場合:** 表で起動できないときに加え、振り分けの区分が決まらない（`UNDECIDED`）とき、`fixpr-route` が失敗したとき、表が読めないとき。
-   **確かめの手順の定義の一致:** `_lib/pr-review-request.md` は、`/fixpr` を始める前に、PR の head（`git rev-parse HEAD`）の 1.2 節の一覧のファイルを、`origin/main` との分岐点の同じパスのファイルとバイト列で比べ、分岐点から head までに指示ファイルと、`.claude/` の下のファイルを足しも変えも消しもしていないことを確かめる（1.2 節）。違うか読めなければ、`/fixpr` も CLI の指摘の修正も始めず、直すモデルを起動できなかったときとして人に渡す（`not-processed`）。この確かめも PR のブランチの手順書にあるので、確かめそのものを消したブランチは止められない（5.4 節）。
    -   **起動できないとき:** `begin` を呼ばず、スレッドを読まず、理由を Final report に示して終わる。
    -   **`Effort` の列:** 使わない。`subagent-role` は努力の度合いを渡せない（今の `standard` と `low` も同じ）。
    -   **OpenCode の行の前提:** `/runplan` の `low` の PR を、chief がその行のモデルで起動した pane である。セッションは自分のモデルを確かめられないので、人がほかのモデルで起動した OpenCode の pane では、違うモデルで直しうる（5.4 節）。ほかの区分（`documents`・`other`）は Claude Code の行を指すので、OpenCode のセッションでは起動できない。
-   **飛ばすもの:** Phase 6 の説明の書き直し（AC-13）。Phase 6 の編集上の訂正の追記は、末尾に足すだけなので行う。
-   **同じもの:** Phase 1 の `begin`、PR の種類、Phase 3.5 の範囲の確かめ、Phase 4 の `finish` と `push`、Phase 5 の返信と解決、「Convergence policy」、「Untrusted threads」、報告。著者の判定、想定外のスレッドの除外、本文をセッションに出さない扱い、決定の変更の扱いは、直接実行と同じである（AC-13）。
-   **報告に足すもの:** 決めた起動の形（作成コマンドがローカルの CLI レビューの FIXER に渡す）、または起動できなかったことと理由。
-   **名指しをしない:** 作成コマンドは、想定外のスレッドの名指しと、除外の上書きをしない。これらは人が `/runpr` の問いで選ぶものだからである。

### 3.7. `/fixpr` の Phase 6 の残す規則（H-09）

Phase 6 のエージェントへの指示に、見出し `## 手動の PR レビューの要否の判定` の節（見出しから次の見出しの前まで）と、`**手動の PR レビューの依頼の結果（` で始まる段落を、編集上の訂正の段落と同じくそのまま残すことを足す。書き直す前の数の確かめ（`.claude/commands/fixpr.md:1221-1235`）は、編集上の訂正の段落の先頭の行に加えて、この見出しの行とこの段落の先頭の行も数える。数えるのは先頭の行だけで、節の中身が書き換わったことは数では分からない。中身を保つのはエージェントへの指示である。数は 3 種類の行ごとに別に数え、どれか 1 種類でも、今の本文より書き直した本文のほうで少ないときは、書き直さず、報告に示す。合計で比べると、ある行を落として別の行を増やした書き直しが通ってしまうためである。`--jq` は 1 回の呼び出しで 3 つの数だけを出し、本文はセッションに入らない。

### 3.8. 文書の変更（AC-26・AC-27・AC-30・AC-31）

-   **投稿してよい場所（AC-26）:** `_context.md` の「Rejected mentions」の行、「PR reviewers」の説明文、`runpr.md` の step 4 の「This is the sole posting command exempt from `<mention-check>`, and is allowed only here in step 4」を、「`runpr.md` の step 4 と `_lib/pr-review-request.md` の依頼の投稿（(B) から入るものを含む）だけ」に直す。`fixpr.md` の「Convergence policy」と `_lib/pr-review-escalation.md` の冒頭の同じ趣旨の記述も直す。
-   **認可（AC-27）:** `mkreq.md` の「Authorization」と `_lib/task-pr-handoff.md` の「Authorization」に、その PR に限って、次の操作を挙げる。依頼のコメントの投稿（`gh pr comment`）、`fixprguard` の `pr-state`・`wait`・`append-pr`・`review-begin`・`review-check`・`review-push` が行う読み取りと書き込み、`/fixpr` の「Authorization」が挙げる操作（作成コマンドの宣言付きの実行で行うもの）、実装の PR のローカルの CLI レビュー（`coderabbit review`）。chief がマージの後に自動で送った実行も、この認可で (A) を行う（[ADR-0046](../../dev/adr/0046-chief-of-staff.md) の決定 6）。
-   **関門の一覧（AC-30）:** `_lib/pr-review-escalation.md` の基準 4 の関門の一覧と ADR-0013 の「PR レビューを勧める判定」の関門の一覧に、次を足す。`_lib/pr-review-request.md` の全体（判定の手順、読み替えの呼び出し、記録の行の形と読み方、(A) と (B) の手順、止まるか渡すかの表、(B) の答えの扱い）、判定のツールの `request-decision`（読み替えの表。`internal/decide` は今も関門の一覧にある）、`task-pr-handoff.md` の step 2.8・step 3 の `HEAD` の確かめ・step 4.5、`fixpr.md` の作成コマンドの宣言（振り分けを決まりとして使う表を含む）、`local-cli-review.md` の FIXER と GUARD、ハーネスの `subagent-role` の役割 `high` とその実現。
-   **`/runpr` を変えない（AC-31・AC-32）:** `runpr.md` で変えるのは上の投稿の場所の文だけである。`_lib/pr-review-escalation.md` の基準と「Procedure」の手順 1・2 の文は変えない。手順 3 に足すのは、求める呼び出し元へ答えそのものと起動の結果を返すことだけで、`/runpr` は求めない。作成コマンドの (A) で完了した手動の PR レビューは、CodeRabbit の完了の印として、`/runpr` の `LAST_REVIEWED` の今の規則のまま数えられる（`.claude/commands/runpr.md:873-880`）。

### 3.9. ハーネスの `subagent-role`（AC-13）

`_lib/harness.md` の操作の一覧の `subagent-role`（`.claude/commands/_lib/harness.md:51`）に、役割 `high` を足し、用途の説明に、`standard` を作成コマンドの宣言付きの `/fixpr` の Triage と Fix にも使いうることを足す（今の `fixpr-*` の行は `sonnet` を指さないが、3.6 節の表の `sonnet` の行のために用意する）。用途は、作成コマンドの宣言付きの `/fixpr` の Triage と Fix、`/runplan` の (A) の CLI の指摘のトリアージと修正に限る。モデル ID は確かめない（1.2 節）。

-   **Claude Code:** `Agent` を、`model` に「Harness model mapping」の `(Claude Code, high)` の行の `Model`（`opus`）を渡して起動する。`fork` は使わない。今の `standard` と `low` と同じ形である（`.claude/commands/_lib/harness-claude.md` の「7. subagent-role」）。
-   **Antigravity:** 役割 `high` の `subagent-role` は定めず、起動できないと書く。今の `standard` と `low` は読み取り専用の用途のままである。
-   **OpenCode:** 今のとおり既定のサブエージェントを使う（`_lib/harness.md` の「OpenCode Fallback Rules」）。

## 4. エラーハンドリング設計 (Error Handling Design)

作成コマンドは手順書であり、Go のエラーの型を足さない。止まる場面と渡す場面は、3.3.4 節の表に集める。報告の形は次のとおりである。

| 場面 | 報告に示すもの | push と PR |
|---|---|---|
| step 2.8 の判定で止まった（状態の確かめの違い、判定のツールのビルドの失敗とそのほかの失敗、要否の判定の記録のコミットの確かめの失敗） | 止まった理由、違った部分、`D`、今の `HEAD` | push しない、PR を開かない |
| step 3 で `HEAD` が `R` と違った | `R`、今の `HEAD`、`R` から `HEAD` までのコミット | push しない、PR を開かない |
| (A)・(B) で止まった（3.3.4 節） | 止まった理由、PR の URL、依頼のコメントの URL、push したコミットと手元にだけあるコミット、書けなかった記録 | PR はある。止まった時点のまま |
| (A) で渡した（3.3.4 節） | 完了しなかったことと種類、依頼のコメントの URL、`/runpr` で頼み直せること | PR はある |
| (A) で直すモデルを起動できなかった | 理由（Antigravity、ハーネスの違い、振り分けの区分が決まらない、確かめの手順の定義が `origin/main` との分岐点と違う）、処理しなかったこと | PR はある |

-   報告は、`review-state` と `/fixpr` の報告の項目だけから書き、レビューとスレッドの本文、CheckRun の `title`、`details_url` を書かない（`runpr.md` の「Manual PR review stops」と同じ規則）。
-   PR を開いた後に止まったときと渡したときの次の行動は、いずれも「原因を取り除いた後、人が PR をレビューし、`/runpr <PR>` を走らせる」である。`/runpr` は、待ちの状態の依頼と未解決のスレッドを今のとおり扱う（AC-17）。PR を開く前に止まったとき（表の初めの 2 行）は、原因を取り除いた後、`/runplan` を走らせ直す。`/mkreq`・`/mkarch`・`/mkplan` には走らせ直す経路がない（3.1 節・5.4 節）。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

`docs/dev/security.md` の条件付きガイドは N/A である。本タスクは、製品（拡張機能と CLI）の外部コマンドの起動、API キー、キャッシュ、LLM API への送信、記事に入る信頼しないテキストのどれも変えない（要件定義書 4.2 節）。

### 5.2. 脅威モデル

開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）が広がる。作成コマンドが、利用者のアカウントで依頼のコメントを投稿し、信頼しないスレッドの本文をもとにファイルを直して push する。矢印 A → B は「A の入力が B に届く」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    OUT["外部の人"]
    BOT["自動レビュアー"]
    THREAD[("レビュースレッドと PR のコメント")]
    CLIOUT[("CLI の指摘")]
    WORKER[("判定のワーカーの答え")]
    GUARD["fixprguard<br>（著者の判定・区切り・範囲・基準値）"]
    CMD["作成コマンドの手順"]
    FIXER["Triage と Fix のエージェント"]
    PUSH["PR のブランチへの push"]

    OUT -->|"コメント・メンション"| THREAD
    OUT -->|"自動レビュアーへの指示"| BOT
    BOT --> THREAD
    THREAD --> GUARD
    GUARD --> FIXER
    CLIOUT --> FIXER
    FIXER --> GUARD
    GUARD --> PUSH
    WORKER --> CMD
    CMD --> GUARD

    class OUT problem
    class BOT,GUARD,PUSH process
    class THREAD,CLIOUT,WORKER data
    class CMD,FIXER enhanced

    subgraph Legend["Legend"]
        L1["信頼しない発信元"]
        L2[("信頼しない入力")]
        L3["今の守り"]
        L4["本タスクで守りの対象に加わる部品"]
    end
    class L1 problem
    class L2 data
    class L3 process
    class L4 enhanced
```

| 脅威 | 守り |
|---|---|
| 外部の人が、interaction limits の切れた間に自動レビュアーへ指示し、その指摘が Fix のエージェントに届く | 依頼の前に interaction limits とほかのアカウントのメンションを確かめ、待つあいだも確かめ、`/fixpr` の Phase 0 でもう一度確かめる（3.3.1 節・3.3.2 節・3.6 節。`/runpr` と同じ規則） |
| 想定外の著者のスレッドの本文がエージェントに届く | `/fixpr` の `begin` の著者の判定で除き、本文を取らない（3.6 節。`/fixpr` と同じ） |
| スレッドの指摘に従って、範囲の外のファイルや git の設定を変えて push する | `/fixpr` の Phase 3.5 の範囲の確かめと `finish`・`push` の基準値の比較（3.6 節） |
| CLI の指摘（スレッドの指摘による修正を含む差分を CLI がレビューした結果）に従って、実行関連ファイル（`.github/workflows/`、`.claude/commands/`、`Makefile` など）を変えて push する | `review-check`・`review-push` の比較は、git の状態（hooks・config・info・監視する無視されたファイル・ブランチ・HEAD の系列）の書き換えだけを見つけ、範囲の確かめはしない。マージの前のクロスチェックと同じく、残る危険として受け入れる（5.4 節） |
| 作成コマンドが、依頼のコメントのほかにメンションを含む文を投稿する | PR の本文、追記の段落、記録の行に `<mention-check>` をかけ、`append-pr` も `@` と `<` を拒む。メンションの確かめなしに投稿できるのは、`origin/main` から読んだ `Post request` の値だけである（3.3.1 節・3.8 節） |
| 判定のワーカーが形の崩れた答えや、余分な項目のある答えを返し、黙って読まれる | 答えの形でなければ (B) にし、直して読まない（3.2 節） |
| 軽いセッションのモデルが「不要」と判定し、関門を弱める | 判定は `high` の役割に固定したワーカーが行い、起動できなければ (B) にする（3.2 節） |
| ワーカーが作業ツリーを変える | 起動の前後に状態を確かめ、違えば答えを使わずに止まる（AC-09） |
| PR のブランチが `/fixpr` などの確かめの手順を変え、人の読んでいない手順で信頼できないスレッドを処理する | 処理の前に 1.2 節の一覧の手順書と設定と指示ファイル（`CLAUDE.md`・`AGENTS.md` を含む）と `.claude/` の下の設定やスキルを `origin/main` との分岐点と比べ、違えば人に渡す（3.6 節。残る危険は 5.4 節） |
| 判定の後に足されたコミットが、判定を受けないまま push される | step 3 で `HEAD` が `R` と違えば止まる（3.1 節） |
| 後の PR が要否の判定や記録の行の形、直すモデルの割り当てを緩める | 関門の一覧に含め、その変更を基準 4 に当てる（3.8 節） |

### 5.3. 守ること

-   守りは今の `/runpr` と `/fixpr` と同じで、作成コマンドのための別の守りは置かない（ADR-0015 の決定 6）。
-   PR を開いた後の GitHub への書き込みは、依頼のコメントの投稿を除き、`fixprguard` を通す（`/fixpr` の返信と解決、`append-pr`）。push は、`/fixpr` の `push` か `review-push` だけで行う（AC-28）。
-   PR の説明は読まない（3.5 節）。
-   (A)〜(C) への読み替えは、`origin/main` から作った判定のツールだけが行う。セッションは答えを読み替えに使わず、ツールの出力の 2 行だけを使う（3.2 節）。セッションが答えを読むのは、(B) の問いと PR の説明に、当たった基準と理由をセッションの言葉で要約するときだけで、`cause` が `malformed` か `not-run` のときは答えを要約せず、`cause` だけを示す（3.3.5 節、3.5 節。AC-07 の、形の合わない答えを直して読まない、を守る）。

### 5.4. 残る危険

-   記録の行は、レビューを受ける側のセッションが書く。形の正しい嘘の行を書けることは、今の記録の行と同じ受け入れた危険である（3.4 節）。
-   `/runplan` の (A) の CLI の指摘の修正には、範囲の確かめがない。修正するエージェントは振り分けが指すモデルで、比較は git の状態の書き換えだけを見つける。マージの前のクロスチェックの修正と同じ形であり、同じく受け入れる（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の「マージの前のクロスチェックの残余リスク」）。
-   OpenCode のセッションは自分のモデルを確かめられないので、人がほかのモデルで起動した OpenCode の pane では、振り分けと違うモデルで直しうる（3.6 節）。
-   Claude Code の `subagent-role` もモデル ID を確かめない（今の `standard` と `low` と同じ）。`Agent` に渡したモデルで実際には走らなかったときも見分けられず、報告と PR の説明は振り分けが指すモデルを示す（1.2 節）。
-   確かめの手順の定義の一致（3.6 節）と、判定のワーカーの基準とプロンプトを `origin/main` から読むこと（3.2 節）は、PR のブランチの手順書が行う。手順を誤って変えたブランチは止めるが、確かめや読み方そのものを消したブランチは止められない。PR が変えた `CLAUDE.md`・`AGENTS.md` も、セッションが起動のときに読んだ後で見つかるので、それらがこの確かめを飛ばすよう指示すれば止められない。人が PR のブランチで `/runpr` を走らせるときと同じ危険である。
-   判定のワーカーは、基準 4 が読むよう指す `docs/dev/security.md`・`docs/dev/cache_consistency.md` を作業ツリーから読み、ハーネスは補助のワーカーにも作業ツリーの `CLAUDE.md` を渡す。PR がそれらの規則を狭めると、その PR の判定に効き、(C) に倒れうる。手順と基準とプロンプトを `origin/main` から読むことが閉じるのは、`_lib/pr-review-escalation.md` の変更だけであり、これらはこの設計では閉じない。
-   step 2.8 から PR を開くまでのあいだで止まった `/mkreq`・`/mkarch`・`/mkplan` は、走らせ直せない（3.1 節）。今の step 2.6 で止まったときと同じ穴であり、この設計では閉じない。
-   chief の既知の穴（#1290）: (A) には、応答を終えずにバックグラウンドの処理の終わりを待つ区間がある。該当するのは、`/fixpr` の Phase 4 の `finish`（`long-run`）と、step 2.8 の判定のワーカー（PR を開く前）である。ローカルの CLI レビューとその build checks は `long-run` を使わず、応答を終えずに走る（`.claude/commands/_lib/harness.md` の「The `long-run` contract」は、`long-run` で走らせるコマンドにそれらを挙げない）。この区間に chief がこの pane を待ちと見て `/runpr` を提案し、人がそれを受けると `/clear` が送られて会話が消える。競合のある PR では、`/mergemain` の自動送信の条件にも当たりうる。区間ごとに残る状態と、その後の `/runpr` の扱いは次のとおりである。
    -   step 2.8 のワーカー: PR はまだなく、chief の行は PR を開く前のままで、`/runpr` の提案は出ない。
    -   `finish`: 手元に修正のコミットがあり、push されていない。返信と解決もされていない。`/runpr` は head の比べで止まるか、手元の差を報告する。人は 3.3.4 節の立て直しの手順で直す。
-   `append-pr` が今の本文を読んでから書くまでのあいだのほかの人の編集は、上書きされる（`docs/dev/guides/fixprguard_guide.md` の 7.2）。今の `/fixpr` と同じ危険である。
-   `runpr.md` の step 4 の通常の進め方へ戻す手順は PR の説明を書き直すので、要否の判定の節と依頼の結果の段落が消える（3.1 節）。記録の行はコミットに残る。

### 5.5. 割り当てと待ち時間

-   CodeRabbit の手動の PR レビューの割り当ては 1 時間に 5 件で、利用者の `/runpr` の依頼と共有する。作成コマンドの (A) は、実行ごとに多くても 1 件を使う。並行するタスクで (A) が重なり割り当てが切れたときは、`rate-limited` で渡すのが普通の結果である。
-   `coverage` は、クロスチェックの記録の後のコミット（`CHECKS` の修正、README の同期）を見たコミットに数えない。そのため、基準 4 を含まない `request` でも (A) になりやすい。ADR-0013 の決定 5 の理由のとおり受け入れる。
-   (A) は、依頼の後、長くても約 15 分と `/fixpr` の時間だけ pane をふさぐ。依頼の結果の記録のコミットの push で、CI がもう 1 回走ることは受け入れる。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. step 2.8 の判定

矢印 A → B は「A の次に B へ進む」を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    START["step 2.6 が D を返す"]
    RUN["判定のワーカー<br>（pr-review-escalation の Procedure）"]
    STATE{"状態の確かめ"}
    TOOL{"判定のツール<br>request-decision"}
    FORM{"走ったか・答えの形と<br>食い違い"}
    ANS{"decision"}
    C4{"criteria に 4"}
    COV{"見た数え方<br>（coverage と同じ規則）"}
    A["(A)"]
    B["(B)"]
    C["(C)"]
    STOP["止まる（push しない）"]
    REC["要否の判定の記録のコミット<br>D := R"]

    START --> RUN --> STATE
    STATE -->|"違い・失敗"| STOP
    STATE -->|"同じ"| TOOL
    TOOL -->|"ビルドの失敗・そのほかの失敗"| STOP
    TOOL -->|"2 行を出す"| FORM
    FORM -->|"not-run・形でない・食い違う"| B
    FORM -->|"形どおり"| ANS
    ANS -->|"ask"| B
    ANS -->|"skip"| C
    ANS -->|"request"| C4
    C4 -->|"含む"| A
    C4 -->|"含まない"| COV
    COV -->|"ALL"| C
    COV -->|"PARTIAL・失敗"| A
    A --> REC
    B --> REC
    C --> REC

    class START,RUN process
    class STATE,TOOL,FORM,ANS,C4,COV,A,B,C,REC newpkg
    class STOP problem

    subgraph Legend["Legend"]
        L1["今ある手順"]
        L2["本タスクで足す判定"]
        L3["止まる"]
    end
    class L1 process
    class L2 newpkg
    class L3 problem
```

### 6.2. step 4.5 の (A) と (B)

矢印 A → B は「A の次に B へ進む」を表し、PR の説明への矢印は「A が B に書く」を表す。

```mermaid
flowchart TD
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;

    R{"結果"}
    ASK{"人への問い"}
    CHK["依頼の前の確かめ（pr-state）"]
    POST["依頼のコメントの投稿"]
    WAIT["wait --for chosen-review"]
    DONE{"返り"}
    FIX["作成コマンドの宣言付きの /fixpr"]
    FIXR{"/fixpr の結果"}
    CLI["CLI レビュー（/runplan で修正があるとき）"]
    OREC["依頼の結果の記録のコミットと review-push"]
    APPEND["append-pr"]
    HAND["人に渡す（知らせと報告）"]
    STOP["止まる"]
    SAPPEND["append-pr（分かっていること）"]
    SREPORT["止まった報告"]
    BODY[("PR の説明")]

    R -->|"(C)"| HAND
    R -->|"(B)"| ASK
    R -->|"(A)"| CHK
    ASK -->|"頼む"| CHK
    ASK -->|"頼まない"| OREC
    CHK -->|"止まる結果"| STOP
    CHK -->|"waiting"| WAIT
    CHK -->|"それ以外"| POST
    POST -->|"失敗"| OREC
    POST --> WAIT
    WAIT --> DONE
    DONE -->|"completed"| FIX
    DONE -->|"完了しない（渡す種類）"| OREC
    DONE -->|"止まる種類"| STOP
    FIX --> FIXR
    FIXR -->|"起動できない"| OREC
    FIXR -->|"修正なし"| APPEND
    FIXR -->|"修正あり"| CLI
    FIXR -->|"止まる"| STOP
    CLI --> OREC
    OREC --> APPEND
    APPEND --> BODY
    APPEND --> HAND
    STOP --> SAPPEND
    SAPPEND --> BODY
    SAPPEND --> SREPORT

    class R,ASK,CHK,POST,WAIT,DONE,FIXR,OREC,APPEND,HAND,SAPPEND newpkg
    class FIX,CLI enhanced
    class STOP,SREPORT problem
    class BODY data

    subgraph Legend["Legend"]
        L1["本タスクで足す手順"]
        L2["本タスクで変える部品"]
        L3["止まる"]
        L4[("記録")]
    end
    class L1 newpkg
    class L2 enhanced
    class L3 problem
    class L4 data
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

判定のツールの `request-decision` に、`internal/decide/review_records_test.go` で表駆動のテストを足す。3.2 節の表の各行に、その行だけが当たる入力を作り、結果と `cause` と記録の行を確かめる。答えの形のテストは、余分な項目、足りない項目、`criteria` の範囲の外の数と数でない値、JSON の後ろの余分な文字を含む。引数のテストは、`<WORKER>`・`<REPLY>`・`<MODEL>` の合わない組み合わせと、記録の行を壊す字を含む `<MODEL>` を失敗として拒むことを確かめる。「見た」の数え方は、今の `coverage` のテストの仕組み（git の履歴を作る補助）を使い、`ALL` で (C)、`PARTIAL` と数える途中の失敗で (A) になることを確かめる。各テストは、対象の行や確かめを外して落ちることを確かめてから入れる。`fixprguard` と判定のツールの今のモードのテストは、そのまま使う部品の振る舞いを確かめている。

### 7.2. 結合テスト

なし。作成コマンドの流れは手順書であり、手動の PR レビューの依頼は外部のサービスを使うので、自動のテストにしない。

### 7.3. 文書のガードのテスト（H-08）

CLAUDE.md の「Document tests check values, structure, and executable examples, never prose」の例外（エージェントが信頼の境界で走らせるコマンド）に当たるものだけを広げる。次のテストは、新しい手順書を対象に含めるか、今の規則のままでは新しい手順書に対して落ちる。

| テスト | 変更 | 確かめること |
|---|---|---|
| `TestPostingCommandsInventory`（`internal/devguard/review_mention_docs_test.go:260`） | 依頼の投稿 `gh pr comment <number> --body "<post-request>"` を許す場所に `_lib/pr-review-request.md` の投稿の節を足し、数の決まり（今は 1 つ）を 2 つにする | 依頼の投稿は決まった 2 か所だけにあり、`Post request` だけを本文とする |
| `TestPostingPathsCheckMention`（同 `:167`）と `postingSections`（同 `:60`） | 追記の節を足す | 追記の前にメンションの確かめがある |
| `TestRecordLinePrefixesDistinct`（`internal/devguard/review_records_test.go:203`） | `Manual PR review decision:` と `Manual PR review outcome:` を比べる接頭辞に足す | 新しい接頭辞が、ほかの記録の行の接頭辞と重ならない |
| `TestRecordCommitsCheckMention`（同 `:268`） | 2 つの記録のコミットの場所を足す | 記録のコミットの前にメンションの確かめがある |
| `TestReviewRecordsCallSite`・`TestDecideToolCallForm`（同 `:170`・`:32`） | `_lib/pr-review-request.md` の `request-decision` の呼び出しを、許す呼び出しの場所に足す | 呼び出しが決まった形（`<HEAD>` の字句のまま）である |
| `TestFixprRouteCallSite`（同 `:372`） | 変えない | `fixpr-route` を走らせるのが今のとおり `fixpr.md` の Phase 1 だけである（振り分けを `/fixpr` に置いたので当たる） |
| `TestLocalCLIReviewCallers`（`internal/devguard/local_cli_callers_test.go:245`） | 呼び出し元の一覧と RECORD の表に `_lib/pr-review-request.md` を足す | 呼び出し元の一覧、表、実際の呼び出しが合う |
| `TestLocalReviewGuard`（`internal/devguard/fixpr_docs_test.go:1191`） | 同じ形のテストを、`local-cli-review.md` の GUARD の入力に足す | GUARD を渡す呼び出しで、git の各操作の前に GUARD がある |
| `TestFixprPhase6CountFilter`（`internal/devguard/fixpr_docs_test.go:616`） | 新しい行の数え方に合わせる | Phase 6 の `--jq` の形が、本文を出さずに数だけを出す |
| `TestDocumentedInvocationsParse`（`cmd/fixprguard/docs_test.go:525`） | 文書の一覧に `_lib/pr-review-request.md` を足す | 新しい文書の `fixprguard` の呼び出しが、ツールの引数の解析を通り、`--protocol` がツールの番号と一致する |
| `TestFixprguardCallSites`（`internal/devguard/fixpr_docs_test.go:387`） | `pr-state` と `wait --posted-request` の場面の割り当てに `_lib/pr-review-request.md` を足す | 新しい呼び出しが、決まった場面の形である |

各テストは、文書の該当の呼び出しや節を壊して落ちることを確かめてから入れる（CLAUDE.md の「Every test must be able to fail for its stated reason」）。テストの名前と行は本書を書いた時点のもので、実装計画書で確かめ直す。手順の文の意味は、PR のレビューで読む（`manual`）。

### 7.4. 実地の確かめ

-   作成コマンドの (A) を、実際の PR で 1 回通す（依頼、待機、完了、`/fixpr` の作成コマンドの宣言付きの実行、依頼の結果の記録のコミット、追記）。CodeRabbit の割り当てを 1 件使うので、人の承認を得て行う。
-   (B) の問いが、chief の表に「質問で停止」として現れることを確かめる。

### 7.5. セキュリティのテスト

依頼の投稿の場所とメンションの確かめは、7.3 節のガードのテストで確かめる。著者の判定、範囲の確かめ、基準値の比較は、`fixprguard` の今のテストが確かめている。

## 8. 実装の優先順位 (Implementation Priorities)

1.  **部品の準備:** 判定のツールの `request-decision`（とそのテスト）、`_lib/harness.md` とアダプタの `subagent-role` の `high`、`_lib/local-cli-review.md` の FIXER と GUARD、`fixpr.md` の作成コマンドの宣言と Phase 6 の残す規則（とそのテスト）。今の呼び出し元の振る舞いは変わらない。
2.  **共有の手順:** `_lib/pr-review-request.md` を足し、`_lib/task-pr-handoff.md` の Part B から呼ぶ。認可の段落、`_context.md`、`runpr.md` の投稿の場所、`_lib/pr-review-escalation.md` の冒頭と入力と関門の一覧を、同じ PR で直す（投稿してよい場所と手順が食い違わないため）。ガードのテストも同じ PR で広げる。
3.  **文書の追随:** `CLAUDE.md`、ガイド（`fixprguard_guide.md`・`review_system.md`・`chief_guide.md`）、ADR-0013・0015・0046・0055 の、今のコマンドの定義がこの決定をまだ持たないと注記した「食い違い」の文の削除、用語集。
4.  **実地の確かめ:** 7.4 節。

1 と 2 を分けるのは、1 だけでは何も呼ばれず振る舞いが変わらないので、レビューを分けやすいためである。判定のツールは `origin/main` から作って走らせるので、2 は `request-decision` が `main` にマージされた後でなければ走らない。走らせると、ツールが知らないモードとして失敗し、step 2.8 で止まる（3.2 節）。PR の切り方は実装計画書で決める。

## 9. 将来の拡張性 (Future Extensibility)

-   **#1234（`/runpr` のマージ専用化）:** 判定のツールに記録の行の読み取りを足し、`/runpr` が作成コマンドの判定と結果を読めるようにする。読むのは、branch で最後の要否の判定の記録の行と、依頼の結果の記録の行である（3.4 節の「最新の行」）。
-   **`/fixpr` での判定:** 要件定義書 2.3 節のとおり後の issue に回す。作成コマンドの宣言と `_lib/pr-review-request.md` の (A) の手順は、呼び出し元を増やす形で使い回せる。
-   **chief の穴:** #1290 で chief がバックグラウンドの処理を読むようになれば、5.4 節の区間の穴は閉じる。
-   **Antigravity:** 編集用のモデル固定のワーカーができれば、3.6 節の表の Antigravity の行を変えるだけで (A) の修正を行える。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 扱い |
|---|---|
| H-01 | 1.2 節の「要否の判定と記録の行の置き場所」、3.1 節、3.4 節 |
| H-02 | 1.2 節の「スレッドの処理と直すモデル」、3.3.3 節、3.6 節。`fixprguard` は変えない |
| H-03 | 1.2 節の「記録の行の形と読み取り」、3.4 節 |
| H-04 | 1.2 節の「chief の読み取り」、3.3.2 節、5.4 節 |
| H-05 | 3.3.2 節（Claude Code・OpenCode・Antigravity の 1 回の呼び出しの扱い）、5.5 節 |
| H-06 | 3.2 節。「Procedure」を一般化せず、入力の PR を任意とする書き方だけを直して呼ぶ |
| H-07 | 取り下げ済み。扱うものはない |
| H-08 | 7.3 節、2.2 節。用語集に 3 つの用語を足す |
| H-09 | 1.2 節の「`/fixpr` の Phase 6 と、足した節」、3.7 節 |

## 付録 A. 受け入れ基準との対応

| AC | 設計の箇所 |
|---|---|
| AC-01 | 3.1 節 |
| AC-02 | 3.1 節、1.2 節（H-04） |
| AC-03 | 3.1 節 |
| AC-04 | 3.1 節 |
| AC-05 | 3.2 節 |
| AC-06 | 3.2 節 |
| AC-07 | 3.2 節 |
| AC-08 | 3.2 節 |
| AC-09 | 3.2 節 |
| AC-10 | 3.3.1 節 |
| AC-11 | 3.3.1 節 |
| AC-12 | 3.3.2 節 |
| AC-13 | 3.3.3 節、3.6 節、3.9 節 |
| AC-14 | 3.3.3 節 |
| AC-15 | 3.3.1 節 |
| AC-16 | 3.3.3 節 |
| AC-17 | 3.3.4 節 |
| AC-18 | 3.3.4 節 |
| AC-19 | 3.3.4 節 |
| AC-20 | 3.3.5 節 |
| AC-21 | 3.3.5 節 |
| AC-22 | 3.5 節 |
| AC-23 | 3.5 節 |
| AC-24 | 3.4 節 |
| AC-25 | 3.4 節、3.5 節 |
| AC-26 | 3.8 節 |
| AC-27 | 3.8 節 |
| AC-28 | 3.3.3 節、3.4 節、5.3 節 |
| AC-29 | 1.2 節（fork の PR）、3.3.1 節 |
| AC-30 | 3.8 節 |
| AC-31 | 3.2 節、3.8 節 |
| AC-32 | 3.8 節 |

## 変更履歴

- 2026-12-21 承認（isseis、#1454）
- 2026-12-23 セッション中の再承認：確かめの手順の定義の一致の対象を、`.claude/` の全体と規約 2 つに広げる（1.2 節・1.5 節・3.6 節）（isseis、#1467）
