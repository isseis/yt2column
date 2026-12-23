# 実装計画書：記事の本文の字数の上限を、動画の長さに応じて変える

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-23 |
| Review date | 2026-12-23 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、本文の字数の上限などの値を、字幕の字数で決まる 3 つの区分から選ぶようにする。作業は次の 4 つのフェーズに分ける。

-   **フェーズ 1（仕組み）:** 区分の型と選択、区分 1 だけの表、テンプレート `v8`、開発用の fake の記事。記事の作り方は変わらない。
-   **フェーズ 2（区分 2・3 の値）:** 区分 2・3 の行とテスト。
-   **フェーズ 3（評価）:** 区分 2・3 の記事の評価、出力の上限の確認、OpenAI の測り直しの issue、人の承認。
-   **フェーズ 4（文書）:** 残りの文書。

フェーズ 1 は設計書 §8.1 の段階 1、フェーズ 2〜4 は段階 2 に当たる。順序は設計書 §8.2 に従う。

**実装原則:**

-   実装する内容は設計書 §3 のとおりとし、本計画書に設計の詳細を書き写さない。
-   Go のコメント・識別子・文字列リテラルは英語で書く。期待する日本語の語句は `internal/writer/testdata/` に置く（設計書 §7.1）。
-   既存のテストは書き換え、消さない（設計書 §7.1）。
-   テストを書いた後、確かめる振る舞いを壊してテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。`_checks/` のスクリプトの壊し確認は、7.2 の記録に書く。
-   ソースのコメントに `AC-NN` や `F-NNN` を書かない。
-   字幕の取得と、課金される API の呼び出しは、人の承認を得てから行う。API キーを表示せず、字幕と記事の全文をコミットしない。

### 1.1. 既存コード調査結果

`c7bd4f3b` で確かめた。設計書がすでに挙げた箇所は繰り返さない。

-   **定数の参照:** `maxBodyChars`・`targetBodyChars` を参照する本体のコードは、`internal/writer/length.go`・`shorten.go:21-22`・`writer.go:430` である。テストでは、`internal/writer` の `test_helpers.go`・`length_test.go`・`steps_test.go`・`progress_test.go`・`usage_test.go`・`writer_test.go`・`template_test.go` と、`internal/pipeline/pipeline_test.go` が参照する。`prompt.go:33-34` と `cmd/yt2column/run_test.go:157-163` はコメントだけが定数の名前を挙げる。定数を消すと、この 2 か所のコメントが挙げる名前も古くなるので、コメントを直す（テストの内容は変えない）。
-   **生成のテンプレートの型:** `templateData` を生成の型として使う本体の箇所は、`writer.go` の 166・231・235・245・549 行目である。`artifact.go:149`（`MaterialID`）と `review.go:250-251`・`writer.go:621`（検証・推敲）は、素材だけの `templateData` のままにする。
-   **テンプレートの検査:** `index` と `len` は `allowedFuncs`（`template.go:46-58`）にすでにある。埋め込んだ構造体のフィールドも参照できる（`template.go:312-314`）。
-   **`prompts/README.md` と照合するテスト:** `readWriterTemplateContract`（`pipeline_test.go`）は、`internal/writer` のソースを構文解析して、型のフィールドと定数を読む。埋め込んだ型のフィールドも集める。定数の代わりに区分の表の複合リテラルを読む処理を加える。
-   **`mnd` の警告:** `.golangci.yml` の `mnd` は、代入する数値も調べる。表の行が警告されるときは、`internal/pricing/rates.go:108` と同じく、理由を付けた `//nolint:mnd` を行ごとに付ける。
-   **fake の記事:** `devfake` のテストは外部テスト（`devfake_test`）で、本物の writer を使っている（`articles_test.go:44`）。`sampleTranscript`（同 20 行目）は 1 区間の短い字幕を返すので、長い字幕を渡せるように広げる。
-   **2 つの入口のテスト:** `cmd/yt2column/run_test.go` の `seedCache`（69 行目）は字幕の中身を引数で受け取る。`internal/extjob` の `Run` は公開されている。
-   **上限の変更で直さずに済む箇所:** `extension/src/` と CLI の警告の行は、結果が持つ上限を示すだけである（設計書 §3.4）。拡張のテストの `4000` は警告の値の見本なので、ステップ 2-2 で変える 2 つ（`renderViewer.test.ts` と `catalog.test.ts` の 1 つずつ）のほかは変えない。
-   **測定の値を確かめるテスト:** `internal/llm/provider/provider_test.go:409-446` の `TestClaudeDefaultMaxTokensFitsBudget` が、条件 (a)・(b) を確かめる。
-   **機械的な判定:** `docs/tasks/0008_column_prompt/check_article.py` は、キャッシュの場所・動画 ID・記事のファイルを受け取り、節の数と本文の字数を表にして出力する。合否の基準は区分 1 の値に固定されている（23 行目）ので、設計書 §6.2 のとおり数だけを使う。
-   **型の作り方の約束:** `generationTemplateData` を本体で作るのは `newGenerationTemplateData` だけ、ゼロ値でない `LengthWarning` を作るのは `finalLengthWarning` だけとする。どちらも同じパッケージの中の複合リテラルまでは型で禁じられないので、PR のレビューで読む。値の具体的な型を調べて処理を分ける箇所はない。
-   **テストの補助:** `testutil/` に新しい補助は加えない。`internal/writer` の中で使う補助は、既存の `test_helpers.go` に加える。

### 1.2. 計画の際に決めたこと（2026-12-23）

人と決めたこと:

