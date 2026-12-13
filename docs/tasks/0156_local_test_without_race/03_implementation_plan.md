# 実装計画書：ローカルのテストを既定で `-race` なしにし、fixprguard のテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-09 |
| Review date | 2026-12-09 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装概要

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次のことを実装する。

1. 変更の前と PR-1 の時点の計測を走らせる一時スクリプトを置き、どの変更よりも先に変更の前を測る（F-007。設計書 §3.7・§6.2・§6.3）。
2. `internal/fixprguard` のテストのメモリ使用量を調べ、テストのコードの範囲で減らす（F-006。設計書 §3.6）。
3. パーサの時間の期限を、`YT2COLUMN_TEST_TIMING` が判定を求めるときだけ判定する（F-003。設計書 §3.4）。
4. 手元の実行経路から `-race` を外し、`make test-race` を足し、ガードのテストで関係を固定する（F-001・F-002・F-004。設計書 §3.2・§3.3）。
5. `CLAUDE.md`・コメント・ADR を実装の後の状態に合わせる（F-008。設計書 §3.8）。
6. すべての変更の後には測らない。AC-18 の「後」の値は、PR-1 の時点の計測で代える（F-007。§1.5）。

製品側と開発側のパッケージの一覧の比較（F-005）は、このタスクから外した（§1.5）。

### 1.2 実装方針

- **順序:** 設計書 §8 の 7 つの手順を、そのままフェーズ 1〜7 にする。手順 4（パッケージの一覧の比較）はこのタスクから外したので、フェーズ 4 は欠番である（§1.5）。フェーズ 3 は、フェーズ 5 で実行経路から `-race` を外す前に入れる（設計書 §8）。
- **PR:** 2 つに分ける（§1.3・§1.5）。PR-1 はフェーズ 1・2、PR-2 はフェーズ 3・5〜7 である。PR-2 の中では、フェーズ 3 のコミットをフェーズ 5 のコミットより先に置く。
- **計測の前提:** 計測と fixprguard の調査は、ほかの worktree のテストもメモリを多く使うアプリも止めた、空いた状態で行う。そのため `/runplan` は計測の前に止まり、人に確かめてもらう（§1.3）。
- **1 つのコミットで変えるもの:** `Makefile`・`.pre-commit-config.yaml`・`internal/devguard/makefile_test.go` のフラグの部分は、同じコミットで変える。ガードのテストは `make test` のフラグを固定しているので、別のコミットに分けると途中のコミットで `make test` が失敗する。
- **テストの壊し確認:** 追加・変更するテストは、守る実装を壊して失敗することを確かめ、そのことをコミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。一時スクリプトの壊し確認は §7.2 の記録に書く。壊し方は本書に並べない。
- **一時スクリプトの言語:** シェル（`#!/bin/bash`）と `awk` で書く（設計書 §3.7）。macOS の `/bin/bash` は 3.2 なので、連想配列や `mapfile` など 3.2 にない機能は使わない。想定運用環境は、計測する開発者の macOS の作業ツリーだけである（要件書 §4.4、設計書 §3.7）。スクリプトのテストはコミットしない。
- **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは足さない。
- **製品のコードと CI:** 変えない。`internal/fixprguard` と `cmd/fixprguard` の下で変えるのは、テストのファイルとビルドタグ `test` のファイルだけである（AC-15）。

### 1.3 計画の際に決めたこと（2026-12-09）

- **PR の分け方:** 3 つの PR にする。PR-1 は計測のスクリプト、変更の前の計測、fixprguard の調査と削減（フェーズ 1・2）。PR-2 はパーサの時間の期限とパッケージの一覧の比較（フェーズ 3・4）。PR-3 は実行経路のフラグの切り替え、ガード、文書、ADR、変更の後の計測（フェーズ 5〜7）。
  - 理由: PR ごとに関心がそろう。PR-1 は計測と調査、PR-2 は `-race` を外す前の前提づくり、PR-3 は切り替えそのものである。PR-2 は今のフラグのままでも `make test` が通るので、単独で入れられる。
  - 代償: PR-1 と PR-3 の間に `main` が進む。設計書 §6.3「ほかのタスクの変更」の手当て（ステップ 7-2）で扱う。PR-1 は計測のスクリプトと fixprguard のテストの変更という種類の違う 2 つを含み、変更の前はレビュー前のスクリプトで測る。レビューでスクリプトを直したときは、§1.3「スクリプトを直したときの記録」の手順で測り直す。PR-3 は切り替え、文書、変更の後の計測を含み、計測のために人の確認を待つまで PR を作れない。
  - PR の境界のレビューでは、PR-1 を計測のスクリプトと fixprguard の 2 つに、PR-3 を切り替えと変更の後の計測の 2 つに分ける案（4〜5 つの PR）が挙がった。人が選んだ 3 つの PR を変えず、上の代償として記録した。
  - 採らなかった案: 2 つの PR（フェーズ 3〜7 を 1 つにすると、PR-2 が大きくなる）。1 つの PR（`main` のずれは最も小さいが、レビューの量が最も大きい）。
  - 人が推奨のとおりに選んだ。ADR: なし（PR の分け方はこのタスクの中で閉じる）。
  - 2026-12-13 に、PR-2 と PR-3 を 1 つの PR-2 にまとめ、フェーズ 4 を外し、変更の後の計測をやめた（§1.5）。上の代償のうち、ステップ 7-2 の手当てと、計測のために人の確認を待つことは、なくなった。
- **計測を走らせる人と時機:** `/runplan` のエージェントが、計測の前に止まって人に確かめてもらう。人が、ほかの worktree のテストとメモリを多く使うアプリを止めたと答えたら、エージェントがスクリプトを走らせて記録する。PR-1 では、fixprguard の調査も同じ空いた状態のうちに行う。
  - 理由: 空いた状態を作れるのは人だけだが、走らせて記録するのはエージェントのほうが確実である。確認は `/runplan` の中で行うので、PR の `自動送信` は `auto` のままでよい。
  - 計画を書いた時点では、このマシン（18 GiB）の空きページは 4017 で、30 秒の間に `Compressions` が約 22 万ページ（約 3.4 GiB）増えた。今のままでは、次の項のしきい値でほとんどの回が無効になる。
  - 採らなかった案: 人が都合のよい時に手で走らせ、出力をエージェントに渡す（その PR の `自動送信` が `hold` になる）。
  - 人が推奨のとおりに選んだ。ADR: なし。
- **メモリが逼迫した回のしきい値と回数の上限（設計書 §3.7）:** `internal/fixprguard` の `-race` 付きの組み合わせでは、その回の間の `Compressions` の増分にページサイズを掛けたバイト数が、その回の最大常駐サイズの 5% を超えた回を無効にする。`Swapouts` が増えた回も無効にする。回数の上限は 6 回とし、有効な回が 3 回そろったら終える。
  - 理由: 無効にする側に倒しておけば、最大常駐サイズが小さく出た回で AC-17 が通ることは起きにくい。`Compressions` はマシン全体の値なので、ほかのプロセスの圧縮も数える。5% は、同じコードでも回ごとに揺れる幅と同じ程度の大きさとして選んだ。
  - ページサイズは `vm_stat` の見出しの行から読む（計画を書いた時点では 16384 バイト）。
  - 採らなかった案: 最大常駐サイズの 10%（無効になりにくい代わりに、小さく出た回を採る余地が広がる）。増分が 1 でもあれば無効（今のマシンではまず通らない）。
  - 人が推奨のとおりに選んだ。ADR: なし。
- **手元のフラグの変数の名前（設計書 §1「手元の実行経路のフラグを持つ `Makefile` の変数」）:** `LOCAL_GO_TEST_FLAGS` とする。設計書が仮に使った名前をそのまま使い、名前だけで「手元の `go test` のフラグ」と読めるからである。本書を書く際に決めた。人には尋ねていない。ADR: なし。
- **`race` なしの一覧を持つフィールド（設計書 §3.5）:** `Lists` に `noRaceListedByGOOS` を足す。今の `listedByGOOS`（`race` 付きの一覧）は名前を変えず、コメントで `race` 付きの一覧であることを明示する。名前を変えると差分と参照の直しが広がるだけだからである。本書を書く際に決めた。人には尋ねていない。ADR: なし。2026-12-13 に、フェーズ 4 とともに外した（§1.5）。
- **`not_race_only_package_left_out` の扱い:** このサブテストは消さずに、名前と期待値を変える（§2 の改名の表）。`race` なしだけのパッケージ（`internal/nr`）を入れるための既存の準備をそのまま使い、`internal/rdep` を両方の一覧にそろえたモジュールの上に置いて、違いが `internal/nr` だけになるようにする。期待値を、黙って落とすことから `ErrRaceListingMismatch` で止まることに変える。テストを消すと、`CLAUDE.md` の「Deleting a test is a claim that must be checked」の手順が加わるうえ、確かめる入力も同じだからである。本書を書く際に決めた。人には尋ねていない。ADR: なし。2026-12-13 に、フェーズ 4 とともに外した（§1.5）。
- **計測の一時スクリプトの分け方（設計書 §3.7）:** 計測の本体 `_checks/measure.sh` と、`go test -exec` に渡すラッパー `_checks/measure_exec.sh` の 2 つのファイルにする。ラッパーは `go test` が別のプロセスとして起動するので、本体の関数にはできない。AC-17 の比較は、本体に変更の前の最大値を引数で渡したときだけ行う（ステップ 1-1）。本書を書く際に決めた。人には尋ねていない。ADR: なし。
- **差分の範囲の確かめ（設計書 §7 の AC-02・AC-03・AC-05・AC-15）:** 1 つのスクリプト `_checks/diff_scope.sh` にまとめ、PR-1 で入れて、各 PR で走らせる。どの確かめも「本タスクの差分」の性質なので、変えるファイルのない PR でも通ることを確かめる意味がある。本書を書く際に決めた。人には尋ねていない。ADR: なし。

- **文書の更新を置く PR:** 設計書 §8 は文書・コメント・ADR を手順 6 にまとめるが、本書は、パーサの期限の判定の条件と、一覧の比較で止まることを述べる箇所を、コードと同じ PR-2 で直す（ステップ 3-2・3-3・4-3）。対象は、`CLAUDE.md` の該当の行、`Makefile` の `test-parse-norace` のコメントのうち環境変数の項、ADR-0038 の決定 3 の食い違いの項である。`-race` の有無と実行経路を述べる箇所は、設計書のとおりフェーズ 6 で直す。
  - 理由: PR-2 のマージから PR-3 のマージまでの間、`CLAUDE.md` と ADR が `main` のコードと食い違わないようにするためである。設計書の決定（直す箇所と内容）は変えず、直す時機だけを PR に合わせる。
  - 本書を書く際に決めた。人には尋ねていない。ADR: なし。
  - 2026-12-13 に PR-2 と PR-3 をまとめたので、どの箇所も同じ PR-2 で直す。一覧の比較の箇所は、フェーズ 4 とともに外した（§1.5）。

- **スクリプトを直したときの記録:** `measure.sh` か `measure_exec.sh` を、変更の前の計測の後に直した人は（PR を作った後の `/fixpr` を含む）、requirements_process.md「Temporary script record」の「Rewriting」に従う。壊し確認をやり直して壊しの記録をすべて書き直し、それまでの計測（変更の前と、行っていれば PR-1 の時点）をやり直して実行の記録を置き換える。やり直す前に、ステップ 1-3 の最初の問いで人に空いた状態を作ってもらう。変更の前の計測は、分岐元に直した後の `_checks/` だけを足したコミットで測る。このコミットは、分岐元と PR の `_checks/` から誰でも作り直せるので、コミットの ID と、`git diff --name-only` で分岐元との差が `_checks/` だけであることを §7.5 に書く。
  - 理由: 規約がこの手順を求めるうえ、前後の計測が同じスクリプトでないと AC-17 の比較が成り立たないからである。本書を書く際に決めた。人には尋ねていない。ADR: なし。
- **PR-1 の時点の AC-17 の確認（ステップ 2-2）:** 要件書と設計書は AC-17 の比較を変更の後の 1 回だけと定めるが、本書は、fixprguard のテストを変えたときに PR-1 の終わりでも同じ比較を走らせ、通ることを PR-1 を作る条件にする。
  - 理由: AC-17 が通らないと分かる時点を PR-3 から PR-1 に早め、通らない変更が `main` に入ってから PR-3 で直すことになるのを避ける。PR-2 と PR-3 は `internal/fixprguard` を変えないので、比べる値は変わらない。代償は、空いた状態での計測がもう 1 回（1 時間前後）増えることである。
  - PR の境界のレビューの指摘を受けて本書を書く際に決めた。人には尋ねていないので、PR のレビューで判断してもらう。ADR: なし。
  - 2026-12-13 に、この比較を AC-17 の合否とし、変更の後には測らないことにした（§1.5）。

この計画書の PR に ADR の変更はない（上の各項の「ADR: なし」のとおりである）。ADR-0038 の食い違いの記述は、決定 3 の項と決定 2 の項を、どちらも PR-2 で外す。ADR-0016 の古くなる記述も PR-2 で直す。どれも編集上の訂正として行う（ステップ 3-3・6-2・6-3）。

### 1.4 既存コード調査結果（基準コミット `32ebcb48`）

`origin/main`（`32ebcb48`）で確かめた。設計書の行番号（`a5982471` の時点）は、`CLAUDE.md` の「Development Notes」の行（設計書の `:1248` は `32ebcb48` では `:1256-1257`）を除いて一致した。`a5982471..32ebcb48` で変わった関係するファイルは、`CLAUDE.md`・`docs/dev/conventions/package_reference.md`・`internal/devguard/settings_test.go` で、どれも本タスクの箇所ではない。

