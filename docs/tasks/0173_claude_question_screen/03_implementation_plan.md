# 実装計画書：今の Claude Code の選択式の問いの画面の読み取り

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-23 |
| Review date | 2026-12-23 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、chief が今の Claude Code の問いの画面を読み、答えを中継できるようにする。

**実装原則:**

-   変えるのは `02_architecture.md` §2.1 の表の箇所と、そのテスト、サンプルの README、`_checks/` の一時スクリプト、本計画書の記録だけである。
-   採ったサンプルが `02_architecture.md` §3 と縦線の有無のほかに違うときは、実装を止めて人に相談する。縦線のあるサンプルとないサンプルが混ざったときも、同じく相談する。
-   エージェントは pane に入力せず、`chief` をビルドもインストールもしない。
-   テストを書いた後、対象を壊してテストが失敗することを確かめ、結果をコミットメッセージに書く。

### 1.1. 既存コード調査結果

`origin/main`（`f138cd44`）で確かめた。

-   **読み取り:** `internal/chief/screen_claude.go` の定数（9-39 行目）、部品の下端の行数の定数、`claudeHeader`・`claudeTabBar`、`claudeWidgetBody`・`claudeWidgetHead`・`claudeTabNames`・`claudeOneQuestion`・`claudeOptions`・`claudeTabsReview` が、2.1.322 の問いの形を読む。
-   **そのまま使うもの:** `claudeOption`（字下げを引数で受け取る）、`lastRuleBefore`、`nonBlank`、`joinTexts`、`numberedOption`、`finishQuestion`。
-   **画面のテスト:** `internal/chief/screen_test.go` の `claudeScreenWants`・`claudeFruitSingle`、`TestPickerQuestionRelayable`、`TestClaudeCursorOnChat`、`TestParseScreenOptionDescriptions`、`TestParseScreenRejectsNonMatching`、`TestQuestionShapesNotSampled` が、2.1.322 の問いの形に依存する。`internal/chief/samples_test.go` の `screenRows` は、サンプルの一覧を持つ。
-   **中継のテスト:** `internal/chief/relay_test.go` の `TestRelayRefusesOption` は、選択肢 4 と 5 を自分で書く答えと `Chat about this` として使う。`TestNoCheckValueForUnrelayable` と `TestRelayRefusesTabbedQuestion` は、サンプルの名前を並べる。
-   **サンプルを名前で読むほかのテスト:** `internal/chief` の `snapshot_test.go`・`output_test.go`・`staff_test.go`・`send_test.go`・`reset_test.go`・`removal_test.go`・`autosend_test.go`・`conflict_test.go`・`wait_test.go`・`maintask_test.go`。サンプルの名前と問いの内容を保つので、変更が必要なのは、`Chat about this` に依存する箇所があったときだけである。
-   **マージの質問のサンプルにある要約の行を読むテスト:** `screen_test.go` の `TestReadRunprNext` と `TestReadScreenNext` は、`claude-merge-question.ansi` の問いの上に `NEXT: /mkarch 0123` の行があることを求める。
-   **transcript:** `internal/chief/transcript_test.go:261` と `internal/chief/screen_test.go:890` の表が `claude-answer-select.jsonl` を読む。
-   **プロトコル番号:** `internal/chief/records.go:29` の `const Protocol = 17`、`.claude/commands/chief.md` と `.claude/commands/staff.md` の `--protocol`、`docs/dev/guides/chief_guide.md` の 2 章の表。一致は `cmd/chief/docs_test.go` の `TestDocumentedProtocolMatches` と `TestGuideProtocolMatchesTool` が確かめる。
-   **テストの補助:** 新しい補助のファイルは必要ない。

### 1.2. 計画の際に決めたこと（2026-12-23）

