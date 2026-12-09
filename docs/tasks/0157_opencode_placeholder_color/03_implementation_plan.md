# 実装計画書：OpenCode 2.4.3 の入力欄の案内文の色

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-09 |
| Review date | 2026-12-09 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、次の 4 つを行う。

-   OpenCode v2.4.3 の空の入力欄の実画面をサンプルとして足す。
-   案内文の色を 138 と 128 の集合として判定する 1 つの関数を置く。
-   入力欄の判定と選択の位置の判定で、その関数を使う。
-   chief のプロトコル番号を上げる（要件書 F-004）。

**実装原則:**

-   変えるのは `02_architecture.md` §2.1 の表の箇所と、本計画書の進捗と記録だけである。
-   Go のコメント、識別子、文字列リテラルは英語で書く。
-   テストを書いた後、対象を壊してテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
-   エージェントは pane に入力しない。`herdr agent read` だけを使う（`internal/chief/testdata/README.md`「採り方」）。また、`chief` を入れない（`CLAUDE.md`「Tool Execution Safety」）。

### 1.1. 既存コード調査結果

`origin/main`（`32ebcb48`）で確かめた。

-   `internal/chief/screen_opencode.go`:
    -   `openCodePlaceholderColor`（38 行目）と `openCodePlaceholderGray = 138`（43 行目）が、案内文の色の 1 色の定義である。
    -   この色を使うのは、`openCodeCursor`（199 行目）の中の 218 行目の `==` と、`openCodeIsPlaceholder`（490 行目）の中の 495 行目の `!=` の 2 か所だけである。`git grep -n 'openCodePlaceholderColor\|openCodePlaceholderGray'` の結果は 6 行だった。内訳は、定義の 2 行（38・43 行目）、そのコメントの 2 行（35・42 行目）、この色を使う 2 か所である。
-   `internal/chief/screen_ansi.go:22-25`: `rgb` は `set` と 3 つの `uint8` の成分を持つ構造体で、`==` で比べられる。
-   `internal/chief/screen_test.go`:
    -   138 の色を書いたエスケープの並びを直接持つテストは 2 つある。`TestOpenCodeCursorNeedsOneMark`（348 行目。351 行目に `gray`）と、`TestInputPlaceholderNeedsItsStyle`（505 行目。518 行目）である。
    -   `openCodeScreenWants`（167 行目）が、各サンプルの期待する読み取りを持つ。`TestParseScreenSamples`（215 行目）は、それを読む。
-   `internal/chief/samples_test.go`: `screenRows`（102 行目）の `input line` の行と、`TestScreenSamplesCoverEveryRow`（131 行目）。サンプルの中に置き換えていない値が残っていないことを確かめる `TestSamplesFollowReplacementRules`（73 行目）もある。
-   `internal/chief/testdata/README.md`: 「後から採ったもの」の節に、v2.4.3 のバックグラウンドのシェルのサンプルを採った記録がある。新しいサンプルの記録は、この節に同じ形で足す。
-   プロトコル番号: `internal/chief/records.go:29` の `const Protocol = 13`。`.claude/commands/chief.md` に `--protocol 13` が 17 か所（16 行。131 行目に 2 つある）、`docs/dev/guides/chief_guide.md:30` の値の表に `13` がある（`grep -o -- '--protocol 13'` の数で確かめた）。#1371 で `main` に入った `.claude/commands/staff.md` にも 6 か所ある（`origin/main` `19249e0e`）。これらが等しいことは、`cmd/chief/docs_test.go` の `TestDocumentedProtocolMatches`（270 行目）と `TestGuideProtocolMatchesTool`（603 行目）が確かめる。
-   テストの補助のファイル（`testutil/`・`test_helpers*.go`）は新しく必要ない。サンプルは既存の `readScreenSample` で読む。

### 1.2. 計画の際に決めたこと（2026-12-09）

-   **フェーズと PR の構成:** サンプル、色の集合、テストは互いに依存する。そのため、1 つのフェーズ、1 本の PR にする。`実装モデル要件` は、§3.2 の判定理由のとおり `low` にする。ADR: なし（実装の順序と PR の分け方はこのタスクの中で閉じる）。
-   **自動送信は `hold` にする。** 人が使い捨ての Herdr の workspace に OpenCode 2.4.3 の pane を用意し、`/new` を打ってから `/runplan` を打つ。chief が `/runplan` を自動で送ると、pane の用意の前に始まるためである。人は推奨どおり `hold` を選んだ。ADR: なし（同上）。
-   **サンプルは、使い捨ての workspace の pane から採る。** 既存のタスクの pane から読み取りだけで採る案は選ばなかった。README の採り直しの手順と同じにし、タスクの作業の画面を混ぜないためである。人は推奨どおりに選んだ。ADR: なし（同上）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 案内文の色の集合とサンプル

