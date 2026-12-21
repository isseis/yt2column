# 実装計画書：PR を作るコマンドで手動の PR レビューの要否を判定し、人のレビューより前に済ませる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-21 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** 承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、作成コマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）が PR を開くときに手動の PR レビューの要否を判定し、(A) 先行して頼む、(B) 人に確かめる、(C) 頼まない、のどれかで進むようにする（F-001〜F-007）。`/runpr` の流れは変えない（F-008）。

**実装方針:**

-   **設計の契約を写す:** 判定のツールの `review-records request-decision` の入出力と読み替えの表（設計 3.2）、Part B の 3 か所の追加（設計 3.1）、(A)・(B) の手順と止まるか渡すかの表（設計 3.3）、記録の行の形（設計 3.4）、PR の説明の節（設計 3.5）、`/fixpr` の作成コマンドの宣言（設計 3.6・3.7）、ハーネスの `subagent-role` の `high`（設計 3.9）は、設計のとおりにする。本書は、それをどの順に、どのファイルで作り、何で確かめるかを決める。手順の文の言い回し、エラーの文、テストの表の行は、書くときに決める。
-   **PR は 3 つにする（1.2 の 1 つ目）:** PR-1 は判定のツールのコードとそのテスト、PR-2 は部品の文書（ハーネス、`local-cli-review.md`、`fixpr.md`）、PR-3 は共有の手順と文書の追随である。PR-3 の手順は `origin/main` から作った `request-decision` を走らせるので、PR-1 が `main` に入った後でなければ動かない（設計 8 章）。PR の順はこれを守る。
-   **今の振る舞いを変えない部品を先に入れる:** PR-1 と PR-2 は、どの呼び出し元からもまだ呼ばれない部品を足すだけで、今のコマンドの振る舞いを変えない。振る舞いが変わるのは PR-3 からである。
-   **ADR の食い違いの文は、直した PR ごとに消す:** 設計の PR が ADR-0013・0015・0046・0055 に足した、#1233 を指す食い違いの文は、`docs/dev/conventions/adr.md` の「Discrepancy statements」に従い、その食い違いを直した PR で消すか、残る部分を述べる文に書き直す（1.2 の 6 つ目）。
-   **`fixprguard` のコードは変えない:** プロトコル番号は上がらない（設計 1.1）。ツールの入れ直しも必要ない。

### 1.1. 既存コード調査結果

コミット `c7211606a330` で読んだ。設計の `file:line` を確かめたコミット `9cc1306e86b9` からこのコミットまでの変更は、ADR と設計書だけである（`git diff --stat 9cc1306e86b9 c7211606a330`）。そのため、設計が挙げるコマンドの文書の行番号は、今もそのまま当たる。

**判定のツール（PR-1）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `internal/decide/review_records.go:1-13` | `review-records` の冒頭の契約と使い方の一覧（9 つのモード） | `request-decision` の使い方と契約（入力、出力の 2 行、読み替えの表、要否の判定の記録の行の形、失敗）を足す（ステップ 1-1） |
| `internal/decide/review_records.go:636-647` | `rrFailOut`。モードごとの安全側の出力 | `request-decision` は失敗で何も出さない（設計 3.2）。既定の分岐（`""`）に当たるので、変えずに済むかを実装で確かめる |
| `internal/decide/review_records.go:664-689` | `evalReviewRecords` のモードの振り分け | `request-decision` の分岐を足す |
| `internal/decide/review_records.go:699-741` | `rrCoverage`。`loadBranch`・`loadHarnessPatterns`・`judgedSince`・`judgeSeen` で「見た」を数える | `request-decision` の「見た」の数え方は、この経路をそのまま使う（`LAST_REVIEWED` = `none`）。数え方の規則は変えない |
| `internal/decide/review_records.go:79` | 中身のないコミット（親が 1 つで差分がない）を見たコミットに数える | `R` が `coverage` を無効にしない根拠（設計 1.2）。テストで (C) の `seen` を作るのに使う（1.2 の 3 つ目） |
| `internal/decide/review_records.go:1877-1930` | `loadHarnessPatterns`。`origin/main` の「Harness model mapping」の表全体を確かめ、`high` の役割のパターン（`Launch` を問わず、`-` を除く）を集める | `<MODEL>` の照合に、このパターンを使う。表が読めないときは、ツールの失敗とする |
| `internal/decide/fixpr_route.go:148-179` | `readFactsFile`。呼び出し元が書いたファイルを、通常のファイルか、大きさの上限を確かめて読む | `<REPLY>` のファイルを、同じ確かめで読む。共通の関数にするかは実装で決める |
| `internal/strictjson/strictjson.go:111` | `Object.CollectOnly`。ほかの項目、繰り返した項目、後ろの余分な値を拒む | 答えの形の確かめに使う（要件 4.2） |
| `.claude/commands/_lib/decide-launcher.sh:49-63` | `EXTRACT_PATHS` に `internal/strictjson` がすでにある | 起動スクリプトは変えない |
| `internal/decide/test_helpers.go:48`・`:129` | `newRepoFixture` と `inv`。一時の git リポジトリで判定のツールを呼ぶ補助 | `request-decision` のテストに使う。新しい補助のファイルは作らない |
| `internal/devscripts/review_records_test.go` | 起動スクリプトを通して `coverage` の規則を細かく確かめるテスト | 変えない。数え方の規則はここが確かめている |

**部品の文書（PR-2）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `.claude/commands/_lib/harness.md:51` | 操作の一覧の `subagent-role`。役割は `standard` と `low` | 役割 `high` と、その用途を足す（ステップ 1-5） |
| `.claude/commands/_lib/harness-claude.md` の「7. subagent-role」 | `Agent` に `model` を渡して起動する | `high` の行を足す |
| `.claude/commands/_lib/harness-antigravity.md:248-288` | `swarm` で、作業ツリーを変えない形で起動する | `high` は定めず、起動できないと書く |
| `.claude/commands/_lib/local-cli-review.md:30-60` | 入力 BASE・SCOPE・SUMMARY・CROSS_CHECK・RECORD | 任意の入力 FIXER・GUARD・ROOT・BEGIN_HEAD を足す（ステップ 1-6）。呼び出し元の表への追加は PR-3 で行う（1.2 の 5 つ目） |
| `.claude/commands/fixpr.md:41-62` | 「The `/runpr` declaration」 | 並べて「The creating-command declaration」を足す（ステップ 1-7） |
| `.claude/commands/fixpr.md:505-579` | Phase 1 の振り分けの案内。直接実行だけで、案内として示す | 宣言付きの実行では決まりとして使い、起動の形を決める |
| `.claude/commands/fixpr.md:1181-1280` | Phase 6。書き直す前に編集上の訂正の段落の数だけを `--jq` で数える | 残す行を 3 種類にし、種類ごとに数える（ステップ 1-8） |
| `internal/devguard/fixpr_docs_test.go:616` | `TestFixprPhase6CountFilter` | 3 種類の数え方に合わせる |
| `internal/devguard/fixpr_docs_test.go:1191` | `TestLocalReviewGuard`。Entry 5 の GUARD の配線を確かめる | 同じ形のテストを `local-cli-review.md` の GUARD に足す |

