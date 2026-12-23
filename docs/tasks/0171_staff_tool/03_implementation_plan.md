# 実装計画書：staff をツールにし、staff の pane で作業を完結させる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-23 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、staff を、人がシェルの pane で起動する `chief staff runpr <PR>` と `chief staff release` に置き換える。本書は、どの順に、どのファイルで作り、何で確かめるかを決める。型、手順、値は設計を参照し、繰り返さない。

### 1.2. 実装の原則

-   **切り替えまで今の動きを変えない:** PR-1〜PR-5 は部品を足すか、今の部品を分けるだけにする。古い `/staff` と `chief` の出力は、切り替えの PR-6 がマージされるまで変わらない。例外はない。
-   **例外の文はコードと同じ PR に入れる:** `CLAUDE.md` の方針の例外は、それが対象とするコードを足す PR で直す。`package_reference.md` の行も、パッケージと同じ PR で足す（`internal/pipeline/pipeline_test.go` の `TestPackageReferenceListsPackages` が確かめている）。
-   **種類を足す PR で文も足す:** 固定文は `staff_text.go` に置き、種類の一覧のすべてに文があることをテストで確かめる。後の PR が種類を足すときは、同じ PR で文を足す。
-   **壊して確かめる:** テストごとに、守るものを壊して落ちることを確かめ、コミットのメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。以下のステップでは繰り返さない。
-   **テストを消すとき:** 消すコードと、その振る舞いだけを確かめるテストは、代わりのテストを先にコミットした後、ほかの変更を混ぜない 1 つのコミットで消す。そのコミットで `make coverage-compare BASE=<親のコミット>` を走らせ、出力をコミットのメッセージと PR の説明に書く。

### 1.3. 計画の際に決めたこと（2026-12-23）

**人に尋ねて決めたこと:**

-   **切り替えと、chief の側の撤去を別の PR にする:** 切り替え（PR-6）は、staff の新しい形、古いサブコマンドの撤去、許可の規則を持つ。chief の側から staff の pane の記録（`staff-pane.json`）に頼る処理を消す変更は、次の PR-7 に分ける。
    -   理由: 信頼の境界が変わる切り替えを、多くのファイルに及ぶ機械的な撤去と分けてレビューできる。
    -   採らなかった案: 1 つの PR にまとめる案。プロトコル番号の更新と `chief` の入れ直しは 1 回で済むが、切り替えの PR がかなり大きくなる。
    -   代わりに失うもの: PR-7 は `chief` の出力の形を変えるので、プロトコル番号がもう 1 回上がり、入れ直しも 1 回増える。
    -   ADR: なし。PR の分け方はタスクの中で閉じるためである。
-   **実際の pane での通しの確かめ（設計 7.4）は PR-7 で行う:** PR-6 をマージして `chief` を入れ直した後、PR-7 を `chief staff runpr` でマージまで進める。結果は PR-8 で本書に記録する。
    -   理由: 切り替えのマージの前には確かめられない。staff は `origin/main` の送り先の表を読み、`staff` の行が残る表を新しい `chief` は読めないためである。次の PR で行えば、不具合をタスクの中で直せる。
    -   採らなかった案: ほかのタスクの PR で行う案は、対象の PR が現れるまで最後の PR が待つ。後で行い issue に記録する案は、確かめないままタスクが終わる。
    -   ADR: なし。確かめの進め方はタスクの中で閉じるためである。

**計画の中で決めたこと（PR のレビューで確かめる）:**

-   **起動できる者の確かめは PR-6 に置く:** 新しい確かめは今の 3 つの確かめと同じ型 `staffCaller` を作り直すので、先に足すと同じ名前の型が 2 つ必要になる。信頼の境界の変更を 1 つの PR で読めるようにもなる。
-   **PR-6 では `staff-pane.json` の版を上げない:** 版の定数 `staffRecordVersion` は `staff-pane.json` の読み取りも使う（`internal/chief/staff_records.go:264`、`d047ba5c0`）。そのまま上げると、残っている `staff-pane.json` が「読めない」になり、chief がその workspace に何も送らなくなる。PR-6 では、この記録の版だけを別の定数で今の値に固定し、PR-7 で読み取りごと消す。
-   **外部の振る舞いの確かめに使うプログラムはリポジトリに入れない:** 設計 3.10 の (d) で使う、届いたシグナルを書くプログラムは、確かめのときに一時のディレクトリで作る。結果は 7 章の「外部の振る舞いの記録」に残す。1 回だけの確かめで、後から走らせる人がいないためである。
-   **利用ガイドのうち入れ替えの手順は PR-6 に入れる:** AC-57 の「入れ替える前にワークフローを終えるか解くこと」は、PR-6 のマージの時点で必要になる。ガイドの残りは、設計 8 章のとおり最後の PR-8 で直す。
-   ADR: 以上の 4 つはなし。どれもタスクの中で閉じるためである。

### 1.4. 既存コード調査結果

コミット `d047ba5c0`（作成時の `origin/main`）で読んだ。

**使い回すもの:**

| 場所 | 今あるもの | 使い方 |
|---|---|---|
| `internal/chief/send.go:277` `sendRecorder`、`:901` `poll` | 送信の記録の口と、送った後の確かめ | 中継の共有の部品がそのまま使う（ステップ 3-1） |
| `internal/chief/relay.go:66-78`・`:157-161`・`:218` | 中継できる問いの判定、pane の条件、chief の中継 | `relay_core.go` に分ける（ステップ 3-1） |
| `internal/chief/sanitize.go` `sanitizeUnits`、`textwidth.go:19` `unitWidth` | 無害化と文字の幅 | 表示の部品が使う（ステップ 4-2） |
| `internal/chief/threads.go:64` `ReadUnresolvedThreads`、`staff.go:51` `staffPRFields` | スレッドと PR の読み取り | 状況の読み取りが使う（ステップ 4-5） |
| `internal/ghci/ghci.go:294` `ReadPR` | CI の状態の読み取り | 同上。知らない値の項目を足す（ステップ 4-4） |
| `internal/cmdrunner/runner.go` `Options.ProcessGroup`・`GroupStopGrace` | 子プロセスを別のグループで動かす | staff のときだけ `Commands` が指定する（ステップ 5-1） |
| `internal/chief/staff_ancestry.go` の `psParents`・`procParents`・`ancestorsOf` | プロセスの一覧と祖先 | 変えずに使う（ステップ 5-4） |
| `internal/chief/staff.go` の `decide`・`guard`・`beforeSend`・`awaitIdle`・`send`・`awaitEnd`・`backgroundSettled`・`result` など | 手順の判定、送る前の確かめ、送信、終わりの待ち | 規則を変えずに、1 つのプロセスの繰り返しから呼ぶ（ステップ 5-6） |
| `internal/chief/staff_world_test.go`・`test_helpers.go` | 偽の Herdr・git・gh・`ps` | 新しいテストも使う。`testutil/` は作らない |

**足りないもの:** 端末の設定を扱う部品、日本語の画面の表示、staff のシグナルの扱い。端末のコードに疑似端末のテストはまだない（`ptmx`・`openpty` を含む Go のファイルはない）。

**注意すること:**

