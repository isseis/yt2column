# 要件定義書：fixprguard finish の build-checks-failed の出力に失敗箇所を残す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-07 |
| Review date | 2026-12-07 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、ガードツール `fixprguard` の `finish` が `build-checks-failed` で止まったときに返す出力に、失敗したテストとパッケージが残るようにするための要件を定義する。

**背景:**

PR #1352 の `/runpr` で、`/fixpr` の Phase 4 の `fixprguard finish` が `build-checks-failed` を返したが、その `output` から失敗の原因を読み取れなかった。現行の構造は次のとおりである。

- `finish` は、失敗した make のターゲットの標準出力と標準エラー出力をこの順に連結し、その末尾 8 KiB（`maxBuildOutputTail`、`internal/fixprguard/worktree.go:31-33`）だけを区切りのブロック（§6 で定義）にして返す（`runMake`、`internal/fixprguard/worktree.go:385-401`）。
- `make test` の 1 つ目のコマンドは `go test -tags test -race -v ./...` である（`Makefile:95-96`）。`go test` は、複数のパッケージを渡されると、パッケージの順に結果を出力する。通ったパッケージについては、`-v` がなければ `ok` の要約の行だけを出力し、`-v` があれば通ったテストの出力も出す（`go help test` の「package list mode」）。パッケージは並行に走りうるが、結果はパッケージの並びの順に出力される。並びの前の方のパッケージ（#1352 では `internal/devscripts`）が失敗すると、並びでその後ろにあるパッケージの `-v` による通ったテストのログが末尾 8 KiB を埋める。その結果、`--- FAIL:` の行と失敗したパッケージの名前が押し出される。
- 標準エラー出力は連結の後ろ側に来るので、make のエラーの行などは末尾に残る。`fmt`・`lint` の `stage`（§6 で定義）は出力が小さく、実際に困るのはほぼ `test` の `stage` である（issue #1356）。
- pre-commit の `go-test` フック（`.pre-commit-config.yaml:10-15`）は、`make test` の 1 つ目のコマンドと同じフラグで `go test` を走らせる。`make doc-guard`（`Makefile:187-194`）、`make test-product`（`Makefile:130-132`）、`make test-dev`（`Makefile:134-135`）も同じフラグで走らせる。これらの一致は、いずれもガードのテストが確かめている（`internal/devguard/makefile_test.go:38-64` の `TestPreCommitGoTestMatchesMakeTest`、`:86-124` の `TestMakeDocGuardTargets`、`internal/devguard/product_dev_targets_test.go:38-46` の `wantGoTestFlags`）。フラグを文字列で持つテストは `TestPreCommitGoTestMatchesMakeTest` だけで（期待値は `internal/devguard/makefile_test.go:40`）、ほかの 2 つのテストは、`make test` のフラグを実行のたびに読んで比べる。Go はフラグをビルドキャッシュとテスト結果キャッシュの鍵に含めるので、フラグをそろえるとキャッシュを共有できる（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。
- [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) は、「`make test` から `-v` を外して `-v` なしにそろえる」案を採らなかった案として記録している。その項が挙げる理由は、既存の `make test` の出力の形が変わることである（ADR-0038 の「採らなかった案」）。
- CI の `make test-product-ci`・`make test-dev-ci`（`Makefile:140-144`）と `make doc-guard-ci`（`Makefile:200-201`）は、すでに `-v` なしである。
- `-v` は初期の移植（`c3848459`）から引き継いだもので、付けた理由の記録はない（issue #1356）。
- `finish` は結果を 1 行の JSON で標準出力に書き（`cmd/fixprguard/main.go:392-401`）、`output` の文字列はその JSON の中で `\n`・`\t` などにエスケープされる。`/fixpr` は、その標準出力をファイルから読む（`.claude/commands/_lib/harness.md`「The `long-run` contract」）。
- 作成時点（2026-12-07、`origin/main` の `3f36e81b`）の手元で、`-v` なしの `go test -tags test -race ./...` を全体が通る状態で走らせた。出力は標準出力の 80 行・4,850 バイトで、標準エラー出力は空だった。内訳は、テストを持つ 78 パッケージの `ok` の行と、テストを持たない 2 パッケージの `?` の行であり、ほかの行はなかった。1 行の長さは 74 バイト以下だった。
- Claude Code のセッションでは、シェルのコマンドの出力が約 30,000 文字を超えると、出力はファイルに退避され、会話には先頭の約 2 KB だけが表示される。本書を書いたセッションで、30.2 KB の出力が実際にこうなった（2026-12-07）。