#### ステップ 1-1: OpenCode 2.4.3 の空の入力欄のサンプル

-   **変更対象ファイル:** `internal/chief/testdata/screens/opencode-after-new-v2.4.3.ansi`（新しいファイル）、`internal/chief/testdata/README.md`
-   **作業内容:**
    -   [x] 人に、使い捨ての workspace の OpenCode の pane の ID を尋ねる。pane は、OpenCode v2.4.3 で `/new` を打った後の入力待ちで、入力欄に案内文が出ている。pane が用意されていないときは、用意を頼んで待つ。
    -   [x] `herdr agent read <pane> --format ansi --source recent --lines 200` で読み、上のファイルに保存する。`02_architecture.md` §3.2 の「前提の確かめ」を行う（入力欄の行が案内文の形に合い、見える文字がすべて `38;2;128;128;128` で描かれていること）。成り立たないときは、見つけた違いを報告して止まり、人に問う。
    -   [x] README の「置き換えたもの」の表の規則で、採った人を特定できる値を置き換える。置き換えの後、ホームのパスと利用者名が残っていないことを確かめる。OpenCode は長いパスを `…` で切って描くので、パスの行は目で読み、途中で切れたホームのパスやログイン名の断片も置き換える（既存の `opencode-background-shell.ansi` の 64 行目には、切れたログイン名が残っている）。
    -   [x] README の「後から採ったもの」の節に、採った日、OpenCode と Herdr の版、採り方を書く。`screens/` のファイルの表に新しい行を足す（AC-07）。
-   **完了条件:** サンプルがあり、README に記録がある。また、サンプルのファイルを `grep` で直接調べて、採った人のホームのパス、ログイン名、氏名、利用者名が見つからない（`TestSamplesFollowReplacementRules` が確かめるのは、ホームのパス、UUID、noreply のアドレスだけである）。`…` で切れたパスの行に、それらの断片も残っていない。

#### ステップ 1-2: 案内文の色の集合と判定の関数

-   **変更対象ファイル:** `internal/chief/screen_opencode.go`
-   **作業内容:**
    -   [x] `02_architecture.md` §3.1 の `openCodePlaceholderColors`（138 と 128）と `openCodeIsPlaceholderColor` を置く。
    -   [x] `openCodeIsPlaceholder` の色の比較（495 行目）を、`openCodeIsPlaceholderColor` に替える。
    -   [x] `openCodeCursor` の色の比較（218 行目）を、`openCodeIsPlaceholderColor` に替える。
    -   [x] `openCodeIsPlaceholder` を、見える文字がすべて同じ色であることも求めるように替える（`02_architecture.md` §3.1、AC-04）。
    -   [x] 1 色を前提にしたコメントを、色の集合を指す文に直す。`internal/chief/screen_opencode.go` の 191-198 行目（「the placeholder gray」）・457-459 行目・487-489 行目である。`internal/chief/screen_test.go` のコメントは、ステップ 1-3 で直す。
    -   [x] `openCodePlaceholderColor` と `openCodePlaceholderGray` を消す。消した後、2 つの名前の参照（コメントを含む）がどこにも残っていないことを確かめる。
-   **完了条件:** `go build ./internal/chief` が通る。

#### ステップ 1-3: テスト

-   **変更対象ファイル:** `internal/chief/screen_test.go`、`internal/chief/samples_test.go`
-   **作業内容:**
    -   [x] `openCodeScreenWants` に新しいサンプルの期待する読み取りを足す。値は `02_architecture.md` §3.2 の「期待する読み取り」のとおり、読み取りの契約に当てはめた値にする（入力欄は空、バックグラウンドのシェルは `BackgroundRunsUnreadable`）。読み取りが契約と食い違う項目があるときは、期待する値を読み取りに合わせて書かない。実装を止め、要件書 §1 の決定のとおり、人に次の道を選んでもらう（AC-06）。
    -   [x] `screenRows` の `input line` の行の `opencode` に、新しいサンプルを足す。
    -   [x] `internal/chief/screen_test.go` の 371-373 行目の 1 色を前提にしたコメント（「a color other than the gray」）を、色の集合を指す文に直す。
    -   [x] `TestInputPlaceholderNeedsItsStyle` に `02_architecture.md` §7.1 の「入力欄の色の判定」の 4 つの場合を足す。
    -   [x] `02_architecture.md` §7.1 の「選択の位置の色の判定」の場合を足す。v2.2.6 の質問の画面の選択されていない番号の色を 128 に替えても選択の位置が変わらない場合と、集合にない灰色に替えると選択の位置なしになる場合である。場合は `TestOpenCodeCursorNeedsOneMark` の場合の表に足す。書き換える前のサンプルの選択の位置を先に確かめる。
    -   [x] 壊しての確かめ: `02_architecture.md` §7.1 の「壊しての確かめ」の 4 つを行い、元に戻す。集合から 128 を除いたときに入力欄のテストと選択の位置のテストの両方が失敗することも、ここで確かめる（AC-10）。
