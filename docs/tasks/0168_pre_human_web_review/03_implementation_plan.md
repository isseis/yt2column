# 実装計画書：PR を作るコマンドで手動の PR レビューの要否を判定し、人のレビューより前に済ませる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-21 |
| Review date | 2026-12-22 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** 承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、作成コマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）が PR を開くときに手動の PR レビューの要否を判定し、(A) 先行して頼む、(B) 人に確かめる、(C) 頼まない、のどれかで進むようにする（F-001〜F-007）。`/runpr` の流れは変えない（F-008）。

**実装方針:**

-   設計の契約を写す: 判定のツールの `review-records request-decision` の入出力と読み替えの表（設計 3.2）、Part B の 3 か所の追加（設計 3.1）、(A)・(B) の手順と止まるか渡すかの表（設計 3.3）、記録の行の形（設計 3.4）、PR の説明の節（設計 3.5）、`/fixpr` の作成コマンドの宣言（設計 3.6・3.7）、ハーネスの `subagent-role` の `high`（設計 3.9）は、設計のとおりにする。本書は、それをどの順に、どのファイルで作り、何で確かめるかを決める。手順の文の言い回し、エラーの文、テストの表の行は、書くときに決める。
-   PR は 3 つにする（1.2 の 1 つ目）: PR-1 は判定のツールのコードとそのテスト、PR-2 は部品の文書（ハーネス、`local-cli-review.md`、`fixpr.md`）、PR-3 は共有の手順と文書の追随である。PR-3 の手順は `origin/main` から作った `request-decision` を走らせるので、PR-1 が `main` に入った後でなければ動かない（設計 8 章）。PR の順はこれを守る。
-   今の振る舞いを変えない部品を先に入れる: PR-1 と PR-2 は、どの呼び出し元からもまだ呼ばれない部品を足すのが主である。例外は PR-2 の `fixpr.md` の Phase 6 の残す規則と数え方（ステップ 1-8）で、マージした時から、`/runpr` から呼ぶものを含むすべての `/fixpr` に効く。残す行が増え、書き直さない場合が増えるだけである。作成コマンドの流れが変わるのは PR-3 からである。
-   ADR の食い違いの文は、直した PR ごとに消す: 設計の PR が ADR-0013・0015・0046・0055 に足した、#1233 を指す食い違いの文は、`docs/dev/conventions/adr.md` の「Discrepancy statements」に従い、その食い違いを直した PR で消すか、残る部分を述べる文に書き直す（1.2 の 7 つ目）。設計 8 章は食い違いの文の削除を 3 つ目（文書の追随）に挙げているが、PR-1 と PR-2 で一部を書き直すのはこの規約に従うためであり、優先順位の入れ替えではない。
-   `fixprguard` のコードは変えない: プロトコル番号は上がらない（設計 1.1）。ツールの入れ直しも必要ない。

### 1.1. 既存コード調査結果

コミット `c7211606a330` で読んだ。設計の `file:line` を確かめたコミット `9cc1306e86b9` からこのコミットまでの変更は、ADR と設計書だけである。`git diff --stat 9cc1306e86b9 c7211606a330` の出力（2026-12-21 に走らせた）は、`docs/dev/adr/0013-review-setup.md`・`0015-untrusted-review-threads.md`・`0046-chief-of-staff.md`・`0055-harness-independent-commands.md` と `docs/tasks/0168_pre_human_web_review/02_architecture.md` の 5 ファイル、854 行の追加と 16 行の削除だった。そのため、設計が挙げるコマンドの文書の行番号は、今もそのまま当たる。

**判定のツール（PR-1）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `internal/decide/review_records.go:1-13` | `review-records` の冒頭の契約と使い方の一覧（9 つのモード） | `request-decision` の使い方と契約（入力、出力の 2 行、読み替えの表、要否の判定の記録の行の形、失敗）を足す（ステップ 1-1） |
| `internal/decide/review_records.go:636-647` | `rrFailOut`。モードごとの安全側の出力 | `request-decision` は失敗で何も出さない（設計 3.2）。既定の分岐（`""`）に当たるので、変えずに済むかを実装で確かめる |
| `internal/decide/review_records.go:664-689` | `evalReviewRecords` のモードの振り分け | `request-decision` の分岐を足す |
| `internal/decide/review_records.go:699-741` | `rrCoverage`。`loadBranch`・`loadHarnessPatterns`・`judgedSince`・`judgeSeen` で「見た」を数える | `request-decision` の「見た」の数え方は、この経路をそのまま使う（`LAST_REVIEWED` = `none`）。数え方の規則は変えない |
| `internal/decide/review_records.go:79` | 中身のないコミット（親が 1 つで差分がない）を見たコミットに数える | `R`（要否の判定の記録のコミット。1.3 で定義）が `coverage` を無効にしない根拠（設計 1.2）。テストで (C) の `seen` を作るのに使う（1.2 の 3 つ目） |
| `internal/decide/review_records.go:1877-1930` | `loadHarnessPatterns`。`origin/main` の「Harness model mapping」の表全体を確かめ、`high` の役割のパターン（`Launch` を問わず、`-` を除く）を集める | `<MODEL>` の照合に、このパターンを使う。表が読めないときは、ツールの失敗とする |
| `internal/decide/fixpr_route.go:148-179` | `readFactsFile`。呼び出し元が書いたファイルを、通常のファイルか、大きさの上限（`fixprRouteMaxFacts` = 64 KiB、`:91`）を確かめて読む。上限とエラーは `fixpr-route` のものに固定されている | 上限とエラーを引数で受け取る形に一般化し、`<REPLY>` の読み取りにも使う（1.2 の 8 つ目） |
| `internal/strictjson/strictjson.go:74`・`:92`・`:111` | `ParseObject` は後ろの余分な値を拒み、`Object.CollectOnly` は挙げない項目と繰り返した項目を拒む（`Collect` は挙げない項目を無視する） | 答えの形の確かめに `ParseObject` と `CollectOnly` を使う（要件 4.2） |
| `.claude/commands/_lib/decide-launcher.sh:49-63` | `EXTRACT_PATHS` に `internal/strictjson` がすでにある | 起動スクリプトは変えない |
| `internal/decide/test_helpers.go:48`・`:129`、`internal/decide/review_records_test.go:23` | `newRepoFixture` と `inv`。一時の git リポジトリで判定のツールを呼ぶ補助。`setupReviewRecordsRepo` は `origin/main` に `_context.md`（`minimalValidContext`、`test_helpers.go:22`。`high` のパターンは `claude-opus-*`）を置く | `request-decision` のテストに `setupReviewRecordsRepo` を使う。新しい補助のファイルは作らない |
| `internal/decide/review_records_test.go`（`TestReviewRecordsGitExit128IsContractFailure`） | 見た範囲の記録の END が壊れたコミットを指す行で、数える段（`judgedSince` と `judgeSeen`。1.2 の 9 つ目）だけを失敗させる | 「数える段」の失敗のテストの入力に、同じ作り方を使う |
| `internal/devguard/review_records_test.go:427-454` | `decideToolNames` と `namesDecideTool`。命令の文書のコードスパンが単語 `review-records` を含むと、`decideToolNames` のどれかと完全に一致しなければならない | `review-records request-decision` のスパンを書く PR で、同じ PR でこの一覧に足す（ステップ 1-3・2-6） |
| `internal/pipeline/strictjson_users_test.go:657` | `TestPackageReferenceStrictjsonUsers`。`package_reference.md` の `strictjson` の行の利用者を、実際の import と比べる | PR-1 で `internal/decide` が `strictjson` を使うので、import を足すのと同じステップで行を直す（ステップ 1-1） |
| `docs/dev/guides/review_system.md:661-672`・`:565` | 4.2「判定のツール `decide` が決めること」と、2.7 の役割の表の `high` の行（Antigravity は Gemini（Neon）） | 本書を最新に保つ決まり（`:12-26`）により、PR-1 で 4.2 に、PR-2 で `high` の行に足す（ステップ 1-3・1-9） |
| `internal/devscripts/review_records_test.go` | 起動スクリプトを通して `coverage` の規則を細かく確かめるテスト | 変えない。数え方の規則はここが確かめている |

**部品の文書（PR-2）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `.claude/commands/_lib/harness.md:51` | 操作の一覧の `subagent-role`。役割は `standard` と `low` | 役割 `high` と、その用途を足す（ステップ 1-5） |
| `.claude/commands/_lib/harness-claude.md` の「7. subagent-role」 | `Agent` に `model` を渡して起動する | `high` の行を足す |
| `.claude/commands/_lib/harness-antigravity.md:248-288` | `swarm` で、作業ツリーを変えない形で起動する | `high` は定めず、起動できないと書く |
| `.claude/commands/_lib/local-cli-review.md:30-60` | 入力 BASE・SCOPE・SUMMARY・CROSS_CHECK・RECORD | 任意の入力 FIXER・GUARD・ROOT・BEGIN_HEAD を足す（ステップ 1-6）。呼び出し元の表への追加は PR-3 で行う（1.2 の 6 つ目） |
| `.claude/commands/fixpr.md:41-62` | 「The `/runpr` declaration」 | 並べて「The creating-command declaration」を足す（ステップ 1-7） |
| `.claude/commands/fixpr.md:505-579` | Phase 1 の振り分けの案内。直接実行だけで、案内として示す | 宣言付きの実行では決まりとして使い、起動の形を決める |
| `.claude/commands/fixpr.md:1181-1280` | Phase 6。書き直す前に編集上の訂正の段落の数だけを `--jq` で数える | 残す行を 3 種類にし、種類ごとに数える（ステップ 1-8） |
| `internal/devguard/fixpr_docs_test.go:616` | `TestFixprPhase6CountFilter` | 3 種類の数え方に合わせる |
| `internal/devguard/fixpr_docs_test.go:1191` | `TestLocalReviewGuard`。Entry 5 の GUARD の配線を確かめる | 同じ形のテストを `local-cli-review.md` の GUARD に足す |

**共有の手順と文書の追随（PR-3）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `.claude/commands/_lib/task-pr-handoff.md:243-499` | Part B。step 2.6（`:271`。その 1 と 3 は `continue to step 3` で終わる。`:275`・`:288`）、step 3（`:293`。`<D>` を step 2.6 の `D` と定める。`:294-295`）、step 4（`:490`）、step 5（`:494`）、step 6（`:498`） | step 2.8・step 3 の追加・step 4.5 を足し、step 2.6 の 1 と 3 の行き先を step 2.8 に、step 3 の `<D>` を `R` に直し、step 5・6 を流れの後に移す（ステップ 2-2） |
| `.claude/commands/_lib/task-pr-handoff.md:75` | 「Authorization」 | (A)・(B) の操作を足す |
| `.claude/commands/_lib/task-pr-handoff.md:15-20`・`:26-32`・`:499` | 冒頭の、Part B はローカルの CLI レビューを走らせないという文、作成コマンドはレビューを待たないという文、step 6 の「PR レビューを待たずに止まる」 | (A) の待機と修正と、AC-14 の例外に合わせて書き直す（ステップ 2-2） |
| `.claude/commands/runplan.md:302` 付近 | `/runplan` は PR を開いて止まる、という記述 | (A) のときに待って処理することを足す（ステップ 2-3） |
| `.claude/commands/mkreq.md:39-46` | 「Authorization」の段落 | (A)・(B) の操作を足す（ステップ 2-3） |
| `.claude/commands/mkarch.md:179`・`mkplan.md:237`・`runplan.md:301-303` | 報告の項目 | 判定の結果と (A) の結果を足す |
| `.claude/commands/_lib/pr-review-escalation.md:7-19`・`:24`・`:58-110`・`:166-167` | 冒頭、入力の PR、基準 4 の関門の一覧、「Procedure」の手順 3 | 設計 2.2 の行のとおりに直す（ステップ 2-5）。基準 1〜3・5 と手順 1・2 は変えない |
| `.claude/commands/runpr.md:2033-2034` | 依頼のコメントを投稿してよいのは step 4 だけ、という文 | 投稿してよい場所に `_lib/pr-review-request.md` を足す。`runpr.md` のほかの文は変えない |
| `.claude/commands/_context.md:466`・`:467`・`:471` | 「Rejected mentions」「Guard tool」の行、「PR reviewers」の説明文 | (A) の手順を足す |
| `.claude/commands/fixpr.md:168-176` | 「Convergence policy」の、依頼するのは `runpr.md` の step 4 だけ、という文 | 作成コマンドの (A) を足す |
| `.claude/commands/_lib/harness.md:261-279` | 「OpenCode Fallback Rules」の 8。エスカレーションの判定の項は `/runpr` の使い方だけを述べる | 作成コマンドでは `<WORKER>` を `not-run` として (B) になることを足す（ステップ 2-5） |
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

