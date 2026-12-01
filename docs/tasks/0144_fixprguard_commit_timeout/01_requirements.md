# 要件定義書：fixprguard finish の commit 専用制限時間の導入

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-01 |
| Review date | 2026-12-01 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、ガードツール `fixprguard` の `finish` サブコマンドが実行する `git commit` に専用の制限時間（30 分）を設け、pre-commit フックの実行中に既存の 2 分の制限時間で停止する問題を防ぐための要件を定義する。

**背景:**

PR #1251（タスク 0137 の PR-3）の `/fixpr` の Phase 4 で、`fixprguard finish` が build checks（`make fmt`・`make test`・`make lint`）を通過した後、`git commit` で時間切れ（`fixprguard: git command failed: commit timed out`、`{"protocol":9,"stop":"git-failed"}`）になり停止した。commit は作成されず、ステージは取り消されて修正が作業ツリーに残ったため、次の `/fixpr` が `dirty-work-tree` で止まり手動での片付けが必要になった。

現行の実装では、次の構造になっている。

- `internal/fixprguard/gitstate.go:25-26` で `gitTimeout = 2 * time.Minute` が定義されており、`Worktree.gitRaw`（`internal/fixprguard/gitstate.go:457-461`）が `gitRun` 経由のすべての `git` 呼び出しにこの 2 分の制限時間を適用している。また、無視されるファイルの走査（`internal/fixprguard/ignored.go:195,274,294`）も `defaultTargetLimits.timeout` に同じ `gitTimeout` を設定して `listRun` 経由の呼び出しに適用している。
- 一方、`make` ターゲットには別の `makeTimeout = 30 * time.Minute`（`internal/fixprguard/worktree.go:24-25`、`Worktree.runMake` の `371-374`）がある。
- `finish` の commit（`Worktree.commit`、`internal/fixprguard/worktree.go:310-319`）は 315 行目で `w.git(ctx, "commit", args...)` を呼ぶため、2 分の制限時間が適用される。
- `git commit` は pre-commit フックを実行する。Go ファイルを変更した commit では、`.pre-commit-config.yaml:7-12` の `go-test` フック（`go test -tags test -race -v ./...`）、`30-38` の `golangci-lint` フック、`42-47` の `go-vet-integration` フックが走る。
- `finish` は直前に `make test` を実行する（`internal/fixprguard/worktree.go:276`）ため通常はテスト結果キャッシュが使われるが、git フックは自身の exec-path を `PATH` の先頭に置くため、`PATH` を参照するパッケージはフック内で再実行される（`CLAUDE.md:220`）。テストがコマンドを名前で起動するパッケージ（`exec.Command` の実行ファイル探索が `PATH` を読む）もこれに当たり、`cmd/yt2column` はその一つで、issue #1252 の報告では手元の実測で 1 回に 87〜122 秒かかる。そのため、Go の変更を含む `/fixpr` の `finish` がフックだけで 2 分を超えやすい。
- 2 分の制限時間は `ls-remote`・`push`・`config --list`・状態の読み取りなど短時間で終わる `git` 呼び出しには妥当だが、テストと lint を含む pre-commit フックを実行する `finish` の `git commit` には短い。

