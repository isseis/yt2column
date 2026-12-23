# 実装計画書：/relayreview の受け渡しの識別子を短くする

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-24 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md)（以下「設計書」）に従い、受け渡しの識別子を 762 文字から 38 文字にする。基準値は git のディレクトリの「基準値の記録」に移し、要約値を確かめてから使う。用語は要件の 6 章に従い、「識別子」とだけ書くときは受け渡しの識別子を指す。

**実装原則:**

-   変えるのは、設計書 3.6 と 3.7 の表の箇所、7 章のテスト、本計画書の記録だけである。設計書と違う形が必要になったら、実装を止めて人に相談する。
-   契約、プロトコル番号、`--protocol` を書く文書は、同じ PR で変える（設計書 8 章）。
-   テストを書いた後、対象を壊してテストが失敗することを確かめ、結果をコミットメッセージに書く。
-   エージェントは `fixprguard` をインストールもビルドもしない。動作は `make test` で確かめる。

### 1.1. 既存コード調査結果

`origin/main`（`6cd4aaa76`）で確かめた。設計書が引用する `f138cd442` から、`internal/fixprguard`・`cmd/fixprguard`・`internal/gitstate` に変更はない。

**変えるコード:**

-   **識別子から基準値などを取り出す箇所:** `Baseline()`・`PromptDigest()`・`extra()` を呼ぶのは、`internal/fixprguard/` の `relay_take.go`（`RelayTake`・`relayGuard`・`relayPromptValues`）、`relay_finish.go`（`RelayChanges`・`RelayFinish`・`checkRelayResultRequest`・`relayJudge`）、`relay_record.go`（`RelayRecord`）、`relay_section.go`（`RelayPush`・`RelaySection`）と、`cmd/fixprguard/relay.go` の `withBaseline` である。
-   **エラーに基準値を添える箇所:** `cmd/fixprguard/relay.go` の `withBaseline` を 6 つのサブコマンドが呼び、`cmd/fixprguard/main.go:587` の `stopOutput` が `relayStop` から取り出す。
-   **`requireKind`:** 消すのは `relay_take.go:166` と `relay_finish.go:216` の 2 か所である。`worktree.go` の 4 か所がほかの種類に使うので、メソッドは残す。
-   **識別子に基準値があると述べるコメント:** `gitstate.go`（基準値の版の定数と `baselineRelay`）、`errors.go`（`ErrTokenStale`・`ErrPromptChanged`）、`relay_prompt.go`・`relay_take.go`・`relay_finish.go`・`relay_record.go`・`relay_section.go` の契約、`cmd/fixprguard/main.go` の `stopReport.Baseline` とパッケージのコメント。

**そのまま使うコード:** 設計書 2.2 の表の部品。`checkOpenPrompts` と `removeRelayRecords` も変えない（設計書 3.2.1）。

**テスト:**

-   **直すもの:** 設計書 7.4 の表のテストは、どれも名前のとおりにある。構築の表は `internal/fixprguard/construction_test.go` の `restrictedConstructors`・`zeroLiteralAllowed`・`restrictedFields`・`restrictedFieldOwners` と、検査そのものを試す入力（`relay_token_*`）である。
-   **補助:** `internal/fixprguard/` の `newRelayTakeIn`・`newRelayFixIn`・`newRelayFixedIn`・`newRelayRecorded`・`relayWritten`・`promptRecords`、`cmd/fixprguard/relay_test.go` の `relayRun` で、6 つのサブコマンドをどの段階からでも走らせられる。新しい補助のファイルは必要ない。
-   **変更前から通っていて、期待を変えずに残すもの:** `TestRelayTakeStateFirst`、`TestRelayTakeStops`、`TestRelayFinishAfterCommitIsStateChanged`、`TestRelayFinishStateChangedDuringMake`、`TestRelayRecordAfterCommitIsStateChanged`、`TestRelayPushChecks`、`TestRelaySectionExpectHead`、`TestRelayGitStateStop`。比べ方が変わっていないこと（AC-08）の確かめになる。
-   **乱数の差し替え:** プロンプトの識別子は `Worktree.rand` から作る（`relay_prompt.go:165`）。パッケージの中のテストは、これを差し替えて、記録の名前を先に決められる（前例は `worktree_flow_test.go:612`）。

**文書:** `fixprguard` の `--protocol` か出力例の `"protocol":` を書くのは、`.claude/commands/` の `fixpr.md`・`runpr.md`・`relayreview.md`・`_lib/pr-review-request.md` と、`docs/dev/guides/fixprguard_guide.md` である。`cmd/fixprguard/docs_test.go` の `TestDocumentedProtocolMatches` が照合する。

