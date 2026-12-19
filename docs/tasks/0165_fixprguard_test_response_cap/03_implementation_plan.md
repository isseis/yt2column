# 実装計画書：fixprguard の応答の上限をテストから小さくできるようにし、上限を確かめるテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-16 |
| Review date | 2026-12-17 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、`internal/fixprguard` の応答の上限を `GitHub` の非公開のフィールドに持たせる。そのうえで、要件 §1 の 9 つのテスト関数の上限の境界を、テストのビルドにだけある小さい上限（256 KiB）で確かめるように変える。本番の上限の大きさ（16 MiB）で確かめるのは、代表のテスト 1 つだけにする。変更の前後で、テストのバイナリの最大常駐サイズと実時間を測って記録する。

### 1.2 実装方針

- 設計 §8 の順に進める。本番のコードの変更（フェーズ 1）だけで今のテストが通ることを、テストを変える前に確かめる。
- 設計の内容（フィールド・構築関数・関数の形・補助の受け入れる値・テストの小さい上限の値）は、設計 §3 を参照し、ここでは繰り返さない。
- 既存の補助（`newTestGitHub`、`runReviewStateStepsFor`、`runMentionsOn` など）の形は変えない。小さい上限の `GitHub` を作る補助を別に足す。`newTestGitHub` だけでも、テストのファイルの 80 か所から呼ばれている（コミット `2ee529a57788` の `internal/fixprguard/*_test.go` で `newTestGitHub(` を数えた）。形を変えると、要件 AC-07 の範囲（9 つのテスト関数とその表・補助）の外の差分が増えるためである。
- 加えたテストと変えたテストは、対象の振る舞いを壊すと失敗することを確かめ、そのことをコミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。一時スクリプトの壊しての確かめは、§7.2 の記録に書く。

### 1.3 計画の際に決めたこと（2026-12-16）

**人に問うて決めたこと:** 次の 3 つは、人が推奨のとおりに選んだ。

- **PR の分け方:** 1 つの PR にする（§3.2）。
  - 理由: 本番のコードの差分は数十行（12 か所の比べる相手、5 つの関数の引数、フィールド 1 つ、コメント 3 か所）であり、テストの差分も 9 つのテスト関数の境界の行に限られる。1 つにすれば、差分の範囲のスクリプト（AC-06・AC-07）を 1 回走らせれば足り、計測の「後」もその PR の head になる。
  - 採らなかった案: 本番のコードと補助（PR-1）、テストの変更と計測（PR-2）の 2 つに分ける案。レビューの単位は小さくなるが、差分のスクリプトを PR ごとに走らせる必要があり、PR-1 だけではメモリの効果が出ない。
  - ADR: なし（このタスクの PR の分け方であり、ほかのタスクを縛らない）。
- **AC-03・AC-04・AC-05 の静的な確かめの置き場所:** 本番のコードについて確かめることは、常設のガードのテストにする（ステップ 1-4）。テストのコードについて確かめること（`setResponseCap` を呼ぶ箇所、`responseCap` に値を入れる箇所）と AC-09 は、一時スクリプトにする（ステップ 4-2）。
  - 理由: 設計 §9 は、今後足す読み取りも `g.responseCap` と比べるとしている（受け手のない関数、つまりメソッドでない 5 つの関数〔§1.4 に一覧〕では引数と比べる）。本番の側の不変条件（`maxResponseBytes` を参照するのは構築関数だけ、`responseCap` に値を入れるのは構築関数だけ、受け手のない関数には `GitHub` の上限だけを渡す）は、マージの後も守る価値がある。`internal/fixprguard/construction_test.go:300` の `TestRestrictedTypesBuiltByConstructors` に、同じく本番のファイルを AST で調べる仕組みがある。一方、テストの側の制限と 16 MiB の入力の検索は、本タスクの変更に固有の確かめである。
  - 採らなかった案: すべてを一時スクリプトにする案。安く済むが、マージの後は守られない。
  - 例外: 12 の関数のそれぞれが応答の長さを上限と比べること（要件 AC-05）は、一時スクリプト `diff_scope.sh` の `cap-sites` で確かめる。常設のテストにすると 12 の関数の名前を固定することになり、後の作り直しのたびに壊れる。常設のガードは、`maxResponseBytes` を構築関数の外で参照することと、5 つの受け手のない関数の呼び出しに `.responseCap` の選択子か引数 `responseCap` 以外の式を直接渡すことを防ぐ。しかし、メソッドの判定をリテラルとの比較に書き換えること、判定を消すこと、別の関数を経て上限でない値を渡すこと、`GitHub` でない型の同じ名前のフィールドを渡すことは防がない（ガードは型を解かず、構文だけを見る）。マージの後にこれを見つけるのは、境界のテストがある判定ではそのテストだけである。
  - この例外は、人が上の 3 つに答えた後に、レビューの直しで足したものであり、人に問うていない。隙間を受け入れるかは、この計画の PR のマージの問いで人が判断する。受け入れないときは、マージせずに計画を直す。
  - ADR: なし（1 つのパッケージのテストの中で閉じる）。
- **境界の行だけに小さい上限を指定する形:** キーで書く構造体の表と、入力の型（`rsInput`・`msInput` など）を使う表では、行が宣言するフィールドで指定する。行の名前で選ぶのは、表が map か、位置で書く構造体の行のときだけにする（§2 のステップ 3-2 の表）。
  - 理由: 宣言のフィールドなら、名前の書き間違いで黙って 16 MiB で走ることがない。位置で書く行にフィールドを足すと、表の全行を書き換えることになり、AC-07 の差分が膨らむ。`TestReadBaseHead` はすでに行の名前で分岐している（`internal/fixprguard/pr_state_test.go:126`）。
  - 採らなかった案: すべての表で行の名前の集合から選ぶ案。形はそろうが、名前の書き間違いを型で防げない。
  - ADR: なし。

**本書の中で決めたこと:** 次は、設計と今のコードから 1 つに定まるか、影響がこのタスクの中で閉じるので、人に問わずに決めた。どれも ADR の対象でない。

