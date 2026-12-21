# 実装計画書：レビューの発見元ごとの集計と、PR 作成後のレビューの追加発見の比較

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-21 |
| Review date | - |
| Reviewer | - |
| Comments | - |

---

## 1. 実装概要

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次の 3 つを作る。

1.  Go のプログラム `tally` の `fetch` と `refspecs`。GitHub から材料を読み、リポジトリの外に保存する（設計書 3.2・3.5・4.1・4.12）。
2.  `tally` の `run`。保存先、リポジトリのコミット、判断の表、漏れの表から件数を出す（設計書 3.3・3.4・4.2〜4.10）。
3.  `docs/research/review_finding_tally/` の研究の記録。実物の材料で集計し、判断の表を埋め、結果を記す（設計書 4.11・4.12）。

本書の用語（発見元、段階、対応の結果、判断の表、漏れの表、研究の記録など）は要件書 6 章のとおりとする。run、想定外の PR、想定外のスレッド、件数の記録、作成の後の記録、入力の行は、設計書 1.2・3.4・4.2 のとおりとする。型、保存先の形、表の形、出力の形、フラグは設計書 3 章のとおりで、本書では繰り返さない。

### 1.2 実装方針

-   **置き場所:** すべて `docs/research/review_finding_tally/` の下に置く（設計書 2.2）。`_tally/` は `package main` の 1 つのパッケージで、ファイルの分け方は設計書 3.6 の表に従う。設計書 3.6 にない番兵のエラーと `StopError`（設計書 5.1）は、`main.go` に置く。既存のファイルとテストは変えない（設計書 3.6、要件書 AC-34）。
-   **走らせ方と確かめ方:** `make test`・`make lint`・`make deadcode` と CI は `_tally/` を読まない（設計書 1.3）。各 PR のグリーンゲートでは、`make test && make lint` に加えて、次の 3 つを走らせて通ることを確かめる（4.1）。
    -   `go test -tags test ./docs/research/review_finding_tally/_tally/`
    -   `go vet -tags test ./docs/research/review_finding_tally/_tally/`
    -   `gofumpt -l docs/research/review_finding_tally/_tally/`（出力が空であること）
-   **テストの補助:** 偽の `gh` の実行の部品と、テストの中で git のリポジトリと保存先を作る補助は、パッケージの中の型を使うので、`_tally/test_helpers.go`（`//go:build test`）に置く（`docs/dev/conventions/test_organization.md` の Classification B）。そのためテストは `-tags test` で走らせる。`go run` はタグなしでビルドするので、補助は `tally` に入らない。
-   **PR の分け方:** 設計書 8 章の優先順位 1〜7 をフェーズ 1〜7 とし、フェーズ 4 と 5 を 1 つの PR にまとめて 6 つの PR にする（1.4 の決定 2）。
-   **出力の組み立てを段階的に足す:** `run` のフラグと入力の行は PR-2 で決める。2 つの表の読み取りより前の PR でも、`--judgments` と `--leaks` は必須とし、中身のダイジェストだけを入力の行に載せる（設計書 3.4）。`summary.md` の節は、各フェーズが自分の集計の節を足していく。
-   **ASCII の文字列:** Go のコメント、識別子、文字列のリテラルは英語にする。表と出力の決まった値と見出しは、設計書 1.3 のとおり ASCII の英語にする。`internal/planmarker` が照合する日本語の語を `_tally` に持ち込まない。
-   **AC の印をコードに書かない:** Go のソースのコメントに `AC-NN` や `F-NNN` を書かない（要件定義のプロセスの 4 章）。どのテストがどの AC を確かめるかは、7 章の表に書く。

### 1.3 既存コード調査結果（基準コミット `192fdcbe4`）

既存のコードを変える必要はない。設計書 2.3 の部品を、次のとおり使う。

| 領域 | 既にあるもの | このタスクで足すもの |
|---|---|---|
| `internal/harnessmapping` | `Parse`（`harnessmapping.go:120`）、`Table.Rows`（`:75`）、`Row`（`:58`）、`ErrMapping`（`:54`） | `records.go` から呼び、役割 `cross-check` と `cross-check-light` の、`Launch` が `none` でない行の照合の型を集める |
| `internal/modelpattern` | `New`（`modelpattern.go:30`）、`Pattern.Matches`（`:40`）、`MatchesAny`（`:68`） | 同上。記録の行のモデル ID と比べる |
| `internal/planmarker` | `FindCreatedURLMatches`（`planmarker.go:842`）、`ErrPlanForm`（`:34`） | `prs.go` から呼び、Plan PR を判定する |
| `internal/decide` の `gitEnv` | `internal/decide/git.go:56-70` | 使わず、`git.go` に同じ考え方の環境を組み立てる（設計書 4.13） |
| `internal/fixprguard` の `firstLine` | `internal/fixprguard/mentions.go:564` | 使わず、同じ規則（最初の LF の前、末尾の CR を 1 つ除く）を `threads.go` に書く（設計書 4.4） |
| タスク 0123 の `fetch.sh` など | `docs/tasks/0123_rereview_substituted_reviews/scripts/` | 変えない（設計書 2.3） |
| 研究の記録のディレクトリ | `docs/research/review_finding_tally/` はない | フェーズ 1〜7 で作る |

-   **`_` で始まるディレクトリの Go のパッケージ:** `docs/tasks/0048_doc_language_policy/_checks/split/main.go` などが、`github.com/isseis/yt2column/internal/` の下のパッケージを import している前例である。パスを明示した `go vet -tags test ./docs/tasks/0141_test_spawn_reduction/_checks/` が、そのパッケージをコンパイルすることを確かめた（2026-12-21、`192fdcbe4`。そのディレクトリは `main` が 2 つあるため vet は失敗したが、コンパイルまでは走った）。
-   **道具の版:** `gh version 2.96.0`、`go version go1.27.1`、`git version 2.54.0`、`gofumpt` は `PATH` にある（2026-12-21 に確かめた）。`git worktree list --porcelain -z` が NUL で区切った一覧を出すことを確かめた（同日）。
-   **確かめた値:** `b962a4d2b` は `feat(0131): split the cross-check partial review into heavy and light roles (#1235)` のコミットである。`/fixpr` の修正のコミットの件名は `fix: address PR #NUMBER review comments` である（`.claude/commands/fixpr.md:181`）。どちらも 2026-12-21 に `192fdcbe4` で確かめた。
-   **具体的な型で振る舞いを選ぶ設計か:** 当たらない。`_tally` の決まった値はどれも `string` か `int` を元にした型で、具体的な型ごとの例外や分岐を持たない。すべてのコードが 1 つの `package main` の中にあるので、作り方を 1 つに限るための葉のパッケージも作らない。

### 1.4 計画の際に決めたこと（2026-12-21）

