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

- [x] `_checks/diff_scope.sh` を書く。マージの基点と、比べるコミットを引数で受け取り、2 つのコミットの間の差分について、次の確かめを行う。
  - `makefile-precommit`: `Makefile` と `.pre-commit-config.yaml` の差分が、ステップ 1-1 の 5 か所から `-v` を除くことと、コメントの行の直しに限られる。コメントの行の直しとは、差分のかたまり（hunk）のうち、`-v` を除く変更の行を除いて残る削除した行と足した行が、どれもコメントの行で、足した行が 1 行以上あるものをいう。削除した行と足した行の数は違ってよい（`guard-test` でも同じ）。行を消すだけの変更や、行をコメントにする変更は含まない。`\` で終わる行と、前の空白を除いて `//go:` で始まる行は、次の行の読み方やビルドの対象を変えうるので、コメントの行として扱わない。5 か所の `-v` の削除は、どれも差分にある。
  - `guard-test`: `internal/devguard/makefile_test.go` の差分が、`wantTest` の値から `-v` を除くことと、コメントの行の直しに限られ、`wantTest` の変更は差分にある。`internal/devguard/` と `internal/doctestutil/` の下で差分を持つファイルは、`makefile_test.go` だけである。つまり、`wantGoTestFlags` を持つ `product_dev_targets_test.go` と、`internal/doctestutil/` などにあるフラグを読む補助の関数は、差分に入らない。
  - `contract-unchanged`: `.claude/commands/fixpr.md`・`.claude/commands/runpr.md`・`internal/fixprguard/types.go` に差分がない。
- [x] `makefile-precommit` と `guard-test` が受け入れたコメントの行の直しを、ファイルごとに、削除した行と足した行の組として出力に並べる。受け入れたものがないときは、ないことを出力する。その直しがフラグや出力を説明するコメントの直しに限られること（要件定義書の AC-04・AC-05 の「それに伴う」）は、スクリプトでは判定できないので、§7.4 に記録したこの出力を PR のレビューで読んで確かめる（§7.1 の AC-04・AC-05 の manual）。読むときは、その直しが make や Go によるファイルの読み方を変えないことも確かめる。出力するときは、制御文字を見える形にする。
- [x] コミットを読めないとき、ファイルを読めないときは、通ったと報告しない。
- [x] このスクリプトは作業ツリーを読まないので、壊し確認の壊し方は、引数に渡すコミットの組で作る（確かめの条件を満たさないことが分かっている既存のコミットの組など）。

#### ステップ 3-2：失敗箇所が末尾に残ることを確かめるスクリプト（AC-10）

- [x] `_checks/failure_tail.sh` を書く。手順は設計書 §7.3「AC-10 の確かめ」のとおりで、次の確かめを行う。
  - `package`: `go list -tags test ./...` の順でテストのファイルを持つ最初のパッケージを選べ、置こうとする名前のテストのファイルがまだない（`377a03cd` では `github.com/isseis/yt2column/cmd/chief` で、パッケージの名前は `main` である）。
  - `fail-lines`: `make test` が失敗し、標準出力と標準エラー出力をこの順に連結した末尾 16,384 バイトに、置いたテストの `--- FAIL: <テスト名>` の行と、そのパッケージの `FAIL`・タブ・インポートパスの行の両方がある。
  - `others-pass`: 連結した出力の全体に、置いたテスト以外の `--- FAIL:` の行と、そのパッケージ以外の `FAIL` の行がない。ほかの各パッケージの結果の行（`ok` か `?`）が、出力の全体にある。
- [x] 置いたテストのファイルは、スクリプトがどう終わっても消す（シグナルによる終了を含む）。ほかのファイルは変えない。消すのは、この実行が自分で作ったファイルだけである。同じ名前のファイルが前からあって `package` が失敗したときは、そのファイルを消さない。

#### ステップ 3-3：キャッシュの共有を確かめるスクリプト（AC-06）