-   **PR の分け方:** 1 つのフェーズ、1 本の PR にする。サンプル、読み取り、テストは互いに依存し、分けるとグリーンゲートを通らないためである。人は推奨どおりに選んだ。ADR: なし（PR の分け方はこのタスクの中で閉じる）。
-   **実地の確認の位置:** PR を開く前に行う。人が選んだ「マージ前」を満たし、答えの transcript のサンプルを同じ PR のレビューに含められるためである。ADR: なし（同上）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 今の形の読み取りと実地の確認

#### ステップ 1-1: サンプルの採取

-   **変更対象ファイル:** `internal/chief/testdata/screens/` の `02_architecture.md` §3.6 のファイル、`internal/chief/testdata/README.md`
-   **作業内容:**
    -   [x] 人に、§9 のとおり用意した採取用の pane の ID を聞く。Claude Code と Herdr の版を記録する。
    -   [x] 人に渡す依頼の文を用意する。§3.6 の画面を順に出すためのもので、既存のサンプルと同じ問いの内容にする。マージの質問は、`.claude/commands/runpr.md` の step 4 の item 3 の文と選択肢にし、問いの上に、今のサンプルと同じ要約の行（`NEXT: /mkarch 0123` を含む）を出させる。
    -   [x] 人が画面を 1 つ出すたびに、`herdr agent read <pane> --format ansi --source visible --lines 200` で読んで保存する。
    -   [x] 各画面を `02_architecture.md` §3 の形と比べる。縦線のほかに違いがあるか、縦線の有無がサンプルの間で混ざっていれば、止まって人に相談する。
    -   [x] README の「置き換えたもの」の規則で値を置き換え、目でも読んで、採った人を特定できる値が残っていないことを確かめる。
    -   [x] README に、採った日、版、採り方、各サンプルの説明を書く（AC-02）。2.1.322 の問いを指す説明（採った版、複数を選ぶ問いの `Submit` のタブ、`Type something.`）も直す。
-   **完了条件:** 12 のサンプルと README の記録がある。

#### ステップ 1-2: 読み取りとテスト

-   **変更対象ファイル:** `internal/chief/screen_claude.go`、`internal/chief/screen_test.go`、`internal/chief/samples_test.go`、`internal/chief/relay_test.go`、`internal/chief/screen.go`・`internal/chief/send.go`（コメントだけ）。ほかのテストは、`Chat about this` に依存する箇所があったときだけ変える
-   **作業内容:**
    -   [x] 問いの読み取りを `02_architecture.md` §3.1〜§3.4 の形に置き換え、使わなくなった定数、正規表現、関数を消す。権限の確認には、§3.5 のとおり今の版の下端の行を足す。ファイルの先頭のコメントの版と、`screen.go` と `send.go` の、チャットの選択肢に触れたコメントも直す。
    -   [x] `claudeScreenWants` と `screenRows` を、すべてのサンプルに合わせる。期待する値は画面から書く。
    -   [x] `TestParseScreenRejectsNonMatching` の Claude Code の問いのケースを、AC-09 の各項目のケースに置き換える。
    -   [x] `TestQuestionShapesNotSampled` に、Claude Code の 10 以上の番号のケースを足し、折り返したマージの質問のケースを今の形に合わせる。
    -   [x] `TestClaudeCursorOnChat` を、自分で書く答えに選択の位置がある画面を合わない画面と読むことのテストに書き換え、名前もそれに合わせる。
    -   [x] `TestPickerQuestionRelayable`、`TestParseScreenOptionDescriptions`、`TestRelayRefusesOption` を今の形に合わせる。`TestNoCheckValueForUnrelayable` と `TestRelayRefusesTabbedQuestion` に、足したサンプルを加える。
    -   [x] 壊し確認を行い、結果をコミットメッセージに書く。
-   **完了条件:** `go test -tags test ./internal/chief` が通る。

#### ステップ 1-3: プロトコル番号と文書

