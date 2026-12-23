# アーキテクチャ設計書：今の Claude Code の選択式の問いの画面の読み取り

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-23 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **サンプルの形だけの読み取り:** 問いの部品（範囲は §3.1）のすべての行を、決まった形のどれかに当てはめる。当てはまらない行が 1 つでもあれば、合わない画面と読む。
-   **読み取りの中で閉じる変更:** 変えるのは `internal/chief/screen_claude.go` の問いの読み取りだけにする。読み取りの結果の型（`Question`・`Option`）、共通の仕上げ（`finishQuestion`）、中継、キー入力は変えない。
-   **図の省略（簡易な進め方）:** 部品の間の関係もデータの流れも変わらないので、Mermaid の図を省く。

### 1.2. 設計の際に決めたこと（2026-12-23）

-   **設計のもとにする画面:** 本書が示す画面の形は、本書を書いたセッションの pane（Claude Code 2.1.357、Herdr 0.9.1）の画面を読んで決めた。サンプルは実装の PR の最初に採る。採ったサンプルが §3 の形と違うときは、実装を止めて人に相談する。人は推奨どおりに選んだ。理由は次の 2 つである。ADR: なし（このタスクの進め方で、このタスクの中で閉じる）。
    -   本書を書いたセッションの画面は作業の内容を含むので、サンプルにできない。
    -   採取には人の操作が必要なので、実装と同じ時期にまとめる。
-   **相談せずに進める違い:** 問いの文の前の縦線だけは、サンプルにある形に合わせて進める。どちらの形を読むかは、要件定義書 §1 の決定で定まるためである。ADR: なし（同上）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

行番号は `origin/main` `f138cd44` で確かめた。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `internal/chief/screen_claude.go` の問いの読み取り（`parseClaudeScreen`・`claudeOneQuestion`・`claudeTabsReview` と、その補助の関数、定数、正規表現） | 2.1.322 の形を読む | §3 の形の読み取りに置き換え、使わなくなった定数と関数を消す |
| 同 `claudePermission` | 権限の確認を読む | 変えない（§3.5） |
| 同 `claudePrompt` | 入力待ちの画面を読む | 変えない |
| `internal/chief/screen.go` の `finishQuestion` | 10 以上の番号と、折り返したマージの質問を拒む | 処理は変えない。選択肢 `Chat about this` に触れたコメントだけを直す |
| `internal/chief/relay.go`・`internal/chief/paneinput` | 番号のキーを 1 つ送る | 変えない |
| `internal/chief/testdata/screens/` | 2.1.322 の問いのサンプル | 同じ名前のファイルを採り直して置き換え、新しい形のサンプルを足す（§3.6） |
| `internal/chief/testdata/transcript/` | 2.1.336 の答えのサンプル | 実地の確認で残った答えの行を足す（§3.7） |
| `internal/chief/testdata/README.md` | サンプルの版、採り方、説明を書く | 新しい記録を足し、2.1.322 の問いを指す説明を直す |
| `internal/chief/` の `screen_test.go`・`samples_test.go`・`relay_test.go`・`transcript_test.go` | 2.1.322 の問いの形を確かめる | §7.1 のとおり直す |
| `internal/chief/records.go`、`.claude/commands/chief.md`、`.claude/commands/staff.md`、`docs/dev/guides/chief_guide.md` | プロトコル番号（今の値は `internal/chief/records.go:29`） | `main` の値 + 1 にそろえる |

## 3. コンポーネント設計 (Component Design)

### 3.1. 問いの部品の範囲と種類の見分け方

問いの部品は、最後の全幅の罫線（`─`）の次の行から、画面の最後の空でない行（操作の案内）までである。種類は、操作の案内の行の全体の一致で見分ける。

| 種類 | 操作の案内の行（先頭の空白 2 桁を含む） |
|---|---|
| 1 つを選ぶ問い | `  ↑/↓ to navigate · enter to select · esc to cancel` |
| 複数を選ぶ問い | `  ↑/↓ to navigate · space to toggle · esc to cancel` |
| タブのある問い、確かめのページ | `  ↑/↓ to navigate · ←/→ to switch · enter to select · esc to cancel` |
| 権限の確認 | 今の定数 `claudeFooterPermission` のまま |

