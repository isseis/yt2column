# 実装計画書：記事の本文の字数の超過を、失敗ではなく警告にする

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-10 |
| Review date | 2026-12-10 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、本文の字数が上限を超えた記事を失敗させず、超過の警告を付けて渡す。作業は次の 3 つのフェーズに分ける。

-   **フェーズ 1（拡張）:** 超過の警告の欄を受理する形の検査、ビューアの警告の表示、カタログ、CSS とそのテスト（設計書 §3.3・§3.4、§8 の項目 1）。
-   **フェーズ 2（Go）:** writer の超過の警告と最終の字数の確認、`ErrTooLong` の削除、extjob の結果の欄、開発用の fake の `overlong`、CLI の警告の行、既存のテストの書き換え（設計書 §3.1・§3.2・§3.5・§3.6、§8 の項目 2）。
-   **フェーズ 3（文書）:** 要件書 F-005 が挙げる文書の直しと、ADR-0002 の「食い違い」の項の削除（設計書 §8 の項目 3・4）。

**実装原則:**

-   変える箇所と形は設計書 §2.2 の表と §3 のとおりとし、本計画書に設計の詳細を書き写さない。
-   Go と TypeScript のコメント、識別子、文字列リテラルは英語で書く。例外は、カタログ（`ja.ts`）の日本語のメッセージと、`CLAUDE.md`「Go Idioms」のガードテストの例外に当たるリテラルだけである。
-   テストは消さずに書き換える（設計書 §7.1、H-07）。消すほかないテストが見つかったときは、`CLAUDE.md`「Deleting a test is a claim that must be checked」に従って単独のコミットにし、カバレッジを比べる。
-   テストを書いた後、確かめる振る舞いを壊してテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
-   ソースのコメントに `AC-NN` や `F-NNN` を書かない（要件書との対応は本計画書 §7 に置く）。
-   本物の LLM は呼ばない（設計書 §7.2）。

### 1.1. 既存コード調査結果

`origin/main`（`9b71ad46`）で確かめた。設計書の行番号は `591f434f` で確かめたもので、下に挙げた箇所はどちらでも同じ内容である（`TestCommonTypesFieldSets` だけは、関数の始まりが `internal/pipeline/pipeline_test.go:432` で、`writer.Article` の行はその中にある）。

**writer（`internal/writer`）:**

-   `ErrTooLong` を参照するコードとテストは、`git grep -n 'ErrTooLong\|tooLongError\|checkReusedReviewLength\|reusedChainUsage'` で次のとおりだった。
    -   本体: `errors.go:20-22`（定義）、`shorten.go:13`（`runShorten` のコメント）・`shorten.go:37-38`（縮めた後の確認）・`shorten.go:43-47`（`tooLongError`）、`writer.go:410-416`（`checkReusedReviewLength` の呼び出しとそのコメント）、`writer.go:480-483`（`w.shorten != nil` の条件の最終の確認）、`writer.go:491-513`（`checkReusedReviewLength` と `reusedChainUsage`）。
    -   CLI: `cmd/yt2column/run.go:886-895`（`reportStepHints` とそのコメント）。
    -   テスト: `steps_test.go:283`（`TestWriteTooLong`）、`artifact_test.go:481`（`TestResumeFinalLengthCheck`）、`progress_test.go:202-205`・`263-265`（表の 2 行）、`usage_test.go:475`（「final length check after review」）、`usage_test.go:541-547`（`TestTokenUsageErrorTransparent`）、`cmd/yt2column/run_test.go:1450-1451`（`TestRunTooLongHint`）。
-   `WriteWithProgress` の進捗の契約のコメント（`writer.go:373-386`）は、「the review step's checks include the final length check」と「A reused review body over the limit is rejected with the resume load」を述べる。どちらも直す。
-   上限を述べるコメントは、`prompt.go:34`（`MaxBodyChars` の「the hard limit」）と `length.go:11-13`（`targetBodyChars`。「before the final length check」）である。前者は直し、後者は最終の字数の確認が残るので変えない。
-   `newArticle`（`output.go:216`）が記事を組み立てる唯一の関数である（`git grep -n 'Article{' internal/writer/*.go` の本体側の結果は `output.go:217` だけ）。
-   字数の調整の結果の保存（`shortenStage`）は、`runShorten` が成功した後に行う。`runShorten` から字数の確認を除けば、上限を超えた結果も保存される（要件書 AC-21）。

**extjob（`internal/extjob`）:**

-   `ArticleResult`（`run.go:27-35`）と `articleResult`（`run.go:220-245`）。`maxResultSize`（`run.go:279`）は `articleResult` が作った値を JSON にして測るので、欄を足しても測り方は変わらない（設計書 §3.2）。
-   `run_test.go:276` の `TestRunWithFakeClientsIsDone` が、fake の記事の種類を表で `Run` に通している。`overlong` の行を足す場所になる。
-   `result_test.go` の `TestResultArticleNeutralized`（88 行目）が、完成の結果の JSON を読んで記事の欄の集合を確かめている。ただし、使う補助の `doneResult`（32 行目）は `FakeArticleWriter` に `writer.Article` の値を渡す作りで、警告の欄は非公開なので、この補助では警告を持つ記事を作れない（設計書 §1.2）。警告の欄の有無を確かめるテストは、`result_test.go` に新しく置き、`Run` に開発用の fake の記事を通して作る。

**開発用の fake（`internal/llm/devfake`）:**

-   記事の種類は `scenario.go:33-38`（列挙）、`scenario.go:96`（綴り）、`scenario.go:118-128`（`String`）、`scenario.go:187-189`（`Articles`）、`scenario.go:235`（`NewScenario` の受理）の 5 か所で列挙される。`articles.go:12-20`（埋め込み）と `articles.go:23-34`（`draftText`）も種類ごとに分岐する。
-   字数の調整の応答は種類によらず `longShortenedText`（`client.go:85`）で、`client.go:72-75` のコメントは「Only the long draft is over the body limit」と述べる。
-   `FailAtShorten` は `ArticleLong` だけで受理する（`scenario.go:252-256`）。
-   テストは、`ArticleElements + 1` を列挙の外の値として 3 か所で使う（`scenario_test.go:65`・`scenario_test.go:102`・`client_test.go:117`）。`overlong` を `ArticleElements` の後に足すと、この値は正しい種類になる。`client_test.go` の `acceptedScenarios` は `Articles()` から種類を取るので、`overlong` を自動で含む。`internal/extjob/run_test.go:244-255` の `TestRunAuthRejectedAtEveryStep` は種類を 3 行の表に直に書いているので、`overlong` を含まない。`client_test.go:96` の `TestJobResponses` は、どの種類の字数の調整の呼び出しにも `longShortenedText` を期待している。
-   `articles_test.go:44` の `TestArticlesPassWriter` は、そのコメントで「writer が上限を超えた本文を拒否するので、完成した記事は上限以内である」と述べ、`Articles()` のすべての種類を本物の writer に通す。字数の調整が走るのは `long` だけと期待している（`articles_test.go:75`）。
-   `development.md` の `-article`（43 行目）と `FAKE_ARTICLE`（108 行目）の表、組み合わせの規則の文（49 行目と 115 行目の「`long` のときだけ受理する」）が種類を挙げる。`cmd/yt2column/devbuild_docs_test.go:34` の `TestDevelopmentDocsDevBuild` が、`FAKE_ARTICLE` の受理する値を `devfake.Articles()` と比べる。

**CLI（`cmd/yt2column`）:**

