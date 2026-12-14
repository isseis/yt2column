# 要件定義書：fixprguard の応答の上限をテストから小さくできるようにし、上限を確かめるテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-14 |
| Review date | 2026-12-15 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`internal/fixprguard` の応答の上限 `maxResponseBytes` をテストから小さい値に変えられるようにすること、本番の上限を保つこと、上限を確かめるテストの入力を小さくすること、効果を測って記録することについての要件を定義する。

**背景:**

`internal/fixprguard` は、`gh` の出力として受け取る GitHub の応答を信頼しない。応答の上限として定数 `maxResponseBytes = 16 << 20`（16 MiB）を持つ（`internal/fixprguard/threads.go:25-26`）。この値と応答の長さを、次の 12 か所で比べている。上限を超えたときの結果は、それぞれの関数が返すものである。

| 箇所 | 関数 | 上限を超えたときの結果 |
|---|---|---|
| `internal/fixprguard/github.go:138` | `(*GitHub).Head` | 番兵 `ErrResponseRejected` |
| `internal/fixprguard/github.go:176` | `(*GitHub).prViewString` | 番兵 `ErrResponseRejected` |
| `internal/fixprguard/github.go:227` | `(*GitHub).currentPRDigits` | 番兵 `ErrResponseRejected` |
| `internal/fixprguard/pr_state.go:78` | `(*GitHub).ReadBaseHead` | 種類 `BaseHeadRejected` |
| `internal/fixprguard/relay_pr.go:113` | `(*GitHub).relayPRConditions` | 番兵 `ErrResponseRejected` |
| `internal/fixprguard/trust.go:145` | `(*GitHub).queryPermission` | 原因 `CauseRejectedResponse` |
| `internal/fixprguard/limits.go:249` | `parseLimitsResponse` | 種類 `UnverifiableOutputForm` |
| `internal/fixprguard/write.go:263` | `postedCommentID` | 番兵 `ErrResponseRejected` |
| `internal/fixprguard/threads.go:193` | `graphqlData` | 番兵 `ErrResponseRejected` |
| `internal/fixprguard/review_state.go:615` | `(*reviewReader).readUser` | 種類 `UnreadableLimit` |
| `internal/fixprguard/review_state.go:650` | `(*reviewReader).restGet` | 種類 `UnreadableLimit` |
| `internal/fixprguard/review_state.go:914` | `(*reviewReader).readRuns` | 種類 `UnreadableLimit` |

上限は定数なので、上限の境界を確かめるテストは 16 MiB の大きさの入力を作る。2026-12-14 の時点で、次の 9 つのテスト関数がそのような入力を作る（`maxResponseBytes` を参照するテストと、その表を使うテストを `grep` で調べた）。行番号は関数の先頭と、入力を作る行である。

- `TestResponseSizeCap`（`internal/fixprguard/threads_test.go:147`、`:153`・`:160`）
- `TestPRMentionsErrors`（`internal/fixprguard/mentions_test.go:551`、`:642`）
- `TestInteractionLimits`（`internal/fixprguard/limits_test.go:256`）と `TestInteractionLimitsLists`（同 `:280`）。どちらも表 `limitsCases`（同 `:103`）を使い、入力はその `:215` で作る。
- `TestPermissionCause`（`internal/fixprguard/trust_test.go:264`、`:289`）
- `TestReviewStateUnreadable`（`internal/fixprguard/review_state_test.go:397`、`:438`）
- `TestReviewStateReadBounds`（`internal/fixprguard/review_state_test.go:552`、`:618`）
- `TestAppendPRRejects`（`internal/fixprguard/write_test.go:774`、`:851`）
- `TestReadBaseHead`（`internal/fixprguard/pr_state_test.go:71`、`:102`・`:127`）

これらのテストが確かめる上限の境界は、読み取りによって異なる。`TestResponseSizeCap`（`List`、`graphqlData` を通る）と `TestReadBaseHead` は、上限ちょうどの受け入れと上限＋1 の拒否の両方を確かめる。ほかは上限を超えた入力の拒否だけを確かめる。`Head`・`currentPRDigits`・`relayPRConditions`・`postedCommentID` の上限を確かめるテストはない。