- [x] `_checks/cache_set.sh` を書く。マージの基点と比べるコミットを引数で受け取る。それぞれのコミットについて、§1.3 の決定のとおり一時 clone で、設計書 §7.3「AC-06 の確かめ」の手順を行い、次の確かめを行う。
  - `result-lines`: 1 回目の `make test` と 2 回目の `go test` が、どちらも終了コード 0 で終わる。`go list -tags test ./...` は 1 つ以上のパッケージを挙げ、その各パッケージについて、2 回目の `go test` の出力から結果の行（行頭が `ok` か `?` の行）をちょうど 1 行ずつ取り出せる。
  - `base-cache-works`: マージの基点の 2 回目の実行で、テストを持つパッケージの少なくとも 1 つが `(cached)` である。
  - `subset`: 比べるコミットの `(cached)` でないパッケージの集合が、マージの基点の集合と同じか、その一部である。
- [x] 2 回目に走らせるコマンドは、測る側の clone の `make -n test` が出す 1 つ目の `go test` から読み、フラグを決め打ちにしない（設計書 §7.3）。`make test` と 2 回目の `go test` は、スクリプトを走らせたシェルの `PATH` で走らせる。
- [x] clone はネットワークを使わないローカルのパスから作る。clone は、スクリプトがどう終わっても消す。消すのは、この実行が作った一時ディレクトリだけで、作れなかったときは何も消さない。呼び出し元の作業ツリーとリポジトリの参照は変えない。
- [x] スクリプトを、測る段と判定する段に分ける。
  - 測る段は、各コミットの `go list` の出力、`make test` の終了コード、2 回目の `go test` の出力と終了コードを、作業ツリーの外のディレクトリに残し、その場所を出力する。
  - 判定する段は、残したファイルだけを読み、測る段なしでも走らせられるようにする。2 つの `(cached)` でないパッケージの集合も出力する。
  - 測る段は、1 つのコミットにつき新しいディレクトリでの `-race` 付きのビルドと全テストを含むので、1 回で 10 分を超えうる。そこで、コミットしたスクリプトで測る段を 1 回だけ走らせ、その結果を壊し確認と予定の実行の両方に使う。
  - 壊し確認は、残したファイルの写しを変えて判定する段に与える。予定の実行の記録は、変えていない元のファイルを判定する段に与えた結果とする。
- [x] 測定のファイルは、clone の一時ディレクトリとは別の、`$TMPDIR` の下のディレクトリに置く。clone を消しても測定のファイルは残る。走らせた者は、§7.2 と §7.4 の記録をコミットした後で、そのディレクトリを消す。

#### ステップ 3-4：壊し確認と実行の記録