対応 issue: [#1356](https://github.com/isseis/yt2column/issues/1356)（関連: [#1355](https://github.com/isseis/yt2column/issues/1355)、[PR #1352](https://github.com/isseis/yt2column/pull/1352)）

**本書の記述範囲:** 本書は、観測できる振る舞いを定める。具体的には、`make test` とそれにそろえる実行経路の `go test` のフラグ、`finish` が返す出力の末尾の大きさと形、プロトコル番号の扱い、ガイド・`CLAUDE.md`・ADR の更新内容である。次の点は `02_architecture.md` に委ね、[design_handoff.md](design_handoff.md) に申し送る。

- 失敗箇所が末尾に残ることを実際の `make test` で確かめる方法
- 上限の値をどう確かめるか
- ガイドの値を文書のテストで照合するか
- 各ハーネスで、`finish` の出力がエージェントにまるごと届くかどうかの確認

**issue #1356 で決めたこと:**

- **直し方:** `make test` と pre-commit の `go-test` フックの両方から `-v` を外し、`maxBuildOutputTail` を少し上げる（16〜32 KiB 程度）。理由: `-v` がなければ、失敗したパッケージより後ろの出力は 1 パッケージ 1 行に収まるので、出力の中身を解析しなくても失敗箇所が末尾に残るため。
- **出力の形の維持:** `fixprguard` で変えるのは上限の値だけで、出力の形（`stage` と、区切りのブロックにした `output`）は変えない。失敗の出力を信頼できないテキストとして区切りのブロックで返す既存の契約も変えない。理由: 呼び出し元（`/fixpr`）の読み方を変えずに済むため。
- **受け入れる損失:** 手元の `make test` で、通ったテストの `t.Log` とスキップの表示が見えなくなる。理由: 失敗箇所が末尾に残ることの方が重要なため。
- **出力から失敗箇所を抽出する案（採らない）:** `--- FAIL:`・`FAIL\t<pkg>`・`panic:`・`WARNING: DATA RACE`・`# <pkg>` などの行を出力から取り出す案は採らない。理由: 信頼できない出力の中身で振る舞いを選ぶことになり、`CLAUDE.md` の「Declare, don't infer」に新しい例外の項が必要になるため。また、テストの中で実行されたコードは偽の失敗の行も出力できるうえ、Go の出力の形式の変更に合わせ続ける保守も必要になるため。
- **`finish` だけを `-v` なしの別ターゲットで走らせる案（採らない）:** 理由: `finish` の `git commit` が pre-commit の `go-test` フックを走らせる。フラグが違うとキャッシュが効かず、`-race` 付きの全テストを commit のたびにやり直すことになるため。
- **合わせて更新するもの:** `CLAUDE.md` の「Commands」、pre-commit の設定、`TestPreCommitGoTestMatchesMakeTest`、`make doc-guard` のフラグの固定（`TestMakeDocGuardTargets`）、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の `build-checks-failed` の行。理由: フラグと値を書いた箇所を実装と一致させるため。

**要件定義の際に決めたこと（2026-12-07）:**

- **進め方:** 通常の進め方（`full`）で進める。人が推奨案を選んだ。理由: 本タスクは `fixprguard` の定数を変え、エージェントに返す信頼できないテキストの量を 8 KiB から 16 KiB に増やす（最初の質問の時点では 32 KiB だった。§1「末尾の上限の値」）。これが開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に影響するかは判断に迷う。さらに、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定（`-v` 付きでの統一）を変える。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** 簡易な進め方の除外に当たると判断した。[requirements_process.md](../../dev/conventions/requirements_process.md)「Simple Process」の「Excluded changes」は、`fixprguard` の変更を開発ツールの信頼の境界を変える変更の例に挙げ、迷うときは除外と判断するとしているためである。人はこの判断を覆していない。ADR: なし。
- **`-v` を外す範囲:** `make test` の 1 つ目の `go test`、pre-commit の `go-test` フック、`make doc-guard`、`make test-product`、`make test-dev` の 5 つから `-v` を外し、`-tags test -race` にそろえる。人が推奨案を選んだ（2026-12-07 の質問の説明で、この範囲になることを示した）。理由: issue #1356 が挙げるのは `make test` とフックだけだが、`make doc-guard`・`make test-product`・`make test-dev` は [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定で `make test` の 1 つ目の `go test` と同じフラグに固定されており、ガードのテスト（`TestMakeDocGuardTargets`、`wantGoTestFlags`）がその一致を確かめている。そろえたままにすれば、ビルドキャッシュとテスト結果キャッシュの共有が保たれる。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する（採らなかった案としていた「`-v` なしでの統一」を決定にするので、既存の ADR の決定の変更に当たる）。
- **`-v` を残すターゲット:** `make test-parse-norace` と `make readme-sync-check` は `-v` を残す。人が推奨案を選んだ（同じ質問の説明で示した）。理由: どちらも `-run` で 1〜2 個のテストだけを走らせるので出力が小さく、末尾から失敗箇所が押し出されない。また `make readme-sync-check` は `-v` の出す `--- PASS`・`--- SKIP` の行でテストが走ったことを確かめている（`Makefile:166-169`）。どちらも `make test` の 1 つ目の `go test` とキャッシュを共有する対象ではない。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定 1 に、`-v` を外す範囲とあわせて書く。
- **末尾の上限の値:** `maxBuildOutputTail` を 8 KiB から 16 KiB（16,384 バイト）にする。最初の質問では人が 32 KiB を選んだが、本書の自己レビューで次の 2 つ目の理由に気づき、もう一度尋ねて 16 KiB に改めた。理由は次の 2 つである。
  - `-v` なしでは、失敗したパッケージより後ろの出力は 1 パッケージ 1 行で、全パッケージの行を合わせても 4,850 バイトだった（§1 の背景の計測）。16 KiB なら、失敗したパッケージ自身の出力に約 11 KiB を残せる。
  - `output` は JSON の中でエスケープされるので、32 KiB の末尾は 33,000〜35,000 文字ほどになり、Claude Code がシェルの出力をファイルに退避する約 30,000 文字を超える。そうなると、エージェントの会話には先頭の約 2 KB だけが入り、失敗の行がある末尾の終わりは入らない。16 KiB なら、ふつうの `go test` の出力ではエスケープの後も約 18,000 文字の見込みで、この上限に収まり、`.claude/commands/fixpr.md` の読み方を変えずに済む。ただし、引用符・改行・制御文字の多い出力はエスケープで長くなり、16 KiB でも上限を超えうる。ハーネスごとに出力がまるごと届くかは、設計で確かめる（[design_handoff.md](design_handoff.md) H-04）。

  ADR: なし（`fixprguard` の中の 1 つの定数の値で、ほかのタスクや構成要素を縛らない）。
- **全出力をファイルに保存する補足案（範囲外）:** 全出力を本人だけが読めるファイル（`internal/privatefile`）として実行ごとのディレクトリに保存し、`finish` がそのパスを返す案（issue #1356 の補足案）は、このタスクでは扱わない。人が推奨案を選んだ。理由: `-v` を外すだけで #1352 の問題は解消する見込みである。補足案は `finish` の出力に新しいメンバを足すので契約が変わり、ファイルの置き場所・消し方も決める必要がある。足りないと分かったときに別の issue で扱う。ADR: なし（範囲の選択はこのタスクの中で閉じる）。
- **プロトコル番号:** `fixprguard` のプロトコル番号は上げず、`origin/main` の値（作成時点で `internal/fixprguard/types.go:21` の `10`）を保つ。人が推奨案を選んだ。理由は次のとおりである。
  - [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 9 章「ツールを変更する場合」は、出力や引数の契約を変える場合に `Protocol` を上げると定める。その契約は、[dev_tools.md](../../dev/conventions/dev_tools.md) の Rule 4 のとおり、コマンドの定義と文書のガードが読むものである。
  - 本タスクは、`output` の量の上限だけを変える。サブコマンド・フラグ・JSON のメンバと型・`stop` の種類・終了コード・範囲の規則は変えない。`output` の量の上限を読むコマンドの定義も文書のガードもない。`.claude/commands/fixpr.md:1054-1057` は、`stage` と `output` が示すことを報告し、`output` をデータとして読むとだけ定めている。
  - したがって、この変更は 9 章の言う契約の変更に当たらないと判断した。古いバイナリが新しい文書の呼び出しを受けても、返すのは 8 KiB の末尾で、形は同じである。
  - ガイドの 8 章の `build-checks-failed` の行に書いた値（8 KiB）は、実装に合わせて直す（F-003）。

  ADR: なし（既存のプロトコル番号の規則を当てはめる判断である）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- `fixprguard finish` が `make test` の失敗で止まったとき、返す `output` に失敗したテストの行と失敗したパッケージの行が残るようにする。
- `make test` と、それにそろえる実行経路の間で、Go のビルドキャッシュとテスト結果キャッシュの共有を保つ。
- フラグと上限の値を書いた文書（`CLAUDE.md`、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md)、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）を実装と一致させる。

### 2.2. スコープ (In Scope)

- `make test` の 1 つ目の `go test`、pre-commit の `go-test` フック、`make doc-guard`、`make test-product`、`make test-dev` からの `-v` の削除と、フラグの一致を確かめる既存のガードのテストの期待値の更新（F-001）。
- `fixprguard finish` が返す出力の末尾の上限を 16 KiB にすること（F-002）。
- `CLAUDE.md`、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md)、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の更新（F-003）。

