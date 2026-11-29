# 実装計画書：クロスチェックの部分レビューを重い側と軽い側の役割に分け、強めたプロンプトと単独実行のコマンドを足す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-29 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装概要 (Implementation Overview)

### 1.1. 目的

本書は、[01_requirements.md](01_requirements.md)（以下、要件書。F-001〜F-006、AC-01〜AC-36）と [02_architecture.md](02_architecture.md)（以下、設計書）に基づく実装の計画である。用語は、要件書 6 章と設計書の冒頭の用語（判定のスクリプト・共有の手順・対応表・COMMAND・側・引き継ぎの印・END・入口）を同じ意味で使う。

### 1.2. 実装方針

-   **2 つの PR を順に入れる（設計書 8 章、決定 5）:**
    -   PR-1 は、判定のスクリプトと対応表とテストを入れる。手順は変えず、`origin/main` の古いスクリプトと古い手順で判定されて開く。
    -   PR-2 は、手順・アダプタ・呼び出し元・`/crosscheck`・文書と、パターンの重なりの検査を入れる。新しい手順と PR-1 のスクリプトで判定されて開く。
    -   どちらの PR も、これ以上分けない（設計書 8 章）。
-   **設計は設計書を正本とする:** 各ステップは設計書の節を名指しし、設計の中身を写さない。
-   **Go の製品コードは変えない:** 変えるのは、`.claude/commands/` の手順とスクリプト、`.agents/skills/` の入口、`cmd/yt2column/` のテスト、文書である。
-   **テスト補助のファイルは新しく作らない:** 既存の `rrFixture`（`cmd/yt2column/review_records_test.go`）・`replaceMappingSection`・`replaceContextRow`（`cmd/yt2column/high_review_decision_test.go:191,207`）・`runRRCases`・`filterBash3Cases` を使う（`docs/dev/conventions/test_organization.md`）。
-   **テストは消さない:** 設計書 3.11 の既存の場合は、書き換えるか分ける。消す場合が出たときだけ、[ADR-0037](../../dev/adr/0037-test-deletion-coverage.md) のとおり削除だけの commit に分け、`make coverage-compare` の結果を記録する。
-   **プロトコル番号のあるツールは変えない:** `fixprguard`・`chief`・`mergepr` に触れない。

### 1.3. 既存コード調査結果

`origin/main`（commit `bd1cfee8ace8d3d37c4eb9dacc5430378b755952`）で調べた。設計書が確かめた commit `ff197333` から、`review-records.sh`・`high-review-decision.sh`・`cross-check-review.md`・`task-pr-handoff.md`・`local-cli-review.md`・`harness.md`・`harness-claude.md` は変わっていない（`git diff --stat ff197333 bd1cfee8 -- .claude` で、変わったのは `harness-antigravity.md` の sandbox の 1 項目と `mergemain.md` だけ）。そのため、設計書が引くこれらのファイルの行番号はそのまま使える。テストのファイルは変わったので、下の行番号は `bd1cfee8` のものである。

**判定のスクリプト `.claude/commands/_lib/review-records.sh`（1069 行）:**

-   使い方のコメントは `:5-8`、`cross-check` のモードの契約のコメントは `:93-140` にある。
-   `fail` は、`cross-check`・`fable` のモードでは `MISSING` を標準出力に書く（`:259-266`）。新しいモード `review-range` では `FAIL` を書くように、ここに分岐を足す（設計書 3.4）。
-   表の文法の `Role` の値は 4 つに限る（`:379`）。`cross-check` の行のパターンを `CC` として集める（`:419-421`）。`END` で空なら失敗する（`:434`）。`load_harness_patterns` が `CROSS_CHECK_PATS`・`HIGH_PATS` を作る（`:450-488`）。
-   `cross_check` は、引数が 3 つでなければ失敗する（`:888`）。`run` の記録は `CROSS_CHECK_PATS` のどれかに合えば数える（`:906-910`）。`MISSING <START>` の START は、最初の無効な commit の第 1 親か merge-base である（`:1025-1039`）。
-   モードの振り分けは `:1053-1069` にある。`review-range` の枝を足す。

**判定のスクリプト `.claude/commands/_lib/high-review-decision.sh`:**

-   表の文法の `Role` の値は 4 つに限る（`:206`）。照合に使うのは `Role` が `high` で `Launch` が `agent` の行だけである（`:246-248`）。足すのは `Role` の値 1 つだけである（設計書 3.5）。

**対応表 `.claude/commands/_context.md`:**

-   `cross-check` の行は `:213`（Claude Code）と `:217`（Antigravity）にある。文法の `Role` の説明は `:227`、両スクリプトの集め方の説明は `:239-246` にある。

**テスト（`cmd/yt2column/`）:**

-   `harness_mapping_cases_test.go`:
    -   共通のテスト入力 `mappingValidTable` は `:20-27` にある。`cross-check-light` の行がない。
    -   `mappingGrammarCases` のうち、次の 2 つは、`mappingValidTable` の特定の行を手がかりに書き換える。行を足したり変えたりした後も、それぞれの場合が調べたい規則だけで失敗することを確かめ直す。
        -   「swarm launch with dash pattern」（`:67`）は、Antigravity の `cross-check` の行を手がかりにする。
        -   「unquoted cell」（`:58`）は、`fable` を手がかりにする。
-   `review_records_test.go`:
    -   `crossCheckCases`（`:1447` から）は、実際の `_context.md` で走る。「run record of another model」（`:1721`）は、`claude-opus-example` の記録で `MISSING` を期待する。PR-1 で `claude-opus-*` が軽い側に入ると、4 つ目の引数なしでは `VALID` に変わる（設計書 3.11）。
    -   `TestReviewRecordsCrossCheck`（`:2145`）は、表の文法の場合「zero cross-check patterns」「zero high patterns」（`:2232-2233`）を足して走らせる。
    -   `TestReviewRecordsMode`（`:1308`）、`TestReviewRecordsFableAlias`（`:2296`）もある。
    -   `TestReviewRecordsCallSite`（`:2354`）は、呼び出しの形の定数 `reviewRecordsRunCrossCheck`（`:2331`）と、取り出し・書き出し・実行の 3 行が続く箇所の一覧（`:2370-2378`）を持つ。
    -   `TestRecordCommitsCheckMention`（`:2522`）は、記録の commit を作る節がメンションの確かめを名指すかを、節の一覧で確かめる。新しい節「The handoff stop」は、一覧にない。
    -   bash 3.2 で走らせる場合は、`bash3CrossCheckSubset`（`:1125`）などの集合で選ぶ（`filterBash3Cases`、`:1077`）。新しい場合も、この仕組みに従う。
