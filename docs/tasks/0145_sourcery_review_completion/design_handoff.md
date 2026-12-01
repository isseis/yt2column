# 設計への引き継ぎ：0145

[01_requirements.md](01_requirements.md) を書く間に出た、設計で決める事項である。`02_architecture.md` は、各項目をどう扱ったか（採った方法、または当たらない理由）を記録する。

## H-01: `autoReview` の出力と、Sourcery AI の CheckRun の読み取りを残すか

-   **内容:** `/runpr` は `autoReview` を無視している（0138）。0138 は、プロトコル番号を上げないために `autoReview` を残した（[ADR-0013](../../dev/adr/0013-review-setup.md) の「Sourcery AI の手動依頼のみへの移行（0138）」）。本タスクはプロトコル番号を上げ、Sourcery AI の応答に CheckRun を数えない（F-002）。
-   **なぜ問題か:** 残すと、使わない出力と CheckRun の読み取りが残る。消すと出力の形が変わる。
-   **案:**
    -   `autoReview` と Sourcery AI の CheckRun の読み取りを消す。
    -   残して、ガイドに「使わない」と書く。
-   **関係:** F-002、AC-21

## H-02: 応答の型の形

-   **内容:** issue #1255 は、応答の型を CheckRun に限らない形に広げることを決めた。今は、`ReviewResponse` と `ReviewMarker` が CheckRun のメンバー（`status`・`conclusion`・`checkRunUrl`）を持つ（`internal/fixprguard/review_state.go:347-378`）。
-   **なぜ問題か:** PR レビューや会話コメントの応答に、CheckRun のメンバーは当たらない。Codex を戻すとき（#1107）の要約コメントや受領コメントにも当たらない。
-   **案:**
    -   応答の種類を表す列挙のメンバーを足す。
    -   元ごとのメンバーを、当たらないときは空にする。
-   **関係:** F-002、F-003、4.5

## H-03: CodeRabbit の応答の元を変えるか

-   **内容:** issue #1255 は、CodeRabbit の CheckRun による判定を変えるかを、設計で決めるとした。本書は、開始の上限（F-005）だけを求める。
-   **なぜ問題か:** CodeRabbit でも、既存の CheckRun があるコミットへの依頼に新しい CheckRun が付くかは、確かめていない。付かないなら、Sourcery AI と同じ時間切れが起こりうる。
-   **案:**
    -   今の CheckRun の判定のまま、開始の上限だけを足す。
    -   CodeRabbit の PR レビューも応答の候補にする。
-   **関係:** F-005

## H-04: `/runpr` の要約の行と止まる条件

-   **内容:** `.claude/commands/runpr.md` の kind 16 の行は、`スキップ` と `response.url` を示す（`runpr.md:1184-1200`）。本タスクの後、Sourcery AI の手動の依頼は `skipped` にならない（F-002 の候補に CheckRun がない）。
-   **なぜ問題か:** 出ない状態の行が残ると、読み手が出ると思う。
-   **案:** プロファイルごとに出しうる状態を、ガイドの表にして、`runpr.md` はその表に合わせる。
-   **関係:** AC-21、AC-22

## H-05: 予算超過のコメントの照合を `mentions` と共有するか

-   **内容:** 予算超過のコメントの 1 行目の照合は、`fixprguard mentions` がすでに持つ（`internal/fixprguard/mentions.go:489-510`）。
-   **なぜ問題か:** 同じ形を 2 か所に書くと、片方だけが変わりうる。
-   **案:** 1 つの関数を `review-state` と `mentions` の両方から呼ぶ。
-   **関係:** AC-13

## H-06: 1 つの候補が 2 つの依頼の応答になりうるか

-   **内容:** 次の依頼が編集されていると、その最後の更新の時刻は作成より後になる。次の依頼の作成の後、更新の前に投稿された PR レビューは、前の依頼の応答（AC-06 の 3 つ目の条件）にも、次の依頼の応答にもなりうる。
-   **なぜ問題か:** 1 つの PR レビューから完了の印が 2 つ出ると、印の数が依頼の数と合わない。今の CheckRun の規則にも同じ形がある（`review_state.go:1258-1264` の `assigned`）。
-   **案:** 前の依頼の応答に使った候補を、後の依頼の候補から外す。または、今の規則のまま受け入れる理由を書く。
-   **関係:** AC-06、AC-11

## H-07: 読み取りの途中の push で、PR レビューのコミットが一覧にないとき

-   **内容:** PR のコミットの一覧を読んだ後、PR レビューを読む前に push があると、新しい head への正しい PR レビューが「一覧にないコミット」になり、AC-09 で `unrecognized` になる。
-   **なぜ問題か:** 正しいレビューで `/runpr` が止まる。今の CheckRun の読み取りは、head が変わったときに全体を読み直す（`review_state.go:943-945` の `errReviewHead`）。
-   **案:** PR レビューを読んだ後に head をもう一度確かめ、変わっていれば今と同じく `unreadable`（`call-failed`）として読み直させる。
-   **関係:** AC-09