- **`setResponseCap` と `testResponseCap` の置き場所:** 今の `internal/fixprguard/test_helpers.go` に置く。理由: `GitHub` を作る補助 `newTestGitHub`（`internal/fixprguard/test_helpers.go:245`）が同じファイルにある。新しいファイルにする理由もない。
- **AC-02 と AC-08 のテストの置き場所:** どちらも `internal/fixprguard/threads_test.go` に置く。理由: どちらも `List` の応答の長さで振る舞いを確かめ、`TestResponseSizeCap`（`internal/fixprguard/threads_test.go:147`）と同じ入力の作り方を使う。設計 §2.3 の表に挙がったファイルである。
- **常設のガードの置き場所:** `internal/fixprguard/construction_test.go` に置く。設計 §2.3 の表にないファイルだが、設計はガードの置き場所を決めておらず、§7.4 は静的な確かめとだけ書いている。差分の範囲のスクリプト（ステップ 4-1）は、このファイルも許す。
- **小さい上限の `GitHub` を作る補助と単一の値:** 小さい上限の `GitHub` を作る補助は、値を引数で受けず、いつも `testResponseCap` を設定する。行ごとの違いは、宣言のフィールドの真偽値か、行の名前で選ぶ。理由: 設計 §3.3 が挙げた `unparam` の指摘を避けるためである。値は 1 つだけなので、引数で受ける必要もない。範囲の外の値は、AC-02 のテストが `setResponseCap` を直接呼んで確かめる。設計 §3.3 の「上限を引数で受け取り」は、同じ節の末尾の `unparam` の注記に従い、値の引数を取らない補助で実現する。補助が設定する値が `testResponseCap` であること、作った直後で最初の読み取りより前に設定することは、設計のとおりである。
- **前のコミットのソースの取り出し方:** `git archive <前のコミット>` を、作業ツリーの外の一時ディレクトリに `tar -x` で展開する（ステップ 4-3）。理由: 作業ツリーにもブランチにも触れない。`git worktree add` は、このリポジトリの設定がエージェントに禁じている。`.gitattributes` に `export-ignore` の行はないので（コミット `2ee529a57788` で確かめた）、展開した木はコミットの木と同じになる。
- **計測の「前」のコミット:** 実装のブランチの最初のコミットと `origin/main` のマージの基点（`git merge-base origin/main <最初のコミット>`）とする。設計 §7.5 の「最初の実装のコミットの直前の `main` のコミット」に当たる。記録には、そのコミットと求めたコマンドを書く。
- **常設のガードを置く時点:** 設計 §8 は静的な確かめを手順 4 に置くが、常設のガードは本番のコードの変更を確かめるので、フェーズ 1（ステップ 1-4）に置く。一時スクリプトによる確かめは、設計 §8 のとおりフェーズ 4 に置く。
- **常設のガードの作り:** 既存の `restrictedFields` には加えず、別の確かめとして書く。理由: `restrictedFields` は、フィールドの読み取りを含むすべての参照を制限の対象にし、同じ名前の `*ast.Field`（関数の引数を含む）も報告する。設計 §3.2 は受け手のない関数の引数にも `responseCap` の名前を使い、読み取りは限らないので、そのままでは合わない。ファイルを集めて解析する部分（`construction_test.go:303-320` の、`*.go` を集め、`_test.go` と `test_helpers` で始まるファイルを除いて解析するループ）は、関数に切り出して `TestRestrictedTypesBuiltByConstructors` と共有する。

### 1.4 既存コード調査結果（基準コミット `2ee529a57788`）

設計が参照するコミット `4a5d4e2d2da5` の行番号は、基準コミットでも同じだった（`grep -n` で、12 か所の判定、5 つの受け手のない関数とその呼び出し元、構造体のリテラルを調べた）。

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

- [x] `GitHub` に非公開のフィールド `responseCap int` を足し、`NewGitHub`・`NewGitHubWithoutReviewer` の構造体のリテラルで `maxResponseBytes` を入れる（設計 §3.1）。
- [x] `maxResponseBytes` の注記（`threads.go:25`）を、本番の応答の上限であり、テストが設定できる上限の最大値でもある、という意味に直す（設計 §3.1。英語で書く）。

**完了の条件:** `make test` が通る。

#### ステップ 1-2：12 か所の判定と上限の受け渡し

**変えるファイル:** `internal/fixprguard/github.go`、`pr_state.go`、`relay_pr.go`、`trust.go`、`review_state.go`、`limits.go`、`write.go`、`threads.go`、`test_helpers.go`、`limits_test.go`

- [x] `*GitHub` のメソッドの 6 か所を `g.responseCap` と、`*reviewReader` のメソッドの 3 か所を `r.g.responseCap` と比べるように変える（設計 §3.2）。
- [x] `graphqlData`・`parseThreadPage`・`parseCommitsPage`・`parseLimitsResponse`・`postedCommentID` に、設計 §3.2 の形の引数 `responseCap int` を足す。本番の呼び出し元（§1.4 の一覧）は、`g.responseCap`・`r.g.responseCap`・受け取った `responseCap` だけを渡す。
- [x] テストの側の直接の呼び出し 2 か所（`test_helpers.go:295`、`limits_test.go:331`）は、`maxResponseBytes` を渡す（設計 §2.2）。

**完了の条件:** `make test` と `make lint` が通る。この時点ではどのテストも上限を変えないので、16 MiB の入力を作る今のテストもそのまま通る。

#### ステップ 1-3：コメント

**変えるファイル:** `internal/fixprguard/github.go`、`pr_state.go`、`write.go`

- [x] `github.go:168`、`pr_state.go:52`、`write.go:442` の `maxResponseBytes` を、その `GitHub` の応答の上限と読めるように直す（設計 §3.2）。直す前と後の文の全体を、コミットメッセージに書く。

**完了の条件:** `make test` と `make lint` が通る。

#### ステップ 1-4：本番のコードの上限の常設のガード

**変えるファイル:** `internal/fixprguard/construction_test.go`

- [x] 本番のファイル（`TestRestrictedTypesBuiltByConstructors` と同じ範囲）を AST で調べるテスト `TestResponseCapSources` を足す。確かめることは次の 4 つである。
  - `maxResponseBytes` を参照するのが、その宣言と、2 つの構築関数の中だけであること。
  - フィールド `responseCap` に値を入れる箇所（代入の左辺、複合リテラルのキー、キーのない `GitHub` の複合リテラル、アドレスの取得、増減の文）が、2 つの構築関数の中だけであり、入れる値が `maxResponseBytes` であること。
  - 5 つの受け手のない関数を呼ぶ箇所が、引数 `responseCap` の位置に、`.responseCap` の選択子か、囲む関数の引数 `responseCap` だけを渡すこと。識別子 `responseCap` を渡す箇所では、囲む関数の中で `responseCap` を新たに宣言していない（引数を隠していない）こと、引数 `responseCap` に値を入れ直していない（代入・増減・アドレスの取得をしていない）ことも確かめる。
  - `maxResponseBytes` の宣言が `const` の宣言であり（`var` にすると、`//go:build test` のファイルの `init` で値を変えられる）、パッケージのファイル（`_test.go` と `test_helpers` で始まるファイルを除く）の中で 1 つだけであり（名前が `maxResponseBytes` の宣言は、関数の中で名前を新たに束縛するすべての形〔定数・変数・短い変数宣言・関数の引数と結果・`range` 句・型スイッチの束縛・関数リテラルの引数など〕も数え、許すのはパッケージの水準の `const` の宣言 1 つだけとする。形を列挙して数えるのでなく、その名前の識別子が束縛される箇所をすべて数える。構築関数の中で同じ名前を宣言して定数を隠すと、1 つ目と 2 つ目の確かめが名前の綴りで通ってしまうためである）、そのファイルがビルドの制約の行（`//go:build` と、古い形の `// +build`）を持たないこと（要件 AC-05 の、定義がビルドタグで変わらないこと）。今の解析のループはコメントを読まない形（`parser.ParseFile` の mode `0`、`construction_test.go:318`）なので、共有するループは `parser.ParseComments` で解析するか、読み込んだソースのバイト列からビルドの行を読む。