**共有の手順と文書の追随（PR-3）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `.claude/commands/_lib/task-pr-handoff.md:243-499` | Part B。step 2.6（`:271`）、step 3（`:293`）、step 4（`:490`）、step 5（`:494`）、step 6（`:498`） | step 2.8・step 3 の追加・step 4.5 を足し、step 5・6 を流れの後に移す（ステップ 2-2） |
| `.claude/commands/_lib/task-pr-handoff.md:75` | 「Authorization」 | (A)・(B) の操作を足す |
| `.claude/commands/mkreq.md:39-46` | 「Authorization」の段落 | (A)・(B) の操作を足す（ステップ 2-3） |
| `.claude/commands/mkarch.md:179`・`mkplan.md:237`・`runplan.md:301-303` | 報告の項目 | 判定の結果と (A) の結果を足す |
| `.claude/commands/_lib/pr-review-escalation.md:7-19`・`:24`・`:58-110`・`:166-167` | 冒頭、入力の PR、基準 4 の関門の一覧、「Procedure」の手順 3 | 設計 2.2 の行のとおりに直す（ステップ 2-5）。基準 1〜3・5 と手順 1・2 は変えない |
| `.claude/commands/runpr.md:2033-2034` | 依頼のコメントを投稿してよいのは step 4 だけ、という文 | 投稿してよい場所に `_lib/pr-review-request.md` を足す。`runpr.md` のほかの文は変えない |
| `.claude/commands/_context.md:466`・`:467`・`:471` | 「Rejected mentions」「Guard tool」の行、「PR reviewers」の説明文 | (A) の手順を足す |
| `.claude/commands/fixpr.md:168-176` | 「Convergence policy」の、依頼するのは `runpr.md` の step 4 だけ、という文 | 作成コマンドの (A) を足す |
| `internal/devguard/review_mention_docs_test.go:60`・`:167`・`:260` | `postingSections`、`TestPostingPathsCheckMention`、`TestPostingCommandsInventory`（依頼の投稿は 1 か所だけ） | 設計 7.3 のとおり広げる（ステップ 2-6） |
| `internal/devguard/review_records_test.go:32`・`:170`・`:203`・`:268`・`:372` | `TestDecideToolCallForm`・`TestReviewRecordsCallSite`・`TestRecordLinePrefixesDistinct`・`TestRecordCommitsCheckMention`・`TestFixprRouteCallSite` | 前の 4 つを広げる。`TestFixprRouteCallSite` は変えない |
| `internal/devguard/local_cli_callers_test.go:245` | `TestLocalCLIReviewCallers` | 呼び出し元を足す |
| `internal/devguard/fixpr_docs_test.go:387` | `TestFixprguardCallSites` | `pr-state`・`wait --posted-request` の場面の割り当てに `_lib/pr-review-request.md` を足す |
| `cmd/fixprguard/docs_test.go:525` | `TestDocumentedInvocationsParse` | 文書の一覧に `_lib/pr-review-request.md` を足す |
| `CLAUDE.md:276`・`:315-340` | 「Claude Commands」の、作成コマンドが PR を開いて止まること、`/runpr` だけが依頼すること、PR を作成した後の変更をマージの前のクロスチェックが見ること | 新しい流れに合わせる（ステップ 3-1） |
| `docs/dev/guides/review_system.md:12-26` | 全体像の水準の事実を変える PR は同じ PR で直す、という決まり | PR-3 で直す（ステップ 3-1） |
| `docs/dev/conventions/requirements_process.md:467-485` | 編集上の訂正の段落の `<書いた手順>` の値 | `手動の PR レビューの依頼` を足す（ステップ 2-7） |

**変えないもの:** `fixprguard` のコード（`cmd/fixprguard`・`internal/fixprguard`）、判定のツールの今のモード、chief と staff（`internal/chief`）、`runpr.md` の手順、`decide-launcher.sh`。設計 2.2 のとおりである。

**型の作り方:** 本タスクは、具体の型で振る舞いを分ける設計を持たない。`request-decision` の答えの形は、`strictjson` の読み取りの結果を関数の中で使うだけで、パッケージの外に型を出さない。そのため、作り方を 1 つに限る確かめは必要ない。

### 1.2. 計画の際に決めたこと（2026-12-21）

-   **PR を 3 つに分ける:** PR-1 は判定のツールの `request-decision`、PR-2 は部品の文書（ハーネスの `subagent-role` の `high`、`local-cli-review.md` の入力、`fixpr.md` の作成コマンドの宣言と Phase 6）、PR-3 は共有の手順（`_lib/pr-review-request.md` と Part B）と文書の追随（`CLAUDE.md`、ガイド、用語集、ADR の残りの食い違いの文）とする。
    -   理由: `review_system.md` は、ADR-0013 の決定 2 により、手順を変える PR と同じ PR で直す必要がある。`CLAUDE.md` と `fixprguard_guide.md` は、(A) の確かめの手順の定義の一致（設計 1.2）の対象である。そのため、文書の追随を別の PR にすると、手順の PR のマージから文書の PR のマージまで、エージェントが読む `CLAUDE.md` が古い流れを述べたままになる。また、その文書の PR は (A) になってもスレッドを処理せずに人に渡るので、実地の確かめにも使えない。判定のツールを部品の文書から分けるのは、Go のコードとそのテストを、手順の文書と別にレビューできるようにするためである。
    -   採らなかった案: 文書の追随を PR-4 に分ける案は、上の古い期間ができ、PR-4 も実地の確かめに使えない。
    -   ADR: なし。PR の分け方はこのタスクの中で閉じるためである。
-   **実地の確かめ（設計 7.4）は、後の PR で観察する:** (B) の問いが chief に「質問で停止」として現れることは、PR-3 を開くときに観察する。PR-3 を開くときは、`origin/main` の `pr-review-escalation.md` がまだワーカーの答えを返さないので、設計 3.2 のとおり必ず (B) になる。(A) の全体（依頼、待機、作成コマンドの宣言付きの `/fixpr`、依頼の結果の記録のコミット、追記）は、PR-3 のマージの後に (A) になった最初の PR で、人が観察する。結果は、人が作る新しい issue に記録する（9 章）。
    -   理由: (A) になるかはワーカーの判定で決まり、確かめの手順の定義の一致の対象のファイルを変える PR は、(A) でもスレッドを処理しない。確かめのために PR を作ると、CodeRabbit の割り当てと PR が 1 つ余分にかかる。タスク 0166 も、条件に当たる PR が最初に現れたときに人が観察し、結果を issue に記録した。
    -   採らなかった案: 確かめ用の PR を作って (A) を通す案は、割り当てと手間が余分にかかる。
    -   ADR: なし。確かめの進め方はこのタスクの中で閉じるためである。
-   **`request-decision` のテストは `internal/decide` に置く:** 設計 7.1 のとおり、`internal/decide/review_records_test.go` に表駆動のテストを足し、今の `newRepoFixture` で一時のリポジトリを作る。(C) の `seen` は、範囲に中身のないコミットだけがあるブランチで作る。(A) の `unseen` は、範囲に中身のあるコミットがあるブランチで作る。
    -   理由: `coverage` の細かい規則のテスト（`internal/devscripts/review_records_test.go`）は起動スクリプトを通すもので、`request-decision` の表の各行を確かめるには重い。`ALL` と `PARTIAL` を作るのに必要なのは、中身のないコミットを見たコミットに数える規則（`internal/decide/review_records.go:79`）だけである。数え方の規則そのものは、今のテストが確かめている。
    -   ADR: なし。
-   **`criteria` の繰り返した数は、答えの形でないとする:** `criteria` に同じ数が 2 回以上あるときは、`malformed` として (B) にする。並びの順は問わず、記録の行では小さい順に並べる。
    -   理由: 繰り返しを 1 つにまとめて読むのは、形の合わない答えを直して読むことになる（要件 AC-07、CLAUDE.md の「Reject, don't normalize」）。設計の「1〜5 の数の配列」は繰り返しを決めていないので、ここで決める。
    -   ADR: なし。設計 3.2 の答えの形の細部であり、決定を変えないためである。
-   **設計 8 章の 4 つ目（実地の確かめ）は、実装のフェーズにしない:** 実装のフェーズは設計 8 章の 1〜3 に合わせて 3 つにする。4 つ目は変更を持たないので、9 章の次のステップに置く。
    -   ADR: なし。
-   **`local-cli-review.md` の呼び出し元の表への追加は PR-3 で行う:** PR-2 は入力だけを足す。
    -   理由: `TestLocalCLIReviewCallers` は、呼び出し元の一覧と表と実際の呼び出しが合うことを確かめる。呼び出す側の `_lib/pr-review-request.md` は PR-3 で足すので、PR-2 で表に足すとテストが落ちる。
    -   ADR: なし。
