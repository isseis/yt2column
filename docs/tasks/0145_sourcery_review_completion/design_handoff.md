# 設計への引き継ぎ：0145

[01_requirements.md](01_requirements.md) を書く間に出た、設計で決める事項である。`02_architecture.md` は、各項目をどう扱ったか（採った方法、または当たらない理由）を記録する。

## H-01: `autoReview` の出力と、Sourcery AI の CheckRun の読み取りを残すか

-   **内容:** `/runpr` は `autoReview` を無視している（0138）。0138 は、プロトコル番号を上げないために `autoReview` を残した（[ADR-0013](../../dev/adr/0013-review-setup.md) の「Sourcery AI の手動依頼のみへの移行（0138）」）。本タスクはプロトコル番号を上げ、Sourcery AI の応答に CheckRun を数えない（F-002）。
-   **なぜ問題か:** 残すと、使わない出力と CheckRun の読み取りが残る。消すと出力の形が変わる。
-   **案:**
    -   `autoReview` と Sourcery AI の CheckRun の読み取りを消す。
    -   残して、ガイドに「使わない」と書く。
-   **関係:** F-002、AC-19

## H-02: 応答の型の形

-   **内容:** issue #1255 は、応答の型を CheckRun に限らない形に広げることを決めた。今は、`ReviewResponse` と `ReviewMarker` が CheckRun のメンバー（`status`・`conclusion`・`checkRunUrl`）を持つ（`internal/fixprguard/review_state.go:347-378`）。
-   **なぜ問題か:** 会話コメントや PR レビューの応答に、CheckRun のメンバーは当たらない。Codex を戻すとき（#1107）の要約コメントや受領コメントにも当たらない。
-   **案:**
    -   応答の種類を表す列挙のメンバーを足す。
    -   元ごとのメンバーを、当たらないときは空にする。
-   **関係:** F-002、F-003、4.5

## H-03: CodeRabbit の応答の元を変えるか

-   **内容:** issue #1255 は、CodeRabbit の CheckRun による判定を変えるかを、設計で決めるとした。本書は、開始の上限（F-004）だけを求める。
-   **分かっていること:** CodeRabbit は、同じコミットへの依頼のたびに新しい CheckRun を作った（[0118 の観測の記録](../0118_codex_removal/observations.md) の 3.1）。Sourcery AI のように既存の CheckRun のせいで時間切れになることは、観測の範囲では起きない。指摘のない CodeRabbit のレビューは PR レビューを残さず、スレッドへの返信は本文の空の PR レビューになる（同 3.10）。
-   **案:**
    -   今の CheckRun の判定のまま、開始の上限だけを足す。
    -   CodeRabbit の PR レビューも応答の候補にする（ただし指摘のない完了は PR レビューを残さない）。
-   **選び方:** どちらの案でも、応答の選び方（15 分の上限、本文の空の PR レビューを除くこと、同じ秒の候補の扱い）は AC-16 に従う。
-   **関係:** F-004、AC-16、AC-17

## H-04: `/runpr` の要約の行と止まる条件

-   **内容:** `.claude/commands/runpr.md` の kind 16 の行は、`スキップ` と `response.url` を示す（`runpr.md:1184-1200`）。本タスクの後、Sourcery AI の手動の依頼は `skipped` にならない（F-002 の候補に CheckRun がない）。
-   **なぜ問題か:** 出ない状態の行が残ると、読み手が出ると思う。
-   **案:** プロファイルごとに出しうる状態を、ガイドの表にして、`runpr.md` はその表に合わせる。`skipped` の行にあるラベルの警告は、ほかの行へ移す（AC-20）。
-   **関係:** AC-19、AC-20、AC-21

## H-05: 予算超過のコメントの照合を `mentions` と共有するか

-   **内容:** 予算超過のコメントの 1 行目の照合は、`fixprguard mentions` がすでに持つ（`internal/fixprguard/mentions.go:489-510`）。`linked_issues` のコメントの 1 行目に近い形（レビューガイドの 1 行目）も `mentions` が持つ。
-   **なぜ問題か:** 同じ形を 2 か所に書くと、片方だけが変わりうる。
-   **案:** 1 つの関数を `review-state` と `mentions` の両方から呼ぶ。
-   **関係:** AC-05、AC-14

## H-06: 読み取りの途中の push で、応答のコミットが一覧にないとき

-   **内容:** PR のコミットの一覧を読んだ後、PR レビューや会話コメントを読む前に push があると、新しい head への正しい応答が「一覧にないコミット」になり、AC-09 で `unrecognized` になる。
-   **なぜ問題か:** 正しいレビューで `/runpr` が止まる。今の CheckRun の読み取りは、head が変わったときに全体を読み直す（`review_state.go:943-945` の `errReviewHead`）。
-   **案:**
    -   PR レビューと会話コメントを読んだ後に head をもう一度確かめ、変わっていれば今と同じく `unreadable`（`call-failed`）として読み直させる。
    -   応答のコミットが一覧にないときは、PR のコミットの一覧を読み直してから `unrecognized` と判定する（PR #1258 のレビューの指摘）。
-   **関係:** AC-09