### 2.3. スコープ外 (Out of Scope)

- **全出力のファイルへの保存（issue #1356 の補足案）:** §1「要件定義の際に決めたこと（2026-12-07）」のとおり扱わない。
- **出力からの失敗箇所の抽出:** issue #1356 で採らないと決めた（§1）。
- **`finish` だけの別ターゲット:** issue #1356 で採らないと決めた（§1）。
- **`make test-parse-norace` と `make readme-sync-check` の `-v`:** §1「要件定義の際に決めたこと（2026-12-07）」のとおり変えない。
- **CI のターゲット:** `make test-product-ci`・`make test-dev-ci`・`make doc-guard-ci`・`make test-ci` は、すでに `-v` なしなので変えない。
- **`CLAUDE.md` の直接実行の例:** 「Test Commands」の `go test -tags test -v ./...` と `go test -tags test -v ./internal/specific/package` の項（`CLAUDE.md:232-233`）は変えない。理由: `make test` のフラグではなく、手で走らせるときの例であり、キャッシュの共有の対象でもないため。
- **手元で `-v` の出力を見る新しいターゲット:** 足さない。理由: issue #1356 が損失として受け入れており、必要なときは `go test` に `-v` を付けて直接走らせればよいため。
- **`build-checks-failed` のときの限定リトライ:** 別の issue（#1355）で扱う。
- **`fmt`・`lint` の `stage` の出力:** 変えない。理由: 出力が小さく、末尾から失敗箇所が押し出される問題が起きていないため（issue #1356）。上限の値は 3 つの `stage` に共通なので、`fmt`・`lint` の `stage` で返す量の上限も 16 KiB になる。
- **大きな失敗の出力をすべて残すこと:** 失敗したパッケージ自身の出力が大きいときや、2 つ以上のパッケージが失敗したときは、失敗したテストの行が末尾から押し出されうる（§3.1 の F-002「末尾に残らない場合」）。本タスクはこれを直さない。理由: 末尾の上限を上げると、エージェントの会話に出力が入らなくなる（§1「末尾の上限の値」）。全出力を残す方法は、範囲外とした補足案として、足りないと分かったときに別の issue で扱う。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: テストの実行経路から `-v` を外す