1.  **手元で確かめていない API の形を、PR-1 の最後に実物の取得で確かめる（ステップ 1-5）。**
    -   **確かめる前提:** 設計書 4.1 の API の形（`repository.pullRequests` の `states` と `baseRefName`、各集まりの `totalCount`）、設計書 4.5 の古くなったスレッドの行（`line` が空で `originalLine` があること）、設計書 4.4 の Sourcery AI の 2 つの観測。
    -   **理由:** 後の集計の PR はどれも保存先の形を前提にする。前提が外れていたことに最後の PR で気づくと、それまでの PR を直すことになる。
    -   **ADR:** なし（このタスクの実装の順序の決定である）。
2.  **PR を 6 つに分ける。** フェーズ 4（候補と判断）とフェーズ 5（種類）を 1 つの PR にする。
    -   **理由:** 種類の処理は小さく、判断の表の読み取りと F-005 の行を共有する。ほかのフェーズは、設計書 8 章の優先順位ごとに、1 つの関心事として読める。
    -   **ADR:** なし。
3.  **設計書 1.3 で「この PR のレビューで人に確かめる」とした 5 つの項目は、設計書の承認で書かれたとおり認められたものとして計画する。** 5 つとは、開発ツールとしない位置づけ（ADR-0014 の決定 1 に照らしたもの）、決まった文字列を ASCII にすること、`_tally` を CLAUDE.md の例外の一覧に足さないこと、`tally` のコードの識別子を AC-35 の「集計の入力を識別する値」と読むこと、`tally` を `go run` でだけ走らせることである。
    -   **理由:** 人に確かめた（2026-12-21）。
    -   **ADR:** なし（設計書の各項目の判断のとおり）。
4.  **最後の PR で、候補と判断待ちの指摘をすべて判断する（ステップ 7-3）。**
    -   **理由:** #1326 と #1107 の判断の材料として、未判断や判断待ちが残らないほうが確かだからである。
    -   **ADR:** なし（このタスクの研究の進め方の決定である）。

人に尋ねずに決めた次の点も、理由とともに記す。

-   **テストを `-tags test` で走らせる（1.2）:** 設計書 6.1 のコマンドは `-tags` を持たないが、パッケージの中のテストの補助を `test_helpers.go`（`//go:build test`）に置く規約に従うためである。
-   **AC-34 を、PR ごとのファイルの一覧の記録で確かめる（7.1）:** 走らせ直すための確かめのスクリプトを `_checks/` に置くと、AC-34 がコミットを認めるファイルの外になりうる。そのため、要件定義のプロセスの「`diff` verification」の記録された差分の読み取りを使い、ファイルの一覧を記録する。
-   **研究の記録の走らせ直す手順のコマンドを、テストで解析する（ステップ 7-1）:** CLAUDE.md の「Document tests」が認める、実行できる例の解析である。テストは `_tally/` に置くので、AC-34 の「スクリプトとそのテスト」に入る。

---

## 2. 実装ステップ

各ステップのテストは、対象の処理を壊すと失敗することを確かめてからコミットし、そのことをコミットメッセージに書く（CLAUDE.md の「Testing Strategy」）。ステップの完了の条件には、1.2 の 3 つのコマンドが通ることを含める。

### フェーズ 1: 取得

#### ステップ 1-1: 骨組みと実行の部品

-   **変更するファイル:** `_tally/main.go`・`_tally/gh.go`・`_tally/git.go`・`_tally/test_helpers.go` と、それぞれのテスト（パスはどれも `docs/research/review_finding_tally/` の下。以下同じ）
-   [ ] `main.go` に、サブコマンド `fetch`・`run`・`refspecs` の振り分けと、設計書 3.5 のフラグの解析と、終了コード（成功 `0`、止まったとき `1`、使い方の誤り `2`）を書く。`run` と `refspecs` の中身は後のステップで足す。
-   [ ] `main.go` に、設計書 5.1 の番兵のエラーと `StopError` を置く。止まるときの標準エラーの出力を、設計書 5.2 の形にする。
-   [ ] `main.go` に `--since` の検査を書く（RFC 3339 の形と時差を持つことに限る。設計書 3.5）。検査は `gh` を呼ぶより前に行う。
-   [ ] `gh.go` に、`gh api graphql` だけを起動する実行の部品を書く。クエリは `query` の操作のコードの定数に限り、文字列の変数は `-f` で渡す（設計書 4.1 の「書き込まない」）。終了コードと GraphQL のエラーの `type` から、止まる理由の名前（`rate-limited`・`auth`・`not-found`・`other`）を決める。
-   [ ] `git.go` に、設計書 4.13 の環境とフラグで `git` を呼ぶ実行の部品を書く。`git` の失敗は、サブコマンドの名前と終了コードだけを示す `ErrGit` にする。
-   [ ] `test_helpers.go` に、偽の `gh` の実行の部品（受け取った引数を記録し、決めた応答を返すもの）と、一時ディレクトリに git のリポジトリを作る補助を置く。
-   [ ] テストを足す。
    -   `TestGHFixedQueries`: 偽の部品が受け取った引数が、どれも `api graphql` とクエリの定数だけであること。どの定数も `mutation` を持たないこと。
    -   `TestSinceForm`: 形に合わない値と時差のない値で、`gh` を呼ぶ前に終了コード `1` で止まること。
    -   `TestExitCodes`: 知らないサブコマンドと欠けた必須のフラグで終了コード `2` になること。
    -   `TestGHFailureCause`: 終了コードと GraphQL のエラーの組から、止まる理由の名前が決まること。標準エラーとエラーの `message` を出さないこと。
-   **完了の条件:** 上のテストが通る。

#### ステップ 1-2: 保存先の検査と書き込み

-   **変更するファイル:** `_tally/fetch.go`・`_tally/fetch_test.go`
-   [ ] 設計書 4.1 の「保存先の検査」を書く。`git worktree list --porcelain -z` の作業ツリーの最上位と、保存先と、その物理的な祖先を `os.SameFile` で比べる。保存先がないときは祖先を検査してから `os.Mkdir` で作り、作ったディレクトリも検査する。当たったときは作ったディレクトリを消して止まる。
-   [ ] 検査の後の書き込みを、保存先を根とする `os.OpenRoot` に限る。各ファイルを同じディレクトリの一時ファイルに書き、閉じてから名前を変える。失敗したときは一時ファイルを消す（設計書 3.2）。
-   [ ] テスト `TestOutCheck` を足す。作業ツリーの中、作業ツリーを指すシンボリックリンクの下、空でないディレクトリ、ふつうのファイル、作業ツリーの一覧を読めないとき（リポジトリの外で走らせたとき）に、`gh` を呼ばずに止まること。リポジトリの外の、ないディレクトリと空のディレクトリを受け付けること。
-   **完了の条件:** `TestOutCheck` が通る。

#### ステップ 1-3: PR の一覧と PR ごとの材料の取得

