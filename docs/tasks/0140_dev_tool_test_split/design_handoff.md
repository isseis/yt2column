# 設計への引き継ぎ（0140）

`01_requirements.md` を書く中で出た、設計で決める事項である。`02_architecture.md` は、各項目について採った方法か、当たらない理由を記録する。

## H-01: 各テストの行き先と、各テストが読むファイルの棚卸し

**懸念:** AC-23 から AC-26 を満たすには、`cmd/yt2column` の各テストのファイルを、残す（CLI と製品の文書）、開発側の文書ガードのパッケージへ移す（`doc-guard` で走る）、開発側のスクリプトのテストのパッケージへ移す（`doc-guard` の外で走る）のどれかに決める必要がある。境目にあるファイルとして、`makefile_test.go`（製品のターゲットと `coverage-compare` と pre-commit が同居する）、`readme_sync_test.go`（`make readme-sync-check` が `./cmd/yt2column` を名指す）、`git_env_test.go`、`docpaths_test.go`、`fixture_snapshot_test.go`（スクリプトのテストの git のフィクスチャ）、`test_helpers_bash.go`・`test_helpers_gitfixture.go`（補助）がある。AC-25 の後半は `cmd/yt2column` に限らず、`doc-guard` が走らせないモジュールのすべてのパッケージにかかる。例えば `internal/ciskip` のテストは `extension/scripts/has-extension-changes.sh` を走らせる（`internal/ciskip/test_helpers.go:148-157`）。 スクリプトのテストのファイルには、`doc-guard` に残す呼び出しの箇所のガード（`TestReviewRecordsCallSite` など 3 件）が同居するので、ファイルを分ける必要もある。`cmd/yt2column` の外にも、AC-25 を満たさない既存のテストがある。`internal/config` の `TestEnvAccessConfined` は開発側の Go のファイルも読み、`internal/coveragecompare` の `TestExtTestGlobMatchesPackageJSON` は `extension/package.json` を読む。
**理由:** 文書ガードとスクリプトのテストを同じパッケージに置くと、`doc-guard` がスクリプトのテストも走らせ、AC-25 の前半を満たさない。`doc-guard` の外のテストが R6 のファイル（`docs/` や `AGENTS.md` など）を読むと、その変更で走らなくなる。読むファイルには、テストが起こす子のプロセス（`bash`・`git`・`make`）が読むものと、計算したパスも入るので、機械的に確かめきれない。
**案:** テストのファイルごとに、行き先と、パッケージのディレクトリの外で読むリポジトリのファイルを表にし、PR のレビューで読む（`manual`）。表はモジュールの全体を対象にする。フィクスチャの一時リポジトリの中のパス（`docs/tasks/0001_markers/...` など）は読むファイルに数えない。
**関連:** AC-23・AC-24・AC-25・AC-26・AC-35

## H-02: 分類を実装する場所と、製品側と開発側の起点の一覧の置き場所

**懸念:** 分類の規則（F-001 の表）を、`extension/scripts/` と同じシェルのスクリプトで書くか、`internal/ciskip` などの Go で書くかを決める。製品側と開発側のパッケージと各ジョブのテストのビルドの依存を `go list` でどう求めるか（`-deps`・`-test`・`-tags test`、製品側の `GOOS=js GOARCH=wasm` の構成）も決める。R1 の「分類を実装するファイル」の具体的な一覧はここで決まる。
**理由:** 同じ一覧を、CI の分類、CI 用と手元用の make のターゲット（AC-31・AC-32）、`internal/ciskip` の非コードの規則（AC-19・AC-20）が使う。表の規則の順序（`.claude/` と R4 を `*.md` の非コードより先に当てる）も守る必要がある。
**案:** 起点の一覧を 1 か所に置き、`cmd/` の下のどのコマンドもどちらかの起点にあることをテストで確かめる。AC-13 は `go list -tags test ./...` と 2 つのジョブの一覧の和を比べるテストで確かめる。
**関連:** AC-01〜AC-10・AC-13・AC-19・AC-20・AC-31・AC-32

## H-03: ジョブの名前と、名前に依存する場所

**懸念:** `Test` ジョブを 2 つに分けると、ジョブの名前に依存する場所がずれる。`internal/ciskip` の親コミットのジョブの一覧（`internal/ciskip/github.go:33-46`）、`internal/ciskip/workflow_pin_test.go` の固定、GitHub の必須のステータスチェックやルールセットの設定（リポジトリの外の設定）がある。
**理由:** 必須のステータスチェックが古い名前の `Test` を求めたままだと、そのチェックが報告されず、PR をマージできなくなる。
**案:** 設定を読んで、名前に依存する場所を棚卸しする（設定の読み取りはネットワークの操作なので、人の承認を得る）。名前を変えるなら、設定を変える手順と時期を計画に書く。
**関連:** AC-11・AC-12・AC-21

## H-04: タスク 0137・0139 と #1208 との順序