-   **変更対象ファイル:** `internal/chief/records.go`、`.claude/commands/chief.md`、`.claude/commands/staff.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/chief_architecture.md`
-   **作業内容:**
    -   [x] `git fetch origin main` の後、`origin/main` の `Protocol` の値 + 1 に定数を上げ、2 つの定義のすべての `--protocol` とガイドの 2 章の表をそろえる（AC-14・AC-15）。
    -   [x] ガイドの 1 章の「エージェント」の行の、Claude Code の版を分けて書く。問いの画面にはサンプルを採った版を書き、入力待ちの画面は今書いてある版のままにする（AC-16）。
    -   [x] `docs/dev/chief_architecture.md` の `bad_option` の行から、チャットを除く。
-   **完了条件:** `make doc-guard` が通る。

#### ステップ 1-4: 実地の確認

-   **変更対象ファイル:** `internal/chief/testdata/transcript/claude-answer-relayed.jsonl`、`internal/chief/testdata/README.md`、`internal/chief/transcript_test.go`、`internal/chief/screen_test.go`、本計画書（記録）
-   **作業内容:**
    -   [x] ステップ 1-1〜1-3 をコミットし、`make test` と `make lint` が通ることを確かめる。
    -   [x] 人に次の操作を頼んで待つ。
        1.  動いている `/chief` と `/staff` を止める。`/chief` のセッションは、`/clear` するか Claude Code を終了して終える。セッションが残っていると、ほかの pane の `/chief` は `lock_held` で拒まれるためである。
        2.  この worktree で `make install-chief` を実行する。
        3.  採取用の pane に、1 つを選ぶ問いを出させ、そのままにする。選択肢が薄い色で描かれていても待たない。
    -   [x] 採取用の pane の中継の前の画面を読み、初めの選択の位置と、選択肢の描かれ方（薄い色か普通の色か）を記録する。読んだ時点の描かれ方であり、キーを送る瞬間のものとは限らないので、薄い色の間のキーが受け取られるかどうかの根拠にはしない。
    -   [x] 人に次の操作を頼んで待つ。
        1.  `/runplan` を実行している workspace に Claude Code の pane をもう 1 つ開き、そこで `/chief once` を実行し、選択の位置にない選択肢を選んで中継する。chief の workspace をタスクの workspace と分ける規則（chief 利用ガイドの 1 章）の、この確認のときだけの例外とする。
    -   [x] 採取用の pane の画面と transcript を読み、選んだ選択肢が答えになったことを確かめる（AC-12）。
    -   [x] 確かめた後、`/chief once` を実行した pane を人に閉じてもらう。残すと、chief のロックが残り、この workspace への送信も `pane_ambiguous` で止まるためである。
    -   [x] 問いの呼び出しと答えの 2 行をサンプルとして置き、`02_architecture.md` §3.7 の規則で項目を削って値を置き換え、README に採り方を書く。`claude-answer-select.jsonl` とのメンバーの違いも、削った項目を除いて README に書く。
    -   [x] サンプルを 2 つのテストの表に足し、人の入力を含まないと読まれることを確かめる（AC-13）。人の入力と読むときは、止まって人に相談する。
    -   [x] §7 の「実地の確認の記録」を埋める。この後にマージまでの間で `02_architecture.md` §7.2 のコードの処理が変わったときは、人が chief を入れ直して中継からやり直し、記録を書き直す。PR を開いた後の修正でも分かるように、この条件を PR の説明にも書く。
-   **完了条件:** 記録とサンプルがあり、テストが通る。

#### ステップ 1-5: グリーンゲートと記録

-   **変更対象ファイル:** `docs/tasks/0173_claude_question_screen/_checks/screen_samples_diff.sh`、本計画書（記録だけ）
-   **作業内容:**
    -   [x] AC-10 の差分を確かめるスクリプトを §7 の「一時スクリプトの記録」のとおりに書き、コミットする。壊し確認をした後、PR のブランチで実行し、結果を §7 に記録する。
    -   [x] `make fmt`、`make test`、`make lint`、`make deadcode` を走らせ、すべて通ることを確かめる。
    -   [x] 進捗の記録をコミットする。