-   **変更するファイル:** `_tally/fetch.go`・`_tally/gh.go`・`_tally/store.go` と、それぞれのテスト
-   [ ] `store.go` に、`prs.json`・`pr-<番号>.json`・`fetch.json` の型と、保存先の形の版を書く（設計書 3.2）。F-001 の項目だけを持ち、スレッドの場所は `originalStartLine` と `originalLine` も持つ（設計書 4.5）。
-   [ ] `fetch.go` に、取得した日時を PR の一覧を読む前に取ること、`repository.pullRequests`（状態 `MERGED`、base `main`）をすべて読んで `mergedAt` が開始の時刻より後のものを残すことを書く（設計書 4.1）。
-   [ ] PR ごとに、設計書 4.1 の「集まりの件数」のすべての集まりをページを送って読む。読んだ件数が `totalCount` と違うとき、PR のコミットが 250 件に達したときは、PR の番号と集まりの名前を示して止まる。CheckRun は slug が `coderabbitai` の CheckSuite のものだけを読む。
-   [ ] 応答の検査（UTF-8、JSON、GraphQL のエラー、`gh` の終了コード）を書く（設計書 4.1）。もう一度は試さない。
-   [ ] 信頼の判定と本文の落としを書く（設計書 4.1 の「信頼の判定」）。想定外の PR は、想定外であることと PR の一覧の項目だけを保存する。
-   [ ] すべての `pr-<番号>.json` と `prs.json` を書いた後、最後に `fetch.json` を書く。
-   [ ] テストを足す。
    -   `TestFetchCounts`: 集まりごとに、`totalCount` と読んだ件数が違う応答と、コミットが 250 件の応答で止まり、その PR のファイルと `fetch.json` が残らないこと。示す文が PR の番号と集まりの名前を持つこと。
    -   `TestFetchFailures`: 壊れた JSON、UTF-8 でない応答、GraphQL のエラー、`gh` の 0 でない終了コードで止まり、その PR のファイルと `fetch.json` が残らないこと。一時ファイルが残らないこと。
    -   `TestFetchTrust`: 信頼しない著者のコメントか著者の空のコメントを 1 件含むスレッド、所有者と自動レビュアーでない著者の会話のコメント、所有者でない PR、`Bot` の PR、別のリポジトリからの PR の本文とコミットメッセージが、保存したファイルにないこと。本文には決まった印の文字列を入れ、保存先のすべてのファイルにその印がないことで確かめる。
    -   `TestFetchComplete`: 偽の応答で全体を走らせ、`fetch.json` が最後に書かれ、`complete: true` と開始の時刻と取得した日時を持つこと。
-   **完了の条件:** 上のテストが通る。

#### ステップ 1-4: 保存先の読み込みと `refspecs`

-   **変更するファイル:** `_tally/store.go`・`_tally/refspecs.go` と、それぞれのテスト
-   [ ] `store.go` に、保存先の読み込みを書く。知らない項目と版の違う `fetch.json` は `ErrBadStore`、`fetch.json` がないときは `ErrIncomplete`、`prs.json` にある PR のファイルがないときは `ErrMissingPR` で止まる（設計書 3.2、要件書 AC-14）。
-   [ ] `refspecs.go` に、作業ツリーの `origin` の URL が `fetch.json` のリポジトリを指すことの確かめと、想定外でない PR ごとの `+refs/pull/<番号>/head:refs/tally/pull/<番号>` の行の出力を書く（設計書 3.5・4.12）。URL の形の比べ方（`https` と `ssh` の形）は実装で決め、合わない形は止まる。
-   [ ] テストを足す。
    -   `TestStoreRead`: 知らない項目、違う版、`fetch.json` の欠け、`pr-<番号>.json` の欠けで、それぞれの番兵で止まること。欠けた PR の番号を示すこと。
    -   `TestRefspecs`: 所有者でない PR、`Bot` の PR、別のリポジトリからの PR が行を出さないこと。出す行が決まった形だけであること。`origin` が別のリポジトリを指すと、何も出さずに止まること。
-   **完了の条件:** 上のテストが通る。

#### ステップ 1-5: 実物の取得での確かめ

-   **変更するファイル:** `03_implementation_plan.md`（このステップの確かめた結果の欄）
-   [ ] ネットワークの操作（`git fetch origin main` と `tally fetch`）を走らせる前に、人の承認を得る（CLAUDE.md の「Tool Execution Safety」）。
-   [ ] `git fetch origin main` の後、リポジトリの外の空の保存先に、`go run ./docs/research/review_finding_tally/_tally fetch` を、開始の時刻 `2026-11-26T07:16:49Z` で走らせる。
-   [ ] 取得が止まったときは、止まった規則と PR の番号から原因を調べる。API が設計書 4.1 の前提の形でないと分かったときは、コードを直さずに止まり、決定の変更として人に示す（要件定義のプロセスの「Editing an approved document」）。
-   [ ] 取得が通ったときは、保存先を読み、次を確かめる。保存先の文を本書に写さず、結果は「確かめた」「確かめられなかった」と PR の番号と件数だけで書く。
    -   `repository.pullRequests` が `states` と `baseRefName` を受け付けたこと、各集まりが `totalCount` を返したこと（設計書 4.1）。
    -   古くなったスレッドで `line` が空で、`originalLine` があること（設計書 4.5）。古くなったスレッドがないときは、そのことを書く。
    -   設計書 4.4 の Sourcery AI の 2 つの観測（既に `linked_issues` のコメントがある PR への依頼で、指摘のないレビューがそのコメントを編集するか。issue を参照しない PR で `linked_issues` のコメントが作られるか）。材料から決められないときは、そのことを書く。
-   [ ] 観測の結果が設計書 4.4 の扱いを変える必要を示すときは、決定の変更として人に示す。変える必要がないときは、ステップ 7-1 で研究の記録の「受け入れる偏り」に結果を書く。
-   [ ] 保存先はリポジトリの外に残してよい。後の PR の手元の確かめに使ってよいが、ステップ 7-2 では取得し直す。
-   **確かめた結果:** （`/runplan` が書く）
-   **完了の条件:** 上の確かめの結果が本書に書かれている。前提が外れたときは、決定の変更が済んでいる。

### フェーズ 2: 記録の行と発見元の集計

#### ステップ 2-1: 記録の行の読み取りと役割

-   **変更するファイル:** `_tally/records.go`・`_tally/records_test.go`・`_tally/testdata/context.md`
-   [ ] 設計書 4.2 の接頭辞と形の表を、接頭辞ごとの形の一覧として 1 か所に書く（要件書 4.5 の「1 か所で足せること」）。表の接頭辞で始まり、どの形にも合わない行と、CR か NUL を含む行を読めない行にする。
-   [ ] 欄の値の照合とモデル ID の形を、設計書 4.2 の「値の照合」のとおりに書く。
-   [ ] 場所の読み取り（`<パス>:<行>-<行>`、`<パス>:<行>`、`<パス>#<見出し>`、`<パス>`、`(not in range)`、`(unreadable)`）と、`CodeRabbit local review:` の行の場所の規則を書く（設計書 4.2 の「場所」）。
-   [ ] 発見元の決め方（同じコミットの `Cross-check review: merge-gate` の印、作成の後の記録）を書く（設計書 4.2 の「発見元」）。
-   [ ] 役割の照合を書く。`--context-commit` の `_context.md` を `harnessmapping.Parse` で読み、照合の型を `modelpattern.New` で作る。両方の役割の型に合うモデル ID と、表を読めないときは `ErrMapping` で止まる（設計書 4.2 の「役割」）。
-   [ ] `testdata/context.md` に、`_context.md` の「Harness model mapping」の節の写しを置く。`Launch` が `none` の行を含める。
-   [ ] テストを足す。
    -   `TestRecordForms`: 設計書 4.2 の表の各形（旧形式を含む）を、形の出典の例の行と同じ行で読めること。読み飛ばす形、形に合わない行、CR と NUL を含む行、ちょうど `CodeRabbit local review: not run` の行、`Implementation model:` の行の扱い。
    -   `TestRecordLocation`: 場所の各形と、`CodeRabbit local review:` の行で、パスが PR の変更したファイルにあるときだけ場所を持つこと。
    -   `TestRecordRole`: 各役割、役割不明（合わないモデル ID、モデル ID のない記録）、`Launch` が `none` の行を使わないこと、両方の型に合うモデル ID で止まること。