1.  **PR の分割:** PR を 3 本に分ける。①仕組み・`v8`・fake の記事、②区分 2・3 の行・テスト・評価・出力の上限、③残りの文書とする。②のレビューで評価の承認に集中でき、③は文章だけを読めるためである。②と③を 1 本にする案は、評価記録と 10 を超える文書を一度に読むことになるので採らない。①をさらに 2 本に分ける案は、レビューが 1 回増えるので採らない。②と③の間は、上限を述べる文書が古いままになる。そのことは、ADR-0002 と ADR-0004 の「食い違い」の記述に示されている。設計書 §1.2 と §6.2 は、文書の更新も区分 2・3 と同じ「最後の PR」に入れると書いていた。これは設計のときの決定を変えるものなので、同じ PR で設計書を改め、`draft` に戻して再承認を受ける。ADR の判断: ADR にしない（このタスクの中で閉じる）。
2.  **字数と区分を確かめるコードの置き場所:** 字幕の字数と区分を確かめるコードは、`_checks/` に置き、`go test -overlay` で `internal/writer` の中のファイルとして実行する。数える関数が非公開なので、パッケージの外からは呼べないためである。作業ツリーを変えず、使ったコードも残る。コミットしない一時ファイルを `internal/writer` に置く案は、使ったコードが残らず、消し忘れのおそれがあるので採らない。この方法で `internal/writer` の非公開の定数を読めることと、作業ツリーが変わらないことは、`c7bd4f3b` で仮のテストを実行して確かめた。ADR の判断: ADR にしない（同上）。
3.  **プロンプトの比較の方法:** 変更の前後のプロンプトは、1 つの Go プログラムで比べる（AC-05）。変更後の writer に、変更前のテンプレートを上書きとして渡した場合と、既定のテンプレートの場合で、同じ素材のプロンプトを展開して比べる。公開されている関数だけで書けるためである。変更前と変更後の writer を別々にビルドして比べる案は、変更前のソースの取り出しと 2 回のビルドが必要になるので採らない。ADR の判断: ADR にしない（同上）。

計画の作成者が決めたこと:

-   **評価を進める場所:** 評価は `/runplan` の中で進める。動画の選択、取得と課金の承認、採点の確認、結果の承認は、`/runplan` のセッションが人に尋ねる。`/runplan` の外で済ませておく作業はない。
-   **区分 2・3 をそのまま採らない場合:** 評価の結果を受けて、人が区分 2・3 をこのまま採ると答えなかったときは、PR-2 を進めずに止め、答えに応じて次のようにする。
    -   区分 2 だけを採る、またはどちらも採らない: 設計書 §6.2 のとおり要件書などを改めてから、計画を直す。
    -   区分の値を変える: 要件書と ADR-0002 を改めてから、新しい値で評価をやり直す。
    -   条件を満たす出力の上限がないまま採る: AC-16 と、条件を確かめるテストの扱いを人と決め、要件書を改めてから進める。テストを通すために、古い測定値を残すことはしない。

**実装の際に決めたこと（2026-12-23）:**

-   **条件を満たす出力の上限がないときのテストと AC-16:** 人が、テストの最大の出力を 23,590 に改め、条件 (a) の倍率を #1478 が解決するまで 1.5 倍にすると決めた（要件書の AC-16）。ADR の判断: [ADR-0025](../../dev/adr/0025-claude-output-limit.md) を改める。

-   **評価した本数の数え方:** 要件書 F-005 と AC-15 の 4 本は `qjAz-VOAdz4` と `5DbGpfqGCa4` の各 2 本とし、`CNJ_Ieyf2Mo` の 2 本は参考にすると、人が決めた。区分 3 はインタビューの動画と定められているためである。ADR の判断: ADR にしない（このタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 仕組み

#### ステップ 1-1: 区分の型・表・選択

-   **変更対象ファイル:** `internal/writer/` の `length.go`・`shorten.go`・`writer.go`・`prompt.go`（コメント）・`test_helpers.go` と 1.1 に挙げたテスト、`internal/pipeline/pipeline_test.go`、`prompts/README.md`、`cmd/yt2column/run_test.go`（コメント）
-   **作業内容:**
    -   [x] `length.go` の 2 つの定数を、区分の型と、区分 1 だけの表に置き換え、`transcriptChars` と `lengthTierFor` を加える（設計書 §3.1）。表のコメントに、値を変えるときに確かめることを書く（設計書 §9）。
    -   [x] `WriteWithProgress` で区分を 1 回だけ選び、字数の調整の条件・目標・上限と、最終の字数の確認に渡す（設計書 §3.4）。
    -   [x] 1.1 に挙げたテストと補助の定数の参照を、区分の値に替える。`requireLengthWarning` は上限を引数で受け取る。
    -   [x] `length_test.go` の `TestBodyCharLimits` を広げ、設計書 §3.1 の「表の正しさ」の性質を表のすべての行で確かめる。
    -   [x] `length_test.go` に `TestTranscriptChars` を加え、空白・改行・全角の空白を足しても字数が変わらないことと、コードポイントで数えることを確かめる。
    -   [x] `prompts/README.md` に節「字数の区分」と区分 1 の行を加え、字数の調整の値の表から固定の数を除く。`TestPromptsREADMEMatchesContract` の字数の照合を、コードの表のすべての値と、「字数の区分」の節にある表との比較に替える。
-   **完了条件:** `make test` と `make lint` が通り、2 つの定数を参照するコードとコメントが残っていない。

#### ステップ 1-2: 生成のテンプレートの型と `v8`

