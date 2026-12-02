# ADR-0013: PR レビューは CodeRabbit と Sourcery AI を手動で併用し、PR を開いた後の変更はローカルの CLI レビューで見る

## 状態

| 項目 | 値 |
|---|---|
| 状態 | `有効` |

## 背景

このリポジトリは公開されており、GitHub のアカウントを持つ人なら誰でも PR を開ける。PR のレビューは、人が書くものではなく、外部のサービスの Bot が書くものを待つ。

レビューには 2 つの経路がある。1 つは PR そのものに対するレビュー（PR レビュー）で、GitHub の PR に投稿される。もう 1 つは、PR を開いたブランチの手元で行うローカルの CLI レビューで、変更のたびに実行できる（[.claude/commands/_lib/local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)）。どちらも外部のサービスの割り当て（利用できる回数）を使う。割り当てはサービスの契約ごとに別で、量は公表されていないものもある。

**決めることと選択肢：** 0145 と 0148 で、次の 2 つを決める必要があった。

1.  **手動の依頼の応答を何から選び、いつまでのものに限るか：** push のたびに `Sourcery review` CheckRun ができるので、既存の CheckRun があるコミットへの Sourcery AI の手動の依頼には新しい CheckRun が付かず、CheckRun だけを応答とすると PR レビューが届いても時間切れになる（PR #1254 の観測）。CodeRabbit の最新の依頼の応答には開始の上限がなく、時間切れの後に始まった CheckRun を応答に数えうる（[#1131](https://github.com/isseis/yt2column/issues/1131)）。選択肢は次のとおりである。
    -   Sourcery AI の応答: 決まった形の会話コメントと PR レビューから選ぶか、新しい CheckRun も数えるか。指摘のない完了を示す値として、`linked_issues` のコメントの本文の行を読むか、読まずに時間切れとするか。
    -   予算超過のコメント: 割り当て切れの応答とするか、読まずに時間切れとするか。
    -   CodeRabbit の応答: 依頼から 15 分の開始の上限を設けるか、設けないか。
2.  **レビュー体制の全体像を解説するガイドを、手順の変更にどう追随させるか：** レビューの手順の正本は `.claude/commands/` にあり、開発者向けのガイドは解説にすぎない。手順を変える PR がガイドを直さなければ、ガイドは古くなる（[0148 要件定義書](../../tasks/0148_review_system_guide/01_requirements.md)）。選択肢は次のとおりである。
    -   決まりを置かず、ガイドが基づく時点と、食い違えば正本が勝つことを、ガイドの冒頭に書くだけにする。
    -   全体像の水準の事実を変える PR は、同じ PR でガイドを直す。

## 決定

PR レビューは CodeRabbit と Sourcery AI を手動で併用し、PR を開いた後の変更はローカルの CLI レビュー（CodeRabbit CLI）で見る。エスカレーションの判定は、マージの質問で PR レビューを推奨にするかだけを決める。「レビュー済み」は、利用者の依頼に応じた PR レビュー（CodeRabbit と Sourcery AI の手動の PR レビュー）の完了の印（和集合）と CI で判定する。レビュー体制の全体像は開発者向けのガイドで解説し、全体像の水準の事実を変える PR は、同じ PR でガイドを直す。

### PR レビューの依頼