-   **ADR の食い違いの文を PR ごとに直す:** PR-1 は ADR-0013 の食い違いの文から判定のツールを外し、PR-2 は ADR-0055 の文を消し、ADR-0013 と ADR-0015 の文を残る部分を述べる形に書き直す。PR-3 は、残りの文（ADR-0013・0015・0046）を消す。
    -   理由: `docs/dev/conventions/adr.md` の「Discrepancy statements」は、食い違いを直した PR がその文を消すか、残る部分を述べる文に書き直すと定める。
    -   ADR: なし。決定を変えない編集上の訂正である。

### 1.3. 用語

用語は、設計と `docs/translation_glossary.md` による。本書の「`R`」は要否の判定の記録のコミット、「`D`」は Part B の step 2.6 が返す push するコミットである（設計 2.3）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 部品の準備（PR-1・PR-2）

設計 8 章の 1 つ目である。どの呼び出し元からもまだ呼ばれない部品を足し、今のコマンドの振る舞いは変えない。

#### ステップ 1-1: `review-records request-decision` のモード

**変更するファイル:** `internal/decide/review_records.go`、同じパッケージの新しいファイル（`request-decision` の処理を置く。名前は実装で決める）

-   [ ] `review_records.go` の冒頭の使い方の一覧と契約に、`request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>` を足す。契約は、引数の組み合わせ、`<REPLY>` のファイルの読み方、答えの形、読み替えの表、出力の 2 行、要否の判定の記録の行の形、失敗のときに何も出さないこと、を設計 3.2 と 3.4 のとおりに書く（AC-06・AC-07・AC-24）。
-   [ ] `evalReviewRecords` に分岐を足し、処理を実装する。
    -   引数: `<WORKER>` は `ran` か `not-run`。`ran` のとき `<REPLY>` は空でないパス、`<MODEL>` は記録の行を壊す字を含まないモデル ID、`not-run` のとき `<REPLY>` は空、`<MODEL>` は `none`。`<HEAD>`・`<PLAN>`・`<SIDE>` は `coverage` と同じ確かめにする。ほかの組み合わせは失敗とする。受け入れる `<MODEL>` の字の規則は契約に書く。
    -   `<REPLY>`: `readFactsFile` と同じ確かめ（通常のファイルか、大きさの上限）で読み、`strictjson` で 3 つの項目だけを持つ 1 つのオブジェクトとして読む。読めないファイルはツールの失敗、読めたが形でない答えは `malformed` とする。
    -   `<MODEL>` の照合: `loadHarnessPatterns` の `high` のパターンと照合する。当たらなければ、表の 1 行目と同じく (B)・`not-run` とし、記録の行の `criteria` と `model` を `none` にする（設計 3.2）。表が読めないときは、ツールの失敗とする。
    -   読み替え: 設計 3.2 の表を上の行から当てる。`criteria` の繰り返しは `malformed` とする（1.2 の 4 つ目）。「見た」は、`criteria` に 4 を含まない `request` のときだけ、`rrCoverage` と同じ経路（`LAST_REVIEWED` = `none`、`<PLAN>`、`<SIDE>`）で数える。数える段の失敗は表の 7 行目（(A)・`unseen`）にし、それより前の段の失敗はツールの失敗にする。どこまでを「数える段」とするかは契約に書く。
    -   記録の行: `<START12>` は `Invocation.OriginMain` と `<HEAD>` の分岐点、`<END12>` は `<HEAD>` の先頭 12 文字とする。分岐点を求められなければ、ツールの失敗とする。行の接頭辞 `Manual PR review decision: ` は、ツールが行を作るのに使う、パッケージの外へ出す定数にする。PR-3 のガードのテストがそれを読む（ステップ 2-6）。
-   [ ] Go の識別子、コメント、文字列はすべて英語で書く。

**完了の条件:** `make fmt`・`make test`・`make lint` が通る。今の `review-records` のモードのテストを変えずに通す。

#### ステップ 1-2: `request-decision` のテスト

**変更するファイル:** `internal/decide/review_records_test.go`

-   [ ] 設計 3.2 の表の各行について、その行だけが当たる入力を作り、出力の 1 行目（結果と `cause`）と 2 行目（記録の行）を確かめるテストを足す（AC-06・AC-07・AC-24）。8 つの行をすべて含める。(C) の `seen` と (A) の `unseen` は、1.2 の 3 つ目のブランチで作る。
-   [ ] 答えの形のテストを足す。余分な項目、足りない項目、繰り返した項目、`decision` の値の外れ、`criteria` の範囲の外の数・数でない値・繰り返した数、`reason` が文字列でないとき、JSON の後ろの余分な文字を含める（AC-07）。
-   [ ] `<MODEL>` が `high` のパターンに当たらないときに (B)・`not-run` になり、記録の行の `criteria` と `model` が `none` になることを確かめる（AC-07）。
-   [ ] 引数のテストを足す。`<WORKER>`・`<REPLY>`・`<MODEL>` の合わない組み合わせ、記録の行を壊す字を含む `<MODEL>`、読めない `<REPLY>`（ないファイル、通常のファイルでないもの、上限を超えるもの）が、標準出力に何も出さずに失敗することを確かめる。
-   [ ] 同じ `skip` の答えで `<SIDE>` が `heavy` でも `light` でも (C) になること、つまり PR の種類で (A) に決まらないことを確かめる（AC-05）。
-   [ ] 数える段だけが失敗する入力を作り、(A)・`unseen` になることを確かめる（AC-06）。どの入力がその段だけを失敗させるかは、実装で確かめる。
-   [ ] 各テストについて、確かめる行や確かめを外して落ちることを確かめ、コミットメッセージに書く（CLAUDE.md の「Testing Strategy」）。

**完了の条件:** `make test`・`make lint` が通る。

#### ステップ 1-3: 判定のツールの文書と ADR の食い違いの文

**変更するファイル:** `.claude/commands/_lib/decide-tool.md`、`CLAUDE.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/adr/0013-review-setup.md`

-   [ ] `decide-tool.md` の冒頭のサブコマンドの説明に、要否の判定の読み替え（`review-records request-decision`）を足す（設計 2.2）。
-   [ ] `CLAUDE.md` の「Declare, don't infer」の判定のツールの例外の範囲に、`request-decision` が読むワーカーの答えのファイルを足す（設計 2.2）。範囲、理由、境界（形でない答えは (B) にして直さない、`reason` は出力しない）の 3 つを、今の項目と同じ形で書く。
-   [ ] `package_reference.md` の `internal/strictjson` の行の使うパッケージに `internal/decide` を足し、`internal/decide` の行に `request-decision` を書く。
-   [ ] ADR-0013 の食い違いの文（`docs/dev/adr/0013-review-setup.md:181`）から判定のツール（`internal/decide`）を外し、残るコマンドの定義だけを述べる文にする（1.2 の 7 つ目）。編集上の訂正として、コミットメッセージの訂正の行と PR の説明に記録する（`docs/dev/conventions/adr.md`）。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 1-4: PR-1 の確かめ

-   [ ] グリーンゲート（`make test && make lint`）、`make doc-guard`、`make deadcode` を通す。
-   [ ] PR-1 の説明に、PR-1 だけでは何も `request-decision` を呼ばず、振る舞いが変わらないことを書く。

**完了の条件:** 上の 3 つが通る。

### PR-1 作成ポイント: decide request-decision mode

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `feat(0168): 判定のツールに手動の PR レビューの要否の読み替えを足す`

**レビュー観点**: 読み替えの表の 8 行が設計 3.2 の順で当たり、各行がその行だけの入力のテストで固定されていること / 答えの形の確かめが繰り返しや余分な項目を直さずに (B) にすること / 「数える段」の失敗だけが (A) になり、それより前の失敗は何も出さないこと / 記録の行が決まった値だけからでき、`<MODEL>` の字を拒むこと

**実装モデル要件**: high