| 場所 | 内容 | 本書での扱い |
|---|---|---|
| `internal/chief/staff_doc_test.go` | 止まった理由の一覧（`staffStopNames`）を `chief_architecture.md` と `staff.md` の表と比べる | 止まった理由 2 つは PR-6 で足す（ステップ 5-6） |
| `internal/chief/herdr_test.go` `TestStaffPaneWriterRefuses` | staff の書き手の関数が `Prompt` だけであること | キーを送る関数を足す PR-6 で直す（ステップ 5-7） |
| `internal/chief/routing.go:209-210` | 表に知らない行があると、表の全体を拒む | `staff` の行と読み取りを PR-6 で一緒に消す（ステップ 5-9） |
| `internal/chief/staff_records.go:981` | `privatefile.Replace` のただ 1 つの呼び出し元。書くのは古い `staff-start` と `staff-release` だけ（`staff.go:512`・`:2125`） | PR-7 で関数ごと消す（ステップ 5-12） |
| `internal/chief/staff_records.go:517` `readAgentsForSend` | chief の送信だけが使う（`request.go:384`・`:464`、`conflict.go:737`、`fixpr_send.go:65`） | staff の送信は `staff-pane.json` を読む経路を持たない。PR-7 でこの関数から pane の確かめを外す |
| `.github/workflows/ci.yml` | CI は `ubuntu-latest` だけ | macOS の疑似端末のテストは実装する者が手元で走らせ、結果を PR の説明に書く（ステップ 2-2・5-3） |
| `Makefile:17` の golangci-lint、`make deadcode` | どちらも `test` のタグでテストのコードも読む | テストだけが使う部品を先に足しても通る見込みである。各 PR のグリーンゲートで確かめる |

**型の作り方:** 値で振る舞いを分ける型のうち、`staffCaller`・`StaffPaneWriter`・`StepSpec` などは今も `construction_test.go` の `guardedTypes` が作れる関数を限っている。別のパッケージには移さず、新しい型もこのガードに足す。このガードは、リテラル（要素の型を省いた形を含む）と項目への代入の両方を見る（`construction_test.go` の `constructionViolations`）。足すのは、新しい `staffCaller` の作り手、`staffRelayRecorder`、`stepDisplay` である。

### 1.5. 用語

用語は設計と `docs/translation_glossary.md` に合わせる。「進行」「表示」「状況の読み取り」は設計 2.2 の 3 つの部品を指す。

## 2. 実装ステップ (Implementation Steps)

フェーズは設計 8 章の優先順位の 1〜6 に対応する。

### フェーズ 1: 前提の確かめ

#### ステップ 1-1：外部の振る舞いの確かめ

-   **変えるファイル:** 本書（7 章の「外部の振る舞いの記録」）
-   [ ] PR-1 の `/runplan` の最初に、設計 3.10 の (a)〜(d) を確かめる。pane への入力と pane を閉じる操作は人が行い、実装する者は手順を示して、`herdr agent list` などの読み取りと transcript の読み取りだけを行う。
-   [ ] (c) の 2 つの送信は、作業をしていない試しの pane へ人が送る。
-   [ ] 結果（日付、Herdr と Claude Code の版、見えた値、当たったか外れたか）を記録に書く。問いの文や会話の中身は書かない。
-   [ ] 1 つでも外れたら、コードを書かずに止めて人に報告する。(a)〜(c) は設計に、(d) は要件に戻る。
-   **完了の条件:** 4 つすべてが設計の前提どおりだったことが記録にある。

### フェーズ 2: 端末のパッケージ

#### ステップ 2-1：`internal/terminal`

-   **変えるファイル:** `internal/terminal/terminal.go`・`terminal_darwin.go`・`terminal_linux.go`・`terminal_other.go`、`docs/dev/conventions/package_reference.md`
-   [ ] 設計 3.3 の型と関数を作る。`unsafe` はこのパッケージの中だけで使い、`//nolint:gosec` は、使う行ごとに理由を付けて置く。ファイルの単位では置かない。
-   [ ] macOS と Linux 以外では `ErrUnsupported` を返す。
-   [ ] `package_reference.md` に行を足す。
-   **完了の条件:** `GOOS=linux`（amd64・arm64）、`GOOS=darwin`、ほかの OS を 1 つ選んだ `go vet` が、`./internal/terminal` に対して通る。

#### ステップ 2-2：疑似端末のテスト

-   **変えるファイル:** `internal/terminal/testutil/` の疑似端末の補助、`internal/terminal/terminal_test.go`
-   [ ] 疑似端末を作る補助を、標準ライブラリだけで macOS と Linux に向けて書く。ステップ 5-3 の `internal/chief` のテストも使うので、`testutil/` に `//go:build test` を付けて置く。開いた端末は、開いた所で `t.Cleanup` に閉じる処理を登録する。
-   [ ] 次のことを確かめる: 端末でないファイルの拒否、キーを読む設定への切り替えと復元（何度呼んでも同じ）、入力がないときに戻ること、切り替えの前に届いた入力を捨てること、Ctrl-S の後も出力が止まらず、止まっていた出力が再開すること、Ctrl-D が 1 文字として届くこと、大きさと前面のグループの読み取り。
-   [ ] macOS の手元で走らせた結果を PR の説明に書く。
-   **完了の条件:** CI（Linux）と手元（macOS）でテストが通る。飛ばした（skip した）テストがない。

### PR-1 作成ポイント: external premise checks and terminal package

**対象ステップ**: 1-1 / 2-1 / 2-2

**推奨タイトル**: `feat(0171): 外部の振る舞いを確かめ、端末を扱うパッケージを足す`

**レビュー観点**: 外部の振る舞いの記録が設計 3.10 の 4 つの項目に答えていること / 端末の設定がどの終わり方でも戻せる作りになっていること / `unsafe` とリンターの抑制が最小の範囲に限られること

**実装モデル要件**: high

**判定理由**: ステップ 1-1 は実現できるかを確かめる段階で、ステップ 2-1 は前例のない端末の制御を `unsafe` で書くため。軽いモデルでは、確かめの結果を都合よく読むことや、OS ごとの構造体の違いの見落としが起きやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 中継の共有

#### ステップ 3-1：chief の中継を共有の部品に分ける

-   **変えるファイル:** `internal/chief/relay_core.go`、`relay.go`、`send.go`、`relay_test.go`、`send_test.go`
-   [ ] 設計 3.4 の `relayQuestion`・`relayKeyWriter`・`relayOutcome`・`relayResult` を `relay_core.go` に作り、判定、照合、キー入力、送った後の確かめを移す。
-   [ ] `chiefSendRecorder` に終わりの記録の文を項目として足し、中継の終わりの記録に `relaySentDetail` が今と同じく残るようにする。
-   [ ] `relay.go` には、要求の読み取り、chief の排他、chief の記録と出力への置き換えだけを残す。staff 稼働中の確かめは `holdWorkspace` に残す。
-   [ ] 共有の部品だけを呼ぶテストを足し、`relayOutcome` の 4 つの結果を確かめる。
-   **完了の条件:** 今の `TestRelay*`・`TestCheckValueChanges`・`TestNoCheckValueForUnrelayable` が、期待する値を変えずに通る。

#### ステップ 3-2：問いの上の文