`make test` の 1 つ目の `go test` と、それと同じフラグで走らせる 4 つの実行経路から `-v` を外す。そろえているフラグの一致は、既存のガードのテストが引き続き確かめる。

**Acceptance Criteria**:

- **AC-01**: `make test` の 1 つ目の `go test` コマンドは `go test -tags test -race ./...` である。`make test` は、その後に `make test-parse-norace` を今までどおり走らせる。
- **AC-02**: pre-commit の `go-test` フックの `entry` は `tools/without-git-exec-path.sh go test -tags test -race ./...` である。
- **AC-03**: `make doc-guard` と `make test-dev` が走らせる `go test`、および `make test-product` の製品側のパッケージの `go test`（その後に走らせる `make test-parse-norace` は除く）のフラグは、`make test` の 1 つ目の `go test` コマンドのフラグ（`-tags test -race`）と一致する。
- **AC-04**: `Makefile` と `.pre-commit-config.yaml` の差分は、次の 2 つに限られる。
  - `make test` の 1 つ目の `go test`、`make test-product`、`make test-dev`、`make doc-guard` の各レシピと、pre-commit の `go-test` フックの `entry`、合わせて 5 か所から `-v` を除くこと。
  - それに伴って、フラグや出力を説明するコメントを直すこと。
- **AC-05**: フラグの一致を確かめる既存のガードのテストは、新しいフラグで通る。`TestPreCommitGoTestMatchesMakeTest` の差分は、期待する値（`internal/devguard/makefile_test.go:40`）から `-v` を除くことと、それに伴うコメントの直しに限られ、確かめる項目は減らさない。`TestMakeDocGuardTargets` と `wantGoTestFlags`（`internal/devguard/product_dev_targets_test.go:38-46`）を使う検査は、変えずに通る。
- **AC-06**: 変更の前と後のそれぞれで、次の手順を行う。まず `make test` を走らせて通す。次に、ファイルを変えず、同じシェルから同じ `PATH` で、その `make test` の 1 つ目の `go test` コマンドをもう一度走らせる。この 2 回目の実行で結果が `(cached)` にならないパッケージの集合は、変更の後のほうが、変更の前と同じか、変更の前の集合の一部である。また、変更の前の 2 回目の実行で、テストを持つパッケージの少なくとも 1 つの結果が `(cached)` である（テスト結果キャッシュが効いていない環境で比べても、この AC は確かめたことにならない）。

