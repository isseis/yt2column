# 実装計画書：/fixpr の長いコマンドを呼び出し元の制限時間に止められない形で実行する

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-02 |
| Review date | - |
| Reviewer | - |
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

- **タスク 0144 のマージ状況（`docs/dev/guides/fixprguard_guide.md`）:** コミット `42360d6b`（#1270）で `main` にマージ済みであり、本タスクの前提（要件書 5 章）は満たされている。案内先は 5 章「サブコマンド」の `finish` の節（166 行目）の「制限時間と時間切れ」5 項（185–194 行目）と、8 章「止まったときの対処」の表の `git-failed` の行（696 行目）である。
- **ADR-0055（`docs/dev/adr/0055-harness-independent-commands.md`）:** コミット `91421390`（#1273）で論点 1（21 行目）、決定 1（31 行目）、決定 4（52–56 行目）、採らなかった案（68–71 行目）、経緯（84 行目）が更新済みである。本実装 PR では変更しない。
- **ハーネス文書:** 操作数「10」の記述は 3 ファイル計 8 箇所にある（`91421390` で `rg` により全件確認）。
  - `.claude/commands/_lib/harness.md`: 9・38・40・75 行目。「Abstract Operation Catalog」は 36–54 行目、「OpenCode Fallback Rules」は 71–108 行目。
  - `.claude/commands/_lib/harness-claude.md`: 2・7 行目。`## 9. timer-wait` は 122–128 行目、`## 10. notify-user` は 130–135 行目。
  - `.claude/commands/_lib/harness-antigravity.md`: 2・7 行目。「Sandbox Elevation Rules」は 43–68 行目（規則 1: 45–47、規則 3: 57–60、規則 4: 61–68）、`## 9. timer-wait` は 335–339 行目、`## 10. notify-user` は 341–344 行目。
- **`.claude/commands/_lib/local-cli-review.md`:** 入力一覧は 40–81 行目（`**GUARD**` は 48–55 行目）。step 2 の CodeRabbit CLI は 117–139 行目（121 行目に `> "<scratchpad>/coderabbit-<BASE>.txt"`、132–139 行目に失敗を `none` として続ける規則）、step 5 のビルドチェックと修正の commit は 150–170 行目、step 7 の記録の commit は 223–234 行目にある。
- **`.claude/commands/fixpr.md`:**
  - Build checks の行は 38–39 行目（`make fmt && make test && make lint`）。「The guard tool」の呼び出し規則は 53 行目、終了コードは 72–78 行目、作業ツリー外のファイル規則は 110–115 行目。
  - Phase 4 は 834–917 行目。`fixprguard finish` の呼び出しは 859–862 行目、停止時の commit 確認は 871–880 行目、終了コード `2` の扱いは 881–892 行目、`fixprguard push` は 893–905 行目。
  - Phase 4.5 は 919–1011 行目。「少なくとも」の数え方は 942–946 行目、step 2 の `local-cli-review.md` 呼び出しは 949–954 行目、step 4 の README 同期 commit は 961–966 行目、「Stops」は 972–1011 行目。
  - Final report の 1 項（Summary line）は 1170–1188 行目、7 項（Stops to act on）は 1248–1277 行目、10 項（Local CLI review）は 1300–1305 行目。
