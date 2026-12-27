# 実装計画書：ビューアの配置を見直し、記事に出典と作成情報を示す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-26 |
| Review date | 2026-12-26 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

承認済みの [01_requirements.md](01_requirements.md)（以下「要件書」）と [02_architecture.md](02_architecture.md)（以下「設計書」）に従い、記事の Markdown、記事生成モジュールの結果、ビューアの表示を改める。本書は、どの順に、どのファイルを変え、何で確かめるかを決める。型、書式、文言の決まりは設計書と要件書を参照し、繰り返さない。

### 1.2. 実装の原則

-   **両側を同時に変える:** 記事生成モジュールのリクエストと結果は、Go と拡張の両方が欄の過不足を拒む。欄を足す PR は、両側と、その欄を使うテストの値を一緒に変える。
-   **ポップアップを変えない:** ポップアップと共有する部品（`renderJob.ts`、カタログの今の文言）は、ポップアップの表示を変えない。`render.test.ts`・`popupView.test.ts`・`launch.test.ts` の表示に関する期待値は変えない。
-   **テストが落ちることの確認:** テストごとに、守るものを壊して落ちることを確かめ、コミットのメッセージに書く（[CLAUDE.md](../../../CLAUDE.md)「Testing Strategy」）。以下のステップでは繰り返さない。
-   **テストの消し方:** 代わりのテストを先にコミットする。その後、消す関数と、その関数だけを確かめるテストを 1 つのコミットで消し、`make coverage-compare`（拡張のテストは `make ext-coverage-compare`）に `BASE=<親のコミット>` を付けて走らせる。出力はコミットのメッセージと PR の説明に書く。書式の変更で落ちるテストのうち、確かめる対象がなくなるものは書式を変える直前のコミットで消し、ほかは書式を変えるコミットで新しい形に直す。
-   **文書を直す時期:** 書式や検査を述べる文書とガードテストのある例は、それを変えるステップで直す。画面の配置を利用者に説明する `README.md` と `INSTALL.md` は、配置が固まった後のフェーズ 4 で直す。

### 1.3. 計画の際に決めたこと（2026-12-26）

**人に尋ねて決めたこと:**

-   **PR の分け方:** 6 つに分ける。設計書 §8 の 2 番目からは、版の受け渡しと `generator` を切り出して先の PR にし、3 番目は 2 つの PR に分ける。
    -   理由: Markdown の形と結果の欄を変える PR は、欄の過不足を両側が拒むので分けられず、最も大きく危険である。そこで、前後の PR に移せるものは移して、この PR を小さくする。版はリクエストの欄で、結果の欄とは独立しているので、設計書 §8 が「同じ PR」とする理由は版には当てはまらない。
    -   採らなかった案: 設計書 §8 のまま 4 つにする案。PR の数は減るが、2 番目がさらに大きくなり、3 番目の PR では状態の変更と見た目の変更を一度に読むことになる。
    -   ADR の判断: なし。PR の分け方はタスクの中で閉じるためである。
-   **手動の確認の時期:** 配置が完成する PR-5 を開いた後、マージの前に、その PR のブランチの開発用のビルドで人が確かめる。結果は最後の PR で本書に記録する。
    -   理由: 不具合を同じ PR で直せる。
    -   採らなかった案: マージの後に確かめる案。マージは待たされないが、不具合の修正に別の PR が必要になる。
    -   ADR の判断: なし。確認の進め方はタスクの中で閉じるためである。
-   **タスク 0175 との順序:** 本タスクの実装は、タスク 0175（`claude-opus-5-6` の評価）の料金表の PR がマージされ、評価に使う CLI がビルドされてから始める。
    -   理由: 0175 は、`main` から 1 回だけビルドした CLI ですべての記事を生成し、[check_article.py](../0008_column_prompt/check_article.py) で記事を調べる（[0175 の設計書](../0175_opus_5_6_evaluation/02_architecture.md) §3.2・§3.5）。このスクリプトは今の `--out` の書式だけを読む。0175 の CLI を先にビルドすれば、本タスクの検査・書式・プロンプトの変更が評価に入らず、スクリプトも変えずに済む。
    -   採らなかった案: 本タスクを先に進める案。本タスクは待たずに始められるが、スクリプトを新しい書式に合わせる必要がある。さらに、0175 のビルドの前に人が本タスクの差分の扱いを判断し、プロンプトの PR だけを後に回すことになる。
    -   ADR の判断: なし。2 つのタスクの進め方で、後のタスクを縛らないためである。

**計画の中で決めたこと（PR のレビューで確かめる）:**

-   **作成情報を、状態を変える PR に入れる:** 作成情報の表示と、記事を持つ状態から手順リストを除く変更（AC-04〜AC-06）は、残りの配置の PR ではなく、状態を変える PR のステップ 3-3 に入れる。記録が捨てられた状態は工程の状態を持たないので、作成情報をこの状態より先か同時に入れないと、この状態だけ所要時間と料金が表示されなくなるためである。
-   **Go と拡張の固定文の照合:** 拡張のテストが、`internal/publisher/testdata/golden/` のファイルの作成情報の文と、ビューアの日本語の作成情報を比べる（設計書 §3.7 の「1 つのテスト」）。この方法は、Go のソースを読み取る必要がない。また、`internal/publisher` は拡張の CI を走らせるディレクトリの一覧（`extension/scripts/has-extension-changes.sh` が読む、記事生成モジュールの依存の一覧）に入るので、Go の側だけを変えた PR でもこのテストは走る。
-   **CommonMark での描画の確認（AC-26）の入力:** すべての ASCII の記号を含む値の golden を足し、そのファイルを CommonMark の処理系に渡す。開発用のビルドでは、動画のタイトルやモデル名に任意の文字を入れられないためである。処理系は CommonMark の公式の試用ページ（<https://spec.commonmark.org/dingus/>）とし、依存は加えない。この確認はブラウザの表示に左右されず、golden も PR-3 で完成するので、これだけは PR-3 のマージの前に人が行う。不具合があれば、エスケープを変える PR-3 の中で直せる。設計書 §7.3 が求める、開発用のビルドで保存したファイルの描画は、PR-5 のマージの前に、ほかの手動の確認と一緒に行う。
-   **`TestNeutralizedDisplayMarkdownLinearTime` の名前:** 測る関数の名前に合わせて変える（1.5 の表）。今の名前は、なくなる関数を指すためである。
-   **配布しない期間:** PR-3 のマージから PR-6 のマージまで、拡張を配布しない。その間のビューアは、`INSTALL.md` の説明と違う。また、PR-4 から記事のタイトルがブラウザの履歴に残るが、利用者向けの文書がそれを説明するのは PR-6 である。
-   ADR の判断: 以上の 5 つはなし。どれもタスクの中で閉じるためである。要件書と設計書の決定に伴う ADR の更新は、それぞれの PR（#1494・#1499）で済んでいる。

### 1.4. 既存コード調査結果

コミット `92cd8490` で読んだ。設計書が行番号を確かめた `43fb5c68` から、本タスクが変えるコードに変更はない（`git diff --stat 43fb5c68 92cd8490 -- internal extension cmd prompts` に出るのは `internal/chief` と `internal/ghci` などの staff のコードだけである）。

**使い回すもの:**

