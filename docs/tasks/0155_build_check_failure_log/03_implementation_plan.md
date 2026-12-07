# 実装計画書：fixprguard finish の build-checks-failed の出力に失敗箇所を残す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-08 |
| Review date | - |
| Reviewer | - |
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
- **テストの壊し確認:** 追加・変更するテストは、守る実装を壊して失敗することを確かめ、そのことを commit メッセージに書く（`CLAUDE.md` の「Testing Strategy」）。壊し方は本書に並べない。
- **変更の前後の関係の確かめ方:** 文書の小さな差分（AC-11・AC-12・AC-13）は、記録した差分の読み取りで確かめる。`Makefile`・`.pre-commit-config.yaml`・Go のファイルの差分（AC-04・AC-05・AC-09）は、文書の変更ではないので、`_checks/` のスクリプトで確かめる（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」の「Recorded diff reading」は文書の変更に限られる）。
- **一時スクリプトの言語:** 3 つのスクリプトはどれもシェル（bash）で書く。`git`・`make`・`go list`・`tail -c`・`grep` で足り、ほかの言語を使う理由がない。想定運用環境は既定（手元の作業ツリー）で、テストはコミットしない（設計書 §7.3）。
- **上限のテストの形:** 16,384 バイトを超える事例と 16,384 バイト以下の事例は、`TestFinishBuildCheckFailureOutput` を表駆動にして、その行にする。どの行も同じ準備（`prepareRound`・失敗する make のステップ）と同じ取り出し（区切りのブロックの中身）を使うからである。
- **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは足さない。

### 1.3 計画の際に決めたこと（2026-12-08）

- **AC-06 の変更の前の状態の用意（設計書 §7.3「計画で決めること」）:** スクリプトはコミットを受け取る。そのコミットを、`$TMPDIR` の下に作る一時ディレクトリへのローカルの `git clone` で checkout して測り、測り終えたら一時ディレクトリを消す。マージの基点と PR の head を同じ方法で測る。人が推奨案を選んだ。理由は次の 3 つである。
  - 呼び出し元の作業ツリーを変えない。
  - レビューでスクリプトが変わっても、基点の側を測り直せる。
  - ローカルのパスからの clone なのでネットワークを使わない。`git worktree add` は、エージェントには禁じられている（`.claude/commands/_lib/harness-claude.md` の「shell-run」）ので使わない。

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
- **`-v` の出力を読むもの:** `make doc-guard` のレシピ（`Makefile:188-194`）は、成功したときに `^ok` の行だけを出す。`TestMakeDocGuardOutput`（`internal/devguard/makefile_test.go:130`）の偽の `go` は `-v` の形の行を出すが、絞り込みを確かめる入力なので変えない（設計書 §3.2）。`Makefile`・`.github/workflows/`・`tools/` に、`=== RUN`・`--- PASS` を読むものはない。
- **`finish` の失敗の経路:** `runMake`（`internal/fixprguard/worktree.go:385-402`）は、`cmdrunner.ExitError` のときだけ出力の末尾を区切りのブロックにする。make を起動できなかったときと、出力が 64 MiB を超えたとき（`internal/cmdrunner/runner.go:115-117` は `ErrOutputTooLarge` を返し、`ExitError` を返さない）は、`:392-395` の分岐を通る。この分岐は `TestFinishBuildCheckRunnerFailure`（`internal/fixprguard/worktree_flow_test.go:374`）が確かめる。区切りのブロックを作れなかったとき（`:397-400`）は、`finish` から確かめるテストがない。
- **使い回すテストの補助:** `prepareRound`・`makeStep`・`prepared.finish`（`internal/fixprguard/worktree_flow_test.go`）と `newTestWorktree`（`internal/fixprguard/test_helpers_git.go:412`）がある。`Fence` に失敗させる reader は、`fence_test.go` の `TestFenceGivesUp` が使う `fixedNonces` がある。新しいテストの補助のファイルは要らない。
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