- **`.claude/commands/runpr.md`:** 572–576 行目の「When `fixpr` stops」が、`/fixpr` のあらゆる停止で `/runpr` を止める契約を持っており、変更不要である（AC-09）。
- **`docs/dev/guides/chief_guide.md`:** `## 8. 既知の制限` は 231–266 行目、コンフリクトの自動送信条件は 135 行目にある。
- **`.claude/settings.json` と許可規則のガード:** `permissions.allow`（3–11 行目）には `coderabbit review *`・`chief *`・`numreserve task`・`numreserve adr`・`mergepr mergemain-{begin,merge,push} *` のみがあり、`fixprguard`・`make`・`git commit` は元々許可確認が出る。`permissions.deny`（16–52 行目）は `long-run` の対象コマンドも `; echo $?` も拒まない。`internal/devguard/settings_test.go:31-36, 47-55` は、複合コマンドの各部が個別に照合されることと、`allow` の先頭語を上記 4 語に限ることを検証している。
- **既存の文書ガードテスト（設計書 3.5 節からの変更点を含む）:** 設計書 1.1・3.5 節が挙げた `fixpr_docs_test.go` と `skills_docs_test.go` は、コミット `83312137`（#1272）で `cmd/yt2column/` から `internal/devguard/` に移動している。本タスクの変更に関係し、`make doc-guard`（`Makefile:140-152`）と `make test` で実行される既存テストは次のとおりである。
  - `internal/devguard/fixpr_docs_test.go`: `TestFixprDocContract`（123 行目）、`TestFixprguardCallSites`（245 行目）、`TestFixprBuildChecksMatchTool`（352 行目）、`TestRemovedCommandLiterals`（818 行目。`git add -A`・`git commit -m` 等を禁止）、`TestLocalReviewGuard`（843 行目。`local-cli-review.md` の `**GUARD**` と steps 1・5・6・7、および `fixpr.md` Phase 4.5 の `**GUARD** = ...` から次の `**` までの間に `` `fixprguard check` `` があることを検証）、`TestHarnessAntigravityPhase6Redirect`（1037 行目）。
  - `internal/devguard/skills_docs_test.go`: `TestSkillsMatchCommands`（201 行目）。
  - `internal/devguard/settings_test.go`: `TestSettingsAllowsOnlyVettedCommands`（76 行目）。
  - `internal/devguard/review_mention_docs_test.go`: `postingSections`（61 行目の `fixpr.md Phase 4` のメンション確認）。
  - `cmd/fixprguard/docs_test.go`: `TestDocumentedInvocationsParse`（339 行目。`fixpr.md` のコードブロック内の全 `fixprguard` 行を実パーサで検証）。
  - `cmd/chief/docs_test.go`: `TestGuideProtocolMatchesTool`（576 行目）。

### 1.2. 計画の際に決めたこと（2026-12-02）

- **`.claude/settings.json` の許可規則は変えない:**
  - 理由: 調査の結果（1.1 節）、`.claude/settings.json` は `long-run` のどのコマンドも拒んでおらず、`echo` や出力の振り分けを `allow` に足すと `TestSettingsAllowsOnlyVettedCommands` と設計書 3.2 節規則 1 の禁止に反して信頼の境界を広げる。Phase 4.5 の `coderabbit review` で `; echo $? > ...` の許可確認が出る点を受け入れる。
  - 採らなかった案: `long-run` 用の `allow` 規則を追加し、`settings_test.go` と設計書 3.1 節も更新する案。
  - 人が選んだ。
  - ADR: なし。既存の信頼の境界を維持するだけの判断である。
- **`/fixpr` の通し試験（設計書 7.2 節）は実装 PR 自身でマージ前に実施する:**
  - 理由: 実装 PR を開いた後、マージ前に、レビューのスレッド（または `isseis` が確認用に立てた 1 件のスレッド）に対して Claude Code で `/fixpr` を 1 回実行して記録すれば、不要な PR 番号を消費せず、本ブランチの新しい `fixpr.md` の実動作をそのまま確かめられる。
  - 採らなかった案: 実装ブランチから一時的な検証用 PR を別に作成して閉じる案、マージ後の通常 PR に委ねる案。
  - 人が選んだ。
  - ADR: なし。本タスクの検証手順の選択で、ほかのタスクを縛らない。
- **2 フェーズ・1 PR 構成（自動送信は `hold`）とする:**
  - 理由: 設計書 8 章 1 項（各ハーネスの対話モードでの前提の確かめ）と 2 項（`chief` 対応の issue 作成）は人の操作を要し、前提が崩れれば設計書の修正が必要になる関門である。これらをフェーズ 1、文書変更と検証をフェーズ 2 に分け、設計書 8 章のとおり 1 本の PR にまとめる。フェーズ 1 の作業は `/runplan` の外での人の操作を伴うため、PR マーカーの自動送信は `hold` とする。
  - 採らなかった案: 単一フェーズ構成にする案、前提の確かめと issue 作成が完了するまで計画書作成を止める案。
  - 人が選んだ。
  - ADR: なし。本タスクのフェーズ分割と準備の進め方であり、ほかのタスクを縛らない。