対応 issue: [#1252](https://github.com/isseis/yt2column/issues/1252)（関連: [#1251](https://github.com/isseis/yt2column/pull/1251)）

**本書の記述範囲:** 本書は、観測可能な振る舞い（`finish` の `git commit` とほかの `git` 呼び出しの制限時間、フックの維持、時間切れ時の停止とステージ取り消しの振る舞い、プロトコル番号と CLI 契約の維持、利用ガイドの更新内容）を定める。制限時間を渡す内部関数の構造、テストの組み立て方（時間待ちをせずに制限時間を検証する手法を含む）、および利用ガイドの制限時間の記述を実装の定数と文書テストで照合するか手動確認とするかの判断は、アーキテクチャ設計書（`02_architecture.md`）に委ね、[design_handoff.md](design_handoff.md) に申し送る。

**issue #1252 で決めたこと:**

- **対象の範囲（`finish` の `git commit` のみ）:** `finish` の `git commit` にだけ専用の長い制限時間を設け、`ls-remote`・`push`・状態の読み取りなどほかの `git` 呼び出しは 2 分のまま変えない。理由: 2 分という上限は短時間で終わる `git` 呼び出しのガードとして妥当であり、長い実行時間が必要なのは pre-commit フックを伴う `finish` の `git commit` だけであるため。
- **pre-commit フックの維持:** `--no-verify` 等で pre-commit フックを省略する案は採らない。理由: フックはガードの一部であり、飛ばすと守りが減るため。
- **時間切れ時の扱いの維持:** 制限時間を超えたときの停止（`git-failed`、ステージの取り消し、作業ツリーの変更の維持）は現行と同じにする。理由: 呼び出し元（`/fixpr`）と利用者の対処手順を変えずに済むため。
- **pre-commit フックの高速化（対象外）:** `go-test` フックが `PATH` により `cmd/yt2column` などのパッケージを再実行する点の高速化は本タスクでは扱わない。理由: 問題の切り分けのため。
- **利用ガイドの更新:** [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の制限時間の記述を実装に合わせる。理由: ガイドと実装の食い違いによる誤解を防ぐため。

**要件定義の際に決めたこと（2026-12-01）:**

- **進め方:** 通常の進め方（`full`）で進める。本タスクの内容を [requirements_process.md](../../dev/conventions/requirements_process.md)（「Simple Process」→「Excluded changes」）の「開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）を変える変更：`fixprguard` の変更…迷うときは除外とする」と照合し、`internal/fixprguard` の実装コードに手を加えて `finish` の `git commit` の実行時間上限を延ばす内容であるため、除外対象と判定した。利用者はこの判定どおり通常の進め方を選んだ。ADR の判断: なし（本タスク内の進め方の選択であり、他のタスクや構成要素を縛らないため）。
- **`finish` の `git commit` の制限時間:** 30 分（`makeTimeout` と同じ値）にする。理由: pre-commit フックは `go test -tags test -race -v ./...`・`golangci-lint`・`go vet -tags integration ./...` を実行するため、`make` の 1 ターゲットと同じ 30 分（`internal/fixprguard/worktree.go:25`）にそろえるのが自然である。これにより、キャッシュが空の状態や高負荷時でも時間切れになりにくく、ハング時も 30 分で `git` が打ち切られる（打ち切られるのは直接の子プロセスの `git` であり、フックが起動した子孫プロセスの扱いは現行の 2 分の場合と同じである。§4.2 の残余リスク参照）。5 分・10 分の案は、複数パッケージの再実行や高負荷環境で時間切れが再発する余地が残るため採らなかった。ADR の判断: なし（`fixprguard` 内部の 1 定数の値であり、他の構成要素やタスクを縛らないため、`CLAUDE.md`「Design decisions (ADR)」の主要決定に当たらない）。
- **プロトコル番号（`Protocol`）の扱い:** 上げず、`origin/main` の値（作成時点で `internal/fixprguard/types.go:21` の `9`）を維持する。理由: サブコマンド・フラグ・JSON 出力・終了コード・範囲の規則（[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) 6 章）のいずれも変更せず、`fixprguard_guide.md:774` の引き上げ基準に当たらないため。利用者は実装 PR のマージ後に最新の `main` から `make install-fixprguard` で再インストールする（`fixprguard_guide.md:48`、`docs/dev/conventions/dev_tools.md` Rule 5）。プロトコル番号を上げる案は、契約の変更がないにもかかわらずコマンド文書・ガイド・ガードテストの更新と先行再インストールを要するため採らなかった。ADR の判断: なし（既存のプロトコル番号規則をそのまま適用する判断のため）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- `fixprguard finish` が pre-commit フックを含む `git commit` を実行するときに、2 分の制限時間で誤って中断しないようにする。
- `finish` の `git commit` 以外の `git` 呼び出しに対する 2 分の制限時間と、時間切れ時の安全側停止・ステージ取り消しの振る舞いを維持する。
- [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の制限時間の記述を実装と一致させる。

### 2.2. スコープ (In Scope)

- `internal/fixprguard` における `finish` の `git commit` 専用の制限時間（30 分）の適用（F-001）。
- `finish` の `git commit` 以外の `git` 呼び出しが 2 分の制限時間のままであること、および時間切れ時の振る舞いが保たれることの自動テスト（F-001）。
- [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の制限時間に関する記述の更新（F-002）。

### 2.3. スコープ外 (Out of Scope)

- **pre-commit フックの中身の高速化:** `go-test` フックが `PATH` の変化により `cmd/yt2column` などのパッケージを再実行する挙動の改善は、問題の切り分けのため本タスクでは扱わない。
- **pre-commit フックの無効化:** `git commit` に `--no-verify` 等を付けてフックを飛ばすことは、フックによる守りを減らすため行わない。
- **`fixprguard` のプロトコル番号の変更:** 引数・出力・終了コード・範囲の規則を変えないため、`Protocol` は `origin/main` の値（作成時点で `9`）を維持し、`.claude/commands/fixpr.md`・`.claude/commands/runpr.md` も変更しない。
- **ほかの制限時間の変更:** 短時間で終わる呼び出しの上限を広げないため、`finish` の `git commit` 以外の `git` 呼び出し（`add`・`reset`・`push`・`ls-remote`・`config --list`・`diff`・`status`・`cat-file`・無視されるファイルの走査など。現行 2 分、`internal/fixprguard/gitstate.go:26`・`internal/fixprguard/ignored.go:195`）、`gh` 呼び出し（現行 2 分、`internal/fixprguard/github.go:23`）、および `make` ターゲット（現行 30 分、`internal/fixprguard/worktree.go:25`）の制限時間は変更しない。
- **呼び出し元のコマンド定義・ハーネスのタイムアウト設定の変更:** `/fixpr` はすでに 30 分上限の `make` ターゲットを含む `fixprguard finish` を実行しておりコマンド定義側の変更は不要であるため、`.claude/commands/fixpr.md` などのコマンド定義は変更しない。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: `finish` の `git commit` 専用制限時間

`fixprguard finish` が実行する `git commit`（`internal/fixprguard/worktree.go:310-319`）にだけ 30 分の制限時間を適用し、ほかのすべての `git` 呼び出しは現行の 2 分の制限時間（`internal/fixprguard/gitstate.go:26`・`internal/fixprguard/ignored.go:195`）を維持する。フックの実行や時間切れ時の停止・ステージ取り消しの振る舞いは変えない。

**Acceptance Criteria**:
- **AC-01**: `fixprguard finish` が実行する `git commit` は、30 分の制限時間で実行される。
- **AC-02**: `finish` の `git commit` 以外の `fixprguard` のすべての `git` 呼び出し（`status`・`config`・`rev-parse`・`ls-files`・`cat-file`・`ls-remote`・`diff`・`diff-tree`・`add`・`reset`・`push`・`symbolic-ref`、および無視されるファイルの走査）は、2 分の制限時間で実行される。
- **AC-03**: `finish` の `git commit` はフックを無効化するオプション（`--no-verify` 等）を渡さず、リポジトリに設定された pre-commit 等のフックを実行する。
- **AC-04**: `finish` の `git commit` が制限時間（30 分）を超えたとき、`finish` は commit を返さず終了コード `1` で止まり、状態に応じて現行（`internal/fixprguard/gitstate.go:463-466`・`internal/fixprguard/errors.go:90,100,124-125,142-143`・`internal/fixprguard/worktree.go:447-453`・`cmd/fixprguard/main.go:34,347-359,374-387`）と同じ次の振る舞いをする。
  - git の状態が基準値（`fixprguard begin` が出力する git の状態の識別子の組。§6 参照）と一致し `git reset` が成功した場合: 標準出力の `stop` は `git-failed`、標準エラーの診断は `commit timed out` を含む 1 行になり、ステージが取り消されて作業ツリーの変更は残る。
  - git の状態が基準値と一致しない場合: 標準出力の `stop` は `git-state-changed`（`parts` 付き）、標準エラーの診断には状態変化と `commit timed out` の両方が含まれ、`git reset` を実行せずステージを取り消さない。
  - 状態比較（`CheckState`）自体が git の失敗（`ErrGitFailed`）で失敗した場合は `git reset` を実行せず `git-failed` で止まり、`git reset` が失敗した場合は `git-failed` で止まる。
- **AC-05**: `fixprguard` のプロトコル番号（`origin/main` の `internal/fixprguard/types.go:21` の値。作成時点で `9`）を変更せず、`.claude/commands/fixpr.md`・`.claude/commands/runpr.md` に差分が生じない（コマンド定義とバイナリの既存契約を変えない）。

#### F-002: 利用ガイドの更新

[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) に、`finish` の制限時間とほかの `git` 呼び出しの制限時間、および `finish` の `git commit` が時間切れになったときの扱いを実装に合わせて記載する。外部コマンド実行・走査の制限時間について、現状のガイドが記しているのは `interaction-limits` の 2 分（301 行目）、`git config --list` の FIFO 時間切れの 2 分（616 行目）、`read ignored files timed out` の 2 分（753 行目）だけである（`review-state` の 15 分〔328・375 行目〕は PR レビュー応答の上限であり別枠）。`finish` の `make` ターゲットと `git commit` の制限時間は書かれていない（166–184 行目・684–685 行目）。

**Acceptance Criteria**:
- **AC-06**: [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の `finish` の節および関連する説明に、次の 3 点が実装と一致する形で記載されている。
  1. `finish` が実行する `make` の各ターゲットと `git commit` の制限時間が、それぞれ 30 分であること（`git commit` は pre-commit フックを実行するため専用の 30 分であること）。
  2. `finish` の `git commit` 以外の `git` 呼び出しの制限時間が 2 分であること。
  3. `finish` の `git commit` が制限時間を超えたときの扱い。git の状態が基準値と一致し `git reset` が成功すれば `git-failed`（標準エラーの診断は `commit timed out`）で止まってステージを取り消し、作業ツリーの変更を残すこと（`git reset` が失敗した場合も `git-failed` で止まること）。一方、基準値との比較で一致しなかった場合（`git-state-changed`）や比較自体が失敗した場合（`git-failed`）は、ステージを取り消さないこと。

### 3.2. 信頼できない入力の境界 (Untrusted Input Boundaries)

N/A（本タスクは既存の `fixprguard` の内部呼び出しの制限時間とガイド記述の更新に限られ、新しい外部入力の境界を追加・変更しない。既存の `git` 出力・JSON・ファイル入力の検査は変えない）。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- 通常の実行時間に新しい遅延やオーバーヘッドを加えない。
- 自動テストは実時間で 2 分や 30 分を待たずに完了すること（具体的な検証手法は `02_architecture.md` で決める。[design_handoff.md](design_handoff.md) H-02）。

### 4.2. セキュリティ (Security)

- **`docs/dev/security.md` の適用:** N/A（本タスクは開発ツール `fixprguard` の `git commit` 制限時間と利用ガイドの更新に限られ、`yt-dlp` の起動・API キーの扱い・キャッシュの読み書き・LLM API 通信・プロンプトや記事への信頼できないテキストの埋め込みのいずれにも該当しない）。
- **開発ツールのガードの維持（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）:**
  - `--no-verify` 等で pre-commit フックを飛ばさない（AC-03）。
  - `finish` の `git commit` 以外の `git` 呼び出しの制限時間は 2 分のまま保ち、`git config --list` の FIFO による時間切れ（`fixprguard_guide.md:616`）や無視されるファイルの走査の時間切れ（`fixprguard_guide.md:753`）などの上限を広げない（AC-02）。
  - `git commit` の前後に行う git 状態の比較（`CheckState`、`internal/fixprguard/gitstate.go:569`・`internal/fixprguard/worktree.go:407`）、失敗時のステージ取り消し前の状態比較（`undoStage`、`internal/fixprguard/worktree.go:447-453`）、commit 後のツリー・メッセージ検証（`checkCommit`、`internal/fixprguard/worktree.go:465-509`）のいずれも弱めない（AC-04）。
- **残余リスク:** `finish` の `git commit` の制限時間を 2 分から 30 分に延ばすことで、pre-commit 等のフックがハングした場合に `fixprguard finish` が `git-failed` で止まるまでの最大待ち時間も 30 分になる（`make` の各ターゲットと同じ上限）。無制限にはせず、30 分で `git` を打ち切る。ただし、時間切れで停止されるのは直接の子プロセスの `git` だけである（`cmd/fixprguard/main.go:208` の `git` 用 runner はプロセスグループを使わず、`internal/cmdrunner/runner.go:143-156` の `runDirect` は直接の子だけを止める）。フックが起動した子孫プロセスは打ち切り後も動き続けうるため、`undoStage` の状態比較の後に作業ツリー等を書き換える余地が残る。これは現行の 2 分でも同じであり、本タスクでは変えない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- `finish` の `git commit` が時間切れになった後の `undoStage`（`CheckState` と `git reset`）は、`git commit` の時間切れに巻き込まれず独立した 2 分の制限時間で実行され、状態比較で基準値と一致し `git reset` が成功した場合にステージを取り消す（状態比較または `git reset` が失敗した場合は `git-failed` で停止するなど、分岐ごとの停止とステージの扱いは AC-04 および現行の `internal/fixprguard/gitstate.go:457-461`・`worktree.go:315-317,447-453` に従う）。

### 4.4. 互換性 (Compatibility)

- `fixprguard` の CLI 契約（サブコマンド・フラグ・JSON 出力・終了コード・プロトコル番号は `origin/main` の値〔作成時点で `9`〕）と既存の `.claude/commands/fixpr.md`・`.claude/commands/runpr.md` との互換性を完全に保つ（AC-05）。
- macOS・Linux の両環境で動作する。

### 4.5. 保守性 (Maintainability)

- どの `git` 呼び出しにどの制限時間が適用されるかがコード上で明確に区別でき、`finish` の `git commit` 以外の呼び出しに誤って長い制限時間が波及しない構造にする（具体的な構造は `02_architecture.md` で決める。[design_handoff.md](design_handoff.md) H-01）。

## 5. 制約条件 (Constraints)

- [project_overview.md](../../dev/project_overview.md) の「決定済みの方針」「前提・制約」および [dev_tools.md](../../dev/conventions/dev_tools.md) の規則（Rule 1〜5）に従う。
- 実装 PR のマージ前に、既存のグリーンゲート（`make test && make lint`）を通す。
- `CLAUDE.md`「Testing Strategy」に従い、追加するテストは対応する実装を壊して失敗すること（壊し確認）を確かめ、その旨をコミットメッセージに記録する。
- `CLAUDE.md`「Tool Execution Safety」および `dev_tools.md` Rule 5 に従い、エージェントは `fixprguard` のインストールやビルドを行わない。実装 PR のマージ後に利用者が最新の `main` から `make install-fixprguard` を実行して反映する。
- 外部依存（Go モジュールや外部ツール）を追加しない。
- 本タスクでは一時スクリプト（`_checks/`）は求めない。

## 6. 用語集 (Glossary)

- **ガードツール:** `/fixpr` と `/runpr` が判定・確認・commit・push・GitHub への書き込みを任せる開発ツール `fixprguard`。
- **基準値（baseline）:** `fixprguard begin` が出力する git の状態の識別子の組。
- **壊し確認:** テストが主張する理由で失敗することを、対応する実装を壊して確かめる手順（`CLAUDE.md`「Testing Strategy」）。
- 用語は [translation_glossary.md](../../translation_glossary.md) と統一する。

## 変更履歴

- 2026-12-01 承認（isseis、#1256）