- [x] 調べたファイルが 0 のとき、または 2 つの構築関数が見つからないときは、テストを失敗させる（何も調べずに通らないようにする）。
- [x] 4 つの確かめのそれぞれについて、本番のコードを一時的に壊すと失敗することを確かめ、コミットメッセージに書く。壊し方は、本番の関数に `maxResponseBytes` の参照を足す、構築関数の外で `responseCap` に代入する、`graphqlData` の呼び出しにリテラルを渡す、`//go:build` の行を持つファイルに `maxResponseBytes` の宣言を移す（`-tags test` のビルドが通るよう、`//go:build test` などにする）、`NewGitHubWithoutReviewer` の中で同じ名前の `maxResponseBytes` をローカルに宣言し、その値を `responseCap` に入れる（短い変数宣言の形と `range` 句の形のそれぞれ）、とする。

**完了の条件:** `make test` と `make lint` が通る。

### フェーズ 2: 上限を設定する補助と AC-02 のテスト

#### ステップ 2-1：`setResponseCap` と `testResponseCap`

**変えるファイル:** `internal/fixprguard/test_helpers.go`

- [x] `*GitHub` の非公開のメソッド `setResponseCap` を置く。形・受け入れる値・エラーは設計 §3.3・§4.2 のとおりで、範囲の外の値には `ErrInvalidInput` を包んだエラーを返し、上限を変えない。
- [x] テストの定数 `testResponseCap = 256 << 10` を置く（設計 §3.4）。

**完了の条件:** ステップ 2-2 と合わせて、`make test` と `make lint` が通る（`setResponseCap` は、ステップ 2-2 のテストが使うまで `unused` の指摘を受けうるので、2 つを 1 つのコミットにしてよい）。

#### ステップ 2-2：AC-02 のテスト

**変えるファイル:** `internal/fixprguard/threads_test.go`

- [x] `TestSetResponseCap` を足す（設計 §7.1 の「上限を設定する補助」）。確かめることは次の 2 つである。
  - 受け入れる値と拒否する値: 1 と `maxResponseBytes` は受け入れる。0・負の値・`maxResponseBytes + 1` は、`ErrInvalidInput` を包んだエラーを返す（`errors.Is` で確かめる）。
  - 拒否が上限を変えないこと: 16 MiB の入力を作らず、振る舞いで確かめる。`testResponseCap` を設定した `GitHub` に範囲の外の値を拒否させ、その後の `List` が、長さ `testResponseCap` の応答を受け入れ、長さ `testResponseCap + 1` の応答を `ErrResponseRejected` で拒否することを確かめる。これを、下限の側（0 と負の値のそれぞれ）の拒否の後と、上限の側（`maxResponseBytes + 1`）の拒否の後のそれぞれで行う。フィールドの値を直接読んで比べる形はとらない。
- [x] `setResponseCap` の範囲の検査を外す（下限と上限をそれぞれ）と、また、エラーを返す前にフィールドに値を入れるように変えると、このテストが失敗することを確かめ、コミットメッセージに書く。

**完了の条件:** `make test` と `make lint` が通る。

### フェーズ 3: テストの変更（AC-01・AC-03・AC-07・AC-08・AC-09）

#### ステップ 3-1：本番の上限の大きさで確かめるテスト（AC-08）

**変えるファイル:** `internal/fixprguard/threads_test.go`

- [x] `TestResponseSizeCap` とは別のテスト `TestProductionResponseSizeCap` を足す（設計 §7.1 の「本番の上限での境界」）。`newTestGitHub` に上限を渡さずに作った `GitHub` の `List` で、長さ 16777216 バイトの応答を受け入れ、16777217 バイトの応答を `ErrResponseRejected` で拒否することを確かめる。長さはリテラル `16777216` から作り、`maxResponseBytes` を使わない。
- [x] 構築関数が入れる値を変えると（例えば `maxResponseBytes - 1`）、このテストが失敗することを確かめ、コミットメッセージに書く。

**完了の条件:** `make test` と `make lint` が通る。

#### ステップ 3-2：9 つのテスト関数の境界を小さい上限で確かめる（AC-01・AC-07）

**変えるファイル:** `internal/fixprguard/test_helpers.go`、`test_helpers_review.go`、`threads_test.go`、`mentions_test.go`、`limits_test.go`、`trust_test.go`、`review_state_test.go`、`write_test.go`、`pr_state_test.go`

- [x] 小さい上限を設定して `GitHub` を作る補助を足す。今の `newTestGitHub`・`runReviewStateStepsFor`・`runMentionsOn` に当たる補助であり、構築関数で作った `GitHub` に `setResponseCap(testResponseCap)` を呼び、エラーならテストを失敗させてから、その `GitHub` を返すか読み取りに使う（設計 §3.3）。既存の補助は変えない。新しい補助は、それぞれが構築関数と `setResponseCap` を順に呼ぶ。上限を設定する処理をまとめた共通の関数は作らない（`runMentionsOn` に当たる補助にも、その数行を複製して書く）。
- [x] 下の表の境界の行とサブテストを、`testResponseCap` から作る入力と、小さい上限の `GitHub` に変える（設計 §3.4）。上限ちょうどの入力は長さ `testResponseCap`、上限を超えた入力は長さ `testResponseCap + 1` にする（外側を足して作る入力は、本文を `testResponseCap` に合わせる）。表のほかの行は変えない。

| テスト関数 | 境界の行・サブテスト | 表の形 | 小さい上限の指定 | 壊しての確かめで戻す判定 |
|---|---|---|---|---|
| `TestResponseSizeCap` | `at_cap`・`over_cap` | サブテスト | 小さい上限の `GitHub` を作る補助を直接呼ぶ | `threads.go:193`（`graphqlData`） |
| `TestPRMentionsErrors` | `issue_comments_response_over_max_bytes` | キーで書く構造体と `msInput` | `msInput` の宣言のフィールド | `review_state.go:650`（`restGet`） |
| `TestInteractionLimits`・`TestInteractionLimitsLists` | `output_over_size_cap` | キーで書く `limitsCase` | `limitsCase` の宣言のフィールド | `limits.go:249`（`parseLimitsResponse`） |
| `TestPermissionCause` | `over_size_cap` | キーで書く構造体 | 行の宣言のフィールド | `trust.go:145`（`queryPermission`） |
| `TestReviewStateUnreadable` | `graphql_response_over_max_bytes` | 位置で書く行と `rsInput` | `rsInput` の宣言のフィールド | `review_state.go:914`（`readRuns`） |
| `TestReviewStateReadBounds` | `user_response_over_max_bytes` | 位置で書く行 | 行の名前 | `review_state.go:615`（`readUser`） |
| `TestAppendPRRejects` | `view/over_response` | map | 行の名前 | `github.go:176`（`prViewString`） |
| `TestReadBaseHead` | `size_at_limit`・`rejects/over_size_limit` | 位置で書く行と map | 行の名前 | `pr_state.go:78`（`ReadBaseHead`） |

