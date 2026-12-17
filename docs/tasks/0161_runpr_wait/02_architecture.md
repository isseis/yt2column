# アーキテクチャ設計書：/runpr の待機を fixprguard の wait に置き換える

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-14 |
| Review date | 2026-12-15 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）のサブコマンド `wait` について、次の 3 つを定める。

-   どの部品で作るか。
-   何をどの順に判定するか。
-   `runpr.md` からどう呼ぶか。

行番号の引用は、コミット `1f3992121` の時点のものである。

### 1.1. 設計原則

-   **1 回の読み取りは `pr-state` の読み取りの経路を通す:** `wait` は、状態を一定の間隔で読み直す。読み直す 1 回ごとの読み取り（以下「ラウンド」。本書の中だけの呼び名で、`/chief` のラウンドとは別のもの）は、`pr-state` が項目を読む経路（`cmd/fixprguard/pr_state.go:341` の `readPRState`）を共有する。項目の読み取り、厳格な検査、項目ごとの時間の上限、`headMatch` は、`pr-state` と同じになる（要件 AC-02・AC-04、要件 4.5）。
-   **戻る判定と上限の数え方は `internal/fixprguard` に置く:** 次の 2 つは、GitHub を呼ばない純粋な関数と型にして、`internal/fixprguard` に置く。
    -   ラウンドの結果から、戻るか、間隔を置いて読み直すか、すぐに読み直すかを決める判定。
    -   待機全体の上限の数え方と、引き継ぐ値の検査。

    どちらもテストで確かめる（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。`cmd/fixprguard` には、次のものだけを置く。利用ガイドの 9 章の分け方であり、タスク 0158 の `pr-state` と同じである。
    -   引数の解釈。
    -   ラウンドを繰り返す流れと、間隔の待ち合わせ。
    -   出力の組み立て。
-   **戻った後の手は `runpr.md` が決める:** `wait` が返すのは、戻った理由の種類と最後のラウンドの結果だけである。止まるか、尋ねるか、どのステップへ進むかは、今の規則のまま `runpr.md` が決める（要件 2.3・AC-24）。
-   **待機の始まりと続きを明示する:** `wait` は記録のファイルを持たない。呼び出し側は、待機の始まりか続きかをフラグで明示する。続きの呼び出しは、前の出力の引き継ぐ値をそのまま渡す（要件 AC-20・AC-21）。値の中身は利用ガイドに書かず、呼び出し側から見えないものにする（`CLAUDE.md` の「Keep internals unobservable」）。
-   **迷う結果は戻る側に倒す:** 判定の表にない結果は、待ち続ける理由にせず、`stop-result`（3.3）で戻る（要件 F-002・4.2）。

### 1.2. 設計の際に決めたこと（2026-12-14）

**人に問うて決めたこと:** 次の 4 つは、選択肢と推奨を示して人に問い、どれも人が推奨のとおり選んだ。H-nn は設計への申し送りの項目番号で、対応は付録 B に示す。

-   **待機全体の上限は、呼び出しの中で経った時間だけで数える（H-02）:** 引き継ぐ値には、次の 2 つを持たせる。
    -   待機の始まりの時刻（壁時計）。
    -   上限ごとに、`wait` の呼び出しの中で経った時間を足していった値（以下「累計の経過」）。

    呼び出しと呼び出しの間の時間は数えない。たとえば、`/fixpr` の実行、メンションの質問に利用者が答える時間、モデルの往復の時間である（3.6）。
    -   要件の読み方: 要件 AC-19 の「CI の待機の始まりから 60 分」と AC-20 の「1 つの待機の始まりから数え」を、待機の始まりからの累計の経過で数えるものと読む。要件の変更ではなく、数え方の確定である。
    -   理由: 今の規則で、これらの時間を上限に入れているところはない。CI の待機の途中に `/fixpr` が入るのは、要件 AC-07・AC-22 で新しく生じる経路である。ステップ 4 では、メンションの質問の後に、依頼が現れるまでの 2 分の上限で即座に止まることもない。累計の経過は、壁時計の経過を超えられない。この性質を使えば、引き継ぐ値の前後の関係を検査できる（要件 AC-21）。
    -   採らなかった案: 待機の始まりからの壁時計の経過で数える案。利用者の答えと `/fixpr` の時間が上限に入り、今より早く止まる場面ができる。
    -   ADR: なし。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 5（上限はツールが数え、値は手順が写す）の中の詳細であるため。
-   **CI の待機では、`list` を 2 分ごとに読む（H-03、要件 AC-03・AC-07）:** `ci-checks` は 30 秒ごとに読む。
    -   理由: `list` は、1 回で `gh` を 3 回以上呼ぶ。内訳は、`head` と同じ確認、リポジトリの解決、スレッドのページである。人のコメントがあれば、権限の照会も足される（`internal/fixprguard/github.go:469-501`）。60 分の待機で 30 秒ごとに読むと、120 回になる。2 分ごとなら約 30 回で、新しいスレッドに気づくのは最大で約 2 分遅れる。今は、CI が通った後にしか気づかない（要件 1 章の背景）。それに比べれば、遅れは十分に小さい。
    -   API の消費: 権限の照会は、1 回の `list` で 100 回が上限である（`internal/fixprguard/trust.go:19`）。照会は、人のコメントの書き手ごとに、書き込みの権限を確かめるために行う。そのため、上限に近づくのは、多くのアカウントがコメントしたときだけである。スレッドのページは GraphQL で、1 回の `list` で最大 21 ページを読む（`internal/fixprguard/threads.go` の `maxListPages`）ので、1 時間に最大約 630 回の問い合わせになる。権限の照会は、最悪の場合、2 分ごとの読み取りで 1 時間に約 3,000 回になり、REST の 1 時間に 5,000 回の割り当てを、ほかのセッションと分け合う。外部の人が多くのアカウントを使えばこの消費を起こせるが、受け入れる（3.4）。
    -   採らなかった案: 30 秒ごと。API の呼び出しが約 4 倍になる。1 分ごと。
    -   ADR: なし。
-   **`list` の `gh` の失敗と時間の上限は、恒久的なものと見分けずにすべて読み直す（H-03、要件 AC-15）:** 次の 3 つは、どれも読み直す対象とする。
    -   `gh` の呼び出しの失敗。`internal/fixprguard/github.go:81` の `ghFailure` を通るもの。
    -   リポジトリの解決の呼び出しの失敗。
    -   時間の上限。

    応答の拒否、`cross-repository`、`thread-cap` は読み直さない。これらは止まる結果として、終了コード `1` で戻る（3.4）。
    -   理由: `list` が呼ぶ `gh` は、`pr view`、`repo view`、`api graphql` の 3 種類である。`ghci` の「GraphQL のエラーの `type` で恒久的な失敗を見分ける」規則（`internal/ghci/ghci.go:412-449`）を当てられるのは、このうち `api graphql` だけである。認証切れのように、先に `pr view` で失敗するものは見分けられない。また、認証切れは今の `ci-checks` でも `call-failed` として 15 分読み直されている（`internal/ghci/ghci.go:306-316`）ので、`list` だけで見分けても、止まるまでの遅れは縮まない。
    -   採らなかった案: `api graphql` の失敗にだけ `ghci` の規則を当てる案。`ghci` の非公開の関数の公開と、`ghFailure` の経路への区別の追加が要るのに、効果は上のとおり限られる。
    -   ADR: なし。
-   **`CLAUDE.md` の「Declare, don't infer」の例外は書き足さない（H-06、要件 AC-35）:** 理由は 5.3 に書く。
    -   ADR: なし。`CLAUDE.md` の規則の文で、ADR の対象でないため。

**この文書の中で決めたこと:** 次は、要件と上の答えから一つに定まるか、影響がこのタスクの中で閉じるので、人に問わずに決めた。どれも ADR の対象でない。

-   **呼び出しの形（H-01）:** 待つ対象は `--for` で 1 つ指定する。値は `ci`・`reviews`・`chosen-review` の 3 つである。始まりか続きかは `--start` か `--resume TOKEN` で明示する。項目の値は、`pr-state` と同じ名前のフラグで渡す（3.1）。
    -   理由: 項目の値の文法、検査、要求の組み立てを `pr-state` と共有できる（`cmd/fixprguard/pr_state.go:168-252`）。ガードのテストも、プレースホルダーの確かめ方をそのまま使える。
-   **空でありうる一覧は、1 つのフラグにコンマで区切って渡す（H-01）:** 対象は、既知のスレッドの ID（`--known-threads`）、待機の始まりに `waiting` だった行（`review-state` の、`--review` のプロファイルごとの行。`--waiting-rows`）、確かめ済みの URL（`--approved-urls`）の 3 つである。空の文字列は空の一覧である（3.1）。
    -   理由: 前の 2 つは、空でも省略できない値である（要件 AC-05）。フラグを繰り返す形では、「空の一覧」と「渡し忘れ」を区別できない。確かめ済みの URL も、同じ形にそろえる。スレッドの ID とプロファイルの名前は、コンマを含まない。URL は、`runpr.md` が一覧に足す前に文字を限る（6.1）。
-   **引き継ぐ値は、検査用の要約を付けた不透明なトークンにする（H-02）:** トークンは、ASCII の英数字、`-`、`_`、`.` だけから成る 1 つの文字列である。中身の形は利用ガイドに書かない（3.6）。
    -   理由: 不透明な値は、呼び出し側が組み立てることも、一部を書き換えることもできない。JSON をそのままフラグで渡す形は、引用符をシェルで正しく包む手間がモデルに残る。検査用の要約は、写し間違いを拒否するためにある。たとえば、1 文字の違いで時刻の数字が変わっても、形の検査は通ってしまう。
-   **出力は、戻った理由と、最後のラウンドの結果を入れ子で持つ（H-01、要件 AC-04・AC-18）:** 最後のラウンドの結果は `last` に入れる。`last` は `pr-state` の `items` と `headMatch` と同じ形である。`pr-state` の `deadlineExceeded` と `notRead` は持たない（3.7）。
    -   理由: `deadlineExceeded` は、`pr-state` の 1 回の起動の上限を指す。これを入れると、`wait` の 1 回の呼び出しの上限と取り違えうる。`notRead` は `head` の項目が止まったときだけ値を持つが、`wait` は `head` の項目を読まない。1 回の呼び出しの上限で戻ったことは、戻った理由の種類（`call-limit`）で表す。
-   **1 回の呼び出しの上限は 7 分 30 秒の期限で守る（H-04、要件 AC-16・AC-17）:** `wait` は、起動から 7 分 30 秒後を期限とし、待ち合わせを期限で打ち切り、読み取りを期限までの文脈（`context`）の下で行う（3.5）。
    -   理由: 期限を過ぎると、読みかけの `gh` は止められる。止めた後にパイプを待つ時間は最長 10 秒である（`cmd/fixprguard/main.go:52` の `waitDelay`）。これに出力を書く時間を足しても、起動から 8 分を過ぎる前に戻れる。読みかけの読み取りは、`pr-state` の全体の上限と同じく時間の上限の結果になるので、新しい経路を作らずに済む。
-   **すぐに読み直すのは、続けて 3 回までにする（要件 AC-13）:** 4 回目からは、30 秒の間隔を置いて読み直す（3.2）。
    -   理由: `review-state-head` は、REST の応答どうしの食い違いが続くと、何度でも起きうる。上限がなければ、ツールは 7 分 30 秒の間、待たずに `gh` を呼び続ける。今は、モデルの往復が読み直しの間を空けている。
    -   要件の読み方: 要件 AC-13 の「すぐに読み直す」を、「続けて 3 回までは、間隔を置かずに次のラウンドを始める」と読む。要件の変更ではなく、読み方の確定である。
-   **CI の待機は、`--head` を比べのもとにする:** `--for ci` は `--head` を必須とし、比べのもとにする head を GitHub から読まない（3.2）。
    -   理由: 今の CI の待機は、PR の状態を確かめた head を `--head` に渡して読む（`.claude/commands/runpr.md:811-822`）。`wait` もこれに固定する（要件 2.1）。
-   **要件 AC-12 の止まる結果とメンションが同じラウンドで起きたときは、`mention` を返す（要件 AC-12）:** 止まる結果は、`review-state` のものも、`headMatch` の `undecided`（`base-rejected`・`no-item-head`）も含む。要件 AC-12 の最後の段落の優先順（本 AC を AC-11 より先にする）と、同じ AC の 1（`mentions` が当たれば `review-state` の規則を当てない）は、この場面で食い違う。本書は 1 に合わせ、AC-12 のどの止まる結果よりもメンションを先にする（3.3）。
    -   理由: 今の `runpr.md` も `mentions` を先に確かめる（`.claude/commands/runpr.md:637-664`）。利用者が続けると答えれば、`runpr.md` は呼び直す前に、そのラウンドで `wait` 自身がメンションの後に下したはずの判定（`stop-result` と `finished`）を、3.3 の順のまま同じ出力の `last` に下す（3.3 の「`mention` で戻った後に続けるとき」）。`request-replaced` は、`wait` が待機の状態に残して続きの呼び出しの最初のラウンドで返す。同じラウンドで読んだ止まる結果と終わった状態は、続きの呼び出しで読み直したときに消えていても失われない。今の `runpr.md` も、続けると答えた後に、同じ読み取りに `review-state` の止まる規則を当てている（`.claude/commands/runpr.md:629-681`）。要件を承認した人の意図と合うかは、PR のレビューで確かめてもらう。
-   **前の待機のトークンを続きとして渡す誤りは検出しない（要件 AC-21）:** トークンに期限を置かない。始まりとして呼ぶべきときに、同じ PR と同じ値の前の待機のトークンで続きとして呼ぶと、前の待機の始まりの状態と使った上限を引き継ぐ。要件 4.2・4.3 が受け入れた 2 つの場合に加えて、本書が受け入れる 3 つ目の場合である（3.6、5.2）。
    -   理由: 期限を置くと、正しい続きの呼び出しが、呼び出しと呼び出しの間の時間（利用者への質問など）で拒否されうる。誤りの結果は、今より長く待つか早く止まるかで、メンションの確認を飛ばす経路にはならない。要件を承認した人の意図と合うかは、PR のレビューで確かめてもらう。