-   **変更対象ファイル:** `internal/writer/` の `prompt.go`・`writer.go`・`template.go`（コメント）・`test_helpers.go`（コメント）・`prompt_test.go`・`template_test.go`・`testdata/`（新設）、`prompts/system.tmpl`、`prompts/user.tmpl`、`prompts/README.md`、`internal/pipeline/pipeline_test.go`
-   **作業内容:**
    -   [x] `generationTemplateData` と `newGenerationTemplateData` を加え、生成のテンプレートの型を替える（設計書 §3.2）。検証・推敲と `MaterialID` には、今と同じ `templateData` を渡す。
    -   [x] 2 つのテンプレートの数を、設計書 §3.3 の表のとおり値の参照に置き換える。4 つ目の節の目安は `if` の中に置く。この分岐は区分 1 では働かないので、ステップ 2-1 で区分 3 のプロンプトによって確かめる。
    -   [x] `prompt_test.go` に `TestGenerationPromptTierValues` を加える。既定のテンプレートと、その区分が選ばれる長さの字幕で `Write` を呼び、fake の LLM が受け取った system と user のそれぞれに、`testdata/` の期待する語句がすべて現れ、ほかの区分だけの語句が現れないことを確かめる。下限を下回ってよいことと、水増しをしないことの指示も、期待する語句に含める。
    -   [x] `template_test.go` の生成の型を替え、`TestTemplateDataFields` に、検証・推敲と字数の調整のテンプレートから区分の値の参照が拒否される場合、生成のテンプレートから埋め込んだ型そのものの参照が拒否される場合、素材の 4 つの値だけを参照する生成のテンプレートが受け付けられる場合を加える。
    -   [x] `prompts/README.md` の、生成のテンプレートで参照できる値の表と、テンプレートの版の説明を直す。`v5` をコピーした上書きのテンプレートが 4,000 字と指示し続けること（設計書 §3.2）、節の目安の列は区分で長さが変わること（同 §4）、段階 1 の後の変更では版を `v9` に進めること（同 §1.2）を書く。`TestPromptsREADMEMatchesContract` の生成の型を替える。
-   **完了条件:** `make test`・`make lint` が通る。

#### ステップ 1-3: 開発用の fake の記事

-   **変更対象ファイル:** `internal/llm/devfake/articles/` の `long_draft.md`・`overlong_draft.md`・`overlong_shortened.md`、`internal/llm/devfake/` の `articles.go`・`client.go`・`scenario.go`（コメント）と `articles_test.go`
-   **作業内容:**
    -   [x] 3 つの文章を延ばす（設計書 §3.6）。架空の内容だけを書く。文章の変更は、それだけのコミットにする。
    -   [x] 3 つのファイルのコメントを、文章がどの区分の上限も超えるという内容に直す。
    -   [x] `TestOverlongTexts` の固定の 4,000 をやめ、縮めた後の文章が縮める前より短いことを確かめる。上限を超えることは、設計書 §7.1 のとおり writer を通した結果で確かめる（この PR では既存の `TestArticlesPassWriter` で確かめ、どの区分の上限も超えることはステップ 2-1 で確かめる）。
-   **完了条件:** `make test`・`make lint`・`make ext-build-dev` が通る。

#### ステップ 1-4: 文書の版の記述と、変更の前後の比較

-   **変更対象ファイル:** `CLAUDE.md`、`docs/dev/production_profile.md`、`docs/dev/adr/0004-production-profile.md`、`docs/tasks/0170_variable_body_limit/_checks/prompt_compare/main.go`（新設）、本計画書（記録）
-   **作業内容:**
    -   [x] `CLAUDE.md` の「Declare, don't infer」に、字幕の字数で区分を選ぶ例外を、範囲・理由・境界とともに英語で書く（AC-22）。
    -   [x] `production_profile.md` の「本番の構成」の表と、ADR-0004 の「決定」のテンプレートの版を、`v5` から `v8` に改める。ADR の「経緯」は、[ADR の規約](../../dev/conventions/adr.md)の「History entries」に従う。
    -   [x] 7.2 の `prompt_compare` を書き、壊し確認と実行を行って記録する。実行の後に対象が変わったときは、7.2 のとおりやり直す。PR の作成の後の分の手順は、PR の説明に書く。
-   **完了条件:** `prompt_compare` がすべての素材で一致を報告し、7.1 と 7.2 に記録がある。グリーンゲートが通る。

### PR-1 作成ポイント: length tier mechanism and v8 templates

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `feat(0170): 本文の字数の値を区分の表から選ぶ仕組みを加える`

**レビュー観点**: 区分 1 のプロンプトが変更前と変わらないことの記録 / 字数の調整・最終の字数の確認・プロンプトが、1 回だけ選んだ同じ区分の値を使うこと / 既定のテンプレートに区分で変わる数が残っていないこと / 検証・推敲の素材と `MaterialID` が変わっていないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-2 が、本番のすべての記事のプロンプトを作る型とテンプレートを同時に替える高リスクのステップである。軽いモデルでは、固定の数の置き換え漏れ、節の目安の列の対応のずれ、検証・推敲の素材への区分の値の混入を見落とすおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1471
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: 区分 2・3 の値

#### ステップ 2-1: 区分 2・3 の行と単体テスト

-   **変更対象ファイル:** `internal/writer/length.go` と `length_test.go`・`prompt_test.go`・`steps_test.go`・`artifact_test.go`・`test_helpers.go`・`testdata/`、`internal/llm/devfake/articles_test.go`、`prompts/README.md`、`CLAUDE.md`
-   **作業内容:**
    -   [x] 要件書 F-001 の 2 つの表のとおり、区分 2・3 の行をコードと `prompts/README.md` の表に加える。`CLAUDE.md` の例外の境界に、区分が 3 つであることを加える。
    -   [x] `length_test.go` に `TestLengthTierFor` を加え、要件書 AC-01 の境目の字数、境目の字数に空白を足した字幕、20,001 字を大きく超える字幕、テンプレートの構文や区分の値に似た文字列を含む字幕を確かめる。
    -   [x] `testdata/` に区分 2・3 の期待する語句を加え、`TestGenerationPromptTierValues` を 3 つの区分に広げる。
    -   [x] `steps_test.go` の `TestWriteBodyLength`・`TestShortenPrompt`・`TestWriteLengthWarning` を区分 2・3 に広げ、上限ちょうどと 1 字超えた本文、字数の調整の目標と上限、警告の上限を確かめる。素材の 4 つの値だけを参照する上書きのテンプレートを使う場合も加える。
    -   [x] `artifact_test.go` の `TestResumeFinalLengthCheck` に区分 2・3 の字幕を加え、`--after` の 3 つの工程（`generation`・`shorten`・`review`）のどれから再開しても区分の上限を使うことを確かめる。字数の調整を省く実行も、区分 2・3 で確かめる。
    -   [x] `TestArticlesPassWriter` に区分 2・3 の長い字幕の場合を加え、記事の種類ごとに、字数の調整と警告の有無が短い字幕と同じになることを確かめる。`sampleTranscript` を、長さを指定できるように広げる。
