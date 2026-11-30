# 要件定義書：文書ガードの make のターゲット化

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `simple` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、文書ガード（文書を読む Go のガードのテスト）を走らせるコマンドを make のターゲットにし、手順書と CI が同じ対象パッケージの一覧を使うための要件を定める。

**背景:**

`origin/main`（`c33f3a53`）の時点で、文書ガードのコマンドは場面ごとに違う。

| 場面 | コマンド | 対象パッケージ | 出典 |
|---|---|---|---|
| タスク文書のコマンドの CHECKS | `go test -tags test <パッケージ>` | 3 つ（`./cmd/yt2column ./cmd/fixprguard ./internal/pipeline`） | `.claude/commands/_lib/task-pr-handoff.md:35-37` |
| シンプルプロセスから戻すコミットの前の確かめ | 同上 | 同上 | `.claude/commands/_lib/simple-process.md:437-438` |
| 自動レビュアーの一覧を変えるときの確かめ | 同上 | 同上 | `docs/dev/guides/fixprguard_guide.md:780` |
| CI の `doc-guard` ジョブ | `go test -tags test -count=1 <パッケージ>` | 7 つ（上の 3 つに `./cmd/chief ./cmd/mergepr ./cmd/numreserve ./internal/chief`） | `.github/workflows/ci.yml:290-291`。`CLAUDE.md:966-967` にも同じコマンドがある |
| 参考: `make test` の 1 つ目の行と pre-commit の `go-test` フック | `go test -tags test -race -v ./...` | 全体 | `Makefile:94-96`、`.pre-commit-config.yaml` の `go-test` フック |

この違いには、次の費用がある（issue #1238）。

- **エージェントがフラグを混ぜる。** タスク 0137 の `/mkarch` の実行中に、エージェントが手順書の 3 つのパッケージに、`CLAUDE.md` の CI 用のコマンドから取った `-count=1` を付けて実行した。`-count=1` はテスト結果キャッシュを使わないので、毎回すべてのテストを走らせ直す。
- **手順書どおりでもキャッシュを共有しない。** 手順書の形は `-race` も `-v` も付かないので、`make test` や pre-commit の `go-test` フックと、ビルドキャッシュもテスト結果キャッシュも共有しない。
- **対象パッケージがずれている。** 手元は 3 つ、CI は 7 つなので、手元で通っても CI の `doc-guard` で落ちることがある。

**計測とキャッシュの確かめの結果（`origin/main` `c33f3a53`、macOS arm64（Apple M3 Pro、12 コア）、Go 1.27.1、`PATH` の先頭の git は xcrun のスタブでない本物）:**

各コマンドを 1 回ずつ、表の順に走らせた。キャッシュが空の場合は、空の一時ディレクトリを `GOCACHE` に渡して測り、ほかの worktree と共有するキャッシュには触れていない。

| 手順 | コマンド | キャッシュ | 実時間（real） | user / sys | `(cached)` |
|---|---|---|---:|---:|---:|
| 1a | `make test` | 共有のキャッシュのまま | 174.36s | 297.17s / 435.75s | — |
| 1b | `go test -tags test -race -v <7 パッケージ>`（提案する手元の形。1a の直後） | `make test` の直後 | 3.65s | 1.52s / 3.99s | 7 / 7 |
| 1c | `go test -tags test <3 パッケージ>`（今の手順書の形。1b の直後） | `make test` とフラグが違う | 111.04s | 108.74s / 175.69s | 0 / 3 |
| 2a | `go test -tags test -race -v <7 パッケージ>`（提案する手元の形） | 空 | 69.26s | 173.98s / 211.86s | 0 / 7 |
| 2b | `go test -tags test <3 パッケージ>`（今の手順書の形） | 空 | 54.11s | 121.40s / 159.98s | 0 / 3 |
| 2c | `go test -tags test -count=1 <7 パッケージ>`（今の CI の形） | 空 | 56.91s | 137.44s / 183.28s | 0 / 7 |

