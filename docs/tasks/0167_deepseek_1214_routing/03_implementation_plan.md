# 実装計画書：送り先の表の DeepSeek V4.1 Flash を 1214 の版に差し替える

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-17 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、次の 3 つを行う。

-   OpenCode の pane の状態行で、新しい版のモデルの表記を確かめる。
-   `.claude/commands/_context.md` の OpenCode の 4 つのモデルの値を、確かめた表記に替える。
-   テストの補助 `claudeRunprContext` を、表のモデルの値に依存しない形に直す。

**実装原則:**

-   変えるのは `02_architecture.md` §2.1 の表の「本タスクでの扱い」に書いた箇所と、本計画書の進捗と記録だけである。
-   Go のコメント、識別子、文字列リテラルは英語で書く。
-   テストを直した後、直す前の形に戻してテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
-   エージェントは pane に入力しない。Herdr は読み取りの呼び出し（`herdr agent list`・`herdr agent read`）だけを使う（`docs/dev/guides/chief_guide.md` §6）。

### 1.1. 既存コード調査結果

`origin/main`（`9fe955ed`）で確かめた。

-   `.claude/commands/_context.md`: `DeepSeek V4.1 Flash 1017 OpenCode Go` は 4 行ある。"Command routing" の 189・191・196 行目と、"Harness model mapping" の 255 行目である（`grep -n 'DeepSeek V4.1 Flash 1017' .claude/commands/_context.md` の結果が、この 4 行だった）。"Model families" の表に DeepSeek の行はない。
-   `internal/chief/autosend_test.go:208-216`: `claudeRunprContext` は、置き換える行を `openCodeModel` から組み立てる。呼び出し側は `autosend_test.go:233`、`reset_test.go:462`、`resetoffer_test.go:190,293,353` の 5 か所である（`grep -n 'claudeRunprContext(' internal/chief/*_test.go`）。
-   `internal/chief/routing_test.go:15-27`: `repositoryRow` は、行の名前のセルで実物の表の行を探して返し、なければ `t.Fatalf` で失敗する。同じパッケージのテストから使える。
-   実物の表の OpenCode の行の値に依存するテストは、`claudeRunprContext` だけである。4 つの値を `1214` の版に書き換えて `go test -tags test ./...` を走らせると、失敗したのは `TestAutoSendDetached` と `TestResetAfterAutoSendSkipOffer` だけだった（2026-12-17、作業ツリーで試して元に戻した）。
-   `1017` の値は、ほかに `internal/chief` のテストの合成データと定数（`openCodeModel` など）、`internal/chief/paneinput`・`internal/relayinputs` のテスト、`internal/chief/testdata/`、`docs/research/` にある。要件書 AC-07 のとおり、どれも変えない。
-   テストの補助のファイル（`testutil/`・`test_helpers*.go`）は新しく必要ない。

### 1.2. 計画の際に決めたこと（2026-12-17）

-   **フェーズと PR の構成:** 表の書き換え、テストの直し、表記の確かめは互いに依存し、どれも小さい。そのため、1 つのフェーズ、1 本の PR にする。`実装モデル要件` は、§3.2 の判定理由のとおり `low` に、`自動送信` は `auto` にする。人は推奨どおりに選んだ。ADR: なし（実装の順序と PR の分け方はこのタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 送り先の表の値の差し替え

#### ステップ 1-1: 状態行の表記の確かめ

-   **変更対象ファイル:** なし（確かめた結果は、ステップ 1-4 で本計画書に記録する）
-   **作業内容:**
    -   [ ] `herdr agent list` で OpenCode の pane を探す。見つからないとき、または 1 つに決まらないときは、人に読む pane を尋ねる。
    -   [ ] `herdr agent read <pane>` で画面を読み、状態行の最初の ` · ` と最後の ` · ` の間の文字と、最後の ` · ` の後の文字を取る（`02_architecture.md` §3.2）。
    -   [ ] 取った文字を、issue の表記 `DeepSeek V4.1 Flash 1214 OpenCode Go` と effort `high` にバイト単位で比べる。違うときは、表を書き換えずに止め、読んだ表記と違いを人に報告する（AC-04）。