- [x] `TestPRMentionsErrors` は、行を 2 つの経路で走らせる。1 つは `runMentionsCtx` による並行の読み取り（`mentions_test.go:732`）、もう 1 つは期限切れの行だけが通る `runMentionsOn` による順の読み取り（`:742`）である。境界の行は期限切れの行でないので、変えるのは前者の経路だけとする。`runMentionsCtx` は `runMentionsOn` を経て本番の上限の `GitHub` を作る（`mentions_test.go:255-262`）ので、`msInput` の宣言のフィールドが立つ行では、`:732` の呼び出しが `runMentionsCtx` の代わりに、並行の読み取りの `Fake` で小さい上限の `GitHub` を作る補助を通るようにする。この行の境界のテストは、その並行の経路で走らせる。下の壊しての確かめで `review_state.go:650` を戻したときに失敗することで、その経路が小さい上限で判定していることを確かめる。
- [x] 表の「壊しての確かめで戻す判定」の 8 つの判定のそれぞれを、1 つずつ `maxResponseBytes` との比べに戻し、その行の小さい上限のテストが失敗することを確かめる（設計 §7.1）。上限を超えた入力が、前の段で拒否されたり、別の上限が同じ結果を返したりせず、その判定で拒否されていることを、読み取りごとに確かめるためである。結果はコミットメッセージに書く。
- [x] 上限ちょうどの行（`TestResponseSizeCap` の `at_cap`、`TestReadBaseHead` の `size_at_limit`）は、比べる式を `>` から `>=` に変えると失敗することを確かめ、コミットメッセージに書く。
- [x] `TestFakesCarryBuildTag` と `make lint`（`unparam`・`unused` を含む）が通ることを確かめる。

**完了の条件:** `make test` と `make lint` が通る。9 つのテスト関数のテスト関数・サブテスト・表の行の名前と期待する結果は、変える前と同じである（ステップ 4-1 のスクリプトで確かめる）。

#### ステップ 3-3：`TestMain` の説明

**変えるファイル:** `internal/fixprguard/testmain_test.go`

- [x] `testGCPercent` の説明（`:19-24`）を、16 MiB の応答を作るのが本番の上限を確かめる 1 つのテストだけになった後の状態に合わせて直す。0156 の計測の記録への参照は残し、値と呼び出しは変えない（設計 §3.5）。直す前と後の文の全体を、コミットメッセージに書く。

**完了の条件:** `make test` と `make lint` が通る。

### フェーズ 4: 確かめと計測（AC-03〜AC-07・AC-09・AC-10）

一時スクリプトは `docs/tasks/0165_fixprguard_test_response_cap/_checks/` に置き、シェルで書く。ステップ 4-1〜4-3 は、スクリプトをコミットしたことを完了の条件とする。必須の性質と記録は、`docs/dev/conventions/requirements_process.md` §4 の「Temporary scripts (`_checks/`)」に従う。テストはコミットしない。

#### ステップ 4-1：差分の範囲のスクリプト（AC-04・AC-05・AC-06・AC-07）

- [x] `_checks/diff_scope.sh` を書く。`git merge-base origin/main HEAD` と、比べるコミット（既定は `HEAD`）の差分を調べる。確かめは §7.2 に名前を挙げたものである。
  - 差分のファイルの一覧が、設計 §2.3 の表のファイル、`construction_test.go`、タスクのディレクトリに限られること。
  - 本番のファイルの差分の行が、設計 §3.1・§3.2 の変更の形（比べる相手、`responseCap` の引数と受け渡し、フィールドと構築関数、コメント）に限られること。
  - 9 つのテスト関数から、`t.Run` の呼び出し・表の行の名前・期待する結果が消えていないこと。
  - 要件 AC-07 の範囲（9 つのテスト関数、`limitsCases`、それらが使う `_test.go` の補助と表の型）の差分の行（消した行と足した行）が、次のどれかに限られること。つまり、表のほかの行と関数のほかの行は変えない。上限や大きさに関わる語（`maxResponseBytes`、`testResponseCap`、宣言のフィールドの名前、小さい上限の `GitHub` を作る補助の名前、行の名前で選ぶときのその名前）を含む行、コメントの行、波かっこや `else` だけの行、新しく足した関数や型の宣言の中の行である。範囲の外のテストのファイルの差分（常設のガード、`testmain_test.go` の説明、`test_helpers.go` の新しい補助）は、この確かめの対象としない。
  - 比べるコミットの本番のファイルで、要件 §1 の表の 12 の関数のそれぞれに、応答の長さを `g.responseCap`・`r.g.responseCap`・引数 `responseCap` のいずれかと比べる行があること（要件 AC-05 の、12 か所の判定がすべて上限と比べること。差分でなく、比べるコミットの状態を調べる）。
- [x] どの行をどの形として認めるかは、変更の小ささに見合う作りにし、Go の構文を完全に解析しない（設計 §7.4）。

#### ステップ 4-2：テストの側の範囲のスクリプト（AC-03・AC-09）

- [x] `_checks/test_scope.sh` を書く。`internal/fixprguard` のテストのファイル（`_test.go`、`test_helpers*.go`、`fixprguardtest/`）を調べる。確かめは §7.2 に名前を挙げたものである。
  - `setResponseCap` を呼ぶのが、ステップ 3-2 の小さい上限の `GitHub` を作る補助と `TestSetResponseCap` だけであること。
  - テストのファイルで `responseCap` に値を入れる箇所が、`setResponseCap` の中だけであること。
  - 設計 §3.6 の語（`maxResponseBytes`、`16 << 20` とその書き方の違い、`1 << 24`、`16777216`、`16 * 1024 * 1024`）の出現が、許す使い方に限られること。許す使い方は、上限を引数として渡す使い方（ステップ 1-2 の 2 か所と `TestSetResponseCap`）、`setResponseCap` の中の範囲の検査、`TestProductionResponseSizeCap` の入力、`TestResponseCapSources` が識別子の名前として書く文字列リテラル `"maxResponseBytes"` である。`//` で始まるコメントの行は調べない（コードの行の末尾のコメントは調べる対象に残る）。
  - 設計 §3.6 の、上限の大きさを受け取る補助（`padded`・`paddedPullBody`）の呼び出しが、大きさを `testResponseCap` か `maxLimitsBodyBytes` から作ること（`TestProductionResponseSizeCap` の中を除く）。語の検索は、16 MiB を作るすべての式（たとえば `testResponseCap` を何倍かにした式）を見つけるものではない。ステップ 4-1 の `test-lines` は語を含む行を許し、AC-10 の計測にはしきい値がないので、残りを機械で見つける確かめはない。残りは PR のレビューで見る。これは、承認済みの設計が AC-09 の確かめを語の検索（設計 §3.6・§7.4）と決めたことによる限界であり、本書で新たに決めたことではない。§7.1 の AC-09 の行にもこの限界を書く。
- [x] 許さない出現を見つけたときは、その箇所を表示して失敗する。

#### ステップ 4-3：計測のスクリプト（AC-10）