-   **`runpr.md` は、決まった文字だけから成る URL だけを確かめ済みの URL に足す（要件 AC-24 からの逸れ）:** 利用者が続けると答えたメンションの URL が、英数字と `:`・`/`・`.`・`_`・`#`・`-` 以外の文字を含むときは、止まって報告する（6.1、6.2）。要件 2.3 が挙げる止まり方の変化にはない、新しい止まり方である。
    -   理由: `validCommentURL` は `"`・`$`・`` ` ``・`\`・`,` も受け付ける。二重引用符の中でシェルが展開するのと、コンマで別の URL に分かれるのを防ぐ。ツールはコンマで分かれた欠片を拒否できない（3.1）。今のテストの見本の `html_url` にはそれらの文字は現れないので、止まる側に倒れるだけと見込む。要件を承認した人の意図と合うかは、PR のレビューで確かめてもらう。
-   **既知のスレッドの ID と確かめ済みの URL の作り方（H-08）:** 次のように作る（6.1）。
    -   既知のスレッドの ID: 最新のスレッドと CI の読み取りが返した、未解決のスレッドの ID のすべて。
    -   確かめ済みの URL: この実行で利用者が続けてよいと答えた、`byBot` が `true` のメンションの URL。

    -   理由: `runpr.md` が CI の待機に入るのは、未解決のスレッドをどれも `/fixpr` に渡したか、扱いを決めた後だけである（`.claude/commands/runpr.md:737-810`）。そのため、最新の読み取りが返したスレッドは、どれも既知である。`runpr.md` は、この集合をすでに記録している（「Record the set of unresolved thread IDs each time」）。
-   **到着時に読んだ CI の結果の扱いは変えない:** 今は、条件を満たすとき、保持した `ci-checks` の結果を CI の待機の最初の結果にしている。この規則はそのまま残す。その結果がまだ `pending` か `call-failed` のときだけ、`wait` を呼ぶ（6.1）。
    -   理由: 要件 AC-26 は、3 つの場面の待ち方の差分だけを認めている。CI がすでに終わっているときは、`wait` を呼ばずに済む。
-   **古いツールの見分け方（H-08、要件 AC-31）:** `wait` の呼び出しが、詳細のない `usage` だけの診断で終了コード `2` になれば、`wait` を持たない古いツールだと分かる（4.2）。
    -   理由: 今のツールは、知らないサブコマンドを、詳細のない `usage` だけの診断で拒否する（`cmd/fixprguard/main.go:383-390`）。0158 の `pr-state` と同じ見分け方が使える。
-   **ハーネスごとの時間の上限（H-04、要件 AC-29）:** `.claude/commands/_lib/harness.md` の OpenCode の規則 4 は、時間の上限の付け方を、今は `pr-state` の呼び出しに限っている。その対象に `wait` を足す。Claude Code と Antigravity の規則は変えない（6.3）。
-   **chief と staff は変えない（H-07）:** 理由は 6.4 に書く。

**ADR の変更:** なし。ADR-0015 の決定 5 の理由は、検出できない場合を 2 つ挙げる。本書が足す 3 つ目の場合（上の「前の待機のトークン」）は、トークンに期限を置かないという `wait` の詳細から生じるもので、決定 5 の選んだもの（ガードツールの `wait` で待つ）を変えない。上の判断はどれも、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 5（要件の PR で足した）の中の詳細であり、決定 5 を変えない。

### 1.3. 概念モデル

`wait` の 1 回の呼び出しは、ラウンドを繰り返す。ラウンドごとに、判定が「戻る」「間隔を置いて読み直す」「すぐに読み直す」のどれかを決める。図の矢印 A → B は、「A の値から B が決まる」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    REQ[("待つ対象と項目の値<br>（--for と各フラグ）")]
    KNOWN[("呼び出し側の一覧<br>（既知のスレッド・確かめ済みの URL）")]
    TOKEN[("引き継ぐ値<br>（--resume のトークン）")]
    ROUND["ラウンドの読み取り<br>（pr-state と同じ経路）"]
    STATE[("待機の状態<br>（累計の経過と始まりの状態）")]
    JUDGE["戻る判定"]
    OUT[("出力<br>（戻った理由・last・resume）")]

    REQ --> ROUND
    TOKEN --> STATE
    ROUND --> JUDGE
    KNOWN --> JUDGE
    STATE --> JUDGE
    JUDGE --> STATE
    JUDGE --> OUT
    STATE --> OUT
    ROUND --> OUT

    class REQ,KNOWN,TOKEN,STATE,OUT data
    class ROUND process
    class JUDGE newpkg

    subgraph Legend["Legend"]
        L1[("入力と出力の値")]
        L2["既存の読み取り"]
        L3["このタスクで足す部品"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
```

-   **待機の状態:** 待機の始まりの時刻、累計の経過、待機の始まりの状態から成る。待機の始まりの状態とは、待機の始まりに `waiting` だった行と、投稿した依頼の状態（現れたか、置き換わったか）である。始まりの呼び出しでは新しく作り、続きの呼び出しではトークンから戻す。判定がラウンドごとに更新し、戻るときにトークンにして出力する。
-   **戻る判定:** ラウンドの結果、待機の状態、呼び出し側の一覧から、戻る理由を 1 つ選ぶか、読み直しを選ぶ（3.3）。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

図の矢印 A → B は、「A が B を使う（呼ぶか、作る）」を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    RUNPR["runpr.md"]
    WAIT["cmd/fixprguard<br>wait"]
    PRS["cmd/fixprguard<br>pr-state"]
    READ["ラウンドの読み取り<br>（readPRState を共有する）"]
    JUDGE["JudgeWaitRound"]
    WST["WaitState"]
    ITEMS["GitHub の項目の読み取り"]
    MARK["gh の失敗の印<br>（IsGHCallFailure）"]
    HM["JudgeHeadMatch"]
    GH["gh と GitHub"]

    RUNPR --> WAIT
    RUNPR --> PRS
    WAIT --> READ
    PRS --> READ
    WAIT --> JUDGE
    WAIT --> WST
    READ --> ITEMS
    READ --> HM
    ITEMS --> GH
    ITEMS --> MARK
    WAIT --> MARK

    class RUNPR,PRS,READ,MARK enhanced
    class ITEMS,HM process
    class WAIT,JUDGE,WST newpkg

    subgraph Legend["Legend"]
        L2["既存の関数（読み取りは変えない）"]
        L3["変える文書と部品"]
        L4["新しく足す部品"]
    end
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

`gh と GitHub` は外部のコマンドとサービスで、色を付けない。`GitHub の項目の読み取り` は、`GitHub.PRMentions`・`PRReviewState`・`ListWithin`・`CIChecksAt`・`ReadBaseHead` の今の関数で、読み取りの中身は変えない。変えるのは、`gh` の失敗に内部の印を付けることだけで（`gh の失敗の印`）、出力は変えない（3.4）。

### 2.2. コンポーネントの配置

| 場所 | 新規・変更 | 担うこと |
|---|---|---|
| `internal/fixprguard/wait.go` | 新規 | 待つ対象・戻る理由・待機全体の上限の列挙。待機の状態（`WaitState`）、トークンの作成と検査。ラウンドの判定（`JudgeWaitRound`）。呼び出し側の一覧の解析（3.1・3.3・3.6・3.8） |
| `internal/fixprguard/wait_test.go` | 新規 | 上のテスト（7.1） |
| `internal/fixprguard/github.go` | 変更 | `ghFailure`（`:81-86`）と、`resolveRepository`（`:98-119`）の呼び出しの失敗の経路に、非公開の印を付ける。エラーがその印を持つかを返す公開の関数（`IsGHCallFailure`）を足す（3.4）。止まった種類と出力は変えない |
| `cmd/fixprguard/wait.go` | 新規 | `wait` の引数の形の検査、値の検査と要求の組み立て、ラウンドを繰り返す流れ、`readPRState` の結果から `WaitRound` への詰め替え、間隔の待ち合わせ、1 回の呼び出しの上限、出力、終了コード（3.1〜3.7） |
| `cmd/fixprguard/wait_test.go` | 新規 | `wait` のテスト。偽の時計と `gh` の fake を使う（7.2） |
| `cmd/fixprguard/pr_state.go` | 変更 | `readPRState`（`:341-417`）が、`list` のエラーを止まる出力（`itemStop`、`:386-397`）に変える前のエラーそのものも返すようにする。`pr-state` と `wait` は、この関数を共有する。`pr-state` の出力は変えない（要件 AC-32） |
| `cmd/fixprguard/main.go` | 変更 | `wait` の `spec`。フラグ `for`・`start`・`resume`・`known-threads`・`waiting-rows`・`approved-urls`・`posted-request`。`env` に、1 回の呼び出しの上限と時計（今の時刻と、期限までで打ち切る待ち合わせ）を足す |
| `cmd/fixprguard/docs_test.go` | 変更 | 利用ガイドの `wait` の値の表の確かめと、文書の `wait` の呼び出しの確かめ（7.4） |
| `internal/devguard/fixpr_docs_test.go` | 変更 | `runpr.md` の呼び出し箇所の確かめに、`wait` の 3 つの場面と、始まりと続きの 2 つの形を足す（7.4） |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | 1 章の役割分担の表、4 章の共通の約束の表と終了コードの説明（古いツールの手がかり (e)）、5 章の `wait` の節、7.2.4 の基準値を持たないサブコマンドの一覧（要件 AC-31・AC-33） |
| `.claude/commands/runpr.md` | 変更 | 3 つの場面の待ち方、「Reading `wait`」、冒頭の説明と繰り返すフラグの規則、`autoReview` を無視する対象、未解決のスレッドの取得とマージゲートの条件の前置き、承認の一覧、古いツールの案内（6.1・6.2、要件 AC-26〜AC-29） |
| `.claude/commands/_context.md` | 変更 | 「Guard tool」の行に `wait` を名指しする（要件 AC-33） |
| `.claude/commands/_lib/harness.md` | 変更 | OpenCode の規則 4 の時間の上限の対象に `wait` を足す（6.3、要件 AC-29） |
| `.claude/commands/_lib/pr-review-escalation.md` | 変更 | 守りの部品の一覧（`:62-69`・`:94-96`）に `wait` を足す（要件 AC-33） |
| `docs/dev/conventions/package_reference.md` | 変更 | `internal/fixprguard` の行に、新しい公開の名前と本書への参照を足す |

既存のサブコマンドの引数、出力、終了コードは変えない（要件 AC-32）。プロトコル番号も変えない（要件 AC-30）。`CLAUDE.md`、ADR、`internal/chief` は変えない（1.2）。

**変えるテスト:** 既存のテストのうち、上の変更に合わせて直すのは、次のものである。

-   `internal/devguard/fixpr_docs_test.go` の `TestFixprguardCallSites`（`:288`）と `TestRunprDocContract`（`:158`）。`runpr.md` の各ステップの `fixprguard` の呼び出しを固定しているので、3 つの場面が `pr-state` から `wait` に変わる分を直す。
-   `cmd/fixprguard/docs_test.go` の `TestDocumentedInvocationsParse`（`:430`）と `TestGuideTable`（`:257`）。文書の呼び出しの形と、利用ガイドの表を確かめているので、`wait` の形と表を足す。

`pr-state` のテスト（`cmd/fixprguard/pr_state_test.go`）は、出力が変わらないことを確かめる側にあり、直さない。

### 2.3. データの流れ

CI の待機が 1 回の呼び出しの上限で戻り、続きの呼び出しで CI が通るまでを例に示す。

```mermaid
sequenceDiagram
    participant R as runpr.md
    participant W as wait
    participant J as internal/fixprguard
    participant G as gh と GitHub

    R->>W: --for ci --start --head H --known-threads K（9 分の上限）
    W->>W: 引数をすべて検査する（誤りなら終了コード 2、GitHub を呼ばない）
    W->>J: NewWaitItemValues・NewWaitBinding（検査した値）
    W->>J: NewWaitState（始まりの時刻）
    loop 7 分 30 秒の期限まで
        W->>G: ci-checks（30 秒ごと）・list（2 分ごと）
        G-->>W: 応答（信頼しない入力）
        W->>J: JudgeWaitRound
        J-->>W: 間隔を置いて読み直す
    end
    W-->>R: returned = call-limit、resume = T1
    R->>W: --for ci --resume T1 --head H --known-threads K
    W->>J: NewWaitItemValues・NewWaitBinding（検査した値）
    W->>J: DecodeWaitState（形・前後の関係・束ねた値を検査）
    W->>G: ci-checks・list
    W->>J: JudgeWaitRound
    J-->>W: 戻る（finished）
    W-->>R: returned = finished、last.items.ci-checks.state = passed
```

### 2.4. 既存の待ち合わせを使わない理由

`internal/ghci` には、CI の完了を待つ `WaitPR`（`internal/ghci/ghci.go:333-410`）がある。`mergepr prepare` が使っている（`internal/mergepr/ci.go:66`）。`wait` は、これを使わず、次の理由で自分の流れを持つ。

-   **呼び出しをまたげない:** `WaitPR` は、1 回の呼び出しの中で上限まで待つ。経過を引き継いで呼び直す形を持たない。要件 AC-16・AC-20 は、8 分ごとの呼び直しと、呼び直しにまたがる上限を求める。
-   **`ci-checks` しか読まない:** 要件 AC-07 は、CI の待機で `list` も読み、新しいスレッドで戻ることを求める。
-   **`call-failed` の続く時間で止まらない:** `WaitPR` は、`call-failed` を全体の期限まで読み直す。要件 AC-19 の 3 は、15 分続いたら止まることを求める。

`WaitPR` の `suites == 0` の猶予の数え方は、`wait` でも同じにする。つまり、途中の `call-failed` で数え直さない（3.6）。`WaitPR` は変えない。

## 3. コンポーネント設計 (Component Design)

### 3.1. 呼び出しの形（要件 AC-01・AC-05・AC-21・AC-23、H-01）

```
fixprguard wait --protocol 12 --for TARGET (--start | --resume TOKEN) [待つ対象ごとのフラグ] PR
```

| `--for` | 待つ対象 | 必須のフラグ | 任意のフラグ |
|---|---|---|---|
| `ci` | CI の完了 | `--head SHA`、`--reviewer LOGIN`（1 回以上）、`--known-threads LIST` | なし |
| `reviews` | 手動の PR レビューの完了（すべての行） | `--observed-bot`（1 回以上）、`--request`（1 回以上）、`--review`（1 回以上）、`--review-request`（`--review` のプロファイルごとに 1 回以上）、`--waiting-rows LIST`（`--start` のときだけ） | `--approved-urls LIST` |
| `chosen-review` | 選んだ手動の PR レビューの完了（1 つの行） | `--observed-bot`、`--request`、`--review`（ちょうど 1 回）、`--review-request` | `--approved-urls LIST`、`--posted-request ID` |