-   PR を 3 つに分ける: PR-1 は判定のツールの `request-decision`、PR-2 は部品の文書（ハーネスの `subagent-role` の `high`、`local-cli-review.md` の入力、`fixpr.md` の作成コマンドの宣言と Phase 6）、PR-3 は共有の手順（`_lib/pr-review-request.md` と Part B）と文書の追随（`CLAUDE.md`、ガイド、用語集、ADR の残りの食い違いの文）とする。
    -   理由: `review_system.md` は、ADR-0013 の決定 2 により、手順を変える PR と同じ PR で直す必要がある。`CLAUDE.md` と `fixprguard_guide.md` は、(A) の確かめの手順の定義の一致（設計 1.2）の対象である。そのため、文書の追随を別の PR にすると、手順の PR のマージから文書の PR のマージまで、エージェントが読む `CLAUDE.md` が古い流れを述べたままになる。また、その文書の PR は (A) になってもスレッドを処理せずに人に渡るので、実地の確かめにも使えない。判定のツールを部品の文書から分けるのは、Go のコードとそのテストを、手順の文書と別にレビューできるようにするためである。
    -   採らなかった案: 文書の追随を PR-4 に分ける案は、上の古い期間ができ、PR-4 も実地の確かめに使えない。
    -   ADR: なし。PR の分け方はこのタスクの中で閉じるためである。
-   実地の確かめ（設計 7.4）は、後の PR で観察する: (B) の問いが chief に「質問で停止」として現れることは、PR-3 を開くときに観察する。PR-3 を開くときは、`origin/main` の `pr-review-escalation.md` がまだワーカーの答えを返さないので、設計 3.2 のとおり必ず (B) になる。(A) の全体（依頼、待機、作成コマンドの宣言付きの `/fixpr`、依頼の結果の記録のコミット、追記）は、PR-3 のマージの後に (A) になった最初の PR で、人が観察する。結果は、人が作る新しい issue に記録する（9 章）。
    -   理由: (A) になるかはワーカーの判定で決まり、確かめの手順の定義の一致の対象のファイルを変える PR は、(A) でもスレッドを処理しない。確かめのために PR を作ると、CodeRabbit の割り当てを余分に使い、PR も 1 つ余分に必要になる。タスク 0166 も、条件に当たる PR が最初に現れたときに人が観察し、結果を issue に記録した。
    -   採らなかった案: 確かめ用の PR を作って (A) を通す案は、割り当てと手間が余分にかかる。
    -   ADR: なし。確かめの進め方はこのタスクの中で閉じるためである。
-   `request-decision` のテストは `internal/decide` に置く: 設計 7.1 のとおり、`internal/decide` に表駆動のテストを足し、今の `setupReviewRecordsRepo` で一時のリポジトリを作る（置くファイルはステップ 1-2）。(C) の `seen` は、範囲に中身のないコミットだけがあるブランチで作る。(A) の `unseen` は、範囲に中身のあるコミットがあるブランチで作る。`<PLAN>` と `<SIDE>` の受け渡しは、この 2 つの値で結果が変わるコミットを含むブランチで別に確かめる。
    -   理由: `coverage` の細かい規則のテスト（`internal/devscripts/review_records_test.go`）は起動スクリプトを通すもので、`request-decision` の表の各行を確かめるには重い。`ALL` と `PARTIAL` は、中身のないコミットを見たコミットに数える規則（`internal/decide/review_records.go:79`）で作れる。数え方の規則そのものは、今のテストが確かめている。
    -   ADR: なし。
-   `criteria` の重複した数は受け入れる: `criteria` に同じ数が 2 回以上あっても、答えの形に合うとし、設計 3.2 の表をそのまま当てる（`request` で `[4,4]` なら (A)・`criterion-4`）。並びの順も問わない。記録の行では、重複した数を取り除かずに、小さい順に並べる（`[4,4]` は `4,4`）。
    -   理由: 要件 AC-07 と設計 3.2 の答えの形は「1〜5 の数の配列」であり、重複した数を除いていない。`malformed` にすると、承認済みの契約より狭くなる。重複は表のどの行に当たるかを変えないので、取り除く処理も必要ない。
    -   ADR: なし。設計 3.2 と 3.4 のとおりにするだけで、決定を変えないためである。
-   設計 8 章の 4 つ目（実地の確かめ）は、実装のフェーズにしない: 実装のフェーズは設計 8 章の 1〜3 に合わせて 3 つにする。4 つ目は変更を持たないので、9 章の次のステップに置く。
    -   ADR: なし。
-   `local-cli-review.md` の呼び出し元の表への追加は PR-3 で行う: PR-2 は入力だけを足す。
    -   理由: `TestLocalCLIReviewCallers` は、呼び出し元の一覧と表と実際の呼び出しが合うことを確かめる。呼び出す側の `_lib/pr-review-request.md` は PR-3 で足すので、PR-2 で表に足すとテストが落ちる。
    -   ADR: なし。
-   ADR の食い違いの文を PR ごとに直す: PR-1 は ADR-0013 の食い違いの文から判定のツールを外し、PR-2 は ADR-0055 の文を消し、ADR-0013 と ADR-0015 の文を残る部分を述べる形に書き直す。PR-3 は、残りの文（ADR-0013・0015・0046）を消す。
    -   理由: `docs/dev/conventions/adr.md` の「Discrepancy statements」は、食い違いを直した PR がその文を消すか、残る部分を述べる文に書き直すと定める。
    -   ADR: なし。決定を変えない編集上の訂正である。
-   `<REPLY>` の読み取りは、`readFactsFile` を一般化して使う: 上限とエラーを引数で受け取る形にし、`fixpr-route` と `request-decision` の両方から呼ぶ。`<REPLY>` の上限は `fixpr-route` と同じ 64 KiB とする。上限を超えたことは、ほかの読めない場合と別のエラーで返す。`fixpr-route` は今のとおり失敗とし、`request-decision` は形でない答え（`malformed`）として (B) にする。
    -   理由: 呼び出し元が書いたファイルを通常のファイルか確かめて上限まで読む処理は、同じである（CLAUDE.md の「DRY」）。ワーカーの答えは 3 つの項目だけで、64 KiB を超える正しい答えはない。そのため、上限を超える答えは AC-07 の「答えが 1 つの JSON のオブジェクトでないとき」に当たる。
    -   ADR: なし。
-   「数える段」は `judgedSince` と `judgeSeen` だけとする: `<MODEL>` の照合には `loadHarnessPatterns` の結果が、記録の行の `<START12>` には分岐点が要る。そのため、`loadBranch`・`loadHarnessPatterns`・分岐点を求める処理は読み替えの表より前に走り、その失敗はツールの失敗（何も出さない）になる。表の 7 行目の「数える段の失敗」は、その後の `judgedSince` と `judgeSeen` の失敗だけである。
    -   理由: 設計 3.2 は、数える段の失敗を (A) にし、ほかの失敗で止まると定める。表より前に必要な処理を数える段に入れると、入力の誤りが (A) になって依頼が走る。
    -   ADR: なし。設計 3.2 の境界を、コードの段に当てはめただけである。
-   PR-3 の中のステップは、文書とそのガードのテストを同じコミットに入れる: ステップ 2-1〜2-5 の文書の変更は、ステップ 2-6 のガードのテストの変更と組になってはじめてグリーンになる。そのため、ステップごとの完了の条件は記述が揃ったことだけとし、グリーンゲートはステップ 2-6 の後に確かめる。コミットを分けるときは、文書とそれを読むテストの変更を同じコミットに入れる。
    -   理由: `TestPostingCommandsInventory` などは、文書の投稿の場所とテストの一覧が合うことを確かめる。どちらか一方だけのコミットは落ちる。
    -   コミットの分け方: 1 つ目にステップ 2-1・2-2・2-4・2-5・2-6（組になる手順とガードのテスト）、2 つ目にステップ 2-3（作成コマンドの報告）、3 つ目にステップ 2-7・3-1・3-2（文書の追随）を入れる。PR-3 は 25 ほどのファイルにわたって大きいが、1.2 の 1 つ目の理由で分けない。レビューする人がコミットごとに中核と追随を分けて読めるようにする。
    -   ADR: なし。

### 1.3. 用語

用語は、設計と `docs/translation_glossary.md` による。本書の「`R`」は要否の判定の記録のコミット、「`D`」は Part B の step 2.6 が返す push するコミットである（設計 2.3）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 部品の準備（PR-1・PR-2）

設計 8 章の 1 つ目である。どの呼び出し元からもまだ呼ばれない部品を足し、今のコマンドの振る舞いは変えない。

#### ステップ 1-1: `review-records request-decision` のモード

**変更するファイル:** `internal/decide/review_records.go`、`internal/decide/fixpr_route.go`（`readFactsFile` の一般化）、同じパッケージの新しいファイル（`request-decision` の処理を置く。名前は実装で決める）、`docs/dev/conventions/package_reference.md`（`internal/strictjson` の行だけ）

-   [x] `review_records.go` の冒頭の使い方の一覧と契約に、`request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>` を足す。契約は、引数の組み合わせ、`<REPLY>` のファイルの読み方、答えの形、読み替えの表、出力の 2 行、要否の判定の記録の行の形、失敗のときに何も出さないこと、を設計 3.2 と 3.4 のとおりに書く（AC-06・AC-07・AC-24）。
-   [x] `evalReviewRecords` に分岐を足し、処理を実装する。
    -   引数: `<WORKER>` は `ran` か `not-run`。`ran` のとき `<REPLY>` は空でないパス、`<MODEL>` は `none` でなく、記録の行を壊す字を含まないモデル ID、`not-run` のとき `<REPLY>` は空、`<MODEL>` は `none`。`<HEAD>`・`<PLAN>`・`<SIDE>` は `coverage` と同じ確かめにする。ほかの組み合わせは失敗とする。受け入れる `<MODEL>` の字の規則は契約に書く。
    -   `<REPLY>`: 一般化した `readFactsFile`（上限 64 KiB、1.2 の 8 つ目）で読み、`strictjson` の `ParseObject` と `CollectOnly` で 3 つの項目だけを持つ 1 つのオブジェクトとして読む。`reason` は空の文字列も受け入れる（設計 3.2 は文字列であることだけを求める）。読めないファイル（ない、通常のファイルでない、読み取りの失敗）はツールの失敗、読めたが形でない答えと、上限を超える答えは `malformed` とする（AC-07）。
    -   `<MODEL>` の照合: `loadHarnessPatterns` の `high` のパターンと照合する。当たらなければ、表の 1 行目と同じく (B)・`not-run` とし、記録の行の `criteria` と `model` を `none` にする（設計 3.2）。表が読めないときは、ツールの失敗とする。
    -   読み替え: 設計 3.2 の表を上の行から当てる。`criteria` の重複した数は受け入れる（1.2 の 4 つ目）。「見た」は、`criteria` に 4 を含まない `request` のときだけ、`rrCoverage` と同じ経路（`LAST_REVIEWED` = `none`、`<PLAN>`、`<SIDE>`）で数える。数える段（`judgedSince` と `judgeSeen`、1.2 の 9 つ目）の失敗は表の 7 行目（(A)・`unseen`）にし、それより前の処理（`loadBranch`・`loadHarnessPatterns`・分岐点）の失敗はツールの失敗にする。この境界を契約に書く。
    -   記録の行: `<START12>` は `Invocation.OriginMain` と `<HEAD>` の分岐点、`<END12>` は `<HEAD>` の先頭 12 文字とし、`criteria` は重複した数を取り除かずに小さい順に並べる（設計 3.4、1.2 の 4 つ目）。分岐点を求められなければ、ツールの失敗とする。行の接頭辞 `Manual PR review decision: ` は、ツールが行を作るのに使う、パッケージの外へ出す定数にする。PR-1 のガードのテストがそれを読む（ステップ 1-3）。