-   **変えるファイル:** `internal/chief/screen_above.go`・`screen_above_test.go`、`screen_claude.go`、`screen_opencode.go`、`construction_test.go`、`CLAUDE.md`
-   [ ] 問いの枠の境目を決める処理を関数に取り出し、問いの読み取りと、設計 3.5 の `aboveText` の切り出しの両方が使う。
-   [ ] `testdata/screens/` のサンプルで、切り出す範囲、文がない場合、読めない場合を、Claude Code と OpenCode のそれぞれで確かめる。
-   [ ] `aboveText` の `lines` に触れるファイルと、`displayRows` を呼ぶファイルが設計 3.5 のとおりであることを、ソースを調べるテストで確かめる。
-   [ ] `CLAUDE.md` の画面の読み取りの例外に、問いの上の文を切り出すことと、中身で動作を選ばないことを足す。
-   **完了の条件:** 今の画面の読み取りのテストが、期待する値を変えずに通る。

### PR-2 作成ポイント: shared relay core and text above a question

**対象ステップ**: 3-1 / 3-2

**推奨タイトル**: `refactor(0171): 問いの中継を chief と staff で共有できる部品に分ける`

**レビュー観点**: chief の中継の規則、記録、出力が変わっていないこと / キーを送った後の失敗が「届いたか分からない」になること / 問いの上の文が照合値と判定に入らないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 3-1 は pane へ入力を送る処理を分ける、独立したリスクの高いステップであるため。軽いモデルでは、キーを送った後の失敗を「送らなかった」と扱い、同じ答えを送り直せる作りにしやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: 表示の部品

#### ステップ 4-1：固定文と手順の表示の宣言

-   **変えるファイル:** `internal/chief/staff_text.go`・`staff_text_test.go`、`staff_workflow.go`・`staff_workflow_test.go`、`construction_test.go`、`CLAUDE.md`
-   [ ] 設計 3.9 の `stepDisplay` の一覧をワークフローの宣言に足す。今の手順、遷移、上限、待ちの時間は変えない。
-   [ ] `staff_text.go` に、手順の名前と内容、行の状態、今ある止まった理由、起動の条件、中継しない理由の文を、種類から引く関数とともに置く。止まった理由の対処は、今の `.claude/commands/staff.md` の表を日本語にして移す。
-   [ ] 種類の一覧のすべてに空でない文があることと、宣言のすべての手順が表示の一覧にちょうど 1 回あることをテストで確かめる。
-   [ ] `CLAUDE.md` の「Go Idioms」の日本語の文字列の例外に `staff_text.go` を足す。
-   [ ] 7 章の AC-03 の差分の記録（PR-3）を書く。
-   **完了の条件:** `TestRunprWorkflow*` が期待する値を変えずに通る。

#### ステップ 4-2：画面の行を作る処理

-   **変えるファイル:** `internal/chief/staff_view.go`・`staff_view_test.go`
-   [ ] 設計 3.9 の `staffRow`・`staffProgressState`・`staffQuestion`・`staffFrontend`・`staffEnding` と、それらから画面の行を作る処理を、端末から切り離して作る。まだない種類（拒んだ理由、対処、記録の扱い）は、この PR で型と文を足す。
-   [ ] 幅、高さ、問いを示しきれないとき、読めない大きさの扱いを、設計 3.9 の「描き方」のとおりにする。
-   [ ] 80 桁の全角の行、狭い幅で省く順、高さが足りないときの問いの優先、省いた行数、問いを示しきれないときの拒否を確かめる。
-   [ ] 制御文字、双方向の制御文字、staff の問いに似せた行を含む画面を渡し、問いの上の文のすべての行の先頭に印があり、端末の制御文字が残らないことを確かめる。
-   [ ] 問いの欄にいつも示す 3 つの事柄（設計 3.9）が、中継する問いの表示にあることを確かめる。
-   **完了の条件:** 行を作る処理のテストが、端末を開かずに通る。

#### ステップ 4-3：描き直しと答えの入力

-   **変えるファイル:** `internal/chief/staff_view_input.go`・`staff_view_input_test.go`、`staff_view.go`
-   [ ] 描き直しの繰り返し（代替画面、1 秒ごと、1 回の書き込み）と、終わりの表示を作る。時計と書き込み先は渡せるようにする。
-   [ ] 設計 3.9 の「答えの入力」のとおり、キーの解釈と、答えを受け付ける条件を作る。
-   [ ] 次の入力を確かめる: 問いの前の入力、まとめて貼り付けた番号と改行、矢印キー、Ctrl-D、`1,3`、選択肢にない番号、自由に書く選択肢の番号、問いの入れ替わり、同じ問いの描き直し、答えを受け付けない間の入力。
-   **完了の条件:** 名前を書いた後に届いた Enter だけが答えになることを、書き込みと入力の順を入れ替えたテストで確かめている。

### PR-3 作成ポイント: staff display and answer input

**対象ステップ**: 4-1 / 4-2 / 4-3

**推奨タイトル**: `feat(0171): staff の進み具合と問いの表示、答えの入力の部品を足す`

**レビュー観点**: 人が選択肢の名前を見る前に答えが決まる入力の順がないこと / 信頼できない文が staff の表示に見える行を作れないこと / 固定文が次にすることを平易に示していること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-3 は、描き直しと入力の順で答えの受け付けが変わる状態の遷移を持つ、独立したリスクの高いステップであるため。軽いモデルでは、貼り付けや問いの入れ替わりで、前の入力が次の問いの答えになる順を見落としやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 4-4：`ghci` と `fixprroute` の変更

-   **変えるファイル:** `internal/ghci/ghci.go`・`ghci_test.go`、`internal/fixprroute/fixprroute.go`・`fixprroute_test.go`、`CLAUDE.md`
-   [ ] `ghci.Result` に、GitHub が定めた値にない `status` か `conclusion` があったことを示す項目を足す。値の一覧と、まだ結果がない `null` の扱いは設計 3.9 のとおりとする。
-   [ ] 今の `State` の期待値を変えずに、知らない値、定めた値のすべて、`null` を確かめる。
-   [ ] `mergepr` と `fixprguard ci-checks` の出力が変わらないことを確かめる。`ci-checks` は項目を自分の型に写している（`internal/fixprguard/ci_checks.go:66-74`）ので、新しい項目は出力に加わらない。
-   [ ] `fixprroute` の PR の URL の確かめから、所有者とリポジトリの名前を返せるようにする。受け付ける URL の形は変えない。
-   [ ] `CLAUDE.md` の `internal/ghci` の例外を、設計 3.13 のとおり広げる。
-   **完了の条件:** `internal/mergepr`・`internal/fixprguard`・`internal/decide` のテストが変更なしで通る。

#### ステップ 4-5：状況の読み取り

-   **変えるファイル:** `internal/chief/staff_monitor.go`・`staff_monitor_test.go`、`runner.go`・`runner_test.go`
-   [ ] `Commands` から、`gh` の環境と作業ディレクトリの規則を保った `cmdrunner.Runner` を得られるようにし、`ghci` に渡す。
-   [ ] 設計 3.9 の「状況の読み取り」のとおり、3 つの項目を並行して読む。結果は表示の部品だけに渡し、進行の部品が受け取る口は作らない。
-   [ ] 間隔、1 つの読み取りの上限、前の読み取りが終わるまで次を始めないこと、1 つだけ失敗したときにその項目だけ「不明」になること、止めた後に結果を渡さないことを確かめる。
-   [ ] CI の表示の 5 つの値を、`ghci` の結果のそれぞれから確かめる。
-   **完了の条件:** `make test-race` が `internal/chief` で通る。