-   **完了条件:** 状態行のモデルの表記が `DeepSeek V4.1 Flash 1214 OpenCode Go`、effort が `high` であることを確かめた。

#### ステップ 1-2: 表の値の差し替え

-   **変更対象ファイル:** `.claude/commands/_context.md`
-   **作業内容:**
    -   [ ] "Command routing" の `runplan-low`・`runpr`・`fixpr-low` の行の Model のセルを、`` `DeepSeek V4.1 Flash 1017 OpenCode Go` `` から `` `DeepSeek V4.1 Flash 1214 OpenCode Go` `` に替える（AC-01）。
    -   [ ] "Harness model mapping" の `OpenCode` / `low` の行の Model のセルを、同じく替える（AC-02）。
-   **完了条件:** `.claude/commands/_context.md` に `1017` が残っていない。

#### ステップ 1-3: テストの補助の直し

-   **変更対象ファイル:** `internal/chief/autosend_test.go`
-   **作業内容:**
    -   [ ] `claudeRunprContext` が置き換える行を、`repositoryRow(t, "runpr")` で取るように替える（`02_architecture.md` §3.1）。置き換えた後の行と、置き換えに失敗したときの `t.Fatal` は変えない。
    -   [ ] `go test -tags test ./internal/chief` が通ることを確かめる（AC-05・AC-06）。
    -   [ ] 壊しての確かめ: `claudeRunprContext` を直す前の形（`openCodeModel` から行を組み立てる形）に一時的に戻し、ステップ 1-2 の後の表で `TestAutoSendDetached` と `TestResetAfterAutoSendSkipOffer` が失敗することを確かめて、元に戻す。結果をコミットメッセージに書く。
-   **完了条件:** `go test -tags test ./internal/chief` が通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-4: 差分の記録とグリーンゲート

