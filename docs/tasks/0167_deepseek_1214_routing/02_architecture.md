# アーキテクチャ設計書：送り先の表の DeepSeek V4.1 Flash を 1214 の版に差し替える

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-17 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **表の値は表だけが持つ:** OpenCode のモデルの値は `.claude/commands/_context.md` の 2 つの表だけが持つ。chief と判定のツールは、実行のときにそれを読む（`internal/chief/routing.go:314-322`。`origin/main` `9fe955ed` で確かめた。以下の行番号も同じ）。本タスクは表のセルだけを書き換え、コードは変えない（[01_requirements.md](01_requirements.md) F-001）。
-   **テストは表の値を固定しない:** 実物の表の行を探すテストは、行の名前のセルで行を探し、モデルの値を固定しない。この形の補助 `repositoryRow`（`internal/chief/routing_test.go:15-27`）がすでにあり、それを使う（F-002）。
-   **書く前に画面で確かめる:** 表に書く値は、OpenCode の pane の状態行から読んだ表記である。表記が issue と違うとき、または読む pane が 1 つに決まらないときは、書かずに止める（AC-04）。
-   **図の省略（簡易プロセス）:** 本タスクは、表の 4 つのセルと、テストの補助 1 か所を変えるだけである。部品の間の関係もデータの流れも変わらないので、Mermaid の図を省く。

### 1.2. 設計の際に決めたこと（2026-12-17）

-   **`claudeRunprContext` は、既存の `repositoryRow(t, "runpr")` で実物の `runpr` の行を取り、それを Claude Code の行に置き換える。** `ParseRouting` で読んだ値から行の文字列を組み立て直す案は選ばなかった。行を名前で探すという同じ役割を既存の `repositoryRow` が持っており、それと重なるためである。同じファイルの `mergemain` の行のテスト（`internal/chief/routing_test.go:264`）も、この補助で行を取っている。人は推奨どおりに選んだ。ADR: なし（テストの補助の形で、このタスクの中で閉じる）。
-   **状態行の表記が issue の表記と違ったときは、表を書き換えずに止め、人に確認する。** 画面の表記をそのまま書く案は選ばなかった。違いがあるときは、版の読み違いや画面の読み違いも疑われ、人が判断するべきだからである。人は推奨どおりに選んだ。ADR: なし（このタスクの進め方で、このタスクの中で閉じる）。
-   **読む OpenCode の pane は、エージェントが `herdr agent list` で探す。** 見つからないとき、または 1 つに決まらないときは、人に尋ねる。人が初めから指定する案は選ばなかった。多くの場合、作業する workspace に OpenCode の pane が 1 つあり、人の手間を省けるためである。人は推奨どおりに選んだ。ADR: なし（同上）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本番のコードは変えない。変えるのは、`_context.md` の 4 つのセルと、`internal/chief` のテストの補助 1 つだけである。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `.claude/commands/_context.md` の "Command routing" | `runplan-low`（189 行目）・`runpr`（191 行目）・`fixpr-low`（196 行目）の Model が `` `DeepSeek V4.1 Flash 1017 OpenCode Go` `` | 3 つの Model のセルを、確かめた表記に替える（AC-01） |
| 同 "Harness model mapping" | `OpenCode` / `low` の行（255 行目）の Model が同じ値 | Model のセルを同じ表記に替える（AC-02） |
| `internal/chief/autosend_test.go` の `claudeRunprContext`（208 行目） | 置き換える `runpr` の行を、定数 `openCodeModel` から組み立てる（210 行目）。表の値が変わると行が見つからず、`t.Fatal` で失敗する（212-214 行目） | `repositoryRow(t, "runpr")` で行を取る（§3.1。AC-06） |
| `internal/chief/send_test.go` の `openCodeModel`（22 行目） | `1017` の版の値。画面のサンプル（`1017` の版）と組で、送るかどうかのテストに使う | 変えない（AC-07） |
| `internal/chief/send_test.go` の `takeoverWorld`（869 行目） | 実物の表の `runplan-high` の行（Claude Code）を、OpenCode の行に置き換える。置き換える前の行の文字は Claude Code の値で、`openCodeModel` は置き換えた後の値にだけ使う | 変えない。表の OpenCode の行の値に依存しない |

`claudeRunprContext` は、`internal/chief/autosend_test.go:233`、`internal/chief/reset_test.go:462`、`internal/chief/resetoffer_test.go:190,293,353` から呼ばれる。補助を直せば、これらの呼び出し側は変えずに済む。

実物の表の OpenCode の行の値に依存するテストは、`claudeRunprContext` だけである。根拠: 4 つの値を `1214` に書き換えて `go test -tags test ./...` を走らせたとき、失敗したのは `claudeRunprContext` を使う `TestAutoSendDetached` と `TestResetAfterAutoSendSkipOffer` だけだった（2026-12-17、`9fe955ed` の作業ツリーで試した）。