-   `newFlagSet` の `--no-shorten` の説明（`run.go:199`）は「do not shorten an over-long body, and do not check the final length」である。`TestRunHelp` はフラグの名前しか確かめない（設計書 §3.6）。
-   `reportSuccess`（`run.go:769-779`）と `reportStepSummary`（`run.go:784-793`）。検証・推敲のログを書けなかった実行も `reportSuccess` を呼ぶ（`run.go:357-358`）。
-   失敗を確かめているテストは、`run_test.go:1451` の `TestRunTooLongHint`、`cost_test.go:636` と `token_test.go:317` の「length limit after review」である。`--no-shorten` で上限を超える応答を使うテストに `run_test.go:1281` の「--no-shorten keeps an over-long body」がある。標準エラー出力は、`wantStderr` の部分一致で確かめるテストが多い（`run_test.go:328` ほか）。`--after` の再開のテストは、`saveArtifactsOnce` などの補助で保存した出力を作る（`run_test.go:1767` 以降、`cost_test.go:758` 以降）。全体と比べるテストがあるかは、ステップ 2-4 で警告の行を足した後のテストの結果で確かめる。

**pipeline（`internal/pipeline`）:** `TestCommonTypesFieldSets`（`pipeline_test.go:432`）が `writer.Article` の欄の集合を固定している。本体のコードは変えない。

**拡張（`extension/`）:**

-   `withOptional` は `src/core/jobMessages.ts:213-223` にあり、非公開で、同じファイルの 3 か所（230・273・337 行目）から呼ばれる。`src/core/jsonShape.ts` には、`exactMembers`・`member`・`safeInteger`（103 行目）などの公開の関数がある。
-   `articleResult`（`src/core/wasmResult.ts:262`）は `exactMembers` で 7 つの欄を確かめる。結果・完成の知らせ・記録の 3 つの境界は、どれもこの関数で記事を読む（設計書 §2.1）。
-   `jobRecord.ts`・`jobMessages.ts`・`jobCoordinator.ts`・`jobView.ts` には、記事の欄を列挙するコメントがない（`git grep -n 'durationMs\|mentionsNeutralized'` がこの 4 つのファイルで 0 件）。そのため、コメントは直さない（設計書 §2.2 の「計画で確かめる」）。拡張のソースに上限の値（`4000`・`4,000`・`maxBodyChars`）はない（`git grep` で 0 件）。
-   ビューア: `src/ui/renderViewer.ts` の `ViewerElements`（32 行目）、`stateSummary`（247 行目）、`drawExisting`（273 行目）、`renderViewer`（304 行目）。`src/viewerApp.ts` の `findViewerElements`（117 行目）。`static/viewer.html` の `#state-status`（17 行目）と `#article`（18 行目）。
-   カタログ: `src/core/i18n/catalog.ts:43` の `selectionSize` が、数を受け取る関数の前例である。`formatCount` は `src/core/i18n/locale.ts:38`。
-   テスト:
    -   `test/style.test.ts` の `--warn-text`/`--warn-bg`（264-273 行目）と `--warn`/`--warn-bg`（323-330 行目）の組が、警告の色のコントラストの一覧である。`viewerSheets`（57 行目）が、ビューアの読む CSS の一覧である。
    -   `test/popupHtml.test.ts:130` の「viewer.html skeleton」の記述が、ビューアの骨組みの要素の順序（146 行目）と告知領域の数（167 行目）を固定している。警告の要素を足すと直す必要がある。
    -   `test/wasmResult.test.ts`・`test/jobMessages.test.ts`・`test/jobRecord.test.ts` が 3 つの境界の検査、`test/viewerRunner.test.ts:509` が読めない結果の `result_shape` への写し、`test/renderViewer.test.ts`（`unstored` は 262 行目ほか）と `test/viewerApp.test.ts`（保存とコピーは 359 行目ほか）がビューア、`test/renderJob.test.ts`（ジョブの状態の表示と告知）と `test/launch.test.ts` の「popup choice」の記述（同じ動画の記事の照会の表示）がポップアップを確かめる。照会の状態 `choice`（`src/core/popupView.ts:123`）は記録ではなく `ExistingState` だけを持ち、記録をこの状態へ写すのは `src/launch.ts` の `existingState` と `onRecord` なので、記録から照会の表示までを通すテストは `launch.test.ts` にある。
    -   `test/helpers/dom.ts:86` の `viewerElements` は、`findViewerElements` のテスト側の写しで、ビューアの要素を集める。
    -   `test/catalog.test.ts:104-140` が、数を受け取るカタログの関数の文を、両方の言語の表で確かめている。`en` と `ja` の鍵がそろうことは、型（`ja: Catalog`、`src/core/i18n/ja.ts:20`）がコンパイルの時点で守る。
    -   SW の送り直しの判定 `holdsResult`（`src/jobCoordinator.ts:188-191`）は、記事を `JSON.stringify` で比べる。

**テストの補助:** 新しい補助のファイル（`testutil/`・`test_helpers*.go`）は作らない。警告を持つ記事は本物の writer で作る（設計書 §1.2「テストの作り方」）。拡張のテストは、今のテストの補助（`extension/test/helpers/`）の既定の記事の値を変えず、既定の値を広げて `lengthWarning` を足した別の値を作り、それを使う（既定の値を変えると、今のテストがすべて警告のある記事を扱うことになるため）。

**型の作り方の守り:** `writer.LengthWarning` は欄が非公開なので、`internal/writer` の外では値を作れない。`internal/writer` の中で非ゼロの値を作る経路は、最終の字数の確認の関数 1 つだけにする（ステップ 2-1）。パッケージの中の複合リテラルを型で禁じる方法はないので、作る経路が 1 つであることは PR のレビューで読む。

### 1.2. 計画の際に決めたこと（2026-12-10）

人と決めたこと:

-   PR を 3 つに分ける。拡張（フェーズ 1）、Go（フェーズ 2）、文書（フェーズ 3）の順で 1 フェーズを 1 本の PR にする。採らなかった案は、文書を Go の PR に入れる 2 本の構成である。採らなかった理由は、Go の PR がコードの変更と既存のテストの書き換えだけですでに大きく、文書の直しは日本語の文のレビューで観点が違うことである。Go の PR と文書の PR の間は、`main` の文書が古いままになる。そのことは、ADR-0002 の「食い違い」の項が示す（ステップ 2-7）。人は推奨どおりに選んだ。ADR の判断: ADR にしない（PR の分け方はこのタスクの中で閉じる）。
    -   PR-1 は、形の検査とビューアの表示を分けない。ビューアの描画とテストは、形の検査が作る `lengthWarning` の型に頼る。また、分けても PR-1 の大きさはレビューに差を生むほどではない（計画の作成者の判断）。
    -   PR-2 をこれ以上分けられないのは、次の 3 つの制約による（1・2 つ目は設計書 §8、3 つ目はビルド）。1 つ目は writer と extjob を同じ PR に入れること、2 つ目は `overlong` と development.md の fake の表を同じ PR に入れること、3 つ目は `ErrTooLong` を消すと CLI がビルドできなくなることである。レビューで読み飛ばせるように、架空の記事の 2 つのファイルは、それだけのコミットにする（ステップ 2-5）。

計画の作成者が決めたこと（未決の問いとして挙げなかったもの）:

-   development.md の「ジョブの記録」の節は、表ではなく文で警告の欄を述べる（設計書 §7.4）。`extension/test/jobCodes.test.ts` は、節の中の決まった見出しの表を読み、1 列目の値を拡張のコードの集合と比べる。超過の警告は値の集合ではなく 2 つの数を持つ欄なので、表にしてもこのガードテストは読まない。節の最初の段落（記録が持つものを挙げる文）に、完成の記録が記事の中に警告の欄を持ちうることと、その 2 つの値を書き足す。ADR の判断: ADR にしない（文書の書き方で、このタスクの中で閉じる）。
-   README の不変は、PR ごとの記録した diff の読み取りで確かめる（要件書 AC-29）。比べるパスは `README.md` と `README.en.md` の 2 つで、どの PR でも差分は空になる見込みである。ADR の判断: ADR にしない。
-   画面と支援技術の手の確認（設計書 §7.2）は、Go の PR（PR-2）のレビューで行う。`overlong` の開発用のビルドが作れるのは PR-2 の後だからである。`/runplan` は手の確認を行わず、PR-2 の説明に確かめる項目を挙げる（ステップ 2-8）。ADR の判断: ADR にしない。

### 1.3. 名前の変更の一覧