-   `high_review_decision_test.go`: 共通の入力を使う（`:441,465-475`）。`replaceContextRow(t, mappingValidTable, "`claude-opus-*`", "`-`")`（`:468`）は、最初に現れる `claude-opus-*` を書き換える。そのため、`high` の行より前に `claude-opus-*` の行を置かない。
-   `skills_docs_test.go` の `TestSkillsMatchCommands`（`:200`）・`TestSkillFrontMatter`（`:96`）は、`.claude/commands/` のコマンドと `.agents/skills/` の入口が 1 対 1 であることを確かめる。そのため、`crosscheck.md` と `SKILL.md` は同じ commit で足す。
-   `doctestutil.CommandDocs`（`internal/doctestutil/protocol.go:112`）は `.claude/commands/` と `.agents/skills/` のすべての Markdown を読む。そのため、新しい `crosscheck.md` にも、既存のガード（`TestReviewRecordsCallSite`、メンションのテスト）がそのまま効く。

**手順（`.claude/commands/`）:**

-   `cross-check-review.md` で `cross-check` の役割を名指す箇所は、`:8,32,79,193,210,421,464,590,597,602,617,744,877` である。設計書 3.6.3 が挙げる箇所に加えて、merge の後の確認が「`cross-check` の代わりに `high`」と書く `:421,464` がある。この 2 か所も「COMMAND から引いた役割」に読み替える文に直す。`:877`（「Unconfirmed behavior」）は、0098 の確かめの記録なので、役割の名前を足すだけにする。
-   KIND を渡す箇所は、`task-pr-handoff.md:54-62` と `runplan.md:109,138,287` である。`mkreq.md`・`mkarch.md`・`mkplan.md`・`mkplan2.md` は、Part A の入力を「task-document values」と書くだけで、KIND を自分では書かない（`mkreq.md:130`、`mkarch.md:45`、`mkplan.md:48`、`mkplan2.md:29`）。
-   再実行で止まる箇所は、`mkreq.md:84-95` と `mkarch.md:51` である（設計書 1.3 の引用と同じ行）。
-   push の直前の判定の行は、`task-pr-handoff.md:363,366` にある。この行を読むテストはない。
-   `.agents/skills/weakreview/SKILL.md` が、薄い入口の形の手本である。

**文書:**

-   ADR-0050 は、設計書の PR（#1195）で、設計書の決定をすでに反映している（`docs/dev/adr/0050-fable-partial-review.md:67-68,72-74,97,100,116,150-151,174-175,188-191,198-199,219-220`）。PR-2 では、実装が設計書と違ったところだけを直す。
-   `CLAUDE.md` の部分レビューの段落は `:263-271` にある。`docs/translation_glossary.md` の「クロスチェックの部分レビュー」の行は `:204` にある。`docs/dev/project_overview.md`・`docs/dev/security.md`・`docs/dev/guides/`・`docs/dev/conventions/` には、部分レビューの役割の記述がない。

**具体的な型で振り分ける設計:** ない（Go の製品コードを変えない）。

### 1.4. 計画の際に決めたこと（2026-11-29）

-   **F-003 の実地の確かめは、PR-2 のマージの後に行う。** Antigravity での引き継ぎ（AC-14〜AC-19）は、PR-2 の後の最初の実際の Antigravity の `/mkreq` か `/mkarch` で確かめ、9 章に書く。タスクの issue は、いつもどおり最後の PR のマージで閉じる。人の答え：PR-2 マージ後の初回実行（推奨）。
    -   **理由:** 引き継ぎの手順は、PR-2 が `main` に入って初めて動く。PR-2 のレビュー中に試すには試しのタスク番号が要るが、`numreserve` が作る記録タグは消せない。
    -   **採らなかった案:** 確かめるまで issue を開けておく案。タスクの完了が、いつ来るか分からない次の Antigravity の実行に縛られる。
    -   **ADR:** ADR なし（検証の時期であり、タスク内で閉じるため）。
-   **AC-33 の `diff` の確かめは、`_checks/` のシェルスクリプトで行う。** スクリプトは、merge-base と比べる commit から `## The prompt` の節だけを取り出し、追加の行だけであることを確かめ、追加した行を出力する（7 章の一時スクリプトの記録）。人の答え：`_checks/` のシェルスクリプト（推奨）。
    -   **理由:** 記録した差分の読み取りは、ファイル単位でしか比べられない。PR-2 は `cross-check-review.md` の多くの節を変えるので、ファイル全体の差分は小さくない（`requirements_process.md` §4 の「`diff` verification」）。
    -   **採らなかった案:** 記録した差分の読み取り。上のとおり、長い出力を読むことになる。
    -   **ADR:** ADR なし（検証の形であり、タスク内で閉じるため）。
-   **PR-1 の重い側のテストは、最後の形の表で走らせる。** PR-1 の実際の対応表では、Antigravity の `cross-check` の行が `claude-opus-5-5-medium` のままで、重い側と軽い側のパターンが重なる（設計書 3.2）。そのため、AC-08 の「`heavy` で `claude-opus-5-5-medium` を数えない」場合は、`rrCase.context` で Antigravity の `cross-check` の行を `none` にした表を渡して走らせる。実際の表で同じことを確かめる場合は、PR-2 で足す。
    -   **理由:** PR-1 の実際の表で走らせると、`heavy` でもその記録を数えてしまい、AC-08 を確かめられない。
    -   **ADR:** ADR なし（テストの入力の選び方であり、タスク内で閉じるため）。