| 場所 | 今あるもの | 使い方 |
|---|---|---|
| `internal/writer/output.go:188` `CheckChannelName` | チャンネル名の規則 | 規則の本体を `CheckVideoTitle` と共有する（ステップ 1-1） |
| `internal/writer/testutil/helpers.go:47` `ChannelNameCases` | 3 か所の検査に当てる値の表 | 動画のタイトルの検査にも同じ表を使う（ステップ 1-1） |
| `internal/publisher/mention.go` `neutralizeAts` | 無効化の規則 | 変えない。値ごとに `keepURLPaths` を渡す（ステップ 2-3） |
| `internal/publisher/file_render.go` `writeFrontMatterValue` | フロントマターの値の引用 | `generator` にも使う（ステップ 2-1） |
| `internal/publisher/golden_test.go` `TestRenderGolden` | ファイル全体の比較 | テストケースを足す。`-update` で作り直し、差分を読む |
| `internal/strictjson` | リクエストの閉じた集合の検査 | `appVersion` にも使う（ステップ 2-1） |
| `extension/src/core/wasmResult.ts` `exactMembers`・`withOptional`・`textMember` | 結果の欄の検査 | 新しい欄にも使う。ジョブの記録と知らせも同じ `articleResult` で読む（ステップ 2-4） |
| `extension/src/ui/drawOnChange.ts` | 変わったときだけ描き直す部品 | 新しい通知と作成情報にも使う（ステップ 3-2・3-3） |
| `extension/src/core/i18n/locale.ts` `formatDuration`・`formatUsd` | 所要時間と料金の書き方 | 作成情報にそのまま使う（ステップ 3-3） |

**足りないもの:** 版の型、出典の行と作成情報の文、値のエスケープ、manifest の版を読む関数（`extension/src` に `getManifest` の呼び出しはない）、状態から見出しとタブの印を決める部品。

**注意すること:**

| 場所 | 内容 | 本書での扱い |
|---|---|---|
| `internal/extjob/result_test.go:202` `TestResultWithinLimit` | 3,000 コードポイントの動画のタイトルを使う | 検査を足すステップ 1-1 で、規則に合う値に直す |
| `internal/pipeline/pipeline_test.go` `TestCommonTypesFieldSets` | `writer.Article` の欄の集合を固定している | 欄を足すステップ 1-1 で直す |
| `cmd/yt2column/output_layout_docs_test.go` `TestOutputLayoutDocsContract` | `cli.md` の例を実際の出力と比べる | 出力を変えるステップ 2-1 と 2-3 で、例も直す |
| `extension/src/viewerApp.ts` `findViewerElements` | 要素が 1 つでも欠けると何も描かない | `viewer.html`・`ViewerElements`・`extension/test/helpers/dom.ts` を同時に変える |
| `extension/scripts/popup-preview.ts` | ビューアの描画の関数を直接呼び、結果の JSON も組み立てる | 関数の引数か結果の欄を変えるステップ（2-4・2-5・3-1〜3-3・3-5）で一緒に直す |
| `extension/src/viewerApp.ts` `onRecord` | 記録がないと、見出しとタブのタイトルの元を URL の値に戻す | 記事を示しているときは戻さない（ステップ 3-2） |
| `extension/src/ui/renderJob.ts` の `jobStateNodes`・`jobStateSummary`・`startFailure`・`startFailureSummary` | ポップアップ（`ui/render.ts`）と共有する | 見出しと重なる文を引数にする。ポップアップは今の文言を渡す（ステップ 3-1） |
| `extension/test/metadataDocs.test.ts` | `INSTALL.md` の文言をカタログと比べる | 今の文言は変えないので、期待値は変わらない |
| `internal/writer/prompt_test.go` の `TestWriteExpansionFailure`・`TestWritePromptSizeLimit`・`TestWritePromptSizeLimitStopsExpansion` | 空白だけのタイトルや、プロンプトの上限の長さのタイトルで、テンプレートの展開の失敗を起こす | 検査を足すと、展開の前に拒否される。ステップ 1-1 で、値を概要欄に移す |
| `internal/extjob/result_test.go:165` `articlesAtResultLimit` | 結果が本文を 2 回、モデル名を 1 回持つことを利用して、上限ちょうどの記事を作る | 回数が変わるステップ 2-3 と 2-4 で直す。最後の 1 バイトは、結果に 1 回だけ現れる `ModelVersion` で合わせる。`ModelVersion` が空だと `(none)` と書かれて長さが変わるので、先に空でない値を入れる |
| `cmd/yt2column/integration_test.go:131` `checkIntegrationArticle` | ファイルの末尾が出典リンクであることを確かめる。`integration` タグが付き、`make test` と CI では走らない | ステップ 2-3 で新しい形に直す |
| `docs/tasks/0008_column_prompt/check_article.py` | 今の `--out` の書式を読む | 変えない（1.3「タスク 0175 との順序」）。`internal/publisher/golden_test.go` の、golden がこのスクリプトを通るという説明を、ステップ 2-1 で除く |
| `docs/dev/guides/development.md` の値の表 | `extension/test/jobCodes.test.ts` が、状態・工程・失敗などの値の集合と比べる | 本タスクはこれらの集合に値を足さないので、表は変えない。ジョブの記録が持つものを述べる段落だけを直す（ステップ 2-6） |

**型の作り方:** 値で振る舞いを分ける新しい型は `publisher.AppVersion` と `publisher.Models` である。`AppVersion` は非公開の欄を持ち、パッケージの外では `NewAppVersion` とゼロ値でしか作れない。`internal/publisher` の中でも、値を持つ `AppVersion` は `NewAppVersion` だけが作る。`Models` は出力の値で、作るのは `NeutralizeArticle` が呼ぶ 1 つの関数だけにする。`internal/extjob` は、`Models` を JSON に変えるとき、知らない種類をエラーにする。

### 1.5. 名前の変更

| 今の名前 | 新しい名前 |
|---|---|
| `publisher.NeutralizedDisplayMarkdown` | `publisher.NeutralizeArticle` |
| `publisher.NeutralizedDisplay` | `publisher.NeutralizedArticle` |
| `publisher.NeutralizeHeading` | なくす（`NeutralizeArticle` が値ごとに無効化する） |
| `TestNeutralizedDisplayMarkdown` | `TestNeutralizeArticle` |
| `TestNeutralizedDisplayMarkdownURLPathConditions` | `TestNeutralizeArticleURLPathConditions` |
| `TestNeutralizedDisplayMarkdownKeptAts` | `TestNeutralizeArticleKeptAts` |
| `TestNeutralizedDisplayMarkdownLinearTime` | `TestNeutralizeArticleLinearTime` |
| `TestNeutralizedDisplayMarkdownRejectsUnpublishable` | `TestNeutralizeArticleRejectsUnpublishable` |

今の名前は、`Makefile`、`CLAUDE.md`、`docs/translation_glossary.md`、`internal/publisher/makefile_test.go`、`internal/transcript/makefile_test.go`、`internal/extjob`、`docs/dev/conventions/package_reference.md` にも現れる（`rg -n "NeutralizedDisplay|NeutralizeHeading"` を `docs/tasks/` を除いて走らせた結果）。すべてをステップ 2-3 か 2-6 で直す。

## 2. 実装ステップ (Implementation Steps)

フェーズは設計書 §8 の優先順位の 1〜4 に対応する。

### フェーズ 1: 動画のタイトルの検査

**始める条件:** 0175 の料金表の PR がマージされ、評価に使う CLI がビルドされている（1.3）。ステップ 1-1 の前に人に確かめ、済んでいなければ始めない。

