# 実装計画書：/runpr が `merge-gate` の `SKIP none` から COVERAGE を読み、`coverage` の呼び出しを省く

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-15 |
| Review date | 2026-12-16 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** 承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、`.claude/commands/runpr.md` のステップ 3 に、`merge-gate` の `SKIP none` を、同じ通過（ステップ 3 の「Merge gate」に着いてから「Escalation」を出るまでの 1 回の流れ。設計 1 章）のエスカレーションの COVERAGE に使い回す規則を書き、それで正しくなくなる `docs/dev/guides/review_system.md` の記述を直す。

**実装方針:**

-   **変えるのは 2 つの文書だけ:** `runpr.md` のステップ 3 と `review_system.md` を変える。`decide`・起動スクリプト・ほかの手順の文書・Go のコードとテストは変えない（要件 AC-04・AC-05、設計 2.2）。
-   **設計の値と条件を写す:** `runpr.md` に書く値・条件・消す時点・失敗の規則の順序は、設計 3.1〜3.4 と 7.6 のとおりにする。本書は文の書き方を決めない。文は英語で書く（`CLAUDE.md` の「Document language」の原則 (b)）。
-   **今の文を書き換えない:** 今の規則の文（`SKIP none`・`SKIP own-fixes`・`REVIEW`・`WHOLE` の読み方、COVERAGE の読み方、失敗と head の不一致の扱い、終了コード `3`）には手を入れず、文を足すだけにする（要件 AC-06）。足す文は今の文の後ろに別の文として置き、今の文の語は変えない。
-   **PR は 1 本、フェーズは 1 つ:** 設計 8 章のとおりである。

### 1.1. 既存コード調査結果

コミット `4a5d4e2d2` で読んだ。設計が引く行番号（コミット `aad21b80`）からこれらのファイルは変わっていない（`git diff --stat aad21b80 4a5d4e2d2 -- .claude/commands/runpr.md docs/dev/guides/review_system.md internal/decide/review_records.go internal/decide/merge_gate.go` の出力は空）。

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `.claude/commands/runpr.md:838-841` | 「Merge gate」の冒頭の、`MERGE_GATE_DONE` と `MERGE_GATE_RESULT` の宣言（「Keep two values for this run」の文） | その文の後ろに、`COVERAGE_REUSE`（設計 3.1 で足す、使い回してよいことを示す値）を宣言する別の文を足す（ステップ 1-1） |
| `.claude/commands/runpr.md:862-877` | 「Merge gate」の条件の最後の項目。`merge-gate` の 3 行の呼び出しと、`SKIP none`・`SKIP own-fixes`・終了コード `3`・失敗の扱い | 値を置く規則を足す（ステップ 1-1） |
| `.claude/commands/runpr.md:926-967` | 「Escalation」の COVERAGE の項目。`git fetch`、head の比べ、`coverage` の 3 行の呼び出し、出力の読み方、失敗の規則（`:955-960`） | 使い回しの条件を足す（ステップ 1-2） |
| `.claude/commands/runpr.md:1064-1070`・`:1436-1446`・`:1699-1706` | ステップ 3 への戻りと、ステップ 4 の求め直し | 変えない（設計 3.2） |
| `internal/devguard/review_records_test.go:170-191`（`TestReviewRecordsCallSite`）と `:467-482`（`checkDecideCallSite`） | ステップ 3 の節の中に、`coverage` と `merge-gate` の呼び出しの 3 行が、コードブロックの中で続く行として並ぶこと、および `_lib/decide-tool.md` のコードスパンがあることを確かめる | 変えない。足す文は、`merge-gate`（ステップ 1-1）と `coverage`（ステップ 1-2）のコードブロックの中に入れない。このテストは AC-02 の今の手順が残ることの `static` の確かめに使う |
| `internal/devguard/fixpr_docs_test.go:42`（`runprStep3`）と、同じファイルのステップ 3 を読むガード（`TestRunprDocContract`、`TestLocalReviewGuard`、ステップ 3 に `git push` がないことと `fixprguard` の `--protocol` の呼び出しの確かめ） | ステップ 3 の見出しの文と、ステップ 3 の中のコマンドの形 | 見出しは変えない。足す文に `git push`・`gh api`・`fixprguard` の呼び出しを書かず、GUARD の項目の中に文を足さない |
| `docs/dev/guides/review_system.md:318`・`:661`・`:664`・`:670` | 1.3 節の図のノード `COV`、4.2 節の `coverage` と `merge-gate` の項目、4.3 節の「判定のたびに」 | 設計 5.3 のとおり直す（ステップ 1-3） |
| `internal/decide/review_records.go:475-477`・`:489-491` | `merge-gate` の契約（`SKIP none` なら `coverage` は `ALL`、2 つのモードは 1 つの関数で判定する） | 変えない。`runpr.md` から写さずに指す |
| `internal/decide/merge_gate.go:59`、`internal/decide/review_records.go:740`・`:1313-1319`（`judgeSeen`） | 2 つのモードは、どちらも `unseenCommits` を同じ `seenRule{coverage: true, pats, side}` で呼ぶ。見たと分からないコミットがなければ、`merge-gate` は `SKIP none`、`coverage` は `ALL` を出す | 変えない。2 つのモードを同じ入力で走らせて出力を比べるテストはない（`internal/devscripts/review_records_merge_test.go` と `internal/decide/review_records_test.go` の `merge-gate` の場合は、`merge-gate` の出力だけを確かめる）。5 章のリスクに挙げる |