-   [x] `package_reference.md` の `internal/strictjson` の行の使うパッケージに `internal/decide` を足す。`internal/decide` が `strictjson` を import した時点で `TestPackageReferenceStrictjsonUsers`（`internal/pipeline/strictjson_users_test.go:657`）がこの行を求めるので、import と同じコミットに入れる。
-   [x] Go の識別子、コメント、文字列はすべて英語で書く。

**完了の条件:** `make fmt`・`make test`・`make lint` が通る。今の `review-records` のモードのテストを変えずに通す。

#### ステップ 1-2: `request-decision` のテスト

**変更するファイル:** `internal/decide/request_decision_test.go`（新規。ステップ 1-1 の新しいファイルの名前に合わせる）

`internal/decide/review_records_test.go` の冒頭の注釈は、`devscripts` の表が入力を持たない場合だけを置くと定めている（`:17-19`）。そのため、`request-decision` のテストは、処理のファイルに合わせた新しいテストのファイルに置く（`docs/dev/conventions/test_organization.md`）。一時のリポジトリは `setupReviewRecordsRepo` で作る（1.1）。

-   [x] **表の各行:** 設計 3.2 の表の 8 つの行それぞれについて、その行が当たる入力で、出力の 1 行目（結果と `cause`）と 2 行目（記録の行）を確かめる（AC-06・AC-07・AC-24）。3 行目は `request` で `criteria` が空のときと、`skip` で `criteria` があるときの両方を含める。(C) の `seen` と (A) の `unseen` は、1.2 の 3 つ目のブランチで作る。
-   [x] **行の順:** 2 つ以上の行が当たりうる入力で、上の行が勝つことを確かめる。`<MODEL>` がパターンに当たらず答えも形でないときは `not-run`、数える段が失敗するブランチで `request` に 4 を含むときは `criterion-4`、同じブランチで `skip` で `criteria` が空のときは `skip`、`ask` のときは `ask` になる。これは、設計 3.2 のとおり「見た」を数えるのが 4 を含まない `request` のときだけであることの確かめを兼ねる。
-   [x] **`<PLAN>` と `<SIDE>` の受け渡し:** 中身のないコミットは `<PLAN>` と `<SIDE>` によらず見たコミットに数えるので、次の 2 つのブランチも作る。どちらも、記録のないブランチでは `unseen` になることを先に確かめる。
    -   中身のあるコミットを、Opus のモデルのクロスチェックの記録だけが覆うブランチ。軽い側（`light`）では (C)・`seen`、重い側（`heavy`）では (A)・`unseen` になる。
    -   計画書のチェックボックスだけのコミットを含むブランチ。`<PLAN>` を渡すと (C)・`seen`、`<PLAN>` が空なら (A)・`unseen` になる。
-   [x] **PR の種類で (A) に決まらないこと:** 同じ `skip` の答えと、範囲に中身のないコミットだけがある `request` の答えで、`<SIDE>` が `heavy` でも `light` でも (C) になることを確かめる（AC-05）。
-   [x] **記録の行:** `main` の側に分岐点の子のコミットを足し、それを `Invocation.OriginMain` に渡した一時のリポジトリで、`<START12>` が `OriginMain` ではなく分岐点であることを確かめる（`OriginMain` と分岐点が違う形にする。`TestReviewRecordsOriginMainFixedWhenRefMoves` は `OriginMain` が分岐点と同じなので、この区別を確かめない）。並んでいない `criteria`（3 と 1）が `1,3` と書かれることを確かめる（AC-24）。
-   [x] **答えの形:** `request-decision` 自身の規則を確かめる。足りない項目、`decision` の値の外れ、`criteria` が配列でない・`null`・範囲の外の数・数でない値、`reason` が文字列でないときは `malformed` になる。余分な項目、繰り返した項目、後ろの余分な文字、上限を超える大きさも、それぞれ `malformed` になることを確かめる（設計 7.1、1.2 の 8 つ目）。このうち初めの 3 つは `ParseObject` と `CollectOnly` の組で拒まれるので、`Collect` を使う実装では余分な項目が通る。`reason` は設計 3.2 のとおり文字列であればよく、空の文字列も受け入れることを確かめる（AC-07）。
-   [x] **`criteria` の重複した数:** `request` で `criteria` が `[4,4]` の答えが、`malformed` ではなく (A)・`criterion-4` になり、記録の行の `criteria` が `4,4` と書かれることを確かめる（AC-06・AC-07・AC-24、1.2 の 4 つ目）。
-   [x] **`<MODEL>` の照合:** `high` のパターンに当たらないモデル（ほかの役割のパターンにだけ当たるものを含む）で (B)・`not-run` になり、記録の行の `criteria` と `model` が `none` になることを確かめる（AC-07）。
-   [x] **数える段の前の失敗:** 4 を含まない `request` の答えと `not-run` の両方で、次の入力が標準出力に何も出さずに失敗することを確かめる。`<SIDE>` が空か `medium`、`<HEAD>` がオブジェクト ID の形でない、`<PLAN>` が計画書のパスでない、分岐点がない（つながらない履歴）、`origin/main` に `_context.md` がない。
-   [x] **引数:** `<WORKER>`・`<REPLY>`・`<MODEL>` の合わない組み合わせ（`ran` での `none`、`not-run` でのモデル ID を含む）、記録の行を壊す字を含む `<MODEL>`、読めない `<REPLY>`（ないファイル、通常のファイルでないもの）が、標準出力に何も出さずに失敗することを確かめる。
-   [x] **数える段の失敗:** 見た範囲の記録の END が壊れたコミットを指すブランチ（`TestReviewRecordsGitExit128IsContractFailure` と同じ作り方）で、4 を含まない `request` が (A)・`unseen` になることを確かめる（AC-06）。
-   [x] 各テストについて、確かめる対象の処理を外して落ちることを確かめ、コミットメッセージに書く（CLAUDE.md の「Testing Strategy」）。

**完了の条件:** `make test`・`make lint` が通る。

#### ステップ 1-3: 判定のツールの文書と ADR の食い違いの文

**変更するファイル:** `.claude/commands/_lib/decide-tool.md`、`internal/devguard/review_records_test.go`、`CLAUDE.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/guides/review_system.md`、`docs/dev/adr/0013-review-setup.md`

-   [x] `decide-tool.md` の冒頭のサブコマンドの説明に、要否の判定の読み替え（`review-records request-decision`）を足す（設計 2.2）。そのスパンを `TestDecideToolCallForm` の `decideToolNames`（`internal/devguard/review_records_test.go:427-435`）に足す。ステップ 1-1 で出した接頭辞の定数を、`TestRecordLinePrefixesDistinct` の比べる接頭辞に足す（AC-24）。
-   [x] `CLAUDE.md` の「Declare, don't infer」の判定のツールの例外の範囲に、`request-decision` が読むワーカーの答えのファイルを足す（設計 2.2）。範囲、理由、境界（形でない答えは (B) にして直さない、`reason` は出力しない）の 3 つを、今の項目と同じ形で書く。
-   [x] `package_reference.md` の `internal/decide` の行に `request-decision` を書く（`internal/strictjson` の行はステップ 1-1 で直した）。
-   [x] `review_system.md` の 4.2 に、判定のツールがワーカーの答えを (A)〜(C) に読み替え、要否の判定の記録の行を作ることを足す。どの手順が呼ぶかは PR-3 で足す（本書を最新に保つ決まり、`review_system.md:12-26`）。
-   [x] ADR-0013 の食い違いの文（`docs/dev/adr/0013-review-setup.md:181`）から判定のツール（`internal/decide`）を外し、残るコマンドの定義だけを述べる文にする（1.2 の 7 つ目）。編集上の訂正として、コミットメッセージの訂正の行と PR の説明に記録する（`docs/dev/conventions/adr.md`）。

**完了の条件:** `make doc-guard` と `make test`（`internal/devguard`・`internal/pipeline`）が通る。

#### ステップ 1-4: PR-1 の確かめ

-   [x] グリーンゲート（`make test && make lint`）、`make doc-guard`、`make deadcode` を通す。
-   [x] PR-1 の説明に、PR-1 だけでは何も `request-decision` を呼ばず、振る舞いが変わらないことを書く。

**完了の条件:** 上の 3 つが通る。

### PR-1 作成ポイント: decide request-decision mode

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `feat(0168): 判定のツールに手動の PR レビューの要否の読み替えを足す`

**レビュー観点**: 読み替えの表の 8 行が設計 3.2 の順で当たり、各行がその行だけの入力のテストで固定されていること / 答えの形の確かめが、繰り返した項目や余分な項目を直さずに (B) にし、`criteria` の重複した数は受け入れること / 「数える段」の失敗だけが (A) になり、それより前の失敗は何も出さないこと / 記録の行が決まった値だけからでき、`<MODEL>` の字を拒むこと

**実装モデル要件**: high

**判定理由**: ステップ 1-1 は、ADR-0013 のレビューの関門の一部となる、信頼しないワーカーの答えの読み取りと読み替えの規則で、mkplan の panel-mode の引き金（関門の手順）に当たる。軽いモデルでは、形でない答えを直して読んだり、数える段の失敗を (C) に倒したりして、関門を弱めるおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1458
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 1-5: ハーネスの `subagent-role` の `high`

**変更するファイル:** `.claude/commands/_lib/harness.md`、`.claude/commands/_lib/harness-claude.md`、`.claude/commands/_lib/harness-antigravity.md`

-   [x] `harness.md` の操作の一覧の `subagent-role`（`:51`）に、役割 `high` と用途（作成コマンドの宣言付きの `/fixpr` の Triage と Fix、`/runplan` の (A) の CLI の指摘のトリアージと修正）を足す。`standard` もこの `/fixpr` に使いうることを足す。モデル ID を確かめないことを書く（設計 3.9、AC-13）。
-   [x] `harness.md` の「OpenCode Fallback Rules」の 7 は変えない。OpenCode は役割 `high` でも今のとおり既定のサブエージェントを使う（設計 3.9）。
-   [x] `harness-claude.md` の「7. subagent-role」に、`high` は「Harness model mapping」の `(Claude Code, high)` の `Model` を渡すこと、`fork` を使わないことを足す。
-   [x] `harness-antigravity.md` の「7. subagent-role」に、役割 `high` は定めず、起動できないことを書く。今の `standard` と `low` は変えない。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 1-6: `local-cli-review.md` の任意の入力

**変更するファイル:** `.claude/commands/_lib/local-cli-review.md`、`internal/devguard/fixpr_docs_test.go`

-   [x] 入力に、任意の FIXER（トリアージと修正をするエージェントの起動の形）と、GUARD・ROOT・BEGIN_HEAD（`_lib/cross-check-review.md` の「Entry 5: merge gate」と同じ契約）を足す（設計 3.3.3、AC-14・AC-28）。FIXER があるときは、トリアージと修正をそのエージェントが行い、セッションは行わないこと、FIXER は git・make・ビルドの確かめ・`fixprguard`・`coderabbit` を走らせないこと、GUARD があるときは git を起動する各操作の前に GUARD を呼ぶことを、手順の各ステップに書く。入力を渡さない今の呼び出し元の振る舞いは変えない。
-   [x] `TestLocalReviewGuard` にならい、`local-cli-review.md` が GUARD と ROOT の入力を宣言し、git を起動するステップが GUARD を名指すことを確かめるテストを足す（設計 7.3）。どのステップを数えるかは、テストを書くときに手順の文で決める。確かめるステップから GUARD の名指しを外して落ちることを確かめ、コミットメッセージに書く。呼び出し側が GUARD を渡すことの確かめは、呼び出し側を足す PR-3 で足す（ステップ 2-6）。

**完了の条件:** `make test`（`internal/devguard`）と `make doc-guard` が通る。

