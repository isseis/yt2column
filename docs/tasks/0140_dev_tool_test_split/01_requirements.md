# 要件定義書：製品側と開発側のテストの分離

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | 決定の変更で draft に戻した：スクリプトのテストに、それが使うフィクスチャを確かめるテストを含めた<br>決定の変更で draft に戻した：AC-29 のキャッシュの確かめに、文書ガードがリンク先として読む製品側のファイルを変えたときの制限とその理由を加えた<br>決定の変更で draft に戻した：AC-29 の制限を、リンク先の大きさか更新時刻が変わったときに限り、大きさと更新時刻を保ったまま中身を変えたときはキャッシュを使うと定めた |

## 1. 概要 (Overview)

**目的:** 本書は、Go のテストを製品側と開発側に分け、CI が PR の変更が影響する方（製品側か開発側）のテストだけを走らせるための要件を定める。あわせて、開発プロセスのテストを `cmd/yt2column` から製品のコードを取り込まないパッケージへ移すことと、製品側か開発側の一方だけを走らせる make のターゲットを定める。「製品側」「開発側」などの用語は §6 で定める。

**背景:**

`origin/main`（`c33f3a53`）の時点で、Go のテストは製品と開発ツールの区別なく 1 つにまとまっている。

- **CI の変更の分類が 製品側と開発側を区別しない。** `check-changes` ジョブは、`*.md`・`docs/`・`.claude/`・`LICENSE` 以外のファイルが変わると `has-code-changes=true` にし（`.github/workflows/ci.yml:44-57`）、`Test` ジョブが `make test-ci`、つまり `go test -tags test ./...` の全体を走らせる（`.github/workflows/ci.yml:150-172`、`Makefile:100-102`）。`extension/` だけを変えた PR でも、Go の全体のテストと lint が走る。拡張のジョブだけは、記事生成モジュールが依存するパッケージのディレクトリで分けている（`.github/workflows/ci.yml:59-80`、`extension/scripts/wasm-dep-dirs.sh`、`extension/scripts/has-extension-changes.sh`）。
- **`cmd/yt2column` に開発プロセスのテストが同居する。** CLI のパッケージ `cmd/yt2column` に、`.claude/commands/_lib/` のスクリプトを走らせるテストや、手順書・ADR・タスクの記録・`.claude/settings.json`・`make deadcode` のターゲット・手元の git を確かめるテストがある。issue #1181 のコメントの計測（`5bba819a`、macOS arm64、12 コア、各 1 回）では、パッケージ全体の CPU 351 コア秒のうち、スクリプトのテストの 4 つのファイル（`review_records_test.go`・`high_review_decision_test.go`・`adr_candidates_docs_test.go`・`cross_check_state_docs_test.go`）が約 320 コア秒（91%）を占め、CLI 本体のテストは 2% 未満だった。
- **製品のコードを変えるたびに、スクリプトのテストも走り直す。** `cmd/yt2column` は製品のコードのほぼすべてに依存する（`go list -deps ./cmd/yt2column`）。そのため、製品のコードをどこか変えると、Go のテスト結果キャッシュが無効になり、スクリプトのテストも走り直す（issue #1181 のコメント）。
- **今、`.claude/` だけを変えた PR でスクリプトのテストが走るのは `doc-guard` だけである。** `.claude/` は CI の分類で非コードであり（`.github/workflows/ci.yml:49`）、`internal/ciskip` の非コードの規則も同じである（`internal/ciskip/git.go:196-201`）。スクリプトのテストが `.claude/` の変更で走るのは、`doc-guard` ジョブがすべての PR で `cmd/yt2column` を走らせているからである（`.github/workflows/ci.yml:277-291`）。
- **パッケージのディレクトリの下の `.md` は非コードになる。** 上の分類は拡張子 `.md` をどこでも非コードとするので、`internal/publisher/testdata/golden/`・`internal/chief/testdata/plans/`・`cmd/yt2column/testdata/review_records/` などの `.md` のテストデータだけを変えた PR では、そのパッケージのテストが CI で走らない（`git ls-files` で、`cmd/`・`internal/`・`prompts/` の下の `.md` は 114 個ある）。
- **コマンドの依存は疎である。** 製品のコマンドと開発ツールのコマンド（§6）の、テストを除くビルドの依存がともに含む内部パッケージは、`internal/strictjson`・`internal/cachelock`・`internal/signalrun` の 3 つだけである（`go list -deps`、2026-11-30）。テストのビルドの依存では、製品側と開発側をまたぐ取り込みがほかにもある。例えば `internal/cachelock/cachelock_test.go` は `internal/ytdlpsource` を、`internal/llm/devfake/deps_test.go` は `internal/privatefile` を取り込む。

