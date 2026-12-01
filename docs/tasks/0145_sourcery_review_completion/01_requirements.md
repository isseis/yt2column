# 要件定義書：fixprguard review-state が Sourcery AI の手動の PR レビューの完了を CheckRun によらずに判定する

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-01 |
| Review date | 2026-12-01 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** このドキュメントは、`fixprguard review-state` が手動の PR レビューの依頼ごとに選ぶ応答の要件を定義する。Sourcery AI の応答は、CheckRun ではなく、依頼の後に Sourcery AI の GitHub App が編集または投稿した決まった形の会話コメントと PR レビューから選ぶ。あわせて、CodeRabbit の応答にも、開始の上限を設ける。

**対応 issue:** [#1255](https://github.com/isseis/yt2column/issues/1255)

**関連 issue:**

-   [#1131](https://github.com/isseis/yt2column/issues/1131): 時間切れの後に始まった CheckRun を、最新の依頼の応答として数えてしまう不具合。このタスクで扱う（「要件定義の際に決めたこと」の 5）。
-   [#1107](https://github.com/isseis/yt2column/issues/1107): Codex を戻す。このタスクの切り出し元である。
-   [#1104](https://github.com/isseis/yt2column/issues/1104): 親の issue である。

**背景:**

`fixprguard review-state` は、手動の PR レビューの依頼のコメントごとに、その依頼の応答（6 節）を選ぶ。応答から、完了・割り当て切れなどの状態を決め、完了したときに完了の印を出す。

-   **今の応答の選び方:** CodeRabbit も Sourcery AI も、依頼の後に始まった最初の CheckRun を応答とする（`internal/fixprguard/review_state.go:1345-1393` の `responseOf`）。Sourcery AI だけは、依頼から 15 分（`reviewWaitLimit`、`review_state.go:65`）を過ぎて始まった CheckRun を数えない（`review_state.go:1362-1364`）。
-   **時間切れ:** 応答がないまま 15 分を過ぎると、状態は `timed-out` になる（`review_state.go:1298-1301`）。
-   **PR レビューの役目:** Sourcery AI の PR レビュー（`pulls/<n>/reviews`）は、完了の印にレビューの URL を添えるためだけに読んでいる（`review_state.go:1204-1243` の `readReviews`、`review_state.go:1495-1510` の `markerFor`）。
-   **前提にした観測:** 0122 では、CheckRun がまだないコミットへの依頼に新しい `Sourcery review` CheckRun が付くことを観測した（PR #1094、[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.1「手動依頼の順序」）。既存の CheckRun があるコミットへの依頼は、同じ 2.1 で「未観測」としていた。

PR #1254（head `29587ae7`、2026-12-01）で、既存の CheckRun があるコミットへの手動の依頼を観測した（issue #1255 の「観測」）。

-   **CheckRun:** 依頼の後に新しい CheckRun は作られず、既存の CheckRun の時刻も変わらなかった。
-   **PR レビュー:** 依頼の 5 分後に `sourcery-ai[bot]` が PR レビュー（`COMMENTED`、`commit_id` は head）を投稿した。
-   **push のときの CheckRun:** 依頼の前の CheckRun は、始まった秒に `success`・`✅ Completed successfully` で終わった。0138 の要件定義書は、ラベルのない PR の push のときの CheckRun を `skipped`（`⏭️ Skipped`）としていて、値が違う。この実行は `linked_issues` のコメントを作らず（[observations.md](observations.md) の 1.1）、レビューを行った形跡はない。

push のときに `Sourcery review` CheckRun ができることは 0122 から観測されている（[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.1）。そのため、予算超過でないかぎり、手動の依頼は既存の CheckRun があるコミットへの依頼になる。今の判定では応答が見つからず、状態は 15 分で `timed-out` になる。PR レビューが届いていても、完了の印は付かない。これはコードを読んだ結果の判断であり（`review_state.go:1298-1301`・`1356-1393`）、`review-state` を実行しては確かめていない（issue #1255 の「起こること」）。

要件定義の際に過去の PR を調べたところ、Sourcery AI はレビューの実行のたびに `linked_issues` のコメントを作るか編集し、その本文にレビューしたコミットを示す決まった形の行を書いていた。指摘のない実行も同じだった（[observations.md](observations.md) の 1 章）。

**この文書が決めること:**

-   Sourcery AI の応答の元と選び方
-   予算超過のコメントの扱い
-   `linked_issues` のコメントを手動の依頼で確かめる観測
-   CodeRabbit の応答に設ける開始の上限
-   プロトコル番号を上げることと、文書の追随

**`02_architecture.md` に残すこと:**

-   応答の型の形（CheckRun に限らない型。Codex を戻すときにも使える形）
-   出力の JSON の形
-   読み取りの順序
-   `autoReview` の扱い
-   CodeRabbit の応答の元を変えるか
-   `linked_issues` のコメントを応答とするときの猶予の長さ（AC-08。F-001 の記録に基づく）

設計に渡す事項は [design_handoff.md](design_handoff.md) に置く。

### issue #1255 で決めたこと

-   **進め方の推奨:** `full` を推奨した。
    -   理由: `fixprguard` の完了の判定は開発用の道具の信頼の境界に当たり、ADR-0013 の決定も変わるためである。
-   **Sourcery AI の完了の判定:** CheckRun ではなく、依頼の後に `sourcery-ai[bot]` が投稿した PR レビュー、または決まった形の会話コメントから決める。
    -   理由: PR #1254 の観測で、既存の CheckRun があるコミットへの依頼には CheckRun が付かなかったためである。
    -   ADR: ADR-0013 を更新する。
-   **応答の型:** CheckRun に限らない形に広げる。Codex の行を足すことは範囲外とする。
    -   理由: Codex を戻すとき（#1107）も、CheckRun によらない判定が要るためである。撤去する前の Codex は、完了を要約コメントと受領コメントで判定していた。
    -   ADR: ADR-0013 を更新する。後の Codex のタスク（#1107）を縛るためである。
-   **CodeRabbit:** CheckRun による今の判定を変えるかは、設計に委ねた（[design_handoff.md](design_handoff.md) の H-03）。
    -   理由: 記録されていない。
-   **ADR とプロトコル番号:** [ADR-0013](../../dev/adr/0013-review-setup.md) の「レビュー済みの判定」を改め、`fixprguard` のプロトコル番号を上げる。
    -   理由: `fixprguard` の判定の規則が変わるためである。
    -   ADR: ADR-0013 を更新する。プロトコル番号の規則そのものは `CLAUDE.md` の「Protocol numbers」にあり、変えない。

### 要件定義の際に決めたこと（2026-12-01）

1.  **進め方:** `full` とする。除外の対象と判断した。
    -   除外の判断と理由: `fixprguard` の完了の判定を変えるので、開発用の道具の信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）を変える変更に当たる（[requirements_process.md](../../dev/conventions/requirements_process.md) の「Excluded changes」）。
    -   選んだ理由: 除外の対象であり、ADR-0013 の決定も変わるためである。利用者は除外の判断を覆さなかった。
    -   ADR: なし。タスクの進め方は、このタスクの中で閉じる決定である。
2.  **観測:** このタスクの中で、設計の前に観測する（F-001）。観測の役目は、下の 9 で採った `linked_issues` のコメントを、手動の依頼で確かめることである。
    -   理由: 指摘のない完了で Sourcery AI が何を残すかは、手動の依頼では観測していない。設計が観測の値に基づけるように、設計の前に置く。最初は「指摘なしの完了を観測し、決まりに合う値がなければ `timed-out` とする」と決めたが、利用者が過去の PR を調べるよう求め、見つかった `linked_issues` のコメントを 9 で採ったので、観測は確かめに改めた。
    -   採らなかった案: 観測せずに、いつも `timed-out` とする。要件定義の前に観測する。実装の前に観測する。理由は記録されていない。
    -   ADR: ADR-0013 を更新する（下の 3 と同じ論点）。
3.  **Sourcery AI の応答の選び方:** 依頼の後の最初の候補（`linked_issues` のコメント、PR レビュー、予算超過のコメント）とする（F-002）。
    -   選び方: 依頼の後で、依頼から 15 分以内で、次の依頼より前のもののうち、最初のものを応答とする。同じ秒に食い違う候補が 2 件以上あるときは、どれも選ばず、状態を `indeterminate` とする。
    -   CheckRun: Sourcery AI では、CheckRun を応答に数えない。
    -   理由: CodeRabbit の CheckRun の規則（依頼の後、次の依頼より前の最初のもの）と同じ形にすると、規則が 1 つで済み、Codex を戻すときにも使えるためである。CheckRun を数え続けると、push のときにできた CheckRun が依頼の後に始まった場合に、それが先に応答に選ばれ、応答が CheckRun と PR レビューのどちらになるかが入力の時刻で変わる。
    -   採らなかった案: PR レビューに加えて、新しい CheckRun も応答に数える。
    -   ADR: ADR-0013 を更新する。レビュー済みの判定の規則を変え、Sourcery AI と CodeRabbit の両方に効くためである。
4.  **予算超過のコメント:** 依頼の後の予算超過のコメントは、割り当て切れ（`rate-limited`）の応答とする（F-003）。
    -   理由: 割り当て切れと分かるまで 15 分待たずに済むためである。`/runpr` は `rate-limited` をすでに扱っている（`.claude/commands/runpr.md:507-510`）。手動の依頼に予算超過のコメントだけが返ることは PR #1143 で観測済みで（[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.1）、1 行目の形も観測済みである（同 2.3）。照合は `fixprguard mentions` がすでに持つ（`internal/fixprguard/mentions.go:489-510`）。
    -   採らなかった案: 今どおりコメントを読まずに、`timed-out` とする。
    -   ADR: ADR-0013 を更新する。
5.  **#1131:** このタスクで扱う。CodeRabbit の応答にも、依頼から 15 分の開始の上限を設ける（F-004）。
    -   理由: 応答の選び方をこのタスクで作り直すので、同じ関数を 2 度変えずに済み、プロトコル番号を上げるのも 1 回で済むためである。上限を設けると、15 分を過ぎて始まった正当なレビューは数えられない。その依頼は `timed-out` になり、利用者は依頼し直す。
    -   採らなかった案: #1131 を別のタスクに残す。
    -   ADR: ADR-0013 を更新する。CodeRabbit の応答の選び方を変えるためである。
6.  **本文の空の PR レビュー:** Sourcery AI の応答の候補にしない（AC-05）。
    -   理由: GitHub はスレッドへの返信を本文の空の PR レビューとして記録し（[0118 の観測の記録](../0118_codex_removal/observations.md) の 3.10）、#1254 にも `sourcery-ai[bot]` の本文の空の PR レビューがあった（[observations.md](observations.md) の 1.3）。依頼の後に Sourcery AI がスレッドへ返信すると、それが本物のレビューより先に応答に選ばれ、レビューされていない head がレビュー済みになる。レビューの PR レビューの本文は空でない。本文が空かだけを見て、本文の中身は読まない。
    -   採らなかった案: 今の規則のまま、危険として受け入れる。
    -   ADR: ADR-0013 を更新する。
7.  **Sourcery AI の 15 分の上限は、候補の時刻（届いた時刻）にかける:** 15 分を過ぎて届いた候補は、その依頼の応答に数えない。
    -   理由: 遅れて届いた投稿を応答に数えない点で、#1131 と同じ考えである。届くまでの時間は観測で 5〜10 分である（#1254、#1094）。15 分を過ぎたら依頼し直す。
    -   採らなかった案: 届いた時刻に上限を設けず、次の依頼より前のものを数える。
    -   ADR: ADR-0013 を更新する。
8.  **誤って `sourcery-ai` ラベルが付いた PR:** 自動のレビューが手動の依頼の完了と区別できないことを、危険として受け入れる。`/runpr` の「ラベルを付けない」という警告は残す（AC-20）。
    -   理由: 通常の PR にはラベルを付けない。今の判定（`competing-runs` で止まる）は CheckRun の重なりで見分けていたが、本タスクは CheckRun を応答に数えないので、同じ見分け方ができない。
    -   採らなかった案: 自動のレビューの実行中を見分けて止める要件を足す。
    -   ADR: ADR-0013 を更新する（受け入れた危険）。
9.  **`linked_issues` のコメントを完了の候補にする:** 依頼の後に作られたか編集された `linked_issues` のコメントの、決まった形の英語の行が示すコミットを、完了の印にする（AC-05、AC-08）。手動の依頼で編集されることと、行の形とは、F-001 で確かめる。
    -   理由: 指摘のない完了は PR レビューを残さない（0122 の観測 2.2）ので、PR レビューだけでは指摘のない手動の依頼がいつも `timed-out` になる。過去の PR では、`linked_issues` のコメントが指摘の有無によらず実行のたびに作成・編集され、レビューしたコミットを示す行を持っていた（[observations.md](observations.md) の 1 章）。英語の行だけを使うのは、日本語の行の形が PR ごとに違ったためである。
    -   採らなかった案: 観測せずに過去の PR の調べだけで採る。本文の 1 行目より後を読まず、指摘のない完了を `timed-out` とする。
    -   ADR: ADR-0013 を更新する。本文の 1 行目より後の行を読むので、ADR-0013 の「本文の文言で分岐しない」の例外を広げる。
10. **`linked_issues` のコメントによる完了に猶予を置く:** `linked_issues` のコメントが応答のときは、同じコミットへの Sourcery AI の PR レビューが届くか、コメントの時刻から猶予の時間が過ぎるまで `completed` としない（AC-08）。PR #1258 のレビューの指摘で足した。
    -   理由: #1254 では、`linked_issues` のコメントが PR レビューの 1 秒前に作られた。その間に `completed` とすると、`/runpr` は PR レビューの指摘を読まずに進む。
    -   採らなかった案: Sourcery AI の実行の終わり（CheckRun の完了）を待つ。既存の CheckRun があるコミットへの依頼には CheckRun が付かない（#1254）ため使えない。
    -   ADR: ADR-0013 を更新する（上の 9 と同じ論点）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   既存の CheckRun があるコミットへの Sourcery AI の手動の依頼が、指摘の有無によらず、レビューの完了で完了と判定されること。
-   Sourcery AI の予算超過が、時間切れではなく割り当て切れと判定されること。
-   依頼から 15 分を過ぎて始まった CheckRun が、CodeRabbit の依頼の応答に数えられないこと。

### 2.2. スコープ (In Scope)

-   `fixprguard review-state` の応答の選び方と状態の規則の変更（Sourcery AI と CodeRabbit）
-   `linked_issues` のコメントを手動の依頼で確かめる観測と、その記録（[observations.md](observations.md) の 2 章）
-   `fixprguard` のプロトコル番号の引き上げと、`--protocol` を書く文書の追随
-   変更に合わせた文書の更新:
    -   `docs/dev/guides/fixprguard_guide.md` の `review-state` の節
    -   `.claude/commands/runpr.md` の状態の扱いと要約の行
    -   [ADR-0013](../../dev/adr/0013-review-setup.md)
    -   `CLAUDE.md` の「Declare, don't infer」の例外
    -   `docs/translation_glossary.md` の「完了の印」の定義（今は CheckRun の値と定義している）
    -   設計が `autoReview` や Sourcery AI の CheckRun の分類を変えるとき（H-01）は、それに触れる文書（`.claude/commands/_context.md` の「Guard tool」の行、`CLAUDE.md` の PR レビュアーの段落、`fixprguard_guide.md` のプロファイルの表と CheckRun の分類の行）

### 2.3. スコープ外 (Out of Scope)

-   **Codex の行を足すこと:** issue #1255 で範囲外とした。応答の型を広げるだけにとどめる。
-   **CodeRabbit の応答の元（CheckRun）を変えること:** 変えるかは設計で決める（issue #1255、[design_handoff.md](design_handoff.md) の H-03）。本書は、CodeRabbit について、15 分の上限と候補の選び方（F-004）だけを求める。
-   **Sourcery 側のラベル許可リストの設定:** 変えない。
-   **0138 の要件定義書の記述:** 背景に書いた push のときの CheckRun の値の違いは、0138 の要件定義書がタスクの記録なので直さない。違いは本書の背景と ADR-0013 の経緯に残す。

次の扱いは、受け入れる制限である。

-   **PR のサイズの上限で Sourcery AI がスキップしたとき:** 手動の依頼でスキップしたときに何が残るかは未観測である。`linked_issues` のコメントも PR レビューも残らなければ、応答が見つからず `timed-out` になる。
-   **ラベル許可リストで手動の依頼がスキップされたとき:** CheckRun を応答に数えないので、`skipped` ではなく `timed-out` になる。
-   **PR に予算超過のコメントがすでにあるときの手動の依頼:** 予算超過のコメントは、自動のレビューでは PR ごとに 1 件しか投稿されなかった（[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.3、#1101）。手動の依頼でも同じとは限らない。push のときに予算を超えてコメントが先に投稿された PR では、後の手動の依頼に新しいコメントが付かず、`rate-limited` ではなく `timed-out` になりうる。コメントの作成の時刻が依頼より前なら応答に数えない（AC-05・AC-06）。予算を超えた状態を作って観測するのは、割り当てを使い切る必要があり、割に合わないためである。
-   **依頼から 15 分を過ぎて届いた候補:** 応答に数えず、依頼は `timed-out` になる。利用者は依頼し直し、割り当てをもう一度使う（「要件定義の際に決めたこと」の 7）。
-   **誤って `sourcery-ai` ラベルが付いた PR:** 自動のレビューが依頼から 15 分以内に `linked_issues` のコメントを編集するか PR レビューを投稿すると、手動の依頼の完了と区別できない（「要件定義の際に決めたこと」の 8）。
-   **issue を参照しない PR:** `linked_issues` のコメントが作られるかは未観測である。作られないときは、指摘のない完了は PR レビューを残さないので `timed-out` になる。
-   **最新でない依頼の `linked_issues` のコメント:** API が返すのは最後の編集の時刻だけなので、後の実行がコメントを編集すると、前の依頼はその候補を失う。前の依頼の完了の印が欠け、`LAST_REVIEWED` が実際より前になりうる。レビュー済みを広げる向きには働かない。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

本書の時刻はすべて GitHub の API が返す時刻（秒の精度）である。「15 分」は `reviewWaitLimit`（`review_state.go:65`）の値である。

#### F-001: `linked_issues` のコメントを手動の依頼で確かめる観測

既存の `linked_issues` のコメントと `Sourcery review` CheckRun がある PR への手動の依頼で、Sourcery AI が残すものを観測し、[observations.md](observations.md) の 2 章に記録する。観測は `02_architecture.md` を書く前に行う。

**Acceptance Criteria**:

-   **AC-01:** 観測した依頼について、次の値が記録されている。
    -   依頼のコメントの URL と作成の時刻（UTC）。AC-02 と AC-03 は、後のできごとをこの時刻を基準に分ける。
    -   依頼のコメントの著者の種類（`User`）と著者名（利用者のアカウント）。観測の PR とコミットを作るのも、依頼を投稿するのも利用者である。
    -   依頼の時点の PR の head、そこにあった `Sourcery review` CheckRun（開始と完了の時刻）、`linked_issues` のコメントの作成と最後の編集の時刻。
-   **AC-02:** 依頼から少なくとも 15 分のあいだに `sourcery-ai[bot]` が投稿または変更したものが、UTC の時刻とともに記録されている。対象は次のものである。
    -   会話コメント: 作成と編集の時刻（`userContentEdits`）、1 行目。`linked_issues` のコメントでは、AC-07 の形の行が示すコミットも記録する。
    -   PR レビュー: `state`、`commit_id`、`submitted_at`、本文が空か
    -   依頼のコメントへの反応
    -   head の CheckRun: `status`、`conclusion`、`title`、開始と完了の時刻
-   **AC-03:** 観測の結果が、次のどれに当たるかとともに記録されている。
    -   PR レビューについては、あったかどうかと、本文が空かを記録し、本文の中身は読まない。
    -   PR レビューがあることを、指摘があることとはみなさない。「New gaps」だけの PR レビューもあるためである（[observations.md](observations.md) の 1.1 の #1092・#1096）。指摘のない完了を確かめたと記録するのは、依頼の後に本文の空でない PR レビューがなかったときだけとし、PR レビューがあったときは、指摘の有無は分からないと記録する。
    -   `linked_issues` のコメントが編集されたときは、その時刻から同じコミットへの PR レビューまでの間隔（PR レビューがなければ、ないこと）を記録する。AC-08 の猶予の長さを決める根拠である。
    1.  `linked_issues` のコメントが依頼の後に編集され、AC-07 の形の行が依頼の時点の head を示した。
    2.  `linked_issues` のコメントが編集されなかったか、行が AC-07 の形に合わなかったか、別のコミットを示した。
    3.  観測ができなかった（予算超過、15 分のあいだに何も投稿されなかった、など）。
-   **AC-04:** 結果が 1 でないときは、`02_architecture.md` を書かず、本書の AC-05 から AC-12 を見直す。結果が 3 のときは、利用者が観測をやり直すか、見直すかを決める。

#### F-002: Sourcery AI の応答を決まった形の会話コメントと PR レビューから選ぶ

Sourcery AI の依頼の応答を、`sourcery-ai[bot]` の決まった形の会話コメントと PR レビューから選ぶ。`Sourcery review` CheckRun は応答に数えない。

**Acceptance Criteria**:

-   **AC-05:** Sourcery AI の応答の候補は、著者の種類が `Bot`、著者名が `sourcery-ai[bot]` の次のものに限る。
    1.  `linked_issues` のコメント: 本文の 1 行目（末尾の CR を 1 つ除いたもの）が `<!-- Generated by sourcery-ai[bot]: start linked_issues -->` にバイトで一致する会話コメント。時刻は `updated_at`（作成の後に編集がなければ作成の時刻と同じ）とする。完了の候補である。
    2.  PR レビュー: `submitted_at` があり、本文が空でないもの。時刻は `submitted_at` とする。完了の候補である。
    3.  予算超過のコメント: 1 行目が予算超過の形（AC-14）に合う会話コメント。時刻は作成の時刻とする。割り当て切れの候補である。

    `Sourcery review` CheckRun、本文の空の PR レビュー、ほかの会話コメント（レビューガイドなど）は、応答の候補にしない。
-   **AC-06:** 依頼の応答は、候補のうち次の条件をすべて満たすものの中で、時刻がもっとも早いものである。
    -   時刻が、依頼の作成の時刻より後である。
    -   時刻が、依頼の作成から 15 分以内である。
    -   最新でない依頼では、時刻が次の依頼の最後の更新の時刻より前である。

    条件を満たす候補がなければ、応答はない。
-   **AC-07:** `linked_issues` のコメントが示すコミットは、本文の 2 行目以降の行（LF で分け、各行の末尾の CR を 1 つ除いたもの）のうち、次の形にバイトで一致する行が示す 40 桁の 16 進である（[observations.md](observations.md) の 1.2）。
    -   形: `Checked at commit [<7 桁>](https://github.com/<owner>/<repo>/commit/<40 桁>)`。
    -   `<owner>` と `<repo>` は、`review-state` が読む PR のリポジトリの名前である。`<7 桁>` と `<40 桁>` は小文字の 16 進で、`<7 桁>` は `<40 桁>` の先頭 7 桁である。
    -   この形の行が 1 行もないとき、または示す 40 桁の 16 進が行によって違うときは、コミットを示さないとする。
-   **AC-08:** 次のとき、状態を `completed` とし、完了の印を出す。
    -   応答が `linked_issues` のコメントで、AC-07 で示すコミットが PR のコミット一覧にあり、さらに次のどちらかを満たす。完了の印は、そのコミット、依頼の URL、コメントの URL、完了の時刻としてのコメントの時刻を示す。
        -   依頼の後に、同じコミットへの、AC-05 の 2 に当たる PR レビュー（著者が `sourcery-ai[bot]` の Bot で、本文が空でないもの）が届いている。
        -   コメントの時刻から猶予の時間が過ぎている。
    -   応答が PR レビューで、`state` が `COMMENTED`（観測した値）であり、`commit_id` が PR のコミット一覧にある。完了の印は、`commit_id` のコミット、依頼の URL、PR レビューの URL、完了の時刻としての `submitted_at` を示す。

    どちらの場合も、依頼の後に出た同じコミットへの PR レビューがあれば、完了の印にその URL を示す（`review_state.go:1495-1510` の今の規則と同じ）。

    `linked_issues` のコメントが応答で、上の 2 つのどちらもまだ満たさないあいだは、依頼から 15 分を過ぎていても、状態を `waiting` とし、完了の印を出さない。
    -   理由: Sourcery AI は、PR レビューを投稿する前に `linked_issues` のコメントを編集する（#1254 では 1 秒前。[observations.md](observations.md) の 1.1）。その間に `completed` とすると、`/runpr` は PR レビューの指摘を読まずに進む。指摘のない完了は PR レビューを残さないので、PR レビューを待つだけでは完了しない。
    -   猶予の長さは、F-001 の記録（AC-03 の間隔）に基づいて設計が決める。観測した間隔より長くする。
-   **AC-09:** 次のときは、状態を `unrecognized` とし、完了の印を出さない。
    -   応答が `linked_issues` のコメントで、AC-07 でコミットを示さないか、示すコミットが PR のコミット一覧にない。
    -   応答が PR レビューで、`state` が `COMMENTED` でないか、`commit_id` が `null` であるか PR のコミット一覧にない。
-   **AC-10:** もっとも早い時刻（同じ秒）の候補が 2 件以上あるとき、次の扱いとする。
    -   どれも完了の候補で、AC-08 を満たし、同じコミットを示すときは、競わない。状態を `completed` とし、そのコミットの完了の印を 1 つ出す。
    -   それ以外のときは、状態を `indeterminate`、理由を `competing-runs` とする。競う候補の URL を出力し、完了の印は出さない。
-   **AC-11:** 最新の依頼に応答がないとき、状態は依頼から 15 分までは `waiting`、それを過ぎると `timed-out` である。例: PR #1254 の並び（push のときの CheckRun の後に 01:44:12Z に依頼し、01:49:11Z に `linked_issues` のコメントが作られ、01:49:12Z に PR レビュー）では、01:49:11Z から 01:49:12Z のあいだは `waiting`（AC-08 の猶予の中）で、01:49:12Z の後に `completed` になり、`29587ae7` を示し PR レビューの URL を添えた完了の印が出る。
-   **AC-12:** 最新でない依頼も、AC-06 から AC-10 と同じ規則で応答を選ぶ。完了の印を出すのは、依頼が編集されておらず、かつ AC-08 または AC-10 の 1 つ目で `completed` になるときだけである。最新の依頼が編集されているときに `indeterminate`（理由 `edited-request`）とする規則は変えない（`review_state.go:1266-1269`）。
-   **AC-13:** 出力には、PR レビューと会話コメントの本文を含めない。出すのは、状態、SHA、URL、時刻などの決まった値だけである。

#### F-003: 予算超過を割り当て切れとする

依頼の後に Sourcery AI が出した 7 日間の予算超過のコメントを、割り当て切れの応答とする。

**Acceptance Criteria**:

-   **AC-14:** 会話コメントの本文の 1 行目（末尾の CR を 1 つ除いたもの）が、`gh` が認証しているアカウント（依頼のコメントを選ぶのと同じアカウント）の名前を入れた次の形にバイトで一致するとき、予算超過の形に合うとする: `Sorry @<アカウント>, you've used your own review budget of <文字数> diff characters for the last 7 days.`。`<文字数>` は ASCII の数字とカンマからなり、数字で始まり数字で終わる（`fixprguard mentions` の照合と同じ形。`mentions.go:489-510`、[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.1・2.3）。
-   **AC-15:** 予算超過のコメントが依頼の応答（AC-06）になったとき、状態を `rate-limited` とし、完了の印を出さない。出力にはコメントの URL を示す。

#### F-004: CodeRabbit の応答に開始の上限を設ける（#1131）

CodeRabbit の依頼の応答を、依頼から 15 分以内の候補に限る。応答の元を CheckRun のままにするか、PR レビューも候補にするかは設計で決める（[design_handoff.md](design_handoff.md) の H-03）が、どちらでも選び方は次の AC による。

**Acceptance Criteria**:

-   **AC-16:** CodeRabbit の依頼の応答は、最新の依頼も含めて、CodeRabbit の応答の候補のうち AC-06 の 3 つの条件をすべて満たすものの中で、時刻がもっとも早いものである。
    -   CheckRun: 今と同じ種類の CheckRun を候補とし、時刻は開始の時刻とする。
    -   PR レビュー（設計が H-03 で候補にするときだけ）: 著者が CodeRabbit の GitHub App で、`submitted_at` があり、本文が空でないものに限る。時刻は `submitted_at` とする。本文の空の PR レビューは、スレッドへの返信であるため候補にしない（AC-05 と同じ）。`completed` と `unrecognized` の規則は、AC-08・AC-09 の PR レビューの規則と同じにする。

    CheckRun だけを候補にするときは、数える CheckRun の種類と、競うときの規則は変えない（`review_state.go:1356-1393`）。PR レビューも候補にするときは、同じ秒の候補を AC-10 と同じ規則で扱う。
-   **AC-17:** 依頼から 15 分以内の候補がないとき、最新の依頼の状態は 15 分を過ぎると `timed-out` になる。その後に始まって `Finished` で終わった CheckRun や、その後に届いた PR レビューがあっても、`completed` にはならず、完了の印も出さない（#1131 の並び）。

#### F-005: プロトコル番号と文書の追随

**Acceptance Criteria**:

-   **AC-18:** `fixprguard` のプロトコル番号は、`origin/main` の値に 1 を足した値である（今の値は `internal/fixprguard/types.go:21`）。`fixprguard` を呼ぶコマンド定義とガイドが書く `--protocol` の値は、すべてその値である。
-   **AC-19:** `.claude/commands/runpr.md` は、`review-state` が各プロファイルで出しうる状態だけを、止まる条件と要約の行で扱う。
    -   Sourcery AI が出しうる状態は、`none`・`waiting`・`completed`・`rate-limited`・`unrecognized`・`timed-out`・`indeterminate`・`unreadable` である。`skipped` は出ないので、要約の行の `スキップ` を Sourcery AI については外す。
    -   CodeRabbit が出しうる状態は変わらない。
    -   Sourcery AI の `rate-limited` は割り当て切れとして示す。
    -   Sourcery AI の完了の印は、CodeRabbit の完了の印と同じく `LAST_REVIEWED` に数える。
-   **AC-20:** `/runpr` は、Sourcery AI の手動の依頼が止まったときの案内で、ラベル許可リストのラベルを付けないよう示す（今の `runpr.md:1397` の警告）。`skipped` の行を外しても、この案内は残す。
-   **AC-21:** 次の文書が、本書の規則と一致している。
    -   `docs/dev/guides/fixprguard_guide.md` の `review-state` の節
    -   ADR-0013 の全体（決定、採らなかった案、結果、受け入れた危険）
    -   `docs/translation_glossary.md` の「完了の印」
-   **AC-22:** `CLAUDE.md` の「Declare, don't infer」の `fixprguard review-state` の例外が、次のものを範囲に含む。範囲・理由・境界の書き方は、今の例外と同じ形にする。
    -   PR レビューの `state` の比較と、本文が空かの判定
    -   会話コメントの 1 行目と、`linked_issues` のコメントの形・予算超過の形の比較
    -   `linked_issues` のコメントの 2 行目以降と、AC-07 の形の比較

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   N/A。読み取る API は今と同じ一覧（会話コメント、PR レビュー、PR のコミット）で、件数の上限も変えない（`review_state.go:68-73`）。

### 4.2. セキュリティ (Security)

-   **`docs/dev/security.md` の適用:** N/A。条件付きのガイドの条件（外部コマンドの `yt-dlp`、API キー、キャッシュ、LLM API、プロンプトや記事に入る信頼しないテキスト）のどれにも当たらない。
-   **信頼しない入力:** PR レビューと会話コメントは信頼しない入力として読む（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。境界は次の 2 つである。
    -   **`pulls/<n>/reviews` の各要素:**
        -   使うメンバー: `user`（`login`・`type`）、`state`、`commit_id`、`submitted_at`、`body`、`html_url`。
        -   受け入れる形: `user` は `null`（消されたアカウント）か、`login` と `type` の文字列を持つオブジェクト。`state` は必須の文字列。`commit_id` は文字列か `null`。`submitted_at` は RFC 3339 の時刻か `null` か欠落。`body` は空でもよい文字列で、空かどうかだけを使う。`html_url` は今のコメントの URL の検査に合う URL。
        -   一覧のすべての要素に適用する規則: 使うメンバーがない要素や型の違う要素が 1 つでもあれば、人の PR レビューでも、読み取り全体を拒否する。
        -   拡張を許すメンバー: これら以外のメンバーは、GitHub が足しうるものとして読まずに受け入れる。
    -   **`issues/<n>/comments` の各要素:**
        -   使うメンバー: `id`、`user`（`login`・`type`）、`body`、`created_at`、`updated_at`、`html_url`。
        -   受け入れる形: 今と同じく、`id` は正の整数、`user` は上と同じ、`body` は空でもよい文字列、`created_at` と `updated_at` は RFC 3339 の時刻、`html_url` は今のコメントの URL の検査に合う URL（`review_state.go:719-760`）。
        -   本文の扱い: 本文は、1 行目と、`linked_issues` のコメントの 2 行目以降だけを、決まった形とバイトで比べ、直さない。
        -   拡張を許すメンバー: ほかのメンバーは、上と同じく読まずに受け入れる。
-   **拒否:** 次の入力は直さずに拒否し、状態を `unreadable`（理由 `rejected`）とする。部分の結果は出さない。
    -   使うメンバーの重複
    -   型の違い
    -   UTF-8 でないバイト
    -   対になっていないサロゲートのエスケープ（`\ud800` など。標準ライブラリは U+FFFD に置き換える）
    -   1 つの値の後に続くデータ
-   **上限:** 件数と応答の大きさの上限は今と同じで、超えたときは `unreadable`（理由 `limit`）とする。
-   **本文を出さない:** 出力に本文を含めない（AC-13）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   待つ時間の上限（15 分）は変えない。応答の選び方の上限も同じ値を使う（AC-06、AC-16）。

### 4.4. 互換性 (Compatibility)

-   プロトコル番号を上げるので、古い `fixprguard` は新しい `--protocol` を拒否する。利用者は、マージの後に `main` から入れ直す（`make install-fixprguard`）。

### 4.5. 保守性 (Maintainability)

-   応答の型は CheckRun に限らない形にし、Codex のような別の応答の元を足すときに、状態の規則（AC-06・AC-10・AC-11）を変えずに済むようにする（issue #1255）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   **観測:** F-001 の観測では、観測の PR とコミットを作るのも、依頼のコメントを投稿するのも利用者である（0122 の観測と同じ。[0122 要件定義書](../0122_sourcery_trusted_reviewer/01_requirements.md) の AC-02）。エージェントは読み取りだけの `gh api` で記録し、利用者の承認を得て実行する。
-   **プロトコル番号:** 本書を含むタスクの文書には、上げた後の番号を書かず、「`main` の値 + 1」と書く（`CLAUDE.md` の「Protocol numbers」）。
-   **方針の例外:** `CLAUDE.md` の「Declare, don't infer」は、呼び出し側が渡す文字列の中身で振る舞いを選ばないことを求める。本書は、`fixprguard review-state` の例外（`CLAUDE.md` の「Exception: `fixprguard review-state`」）の範囲を広げる（AC-22）。
    -   理由: PR レビューの `state` と本文、会話コメントの本文は、レビュアーのサービスが書く外部の値で、型で表せないためである。完了と予算超過の知らせを、ほかの投稿と見分けることが、判定の目的である。
    -   境界: 決まった値や形とバイトで比べ、合わないものは完了とせず、直さない。

## 6. 用語集 (Glossary)

-   **応答:** 1 つの手動の依頼に対して `fixprguard review-state` が選ぶ、レビュアーの投稿または CheckRun。依頼の状態は応答から決まる。
-   **完了の印:** 用語は `docs/translation_glossary.md` に従う。このタスクの後は、完了の印は CheckRun の値に限らず、Sourcery AI の会話コメントや PR レビューの値も示しうる（AC-21 で定義を改める）。
-   **`linked_issues` のコメント:** Sourcery AI がレビューの実行のたびに作成または編集する会話コメント。1 行目と、レビューしたコミットを示す行の形は AC-05 と AC-07 にある。
-   **予算超過のコメント:** Sourcery AI が 7 日間の予算を使い切ったときに投稿する会話コメント。1 行目の形は AC-14 にある。
-   ほかの用語は `docs/translation_glossary.md` と統一する。

## 変更履歴

- 2026-12-01 承認（isseis、#1258）
