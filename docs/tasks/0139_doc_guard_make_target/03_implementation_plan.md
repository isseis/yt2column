# 実装計画書：文書ガードの make のターゲット化

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、文書ガードを Makefile の `doc-guard` と `doc-guard-ci` にし、CI と手順書の 3 か所をそれを呼ぶ形に変え、テストで固定する。

**実装原則:**

- 変えるのは `02_architecture.md` §2.1 の表の箇所と、本計画書の進捗と差分の記録だけである。
- Go のテストのコメント、識別子、文字列リテラルは英語で書く。日本語の見出しと項目の頭の語を目印に使うリテラルは、`CLAUDE.md`「Go Idioms」のガードのテストのリテラルの例外に当たる。
- テストを書いた後、対象を壊してテストが失敗することを確かめ、その結果をコミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

### 1.1. 既存コード調査結果

`origin/main`（`c33f3a53`）で確かめた。

- `Makefile:4`: `GOTEST=$(GOCMD) test`。`Makefile:53` の `.PHONY` に文書ガードのターゲットはない。`Makefile:94-96` の `test` は `$(GOTEST) -tags test -race -v ./...` の後に `test-parse-norace` を呼び、`Makefile:100-101` の `test-ci` は `-count=1` を持つ。
- `.github/workflows/ci.yml:290-291`: `doc-guard` ジョブの手順 `Run documentation sync guards` が 7 パッケージの `go test -tags test -count=1` を走らせる。ほかのジョブはすでに `make` のターゲットを呼んでいる（`ci.yml:166` の `make test-ci` など）ので、`ubuntu-latest` に `make` があることは確かめてある。
- `cmd/yt2column/makefile_test.go:221-241`: `makeDryRun(t, target)` は、Makefile をテストのプロセスで読んでから `make -n <target>` の出力を返す。`makefile_test.go:326` の `firstGoTestArguments` は、その出力の最初の `go test` の行の引数を返す。`makefile_test.go:448` の `TestPreCommitGoTestMatchesMakeTest` がこの 2 つを使っている。
- `cmd/yt2column/extension_docs_test.go:24` に `claudePath`、`cmd/yt2column/fixpr_docs_test.go:24` に `handoffPath`（`task-pr-handoff.md`）がある。`simple-process.md` と `fixprguard_guide.md` のパスの定数は `cmd/yt2column` にない。
- `internal/doctestutil/markdown.go:90`: `SectionByHeading(doc, heading)` が見出しの節を返す。
- `internal/ciskip/workflow_pin_test.go:1277-1322`: `TestWorkflowDocGuardDisablesCache` は、`readWorkflow`（67 行目）でワークフローを読み、`logicalShellLines`（1254 行目）で分けた行のうち `go test` の行に `-count=1` があることと、`go test` の行が 1 つ以上あることを確かめる。
- 文書ガードのコマンドを直書きしているのは、`.claude/commands/_lib/task-pr-handoff.md:37`、`.claude/commands/_lib/simple-process.md:438`、`docs/dev/guides/fixprguard_guide.md:780`、`CLAUDE.md:967`、`ci.yml:291` の 5 か所である（`git grep -n "go test -tags test" -- .claude AGENTS.md CLAUDE.md docs/dev .agents README.md INSTALL.md` を `c33f3a53` で走らせ、`docs/dev/adr/` を除いた結果。ほかの当たりは `make test` の説明と例である）。
- 新しいテストのヘルパーのファイル（`testutil/`・`test_helpers*.go`）は要らない（`docs/dev/conventions/test_organization.md`）。

### 1.2. 計画の際に決めたこと（2026-11-30）

- **フェーズと PR の構成:** ターゲット、呼び出し、テストが互いに依るので、1 つのフェーズ、1 本の PR にする。`実装モデル要件` は `low`、`自動送信` は `auto` にする。人に問う、決まっていない選択はなかった。ADR: なし（実装の順序と PR の分け方はこのタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 文書ガードのターゲット化と固定