**懸念:** タスク 0139（issue #1238）は `doc-guard` の対象のパッケージの一覧を `Makefile` の `DOC_GUARD_PKGS` に移し、`internal/ciskip/workflow_pin_test.go` の `TestWorkflowDocGuardDisablesCache` と [ADR-0016](../../dev/adr/0016-document-test-policy.md)・[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を変える。#1208 は `review_records_test.go` などのスクリプトのテストを変える。 承認済みのタスク 0137 は、判定のスクリプトを Go の判定のツールへ移し、スクリプトのテストを改める。
**理由:** 同じファイルを並行して変えると、取り込みで大きく競合する。
**案:** 実装は 0137 の後に始め（`01_requirements.md` §5）、そのときのテストに「スクリプトのテスト」（§6）を当てはめる。設計の時点で 0139 がマージ済みかを確かめ、その一覧を直す前提で書く。#1208 との順序は計画で決める。テストの移動を複数のコミットに分けるときは、AC-28 をコミットごとに満たす。
**関連:** AC-28・AC-34・AC-38

## H-05: `make test-ci` の扱いと、カバレッジのプロファイル

**懸念:** CI が製品側と開発側それぞれのターゲットを呼ぶと、`make test-ci` を使う場所がなくなりうる。`TestPreCommitGoTestMatchesMakeTest` は `make test-ci` のフラグを固定している（`CLAUDE.md` の「Test Commands」）。`make test-ci` は `coverage.out` を書き、合計のカバレッジを出す。
**理由:** 使われないターゲットを残すと、記述と固定のテストの維持の費用だけが残る。
**案:** `make test-ci` を消すか、2 つの CI 用のターゲットを順に呼ぶものにするかを決め、カバレッジのプロファイルを製品側と開発側に分けるかも決める。
**関連:** AC-11・AC-12・AC-32（フラグを固定するテストも新しいターゲットに合わせる）

## H-06: 製品側の手元用のターゲットと `make test-parse-norace`

**懸念:** `make test` は、`-race` の実行の後に `make test-parse-norace` を走らせる。製品側の手元用のターゲットも同じにするかを決める。
**理由:** 時間の判定は `-race` なしの実行だけで行う（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。手元用のターゲットで走らせないと、時間の判定が抜ける。
**案:** 製品側の手元用のターゲットも、`make test` と同じく `make test-parse-norace` をレシピの中から呼ぶ。
**関連:** AC-11・AC-31

## H-07: 開発側のパッケージが製品のコードを取り込まないことの守り方

**懸念:** AC-24 は、移したテストのパッケージが製品側だけのパッケージに依存しないことを求める。後でテストを足すときに、製品のパッケージを取り込んでも気付けない。ディレクトリを組み替えずに製品側と開発側を分けるので（`01_requirements.md` の「要件定義の際に決めたこと（2026-11-30）」）、移したテストのパッケージに限らず、製品側と開発側の境界をどう守るかも決める。境界とは、開発側のパッケージが製品側だけのパッケージを取り込まないことと、製品側のパッケージが開発側だけのパッケージを取り込まないことである。
**理由:** 取り込むと、製品のコードを変えるたびにそのパッケージのテスト結果キャッシュが無効になり（AC-29）、依存のグラフによる分類（AC-01）では製品だけの PR でも開発側のジョブが走って、AC-16 を満たさなくなる。この境界が崩れると、依存のグラフで分けても片側だけを走らせられる PR が減り、分ける効果が薄れる。
**案:** `internal/godepstest` を使うテストか、`.golangci.yml` の `depguard` の規則で、依存を確かめる。この境界には、どちらの側も、相手の側だけのパッケージを取り込めず、共有のパッケージは取り込めるようにする `depguard` の規則を、テストのファイルも含めて置く案がある。今あるテストのビルドの、製品側と開発側をまたぐ取り込み（H-08）との兼ね合いを決める。
**関連:** AC-16・AC-24・AC-29

## H-08: 共有のパッケージとテストの補助のパッケージをどのジョブで走らせるか、製品側と開発側をまたぐテストの取り込み

**懸念:** AC-13 は、共有のパッケージとテストの補助のパッケージ（`go list -tags test ./...` が列挙し、`go list ./...` が列挙しない 17 個を含む）のテストを、少なくとも一方のジョブで走らせることを求める。どちらで走らせるかで、AC-01 の引き金が変わる。今のテストには、製品側と開発側をまたぐ取り込みがある。`internal/cachelock/cachelock_test.go` は `internal/ytdlpsource` を取り込み、`internal/llm/devfake/deps_test.go` は `internal/privatefile` を取り込む。`internal/pricing/testutil` のように、`integration` のタグのテストだけが取り込むパッケージもある。
**理由:** `internal/cachelock` のテストを開発側のジョブで走らせると、`internal/transcript` や `internal/ytdlpsource` だけの変更で開発側のジョブが走り、AC-16 を満たさない。`internal/llm/devfake` のテストが `internal/privatefile` に依存したままだと、`internal/privatefile` だけの変更で製品側のジョブが走り、AC-17 を満たさない。
**案:** 共有のパッケージとテストの補助のパッケージの割り当てを決め、AC-16 と AC-17 の例がそのとおりになるかを `go list` で確かめる。満たさない取り込みは、テストを別のパッケージへ移すか、取り込みを除く。
**関連:** AC-01・AC-13・AC-16・AC-17