対応 issue: [#1181](https://github.com/isseis/yt2column/issues/1181)（前提: [#1166](https://github.com/isseis/yt2column/issues/1166)・[#1167](https://github.com/isseis/yt2column/issues/1167)・[#1168](https://github.com/isseis/yt2column/issues/1168)・[#1169](https://github.com/isseis/yt2column/issues/1169)・[#1205](https://github.com/isseis/yt2column/issues/1205)・[#1207](https://github.com/isseis/yt2column/issues/1207)、いずれも完了済み。関連: [#1208](https://github.com/isseis/yt2column/issues/1208)・[#1238](https://github.com/isseis/yt2column/issues/1238)（タスク 0139））

**本書の記述範囲:** 本書は、変更の分類の規則、各ジョブが走る条件と走らせるもの、`internal/ciskip` との整合、テストの移動とその確かめ、make のターゲット、文書と ADR の更新を定める。各テストの移し先のパッケージ、共有のパッケージとテストの補助のパッケージをどのジョブで走らせるか、分類を実装する場所と方法、ジョブとターゲットの名前は `02_architecture.md` で決める。

**issue #1181 で決めたこと:**

- **同じリポジトリと同じ `go.mod` のまま論理的に分ける:** `go.mod` やリポジトリは分けない。`internal/strictjson` などを共有する費用と、`deadcode`・`coverage-compare`・`doc-guard`・プロトコル番号の管理への影響が大きいためである。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **開発プロセスのテストを `cmd/yt2column` から切り出す:** CLI 本体に関係しない開発プロセス・スクリプト・手順書のガードのテストを、専用のパッケージへ移し、`doc-guard` の対象のパッケージも合わせて直す。製品のテストと開発ツールのテストを分けるためである。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **CI の分類を 3 つに分ける:** `check-changes` で、製品の Go、開発ツールの Go、ブラウザ拡張（`extension/`）への影響を、変更したファイルと `go list -deps` に基づく依存のグラフで判定する。`extension/scripts/wasm-dep-dirs.sh` と同じ仕組みである。理由は issue に記録されていない。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **テストのジョブを製品側と開発側に分ける:** `extension/` だけの変更では Go のテストを走らせず、製品側と開発側でそれぞれ必要なテストのジョブだけを走らせる。理由は issue に記録されていない。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **フェイルセーフ:** 共有のパッケージ（`internal/strictjson` など）やビルドの設定のファイル（`go.mod`・`Makefile`・`.golangci.yml`・`.github/workflows/*` など）を変えたとき、依存の列挙に失敗したときは、製品側と開発側の両方を走らせる。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **`internal/ciskip` との整合:** `internal/ciskip` のスキップの判定と、既存のガードのテストとの整合を保つ。ADR: [ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) を更新する。
- **make のターゲット:** 全体を走らせる `make test` を残し、ローカルで製品側か開発側の一方だけを走らせるターゲットを用意する。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **完了の条件:** issue の「完了条件」の 5 項目。本書では F-001・F-002・F-004・F-007 の受け入れ基準になる。

**要件定義の際に決めたこと（2026-11-30）:**

- **進め方:** フルプロセス（`full`）をとる。変更は CI・`internal/ciskip`・Makefile・テスト・文書にまたがり、新しい分類の仕組みを作り、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) の決定を変えるためである。人がこの推奨のとおりに選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** シンプルプロセスの除外に当たる疑いがあると判断した。信頼の境界を守るガードのテスト（`fixprguard` の呼び出しの箇所と、メンションの確かめ。`cmd/yt2column/fixpr_docs_test.go`・`cmd/yt2column/review_mention_docs_test.go`）を移すので、それが走る場所と条件が変わり、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界に影響しうる。疑いがあるときは除外と判断する規則に従った。CI のジョブは今と同じアクションを同じ版で使い、外部の依存は足さない。ADR: なし。
- **スクリプトのテストは `.claude/` の変更で開発側として走らせる:** 移したスクリプトのテストを `doc-guard` に入れず、`.claude/` の下のファイル（`.md` を含む）の変更を開発側の変更として扱う。`internal/ciskip` も `.claude/` を非コードとしない。スクリプトのテストが読むのは `.claude/` の下のスクリプトと文書なので、その変更で走れば足り、製品だけの PR では約 320 コア秒のスクリプトのテストを省ける。`doc-guard` に入れる案は、ciskip を変えずに済むが、製品だけの PR でもスクリプトのテストが走り、完了の条件の 1 つ目を満たさない。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) を作り、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) を更新する（ADR-0054 の非コードの規則を変えるため）。
- **スクリプトのテストを、文書を読むガードをすべての PR で走らせる方針の例外にする:** スクリプトのテストは `.claude/` の下の文書も読む（`cmd/yt2column/review_records_test.go:82` は `local-cli-review.md` を、`cmd/yt2column/high_review_decision_test.go:711` は `high-review.md` を読む）。[ADR-0016](../../dev/adr/0016-document-test-policy.md) は「文書を読む Go の guard は、`doc-guard` の CI ジョブで、変更の種類にかかわらずすべての PR に実行する」と決めており、スクリプトのテストを `doc-guard` から外すのはその例外になる。範囲は §6 で定めるスクリプトのテストに限り、呼び出しの箇所のガードは含めない（下の「呼び出しの箇所のガードは `doc-guard` に残す」）。理由は、それらが読む文書がすべて `.claude/` の下にあり、`.claude/` を変えた PR では必ず走る（AC-02）ためである。文書ガードの定義からスクリプトのテストを外して ADR-0016 を変えない案は、定義の言い換えで例外を隠すことになる。人がこの推奨のとおりに選んだ。ADR: [ADR-0016](../../dev/adr/0016-document-test-policy.md) を更新する（既存の ADR の決定に例外を加えるため）。
- **lint は製品側と開発側のどちらかの変更で走らせる:** lint のジョブ（golangci-lint・`go vet -tags integration`・`make wasm-check`・`go mod tidy` の確かめ）は、製品側と開発側のどちらかのテストのジョブが走るときに、1 つのジョブとして全体を走らせる。`extension/` だけの変更と非コードだけの変更では走らせない。golangci-lint はモジュールの全体を 1 回で見るので、製品側と開発側に分けても条件の分岐が増えるだけである。今のまま `extension/` だけの変更でも走らせる案は、完了の条件の趣旨に合わない。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **make のターゲットは手元用と CI 用を足す:** 製品側と開発側のそれぞれに、手元で走らせるターゲットと CI のジョブが走らせるターゲットを足し、CI はそれを呼ぶ。CI はどのみち製品側と開発側それぞれのパッケージの一覧が要るので、その一覧を Makefile で手元と CI が共有する。テスト結果キャッシュがあれば手元のターゲットは要らないという見方もあるが（issue #1181 のコメント）、製品側か開発側の一方だけを手元で確かめられる利点が上回ると判断した。タスク 0139（[#1238](https://github.com/isseis/yt2column/issues/1238)）が文書ガードで採るのと同じ形である。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **パッケージのディレクトリの下のファイルは `.md` でもそのパッケージの変更とする:** 拡張子が `.md` でも、Go のパッケージのディレクトリの下にあるファイルは、そのパッケージの変更として扱う。`internal/ciskip` の非コードの規則もそろえる。パッケージのテストが読むテストデータの変更でテストが走らない、今の押し漏れを直すためである。issue はこれを求めていないが、ディレクトリで分類する仕組みでは自然に直り、ciskip の非コードの規則はどのみち `.claude/` のために変えるので、ここで合わせる。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) と [ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)。
- **ADR の扱い:** 分類の規則・フェイルセーフ・開発プロセスのテストの置き場所を新しい [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) に置く。ADR-0054 の主題は、親コミットで CI を通った後の文書だけのコミットでのスキップであり、通常の分類とは主題が違うためである。[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) は、非コードの規則と、親コミットで通過を求めるジョブの一覧を変えるので更新する。[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) は、`-race` 付きの実行経路の 1 つである CI の `Test` ジョブが製品側と開発側の 2 つのジョブになるので更新する。[ADR-0016](../../dev/adr/0016-document-test-policy.md) は、上のスクリプトのテストの例外を加えるので更新する。人がこの判断のとおりに選んだ（ADR-0016 は、最初は「変えない」と判断したが、スクリプトのテストが文書も読むことが分かったので改めた）。
- **完了の条件の「開発ツール群のテスト」から `doc-guard` を除く:** 製品だけの PR でも、`doc-guard` は `cmd/chief`・`internal/chief` などの開発ツールの文書ガードを走らせ続ける。issue が `doc-guard` を残して対象を直すとしているうえ、文書を読むガードをすべての PR に走らせる [ADR-0016](../../dev/adr/0016-document-test-policy.md) の決定も、スクリプトのテストの例外のほかは変えないからである。完了の条件は、`doc-guard` の外のジョブ（F-002）と、`doc-guard` がスクリプトのテストを走らせないこと（F-004）で確かめる。`internal/chief` の `TestMarkerReadingMatchesDecisionScript`（`internal/chief/markers_parity_test.go:43`）も `.claude/` のスクリプトを走らせるが、1 件の軽いテストで、本タスクは `cmd/yt2column` のテストだけを移すので、今のまま `doc-guard` に残す。人がこの推奨のとおりに選んだ。ADR: なし（issue の条件の読み方で、決定を変えない）。
- **移動はテストの対応と `coverage-compare` で確かめる:** 移動の前のテスト（パッケージと名前の組）が、移動の後にも同じ中身であることと、移動のコミットで `make coverage-compare` が PASS することを確かめる。移動は削除ではないが、`cmd/yt2column` からテストを除くので、`CLAUDE.md` の「Testing Strategy」の「Deleting a test is a claim that must be checked」の確かめを当てはめ、issue の完了の条件の「カバレッジが維持されている」を確かめるためである。`coverage-compare` は製品のコードのカバレッジを比べるので、製品のコードをほとんど通らないスクリプトのテストや文書ガードが移し漏れで消えても見つけられない。それはテストの対応の確かめが見つける。人がこの推奨のとおりに選んだ。ADR: なし（確かめの手段の選択はこのタスクの中で閉じる）。
- **名前を変えたファイルの両方の名前と、制御文字を含むパスをそのまま分類する:** 今の通常の分類（`.github/workflows/ci.yml:40-49`）は名前の変更を 1 つの名前で数え、制御文字を含むパスを引用符で囲んで比べる。本タスクの分類は、拡張のジョブの分類（`.github/workflows/ci.yml:59-72`）と同じく両方の名前で数え、パスをそのまま比べる。フェイルセーフの目的に合い、2 つの分類の扱いがそろうためである。人がこの推奨のとおりに選んだ。ADR: なし（分類の入力の扱いで、ADR-0057 の決定の内側にある）。
- **スクリプトのテストを振る舞いで定め、実装はタスク 0137 の後に始める:** 承認済みの [0137 要件定義書](../0137_decision_script_language/01_requirements.md) は、`review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh` を `origin/main` からビルドする Go の判定のツールへ移し、それらを走らせる `cmd/yt2column` のテストを、移したツールを確かめるものに改める。0137 が入ると、スクリプトのテストの一部はツールのテストになり、§1 の約 320 コア秒の計測は当たらなくなる。それでも、製品だけの PR でそれらを走らせない理由は変わらない。そこで、スクリプトのテストをファイルの一覧ではなく振る舞い（§6）で定め、0137 の前でも後でも要件が成り立つようにする。実装は 0137 の後に始め、そのときのテストに当てはめる。0137 を待ってから決め直す案は、要件の判断が計測の値に依らないので採らない。人がこの推奨のとおりに選んだ。0137 の設計は、起動スクリプト（`.claude/commands/_lib/decide-launcher.sh`）のテストを、`.claude/` だけを変える PR で `doc-guard` が走らせるように `cmd/yt2column` に置く（[0137 設計書](../0137_decision_script_language/02_architecture.md) §3.7 の「CI の分類」、§7.2）。このテストも `.claude/` の下のスクリプトを走らせるので、本書のスクリプトのテストに当たり、開発側のパッケージへ移る。本書はこの置き場所の決定を置き換える。0137 が置き場所で得ようとした「`.claude/` だけを変える PR で走る」ことは、R2 で開発側のジョブが走るので保たれる。ADR: なし（タスクの順序と語の定め方で、ADR-0057 の決定を変えない）。
- **呼び出しの箇所のガードは `doc-guard` に残す:** スクリプトのテストのファイルには、判定のスクリプトを `origin/main` の写しとしてだけ走らせることを確かめるガード（`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`）が同居する。これらは `.claude/commands/` と `.agents/skills/` のすべての `.md` を読む（`internal/doctestutil/protocol.go:112-131` の `CommandDocs`）。`.agents/skills/` の `SKILL.md` は R6 の非コードなので、開発側のジョブで走らせると、`SKILL.md` だけを変えた PR でガードが走らない。そこで、これらをスクリプトのテストに含めず、今のとおり `doc-guard` ですべての PR に走らせる。文書を読むだけの軽いテストである。`.agents/` も開発側にする案は、R2 を広げ、ガードを走らせる PR を減らすので採らない。人がこの推奨のとおりに選んだ。ADR: なし（ADR-0016 の決定のとおりで、例外の範囲を狭めるだけである）。
- **フィクスチャを確かめるテストをスクリプトのテストに含める（設計の際に変えた）:** `fixture_snapshot_test.go` の 2 つのテストは、スクリプトのテストが共有する git のフィクスチャを確かめるが、スクリプトは走らせないので、振る舞いの定め（§6）ではスクリプトのテストに当たらず、AC-26 で `doc-guard` に残すことになっていた。その組み立ては、スクリプトのテストと一緒に `doc-guard` の外へ移る `review_records_test.go` などにあり、残すには組み立てを補助のパッケージへ切り出す大きなリファクタリングが要る。読む文書は `.claude/` の下だけなので、R2 で開発側のジョブが走れば足りる。そこで §6 の定めに加えた。人がこの推奨のとおりに選んだ（2026-11-30、[02_architecture.md](02_architecture.md)「設計の際に決めたこと（2026-11-30）」）。ADR: [ADR-0016](../../dev/adr/0016-document-test-policy.md) を更新する（例外の範囲を広げるため）。
- **ディレクトリは組み替えず、製品側と開発側の境界は依存の規則で守る:** 開発ツールのパッケージを 1 つのディレクトリ（例えば `dev/`）の下に集め、製品側と開発側をパスで示す案は採らない。この案では、Go の `internal` の規則によって製品が開発ツールを取り込めなくなり、開発側をパスの先頭で選べる。しかし、組み替えても走るテストは変わらないので、CI の時間は減らない。共有のパッケージがあるので、製品側を決めるにはやはり依存のグラフが要る。費用は大きい。開発ツールの Go のファイル 255 個を移し、タスクの文書の外の 192 個のファイルにある 602 か所のパスの参照を直す（2026-11-30 の計測）。プロトコル番号を宣言する場所（`internal/<name>/` の直下。`CLAUDE.md` の「Protocol numbers」）は、`mergepr` のマージの確かめと `/mergemain` の取り込みが読むので、道具の契約も変わる。並行するタスクの PR は、Go のファイルの衝突で取り込みが止まる。組み替えで得たい境界の保証は、依存の規則で得る（`design_handoff.md` の H-07）。将来も組み替えを予定しないが、見直す条件を ADR に置く。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- PR の CI で、変更が影響しない方（製品側か開発側）の Go のテストを走らせないようにする。
- 判定できない変更と判定の失敗では、製品側と開発側の両方を走らせ、テストの押し漏れを生まないようにする。
- 開発プロセスのテストを製品のコードを取り込まないパッケージへ移し、製品のコードを変えてもそのテスト結果キャッシュが効くようにする。