#### ステップ 1-1: Makefile のターゲット

- **変更対象ファイル:** `Makefile`
- **作業内容:**
  - [ ] `DOC_GUARD_PKGS`、`doc-guard`、`doc-guard-ci` を `02_architecture.md` §3.1 の形で足し、`readme-sync-check` の近くに置く。それぞれのフラグの理由を英語のコメントで書く。
  - [ ] 2 つのターゲットを `.PHONY` に足す。
- **完了条件:** `make doc-guard` と `make doc-guard-ci` が通る。

#### ステップ 1-2: CI の `doc-guard` ジョブ

- **変更対象ファイル:** `.github/workflows/ci.yml`
- **作業内容:**
  - [ ] `doc-guard` ジョブの手順 `Run documentation sync guards` の `run` を `make doc-guard-ci` にする。
- **完了条件:** `ci.yml` の差分がこの `run` の行（と、必要ならそのすぐ上のコメント）に限られる。

#### ステップ 1-3: 手順書の 3 か所

- **変更対象ファイル:** `.claude/commands/_lib/task-pr-handoff.md`、`.claude/commands/_lib/simple-process.md`、`docs/dev/guides/fixprguard_guide.md`
- **作業内容:**
  - [ ] `task-pr-handoff.md` の CHECKS の、タスク文書のコマンドの場合のコマンドを `` `make doc-guard` `` にする。
  - [ ] `simple-process.md` の戻すコミットの手順 7 のコマンドを `` `make doc-guard` `` にする。
  - [ ] `fixprguard_guide.md` の、自動レビュアーの一覧を変える項目のコマンドを `` `make doc-guard` `` にする。
- **完了条件:** 3 つのファイルの差分が、文書ガードのコマンドとそれを述べる語に限られる。

#### ステップ 1-4: `CLAUDE.md`

- **変更対象ファイル:** `CLAUDE.md`
- **作業内容:**
  - [ ] 「Test Commands」に `make doc-guard` と `make doc-guard-ci` の項目を足す（`02_architecture.md` §3.3）。
  - [ ] 「Development Notes」の `doc-guard` ジョブの説明を、`make doc-guard-ci` と `DOC_GUARD_PKGS` を指す形にする（`02_architecture.md` §3.3）。
- **完了条件:** 2 つの節の記述が Makefile と `ci.yml` に合っている。

#### ステップ 1-5: 固定するテストと壊しての確かめ

- **変更対象ファイル:** `cmd/yt2column/makefile_test.go`、`cmd/yt2column/` の新しいテストのファイル（手順書の 3 か所。名前は実装で決める）、`internal/ciskip/workflow_pin_test.go`
- **作業内容:**
  - [ ] `cmd/yt2column/makefile_test.go` に、2 つのターゲットのフラグとパッケージを確かめるテストを足す（`02_architecture.md` §3.2）。`makeDryRun` と `firstGoTestArguments` を使う。
  - [ ] `cmd/yt2column` に、手順書の 3 か所を目印で探し、`make doc-guard` のコードスパンを確かめるテストを足す（`02_architecture.md` §3.2 の目印の表）。`handoffPath` を使い、ほかの 2 つのパスの定数を足す。
  - [ ] `TestWorkflowDocGuardDisablesCache` の「`go test` の行が 1 つ以上ある」の確かめを、「`make doc-guard-ci` を走らせる論理行がある」の確かめに替える。`go test` の行の `-count=1` の確かめは残す。テストの説明のコメントを合わせる。
  - [ ] `02_architecture.md` §7.1 の壊し方のそれぞれで、対応するテストが失敗することを確かめ、元に戻して、結果をコミットメッセージに記録する。
- **完了条件:** 3 つのテストが通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-6: ADR の食い違いの文の削除