### PR-4 作成ポイント: staff status monitor

**対象ステップ**: 4-4 / 4-5

**推奨タイトル**: `feat(0171): staff が表示する PR・スレッド・CI の状況の読み取りを足す`

**レビュー観点**: 状況の読み取りの結果が進行に届く経路がないこと / `ghci` を使うほかのツールの判定と出力が変わらないこと / 知らない CI の値が「不明」になること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-5 は並行の読み取りと打ち切りを持つ、独立したリスクの高いステップであるため。軽いモデルでは、止めた後に届いた古い結果や、遅い読み取りの重なりを見落としやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 5: 切り替え

ステップ 5-1〜5-3 は、まだどこからも使わない部品を足す。ステップ 5-4〜5-11 が切り替えで、1 つの PR にする。ステップ 5-12・5-13 は chief の側の撤去である。

#### ステップ 5-1：子プロセスのグループ

-   **変えるファイル:** `internal/chief/runner.go`・`runner_test.go`
-   [ ] staff のときだけ `ProcessGroup` と `GroupStopGrace` を指定する `Commands` を作れるようにする。ほかのサブコマンドの指定は変えない。
-   [ ] 両方の場合に実行部品へ渡る `cmdrunner.Options` を確かめる。
-   **完了の条件:** 今の `runner_test.go` が期待する値を変えずに通る。

#### ステップ 5-2：残っている作業

-   **変えるファイル:** `internal/chief/staff_work.go`・`staff_work_test.go`
-   [ ] 設計 3.6 の状態を pane ごとに持つ型と、終わりを確かめたときの更新を作る。
-   [ ] 作業の状態と、終わり方（終わった、止まった、人が止めた、ツールの失敗）を組み合わせた表で、記録を残すか解くかを確かめる。キーを送ってから 5 秒の間、ほかの pane の依頼の終わり、読めないときを含める。
-   **完了の条件:** 「終わりを確かめられない作業」が、どの更新でも解けないことを確かめている。

#### ステップ 5-3：シグナル、一時停止、後始末

-   **変えるファイル:** `internal/chief/staff_signal.go`・`staff_signal_test.go`、`staff_signal_pty_test.go`
-   [ ] 設計 3.7 の表のとおりにシグナルを扱い、一時停止の前に進行と入力の読み取りを待機させる口、一時停止していた時間を待ちの上限から除く口、後始末と最後の書き込みの上限を作る。
-   [ ] 並行の処理のパニックを受け、端末を戻して `1` で終わる処理を作る（設計 4.4）。
-   [ ] 進行の代わりの小さな部品を使い、設計 7.2 の「端末とシグナル」の筋書きを、疑似端末の上で自分を子プロセスとして動かして確かめる。待つ側には上限を置き、固定の時間だけ待つ作りにしない。
-   [ ] 子プロセスは、起動した所で `t.Cleanup` に止める処理を登録する。
-   [ ] macOS の手元で `-race` を付けて繰り返し走らせ、結果を PR の説明に書く。
-   **完了の条件:** CI（Linux）と手元（macOS）で通り、どの筋書きでも端末の設定が起動の前と等しい。

### PR-5 作成ポイント: signals, suspension, and remaining work

**対象ステップ**: 5-1 / 5-2 / 5-3

**推奨タイトル**: `feat(0171): staff のシグナルと一時停止、残っている作業の部品を足す`

**レビュー観点**: 続けて届くシグナルと一時停止の組み合わせで端末と記録が壊れないこと / 送信の途中で止めたときに作業が残っているものとされること / 疑似端末のテストが時間の揺れで落ちない作りであること

**実装モデル要件**: high

**判定理由**: ステップ 5-3 は前例のないジョブ制御の設計を含み、子プロセスと疑似端末を使う重い結合テストを持つため。軽いモデルでは、一時停止と終了のシグナルが重なる順や、背面で再開したときの扱いを落としやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 5-4：起動できる者の確かめ

-   **変えるファイル:** `internal/chief/staff_ancestry.go`・`staff_ancestry_test.go`、`records.go`（`Env`）、`construction_test.go`
-   [ ] 3 つの確かめを、設計 3.2 の 4 つの条件を見る 1 つの関数に置き換える。`staffCaller` の作り手をこの関数だけにする。
-   [ ] `Env` にツール自身のプロセス ID を足す。
-   [ ] 条件ごとに、その条件だけが成り立たない入力で拒むことを確かめる。宣言のないエージェントの子、同じグループの子、疑似端末を挟んだ子、ほかの workspace、読めない値を含める。
-   [ ] 送る直前の確かめが、1 回の読み取りの失敗でも通らないことを確かめる。
-   **完了の条件:** 消すテスト（`TestIdentifyStaffCaller`・`TestStaffNextRefusesOtherPane`・`TestCheckStaffReleaseCaller`）が見ていた拒否の条件のそれぞれに、新しいテストか、なくなる理由がある。

#### ステップ 5-5：記録の版

-   **変えるファイル:** `internal/chief/staff_records.go`・`staff_records_test.go`、`records.go`
-   [ ] 設計 3.8 の表のとおりに版を上げ、`staff-active.json` から `pgid` をなくす。`staff-pane.json` の版は別の定数で固定する（1.3）。
-   [ ] 終わった依頼、待ち、実行の終わりは両方の版を読み、終わりのない依頼と staff 稼働中の古い版は「古い版が残した記録」として返す。chief は、古い staff 稼働中を読めない記録と同じに扱う。
-   [ ] 設計 7.1 の「記録」の組み合わせを、起動、解く操作、chief の掃除（`cleanupStaffRecords`）のそれぞれで確かめる。古い版のサンプルは、今のコードが書いた形をテストの入力として置く。
-   **完了の条件:** 残っている今の版の `staff-pane.json` を、chief が切り替えの前と同じに読む。

#### ステップ 5-6：1 つのプロセスの進行

-   **変えるファイル:** `internal/chief/staff.go`・`staff_test.go`・`staff_next_test.go`・`staff_world_test.go`、`staff_workflow.go`・`staff_workflow_test.go`、`staff_text.go`
-   [ ] `RunStaff` を作り、設計 6.1 の順に、起動の条件、手順の判定、送信、終わりの待ちを、ワークフローが終わるか止まるまで繰り返す。staff の排他は、staff 稼働中を作る前から終わるまで持つ。
-   [ ] 止まった理由 2 つ（設計 4.1）と、「Harness model mapping」と送り先の pane の 2 つの対処の種類を、文とともに足す。
-   [ ] 進み具合を設計 3.9 の「行の状態」のとおりに表示の部品へ渡し、状況の読み取りを始め、止める。
-   [ ] 終わり方を設計 6.3 のとおりに扱い、残っている作業から、記録を解くか残すかを決める。
-   [ ] 呼び出しをまたいで待ちを続ける処理（`resumableStaffWait`）と `pollCaller` を消す。
-   [ ] `staff_next_test.go` の筋書きを新しい形に移す。移すときは、手順、送り先、送る入力、止まった理由の期待値を変えない。呼び出しをまたぐ再開だけを確かめるテストは移さず、消す一覧に挙げる。
-   [ ] 7 章の AC-03 の差分の記録（PR-6）を書く。
-   **完了の条件:** 移した一覧と消した一覧が PR の説明にあり、今の `TestStaffNext*`・`TestStaffStart*` のすべてがどちらかに載っている。