**外部の前提:** ファイルの名前を空のディレクトリの名前に変えると失敗し、空のディレクトリの `os.Remove` は成功し、空でないディレクトリの `os.Remove` は失敗する。macOS で Go の小さなプログラムを走らせて確かめた。Linux では CI のテストが確かめる。

**具体的な型の作り方:** `RelayToken` と `relayBaselineRecord` は別のパッケージに移さず、`construction_test.go` の表で作れる場所を固定する（設計書 3.3）。表には、作る関数の外でのリテラル、フィールドの書き込み、フィールドの読み取りのそれぞれを試す入力を置く。

### 1.2. 計画の際に決めたこと（2026-12-24）

-   **PR の分け方:** 1 つのフェーズ、1 本の PR にする。識別子、記録、6 つのサブコマンドは型でつながっており、番号と文書も同じ PR に入れる必要があるためである。内部の型を先に整える 2 本の案は、レビューとマージが 1 回増え、すぐ消す一時的なコードが入るので採らなかった。人が推奨のとおり選んだ。ADR: なし（PR の分け方はこのタスクの中で閉じる）。

### 1.3. 申し送りの扱い

-   **I-01（基準値の記録だけを書けない状況の作り方）:** 候補案を採る。基準値の記録の名前には空のディレクトリを、`-begin` の記録の失敗には `-stop` の名前に空でないディレクトリを置く。どちらも、`Worktree.rand` を差し替えて名前を先に決める。ステップ 1-1 のテストで行う。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 短い識別子と基準値の記録

ステップ 1-1 と 1-2 は型の変更でつながっているので、両方が終わるまでパッケージはビルドできない。1 つのコミットにまとめてよい。

#### ステップ 1-1: 識別子と基準値の記録

-   **変更対象ファイル:** `internal/fixprguard/` の `relay_baseline.go`（新規）・`relay_token.go`・`relay_prompt.go`・`gitstate.go`・`errors.go`、テストの `relay_baseline_test.go`（新規）・`relay_token_test.go`・`relay_prompt_test.go`・`construction_test.go`
-   **作業内容:**
    -   [ ] 識別子を設計書 3.1 の形に変える。版を上げる規則を識別子の版の定数のコメントに書き、基準値の版の定数のコメントから指す。
    -   [ ] `relay_baseline.go` に、記録の型、書き込み、確かめ、`withRelayBaseline`、`RelayBaselineError` を設計書 3.2・3.3・6 章のとおりに作る。
    -   [ ] `ErrRecordChanged` と `StopRecordChanged` を加え、`StopKinds` と種類の判定に入れる。診断の語とエラーの置き換えは設計書 4.1・4.2 に従う。
    -   [ ] `relay-prompt` の書く順と後始末を設計書 3.5 に合わせる。
    -   [ ] 使われなくなる `relayBaselineVersionPrefix` と、識別子の 3 つのメソッドを消し、1.1 に挙げたコメントのうちこのステップのファイルのものを直す。
    -   [ ] 設計書 7.1 のテストを書く。識別子は `TestRelayTokenRoundTrip`・`TestRelayTokenMalformed` を直し、記録の確かめは `TestOpenRelayBaseline` を足す。変更前の形の識別子は、テストの中で組み立てる。
    -   [ ] `construction_test.go` の表と、検査を試す入力を、2 つの型に合わせる。
    -   [ ] `TestRelayPromptWrites` で、記録の中身、モード、識別子の要約値を確かめる。要約値はテストの中で計算する。
    -   [ ] `TestRelayPromptRemovesPromptOnStop` を、1.3 の方法で、2 つの記録のそれぞれを書けない場合に分ける。前からあった空のディレクトリが残ること、一時ファイルが残らないことも確かめる。
    -   [ ] `TestRelayPromptOpenWindow` に、1 つ目の基準値の記録が変わらないこと、両方の識別子で `relay-take` が通ること（AC-04）、基準値の記録だけが残ったプロンプトが数えられないこと（AC-13）を足す。
-   **完了条件:** ステップ 1-2 の後に `go test -tags test ./internal/fixprguard` が通る。

#### ステップ 1-2: 6 つのサブコマンドと出力