- [x] `_checks/measure.sh` を書く。設計 §7.5 の手順を実行する。引数は、前のコミットと、作業ツリーの外の出力のディレクトリである。
  - ビルドと実行の両方で `GOGC`・`GOMEMLIMIT`・`GOMAXPROCS`・`GOFLAGS`・`GORACE` を外す（`env -u`）。最初に `env -u GOFLAGS go env GOFLAGS` の出力を記録し、空でなければ止まる。
  - 作業ツリーに変更があれば止まる（「後」の木が `HEAD` と同じであることを保つため）。追跡していないファイルも変更として数える。
  - 前のコミットを `git archive` で、出力のディレクトリの下に `mktemp -d` で作ったディレクトリに展開し、前と後の木のそれぞれで、`go test -c -tags test` により `-race` 付きと `-race` なしのテストのバイナリを作る。
  - 4 つのバイナリを、それを作った木の `internal/fixprguard` を作業ディレクトリにして、`/usr/bin/time -l` の下で走らせる。1 巡は「前の `-race` 付き、後の `-race` 付き、前の `-race` なし、後の `-race` なし」の順で、これを 3 巡する。テストのバイナリが `0` 以外で終わったときは止まる。
  - 回ごとの最大常駐サイズと実時間、前と後のコミット、ビルドと実行のコマンドの行、それぞれの木での `go version`、`PATH` で最初に見つかる `git` の場所、OS と機械を出力する。
  - 出力のディレクトリは、存在を確かめたうえで、`CDPATH` を空にした `cd -P --` と `pwd -P` により絶対の物理パスに直し、作業ツリーの中かの判定、`mktemp -d` の場所、消す処理のすべてでその絶対パスを使う。作業ツリーの中かの判定は、文字列の前方一致でなく、出力のディレクトリから親を 1 つずつたどり、作業ツリーの根と同じディレクトリか（`test -ef`）で比べる（相対パス、シンボリックリンク、大文字と小文字の違い、`/System/Volumes/Data` のファームリンクで与えても、判定が外れないようにする）。
  - 出力のディレクトリが作業ツリーの中にあれば止まる。`mktemp -d` が失敗するか、出力のディレクトリの下の空でないパスを返さなければ止まる。消す処理は、`mktemp -d` が成功した後に初めて有効にする。
  - 終わったとき（途中で止まったときを含む）、スクリプトが `mktemp -d` で作ったディレクトリだけを消す（出力の記録は残す）。

#### ステップ 4-4：壊しての確かめ、実行、計測

- [x] 3 つのスクリプトをコミットしてから、各確かめが少なくとも 1 つの壊し方で失敗することを確かめ、§7.2 の壊しの記録に書く。
- [x] `diff_scope.sh` と `test_scope.sh` を、PR を作る前の `HEAD` で走らせる。出力と両方のコミット ID を §7.1・§7.2 に記録し、コミットする（`measure.sh` は作業ツリーに変更があると止まるので、計測の前にコミットしておく）。
- [x] 計測の前に、ほかの worktree のテストが走っていない空いた状態かを、人に尋ねて確かめる（`select-question`）。空いた状態になってから `measure.sh` を走らせる。1 回に 10 分前後かかるので、`long-run` などの時間の制限で止まらない方法で走らせる。
- [x] 計測の結果を §7.3 に記録する。前と後の間にマージで取り込んだ `main` の変更が `internal/fixprguard` のテストに触れたときは、その旨を添える（設計 §7.5）。要件 §1 の見込みと比べた所見を添えてよい。

**完了の条件:** §7 のすべての行に結果がある。`make test`・`make lint`・`make doc-guard` が通る。

### PR-1 作成ポイント: test-settable response cap, boundary tests, and measurement

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 4-1 / 4-2 / 4-3 / 4-4

**推奨タイトル**: `test(0165): fixprguard の応答の上限をテストから小さくし、上限のテストのメモリを減らす`

**レビュー観点**: 12 か所の判定と受け手のない関数がすべて GitHub の上限を使い、本番の上限は構築関数だけが入れること / 小さい上限を境界の行にだけ設定し、各読み取りの壊しての確かめがその判定で失敗したこと / 常設のガードと一時スクリプトの確かめの範囲 / 計測の前後の値と条件

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-2（信頼しない応答の 12 か所の判定の比べる相手の変更）、ステップ 1-4（AST の常設のガード）、ステップ 3-2（並行の読み取りの前に上限を設定する順序）という高リスクの手順を含む。高い役割のモデルより軽いモデルは、判定の一部を定数と比べたまま残す、境界の入力が前の段で拒否されているのに気付かない、何も調べずに通るガードを書く、といった誤りをしやすい。本番の上限と拒否の振る舞いは変わらず、ガードと壊しての確かめが判定の置き換えを確かめるので、`high` には当たらない

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1447
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1 マイルストーン

| マイルストーン | 成果物 | 完了の判定 |
|---|---|---|
| M1: 本番のコード | ステップ 1-1〜1-4 のコミット | 今のテスト（16 MiB の入力を作るものを含む）と `TestResponseCapSources` が通る |
| M2: 補助 | ステップ 2-1〜2-2 のコミット | `TestSetResponseCap` が通り、壊しての確かめの結果がコミットメッセージにある |
| M3: テスト | ステップ 3-1〜3-3 のコミット | `make test`・`make lint` が通り、8 つの判定と上限ちょうどの壊しての確かめの結果がコミットメッセージにある |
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
- **一時スクリプト:** `diff_scope.sh`（AC-04・AC-05・AC-06・AC-07）、`test_scope.sh`（AC-03・AC-09）、`measure.sh`（AC-10 の記録）。テストはコミットしない。壊しての確かめの結果は §7.2 に記録する。
- **後方互換:** `fixprguard` のサブコマンド・フラグ・出力・終了コード・プロトコル番号は変えない（要件 §4.4）。`cmd/fixprguard` のテストがそのまま通ることで確かめる。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| 境界の行の前の段の応答が 256 KiB を超え、境界の入力の段に届かないまま、同じ結果で通る | ステップ 3-2 で、8 つの判定を 1 つずつ戻す壊しての確かめをする。前の段で拒否されていれば、戻してもテストは失敗しないので気付ける |
| 本番の判定の一部が、定数やリテラルと比べたまま残る | `TestResponseCapSources` が `maxResponseBytes` の参照と受け手のない関数への引数を限る。`diff_scope.sh` の `cap-sites` が 12 の関数のそれぞれで上限と比べることを、`production-lines` が本番の差分の行の形を確かめる |
| 小さい上限の `GitHub` を作る補助の外から `setResponseCap` を呼び、読み取りと重なってデータ競合になる | `test_scope.sh` が呼ぶ箇所を限る。補助は作った直後、最初の読み取りより前に設定する（設計 §3.3） |
| 行の名前で選ぶ表で名前を書き間違え、その行が黙って 16 MiB で走る | ステップ 3-2 の、判定を `maxResponseBytes` との比べに戻す壊しての確かめは、行が 16 MiB で走るのと同じ状態を作るので、書き間違いに気付ける。上限ちょうどの行は、`>=` の壊しての確かめで気付ける。マージの後に行の名前を変えると、上限ちょうどの行（`size_at_limit`）は黙って 16 MiB で走りうる。これは受け入れる |
| 計測の値が、ほかの worktree のテストや機械の状態でぶれる | 人に空いた状態を確かめてから測り、前後を同じセッションで交互に測る（設計 §7.5）。閾値は置かない |
| `go env -w` で保存された `GOFLAGS` が、`-race` なしのつもりのバイナリに `-race` を入れる | `measure.sh` が最初に `GOFLAGS` が空であることを確かめ、空でなければ止まる |

日程のリスクは計測の時間である。4 つのバイナリを 3 回ずつ走らせるので、`-race` 付きの回（要件 §1 で約 63 秒）を含め、1 回の計測に 10 分前後かかる。

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 3-1 / 3-2 / 3-3 / 4-1 / 4-2 / 4-3 / 4-4）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

