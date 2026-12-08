# 実装計画書：fixprguard finish の build-checks-failed の出力に失敗箇所を残す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-08 |
| Review date | 2026-12-08 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装概要

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下、要件定義書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次の 3 つを実装する。

1. `make test` の 1 つ目の `go test` と、それと同じフラグで走らせる 4 つの実行経路から `-v` を外す（F-001。設計書 §3.2）。
2. `fixprguard finish` が返す出力の末尾の上限 `maxBuildOutputTail` を 8 KiB から 16 KiB にする（F-002。設計書 §3.1）。
3. フラグと上限の値を書いた文書（`CLAUDE.md`、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md)、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）を実装に合わせる（F-003）。

実際の `make test` の出力に頼る確かめ（AC-06・AC-10）と、変更の前後の関係を述べる AC の確かめは、タスクの `_checks/` の一時スクリプトと、記録した差分の読み取りで行う（設計書 §7.3・§7.4）。

### 1.2 実装方針

- **PR の数:** 実装は 1 つの PR にする（設計書 §8）。フェーズは、設計書 §8 の依存の順（フラグ → 上限 → 一時スクリプト）に 3 つに分ける。
- **1 つのコミットで変えるもの:** `Makefile`・`.pre-commit-config.yaml`・`internal/devguard/makefile_test.go` の 3 つは、同じコミットで変える（設計書 §7.1）。
- **契約を変えない:** `finish` の出力の形、番兵、終了コード、プロトコル番号は変えない。`.claude/commands/fixpr.md`・`runpr.md` も変えない（設計書 §1.1）。
- **テストの壊し確認:** 追加・変更するテストは、守る実装を壊して失敗することを確かめ、そのことを commit メッセージに書く（`CLAUDE.md` の「Testing Strategy」）。壊し方は本書に並べない（設計書 §7.1）。
- **変更の前後の関係の確かめ方:** 文書の小さな差分（AC-11・AC-12・AC-13）は、記録した差分の読み取りで確かめる。`Makefile`・`.pre-commit-config.yaml`・Go のファイルの差分（AC-04・AC-05・AC-09）と、キャッシュの共有の前後の比較（AC-06）は、`_checks/` のスクリプトで確かめる。記録した差分の読み取りは文書の変更にしか使えないからである（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」の「Recorded diff reading」）。
- **一時スクリプトの言語:** 3 つのスクリプトはどれもシェル（`#!/bin/bash`）で書く。`git`・`make`・`go list`・`tail -c`・`grep` で足り、ほかの言語を使う理由がない。macOS の `/bin/bash` は 3.2 なので、連想配列や `mapfile` など、3.2 にない機能は使わない。想定運用環境は既定（手元の作業ツリー）で、テストはコミットしない（設計書 §7.3）。
- **上限のテストの形:** 16,384 バイトを超える場合と 16,384 バイト以下の場合は、`TestFinishBuildCheckFailureOutput` を表駆動にし、表の行として持たせる。どの行も同じ準備（`prepareRound`・失敗する make のステップ）と同じ取り出し（区切りのブロックの中身）を使うからである。
- **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは足さない。

### 1.3 計画の際に決めたこと（2026-12-08）

- **AC-06 の変更の前の状態の用意（設計書 §7.3「計画で決めること」）:** スクリプトはコミットを受け取る。そのコミットを、`$TMPDIR` の下に作る一時ディレクトリへのローカルの `git clone` で checkout して測り、測り終えたら一時ディレクトリを消す。マージの基点と PR の head を同じ方法で測る。人が推奨案を選んだ。理由は次の 3 つである。
  - 呼び出し元の作業ツリーを変えない。
  - レビューでスクリプトが変わっても、基点の側を測り直せる。
  - ローカルのパスからの clone なのでネットワークを使わない。`git worktree add` は、エージェントには禁じられている（`.claude/commands/_lib/harness-claude.md` の「shell-run」）ので使わない。

  この前提は、計画を書く際に一度確かめた（2026-12-08）。`$TMPDIR` の下へのローカルの `git clone` で `377a03cd` を checkout し、そこで `make test` を走らせると、終了コード 0 で通った（`ok` の行は 82 行）。

  採らなかった案は、実装を始める前に、今の作業ツリーで変更の前を 1 回測る案である。スクリプトが変わったときに測り直せない。ADR: なし（このタスクの確かめ方の選択で、ほかのタスクを縛らない）。
- **区切りのブロックを作れなかった分岐のテスト（設計書 §7.4）:** `finish` からこの分岐（`internal/fixprguard/worktree.go:397-400`）を通すテストを足す。人が推奨案を選んだ。理由: AC-08 の 3 つの場合のうち、この分岐だけは `finish` から確かめるテストがない。`Worktree.rand` は同じパッケージのフィールド（`worktree.go:68`）なので、失敗する reader に差し替える小さなテストで足りる。ADR: なし（テストの追加で、ほかのタスクを縛らない）。

### 1.4 既存コード調査結果（基準コミット `377a03cd`）

`origin/main`（`377a03cd`）で確かめた。設計書の行番号（`56bac614` の時点）は、下に挙げた箇所ではすべて `377a03cd` と一致した。

