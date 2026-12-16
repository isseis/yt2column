# 要件定義書：送り先の表の DeepSeek V4.1 Flash を 1214 の版に差し替える

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `simple` |
| Created | 2026-12-17 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、送り先の表とハーネスのモデルの対応表に残っている OpenCode の旧い版のモデル名を、新しい版（1214）に差し替える要件を定める。あわせて、表のモデルの値を変えると落ちるテストを直す要件も定める。テストをどの形で直すかは `02_architecture.md` で定める。

対応 issue: [#1435](https://github.com/isseis/yt2column/issues/1435)（関連: この不具合で止まった `/staff 1429`）

**背景:**

-   chief と staff は、OpenCode の pane にコマンドを送る前に、pane の状態行に出ているモデルが送り先の表のモデルと等しいことを確かめる。違うときは送らず、`model_mismatch` で止まる（`docs/dev/chief_architecture.md:748`）。送り先の表は、`origin/main` の `.claude/commands/_context.md` から読む（`internal/chief/routing.go:314-322`）。
-   DeepSeek V4.1 Flash の新しい版が出て、OpenCode の pane はその版で起動するようになった。状態行は `Build · DeepSeek V4.1 Flash 1214 OpenCode Go · high` を示す（issue #1435）。
-   送り先の表（`.claude/commands/_context.md` の "Command routing"）の OpenCode の 3 行（`runplan-low`・`runpr`・`fixpr-low`）のモデルは、旧い版の `DeepSeek V4.1 Flash 1017 OpenCode Go` のままである（`.claude/commands/_context.md:189,191,196`。`origin/main` `9fe955ed` で確かめた。以下の行番号も同じ）。"Harness model mapping" の `OpenCode` / `low` の行も同じ値である（同じファイルの 255 行目）。
-   このため `/staff 1429` は、`runpr` のステップで `stop: model_or_effort`、`detail: model_mismatch` によって 2 回止まった（issue #1435）。表を直さないと、OpenCode に送るステップ（`runpr`・`runplan-low`・`fixpr-low`）はどれも送られない。
-   4 つの値を `1214` に書き換えて `go test -tags test ./internal/chief/...` を走らせると、`internal/chief` のテスト関数（サブテストを除く）が 31 個失敗する（2026-12-17 に作業ツリーで試し、書き換えは元に戻した）。原因は、chief のテストの共通の環境にある。
    -   環境は、実物の `_context.md`（`repoContext`、`internal/chief/task_test.go:23`）を `origin/main` の表として返す（`internal/chief/world_test.go:176`、`internal/chief/staff_world_test.go:207`）。
    -   一方、環境の OpenCode の pane の画面は `1017` の版のサンプルで、テストの定数 `openCodeModel`（`internal/chief/send_test.go:22`）も同じ値である。
    -   そのため、OpenCode に送るテストは、表のモデルの値がサンプルの値と等しいことに依存している。表の値が変わると、`model_mismatch` で送らなくなり、失敗する。
    -   実物の表の `runpr` の行を探す補助 `claudeRunprContext`（`internal/chief/autosend_test.go:208`）も、その行を `openCodeModel` から組み立てて探すので、同じく失敗する。
    -   表そのものを読むテスト（`TestRoutingReadsRepositoryContext`、`internal/chief/routing_test.go:49`）は値を固定していないので、失敗しない。
-   `1017` の値は、ほかにも次の箇所にある。テストの合成データ（`internal/chief/routing_test.go:138` など）、画面のサンプル（`internal/chief/testdata/screens/` の OpenCode の `.ansi`）とその説明（`internal/chief/testdata/README.md:9`）、研究記録（`docs/research/opencode_server_api/README.md:281`）、本番のコードのコメントの例（`internal/chief/paneinput/paneinput.go:279`）である。どれも、そのときの記録、例、またはテストの材料で、表の値を変えても変える必要はない。
-   ADR は、このモデルを「DeepSeek V4.1 Flash」とだけ書き、版の番号を持たない（[ADR-0042](../../dev/adr/0042-implementation-model-tiers.md)・[ADR-0046](../../dev/adr/0046-chief-of-staff.md)）。

**issue #1435 で決めたこと:**

-   4 つの行のモデルを `DeepSeek V4.1 Flash 1214 OpenCode Go` に変え、effort は `high` のままにする。対象は、送り先の表の `runplan-low`・`runpr`・`fixpr-low` の行と、ハーネスのモデルの対応表の `OpenCode` / `low` の行である。OpenCode の pane が新しい版で起動するようになったので、表をそれに合わせるためである。ADR: なし（表の値の更新で、ADR-0042・ADR-0046 の決定を変えない）。
-   実物の `_context.md` と照合するテストに旧い値が残っていれば直す。テストの合成データ、`testdata/` の画面のサンプル、過去のタスク文書・ADR の記述は変えない。これらは、そのときの記録、またはテストの材料だからである。ADR: なし（このタスクの中で閉じる）。
-   状態行の正確な表記を、OpenCode の pane の画面で確かめてから表に書く。`1214` と `OpenCode Go` の間の空白も含む。表のモデルは状態行の文字と比べられるので、1 文字の違いでも送れなくなるためである。ADR: なし（同上）。

**要件定義の際に決めたこと（2026-12-17）:**

-   **プロセス: 簡易プロセス。** 変更は、`_context.md` の 4 つのセルと、`internal/chief` のテストの環境に渡す表を作る部分（補助の関数 1 つと、その呼び出し 3 か所）だけである。未決の事項は少なく、既存の ADR の決定を変えず、新しい仕組みも作らない。人は推奨どおり簡易プロセスを選んだ。ADR: なし（プロセスの選択はこのタスクの中で閉じる）。
-   **除外の判断: 除外に当たらない。** `docs/dev/security.md` の規則と前提を変えない。開発ツールの信頼の境界（`fixprguard`・`mergepr`、レビュースレッドの文の扱い）にも触れない。外部の依存（Go のモジュール、拡張の npm のパッケージ、外部の開発ツールやサービス）も、足したり替えたりしない。OpenCode はすでに新しい版で起動しており、本タスクは表をその実態に合わせるだけである。人は推奨どおりに選んだ。ADR: なし（同上）。
-   テストは、表のモデルの値に依存しない形に直す（F-002）。値を `1214` に書き換えるだけの案は選ばなかった。その案では、次の版のときにまた同じテストが落ち、表のほかに直す箇所が残るためである。表の値の変更が表だけで済むようにする。人は推奨どおりに選んだ。ADR: なし（テストの補助の形はこのタスクの中で閉じる）。
-   状態行の表記は、実装のときにエージェントが OpenCode の pane の画面を読んで確かめる（AC-04）。エージェントは画面を読むだけで、pane には入力しない。人は推奨どおりに選んだ。ADR: なし（このタスクの進め方で、このタスクの中で閉じる）。
-   マージの後に `/staff 1429` が `model_mismatch` で止まらずに `runpr` を送ることは、受け入れ基準にせず、マージの後に人が行う確認として記録する（§2.3）。PR の中では、`origin/main` の表が変わっていないので確かめられないためである。人は推奨どおりに選んだ。ADR: なし（同上）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   chief と staff が、新しい版で起動した OpenCode の pane に、`model_mismatch` で止まらずにコマンドを送れるようにする。
-   次に OpenCode のモデルの版が変わったとき、表の値を変えるだけで済み、テストを直さずに済むようにする。

### 2.2. スコープ (In Scope)

-   送り先の表とハーネスのモデルの対応表の、OpenCode の 4 つのモデルの値の差し替え（F-001）。
-   表のモデルの値を変えると落ちるテストの補助の直し（F-002）。

### 2.3. スコープ外 (Out of Scope)

-   **テストの合成データ、画面のサンプルとその説明、過去のタスク文書・ADR・研究記録にある `1017` の値。** 理由: §1「issue #1435 で決めたこと」のとおり、そのときの記録か、実物の表に依存しないテストの材料だからである。テストの定数 `openCodeModel` も、画面のサンプル（`1017` の版の画面）と組で使われるので変えない。
-   **マージの後に `/staff 1429` が `runpr` を送ることの確認。** 理由: §1「要件定義の際に決めたこと」のとおり、PR の中では確かめられない。マージの後に人が `/staff 1429` を動かして確かめる。
-   **chief のコードとプロトコル番号。** 理由: chief は表を `origin/main` の `_context.md` から実行のときに読む（`internal/chief/routing.go:314-322`）。コードを変えずに新しい値で送れるので、chief を入れ直す必要もない。
-   **ハーネスのモデルの対応表のほかの行と、送り先の表の Claude Code の行。** 理由: issue は OpenCode の行だけを求めている。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: OpenCode のモデルの値の差し替え

`.claude/commands/_context.md` の OpenCode の 4 つの行のモデルを、新しい版の値にする。

**Acceptance Criteria**:
-   **AC-01**: "Command routing" の表の `runplan-low`・`runpr`・`fixpr-low` の行の Model のセルが `` `DeepSeek V4.1 Flash 1214 OpenCode Go` `` である。3 つの行の Agent は `OpenCode`、Effort は `` `high` `` のままである。chief がこの表を読むと、3 つの行の送り先のモデルは `DeepSeek V4.1 Flash 1214 OpenCode Go`、effort は `high` になる。
-   **AC-02**: "Harness model mapping" の表の `OpenCode` / `low` の行の Model のセルが `` `DeepSeek V4.1 Flash 1214 OpenCode Go` `` である。Launch は `` `none` ``、Verification pattern は `` `-` `` のままである。判定のツールは、この表を読んで、これまでどおり表全体を正しい形と認める。
-   **AC-03**: `.claude/commands/_context.md` の差分は、AC-01 と AC-02 の 4 つの Model のセルの書き換えに限られる。
-   **AC-04**: 表に書く値は、実装のときに OpenCode の pane の状態行で読んだモデルの表記と、空白を含めて一致する。モデルの表記は、状態行の最初の ` · ` と最後の ` · ` の間の文字である（`.claude/commands/_context.md` の "Command routing" の **Model** の説明）。次のいずれかのときは、表を書き換えずに止め、人に報告する。
    -   読んだ表記が issue の表記（`DeepSeek V4.1 Flash 1214 OpenCode Go`）と違うとき。
    -   OpenCode の pane が見つからないとき。
    -   読む pane が 1 つに決まらないとき。

#### F-002: 表のモデルの値によらないテスト

`internal/chief` のテストは、実物の `_context.md` の OpenCode の行のモデルの値が、テストの画面のサンプルのモデルと違っても通る。

**Acceptance Criteria**:
-   **AC-05**: F-001 の後の `_context.md` で、`make test` が通る。
-   **AC-06**: 実物の表の OpenCode の行のモデルが、テストの定数 `openCodeModel`（`internal/chief/send_test.go:22`）とも画面のサンプルのモデル（`1017` の版）とも違う状態（F-001 の後は `1214` の版）で、`go test -tags test ./internal/chief/...` が通る。
-   **AC-07**: 本タスクの実装の PR の差分は、次の 3 つに限られる。`openCodeModel` の値、ほかのテストの合成データ、`internal/chief/testdata/` のサンプルとその説明、過去のタスク文書・ADR・研究記録は変わらない。
    -   `.claude/commands/_context.md`（AC-03 のとおり）。
    -   `internal/chief` のテストの中で、テストの環境に渡す表を作る部分。
    -   本タスクの文書。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   N/A。表の値を変えるだけで、処理は変わらない。

### 4.2. セキュリティ (Security)

-   N/A。`docs/dev/security.md` を適用する条件（外部のコマンド `yt-dlp` の起動、API キー、キャッシュのディレクトリ、LLM API へのネットワーク、信頼しない文字列のプロンプトや記事への埋め込み）に当たらない。chief がモデルを照合する規則（違えば送らない）も変わらない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   表の値が pane の状態行と 1 文字でも違えば、chief と staff はこれまでどおり `model_mismatch` で送らずに止まる。そのため、AC-04 のとおり、表に書く値は画面で確かめる。

### 4.4. 互換性 (Compatibility)

-   chief の入出力、終了コード、プロトコル番号は変わらない。新しい表は、マージの後に `origin/main` から読まれ、そのときから効く。
-   マージの後、旧い版（`1017`）で起動している OpenCode の pane には、chief も staff も送らない（`model_mismatch`）。そのような pane は新しい版で起動し直す。
-   本タスクの実装がマージされるまで、`origin/main` の表は旧い版の値のままである。そのため、chief と staff は、本タスクの 2 つの PR（3 つの文書をまとめた PR と実装の PR）の `/runpr` を、新しい版の OpenCode の pane に送れない。`/runpr` の送り先は、常に OpenCode の `runpr` の行だからである。これらの `/runpr` は人が手で始める。

### 4.5. 保守性 (Maintainability)

-   次に OpenCode のモデルの版が変わったときは、`_context.md` の表の値だけを変えれば済む（F-002）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   エージェントは、状態行を確かめるために、Herdr の読み取りの呼び出しだけを使い、pane に入力しない（`docs/dev/guides/chief_guide.md` §6、`internal/chief/testdata/README.md`「採り方」）。この制約は Claude Code では設定が強制するが、OpenCode では設定による拒否がないので、手順として守る。
-   テストの直しは、直す前の補助では失敗し、直した後の補助では通ることを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。

## 6. 用語集 (Glossary)

-   **送り先の表:** `.claude/commands/_context.md` の "Command routing" の表。各コマンドを送るエージェント、モデル、effort を持つ。`docs/dev/chief_architecture.md` などの chief の文書の用語に合わせる。
-   **状態行:** OpenCode の pane の下に出る、`Build · <モデル> · <effort>` の形の行。chief は、この行のモデルと effort を送り先の表と比べる。