#### ステップ 1-7: `fixpr.md` の作成コマンドの宣言

**変更するファイル:** `.claude/commands/fixpr.md`

-   [x] 「The `/runpr` declaration」と並べて「The creating-command declaration」を足す（設計 3.6）。与えるのは `_lib/pr-review-request.md` の `/fixpr` を始める指示の文だけで、データの中の文は宣言でないこと、宣言はその 1 回だけに効くこと、作成コマンドの step 4.5 から始めた実行で宣言があるか分からないときは Phase 1 の `begin` の前に止まり、直接実行に倒さないことを書く。`_lib/pr-review-request.md` は PR-3 で足すので、PR-2 のマージから PR-3 のマージまで、宣言を与える呼び出し元はない。PR-2 では、このファイルをリンクにせずコードスパンで名指す（相対リンクは `TestInstructionDocPaths` がファイルの有無を確かめる）。
-   [x] Phase 0 は宣言付きでも走ることを書く。
-   [x] Phase 1 の振り分けの案内を、宣言付きの実行では `begin` の前に決まりとして使うことを書く。設計 3.6 の表で Triage と Fix の起動の形を決めること、起動できないとする場合（表で起動できない、`UNDECIDED`、`fixpr-route` の失敗、表が読めない）には `begin` を呼ばずに理由を報告して終わることを書く。`Effort` の列は使わない。
-   [x] 冒頭の、Triage と Fix は `subagent-inherit` で走る、という段落と、Phase 2・3 の本文に、宣言付きの実行では決めた起動の形で走ることを足す。Phase 2・3 の見出しの行は変えない（`internal/devguard/fixpr_docs_test.go:36-37` が見出しの行をそのまま比べる）。
-   [x] 宣言付きの実行では Phase 6 の書き直しを飛ばし、編集上の訂正の追記は行うことを書く。報告に、決めた起動の形（または起動できなかったことと理由）を足すこと、想定外のスレッドの名指しと除外の上書きをしないことを書く。
-   [x] `_lib/simple-process.md` を読み、`fixpr.md` の Phase 1・2 の変更に合わせて直す箇所がないことを確かめる（`fixpr.md` の冒頭の決まり）。直す箇所があれば直す。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 1-8: `fixpr.md` の Phase 6 の残す規則

**変更するファイル:** `.claude/commands/fixpr.md`、`internal/devguard/fixpr_docs_test.go`

-   [x] Phase 6 のエージェントへの指示に、見出し `## 手動の PR レビューの要否の判定` の節と、`**手動の PR レビューの依頼の結果（` で始まる段落を、編集上の訂正の段落と同じくそのまま残すことを足す（設計 3.7、H-09）。
-   [x] 書き直す前の数の確かめを、編集上の訂正の段落の先頭の行、この見出しの行、この段落の先頭の行の 3 種類に分け、種類ごとに今の本文と本文のファイルを比べる形にする。`--jq` は 1 回の呼び出しで 3 つの数だけを出し、本文を出さない。どれか 1 種類でも本文のファイルのほうが少なければ、書き直さずに報告に示す。
-   [x] `TestFixprPhase6CountFilter` を、3 種類の数を出す形に合わせる。本文を出さず数だけを出すこと、3 種類を別に数えることを確かめる。数え方の 1 種類を外して落ちることを確かめ、コミットメッセージに書く。見出しと段落の先頭の日本語の文字列は、`correctionOpener`（`internal/devguard/fixpr_docs_test.go:607`）と同じく、CLAUDE.md の「Go Idioms」のガードのテストの文字列の例外（見出し、太字の印）に当たる。

**完了の条件:** `make test`（`internal/devguard`。`jq` が要る）と `make doc-guard` が通る。

#### ステップ 1-9: ADR の食い違いの文と PR-2 の確かめ

**変更するファイル:** `docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0015-untrusted-review-threads.md`、`docs/dev/adr/0055-harness-independent-commands.md`、`docs/dev/guides/review_system.md`

-   [x] ADR-0055 の食い違いの文（`:76`）を消す。ADR-0013 の文（`:181`）から 2 つのアダプタを外す。`harness.md` は「OpenCode Fallback Rules」の 8 を PR-3 で直す（ステップ 2-5）ので外さない。`fixpr.md` と `local-cli-review.md` も、呼び出し元の表と「Convergence policy」が PR-3 まで残るので外さない。ADR-0015 の文（`:96`）から「`fixpr.md` には作成コマンドの宣言がない」を外す。どれも編集上の訂正として記録する（1.2 の 7 つ目）。
-   [x] `review_system.md` の 2.7 の役割の表の `high` の行に、Antigravity では役割 `high` のサブエージェントでファイルを直すエージェントを起動できないことを足す（本書を最新に保つ決まり）。ほかに PR-2 の変更で正しくなくなる記述がないかを、全体像の水準の事実の一覧（`:16-24`）に沿って読む。
-   [x] グリーンゲートと `make doc-guard` を通す。
-   [x] PR-2 の説明に、宣言を与える `_lib/pr-review-request.md` は PR-3 で足すので宣言付きの実行はまだ起きないこと、Phase 6 の残す規則と数え方だけはマージした時からすべての `/fixpr` に効くことを書く。

**完了の条件:** グリーンゲートと `make doc-guard` が通る。

### PR-2 作成ポイント: fixpr creating-command declaration and fixer launch

**対象ステップ**: 1-5 / 1-6 / 1-7 / 1-8 / 1-9

**推奨タイトル**: `feat(0168): 作成コマンドの宣言付きの /fixpr と、ファイルを直すエージェントの起動を足す`

**レビュー観点**: 宣言があるか分からないときに直接実行へ倒さず、`begin` の前に止まること / 起動の形の表が設計 3.6 のとおりで、表にない場合に起動できないとして止まること / `local-cli-review.md` の GUARD が git を起動する各操作の前にあり、FIXER が git やビルドを走らせないこと / Phase 6 の数え方が 3 種類を別に数え、本文を出さないこと

**実装モデル要件**: high

**判定理由**: ステップ 1-7・1-8 は、信頼しないスレッドを処理する `/fixpr` の守り（ADR-0015）と、直すモデルの割り当てを変える手順で、mkplan の panel-mode の引き金（関門の手順）に当たる。軽いモデルでは、宣言が分からないときに直接実行へ倒したり、起動できないときにセッションのモデルで直したりする文を書くおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1463
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: 共有の手順（PR-3）

設計 8 章の 2 つ目である。`request-decision` が `main` にある（PR-1 のマージの後）ことを前提にする。

#### ステップ 2-1: `_lib/pr-review-request.md`

**変更するファイル:** `.claude/commands/_lib/pr-review-request.md`（新規）

-   [x] 新しい共有の手順書を英語で書く（CLAUDE.md の「Document language」の (b)）。ほかの `_lib/*.md` と同じく、冒頭に `description: "Internal: ... (not a command)"` の front matter を置く。次の節を持たせ、各節の中身は設計の該当の節のとおりにする。
    -   入力（Part B が渡すもの: COMMAND、TASK_DIR、`D`、run identifier など）。
    -   要否の判定（設計 3.2）: `origin/main` の版の `pr-review-escalation.md` の「Procedure」を、PR なし、LAST_REVIEWED = `none`、HEAD = `D`、FINDINGS = `none` で走らせること、手順と基準とプロンプトを `origin/main` から読むこと、`<WORKER>` を `pinned-worker` の結果から宣言し理由の文を読み分けないこと、`request-decision` の呼び出し（`_lib/decide-tool.md` の 3 行）と読み方、止まるとき（AC-05〜AC-09）。
    -   記録の行（設計 3.4）: 要否の判定の記録の行は判定のツールの契約にあることを示し、依頼の結果の記録の行の形と値（`_lib/high-review.md` の「Record lines」と同じく、コードブロックか表で形を示す）、作るときと作らないとき、作り方（`review-begin`・`review-check`・`review-push`、メンションの確かめ）、最新の行の読み方（AC-24・AC-25・AC-28）。
    -   PR の説明の節（設計 3.5）: Part B の step 3 が書く節の見出しと中身、PR を開いた後の追記の段落（`append-pr` だけ、`@` と `<` を含めない、メンションの確かめ）、(A) の CLI の修正の編集上の訂正の段落（AC-22・AC-23・AC-25）。
    -   (A) の依頼の前の確かめと投稿（設計 3.3.1）: `origin/main` の `_context.md` から読む値、1 回の `pr-state`、head の一致と 1 回だけの読み直し、`gh pr comment <number> --body "<post-request>"` による 1 件の投稿と `<posted-id>`、fork の PR の扱い（AC-10・AC-11・AC-15・AC-29）。
    -   待機（設計 3.3.2）: `wait --for chosen-review` の呼び出しの形、`runpr.md` の「Reading `wait`」に従う読み方、フォアグラウンドでの繰り返し（AC-12）。
    -   完了した後（設計 3.3.3・3.6）: 確かめの手順の定義の一致（分岐点とのバイト列の比較、指示ファイルと `.claude/` の下のファイルの足し・変え・消し）、作成コマンドの宣言を与える `/fixpr` を始める指示の文、`/runplan` で修正があるときのローカルの CLI レビューの入力（BASE・FIXER・GUARD・ROOT・BEGIN_HEAD・RECORD `return`）、報告（AC-13・AC-14・AC-16）。
    -   止まるか渡すか（設計 3.3.4 の表と、その後の 4 つの項目）（AC-17〜AC-19）。
    -   (B) の問い（設計 3.3.5）（AC-20・AC-21）。
    -   報告の形（設計 4 章）。
-   [x] `append-pr` の節と、記録のコミットを作る節に、**Mention check.** の段落を、今の手順書と同じ形で置く（ステップ 2-6 のテストが読む）。依頼のコメントの投稿の節では、`runpr.md` の step 4 と同じく、`Post request` の本文にメンションの確かめをかけない（本文がメンションそのものなので、かければ (A) が必ず止まる）。この例外は、依頼の投稿の場所を 2 か所に限る `TestPostingCommandsInventory` が固定する。
-   [x] `fixprguard` の呼び出しは、`--protocol` を含めて `runpr.md` と `fixpr.md` の今の形で書く。番号は今の `main` の値である（プロトコル番号は上がらない）。

**完了の条件:** 上の節が揃っている。グリーンゲートはステップ 2-6 の後に確かめる（1.2 の 10 番目）。

#### ステップ 2-2: `_lib/task-pr-handoff.md` の Part B と認可

**変更するファイル:** `.claude/commands/_lib/task-pr-handoff.md`

-   [x] step 2.6 の後に step 2.8 を足す。`_lib/pr-review-request.md` の要否の判定を走らせ、出力の 2 行目で `R` を `git commit --allow-empty` で作り、`R` の親がちょうど 1 つで `D` であること、ツリーが `D` と同じであることを確かめて `D` を `R` に置き換える。確かめが通らないときと判定で止まるときは、push せずに止まる（設計 3.1、AC-01・AC-03）。step 2.6 の 1 と 3（`:275`・`:288`）の「continue to step 3」を、step 2.8 へ進む形に直す（直さないと、`VALID` のときに step 2.8 を飛ばして step 3 へ進む）。step 3 の冒頭の、`<D>` は step 2.6 が返した `D` である、という文（`:294-295`）は、step 2.8 を走らせた実行では `<D>` を `R` とする形に直す（直さないと、`<D>` が `R` の前のコミットに戻る）。
-   [x] step 3 に、step 2.8 を走らせた実行では、push の直前に `HEAD` が `R` と違えば今の立て直しをせずに止まる規則を足す。PR の本文の最後に要否の判定の節を置くこと（step 2.8 を走らせた実行だけ）、「push の直前の判定」の行には step 2.6 が返したコミットを書くことを足す（設計 3.1）。
-   [x] step 4 の後に step 4.5 を足し、`_lib/pr-review-request.md` の (A)・(B) の手順を呼ぶ。step 5 の知らせと step 6 の報告を、step 4.5 が止まらずに終わった後に移す。止まったときは、`_lib/pr-review-request.md` の報告をする（AC-02）。
-   [x] 冒頭の、Part B はローカルの CLI レビューを走らせないという文（`:15-20`）、作成コマンドはレビューを待たないという文（`:26-32`）、step 6 の「PR レビューを待たずに止まる」（`:499`）を、(A) の待機と処理と AC-14 の例外に合わせて書き直す。
-   [x] step 2.8 の `R` のメッセージは、記録の行の接頭辞で始まらない件名（例: `chore: record the manual PR review decision`。言い回しは書くときに決める）と、本文の判定のツールの 2 行目の記録の行からなる形にする。コミットの前に、メッセージに `<mention-check>` をかける段落を、今の手順書と同じ形で置く（設計 3.4、AC-25。ステップ 2-6 の `TestRecordCommitsCheckMention` が読む）。
-   [x] Part A の step 3 の、既存の PR があるときに止まる規則は変えない（AC-04。7 章の差分の記録で読む）。
-   [x] 「Authorization」に、その PR に限って、設計 3.8 の「認可」の操作を足す（AC-27）。