-   **変更対象ファイル:** `internal/fixprguard/` の `relay_take.go`・`relay_finish.go`・`relay_record.go`・`relay_section.go`、`cmd/fixprguard/relay.go`・`cmd/fixprguard/main.go`、テストの `internal/fixprguard/relay_baseline_test.go`・`internal/fixprguard/relay_section_test.go`、`cmd/fixprguard/relay_test.go`・`cmd/fixprguard/test_helpers.go`
-   **作業内容:**
    -   [ ] 6 つのサブコマンドの残りの処理を `withRelayBaseline` に通す。位置は設計書 3.4 の表に従う。
    -   [ ] 基準値を使う関数の引数を `relayBaselineRecord` に変え、2 か所の `requireKind` の呼び出しを消す（設計書 3.3）。
    -   [ ] `cmd/fixprguard` の `relayStop` と `withBaseline` を消し、`stopOutput` が `RelayBaselineError` から基準値を取るようにする。
    -   [ ] 1.1 に挙げたコメントのうち、このステップのファイルのものを直す。
    -   [ ] 6 つすべてを表で走らせる `TestRelayRecordChangedStops` を足す。記録の改変・削除・差し替えのそれぞれで `ErrRecordChanged` になること、`git` と `gh` を起動しないこと、ファイルが変わらないことを確かめる。
    -   [ ] 確かめる順のテスト `TestRelayRecordCheckOrder` を足す（設計書 7.2 の「順序」。文のファイルをとる `relay-finish` と `relay-section` の両方）。古い版の識別子が記録を探さずに止まることも、6 つすべてで確かめる。
    -   [ ] `.git` の付け替えと、場所を決められない場合のテスト `TestRelayGitDirMoved` を足す（設計書 7.3）。
    -   [ ] `TestRelayPushThenSection` に、基準値の記録が残ることを足す（AC-11）。`TestRelaySectionWithoutFix` に、同じ識別子で `relay-take` からやり直せることを足す（AC-12）。
    -   [ ] `cmd/fixprguard/relay_test.go` に、`record-changed` の出力と終了コードのテスト `TestRelayRecordChangedOutput` を足す。標準エラーの 3 つの語、上限を超えた記録の `unreadable`、中身とパスが出ないことを含む。
    -   [ ] `TestRelayStateChangedBaseline` を、6 つのサブコマンドすべてと、`relay-finish`・`relay-record` のコミットの後の停止に広げる。場所を決められない停止が `baseline` を持たないことも確かめる。今の期待は変えない。
    -   [ ] `relayStopSituations` に `record-changed` の状況を足し、`validRelayToken` を新しい形に直す。
    -   [ ] ステップ 1-1 と 1-2 のテストの壊し確認を行い、結果をコミットメッセージに書く。
-   **完了条件:** `go test -tags test ./internal/fixprguard ./cmd/fixprguard` が、文書を読むテストを除いて通る。`TestGuideCoversStopKindsAndScope` は、ステップ 1-3 でガイドを直すまで失敗する。

#### ステップ 1-3: プロトコル番号と文書

書く内容は要件の AC-14〜AC-20、直す場所は設計書 3.7 の表に従う。ここには作業の単位だけを書く。

-   **変更対象ファイル:** `internal/fixprguard/types.go`、`cmd/fixprguard/docs_test.go`、設計書 3.7 の表の文書
-   **作業内容:**
    -   [ ] `git fetch origin main` の後、`Protocol` を `origin/main` の値 + 1 にし、1.1 の「文書」に挙げた 5 つの文書の番号をそろえる。
    -   [ ] `.claude/commands/relayreview.md` を直す（AC-14）。
    -   [ ] `docs/dev/guides/fixprguard_guide.md` を直す（AC-15）。確かめる順を述べた文は、`relay-*` の 6 つの節をすべて読んで探す。8.1 の「プロンプトごとの記録は、`relay-section` が PR 本文を書いた後に消える」も直す。
    -   [ ] ガイドの、結果のフェーズをしないプロンプトの記録を消すコマンドを、テストから取り出せる形にし、`TestGuideRemovesPromptRecords` を足す。ガイドのコマンドを、ある worktree で走らせ、そのプロンプトの 4 つの記録が消え、別のプロンプトの記録が残ることを確かめる。
    -   [ ] `docs/dev/conventions/dev_tools.md` の Rule 2（AC-16）、`CLAUDE.md` の例外（AC-18）、`docs/translation_glossary.md` の 4 行（AC-19）、`docs/dev/conventions/package_reference.md` の `internal/fixprguard` の行を直す。
    -   [ ] ADR-0014 と ADR-0060 の「食い違い」の項目を消す（AC-20）。ほかの節は変えない。
    -   [ ] 直した文書を、実装したコードと並べて読む。終了コード、`stop` の種類、出力の項目、確かめる順、記録の名前が一致することを確かめる。