- [ ] `Makefile:96` の `$(GOTEST) -tags test -race -v ./...` を `$(GOTEST) -tags test -race ./...` にする。
- [ ] `Makefile:131` の `$(call run_side_tests,product,-tags test -race -v)` を `$(call run_side_tests,product,-tags test -race)` にする。
- [ ] `Makefile:135` の `$(call run_side_tests,dev,-tags test -race -v)` を `$(call run_side_tests,dev,-tags test -race)` にする。
- [ ] `Makefile:188` の `@out=$$( { $(GOTEST) -tags test -race -v $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \` を `@out=$$( { $(GOTEST) -tags test -race $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \` にする。
- [ ] `.pre-commit-config.yaml:12` の `entry: tools/without-git-exec-path.sh go test -tags test -race -v ./...` を `entry: tools/without-git-exec-path.sh go test -tags test -race ./...` にする。
- [ ] `internal/devguard/makefile_test.go:40` の `const wantTest = "go test -tags test -race -v ./..."` を `const wantTest = "go test -tags test -race ./..."` にする。確かめる項目は変えない。
- [ ] 3 つのファイルのコメントを読み、`-v` があることに頼る記述があれば直す（設計書 §3.2 は、直すコメントを見込んでいない）。直したコメントは、コミットメッセージに書く。
- [ ] `TestPreCommitGoTestMatchesMakeTest` が、`Makefile` か `.pre-commit-config.yaml` の一方だけを元に戻したときに失敗することを確かめ、コミットメッセージに書く。

**完了条件:** `make test` と `make lint` が通る。この変更の後の最初の `make test` は、全パッケージを走らせ直す（要件定義書 §4.1）。

#### ステップ 1-2：`CLAUDE.md` のフラグの記述から `-v` を外す

- [ ] `CLAUDE.md:221`（「Test Commands」の `make test-product` の項）の `` (`-tags test -race -v`) `` を `` (`-tags test -race`) `` にする。
- [ ] `CLAUDE.md:226`（pre-commit の `go-test` フックの項）の先頭の `` `go test -tags test -race -v ./...` `` を `` `go test -tags test -race ./...` `` にする。
- [ ] `CLAUDE.md:1171`（「Development Notes」の pre-commit の `go test` の記述）の `` `go test -tags test -race -v ./...` `` を `` `go test -tags test -race ./...` `` にする。
- [ ] 「Test Commands」の直接実行の例（`CLAUDE.md:232-233`）は変えない（要件定義書 §2.3）。

**完了条件:** `make doc-guard` が通る。

#### ステップ 1-3：ADR-0038 の食い違いの項を削る

- [ ] `docs/dev/adr/0038-deadcode-and-race-free-timing.md:47` の「**食い違い：**」の項を、行ごと削る。ほかの行は変えない。
- [ ] この削除は、[adr.md](../../dev/conventions/adr.md) の編集上の訂正の 2 つ目の種類（食い違いの項の削除）である。コミットメッセージに訂正の行を書き、PR の説明に訂正の段落を書く（[requirements_process.md](../../dev/conventions/requirements_process.md)「Recording in the PR description」）。「経緯」には項を足さない。
- [ ] PR を作る直前に、`git fetch origin main` の後で `git grep -nE 'issues/1356([^0-9]|$)' origin/main -- docs/dev/adr/` を走らせる。「決定」にあってこの食い違いを述べる項が、ほかに増えていないことを確かめる（[adr.md](../../dev/conventions/adr.md)「Discrepancy statements」）。増えていれば、`main` を取り込んでから、その項も削る。

**完了条件:** `make doc-guard` が通る（`TestADRRecords` を含む）。

### フェーズ 2: `finish` が返す末尾の上限（F-002・F-003）

**対象ファイル:** `internal/fixprguard/worktree.go`、`internal/fixprguard/worktree_flow_test.go`、`docs/dev/guides/fixprguard_guide.md`

#### ステップ 2-1：上限を 16 KiB にする

- [ ] `internal/fixprguard/worktree.go:33` の `maxBuildOutputTail = 8 << 10` を `maxBuildOutputTail = 16 << 10` にする。直前のコメント（`:31-32`）は変えない。

#### ステップ 2-2：`TestFinishBuildCheckFailureOutput` を表駆動にする

設計書 §7.1 のとおりに改める。

- [ ] 期待する長さと末尾を、定数 `maxBuildOutputTail` ではなく、テストの中に書いた値 16,384 で求める。
- [ ] 16,384 バイトを超える行を作る。標準出力だけでは 16,384 バイト以下で、標準出力と標準エラー出力の連結が 16,384 バイトを超えるようにする。標準出力は、切り出す位置の前と後で違う内容にする。区切りのブロックの中身が、連結の末尾 16,384 バイトとバイト単位で一致することを確かめる。
- [ ] 連結がちょうど 16,384 バイトの行と、16,384 バイトより短い行を作る。区切りのブロックの中身が、連結の全体と一致することを確かめる。入力は改行で終わらない値にする（`Fence` は、改行で終わらないデータに改行を足す。`internal/fixprguard/fence.go:49-51`）。
- [ ] 今の確かめ（区切りの行、`stage` が `test` であること、コミットしないこと）は、どの行でも残す。
- [ ] 上限を `8 << 10` に戻すと失敗すること、切り出しを連結ではなく標準出力だけに対して行うと失敗することを確かめ、コミットメッセージに書く。

#### ステップ 2-3：区切りのブロックを作れなかったときのテストを足す

- [ ] `internal/fixprguard/worktree_flow_test.go` に、`Worktree.rand` を失敗する reader（`fixedNonces` で作れる）に差し替えたうえで、`test` の `stage` の make を失敗させるテストを足す。名前は `TestFinishBuildCheckFenceFailure` とする。
- [ ] このテストは、エラーが `ErrBuildChecksFailed` であること、`*BuildCheckError` でないこと（`stage` と `output` を持たない）、コミットしないことを確かめる。
- [ ] `runMake` の `Fence` の失敗の分岐（`internal/fixprguard/worktree.go:398-400`）を、`BuildCheckError` を返す形に変えると失敗することを確かめ、コミットメッセージに書く。

#### ステップ 2-4：ガイドの上限の値を直す

- [ ] `docs/dev/guides/fixprguard_guide.md:705` の `出力の末尾 8 KiB を区切りのブロックにしたもの` を `出力の末尾 16 KiB を区切りのブロックにしたもの` にする。ほかの箇所は変えない。

**フェーズ 2 の完了条件:** `make fmt`・`make test`・`make lint` が通る。

### フェーズ 3: 一時スクリプトと確かめの記録

**対象ファイル:** `docs/tasks/0155_build_check_failure_log/_checks/` の下の 3 つのスクリプト、本書

一時スクリプトは、[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」に従う。必須の 4 つの性質（目的のものを検出する、正常なときに検出しない、フェイルクローズする、呼び出し元を汚さない）を持たせ、それを超える防御は入れない。どのスクリプトも、通ったか通らなかったかを終了コードで示し、各確かめの結果を 1 行ずつ出す。

#### ステップ 3-1：差分の範囲を確かめるスクリプト（AC-04・AC-05・AC-09）

- [ ] `_checks/diff_scope.sh` を書く。マージの基点と、比べるコミットを引数で受け取り、2 つのコミットの間の差分について、次の確かめを行う。
  - `makefile-precommit`: `Makefile` と `.pre-commit-config.yaml` の差分が、ステップ 1-1 の 5 か所から `-v` を除くことと、コメントの行の直しに限られる。
  - `guard-test`: `internal/devguard/makefile_test.go` の差分が、`wantTest` の値から `-v` を除くことと、コメントの行の直しに限られる。
  - `contract-unchanged`: `.claude/commands/fixpr.md`・`.claude/commands/runpr.md`・`internal/fixprguard/types.go` に差分がない。
- [ ] コミットを読めないとき、ファイルを読めないときは、通ったと報告しない。

#### ステップ 3-2：失敗箇所が末尾に残ることを確かめるスクリプト（AC-10）

- [ ] `_checks/failure_tail.sh` を書く。手順は設計書 §7.3「AC-10 の確かめ」のとおりで、次の確かめを行う。
  - `package`: `go list -tags test ./...` の順でテストのファイルを持つ最初のパッケージを選べ、置こうとする名前のテストのファイルがまだない（`377a03cd` では `github.com/isseis/yt2column/cmd/chief` で、パッケージの名前は `main` である）。
  - `fail-lines`: `make test` が失敗し、標準出力と標準エラー出力をこの順に連結した末尾 16,384 バイトに、置いたテストの `--- FAIL: <テスト名>` の行と、そのパッケージの `FAIL`・タブ・インポートパスの行の両方がある。
  - `others-pass`: 連結した出力の全体に、置いたテスト以外の `--- FAIL:` の行と、そのパッケージ以外の `FAIL` の行がない。ほかの各パッケージの結果の行（`ok` か `?`）が、出力の全体にある。
- [ ] 置いたテストのファイルは、スクリプトがどう終わっても消す（シグナルによる終了を含む）。ほかのファイルは変えない。

#### ステップ 3-3：キャッシュの共有を確かめるスクリプト（AC-06）

- [ ] `_checks/cache_set.sh` を書く。マージの基点と比べるコミットを引数で受け取る。それぞれのコミットについて、1.3 の決定のとおり一時 clone で、設計書 §7.3「AC-06 の確かめ」の手順を行い、次の確かめを行う。
  - `result-lines`: `go list -tags test ./...` が挙げる各パッケージについて、2 回目の `go test` の出力から結果の行（行頭が `ok` か `?` の行）をちょうど 1 行ずつ取り出せる。`go list` は 1 つ以上のパッケージを挙げる。2 回目の `go test` は終了コード 0 で終わる。
  - `base-cache-works`: マージの基点の 2 回目の実行で、テストを持つパッケージの少なくとも 1 つが `(cached)` である。
  - `subset`: 比べるコミットの `(cached)` でないパッケージの集合が、マージの基点の集合と同じか、その一部である。
- [ ] 2 回目に走らせるコマンドは、測る側の clone の `make -n test` が出す 1 つ目の `go test` から読み、フラグを決め打ちにしない（設計書 §7.3）。`make test` と 2 回目の `go test` は、スクリプトを走らせたシェルの `PATH` で走らせる。
- [ ] clone はネットワークを使わないローカルのパスから作る。一時ディレクトリは、スクリプトがどう終わっても消す。呼び出し元の作業ツリーとリポジトリの参照は変えない。

#### ステップ 3-4：壊し確認と実行の記録

- [ ] 3 つのスクリプトを先にコミットし、作業ツリーに変更がない状態で、各確かめが少なくとも 1 つの壊し方で失敗することを確かめる。結果は §7.2 の一時スクリプトの記録に書く。壊すための変更は、次の手順の前に戻す。
- [ ] §7.2 の「予定の実行」のとおりに 3 つのスクリプトを走らせ、実行の記録を書いてコミットする。`make test` を含む `failure_tail.sh` と `cache_set.sh` は、合わせて数分から十数分かかる。10 分以上の制限時間で走らせるか、バックグラウンドで走らせる。
- [ ] 実行が通らなかったときは、[requirements_process.md](../../dev/conventions/requirements_process.md)「A run that fails」に従い、原因を調べて実装か前提を直し、そのコミットの後で走らせ直す。
- [ ] AC-11・AC-12・AC-13 の記録した差分の読み取りを、§7.3 の形で記録する。

### PR-1 作成ポイント: flags, output tail, and checks

**対象ステップ**: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2 / 3-3 / 3-4

**推奨タイトル**: `fix(0155): finish の build-checks-failed の出力に失敗したテストとパッケージを残す`

**レビュー観点**: 5 つの実行経路のフラグと TestPreCommitGoTestMatchesMakeTest の期待値が一致していること / TestFinishBuildCheckFailureOutput の行が、上限の値と、連結に対する切り出しの位置を確かめていること / 3 つの一時スクリプトのフェイルクローズと後始末、および記録 / ADR-0038 の食い違いの項の削除を編集上の訂正として記録していること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 3-2・3-3 の一時スクリプトは、`-v` 付きの出力からの結果の行の取り出し、一時 clone、作業ツリーに置くファイルの後始末を持つ。フェイルクローズが要の複雑なステップで、軽いモデルでは、読めない出力で通ったと報告したり、作業ツリーにファイルを残したりするおそれがある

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
- **後方互換:** `finish` の出力の形・番兵・終了コードは変わらない。これは上の既存のテストが通り続けることで確かめる。プロトコル番号と手順書に差分がないことは、`diff_scope.sh` が確かめる（AC-08・AC-09）。
- **セキュリティ:** 出力を区切りのブロックで返すことは、`TestFinishBuildCheckFailureOutput` の区切りの確かめと `fence_test.go` の既存のテストが確かめ続ける（設計書 §7.5）。

## 5. リスク管理

| リスク | 対策 |
|---|---|
| フラグの変更の後、最初の `make test` と pre-commit のフックが全パッケージを走らせ直し、ステップ 1-1 のコミットが遅くなる | 想定どおりの 1 回だけのコストとして受け入れる（要件定義書 §4.1）。ステップ 1-1 の前に `make test` を走らせておけば、フックはその結果を使える |
| `cache_set.sh` の一時 clone で、作業ツリーにだけある無視されたファイルに頼るテストが落ちる | スクリプトは通ったと報告しない。「A run that fails」に従い、原因を調べて前提かスクリプトを直し、記録を書き直す |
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
| AC-04 | diff | `_checks/diff_scope.sh` の `makefile-precommit`（§7.2 の記録） | ステップ 1-1 |
| AC-05 | static・diff | static: AC-01・AC-03 の 3 つのテストが `make test` で通ること。diff: `_checks/diff_scope.sh` の `guard-test`（§7.2 の記録） | ステップ 1-1 |
| AC-06 | test | `_checks/cache_set.sh`（§7.2 の記録） | ステップ 1-1 |
| AC-07 | test | `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckFailureOutput`（上限を超える行、ちょうど 16,384 バイトの行、短い行） | ステップ 2-1・2-2 |
| AC-08 | test | 区切りのブロックの `output` を持つ場合は `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckFailureOutput` と `cmd/fixprguard/main_test.go::TestStopOutputDetails`。make を起動できなかった場合と 64 MiB を超えた場合は `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckRunnerFailure`。区切りのブロックを作れなかった場合は `internal/fixprguard/worktree_flow_test.go::TestFinishBuildCheckFenceFailure`。終了コードは `cmd/fixprguard/main_test.go` の `StopBuildChecksFailed` の事例 | ステップ 2-3 |
| AC-09 | diff | `_checks/diff_scope.sh` の `contract-unchanged`（§7.2 の記録） | なし（変えないこと） |
| AC-10 | test | `_checks/failure_tail.sh`（§7.2 の記録） | ステップ 1-1・2-1 |
| AC-11 | diff・manual | diff: 記録した差分の読み取り（§7.3、比べるパス `docs/dev/guides/fixprguard_guide.md`）。manual: PR のレビューで、行の内容が実装と合うことを読む（設計書 §1.4 H-03） | ステップ 2-4 |
| AC-12 | diff | 記録した差分の読み取り（§7.3、比べるパス `CLAUDE.md`） | ステップ 1-2 |
| AC-13 | static・diff・manual | static: `internal/devguard/adr_test.go::TestADRRecords`（ADR の書式）。diff: 記録した差分の読み取り（§7.3、比べるパス `docs/dev/adr/0038-deadcode-and-race-free-timing.md`。差分が食い違いの項の削除に限られること）。manual: PR のレビューで、AC-13 の各項目の内容を読む | ステップ 1-3 |

### 7.2 一時スクリプトの記録

#### `_checks/diff_scope.sh`

- **スクリプト:** `docs/tasks/0155_build_check_failure_log/_checks/diff_scope.sh`。マージの基点と比べるコミットの間の差分の範囲を確かめる。確かめる AC: AC-04・AC-05・AC-09。
- **確かめ:** `makefile-precommit`、`guard-test`、`contract-unchanged`。各確かめは、少なくとも 1 つの壊し方で失敗する。
- **予定の実行:** PR を作る前に、`/runplan` のエージェントが、フェーズ 1・2 を終えたコミットを比べるコミットにして 1 回走らせる。
- **テスト:** コミットしない。
- **壊しの記録:** （`/runplan` が書く）
- **実行の記録:** （`/runplan` が書く。マージの基点と比べるコミットの ID、出力を残す）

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
- **実行の記録:** （`/runplan` が書く。マージの基点と比べるコミットの ID、2 つの集合を残す）

### 7.3 記録した差分の読み取り

AC-11・AC-12・AC-13 は、文書の小さな差分なので、記録した差分の読み取りで確かめる（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」）。`/runplan` が、ステップ 1-2・1-3・2-4 を実装したコミットの後で、決まったコマンドを走らせて、下の形で記録する。

Diff record (AC-11):

- Compared paths: `docs/dev/guides/fixprguard_guide.md`

Diff record (AC-12):

- Compared paths: `CLAUDE.md`

Diff record (AC-13):

- Compared paths: `docs/dev/adr/0038-deadcode-and-race-free-timing.md`

## 8. 成功基準

- **機能:** §7.1 のすべての AC に、確かめの結果がある。`failure_tail.sh` が、失敗したテストとパッケージの行が末尾に残ることを示している。
- **品質:** `make fmt`・`make test`・`make lint`・`make doc-guard` が通る。追加・変更したテストは、壊し確認の結果をコミットメッセージに持つ。
- **セキュリティ:** `finish` は出力を区切りのブロックで返し続ける（AC-07・AC-08）。プロトコル番号と `/fixpr`・`/runpr` の手順書は変わらない（AC-09）。
- **文書:** `CLAUDE.md`・ガイド・ADR-0038 が実装と一致している（AC-11〜AC-13）。ADR-0038 の食い違いの項の削除が、編集上の訂正としてコミットメッセージと PR の説明に記録されている。

## 9. 次のステップ

- PR-1 のマージの後、利用者が最新の `main` から `make install-fixprguard` を実行し、`fixprguard` を入れ直す（要件定義書 §4.4）。
- PR-1 のマージの後、`/runpr` が #1356 を閉じる（タスクの最後の計画の PR であるため）。
- 開いている PR のブランチは、`main` を取り込んだ後に `-v` なしの `make test` を走らせる（設計書 §8）。