- [x] 3 つのスクリプトを先にコミットし、作業ツリーに変更がない状態で、各確かめが少なくとも 1 つの壊し方で失敗することを確かめる。結果は §7.2 の一時スクリプトの記録に書く。`failure_tail.sh` の壊し方は作業ツリーの変更で作り、次の手順の前に戻す。`diff_scope.sh` と `cache_set.sh` は作業ツリーを読まないので、壊し方は、ステップ 3-1・3-3 のとおり、引数のコミットの組か、作業ツリーの外に残した測定のファイルで作る。どちらも作業ツリーにもリポジトリにも何も残さない。
- [x] §7.2 の「予定の実行」のとおりに 3 つのスクリプトを走らせ、実行の記録を書いてコミットする。`make test` を含む `failure_tail.sh` と `cache_set.sh` は、合わせて十数分から 30 分ほどかかるので、バックグラウンドで走らせる。負荷による時間の判定の揺れを避けるため、2 つのスクリプトは同時に走らせず、1 つずつ走らせる（`cache_set.sh` は、2 つのコミットを 1 つずつ測る）。
- [x] 実行が通らなかったときは、[requirements_process.md](../../dev/conventions/requirements_process.md)「A run that fails」に従い、原因を調べて実装か前提を直し、そのコミットの後で走らせ直す。
- [x] 記録した後で次のどれかに当たるときは、当たるスクリプトを、その変更を含む新しいコミットで走らせ直し、実行の記録を置き換える（§7.2、`diff_scope.sh` と `cache_set.sh` は §7.4 も）。走らせ直すスクリプトが 2 つ以上あるときも、上の項のとおり 1 つずつ走らせる。
  - `diff_scope.sh`: このスクリプトが見るファイルを変えたとき、または `main` を取り込んでマージの基点が動いたとき（ステップ 1-3 を含む）。
  - `failure_tail.sh` と `cache_set.sh`: `go test` の結果に効くファイルを変えたとき、または `main` を取り込んだとき（ステップ 1-3 を含む）。どちらも、測る作業ツリーの状態が変わり、`cache_set.sh` はマージの基点も変わるからである。
  - PR を作る前は `/runplan` のエージェントが走らせ直す。PR を作った後に当たったとき（`/fixpr` の変更や `/mergemain` による `main` の取り込みを含む）は、マージを決める人か、その人が指示したエージェントが、マージの前に走らせ直して記録を置き換える（requirements_process.md「Right before the merge」と同じ扱い）。`/runpr` は `_checks/` のスクリプトを走らせない。
- [x] AC-11・AC-12・AC-13 の記録した差分の読み取りを、§7.3 の形で記録する。

**フェーズ 3 の完了条件:** 各確かめの壊しの記録（確かめた内容のコミットの ID、壊し方、終了コード）と、3 つのスクリプトの実行の記録（コミットの ID と結果）が §7 にある。`diff_scope.sh` と `cache_set.sh` の出力と 2 つのコミットの ID が §7.4 にある。§7.3 の差分の記録がある。走らせた後の `git status --short` が空で、`cache_set.sh` の測定のディレクトリを消してある。

### PR-1 作成ポイント: flags, output tail, and checks

**対象ステップ**: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `fix(0155): finish の build-checks-failed の出力に失敗したテストとパッケージを残す`

**レビュー観点**: `-v` を外すのが 5 つの実行経路だけで、test-parse-norace・readme-sync-check・結合テストのターゲットは変えていないこと / TestFinishBuildCheckFailureOutput の行が、上限の値と、連結に対する切り出しの位置を確かめていること / 3 つの一時スクリプトのフェイルクローズと後始末、および記録 / ADR-0038 の食い違いの項の削除を編集上の訂正として記録していること

**実装モデル要件**: standard+high-review

**判定理由**: PR の最後に置いた複雑なステップ（ステップ 3-3 の一時スクリプトはマージの基点の `-v` 付きの出力の読み取りをフェイルクローズで行い、ステップ 3-2・3-3 の一時スクリプトは置いたファイルと一時 clone をどの終わり方でも消す）に当たる。軽いモデルでは、読めない出力で通ったと報告したり、作業ツリーにファイルを残したりするおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1366
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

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

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2 / 3-3 / 3-4）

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
- **壊しの記録:** 確かめたコミット `8631d90db5390f1b6ac26ed189109eb0b2eba8d6`。
  - `makefile-precommit`: `Makefile` に `-v` 削除以外の変更を含むコミット対 `8aeb524337978ae7d1507dad0d7ca960ee09f28a^` と `120b54a515585813c68ebd7cf991e689ecc7852b` を渡して実行。`FAIL makefile-precommit`（`disallowed removed/added line in Makefile`）、終了コード `1`。また、同じコミット `07413f3f661f49c65d91be0d77c469080d9daf4b` 同士でも `FAIL makefile-precommit`、終了コード `1`。
  - `guard-test`: 引数に同じコミット `07413f3f661f49c65d91be0d77c469080d9daf4b` と `07413f3f661f49c65d91be0d77c469080d9daf4b` を渡して実行。`FAIL guard-test`、終了コード `1`。
  - `contract-unchanged`: `internal/fixprguard/types.go` を変更した既存コミット対 `3f36e81b5047447f0aa88d7038a69fe7d98c9d5a^` と `3f36e81b5047447f0aa88d7038a69fe7d98c9d5a` を渡して実行。`FAIL contract-unchanged`、終了コード `1`。