- **Final report に足す停止の名前（英語）とガイドの案内先:**
  - 停止の名前は、設計書 4 章の例に沿い、Phase 4（AC-07）を `stopped: finish was interrupted or its result could not be read`、Phase 4.5 の 30 分上限超過（AC-13）を `stopped: a Phase 4.5 command exceeded 30 minutes`、Phase 4.5 の外からの停止（AC-14）を `stopped: a Phase 4.5 command was interrupted` とする。
  - ガイドの案内先は 1.1 節で確認した `docs/dev/guides/fixprguard_guide.md` 5 章 `finish` の節「制限時間と時間切れ」5 項および 8 章「止まったときの対処」の `git-failed` の行とする。
  - ADR: なし。`/fixpr` の報告文言と既存ガイドへの参照であり、本タスク内で閉じる。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 前提の確かめと `chief` 対応 issue の準備

本フェーズは設計書 8 章の 1–2 項に対応し、人の操作を伴う。前提の確かめで想定と異なる結果が出た場合はフェーズ 2 に進まず、設計書 8 章 1 項のとおり実装を止めて `02_architecture.md` を設計し直す。

#### ステップ 1-1: 対話モードでの前提の確かめと手動停止操作の確認

- **変更対象ファイル:** `docs/tasks/0146_fixpr_finish_background/03_implementation_plan.md`（7 章の「前提の確かめと実地検証の記録」への記録のみ）
- **作業内容:**
  - [ ] OpenCode と Antigravity の対話モード（pane）で、2 分を超えるバックグラウンドの `sleep` コマンドを実行し、エージェントの応答が終わった後に終わりの通知で応答が再開することと、待つ間の `herdr agent list` の表示を確かめる（設計書 8 章 1 項）。
  - [ ] OpenCode の対話モードで `timeout: 1800000` を渡したバックグラウンドの `sleep 1900` が 30 分で止められ、`Command timed out` が示されることを確かめる（設計書 3.4 節・8 章 1 項）。
  - [ ] Claude Code・OpenCode・Antigravity のそれぞれで、利用者がバックグラウンドのコマンドを 1 つだけ止める画面操作の有無と、止めたときにセッションが受け取る通知を確かめる（設計書 3.4 節・8 章 1 項）。
  - [ ] すべての観測結果（実施日・ハーネスの版・結果）を本計画書 7 章の記録欄に記入する。想定が崩れた項目があればここで停止し、`02_architecture.md` の設計し直しに進む。
- **完了条件:** 設計書 8 章 1 項の全項目が実測・記録され、設計書 3.4 節の前提が崩れていないこと（崩れた場合は設計書を改訂・再承認済みであること）。

#### ステップ 1-2: `chief` 対応の issue 作成と番号の記録

- **変更対象ファイル:** `docs/tasks/0146_fixpr_finish_background/03_implementation_plan.md`（本ステップおよび 7 章への issue 番号の記録）
- **作業内容:**
  - [ ] 待っている `/fixpr` の pane を `chief` が作業中と示し、人が選ぶ送信およびコンフリクトの自動送信（`/mergemain`）を行わないようにするための issue を GitHub 上に作成する（設計書 1 章「設計の際に決めたこと」、5 章、8 章 2 項）。
  - [ ] 作成した issue 番号を本計画書に記録する（記録欄: `chief 対応 issue: #<未作成>`）。
- **完了条件:** `chief` 対応の issue が作成され、その番号が本計画書に記録されていること。

### フェーズ 2: 文書変更と検証

フェーズ 1 の完了を前提とする。手順は設計書 8 章の 3–7 項の順に進める。

#### ステップ 2-1: ハーネス文書への抽象操作 `long-run` の追加

- **変更対象ファイル:** `.claude/commands/_lib/harness.md`、`.claude/commands/_lib/harness-claude.md`、`.claude/commands/_lib/harness-antigravity.md`
- **作業内容:**
  - [ ] `harness.md` の操作数の記述 4 箇所（1.1 節）を「10」から「11」に更新し、「Abstract Operation Catalog」に 11 番目の操作 `long-run` と設計書 3.2 節の契約（入力・結果の 3 種類・規則 1–9、`fixpr.md:53` の例外の範囲）を追記する。あわせて「OpenCode Fallback Rules」に 11 項（設計書 3.4 節およびステップ 1-1 の観測結果）を追加する。
  - [ ] `harness-claude.md` の操作数の記述 2 箇所（1.1 節）を「10」から「11」に更新し、`## 11. long-run` に設計書 3.4 節の実現内容（`run_in_background`、`timer-wait`、`ToolSearch` 経由の `TaskStop`、ステップ 1-1 の手動停止操作・通知表示）を追加する。
  - [ ] `harness-antigravity.md` の操作数の記述 2 箇所（1.1 節）を「10」から「11」に更新し、「Sandbox Elevation Rules」の規則 1・3・4 に設計書 3.4 節の例外（`.git` の置き場所に応じた事前昇格表、`; echo $?` 部分の連結・形状規則の例外）を追記し、`## 11. long-run` に設計書 3.4 節の実現内容（`WaitMsBeforeAsync: 500`、その場返却時のタイマー不要、`schedule`、`manage_task` の `status` / `kill`、30 分の `idle` 通知での待機継続、ステップ 1-1 の手動停止操作）を追加する。既存の Phase 6 の `gh --json ... body` リダイレクトには触れない。