- **変更対象ファイル:** `docs/dev/adr/0016-document-test-policy.md`、`docs/dev/adr/0038-deadcode-and-race-free-timing.md`
- **作業内容:**
  - [ ] `git grep -nE 'issues/1238([^0-9]|$)' origin/main -- docs/dev/adr/` で当たった食い違いの文を読み、ステップ 1-1〜1-4 で解消したものを外す（`docs/dev/conventions/adr.md`「Discrepancy statements」）。
- **完了条件:** 2 つの ADR の決定の下に、#1238 を指す食い違いの文が残っていない。

#### ステップ 1-7: グリーンゲートと差分の記録

- **変更対象ファイル:** `docs/tasks/0139_doc_guard_make_target/03_implementation_plan.md`（差分の記録だけ）
- **作業内容:**
  - [ ] `make fmt` を走らせる。
  - [ ] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。
  - [ ] `make doc-guard` と `make doc-guard-ci` を走らせ、どちらも通ることを確かめる。
  - [ ] §7 の `Diff record (AC-03)`、`Diff record (AC-05)`、`Diff record (AC-07)` を、`requirements_process.md` §4「`diff` verification」の決まったコマンドで取り、本計画書に記録してコミットする。
- **完了条件:** グリーンゲートと 2 つのターゲットが通り、3 つの差分の記録がある。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 完了）:** ステップ 1-1〜1-7 が終わり、グリーンゲート、2 つのターゲット、3 つのテストが通り、差分の記録がある。

### 3.2 PR 構成

本タスクは 1 つのフェーズ（ステップ 1-1〜1-7）で、実装は 1 本の PR で行う。

**実装モデル要件**: low

**判定理由**: 新しい設計の判断、パネルの条件、競合する手法、2 つ以上の Conditional checks、孤立した高リスクのステップのいずれにも当たらないため。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

- **ガードのテスト:** `cmd/yt2column/makefile_test.go` の 2 つのターゲットのテスト、`cmd/yt2column` の手順書の 3 か所のテスト、`internal/ciskip/workflow_pin_test.go::TestWorkflowDocGuardDisablesCache`（`02_architecture.md` §3.2・§7.1）。
- **既存のテストとの整合:** `TestPreCommitGoTestMatchesMakeTest` は変えず、`make test` で通り続けることを確かめる。
- **実行の経路:** `cmd/yt2column` のテストは `make test` と `make doc-guard-ci` で、`internal/ciskip` のテストは `make test` で走る。

## 5. リスク管理 (Risk Management)