-   **完了条件:** `go test -tags test ./internal/chief` が通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-4: プロトコル番号

-   **変更対象ファイル:** `internal/chief/records.go`、`.claude/commands/chief.md`、`.claude/commands/staff.md`、`docs/dev/guides/chief_guide.md`
-   **作業内容:**
    -   [x] `git fetch origin main` の後、`origin/main` の `internal/chief/records.go` の `Protocol` の値を読み、その値 + 1 を新しい番号にする（`CLAUDE.md`「Protocol numbers」）。
    -   [x] `Protocol` の定数を新しい番号にする（AC-11）。
    -   [x] `.claude/commands/chief.md` と `.claude/commands/staff.md` のすべての `--protocol`（`git grep -- '--protocol'` で、chief を呼ぶ定義がほかにないことも確かめる）と、`docs/dev/guides/chief_guide.md` の 2 章の値の表を、新しい番号にする（AC-12）。
    -   [x] `make doc-guard` を走らせ、`TestDocumentedProtocolMatches` と `TestGuideProtocolMatchesTool` が通ることを確かめる。
-   **完了条件:** 定数、定義、ガイドの番号が等しく、`make doc-guard` が通る。

#### ステップ 1-5: グリーンゲートと記録

-   **変更対象ファイル:** `docs/tasks/0157_opencode_placeholder_color/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [x] `make fmt` を走らせる。
    -   [x] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。
    -   [x] `make deadcode` を走らせ、出力がないことを確かめる。
    -   [x] 進捗の記録をコミットする。
-   **完了条件:** グリーンゲートと `make deadcode` が通る。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1（フェーズ 1 完了）:** ステップ 1-1〜1-5 が終わり、グリーンゲートが通る。

### 3.2 PR 構成

本タスクは 1 つのフェーズ（ステップ 1-1〜1-5）で、実装は 1 本の PR で行う。

**実装モデル要件**: low

**判定理由**: 新しい設計の判断、パネルの条件、競合する手法、2 つ以上の Conditional checks、孤立した高リスクのステップのいずれにも当たらないため。

**自動送信**: hold

## 4. テスト戦略 (Test Strategy)

-   **サンプルの読み取り:** `internal/chief/screen_test.go::TestParseScreenSamples` が、新しいサンプルと既存のサンプルを期待する読み取りと比べる。`internal/chief/samples_test.go::TestScreenSamplesCoverEveryRow` が、サンプルが表に並んでいることを確かめる。置き換えていない値がないことは、`samples_test.go::TestSamplesFollowReplacementRules`（既存）が確かめる。
-   **色の判定:** `TestInputPlaceholderNeedsItsStyle` と、選択の位置の色のテスト（`TestOpenCodeCursorNeedsOneMark`）が、128、138、集合にない灰色、打った文字の色、138 と 128 の混じった行、形の違う 128 の行の場合を確かめる。
-   **実行の経路:** どのテストも `make test` で走る。

## 5. リスク管理 (Risk Management)

-   **v2.4.3 の画面のほかの違い:** 新しいサンプルで、入力欄以外の項目の読み違いが見つかることがある。そのときは期待する値を読み取りに合わせず、止める。人が、別の issue を立て、その修正を待ってこのタスクを続けるか、決定の変更として範囲を広げるかを選ぶ（要件書 §1 の決定、ステップ 1-3、AC-06）。
-   **pane の用意:** サンプルを採るには、人が用意した pane が必要である。自動送信を `hold` にして、用意の前に `/runplan` が始まらないようにする（§1.2）。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] ステップ 1-1: OpenCode 2.4.3 の空の入力欄のサンプル
-   [x] ステップ 1-2: 案内文の色の集合と判定の関数
-   [x] ステップ 1-3: テスト
-   [x] ステップ 1-4: プロトコル番号
-   [x] ステップ 1-5: グリーンゲートと記録
-   [x] PR を作成した: https://github.com/isseis/yt2column/pull/1377
-   [ ] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 128 の案内文の行を空と読む | `test` | `internal/chief/screen_test.go::TestParseScreenSamples`（新しいサンプル）、`internal/chief/screen_test.go::TestInputPlaceholderNeedsItsStyle` | 1-1, 1-3 |
| AC-02 | 138 の案内文の行をこれまでどおり空と読む | `test` | `internal/chief/screen_test.go::TestParseScreenSamples`（`opencode-after-new.ansi`）、`internal/chief/screen_test.go::TestInputPlaceholderNeedsItsStyle` | 1-3 |
| AC-03 | 集合にない色の文字や、形の違う行を送っていない文字と読む | `test` | `internal/chief/screen_test.go::TestInputPlaceholderNeedsItsStyle`（打った文字の色、集合にない灰色、形の違う 128 の行）、`internal/chief/screen_test.go::TestInputEmptyNeedsThePlaceholderForm`（形の違う 138 の行。既存） | 1-3 |
| AC-04 | 138 と 128 が混じった案内文の行を送っていない文字と読む | `test` | `internal/chief/screen_test.go::TestInputPlaceholderNeedsItsStyle`（一部の文字を 138 に替えた v2.4.3 のサンプル） | 1-2, 1-3 |
| AC-05 | サンプルが v2.4.3 の pane から読んだ画面で、テストが空と読む | `test`, `manual` | `internal/chief/screen_test.go::TestParseScreenSamples`。採った pane と版は README の記録を PR のレビューで読む | 1-1, 1-3 |
| AC-06 | サンプルを表と期待する読み取りに登録し、ほかの項目を画面のとおりに書く | `test`, `manual` | `internal/chief/samples_test.go::TestScreenSamplesCoverEveryRow`、`internal/chief/screen_test.go::TestParseScreenSamples`。期待する値が画面と合うことは PR のレビューで読む | 1-3 |
| AC-07 | README に記録を書き、個人を特定できる値を置き換える | `test`, `manual` | 置き換えていない値がないことは `internal/chief/samples_test.go::TestSamplesFollowReplacementRules`（既存）。README の記録は PR のレビューで読む | 1-1 |
| AC-08 | 集合の色の番号は選択されていないと読み、選択の位置を示す色の番号がちょうど 1 つのときだけ選択の位置と読む | `test` | `internal/chief/screen_test.go::TestOpenCodeCursorNeedsOneMark` | 1-3 |
| AC-09 | v2.2.6 の質問の画面の選択の位置の読み取りが変わらない | `test` | `internal/chief/screen_test.go::TestParseScreenSamples`（`opencode-question-single.ansi`・`opencode-question-single-cursor.ansi`） | 1-3 |
| AC-10 | 2 つの判定が 1 つの色の集合の定義を使う | `test`, `manual` | 集合から 128 を除くと、`TestParseScreenSamples` の新しいサンプルの場合と `TestOpenCodeCursorNeedsOneMark` の 128 の場合の両方が失敗すること（ステップ 1-3 の壊しての確かめ。証拠はコミットメッセージの記録である）。2 つの判定の本体は PR のレビューで読む | 1-2, 1-3 |
| AC-11 | プロトコル番号を `origin/main` の値 + 1 にする | `static` | マージのときに `mergepr` が `origin/main` の値 + 1 であることを確かめる（`CLAUDE.md`「Protocol numbers」）。実装の時点の値は PR のレビューで読む | 1-4 |
| AC-12 | 定義の `--protocol` とガイドの値の表が定数と等しい | `test` | `cmd/chief/docs_test.go::TestDocumentedProtocolMatches`、`cmd/chief/docs_test.go::TestGuideProtocolMatchesTool`（どちらも既存） | 1-4 |

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-12 がすべて確かめられている。
-   `make test`、`make lint`、`make deadcode` が通る。
-   壊しての確かめの結果がコミットメッセージにある。

## 9. 次のステップ (Next Steps)

1. 本 PR（3 つの文書）をレビューし、`/runpr` で承認してマージする。
2. マージの後、人が使い捨ての Herdr の workspace に OpenCode 2.4.3 の pane を用意し、`/new` を打つ。
3. `/runplan 0157` でフェーズ 1 を実装し、実装の PR を開く。
4. 番号を上げる PR なので、人が実装の PR の `/runpr` の前に、その PR のブランチで `make install-chief` を走らせて chief を入れ直す（`docs/dev/guides/chief_guide.md` の 2 章）。
5. 実装の PR のマージの後、人が `main` を更新し、`make install-chief` で chief を入れ直す。

## 変更履歴

- 2026-12-09 承認（isseis、#1376）