- **完了条件:** 3 ファイルに操作数「10」の残存がなく、設計書 3.2・3.4 節とステップ 1-1 の結果が漏れなく反映され、`make doc-guard` が通ること。

#### ステップ 2-2: `local-cli-review.md` への `LONG_RUN_CAP` の追加

- **変更対象ファイル:** `.claude/commands/_lib/local-cli-review.md`
- **作業内容:**
  - [ ] 「Inputs the calling command must supply」に任意の入力 `**LONG_RUN_CAP**` を追加する（既存の `**GUARD**` の宣言と順序を崩さない）。
  - [ ] 設計書 3.3 節のとおり、`LONG_RUN_CAP` が渡された場合の実行手順を step 2（CodeRabbit CLI の `> "<scratchpad>/coderabbit-<BASE>.txt"` 振り分けを除いた `long-run` 実行、`capped`/`interrupted` のみ `none` 継続の例外として停止）、step 5（ビルドチェックの 3 ターゲットを 1 つずつ `long-run` で実行、修正の `git commit` は `git add` を前の別 `shell-run` に分離して `git commit -F <file>` を `long-run` で実行）、step 7（記録の `git commit --allow-empty -F <file>` を `long-run` で実行）に追記する。steps 1・5・6・7 の `GUARD` 実行および `GUARD` から commit までの規則は維持し、`LONG_RUN_CAP` を渡さない呼び出し元の振る舞いを変えない。
  - [ ] `capped`・`interrupted` で停止したときに、コマンド名（ビルドチェックはターゲット名を含む）・種類・実行ごとのディレクトリ・止める操作の成否を SUMMARY に返すことを記述する。
- **完了条件:** 設計書 3.3 節の内容が反映され、`TestLocalReviewGuard` を含む `make doc-guard` が通ること。

#### ステップ 2-3: `fixpr.md` の Phase 4・Phase 4.5・Final report の更新

- **変更対象ファイル:** `.claude/commands/fixpr.md`
- **作業内容:**
  - [ ] Phase 4 の 1 項の `fixprguard finish` 呼び出しの直前に、CAP `none` の `long-run` で実行する指示（終了コード `2` 後の `--body-file` なし再実行も新しい `long-run` で実行する旨を含む）を追加する。コードブロック内の `fixprguard finish ...` の行とメンション確認は変えない。
  - [ ] Phase 4 の 1 項の出力読み取り後の手順に、AC-07 の停止と案内（設計書 4.1 節：`interrupted`、終了コード `0`/`1` での JSON 読み取り不可、終了コード `0`/`1`/`2` 以外。`interrupted` では commit の有無を比べず、`finished` での失敗では現行規則で比べる。片付けはしない。案内先は `docs/dev/guides/fixprguard_guide.md` 5 章 `finish` の節「制限時間と時間切れ」5 項および 8 章 `git-failed` の行。基準値の commit と実行ごとのディレクトリを示す）のみを追加し、既存の成功・停止・終了コード `2`・push の手順は変えない（AC-05）。
  - [ ] Phase 4.5 の 2 項で `**LONG_RUN_CAP**` = 30 minutes を渡すように追記する（`**GUARD** = the \`fixprguard check\` call above` とその直後の `**` の組を崩さず `TestLocalReviewGuard` を維持する）。4 項の README 同期 commit は、stage を前の別 `shell-run` で行い、`git commit -F <file>` を CAP 30 分の `long-run` で実行するよう更新する（`git commit -m` や `git add -A` を使わない）。
  - [ ] Phase 4.5 の「Stops」と Final report の 1・7・10 項を更新し、設計書 4.2 節の要素（1.2 節で決めた英語の停止ラベル 3 つ、コマンド名・種類・実行ごとのディレクトリ・停止操作失敗時の案内、`git commit` の「少なくとも」数え方・最後の `check` の `head`・`git log <head>..HEAD` と `git status` の確認案内・プロセス確認のガイド参照、ビルドチェック中断時の未コミット変更と子孫プロセス確認、10 項の未レビュー範囲）を記述する。