-   **PR の種類の表（設計書 3.1）に、値を確かめるガードのテストを足さない。** COMMAND ごとの側の値と、比べられる別の定義がない。比べられない値を固定するテストは、写した文字列を固定するだけになる（`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。表は PR のレビューで読む（`manual`）。判定のスクリプトへの渡し方の形は、`TestReviewRecordsCallSite` が確かめる。
    -   **ADR:** ADR なし（検証の範囲であり、タスク内で閉じるため）。
-   **新しい節「The handoff stop」を `TestRecordCommitsCheckMention` の一覧に足す。** 引き継ぎの印の commit は、記録の行の表にある行を、セッションが書く件名と一緒に commit する。記録の commit を作るほかの節と同じく、メンションの確かめを名指すかを確かめる（`CLAUDE.md` の document test の例外「the mention check」）。
    -   **ADR:** ADR なし（ガードの範囲であり、タスク内で閉じるため）。

本書の決定に、ADR を作る・変えるものはない。設計書の決定に伴う ADR-0050 の更新は、設計書の PR で済んでいる（1.3）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 判定のスクリプトと対応表（PR-1、設計書 8 章の 1）

#### ステップ 1-1: 表の文法と対応表の行（設計書 3.2・3.5・3.11、決定 2・3・8）

-   **変更するファイル:** `.claude/commands/_lib/review-records.sh`、`.claude/commands/_lib/high-review-decision.sh`、`.claude/commands/_context.md`、`cmd/yt2column/harness_mapping_cases_test.go`、`cmd/yt2column/review_records_test.go`、`cmd/yt2column/high_review_decision_test.go`
-   **作業内容:** 次の変更は、どれか 1 つだけでは `make test` が通らないので、1 つの commit にまとめる。
    -   [ ] 両スクリプトの `parse_harness_mapping` の `Role` の値に `cross-check-light` を足す（`review-records.sh:379`、`high-review-decision.sh:206`）。2 つの写しを同じ形に直す。
    -   [ ] `review-records.sh` は、`cross-check-light` の行のパターンを軽い側の集まりとして出力し、`load_harness_patterns` で受け取る。重い側・`high`・軽い側のどれかの集まりが空なら、フェイルクローズで失敗する（設計書 3.3 の「表の読み方」）。空の集まりを調べる順序を決め、診断の文を集まりごとに分ける。
    -   [ ] `_context.md` の対応表に、設計書 3.2 の表の `cross-check-light` の 2 行を足す。Antigravity の `cross-check` の行は、今の `claude-opus-5-5-medium` のままにする（設計書 8 章）。文法の説明の `Role` の値（`:227`）と、両スクリプトの集め方の説明（`:239-246`）を直す。
    -   [ ] `mappingValidTable` を、設計書 3.2 の最後の形の表（`cross-check-light` の 2 行と、`none` の Antigravity の `cross-check` の行）にする（設計書 7.1）。`claude-opus-*` の行は、`high` の行より後に置く（1.3）。
    -   [ ] `mappingGrammarCases` の手がかりの行（1.3 の 2 つの場合）を、新しい表で同じ規則を起こす行に合わせる。
    -   [ ] `TestReviewRecordsCrossCheck` の「zero cross-check patterns」「zero high patterns」を、調べたい集まりだけが空の表に直し、「zero cross-check-light patterns」の場合を足す（設計書 3.11）。`high-review-decision.sh` は、軽い側の行のない表を受理する。この性質を確かめる場合を、`TestHighReviewDecision` に足す（設計書 7.1）。
    -   [ ] `crossCheckCases` の「run record of another model」を、設計書 3.11 のとおり 2 つの場合に分ける。`heavy` の場合はステップ 1-2 で足すので、この commit では、どちらのパターンにも合わない `claude-sonnet-example` の記録で引数なしのまま `MISSING` を期待する場合にする。
    -   [ ] ヘッダの使い方と契約のコメント（`review-records.sh:93-140`、`:282-291`）を、軽い側の集まりを含む形に直す。
-   **完了条件:**
    -   `make test` と `make lint` が通る。
    -   空の集まりの各場合が、その集まりの診断で失敗することを確かめる。軽い側の集まりの検査を外すと「zero cross-check-light patterns」が失敗することも確かめ、commit のメッセージに書く。

#### ステップ 1-2: `cross-check` のモードの 4 つ目の引数（設計書 3.3、決定 9、AC-08〜AC-12）

-   **変更するファイル:** `.claude/commands/_lib/review-records.sh`、`cmd/yt2column/review_records_test.go`
-   **作業内容:**
    -   [ ] `cross_check` が 3 つか 4 つの引数を受け付けるようにする。4 つ目は `heavy` か `light` にバイト単位で一致しなければ失敗する（設計書 3.3 の「引数」）。
    -   [ ] `heavy` のときは重い側の集まりに合う `run` の記録だけを数え、`light` と省略のときは、どちらかの集まりに合う記録を数える（設計書 1.5 の表）。`not run` の記録の扱いは変えない。
    -   [ ] 使い方のコメント（`:5-8`）と契約のコメントに、4 つ目の引数を書く。別名 `fable` は同じ関数に渡るので、分岐を作らない（設計書 3.3）。
    -   [ ] 設計書 7.1 の「照合（`cross-check` のモード）」の場合と、「別名 `fable`」の 1 つの場合を足す。AC-08 の `claude-opus-5-5-medium` の場合は、1.4 のとおり最後の形の表を `rrCase.context` で渡す。`crossCheckCases` の引数の誤りの場合（`:2110-2118`）に、4 つ目の値の誤りと 5 つの引数の場合を足し、「too many arguments」を 5 つの引数の場合に直す。
    -   [ ] AC-07 の merge の後の確認の既存の場合（`crossCheckCases` の `mergeRun` を使う場合）が、そのまま通ることを確かめる。
-   **完了条件:**
    -   `make test` と `make lint` が通る。
    -   照合の分岐を `heavy` でも両方の集まりを使う形に戻すと、AC-08 の場合が失敗することを確かめる。4 つ目の値の検査を外すと、AC-11 の場合が失敗することも確かめる。結果を commit のメッセージに書く。

#### ステップ 1-3: 新しいモード `review-range`（設計書 3.4、決定 11・14、AC-23）

-   **変更するファイル:** `.claude/commands/_lib/review-records.sh`、`cmd/yt2column/review_records_test.go`
-   **作業内容:**
    -   [ ] `review-range <HEAD> <PLAN> <SIDE>` のモードを足す。最後に数える記録の選び方と判定は、`cross_check` の `launch` と同じ関数で行う（設計書 3.4 の「`launch` の判定と `SKIP`」）。そのため、`cross_check` の本体を、判定の結果（最後の記録の種類、`VALID`・`MISSING`・`MERGE`）を返す部分と、出力を書く部分に分ける。`cross-check` のモードの出力は変えない。
    -   [ ] `<START>` は、設計書 3.4 の「`<START>` の決め方」の 3 つの場合で merge-base にし、それ以外は最後に数える `run` の記録の END にする。
    -   [ ] 失敗は `FAIL` だけを標準出力に書き、終了コード 1 で終わる（`fail` の分岐、1.3）。
    -   [ ] ヘッダの使い方と契約のコメントに、このモードを書く。
    -   [ ] 新しいテストの関数 `TestReviewRecordsReviewRange` に、設計書 7.1 の「`review-range`」の場合を足す。各場合で、同じ枝で `cross-check launch`・`cross-check checkpoint` も走らせ、設計書 7.1 の 2 つの一致を確かめる。引数の誤り（2 つ、4 つ、`<SIDE>` の省略と誤り）と表の検証の失敗の代表の場合で、`FAIL` と終了コード 1 を確かめる。`TestReviewRecordsMode` に、大文字の `Review-range` の場合を足す。
-   **完了条件:**
    -   `make test` と `make lint` が通る。
    -   `<START>` の 3 つの場合の分岐をそれぞれ外すと、対応する場合が失敗することを確かめる。`SKIP` の条件から「最後の記録が `run`」を外すと、`not run` の場合が失敗することも確かめる。結果を commit のメッセージに書く。

#### ステップ 1-4: PR-1 の確かめ

-   **作業内容:**
    -   [ ] `make fmt`・`make test`・`make lint`・`make deadcode` を走らせ、すべて通ることを確かめる。
    -   [ ] 手順のファイル（`.claude/commands/` の `.md`）を変えていないことを、`git diff --name-only origin/main...HEAD` で確かめる（AC-13 の PR-1 の前提、決定 5）。`_context.md` は対応表の変更だけである。
    -   [ ] PR の説明の push の直前の判定の行が、今の形（側なし）で `VALID` であることを、PR を開いた後に確かめる（AC-13、設計書 7.3）。
-   **完了条件:** 上の 3 つが済み、PR-1 作成ポイントへ進める。

### PR-1 作成ポイント: decision scripts and mapping table for the light role

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `feat(0131): 判定のスクリプトと対応表に軽い側のクロスチェック役割と PR の種類を足す`

**レビュー観点**: 両スクリプトの表の文法の写しが一致し、空の集まりがフェイルクローズで失敗するか / 4 つ目の引数の照合（`heavy` で軽い側の記録を数えない、省略で両方を数える） / `review-range` の START の 3 つの場合と、`launch` の判定との一致 / 手順を変えず、古いスクリプトで判定されて開けるか

**実装モデル要件**: high

**判定理由**: レビューの関門の判定のスクリプト（記録が有効かの判定と、新しい範囲の決め方）を変える security-gate の段階で、軽いモデルでは照合の分岐や START の求め方の誤りで、見ていない commit を有効と判定しうる

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: 共有の手順・アダプタ・判定のスクリプトの重なりの検査（PR-2、設計書 8 章の 2）

#### ステップ 2-1: パターンの重なりの検査と、Antigravity の重い側の行（設計書 3.2・3.3、決定 8・15）

-   **変更するファイル:** `.claude/commands/_lib/review-records.sh`、`.claude/commands/_context.md`、`cmd/yt2column/review_records_test.go`
-   **作業内容:**
    -   [ ] `review-records.sh` に、重い側と軽い側のパターンが同じ ID に合いうるときにフェイルクローズで失敗する検査を足す。3 つの組（接頭辞どうし・文字どおりと接頭辞・文字どおりどうし）を、正規表現を使わずに判定する（設計書 3.3）。両モードで、4 つ目の引数の有無によらず行う。
    -   [ ] `_context.md` の Antigravity の `cross-check` の行を `| Antigravity | cross-check | none | fable | - |` にする（設計書 3.2、決定 8）。
    -   [ ] 設計書 7.1 の「重い側と軽い側のパターンが重ならない」の場合（3 つの組の代表と、実際の `_context.md` の表を受理する場合）を足す。1.4 の「PR-1 の重い側のテスト」のうち、実際の表で `heavy` が `claude-opus-5-5-medium` と `claude-opus-5-5-high` を数えないことを確かめる場合を足す。
-   **完了条件:**
    -   `make test` と `make lint` が通る。
    -   重なりの検査を外すと、重なる表の場合が失敗することを確かめ、commit のメッセージに書く。

#### ステップ 2-2: 共有の手順の PR の種類の表・入力・役割・判定の呼び出し（設計書 3.1・3.6.1〜3.6.3、決定 10）

-   **変更するファイル:** `.claude/commands/_lib/cross-check-review.md`、`cmd/yt2column/review_records_test.go`
-   **作業内容:**
    -   [ ] 「Inputs and outputs」に設計書 3.1 の PR の種類の表を置き、CROSS_CHECK を COMMAND・TASK_DIR・SELF_REJECTED にする（設計書 3.6.1）。表にない COMMAND は起動せずに止まる、と書く。
    -   [ ] CROSS_CHECK の値を並べる箇所（`:44-57,297,331`）を COMMAND に改める。KIND で振る舞いを分ける箇所（`:501,524-525`）は、文を変えずに、表から引いた KIND を使う（設計書 3.6.1）。
    -   [ ] 「The validity decision」の呼び出しの行に `<SIDE>` を足し、判定の失敗を見分けて持つ 1 点を書く（設計書 3.6.2）。
    -   [ ] `cross-check` の役割を名指す箇所を、COMMAND から引いた役割に改める（設計書 3.6.3 の一覧と、1.3 の `:421,464`）。起動の入口 step 2 の、起動できない場合の 2 つの分け方を書く（設計書 3.6.3 の表）。
    -   [ ] `TestReviewRecordsCallSite` の `reviewRecordsRunCrossCheck` を `<SIDE>` 付きの形にする（設計書 7.2）。
-   **完了条件:**
    -   `make test` と `make lint` が通る。
    -   呼び出しの行から `<SIDE>` を外すと `TestReviewRecordsCallSite` が失敗することを確かめ、commit のメッセージに書く。

#### ステップ 2-3: 引き継ぎの停止と記録の行（設計書 3.6.4・3.6.5・3.6.7、決定 6・7・13）

-   **変更するファイル:** `.claude/commands/_lib/cross-check-review.md`、`cmd/yt2column/review_records_test.go`
-   **作業内容:**
    -   [ ] 新しい節「The handoff stop」を足す。入る箇所の表、引き継ぎに入らない停止、merge の後の確認の git の失敗、止まり方の 3 段、報告の 4 つ、Claude Code では入らないことを、設計書 3.6.4 のとおりに書く。止まり方の印の commit の前に、`_lib/local-cli-review.md` step 7 の「Mention check」を名指す。
    -   [ ] 起動の入口・チェックポイントの入口・push の直前の入口の第 1 段から、この節を名指す（設計書 3.6.4 の表）。起動の入口は宣言した値 `HANDOFF` を返す。
    -   [ ] 引き継ぎの後の再実行の扱い（AC-16〜AC-18 が成り立つ理由と、簡易プロセスとの区別）を、設計書 3.6.5 のとおりに書く。続けてよい条件そのものは、ステップ 3-1 で `task-pr-handoff.md` に置く。
    -   [ ] 「Record lines」の表に `Cross-check review: handoff` の行を足し、「Reading the record lines」に、この行は記録ではないと書く（設計書 3.6.7）。
    -   [ ] `TestRecordCommitsCheckMention` の節の一覧に「The handoff stop」を足す（1.4）。
-   **完了条件:**
    -   `make test` と `make lint` が通る（`TestRecordLinePrefixesDistinct`・`readCrossCheckForms` を含む）。
    -   新しい節からメンションの確かめの名指しを外すと `TestRecordCommitsCheckMention` が失敗することを確かめ、commit のメッセージに書く。

#### ステップ 2-4: 「The prompt」の義務と制約（設計書 3.6.6、決定 12、AC-31〜AC-33）

-   **変更するファイル:** `.claude/commands/_lib/cross-check-review.md`
-   **作業内容:**
    -   [ ] 「The prompt」の節に、AC-31 の 6 つの義務の項目と、範囲の終点より後の情報を読まない項目を、「Constraints」の外の独立した 2 つの項目として足す（設計書 3.6.6）。既存の項目の文は変えない。
    -   [ ] この commit は、「The prompt」の節のほかの行を変えない。ほかの節の直しは、別の commit にする（AC-33 のスクリプトが、この節の差分だけを見るため）。
-   **完了条件:** `make test` と `make lint` が通る。

#### ステップ 2-5: アダプタと `local-cli-review.md`（設計書 3.7・3.8、決定 3・8）

-   **変更するファイル:** `.claude/commands/_lib/harness.md`、`.claude/commands/_lib/harness-claude.md`、`.claude/commands/_lib/harness-antigravity.md`、`.claude/commands/_lib/local-cli-review.md`
-   **作業内容:**
    -   [ ] `harness.md` の `pinned-worker` の目的（`:52`）と、「OpenCode Fallback Rules」の `pinned-worker`（`:92`）を、設計書 3.7 のとおりに直す。
    -   [ ] `harness-claude.md` の「8. pinned-worker」に、`cross-check-light` の役割と、`Agent` に `effort: high` を渡すことを書く（設計書 3.7）。
    -   [ ] `harness-antigravity.md` の「8. pinned-worker」に、`cross-check-light` の役割と、`Launch` が `none` の行では `swarm` を呼ばずに呼び出し元に返すこと、重い側を起動しないことを書く（設計書 3.7）。
    -   [ ] `local-cli-review.md` の CROSS_CHECK の説明（`:60`）を COMMAND に改める。起動の入口が `HANDOFF` を返したときの扱いと、出力の `HANDOFF` を足す（設計書 3.8、`:240-243`）。
-   **完了条件:** `make test` と `make lint` が通る。

### フェーズ 3: 呼び出し元と再実行の続け方（PR-2）

#### ステップ 3-1: `_lib/task-pr-handoff.md`（設計書 3.8・3.8.1、決定 13・16）

-   **変更するファイル:** `.claude/commands/_lib/task-pr-handoff.md`
-   **作業内容:**
    -   [ ] 「Inputs」の CROSS_CHECK（`:54-62`）を COMMAND・TASK_DIR・SELF_REJECTED に改め、タスク文書のコマンドは自分の名前を COMMAND として渡す、と書く。
    -   [ ] 新しい節「Continuing after the handoff」を、設計書 3.8.1 の条件と続け方のとおりに足す。Part A step 3（`:93`）に、この節を名指す場合を足す。
    -   [ ] Part B step 1 に、ローカルの CLI レビューが `HANDOFF` を返したら README の同期より前に「The handoff stop」の止まり方を行う、と書く。step 1.5・2.6 に、入口が止まり方を行ったら push せずに止まる、と書く（設計書 3.8）。
    -   [ ] Part B step 3 の push の直前の判定の行（`:363`）に、判定のスクリプトに渡した側を足す（設計書 3.8、決定 16）。`git push` が失敗したら `gh pr create` を走らせずに止まる、と書く。
-   **完了条件:** `make test` と `make lint` が通る（`TestReviewRecordsCallSite`・`TestPostingPathsCheckMention` を含む）。

#### ステップ 3-2: 5 つのコマンドと `simple-process.md`（設計書 3.8、AC-01・AC-02・AC-19）

-   **変更するファイル:** `.claude/commands/mkreq.md`、`.claude/commands/mkarch.md`、`.claude/commands/mkplan.md`、`.claude/commands/mkplan2.md`、`.claude/commands/runplan.md`、`.claude/commands/_lib/simple-process.md`
-   **作業内容:**
    -   [ ] `mkreq.md`・`mkarch.md`・`mkplan.md`・`mkplan2.md` の Part A・Part B の入力に、COMMAND として自分の名前を書く（1.3 の「task-document values」の箇所）。`/mkreq` は、簡易プロセスでも `mkreq` を渡す。
    -   [ ] `mkreq.md` step 1（`:84-95`）と `mkarch.md` step 3（`:51`）に、引き継ぎの印のあるブランチで「Continuing after the handoff」の条件を確かめて続ける場合を、設計書 3.8 のとおりに足す。
    -   [ ] `runplan.md` の KIND `implementation`（`:109,138,287`）を、COMMAND `runplan` に改める。
    -   [ ] `simple-process.md` の「Resuming a stopped run」の冒頭に、引き継ぎの印のあるブランチはこの節で扱わないと書く（設計書 3.8）。`mkreq.md` の冒頭の注意（`/mkreq` が使う `mkplan.md` の手順の番号）に触れる変更がないことを確かめる。
    -   [ ] KIND の値と `CROSS_CHECK` の古い書き方が残っていないことを、`.claude/commands/` と `.agents/skills/` で探して確かめる（5 章の探し直しの一覧）。
-   **完了条件:** `make test` と `make lint` が通る。

### フェーズ 4: `/crosscheck` と文書（PR-2）

#### ステップ 4-1: `/crosscheck` とその入口（設計書 3.9・6.1、決定 4・11・14、AC-21〜AC-30）

-   **変更するファイル:** `.claude/commands/crosscheck.md`（新規）、`.agents/skills/crosscheck/SKILL.md`（新規）、`cmd/yt2column/review_records_test.go`
-   **作業内容:**
    -   [ ] `crosscheck.md` を、設計書 3.9 の引数・認可・止まる条件・判定・`SKIP` と `REVIEW <START>` の扱い・push しないこと・README の同期・報告のとおりに書く。冒頭の注意（`_context.md` と `_lib/harness.md` を先に読む）は、ほかのコマンドの形に合わせる。`review-range` の呼び出しは、取り出し・書き出し・実行の 3 行を続けて書く（設計書 7.2）。
    -   [ ] `.agents/skills/crosscheck/SKILL.md` を、`.agents/skills/weakreview/SKILL.md` と同じ 4 つの手順の薄い入口にする。2 つのファイルは同じ commit で足す（1.3）。
    -   [ ] `TestReviewRecordsCallSite` の許す呼び出しの形に `review-range` の形を足し、`crosscheck.md` の 3 行が続く箇所を一覧に足す（設計書 7.2）。
-   **完了条件:**
    -   `make test` と `make lint` が通る（`TestSkillsMatchCommands`・`TestSkillFrontMatter`・`TestMentionsOnlyInAllowedRows` を含む）。
    -   `crosscheck.md` の `review-range` の 3 行の 1 つを変えると `TestReviewRecordsCallSite` が失敗することを確かめ、commit のメッセージに書く。

#### ステップ 4-2: `CLAUDE.md`・用語集・ADR-0050（設計書 3.10、AC-34・AC-35）

-   **変更するファイル:** `CLAUDE.md`、`docs/translation_glossary.md`、`docs/dev/adr/0050-fable-partial-review.md`
-   **作業内容:**
    -   [ ] `CLAUDE.md` の「Claude Commands」の一覧に `/crosscheck <command> <task>` を足し、部分レビューの段落（`:263-271`）に、2 つの役割の使い分けと Antigravity の引き継ぎを書く（設計書 3.10）。
    -   [ ] `docs/translation_glossary.md` の「クロスチェックの部分レビュー」の行（`:204`）を 2 つの役割を述べる形にし、重い側の役割・軽い側の役割・引き継ぎの行を足す（設計書 3.10）。
    -   [ ] ADR-0050 を、PR-1 と PR-2 の実装と照らし合わせる。実装が設計書と違ったところがあれば、ADR を直し、経緯に 1 行を足す。違いがなければ変えない（1.3）。
-   **完了条件:** `make test` と `make lint` が通る（`doc-guard` のテストを含む）。

#### ステップ 4-3: AC-33 のスクリプトと PR-2 の確かめ

-   **変更するファイル:** `docs/tasks/0131_cross_check_light_role/_checks/check_prompt_diff.sh`（新規）、本計画書
-   **作業内容:**
    -   [ ] `_checks/check_prompt_diff.sh` を、7 章の一時スクリプトの記録のとおりに書く（シェル）。`requirements_process.md` §4 の「Temporary scripts (`_checks/`)」の 4 つの性質を持たせる。各検査が、少なくとも 1 つの壊し方で失敗することを確かめ、7 章の壊し確認の記録に書く。
    -   [ ] PR-2 のブランチで、スクリプトを 7 章の予定どおりに走らせ、出力と 2 つの commit の ID を 7 章の AC-33 の行に記録する。
    -   [ ] `make fmt`・`make test`・`make lint`・`make deadcode` を走らせ、すべて通ることを確かめる。
    -   [ ] PR を開いた後、PR の説明の push の直前の判定の行が `VALID` かつ `側: light` であることと、部分レビューの記録の `model` が `claude-opus-` で始まることを確かめる（AC-13・AC-03、設計書 7.3）。
-   **完了条件:** 上の 4 つが済み、PR-2 作成ポイントへ進める。

### PR-2 作成ポイント: cross-check procedures, handoff, and the crosscheck command

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 3-1 / 3-2 / 4-1 / 4-2 / 4-3

**推奨タイトル**: `feat(0131): クロスチェックの手順を重い側と軽い側に分け、引き継ぎと /crosscheck を足す`

**レビュー観点**: 4 つの変更（Antigravity の行・`heavy` の受け渡し・引き継ぎ・`/crosscheck`）が同じ PR にそろい、重なりの検査が最後の表を受理するか / 引き継ぎの停止と再実行の続け方の条件が、印・PR の有無・作業ツリー・文書の場所で閉じているか / `/crosscheck` が push せず、範囲を `review-range` だけから決めるか / 「The prompt」の差分が義務と制約の追加に限られるか

**実装モデル要件**: high

**判定理由**: レビューの関門の手順と段階的な移行の 2 段目（Antigravity の行と手順の受け渡しを同時に変える）を含む security-gate / migration の段階で、軽いモデルでは止まる条件や続けてよい条件の抜けで、部分レビューを飛ばして PR を開く経路を残しうる

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 完了の目安 |
|---|---|---|
| M1（PR-1） | 両スクリプトの文法、4 つ目の引数、`review-range`、対応表の軽い側の行、テスト | PR-1 が古い手順で判定されて開き、マージされる |
| M2（PR-2） | 重なりの検査、Antigravity の行、共有の手順・アダプタ・呼び出し元・`/crosscheck`・文書 | PR-2 が `側: light` で判定されて開き、マージされる |
| M3（マージの後） | F-003 の実地の確かめ | 9 章のとおり、最初の Antigravity の `/mkreq`・`/mkarch` で確かめる |

フェーズ 2〜4 は、設計書 8 章の PR-2 を、読む順（判定のスクリプト → 共有の手順 → 呼び出し元 → 新しいコマンドと文書）に分けたものである。PR-2 の中身は分けない（設計書 8 章）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | 判定のスクリプトの文法・4 つ目の引数・`review-range`、対応表の `cross-check-light` の行、テスト | high | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 3-1 / 3-2 / 4-1 / 4-2 / 4-3 | 重なりの検査、Antigravity の重い側の行、共有の手順・アダプタ・呼び出し元、`/crosscheck` とその入口、`CLAUDE.md`・用語集・ADR-0050、AC-33 のスクリプト | high | auto |

PR を 2 つに分けるのは、設計書 8 章の順序の制約（決定 5）による。PR-1 は、`origin/main` の判定のスクリプトが新しい表を拒まないよう、スクリプトと表とテストを一緒に入れる。PR-2 は、4 つの変更の 1 つでも先に入ると穴が開くので、1 つにまとめる（設計書 8 章の「分けない」）。

## 4. テスト戦略 (Test Strategy)

-   **単体のテスト（判定のスクリプト）:** 設計書 7.1 の場合を、既存の `rrFixture` の git の一時的なリポジトリの上で走らせる。LLM もネットワークも使わない。各場合は bash 3.2 と bash 4 以降で走らせる。bash 3.2 で走らせる場合は、既存の subset の集合に代表を足す。
-   **共通のテスト入力:** 表の文法と照合の場合は `harness_mapping_cases_test.go` の 1 つの一覧に置き、両スクリプトのテストで走らせる（設計書 3.5）。
-   **実際の表に対するテスト:** 実際の `_context.md` を読む場合（`crossCheckCases`、重なりの検査の受理の場合）で、表を変えたときに判定が変わることを捕まえる。
-   **文書のガード:** 呼び出しの形（`TestReviewRecordsCallSite`）、入口（`TestSkillsMatchCommands`・`TestSkillFrontMatter`）、記録の commit のメンションの確かめ（`TestRecordCommitsCheckMention`）を使う。手順の文の意味はテストにせず、PR のレビューで読む（設計書 7.2）。
-   **後方互換:** 4 つ目の引数を省いた呼び出し（古い手順）が今と同じに判定されること（AC-12）、別名 `fable`、出力の形を変えないことを、単体のテストで確かめる。PR-1 は古い手順で開くので、実地でも確かめる（AC-13）。
-   **壊し確認:** 各テストが、述べた理由で失敗しうることを、各ステップの完了条件のとおりに確かめ、commit のメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。
-   **実地:** AC-13・AC-03 は PR を開いたときに、F-003 はマージの後に確かめる（設計書 7.3、1.4）。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| PR-1 の表と文法がずれて、`origin/main` のスクリプトが表を拒む | すべてのタスクの PR の判定が失敗する | 文法・表・テストを 1 つの commit にする（ステップ 1-1）。PR-1 の CI で両スクリプトのテストが実際の表を読む |
| PR-1 と PR-2 の間の表で、重い側と軽い側のパターンが重なる | どの手順も 4 つ目の引数を渡さない間は、判定は変わらない | 重なりの検査を PR-2 で入れる（決定 15）。PR-1 の重い側のテストは、最後の形の表で走らせる（1.4） |
| `review-range` と `cross-check launch` の判定が食い違う | `/crosscheck` が「要らない」と答えたブランチで、再実行が止まり続ける | 同じ関数で判定し、テストで同じ枝の両方の結果を比べる（ステップ 1-3） |
| 手順の `cross-check` の役割の名指しが残る | 軽い側の PR が Fable で走る、または起動できない | 1.3 の一覧のすべての箇所を直す。下の探し直しの一覧で確かめる |
| PR-2 の手順を読むセッションが、途中で古い版と新しい版の手順を混ぜて読む | PR-2 の部分レビューが、古い役割や引数で走る | PR-2 の部分レビューは最後のフェーズグループの step 7.7 とチェックポイントの入口で走る。そのときの作業ツリーは新しい手順である。AC-13 の確かめ（`側: light`）で、混ざっていないことを見る |
| Antigravity の引き継ぎを、マージの前に実地で確かめられない | 手順の誤りが、マージの後の最初の実行まで見つからない | 9 章のとおり最初の実行で確かめ、誤りは手順の誤りとして直す（設計書 7.3） |

**探し直しの一覧（`make lint` と `make test` が見つけないもの）:**

-   [ ] `.claude/commands/` と `.agents/skills/` に、呼び出し元が CROSS_CHECK に KIND の値（`documents`・`implementation`）を書いて渡す書き方が残っていない（ステップ 3-2）。KIND を表から引いて使う箇所は残る。
-   [ ] `cross-check-review.md` に、COMMAND から引いた役割に読み替えていない `cross-check` の役割の名指しが残っていない（1.3 の一覧）。
-   [ ] 用語集の新しい用語（重い側の役割・軽い側の役割・引き継ぎ）と、`CLAUDE.md`・ADR-0050・計画書の用語が一致する（PR のレビューで読む）。

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 3-1 / 3-2 / 4-1 / 4-2 / 4-3）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC ID | 検証種別 | 検証対象・方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `manual` | PR-2 のレビューで、共有の手順の PR の種類の表と、`/mkreq`・`/mkarch` が COMMAND を渡す箇所と、3 つの入口が表から役割を引くことを読む（手順の文の内容。1.4 の「PR の種類の表」） | 2-2・3-1・3-2 |
| AC-02 | `manual` | AC-01 と同じく、`/mkplan`・`/mkplan2`・`/runplan` の箇所を読む | 2-2・3-1・3-2 |
| AC-03 | `test`・`manual` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck` の実際の `_context.md` での場合（`claude-fable-…` の記録を `heavy` で数え、`claude-opus-…` の記録を `heavy` で数えず `light` で数える）（`test`）。PR-2 のレビューで、Claude Code のアダプタの `effort: high` の記述を読む。PR-2 の部分レビューの記録の `model` が `claude-opus-` で始まることを確かめる（`manual`、ステップ 4-3） | 1-2・2-1・2-5・4-3 |
| AC-04 | `test`・`manual` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck` の実際の表での場合（`claude-opus-5-5-high` の記録を `light` で数え、`heavy` で数えない）（`test`）。Antigravity のアダプタの記述を PR-2 のレビューで読む。軽い側のモデルが `swarm` で動くことは、設計書 1.4 の実測で確かめた（`manual`） | 2-1・2-5 |
| AC-05 | `manual` | PR-2 のレビューで、割り当てが対応表にだけあり、`cross-check-review.md` とそのプロンプトが具体的なモデルの ID を書かないことを読む | 2-2・2-5 |
| AC-06 | `test` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck`（表の文法の共通の場合、空の集まりの 3 つの場合）、`cmd/yt2column/review_records_test.go::TestReviewRecordsReviewRange`（表の検証の失敗）、`cmd/yt2column/high_review_decision_test.go::TestHighReviewDecision`（新しい役割の行を含む表と、軽い側の行のない表を受理する） | 1-1・1-3 |
| AC-07 | `test`・`manual` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck` の merge の後の確認の既存の場合が、軽い側の行を足した後も通る（`test`）。OpenCode の `not run agent-cannot-call` は、PR-2 のレビューで起動の入口 step 2 の表を読む（`manual`） | 1-2・2-2 |
| AC-08 | `test` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck`（`heavy` で軽い側の記録だけのとき `MISSING <merge-base>`、`claude-opus-5-5-medium` を数えない）。PR-2 で、実際の表での同じ場合を足す | 1-2・2-1 |
| AC-09 | `test` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck`（`light` で `claude-fable-…`・`claude-opus-…`・`claude-opus-5-5-medium` の記録が `VALID`） | 1-2 |
| AC-10 | `test` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck`（`heavy`・`light`・省略のどれでも、`not run` の記録が今と同じく扱われる） | 1-2 |
| AC-11 | `test` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck`（空・`Heavy`・`heavy `・`medium`・5 つの引数で `MISSING` と終了コード 1） | 1-2 |
| AC-12 | `test` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCrossCheck`（引数なしで両方の側の記録を数える）、`cmd/yt2column/review_records_test.go::TestReviewRecordsFableAlias` | 1-1・1-2 |
| AC-13 | `static`・`test`・`manual` | `cmd/yt2column/review_records_test.go::TestReviewRecordsCallSite`（PR-1 では手順の呼び出しが 3 つの引数の形のまま、PR-2 では `<SIDE>` 付きの形）（`static`）。AC-12 の場合（新しいスクリプトが古い手順の呼び出しを今と同じに判定する）（`test`）。PR-1 の説明の push の直前の判定の行が側なしの `VALID`、PR-2 の行が `VALID` かつ `側: light` であることを、PR を開いた後に確かめる（`manual`、設計書 7.3） | 1-4・2-2・4-3 |
| AC-14 | `static`・`manual` | `cmd/yt2column/review_records_test.go::TestRecordCommitsCheckMention`（「The handoff stop」が印の commit の前にメンションの確かめを名指す）（`static`）。PR-2 のレビューで、3 つの入口と止まり方を読む。マージの後の最初の Antigravity の実行で確かめる（`manual`、9 章） | 2-3・3-1 |
| AC-15 | `manual` | PR-2 のレビューで、報告の 4 つを読む | 2-3 |
| AC-16 | `manual` | PR-2 のレビューで、「Continuing after the handoff」の続け方と、設計書 3.6.5 の理由の記述を読む。マージの後の最初の Antigravity の実行で確かめる（9 章） | 2-3・3-1・3-2 |
| AC-17 | `manual` | PR-2 のレビューで、チェックポイントの入口が `MISSING` で止まり方に入ることを読む | 2-3 |
| AC-18 | `manual` | PR-2 のレビューで、`not run` の記録で再実行が PR を開くことを読む | 2-3・3-1 |
| AC-19 | `manual` | PR-2 のレビューで、続けてよい条件（設計書 3.8.1）と、`mkreq.md` step 1・`mkarch.md` step 3 の分岐を読む | 3-1・3-2 |
| AC-20 | `manual` | PR-2 のレビューで、起動の入口 step 2 の表（Claude Code の `Launch` が `agent`）を読む | 2-2・2-3 |
| AC-21 | `static`・`manual` | `cmd/yt2column/skills_docs_test.go::TestSkillsMatchCommands`・`cmd/yt2column/skills_docs_test.go::TestSkillFrontMatter`（`static`）。PR-2 のレビューで、入口が薄いことと、`CLAUDE.md` の一覧に `/crosscheck` があることを読む（`manual`） | 4-1・4-2 |
| AC-22 | `manual` | PR-2 のレビューで、`crosscheck.md` の引数と止まる条件を読む | 4-1 |
| AC-23 | `test`・`static`・`manual` | `cmd/yt2column/review_records_test.go::TestReviewRecordsReviewRange`（`SKIP`・`REVIEW <START>`・`FAIL` と、`launch` の判定との一致）（`test`）。`cmd/yt2column/review_records_test.go::TestReviewRecordsCallSite`（`crosscheck.md` の `review-range` の 3 行）（`static`）。PR-2 のレビューで、`crosscheck.md` の出力の読み方を読む（`manual`） | 1-3・4-1 |
| AC-24 | `manual` | PR-2 のレビューで、`REVIEW <START>` のときに「The standalone path」を使うことを読む | 4-1 |
| AC-25 | `manual` | PR-2 のレビューで、起動できない役割の止まり方と報告を読む | 4-1 |
| AC-26 | `manual` | PR-2 のレビューで、走らなかったときの `not run` の記録を読む | 4-1 |
| AC-27 | `manual` | PR-2 のレビューで、push・GitHub への書き込み・PR の作成をしないことと、報告を読む | 4-1 |
| AC-28 | `manual` | PR-2 のレビューで、作業ツリーに変更があるときの止まり方を読む | 4-1 |
| AC-29 | `manual` | PR-2 のレビューで、単独の経路の状態の比較とワーカーの制約を使うことを読む。状態の比較の手順そのものは、既存の `cmd/yt2column/cross_check_state_docs_test.go` が走らせる | 4-1 |
| AC-30 | `manual` | PR-2 のレビューで、`crosscheck.md` の認可の節を読む | 4-1 |
| AC-31 | `manual` | PR-2 のレビューで、「The prompt」の 6 つの義務を読む | 2-4 |
| AC-32 | `manual` | PR-2 のレビューで、「The prompt」の範囲の終点より後の情報を読まない項目を読む | 2-4 |
| AC-33 | `diff` | `docs/tasks/0131_cross_check_light_role/_checks/check_prompt_diff.sh`（下の一時スクリプトの記録）。出力と 2 つの commit の ID を、下の「AC-33 の実行記録」に書く | 2-4・4-3 |
| AC-34 | `manual` | PR-2 のレビューで、ADR-0050 の 5 つの節が 4 つの事項と受け入れる危険を反映していることを読む | 4-2 |
| AC-35 | `manual` | PR-2 のレビューで、`CLAUDE.md` の段落と用語集の行を読む | 4-2 |
| AC-36 | `manual` | PR-2 のレビューで、2 つのアダプタの `pinned-worker` の節を読む | 2-5 |