-   PR を開いたときには、コマンドからどの自動レビュアーにも PR レビューを頼まない。CodeRabbit と Sourcery AI のいずれも、push 時の自動の PR レビューを運用対象にしない。
    -   内容: CodeRabbit は `.coderabbit.yaml` の `reviews.auto_review.enabled` を `false` にし、Sourcery AI は Sourcery 側のラベル許可リスト設定（`['sourcery-ai']`）を維持して通常の PR での自動の PR レビューを抑止する（ラベルなし PR への `@sourcery-ai review` の手動の依頼が通る前提で運用する）。
    -   理由: Codex の契約を終えたためであり（[0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の F-002）、CodeRabbit の自動の PR レビューは割り当てを頻繁に使い切り機能していなかったためであり（[0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md) §1）、Sourcery AI も 2026-11-30 の確認時点でラベル許可リストにより自動の PR レビューが動いていなかったため、実態に合わせて両社を手動依頼のみの運用に揃えるためである（[0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md)「issue #1230 で決めたこと」「要件定義の際に決めたこと（2026-11-30）」）。
    -   正本: [0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md) §1、[0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の F-002、[0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md) の F-001・F-002、[.coderabbit.yaml](../../../.coderabbit.yaml)、[.claude/commands/_context.md](../../../.claude/commands/_context.md)。
-   手動の PR レビューは、利用者がマージの質問で「先に PR レビューを依頼」を選び、続く依頼先を選ぶ単一選択の問いで指定したレビュアーに 1 件だけ頼む（CodeRabbit には `@coderabbitai review`、Sourcery AI には `@sourcery-ai review`）。利用者が手で投稿した `@sourceryai review` も Sourcery AI への手動の依頼として認識する。
    -   理由: 信頼の境界を変える PR などで外部の目を足す手段を残しつつ、CodeRabbit と Sourcery AI のどちらにも `/runpr` から依頼できるようにするためである。
    -   正本: [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の F-004、[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md) の F-004、[0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md) の F-002、[.claude/commands/_context.md](../../../.claude/commands/_context.md)。

### ローカルの CLI レビュー

-   PR を開いた後の変更は、ローカルの CLI レビューで見る。
    -   内容: CodeRabbit CLI を使う。指摘の記録は、`CodeRabbit local review:` の行として、修正のコミット（修正がないときはその次のコミット）のメッセージと、セッションの SUMMARY に残す（[ADR-0014](0014-deterministic-checks-in-go.md)）。
    -   理由: PR レビューとは別の割り当てで、変更のたびにレビューできるためである。
    -   正本: 手順と記録の行の形は [local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)。
-   CodeRabbit CLI が失敗したときは、代わりのレビューを走らせず、見ていない範囲を `Local CLI review: not run` の行に記録して進む。
    -   理由: これまでも、2 つの CLI が両方失敗したときはこの形で記録していたので、新しい仕組みが要らないためである。見ていない範囲は、PR の説明とマージの質問に出る。
    -   正本: [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の F-006。
-   PR を開く前に、どのローカルの CLI レビューも見ていない中身のあるコミットを、まとめてもう 1 回ローカルの CLI レビューにかける。
    -   内容: 上位モデルのレビューの直し（[ADR-0042](0042-implementation-model-tiers.md)）、テスト通過の関門（`green gate`）・終わりの確かめ・`CHECKS` の直し、クロスチェックの部分レビュー（[ADR-0050](0050-fable-partial-review.md)）の記録の後のコミットを含む。
    -   理由: これらは、最初の Codex の PR レビューが見ることを理由にかけ直していなかったが、その PR レビューがなくなり、かけないと別系統の CLI レビューが一度も見ないためである。
    -   正本: [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の F-007。
-   **例外（push の直前の判定の再チェック）:** `_lib/task-pr-handoff.md` Part B の `step 2.5` の後にできるコミットは、かけ直さない。`step 2.6` が救済を走らせた後の再チェックでできるコミット（`AFTER_REMEDY` の直し（上位モデルのレビューの直しを含む）、README の同期の `README.en.md`、`CHECKS` の直し）と、`step 3` で HEAD が判定した commit と違ったときの `CHECKS` の直しである。これらのコミットは、PR の説明の未レビュー一覧に挙げる。
    -   理由: `step 2.5` を PR を開く直前に 1 回だけ置く形（[ADR-0042](0042-implementation-model-tiers.md)）を保つためと、`origin/main` の merge の後に `step 2.5` を走らせ直すと、merge の前のコミットまで再レビューの範囲に入るためである。
    -   正本: [0114 設計書](../../tasks/0114_fable_record_after_merge/02_architecture.md) の 1.2.1 と 1.2.2（実装の際に決めたこと）、[task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md) の step 2.6 と step 3。

### PR レビューを勧める判定

-   エスカレーションの判定は、マージの質問で「先に PR レビューを依頼」を推奨にするかだけを決め、自分では PR レビューを頼まない。
    -   範囲: 最後に完了した PR レビュー（CodeRabbit と Sourcery AI の手動の PR レビューの完了の印の和集合から求める `LAST_REVIEWED`）が見たコミットの後とし、完了した PR レビューがなければ PR の全体とする。
    -   推奨にするとき: 変更が信頼の境界（開発ツールのものを含む）・セキュリティ・耐久性に触れるとき。ほかの基準（振る舞いや契約の変更、モジュールの境界をまたぐ変更、要件や設計の決定に触れる変更、新しい仕組み）にだけ当たるときは、その変更のすべてをローカルの CLI レビューが見たと分からなければ推奨にし、見ていれば推奨にしない。判定はハーネスの `high` 役割モデルに固定したワーカーで行う。`high` 役割ワーカーを呼べないハーネス（OpenCode など）のとき、判定が迷ったとき、答えが決まった形でないとき、判定を走らせられなかったときは、安全側に倒して推奨にする（[ADR-0055](0055-harness-independent-commands.md)、[0120 要件定義書](../../tasks/0120_harness_independent_commands/01_requirements.md) の AC-07）。
    -   「見た」とは、ローカルの CLI レビューがそのコミットを見たことが、ブランチの記録から分かることである。
    -   理由: CodeRabbit の PR レビューを手動に限る決定に合わせつつ、未レビューの変更に信頼の境界を変える変更などが含まれるときに利用者の目を引くためである。基準を信頼の境界・セキュリティ・耐久性とそれ以外に分けるのは、次の実績があるためである。PR を作成した後に手作業で頼んだ Fable のレビューの指摘を直し、その後に PR 再レビューを頼んだ 7 件のうち、新しい指摘が 0 件だったのは 6 件で、残る 1 件は信頼の境界のロジックを書き換えた PR だった。実績と違う種類の変更にこの分け方を当てはめることは、受け入れる危険とする。
    -   正本: [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の F-005、[0120 要件定義書](../../tasks/0120_harness_independent_commands/01_requirements.md) の F-001、[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md) の F-004、基準は [pr-review-escalation.md](../../../.claude/commands/_lib/pr-review-escalation.md)。
-   ローカルの CLI レビューの試行がレビューした範囲を、`Local CLI reviewed:` の記録の行としてブランチに残す。
    -   呼び出し元が指定したときは、ローカルの CLI レビューの手順が、記録の行だけを持つ空のコミットを作る。
    -   範囲のすべてのコミットをレビューしたかどうかは、`origin/main` からビルドする判定のツール（`decide` の `review-records`）が決める。結果は `ALL` か `PARTIAL` で、判定が失敗したときは `PARTIAL` とする。
    -   空のコミット（親との差分がないコミット）と、計画書の PR の進み具合のチェックボックスの行だけを変えるコミットは、レビューする中身がないので見たとみなす。
    -   理由: 見なかった範囲と指摘だけの記録からは、見たことを読めないためである。判定をセッションやサブエージェントの解釈に任せず、ブランチの変更でも変わらない判定のツールで行うのは、見ていない範囲を見落とさないためである。空のコミットを作るのは、`/fixpr` の Phase 4.5 で指摘がなく直しもないときにも、見たことがブランチに残るようにするためである。
    -   正本: 形と規則は [0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md) の 3.3.4〜3.3.5 と 3.6。
-   推奨にするかは、エスカレーションのワーカー／サブエージェントが返す当たった基準の番号と、レビューしたかどうかの判定の結果から、`runpr.md` が決まった規則で決める。
    -   この信頼の境界には、レビューの関門（PR レビューを推奨にするかを決める仕組み）を変える変更を含める。対象は、エスカレーションの基準と手順、`runpr.md` の直近のレビュー済みコミット（`LAST_REVIEWED`）の定義と対応の規則、判定のツールとその呼び方、ローカルの CLI レビューの試行の結果と範囲を決める手順、記録の行の形と読み方、`fixprguard` である。
    -   理由: 推奨にするかの判断までサブエージェントに任せると、見ていない範囲があるのに推奨にしない誤りが残るためである。関門を変える変更を含めるのは、PR を開いた後に関門を緩める変更が入っても、推奨されずに済んでしまわないようにするためである。ほかのコマンドの定義の変更を含めないのは、このリポジトリの PR の多くがコマンドの定義を変えるためである。
    -   正本: [0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md) 1.2 の決定 12・13、1.5 の決定 1。

### レビュー済みの判定

-   PR レビューの「レビュー済み」（`LAST_REVIEWED`）は、CodeRabbit と Sourcery AI それぞれの手動の PR レビューの完了の印の和集合と CI で判定する。
    -   **CodeRabbit の完了の印:** CodeRabbit の GitHub App（slug が `coderabbitai`）が作る CheckRun `CodeRabbit` のうち、依頼のコメントの後、依頼から 15 分以内に始まり、`completed`・`success`・`output.title` が `Finished` のもの。示すコミットはその CheckRun の `head_sha` である。`neutral` で `Review rate limited` のものを割り当ての知らせとし、push のときの知らせ（`skipped` で `Review skipped: automatic reviews are disabled`）は数えず、それ以外の終わり方はエラーの知らせとする。
    -   **Sourcery AI の完了の印と `autoReview` の扱い:** Sourcery AI の手動の依頼の応答は、`sourcery-ai[bot]` の `linked_issues` のコメント、PR レビュー、予算超過の会話コメントから選び、応答の `linked_issues` のコメントまたは PR レビューを完了の印とし、それが示すコミットまでをレビュー済みとする（下の「1.」）。`/runpr` は `autoReview` を無視し、自動の PR レビューの待機もマージの質問の要約表示も行わない。`/runpr`（`fixprguard ci-checks`）および `/mergepr`・`/runpr` step 4（`mergepr prepare`）の CI 待機では、共有パッケージ `internal/ghci` を使い、リポジトリの CI チェック（`app.slug == "github-actions"`）のみを成否判定の対象とする。`Sourcery review` や `CodeRabbit` など外部レビュアーの CheckRun が失敗・未完了でも、CI 失敗とみなして処理は止めない。外部レビュアーの状態で `/runpr` が停止するのは、手動の依頼が割り当て切れ・スキップ（CodeRabbit だけ）・失敗・時間切れになったとき（`/runpr` の再実行時点で既に終わっていた依頼であれば、要約に示して進む）と、手動の依頼の有無にかかわらず `indeterminate` または `unreadable`（`rejected`、および 15 分連続の `call-failed`）になったときである。
    -   **食い違い:** 今のコード（`internal/fixprguard/review_state.go`）とその仕様を書く文書（`docs/dev/guides/fixprguard_guide.md`、`.claude/commands/runpr.md`、`docs/translation_glossary.md` の「完了の印」、`CLAUDE.md` の「Declare, don't infer」の例外）は、Sourcery AI の応答を CheckRun `Sourcery review` から選び、CodeRabbit の最新の依頼の応答に開始の上限を設けていない。決定に合わせるのは [#1255](https://github.com/isseis/yt2column/issues/1255) である。
    -   **判定の場所:** `fixprguard` のサブコマンド `review-state` が、GitHub の応答を厳密な JSON として検査し、状態・SHA・URL・時刻だけを出す。
    -   **本文だけの指摘と、レビューしなかったファイル:** 本文を読まずに分からないものは分からないものとして扱い、完了した PR レビューの要約ではレビューの URL と、本文に指摘やレビューしなかったファイルの知らせがありうることを示す。本文の英語の文言でしか分からず、文言で分岐すると、文言が変わったときに黙って見落とすためである。Sourcery AI の予算超過の会話コメントの 1 行目と、`linked_issues` のコメントの 1 行目およびコミットを示す英語の行（下の「1.」）は、この例外である。決まった形とバイト単位で比べ、合わないときは完了や割り当て切れとせずに止まるか時間切れになる。そのため、文言が変わっても黙って見落とすことはない。
    -   理由: CodeRabbit の観測では完了・割り当て切れ・レビューしたコミットを本文なしに示すのは CheckRun だけで、CheckRun を作れるのはその GitHub App だけである。要約コメントの「between」の行は割り当て切れのときも書かれ、依頼への返信はコミットを示さないので、どちらも完了の印に使わない。`output.title` を読むのは、エラーも `neutral` で終わりうるためである。手動の依頼が割り当て切れ・エラー・時間切れで終わったときに止まるのは、レビューされていない変更をレビュー済みとしないためである。判定を Go に置くのは `gh api --jq` の重複後勝ちを避けテストで検証するためである（[ADR-0014](0014-deterministic-checks-in-go.md) の 1、[ADR-0015](0015-untrusted-review-threads.md)）。どちらか 1 社の手動の PR レビューの完了で `LAST_REVIEWED` とするのは、日常の PR 運用で両社への依頼を必須にしないためである。`/runpr` 側で `autoReview` を無視するのは、0138 で変更をコマンド定義と文書に閉じるためであった（[0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md)「要件定義の際に決めたこと（2026-11-30）」）。0145 は `fixprguard` を変えてプロトコル番号を上げるので、`autoReview` を残すかは 0145 の設計で決める。`mergepr prepare` 側も `internal/ghci` で CI 待機を外部レビュアーの CheckRun から分離するのは、`/runpr` step 4 で `mergepr prepare` を呼ぶ際に `gh pr checks --watch --fail-fast` が `Sourcery review` の失敗で停止し、未完了では完了まで待ち続けてしまうためである（[0122 設計書](../../tasks/0122_sourcery_trusted_reviewer/02_architecture.md)「設計の際に決めたこと（2026-11-24）」）。
    -   正本: [0145 要件定義書](../../tasks/0145_sourcery_review_completion/01_requirements.md) の F-002〜F-005、[0118 設計書](../../tasks/0118_codex_removal/02_architecture.md) の 1.3・3.3、[0118 の観測の記録](../../tasks/0118_codex_removal/observations.md)、[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md) の F-001・F-004、[0122 設計書](../../tasks/0122_sourcery_trusted_reviewer/02_architecture.md) の 1.3・1.4・3.2.2・3.2.4、[0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md) の F-002・F-003。
-   自動レビュアーの投稿は信頼しない入力として読む。
    -   内容: 完了の印は、CodeRabbit では GitHub App の slug が `coderabbitai` の CheckRun だけを、Sourcery AI では著者が `sourcery-ai[bot]`（著者の種類が `Bot`）の `linked_issues` のコメントと本文の空でない PR レビューだけを数える。同じ著者の予算超過の会話コメントは応答の候補になるが、完了の印にはならない。どちらも、完了の印が示すコミットとその祖先だけをレビュー済みにする。手動の依頼のコメントは著者の種類が `User` で著者名が利用者のものだけを数える。CodeRabbit では、依頼の応答は、その依頼の後、依頼から 15 分以内、かつ次の依頼より前に始まった最初の CheckRun とし、それより後の CheckRun は数えない。最初のものを選べないとき（同じ秒に始まった、または実行が重なった）と、観測した形に合わないときは、完了とせずに止まる。Sourcery AI の応答の選び方は下の「1.」による。CheckRun は PR のコミット一覧にあるコミットのものだけを読み、読み取りの途中で head が変わったときは一覧を捨てて読み直すので、示すコミットはかならず出力する head かその祖先である。
    -   理由: 形を直したり読み替えたりして完了とすると、レビューされていない変更をレビュー済みとしうるためである。
    -   正本: [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の F-004、[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md) の F-004、[0122 設計書](../../tasks/0122_sourcery_trusted_reviewer/02_architecture.md) の 1.3・3.2.2。
-   PR レビューのコメントの本文は、セッションに出さない。
    -   出すもの: 形に合うかの真偽値、16 進と確かめた短い SHA、URL、時刻など、判定に要る決まった値だけ。
    -   理由: 信頼しないテキストの扱い（[ADR-0015](0015-untrusted-review-threads.md)）を保つためである。
    -   正本: [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の 4.2、[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md) の 3.2。
-   信頼する自動レビュアーの一覧と、PR レビューの待機・依頼の対象は役割を分けて定める。
    -   内容: 一覧は [.claude/commands/_context.md](../../../.claude/commands/_context.md) の「Automated reviewer list」に 1 か所だけ置き、各名前は GraphQL の `author.login` の形（`[bot]` を付けない）で持つ。PR レビューの待機・依頼の対象と依頼文面は `_context.md` の別項目で定め、REST の `user.login` の形はその名前に `[bot]` を付けて作る。一覧は「誰のスレッドを処理するか」（[ADR-0015](0015-untrusted-review-threads.md)）を決め、PR レビューの待機・依頼の対象は「何をもってレビュー済みとし、誰に手動の依頼をするか」を決める。
    -   理由: 名前を一覧にすると、どの名前に `[bot]` を付け、どの依頼文面で誰を待つかが一覧だけでは決まらないためである。
    -   正本: [0033 要件定義書](../../tasks/0033_multiple_trusted_reviewers/01_requirements.md) の「自動レビュアーの一覧と完了を待つ PR レビュアーを分ける」、[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md) の F-004。

### 1. 手動の依頼の応答は依頼から 15 分以内の最初のものとし、Sourcery AI では決まった形の会話コメントと PR レビューから選ぶ（論点 1）

-   **選んだもの：** Sourcery AI の応答は、`sourcery-ai[bot]` の `linked_issues` のコメント（作成か編集）、本文の空でない PR レビュー、予算超過の会話コメントのうち、依頼の後、依頼から 15 分以内、かつ次の依頼より前の最初のものとする。CheckRun は応答に数えない。`linked_issues` のコメントでは、本文の決まった形の英語の行が示すコミットを、PR レビューでは `commit_id` を完了の印のコミットとする。予算超過の会話コメントは割り当て切れとする。形の合わないもの、PR のコミット一覧にないコミットを示すものは、完了とせずに止まる。
-   **理由：** 既存の CheckRun があるコミットへの手動の依頼には新しい CheckRun が付かず、PR レビューが届くためである（PR #1254 の観測）。指摘のない完了は PR レビューを残さないが、`linked_issues` のコメントは指摘の有無によらず実行のたびに作成・編集され、レビューしたコミットを示す行を持っていた（[0145 の観測の記録](../../tasks/0145_sourcery_review_completion/observations.md) の 1 章）。CodeRabbit の CheckRun の規則と同じ形にすると規則が 1 つで済み、Codex を戻すとき（[#1107](https://github.com/isseis/yt2column/issues/1107)）にも使える。本文の空の PR レビューを外すのは、スレッドへの返信が本文の空の PR レビューとして記録され、本物のレビューより先に応答に選ばれうるためである。予算超過を割り当て切れとするのは、割り当て切れと分かるまで 15 分待たずに済むためである。
-   **確かめ：** `linked_issues` のコメントが手動の依頼で編集されることは、設計の前に観測して確かめる。
-   **CodeRabbit の応答の開始の上限：** 依頼から 15 分を過ぎて始まった CheckRun は、その依頼の応答に数えない。時間切れになった依頼の後に、依頼によらない CheckRun が完了すると、それを応答として完了の印にしてしまうためである（#1131）。応答の選び方を作り直すのと同時に行うのは、プロトコル番号の引き上げを 1 回で済ませるためである。
-   正本: [0145 要件定義書](../../tasks/0145_sourcery_review_completion/01_requirements.md) の F-001〜F-004 と「要件定義の際に決めたこと（2026-12-01）」。

### 2. 全体像の水準の事実を変える PR は、同じ PR でレビュー体制のガイドを直す（論点 2）

-   **選んだもの：** レビュー体制の全体像は、`docs/dev/guides/` のガイド `review_system.md` で解説する。レビューが走る段階や条件、役割、系統など、ガイドが述べる全体像の水準の事実を変える PR は、同じ PR でガイドを直す。何が全体像の水準の事実にあたるかは、ガイドの冒頭が定める。決まりは、ガイドを作る実装の PR がマージされた時から効く。
-   **理由：** レビュー体制の再編（[#1104](https://github.com/isseis/yt2column/issues/1104)）のタスクが、続けてレビューの手順を変える。決まりがなければ、再編の土台であるガイドがすぐ古くなる。ガイドは全体像の粒度で書くので、直す手間は小さい。
-   **食い違い：** ガイドはまだない。作るのは [#1099](https://github.com/isseis/yt2column/issues/1099) の実装の PR である。
-   正本: [0148 要件定義書](../../tasks/0148_review_system_guide/01_requirements.md) の F-007 と「要件定義の際に決めたこと（2026-12-02）」。

## 採らなかった案

採らなかった案の多くは、割り当てを余分に使うか、レビュー済みの判定や見たかの判定を予測できない・解釈に任せるものになるために退けた。

### PR レビューの依頼

-   CodeRabbit の PR レビューのままにする、または Codex と並べて比べてから切り替える。
    -   理由: CodeRabbit の PR レビューは割り当てを頻繁に使い切り、機能していなかった。同じ PR で両方を待つことはできないので、比較の期間を設けられない（[0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md) §1）。
-   push のたびに PR レビューを走らせる、またはスマート検出を使う。
    -   理由: push のたびのレビューは割り当てを消費する。スマート検出は試験的な機能で、いつ走るかを `/runpr` から予測できず、レビュー済みの判定を組めない（[0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md) §1）。
-   Codex の「徹底的なコードレビュー」を有効にする。
    -   理由: 指摘が尽きるまで探し続けるので、`/fixpr` の方針で止める設計と合わず、待つ時間と割り当てが増える（[0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md) §1、§5）。
-   Codex のレビューが届かないときに CodeRabbit へ自動で切り替える。
    -   理由: CodeRabbit の PR レビューは機能しておらず、2 つの判定の方法を保守することにもなる（[0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md) §1）。

### ローカルの CLI レビュー

-   ローカルの CLI レビューも Codex に切り替える。
    -   理由: CLI の割り当ては PR レビューと別であり、CodeRabbit CLI の `--base-commit` や構造化出力など、今の手順がそのまま使える（[0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md) §1）。
-   Codex CLI を Claude Code の Bash 権限の前方一致で直接実行する。
    -   理由: `Bash(codex review *)` のような許可は、後ろに `--dangerously-bypass-approvals-and-sandbox` を付けた実行まで許す。作業ツリーにスクリプトを置く方法も、レビュー対象のブランチのコミットで中身を書き換えられる（[0049 設計書](../../tasks/0049_codex_local_review/02_architecture.md) §1.2）。
-   範囲を一時 worktree で実現する。
    -   理由: 後片付けと指摘のパスの読み替えが要るうえ、Codex は作業ディレクトリの外も読めるので、秘密のファイルから遠ざける利点も薄い（[0049 設計書](../../tasks/0049_codex_local_review/02_architecture.md) §1.2）。
-   Codex のセッションの記録にある構造化された `review_output` を読む。
    -   理由: 公開された仕様ではなく、実行ごとに 2 つできるファイルから 1 つを選ぶ手順が要る（[0049 設計書](../../tasks/0049_codex_local_review/02_architecture.md) §1.2）。
-   Codex にモデルと推論の強さを指定する。
    -   理由: モデルの名前をツールに書くと、名前が変わるたびにツールを直すことになる（[0049 設計書](../../tasks/0049_codex_local_review/02_architecture.md) §1.2）。
-   `--ephemeral` を付ける。
    -   理由: 観測しておらず、利用者が普段 Codex を使うときにも残る記録が、本タスクで新たに増えるリスクではない（[0049 設計書](../../tasks/0049_codex_local_review/02_architecture.md) §1.2）。
-   Codex にレビューの指示（PROMPT）やプロジェクトの規則の指定を渡す。
    -   理由: Codex は指示しなくても `AGENTS.md` と `CLAUDE.md` を読み、`AGENTS.md` の内容をレビューの指示に入れる。CodeRabbit CLI の `-c CLAUDE.md` が担う役割は、これで足りる（[0049 設計書](../../tasks/0049_codex_local_review/02_architecture.md) §1.2）。
-   `codexreview` の比較に、ローカルのすべてのブランチとタグ、stash の一覧も含める。
    -   理由: 0049 で採った形である。ほかの worktree の操作でも止まり、利用者の判断を待つか、やり直して Codex の割り当てをもう 1 回使うことになる。止まらない CodeRabbit CLI の側とも揃わない（[0079 要件定義書](../../tasks/0079_codexreview_state_scope/01_requirements.md) の「背景」と「issue #778 で決めたこと」）。
-   `codexreview` と `/mergepr` の排他。
    -   理由: 2 つのツールにまたがる約束が増え、ほかのセッションの commit による停止は減らない（[0079 要件定義書](../../tasks/0079_codexreview_state_scope/01_requirements.md) の「issue #778 で決めたこと」）。
-   `/mergepr` の形の変化（`refs/remotes/origin/*` への fast-forward とブランチの削除）だけを許す。
    -   理由: ブランチの削除を見逃すと、push していない commit の消失に気づけない（[0079 要件定義書](../../tasks/0079_codexreview_state_scope/01_requirements.md) の「issue #778 で決めたこと」）。
-   ほかの worktree の ref の変化なら、自動でやり直す。
    -   理由: Codex の割り当てを余分に使う（[0079 要件定義書](../../tasks/0079_codexreview_state_scope/01_requirements.md) の「issue #778 で決めたこと」）。
-   `step 2.6` の救済の後に `step 2.5` を走らせ直し、例外を置かない。
    -   理由: `step 2.5` を 1 回だけ置く形（ADR-0042）と合わず、`origin/main` の merge の後は merge の前のコミットまで再レビューすることになる（[0114 設計書](../../tasks/0114_fable_record_after_merge/02_architecture.md) の 1.2.1 と 1.2.2）。
-   比べなくなったものを結果から外し（`changed_refs` を削り）、`--protocol` を 2 に上げる。
    -   理由: 入れ直しの前後で番号の合わない組み合わせの間は、Codex CLI のフォールバックが働かなくなる（[0079 要件定義書](../../tasks/0079_codexreview_state_scope/01_requirements.md) の「要件定義の際に決めたこと（2026-11-10）」）。

### PR レビューの追加の依頼

-   PR レビューを追加で自動で頼む基準に、振る舞いや契約の変更・モジュールの境界・要件や設計の決定・新しい仕組みを入れたままにする。
    -   理由: Fable の部分レビューの修正の多くがこれらに当たり、割り当ての節約にならない（[0098 要件定義書](../../tasks/0098_fable_partial_review/01_requirements.md)「要件定義の際に決めたこと（2026-11-17）」）。
-   見た範囲の記録を足さずに、見たかを判定する。
    -   理由: 今の記録は見なかった範囲と指摘しか残さないので、判定はいつも「すべては見ていない」になる（[0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md)「設計の際に決めたこと（2026-11-17）」）。
-   見たかの突き合わせを、セッションが手順の文に従って行う。
    -   理由: 判定が解釈に左右され、見ていない範囲を見落としうる（同上）。
-   見たかの判定の値を Escalation のサブエージェントに渡し、頼むかをサブエージェントに決めさせる。
    -   理由: 見ていない範囲があるのに頼まない誤りが残り、サブエージェントの答え方の定義とも食い違う（同上）。
-   レビューの関門を変える変更を信頼の境界に含めない、または `.claude/` の全体を含める。
    -   理由: 前者は関門を緩める変更が頼まれずに済みうる。後者は割り当てを多く使う（同上）。

### レビュー済みの判定（結果のない完了）

以下の出典は、どれも [0108 要件定義書](../../tasks/0108_codex_null_findings_receipt/01_requirements.md) である。

-   受領コメントが決まった形に合えば、利用者に尋ねずに完了とする。
    -   理由: 理由は記録されていない（「issue #1005 で決めたこと」）。
-   受領コメントの 3 行（1 行目・結果の行・`Reviewed commit:` の行）をそのまま絞り込んでセッションに出す。
    -   理由: 本文の一部がエージェントに渡り、ADR-0015 の更新と、本文を出さないことを確かめるガードテストの例外が要る（「要件定義の際に決めたこと（2026-11-19）」。以下同じ）。
-   受領コメントの指摘ありの形も受け入れ、スレッドの処理に回す。
    -   理由: 指摘ありなのに `has_any_findings` が `null` という状態は、理由がいっそう分からない。
-   受領コメントの結果の行を、観測した文とちょうど一致するときだけ受け入れる。
    -   理由: `Didn't find any major issues.` の後ろの文が観測した 2 件で違い、Codex が後ろの文を変えるたびに止まる。
-   受領コメントが 2 件以上あるときに、最新の 1 件を使う。
    -   理由: 要約コメントが 2 件以上あるときに選ばずに止める規則と合わない。
-   受領コメントがまだなければすぐ止める。
    -   理由: 受領コメントが要約コメントの更新より遅れて投稿されると、その間のポーリングで止まる。
-   形に合う受領コメントも、今までどおり想定外の投稿に数える。
    -   理由: 受領コメントが要約コメントの完了より先に届くと止まり、再実行が依頼を投稿し直して割り当てを使う。
-   形に合わない受領コメントも、想定外の投稿に数えない。
    -   理由: 観測していない上限やエラーの知らせが受領コメントの印を持つと、URL を示されずに期限まで待って止まる。
-   利用者が認めた完了を、squash コミットや PR へのコメントに記録する。
    -   理由: 前者は `mergepr.md` の変更が要り、後者は GitHub への書き込みが増える。
-   利用者が認めた完了を LAST_REVIEWED に含めない。
    -   理由: LAST_REVIEWED が「なし」になり、マージの質問が PR レビューの依頼を勧めて、割り当てを余分に使う。
-   承認を Completed と同じに扱い、要約コメント・受領コメントが変わらない間は判定し直さない。
    -   理由: 新しい依頼の後に前の承認を使い回しうるうえ、承認の直後に届いたコメントで尋ねる条件が崩れても止まらない。

### Codex の撤去（0118）

以下の出典は、どれも [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) の「要件定義の際に決めたこと（2026-11-20）」である。

-   Codex の PR レビューと Codex CLI を続ける。
    -   理由: 利用者が Codex の契約を終えることにしたためである。47 件の PR で、Codex の PR レビューの本物の指摘は 3 件だった。
-   PR を開いた後の外部のレビューをなくし、手動の依頼も設けない。
    -   理由: 信頼の境界を変える PR などで、外部の目を足す手段を残すことを利用者が選んだためである。
-   CodeRabbit の自動 PR レビューを有効に戻し、PR を開いたときの 1 回を CodeRabbit に移す。
    -   理由: 割り当てを頻繁に使い切り、機能しなかった実績があるためである。
-   0031 より前の CodeRabbit の判定（`StatusContext` と「between」の行）を、観測せずにそのまま使う。
    -   理由: 利用者が PR #404 で、割り当てを使い切っても CheckRun が `pass` になるのを見ており（リポジトリに記録はない）、形が変わっていれば `/runpr` が止まるか、誤ってレビュー済みとしうるためである。
-   CodeRabbit CLI が失敗したときに、Opus のサブエージェントのレビューを代わりに走らせる。
    -   理由: [#1057](https://github.com/isseis/yt2column/issues/1057) の Fable から Opus への置き換えと重なるためである。
-   CodeRabbit CLI が失敗したときに、止めて利用者に聞く。
    -   理由: 人を待たせずに進め、見ていない範囲を PR の説明とマージの質問で示せば足りるためである。
-   エスカレーションの判定を撤去する。
    -   理由: どの PR でも PR レビューを推奨しなくなり、利用者の判断の材料が減るためである。

### Sourcery AI の併用（0122）

以下の出典は、個別に明記したものを除き、[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md) の「要件定義の際に決めたこと（2026-11-23）」である。

-   Sourcery AI を信頼する自動レビュアーの一覧にだけ加え、`/runpr` の手動の PR レビュー依頼・完了待機の対象には含めない。
    -   理由: 利用者が `/runpr` からも Sourcery AI の完了待機と手動の依頼を行えるようにすることを選んだためである。
-   手動の PR レビューの対象を CodeRabbit から Sourcery AI に切り替え、併用しない。
    -   理由: 信頼の境界の変更などで CodeRabbit と Sourcery AI の両方を使い分けられるようにするためである。
-   Sourcery AI の自動の PR レビューを無効化する（2026-11-23 に退けたが、2026-11-30 に 0138 で自動の PR レビューを運用対象から外す決定に改めた。[0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md)）。
    -   理由: 0122 時点ではすでに動いている Sourcery AI の自動の PR レビューの指摘をスレッドとして活かすためだった（2026-11-25 に、二重依頼を避けることを理由から除いた。[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md)「issue #1140 で決めたこと（2026-11-25）」）。
-   Sourcery AI の自動の PR レビューの完了も `LAST_REVIEWED` に数える（2026-11-23 に決め、2026-11-25 に改めた）。
    -   理由: 自動の PR レビューが成功した PR では `LAST_REVIEWED` が `head` になり、エスカレーションの判定とマージの質問の要約の「未レビュー分」の行が飛ばされる。レビューの関門を変える変更でも推奨が「マージ」になり、関門が働くかどうかが自動の PR レビューの予算の残りで決まる（[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md)「issue #1140 で決めたこと（2026-11-25）」）。
-   自動の PR レビューの完了は数えないが、`head` を完了していれば、ローカルの CLI レビューがすべてを見たときと同じに扱い、エスカレーションの基準 1・2・3・5 だけに当たる変更を「マージ」推奨にする。
    -   理由: ローカルの CLI レビューはふだん範囲のすべてを見ているので、結果が変わる場面がほとんどなく、規則だけが増える（[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md)「issue #1140 で決めたこと（2026-11-25）」）。
-   CodeRabbit と Sourcery AI の両方が完了したコミットだけを `LAST_REVIEWED` とする。
    -   理由: 利用者が両方のレビュアーに依頼しないとレビュー済みにならず、日常の PR 運用が重くなるためである（2026-11-25 に、自動の PR レビューの完了を数えないことにしたのに合わせて改めた。[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md)「issue #1140 で決めたこと（2026-11-25）」）。
-   自動の PR レビューがスキップ・失敗・時間切れになったときも `/runpr` を止める。
    -   理由: 自動の PR レビューの週間枠や再レビュー上限でマージが塞がれるのを防ぐためである。
-   CI 待機と外部レビュアーの CheckRun の分離を `runpr.md` step 3 だけにとどめて `mergepr prepare` は `gh pr checks --watch --fail-fast` のままにする、または CI 待機を `gh pr checks --json` や `--required` で済ませる。
    -   理由: `mergepr prepare` で `gh pr checks` を使い続けると、`Sourcery review` が失敗のままマージへ進んだときに step 4 で止まり、未完了のままでは step 4 で待ち続ける。また、`main` の ruleset には必須チェック設定がないため `--required` は使えず、`gh pr checks --json` は `app.slug` を返さず、`headRefOid` の一致確認、ジョブ生成前の `CheckSuite` 状態の取得、重複 JSON キーの拒否も満たせない（[0122 設計書](../../tasks/0122_sourcery_trusted_reviewer/02_architecture.md)「設計の際に決めたこと（2026-11-24）」）。

### Sourcery AI の手動依頼のみへの移行（0138）

以下の出典は、いずれも [0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md) の「要件定義の際に決めたこと（2026-11-30）」である。

-   `fixprguard review-state` から `autoReview` フィールド・`AutoReview`/`AutoReviewState` 型・依頼 0 件時の CheckRun 読み取りを撤去し、プロトコル番号を上げる。
    -   理由: 変更をコマンド定義と文書に閉じ、`fixprguard` のプロトコル番号引き上げと再インストールを避けるためである（0138 の時点の判断。0145 はプロトコル番号を上げ、`autoReview` の扱いは 0145 の設計で決める）。
-   ラベルなし PR への `@sourcery-ai review` の手動の依頼を先に実 PR で観測してから進める、または Sourcery 側のラベル許可リスト設定を外して自動の PR レビューを無効化する。
    -   理由: 現行のラベル許可リスト（`['sourcery-ai']`）が自動の PR レビューを抑止する手段になっており、観測を待たずに手動の依頼が通る前提で進めることを利用者が選んだためである。

### 手動の依頼の応答（決定 1）

以下の出典は、いずれも [0145 要件定義書](../../tasks/0145_sourcery_review_completion/01_requirements.md) の「要件定義の際に決めたこと（2026-12-01）」である。

-   **新しい CheckRun も数える：** push のときの CheckRun が依頼の後に始まると、それが先に応答に選ばれ、応答が CheckRun と PR レビューのどちらになるかが入力の時刻で変わる。
-   **予算超過のコメントを読まない：** 割り当て切れと分かるまで 15 分待つことになる。
-   **本文の 1 行目より後を読まず、指摘のない完了を時間切れとする：** 指摘のない手動の依頼が、いつも時間切れになる。
-   **観測せずに過去の PR の調べだけで採る、要件定義の前か実装の前に観測する：** 理由は記録されていない。
-   **本文の空の PR レビューも数え、危険として受け入れる：** スレッドへの返信が完了の印になり、レビューされていない head がレビュー済みになる。
-   **Sourcery AI の届いた時刻に上限を設けない：** 理由は記録されていない。
-   **誤ってラベルが付いた PR の自動のレビューを見分けて止める：** 理由は記録されていない。
-   **#1131 を別のタスクに残す：** 同じ関数を 2 度変え、プロトコル番号も 2 回上げることになる。

### レビュー体制のガイドの保守（決定 2）

-   **決まりを置かず、ガイドが基づく時点と、食い違えば正本が勝つことを冒頭に書くだけにする：** 再編のタスクがガイドを直さなくなり、ガイドが再編の土台として使えなくなる（[0148 要件定義書](../../tasks/0148_review_system_guide/01_requirements.md)「要件定義の際に決めたこと（2026-12-02）」）。

## 結果

PR レビューは CodeRabbit と Sourcery AI を手動で併用し、PR を開いた後の変更はローカルの CLI レビュー（CodeRabbit CLI）でも見る。受け入れた危険は下の「受け入れた危険」にまとめる。

### レビューの回数と送るもの

-   コマンドから PR を開いたときの PR レビュー依頼はなく、CodeRabbit・Sourcery AI のいずれも push 時の自動の PR レビューを運用対象にしない。手動の PR レビューは、利用者がマージの質問から選んだときだけ CodeRabbit または Sourcery AI に頼む。
-   CodeRabbit の PR レビューの割り当ては時間あたりの回数で決まり、手動の依頼も数える。手動の依頼が割り当てを使い切ったとき、または Sourcery AI の手動の依頼が割り当て切れ・判定できない終わり方・時間切れになったときはレビュー済みとせず、`/runpr` が止まる。
-   ローカルの CLI レビューの対象の差分は、CodeRabbit のサービスへ送られる。OpenAI のサービスへは送らない。

### 費用と依存

-   見た範囲を記録のコミットでブランチに残すので、`/fixpr` の回ごとに記録のコミットを push し、CI がもう 1 回走る。この費用は受け入れる（[0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md) 1.2 の決定 21）。
-   PR レビューの「レビュー済み」の判定は、CodeRabbit と Sourcery AI の投稿・CheckRun の形に依存する。形が変わったときは、手動の依頼では `/runpr` が止まるので、判定を直す。
-   `fixprguard review-state` は、0145 の設計で変えるまで、依頼コメントが 0 件でも `sourcery` プロファイルでは GraphQL で CheckRun を読み取り `autoReview` を出力し続けるが、`/runpr` はそれを無視する。
-   完了した手動の PR レビューがない PR では、エスカレーションの判定は PR の全体を見る。
-   Sourcery 側のラベル許可リスト（`['sourcery-ai']`）を維持したまま、ラベルなし PR への `@sourcery-ai review` は PR #1254 で通った。通らないときは、0145 の実装後は応答が見つからず時間切れで止まる（[0145 要件定義書](../../tasks/0145_sourcery_review_completion/01_requirements.md) の 2.3）。

### レビュー体制のガイドの保守

-   全体像の水準の事実を変える PR は、手順の正本に加えて、レビュー体制のガイドも直す。手順の細部だけを変える PR は、ガイドを直さずに済む。

### 受け入れた危険

-   レビュー体制のガイドの保守の決まりを守ったかを確かめる検査はなく、PR のレビューで読むだけである。守られずにマージされた PR があれば、ガイドはその分だけ古くなる。この危険を受け入れる（[0148 要件定義書](../../tasks/0148_review_system_guide/01_requirements.md)「要件定義の際に決めたこと（2026-12-02）」）。
-   クロスチェックの部分レビューが走らない PR（OpenCode で実装した PR、単独の PR）では、外部のレビューが CodeRabbit CLI だけになる。
    -   #1057 の集計では、Codex の PR レビューの本物の指摘 3 件のうち 2 件が、この種類の PR だった。
    -   補う仕組みは、[#1057](https://github.com/isseis/yt2column/issues/1057) の並走の結果を見てから、別のタスクで決める（[0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md)「要件定義の際に決めたこと（2026-11-20）」）。
-   CodeRabbit CLI が失敗した範囲は、実装したハーネスのモデルとは別系統の CLI レビューを一度も受けずにマージされうる。その範囲は PR の説明とマージの質問に示し、利用者は手動の PR レビューを選べる（同上）。
-   `step 2.5` の後にできるコミット（決定の「例外（push の直前の判定の再チェック）」）は、CLI の失敗がなくても、別系統の CLI レビューを受けずにマージされうる。そのコミットは PR の説明の未レビュー一覧に示し、利用者は手動の PR レビューを選べる（[0114 設計書](../../tasks/0114_fable_record_after_merge/02_architecture.md) の 1.2.2）。
-   見たかどうかは、ローカルの CLI レビューがその範囲をレビューしたかどうかだけで決める。次の 2 つの危険は、どちらも受け入れる（[0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md) 1.2 の決定 14、5.2）。
    -   `unclear`（要確認）や `deferred`（先送り）の指摘が残っていても、ほかの基準にだけ当たる変更では PR レビューを推奨しないことがある。
    -   見た範囲の記録の行はレビューを受ける側のセッションが書くので、レビューしていない範囲を形の正しい行で書けば、推奨されずに済んでしまう。
-   通常の PR に誤って `sourcery-ai` ラベルが付いた場合や Sourcery 側の外部設定がずれた場合、`/runpr` は `autoReview` を待機も表示もしないため、`PRE_MERGE` コミットがない PR では step 3 の `fixprguard list` 後に自動の PR レビューが開いたスレッドを拾わずにマージへ進みうる。0145 の後は、自動のレビューが依頼から 15 分以内に `linked_issues` のコメントを編集するか PR レビューを投稿すると、手動の依頼の完了と区別できずに完了の印になる（[0145 要件定義書](../../tasks/0145_sourcery_review_completion/01_requirements.md) の 2.3）。通常 PR に `sourcery-ai` ラベルを付けない運用前提でこの危険を受け入れる（[0138 設計書](../../tasks/0138_sourcery_manual_only/02_architecture.md) §5）。
-   Sourcery AI の予算超過の会話コメントは PR ごとに 1 件しか投稿されなかったので、コメントが依頼より前に出ていた PR では、手動の依頼が割り当て切れではなく時間切れで止まりうる。また、依頼から 15 分を過ぎて届いた候補は数えず、依頼し直すと割り当てをもう一度使う。issue を参照しない PR で `linked_issues` のコメントが作られなければ、指摘のない完了は時間切れになる。これらの危険を受け入れる（[0145 要件定義書](../../tasks/0145_sourcery_review_completion/01_requirements.md) の 2.3）。

## 経緯

- 2026-10-21 PR レビューを CodeRabbit の GitHub 連携から Codex に切り替え、PR を開いたときの 1 回だけにした。切り替えの前に振る舞いを観測して記録し、その結果でレビュー済みの判定を決めた。CodeRabbit の自動 PR レビューを止め、ローカルの CLI レビューは CodeRabbit のまま残した（[0031 要件定義書](../../tasks/0031_codex_pr_review/01_requirements.md)）
- 2026-10-28 ローカルの CLI レビューで CodeRabbit CLI が失敗したときに、Codex CLI を `codexreview` 越しに使うフォールバックを加えた。指摘の記録の行を CLI ごとに分け、異系統のレビューを受けていない範囲を示す行を加えた（[0049 要件定義書](../../tasks/0049_codex_local_review/01_requirements.md)）
- 2026-11-10 `codexreview` が Codex CLI の前後で比べるものを、この worktree の `git status`、HEAD、HEAD のブランチの ref に絞った。0049 で比べていたほかのブランチ、タグ、stash は比べないことにし、結果の形と `--protocol` の番号は変えないことにした（[0079 要件定義書](../../tasks/0079_codexreview_state_scope/01_requirements.md)）
- 2026-11-17 `/runpr` が PR レビューを追加で自動で頼むのを、信頼の境界・セキュリティ・耐久性に触れる変更だけに絞った。ほかの基準に当たる変更は、ローカルの CLI レビューがすべて見ていれば頼まず、見ていない範囲があれば利用者に尋ねることにした（[0098 要件定義書](../../tasks/0098_fable_partial_review/01_requirements.md)「要件定義の際に決めたこと（2026-11-17）」）
- 2026-11-17 ローカルの CLI レビューが見た範囲を記録の行に残し、Codex の最後の PR レビューの後の commit をすべて見たかを、`origin/main` の判定のスクリプトで決めることにした。自動で頼むかを決まった規則で決め、レビューの関門を変える変更を信頼の境界に含めた（[0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md)「設計の際に決めたこと（2026-11-17）」）
- 2026-11-18 信頼の境界に含めるレビューの関門に、ローカルの CLI レビューの試行の結果と範囲を決める手順、`runpr.md` の LAST_REVIEWED の定義、Escalation の手順を足した（[0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md)「実装の際に決めたこと（2026-11-18）」）
- 2026-11-19 要約コメントが `completed` で `has_any_findings` が `null` のときの扱いを決めた。受領コメントの決まった形を本文を出さずに判定して利用者に確かめ、利用者が認めたときだけ、その実行の中で完了とみなして LAST_REVIEWED に含める。形に合う受領コメントは想定外の投稿に数えない（[0108 要件定義書](../../tasks/0108_codex_null_findings_receipt/01_requirements.md)「issue #1005 で決めたこと」「要件定義の際に決めたこと（2026-11-19）」）
- 2026-11-19 受領コメントの本文をセッションに出さない決まりの範囲を、一覧の読み取りとした。形に合わない受領コメントで想定外の投稿として止まったときの報告は、これまでの想定外の投稿と同じく本文を読んで要約する（[0108 設計書](../../tasks/0108_codex_null_findings_receipt/02_architecture.md)「設計の際に決めたこと（2026-11-19）」）
- 2026-11-20 Codex の PR レビューと Codex CLI をレビューの体制から外すことにした。PR レビューは、利用者がマージの質問で選んだときだけ CodeRabbit に手動で頼む。エスカレーションの判定は推奨を決めるだけにし、CodeRabbit CLI が失敗したら `not run` を記録して進む。PR を開く前に、まだ見ていない commit をまとめてもう 1 回ローカルの CLI レビューにかける。要約コメントの待機と受領コメントによる確認は撤去する（[0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md)「要件定義の際に決めたこと（2026-11-20）」）
- 2026-11-20 手動の PR レビューの完了の印を、CodeRabbit の GitHub App が作る CheckRun `CodeRabbit` の `completed`・`success`・`Finished` とし、判定を `fixprguard review-state` に置いた。本文だけの指摘とレビューしなかったファイルは分からないものとして扱い、マージの質問でありうることを示すことにした（[0118 設計書](../../tasks/0118_codex_removal/02_architecture.md)「設計の際に決めたこと（2026-11-20）」）
- 2026-11-21 エスカレーションの判定を Opus 固定からハーネスの `high` 役割ワーカー固定（呼べないハーネスでは安全側の推奨）へ改め、上位モデルのレビューとクロスチェックの部分レビューの名称変更に追随した（[0120 要件定義書](../../tasks/0120_harness_independent_commands/01_requirements.md)「要件定義の際に決めたこと（2026-11-21）」）
- 2026-11-23 PR レビューに Sourcery AI（自動・手動）を加え、CodeRabbit（手動）と併用することにした。Sourcery AI の自動の PR レビューは有効のまま維持し、進行中のレビューの完了を待って完了判定（`LAST_REVIEWED` は両社の和集合）に含める。自動の PR レビューのスキップ・失敗・時間切れでは止めず、手動の依頼の失敗時だけ止める（[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md)「要件定義の際に決めたこと（2026-11-23）」）
- 2026-11-24 リポジトリの CI チェック（`app.slug == "github-actions"`）のみの成否を判定する共有パッケージ `internal/ghci` を設け、`/runpr` step 3（`fixprguard ci-checks`）だけでなく `mergepr prepare`（`/mergepr`・`/runpr` step 4）の CI 待機も外部レビュアーの CheckRun から分離することにした（[0122 設計書](../../tasks/0122_sourcery_trusted_reviewer/02_architecture.md)「設計の際に決めたこと（2026-11-24）」）
- 2026-11-24 `_lib/task-pr-handoff.md` Part B の `step 2.5` の後にできる commit（push の直前の判定（`step 2.6`）の救済の後の再チェックと、`step 3` の `CHECKS` の直し）は、ローカルの CLI レビューにかけ直さない例外を足した（[0114 設計書](../../tasks/0114_fable_record_after_merge/02_architecture.md)「実装の際に決めたこと（2026-11-24）」）
- 2026-11-25 Sourcery AI の自動の PR レビューの完了を `LAST_REVIEWED` に数えないことにした。`LAST_REVIEWED` は CodeRabbit と Sourcery AI の手動の PR レビューの完了の印だけから決め、自動の PR レビューは待機とスレッドの処理と要約の表示だけにする。あわせて、2026-11-23 の書き換えで経緯なしに落ちた、CodeRabbit の依頼の応答の選び方（依頼の後、次の依頼より前に始まった最初の CheckRun）と選べないときに止まる規則、および `output.title` を読む理由、「between」の行を使わない理由、止まる理由、本文の文言で分岐しない理由を決定に戻した。これらの規則は 0118 から変わっていない。採らなかった案のうち、Sourcery AI の自動の PR レビューの無効化と、両方が完了したコミットだけを数える案の理由を、自動の完了を数えないことに合わせて改めた（[0122 要件定義書](../../tasks/0122_sourcery_trusted_reviewer/01_requirements.md)「issue #1140 で決めたこと（2026-11-25）」）
- 2026-11-30 Sourcery AI 側のラベル許可リスト設定（`['sourcery-ai']`）により直近の PR（#1204〜#1229）で自動の PR レビューが動いていない実態を確認し、Sourcery AI を CodeRabbit と同じく手動依頼のみの運用に揃えることにした。`fixprguard` のコードとプロトコル番号は変更せず、`/runpr` 側で `autoReview` を無視して自動の PR レビューの待機とマージの質問の要約表示を外す。Sourcery 側はラベル許可リスト設定を維持し、ラベルなし PR への `@sourcery-ai review` の手動の依頼が通る前提で進める（[0138 要件定義書](../../tasks/0138_sourcery_manual_only/01_requirements.md)「issue #1230 で決めたこと」「要件定義の際に決めたこと（2026-11-30）」）
- 2026-12-01 Sourcery AI の手動の依頼の応答を、CheckRun ではなく、依頼の後 15 分以内の最初の `sourcery-ai[bot]` の `linked_issues` のコメント、本文の空でない PR レビュー、予算超過の会話コメントから選ぶことにした。`linked_issues` のコメントは本文の決まった形の英語の行でコミットを示し、手動の依頼で編集されることは設計の前に観測して確かめる。予算超過は割り当て切れとする。CodeRabbit の応答にも依頼から 15 分の開始の上限を設け、`fixprguard` のプロトコル番号を上げる。なお、ラベルのない PR で push のときにできる CheckRun を 0138 は `skipped` としていたが、PR #1254 では `success`・`✅ Completed successfully` だった（[0145 要件定義書](../../tasks/0145_sourcery_review_completion/01_requirements.md)「issue #1255 で決めたこと」「要件定義の際に決めたこと（2026-12-01）」）
- 2026-12-02 レビュー体制の全体像を開発者向けのガイドで解説し、全体像の水準の事実（レビューが走る段階や条件、役割、系統など）を変える PR は、同じ PR でガイドを直すことにした（[0148 要件定義書](../../tasks/0148_review_system_guide/01_requirements.md)「要件定義の際に決めたこと（2026-12-02）」）