タスク 0156 は、`internal/fixprguard` のテストのメモリを調べた（[0156 実装計画書](../0156_local_test_without_race/03_implementation_plan.md) §7.4）。ヒープの生きたデータの大半は、上限の大きさの入力だった。テストのコードだけでは入力を小さくできず、本体の上限をテストから変えられるようにする必要があると記録した。0156 は `TestMain` で `debug.SetGCPercent(10)` を呼び（`internal/fixprguard/testmain_test.go:31`）、手元の `make test` を `-race` なしにした。`-race` 付きの実行は、CI のテストのジョブと `make test-race` に残っている（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。

要件定義の際（2026-12-14）に、今の `main`（`1f39921218d1`）で `internal/fixprguard` のテストのバイナリを `/usr/bin/time -l` の下で 1 回ずつ走らせた。下の表の右の列は、上の 9 つのうち `TestResponseSizeCap` 以外の 8 つを `-test.skip` で除いた実行である。本番の上限の大きさで確かめるテストを 1 つ残す、変更の後の形に近づけるためである。結果は次のとおりである（参考の値）。

| 実行 | パッケージ全体 | 8 つのテスト関数を除いた場合 |
|---|---|---|
| `-race` 付き | 最大常駐サイズ 973209600 バイト・実時間 62.98 秒 | 490569728 バイト・67.97 秒 |
| `-race` なし | 308609024 バイト・30.29 秒 | 152338432 バイト・30.56 秒 |

上限の大きさの入力を 1 つのテストに減らすと、最大常駐サイズは `-race` 付きでも `-race` なしでもおよそ半分に下がる見込みである。実時間には差が見えない。

