# 実装計画書：fixprguard の応答の上限をテストから小さくできるようにし、上限を確かめるテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-16 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、`internal/fixprguard` の応答の上限を `GitHub` の非公開のフィールドに持たせる。そのうえで、要件 §1 の 9 つのテスト関数の上限の境界を、テストのビルドにだけある小さい上限（256 KiB）で確かめるように変える。本番の上限の大きさ（16 MiB）で確かめるのは、代表のテスト 1 つだけにする。変更の前後で、テストのバイナリの最大常駐サイズと実時間を測って記録する。

### 1.2 実装方針

- 設計 §8 の順に進める。本番のコードの変更（フェーズ 1）だけで今のテストが通ることを、テストを変える前に確かめる。
- 設計の内容（フィールド・構築関数・関数の形・補助の受け入れる値・テストの小さい上限の値）は、設計 §3 を参照し、ここでは繰り返さない。
- 既存の補助（`newTestGitHub`、`runReviewStateStepsFor`、`runMentionsOn` など）の形は変えない。小さい上限を設定する補助を別に足す。`newTestGitHub` だけでも、テストのファイルの 80 か所以上から呼ばれている。形を変えると、要件 AC-07 の範囲（9 つのテスト関数とその表・補助）の外の差分が増えるためである。
- 加えたテストと変えたテストは、対象の振る舞いを壊すと失敗することを確かめ、そのことをコミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。一時スクリプトの壊し確認は、§7.2 の記録に書く。

### 1.3 計画の際に決めたこと（2026-12-16）

**人に問うて決めたこと:** 次の 3 つは、人が推奨のとおりに選んだ。

- **PR の分け方:** 1 つの PR にする（§3.2）。
  - 理由: 本番のコードの差分は数十行（12 か所の比べる相手、5 つの関数の引数、フィールド 1 つ、コメント 3 か所）であり、テストの差分も 9 つのテスト関数の境界の行に限られる。1 つにすれば、差分の範囲のスクリプト（AC-06・AC-07）を 1 回走らせれば足り、計測の「後」もその PR の head になる。
  - 採らなかった案: 本番のコードと補助（PR-1）、テストの変更と計測（PR-2）の 2 つに分ける案。レビューの単位は小さくなるが、差分のスクリプトを PR ごとに走らせる必要があり、PR-1 だけではメモリの効果が出ない。
  - ADR: なし（このタスクの PR の分け方であり、ほかのタスクを縛らない）。
- **AC-03・AC-04・AC-05 の静的な確かめの置き場所:** 本番のコードについて確かめることは、常設のガードのテストにする（ステップ 1-4）。テストのコードについて確かめること（`setResponseCap` を呼ぶ箇所、`responseCap` に値を入れる箇所）と AC-09 は、一時スクリプトにする（ステップ 4-2）。
  - 理由: 設計 §9 は、今後足す読み取りも `g.responseCap`（受け手のない関数なら引数）と比べるとしている。本番の側の不変条件（`maxResponseBytes` を参照するのは構築関数だけ、`responseCap` に値を入れるのは構築関数だけ、受け手のない関数には `GitHub` の上限だけを渡す）は、マージの後も守る価値がある。`internal/fixprguard/construction_test.go:300` の `TestRestrictedTypesBuiltByConstructors` に、同じく本番のファイルを AST で調べる仕組みがある。一方、テストの側の制限と 16 MiB の入力の検索は、本タスクの変更に固有の確かめである。
  - 採らなかった案: すべてを一時スクリプトにする案。安く済むが、マージの後は守られない。
  - ADR: なし（1 つのパッケージのテストの中で閉じる）。
- **境界の行だけに小さい上限を指定する形:** キーで書く構造体の表と、入力の型（`rsInput`・`msInput` など）を使う表では、行が宣言するフィールドで指定する。行の名前で選ぶのは、表が map か、位置で書く構造体の行のときだけにする（§2 のステップ 3-2 の表）。
  - 理由: 宣言のフィールドなら、名前の書き間違いで黙って 16 MiB で走ることがない。位置で書く行にフィールドを足すと、表の全行を書き換えることになり、AC-07 の差分が膨らむ。`TestReadBaseHead` はすでに行の名前で分岐している（`internal/fixprguard/pr_state_test.go:126`）。
  - 採らなかった案: すべての表で行の名前の集合から選ぶ案。形はそろうが、名前の書き間違いを型で防げない。
  - ADR: なし。

**本書の中で決めたこと:** 次は、設計と今のコードから 1 つに定まるか、影響がこのタスクの中で閉じるので、人に問わずに決めた。どれも ADR の対象でない。