- **古いフラグを持つ箇所:** `git grep -n -F -e '-race -v' 377a03cd -- ':!docs/tasks'` を走らせた結果は次の 11 行だった。
  - `Makefile:96`（`make test`）、`:131`（`make test-product`）、`:135`（`make test-dev`）、`:188`（`make doc-guard`）。
  - `.pre-commit-config.yaml:12`（`go-test` フックの `entry`）。
  - `internal/devguard/makefile_test.go:40`（`TestPreCommitGoTestMatchesMakeTest` の `wantTest`）。
  - `CLAUDE.md:221`・`:226`・`:1171`。
  - `docs/dev/adr/0038-deadcode-and-race-free-timing.md:108`・`:109`。これは「経緯」の過去の決定の記録なので変えない。

  `docs/tasks/` の下の過去のタスク文書も変えない。
- **古い上限を持つ箇所:** `git grep -n -F -e '8 << 10' -e '8 KiB' 377a03cd -- internal/fixprguard cmd/fixprguard docs/dev .claude` の結果は 2 行だった（`internal/fixprguard/worktree.go:33` と `docs/dev/guides/fixprguard_guide.md:705`）。定数 `maxBuildOutputTail` の参照は、ほかに `internal/fixprguard/worktree.go:397`（切り出し）と `internal/fixprguard/worktree_flow_test.go:551`・`:564`（テスト）がある。
- **フラグの一致のガード:** 変えずに通るものは次の 3 つである。
  - `TestMakeDocGuardTargets`（`internal/devguard/makefile_test.go:86`）は、`make test` の 1 つ目の `go test` のフラグを `make -n` から読んで比べる。
  - `TestProductDevMakeTargetsRunTestsplit`（`internal/devguard/product_dev_targets_test.go:80`）も、`wantGoTestFlags`（`:38`）で同じように比べる。
  - `TestMakeTestRunsParseNorace`（`internal/transcript/makefile_test.go:106`）は、`make test` が続けて `make test-parse-norace` を走らせることを確かめる。

  `internal/transcript/makefile_test.go:59` の `-v` は `make test-parse-norace` のフラグで、変えない。
- **`-v` の出力を読むもの:** `make doc-guard` のレシピ（`Makefile:188-194`）は、成功したときに `^ok` の行だけを出す。`TestMakeDocGuardOutput`（`internal/devguard/makefile_test.go:130`）の偽の `go` は `-v` の形の行を出すが、絞り込みを確かめる入力なので変えない（設計書 §3.2）。`.github/workflows/`・`tools/` に、`=== RUN`・`--- PASS` を読むものはない。`Makefile` で読むのは `make readme-sync-check`（`Makefile:166-169`）だけで、このターゲットは `-v` を残す。
- **`finish` の失敗の経路:** `runMake`（`internal/fixprguard/worktree.go:385-402`）は、`cmdrunner.ExitError` のときだけ出力の末尾を区切りのブロックにする。make を起動できなかったときと、出力が 64 MiB を超えたとき（`internal/cmdrunner/runner.go:115-117` は `ErrOutputTooLarge` を返し、`ExitError` を返さない）は、`:392-395` の分岐を通る。この分岐は `TestFinishBuildCheckRunnerFailure`（`internal/fixprguard/worktree_flow_test.go:374`）が確かめる。区切りのブロックを作れなかったとき（`:397-400`）は、`finish` から確かめるテストがない。
- **使い回すテストの補助:** `prepareRound`・`prepared.finish`（`internal/fixprguard/worktree_flow_test.go`）、`newTestWorktree`（`internal/fixprguard/test_helpers_git.go:412`）、`makeStep`（`test_helpers_git.go:454`）がある。`prepared.finish` は `Worktree` を作ってすぐに `Finish` を呼ぶので、`Worktree.rand` を差し替えるテストには使えない。`Fence` に失敗させる reader は、`fence_test.go` の `TestFenceGivesUp` が使う `fixedNonces` がある。新しいテストの補助のファイルは要らない。
- **JSON に移す処理:** `stopOutput`（`cmd/fixprguard/main.go:377-390`）は `BuildCheckError` の中身を移すだけである。その事例は `TestStopOutputDetails` の `build_output`（`cmd/fixprguard/main_test.go:1446`）が確かめ、終了コードは `fixprguard.StopBuildChecksFailed` の事例（`:1232`）が確かめる。どちらも変えずに通る。
- **プロトコル番号:** `const Protocol = 10`（`internal/fixprguard/types.go:21`）。変えない。
- **ADR-0038 の食い違いの項:** 「決定」の `:47` にある。#1356 にリンクする項は、`origin/main` ではこの 1 つだけである（`git grep -nE 'issues/1356([^0-9]|$)' 377a03cd -- docs/dev/adr/` の結果は `:47` の 1 行）。そのほかの AC-13 の項目は、要件定義書の PR が書き終えている（`:40`〜`:46`・`:76`〜`:80`・`:94`・`:110`）。
- **`git` の実体:** 手元の `PATH` の最初の `git` は `/Library/Developer/CommandLineTools/usr/bin/git`（xcrun のスタブではない）である。AC-06 の一時スクリプトは、呼び出し元のシェルの `PATH` をそのまま使う。

コードの構成の変更はない。新しいパッケージ・型・テストの補助のファイルは足さない。

## 2. 実装手順

### フェーズ 1: テストの実行経路のフラグ（F-001・F-003）