### 2.2. スコープ (In Scope)

- `.github/workflows/ci.yml` の `check-changes` の分類と、Go のテストのジョブと lint のジョブの条件と中身。
- `internal/ciskip` の非コードの規則と、親コミットで通過を求めるジョブの一覧。`cmd/ciskip` とそのガードのテスト（`internal/ciskip/workflow_pin_test.go`）を含む。
- `cmd/yt2column` の開発プロセスのテストの移動と、`doc-guard` の対象のパッケージの更新。
- AC-16 と AC-17 を満たすための、製品側と開発側をまたぐテストの取り込みの扱い（`02_architecture.md` で、テストを別のパッケージへ移すか、どのジョブで走らせるかを決める）。
- AC-25 を満たさない既存のテストの扱い。今わかっているものは、開発側の Go のファイルも読む `internal/config` の `TestEnvAccessConfined`（`internal/config/envaccess_test.go:405`。[ADR-0024](../../dev/adr/0024-env-access-in-config.md) が名指す確かめ）と、`extension/package.json` を読む `internal/coveragecompare` の `TestExtTestGlobMatchesPackageJSON`（`internal/coveragecompare/run_test.go:870-872`）である。`02_architecture.md` で、走らせるジョブを変えるか、別のパッケージへ移す（`design_handoff.md` の H-01・H-08）。
- 製品側と開発側それぞれの手元用と CI 用の make のターゲット。
- `CLAUDE.md`・[package_reference.md](../../dev/conventions/package_reference.md) など、テストの置き場所・コマンド・ジョブを書いた文書の更新（AC-35）。
- [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の作成、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)・[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)・[ADR-0016](../../dev/adr/0016-document-test-policy.md)・[ADR の索引](../../dev/adr/README.md) の更新（本 PR で行う）。