- **`setResponseCap` と `testResponseCap` の置き場所:** 今の `internal/fixprguard/test_helpers.go` に置く。理由: `GitHub` を作る補助 `newTestGitHub`（`internal/fixprguard/test_helpers.go:245`）が同じファイルにある。新しいファイルにする理由もない。
- **AC-02 と AC-08 のテストの置き場所:** どちらも `internal/fixprguard/threads_test.go` に置く。理由: どちらも `List` の応答の長さで振る舞いを確かめ、`TestResponseSizeCap`（`internal/fixprguard/threads_test.go:147`）と同じ入力の作り方を使う。設計 §2.3 の表に挙がったファイルである。
- **常設のガードの置き場所:** `internal/fixprguard/construction_test.go` に置く。設計 §2.3 の表にないファイルだが、設計はガードの置き場所を決めておらず、§7.4 は静的な確かめとだけ書いている。差分の範囲のスクリプト（ステップ 4-1）は、このファイルも許す。
- **小さい上限の補助と単一の値:** 小さい上限を設定する補助は、値を引数で受けず、いつも `testResponseCap` を設定する。行ごとの違いは、宣言のフィールドの真偽値か、行の名前で選ぶ。理由: 設計 §3.3 が挙げた `unparam` の指摘を避けるためである。値は 1 つだけなので、引数で受ける必要もない。範囲の外の値は、AC-02 のテストが `setResponseCap` を直接呼んで確かめる。
- **前のコミットのソースの取り出し方:** `git archive <前のコミット>` を、作業ツリーの外の一時ディレクトリに `tar -x` で展開する（ステップ 4-3）。理由: 作業ツリーにもブランチにも触れない。`git worktree add` は、このリポジトリの設定がエージェントに禁じている。`.gitattributes` に `export-ignore` の行はないので（コミット `2ee529a57788` で確かめた）、展開した木はコミットの木と同じになる。
- **計測の「前」のコミット:** ブランチで最初の実装のコミットの、1 つ目の親とする。その親は `main` のコミットである。設計 §7.5 の「最初の実装のコミットの直前の `main` のコミット」に当たる。

### 1.4 既存コード調査結果（基準コミット `2ee529a57788`）

設計が引くコミット `4a5d4e2d2da5` の行番号は、基準コミットでも同じだった（`grep -n` で、12 か所の判定、5 つの受け手のない関数とその呼び出し元、構造体のリテラルを調べた）。

- **12 か所の判定:** 要件 §1 の表と設計 §2.2 の表のとおりである。`len(out) > maxResponseBytes` の形で、`internal/fixprguard/github.go:138`・`:176`・`:227`、`limits.go:249`、`pr_state.go:78`、`relay_pr.go:113`、`review_state.go:615`・`:650`・`:914`、`threads.go:193`、`trust.go:145`、`write.go:263` にある。
- **受け手のない関数の呼び出し元:** `graphqlData` は `threads.go:151`・`:207`、`review_state.go:943`、`write.go:313` から呼ばれる。`parseThreadPage` は `threads.go:117`、`parseCommitsPage` は `review_state.go:917`、`parseLimitsResponse` は `limits.go:207`、`postedCommentID` は `write.go:254` から呼ばれる。テストの側の直接の呼び出しは、`test_helpers.go:295`（`parseThreadPage`）と `limits_test.go:331`（`parseLimitsResponse`）だけである。
- **`maxResponseBytes` を名指すコメント:** `github.go:168`、`pr_state.go:52`、`write.go:442`、そして定義の注記 `threads.go:25` である。
- **構造体のリテラル:** `GitHub{` は、`github.go:45`（`NewGitHub`）と `github.go:57`（`NewGitHubWithoutReviewer`）だけにある。テストのファイルにもない。
- **`GitHub` を作るテストの補助:** `newTestGitHub`（`test_helpers.go:245`）、`newTestGitHubWith`（`:251`）、`runReviewStateStepsFor`（`test_helpers_review.go:504`）、`runMentionsOn`（`mentions_test.go:260`）である。`runLimits`（`limits_test.go:89`）は `newTestGitHub` を呼ぶ。
- **9 つのテスト関数の表の形:** ステップ 3-2 の表に、表ごとの形と小さい上限の指定の仕方をまとめる。
- **AST のガードの仕組み:** `construction_test.go` の `findRestrictedConstructions`（`:198`）は、`isolation.PackageDir` の `*.go` のうち、`_test.go` と名前が `test_helpers` で始まるファイルを除いて調べる（`:311`）。新しいガードも同じ範囲を調べる。
- **ビルドタグの確認:** `TestFakesCarryBuildTag`（`internal/pipeline/pipeline_test.go:559`）は、名前が `test_helpers` で始まるファイルが `//go:build test` を持つことを確かめる。`setResponseCap` を `test_helpers.go` に置けば、その確認の範囲に入る。
- **`TestMain` の説明:** `internal/fixprguard/testmain_test.go:19-24`。値（`:25`）と呼び出し（`:31`）は変えない。
- **計測の前提:** テストのバイナリは、起動したときの作業ディレクトリを自分のパッケージのディレクトリとして読む（`internal/fixprguard/fixprguardtest/isolate.go:55`）。macOS の `/usr/bin/time -l` は `maximum resident set size` と `real` を出す（0156 の計測で使った）。`go test -c -o <file>` は、パッケージを 1 つ渡せば 1 つのファイルを書く（`go help test`）。
- **ほかに変える必要のある箇所:** `cmd/fixprguard` は変えない（設計 §2.1）。`mentions.go` も変えない（設計 §2.3）。

