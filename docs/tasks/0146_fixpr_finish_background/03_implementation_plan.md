# 実装計画書：/fixpr の長いコマンドを呼び出し元の制限時間に止められない形で実行する

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-02 |
| Review date | 2026-12-02 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、ハーネスの抽象操作に 11 番目の操作 `long-run` を追加して各アダプタに記述し、`/fixpr` の Phase 4（`fixprguard finish`）と Phase 4.5（CodeRabbit CLI・ビルドチェック・`git commit`）が呼び出し元の制限時間に止められない形で実行されるようにする。あわせて、`docs/dev/guides/chief_guide.md` に待機表示の注意を追記する。

**実装原則:**

- Go のコードおよび `fixprguard` の CLI 契約（サブコマンド・引数・JSON 出力・終了コード・プロトコル番号）は変えない（要件書 4.4 節、設計書 1 章）。
- 抽象操作 `long-run` の契約と各ハーネスでの実現は `.claude/commands/_lib/harness.md` と各アダプタに閉じ、`.claude/commands/fixpr.md` と `.claude/commands/_lib/local-cli-review.md` にハーネス固有の語や出力の振り分けを書かない（要件書 4.5 節、設計書 1 章）。
- `.claude/commands/fixpr.md` の Phase 4 のうち `finish` の出力を読んだ後の手順の差分は、AC-07 の停止と案内の追加に限る（AC-05）。
- 文書テストは追加しない（設計書 7.1 節、`CLAUDE.md`「Testing Strategy」）。既存の文書ガードテストをそのまま通す。
- 一時スクリプト（`_checks/`）は作らない（要件書 5 章）。AC-05 は記録した差分の読み取り（`diff`）で確かめる。

### 1.1. 既存コード調査結果

すべてのファイルと行番号は `origin/main` のコミット `91421390` で確かめた。本タスクでは Go の本番コード・テストコード・テストヘルパー（`testutil/`、`test_helpers*.go`）を追加・変更せず、具体型による振り分けも導入しない。`implementation_handoff.md` は存在せず、`design_handoff.md` の H-01〜H-07 はすべて設計書 1.1 節に記録済みである。

- **タスク 0144 のマージ状況（`docs/dev/guides/fixprguard_guide.md`）:** コミット `42360d6b`（#1270）で `main` にマージ済みであり、本タスクの前提（要件書 5 章）は満たされている。案内先は `5. サブコマンド` の `finish` の節（166 行目）の「制限時間と時間切れ」（185–194 行目、うち 5 項は 191–194 行目）と、`8. 止まったときの対処` の表の `git-failed` の行（696 行目）である。
- **ADR-0055（`docs/dev/adr/0055-harness-independent-commands.md`）:** コミット `91421390`（#1273）で論点 1（21 行目）、決定 1（31 行目）、決定 4（52–56 行目）、採らなかった案（68–71 行目）、経緯（84 行目）が更新済みである。本実装 PR では、決定 4 の最初から昇格する行の基準だけを 2026-12-03 のセッション中の再承認で更新した（`02_architecture.md` の実装の際に決めたこと）。
- **ハーネス文書:** 操作数「10」の記述は 3 ファイル計 8 箇所にある（`91421390` で `rg` により全件確認）。
  - `.claude/commands/_lib/harness.md`: 9・38・40・75 行目。「Abstract Operation Catalog」は 36–54 行目、「OpenCode Fallback Rules」は 71–108 行目。
  - `.claude/commands/_lib/harness-claude.md`: 2・7 行目。`## 9. timer-wait` は 122–128 行目、`## 10. notify-user` は 130–135 行目。
  - `.claude/commands/_lib/harness-antigravity.md`: 2・7 行目。「Sandbox Elevation Rules」は 43–68 行目（規則 1: 45–47、規則 3: 57–60、規則 4: 61–68）、`## 9. timer-wait` は 335–339 行目、`## 10. notify-user` は 341–344 行目。
- **`.claude/commands/_lib/local-cli-review.md`:** 入力一覧は 40–81 行目（`**GUARD**` は 48–55 行目）。step 2 の CodeRabbit CLI は 117–139 行目（121 行目に `> "<scratchpad>/coderabbit-<BASE>.txt"`、132–139 行目に失敗を `none` として続ける規則）、step 5 のビルドチェックと修正の commit は 150–170 行目、step 7 の記録の commit は 223–234 行目、step 8 の `SUMMARY` は 240–252 行目にある。
- **`.claude/commands/fixpr.md`:**
  - Build checks の行は 38–39 行目（`make fmt && make test && make lint`）。「The guard tool」の呼び出し規則は 53 行目、終了コードは 72–78 行目、作業ツリー外のファイル規則は 110–115 行目。
  - Phase 4 は 834–917 行目。`fixprguard finish` の呼び出しは 859–862 行目、停止時の commit 確認は 871–880 行目、終了コード `2` の扱いは 881–892 行目、`fixprguard push` は 893–905 行目。
  - Phase 4.5 は 919–1011 行目。「少なくとも」の数え方は 942–946 行目、2 項の `local-cli-review.md` 呼び出しは 949–954 行目、4 項の README 同期 commit は 961–966 行目、「Stops」は 972–1011 行目。
  - Final report の 1 項（Summary line）は 1170–1188 行目、7 項（Stops to act on）は 1248–1277 行目、10 項（Local CLI review）は 1300–1305 行目。
- **`.claude/commands/runpr.md`:** 572–576 行目の「When `fixpr` stops」が、`/fixpr` のあらゆる停止で `/runpr` を止める契約を持っており、変更不要である（AC-09）。
- **`docs/dev/guides/chief_guide.md`:** `## 8. 既知の制限` は 231–266 行目、コンフリクトの自動送信条件は 3.1 節の 135 行目にある。
- **`.claude/settings.json` と許可規則のガード:** `permissions.allow`（3–11 行目）には `coderabbit review *`・`chief *`・`numreserve task`・`numreserve adr`・`mergepr mergemain-{begin,merge,push} *` のみがあり、`fixprguard`・`make`・`git commit` は元々許可確認が出る。`permissions.deny`（16–52 行目）は `long-run` の対象コマンドも `; echo $?` も拒まない。`internal/devguard/settings_test.go:31-36, 56-103` は `allowsUnvetted` と `TestSettingsAllowsOnlyVettedCommands` により、`allow` の先頭語を上記 4 語に限ること等を検証している（47–55 行目のコメントのとおり、Claude Code は複合コマンドの各部を個別に照合する前提である）。
- **既存の文書ガードテスト（設計書 3.5 節からの変更点を含む）:** 設計書 1.1・3.5 節が挙げた `fixpr_docs_test.go` と `skills_docs_test.go` は、コミット `83312137`（#1272）で `cmd/yt2column/` から `internal/devguard/` に移動している（ステップ 2-1 で設計書の参照先を編集上の訂正として同期する）。本タスクの変更に関係し、`make doc-guard`（`Makefile:140-152`）と `make test` で実行される既存テストは次のとおりである。
  - `internal/devguard/fixpr_docs_test.go`: `TestFixprDocContract`（123 行目）、`TestFixprguardCallSites`（245 行目）、`TestFixprBuildChecksMatchTool`（352 行目）、`TestRemovedCommandLiterals`（818 行目。`git add -A`・`git commit -m` 等を禁止）、`TestLocalReviewGuard`（843 行目。`local-cli-review.md` の `**GUARD**` と steps 1・5・6・7、および `fixpr.md` Phase 4.5 の `**GUARD** = ...` から次の `**` までの間に `` `fixprguard check` `` があることを検証）、`TestHarnessAntigravityPhase6Redirect`（1037 行目）。
  - `internal/devguard/skills_docs_test.go`: `TestSkillsMatchCommands`（201 行目）。
  - `internal/devguard/settings_test.go`: `TestSettingsAllowsOnlyVettedCommands`（76 行目）。
  - `internal/devguard/review_mention_docs_test.go`: `TestPostingPathsCheckMention`（167 行目）・`TestPostingCommandsInventory`（260 行目。61 行目の `postingSections` が `fixpr.md` Phase 4 を含む）。
  - `cmd/fixprguard/docs_test.go`: `TestDocumentedInvocationsParse`（339 行目。`fixpr.md` のコードブロック内の全 `fixprguard` 行を実パーサで検証）。
  - `cmd/chief/docs_test.go`: `TestGuideProtocolMatchesTool`（576 行目）。

### 1.2. 計画の際に決めたこと（2026-12-02）