-   **項目の値のフラグ:** `--head`・`--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request` は、`pr-state` と同じ文法で、同じ検査に通す（`cmd/fixprguard/pr_state.go:168-252`）。`--for ci` は、`pr-state` の `--read list --read ci-checks --head` に当たる。`--for reviews` は `--read mentions --read review-state`（すべての行）に、`--for chosen-review` は同じ組の 1 つの行に当たる。
-   **`--start` と `--resume`:** どちらか一方だけが必須である。値をとらない `--start` は 1 回だけ渡せる（`--check` と同じ扱い）。
-   **一覧のフラグ:** `--known-threads`・`--waiting-rows`・`--approved-urls` は、要素をコンマ（`,`）で区切った 1 つの値である。値を修復せず、バイト列のまま検査する。
    -   空の文字列は空の一覧である。空の要素（`a,,b`、先頭か末尾のコンマ）と、重複する要素は拒否する。
    -   `--known-threads`: 各要素は、`list` が `threadId` として出力する形である（`internal/fixprguard/types.go:176` の `validThreadID`）。数の上限は 2000（`list` のスレッドの上限。`internal/fixprguard/threads.go:23`）。
    -   `--waiting-rows`: 各要素は、同じ呼び出しの `--review` のどれかのプロファイルの名前である（`pr-state` の行の鍵と同じ）。数の上限は `--review` の数である。
    -   `--approved-urls`: 各要素は、`mentions` が `url` として出力する形である（`internal/fixprguard/threads.go:394` の `validCommentURL`。`mentions.go:446`・`:488` が同じ関数で確かめる）。数の上限は 9000 である。`mentions` が読む 3 つの一覧の上限の和（3 × `maxRESTItems`。`internal/fixprguard/review_state.go:68`・`:706-721`）に当たる。上限いっぱいの URL は、コマンドの行の長さの上限（macOS で約 1 MiB）を超えうる。そのときはコマンドを起動できずに失敗するので、止まる側に倒れる。実際に渡すのは、利用者が答えたメンションの URL だけである。
    -   一覧はコンマで分けるので、コンマを含む URL は 1 つの要素として渡せない。ツールはこれを検出できない。コンマの前の欠片は `validCommentURL` の形を満たし、後の欠片も `https://github.com/` で始まれば満たすので、別の 2 つの URL として受け付けてしまう。そのため、`runpr.md` が一覧に足す前に文字を限る（6.1）。
-   **`--posted-request ID`:** 正の 10 進の整数で、`review-state` の `request.id` と同じ値の範囲（`int64`）である。先頭の `0` と符号は拒否する。
-   **`PR`:** 省略できない。10 進数の PR 番号だけを受け付ける。
-   **使い方の誤り（終了コード `2`）:** 次のどれかに当たれば、GitHub を一度も呼ばずに終了コード `2` で止まる。標準出力には何も書かない（要件 AC-05）。
    -   `--for` がないか、知らない値である。
    -   `--start` と `--resume` の両方があるか、どちらもない。
    -   待つ対象の必須のフラグがない。
    -   待つ対象の表にないフラグがある。たとえば、`--for ci` の `--review`、`--resume` の `--waiting-rows`、`--for reviews` の `--posted-request`。
    -   `--for chosen-review` の `--review` が 1 回でない。
    -   値が、`pr-state` なら拒否される形であるか、上の一覧と ID の形を満たさない。
    -   `--resume` のトークンが、3.6 の検査に通らない。
    -   `PR` がないか、形が違う。`--protocol` が一致しない。`GH_REPO` か `GH_HOST` が設定されている。
-   **診断には必ず詳細を付ける:** `wait` の使い方の誤りの診断は、どの規則に当たったかを必ず示す（たとえば `wait: --waiting-rows: given with --resume`）。値そのものは示さない。詳細のない `usage` だけの診断は出さない（4.2）。
-   **GitHub を呼ぶ前にすべて検査する:** `pr-state` と同じく、検査を 2 回に分け、最初の `gh` の起動より前に終える。
    -   形の検査: フラグの有無と組み合わせ。値は見ないので、文書のプレースホルダーのまま確かめられる（7.4）。
    -   値の検査と要求の組み立て: トークンの検査を含む。

### 3.2. ラウンドと読む項目（要件 AC-02・AC-03・AC-13）

| 待つ対象 | ラウンドで読む項目 | 比べのもとにする head |
|---|---|---|
| `ci` | `ci-checks` はラウンドごと。`list` は、呼び出しの最初のラウンドと、その呼び出しで前に `list` を読んでから 2 分が経った後の最初のラウンド | `--head` の値（GitHub を読まない） |
| `reviews` | `mentions`、`review-state`（`--review` のすべての行） | ラウンドごとに `pulls/<n>` を読む（`GitHub.ReadBaseHead`） |
| `chosen-review` | `mentions`、`review-state`（選んだ 1 つの行） | 同上 |

-   **読み取りの経路:** ラウンドの読み取りは、`readPRState` を `pr-state` と共有する。読む順序、項目ごとの上限、`headMatch` の判定（`JudgeHeadMatch`）は `pr-state` と同じである。`readPRState` は、今の結果に加えて、`list` のエラーを止まる出力に変える前のエラーを返すようにする。`pr-state` は、そのエラーを今と同じ止まる出力に変える。`wait` は、結果を `WaitRound` に詰め替え、そのエラーが読み直す対象かどうかを見分ける（3.4）。
-   **`list` を読むラウンドの選び方:** `--for ci` の `wait` は、`list` を読む要求と読まない要求を、起動時に 1 つずつ組み立てる。どちらを使うかは、`WaitState` が決める（`ListDue`、3.8）。呼び出しの最初のラウンドと、その呼び出しで前に `list` を読んでから呼び出しの中の経過が 2 分以上になった後の最初のラウンドで読む。この経過は呼び出しをまたがないので、トークンに入れない。
-   **間隔:** あるラウンドの判定が「間隔を置いて読み直す」のときは、ラウンドが終わってから 30 秒待ち、次のラウンドを始める。「すぐに読み直す」（要件 AC-13 の `review-state-head`）のときは、待たずに次のラウンドを始める。ただし、待たずに読み直すのは続けて 3 回までとし、4 回目からは 30 秒の間隔を置く（1.2）。続けた回数は、すぐに読み直す以外の判定で 0 に戻す。呼び出しをまたがないので、トークンに入れない。
-   **最初のラウンド:** 始まりの呼び出しも続きの呼び出しも、起動してすぐに最初のラウンドを読む。始まりの呼び出しの前に、手順がちょうど同じ状態を読んでいても、待たない。

### 3.3. 戻る判定（要件 AC-06〜AC-13）

判定は、1 つのラウンドの結果と、待機の状態と、呼び出し側の一覧から、次の 3 つのどれかを返す。

-   戻る（戻る理由を 1 つ持つ）。
-   間隔を置いて読み直す。
-   すぐに読み直す。

GitHub を呼ばない純粋な関数（`JudgeWaitRound`）である。

**戻る理由（`returned`）:**

| 値 | 意味 | 返す待つ対象 |
|---|---|---|
| `finished` | 待つ対象が終わった。`ci`: `ci-checks` が `passed` か `failed`（AC-06）。`reviews`: どの行も `waiting` でなく、`call-failed` の項目もない（AC-09）。`chosen-review`: `--posted-request` がなければ、選んだ行が `waiting` でない（AC-09）。あれば、投稿した依頼の状態（3.6）が「置き換わった」でなく、`request.id` がその ID と等しく、`waiting` でない（AC-10） | すべて |
| `new-thread` | `list` に、既知のどれでもないスレッドの ID がある（AC-07） | `ci` |
| `head-changed` | `ci-checks` の `reason` が `head-changed`（AC-08） | `ci` |
| `mention` | 呼び出し側が続けられないメンションか、確かめていないメンションがある（AC-11） | `reviews`・`chosen-review` |
| `stop-result` | 止まる結果を読んだ（AC-12、AC-09 の即時の停止） | すべて |
| `request-replaced` | 投稿した依頼を一度読んだ後に、`request.id` が違う値か `null` になった（AC-10）。`finished` より先にする（下の 0 と 5） | `chosen-review`（`--posted-request` があるとき） |
| `call-limit` | 1 回の呼び出しの上限に達した（AC-16） | すべて |
| `wait-limit` | 待機全体の上限に達した（AC-19）。どの上限かは `limit` が示す（3.6） | すべて |

**1 つのラウンドの判定の順序:** 下の 0 の後、要件 AC-12 の 1〜5 の順に当てる。読み方は次のとおりである。

0.  **引き継いだ置き換わり（`chosen-review` で `--posted-request` があるとき）:** ラウンドを始めたときに、投稿した依頼の状態（3.6）がすでに「置き換わった」であれば、1〜5 を当てずに `request-replaced` を返す。そのラウンドの `request.id` が元の ID に戻り、選んだ行が `completed` でも同じである。この状態でラウンドを始めるのは、前の呼び出しが `mention` で戻ったラウンドで置き換わりを読み、利用者が続けると答えて呼び直したときだけである（置き換わりを 5 まで進むラウンドで読めば、そのラウンドの 5 で戻る）。今の `runpr.md` は、続けると答えた後に同じ読み取りで置き換わりを確かめて止まり、その後を読まないので（`.claude/commands/runpr.md:1697-1698`）、新しいラウンドの結果より先にする。
1.  **`mentions`（`reviews`・`chosen-review`）:**
    -   `unreadable` の `rejected` か `limit` → `stop-result`。
    -   `ok` で、次のどちらかに当たる項目がある → `mention`。
        -   `byUser` と `byBot` がどちらも `false` である。
        -   `byBot` が `true` で、`url` が確かめ済みの URL のどれとも等しくない。
    -   `unreadable` の `call-failed` → 読み直す。

    どれかに当たれば、2・4・5 は当てない。
2.  **`review-state` の止まる結果（`reviews`・`chosen-review`）:** ほかの行が `waiting` か `call-failed` でも、先に当てる。
    -   どれかの行が `indeterminate` か、`unreadable` の `rejected` → `stop-result`。
    -   `reviews` で、待機の始まりに `waiting` だった行が `unreadable` の `limit`、または `rate-limited`・`skipped`・`unrecognized`・`timed-out` → `stop-result`。
    -   `chosen-review` で、選んだ行が `unreadable` の `limit` → `stop-result`。

    次に、どれかの行が `unreadable` の `call-failed` → 読み直す。`reviews` で、待機の始まりに `waiting` でなかった行の `unreadable` の `limit` では、戻らない（要件 AC-12 の但し書き）。
3.  **`ci-checks` と `list`（`ci`）:**
    -   `ci-checks`:
        -   `unreadable` の `rejected` か `limit` → `stop-result`。
        -   `unreadable` の `head-changed` → `head-changed`。
        -   `unreadable` の `call-failed` → 読み直す。
    -   このラウンドで `list` を読んだときの `list`:
        -   読み直す対象でない止まる結果（3.4） → `stop-result`。
        -   既知でないスレッドの ID がある → `new-thread`。
        -   読み直す対象の失敗 → 読み直す。

    一方が戻り、もう一方が読み直しのときは、戻る。両方が戻るときは、`stop-result`、`head-changed`、`new-thread` の順で先のものを戻る理由にする。
4.  **`headMatch`:** 1〜3 のどれも戻らず、読み直しもしないときにだけ当てる。
    -   `undecided` の `base-rejected` か `no-item-head` → `stop-result`。
    -   `differed` の `review-state-head` → すぐに読み直す。
    -   `differed` の `ci-head-changed` → `head-changed`。
    -   `undecided` の `base-call-failed` → 読み直す。

    `ci` は比べのもとにする head を `--head` から得て GitHub を読まないので（3.2）、`review-state-head` と `base-call-failed` は `reviews`・`chosen-review` だけに、`ci-head-changed` は `ci` だけに当てる。それ以外の組は判定の表にない結果として `stop-result` を返す。
5.  **完了:** `chosen-review` の `--posted-request` があるときは、先に投稿した依頼の状態（3.6）を見る。「置き換わった」である → `request-replaced`。`request-replaced` は `finished` より先である。次に、上の `finished` の条件 → `finished`。状態をいつ更新するかは 3.6 の「数え方」に書く。置き換わりを読んだラウンドが 1 で `mention` を返しても、状態は残り、続きの呼び出しの最初のラウンドで 0 が `request-replaced` を返す。

**要件 AC-12 の優先順の読み方:** 要件 AC-12 の最後の段落は、戻る理由の優先を次の順と定める。

-   本 AC
-   AC-11（メンション）
-   AC-08
-   AC-07
-   完了

本書は、この順を、上の 1〜5 の順の中で当てるものと読む。たとえば、`review-state` の止まる結果と、`mentions` の AC-11 が同じラウンドで起きたとする。このときは、1 で `mention` を返し、2 は当てない。`headMatch` の `undecided`（`base-rejected`・`no-item-head`）と AC-11 が同じラウンドで起きたときも、1 で `mention` を返し、4 は当てない。理由は、同じ AC-12 の 1 が「`mentions` の規則のどれかが当たれば、`review-state` の規則は当てない」と定めており、今の `runpr.md` も `mentions` を先に確かめているためである（`.claude/commands/runpr.md:637-664`）。`wait` が `mention` で戻ったときも、`last` はそのラウンドで読んだ `review-state` と `headMatch` を持つ。`runpr.md` がメンションの後に続けると決めれば、呼び直す前に、下の「`mention` で戻った後に続けるとき」の判定を同じ出力の `last` に当てる。そのため、同じラウンドの止まる結果と終わった状態は、続きの呼び出しで読み直したときに消えていても失われない。この読み方では、本 AC の止まる結果が AC-11 と同じラウンドで起きたとき、本 AC を AC-11 より先にしない。要件の 2 つの文はこれらの場面で食い違うので、本書は AC-12 の 1 と今の `runpr.md` の順に合わせた（1.2）。上の 0 は、前の呼び出しの `mention` のラウンドで 1 の後に当たるはずだった判定を引き継ぐもので、この順の外にあり、この読み方を変えない。

**`mention` で戻った後に続けるとき:** `runpr.md` は、呼び直す前に、そのラウンドで `wait` 自身が 1 の後に下したはずの判定を、同じ出力の `last` に下す。つまり、上の 2、4、5 の判定を、同じ待つ対象の規則で、この順に当てる。3 は `ci` だけのもので、`mention` を返す待つ対象では当たらない。5 のうち `request-replaced` だけは、下の最後の項目のとおり `wait` が引き継ぐ。判定が戻る理由に当たれば、6.2 のその場面のその戻る理由の行の次の手をとる。判定と次の手は次のとおりである。

-   2 で `stop-result` に当たる → 場面の `stop-result` の行の規則で止まって報告する（6.2）。2 の規則は待つ対象ごとに違う。`chosen-review` で止まるのは、どれかの行の `indeterminate` か `unreadable` の `rejected` と、選んだ行の `unreadable` の `limit` だけである。
-   2 で読み直しになる（どれかの行が `unreadable` の `call-failed`） → 4 と 5 は当てず、続きとして呼び直す。`call-failed` で `review-state` の `head` を読めず `headMatch` が `no-item-head` になっていても、止まらない。
-   2 が何も言わない → 4 を当てる。`undecided` の `base-rejected` か `no-item-head` なら、`headMatch` の表で止まって報告する。読み直しになるもの（`differed` の `review-state-head` と `undecided` の `base-call-failed`）なら、5 は当てず、続きとして呼び直す。
-   4 も何も言わない → 5 の `finished` の条件を `last` に当てる。この条件は、`last` の `review-state` と呼び出しの値（`--posted-request`）だけで決まる。当たれば、場面の `finished` の行で進むか止まる（6.2）。たとえば `chosen-review` で、選んだ行が `rate-limited`・`skipped`・`unrecognized`・`timed-out` で終わっていれば、「Manual PR review stops」で止まる。`--posted-request` があるときは、`request.id` がその ID と等しいときだけ当たるので、投稿した依頼が現れる前の、以前の依頼の終わった状態では止まらない。`wait` 自身もその状態では戻らないからである。当たらなければ、続きとして呼び直す。
-   `request-replaced` は、`last` からは決められない。投稿した依頼を前に読んだかは、トークンの中にあるからである。そこで、`wait` は、置き換わりを読んだことを `mention` で戻ったラウンドでも投稿した依頼の状態に残す（3.6）。続きの呼び出しは、最初のラウンドで、上の 0 によって `request-replaced` を返す。置き換わりを読んだラウンドでは `request.id` が投稿した ID と等しくないので、そのラウンドの `last` に `runpr.md` が当てる `finished` の条件は成り立たず、置き換わりより先に `finished` で進むことはない。

