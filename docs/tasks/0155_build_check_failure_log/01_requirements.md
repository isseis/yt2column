# 要件定義書：fixprguard finish の build-checks-failed の出力に失敗箇所を残す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-07 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、ガードツール `fixprguard` の `finish` が `build-checks-failed` で止まったときに返す出力に、失敗したテストとパッケージが残るようにするための要件を定義する。

**背景:**

PR #1352 の `/runpr` で、`/fixpr` の Phase 4 の `fixprguard finish` が `build-checks-failed` を返したが、その `output` から失敗の原因を読み取れなかった。現行の構造は次のとおりである。

- `finish` は、失敗した make のターゲットの標準出力と標準エラー出力をこの順に連結し、その末尾 8 KiB（`maxBuildOutputTail`、`internal/fixprguard/worktree.go:31-33`）だけを区切りのブロックにして返す（`runMake`、`internal/fixprguard/worktree.go:385-401`）。
- `make test` の 1 つ目のコマンドは `go test -tags test -race -v ./...` である（`Makefile:95-96`）。`go test` は、パッケージの順に出力する。前の方のパッケージ（#1352 では `internal/devscripts`）が失敗すると、後続のパッケージの `-v` による通ったテストのログが末尾 8 KiB を埋める。その結果、`--- FAIL:` の行と失敗したパッケージの名前が押し出される。
- 標準エラー出力は連結の後ろ側に来るので、make のエラーの行などは末尾に残る。`fmt`・`lint` の段は出力が小さく、実際に困るのはほぼ `test` の段である。
- pre-commit の `go-test` フック（`.pre-commit-config.yaml:10-15`）は、`make test` の 1 つ目のコマンドと同じフラグで `go test` を走らせる。`make doc-guard`（`Makefile:187-194`）、`make test-product`（`Makefile:130-132`）、`make test-dev`（`Makefile:134-135`）も同じフラグで走らせる。どれもガードのテストが一致を確かめている（`internal/devguard/makefile_test.go:38-64` の `TestPreCommitGoTestMatchesMakeTest`、`:86-124` の `TestMakeDocGuardTargets`、`internal/devguard/product_dev_targets_test.go:30-31`）。Go はフラグをビルドキャッシュとテスト結果キャッシュの鍵に含めるので、フラグをそろえるとキャッシュを共有できる（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。
- [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) は、「`make test` から `-v` を外して `-v` なしにそろえる」案を採らなかった案として記録している。理由は、既存の `make test` の出力の形が変わることだった（[0135 要件定義書](../0135_unify_test_race/01_requirements.md)「要件定義の際に決めたこと（2026-11-29）」）。
- CI の `make test-product-ci`・`make test-dev-ci`（`Makefile:140-144`）と `make doc-guard-ci`（`Makefile:200-201`）は、すでに `-v` なしである。
- `-v` は初期の移植（`c3848459`）から引き継いだもので、付けた理由の記録はない（issue #1356）。
- 作成時点（2026-12-07、`origin/main` の `3f36e81b`）の手元で、`-v` なしの `go test -tags test -race ./...` を全体が通る状態で走らせた。出力は標準出力の 80 行・4,850 バイトで、標準エラー出力は空だった。内訳は、テストを持つ 78 パッケージの `ok` の行と、テストを持たない 2 パッケージの `?` の行であり、ほかの行はなかった。1 行の長さは 74 バイト以下だった。通ったテストが標準出力に直接書いた行もなかった。