-   **完了条件:** `make doc-guard` が通る。

#### ステップ 1-4: グリーンゲートと記録

-   **変更対象ファイル:** 本計画書（記録だけ）
-   **作業内容:**
    -   [ ] `make fmt`、`make test`、`make lint`、`make deadcode` を走らせ、すべて通ることを確かめる。
    -   [ ] 消した名前（`relayStop`・`withBaseline`・`relayBaselineVersionPrefix`・`PromptDigest`）が、`internal/`・`cmd/`・`docs/dev/`・`CLAUDE.md` のコメントと文に残っていないか検索し、残っていれば直す。
    -   [ ] PR の説明に、ブランチからの入れ直しの依頼（`make install-fixprguard`）と、入れ直す前後のプロンプトの扱い（設計書 8 章の「入れ直し」）を書く。
    -   [ ] 進捗の記録をコミットする。
-   **完了条件:** 4 つのコマンドが通る。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

順序は設計書 8 章の優先順位と同じである。

-   **M1:** 短い識別子と記録で、6 つのサブコマンドが動く（ステップ 1-1・1-2）。
-   **M2:** 番号と文書がそろい、グリーンゲートが通った（ステップ 1-3・1-4）。

### 3.2 PR 構成

本タスクは 1 つのフェーズ（ステップ 1-1〜1-4）で、実装は 1 本の PR で行う。

**実装モデル要件**: high

**判定理由**: ステップ 1-1・1-2 が、レビュアーの書き換えを見つける守りの、基準値の置き場所と確かめる順を変えるセキュリティの関門で、`mkplan.md` の panel-mode の引き金に当たる。軽いモデルでは、記録を確かめる前に中の値を使う経路、6 つのうち 1 つの確かめの付け忘れ、元のエラーを含めたことによる停止の種類の取り違えを残すおそれがある

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **ユニットテスト:** 設計書 7.1〜7.3 のとおり。どれも `make test` で走る。
-   **統合テスト:** 本物の `git` を使う通しの実行（`TestRelayRunThrough`）を、短い識別子で通す。GitHub と `gh` は偽物を使う。
-   **後方互換:** 変更前の識別子は `token-stale` で止まる。`/fixpr` とマージの前のクロスチェックの基準値は変えないので、そのテストは期待を変えずに通す。

## 5. リスク管理 (Risk Management)

-   **停止の種類の取り違え:** 元のエラーを含めると、終了コードか種類が変わる（設計書 4.1）。`TestOpenRelayBaseline` と `TestRelayRecordChangedOutput` で、種類と終了コードの両方を確かめる。
-   **ほかの PR が先に番号を上げる:** マージのときに `mergepr` が止める。`origin/main` を取り込んで番号を直し、入れ直しを頼み直す。
-   **入れ直しの前に作ったプロンプト:** 取り込みの途中で入れ直すと、続けられなくなる。PR の説明で、始めた取り込みを `relay-section` まで終えてから入れ直すように頼む。
-   **日程:** ほかのタスクを待たせていないので、余裕の日数は置かない。

## 6. 実装チェックリスト (Implementation Checklist)

-   [ ] ステップ 1-1: 識別子と基準値の記録
-   [ ] ステップ 1-2: 6 つのサブコマンドと出力
-   [ ] ステップ 1-3: プロトコル番号と文書
-   [ ] ステップ 1-4: グリーンゲートと記録
-   [ ] PR を作成した
-   [ ] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