続きとして呼び直すときに、答えた URL を足すことは、6.2 の表に書く。

**判定の表にない結果:** `ci-checks` の `state` や `review-state` の `state` に判定の表にない値があるときは、`stop-result` を返す。型が列挙なので、今の読み取りからは生じない。

**CI の `finished` と新しいスレッド:** 完了は判定の最後に当てる（上の 5、要件 AC-12）。そのため、CI が終わったラウンドで `list` が読み直す対象の失敗だったときは、3 で読み直しになり、`finished` では戻らない（要件 AC-15）。`finished` で戻るのは、そのラウンドで `list` を読んでいないか、`list` を読めて既知でないスレッドの ID がなかったときである。`list` は 2 分ごとに読むので、`list` が読み直す対象の失敗だったラウンドの次のラウンドは、ふつう `list` を読まずに `finished` で戻る。そのときの `last.items.list` は、読み直した失敗の結果である（6.2 の場面 B）。最後の `list` の読み取りより後に開いたスレッドは、今と同じく、マージゲートの条件の読み直し（`.claude/commands/runpr.md:844-854`）で気づく。`runpr.md` は、CI の `finished` を「新しいスレッドがない」と読まない。

**読み直しを選んだラウンドの後:** 判定が読み直しのときは、待機全体の上限（3.6）を確かめる。上限に達していれば `wait-limit` で戻り、そうでなければ読み直す。上限で戻るのは、そのラウンドがどの戻る条件も満たさないときだけである（要件 AC-12 の最後の文）。

### 3.4. 一時的な失敗と、`list` の区別（要件 AC-14・AC-15、H-03）

-   **読み直すもの:** 次の 3 つである（要件 AC-14）。
    -   `mentions`・`review-state` の行・`ci-checks` の `unreadable` の `call-failed`。
    -   `headMatch` の `undecided` の `base-call-failed`。
    -   `list` の読み直す対象の失敗（下）。
-   **`list` の読み直す対象の失敗:** 次の 2 つの経路の失敗を、読み直す対象とする（1.2）。
    -   `gh` の呼び出しの失敗（`ghFailure` を通るもの）。時間の上限を含む。`ListWithin` が期限を過ぎて結果を捨てたもの（`internal/fixprguard/pr_state.go:128-137`）も、この経路を通る。
    -   リポジトリの解決の呼び出しの失敗（`resolveRepository` の `ghci.UnreadableCall`）。

    これらの経路で作るエラーに、非公開の印（番兵）を `ErrResponseRejected` と一緒に含めて返す。ただし、出力が大きさの上限を超えた失敗（`cmdrunner.ErrOutputTooLarge`）には付けない。印は `list` に限らず、`ghFailure` を通るどのサブコマンドのエラーにも付く。公開の関数 `IsGHCallFailure` は、エラーがこの印を持つかを返す。`wait` は、これを `list` のエラーにだけ当てる。

    応答の大きさ・JSON・形の拒否、`cross-repository`、`thread-cap` は、印を持たない。`gh` が終了コード 0 で返した GraphQL の応答に `errors` があるときも、応答の拒否なので、読み直さずに終了コード `1` で戻る。今の `pr-state` も、同じ応答で止まる。
-   **出力を変えない:** 印は、止まった種類（`StopKind`。`internal/fixprguard/errors.go:173-203`）の判定より前の分岐に入れない。そのため、`list`・`pr-state` の止まった種類は今と同じ `response-rejected` のままである。印の有無は、`wait` が読み直すかを決めるのにだけ使う。エラーの文面も使わない。
-   **標準エラーを読まない:** 区別は、どの経路でエラーを作ったかだけで決める。`gh` の標準エラーは、今と同じく捨てる（`internal/fixprguard/github.go:78-80`）。`internal/ghci` の例外と同じ境界である（要件 AC-37）。
-   **API の消費と、割り当ての制限:** `reviews` と `chosen-review` のラウンドは、30 秒ごとに `mentions` と `review-state` を読む。これは、今の `runpr.md` が 30 秒ごとに `pr-state` で読むのと同じ消費である。新しく増えるのは、CI の待機の 2 分ごとの `list` で、量は 1.2 に書いた。割り当ての制限による失敗（HTTP の 403 か 429）も、`gh` の呼び出しの失敗として 30 秒ごとに読み直し、15 分続けば `wait-limit` の `call-failed` で戻る。出力からは割り当ての制限だと分からないが、今の `pr-state` の読み直しと同じである。
-   **残る危険:** `gh` が GraphQL のエラーで 0 以外の終了コードを返したときは、恒久的なエラー（`NOT_FOUND` など）でも読み直す。認証切れのような恒久的な `gh` の失敗でも、`list` を 15 分読み直してから `wait-limit` で戻る。CI の待機の `ci-checks` も同じ失敗で `call-failed` を読み直すので（1.2）、止まるのが今より遅れる場面は増えない。

### 3.5. 1 回の呼び出しの上限（要件 AC-16〜AC-18、H-04）

-   **期限:** `wait` は、引数の検査を終えたら、`env` の時計で今から 7 分 30 秒後を期限とする。ラウンドを始める前に期限を確かめ、間隔の待ち合わせは期限で打ち切る。ラウンドの読み取りは、期限までの残りを上限とする文脈（`context`）の下で行う。期限と累計の経過（3.6）を同じ時計で数えるので、テストで偽の時計を使っても、2 つが食い違わない。上限の値は、`pr-state` の全体の上限と同じく、`env` の欄で渡す。`osEnv` は定数を入れ、テストだけが短い値を入れる。環境変数からは読まない（`cmd/fixprguard/main.go:279-281`）。
-   **待ち合わせの途中で期限が来たとき:** 待ち合わせをやめ、最後のラウンドの結果で `call-limit` を返す。
-   **読み取りの途中で期限が来たとき:** 読みかけの項目は、`pr-state` の全体の上限と同じく時間の上限の結果になる。`mentions`・`review-state`・`ci-checks` は `call-failed` に、比べのもとにする head は `base-call-failed` に、`list` は読み直す対象の失敗になる（0158 設計書 3.5）。そのラウンドは、ほかのラウンドと同じに判定する。戻る理由があればそれで戻り、なければ `call-limit` を返す。時間の上限の結果はどれも読み直す結果なので、期限で切れたことだけで戻る理由が変わることはない。
-   **出力から分かること（要件 AC-18）:** `call-limit` のときの `last` は、最後のラウンドの結果である。最後のラウンドが期限で切れたときは、切れた項目が `call-failed` などの一時的な失敗として見える。呼び出し側は、`returned` が `call-limit` であることから、続きとして呼び直せばよいと分かる。`last` の一時的な失敗を、止まる理由として読まない（6.2）。
-   **8 分より前に戻ること:** 期限の後に読みかけの `gh` を止めて、そのパイプを待つ時間は、最長 10 秒である（`waitDelay`）。出力を書く時間を足しても、起動から 8 分を過ぎる前に戻る。呼び出し側は 9 分の時間の上限を付ける（要件 AC-17・AC-29）。

### 3.6. 待機全体の上限と引き継ぐ値（要件 AC-19〜AC-22、H-02）

**時計:** 2 つの時計を使い分ける。どちらも `env` から渡し、テストでは偽の時計にする（7.2）。

| 時計 | 使うところ |
|---|---|
| 壁時計（`now()` の UNIX 時刻） | 待機の始まりの時刻を記録し、続きの呼び出しで前後の関係を検査する |
| 呼び出しの中の経過（`now()` の単調な時計） | ラウンドの間の経過を、累計の経過に足す |

**待機の状態が持つもの:**

| 中身 | 待つ対象 | 意味 |
|---|---|---|
| 待機の始まりの時刻 | すべて | 始まりの呼び出しの起動の壁時計 |
| 累計の経過 | すべて | 始まりから、各呼び出しの中で経った時間の和 |
| `suites == 0` が続いた経過 | `ci` | `suites == 0` の `pending` を最初に読んでから、`suites > 0` の `pending` を読むまでの累計の経過。続いていなければ、ない |
| 項目ごとの `call-failed` が続いた経過 | すべて | 項目ごとに、途切れずに読み直しの結果が続いている累計の経過。項目は `mentions`、`review-state` の各行、`ci-checks`、`list`、比べのもとにする head である |
| 待機の始まりに `waiting` だった行 | `reviews` | 始まりの呼び出しの `--waiting-rows` |
| 投稿した依頼の状態 | `chosen-review`（`--posted-request` があるとき） | 「まだ読んでいない」「読んだ」「置き換わった」のどれか。更新の規則は下の「数え方」に書く（3.3 の 0 と 5） |
| 束ねた値の要約 | すべて | 待つ対象、PR の番号、項目の値、`--posted-request` を、下の「束ねた値の符号化」で 1 つのバイト列にしたものの SHA-256 |

**数え方:**

-   累計の経過は、呼び出しの中で経った時間をすべて足す。起点は、その呼び出しで期限を設けた時点である。ラウンドの判定のたびに、その時点までの経過を足す。戻るときは、トークンを作る前に、最後の判定から戻るまでの経過も足す。そのため、待ち合わせの途中で期限が来ても、その待ち合わせの時間は失われない。呼び出しと呼び出しの間の時間は数えない（1.2）。
-   `suites == 0` が続いた経過は、`suites == 0` の `pending` を読んだときに始まり、その後は累計の経過と同じだけ足す。`suites > 0` の `pending` を読んだときにだけ消す。`ci-checks` の `call-failed` では消さない。これは `ghci.WaitPR` と同じである（`internal/ghci/ghci.go:328-331`）。
-   項目の `call-failed` が続いた経過は、その項目を読み直す対象の結果で読んだときに始まる。始まった後は、その項目をそのラウンドで読んだかどうかによらず、累計の経過と同じだけ足す。その項目を読み直す対象でない結果で読んだときにだけ消す。そのため、2 分ごとに読む `list` でも、途切れずに 15 分続いた失敗で戻る（要件 AC-19 の 3）。
-   ラウンドで読んだ項目は、3.3 の判定の順（1〜5）のどれがそのラウンドを決めたかによらず、それぞれ自分の結果で続いた経過を更新する。たとえば、要件 AC-12 の 1 で `mentions` が当たって `review-state` の規則を当てないラウンドや、`review-state` の行の `call-failed` で `headMatch` を当てないラウンドでも、`review-state` の行と比べのもとにする head の続いた経過を更新する。投稿した依頼の状態だけは、この規則によらず、次の項目のラウンドでだけ更新する。
-   投稿した依頼の状態は、3.3 の判定で、1 が何も言わないか `mention` を返し、2 と 4 が何も言わないラウンドでだけ更新する。つまり、`mentions` と選んだ行がどちらも読めて止まる結果でなく、`headMatch` も止まらず読み直しにもならないラウンドである。そのラウンドで `request.id` がその ID と等しければ「読んだ」にする。「読んだ」の後に、`request.id` が違う値か `null` なら「置き換わった」にし、その後は変えない。ほかのラウンドでは変えない。
    -   理由: 今の `runpr.md` のステップ 4 が `request.id` を確かめるのは、`mentions` の `call-failed` で読み取りを捨てず、選んだ行の読み取りの失敗と止まる結果、`headMatch` のどれでも止まらず読み直しもしない読み取りだけである（`.claude/commands/runpr.md:636-643`・`:1683-1698`）。`mention` で戻るラウンドを含めるのは、今の `runpr.md` が、続けると答えた後に同じ読み取りで確かめるからである。特に、`review-state` は `unreadable` のどの理由でも `request` を `null` で返す（`internal/fixprguard/review_state.go:393`）ので、その読み取りで更新すると、置き換わりを誤って読み、今の `runpr.md` が待ち続ける場面で `request-replaced` を返してしまう。

**束ねた値の符号化:** 束ねた値の要約は、次の順の要素を曖昧さのない形でつないだバイト列から求める（要件 AC-21）。

-   待つ対象と PR の番号。
-   項目の値の 6 つのフラグ（`--head`・`--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request`）を、この決まった順に、フラグごとに 1 つずつ。各フラグは、値の数を先に書き、その後に各値を渡された順に、値のバイトの長さを前に付けて書く。待つ対象がとらないフラグは、値の数を 0 にする。
-   `--posted-request` は、あるかないかを先に書き、あるときだけ値を書く。

数と長さは固定の幅の整数で書く。区切りの文字に頼らないので、`--request` の文字列が `=`、改行、どの区切りの文字を含んでも、要素の境は 1 つに決まる。そのため、フラグの間で値の境が動いたもの（`--observed-bot A --observed-bot B --request C` と `--observed-bot A --request B --request C`）も、同じフラグの中で値の境が動いたもの（`--request a --request b` と、2 つをつないだ 1 つの値の `--request`）も、違うバイト列になる。

**上限（`limit`）:** 次の順に確かめ、最初に当たったものを `limit` にする。要件 AC-19 の番号と同じ順である。

| `limit` | 条件 | `limitItem` |
|---|---|---|
| `ci-overall` | `ci`: 累計の経過が 60 分以上で、最後の `ci-checks` が `suites > 0` の `pending` | 空 |
| `no-suites` | `ci`: `suites == 0` が続いた経過が 5 分以上 | 空 |
| `call-failed` | どれかの項目の `call-failed` が続いた経過が 15 分以上 | `mentions`・`review-state`・`ci-checks`・`list`・`base-head` のどれか。`review-state` のときは、`limitProfile` が行のプロファイル |
| `request-absent` | `chosen-review` で `--posted-request` があり、投稿した依頼の状態が「まだ読んでいない」で、累計の経過が 2 分以上で、選んだ行の最後の読み取りが `call-failed` でなく、その `request.id` がその ID と等しくない（要件 AC-19 の 4） | 空 |

上限は、ラウンドの判定の後に確かめるので、上限ちょうどでは戻らないことがある。許す幅は、上限以上で、上限と 1 回の間隔（30 秒）と 1 つのラウンドの所要時間の和以下である（H-05）。

`reviews` と `chosen-review` で、行が `waiting` のまま続くときの上限は持たない。今の `runpr.md` も持たず、要件 AC-19 も求めない。staff の実行では、staff の待つ上限（120 分。`internal/chief/staff.go:29`）で止まる。