#### F-002: `finish` が返す出力の末尾を 16 KiB にする

`fixprguard finish` が `build-checks-failed` で返す `output` の大きさの上限を 8 KiB から 16 KiB にする。出力の形と、出力を信頼できないテキストとして返す契約は変えない。

**Acceptance Criteria**:

- **AC-07**: `finish` が走らせた make のターゲットが失敗したとき、`output` は、そのターゲットの標準出力と標準エラー出力をこの順に連結した出力の末尾 16,384 バイトを区切りのブロックにしたものである。連結した出力が 16,384 バイト以下なら、その全体を区切りのブロックにしたものである。ここでのバイト列は、JSON に書く前のものである。JSON に書くときの扱いは §3.2 のとおりで、変わらない。
- **AC-08**: `build-checks-failed` の出力の形は変わらない。make のターゲットが失敗したとき、標準出力の JSON の `stop` は `build-checks-failed` で、`stage`（`fmt`・`test`・`lint`）と区切りのブロックの `output` を持つ。次の場合は、標準出力の JSON の `stop` は `build-checks-failed` で、`stage` と `output` のどちらも持たない（`cmd/fixprguard/main.go:377-390` の `stopOutput`）。この振る舞いも、終了コードも変わらない。
  - make を起動できなかったとき。
  - 標準出力と標準エラー出力のどちらかが 64 MiB の上限を超えたとき（上限は、それぞれに別にかかる。`internal/cmdrunner/runner.go:107-117`）。
  - 区切りのブロックを作れなかったとき（乱数を読めなかったとき、または出力に含まれない nonce を選べなかったとき。`internal/fixprguard/fence.go:33-58`、`internal/fixprguard/worktree.go:397-399`）。