**判定理由**: ステップ 1-1 は、ADR-0013 のレビューの関門の一部となる、信頼しないワーカーの答えの読み取りと読み替えの規則で、mkplan の panel-mode の引き金（関門の手順）に当たる。軽いモデルでは、形でない答えを直して読んだり、数える段の失敗を (C) に倒したりして、関門を弱めるおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 1-5: ハーネスの `subagent-role` の `high`

**変更するファイル:** `.claude/commands/_lib/harness.md`、`.claude/commands/_lib/harness-claude.md`、`.claude/commands/_lib/harness-antigravity.md`

-   [ ] `harness.md` の操作の一覧の `subagent-role`（`:51`）に、役割 `high` と用途（作成コマンドの宣言付きの `/fixpr` の Triage と Fix、`/runplan` の (A) の CLI の指摘のトリアージと修正）を足す。`standard` もこの `/fixpr` に使いうることを足す。モデル ID を確かめないことを書く（設計 3.9、AC-13）。
-   [ ] `harness.md` の「OpenCode Fallback Rules」の 7 が、今のとおり既定のサブエージェントを使うことを読み、`high` について足す必要があれば足す。
-   [ ] `harness-claude.md` の「7. subagent-role」に、`high` は「Harness model mapping」の `(Claude Code, high)` の `Model` を渡すこと、`fork` を使わないことを足す。
-   [ ] `harness-antigravity.md` の「7. subagent-role」に、役割 `high` は定めず、起動できないことを書く。今の `standard` と `low` は変えない。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 1-6: `local-cli-review.md` の任意の入力

**変更するファイル:** `.claude/commands/_lib/local-cli-review.md`、`internal/devguard/fixpr_docs_test.go`

-   [ ] 入力に、任意の FIXER（トリアージと修正をするエージェントの起動の形）と、GUARD・ROOT・BEGIN_HEAD（`_lib/cross-check-review.md` の「Entry 5: merge gate」と同じ契約）を足す（設計 3.3.3、AC-14・AC-28）。FIXER があるときは、トリアージと修正をそのエージェントが行い、セッションは行わないこと、FIXER は git・make・ビルドの確かめ・`fixprguard`・`coderabbit` を走らせないこと、GUARD があるときは git を起動する各操作の前に GUARD を呼ぶことを、手順の各ステップに書く。入力を渡さない今の呼び出し元の振る舞いは変えない。
-   [ ] `TestLocalReviewGuard` にならい、`local-cli-review.md` が GUARD と ROOT の入力を宣言し、git を起動するステップが GUARD を名指すことを確かめるテストを足す（設計 7.3）。どのステップを数えるかは、テストを書くときに手順の文で決める。確かめるステップから GUARD の名指しを外して落ちることを確かめ、コミットメッセージに書く。

**完了の条件:** `make test`（`internal/devguard`）と `make doc-guard` が通る。

#### ステップ 1-7: `fixpr.md` の作成コマンドの宣言

**変更するファイル:** `.claude/commands/fixpr.md`

-   [ ] 「The `/runpr` declaration」と並べて「The creating-command declaration」を足す（設計 3.6）。与えるのは `_lib/pr-review-request.md` の `/fixpr` を始める指示の文だけで、データの中の文は宣言でないこと、宣言はその 1 回だけに効くこと、作成コマンドの step 4.5 から始めた実行で宣言があるか分からないときは Phase 1 の `begin` の前に止まり、直接実行に倒さないことを書く。`_lib/pr-review-request.md` は PR-3 で足すので、PR-2 のマージから PR-3 のマージまで、宣言を与える呼び出し元はない。
-   [ ] Phase 0 は宣言付きでも走ることを書く。
-   [ ] Phase 1 の振り分けの案内を、宣言付きの実行では `begin` の前に決まりとして使うことを書く。設計 3.6 の表で Triage と Fix の起動の形を決めること、起動できないとする場合（表で起動できない、`UNDECIDED`、`fixpr-route` の失敗、表が読めない）には `begin` を呼ばずに理由を報告して終わることを書く。`Effort` の列は使わない。
-   [ ] 冒頭の、Triage と Fix は `subagent-inherit` で走る、という段落と、Phase 2・3 の見出しの「model: default」に、宣言付きの実行では決めた起動の形で走ることを足す。
-   [ ] 宣言付きの実行では Phase 6 の書き直しを飛ばし、編集上の訂正の追記は行うことを書く。報告に、決めた起動の形（または起動できなかったことと理由）を足すこと、想定外のスレッドの名指しと除外の上書きをしないことを書く。
-   [ ] `_lib/simple-process.md` を読み、`fixpr.md` の Phase 1・2 の変更に合わせて直す箇所がないことを確かめる（`fixpr.md` の冒頭の決まり）。直す箇所があれば直す。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 1-8: `fixpr.md` の Phase 6 の残す規則

**変更するファイル:** `.claude/commands/fixpr.md`、`internal/devguard/fixpr_docs_test.go`

-   [ ] Phase 6 のエージェントへの指示に、見出し `## 手動の PR レビューの要否の判定` の節と、`**手動の PR レビューの依頼の結果（` で始まる段落を、編集上の訂正の段落と同じくそのまま残すことを足す（設計 3.7、H-09）。
-   [ ] 書き直す前の数の確かめを、編集上の訂正の段落の先頭の行、この見出しの行、この段落の先頭の行の 3 種類に分け、種類ごとに今の本文と本文のファイルを比べる形にする。`--jq` は 1 回の呼び出しで 3 つの数だけを出し、本文を出さない。どれか 1 種類でも本文のファイルのほうが少なければ、書き直さずに報告に示す。
-   [ ] `TestFixprPhase6CountFilter` を、3 種類の数を出す形に合わせる。本文を出さず数だけを出すこと、3 種類を別に数えることを確かめる。数え方の 1 種類を外して落ちることを確かめ、コミットメッセージに書く。

**完了の条件:** `make test`（`internal/devguard`。`jq` が要る）と `make doc-guard` が通る。

#### ステップ 1-9: ADR の食い違いの文と PR-2 の確かめ

**変更するファイル:** `docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0015-untrusted-review-threads.md`、`docs/dev/adr/0055-harness-independent-commands.md`

-   [ ] ADR-0055 の食い違いの文（`:76`）を消す。ADR-0013 の文（`:181`）を、ハーネスと `local-cli-review.md` を外して残る部分を述べる形に書き直す。ADR-0015 の文（`:96`）から「`fixpr.md` には作成コマンドの宣言がない」を外す。どれも編集上の訂正として記録する（1.2 の 7 つ目）。
-   [ ] `docs/dev/guides/review_system.md` を読み、PR-2 の変更で正しくなくなる記述がないことを確かめる。PR-2 は呼び出し元のない部品だけを足すので、直す箇所はない見込みである。あれば直す。
-   [ ] グリーンゲートと `make doc-guard` を通す。
-   [ ] PR-2 の説明に、宣言を与える `_lib/pr-review-request.md` は PR-3 で足すので、PR-2 だけでは振る舞いが変わらないことを書く。

**完了の条件:** グリーンゲートと `make doc-guard` が通る。

### PR-2 作成ポイント: fixpr creating-command declaration and fixer launch

**対象ステップ**: 1-5 / 1-6 / 1-7 / 1-8 / 1-9

**推奨タイトル**: `docs(0168): 作成コマンドの宣言付きの /fixpr と、ファイルを直すエージェントの起動を足す`

**レビュー観点**: 宣言があるか分からないときに直接実行へ倒さず、`begin` の前に止まること / 起動の形の表が設計 3.6 のとおりで、表にない場合に起動できないとして止まること / `local-cli-review.md` の GUARD が git を起動する各操作の前にあり、FIXER が git やビルドを走らせないこと / Phase 6 の数え方が 3 種類を別に数え、本文を出さないこと

**実装モデル要件**: high