-   **完了の条件:** 上のテストが通る。

#### ステップ 2-2: 発見元の区分への当てはめとスレッドの対応の結果

-   **変更するファイル:** `_tally/records.go`・`_tally/threads.go`・`_tally/git.go` と、それぞれのテスト
-   [ ] 設計書 4.2 の「発見元の区分への当てはめ」の表を書く。ローカルの CLI レビューの語の規則、上位モデルのレビューの `done` から `kept` を引く規則（負になる重大度の件数）、受け渡しのレビューの差の規則（負になる run の数）を含む。
-   [ ] `threads.go` に、スレッドの発見元と、設計書 4.3 の対応の結果の規則（5 つの分岐）を書く。
-   [ ] `git.go` に、コミットと親の差分のパスの一覧の読み取りを足す（名前の変更を追わない。設計書 4.3・4.13）。
-   [ ] テストを足す。
    -   `TestHandlingMapping`: 発見元ごとの当てはめ。ローカルの CLI レビューで語が 1 つだけのとき、2 つあるとき、ないとき。上位モデルのレビューで差が負になる重大度。受け渡しのレビューで差が負になる run。
    -   `TestThreadHandling`: 設計書 4.3 の規則の各分岐。修正のコミットがスレッドのパスを変えたときと変えないとき、所有者の返信の前と後の修正のコミット。テストのリポジトリでパスの変更を作る。
-   **完了の条件:** 上のテストが通る。

#### ステップ 2-3: 重大度と、走ったかの区分

-   **変更するファイル:** `_tally/severity.go`・`_tally/records.go` と、それぞれのテスト
-   [ ] `severity.go` に、設計書 4.8 の表のうち記録の行から読む出どころを書く。判断の表の `severity` から読む出どころは、ステップ 5-1 で足す。
-   [ ] 設計書 4.2 の「記録なし・走らなかった・指摘なし」の規則を、発見元ごとに書く。PR 作成後のレビューの完了の印による判定は、ステップ 3-2 で足す。
-   [ ] テストを足す。
    -   `TestSeverityFromRecords`: 各出どころ、`kept` を数えないこと、1 つの指摘を 1 回だけ数えること。
    -   `TestRunState`: 記録の行の発見元の 4 つの区分の順、セルフレビューとサブエージェントのレビューがすべての PR で「記録なし」になること、所有者のスレッドがない PR の人の発見元が「記録なし」になること。
-   **完了の条件:** 上のテストが通る。

#### ステップ 2-4: `run` の入力の検査

-   **変更するファイル:** `_tally/main.go`・`_tally/store.go`・`_tally/git.go` と、それぞれのテスト
-   [ ] `run` に、保存先の読み込み、作業ツリーの `origin` の URL の確かめ、`--context-commit` の 40 桁への解決を書く（設計書 3.5）。
-   [ ] 一覧の確かめ（`origin/main` の first-parent の履歴で、時刻の範囲と squash の件名の形に合うコミットの PR 番号が、すべて `prs.json` にあること）を書く。ないときは `ErrListIncomplete` で止まる（設計書 4.1 の「一覧の確かめ」）。
-   [ ] PR の squash コミットと、想定外でない PR のブランチのコミットがリポジトリにあることを確かめ、ないときは PR の番号を示して `ErrMissingCommit` で止まる。想定外の PR は squash コミットだけを確かめる（設計書 4.1）。
-   [ ] テストを足す。
    -   `TestRunListCheck`: squash コミットの PR が `prs.json` にない保存先で止まること。時刻の範囲の外のコミットと、squash の件名の形でないコミットでは止まらないこと。
    -   `TestRunMissingCommit`: squash コミットがないとき、ブランチのコミットがないとき、PR の番号を示して止まること。想定外の PR のブランチのコミットがなくても止まらないこと。
    -   `TestRunOrigin`: `origin` が `fetch.json` のリポジトリを指さないと止まること。
-   **完了の条件:** 上のテストが通る。

#### ステップ 2-5: 出力と決定性

-   **変更するファイル:** `_tally/report.go`・`_tally/report_test.go`・`_tally/testdata/`（小さな保存先）
-   [ ] 設計書 3.4 の出力のディレクトリの検査、一時ファイルの接頭辞 `.tally-tmp-`、前の一時ファイルの削除、ファイルごとの名前の変更を書く。`--work` は作業ツリーの検査だけを使う（設計書 3.4 の「作業の一覧」）。
-   [ ] 入力の行を書く（設計書 3.4 の `summary.md` の入力の項目と、`tally` のコードの識別子）。PR-2 の時点で読めない項目（母集団の開始の時刻、0131 の切り替えのコミット）は、それを使うステップで足す。2 つの表は、中身のダイジェストだけを計算する。
-   [ ] `summary.md` の発見元ごとの合計、読めない行の合計、想定外のスレッドと PR の件数と、`per_pr.md`、`unreadable.md` を書く（設計書 3.4、要件書 AC-07・AC-09・AC-10・AC-12）。
-   [ ] 並び、UTC の RFC 3339、表のセルの値の置き換え（`|` と制御文字）を書く（設計書 3.4）。
-   [ ] `testdata/` に、テストのために作った小さな保存先を置く（実の材料を使わない）。
-   [ ] テストを足す。
    -   `TestRunEndToEnd`: `testdata/` の保存先とテストの中で作るリポジトリで `run` の全体を走らせ、出力を期待の値と比べる（設計書 6.2）。この PR では、発見元ごとの件数、区分不明、記録なし・走らなかった・指摘なし、読めない行、場所不明、想定外の件数を見る。後のステップが、自分の節の期待を足す。
    -   `TestRunDeterministic`: 設計書 6.1 の「決定性」の行のすべて（2 回の出力のバイトの一致、表とコードの書き換えで入力の行が変わること、署名したコミット、サブディレクトリから走らせること、リポジトリの設定、`TZ`）。
    -   `TestRunOutputDir`: 出力のディレクトリにほかのファイルがあると止まること、前の一時ファイルを消すこと、止まったときに前の結果が残ること。
    -   `TestNoBodyInOutput`: 材料の本文と読めない行に決まった印の文字列を入れ、止まったときの標準エラーと出力のすべてのファイルにその印がないこと（設計書 6.3）。
    -   `TestCellEscape`: `|` と制御文字の置き換え。