#### ステップ 1-1：3 か所の検査

-   **変えるファイル:** `internal/writer/`（`writer.go`・`errors.go`・`output.go`・`article.go`・`prompt.go` とテスト）、`internal/writer/testutil/helpers.go`、`internal/extjob/extjob.go` とテスト、`internal/pipeline/pipeline_test.go`、`cmd/yt2column/run_test.go`
-   [x] `CheckVideoTitle` と `ErrInvalidVideoTitle` を足し、`CheckChannelName` と規則を共有する（設計書 §3.1）。エラーは、どちらの値の検査かと破った規則だけを示す。
-   [x] `writer.Article` に `VideoTitle` を足し、`newArticle` が字幕の `Title` を変えずに入れる。
-   [x] `validateTranscript`・`CheckPublishable`・`extjob.Prepare` で検査する。エラーの包み方は設計書 §3.1 のとおりにする。
-   [x] `ChannelNameCases` を、動画のタイトルのテストも使う名前と説明に改め、3 か所の検査に同じ表を当てる。CLI の経路（`info.json` のタイトル）で LLM を呼ばないことは、`cmd/yt2column/run_test.go` で確かめる。
-   [x] `TestCommonTypesFieldSets` と `TestResultWithinLimit` を直す。
-   [x] `prompt_test.go` の 3 つのテスト（1.4）が使う値を、タイトルから概要欄に移す。期待するエラーは変えない。`TestWriteRejectsInvalidTranscript` の UTF-8 でないタイトルのテストケースでは、動画のタイトルのエラーも期待する。
-   **完了の条件:** 規則に反するタイトルが 3 か所のそれぞれで拒否され、エラーに値が出ないことをテストが確かめている。

#### ステップ 1-2：検査を述べる文書

-   **変えるファイル:** `docs/dev/security.md` §6、`docs/dev/guides/cli.md`、`docs/dev/conventions/package_reference.md`、`INSTALL.md`
-   [x] security.md に動画のタイトルの検査を書く（AC-43 のうち、検査の部分）。
-   [x] `cli.md` の、保存した `info.json` の値の検査の説明に、動画のタイトルを足す（AC-44 のうち、受け付けない値の説明）。
-   [x] `package_reference.md` の `internal/writer` の行に、`CheckVideoTitle` を足す。
-   [x] `INSTALL.md` の「取得できない値の扱い」と、「参考」のチャンネル名の説明に、動画のタイトルも同じ規則で拒否されることを足す（AC-42 の最後の文）。
-   **完了の条件:** `make doc-guard` と `make ext-test` が通る。

### PR-1 作成ポイント: video title check

**対象ステップ**: 1-1 / 1-2

**推奨タイトル**: `feat(0174): 動画のタイトルをチャンネル名と同じ規則で検査する`

**レビュー観点**: 3 か所の検査が同じ規則を使うこと / エラーに値が出ないこと / プロンプトの上限のテストが守るものを失っていないこと

**実装モデル要件**: low

**判定理由**: どの条件にも当たらない。

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1507
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: Markdown の形と結果の欄

#### ステップ 2-1：版の受け渡しと `generator`

-   **変えるファイル:** `internal/publisher/`（`provenance.go`（新規）・`file_render.go`・`file.go` とテスト、`testdata/golden/`）、`internal/extjob/`（`module.go`・`run.go` とテスト）、`cmd/yt2column-extjob/run.go`、`cmd/yt2column/run_test.go`、`extension/src/`（`browser/chromeDeps.ts`・`viewer.ts`・`viewerApp.ts`・`viewerRunner.ts`）とテスト、`docs/dev/guides/cli.md`
-   [ ] `AppVersion`・`NewAppVersion`・`ErrInvalidAppVersion` を作る（設計書 §3.2）。境界の値（0、65535、65536、先頭の 0、5 個目の数、空文字、改行と記法を含む値）を確かめる。
-   [ ] `FileContent` に版の引数を足し、フロントマターの先頭のキーとして `generator` を書く。`FilePublisher` はゼロ値を渡す。
-   [ ] `generate` のリクエストに必須の `appVersion` を足し、`Run` に渡す（設計書 §3.4）。欠け、型の違い、形の違いが、LLM の実装を作る前に `request_shape` で失敗することを `TestGenerateRejectsShape` に足す。
-   [ ] `appVersion` が `inputDigest` に入らないことと、リクエストの版が `Run` を通って結果の `file` に入ることを確かめる。
-   [ ] `chromeDeps.ts` に manifest の `version` を読む関数を足し、`viewerRunner.ts` がリクエストに入れることを確かめる。`cmd/yt2column-extjob` は固定の版を渡す。
-   [ ] golden を作り直し、`cli.md` の例とキーの説明を直す。golden の差分が、各ファイルの先頭へのキー 1 行の追加だけであることを、7 章の「差分の記録（AC-30）」に書く。golden が `check_article.py` を通るという `golden_test.go` の説明を除く。
-   [ ] 日本語のリテラル（`generator` の製品名）の場所を #726 に書き加える（投稿の前に利用者の承認を得る）。
-   **完了の条件:** 開発用の fake で作った結果の `file` が `generator` に版を持ち、`--out` のファイルは版を持たない。`make ext-check` が通る。

### PR-2 作成ポイント: extension version and generator

**対象ステップ**: 2-1

**推奨タイトル**: `feat(0174): 拡張の版を記事生成モジュールに渡し、ファイルに書く`

**レビュー観点**: 版の形の検査が LLM の呼び出しより前にあること / Go と拡張のリクエストの欄が一致すること / フロントマターの差分が 1 行の追加だけであること

**実装モデル要件**: low

**判定理由**: どの条件にも当たらない。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 2-2：出典の行と作成情報の文の部品