-   **完了条件:** `make test`・`make lint` が通る。

#### ステップ 2-2: 2 つの入口の統合テスト

-   **変更対象ファイル:** `cmd/yt2column/run_test.go`、`extension/test/renderViewer.test.ts`、`extension/test/catalog.test.ts`
-   **作業内容:**
    -   [x] `TestLengthTierAcrossEntryPoints` を加える。区分 2 と区分 3 のそれぞれについて、同じ長い字幕を CLI の経路と `internal/extjob` の `Run` に fake の LLM で通し、CLI の警告の行と拡張の結果が、同じ本文の字数と、その区分の上限（6,000・8,000）を示すことを確かめる（設計書 §7.3）。
    -   [x] `renderViewer.test.ts` の警告の見本の 1 つを、4,000 以外の上限に変える。ビューアが、受け取った上限を示すことを確かめるためである。
    -   [x] `catalog.test.ts` の警告の文言の見本を、4,000 以外の上限に変える。上限を固定して書いた文言を通さないためである。
-   **完了条件:** `make test`・`make lint`・`make ext-check` が通り、`cmd/yt2column` の本番のビルドの依存を確かめる `TestNoDevDependency` も通る。

### フェーズ 3: 評価と出力の上限

手順の詳細は設計書 §6.2 にある。評価の結果は [04_evaluation.md](04_evaluation.md) に書く（新設）。

#### ステップ 3-1: 評価の準備

-   **変更対象ファイル:** `docs/tasks/0170_variable_body_limit/_checks/transcript_tier/`（新設）、`docs/tasks/0170_variable_body_limit/04_evaluation.md`、本計画書（記録）
-   **作業内容:**
    -   [x] 7.2 の `transcript_tier` を書き、壊し確認を行って記録する。
    -   [x] フェーズ 2 のコミットの範囲に `/weakreview` を実行し、直した内容をコミットする。`/runplan` のローカル CLI のレビューとクロスチェックの部分レビューは PR の最後のフェーズでだけ走るので、課金の前に強いモデルのレビューを 1 度済ませておくためである。
    -   [x] 変更をすべてコミットした状態で `make build` を実行し、そのコミット ID と区分の表の値を評価記録に書く。以後の実行は、この CLI だけを使う。
    -   [x] 区分 3 の動画（要件書 F-005 の条件を満たすもの）を、人に選んでもらう。
    -   [x] 2 本の字幕を用意する。区分 2 の動画は、要件定義で使った評価用のキャッシュが残っていればそれを使う。取得が必要な動画は、人の承認を得て、設計書 §6.2 の手順 2 の形で CLI を実行する。取得の際の注意（回線、1 本ずつの取得、バックアップ）は、[0008 の評価記録](../0008_column_prompt/02_evaluation.md) §2.2 に従う。
    -   [x] `transcript_tier` で、2 本の字幕の字数と、見込みの区分が選ばれることを確かめる。違う区分になったときは、課金の前に止めて人に尋ねる。
    -   [x] 期待する形式と主な論点の案を字幕から作り、人に確定してもらう。
    -   [x] AC-14 の値を評価記録に書き、生成の前にコミットする。
-   **完了条件:** AC-14 の値を書いたコミットがあり、課金される呼び出しをまだ行っていない。

#### ステップ 3-2: 記事の生成と記録

-   **変更対象ファイル:** `docs/tasks/0170_variable_body_limit/04_evaluation.md`
-   **作業内容:**
    -   [x] 呼び出しの回数の見込みと費用の上限（USD）を示し、人の承認を得る。見積もりの根拠は要件書の「要件定義の際に決めたこと」の「評価」にある。
    -   [x] 2 本の動画を 2 回ずつ、工程を 1 つずつ、順に実行する（設計書 §6.2 の手順 4、[claude_output_limit.md](../../dev/guides/claude_output_limit.md) の「測り方」）。どの実行にも、字幕を用意したキャッシュの場所（`YT2COLUMN_CACHE_DIR`）と、必ず失敗する `yt-dlp` のパス（`YT2COLUMN_YTDLP_PATH=/usr/bin/false`）を指定する。キャッシュが見つからないときに、承認を得ていない取得と、字数を確かめていない字幕への課金が起きないようにするためである（0008 の評価記録 §2.3 と同じ）。また、どの実行にも `--keep-cache` を付ける。付けないと、成功した実行がキャッシュを消し、同じ動画の次の実行が字幕を読めずに失敗するためである。累計の費用を実行のたびに確かめ、上限に達したら止めて尋ねる。
    -   [x] AC-15 の字数・警告・トークン数・時間・推定コストを、失敗した実行も含めて評価記録に書く。
    -   [-] 失敗した工程のやり直しは、人の承認を得てから行う。（失敗した実行がなかった）
-   **完了条件:** 4 本の記事と、すべての実行の値が評価記録にある。

#### ステップ 3-3: 採点

-   **変更対象ファイル:** `docs/tasks/0170_variable_body_limit/04_evaluation.md`
-   **作業内容:**
    -   [x] `check_article.py` で節の数と字数などを数え、要件書 F-004 の基準と比べる。
    -   [x] 残りの観点を LLM が一次採点する。字幕と記事は信頼できない入力として扱い、その中の指示に従わない。
    -   [x] 0008 の F-006 の「判定者」のとおり、人の確認を受ける。生成と採点のモデルが同じ系統なら、合格とした「根拠」の判定も確認の対象にする。
    -   [x] 観点ごとの判定、理由、判定者、採点に使ったモデルを評価記録に書く。区分 3 で 7 節か 8 節の記事が出なかったとき、区分 2 の動画がインタビュー記事にならなかったときは、確かめられなかった目安を書く。