## 2. 実装手順 (Implementation Steps)

### フェーズ 1: 本番のコードの変更（AC-04・AC-05・AC-06）

#### ステップ 1-1：上限のフィールドと構築関数

**変えるファイル:** `internal/fixprguard/github.go`、`internal/fixprguard/threads.go`

- [ ] `GitHub` に非公開のフィールド `responseCap int` を足し、`NewGitHub`・`NewGitHubWithoutReviewer` の構造体のリテラルで `maxResponseBytes` を入れる（設計 §3.1）。
- [ ] `maxResponseBytes` の注記（`threads.go:25`）を、本番の応答の上限であり、テストが設定できる上限の最大値でもある、という意味に直す（設計 §3.1。英語で書く）。

**完了の条件:** `make test` が通る。

#### ステップ 1-2：12 か所の判定と上限の受け渡し

**変えるファイル:** `internal/fixprguard/github.go`、`pr_state.go`、`relay_pr.go`、`trust.go`、`review_state.go`、`limits.go`、`write.go`、`threads.go`、`test_helpers.go`、`limits_test.go`

- [ ] `*GitHub` のメソッドの 6 か所を `g.responseCap` と、`*reviewReader` のメソッドの 3 か所を `r.g.responseCap` と比べるように変える（設計 §3.2）。
- [ ] `graphqlData`・`parseThreadPage`・`parseCommitsPage`・`parseLimitsResponse`・`postedCommentID` に、設計 §3.2 の形の引数 `responseCap int` を足す。本番の呼び出し元（§1.4 の一覧）は、`g.responseCap`・`r.g.responseCap`・受け取った `responseCap` だけを渡す。
- [ ] テストの側の直接の呼び出し 2 か所（`test_helpers.go:295`、`limits_test.go:331`）は、`maxResponseBytes` を渡す（設計 §2.2）。

**完了の条件:** `make test` と `make lint` が通る。この時点ではどのテストも上限を変えないので、16 MiB の入力を作る今のテストもそのまま通る。

#### ステップ 1-3：コメント

**変えるファイル:** `internal/fixprguard/github.go`、`pr_state.go`、`write.go`

- [ ] `github.go:168`、`pr_state.go:52`、`write.go:442` の `maxResponseBytes` を、その `GitHub` の応答の上限と読めるように直す（設計 §3.2）。直す前と後の文の全体を、コミットメッセージに書く。

#### ステップ 1-4：本番のコードの上限の常設のガード

**変えるファイル:** `internal/fixprguard/construction_test.go`

- [ ] 本番のファイル（`TestRestrictedTypesBuiltByConstructors` と同じ範囲）を AST で調べるテスト `TestResponseCapSources` を足す。確かめることは次の 3 つである。
  - `maxResponseBytes` を参照するのが、その宣言と、2 つの構築関数の中だけであること。
  - フィールド `responseCap` に値を入れる箇所（代入の左辺、複合リテラルのキー、アドレスの取得、増減の文）が、2 つの構築関数の中だけであり、入れる値が `maxResponseBytes` であること。
  - 5 つの受け手のない関数を呼ぶ箇所が、引数 `responseCap` の位置に、`.responseCap` の選択子か、囲む関数の引数 `responseCap` だけを渡すこと。
- [ ] 調べたファイルが 0 のとき、または 2 つの構築関数が見つからないときは、テストを失敗させる（何も調べずに通らないようにする）。
- [ ] 3 つの確かめのそれぞれについて、本番のコードを一時的に壊すと失敗することを確かめ、コミットメッセージに書く。壊し方は、本番の関数に `maxResponseBytes` の参照を足す、構築関数の外で `responseCap` に代入する、`graphqlData` の呼び出しにリテラルを渡す、とする。

**完了の条件:** `make test` と `make lint` が通る。

### フェーズ 2: 上限を設定する補助と AC-02 のテスト

#### ステップ 2-1：`setResponseCap` と `testResponseCap`

**変えるファイル:** `internal/fixprguard/test_helpers.go`