- **完了条件:** 設計書 4.1–4.2 節と AC-01〜AC-09・AC-12〜AC-14 が満たされ、`make doc-guard`（`TestFixprguardCallSites`、`TestDocumentedInvocationsParse`、`TestRemovedCommandLiterals`、`TestLocalReviewGuard`、`TestFixprBuildChecksMatchTool`、`TestFixprDocContract`、`TestSettingsAllowsOnlyVettedCommands`）がすべて通ること。

#### ステップ 2-4: `chief_guide.md` への注意書きの追加

- **変更対象ファイル:** `docs/dev/guides/chief_guide.md`
- **作業内容:**
  - [ ] `## 8. 既知の制限` に、`/fixpr` が `long-run` でバックグラウンドのコマンドを待っている間、Herdr が応答終了後の pane を待機中（`done` / `idle`）と示すため、`chief` からも待機中に見えること、人が送信を選んだりコンフリクトの自動送信（`/mergemain`）が走ったりすると待っている会話が消えること（3.1 節の自動送信条件の場面を含む）、送信前に pane を確かめること、および追跡する issue 番号（ステップ 1-2）を追記する（設計書 1 章・3.1 節・5 章）。
- **完了条件:** 注意書きが 8 章に追記され、`cmd/chief` のテスト（`TestGuideProtocolMatchesTool`）を含む `make doc-guard` が通ること。

#### ステップ 2-5: ゲート確認、AC-05 差分記録、7.2 節の実地検証

- **変更対象ファイル:** `docs/tasks/0146_fixpr_finish_background/03_implementation_plan.md`（差分記録と検証記録の追記のみ）
- **作業内容:**
  - [ ] `make test`、`make lint`、`make doc-guard` を実行し、すべて通ることを確かめる。
  - [ ] `requirements_process.md` §4「`diff` verification」の固定コマンドで `.claude/commands/fixpr.md` の差分を取得し、7 章の `Diff record (AC-05)` に記録して、Phase 4 の出力読み取り後の差分が AC-07 の追加に限られることを確認する。
  - [ ] 設計書 7.2 節の `long-run` の 3 種類（`finished`・`capped`・`interrupted`）を、Claude Code・OpenCode・Antigravity の各ハーネスで手順どおりに `sleep` を使って確かめ（Antigravity の `finished` はその場返却と task 化の両方、`capped` は試験時のみ CAP を数分に短縮）、結果を 7 章の記録欄に記入する。
  - [ ] 実装 PR を作成した後、**マージ前に**、本タスクの実装 PR 自身に対して Claude Code で `/fixpr` を 1 回実行し（レビューのスレッド、または `isseis` が確認用に立てた 1 件のスレッドを対象とする）、Phase 4 の `finish` がバックグラウンドで実行され、終了通知の後に push に進むことを確かめて 7 章の記録欄に記入する。計画書または `fixpr.md` を更新した場合は `Diff record (AC-05)` の再確認と `make doc-guard` の再実行を行う。
- **完了条件:** グリーンゲートと `make doc-guard` が通り、`Diff record (AC-05)` が最新であり、3 ハーネスの `sleep` 試験と実装 PR での `/fixpr` 通し試験の記録がすべて 7 章にあること。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 完了）:** ステップ 1-1・1-2 が完了し、対話モードでの前提の確かめ結果と `chief` 対応の issue 番号が本計画書に記録されている。設計書の改訂が不要であること（必要な場合は改訂・再承認済みであること）が確定している。
- **M2（フェーズ 2 の PR 作成前ゲート完了）:** ステップ 2-1〜2-4 とステップ 2-5 のうち PR 作成前項目（`make test`・`make lint`・`make doc-guard`、`Diff record (AC-05)`、3 ハーネスでの `sleep` 3 種類試験の記録）が完了し、実装 PR を開ける状態になっている。
- **M3（マージ前検証完了）:** 実装 PR 上での Claude Code `/fixpr` 通し試験の記録、`Diff record (AC-05)` の再確認、および `make doc-guard` の通過が完了し、マージできる状態になっている。