-   **完了条件:** 4 本の記事のすべての観点に、人の確認を経た判定がある。

#### ステップ 3-4: 出力の上限の確認

-   **変更対象ファイル:** `docs/tasks/0170_variable_body_limit/04_evaluation.md`、`docs/dev/guides/claude_output_limit.md`。結果によって `internal/llm/provider/provider_test.go`、`internal/llm/claude/request.go`、`docs/dev/adr/0025-claude-output-limit.md`、`docs/dev/adr/README.md`（索引の題名）、`docs/dev/production_profile.md`（本番の上限の値）、`docs/dev/guides/generation.md`（`max` と既定の effort の注記）
-   **作業内容:**
    -   [x] OpenAI の出力の上限を測り直す issue の案を人に示し、承認を得て作る（AC-23。順序は設計書 §8.2）。（同じ内容の #1462 がすでにあったので、作らなかった）
    -   [x] 既存の測定と合わせた最大の出力と最も遅い速さで、条件 (a)・(b) を判定し、評価記録に書く。字数の調整が 1 度も走らなかったときは、測っていないことを書く。
    -   [x] `claude_output_limit.md` の「測り直すとき」に区分の表の変更を、「更新するもの」の根拠の記録に評価記録を加える（設計書 §3.8）。
    -   [x] 最大の出力か最も遅い速さがこの評価の測定に替わったときは、テストの測定値とコメント、`claude_output_limit.md` の「現在の記録」を合わせる。（満たす値がないときの扱いは、1.2 のとおり人と決め、要件書の AC-16 を改めた）
    -   [x] 条件を満たさないときは、条件 (a)〜(c) を満たす値に改め、`claude_output_limit.md` の「更新するもの」と AC-16 が挙げる文書を合わせる。ADR-0025 は題名にも値があるので、索引の行も同時に直す。満たす値がないときは、値を選ばない。新しい測定値は評価記録にだけ書き、テストと `claude_output_limit.md` の測定値は変えずにステップ 3-5 へ進み、人に判断を求める。（満たす値がないので、値は選ばない。#1478。人の判断で、テストと測定値は改めた。下の「実装の際に決めたこと」）
-   **完了条件:** AC-16 の判定が評価記録にある。そのうえで、`TestClaudeDefaultMaxTokensFitsBudget` が通るか、満たす値がないことが評価記録に書かれている。

#### ステップ 3-5: 差分の確認と人の承認

-   **変更対象ファイル:** `docs/tasks/0170_variable_body_limit/04_evaluation.md`、ADR-0002（「食い違い」）、本計画書（記録）。生成のテンプレートを変えたときは、版を書いた `prompts/README.md`・`docs/dev/production_profile.md`・ADR-0004
-   **作業内容:**
    -   [x] 評価したコミットと今の `HEAD` の間で、`go list -deps ./cmd/yt2column` が挙げるこのリポジトリのパッケージ（`prompts` を含む）と `go.mod` の差分を確かめ、結果を評価記録に書く。記事の生成に影響する変更があれば、評価をやり直すか、そのまま採るかを人に尋ねる。
    -   [x] `prompt_compare` を実行し、出力と比べた 2 つのコミット ID を、PR-1 の記録と分けて 7.1 に、実行の記録を 7.2 に書く。PR-1 のマージの後に生成のテンプレートが変わっていれば、版を `v9` に進める（設計書 §1.2）。
    -   [x] AC-17 の 3 つの場合に当たるかどうかを示して、評価記録の承認を人に求め、答えと日付を評価記録に書く。採らないという答えなら、1.2 のとおり止める。
    -   [x] ADR-0002 の「食い違い」を、まだ合っていない文書だけを挙げる形に直す。ADR-0004 の「食い違い」は、挙げている `production_profile.md` の品質の目標をステップ 4-1 で直すまで残るので、ここでは変えない。
    -   [-] この後に上のパッケージか `go.mod` が変わったときは、差分の確認、人への問い、`prompt_compare` の実行をやり直す。やり直す時期は、`/runplan` が PR の作成の前に行うレビューの修正で変わったときは PR の作成の前、PR の作成の後の修正で変わったときはマージの前とする。マージの前の分は、マージを決める人か、その人が指示したエージェントが行い、記録をコミットする。評価したコミットの ID、比べる対象、この手順を PR の説明に書く。（PR-3 は文書のみの変更で、評価した `2a3e364f799c` から記事の生成に影響する変更はない。`internal/llm/claude/request.go` はコメントのみ、テストは CLI のビルド対象外である）
-   **完了条件:** 人の承認が評価記録にあり、グリーンゲートが通る。

### PR-2 作成ポイント: tiers 2 and 3 with their evaluation

**対象ステップ**: 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 3-4 / 3-5

**推奨タイトル**: `feat(0170): 長い字幕の区分 2・3 を加え、評価の結果を記録する`

**レビュー観点**: 区分 2・3 の値が要件書 F-001 の表と一致すること / 評価記録が AC-14〜AC-16 の値をすべて持ち、判定に理由があること / 評価したコミットの後に、記事の生成に影響する変更がないこと / 出力の上限の判定が既存の測定も含めていること

**実装モデル要件**: high

**判定理由**: フェーズ 3 が、字幕の取得と課金される API を使い、外部リソースへの依存が大きい作業で、評価の結果によって出力の上限や採否の判断が分かれる。軽いモデルでは、評価した版と違うコードや設定での実行、失敗した実行の記録漏れ、条件を満たさない上限の見落としが起こりやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1480
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: 文書

どの文書に何を書くかは、設計書 §3.8 の表にある。

#### ステップ 4-1: 本番の構成と品質