#### ステップ 5-7：staff の中継

-   **変えるファイル:** `internal/chief/staff_relay.go`・`staff_relay_test.go`、`staff_send.go`・`staff_send_test.go`、`herdr_test.go`、`construction_test.go`
-   [ ] `StaffPaneWriter` に、`paneinput.RelayKey` だけを受け取る関数を足す。自分の pane とほかの workspace への送信を拒むことを、`Prompt` と同じく確かめる。
-   [ ] 設計 3.4 の「staff の中継の手順」と `staffRelayRecorder` を作る。
-   [ ] 偽の表示の部品で次を確かめる: 待ちの記録が問いの表示より前に書かれること、照合の不一致、問いの消滅、届いたか分からない場合、排他の競合、2 つ以上の問い、古い番号の答え、中継しない理由の 6 つ。
-   [ ] 中継した答えの後に次の依頼を送れることを、`claude-answer-select.jsonl` の形の transcript で確かめる（AC-33）。
-   **完了の条件:** 送る入力のすべてが `paneinput.Prompt` か `paneinput.RelayKey` である。

#### ステップ 5-8：解く操作

-   **変えるファイル:** `internal/chief/staff.go`・`staff_test.go`、`staff_text.go`
-   [ ] `ReleaseStaff` を設計 6.5 の順に作る。
-   [ ] AC-19 の拒否の各場合で記録のファイルが 1 つも変わらないこと、会話を確かめる案内が書き込みの前に出ること、途中の失敗の後にもう一度の実行で解けることを確かめる。
-   **完了の条件:** 今の `TestStaffRelease`・`TestStaffReleaseEdges` の場合が、新しい形で確かめられているか、なくなる理由が PR の説明にある。

#### ステップ 5-9：入口、古い形の撤去、許可の規則

-   **変えるファイル:** `cmd/chief/staff.go`・`main.go`・`main_test.go`・`docs_test.go`、`internal/chief/routing.go`・`routing_test.go`・`output.go`、`.claude/commands/_context.md`・`staff.md`、`.claude/settings.json`、`internal/devguard/skills_docs_test.go`、`internal/chief/staff_doc_test.go`
-   [ ] `chief staff` の引数の解釈と終了コードを設計 3.1・4.3 のとおりに作り、`signalrun` の外に出す。引数の誤りでは何も読まないこと、端末でないときは Herdr も読まず状態のディレクトリも作らないこと、終了コードの 5 つの値を確かめる。
-   [ ] `staff-start`・`staff-next`・`staff-release` と、それらの出力の型を消す。
-   [ ] `staff.md` を消し、`staff_doc_test.go` と `docs_test.go` のうち `staff.md` を読むテスト（`TestStaffDefinitionNamesToolValues`・`TestStaffDefinitionInvocations`）を消す。止まった理由のすべてに対処があることは、ステップ 4-1 の固定文のテストが引き継ぐ。
-   [ ] 送り先の表の `staff` の行と、この行だけに関わる説明を消し、`routing.go` の `StaffRoute` を消す。
-   [ ] `.claude/settings.json` を AC-13 のとおりに直す。`docs_test.go` の設定のテストを、`ask` に `chief` の staff の規則がないことと、`deny` が 4 つの形（引数のある場合とない場合）に当たることを確かめる形に直す。
-   [ ] 7 章の AC-13 と AC-54 の差分の記録を書く。
-   **完了の条件:** `rg -n "staff-start|staff-next|staff-release" --glob '*.go'` に当たる行が、排他のディレクトリの名前と、消えた名前を拒むテストだけである。結果は PR のレビューで読む。

#### ステップ 5-10：結合のテスト

-   **変えるファイル:** `internal/chief/staff_integration_test.go`、`network_test.go`、`cmd/chief/main_test.go`
-   [ ] 今の 5 つの筋書きを 1 回の呼び出しの形に直す。手順、送り先、上限、送る入力の期待値は変えない。
-   [ ] マージの質問を staff の pane から答えて終わる筋書きと、人が途中で止めて `release` で解く筋書きを足す。
-   [ ] ステップ 5-3 の疑似端末の筋書きのうち、Ctrl-C と、一時停止と再開を、本物の進行の部品で 1 つずつ走らせる。
-   [ ] `TestStaffRunsOnlyReadsInTheRightPlaces` に CI の問い合わせを足す。ほかの `gh` の呼び出しは、今と同じく失敗とする。
-   **完了の条件:** `make test-race` が通る。

#### ステップ 5-11：プロトコル番号と、切り替えに伴う文書

-   **変えるファイル:** `internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`CLAUDE.md`、`AGENTS.md`、`docs/dev/chief_architecture.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/conventions/dev_tools.md`
-   [ ] プロトコル番号を `main` の値 + 1 にし、文書が渡す番号を合わせる。
-   [ ] `CLAUDE.md` の「Tool Execution Safety」の `/staff` の項を、AC-47〜AC-49 の内容の項に置き換える。コマンドの一覧と、`staff.md` に触れるほかの箇所も直す。`AGENTS.md` に、エージェントが `chief staff` を実行しないことを足す。
-   [ ] `chief_architecture.md` の、staff の契約（引数、終了コード、祖先の照合）、記録の形と名前の一覧、図を直す。`staff_doc_test.go` に残る記録のテストが読む表も合わせる。
-   [ ] `chief_guide.md` の値の表の番号と、`/staff` の起動の説明を直し、設計 8 章の「入れ替えの手順」を足す。
-   [ ] `dev_tools.md` に、`chief staff` が JSON と `--protocol` を持たないことを書く。
-   **完了の条件:** `make doc-guard` が通る。

### PR-6 作成ポイント: switch staff to the tool

**対象ステップ**: 5-4 / 5-5 / 5-6 / 5-7 / 5-8 / 5-9 / 5-10 / 5-11

**推奨タイトル**: `feat(0171): staff を chief staff のツールに切り替える`

**レビュー観点**: エージェントからの起動と解除が、確かめのどの段でも送信と記録の変更の前に止まること / 移したテストで手順と送る入力の期待値が変わっていないこと / 古い版の記録が残っていても誤って送らず、対処が示されること / 承認の範囲が AC-47 のとおりであること

**実装モデル要件**: high

**判定理由**: ステップ 5-4・5-5・5-9 は信頼の境界の確かめと記録の版を同時に入れ替える、セキュリティの関門と移行の計画に当たるため。軽いモデルでは、送る直前の確かめの抜けや、古い記録を今の記録として読む経路、移したテストの期待値を実装に合わせて緩めることが起きやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-6 の説明に、マージの前に動いているワークフローを終えるか解くことと、マージの後に人が `chief` を `main` から入れ直すことを書く。

#### ステップ 5-12：staff の pane の記録に頼る処理を消す

-   **変えるファイル:** 設計 3.12 の `fixpr.go` から `tick.go` までの 9 つのファイルのうち staff の pane に触れるものと、挙げられたテスト、`internal/chief/staff_records.go`・`staff_records_test.go`・`construction_test.go`、`internal/privatefile/privatefile.go`・`privatefile_test.go`
-   [ ] `StaffPaneCheck` と `checkStaffPane`、候補から除く処理、`staff-pane.json` の読み書きを消す。`isRecordFile` は名前を知ったままにする。
-   [ ] `staff_pane_process`、`staff_pane_only`、状況の表の 2 つの語を消す。
-   [ ] `readAgentsForSend` には staff 稼働中の確かめを残す。staff 稼働中と読めない記録で送らないことの今のテストは、期待する値を変えずに通す。
-   [ ] `privatefile.Replace` を消す。
-   [ ] 残っている `staff-pane.json`（形の壊れたものを含む）があっても、chief の送信、行、削除が、ない場合と同じになることを確かめる。
-   [ ] エージェントのいないシェルの pane が、送り先、リセットの候補、作業中のコマンドを読む pane のどれにも入らないことを確かめる（AC-53）。
-   [ ] 消すテストは 1.2 の「テストを消すとき」に従う: `TestCheckStaffPane`、`TestStaffPaneStatusBlocksSend`、`TestStaffPaneReplaced`、`TestReplace`、`TestReplaceRefusesUnsafe`、`TestReplaceDoesNotFollowALinkPutAfterTheCheck`、`TestReplaceFailureKeepsTheOldFile`。
-   **完了の条件:** `make deadcode` と `make coverage-compare` が通る。

#### ステップ 5-13：プロトコル番号と、なくなる値の文書

-   **変えるファイル:** `internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`CLAUDE.md`、`docs/dev/chief_architecture.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/security.md`、`docs/dev/conventions/package_reference.md`
-   [ ] `chief` の出力の形が変わるので、プロトコル番号を `main` の値 + 1 にし、文書が渡す番号を合わせる。
-   [ ] なくなる出力の値、状況の表の語、staff の pane の記録の記述を、`chief.md`・`chief_architecture.md`・`chief_guide.md`・`CLAUDE.md` の状況の表の例外から消す。
-   [ ] `security.md` と `package_reference.md` の `Replace` の記述を消す。
-   **完了の条件:** `make doc-guard` が通る。

