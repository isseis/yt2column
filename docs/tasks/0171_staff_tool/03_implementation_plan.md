# 実装計画書：staff をツールにし、staff の pane で作業を完結させる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-23 |
| Review date | 2026-12-25 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、staff を、人がシェルの pane で起動する `chief staff runpr <PR>` と `chief staff release` に置き換える。本書は、どの順に、どのファイルで作り、何で確かめるかを決める。型、手順、値は設計を参照し、繰り返さない。

### 1.2. 実装の原則

-   **切り替えまでの動きの維持:** PR-1〜PR-7 は部品を足すか、今の部品を分けるだけにする。古い `/staff` と `chief` の出力は、切り替えの PR-8 がマージされるまで変わらない。
-   **例外の文を入れる PR:** `CLAUDE.md` の方針の例外は、それが対象とするコードを足す PR で直す。`package_reference.md` の行も、パッケージと同じ PR で足す（`internal/pipeline/pipeline_test.go` の `TestPackageReferenceListsPackages` が確かめている）。
-   **種類と固定文の同時の追加:** 固定文は `staff_text.go` に置き、種類の一覧のすべてに文があることをテストで確かめる。後の PR が止まった理由などの種類を足すときは、同じ PR でその文を足す。
-   **テストが落ちることの確認:** テストごとに、守るものを壊して落ちることを確かめ、コミットのメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。以下のステップでは繰り返さない。
-   **テストの消し方:** 代わりのテストを先にコミットする。その後、消すコードと、その振る舞いだけを確かめるテストを、1 つのコミットで消す。
    -   このコミットに混ぜてよいのは、pre-commit のガードが同時に直すことを求める文書の表だけである。
    -   そのコミットで `make coverage-compare BASE=<親のコミット>` を走らせ、出力をコミットのメッセージと PR の説明に書く。テストと一緒に消した関数は、比較では失敗にならず一覧に出る。
-   **コミットごとの確認:** pre-commit は、Go のファイルを変えるコミットごとにテストとリンターを走らせる。値を文書の表と比べるテストがあるときは、値を変えるコミットで表も直す。

### 1.3. 計画の際に決めたこと（2026-12-23）

**人に尋ねて決めたこと:**

-   **切り替えと、chief の側の撤去の分割:** 切り替え（PR-8）は、staff の新しい形、古いサブコマンドの撤去、許可の規則を持つ。chief の側から staff の pane の記録（`staff-pane.json`）に頼る処理を消す変更は、次の PR-9 に分ける。
    -   理由: 信頼の境界が変わる切り替えを、多くのファイルに及ぶ機械的な撤去と分けてレビューできる。
    -   採らなかった案: 1 つの PR にまとめる案。プロトコル番号の更新と `chief` の入れ直しは 1 回で済むが、切り替えの PR がかなり大きくなる。
    -   代わりに失うもの: PR-9 は `chief` の出力の形を変えるので、プロトコル番号がもう 1 回上がり、入れ直しも 1 回増える。
    -   ADR: なし。PR の分け方はタスクの中で閉じるためである。
-   **実際の pane での通しの確かめ（設計 7.4）の時期:** PR-9 で行う。PR-8 をマージして `chief` を入れ直した後、PR-9 を `chief staff runpr` でマージまで進める。結果は PR-10 で本書に記録する。
    -   理由: 切り替えのマージの前には確かめられない。新しい `chief` は `origin/main` の送り先の表を読むが、`staff` の行が残っている表は読めないためである。次の PR で行えば、不具合をタスクの中で直せる。
    -   採らなかった案: ほかのタスクの PR で行う案は、対象の PR が現れるまで最後の PR が待つ。後で行って issue に記録する案は、確かめないままタスクが終わる。
    -   ADR: なし。確かめの進め方はタスクの中で閉じるためである。

**計画の中で決めたこと（PR のレビューで確かめる）:**

-   **切り替え前の、新しい進行の追加:** 1 つのプロセスで進む新しい形を、切り替えより前に古い形の隣に足す。起動できる者の確かめと中継を PR-6、進行と解く操作を PR-7 で足し、PR-8 は入口の切り替え、古い形の撤去、記録の版に絞る。PR は全部で 10 になる。
    -   理由: 1 つの PR にまとめると、信頼の境界、送信の経路、進行の書き直し、記録の移行を一度に読むことになる。隣に足せば、今のテストを残したまま、写したテストの期待値が変わっていないことを見比べられる。
    -   代わりに失うもの: PR-7 から PR-8 までの間、同じ筋書きのテストが 2 組ある。
-   **テスト用の疑似端末の補助での `unsafe`:** 補助でも使う。設計 3.3 の「`unsafe` を使うのはこのパッケージだけ」は、製品とツールに入るコードについての決まりと読む。標準ライブラリだけで疑似端末を作るには、ポインターを渡す `ioctl` を呼ぶ必要があるためである。補助は `internal/terminal/testutil/` に置き、`test` のタグが付いたときだけ組み立てる。
-   **`staff-pane.json` の版の据え置き:** PR-8 では上げない。版の定数 `staffRecordVersion` は `staff-pane.json` の読み取りも使う（`internal/chief/staff_records.go:264`、`d047ba5c0`）。そのまま上げると、残っている `staff-pane.json` が「読めない」になり、chief がその workspace に何も送らなくなる。PR-8 では、この記録の版だけを別の定数で今の値に固定し、PR-9 で読み取りごと消す。
-   **外部の振る舞いの確かめに使うプログラム:** リポジトリに入れない。設計 3.10 の (d) で使う、届いたシグナルを書くプログラムは、確かめのときに一時のディレクトリで作る。結果は 7 章の「外部の振る舞いの記録」に残す。1 回だけの確かめで、後で走らせることがないためである。
-   **利用ガイドのうち PR-8 に入れる部分:** 入れ替えの手順と、起動、止め方、解き方を入れる。入れ替えの手順（AC-57）は PR-8 のマージの時点で必要になり、操作の説明は PR-9 の実地の確かめで人が使う。ガイドの残りは、設計 8 章のとおり最後の PR-10 で直す。
-   **実地の確かめで不具合が見つかったときの進め方:** 直しは計画の外の単独の PR で行い、確かめ直しは、直しのマージの後に進める別の PR で行う（ステップ 6-2、5 章）。
    -   理由: 直しの PR でも PR-10 でも確かめ直せない（ステップ 6-2）。
    -   代わりに失うもの: ほかのタスクの PR で確かめる案は、上で採らなかった案と同じく、対象の PR が現れるまで PR-10 が待つ。不具合が見つかったときに限って、これを受け入れる。
-   ADR: 以上の 6 つはなし。どれもタスクの中で閉じるためである。

**実装の際に決めたこと（2026-12-23）:**