本計画で名前を変えるテストは次のとおりである。ほかの節は、この表の新しい名前で書く。

| 古い名前 | 新しい名前 | 置き場所 |
|---|---|---|
| `TestWriteTooLong` | `TestWriteLengthWarning` | `internal/writer/steps_test.go` |
| `TestRunTooLongHint` | `TestRunLengthWarning` | `cmd/yt2column/run_test.go` |

`TestResumeFinalLengthCheck`（`internal/writer/artifact_test.go`）は、最終の字数の確認を確かめることは変わらないので、名前を変えない。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 拡張の形の検査とビューアの表示

この時点では Go がまだ欄を出さないので、テストは欄を持つ値を直接作って確かめる（設計書 §8 の項目 1）。

#### ステップ 1-1: `withOptional` を `jsonShape.ts` へ移す

-   **変更対象ファイル:** `extension/src/core/jsonShape.ts`、`extension/src/core/jobMessages.ts`
-   **作業内容:**
    -   [x] `withOptional` を `jsonShape.ts` へ移して公開し、`jobMessages.ts` の 3 つの呼び出しをそれに替える。振る舞いは変えない。
    -   [x] `make ext-test` が、テストを変えずに通ることを確かめる。
-   **完了条件:** `jobMessages.ts` に `withOptional` の定義が残らず、既存のテストが通る。

#### ステップ 1-2: `articleResult` の超過の警告の欄

-   **変更対象ファイル:** `extension/src/core/wasmResult.ts`、`extension/test/wasmResult.test.ts`、`extension/test/jobMessages.test.ts`、`extension/test/jobRecord.test.ts`、`extension/test/jobCoordinator.test.ts`、`extension/test/helpers/` の記事の値（必要なとき）
-   **作業内容:**
    -   [x] `LengthWarning` の型と、`ArticleResult` の省略できる `lengthWarning` を足す（設計書 §3.3）。
    -   [x] `articleResult` が、欄があるときだけそれを含めた欄の集合で `withOptional` を使って検査し、設計書 §3.3 の 3 つの条件で値を読むようにする。欄を返す位置を固定する（SW の送り直しの判定が `JSON.stringify` で比べるため。設計書 §3.3）。
    -   [x] `wasmResult.test.ts` に、`readGenerateResult` を通した受理と拒否のテストを足す。受理: 欄のない記事、条件を満たす欄。拒否は次のとおりで、どれも `result_shape` になることを確かめる。
        -   欄の全体: `null`、オブジェクトでない値（配列・文字列）、欄の追加の値、値の欠け。
        -   `bodyChars` と `limit` のそれぞれ: 0、負の値、小数、数でない値（数字の文字列を含む）、安全な整数を超える値。
        -   2 つの関係: 字数が上限と等しい値と小さい値。
        -   置き場所: 記事の外（結果の最上位で `status` と並ぶ位置）に置いた `lengthWarning`。
    -   [x] 完成でない状態の結果（`failed`）に、`lengthWarning` を持つ記事を付けた値と、最上位に `lengthWarning` を付けた値が拒否されることを確かめる。これは今の欄の集合の検査が拒否する。そのため、壊し確認では、`failed` が `article` の欄を受理するように検査を変え、このテストが失敗することを確かめる。
    -   [x] `jobMessages.test.ts` に、完成の知らせで欄を受理する場合と、知らせを拒否する場合を足す。拒否は、形に合わない欄（代表の値）、完成でない知らせに欄を持つ記事を付けた場合、最上位に `lengthWarning` を付けた場合である。
    -   [x] `jobRecord.test.ts` に、完成の記録で欄を受理する場合と、記録をないものとして扱う場合を足す。後者は、`jobMessages.test.ts` と同じ 3 つの場合である。
    -   [x] `jobCoordinator.test.ts` に 2 つのテストを足す。1 つは、欄を持つ完成の知らせを SW が受理し、記録の状態が `done` で記事と欄を持つこと。もう 1 つは、同じ知らせを送り直したときに、同じ結果として受理されること（`holdsResult` の比べ方。§1.1）。
-   **完了条件:** `make ext-test` が通る。足したテストのそれぞれについて、そのテストが確かめる振る舞いを壊すと失敗することを確かめ、コミットメッセージに書いた。壊す箇所はテストの種類ごとに選ぶ。受理するテスト（SW の記録と送り直しを含む）には、`articleResult` が欄を返す値から落とすか別の位置に置くこと、拒否するテストには、そのテストが当たる検査（3 つの条件のどれか、欄の集合の検査、オブジェクトかどうかの検査）を除くか、完成でない状態に欄を許すことを使う。

#### ステップ 1-3: 警告の文のカタログ

-   **変更対象ファイル:** `extension/src/core/i18n/catalog.ts`、`extension/src/core/i18n/en.ts`、`extension/src/core/i18n/ja.ts`、`extension/test/catalog.test.ts`（必要なとき）
-   **作業内容:**
    -   [x] ビューアのメッセージに、本文の字数と上限を受け取る関数を足し、ja と en の文を書く（設計書 §3.4「警告の文」。最終の文言はここで整える）。数は `formatCount` で書く。
    -   [x] `catalog.test.ts` の数を受け取る関数の表（§1.1）に、新しい関数の行を足す。両方の言語で、2 つの数が表示の言語の書式で文に入ることを確かめる。鍵がそろうことは型が守るので、テストを足さない。
-   **完了条件:** `make ext-test` と `make ext-typecheck` が通る。足した行が、関数の中で `formatCount` を使わないように壊すと失敗することを確かめ、コミットメッセージに書いた。

#### ステップ 1-4: ビューアの警告の要素と告知

-   **変更対象ファイル:** `extension/static/viewer.html`、`extension/static/viewer.css`、`extension/src/ui/renderViewer.ts`、`extension/src/viewerApp.ts`、`extension/test/renderViewer.test.ts`、`extension/test/viewerApp.test.ts`、`extension/test/popupHtml.test.ts`、`extension/test/style.test.ts`、`extension/test/helpers/dom.ts`、`extension/test/renderJob.test.ts`、`extension/test/launch.test.ts`
-   **作業内容:**
    -   [x] `viewer.html` の `#state-status` と `#article` の間に警告の要素を置き、`findViewerElements` と `ViewerElements` と、テスト側の `viewerElements`（`helpers/dom.ts`）に足す（設計書 §3.4「要素」）。`popupHtml.test.ts` の viewer.html の骨組みのテストを、新しい要素の順序に合わせて直す。告知領域の数は変わらない。
    -   [x] `renderViewer` が、示す記事の `lengthWarning` に従って要素を示すか隠して空にし、`drawExisting` と同じ順序で描くようにする（設計書 §3.4「描く順序」）。段落は警告の記号と文からなり、文は `textContent` で入れる。
    -   [x] `stateSummary` が、示す記事が警告を持つときだけ、状態の文の後に警告の文を足すようにする（設計書 §3.4「告知」）。
    -   [x] `viewer.css` に、要素の id の下のセレクタで警告の背景・文・記号の色を置く（設計書 §3.4「色と形」）。`style.test.ts` の 2 つの組の一覧に、ビューアの警告のセレクタを足す。ポップアップの `style.css` は変えない。
    -   [x] `renderViewer.test.ts` にテストを足す:
        -   警告を持つ完成の記録と、`unstored` の記事で、要素が示され、文が 2 つの数を含み、段落の中に記号があること。
        -   警告を持たない記事と、記事がないときに、要素が隠れて空になり、状態の要約に警告の文がないこと。警告を持つ記事の後に持たない記事を描いたときも同じであること。
        -   状態の要約が、完成の文と警告の文を同じ 1 つの書き込みで持つこと。
        -   要素がボタン・リンク・見出し・一覧を持たないこと。
        -   ja と en の表示の言語で、それぞれのカタログの文が出ること。
    -   [x] `viewerApp.test.ts` に、警告を持つ記録をビューアが読み直して示すテストと、そのときの保存とコピーの内容が `article.file` と `article.markdown` に等しく、警告の文を含まないテストを足す。
    -   [x] ポップアップの 2 つの表示のそれぞれで、警告を持つ完成の記録の表示が警告を持たない記録と同じであることを確かめるテストを足す。`renderJob.test.ts` ではジョブの状態の表示と告知を、`launch.test.ts` の「popup choice」の記述では、警告を持つ完成の記録を記録の領域に置いたときの同じ動画の記事の照会の表示と告知を確かめる。