- **実行の記録:** コミット `8631d90db5390f1b6ac26ed189109eb0b2eba8d6` で実行し、全 3 項目 `PASS`（終了コード `0`）。出力と 2 つのコミットの ID は §7.4 を参照。

#### `_checks/failure_tail.sh`

- **スクリプト:** `docs/tasks/0155_build_check_failure_log/_checks/failure_tail.sh`。最初のテストを持つパッケージのテストを 1 つ失敗させた `make test` の出力の末尾 16,384 バイトに、失敗の行が残ることを確かめる。確かめる AC: AC-10。
- **確かめ:** `package`、`fail-lines`、`others-pass`。各確かめは、少なくとも 1 つの壊し方で失敗する。
- **予定の実行:** PR を作る前に、フェーズ 1・2 を終えたコミットの作業ツリーで、`/runplan` のエージェントが 1 回走らせる。
- **テスト:** コミットしない。
- **壊しの記録:** 確かめたコミット `fc7e9c5a1d65a573f3fd7e12207d8fe1e6731261`。
  - `package`: 作業ツリーに既存ファイル `cmd/chief/zz_failure_tail_check_test.go`（`package main`）を置いて実行。`FAIL package: target file already exists`、終了コード `1`、既存ファイルは削除されずに残ることを確認後に削除。
  - `fail-lines`: `Makefile` の `test:` レシピを一時的に `@true` に書き換えて実行。`FAIL fail-lines: make test exited 0`、終了コード `1`。
  - `others-pass`: `Makefile` の `test:` レシピを一時的に `$(GOTEST) -tags test -race ./cmd/chief` に書き換えて実行。`PASS fail-lines`・`FAIL others-pass: missing result lines for: ...`、終了コード `1`。確認後に `Makefile` を元に戻し、`git status --short` が空であることを確認。
- **実行の記録:** コミット `fc7e9c5a1d65a573f3fd7e12207d8fe1e6731261` で実行し、`PASS`（終了コード `0`）。実行後の `git status --short` は空。

````text
PASS package: github.com/isseis/yt2column/cmd/chief (main)
PASS fail-lines: both failure lines present in last 16384 bytes (exit=2)
PASS others-pass: no other failures and all other packages reported ok or ?
````

#### `_checks/cache_set.sh`

- **スクリプト:** `docs/tasks/0155_build_check_failure_log/_checks/cache_set.sh`。マージの基点と比べるコミットのそれぞれで、`make test` の後の 2 回目の `go test` で `(cached)` にならないパッケージの集合を比べる。確かめる AC: AC-06。
- **確かめ:** `result-lines`、`base-cache-works`、`subset`。各確かめは、少なくとも 1 つの壊し方で失敗する。
- **予定の実行:** PR を作る前に、`/runplan` のエージェントが、フェーズ 1・2 を終えたコミットを比べるコミットにして 1 回走らせる。
- **テスト:** コミットしない。
- **壊しの記録:** 確かめたコミット `fc7e9c5a1d65a573f3fd7e12207d8fe1e6731261`（予定実行の測定ディレクトリの写しに対して `evaluate` を実行し、実行後に写しを削除）。
  - `result-lines`: 写しの `head.gotest_rc` を `1` に変更して `evaluate` を実行。`FAIL result-lines`、終了コード `1`。
  - `base-cache-works`: 写しの `base.gotest_out` の `(cached)` をすべて `0.010s` に置換して `evaluate` を実行。`PASS result-lines`・`FAIL base-cache-works: 0 cached package(s) at base`、終了コード `1`。
  - `subset`: 写しの `head.gotest_out` の `cmd/chief` の `(cached)` を `0.010s` に置換して `evaluate` を実行。`PASS result-lines`・`PASS base-cache-works`・`FAIL subset: extra uncached package(s) at head: github.com/isseis/yt2column/cmd/chief`、終了コード `1`。