**完了の条件:** 上の変更が揃っている。グリーンゲートはステップ 2-6 の後に確かめる。

#### ステップ 2-3: 作成コマンドの定義

**変更するファイル:** `.claude/commands/mkreq.md`、`.claude/commands/mkarch.md`、`.claude/commands/mkplan.md`、`.claude/commands/runplan.md`

-   [x] `mkreq.md` の「Authorization」の段落に、(A)・(B) の操作を足す（AC-27）。
-   [x] 4 つのコマンドの報告に、要否の判定の結果と (A) の結果を足す。手順は Part B に任せ、書き写さない（要件 4.5）。`runplan.md:302` 付近の、PR を開いて止まる、という記述に、(A) のときに待って処理することを足す。
-   [x] `mkplan.md` の step 5〜6 と step 8.5 は `_lib/simple-process.md` が使うので、変えるときは `simple-process.md` を読み合わせる（`mkplan.md` の冒頭の決まり）。報告の step 11 だけを変える見込みである。

**完了の条件:** 上の変更が揃っている。グリーンゲートはステップ 2-6 の後に確かめる。

#### ステップ 2-4: `local-cli-review.md` の呼び出し元

**変更するファイル:** `.claude/commands/_lib/local-cli-review.md`

-   [x] 冒頭の呼び出し元の一覧と RECORD の表に、`_lib/pr-review-request.md`（RECORD `return`）を足す（AC-14、1.2 の 6 つ目）。`TestLocalCLIReviewCallers` の `callerPairs` は、項目の最初のコードスパンをファイル名（`path.Base`）と比べる。そのため、項目は今の項目と同じくファイル名 `pr-review-request.md` と節の名前で書く。

**完了の条件:** 上の変更が揃っている。グリーンゲートはステップ 2-6 の後に確かめる。

#### ステップ 2-5: 投稿の場所と関門の一覧

**変更するファイル:** `.claude/commands/_context.md`、`.claude/commands/runpr.md`、`.claude/commands/fixpr.md`、`.claude/commands/_lib/harness.md`、`.claude/commands/_lib/pr-review-escalation.md`

-   [x] `_context.md` の「Rejected mentions」の行、「PR reviewers」の説明文、「Guard tool」の行に、`_lib/pr-review-request.md` の依頼の投稿（(B) から入るものを含む）と、そこで使う `fixprguard` の呼び出しを足す（設計 3.8、AC-26）。
-   [x] `runpr.md:2033-2034` の文の前後の完全な形を確かめたうえで、投稿してよい場所を「`runpr.md` の step 4 と `_lib/pr-review-request.md` の依頼の投稿」に直す。`runpr.md` のほかの文は変えない（AC-26・AC-31）。
-   [x] `fixpr.md` の「Convergence policy」（`:172-176`）の、依頼は `runpr.md` の step 4 だけ、という記述に、作成コマンドの (A) を足す。
-   [x] `harness.md` の「OpenCode Fallback Rules」の 8 の、エスカレーションの判定の項（今は `/runpr` の使い方だけを述べる）に、作成コマンドでは `<WORKER>` を `not-run` として (B) になることを足す（設計 2.2 の「OpenCode の規則を含む」、設計 3.2）。
-   [x] `pr-review-escalation.md` の冒頭（依頼は `runpr.md` の step 4 で利用者が選んだときだけ、答えを使うのは `runpr.md` の step 3 だけ）を直し、入力の PR を任意とし、基準 4 の関門の一覧に設計 3.8 の「関門の一覧」の項目を足し、「Procedure」の手順 3 に、求める呼び出し元へワーカーの答えそのもの（1 行目のモデルの宣言より後）と起動の結果（`ran` か `not-run`）を返すことを足す。基準 1〜3・5、「None applies to」、手順 1・2 は変えない（AC-30・AC-31）。

**完了の条件:** 上の変更が揃っている。グリーンゲートはステップ 2-6 の後に確かめる。

#### ステップ 2-6: 文書のガードのテスト

**変更するファイル:** `internal/devguard/review_mention_docs_test.go`、`internal/devguard/review_records_test.go`、`internal/devguard/local_cli_callers_test.go`、`internal/devguard/fixpr_docs_test.go`、`cmd/fixprguard/docs_test.go`

設計 7.3 の表のうち、PR-2 で済ませたもの（ステップ 1-6 の GUARD の宣言のテスト、ステップ 1-8 の `TestFixprPhase6CountFilter`）を除いたものを広げ、ステップ 1-6 のテストに呼び出し側の確かめを足す。1.2 の 10 番目のとおり、文書の変更と、それを読むテストの変更は同じコミットに入れる。

-   [x] `TestPostingCommandsInventory`: 依頼の投稿を許す場所に `_lib/pr-review-request.md` の投稿の節を足し、数の決まりを 2 つにする（AC-11・AC-15・AC-26）。
-   [x] `postingSections` と `TestPostingPathsCheckMention`: `_lib/pr-review-request.md` の追記の節を足す。挙げる投稿のコマンドは `fixprguard append-pr` だけにする。依頼のコメントの投稿の節は、投稿がメンションの確かめの例外なので足さない（AC-23・AC-25）。
-   [x] `TestRecordLinePrefixesDistinct`: `Manual PR review outcome:` を比べる接頭辞に足す（`Manual PR review decision:` はステップ 1-3 で足した）。接頭辞は `_lib/pr-review-request.md` の記録の行の節のコードブロックか表から読み、テストに写しを持たない（AC-24）。
-   [x] `TestRecordCommitsCheckMention`: 2 つの記録のコミットを作る節（Part B の step 2.8 と、`_lib/pr-review-request.md` の依頼の結果の記録のコミットの節）を足す（AC-25）。
-   [x] `TestReviewRecordsCallSite`・`TestDecideToolCallForm`: `review-records request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>` の実行を許す実行の一覧（`decideRuns`）と呼び出しの場所に足す。PR-3 の文書がほかの形のスパンで判定のツールを名指すときは、そのスパンを `decideToolNames` に足す。
-   [x] `TestLocalCLIReviewCallers`: 新しい呼び出し元を足す（AC-14）。
-   [x] ステップ 1-6 のテスト: `_lib/pr-review-request.md` が `local-cli-review.md` を呼ぶところで GUARD に `fixprguard review-check` を渡すことの確かめを足す（`TestLocalReviewGuard` の `runpr.md` の step 3 の確かめと同じ形。AC-14・AC-28）。
-   [x] `TestFixprguardCallSites`: `_lib/pr-review-request.md` の呼び出しを足す。`pr-state` と、`wait --for chosen-review` の 2 つの形（投稿した後の `--posted-request` 付きと、`waiting` で投稿しなかったときの形、`internal/devguard/fixpr_docs_test.go:541` の別の鍵）の場面の割り当て、`review-begin`・`review-check`・`review-push`・`append-pr` の置き場所、文書全体の呼び出しの数、`stateSubcommands` の確かめを含める（AC-10・AC-12・AC-28）。
-   [x] `TestDocumentedInvocationsParse`: 文書の一覧に `_lib/pr-review-request.md` を足す（AC-28）。
-   [x] Phase 6 が数える見出しと段落の先頭の文字列が、書く側（節の見出しを書く `task-pr-handoff.md` の step 3 か `_lib/pr-review-request.md`、追記の段落を書く `_lib/pr-review-request.md`）の文字列と同じであることを確かめるテストを、`TestFixprPhase6CountFilter` とは別に足す（AC-22）。日本語の文字列は、ステップ 1-8 と同じくガードのテストの文字列の例外に当たる。
-   [x] 各テストについて、文書の該当の呼び出しや節を壊して落ちることを確かめ、コミットメッセージに書く。`TestFixprRouteCallSite` は変えず、そのまま通ることを確かめる。

**完了の条件:** `make test` と `make doc-guard` が通る。

#### ステップ 2-7: 編集上の訂正の段落の手順

**変更するファイル:** `docs/dev/conventions/requirements_process.md`、`docs/dev/conventions/adr.md`

-   [x] `requirements_process.md` の「Recording in the PR description」（`:467-485`）の `<書いた手順>` の値に `手動の PR レビューの依頼` を足し、PR を作成した後の訂正の段落を足す手順に、(A) のローカルの CLI レビューの修正を足す（設計 3.5、AC-14）。
-   [x] `adr.md` の「After the PR is created」（`:405-412`）の、PR を作成した後の訂正を PR の説明へ運ぶ手順に、同じものを足す。

**完了の条件:** `make doc-guard` が通る。

### フェーズ 3: 文書の追随（PR-3）

設計 8 章の 3 つ目である。フェーズ 2 と同じ PR に入れる（1.2 の 1 つ目）。

#### ステップ 3-1: `CLAUDE.md` とガイドと用語集

**変更するファイル:** `CLAUDE.md`、`docs/dev/guides/review_system.md`、`docs/dev/guides/fixprguard_guide.md`、`docs/dev/guides/chief_guide.md`、`docs/translation_glossary.md`

-   [x] `CLAUDE.md` の「Claude Commands」の 3 つの記述（作成コマンドが PR を開いて止まること、CodeRabbit と Sourcery AI は頼まれたときだけレビューし `/runpr` だけが依頼を投稿すること、PR を作成した後の変更はマージの前のクロスチェックが見ること）を、新しい流れと AC-14 の例外に合わせる（要件 4.5）。
-   [x] `review_system.md` の、レビューが走る段階と条件、手動の PR レビュー、エスカレーションの判定、記録行と判定のツールの記述に、作成コマンドの要否の判定と (A) を足す。冒頭の全体像の水準の事実の一覧に当たる箇所をすべて読む（ADR-0013 の決定 2）。
-   [x] `fixprguard_guide.md` の呼び出すコマンドに作成コマンドを足し、`review-begin`・`review-check`・`review-push` と `wait` の説明に (A) の使い方を足す（要件 2.2）。
-   [x] `chief_guide.md` の #1290 の既知の穴の項に、(A) のバックグラウンドの処理（`/fixpr` の `finish`、step 2.8 の判定のワーカー）のあいだも当たることを足す（設計 5.4）。
-   [x] 用語集に「作成コマンド」「要否の判定」「作成コマンドの宣言」を足す（設計 10 章の H-08）。
-   [x] 上の追記を、設計 1.4（用語）と 2 章、ADR-0013 の決定 2 と照らして読み、照らした箇所を PR の説明に書く（PR のレビューでも読む）。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 3-2: ADR の残りの食い違いの文

**変更するファイル:** `docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0015-untrusted-review-threads.md`、`docs/dev/adr/0046-chief-of-staff.md`

-   [x] `git grep -nE 'issues/1233([^0-9]|$)' origin/main -- docs/dev/adr/` の結果を読み、PR-3 が直した食い違いの文（ADR-0013・0015・0046）だけを消す（1.2 の 7 つ目）。編集上の訂正として記録する。消した後に作業ツリーで同じ `git grep`（`origin/main` の代わりに作業ツリー）を走らせ、#1233 を指す食い違いの文が残っていないことを確かめる。
-   [x] ADR-0013 の決定 5、ADR-0015 の決定 6、ADR-0046 の決定 6、ADR-0055 の決定 7 を読み、PR-1〜3 の実装と食い違わないことを確かめる。食い違う箇所があれば、決定を変えない範囲で直し、PR の説明に書く。決定を変える必要があれば、決定の変更として人に問う。