### 7.1 検証の表

| AC | 種類 | 確かめ | 実装 |
|---|---|---|---|
| AC-01 | test | ステップ 3-2 の表の 9 つのテスト関数の境界の行とサブテスト（`internal/fixprguard/threads_test.go::TestResponseSizeCap`、`mentions_test.go::TestPRMentionsErrors`、`limits_test.go::TestInteractionLimits`・`TestInteractionLimitsLists`、`trust_test.go::TestPermissionCause`、`review_state_test.go::TestReviewStateUnreadable`・`TestReviewStateReadBounds`、`write_test.go::TestAppendPRRejects`、`pr_state_test.go::TestReadBaseHead`） | ステップ 1-2・3-2 |
| AC-02 | test | `internal/fixprguard/threads_test.go::TestSetResponseCap` | ステップ 2-1・2-2 |
| AC-03 | static・test | static: `_checks/test_scope.sh` の `setter-callers`・`test-writes`（§7.2）と、`internal/fixprguard/construction_test.go::TestResponseCapSources`（本番のファイルで値を入れる箇所）。test: `internal/fixprguard/threads_test.go::TestProductionResponseSizeCap`（上限を渡さずに作った `GitHub` が 16 MiB で判定する）。CI の `-race` 付きの実行は参考 | ステップ 1-1・1-4・3-1・3-2・4-2 |
| AC-04 | static | `internal/fixprguard/construction_test.go::TestResponseCapSources`（本番のファイルで `responseCap` に値を入れるのは構築関数だけで、値は定数 `maxResponseBytes`。フィールドは非公開なので、`cmd/fixprguard` からは書けない）、`internal/pipeline/pipeline_test.go::TestFakesCarryBuildTag`（`setResponseCap` を置く `test_helpers.go` がビルドタグを持つ）、`_checks/diff_scope.sh` の `file-list`（`cmd/fixprguard` を変えていない） | ステップ 1-1・1-4・2-1・4-1 |
| AC-05 | static・test | static: `internal/fixprguard/construction_test.go::TestResponseCapSources`（`maxResponseBytes` の参照、受け手のない関数への引数、定義が 1 つでビルドタグのないファイルにあること）と、`_checks/diff_scope.sh` の `cap-sites`（12 の関数のそれぞれが上限と比べること）。test: `internal/fixprguard/threads_test.go::TestProductionResponseSizeCap`（`NewGitHub` の側）と AC-01 の行 | ステップ 1-1・1-2・1-4・4-1 |
| AC-06 | diff | `_checks/diff_scope.sh` の `file-list`・`production-lines`（§7.2） | フェーズ 1 |
| AC-07 | diff | `_checks/diff_scope.sh` の `file-list`・`test-names-kept`・`test-lines`（§7.2） | ステップ 3-2 |
| AC-08 | test | `internal/fixprguard/threads_test.go::TestProductionResponseSizeCap` | ステップ 3-1 |
| AC-09 | static | `_checks/test_scope.sh` の `size-words`（§7.2）。語の検索が見つけない 16 MiB の式は PR のレビューで読む（ステップ 4-2） | ステップ 3-2・4-2 |
| AC-10 | manual | `_checks/measure.sh` の出力を §7.3 に記録し、PR のレビューで読む | ステップ 4-3・4-4 |

`diff_scope.sh` と `test_scope.sh` の出力は、実行の後、`/runplan` が下の「実行の出力」に両方のコミット ID とともに書く。

#### 実行の出力

`diff_scope.sh` の出力（マージの基点 `b60d8f9b9e45b41a720aa4306e116fd4bea1ec5b`、比べるコミット `20d2f902e81defe28c1e10ca03b1611d06fea265`）:

````text
merge-base: b60d8f9b9e45b41a720aa4306e116fd4bea1ec5b
compared:   20d2f902e81defe28c1e10ca03b1611d06fea265
file-list done
production-lines done
test-names-kept done
test-lines done
cap-sites done
diff_scope: ALL PASS
````

`test_scope.sh` の出力（コミット `20d2f902e81defe28c1e10ca03b1611d06fea265` の作業ツリー）:

````text
setter-callers done
test-writes done
size-words done
test_scope: ALL PASS
````

### 7.2 一時スクリプトの記録

#### `_checks/diff_scope.sh`

- **スクリプト:** `docs/tasks/0165_fixprguard_test_response_cap/_checks/diff_scope.sh`。マージの基点と比べるコミットの間の差分の範囲と、比べるコミットの 12 か所の判定を確かめる。確かめる AC は AC-04（`cmd/fixprguard` を変えていないこと）・AC-05・AC-06・AC-07。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `file-list`: 差分のファイルが、許すファイルとタスクのディレクトリに限られる。
  - `production-lines`: 本番のファイルの差分の行が、許す変更の形に限られる。
  - `test-names-kept`: 9 つのテスト関数の `t.Run`・表の行の名前・期待する結果が消えていない。
  - `test-lines`: 要件 AC-07 の範囲（9 つのテスト関数、`limitsCases`、それらが使う `_test.go` の補助と表の型）の差分の行が、上限や大きさに関わる語（行の名前で選ぶときの名前を含む）を含む行、コメントの行、波かっこや `else` だけの行、新しく足した宣言の中の行に限られる。範囲の外のテストのファイルは対象としない。
  - `cap-sites`: 比べるコミットで、12 の関数のそれぞれが応答の長さを上限と比べる。
- **予定の実行:** PR を作る前、3 つのスクリプトをコミットした後。`/runplan` のエージェントが走らせる。PR を作った後に、確かめる範囲のファイルを変えたとき（`/fixpr` の変更を含む）は、変えた人がマージの前に走らせ直し、記録を置き換える。
- **壊しの記録:** 次のブロック。

````text
Commit checked: 94026d002d60a52b85240b7db6a5913e89af9332
Each breakage is a throwaway commit made with `git commit-tree` on HEAD (one
file changed, nothing checked out, no branch moved), passed to the script as
the compared commit.
file-list:           added cmd/fixprguard/extra.go
                     -> exit 1, FAIL file-list: unexpected file cmd/fixprguard/extra.go
production-lines:    added `var extra = 1` to limits.go
                     -> exit 1, FAIL production-lines: limits.go: +var extra = 1
test-names-kept:     renamed t.Run("at_cap") in TestResponseSizeCap
                     -> exit 1, FAIL test-names-kept: TestResponseSizeCap: names changed
                     changed an expected ErrResponseRejected to ErrInvalidInput there
                     -> exit 1, FAIL test-names-kept: TestResponseSizeCap: expected-result words changed
test-lines:          added `_ = 1` to threads_test.go outside any size word
                     -> exit 1, FAIL test-lines: threads_test.go: +	_ = 1
cap-sites:           changed `len(out) > g.responseCap` in queryPermission to `len(out) > 5`
                     -> exit 1, FAIL cap-sites: trust.go:queryPermission does not compare len(out) with a cap
unbroken HEAD:       exit 0
````