-   タブのある問いと確かめのページは操作の案内が同じなので、選択肢で見分ける。選択肢が `Submit answers` と `Cancel` の 2 つだけのものを、確かめのページと読む。
-   どの案内にも一致しない画面は、これまでどおり入力待ちの画面として読み、それにも合わなければ合わない画面と読む。
-   見出しの次の行と、操作の案内の前の行は、空行であることを求める。それ以外の空行は、これまでどおり読み飛ばす。

### 3.2. 見出し

-   **1 つを選ぶ問いと複数を選ぶ問い:** `  Ask · <見出し>` である。
-   **タブのある問い:** `  Ask  <名前>   <名前>   Submit` である。名前の間は空白 3 桁で、最後は `Submit` である。答えたタブの名前には ` ✔` が付くので、名前から除く。タブの数（`Submit` を除く）は、これまでどおり 2 つ以上であることを求める。
-   操作の案内の種類と見出しの形が合わない画面は、合わない画面と読む。
-   複数を選ぶ問いの見出しは、タブの並びではなくなった。そのため、読み取りの結果のタブの名前（chief の出力の `tabs`）は空になる。`/chief` の定義は、`tabs` が空でないときに画面にほかの問いがあると人に伝えるので、空が正しい値であり、定義は変えない。

### 3.3. 問いの文

-   見出しの後から、番号 1 の選択肢の行の前までである。1 行以上あり、どの行も空白 2 桁で始まることを求める。字下げを除いた行を、改行でつなぐ。
-   縦線は、サンプルにある形だけを認める。縦線のないサンプルなら、字下げの直後が縦線（`│`）である行を合わない画面と読む。縦線のあるサンプルなら、縦線のない行を合わない画面と読み、縦線とその次の空白を問いの文から除く。
-   縦線のある行を黙って問いの文に含めると、マージの質問が普通の問いと読まれ、マージの質問としての扱いを受けずに中継できてしまう。そのため、必ず拒む。

### 3.4. 選択肢

| 行 | 形 |
|---|---|
| 選択肢 | 空白 2 桁、選択の位置の印（`❯ ` か空白 2 桁）、`<番号>. <名前>` |
| 説明 | 空白 7 桁の字下げ。0 行以上 |
| 複数を選ぶ問いの選択肢 | 名前の前に、チェックのない四角（`[ ] `）が付く。四角は名前から除く。ただし、自分で書く答えの名前には、これまでどおり四角を残す（`[ ] Type something else`） |
| 複数を選ぶ問いの説明 | 空白 11 桁の字下げ |
| 自分で書く答え | 最後の選択肢。四角を除いた名前が `Type something else` に完全に一致する。説明はない |
| 複数を選ぶ問いの送信 | 自分で書く答えの次の、`Submit` だけの行（空白 7 桁の字下げ） |

-   番号は 1 から順に並び、選択の位置の印はちょうど 1 つであることを求める。
-   **選択肢の折り返し:** 折り返した名前の続きの行が説明と同じ字下げなら、画面の文字からは説明と見分けられないので、説明の行として読む。名前と説明の文字は、欠けることなく名前か説明のどちらかに入る（要件 AC-08）。中継は番号で選ぶので、送るキーは変わらない。折り返しの行がこの表のどの形にも当てはまらないときは、§1.2 のとおり相談する。
-   **答えたタブに戻った画面:** 選んだ選択肢の名前の後に ` ✔` が付く。中継しない問いなので、画面にあるとおり名前に含める。
-   **確かめのページ:** 見出しの後の答えの一覧を問いの文とし、選択肢は `1. Submit answers` と `2. Cancel` の 2 つであることを求める。

### 3.5. 権限の確認

権限の確認の読み取りは変えない。今の版のサンプルを新しい名前で足し、今の読み取りで読めることを確かめる。読めれば形は変わっていないので、既存の 3 つのサンプルも残す。読めないときは、§1.2 のとおり実装を止めて人に相談する。

### 3.6. 画面のサンプル

既存の名前のサンプルは、採り直して中身を置き換える。ほかのテストが同じ名前で読むので、問いの内容（果物・色・飲み物、PR #123 のマージの質問）も同じにする。