### 一時スクリプトの記録: `_checks/check_prompt_diff.sh`

-   **スクリプト:** `docs/tasks/0131_cross_check_light_role/_checks/check_prompt_diff.sh`。merge-base と比べる commit の `.claude/commands/_lib/cross-check-review.md` から、`## The prompt` の見出しから次の `## ` の見出しの前までを取り出して比べる。AC-33 を確かめる。
-   **検査:**
    -   `section-present`: 2 つの commit のどちらにも、`## The prompt` の見出しがちょうど 1 つある。
    -   `additions-only`: 節の差分に、削除の行がない。追加の行を出力する（義務と制約の中身は PR のレビューで読む）。
    -   各検査は、少なくとも 1 つの壊し方で失敗する。
-   **予定の実行:** PR-2 の PR を作る前に、`/runplan` が PR-2 のブランチで 1 回走らせる。比べる commit は、その時点の HEAD とする。その後に「The prompt」の節が変わったら、変えた人が走らせ直す。
-   **テスト:** commit しない。
-   **壊し確認の記録:** （`/runplan` が書く）
-   **実行の記録:** （`/runplan` が書く。出力は下の「AC-33 の実行記録」に置く）

AC-33 の実行記録:

（`/runplan` が、スクリプトの出力と、merge-base と比べる commit の ID を書く）