- **`make test` の直後（キャッシュがある場合）:** `make test` の直後に提案する手元の形を走らせると、7 パッケージのすべてがテスト結果キャッシュを使い、3.65 秒で終わった（1b）。今の手順書の形は `make test` とフラグが違うので、1 パッケージもキャッシュを使わなかった（1c）。1c の 111.04 秒は 2b（キャッシュが空の場合、54.11 秒）より長い。直前の `make test` の後も機械に負荷が残っていたためと見られるが、確かめていない。1 回ずつの実測なので、値には揺れがある。
- **キャッシュが空の場合（文書だけのブランチで最初に走らせる場合）:** 提案する手元の形は 69.26 秒で、今の手順書の形（54.11 秒）より 15.15 秒（28%）長い（2a・2b）。パッケージごとの時間で長いのは `cmd/yt2column`（52.84 秒）と `internal/chief`（23.29 秒）で、`cmd/chief` は 3.35 秒だった（2a。パッケージは並行に走るので、和は実時間と一致しない）。
- **値の性質:** どの値も、1 回ずつ測った実測値で、保証値ではない。テスト結果キャッシュを使えるのは、先行する実行から、そのパッケージの Go のソースとテストが読むファイルが変わっておらず、同じ `PATH` で走らせた場合に限る（[0135 要件定義書](../0135_unify_test_race/01_requirements.md) §4.1）。