### PR-7 作成ポイント: drop the staff pane record from chief

**対象ステップ**: 5-12 / 5-13

**推奨タイトル**: `refactor(0171): chief から staff の pane の記録に頼る処理を消す`

**レビュー観点**: staff 稼働中の workspace に送らない確かめがすべての送信の経路に残ること / 残った `staff-pane.json` が chief の動きに影響しないこと / カバレッジの比較が通っていること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 5-12 は chief の送信の前の確かめを消す、独立したリスクの高いステップであるため。軽いモデルでは、pane の確かめと一緒に staff 稼働中の確かめまで外しやすい。

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

自動送信を `hold` にするのは、PR-6 のマージの後に、人が `chief` を入れ直して、`chief staff` が起動の条件を確かめる所まで動くことを手で見るためである。PR-7 を開いた後は、人がこの PR を `chief staff runpr` で進める（ステップ 6-2）。

### フェーズ 6: 残りの文書と実地の確かめの記録

#### ステップ 6-1：残りの文書

-   **変えるファイル:** `docs/dev/guides/chief_guide.md`、`docs/translation_glossary.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/adr/0013-review-setup.md`
-   [ ] 利用ガイドの staff の節を、起動、答え方、止め方、解き方、止まった理由ごとの対処、残った古い記録の対処、鍵のエージェントが必要なこと、`main` を取り込んでから使うこと、`chief` を変えるマージの後に入れ直すことを書く形にする。画面の文は `staff_text.go` と、操作は実際の動きと照らす。
-   [ ] 用語集を AC-59 のとおりに直す。
-   [ ] `package_reference.md` の `internal/chief` の説明を直す。
-   [ ] ADR-0013 の `/staff` の名前を、`docs/dev/conventions/adr.md` の編集上の訂正の手順で直す。コミットのメッセージに `Editorial correction: ` の行を書く。
-   **完了の条件:** ガイドの止まった理由の表が、`staffStopNames` のすべての種類を持つ。

#### ステップ 6-2：実地の確かめの記録

-   **変えるファイル:** 本書（7 章の「実地の確かめの記録」）
-   [ ] 人が、PR-6 のマージの後に入れ直した `chief` で PR-7 を進め、次を見る: 起動、問いを示している間に Herdr が staff の pane にエージェントを宣言しないこと、マージの質問の中継、中継した答えの後も次の手順へ進むか終わること、終わった後の端末と表示、エージェントの pane から `chief staff` を呼ぶと拒まれること。
-   [ ] 途中で Ctrl-C と `chief staff release` を 1 回ずつ使い、もう一度起動して続ける。
-   [ ] `/runplan` はこの確かめを行わない。人から渡された結果を記録に書く。渡されていなければ、止めて人に尋ねる。不具合が見つかっていれば、直してからこのステップを終える。
-   **完了の条件:** 記録が上のすべての項目の結果を持つ。

### PR-8 作成ポイント: remaining docs and field check record

**対象ステップ**: 6-1 / 6-2

**推奨タイトル**: `docs(0171): staff のツールの利用ガイドと用語集を直し、実地の確かめを記録する`

**レビュー観点**: 止まった理由ごとの対処がツールの動きと合うこと / 初めて使う人がガイドだけで起動から解除まで進められること / 実地の確かめで見つかったことが記録と対処に表れていること

**実装モデル要件**: low

**判定理由**: どの条件にも当たらない。

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

自動送信を `hold` にするのは、人が実地の確かめの結果をまとめて渡す必要があるためである。

## 3. 実装の順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 終わりの条件 |
|---|---|---|
| M1 前提の確かめ | PR-1 | 外部の振る舞いの 4 つが設計のとおりで、端末のパッケージが macOS と Linux で動く |
| M2 部品がそろう | PR-2〜PR-5 | 今の `chief` と `/staff` の動きを変えずに、中継、表示、状況の読み取り、シグナルの部品がそろう |
| M3 切り替え | PR-6 | `chief staff` が動き、古い形がなくなる。人が `chief` を入れ直した |
| M4 撤去と実地の確かめ | PR-7 | chief が staff の pane の記録を読まない。PR-7 が `chief staff` でマージされた |
| M5 完了 | PR-8 | 文書がそろい、実地の確かめの結果が記録にある |

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 2-1 / 2-2 | 外部の振る舞いの確かめ、`internal/terminal` | high | auto |
| PR-2 | 3-1 / 3-2 | 中継の共有、問いの上の文 | standard+high-review | auto |
| PR-3 | 4-1 / 4-2 / 4-3 | 固定文、画面の表示、答えの入力 | standard+high-review | auto |
| PR-4 | 4-4 / 4-5 | `ghci` の知らない値、状況の読み取り | standard+high-review | auto |
| PR-5 | 5-1 / 5-2 / 5-3 | 子プロセスのグループ、残っている作業、シグナルと一時停止 | high | auto |
| PR-6 | 5-4 / 5-5 / 5-6 / 5-7 / 5-8 / 5-9 / 5-10 / 5-11 | 切り替え、古い形の撤去、許可の規則、プロトコル番号 | high | auto |
| PR-7 | 5-12 / 5-13 | chief の側の撤去、プロトコル番号 | standard+high-review | hold |
| PR-8 | 6-1 / 6-2 | 残りの文書、実地の確かめの記録 | low | hold |

