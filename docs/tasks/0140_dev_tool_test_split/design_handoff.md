# 設計への引き継ぎ（0140）

`01_requirements.md` を書く中で出た、設計で決める事項である。`02_architecture.md` は、各項目について採った方法か、当たらない理由を記録する。

## H-01: `cmd/yt2column` の各テストの行き先と、各テストが読むファイルの棚卸し

**懸念:** AC-21 から AC-24 を満たすには、`cmd/yt2column` の各テストのファイルを、残す（CLI と製品の文書）、開発の側の文書ガードのパッケージへ移す（`doc-guard` で走る）、開発の側のスクリプトのテストのパッケージへ移す（`doc-guard` の外で走る）のどれかに決める必要がある。境目にあるファイルとして、`makefile_test.go`（製品のターゲットと `coverage-compare` と pre-commit が同居する）、`readme_sync_test.go`（`make readme-sync-check` が `./cmd/yt2column` を名指す）、`git_env_test.go`、`docpaths_test.go`、`fixture_snapshot_test.go`（スクリプトのテストの git のフィクスチャ）、`test_helpers_bash.go`・`test_helpers_gitfixture.go`（補助）がある。
**理由:** 文書ガードとスクリプトのテストを同じパッケージに置くと、`doc-guard` がスクリプトのテストも走らせ、AC-23 を満たさない。スクリプトのテストが `.claude/` と AC-05 のファイルの外のファイル（例えば `docs/` や `AGENTS.md`）を読むと、その変更で走らなくなる。
**案:** テストのファイルごとに、行き先と、パッケージのディレクトリの外で読むリポジトリのファイルを表にする。読むファイルは、`os.ReadFile` などに渡すパスと、`git` や `bash` に渡すパスから集める。フィクスチャの一時リポジトリの中のパス（`docs/tasks/0001_markers/...` など）は読むファイルに数えない。
**関連:** AC-21・AC-22・AC-23・AC-24・AC-33

## H-02: 分類を実装する場所と、側の起点の一覧の置き場所

**懸念:** 分類の規則（AC-01 から AC-08）を、`extension/scripts/` と同じシェルのスクリプトで書くか、`internal/ciskip` などの Go で書くかを決める。側ごとのパッケージの一覧を `go list -deps -test` で求めるか、`-test` なしの依存に各パッケージのテストの依存を足すかも決める。製品の側の起点には `GOOS=js GOARCH=wasm` でだけビルドされるパッケージ（`internal/extjob/jsmodule` など）が入るので、列挙はその構成を含める必要がある。
**理由:** 同じ一覧を、CI の分類、CI 用と手元用の make のターゲット（AC-29・AC-30）、`internal/ciskip` の非コードの規則（AC-18）が使う。`.claude/` とパッケージのディレクトリの下の `.md` を、`*.md` の非コードの規則より先に判定する順序も要る。
**案:** 起点の一覧を 1 か所に置き、`cmd/` の下のどのコマンドもどちらかの起点にあることをテストで確かめる。AC-12 は `go list ./...` と 2 つの一覧の和を比べるテストで確かめる。
**関連:** AC-01〜AC-08・AC-12・AC-18・AC-29・AC-30

## H-03: ジョブの名前と、名前に依存する場所

**懸念:** `Test` ジョブを 2 つに分けると、ジョブの名前に依存する場所がずれる。`internal/ciskip` の親コミットのジョブの一覧（`internal/ciskip/github.go:34-45`）、`internal/ciskip/workflow_pin_test.go` の固定、GitHub の必須のステータスチェックやルールセットの設定（リポジトリの外の設定）がある。
**理由:** 必須のステータスチェックが古い名前の `Test` を求めたままだと、そのチェックが報告されず、PR をマージできなくなる。
**案:** 設定を読んで、名前に依存する場所を棚卸しする（設定の読み取りはネットワークの操作なので、人の承認を得る）。名前を変えるなら、設定を変える手順と時期を計画に書く。
**関連:** AC-10・AC-11・AC-19

## H-04: タスク 0139 と #1208 との順序

**懸念:** タスク 0139（issue #1238）は `doc-guard` の対象のパッケージの一覧を `Makefile` の `DOC_GUARD_PKGS` に移し、`internal/ciskip/workflow_pin_test.go` の `TestWorkflowDocGuardDisablesCache` と [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を変える。#1208 は `review_records_test.go` などのスクリプトのテストを変える。
**理由:** 同じファイルを並行して変えると、取り込みで大きく競合する。
**案:** 設計の時点で 0139 がマージ済みかを確かめ、その一覧を直す前提で書く。#1208 との順序は計画で決める。
**関連:** AC-32・AC-36

## H-05: `make test-ci` の扱いと、カバレッジのプロファイル

**懸念:** CI が側ごとのターゲットを呼ぶと、`make test-ci` を使う場所がなくなりうる。`TestPreCommitGoTestMatchesMakeTest` は `make test-ci` のフラグを固定している（`CLAUDE.md` の「Test Commands」）。`make test-ci` は `coverage.out` を書き、合計のカバレッジを出す。
**理由:** 使われないターゲットを残すと、記述と固定のテストの維持の費用だけが残る。
**案:** `make test-ci` を消すか、2 つの CI 用のターゲットを順に呼ぶものにするかを決め、カバレッジのプロファイルを側ごとに分けるかも決める。
**関連:** AC-10・AC-11・AC-30

## H-06: 製品の側の手元用のターゲットと `make test-parse-norace`

**懸念:** `make test` は、`-race` の実行の後に `make test-parse-norace` を走らせる。製品の側の手元用のターゲットも同じにするかを決める。
**理由:** 時間の判定は `-race` なしの実行だけで行う（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。手元用のターゲットで走らせないと、時間の判定が抜ける。
**案:** 製品の側の手元用のターゲットも、`make test` と同じく `make test-parse-norace` をレシピの中から呼ぶ。
**関連:** AC-10・AC-29

## H-07: 開発の側のパッケージが製品のコードを取り込まないことの守り方

**懸念:** AC-22 は、移したテストのパッケージが製品の側だけのパッケージに依存しないことを求める。後でテストを足すときに、製品のパッケージを取り込んでも気付けない。
**理由:** 取り込むと、製品のコードを変えるたびにそのパッケージのテスト結果キャッシュが無効になり（AC-27）、依存のグラフによる分類（AC-01）では製品だけの PR でも開発の側のジョブが走って、AC-15 を満たさなくなる。
**案:** `internal/godepstest` を使うテストか、`.golangci.yml` の `depguard` の規則で、依存を確かめる。
**関連:** AC-22・AC-27