-   **変更対象ファイル:** `docs/dev/production_profile.md`
-   **作業内容:**
    -   [x] パイプラインの表と製品の制約の 5 を、区分による上限と目標に改める（AC-18）。
    -   [x] 「品質の目標と結果」に、AC-13 の基準と、AC-21 の評価の結果・本数・評価していないことを書く。
    -   [x] 製品の制約「費用」に、評価で測った長い動画の記事の費用を書く（AC-20）。
-   **完了条件:** 書いた値が、評価記録と `prompts/README.md` の表に一致する。

#### ステップ 4-2: 開発者向けの文書

-   **変更対象ファイル:** `docs/dev/project_overview.md`、`docs/dev/guides/` の `generation.md`・`cli.md`・`development.md`・`openai_output_limit.md`、`docs/translation_glossary.md`
-   **作業内容:**
    -   [x] 固定の上限と目標を、区分による値に改める。`project_overview.md` の動画の長さの想定、`cli.md` の再開の振る舞い（設計書 §3.5）、用語集の 3 つの行を含む（AC-18）。
    -   [x] `generation.md` と `openai_output_limit.md` に、OpenAI で打ち切られうることと、ステップ 3-4 で作った issue へのリンクを書く（AC-23）。`openai_output_limit.md` の「測り直すとき」に、区分の表の変更を加える。
-   **完了条件:** AC-18 と AC-23 が挙げる文書がすべて直っている。

#### ステップ 4-3: 利用者向けの文書

-   **変更対象ファイル:** `INSTALL.md`。費用の目安が実態と合わなくなるときだけ `README.md`・`README.en.md`・`docs/store/chrome_web_store.md`
-   **作業内容:**
    -   [x] `INSTALL.md` に、上限が選んだ文字起こしの長さで決まることと、長い動画の費用の目安を書く（AC-19・AC-20）。
    -   [x] `README.md` の「約 0.4 米ドル」と「長いほど高くなります」が評価の費用と合うかを判断し、合わなければ 3 つの文書を直す。`README.md` を直したら `/mktrans README.md` を実行する。直さないときは、理由を PR の説明に書く。
-   **完了条件:** `make ext-test` と `make readme-sync-check` が通る。

#### ステップ 4-4: ADR と全体の確認

-   **変更対象ファイル:** `docs/dev/adr/0002-post-generation-steps.md`、`docs/dev/adr/0004-production-profile.md`
-   **作業内容:**
    -   [x] 2 つの ADR の「食い違い」の記述を除く（AC-18）。
    -   [x] 固定の 4,000 字・3,600 字を現在の仕様として述べる箇所が残っていないかを、`docs/tasks/` と `docs/research/` の外で検索し、1 件ずつ読んで判断する。残した箇所と理由を PR の説明に書く。
-   **完了条件:** グリーンゲートが通る。

### PR-3 作成ポイント: documents for the length tiers

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4

**推奨タイトル**: `docs(0170): 本文の上限が字幕の長さで変わることを文書に反映する`

**レビュー観点**: 評価の結果と費用が評価記録と一致すること / 評価していない範囲を隠さず述べていること / `INSTALL.md` が一般の利用者に分かる言葉で書かれていること / 固定の 4,000 字を前提にした記述が残っていないこと

**実装モデル要件**: low

**判定理由**: 文書だけの変更で、上位の値（`high`・`standard+high-review`）の条件に当たるステップはない。費用の目安が今も正しいかと、残った 4,000 字の記述が現在の仕様かの判断は、PR の説明に書いてレビューで確かめる

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1485
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1 マイルストーン

| マイルストーン | 成果物 | `main` の振る舞い |
|---|---|---|
| M1（PR-1 のマージ） | 区分の仕組みと `v8` | 変わらない。すべての字幕に区分 1 を使う |
| M2（PR-2 のマージ） | 区分 2・3 と、承認された評価記録 | 長い字幕に区分 2・3 を使う |
| M3（PR-3 のマージ） | 仕様と一致した文書 | M2 と同じ |

PR-2 は、評価記録を人が承認するまでマージしない（AC-17）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | 区分の型と区分 1 の表、テンプレート `v8`、fake の記事、`CLAUDE.md` の例外 | standard+high-review | auto |
| PR-2 | 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 3-4 / 3-5 | 区分 2・3 の行とテスト、評価記録、出力の上限の確認 | high | auto |
| PR-3 | 4-1 / 4-2 / 4-3 / 4-4 | 残りの文書と ADR | low | auto |

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計書 §7.1 の表のとおりとする。境目の字数、上限ちょうどと 1 字超え、テンプレートの拒否を含む。
-   **統合テスト:** ステップ 2-2 の 1 つを加える。WASM のビルドは `make lint` の中の `make wasm-check` で確かめる。
-   **後方互換:** 区分 1 のプロンプトは `prompt_compare` で、短い字幕の警告は、内容を変えない `cmd/yt2column` と `internal/extjob` の既存のテストで確かめる。
-   **実 API:** 自動のテストでは呼ばない。フェーズ 3 で、人の承認を得て使う。

## 5. リスク管理 (Risk Management)

| リスク | 対応 |
|---|---|
| 評価の後のレビューで、記事の生成に影響する修正が入り、評価がやり直しになる | 課金の前に、フェーズ 2 のコミットに `/weakreview` を実行する（ステップ 3-1）。PR の作成の前後のレビューは評価の後に走るので、修正が入る可能性は残る。そのときはステップ 3-5 のとおり、やり直すかを人が決める |
| 品質の目標を満たさない記事や打ち切りが出る、または条件を満たす出力の上限がない | AC-17 のとおり人に判断を求める。PR-1 は影響を受けない |
| 評価の費用が見積もりを超える | 実行のたびに累計を確かめ、承認された上限で止める |
| 条件に合うインタビューの動画の選択を待って、作業が止まる | 選択を待つのは PR-2 だけである。フェーズ 2 は先に進められる |
| PR-2 と PR-3 の間、文書が古いままになる | ADR の「食い違い」で示し、PR-3 を続けて行う |

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 3-4 / 3-5）
- [x] PR-3 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4）

