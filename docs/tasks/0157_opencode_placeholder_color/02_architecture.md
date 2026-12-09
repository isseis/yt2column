# アーキテクチャ設計書：OpenCode 2.4.3 の入力欄の案内文の色

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-09 |
| Review date | 2026-12-09 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **色の集合を 1 か所に置く:** 案内文の色の集合（[01_requirements.md](01_requirements.md) §6）を `internal/chief/screen_opencode.go` の 1 つの定義に置く。色が集合に入るかどうかの判定を、1 つの非公開の関数にする。入力欄の判定（F-001）と選択の位置の判定（F-003）は、どちらもこの関数だけを呼ぶ（AC-10）。
-   **集合の外は止める側に倒す:** 判定は、集合の値と完全に一致する色だけを案内文の色と認める。近い色や範囲では認めない。集合にない色は、これまでどおり打った文字（入力欄）、または選択の位置を示す色（質問の画面）と読む（AC-03・AC-08）。
-   **実物のサンプルで確かめた値だけを足す:** 集合に足すのは、v2.2.6 のサンプルの 138 と、本タスクで採る v2.4.3 のサンプルの 128 だけである（要件書 §5）。
-   **プロトコル番号は既存の規則どおりに上げる:** 送るかを決める読み取りを変えるので、`docs/dev/chief_architecture.md` の 4.7 が挙げる場所を直す（要件書 F-004）。
-   **ほかの読み取りに触れない:** 案内文の文字の形の判定（`openCodePlaceholderText`、`internal/chief/screen_opencode.go:485`）、入力欄の枠の読み方、質問の画面の形の読み方は変えない。行番号は `origin/main` `32ebcb48` で確かめた。以下も同じである。
-   **図の省略（簡易プロセス）:** 本タスクは、2 か所の色の比較を 1 つの判定の関数に替えるだけで、部品の間の関係もデータの流れも変わらない。そのため Mermaid の図を省く。

### 1.2. 設計の際に決めたこと（2026-12-09）

-   **人に問う未決の設計の選択はなかった。** 集合として判定すること、2 か所で同じ判定を使うことは、issue #1374 と要件定義で決まっている（要件書 §1）。置き場所は、今の色の定義がある `screen_opencode.go` のほかに候補がない。プロトコル番号を上げることと直す場所は、`docs/dev/chief_architecture.md` の 4.4・4.7 が決めている（要件書 F-004）。ADR: なし（chief の画面の読み取りの中の定数の扱いで、このタスクの中で閉じる。番号の引き上げは ADR-0046 の決定に従うだけである）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本番のコードで変えるのは、`internal/chief/screen_opencode.go` と、プロトコル番号の定数（`internal/chief/records.go`）だけである。ほかに、番号を書く 3 つの文書を直す。chief のほかのファイル、ほかのパッケージ、chief の出力の値と終了コードは変えない。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `internal/chief/screen_opencode.go` の色の定義 | `openCodePlaceholderColor`（38 行目）が、`openCodePlaceholderGray = 138`（43 行目）から作る 1 色である | 1 色の定義を、138 と 128 の集合の定義に替える（§3.1） |
| 同 `openCodeIsPlaceholder` | 見える文字の色を `openCodePlaceholderColor` と `!=` で比べる（495 行目） | §3.1 の判定の関数で比べる（F-001） |
| 同 `openCodeCursor` | 選択肢の番号の色を `openCodePlaceholderColor` と `==` で比べる（218 行目） | §3.1 の判定の関数で比べる（F-003） |
| `internal/chief/testdata/screens/` | OpenCode の画面のサンプルが 14 個ある（13 個の `.ansi` と `opencode-runpr-report.txt`）。v2.4.3 で採ったのは `opencode-background-shell.ansi`・`opencode-background-ended.ansi` の 2 つで、どちらにも案内文がない | v2.4.3 の `/new` の後の入力待ちの画面を 1 つ足す（§3.2。F-002） |
| `internal/chief/screen_test.go` | `openCodeScreenWants`（167 行目）が各サンプルの期待する読み取りを持つ。`TestInputPlaceholderNeedsItsStyle`（505 行目）と `TestOpenCodeCursorNeedsOneMark`（348 行目）が、138 の色の並びを直接書いて画面を書き換える | 新しいサンプルの期待する読み取りを足す。2 つのテストに、128 と、集合にない灰色の場合を足す（§7.1） |
| `internal/chief/samples_test.go` | `screenRows`（102 行目）の `input line` の行が、入力欄の読み取りのサンプルを並べる | 新しいサンプルを `input line` の行に足す（AC-06） |
| `internal/chief/testdata/README.md` | サンプルを採った日と版、採り方、ファイルの表を持つ | 新しいサンプルの記録を足す（AC-07） |
| `internal/chief/records.go` の `Protocol` | `13`（29 行目） | 実装の時点の `origin/main` の値 + 1 にする（AC-11） |
| `.claude/commands/chief.md` | `--protocol 13` が 17 か所（16 行）ある | すべてを新しい番号にする（AC-12） |
| `.claude/commands/staff.md` | #1371 で `main` に入った（`origin/main` `19249e0e`）。`--protocol 13` が 6 か所ある | すべてを新しい番号にする（AC-12） |
| `docs/dev/guides/chief_guide.md` | 2 章の値の表のプロトコル番号が `13` である（30 行目） | 新しい番号にする（AC-12） |