- **冷えたキャッシュでの時間:** 文書だけのブランチで最初に走らせると、`make doc-guard` は今の手順書の形より長くかかる（`01_requirements.md` §1 の実測で 69.26 秒と 54.11 秒）。要件で受け入れた費用であり、対策は要らない。
- **手順書の目印の言い換え:** 3 か所の見出しや項目の頭の語を言い換えると、手順書のテストが「見つからない」で落ちる。目印は、この 3 か所を探すためだけに使うので、言い換えた PR でテストの目印も直す。

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] ステップ 1-1: Makefile のターゲット
- [ ] ステップ 1-2: CI の `doc-guard` ジョブ
- [ ] ステップ 1-3: 手順書の 3 か所
- [ ] ステップ 1-4: `CLAUDE.md`
- [ ] ステップ 1-5: 固定するテストと壊しての確かめ
- [ ] ステップ 1-6: ADR の食い違いの文の削除
- [ ] ステップ 1-7: グリーンゲートと差分の記録
- [ ] PR を作成した
- [ ] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | `make doc-guard` のフラグが `make test` の 1 つ目の行と同じで、パッケージが `DOC_GUARD_PKGS` | `test` | `cmd/yt2column/makefile_test.go` の 2 つのターゲットのテスト | 1-1, 1-5 |
| AC-02 | `make doc-guard-ci` が `-tags test -count=1` で `-race` なし、パッケージが `doc-guard` と同じ | `test` | 同上 | 1-1, 1-5 |
| AC-03 | 変更前の `ci.yml` の 7 パッケージが `DOC_GUARD_PKGS` に変わらずにある | `diff` | `Diff record (AC-03)`（記録した差分の読み取り） | 1-1, 1-2, 1-7 |
| AC-04 | `doc-guard` ジョブが `make doc-guard-ci` を走らせ、`-count=1` のない `go test` の行がない | `test` | `internal/ciskip/workflow_pin_test.go::TestWorkflowDocGuardDisablesCache` | 1-2, 1-5 |
| AC-05 | `ci.yml` の差分が `doc-guard` の手順の `run` の行に限られる | `diff` | `Diff record (AC-05)`（記録した差分の読み取り） | 1-2, 1-7 |
| AC-06 | 手順書の 3 か所が `make doc-guard` を書いている | `test` | `cmd/yt2column` の手順書の 3 か所のテスト | 1-3, 1-5 |
| AC-07 | 3 つのファイルの差分が 3 か所のコマンドとそれを述べる語に限られる | `diff` | `Diff record (AC-07)`（記録した差分の読み取り） | 1-3, 1-7 |
| AC-08 | 「Test Commands」に 2 つのターゲットの項目がある | `manual` | PR のレビューで読む（文だけの基準） | 1-4 |
| AC-09 | 「Development Notes」が `make doc-guard-ci` と `DOC_GUARD_PKGS` を指す | `manual` | PR のレビューで読む（文だけの基準） | 1-4 |
| AC-10 | フラグとパッケージが合わないときにテストが失敗する | `test` | `cmd/yt2column/makefile_test.go` の 2 つのターゲットのテスト（ステップ 1-5 の壊しての確かめを含む） | 1-5 |
| AC-11 | ジョブが `make doc-guard-ci` を走らせないときなどにテストが失敗する | `test` | `internal/ciskip/workflow_pin_test.go::TestWorkflowDocGuardDisablesCache`（壊しての確かめを含む） | 1-5 |
| AC-12 | 3 か所が `make doc-guard` を書いていないとき、見つからないときにテストが失敗する | `test` | `cmd/yt2column` の手順書の 3 か所のテスト（壊しての確かめを含む） | 1-5 |
| AC-13 | テストが `make test` と `make doc-guard-ci` の走らせるパッケージにある | `test` | `cmd/yt2column/makefile_test.go` の 2 つのターゲットのテスト（`DOC_GUARD_PKGS` に `./cmd/yt2column` があることを確かめる）。`internal/ciskip` は `make test` の `./...` に含まれる | 1-5 |
| AC-14 | ADR-0016 の決定が Makefile を正本とし、実装の後に食い違いの文がない | `manual` | 本 PR と実装の PR のレビューで読む（ADR の文だけの基準） | 1-6 |
| AC-15 | ADR-0038 の決定が手元と CI の `-race` を述べ、実装の後に食い違いの文がない | `manual` | 同上 | 1-6 |
| AC-16 | `make test` と `make lint` が通る | `static`, `test` | `make test`、`make lint` | 1-7 |

Diff record (AC-03):

- Compared paths: `Makefile` `.github/workflows/ci.yml`

Diff record (AC-05):

- Compared paths: `.github/workflows/ci.yml`

Diff record (AC-07):

- Compared paths: `.claude/commands/_lib/task-pr-handoff.md` `.claude/commands/_lib/simple-process.md` `docs/dev/guides/fixprguard_guide.md`

## 8. 完了基準 (Success Criteria)

- AC-01〜AC-16 がすべて確かめられている。
- `make test`、`make lint`、`make doc-guard`、`make doc-guard-ci` が通る。
- 壊しての確かめの結果がコミットメッセージにある。
- `Diff record (AC-03)`、`Diff record (AC-05)`、`Diff record (AC-07)` が本計画書にある。

## 9. 次のステップ (Next Steps)

1. 本 PR（3 つの文書と ADR-0016・ADR-0038 の更新）をレビューし、`/runpr` で承認してマージする。
2. マージの後、`/runplan 0139` でフェーズ 1 を実装し、実装の PR を開く。