- **実行の記録:** PR を作る前の 1 回目。結果は合格。出力と両方のコミット ID は、§7.1 の「実行の出力」にある。
- **受け渡しのレビューの修正の後の確かめ:** `test-names-kept` の名前の正規表現が、`name:` を独立した行に書く表の行（`TestPRMentionsErrors` の 20 行、`limitsCases` の 9 行）に合わなかったので、`name: ` の前の `{` を求めない形に直した。修正の後のスクリプト（ブロブ `4ca1906406f7`）で、壊しの確かめを次のとおりに繰り返した。比べるコミットは、`git commit-tree` で作った使い捨てのコミットである。

````text
Script blob checked: 4ca1906406f72907661094d791ee4ce44e2e5a7c
test-names-kept:     renamed name: "issue_comments_response_over_max_bytes" in
                     TestPRMentionsErrors (a `name:` row on its own line)
                     -> exit 1, FAIL test-names-kept: TestPRMentionsErrors: names changed
                     renamed t.Run("at_cap") in TestResponseSizeCap
                     -> exit 1, FAIL test-names-kept: TestResponseSizeCap: names changed
unbroken tree:       exit 0, diff_scope: ALL PASS
````

- **マージ前の確かめ（ゲートの指摘の修正の後）:** 受け渡しのレビューの後に、`construction_test.go` と `diff_scope.sh` が変わったので、マージの前に繰り返した。`name:` の正規表現は、gofmt が揃える複数の空白（`name:    "..."`）の行にも合うようにした。スクリプトのブロブは `58bb04dad8d9`。比べるコミットは `38b7a4d655ed`、マージの基点は `b60d8f9b9e45` で、`diff_scope: ALL PASS`（終了コード 0）。壊しの確かめとして、`TestPRMentionsErrors` の揃えた行 `deadline_passed_at_repo` の名前を替えた使い捨てのコミットでは、`FAIL test-names-kept: TestPRMentionsErrors: names changed` で終了コード 1 になった。 main を取り込んだ後のマージゲートが、行頭に置いた行の名前（`TestReviewStateUnreadable` の `suites_continue` と、`TestReadBaseHead` の map のキー `repo`）を正規表現が拾わないと指摘したので、行頭の引用名も拾うように直した。直した後のスクリプトのブロブは `bf53dd6000a8`。比べるコミットは `7e8fde0e51c3`、マージの基点は `4744c2b8c88a` で、`diff_scope: ALL PASS`（終了コード 0）。壊しの確かめとして、この 2 つの名前を替えた使い捨てのコミットは、どちらも `FAIL test-names-kept: <関数>: names changed` で終了コード 1 になった。 PR レビューの指摘（小さいハンクの全行を許可していた規則）を直した後の `diff_scope.sh` は、変更行を 1 行ずつ判定する。スクリプトのブロブは `61e6befbe8f3`。比べるコミットは `6bd49ba938c8`、マージの基点は `4744c2b8c88a` で、`diff_scope: ALL PASS`（終了コード 0）。壊しの確かめは、修正の作業中にコピー上で行い、`t.Fatalf` を `t.Logf` に替える変更を上限設定の変更と同じハンクに入れると FAIL になった。 同じブロックが重複して入っていたのを取り除いた後の版で、取り除いた後も同じ結果になった。

#### `_checks/test_scope.sh`

- **スクリプト:** `docs/tasks/0165_fixprguard_test_response_cap/_checks/test_scope.sh`。テストのファイルで上限を変える箇所と、16 MiB の大きさの語の出現を確かめる。確かめる AC は AC-03・AC-09。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `setter-callers`: `setResponseCap` を呼ぶ箇所が、小さい上限の `GitHub` を作る補助と `TestSetResponseCap` だけである。
  - `test-writes`: テストのファイルで `responseCap` に値を入れる箇所が、`setResponseCap` の中だけである。
  - `size-words`: 設計 §3.6 の語の出現が、許す使い方だけである。
- **予定の実行:** PR を作る前、3 つのスクリプトをコミットした後。`/runplan` のエージェントが走らせる。PR を作った後に、テストのファイルを変えたとき（`/fixpr` の変更を含む）は、変えた人がマージの前に走らせ直し、記録を置き換える。
- **壊しの記録:** 次のブロック。

````text
Commit checked: 20d2f902e81defe28c1e10ca03b1611d06fea265
Each breakage appends one function to threads_test.go in the work tree, runs
the script, and restores the file.
setter-callers:      _ = g.setResponseCap(5) in TestBrkA
                     -> exit 1, FAIL setter-callers: threads_test.go in TestBrkA
test-writes:         g.responseCap = 5 in TestBrkB
                     -> exit 1, FAIL test-writes: threads_test.go in TestBrkB
size-words:          _ = 16 << 20 in TestBrkC; _ = maxResponseBytes in TestBrkD;
                     _ = padded(5) in TestBrkE
                     -> each exit 1, FAIL size-words: threads_test.go in the function
function end:        a multi-line function ended, then `var _ = maxResponseBytes` at
                     package level
                     -> exit 1, FAIL size-words: threads_test.go in the package-level line
unbroken tree:       exit 0
````

- **実行の記録:** PR を作る前の 1 回目。結果は合格。出力と両方のコミット ID は、§7.1 の「実行の出力」にある。
- **受け渡しのレビューの修正の後の確かめ:** パッケージ直下の一致の行で、関数名の欄が空になり、`read` が連続するタブを 1 つにまとめて、一致した行が `cat -v` を通らなかったので、関数名の欄に `<top>` を出し、`FAIL` の行全体を `cat -v` に通す形に直した。修正の後のスクリプト（ブロブ `6be56d79be5b`）で、壊しの確かめを繰り返した。