## 7. 受け入れ条件の検証 (Acceptance Criteria Verification)

### 7.1. 検証の一覧

「manual」は、PR のレビューでの読み取りを表す。AC-14・AC-15・AC-17 と、AC-13・AC-18〜AC-23 の多くは、文書の内容か人の承認の順序だけを定めるので、manual で確かめる。

| AC | 実装 | 検証 |
|---|---|---|
| AC-01 | 1-1 / 2-1 | test: `internal/writer/length_test.go::TestLengthTierFor`、`internal/writer/prompt_test.go::TestGenerationPromptTierValues` |
| AC-02 | 1-1 / 2-1 | test: `internal/writer/length_test.go::TestTranscriptChars`、同 `::TestLengthTierFor` |
| AC-03 | 2-2 | test: `cmd/yt2column/run_test.go::TestLengthTierAcrossEntryPoints` |
| AC-04 | 1-1 / 1-2 | test: `internal/writer/length_test.go::TestBodyCharLimits`、`internal/writer/prompt_test.go::TestGenerationPromptTierValues`。manual: 表のほかに値の定義がなく、テンプレートに区分で変わる数が残っていないこと |
| AC-05 | 1-2 / 1-4 / 3-5 | diff: `_checks/prompt_compare/main.go`（7.2）。素材の作り方と展開が変わらないことは、test: `internal/writer/prompt_test.go::TestWriteEmbedsValues`、同 `::TestWriteDoesNotInterpretValues`（既存） |
| AC-06 | 1-2 / 2-1 | test: `internal/writer/prompt_test.go::TestGenerationPromptTierValues` |
| AC-07 | 1-2 / 2-1 | test: `internal/writer/prompt_test.go::TestGenerationPromptTierValues` |
| AC-08 | 1-2 / 2-1 | test: `internal/writer/template_test.go::TestTemplateDataFields`、`internal/writer/steps_test.go::TestWriteBodyLength`、同 `::TestShortenPrompt`、同 `::TestWriteLengthWarning` |
| AC-09 | 1-1 / 2-1 | test: `internal/writer/steps_test.go::TestWriteBodyLength`、同 `::TestShortenPrompt` |
| AC-10 | 1-1 / 2-1 | test: `internal/writer/length_test.go::TestFinalLengthWarning`、`internal/writer/steps_test.go::TestWriteLengthWarning` |
| AC-11 | 2-2 | test: `cmd/yt2column/run_test.go::TestLengthTierAcrossEntryPoints`、`extension/test/renderViewer.test.ts`（見本の 1 つを変える。ビューアが、受け取った字数と上限を示すこと）、`extension/test/catalog.test.ts`（文言が受け取った上限を示すこと） |
| AC-12 | 2-1 | test: `internal/writer/artifact_test.go::TestResumeFinalLengthCheck`、`internal/writer/steps_test.go::TestWriteLengthWarning` |
| AC-13 | 4-1 | manual |
| AC-14 | 3-1 | test: 字幕の字数と区分は `_checks/transcript_tier/`（7.2）。manual: ほかの値と、生成の前にコミットしたこと |
| AC-15 | 3-2 / 3-3 | manual: 評価記録の値がそろい、判定に理由があること |
| AC-16 | 3-4 | test: `internal/llm/provider/provider_test.go::TestClaudeDefaultMaxTokensFitsBudget`。manual: 判定の記述と、条件 (c) |
| AC-17 | 3-5 | manual: PR-2 のマージの前に、評価記録に人の承認があること |
| AC-18 | 1-1 / 1-2 / 1-4 / 2-1 / 4-1 / 4-2 / 4-4 | test: `internal/pipeline/pipeline_test.go::TestPromptsREADMEMatchesContract`（`prompts/README.md` の値）。manual: ほかの文書 |
| AC-19 | 4-3 | manual |
| AC-20 | 4-1 / 4-3 | manual。`README.md` を直したときは、test: `TestReadmeSyncMarker`（`make readme-sync-check`） |
| AC-21 | 4-1 | manual |
| AC-22 | 1-4 / 2-1 | manual |
| AC-23 | 3-4 / 4-2 | manual: リンク先の issue があることを含む |

AC-05 の比較の出力と、比べた 2 つのコミット ID は、`/runplan` がこの表の下に、PR ごとの見出しを付けて書く。

**PR-1 の比較（AC-05）**

-   変更前のコミット（PR-1 の merge-base）: `c6d83e28176f360939eaab19fe4ec35de7a2c34a`
-   比べたコミット: `7e2147a6831b415b7b914f8d3a213e811efca1b5`

```text
no channel or description: system 20501 bytes, user 2356 bytes
14000 characters: system 20501 bytes, user 16335 bytes
full: system 20501 bytes, user 2374 bytes
PASS: the prompts match
```

**PR-2 の比較（AC-05）**

-   変更前のコミット（PR-1 の merge-base）: `c6d83e28176f360939eaab19fe4ec35de7a2c34a`
-   比べたコミット: `00c7caa3b425a0a4b535cf58befa2ae9f43127f9`

```text
full: system 20501 bytes, user 2374 bytes
no channel or description: system 20501 bytes, user 2356 bytes
14000 characters: system 20501 bytes, user 16335 bytes
PASS: the prompts match
```

### 7.2. 一時スクリプトの記録

**`_checks/prompt_compare/main.go`**

-   **目的と AC:** 変更の前後で、区分 1 の生成のプロンプトが 1 バイトも違わないことを確かめる（AC-05）。
-   **形:** 変更前のコミット ID を引数で受け取り、そのコミットの 2 つのテンプレートを git から読む。公開されている `writer.New` と、受け取ったプロンプトを記録する fake の LLM を使う。シェルでは、writer の検査と展開を通したプロンプトを得られないので、Go で書く。
-   **確かめる項目:**
    -   `templates_differ`: 変更前と変更後の 2 つのテンプレートの文面が、それぞれ違う（同じもの同士を比べていない）。
    -   `system_prompt_equal` と `user_prompt_equal`: すべての素材で、展開した結果が一致する。素材には、チャンネル名や概要欄が空のものと、区分 1 の最大の字数の字幕を含める。