-   **pane を閉じたときの後始末:** ステップ 1-1 の (d) が外れたので、AC-14 を「pane を閉じたときは間に合えば解く」に改めた。実装する後始末は変わらない。利用ガイドの説明（ステップ 5-12）と、実地の確かめの見方（ステップ 6-2）を合わせた。
    -   理由と採らなかった案: 要件の「実装の際に決めたこと（2026-12-23）」に書いた。
    -   ADR: [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 9 を更新した。
-   **(b) の確かめの時期:** ステップ 1-1 の (b) を、PR-6 の最初（ステップ 5-4）に移した。PR-6 は、[#1477](https://github.com/isseis/yt2column/issues/1477) の修正が `main` に入り、人が `chief` を入れ直した後に始める。
    -   理由、採らなかった案、失うもの: 設計の「実装の際に決めたこと（2026-12-23）」に書いた。
    -   ADR: なし。確かめの時期はタスクの中で閉じるためである。
-   **端末の設定と対応する Linux:** 設計 3.3 の変更（`IEXTEN` を外すこと、Linux を amd64 と arm64 に限ること）に、ステップ 2-1 を合わせた。理由は設計と要件の「実装の際に決めたこと（2026-12-23）」に書いた。
    -   ADR: なし。タスクの中で閉じるためである。

**実装の際に決めたこと（2026-12-26）:**

-   **終わり方の種類と作業の状態の組み合わせの確かめ:** ステップ 5-2 から、終わり方を扱う処理を作るステップ 5-7 に移した。
    -   理由と採らなかった案: 設計の「実装の際に決めたこと（2026-12-26）」に書いた。
    -   ADR: なし。タスクの中で閉じるためである。

### 1.4. 既存コード調査結果

コミット `d047ba5c0`（作成時の `origin/main`）で読んだ。

**使い回すもの:**

| 場所 | 今あるもの | 使い方 |
|---|---|---|
| `internal/chief/send.go:277` `sendRecorder`、`:901` `poll` | 送信の記録の口と、送った後の確かめ | 中継の共有の部品がそのまま使う（ステップ 3-2） |
| `internal/chief/relay.go:66-78`・`:157-161`・`:218` | 中継できる問いの判定、pane の条件、chief の中継 | `relay_core.go` に分ける（ステップ 3-2） |
| `internal/chief/sanitize.go` `sanitizeUnits`、`textwidth.go:19` `unitWidth` | 無害化と文字の幅 | 表示の部品が使う（ステップ 4-2） |
| `internal/chief/threads.go:64` `ReadUnresolvedThreads`、`staff.go:51` `staffPRFields` | スレッドと PR の読み取り | 状況の読み取りが使う（ステップ 4-5） |
| `internal/ghci/ghci.go:294` `ReadPR` | CI の状態の読み取り | 同上。知らない値の項目を足す（ステップ 4-4） |
| `internal/cmdrunner/runner.go` `Options.ProcessGroup`・`GroupStopGrace` | 子プロセスを別のグループで動かす | staff のときだけ `Commands` が指定する（ステップ 5-1） |
| `internal/chief/staff_ancestry.go` の `psParents`・`procParents`・`ancestorsOf` | プロセスの一覧と祖先 | 変えずに使う（ステップ 5-4） |
| `internal/chief/staff.go` の `decide`・`guard`・`beforeSend`・`awaitIdle`・`send`・`awaitEnd`・`backgroundSettled`・`result` など | 手順の判定、送る前の確かめ、送信、終わりの待ち | 手順の規則を変えずに、1 つのプロセスの繰り返しからも呼ぶ。起動できる者の確かめなど、古い形に合わせてある所は渡せるようにする（ステップ 5-7） |
| `internal/chief/staff_world_test.go`・`test_helpers.go` | 偽の Herdr・git・gh・`ps` | 新しいテストも使う。`internal/chief` に `testutil/` は作らない |

**足りないもの:** 端末の設定を扱う部品、日本語の画面の表示、staff のシグナルの扱い。端末のコードに疑似端末のテストはまだない（`ptmx`・`openpty` を含む Go のファイルはない）。

**注意すること:**

| 場所 | 内容 | 本書での扱い |
|---|---|---|
| `internal/chief/staff_doc_test.go` | 止まった理由の一覧（`staffStopNames`）を `chief_architecture.md` と `staff.md` の表と比べる | 止まった理由 2 つは PR-7 で、テストが比べる 3 つの表（`chief_architecture.md` の 5.4.37 と 6.4.3、`staff.md`）と一緒に足す（ステップ 5-7） |
| `internal/chief/herdr_test.go` `TestStaffPaneWriterRefuses` | staff の書き手の関数が `Prompt` だけであること | キーを送る関数を足す PR-6 で直す（ステップ 5-6） |
| `internal/chief/routing.go:209-210` | 表に知らない行があると、表の全体を拒む | `staff` の行と読み取りを PR-8 で一緒に消す（ステップ 5-10） |
| `internal/chief/staff_records.go:981` | `privatefile.Replace` のただ 1 つの呼び出し元。書くのは古い `staff-start` と `staff-release` だけ（`staff.go:512`・`:2125`） | PR-9 で関数ごと消す（ステップ 5-13） |
| `internal/chief/staff_records.go:517` `readAgentsForSend` | chief の送信だけが使う（`request.go:384`・`:464`、`conflict.go:737`、`fixpr_send.go:65`） | staff の送信は `staff-pane.json` を読む経路を持たない。PR-9 でこの関数から pane の確かめを外す |
| `internal/chief/test_helpers.go:260-300` | 偽の実行部品は、決まった形の `gh api graphql` だけを通す。`ghci.ReadPR` の形（`internal/ghci/ghci.go:298-307`）は通らない | CI の問い合わせだけを、全体の一致で通す（ステップ 4-5） |
| `internal/pipeline/pipeline_test.go:583` | `testutil/` の下のファイルの数を固定している | 補助を足す PR-1 で数を直す（ステップ 2-2） |
| `internal/chief/staff_records.go:505` | chief が人に `staff-release` を案内する文 | PR-8 で対処を直し、PR-9 で消す（ステップ 5-10・5-13） |
| `.github/workflows/ci.yml` | CI は `ubuntu-latest` だけ | macOS の疑似端末のテストは実装する者が手元で走らせ、結果を PR の説明に書く（ステップ 2-2・5-3） |
| `Makefile:17` の golangci-lint、`make deadcode` | どちらも `test` のタグでテストのコードも読む | テストだけが使う部品を先に足しても通る見込みである。各 PR のグリーンゲートで確かめる |

**型の作り方:** 値で振る舞いを分ける型のうち、`staffCaller`・`StaffPaneWriter`・`StepSpec` などは、値を作れる関数を、今も `construction_test.go` の `guardedTypes` で限っている。別のパッケージには移さず、新しい型もこのガードに足す。このガードは、リテラル（要素の型を省いた形を含む）と項目への代入の両方を見る（`construction_test.go` の `constructionViolations`）。足すのは、新しい `staffCaller` の作り手、`staffRelayRecorder`、`stepDisplay` である。

### 1.5. 用語

用語は設計と `docs/translation_glossary.md` に合わせる。「進行」「表示」「状況の読み取り」は設計 2.2 の 3 つの部品を指す。

## 2. 実装ステップ (Implementation Steps)

フェーズは設計 8 章の優先順位の 1〜6 に対応する。

### フェーズ 1: 前提の確かめ

#### ステップ 1-1：外部の振る舞いの確かめ

-   **変えるファイル:** 本書（7 章の「外部の振る舞いの記録」）
-   [x] PR-1 の `/runplan` の最初に、設計 3.10 の (a)、(c)、(d) を確かめる。(b) はステップ 5-4 で確かめる（1.3）。pane への入力と pane を閉じる操作は人が行い、実装する者は手順を示して、`herdr agent list` などの読み取りと transcript の読み取りだけを行う。
-   [x] (c) の 2 つの送信は、作業をしていない試しの pane へ人が送る。
-   [x] 結果（日付、Herdr と Claude Code の版、見えた値、当たったか外れたか）を記録に書く。(d) は、最初のシグナルから強制終了までの時間を測り、後始末の上限の 10 秒（設計 3.7）以上あれば当たりとする。問いの文や会話の中身は書かない。
-   [x] 1 つでも外れたら、コードを書かずに止めて人に報告する。(a) と (c) は設計に、(d) は要件に戻る。
-   **完了の条件:** (a) と (c) が設計の前提どおりだったことが記録にある。(d) は外れたので、結果と、改めた扱い（1.3）が記録にある。

### フェーズ 2: 端末のパッケージ

#### ステップ 2-1：`internal/terminal`

-   **変えるファイル:** `internal/terminal/terminal.go`・`terminal_ioctl.go`（macOS と Linux に共通）・`terminal_darwin.go`・`terminal_linux.go`・`terminal_other.go`、`docs/dev/conventions/package_reference.md`
-   [x] 設計 3.3 の型と関数を作る。`unsafe` はこのパッケージの中だけで使い、`//nolint:gosec` は、使う行ごとに理由を付けて置く。ファイルの単位では置かない。
-   [x] macOS と Linux（amd64 と arm64）以外では `ErrUnsupported` を返す。
-   [x] `package_reference.md` に `internal/terminal` の行を足す。
-   **完了の条件:** `GOOS=linux`（amd64・arm64）、`GOOS=darwin`、ほかの OS を 1 つ選んだ `go vet` が、`./internal/terminal` に対して通る。

#### ステップ 2-2：疑似端末のテスト

-   **変えるファイル:** `internal/terminal/testutil/` の疑似端末の補助（共通のファイルと、macOS と Linux のファイル）、`internal/terminal/terminal_test.go`・`terminal_darwin_test.go`、`internal/pipeline/pipeline_test.go`、`docs/dev/conventions/package_reference.md`
-   [x] 疑似端末を作る補助を、標準ライブラリだけで macOS と Linux（amd64 と arm64）に向けて書く。ステップ 5-3 の `internal/chief` のテストも使うので、`testutil/` に置き、各ファイルの先頭を `//go:build test` にする。OS はファイル名の接尾辞で分ける。
    -   開いた端末は、開いた所で `t.Cleanup` に閉じる処理を登録する。
    -   `unsafe` を使う行には、ステップ 2-1 と同じく、行ごとに理由を付けた `//nolint:gosec` を置く。
-   [x] シェルの代わりをする小さなプロセスを、同じ補助に作る。セッションのリーダーとして疑似端末を持ち、テストの対象を別のプロセスグループに置き、前面と背面を切り替える。対象がセッションのリーダーだと、`SIGTSTP` の既定の動作で止まらず、`fg` と `bg` も再現できないためである。
-   [x] `TestFakesCarryBuildTag` の数を合わせ、`package_reference.md` に `internal/terminal/testutil` の行を足す。
-   [x] 次のことを確かめる: 端末でないファイルの拒否、キーを読む設定への切り替えと復元（何度呼んでも同じ）、入力がないときに戻ること、切り替えの前に届いた入力を捨てること、Ctrl-S を打っても出力が止まらないこと、すでに止まっていた出力が再開すること、Ctrl-D が 1 文字として届くこと、大きさと前面のグループの読み取り。
-   [x] macOS の手元で走らせた結果を PR の説明に書く。
-   **完了の条件:** CI（Linux）と手元（macOS）でテストが通る。飛ばした（skip した）テストがない。`GOOS=linux`（amd64・arm64）と `GOOS=darwin` の `go vet -tags test ./internal/terminal/...` が通る。

### PR-1 作成ポイント: external premise checks and terminal package

**対象ステップ**: 1-1 / 2-1 / 2-2

**推奨タイトル**: `feat(0171): 外部の振る舞いを確かめ、端末を扱うパッケージを足す`

**レビュー観点**: 外部の振る舞いの記録が設計 3.10 の (a)、(c)、(d) に答え、(b) を確かめる時期が書かれていること / 端末の設定がどの終わり方でも戻せる作りになっていること / `unsafe` とリンターの抑制が最小の範囲に限られること

**実装モデル要件**: high

**判定理由**: ステップ 1-1 は実現できるかを確かめる段階で、ステップ 2-1 は前例のない端末の制御を `unsafe` で書くため。軽いモデルでは、確かめの結果を都合よく読むことや、OS ごとの構造体の違いの見落としが起きやすい。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1482
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 中継の共有

#### ステップ 3-1：問いの上の文

-   **変えるファイル:** `internal/chief/screen_above.go`・`screen_above_test.go`、`screen_claude.go`、`screen_opencode.go`、`construction_test.go`、`CLAUDE.md`
-   [x] 問いの枠の境目を決める処理を関数に取り出し、問いの読み取りと、設計 3.5 の `aboveText` の切り出しの両方が使う。
-   [x] `testdata/screens/` のサンプルで、切り出す範囲、文がない場合、読めない場合を、Claude Code と OpenCode のそれぞれで確かめる。
-   [x] `aboveText` の `lines` に触れるファイルと、`displayRows` を呼ぶファイルが設計 3.5 のとおりであることを、ソースを調べるテストで確かめる。
-   [x] 問いの上の文だけが違う 2 つの画面で、照合値と、中継してよいかの判定が同じになることを確かめる。
-   [x] `CLAUDE.md` の画面の読み取りの例外に、問いの上の文を切り出すことと、中身で動作を選ばないことを足す。
-   **完了の条件:** 今の画面の読み取りのテストが、期待する値を変えずに通る。

#### ステップ 3-2：chief の中継を共有の部品に分ける

-   **変えるファイル:** `internal/chief/relay_core.go`、`relay.go`、`send.go`、`relay_test.go`、`send_test.go`
-   [x] 設計 3.4 の `relayQuestion`・`relayKeyWriter`・`relayOutcome`・`relayResult` を `relay_core.go` に作り、判定、照合、キー入力、送った後の確かめを移す。
-   [x] `chiefSendRecorder` に終わりの記録の文を項目として足し、中継の終わりの記録に `relaySentDetail` が今と同じく残るようにする。
-   [x] `relay.go` には、要求の読み取り、chief の排他、chief の記録と出力への置き換えだけを残す。staff 稼働中の確かめは `holdWorkspace` に残す。
-   [x] 共有の部品だけを呼ぶテストを足し、`relayOutcome` の 4 つの結果を確かめる。
-   **完了の条件:** 今の `TestRelay*`・`TestCheckValueChanges`・`TestNoCheckValueForUnrelayable` が、期待する値を変えずに通る。

### PR-2 作成ポイント: text above a question and shared relay core

**対象ステップ**: 3-1 / 3-2

**推奨タイトル**: `feat(0171): 問いの上の文の切り出しを足し、問いの中継を共有の部品に分ける`

**レビュー観点**: chief の中継の規則、記録、出力が変わっていないこと / キーを送った後の失敗が「届いたか分からない」になること / 問いの上の文が照合値と判定に入らないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 3-2 は pane へ入力を送る処理を分ける、独立したリスクの高いステップであるため。軽いモデルでは、キーを送った後の失敗を「送らなかった」と扱い、同じ答えを送り直せる作りにしやすい。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1486
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: 表示の部品

#### ステップ 4-1：固定文と手順の表示の宣言

-   **変えるファイル:** `internal/chief/staff_text.go`・`staff_text_test.go`、`staff_workflow.go`・`staff_workflow_test.go`、`construction_test.go`、`CLAUDE.md`
-   [x] 設計 3.9 の `stepDisplay` の一覧をワークフローの宣言に足す。今の手順、遷移、上限、待ちの時間は変えない。
-   [x] `staff_text.go` に、手順の名前と内容、行の状態、今ある止まった理由、起動の条件、中継しない理由の文を、種類から引く関数とともに置く。行の状態（`staffRowState`）と中継しない理由（`relayBlockKind`）の型も、ここで作る。止まった理由の対処は、今の `.claude/commands/staff.md` の表を日本語にして移す。
-   [x] 種類の一覧のすべてに空でない文があることと、宣言のすべての手順が表示の一覧にちょうど 1 回あることをテストで確かめる。
-   [x] `internal/chief` の staff のファイルのうち、日本語の文字列を持つのが `staff_text.go` だけであることを、ソースを調べるテストで確かめる。`cmd/chief/staff.go` は、作るステップ 5-10 で対象に足す。
-   [x] `CLAUDE.md` の「Go Idioms」の日本語の文字列の例外に `staff_text.go` を足す。
-   [x] 7 章の AC-03 の差分の記録（PR-3）を書く。
-   **完了の条件:** `TestRunprWorkflow*` が期待する値を変えずに通る。

#### ステップ 4-2：画面の行を作る処理

-   **変えるファイル:** `internal/chief/staff_view.go`・`staff_view_test.go`
-   [x] 設計 3.9 の `staffRow`・`staffProgressState`・`staffQuestion`・`staffFrontend`・`staffEnding` と、それらから画面の行を作る処理を、端末から切り離して作る。まだ型のない種類（終わり方の `StaffExit`、拒んだ理由、対処、記録の扱い）は、この PR で型と文を足す。
-   [x] 幅、高さ、問いを示しきれないとき、読めない大きさの扱いを、設計 3.9 の「描き方」のとおりにする。
-   [x] 80 桁の全角の行、狭い幅で省く順、高さが足りないときの問いの優先、省いた行数、問いを示しきれないときに答えを受け付けないことを確かめる。
-   [x] 制御文字、双方向の制御文字、staff の問いに似せた行を含む画面を渡し、問いの上の文のすべての行の先頭に印があり、端末の制御文字が残らないことを確かめる。
-   [x] 問いの欄にいつも示す 3 つの事柄（設計 3.9）が、中継する問いの表示にあることを確かめる。
-   **完了の条件:** 行を作る処理のテストが、端末を開かずに通る。

#### ステップ 4-3：描き直しと答えの入力

-   **変えるファイル:** `internal/chief/staff_view_input.go`・`staff_view_input_test.go`、`staff_view.go`
-   [x] 描き直しの繰り返し（代替画面、1 秒ごと、1 回の書き込み）と、終わりの表示を作る。時計と書き込み先は渡せるようにする。
-   [x] キーの読み取りの繰り返しは、`ReadKeys` が待たずに 0 か失敗を返しても、CPU を使い続けないように間を置く。端末が切れた後と、`SIGTTIN` を無視した背面での読み取りでは、すぐに戻るためである。
-   [x] 設計 3.9 の「答えの入力」のとおり、キーの解釈と、答えを受け付ける条件を作る。
-   [x] 次の入力を確かめる: 問いの前の入力、まとめて貼り付けた番号と改行、矢印キー、Ctrl-D、`1,3`、選択肢にない番号、自由に書く選択肢の番号、問いの入れ替わり、同じ問いの描き直し、答えを受け付けない間の入力。
-   [x] 終わったとき、止まったとき、拒んだとき、失敗したときのそれぞれで、`finish` が代替画面を閉じた後に、最後の一覧、理由、対処、記録の扱いを普通の出力に残すことを確かめる。
-   **完了の条件:** 選択肢の名前を画面に書いた後に届いた Enter だけが答えを決めることを、書き込みと入力の順を入れ替えたテストで確かめている。

### PR-3 作成ポイント: staff display and answer input

**対象ステップ**: 4-1 / 4-2 / 4-3

**推奨タイトル**: `feat(0171): staff の進み具合と問いの表示、答えの入力の部品を足す`

**レビュー観点**: 人が選択肢の名前を見る前に答えが決まる入力の順がないこと / 信頼できない文が、staff 自身の表示のように見える行を作れないこと / 固定文が次にすることを平易に示していること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-3 は、描き直しと入力の順で答えの受け付けが変わる状態の遷移を持つ、独立したリスクの高いステップであるため。軽いモデルでは、貼り付けや問いの入れ替わりで、前の入力が次の問いの答えになる順を見落としやすい。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1490
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 4-4：`ghci` と `fixprroute` の変更

-   **変えるファイル:** `internal/ghci/ghci.go`・`ghci_test.go`、`internal/fixprroute/fixprroute.go`・`fixprroute_test.go`、`CLAUDE.md`
-   [x] `ghci.Result` に、GitHub が定めた値の一覧にない `status` か `conclusion` があったことを示す項目を足す。値の一覧と、まだ結果がない `null` の扱いは設計 3.9 のとおりとする。
-   [x] 今の `State` の期待値を変えずに、知らない値、定めた値のすべて、`null` を確かめる。
-   [x] `mergepr` と `fixprguard ci-checks` の出力が変わらないことを確かめる。`ci-checks` は項目を自分の型に写している（`internal/fixprguard/ci_checks.go:66-74`）ので、新しい項目は出力に加わらない。
-   [x] `fixprroute` の PR の URL の確かめから、所有者とリポジトリの名前を返せるようにする。受け付ける URL の形は変えない。
-   [x] `CLAUDE.md` の `internal/ghci` の例外を、設計 3.13 のとおり広げる。
-   **完了の条件:** `internal/mergepr`・`internal/fixprguard`・`internal/decide` のテストが変更なしで通る。

#### ステップ 4-5：状況の読み取り

-   **変えるファイル:** `internal/chief/staff_monitor.go`・`staff_monitor_test.go`、`staff_view.go`・`staff_view_test.go`、`staff_text.go`・`staff_text_test.go`、`runner.go`・`runner_test.go`、`test_helpers.go`
-   [x] `Commands` から、`gh` の環境と作業ディレクトリの規則を保った `cmdrunner.Runner` を得られるようにし、`ghci` に渡す。
-   [x] 設計 3.9 の「状況の読み取り」のとおり、3 つの項目を並行して読む。結果は表示の部品だけに渡し、進行の部品が受け取る口は作らない。設計の `staffFrontend` は進行から見た口なので、状況を受け取る関数はそこに足さず、表示の部品に置く。
-   [x] 表示の部品に、PR の状態、未解決のスレッドの数、CI の状態を示す行を足す。読めない項目は「不明」と示し、値が変わったら描き直す。
-   [x] 偽の実行部品が CI の問い合わせを通すようにする。通すのは、引数の全体が、`ghci.ReadPR` を偽の `Runner` で呼んで得た引数と一致するときだけとする。引数の先頭だけの一致では通さず、ほかの `gh api graphql` が失敗することを確かめる（今の `TestRecorderPassesOnlyTheFixedThreadsRead` と同じ形）。
-   [x] 間隔、1 つの読み取りの上限、前の読み取りが終わるまで次を始めないこと、1 つだけ失敗したときにその項目だけ「不明」になること、止めた後に結果を渡さないことを確かめる。
-   [x] CI の表示の 5 つの値を、`ghci` の結果のそれぞれから確かめる。
-   **完了の条件:** `make test-race` が `internal/chief` で通る。

### PR-4 作成ポイント: staff status monitor

**対象ステップ**: 4-4 / 4-5

**推奨タイトル**: `feat(0171): staff に PR・スレッド・CI の状況の読み取りと表示を足す`

**レビュー観点**: 状況の読み取りの結果が進行に届く経路がないこと / `ghci` を使うほかのツールの判定と出力が変わらないこと / 知らない CI の値が「不明」になること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-5 は並行の読み取りと打ち切りを持つ、独立したリスクの高いステップであるため。軽いモデルでは、止めた後に届いた古い結果や、遅い読み取りの重なりを見落としやすい。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1496
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 5: 切り替え

ステップ 5-1〜5-9 は、まだどのサブコマンドからも呼ばない部品と進行を、古い形の隣に足す。ステップ 5-10〜5-12 が切り替えで、1 つの PR にする。ステップ 5-13・5-14 は chief の側の撤去である。

#### ステップ 5-1：子プロセスのグループ

-   **変えるファイル:** `internal/chief/runner.go`・`runner_test.go`
-   [x] staff のときだけ `ProcessGroup` と `GroupStopGrace` を指定する `Commands` を作れるようにする。ほかのサブコマンドの指定は変えない。
-   [x] 両方の場合に実行部品へ渡る `cmdrunner.Options` を確かめる。`ghci` に渡す `cmdrunner.Runner`（ステップ 4-5）を通る `gh` の呼び出しも含める。
-   **完了の条件:** 今の `runner_test.go` が期待する値を変えずに通る。

#### ステップ 5-2：残っている作業

-   **変えるファイル:** `internal/chief/staff_work.go`・`staff_work_test.go`
-   [x] 設計 3.6 の状態を pane ごとに持つ型と、終わりを確かめたときの更新を作る。
-   [x] 作業の状態ごとの表で、記録を残すか解くかを確かめる。終わり方との組み合わせは、ステップ 5-7 で確かめる。キーを送ってから 5 秒がたつまでの間、ほかの pane の依頼が終わった場合、読めない場合も含める。
-   **完了の条件:** 「終わりを確かめられない作業」が、どの更新でも解けないことを確かめている。

#### ステップ 5-3：シグナル、一時停止、後始末

-   **変えるファイル:** `internal/chief/staff_signal.go`・`staff_signal_test.go`、`staff_signal_pty_test.go`、`main_test.go`、`staff_view_input.go`・`staff_view_input_test.go`（入力の読み取りを待機させて再開する口）、`internal/terminal/terminal.go`・`terminal_ioctl.go`・`terminal_darwin.go`・`terminal_linux.go`・`terminal_test.go`（端末の設定によらずに時間で戻る読み取り）、`internal/terminal/testutil/shell.go`・`pty_darwin.go`・`pty_linux.go`（`SIGSTOP` で止まったことの読み取りと、止めた出力の再開）
-   [x] 設計 3.7 の表のとおりにシグナルを扱い、一時停止の前に進行と入力の読み取りを待機させる口、一時停止していた時間を待ちの上限から除く口、後始末と最後の書き込みの上限を作る。
-   [x] 並行の処理のパニックを受け、端末を戻して `1` で終わる処理を作る（設計 4.4）。
-   [x] 進行の代わりの小さな部品を使い、設計 7.2 の「端末とシグナル」の筋書きを、疑似端末の上で自分を子プロセスとして動かして確かめる。待つ側には上限を置き、固定の時間だけ待つ作りにしない。子プロセスとしての入口は、`PATH` を空にする `main_test.go` の `TestMain` に置く。
-   [x] 子プロセスは、起動した所で `t.Cleanup` に止める処理を登録する。
-   [x] macOS の手元で `-race` を付けて繰り返し走らせ、結果を PR の説明に書く。
-   **完了の条件:** CI（Linux）と手元（macOS）で通り、どの筋書きでも端末の設定が起動の前と等しい。

### PR-5 作成ポイント: signals, suspension, and remaining work

**対象ステップ**: 5-1 / 5-2 / 5-3

**推奨タイトル**: `feat(0171): staff のシグナルと一時停止、残っている作業の部品を足す`

**レビュー観点**: 続けて届くシグナルと一時停止の組み合わせで端末と記録が壊れないこと / 送信の途中で止めたときに作業が残っていると扱われること / 疑似端末のテストが時間の揺れで落ちない作りであること

**実装モデル要件**: high

**判定理由**: ステップ 5-3 は前例のないジョブ制御の設計を含み、子プロセスと疑似端末を使う重い結合テストを持つため。軽いモデルでは、一時停止と終了のシグナルが重なる順や、背面で再開したときの扱いを落としやすい。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1501
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 5-4：起動できる者の確かめ

-   **変えるファイル:** `internal/chief/staff_ancestry.go`・`staff_ancestry_test.go`、`records.go`（`Env`）、`staff_text.go`・`staff_text_test.go`、`construction_test.go`、本書（7 章の「外部の振る舞いの記録」）
-   [x] PR-6 の `/runplan` の最初に、コードを書く前に、設計 3.10 の (b) を確かめて「外部の振る舞いの記録」に書く。#1477 の修正が `main` に入っていないか、人が `chief` を入れ直していなければ、始めずに止める。外れたら、止めて人に報告し、設計に戻る。
-   [x] 設計 3.2 の 4 つの条件を見る関数を、今の 3 つの確かめの隣に足す。`staffCaller` には workspace の項目を足し、`guardedTypes` の作り手にこの関数を加える。今の 3 つの確かめと項目は、ステップ 5-10 で消すまで変えない。
-   [x] `Env` にツール自身のプロセス ID を足す。
-   [x] 拒む種類（エージェントのいる pane、前面でないこと、worktree を開いている workspace が 1 つでないこと）と、その文を足す。
-   [x] 条件ごとに、その条件だけが成り立たない入力で拒むことを確かめる。宣言のないエージェントの子、同じグループの子、疑似端末を挟んだ子、ほかの workspace、読めない値を含める。
-   [x] 送る直前の確かめが、1 回の読み取りの失敗でも通らないことを確かめる。
-   **完了の条件:** 設計 3.10 の (b) が当たりだったことが記録にある。`staff_ancestry_test.go` の、今の 3 つの確かめに関わるテスト（`TestIdentifyStaffCaller`・`TestStaffNextRefusesOtherPane`・`TestCheckStaffReleaseCaller`・`TestAncestryUnreadable`・`TestHerdrReadRefusalMark`・`TestAncestryRefusalNames`）が見ている拒否の条件のそれぞれに、対応する新しいテストか、その条件がなくなる理由がある。対応を PR の説明に書く。

#### ステップ 5-5：送信の途中で止める口

-   **変えるファイル:** `internal/chief/send.go`・`send_test.go`、`relay_core.go`・`relay_test.go`
-   [x] 共有の送信の部品と中継の部品に、入力の前ごとに「止めるか」を尋ねる口を足す。止めるときの扱いは設計 3.7 の「一時停止で止めてよい所」と「送信の途中の Ctrl-C」のとおりとする。
    -   送信の記録を書く前なら、何も送らず、記録も書かずに戻る。呼び出し元が確かめからやり直せるように、「止められた」という結果を返す。
    -   記録を書いた後なら、動いている `herdr` の 1 回の呼び出しは最後まで続けさせ、残りの入力を送らず、終わりの記録を書かずに戻る。このときも「止められた」と分かる結果を返し、ほかの失敗の理由と混ぜない。「記録を書いた後」には、最後の入力の後、送れたことを確かめている間も含める。
-   [x] 読み取りと待ちを打ち切っても、送信の `herdr` の呼び出しは止まらないようにする。今は 1 つの `ctx` が両方に渡っている（`send.go:714`・`:790`・`:907`）ので、分ける。
-   [x] chief の送信はこの口を渡さない。渡さないときの動きが今と同じであることは、今のテストで確かめる。
-   [x] 記録の前、1 つ目の入力の途中、入力と入力の間、最後の入力の後の確かめの間、中継のキーの途中のそれぞれで止め、送った入力と記録を確かめる。
-   **完了の条件:** 今の `send_test.go`・`relay_test.go` が、期待する値を変えずに通る。

#### ステップ 5-6：staff の中継

-   **変えるファイル:** `internal/chief/staff_relay.go`・`staff_relay_test.go`、`staff_send.go`・`staff_send_test.go`、`herdr_test.go`、`construction_test.go`
-   [x] `StaffPaneWriter` に、`paneinput.RelayKey` だけを受け取る関数を足す。自分の pane とほかの workspace への送信を拒むことを、`Prompt` と同じく確かめる。
-   [x] 読んだ問いを、中継できるものと、中継しない理由（`relayBlockKind`。ステップ 4-1）に分ける処理を作る。
-   [x] 設計 3.4 の「staff の中継の手順」と `staffRelayRecorder` を作る。
-   [x] 偽の表示の部品で次を確かめる: 待ちの記録が問いの表示より前に書かれること、照合の不一致、問いの消滅、届いたか分からない場合、排他の競合、2 つ以上の問い、古い番号の答え、6 つの中継しない理由、キーを送る途中で止められた場合。
-   **完了の条件:** staff の書き手が受け取る型が、`paneinput.Prompt` と `paneinput.RelayKey` だけである。

### PR-6 作成ポイント: caller check and staff relay

**対象ステップ**: 5-4 / 5-5 / 5-6

**推奨タイトル**: `feat(0171): 起動できる者の新しい確かめと、staff の中継の部品を足す`

**レビュー観点**: 外部の振る舞いの (b) の記録があること / エージェントの子から呼ばれたときに通る組み合わせが残っていないこと / 途中で止めたときに、同じ入力をもう一度送る経路がないこと / chief の送信の動きが変わっていないこと

**実装モデル要件**: high

**判定理由**: ステップ 5-4 は信頼の境界の確かめで、セキュリティの関門に当たるため。軽いモデルでは、読めない値を通す側に倒すことや、キーが届いたか分からないときに送り直せる作りにすることが起きやすい。

**自動送信**: hold

自動送信を `hold` にするのは、[#1477](https://github.com/isseis/yt2column/issues/1477) の修正が `main` に入り、人が `chief` を入れ直してから始めるためである（ステップ 5-4）。

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1506
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 5-7：1 つのプロセスの進行

-   **変えるファイル:** `internal/chief/staff.go`・`staff_test.go`・`staff_world_test.go`、`staff_workflow.go`・`staff_workflow_test.go`、`staff_records.go`、`staff_signal.go`・`staff_signal_test.go`、`staff_text.go`・`staff_text_test.go`、`docs/dev/chief_architecture.md`、`.claude/commands/staff.md`
-   [ ] `RunStaff` を、今の `StaffStart`・`StaffNext` の隣に作る。設計 6.1 の順に、起動の条件、手順の判定、送信、終わりの待ちを、ワークフローが終わるか止まるまで繰り返す。判定と確かめの関数（1.4）は両方から呼び、規則を写さない。
-   [ ] 共有する関数のうち、古い形に合わせてある次の 5 つは、呼び出し元が渡すものに変える。古い側は今の動きを渡し、今のテストを変えずに通す。
    -   起動できる者の確かめ: `recheckCaller`（`staff.go:682`）は古い確かめ `checkStaffNextCaller` を呼び、記録の `pgid` がツールの祖先にあることを見る。新しい側はステップ 5-4 の確かめを渡し、中継を含む送る直前だけで使う。通らなければ、呼び出しの拒否ではなく、`caller_check` の停止として終わりの扱いに進む。実行の ID の確かめは、記録を書く前のすべてに残す。
    -   Herdr の連続の失敗を数える所: 今は `pollCaller`（`staff.go:714`）にもある。新しい側では、待ちの読み取りだけで数える。
    -   待った時間とその上限: 今は呼び出しごとに 0 から始まる（`staff.go:654`）。新しい側では、手順ごとの送る前の待ちの始めに、待った時間と Herdr の連続の失敗を 0 に戻す。中継から同じ待ちに戻るときは戻さない。
    -   待ちの間に問いが現れたとき: 古い側は呼び出しを終え、新しい側は中継して待ちに戻る。
    -   後始末で記録を扱う前の確かめ: 新しい側は、実行の ID だけを見る（設計 3.7）。
-   [ ] staff の排他は、staff 稼働中を作る前から、`RunStaff` が終わるまで持つ。この PR では、staff 稼働中の記録を今の版と形で書く（`pgid` にはツール自身のプロセスグループの ID を入れる）。`staff-pane.json` は書かない。
-   [ ] 止まった理由 2 つ（設計 4.1）と、対処の種類 2 つ（「Harness model mapping」の表を読めない場合と、送り先の pane を選べない場合）を、文とともに足す。シグナルの部品が、進行の示す終わり方を受け取る前に使う終わり方（`staff_signal.go` の `run`）にも、人が止めた理由を入れる。止まった理由の一覧と比べるテストが読む `chief_architecture.md` と `staff.md` の表にも、同じコミットで行を足す。
-   [ ] これまでの部品をつなぐ:
    -   子プロセスを別のグループで動かす `Commands`（ステップ 5-1）を使う。
    -   残っている作業（ステップ 5-2）を、送信と中継の前後で更新する。
    -   シグナルと一時停止（ステップ 5-3）の口を進行に渡し、送信を途中で止める口（ステップ 5-5）につなぐ。並行の処理のすべてを、パニックを受ける処理で包む。
    -   中継（ステップ 5-6）、表示（ステップ 4-2・4-3）、状況の読み取り（ステップ 4-5）を、始め、止める。
-   [ ] 終わり方を設計 6.3 のとおりに扱い、残っている作業から、記録を解くか残すかを決める。終わり方（終わった、止まった、人が止めた、ツールの失敗、パニック、staff 稼働中を作る前の停止）と作業の状態を組み合わせた表で確かめる。
-   [ ] `staff_next_test.go` と `staff_test.go` の筋書きを、`RunStaff` を呼ぶ新しいテストに写す。手順、送り先、送る入力、止まった理由の期待値は変えない。今のテストは消さずに残す。
-   [ ] 進行に加わる振る舞いを確かめる:
    -   排他を 10 秒の上限までに取れないか、記録を消せないときに、記録を残して解き方を示す。
    -   一時停止の 3 つの場合（設計 3.7）。読み取りの打ち切りを連続の失敗に数えないこと、記録の前なら確かめからやり直すこと、送信の途中なら残りを送らずに止まることを含める。
    -   staff 稼働中を作る前に止められるか失敗したときに、記録を変えず、解く操作も案内しない。
    -   前の手順の終わりの待ちが、送る前の待ちの上限より長くかかっても、次の手順の送る前の待ちが時間切れにならない。
    -   記録を書けないときに `1` で終わり、作業が残っているかどうかで、記録を残すか解くかを決める。
    -   状況の読み取りが失敗し続けても、ワークフローが進む。
    -   中継した答えの後に次の依頼を送れることを、`claude-answer-select.jsonl` の形の transcript で確かめる（AC-33）。
-   [ ] 7 章の AC-03 の差分の記録（PR-7）を書く。
-   **完了の条件:** 今の `staff_test.go` と `staff_next_test.go` のすべてのテストが期待する値を変えずに通り、それぞれについて、写した先の新しいテストか、写さない理由（呼び出しをまたぐ再開だけを確かめるなど）が PR の説明の一覧にある。

#### ステップ 5-8：解く操作

-   **変えるファイル:** `internal/chief/staff.go`・`staff_test.go`、`staff_text.go`・`staff_text_test.go`
-   [ ] `ReleaseStaff` を、今の `StaffRelease` の隣に、設計 6.5 の順に作る。
-   [ ] AC-19 の拒否の各場合で記録のファイルが 1 つも変わらないこと、会話を確かめる案内が書き込みの前に出ること、途中の失敗の後にもう一度の実行で解けることを確かめる。
-   [ ] 依頼の終わりを待つ記録がある状態で解くと、その記録のセッションと打った入力が、依頼の終わりの記録に写ることを確かめる。
-   [ ] エージェントのいる pane から呼ばれたときに、staff 稼働中があっても拒み、記録を変えず、`gh` と `git fetch` を呼ばないことを確かめる。
-   **完了の条件:** 今の `TestStaffRelease`・`TestStaffReleaseEdges`・`TestStaffReleaseRecordedPaneInAnotherWorktree` の場合についても、ステップ 5-7 と同じ一覧がある。

#### ステップ 5-9：結合のテスト

-   **変えるファイル:** `internal/chief/staff_integration_test.go`、`network_test.go`、`main_test.go`
-   [ ] 今の 5 つの筋書きのうち 4 つを、1 回の呼び出しの形でも書く。手順、送り先、上限、送る入力の期待値は変えない。`TestStaffIntegrationReleaseThenLeftoverNext` は、解いた後に、残っていた `staff-next` が呼ばれる場合がなくなるので写さず、代わりに、ツールが動いている間の `ReleaseStaff` が拒まれることを確かめる。
-   [ ] マージの質問を staff の pane から答えて終わる筋書きと、人が途中で止めて `ReleaseStaff` で解く筋書きを足す。どちらでも `staff-pane.json` が作られないことを確かめる。
-   [ ] ステップ 5-3 の疑似端末の筋書きのうち、Ctrl-C と、送信の途中の一時停止と再開を、本物の進行の部品で 1 つずつ走らせる。
-   [ ] `TestStaffRunsOnlyReadsInTheRightPlaces` に新しい入口と CI の問い合わせを足す。ほかの `gh` の呼び出しは、今と同じく失敗とする。
-   **完了の条件:** `make test-race` が通る。

### PR-7 作成ポイント: single-process staff engine

**対象ステップ**: 5-7 / 5-8 / 5-9

**推奨タイトル**: `feat(0171): 1 つのプロセスで進む staff の進行と、解く操作を足す`

**レビュー観点**: 写したテストで手順と送る入力の期待値が変わっていないこと / どの終わり方でも、作業が残っていれば記録が残ること / 古い `/staff` の動きが変わっていないこと / 判定の規則が 2 か所に分かれていないこと

**実装モデル要件**: high

**判定理由**: ステップ 5-7・5-9 は、並行の部品をつなぐ進行と、子プロセスや疑似端末を使う重い結合テストを持つため。軽いモデルでは、写したテストの期待値を実装に合わせて緩めることや、送れたか分からない依頼を送り直す経路を見落とすことが起きやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 5-10：入口、古い形の撤去、許可の規則

-   **変えるファイル:** `cmd/chief/staff.go`・`main.go`・`main_test.go`・`docs_test.go`、`internal/chief/staff.go`・`staff_ancestry.go`・`staff_send.go`・`staff_records.go`・`staff_text.go`・`routing.go`・`output.go` と各テスト、`staff_next_test.go`・`staff_integration_test.go`・`staff_doc_test.go`・`staff_world_test.go`・`construction_test.go`、`.claude/commands/_context.md`・`staff.md`、`.claude/settings.json`、`internal/devguard/skills_docs_test.go`、`docs/dev/chief_architecture.md`
-   [ ] `chief staff` の引数の解釈と終了コードを設計 3.1・4.3 のとおりに作り、`signalrun` の外に出す。入口は、ツール自身のプロセス ID を `Env` に入れる（ステップ 5-4 の項目）。
    -   引数の誤りでは何も読まないこと、端末でないときは `runpr` も `release` も Herdr を読まず状態のディレクトリも作らないこと、終了コードの 5 つの値を確かめる。
    -   使い方の誤りとツールの失敗の説明も `staff_text.go` に置き、`cmd/chief` はその関数から受け取る（設計 3.9）。`TestStaffUsageErrors` と `TestStaffExitCodes` で、標準エラー出力の説明がその文と一致することを確かめる。
    -   PR の番号の境界は、今の `TestRunUsageErrors` の `staff-start` の行と `TestRunStaffSubcommands` の 9 桁の番号の受け付けから、`TestStaffUsageErrors` に移す。
    -   `TestRunStaffSubcommands` は消す。確かめられない呼び出し元を拒んで `3` で終わる場合は、`TestStaffExitCodes` に移す。端末でないことによる拒否も `3` なので、偽の端末を渡し、拒んだ種類も確かめる。
-   [ ] `chief_architecture.md` に `chief staff` の終了コードの表を置き、`TestArchitectureValuesMatchTool` でコードの値と比べる。ほかのサブコマンドの表は 4 つの値のまま変えない。
-   [ ] `staff-start`・`staff-next`・`staff-release`、それらの出力の型、`pollCaller`、呼び出しをまたいで待ちを続ける処理、今の 3 つの確かめと `staffCaller` の使わなくなる項目を消す。消した名前は `TestRunUsageErrors` の行で拒否を確かめる。`resumableStaffWait` は残す。解く操作の `closeUnfinishedAssignments` が、終わりのない依頼のセッションと打った入力を待ちの記録から写すのに使うためである（`internal/chief/staff.go:2162`）。
-   [ ] 古い形だけを確かめるテストを消す。対象は、ステップ 5-4・5-7・5-8・5-9 の一覧で、写した先か、なくなる理由があるものである。`staff_doc_test.go` の `TestStaffNextOutputNamesDocumented` は消し、止まった理由の一覧と文書の比較は `TestStaffRecordNamesDocumented` に残す。
-   [ ] ステップ 4-1 で足した `TestJapaneseLiteralsLiveInStaffText` の対象に `cmd/chief/staff.go` を足し、このファイルに日本語の文字列を置くと失敗することを確かめる。
-   [ ] `staff.md` を消し、これを読むテスト（`TestStaffDefinitionNamesToolValues`・`TestStaffDefinitionInvocations`）を消す。止まった理由のすべてに対処があることは、ステップ 4-1 の固定文のテストが引き継ぐ。`TestDocumentedInvocationsParse` の staff の分岐も消す。
-   [ ] 送り先の表の `staff` の行と、この行だけに関わる説明を消し、`routing.go` の `StaffRoute`、`guardedTypes` の項目、`TestRoutingStaffRow` を消す。`TestRoutingChiefRowsUnchanged` は残し、ほかの行の期待値を変えない。
-   [ ] `.claude/settings.json` を AC-13 のとおりに直す。`docs_test.go` の設定のテストを、`ask` に `chief` の staff の規則がないことと、`deny` が、`chief staff` となくなる 3 つのサブコマンドの計 4 つに、引数がある場合もない場合も当たることを確かめる形に直す。
-   [ ] chief が人に示す `checkStaffPane` の文（`internal/chief/staff_records.go:505`）は、なくなる `staff-release` を案内している。対処を、残った `staff-pane.json` を人が消すことに直す。
-   [ ] 7 章の AC-13 と AC-54 の差分の記録を書く。
-   **完了の条件:** 撤去のコミットで `make coverage-compare` が通る。Go のコードで古い 3 つの名前が残る箇所が、排他のディレクトリの名前とその説明、消えた名前を拒むテスト、`deny` のテストだけであることを、PR のレビューで読む。

#### ステップ 5-11：記録の版

-   **変えるファイル:** `internal/chief/staff_records.go`・`staff_records_test.go`、`records.go`、`staff.go`・`staff_test.go`、`staff_text.go`・`staff_text_test.go`、`staff_doc_test.go`、`docs/dev/chief_architecture.md`
-   [ ] 設計 3.8 の表のとおりに版を上げ、`staff-active.json` から `pgid` をなくす。`staff-pane.json` の版は別の定数で固定する（1.3）。記録の形を比べるテストが読む `chief_architecture.md` の表も、同じコミットで直す。
-   [ ] 終わった依頼の記録、待ちの記録、実行の終わりの記録は、両方の版を読む。終わりのない依頼の記録と staff 稼働中の記録が古い版のときは、「古い版が残した記録」として返す。chief は、古い版の staff 稼働中の記録を、読めない記録と同じように扱う。
-   [ ] 設計 7.1 の「記録」の組み合わせを、起動、解く操作、chief の掃除（`cleanupStaffRecords`）のそれぞれで確かめる。古い版のサンプルは、今のコードが書いた形をテストの入力として置く。
-   [ ] ワーカーの今のセッションに、終わった古い版の依頼の記録が残っているとき、次の依頼を送れることを確かめる（AC-57）。
-   **完了の条件:** 残っている今の版の `staff-pane.json` を、chief が切り替えの前と同じに読む。

#### ステップ 5-12：プロトコル番号と、切り替えに伴う文書

-   **変えるファイル:** `internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`CLAUDE.md`、`AGENTS.md`、`docs/dev/chief_architecture.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/conventions/dev_tools.md`
-   [ ] プロトコル番号を `main` の値 + 1 にし、文書が渡す番号を合わせる。
-   [ ] `CLAUDE.md` の「Tool Execution Safety」の `/staff` の項を、AC-47〜AC-49 の内容の項に置き換える。コマンドの一覧と、`staff.md` に触れるほかの箇所も直す。`AGENTS.md` に、エージェントが `chief staff` を実行しないことを足す。
-   [ ] `chief_architecture.md` の、staff の契約（引数、祖先の照合）と図のうち、ここまでのステップで直していない箇所を直す。
-   [ ] `chief_guide.md` のうち、PR-9 の実地の確かめで人が使う部分を直す: 値の表の番号、起動、止め方（pane を閉じると記録が残ることがあるので、Ctrl-C で止めること）、解き方、`ask` と `deny` の規則、鍵のエージェント（ssh-agent など）が必要なこと、`main` を取り込んでから使うこと、設計 8 章の「入れ替えの手順」。
    -   入れ替えの手順には、PR-8 の `chief` を入れたら、古い `/staff` を動かしていた Claude Code の会話を、すべての workspace で終えることも書く。PR-9 の `chief` は `staff-pane.json` を見ないので、残った会話をワーカーと同じに数え、`/clear` や次のコマンドを送りうるためである（`internal/chief/send.go` の `targetPane`）。
-   [ ] `dev_tools.md` に、`chief staff` が JSON と `--protocol` を持たないことを書く。
-   **完了の条件:** `make doc-guard` が通る。

### PR-8 作成ポイント: switch staff to the tool

**対象ステップ**: 5-10 / 5-11 / 5-12

**推奨タイトル**: `feat(0171): staff を chief staff のツールに切り替える`

**レビュー観点**: 消したテストのすべてに、写した先か、なくなる理由があること / 古い版の記録が残っていても誤って送らず、対処が示されること / `deny` がなくなるサブコマンドも拒むこと / 承認の範囲が AC-47 のとおりであること

**実装モデル要件**: high

**判定理由**: ステップ 5-10・5-11 は、許可の規則と記録の版を同時に入れ替える、セキュリティの関門と移行の計画に当たるため。軽いモデルでは、古い記録を今の記録として読む経路や、撤去と一緒に守りのテストまで消すことが起きやすい。

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

PR-8 の説明に、マージの前に動いているワークフローを終えるか解くことと、マージの後に人が `chief` を `main` から入れ直すことを書く。

#### ステップ 5-13：staff の pane の記録に頼る処理を消す

-   **変えるファイル:** 設計 3.12 の `fixpr.go` から `tick.go` までの 9 つのファイルのうち staff の pane に触れるものと、挙げられたテスト、`internal/chief/staff_records.go`・`staff_records_test.go`・`construction_test.go`、`internal/privatefile/privatefile.go`・`privatefile_test.go`
-   [ ] `StaffPaneCheck` と `checkStaffPane`、候補から除く処理、`staff-pane.json` の読み書きと版の定数を消す。`isRecordFile` は、引き続き `staff-pane.json` を記録のファイルの名前として扱う。
-   [ ] `staff_pane_process`、`staff_pane_only`、状況の表の 2 つの語を消す。
-   [ ] `readAgentsForSend` には staff 稼働中の確かめを残す。
-   [ ] `privatefile.Replace` を消す。
-   [ ] 残っている `staff-pane.json`（形の壊れたものを含む）があっても、chief の送信、行、リセット、削除が、ない場合と同じになることを確かめる。
-   [ ] エージェントのいないシェルの pane が、送り先、リセットの候補、作業中のコマンドを読む pane のどれにも入らないことを確かめる（AC-53）。
-   [ ] staff の pane の確かめだけを見るテストを消す（1.2 の「テストの消し方」）:
    -   `staff_records_test.go`: `TestCheckStaffPane`、`TestStaffPaneStatusBlocksSend`、`TestStaffPaneReplaced`
    -   `autosend_test.go`: `TestAutoSendStaffPane`
    -   `conflict_test.go`: `TestConflictAutoSendSkipsVerifiedStaffPaneWhenNoWorkerClaude`、`TestAnyMergemainRunningSkipsVerifiedStaffPane`
    -   `conflict_manual_test.go`: `TestSendMergemainSkipsVerifiedStaffPaneWhenNoWorkerClaude`
    -   `detail_test.go`: `TestDetailSkipsVerifiedStaffPaneInReport`
    -   `fixpr_test.go`: `TestSendFixprSkipsVerifiedStaffPaneWhenNoWorkerClaude`
    -   `reset_test.go`: `TestResetSkipsAndChecksStaffPane`
    -   `send_test.go`: `TestTargetPaneSkipsStaffPane`、`TestTargetPaneStaffProcessChanged`
    -   `running_test.go`: `TestRunningOfWorkersExcludesStaffPane`
    -   `privatefile_test.go`: `TestReplace`、`TestReplaceRefusesUnsafe`、`TestReplaceDoesNotFollowALinkPutAfterTheCheck`、`TestReplaceFailureKeepsTheOldFile`
-   [ ] staff 稼働中の場合と staff の pane の場合が混ざるテストは、pane の場合だけを消し、稼働中の場合は期待する値を変えずに残す: `TestOfferedResetStaffPane`、`TestCollectFixprStaffState`、`TestSnapshotStaffRows`、`TestTakeoverProposal`、`TestRemovalBlockedByStaffRecords`、`TestSendBlockedByStaffAndRemovesStaleStaffPane`、`TestStaffRecordsStrictRead`。
    -   `TestRemovalBlockedByStaffRecords` の、workspace を消すときに `staff-pane.json` も消える場合は残す。
    -   `TestStaffRecordsStrictRead` の、シンボリックリンクを拒む場合は `staff-pane.json` だけで見ているので、`staff-active.json` に移す。
-   [ ] なくなる項目や値を期待しているだけのテストは、その期待だけを消す: `TestTableContent`、`TestTableFixedWords`、`TestOutputValueNames`、`TestMainRowUnreadableHistory`、`TestRecordsDirectoryUnreadable`、`TestSnapshotConflictRow`。`TestCleanupStaffRecords` は、`staff-pane.json` を消さずに残すことを含めて変えない。
-   [ ] `TestReadStrictObjectStringValidation` は残し、入力のファイルを `staff-active.json` に替える。`TestStaffRecordsStrictRead` の大きさの上限と壊れた形の場合も、`staff-active.json` で見ていないものがあれば移す。
-   [ ] 消した場合と残した場合の一覧を PR の説明に書く。
-   **完了の条件:** `make deadcode` と `make coverage-compare` が通る。

#### ステップ 5-14：プロトコル番号と、なくなる値の文書

-   **変えるファイル:** `internal/chief/records.go`（`Protocol`）、`.claude/commands/chief.md`、`CLAUDE.md`、`docs/dev/chief_architecture.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/security.md`、`docs/dev/conventions/package_reference.md`
-   [ ] `chief` の出力の形が変わるので、プロトコル番号を `main` の値 + 1 にし、文書が渡す番号を合わせる。
-   [ ] なくなる出力の値、状況の表の語、staff の pane の記録の記述を、`chief.md`・`chief_architecture.md`・`chief_guide.md`・`CLAUDE.md` の状況の表の例外から消す。
-   [ ] `security.md` と `package_reference.md` の `Replace` の記述を消す。
-   **完了の条件:** `make doc-guard` が通る。

### PR-9 作成ポイント: drop the staff pane record from chief

**対象ステップ**: 5-13 / 5-14

**推奨タイトル**: `refactor(0171): chief から staff の pane の記録に頼る処理を消す`

**レビュー観点**: staff 稼働中の workspace に送らない確かめがすべての送信の経路に残ること / 残った `staff-pane.json` が chief の動きに影響しないこと / 混ざったテストで稼働中の場合が残っていること

**実装モデル要件**: high

**判定理由**: ステップ 5-13 は、chief の送信の前の確かめを消し、多くのテストを直す、セキュリティの関門に当たるため。軽いモデルでは、pane の確かめと一緒に staff 稼働中の確かめまで外しやすい。

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

自動送信を `hold` にするのは、PR-8 のマージの後に、人が `chief` を入れ直して、`chief staff` が起動の条件を確かめる所まで動くことを手で見るためである。確かめには、マージ済みの PR-8 の番号を渡し、開いていない PR として拒まれることを見る。開いている PR の番号を渡すと、条件がそろえば実際に送り始めるので、使わない。PR-9 を開いた後は、人がこの PR を `chief staff runpr` で進める（ステップ 6-2）。PR-9 の説明には、`chief` を入れ直す前に古い `/staff` の会話がどの workspace にも残っていないことを確かめ、マージの後に人が `chief` を入れ直すことを書く。

### フェーズ 6: 残りの文書と実地の確かめの記録

#### ステップ 6-1：残りの文書

-   **変えるファイル:** `docs/dev/guides/chief_guide.md`、`internal/chief/staff_doc_test.go`、`docs/translation_glossary.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/adr/0013-review-setup.md`
-   [ ] 利用ガイドの staff の節を、起動、答え方、止め方、解き方、止まった理由ごとの対処、残った古い記録の対処、`chief` を変えるマージの後に入れ直すことを書く形にする。ステップ 5-12 で直した部分は、実地の確かめで分かったことだけを直す。画面の文は `staff_text.go` と、操作は実際の動きと照らす。
-   [ ] ガイドの止まった理由の表が、`staffStopNames` のすべての種類を過不足なく持つことを確かめるテストを足す。`staff.md` の表を見ていたテストの代わりである。
-   [ ] 用語集を AC-59 のとおりに直す。
-   [ ] `package_reference.md` の `internal/chief` の説明を直す。
-   [ ] ADR-0013 の `/staff` の名前を、`docs/dev/conventions/adr.md` の編集上の訂正の手順で直す。コミットのメッセージに `Editorial correction: ` の行を書く。
-   **完了の条件:** `make doc-guard` が通る。

#### ステップ 6-2：実地の確かめの記録

-   **変えるファイル:** 本書（7 章の「実地の確かめの記録」）
-   [ ] 人が、PR-8 のマージの後に入れ直した `chief` で PR-9 を進め、次を見る: 起動、問いを示している間に Herdr が staff の pane にエージェントを宣言しないこと、マージの質問の中継、中継した答えの後も次の手順へ進むか終わること、終わった後の端末と表示、エージェントの pane から `chief staff runpr` と `chief staff release` を呼ぶと、どちらも拒まれること。最後の項目は、`deny` の規則や端末の確かめで先に止まることがあるので、どこで拒まれたかも書く。Herdr がエージェントを宣言している pane で、端末につながった呼び出しも人が 1 回ずつ行う。シェルの pane に宣言を付けて行う。
-   [ ] 宣言を付ける確かめは、`chief` の見張りも staff も動いていない workspace で行い、終わったらすぐ宣言を外す。宣言がある間は、そのシェルの pane がワーカーと同じに数えられ、入力の送り先になりうる。宣言を付けられなければ、この項目は通っていないものとして止め、人に尋ねる。
-   [ ] 途中で、Ctrl-C と `chief staff release` を 1 回ずつ使い、もう一度起動して続ける。staff の pane を閉じることも 1 回行い、記録がどうなったかを見る。記録は解けていても残っていてもよく、残っていれば `chief staff release` で解けることを見る。
-   [ ] `/runplan` はこの確かめを行わない。人から渡された結果を記録に書く。渡されていなければ、止めて人に尋ねる。
-   [ ] 不具合が見つかった場合は、このステップを止め、PR-10 とは別の PR で直す（5 章）。直しをマージして人が `chief` を入れ直した後に、失敗した項目と、そのために見られなかった項目を、次に進める別の PR（ほかのタスクの PR でよい）でもう一度確かめ、その結果を記録してから PR-10 を開く。
    -   直しの PR では確かめ直せない。`chief` は `main` から入れるので、直しがマージされるまで入らないためである。
    -   PR-10 でも確かめ直せない。マージの質問の中継と終わりは PR をマージするときにしか見られず、記録は PR-10 を開く前に必要なためである。
-   **完了の条件:** 上のすべての項目に、通った結果がある。一度失敗した項目は、失敗したこと、直した PR、もう一度確かめた PR も書いてある。

### PR-10 作成ポイント: remaining docs and field check record

**対象ステップ**: 6-1 / 6-2

**推奨タイトル**: `docs(0171): staff のツールの利用ガイドと用語集を直し、実地の確かめを記録する`

**レビュー観点**: 止まった理由ごとの対処がツールの動きと合うこと / 初めて使う人がガイドだけで起動から解く操作まで進められること / 実地の確かめで見つかったことが記録と対処に表れていること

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
| M1 前提の確かめ | PR-1 | 外部の振る舞いの (a) と (c) が設計のとおりで、(d) の扱いが決まり、端末のパッケージが macOS と Linux で動く（Linux の arm64 は型が合うことだけを確かめる） |
| M2 部品と進行がそろう | PR-2〜PR-7 | 外部の振る舞いの (b) が設計のとおりで、今の `chief` と `/staff` の動きを変えずに、新しい進行が偽の外部コマンドの上で通しで動く |
| M3 切り替え | PR-8 | `chief staff` が動き、古い形がなくなる。人が `chief` を入れ直した |
| M4 撤去と実地の確かめ | PR-9 | chief が staff の pane の記録を読まない。PR-9 を `chief staff` で進めて確かめ、見つかった不具合があれば（PR-9 は `/runpr` で進めてよい）、直して確かめ直してある |
| M5 完了 | PR-10 | 文書がそろい、実地の確かめの結果が記録にある |

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 2-1 / 2-2 | 外部の振る舞いの確かめ、`internal/terminal` | high | auto |
| PR-2 | 3-1 / 3-2 | 問いの上の文、中継の共有 | standard+high-review | auto |
| PR-3 | 4-1 / 4-2 / 4-3 | 固定文、画面の表示、答えの入力 | standard+high-review | auto |
| PR-4 | 4-4 / 4-5 | `ghci` の知らない値、状況の読み取り | standard+high-review | auto |
| PR-5 | 5-1 / 5-2 / 5-3 | 子プロセスのグループ、残っている作業、シグナルと一時停止 | high | auto |
| PR-6 | 5-4 / 5-5 / 5-6 | 起動できる者の確かめ、送信を途中で止める口、staff の中継 | high | hold |
| PR-7 | 5-7 / 5-8 / 5-9 | 1 つのプロセスの進行、解く操作、結合のテスト | high | auto |
| PR-8 | 5-10 / 5-11 / 5-12 | 入口の切り替え、古い形の撤去、許可の規則、記録の版、プロトコル番号 | high | auto |
| PR-9 | 5-13 / 5-14 | chief の側の撤去、プロトコル番号 | high | hold |
| PR-10 | 6-1 / 6-2 | 残りの文書、実地の確かめの記録 | low | hold |

PR は番号の順に進める。PR-8 のマージから人が `chief` を入れ直すまでの間、古い `chief` は送り先の表を読めず、何も送らない（設計 8 章）。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計 7.1 の項目を、部品を足すステップに置く。時計、書き込み先、外のコマンドは偽物を渡し、`herdr`・`gh`・`git fetch` を実際には呼ばない。
-   **結合テスト:** ワークフローの筋書きはステップ 5-9、端末とシグナルはステップ 2-2・5-3・5-9 に置く。
-   **セキュリティのテスト:** 設計 7.3 の項目を、ステップ 3-1・4-2・5-4・5-6・5-9・5-10 に置く。
-   **今の振る舞いを保つこと:** 中継、画面の読み取り、ワークフローの遷移のテストは、期待する値を変えずに通す。呼び出しの形が変わるために書き換えるテストも、期待する値は変えない。
-   **CI で走らない OS:** CI は Linux だけなので、疑似端末のテストを変える PR では、macOS の手元の結果を PR の説明に書く。
-   **人が確かめること:** ステップ 1-1、5-4 の (b)、6-2。

## 5. リスク管理 (Risk Management)

| リスク | 影響 | 対策 |
|---|---|---|
| 外部の振る舞いが設計の前提と違う | 設計か要件に戻る | 最初に確かめ、外れたらコードを書かずに止める（ステップ 1-1。(b) はステップ 5-4） |
| 疑似端末のテストが、CI の負荷で時間切れになる | CI が不安定になる | 固定の時間を待たず、起きたことを待つ。上限は長めに取る（ステップ 5-3） |
| テストの移し替えで、守っていた条件が抜ける | 今の守りが静かに消える | 今のテストを残したまま写し、1 つずつの対応の一覧を PR の説明に書く（ステップ 5-4・5-7・5-8）。消すのは PR-8 で、カバレッジの比較を走らせる（1.2） |
| PR-8 と PR-9 の間に、残った `staff-pane.json` の pane で別のエージェントが動く | chief が、プロセスの不一致としてその workspace に送らない。誤って送ることはない | 入れ替えの手順に、その場合は `staff-pane.json` を人が消してよいことを書く（ステップ 5-12）。PR-9 でなくなる |
| PR-8 か PR-9 の前に、`main` でプロトコル番号が上がる | マージの確かめで止まる | `mergepr_guide.md` の 7 章のとおり `origin/main` を取り込み、番号を合わせ直す |
| PR-9 の実地の確かめで staff に不具合が見つかる | PR-9 を staff で進められない | `chief staff release` で解き、PR-9 は `/runpr` を直接使って進める。直す変更は、計画の外の単独の PR として PR-10 より前に出す。送信、シグナル、記録に触れる直しは、`standard+high-review` に当たるものとして、PR を開く前に高いモデルのレビュー（`/weakreview`）を通す。確かめ直しはステップ 6-2 のとおりである |
| 上の不具合の直しと確かめ直しで、日程が延びる | M4 の終わり、PR-10、タスクの完了が遅れる。その間、利用ガイドには、答え方、止まった理由ごとの対処、残った古い記録の対処がまだない。PR-9 までの PR は遅れない | 止まった理由ごとの対処と残った古い記録の対処は、ガイドがなくても staff の画面に出る（ステップ 4-1・5-11）。待つことを受け入れるかは、1.3 の「計画の中で決めたこと」の 1 つとして、本書の PR のレビューで確かめる。待つ長さは、確かめ直しに使う PR がいつ現れるかで決まり、前もって見積もれない。そのため、日数の余裕は置かず、PR-10 の時期を固定しない |
| 切り替えを取り消す | 新しい版の記録が残り、古い `/staff` が起動しない | 設計 8 章の「入れ替えの手順」のとおり、PR-8 を 1 つのコミットとして取り消す。PR-9 が入っていれば先に取り消す。取り消す PR でも、プロトコル番号は前の値に戻さず、文書が渡す番号とともに `main` の値 + 1 にする（番号は下げられず、`mergepr` がマージの前に確かめる） |

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 2-1 / 2-2）
- [x] PR-2 マージ済み（対象ステップ: 3-1 / 3-2）
- [x] PR-3 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3）
- [x] PR-4 マージ済み（対象ステップ: 4-4 / 4-5）
- [x] PR-5 マージ済み（対象ステップ: 5-1 / 5-2 / 5-3）
- [ ] PR-6 マージ済み（対象ステップ: 5-4 / 5-5 / 5-6）
- [ ] PR-7 マージ済み（対象ステップ: 5-7 / 5-8 / 5-9）
- [ ] PR-8 マージ済み（対象ステップ: 5-10 / 5-11 / 5-12）
- [ ] PR-8 のマージの後、人が `chief` を入れ直した
- [ ] PR-9 マージ済み（対象ステップ: 5-13 / 5-14）
- [ ] PR-9 のマージの後、人が `chief` を入れ直した
- [ ] PR-10 マージ済み（対象ステップ: 6-1 / 6-2）

## 7. 受け入れ条件の検証 (Acceptance Criteria Verification)

テストの名前は、今あるものを除いて予定の名前である。変えたときは、`/runplan` がこの表も直す。パスを省いたテストは `internal/chief/` にある。

| AC | 実装 | 検証 |
|---|---|---|
| AC-01 | 5-7 | `test`: `staff_test.go::TestRunStaffStartConditions`、`TestRunStaffStartUnreadable` |
| AC-02 | 5-7・5-9 | `test`: `staff_integration_test.go::TestStaffIntegrationFixprRunprMerge` |
| AC-03 | 4-1・5-7・5-9 | `test`: `staff_workflow_test.go` の今の `TestRunprWorkflow*`、`staff_integration_test.go` の写した筋書き。`diff`: 差分の読み取りの記録（下の AC-03） |
| AC-04 | 5-10 | `test`: `cmd/chief/main_test.go::TestStaffUsageErrors` |
| AC-05 | 5-7 | `test`: `staff_test.go::TestRunStaffEndsOnMergedOrClosed` |
| AC-06 | 4-1・5-7 | `test`: `staff_text_test.go::TestStaffTextCoversEveryKind`、`staff_test.go::TestRunStaffStopReasons` |
| AC-07 | 5-10 | `test`: `cmd/chief/main_test.go::TestStaffExitCodes` |
| AC-08・AC-09 | 5-4・5-8 | `test`: `staff_ancestry_test.go::TestCheckStaffCaller`、`staff_test.go::TestReleaseStaffRefusesCaller` |
| AC-10 | 2-1・5-10 | `test`: `internal/terminal/terminal_test.go::TestOpenRefusesNonTerminal`、`cmd/chief/main_test.go::TestStaffRefusesNonTerminal`（`runpr` と `release` の両方） |
| AC-11 | 5-4・5-7・5-8・5-10 | `test`: `staff_test.go::TestRunStaffRefusalChangesNothing`、`TestReleaseStaffRefusesCaller` |
| AC-12 | 5-4・5-6・5-7 | `test`: `staff_test.go::TestRunStaffRechecksCallerBeforeSend`、`staff_relay_test.go::TestStaffRelayRechecksCaller` |
| AC-13 | 5-10 | `test`: `cmd/chief/docs_test.go::TestSettingsDeniesStaff`、`TestSettingsAsksBeforeRemove`。`diff`: 差分の読み取りの記録（下の AC-13） |
| AC-14・AC-15 | 5-2・5-3・5-7・5-9 | `test`: `staff_work_test.go::TestStaffRecordFate`、`staff_test.go::TestRunStaffKeepsRecordsItCannotRelease`、`TestRunStaffStoppedBeforeActive`、`staff_signal_pty_test.go::TestStaffSignals`、`staff_integration_test.go::TestStaffIntegrationInterruptThenRelease` |
| AC-16 | 5-2・5-5・5-6・5-7 | `test`: `send_test.go::TestSendHaltsBetweenInputs`、`staff_test.go::TestRunStaffInterruptedDuringSend`、`staff_relay_test.go::TestStaffRelayInterruptedDuringKey` |
| AC-16a | 4-3・5-3・5-5・5-7・5-9 | `test`: `staff_view_input_test.go::TestStaffInput`、`staff_signal_pty_test.go::TestStaffSuspend`、`staff_test.go::TestRunStaffSuspended`、`staff_integration_test.go::TestStaffIntegrationSuspendDuringSend` |
| AC-17・AC-18 | 5-8 | `test`: `staff_test.go::TestReleaseStaff`（待ちの記録のセッションと入力が、終わりの記録に写ることを含む） |
| AC-19 | 5-8 | `test`: `staff_test.go::TestReleaseStaffRefusals` |
| AC-20 | 5-8 | `test`: `staff_test.go::TestReleaseStaffShowsUnknownSessionFirst` |
| AC-21 | 3-2・5-6 | `test`: 今の `relay_test.go::TestNoCheckValueForUnrelayable`、`staff_relay_test.go::TestStaffRelaySendsChosenOption` |
| AC-22 | 4-2 | `test`: `staff_view_test.go::TestStaffViewQuestion` |
| AC-23 | 3-1・4-2 | `test`: `screen_above_test.go::TestAboveText`、`staff_view_test.go::TestStaffViewMarksUntrustedLines` |
| AC-24 | 3-1・5-7 | `test`: `screen_above_test.go::TestAboveTextDoesNotChangeTheRelay`、`staff_test.go::TestRunStaffOutputsCarryNoWorkerText`（記録に現れないこと）。`static`: `construction_test.go::TestAboveTextIsReadOnlyByTheView` |
| AC-25 | 4-3・5-6 | `test`: `staff_view_input_test.go::TestStaffInput`、`staff_relay_test.go::TestStaffRelaySendsChosenOption` |
| AC-25a | 4-2・4-3 | `test`: `staff_view_test.go::TestStaffViewQuestion`、`staff_view_input_test.go::TestStaffInputNeedsShownLabel` |
| AC-26 | 5-6 | `test`: `staff_relay_test.go::TestStaffRelayQuestionChanged` |
| AC-27 | 4-3・5-6 | `test`: `staff_view_input_test.go::TestStaffInputDiscarded`、`staff_relay_test.go::TestStaffRelayDropsOldAnswer` |
| AC-28 | 5-6 | `test`: `staff_relay_test.go::TestStaffRelayUnknownSend` |
| AC-29 | 4-2・5-6 | `test`: `staff_relay_test.go::TestStaffRelayBlockedKinds`、`staff_view_test.go::TestStaffViewBlockedQuestion` |
| AC-30 | 4-2・4-3 | `test`: `staff_view_test.go::TestStaffViewTooSmall`、`staff_view_input_test.go::TestStaffInputDiscarded` |
| AC-31 | 4-2・5-6 | `test`: `staff_relay_test.go::TestStaffRelayTwoQuestions` |
| AC-32 | 5-6 | `test`: `staff_relay_test.go::TestStaffRelayWritesWaitFirst` |
| AC-33 | 5-4・5-7 | `test`: `staff_test.go::TestRunStaffSendsAfterRelayedAnswer`。`manual`: 外部の振る舞いの記録の (b) |
| AC-34 | 5-7 | `test`: `staff_test.go::TestRunStaffQuestionTimeNotCounted` |
| AC-35 | 3-2 | `test`: 今の `relay_test.go::TestRelayBlockedByStaff` とほかの `TestRelay*` |
| AC-36〜AC-38 | 4-1・4-2・5-7 | `test`: `staff_workflow_test.go::TestStepDisplayListsEveryStep`、`staff_test.go::TestRunStaffProgress`、`staff_view_test.go::TestStaffViewRows` |
| AC-39 | 4-2・5-7 | `test`: `staff_view_test.go::TestStaffViewRows` |
| AC-40・AC-41 | 4-4・4-5・5-7 | `test`: `staff_monitor_test.go::TestStaffMonitor`、`staff_view_test.go::TestStaffViewStatus`、`staff_test.go::TestRunStaffGoesOnWithoutStatus`、`internal/ghci/ghci_test.go::TestUnknownValues` |
| AC-42 | 4-3 | `test`: `staff_view_input_test.go::TestStaffViewRedraw` |
| AC-43 | 3-1・5-7 | `test`: `staff_test.go::TestRunStaffOutputsCarryNoWorkerText`（今の `TestStaffOutputsCarryNoWorkerText` を写す）。`static`: `construction_test.go::TestAboveTextIsReadOnlyByTheView` |
| AC-44 | 4-2 | `test`: `staff_view_test.go::TestStaffViewWidths` |
| AC-45 | 4-3・5-3 | `test`: `staff_view_input_test.go::TestStaffViewFinish`、`staff_signal_pty_test.go::TestStaffSignals`（終わった後の出力） |
| AC-46 | 4-1・5-10 | `test`: `staff_text_test.go::TestStaffTextCoversEveryKind`。使い方の誤りとツールの失敗の文は `cmd/chief/main_test.go::TestStaffUsageErrors`・`TestStaffExitCodes`。`static`: `staff_text_test.go::TestJapaneseLiteralsLiveInStaffText`（`internal/chief` の staff のファイルと `cmd/chief/staff.go` を調べる） |
| AC-47・AC-48 | 4-5・5-9・5-12 | `test`: `network_test.go::TestStaffRunsOnlyReadsInTheRightPlaces`、`TestRecorderPassesOnlyTheFixedCIRead`。`manual`: `CLAUDE.md` の承認の文 |
| AC-49 | 5-12 | `manual`: `CLAUDE.md` と `AGENTS.md` の文を PR のレビューで読む |
| AC-50 | 5-6 | `test`: `herdr_test.go::TestStaffPaneWriterRefuses`、`construction_test.go::TestGuardedTypesAreBuiltOnlyByTheirConstructors` |
| AC-51 | 5-11・5-13 | `test`: 今の `staff_records_test.go` と `send_test.go` の staff 稼働中の場合、`staff_records_test.go::TestOldStaffActiveBlocksChief` |
| AC-52 | 5-7・5-9・5-13 | `test`: `staff_integration_test.go::TestStaffIntegrationFixprRunprMerge`（`staff-pane.json` が作られないこと）、`staff_records_test.go::TestLeftoverStaffPaneIsIgnored`、今の `output_test.go::TestOutputValueNames`、`table_test.go::TestTableFixedWords` |
| AC-53 | 5-13 | `test`: `snapshot_test.go::TestShellPaneIsNoCandidate` |
| AC-54 | 5-10 | `test`: `cmd/chief/main_test.go::TestRunUsageErrors`（消えた 3 つの名前の行）、`routing_test.go::TestRoutingReadsRepositoryContext`。`diff`: 差分の読み取りの記録（下の AC-54） |
| AC-55 | 5-12・5-14 | `test`: `cmd/chief/docs_test.go::TestDocumentedProtocolMatches`。値が `main` + 1 であることは、マージの前の `mergepr prepare` の確かめ |
| AC-56 | 5-10 | `test`: `cmd/chief/main_test.go::TestStaffUsageErrors`、`TestRunUsageErrors` |
| AC-57 | 5-8・5-11・5-12・6-1 | `test`: `staff_records_test.go::TestOldStaffRecords`、`staff_test.go::TestRunStaffWithOldRecords`（次の依頼を送れることを含む）、`TestReleaseStaffRefusals`。`manual`: 利用ガイドの文 |
| AC-58 | 2-1・2-2・3-1・4-1・4-4・5-10・5-11・5-12・5-14・6-1 | `test`: `make doc-guard`（番号、記録の名前の一覧、終了コード、設定の値、ガイドの止まった理由の一覧）。`manual`: 文の内容 |
| AC-59 | 6-1 | `manual`: 用語集の 3 つの行 |

### 差分の記録（AC-03）

差分の読み取りの記録を使う。変わるファイルが 1 つで、差分が小さいためである。PR-3 は手順の表示を、PR-7 は止まった理由 2 つ（設計 4.1）を足す。止まった理由は手順の宣言ではないが、同じファイルにあるので記録に現れる。

PR-3:

Diff record (AC-03):

- Compared paths: `internal/chief/staff_workflow.go`
- Merge-base: `c26c47cdf4556107ce1c97234c5ecb443190b465`
- Compared commit: `ebc3759bf56f4587a916b8fed682573e5430a063`

Path diff:

```text
diff --git a/internal/chief/staff_workflow.go b/internal/chief/staff_workflow.go
index 97dd26c6d28d05a0dfc71acfd42c34fc153b5d33..f8f676d96d54fa704d2cb7eb887be5e64dc83575 100644
--- a/internal/chief/staff_workflow.go
+++ b/internal/chief/staff_workflow.go
@@ -299,6 +299,15 @@ type stepOutcome struct {
 	outcome AssignmentOutcome
 }

+// stepDisplay is the name and content shown on a step's line of the list. The
+// texts are the constants of staff_text.go. Only runprWorkflow makes one
+// (guardedTypes).
+type stepDisplay struct {
+	step    WorkflowStep
+	name    string
+	content string
+}
+
 // StaffWorkflow declares the steps of one workflow and the transition for
 // each pair of a step and an outcome, the start included as WorkflowStepNone.
 // A pair the declaration does not list stops the workflow as unreadable.
@@ -307,6 +316,8 @@ type StaffWorkflow struct {
 	kind  WorkflowKind
 	steps map[WorkflowStep]StepSpec
 	table map[stepOutcome]Transition
+	// display lists every step once, in the order the list shows them.
+	display []stepDisplay
 }

 // fixprCap is how many /fixpr assignments one run of the runpr workflow
@@ -365,6 +376,11 @@ func runprWorkflow() StaffWorkflow {
 			{WorkflowStepRunprMergeGate, AssignmentOutcomeNoThreads}:        noMerge,
 			{WorkflowStepRunprMergeGate, AssignmentOutcomeNoThreadsUnasked}: noMerge,
 		},
+		display: []stepDisplay{
+			{step: WorkflowStepFixpr, name: staffStepFixprName, content: staffStepFixprContent},
+			{step: WorkflowStepRunpr, name: staffStepRunprName, content: staffStepRunprContent},
+			{step: WorkflowStepRunprMergeGate, name: staffStepRunprGateName, content: staffStepRunprGateContent},
+		},
 	}
 }

```

PR-7:

Diff record (AC-03):

- Compared paths: `internal/chief/staff_workflow.go`

### 差分の記録（AC-13）

PR-8 で記録する。

Diff record (AC-13):

- Compared paths: `.claude/settings.json`

### 差分の記録（AC-54）

PR-8 で記録する。

Diff record (AC-54):

- Compared paths: `.claude/commands/_context.md`

### 外部の振る舞いの記録

ステップ 1-1 で書いた。(b) はステップ 5-4 で書き直した。

| 項目 | 日付と版 | 見えたこと | 結果 |
|---|---|---|---|
| (a) シェルの pane の問いの写し | 2026-12-23。Herdr 0.9.1、macOS | シェルの pane に `claude-merge-question.ansi` と `opencode-question-single.ansi` を 1 つずつ表示し、それぞれ 15 秒後に `herdr agent list` を読んだ。どちらでも、その pane は一覧になかった | 当たり |
| (b) 中継した答えの transcript の形 | 2026-12-24。Herdr 0.9.1、macOS、Claude Code 2.1.358、`chief` は #1477 の修正（#1488）と同じコードの `2df8f9ca0`（`internal/chief` と `cmd/chief` に、`main` に入ったコミット `f55d45d4` との差がない） | #1477 の修正の確かめとして、人が Claude Code の問いに chief の中継で答えた（[0173 実装計画書](../0173_claude_question_screen/03_implementation_plan.md)の「実地の確認の記録」）。chief の結果は `sent` で、transcript には選んだ選択肢が答えとして残り、`annotations` は空だった。`toolUseResult` のメンバーは `answers`・`annotations`・`questions` で、サンプル（`claude-answer-select.jsonl`）と同じだった。問いの呼び出しと答えの 2 行を `TestAnswerIsHumanInput` に読ませると、人の入力に数えなかった。2026-12-23 には、Claude Code 2.1.356 の問いの画面を chief が読めず、確かめられなかった（#1477） | 当たり |
| (c) 背面のグループの `herdr` | 2026-12-23。Herdr 0.9.1、macOS | `herdr agent list`、`agent prompt`、`agent send-keys` を、zsh の背面のジョブとして標準入力を端末から切り離して動かした。3 つとも止まらずに終了コード 0 で終わり、試しの pane に問いが出て、番号の選択肢が選ばれた | 当たり |
| (d) pane を閉じたときの後始末の時間 | 2026-12-23。Herdr 0.9.1、macOS | 最初の `SIGHUP` を 0 秒として、6 ミリ秒までに `SIGHUP` が計 3 回、0.26 秒に `SIGTERM` が届いた。0.1 秒ごとの書き込みは 0.44 秒が最後で、自分で終わった記録はなく、プロセスは残っていなかった。0.5 秒ほどで強制終了されたと読める。1 回だけの測定である | 外れ（必要なのは 10 秒以上）。AC-14 を改めた（1.3） |

### 実地の確かめの記録

ステップ 6-2 で書く。

| 項目 | 日付、PR、版 | 見えたこと | 結果 |
|---|---|---|---|
| 起動 | | | |
| 問いを示している間、Herdr が staff の pane にエージェントを宣言しない | | | |
| マージの質問の中継 | | | |
| 中継した答えの後も、次の手順へ進むか終わる | | | |
| 終わった後の端末と表示 | | | |
| エージェントの pane から `chief staff runpr` と `chief staff release` を呼ぶと拒まれる（どこで拒まれたか） | | | |
| Ctrl-C と `chief staff release`、もう一度の起動 | | | |
| staff の pane を閉じる | | | |

## 8. 完了の条件 (Success Criteria)

-   **機能:** 7 章のすべての検証が通る。
-   **品質:** 各 PR で `make test`・`make lint`・`make deadcode` が通る。
-   **セキュリティ:** エージェントのいる pane からの起動と解く操作が、テストと実地の確かめの両方で拒まれる。
-   **文書:** `/staff` と、なくなったサブコマンドを今の使い方として述べる文書が残っていない。過去のタスクの文書は変えない。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、PR-1 から順に `/runplan 0171` で実装する。PR-1 の最初の確かめには、人の pane の操作が必要である。
-   PR-8 と PR-9 のマージの後は、人が `chief` を `main` から入れ直す（`make install-chief`）。
-   タスクの後は、chief への報告（#930）の作業に進む。

## 変更履歴

- 2026-12-23 承認（isseis、#1473）
- 2026-12-23 セッション中の再承認：pane を閉じたときの後始末の決定に、ステップ 1-1 の完了の条件、利用ガイドの説明、実地の確かめを合わせ、(b) の確かめを PR-6 の最初に移して PR-6 の自動送信を `hold` にし、端末の設定と対応する Linux の変更を合わせた（isseis、#1482）
- 2026-12-25 draft への戻し：02_architecture.md の決定の変更に伴う（#1490）
- 2026-12-25 承認（isseis、#1490）
- 2026-12-26 セッション中の再承認：終わり方の種類と作業の状態を組み合わせた確かめを、ステップ 5-2 からステップ 5-7 に移した（isseis、#1501）