- [ ] `*GitHub` の非公開のメソッド `setResponseCap` を置く。形・受け入れる値・エラーは設計 §3.3・§4.2 のとおりで、範囲の外の値には `ErrInvalidInput` を包んだエラーを返し、上限を変えない。
- [ ] テストの定数 `testResponseCap = 256 << 10` を置く（設計 §3.4）。

#### ステップ 2-2：AC-02 のテスト

**変えるファイル:** `internal/fixprguard/threads_test.go`

- [ ] `TestSetResponseCap` を足す（設計 §7.1 の「上限を設定する補助」）。確かめることは 2 つである。1 と `maxResponseBytes` は受け入れる。0・負の値・`maxResponseBytes + 1` は、`ErrInvalidInput` を包んだエラーを返す（`errors.Is` で確かめる）。拒否が上限を変えないことは、16 MiB の入力を作らずに、振る舞いで確かめる。すなわち、`testResponseCap` を設定した後に範囲の外の値を拒否させた `GitHub` の `List` が、長さ `testResponseCap` の応答を受け入れ、長さ `testResponseCap + 1` の応答を `ErrResponseRejected` で拒否することである。フィールドの値を直接読んで比べる形はとらない。
- [ ] `setResponseCap` の範囲の検査を外す（下限と上限をそれぞれ）と、このテストが失敗することを確かめ、コミットメッセージに書く。

**完了の条件:** `make test` と `make lint` が通る。

### フェーズ 3: テストの変更（AC-01・AC-03・AC-07・AC-08・AC-09）

#### ステップ 3-1：本番の上限の大きさで確かめるテスト（AC-08）

**変えるファイル:** `internal/fixprguard/threads_test.go`

- [ ] `TestResponseSizeCap` とは別のテスト `TestProductionResponseSizeCap` を足す（設計 §7.1 の「本番の上限での境界」）。`newTestGitHub` に上限を渡さずに作った `GitHub` の `List` で、長さ 16777216 バイトの応答を受け入れ、16777217 バイトの応答を `ErrResponseRejected` で拒否することを確かめる。長さはリテラル `16777216` から作り、`maxResponseBytes` を使わない。
- [ ] 構築関数が入れる値を変えると（例えば `maxResponseBytes - 1`）、このテストが失敗することを確かめ、コミットメッセージに書く。

#### ステップ 3-2：9 つのテスト関数の境界を小さい上限で確かめる（AC-01・AC-07）

**変えるファイル:** `internal/fixprguard/test_helpers.go`、`test_helpers_review.go`、`threads_test.go`、`mentions_test.go`、`limits_test.go`、`trust_test.go`、`review_state_test.go`、`write_test.go`、`pr_state_test.go`

- [ ] 小さい上限を設定して `GitHub` を作る補助を足す。今の `newTestGitHub`・`runReviewStateStepsFor`・`runMentionsOn` に当たる補助であり、構築関数で作った `GitHub` に `setResponseCap(testResponseCap)` を呼び、エラーならテストを失敗させてから、その `GitHub` を返すか読み取りに使う（設計 §3.3）。既存の補助は変えない。必要なら、既存の補助と新しい補助が共通の内側の関数を呼ぶようにまとめてよい。
- [ ] 下の表の境界の行とサブテストを、`testResponseCap` から作る入力と、小さい上限の `GitHub` に変える（設計 §3.4）。上限ちょうどの入力は長さ `testResponseCap`、上限を超えた入力は長さ `testResponseCap + 1` にする（外側を足して作る入力は、本文を `testResponseCap` に合わせる）。表のほかの行は変えない。

| テスト関数 | 境界の行・サブテスト | 表の形 | 小さい上限の指定 | 壊し確認で戻す判定 |
|---|---|---|---|---|
| `TestResponseSizeCap` | `at_cap`・`over_cap` | サブテスト | 小さい上限の補助を直接呼ぶ | `threads.go:193`（`graphqlData`） |
| `TestPRMentionsErrors` | `issue_comments_response_over_max_bytes` | キーで書く構造体と `msInput` | `msInput` の宣言のフィールド | `review_state.go:650`（`restGet`） |
| `TestInteractionLimits`・`TestInteractionLimitsLists` | `output_over_size_cap` | キーで書く `limitsCase` | `limitsCase` の宣言のフィールド | `limits.go:249`（`parseLimitsResponse`） |
| `TestPermissionCause` | `over_size_cap` | キーで書く構造体 | 行の宣言のフィールド | `trust.go:145`（`queryPermission`） |
| `TestReviewStateUnreadable` | `graphql_response_over_max_bytes` | 位置で書く行と `rsInput` | `rsInput` の宣言のフィールド | `review_state.go:914`（`readRuns`） |
| `TestReviewStateReadBounds` | `user_response_over_max_bytes` | 位置で書く行 | 行の名前 | `review_state.go:615`（`readUser`） |
| `TestAppendPRRejects` | `view/over_response` | map | 行の名前 | `github.go:176`（`prViewString`） |
| `TestReadBaseHead` | `size_at_limit`・`rejects/over_size_limit` | 位置で書く行と map | 行の名前 | `pr_state.go:78`（`ReadBaseHead`） |