**完了の条件:** `make doc-guard` が通る（`TestADRRecords` を含む）。

#### ステップ 3-3: PR-3 の確かめ

-   [x] AC-04・AC-31・AC-32 の差分の記録（7 章）を、`/runplan` が `requirements_process.md` の「`diff` verification」のとおりに書く。
-   [x] 1.1 の PR-3 の箇所を 1 つずつ読み、設計と食い違う記述が残っていないことを確かめる。
-   [x] PR-3 の説明に、次の 2 つを書く。PR-3 を開くときは、`origin/main` の `pr-review-escalation.md` がワーカーの答えを返さないので (B) になること（設計 3.2）。(B) で頼むと答えても、`_lib/pr-review-request.md` が分岐点にないので、スレッドを処理せずに人に渡ること（設計 1.2）。
-   [x] PR-3 を開く `/runplan` は、PR-3 のブランチの新しい step 2.8・step 3・step 4.5 を走らせる。止まったときは、次のようにする。
    -   PR を開く前に止まり、原因が新しい文の誤りだと確かめられたとき: ブランチで直して走らせ直す。止まった箇所と直した内容を PR の説明に書く。
    -   PR を開く前に止まり、直しても開けないとき、または原因が新しい文の誤りか、手順が正しく止めたものか（状態の確かめの違いや、`HEAD` が `R` と違うことなど）を分けられないとき: PR を開かずに止まり、どう進めるかを人に問う。止めた関門を通すために手順を書き換えない。経過を PR の説明に書く。
    -   PR を開いた後（step 3 の `gh pr create` の後、step 4、step 4.5）に止まったとき: 走らせ直さない（走らせ直しは Part A の step 3 で止まる。AC-04）。止まるか渡すかは設計 3.3.4 の表のとおりにし、表にない場面は止まる。新しい文の誤りが原因なら、報告に誤りの箇所を示し、人がそれを PR のレビューのスレッドに書いてから `/runpr` を走らせる。`/runpr` は未解決のスレッドがあるときだけ `/fixpr` を走らせるので、スレッドがないと誤りが残ったままマージの問いに進む。
-   [-] chief に出た (B) の表示は人が観察し、9 章の実地の確かめの issue に記録する。（PR-3 を開いた後の人の観察なので、`/runplan` は行わない）
-   [x] グリーンゲートと `make doc-guard` を通す。

**完了の条件:** グリーンゲートと `make doc-guard` が通る。

### PR-3 作成ポイント: pre-human manual PR review procedure

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 3-1 / 3-2 / 3-3

**推奨タイトル**: `feat(0168): PR を作るコマンドで手動の PR レビューの要否を判定し、人のレビューより前に頼む`

**レビュー観点**: step 2.8 が `D` を `R` に置き換える確かめと、step 3 で `HEAD` が `R` と違えば止まる規則 / 投稿の前の確かめと待機と止まるか渡すかの表が設計 3.3 と同じで、`/runpr` の規則を引いていること / 確かめの手順の定義の一致が通らないときにスレッドを処理しないこと / `runpr.md` と `pr-review-escalation.md` の差分が投稿の場所と設計 3.8 の箇所に限られること

**実装モデル要件**: high

**判定理由**: ステップ 2-1・2-2 は、利用者のアカウントでの投稿と信頼しないスレッドの処理を作成コマンドに広げる関門の手順で、mkplan の panel-mode の引き金（関門の手順）に当たる。軽いモデルでは、止まるべき場面で渡したり、確かめの手順の定義の一致を飛ばしてスレッドを処理したりする文を書くおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1467
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 確かめ |
|---|---|---|
| M1（PR-1） | `review-records request-decision` とそのテスト、`decide-tool.md`・`CLAUDE.md`・`package_reference.md`・`review_system.md` の記述 | グリーンゲート、`make doc-guard`、`make deadcode` |
| M2（PR-2） | `subagent-role` の `high`、`local-cli-review.md` の任意の入力、`fixpr.md` の作成コマンドの宣言と Phase 6、そのガードのテスト、`review_system.md` の役割の表 | グリーンゲート、`make doc-guard`。手順の文の振る舞いは PR のレビューで読む |
| M3（PR-3） | `_lib/pr-review-request.md`、Part B と認可、作成コマンドの報告、投稿の場所と関門の一覧、ガードのテスト、`CLAUDE.md`・ガイド・用語集、ADR の食い違いの文の削除 | グリーンゲート、`make doc-guard`、AC-04・AC-31・AC-32 の差分の記録。手順の文の振る舞いは PR のレビューで読む |

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | 判定のツールの `request-decision` とテスト、その記述 | high | auto |
| PR-2 | 1-5 / 1-6 / 1-7 / 1-8 / 1-9 | ハーネスの `subagent-role` の `high`、`local-cli-review.md` の入力、`fixpr.md` の作成コマンドの宣言と Phase 6、ガードのテスト | high | auto |
| PR-3 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 3-1 / 3-2 / 3-3 | 共有の手順と Part B、投稿の場所と関門の一覧、ガードのテスト、文書の追随 | high | auto |

PR-3 は PR-1 が `main` に入った後に作る。PR の番号の順に進めれば、この順になる。PR-3 を開く `/runplan` は、PR-3 のブランチの新しい Part B に従って step 2.8 を走らせ、(B) の問いで人の答えを待つ（1.2 の 2 つ目）。chief が自動で送ったときは、問いは chief に「質問で停止」として出る。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計 7.1 のとおりである。`request-decision` の読み替えの表の各行、答えの形、引数の拒否、記録の行の形を、`internal/decide/request_decision_test.go` の表駆動のテストで確かめる（ステップ 1-2）。補助は今の `setupReviewRecordsRepo` を使い、新しい補助のファイルは作らない（`docs/dev/conventions/test_organization.md`）。
-   **結合テスト:** 設計 7.2 のとおり、ない。作成コマンドの流れは手順書であり、手動の PR レビューの依頼は外部のサービスを使う。
-   **文書のガードのテスト:** 設計 7.3 の表のとおり、エージェントが信頼の境界で走らせるコマンド（依頼の投稿の場所、メンションの確かめ、`fixprguard` の呼び出し、判定のツールの呼び出し、Phase 6 の `--jq`）と、記録の行の接頭辞を確かめるテストを広げる（ステップ 1-6・1-8・2-6）。手順の文の意味は PR のレビューで読む（CLAUDE.md の「Document tests check values, structure, and executable examples, never prose」）。
-   **後方互換:** 判定のツールの今のモードのテスト（`internal/decide`・`internal/devscripts`）を変えずに通す（AC-31）。`local-cli-review.md` の任意の入力と `fixpr.md` の宣言は、渡さない今の呼び出し元の振る舞いを変えない。PR-2 で変えるガードのテストは `TestFixprPhase6CountFilter`（ステップ 1-8）と、足す GUARD の宣言のテスト（ステップ 1-6）だけで、ほかは変えずに通す。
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
| PR-2 のマージから PR-3 のマージまで、`fixpr.md` が存在しない `_lib/pr-review-request.md` を名指す | その間は宣言を与える呼び出し元がなく、振る舞いは変わらない。リンクにせずコードスパンで名指す（ステップ 1-7）。PR-2 の説明に書く（ステップ 1-9） |
| PR は番号の順に 1 つずつ進むので、PR-1 のレビューが長引くと全体が遅れる | 受け入れる。`/runplan` は前の PR が開いているあいだ次の PR を始めず、PR-1 と PR-2 は ADR-0013 の同じ行と `review_system.md` を変えるので、並べて進めない |
| PR-3 を開く実行が、PR-3 で足す手順の誤りで止まる | PR を開く前に止まれば、新しい文の誤りだと確かめられたときだけブランチで直して走らせ直し、それ以外は人に問う。開いた後に止まれば、走らせ直さず、人が誤りをレビューのスレッドに書いて `/runpr` の中の `/fixpr` で直す（ステップ 3-3） |
| 実地の確かめで (A) を通すとき、CodeRabbit の割り当てをほかのタスクと分け合う | 確かめ用の PR を作らず、(A) になった PR で観察する（1.2 の 2 つ目）。割り当て切れは設計 3.3.4 のとおり人に渡る |
| 依頼の投稿やスレッドの処理の守りが、`/runpr`・`/fixpr` と食い違う | `_lib/pr-review-request.md` は `runpr.md` の規則を引き、写さない（ステップ 2-1）。`fixprguard` の呼び出しの形は、`TestFixprguardCallSites` と `TestDocumentedInvocationsParse` が確かめる |

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [x] PR-2 マージ済み（対象ステップ: 1-5 / 1-6 / 1-7 / 1-8 / 1-9）
- [ ] PR-3 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 3-1 / 3-2 / 3-3）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

テストの場所は、`internal/decide/request_decision_test.go` を `rd_test`、`internal/devguard/` を `dg/` と略す。作成コマンドの流れ（Part B、`_lib/pr-review-request.md`、`fixpr.md` の宣言、ハーネスの文書）は、エージェントが読む手順の文であり、手順の文を実行して確かめるテストはない。そのため、その振る舞いは `manual`（PR のレビューで設計と照らして読む）とする（タスク 0166 の 7 章と同じ扱い）。そのうち、エージェントが信頼の境界で走らせるコマンドの形と場所は、文書のガードのテスト（`static`）で確かめる。