- **AC-09**: `fixprguard` のプロトコル番号は `origin/main` の値（作成時点で `10`）のままである。`.claude/commands/fixpr.md` と `.claude/commands/runpr.md` に差分はない。
- **AC-10**: 実装を終えたリポジトリで、`go list -tags test ./...` が最初に挙げるテストを持つパッケージのテストを 1 つだけ失敗させ、ほかのテストはすべて通る状態で `make test` を走らせる。失敗させるテストは、`t.Error` を 1 回呼ぶだけのものとする。このとき、`make test` の標準出力と標準エラー出力をこの順に連結したものの末尾 16,384 バイトに、失敗したテストの `--- FAIL: <テスト名>` の行と、失敗したパッケージの `FAIL` の行（`FAIL` とタブとパッケージのインポートパス）の両方が含まれる。

**末尾に残らない場合:** 末尾の 16 KiB は、失敗したパッケージの `FAIL` の行より後ろの出力と、そのパッケージ自身の出力とで分け合う。後ろの出力は、ほかのパッケージがすべて通れば 1 パッケージ 1 行である（§1 の背景の計測で全体 4,850 バイト）。次の場合、`output` から読み取れるものは限られる。本タスクはこれらを直さず、受け入れる（§2.3「大きな失敗の出力をすべて残すこと」）。

- **パッケージ自身の出力が大きい失敗:** race の報告が多くのスタックを含むとき、panic や `go test` の時間切れで全 goroutine のダンプが出るとき、表駆動テストの差分が大きいときである。`output` は、そのパッケージの出力の終わりの部分と `FAIL` の行を示す。`--- FAIL:` の行や `panic:` の行は押し出されうる。
- **複数のパッケージの失敗:** 2 つ以上のパッケージが失敗したときである。`output` は後ろのパッケージの失敗を示し、前のパッケージの失敗の行は押し出されうる。
- **30 分の制限時間による停止:** `finish` が make を 30 分の制限時間で止めたときである。`output` は止めた時点までの出力の末尾を示す（今と同じ）。

#### F-003: 文書を実装に合わせる

フラグと上限の値を書いた文書を、F-001・F-002 の実装と一致させる。

**Acceptance Criteria**:

- **AC-11**: [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の `build-checks-failed` の行は、`output` が出力の末尾 16 KiB を区切りのブロックにしたものであると書く。ガイドの差分は、この行の上限の値を 8 KiB から 16 KiB に変えることに限られる。
- **AC-12**: `CLAUDE.md` の差分は、`make test` の 1 つ目の `go test` コマンドとそれにそろえるフラグを書いた箇所（「Test Commands」の `make test-product` の項と pre-commit の `go-test` フックの項、「Development Notes」の pre-commit の `go test` の記述）から、`-v` を除くことに限られる。
- **AC-13**: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) は、次のものを持つ。
  - 「背景」の終わりに、ラベル「決めることと選択肢」の項目。その項目は、論点を足したタスクを述べる文と、それより前の決定の論点がこの形で記録されていないことを述べる文で始まる。その後に、番号付きの論点 1（テストの実行経路のフラグの `-v`）とその選択肢が続く。
  - 「決定」の既存の文のうち、テストの実行経路のフラグを書いた箇所が `-tags test -race` を書くこと。
  - 「決定」の既存の文の後に、見出し `### 1.` で始まり `（論点 1）` で終わる小見出し。その下に、選んだもの（`-v` を外してそろえることと、`make test-parse-norace` と `make readme-sync-check` には `-v` を残すこと）と、それぞれの理由の項目を持つ。
  - 「採らなかった案」の既存の文の後に、`（決定 1）` で終わる小見出し。その下に、`-v` を付けたままでの統一と、issue #1356 で採らなかった 2 つの案（出力からの失敗箇所の抽出、`finish` だけの別ターゲット）を、それぞれの理由とともに持つ。
  - 「採らなかった案」の、`make test` が `-v` のままで pre-commit だけを `-v` なしにする案であると読める題名と文の項（元の「pre-commit の `-race` 付き・`-v` なしでの実行」の項）。「採らなかった案」には、「`make test` からの `-v` 削除による `-v` なし統一」の項はない。
  - 「結果」に、手元の `make test` が通ったテストの `t.Log` とスキップの表示を出さなくなることと、それを見る方法の項。
  - 「経緯」の終わりに、この変更の項と、本書へのリンク。
  - 「決定」に、issue #1356 へリンクした食い違いの項がないこと（本書の PR が足し、実装の PR が除く。[adr.md](../../dev/conventions/adr.md) の「Discrepancy statements」）。

### 3.2. 信頼できない入力の境界 (Untrusted Input Boundaries)

本タスクで扱う信頼できない入力は、`finish` が走らせる make のターゲットの出力である。これは、`/fixpr` の修正が変えたかもしれないコードを実行した結果である。