色の値 138 は、`docs/tasks/0088_chief_of_staff/03_implementation_plan.md:661` にも書かれている。これは終わったタスクの記録なので、変えない。今の仕様を述べる文書（`docs/dev/chief_architecture.md`・`docs/dev/guides/chief_guide.md`・ADR）は、案内文の色の値を書いていない（`git grep` で確かめた）。

## 3. コンポーネント設計 (Component Design)

### 3.1. 案内文の色の集合と判定

```go
// openCodePlaceholderColors are the foregrounds the samples show the input
// placeholder in: v2.2.6 draws it in gray 138, v2.4.3 in gray 128.
var openCodePlaceholderColors = []rgb{ /* 138 and 128 */ }

// openCodeIsPlaceholderColor reports whether c is one of
// openCodePlaceholderColors.
func openCodeIsPlaceholderColor(c rgb) bool
```

-   **一致の仕方:** `rgb` の値（`set` と 3 つの成分、`internal/chief/screen_ansi.go:22-25`）が集合のどれかと完全に等しいときだけ真にする。色を指定していない文字（`set` が偽）は真にしない。これは今の `==` の比較と同じである。
-   **集合の値:** RGB(138,138,138) と RGB(128,128,128) の 2 つだけである。版やテーマを見分けて選び分けはしない（要件書 §2.3）。
-   **使う側:**
    -   `openCodeIsPlaceholder` は、案内文の形の行の見える文字がすべて同じ色で、その色について判定が真のときだけ、案内文と読む（AC-01〜AC-04）。138 と 128 が混じった行は、どちらも集合の色であっても、案内文と読まない（要件書 §1 の決定）。
    -   `openCodeCursor` は、選択肢の番号の色について判定が真なら、その選択肢を選択されていないと読む（AC-08）。それ以外の判定（ちょうど 1 つでなければ 0）は変えない。
-   **今の 1 色の定義:** `openCodePlaceholderColor` と `openCodePlaceholderGray` は、集合の定義に替えて消す。2 つの判定がほかの比べ方を持たないようにするためである（AC-10）。

### 3.2. OpenCode 2.4.3 の空の入力欄のサンプル

-   **画面:** OpenCode v2.4.3 の pane で `/new` を打った後の入力待ちである。入力欄に案内文が出ている。v2.2.6 の `opencode-after-new.ansi` と同じ状態である。2.4.3 がこの画面に案内文を 128 で描くことは、issue #1374 の報告による。手元の 2.4.3 のサンプルには案内文がないので、下の「前提の確かめ」で確かめる。
-   **採り方:** `internal/chief/testdata/README.md`「採り方」に従う。人が使い捨ての Herdr の workspace に OpenCode 2.4.3 の pane を起動し、`/new` を打つ。エージェントは `herdr agent read <pane> --format ansi --source recent --lines 200` だけで読む（要件書 §5）。workspace の用意と片付けは人が行う。
-   **置き換え:** README の「置き換えたもの」の表の規則で、採った人を特定できる値（ホームのパス、利用者名など）を置き換える（AC-07）。
-   **前提の確かめ:** サンプルを置く前に、入力欄の行の文字が案内文の形（`openCodePlaceholderText`）に合い、見える文字がすべて RGB(128,128,128) で描かれていることを確かめる。どちらかが成り立たないときは、色だけを足す本タスクの前提が崩れているので、実装を止めて人に問う。
-   **期待する読み取り:** 要件書 AC-06 のとおり、画面が示すものを読み取りの契約に当てはめた値を書く。入力欄は空である。新しいセッションの画面なので、バックグラウンドのシェルは契約により「読めない」（`BackgroundRunsUnreadable`。`internal/chief/screen_opencode.go:401-405`）で、v2.2.6 の `opencode-after-new.ansi` の期待する読み取り（`internal/chief/screen_test.go:169`）と同じである。モデル、推論の強さ、新しいセッションかどうかは、画面が示すとおりに書く。v2.4.3 の既存のサンプルの状態の行は推論の強さを示さない（`internal/chief/screen_test.go:174-177`）が、新しいサンプルでも同じかは画面で確かめる。読み取りが契約と食い違う項目があるときは、期待する値を読み取りに合わせて書かず、実装を止める（要件書 §1 の決定）。

## 4. エラーハンドリング設計 (Error Handling Design)