| AC | 種別 | 検証 | ステップ |
|---|---|---|---|
| AC-01 | manual | Part B の step 2.8 の位置（`CHECKS` と step 2.6 の後）と、判定が 1 回だけ走ることを、設計 3.1 と照らして PR-3 のレビューで読む | 2-2 |
| AC-02 | manual | step 5・6 が step 4.5 の後に移り、止まったときの報告が分かれることを PR-3 のレビューで読む | 2-2 |
| AC-03 | manual | step 2.8 と step 3 で止まるときに push も PR の作成もしないこと、引き継ぎの後の走らせ直しで step 2.8 が走ることを PR-3 のレビューで読む | 2-2 |
| AC-04 | diff | 下の差分の記録で、`task-pr-handoff.md` の Part A の step 3 が変わっていないことを読む | 2-2 |
| AC-05 | test | `rd_test` に足す、同じ `skip` の答えと、中身のないコミットだけの範囲での `request` の答えが、`<SIDE>` が `heavy` でも `light` でも (C) になるテスト | 1-1・1-2 |
| AC-06 | test + manual | `rd_test` に足す表の各行のテスト（`criterion-4`・`seen`・`unseen`・`skip` の行、行の順、`<PLAN>` と `<SIDE>` の受け渡し、数える段の失敗と、その前の失敗）。ビルドの失敗で止まることは、`_lib/pr-review-request.md` の読み方を PR-3 のレビューで読む | 1-1・1-2・2-1 |
| AC-07 | test + manual | `rd_test` に足す `not-run`・`malformed`・`inconsistent`・`ask` の行と答えの形のテスト、`<MODEL>` が当たらないときのテスト、行の順のテスト。`<WORKER>` を `pinned-worker` の結果から宣言することは PR-3 のレビューで読む | 1-1・1-2・2-1 |
| AC-08 | test + manual | `rd_test` の `not-run` の行のテスト。OpenCode で `<WORKER>` が `not-run` になることは、`harness.md` の OpenCode の規則と `_lib/pr-review-request.md` を PR-3 のレビューで読む | 1-2・2-1・2-5 |
| AC-09 | manual | 状態の確かめを「Procedure」のとおりに行い、違いで止まることを PR-3 のレビューで読む | 2-1 |
| AC-10 | static + manual | `dg/fixpr_docs_test.go::TestFixprguardCallSites`・`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse`（`pr-state` の呼び出しの形）。確かめる項目と読み方が `runpr.md` の規則を引くことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-11 | static + manual | `dg/review_mention_docs_test.go::TestPostingCommandsInventory`（依頼の投稿は `Post request` だけを本文とし、決まった 2 か所だけにある）。`waiting` のときに投稿しないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-12 | static + manual | `TestFixprguardCallSites`・`TestDocumentedInvocationsParse`（`wait --for chosen-review` の形）。読み方が `runpr.md` の「Reading `wait`」を引くことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-13 | manual + static | 宣言、起動の形の表、起動できないときの扱い、Phase 6 を飛ばすこと、ハーネスの `subagent-role` の `high` は PR-2 のレビューで、確かめの手順の定義の一致は PR-3 のレビューで読む。補いとして、`dg/review_records_test.go::TestFixprRouteCallSite` が、振り分けを走らせるのが今のとおり `fixpr.md` だけであることを確かめる（AC-13 の振る舞いそのものは確かめない） | 1-5・1-7・2-1 |
| AC-14 | static + manual | `dg/local_cli_callers_test.go::TestLocalCLIReviewCallers`、ステップ 1-6 で足しステップ 2-6 で広げる GUARD の配線のテスト（宣言と、呼び出し側が渡すこと）。タスク文書の PR で走らせないこと、FIXER の扱いは PR-2・PR-3 のレビューで読む | 1-6・2-1・2-4・2-6 |
| AC-15 | static + manual | `TestPostingCommandsInventory`（`_lib/pr-review-request.md` の依頼の投稿は 1 つ）。修正の後にもう一度投稿しないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-16 | manual | 報告の項目と、本文を写さないことを PR-3 のレビューで読む | 2-1 |
| AC-17 | manual | 止まるか渡すかの表の止まる行を、設計 3.3.4 と照らして PR-3 のレビューで読む | 2-1 |
| AC-18 | manual | 表の渡す行と「渡すとき」の項目を PR-3 のレビューで読む | 2-1 |
| AC-19 | manual | 「渡す途中の失敗」「止まるとき」「追記の失敗」の項目を PR-3 のレビューで読む | 2-1 |
| AC-20 | manual | (B) の問いの選択肢と、問いの前に示すものを PR-3 のレビューで読む | 2-1 |
| AC-21 | manual | 「頼む」「頼まない」と、当たらない答えを問い直すことを PR-3 のレビューで読む | 2-1 |
| AC-22 | static + manual | ステップ 2-6 で `TestFixprPhase6CountFilter` とは別に足す、数える文字列と書く文字列の一致の確かめ。節の中身と `reason` を写さないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-23 | static + manual | `TestPostingCommandsInventory`・`TestPostingPathsCheckMention`（追記の節が投稿するのは `fixprguard append-pr` だけ）。今の本文を読まないことは PR-3 のレビューで読む | 2-1・2-6 |
| AC-24 | test + static + manual | `rd_test` に足す記録の行の形のテスト（`<START12>` が分岐点であること、`criteria` の並び）、`dg/review_records_test.go::TestRecordLinePrefixesDistinct`。依頼の結果の記録の行を作るときと作らないときは PR-3 のレビューで読む | 1-2・2-1・2-6 |
| AC-25 | static + manual | `dg/review_records_test.go::TestRecordCommitsCheckMention`、`TestPostingPathsCheckMention`。追記の段落に `@` と `<` を含めないことは PR-3 のレビューで読む | 2-1・2-2・2-6 |
| AC-26 | static + manual | `TestPostingCommandsInventory`（依頼の投稿の場所は 2 か所）、`dg/review_mention_docs_test.go::TestMentionsOnlyInAllowedRows`（変えずに通す）。`_context.md` と `runpr.md` の文は PR-3 のレビューで読む | 2-5・2-6 |
| AC-27 | manual | `mkreq.md` と `_lib/task-pr-handoff.md` の「Authorization」を、設計 3.8 と照らして PR-3 のレビューで読む | 2-2・2-3 |
| AC-28 | static + manual | `TestFixprguardCallSites`・`TestDocumentedInvocationsParse`・ステップ 1-6 とステップ 2-6 の GUARD の配線のテスト。PR を開いた後の書き込みと push が `fixprguard` だけを通ることは PR-3 のレビューで読む | 1-6・2-1・2-6 |
| AC-29 | manual | 依頼の前の `pr-state` の `head` が fork を示したときに止まることを PR-3 のレビューで読む | 2-1 |
| AC-30 | manual | `pr-review-escalation.md` の基準 4 の関門の一覧と ADR-0013 の関門の一覧を、設計 3.8 と照らして PR-3 のレビューで読む | 2-5・3-2 |
| AC-31 | diff + test | 差分の記録（下）。`/runpr` の通常の進め方へ戻す道が使う Part B の step 3 の変更も読む。判定のツールの今のモードのテスト（`internal/decide`・`internal/devscripts`）を変えずに通す | 1-1・2-2・2-5 |
| AC-32 | diff | AC-31 と同じ差分の記録で、`runpr.md` の `LAST_REVIEWED` の規則が変わっていないことを読む | 2-5 |

`_checks/` の一時スクリプトは使わない。AC-04・AC-31・AC-32 の `diff` は、文書の変更の小さい差分なので、記録した差分を読む形にする（`docs/dev/conventions/requirements_process.md` の「`diff` verification」）。読むときは次を確かめる。

-   `runpr.md` の差分が、投稿の場所の文だけであること。
-   `pr-review-escalation.md` の差分が、冒頭・入力の PR・基準 4 の関門の一覧・「Procedure」の手順 3 に限られ、基準 1〜3・5、「None applies to」、手順 1・2 を変えていないこと。
-   `task-pr-handoff.md` の差分が、Part A の step 3 を変えていないこと（AC-04）。Part B の step 3 の変更が step 2.8 を走らせた実行だけに効き、`/runpr` の通常の進め方へ戻す道（step 2.8 を走らせない）の振る舞いを変えないこと（AC-31）。

`fixpr.md` の Phase 6 の変更（PR-2）は、`/runpr` から呼ぶ `/fixpr` にも効く。これは設計 3.7 が決めた `/fixpr` の変更であり、`/runpr` の手順の変更ではないので、この記録には含めない。

Diff record (AC-04・AC-31・AC-32):

- Compared paths: `.claude/commands/runpr.md`, `.claude/commands/_lib/pr-review-escalation.md`, `.claude/commands/_lib/task-pr-handoff.md`
- Merge-base: `b668ef47a3e8c6d33f022ce4f7a3e9a557576895`
- Compared commit: `117e67ef3bf3370ac4ee41ebd4e1147c6a08c961`

Path diff:

```text
diff --git a/.claude/commands/_lib/pr-review-escalation.md b/.claude/commands/_lib/pr-review-escalation.md
index b5e8abb87233da5d69037779ad0417d276a642cc..700f00fcb872fd3fb3dc56e1a31f07d365e10838 100644
--- a/.claude/commands/_lib/pr-review-escalation.md
+++ b/.claude/commands/_lib/pr-review-escalation.md
@@ -7,7 +7,9 @@ description: "Internal: whether to recommend a manual PR review in runpr's merge
 Neither reviewer runs an automatic PR review in this workflow: CodeRabbit's
 are turned off (`.coderabbit.yaml`), and Sourcery AI's are kept off by its
 review label allowlist. A manual PR review (CodeRabbit or Sourcery AI) is
-requested only when the user chooses it in `runpr.md` step 4. Changes are
+requested only when the user chooses it in `runpr.md` step 4, and, from
+CodeRabbit alone, by the commands that open a task PR right after they open it
+(`_lib/pr-review-request.md`). Changes are
 reviewed locally: by the local CLI review (CodeRabbit CLI;
 `_lib/local-cli-review.md`) once per implementation PR and standalone
 change, and by the
@@ -16,13 +18,19 @@ opens and, in `runpr.md` step 3, before the merge (the merge gate).

 This file judges whether unreviewed changes since LAST_REVIEWED (or since the
 merge-base with `origin/main` when LAST_REVIEWED is none) are of a kind the
-local review cannot stand in for. Its answer never posts a request by itself:
-`runpr.md` step 3 uses it (together with COVERAGE) only to decide whether the
-merge question in step 4 recommends "先に PR レビューを依頼" or merging.
+local review cannot stand in for. This file never posts a request. Two callers
+use its answer:
+
+- `runpr.md` step 3 uses it (together with COVERAGE) only to decide whether the
+  merge question in step 4 recommends "先に PR レビューを依頼" or merging;
+- `_lib/pr-review-request.md`, "The decision", passes the worker's reply to
+  the decision tool (`review-records request-decision`), which decides whether
+  the command requests the review, asks the human, or does neither.

 ## Inputs the calling command must supply

-- **PR** — the PR number.
+- **PR** (optional) — the PR number. A caller that decides before its PR opens
+  has none; the Procedure does not use it.
 - **LAST_REVIEWED** — the commit of the last completed manual PR review (the
   union of CodeRabbit and Sourcery AI manual completion markers), as `runpr.md` step 3,
   "LAST_REVIEWED", defines it, or `none` when there is none.
@@ -105,7 +113,16 @@ or merging.
    `cross-check-light` rows of `_context.md`, "Harness model mapping"); and
    `fixprguard` (`pr-state` and its items `review-state`, `mentions`, and
    `ci-checks`, `wait`, and the merge gate's `review-begin`, `review-check`, and
-   `review-push` included). A change to another part of a
+   `review-push` included); the whole of `_lib/pr-review-request.md` (its
+   decision and its call of the decision tool, the forms of its record lines
+   and how they are read, its procedures for (A) and (B), its table of when
+   to stop and when to hand over, and what it does with the answer in (B)), and
+   the decision tool's `request-decision`; `_lib/task-pr-handoff.md`, Part B
+   steps 2.8 and 4.5, and the comparison of `HEAD` in its step 3;
+   `fixpr.md`'s creating-command declaration, its table of launch forms
+   included; the FIXER and GUARD of `_lib/local-cli-review.md`; and the role
+   `high` of the harness's `subagent-role` with how each adapter carries it
+   out. A change to another part of a
    command document is judged by the other criteria.
 5. **Add a mechanism the earlier review never saw.** A new code path, concurrency,
    or state that did not exist at `<range-start>`.
@@ -164,4 +181,10 @@ change to a cache write or to a review gate touches the fourth.
    section), stop the calling command instead, using no result, and report
    the parts that differ.
 3. Return the decision and its reason to the calling command, which reports the
-   reason whatever the decision is.
+   reason whatever the decision is. To a caller that asks for them
+   (`_lib/pr-review-request.md`), return instead the launch result and the
+   worker's reply as it came: `ran`, with everything after the first-line
+   model declaration, unrepaired and whatever its form, and the model ID
+   `pinned-worker` verified; or `not-run`, with no reply, when the worker did
+   not run or did not reply (each cause of `ask` in step 2 but the form of the
+   reply). The stops of step 2 are the same for both.
diff --git a/.claude/commands/_lib/task-pr-handoff.md b/.claude/commands/_lib/task-pr-handoff.md
index f2a57669e4f2485662bbdefdfc3c846492b30aa0..51b46d229db4d7ce93fb1085a5bbd9c1a773113b 100644
--- a/.claude/commands/_lib/task-pr-handoff.md
+++ b/.claude/commands/_lib/task-pr-handoff.md
@@ -13,18 +13,24 @@ Part A" (before it writes anything) and "Part B" (after its last commit), and
 supplies the inputs below.

 Project-specific values (feature branch name, reviewer ping, task root, green
-gate) are in `.claude/commands/_context.md`. Part B runs no local CLI review
-(`.claude/commands/_lib/local-cli-review.md`): a task-document PR gets none,
-and `runplan.md` runs it before Part B (its step 7.7 and "Before the PR",
-B1). The review before the PR opens is the cross-check partial review
-(`.claude/commands/_lib/cross-check-review.md`).
+gate) are in `.claude/commands/_context.md`. Before the PR opens, Part B runs
+no local CLI review (`.claude/commands/_lib/local-cli-review.md`): a
+task-document PR gets none, and `runplan.md` runs it before Part B (its step
+7.7 and "Before the PR", B1). The review before the PR opens is the
+cross-check partial review (`.claude/commands/_lib/cross-check-review.md`).
+After the PR opens, step 4.5 may request a manual PR review and process its
+threads (`.claude/commands/_lib/pr-review-request.md`); only there, and only
+for `runplan.md`, the local CLI review runs once more, on the fixes made for
+those threads.

 `<mention-check>` is the mention-check command defined on `_context.md`'s
 "Rejected mentions" row (one `-e` per rejected mention). Never write the
 rejected mentions into a command's own text; read them from `_context.md` when
 you run it.

-These commands do not wait for the review or the merge. The reviewer reviews the
+These commands do not wait for the human's review or the merge. They wait only
+for a manual PR review they requested themselves (Part B step 4.5), and
+process its threads, before they hand the PR over. The reviewer reviews the
 PR and then runs `/runpr <PR>` by hand, which drives it to the merge. It waits for CI and any review threads, resolves the threads, and then asks
 the merge question, which covers the merge and the bookkeeping committed just
 before it (for a task-document PR, setting the document to `approved`), after
@@ -81,8 +87,21 @@ operations this file names: `gh api user`, `gh pr list`, `gh pr view`,
 sub-issues only), `gh issue view` to read the labels of the task's issue
 (Part B step 3), `git push` (including `-u` and
 `git push origin <D>:refs/heads/<current-branch>`),
-`git branch --set-upstream-to` (Part B step 3), and `gh pr create`. Anything else that touches the network is asked for
-first.
+`git branch --set-upstream-to` (Part B step 3), and `gh pr create`. It also
+approves, for that PR only, what Part B step 4.5
+(`_lib/pr-review-request.md`) runs, in a run the `chief` tool sent by itself
+after a merge too:
+
+- posting one request comment with `gh pr comment`, whose body is the
+  `Post request` value;
+- the reads and writes of `fixprguard`'s `pr-state`, `wait`, `append-pr`,
+  `review-begin`, `review-check`, and `review-push`;
+- the operations the "Authorization" of `fixpr.md` lists, in the one run of
+  `/fixpr` it starts with the creating-command declaration;
+- `coderabbit review` on the fixes of an implementation PR.
+
+It approves no merge and no request to another reviewer. Anything else that
+touches the network is asked for first.

 ## Part A — prepare the branch

@@ -272,7 +291,7 @@ Run this after the calling command's last commit, with a clean working tree.
    (`Entry 4`) of `.claude/commands/_lib/cross-check-review.md` with **CROSS_CHECK**.
    1. Run Entry 4's first stage. On `VALID`, keep the returned `D` (the
       exact commit ID passed as `<HEAD>`) and the `origin/main` commit ID
-      from which the launcher was extracted, and continue to step 3. When it
+      from which the launcher was extracted, and continue to step 2.8. When it
       stops, a stop for the handoff ("The handoff stop") included, write its
       stop report in REPORT and stop: push nothing and do not open the PR.
    2. When the first stage ran a remedy (`REMEDY` = `done`), run the
@@ -285,16 +304,46 @@ Run this after the calling command's last commit, with a clean working tree.
          commits follow the checkpoint mark and do not invalidate the cross-check
          record).
    3. Run Entry 4's final stage. On `VALID`, keep the returned `D` and the
-      `origin/main` commit ID, and continue to step 3. When it stops, write
+      `origin/main` commit ID, and continue to step 2.8. When it stops, write
       its stop report (reason, first line of the decision output, stderr on
       failure, current `HEAD`, and commits created) in REPORT and stop: push
       nothing and do not open the PR.

+2.8. Decide whether the PR needs a manual PR review before the human review,
+   and record the decision in a commit.
+   1. Follow `_lib/pr-review-request.md`, "The decision", with COMMAND and
+      TASK_DIR of CROSS_CHECK, the `D` step 2.6 returned, and this run's
+      `<command-run>`. Keep its result, its cause, and the decision record
+      line. When it stops, push nothing, open no PR, and stop with its
+      report.
+   2. Write a message file in the scratchpad: a subject line that starts with
+      no record line prefix (such as
+      `chore: record the manual PR review decision`), and in the body the
+      decision record line, byte for byte as the tool printed it.
+
+      **Mention check.** Before the commit, run `<mention-check> <file>` on
+      the message file. Commit only when it exits `1`: exit code `0` means the
+      text contains a rejected mention, and any other code means the check
+      failed. Never rewrite the text to get past the check.
+      When the check does not pass, push nothing and stop.
+   3. Confirm `git rev-parse HEAD` equals `D`, run
+      `git commit --allow-empty -F <file>`, and let `R` be the commit ID
+      `git rev-parse HEAD` then prints.
+   4. Confirm that `R` has exactly one parent and it is `D`
+      (`git --no-replace-objects rev-list --parents -n 1 <R>` prints `R` and
+      `D` alone), and that both have the same tree
+      (`git --no-replace-objects rev-parse '<R>^{tree}' '<D>^{tree}'` prints
+      one ID twice). Then `R` takes the place of `D` for the rest of Part B.
+      `R` changes no file, so neither CHECKS nor step 2.6 runs again.
+
+   When a confirmation or a command of this step fails, push nothing, open no
+   PR, and stop with the report `_lib/pr-review-request.md`, "Reports", gives.
+
 3. Push and create the PR for the current branch. Ignore the calling command's
    `$ARGUMENTS` here (it is a task or an issue, not a PR or a branch). Let
-   `<D>` be the commit ID `D` step 2.6 returned; for a caller that writes a
-   PR body from this step without running step 2.6 (such as `runpr.md` step 4's
-   return to the full process), `<D>` is `HEAD`. Read the branch's commit
+   `<D>` be the commit ID `R` step 2.8 made; for a caller that writes a
+   PR body from this step without running steps 2.6 and 2.8 (such as `runpr.md`
+   step 4's return to the full process), `<D>` is `HEAD`. Read the branch's commit
    messages and diffs for the body from `origin/main..<D>` and
    `origin/main...<D>`, not `HEAD`. First
    write the title and the body to files, as below, read the issue labels,
@@ -306,7 +355,13 @@ Run this after the calling command's last commit, with a clean working tree.
    When the check fails, do not create the PR: stop and report.

    Right before pushing, confirm `git rev-parse HEAD` equals `<D>`:
-   - When `HEAD` differs from `<D>`, do not push. Run step 2's CHECKS, then
+   - When step 2.8 ran in this run and `HEAD` differs from `<D>` (its `R`),
+     push nothing, open no PR, and stop: the decision did not see the commits
+     after `R`. Report `R`, the current `HEAD`, and the commits between them,
+     as `_lib/pr-review-request.md`, "Reports", says. The next item is not for
+     this case.
+   - When step 2.8 did not run and `HEAD` differs from `<D>`, do not push.
+     Run step 2's CHECKS, then
      run "The validity decision" of `_lib/cross-check-review.md` once
      (`<ENTRY>` = `checkpoint`, `<HEAD>` = `git rev-parse HEAD`, `<SIDE>` =
      the side of CROSS_CHECK's COMMAND by "The PR kind", no remedy).
@@ -435,8 +490,9 @@ Run this after the calling command's last commit, with a clean working tree.
        the pre-push validity check:
        `push の直前の判定: VALID（判定のツール: origin/main <12-hex>、D: <12-hex>、役割: <role>）`
        (using the `origin/main` commit ID from which step 2.6 extracted the
-       launcher and `<D>`, each cut to 12 hex characters, and `<role>` = the
-       side passed to the validity decision that returned `<D>`, written
+       launcher and the `D` step 2.6 returned, not the `R` of step 2.8, each
+       cut to 12 hex characters, and `<role>` = the
+       side passed to the validity decision that returned that `D`, written
        with the translation glossary's terms: `` 重い側（`cross-check`） `` for
        `heavy`, `` 軽い側（`cross-check-light`） `` for `light`, or `なし` when a
        procedure passed none), or
@@ -486,14 +542,26 @@ Run this after the calling command's last commit, with a clean working tree.
      as its own (`対応 issue`), never a closing keyword (`Closes`, `Fixes`,
      `Resolves`): the issue stays open until the task is implemented. The
      Development link comes from the branch (Part A step 4), not from the
-     body. A task whose requirements name no issue gets no such line.
+     body. A task whose requirements name no issue gets no such line;
+   - only when step 2.8 ran in this run, ends with the section
+     `_lib/pr-review-request.md`, "The decision section", gives, as the last
+     section of the body.
 4. Run AFTER_CREATE, if supplied. Before running it (before it makes its
    commit or runs `git push`), confirm `git rev-parse HEAD` still equals
    `<D>`; when it differs, stop and report the PR URL, `<D>`, and the
    current `HEAD` without committing or pushing.
+4.5. When step 2.8 ran in this run, follow `_lib/pr-review-request.md`, "After
+   the PR opens", with the result step 2.8 kept: for (A) it requests the manual
+   PR review, waits for it, and processes its threads; for (B) it asks the
+   human first; for (C) it does nothing. Go on to step 5 when it ends without
+   a stop, a hand-over included. When it stops, do not run steps 5 and 6: give
+   its stop report in REPORT, ping the human reviewer with the PR URL and that
+   report's reason and next action, and stop.
 5. Ping the human reviewer (`_context.md`, "Reviewer ping") in Japanese with the
    PR URL and the next action: review the PR, then run `/runpr <PR>`. If the ping tool is
    unavailable or the ping is not sent, the report in step 6 carries the same
    message.
-6. In REPORT, give the PR URL, the review results, and the same next action.
-   Then stop: do not wait for a PR review and do not merge.
+6. In REPORT, give the PR URL, the review results, the result of step 2.8 with
+   its reason, what step 4.5 did (`_lib/pr-review-request.md`, "Reports"), and
+   the same next action. Then stop: do not wait for the human's review, request
+   no other PR review, and do not merge.
diff --git a/.claude/commands/runpr.md b/.claude/commands/runpr.md
index c85c267264205f6177ca3ed96977104a2b247cc6..3961d5a9a3c9d704b0bf4b2029ab35742e9dee3f 100644
--- a/.claude/commands/runpr.md
+++ b/.claude/commands/runpr.md
@@ -2031,7 +2031,8 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
           `mergepr discard --protocol 5 --state <state-file>`, then post one
           request comment with `gh pr comment <number> --body "<post-request>"`.
           This is the sole posting command exempt from `<mention-check>`, and
-          is allowed only here in step 4. Save the numeric ID after
+          is allowed only here in step 4 and in `_lib/pr-review-request.md`,
+          "Posting the request". Save the numeric ID after
           `#issuecomment-` at the end of the URL `gh pr comment` prints as
           `<posted-id>`.
    3. Wait for the chosen reviewer with `wait --for chosen-review`
```

## 8. 完了基準 (Success Criteria)

-   **機能:** AC-01〜AC-32 が 7 章の検証で確かめられている。
-   **品質:** グリーンゲート（`make test && make lint`）と `make doc-guard` が通る。`make deadcode` が何も出さない。
-   **セキュリティ:** 依頼の投稿の場所が決まった 2 か所だけで、依頼のコメント（`Post request` の本文）を除く投稿する文と、記録のコミットの前にメンションの確かめがある（ステップ 2-1 の例外、ステップ 2-6 のテスト）。`fixprguard` のコードと守りを変えていない。判定のツールが形でない答えを直して読まない（ステップ 1-2 のテスト）。
-   **文書:** 1.1 の各箇所が、変更の後の振る舞いと食い違わない。ADR の #1233 を指す食い違いの文がすべて消えている。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、`/runplan 0168` で PR-1 を実装し、PR を開く。
-   PR-3 を開くときに、(B) の問いが chief に「質問で停止」として現れることを、人が観察する（1.2 の 2 つ目）。
-   PR-3 のマージの後、作成コマンドの判定が (A) になった最初の PR で、人が (A) の全体（依頼、待機、作成コマンドの宣言付きの `/fixpr`、依頼の結果の記録のコミット、追記）を観察する（設計 7.4）。その PR は、確かめの手順の定義の一致の対象のファイルを変えないものに限る。人が実地の確かめの issue を作り、上の観察の結果を記録する。
-   タスクの最後の PR のマージの後、issue #1233 は開いたまま残るので、`/runpr` の案内に従って閉じる。

## 変更履歴

- 2026-12-22 承認（isseis、#1456）