テストの場所は、断りのない限り `internal/fixprguard/` の下である。`cmd` は `cmd/fixprguard/` を指す。`manual` は、PR のレビューで文書かコメントを読む確かめである。

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 38 文字の識別子 | `test` | `relay_token_test.go::TestRelayTokenRoundTrip`、`relay_prompt_test.go::TestRelayPromptWrites`、`relay_token_test.go::TestRelayPromptID`（プロンプトの識別子の形） | 1-1 |
| AC-02 | プロンプトごとの基準値の記録 | `test` | `relay_prompt_test.go::TestRelayPromptWrites` | 1-1 |
| AC-03 | 記録を書けないときの後始末 | `test` | `relay_prompt_test.go::TestRelayPromptRemovesPromptOnStop` | 1-1 |
| AC-04 | 続けて作った 2 つのプロンプト | `test` | `relay_prompt_test.go::TestRelayPromptOpenWindow` | 1-1 |
| AC-05 | 確かめの位置と順序 | `test` | `relay_baseline_test.go::TestRelayRecordChangedStops`、`relay_baseline_test.go::TestRelayRecordCheckOrder` | 1-2 |
| AC-06 | `record-changed` の条件 | `test` | `relay_baseline_test.go::TestOpenRelayBaseline`（条件ごと）、`relay_baseline_test.go::TestRelayRecordChangedStops`（6 つすべて）、`cmd` の `relay_test.go::TestRelayRecordChangedOutput`（終了コードと上限） | 1-1, 1-2 |
| AC-07 | `record-changed` の出力と、場所を決められない場合 | `test` | `cmd` の `relay_test.go::TestRelayRecordChangedOutput`、`cmd` の `relay_test.go::TestRelayStateChangedBaseline`、`relay_baseline_test.go::TestRelayGitDirMoved` | 1-2 |
| AC-08 | 確かめた後の比べ方と出力 | `test` | 期待を変えずに残すテスト（1.1）、`cmd` の `relay_test.go::TestRelayStateChangedBaseline`、`cmd` の `relay_test.go::TestRelayRunThrough` | 1-2 |
| AC-09 | `prompt-changed` と、状態の変化の優先 | `test` | `relay_take_test.go::TestRelayTakeStops`、`relay_take_test.go::TestRelayTakeStateFirst` | 1-2 |
| AC-10 | 古い識別子、形の誤り、版を上げる規則 | `test`, `manual` | `relay_token_test.go::TestRelayTokenMalformed`、`relay_baseline_test.go::TestRelayRecordCheckOrder`、`cmd` の `relay_test.go::TestRelayUsageErrors`。規則のコメントは PR のレビューで読む | 1-1, 1-2 |
| AC-11 | `relay-section` が消す記録と残す記録 | `test` | `relay_section_test.go::TestRelayPushThenSection` | 1-2 |
| AC-12 | 同じ識別子でのやり直し | `test` | `relay_section_test.go::TestRelaySectionWithoutFix` | 1-2 |
| AC-13 | 残った基準値の記録を数えない | `test` | `relay_prompt_test.go::TestRelayPromptOpenWindow` | 1-1 |
| AC-14 | `relayreview.md` の手順 | `test`, `manual` | 呼び出しの形は `cmd` の `docs_test.go::TestDocumentedInvocationsParse`。文は PR のレビューで読む | 1-3 |
| AC-15 | ガイドの記述 | `test`, `manual` | `cmd` の `docs_test.go::TestGuideCoversStopKindsAndScope`（`record-changed`）、`cmd` の `docs_test.go::TestGuideRemovesPromptRecords`（消すコマンド）。文は PR のレビューで読む | 1-3 |
| AC-16 | `dev_tools.md` の Rule 2 | `manual` | 文書の文章だけを定める基準なので、PR のレビューで読む | 1-3 |
| AC-17 | プロトコル番号 | `static`, `test` | `main` の値 + 1 であることは、マージのときの `mergepr` の確かめ。文書との一致は `cmd` の `docs_test.go::TestDocumentedProtocolMatches` | 1-3 |
| AC-18 | `CLAUDE.md` の例外 | `manual` | AC-16 と同じ | 1-3 |
| AC-19 | 用語集の行 | `manual` | AC-16 と同じ | 1-3 |
| AC-20 | ADR の「食い違い」の項目 | `manual` | AC-16 と同じ | 1-3 |

## 8. 完了基準 (Success Criteria)

-   **機能:** AC-01〜AC-20 がすべて確かめられている。
-   **品質:** `make test`、`make lint`、`make deadcode` が通り、足したテストの壊し確認がコミットメッセージにある。
-   **セキュリティ:** 記録の改変・削除・差し替えのそれぞれで、6 つのサブコマンドが `git` を起動する前に止まることが、テストで固定されている。
-   **文書:** 設計書 3.7 の表の文書がすべて直っている。

## 9. 次のステップ (Next Steps)

1.  本計画書の PR をレビューし、`/runpr` で承認してマージする。
2.  `/runplan 0172` を実行する。
3.  実装の PR で、利用者がブランチから `make install-fixprguard` を実行する。`main` の定義でほかの PR を扱う間は、`main` から入れ直す。
4.  実装の PR のマージの後、利用者が `main` を更新して入れ直し、issue #1375 を閉じる。