-   **完了条件:** スクリプトが成功した記録があり、4 つのコマンドが通る。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1:** サンプルがそろい、設計の形と合うことを確かめた（ステップ 1-1）。
-   **M2:** 今の形を読み、番号と文書がそろった（ステップ 1-2・1-3）。
-   **M3:** 実地の確認が終わり、グリーンゲートが通った（ステップ 1-4・1-5）。

### 3.2 PR 構成

本タスクは 1 つのフェーズ（ステップ 1-1〜1-5）で、実装は 1 本の PR で行う。

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-2 が、ほかの pane へキーを送るかを決める読み取りを置き換える、孤立した高リスクのステップに当たる。軽いモデルでは、サンプルにない画面を拒む条件を落としたり、期待する値を読み取りの出力に合わせて書いたりする誤りが起きやすい。

**自動送信**: hold

## 4. テスト戦略 (Test Strategy)

-   **ユニットテスト:** `02_architecture.md` §7.1 のとおり。どれも `make test` で走る。
-   **統合テスト:** 自動のものは足さない。本物の Herdr と Claude Code での確認は、ステップ 1-4 で人と行う。
-   **後方互換:** 既存のテストが通ることと、サンプルと期待する読み取りの差分が AC-10 の範囲に収まることで確かめる。

## 5. リスク管理 (Risk Management)

-   **採取の時点の版で、画面の形がまた変わっている:** ステップ 1-1 で設計の形と比べ、違えば止まって相談する。
-   **選択肢が薄い色の間のキーが受け取られない:** 2.1.357 は、選択肢をすべて薄い色で描くことがある。本書の作成時には 4 分ほど続いた。人が別の pane にいることと関わる可能性があるが、条件は分かっていない。その間に送ったキーが受け付けられるかも確かめていない。chief は、キーを送った後の約 15 秒の間、Herdr が報告する状態が変わらなければ、中継の失敗として示し、その workspace への送信を止める。もう一度中継するには、人が停止を解く必要がある。画面は確かめないので、状態が別の理由で変わると、キーが受け取られていなくても送ったと示す。そのため、答えになったことは transcript で確かめる。実地の確認は、人が chief の pane にいる普段の状態のまま行い、描かれ方を記録する。キーが受け取られなければ、人に相談する。
-   **ブランチの chief が入っている間、`main` の定義の `/chief` が使えない:** 番号が違うので拒まれる。人は、実地の確認の間だけほかの `/chief` と `/staff` を止める。マージまで `main` の chief を使うときは、`main` から入れ直す。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] ステップ 1-1: サンプルの採取
-   [x] ステップ 1-2: 読み取りとテスト
-   [x] ステップ 1-3: プロトコル番号と文書
-   [x] ステップ 1-4: 実地の確認
-   [x] ステップ 1-5: グリーンゲートと記録
-   [x] PR を作成した: https://github.com/isseis/yt2column/pull/1488
-   [x] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