-   **具体の型による振り分け:** N/A。コードを変えない。
-   **競合する実装の案:** なし。設計が値・条件・書く箇所を 1 つに決めている。

### 1.2. 計画の際に決めたこと（2026-12-15）

-   **人に問うて決めたこと:** なし。設計が開いたまま残した選択はなかった。
-   **差分の確かめの形:** AC-04・AC-05・AC-06 は、記録した差分の読み取りで確かめる。比べるパスは、AC-04 では `cmd/decide`・`internal/decide`・`.claude/commands/_lib/decide-launcher.sh`、AC-05・AC-06 では `.claude/commands/runpr.md`・`docs/dev/guides/review_system.md` とし、AC-05 と AC-06 は 1 つの記録（`Diff record (AC-05, AC-06)`）にして、ファイルの一覧を付ける。
    -   理由: 設計 7.4 が AC-05 を記録した差分の読み取りと決めている。AC-04 は変えないファイルの差分が空であることだけを読むので、スクリプトにするほどの大きさがない。AC-04 は AC-05 のファイルの一覧からも読めるが、判定のツールの守り（設計 5.2）に関わる確かめなので、比べるパスを名指しした記録を別に持つ。AC-06 は AC-05 と同じ差分を読むので、記録を共有する。差分の大きさの見込みは、`runpr.md` に足す文が数十行、`review_system.md` の書き換えが 4 行（1 行に長い段落が入っているので、それぞれ削除と追加の組になる）である。読み切れる大きさと判断した。
    -   ADR: なし。このタスクの確かめ方の選択で、このタスクの中で閉じる。
-   **実装モデル要件を `high` とする:** 3.2 に理由を書く。
    -   ADR: なし。

### 1.3. 名前の一覧

本書で足す名前は、設計 3.1 の `COVERAGE_REUSE` だけである。名前の変更はない。`runpr.md` に書く「通過」の英語は、設計 1 章のとおり「one pass through step 3」とする。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: `runpr.md` の使い回しの規則と、ガイドの直し

設計 8 章の 1〜5 の順に進める。

#### ステップ 1-1: 値 `COVERAGE_REUSE` の宣言と、値を置く規則

**変えるファイル:** `.claude/commands/runpr.md`

-   [ ] 「Merge gate」の冒頭の宣言（`MERGE_GATE_DONE` と `MERGE_GATE_RESULT` を宣言する「Keep two values for this run」の文）は一字も変えず、その後ろに `COVERAGE_REUSE` を宣言する別の文を足す。その文の始めに、値が 1 回の実行ではなく 1 つの通過（one pass through step 3）の中だけで効くことを書く。次の 4 点は設計 3.1 の表のとおりにする。値の意味、値を置かない場合、値を消す時点（「Merge gate」に着いたとき、「Escalation」を出るとき、文脈の圧縮）、実行の始めと要約から続けたセッションでの扱いである。値は会話の中の印で、ファイルに書かず、比べる値を写さないことも書く（設計 3.1 の表の後の段落）。
-   [ ] 「Merge gate」の条件のうち `merge-gate` を呼ぶ項目に、終了コード `0` で `SKIP none` の 1 行だけを出したときに `COVERAGE_REUSE` を置く規則を足す（設計 3.1 の「置く時点」）。今の `SKIP none`・`SKIP own-fixes`・終了コード `3`・失敗の文は変えない。
-   [ ] 足す文は、`merge-gate` の 3 行のコードブロックの外に置き、3 行を続く行のまま残す（`checkDecideCallSite` が確かめる形）。