**引き継ぐ値（トークン）:**

-   **形:** 待機の状態を厳格な JSON にし、URL に使える base64 で符号化したもの（`payload`）と、`payload` の SHA-256 の先頭 16 バイトを同じく符号化したもの（`check`）を、`.` でつないだ 1 つの文字列である。長さの上限は 4096 バイトである。時刻と経過は、ミリ秒の整数で持つ（端数は切り捨てる）。中身の形は利用ガイドに書かない。呼び出し側は、出力の `resume` の値をそのまま渡す（1.1）。
-   **始まりの呼び出し:** 待機の状態を新しく作る。始まりの時刻は起動の壁時計、累計の経過は 0 である。
-   **続きの呼び出しの検査:** 次のどれかに当たれば、使い方の誤り（終了コード `2`）にする。値を修復しない（要件 AC-21）。
    -   形: `.` で 2 つに分かれない、符号化の文字が違う、長さが上限を超える、`check` が `payload` の要約と等しくない、`payload` が厳格な JSON でないか、待つ対象に応じたメンバーと過不足なく一致しない、数が負か範囲の外である。
    -   未来の時刻: 待機の始まりの時刻が、今の壁時計より後である。
    -   互いに食い違う値:
        -   累計の経過が、今の壁時計と始まりの時刻の差に 1 秒を足した値を超える。1 秒は、切り捨ての誤差と時計の小さな調整を許すための幅である。
        -   `suites == 0` と各項目の `call-failed` の続いた経過のどれかが、累計の経過を超える。
        -   待機の始まりに `waiting` だった行に、重複か、`--review` にないプロファイルがある。
        -   `--posted-request` がないのに、投稿した依頼の状態が「まだ読んでいない」でない。
    -   束ねた値: トークンの待つ対象が `--for` と違うか、束ねた値の要約が今の呼び出しの値から求めたものと違う。つまり、PR の番号、項目の値、`--posted-request` が、始まりの呼び出しと違う。既知のスレッドの ID と確かめ済みの URL は、束ねた値に入れない（要件 AC-21）。
-   **トークンが持たないもの:** GitHub から来た文字列は入れない。行のプロファイルと投稿した依頼の状態（3 つの値）はツールの列挙の値で、ほかは数と要約である。
-   **受け入れる危険:** 次のときは検出できない。前の 2 つは、要件 4.2・4.3 が受け入れた危険である。3 つ目は本書が足す受け入れで（1.2）、PR のレビューで確かめてもらう。
    -   モデルが `payload` を書き換え、`check` を求め直したとき。
    -   続きの呼び出しを `--start` で呼んだとき。
    -   始まりとして呼ぶべきときに、同じ PR と同じ値の前の待機のトークンで、続きとして呼んだとき。前の待機の始まりの状態と、使った上限を引き継ぐ。トークンに期限は置かない。`reviews` では、前の待機の `waiting` だった行を引き継ぐので、即座に止まるはずの行で止まらないことも、その逆もある。

    また、壁時計が 1 秒を超えて戻ると（時刻の手動の変更など）、正しいトークンが「未来の時刻」か「食い違う値」で拒否され、`/runpr` が止まる。止まる側に倒れるので、受け入れる。macOS で端末が眠っている間は、呼び出しの中の経過が進まないので、待機は長くなる。

### 3.7. 出力（要件 AC-04・AC-18・AC-36・AC-37）

標準出力は 1 行の JSON である。例を示す（実際は 1 行）。

```json
{"protocol":12,
 "returned":"wait-limit",
 "limit":"call-failed",
 "limitItem":"ci-checks",
 "limitProfile":"",
 "resume":"<トークン>",
 "last":{
   "items":{
     "list":{"protocol":12,"threads":[],"permissionLookups":{"used":0,"remaining":100}},
     "ci-checks":{"protocol":12,"state":"unreadable","reason":"call-failed","head":"","suites":0,"checks":0,"failing":[]}},
   "headMatch":{"base":"<40 桁>","result":"undecided","reason":"no-item-head"}}}
```

| メンバー | 内容 |
|---|---|
| `protocol` | バイナリのプロトコル番号 |
| `stop` | 終了コード `1` のときだけ持つ。`list` の止まった種類（`cross-repository`・`response-rejected`・`thread-cap`） |
| `returned` | 戻った理由（3.3） |
| `limit` | `returned` が `wait-limit` のとき、達した上限（3.6）。ほかは空の文字列 |
| `limitItem`・`limitProfile` | `limit` が `call-failed` のとき、続いた項目と、`review-state` の行のプロファイル。ほかは空の文字列 |
| `resume` | 続きの呼び出しに渡すトークン。どの戻る理由でも持つ（`new-thread` の後の続き（要件 AC-22）、`mention` の後の続き（要件 AC-24）に使う） |
| `last` | 読んだ項目ごとの最後の結果。`items` と `headMatch` を持つ |
| `last.items` | 鍵は項目の名前。値は、同じ項目を同じ応答について読んだ `pr-state` の `items` の値と同じである（要件 AC-04）。`list` は、その呼び出しで最後に読んだ結果である。2 分ごとに読むので、最後のラウンドで読んでいないこともある。止まる結果の形は、`pr-state` が単独で読んで終了コード `1` で書く出力と同じである。待つ対象の読む項目は、いつもすべて持つ。期限で切れた項目は、時間の上限の結果として持つ（3.5） |
| `last.headMatch` | 最後のラウンドの `headMatch`。どの待つ対象も `review-state` か `ci-checks` を読むので、いつも持つ（`cmd/fixprguard/pr_state.go:362`・`:407-413`）。`pr-state` と同じ値である |

-   **公開する値:** `returned`・`limit`・`limitItem`・`limitProfile` の値の一覧、`last` の形は、利用ガイドに仕様として書く。`resume` は不透明で、中身を書かない（`CLAUDE.md` の「Keep internals unobservable」）。
-   **出力に入れないもの:** コメント・レビュー・スレッドの本文、CheckRun の `title` と `details_url`、`gh` の標準エラーは入れない（要件 AC-37）。`last.items` は `pr-state` の `items` と同じなので、本文を持たない。新しいメンバーは、ツールの列挙の値、プロファイルの名前、トークンしか持たない。
-   **出力を書けないとき:** JSON の書き出しに失敗したときは、ほかのサブコマンドと同じく `{"protocol":12,"stop":"failed"}` で終了コード `1` にする。この出力は `returned` を持たない（4.3）。トークンを作れないとき（4096 バイトを超えるときなど）も同じにする。待機の状態の中身は数が限られているので、起きないはずの失敗である。
-   **`last.items.list` の止まる結果:** 終了コード `0` のときに `last.items.list` が止まる結果の形（`stop` を持つ）であれば、それは読み直した一時的な失敗である。`list` で止まったことは、終了コード `1` と最上位の `stop` だけが示す。`runpr.md` にも、このことを書く（6.2）。

### 3.8. 型の概略

`internal/fixprguard` に足す型と関数である。

```go
// WaitTarget is what wait waits for. The zero value is not a target, so an
// unparsed --for value names none.
type WaitTarget int

const (
	WaitTargetCI           WaitTarget = iota + 1 // "ci"
	WaitTargetReviews                            // "reviews"
	WaitTargetChosenReview                       // "chosen-review"
)

// WaitReturn is why wait returned. The zero value is stop-result, the
// reason that assumes least: a judgment that names no reason never reads as
// a reason to wait on.
type WaitReturn int

const (
	WaitReturnStopResult      WaitReturn = iota // "stop-result"
	WaitReturnFinished                          // "finished"
	WaitReturnNewThread                         // "new-thread"
	WaitReturnHeadChanged                       // "head-changed"
	WaitReturnMention                           // "mention"
	WaitReturnRequestReplaced                   // "request-replaced"
	WaitReturnCallLimit                         // "call-limit"
	WaitReturnWaitLimit                         // "wait-limit"
)

// WaitLimit is the whole-wait limit a wait-limit return reached; it is
// empty for any other return.
type WaitLimit int

const (
	WaitLimitNone          WaitLimit = iota // ""
	WaitLimitCIOverall                      // "ci-overall"
	WaitLimitNoSuites                       // "no-suites"
	WaitLimitCallFailed                     // "call-failed"
	WaitLimitRequestAbsent                  // "request-absent"
)

// WaitLimitItem is the item whose call-failed streak reached the limit; it
// is empty unless the limit is call-failed.
type WaitLimitItem int

const (
	WaitLimitItemNone        WaitLimitItem = iota // ""
	WaitLimitItemMentions                         // "mentions"
	WaitLimitItemReviewState                      // "review-state"
	WaitLimitItemCIChecks                         // "ci-checks"
	WaitLimitItemList                             // "list"
	WaitLimitItemBaseHead                         // "base-head"
)

// RequestID is a checked --posted-request value: a positive decimal int64
// without a sign or a leading zero.
type RequestID struct { /* unexported fields */ }

// ParseRequestID checks a --posted-request value.
func ParseRequestID(value string) (RequestID, error)

// WaitItemValues are the checked item values in the order given on the
// command line. Only the binding digest reads them, through the unambiguous
// encoding of 3.6: each flag in a fixed order with its value count, and each
// value prefixed with its length.
type WaitItemValues struct { /* unexported fields */ }

// NewWaitItemValues builds the item values from the values of --head,
// --reviewer, --observed-bot, --request, --review, and --review-request,
// each flag's values in the order given, after cmd/fixprguard checked them
// as pr-state does. A flag the target does not take is empty.
func NewWaitItemValues(head string, reviewer, observedBot, request, review, reviewRequest []string) WaitItemValues

// WaitBinding is what a wait is bound to: the target, the PR, the item
// values, and the posted request ID. A continuation whose binding differs
// from its token's is ErrInvalidInput.
type WaitBinding struct { /* unexported fields */ }

// NewWaitBinding builds a binding from checked values. posted is nil when
// --posted-request is absent.
func NewWaitBinding(target WaitTarget, pr PRNumber, items WaitItemValues, posted *RequestID) WaitBinding

// Target returns the target the binding names.
func (b WaitBinding) Target() WaitTarget

// WaitState is the state carried across the calls of one wait, and the
// in-call state that is not carried (the time since this call last read
// list, the count of reads made at once). Its fields are unexported; only
// NewWaitState and DecodeWaitState build one.
type WaitState struct { /* unexported fields */ }

// NewWaitState starts a wait at the wall-clock time start. waitingRows is
// the --waiting-rows list for the reviews target and nil otherwise; both
// are already checked.
func NewWaitState(b WaitBinding, start time.Time, waitingRows []ReviewProfile) WaitState

// DecodeWaitState checks a --resume token against b and the wall-clock time
// now (form, check sum, no future time, consistent values, the binding) and
// returns the state. Any failure is ErrInvalidInput; the error names the rule,
// never a value of the token.
func DecodeWaitState(token string, b WaitBinding, now time.Time) (WaitState, error)

// AddElapsed adds in-call time to the cumulative elapsed time and to every
// running streak. wait calls it before each judgment, before ListDue, and
// before Token.
func (s *WaitState) AddElapsed(d time.Duration)

// ListDue reports whether the next round of a ci wait reads list: the first
// round of the call, or the first after two minutes of in-call time since
// this call last read list.
func (s *WaitState) ListDue() bool

// Token encodes the carried part of the state for the resume member.
func (s WaitState) Token() (string, error)

// KnownThreads is a checked --known-threads list.
type KnownThreads struct { /* unexported fields */ }

// ParseKnownThreads checks a --known-threads value; "" is the empty list.
func ParseKnownThreads(value string) (KnownThreads, error)

// ApprovedURLs is a checked --approved-urls list.
type ApprovedURLs struct { /* unexported fields */ }

// ParseApprovedURLs checks an --approved-urls value; "" is the empty list.
func ParseApprovedURLs(value string) (ApprovedURLs, error)

// ParseWaitingRows checks a --waiting-rows value against the --review
// profiles; "" is the empty list.
func ParseWaitingRows(value string, reviews []ReviewProfile) ([]ReviewProfile, error)

// WaitLists are the caller's lists, which may change between calls. A
// list the target does not take is empty; the shape check decides which
// flags a target takes.
type WaitLists struct {
	KnownThreads KnownThreads
	ApprovedURLs ApprovedURLs
}

// WaitRound is what one round read: the results pr-state would print for the
// same items, and the list read's error when it stopped. List and ListErr are
// both nil when the round did not read list; exactly one is set when it did.
type WaitRound struct {
	Mentions     *MentionScanResult
	ReviewStates []PRReviewState
	List         *ThreadList
	ListErr      error
	CIChecks     *CIChecksResult
	HeadMatch    HeadMatch
}

// WaitNext is what the judgment says to do after a round. The zero value
// is to return.
type WaitNext int

const (
	WaitNextReturn     WaitNext = iota // return with Decision.Return
	WaitNextAfterDelay                 // read again after the interval
	WaitNextAtOnce                     // read again without waiting
)

// WaitDecision is the result of JudgeWaitRound. LimitRow is meaningful only
// when LimitItem is WaitLimitItemReviewState.
type WaitDecision struct {
	Next      WaitNext
	Return    WaitReturn
	Limit     WaitLimit
	LimitItem WaitLimitItem
	LimitRow  ReviewProfile
}

// JudgeWaitRound applies the rules of one round in order, updates the
// streaks, the start-of-wait state, and the in-call state, and, when the
// round asks to read again, checks the whole-wait limits. The caller adds
// the elapsed time with AddElapsed first. It reads nothing.
func JudgeWaitRound(s *WaitState, r WaitRound, lists WaitLists) WaitDecision

// IsGHCallFailure reports whether err came from a gh call that failed or
// timed out, in any subcommand, rather than from a rejected response, an
// output over its size cap, or another stop. wait applies it to list
// errors only.
func IsGHCallFailure(err error) bool
```

`WaitItemValues` を作るのは `NewWaitItemValues` だけである。`cmd/fixprguard` は、項目の値のフラグを `pr-state` と同じ検査に通した後（3.1）、各フラグの値を渡された順のまま `NewWaitItemValues` に渡し、その結果を `NewWaitBinding` の `items` にする。始まりの呼び出しでも続きの呼び出しでも同じように作るので、項目の値が始まりの呼び出しと違う続きの呼び出しは、束ねた値の要約が違って拒否される（3.6 の「束ねた値の符号化」、要件 AC-21）。値の検査は `pr-state` の検査を使い、`NewWaitItemValues` は繰り返さない。検査を通らない値では呼ばれない。値は束ねた値の要約にだけ使い、GitHub への読み取りの要求には使わない。

列挙の型は、今の列挙（`HeadMatchResult` など）と同じく `MarshalText` で文字列にする。利用ガイドとテストが値の一覧を得る関数（`WaitReturns()` など）も持つ。`WaitReturn` のゼロ値を `stop-result` にするのは、判定が理由を決め損ねたときに、待ち続ける理由として読まれないようにするためである（1.1）。`WaitDecision.LimitRow` は、`ReviewProfile` のゼロ値（`ProfileUnknown`。`internal/fixprguard/review_state.go:86`）が正しいプロファイルでないので、`LimitItem` が `review-state` のときだけ意味を持つ。出力では、そのとき以外は空の文字列にする。