## 3. コンポーネント設計 (Component Design)

### 3.1. `claudeRunprContext`

```go
// claudeRunprContext returns _context.md with its routing table sending
// /runpr to Claude Code.
func claudeRunprContext(t *testing.T) []byte
```

-   **シグネチャと返す値は変えない。** 実物の `_context.md` の `runpr` の行を、Claude Code に送る行（`` | `runpr` | `/runpr` | Claude Code | `sonnet` | `medium` | ``）に置き換えた文書を返す。
-   **置き換える行の取り方だけを変える。** 行を `repositoryRow(t, "runpr")` で取る。`repositoryRow` は、行の名前のセルが `runpr` の行を返し、なければ `t.Fatalf` で失敗する（`internal/chief/routing_test.go:15-27`）。
-   **置き換えに失敗したときの確かめは残す。** 置き換えた文書が元の文書と同じなら、これまでどおり `t.Fatal` で失敗する。

### 3.2. 状態行の表記の確かめ

-   **読み方:** エージェントは `herdr agent list` で OpenCode の pane を探し、`herdr agent read <pane>` で画面を読む。pane には入力しない（要件書 §5）。
-   **比べる値:** 状態行の最初の ` · ` と最後の ` · ` の間の文字（`.claude/commands/_context.md` の "Command routing" の **Model** の説明）を、issue の表記 `DeepSeek V4.1 Flash 1214 OpenCode Go` とバイト単位で比べる。effort（最後の ` · ` の後）が `high` であることも見る。
-   **止める場合:** 表記が違うとき、effort が `high` でないとき、OpenCode の pane が見つからないとき、または 1 つに決まらないときは、表を書き換えずに止め、読んだ表記と理由を人に報告する（AC-04）。

## 4. エラーハンドリング設計 (Error Handling Design)

-   新しいエラーも番兵も足さない。
-   表と pane のモデルが違うときの chief と staff の振る舞い（`model_mismatch` で送らない）は変わらない（`docs/dev/chief_architecture.md:748`）。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A。要件書 §4.2 のとおり、`docs/dev/security.md` を適用する条件に当たらない。chief がモデルを照合する規則も、Herdr の呼び出しを拒む設定（`docs/dev/guides/chief_guide.md` §6）も変わらない。§3.2 の確かめは、拒まれない読み取りの呼び出しだけを使う。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A。chief が表を読み、pane の状態行と比べて送るかを決める流れは変わらない。変わるのは表の値だけである。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

-   **表の読み取り:** `internal/chief/routing_test.go::TestRoutingReadsRepositoryContext` が、新しい表を読み、すべての送り先にモデルと effort があることを確かめる（既存。AC-01）。判定のツールが表全体を正しい形と認めることは、実物の `_context.md` を読む既存のテスト（`internal/devscripts/review_records_test.go` の `contextPath` を読む場合）が確かめる（AC-02）。
-   **表の値によらないテスト:** 表の値を `1214` の版にし、`openCodeModel` を `1017` の版のまま残した状態で、`claudeRunprContext` を使う `TestAutoSendDetached` と `TestResetAfterAutoSendSkipOffer` が通ることを確かめる（AC-05・AC-06）。
-   **壊しての確かめ:** 実装のときに次を確かめ、結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
    -   `claudeRunprContext` を直す前の形（`openCodeModel` から行を組み立てる形）に戻すと、新しい表で `TestAutoSendDetached` と `TestResetAfterAutoSendSkipOffer` が失敗すること。
-   **差分:** `_context.md` の差分が 4 つのセルに限られること（AC-03）と、PR の差分が要件書 AC-07 の範囲に限られることは、差分を読んで記録する（`docs/dev/conventions/requirements_process.md` §4「`diff` verification」の記録した差分の読み取り）。

### 7.2. 統合テスト・セキュリティテスト

N/A。外部のコマンドもネットワークも使わない。マージの後に `/staff 1429` が送ることの確認は、要件書 §2.3 のとおりスコープ外である。

## 8. 実装優先順位 (Implementation Priorities)

1 つのフェーズで、次の順に行う。

1.  状態行の表記を確かめる（§3.2）。止める場合に当たったら、ここで止める。
2.  `_context.md` の 4 つのセルを書き換える。
3.  `claudeRunprContext` を直し、壊しての確かめを行う。
4.  差分を読んで記録し、グリーンゲートを通す。

## 9. 将来の拡張性 (Future Extensibility)

-   次に OpenCode のモデルの版が変わったときは、`_context.md` の表の値だけを変えれば済む。実物の表の値を固定するテストは残らない（要件書 §4.5）。