## 8. 完了基準 (Success Criteria)

-   **機能:** AC-01〜AC-36 が、7 章の検証で確かめられている。F-003 の実地の確かめは 9 章で行う。
-   **品質:** `make test`・`make lint`・`make deadcode` が両方の PR で通る。各テストの壊し確認が commit のメッセージにある。テストを消していない（消したときは `make coverage-compare` の記録がある）。
-   **セキュリティ:** 判定のスクリプトは、表の検証・引数・重なりをフェイルクローズで扱う。`/crosscheck` は push と GitHub への書き込みをしない。ワーカーの制約と状態の比較は、両方の役割と `/crosscheck` に効く（要件書 4.2）。
-   **文書:** `CLAUDE.md`・用語集・ADR-0050・アダプタが、2 つの役割と引き継ぎを述べる。

## 9. 次のステップ (Next Steps)

-   **F-003 の実地の確かめ（1.4）:** PR-2 のマージの後、最初の実際の Antigravity の `/mkreq` か `/mkarch` で、次を確かめる。
    -   引き継ぎで止まり、報告に 4 つの事項があり、引き継ぎの印が残る（AC-14・AC-15）。
    -   Claude Code の `/crosscheck` の後の再実行が、PR を開く手前から続く（AC-16）。
    -   誤りが見つかれば、手順の誤りとして別の PR で直す（設計書 7.3）。
-   **費用の追跡:** 軽い側の部分レビューの記録の `<seconds>s, tokens <tokens>` を、#1105・#1106 の材料にする（要件書 4.1）。
-   **`chief` による引き継ぎ:** 引き継ぎの印を `chief` が読む案は、別のタスクで扱う（設計書 9 章）。