`cmd/fixprguard` には、`wait` の要求の型と出力の型を足す。待つ対象を持つのは `binding` だけである。PR の番号は、`binding` と、組み立て済みの 2 つの要求が、検査した同じ値を持つ。

```go
// waitRequest is a wait command line with every value checked, built before
// the first gh call.
type waitRequest struct {
	read         prStateRequest // every round; for ci, a round that reads list
	readNoList   prStateRequest // a ci round that does not read list
	binding      fixprguard.WaitBinding
	lists        fixprguard.WaitLists
	state        fixprguard.WaitState // new for --start, decoded for --resume
}

// waitOutput is wait's output.
type waitOutput struct {
	Protocol     int                      `json:"protocol"`
	Stop         string                   `json:"stop,omitempty"` // exit code 1 only
	Returned     fixprguard.WaitReturn    `json:"returned"`
	Limit        fixprguard.WaitLimit     `json:"limit"`
	LimitItem    fixprguard.WaitLimitItem `json:"limitItem"`
	LimitProfile string                   `json:"limitProfile"` // "" unless LimitItem is review-state
	Resume       string                   `json:"resume"`
	Last         waitLast                 `json:"last"`
}

// waitLast is the latest result of each item read, in pr-state's shape.
type waitLast struct {
	Items     prStateResults       `json:"items"`
	HeadMatch fixprguard.HeadMatch `json:"headMatch"`
}
```

`Stop` は、`pr-state` の出力と同じく、`list` の止まった種類の文字列である（`cmd/fixprguard/pr_state.go` の `prStateOutput`）。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 終了コードと出力（要件 AC-36）

| 終了コード | 条件 | 標準出力 | 標準エラー |
|---|---|---|---|
| `0` | `1` と `2` のどちらでもない。戻った理由のすべてを含む。上限で戻ったときに、最後の `list` が読み直す対象の失敗だったときも含む | 3.7 の JSON | なし |
| `1` | `list` の読み直す対象でない止まる結果で、`stop-result` を返した。`pr-state` の診断に付く ` (timed out)` は付かない。時間の上限の `list` のエラーは読み直す対象で、終了コード `1` にならないためである | 3.7 の JSON（最上位の `stop` を持つ） | `fixprguard: wait: list: <止まった種類>` の 1 行 |
| `2` | 使い方の誤り（3.1）。項目の読み取りが、単独なら終了コード `2` になる誤り（`ErrInvalidInput`）を返したときも、読んだ結果を捨てて `2` にする。値を先にすべて検査するので、文書の呼び出しでは起きない。この場合も、診断は規則の名前を示すので、4.2 の古いツールの診断と区別できる | なし | 1 行の診断（規則の名前。値は含めない） |

出力を書けないときは、`{"protocol":12,"stop":"failed"}` で終了コード `1` にする（3.7）。

### 4.2. 古いツールの診断（要件 AC-31、H-08）

-   **見分け方:** `wait` を持たないツールは、`wait` を知らないサブコマンドとして、`fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` だけの診断で拒否する。終了コードは `2` で、`--protocol` を照合する前である（`cmd/fixprguard/main.go:383-390`）。`wait` を持つツールは、`wait` の使い方の誤りに必ず詳細を付ける（3.1）。そのため、`wait` の呼び出しがこの診断だけで終われば、`wait` を持たない古いツールだと分かる。
-   **利用ガイド:** 4 章の終了コード `2` の説明に、古いツールの手がかり (e) として、上の見分け方と、`main` から `make install-fixprguard` で入れ直す案内を足す。(d) の `pr-state` と同じ書き方にする。
-   **`runpr.md`:** 「Reading `wait`」（6.2）に、`wait` の呼び出しがこの診断だけで終了コード `2` になれば、止まって、利用ガイドの 4 章の (e) と入れ直しの案内を示す、と書く。今の `pr-state` の案内（「Reading `pr-state`」の「The output's shape」が参照するステップ 1）と同じ扱いである。
-   **起きる時点:** 新しい `runpr.md` を古いツールで走らせると、ステップ 3 で最初に待つときに止まる。止まるまでに `fixpr` を走らせていることはありうる。ただし、`fixpr` の push は今のツールの守りの下で行うので、古いツールで不正な状態は残らない。

### 4.3. 呼び出し側の読み方（要件 AC-24・AC-28）

-   **出力の形:** 次のときは、ほかの失敗した呼び出しと同じく止まる。
    -   終了コードが `0` でも `1` でもない。
    -   出力が JSON でない。
    -   終了コード `1` で、`returned` を持たない（`{"protocol":12,"stop":"failed"}` など）。

    次のときは、ツールの失敗として止まる。
    -   `returned` が、その場面の表（6.2）にない値である。
    -   `last.items` の項目の `protocol` が `12` でない。
-   **項目の結果の読み方:** `last.items` の各項目は、今その項目を読む場所の規則で読む。`returned` が示す理由の項目を、その規則に当てる。たとえば、`stop-result` で戻ったときは、今の「Errors and immediate stops」などの止まる規則に当て、どれに当たったかを報告に示す。手順が head どうしを比べることはない。
-   **`call-limit` の `last`:** `last` に一時的な失敗があっても、止まる理由として読まず、続きとして呼び直す（3.5）。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. `docs/dev/security.md`

N/A。本書の変更は、次のどれにも当たらない（`_context.md` の「Conditional-guide trigger」）。

-   `yt-dlp` を呼ぶ。
-   API キーやキャッシュを扱う。
-   LLM API に何かを送る。
-   信頼できないテキストを、プロンプトや記事に入れる。

### 5.2. 開発ツールの信頼境界