-   **完了条件:** `make ext-test` が通る。足したテストのそれぞれが、描画を壊すと失敗することを確かめ、コミットメッセージに書いた。

#### ステップ 1-5: 拡張の検査と README の記録

-   **変更対象ファイル:** `docs/tasks/0160_length_overrun_warning/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [x] `make ext-check` を走らせ、通ることを確かめる。
    -   [x] `make test` と `make lint` を走らせ、通ることを確かめる（グリーンゲート）。
    -   [x] §7.2 の PR-1 の README の diff の記録を書く。
-   **完了条件:** `make ext-check` とグリーンゲートが通り、§7.2 に PR-1 の記録がある。

### PR-1 作成ポイント: extension shape check and viewer warning

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5

**推奨タイトル**: `feat(0160): 拡張が超過の警告の欄を受理し、ビューアに警告を示す`

**レビュー観点**: 3 つの境界で、警告の欄の形に合わない値と完成でない状態の欄を直さずに拒否すること / 警告の要素と状態の要約への文の追加が、ポップアップと共有する描画に入っていないこと / 警告のない記事や記事がないときに、古い警告と告知が残らないこと / 警告の文と記号のコントラストの一覧に、ビューアのセレクタがライトとダークの両方で入っていること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-2 は、信頼できない入力の 3 つの境界が共有する読み取り（`articleResult`）に、省略できる欄の検査を足す高リスクのステップである。軽いモデルでは、形に合わない値を直して受理したり、完成でない状態の欄の拒否を落としたり、検査を境界ごとに写して判定がずれたりするおそれがある。新しい境界や検査の仕組みは作らず、今の厳格な検査に欄を足すだけで、受け手を先に入れるので移行の期間の危険もない。そのため、パネルの条件（セキュリティの関門・移行）には当たらないと判断した

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1397
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: Go の超過の警告

writer・CLI・extjob・開発用の fake は同じ PR に入れる（設計書 §8 の順序の制約）。

**コミットの単位:** ステップ 2-1〜2-4 は 1 つのコミットにまとめる。`ErrTooLong` を消すと、writer のテスト、`TestCommonTypesFieldSets`、CLI の本体とテストが同時にビルドできなくなるか失敗する。また、pre-commit の `go-test` フック（`.pre-commit-config.yaml:10-15`）が、Go のファイルを変えるコミットごとに `go test -tags test -race ./...` を走らせる。途中のコミットを通すために、`ErrTooLong` を戻したりテストを消したりしない。壊し確認の結果は、このコミットのメッセージにまとめて書く。このフェーズの Go のファイルを変えるコミットでは、どれもコミットの前に `make fmt` を走らせる（`make fmt` はまだコミットしていない Go のファイルだけを整えるので、コミットの後では何も整えない）。

#### ステップ 2-1: writer の `LengthWarning` と最終の字数の確認

-   **変更対象ファイル:** `internal/writer/length.go`、`internal/writer/writer.go`、`internal/writer/shorten.go`、`internal/writer/errors.go`、`internal/writer/output.go`、`internal/writer/prompt.go`
-   **作業内容:**
    -   [x] `length.go` に `LengthWarning` の型と 3 つのメソッド（設計書 §3.1）と、本文から警告を作る最終の字数の確認の関数を置く。`internal/writer` の中で非ゼロの `LengthWarning` を作るのは、この関数だけにする。
    -   [x] `Article` に `LengthWarning` の欄を足し、`newArticle` が受け取って入れるようにする。
    -   [x] `WriteWithProgress` の最終の確認を、`w.shorten != nil` の条件なしに必ず行い、失敗の代わりに警告を作るようにする。確認は失敗しなくなるので、`StageFinished(StageReview)` を出す順序は今のまま変えない。
    -   [x] `runShorten` から字数の確認を除き、そのコメントを直す。`tooLongError` を消す。
    -   [x] `checkReusedReviewLength` とその呼び出しとコメント、`reusedChainUsage` を消す。
    -   [x] `errors.go` から `ErrTooLong` を消す。
    -   [x] `WriteWithProgress` の進捗の契約のコメント（§1.1）と、`Write` のコメントのうち、字数の超過を失敗と読める部分を直す。`prompt.go:34` の `MaxBodyChars` のコメントを、失敗の上限と読めない形に直す。
-   **完了条件:** ステップ 2-4 までを終えたときに、モジュール全体がビルドできる。

#### ステップ 2-2: writer のテスト

-   **変更対象ファイル:** `internal/writer/steps_test.go`、`internal/writer/artifact_test.go`、`internal/writer/progress_test.go`、`internal/writer/usage_test.go`、必要なら `internal/writer/length_test.go`
-   **作業内容:**
    -   [x] `TestWriteTooLong` を `TestWriteLengthWarning` に名前を変え（§1.3）、3 つの場合を警告を確かめる場合に書き換える。次の場合を足す:
        -   字数の調整が上限を超える本文を返す: 検証・推敲へ進み、字数の調整の呼び出しは 1 回で、記事が警告を持つ。
        -   検証・推敲が本文を上限を超えるまで伸ばす: 警告を持つ。検証・推敲を行わない設定でも、上限を超えれば警告を持つ。
        -   途中で上限を超え、字数の調整か検証・推敲で上限以内になる: 警告を持たない。
        -   字数の調整が元より長い本文を返す: その本文が検証・推敲に渡る。
        -   字数の調整を行わない設定（`--no-shorten` に当たる）で上限を超える: 警告を持つ。
        -   上限を超えた本文の後で検証・推敲が失敗する: エラーを返し、ゼロ値の記事を返す。
        -   どの場合も、警告の字数は返す記事の本文の字数に等しく、上限は 4,000 である。
    -   [x] `TestResumeFinalLengthCheck` を、再利用した検証・推敲の本文が上限を超えるときに、再開が拒否されず、警告を持つ記事を返すテストに書き換える。`--after shorten` で上限を超えた字数の調整の出力を再利用する場合を足す。
    -   [x] `artifact_test.go` に、上限を超えた字数の調整の結果が工程の終わりに保存されることを確かめるテストを足す（今の保存のテストに場合を足す形でよい）。
    -   [x] `progress_test.go` の `TestWriteWithProgressFailures` の 2 行（「reused review over the limit」と「final length check」）を、この失敗の表から成功の進捗を確かめるテスト（`TestWriteWithProgressOrder` など）へ移し、成功の進捗の行に書き換える。失敗の表はエラーとゼロ値の記事を要求するので、成功する行はそこに置けない。各行の期待する進捗は、その行で走る工程に合わせる（「final length check」は字数の調整を飛ばすので `StageShorten` は `StageSkipped` のまま、再開の行は再開した工程からの進捗）。
    -   [x] 字数の調整が上限を超えた本文を返し、検証・推敲が成功する場合の成功の進捗の行を新しく足し、生成・字数の調整・検証・推敲の 3 つの工程がどれも開始と終了を受けることを確かめる（AC-13）。
    -   [x] `usage_test.go` の「final length check after review」を、成功した記事が生成と検証・推敲の両方の使用量と警告を持つことを確かめるテストに書き換え、副テストの名前もそれに合わせる。`TestTokenUsageErrorTransparent` の番兵を、`internal/writer` のほかの公開の番兵（例: `ErrMalformedOutput`）に替える。
    -   [x] `LengthWarning` のメソッドのゼロ値の振る舞い（`Present` が偽で、2 つの値が 0）を確かめるテストを置く（`length_test.go` があればそこに足す）。
    -   [x] 書き換えたテストと足したテストのそれぞれについて、そのテストが確かめる振る舞いを壊して失敗することを確かめる。壊す箇所はテストごとに選ぶ（例: 警告があるべき場合には、最終の確認に `w.shorten != nil` の条件を戻すか、警告を作る関数が常にゼロ値を返すようにする。途中で超えて最後に上限以内の場合には、警告を途中の本文から作る。長くなった字数の調整の出力を使う場合には、元の本文に戻す。上限を超えた後の失敗の場合には、エラーを捨てて記事を返す）。
-   **完了条件:** ステップ 2-4 までを終えたときに、`go test -tags test -race ./internal/writer/...` が通る。

#### ステップ 2-3: `writer.Article` の欄の集合を固定するガードテスト

-   **変更対象ファイル:** `internal/pipeline/pipeline_test.go`
-   **作業内容:**
    -   [x] `TestCommonTypesFieldSets` の `writer.Article` の期待の集合に、`LengthWarning`（型 `writer.LengthWarning`）を足す。
-   **完了条件:** ステップ 2-4 までを終えたときに、`go test -tags test -race ./internal/pipeline/...` が通る。

#### ステップ 2-4: CLI の警告の行

-   **変更対象ファイル:** `cmd/yt2column/run.go`、`cmd/yt2column/run_test.go`、`cmd/yt2column/cost_test.go`、`cmd/yt2column/token_test.go`
-   **作業内容:**
    -   [x] `reportSuccess` が、記事が警告を持つとき、`reportStepSummary` の直後に警告の行を書くようにする（設計書 §3.6）。行の値は本文の字数と上限の 2 つの整数だけにする。`reportSuccess` のコメント（`run.go:764-768`。書く行を挙げている）に警告の行を足す。
    -   [x] `reportStepHints` から `ErrTooLong` の分岐を消し、関数のコメントを直す。`--no-review` のヒントは残す。
    -   [x] `--no-shorten` の説明を、`"do not shorten an over-long body, and do not check the final length"` から、本文を縮めないことだけを述べる文に替える（例: `"do not shorten an over-long body"`。最終の文は実装の際に決める）。
    -   [x] `TestRunTooLongHint` を `TestRunLengthWarning` に名前を変え（§1.3）、次を確かめるテストに書き換える:
        -   上限を超える応答の実行が終了コード 0 で終わり、`--out` のファイルが警告を持たない記事と同じ書式で、警告の行が出て、`--keep-cache` がないときに動画のキャッシュが消えること。
        -   警告の行の全体が、固定の文と 2 つの数からなる期待の行と一致し、標準エラー出力が fake の応答の題名と本文の文字列を含まないこと（設計書 §7.1「CLI」）。
        -   `--no-shorten` のヒントが出ないこと。
        -   `--no-shorten` を付けた実行でも警告の行が出ること。
        -   上限以内の応答の実行では警告の行が出ないこと。
        -   `--artifacts` と `--after review` で、上限を超える検証・推敲の本文を保存した出力から再開した実行が、終了コード 0 で終わり、`--out` のファイルを書き、警告の行を出すこと。
        -   `--artifacts` と `--after shorten` で、上限を超える字数の調整の本文を保存した出力から再開した実行が、同じく終了コード 0 で終わり、警告の行を出すこと。
        -   再開の 2 つの場合は、今の再開のテストの補助（`saveArtifactsOnce` など、`run_test.go` の `--after` のテスト）を使う。
    -   [x] `cost_test.go` と `token_test.go` の「length limit after review」を、同じ入力で終了コード 0 で終わり、警告の行と、生成と検証・推敲の両方の費用と使用量の行が出ることを確かめるテストに書き換え、副テストの名前もそれに合わせる（設計書 §7.1）。
    -   [x] `go test -tags test -race ./cmd/yt2column/...` を走らせ、警告の行が増えたことで失敗するテスト（標準エラー出力の全体と比べるテスト）があれば、警告の行を期待に足して直す。
    -   [x] 書き換えたテストと足したテストのそれぞれについて、そのテストが確かめる振る舞いを壊して失敗することを確かめる（例: 警告の行を確かめるテストには、警告の行を書く処理を消す。上限以内で行がないことを確かめるテストには、警告の行を常に書く。ヒントがないことを確かめるテストには、ヒントを戻す）。
    -   [x] ステップ 2-1〜2-4 を 1 つのコミットにする。コミットの前に `make fmt` を走らせ、`make test` と `make lint` が通ることを確かめる。
-   **完了条件:** `make test` と `make lint` が通り、ステップ 2-1〜2-4 の壊し確認の結果がコミットメッセージにある。

#### ステップ 2-5: 開発用の fake の記事の種類 `overlong`

-   **変更対象ファイル:** `internal/llm/devfake/scenario.go`、`internal/llm/devfake/articles.go`、`internal/llm/devfake/client.go`、`internal/llm/devfake/articles/` の 2 つの新しいファイル、`internal/llm/devfake/articles_test.go`、`internal/llm/devfake/scenario_test.go`、`internal/llm/devfake/client_test.go`、`docs/dev/guides/development.md`
-   **作業内容:**
    -   [x] 種類 `overlong` を、§1.1 の 5 か所の列挙と `articles.go` の 2 か所に足す（設計書 §3.5）。下書きと縮めた本文の 2 つの架空の日本語の記事のファイルを `articles/` に置き、この 2 つのファイルだけのコミットにする（ほかのテストを壊さないので、単独でコミットできる）。
    -   [x] 字数の調整の呼び出しの応答を記事の種類から選び、`generationClient.Generate` のコメントを直す。`TestJobResponses`（`client_test.go:96`）の字数の調整の呼び出しの期待を、種類ごとの応答に直す（§1.1）。
    -   [x] `FailAtShorten` を `long` と `overlong` で受理し、その判定のコメントと `NewScenario` のコメント（`scenario.go:228-233`）を直す。
    -   [x] 列挙の外の値として `ArticleElements + 1` を使う 3 か所（§1.1）を、最後の種類に 1 を足した値に替える。
    -   [x] `TestArticlesPassWriter` のコメントを直し、字数の調整が走る種類の期待（`articles_test.go:75`）を `long` と `overlong` にする。`overlong` だけが警告を持ち、ほかの種類が持たないことを確かめる。`overlong` の下書きと縮めた本文が上限を超え、縮めた本文が下書きより短いことを確かめるテストを置く（設計書 §7.1「devfake」）。
    -   [x] `scenario_test.go` と `client_test.go` の、種類を列挙するテストと `-fail-at shorten` の受理のテストに `overlong` を足す。
    -   [x] `development.md` の `-article` と `FAKE_ARTICLE` の表に `overlong` を足し、組み合わせの規則の 2 つの文（「`long` のときだけ受理する」）を `long` と `overlong` に直す（設計書 §8 の「開発用の fake と development.md」）。この表の変更と `devfake.Articles()` の変更は同じコミットにする（`TestDevelopmentDocsDevBuild` が両者を比べるため）。
    -   [x] 足したテストのそれぞれについて、`overlong` の字数の調整の応答を `long_shortened.md` に戻すか、`FailAtShorten` の受理から `overlong` を除いて、失敗することを確かめ、コミットメッセージに書く。
-   **完了条件:** `go test -tags test -race ./internal/llm/devfake/... ./internal/extjob/... ./cmd/yt2column/...` が通る（`TestDevelopmentDocsDevBuild` と、記事の種類を表で回す extjob のテストを含む）。

#### ステップ 2-6: extjob の結果の欄

-   **変更対象ファイル:** `internal/extjob/run.go`、`internal/extjob/run_test.go`、`internal/extjob/result_test.go`
-   **作業内容:**
    -   [x] `LengthWarning` の型と `ArticleResult` の `lengthWarning` の欄を足し、`articleResult` が `writer.Article.LengthWarning.Present()` のときだけ欄を作るようにする（設計書 §3.2）。
    -   [x] `TestRunWithFakeClientsIsDone` の表に `overlong` の行を足し、3 つの工程がどれも `done` になることを確かめる。
    -   [x] `result_test.go` に、`Run` に開発用の fake の `overlong` と `standard` の記事を通し、完成の結果の JSON を読んで記事の欄を確かめるテストを足す（`doneResult` は使わない。§1.1、設計書 §1.2）。`overlong` の結果の `article` が、`bodyChars` が上限より大きく `limit` が 4,000 の `lengthWarning` を持ち、警告のない記事の結果が欄を持たないことを確かめる。欄の JSON の中の名前（`lengthWarning`・`bodyChars`・`limit`）、置き場所（`article` の中）、値がちょうど 2 つであることを確かめる。形は、設計書 §3.2 の例と、PR-1 の拡張の検査（設計書 §3.3）が受理する形に合わせる。
    -   [x] 足したテストが、欄を常に出すように壊したとき（警告のない場合）と、欄を出さないように壊したとき（`overlong` の場合）に失敗することを確かめ、コミットメッセージに書く。
-   **完了条件:** `go test -tags test -race ./internal/extjob/... ./cmd/yt2column-extjob/...` が通る。

#### ステップ 2-7: ADR-0002 の食い違いの項の書き換え

-   **変更対象ファイル:** `docs/dev/adr/0002-post-generation-steps.md`
-   **作業内容:**
    -   [x] PR を作る前に、`git grep -nE 'issues/1303([^0-9]|$)' origin/main -- docs/dev/adr/` で食い違いの項を探して読む（[ADR の規約](../../dev/conventions/adr.md)「Discrepancy statements」）。
    -   [x] ADR-0002 の「食い違い」の項を、コード（`internal/writer`）は決定に合ったので除き、残る文書（cli.md・generation.md・project_overview.md・production_profile.md・claude_output_limit.md・INSTALL.md。要件書 AC-25・AC-26 の挙げる箇所）だけを述べる形に書き換える。編集上の訂正の第 2 種なので、ADR の規約の「Editorial corrections」の記録のとおり、コミットメッセージに `Editorial correction: ` で始まる訂正の行を書き、PR の説明に訂正の段落を書く。
-   **完了条件:** 項がコードを挙げず、残る文書を挙げる。

#### ステップ 2-8: グリーンゲートと記録

-   **変更対象ファイル:** `docs/tasks/0160_length_overrun_warning/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [x] `make test` と `make lint` を走らせ、通ることを確かめる（グリーンゲート）。
    -   [x] `make deadcode` を走らせ、出力がないことを確かめる。
    -   [x] `make ext-check` を走らせ、通ることを確かめる（`make ext-build-dev` が、`devfake` を使う開発用の記事生成モジュールをビルドするため）。
    -   [x] `git grep -n -e ErrTooLong -e tooLongError -e checkReusedReviewLength -e reusedChainUsage -e TestWriteTooLong -e TestRunTooLongHint -- '*.go'` を走らせ、出力がないことを確かめ、その出力（空）とコミットを PR の説明に書く。
    -   [x] §7.2 の PR-2 の README の diff の記録を書く。
    -   [x] PR の説明に、レビューで行う手の確認（§4「手の確認」）の項目と、各項目の結果を書く欄を設ける。