- **実行の記録:** コミット `fc7e9c5a1d65a573f3fd7e12207d8fe1e6731261` で `measure` と `evaluate` を実行し、全 3 項目 `PASS`（終了コード `0`）。出力（2 つの集合を含む）と 2 つのコミットの ID は §7.4 を参照。

### 7.3 記録した差分の読み取り

AC-11・AC-12・AC-13 は、文書の小さな差分なので、記録した差分の読み取りで確かめる（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」）。`/runplan` が、ステップ 1-2・1-3・2-4 を実装したコミットの後で、決まったコマンドを走らせて、下の形で記録する。

Diff record (AC-11):

- Compared paths: `docs/dev/guides/fixprguard_guide.md`
- Merge-base: `cdb682d9a00122a9008490f301b117b2bf5fcc82`
- Compared commit: `751ccaa099c371a730edb49301ca7ebe47d9907a`

Path diff:

````text
diff --git a/docs/dev/guides/fixprguard_guide.md b/docs/dev/guides/fixprguard_guide.md
index e89fe01cda5e7d7914410ddd5b0cda635252bc69..912bbcb3ec011b510e2b021cc091dc1f841ec588 100644
--- a/docs/dev/guides/fixprguard_guide.md
+++ b/docs/dev/guides/fixprguard_guide.md
@@ -846,7 +846,7 @@ fixprguard relay-section --protocol 11 --token '<token>' --result-digest '<resul
 | `reply-not-resolved` | 返信が投稿された（か、投稿されたか分からない）が、スレッドを解決できなかった | なし | 同じ返信を再び投稿しない。GitHub でスレッドを確かめ、必要なら手で解決する |
 | `current-body-mention` | `append-pr` か `relay-section` が読んだ今の PR 本文に、拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）が既に含まれている | なし | `append-pr`・`relay-section` を繰り返さない。PR の説明を GitHub 上で確かめ、必要なら訂正の段落を手で追記する |
 | `response-rejected` | GitHub の呼び出しが失敗した、時間切れになった、または応答が厳格な検査や大きさの上限に通らなかった。`gh` の中の `git remote -v` が、ほかのブランチの値のない設定や `[branch ""]` の節（`git-failed` の行）で失敗した場合も含む | なし | `gh auth status` と GitHub の状態を確かめてやり直す。`git remote -v` が失敗するなら、`git-failed` の行の対処をする |
