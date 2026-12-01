# 要件定義書：fixprguard review-state が Sourcery AI の手動の PR レビューの完了を CheckRun によらずに判定する

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** このドキュメントは、`fixprguard review-state` が手動の PR レビューの依頼ごとに選ぶ応答の要件を定義する。Sourcery AI の応答は、CheckRun ではなく、依頼の後に Sourcery AI の GitHub App が出した PR レビューと決まった形の会話コメントから選ぶ。あわせて、CodeRabbit の応答にも、始まった時刻の上限を設ける。

**対応 issue:** [#1255](https://github.com/isseis/yt2column/issues/1255)

**関連 issue:**

-   [#1131](https://github.com/isseis/yt2column/issues/1131): 時間切れの後に始まった CheckRun を、最新の依頼の応答として数えてしまう不具合。このタスクで扱う（「要件定義の際に決めたこと」の 5）。
-   [#1107](https://github.com/isseis/yt2column/issues/1107): Codex を戻す。このタスクの切り出し元である。
-   [#1104](https://github.com/isseis/yt2column/issues/1104): 親の issue である。

**背景:**

`fixprguard review-state` は、手動の PR レビューの依頼のコメントごとに、その依頼の応答を選ぶ。応答（6 節）から、完了・割り当て切れなどの状態を決め、完了したときに完了の印を出す。

-   **今の応答の選び方:** CodeRabbit も Sourcery AI も、依頼の後に始まった最初の CheckRun を応答とする（`internal/fixprguard/review_state.go:1345-1393` の `responseOf`）。Sourcery AI だけは、依頼から 15 分（`reviewWaitLimit`、`review_state.go:65`）を過ぎて始まった CheckRun を数えない（`review_state.go:1362-1364`）。
-   **時間切れ:** 応答がないまま 15 分を過ぎると、状態は `timed-out` になる（`review_state.go:1298-1301`）。
-   **PR レビューの役目:** Sourcery AI の PR レビュー（`pulls/<n>/reviews`）は、完了の印にレビューの URL を添えるためだけに読んでいる（`review_state.go:1204-1243` の `readReviews`、`review_state.go:1495-1510` の `markerFor`）。
-   **前提にした観測:** 0122 では、CheckRun がまだないコミットへの依頼に新しい `Sourcery review` CheckRun が付くことを観測した（PR #1094、[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.1「手動依頼の順序」）。既存の CheckRun があるコミットへの依頼は、同じ 2.1 で「未観測」としていた。

PR #1254（head `29587ae7`、2026-12-01）で、既存の CheckRun があるコミットへの手動の依頼を観測した（issue #1255 の「観測」）。

-   **CheckRun:** 依頼の後に新しい CheckRun は作られず、既存の CheckRun の時刻も変わらなかった。
-   **PR レビュー:** 依頼の 5 分後に `sourcery-ai[bot]` が PR レビュー（`COMMENTED`、`commit_id` は head）を投稿した。

0138 以後は push のたびに `Sourcery review` CheckRun ができるので、手動の依頼はいつも既存の CheckRun があるコミットへの依頼になる。そのため、今の判定では応答が見つからず、状態は 15 分で `timed-out` になる。PR レビューが届いていても、完了の印は付かない。これはコードを読んだ結果の判断であり（`review_state.go:1298-1301`・`1356-1393`）、`review-state` を実行しては確かめていない（issue #1255 の「起こること」）。

**この文書が決めること:**

-   Sourcery AI の応答の元と選び方
-   予算超過のコメントの扱い
-   指摘なしの完了を観測する要件と、観測の結果による扱い
-   CodeRabbit の応答に設ける開始の上限
-   プロトコル番号を上げることと、文書の追随

**`02_architecture.md` に残すこと:**

-   応答の型の形（CheckRun に限らない型。Codex を戻すときにも使える形）
-   出力の JSON の形
-   読み取りの順序
-   `autoReview` の扱い
-   CodeRabbit の応答の元を変えるか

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
2.  **指摘なしの完了の観測:** このタスクの中で、設計の前に観測する（F-001）。指摘なしの完了を示す値が見つからないか、見つかっても AC-16 の条件を満たさないときは、PR レビューのない終わり方を `timed-out` とする（F-004）。
    -   理由: 指摘なしの完了で Sourcery AI が何を残すかは、未観測である。0122 の観測 2.2 では、指摘なしの自動の PR レビューは PR レビューを作らなかったが、これは CheckRun が新しく作られた場合の観測である。確かめずに推測で規則を決めないために観測する。観測するまでは安全側（時間切れ）に倒す。観測を設計の前に置くのは、設計が観測の値に基づけるようにするためである。
    -   採らなかった案: 観測せずに、いつも `timed-out` とする。要件定義の前に観測する。実装の前に観測する。
    -   ADR: ADR-0013 を更新する（下の 3 と同じ論点）。
3.  **Sourcery AI の応答の選び方:** 依頼の後の最初の PR レビューまたは決まった形の会話コメントとする（F-002）。
    -   選び方: 依頼の後に投稿され、依頼から 15 分以内で、次の依頼より前のもののうち、最初のものを応答とする。同じ秒に 2 件以上あるときは、どれも選ばず、状態を `indeterminate` とする。
    -   CheckRun: Sourcery AI では、CheckRun を応答に数えない。
    -   理由: 今の CheckRun の規則（依頼の後、次の依頼より前、15 分以内の最初のもの）と同じ形にすると、規則が 1 つで済み、Codex を戻すときにも使えるためである。CheckRun を数え続けると、push のときにできた CheckRun が依頼の後に始まった場合に、PR レビューより先にそれが応答に選ばれ、2 つの元のどちらで決まったかが入力の時刻で変わる。
    -   採らなかった案: PR レビューに加えて、新しい CheckRun も応答に数える。
    -   ADR: ADR-0013 を更新する。レビュー済みの判定の規則を変え、Sourcery AI と CodeRabbit の両方に効くためである。
4.  **予算超過のコメント:** 依頼の後の予算超過のコメントは、割り当て切れ（`rate-limited`）の応答とする（F-003）。
    -   理由: 時間切れを 15 分待たずに、割り当て切れとすぐ分かるためである。`/runpr` は `rate-limited` をすでに扱っている（`.claude/commands/runpr.md:507-510`）。手動の依頼に予算超過のコメントだけが返ることは PR #1143 で観測済みで（[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.1）、1 行目の形も観測済みである（同 2.3）。照合は `fixprguard mentions` がすでに持つ（`internal/fixprguard/mentions.go:489-510`）。
    -   採らなかった案: 今どおりコメントを読まずに、`timed-out` とする。
    -   ADR: ADR-0013 を更新する。
5.  **#1131:** このタスクで扱う。CodeRabbit の応答にも、依頼から 15 分の開始の上限を設ける（F-005）。
    -   理由: 応答の選び方をこのタスクで作り直すので、同じ関数を 2 度変えずに済み、プロトコル番号を上げるのも 1 回で済むためである。上限を設けると、15 分を過ぎて始まった正当なレビューは数えられない。その依頼は `timed-out` になり、利用者は依頼し直す。
    -   採らなかった案: #1131 を別のタスクに残す。
    -   ADR: ADR-0013 を更新する。CodeRabbit の応答の選び方を変えるためである。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   既存の CheckRun があるコミットへの Sourcery AI の手動の依頼が、PR レビューで終わったときに完了と判定されること。
-   Sourcery AI の予算超過が、時間切れではなく割り当て切れと判定されること。
-   依頼から 15 分を過ぎて始まった CheckRun が、CodeRabbit の依頼の応答に数えられないこと。

### 2.2. スコープ (In Scope)

-   `fixprguard review-state` の応答の選び方と状態の規則の変更（Sourcery AI と CodeRabbit）
-   指摘なしの完了の観測と、その記録（`observations.md`）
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
-   **PR のサイズの上限で Sourcery AI がスキップしたときの判定:** 手動の依頼でスキップしたときに何が残るかは未観測である。CheckRun だけを応答とするなら、応答が見つからず `timed-out` になる。この扱いは受け入れる。
-   **PR に予算超過のコメントがすでにあるときの手動の依頼:** 予算超過のコメントは、自動の PR レビューでは PR ごとに 1 件しか投稿されなかった（[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.3、#1101）。手動の依頼でも同じとは限らない。push のときに予算を超えてコメントが先に投稿された PR では、後の手動の依頼に新しいコメントが付かず、`rate-limited` ではなく `timed-out` になりうる。コメントの作成の時刻が依頼より前なら応答に数えない（AC-05・AC-06）。この扱いは受け入れる。予算を超えた状態を作って観測するのは、割り当てを使い切る必要があり、割に合わないためである。
-   **依頼から 15 分を過ぎて届いた Sourcery AI の PR レビュー:** 応答に数えず、依頼は `timed-out` になる。利用者は依頼し直し、割り当てをもう一度使う。この扱いは受け入れる（CodeRabbit と同じ。「要件定義の際に決めたこと」の 5）。
-   **誤って `sourcery-ai` ラベルが付いた PR:** 自動のレビューが依頼から 15 分以内に PR レビューを投稿すると、手動の依頼の完了と区別できない。通常の PR にラベルを付けない運用を前提に受け入れる（ADR-0013 の「受け入れた危険」と同じ前提）。
-   **ラベル許可リストで手動の依頼がスキップされたとき:** CheckRun を応答に数えないので、`skipped` ではなく `timed-out` になる。この扱いは受け入れる。
-   **Sourcery 側のラベル許可リストの設定:** 変えない。
-   **0138 の要件定義書の記述:** 0138 の要件定義書は、ラベルのない PR の push のときの CheckRun を `skipped` としている。PR #1254 ではこれと違い、`success`・`✅ Completed successfully` だった。0138 の要件定義書はタスクの記録なので直さない。違いは本書の背景と ADR-0013 の経緯に残す。
-   **CodeRabbit の応答の元（CheckRun）を変えること:** 変えるかは設計で決める（issue #1255、[design_handoff.md](design_handoff.md) の H-03）。本書は、CodeRabbit について開始の上限（F-005）だけを求める。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

本書の時刻はすべて GitHub の API が返す時刻（秒の精度）である。「15 分」は `reviewWaitLimit`（`review_state.go:65`）の値である。

#### F-001: 指摘なしの完了の観測

既存の `Sourcery review` CheckRun があるコミットへの手動の依頼が指摘なしで終わったとき、Sourcery AI が残すものを観測し、タスクのディレクトリの `observations.md` に記録する。観測は `02_architecture.md` を書く前に行う。

**Acceptance Criteria**:

-   **AC-01:** `observations.md` には、観測した依頼について次の値が記録されている。
    -   依頼のコメントの著者の種類（`User`）と著者名（利用者のアカウント）。観測の PR とコミットを作るのも、依頼を投稿するのも利用者である。
    -   依頼の時点で PR の head にあった `Sourcery review` CheckRun（id、開始と完了の時刻）。
-   **AC-02:** 依頼から少なくとも 15 分のあいだに `sourcery-ai[bot]` が投稿または変更したものが、UTC の時刻とともに記録されている。対象は次のものである。
    -   会話コメント: 作成と更新の時刻、1 行目
    -   PR レビュー: `state`、`commit_id`、`submitted_at`
    -   行コメントの件数
    -   head の CheckRun: `status`、`conclusion`、`title`、開始と完了の時刻
    -   PR の説明が変わったかどうか

    記録は読み取りだけの `gh api` で取る。
-   **AC-03:** 観測したレビューに指摘があったかどうかが、本文を読まずに AC-02 の値（PR レビューの有無と行コメントの件数）から記録されている。指摘があったときは、利用者の承認のもと、別の PR かコミットでもう 1 回だけ観測する。次のときは、指摘なしの完了を「未観測」と記録する。
    -   2 回とも指摘があった。
    -   利用者が 2 回目を承認しなかった。
    -   観測が予算超過で終わった。
    -   依頼から 15 分のあいだに Sourcery AI が何も投稿しなかった。
-   **AC-04:** 指摘なしの完了を示しうる値のそれぞれについて、次の 2 点が記録されている。
    -   本文の 1 行目より後を読まずに、その値を見分けられるか（決まった 1 行目、またはメンバーの値で見分けられるか）
    -   レビューしたコミットを API の値で示すか

#### F-002: Sourcery AI の応答を PR レビューと会話コメントから選ぶ

Sourcery AI の依頼の応答を、`sourcery-ai[bot]` の PR レビューと決まった形の会話コメントから選ぶ。`Sourcery review` CheckRun は応答に数えない。

**Acceptance Criteria**:

-   **AC-05:** Sourcery AI の応答の候補は、次のものに限る。
    1.  PR レビュー: 著者の種類が `Bot`、著者名が `sourcery-ai[bot]` で、`submitted_at` があるもの。時刻は `submitted_at` とする。
    2.  会話コメント: 同じ著者のもので、1 行目が予算超過の形に合うもの（F-003）。時刻は作成の時刻とする。
    3.  指摘なしの完了を示す値: F-004 で応答に数えると決まったときだけ、候補にする。

    `Sourcery review` CheckRun は、依頼の前のものも後のものも、応答の候補にしない。
-   **AC-06:** 依頼の応答は、候補のうち次の条件をすべて満たすものの中で、時刻がもっとも早いものである。
    -   時刻が、依頼の作成の時刻より後である。
    -   時刻が、依頼の作成から 15 分以内である。
    -   最新でない依頼では、時刻が次の依頼の最後の更新の時刻より前である。

    条件を満たす候補がなければ、応答はない。
-   **AC-07:** もっとも早い時刻の候補が 2 件以上あるとき（同じ秒）は、状態を `indeterminate`、理由を `competing-runs` とする。競う候補の URL を出力し、完了の印は出さない。
-   **AC-08:** 応答が PR レビューで、次の 2 つを満たすとき、状態を `completed` とし、完了の印を出す。
    -   `state` が `COMMENTED`（観測した値）である。
    -   `commit_id` が PR のコミット一覧にある。

    完了の印は、`commit_id` のコミット、依頼の URL、PR レビューの URL、完了の時刻としての `submitted_at` を示す。
-   **AC-09:** 応答が PR レビューで、次のどちらかに当たるときは、状態を `unrecognized` とし、完了の印を出さない。
    -   `state` が `COMMENTED` でない。
    -   `commit_id` が `null` であるか、PR のコミット一覧にない。
-   **AC-10:** 最新の依頼に応答がないとき、状態は依頼から 15 分までは `waiting`、それを過ぎると `timed-out` である。例: PR #1254 の並び（push のときの CheckRun の後に依頼し、5 分後に PR レビュー）では、PR レビューの投稿の後に `completed` になり、`29587ae7` を示す完了の印が出る。
-   **AC-11:** 最新でない依頼も、AC-06 から AC-09 と同じ規則で応答を選ぶ。完了の印を出すのは、依頼が編集されておらず、かつ AC-08 または AC-16 を満たすときだけである。最新の依頼が編集されているときに `indeterminate`（理由 `edited-request`）とする規則は変えない（`review_state.go:1266-1269`）。
-   **AC-12:** 出力には、PR レビューと会話コメントの本文を含めない。出すのは、状態、SHA、URL、時刻などの決まった値だけである。

#### F-003: 予算超過を割り当て切れとする

依頼の後に Sourcery AI が出した 7 日間の予算超過のコメントを、割り当て切れの応答とする。

**Acceptance Criteria**:

-   **AC-13:** 会話コメントが次の条件をすべて満たすとき、予算超過の形に合うとする。
    -   著者の種類が `Bot`、著者名が `sourcery-ai[bot]` である。
    -   本文の 1 行目（末尾の CR を 1 つ除いたもの）が、`gh` が認証しているアカウント（依頼のコメントを選ぶのと同じアカウント）の名前を入れた次の形にバイトで一致する: `Sorry @<アカウント>, you've used your own review budget of <文字数> diff characters for the last 7 days.`。`<文字数>` は ASCII の数字とカンマからなり、数字で始まり数字で終わる（`fixprguard mentions` の照合と同じ形。`mentions.go:489-510`、[0122 の観測の記録](../0122_sourcery_trusted_reviewer/observations.md) の 2.1・2.3）。
-   **AC-14:** 予算超過の形に合う会話コメントが依頼の応答（AC-06）になったとき、状態を `rate-limited` とし、完了の印を出さない。出力にはコメントの URL を示す。
-   **AC-15:** `sourcery-ai[bot]` の会話コメントのうち、1 行目が予算超過の形に合わないもの（レビューガイド、`linked_issues` など）は、応答の候補にしない。

#### F-004: 指摘なしの完了の扱い

F-001 の観測の結果によって、指摘なしの完了の扱いを決める。

**Acceptance Criteria**:

-   **AC-16:** `observations.md` が指摘なしの完了を示す値を記録し、その値が次の条件をすべて満たすときに限り、その値を応答の候補（AC-05 の 3）とする。
    1.  `sourcery-ai[bot]`（著者の種類が `Bot`）が投稿または変更したものである。
    2.  決まった 1 行目、またはメンバーの値で見分けられ、本文の 1 行目より後を読まずに済む。
    3.  レビューしたコミットを API の値で示す。

    CheckRun の値は、この条件を満たしても候補にしない（AC-05）。条件を満たす値が応答に選ばれたときは、状態を `completed` とし、そのコミットを示す完了の印を出す。

    指摘なしの完了を示す値を候補にするときは、`02_architecture.md` に次の 5 点を決めて書く: 値の元、応答の時刻とするもの、同じ秒の扱い、完了の印が示す値、信頼しない入力の境界（使うメンバー、受け入れる形、拒否）。あわせて、設計の PR で本書の 4.2、AC-23、ADR-0013 を、その値に合わせて改める。
-   **AC-17:** AC-16 の条件を満たす値がないときは、PR レビューを残さずに指摘なしで終わった依頼は、AC-10 のとおり `timed-out` になる。完了の印は出さない。`02_architecture.md` は、AC-16 と AC-17 のどちらに当たるかを、観測の記録を引いて書く。

#### F-005: CodeRabbit の応答に開始の上限を設ける（#1131）

CodeRabbit の依頼の応答を、依頼から 15 分以内に始まった CheckRun に限る。

**Acceptance Criteria**:

-   **AC-18:** CodeRabbit の依頼の応答は、最新の依頼も含めて、次の条件をすべて満たす CheckRun の中で、もっとも早く始まったものである。
    -   依頼の作成の時刻より後に始まった。
    -   依頼の作成から 15 分以内に始まった。
    -   最新でない依頼では、次の依頼の最後の更新の時刻より前に始まった。

    数える CheckRun の種類と、競うときの規則は変えない（`review_state.go:1356-1393`）。
-   **AC-19:** 依頼から 15 分以内に始まった CheckRun がないとき、最新の依頼の状態は 15 分を過ぎると `timed-out` になる。その後に始まって `Finished` で終わった CheckRun があっても、`completed` にはならず、完了の印も出さない（#1131 の並び）。

#### F-006: プロトコル番号と文書の追随

**Acceptance Criteria**:

-   **AC-20:** `fixprguard` のプロトコル番号は、`origin/main` の値に 1 を足した値である（今の値は `internal/fixprguard/types.go:21`）。`fixprguard` を呼ぶコマンド定義とガイドが書く `--protocol` の値は、すべてその値である。
-   **AC-21:** `.claude/commands/runpr.md` は、`review-state` が各プロファイルで出しうる状態だけを、止まる条件と要約の行で扱う。
    -   Sourcery AI が出しうる状態は、`none`・`waiting`・`completed`・`rate-limited`・`unrecognized`・`timed-out`・`indeterminate`・`unreadable` である。`skipped` は出ないので、要約の行の `スキップ` を Sourcery AI については外す。
    -   CodeRabbit が出しうる状態は変わらない。
    -   Sourcery AI の `rate-limited` は割り当て切れとして示す。
    -   Sourcery AI の PR レビューによる完了の印は、CodeRabbit の完了の印と同じく `LAST_REVIEWED` に数える。
-   **AC-22:** 次の文書が、本書の規則と一致している。
    -   `docs/dev/guides/fixprguard_guide.md` の `review-state` の節
    -   ADR-0013 の全体（決定、採らなかった案、結果、受け入れた危険）
    -   `docs/translation_glossary.md` の「完了の印」
-   **AC-23:** `CLAUDE.md` の「Declare, don't infer」の `fixprguard review-state` の例外が、次の 2 つを範囲に含む。範囲・理由・境界の書き方は、今の例外と同じ形にする。
    -   PR レビューの `state` の比較
    -   会話コメントの 1 行目と予算超過の形の比較

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   N/A。読み取る API は今と同じ一覧（会話コメント、PR レビュー、PR のコミット）で、件数の上限も変えない（`review_state.go:68-73`）。

### 4.2. セキュリティ (Security)

-   **`docs/dev/security.md` の適用:** N/A。条件付きのガイドの条件（外部コマンドの `yt-dlp`、API キー、キャッシュ、LLM API、プロンプトや記事に入る信頼しないテキスト）のどれにも当たらない。
-   **信頼しない入力:** PR レビューと会話コメントは信頼しない入力として読む（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。境界は次の 2 つである。
    -   **`pulls/<n>/reviews` の各要素:**
        -   使うメンバー: `user`（`login`・`type`）、`state`、`commit_id`、`submitted_at`、`html_url`。
        -   拡張を許すメンバー: これら以外のメンバーは、GitHub が足しうるものとして読まずに受け入れる。
        -   受け入れる形: `user` は `null`（消されたアカウント）か、`login` と `type` の文字列を持つオブジェクト。`state` は必須の文字列。`commit_id` は文字列か `null`。`submitted_at` は RFC 3339 の時刻か `null` か欠落。`html_url` は今のコメントの URL の検査に合う URL。
        -   一覧のすべての要素に適用する規則: `state` がない要素や型の違う要素が 1 つでもあれば、人の PR レビューでも、読み取り全体を拒否する。
    -   **`issues/<n>/comments` の各要素:**
        -   使うメンバー: `id`、`user`（`login`・`type`）、`body`、`created_at`、`updated_at`、`html_url`。
        -   受け入れる形: 今と同じく、`id` は正の整数、`user` は上と同じ、`body` は空でもよい文字列、`created_at` と `updated_at` は RFC 3339 の時刻、`html_url` は今のコメントの URL の検査に合う URL（`review_state.go:719-760`）。
        -   本文の扱い: 本文は 1 行目だけを決まった形とバイトで比べ、直さない。
        -   拡張を許すメンバー: ほかのメンバーは、上と同じく読まずに受け入れる。
-   **拒否:** 次の入力は直さずに拒否し、状態を `unreadable`（理由 `rejected`）とする。部分の結果は出さない。
    -   使うメンバーの重複
    -   型の違い
    -   UTF-8 でないバイト
    -   1 つの値の後に続くデータ
-   **上限:** 件数と応答の大きさの上限は今と同じで、超えたときは `unreadable`（理由 `limit`）とする。
-   **本文を出さない:** 出力に本文を含めない（AC-12）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   待つ時間の上限（15 分）は変えない。応答の選び方の上限も同じ値を使う（AC-06、AC-18）。

### 4.4. 互換性 (Compatibility)

-   プロトコル番号を上げるので、古い `fixprguard` は新しい `--protocol` を拒否する。利用者は、マージの後に `main` から入れ直す（`make install-fixprguard`）。

### 4.5. 保守性 (Maintainability)

-   応答の型は CheckRun に限らない形にし、Codex のような別の応答の元を足すときに、状態の規則（AC-06 から AC-10）を変えずに済むようにする（issue #1255）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   **観測:** F-001 の観測では、依頼のコメントを利用者が投稿する。エージェントは、メンションを含むコメントを投稿しない（`CLAUDE.md` の「Tool Execution Safety」、ADR-0015）。読み取りだけの `gh api` は、利用者の承認を得て実行する。
-   **プロトコル番号:** 本書を含むタスクの文書には、上げた後の番号を書かず、「`main` の値 + 1」と書く（`CLAUDE.md` の「Protocol numbers」）。
-   **方針の例外:** `CLAUDE.md` の「Declare, don't infer」は、呼び出し側が渡す文字列の中身で振る舞いを選ばないことを求める。本書は、`fixprguard review-state` の例外（`CLAUDE.md` の「Exception: `fixprguard review-state`」）の範囲を広げる（AC-23）。
    -   理由: PR レビューの `state` と会話コメントの本文は、レビュアーのサービスが書く外部の値で、型で表せないためである。PR レビューと予算超過のコメントを、ほかの投稿と見分けることが、判定の目的である。
    -   境界: 決まった値や形とバイトで比べ、合わないものは完了とせず、直さない。

## 6. 用語集 (Glossary)

-   **応答:** 1 つの手動の依頼に対して `fixprguard review-state` が選ぶ、レビュアーの投稿または CheckRun。依頼の状態は応答から決まる。
-   **完了の印:** 用語は `docs/translation_glossary.md` に従う。このタスクの後は、完了の印は CheckRun の値に限らず、PR レビューの値も示しうる（AC-22 で定義を改める）。
-   **予算超過のコメント:** Sourcery AI が 7 日間の予算を使い切ったときに投稿する会話コメント。1 行目の形は AC-13 にある。
-   ほかの用語は `docs/translation_glossary.md` と統一する。