-   **完了条件:** 上の検査が通り、§7.2 に PR-2 の記録がある。

### PR-2 作成ポイント: writer length warning, extjob, devfake, and CLI

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8

**推奨タイトル**: `feat(0160): 本文の字数の超過で記事を失敗させず、超過の警告を付けて渡す`

**レビュー観点**: 最終の字数の確認が、字数の調整と検証・推敲の有無と再開する工程によらず必ず行われ、失敗を確かめていた既存のテストが消されずに書き換えられていること / CLI の警告の行が 2 つの数だけを含み、`--out` の書式と終了コードとキャッシュの削除が警告のない成功と同じであること / extjob の `lengthWarning` の欄の名前・置き場所（`article` の中）・出す条件が、PR-1 の `articleResult` の検査と一致すること / `overlong` の開発用のビルドで、ビューアの表示・ライトとダークの見た目・スクリーンリーダーの告知を手で確認したこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 2-1 は、工程と再開と進捗の知らせが絡む writer の流れから失敗の経路を除く複雑なステップであり、ステップ 2-6 は PR-1 の検査と一致しなければならない欄の形を出す。軽いモデルでは、最終の確認に今の条件を残したり再開の経路で警告を落としたり（2-1）、失敗を確かめていたテストを書き換えずに消したり（2-2・2-4）、欄の名前・置き場所・出す条件を拡張の検査とずらして超過した記事をすべて `result_shape` にしたり（2-6）するおそれがある。受け手は PR-1 で先に入っており、この PR は移行の期間を作らないので、パネルの条件には当たらないと判断した

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1403
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 文書