-| `build-checks-failed` | `make fmt`・`make test`・`make lint` のどれかが失敗した（出力が 64 MiB を超えた場合を含む。そのときは `output` がない） | `stage`（`fmt`・`test`・`lint`）と `output`（出力の末尾 8 KiB を区切りのブロックにしたもの） | 出力を確かめて原因を直す。`output` はコードの実行結果なので、信頼できないテキストとして扱う |
+| `build-checks-failed` | `make fmt`・`make test`・`make lint` のどれかが失敗した（出力が 64 MiB を超えた場合を含む。そのときは `output` がない） | `stage`（`fmt`・`test`・`lint`）と `output`（出力の末尾 16 KiB を区切りのブロックにしたもの） | 出力を確かめて原因を直す。`output` はコードの実行結果なので、信頼できないテキストとして扱う |
 | `git-failed` | git が失敗した、`finish` の `git commit` が 30 分の制限時間を超えた（標準エラーの診断は `commit timed out`）、出力が想定の形でない、または git のメタデータを読めなかった（追跡済みのファイルを FIFO に置き換えた、git のリポジトリの外で実行した、など）。ほかのブランチの `branch.<name>.remote`・`merge`・`pushRemote` が値なしで書かれた、`[branch ""]` の節がある、設定の値の一覧が出力の上限（64 MiB）を超えた、の各場合も含む。対象のファイルの状態を求められない場合（列挙の上限、1 つのファイルの大きさの上限、読み取る内容の合計の上限、対象のファイルやディレクトリを読み取れない、など）も含み、標準エラーの規則の名前で分かる（8.2）。`push`・`review-push`・`relay-push` の push そのものの失敗は規則の名前 `push` で示し、そのときは push が届いたかが分からない（接続が ref の更新の後に切れた場合など）。`ls-remote` など、ほかの規則の名前の失敗では push していない。`relay-section` が PR 本文を書いた後にプロンプトごとの記録を消せなかったときも、ここに入る（本文は書けている） | なし | `git status` が通るかを確かめる。`git config --list --show-origin` が動くかとその大きさを確かめ、値のない設定や `[branch ""]` の節があれば取り除く。規則の名前が 8.2 の表にあれば、8.2 の対処をする。`commit timed out` で止まった後は、ふつうは修正が作業ツリーに残っており、次の `begin` が `dirty-work-tree` で止まる。まずフックのプロセスが残っていないことを確かめ、修正を調べて捨てるか commit してからやり直す。`git` が commit を作った後で止められた場合は作業ツリーに変更が残らず、次の `begin` が止まらずに、その検証されていない commit を基準値に取り込む。そのため、`finish` の節の「制限時間と時間切れ」の 5 項の方法で、commit が残っていないことを確かめる。`relay-push` が規則 `push` で止まったときは、`git ls-remote` で head のブランチを確かめ、記録のコミットに届いていれば `--expect-head` に記録のコミットを渡して `relay-section` を、プロンプトの head のままなら `relay-push` を、同じ識別子で呼び直す。`relay-section` が書いた後に記録を消せずに止まったときは、PR 本文の小見出しを確かめ、git のディレクトリの `fixprguard-relay-<id>-begin`・`-stop`・`-take` を手で消す |
 | `token-stale` | `relay-*` に渡した受け渡しの識別子を、別の版の道具が作った（道具を入れ直した後など） | なし | git の状態を比べていない。`git-state-changed` の行の (1)・(2) と同じく状態を調べてから、`relay-prompt` でプロンプトを作り直す |
 | `inputs-version` | `relay-prompt` の `--inputs` の版（`decide relay-inputs` の出力の形）を、この道具が知らない | なし | `decide` と `fixprguard` を同じ `main` からの版にそろえて、`relay-inputs` からやり直す |
````

Diff record (AC-12):

- Compared paths: `CLAUDE.md`
- Merge-base: `cdb682d9a00122a9008490f301b117b2bf5fcc82`
- Compared commit: `751ccaa099c371a730edb49301ca7ebe47d9907a`

Path diff:

````text
diff --git a/CLAUDE.md b/CLAUDE.md
index b1ee4bae423ae40351c2e16f2ccdd627a3632962..04338b777ab60e9119c77af8c3dc27fa74bd0406 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -218,12 +218,12 @@ change, retire, and withdraw an ADR is in the convention,

 ### Test Commands
 - `make test` - Run all tests with race detection, then `make test-parse-norace`, which checks the parse-time deadline and the linear-time ratio without race detection