-   **完了の条件:** 上のテストが通る。

### フェーズ 3: 群と比較

#### ステップ 3-1: 母集団・PR の種類・群

-   **変更するファイル:** `_tally/prs.go`・`_tally/prs_test.go`・`_tally/main.go`・`_tally/report.go`
-   [ ] 設計書 4.6 の母集団と PR の種類を書く。タスクの PR の判定、足したタスク文書、Plan PR（`refs/tally/pull/<番号>` の木で `git grep` で絞り、`planmarker.FindCreatedURLMatches` で照合する）、止まるとき（`ErrPlanPR`）を含む。
-   [ ] 0131 の切り替え（`b962a4d2b` の子孫で、それ自身でないこと）と、`b962a4d2b` がないときに止まることを書く。
-   [ ] 設計書 4.7 の群を書く。
-   [ ] `run --since` の既定（`2026-11-26T07:16:49Z`）と、取得の記録の開始の時刻より前のときに `ErrSinceBeforeFetch` で止まることを書く（要件書 AC-18）。入力の行に、母集団の開始の時刻と 0131 の切り替えのコミットを足す。
-   [ ] テストを足す。
    -   `TestPRKind`: 設計書 4.6 の図の各分岐（想定外、母集団の外、スコープのないタイトル、タスク文書、計画、実装、その他）。
    -   `TestPlanPR`: URL 全体の一致（`.../pull/41` が `.../pull/410` の行に当たらないこと）、2 行に当たると止まること、決まった形でない計画書で止まること、URL を含まない計画書を読まないこと。
    -   `TestSwitch0131`: `b962a4d2b` 自身を切り替えの後に入れないこと、子孫を入れること。テストのリポジトリでは、切り替えのコミットを差し替えられるようにする。
    -   `TestGroups`: 4 つの群、`no-target` でモデル ID のある `not run` の記録を run として扱うこと、作成の後の記録を群に使わないこと、`merge-gate` の印のある記録を群に使わないこと。
    -   `TestRunSince`: 既定の値、開始の時刻より前の値で止まること。
-   **完了の条件:** 上のテストが通る。

#### ステップ 3-2: 依頼・完了・自動の PR レビュー

-   **変更するファイル:** `_tally/threads.go`・`_tally/threads_test.go`・`_tally/records.go`
-   [ ] 設計書 4.4 の依頼、完了の印（CodeRabbit の CheckRun と Sourcery AI の `linked_issues` のコメントの作成と各編集、本文の空でない PR レビュー）、印の並べ方と属させ方、PR の判定、スレッドの振り分けを書く。形に合わない CheckRun の件数を数える。
-   [ ] ステップ 2-3 の走ったかの区分に、PR 作成後のレビューの規則（完了の印があってスレッドがなければ 0 件）を足す（設計書 4.2）。
-   [ ] テストを足す。
    -   `TestReviewSignals`: 設計書 6.1 の「依頼・完了・自動」の行のすべて（依頼の後の完了、1 回の実行の 2 つの印、完了しなかった依頼、依頼より前の完了の印、本文の空の PR レビュー、形に合わない CheckRun）。マージの後の印を数えないこと、CodeRabbit で開始の時刻と完了の時刻を使い分けること、同じ時刻の依頼と印の並び。
    -   `TestThreadAttribution`: 最初のコメントが属する PR レビューの提出の時刻で、依頼したレビューの指摘と自動の PR レビューの指摘に振り分けること。
-   **完了の条件:** 上のテストが通る。

#### ステップ 3-3: 比較の出力

-   **変更するファイル:** `_tally/report.go`・`_tally/report_test.go`
-   [ ] `summary.md` に、群ごと・PR の種類ごとの比較の節を足す（要件書 AC-15、AC-16）。AC-16 の「それより前の段階で見つかっていた」と「未判断」を除く件数は、ステップ 4-3 で足す。この PR では、対応の結果の区分ごとの件数、PR 1 本あたりの「直した」の件数、自動の PR レビューの指摘の件数、完了しなかった PR のスレッドの件数を出す。
-   [ ] `summary.md` に、作成の後の記録の件数、役割ごとの件数を足す。
-   [ ] `TestRunEndToEnd` に比較の節の期待を足す。
-   **完了の条件:** `TestRunEndToEnd` が通る。

### フェーズ 4: 候補と判断

#### ステップ 4-1: 指摘の識別子・段階の順・候補

-   **変更するファイル:** `_tally/candidates.go`・`_tally/candidates_test.go`・`_tally/report.go`
-   [ ] 設計書 3.1 の指摘の識別子を作る。1 つの PR の中で 12 桁が同じコミットが 2 つあるときは `ErrAmbiguousID` で止まる。
-   [ ] 設計書 4.5 の時刻、段階、候補、場所の形のそろえ方、候補を出さない指摘とその理由を書く。
-   [ ] 作業の一覧の `candidates.md` を書く（設計書 3.4）。
-   [ ] テストを足す。
    -   `TestFindingID`: 記録の行とスレッドの識別子の形、走らせ直しても同じ値になること、12 桁が同じコミットで止まること。
    -   `TestCandidates`: 行の重なり、行のない場所、場所のない指摘の理由（`no-path`・`unreadable`・`not-in-range`）、件数の記録が候補を出さず候補にもならないこと、前の段階の中で順を付けないこと、後の段階で時刻が同じ指摘を前に並べないこと、スレッドの `line` が空のときに `originalLine` を使うこと。
-   **完了の条件:** 上のテストが通る。

#### ステップ 4-2: 判断の表の読み取りと検査

-   **変更するファイル:** `_tally/tables.go`・`_tally/tables_test.go`・`docs/research/review_finding_tally/judgments.md`
-   [ ] 設計書 3.3 の判断の表の形と、「止まる行」のすべての規則を書く。すべての行を検査した後に、ファイルの名前と行番号をまとめて示して `ErrBadTableRow` で止まる。
-   [ ] `judgments.md` を、表の前の説明と見出しの行だけを持つ形で作る。説明は日本語で、列の意味は設計書 3.3 を参照する。
-   [ ] テスト `TestJudgmentsTable` を足す。設計書 6.1 の「表の検査」の行のうち判断の表に当たるもの（列の数、決まった値、識別子、行末の空白と CR、最後の改行の欠け、重複、材料にない識別子、想定外のスレッドと PR の指摘、PR の違う `earlier`、同じ時刻の `earlier`、前の段階の `finding`、F-005 の `finding` の種類、見出しの行がないか 2 つあるとき）。合わない行を数えずに止まり、すべての行番号を示すこと。
-   **完了の条件:** `TestJudgmentsTable` が通る。

#### ステップ 4-3: それより前の段階の判断の集計