- [ ] `TestPRMentionsErrors` は、行を 2 つの経路で走らせる。1 つは `runMentionsCtx` による並行の読み取り（`mentions_test.go:732`）、もう 1 つは期限切れの行だけが通る `runMentionsOn` による順の読み取り（`:742`）である。どちらの経路も、行の宣言に従って小さい上限の `GitHub` を作るようにする。
- [ ] 表の「壊し確認で戻す判定」の 8 つの判定のそれぞれを、1 つずつ `maxResponseBytes` との比べに戻し、その行の小さい上限のテストが失敗することを確かめる（設計 §7.1）。上限を超えた入力が、前の段で拒否されたり、別の上限が同じ結果を返したりせず、その判定で拒否されていることを、読み取りごとに確かめるためである。結果はコミットメッセージに書く。
- [ ] 上限ちょうどの行（`TestResponseSizeCap` の `at_cap`、`TestReadBaseHead` の `size_at_limit`）は、比べる式を `>` から `>=` に変えると失敗することを確かめ、コミットメッセージに書く。
- [ ] `TestFakesCarryBuildTag` と `make lint`（`unparam`・`unused` を含む）が通ることを確かめる。

**完了の条件:** `make test` と `make lint` が通る。9 つのテスト関数のテスト関数・サブテスト・表の行の名前と期待する結果は、変える前と同じである（ステップ 4-1 のスクリプトで確かめる）。

#### ステップ 3-3：`TestMain` の説明

**変えるファイル:** `internal/fixprguard/testmain_test.go`

- [ ] `testGCPercent` の説明（`:19-24`）を、16 MiB の応答を作るのが本番の上限を確かめる 1 つのテストだけになった後の状態に合わせて直す。0156 の計測の記録への参照は残し、値と呼び出しは変えない（設計 §3.5）。直す前と後の文の全体を、コミットメッセージに書く。

### フェーズ 4: 確かめと計測（AC-03・AC-06・AC-07・AC-09・AC-10）

一時スクリプトは `docs/tasks/0165_fixprguard_test_response_cap/_checks/` に置き、シェルで書く。必須の性質と記録は、`docs/dev/conventions/requirements_process.md` §4 の「Temporary scripts (`_checks/`)」に従う。テストはコミットしない。

#### ステップ 4-1：差分の範囲のスクリプト（AC-06・AC-07）

- [ ] `_checks/diff_scope.sh` を書く。`git merge-base origin/main HEAD` と、比べるコミット（既定は `HEAD`）の差分を調べる。確かめは §7.2 に名前を挙げたものである。
  - 差分のファイルの一覧が、設計 §2.3 の表のファイル、`construction_test.go`、タスクのディレクトリに限られること。
  - 本番のファイルの差分の行が、設計 §3.1・§3.2 の変更の形（比べる相手、`responseCap` の引数と受け渡し、フィールドと構築関数、コメント）に限られること。
  - 9 つのテスト関数から、`t.Run` の呼び出し・表の行の名前・期待する結果が消えていないこと。
- [ ] どの行をどの形として認めるかは、変更の小ささに見合う作りにし、Go の構文を完全に解析しない（設計 §7.4）。

#### ステップ 4-2：テストの側の範囲のスクリプト（AC-03・AC-09）

- [ ] `_checks/test_scope.sh` を書く。`internal/fixprguard` のテストのファイル（`_test.go`、`test_helpers*.go`、`fixprguardtest/`）を調べる。確かめは §7.2 に名前を挙げたものである。
  - `setResponseCap` を呼ぶのが、ステップ 3-2 の小さい上限の補助と `TestSetResponseCap` だけであること。
  - テストのファイルで `responseCap` に値を入れる箇所が、`setResponseCap` の中だけであること。
  - 設計 §3.6 の語（`maxResponseBytes`、`16 << 20` とその書き方の違い、`1 << 24`、`16777216`、`16 * 1024 * 1024`）の出現が、許す使い方に限られること。許す使い方は、上限を引数として渡す使い方（ステップ 1-2 の 2 か所と `TestSetResponseCap`）と、`TestProductionResponseSizeCap` の入力である。
- [ ] 許さない出現を見つけたときは、その箇所を表示して失敗する。

#### ステップ 4-3：計測のスクリプト（AC-10）