**完了の条件:** `internal/devguard/review_records_test.go::TestReviewRecordsCallSite` が通る。宣言と置く規則が設計 3.1・3.2 と食い違わないことを、ステップ 1-4 の差分の記録で読める。

#### ステップ 1-2: エスカレーションの COVERAGE の使い回しの条件

**変えるファイル:** `.claude/commands/runpr.md`

-   [ ] 「Escalation」の COVERAGE の項目に、設計 3.3 の条件 1〜5 を足す。条件を調べる時点は、PR の head と `git rev-parse HEAD` が等しいと分かり、1 行目の `git rev-parse --verify` が成功した後で、2 行目の前である。すべて成り立てば COVERAGE を `ALL` とし、2 行目と 3 行目を走らせない。どれかが成り立たないときは、今のとおり 2 行目と 3 行目を走らせる。1 行目が失敗したときは、条件を調べずに今のとおり `PARTIAL` とする。この 3 つを、使い回しの文の中で示す（設計 3.3 の「1 行目の失敗」と「成り立たないとき」）。
-   [ ] 条件 2 の数え方（起点、ターンの終わりと人の答えの待ちに数えるもの、数え方が分からないときは成り立たないとすること）を、設計 3.3 の「条件 2 の数え方」のとおりに書く。Antigravity の昇格したコマンドの扱いは 1 文にとどめ、`.claude/commands/_lib/harness-antigravity.md` の「4. shell-run」を指す。設計 7.6 の表は、ハーネスごとの読み方を確かめるための設計の説明であり、`runpr.md` に写さない（手順の文はどのハーネスでも同じ）。
-   [ ] 失敗の規則が使い回しより先に立つこと、この通過の `SKIP none` で MERGE_GATE_RESULT が書き直されたときは失敗を示さないこと（設計 3.3 の「失敗の規則が先に立つ」と 3.4。設計への申し送りの H-02 で決めた読み方）を書く。
-   [ ] 使い回しが正しい理由として、`internal/decide/review_records.go` の冒頭の注記の `merge-gate` モードの契約を、写さずに指す（要件 4.5）。
-   [ ] 使い回しの `ALL` を `coverage` の `ALL` と同じに扱い、ステップ 4 のために残す出力の 1 行目を `ALL` とし、出どころを示さないことを書く（設計 3.3 の「報告と要約」、要件 AC-03）。
-   [ ] ステップ 4 の求め直しと、ステップ 3 への戻りでは、その通過で `merge-gate` を呼び直して `SKIP none` を得ない限り値がないことを添える（設計 1.2 の「使い回しの条件を書く箇所」、3.2）。
-   [ ] 足す文は、`coverage` の 3 行のコードブロックの外に置き、3 行を続く行のまま残す（`checkDecideCallSite` が確かめる形）。

**完了の条件:** `internal/devguard/review_records_test.go::TestReviewRecordsCallSite` が通る。足した文が設計 3.3・3.4・7.6 と食い違わないことを、ステップ 1-4 の差分の記録で読める。

#### ステップ 1-3: `review_system.md` の 4 か所

**変えるファイル:** `docs/dev/guides/review_system.md`

-   [ ] 1.3 節の図のノード `COV` のラベルに、同じ通過の `merge-gate` が `SKIP none` を返し、使い回しの条件を満たすときはその結果を使うことを添える（設計 5.3 の 1 行目）。Mermaid のラベルの書き方は `docs/dev/conventions/mermaid_reference.md` に従う。
-   [ ] 4.2 節の「どのコミットをレビューが見たか」の項目に、同じ通過の `merge-gate` が `SKIP none` を返し、使い回しの条件を満たす場合は、その結果で代えることを添える（設計 5.3 の 2 行目）。
-   [ ] 4.2 節の「マージの前のクロスチェックが何を見るか」の項目に、`SKIP none` のとき、使い回しの条件を満たせば同じ通過のエスカレーションがその結果を COVERAGE の `ALL` として使うことを 1 文足す（設計 5.3 の 3 行目）。
-   [ ] 4.3 節の「判定のたびに」の文を、ツールを呼ぶたびにビルドして走らせること、使い回すのも同じ通過で `origin/main` からビルドしたツールの出力であること、使い回すのは条件を満たす場合に限ることに直す（設計 5.3 の 4 行目）。
-   [ ] 4 か所に添える限定は、設計 5.3 の表の後の段落の水準にとどめ、値の名前・条件の番号・行の番号を写さない。