#### ステップ 3-1: 現在の仕様の文書と利用者向けの文書

-   **変更対象ファイル:** `docs/dev/production_profile.md`、`docs/dev/project_overview.md`、`docs/dev/guides/generation.md`、`docs/dev/guides/cli.md`、`docs/dev/guides/claude_output_limit.md`、`INSTALL.md`、`docs/dev/guides/development.md`
-   **作業内容:**
    -   [x] `production_profile.md` の「製品の制約」の 5 を、要件書 AC-25 のとおりに書き直す。
    -   [x] 要件書 AC-26 が挙げる箇所（project_overview.md の「パイプライン」、generation.md の字数の調整の項、cli.md の `--no-shorten` と `--after review` の記述、claude_output_limit.md の測定の手順、INSTALL.md の工程の説明）を、超過した記事に警告を付けて出す形に直す。最終の字数の確認を指す語は、用語集の「最終の字数の確認」にそろえる。
    -   [x] cli.md に、警告の行の文言が安定した契約ではないことと、超過を失敗にする以前の振る舞いに戻すフラグがないことを書く（設計書 §3.6）。`--no-shorten --no-review` を「以前の版の振る舞いに戻す」と述べる文（今の 61 行目）が、最終の字数の確認の警告と食い違わないかを読み、食い違えば直す。
    -   [x] INSTALL.md に、要件書 AC-27 のとおり、警告の付いた記事が完成として扱われることと、生成し直す手順を書く。ボタンの名前は、カタログの文のとおりに書く。
    -   [x] development.md の「ジョブの記録」の節の最初の段落に、完成の記録が記事の中に超過の警告の欄（本文の字数と上限）を持ちうることを書く（§1.2）。
    -   [x] 上の文書が、Go の PR（PR-2）でマージされたコードと CLI の出力に合うことを、コードを読んで確かめる。
-   **完了条件:** 直した文書が、超過で記事が失敗するとも、`--no-shorten` が最終の字数の確認を省くとも述べない。

#### ステップ 3-2: ADR-0002 の食い違いの項の削除

-   **変更対象ファイル:** `docs/dev/adr/0002-post-generation-steps.md`
-   **作業内容:**
    -   [x] PR を作る前に、`git grep -nE 'issues/1303([^0-9]|$)' origin/main -- docs/dev/adr/` で食い違いの項を探して読む。
    -   [x] 食い違いがなくなったことをステップ 3-1 の文書で確かめ、ADR-0002 の「食い違い」の項を消す。編集上の訂正の第 2 種として、コミットメッセージに訂正の行を書き、PR の説明に訂正の段落を書く。
-   **完了条件:** ADR-0002 に #1303 を指す食い違いの項がない。

#### ステップ 3-3: 文書の検査と記録