- **`.claude/settings.json` の許可規則:** 変更しない。
  - 理由: 調査の結果（1.1 節）、`.claude/settings.json` は `long-run` のどのコマンドも拒んでおらず、`echo` や出力の振り分けを `allow` に足すと `TestSettingsAllowsOnlyVettedCommands` と設計書 3.2 節規則 1 の禁止に反して信頼の境界を広げる。Phase 4.5 の `coderabbit review` で `; echo $? > ...` の許可確認が出る点を受け入れる。
  - 採らなかった案: `long-run` 用の `allow` 規則を追加し、`settings_test.go` と設計書 3.1 節も更新する案。
  - 人が選んだ。
  - ADR: なし。既存の信頼の境界を維持するだけの判断である。
- **`/fixpr` の通し試験（設計書 7.2 節）:** 実装 PR 自身でマージ前に実施する。
  - 理由: 実装 PR を開いた後、マージ前に、ファイル変更を伴う `valid` スレッド 1 件以上に対して Claude Code で `/fixpr` を 1 回実行して記録すれば、不要な PR 番号を消費せず、本ブランチの新しい `fixpr.md` の Phase 4・Phase 4.5 の実動作をそのまま確かめられる。
  - 採らなかった案: 実装ブランチから一時的な検証用 PR を別に作成して閉じる案、マージ後の通常 PR に委ねる案。
  - 人が選んだ。
  - ADR: なし。本タスクの検証手順の選択で、ほかのタスクを縛らない。
- **フェーズ・PR 構成と自動送信:** 2 フェーズ・1 PR 構成（自動送信は `hold`）とする。
  - 理由: 設計書 8 章 1 項（各ハーネスの対話モードでの前提の確かめ）と 2 項（`chief` 対応の issue 作成）は人の操作を要し、前提が崩れれば設計書の修正が必要になる関門である。これらをフェーズ 1、文書変更と PR 作成前ゲートをフェーズ 2 に分け、設計書 8 章のとおり 1 本の PR にまとめる。フェーズ 1 は `/runplan` の外での人の操作を伴うため、PR マーカーの自動送信は `hold` とする。また、複数ハーネスの対話操作や作成済み PR を必要とする 7.2 節の実地検証は、`/runplan` とのデッドロックを避けるため、PR 作成後・マージ前の人の確認事項（`/runpr` の機械的なチェック対象外であり、レビュー観点と 7.1 節で人が確認する）として分離する。
  - 採らなかった案: 単一フェーズ構成にする案、前提の確かめと issue 作成が完了するまで計画書作成を止める案。
  - 人が選んだ。
  - ADR: なし。本タスクのフェーズ分割と準備の進め方であり、ほかのタスクを縛らない。
- **Final report に足す停止の名前（英語）とガイドの案内先:**
  - 停止の名前は、設計書 4 章の例に沿い、Phase 4（AC-07）を `stopped: finish was interrupted or its result could not be read`、Phase 4.5 の 30 分上限超過（AC-13）を `stopped: a Phase 4.5 command exceeded 30 minutes`、Phase 4.5 の外からの停止（AC-14）を `stopped: a Phase 4.5 command was interrupted` とする。
  - ガイドの案内先は 1.1 節で確認した `docs/dev/guides/fixprguard_guide.md` の `5. サブコマンド`（`finish` の節の「制限時間と時間切れ」5 項）および `8. 止まったときの対処`（表の `git-failed` の行）とする。
  - ADR: なし。`/fixpr` の報告文言と既存ガイドへの参照であり、本タスク内で閉じる。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 前提の確かめと `chief` 対応 issue の準備

本フェーズは設計書 8 章の 1–2 項に対応し、計画書 PR マージ後に `/runpr` が作成した実装用機能ブランチ上で人が実施する。結果を 7.1 節に記入し、フェーズ 1 のチェックボックスを `[x]` にして同ブランチへコミットし、作業ツリーをクリーンにしてから `/runplan 0146` を起動する。

**`/runplan` の停止規則:** フェーズ 1（ステップ 1-1・1-2）のチェックボックスが 1 つでも未完了の状態で `/runplan 0146` が起動された場合、`/runplan` はフェーズ 1 もフェーズ 2 も実行せず直ちに停止し、人がフェーズ 1 を完了してコミットするよう案内する（`gh issue create` を実行したり、非対話の計測でステップ 1-1 を代替したりしない）。

#### ステップ 1-1: 対話モードでの前提の確かめと手動停止操作の確認

- **変更対象ファイル:** `docs/tasks/0146_fixpr_finish_background/03_implementation_plan.md`（7.1 節への記録および本ステップのチェック更新）
- **作業内容:**
  - [x] OpenCode と Antigravity の対話モード（pane）で、2 分を超えるバックグラウンドの `sleep` コマンドを実行し、エージェントの応答が終わった後に終わりの通知で応答が再開することと、待つ間の `herdr agent list` の表示を確かめる（設計書 8 章 1 項）。
  - [x] OpenCode の対話モードで `timeout: 1800000` を渡したバックグラウンドの `sleep 1900` が 30 分で止められ、`Command timed out` が示されることを確かめる（設計書 3.4 節・8 章 1 項）。
  - [x] Claude Code・OpenCode・Antigravity のそれぞれで、利用者がバックグラウンドのコマンドを 1 つだけ止める画面操作の有無と、止めたときにセッションが受け取る通知を確かめる（設計書 3.4 節・8 章 1 項）。
  - [x] すべての観測結果（実施日・ハーネスの版・試験の方法・結果）を本計画書 7.1 節に記入する。
    - **前提が崩れた場合**（対話モードで再開しない、バックグラウンド実行に有限の制限時間がある、または OpenCode の `timeout: 1800000` が 30 分で止めない）: ここで実装を止め、フェーズ 2 のコミットは作らない。`02_architecture.md`（および必要なら本計画書）を**別の PR** で `draft` に戻して改訂し、`/runpr` で再承認・`main` へマージした後に、新しい `origin/main` から実装ブランチを切り直して再開する（`requirements_process.md`「Editing an approved document」）。
    - **前提が成り立っている場合:** 本ステップで確定した画面操作と手動停止時の通知表示（実施日・ハーネスの版・方法を含む）は、ステップ 2-1 で各アダプタに反映するとともに、`02_architecture.md` 1.2 節・3.4 節へ決定の変更として反映する。
- **完了条件:** 設計書 8 章 1 項の全項目が実測・記録され、設計書 3.4 節の前提が崩れていないこと（崩れた場合は別 PR で設計書を改訂・再承認・マージ済みであること）。

#### ステップ 1-2: `chief` 対応の issue 作成と番号の記録

- **変更対象ファイル:** `docs/tasks/0146_fixpr_finish_background/03_implementation_plan.md`（7.1 節への issue 番号の記録および本ステップのチェック更新）
- **作業内容:**
  - [x] 待っている `/fixpr` の pane を `chief` が作業中と示し、人が選ぶ送信およびコンフリクトの自動送信（`/mergemain`）を行わないようにするための issue を GitHub 上に作成する（設計書 1 章「設計の際に決めたこと」、5 章、8 章 2 項）。
  - [x] 作成した issue 番号を本計画書 7.1 節に記録し、フェーズ 1 のチェックボックスを `[x]` にして実装用機能ブランチへコミットする。
- **完了条件:** `chief` 対応の issue 番号が 7.1 節に記録され、フェーズ 1 の全チェックボックスが `[x]` としてコミットされ、作業ツリーがクリーンであること。

### フェーズ 2: 文書変更と PR 作成前ゲート

フェーズ 1 の完了コミットを前提とし、`/runplan 0146` が設計書 8 章の 3–7 項（うち PR 作成前ゲートまで）の順に実施する。

#### ステップ 2-1: ハーネス文書への抽象操作 `long-run` の追加と設計書の更新