**完了の条件:** 直した箇所が設計 5.3 の 4 か所だけであることを、ステップ 1-4 の差分の記録で読める。直した図が GitHub の表示で崩れずに描かれることを、PR のファイルの表示で確かめる。

#### ステップ 1-4: 確かめと記録

**変えるファイル:** `docs/tasks/0163_runpr_decide_batch/03_implementation_plan.md`（差分の記録）

-   [ ] グリーンゲート（`make test && make lint`）と `make doc-guard` を通す。
-   [ ] 実装のコミットの後に、7.2 の 2 つの差分の記録（AC-04 と、AC-05・AC-06）を、[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」の「Fixed commands」と「Diff record form」のとおりに書き、別のコミットにする。
-   [ ] PR の説明に、設計 1.2 が PR のレビューで確かめてもらう点とした 3 つ（H-02 の読み方、Claude Code で見えない承認の問いを数えない危険、ID の比べを読み取りで行う危険）を、設計 1.2 を指して挙げる。

**完了の条件:** グリーンゲートが通り、7.2 の 2 つの記録が埋まっている。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | ステップ |
|---|---|---|
| M1 | `runpr.md` の宣言・置く規則・使い回しの条件 | 1-1 / 1-2 |
| M2 | `review_system.md` の直し | 1-3 |
| M3 | グリーンゲートの通過と差分の記録 | 1-4 |

### 3.2 PR 構成

作業は 1 本の PR にする。ステップ 1-1〜1-4 をすべて含む。

**実装モデル要件**: high

**判定理由**: ステップ 1-1・1-2 はレビューの関門（エスカレーションの COVERAGE）の条件を変える、関門を左右する変更で、軽いモデルでは条件の抜けや消す時点の書き漏らしで関門を緩めるおそれがある

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 足さない。コードを変えない。`SKIP none` と `coverage` の `ALL` が同じ判定であることは、`merge-gate` の契約（`internal/decide/review_records.go:475-477`・`:489-491`）と、2 つのモードが同じ関数を同じ規則で呼ぶ実装（1.1 の表）が受け持つ。2 つのモードの出力を比べるテストはない。足すと要件 AC-04・AC-05 の範囲を越えるので、本書では足さず、5 章のリスクとして挙げる。
-   **文書のガードのテスト:** 足さない。使い回しの条件は文で定める規則であり、文の意味はテストで確かめない（設計 7.2、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。既存の `TestReviewRecordsCallSite` は変えずに通す。
-   **統合テスト:** 足さない（設計 7.3）。
-   **後方互換:** `decide` を変えないので、ツールと文書の版の順序の制約はない（要件 4.4）。手順の文はどのハーネスでも同じで、設計 7.6 の読み方に合うかを PR のレビューで読む。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| 足した文が今の規則の文を変えてしまい、AC-06 を破る | PR のレビューで、ステップ 1-4 の差分の記録を読み、`runpr.md` の削除の行が設計の定めた箇所に限られることを確かめる |
| 条件の文が設計 3.3 より緩く読める（例: 条件 5 を落とす、要約の値を「残っている」と読める） | 実装モデル要件を `high` にし、PR のレビューで設計 3.1〜3.4 と並べて読む（AC-01・AC-02 の `manual`） |
| `coverage` の 3 行の間に文を入れて、ガードのテストが落ちる | ステップ 1-2 でコードブロックの外に置く。`TestReviewRecordsCallSite` が確かめる |
| 設計 7.6 の、Claude Code で見えない承認の問いを数えない危険 | 設計で受け入れ済み。PR の説明に、PR のレビューで確かめてもらう点として挙げる（設計 1.2） |
| 後のタスクが `merge-gate` と `coverage` の判定を分け、`merge-gate` が `SKIP none` を返すのに `coverage` が `PARTIAL` を返す状態を作る。2 つのモードの出力を比べるテストはないので、テストでは気づけない | 要件 5 章のとおり、`merge-gate` の契約を変えるタスクが `runpr.md` の使い回しの条件も確かめる。2 つのモードの出力を比べるテストは、本書の範囲（要件 AC-04・AC-05）の外なので足さない |
| 差分が大きく、記録した差分の読み取りでは読み切れない | 記録の時点で出力が読み切れないほど長ければ、記録せずに人と決め直す（requirements_process.md §4 の「Output too long to read」） |

## 6. 実装チェックリスト (Implementation Checklist)

-   [ ] ステップ 1-1 完了
-   [ ] ステップ 1-2 完了
-   [ ] ステップ 1-3 完了
-   [ ] ステップ 1-4 完了（グリーンゲート、差分の記録）
-   [ ] PR を作成し、マージした

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

### 7.1. 検証の表

| AC | 種類 | 確かめ方 | 実装 |
|---|---|---|---|
| AC-01 | `manual` | PR のレビューで、ステップ 3 の文が設計 3.1・3.3 の値と、前提の比較と条件 1〜4 を定めているかを読む | ステップ 1-1・1-2 |
| AC-02 | `static`・`manual` | `static`: `internal/devguard/review_records_test.go::TestReviewRecordsCallSite`（ステップ 3 に `coverage` の 3 行の呼び出しが今の手順として残ること）。`manual`: PR のレビューで、条件 5・消す時点・1 行目の失敗と成り立たないときの扱いが設計 3.1・3.3・4.1 のとおりかを読む | ステップ 1-1・1-2 |
| AC-03 | `manual` | PR のレビューで、使い回しの `ALL` の扱いが設計 3.3 の「報告と要約」のとおりかを読む | ステップ 1-2 |
| AC-04 | `diff` | 記録した差分の読み取り（7.2 の「Diff record (AC-04)」）。比べるパスの差分が空であることを読む | ステップ 1-4 |
| AC-05 | `diff` | 記録した差分の読み取り（7.2 の「Diff record (AC-05, AC-06)」）。ファイルの一覧が `runpr.md`・`review_system.md`・タスク文書だけであること、`runpr.md` の差分がステップ 3 の「Merge gate」の宣言と条件、「Escalation」の COVERAGE の項目に限られること、`review_system.md` の差分が設計 5.3 の 4 か所に限られることを読む | ステップ 1-1〜1-4 |
| AC-06 | `diff`・`manual` | `diff`: 7.2 の「Diff record (AC-05, AC-06)」の `runpr.md` の差分で、今の規則の文が削除の行に現れないか、現れても語が変わっていないことを読む。同じ記録のファイルの一覧に `_lib/pr-review-escalation.md`（推奨への写し方）と `_lib/decide-tool.md`（終了コード `3` の停止）がないことも読む。`manual`: PR のレビューで、失敗の規則が先に立つ文（設計 3.4）を読む | ステップ 1-1・1-2 |

AC-01・AC-03 は、エージェントが読む手順の文の内容だけを定めるので、`manual` の読み取りで確かめる（設計 7.4）。

### 7.2. 差分の記録

比べるパスに本書は含めない。記録は `/runplan` が書く。

Diff record (AC-04):

- Compared paths: `cmd/decide` `internal/decide` `.claude/commands/_lib/decide-launcher.sh`

Diff record (AC-05, AC-06):

- Compared paths: `.claude/commands/runpr.md` `docs/dev/guides/review_system.md`

## 8. 完了基準 (Success Criteria)

-   **機能:** AC-01〜AC-06 の確かめがすべて済んでいる。
-   **品質:** グリーンゲート（`make test && make lint`）と `make doc-guard` が通る。
-   **セキュリティ:** `docs/dev/security.md` は N/A（要件 4.2）。判定のツールを `origin/main` からビルドする守り（設計 5.2）を変えていないことを、AC-04 の記録と PR のレビューで確かめる。
-   **文書:** `review_system.md` が変更の後の振る舞いと食い違わない。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、`/runplan 0163` で実装し、PR を開く。
-   PR の説明に、設計 1.2 が PR のレビューで確かめてもらう点とした 3 つ（H-02 の読み方、Claude Code で見えない承認の問いを数えない危険、ID の比べを読み取りで行う危険）を挙げる。
-   タスクの最後の PR のマージの後、issue #1382 は開いたまま残るので、`/runpr` の案内に従って閉じる。

## 変更履歴

- 2026-12-16 承認（isseis、#1423）