- **受け付ける形:** 任意のバイト列。`finish` は出力の中身を解析せず、中身で振る舞いを選ばない（issue #1356 で決めたこと）。
- **大きさの上限:** 標準出力と標準エラー出力のそれぞれにかかる既存の 64 MiB の上限（`cmd/fixprguard/main.go:46-49` の `makeMaxOutput`）は変えない。返すのは連結の末尾 16,384 バイトだけである（AC-07）。
- **番兵:** 失敗は、今と同じ番兵 `ErrBuildChecksFailed`（`internal/fixprguard/errors.go:56`）で表し、標準出力の `stop` は `build-checks-failed` である。新しい拒否の理由と番兵は足さない（AC-08）。
- **標準ライブラリによる置き換え:** 末尾はバイトの位置で切るので（`internal/fixprguard/worktree.go:397`）、先頭が UTF-8 の文字の途中から始まりうる。`output` を JSON に書くとき、`encoding/json` は UTF-8 として不正なバイト（切り落とされた文字の残りの断片を含む）を U+FFFD に置き換える（`cmd/fixprguard/main.go:392-401`）。これは今の振る舞いで、本タスクは変えない。理由: `output` は人とエージェントが読むためのデータで、どの判定もその値を使わない。拒否すると、失敗の手がかりをまるごと失う。
- **返し方:** 区切りのブロック（`BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだもの）で返す既存の契約を変えない（AC-07・AC-08）。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- `-v` は `go test` の表示を変えるフラグで（`go help testflag`）、外してもテストの実行時間は変わらない。出力が減るだけである。
- 変更の後、最初の `make test` と pre-commit の `go-test` フックは、`-v` 付きで作られたテスト結果キャッシュを使えないので、1 回だけ全パッケージを走らせ直す。その後は、`make test` と同じシェルから走らせた実行経路の間で、今と同じようにビルドキャッシュとテスト結果キャッシュを共有する（AC-06）。
- `finish` が返す 16 KiB の `output` は、ふつうの `go test` の出力なら、JSON のエスケープの後も、Claude Code がシェルの出力をファイルに退避する大きさ（約 30,000 文字）より小さい見込みである（§1「末尾の上限の値」）。エスケープで長くなる文字の多い出力の扱いと、Claude Code を含む各ハーネスで出力がエージェントにまるごと届くかは、設計で確かめる（[design_handoff.md](design_handoff.md) H-04）。

### 4.2. セキュリティ (Security)

- **`docs/dev/security.md` の適用:** N/A。本タスクは開発ツールのフラグと `fixprguard` の 1 つの定数の変更である。`yt-dlp` の起動、API キーの扱い、字幕のキャッシュの読み書き、LLM API との通信、プロンプトや記事への信頼できないテキストの埋め込みのいずれにも当たらない。
- **開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）:** `finish` がエージェントに返す信頼できないテキストの量の上限が、8 KiB から 16 KiB に増える。次の守りは変えない。
  - 出力を区切りのブロックで返すこと（AC-07・AC-08）。
  - `/fixpr` が `output` をデータとして読む規則（`.claude/commands/fixpr.md:1054-1057` の規則 R6。AC-09）。
  - 出力の中身で振る舞いを選ばないこと（§3.2）。
- **残余リスク:** 区切りのブロックの中の文は、エージェントへの指示に見える文を含みうる。量が増えれば、そうした文を含む余地も増える。これは区切りのブロックと `/fixpr` の読み方の規則で扱う既存のリスクであり、本タスクは守りの仕組みを変えない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- `-v` を外しても、テストの合否と終了コードは変わらない。失敗したテストの出力（`t.Log` を含む）は、`-v` がなくても `go test` が出力する（`go help testflag` の `-v` の説明）。

### 4.4. 互換性 (Compatibility)

- `fixprguard` の CLI の契約（サブコマンド・フラグ・JSON の出力の形・終了コード・プロトコル番号）を変えない（AC-08・AC-09）。
- 実装 PR のマージの後、利用者は最新の `main` から `make install-fixprguard` で入れ直すまで、8 KiB の上限のバイナリを使い続ける。プロトコル番号を上げないので、古いバイナリも新しい文書の `--protocol` を受け付ける。返す `output` が短いだけで、形は同じである。
- macOS と Linux の両方で動く。

### 4.5. 保守性 (Maintainability)

- `make test` とそれにそろえる実行経路のフラグは、既存のガードのテストが一致を確かめ続ける（AC-05）。

## 5. 制約条件 (Constraints)

- [project_overview.md](../../dev/project_overview.md) の「決定済みの方針」「前提・制約」と、[dev_tools.md](../../dev/conventions/dev_tools.md) の規則（Rule 1〜5）に従う。
- `CLAUDE.md` の「Declare, don't infer」に従い、出力の中身で振る舞いを選ばない（issue #1356 で決めたこと）。
- `CLAUDE.md` の「Testing Strategy」に従い、追加・変更するテストは、主張する理由で失敗することを、対応する実装を壊して確かめる。
- `CLAUDE.md` の「Tool Execution Safety」と [dev_tools.md](../../dev/conventions/dev_tools.md) の Rule 5 に従い、エージェントは `fixprguard` のインストールやビルドをしない。実装 PR のマージの後に、利用者が最新の `main` から `make install-fixprguard` を実行する。
- 外部依存（Go のモジュールや外部のツール）を足さない。

## 6. 用語集 (Glossary)

- **ガードツール:** `/fixpr` と `/runpr` が判定と書き込みを任せる開発ツール `fixprguard`。
- **区切りのブロック:** 信頼できないテキストを、実行ごとの乱数（nonce）を含む `BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだもの。
- **`stage`:** `finish` が走らせる build checks（`make fmt`・`make test`・`make lint`）のうちの 1 つで、値は `fmt`・`test`・`lint` のどれか。`build-checks-failed` の出力のメンバの名前でもある。
- **ビルドキャッシュ:** Go が、フラグなどを鍵に、パッケージのビルドの結果を保存して再利用する仕組み。
- **テスト結果キャッシュ:** Go が、フラグ・環境変数・読んだファイルなどを鍵に、パッケージのテストの結果を保存して再利用する仕組み。鍵が一致すると、そのパッケージの結果は `(cached)` と表示される。
- 用語は [translation_glossary.md](../../translation_glossary.md) と統一する。

## 変更履歴

- 2026-12-07 承認（isseis、#1357）