**判定理由**: ステップ 1-7・1-8 は、信頼しないスレッドを処理する `/fixpr` の守り（ADR-0015）と、直すモデルの割り当てを変える手順で、mkplan の panel-mode の引き金（関門の手順）に当たる。軽いモデルでは、宣言が分からないときに直接実行へ倒したり、起動できないときにセッションのモデルで直したりする文を書くおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: 共有の手順（PR-3）

設計 8 章の 2 つ目である。`request-decision` が `main` にある（PR-1 のマージの後）ことを前提にする。

#### ステップ 2-1: `_lib/pr-review-request.md`

**変更するファイル:** `.claude/commands/_lib/pr-review-request.md`（新規）

-   [ ] 新しい共有の手順書を英語で書く（CLAUDE.md の「Document language」の (b)）。次の節を持たせ、各節の中身は設計の該当の節のとおりにする。
    -   入力（Part B が渡すもの: COMMAND、TASK_DIR、`D`、run identifier など）。
    -   要否の判定（設計 3.2）: `origin/main` の版の `pr-review-escalation.md` の「Procedure」を、PR なし、LAST_REVIEWED = `none`、HEAD = `D`、FINDINGS = `none` で走らせること、手順と基準とプロンプトを `origin/main` から読むこと、`<WORKER>` を `pinned-worker` の結果から宣言し理由の文を読み分けないこと、`request-decision` の呼び出し（`_lib/decide-tool.md` の 3 行）と読み方、止まるとき（AC-05〜AC-09）。
    -   記録の行（設計 3.4）: 要否の判定の記録の行は判定のツールの契約にあることを示し、依頼の結果の記録の行の形と値、作るときと作らないとき、作り方（`review-begin`・`review-check`・`review-push`、メンションの確かめ）、最新の行の読み方（AC-24・AC-25・AC-28）。
    -   PR の説明の節（設計 3.5）: Part B の step 3 が書く節の見出しと中身、PR を開いた後の追記の段落（`append-pr` だけ、`@` と `<` を含めない、メンションの確かめ）、(A) の CLI の修正の編集上の訂正の段落（AC-22・AC-23・AC-25）。
    -   (A) の依頼の前の確かめと投稿（設計 3.3.1）: `origin/main` の `_context.md` から読む値、1 回の `pr-state`、head の一致と 1 回だけの読み直し、`gh pr comment <number> --body "<post-request>"` による 1 件の投稿と `<posted-id>`、fork の PR の扱い（AC-10・AC-11・AC-15・AC-29）。
    -   待機（設計 3.3.2）: `wait --for chosen-review` の呼び出しの形、`runpr.md` の「Reading `wait`」に従う読み方、フォアグラウンドでの繰り返し（AC-12）。
    -   完了した後（設計 3.3.3・3.6）: 確かめの手順の定義の一致（分岐点とのバイト列の比較、指示ファイルと `.claude/` の下のファイルの足し・変え・消し）、作成コマンドの宣言を与える `/fixpr` を始める指示の文、`/runplan` で修正があるときのローカルの CLI レビューの入力（BASE・FIXER・GUARD・ROOT・BEGIN_HEAD・RECORD `return`）、報告（AC-13・AC-14・AC-16）。
    -   止まるか渡すか（設計 3.3.4 の表と、その後の 4 つの項目）（AC-17〜AC-19）。
    -   (B) の問い（設計 3.3.5）（AC-20・AC-21）。
    -   報告の形（設計 4 章）。
-   [ ] 投稿する節（依頼のコメントの投稿の節と、`append-pr` の節）と、記録のコミットを作る節に、**Mention check.** の段落を、今の手順書と同じ形で置く（ステップ 2-6 のテストが読む）。
-   [ ] `fixprguard` の呼び出しは、`--protocol` を含めて `runpr.md` と `fixpr.md` の今の形で書く。番号は今の `main` の値である（プロトコル番号は上がらない）。

**完了の条件:** `make doc-guard` が通る（ステップ 2-6 のテストを含む）。

#### ステップ 2-2: `_lib/task-pr-handoff.md` の Part B と認可

**変更するファイル:** `.claude/commands/_lib/task-pr-handoff.md`

-   [ ] step 2.6 の後に step 2.8 を足す。`_lib/pr-review-request.md` の要否の判定を走らせ、出力の 2 行目で `R` を `git commit --allow-empty` で作り、`R` の親がちょうど 1 つで `D` であること、ツリーが `D` と同じであることを確かめて `D` を `R` に置き換える。確かめが通らないときと判定で止まるときは、push せずに止まる（設計 3.1、AC-01・AC-03）。
-   [ ] step 3 に、step 2.8 を走らせた実行では、push の直前に `HEAD` が `R` と違えば今の立て直しをせずに止まる規則を足す。PR の本文の最後に要否の判定の節を置くこと（step 2.8 を走らせた実行だけ）、「push の直前の判定」の行には step 2.6 が返したコミットを書くことを足す（設計 3.1）。
-   [ ] step 4 の後に step 4.5 を足し、`_lib/pr-review-request.md` の (A)・(B) の手順を呼ぶ。step 5 の知らせと step 6 の報告を、step 4.5 が止まらずに終わった後に移す。止まったときは、`_lib/pr-review-request.md` の報告をする（AC-02）。
-   [ ] Part A の step 3 の、既存の PR があるときに止まる規則を変えないことを確かめる（AC-04）。
-   [ ] 「Authorization」に、その PR に限って、設計 3.8 の「認可」の操作を足す（AC-27）。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 2-3: 作成コマンドの定義

**変更するファイル:** `.claude/commands/mkreq.md`、`.claude/commands/mkarch.md`、`.claude/commands/mkplan.md`、`.claude/commands/runplan.md`

-   [ ] `mkreq.md` の「Authorization」の段落に、(A)・(B) の操作を足す（AC-27）。
-   [ ] 4 つのコマンドの報告に、要否の判定の結果と (A) の結果を足す。手順は Part B に任せ、書き写さない（要件 4.5）。
-   [ ] `mkplan.md` の step 5〜6 と step 8.5 は `_lib/simple-process.md` が使うので、変えるときは `simple-process.md` を読み合わせる（`mkplan.md` の冒頭の決まり）。報告の step 11 だけを変える見込みである。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 2-4: `local-cli-review.md` の呼び出し元

**変更するファイル:** `.claude/commands/_lib/local-cli-review.md`

-   [ ] 冒頭の呼び出し元の一覧と RECORD の表に、`_lib/pr-review-request.md`（RECORD `return`）を足す（AC-14、1.2 の 6 つ目）。

**完了の条件:** `make test`（`internal/devguard` の `TestLocalCLIReviewCallers`）が通る。

#### ステップ 2-5: 投稿の場所と関門の一覧

**変更するファイル:** `.claude/commands/_context.md`、`.claude/commands/runpr.md`、`.claude/commands/fixpr.md`、`.claude/commands/_lib/pr-review-escalation.md`

-   [ ] `_context.md` の「Rejected mentions」の行、「PR reviewers」の説明文、「Guard tool」の行に、`_lib/pr-review-request.md` の依頼の投稿（(B) から入るものを含む）と、そこで使う `fixprguard` の呼び出しを足す（設計 3.8、AC-26）。
-   [ ] `runpr.md:2033-2034` の文の前後の完全な形を確かめたうえで、投稿してよい場所を「`runpr.md` の step 4 と `_lib/pr-review-request.md` の依頼の投稿」に直す。`runpr.md` のほかの文は変えない（AC-26・AC-31）。
-   [ ] `fixpr.md` の「Convergence policy」（`:172-176`）の、依頼は `runpr.md` の step 4 だけ、という記述に、作成コマンドの (A) を足す。
-   [ ] `pr-review-escalation.md` の冒頭（依頼は `runpr.md` の step 4 で利用者が選んだときだけ、答えを使うのは `runpr.md` の step 3 だけ）を直し、入力の PR を任意とし、基準 4 の関門の一覧に設計 3.8 の「関門の一覧」の項目を足し、「Procedure」の手順 3 に、求める呼び出し元へワーカーの答えそのもの（1 行目のモデルの宣言より後）と起動の結果（`ran` か `not-run`）を返すことを足す。基準 1〜3・5、「None applies to」、手順 1・2 は変えない（AC-30・AC-31）。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 2-6: 文書のガードのテスト