### 2.3. スコープ外 (Out of Scope)

- **`go.mod` の分割とリポジトリの分割:** issue #1181 で対象外とした。
- **製品側と開発側をパスで示すディレクトリの組み替え:** 行わない（「要件定義の際に決めたこと」）。
- **パッケージごとの細かさで CI のテストを選ぶこと:** issue はジョブを製品側と開発側に分けるとしている。製品側と開発側のそれぞれのジョブは、走るときにそのジョブの全体を走らせる。
- **拡張のジョブが走る条件:** 今の判定のまま変えない（AC-10）。
- **`doc-guard` と `secret-scan` をすべての PR で走らせること:** 変えない（[ADR-0016](../../dev/adr/0016-document-test-policy.md)、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)）。
- **`internal/chief` の `TestMarkerReadingMatchesDecisionScript` の移動:** 移さない（「要件定義の際に決めたこと」）。
- **`make test` の振る舞い:** 全体を走らせる今のレシピのまま変えない（AC-30）。pre-commit の `go-test` フックも変えない。
- **テストそのものの高速化:** git と bash の起動の削減は [#1208](https://github.com/isseis/yt2column/issues/1208) で別に進める。
- **`make deadcode` を CI で走らせること:** [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) のとおり手元だけのままにする。
- **`.gitignore` だけの変更で拡張の node のテストが走らないこと:** `CLAUDE.md` の「Development Notes」が述べる既存の制限で、拡張のジョブの条件に属するので扱わない。
- **AC-25 の性質を、本タスクの後に恒久のテストで守ること:** 本タスクでは実装の時に 1 回確かめる。後でテストを足すときの規則は [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の「結果」に置く。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 変更したファイルの分類

`check-changes` は、PR の変更したファイルの 1 つ 1 つを、次の表の規則で分類する。1 つのファイルには、表の上から順に見て最初に当たった規則だけを当てる。各ジョブは、そのジョブに当たるファイルが 1 つでもあれば走る。用語は §6 で定める。

| 順 | 規則 | 当てる先 |
|---|---|---|
| R1 | 分類を実装するファイル（分類のスクリプトかツール、起点の一覧、`check-changes` が呼ぶスクリプト。今は `extension/scripts/wasm-dep-dirs.sh` と `extension/scripts/has-extension-changes.sh` を含む）と、ビルドの設定のファイル（`go.mod`・`go.sum`・`Makefile`・`.golangci.yml`・`.github/workflows/` の下・`.pre-commit-config.yaml`） | 製品側と開発側の両方 |
| R2 | `.claude/` の下のファイル（拡張子にかかわらない） | 開発側 |
| R3 | 変更の前はパッケージのディレクトリで、HEAD ではそうでなくなったディレクトリの下のファイル（パッケージを消した場合） | 製品側と開発側の両方 |
| R4 | HEAD の Go のパッケージのディレクトリの下のファイル（拡張子にかかわらない。`GOOS=js GOARCH=wasm` のビルドでだけビルドされるパッケージを含む） | そのパッケージを依存に含むテストのジョブ。`GOOS=js GOARCH=wasm` でだけビルドされるパッケージでは、製品側のテストのジョブ |
| R5 | R1 に当たらない `extension/` の下のファイル | 製品側と開発側のどちらでもない |
| R6 | 非コード: R1 から R5 に当たらない `*.md`、`docs/` の下のファイル（タスクの `_checks/` の Go のファイルを含む）、リポジトリの直下の `LICENSE` | 製品側と開発側のどちらでもない |
| R7 | それ以外のファイル（リポジトリの直下の `testdata/` の下の `.md` でないファイル、`tools/` の下のファイルなど） | 製品側と開発側の両方 |

**Acceptance Criteria**:
- **AC-01**: R4 のファイルは、そのファイルを含むパッケージのディレクトリのうち最も深いもの（パッケージ P）に属する。あるテストのジョブが走らせるパッケージのテストのビルド（`-tags test`、テストのファイルを含む）が P に依存するとき、そのファイルを変えた PR でそのジョブが走る。パッケージでないサブディレクトリ（`testdata/` など）の下のファイルは、それを含む最も深いパッケージに属する。ディレクトリの境界で比べる（`internal/llm/` は `internal/llmx/a.go` に当たらない）。
- **AC-02**: `.claude/` の下のファイルだけを変えた PR では、開発側のテストのジョブが走り、製品側のテストのジョブは走らない（R2）。
- **AC-03**: `internal/publisher/testdata/golden/` の下の `.md` だけを変えた PR では、製品側のテストのジョブが走る（R4）。
- **AC-04**: R6 のファイルだけを変えた PR では、製品側と開発側のどちらのテストのジョブも lint のジョブも走らない。変更したファイルが 1 つもない PR も同じである。
- **AC-05**: R1・R3・R7 のファイルを 1 つでも変えた PR では、製品側と開発側の両方のテストのジョブと lint のジョブが走る。
- **AC-06**: R5 のファイルだけを変えた PR では、製品側と開発側のどちらのテストのジョブも lint のジョブも走らない。`extension/scripts/has-extension-changes.sh` か `extension/scripts/wasm-dep-dirs.sh` を変えた PR では、R1 のとおり製品側と開発側の両方のテストのジョブが走る（`check-changes` が 2 つを呼び、`internal/ciskip` のテストが `has-extension-changes.sh` を走らせる。`internal/ciskip/test_helpers.go:148-157`）。
- **AC-07**: 依存の列挙（`go list`）が失敗したとき、ディレクトリを 1 つも返さないとき、リポジトリの外のディレクトリを返したとき、または変更したファイルの一覧を読めないときは、製品側と開発側の両方のテストのジョブと lint のジョブが走る。このとき `check-changes` ジョブは失敗せず、そのログに、両方を走らせた理由を 1 行で出す。
- **AC-08**: 名前を変えたファイルは、元の名前と新しい名前の両方で分類する。タブや改行などの制御文字を含むパスも、切らず、直さず、そのままのパスとして分類する。
- **AC-09**: 共有のパッケージのディレクトリ（例えば `internal/strictjson/`）の下のファイルを変えた PR では、製品側と開発側の両方のテストのジョブが走る。
- **AC-10**: `.github/workflows/ci.yml` の拡張のジョブの `if:` と `extension/scripts/has-extension-changes.sh` は、変更の前と差分がない。`extension/scripts/wasm-dep-dirs.sh` は、同じファイルの状態に対して変更の前と同じ出力を返す。

#### F-002: CI のテストのジョブと lint のジョブ

製品側のテストのジョブは製品側のパッケージのテストを、開発側のテストのジョブは開発側のパッケージのテストを走らせる。共有のパッケージとテストの補助のパッケージのテストは、少なくとも一方のジョブが走らせる。

**Acceptance Criteria**:
- **AC-11**: 製品側のテストのジョブは、そのパッケージの一覧のテストを `-tags test` と `-race` 付き、テスト結果キャッシュを使わず（`-count=1`）に走らせ、続けて `make test-parse-norace` と `make build` を走らせる。
- **AC-12**: 開発側のテストのジョブは、そのパッケージの一覧のテストを `-tags test` と `-race` 付き、テスト結果キャッシュを使わず（`-count=1`）に走らせる。
- **AC-13**: `go list -tags test ./...` が CI のホストで列挙するどのパッケージも、少なくとも一方のテストのジョブのパッケージの一覧にある。`GOOS=js GOARCH=wasm` のビルドでだけビルドされるパッケージ（今は `cmd/yt2column-wasm` と `internal/extjob/jsmodule`）は CI のホストでテストできないので一覧に入れない。そのディレクトリの下のファイルを変えた PR では、R4 のとおり製品側のテストのジョブと lint のジョブが走る（`internal/extjob` のテストと `make wasm-check` が、それらのビルドを確かめる）。
- **AC-14**: lint のジョブは、製品側と開発側のどちらかのテストのジョブが走る PR で走り、どちらも走らない PR では走らない。`.github/workflows/ci.yml` の lint のジョブの差分は、そのジョブが走る条件（`if:` と、それが読む `needs`）に限られる。
- **AC-15**: `extension/src/` の下のファイルだけを変えた PR では、製品側と開発側のどちらのテストのジョブも lint のジョブも走らず、拡張のジョブは走る。
- **AC-16**: 製品側だけのパッケージのディレクトリの下のファイルと R6 のファイルだけを変えた PR では、開発側のテストのジョブは走らない。例えば `internal/writer/`・`internal/transcript/`・`internal/ytdlpsource/` の下だけを変えた PR がこれに当たる。
- **AC-17**: 開発側だけのパッケージのディレクトリの下のファイル、R2 のファイル、R6 のファイルだけを変えた PR では、製品側のテストのジョブは走らない。例えば `internal/chief/`・`internal/privatefile/`・`.claude/commands/_lib/` の下だけを変えた PR がこれに当たる。
- **AC-18**: `doc-guard` ジョブと `secret-scan` ジョブは、変更の分類にかかわらず、すべての PR で走る。

#### F-003: `internal/ciskip` との整合

`internal/ciskip` は、親コミットで CI を通った PR の、文書だけの追加のコミットで重いジョブを省く（[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)）。その非コードの規則とジョブの一覧を、本タスクの分類とジョブにそろえる。

**Acceptance Criteria**:
- **AC-19**: `internal/ciskip` が非コードと判断するパスは、F-001 の表（R3 を含む）で分類したときの R6 のパスと同じである。`.claude/` の下のファイル、Go のパッケージのディレクトリの下の `.md`、PR で消したパッケージのディレクトリの下のファイルは、非コードにならない。例えば、先のコミットでパッケージの Go のファイルを消して親コミットの CI を通した後に、そのディレクトリに残った `.md` だけを変えたコミットは、スキップされない。`extension/` の下のファイルは、今のとおり `has-extension-changes.sh` が拡張のジョブを要ると判定するので、スキップしない。
- **AC-20**: `internal/ciskip` は、R3・R4・R6 を見分けるのに、`check-changes` の分類と同じパッケージのディレクトリの一覧（HEAD のパッケージのディレクトリと、PR で消したパッケージのディレクトリ）を使う。その一覧を読めないとき、または一覧が受け入れる形（§4.2）でないときは、スキップしない。その理由は、`ReasonCodeChanged` と別の、スキップしない `Reason` として記録する。
- **AC-21**: `internal/ciskip` がスキップを認めるのは、親コミットの CI で、`check-changes` が `success` であり、製品側と開発側の両方のテストのジョブ・lint のジョブ・拡張のジョブのすべてが `success` または `skipped` で終わったときだけである。どれか 1 つでもその CI の実行のジョブの一覧にないときは、スキップしない。
- **AC-22**: `internal/ciskip` のテストでないコードの差分は、非コードの規則（AC-19）、パッケージのディレクトリの一覧の入力と検証（AC-20）、親コミットのジョブの一覧（AC-21）に限られる。

#### F-004: 開発プロセスのテストの移動

`cmd/yt2column` の開発プロセスのテストを、製品のコードを取り込まない開発側のパッケージへ移す。

**Acceptance Criteria**:
- **AC-23**: 移動の後の `cmd/yt2column` には、CLI と製品のコードを動かすテストと、製品の文書を製品のコードの値と照合するテストだけが残る。スクリプトのテストと、手順書・ADR・タスクの記録・`.claude/settings.json`・`make deadcode` のターゲット・手元の git の環境を確かめるテストは、開発側のパッケージへ移る。
- **AC-24**: 移したテストのパッケージのテストのビルド（`-tags test`）は、製品側だけのパッケージに依存しない。
- **AC-25**: `doc-guard` ジョブが走らせるパッケージは、`cmd/yt2column` から移したスクリプトのテストを含まない。`doc-guard` ジョブが走らせないパッケージの Go のテストが、自分が属する製品側か開発側のパッケージのディレクトリの外で読むか走らせるリポジトリのファイルは、R1・R3・R7 のファイルに限られる。そのパッケージが開発側だけに属するときは、R2 のファイルも含む。
- **AC-26**: 変更の前に `doc-guard` ジョブが走らせていたテストのうち、`cmd/yt2column` のスクリプトのテストを除くすべてを、変更の後も `doc-guard` ジョブが走らせる。
- **AC-27**: 変更の前に `go test -tags test ./...` が走らせていたトップレベルのテストの関数（`Test` で始まる関数と `TestMain`、ビルドタグ `race` と `!race` のファイルのものを含む）の、パッケージと名前の組のそれぞれに、変更の後の同じ名前のテストの関数が 1 つずつ対応する。パッケージが変わってよいのは、`cmd/yt2column` から移すものと、AC-16・AC-17・AC-25 を満たすために設計が移すと決めたもの（§2.2）だけである。移したテストの関数の中身の差分は、パッケージの宣言、import、補助の関数と変数の名前の参照、読むファイルの相対パスの直しに限られる。
- **AC-28**: テストを移す各コミットで、その親を BASE とする `make coverage-compare` の最後の行が `coverage-compare: PASS` である。その出力は、`CLAUDE.md` の「Testing Strategy」の「Deleting a test is a claim that must be checked」のとおり、そのコミットのメッセージと PR の説明に残る。
- **AC-29**: 移動の後、`go test -tags test -race -v ./...` を走らせ、製品側だけのパッケージのファイルを 1 つ変えて、同じコマンドをもう一度走らせると、移したテストのパッケージはすべてテスト結果キャッシュを使う（`(cached)` と出る）。ただし、指示の文書がリンク先として読む製品側のファイルを変え、その大きさか更新時刻が変わったときは、そのリンク先を確かめる移したテストのパッケージは、テスト結果キャッシュを使わない。文書ガードがリンク先を確かめ、Go はその大きさと更新時刻をテスト結果キャッシュの鍵にするためである。大きさと更新時刻を保ったまま中身だけを変えたときは、この限りでない。

#### F-005: make のターゲット

**Acceptance Criteria**:
- **AC-30**: `Makefile` の `test` のレシピの差分はない。
- **AC-31**: 製品側と開発側のそれぞれに、手元用のターゲットがある。各ターゲットは、同じ方（製品側か開発側）のテストのジョブと同じパッケージの一覧を、`make test` の 1 つ目の `go test` コマンドと同じフラグで走らせる。依存の列挙が失敗したときは、テストを走らせずに 0 でない終了コードで終わる。
- **AC-32**: 製品側と開発側のそれぞれに、CI 用のターゲットがあり、CI の製品側と開発側のテストのジョブはそれぞれそれを呼ぶ。各ターゲットは AC-11 と AC-12 のフラグで走らせる。手元用と CI 用のターゲットは、製品側と開発側のそれぞれで同じパッケージの一覧を使う。今 `make test`・pre-commit の `go-test` フック・`make test-ci` のフラグを Go のテストが固定しているのと同じく（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の「結果」）、AC-31 と AC-32 のターゲットのフラグも Go のテストで固定する。
- **AC-33**: `CLAUDE.md` の「Test Commands」に、AC-31 と AC-32 のターゲットの項目がある。各項目は、走らせるパッケージ（製品側か開発側か）とフラグの選び方と使う場面を述べる。

#### F-006: 文書の更新

**Acceptance Criteria**:
- **AC-34**: `doc-guard` の対象のパッケージの一覧の正本（本タスクの実装の時点でタスク 0139 が入っていれば `Makefile` の `DOC_GUARD_PKGS`、入っていなければ `.github/workflows/ci.yml` と `CLAUDE.md` の「Development Notes」）は、AC-26 のテストを持つすべてのパッケージを挙げる。
- **AC-35**: 次の文書のうち、移したテストのファイルやテストのパッケージを名指す箇所は、移した後のパッケージを名指す。`CLAUDE.md`、`AGENTS.md`、`docs/dev/` の下の文書（ADR を含む。今は [ADR-0046](../../dev/adr/0046-chief-of-staff.md) が `cmd/yt2column/settings_test.go` を名指す）、`.claude/` の下の文書。タスクの文書（`docs/tasks/`）は記録なので直さない。新しいパッケージには [package_reference.md](../../dev/conventions/package_reference.md) の行がある。
- **AC-36**: `CLAUDE.md` の「Development Notes」と「Commands」が述べる CI のジョブ（`Test` ジョブと、`check-changes` が非コードとする範囲）の説明は、変更の後のジョブと分類を述べる。

#### F-007: ADR と完了の確かめ

**Acceptance Criteria**:
- **AC-37**: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) が `有効` で、決定に、同じ `go.mod` のまま論理的に分けること、依存のグラフで 製品側と開発側に分けること、F-001 の表の規則の順序、判定できない変更と失敗で両方を走らせること、lint を製品側と開発側のどちらかの変更で走らせること、製品側と開発側それぞれの手元用と CI 用のターゲット、開発プロセスのテストを製品のコードを取り込まないパッケージに置くことがある。[ADR の索引](../../dev/adr/README.md) に行がある。
- **AC-38**: [ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) の決定は、非コードの規則が AC-19 のとおりであることと、親コミットで通過を求めるジョブが AC-21 のとおりであることを述べる。[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定は、CI の `-race` 付きの実行経路が製品側と開発側の 2 つのテストのジョブであることを述べる。[ADR-0016](../../dev/adr/0016-document-test-policy.md) の決定は、スクリプトのテストの例外を、その範囲と理由とともに述べる。3 つの ADR の経緯に本タスクの項目がある。
- **AC-39**: 実装を終えた後、ADR-0057・ADR-0054・ADR-0038・ADR-0016 の決定の下に、#1181 を指す食い違いの文は残っていない。
- **AC-40**: すべての変更の後、`make test`・`make lint`・`make deadcode`・`make ext-check` が通る。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- 数値の目標は設けない。issue #1181 の完了の条件は、どのテストを走らせないかで述べており、時間では述べていないためである。
- 見込み（issue #1181 のコメント、1 回の計測）: 製品のコードを変えた後の手元の `cmd/yt2column` は、CLI 本体のテストの約 17 秒まで縮む。これは AC-29 のキャッシュの性質から来るもので、本書は時間を保証しない。
- 製品側と開発側の両方が走る PR では、共有のパッケージのテストが 2 つのジョブで走ることがある。この重複は受け入れる。

### 4.2. セキュリティ (Security)

- **`docs/dev/security.md` の適用:** 条件付きのガイドの条件（`yt-dlp` の起動、API キー、キャッシュのディレクトリ、LLM の API への送信、信頼できないテキストのプロンプトや記事への埋め込み）のどれにも当たらないので、N/A とする。
- **CI の権限:** ワークフローの権限は広げない。今は、ワークフローの全体が `contents: read` で、`check-changes` ジョブだけが `actions: read` と `checks: read` を持つ（`.github/workflows/ci.yml:7-19`）。この形を保ち、書き込みの権限は付けない（[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)）。新しいアクションを足さず、アクションの版も変えない。
- **信頼できない入力の境界（変更したファイルのパス）:** パスは PR の作者が決められる値である。
  - **受け入れる形:** NUL で区切ったパスの並びで、最後のパスも NUL で終わる。パスの中の制御文字はそのまま持ち、切らず、直さない（AC-08）。
  - **拒否:** 空のパス（並びの中の長さ 0 の要素）、NUL で終わらない並び、読み取りの失敗は、製品側と開発側の両方を走らせる（AC-07）。`internal/ciskip` では、今のとおりスキップしない `Reason`（`ReasonGitFailed`）に対応させる（`internal/ciskip/git.go:152-187`）。
  - **比べ方:** ディレクトリの境界で比べる（AC-01）。パスを正規化（`..` の解決、大文字と小文字の同一視、Unicode の正規化）してから比べない。
  - **上限:** 一覧の大きさと件数に上限を設け、超えた一覧は製品側と開発側の両方を走らせる。値は設計で決める。
- **信頼できない入力の境界（`go list` の出力）:** 受け入れる形は、リポジトリのルートの下の絶対パスのディレクトリの、1 行に 1 つの並びである。リポジトリの外のディレクトリ、空の出力、`go list` の失敗、上限（値は設計で決める）を超えた出力は、製品側と開発側の両方を走らせる（AC-07）。
- **信頼できない入力の境界（`internal/ciskip` が読むパッケージのディレクトリの一覧、AC-20。HEAD のものと消したもののそれぞれ）:**
  - **受け入れる形:** 普通のファイルで、上限の大きさ以下であり、NUL も CR も含まず、各行がリポジトリのルートからの相対のディレクトリで `/` で終わり、同じ行が 2 度出ない。HEAD のパッケージのディレクトリの一覧は空でない。PR で消したパッケージのディレクトリの一覧は、パッケージを消していない PR では空で、空も受け入れる。今の `--dep-dirs` の検証（`internal/ciskip/git.go:109-146`）と同じ形に、CR と重複の拒否を加えたものである。上限の値は設計で決める。
  - **拒否:** 受け入れる形でない一覧は、直さずに拒否し、スキップしない（AC-20）。
- **信頼の境界のガードのテスト:** `fixprguard` の呼び出しの箇所とメンションの確かめのテスト（`CLAUDE.md` の「Testing Strategy」が例外として残す、エージェントが信頼の境界で走らせるコマンドのテスト）と、判定のスクリプトの呼び出しの箇所のガード（`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`）は、スクリプトのテストではないので、移した後も `doc-guard` で、すべての PR で走る（AC-26）。
- **製品側と開発側をまたいで読む既存のガード:** `internal/config` の `TestEnvAccessConfined` は、秘密の環境変数を読む場所が限られていることを、開発ツールを含むモジュールのすべての Go のファイルで確かめる（[ADR-0024](../../dev/adr/0024-env-access-in-config.md)）。製品側のジョブだけで走ると、開発側だけを変えた PR で走らない。設計で、変えたファイルを読むジョブで走るようにする（§2.2、AC-25）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- 分類の失敗は、CI を止めず、製品側と開発側の両方を走らせる方に倒す（AC-07）。
- CI のホストでビルドできる新しいパッケージを足しても、どれかのジョブのパッケージの一覧に入り（AC-13）、黙って走らないことはない。`GOOS=js GOARCH=wasm` でだけビルドされるパッケージは、製品側のジョブと lint のジョブが確かめる（AC-13）。

### 4.4. 互換性 (Compatibility)

- 開発ツールのプロトコル番号と契約は変えない。`cmd/ciskip` は CI 専用ツールで、プロトコル番号を持たない。
- `mergepr` と `/runpr` は、CI のチェックの結論が `SUCCESS` か `SKIPPED` であることを求めるので（`internal/ghci/ghci.go:45-46`）、走らないジョブがあっても今のとおりマージできる。ジョブの名前が変わる場合の、GitHub の必須のステータスチェックの設定との整合は設計で扱う（`design_handoff.md` の H-03）。

### 4.5. 保守性 (Maintainability)

- 製品のコマンドか開発ツールのコマンドを足すときは、製品側か開発側の起点に加える。起点の置き場所と、加え忘れを見つける方法は設計で決める（`design_handoff.md` の H-02）。
- 開発プロセスのテストを足すときは、製品のコードを取り込まない開発側のパッケージに置く（AC-24）。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
- 外部の依存を足さない。Go のモジュール、CI のアクション、その版を変えない。
- 実装は、[タスク 0137](../0137_decision_script_language/01_requirements.md)（判定のスクリプトを Go の判定のツールへ移す）の後に始める（「要件定義の際に決めたこと」）。
- タスク 0139（[#1238](https://github.com/isseis/yt2column/issues/1238)、文書ガードの make のターゲット）と [#1208](https://github.com/isseis/yt2column/issues/1208)（同じテストのファイルに触れる）とは、実装の順序を計画で調整する（`design_handoff.md` の H-04）。

## 6. 用語集 (Glossary)

- **起点:** 製品側と開発側を決めるコマンドとパッケージ。
  - **製品側の起点:** `cmd/yt2column`・`cmd/yt2column-extjob`・`cmd/yt2column-wasm`・`cmd/yt2column-wasm-dev`。`cmd/yt2column-extjob` は開発用のコマンド（`CLAUDE.md` の「Architecture Overview」）だが、記事生成モジュールと同じ `internal/extjob` と製品のパッケージを組み立てるもので、開発ツール（`docs/translation_glossary.md`）ではないので、製品側に置く。
  - **開発側の起点:** 開発ツールのコマンド（`cmd/` の下の、製品側の起点でないすべてのコマンド。`origin/main`（`c33f3a53`）では `cmd/chief`・`cmd/ciskip`・`cmd/coveragecompare`・`cmd/fixprguard`・`cmd/mergepr`・`cmd/numreserve` で、タスク 0137 が足す `cmd/decide` もこれに入る）と、本タスクで開発プロセスのテストを移すパッケージ。
- **製品側と開発側のパッケージ:** 起点から、テストのファイルを除くビルドの依存（`-tags test`）でたどれるモジュール内のパッケージ。`cmd/yt2column-wasm` と `cmd/yt2column-wasm-dev` からは `GOOS=js GOARCH=wasm` のビルドでたどる。
- **製品側だけのパッケージ:** 製品側のパッケージで、開発ツールのコマンドだけを起点にした開発側のパッケージでないもの。移したテストのパッケージを起点に含めないので、移したパッケージが製品のパッケージを取り込んでも、そのパッケージは製品側だけのままである（AC-24 はそれを見つける）。
- **開発側だけのパッケージ:** 開発側のパッケージ（移したテストのパッケージを起点に含む）で、製品側のパッケージでないもの。
- **共有のパッケージ:** 製品側と開発側の両方のパッケージであるもの。タグなしで求めると `internal/strictjson`・`internal/cachelock`・`internal/signalrun` の 3 つで（§1）、`-tags test` で求めると、`//go:build test` の補助のファイルが取り込む `internal/snapshottest` も入る（2026-11-30）。移動の後の一覧は設計で確かめる（`design_handoff.md` の H-08）。
- **テストの補助のパッケージ:** `go list -tags test ./...` が列挙するが、製品側と開発側のどちらのパッケージでもないもの（`internal/doctestutil`・`internal/*/testutil` など）。
- **製品側と開発側の両方に当たるファイル:** F-001 の表の R1・R3・R7 のファイル。共有のパッケージとは別の語である。
- **非コード:** F-001 の表の R6 のファイル。製品側と開発側のどちらのテストも lint も走らせない。
- **スクリプトのテスト:** 実装の時点の `cmd/yt2column` のテストのうち、`.claude/` の下のスクリプト、タスク 0137 の判定のツール、または `.claude/` の下の文書の中のシェルのブロックを走らせて、その振る舞いを確かめるもの。`origin/main`（`c33f3a53`）では、`review_records_test.go`・`high_review_decision_test.go`（`harness_mapping_cases_test.go` の表を使う）・`adr_candidates_docs_test.go`・`cross_check_state_docs_test.go` のテストがこれに当たる。スクリプトのテストが共有して使うフィクスチャを確かめるテストも、スクリプトを走らせないが、スクリプトのテストに含める（`origin/main`（`c33f3a53`）では `fixture_snapshot_test.go` の `TestFixtureSnapshotsMatchRebuilt`・`TestGitFixtureDisablesAutoMaintenance`）。同じファイルにある呼び出しの箇所のガード（`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`）、`internal/chief` の `TestMarkerReadingMatchesDecisionScript`、`cmd/yt2column/fixpr_docs_test.go` の `TestFixprPhase6CountFilter` は含まない。
- **文書ガード:** 文書を読み、その値や構造をコードや設定と照合する Go のテスト。`doc-guard` ジョブが走らせる。スクリプトのテストは文書も読むが、[ADR-0016](../../dev/adr/0016-document-test-policy.md) の例外として `doc-guard` の外で走る。
- **開発側と開発ツール:** 「開発ツール」は `docs/translation_glossary.md` の定義（`cmd/<名前>` と `internal/<名前>` の組で作る Go 製 CLI ツール）のとおりに使い、スクリプトのテストのパッケージを含む広い範囲は「開発側」と呼ぶ。
- 用語は `docs/translation_glossary.md` と統一する。

## 変更履歴

- 2026-11-30 承認（isseis、#1241）
- 2026-11-30 draft への戻し：スクリプトのテストに、それが使うフィクスチャを確かめるテストを含めた；AC-29 のキャッシュの確かめに、文書ガードがリンク先として読む製品側のファイルを変えたときの制限とその理由を加えた；AC-29 の制限を、リンク先の大きさか更新時刻が変わったときに限り、大きさと更新時刻を保ったまま中身を変えたときはキャッシュを使うと定めた（#1245）