対応 issue: [#1356](https://github.com/isseis/yt2column/issues/1356)（関連: [#1355](https://github.com/isseis/yt2column/issues/1355)、[PR #1352](https://github.com/isseis/yt2column/pull/1352)）

**本書の記述範囲:** 本書は、観測できる振る舞いを定める。具体的には、`make test` とそれにそろえる実行経路の `go test` のフラグ、`finish` が返す出力の末尾の大きさと形、プロトコル番号の扱い、ガイド・`CLAUDE.md`・ADR の更新内容である。次の点は `02_architecture.md` に委ね、[design_handoff.md](design_handoff.md) に申し送る。

- 失敗箇所が末尾に残ることを実際の `make test` で確かめる方法
- 上限の値をどう確かめるか
- ガイドの値を文書のテストで照合するか

**issue #1356 で決めたこと:**

- **直し方:** `make test` と pre-commit の `go-test` フックの両方から `-v` を外し、`maxBuildOutputTail` を少し上げる（16〜32 KiB 程度）。理由: `-v` がなければ、失敗したパッケージより後ろの出力は 1 パッケージ 1 行に収まるので、出力の中身を解析しなくても失敗箇所が末尾に残るため。
- **出力の形の維持:** `fixprguard` で変えるのは上限の値だけで、出力の形（`stage` と、区切りのブロックにした `output`）は変えない。失敗の出力を信頼できないテキストとして区切りのブロックで返す既存の契約も変えない。理由: 呼び出し元（`/fixpr`）の読み方を変えずに済むため。
- **受け入れる損失:** 手元の `make test` で、通ったテストの `t.Log` と skip の表示が見えなくなる。理由: 失敗箇所が末尾に残ることの方が重要なため。
- **出力から失敗箇所を抽出する案（採らない）:** `--- FAIL:`・`FAIL\t<pkg>`・`panic:`・`WARNING: DATA RACE`・`# <pkg>` などの行を出力から取り出す案は採らない。理由: 信頼できない出力の中身で振る舞いを選ぶことになり、`CLAUDE.md` の「Declare, don't infer」に新しい例外の項が必要になるため。また、実行されたコードは偽の失敗の行も出せるうえ、Go の出力の形式に追従する保守も続くため。
- **`finish` だけを `-v` なしの別ターゲットで走らせる案（採らない）:** 理由: `finish` の `git commit` が pre-commit の `go-test` フックを走らせる。フラグが違うとキャッシュが効かず、`-race` 付きの全テストを commit のたびにやり直すことになるため。
- **合わせて更新するもの:** `CLAUDE.md` の「Commands」、pre-commit の設定、`TestPreCommitGoTestMatchesMakeTest`、`make doc-guard` のフラグの固定（`TestMakeDocGuardTargets`）、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の `build-checks-failed` の行。理由: フラグと値を書いた箇所を実装と一致させるため。

**要件定義の際に決めたこと（2026-12-07）:**

- **進め方:** 通常の進め方（`full`）で進める。人が推奨のとおりに選んだ。理由: 本タスクは `fixprguard` の定数を変え、エージェントに返す信頼できないテキストの量を 8 KiB から 32 KiB に増やす。これが開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に影響するかは判断に迷う。さらに、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定（`-v` 付きでの統一）を変える。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** 簡易な進め方の除外に当たると判断した。[requirements_process.md](../../dev/conventions/requirements_process.md)「Simple Process」の「Excluded changes」は、`fixprguard` の変更を開発ツールの信頼の境界を変える変更の例に挙げ、迷うときは除外と判断するとしているためである。人はこの判断を覆していない。ADR: なし。
- **`-v` を外す範囲:** `make test` の 1 つ目の `go test`、pre-commit の `go-test` フック、`make doc-guard`、`make test-product`、`make test-dev` の 5 つから `-v` を外し、`-tags test -race` にそろえる。理由: 後の 4 つは [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定で `make test` の 1 つ目の `go test` と同じフラグに固定されている。そろえたままにすれば、キャッシュの共有が保たれるためである。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する（採らなかった案だった「`-v` なしでの統一」を決定にするので、既存の ADR の決定の変更に当たる）。
- **`-v` を残すターゲット:** `make test-parse-norace` と `make readme-sync-check` は `-v` を残す。理由: どちらも `-run` で 1〜2 個のテストだけを走らせるので出力が小さく、末尾から失敗箇所が押し出されない。また `make readme-sync-check` は `-v` の出す `--- PASS`・`--- SKIP` の行でテストが走ったことを確かめている（`Makefile:166-169`）。どちらも `make test` の 1 つ目の `go test` とキャッシュを共有する対象ではない。ADR: なし（変更しない範囲の確認であり、このタスクの中で閉じる）。
- **末尾の上限の値:** `maxBuildOutputTail` を 8 KiB から 32 KiB（32,768 バイト）にする。人が推奨のとおりに選んだ。理由: `-v` なしでは、失敗したパッケージより後ろの出力は 1 パッケージ 1 行である。全パッケージの行を合わせても 4,850 バイトだった（§1 の背景の計測）。32 KiB なら、失敗したパッケージ自身の出力（race の報告や表のテストの差分）に約 27 KiB を残せる。16 KiB では約 11 KiB しか残らない。一方、`/fixpr` のエージェントの文脈に入る量は約 8k トークンにとどまる。ADR: なし（`fixprguard` の中の 1 つの定数の値で、ほかのタスクや構成要素を縛らない）。
- **全出力をファイルに保存する補足案（範囲外）:** 全出力を本人だけが読めるファイル（`internal/privatefile`）として実行ごとのディレクトリに保存し、`finish` がそのパスを返す案（issue #1356 の補足案）は、このタスクでは扱わない。人が推奨のとおりに選んだ。理由: `-v` を外すだけで #1352 の問題は解消する見込みである。補足案は `finish` の出力に新しいメンバーを足すので契約が変わり、ファイルの置き場所・消し方も決める必要がある。足りないと分かったときに別の issue で扱う。ADR: なし（範囲の選択はこのタスクの中で閉じる）。
- **プロトコル番号:** `fixprguard` のプロトコル番号は上げず、`origin/main` の値（作成時点で `internal/fixprguard/types.go:21` の `10`）を保つ。人が推奨のとおりに選んだ。理由: 変えるのは返す出力の量の上限だけで、サブコマンド・フラグ・JSON の出力の形・終了コード・範囲の規則は変えない。また、`.claude/commands/fixpr.md` は `output` の大きさに依存していない（`.claude/commands/fixpr.md:1054-1057` は、`stage` と `output` が示すことを報告し、`output` をデータとして読むとだけ定める）。ADR: なし（既存のプロトコル番号の規則をそのまま当てはめる判断である）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- `fixprguard finish` が `make test` の失敗で止まったとき、返す `output` に失敗したテストの行と失敗したパッケージの行が残るようにする。
- `make test` と、それにそろえる実行経路の間で、Go のビルドキャッシュとテスト結果キャッシュの共有を保つ。
- フラグと上限の値を書いた文書（`CLAUDE.md`、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md)、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）を実装と一致させる。

### 2.2. スコープ (In Scope)

- `make test` の 1 つ目の `go test`、pre-commit の `go-test` フック、`make doc-guard`、`make test-product`、`make test-dev` からの `-v` の削除と、フラグの一致を確かめる既存のガードのテストの期待値の更新（F-001）。
- `fixprguard finish` が返す出力の末尾の上限を 32 KiB にすること（F-002）。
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
- **`fmt`・`lint` の段の出力:** 変えない。理由: 出力が小さく、末尾から失敗箇所が押し出される問題が起きていないため（issue #1356）。上限の値は 3 つの段に共通なので、`fmt`・`lint` の段で返す量の上限も 32 KiB になる。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: テストの実行経路から `-v` を外す

`make test` の 1 つ目の `go test` と、それと同じフラグで走らせる 4 つの実行経路から `-v` を外す。そろえているフラグの一致は、既存のガードのテストが引き続き確かめる。

**Acceptance Criteria**:

- **AC-01**: `make test` の 1 つ目の `go test` コマンドは `go test -tags test -race ./...` である。`make test` は、その後に `make test-parse-norace` を今までどおり走らせる。
- **AC-02**: pre-commit の `go-test` フックの `entry` は `tools/without-git-exec-path.sh go test -tags test -race ./...` である。
- **AC-03**: `make doc-guard`・`make test-product`・`make test-dev` が走らせる `go test` のフラグは、`make test` の 1 つ目の `go test` コマンドのフラグ（`-tags test -race`）と一致する。
- **AC-04**: `Makefile` と `.pre-commit-config.yaml` の差分は、次の 2 つに限られる。
  - `make test` の 1 つ目の `go test`、`make test-product`、`make test-dev`、`make doc-guard` の各レシピと、pre-commit の `go-test` フックの `entry`、合わせて 5 か所から `-v` を除くこと。
  - それに伴って、フラグや出力を説明するコメントを直すこと。
- **AC-05**: フラグの一致を確かめる既存のガードのテスト（`TestPreCommitGoTestMatchesMakeTest`・`TestMakeDocGuardTargets`・`internal/devguard/product_dev_targets_test.go` の検査）は、新しいフラグで通る。その差分は、期待するフラグの値から `-v` を除くことと、それに伴うコメントの直しに限られる。確かめる項目は減らさない。
- **AC-06**: `make test` が通った直後に、ファイルを変えずに、同じシェルから同じ `PATH` で `go test -tags test -race ./...` を走らせると、テストを持つすべてのパッケージの結果が `(cached)` になる。

#### F-002: `finish` が返す出力の末尾を 32 KiB にする

`fixprguard finish` が `build-checks-failed` で返す `output` の大きさの上限を 8 KiB から 32 KiB にする。出力の形と、出力を信頼できないテキストとして返す契約は変えない。

**Acceptance Criteria**:

- **AC-07**: `finish` が走らせた make のターゲットが失敗したとき、`output` は、そのターゲットの標準出力と標準エラー出力をこの順に連結したものの末尾 32,768 バイトを区切りのブロックにしたものである。連結したものが 32,768 バイト以下なら、その全体を区切りのブロックにしたものである。
- **AC-08**: `build-checks-failed` の出力の形は変わらない。標準出力の JSON の `stop` は `build-checks-failed` で、`stage`（`fmt`・`test`・`lint`）と区切りのブロックの `output` を持つ。make を起動できなかったとき、または出力が 64 MiB の上限を超えたときに `output` を持たない振る舞いと、終了コードも変わらない。
- **AC-09**: `fixprguard` のプロトコル番号は `origin/main` の値（作成時点で `10`）のままである。`.claude/commands/fixpr.md` と `.claude/commands/runpr.md` に差分はない。
- **AC-10**: 実装の後のリポジトリで、`go list ./...` が最初に挙げるテストを持つパッケージのテストを 1 つだけ失敗させ、ほかのテストはすべて通る状態で `make test` を走らせる。失敗させるテストは、`t.Error` を 1 回呼ぶだけのものとする。このとき、`make test` の標準出力と標準エラー出力をこの順に連結したものの末尾 32,768 バイトに、失敗したテストの `--- FAIL: <テスト名>` の行と、失敗したパッケージの `FAIL` の行（`FAIL` とタブとパッケージのインポートパス）の両方が含まれる。

#### F-003: 文書を実装に合わせる

フラグと上限の値を書いた文書を、F-001・F-002 の実装と一致させる。

**Acceptance Criteria**:

- **AC-11**: [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の `build-checks-failed` の行は、`output` が出力の末尾 32 KiB を区切りのブロックにしたものであると書く。ガイドの差分は、この行の上限の値を 8 KiB から 32 KiB に変えることに限られる。
- **AC-12**: `CLAUDE.md` の差分は、`make test` の 1 つ目の `go test` コマンドとそれにそろえるフラグを書いた箇所（「Test Commands」の `make test-product` の項と pre-commit の `go-test` フックの項、「Development Notes」の pre-commit の `go test` の記述）から、`-v` を除くことに限られる。
- **AC-13**: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) は、次の 4 点を満たす。
  - 「決定」は、テストの実行経路のフラグとして `-v` なしの `-tags test -race` を書き、`-v` を外した理由を書く。
  - 「採らなかった案」は、`-v` を付けたままでの統一と、issue #1356 で採らなかった 2 つの案（出力からの失敗箇所の抽出、`finish` だけの別ターゲット）を、それぞれの理由とともに挙げる。「`make test` からの `-v` 削除による `-v` なし統一」の項は、決定になったので「採らなかった案」に残さない。
  - 「経緯」は、この変更の項を本書へのリンクとともに持つ。
  - ADR の規約（[adr.md](../../dev/conventions/adr.md)）の形に従う。

### 3.2. 信頼できない入力の境界 (Untrusted Input Boundaries)

本タスクで扱う信頼できない入力は、`finish` が走らせる make のターゲットの出力である。これは、ラウンドが変えたかもしれないコードを実行した結果である。

- **受け付ける形:** 任意のバイト列。`finish` は出力の中身を解析せず、中身で振る舞いを選ばない（issue #1356 で決めたこと）。
- **大きさの上限:** 既存の 64 MiB の上限（`cmd/fixprguard/main.go:46-49` の `makeMaxOutput`）は変えない。返すのは連結の末尾 32,768 バイトだけである（AC-07）。
- **拒否:** 新しい拒否の理由と番兵のエラーは足さない。区切りのブロックを作れないときの既存の扱い（`build-checks-failed` で `output` を持たない）は変えない（AC-08）。
- **返し方:** 区切りのブロック（`BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだもの）で返す既存の契約を変えない（AC-07・AC-08）。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- `-v` を外しても、テストの実行時間は変わらない。出力が減るだけである。
- 変更の後、最初の `make test` と pre-commit の `go-test` フックは、`-v` 付きで作られたテスト結果キャッシュを使えないので、1 回だけ全パッケージを走らせ直す。その後は、`make test` と同じシェルから走らせた実行経路の間で、今と同じようにキャッシュを共有する（AC-06）。

### 4.2. セキュリティ (Security)

- **`docs/dev/security.md` の適用:** N/A。本タスクは開発ツールのフラグと `fixprguard` の 1 つの定数の変更である。`yt-dlp` の起動、API キーの扱い、キャッシュの読み書き、LLM API との通信、プロンプトや記事への信頼できないテキストの埋め込みのいずれにも当たらない。
- **開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）:** `finish` がエージェントに返す信頼できないテキストの量の上限が、8 KiB から 32 KiB に増える。次の守りは変えない。
  - 出力を区切りのブロックで返すこと（AC-07・AC-08）。
  - `/fixpr` が `output` をデータとして読む規則（`.claude/commands/fixpr.md:1054-1057`、R6）（AC-09）。
  - 出力の中身で振る舞いを選ばないこと（§3.2）。
- **残余リスク:** 区切りのブロックの中の文は、エージェントへの指示に見える文を含みうる。量が増えれば、そうした文を含む余地も増える。これは区切りのブロックと `/fixpr` の読み方の規則で扱う既存のリスクであり、本タスクは守りの仕組みを変えない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- `-v` を外しても、テストの合否と終了コードは変わらない。失敗したテストの出力（`t.Log` を含む）は、`-v` がなくても `go test` が出力する。

### 4.4. 互換性 (Compatibility)

- `fixprguard` の CLI の契約（サブコマンド・フラグ・JSON の出力の形・終了コード・プロトコル番号）を変えない（AC-08・AC-09）。
- 実装 PR のマージの後、利用者は最新の `main` から `make install-fixprguard` で入れ直すまで、8 KiB の上限のバイナリを使い続ける。プロトコル番号を上げないので、古いバイナリも新しい文書の `--protocol` を受け付ける。これは振る舞いを損なわない。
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
- **テスト結果キャッシュ:** Go が、フラグ・環境変数・読んだファイルなどを鍵に、パッケージのテストの結果を保存して再利用する仕組み。鍵が一致すると、そのパッケージの結果は `(cached)` と表示される。
- 用語は [translation_glossary.md](../../translation_glossary.md) と統一する。