**変更するファイル:** `internal/devguard/review_mention_docs_test.go`、`internal/devguard/review_records_test.go`、`internal/devguard/local_cli_callers_test.go`、`internal/devguard/fixpr_docs_test.go`、`cmd/fixprguard/docs_test.go`

設計 7.3 の表のうち、PR-2 で済ませたもの（`TestLocalReviewGuard` にならうテスト、`TestFixprPhase6CountFilter`）を除いたものを広げる。

-   [ ] `TestPostingCommandsInventory`: 依頼の投稿を許す場所に `_lib/pr-review-request.md` の投稿の節を足し、数の決まりを 2 つにする（AC-11・AC-15・AC-26）。
-   [ ] `postingSections` と `TestPostingPathsCheckMention`: `_lib/pr-review-request.md` の投稿の節と追記の節を足す。追記の節が挙げる投稿のコマンドは `fixprguard append-pr` だけにする（AC-23・AC-25）。
-   [ ] `TestRecordLinePrefixesDistinct`: `Manual PR review decision:` と `Manual PR review outcome:` を比べる接頭辞に足す。前者はステップ 1-1 で出した定数から、後者は `_lib/pr-review-request.md` の記録の行の節から読み、テストに写しを持たない（AC-24）。
-   [ ] `TestRecordCommitsCheckMention`: 2 つの記録のコミットを作る節（Part B の step 2.8 と、`_lib/pr-review-request.md` の依頼の結果の記録のコミットの節）を足す（AC-25）。
-   [ ] `TestReviewRecordsCallSite`・`TestDecideToolCallForm`: `review-records request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>` の実行を許す実行の一覧（`decideRuns`）と呼び出しの場所に足す。
-   [ ] `TestLocalCLIReviewCallers`: 新しい呼び出し元を足す（AC-14）。
-   [ ] `TestFixprguardCallSites`: `pr-state` と `wait --posted-request` の場面の割り当てに `_lib/pr-review-request.md` を足す（AC-28）。
-   [ ] `TestDocumentedInvocationsParse`: 文書の一覧に `_lib/pr-review-request.md` を足す（AC-28）。
-   [ ] `TestFixprPhase6CountFilter` に、Phase 6 が数える見出しと段落の先頭の文字列が、`_lib/pr-review-request.md` が書く節の見出しと追記の段落の先頭の文字列と同じであることの確かめを足す（AC-22）。
-   [ ] 各テストについて、文書の該当の呼び出しや節を壊して落ちることを確かめ、コミットメッセージに書く。`TestFixprRouteCallSite` は変えず、そのまま通ることを確かめる。

**完了の条件:** `make test` と `make doc-guard` が通る。

#### ステップ 2-7: 編集上の訂正の段落の手順

**変更するファイル:** `docs/dev/conventions/requirements_process.md`、`docs/dev/conventions/adr.md`

-   [ ] `requirements_process.md` の「Recording in the PR description」（`:467-485`）の `<書いた手順>` の値に `手動の PR レビューの依頼` を足し、PR を作成した後の訂正の段落を足す手順に、(A) のローカルの CLI レビューの修正を足す（設計 3.5、AC-14）。
-   [ ] `adr.md` の「After the PR is created」（`:405-412`）の、PR を作成した後の訂正を PR の説明へ運ぶ手順に、同じものを足す。

**完了の条件:** `make doc-guard` が通る。

### フェーズ 3: 文書の追随（PR-3）

設計 8 章の 3 つ目である。フェーズ 2 と同じ PR に入れる（1.2 の 1 つ目）。

#### ステップ 3-1: `CLAUDE.md` とガイドと用語集

**変更するファイル:** `CLAUDE.md`、`docs/dev/guides/review_system.md`、`docs/dev/guides/fixprguard_guide.md`、`docs/dev/guides/chief_guide.md`、`docs/translation_glossary.md`

-   [ ] `CLAUDE.md` の「Claude Commands」の 3 つの記述（作成コマンドが PR を開いて止まること、CodeRabbit と Sourcery AI は頼まれたときだけレビューし `/runpr` だけが依頼を投稿すること、PR を作成した後の変更はマージの前のクロスチェックが見ること）を、新しい流れと AC-14 の例外に合わせる（要件 4.5）。
-   [ ] `review_system.md` の、レビューが走る段階と条件、手動の PR レビュー、エスカレーションの判定、記録行と判定のツールの記述に、作成コマンドの要否の判定と (A) を足す。冒頭の全体像の水準の事実の一覧に当たる箇所をすべて読む（ADR-0013 の決定 2）。
-   [ ] `fixprguard_guide.md` の呼び出すコマンドに作成コマンドを足し、`review-begin`・`review-check`・`review-push` と `wait` の説明に (A) の使い方を足す（要件 2.2）。
-   [ ] `chief_guide.md` の #1290 の既知の穴の項に、(A) のバックグラウンドの処理（`/fixpr` の `finish`、step 2.8 の判定のワーカー）のあいだも当たることを足す（設計 5.4）。
-   [ ] 用語集に「作成コマンド」「要否の判定」「作成コマンドの宣言」を足す（設計 10 章の H-08）。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 3-2: ADR の残りの食い違いの文

**変更するファイル:** `docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0015-untrusted-review-threads.md`、`docs/dev/adr/0046-chief-of-staff.md`

-   [ ] `git grep -nE 'issues/1233([^0-9]|$)' origin/main -- docs/dev/adr/` の結果を読み、PR-3 が直した食い違いの文（ADR-0013・0015・0046）だけを消す（1.2 の 7 つ目）。編集上の訂正として記録する。
-   [ ] ADR-0013 の決定 5、ADR-0015 の決定 6、ADR-0046 の決定 6、ADR-0055 の決定 7 を読み、PR-1〜3 の実装と食い違わないことを確かめる。食い違う箇所があれば、決定を変えない範囲で直し、PR の説明に書く。決定を変える必要があれば、決定の変更として人に問う。

**完了の条件:** `make doc-guard` が通る（`TestADRRecords` を含む）。

#### ステップ 3-3: PR-3 の確かめ

-   [ ] AC-31・AC-32 の差分の記録（7 章）を、`/runplan` が `requirements_process.md` の「`diff` verification」のとおりに書く。
-   [ ] 1.1 の PR-3 の箇所を 1 つずつ読み、設計と食い違う記述が残っていないことを確かめる。
-   [ ] PR-3 の説明に、次の 3 つを書く。PR-3 を開くときは、`origin/main` の `pr-review-escalation.md` がワーカーの答えを返さないので (B) になること（設計 3.2）。(B) で頼むと答えても、`_lib/pr-review-request.md` が分岐点にないので、スレッドを処理せずに人に渡ること（設計 1.2）。このとき chief の表示を観察すること（1.2 の 2 つ目）。
-   [ ] グリーンゲートと `make doc-guard` を通す。

**完了の条件:** グリーンゲートと `make doc-guard` が通る。

### PR-3 作成ポイント: pre-human manual PR review procedure

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 3-1 / 3-2 / 3-3

**推奨タイトル**: `feat(0168): PR を作るコマンドで手動の PR レビューの要否を判定し、人のレビューより前に頼む`

**レビュー観点**: step 2.8 が `D` を `R` に置き換える確かめと、step 3 で `HEAD` が `R` と違えば止まる規則 / 投稿の前の確かめと待機と止まるか渡すかの表が設計 3.3 と同じで、`/runpr` の規則を引いていること / 確かめの手順の定義の一致が通らないときにスレッドを処理しないこと / `runpr.md` と `pr-review-escalation.md` の差分が投稿の場所と設計 3.8 の箇所に限られること