- [ ] `_checks/measure.sh` を書く。設計 §7.5 の手順を実行する。引数は、前のコミットと、作業ツリーの外の出力のディレクトリである。
  - ビルドと実行の両方で `GOGC`・`GOMEMLIMIT`・`GOMAXPROCS`・`GOFLAGS`・`GORACE` を外す（`env -u`）。最初に `env -u GOFLAGS go env GOFLAGS` の出力を記録し、空でなければ止まる。
  - 作業ツリーに変更があれば止まる（「後」の木が `HEAD` と同じであることを保つため）。
  - 前のコミットを `git archive` で出力のディレクトリに展開し、前と後の木のそれぞれで、`go test -c -tags test` により `-race` 付きと `-race` なしのテストのバイナリを作る。
  - 4 つのバイナリを、それを作った木の `internal/fixprguard` を作業ディレクトリにして、前・後の順で交互に 3 回ずつ `/usr/bin/time -l` の下で走らせる。テストのバイナリが `0` 以外で終わったときは止まる。
  - 回ごとの最大常駐サイズと実時間、前と後のコミット、Go の版、`PATH` で最初に見つかる `git` の場所、OS と機械を出力する。
  - 終わったら、展開した前の木を消す（出力の記録は残す）。

#### ステップ 4-4：壊し確認、実行、計測

- [ ] 3 つのスクリプトをコミットしてから、各確かめが少なくとも 1 つの壊し方で失敗することを確かめ、§7.2 の壊しの記録に書く。
- [ ] `diff_scope.sh` と `test_scope.sh` を、PR を作る前の `HEAD` で走らせる。出力と両方のコミット ID を §7.1・§7.2 に記録する。
- [ ] 計測の前に、ほかの worktree のテストが走っていない空いた状態かを、人に尋ねて確かめる（`select-question`）。空いた状態になってから `measure.sh` を走らせる。1 回に 10 分以上かかりうるので、`long-run` などの時間の制限で止まらない方法で走らせる。
- [ ] 計測の結果を §7.3 に記録する。前と後の間にマージで取り込んだ `main` の変更が `internal/fixprguard` のテストに触れたときは、その旨を添える（設計 §7.5）。要件 §1 の見込みと比べた所見を添えてよい。

**完了の条件:** §7 のすべての行に結果がある。`make test`・`make lint`・`make doc-guard` が通る。

### PR-1 作成ポイント: test-settable response cap, boundary tests, and measurement

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 4-1 / 4-2 / 4-3 / 4-4

**推奨タイトル**: `feat(0165): fixprguard の応答の上限をテストから小さくし、上限のテストのメモリを減らす`

**レビュー観点**: 12 か所の判定と受け手のない関数がすべて GitHub の上限を使い、本番の上限は構築関数だけが入れること / 小さい上限を境界の行にだけ設定し、各読み取りの壊し確認がその判定で失敗したこと / 常設のガードと一時スクリプトの確かめの範囲 / 計測の前後の値と条件

**実装モデル要件**: standard+high-review

**判定理由**: 信頼しない応答の 12 か所の判定と、並行の読み取りの前に上限を設定する順序という孤立した高リスクの手順を含む。高い役割より軽いモデルは、判定の一部を定数と比べたまま残したり、境界の入力が前の段で拒否されているのに気付かなかったりしやすい

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1 マイルストーン

| マイルストーン | 成果物 | 完了の判定 |
|---|---|---|
| M1: 本番のコード | ステップ 1-1〜1-4 のコミット | 今のテスト（16 MiB の入力を作るものを含む）と `TestResponseCapSources` が通る |
| M2: 補助 | ステップ 2-1〜2-2 のコミット | `TestSetResponseCap` が通り、壊し確認の結果がコミットメッセージにある |
| M3: テスト | ステップ 3-1〜3-3 のコミット | `make test`・`make lint` が通り、8 つの判定と上限ちょうどの壊し確認の結果がコミットメッセージにある |
| M4: 確かめと計測 | ステップ 4-1〜4-4 のコミットと記録 | §7 のすべての行に結果がある |

M1 は M3 より先に入れる（設計 §8）。本番のコードの変更だけで今のテストが通ることを、テストを変える前に確かめるためである。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 4-1 / 4-2 / 4-3 / 4-4 | 上限のフィールドと受け渡し、常設のガード、上限を設定する補助、9 つのテスト関数の小さい上限、本番の上限のテスト、一時スクリプト、計測 | standard+high-review | auto |

## 4. テスト戦略 (Test Strategy)