- **変更対象ファイル:** `.claude/commands/_lib/harness.md`、`.claude/commands/_lib/harness-claude.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/tasks/0146_fixpr_finish_background/02_architecture.md`
- **作業内容:**
  - [x] `harness.md` の操作数の記述 4 箇所（1.1 節）を「10」から「11」に更新し、「Abstract Operation Catalog」に 11 番目の操作 `long-run` と設計書 3.2 節の契約（入力・結果の 3 種類・規則 1–9、`fixpr.md:53` の例外の範囲）を追記する。あわせて「OpenCode Fallback Rules」に 11 項（設計書 3.4 節とステップ 1-1 の観測結果）を追加する。
  - [x] `harness-claude.md` の操作数の記述 2 箇所（1.1 節）を「10」から「11」に更新し、`## 11. long-run` に設計書 3.4 節の実現内容（`run_in_background`、`timer-wait`、`ToolSearch` 経由の `TaskStop`、ステップ 1-1 の手動停止操作・通知表示）を追加する。
  - [x] `harness-antigravity.md` の操作数の記述 2 箇所（1.1 節）を「10」から「11」に更新し、「Sandbox Elevation Rules」の規則 1・3・4 に設計書 3.4 節の例外（`.git` の置き場所に応じた事前昇格表、`; echo $?` 部分の連結・形状規則の例外）を追記する。あわせて `## 11. long-run` を追加し、設計書 3.4 節の実現内容（`WaitMsBeforeAsync: 500`、その場返却時のタイマー不要、`schedule`、`manage_task` の `status` / `kill`、30 分の `idle` 通知での待機継続、ステップ 1-1 の手動停止操作・通知表示〔規則 9 の 2〕、セッション停止を止める方法として示さないこと）を記述する。既存の Phase 6 の `gh --json ... body` リダイレクトには触れない。
  - [x] 3 ハーネス共通で、バックグラウンドのコマンドを 1 つだけ止める画面操作が存在しないハーネスについては、規則 7 の応答に「止める方法がない」と書く分岐を明記する（設計書 8 章 1 項）。
  - [x] ステップ 1-1 で確定した手動停止操作と通知表示（実施日・ハーネスの版・試験の方法を含む）を `02_architecture.md` の 1.2 節（AC-10 の項目 4 の記録）および 3.4 節の表へ反映する。これは規則 9 の 2 の判定指標や利用者の停止手段を確定・変更する決定の変更に当たるため、`/runplan` のセッション中の再承認（`requirements_process.md`「Editing an approved document」の Session re-approval。人の明示的な承認を得てステータス `approved` を維持し、概要章の `実装の際に決めたこと` と変更履歴に記録する）を経て反映する。
  - [x] 1.1 節で確認した `02_architecture.md` 1.1・3.5 節の移動済みテストファイルパス（`cmd/yt2column/` → `internal/devguard/`）を、編集上の訂正（ステータス `approved` 維持、コミットメッセージに `Editorial correction:` 行を記録）として同期する。
- **完了条件:** 3 つのハーネス文書に操作数「10」の残存がなく、設計書 3.2・3.4 節とステップ 1-1 の結果が漏れなく反映され、`02_architecture.md` の 1.2・3.4 節のセッション中の再承認と 1.1・3.5 節の編集上の訂正が記録され、`make doc-guard` が通ること。

#### ステップ 2-2: `local-cli-review.md` への `LONG_RUN_CAP` の追加

- **変更対象ファイル:** `.claude/commands/_lib/local-cli-review.md`
- **作業内容:**
  - [x] 「Inputs the calling command must supply」に任意の入力 `**LONG_RUN_CAP**` を追加する（既存の `**GUARD**` の宣言と順序を崩さない）。
  - [x] 設計書 3.3 節のとおり、`LONG_RUN_CAP` が渡された場合の実行手順を次の各ステップに追記する。step 2 では CodeRabbit CLI から `> "<scratchpad>/coderabbit-<BASE>.txt"` の振り分けを除いて `long-run` で実行し、`capped`/`interrupted` のみ例外として停止する（`finished` で終了コードが非 0 の場合は現行規則どおり `none` で継続する）。step 5 ではビルドチェックの 3 ターゲットを 1 つずつ `long-run` で実行し、修正の `git commit` は `git add` を前の別 `shell-run` に分離したうえで `git commit -F <file>` を `long-run` で実行する。step 7 では記録の `git commit --allow-empty -F <file>` を `long-run` で実行する。`finished` 時は実行ごとのディレクトリの `stdout`・`stderr` から出力を読んで現行規則を適用し、steps 1・5・6・7 の `GUARD` 実行および `GUARD` から commit までの規則は維持する。`LONG_RUN_CAP` を渡さない呼び出し元の振る舞いは変えない。
  - [x] `capped`・`interrupted` で停止したときは手順と呼び出し元を直ちに止めて以後の git を実行せず、commit の数は数えないこと（呼び出し元が数える）、および step 8（`SUMMARY`）にコマンド名（ビルドチェックはターゲット名を含む）・種類・実行ごとのディレクトリ・止める操作の成否を返すことを記述する。
- **完了条件:** 設計書 3.3 節の内容が step 2・5・7・8 と入力一覧に反映され、`TestLocalReviewGuard` を含む `make doc-guard` が通ること。

#### ステップ 2-3: `fixpr.md` の Phase 4・Phase 4.5・Final report の更新

- **変更対象ファイル:** `.claude/commands/fixpr.md`
- **作業内容:**
  - [x] Phase 4 の 1 項の `fixprguard finish` 呼び出しの直前に、上限（CAP、設計書 3.2 節）`none` の `long-run` で実行する指示（終了コード `2` 後の `--body-file` なし再実行も新しい `long-run` で実行する旨を含む）を追加する。コードブロック内の `fixprguard finish ...` の行とメンション確認は変えない。
  - [x] Phase 4 の 1 項の出力読み取り後の手順には、設計書 4.1 節の AC-07 の停止と案内だけを追加し、既存の成功・停止・終了コード `2`・push の手順は変えない（AC-05）。対象は `interrupted`、終了コード `0`/`1` での JSON 読み取り不可、終了コード `0`/`1`/`2` 以外である。`interrupted` では commit の有無を比べず、`finished` での失敗では現行規則で比べる。片付けはしない。案内先は `docs/dev/guides/fixprguard_guide.md` の `5. サブコマンド`（`finish` の節「制限時間と時間切れ」5 項）および `8. 止まったときの対処`（表の `git-failed` の行）とし、基準値の commit と実行ごとのディレクトリを示す。
  - [x] Phase 4.5 の 2 項で `**LONG_RUN_CAP**` = 30 minutes を渡すように追記する（`**GUARD** = the \`fixprguard check\` call above` とその直後の `**` の組を崩さず `TestLocalReviewGuard` を維持する）。4 項の README 同期 commit は、stage を前の別 `shell-run` で行い、`git commit -F <file>` を上限（CAP）30 分の `long-run` で実行するよう更新する（`git commit -m` や `git add -A` は使わない）。この実行が `capped`・`interrupted` になった場合も、`local-cli-review.md` 内のコマンドと同様に Phase 4.5「Stops」へ進み、5 項（`push-review`）へ進まずに `git commit` 停止の要素を報告する手順にする。
  - [x] Phase 4.5 の「Stops」と Final report の 1・7・10 項を更新する。1 項には 1.2 節の英語停止ラベル 3 つ（Phase 4 用 1 つ、Phase 4.5 用 2 つ）を追加する。7 項には設計書 4.1 節（Phase 4 AC-07 停止の 1〜5 要素）と 4.2 節（Phase 4.5 `capped`/`interrupted` 停止の要素：コマンド名・種類・実行ごとのディレクトリ・停止操作失敗時の案内、`git commit` の「少なくとも」数え方・最後の `check` の `head`・`git log <head>..HEAD` と `git status` の確認案内・プロセス確認のガイド参照、ビルドチェック中断時の未コミット変更と子孫プロセス確認）を記述する。10 項には Phase 4.5 停止時の未レビュー範囲を漏れなく記述する。
- **完了条件:** 設計書 4.1–4.2 節と AC-01〜AC-09・AC-12〜AC-14 が満たされ、`make doc-guard`（`TestFixprguardCallSites`、`TestDocumentedInvocationsParse`、`TestRemovedCommandLiterals`、`TestLocalReviewGuard`、`TestFixprBuildChecksMatchTool`、`TestFixprDocContract`、`TestPostingPathsCheckMention`、`TestPostingCommandsInventory`、`TestSettingsAllowsOnlyVettedCommands`）がすべて通ること。

#### ステップ 2-4: `chief_guide.md` への注意書きの追加

- **変更対象ファイル:** `docs/dev/guides/chief_guide.md`
- **作業内容:**
  - [x] `## 8. 既知の制限` に次の内容を追記する（設計書 1 章・3.1 節・5 章）。`/fixpr` が `long-run` でバックグラウンドのコマンドを待っている間、Herdr が応答終了後の pane を待機中（`done` / `idle`）と示すため `chief` からも待機中に見えること、人が送信を選んだりコンフリクトの自動送信（`/mergemain`）が走ったりすると待っている会話が消えること（`chief_guide.md` 3.1 節の自動送信条件と設計書 5 章の該当場面を含む）、送信前に pane を確かめること、および追跡する issue 番号（7.1 節の記録）である。
- **完了条件:** 追記内容を設計書 1.2 節・5 章、ステップ 1-1 の Herdr 観測結果、`chief_guide.md:135` の自動送信条件、およびステップ 1-2 の実 issue 番号と照合して一致を確認し、`TestGuideProtocolMatchesTool` を含む `make doc-guard` が通ること。

#### ステップ 2-5: ゲート確認と AC-05 の差分記録