-   **変えるファイル:** `internal/publisher/provenance.go` とテスト
-   [ ] 値のエスケープ、出典の行、作成情報の文、`Models` とそのまとめ方を作る（設計書 §3.3）。モデル名が同じかどうかは、加工する前の値で比べる。
-   [ ] タイトルとチャンネル名の有無、モデルのまとめ方（字数の調整と検証・推敲の有無を含む）、版の有無の組み合わせを、完成した文字列で確かめる。
-   [ ] ASCII のすべての記号を含む値で、設計書が挙げる 10 個だけの直前に `\` が入ることを確かめる。
-   **完了の条件:** 部品のテストが通る。まだ出力には使わない。

#### ステップ 2-3：3 つの出力の組み立て

-   **変えるファイル:** `internal/writer/output.go` とテスト、`internal/publisher/`（`display_render.go`・`file_render.go`・`publisher.go`・`mention.go` の説明とテスト、`testdata/golden/`）、`internal/transcript/makefile_test.go`、`Makefile`、`internal/extjob/`（`extjob.go`・`run.go`・`test_helpers.go` とテスト）、`cmd/yt2column/`（`run_test.go`・`integration_test.go`・`output_layout_docs_test.go`）、`docs/dev/guides/cli.md`
-   [ ] `newArticle` の本文から出典のブロックを除き、`sourceLabel`・`sourceBlock`・`bodySeparator` をなくす。LLM が書いた出典らしき行が本文に残り、`SourceURL` が動画 ID から作られることを、`TestWriteSourceBlock` を直したテスト（`TestWriteSourceURL`）で確かめる。
-   [ ] コピーする Markdown とファイルの本体を、同じ組み立ての関数で作る。`NeutralizeArticle` は、無効化してからエスケープした値を渡す（設計書 §3.3）。
-   [ ] `internal/extjob` の呼び出しを `NeutralizeArticle` に替える。結果の欄はステップ 2-4 まで変えず、`videoTitle` と `channelName` の値だけを `NeutralizeArticle` が返す値にする。`Prepared.videoTitle` と、`complete`・`articleResult`・`maxResultSize` の動画のタイトルの引数をなくし、テストは `writer.Article` の `VideoTitle` に値を入れる。
-   [ ] `articlesAtResultLimit` と、`cmd/yt2column/run_test.go` のチャンネル名の行の期待値を直す。
-   [ ] `checkIntegrationArticle` を新しい形（タイトルの後の出典の行、空でない本文、`---` と作成情報）に直す。このテストは LLM の API を呼ぶので走らせず、`make lint` でコンパイルできることだけを確かめ、PR の説明にそう書く。
-   [ ] 無効化のテストを、1.5 の名前で新しい形に直し、設計書 §7.1 の「無効化」の項目を足す。値の `[` とコードが置く `[` で本文の URL の扱いが分かれること、語の途中の `@` と `&#64;` の扱い、値の種類ごとの URL のパスの `/@` の扱いを含む。
-   [ ] `Markdown` が `Body` をそのまま含み、無効化で入った U+200B を除くとファイルの本体と一致することを確かめる。
-   [ ] golden に、すべての ASCII の記号を含む動画のタイトル・チャンネル名・モデル名のテストケースと、動画のタイトルがないテストケースを足す。残りのテストケースには動画のタイトルを入れ、`goldenBody` から出典の行を除く。
-   [ ] `escapeLeadingMarkdown` とそれだけが使う関数を、`TestEscapeLeadingMarkdown` と一緒に消す。
-   [ ] `TestRenderFileArticleChannelLine` を消す（設計書 §7.1）。代わりは、ステップ 2-2 の出典の行のテストである。
-   [ ] `cli.md` の「出力の書式」の、並べ方、チャンネル名の行、行頭の記号の扱い、出典リンクの説明を直す（AC-44）。
-   [ ] `NeutralizeHeading` を `TestNeutralizeHeading` と一緒に消す。そのテストケース（URL のパス、文字参照、似た文字、語の途中、空）は、先に `TestNeutralizeArticle` に移す。
-   [ ] `_checks/front_matter.sh` を書いて走らせ、今からある golden のフロントマターが PR の前後で同じことを確かめる。結果を 7 章に書く。
-   [ ] AC-26 の手動の確認の手順を、PR の説明に未完了の項目として書く。確認は、PR を開いた後、マージの前に人が行い、日付と結果を PR の説明に書く。
-   **完了の条件:** `make test`（`make test-parse-norace` を含む）が通り、`cli.md` の例が実際の出力と一致する。

#### ステップ 2-4：結果の欄

-   **変えるファイル:** `internal/extjob/`（`extjob.go`・`run.go`・`test_helpers.go` とテスト）、`extension/src/core/wasmResult.ts`、`extension/test/helpers/record.ts`、記事の値を持つ拡張のテスト（`rg -ln "mentionsNeutralized" extension/test extension/scripts` が挙げるファイル）
-   [ ] `ArticleResult` に `title`・`body`・`models` を足し、`NeutralizeArticle` の値を入れる。
-   [ ] 結果が本文を 3 回持つようになるので、`articlesAtResultLimit` の割る数と、`TestResultWithinLimit` の長い本文のテストケースの行数を直す。
-   [ ] `wasmResult.ts` に同じ欄の検査と `ArticleModels` を足す（設計書 §3.4）。欠け、余分、型の違い、空の値、`kind` と欄の食い違いを拒否することを確かめる。ジョブの記録と完成の知らせでも同じ拒否になることを、`jobRecord.test.ts` と `jobMessages.test.ts` で確かめる。
-   [ ] 8,000 字の日本語の本文を持つ記事が `maxResultBytes` に収まることを確かめる。
-   **完了の条件:** 開発用の fake を通した結果の JSON の欄を、Go と拡張のテストが同じ欄の集合と比べて確かめている。

#### ステップ 2-5：本文の解釈と、主見出し・出典の表示

-   **変えるファイル:** `extension/src/core/articleMarkdown.ts`、`extension/src/ui/`（`articleBody.ts`・`icons.ts`・`renderViewer.ts`）、`extension/src/viewerApp.ts`、`extension/src/core/i18n/`（`catalog.ts`・`en.ts`・`ja.ts`）、`extension/static/`（`viewer.html`・`viewer.css`）、`extension/scripts/popup-preview.ts`、`internal/llm/devfake/articles/elements.md`、対応するテストと `helpers/articleDom.ts`・`helpers/dom.ts`
-   [ ] 記事のタイトルの見出しの規則をなくし、節の見出しを `h2` にする（設計書 §3.5）。`parseArticleMarkdown` には `body` だけを渡す。`# ` と、`#` とタブで始まる行が、段落とリストの続きの行のどちらでも文字のまま残ることを確かめる。
-   [ ] 記事を持つ状態の主見出しを記事のタイトルにし、`lang="ja"` を付ける。記事を持たない状態の見出しは、ステップ 3-1 まで今の値のままにする。
-   [ ] 出典を `dl` で描く（設計書 §3.7）。リンクの要素は作り直さない。あわせて、動画のタイトルがないときの代わりの文字、チャンネルがないときの表示、外部リンクの印、画面に表示しない「新しいタブで開く」を扱う。今の `#channel` とカタログの `videoLink` はなくす。
-   [ ] コピーは `markdown` を、保存は `file` を、それぞれ変えずに使うことを確かめる。
-   [ ] HTML、Markdown の記法、双方向の制御文字を含む値が、文字のまま示されることを確かめる。
-   [ ] 開発用の fake の記事 `elements.md` の 34 行目（`#` とタブの行）と 77 行目（「出典のほかに」）を、新しい規則に合う説明に直す。34 行目は、文字のまま示される行の実例として残す。
-   [ ] 今の規則だけを確かめていた拡張のテスト（記事のタイトルの見出し、チャンネル名の行、末尾の出典の行）を、代わりのテストの後に消す。
-   **完了の条件:** 記事のタイトルと動画のタイトルが、記事を持つ状態の画面にそれぞれ 1 回だけ出る。`make ext-check` が通る。

#### ステップ 2-6：書式と境界を述べる文書

-   **変えるファイル:** `docs/dev/`（`project_overview.md`・`security.md`）、`docs/dev/guides/`（`generation.md`・`development.md`）、`docs/dev/conventions/`（`package_reference.md`・`test_organization.md`）、`CLAUDE.md`、`docs/translation_glossary.md`、`prompts/README.md`
-   [ ] AC-44 が挙げる記述のうち、`cli.md` と、画面の用語（「動画のセクション」「見出し」）を除くものを直す。
-   [ ] `development.md` の、ジョブの記録が持つものの段落に、記事が持つ値の変更を反映する。
-   [ ] `test_organization.md` の「Golden Files」の節の、チャンネル名の行に触れる記述を直す。AC-44 にはないが、同じ書式を述べているためである。
-   [ ] security.md §6・§8.1 の、出典の行の位置と作り方、無効化の対象、ビューアが解釈する範囲を直す（AC-43）。
-   [ ] security.md が述べる残るリスクも直す。チャンネル名の行の途中の記法が描画されるという記述（§6・§8.1）を除き、要件書 §4.2 と設計書 §5.3 が受け入れたリスクを書く。
-   [ ] `docs/translation_glossary.md` に「出典の行」「作成情報」を足す。
-   [ ] 日本語のリテラル（出典の行と作成情報の文）の場所を #726 に書き加える（投稿の前に利用者の承認を得る）。
-   **完了の条件:** 1.5 の表の今の名前が、`docs/tasks/` と ADR の履歴を除いて残っていない。`make doc-guard` が通る。

### PR-3 作成ポイント: Markdown layout and result fields

**対象ステップ**: 2-2 / 2-3 / 2-4 / 2-5 / 2-6

**推奨タイトル**: `feat(0174): 記事の Markdown に出典の行と作成情報を示す`

**レビュー観点**: 無効化とエスケープの順序、値の `[` と本文の URL の扱い / Go と拡張の結果の欄の一致 / 今の無効化のテストケースが残っていること / CommonMark の処理系での確認の結果が PR の説明にあること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 2-3 が、メンションの無効化という守りに触れる高リスクのステップに当たる。無効化の規則は変えず、段階的な移行もないので、`high` の条件には当たらない。軽いモデルでは、エスケープと無効化の順序や URL のパスの扱いを誤るか、テストを直すときに今のテストケースを落としやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: ビューアの残りの配置

#### ステップ 3-1：状態ごとの見出しとタブのタイトル

-   **変えるファイル:** `extension/src/core/`（`viewerPhase.ts`（新規）・`viewerTitle.ts`・`i18n/`）、`extension/src/ui/`（`renderJob.ts`・`render.ts`・`renderViewer.ts`）、`extension/src/viewerApp.ts`、`extension/scripts/popup-preview.ts`、対応するテスト（`viewerPhase.test.ts` は新規）
-   [ ] `viewerPhase` を作り、主見出しの文言とタブの印の両方をこの値から選ぶ（設計書 §3.6）。要件書 F-003 の表のすべての行を、両方の言語で確かめる。
-   [ ] `renderJob.ts` の 4 つの関数が、見出しと重なる文を引数で受け取るようにする。ビューアだけの文言をカタログに足す（設計書 §3.7「状態の内容」）。
-   [ ] 記事を持たない状態の要約の領域に、見出しの文と状態の内容の文を 1 回ずつ入れる。
-   [ ] 生成中から完了と失敗へ移っても、出典のリンクが同じ要素のままで、フォーカスが動かないことを確かめる。
-   **完了の条件:** 手順、経過時間、理由と対処、不明の料金、設定の操作が、今と同じ状態で示されることをテストが確かめている。

#### ステップ 3-2：通知の位置と、記録が捨てられた状態

-   **変えるファイル:** `extension/src/core/`（`jobView.ts`・`viewerPhase.ts`）、`extension/src/viewerApp.ts`、`extension/src/ui/renderViewer.ts`、`extension/src/core/i18n/`、`extension/static/`（`viewer.html`・`viewer.css`）、`extension/scripts/popup-preview.ts`、対応するテスト
-   [ ] 開発用のビルドの印と、3 つの通知を、主見出しの前に決めた順で置く（設計書 §3.7 の表の 1 と 2）。「記事を保持できなかった」の文は、状態の内容から通知に移す。
-   [ ] `ViewerState` に `dropped` を足し、設計書 §6.2 のとおりに移る。出典、タブのタイトルの元、`fileTitle` を書き換えない。
-   [ ] `dropped` に移ったときは、要約の領域に、記録が捨てられたことを知らせる通知の文だけを入れる。`unstored` では、今と同じく「記事を保持できなかった」の文を 1 回だけ入れる。
-   [ ] 次のことを確かめる。
    -   記録が捨てられた後も、コピー、保存、ファイルの名前が前と同じである。
    -   `unstored` のときは、記録がなくなっても変わらない。
    -   記事を示していないときに記録がなくなった場合と、読み込み直した場合は、「記事が失われた」になる。
-   **完了の条件:** 設計書 §6.2 の図の 3 つの行き先のそれぞれに、テストがある。

#### ステップ 3-3：作成情報

-   **変えるファイル:** `extension/src/ui/renderViewer.ts`、`extension/src/viewerApp.ts`、`extension/src/core/i18n/`、`extension/static/`（`viewer.html`・`viewer.css`）、`extension/scripts/popup-preview.ts`、対応するテスト（`creationNote.test.ts` は新規）
-   [ ] 作成情報を記事の外の末尾に描く（要件書 AC-05）。版は manifest の値、ほかは結果の値を使い、リンクはステップ 2-5 の部品を使う。
-   [ ] 記事を持つ状態で `jobStateNodes` を呼ばないようにし、手順リストと、今の所要時間と料金の一覧を示さない。完成したことの知らせは要約の領域に残す。
-   [ ] `creationNote.test.ts` で、`mixed_models.md` と `same_model.md` の golden の作成情報の文と、日本語の画面の作成情報が、製品名・リポジトリの URL・工程の名前について一致することを確かめる。
-   **完了の条件:** `done`・`unstored`・`dropped` のどの状態でも、作成情報が同じ形で示される。`make ext-check` が通る。

#### ステップ 3-4：タブのタイトルが履歴に残ることの記載

-   **変えるファイル:** `docs/dev/security.md`
-   [ ] §8.1 に、記事のタイトルがタブのタイトルとブラウザの履歴に残ることを書く（AC-43 の残り）。
-   **完了の条件:** AC-43 が挙げる 5 つの項目が、すべて security.md にある。

### PR-4 作成ポイント: viewer states and creation note

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `feat(0174): ビューアの見出しと通知を状態ごとに示し、作成情報を加える`

**レビュー観点**: 記録が捨てられた後も記事と操作が残ること / 状態の読み上げが 1 回だけであること / ポップアップの表示が変わらないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 3-2 が、記録の変化で状態を移す高リスクの状態機械に当たる。軽いモデルでは、記録がなくなるタイミングによって、出典やファイルの名前を失うか、読み上げを重複させやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 3-5：2 組の操作

-   **変えるファイル:** `extension/static/`（`viewer.html`・`viewer.css`）、`extension/src/ui/renderViewer.ts`、`extension/src/viewerApp.ts`、`extension/scripts/popup-preview.ts`、対応するテストと `helpers/dom.ts`
-   [ ] 本文の前と後に、コピー、保存の順の操作の組と結果の行を置く。どちらの組も同じ処理を呼ぶ。
-   [ ] 結果は押した組の行だけに書き、もう一方の行を空にする。
-   [ ] 本文を最後に描く。本文の描画が失敗しても、通知、出典、両方の組、作成情報が残ることを確かめる。
-   [ ] ページの要素の並びを、設計書 §3.7 の表の順で確かめる。
-   **完了の条件:** `popupHtml.test.ts` が、すべての要素の順と、状態を知らせる 3 つの領域を確かめている。

#### ステップ 3-6：見た目

-   **変えるファイル:** `extension/static/viewer.css`、`extension/test/style.test.ts`。`theme.css` の `.action-button` は設定画面も使うので、変えない。
-   [ ] 本文の枠線と、枠線のための余白をなくす。番号付きリストの 9 桁の番号は、リストの左の余白と今の本文の余白を合わせた幅に収まっているので、本文の余白をなくす分はリストの左の余白に足す。
-   [ ] コピーを塗りつぶし、保存を枠線のボタンにする。
-   [ ] 主見出しと出典に、改行の指定（`word-break: auto-phrase`、`overflow-wrap: anywhere`）と、双方向の文字を分離する指定を当てる。
-   [ ] 新しい色の組をコントラストの表に足す。出典と作成情報のリンク、2 組のボタンが 44×44 CSS ピクセル以上であることを確かめる。
-   [ ] 手動の確認（7 章の「手動の確認の記録」の、2 行目から後）の項目と手順を、PR の説明に未完了の一覧として書く。確認は、PR を開いた後、マージの前に人が行い、日付、ブラウザ、結果を PR の説明に書く。
-   **完了の条件:** `make ext-check` が通り、PR の説明に手動の確認の一覧がある。

### PR-5 作成ポイント: viewer actions and styling

**対象ステップ**: 3-5 / 3-6

**推奨タイトル**: `feat(0174): 記事の前後に操作を置き、枠線をなくす`

**レビュー観点**: 結果の知らせが押した組だけに出ること / 本文の描画の失敗で操作が消えないこと / コントラストと 44×44 CSS ピクセルの大きさ / 手動の確認の結果が PR の説明にあること

**実装モデル要件**: low

**判定理由**: どの条件にも当たらない。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: プロンプトと残りの文書

#### ステップ 4-1：プロンプトの文言と版

-   **変えるファイル:** `prompts/`（`system.tmpl`・`shorten_system.tmpl`・`README.md`）、`docs/dev/production_profile.md`
-   [ ] 2 つのテンプレートの「出典は記事の末尾にシステムが付けます。」を「出典は記事にシステムが付けます。」に改める。`prompts/*.tmpl` の差分を読み、7 章の「差分の記録（AC-40）」に書く。
-   [ ] 生成のテンプレートの版を `v9` にし、`v8` との違いがこの文言だけで、評価をやり直していないことを書く（AC-41）。
-   **完了の条件:** `make test` が通る。

#### ステップ 4-2：利用者向けの文書と画面の用語

-   **変えるファイル:** `README.md`、`README.en.md`、`INSTALL.md`、`docs/translation_glossary.md`
-   [ ] `README.md` と `INSTALL.md` を AC-42 のとおりに直す。`INSTALL.md` は、ビューアの説明（見出し、状態ごとの表示、操作、記録が捨てられたとき）と、履歴の説明を直す。
-   [ ] `/mktrans README.md` で `README.en.md` に反映し、同じコミットに入れる。
-   [ ] 用語集の「動画のセクション」「見出し」を直す（AC-44 の残り）。
-   **完了の条件:** `make readme-sync-check`・`make doc-guard`・`make ext-test` が通る。

#### ステップ 4-3：手動の確認の記録

-   **変えるファイル:** 本書
-   [ ] PR-3 と PR-5 の説明にある手動の確認の結果を、7 章の「手動の確認の記録」に写す。
-   [ ] #673 に VoiceOver の結果が記録されていることを確かめる。記録がなければ、利用者の承認を得て書く。
-   **完了の条件:** 記録の表のすべての行に、日付と結果がある。

### PR-6 作成ポイント: prompts and user documents

**対象ステップ**: 4-1 / 4-2 / 4-3

**推奨タイトル**: `feat(0174): プロンプトの文言と利用者向けの文書を新しい配置に合わせる`

**レビュー観点**: プロンプトの差分が 1 つの文だけであること / INSTALL.md の説明が実際の画面と合うこと / 手動の確認の結果が記録されていること

**実装モデル要件**: low

**判定理由**: どの条件にも当たらない。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装の順序とマイルストーン (Implementation Order and Milestones)

### 3.1 マイルストーン

| マイルストーン | 終わりの状態 |
|---|---|
| M1（フェーズ 1） | 動画のタイトルが、LLM を呼ぶ前と出力の前に検査される |
| M2（フェーズ 2） | コピー、保存、`--out` の Markdown が新しい形になり、ビューアが記事のタイトルと出典を分けた値から描く |
| M3（フェーズ 3） | ビューアの配置が要件書のとおりになり、手動の確認が済む |
| M4（フェーズ 4） | プロンプトと文書が、変更後の仕様を述べる |

M2 と M3 の間、`main` のビューアでは新旧の配置が混ざる。記事を持たない状態では、ステップ 3-1 まで、動画のタイトルが見出しと出典の両方に出る。配布しない期間は 1.3 のとおりである。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 | 動画のタイトルの検査と、それを述べる文書 | low | hold |
| PR-2 | 2-1 | 版の受け渡しと、フロントマターの `generator` | low | auto |
| PR-3 | 2-2 / 2-3 / 2-4 / 2-5 / 2-6 | 3 つの出力の形、結果の欄、本文の解釈、主見出しと出典、書式を述べる文書 | standard+high-review | auto |
| PR-4 | 3-1 / 3-2 / 3-3 / 3-4 | 状態ごとの見出しとタブのタイトル、通知、記録が捨てられた状態、作成情報 | standard+high-review | auto |
| PR-5 | 3-5 / 3-6 | 2 組の操作と見た目。マージの前に手動の確認を行う | low | auto |
| PR-6 | 4-1 / 4-2 / 4-3 | プロンプトの文言と版、`README.md`・`INSTALL.md`、手動の確認の記録 | low | auto |

PR は番号の順に進める。PR-3 と PR-4 では、ステップごとにコミットを分け、PR の説明に読む順を書く。高リスクのステップ 2-3 と 3-2 を、ほかの変更から分けて読めるようにするためである。PR-1 を `hold` にするのは、始める前に、0175 の料金表の PR のマージと評価用の CLI のビルドを人が確かめるためである（1.3）。PR-5 の手動の確認は、PR-5 のマージの前に済むので、PR-6 は `auto` にする。

## 4. テスト戦略 (Test Strategy)

-   **Go の単体テスト:** 設計書 §7.1 の「動画のタイトル」はステップ 1-1、「出典の行と作成情報の文」は 2-2、「無効化」は 2-3、「大きさ」は 2-4 に置く。
-   **拡張の単体テスト:** 「拡張の形の検査」はステップ 2-4、「状態」は 3-1・3-2・3-5、「フォーカス」は 3-1、「コントラスト」は 3-6 に置く。
-   **統合テスト:** 開発用の fake で `extjob.Run` を通す今のテスト（`fakeArticleResultJSON` を使うもの）を新しい欄に合わせる。`cli.md` の例は `TestOutputLayoutDocsContract` が確かめる。
-   **セキュリティのテスト:** 設計書 §7.4 の 2 項目を、ステップ 2-1（版）と 2-5（値の描画）に置く。
-   **テストの補助コード:** 新しい `testutil/` のファイルは作らない。`internal/writer/testutil/helpers.go` と `extension/test/helpers/` の今のファイルを直す。
-   **手動の確認:** 7 章の「手動の確認の記録」に挙げる。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| 無効化とエスケープの順序か範囲を誤る | 貼り付けた先で意図しないメンションか偽のリンクになる | 規則（`neutralizeAts`）を変えず、設計書 §7.1 の項目を値の種類ごとに確かめる（ステップ 2-3） |
| 今のテストを直すときに、守っていた条件が抜ける | 無効化の守りが静かに弱まる | 今の `TestNeutralizedDisplayMarkdown` のテストケースは、期待値のうち本文の前後の行だけを変えて残す。消すテストのテストケースは、先に移す（ステップ 2-3） |
| 欄の追加で、ポップアップやジョブの記録の検査が結果を拒否する | 記事が完成しても示せない | 記録と知らせも同じ関数で読む。両方のテストに新しい欄の値を入れる（ステップ 2-4） |
| `word-break: auto-phrase` が Chrome か Brave で効かない | AC-50 を満たせない | 手動の確認で確かめる。効かなければ、作業を止めて人に尋ねる（要件書 AC-50） |
| 0175 の計画書か料金表の PR が遅れる | 本タスクの開始が遅れる | 待つことを受け入れる（1.3）。待てなくなったら、採らなかった案に替えるかどうかを人に尋ねる |
| 手動の確認で不具合が見つかる | PR-3 か PR-5 のマージが遅れる | 同じ PR で直し、その項目を確かめ直す。PR-5 で `internal/publisher` の不具合が見つかったら、実装モデル要件が `standard+high-review` の別の PR で先に直す |
| 書式を取り消す必要が出る | Go と拡張の一方だけを戻すと、結果が拒否される | 結果の欄を変えた PR のコミットを単位として戻す。後の PR がマージされていれば、新しいものから順に戻す |

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] 0175 の料金表の PR がマージされ、評価に使う CLI がビルドされた
- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2）
- [ ] PR-2 マージ済み（対象ステップ: 2-1）
- [ ] PR-3 の説明に、CommonMark の処理系での確認の結果を書いた（マージの前）
- [ ] PR-3 マージ済み（対象ステップ: 2-2 / 2-3 / 2-4 / 2-5 / 2-6）
- [ ] PR-4 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4）
- [ ] PR-5 の説明に、手動の確認の結果を書いた（マージの前）
- [ ] PR-5 マージ済み（対象ステップ: 3-5 / 3-6）
- [ ] PR-6 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

テストの名前は、今あるものを除いて予定の名前である。変えたときは、`/runplan` がこの表も直す。拡張のテストは `extension/test/` にあり、`ファイル::describe の名前` で示す。

| AC | 実装 | 検証 |
|---|---|---|
| AC-01 | 2-5・3-2・3-3・3-5 | `test`: `popupHtml.test.ts::viewer.html skeleton`、`renderViewer.test.ts::order and controls`。`manual`: フォーカスの順 |
| AC-02 | 2-5 | `test`: `articleMarkdown.test.ts::parseArticleMarkdown blocks`、`renderViewer.test.ts::article headings` |
| AC-03 | 3-6 | `test`: `style.test.ts::article typography` |
| AC-04 | 3-3 | `test`: `renderViewer.test.ts::renderViewer states` |
| AC-05 | 3-3 | `test`: `creationNote.test.ts::creation note`（両方の言語、料金が不明の場合、モデルの 2 つの種類、リンクの属性、Go の golden との一致） |
| AC-06 | 2-1・3-3 | `test`: `chromeDeps.test.ts::extension version`、`viewerRunner.test.ts::a run from the input to the result`、`viewerApp.test.ts::startViewer: a job URL` |
| AC-07 | 3-2 | `test`: `renderViewer.test.ts::renderViewer states`（記事を持つ状態を含む） |
| AC-08 | 2-5 | `test`: `renderViewer.test.ts::source list`。`manual`: 読み上げ |
| AC-09 | 2-5 | `test`: `renderViewer.test.ts::source list` |
| AC-10 | 2-5・3-6 | `test`: `renderViewer.test.ts::source list`、`style.test.ts::viewer layout`。`manual`: 印の前で改行しないこと |
| AC-11 | 2-5 | `test`: `renderViewer.test.ts::source list` |
| AC-12 | 2-5 | `test`: `renderViewer.test.ts::source list` |
| AC-13 | 2-3・2-5・3-1・3-3 | `test`: `internal/publisher/display_render_test.go::TestNeutralizeArticle`、`viewerTitle.test.ts::viewerTitle`、`viewerApp.test.ts::startViewer: copying and the heading` |
| AC-14 | 3-1 | `test`: `viewerPhase.test.ts::viewerPhase`、`renderViewer.test.ts::renderViewer states` |
| AC-15 | 3-1 | `test`: `viewerTitle.test.ts::viewerTitle` |
| AC-16 | 3-1 | `test`: `renderViewer.test.ts::renderViewer states`、`renderJob.test.ts::job state` |
| AC-17 | 3-1 | `test`: `viewerApp.test.ts::startViewer: copying and the heading`。`manual`: 実際のブラウザでのフォーカス |
| AC-18 | 3-1・3-3 | `test`: `renderViewer.test.ts::status regions`。`manual`: 読み上げ |
| AC-19 | 3-2 | `test`: `popupHtml.test.ts::viewer.html skeleton`、`renderViewer.test.ts::existing-article notice` |
| AC-20 | 3-2 | `test`: `viewerApp.test.ts::startViewer: a dropped record`、`renderViewer.test.ts::status regions` |
| AC-21 | 3-2 | `test`: `viewerApp.test.ts::startViewer: a dropped record` |
| AC-22 | 3-2 | `test`: `viewerApp.test.ts::startViewer: a dropped record` |
| AC-23 | 2-3 | `test`: `internal/publisher/golden_test.go::TestRenderGolden`、`display_render_test.go::TestNeutralizeArticle` |
| AC-24 | 2-3 | `test`: `internal/writer/output_test.go::TestWriteSourceURL`、`internal/publisher/provenance_test.go::TestSourceLine` |
| AC-25 | 2-2 | `test`: `internal/publisher/provenance_test.go::TestSourceLine` |
| AC-26 | 2-2・2-3 | `test`: `internal/publisher/provenance_test.go::TestEscapeInlineValue`、`golden_test.go::TestRenderGolden`（すべての記号を含むテストケース）。`manual`: CommonMark の処理系での描画 |
| AC-27 | 2-2 | `test`: `internal/publisher/provenance_test.go::TestArticleModels`、`TestCreationNote` |
| AC-28 | 2-2 | `test`: `internal/publisher/provenance_test.go::TestCreationNote` |
| AC-29 | 2-2・2-4 | `test`: `internal/publisher/provenance_test.go::TestCreationNote`、`internal/extjob/result_test.go` の、fake を通すテスト |
| AC-30 | 2-1・2-3 | `diff`: PR-2 は差分の読み取りの記録（下の AC-30。比べるパスは `internal/publisher/testdata/golden`）、PR-3 は `_checks/front_matter.sh`（下の「一時スクリプトの記録」）。`test`: `internal/publisher/file_render_test.go::TestFileContentVersion`、`internal/extjob/result_test.go::TestResultCarriesAppVersion`、`display_render_test.go::TestNeutralizeArticle` |
| AC-31 | 2-1・2-3 | `test`: `internal/publisher/file_render_test.go::TestFileContentMatchesFilePublisher`、`cmd/yt2column/output_layout_docs_test.go::TestOutputLayoutDocsContract` |
| AC-32 | 2-3 | `test`: `internal/publisher/display_render_test.go::TestNeutralizeArticle`、`TestNeutralizeArticleURLPathConditions`、`TestNeutralizeArticleKeptAts`、`viewerApp.test.ts::startViewer: copying and the heading` |
| AC-33 | 2-3・2-5 | `test`: `internal/publisher/display_render_test.go::TestNeutralizeArticle`、`renderViewer.test.ts::article redraw` |
| AC-34 | 3-5・3-6 | `test`: `popupHtml.test.ts::viewer.html skeleton`、`style.test.ts::viewer layout`。`manual`: 主従の見え方 |
| AC-35 | 3-5 | `test`: `renderViewer.test.ts::renderActionNotice`、`viewerApp.test.ts::startViewer: copying and the heading` |
| AC-36 | 3-5 | `test`: `viewerApp.test.ts::startViewer: copying and the heading`、`renderViewer.test.ts::article redraw` |
| AC-37 | 1-1 | `test`: `internal/writer/output_test.go::TestCheckChannelName`（動画のタイトルも確かめる） |
| AC-38 | 1-1 | `test`: `internal/extjob/prepare_test.go::TestChannelNameAgreesWithWriter`（動画のタイトルも確かめる）、`internal/writer/prompt_test.go::TestWriteRejectsInvalidTranscript`、`internal/writer/article_test.go::TestArticleCheckPublishable`、`cmd/yt2column/run_test.go::TestRunExecutionPaths`（invalid info.json video title の行） |
| AC-39 | 1-1 | `test`: `internal/writer/output_test.go::TestCheckChannelName`、`internal/writer/article_test.go::TestArticleCheckPublishableOmitsValues` |
| AC-40 | 4-1 | `diff`: 差分の読み取りの記録（下の AC-40。比べるパスは `prompts/` の 6 つのテンプレート） |
| AC-41 | 4-1 | `manual`: PR のレビューで読む（テンプレートの版を定めるコードはなく、版を比べるテストを作れない） |
| AC-42 | 1-2・4-2 | `manual`: PR のレビューで読む。`static`: `make readme-sync-check` |
| AC-43 | 1-2・2-6・3-4 | `manual`: PR のレビューで読む |
| AC-44 | 1-2・2-1・2-3・2-6・4-2 | `manual`: PR のレビューで読む。`test`: `cmd/yt2column/output_layout_docs_test.go::TestOutputLayoutDocsContract`（`cli.md` の例）、`jobCodes.test.ts::job record values match the development guide` |
| AC-45 | 2-5・3-3・3-6 | `test`: `renderViewer.test.ts::source list`、`creationNote.test.ts::creation note`、`style.test.ts::viewer layout` |
| AC-46 | 2-1・2-4 | `test`: `internal/extjob/module_test.go::TestGenerateRejectsShape`、`result_test.go::TestResultWithinLimit`、`TestResultLongestJapaneseBody`、`wasmResult.test.ts::readGenerateResult`、`jobRecord.test.ts::readJobRecord` |
| AC-47 | 2-5・3-3・3-6 | `test`: `style.test.ts::viewer layout`、`renderViewer.test.ts::order and controls`。`manual`: キーボードの操作とフォーカスの表示 |
| AC-48 | 3-6 | `test`: `style.test.ts::colour variables`。`manual`: 明暗のテーマ |
| AC-49 | 2-5・3-1 | `test`: `renderViewer.test.ts::renderViewer states` |
| AC-50 | 3-6 | `test`: `style.test.ts::viewer layout`（宣言があること）。`manual`: 改行の位置と幅 320px |
| AC-51 | 4-3 | `manual`: VoiceOver での確認と #673 への記録。`test`: `popupHtml.test.ts::viewer.html skeleton`（読む順のもとになる要素の順） |

### 差分の記録（AC-30）

PR-2 で `/runplan` が、requirements_process.md の「Diff record form」の形で残りを書く。

Diff record (AC-30):

- Compared paths: `internal/publisher/testdata/golden`

### 差分の記録（AC-40）

PR-6 で `/runplan` が、AC-30 と同じ形で残りを書く。変わるファイルを限る基準なので、ファイルの一覧も書く。

Diff record (AC-40):

- Compared paths: `prompts/review_system.tmpl`, `prompts/review_user.tmpl`, `prompts/shorten_system.tmpl`, `prompts/shorten_user.tmpl`, `prompts/system.tmpl`, `prompts/user.tmpl`

### 一時スクリプトの記録

PR-3 では golden の本文もすべて変わり、差分を読んでフロントマターだけを確かめることが難しいので、スクリプトを使う。

| 項目 | 内容 |
|---|---|
| スクリプト | `_checks/front_matter.sh`（シェル）。merge-base にある golden のそれぞれについて、フロントマターを PR のコミットのものと比べる。AC-30 を確かめる |
| 検査 | フロントマターが同じである。merge-base にある golden が PR のコミットにもある。どちらも、少なくとも 1 つの壊し方で落ちることを確かめる |
| 走らせる時期 | PR-3 を作る前に 1 回、`/runplan` が走らせる |
| 壊したときの記録 | - |
| 実行の記録 | - |

### 手動の確認の記録

人が、1 行目は PR-3 のマージの前に、ほかの行は PR-5 のマージの前に確かめる。ほかの行では、`make ext-build-dev` で作った開発用のビルドを Chrome と Brave で使う。結果は PR の説明に書き、ステップ 4-3 でここに写す。

| 確かめること | AC | Chrome | Brave | 日付 |
|---|---|---|---|---|
| すべての記号を含む golden のファイルの、フロントマターを除いた部分を CommonMark の試用ページで描画し、値が元の文字のままで、リンクが 2 つだけである（PR-3。ブラウザによらないので 1 回） | AC-26 | | | |
| 開発用のビルドで保存したファイルの、フロントマターを除いた部分を CommonMark の試用ページで描画し、出典の行と作成情報の値が元の文字のままで、リンクがその 2 つと本文の自動リンクだけである | AC-26 | | | |
| 主見出しと、日本語の画面の出典が、文節の境目で改行する | AC-50 | | | |
| 幅 320px で、長い語や URL があっても横にはみ出さず、外部リンクの印の前で改行しない | AC-10・AC-50 | | | |
| キーボードだけですべての操作を使え、フォーカスが見え、順が画面の順と同じで、リンクとボタンが 44×44 CSS ピクセル以上である | AC-01・AC-47 | | | |
| 明暗の両方のテーマで文字と印が読め、コピーと保存の主従が分かる | AC-34・AC-48 | | | |
| 生成中から完了と失敗へ移るとき、出典のリンクのフォーカスが残り、状態が 1 回だけ読まれる | AC-17・AC-18 | | | |
| VoiceOver で、出典のラベルと値が対応して読まれる | AC-08 | | | |
| VoiceOver の VO+→ で読み進め、#673 の事象が再現するかどうかを #673 に記録する | AC-51 | | | |

## 8. 完了の条件 (Success Criteria)

-   **機能:** 7 章のすべての検証が通り、手動の確認の記録が埋まっている。
-   **品質:** 各 PR でグリーンゲートと `make deadcode`、拡張を変える PR で `make ext-check` が通る。
-   **セキュリティ:** 設計書 §7.4 のテストが通る。
-   **文書:** AC-41〜AC-44 の文書が、変更後の仕様を述べている。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、0175 の料金表の PR のマージと、評価に使う CLI のビルドを待つ。その後、`/runplan 0174` で PR の順に実装する。
-   PR-3（AC-26）と PR-5 では、マージの前に人が手動の確認を行う。
-   本タスクより後の機能の追加（投稿日の表示、[#879](https://github.com/isseis/yt2column/issues/879)）は、設計書 §9 のとおり別のタスクで扱う。

## 変更履歴

- 2026-12-26 承認（isseis、#1502）