テストの場所は、断りのない限り `internal/chief/` の下である。

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 12 の画面のサンプルと期待する読み取り | `test`, `manual` | `samples_test.go::TestScreenSamplesCoverEveryRow`、`screen_test.go::TestParseScreenSamples`。採った版は README の記録を PR のレビューで読む | 1-1, 1-2 |
| AC-02 | README の記録と値の置き換え | `test`, `manual` | `samples_test.go::TestSamplesFollowReplacementRules`。README の文は PR のレビューで読む | 1-1 |
| AC-03 | 2.1.322 の問いのサンプルが残っていない | `test` | `screen_test.go::TestParseScreenSamples`（すべてのサンプルを今の形で読む）、`screen_test.go::TestParseScreenRejectsNonMatching`（2.1.322 の形を拒む） | 1-1, 1-2 |
| AC-04 | 1 つを選ぶ問いの読み取り | `test` | `screen_test.go::TestParseScreenSamples`、`screen_test.go::TestParseScreenOptionDescriptions` | 1-2 |
| AC-05 | 中継しない問いの読み取り | `test` | `screen_test.go::TestParseScreenSamples`、`relay_test.go::TestNoCheckValueForUnrelayable` | 1-2 |
| AC-06 | マージの質問の読み取り | `test` | `screen_test.go::TestParseScreenSamples` | 1-2 |
| AC-07 | 折り返した問いの文 | `test` | `screen_test.go::TestParseScreenSamples`、`screen_test.go::TestQuestionShapesNotSampled` | 1-2 |
| AC-08 | 折り返した選択肢と説明のない選択肢 | `test` | `screen_test.go::TestParseScreenSamples`、`screen_test.go::TestParseScreenOptionDescriptions` | 1-2 |
| AC-09 | サンプルにない形を拒む | `test` | `screen_test.go::TestParseScreenRejectsNonMatching`、`screen_test.go::TestQuestionShapesNotSampled`、`screen_test.go::TestClaudeCursorOnFreeText` | 1-2 |
| AC-10 | サンプルと期待する読み取りの差分の範囲 | `test`, `diff` | `screen_test.go::TestParseScreenSamples`。差分の範囲は `docs/tasks/0173_claude_question_screen/_checks/screen_samples_diff.sh` で確かめ、出力と 2 つのコミット ID を下の「AC-10 の `diff` 検証の結果」に残す | 1-2, 1-5 |
| AC-11 | 番号のキーの送信と、送らない場合 | `test` | `relay_test.go::TestRelaySendsChosenOption`、`relay_test.go::TestRelayRefusesOption`、`relay_test.go::TestRelayRefusesTabbedQuestion` | 1-2 |
| AC-12 | 本物の問いへの中継 | `test`, `manual` | 選んだ選択肢が答えになった証拠は下の記録に残し、PR のレビューで読む。`transcript_test.go::TestAnswerIsHumanInput`（中継した答えのサンプルの場合）は、答えの行の形だけを確かめる | 1-4 |
| AC-13 | 中継した答えの行のサンプルと読み取り | `test` | `transcript_test.go::TestAnswerIsHumanInput` | 1-4 |
| AC-14 | プロトコル番号が `origin/main` の値 + 1 | `static` | マージのときの `mergepr` の確認 | 1-3 |
| AC-15 | 定義とガイドの番号が等しい | `test` | `cmd/chief/docs_test.go::TestDocumentedProtocolMatches`、`cmd/chief/docs_test.go::TestGuideProtocolMatchesTool` | 1-3 |
| AC-16 | ガイドの版の記載 | `manual` | 文書の文章だけを定める基準なので、PR のレビューで、サンプルの README に書いた版と比べて読む | 1-3 |

**一時スクリプトの記録:**

| 項目 | 内容 |
|---|---|
| スクリプト | `docs/tasks/0173_claude_question_screen/_checks/screen_samples_diff.sh`（シェル）。`origin/main` との merge-base と PR のコミットを比べ、AC-10 の差分の範囲を確かめる |
| 確認「サンプルのファイル」 | `internal/chief/testdata/screens/` の差分が、`02_architecture.md` §3.6 の表の置き換えと追加だけである |
| 確認「期待する読み取り」 | `internal/chief/screen_test.go` の期待する読み取りの表と、表が参照する共通の値の差分が、`02_architecture.md` §3.6 のサンプルの項目と、その項目だけが使う値に限られる。`gofmt` の桁ぞろえによる空白の違いは除く |
| 実行の予定 | PR を開く前に 1 回、`/runplan` を実行するエージェントが行う |
| 壊し確認の記録 | `3c6f4340495f8fd6dead59040579374e5f67efd5` の内容で確かめた。比べるコミットは、壊した作業ツリーから `git stash create` で作り、引数で渡した。サンプルのファイル: `opencode-merge-question.ansi` に行を足すと失敗（終了コード 1）、`claude-permission.ansi` を消すと失敗（1）。期待する読み取り: `opencode-question-tabs-review.ansi` の期待する問いの文を変えると失敗（1）、共通の値 `mergeLabels` を変えると失敗（1） |
| 実行の記録 | PR を開く前: `38180b8bea20f0bfa35af4d764ddd33e0c293c30` の内容で成功（テストの表を変えたので走らせ直した。スクリプトは変えていない）。出力と 2 つのコミット ID は下の「AC-10 の `diff` 検証の結果」にある |