- **変更対象ファイル:** `docs/tasks/0146_fixpr_finish_background/03_implementation_plan.md`（7 章の `Diff record (AC-05)` への記録のみ）
- **作業内容:**
  - [x] `make test`、`make lint`、`make doc-guard` を実行し、すべて通ることを確かめる。
  - [x] `requirements_process.md` §4「`diff` verification」の固定コマンドで `.claude/commands/fixpr.md` の差分を取得し、7 章の `Diff record (AC-05)` に記録して、Phase 4 の出力読み取り後の差分が AC-07 の追加に限られることを確認する。
- **完了条件:** グリーンゲートと `make doc-guard` が通り、`Diff record (AC-05)` が本計画書に記録・コミットされていること。

### PR-1 作成ポイント: long-run operation and /fixpr long-command handling

**対象ステップ**: 1-1 / 1-2 / 2-1 / 2-2 / 2-3 / 2-4 / 2-5

**推奨タイトル**: `feat(0146): /fixpr の長いコマンドを呼び出し元の制限時間に止められない形で実行する`

**レビュー観点**: 抽象操作 `long-run` の結果 3 種類の判定順と各アダプタの実現・Antigravity 昇格例外が設計書どおりか / `fixpr.md` Phase 4 の出力読み取り後の差分が AC-07 の追加に限られ `interrupted` 時に commit 比較を行わないか / `local-cli-review.md` の `LONG_RUN_CAP` と Phase 4.5 の README 同期 commit が `GUARD` 配線と「Stops」規則を保っているか / `chief_guide.md` の注意書きと `02_architecture.md` の更新（1.2・3.4 節の再承認と 1.1・3.5 節の編集上の訂正）が根拠と一致しており、マージ前に 7.1 節の M3 実地検証記録（3 ハーネス `sleep` 試験・`/fixpr` 通し試験）が揃っているか

**実装モデル要件**: standard+high-review

**判定理由**: フェーズ 1（ステップ 1-1・1-2）は `/runplan` の外で人が行うため、前提の確かめ自体は `/runplan` に `high` を要しない。一方、設計書 8 章のとおり 1 本の PR にまとめたフェーズ 2 のうち、ステップ 2-1・2-2・2-3 は高リスクで複雑な状態判定と停止・回復フロー（`long-run` の 3 種類の判定順と Antigravity の事前昇格例外、`local-cli-review.md` の `LONG_RUN_CAP` 停止例外と `GUARD` 不変条件、`fixpr.md` Phase 4 の AC-05・AC-07 と Phase 4.5 の停止処理）に当たる。上位より軽いモデルでは、AC-05 の差分境界の逸脱、`interrupted` 時と `finished` 時の commit 比較の有無の取り違え、結果判定の優先順の逆転、`local-cli-review.md` で `capped`・`interrupted` を `none` 継続に丸める誤りや `GUARD` 順序の破綻、または Antigravity の事前昇格の切り分け漏れを起こすおそれがあるため

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1292
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 完了）:** ステップ 1-1・1-2 が実装用機能ブランチ上で完了・コミットされ、対話モードでの前提の確かめ結果と `chief` 対応の issue 番号が 7.1 節に記録されている。設計書の改訂が不要であること（前提が崩れた場合は別 PR で設計書を改訂・再承認・`main` へマージ済みであること）が確定している。
- **M2（フェーズ 2 完了・実装 PR 作成）:** ステップ 2-1〜2-5 が完了し、`make test`・`make lint`・`make doc-guard` が通り、`Diff record (AC-05)` の記録・確認を終えて実装 PR が開かれている。
- **M3（マージ前実地検証完了・人手確認）:** PR 作成後・マージ前に、設計書 7.2 節の 3 ハーネス `sleep` 3 種類試験（`finished`・`capped`・`interrupted`）と、実装 PR 自身を使った Claude Code での `/fixpr` 通し試験（ファイル変更を伴う `valid` スレッド 1 件以上を対象とし、Phase 4 `finish`→`push` と Phase 4.5 `LONG_RUN_CAP` の両方を確認）を人手で実施し、結果を 7.1 節に記録している。`/runpr` は M3 を機械的には検査しないため、PR の説明（レビュー観点）にマージ前確認事項として明示し、人が 7.1 節の記録と必要な再確認（`fixpr.md` 更新時の `Diff record (AC-05)` 再確認・文書更新時の `make doc-guard`）を終えたうえでマージを判断する。

### 3.2. PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 2-1 / 2-2 / 2-3 / 2-4 / 2-5 | 前提の確かめと `chief` 対応 issue 準備、`long-run` 抽象操作と各アダプタの追加、`local-cli-review.md` の `LONG_RUN_CAP`、`fixpr.md` Phase 4・4.5・Final report の更新、`chief_guide.md` の注意書き、`02_architecture.md` の更新（1.2・3.4 節の再承認と 1.1・3.5 節の編集上の訂正）、ゲート確認と AC-05 差分記録 | standard+high-review | hold |

## 4. テスト戦略 (Test Strategy)

- **ユニットテスト・文書ガードテスト:** Go のコードは変更しないため、新しいユニットテストおよび新しい文書テストは追加しない（設計書 7.1 節、`CLAUDE.md`「Testing Strategy」）。テストヘルパーファイル（`testutil/`、`test_helpers*.go`）も追加しない（`test_organization.md`）。`make test`・`make lint`・`make doc-guard` で 1.1 節に挙げた既存ガードテストがすべて通ることを確かめる。
- **差分検証（`diff`）:** AC-05 は一時スクリプトを使わず、`requirements_process.md` §4「`diff` verification」の記録した差分の読み取りで確かめる（比べるパスは `.claude/commands/fixpr.md`）。
- **統合・実地検証（`manual`）:**
  - フェーズ 1（ステップ 1-1）: 対話モードでの通知再開・Herdr 表示・OpenCode 30 分停止・3 ハーネスの手動停止操作の実測。
  - PR 作成後・マージ前（M3、設計書 7.2 節）:
    1. Claude Code・OpenCode・Antigravity の各ハーネスで、更新後の手順どおりに `sleep` を使って `long-run` の 3 種類（`finished`・`capped`・`interrupted`。Antigravity の `finished` はその場返却とバックグラウンドの task になる場合の両方、`capped` は試験時のみ CAP を数分に短縮、`interrupted` は別端末からのシグナル送信）を確かめる。
    2. 本タスクの実装 PR 自身に対し、ファイル変更を伴う `valid` スレッド（レビュー指摘、または `isseis` が確認用に立てた 1 件のスレッド）を 1 件以上用意し、Claude Code で `/fixpr` を 1 回実行して Phase 4 の `finish` がバックグラウンド実行→終了通知→`push` に進むことと、Phase 4.5 が `LONG_RUN_CAP` = 30 分の `long-run` で動作すること（AC-12）を確かめる。
- **後方互換性:** `fixprguard` の CLI 契約・プロトコル番号、`.claude/commands/runpr.md`、`.claude/settings.json`、`LONG_RUN_CAP` を渡さない `local-cli-review.md` の呼び出し元はいずれも変えず、既存テストと PR レビューで確かめる。

## 5. リスク管理 (Risk Management)

- **ステップ 1-1 でハーネスの前提が崩れるリスク:** 対話モードで通知再開しない、バックグラウンド実行に有限の制限時間がある、または OpenCode の `timeout: 1800000` が 30 分で止めないことが分かった場合は、フェーズ 2 のコミットを作らず実装を止め、別の PR で `02_architecture.md` を `draft` に戻して設計し直し、`/runpr` で再承認・`main` マージしたうえで実装を再開する（設計書 8 章 1 項）。
- **`Diff record (AC-05)` の差分が大きくなるリスク:** `.claude/commands/fixpr.md` 全体の差分が読み切れない量になった場合は、出力を切り詰めず、`requirements_process.md` §4「Output too long to read」に従って一時スクリプト（`_checks/`）への切り替えを決定の変更として人に確認する。
- **M3 のマージ前実地検証が飛ばされるリスク:** `/runpr` の `PRE_MERGE` は `Diff record (AC-05)` のみを機械的に再確認し、M3（3 ハーネス `sleep` 試験と `/fixpr` 通し試験）の記録有無は検査しない。PR-1 のレビュー観点と 9 章にマージ前確認事項として明示し、人が `/runpr` のマージ確認で承認する前に 7.1 節の記録を確かめる。
- **実装 PR 上での `/fixpr` 通し試験による差分変化のリスク:** 通し試験の修正コミットで `.claude/commands/fixpr.md` を更新した場合はマージ前に `Diff record (AC-05)` を再記録・再確認し、計画書または文書を更新した場合は `make doc-guard` を再実行する。
- **Claude Code の Phase 4.5 `coderabbit review` での許可確認:** `.claude/settings.json` を変えない決定（1.2 節）により、`; echo $? > ...` の部分で許可確認が出うるが、信頼の境界を保つため既知の挙動として受け入れる。
- **`chief` の待機中表示と自動送信の残余リスク:** 本タスクでは `chief_guide.md` への注意書きにとどめ、根本対応はステップ 1-2 で作成する issue で追跡する（要件書 4.2 節、設計書 5 章）。

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 2-1 / 2-2 / 2-3 / 2-4 / 2-5）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