**実装モデル要件**: high

**判定理由**: ステップ 2-1・2-2 は、利用者のアカウントでの投稿と信頼しないスレッドの処理を作成コマンドに広げる関門の手順で、mkplan の panel-mode の引き金（関門の手順）に当たる。軽いモデルでは、止まるべき場面で渡したり、確かめの手順の定義の一致を飛ばしてスレッドを処理したりする文を書くおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 確かめ |
|---|---|---|
| M1（PR-1） | `review-records request-decision` とそのテスト、`decide-tool.md`・`CLAUDE.md`・`package_reference.md` の記述 | グリーンゲート、`make doc-guard`、`make deadcode` |
| M2（PR-2） | `subagent-role` の `high`、`local-cli-review.md` の任意の入力、`fixpr.md` の作成コマンドの宣言と Phase 6、そのガードのテスト | グリーンゲート、`make doc-guard`。手順の文の振る舞いは PR のレビューで読む |
| M3（PR-3） | `_lib/pr-review-request.md`、Part B と認可、作成コマンドの報告、投稿の場所と関門の一覧、ガードのテスト、`CLAUDE.md`・ガイド・用語集、ADR の食い違いの文の削除 | グリーンゲート、`make doc-guard`、AC-31・AC-32 の差分の記録。手順の文の振る舞いは PR のレビューで読む |

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | 判定のツールの `request-decision` とテスト、その記述 | high | auto |
| PR-2 | 1-5 / 1-6 / 1-7 / 1-8 / 1-9 | ハーネスの `subagent-role` の `high`、`local-cli-review.md` の入力、`fixpr.md` の作成コマンドの宣言と Phase 6、ガードのテスト | high | auto |
| PR-3 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 3-1 / 3-2 / 3-3 | 共有の手順と Part B、投稿の場所と関門の一覧、ガードのテスト、文書の追随 | high | auto |

PR-3 は PR-1 が `main` に入った後に作る。PR の番号の順に進めれば、この順になる。PR-3 を開く `/runplan` は、PR-3 のブランチの新しい Part B に従って step 2.8 を走らせ、(B) の問いで人の答えを待つ（3.3 の 3 つ目）。chief が自動で送ったときは、問いは chief に「質問で停止」として出る。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計 7.1 のとおりである。`request-decision` の読み替えの表の各行、答えの形、引数の拒否、記録の行の形を、`internal/decide/review_records_test.go` の表駆動のテストで確かめる（ステップ 1-2）。補助は今の `newRepoFixture` を使い、新しい補助のファイルは作らない（`docs/dev/conventions/test_organization.md`）。
-   **結合テスト:** 設計 7.2 のとおり、ない。作成コマンドの流れは手順書であり、手動の PR レビューの依頼は外部のサービスを使う。
-   **文書のガードのテスト:** 設計 7.3 の表のとおり、エージェントが信頼の境界で走らせるコマンド（依頼の投稿の場所、メンションの確かめ、`fixprguard` の呼び出し、判定のツールの呼び出し、Phase 6 の `--jq`）と、記録の行の接頭辞を確かめるテストを広げる（ステップ 1-6・1-8・2-6）。手順の文の意味は PR のレビューで読む（CLAUDE.md の「Document tests check values, structure, and executable examples, never prose」）。
-   **後方互換:** 判定のツールの今のモードのテスト（`internal/decide`・`internal/devscripts`）を変えずに通す（AC-31）。`local-cli-review.md` の任意の入力と `fixpr.md` の宣言は、渡さない今の呼び出し元の振る舞いを変えないので、今のガードのテストを変えずに通す（PR-2）。
-   **セキュリティのテスト:** 設計 7.5 のとおり、依頼の投稿の場所とメンションの確かめを、ステップ 2-6 のテストで確かめる。著者の判定、範囲の確かめ、基準値の比較は、`fixprguard` の今のテストが確かめている。
-   **実地の確かめ:** 1.2 の 2 つ目と 9 章のとおり、PR-3 を開くときと、PR-3 のマージの後に人が観察する。
-   **テストが落ちうることの確かめ:** 足した各テストについて、実装者は確かめる処理を外して落ちることを確かめ、コミットメッセージに書く（CLAUDE.md の「Testing Strategy」）。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| `request-decision` が数える段の前の失敗を (A) にしたり、数える段の失敗を (C) にしたりする | 数える段の範囲を契約に書き、その段だけが失敗する入力のテストを置く（ステップ 1-1・1-2）。PR-1 を `high` の役割で実装する |
| 作成コマンドの宣言が分からないときに、`/fixpr` が直接実行に倒れ、セッションのモデルで直して PR の説明を書き直す | 宣言の節に、作成コマンドの step 4.5 から始めた実行では止まると書く（ステップ 1-7）。PR-2 のレビュー観点に挙げる |
| Phase 6 の書き直しで、要否の判定の節や追記の段落が消える | 3 種類の行を別に数え、1 種類でも減れば書き直さない（ステップ 1-8）。数える文字列と書く文字列の一致をテストで確かめる（ステップ 2-6） |
| `runpr.md` や `pr-review-escalation.md` を必要以上に変え、`/runpr` の振る舞いが変わる | AC-31・AC-32 の差分の記録で、差分が投稿の場所と設計 3.8 の箇所に限られることを読む（7 章） |
| PR-3 の手順を PR-1 のマージの前に走らせ、判定のツールが知らないモードとして失敗する | PR-3 は PR-1 のマージの後に作る（3.2）。走らせても step 2.8 で止まり、push しない（設計 3.2） |
| PR-2 のマージから PR-3 のマージまで、`fixpr.md` が存在しない `_lib/pr-review-request.md` を名指す | その間は宣言を与える呼び出し元がなく、振る舞いは変わらない。PR-2 の説明に書く（ステップ 1-9） |
| 依頼の投稿やスレッドの処理の守りが、`/runpr`・`/fixpr` と食い違う | `_lib/pr-review-request.md` は `runpr.md` の規則を引き、写さない（ステップ 2-1）。`fixprguard` の呼び出しの形は、`TestFixprguardCallSites` と `TestDocumentedInvocationsParse` が確かめる |

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [ ] PR-2 マージ済み（対象ステップ: 1-5 / 1-6 / 1-7 / 1-8 / 1-9）
- [ ] PR-3 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 3-1 / 3-2 / 3-3）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

テストの場所は、`internal/decide/review_records_test.go` を `rr_test`、`internal/devguard/` を `dg/` と略す。作成コマンドの流れ（Part B、`_lib/pr-review-request.md`、`fixpr.md` の宣言、ハーネスの文書）は、エージェントが読む手順の文であり、手順の文を実行して確かめるテストはない。そのため、その振る舞いは `manual`（PR のレビューで設計と照らして読む）とする（タスク 0166 の 7 章と同じ扱い）。そのうち、エージェントが信頼の境界で走らせるコマンドの形と場所は、文書のガードのテスト（`static`）で確かめる。