`wait` は、2 種類の入力を受け取る。GitHub の応答と、呼び出し側（モデルが書くコマンドの行）の値である。図の矢印 A → B は、「A の値が B に渡る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    EXT[("GitHub の応答<br>（外部の人が書いた本文を含む）")]
    CALLER[("呼び出し側の値<br>（トークン・一覧・ID）")]
    FORGE["書き換えたトークン<br>（受け入れる危険）"]
    READ["項目の読み取り<br>（pr-state と同じ厳格な検査）"]
    CHECK["値の検査<br>（形・前後の関係・束ねた値）"]
    JUDGE["戻る判定"]
    OUT[("出力<br>（列挙の値・ID・URL・トークン）")]
    RUNPR["runpr.md<br>（今の規則で次の手を決める）"]

    EXT --> READ
    CALLER --> CHECK
    FORGE --> CHECK
    READ --> JUDGE
    CHECK --> JUDGE
    JUDGE --> OUT
    OUT --> RUNPR

    class EXT,CALLER,OUT data
    class READ,RUNPR process
    class CHECK,JUDGE newpkg
    class FORGE problem

    subgraph Legend["Legend"]
        L1[("入力と出力の値")]
        L2["既存の守り"]
        L3["このタスクで足す守り"]
        L4["検出できない経路"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
    class L4 problem
```

-   **GitHub の応答:** 各項目の読み取りは `pr-state` と同じ関数を通る。受け付ける形、拒否の理由、大きさの上限、本文を取り出さないことは、今と同じである（要件 AC-02・AC-37）。`wait` が新しく GitHub の値から読むのは、次の 3 つだけである。
    -   `list` の `threadId`
    -   `mentions` の `url`
    -   `review-state` の `request.id`

    どれも、今の読み取りが形を確かめた値である。それを呼び出し側の値とバイト列（`request.id` は整数）で比べるだけである（要件 AC-23）。
-   **外部の人のスレッド:** 外部の人がメンションで自動レビュアーにスレッドを開かせても、CI の待機は `new-thread` で戻る。`runpr.md` は、ステップ 3 の最初に戻り、メンションと手動の PR レビューの状態を読み直してから、スレッドを `/fixpr` に渡す（6.2）。CI の待機の中では `mentions` を読まないが、メンションの確認を経ずにスレッドを処理する経路はできない（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 5）。
-   **CI を確かめた head への固定:** CI の待機は `--head` の値だけを比べのもとにする。push で head が変われば `head-changed` で戻る（要件 AC-08）。トークンは `--head` を束ねるので、別の head で続きとして呼べない。
-   **呼び出し側の値:** すべて、最初の `gh` の起動より前に形を検査する。一覧の要素は、ツールが出力する形に限り、数の上限を持つ。トークンは、形・要約・前後の関係・束ねた値を検査する（3.6）。拒否の診断は規則の名前だけを示し、値を出さない。
-   **受け入れる危険:** 次のときは検出できない。前の 2 つは要件 4.2 の受け入れる危険で、3 つ目は本書が足す受け入れである（1.2、3.6）。
    -   モデルが、要約を求め直したうえでトークンを書き換えたとき。
    -   続きの呼び出しを始まりとして呼んだとき。
    -   始まりとして呼ぶべきときに、前の待機のトークンで続きとして呼んだとき。

    そのときは、待機全体の上限と、待機の始まりの状態（`waiting` だった行、投稿した依頼の状態）が最初からやり直しになる。結果は、今より長く待つか、早く止まるかのどちらかである。戻った後の判断は `runpr.md` の今の規則なので、待ち方が狂っても、メンションの確認を飛ばす経路や、利用者の答えなしにマージに進む経路はできない。待機の始まりの状態の取り違えで失いうる止まり方は、次の項目に書く。
-   **呼び出し側の値の誤り:** 次の 5 つは、利用者の答えなしにマージに進む経路ではないので、受け入れる。メンションの確認については、項目ごとに書く。
    -   モデルが `<waiting-rows>` から待っていた行を落とすと、その行の依頼が `rate-limited` などで終わっても即座には止まらず、`finished` で戻る。`runpr.md` は、その状態をステップ 4 の要約に示して、マージの質問に進む。失うのは、今の「Manual PR review stops」で止まって報告することである。メンションの確認は飛ばさない。
    -   モデルが場面 C で `--posted-request` を付け忘れると、`wait` は要件 AC-09 だけで戻る（要件 AC-10）。投稿した直後は選んだ行がまだ `waiting` でないので、最初のラウンドで、依頼の前の状態のまま `finished` で戻る。前の状態が `completed` なら、依頼したレビューが終わったかのように「LAST_REVIEWED」へ進み、`rate-limited` などなら「Manual PR review stops」で止まる（6.2 の場面 C の `finished` の行）。失うのは、`request-absent` と `request-replaced` で止まることである。メンションの確認は飛ばさない。

    -   モデルが `<known-threads>`（6.1）から未解決のスレッドの ID を落とすと、CI の待機は、続きの呼び出しのたびに `new-thread` ですぐに戻り、ステップ 3 の最初との往復を繰り返す。1 往復で数える経過はわずかなので、待機全体の上限はほとんど進まない。staff の実行では staff の待つ上限（120 分）で止まり、staff を使わない実行では利用者が報告を見て止める。外部の人が新しいスレッドを開き続けても同じ往復になるが、往復のたびにメンションの確認を通る。
    -   モデルが `<approved-urls>`（6.1）に、利用者が答えていない URL を足すと、その自動レビュアーのメンションで戻らず、利用者に示されない。これは、そのメンションの確認を飛ばす経路である。今も、続けてよいメンションをモデルが覚えて判断しているので、危険は今と同じである。
    -   モデルが 6.1 の文字の確かめを飛ばすと、`validCommentURL` が受け付ける `$`・`` ` `` などを含む URL を、二重引用符の中でシェルに渡しうる。確かめはモデルが読んで行うもので、ツールのコードもガードのテストも裏付けない。URL は GitHub が作る `html_url` で、今のテストの見本にはそれらの文字は現れない。ただし、GitHub がそれらの文字を出さないことは、ネットワークなしでは確かめていない。
-   **書き込みがないこと:** `wait` は、GitHub にも git にも書き込まず、記録のファイルも作らない（要件 AC-37）。読み取りの `gh` の呼び出しは `pr-state` と同じなので、`runpr.md` の承認の一覧に足すのはサブコマンドの名前だけである。

### 5.3. 「Declare, don't infer」との関係（要件 AC-35、H-06）

`CLAUDE.md` の `fixprguard` の例外には、`wait` を書き足さない（1.2）。理由は次のとおりである。

-   `wait` の判定は、宣言された値に基づいて振る舞いを選ぶ。項目の `state`・`reason`・`byUser`・`byBot`、`headMatch` の `result`・`reason` である。どれも、型が宣言する列挙と真偽値である。
-   GitHub の値の中身を新しく読むのは、スレッドの ID、URL、依頼の ID の一致だけである。どれも今の読み取りが形を確かめた値で、それを呼び出し側が宣言した値とバイト列で比べる。文字列の一部を調べたり（`strings.Contains`・`HasPrefix` のような）、意味を推したりはしない。
-   同じ比べには前例がある。`pr-state` の `headMatch` は、形を確かめたコミットの ID どうしの一致で振る舞いを選ぶ。0158 は、これを例外に書き足さなかった（0158 設計書 1.2）。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. `runpr.md` の 3 つの場面の呼び出し（要件 AC-22・AC-27、H-08）

どの場面も、`wait` を 9 分の時間の上限を付けて呼ぶ（6.3）。間隔を置いて読み直す指示、`sleep` やタイマーで待つ指示、`TaskStop` で待ちを止める指示は書かない（要件 AC-27）。新しいプレースホルダーを 4 つ定める。

| プレースホルダー | 展開 |
|---|---|
| `<waiting-rows>` | 待機に入る直前の読み取りで、`review-state` が `waiting` だった行のプロファイルを、コンマで区切ったもの。なければ空 |
| `<known-threads>` | 最新のスレッドと CI の読み取りが返した、未解決のスレッドの `threadId` を、コンマで区切ったもの。なければ空 |
| `<approved-urls>` | この実行で利用者が続けてよいと答えた、`byBot` のメンションの `url` を、コンマで区切ったもの。なければ空。`runpr.md` は、`url` が英数字と `:`・`/`・`.`・`_`・`#`・`-` だけから成るときにだけ一覧に足す。ほかの文字を含むときは、止まって報告する（1.2）。`validCommentURL` は `"`・`$`・`` ` ``・`\`・`,` も受け付けるので、二重引用符の中でシェルが展開するのと、コンマで分かれるのを避けるためである |
| `<resume>` | 同じ待機の、直前の `wait` の出力の `resume` の値 |

`<posted-id>` は、今の `runpr.md` の値（投稿した依頼のコメントの ID）をそのまま使う。

**場面 A: ステップ 3 の手動の PR レビューの待機。** 入る条件は、今の「Waiting condition」のままである。つまり、到着時の読み取り（または、その読み直し）で、どれかの行が `waiting` か `call-failed` のときに入る。始まりと続きは、次のとおりに呼ぶ。

```bash
fixprguard wait --protocol 12 --for reviews --start --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --waiting-rows "<waiting-rows>" --approved-urls "<approved-urls>" <number>
fixprguard wait --protocol 12 --for reviews --resume <resume> --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --approved-urls "<approved-urls>" <number>
```

**場面 B: ステップ 3 の CI の待機。** 保持した `ci-checks` の結果を最初の結果にする規則（`.claude/commands/runpr.md:811-822`）は、今のまま残す。その結果が `pending` か `call-failed` のとき、またはその結果を捨てたときに、`wait` を呼ぶ。

-   **始まりか続きか:** 次の条件をすべて満たすときは続き（`--resume`）として呼び、それ以外は始まりとして呼ぶ（要件 AC-22）。
    -   この実行で前に CI の待機が `new-thread` で戻り、その `resume` と `--head` を CI_RESUME として持っている。
    -   今の `<head>` が、CI_RESUME の `--head` と等しい。
-   **CI_RESUME の扱い:** ステップ 3 の CI の待機に着いたら、`wait` を呼ぶかどうかによらず、始まりか続きかを決めた直後に CI_RESUME を捨てる。保持した `ci-checks` の結果で待機を終えて `wait` を呼ばないときも捨てる。`wait` の呼び出しが `new-thread` で戻ったときにだけ、新しく持つ。そのため、CI_RESUME は `new-thread` の直後の 1 回の CI の待機にだけ使われる。同じ待機の中の `call-limit` の後の呼び直しは、CI_RESUME ではなく直前の出力の `resume` を使う。

```bash
fixprguard wait --protocol 12 --for ci --start --head <head> --known-threads "<known-threads>" --reviewer <reviewer> <number>
fixprguard wait --protocol 12 --for ci --resume <resume> --head <head> --known-threads "<known-threads>" --reviewer <reviewer> <number>
```

**場面 C: ステップ 4 の依頼の後の待機。** 依頼を投稿したときは、`--posted-request <posted-id>` を付けて呼ぶ。選んだレビュアーの依頼がすでに `waiting` で、投稿しなかったときは、付けない。`<review>` と `<review-request>` は、選んだ行だけである。

```bash
fixprguard wait --protocol 12 --for chosen-review --start --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --approved-urls "<approved-urls>" --posted-request <posted-id> <number>
fixprguard wait --protocol 12 --for chosen-review --resume <resume> --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --approved-urls "<approved-urls>" --posted-request <posted-id> <number>
```

投稿しなかったときは、2 つの行から `--posted-request <posted-id>` を除く。

**場面の流れ（場面 B の例）:** 図は、CI の待機が新しいスレッドで戻り、`/fixpr` が push しなかったときに、続きとして CI の待機に戻る流れを示す。図の矢印 A → B は、「A の次に B へ進む」を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    S3["ステップ 3 の最初<br>（到着時の読み取り）"]
    MR["メンションと手動の PR レビューの規則"]
    FIX["/fixpr"]
    CIW["CI の待機<br>（wait --for ci）"]
    GATE["マージゲートの条件"]
    STOP["止まって報告する"]
    RR["スレッドと CI の読み直し"]

    S3 --> MR
    MR -->|"止まる規則に当たる"| STOP
    MR -->|"/fixpr に渡すスレッドがある"| FIX
    MR -->|"渡すスレッドがない"| CIW
    FIX -->|"push した"| S3
    FIX -->|"push しなかった"| RR
    RR -->|"/fixpr に渡すスレッドがある"| FIX
    RR -->|"渡すスレッドがない"| CIW
    CIW -->|"new-thread<br>（CI_RESUME を持つ）"| S3
    CIW -->|"head-changed"| S3
    CIW -->|"call-limit<br>（続きとして呼び直す）"| CIW
    CIW -->|"finished（passed）"| GATE
    CIW -->|"finished（failed）・stop-result・wait-limit"| STOP

    class S3,MR,FIX,RR,GATE,STOP process
    class CIW newpkg

    subgraph Legend["Legend"]
        L1["今の手順の処理"]
        L2["wait に切り替える処理"]
    end
    class L1 process
    class L2 newpkg
```

### 6.2. 戻る理由ごとの次の手（要件 AC-24・AC-28、H-08）

`runpr.md` の「Reading `pr-state`」の後に、「Reading `wait`」を足す。そこには、出力の形の検査（4.3）、時間の上限（6.3）、古いツールの案内（4.2）と、次の 3 つの表を書く。表にない `returned` で戻ったときは、止まって報告する（要件 AC-28）。

**場面 A（`--for reviews`）:**

| `returned` | 次の手 | 今の規則 |
|---|---|---|
| `finished` | `last.items.review-state` を「Non-stopping outcomes once nothing is waiting」で読み、`LAST_REVIEWED` へ進む | `.claude/commands/runpr.md:697-705` |
| `mention` | `last.items.mentions` を「Mentions by other accounts」で読む。止まるか、利用者に尋ねる。続けるときは、呼び直す前に、3.3 の「`mention` で戻った後に続けるとき」の判定を同じ出力の `last` に下す。判定が `stop-result` なら、その場面の `stop-result` の行の規則（場面 A では「Errors and immediate stops」と `headMatch` の表）で止まって報告する。`finished` なら、その場面の `finished` の行の次の手をとる。どちらでもなければ、答えた URL を `<approved-urls>` に足して、続きとして呼び直す。答えた URL が 6.1 の文字だけから成らないときは、足さずに止まって報告する（1.2） | `:629-681` |
| `stop-result` | `last.items` を「Mentions by other accounts」と「Errors and immediate stops」の止まる規則、または `headMatch` の表に当て、当たった規則で止まって報告する | `:637-681`・`:118-125` |
| `call-limit` | 続きとして呼び直す | （新しい） |
| `wait-limit`（`call-failed`） | 今の 15 分の規則で止まって報告する。`limitItem` が `mentions` なら `reason` と `stage`、`review-state` なら「Manual PR review stops」、`base-head` なら `headMatch` の表の `base-call-failed` の報告 | `:640-643`・`:683-687`・`:123` |

**場面 B（`--for ci`）:**

終了コード `0` のときの `last.items.list` の止まる結果の形は、読み直した一時的な失敗で、止まる理由として読まない（3.7）。

| `returned` | 次の手 | 今の規則 |
|---|---|---|
| `finished` | `last.items.ci-checks` の `state` が `passed` ならマージゲートへ進む。`failed` なら `failing` を報告して止まる | `:834-836` |
| `new-thread` | `resume` と `<head>` を CI_RESUME として持ち、ステップ 3 の最初に戻る | （新しい。要件 AC-07・AC-24） |
| `head-changed` | CI_RESUME を捨て、ステップ 3 の最初に戻る | `:831` |
| `stop-result` | 終了コード `1` なら `stop` を報告して止まる。それ以外は、`last.items.ci-checks` の `rejected`・`limit`、または `headMatch` の表で止まって報告する | `:832-833`・`:118-125` |
| `call-limit` | 続きとして呼び直す | （新しい） |
| `wait-limit`（`no-suites`・`ci-overall`） | 今の 5 分と 60 分の上限と同じく止まって報告する | `:826-828` |
| `wait-limit`（`call-failed`） | 今の 15 分の規則で止まって報告する（`limitItem` が `ci-checks` か `list`） | `:829-830` |

**場面 C（`--for chosen-review`）:**

| `returned` | 次の手 | 今の規則 |
|---|---|---|
| `finished` | `last.items.review-state` の選んだ行の `state` が `completed` なら、ステップ 3 の「LAST_REVIEWED」から戻る。それ以外は「Manual PR review stops」で止まって報告する | `:1699-1716` |
| `mention` | 場面 A と同じ。判定が `stop-result` なら、本場面の `stop-result` の行の「Manual PR review stops」か `headMatch` の表で止まって報告する。`finished` なら、本場面の `finished` の行の次の手をとる（判定は 3.3） | `:1675-1677`・`:1699-1716` |
| `stop-result` | 「Manual PR review stops」、メンションの止まる規則、または `headMatch` の表で止まって報告する | `:1686-1691`・`:1723-1747` |
| `request-replaced` | 別の依頼が重なったとして止まって報告する | `:1697-1698` |
| `call-limit` | 続きとして呼び直す | （新しい） |
| `wait-limit`（`request-absent`） | 投稿した依頼が約 2 分で現れなかったとして止まって報告する | `:1694-1696` |
| `wait-limit`（`call-failed`） | 今の 15 分の規則で止まって報告する | `:1683-1685` |

**`runpr.md` の、ほかの変える箇所（要件 AC-26）:**

-   **冒頭の説明（`:16-45`）、繰り返すフラグの展開の規則（`:63-73`）、`autoReview` を無視する対象（`:582`）:** `wait` を足す。新しいプレースホルダー（6.1）を定める。
-   **未解決のスレッドの取得（`:718-723`）:** CI の待機から `new-thread` で戻ったときは、ステップ 3 の最初の到着時の読み取りに戻ることを書く。到着時の読み取りは `list` を含むので、スレッドの取得はそれで行う。
-   **マージゲートの条件の前置き（`:844-854`）:** CI の待機は、新しいスレッドに途中で気づいて戻るようになる。ただし、最後の `list` の読み取りより後に開いたスレッドは、今と同じくマージゲートの条件の読み直しで気づく。そのため、前置きの規則は残し、その旨を書き足す。
-   **承認の一覧（`:155-191`）:** `fixprguard` が行う操作に `wait` を足す。`wait` の `gh` の呼び出しは `pr-state` の項目と同じなので、操作の種類は増えない。

### 6.3. ハーネスごとの時間の上限（要件 AC-17・AC-29、H-04）

`wait` の 1 回の呼び出しは、最長で約 7 分 40 秒かかる。`runpr.md` は、`pr-state` と同じく 9 分の時間の上限を付けて呼ぶ。付け方は、`_lib/harness.md` の `shell-run` の操作によって、ハーネスごとに次のとおりである。

-   **Claude Code:** `Bash` の `timeout` に 540,000 を渡す。前景のコマンドは、最長 10 分まで上限を付けられる（`.claude/commands/_lib/harness-claude.md:48-56`）。バックグラウンドに回ったと返されたときは止めて（`TaskStop`）、失敗として扱う。これはアダプターの規則で、待機の場面の指示ではないので、要件 AC-27 に反しない。今の規則のままでよい。
-   **OpenCode:** `.claude/commands/_lib/harness.md` の規則 4 の「A time limit on one `fixprguard pr-state` call」（`:239-253`）を、`pr-state` と `wait` の呼び出しに広げる。中身は変えない。
    -   シェルのツールの `timeout` に 540000 を渡す。
    -   バックグラウンドに回った呼び出しは失敗として扱い、後から届く結果を使わない。
    -   バックグラウンドの呼び出しは止めずに残す。`wait` も読み取りだけで、書き込みも作業ツリーへの変更もしないので、`pr-state` と同じ理由で受け入れる。

    9 分でバックグラウンドに回るのは、ツールが自分の上限（7 分 30 秒）で戻らなかったときだけである。残した呼び出しは、終わるまで OpenCode のバックグラウンドのシェルの数に入るので、staff はそれが終わるまで待つ（`internal/chief/staff.go:1613-1627`）。
-   **Antigravity:** `.claude/commands/_lib/harness-antigravity.md` の「A time limit on one command」（`:138-194`）の手順による。今のままでよい。
    -   `run_command` を `WaitMsBeforeAsync: 10000` で呼ぶと、10 秒を過ぎた `wait` はバックグラウンドのタスクになる。
    -   そのタスクの知らせと、残り時間の `schedule` のタイマーの、早い方を待つ。

    この手順で、9 分の上限を付けた呼び出しの結果を受け取れる。1 回の呼び出しにつき、往復が 2〜3 回増える。`/runpr` を実行するエージェントには Antigravity が割り当てられていないので（`.claude/commands/_context.md` の「Command routing」）、受け入れる。これは、0158 設計書 3.5 が `pr-state` について判断したことと同じである。

### 6.4. chief と staff への影響（H-07）

-   **staff がワーカーの手番の終わりを読む規則:** staff は、次の 3 つがそろったときに、ワーカーの手番が終わったと読む（`internal/chief/staff.go:1599`・`:1613-1627`・`:1685-1691`）。
    -   Herdr が示すワーカーの状態が `idle` か `done` である。
    -   バックグラウンドの実行が残っていない（`BackgroundRunsNone`）。
    -   状態の変化の番号が変わっていない。

    `wait` の呼び出しは前景のコマンドなので、その間、エージェントは応答の途中にある。chief の利用ガイドは、Herdr が待機中を示すのは「エージェントが応答を終えている」ときだと書く（`docs/dev/guides/chief_guide.md:310`）。そのため、`wait` の間、ワーカーは `working` に見え、staff は待ち続ける。

    今のバックグラウンドの `sleep` と比べると、次のとおりである。今は、モデルが応答を続けていれば `working`、応答を終えていればバックグラウンドの実行が残る（`BackgroundRunsLeft`）。どちらでも staff は待ち続けるので、staff の判断は変わらない。
-   **staff の待つ上限:** staff は、`/runpr` の手番を最長 120 分待つ（`internal/chief/staff.go:29`）。`wait` は、待機全体の上限の値を変えない（要件 AC-25）ので、`/runpr` の 1 回の手番の長さも変わらない。
-   **staff の `/runpr` と新しいスレッド:** CI の待機が `new-thread` で戻ると、`runpr.md` はステップ 3 の最初に戻り、スレッドを読む。staff の実行では、未解決のスレッドがあれば `fixpr` を走らせずに止まる（`.claude/commands/runpr.md:756-758`）。今は CI が通った後のマージゲートの条件で同じ止まり方をするので、止まるのが早くなるだけである（要件 2.3）。
-   **chief の表示:** `wait` の間、ワーカーの pane は待機中ではなく作業中に見える。chief は作業中の pane に送信を提案しないので、待機中の pane に送信が届いて会話が消える危険（`docs/dev/guides/chief_guide.md:310`、#1290）が、CI と手動の PR レビューの待機の間は減る。`long-run` とマージゲートの作業者の待ち合わせは、今のまま待機中に見える。
-   **確かめていないこと:** OpenCode で 8 分近い前景のコマンドが走る間、Herdr が `working` を示し続けるかは、観測していない。今も、`pr-state` の呼び出し（最長 9 分）や、`/runplan` の `make test` などの長い前景のコマンドが、同じ読み方に頼っている。そのため、`wait` で新しく生じる前提ではない。ただし、staff が数分の前景のコマンドに日常的に出会うのは `wait` からなので、7.5 で観測する。下の「変えるもの: なし」は、この観測で `working` が続くことを前提にする。
    -   chief の見本（`internal/chief/testdata/screens/`）には、OpenCode が前景のコマンドを走らせている画面の見本はない。staff は、OpenCode のバックグラウンドのシェルの数を画面から読む（`internal/chief/staff.go:1613-1627`）が、読むのは Herdr の状態が `idle` か `done` のときだけである（`:1599`）。前景のコマンドの間の判断は Herdr の状態で決まるので、見本を足す必要はなく、issue も作らない。
-   **変えるもの:** なし。`internal/chief` と chief の利用ガイドは変えない。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト（`internal/fixprguard`）

-   **判定（`JudgeWaitRound`）:** 要件 AC-06〜AC-13 の各条件を、ラウンドの結果を組み立てて確かめる。表のテストで、次を確かめる。
    -   戻る理由ごとに、それだけが成り立つ入力。
    -   要件 AC-12 の 1〜5 の順。`mentions` が当たると `review-state` の止まる結果を当てないこと、`ci-checks` が読み直しで `list` が戻るときは戻ること、`headMatch` は 1〜3 が何も言わないときだけ当たること。
    -   `reviews` で、待機の始まりに `waiting` でなかった行の `limit` では戻らないこと。
    -   `chosen-review` で、ID を渡したときに AC-09 の終わりの条件を当てないこと。
    -   `chosen-review` で、置き換わりを読んだラウンドが `mention` で戻っても、続きの呼び出しのラウンドで `request.id` が元の ID に戻り、選んだ行が `completed` のときに、`finished` ではなく `request-replaced` を返すこと（3.3 の 0 と 5 の、`finished` より先にする順）。そのラウンドに新しいメンションがあっても `request-replaced` を返すこと。
    -   投稿した依頼の状態（3.6）が、3.3 の 1 が何も言わないか `mention` を返し、2 と 4 が何も言わないラウンドでだけ変わること。「読んだ」の後に、選んだ行が `unreadable`（`call-failed`・`rejected`・`limit` のそれぞれ）で `request` が `null` のラウンド、`mentions` が `call-failed` のラウンド、`headMatch` が読み直しになるラウンドでは「置き換わった」にならないこと。読み直しになるそれらのラウンドの後に、`request.id` が投稿した ID と等しい読めるラウンドが来たとき、`request-replaced` を返さないこと。
-   **束ねた値の符号化:** `NewWaitItemValues` と `NewWaitBinding` で作った 2 つの束ねた値の要約が、値の境だけが違うときに違うこと。フラグの間で境が動いたもの（`--observed-bot A --observed-bot B --request C` と `--observed-bot A --request B --request C`）と、同じフラグの中で境が動いたもの（`--request a --request b` と、2 つを区切りの文字でつないだ 1 つの値の `--request`。区切りの文字は `,`・`=`・改行などを試す）、`--posted-request` のあるなしを確かめる。
-   **上限:** 累計の経過を与えて、各上限が、上限の手前では戻らず、上限で戻ることを確かめる。
    -   `suites == 0` の経過が `call-failed` で消えず、`suites > 0` で消えること。
    -   `call-failed` の続いた経過が、項目ごとに別に数えられること。
    -   `request-absent` が、選んだ行の `call-failed` の読み取りでは当たらないこと。
    -   `list` のように毎回は読まない項目でも、`call-failed` の続いた経過が、読まないラウンドの経過も足して 15 分で戻ること。
    -   上限の順（3.6）。
-   **トークン:** 作ったトークンを戻すと同じ状態になること。次をそれぞれ拒否すること。
    -   各検査（3.6）に 1 つずつ当たるように壊したトークン。
    -   1 文字を変えたトークン（要約の検査）。
    -   未来の始まりの時刻。
    -   束ねた値の各要素の違い。項目の値は、`NewWaitItemValues` に渡す値を 1 つ変えたもの、足したもの、同じフラグの中で順を入れ替えたものである。
-   **一覧の解析:** 次を確かめる。
    -   空の文字列が空の一覧になること。
    -   空の要素、重複、形の違い、数の上限を拒否すること。
    -   `--waiting-rows` の、`--review` にないプロファイルを拒否すること。
-   **`list` の失敗の区別:** `IsGHCallFailure` について、次を確かめる。
    -   `gh` の呼び出しの失敗、時間の上限、リポジトリの解決の呼び出しの失敗、`ListWithin` の期限で `true` になること。
    -   出力の大きさの上限、応答の拒否、`cross-repository`、`thread-cap` で `false` になること。
    -   どの場合も、`StopKind` が今と同じ値を返すこと（印が止まった種類を変えないこと）。

### 7.2. `wait` のテスト（`cmd/fixprguard`、H-05）

-   **時間を待たない:** `env` に偽の時計を渡す。偽の時計の待ち合わせは、渡された時間（期限を過ぎるときは期限まで）だけ偽の時刻を進めてすぐに戻る。期限も同じ偽の時計で数えるので（3.5）、期限で戻るまでのラウンドの数は決まる。`gh` は今のテストと同じ fake を使う。読み取りに時間がかかる場面は、fake の呼び出しごとに偽の時計を進めて作る。8 分や 60 分を実際には待たない。
-   **読み直しの間隔（要件 AC-03）:** 偽の時計の待ち合わせが受け取る時間が、どれもちょうど 30 秒であること（`review-state-head` の後は、続けて 3 回までは待ち合わせがないこと）を確かめる。30 秒より長い間隔は通さない。`list` が、呼び出しの最初のラウンドと、前の `list` から 2 分の後の最初のラウンドでだけ読まれることを、fake の呼び出しの記録で確かめる。
-   **待機全体の上限（要件 AC-19）:** 戻ったときの累計の経過が、上限以上で、上限と 30 秒と 1 つのラウンドの所要時間の和以下であることを確かめる。複数の呼び出しにまたがる場合は、トークンを次の呼び出しに渡して確かめる。待ち合わせの途中で期限が来る呼び出しを数回続けても、幅に収まることを確かめる。`list` が毎回失敗し、`ci-checks` が `pending` のままのときに、`limitItem` が `list` の `wait-limit` で幅の中に戻ることも確かめる。
-   **1 回の呼び出しの上限（要件 AC-16・AC-17）:** 次の 3 つを確かめる。
    -   上限を短い値にし、待ち合わせの途中で期限が来ると `call-limit` で戻ること。
    -   読み取りの途中で期限が来ると、読みかけの項目が `call-failed` になって `call-limit` で戻ること。このテストだけは本物の時計と短い上限を使い、文脈が取り消されるまで戻らない `gh` の fake で確かめる。`waitDelay` は本物の子プロセスにだけ働くので、このテストでは確かめない。
    -   1 回の呼び出しの上限の定数と `waitDelay` の和が、8 分より短いこと。2 つの定数の関係が要件の値を満たすことの確かめで、定数の値をそのまま写したテストではない。
-   **`pr-state` との一致（要件 AC-04）:** 同じ fake の応答で、`wait` の `last.items` と `headMatch` が、同じ項目の `pr-state` の出力の `items` と `headMatch` とバイトで等しいことを確かめる。
-   **使い方の誤り（要件 AC-05・AC-21・AC-23）:** 3.1 の各誤りが、`gh` を一度も呼ばずに終了コード `2` になり、標準出力が空で、診断が詳細を持つことを確かめる。始まりの呼び出しが出力したトークンを渡す続きの呼び出しで、項目の値の 6 つのフラグ（`--head`・`--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request`）のそれぞれを、値を変える、足す、境を動かす形で変えたときに、どれも同じく終了コード `2` になることも確かめる。
-   **終了コード（要件 AC-36）:** `list` の止まる結果で `1` と診断の 1 行になること。上限で戻り、最後の `list` が読み直す対象の失敗のときは `0` になること。
-   **壊して確かめる:** 各テストは、確かめる対象を壊して失敗することを確かめる。たとえば、判定の順を入れ替える、経過を足さない、要約の検査を外す、などである（`CLAUDE.md` の「Testing Strategy」）。

### 7.3. セキュリティのテスト

-   **本文を出さない（要件 AC-37）:** 本文、CheckRun の `title`・`details_url`、`gh` の標準エラーに目印の文字列を入れた fake の応答で、次を確かめる。
    -   どの戻る理由でも、標準出力にも標準エラーにも目印が現れないこと。
    -   トークンを復号した中身にも、目印が現れないこと。
-   **書き込みがない:** fake の記録で、`gh` の書き込みの呼び出しも git の呼び出しもないことを確かめる。
-   **外部の人のスレッドの経路:** 既知でないスレッドが現れると `new-thread` で戻ることを確かめる。`runpr.md` の規則は、ガードのテスト（7.4）と読み合わせ（7.5）で確かめる。

### 7.4. 文書のガードのテスト

-   **`cmd/fixprguard/docs_test.go`:** 次を確かめる。
    -   利用ガイドの `wait` の節の値の表が、`WaitReturns()` などの値の一覧と一致すること。
    -   文書の `wait` の呼び出しが、3.1 の形の検査を通ること。プレースホルダーのままで検査する。
-   **`internal/devguard/fixpr_docs_test.go`:** `runpr.md` の呼び出し箇所の確かめに、次を足す。
    -   3 つの場面の `wait` の始まりと続きの形。
    -   場面ごとの `--for` の値。
    -   待機の場面に、`pr-state` の読み直しの呼び出しが残っていないこと。

    これらは、信頼境界のコマンドを固定するテストで、`CLAUDE.md` の「Document tests」の例外に当たる。

### 7.5. 統合と手順書の確かめ

-   `runpr.md` の 3 つの表（6.2）は、文書の読み合わせで確かめる。表が今の規則と同じ次の手を示すこと（要件 AC-24・AC-25）は、要件 AC-25 の表と並べて読む。ただし、1.2 の URL の文字による止まり方は、要件にない差分として読む。
-   実装の後、実際の PR で `/runpr` を 1 回走らせることを、実装計画で決める。CI の待機と、手動の PR レビューの依頼の後の待機を通す。staff と OpenCode の組でも走らせ、`wait` の間に Herdr がワーカーを `working` と示し続けることを観測する。`idle` か `done` を示したときは、staff が待機中の pane に次のコマンドを送りうるので、本書の 6.4 の「変えるもの: なし」が成り立たない。そのときは、実装の PR をマージせず、決定の変更として扱う。

## 8. 実装の優先順位 (Implementation Priorities)

1.  **`internal/fixprguard`:** `gh` の失敗の印と `IsGHCallFailure`。待機の状態、トークン、一覧の解析。`JudgeWaitRound`。どれも GitHub を呼ばずにテストできる。
2.  **`cmd/fixprguard`:** `readPRState` からの読み取りの切り出し（`pr-state` の出力が変わらないことをテストで確かめる）。`wait` のサブコマンド、フラグ、`env` の欄。
3.  **利用ガイドとガードのテスト:** `fixprguard_guide.md` の各章と、`docs_test.go`。
4.  **手順書:** `runpr.md`、`_lib/harness.md`、`_context.md`、`_lib/pr-review-escalation.md`、`package_reference.md`、`fixpr_docs_test.go`。

ツールを先に `main` に入れ、利用者が入れ直した後に手順書を切り替える順にすれば、古いツールで新しい手順書を走らせる期間が短くなる。PR の分け方は、実装計画で決める。ただし、`wait` の呼び出しの形、出力、トークンの検査は、1 つの PR で `main` に入れる。プロトコル番号を上げないので、途中で入れたツールが、後で変わった形を同じ番号で受け付けるのを避けるためである。

## 9. 将来の拡張性 (Future Extensibility)

-   **次の 1 手を返すサブコマンド（#1384）:** `wait` の戻る理由は、`runpr.md` が次の手を選ぶための列挙である。#1384 は、これと、待機以外の読み取り（到着時の読み取りなど）をまとめて、次の 1 手を返す形にしうる。`JudgeWaitRound` は純粋な関数なので、その判定に組み込める。
-   **in_progress のまま残る check run（#1344）:** CI の完了の判定は `ci-checks` の `state` に任せている。#1344 で `ci-checks` が区別を足せば、`wait` は判定の表に行を足すだけで済む。
-   **読み取りの並列化（#1378）:** ラウンドの読み取りは `pr-state` の経路を共有するので、`pr-state` を並べれば `wait` も並ぶ。
-   **`list` の間隔:** 2 分の値は定数で持つ。API の消費が問題になれば、値だけを変えられる。

## 付録 A. 要件の受け入れ基準と設計の対応

| 受け入れ基準 | 設計 |
|---|---|
| AC-01 | 3.1（`--for` の 3 つの値） |
| AC-02・AC-03 | 3.2 |
| AC-04 | 3.7、7.2（`pr-state` との一致） |
| AC-05 | 3.1（使い方の誤り） |
| AC-06〜AC-13 | 3.3 |
| AC-14・AC-15 | 3.4 |
| AC-16〜AC-18 | 3.5 |
| AC-19 | 3.6（上限） |
| AC-20〜AC-22 | 3.6（引き継ぐ値）、6.1（場面 B の CI_RESUME） |
| AC-23 | 3.1（一覧のフラグ・`--posted-request`）、3.6 |
| AC-24・AC-25 | 6.2 |
| AC-26 | 6.2（ほかの変える箇所） |
| AC-27 | 6.1 |
| AC-28 | 4.3、6.2 |
| AC-29 | 6.3 |
| AC-30 | 2.2 |
| AC-31 | 4.2 |
| AC-32 | 2.2、3.2、3.4 |
| AC-33 | 2.2 |
| AC-34 | 要件の PR で足した ADR-0015 の決定 5 のまま（1.2） |
| AC-35 | 5.3 |
| AC-36 | 4.1 |
| AC-37 | 3.4、3.7、5.2、7.3 |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01: フラグ、出力の形、戻る理由の種類の名前 | 申し送りの案のとおり。項目のフラグは `pr-state` と同じ文法、待つ対象は `--for`、出力は `last` に入れ子（1.2、3.1、3.3、3.7） |
| H-02: 引き継ぐ値の形と食い違いの検査 | 要約付きの不透明なトークン。呼び出しの中の経過だけを数え、形・未来の時刻・前後の関係・束ねた値を検査する（1.2、3.6） |
| H-03: `list` の間隔と、一時的な失敗として扱う止まる結果 | 2 分ごと。`gh` の失敗と時間の上限を内部の印で見分け、恒久的なものとは見分けずに読み直す（1.2、3.4） |
| H-04: 1 回の呼び出しの上限の守り方と、各ハーネスでの呼び出し | 7 分 30 秒の期限。Antigravity は今の時間の上限の手順で動く（1.2、3.5、6.3） |
| H-05: 時間に依存する判定のテストと、許す幅 | 偽の時計と偽の待ち合わせ。間隔はちょうど 30 秒、上限は上限以上で上限と間隔とラウンドの和以下、1 回の上限は 8 分より前（3.6、7.2） |
| H-06: `CLAUDE.md` の例外 | 書き足さない（1.2、5.3） |
| H-07: chief と staff への影響 | 変えない。staff の判断は変わらず、chief の表示はかえって安全側になる（6.4）。OpenCode の前景のコマンドの間の Herdr の状態は、7.5 で観測する |
| H-08: `runpr.md` の呼び出しの形とガードのテスト | 場面ごとの呼び出しと表（6.1・6.2）。古いツールの見分け方（4.2）。ガードのテストの直し方（2.2、7.4） |

## 変更履歴

- 2026-12-15 承認（isseis、#1422）