**AC-10 の `diff` 検証の結果:**

```text
merge-base: c9a95f8cfcd7f3f5674466e60cfd18372380b67a
compared commit: 38180b8bea20f0bfa35af4d764ddd33e0c293c30
OK: sample files
OK: expected readings
```

**実地の確認の記録:** ステップ 1-4 で埋めた。PR を開いた後に `main` を取り込み、中継のコードが `internal/chief/relay_core.go` へ移ったので、`02_architecture.md` §7.2 に従って取り込み後のコミットでやり直した。下の記録はやり直した回（2026-12-24 23:09〜23:14 JST）のものである。採取用の pane は `issue-1375` の workspace、`/chief once` の pane は `issue-1477` の workspace に置いた。chief は自分の workspace の pane へキーを送らず、読めない画面の pane がある workspace の問いは選択肢に出さないためである。

| 項目 | 記録 |
|---|---|
| 実施日 | 2026-12-24（JST） |
| chief を入れたコミット | `2df8f9ca0`（利用者が `make install-chief` を実行） |
| Claude Code と Herdr の版 | Claude Code 2.1.358、Herdr 0.9.1 |
| 初めの選択の位置と、選んだ選択肢 | 初めの位置は `1. Apple`（中継の前に読んだ画面の `❯`）、選んだのはカーソルのない `2. Banana` |
| 中継の前に画面を読んだ時点の、選択肢の描かれ方（薄い色か普通の色か） | 薄い色（すべての選択肢が `ESC[38;5;8m`） |
| chief が示した結果 | `sent`。入力は `2. Banana`、`detail` は `the key of the option was pressed and the agent left the question; an answer given in the pane at the same moment would look the same` |
| transcript の答え | `"Which fruit do you prefer?"="Banana"`、`annotations` は空。中継の後の pane の画面も `→ Banana` を示した。この答えの行（2.1.358）の `toolUseResult` のメンバーは `answers`・`annotations`・`questions` の 3 つで、サンプルと同じである。問いの呼び出しと答えの 2 行をサンプルと置き換えた一時コピーでも `TestAnswerIsHumanInput` が通り、chief は人の入力を含まない行と読んだ。そのため、サンプル `transcript/claude-answer-relayed.jsonl` は、取り込み前に 2.1.357 で採ったものを使い続ける |

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-16 がすべて確かめられている。実地の確認の後に `02_architecture.md` §7.2 のコードが変わったときは、確認をやり直してある。
-   `make test`、`make lint`、`make deadcode` が通る。

## 9. 次のステップ (Next Steps)

1.  3 つの文書の PR をレビューし、`/runpr` で承認してマージする。
2.  人が、このリポジトリの使い捨ての worktree を作り、それを開いた採取用の workspace を用意する。Claude Code の pane は、その worktree の最上位で 1 つだけ起動する。chief が中継できるのは、このリポジトリの worktree を開いていて、同じ worktree を開く workspace がほかにない workspace だけだからである。
3.  別の worktree と workspace で `/runplan 0173` を実行する。
4.  実装の PR のマージの後、人が `main` を更新し、`make install-chief` で chief を入れ直す。
5.  #1396 の PR-6 を再開する。

## 変更履歴

- 2026-12-23 承認（isseis、#1481）