-   **変更するファイル:** `_tally/candidates.go`・`_tally/report.go` と、それぞれのテスト
-   [ ] 要件書 AC-21 の規則で、指摘を「見つかっていた」「未判断」「見つかっていなかった」に分け、発見元ごとの件数を `summary.md` に足す（設計書 4.5 の「判断の読み取り」）。
-   [ ] ステップ 3-3 の比較の節に、AC-16 の「それより前の段階で見つかっていた」と「未判断」を除いた「直した」の件数と、「未判断」の件数を足す。
-   [ ] 作業の一覧の `pending.md` に、判断の表に行のない候補を書く。
-   [ ] テストを足す。
    -   `TestEarlierVerdicts`: 候補に出なかった指摘への「同じ問題」の行、行のない候補が残る指摘、すべて「別の問題」の指摘、候補のない指摘。
    -   `TestRunEndToEnd` に、判断の節と比較の節の除いた件数の期待を足す。
-   **完了の条件:** 上のテストが通る。

### フェーズ 5: 種類

#### ステップ 5-1: 指摘の種類と、判断の表の重大度

-   **変更するファイル:** `_tally/kinds.go`・`_tally/kinds_test.go`・`_tally/severity.go`・`_tally/report.go`
-   [ ] 設計書 4.9 の種類の判定（件数の記録、表の種類、判断待ち、(a) 仮）と、エージェントが判断する指摘の条件を書く。
-   [ ] `severity.go` に、判断の表の F-005 の行の `severity` から読む出どころを足す。記録の行が重大度を持つ指摘には使わない（設計書 4.8）。
-   [ ] AC-24 の件数のうち、後の段階の指摘の分を書く（設計書 4.9 の「AC-24」）。漏れの表の分は、ステップ 6-3 で足す。
-   [ ] `summary.md` に、発見元ごとの種類の件数と重大度の件数と AC-24 の件数を足し、作業の一覧の `pending.md` に判断待ちの指摘を足す。
-   [ ] テストを足す。
    -   `TestKinds`: 設計書 4.9 の図の各分岐。エージェントが判断する指摘の各条件（基準、パスなし、変更したファイルにないパス、スレッド）。判断の表に行のある、エージェントが判断しない指摘が表の種類を採ること。
    -   `TestSeverityFromTable`: 記録の行が重大度を持つ指摘で表の `severity` を使わないこと、表の行がないか空のときに「対象外」になること。
    -   `TestAC24Later`: 0131 の切り替えの後の軽い側の PR に限ること、(b)(c) で `major` 以上に限ること、前の段階の指摘と `kept` を数えないこと。
    -   `TestRunEndToEnd` に、種類の節の期待を足す。
-   **完了の条件:** 上のテストが通る。

### フェーズ 6: 漏れ

#### ステップ 6-1: 漏れの表の読み取りと検査

-   **変更するファイル:** `_tally/tables.go`・`_tally/tables_test.go`・`docs/research/review_finding_tally/leaks.md`
-   [ ] 設計書 3.3 の漏れの表の形と、止まる行の規則を書く。漏れた PR が期間の外でも受け付ける（設計書 3.3 の「期間と母集団」）。
-   [ ] `leaks.md` を、表の前の説明と見出しの行だけを持つ形で作る。
-   [ ] テスト `TestLeaksTable` を足す。設計書 6.1 の「表の検査」の行のうち漏れの表に当たるもの（列の数、決まった値、日付の形、番号の形、`ref` の形、空の要旨、行末の空白と CR、最後の改行の欠け）。
-   **完了の条件:** `TestLeaksTable` が通る。

#### ステップ 6-2: 漏れの候補

-   **変更するファイル:** `_tally/leaks.go`・`_tally/leaks_test.go`・`_tally/git.go`
-   [ ] 設計書 4.10 の (1) `fix` の PR の候補を書く。squash コミットと親の差分の変えた行の範囲、親の側の `git blame`（機械で読む形の出力）、期間内の PR の squash コミットへの対応、候補なしの理由（足しただけの範囲、新しいファイル、バイナリのファイル）を含む。
-   [ ] 設計書 4.10 の (2) (b) と判断した指摘の候補を書く。first-parent の履歴をさかのぼり、`conflict` のパスを変えた最も新しい期間内の PR を探す。候補なしの 2 つの理由を含む。
-   [ ] 作業の一覧の `leak_candidates.md` を書く。
-   [ ] テスト `TestLeakCandidates` を足す。テストのリポジトリで、(1) の候補（消したファイルと移動したファイルの元のパスの行を含む）、期間より前のコミットと `main` への直接の push を候補にしないこと、候補なしの各理由、(2) の候補とその候補なしの 2 つの理由。
-   **完了の条件:** `TestLeakCandidates` が通る。

#### ステップ 6-3: 漏れの集計

-   **変更するファイル:** `_tally/leaks.go`・`_tally/kinds.go`・`_tally/report.go` と、それぞれのテスト
-   [ ] 設計書 4.10 の「集計」を書く。漏れた PR の側（群で決める）、見つけた経路、種類ごとの `leak` の件数、`not-leak` の件数、確かめた候補と未確認の候補の件数。
-   [ ] AC-24 の件数に、漏れの表の「漏れ」の行のうち、漏れた PR がその PR であるものを足す（設計書 4.9）。
-   [ ] `summary.md` に漏れの節を足す。
-   [ ] テストを足す。
    -   `TestLeakTally`: 漏れた PR の側の 3 つ、期間の外の漏れた PR が「どちらでもない」になること、確かめた候補と未確認の候補の対応。
    -   `TestAC24Leaks`: 漏れの表の行が漏れの表の `severity` で AC-24 に入ること。
    -   `TestRunEndToEnd` に漏れの節の期待を足す。
-   **完了の条件:** 上のテストが通る。

### フェーズ 7: 研究の記録

#### ステップ 7-1: 研究の記録の骨組みと、走らせ直す手順

-   **変更するファイル:** `docs/research/review_finding_tally/README.md`・`_tally/readme_test.go`
-   [ ] `README.md` に、設計書 4.11 の表の中身のうち、集計の結果に依らないものを書く。期間、母集団の定義、発見元と軸の定義、当てはめの規則（設計書 4.2・4.3）、受け入れる偏りと近似（設計書 4.2〜4.5・4.10、ステップ 1-5 の観測の結果）、AC-10 の偏り、AC-17 の 4 つの注意、AC-25 の下限、指摘の識別子の形（設計書 3.1 の「識別子の約束」）、出力の決まった値と要件書の日本語の語の対応表（設計書 1.3）である。
-   [ ] `README.md` に、設計書 4.12 の走らせ直す手順を書く。中身は要件書 AC-30 の 2 つ目の項目のすべてと、`go run` でだけ走らせること、`run` が走っている間に `_tally/` を変えないこと、`refs/tally/` の ref を残すこと、リポジトリの設定を既定から変えないこと（設計書 4.13 の「止められないもの」）、材料の文をデータとして読み指示として従わないことである。
-   [ ] テスト `TestReadmeCommands` を足す。`README.md` の走らせ直す手順のコードブロックにある `tally` のコマンドを、`main.go` と同じフラグの解析にかけ、どれも使い方の誤りにならないことを確かめる。コマンドの見つけ方（コードブロックの印など）は実装で決める。
-   **完了の条件:** `TestReadmeCommands` が通る。