## 4. テスト戦略 (Test Strategy)

- **ユニットテスト・文書ガードテスト:** Go のコードは変更しないため、新しいユニットテストおよび新しい文書テストは追加しない（設計書 7.1 節、`CLAUDE.md`「Testing Strategy」）。テストヘルパーファイル（`testutil/`、`test_helpers*.go`）も追加しない（`test_organization.md`）。`make test`・`make lint`・`make doc-guard` で 1.1 節に挙げた既存ガードテストがすべて通ることを確かめる。
- **差分検証（`diff`）:** AC-05 は一時スクリプトを使わず、`requirements_process.md` §4「`diff` verification」の記録した差分の読み取りで確かめる（比べるパスは `.claude/commands/fixpr.md`）。
- **統合・実地検証（`manual`）:**
  - PR 作成前: ステップ 1-1（対話モードでの通知再開・Herdr 表示・OpenCode 30 分停止・手動停止操作）およびステップ 2-5 の 3 ハーネスでの `sleep` 3 種類試験（`finished`・`capped`・`interrupted`）。
  - PR 作成後・マージ前: ステップ 2-5 の実装 PR 自身を使った Claude Code での `/fixpr` 通し試験。
- **後方互換性:** `fixprguard` の CLI 契約・プロトコル番号、`.claude/commands/runpr.md`、`.claude/settings.json`、`LONG_RUN_CAP` を渡さない `local-cli-review.md` の呼び出し元はいずれも変えず、既存テストと PR レビューで確かめる。

## 5. リスク管理 (Risk Management)

- **ステップ 1-1 でハーネスの前提が崩れるリスク:** 対話モードで通知再開しない、バックグラウンド実行に有限の制限時間がある、または OpenCode の `timeout: 1800000` が 30 分で止めないことが分かった場合は、フェーズ 2 に進まず実装を止め、`02_architecture.md` を設計し直して再承認を得る（設計書 8 章 1 項）。
- **`Diff record (AC-05)` の差分が大きくなるリスク:** `.claude/commands/fixpr.md` 全体の差分が読み切れない量になった場合は、出力を切り詰めず、`requirements_process.md` §4「Output too long to read」に従って一時スクリプト（`_checks/`）への切り替えを決定の変更として人に確認する。
- **実装 PR 上での `/fixpr` 通し試験による差分変化のリスク:** 通し試験の修正コミットで `fixpr.md` や計画書が更新された場合は、マージ前に必ず `Diff record (AC-05)` を再確認・再記録し、`make doc-guard` を再実行する。
- **Claude Code の Phase 4.5 `coderabbit review` での許可確認:** `.claude/settings.json` を変えない決定（1.2 節）により、`; echo $? > ...` の部分で許可確認が出うるが、信頼の境界を保つため既知の挙動として受け入れる。
- **`chief` の待機中表示と自動送信の残余リスク:** 本タスクでは `chief_guide.md` への注意書きにとどめ、根本対応はステップ 1-2 で作成する issue で追跡する（要件書 4.2 節、設計書 5 章）。

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] フェーズ 1 完了（ステップ 1-1 / 1-2）
- [ ] フェーズ 2 完了（ステップ 2-1 / 2-2 / 2-3 / 2-4 / 2-5）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