PR は番号の順に進める。PR-6 のマージから人が `chief` を入れ直すまでの間、古い `chief` は送り先の表を読めず、何も送らない（設計 8 章）。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計 7.1 の項目を、部品を足すステップに置く。時計、書き込み先、外のコマンドは偽物を渡し、`herdr`・`gh`・`git fetch` を実際には呼ばない。
-   **結合テスト:** ワークフローの筋書きはステップ 5-10、端末とシグナルはステップ 2-2・5-3・5-10 に置く。
-   **セキュリティのテスト:** 設計 7.3 の項目を、ステップ 3-2・4-2・5-4・5-9・5-10 に置く。
-   **今の振る舞いを保つこと:** 中継、画面の読み取り、ワークフローの遷移のテストは、期待する値を変えずに通す。呼び出しの形が変わるために書き換えるテストも、期待する値は変えない。
-   **CI で走らない OS:** CI は Linux だけなので、疑似端末のテストを変える PR では、macOS の手元の結果を PR の説明に書く。
-   **人が確かめること:** ステップ 1-1 と 6-2。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| 外部の振る舞いが設計の前提と違う | 設計か要件に戻る | 最初に確かめ、外れたらコードを書かずに止める（ステップ 1-1） |
| 疑似端末のテストが、CI の負荷で時間切れになる | CI が不安定になる | 固定の時間を待たず、起きたことを待つ。上限は長めに取る（ステップ 5-3） |
| テストの移し替えで、守っていた条件が抜ける | 今の守りが静かに消える | 移した一覧と消した一覧を PR の説明に書き、カバレッジの比較を走らせる（1.2、ステップ 5-6） |
| PR-6 と PR-7 の間に、残った `staff-pane.json` の pane で別のエージェントが動く | chief が、プロセスの不一致としてその workspace に送らない。誤って送ることはない | 入れ替えの手順に、その場合は `staff-pane.json` を人が消してよいことを書く（ステップ 5-11）。PR-7 でなくなる |
| PR-6 か PR-7 の前に、`main` でプロトコル番号が上がる | マージの確かめで止まる | `mergepr_guide.md` の 7 章のとおり `origin/main` を取り込み、番号を合わせ直す |
| PR-7 の実地の確かめで staff に不具合が見つかる | PR-7 を staff で進められない | `chief staff release` で解き、PR-7 は `/runpr` を直接使って進める。直す変更は PR-8 より前に別の PR にする |
| 切り替えを取り消す | 新しい版の記録が残り、古い `/staff` が起動しない | 設計 8 章の「入れ替えの手順」のとおり、PR-6 を 1 つのコミットとして取り消す。PR-7 が入っていれば先に取り消す |

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 2-1 / 2-2）
- [ ] PR-2 マージ済み（対象ステップ: 3-1 / 3-2）
- [ ] PR-3 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3）
- [ ] PR-4 マージ済み（対象ステップ: 4-4 / 4-5）
- [ ] PR-5 マージ済み（対象ステップ: 5-1 / 5-2 / 5-3）
- [ ] PR-6 マージ済み（対象ステップ: 5-4 / 5-5 / 5-6 / 5-7 / 5-8 / 5-9 / 5-10 / 5-11）
- [ ] PR-6 のマージの後、人が `chief` を入れ直した
- [ ] PR-7 マージ済み（対象ステップ: 5-12 / 5-13）
- [ ] PR-7 のマージの後、人が `chief` を入れ直した
- [ ] PR-8 マージ済み（対象ステップ: 6-1 / 6-2）

## 7. 受け入れ条件の検証 (Acceptance Criteria Verification)

テストの名前は、今あるものを除いて予定の名前である。変えたときは、`/runplan` がこの表も直す。パスを省いたテストは `internal/chief/` にある。