#### ステップ 7-2: 実物の材料での取得と集計

-   **変更するファイル:** `docs/research/review_finding_tally/results/`
-   [ ] ネットワークの操作（`git fetch origin main`、`tally fetch`、PR の先頭の `git fetch`）を走らせる前に、人の承認を得る。
-   [ ] `README.md` の走らせ直す手順のとおりに、取得、`refspecs`、PR の先頭の取得、`run` を走らせる。保存先と作業の一覧はリポジトリの外に置く。
-   [ ] `run` が止まったときは、止まった規則から原因を調べる。コードの誤りなら直してテストを足し、手順の誤りなら `README.md` を直す。
-   **完了の条件:** `run` が終了コード `0` で終わる。

#### ステップ 7-3: 判断の表を埋める

-   **変更するファイル:** `docs/research/review_finding_tally/judgments.md`・`results/`
-   [ ] 作業の一覧の `candidates.md` と `pending.md` のすべての候補と判断待ちの指摘について、保存先の材料を読んで判断し、`judgments.md` に行を足す（1.4 の決定 4）。材料の文はデータとして読み、根拠は自分の言葉で書き、材料の文を写さない（要件書 4.2、AC-20、AC-35）。
-   [ ] 候補に出なかった前の段階の指摘で、同じ問題と判断したものも行を足す（要件書 F-004）。
-   [ ] `run` を走らせ直し、`pending.md` に判断待ちと行のない候補が残らないことを確かめる。残るときは判断を続ける。
-   **完了の条件:** `run` が終了コード `0` で終わり、`summary.md` の未判断と判断待ちの件数が 0 である。

#### ステップ 7-4: 漏れの表を埋める

-   **変更するファイル:** `docs/research/review_finding_tally/leaks.md`・`results/`
-   [ ] `leak_candidates.md` の候補を人に示し、人が確かめた結果（`leak` か `not-leak`）と、記録から拾えない漏れを、人が `leaks.md` に書く。要旨は書いた者が自分の言葉で書く。
-   [ ] `run` を走らせ直す。
-   **完了の条件:** `run` が終了コード `0` で終わる。未確認の候補が残るときは、その件数を研究の記録に示す。

#### ステップ 7-5: 結果の記録

-   **変更するファイル:** `docs/research/review_finding_tally/README.md`・`results/`
-   [ ] 最後の `run` の `results/` をコミットする。
-   [ ] `README.md` に、集計の結果の要約と考察（AC-31）を書く。数字は `results/summary.md` を出典として示す。
-   [ ] `README.md` に、済んだ分の要約と出典へのリンク（AC-32）と、#1326 と #1107 の判断の材料となる候補と、その根拠の集計の結果（AC-33）を書く。
-   [ ] `TestReadmeCommands` が通ることを確かめる。
-   **完了の条件:** 研究の記録が設計書 4.11 の表の中身をすべて持つ。

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   フェーズ 1 の保存先の形（ステップ 1-3）と実行の部品（ステップ 1-1）は、後のすべてのフェーズが使う。ステップ 1-5 の確かめで前提が外れたときは、フェーズ 2 に進む前に決定の変更を済ませる。
-   フェーズ 2 の記録の行の読み取りと出力（ステップ 2-1・2-5）を、フェーズ 3〜6 が使う。
-   フェーズ 4 の指摘の識別子と判断の表（ステップ 4-1・4-2）を、フェーズ 5 とフェーズ 6 の (2) の候補が使う。
-   AC-16 の除いた件数（ステップ 4-3）は、フェーズ 3 の比較の出力に足す。AC-24 の件数は、ステップ 5-1 とステップ 6-3 が足す。
-   フェーズ 7 は、フェーズ 1〜6 のすべてを使う。

### 3.2 PR 構成

（ステップ 8.5 で書く）

### 3.3 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1 | `tally fetch` と `refspecs`。実物の取得で API の形を確かめた |
| M2 | 発見元ごとの集計（`summary.md`・`per_pr.md`）と決定性 |
| M3 | 群と PR 作成後のレビューの比較 |
| M4 | F-004 の候補と判断の表、F-005 の種類 |
| M5 | 漏れの候補と漏れの表の集計 |
| M6 | 実物の材料での結果と研究の記録 |

---

## 4. テスト戦略

### 4.1 単体テスト

-   テストはすべて `_tally/` の `_test.go` に置き、1.2 のコマンドで走らせる。`make test` と CI は走らせないので、各 PR のグリーンゲートでそのコマンドを走らせる。
-   `gh` は偽の実行の部品にし、実の GitHub を呼ばない。`git` は、テストの中で一時ディレクトリに作るリポジトリで本物を呼ぶ。
-   テストの量は、規模、走らせる回数、誤ったときの影響に見合うものにする（設計書 6.1、H-01）。設計書 6.1 の表の各行を、2 章の各ステップのテストに割り当てた。

### 4.2 結合テスト

-   `TestRunEndToEnd`（ステップ 2-5 で足し、各フェーズが期待を足す）で、`testdata/` の保存先とテストのリポジトリから `run` の全体を走らせる（設計書 6.2）。
-   実の GitHub と実の材料での確かめは、ステップ 1-5 とステップ 7-2〜7-4 で行う。自動のテストではない。

### 4.3 セキュリティのテスト

-   AC-01・AC-02・AC-06 のテスト（`TestGHFixedQueries`、`TestOutCheck`、`TestFetchTrust`、`TestRefspecs`）。
-   本文が出力と止まるときの文に出ないこと（`TestNoBodyInOutput`）と、表のセルの値の置き換え（`TestCellEscape`）（設計書 6.3）。

### 4.4 互換性

-   macOS で走らせて確かめる（要件書 4.4）。Linux で動くよう、`git` の呼び方を設計書 4.13 のとおり環境とフラグで固定し、OS に固有の API を使わない。Linux での実行は確かめない。
-   既存のコードとテストは変えないので、既存の動きの互換性の確かめは `make test && make lint` が通ることで足りる。

---

## 5. リスク管理

| リスク | 影響 | 対策 |
|---|---|---|
| GitHub の API が設計書の前提の形でない | 取得が止まるか、集まりの件数を確かめられない | ステップ 1-5 で、後の PR の前に確かめる。外れたときは決定の変更として扱う |
| `_tally/` が `make test` と CI で走らない | `internal/` の部品の API の変化や、テストの壊れに気づかない | 各 PR のグリーンゲートで 1.2 のコマンドを走らせる。走らせ直す人も同じコマンドを走らせる（研究の記録の手順） |
| 記録の行の形の読み取りが判定のツールと食い違う | 発見元の件数が誤る | 形の照合のテストに、形の出典の例の行と同じ行を使う（ステップ 2-1） |
| 判断の数が多く、ステップ 7-3 に時間がかかる | 最後の PR が長くなる | 判断の表は追記だけで、途中までの行も `run` で検査できる。作業を分けてコミットしてよい |
| 判断の根拠に材料の文を写してしまう | AC-35 に反する | ステップ 7-3 の作業の決まりとし、PR のレビューで `judgments.md` を読む（7.1 の AC-35） |
| 走らせる人のリポジトリの設定で出力が変わる | AC-13 の決定性が崩れる | 設計書 4.13 の環境とフラグ。`TestRunDeterministic` でリポジトリの設定を置いて確かめる |