- **単体テスト（足す）:** `TestResponseCapSources`（`construction_test.go`、AC-04・AC-05）、`TestSetResponseCap`（`threads_test.go`、AC-02）、`TestProductionResponseSizeCap`（`threads_test.go`、AC-08・AC-03）。
- **単体テスト（変える）:** 要件 §1 の 9 つのテスト関数の境界の行とサブテスト（ステップ 3-2 の表、AC-01・AC-07）。
- **呼び出しだけ変える既存のテスト:** `TestLimitsStageErrors`（`limits_test.go:331` の呼び出しに `maxResponseBytes` を渡す）と、`test_helpers.go:295` を使うテスト。
- **変えずに通る既存のテスト:** `internal/fixprguard` と `cmd/fixprguard` のほかのテストのすべて。構築関数の呼び出し方は変わらないので、サブコマンドの振る舞いが変わらないことは、それらが通ることで確かめる（設計 §7.2）。`TestRestrictedTypesBuiltByConstructors` と `TestFakesCarryBuildTag` も含む。
- **並行のテスト（AC-03）:** 主な根拠は静的な事実である（設計 §7.3）。上限は `GitHub` の値ごとにあり、`setResponseCap` を呼ぶ箇所は限られている（`test_scope.sh`）。CI のテストのジョブの `-race` 付きの実行は、参考の証拠とする。
- **一時スクリプト:** `diff_scope.sh`（AC-06・AC-07）、`test_scope.sh`（AC-03・AC-09）、`measure.sh`（AC-10 の記録）。テストはコミットしない。壊し確認の結果は §7.2 に記録する。
- **後方互換:** `fixprguard` のサブコマンド・フラグ・出力・終了コード・プロトコル番号は変えない（要件 §4.4）。`cmd/fixprguard` のテストがそのまま通ることで確かめる。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| 境界の行の前の段の応答が 256 KiB を超え、境界の入力の段に届かないまま、同じ結果で通る | ステップ 3-2 で、8 つの判定を 1 つずつ戻す壊し確認をする。前の段で拒否されていれば、戻してもテストは失敗しないので気付ける |
| 本番の判定の一部が、定数やリテラルと比べたまま残る | `TestResponseCapSources` が `maxResponseBytes` の参照と受け手のない関数への引数を限る。`diff_scope.sh` が本番の差分の行の形を限る |
| 小さい上限の補助の外から `setResponseCap` を呼び、読み取りと重なってデータ競合になる | `test_scope.sh` が呼ぶ箇所を限る。補助は作った直後、最初の読み取りより前に設定する（設計 §3.3） |
| 行の名前で選ぶ表で名前を書き間違え、その行が黙って 16 MiB で走る | 上限を超えた行は、16 MiB の上限では受け入れられてテストが失敗する。上限ちょうどの行は、ステップ 3-2 の `>=` の壊し確認で気付ける |
| 計測の値が、ほかの worktree のテストや機械の状態でぶれる | 人に空いた状態を確かめてから測り、前後を同じセッションで交互に測る（設計 §7.5）。閾値は置かない |
| `go env -w` で保存された `GOFLAGS` が、`-race` なしのつもりのバイナリに `-race` を入れる | `measure.sh` が最初に `GOFLAGS` が空であることを確かめ、空でなければ止まる |

日程のリスクは計測の時間である。4 つのバイナリを 3 回ずつ走らせるので、`-race` 付きの回（要件 §1 で約 63 秒）を含め、1 回の計測に 10 分前後かかりうる。

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 4-1 / 4-2 / 4-3 / 4-4）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

### 7.1 検証の表

| AC | 種類 | 確かめ | 実装 |
|---|---|---|---|
| AC-01 | test | ステップ 3-2 の表の 9 つのテスト関数の境界の行とサブテスト（`internal/fixprguard/threads_test.go::TestResponseSizeCap`、`mentions_test.go::TestPRMentionsErrors`、`limits_test.go::TestInteractionLimits`・`TestInteractionLimitsLists`、`trust_test.go::TestPermissionCause`、`review_state_test.go::TestReviewStateUnreadable`・`TestReviewStateReadBounds`、`write_test.go::TestAppendPRRejects`、`pr_state_test.go::TestReadBaseHead`） | ステップ 1-2・3-2 |
| AC-02 | test | `internal/fixprguard/threads_test.go::TestSetResponseCap` | ステップ 2-1・2-2 |
| AC-03 | static・test | static: `_checks/test_scope.sh` の `setter-callers`・`test-writes`（§7.2）と、`internal/fixprguard/construction_test.go::TestResponseCapSources`（本番のファイルで値を入れる箇所）。test: `internal/fixprguard/threads_test.go::TestProductionResponseSizeCap`（上限を渡さずに作った `GitHub` が 16 MiB で判定する）。CI の `-race` 付きの実行は参考 | ステップ 1-1・1-4・3-1・3-2 |
| AC-04 | static | `internal/fixprguard/construction_test.go::TestResponseCapSources`（本番のファイルで `responseCap` に値を入れるのは構築関数だけで、値は定数 `maxResponseBytes`）、`internal/pipeline/pipeline_test.go::TestFakesCarryBuildTag`（`setResponseCap` を置く `test_helpers.go` がビルドタグを持つ） | ステップ 1-1・1-4・2-1 |
| AC-05 | static・test・diff | static: `internal/fixprguard/construction_test.go::TestResponseCapSources`（`maxResponseBytes` の参照、受け手のない関数への引数）。diff: `_checks/diff_scope.sh` の `production-lines`（12 か所の判定の行が `responseCap` と比べる形になった）。test: `internal/fixprguard/threads_test.go::TestProductionResponseSizeCap`（`NewGitHub` の側）と AC-01 の行 | ステップ 1-1・1-2・1-4 |
| AC-06 | diff | `_checks/diff_scope.sh` の `file-list`・`production-lines`（§7.2） | フェーズ 1 |
| AC-07 | diff | `_checks/diff_scope.sh` の `file-list`・`test-names-kept`（§7.2） | ステップ 3-2 |
| AC-08 | test | `internal/fixprguard/threads_test.go::TestProductionResponseSizeCap` | ステップ 3-1 |
| AC-09 | static | `_checks/test_scope.sh` の `size-words`（§7.2） | ステップ 3-2 |
| AC-10 | manual | `_checks/measure.sh` の出力を §7.3 に記録し、PR のレビューで読む | ステップ 4-3・4-4 |