| AC | 実装 | 検証 |
|---|---|---|
| AC-01 | 5-6 | `test`: `staff_test.go::TestRunStaffStartConditions`、`TestRunStaffStartUnreadable` |
| AC-02 | 5-6・5-10 | `test`: `staff_integration_test.go::TestStaffIntegrationFixprRunprMerge` |
| AC-03 | 4-1・5-6・5-10 | `test`: `staff_workflow_test.go` の今の `TestRunprWorkflow*`、`staff_integration_test.go` の移した筋書き。`diff`: 差分の読み取りの記録（下の AC-03） |
| AC-04 | 5-9 | `test`: `cmd/chief/main_test.go::TestStaffUsageErrors` |
| AC-05 | 5-6 | `test`: `staff_test.go::TestRunStaffEndsOnMergedOrClosed` |
| AC-06 | 4-1・5-6 | `test`: `staff_text_test.go::TestStaffTextCoversEveryKind`、`staff_test.go::TestRunStaffStopReasons` |
| AC-07 | 5-9 | `test`: `cmd/chief/main_test.go::TestStaffExitCodes` |
| AC-08・AC-09 | 5-4 | `test`: `staff_ancestry_test.go::TestCheckStaffCaller` |
| AC-10 | 2-1・5-9 | `test`: `internal/terminal/terminal_test.go::TestOpenRefusesNonTerminal`、`cmd/chief/main_test.go::TestStaffRefusesNonTerminal` |
| AC-11 | 5-4・5-9 | `test`: `staff_test.go::TestRunStaffRefusalChangesNothing` |
| AC-12 | 5-4・5-6・5-7 | `test`: `staff_test.go::TestRunStaffRechecksCallerBeforeSend`、`staff_relay_test.go::TestStaffRelayRechecksCaller` |
| AC-13 | 5-9 | `test`: `cmd/chief/docs_test.go::TestSettingsDeniesStaff`、`TestSettingsAsksBeforeRemove`。`diff`: 差分の読み取りの記録（下の AC-13） |
| AC-14・AC-15 | 5-2・5-3・5-6・5-10 | `test`: `staff_work_test.go::TestStaffRecordFate`、`staff_signal_pty_test.go::TestStaffSignals`、`staff_integration_test.go::TestStaffIntegrationInterruptThenRelease` |
| AC-16 | 5-2・5-6・5-7 | `test`: `staff_test.go::TestRunStaffInterruptedDuringSend`、`staff_relay_test.go::TestStaffRelayInterruptedDuringKey` |
| AC-16a | 4-3・5-3・5-10 | `test`: `staff_view_input_test.go::TestStaffInput`、`staff_signal_pty_test.go::TestStaffSuspend` |
| AC-17・AC-18 | 5-8 | `test`: `staff_test.go::TestReleaseStaff` |
| AC-19 | 5-8 | `test`: `staff_test.go::TestReleaseStaffRefusals` |
| AC-20 | 5-8 | `test`: `staff_test.go::TestReleaseStaffShowsUnknownSessionFirst` |
| AC-21 | 3-1・5-7 | `test`: 今の `relay_test.go::TestNoCheckValueForUnrelayable`、`staff_relay_test.go::TestStaffRelaySendsChosenOption` |
| AC-22 | 4-2 | `test`: `staff_view_test.go::TestStaffViewQuestion` |
| AC-23 | 3-2・4-2 | `test`: `screen_above_test.go::TestAboveText`、`staff_view_test.go::TestStaffViewMarksUntrustedLines` |
| AC-24 | 3-2 | `static`: `construction_test.go::TestAboveTextIsReadOnlyByTheView` |
| AC-25 | 4-3・5-7 | `test`: `staff_view_input_test.go::TestStaffInput`、`staff_relay_test.go::TestStaffRelaySendsChosenOption` |
| AC-25a | 4-2・4-3 | `test`: `staff_view_test.go::TestStaffViewQuestion`、`staff_view_input_test.go::TestStaffInputNeedsShownLabel` |
| AC-26 | 5-7 | `test`: `staff_relay_test.go::TestStaffRelayQuestionChanged` |
| AC-27 | 4-3・5-7 | `test`: `staff_view_input_test.go::TestStaffInputDiscarded`、`staff_relay_test.go::TestStaffRelayDropsOldAnswer` |
| AC-28 | 5-7 | `test`: `staff_relay_test.go::TestStaffRelayUnknownSend` |
| AC-29 | 4-2・5-7 | `test`: `staff_relay_test.go::TestStaffRelayBlockedKinds`、`staff_view_test.go::TestStaffViewBlockedQuestion` |
| AC-30 | 4-2・4-3 | `test`: `staff_view_test.go::TestStaffViewTooSmall`、`staff_view_input_test.go::TestStaffInputDiscarded` |
| AC-31 | 4-2・5-7 | `test`: `staff_relay_test.go::TestStaffRelayTwoQuestions` |
| AC-32 | 5-7 | `test`: `staff_relay_test.go::TestStaffRelayWritesWaitFirst` |
| AC-33 | 1-1・5-7 | `test`: `staff_relay_test.go::TestStaffRelayedAnswerIsNotHumanInput`。`manual`: 外部の振る舞いの記録の (b) |
| AC-34 | 5-6 | `test`: `staff_test.go::TestRunStaffQuestionTimeNotCounted` |
| AC-35 | 3-1 | `test`: 今の `relay_test.go::TestRelayBlockedByStaff` とほかの `TestRelay*` |
| AC-36〜AC-38 | 4-1・4-2・5-6 | `test`: `staff_workflow_test.go::TestStepDisplayListsEveryStep`、`staff_test.go::TestRunStaffProgress`、`staff_view_test.go::TestStaffViewRows` |
| AC-39 | 4-2・5-6 | `test`: `staff_view_test.go::TestStaffViewRows` |
| AC-40・AC-41 | 4-4・4-5 | `test`: `staff_monitor_test.go::TestStaffMonitor`、`internal/ghci/ghci_test.go::TestUnknownValues` |
| AC-42 | 4-3 | `test`: `staff_view_input_test.go::TestStaffViewRedraw` |
| AC-43 | 3-2・5-6 | `test`: `staff_test.go::TestStaffOutputsCarryNoWorkerText`（新しい形に移す）。`static`: `construction_test.go::TestAboveTextIsReadOnlyByTheView` |
| AC-44 | 4-2 | `test`: `staff_view_test.go::TestStaffViewWidths` |
| AC-45 | 4-3・5-3 | `test`: `staff_signal_pty_test.go::TestStaffSignals`（終わった後の出力） |
| AC-46 | 4-1・5-9 | `test`: `staff_text_test.go::TestStaffTextCoversEveryKind`。`static`: `staff_text_test.go::TestJapaneseLiteralsLiveInStaffText`（`internal/chief` の staff のファイルと `cmd/chief/staff.go` を調べる） |
| AC-47・AC-48 | 5-10・5-11 | `test`: `network_test.go::TestStaffRunsOnlyReadsInTheRightPlaces`。`manual`: `CLAUDE.md` の承認の文 |
| AC-49 | 5-11 | `manual`: `CLAUDE.md` と `AGENTS.md` の文を PR のレビューで読む |
| AC-50 | 5-7 | `test`: `herdr_test.go::TestStaffPaneWriterRefuses`、`construction_test.go::TestGuardedTypesAreBuiltOnlyByTheirConstructors` |
| AC-51 | 5-5・5-12 | `test`: 今の `staff_records_test.go` と `send_test.go` の staff 稼働中の場合、`staff_records_test.go::TestOldStaffActiveBlocksChief` |
| AC-52 | 5-6・5-12 | `test`: `staff_records_test.go::TestLeftoverStaffPaneIsIgnored`、`output_test.go`（出力の項目）、`table_test.go`（表の語） |
| AC-53 | 5-12 | `test`: `snapshot_test.go::TestShellPaneIsNoCandidate` |
| AC-54 | 5-9 | `test`: `cmd/chief/main_test.go::TestRemovedStaffSubcommands`、`routing_test.go::TestRoutingReadsRepositoryContext`。`diff`: 差分の読み取りの記録（下の AC-54） |
| AC-55 | 5-11・5-13 | `test`: `cmd/chief/docs_test.go::TestDocumentedProtocolMatches`。値が `main` + 1 であることは、マージの前の `mergepr prepare` の確かめ |
| AC-56 | 5-9 | `test`: `cmd/chief/main_test.go::TestStaffUsageErrors`、`TestRunUsageErrors` |
| AC-57 | 5-5・5-8・5-11・6-1 | `test`: `staff_records_test.go::TestOldStaffRecords`、`staff_test.go::TestRunStaffWithOldRecords`、`TestReleaseStaffRefusals`。`manual`: 利用ガイドの文 |
| AC-58 | 3-2・4-1・4-4・5-11・5-13・6-1 | `test`: `make doc-guard`（番号、記録の名前の一覧、設定の値）。`manual`: 文の内容 |
| AC-59 | 6-1 | `manual`: 用語集の 3 つの行 |

### 差分の記録（AC-03）

差分の読み取りの記録を使う。変わるファイルが 1 つで、差分が小さいためである。PR-3 は手順の表示を、PR-6 は止まった理由 2 つ（設計 4.1）を足す。止まった理由は手順の宣言ではないが、同じファイルにあるので記録に現れる。

PR-3:

Diff record (AC-03):

- Compared paths: `internal/chief/staff_workflow.go`

PR-6:

Diff record (AC-03):

- Compared paths: `internal/chief/staff_workflow.go`

### 差分の記録（AC-13）

PR-6 で記録する。

Diff record (AC-13):

- Compared paths: `.claude/settings.json`

### 差分の記録（AC-54）

PR-6 で記録する。

Diff record (AC-54):

- Compared paths: `.claude/commands/_context.md`

### 外部の振る舞いの記録

ステップ 1-1 で書く。

| 項目 | 日付と版 | 見えたこと | 結果 |
|---|---|---|---|
| (a) シェルの pane の問いの写し | | | |
| (b) 中継した答えの transcript の形 | | | |
| (c) 背面のグループの `herdr` | | | |
| (d) pane を閉じたときの後始末の時間 | | | |

### 実地の確かめの記録

ステップ 6-2 で書く。

## 8. 完了の条件 (Success Criteria)

-   **機能:** 7 章のすべての検証が通る。
-   **品質:** 各 PR で `make test`・`make lint`・`make deadcode` が通る。
-   **セキュリティ:** エージェントのいる pane からの起動と解除が、テストと実地の確かめの両方で拒まれる。
-   **文書:** `/staff` と、なくなったサブコマンドを今の使い方として述べる文書が残っていない。過去のタスクの文書は変えない。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、PR-1 から順に `/runplan 0171` で実装する。PR-1 の最初の確かめには、人の pane の操作が必要である。
-   PR-6 と PR-7 のマージの後は、人が `chief` を `main` から入れ直す（`make install-chief`）。
-   タスクの後は、chief への報告（#930）の作業に進める。