**ラベル:** `test`・`static`・`diff`・`manual` は `requirements_process.md` §4 に従う。本タスクは Go コードを変更せず、開発コマンド文書（`.claude/commands/`）とガイドの自然言語による手順記述を変更するため、`CLAUDE.md`「Testing Strategy」（文書のテストは値・構造・実行できる例だけを確かめ、文の意味は PR レビューで読む）および設計書 7.1・7.4 節に従い、手順の文言の妥当性と実地試験は `manual` とし、信頼境界の呼び出し契約と `diff` 条件は既存の `static` ガードおよび `diff` 記録で確かめる。

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 制限時間を掛けない方法があるハーネスではその方法で `finish` を実行する | `manual` | PR レビューで設計書 1.2 節の記録、各アダプタの `11. long-run`、`fixpr.md` Phase 4 を読み、ステップ 1-1 とステップ 2-5（`/fixpr` 通し試験）の記録を確認する | 1-1, 2-1, 2-3, 2-5 |
| AC-01 | （同上。`fixprguard finish` 呼び出し契約の維持） | `static` | 既存の `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`、`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse` | 2-3, 2-5 |
| AC-02 | 制限時間を掛けない方法がないハーネスでは最長の制限時間で実行する | `manual` | 設計書 1.2 節・3.4 節およびステップ 1-1 の結果により 3 ハーネスとも AC-01 に当たることを PR レビューで確認し、`harness.md` 規則 2 に AC-02 向けのフォールバック契約があることを読む | 1-1, 2-1 |
| AC-03 | バックグラウンドに移されても止まらず、終わりを待って AC-05 どおり読む | `manual` | PR レビューで `harness.md` `long-run` 規則 5・各アダプタを読み、ステップ 1-1 の対話モード再開記録とステップ 2-5 の `finished` 試験・`/fixpr` 通し試験の記録を確認する | 1-1, 2-1, 2-3, 2-5 |
| AC-04 | `finish` が終わるまで待つこと以外（作業ツリー・git・GitHub の変更、次手順）をしない | `manual` | PR レビューで `harness.md` `long-run` 規則 6–7 と `fixpr.md` Phase 4 を読み、ステップ 2-5 の実地試験記録を確認する | 2-1, 2-3, 2-5 |
| AC-05 | `fixpr.md` Phase 4 の出力読み取り後の手順の差分が AC-07 の追加に限られる | `diff` | `Diff record (AC-05)`（記録した差分の読み取り。比べるパスは `.claude/commands/fixpr.md`） | 2-3, 2-5 |
| AC-05 | （同上。Phase 4 の呼び出し・件名・メンション確認契約の維持） | `static` | 既存の `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`、`TestFixprDocContract`、`internal/devguard/review_mention_docs_test.go`、`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse` | 2-3, 2-5 |
| AC-06 | `finish` を待つ時間に `/fixpr` 自身の上限を持たない | `manual` | PR レビューで `harness.md` 規則 8（CAP `none`）と `fixpr.md` Phase 4（CAP `none` 指定）を読む | 2-1, 2-3 |
| AC-07 | 外から止められた・終了コード不明・JSON 読めない・想定外終了コード時に Phase 4 で停止し、ガイドの節の見出しを含む最終報告を出す | `manual` | PR レビューで `fixpr.md` Phase 4・Final report を読み、案内先が `docs/dev/guides/fixprguard_guide.md` 5 章 `finish` の節「制限時間と時間切れ」5 項および 8 章 `git-failed` の行と一致することと、ステップ 2-5 の `interrupted` 試験記録を確認する | 2-1, 2-3, 2-5 |
| AC-08 | AC-07 で止まった後に自分で片付け（`git reset` 等）をしない | `manual` | PR レビューで `fixpr.md` Phase 4 の停止手順が作業ツリーと git の状態を変えずに残すこと、および `interrupted` 時に commit 比較を行わないことを読む | 2-3 |
| AC-09 | `/runpr` から呼ばれた `/fixpr` が AC-07 で止まったとき `/runpr` も停止する | `manual` | PR レビューで `.claude/commands/runpr.md:572-576`（「When `fixpr` stops」）が変更されておらず、あらゆる `/fixpr` 停止をそのまま停止として扱うことを確認する | 2-3 |
| AC-10 | `02_architecture.md` に 3 ハーネスの 5 点の実測記録（日付・版・方法）がある | `manual` | PR レビューで `02_architecture.md` 1.2 節の記録（承認済み）およびステップ 1-1 の対話モード補足記録を確認する | 1-1 |
| AC-11 | AC-02 に当たるハーネスがある場合の文書記載 | `manual` | ステップ 1-1 の結果と設計書 3.4 節により 3 ハーネスとも AC-01 に当たり AC-02 該当がないことを PR レビューで確認する（ステップ 1-1 で AC-02 に当たると判明した場合は設計書改訂時に記載を追加する） | 1-1 |
| AC-12 | Phase 4.5 の 3 対象コマンドが AC-01〜AC-04 と同様に扱われ、結果を現行規則で読む | `manual` | PR レビューで `local-cli-review.md` の `LONG_RUN_CAP` と `fixpr.md` Phase 4.5 を読み、ステップ 2-5 の `finished` 試験記録を確認する | 2-1, 2-2, 2-3, 2-5 |
| AC-12 | （同上。GUARD 配線・禁止リテラル・build checks 契約の維持） | `static` | 既存の `internal/devguard/fixpr_docs_test.go::TestLocalReviewGuard`、`TestRemovedCommandLiterals`、`TestFixprguardCallSites`、`TestFixprBuildChecksMatchTool` | 2-2, 2-3, 2-5 |
| AC-13 | Phase 4.5 の対象コマンドが 30 分を超えたら停止し、現行「Stops」規則で止まって報告する（`git commit` 時は「少なくとも」数え方とフック・commit 確認案内を含む） | `manual` | PR レビューで `harness.md` 規則 8、`local-cli-review.md` の `capped` 停止、`fixpr.md` Phase 4.5「Stops」・Final report を読み、ステップ 1-1 の OpenCode 30 分停止記録とステップ 2-5 の 3 ハーネス `capped` 試験記録を確認する | 1-1, 2-1, 2-2, 2-3, 2-5 |
| AC-14 | Phase 4.5 の対象コマンドが外から止められたときも AC-13 と同様に停止・報告する | `manual` | PR レビューで `local-cli-review.md` の `interrupted` 停止と `fixpr.md` Phase 4.5「Stops」・Final report を読み、ステップ 2-5 の 3 ハーネス `interrupted` 試験記録を確認する | 2-1, 2-2, 2-3, 2-5 |
| 要件書 4.1 節 | 通常実行で足される遅れがコマンドの終わりを知るまでの遅れだけである | `manual` | PR レビューで `harness.md` 規則 4・各アダプタ `11. long-run` が余分な待機やポーリングを足していないことを確認する | 2-1 |