| AC | 種別 | 検証 | ステップ |
|---|---|---|---|
| AC-01 | manual | Part B の step 2.8 の位置（`CHECKS` と step 2.6 の後）と、判定が 1 回だけ走ることを、設計 3.1 と照らして PR-3 のレビューで読む | 2-2 |
| AC-02 | manual | step 5・6 が step 4.5 の後に移り、止まったときの報告が分かれることを PR-3 のレビューで読む | 2-2 |
| AC-03 | manual | step 2.8 と step 3 で止まるときに push も PR の作成もしないこと、引き継ぎの後の走らせ直しで step 2.8 が走ることを PR-3 のレビューで読む | 2-2 |
| AC-04 | manual | Part A の step 3 の止まる規則を変えていないことを PR-3 のレビューで読む | 2-2 |
| AC-05 | test | `rr_test` に足す `skip` を `heavy` と `light` の両方で (C) にするテスト。表が PR の種類を読まないことは、ツールの入力に PR の種類がないことで成り立つ | 1-1・1-2 |
| AC-06 | test + manual | `rr_test` に足す表の各行のテスト（`criterion-4`・`seen`・`unseen`・`skip` の行と、数える段の失敗）。ビルドの失敗で止まることは、`_lib/pr-review-request.md` の読み方を PR-3 のレビューで読む | 1-1・1-2・2-1 |
| AC-07 | test + manual | `rr_test` に足す `not-run`・`malformed`・`inconsistent`・`ask` の行と答えの形のテスト、`<MODEL>` が当たらないときのテスト。`<WORKER>` を `pinned-worker` の結果から宣言することは PR-3 のレビューで読む | 1-1・1-2・2-1 |
| AC-08 | test + manual | `rr_test` の `not-run` の行のテスト。OpenCode で `<WORKER>` が `not-run` になることは、`harness.md` の OpenCode の規則と `_lib/pr-review-request.md` を PR-3 のレビューで読む | 1-2・2-1 |
| AC-09 | manual | 状態の確かめを「Procedure」のとおりに行い、違いで止まることを PR-3 のレビューで読む | 2-1 |
| AC-10 | static + manual | `dg/fixpr_docs_test.go::TestFixprguardCallSites`・`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse`（`pr-state` の呼び出しの形）。確かめる項目と読み方が `runpr.md` の規則を引くことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-11 | static + manual | `dg/review_mention_docs_test.go::TestPostingCommandsInventory`（依頼の投稿は `Post request` だけを本文とし、決まった 2 か所だけにある）。`waiting` のときに投稿しないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-12 | static + manual | `TestFixprguardCallSites`・`TestDocumentedInvocationsParse`（`wait --for chosen-review` の形）。読み方が `runpr.md` の「Reading `wait`」を引くことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-13 | static + manual | `dg/review_records_test.go::TestFixprRouteCallSite`（振り分けを走らせるのが今のとおり `fixpr.md` だけ）。宣言、起動の形の表、起動できないときの扱い、Phase 6 を飛ばすこと、ハーネスの `subagent-role` の `high` は PR-2 のレビューで、確かめの手順の定義の一致は PR-3 のレビューで読む | 1-5・1-7・2-1 |
| AC-14 | static + manual | `dg/local_cli_callers_test.go::TestLocalCLIReviewCallers`、ステップ 1-6 で足す GUARD の配線のテスト。タスク文書の PR で走らせないこと、FIXER の扱いは PR-2・PR-3 のレビューで読む | 1-6・2-1・2-4・2-6 |
| AC-15 | static + manual | `TestPostingCommandsInventory`（`_lib/pr-review-request.md` の依頼の投稿は 1 つ）。修正の後にもう一度投稿しないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-16 | manual | 報告の項目と、本文を写さないことを PR-3 のレビューで読む | 2-1 |
| AC-17 | manual | 止まるか渡すかの表の止まる行を、設計 3.3.4 と照らして PR-3 のレビューで読む | 2-1 |
| AC-18 | manual | 表の渡す行と「渡すとき」の項目を PR-3 のレビューで読む | 2-1 |
| AC-19 | manual | 「渡す途中の失敗」「止まるとき」「追記の失敗」の項目を PR-3 のレビューで読む | 2-1 |
| AC-20 | manual | (B) の問いの選択肢と、問いの前に示すものを PR-3 のレビューで読む | 2-1 |
| AC-21 | manual | 「頼む」「頼まない」と、当たらない答えを問い直すことを PR-3 のレビューで読む | 2-1 |
| AC-22 | static + manual | ステップ 2-6 で `TestFixprPhase6CountFilter` に足す、数える文字列と書く文字列の一致の確かめ。節の中身と `reason` を写さないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-23 | static + manual | `TestPostingCommandsInventory`・`TestPostingPathsCheckMention`（追記の節が投稿するのは `fixprguard append-pr` だけ）。今の本文を読まないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-24 | test + static + manual | `rr_test` に足す記録の行の形のテスト、`dg/review_records_test.go::TestRecordLinePrefixesDistinct`。依頼の結果の記録の行を作るときと作らないときは PR-3 のレビューで読む | 1-2・2-1・2-6 |
| AC-25 | static + manual | `dg/review_records_test.go::TestRecordCommitsCheckMention`、`TestPostingPathsCheckMention`。追記の段落に `@` と `<` を含めないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-26 | static + manual | `TestPostingCommandsInventory`（依頼の投稿の場所は 2 か所）、`dg/review_mention_docs_test.go::TestMentionsOnlyInAllowedRows`（変えずに通す）。`_context.md` と `runpr.md` の文は PR-3 のレビューで読む | 2-5・2-6 |
| AC-27 | manual | `mkreq.md` と `_lib/task-pr-handoff.md` の「Authorization」を、設計 3.8 と照らして PR-3 のレビューで読む | 2-2・2-3 |
| AC-28 | static + manual | `TestFixprguardCallSites`・`TestDocumentedInvocationsParse`・ステップ 1-6 の GUARD の配線のテスト。PR を開いた後の書き込みと push が `fixprguard` だけを通ることは PR-3 のレビューで読む | 1-6・2-1・2-6 |
| AC-29 | manual | 依頼の前の `pr-state` の `head` が fork を示したときに止まることを PR-3 のレビューで読む | 2-1 |
| AC-30 | manual | `pr-review-escalation.md` の基準 4 の関門の一覧と ADR-0013 の関門の一覧を、設計 3.8 と照らして PR-3 のレビューで読む | 2-5・3-2 |
| AC-31 | diff + test | 差分の記録（下）。判定のツールの今のモードのテスト（`internal/decide`・`internal/devscripts`）を変えずに通す | 1-1・2-5 |
| AC-32 | diff | AC-31 と同じ差分の記録で、`runpr.md` の `LAST_REVIEWED` の規則が変わっていないことを読む | 2-5 |

`_checks/` の一時スクリプトは使わない。AC-31・AC-32 の `diff` は、文書の変更の小さい差分なので、記録した差分を読む形にする（`docs/dev/conventions/requirements_process.md` の「`diff` verification」）。読むときは、`runpr.md` の差分が投稿の場所の文だけであること、`pr-review-escalation.md` の差分が冒頭・入力の PR・基準 4 の関門の一覧・「Procedure」の手順 3 に限られ、基準 1〜3・5、「None applies to」、手順 1・2 を変えていないことを確かめる。

Diff record (AC-31・AC-32):

- Compared paths: `.claude/commands/runpr.md`, `.claude/commands/_lib/pr-review-escalation.md`

## 8. 完了基準 (Success Criteria)

-   **機能:** AC-01〜AC-32 が 7 章の検証で確かめられている。
-   **品質:** グリーンゲート（`make test && make lint`）と `make doc-guard` が通る。`make deadcode` が何も出さない。
-   **セキュリティ:** 依頼の投稿の場所が決まった 2 か所だけで、投稿する文と記録のコミットの前にメンションの確かめがある（ステップ 2-6 のテスト）。`fixprguard` のコードと守りを変えていない。判定のツールが形でない答えを直して読まない（ステップ 1-2 のテスト）。
-   **文書:** 1.1 の各箇所が、変更の後の振る舞いと食い違わない。ADR の #1233 を指す食い違いの文がすべて消えている。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、`/runplan 0168` で PR-1 を実装し、PR を開く。
-   PR-3 を開くときに、(B) の問いが chief に「質問で停止」として現れることを、人が観察する（1.2 の 2 つ目）。
-   PR-3 のマージの後、作成コマンドの判定が (A) になった最初の PR で、人が (A) の全体（依頼、待機、作成コマンドの宣言付きの `/fixpr`、依頼の結果の記録のコミット、追記）を観察する（設計 7.4）。その PR は、確かめの手順の定義の一致の対象のファイルを変えないものに限る。人が実地の確かめの issue を作り、上の観察の結果を記録する。
-   タスクの最後の PR のマージの後、issue #1233 は開いたまま残るので、`/runpr` の案内に従って閉じる。