対応 issue: [#1238](https://github.com/isseis/yt2column/issues/1238)（関連: [#1217](https://github.com/isseis/yt2column/issues/1217)・[#1205](https://github.com/isseis/yt2column/issues/1205)・[#1213](https://github.com/isseis/yt2column/pull/1213)）

**本書の記述範囲:** 本書は、文書ガードの 2 つのターゲットの振る舞い、それを呼ぶ場所、固定するテストが確かめることとそれを置くパッケージ、文書と ADR の更新を定める。テストのファイル、文書の中で呼び出しを探す目印、ターゲットの出力を絞る方法は `02_architecture.md` で決める。

**issue #1238 で決めたこと:**

- **2 つのターゲット:** 文書ガードを make のターゲットとして定義し、対象パッケージの一覧を Makefile の 1 か所（`DOC_GUARD_PKGS`）に持つ。手元用の `doc-guard` と CI 用の `doc-guard-ci` に分ける。既存の `test` と `test-ci` と同じ分け方である。
- **手元のフラグ:** `doc-guard` は `make test` の 1 つ目の行と同じフラグ（`-tags test -race -v`）にする。直前の `make test` や pre-commit のキャッシュを使えるようにするためである。
- **CI のフラグ:** `doc-guard-ci` は `-tags test -count=1` にし、`-race` は付けない。`-count=1` は、`actions/setup-go` が戻したテスト結果キャッシュを使い回さないために #1213 が入れたものである。`-race` を付けないのは、このジョブの目的が文書の同期の確認で、データ競合は `Test` ジョブが見ているためである。文書だけの PR を含むすべての PR で走るジョブに `-race` のビルドの費用を負わせないこと（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）とも合う。
- **呼ぶ場所:** 手順書の CHECKS は `make doc-guard` に、CI の `doc-guard` ジョブは `make doc-guard-ci` にする。エージェントがフラグとパッケージを組み立てないようにするためである。
- **固定するテスト:** CI のジョブが `make doc-guard-ci` を呼び、そのレシピに `-count=1` があること、`doc-guard` のフラグが `make test` の 1 つ目の行と一致すること、手順書が `make doc-guard` を呼ぶことをテストで固定する。
- **計測:** 手元の対象が 3 パッケージから 7 パッケージになり、`-race` 付きになるので、キャッシュがある場合と空の場合の実時間を記録し、`make test` の直後にテスト結果キャッシュが使われるかを確かめる。

**要件定義の際に決めたこと（2026-11-30）:**

- **進め方:** シンプルプロセス（`simple`）をとる。変更は Makefile、`ci.yml` の 1 行、手順書の 3 か所、`CLAUDE.md`、テスト、ADR にとどまり、新しい仕組みを作らないためである。ADR-0016 の決定を変えるが、[0014 設計書](../0014_doc_guard_ci/02_architecture.md) §11 が「同じコマンドを複数の手順から呼ぶ必要が出たときに検討する」として見送った案を、その条件がそろったので採るものである。人がこの推奨のとおりに選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** シンプルプロセスの除外には当たらない。`docs/dev/security.md` の規則と前提、開発ツールの信頼の境界、外部依存のいずれも変えないためである。`fixprguard_guide.md` は、文書ガードを走らせるコマンドの書き方を変えるだけで、`fixprguard` とその境界は変えない。`ci.yml` は、すでにある `run` の行を変えるだけで、アクションを足したり上げたりしない。ADR: なし。
- **計測の時期:** 要件定義の時点で計測し、本書の §1 に記録した。[0135 要件定義書](../0135_unify_test_race/01_requirements.md)「要件定義の際に決めたこと（2026-11-29）」と同じく、数字を見てから要件を決め、実装の時の条件分岐と手戻りを避けるためである。キャッシュが空の場合の延び（28%、15.15 秒）は、キャッシュがある場合の短縮（3.65 秒）と比べて受け入れられる大きさなので、issue のフラグのとおりにする。ADR: なし（タスクの中の作業の順序）。
- **`fixprguard_guide.md` も含める:** issue が挙げていない `docs/dev/guides/fixprguard_guide.md:780` の文書ガードのコマンドも `make doc-guard` に変える。同じコマンドの複製を残すと、この issue の目的に反するためである。ADR: なし（変える範囲の選択はこのタスクの中で閉じる）。
- **手順書の呼び出しをテストで固定する:** 手順書が `make doc-guard` を呼ぶことを Go のテストで固定する。issue が求めており、`CLAUDE.md` の「Testing Strategy」が文書のテストに認める「`make` の対象」の値の照合に当たるためである。ADR: なし（確かめの手段の選択はこのタスクの中で閉じる）。
- **対象パッケージの正本と、ADR の更新:** 対象パッケージの一覧の正本を、`CLAUDE.md` の「Development Notes」と `ci.yml` から Makefile の `DOC_GUARD_PKGS` に移す。同じコマンドを手順書と CI の両方から呼ぶようになり、一覧を 1 か所に置く必要が出たためである。ADR: [ADR-0016](../../dev/adr/0016-document-test-policy.md) を更新する（`doc-guard` の対象の正本を定める既存の決定を変え、ADR-0016 が採らなかった案を採るため）。あわせて [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する（テストの実行経路ごとの `-race` の扱いを一覧する ADR に、手元の `doc-guard` が `-race` 付きで、CI の `doc-guard-ci` が `-race` なしであることを加えるため）。

- **成功したときの出力を結果の行だけにする:** `make doc-guard` は、成功したときにパッケージごとの結果の行だけを出し、失敗したときに `go test` の出力の全体を出す。`-v` を付けると、§1 の 2a の実行の出力は 11,332 行（トップレベルのテスト 731、サブテスト 3,535）で、キャッシュを使う 1b の実行も同じ 11,332 行を出し直した。エージェントが CHECKS を走らせるたびに、これが会話の文脈に入る。`-v` を外すと、テスト結果キャッシュの鍵が `make test` と変わり、キャッシュを共有できない（[0135 要件定義書](../0135_unify_test_race/01_requirements.md) §1 の実測では 0 / 65）。出力だけを絞れば、フラグを変えずに両方を満たせる。失敗したときに全体を出すのは、どのテストがなぜ落ちたかを読めるようにするためである。人がこの推奨のとおりに選んだ。ADR: なし（ターゲットの出力の形はこのタスクの中で閉じる）。
- **テストを文書ガードのパッケージに置く:** ターゲットのフラグと手順書の呼び出しを固定するテストは、`make doc-guard-ci` が走らせるパッケージに置く（AC-14）。文書だけを変える PR は CI の `Test` ジョブを走らせないことがあり（[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)）、手順書の呼び出しのずれをその PR の `doc-guard` ジョブで見つけるためである。ADR: なし（[ADR-0016](../../dev/adr/0016-document-test-policy.md) の、文書を読む guard を `doc-guard` で走らせる決定に従うだけである）。
- **issue の本文に ADR を書く:** ADR-0016 と ADR-0038 の決定の下に、#1238 を指す食い違いの文を置く。`docs/dev/conventions/adr.md`「Discrepancy statements」に従い、#1238 の本文に 2 つの ADR の名前を書き足した（人の了承を得て 2026-11-30 に行った）。ADR: なし。
- **確かめの形:** Makefile と `ci.yml` は文書ではないので、記録した差分の読み取りは使えない（`docs/dev/conventions/requirements_process.md` §4「`diff` verification」）。`ci.yml` の差分を限る基準は置かず、`run` の行は AC-05 のテストで固定する。7 パッケージの移動（AC-04）は、`_checks/` のシェルスクリプトで 1 回だけ確かめる。人がこの推奨のとおりに選んだ。ADR: なし（確かめの手段の選択はこのタスクの中で閉じる）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- 文書ガードの対象パッケージの一覧を Makefile の 1 か所に置き、手順書と CI がその一覧を make のターゲット経由で使うようにする。
- 手元の文書ガードを `make test` と同じフラグにし、直前の `make test` や pre-commit のキャッシュを使えるようにする。
- ターゲットのフラグと呼び出しをテストで固定し、片方だけの変更で食い違うのを機械的に見つけられるようにする。
- 手元の文書ガードが成功したときの出力を結果の行だけにし、エージェントの会話の文脈に入る量を今と同じ程度に保つ。

### 2.2. スコープ (In Scope)

- Makefile への `DOC_GUARD_PKGS`、`doc-guard`、`doc-guard-ci` の追加。
- `.github/workflows/ci.yml` の `doc-guard` ジョブの `run` の行の変更。
- 文書ガードを走らせるコマンドを書いた 3 か所の変更: `.claude/commands/_lib/task-pr-handoff.md` の CHECKS、`.claude/commands/_lib/simple-process.md` の戻すコミットの前の確かめ、`docs/dev/guides/fixprguard_guide.md` の自動レビュアーの一覧を変えるときの確かめ。
- `CLAUDE.md` の「Test Commands」と「Development Notes」の更新（文書ガードが読む文書の列挙への追加を含む）。
- ターゲットのフラグと、CI と手順書の呼び出しを固定するテスト。`TestWorkflowDocGuardDisablesCache`（`internal/ciskip/workflow_pin_test.go:1277-1322`）の変更を含む。
- [ADR-0016](../../dev/adr/0016-document-test-policy.md) と [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の更新（本 PR で行う）。2 つの題名は決定の変更の後も合っているので、[ADR の索引](../../dev/adr/README.md) は変えない。

### 2.3. スコープ外 (Out of Scope)

- **対象パッケージを増やすこと、減らすこと:** 一覧は今の CI の 7 パッケージのままにする。この issue は一覧の置き場所とフラグを扱い、どの guard を対象にするかは扱わない。
- **`make test` と `make test-ci` と pre-commit のフックの変更:** [#1217](https://github.com/isseis/yt2column/issues/1217) でそろえたまま変えない。
- **`runplan.md` の CHECKS（グリーンゲート）:** 文書ガードではなく `make test && make lint` なので変えない。
- **CI の `doc-guard` ジョブの `-race`:** ADR-0038 のとおり `-race` なしのまま残す。
- **文書ガードの実行時間を縮めること:** テストの並列化などは [#1207](https://github.com/isseis/yt2column/issues/1207) で別に進める。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 文書ガードの 2 つのターゲット

Makefile に、文書ガードの対象パッケージの一覧 `DOC_GUARD_PKGS` と、それを使う手元用の `doc-guard` と CI 用の `doc-guard-ci` を置く。

**Acceptance Criteria**:
- **AC-01**: `make doc-guard` は、`go test` を 1 回だけ走らせる。そのフラグは `make test` の 1 つ目の `go test` コマンドのフラグ（今は `-tags test -race -v`）と同じで、パッケージは `DOC_GUARD_PKGS` の一覧である。
- **AC-02**: `make doc-guard` の出力と終了コードは次のとおりである。
  - **成功したとき:** `go test` の出力のうち、パッケージごとの結果の行（`ok` で始まる行）だけを出し、テストごとの行（`=== RUN`、`--- PASS` など）を出さない。終了コードは 0 である。
  - **失敗したとき:** `go test` の出力の全体を出す。終了コードは 0 以外である。
- **AC-03**: `make doc-guard-ci` は、`go test` を 1 回だけ走らせる。そのフラグは `-tags test` と `-count=1` を持ち、`-race` を持たない。パッケージは `make doc-guard` と同じ `DOC_GUARD_PKGS` の一覧である。出力は `go test` の出力そのままである。
- **AC-04**: 変更前の `.github/workflows/ci.yml:291` の 7 パッケージ（`./cmd/yt2column ./cmd/fixprguard ./cmd/chief ./cmd/mergepr ./cmd/numreserve ./internal/pipeline ./internal/chief`）が、同じ順で `DOC_GUARD_PKGS` に変わらずにある。

#### F-002: CI の `doc-guard` ジョブが `make doc-guard-ci` を呼ぶ

**Acceptance Criteria**:
- **AC-05**: `.github/workflows/ci.yml` の `doc-guard` ジョブの文書ガードの手順は `make doc-guard-ci` を走らせる。そのジョブの中に `-count=1` を持たない `go test` の行はない。

#### F-003: 手順書が `make doc-guard` を呼ぶ

**Acceptance Criteria**:
- **AC-06**: 次の 3 か所は、文書ガードを走らせるコマンドとして `make doc-guard` を書いている。
  - `.claude/commands/_lib/task-pr-handoff.md` の入力 CHECKS の、タスク文書のコマンドの場合。
  - `.claude/commands/_lib/simple-process.md` の「Returning to the full process」の、戻すコミットの手順 7。
  - `docs/dev/guides/fixprguard_guide.md` の、自動レビュアーを一覧に加えるときと外すときの項目。
- **AC-07**: この 3 つのファイルの変更前からの差分は、AC-06 の 3 か所の、コマンドのコードスパンの書き換えに限られる。

#### F-004: `CLAUDE.md` の更新

**Acceptance Criteria**:
- **AC-08**: `CLAUDE.md` の「Test Commands」に `make doc-guard` と `make doc-guard-ci` の項目がある。各項目は、走らせるもの（`DOC_GUARD_PKGS` の文書ガード）、フラグの選び方（`make test` とキャッシュを共有するフラグ、または CI 用の `-count=1` で `-race` なし）、使う場面を述べる。`make doc-guard` の項目は、成功したときに結果の行だけを出すことも述べる。`go test -tags test -race -v ./...` の項目の、フラグがずれないように固定するものを述べる文は、`make doc-guard` も `make test` と同じフラグに固定されることと食い違わない。
- **AC-09**: `CLAUDE.md` の「Development Notes」の、CI の `doc-guard` ジョブの説明は、パッケージを並べずに、ジョブが `make doc-guard-ci` を走らせることと、対象が Makefile の `DOC_GUARD_PKGS` であることを述べる。同じ箇所の、文書ガードが読む文書の列挙には、本タスクで足す手順書のテストが読むもの（手順書の 3 か所の、文書ガードのコマンド）がある。

#### F-005: ターゲットと呼び出しを固定するテスト

**Acceptance Criteria**:
- **AC-10**: Go のテストは、次のどれかが成り立たないときに失敗する。
  - `make doc-guard` と `make doc-guard-ci` が、それぞれ `go test` を 1 回だけ走らせる。
  - `make doc-guard` の `go test` のフラグが、`make test` の 1 つ目の `go test` コマンドのフラグと一致する。
  - `make doc-guard-ci` の `go test` のフラグが `-tags test` と `-count=1` を持ち、`-race` を持たない。
  - 2 つのターゲットのパッケージの一覧が一致し、空でない。
- **AC-11**: Go のテストは、`make doc-guard` が AC-02 の出力と終了コードを満たさないときと、`make doc-guard-ci` が `go test` の出力をそのまま出さない形（`go test` の後にパイプやリダイレクトが続く形）のときに失敗する。テストは本物の `go test` を走らせず、成功する場合と失敗する場合の両方を確かめる。
- **AC-12**: Go のテストは、`.github/workflows/ci.yml` の `doc-guard` ジョブが `make doc-guard-ci` を走らせないときと、そのジョブに `-count=1` を持たない `go test` の行があるときに失敗する。
- **AC-13**: Go のテストは、AC-06 の 3 か所のどれかが文書ガードのコマンドとして `make doc-guard` を書いていないときと、3 か所のどれかが見つからないときに失敗する。
- **AC-14**: AC-10、AC-11、AC-13 のテストは、`make test` と `make doc-guard-ci`（CI の `doc-guard` ジョブ）が走らせるパッケージにある。AC-12 のテストは `make test` が走らせるパッケージにある。

#### F-006: ADR の更新

**Acceptance Criteria**:
- **AC-15**: [ADR-0016](../../dev/adr/0016-document-test-policy.md) の決定は、文書ガードの対象パッケージの正本を Makefile の `DOC_GUARD_PKGS` とし、手元と CI がそれぞれ `make doc-guard` と `make doc-guard-ci` で走らせることを述べる。Makefile にターゲットを置く案は採らなかった案から外れ、経緯に本タスクの項目がある。実装を終えた後、その決定の下に、#1238 を指す食い違いの文は残っていない。
- **AC-16**: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定は、手元の `make doc-guard` が `make test` と同じフラグで `-race` 付き、CI の `make doc-guard-ci` が `-race` なしであることを述べ、経緯に本タスクの項目がある。実装を終えた後、その決定の下に、#1238 を指す食い違いの文は残っていない。
- **AC-17**: すべての変更の後、`make test` と `make lint` が通る。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- `make test` の直後で、Go のソースとテストが読むファイルが変わっておらず、同じ `PATH` で走らせた場合、`make doc-guard` は対象のパッケージのテスト結果キャッシュを使える。§1 の実測では 7 パッケージのすべてがキャッシュを使い、3.65 秒で終わった。
- キャッシュが空の場合の `make doc-guard` の実時間は、§1 の実測で 69.26 秒、今の手順書の形より 28% 長い。これは受け入れる費用である。どちらの値も 1 回の実測値で、保証値ではない。

### 4.2. セキュリティ (Security)

- N/A: 外部コマンド `yt-dlp` の呼び出し、API キーの扱い、キャッシュディレクトリへの読み書き、ネットワーク送信、信頼できないテキストの埋め込みのいずれも対象外で、`docs/dev/security.md` の適用条件に当たらない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- N/A: 開発時のテストの実行の設定と、それを固定するテストの変更で、本番の実行時の可用性には関わらない。

### 4.4. 互換性 (Compatibility)

- `make doc-guard` と `make doc-guard-ci` は、macOS と Linux（CI の `ubuntu-latest`）の両方で走る。`make test` が求める `jq` と bash 4 以上の前提（`CLAUDE.md`「Development Notes」）は、文書ガードにも同じく当てはまる。

### 4.5. 保守性 (Maintainability)

- 文書ガードの対象パッケージを足すときに変える一覧は、Makefile の `DOC_GUARD_PKGS` の 1 か所である。
- 固定するテストは、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」に従い、`make` のターゲットとそのレシピの展開の結果、ワークフローの値、手順書の決まった場所のコマンドの値だけを確かめ、文の意味を確かめない。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」と `CLAUDE.md` に従う。
- `make test`、`make test-ci`、pre-commit の `go-test` フックと、それを固定する `TestPreCommitGoTestMatchesMakeTest`（`cmd/yt2column/makefile_test.go:436-473`）の契約を壊さない。
- Go のテストのコメント、識別子、文字列リテラルは英語で書く。文書の見出しなどに一致させるリテラルは、`CLAUDE.md`「Go Idioms」のガードのテストのリテラルの例外に従う。

## 6. 用語集 (Glossary)

- 用語は `docs/translation_glossary.md` に統一する。
- **文書ガード:** 文書を読み、その値や構造をコードや設定と照合する Go のテスト（documentation guard）。CI の `doc-guard` ジョブが走らせる。
- **ビルドキャッシュ・テスト結果キャッシュ:** Go のツールチェーンが `GOCACHE` に持つキャッシュ。用語集の「キャッシュ」（字幕の保存）とは別のものである。
- **実時間:** 処理に実際にかかった時間（wall-clock time）。

## 変更履歴

- 2026-11-30 承認（isseis、#1240）