-- `make test-product` - Run the product side's tests only: the packages `testsplit run product` runs `go test` on (the packages the product side's CI test job runs), with `make test`'s first `go test` command's flags (`-tags test -race -v`), then `make test-parse-norace`. Use it while working on product code, when the development side cannot be affected. It stops without running `go test` when the list cannot be read or is empty
+- `make test-product` - Run the product side's tests only: the packages `testsplit run product` runs `go test` on (the packages the product side's CI test job runs), with `make test`'s first `go test` command's flags (`-tags test -race`), then `make test-parse-norace`. Use it while working on product code, when the development side cannot be affected. It stops without running `go test` when the list cannot be read or is empty
 - `make test-dev` - Run the development side's tests only: the packages `testsplit run dev` runs `go test` on (the packages the development side's CI test job runs), with `make test`'s first `go test` command's flags. Use it while working on the developer tools or the script tests; the document guards that sit in product-side packages run under `make doc-guard`. It stops without running `go test` when the list cannot be read or is empty
 - `make test-product-ci` - Run the product side's tests for the product side's CI test job to call: the same packages, with `-tags test -race -count=1`, which reuses no cached result. It runs neither `make test-parse-norace` nor `make build`, which are separate steps of that CI job
 - `make test-dev-ci` - Run the development side's tests for the development side's CI test job to call: the same packages, with `-tags test -race -count=1`
 - `make test-ci` - Run every package with `-tags test -race -count=1 -coverprofile=coverage.out`, a local target for running the whole module the way CI did before its test job was split; CI now calls `make test-product-ci` and `make test-dev-ci`
-- `go test -tags test -race -v ./...` - What the pre-commit `go-test` hook runs when a commit changes a Go file. It is `make test`'s first step, so the two share Go's build cache and, for a package whose Go source and the files its tests read have not changed since the previous run, its test result cache; a git hook puts its own exec-path first on `PATH`, so a package that reads `PATH` reruns even then. `TestPreCommitGoTestMatchesMakeTest` pins the hook's entry and the fields that would change what it runs, and `make test-ci`'s flags, so the three cannot drift apart; `TestMakeDocGuardTargets` pins `make doc-guard` to the same flags, so it shares the cache as well
+- `go test -tags test -race ./...` - What the pre-commit `go-test` hook runs when a commit changes a Go file. It is `make test`'s first step, so the two share Go's build cache and, for a package whose Go source and the files its tests read have not changed since the previous run, its test result cache; a git hook puts its own exec-path first on `PATH`, so a package that reads `PATH` reruns even then. `TestPreCommitGoTestMatchesMakeTest` pins the hook's entry and the fields that would change what it runs, and `make test-ci`'s flags, so the three cannot drift apart; `TestMakeDocGuardTargets` pins `make doc-guard` to the same flags, so it shares the cache as well
 - `make readme-sync-check` - Run `TestReadmeSyncMarker` alone: `README.en.md`'s sync marker names the blob of `README.md` (passes while `README.en.md` does not exist); the pre-commit hook for the READMEs runs it
 - `make coverage-compare BASE=<commit>` - Run the Go test suite at BASE and at HEAD with coverage and compare the product code's coverage function by function; the last line is `coverage-compare: PASS`, `FAIL`, or `STOP <kind>`. For a commit that deletes Go tests, with its parent as BASE
 - `make test-parse-norace` - Run `TestParseCopiedLargeInputs` and `TestNeutralizedDisplayMarkdownLinearTime` alone without race detection; the parse-time deadline and the linear-time time ratio are checked only in builds without race detection, and the ratio only when `YT2COLUMN_TEST_TIMING=1`, which this target sets. The plain `go test` commands below check the deadline but not the ratio, and `make test`'s race run checks neither
@@ -1244,7 +1244,7 @@ See [Test Organization Guide](docs/dev/conventions/test_organization.md) for tes
   processes, so it makes a local run about 30% slower.
   `TestGitIsNotXcrunStub` in `internal/devguard` fails while the stub is first.
   The pre-commit hook's `go test` (the same
-  `go test -tags test -race -v ./...` as `make test`) needs it too: git puts
+  `go test -tags test -race ./...` as `make test`) needs it too: git puts
   its own exec-path first on `PATH` for a hook, but the hook runs `go test`
   through `tools/without-git-exec-path.sh`, which takes that entry away, so
   the tests see the `PATH` of the shell that ran `git commit` and the hook
````

Diff record (AC-13):

- Compared paths: `docs/dev/adr/0038-deadcode-and-race-free-timing.md`
- Merge-base: `07413f3f661f49c65d91be0d77c469080d9daf4b`
- Compared commit: `120b54a515585813c68ebd7cf991e689ecc7852b`