-   新しいエラーも番兵も足さない。
-   集合にない色の扱いは今と同じである。入力欄では `input_left` の読み取りになり、chief は送らない。質問の画面では、選択の位置の読み方が変わる（§1.1）。選択の位置は中継の照合値に入るだけで、中継が選ぶ選択肢は変わらない（要件書 §1）。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A。要件書 §4.2 のとおり、`docs/dev/security.md` を適用する条件に当たらない。chief の画面の読み取りの例外（`CLAUDE.md`「Declare, don't infer」）の境界も変わらない。読むのは実物のサンプルから読んだ形だけで、それ以外の形は広く読まずに止める側に倒す。サンプルの中の個人を特定できる値は、§3.2 のとおり置き換える。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A。`openCodeInput` → `openCodeIsPlaceholder` と `openCodeCursor` の呼び出しの流れは変わらない。変わるのは、色を比べる 2 か所だけである。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

-   **新しいサンプルの読み取り:** `openCodeScreenWants` に新しいサンプルの期待する読み取りを足す。`TestParseScreenSamples`（`internal/chief/screen_test.go:215`）が、サンプルを読み、入力欄を空と読むことを確かめる（AC-01・AC-05・AC-06）。`TestScreenSamplesCoverEveryRow`（`internal/chief/samples_test.go:131`）が、サンプルが `screenRows` に並んでいることを確かめる。
-   **既存のサンプルの読み取り:** 既存のサンプル（v2.2.6 と v2.4.3）の期待する読み取りは変えない。既存のテストがそのまま通ることで確かめる（AC-02・AC-09）。
-   **入力欄の色の判定:** `TestInputPlaceholderNeedsItsStyle` に次の場合を足す（AC-01〜AC-04）。
    -   新しい v2.4.3 のサンプルを読んで、入力欄を空と読むこと。その案内文の色を打った文字の色に替えると、送っていない文字と読むこと。
    -   v2.2.6 のサンプルの案内文の色を、集合にない灰色（たとえば 127 や 139）に替えると、送っていない文字と読むこと。
    -   新しい v2.4.3 のサンプルの案内文の一部の文字だけを 138 に替えると、送っていない文字と読むこと（AC-04）。
    -   新しい v2.4.3 のサンプルの案内文を、色を 128 のまま案内文の形でない文に替えると、送っていない文字と読むこと（AC-03 の後半）。
-   **選択の位置の色の判定:** `TestOpenCodeCursorNeedsOneMark` の場合の表に足し、v2.2.6 の質問の画面のサンプルを書き換えて確かめる（AC-08）。
    -   選択されていない選択肢の番号の 138 を 128 に替えても、選択の位置が変わらないこと。
    -   138 を集合にない灰色に替えると、その番号も選択の位置を示す色と読み、選択の位置なし（0）になること。
    -   この書き換えは、2.4.3 の質問の画面のサンプルの代わりである。書き換える前のサンプルが元の選択の位置で読まれることを、先に確かめる（`CLAUDE.md`「Testing Strategy」の「A layered path」）。
-   **1 つの定義:** 2 つの判定が §3.1 の関数だけを使うことは、PR のレビューで本体を読んで確かめる。あわせて、壊しての確かめ（下）で、集合から 128 を除くと、新しいサンプルの `TestParseScreenSamples` の場合と、`TestOpenCodeCursorNeedsOneMark` の 128 の場合の両方が失敗することを確かめる（AC-10）。
-   **壊しての確かめ:** 実装のときに次を確かめ、結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
    -   集合から 128 を除くと、新しいサンプルの読み取りと、128 の場合のテストが失敗すること。
    -   集合から 138 を除くと、v2.2.6 のサンプルの読み取りが失敗すること。
    -   判定の関数が集合にない色も真にするように変えると、`TestInputPlaceholderNeedsItsStyle` と `TestOpenCodeCursorNeedsOneMark` の集合にない灰色の場合が、どちらも失敗すること。
    -   `openCodeIsPlaceholder` が同じ色であることを求めないように変えると、138 と 128 の混じった行の場合のテストが失敗すること。

-   **プロトコル番号:** `/chief` と `/staff` の定義の `--protocol` が定数と等しいことは `cmd/chief/docs_test.go::TestDocumentedProtocolMatches` が、ガイドの値の表が等しいことは `cmd/chief/docs_test.go::TestGuideProtocolMatchesTool` が確かめる（どちらも既存。AC-12）。定数が `origin/main` の値 + 1 であることは、マージのときに `mergepr` が確かめる（`CLAUDE.md`「Protocol numbers」。AC-11）。

### 7.2. 統合テスト・セキュリティテスト

N/A。外部のコマンドもネットワークも使わない。

## 8. 実装優先順位 (Implementation Priorities)

1. 人が用意した pane から v2.4.3 のサンプルを採り、置き換えをして置く。
2. §3.1 の集合と判定の関数を置き、2 か所の比較を替える。
3. テストと README の記録を足す。
4. プロトコル番号を上げ、定義とガイドの番号をそろえる。

## 9. 将来の拡張性 (Future Extensibility)

-   OpenCode の新しい版で案内文の色が変わったときは、その版の実画面のサンプルを足し、§3.1 の集合に値を 1 つ足す（要件書 §4.5）。

## 変更履歴

- 2026-12-09 承認（isseis、#1376）