対応 issue: [#1408](https://github.com/isseis/yt2column/issues/1408)（関連: [#1363](https://github.com/isseis/yt2column/issues/1363)、タスク 0156）

**本書の記述範囲:** 本書は、テストから変えられる上限の値の範囲、本番の上限が変わらないこと、上限を確かめるテストが確かめる内容、本番の上限の大きさで確かめるテスト、効果の計測と記録を定める。上限をテストから変える仕組み（構造体のフィールド、ビルドタグ、パッケージの変数など）、テストで使う小さい上限の値、本番の上限の大きさで確かめる代表の読み取りの選び方は `02_architecture.md` で決める（[design_handoff.md](design_handoff.md)）。

**issue #1408 で決めたこと:**

- **決める対象:** `maxResponseBytes` を、テストから小さい値に変えられるようにするかどうか。issue は、変える場合の利点（テストの入力が小さくなり、メモリと時間が減る見込み）と負担（本体のコードにテストのための経路が増えること、本番の上限の値そのものを確かめるテストが別に必要になること）を挙げている。
- **上限を確かめるテストを削除したり弱めたりしない:** 0156 の §7.4 の判断のとおり、上限そのものを確かめるテストなので、入力を小さくするためにテストを削除したり、確かめる境界を減らしたりしない。

**要件定義の際に決めたこと（2026-12-14）:**

- **進め方:** 通常の進め方（`full`）をとる。人が推奨のとおりに選んだ。`fixprguard` の本体のコードを変えるので、簡易な進め方の除外に当たると判断したためである。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** 簡易な進め方の除外に当たると判断した。要件定義の手順の「Excluded changes」（`docs/dev/conventions/requirements_process.md`）は、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）の変更として「`fixprguard` の変更」を挙げる。本タスクは本番の上限を変えないが、信頼しない応答を検査するコードに手を入れる。ADR: なし。
- **上限をテストから変えられるようにする:** 変える。人が推奨のとおりに選んだ。上の計測で、`-race` 付きの最大常駐サイズが約 0.48 GB、`-race` なしで約 0.16 GB 下がる見込みがある。複数の worktree で並行して作業するときのメモリの不足（#1363）に効く。本体に増えるのはテストのための経路 1 つで、範囲も `internal/fixprguard` の中に収まる。ADR: なし（1 つのパッケージのテストの経路の中で閉じ、ほかのタスクや部品を縛らない）。
- **範囲は `maxResponseBytes` だけにする:** 人が推奨のとおりに選んだ。issue の範囲である。`maxDigestBytes`（8 MiB、`internal/fixprguard/changes.go:26`）も大きい入力を作るテスト（`TestChangeCaps`・`TestFinishStopsWhenBuildChecksRewrite`）を持つ。しかし、それらは git の作業ツリーに実際のファイルを書くテストで、仕組みが別なので含めない。ADR: なし。
- **本番の上限の大きさで確かめるのは、代表の読み取り 1 つにする:** 人が推奨のとおりに選んだ。読み取りの種類ごとに本番の上限の大きさで確かめると、メモリはあまり減らない。かといって、定数がそのリテラルと等しいことを確かめるテストは、`CLAUDE.md` の「Testing Strategy」が禁じている。そこで、上限を変えずに作った `GitHub` の代表の読み取り 1 つが、本番の上限の大きさの境界で受け入れと拒否を分けることを確かめる。代表の読み取りは `GitHub` の 2 つの構築関数の一方しか通らないので、両方が 1 か所の定義から上限を得ることを AC-05 で求める。これは代表を 1 つにする決定から導いたことであり、人には尋ねていない。PR のレビューで確かめる点として挙げる。ADR: なし。
- **効果は前後を測って記録し、合否の閾値を置かない:** 人が推奨のとおりに選んだ。1 回ごとの値のぶれが大きく（上の表でも、テストを除いた実行のほうが実時間が長い）、閾値で合否を決めると判定が不安定になるためである。ADR: なし。
- **小さい上限で確かめる境界は、今のテストが確かめている境界に限る:** issue は今のテストの入力を小さくすることを求めており、上限のテストを増やすことは求めていない。そこで、§1 のとおり今のテストが読み取りごとに確かめている境界（上限ちょうどの受け入れ、上限＋1 の拒否）を、小さい上限で同じように確かめることを求める。上限を確かめるテストのない読み取りに、新しくテストを足すことは求めない。それらの読み取りも同じ上限と比べることは AC-05 が求め、その確かめ方は実装計画書で決める。issue の範囲から導いたことであり、人には尋ねていない。PR のレビューで確かめる点として挙げる。ADR: なし。
- **本番のバイナリからは上限を変えられないことを要件にする:** 人が推奨のとおりに選んだ。上限は信頼しない応答に対する防御なので、外から緩められる経路を作らない。ADR: なし（ADR-0015 の守りを変えない、という確認であり、決定を変えない）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- `internal/fixprguard` のテストが、上限の境界を確かめるために 16 MiB の入力を作らずに済むようにし、テストのバイナリのメモリを減らす。
- 本番の `fixprguard` の応答の上限（16 MiB）と、上限を超えた応答の拒否のしかたを変えない。

### 2.2. スコープ (In Scope)

- `maxResponseBytes` と比べている §1 の表の 12 か所の判定で使う上限を、テストから 16 MiB より小さい値に変えられるようにする。
- §1 の 9 つのテスト関数が確かめる上限の境界を、小さい上限で確かめるように変える。
- 本番の上限の大きさで境界を確かめるテストを 1 つ置く。
- 変更の前後で `internal/fixprguard` のテストのメモリと実時間を測り、記録する。

### 2.3. スコープ外 (Out of Scope)

- **`maxResponseBytes` 以外の上限:** `maxDigestBytes`（`internal/fixprguard/changes.go:26`）、`maxTargetFileBytes`・`maxTargetReadBytes`（`internal/fixprguard/ignored.go:82-83`）、`maxRelayResultBytes`（`internal/fixprguard/relay_result.go:36`）。理由は §1 の「範囲は `maxResponseBytes` だけにする」のとおりである。
- **ほかのパッケージの同名の上限:** `internal/ghci` の `maxResponseBytes`（`internal/ghci/ghci.go:49`）と、`internal/llm` のアダプタの上限（`llmhttp.MaxResponseBytes`、`internal/llm/llmhttp/llmhttp.go:26`）。issue の範囲の外であり、0156 の調査の対象でもなかった。
- **`cmd/fixprguard` の実行器の出力の上限:** `ghMaxOutput`（32 MiB、`cmd/fixprguard/main.go:41-43`）などは変えない。
- **メモリの合否の閾値:** 置かない（§1）。
- **テストの構造の変更:** 偽物の `git`・`gh` を子のプロセスとして起動するテストの作りは変えない（0156 §7.4 の判断）。
- **上限のテストのない読み取りへのテストの追加:** `Head`・`currentPRDigits`・`relayPRConditions`・`postedCommentID` に上限の境界のテストを足すこと、上限を超えた入力の拒否だけを確かめているテストに上限ちょうどの受け入れを足すことは求めない（§1 の「小さい上限で確かめる境界は、今のテストが確かめている境界に限る」）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: テストから応答の上限を小さくできる

テストのコードは、`internal/fixprguard` の GitHub の応答の上限を、16 MiB より小さい値に変えられる。

**Acceptance Criteria**:
- **AC-01**: テストのコードが上限を 16 MiB より小さい値 N に変えたとき、§1 の 9 つのテスト関数が確かめている読み取りのそれぞれで、16 MiB の上限で今確かめている境界と同じ境界が N でも成り立つ。上限ちょうどの受け入れを今確かめている読み取りでは、長さ N の応答は上限による拒否を受けない。上限を超えた入力の拒否を確かめている読み取りでは、N を超える長さの応答は上限による拒否を受け、その結果は §1 の表の「上限を超えたときの結果」と同じである。
- **AC-02**: 上限を設定する経路は、1 以上 16 MiB 以下の値を受け入れる。テストのコードが 1 未満の値、または 16 MiB を超える値を上限にしようとしたとき、上限を設定する経路はその値を拒否し、上限は変わらない。上限を 16 MiB より大きくする経路はない。拒否をどう示すか（エラーを返す、テストを失敗させるなど）は設計で決める。
- **AC-03**: 上限を変えたテストは、同じテストのバイナリの中で並行に走るほかのテストの上限を変えない。上限を変えないテストは 16 MiB の上限で動く。

#### F-002: 本番の上限を変えない

本番の `fixprguard` の応答の上限は 16 MiB のままで、外から変えられない。

**Acceptance Criteria**:
- **AC-04**: `test` ビルドタグなしでビルドされる `internal/fixprguard` と `cmd/fixprguard` のコード、すなわち `make install-fixprguard`（`Makefile:78`）が入れる `fixprguard` に入るコードには、応答の上限を変える経路がない。つまり、上限を設定する公開の関数・メソッド・フィールドがなく、上限を変えるフラグ・環境変数・設定の値を読まない。上限を設定できるのは、`_test.go` のファイルか `test` ビルドタグのファイルだけである。
- **AC-05**: 上限を変えたテストの中の読み取りでは、§1 の表の 12 か所の判定はすべて、そのテストが設定した上限と比べる。上限を変えないテストの読み取りと本番の読み取りでは、12 か所の判定はすべて 16 MiB（16777216 バイト）と比べる。16 MiB の値は本体のコードの 1 か所で定義し、`GitHub` を作るどの構築関数（`NewGitHub`・`NewGitHubWithoutReviewer`、`internal/fixprguard/github.go:38`・`:53`）を通っても、上限はその値から得る。その定義は、`test` ビルドタグの有無で変わらない。上限を確かめるテストのない読み取り（`Head`・`currentPRDigits`・`relayPRConditions`・`postedCommentID`）も、この基準に含まれる。
- **AC-06**: 本体のコード（`internal/fixprguard` のファイルのうち、`_test.go` でも `test` ビルドタグのファイルでもないもの）の差分は、次の 3 つに限られる。1 つ目は、§1 の表の 12 か所の判定が、テストから変えられる上限と比べるようにすること。2 つ目は、上限を持つ場所から 12 か所の判定まで上限を渡す変更（関数の引数や呼び出し元の変更を含む）と、`maxResponseBytes` を名指すコメントの更新である。3 つ目は、上限を持つ場所を加え、どの構築関数を通っても AC-05 の 1 か所の定義からその上限を得るようにすることである。テストから上限を設定する経路そのものは、AC-04 のとおり `_test.go` か `test` ビルドタグのファイルに置き、本体のコードには置かない。受け入れる応答の形、拒否に対応する番兵、停止や読めないことの種類は変わらない。

#### F-003: 上限を確かめるテストを小さい入力で走らせる

上限の境界を確かめるテストは、小さい上限で同じ境界を確かめる。本番の上限の大きさで確かめるのは、代表の 1 つだけにする。

**Acceptance Criteria**:
- **AC-07**: §1 の 9 つのテスト関数とその表・補助の関数の差分は、次の 3 つに限られる。上限を小さい値に変えること、上限の大きさの入力を小さい上限に合わせた大きさにすること、そしてその 2 つに伴う補助の関数の変更である。テスト関数・サブテスト・表の行を削除せず、それぞれが期待する結果（受け入れ、または拒否とその番兵や種類）も変えない。
- **AC-08**: AC-07 で小さい上限に変えるテストとは別に、テストのコードが上限を変えないときの代表の読み取り 1 つについて、長さ 16777216 バイトの応答が上限による拒否を受けず、長さ 16777217 バイトの応答が上限による拒否を受けることを確かめるテストが 1 つある。
- **AC-09**: 変更の後、`internal/fixprguard` のテストのうち、長さ 16 MiB 以上の応答や出力を作るのは、AC-08 のテストだけである。`maxDigestBytes` など、スコープ外の上限のテストは数えない。

#### F-004: 効果を測って記録する

変更の前後で `internal/fixprguard` のテストのメモリと実時間を測り、効果を記録する。

**Acceptance Criteria**:
- **AC-10**: 変更の前と後のそれぞれで、`internal/fixprguard` のテストのバイナリの最大常駐サイズと実時間を、`-race` 付きと `-race` なしの両方で測る。測った値、測ったコミット、コマンドを実装計画書に記録する。合否の閾値は置かない。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- 効果は AC-10 の記録で示す。合否の閾値は置かない（§1）。
- 計測は、ほかの worktree のテストが走っていない、空いた状態で行う（0156 と同じ条件）。

### 4.2. セキュリティ (Security)

- 条件付きのガイド（`docs/dev/security.md`）は適用しない。本タスクの変更は製品の機能ではなく、開発ツール `fixprguard` のテストの経路であり、`docs/dev/security.md` の適用の条件（`yt-dlp` の起動、API キー、キャッシュ、LLM への送信、信頼しない文字列の埋め込み）のどれにも当たらないためである。
- **信頼しない入力の境界:** 本タスクは、GitHub の応答という信頼しない入力の境界のうち、大きさの上限の判定に触れる。境界の要件は次のとおりで、どれも今と変わらない。
  - **大きさの上限:** 本番では 16 MiB（16777216 バイト）。超えた応答は、今と同じ番兵や種類（§1 の表の「上限を超えたときの結果」）で拒否する（AC-01・AC-05・AC-06）。
  - **受け入れる形と読む要素:** 変えない（AC-06）。
- 本番のバイナリから上限を緩める経路を作らない（AC-04）。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の守りは変わらない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- 並行に走るテストの間で上限の設定が混ざらない（AC-03）。

### 4.4. 互換性 (Compatibility)

- `fixprguard` のサブコマンド・フラグ・出力・終了コード・プロトコル番号を変えない。

### 4.5. 保守性 (Maintainability)

- 上限の境界のテストを小さい上限で書けるので、§1 の表の判定を足すときも、16 MiB の入力を作らずに済む。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
- `CLAUDE.md` の「Testing Strategy」に従う。定数がそのリテラルと等しいことを確かめるテストを置かない。テストを加えたら、対象の振る舞いを壊すとそのテストが失敗することを確かめ、そのことをコミットメッセージに書く。
- テスト関数やサブテストを削除する場合は、`CLAUDE.md` の「Deleting a test is a claim that must be checked」に従う。ただし、AC-07 は削除をしない前提である。
- 外部のライブラリを加えない（`CLAUDE.md` の「Dependencies」）。

## 6. 用語集 (Glossary)

- 用語は `docs/translation_glossary.md` と統一する。
- **応答の上限:** `internal/fixprguard` が GitHub の 1 つの応答として受け入れるバイト数の最大値。今は定数 `maxResponseBytes`（16 MiB）である。
- **上限による拒否:** 応答の長さが応答の上限を超えたために、読み取りがその応答を受け入れないこと。返す番兵や種類は読み取りごとに決まっており、本タスクでは変えない。
- **番兵:** 呼び出し側が `errors.Is` で区別するための、パッケージレベルのエラーの値（`docs/translation_glossary.md`）。
- **最大常駐サイズ:** プロセスが実行中に使った物理メモリの最大値（maximum resident set size）。macOS では `/usr/bin/time -l` が `maximum resident set size` として出す（0156 要件定義書 §6）。

## 変更履歴

- 2026-12-15 承認（isseis、#1420）