````text
Script blob checked: 6be56d79be5bab89aa1eb03bc7a619348f1f0825
Each breakage appends to threads_test.go in the work tree, runs the script,
and restores the file.
package level:       `var _ = maxResponseBytes // <ESC>[31mred` after the last function
                     -> exit 1, FAIL size-words: threads_test.go:346 in <top>: ... ^[[31mred
setter-callers:      _ = (&GitHub{}).setResponseCap(5) in TestBrkA
                     -> exit 1, FAIL setter-callers: threads_test.go in TestBrkA
test-writes:         g.responseCap = 5 in TestBrkB
                     -> exit 1, FAIL test-writes: threads_test.go in TestBrkB
size-words:          _ = 16 << 20 in TestBrkC
                     -> exit 1, FAIL size-words: threads_test.go in TestBrkC
unbroken tree:       exit 0, test_scope: ALL PASS
````

- **マージ前の確かめ（ゲートの指摘の修正の後）:** スクリプト（ブロブ `6be56d79be5b`）を、コミット `38b7a4d655ed` の作業ツリーで繰り返し、`test_scope: ALL PASS`（終了コード 0）。 main を取り込んだ後は、スクリプトのブロブ `6be56d79be5b` を、比べるコミット `7e8fde0e51c3`、マージの基点 `4744c2b8c88a` で繰り返し、`test_scope: ALL PASS`（終了コード 0）。 PR レビューの指摘（`construction_test.go` 全体を除外していた `NOCONS`）を直した後の `test_scope.sh` は、同ファイルを検査対象に戻し、`TestResponseCapSources` の中と `capConstName` の定義行だけを許可する。スクリプトのブロブは `83a23c0386f6`。比べるコミットは `6bd49ba938c8`、マージの基点は `4744c2b8c88a` で、`test_scope: ALL PASS`（終了コード 0）。壊しの確かめは、修正の作業中にコピー上で行い、別の関数に `responseCap` への代入を足すと FAIL になった。

#### `_checks/measure.sh`

- **スクリプト:** `docs/tasks/0165_fixprguard_test_response_cap/_checks/measure.sh`。変更の前後のテストのバイナリの最大常駐サイズと実時間を測る。確かめる AC はない（AC-10 の記録を作る）。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `goflags-empty`: 保存された `GOFLAGS` が空である。
  - `clean-tree`: 作業ツリーに変更がない。
  - `test-exit`: どのテストのバイナリも `0` で終わった。
  - `record-format`: `/usr/bin/time -l` の出力から、最大常駐サイズと実時間を読めた。
  - `out-dir`: 物理パスに直した出力のディレクトリが作業ツリーの外にある。作業ツリーの中のディレクトリを、相対パス、シンボリックリンク、大文字と小文字を変えた綴り、`/System/Volumes/Data` から始まるパス、`CDPATH` を設定したうえでの相対パスのそれぞれで与えて、止まることを確かめる。
  - `cleanup`: 終わった後（途中で止まったときを含む）に、`mktemp -d` で作ったディレクトリが残らず、それ以外のパスを消さない。
- **予定の実行:** PR を作る前、`diff_scope.sh` と `test_scope.sh` の記録をコミットした後。人が空いた状態を確かめた後に、`/runplan` のエージェントが走らせる。
- **壊しの記録:** 次のブロック。

````text
Commit checked: 94026d002d60a52b85240b7db6a5913e89af9332
Stops exit with 2. The checks before the builds run with the real go; the
test-exit and cleanup breakages put a fake `go` first on PATH that writes a
test binary exiting 1 (or, for the cleanup, fails the build).
goflags-empty:       GOENV file holding GOFLAGS=-v
                     -> exit 2, STOP goflags-empty
clean-tree:          an untracked file in the work tree
                     -> exit 2, STOP clean-tree
out-dir:             `.`, `docs`, a symlink to docs, the work tree's path with
                     another letter case, /System/Volumes/Data<path>/docs, and
                     `docs/tasks` with CDPATH naming another directory that has
                     docs/tasks
                     -> each exit 2, STOP out-dir ... is inside the work tree
test-exit:           fake test binary exiting 1
                     -> exit 2, STOP test-exit: before-race exited 1 in round 1
record-format:       a copy of the script with the resident-size pattern changed,
                     fake test binaries exiting 0
                     -> exit 2, STOP record-format: no resident size for before-race
cleanup:             build failure (fake go) leaves only the pre-existing sibling
                     file in the output directory; a copy of the script without
                     its trap line leaves the measure.* directory behind
healthy parse:       fake test binaries exiting 0 with the real script print the
                     round=... lines (the parsed sizes are the fake's own)
````

- **実行の記録:** PR を作る前の 1 回、コミット `09cb4f92141b` で実行。出力は §7.3。

### 7.3 計測の記録

前のコミットは `b60d8f9b9e45`（`git merge-base origin/main f32603373`、最初の実装のコミットの直前の `main`）、後のコミットは `09cb4f92141b`（計測時の head）。`measure.sh` の出力（全文）:

````text
go env GOFLAGS (GOFLAGS unset): ''
before: b60d8f9b9e45b41a720aa4306e116fd4bea1ec5b
after:  09cb4f92141b1cc7af5a5137cc947572b55fd769
before go version: go version go1.27.1 darwin/arm64
after go version:  go version go1.27.1 darwin/arm64
first git on PATH: /Library/Developer/CommandLineTools/usr/bin/git
os: Darwin 27.2.0 arm64; machine: Apple M3 Pro
build: env -u GOGC -u GOMEMLIMIT -u GOMAXPROCS -u GOFLAGS -u GORACE go test -c -tags test [-race] -o <bin> ./internal/fixprguard
run:   env -u GOGC -u GOMEMLIMIT -u GOMAXPROCS -u GOFLAGS -u GORACE /usr/bin/time -l -o <file> <bin>  (cwd: internal/fixprguard of the tree)
round=1 variant=before-race max_rss_bytes=1221132288 real_s=67.75
round=1 variant=after-race max_rss_bytes=792707072 real_s=54.70
round=1 variant=before-norace max_rss_bytes=315031552 real_s=27.70
round=1 variant=after-norace max_rss_bytes=168542208 real_s=30.07
round=2 variant=before-race max_rss_bytes=1094090752 real_s=56.47
round=2 variant=after-race max_rss_bytes=817823744 real_s=56.96
round=2 variant=before-norace max_rss_bytes=319684608 real_s=27.86
round=2 variant=after-norace max_rss_bytes=184467456 real_s=30.36
round=3 variant=before-race max_rss_bytes=1177632768 real_s=55.45
round=3 variant=after-race max_rss_bytes=813039616 real_s=58.10
round=3 variant=before-norace max_rss_bytes=313786368 real_s=29.11
round=3 variant=after-norace max_rss_bytes=178192384 real_s=30.32
measure: DONE
exit=0
````

所見（閾値なし）: 最大常駐サイズの 3 回の範囲は、`-race` 付きで前 1.09〜1.22 GB、後 0.79〜0.82 GB、`-race` なしで前 0.31〜0.32 GB、後 0.17〜0.18 GB だった。要件の見込み（`-race` 付き約 0.49 GB、`-race` なし約 0.15 GB）より後の値は大きく、前との差（`-race` 付きで約 3 割減、`-race` なしで約 4 割減）は見込みより小さい。実時間は `-race` 付きで前 55〜68 秒、後 55〜58 秒、`-race` なしで前 28〜29 秒、後 30 秒で、ほぼ変わらない。前と後の間に `main` は進んでいない（マージの基点は同じ）。

`-race` 付きの後の値が見込みより大きい理由は、この計測だけでは分からない。`-race` 付きの前の値も、要件定義の時の計測（約 0.97 GB）より大きく、機械の状態の違いがありうる。`-race` なしでは、後と前の比（約 0.56）が見込みの比（約 0.49）に近い。語の検索が見つけない 16 MiB の式が残っていないかは、PR のレビューで読む。


## 8. 成功基準 (Success Criteria)

- **機能:** §7.1 のすべての AC の確かめが通り、その結果が記録されている。
- **品質:** `make test`・`make lint`・`make doc-guard` が通る。加えたテストと変えたテストの壊しての確かめの結果が、コミットメッセージにある。
- **セキュリティ:** 本番の上限は 16 MiB のままで、本番のビルドに上限を変える経路がない（AC-04・AC-05・AC-08）。上限を超えた応答の拒否のしかたは変わらない（AC-06）。
- **効果:** 前後の計測の値が §7.3 にある（AC-10。閾値は置かない）。

## 9. 次のステップ (Next Steps)

- 本計画の承認の後、`/runplan 0165` で PR-1 を実装する。
- PR-1 のマージの後、issue #1408 は開いたまま残るので、`/runpr` の案内に従って閉じる。

## 変更履歴

- 2026-12-17 承認（isseis、#1434）