-   **変更対象ファイル:** `docs/tasks/0160_length_overrun_warning/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [x] `make doc-guard` と `make test` と `make lint` を走らせ、通ることを確かめる（グリーンゲート）。
    -   [x] `make ext-test` を走らせ、通ることを確かめる（INSTALL.md と development.md を読む拡張のテストがあるため。`CLAUDE.md`「Development Notes」）。
    -   [x] §7.2 の PR-3 の README の diff の記録を書く。
-   **完了条件:** 上の検査が通り、§7.2 に PR-3 の記録がある。

### PR-3 作成ポイント: documents and ADR discrepancy removal

**対象ステップ**: 3-1 / 3-2 / 3-3

**推奨タイトル**: `docs(0160): 本文の字数の超過を警告にした後の振る舞いに文書を合わせる`

**レビュー観点**: 直した文書が、警告の付いた記事を完成として述べ、拡張と CLI で利用者が見るものを正しく述べていること / 最終の字数の確認を指す語が文書の中でそろっていること / INSTALL.md の生成し直す手順のボタンの名前が画面のとおりであること / ADR-0002 の食い違いの項を消してよいだけ、文書が直っていること

**実装モデル要件**: low

**判定理由**: 新しい設計の判断、パネルの条件、競合する手法、2 つ以上の Conditional checks、孤立した高リスクのステップのいずれにも当たらないため。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1404
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1（PR-1 のマージ）:** 拡張が超過の警告の欄を受理し、ビューアが示す。Go はまだ欄を出さないので、利用者の見る振る舞いは変わらない。
-   **M2（PR-2 のマージ）:** 超過した記事が警告を付けて完成になる。CLI は警告の行を出す。
-   **M3（PR-3 のマージ）:** 文書が新しい振る舞いを述べ、ADR-0002 の食い違いの項がなくなる。

順序は設計書 §8 の制約に従う。拡張の受理（PR-1）は Go が欄を出す（PR-2）より前に入る。writer・extjob・CLI・開発用の fake と development.md の fake の表は、同じ PR（PR-2）に入る。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 | 拡張の形の検査、ビューアの警告の表示、カタログ、CSS | standard+high-review | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8 | writer・extjob・開発用の fake・CLI と既存のテストの書き換え、ADR-0002 の食い違いの項の書き換え | standard+high-review | auto |
| PR-3 | 3-1 / 3-2 / 3-3 | 文書の直しと ADR-0002 の食い違いの項の削除 | low | auto |

## 4. テスト戦略 (Test Strategy)

-   **ユニットテスト（Go）:** writer は fake の LLM で、字数の調整と検証・推敲の組み合わせ、再開、進捗、使用量を確かめる（ステップ 2-2）。extjob は開発用の fake の `overlong` を `Run` に通し、結果の JSON を確かめる（ステップ 2-6）。CLI は `newRunEnv` の fake の LLM に上限を超える応答を返させ、保存した出力からの再開も確かめる（ステップ 2-4）。警告を持つ記事は本物の writer で作り、writer に警告を作る補助を足さない（設計書 §1.2）。
-   **ユニットテスト（拡張）:** 3 つの境界の検査、ビューアの描画と告知、保存とコピー、ポップアップの不変、コントラストの一覧を確かめる（ステップ 1-2〜1-4）。Go の出力との組み合わせは、PR-2 の後、開発用のビルドの手の確認で見る。
-   **既存のテストの書き換え:** 失敗を確かめていたテストは消さずに書き換える（§1.1 の一覧、§1.3）。
-   **後方互換:** ジョブの記録と結果の版は上げない。欄のない記録と結果は今のまま読めることを、ステップ 1-2 の受理のテストで確かめる。
-   **手の確認（PR-2 のレビュー）:** `make ext-build-dev FAKE_ARTICLE=overlong` の拡張で、次を確かめる（設計書 §7.2）。結果は、PR-2 の説明の手の確認の欄に項目ごとに書く（ステップ 2-8）。
    -   ビューアの警告の表示と、ライトとダークの見た目。
    -   スクリーンリーダーでの告知。実行中のビューアで完成したときに完成の文と警告の文の両方が読まれることと、後から開いたビューアでの告知。
    -   閉じたタブの復元と、読み込み直しの後の表示。
-   **実行の経路:** どの自動テストも `make test` か `make ext-test` で走る。本物の LLM は呼ばない。

## 5. リスク管理 (Risk Management)

-   **受け手の順序を崩す:** PR-1 より先に PR-2 が入ると、上限を超えた記事がすべて `result_shape` になる。PR の順序は §3.2 で固定し、PR-2 は PR-1 のマージの後に作る。
-   **書き換えでテストが弱くなる:** 失敗を確かめていたテストを書き換えると、確かめる内容が薄くなりうる。各テストを壊して失敗することを確かめ、コミットメッセージに書く（各ステップの完了条件）。
-   **全体と比べる標準エラー出力のテスト:** 警告の行が増えて、想定していない CLI のテストが失敗しうる。ステップ 2-4 の最後に CLI のテストを走らせて直す。
-   **文書が古い期間:** PR-2 と PR-3 の間、`main` の文書は超過を失敗と述べる。ADR-0002 の食い違いの項がそれを示し（ステップ 2-7）、PR-3 が直す。
-   **告知の読み上げの差:** 告知領域を書き換えたときに、支援技術が両方の文を読むかは、支援技術とブラウザによる（設計書 §3.4）。PR-2 のレビューの手の確認で見て、読まれないときは決定の変更として人と決める。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5）
-   [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8）
-   [ ] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3）

名前の変更と削除の取り残し（`make lint` と `make test` では見つからない、コメントの中の名前）は、ステップ 2-8 の `git grep` で確かめる。

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

### 7.1. 検証の表

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 字数の調整の後に上限を超えても失敗せず、検証・推敲へ進み、字数の調整は 1 回 | `test` | `internal/writer/steps_test.go::TestWriteLengthWarning` | 2-1, 2-2 |
| AC-02 | 最終の確認で上限を超えれば成功し、警告の字数は本文の字数、上限は 4,000 | `test` | `internal/writer/steps_test.go::TestWriteLengthWarning`、`internal/writer/usage_test.go::TestWriteRunUsagePerStage`（副テスト「an over-limit body after review keeps both usages and warns」） | 2-1, 2-2 |
| AC-03 | 最終の本文が上限以内なら警告なし | `test` | `internal/writer/steps_test.go::TestWriteLengthWarning`、`internal/llm/devfake/articles_test.go::TestArticlesPassWriter` | 2-2, 2-5 |
| AC-04 | 字数の調整が元より長い本文を返しても、それを使う | `test` | `internal/writer/steps_test.go::TestWriteLengthWarning` | 2-2 |
| AC-05 | ほかの失敗は失敗のまま。上限を超えた後の次の工程の失敗も失敗 | `test` | `internal/writer/steps_test.go::TestWriteLengthWarning`（上限を超えた後の検証・推敲の失敗）。空の応答・打ち切りなどは既存の writer のテストが確かめ続ける | 2-2 |
| AC-06 | 本文の字数を理由とするエラーを返さない（`ErrTooLong` がない） | `test`, `manual` | `internal/writer/steps_test.go::TestWriteLengthWarning`（上限を超えてもエラーがない）。`ErrTooLong` の定義と参照がないことは、ステップ 2-8 の `git grep` の出力（PR の説明に書く）を PR のレビューで読む | 2-1, 2-2, 2-8 |
| AC-07 | 完成の記録が記事と警告を持ち、上限以内の記録は持たない | `test` | `internal/extjob/result_test.go::TestResultLengthWarning`、`extension/test/jobCoordinator.test.ts`（ステップ 1-2）、`extension/test/jobRecord.test.ts` | 1-2, 2-6 |
| AC-08 | 結果と完成の知らせで、警告が値を持つ欄として渡る | `test`, `manual` | `internal/extjob/result_test.go::TestResultLengthWarning`（JSON の `lengthWarning`）、`extension/test/wasmResult.test.ts`、`extension/test/jobMessages.test.ts`。文字列の中身から推し量っていないことは PR のレビューで読む | 1-2, 2-6 |
| AC-09 | 警告を持つ記録と `unstored` の記事でビューアが示し、持たなければ示さない | `test`, `manual` | `extension/test/renderViewer.test.ts`、`extension/test/viewerApp.test.ts`（ステップ 1-4）。読み込み直し・タブの復元は PR-2 のレビューの手の確認 | 1-4 |
| AC-10 | 保存とコピーの内容が警告を含まない | `test` | `extension/test/viewerApp.test.ts`（ステップ 1-4） | 1-4 |
| AC-11 | ポップアップの表示と告知が警告のない記録と同じ | `test` | `extension/test/renderJob.test.ts`（ジョブの状態の表示と告知）、`extension/test/launch.test.ts`（「popup choice」の記述。同じ動画の記事の照会の表示と告知）。どちらもステップ 1-4 で足したテスト | 1-4 |
| AC-12 | 警告の文が ja と en のカタログにあり、表示の言語の文を示す | `test` | `extension/test/catalog.test.ts`（数を受け取る関数の表の行）、`extension/test/renderViewer.test.ts`（ステップ 1-3・1-4） | 1-3, 1-4 |
| AC-13 | 字数の調整が上限を超え検証・推敲が成功したとき、工程がすべて `done` | `test` | `internal/writer/progress_test.go::TestWriteWithProgressOrder`（行「shorten result over the limit and review succeeds」）、`internal/extjob/run_test.go::TestRunWithFakeClientsIsDone`（`overlong` の行） | 2-2, 2-6 |
| AC-14 | 完成の告知と警告の告知が失われず、フォーカスを動かさない | `test`, `manual` | `extension/test/renderViewer.test.ts`（状態の要約が両方の文を 1 つの書き込みで持つ）。読み上げは PR-2 のレビューの手の確認 | 1-4 |
| AC-15 | 色だけでなく文と記号でも示す | `test`, `manual` | `extension/test/renderViewer.test.ts`（段落が記号と文を持つ）。見た目は PR-2 のレビューの手の確認 | 1-4 |
| AC-16 | 文 4.5:1・記号 3:1 をライトとダークで満たす | `test` | `extension/test/style.test.ts`（ビューアのセレクタを足した 2 つの組） | 1-4 |
| AC-17 | 操作の対象を持たず、正しい要素で示し、`lang` と一致する | `test`, `manual` | `extension/test/renderViewer.test.ts`（ボタン・リンク・見出し・一覧がない、言語ごとの文）、`extension/test/popupHtml.test.ts`（viewer.html の骨組み）。アニメーションがないことは PR のレビューで CSS を読む | 1-4 |
| AC-18 | CLI が公開し、警告の行を出し、終了コード 0、キャッシュを消す | `test` | `cmd/yt2column/run_test.go::TestRunLengthWarning`、`cmd/yt2column/cost_test.go`・`cmd/yt2column/token_test.go` の副テスト「length warning after review keeps both stages' lines」 | 2-4 |
| AC-19 | `--no-shorten` でも確認して警告する | `test` | `internal/writer/steps_test.go::TestWriteLengthWarning`（字数の調整を行わない設定）、`cmd/yt2column/run_test.go::TestRunLengthWarning`（`--no-shorten`） | 2-2, 2-4 |
| AC-20 | `--after review` で上限を超える本文を再利用しても拒否せず、公開して警告する | `test` | `cmd/yt2column/run_test.go::TestRunLengthWarning`（`--after review` の場合）、`internal/writer/artifact_test.go::TestResumeFinalLengthCheck` | 2-2, 2-4 |
| AC-21 | 上限を超えた字数の調整の出力を保存し、`--after shorten` で再利用して警告する | `test` | `internal/writer/artifact_test.go::TestWriteSavesOverLimitShortenOutput`、`internal/writer/artifact_test.go::TestResumeFinalLengthCheck`（`--after shorten`）、`cmd/yt2column/run_test.go::TestRunLengthWarning`（`--after shorten` の場合） | 2-2, 2-4 |
| AC-22 | 上限以内では警告の行を出さない | `test` | `cmd/yt2column/run_test.go::TestRunLengthWarning` | 2-4 |
| AC-23 | `--no-shorten` のヒントを出さない | `test` | `cmd/yt2column/run_test.go::TestRunLengthWarning` | 2-4 |
| AC-24 | 警告の行が記事の文字列を含まず、2 つの数だけを含む | `test` | `cmd/yt2column/run_test.go::TestRunLengthWarning`（行の全体の一致と、題名と本文の文字列を含まないこと） | 2-4 |
| AC-25 | production_profile.md の制約 5 の内容 | `manual` | PR-3 のレビューで読む | 3-1 |
| AC-26 | 文書が超過を失敗とも、`--no-shorten` が確認を省くとも述べない | `manual` | PR-3 のレビューで読む | 3-1 |
| AC-27 | INSTALL.md が警告の付いた記事の扱いと生成し直す手順を述べる | `manual` | PR-3 のレビューで読む。INSTALL.md を読む拡張のテストを `make ext-test` で走らせるのは、内容の検証ではなく、壊していないことの確かめである（ステップ 3-3） | 3-1 |
| AC-28 | development.md のジョブの記録の節が警告の欄とその値を述べる | `manual` | PR-3 のレビューで読む。`extension/test/jobCodes.test.ts` は節の値の表だけを読むので、この文の検証ではない（ステップ 3-3 で、壊していないことを確かめる） | 3-1 |
| AC-29 | README が字数の超過で失敗すると述べるように変わらない | `diff` | §7.2 の記録した diff の読み取り（PR ごと） | 1-5, 2-8, 3-3 |
| AC-30 | 受理する警告の形 | `test` | `extension/test/wasmResult.test.ts`（ステップ 1-2 の受理と拒否） | 1-2 |
| AC-31 | 結果の形の不正は `internal`・`result_shape` | `test` | `extension/test/wasmResult.test.ts`（拒否が `result_shape`）、`extension/test/viewerRunner.test.ts`（読めない結果の `result_shape` への写し。既存） | 1-2 |
| AC-32 | 完成の知らせの形の不正を SW が拒否し、記録を変えない | `test` | `extension/test/jobMessages.test.ts`（ステップ 1-2） | 1-2 |
| AC-33 | 読み直した記録の形の不正は記録なし | `test` | `extension/test/jobRecord.test.ts`（ステップ 1-2） | 1-2 |
| AC-34 | 欄を持てるのは完成だけ | `test` | `extension/test/wasmResult.test.ts`・`extension/test/jobMessages.test.ts`・`extension/test/jobRecord.test.ts`（完成でない状態に欄を持つ記事を付けた場合と、最上位に欄を付けた場合） | 1-2 |

### 7.2. README の diff の記録（AC-29）

記録した diff の読み取りで確かめる。比べるパスは `README.md` と `README.en.md` だけで、本計画書は含めない。PR ごとに 1 つの記録を、その PR の `/runplan` が書く。

PR-1:

Diff record (AC-29):

- Compared paths: `README.md` `README.en.md`
- Merge-base: `e06691ac26096b6a17fca8ae41471e9ba8c0c3d1`
- Compared commit: `7b22670371e241dbaf62424356f405381eebba42`

Path diff:

````text
````

PR-2:

Diff record (AC-29):

- Compared paths: `README.md` `README.en.md`
- Merge-base: `c51c4676e6638ca9b789b544f17a613f7ba44e10`
- Compared commit: `80ba15b5909cf4644e1b83d7b1c31e056ece873a`

Path diff:

````text
````

PR-3:

Diff record (AC-29):

- Compared paths: `README.md` `README.en.md`
- Merge-base: `b8f764498f619059576605abb56000d144dfa764`
- Compared commit: `ce5001519ad3899151912405504b18b15f5fd662`

Path diff:

````text
````

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-34 がすべて §7.1 のとおりに確かめられている。
-   `make test`、`make lint`、`make deadcode`、`make ext-check`、`make doc-guard` が通る。
-   書き換えたテストと足したテストの壊し確認の結果が、コミットメッセージにある。
-   PR-2 のレビューで、§4 の手の確認が済んでいる。

## 9. 次のステップ (Next Steps)

1. 本計画書の PR をレビューし、`/runpr` で承認してマージする。
2. `/runplan 0160` で PR-1 を実装し、PR を開く。
3. PR-1 のマージの後、PR-2 を実装する。PR-2 のレビューで、§4 の手の確認を行う。
4. PR-2 のマージの後、PR-3 を実装する。
5. PR-3 のマージの後、`/runpr` の案内に従って issue #1303 を閉じる。

## 変更履歴

- 2026-12-10 承認（isseis、#1392）