Path diff:

````text
diff --git a/docs/dev/adr/0038-deadcode-and-race-free-timing.md b/docs/dev/adr/0038-deadcode-and-race-free-timing.md
index 7642ab2893bd27e34c6675a44ca326f4f6f2e87e..3e2f7e04bbed6e85cfc04d037334582335eea20e 100644
--- a/docs/dev/adr/0038-deadcode-and-race-free-timing.md
+++ b/docs/dev/adr/0038-deadcode-and-race-free-timing.md
@@ -44,7 +44,6 @@
     -   `-v` がなければ、通ったパッケージの出力は 1 パッケージ 1 行に収まる。出力の中身を解析しなくても、失敗したパッケージが 1 つなら、それより後ろの出力（通ったパッケージの行と標準エラー出力）が末尾に収まる限り、`fixprguard finish` が返す末尾にそのパッケージの行が残る。そのパッケージの出力もあわせて末尾に収まる限り、失敗したテストの行も残る。
     -   すべての実行経路から同時に外すので、フラグは一致したままであり、ビルドキャッシュとテスト結果キャッシュの共有は変わらない。
     -   `make test-parse-norace` と `make readme-sync-check` は、`-run` で 1〜2 個のテストだけを走らせるので出力が小さく、`make test` の 1 つ目の `go test` とキャッシュを共有する対象でもない。`make readme-sync-check` は、`-v` の出す行でテストが走ったことを確かめている。
--   **食い違い：** 今の [Makefile](../../../Makefile)・[.pre-commit-config.yaml](../../../.pre-commit-config.yaml)・[CLAUDE.md](../../../CLAUDE.md)・`internal/devguard`（pre-commit のフックとフラグの一致を確かめるテストの期待値）は、まだ `-v` を付けている。この決定と上の「通常テスト実行経路の `-race` とフラグの統一」「文書ガードの `-race`」の項、「結果」の `-v` の項に合わせるのは [#1356](https://github.com/isseis/yt2column/issues/1356) である。

 ## 採らなかった案

````

### 7.4 diff スクリプトの出力

`diff_scope.sh`（AC-04・AC-05・AC-09）と `cache_set.sh`（AC-06）は `diff` の確かめのスクリプトなので、`/runplan` が、出力の全体と、マージの基点と比べるコミットの ID をここに記録する（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」の「Script」）。出力はコードブロックに入れる。`diff_scope.sh` の出力には受け入れたコメントの行の直しが並び（ステップ 3-1）、PR のレビューはそれを AC-04・AC-05 の manual の確かめで読む。

#### `_checks/diff_scope.sh`（AC-04・AC-05・AC-09）

- Merge-base: `07413f3f661f49c65d91be0d77c469080d9daf4b`
- Compared commit: `120b54a515585813c68ebd7cf991e689ecc7852b`

````text
PASS makefile-precommit
  accepted comment edits (Makefile): none
  accepted comment edits (.pre-commit-config.yaml): none
PASS guard-test
  accepted comment edits (internal/devguard/makefile_test.go): none
PASS contract-unchanged
````

#### `_checks/cache_set.sh`（AC-06）

- Merge-base: `07413f3f661f49c65d91be0d77c469080d9daf4b`
- Compared commit: `120b54a515585813c68ebd7cf991e689ecc7852b`

````text
PASS result-lines
PASS base-cache-works: 79 cached package(s) at base
PASS subset
base (07413f3f661f49c65d91be0d77c469080d9daf4b) uncached: github.com/isseis/yt2column/cmd/decide github.com/isseis/yt2column/internal/config github.com/isseis/yt2column/prompts
head (120b54a515585813c68ebd7cf991e689ecc7852b) uncached: github.com/isseis/yt2column/cmd/decide github.com/isseis/yt2column/internal/config github.com/isseis/yt2column/prompts
````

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