-   **変更対象ファイル:** `docs/tasks/0167_deepseek_1214_routing/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [ ] ステップ 1-1 で読んだ状態行の表記と、読んだ pane を、§7 の AC-04 の行の下に記録する。
    -   [ ] `make fmt` を走らせる。
    -   [ ] `make test` と `make lint` を走らせ、どちらも通ることを確かめる（AC-01・AC-02・AC-05）。
    -   [ ] ステップ 1-2 と 1-3 のコミットの後、§7 の AC-03 と AC-07 の差分の記録を、`docs/dev/conventions/requirements_process.md` §4「`diff` verification」の決まったコマンドと形で書く。
    -   [ ] 進捗の記録をコミットする。
-   **完了条件:** グリーンゲートが通り、AC-04 の記録と AC-03・AC-07 の差分の記録が本計画書にある。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1（フェーズ 1 完了）:** ステップ 1-1〜1-4 が終わり、グリーンゲートが通る。

### 3.2 PR 構成

本タスクは 1 つのフェーズ（ステップ 1-1〜1-4）で、実装は 1 本の PR で行う。

**実装モデル要件**: low

**判定理由**: 新しい設計の判断、パネルの条件、競合する手法、2 つ以上の Conditional checks、孤立した高リスクのステップのいずれにも当たらないため。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **表の読み取り:** `internal/chief/routing_test.go::TestRoutingReadsRepositoryContext`（既存）が、新しい表を chief が読めることを確かめる。判定のツールが表全体を正しい形と認めることは、実物の `_context.md` を読む `internal/devscripts/review_records_test.go` のテスト（既存）が確かめる。
-   **表の値によらないテスト:** 表を `1214` の版にし、`openCodeModel` を `1017` の版のまま残した状態で、`claudeRunprContext` を使う `internal/chief/autosend_test.go::TestAutoSendDetached` と `internal/chief/autosend_test.go::TestResetAfterAutoSendSkipOffer` が通る。新しいテストは足さない。直した補助は既存のテストで走るためである。
-   **実行の経路:** どのテストも `make test` で走る。

## 5. リスク管理 (Risk Management)

-   **表記の違い:** 状態行の表記が issue と 1 文字でも違えば、マージの後も chief と staff は送れない。ステップ 1-1 で画面を読んで確かめ、違えば止める（AC-04）。
-   **chief が本 PR の `/runplan` を送れない:** マージの前の `origin/main` の表は旧い版の値なので、chief も staff も、新しい版の OpenCode の pane に `/runplan` を送らない（`model_mismatch`）。そのため、本 PR の `/runplan` は人が手で始める（§9）。
-   **旧い版で起動している pane:** マージの後、旧い版で起動している OpenCode の pane には送れなくなる（要件書 §4.4）。そのような pane は、新しい版で起動し直す。

## 6. 実装チェックリスト (Implementation Checklist)

-   [ ] ステップ 1-1: 状態行の表記の確かめ
-   [ ] ステップ 1-2: 表の値の差し替え
-   [ ] ステップ 1-3: テストの補助の直し
-   [ ] ステップ 1-4: 差分の記録とグリーンゲート
-   [ ] PR を作成した
-   [ ] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 送り先の表の OpenCode の 3 行の Model が新しい版で、effort は `high` のまま | `test`, `diff` | `internal/chief/routing_test.go::TestRoutingReadsRepositoryContext`（表が読めること）。値は AC-03 の差分の記録で読む | 1-2 |
| AC-02 | ハーネスのモデルの対応表の `OpenCode` / `low` の Model が新しい版で、判定のツールが表を認める | `test`, `diff` | `internal/devscripts/review_records_test.go` の実物の `_context.md` を読むテスト（`make test`）。値は AC-03 の差分の記録で読む | 1-2 |
| AC-03 | `_context.md` の差分が 4 つの Model のセルに限られる | `diff` | 記録した差分の読み取り（下の「Diff record (AC-03)」） | 1-2, 1-4 |
| AC-04 | 表の値が、画面で読んだ状態行の表記と一致する。違えば止める | `manual` | ステップ 1-1 で読んだ表記と pane を、下の「状態行の記録（AC-04）」に書き、PR のレビューで AC-03 の差分の値と読み比べる | 1-1, 1-4 |
| AC-05 | 新しい表で `make test` が通る | `test` | `make test` | 1-3, 1-4 |
| AC-06 | `openCodeModel` が表の値と違っても、`runpr` の行を書き換えるテストが通る | `test` | `internal/chief/autosend_test.go::TestAutoSendDetached`、`internal/chief/autosend_test.go::TestResetAfterAutoSendSkipOffer`（`openCodeModel` は `1017` の版のまま）。直す前の補助で失敗することは、ステップ 1-3 の壊しての確かめ（コミットメッセージの記録） | 1-3 |
| AC-07 | PR の差分が `_context.md`、テストの補助、本タスクの文書に限られる | `diff` | 記録した差分の読み取り（下の「Diff record (AC-07)」。ファイルの一覧を含む） | 1-3, 1-4 |

状態行の記録（AC-04）:

-   （ステップ 1-4 で、読んだ pane と状態行の表記を書く）

Diff record (AC-03):

- Compared paths: `.claude/commands/_context.md`

Diff record (AC-07):

- Compared paths: `internal/chief/autosend_test.go`

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-07 がすべて確かめられている。
-   `make test` と `make lint` が通る。
-   壊しての確かめの結果がコミットメッセージにある。

## 9. 次のステップ (Next Steps)

1. 本 PR（3 つの文書）をレビューし、`/runpr` で承認してマージする。
2. マージの後、人が `/runplan 0167` を手で始める。chief と staff は、本タスクの実装がマージされるまで、新しい版の OpenCode の pane に送れない（§5）。
3. 実装の PR のマージの後、人が `/staff 1429` を動かし、`runpr` のステップが `model_mismatch` で止まらずに送られることを確かめる（要件書 §2.3）。