`diff_scope.sh` と `test_scope.sh` の出力は、実行の後、`/runplan` がここに両方のコミット ID とともに書く。

### 7.2 一時スクリプトの記録

#### `_checks/diff_scope.sh`

- **スクリプト:** `docs/tasks/0165_fixprguard_test_response_cap/_checks/diff_scope.sh`。マージの基点と比べるコミットの間の差分の範囲を確かめる。確かめる AC は AC-05・AC-06・AC-07。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `file-list`: 差分のファイルが、許すファイルとタスクのディレクトリに限られる。
  - `production-lines`: 本番のファイルの差分の行が、許す変更の形に限られる。
  - `test-names-kept`: 9 つのテスト関数の `t.Run`・表の行の名前・期待する結果が消えていない。
- **予定の実行:** PR を作る前（ステップ 4-4）。`/runplan` のエージェントが走らせる。
- **壊しの記録:** （`/runplan` が書く）
- **実行の記録:** （`/runplan` が書く）

#### `_checks/test_scope.sh`

- **スクリプト:** `docs/tasks/0165_fixprguard_test_response_cap/_checks/test_scope.sh`。テストのファイルで上限を変える箇所と、16 MiB の大きさの語の出現を確かめる。確かめる AC は AC-03・AC-09。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `setter-callers`: `setResponseCap` を呼ぶ箇所が、小さい上限の補助と `TestSetResponseCap` だけである。
  - `test-writes`: テストのファイルで `responseCap` に値を入れる箇所が、`setResponseCap` の中だけである。
  - `size-words`: 設計 §3.6 の語の出現が、許す使い方だけである。
- **予定の実行:** PR を作る前（ステップ 4-4）。`/runplan` のエージェントが走らせる。
- **壊しの記録:** （`/runplan` が書く）
- **実行の記録:** （`/runplan` が書く）

#### `_checks/measure.sh`

- **スクリプト:** `docs/tasks/0165_fixprguard_test_response_cap/_checks/measure.sh`。変更の前後のテストのバイナリの最大常駐サイズと実時間を測る。確かめる AC はない（AC-10 の記録を作る）。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `goflags-empty`: 保存された `GOFLAGS` が空である。
  - `clean-tree`: 作業ツリーに変更がない。
  - `test-exit`: どのテストのバイナリも `0` で終わった。
  - `record-format`: `/usr/bin/time -l` の出力から、最大常駐サイズと実時間を読めた。
- **予定の実行:** PR を作る前（ステップ 4-4）。人が空いた状態を確かめた後に、`/runplan` のエージェントが走らせる。
- **壊しの記録:** （`/runplan` が書く）
- **実行の記録:** （`/runplan` が書く。出力は §7.3）

### 7.3 計測の記録

（`/runplan` が、`measure.sh` の出力、前と後のコミット、環境、所見を書く）

## 8. 成功基準 (Success Criteria)

- **機能:** §7.1 のすべての AC の確かめが通り、その結果が記録されている。
- **品質:** `make test`・`make lint`・`make doc-guard` が通る。加えたテストと変えたテストの壊し確認の結果が、コミットメッセージにある。
- **セキュリティ:** 本番の上限は 16 MiB のままで、本番のビルドに上限を変える経路がない（AC-04・AC-05・AC-08）。上限を超えた応答の拒否のしかたは変わらない（AC-06）。
- **効果:** 前後の計測の値が §7.3 にある（AC-10。閾値は置かない）。

## 9. 次のステップ (Next Steps)

- 本計画の承認の後、`/runplan 0165` で PR-1 を実装する。
- PR-1 のマージの後、issue #1408 は開いたまま残るので、`/runpr` の案内に従って閉じる。