**対象ファイル:** `Makefile`、`.pre-commit-config.yaml`、`internal/devguard/makefile_test.go`、`CLAUDE.md`、`docs/dev/adr/0038-deadcode-and-race-free-timing.md`

#### ステップ 1-1：5 つの実行経路とガードのテストの期待値から `-v` を外す

次の 6 行を、1 つのコミットで変える（設計書 §3.2・§7.1）。

- [x] `Makefile:96` の `$(GOTEST) -tags test -race -v ./...` を `$(GOTEST) -tags test -race ./...` にする。
- [x] `Makefile:131` の `$(call run_side_tests,product,-tags test -race -v)` を `$(call run_side_tests,product,-tags test -race)` にする。
- [x] `Makefile:135` の `$(call run_side_tests,dev,-tags test -race -v)` を `$(call run_side_tests,dev,-tags test -race)` にする。
- [x] `Makefile:188` の `@out=$$( { $(GOTEST) -tags test -race -v $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \` を `@out=$$( { $(GOTEST) -tags test -race $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \` にする。
- [x] `.pre-commit-config.yaml:12` の `entry: tools/without-git-exec-path.sh go test -tags test -race -v ./...` を `entry: tools/without-git-exec-path.sh go test -tags test -race ./...` にする。
- [x] `internal/devguard/makefile_test.go:40` の `const wantTest = "go test -tags test -race -v ./..."` を `const wantTest = "go test -tags test -race ./..."` にする。確かめる項目は変えない。
- [x] 3 つのファイルのコメントを読み、`-v` があることに頼る記述があれば直す（設計書 §3.2 は、直すコメントを見込んでいない）。直したコメントは、コミットメッセージに書く。
- [x] `TestPreCommitGoTestMatchesMakeTest` の壊し確認をして、コミットメッセージに書く。
- [x] 6 行を変えた後、コミットの前に、コミットするのと同じシェルで `make test` を走らせる。フックはその結果のキャッシュを使える。

**完了条件:** `make test` と `make lint` が通る。この変更の後の最初の `make test` は、全パッケージを走らせ直す（要件定義書 §4.1）。

#### ステップ 1-2：`CLAUDE.md` のフラグの記述から `-v` を外す

- [x] `CLAUDE.md:221`（「Test Commands」の `make test-product` の項）の `` (`-tags test -race -v`) `` を `` (`-tags test -race`) `` にする。
- [x] `CLAUDE.md:226`（pre-commit の `go-test` フックの項）の先頭の `` `go test -tags test -race -v ./...` `` を `` `go test -tags test -race ./...` `` にする。
- [x] `CLAUDE.md:1171`（「Development Notes」の pre-commit の `go test` の記述）の `` `go test -tags test -race -v ./...` `` を `` `go test -tags test -race ./...` `` にする。
- [x] 「Test Commands」の直接実行の例（`CLAUDE.md:232-233`）は変えない（要件定義書 §2.3）。

**完了条件:** `make doc-guard` が通る。

#### ステップ 1-3：ADR-0038 の食い違いの項を削る

- [x] `docs/dev/adr/0038-deadcode-and-race-free-timing.md:47` の「**食い違い：**」の項を、行ごと削る。ほかの行は変えない。
- [x] この削除は、[adr.md](../../dev/conventions/adr.md) の編集上の訂正の 2 つ目の種類（食い違いの項の削除）である。コミットメッセージに訂正の行を書き、PR の説明に訂正の段落を書く（[requirements_process.md](../../dev/conventions/requirements_process.md)「Recording in the PR description」）。「経緯」には項を足さない。
- [x] PR を作る直前に、`git fetch origin main` の後で `git grep -nE 'issues/1356([^0-9]|$)' origin/main -- docs/dev/adr/` を走らせる。「決定」にあってこの食い違いを述べる項が、ほかに増えていないことを確かめる（[adr.md](../../dev/conventions/adr.md)「Discrepancy statements」）。増えていれば、`main` を取り込んでから、その項も削る。

**完了条件:** `make doc-guard` が通る（`TestADRRecords` を含む）。

### フェーズ 2: `finish` が返す末尾の上限（F-002・F-003）

**対象ファイル:** `internal/fixprguard/worktree.go`、`internal/fixprguard/worktree_flow_test.go`、`docs/dev/guides/fixprguard_guide.md`

#### ステップ 2-1：上限を 16 KiB にする

- [x] `internal/fixprguard/worktree.go:33` の `maxBuildOutputTail = 8 << 10` を `maxBuildOutputTail = 16 << 10` にする。直前のコメント（`:31-32`）は変えない。

**完了条件:** `make test` が通る。

#### ステップ 2-2：`TestFinishBuildCheckFailureOutput` を表駆動にする

設計書 §7.1 のとおりに改める。

- [x] 期待する長さと末尾を、定数 `maxBuildOutputTail` ではなく、テストの中に書いた値 16,384 で求める。
- [x] どの行も、標準エラー出力は空にせず、改行で終わらない値にする（連結が改行で終わらないようにするため）。`Fence` は、改行で終わらないデータに改行を足すので（`internal/fixprguard/fence.go:49-51`）、そうしておけば区切りのブロックの中身を一意に取り出せる。
- [x] 16,384 バイトを超える行を作る。標準出力だけでは 16,384 バイト以下で、標準出力と標準エラー出力の連結が 16,384 バイトを超えるようにする。標準出力は、切り出す位置の前と後で違う内容にする。区切りのブロックの中身が、連結の末尾 16,384 バイトとバイト単位で一致することを確かめる。
- [x] 連結がちょうど 16,384 バイトの行と、16,384 バイトより短い行を作る。区切りのブロックの中身が、連結の全体と一致することを確かめる。
- [x] 今の確かめ（区切りの行、`stage` が `test` であること、コミットしないこと）は、どの行でも残す。
- [x] 壊し確認をして、コミットメッセージに書く。

**完了条件:** 3 つの行が通り、`make test` が通る。

#### ステップ 2-3：区切りのブロックを作れなかったときのテストを足す

- [x] `internal/fixprguard/worktree_flow_test.go` に、`test` の `stage` の make を失敗させるテスト `TestFinishBuildCheckFenceFailure` を足す。手順は次のとおりである。
  - 基準値と判定した集合は `prepareRound` で用意する。
  - `newTestWorktree` で `Worktree` を作り、`Worktree.rand` を失敗する reader に差し替える（`fixedNonces` に何も渡さなければ、最初の読み取りが `io.EOF` で失敗する）。
  - `fmt` の make は成功させ、`test` の make は `TestFinishBuildCheckFailureOutput` と同じく `*cmdrunner.ExitError` で失敗させたうえで、`Finish` を直接呼ぶ。

  make を起動できなかったときの分岐（`worktree.go:392-395`）も、`ErrBuildChecksFailed` を返し、`*BuildCheckError` を返さない。そのため、入力は `Fence` の失敗の分岐だけを通るものにする。
- [x] このテストは、エラーが `ErrBuildChecksFailed` であること、`*BuildCheckError` でないこと（`stage` と `output` を持たない）、コミットしないことを確かめる。
- [x] 壊し確認をして、コミットメッセージに書く。

**完了条件:** `TestFinishBuildCheckFenceFailure` が通る。

#### ステップ 2-4：ガイドの上限の値を直す

- [x] `docs/dev/guides/fixprguard_guide.md:705` の `出力の末尾 8 KiB を区切りのブロックにしたもの` を `出力の末尾 16 KiB を区切りのブロックにしたもの` にする。ほかの箇所は変えない。

**フェーズ 2 の完了条件:** `make fmt`・`make test`・`make lint` が通る。

### フェーズ 3: 一時スクリプトと確かめの記録

**対象ファイル:** `docs/tasks/0155_build_check_failure_log/_checks/` の下の 3 つのスクリプト、本書

一時スクリプトは、[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」に従う。必須の 4 つの性質（目的のものを検出する、正常なときに検出しない、フェイルクローズする、呼び出し元を汚さない）を持たせ、それを超える防御は入れない。どのスクリプトも、通ったか通らなかったかを終了コードで示し、各確かめの結果を 1 行ずつ出す。

#### ステップ 3-1：差分の範囲を確かめるスクリプト（AC-04・AC-05・AC-09）

- [ ] `_checks/diff_scope.sh` を書く。マージの基点と、比べるコミットを引数で受け取り、2 つのコミットの間の差分について、次の確かめを行う。
  - `makefile-precommit`: `Makefile` と `.pre-commit-config.yaml` の差分が、ステップ 1-1 の 5 か所から `-v` を除くことと、コメントの行の直しに限られる。コメントの行の直しとは、差分のかたまり（hunk）のうち、`-v` を除く変更の行を除いて残る削除した行と足した行が、どれもコメントの行で、足した行が 1 行以上あるものをいう。削除した行と足した行の数は違ってよい（`guard-test` でも同じ）。行を消すだけの変更や、行をコメントにする変更は含まない。`\` で終わる行と、前の空白を除いて `//go:` で始まる行は、次の行の読み方やビルドの対象を変えうるので、コメントの行として扱わない。5 か所の `-v` の削除は、どれも差分にある。
  - `guard-test`: `internal/devguard/makefile_test.go` の差分が、`wantTest` の値から `-v` を除くことと、コメントの行の直しに限られ、`wantTest` の変更は差分にある。`internal/devguard/` と `internal/doctestutil/` の下で差分を持つファイルは、`makefile_test.go` だけである。つまり、`wantGoTestFlags` を持つ `product_dev_targets_test.go` と、`internal/doctestutil/` などにあるフラグを読む補助の関数は、差分に入らない。
  - `contract-unchanged`: `.claude/commands/fixpr.md`・`.claude/commands/runpr.md`・`internal/fixprguard/types.go` に差分がない。
- [ ] `makefile-precommit` と `guard-test` が受け入れたコメントの行の直しを、ファイルごとに、削除した行と足した行の組として出力に並べる。受け入れたものがないときは、ないことを出力する。その直しがフラグや出力を説明するコメントの直しに限られること（要件定義書の AC-04・AC-05 の「それに伴う」）は、スクリプトでは判定できないので、§7.4 に記録したこの出力を PR のレビューで読んで確かめる（§7.1 の AC-04・AC-05 の manual）。読むときは、その直しが make や Go によるファイルの読み方を変えないことも確かめる。出力するときは、制御文字を見える形にする。
- [ ] コミットを読めないとき、ファイルを読めないときは、通ったと報告しない。
- [ ] このスクリプトは作業ツリーを読まないので、壊し確認の壊し方は、引数に渡すコミットの組で作る（確かめの条件を満たさないことが分かっている既存のコミットの組など）。

#### ステップ 3-2：失敗箇所が末尾に残ることを確かめるスクリプト（AC-10）

- [ ] `_checks/failure_tail.sh` を書く。手順は設計書 §7.3「AC-10 の確かめ」のとおりで、次の確かめを行う。
  - `package`: `go list -tags test ./...` の順でテストのファイルを持つ最初のパッケージを選べ、置こうとする名前のテストのファイルがまだない（`377a03cd` では `github.com/isseis/yt2column/cmd/chief` で、パッケージの名前は `main` である）。
  - `fail-lines`: `make test` が失敗し、標準出力と標準エラー出力をこの順に連結した末尾 16,384 バイトに、置いたテストの `--- FAIL: <テスト名>` の行と、そのパッケージの `FAIL`・タブ・インポートパスの行の両方がある。
  - `others-pass`: 連結した出力の全体に、置いたテスト以外の `--- FAIL:` の行と、そのパッケージ以外の `FAIL` の行がない。ほかの各パッケージの結果の行（`ok` か `?`）が、出力の全体にある。
- [ ] 置いたテストのファイルは、スクリプトがどう終わっても消す（シグナルによる終了を含む）。ほかのファイルは変えない。消すのは、この実行が自分で作ったファイルだけである。同じ名前のファイルが前からあって `package` が失敗したときは、そのファイルを消さない。

#### ステップ 3-3：キャッシュの共有を確かめるスクリプト（AC-06）

- [ ] `_checks/cache_set.sh` を書く。マージの基点と比べるコミットを引数で受け取る。それぞれのコミットについて、§1.3 の決定のとおり一時 clone で、設計書 §7.3「AC-06 の確かめ」の手順を行い、次の確かめを行う。
  - `result-lines`: 1 回目の `make test` と 2 回目の `go test` が、どちらも終了コード 0 で終わる。`go list -tags test ./...` は 1 つ以上のパッケージを挙げ、その各パッケージについて、2 回目の `go test` の出力から結果の行（行頭が `ok` か `?` の行）をちょうど 1 行ずつ取り出せる。
  - `base-cache-works`: マージの基点の 2 回目の実行で、テストを持つパッケージの少なくとも 1 つが `(cached)` である。
  - `subset`: 比べるコミットの `(cached)` でないパッケージの集合が、マージの基点の集合と同じか、その一部である。
- [ ] 2 回目に走らせるコマンドは、測る側の clone の `make -n test` が出す 1 つ目の `go test` から読み、フラグを決め打ちにしない（設計書 §7.3）。`make test` と 2 回目の `go test` は、スクリプトを走らせたシェルの `PATH` で走らせる。
- [ ] clone はネットワークを使わないローカルのパスから作る。clone は、スクリプトがどう終わっても消す。消すのは、この実行が作った一時ディレクトリだけで、作れなかったときは何も消さない。呼び出し元の作業ツリーとリポジトリの参照は変えない。
- [ ] スクリプトを、測る段と判定する段に分ける。
  - 測る段は、各コミットの `go list` の出力、`make test` の終了コード、2 回目の `go test` の出力と終了コードを、作業ツリーの外のディレクトリに残し、その場所を出力する。
  - 判定する段は、残したファイルだけを読み、測る段なしでも走らせられるようにする。2 つの `(cached)` でないパッケージの集合も出力する。
  - 測る段は、1 つのコミットにつき新しいディレクトリでの `-race` 付きのビルドと全テストを含むので、1 回で 10 分を超えうる。そこで、コミットしたスクリプトで測る段を 1 回だけ走らせ、その結果を壊し確認と予定の実行の両方に使う。
  - 壊し確認は、残したファイルの写しを変えて判定する段に与える。予定の実行の記録は、変えていない元のファイルを判定する段に与えた結果とする。
- [ ] 測定のファイルは、clone の一時ディレクトリとは別の、`$TMPDIR` の下のディレクトリに置く。clone を消しても測定のファイルは残る。走らせた者は、§7.2 と §7.4 の記録をコミットした後で、そのディレクトリを消す。

#### ステップ 3-4：壊し確認と実行の記録

- [ ] 3 つのスクリプトを先にコミットし、作業ツリーに変更がない状態で、各確かめが少なくとも 1 つの壊し方で失敗することを確かめる。結果は §7.2 の一時スクリプトの記録に書く。`failure_tail.sh` の壊し方は作業ツリーの変更で作り、次の手順の前に戻す。`diff_scope.sh` と `cache_set.sh` は作業ツリーを読まないので、壊し方は、ステップ 3-1・3-3 のとおり、引数のコミットの組か、作業ツリーの外に残した測定のファイルで作る。どちらも作業ツリーにもリポジトリにも何も残さない。
- [ ] §7.2 の「予定の実行」のとおりに 3 つのスクリプトを走らせ、実行の記録を書いてコミットする。`make test` を含む `failure_tail.sh` と `cache_set.sh` は、合わせて十数分から 30 分ほどかかるので、バックグラウンドで走らせる。負荷による時間の判定の揺れを避けるため、2 つのスクリプトは同時に走らせず、1 つずつ走らせる（`cache_set.sh` は、2 つのコミットを 1 つずつ測る）。
- [ ] 実行が通らなかったときは、[requirements_process.md](../../dev/conventions/requirements_process.md)「A run that fails」に従い、原因を調べて実装か前提を直し、そのコミットの後で走らせ直す。
- [ ] 記録した後で次のどれかに当たるときは、当たるスクリプトを、その変更を含む新しいコミットで走らせ直し、実行の記録を置き換える（§7.2、`diff_scope.sh` と `cache_set.sh` は §7.4 も）。走らせ直すスクリプトが 2 つ以上あるときも、上の項のとおり 1 つずつ走らせる。
  - `diff_scope.sh`: このスクリプトが見るファイルを変えたとき、または `main` を取り込んでマージの基点が動いたとき（ステップ 1-3 を含む）。
  - `failure_tail.sh` と `cache_set.sh`: `go test` の結果に効くファイルを変えたとき、または `main` を取り込んだとき（ステップ 1-3 を含む）。どちらも、測る作業ツリーの状態が変わり、`cache_set.sh` はマージの基点も変わるからである。
  - PR を作る前は `/runplan` のエージェントが走らせ直す。PR を作った後に当たったとき（`/fixpr` の変更や `/mergemain` による `main` の取り込みを含む）は、マージを決める人か、その人が指示したエージェントが、マージの前に走らせ直して記録を置き換える（requirements_process.md「Right before the merge」と同じ扱い）。`/runpr` は `_checks/` のスクリプトを走らせない。
- [ ] AC-11・AC-12・AC-13 の記録した差分の読み取りを、§7.3 の形で記録する。

**フェーズ 3 の完了条件:** 各確かめの壊しの記録（確かめた内容のコミットの ID、壊し方、終了コード）と、3 つのスクリプトの実行の記録（コミットの ID と結果）が §7 にある。`diff_scope.sh` と `cache_set.sh` の出力と 2 つのコミットの ID が §7.4 にある。§7.3 の差分の記録がある。走らせた後の `git status --short` が空で、`cache_set.sh` の測定のディレクトリを消してある。

### PR-1 作成ポイント: flags, output tail, and checks

**対象ステップ**: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `fix(0155): finish の build-checks-failed の出力に失敗したテストとパッケージを残す`

**レビュー観点**: `-v` を外すのが 5 つの実行経路だけで、test-parse-norace・readme-sync-check・結合テストのターゲットは変えていないこと / TestFinishBuildCheckFailureOutput の行が、上限の値と、連結に対する切り出しの位置を確かめていること / 3 つの一時スクリプトのフェイルクローズと後始末、および記録 / ADR-0038 の食い違いの項の削除を編集上の訂正として記録していること

**実装モデル要件**: standard+high-review

**判定理由**: PR の最後に置いた複雑なステップ（ステップ 3-3 の一時スクリプトはマージの基点の `-v` 付きの出力の読み取りをフェイルクローズで行い、ステップ 3-2・3-3 の一時スクリプトは置いたファイルと一時 clone をどの終わり方でも消す）に当たる。軽いモデルでは、読めない出力で通ったと報告したり、作業ツリーにファイルを残したりするおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン

### 3.1 マイルストーン

| マイルストーン | 成果物 | 完了の判定 |
|---|---|---|
| M1: フラグ | ステップ 1-1〜1-3 のコミット | `make test`・`make lint`・`make doc-guard` が通る |
| M2: 上限 | ステップ 2-1〜2-4 のコミット | `make fmt`・`make test`・`make lint` が通る |
| M3: 確かめ | 3 つの一時スクリプト、その記録、記録した差分の読み取り | §7 のすべての行に結果がある |

M3 の `cache_set.sh` と `failure_tail.sh` は、M1 と M2 の後に走らせる（設計書 §8）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2 / 3-3 / 3-4 | 5 つの実行経路の `-v` の削除、`maxBuildOutputTail` の 16 KiB への変更とテスト、文書の更新、一時スクリプトと確かめの記録 | standard+high-review | auto |

## 4. テスト戦略

- **単体テスト:**
  - `TestFinishBuildCheckFailureOutput` を、上限を超える行と超えない行を持つ表駆動に改める（ステップ 2-2）。
  - `TestFinishBuildCheckFenceFailure` を足す（ステップ 2-3）。
  - `TestPreCommitGoTestMatchesMakeTest` の期待値から `-v` を外す（ステップ 1-1）。
- **変えずに通る既存のテスト:**
  - フラグの一致: `TestMakeDocGuardTargets`、`TestProductDevMakeTargetsRunTestsplit`、`TestMakeTestRunsParseNorace`、`TestMakeDocGuardOutput`。
  - `finish` の失敗と JSON への移し: `TestFinishBuildCheckRunnerFailure`、`cmd/fixprguard/main_test.go` の `TestStopOutputDetails` と終了コードの事例。
  - ADR の書式: `TestADRRecords`。
- **結合テスト:** 恒久の結合テストは足さない。実際の `make test` を走らせる確かめは、一時スクリプト `failure_tail.sh`（AC-10）と `cache_set.sh`（AC-06）で、PR で 1 回行う（設計書 §7.2・§7.3）。
- **後方互換:** `finish` の出力の形・番兵・終了コードは変わらない。これは上の既存のテストが通り続けることで確かめる。これは AC-08 の確かめである。プロトコル番号と手順書に差分がないことは、`diff_scope.sh` が確かめる（AC-09）。
- **セキュリティ:** 出力を区切りのブロックで返すことは、`TestFinishBuildCheckFailureOutput` の区切りの確かめと `fence_test.go` の既存のテストが確かめ続ける（設計書 §7.5）。

## 5. リスク管理

| リスク | 対策 |
|---|---|
| フラグの変更の後、最初の `make test` と pre-commit のフックが全パッケージを走らせ直し、ステップ 1-1 のコミットが遅くなる | 想定どおりの 1 回だけのコストとして受け入れる（要件定義書 §4.1）。ステップ 1-1 の 6 行を変えた後、コミットの前に同じシェルで `make test` を走らせておけば、フックはその結果を使える |
| `cache_set.sh` の一時 clone で、作業ツリーにだけある無視されたファイルに頼るテストが落ちる（`377a03cd` では通ることを確かめた。§1.3） | スクリプトは通ったと報告しない。「A run that fails」に従い、原因を調べて前提かスクリプトを直し、記録を書き直す |
| `failure_tail.sh` が途中で止まり、置いたテストのファイルが作業ツリーに残る | スクリプトがどう終わっても消す（ステップ 3-2）。走らせた後に `git status --short` が空であることを確かめる |
| マージの前に作られた PR のブランチは、`main` を取り込むまで `-v` 付きで `make test` を走らせる | 受け入れる（設計書 §8）。利用者への説明は PR の説明に書く |
| インストール済みの `fixprguard` は、入れ直すまで 8 KiB の末尾を返す | マージの後に、利用者が最新の `main` から `make install-fixprguard` を実行する（§9）。プロトコル番号は上げないので、古いバイナリも動く |
| エスケープで長くなる出力やシェルでの読み取りで、エージェントに `output` の末尾が届かない | 設計書 §6.2 のとおり受け入れる。`/fixpr` は安全側に止まる |

日程のリスクは小さい。変更は数行で、時間がかかるのは `make test` を含む一時スクリプトの実行だけである。

## 6. 実装チェックリスト

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2 / 3-3 / 3-4）

## 7. 受け入れ基準の検証

### 7.1 検証の表

| AC | 種類 | 確かめ | 実装 |
|---|---|---|---|
| AC-01 | static | `internal/devguard/makefile_test.go::TestPreCommitGoTestMatchesMakeTest`（`make test` の 1 つ目の `go test` が `go test -tags test -race ./...` であること）、`internal/transcript/makefile_test.go::TestMakeTestRunsParseNorace`（その後に `make test-parse-norace` を走らせること） | ステップ 1-1 |
| AC-02 | static | `internal/devguard/makefile_test.go::TestPreCommitGoTestMatchesMakeTest`（フックの `entry`） | ステップ 1-1 |
| AC-03 | static | `internal/devguard/makefile_test.go::TestMakeDocGuardTargets`、`internal/devguard/product_dev_targets_test.go::TestProductDevMakeTargetsRunTestsplit` | ステップ 1-1 |
| AC-04 | diff・manual | diff: `_checks/diff_scope.sh` の `makefile-precommit`（§7.4）。manual: PR のレビューで、§7.4 の出力に並んだ `Makefile`・`.pre-commit-config.yaml` のコメントの行の直しが、フラグや出力を説明するコメントの直しに限られることを読む | ステップ 1-1 |
| AC-05 | static・diff・manual | static: AC-01・AC-03 の 4 つのテストが `make test` で通ること。diff: `_checks/diff_scope.sh` の `guard-test`（`makefile_test.go` の差分の範囲と、`product_dev_targets_test.go`・補助の関数を変えていないこと。§7.4）。manual: PR のレビューで、§7.4 の出力に並んだ `makefile_test.go` のコメントの行の直しが、フラグの変更に伴う直しに限られることを読む | ステップ 1-1 |
| AC-06 | diff | `_checks/cache_set.sh`（マージの基点と比べるコミットの比較。§7.4） | ステップ 1-1 |
| AC-07 | test | `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckFailureOutput`（上限を超える行、ちょうど 16,384 バイトの行、短い行） | ステップ 2-1・2-2 |
| AC-08 | test | 区切りのブロックの `output` を持つ場合は `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckFailureOutput` と `cmd/fixprguard/main_test.go::TestStopOutputDetails`。make を起動できなかった場合と 64 MiB を超えた場合は `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckRunnerFailure`。区切りのブロックを作れなかった場合は `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckFenceFailure`。終了コードは `cmd/fixprguard/main_test.go` の `StopBuildChecksFailed` の事例 | ステップ 2-3 |
| AC-09 | diff | `_checks/diff_scope.sh` の `contract-unchanged`（§7.4） | なし（変えないこと） |
| AC-10 | test | `_checks/failure_tail.sh`（§7.2 の記録） | ステップ 1-1・2-1 |
| AC-11 | diff・manual | diff: 記録した差分の読み取り（§7.3、比べるパス `docs/dev/guides/fixprguard_guide.md`）。manual: PR のレビューで、行の内容が実装と合うことを読む（設計書 §1.4 H-03） | ステップ 2-4 |
| AC-12 | diff | 記録した差分の読み取り（§7.3、比べるパス `CLAUDE.md`） | ステップ 1-2 |
| AC-13 | static・diff・manual | static: `internal/devguard/adr_test.go::TestADRRecords`（ADR の書式）。diff: 記録した差分の読み取り（§7.3、比べるパス `docs/dev/adr/0038-deadcode-and-race-free-timing.md`。差分が食い違いの項の削除に限られること）。manual: PR のレビューで、AC-13 の各項目の内容を読む | ステップ 1-3 |

### 7.2 一時スクリプトの記録

どのスクリプトも、予定の実行の後に走らせ直す条件は、ステップ 3-4 のとおりである。

#### `_checks/diff_scope.sh`

- **スクリプト:** `docs/tasks/0155_build_check_failure_log/_checks/diff_scope.sh`。マージの基点と比べるコミットの間の差分の範囲を確かめる。確かめる AC: AC-04・AC-05・AC-09。
- **確かめ:** `makefile-precommit`、`guard-test`、`contract-unchanged`。各確かめは、少なくとも 1 つの壊し方で失敗する。
- **予定の実行:** PR を作る前に、`/runplan` のエージェントが、フェーズ 1・2 を終えたコミットを比べるコミットにして 1 回走らせる。
- **テスト:** コミットしない。
- **壊しの記録:** （`/runplan` が書く）
- **実行の記録:** （`/runplan` が書く。出力と 2 つのコミットの ID は §7.4 に残し、ここからはそれを指す）

#### `_checks/failure_tail.sh`

- **スクリプト:** `docs/tasks/0155_build_check_failure_log/_checks/failure_tail.sh`。最初のテストを持つパッケージのテストを 1 つ失敗させた `make test` の出力の末尾 16,384 バイトに、失敗の行が残ることを確かめる。確かめる AC: AC-10。
- **確かめ:** `package`、`fail-lines`、`others-pass`。各確かめは、少なくとも 1 つの壊し方で失敗する。
- **予定の実行:** PR を作る前に、フェーズ 1・2 を終えたコミットの作業ツリーで、`/runplan` のエージェントが 1 回走らせる。
- **テスト:** コミットしない。
- **壊しの記録:** （`/runplan` が書く）
- **実行の記録:** （`/runplan` が書く）

#### `_checks/cache_set.sh`

- **スクリプト:** `docs/tasks/0155_build_check_failure_log/_checks/cache_set.sh`。マージの基点と比べるコミットのそれぞれで、`make test` の後の 2 回目の `go test` で `(cached)` にならないパッケージの集合を比べる。確かめる AC: AC-06。
- **確かめ:** `result-lines`、`base-cache-works`、`subset`。各確かめは、少なくとも 1 つの壊し方で失敗する。
- **予定の実行:** PR を作る前に、`/runplan` のエージェントが、フェーズ 1・2 を終えたコミットを比べるコミットにして 1 回走らせる。
- **テスト:** コミットしない。
- **壊しの記録:** （`/runplan` が書く）
- **実行の記録:** （`/runplan` が書く。出力（2 つの集合を含む）と 2 つのコミットの ID は §7.4 に残し、ここからはそれを指す）

### 7.3 記録した差分の読み取り

AC-11・AC-12・AC-13 は、文書の小さな差分なので、記録した差分の読み取りで確かめる（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」）。`/runplan` が、ステップ 1-2・1-3・2-4 を実装したコミットの後で、決まったコマンドを走らせて、下の形で記録する。

Diff record (AC-11):

- Compared paths: `docs/dev/guides/fixprguard_guide.md`

Diff record (AC-12):

- Compared paths: `CLAUDE.md`

Diff record (AC-13):

- Compared paths: `docs/dev/adr/0038-deadcode-and-race-free-timing.md`

### 7.4 diff スクリプトの出力

`diff_scope.sh`（AC-04・AC-05・AC-09）と `cache_set.sh`（AC-06）は `diff` の確かめのスクリプトなので、`/runplan` が、出力の全体と、マージの基点と比べるコミットの ID をここに記録する（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」の「Script」）。出力はコードブロックに入れる。`diff_scope.sh` の出力には受け入れたコメントの行の直しが並び（ステップ 3-1）、PR のレビューはそれを AC-04・AC-05 の manual の確かめで読む。

## 8. 成功基準

- **機能:** §7.1 のすべての AC に、確かめの結果がある。`failure_tail.sh` が、失敗したテストとパッケージの行が末尾に残ることを示している。
- **品質:** `make fmt`・`make test`・`make lint`・`make doc-guard` が通る。追加・変更したテストは、壊し確認の結果をコミットメッセージに持つ。
- **セキュリティ:** `finish` は出力を区切りのブロックで返し続ける（AC-07・AC-08）。プロトコル番号と `/fixpr`・`/runpr` の手順書は変わらない（AC-09）。
- **文書:** `CLAUDE.md`・ガイド・ADR-0038 が実装と一致している（AC-11〜AC-13）。ADR-0038 の食い違いの項の削除が、編集上の訂正としてコミットメッセージと PR の説明に記録されている。

## 9. 次のステップ

- PR-1 のマージの後、利用者が最新の `main` から `make install-fixprguard` を実行し、`fixprguard` を入れ直す（要件定義書 §4.4）。
- PR-1 のマージの後、`/runpr` が #1356 を閉じる（タスクの最後の計画の PR であるため）。
- 開いている PR のブランチは、`main` を取り込んだ後に `-v` なしの `make test` を走らせる（設計書 §8）。

## 変更履歴

- 2026-12-08 承認（isseis、#1361）