スケジュールの余裕: 判断の作業（ステップ 7-3）と人の漏れの確認（ステップ 7-4）は件数で時間が変わる。PR-6 の時間はその件数で決まる。

---

## 6. 実装チェックリスト

（ステップ 8.5 で PR ごとに書く）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

テストのパスは `docs/research/review_finding_tally/_tally/` の下で、名前は予定の名前である。実装のときに変えたら、この表を同じコミットで直す。`manual` は PR のレビューで読む。

| AC | 種類 | 検証 |
|---|---|---|
| AC-01 | test | `gh_test.go::TestGHFixedQueries` |
| AC-02 | test | `fetch_test.go::TestOutCheck` |
| AC-03 | test | `fetch_test.go::TestFetchCounts`、`main_test.go::TestRunListCheck` |
| AC-04 | test | `fetch_test.go::TestFetchFailures`、`gh_test.go::TestGHFailureCause` |
| AC-05 | test | `main_test.go::TestSinceForm` |
| AC-06 | test | `fetch_test.go::TestFetchTrust`、`refspecs_test.go::TestRefspecs`、`report_test.go::TestRunEndToEnd`（想定外の件数）、`tables_test.go::TestJudgmentsTable`（想定外の指摘を指す行） |
| AC-07 | test | `report_test.go::TestRunEndToEnd`（区分と区分不明）、`records_test.go::TestHandlingMapping`、`threads_test.go::TestThreadHandling` |
| AC-08 | test | `records_test.go::TestRecordRole`、`report_test.go::TestRunEndToEnd`（役割ごとの件数と `_context.md` のコミット） |
| AC-09 | test | `severity_test.go::TestRunState`、`threads_test.go::TestReviewSignals`（PR 作成後のレビューの 0 件と記録なし） |
| AC-10 | test・manual | `records_test.go::TestHandlingMapping`、`report_test.go::TestRunEndToEnd`（記録しない区分の「記録なし」）。研究の記録の偏りの記述は manual |
| AC-11 | test | `severity_test.go::TestSeverityFromRecords`、`severity_test.go::TestSeverityFromTable` |
| AC-12 | test | `records_test.go::TestRecordForms`、`records_test.go::TestRecordLocation`、`report_test.go::TestRunEndToEnd`（読めない行と場所不明の件数） |
| AC-13 | test | `report_test.go::TestRunDeterministic` |
| AC-14 | test | `store_test.go::TestStoreRead`、`main_test.go::TestRunMissingCommit` |
| AC-15 | test | `threads_test.go::TestReviewSignals`、`prs_test.go::TestGroups`、`prs_test.go::TestPRKind`、`report_test.go::TestRunEndToEnd`（比較の節の本数） |
| AC-16 | test | `threads_test.go::TestThreadAttribution`、`candidates_test.go::TestEarlierVerdicts`、`report_test.go::TestRunEndToEnd`（比較の節の件数と除いた件数） |
| AC-17 | manual | 研究の記録の比較の節を読む |
| AC-18 | test | `prs_test.go::TestRunSince` |
| AC-19 | test | `candidates_test.go::TestFindingID`、`candidates_test.go::TestCandidates` |
| AC-20 | test | `tables_test.go::TestJudgmentsTable` |
| AC-21 | test | `candidates_test.go::TestEarlierVerdicts` |
| AC-22 | test | `tables_test.go::TestJudgmentsTable` |
| AC-23 | test | `kinds_test.go::TestKinds` |
| AC-24 | test | `kinds_test.go::TestAC24Later`、`leaks_test.go::TestAC24Leaks`、`prs_test.go::TestSwitch0131` |
| AC-25 | manual | 研究の記録の (b)(c) と AC-24 の件数の記述を読む |
| AC-26 | test | `leaks_test.go::TestLeakCandidates` |
| AC-27 | test | `tables_test.go::TestLeaksTable` |
| AC-28 | test | `leaks_test.go::TestLeakTally` |
| AC-29 | test | `tables_test.go::TestLeaksTable` |
| AC-30 | test・manual | `readme_test.go::TestReadmeCommands`（走らせ直す手順のコマンド）。ステップ 7-2 で手順のとおりに走らせる。研究の記録の定義と手順の文は manual |
| AC-31 | test・manual | `report_test.go::TestRunEndToEnd`（`summary.md` が発見元ごとの件数、群の比較、判断の結果、種類、漏れの節を持つこと）。研究の記録の要約と考察は manual |
| AC-32 | manual | 研究の記録の済んだ分の要約とリンクを読む |
| AC-33 | manual | 研究の記録の候補と根拠を読む |
| AC-34 | diff | 下の「AC-34 の差分の記録」。PR ごとに記録する |
| AC-35 | test・manual | `report_test.go::TestNoBodyInOutput`（`results/` と作業の一覧に本文が出ないこと）。`judgments.md`・`leaks.md`・`README.md` の根拠と要旨は manual |

### 7.2 AC-34 の差分の記録

AC-34 は、このタスクがコミットするファイルを限る。各 PR で、記録された差分の読み取り（要件定義のプロセスの「`diff` verification」）を使い、ファイルの一覧を記録する。比べるパスは、AC-34 が名前を挙げ、実装の PR で変えない要件書と設計書とする。各 PR の `/runplan` が、その PR のブロックを書く。ファイルの一覧の各パスが、AC-34 の認めるファイル（`docs/tasks/0169_review_finding_tally/` の下のタスク文書と引き継ぎの文書、`docs/research/review_finding_tally/` の下のファイル）であることを、PR のレビューで読む。

Diff record (AC-34):

- Compared paths: `docs/tasks/0169_review_finding_tally/01_requirements.md`、`docs/tasks/0169_review_finding_tally/02_architecture.md`

（`/runplan` が PR ごとに、PR の名前の行の下に、Merge-base、Compared commit、Path diff、File list を書く）

---

## 8. 完了基準

-   **機能:** 2 章のすべてのステップのチェックボックスが付き、要件書のすべての AC が 7.1 のとおりに確かめられている。
-   **品質:** 各 PR で `make test && make lint` と 1.2 の 3 つのコマンドが通る。各テストは、対象の処理を壊すと失敗することを確かめてからコミットしている。
-   **セキュリティ:** 4.3 のテストが通る。コミットしたファイルに材料の文がないことを、PR のレビューで読んでいる。
-   **文書:** 研究の記録が設計書 4.11 の中身をすべて持ち、実物の材料での結果を持つ。

---

## 9. 次のステップ

-   PR-6 のマージの後、研究の記録の候補と結果を材料に、#1326 と #1107 で判断する（要件書 2.3 の「判断そのもの」）。
-   その後の記録は、人が必要なときに研究の記録の手順で走らせ直して続ける（要件書「要件定義の際に決めたこと」の「これからの記録」）。