Diff record (AC-05):

- Compared paths: `.claude/commands/fixpr.md`

（`Merge-base`・`Compared commit`・`Path diff` はステップ 2-5 の実装時に `/runplan` が `requirements_process.md` §4 の固定コマンドで記入する。）

### 7.1. 前提の確かめと実地検証の記録欄（実装時に記入）

ステップ 1-1（対話モードでの通知再開・Herdr 表示・OpenCode 30 分停止・手動停止操作）、ステップ 1-2（`chief` 対応 issue 番号）、およびステップ 2-5（3 ハーネスでの `long-run` 3 種類 `sleep` 試験と、実装 PR での Claude Code `/fixpr` 通し試験）の結果を、実施日・ハーネス版とともにここへ記録する。

## 8. 完了基準 (Success Criteria)

- フェーズ 1（ステップ 1-1・1-2）が完了し、対話モードでの前提の確かめ結果と `chief` 対応 issue 番号が本計画書に記録されている。
- 設計書 3.1 節に挙げた 6 ファイル（ADR-0055 を除く `harness.md`・`harness-claude.md`・`harness-antigravity.md`・`local-cli-review.md`・`fixpr.md`・`chief_guide.md`）が設計書どおりに更新されている。
- `make test`、`make lint`、`make doc-guard` がすべて通る。
- `Diff record (AC-05)` が本計画書にあり、Phase 4 の出力読み取り後の差分が AC-07 の追加に限られている。
- 3 ハーネスでの `long-run` 3 種類（`finished`・`capped`・`interrupted`）の `sleep` 試験と、実装 PR 自身での Claude Code `/fixpr` 通し試験が実施され、結果が 7.1 節に記録されている。
- AC-01〜AC-14 および要件書 4.1 節がすべて確かめられている。

## 9. 次のステップ (Next Steps)

1. 本計画書の PR をレビューし、`/runpr` で承認してマージする。
2. マージ後、フェーズ 1（ステップ 1-1 の対話モードでの前提の確かめ、ステップ 1-2 の `chief` 対応 issue 作成）を人が実施する（自動送信は `hold`）。
3. フェーズ 1 の前提が確認できたら、`/runplan 0146` でフェーズ 2 を実装し、3 ハーネスの `sleep` 試験と `Diff record (AC-05)` を記録して実装 PR を開く。
4. 実装 PR を開いた後、マージ前に Claude Code で実装 PR 自身に対して `/fixpr` を 1 回実行し、結果を 7.1 節に記録して `Diff record (AC-05)` を再確認し、`/runpr` でマージする。
