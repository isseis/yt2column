# 設計への申し送り：記事の本文の字数の超過を、失敗ではなく警告にする

要件定義（[01_requirements.md](01_requirements.md)）で挙がった、設計（`02_architecture.md`）で決める事項である。

-   **H-01: 警告を運ぶ型と欄。** 次の 4 つの形を設計で決める。
    -   `writer.Article` で超過の警告を表す型（例: 有無と 2 つの値を持つ型。ゼロ値は警告なし）。
    -   記事生成モジュールの結果（`internal/extjob/run.go` の `ArticleResult`）の欄の名前と JSON の形。
    -   ビューアから Service Worker への完成の知らせ（`extension/src/core/jobMessages.ts` の `runResult`）の欄の名前と形。
    -   ジョブの記録（`extension/src/core/jobRecord.ts`）の欄の名前と形。

    要件は、警告が状態とは別の欄で、本文の字数と上限を持つこと（AC-07・AC-08）と、受理する形（AC-30）だけを定める。`BroadcastChannel` のビューアの間の照会の応答が警告を運ぶかどうかも、ビューアの表示（AC-09）に要るかで決める。結果の大きさの検査（`maxResultBytes` と、最も広い値で見積もる大きさの検査）に、新しい欄を含めること。
-   **H-02: `ErrTooLong` をなくした後の writer の流れ。** 次の 3 点を設計で決める。
    -   `runShorten`（`internal/writer/shorten.go:37-38`）と最終の確認（`internal/writer/writer.go:480-483`）の失敗をなくし、警告を付ける場所。
    -   `--after review` の事前の拒否（`checkReusedReviewLength`、`internal/writer/writer.go:491-502`）の扱い。今は呼び出しの前に拒否しているが、拒否しなくなるので、関数ごと不要になるかを判断する。`WriteWithProgress` の進捗の契約のコメント（「A reused review body over the limit is rejected with the resume load」）も合わせて直す。
    -   上限を超えた字数の調整の結果を、AC-21 のとおり保存する流れ。今は上限を超えた時点で失敗するので、保存されない。
-   **H-03: `--no-shorten` の最終の確認。** 今は `w.shorten != nil` のときだけ最終の確認を行う（`internal/writer/writer.go:480`）。`--no-shorten` でも数えて警告する（AC-19）ための条件の変え方を、設計で決める。
-   **H-04: 開発用の fake の LLM のシナリオ。** ビューアの警告の表示を手で確かめ、拡張と extjob のテストで使えるように、上限を超えた記事を返すシナリオが要るかを判断する。今の fake（`internal/llm/devfake`、[development.md](../../dev/guides/development.md) の `-article` の `standard`・`long`・`elements`）に、縮めても上限を超える記事を返す種類はない。
-   **H-05: ビューアの表示。** 次を設計で決める。
    -   警告の文言、配置（記事の前か、状態の行の近くか）、記号。
    -   告知の手段（記事の完成の告知と同時のときに両方を失わない方法。AC-14）。
    -   ライトとダークの色。
    -   数の書式（桁区切りを使うか、言語ごとの書式か）。
-   **H-06: CLI の警告の行。** 警告の行の文言と、標準エラー出力のほかの行（費用の行など）との順序を設計で決める。
-   **H-07: 失敗を確かめている既存のテスト。** `ErrTooLong` で失敗することを確かめているテスト（`internal/writer`、`internal/extjob`、`cmd/yt2column` の `--no-shorten` のヒント）を書き換えるか消すか、決める。消すテストは、[CLAUDE.md](../../../CLAUDE.md) の「Deleting a test is a claim that must be checked」に従い、単独のコミットにして、カバレッジの比較を行う。
-   **H-08: 形を指す ADR の参照。** [ADR-0027](../../dev/adr/0027-article-job-api.md)（記録の形）と [ADR-0049](../../dev/adr/0049-wasm-core-sharing.md)（記事生成モジュールの結果の形）は、形の置き場所として 0090・0091 の設計書を挙げる。0160 の設計書が超過の警告の欄を加えたら、その参照に 0160 の設計書を加える（古くなった参照の直し）。