**ラベル:** `test`・`static`・`diff`・`manual` は `requirements_process.md` §4 に従う。本タスクは Go コードを変更せず、開発コマンド文書（`.claude/commands/`）とガイドの自然言語による手順記述を変更するため、`CLAUDE.md`「Testing Strategy」（文書のテストは値・構造・実行できる例だけを確かめ、文の意味は PR レビューで読む）および設計書 7.1・7.4 節に従い、手順の文言の妥当性と実地試験は `manual` とし、信頼の境界の呼び出し契約と `diff` 条件は既存の `static` ガードおよび `diff` 記録で確かめる。

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 制限時間を掛けない方法があるハーネスではその方法で `finish` を実行する | `manual` | PR レビューで設計書 1.2 節の記録、各アダプタの `11. long-run`、`fixpr.md` Phase 4 を読み、7.1 節のステップ 1-1 記録とマージ前 `/fixpr` 通し試験の記録を確認する | 1-1, 2-1, 2-3 |
| AC-01 | （同上。`fixprguard finish` 呼び出し契約の維持） | `static` | 既存の `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`、`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse` | 2-3, 2-5 |
| AC-02 | 制限時間を掛けない方法がないハーネスでは最長の制限時間で実行する | `manual` | 設計書 1.2 節・3.4 節およびステップ 1-1 の結果により 3 ハーネスとも AC-01 に当たることを PR レビューで確認し、`harness.md` 規則 2 に AC-02 向けのフォールバック契約があることを読む | 1-1, 2-1 |
| AC-03 | バックグラウンドに移されても止まらず、終わりを待って AC-05 どおり読む | `manual` | PR レビューで `harness.md` `long-run` 規則 5・各アダプタを読み、7.1 節の対話モード再開記録とマージ前 `finished` 試験・`/fixpr` 通し試験の記録を確認する | 1-1, 2-1, 2-3 |
| AC-04 | `finish` が終わるまで待つこと以外（作業ツリー・git・GitHub の変更、次手順）をしない | `manual` | PR レビューで `harness.md` `long-run` 規則 6–7 と `fixpr.md` Phase 4 を読み、7.1 節のマージ前実地試験記録を確認する | 2-1, 2-3 |
| AC-05 | `fixpr.md` Phase 4 の出力読み取り後の手順の差分が AC-07 の追加に限られる | `diff` | `Diff record (AC-05)`（記録した差分の読み取り。比べるパスは `.claude/commands/fixpr.md`） | 2-3, 2-5 |
| AC-05 | （同上。Phase 4 の呼び出し・件名・メンション確認契約の維持） | `static` | 既存の `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`、`internal/devguard/fixpr_docs_test.go::TestFixprDocContract`、`internal/devguard/review_mention_docs_test.go::TestPostingPathsCheckMention`、`internal/devguard/review_mention_docs_test.go::TestPostingCommandsInventory`、`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse` | 2-3, 2-5 |
| AC-06 | `finish` を待つ時間に `/fixpr` 自身の上限を持たない | `manual` | PR レビューで `harness.md` 規則 8（CAP `none`）と `fixpr.md` Phase 4（CAP `none` 指定）を読む | 2-1, 2-3 |
| AC-07 | 外から止められた・終了コード不明・JSON 読めない・想定外終了コード時に Phase 4 で停止し、ガイドの節の見出しを含む最終報告を出す | `manual` | PR レビューで `fixpr.md` Phase 4・Final report を読み、案内先が `docs/dev/guides/fixprguard_guide.md` の `5. サブコマンド`（`finish` の節の「制限時間と時間切れ」5 項）および `8. 止まったときの対処`（表の `git-failed` の行）と一致することと、7.1 節のマージ前 `interrupted` 試験記録を確認する | 2-1, 2-3 |
| AC-08 | AC-07 で止まった後に自分で片付け（`git reset` 等）をしない | `manual` | PR レビューで `fixpr.md` Phase 4 の停止手順が作業ツリーと git の状態を変えずに残すこと、および `interrupted` 時に commit 比較を行わないことを読む | 2-3 |
| AC-09 | `/runpr` から呼ばれた `/fixpr` が AC-07 で止まったとき `/runpr` も停止する | `manual` | PR レビューで、`fixpr.md` Phase 4 の AC-07 停止がラウンドを完走せず停止・報告すること、および `.claude/commands/runpr.md:572-576`（「When `fixpr` stops」）が変更されておらずあらゆる `/fixpr` 停止をそのまま停止として扱うことを確認する | 2-3 |
| AC-10 | `02_architecture.md` に 3 ハーネスの 5 点の実測記録（日付・版・方法）がある | `manual` | PR レビューで `02_architecture.md` 1.2 節の記録（承認済みおよびステップ 2-1 でセッション中の再承認を経て追記したステップ 1-1 の手動停止時の通知記録〔日付・ハーネスの版・方法〕）と 7.1 節の記録を確認する | 1-1, 2-1 |
| AC-11 | AC-02 に当たるハーネスがある場合の文書記載 | `manual` | ステップ 1-1 の結果と設計書 3.4 節により 3 ハーネスとも AC-01 に当たり AC-02 該当がないことを PR レビューで確認する（ステップ 1-1 で AC-02 に当たると判明した場合は設計書改訂時に記載を追加する） | 1-1 |
| AC-12 | Phase 4.5 の 3 対象コマンドが AC-01〜AC-04 と同様に扱われ、結果を現行規則で読む | `manual` | PR レビューで `local-cli-review.md` の `LONG_RUN_CAP` と `fixpr.md` Phase 4.5 を読み、7.1 節のマージ前 `finished` 試験・`/fixpr` 通し試験の記録を確認する | 2-1, 2-2, 2-3 |
| AC-12 | （同上。GUARD 配線・禁止リテラル・build checks 契約の維持） | `static` | 既存の `internal/devguard/fixpr_docs_test.go::TestLocalReviewGuard`、`internal/devguard/fixpr_docs_test.go::TestRemovedCommandLiterals`、`internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`、`internal/devguard/fixpr_docs_test.go::TestFixprBuildChecksMatchTool` | 2-2, 2-3, 2-5 |
| AC-13 | Phase 4.5 の対象コマンドが 30 分を超えたら停止し、現行「Stops」規則で止まって報告する（`git commit` 時は「少なくとも」数え方とフック・commit 確認案内を含む） | `manual` | PR レビューで `harness.md` 規則 8、`local-cli-review.md` の `capped` 停止、`fixpr.md` Phase 4.5「Stops」・Final report を読み、7.1 節の OpenCode 30 分停止記録とマージ前 3 ハーネス `capped` 試験記録を確認する | 1-1, 2-1, 2-2, 2-3 |
| AC-14 | Phase 4.5 の対象コマンドが外から止められたときも AC-13 と同様に停止・報告する | `manual` | PR レビューで `local-cli-review.md` の `interrupted` 停止と `fixpr.md` Phase 4.5「Stops」・Final report を読み、7.1 節のマージ前 3 ハーネス `interrupted` 試験記録を確認する | 2-1, 2-2, 2-3 |
| 要件書 4.1 節 | 通常実行で足される遅れがコマンドの終わりを知るまでの遅れだけである | `manual` | PR レビューで `harness.md` 規則 4・各アダプタ `11. long-run` が余分な待機やポーリングを足していないことを確認する | 2-1 |

Diff record (AC-05):

- Compared paths: `.claude/commands/fixpr.md`

- Merge-base: `041d1cc33f10e27994f868aba1a67da2d47ecb45`
- Compared commit: `865029e957727331c6294cd39efcdf40e1ff83f6`

Path diff:

````text
diff --git a/.claude/commands/fixpr.md b/.claude/commands/fixpr.md
index 601c15b95b266cdc7702fceae4496c7f97d799bb..d513a84d816aaeaf5ee902cf48bb7d4a32546d25 100644
--- a/.claude/commands/fixpr.md
+++ b/.claude/commands/fixpr.md
@@ -50,7 +50,9 @@ GitHub. Its subcommands, outputs, and stop kinds are in
 - Before Phase 1, check `command -v fixprguard`. If it finds nothing, stop and
   tell the user to run `make install-fixprguard` from an up-to-date `main`; do
   not continue without the tool.