| ファイル（`internal/chief/testdata/screens/`） | 扱い |
|---|---|
| `claude-question-single.ansi`、`claude-question-single-cursor.ansi`、`claude-question-multi.ansi`、`claude-question-tabs.ansi`、`claude-question-tabs-second.ansi`、`claude-question-tabs-review.ansi`、`claude-merge-question.ansi` | 置き換える |
| `claude-question-tabs-back.ansi`（答えたタブに戻った画面） | 足す |
| `claude-question-wrapped-text.ansi`（折り返した問いの文） | 足す |
| `claude-question-wrapped-option.ansi`（折り返した名前と説明） | 足す |
| `claude-question-no-description.ansi`（説明のない選択肢） | 足す |
| `claude-permission-current.ansi`（今の版の権限の確認） | 足す |

採り方は `internal/chief/testdata/README.md`「採り方」に従う。ただし、pane への入力はすべて人が行う。

### 3.7. 答えの transcript のサンプル

実地の確認で答えを中継した後、採取用の pane の transcript から、問いの呼び出しとその答えの行を採り、`internal/chief/testdata/transcript/claude-answer-relayed.jsonl` として置く。形は既存の `claude-answer-select.jsonl` と同じ 2 行である。

本書を書いたセッションの transcript（2.1.357、人がキーを打った答え）では、答えの行の最上位に `serverClassifierContext` と `toolResultParts` があった。`toolUseResult` のメンバーは `answers`・`annotations`・`questions` だけで、`annotations` は空だった。読み取りが知らないメンバーを人の入力とみなすのは、そのメンバーが `toolUseResult` の中にある場合だけなので、読み取りは変えない前提で進める。読み取りが、中継した答えのサンプルを人の入力と読んだときは、実装を止めて人に相談する。

## 4. エラーハンドリング設計 (Error Handling Design)

新しいエラーも番兵も足さない。読めない問いは、これまでどおり `ScreenUnmatched` になる。

## 5. セキュリティ考慮事項 (Security Considerations)

-   chief の画面の読み取りの例外（`CLAUDE.md`「Declare, don't infer」）の境界は変わらない。送る入力の範囲も変わらない。
-   画面の文字は信頼できない入力である。問いの文や選択肢が部品の形をまねても、番号の並び、印の数、見出し、操作の案内のすべてが合う場合にしか、問いと読まない。
-   サンプルの置き換えは `internal/chief/testdata/README.md`「置き換えたもの」の規則に従う。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A。画面を読み、照合値を確かめ、キーを送る流れは変わらない。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

-   **サンプルの読み取り:** 期待する読み取りの表と `TestParseScreenSamples` で、すべてのサンプルを確かめる（AC-04〜AC-08・AC-10）。期待する値は画面から書き、読み取りの出力を写さない。
-   **合わない画面:** `TestParseScreenRejectsNonMatching` のテストケースの表を、今の形のサンプルを書き換えたケースに置き換える。AC-09 の各項目のケースを含める。2.1.322 の形は、テストの中の短い画面で確かめる。
-   **選択の位置:** `TestClaudeCursorOnChat` は、自分で書く答えの選択肢に選択の位置がある場合のテストに書き換える。
-   **中継:** `TestRelayRefusesOption` などの既存のテストを、選択肢 `Chat about this` のない形に合わせる（AC-11）。
-   **transcript:** 答えのサンプルを、既存の `claude-answer-select.jsonl` と同じ表に足す（AC-13）。
-   **壊し確認:** 追加または変更したテストが確かめる対象を壊し、テストが失敗することを確かめて、コミットメッセージに書く。

### 7.2. 実地の確認

本物の Herdr と Claude Code で、答えの中継を 1 回以上行う（AC-12）。自動のテストでは、今の Claude Code が番号のキーを受け取ることを確かめられないためである。

## 8. 実装優先順位 (Implementation Priorities)

1. サンプルを採り、§3 の形と比べる。
2. 読み取りとテストを置き換える。
3. プロトコル番号と文書をそろえる。
4. 実地の確認を行い、transcript のサンプルを足す。

## 9. 将来の拡張性 (Future Extensibility)

N/A。画面の形が変わったときの手順は要件定義書 §4.5 のとおりで、そのための仕組みは作らない。