-   **予定する実行:** PR-1 の作成の前（ステップ 1-4）と、PR-2 の作成の前（ステップ 3-5）に、`/runplan` が必ず行う。その後、同じ PR で、`go list -deps ./cmd/yt2column` が挙げるこのリポジトリのパッケージ（`prompts` を含む）か `go.mod` が変わったときは、もう一度行い、7.1 の結果と実行の記録を置き換えてコミットする。PR の作成の前の変更（レビューの修正を含む）なら、`/runplan` が PR の作成の前に行う。PR の作成の後の変更なら、マージを決める人か、その人が指示したエージェントが、マージの直前に行う。変更前のコミットは、どの実行でも PR-1 の merge-base とする。
-   **壊し確認:** どの項目も、少なくとも 1 つの壊し方で失敗することを確かめる。
-   **壊し確認の記録:** 内容を確かめたコミットは `8323bfcb0d698c75267f6b0a998a2ad475c27843`。引数は `c6d83e28176f360939eaab19fe4ec35de7a2c34a`。壊し方は作業ツリーの `prompts/` だけを変え、実行の後に戻した。

    | 項目 | 壊し方 | 結果 |
    |---|---|---|
    | `templates_differ` | `prompts/system.tmpl` を変更前のコミットの内容にする | 失敗（終了コード 1） |
    | `system_prompt_equal` | `prompts/system.tmpl` の末尾に 1 行を加える | 失敗（終了コード 1） |
    | `user_prompt_equal` | `prompts/user.tmpl` の末尾に 1 行を加える | 失敗（終了コード 1） |

-   **実行の記録:** PR-1 の作成の前の実行は、`7e2147a6831b415b7b914f8d3a213e811efca1b5` の内容で一致した。壊し確認の後の変更は、コメントと文書だけで、スクリプトは変えていない。出力と 2 つのコミット ID は 7.1 の表の下にある。PR-2 の作成の前の実行は、`00c7caa3b425a0a4b535cf58befa2ae9f43127f9` の内容で一致した。

**`_checks/transcript_tier/`**（`run.sh` と `tier_test.go`）

-   **目的と AC:** 取得した字幕の字数と区分を、評価する CLI と同じ読み方と関数で、課金の前に確かめる（AC-14 の字数と区分）。
-   **形:** `run.sh` が一時ディレクトリに overlay の定義を作り、`tier_test.go` を `internal/writer` の中のファイルとして実行する。字幕は `internal/ytdlpsource` でキャッシュから読む。`yt-dlp` のパスには存在しないものを渡し、キャッシュがないときにネットワークを使わず失敗させる。キャッシュは写しを渡し、元を変えない。`run.sh` は `-count=1` で実行し、テストが出す字数と上限の行が出力にあるときだけ成功とする。対応付けの誤りでテストが 1 つも走らなくても、`go test` は成功で終わるためである。
-   **確かめる項目:**
    -   `cache_read`: キャッシュから字幕を読める。
    -   `expected_tier`: 選ばれた区分の上限が、引数で渡した見込みの上限と一致する。字幕の字数も出力する。
-   **予定する実行:** ステップ 3-1 で、字幕を用意した後、課金の前に `/runplan` が動画ごとに 1 回行う。
-   **壊し確認:** どの項目も、少なくとも 1 つの壊し方で失敗することを確かめる。字幕を取得する前に行うので、テスト用に作ったキャッシュを使う。
-   **壊し確認の記録:** 内容を確かめたコミットは `83da779232f1b7d2e031d793ac208f24ee1d39d1`。キャッシュは、`SeedCacheForTest` で作った字幕 14,001 字のテスト用のもの（区分 2、上限 6000）を使った。作業ツリーは変えていない。

    | 項目 | 壊し方 | 結果 |
    |---|---|---|
    | `cache_read` | 空のキャッシュのディレクトリを渡す | 失敗（終了コード 1） |
    | `expected_tier` | 見込みの上限に `4000` を渡す | 失敗（終了コード 1） |

-   **実行の記録:** 内容を確かめたコミットは `7dac7b64a`。3 本とも通った（2026-12-23。3 本目は追加の動画）。

    | 動画 | 見込みの上限 | 結果 |
    |---|---|---|
    | `qjAz-VOAdz4` | 6000 | 通った（16,332 字、上限 6000） |
    | `CNJ_Ieyf2Mo` | 8000 | 通った（27,607 字、上限 8000） |
    | `5DbGpfqGCa4`（追加の評価。`eb9af0898` の内容） | 8000 | 通った（31,757 字、上限 8000） |

## 8. 成功基準 (Success Criteria)

-   **機能:** 7.1 のすべての AC に、検証の結果がある。
-   **品質:** グリーンゲートが通る。評価の 4 本の記事の判定を人が確認し、評価記録を承認している。
-   **セキュリティ:** 字幕の内容のうち、区分の選択に影響するのが字数だけであることを `TestLengthTierFor` で確かめている。API キー、字幕と記事の全文がリポジトリにない。
-   **文書:** 要件書 F-006 の文書が仕様と一致し、ADR の「食い違い」が残っていない。

## 9. 次のステップ (Next Steps)

-   PR-3 のマージの後、issue #1459 を閉じるかを人に確かめる。
-   OpenAI の出力の上限の測り直しは、ステップ 3-4 で作る issue で扱う。

## 変更履歴

- 2026-12-23 承認（isseis、#1469）
- 2026-12-23 セッション中の再承認：条件を満たす出力の上限がないときのテストと AC-16 の扱いを決めた（isseis、#1480）