- **手元の実行経路のフラグ:** `Makefile:96`（`test`）、`:131`（`test-product`）、`:135`（`test-dev`）、`:188`（`doc-guard`）が `-tags test -race` を持つ。`.pre-commit-config.yaml:12` の `entry` も同じである。`GOTEST` は `$(GOCMD) test`（`Makefile:4`）、`.PHONY` は `Makefile:54` にある。CI の 4 つのレシピは `Makefile:103`・`:141`・`:144`・`:201` にあり、変えない。
- **`-race` を述べるコメント:** `git grep -n -i -e '-race' -e 'race detector' -e 'race build' -e 'race run' 32ebcb48 -- ':!docs/tasks' ':!docs/research' ':!extension'` の結果のうち、変える実行経路を述べるものは設計書 §3.1 の表の箇所と一致した。表にない次の箇所は、`-race` の一般的な性質を述べるだけで、変えない。
  - `internal/testsplit/golist.go:46-50`（`race` のタグで一覧を作る理由）。
  - `internal/writer/markdown_test.go:127`（`-race` でも線形の判定は 1 秒未満）。
  - `internal/publisher/display_render_norace_test.go:5-9`（`!race` のファイルの定数）。
  - `internal/coveragecompare/target_go.go:35`（`make coverage-compare` は `-race` を付けない）。
- **ガードのテストとヘルパー（`internal/devguard`）:**
  - `TestPreCommitGoTestMatchesMakeTest`（`makefile_test.go:38-63`）は、`:40` で `make test` の 1 つ目の `go test` を文字列 `go test -tags test -race ./...` で固定し、フックの `entry` を同じ文字列から作って比べる（`:49`）。
  - `TestMakeDocGuardTargets`（`:86-125`）と `TestProductDevMakeTargetsRunTestsplit`（`product_dev_targets_test.go:80`、期待値は `wantGoTestFlags` の `:38-46`）は、`make test` のフラグから期待値を作るので、変えずに通る。
  - `goTestCalls`（`makefile_test.go:660-683`）は、`make -n` の出力から、下位の make が出す行も含めてすべての `go test` を拾う。`splitGoTestArgs`（`:688-697`）は `./` で始まる引数をパッケージとみなす。
  - `newDocGuardStub`（`:708-728`）の偽の `go` は、第 1 引数が `test` のときだけ動き、失敗させるためのファイルがあれば `1` で終わる。`docGuardStub.run`（`:970-998`）は `exec.Command(makePath, "doc-guard")` でターゲットを固定している。呼び出し元は `TestMakeDocGuardOutput`（`:130` の関数の `:147`）だけである。
  - `TestDocGuardRunsDevGuards`（`:71-79`）は、`internal/devguard` が `DOC_GUARD_PKGS` に含まれることを確かめる（AC-11）。
  - `product_dev_targets_test.go` には、手元の実行経路の `-race` を述べるコメントはない（`:32-33` は CI のターゲットの期待値）。
- **パーサのテスト（`internal/transcript`）:**
  - `TestParseCopiedLargeInputs` は `copied_format_test.go:1065` にあり、期限の判定は `:1101` の `copiedParseChecksDeadline && elapsed > copiedParseDeadline` だけである。期限を述べるコメントは `:1028-1035`（定数の前）と `:1050-1064`（テストの前）にある。
  - `copied_format_test.go` は既に `os` を読み込んでいる（`:9`）。同じパッケージの `makefile_test.go` は `internal/maketestutil` を読み込んでいる（`:16`）ので、読み込みの循環は起きない。
  - 線形時間のテストの読み方は `internal/publisher/display_render_test.go:239-243`（`maketestutil.TimingEnabled(os.LookupEnv)`、エラーなら `t.Fatalf`）である。`TimingEnabled` 自身の値の読み方は `internal/maketestutil/make.go` にあり、そのテストは `internal/maketestutil/make_test.go` にある。
  - `TestMakeTestParseNorace`（`makefile_test.go:48`。コメントは `:40-47`）は `make test-parse-norace` のレシピを、`TestMakeTestRunsParseNorace`（`:106`）は `make test` が最後に `make test-parse-norace` を走らせることを確かめる。どちらも変えずに通る。
- **パッケージの一覧（`internal/testsplit`）:** フェーズ 4 を外したので（§1.5）、ステップ 6-1 でコメントを直すときにだけ使う。
  - `Lists.listedByGOOS` は `race` 付きの一覧だけを持つ（`lists.go:29-31`・`:62-68`）。`race` なしの一覧は `sides.listed` に `hostConfigs(testTag)` の順で既にある（`lists.go:142`・`:153-186`、`golist.go:51-58`）。タグの値は `testTag = "test"` と `raceTestTags = testTag + ",race"`（`golist.go:65-68`）である。
  - `JobPatterns` の呼び出し元は、本体では `Repo.Packages`（`classify.go:177`）だけ、テストでは `packages_test.go:94` だけである（`git grep -n JobPatterns 32ebcb48`）。`Lists` を作るのは `ComputeLists`（`lists.go:76-86`）と、`packages_test.go:90-93` の複合リテラルだけである。`Lists` は具体的な型による分岐の対象ではないので、作り方を確かめるガードは必要ない。
  - `Repo.Packages`（`classify.go:170-182`）の呼び出し元は、`cmd/testsplit/main.go:210`（`packages`）と `:243`（`run`）、および `packages_test.go` である。`cmd/testsplit` のテストは `fakeRepo` を使い、本物の `Packages` を呼ばない。
  - `PackagesFailureLine`（`classify.go:187-192`）は、`ErrEmptyPackageList` でなければ `goListReason`（`:343-353`）を通るので、新しいエラーの分岐を足さないと `go_list_failed` と書く。
  - 偽のモジュール `newFakeModule`（`lists_test.go:129-200`）は、`internal/rdep/` を `race` 付きの一覧だけに置いている（`:153-154`）。`lists_test.go`・`classify_test.go`・`golist_test.go` はこの違いを意図して使っている。`packages_test.go` では、最上位の `repo`（`:19-20`）を `host_packages_of_each_job`（`:22`）と `empty_list`（`:99`）が使う。`total_timeout`（`:59`）と `go_list_failed`（`:115`）は、一覧の比較の前に失敗する偽物を使う。
  - `cmd/testsplit/main.go` の説明のコメント（`:17-38`）は、`packages` と `run` の失敗を「go list の失敗か空の一覧」と書いている。
  - `docs/dev/conventions/package_reference.md:142` の `internal/testsplit` の行は、`Lists.JobPatterns`・`ErrEmptyPackageList`・`PackagesFailureLine` を挙げる。
- **`internal/fixprguard` のテスト:** トップレベルのテスト関数は 255（`grep -c '^func Test' internal/fixprguard/*_test.go` の合計）、`t.Parallel()` は 533 か所ある。テストでだけビルドされるファイルは `test_helpers.go`・`test_helpers_git.go`・`test_helpers_review.go` と、`fixprguardtest/` の `env.go`・`isolate.go`・`template.go` で、どれも 1 行目が `//go:build test` である。
- **文書:** `CLAUDE.md` の「Test Commands」の該当行は `:220`（`make test`）・`:221`（`make test-product`）・`:222`（`make test-dev`）・`:226`（pre-commit のフックのコマンド）・`:229`（`make test-parse-norace`）・`:230`（`make doc-guard`）・`:232`（`go test -tags test -v ./...`）、「Development Notes」は `:1256-1257` である。ADR-0038 の食い違いの項は `docs/dev/adr/0038-deadcode-and-race-free-timing.md:65`（決定 2）と `:71`（決定 3）、ADR-0016 の該当の文は `docs/dev/adr/0016-document-test-policy.md:27` の最後の文である。ADR-0038 の「決定」の冒頭の項と「結果」は、要件書の PR で実装の後の状態に書き直してある。
- **計測の道具:** `/usr/bin/time -l -o` と `date +%s.%N` は、設計書のレビューの際に macOS 26 で使えることを確かめてある。`date +%s.%N` は、計画を書いた時点でも `1796778609.500501000` の形を返した。`vm_stat` の見出しの行は `Mach Virtual Memory Statistics: (page size of 16384 bytes)` で、`Compressions` と `Swapouts` の行がある。マシンは macOS 26.6.2・12 コア・物理メモリ 19327352832 バイト（18 GiB）、`go version go1.27.1 darwin/arm64` である。

新しいパッケージ、型、テストのヘルパーのファイルは足さない。

### 1.5 実装の際に決めたこと（2026-12-13）

- **計測のスクリプトの前提の確かめで、スクリプト自身のテストのバイナリを数えない:** 設計書 3.7 節の前提の確かめは、スクリプト自身の `go test` が作業用の一時ディレクトリ（`GOTMPDIR`）に作ったテストのバイナリを数えない。
  - 理由: `internal/ytdlpsource` のテストは、`go test` が終わった後も、自分のテストのバイナリの写しを補助のプロセスとして最長で約 3 分残す。そのため、計測自身が残したプロセスで次の回の確かめが止まった。AC-19 が求めるのは、ほかの worktree のテストが走っていなかったことであり、除くのはこの計測自身が作ったバイナリだけである。
  - 代償: 残った補助のプロセスが次の回と重なりうる。眠るだけのプロセスなので、値への影響は小さいとみて受け入れる。重なったかどうかは出力に出ない。
  - ADR: なし（このタスクの計測のスクリプトの中で閉じる判断である）。
  - ステップ 1-1 の「前提の確かめと環境の記録」も、この例外を書く。
  - 2026-12-13 に、`/runplan` のセッションで人が承認した。

- **その時点のスワップの使用量と圧縮されたページの数を記録しない:** 設計書の「実装の際に決めたこと（2026-12-13）」のとおり。ステップ 1-1 の「前提の確かめと環境の記録」は、設計書 §3.7 の「環境の記録」のうち、この 2 つを除く。
  - 2026-12-13 に、`/relayreview` のセッションで人が承認した。
- **受け渡しのレビューの指摘のうち、計測のスクリプトの 2 つを直さない:** PR-1 の受け渡しのレビュー（`relay-4442870f0abccefa`）の指摘のうち、`measure.sh` の時刻の確かめ（各行の始まりと終わりを数として確かめ、終わりが始まりより前の行で止まる）と、`measure_exec.sh` の冒頭の説明（記録の行は共有のファイルに足し、パッケージごとのファイルは `/usr/bin/time` の出力である）は、直さない。
  - 理由: 下の「変更の後には測らない」で、スクリプトは PR-1 の後には走らせない。時刻の誤りが響くのは合否に使わない合計の上限だけで、冒頭の説明は合否に関わらない。直すと、§1.3 の決まりで壊し確認と計測をすべてやり直すことになる。PR-1 までの記録では、どの回も合計の上限が最大のバイナリの値を上回っている。
  - 代償: 合計の上限の時刻の確かめが緩いまま残る。冒頭の説明が実際の書き方と違うまま残る。
  - ADR: なし。
  - 2026-12-13 に、利用者との会話で人が承認した（初めは PR-3 の計測の前に直すと `/relayreview` のセッションで決めたが、この会話で改めた）。
- **パッケージの一覧の比較（F-005）を外す:** 要件書と設計書の「実装の際に決めたこと（2026-12-13）」のとおり、別の issue（#1410）にする。フェーズ 4（ステップ 4-1〜4-4）と AC-12 の確かめを削り、フェーズ 4 は欠番とする。`internal/testsplit/lists.go` のうち、手元のターゲットが `-race` 付きで走ると述べるコメントは、ステップ 6-1 で直す（AC-21）。§2 の改名の表の 1 行（`not_race_only_package_left_out` の改名）も外した。
  - 理由: 目的（手元のテストを既定で `-race` なしにし、テストのメモリを減らす）に必要ない。今の `main` では `-race` の有無で一覧が変わらない（設計書 §3.5）。
  - ADR: なし。
  - 2026-12-13 に、利用者との会話で人が承認した。
- **変更の後には測らない:** 要件書と設計書の「実装の際に決めたこと（2026-12-13）」のとおり。PR-2 では `measure.sh` を走らせず、`measure.sh` の実行は PR-1 で終わる。AC-18 の「後」の値は、§7.5 の「PR-1 の時点」（コミット `0d49a9b509b62ff03067e051341516d7e2b3f7e6`）で代える。この計測は、全体の `-race` 付きと `-race` なしの組み合わせを同じコミット・同じマシン・同じ状態で測っているので、その差が、手元の実行経路を `-race` なしにする効果を表す（中央値で、最大のバイナリは約 2.3 GB と約 0.47 GB、合計の上限は約 5.6 GB と約 1.8 GB、実時間は 185 秒と 101 秒。合計の上限は参考の値である）。ステップ 7-2 では、この代わりの記録を §7.5 に書く。AC-17 は、ステップ 2-2 の PR-1 の時点の比較（通った）で決めた。設計書 §6.3「ほかのタスクの変更」の調べも行わない。
  - 理由: 目的は、手元のテストを既定で `-race` なしにする最短の道である。CI のメモリ使用量は、当面そのまま受け入れる。`measure.sh` は 4 つの組み合わせをすべて走らせたときだけ通る（`completeness`。§7.2）ので、1 回の計測に 40 分前後と、人が用意する空いたマシンが必要になる。フラグを切り替えた後の全体の `-race` なしの実行は、PR-1 の時点の `all-norace` と同じものを走らせるので、得られる情報は少ない。
  - 代償: PR-2 のコミット（パーサのテストの変更など）と、ほかのタスクの変更は、値に含まれない。どの値も合否を決めないので、受け入れる。手元の実行経路が `-race` なしで走ることは、計測でなく F-004 のガードのテスト（AC-10）で、AC-01〜AC-07 の関係として確かめる。PR-2 が `internal/fixprguard` のテストのファイルを変えることになったときは、止まって人に尋ねる（もう一度測るか、人が扱いを決める）。今の PR-2 の計画は、そのファイルを変えない。
  - ADR: なし。
  - 2026-12-13 に、利用者との会話で人が承認した。