-- Run every `fixprguard` call yourself, as written below. Never replace one with
+- Run every `fixprguard` call yourself, as written below (the `long-run`
+  operation adds only its output redirection and exit-status write to a
+  `finish` call: `_lib/harness.md`, "The `long-run` contract", rule 1). Never replace one with
   a `gh` or `git` command, and never fetch review-thread comments any other way:
   no `gh api graphql` query of review threads, no `gh pr view --comments`, no
   opening a thread URL.
@@ -853,6 +855,13 @@ on the remote branch (not the pre-fix revision).
    report, and run `finish` without `--body-file`. With no item left, there is
    no file to check: skip the check.

+   Run every `finish` call of this step (the re-run after exit code `2`
+   below included) with the `long-run` operation of `_lib/harness.md` ("The
+   `long-run` contract"), with CAP `none`, and wait until it ends. The calls
+   below are the COMMAND, written as they are. On `finished`, read `stdout` as
+   `finish`'s output and, wherever this step reads its standard error, read
+   `stderr`; the exit status is the one `long-run` returns.
+
    Run the build checks and commit, without `--body-file` when there is no
    body file:

@@ -890,6 +899,27 @@ on the remote branch (not the pre-fix revision).
      without `--body-file`, so one rejected correction does not stop the
      round's fixes. An exit code `2` of a call without `--body-file` is a
      stop.
+   - **`finish` interrupted or unreadable.** Stop, with the name
+     `stopped: finish was interrupted or its result could not be read`, when
+     `long-run` returns `interrupted`; when it returns `finished` with exit
+     code `0` or `1` and `stdout` is not readable as JSON; or when it returns
+     `finished` with an exit code other than `0`, `1`, or `2`. Run no push,
+     no Phase 4.5, 5, or 6; run no `git reset`, no unstaging, and no other
+     cleanup; leave the work tree and git as they are. For `finished`, the
+     `finish` process has ended, so tell whether a commit was made as the
+     first bullet above says (`git log -1 --format=%s` and HEAD against the
+     baseline's commit). For `interrupted`, do not make that comparison: the
+     `make`, `git`, and `git commit` hook processes that `finish` started
+     can still be running and can create a commit right after one is
+     reported absent. Report: the stop's name and the condition that matched
+     (which `interrupted` reason, the output that could not be read, or the
+     exit code); that those processes may remain and may later stage or
+     commit (a harness that stopped only `finish`'s own process does not stop
+     them); that before the next `/fixpr` the user must follow the guide's
+     checks and cleanup: `docs/dev/guides/fixprguard_guide.md`, chapter 5,
+     the `finish` section, "制限時間と時間切れ" (item 5), and chapter 8, the
+     `git-failed` row; the baseline's commit (to compare with); and the
+     per-run directory, whose `stderr` may hold `finish`'s diagnostic.
 2. Only if a commit was made, push it:

    ```
@@ -942,13 +972,14 @@ and `commits` (the commits after `commitSha`). Keep the output of the last
 `check` that passed, the procedure's GUARD runs included. Keep two counts of
 the `git commit` calls you make in this phase that succeed: the total since
 step 1, and the number since the last passing `check`. A `git commit` that
-timed out or ended by a signal may or may not have made a commit: count it
-as "at least".
+timed out, ended by a signal, or came back `capped` or `interrupted` from a
+`long-run` may or may not have made a commit: count it as "at least".

 1. Run `check`. Take BASE from its `base`.
 2. Follow `.claude/commands/_lib/local-cli-review.md` with **BASE** = that
    value, **SCOPE** = "fixpr round", **SUMMARY** = the Final report,
-   **GUARD** = the `fixprguard check` call above, and **ROOT** = `<root>`. The
+   **GUARD** = the `fixprguard check` call above, **ROOT** = `<root>`, and
+   **LONG_RUN_CAP** = 30 minutes. The
    procedure commits what it fixes; those commits keep their own messages,
    not the Phase 4 subject, so the round count in the Convergence policy is
    unaffected.
@@ -961,9 +992,13 @@ as "at least".
 4. Run the README sync check of Phase 3 again, and act on its result the same
    way. For `translated`, run `check` once more, then stage and commit
    `README.en.md` alone, as the procedure commits its fixes, with a message
-   such as `docs: sync README.en.md with README.md`. For `stopped`, and for
-   `already in sync` or `not applicable` after a failed check, stop (below):
-   push nothing.
+   such as `docs: sync README.en.md with README.md`: stage `README.en.md` in a
+   `shell-run` of its own, write the message to a file outside the work tree,
+   and run `git commit -F <file>` as a `long-run` with CAP 30 minutes. When
+   that `long-run` returns `capped` or `interrupted`, stop (below) without
+   going on to step 5, and count the commit as "at least". For `stopped`, and
+   for `already in sync` or `not applicable` after a failed check, stop
+   (below): push nothing.
 5. Run `check` once more, with the count check of step 3, then run
    `push-review`, running nothing in between. On exit code `0`, go to
    Phase 5. The replies in Phase 5 name Phase 4's `commitSha`; they stay
@@ -971,7 +1006,9 @@ as "at least".

 **Stops.** A stop of `check`, of the GUARD, or of `push-review` (exit code
 `1`, `2`, or anything else, as "The guard tool" says), a stop of the
-procedure, a stopped README sync, and a failed count check end the phase:
+procedure (a `capped` or `interrupted` `long-run` of the procedure included),
+a stopped README sync (its `git commit` coming back `capped` or `interrupted`
+included), and a failed count check end the phase:
 run no further git (no build checks, staging, commit, or push) and no Phase 5
 or 6, and leave the work tree and the commits as they are. For a stop on the
 ignored files, also follow "Stops on the ignored files" under "The guard
@@ -994,9 +1031,37 @@ been rewritten. Build the values for the Final report from what you kept:
   comparison (`git-state-changed`, or a `git-failed` of another rule such as
   `ls-remote`) pushed nothing.
 - **Range the CLI did not review:** in the form of the procedure's
-  `Local CLI review: not run` line. When the range ends at a commit made after
+  `Local CLI review: not run` line (for a `capped` or `interrupted` CodeRabbit
+  CLI, with the kind `capped` or `interrupted`, as `_lib/local-cli-review.md`
+  says). When the range ends at a commit made after
   the last passing `check`, whose SHA you do not know, end it at that
   `check`'s `head` and add the number of commits made after it.
+- **A `capped` or `interrupted` command:** name the stop
+  `stopped: a Phase 4.5 command exceeded 30 minutes` for `capped` and
+  `stopped: a Phase 4.5 command was interrupted` for `interrupted`; the
+  command (the CodeRabbit CLI, a build check target by name, or a `git
+  commit`: which one); the kind; the per-run directory; and, for `capped`,
+  whether the stop operation failed. When it failed, say so and say that the
+  command itself may still be running: before the next `/fixpr` the user
+  checks that its process has ended, which includes the check below. For a
+  `git commit`: the last passing `check`'s `head` and the number of commits
+  of this phase that succeeded after it, with "at least" (the stopped
+  `git commit` is not in it; `0` when it stopped right after a GUARD); that a
+  hook process may remain; that the user, after the `git commit` process and
+  the hook processes have ended, looks at `git log <head>..HEAD` (a commit
+  beyond the stated number was made by the stopped `git commit` or by a hook
+  and was not verified: check it and undo it) and at `git status` (a stopped
+  `git commit` can leave staged changes or changes a hook wrote, and the next
+  `/fixpr` stops with `dirty-work-tree` until they are examined and undone or
+  committed); and, for the processes, the guide's check after a stop
+  (`docs/dev/guides/fixprguard_guide.md`, chapter 5, the `finish` section,
+  "制限時間と時間切れ"). For a build check: besides the fix, the
+  target may have written changes before it was stopped (a `make fmt`
+  formatting, for example), which join the report of "A fix left
+  uncommitted"; processes the target started may remain and write files
+  later (which ones is not known), so before the next `/fixpr` the user
+  checks that they have ended. Do not count commits again with git after the
+  stop ("Report without running git" above).
 - **The point that stopped:** Phase 4.5 step 1, 3, 4, or 5, or the
   procedure's step and the point in it (before the attempt, before the build checks, the README sync check, staging, or
   `findings --clear`), or `push-review`.
@@ -1179,7 +1244,13 @@ the user with **all** of the following — bare counts alone are not enough:
    that could not be copied when there are any),
    "stopped: the git state differs from the baseline" (`git-state-changed`,
    with its `parts`), "stopped: the README sync stopped", "stopped: the local
-   CLI review stopped" (Phase 4.5), "stopped: the Phase 4.5 comparison
+   CLI review stopped" (Phase 4.5), "stopped: finish was interrupted or its
+   result could not be read" (Phase 4), "stopped: a Phase 4.5 command exceeded
+   30 minutes", "stopped: a Phase 4.5 command was interrupted" (both Phase
+   4.5; the command, the kind, and the per-run directory follow; a `capped`
+   or `interrupted` `long-run` uses these two labels and not "stopped: the
+   README sync stopped" or "stopped: the local CLI review stopped"), "stopped:
+   the Phase 4.5 comparison
    stopped" (a stop of `check`, the GUARD, or `push-review`, or a failed
    count check; in Phase 4.5 this label is used instead of the
    `git-state-changed` one, with the `parts` added), "stopped: the process
@@ -1245,7 +1316,13 @@ the user with **all** of the following — bare counts alone are not enough:
    under "Naming an untrusted thread" or "Overriding an exclusion" and the IDs
    in `acceptNotFound`.

-7. **Stops to act on**: when the run stopped for out-of-scope changes, the
+7. **Stops to act on**: when the run stopped because `finish` was
+   interrupted or its result could not be read (Phase 4), the elements of
+   that bullet of Phase 4, step 1; when a Phase 4.5 `long-run` came back
+   `capped` or `interrupted`, the elements of "A `capped` or `interrupted`
+   command" under Phase 4.5, "Stops", together with "Unpushed commits of
+   this phase" and "The point that stopped". When the run stopped for
+   out-of-scope changes, the
    list (Phase 3.5). For every stop that leaves changes in the work tree (the
    Phase 3 migration check and the Phase 3.5 and Phase 4 stops), say that the next `/fixpr` stops with
    `dirty-work-tree` until the user examines the changes and discards or
@@ -1301,5 +1378,7 @@ the user with **all** of the following — bare counts alone are not enough:
    `_lib/local-cli-review.md`: each attempt's result with any CodeRabbit
    failure kind, the findings, and every
    range the CLI did not review (its `Local CLI review: not run` line). When
-   the Phase 4.5 comparison stopped, the range the CLI did not review as
-   Phase 4.5, "Stops", gives it.
+   the Phase 4.5 comparison stopped, or a Phase 4.5 `long-run` came back
+   `capped` or `interrupted`, the range the CLI did not review as
+   Phase 4.5, "Stops", gives it, covering every range the stop left
+   unreviewed.
````

### 7.1. 前提の確かめと実地検証の記録欄（実装時に記入）

- `chief` 対応 issue: #1290（2026-12-02 作成。ステップ 1-2）
- ステップ 1-1 の記録（2026-12-02、macOS・Darwin 25.6.0。ハーネスの版: Claude Code v2.1.334、OpenCode v2.4.3、Antigravity CLI 1.5.21）。

  **方法:** 各 pane の対話モードで、コマンドの行そのものが開始と終了の時刻（`date +%s`）をスクラッチパッドのファイルに書く形にした。止められたときは `end` が書かれないので、止められたかがハーネスの表示によらず分かる。pane の状態は、`herdr agent list` を 30 秒ごとに読んで記録した。OpenCode の通知の生成時刻は `~/.local/share/opencode/opencode.db` の `session_message` から読んだ。

  | 試験 | ハーネス | 実行したもの | 結果 |
  |---|---|---|---|
  | A1 | OpenCode | `background: true`、`timeout` なしで `sleep 150` | 止められずに 150 秒で終わった。応答を終えた状態で待ち、`↳ Shell finished`（本文 `(no output)`、`completed`）の通知で応答が自動で再開した |
  | A2 | OpenCode | `background: true`、`timeout: 1800000` で `sleep 1900` | 通知の生成時刻は `start` のちょうど 1800 秒後で、`end` は書かれなかった。通知は `state="completed"`、`Command timed out after 1800 seconds`、`Exit code: 143 (SIGTERM)` で、設計書 3.4 節の前提が成り立った |
  | B1・B2 | Antigravity | `run_command`（`WaitMsBeforeAsync` 500）で `sleep 150` | 止められずに 150 秒で終わった。承認の画面は出なかった。`Task id "<ID>" finished with result:` と `Command exited with code 0.` の通知（優先度 HIGH）で応答が自動で再開した（2 回） |
  | C1 | Antigravity | `sleep 600` を起動し、`/tasks` で選んで `k` で止める | コマンドは止まり、`end` は書かれなかった。`Task id "<ID>" was canceled with result: Tool execution was canceled`（優先度 LOW）の通知は、止めた時点では応答を再開せず、次のターンの開始時に届いた。`manage_task` の `status` は `CANCELED` を返した |
  | C2 | OpenCode | `sleep 600` を起動し、タスク管理画面で選んで `ctrl+d` で止める | コマンドは止まり、`end` は書かれなかった。`state="error"`、本文 `Shell.NotFoundError`（画面の見出しは `! Shell failed`）の通知が届いた。エージェントはこれを「コマンドが走らなかった」と誤って読んだが、`start` は書かれていた。管理画面は止めたあとも開いたままで、`Esc` で閉じると応答が再開した（通知の時点で再開したか、閉じた時点で再開したかは区別できていない） |
  | C3 | Claude Code | `run_in_background` で `sleep 600` を起動し、ステータスバーから詳細画面を開いて `x` で止める | コマンドは止まり、`end` は書かれなかった。詳細画面は自動で閉じ、応答が再開した。画面に通知の文言は表示されなかった |

  **前提の確認:** 3 ハーネスとも、バックグラウンドのコマンドの終わりの通知で、応答を終えた対話モードのセッションが自動で再開した。OpenCode の `timeout: 1800000` は 30 分ちょうどで止めた。バックグラウンド実行に有限の制限時間は見つからなかった。設計書 3.4 節の前提は崩れていない。

  **待つ間の Herdr の表示（H-06 の追確認）:** OpenCode（`w3Q:p6`）は応答を終えて待つ間 `idle`、Antigravity（`w3Q:p4`）は `done` で、`working` にならなかった。Claude Code（`w3Q:p8`）は `idle` だった。終わりの通知で `state_change_seq` は進むが、その時点の状態の値は変わらなかった。

  **手動停止の操作と、止めたときの通知:**

  | ハーネス | 1 つだけ止める画面の操作 | 止めたときにセッションが受け取る知らせ |
  |---|---|---|
  | Claude Code | ステータスバーの `1 shell` などから、カーソルキー下で選び、`Enter` で詳細画面を開き、`x` | 画面に文言は出ない。詳細画面が閉じ、応答が再開する |
  | OpenCode | カーソルキー下で `Subagents / Shell / Terminals` の画面を開き、タスクを選んで `ctrl+d` | `state="error"` と `Shell.NotFoundError`。ハーネスの制限時間による停止（`state="completed"`、`Command timed out`、終了コード 143）とは形が違う |
  | Antigravity | `/tasks` でタスク一覧を開き、タスクを選んで `k` | `was canceled`（優先度 LOW）。止めた時点では応答が再開せず、次のターンの開始時に届く。`manage_task` の `status` は `CANCELED` を返す |

  **設計への影響:**
  - Antigravity では、人が `k` で止めても、待っているエージェントは `CANCELED` を知らされず、次に動くまで待ち続ける。30 分ごとの `idle` の通知を受けたときに `manage_task` の `status` を読み、`CANCELED` なら止められたと扱う必要がある。
  - OpenCode では、利用者が止めた結果は `state="error"` の通知で、ハーネスの制限時間による停止と区別できる。
  - Claude Code では、画面に文言が出ないため、セッションは task の出力の `[killed]`（設計書 1.2 節の C3）か、`status` で止められたことを知る。
  - これらはステップ 2-1 で、設計書 1.2 節・3.4 節の変更として再承認を得て反映する。

- マージ前の 7.2 節実地検証（3 ハーネスでの `long-run` 3 種類 `sleep` 試験、実装 PR 自身での Claude Code `/fixpr` 通し試験〔Phase 4・Phase 4.5〕）の結果は、実施日・ハーネスの版とともにここへ記録する。

### 7.1.1 実地検証の結果（試験 1: 3 ハーネスの `sleep`、2026-12-03）

実施日は 2026-12-03。版は Claude Code v2.1.335、OpenCode v2.4.3（モデルは DeepSeek V4.1 Flash）。Antigravity の版は記録していない（2026-12-02 の観察は 1.5.21）。COMMAND は `sleep` で、CAP の置き換え（B の 3 分）は試験のときだけ。C′ を除き、結果の種類は期待どおりだった。C′ は `pkill -f` が包むシェルも止めたため判定項目 5 ではなく 3 で決まった手順書の誤りで、C″ でやり直した。

| ハーネス | ケース | 操作 | 結果の種類 | 判定項目 | 気づいたこと |
|---|---|---|---|---|---|
| Claude Code | A | なし | `finished` | 6 | |
| Claude Code | B | CAP 3 分 | `capped` | 1 | `TaskStop` が成功し、`status` なし |
| Claude Code | C | `sleep 601`、操作なし | `finished` | 6 | 601 秒（10 分超）でも止められずに終わった。アダプタの「バックグラウンドに時間の上限はかからない」の裏づけ |
| Claude Code | C′ | `pkill -TERM -f 'sleep 601'` | `interrupted` | 3 | 包むシェルも止まり、`status` なし。終了コード 144（理由は未確認）。手順書の誤りで、5 番目の試験にならなかった |
| Claude Code | C″ | `pkill -TERM -fx 'sleep 601'` | `interrupted` | 5 | `status` 143。通知は `completed`・終了コード 0 で、通知だけなら `finished` と読み違える形だった |
| Claude Code | D | 詳細画面の `x` | `interrupted` | 2 | task の出力は `[killed]`、終了通知は `status: killed`・`stopped by the user`。`status` なし |
| OpenCode | A | なし | `finished` | 6 | 1 回目は、待機中に実行ディレクトリを 1 回読んだ（結果への影響なし、文言は変えない）。2 回目は読まなかった |
| OpenCode | B | CAP 3 分 | `capped` | 1 | `timeout: 180000`、`Command timed out after 180 seconds`、終了コード 143、`state="completed"`、`status` なし |
| OpenCode | C | `pkill -TERM -fx 'sleep 601'` | `interrupted` | 5 | `status` 143。通知は `completed`・`(no output)` |
| OpenCode | D | `ctrl+d` | `interrupted` | 2 | `state="error"`・`Shell.NotFoundError`、`status` なし。`Esc` で画面を閉じるまでセッションが再開するかは見ていない（未確認のまま） |
| Antigravity | A | なし | `finished` | 6 | 起動の形（`WaitMsBeforeAsync`）と `git-common-dir` の読み取りは報告から確認できなかった |
| Antigravity | B | CAP 3 分 | `capped` | 1 | `WaitMsBeforeAsync: 500` で `task-9`、`schedule` 180 秒のタイマー。発火後に `status` なし・`manage_task` が `RUNNING` を読み、`kill` 成功。`list` で残りなし |
| Antigravity | C | `pkill -TERM -fx 'sleep 601'` | `interrupted` | 5 | `status` 143。通知は `Command exited with code 0.`、`manage_task` は `DONE` |
| Antigravity | D | `/tasks` で `k` | `interrupted` | 2 | 止めた直後、メイン画面に通知は出ず待機のまま。次のメッセージの先頭で `was canceled` が届き、`CANCELED` を読んだ。2026-12-02 の観察の再現 |

- Claude Code D の実測で、利用者の `x` 停止の出力の文言が分かった。`harness-claude.md` と設計書 3.4 節の「観測していない」を、この観察に合わせて直した（実測の追加で、決定の変更はない）。
- `unclear` のまま残る点: Antigravity で最後のバックグラウンドタスクを利用者が止めたあと、`idle for 30m` の通知が届くか（30 分は待っていない）。Antigravity の昇格の表（`git-common-dir`）は、試験 1 では動かしていない。
- 試験 2（Claude Code `/fixpr` 通し）の結果は、次の 7.1.2 節。

### 7.1.2 実地検証の結果（試験 2: Claude Code `/fixpr 1292` の通し、2026-12-03）

PR #1292 に、ファイル変更を伴う `valid` のスレッドを 1 件付け（`03_implementation_plan.md` の 7.1.1 節の 1 文の食い違い）、この worktree で新しい Claude Code セッションを開いて `/fixpr 1292` を実行した。人は画面を見ていないので、以下はセッションの記録（transcript）の時刻つきの呼び出しから読んだ。`/fixpr` は完走し、修正コミット `16dca523` と記録コミット `22da819e` を push して、スレッドに返信して解決した。`fixpr.md` は変わっていない（AC-05 の差分記録は取り直さない）。

- **Phase 4（`finish`、CAP `none`）:** 実行ごとのディレクトリを作業ツリーの外（`<scratchpad>/long-run.XXXXXX`）に作り、`fixprguard finish` を `run_in_background` で 1 回だけ起動した。タイマーは張っていない。起動の直後に、実行中のコマンド・実行ごとのディレクトリ・「作業ツリーに触らない」旨を表示して待機に入った。待機のあいだ（約 100 秒）、ツールの呼び出しは 1 つもなかった（AC-04）。終了通知でセッションが自動で再開し、`status`（0）と出力（`committed: true`、`commit: 16dca523…`）を読み、`fixprguard push` に進んだ。
- **Phase 4.5（CAP 30 分）:** CodeRabbit CLI と、記録コミットの `git commit --allow-empty` の 2 つが、それぞれ `run_in_background` と 30 分のタイマー（`sleep 1800` の background `Bash`）で動いた。どちらも、コマンドが先に終わり、通知で再開して、タイマーを `TaskStop` で止め（規則 8「どの出口でもタイマーを止める」）、`status`（0）を読んだ。CodeRabbit CLI は成功し指摘 0 件。GUARD（`fixprguard check`）は、各コマンドの前に動いた。
- **動かなかったもの:** ビルドチェックの `long-run`（この修正は文書だけで、`make` 系を起動する場面がなかった）、README 同期、`capped`・`interrupted` で止まる経路（AC-07・AC-13 の停止の名前）、Herdr の `done`・`idle` の表示（人は見ていない）。
- **規約からずれた点（記録のみ、文言は変えない）:** Phase 4.5 の CodeRabbit CLI の回は、コマンドとタイマーを 1 回の応答の中で並べて同時に起動した（`git commit` の回は、task の ID を得てからタイマーを張った）。`harness-claude.md` の `11. long-run` は「バックグラウンドの `Bash` が task の ID を返してから、タイマーを張る」順を定めている。Claude Code の `run_in_background` は必ず task を作るので、結果に影響はなかった。

## 8. 完了基準 (Success Criteria)

- フェーズ 1（ステップ 1-1・1-2）が完了し、対話モードでの前提の確かめ結果と `chief` 対応 issue 番号が 7.1 節に記録されている。
- 設計書 3.1 節に挙げた 6 ファイル（`harness.md`・`harness-claude.md`・`harness-antigravity.md`・`local-cli-review.md`・`fixpr.md`・`chief_guide.md`。ADR-0055 は、2026-12-03 に決定 4 の基準だけを更新した）が設計書どおりに更新され、`02_architecture.md` の更新（1.2・3.4 節のセッション中の再承認と、1.1・3.5 節の移動済みテストファイルパスの編集上の訂正）が記録されている。
- `make test`、`make lint`、`make doc-guard` がすべて通る。
- `Diff record (AC-05)` が本計画書にあり、Phase 4 の出力読み取り後の差分が AC-07 の追加に限られている。
- マージ前の実地検証として、3 ハーネスでの `long-run` 3 種類（`finished`・`capped`・`interrupted`）の `sleep` 試験と、実装 PR 自身での Claude Code `/fixpr` 通し試験（ファイル変更を伴う `valid` スレッド 1 件以上を対象とし、Phase 4・Phase 4.5 を確認）が実施され、結果が 7.1 節に記録されている。
- AC-01〜AC-14 および要件書 4.1 節がすべて確かめられている。

## 9. 次のステップ (Next Steps)

1. 本計画書の PR をレビューし、`/runpr` で承認してマージする。
2. マージ後、`/runpr` が作成した実装用機能ブランチ上で、人がフェーズ 1（ステップ 1-1 の対話モードでの前提の確かめ、ステップ 1-2 の `chief` 対応 issue 作成）を実施し、7.1 節へ記録し、フェーズ 1 のチェックボックスを `[x]` にしてコミットし、作業ツリーをクリーンにする（自動送信は `hold`）。
3. フェーズ 1 の前提が確認できたら、`/runplan 0146` でフェーズ 2（ステップ 2-1〜2-5）を実装し、グリーンゲートを通して `Diff record (AC-05)` を記録・確認したうえで実装 PR を開く。
4. 実装 PR を開いた後、**マージ前に**（`/runpr` は M3 を機械的に検査しないため、人がマージ承認前に確認する）、人が 3 ハーネスでの `long-run` 3 種類 `sleep` 試験と、ファイル変更を伴う `valid` スレッド 1 件以上に対する実装 PR 自身での Claude Code `/fixpr` 通し試験（Phase 4・Phase 4.5）を実施し、結果を 7.1 節に記録してコミット・push する。`.claude/commands/fixpr.md` を更新した場合は `Diff record (AC-05)` を再記録・再確認し、計画書または文書を更新した場合は `make doc-guard` を再実行したうえで、`/runpr` でマージする。

## 変更履歴

- 2026-12-02 承認（isseis、#1279）