- **PR-2 と PR-3 をまとめる:** フェーズ 3・5〜7 を 1 つの PR-2 にする。フェーズ 3 のコミットは、フェーズ 5 のコミットより先に置く（設計書 §8 の順序）。
  - 理由: フェーズ 4 を外すと、元の PR-2 はフェーズ 3 だけになる。PR を 1 つ減らすと、CI、レビュー、`/runpr` の 1 回分を省ける。フェーズ 3 をフェーズ 5 より先に入れる順序は、同じ PR の中のコミットの順で守れる。
  - 代償: PR-2 のレビューの量が増える。
  - ADR: なし。
  - 2026-12-13 に、利用者との会話で人が承認した。

## 2. 実装手順

**改名の表:** 本タスクで名前を変えるものはない（フェーズ 4 を外したため。§1.5）。

### フェーズ 1: 計測のスクリプトと変更の前の計測（F-007）

**対象ファイル:** `docs/tasks/0156_local_test_without_race/_checks/measure.sh`、`_checks/measure_exec.sh`、`_checks/diff_scope.sh`、本書

一時スクリプトは、[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」に従う。必須の 4 つの性質（目的のものを検出する、正常なときに検出しない、決められないときは通さない、呼び出し元を汚さない）を持たせ、設計書 §3.7 が挙げる環境の記録と逼迫した回の扱いのほかに、守りの仕組みは足さない。

#### ステップ 1-1：計測のスクリプトを書く

- [x] `_checks/measure.sh` と `_checks/measure_exec.sh` を、設計書 §3.7 と §6.2 のとおりに書く。持つ機能は次のとおりである。
  - **組み合わせ:** `internal/fixprguard` の `-race` 付きと `-race` なし、全体（`./...`）の `-race` 付きと `-race` なしの 4 つを、1 回の起動で順に測る。
  - **回数:** 組み合わせごとにウォームアップの 1 回を走らせて捨て、その後に 3 回測る。`internal/fixprguard` の `-race` 付きだけは、§1.3 のしきい値で無効にした回を除いて有効な回が 3 回そろうまで、最大 6 回測る。
  - **値:** パッケージ単位では、`go test -c` で作ったバイナリを `/usr/bin/time -l` の下で走らせ、最大常駐サイズ、実時間、`peak memory footprint` を取る。全体では、`go test -count=1 -exec measure_exec.sh` の実時間、ラッパーの記録から求めたバイナリの最大常駐サイズの最大値、合計の上限（§7.5 の「合計の値の求め方」。設計書 §6.2 の 4・5）を取る。
  - **外部のコマンドの呼び方:** `go test -exec` に渡すラッパーは、`measure.sh` 自身の場所から求めた絶対パスで渡す（`go test` はラッパーをパッケージのディレクトリから起動するので、相対のパスや名前だけでは見つからない）。`/usr/bin/time` と `/bin/date` は絶対パスで呼ぶ。
  - **前提の確かめと環境の記録:** 設計書 §3.7 の「前提の確かめ（AC-19）」「環境の記録」のとおり。`GOGC`・`GOMEMLIMIT`・`GOMAXPROCS`・`GOFLAGS` は、スクリプトの初めで外し、`go` の呼び出しにも、`go test -c` で作ったバイナリを直接走らせるときにも及ぶようにする（`GOGC` などはバイナリが実行時に読む）。`go test` が作るテストのバイナリは `GOTMPDIR` で作業用の一時ディレクトリの下に置き、前後の確かめはそのディレクトリの下のテストのバイナリだけを除く。`internal/ytdlpsource` のテストが、別のプロセスグループに移した自身のバイナリを `go test` の終わった後も数分残すためである。
  - **決められないときは通さない:** 設計書 §3.7 の「決められないときは通さない」の 4 つの場合に、値を出さずに `0` 以外で終わり、止まった確かめの名前、何回目か、足りないか余分なパッケージを、標準エラー出力に 1 行で書く。
  - **出力の欠け:** 4 つの組み合わせのどれかで有効な回が 3 回そろわないとき（壊し確認で組み合わせを絞った実行を含む）は、`completeness` として値を出さずに `0` 以外で終わる。`ac17`（AC-17 の比較。次の項）は `internal/fixprguard` の `-race` 付きの組み合わせを測り終えた直後に行い、通らなければその行を書いてすぐに `0` 以外で終わる。`completeness` はすべての組み合わせの後に確かめる。比べるための最大値の行を含む計測の値は、すべての確かめが通ったときだけ最後に出す。
  - **AC-17 の比較:** `internal/fixprguard` の `-race` 付きの有効な回（逼迫で無効にした回を除く）の最大常駐サイズの最大値を、比べるための 1 行として出力に含める。変更の前のその値を引数で受け取ったときだけ、今回の有効な回の中央値がその値を超えないかを比べ、結果を 1 行で出す。超えたときは `0` 以外で終わる。
  - **出力:** 設計書 §3.7 の「出力」のとおり、§7.5 に写せる形で標準出力に書く。
- [x] 確かめの名前は §7.2 の `measure.sh` の記録のとおりにし、止まったときの 1 行に含める。
- [x] 作業ファイルは作業ツリーの外の一時ディレクトリに置き、`INT`・`TERM` を含むどの終わり方でも消す。ビルドキャッシュは消さない。
- [x] 2 つのファイルをコミットする。このコミットの差分は `_checks/` の中だけにする（設計書 §6.3。§7.5 の記録に、分岐元とこのコミットの差が `_checks/` の中だけであることを書く）。

#### ステップ 1-2：差分の範囲を確かめるスクリプトを書く

- [x] `_checks/diff_scope.sh` を書く。マージの基点と比べるコミットを引数で受け取り、その間の差分について、§7.2 の `diff_scope.sh` の記録に挙げる 4 つの確かめを行う。
  - `precommit-scope`（AC-02）: `.pre-commit-config.yaml` の差分が、`go-test` フックの `entry` の行と、そのフックの前の説明のコメントの行に限られる。
  - `doc-guard-pkgs`（AC-03）: `Makefile` の `DOC_GUARD_PKGS` の代入（継続の行を含む）が、2 つのコミットでバイト単位で同じである。ほかに `DOC_GUARD_PKGS` に代入する行があるときは通さない。
  - `ci-unchanged`（AC-05）: `.github/workflows/` の下に差分がない。`Makefile` の `test-product-ci`・`test-dev-ci`・`test-ci`・`doc-guard-ci` のレシピ（ターゲットの行と、その後のレシピの行。空行とコメントの行の後に続くレシピの行も含む）が、2 つのコミットで同じである。
  - `fixprguard-scope`（AC-15）: `internal/fixprguard/` と `cmd/fixprguard/` の下で追加・変更・削除されたファイル（名前の変更の検出を切り、移動は古いパスの削除と新しいパスの追加として読む）が、`_test.go` のファイルか、`//go:build test` の行を持つファイルに限られる。追加されたファイルは比べるコミットの内容で、削除されたファイルはマージの基点の内容で、変更されたファイルはその両方の内容で判定する（本体のファイルに `//go:build test` を足して本体のビルドから外す変更を通さない）。判定できない形のビルドの制約は通さない。
- [x] コミットやファイルを読めないとき、読み取りの形が期待と違うときは、通ったと報告しない。
- [x] 各確かめの結果を 1 行ずつ出し、すべて通ったときだけ `0` で終わる。
- [x] ステップ 1-1 のコミットと同じコミットにしてよい。どちらにしても、変更の前の計測のコミットと分岐元の差は `_checks/` の中だけにする。

#### ステップ 1-3：壊し確認

- [x] `select-question`（`.claude/commands/_lib/harness.md`）で人に尋ね、ほかの worktree のテスト、エージェントのセッションの重い処理、メモリを多く使うアプリを止めてもらう。`/chief` が見張っているときは、`/chief` を止めるか、作業中にどの workspace にも自動送信が起きないようにしてもらうことも頼む（`/runplan` や `/mergemain` の自動送信は重い `go test` を走らせる）。人が「止めた」と答えるまで `measure.sh` を走らせない。問いの前の説明には、この壊し確認、ステップ 1-4 の計測、フェーズ 2 の調査にかかるおおよその時間を書く。同じ空いた状態のうちに、ステップ 1-3・1-4・2-1 を行う。

- [x] 3 つのファイルをコミットした後、作業ツリーに変更がない状態で、`measure.sh` と `diff_scope.sh` の各確かめが、少なくとも 1 つの壊し方で失敗することを確かめる。失敗は、止まった行が壊した確かめの名前を出し、`0` 以外で終わったことで判定する。ほかの確かめで止まった実行は、その壊し方の確認にならない。`diff_scope.sh` はすべての確かめを報告するので、壊した確かめ自身の行が失敗を報告し、`0` 以外で終わったことで判定する。
  - `measure.sh` の壊し方は作業ツリーの変更か引数で作り、次の手順の前に戻す。走らせる組み合わせやパッケージを 1 つの変数で絞れるようにしておき、壊し確認では絞って時間を抑えてよい。メモリの逼迫で `pressure` や `precondition` に先に止まらないよう、壊し確認は、この手順の最初の問いで人が空いた状態を作った後に行う。
  - `diff_scope.sh` は 2 つのコミットを比べるので、壊し方は引数で渡すコミットの組で作る。
- [x] 結果は、確かめた内容のコミットの ID とともに、手元（作業ツリーの外）に控えておく。§7.2 に書いてコミットするのは、ステップ 1-4 の計測の後にする。計測するコミットと分岐元の差を `_checks/` の中だけに保つためである。
- [x] 壊し確認でスクリプトを直したときは、直したものをコミットし、壊し確認をすべてやり直す。

**完了条件:** 各確かめが少なくとも 1 つの壊し方で失敗した。`git status --short` が空である。

#### ステップ 1-4：変更の前の計測

- [x] ステップ 1-3 の最初の問いで人が作った空いた状態のうちに行う。状態が崩れたときは、同じ問いをもう一度尋ねてから始める。
- [x] ステップ 1-1〜1-3 の最後のコミット（`_checks/` の中だけを足したコミット）で、`measure.sh` をバックグラウンドで走らせる（`long-run`。上限なし）。
- [x] スクリプトが `0` 以外で終わったときは、黙ってやり直さない。止まった確かめと出力を人に示し、進め方を決めてもらう（設計書 §6.3「テストが失敗した回」）。逼迫で 6 回までに有効な回がそろわなかったときも同じである。
- [x] 通ったら、出力を §7.5 の「変更の前」に写す。分岐元のコミットの ID（`git merge-base origin/main HEAD`）と、測ったコミットの ID と、2 つの差が `_checks/` の中だけであること（`git diff --name-only <分岐元> <測ったコミット>` の出力）も書く。
- [x] ステップ 1-3 で控えた壊し確認の結果を §7.2 に書き、§7.5 の記録と一緒にコミットする。

**フェーズ 1 の完了条件:** §7.2 に 2 つのスクリプトの壊し確認の記録と、`measure.sh` の変更の前の実行の記録がある。§7.5 に変更の前の値がある。

### フェーズ 2: fixprguard のテストのメモリの調査と削減（F-006）

**対象ファイル:** `internal/fixprguard/*_test.go`、`internal/fixprguard/test_helpers*.go`、`internal/fixprguard/fixprguardtest/`（変えるときだけ）、本書

#### ステップ 2-1：調査

ステップ 1-3 で人が作った空いた状態のうちに行う。状態が崩れたとき（人がほかの作業を再開したと答えたときなど）は、もう一度 `select-question` で尋ねてから続ける。

- [x] 設計書 §3.6 の 1〜5 の手順で調べる。コマンドとその出力の要点を §7.4 に書く。
  - パッケージ全体の最大常駐サイズと実時間、`-test.parallel=1` のときの値を取る。
  - トップレベルのテスト関数ごとの最大常駐サイズを取る。時間がかかりすぎるときは、ファイルごとの組で測り、大きい組だけ関数ごとに分ける。どちらで測ったかを §7.4 に書く。
  - 使用量の大きいテストについて、`-test.memprofile` を `go tool pprof -sample_index=alloc_space -top` で読み、大きな確保をしている場所を探す。
- [x] 調査に使ったバイナリとプロファイルは、作業ツリーの外の一時ディレクトリに置き、調べ終えたら消す。
- [x] §7.4 に、使用量の大きいテストとその原因の推定を挙げる（AC-13）。最大常駐サイズが子のプロセスの値でありうること（設計書 §3.6 の最後の段落）も書く。

#### ステップ 2-2：削減

- [x] §7.4 の原因ごとに、テストのコードだけで減らせるか、検出の力を保てるかを判断し、§7.4 に書く（AC-14）。
- [x] 減らせる原因は、テストのファイルかビルドタグ `test` のファイルだけを変えて減らす（AC-15）。原因ごとに 1 つのコミットにする。
- [x] 変えたテストごとに、それが確かめるコードを壊して失敗することを、変える前（親のコミット）と変えた後の両方で確かめ、コミットメッセージに書く（AC-16）。
- [-] テストを削除するときは、削除だけのコミットにし、`make coverage-compare BASE=<親のコミット>` を通して、その出力を最後の行までコミットメッセージと PR の説明に書く（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。この比較は全体のテストを 2 回走らせるので、バックグラウンドで走らせる。（テストを削除しなかったので当てはまらない）
- [x] テストのファイルを変えたときは、すべての削減をコミットし、`make coverage-compare` などほかの `go test` が終わった後に、ステップ 1-3 の問いをもう一度尋ねて空いた状態を作ってもらう。そのうえで、変更の前の最大値の行の値を引数に渡して `measure.sh` を走らせる。`ac17` が通ることを、PR-1 を作る条件とする。出力は §7.5 の「PR-1 の時点」に写す。スクリプトが `0` 以外で終わったとき（`ac17` を含む）は、ステップ 1-4 と同じく黙ってやり直さず、PR を作らずに人に示して扱いを決めてもらう。AC-17 の合否は、この比較で決める（PR-2 は `internal/fixprguard` を変えないので、比べる値は変わらない。§1.5）。
- [x] 減らさなかった原因は、理由を §7.4 に書く。

**完了条件:** `make fmt`・`make test`・`make lint` が通る。

#### ステップ 2-3：本体のコードを変えないと減らせない原因

- [x] そのような原因があるときは、原因と、別の issue にすることを §7.4 に書く（AC-14）。
- [x] issue のタイトルと本文をファイルに書く。本文には、テストの名前やフィクスチャから `@` で始まるアカウント名を写さず（写すときはバッククォートに入れる）、手元の絶対パスや一時ファイルのパスも書かない。両方のファイルに `_context.md` の「Rejected mentions」の確かめを通し、通らなければ文を書き換えて通そうとせず、issue を作らずに止まって人に示す。
- [x] `select-question` で、作成先（このリポジトリ）、タイトル、本文の全体を示して、issue を作ってよいかを人に尋ねる。人が承認したときだけ、示したとおりの内容で作り、番号を §7.4 に書く。人が自分で作ると答えたときは、その旨を書く。
- [-] そのような原因がないときは、ないことを §7.4 に書く。（原因があったので当てはまらない）

#### ステップ 2-4：差分の範囲の確かめ（PR-1）

- [x] PR を作る前に、`git fetch origin main` の後で、`diff_scope.sh` を、マージの基点と `HEAD` で走らせる。出力と 2 つのコミットの ID を §7.3 の「PR-1」に書き、§7.2 の実行の記録を書いてコミットする。
- [x] 記録した後で、`.pre-commit-config.yaml`・`Makefile`・`.github/workflows/`・`internal/fixprguard/`・`cmd/fixprguard/` を変えたときや `main` を取り込んだときは、走らせ直して記録を置き換える。PR を作った後にこの条件に当たったときは、マージを決める人か、その人が指示したエージェントが、マージの前に走らせ直す（requirements_process.md「Right before the merge」と同じ扱い。`/runpr` は `_checks/` のスクリプトを走らせない）。

**フェーズ 2 の完了条件:** §7.4 に AC-13・AC-14 の記録がある。テストのファイルを変えたときは、§7.5 の「PR-1 の時点」に `ac17` が通った記録がある。§7.3 に PR-1 の出力がある。`make test`・`make lint` が通る。

### PR-1 作成ポイント: measurement scripts and fixprguard test memory

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 2-3 / 2-4

**推奨タイトル**: `test(0156): 計測の一時スクリプトを置き、変更の前を測って fixprguard のテストのメモリを減らす`

**レビュー観点**: 計測のスクリプトが、テストのバイナリの値をコンパイルやリンクの値と混ぜずに取り、決められないときと逼迫した回で通さないこと / 変更の前に測ったコミットと分岐元の差が `_checks/` の中だけであること / fixprguard の調査の記録が、使用量の大きいテストと原因と、減らしたかどうかの理由を挙げていること / fixprguard の変更がテストのコードに限られ、変えたテストの壊し確認がコミットメッセージにあること

**実装モデル要件**: high

**判定理由**: ステップ 2-1・2-2 は、調査の結果を見てから何を変えるかを決める前例のない判断であり、ステップ 1-1 は、区間の和の上限と逼迫した回の扱いについて、決められないときに通さない形で書く必要がある。軽いモデルでは、検出の力を落とす削減を選んだり、小さく出た回や読めない記録で通ったと報告したりするおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1409
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: パーサの時間の期限（F-003）

**対象ファイル:** `internal/transcript/copied_format_test.go`、`copied_format_norace_test.go`、`makefile_test.go`、`Makefile`（コメントだけ）、`CLAUDE.md`、`docs/dev/adr/0038-deadcode-and-race-free-timing.md`

#### ステップ 3-1：期限の判定を、環境変数が求めたときだけにする

- [x] `TestParseCopiedLargeInputs` の最初で、`maketestutil.TimingEnabled(os.LookupEnv)` を読む。エラーなら `t.Fatalf` で失敗させる（線形時間のテストと同じ読み方。設計書 §3.4）。
- [x] 期限と比べる条件を、`TimingEnabled` が真で、かつ `copiedParseChecksDeadline` が真のときだけにする。解析の成功、セグメントの数、メモリの確保量の上限の確かめと `t.Logf` は、今のまま環境変数によらず行う。
- [x] `copiedParseChecksDeadline` の名前と値は変えない。
- [x] 壊し確認をして、コミットメッセージに書く。少なくとも次の 4 つを確かめる。
  - 期限を一時的に小さくして（例: 1 ナノ秒）、`-race` なしで環境変数のない `go test -tags test -run '^TestParseCopiedLargeInputs$' ./internal/transcript` が通り、`make test-parse-norace` が失敗すること（AC-08・AC-09）。
  - 確保量の上限を一時的に下げて、環境変数のない実行が失敗すること（AC-08）。
  - 環境変数を `2` にした実行が、値の確かめで失敗すること（AC-09）。
  - 期限を一時的に小さくして、`YT2COLUMN_TEST_TIMING=1` を設定した `-race` 付きの実行が通ること。さらに条件から `copiedParseChecksDeadline` を外すと、同じ実行が失敗すること（AC-08。設計書 §7 の AC-08 の行）。

#### ステップ 3-2：期限の判定の条件を述べるコメントと文書を直す

設計書 §3.4 の最後から 2 つ目の項と §3.8 のうち、期限の判定の条件を述べる箇所を、この PR で直す（AC-20・AC-21）。`-race` の有無と実行経路を述べる箇所は、ステップ 6-1 で直す（§1.3）。

- [x] `copied_format_norace_test.go` の `copiedParseChecksDeadline` のコメント（`:13-15`）に、期限の判定にはこの定数に加えて `YT2COLUMN_TEST_TIMING` が必要であることを書く。
- [x] `copied_format_test.go` の定数の前のコメント（`:1028-1035`）とテストのコメント（`:1050-1064`）を、期限を判定する条件（`-race` なしのビルドで、`YT2COLUMN_TEST_TIMING` が判定を求めるとき）に合わせる。
- [x] `makefile_test.go` の `TestMakeTestParseNorace` のコメント（`:40-47`）の、環境変数が線形時間のテストに時間比を求めるという記述を、パーサの期限の判定にも効くことに合わせる。テストのコードは変えない。
- [x] `Makefile` の `test-parse-norace` のコメント（`:146-156`）のうち、`YT2COLUMN_TEST_TIMING=1` が線形時間のテストだけに時間の比較を求めるという記述（`:151-152`）を、パーサの期限の判定にも効くことに合わせる。レシピは変えない。
- [x] `CLAUDE.md` の `make test-parse-norace` の行（`:229`）と `go test -tags test -v ./...` の行（`:232`）を、パーサの期限も線形時間の時間比と同じく `YT2COLUMN_TEST_TIMING` を設定した `-race` なしの実行でだけ判定し、直接の `go test` はどちらも判定しないことに合わせる（設計書 §3.8）。

#### ステップ 3-3：ADR-0038 の決定 3 の食い違いの項を外す

- [x] `docs/dev/adr/0038-deadcode-and-race-free-timing.md:71`（決定 3）の「**食い違い：**」の項を、行ごと削る。ステップ 3-1 で、この項が述べる食い違いはなくなる。
- [x] 削除は [adr.md](../../dev/conventions/adr.md)「Editorial corrections」の 2 つ目の種類（食い違いの記述の削除）である。コミットメッセージに訂正の行を書き、PR の説明に訂正の段落を書く（[requirements_process.md](../../dev/conventions/requirements_process.md)「Recording in the PR description」）。「経緯」には項を足さない。
- [x] 決定 2 の食い違いの項（`:65`）は、フェーズ 5 の後まで食い違いが残るので、このステップでは外さない（ステップ 6-2）。
- [x] PR を作る直前に、`git fetch origin main` の後で `git grep -nE 'issues/1363([^0-9]|$)' origin/main -- docs/dev/adr/` を走らせ、当たった項をそれぞれ読む。このステップで解消する食い違い（期限の判定の条件）を述べる項がほかに増えていれば、`main` を取り込んでから、その項も削る（adr.md「Discrepancy statements」）。

**フェーズ 3 の完了条件:** `make fmt`・`make test`・`make lint` が通る。

### フェーズ 5: 実行経路のフラグとガード（F-001・F-002・F-004）

**対象ファイル:** `Makefile`、`.pre-commit-config.yaml`、`internal/devguard/makefile_test.go`

#### ステップ 5-1：フラグを切り替える

次の変更を、1 つのコミットで行う（§1.2）。

- [x] `Makefile` に `LOCAL_GO_TEST_FLAGS := -tags test` を足し、その前のコメントに、手元の実行経路（`test`・`doc-guard`・`test-product`・`test-dev`・`test-race`）のフラグの正本であることを書く。
- [x] `Makefile` の次のレシピの行を変える。
  - `:96` の `$(GOTEST) -tags test -race ./...` を `$(GOTEST) $(LOCAL_GO_TEST_FLAGS) ./...` にする。
  - `:131` の `$(call run_side_tests,product,-tags test -race)` を `$(call run_side_tests,product,$(LOCAL_GO_TEST_FLAGS))` にする。
  - `:135` の `$(call run_side_tests,dev,-tags test -race)` を `$(call run_side_tests,dev,$(LOCAL_GO_TEST_FLAGS))` にする。
  - `:188` の `@out=$$( { $(GOTEST) -tags test -race $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \` を `@out=$$( { $(GOTEST) $(LOCAL_GO_TEST_FLAGS) $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \` にする。
- [x] `test-race` のターゲットを足す。レシピは `$(GOTEST) $(LOCAL_GO_TEST_FLAGS) -race ./...` の 1 行だけにする。前のコメントには、走らせるもの、手順の義務ではないこと、`make test` のキャッシュを使わないことを書く（設計書 §3.2）。`.PHONY`（`:54`）に `test-race` を加える。
- [x] `Makefile` の `-race` 付きの実行を述べるコメントを直す。`test`（`:91-94`）、`run_side_tests` の説明（`:106-121`）、`test-parse-norace`（`:146-156` のうち、「`make test` calls this from its recipe after the -race run」と、`make -j` で `-race` の実行と並行に走るという記述）、`doc-guard`（`:171-181`）である（AC-21）。
- [x] `.pre-commit-config.yaml:12` の `entry: tools/without-git-exec-path.sh go test -tags test -race ./...` を `entry: tools/without-git-exec-path.sh go test -tags test ./...` にする。フックの説明のコメント（`:4-9`）の、フラグが違うとキャッシュが分かれて `-race` の確かめがコミットから外れるという記述を、キャッシュの分断だけを述べる形に直す。ほかのフックとフィールドは変えない。
- [x] `TestPreCommitGoTestMatchesMakeTest` を設計書 §3.3 の表の 1・2 行目のとおりに変える。
  - `make -n test` の 1 つ目の `go test` の引数を `splitGoTestArgs` でフラグとパッケージに分け、フラグが `["-tags", "test"]`、パッケージが `["./..."]` に等しいことを確かめる。フラグを文字列で固定するのは、このテストだけにする。
  - フックの `entry` の期待値を、`preCommitPathWrapper`、`go test`、上で読んだ `make test` の引数をこの順につないで作る。
  - `make test-ci` の確かめと、フックのほかのフィールドの確かめは変えない。
  - テストの前のコメント（`:23-37`）の、`-race` がないとコミットからデータ競合の確かめが外れるという記述を、キャッシュの分断だけを述べる形に直す。
- [x] 壊し確認をして、コミットメッセージに書く。`make test` のフラグに `-race` を戻すか `-v` を足すとこのテストが失敗すること、フックの `entry` に `-race` を戻すと失敗することを確かめる。`doc-guard` の行だけに `-race` を戻すと `TestMakeDocGuardTargets` が、`test-dev` の行だけに `-race` を戻すと `TestProductDevMakeTargetsRunTestsplit` が失敗することも確かめる。
- [x] コミットの前に、コミットするのと同じシェルで `make test` を走らせる。この変更の後の最初の `make test` は、全パッケージを走らせ直す。

#### ステップ 5-2：`make test-race` の形を確かめるテスト

- [x] `internal/devguard/makefile_test.go` に `TestMakeTestRace` を足す（設計書 §3.3 の表の 4 行目）。
  - `goTestCalls(t, makeDryRun(t, "test-race"), "test-race")` が、ちょうど 1 つの `go test` を返すこと。
  - そのフラグが `-race` をちょうど 1 つ持ち、それを除いたものが `make test` のフラグに順序も含めて等しいこと。
  - パッケージが `["./..."]` に等しいこと。
- [x] 壊し確認をして、コミットメッセージに書く。`-race` を外す、`-race` を 2 つにする、`./...` を変える、レシピに `@$(MAKE) --no-print-directory test-parse-norace` の行を足す、のそれぞれで失敗することを確かめる（設計書 §7 の AC-06 の行）。

#### ステップ 5-3：`make test-race` の終了コードを確かめるテスト

- [x] `docGuardStub.run` を、make のターゲットを引数に取る形に変え、`TestMakeDocGuardOutput` の呼び出しを `run(t, "doc-guard")` にする。`docGuardStub` の前のコメント（`:877-880`）を、`make test-race` の終了コードのテストでも使うことに合わせる。`run` の説明のコメント（`:968-969`）、`//nolint:gosec` の理由（`:982` の「fixed target」）、`t.Fatalf` の文（`:995` の `make doc-guard`）も、ターゲットをテストが選ぶことに合わせる。
- [x] `TestMakeTestRaceExitCode` を足す。`newDocGuardStub` の偽の `go` を `PATH` の先頭に置いて `make test-race` を走らせ、偽の `go` が `0` で終わるときに make が `0` で終わり、失敗させるためのファイルがあって `1` で終わるときに make が `0` 以外で終わることを確かめる（AC-07）。`TestMakeDocGuardOutput` と同じく、2 つの場合をサブテストに分け、それぞれで `newDocGuardStub` を作る。
- [x] 壊し確認をして、コミットメッセージに書く。レシピを `-` で始めて失敗を無視させると失敗することを確かめる（設計書 §7 の AC-07 の行）。

**フェーズ 5 の完了条件:** `make fmt`・`make test`・`make lint`・`make doc-guard` が通る。

### フェーズ 6: 文書、コメント、ADR（F-008）

**対象ファイル:** `CLAUDE.md`、`internal/testsplit/lists.go`（コメントだけ）、`internal/transcript/copied_format_race_test.go`、`internal/publisher/display_render_race_test.go`、`internal/publisher/testutil/mocks_test.go`、`internal/writer/testutil/mocks_test.go`、`docs/dev/adr/0038-deadcode-and-race-free-timing.md`、`docs/dev/adr/0016-document-test-policy.md`

#### ステップ 6-1：`CLAUDE.md` とテストのコメント

- [x] `CLAUDE.md` の「Test Commands」を、設計書 §3.8 の 1 つ目の項のうち、ステップ 3-2 で直していない部分のとおりに書き直す（AC-20）。対象は `make test`（`:220`）、`make test-product`（`:221`。フラグを `-tags test` にする）、`make test-dev`（`:222`）、pre-commit のフックのコマンドの行（`:226`）、`make test-parse-norace`（`:229`。ステップ 3-2 の後も残る `make test` の `-race` 付きの実行への言及）、`make doc-guard`（`:230`）の行で、`make test-race` の行を足す。CI のテストのジョブが `-race` 付きであることも述べる。
- [x] `CLAUDE.md` の「Development Notes」の `:1256-1257` の `go test -tags test -race ./...` を、「Test Commands」の pre-commit のフックの行と同じコマンドにする。
- [x] `internal/transcript/copied_format_race_test.go` の最後の段落（`:31-34`）の、このファイルを走らせる実行を「`make test-race`、CI のテストのジョブ、`make test-ci`」に、`!race` のファイルを走らせる実行を「`make test` の本体と `make test-parse-norace`」に直す（設計書 §3.4）。
- [x] `internal/publisher/display_render_race_test.go:9-10` の、このファイルを走らせる実行（「the -race runs (make test and make test-ci)」）を、`make test-race`・CI のテストのジョブ・`make test-ci` に直す。
- [x] `internal/publisher/testutil/mocks_test.go:52` と `internal/writer/testutil/mocks_test.go:199` の「the race detector (make test)」を、`make test-race` と CI のテストのジョブを指す形に直す。
- [x] `internal/testsplit/lists.go` の `listedByGOOS` のフィールドのコメント（`:29-30`）と `ComputeLists` の中のコメント（`:65-66`）の、make のターゲットが `go test -race` で走るという記述を、一覧は `race` のタグ付きで作って絞り、手元のターゲットは `-race` なしで走ることに合わせる。コードは変えない（AC-21、設計書 §3.5）。
- [x] ステップ 3-2 で直した `internal/transcript` のコメントを読み返し、ステップ 5-1 の後の状態と食い違わないことを確かめる。
- [x] PR を作る直前に、`git fetch origin main` の後で、§1.4 の `git grep` を `origin/main` に走らせ直し、§1.4 の基準コミット（`32ebcb48`）の後に増えた、手元の実行経路の `-race` を述べるコメントと ADR の記述があれば、`main` を取り込んでから直す（AC-21・AC-22）。

#### ステップ 6-2：ADR-0038 の決定 2 の食い違いの項を外す

- [x] `docs/dev/adr/0038-deadcode-and-race-free-timing.md` の決定 2 の「**食い違い：**」の項（`32ebcb48` では `:65`）を、行ごと削る。決定 3 の項はステップ 3-3 で外してある。
- [x] ADR-0038 のほかの決定と「結果」が実装と一致することを読む。ずれがあれば直す（AC-22）。直したものが決定の意味を変えるときは、編集上の訂正ではなく決定の変更になるので、`runplan.md` の決定の変更の手順に従って人に尋ねる。
- [x] 削除は [adr.md](../../dev/conventions/adr.md)「Editorial corrections」の 2 つ目の種類（食い違いの記述の削除）である。コミットメッセージに訂正の行を書き、PR の説明に訂正の段落を書く（[requirements_process.md](../../dev/conventions/requirements_process.md)「Recording in the PR description」）。「経緯」には項を足さない。
- [x] PR を作る直前に、`git fetch origin main` の後で `git grep -nE 'issues/1363([^0-9]|$)' origin/main -- docs/dev/adr/` を走らせ、この食い違いを述べる項がほかに増えていないことを確かめる（adr.md「Discrepancy statements」）。増えていれば、`main` を取り込んでから、その項も削る。

#### ステップ 6-3：ADR-0016 の記述を直す

- [x] `docs/dev/adr/0016-document-test-policy.md:27` の最後の文「2 つのターゲットの `-race` の違いは、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) が定める。」は、2 つのターゲットのどちらも `-race` を付けなくなると「違い」が指すものがなくなる。そこで、2 つのターゲットが `-race` を付けるかどうかは ADR-0038 が定める、という参照の文に直す（AC-22）。`-race` を付けないという事実そのものは ADR-0016 に書かない。
- [x] これは編集上の訂正の 3 つ目の種類（古くなった参照の直し）で、ADR-0016 の決定は変えない。ステップ 6-2 と同じく記録する。

**フェーズ 6 の完了条件:** `make doc-guard`（`TestADRRecords` を含む）と `make test` が通る。

### フェーズ 7: 変更の後の確かめと計測の代わりの記録（F-007・AC-23）

**対象ファイル:** 本書

#### ステップ 7-1：`make test-race` を手元で走らせる

- [x] `make test-race` を 1 回走らせ、`race` のファイルのテストを含めて通ることを確かめる（設計書 §7 の最後の段落、AC-23）。全パッケージの `-race` 付きのビルドを含むので、バックグラウンドで走らせる。ほかの worktree のテストと重なるとメモリが足りなくなりうるので、重なったときは人に示してやり直す。
- [x] 結果（終了コードと、走らせたコミットの ID）を §7.1 の AC-23 の行に書く。

#### ステップ 7-2：変更の後の計測の代わりの記録

- [x] PR-2 のコミットが `internal/fixprguard` のテストのファイルを変えていないことを確かめる（`git fetch origin main` の後に、ステップ 7-3 と同じマージの基点から `git diff --name-only <マージの基点> HEAD -- internal/fixprguard`）。マージの基点からとるので、PR-1 の後に `main` に入ったほかのタスクの変更は含まない。変えていたときは、ここで止まって人に尋ねる（もう一度測るか、人が扱いを決める。§1.5）。
- [x] §7.5 の「変更の後」の代わりの記録（測らないこと、PR-1 の時点の値を使う理由、値に含まれないもの）が、PR-2 の実際の変更と合っていることを確かめ、違えば直す（§1.5「変更の後には測らない」）。`measure.sh` は走らせない。

#### ステップ 7-3：差分の範囲の確かめ（PR-2）

- [x] ステップ 2-4 と同じ手順で `diff_scope.sh` を走らせ、§7.3 の「PR-2」と §7.2 の実行の記録に書いてコミットする。走らせ直す条件もステップ 2-4 と同じである。

**フェーズ 7 の完了条件:** §7.5 の「変更の後」に、代わりの記録がある。§7.3 に PR-2 の出力がある。`make test`・`make lint`・`make doc-guard` が通る。

### PR-2 作成ポイント: parse deadline gate, race-free local runs, guards, and docs

**対象ステップ**: 3-1 / 3-2 / 3-3 / 5-1 / 5-2 / 5-3 / 6-1 / 6-2 / 6-3 / 7-1 / 7-2 / 7-3

**推奨タイトル**: `build(0156): 手元のテストを既定で -race なしにし、make test-race を足す`

**レビュー観点**: TestParseCopiedLargeInputs が環境変数とビルドの両方の条件でだけ期限を判定し、それ以外の確かめを残していること、そのコミットがフラグの切り替えより先にあること / 手元の 5 つの実行経路のフラグが LOCAL_GO_TEST_FLAGS から作られ、CI の 4 つのレシピと DOC_GUARD_PKGS が変わっていないこと / ガードのテストが make test のフラグだけを文字列で固定し、make test-race とフックを関係で確かめていること / CLAUDE.md と ADR-0038・ADR-0016・internal/testsplit のコメントが実装の後の状態と一致し、ADR の変更が編集上の訂正として記録されていること / §7.5 の「変更の後」が、測らない理由と PR-1 の時点の値で代えることと値に含まれないものを書き、PR-2 が internal/fixprguard のテストのファイルを変えていないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 5-1 は、互いに固定し合う Makefile・pre-commit の設定・ガードのテストを 1 つのコミットで変える孤立した高リスクのステップである。軽いモデルでは、ガードの期待値を誤った Makefile に合わせるおそれがある。ステップ 3-1 も、`TimingEnabled` のエラーを無視したり、どの実行でも期限を判定しない条件にしたりして、守りを黙って外すおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1411
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン

### 3.1 マイルストーン

| マイルストーン | 成果物 | 完了の判定 |
|---|---|---|
| M1: 変更の前の計測 | ステップ 1-1〜1-4 のコミットと記録 | §7.2 の壊し確認の記録と §7.5 の変更の前の値がある |
| M2: fixprguard | ステップ 2-1〜2-4 のコミットと記録 | §7.4 に AC-13・AC-14 の記録があり、テストのファイルを変えたときは §7.5 に PR-1 の時点の `ac17` の通過がある。`make test`・`make lint` が通る |
| M3: 前提づくり | ステップ 3-1〜3-3 のコミット | `make test`・`make lint`・`make doc-guard` が通る |
| M4: 切り替え | ステップ 5-1〜6-3 のコミット | `make test`・`make lint`・`make doc-guard` が通る |
| M5: 変更の後の確かめと計測の代わりの記録 | ステップ 7-1〜7-3 の記録 | §7 のすべての行に結果がある |

M1 は、どの変更よりも先に行う（設計書 §8）。M3 は M4 より先に入れる。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 2-3 / 2-4 | 計測と差分の範囲の一時スクリプト、変更の前の計測、fixprguard のテストのメモリの調査と削減 | high | auto |
| PR-2 | 3-1 / 3-2 / 3-3 / 5-1 / 5-2 / 5-3 / 6-1 / 6-2 / 6-3 / 7-1 / 7-2 / 7-3 | パーサの期限を、環境変数が判定を求めたときだけ判定する変更、手元の実行経路のフラグの切り替えと `make test-race`、ガード、`CLAUDE.md`・ADR、計測の代わりの記録 | standard+high-review | auto |

## 4. テスト戦略

- **単体テスト（足す・変える）:**
  - `internal/devguard`: `TestPreCommitGoTestMatchesMakeTest` を変え、`TestMakeTestRace` と `TestMakeTestRaceExitCode` を足す（フェーズ 5）。
  - `internal/transcript`: `TestParseCopiedLargeInputs` の期限の条件を変える（フェーズ 3）。
  - `internal/fixprguard`: 調査の結果で変えるテスト（フェーズ 2）。変えたテストは、変える前と同じものを検出することを壊し確認で確かめる（AC-16）。
- **呼び出しだけ変える既存のテスト:** `TestMakeDocGuardOutput`（`docGuardStub.run` にターゲットを渡す。ステップ 5-3）。
- **変えずに通る既存のテスト:** `TestMakeDocGuardTargets`、`TestDocGuardRunsDevGuards`、`TestProductDevMakeTargetsRunTestsplit`、`TestProductDevMakeTargets`、`TestMakeTestParseNorace`、`TestMakeTestRunsParseNorace`、`TestCIRunsParseNorace`、`TestNeutralizedDisplayMarkdownLinearTime`、`internal/maketestutil` の `TimingEnabled` のテスト、`cmd/testsplit` の `fakeRepo` のテスト、`lists_test.go`・`classify_test.go`・`golist_test.go`、`TestADRRecords`。
- **一時スクリプト:** `measure.sh`（AC-17・AC-18・AC-19）と `diff_scope.sh`（AC-02・AC-03・AC-05・AC-15）。テストはコミットせず、壊し確認を §7.2 に記録する。
- **結合テスト:** 恒久の結合テストは足さない。実際の `go test` の全体の実行は、`measure.sh` の計測と、ステップ 7-1 の `make test-race` で行う。
- **後方互換:** CI のターゲットのフラグと `DOC_GUARD_PKGS` は変わらない。既存のガードのテストと `diff_scope.sh` で確かめる。
- **プラットフォーム:** `make test`・`make test-race`・`make lint`・ガードのテストは、手元の macOS と CI の Linux の両方で通す（要件書 §4.4）。CI の製品側と開発側のテストのジョブが Linux で `-race` 付きのテストを走らせる。

## 5. リスク管理

| リスク | 対策 |
|---|---|
| マシンのメモリが足りず、逼迫で計測の回が無効になり続ける（計画を書いた時点では空きページが 4017 だった） | 計測の前に人に空いた状態を作ってもらう。`/chief` の自動送信が計測の間に起きないようにしてもらうことも含む（ステップ 1-3・2-2）。6 回までに有効な回が 3 回そろわなければ、スクリプトは止まり、人に判断を求める |
| PR-2 の変更とほかのタスクの変更が、どの計測の値にも入らない | 変更の後には測らず、PR-1 の時点の値で代える。値は合否を決めず、手元の実行経路の切り替えはガードのテストで確かめる。PR-2 が `internal/fixprguard` のテストのファイルを変えたときは、止まって人に尋ねる（ステップ 7-2、§1.5） |
| 変更の前の計測の後にスクリプトをレビューで直し、前後で同じスクリプトでなくなる | 直した人が、壊し確認とそれまでの計測をやり直し、記録を置き換える（§1.3「スクリプトを直したときの記録」）。スクリプトはステップ 1-3 の壊し確認で直してから計測する |
| fixprguard の削減で検出の力が落ちる | 変えたテストごとに壊し確認をし、削除は `make coverage-compare` で確かめる（ステップ 2-2） |
| 調査で、本体のコードを変えないと減らせない原因だけが見つかる | 理由を記録し、人の承認を得て別の issue にする（ステップ 2-3）。AC-17 は、テストのファイルを変えなかったときは当てはまらない |
| フラグを変えた後の最初の `make test` と pre-commit のフックが全パッケージを走らせ直し、ステップ 5-1 のコミットが遅くなる | 1 回だけの代償として受け入れる。コミットの前に同じシェルで `make test` を走らせておけば、フックはその結果を使える（ステップ 5-1） |
| PR-2 がマージされる前に作られたほかのタスクのブランチは、`main` を取り込むまで `-race` 付きで `make test` を走らせる | 受け入れる。取り込めば新しいフラグになる |
| データ競合に気付く時点が手元から PR の CI に移る | 要件書 §4.3 のとおり受け入れる。`make test-race` で手元でも走らせられる |

日程のリスクは、計測と調査にかかる時間である。全体の `-race` 付きの計測はウォームアップを含めて 4 回、`internal/fixprguard` の `-race` 付きは最大 7 回走るので、計測の 1 回の起動に 1 時間前後かかりうる。PR-1 では、壊し確認、変更の前の計測、調査、PR-1 の時点の計測を同じ空いた状態のうちに行うので、数時間かかりうる。

## 6. 実装チェックリスト

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 2-1 / 2-2 / 2-3 / 2-4）
- [x] PR-2 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 5-1 / 5-2 / 5-3 / 6-1 / 6-2 / 6-3 / 7-1 / 7-2 / 7-3）

## 7. 受け入れ基準の検証

### 7.1 検証の表

| AC | 種類 | 確かめ | 実装 |
|---|---|---|---|
| AC-01 | static | `internal/devguard/makefile_test.go::TestPreCommitGoTestMatchesMakeTest`（`make test` の 1 つ目の `go test` のフラグが `-tags test` だけで、パッケージが `./...`）、`internal/transcript/makefile_test.go::TestMakeTestRunsParseNorace`（その後に `make test-parse-norace`） | ステップ 5-1 |
| AC-02 | static・diff | static: `internal/devguard/makefile_test.go::TestPreCommitGoTestMatchesMakeTest`（フックの `entry`）。diff: `_checks/diff_scope.sh` の `precommit-scope`（§7.3） | ステップ 5-1 |
| AC-03 | static・diff | static: `internal/devguard/makefile_test.go::TestMakeDocGuardTargets`。diff: `_checks/diff_scope.sh` の `doc-guard-pkgs`（§7.3） | ステップ 5-1 |
| AC-04 | static | `internal/devguard/product_dev_targets_test.go::TestProductDevMakeTargetsRunTestsplit`（フラグと、`test-product` の後の `make test-parse-norace`） | ステップ 5-1 |
| AC-05 | static・diff | static: `TestPreCommitGoTestMatchesMakeTest`（`make test-ci`）、`TestProductDevMakeTargetsRunTestsplit`（`make test-product-ci`・`make test-dev-ci`）、`TestMakeDocGuardTargets`（`make doc-guard-ci`）。diff: `_checks/diff_scope.sh` の `ci-unchanged`（§7.3） | なし（変えないこと） |
| AC-06 | static | `internal/devguard/makefile_test.go::TestMakeTestRace` | ステップ 5-1・5-2 |
| AC-07 | test | `internal/devguard/makefile_test.go::TestMakeTestRaceExitCode` | ステップ 5-1・5-3 |
| AC-08 | test | `internal/transcript/copied_format_test.go::TestParseCopiedLargeInputs`（環境変数のない実行と `-race` 付きのビルドで期限と比べず、ほかの確かめは行う）。ステップ 3-1 の壊し確認をコミットメッセージに書く | ステップ 3-1 |
| AC-09 | test | `internal/transcript/copied_format_test.go::TestParseCopiedLargeInputs`（`TimingEnabled` の読み方）、`internal/transcript/makefile_test.go::TestMakeTestParseNorace`（`make test-parse-norace` が環境変数を設定すること）、`internal/maketestutil/make_test.go` の `TimingEnabled` のテスト（値の読み方）。ステップ 3-1 の壊し確認をコミットメッセージに書く | ステップ 3-1 |
| AC-10 | static・test | AC-01〜AC-07 の行のテスト | ステップ 5-1〜5-3 |
| AC-11 | static | `internal/devguard/makefile_test.go::TestDocGuardRunsDevGuards` | なし（今のまま） |
| AC-12 | - | 削除した（このタスクから外した。§1.5） | なし |
| AC-13 | manual | §7.4 の調査の記録を PR-1 のレビューで読む | ステップ 2-1 |
| AC-14 | manual | §7.4 の原因ごとの判断と、本体のコードの原因の記録を PR-1 のレビューで読む | ステップ 2-2・2-3 |
| AC-15 | diff | `_checks/diff_scope.sh` の `fixprguard-scope`（§7.3。各 PR） | ステップ 2-2 |
| AC-16 | test・manual | test: 変えたテストそれぞれ（ステップ 2-2 のコミット）と、削除したときの `make coverage-compare`。manual: 壊し確認と比較の出力がコミットメッセージにあることを PR-1 のレビューで読む | ステップ 2-2 |
| AC-17 | test・manual | test: `_checks/measure.sh` の `ac17`（§7.2 の記録、§7.5 の PR-1 の時点）。manual: PR-1 のレビューで、`ac17` に渡した値が §7.5 の変更の前の出力の行と一致することを読む | ステップ 2-2 |
| AC-18 | test・manual | test: `_checks/measure.sh` の `completeness`（§7.2 の記録）。manual: §7.5 の変更の前と PR-1 の時点の 4 つの組み合わせの各回の値と中央値を PR-1 のレビューで、変更の後の代わりの記録を PR-2 のレビューで読む | ステップ 1-4・2-2・7-2 |
| AC-19 | test・manual | test: `_checks/measure.sh` の `precondition`・`go-test-exit`・`package-set`・`record-format`・`pressure`（§7.2 の記録）。manual: §7.5 のコミットの ID、マシン、コマンド、キャッシュの状態、合計の値の求め方を PR-1 のレビューで、値に含まれないものの記録を PR-2 のレビューで読む | ステップ 1-4・2-2・7-2 |
| AC-20 | manual | PR-2 のレビューで `CLAUDE.md` の「Test Commands」と「Development Notes」を読む | ステップ 3-2・6-1 |
| AC-21 | manual | PR-2 のレビューで、設計書 §3.1 の表のファイルのコメントを読む | ステップ 3-2・5-1・5-3・6-1 |
| AC-22 | static・manual | static: `internal/devguard/adr_test.go::TestADRRecords`（ADR の形）。manual: PR-2 のレビューで ADR-0038 と ADR-0016 の全体を読む | ステップ 3-3・6-2・6-3 |
| AC-23 | test | `make test`・`make lint`（各 PR のグリーンゲート）、`make test-race`（ステップ 7-1。結果を下に書く）、PR-2 の CI の製品側と開発側のテストのジョブ | すべて |

AC-23 の `make test-race` の記録（ステップ 7-1 で書く）:

- 走らせたコミット: `81d39c4426c83c0d14924ba6b14cdafdbe9ab9ae`（作業ツリーに変更はない）。その後のレビューの修正（`3218815c8`）が変えたのは、`Makefile` のコメントと、`make test-race` の出力が流されることを確かめる `internal/devguard` のテストの確かめ 1 つだけなので、走らせ直していない（そのテストは通した）
- 終了コード: `0`（`race` のファイルのテストを含む全パッケージが通った。`FAIL` の行は 0 件）

### 7.2 一時スクリプトの記録

#### `_checks/measure.sh`（`_checks/measure_exec.sh` を含む）

- **スクリプト:** `docs/tasks/0156_local_test_without_race/_checks/measure.sh` と、`go test -exec` に渡すラッパー `_checks/measure_exec.sh`。変更の前と PR-1 の時点の最大常駐サイズと実時間を測る。確かめる AC は AC-17・AC-18・AC-19。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `precondition`: 各回の前と後に、ほかの `go` のビルドやテストとテストのバイナリが走っていない。
  - `go-test-exit`: `go test` とテストのバイナリが `0` で終わった。
  - `package-set`: ラッパーの記録のパッケージの集合が、期待する集合と等しい。
  - `record-format`: ラッパーと `/usr/bin/time` の記録が読める形である。
  - `pressure`: `internal/fixprguard` の `-race` 付きの組み合わせで、6 回までに有効な回が 3 回そろった。
  - `completeness`: 4 つの組み合わせそれぞれに 3 回の有効な回の値と中央値がある。
  - `ac17`: 変更の前の最大値を渡したとき、PR-1 の時点の中央値がそれを超えない。
- **予定の実行:**
  - 変更の前: ステップ 1-4。`/runplan` のエージェントが、人が空いた状態を作った後に走らせる。
  - PR-1 の時点: ステップ 2-2（テストのファイルを変えたときだけ）。同じく `/runplan` のエージェントが走らせる。
  - 変更の後: 走らせない。実行は PR-1 の時点で終わる（§1.5）。
- **テスト:** コミットしない。
- **壊しの記録:** 確かめた内容のコミットは `85f8916e4abe2f74bddd8a4daca0e99b804187aa`。壊し方は作業ツリーの変更か引数で作り、実行の後に戻した。
  - `precondition`: Go で作った眠るだけのバイナリ `zz.test` を走らせたまま、`MEASURE_COMBOS=fx-norace` で走らせた。`FAIL precondition run=0 before: <pid> zz.test;` で、終了コード `1`。
  - `precondition`（プロセスの一覧を読めないとき）: プロセスの一覧を読む `awk` に、ないファイルを読ませた（`MEASURE_COMBOS=fx-norace`）。`FAIL precondition run=0 before: cannot read the process list (awk exit 2)` で、終了コード `1`。
  - `go-test-exit`: `internal/fixprguard` に、必ず失敗するテストのファイルを一時的に置いた（`MEASURE_COMBOS=fx-norace`）。`FAIL go-test-exit run=0 fx-norace exit=1: --- FAIL: TestZZBreakage (0.00s)?` で、終了コード `1`（末尾の `?` は、制御文字に置き換えた改行である）。
  - `package-set`: `measure_exec.sh` が `internal/fixprguard` の記録を書かないようにした（`MEASURE_COMBOS=all-norace`）。`FAIL package-set run=0 all-norace missing: internal/fixprguard  surplus: ` で、終了コード `1`。
  - `record-format`: `internal/fixprguard` の回の `/usr/bin/time` から `-l` を外した（`MEASURE_COMBOS=fx-norace`）。`FAIL record-format run=0 fx-norace time file` で、終了コード `1`。
  - `pressure`: 逼迫の判定の `Swapouts` の条件を `-gt 0` から `-ge 0` に変え、どの回も逼迫と判定させた（`MEASURE_COMBOS=fx-race`）。`FAIL pressure run=7 fx-race valid=0 of 6 runs` で、終了コード `1`。標準エラーには、無効にした 6 回の行も出た。
  - `completeness`: 何も壊さず、`MEASURE_COMBOS=fx-norace` で組み合わせを絞った。`FAIL completeness run=- missing combination fx_race` で、終了コード `1`。
  - `ac17`: 変更の前の最大値として `1` を渡した（`MEASURE_COMBOS=fx-race`）。`FAIL ac17 run=4 median=1119436800 before_max=1` で、終了コード `1`。
  - 経緯: 最初の内容（`90f4385f`）での `package-set` の壊し確認は、`internal/ytdlpsource` のテストが残した補助のバイナリに後の `precondition` が当たって止まった。この誤った止まり方を直して（`69936ed1`）、すべての壊し確認をやり直した。その後、レビューの指摘でスクリプトを直した（`85f8916e`: 止まったときの出力を標準エラーに出す、プロセスの一覧を読めないときに止める、出力の制御文字を置き換える）ので、すべての壊し確認をもう一度やり直した。このやり直しでも、`pressure` と `ac17` の壊し確認は、`package-set` の壊し確認で `internal/ytdlpsource` のテストが残した補助のバイナリに `precondition` が当たって止まった。そのバイナリが終わるのを待って、この 2 つを走らせ直した。
- **実行の記録:**
  - 変更の前（ステップ 1-4）: 内容のコミット `85f8916e4abe2f74bddd8a4daca0e99b804187aa`、測ったコミット `07864a6b1760ae88a9426df6717bc6da1ffb7b90`（分岐元に直した後の `_checks/` だけを足したコミット）。終了コード `0`。出力は §7.5 の「変更の前」にある。内容 `69936ed1` での最初の計測は、この計測で置き換えた。
  - PR-1 の時点（ステップ 2-2）: 内容のコミット `85f8916e4abe2f74bddd8a4daca0e99b804187aa`、測ったコミット `0d49a9b509b62ff03067e051341516d7e2b3f7e6`（作業ツリーに変更はない）。終了コード `0`、`ac17` は通った。出力は §7.5 の「PR-1 の時点」にある。内容 `69936ed1` でのそれまでの計測は、この計測で置き換えた。

#### `_checks/diff_scope.sh`

- **スクリプト:** `docs/tasks/0156_local_test_without_race/_checks/diff_scope.sh`。マージの基点と比べるコミットの間の差分の範囲を確かめる。確かめる AC は AC-02・AC-03・AC-05・AC-15。
- **確かめ:** 各確かめは、少なくとも 1 つの壊し方で失敗することを確かめる。
  - `precommit-scope`（AC-02）
  - `doc-guard-pkgs`（AC-03）
  - `ci-unchanged`（AC-05）
  - `fixprguard-scope`（AC-15）
- **予定の実行:** 各 PR を作る前に、`/runplan` のエージェントが走らせる（ステップ 2-4・7-3）。PR を作った後に走らせ直す条件に当たったときは、マージを決める人か、その人が指示したエージェントが、マージの前に走らせる。
- **テスト:** コミットしない。
- **壊しの記録:** 確かめた内容は、PR #1409 の受け渡しのレビュー（`relay-4442870f0abccefa`）の修正のコミットに入れた `diff_scope.sh`（blob `ce0cf03e32e9017406df9746039212d29dafb0f6`）である。修正のコミットは自身の ID を書けないので、blob で示す。壊し方は、`git commit-tree` で作業ツリーに触れずに作ったコミットを、比べるコミットとして渡して作った（どれも `e5dfde977d682cb5282433b5dad47a6473309fc6` から 1 つのファイルだけを変える。マージの基点は `332a383db19460475f808734608f7261dbf39436`）。
  - `precommit-scope`: `.pre-commit-config.yaml` の `language: system` を `language: script` に変えた `a13b8222`。`precommit-scope: FAIL lines outside the go-test entry and its comment: ...` で、終了コード `1`。
  - `doc-guard-pkgs`: `DOC_GUARD_PKGS` に `./cmd/zz` を足した `eaf719a0` では `doc-guard-pkgs: FAIL DOC_GUARD_PKGS differs`。`DOC_GUARD_PKGS += ./cmd/zz` の行を足した `46b5ffdd` では `doc-guard-pkgs: FAIL DOC_GUARD_PKGS assignment not found once`。どちらも終了コード `1`。
  - `ci-unchanged`: `.github/workflows/ci.yml` にコメントの行を足した `d4df9407` では `FAIL changed under .github/workflows/: .github/workflows/ci.yml`。`test-ci` のレシピの `-count=1` を `-count=2` にした `85b5adf7`、レシピの空行の後に `echo zz` の行を足した `1e258176`、レシピの終わりに字下げしたコメントの行と `echo zz` の行を足した `99024dbb` では `FAIL recipe test-ci differs`。どれも終了コード `1`。`99024dbb` は、直す前の内容（`85f8916e`）では 4 つとも `pass` だった。
  - `fixprguard-scope`: `internal/fixprguard/changes.go` にコメントの行を足した `71c3c96b` では `FAIL` で、終了コード `1`。`internal/fixprguard/test_helpers.go` のパッケージの句の前にブロックのコメントを足した `9abcd606` では `FAIL internal/fixprguard/test_helpers.go(not test-only at 9abcd606a5cc)` で、終了コード `1`。
  - 正常な状態: `go-test` フックの `entry` の行とその前のコメントだけを変えた `b630e927` と、`e5dfde97` では、4 つとも `pass` で、終了コード `0`。
  - 経緯: 内容 `85f8916e` での壊し確認の後、受け渡しのレビューの指摘で、字下げしたコメントの行や空白だけの行の後に続くレシピの行も読むように直した。そのため、壊し確認をすべてやり直し、上の 1 つを足した。
- **実行の記録:**
  - PR-1（ステップ 2-4）: 内容は上の blob。マージの基点 `332a383db19460475f808734608f7261dbf39436` と `e5dfde977d682cb5282433b5dad47a6473309fc6` で走らせ、終了コード `0`。出力は §7.3 の「PR-1」にある。その後の修正のコミットは `diff_scope.sh` と本書だけを変え、どの確かめも見るファイルではない。内容 `85f8916e` での実行は、この実行で置き換えた。
  - PR-2（ステップ 7-3）: 同じ内容のスクリプトを、マージの基点 `ab854db6c6acec3664180355839a541508024e61` と `f596f2c960036107bd8509afc2cd07cd24180487` で走らせ、終了コード `0`。出力は §7.3 の「PR-2」にある。

### 7.3 diff スクリプトの出力

PR ごとに、マージの基点、比べたコミット、`diff_scope.sh` の出力の全体を書く。

- PR-1: マージの基点 `332a383db19460475f808734608f7261dbf39436`、比べたコミット `e5dfde977d682cb5282433b5dad47a6473309fc6`（直した後の内容で走らせた）。`bash docs/tasks/0156_local_test_without_race/_checks/diff_scope.sh 332a383db19460475f808734608f7261dbf39436 e5dfde977d682cb5282433b5dad47a6473309fc6` の出力（終了コード `0`）:

  ```text
  precommit-scope: pass
  doc-guard-pkgs: pass
  ci-unchanged: pass
  fixprguard-scope: pass
  ```
- PR-2: マージの基点 `ab854db6c6acec3664180355839a541508024e61`、比べたコミット `f596f2c960036107bd8509afc2cd07cd24180487`（最後の実装のコミット `3218815c8` の後に、コミットの記録と本書の記録だけが続く）。`bash docs/tasks/0156_local_test_without_race/_checks/diff_scope.sh ab854db6c6acec3664180355839a541508024e61 f596f2c960036107bd8509afc2cd07cd24180487` の出力は次のとおりで、終了コードは `0`。最初は `81d39c4426c83c0d14924ba6b14cdafdbe9ab9ae` で走らせたが、その後のレビューの修正が `Makefile` を変えたので、走らせ直して置き換えた。

  ```text
  precommit-scope: pass
  doc-guard-pkgs: pass
  ci-unchanged: pass
  fixprguard-scope: pass
  ```

### 7.4 fixprguard のテストのメモリの調査の記録

ステップ 2-1〜2-3 で書く。

- **測り方とコマンド:** 関数ごとに測った。測ったコミットは `69936ed1301bc22f4acff10f930476310fa0528d`（変更の前の最初の計測と同じコミット。Go のコードは、置き換えた後の変更の前の計測で測ったコミット `07864a6b` と同じである）。`go test -c -race -tags test -o <スクラッチパッド>/fx-race.test ./internal/fixprguard` で作ったバイナリを、`internal/fixprguard` のディレクトリで `/usr/bin/time -l` の下で走らせた。関数は `-test.list .` で列挙し（254。§1.4 の 255 は `grep -c '^func Test'` の数で、テスト関数ではない `TestMain` を含む）、`-test.run '^<名前>$'` で 1 つずつ走らせた。`GOGC`・`GOMEMLIMIT`・`GOMAXPROCS`・`GOFLAGS` は外した。原因の推定には、次の 4 つを使った（どれも調べた後に消した）。
  - `-test.memprofile` の `alloc_space` と `inuse_space`
  - `GODEBUG=gctrace=1` のヒープの大きさ
  - 走らせている間の常駐サイズの推移（3 秒ごとの `ps`）
  - 調べるあいだだけ置いた一時的なファイル（コミットしていない）で、15 秒ごとに書いたヒーププロファイル
- **パッケージ全体の値:** 既定の並列度で最大常駐サイズ 1452081152 バイト・実時間 134.17 秒、`-test.parallel=1` で 1518911488 バイト・149.26 秒である。テストを 1 つも走らせない実行（`-test.run '^$'`。`TestMain` のテンプレートの作成だけ）は 33325056 バイトである。
- **関数ごとの最大常駐サイズ:** 254 の関数の中央値は 47628288 バイト、最小は 33800192 バイトである。100 MB を超えたのは次の 12 の関数だけなので、それだけを大きいものから順に挙げる（バイト）。
  - `TestResponseSizeCap` 318078976
  - `TestFinishStopsWhenBuildChecksRewrite` 286097408
  - `TestPRMentionsErrors` 259194880
  - `TestChangeCaps` 201588736
  - `TestInteractionLimits` 175013888
  - `TestAppendPRRejects` 142376960
  - `TestInteractionLimitsLists` 139165696
  - `TestReviewStateLimits` 137297920
  - `TestPermissionCause` 134316032
  - `TestReviewStateUnreadable` 132562944
  - `TestReviewStateReadBounds` 122372096
  - `TestRelayPushChecks` 113049600
- **使用量の大きいテストと原因（AC-13）:**
  - **パッケージ全体が大きい原因:** どの関数も単独では 318 MB 以下だが、パッケージ全体では 1.45 GB になる。`-test.parallel=1` でも下がらないので、並列のテストの重なりは主な原因ではない。`gctrace` では、Go のヒープは最大でも約 345 MB（`-test.parallel=1` では約 296 MB）にとどまった。常駐サイズはその 5 倍前後あり、時間とともにほぼ単調に増えた（15 秒で約 650 MB、120 秒で約 1.5 GB）。`-race` の検出器のシャドウメモリ（shadow memory。検出器がメモリへのアクセスを記録するために、プログラムのメモリとは別に確保する領域）が、ヒープが使ってきたアドレスの範囲に比例して増え、返されないためと推定する。`GORACE=history_size=0` は効かなかった。`GODEBUG=madvdontneed=1` も変わらなかったが、手元の Go 1.27.1 のソースでは、この設定は darwin では読まれない（`runtime/mem_darwin.go` は常に `MADV_FREE_REUSABLE` を使う）ので、推定の確かめにはならない。ヒープの領域が足されるたびにシャドウメモリを割り当て、解放する処理がないことは、`runtime/malloc.go` の `racemapshadow` の呼び出しで確かめた。触ったシャドウメモリのページが常駐し続けるかは race の実行時ライブラリによるので、手元では確かめられない。
  - **ヒープが大きくなる原因:** 上限を確かめるテストが、本体の上限 `maxResponseBytes`（16 MiB）の大きさの応答や出力を作り、その写しを持つ。ヒープのプロファイルでは、生きたデータの大半が `strings.Repeat` と `includedOutput` で作った入力だった。上の表の上位も、ほとんどがこの種類のテストである。
  - **実時間が長い原因:** テストは `git` と `gh` の偽物などを子のプロセスとして大量に起動する（システム時間は 967 秒）。親のプロセスのメモリが大きいほど子のプロセスの起動が遅くなり、ヒープの大きさが実時間にも効くと推定する。子のプロセスの起動にかかる時間は測っていない。
- **原因ごとの判断（AC-14）:**
  - **シャドウメモリがヒープの大きさに比例して増えること:** テストのコードだけで減らせる。`TestMain` で `debug.SetGCPercent(10)` を呼び、ヒープを小さく保つ（コミット `709c7fb2f`。`testmain_test.go` だけを変えた）。ガベージコレクタが走る時期を変えるだけで、テストが確かめる内容は変わらないので、検出の力は保たれる。ガベージコレクタが走る回数は増えるが、パッケージの実時間は下がった。経過時間に上限のあるテスト（`ignored_test.go` の、100 ミリ秒のタイムアウトに対して 3 秒の上限）も、PR-1 の時点の計測と `make test` で通った。調査用のバイナリでは、`-race` 付きの最大常駐サイズが約 1.46〜1.55 GB から約 1.05 GB（`TestMain` で設定した測りは 1048461312 バイト）に、実時間が約 140 秒から約 60 秒に下がった（`GOGC` を環境変数で渡した測りと、`TestMain` で設定した測り。ともに 1〜2 回の参考の値で、AC-17 の比較は §7.5 の「PR-1 の時点」による）。`-race` なしでも約 0.4 GB から約 0.27 GB に下がった。`GOMEMLIMIT=256MiB` はほとんど効かなかった（約 1.48 GB）。
  - **上限の大きさの入力:** テストのコードだけでは減らさなかった。表の行が上限の大きさの入力を持ち続けないように、サブテストの中で作る形に変えて測ったが、約 1.50 GB で差が見えなかったので採らなかった。この測りは `debug.SetGCPercent(10)` を入れる前のもので、入れた後には測り直していない。入力を小さくするには、本体の上限 `maxResponseBytes`（16 MiB）をテストから変えられるようにする必要がある。これは本体のコードの変更である（下の項）。上限そのものを確かめるテストなので、入力を小さくするためにテストを削除したり弱めたりはしない。
  - **子のプロセスの起動が遅いこと:** 上の `debug.SetGCPercent(10)` で親のプロセスのヒープが小さくなり、パッケージの実時間も下がった。実時間が下がったのは測った事実だが、子のプロセスの起動が速くなったためかは測っていない。これ以上は、テストの構造（偽物の `git`・`gh` を子のプロセスとして起動すること）を変える必要があり、検出の力を保ったまま減らす方法は見つからなかったので、減らさなかった。
- **本体のコードを変えないと減らせない原因と issue:** 上限の大きさの入力である。小さくするには、本体の上限 `maxResponseBytes` をテストから変えられるようにする必要がある。本体のコードを変える価値があるかの判断は 0156 の範囲の外にあるので、人の承認を得て #1408 にした（AC-14）。
- **値の注意:** 最大常駐サイズは、テストのバイナリとそれが待った子孫のプロセスのうち最大のプロセスの値であり、子のプロセスの値でありうる（設計書 §3.6）。

### 7.5 計測の記録

ステップ 1-4（変更の前）と 2-2（PR-1 の時点）で、`measure.sh` の出力を写す。ステップ 7-2（変更の後）では測らず、代わりの記録を書く。出力はコードブロックに置く。

- **変更の前:** 2026-12-13 に測った。
  - 分岐元のコミット（`git merge-base origin/main HEAD`）: `332a383db19460475f808734608f7261dbf39436`
  - 測ったコミット: `07864a6b1760ae88a9426df6717bc6da1ffb7b90`（分岐元に、直した後の `_checks/` だけを足したコミット）
  - 2 つの差（`git diff --name-only 332a383d 07864a6b` の出力）は `_checks/` の中だけである:

    ```text
    docs/tasks/0156_local_test_without_race/_checks/diff_scope.sh
    docs/tasks/0156_local_test_without_race/_checks/measure.sh
    docs/tasks/0156_local_test_without_race/_checks/measure_exec.sh
    ```

  - コマンド: 引数なしの `bash docs/tasks/0156_local_test_without_race/_checks/measure.sh`。終了コード `0`。
  - 測った状態: 人が、ほかの worktree のテスト、エージェントのセッションの重い処理、メモリを多く使うアプリを止めた後である。無効にした回はない。値の単位は、最大常駐サイズと `footprint` がバイト、実時間が秒である。
  - 経緯: スクリプトを直したので（§7.2）、内容 `69936ed1` で測った最初の計測を、この計測で置き換えた。
  - 出力:

    ```text
    commit: 07864a6b1760ae88a9426df6717bc6da1ffb7b90
    machine: macOS 27.2.1, 12 cores, 19327352832 bytes
    go: go version go1.27.1 darwin/arm64
    cache: build cache warmed by one discarded run per combination; -count=1 (no test result cache)
    env: GOGC GOMEMLIMIT GOMAXPROCS GOFLAGS unset
    note: maximum resident set size is the largest of the binary and the descendants it waited for, so it may be a child process's value
    note: the idle checks look only before and after each run, and ignore test binaries under this run's own temporary directory (helpers its own tests leave behind)

    [fx-race] /usr/bin/time -l <go test -c -tags test -race ./internal/fixprguard> (in internal/fixprguard)
      warmup: discarded
      run 1: maxrss=1752530944 real=136.96 footprint=1740769416 compressions+=0 swapouts+=0
      run 2: maxrss=1748877312 real=127.09 footprint=1721403552 compressions+=0 swapouts+=0
      run 3: maxrss=1559822336 real=151.59 footprint=1547946000 compressions+=0 swapouts+=0
      median: maxrss=1748877312 real=136.96 footprint=1721403552
    ac17-input: fx-race max maxrss=1752530944

    [fx-norace] /usr/bin/time -l <go test -c -tags test  ./internal/fixprguard> (in internal/fixprguard)
      warmup: discarded
      run 1: maxrss=384450560 real=55.25 footprint=373998480 compressions+=0 swapouts+=0
      run 2: maxrss=424411136 real=62.65 footprint=414303144 compressions+=0 swapouts+=0
      run 3: maxrss=407076864 real=53.70 footprint=397427576 compressions+=0 swapouts+=0
      median: maxrss=407076864 real=55.25 footprint=397427576

    [all-race] /usr/bin/time -l go test -count=1 -exec <measure_exec.sh> -tags test -race ./...
      warmup: discarded
      run 1: binaries=80 max_binary_maxrss=1929396224 sum_upper_bound=5818351616 real=278.53 compressions+=0 swapouts+=0
      run 2: binaries=80 max_binary_maxrss=2105933824 sum_upper_bound=6028099584 real=253.57 compressions+=0 swapouts+=0
      run 3: binaries=80 max_binary_maxrss=2118107136 sum_upper_bound=5949800448 real=260.01 compressions+=0 swapouts+=0
      median: max_binary_maxrss=2105933824 sum_upper_bound=5949800448 real=260.01
      note: sum_upper_bound is an upper bound of the per-binary values; time precision: /bin/date +%s.%N, widened by 1 microsecond

    [all-norace] /usr/bin/time -l go test -count=1 -exec <measure_exec.sh> -tags test  ./...
      warmup: discarded
      run 1: binaries=80 max_binary_maxrss=433143808 sum_upper_bound=1904377856 real=113.70 compressions+=0 swapouts+=0
      run 2: binaries=80 max_binary_maxrss=436174848 sum_upper_bound=1897709568 real=109.08 compressions+=0 swapouts+=0
      run 3: binaries=80 max_binary_maxrss=435126272 sum_upper_bound=1932279808 real=106.91 compressions+=0 swapouts+=0
      median: max_binary_maxrss=435126272 sum_upper_bound=1904377856 real=109.08
      note: sum_upper_bound is an upper bound of the per-binary values; time precision: /bin/date +%s.%N, widened by 1 microsecond
    ```
- **PR-1 の時点:** 2026-12-13 に測った。
  - 測ったコミット: `0d49a9b509b62ff03067e051341516d7e2b3f7e6`（`TestMain` で `debug.SetGCPercent(10)` を呼ぶ変更と、スクリプトの直しの後）。作業ツリーに変更はない。
  - コマンド: `bash docs/tasks/0156_local_test_without_race/_checks/measure.sh 1752530944`（引数は「変更の前」の `ac17-input` の行の値）。終了コード `0`。
  - `ac17` の結果: 通った（中央値 1033846784 バイト、変更の前の最大値 1752530944 バイト）。
  - 測った状態: 「変更の前」に続けて、同じ状態で測った。`internal/fixprguard` の組み合わせで無効にした回はない。`all-race` の 1 回目に逼迫の印（`(pressure)`）が付いたが、判定は `internal/fixprguard` の `-race` 付きの組み合わせだけで行う（設計書 §3.7）。
  - 経緯: スクリプトを直したので（§7.2）、`709c7fb2` で測ったそれまでの計測を、この計測で置き換えた。
  - 出力:

    ```text
    commit: 0d49a9b509b62ff03067e051341516d7e2b3f7e6
    machine: macOS 27.2.1, 12 cores, 19327352832 bytes
    go: go version go1.27.1 darwin/arm64
    cache: build cache warmed by one discarded run per combination; -count=1 (no test result cache)
    env: GOGC GOMEMLIMIT GOMAXPROCS GOFLAGS unset
    note: maximum resident set size is the largest of the binary and the descendants it waited for, so it may be a child process's value
    note: the idle checks look only before and after each run, and ignore test binaries under this run's own temporary directory (helpers its own tests leave behind)

    [fx-race] /usr/bin/time -l <go test -c -tags test -race ./internal/fixprguard> (in internal/fixprguard)
      warmup: discarded
      run 1: maxrss=1150320640 real=64.89 footprint=1138001648 compressions+=0 swapouts+=0
      run 2: maxrss=1018265600 real=69.59 footprint=1006077536 compressions+=0 swapouts+=0
      run 3: maxrss=1033846784 real=62.07 footprint=1020708520 compressions+=0 swapouts+=0
      median: maxrss=1033846784 real=64.89 footprint=1020708520
    ac17-input: fx-race max maxrss=1150320640
    ac17: pass median=1033846784 before_max=1752530944

    [fx-norace] /usr/bin/time -l <go test -c -tags test  ./internal/fixprguard> (in internal/fixprguard)
      warmup: discarded
      run 1: maxrss=298729472 real=31.47 footprint=288441160 compressions+=0 swapouts+=0
      run 2: maxrss=258097152 real=31.36 footprint=238142256 compressions+=0 swapouts+=0
      run 3: maxrss=249626624 real=28.55 footprint=242238256 compressions+=0 swapouts+=0
      median: maxrss=258097152 real=31.36 footprint=242238256

    [all-race] /usr/bin/time -l go test -count=1 -exec <measure_exec.sh> -tags test -race ./...
      warmup: discarded
      run 1: binaries=80 max_binary_maxrss=1915518976 sum_upper_bound=5235130368 real=185.29 compressions+=9211 swapouts+=0 (pressure)
      run 2: binaries=80 max_binary_maxrss=2304917504 sum_upper_bound=5610930176 real=185.34 compressions+=0 swapouts+=0
      run 3: binaries=80 max_binary_maxrss=2540453888 sum_upper_bound=6073188352 real=175.80 compressions+=0 swapouts+=0
      median: max_binary_maxrss=2304917504 sum_upper_bound=5610930176 real=185.29
      note: sum_upper_bound is an upper bound of the per-binary values; time precision: /bin/date +%s.%N, widened by 1 microsecond

    [all-norace] /usr/bin/time -l go test -count=1 -exec <measure_exec.sh> -tags test  ./...
      warmup: discarded
      run 1: binaries=80 max_binary_maxrss=481361920 sum_upper_bound=1818935296 real=101.24 compressions+=0 swapouts+=0
      run 2: binaries=80 max_binary_maxrss=414842880 sum_upper_bound=1765785600 real=101.41 compressions+=0 swapouts+=0
      run 3: binaries=80 max_binary_maxrss=471580672 sum_upper_bound=1851719680 real=101.94 compressions+=0 swapouts+=0
      median: max_binary_maxrss=471580672 sum_upper_bound=1818935296 real=101.41
      note: sum_upper_bound is an upper bound of the per-binary values; time precision: /bin/date +%s.%N, widened by 1 microsecond
    ```
- **変更の後:** 測らない。代わりに PR-1 の時点の値を使う（§1.5「変更の後には測らない」）。
  - 代わりになる理由: PR-1 の時点の計測は、全体の `-race` 付き（`all-race`）と `-race` なし（`all-norace`）を、同じコミット（`0d49a9b509b62ff03067e051341516d7e2b3f7e6`）・同じマシン・同じ状態で測った。2 つの差が、手元の実行経路を `-race` なしにする効果を表す。中央値で、最大のバイナリの最大常駐サイズは 2304917504 バイト（約 2.3 GB）と 471580672 バイト（約 0.47 GB）、並行に走るバイナリの合計の上限は 5610930176 バイト（約 5.6 GB）と 1818935296 バイト（約 1.8 GB）、実時間は 185.29 秒と 101.41 秒である。合計の上限は参考の値で、2 つの上限の差は減った量として扱わない（下の「合計の値の求め方」）。
  - 値に含まれないもの: PR-2 のコミット（パーサのテストの変更など）と、PR-1 の後に入ったほかのタスクの変更。どの値も合否を決めないので、受け入れる。
  - 手元の実行経路が `-race` なしで走ることは、計測でなく F-004 のガードのテスト（AC-10）で、AC-01〜AC-07 の関係として確かめる。
  - AC-17 は、PR-1 の時点の比較で通った。PR-2 が `internal/fixprguard` のテストのファイルを変えていないことは、ステップ 7-2 で確かめた: `git diff --name-only ab854db6c6acec3664180355839a541508024e61 81d39c4426c83c0d14924ba6b14cdafdbe9ab9ae -- internal/fixprguard` の出力は空である（`git fetch origin main` の後、`origin/main` は PR-1 のマージのまま動いていない）。この記録は PR-2 の実際の変更（パーサのテスト、`Makefile`、pre-commit、`internal/devguard`、文書とコメント）と合っている。
- **合計の値の求め方:** 全体の実行の「並行に走るテストのバイナリの常駐サイズの合計の最大値」は、ラッパーが記録したバイナリごとの区間と最大常駐サイズから求めた上限である（設計書 §6.2 の 5）。変更の前後の上限の差は、減った量として扱わない（設計書 §1「全体の実行での常駐サイズの合計の最大値の測り方」）。

## 8. 成功基準

- **機能:** 要件書の AC-01〜AC-23 が、§7.1 の確かめで満たされる。
- **品質:** 各 PR で `make fmt`・`make test`・`make lint` が通る。PR-2 は `make doc-guard` も通り、`make test-race` が手元で通り、CI の製品側と開発側のテストのジョブ（`-race` 付き）が通る。
- **セキュリティ:** N/A（要件書 §4.2、設計書 §5）。`internal/fixprguard` の変更がテストのコードに限られることは `diff_scope.sh` の `fixprguard-scope` で確かめる。
- **文書:** `CLAUDE.md`・ADR-0038・ADR-0016 が実装の後の状態と一致する。
- **計測:** §7.5 に変更の前と PR-1 の時点の 4 つの組み合わせの値と AC-17 の結果があり、変更の後に代わりの記録がある。

## 9. 次のステップ

- PR-2 のマージの後、利用者は手元の worktree で `main` を取り込むと、`make test` と pre-commit のフックが `-race` なしになる。
- PR-2 の後も手元のテストでメモリが足りないときは、マシン全体でテストの実行を 1 本ずつにするロックを別の issue で検討する（要件書 §2.3、設計書 §9）。その際は §7.5 の記録を比べる基準に使う。
- PR-2 は本タスクの最後の PR なので、マージの後に `/runpr` が issue #1363 を閉じるかを尋ねる。

## 変更履歴

- 2026-12-09 承認（isseis、#1372）
- 2026-12-13 セッション中の再承認：計測のスクリプトの前提の確かめで、スクリプト自身の一時ディレクトリのテストのバイナリを数えない（isseis、#1409）
- 2026-12-13 セッション中の再承認：計測のスクリプトは、その時点のスワップの使用量と圧縮されたページの数を記録しない（isseis、#1409）
- 2026-12-13 セッション中の再承認：パッケージの一覧の比較（フェーズ 4）を外し、変更の後の計測をやめて PR-1 の時点の値で代え、PR-2 と PR-3 をまとめる。受け渡しのレビューの、計測のスクリプトの 2 つの指摘は直さない（isseis、#1409）
