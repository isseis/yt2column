# 設計書：製品側と開発側のテストの分離

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本書は [01_requirements.md](01_requirements.md) の設計である。用語（起点、製品側と開発側のパッケージ、製品側だけのパッケージ、開発側だけのパッケージ、共有のパッケージ、テストの補助のパッケージ、スクリプトのテスト、文書ガード）は要件定義書の §6 のとおりに使う。規則 R1〜R7 は要件定義書の F-001 の表を指す。コードの位置は `origin/main`（`4d6e3a00`）で確かめた。

## 1. 設計の全体像

### 1.1. 設計原則

- **分類は実際の依存から求める:** 各テストのジョブが走る条件は、そのジョブのパッケージのテストのビルドの依存（`go list -deps -test -tags test`）から毎回求める。製品側と開発側の境界が崩れても、走らせるべきテストを走らせない誤りにはならず、片側だけを走らせられる PR が減るだけになる。境界は別のテストで守る（3.9）。
- **判定はテストのある Go に置く:** 規則の表、上限、失敗の扱いを、テストのある Go の 1 か所（`internal/testsplit`）に置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。CI の分類、make のターゲット、`internal/ciskip` の非コードの規則は、どれもここを使う。
- **判定できないときは両方を走らせる:** 入力が読めない、形が違う、上限を超える、`go list` が失敗するときは、`check-changes` を失敗させずに、両方の側のテストのジョブと lint のジョブを走らせる（AC-07）。
- **起点と共有のパッケージは宣言する:** 製品側の起点と、共有のパッケージになってよいものを Go のコードで宣言する。開発側の起点は「`cmd/` の下の製品側の起点でないすべてのコマンド」と、宣言した開発側のテストのパッケージである。求めた共有のパッケージが宣言と食い違えば、テストが失敗する（3.9）。
- **側の外を読むテストは `doc-guard` で走らせる:** 自分の側のパッケージのディレクトリの外で、R1・R3・R7（開発側だけのパッケージでは R2 も）でないファイルを読むテストは、すべての PR で走る `doc-guard` のパッケージに置く（AC-25）。

### 1.2. 設計の際に決めたこと（2026-11-30）

- **分類を Go の新しい開発ツール `testsplit` に置く:** `cmd/testsplit` と `internal/testsplit` の組を作る。CI の `check-changes` は `go run ./cmd/testsplit` で呼び、make のターゲットも実行のたびにビルドして呼ぶ。つまり、CI 専用ツールと都度ビルド型ツール（[dev_tools.md](../../dev/conventions/dev_tools.md) の「Kinds of tools」）を兼ねる。起点の一覧と規則の表はここに 1 か所だけ置き、`internal/ciskip` は非コードの規則をここから取り込む。7 つの規則の順序、名前の変更の両方の名前、上限、失敗の扱いを、テストのある 1 か所で守るためである。シェルスクリプト（`extension/scripts/` と同じ形）にすると、`internal/ciskip`（Go）と規則が二重になる。`cmd/ciskip` のサブコマンドにすると、文書だけのコミットのスキップと通常の分類が 1 つのツールに混ざる。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) を更新する。
- **側の外を読むテストは、そのパッケージを `doc-guard` に加えて走らせる:** `internal/config` の `TestEnvAccessConfined`（モジュールのすべての Go のファイルを読む）と、`internal/coveragecompare` の `TestExtTestGlobMatchesPackageJSON`（`extension/package.json` を読む）は、動かさない。2 つのパッケージを `DOC_GUARD_PKGS` に加える。テストを移すと、AC-27・AC-28 の手間が増える。しかも `TestExtTestGlobMatchesPackageJSON` はパッケージの内部の値を使うので、移すには値を公開する必要がある。加える費用は、手元の計測で `doc-guard` の約 6 秒（`internal/config` 約 1 秒、`internal/coveragecompare` 約 5 秒）である。今後も、側の外を読むテストは `doc-guard` のパッケージに置く規則にする。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) と [ADR-0016](../../dev/adr/0016-document-test-policy.md) を更新する。
- **製品側と開発側の境界は、`go list` で確かめるテストを `doc-guard` で走らせて守る:** 開発側の文書ガードのパッケージ（`internal/devguard`、3.7）に、`internal/testsplit` で側を求めて確かめるテストを置く。確かめるのは 3 つである。各ジョブのパッケージのテストが相手の側だけのパッケージを取り込まないこと、どのパッケージもちょうど一方のジョブにあること（AC-13）、求めた共有のパッケージが宣言と一致することである。`.golangci.yml` の `depguard` にパッケージの一覧を固定で書く案は、一覧を手で保つ必要があり、依存が変わったときに一覧が古いまま通りうる。守らない案は、片側だけを走らせられる PR が気付かれずに減りうる。人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) を更新する。
- **ジョブの名前を `Test (product)` と `Test (dev)` にする:** 設計の時点で、GitHub のルールセットとブランチの保護を `gh api` で読んだ（人の承認を得た読み取り）。ルールセットは 3 つ（`Restrict branch creation/updates`・`Task/ADR numreserve`・`main`）で、どれも `required_status_checks` の規則を持たない。`main` にブランチの保護はない（HTTP 404）。そのため、ジョブの名前を変えても、必須のステータスチェックでマージが止まることはない（H-03）。名前に依存する場所はリポジトリの中の `internal/ciskip`（3.5）だけである。ADR: なし（ジョブの表示名の選択はこのタスクの中で閉じる）。
- **フィクスチャを確かめるテストをスクリプトのテストに含める（要件の変更）:** `cmd/yt2column/fixture_snapshot_test.go` の `TestFixtureSnapshotsMatchRebuilt` と `TestGitFixtureDisablesAutoMaintenance` は、スクリプトのテストが共有する git のフィクスチャを確かめる。スクリプトは走らせないので、承認済みの §6 の「スクリプトのテスト」に当たらない。その場合、AC-26 によって `doc-guard` に残す必要がある。しかし、2 つが使うフィクスチャの組み立ては `review_records_test.go` などにあり、スクリプトのテストと一緒に `doc-guard` の外へ移る。`doc-guard` に残すには、組み立ての部分を補助のパッケージへ切り出す大きなリファクタリングが要る。読む文書は `.claude/` の下（`_context.md`・`local-cli-review.md`）だけなので、R2 で開発側のジョブが走れば足りる。そこで、§6 の定めに「スクリプトのテストが使うフィクスチャを確かめるテスト」を加える。これは要件の決定の変更なので、本 PR で `01_requirements.md` を `draft` に戻す。人がこの推奨のとおりに選んだ。ADR: [ADR-0016](../../dev/adr/0016-document-test-policy.md) を更新する（例外の範囲を広げるため）。
- **`make test-ci` を消し、カバレッジのプロファイルを出さない:** CI は製品側と開発側の CI 用のターゲットを呼ぶ。`make test-ci` を使う場所は CI の `Test` ジョブ（`.github/workflows/ci.yml:166`）だけで、ほかに呼ぶ場所がなくなる。`coverage.out` を読む手順もない。CI のログに合計のカバレッジを出すだけで、ほかには使っていない。カバレッジを比べる確かめは `make coverage-compare` が行う。ADR: なし（ターゲットの整理で、ADR-0057 の決定の内側にある）。
- **製品側の手元用のターゲットは `make test-parse-norace` を呼ぶ:** `make test` と同じく、`-race` 付きの実行の後に、レシピの中から呼ぶ（H-06）。時間の判定は `-race` なしの実行だけで行うので（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）、手元で製品側だけを確かめるときにも判定を抜かさないためである。ADR: なし（ADR-0038 の決定のとおりである）。
- **消したパッケージのディレクトリは、変更の前のツリーで `.go` のファイルがあったディレクトリから求める:** R3 は、変更の前にパッケージだったディレクトリを要する。正確に求めるには、変更の前のツリーを取り出して `go list` を走らせる必要があり、CI の時間が増える。そこで、`git ls-tree` で読める、変更の前のツリーで `.go` のファイルを直下に持つディレクトリを、変更の前のパッケージのディレクトリとみなす。Go がパッケージとしないディレクトリ（パスの要素が `.` か `_` で始まるもの、`testdata`）は除く。この近似は、パッケージでなかったディレクトリも含めうるが、含めた分は両方の側を走らせる方へ倒れるので、テストの押し漏れは生まない。ADR: なし（R3 の求め方で、ADR-0057 の決定の内側にある）。

### 1.3. 概念モデル

矢印 A → B は「A から B を求める」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    ROOTS[("起点の宣言<br>（internal/testsplit）")]
    GOLIST[("go list の出力")]
    SIDES["製品側と開発側のパッケージ"]
    JOBS["各ジョブのパッケージの一覧"]
    TRIG["各ジョブを走らせるディレクトリ"]
    DIFF[("変更したファイルの一覧")]
    PKGDIRS["パッケージのディレクトリ<br>（HEAD・消したもの）"]
    RULES["規則 R1〜R7"]
    RESULT[("走らせるジョブ")]

    ROOTS --> SIDES
    GOLIST --> SIDES
    SIDES --> JOBS
    JOBS --> TRIG
    GOLIST --> PKGDIRS
    DIFF --> RULES
    PKGDIRS --> RULES
    TRIG --> RULES
    RULES --> RESULT

    class ROOTS,GOLIST,DIFF,RESULT data
    class SIDES,JOBS,TRIG,PKGDIRS,RULES newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["本タスクで足す概念"]
    end
    class L1 data
    class L2 newpkg
```

- **各ジョブのパッケージの一覧:** `go list -tags test ./...` が列挙するパッケージを、製品側のジョブと開発側のジョブに 1 つずつ割り当てたものである（3.2）。
- **各ジョブを走らせるディレクトリ:** 各ジョブのパッケージの一覧のテストのビルドの依存に含まれる、モジュールのパッケージのディレクトリである。製品側のジョブには、`GOOS=js GOARCH=wasm` でだけビルドされるパッケージのディレクトリも加える（R4）。

## 2. システム構成

### 2.1. 全体の構成

矢印 A → B は「A が B を呼ぶか、B に値を渡す」を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CC["check-changes"]
    TS["cmd/testsplit classify"]
    WD["wasm-dep-dirs.sh"]
    HE["has-extension-changes.sh"]
    CS["cmd/ciskip"]
    PD[("パッケージのディレクトリの一覧<br>（HEAD・消したもの）")]
    TP["Test (product)"]
    TD2["Test (dev)"]
    LINT["Code Quality & Lint"]
    EXT["Browser extension"]
    DG["Documentation guard"]
    SS["Secret scan"]
    MK["make test-product-ci<br>make test-dev-ci"]
    PK["cmd/testsplit packages"]

    CC --> TS
    CC --> WD
    CC --> HE
    TS --> PD
    PD --> CS
    CC --> CS
    CC -->|"product"| TP
    CC -->|"dev"| TD2
    CC -->|"product または dev"| LINT
    CC -->|"extension"| EXT
    TP --> MK
    TD2 --> MK
    MK --> PK

    class PD data
    class WD,HE,EXT,DG,SS process
    class CC,CS,LINT,MK enhanced
    class TS,PK,TP,TD2 newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["変えないもの"]
        L3["変えるもの"]
        L4["新しいもの"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

- `doc-guard` と `secret-scan` は `check-changes` に依存せず、すべての PR で走る（AC-18）。
- 拡張のジョブの `if:` と `has-extension-changes.sh` は変えない（AC-10）。

### 2.2. コンポーネントの配置

矢印 A → B は「A のテストが B を取り込む」を表す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CLI["cmd/yt2column"]
    DG["internal/devguard"]
    DS["internal/devscripts"]
    TSP["internal/testsplit"]
    CSK["internal/ciskip"]
    DTU["internal/doctestutil"]
    SNAP["internal/snapshottest"]
    FPG["internal/fixprguard"]
    TN["internal/tasknaming"]

    CLI --> DTU
    DG --> DTU
    DG --> TSP
    DG --> FPG
    DG --> TN
    DS --> DTU
    DS --> SNAP
    CSK --> TSP

    class DTU,SNAP,FPG,TN process
    class CLI,CSK enhanced
    class DG,DS,TSP newpkg

    subgraph Legend["Legend"]
        L1["変えないもの"]
        L2["変えるもの"]
        L3["新しいもの"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

`internal/ciskip` → `internal/testsplit` だけは、テストのファイルでないコードの取り込みである。

| パッケージ | 側 | 走らせるジョブ | 役割 |
|---|---|---|---|
| `cmd/yt2column` | 製品側 | 製品側・`doc-guard` | CLI と製品のコードを動かすテストと、製品の文書を製品のコードの値と照合するテストだけを持つ（AC-23） |
| `internal/devguard`（新規） | 開発側の起点 | 開発側・`doc-guard` | `cmd/yt2column` から移す開発プロセスの文書ガードと、境界のテスト（3.9）。`_test.go` だけを持つ |
| `internal/devscripts`（新規） | 開発側の起点 | 開発側 | `cmd/yt2column` から移すスクリプトのテスト。`_test.go` と `testdata/` だけを持つ |
| `cmd/testsplit`・`internal/testsplit`（新規） | 開発側 | 開発側（ディレクトリは R1） | 起点の宣言、側とジョブの一覧の計算、変更の分類 |
| `internal/ciskip` | 開発側 | 開発側（ディレクトリは R1） | 非コードの規則を `internal/testsplit` から取り込み、パッケージのディレクトリの一覧を検証する |

- **`internal/` の直下に置く理由:** `cmd/yt2column` と同じ深さなので、移すテストが読む `../../` で始まる相対パスを直さずに済む。
- **`_test.go` だけを持つ理由:** `//go:build test` の `_test.go` でないファイル（例えば `test_helpers.go`）は、側を求めるビルドの依存に入る（§6）。そこで `internal/doctestutil` を取り込むと、`internal/doctestutil` が開発側のパッケージになり、`cmd/yt2column` のテストが開発側だけのパッケージを取り込むことになる。`_test.go` だけのパッケージは、`go list`・`go vet`・`go test` で扱える（設計の時点に一時的なパッケージを作り、`go list -tags test`・`go build ./...`・`go vet -tags test`・`go test -tags test` が通ることを確かめた）。今の `cmd/yt2column/test_helpers_bash.go` と `test_helpers_gitfixture.go` は、移すときに `_test.go` のファイルにする（AC-27 は関数の中身を制限するが、ファイルの名前は制限しない）。

### 2.3. データの流れ

`check-changes` の 1 回の実行を示す。

```mermaid
sequenceDiagram
    participant W as check-changes
    participant T as cmd/testsplit
    participant G as git
    participant L as go list
    participant E as extension scripts
    participant C as cmd/ciskip

    W->>T: classify --base origin/main --result-file R --pkg-dirs P --deleted-pkg-dirs D
    T->>G: merge-base、diff -z --no-renames --name-only
    T->>G: ls-tree（変更の前のツリー）
    T->>L: go list（HEAD のパッケージ、各ジョブの依存）
    T-->>W: R に product と dev、P と D に一覧、ログに理由
    W->>E: wasm-dep-dirs.sh、has-extension-changes.sh（今のまま）
    W->>C: --pkg-dirs P --deleted-pkg-dirs D ほか
    C-->>W: skip=true または skip=false
    W-->>W: has-product-changes、has-dev-changes、has-extension-changes を出力
```

## 3. コンポーネント設計

### 3.1. 起点と共有のパッケージの宣言（`internal/testsplit`）

宣言は `internal/testsplit` の Go のコードに 1 か所だけ置く（H-02）。

```go
// Declared roots and shared packages, as module-relative import paths.
var (
	// ProductRoots are the product commands built for the host.
	ProductRoots []string // "cmd/yt2column", "cmd/yt2column-extjob"
	// ProductWasmRoots are the product commands built for js/wasm.
	ProductWasmRoots []string // "cmd/yt2column-wasm", "cmd/yt2column-wasm-dev"
	// DevTestPackages are the development-process test packages.
	DevTestPackages []string // "internal/devguard", "internal/devscripts"
	// SharedPackages are the packages allowed on both sides.
	SharedPackages []string
)
```

- **開発側の起点:** `go list ./cmd/...` が列挙するコマンドのうち `ProductRoots` と `ProductWasmRoots` にないものすべてと、`DevTestPackages` である。開発ツールのコマンドを足すときは、宣言を変えずに開発側に入る。タスク 0137 の `cmd/decide` も同じである。
- **製品のコマンドを足すとき:** `ProductRoots` か `ProductWasmRoots` に加える。加え忘れると、そのコマンドが開発側の起点になり、それが取り込む製品のパッケージが共有のパッケージになる。求めた共有のパッケージが `SharedPackages` と食い違うので、境界のテスト（3.9）が失敗して気付ける（H-02）。
- **`SharedPackages` の値:** 設計の時点に求めた共有のパッケージは `internal/cachelock`・`internal/signalrun`・`internal/snapshottest`・`internal/strictjson` の 4 つである（`go list -tags test -deps`、`4d6e3a00`）。移動の後に `internal/devscripts` が `internal/snapshottest` を取り込んでも、`internal/snapshottest` はすでに共有のパッケージなので変わらない。移動の後の値は実装で求め直し、宣言と一致させる。

### 3.2. 側とジョブのパッケージの一覧の求め方

`internal/testsplit` は、次の順に求める。どの `go list` も `-e` を付けず、失敗をそのまま失敗として返す（`extension/scripts/wasm-dep-dirs.sh` と同じ理由である）。

1. **製品側のパッケージ:** `go list -tags test -deps <ProductRoots>` と `GOOS=js GOARCH=wasm go list -tags test -deps <ProductWasmRoots>` のうち、モジュールのパッケージである。
2. **開発側のパッケージ:** `go list -tags test -deps <開発側の起点>` のうち、モジュールのパッケージである。
3. **すべてのパッケージ:** `go list -tags test ./...` が列挙するものである。`GOOS=js GOARCH=wasm` でだけビルドされるパッケージ（今は `cmd/yt2column-wasm`・`internal/extjob/jsmodule`）は含まない（AC-13）。
4. **ジョブへの割り当て:**
   - 製品側だけのパッケージは製品側のジョブに入れる。開発側だけのパッケージは開発側のジョブに入れる。
   - 共有のパッケージとテストの補助のパッケージは、テストのビルドの依存（`go list -tags test -deps -test <P>`）で決める。製品側だけのパッケージを含めば製品側のジョブ、含まず開発側だけのパッケージを含めば開発側のジョブ、どちらも含まなければ製品側のジョブに入れる。
   - 両方を含むパッケージも製品側のジョブに入れる。この場合も分類は正しい（下の「割り当てと正しさ」）。ただし、境界のテスト（3.9）が失敗する。
5. **各ジョブを走らせるディレクトリ:** 各ジョブのパッケージの一覧について、`go list -tags test -deps -test` の結果のうちモジュールのパッケージのディレクトリを集めたものである。製品側のジョブには、`GOOS=js GOARCH=wasm` でだけビルドされるパッケージのディレクトリも加える。

**割り当てと正しさ:** どのパッケージも、自分のジョブのテストのビルドの依存に入る。そのため、各ジョブを走らせるディレクトリは、そのジョブのテストのビルドが依存するパッケージのディレクトリを過不足なく含む。割り当ての規則は、どのジョブがどれだけ走るかを変えるだけで、AC-01 の正しさを変えない。

**設計の時点の割り当て（`4d6e3a00`、移動の前）:**

| パッケージ | 割り当て | 理由 |
|---|---|---|
| `internal/cachelock` | 製品側 | テストが `internal/ytdlpsource`（製品側だけ）を取り込む（H-08） |
| `internal/signalrun`・`internal/snapshottest`・`internal/strictjson` | 製品側 | テストがどちらの側だけのパッケージも取り込まない |
| `internal/doctestutil`・`internal/godepstest`・`internal/udstest` | 製品側 | 同上 |
| `internal/llm/claude/testutil`・`internal/llm/openai/testutil`・`internal/pricing/testutil`・`internal/publisher/testutil`・`internal/writer/testutil` | 製品側 | テストが製品側だけのパッケージを取り込む |

**AC-16・AC-17 を満たすための既存のテストの直し（H-08）:** 設計の時点に、テストのビルドで相手の側だけのパッケージを取り込む製品側のパッケージは 2 つあった。開発側のパッケージで製品側だけのパッケージを取り込むものはなかった（`go list -tags test -deps -test` を各パッケージで比べた、`4d6e3a00`）。

- **`cmd/yt2column`:** `adr_test.go`・`tasks_test.go`（`internal/tasknaming`）と `fixpr_docs_test.go`・`review_mention_docs_test.go`（`internal/fixprguard`。それを通して `internal/cmdrunner`・`internal/ghci`）である。どれも `internal/devguard` へ移すテストなので、移動で解消する。
- **`internal/llm/devfake`:** `deps_test.go:12` が `internal/privatefile` を取り込む。禁止の依存のパッケージのパスを、型（`reflect.TypeFor[privatefile.UnsafeError]().PkgPath()`）から得るためだけである。テストを移さず、パスを文字列で書いて取り込みを除く。改名で何も名指さなくなる危険が残るので、`internal/godepstest` に、禁止のパターンがモジュールのパッケージを 1 つ以上名指すことを確かめる働きを加える。今の `godepstest.Check` は、禁止のパターンが何も名指さなくても通る。

### 3.3. 変更の分類

`internal/testsplit` は、変更したファイルの 1 つ 1 つに R1〜R7 のどれか 1 つを当てる。

```go
// Rule is the row of the classification table a changed path matched.
type Rule int

const (
	RuleUnset      Rule = iota // never returned for a classified path
	RuleBoth                   // R1: classifier files and build configuration
	RuleClaude                 // R2: under .claude/
	RuleDeletedPkg             // R3: under a package directory the change removed
	RulePackage                // R4: under a package directory at HEAD
	RuleExtension              // R5: under extension/
	RuleNonCode                // R6: non-code
	RuleOther                  // R7: anything else
)

// Layout is what the classification needs besides the path.
type Layout struct {
	// unexported: HEAD package directories, deleted package directories,
	// the directories that trigger each job, and the js/wasm-only directories.
}

// Jobs is the set of Go test jobs a change needs.
type Jobs struct {
	Product bool
	Dev     bool
}
```

- **R1 のファイル:** ディレクトリの `cmd/testsplit/`・`internal/testsplit/`・`cmd/ciskip/`・`internal/ciskip/` の下、`extension/scripts/wasm-dep-dirs.sh`・`extension/scripts/has-extension-changes.sh`、`go.mod`・`go.sum`・`Makefile`・`.golangci.yml`・`.pre-commit-config.yaml`、`.github/workflows/` の下である。`internal/ciskip` を含めるのは、`check-changes` が呼び、スキップの誤りが重いジョブを省きうるためである。
- **パッケージのディレクトリの比べ方:** パスと、`/` で終わるディレクトリを、バイト列の前方一致で比べる（AC-01 の「ディレクトリの境界」）。R3 と R4 は、パスを含むディレクトリのうち最も深いものを選ぶ。パスを正規化しない（§4.2）。
- **`.go` のファイルを持つが、どの `go list` も列挙しないディレクトリ:** 例えば、ホストでも `js/wasm` でもビルドされないパッケージのディレクトリである。R4 に当たらず、R5〜R7 で分類される。`.md` でなければ R7 で両方を走らせ、押し漏れを生まない。`.md` は R6 で走らせないが、今は該当するディレクトリがない（`go list -tags test ./...` と `GOOS=js GOARCH=wasm go list -tags test ./...` と `go list -tags integration ./...` の和が、`.go` のファイルを持つディレクトリをすべて覆うことを、境界のテスト（3.9）で確かめる）。
- **ジョブの決め方:** R1・R3・R7 は両方の側である。R2 は開発側である。R4 は、パスが属するパッケージのディレクトリを走らせるディレクトリに持つジョブ（両方のこともある）である。R5・R6 はどちらでもない。lint のジョブは、どちらかの側が走るときに走る。

### 3.4. `testsplit` のコマンドの契約

`cmd/testsplit` は 2 つのサブコマンドを持つ。

- **`testsplit classify --base <rev> --result-file <path> --pkg-dirs <path> --deleted-pkg-dirs <path>`:** `check-changes` 専用である。
  - **入力:** `git merge-base <rev> HEAD` を変更の前とし、`git -c core.quotePath=false diff -z --no-renames --name-only <merge-base> HEAD --` で変更したファイルの一覧を読む。今の通常の分類の `origin/main...HEAD` と同じ範囲である。git は `internal/cmdrunner` の `GitHardening` を付けて起動する。
  - **結果のファイル:** `product=true\ndev=true\n` の形の 2 行を、ちょうどこの順で書く（値は `true` か `false`）。
  - **パッケージのディレクトリの一覧:** `--pkg-dirs` に HEAD のパッケージのディレクトリを、`--deleted-pkg-dirs` に消したパッケージのディレクトリを書く。どちらも、リポジトリのルートからの相対のディレクトリを `/` で終え、1 行に 1 つずつ、辞書順に並べる。
  - **ログ（標準出力）:** 1 行目に、両方を走らせたかどうかとその理由を書く（例: `testsplit: product=true dev=true reason=go-list-failed`）。続けて、変更したファイルごとに規則とパスを 1 行で書く。パスは Go の `%q` の形で書き、制御文字がログの行を壊さないようにする。行の数には上限（1,000 行）を設け、超えた分は件数だけを書く。
  - **終了コード:** 分類を終えたときは、両方を走らせる場合も含めて `0` である。`2` は、引数を読めないときと、結果のファイルか一覧のファイルを書けないときだけで、標準エラーに固定の 1 行を書く。
- **`testsplit packages product|dev`:** make のターゲット専用である。そのジョブのパッケージの一覧を、`./` で始まるパターン（例: `./internal/writer`）の形で 1 行に 1 つ、辞書順に書く。`go list` が失敗したとき、一覧が空のときは、何も書かずに `1` で終わる。

**一覧のファイルと結果のファイルの値:** パッケージのディレクトリの一覧は、ciskip との間の契約である。辞書順に並べるのは、同じ入力に同じ出力を返すためである。

### 3.5. CI のワークフロー

`.github/workflows/ci.yml` の変更は次のとおりである。

- **`check-changes` の「Classify changed files」の手順:**
  - 今の `grep` による分類（`.github/workflows/ci.yml:40-57`）を、`go run ./cmd/testsplit classify` に置き換える。
  - `go run` が `0` 以外で終わったとき、結果のファイルが `product=` と `dev=` の 2 行の形でないときは、両方を `true` にし、理由を 1 行でログに出す（AC-07）。
  - 拡張の分類の部分（`.github/workflows/ci.yml:59-80`）は変えない。
- **出力:** `has-code-changes` をやめ、`has-product-changes` と `has-dev-changes` を出す。`has-extension-changes` は今のままである。
- **「Finalize change classification」の手順:** ciskip を呼ぶ条件を「product・dev・extension のどれかが `true`」にし、`--pkg-dirs` と `--deleted-pkg-dirs` を渡す。ciskip が `skip=true` を書いたときは、3 つをすべて `false` にする。
- **テストのジョブ:** `test`（表示名 `Test`）を、`test-product`（表示名 `Test (product)`）と `test-dev`（表示名 `Test (dev)`）に分ける。
  - 製品側のジョブは、`make test-product-ci`・`make test-parse-norace`・`make build` を、この順に別々の手順で走らせる（AC-11）。
  - 開発側のジョブは、`make test-dev-ci` を走らせる（AC-12）。
  - どちらも、手順の前の checkout と Go のセットアップは今の `Test` ジョブと同じアクションと版を使う。
- **lint のジョブ:** `if:` を `needs.check-changes.outputs.has-product-changes == 'true' || needs.check-changes.outputs.has-dev-changes == 'true'` にする。`needs` は `check-changes` のままで、ほかの行は変えない（AC-14）。
- **権限:** 変えない（§4.2）。`testsplit` はネットワークを使わない。

**ジョブの名前に依存する場所（H-03）:** リポジトリの中では、`internal/ciskip/github.go:31-46` のジョブの表示名の一覧と、それを使う `internal/ciskip` のテストだけである。リポジトリの外の必須のステータスチェックはない（1.2）。`internal/ghci`（`mergepr`・`/runpr` の CI の確かめ）は、ワークフローの名前で束ねて結論を見るだけで、ジョブの名前を見ない（`internal/ghci/ghci.go`）。

### 3.6. `internal/ciskip` の変更（F-003）

変更は AC-22 の 3 つに限る。

- **非コードの規則（AC-19）:** `isNonCodePath`（`internal/ciskip/git.go:196-201`）を、`internal/testsplit` の分類で R6 に当たるかどうかに置き換える。分類には、下の 2 つの一覧から作った `Layout` を使う。R1・R5・R7 は非コードでないので、今と同じくスキップしない。
- **パッケージのディレクトリの一覧の入力と検証（AC-20）:**
  - `--pkg-dirs` と `--deleted-pkg-dirs` の 2 つの引数を足す。
  - 検証は、今の `validateDepDirsFile`（`internal/ciskip/git.go:109-146`）と同じ形に、§4.2 の追加の拒否を加えたものである。具体的には次を確かめる。
    - 普通のファイルである
    - 64 KiB 以下である
    - NUL も CR も含まない
    - 各行が `/` で終わる相対のディレクトリで、`/` で始まらず、`..` の要素を持たない
    - 同じ行が 2 度出ない
    - HEAD の一覧は空でない
  - 消した一覧は空でもよい。
  - 満たさないときは、新しい `Reason`（`ReasonPkgDirsFailed`、値 `pkg_dirs_failed`）でスキップしない。
- **親コミットのジョブの一覧（AC-21）:** `requiredJobNames`（`internal/ciskip/github.go:41-46`）の `Test` を、`Test (product)` と `Test (dev)` に置き換え、5 つにする。

`isNonCodePath` を置き換えると、[CLAUDE.md](../../../CLAUDE.md) の「Declare, don't infer」の `internal/ciskip` の例外の「the non-code path rule」の範囲が変わる。そこで、その例外と、`internal/testsplit` の新しい例外（§5.3）を、同じ PR で直す。

### 3.7. テストの移動（F-004、H-01）

`cmd/yt2column` のテストを、次の 3 つに分ける。テストの関数ごとの行き先と、パッケージのディレクトリの外で読むファイルは、付録 A にある。

- **`cmd/yt2column` に残すもの:** CLI と製品のコードを動かすテストと、製品の文書を製品のコードの値と照合するテストである。
  - `run_test.go`・`cost_test.go`・`token_test.go`・`outpath_test.go`・`signal_test.go`・`integration_env_test.go`・`integration_test.go`・`devdeps_test.go` を残す。
  - 製品の文書のガードも残す。`docs_test.go`・`readme_sync_test.go`・`readme_structure_test.go`・`extension_docs_test.go`・`devbuild_docs_test.go`・`output_layout_docs_test.go`・`store_listing_test.go`・`copied_transcript_docs_test.go` である。
  - `makefile_test.go` のうち、製品のターゲットを確かめる 6 つのテストを残す。
  - `docpaths_test.go` の `TestDocPathRefs` も残す。これは補助の関数の単体のテストで、その関数は製品の `TestReadmeLinks` も使う。
  - `TestMain` は残し、子のプロセスの振り分けとループバックの代理だけを持つ。
- **`internal/devguard` へ移すもの（`doc-guard` で走る）:** 開発プロセスの文書ガードである。
  - 次のファイルのテストを移す。`adr_test.go`・`tasks_test.go`・`settings_test.go`・`skills_docs_test.go`・`doc_guard_docs_test.go`・`fixpr_docs_test.go`・`review_mention_docs_test.go`・`git_env_test.go`・`deadcode_test.go`。
  - 一部だけを移すファイルもある。`docpaths_test.go` の `TestInstructionDocsIncludeSkills` と `TestInstructionDocPaths`、`makefile_test.go` の開発のターゲットを確かめる 6 つのテスト（`TestPreCommitGoTestMatchesMakeTest`・`TestMakeDocGuardTargets`・`TestMakeDocGuardOutput`・`TestCoverageCompareRecipes`・`TestCoverageCompareRecipeForwardsSignal`・`TestCoverageCompareDocumented`）である。
  - スクリプトのテストのファイルに同居する、スクリプトを走らせないテストも移す。呼び出しの箇所のガード（`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`）と、`review_records_test.go` の `TestRecordLinePrefixesDistinct`・`TestRecordCommitsCheckMention` である。後の 2 つは文書だけを読み、§6 のスクリプトのテストに当たらないので、AC-26 によって `doc-guard` に残す。
- **`internal/devscripts` へ移すもの（開発側のジョブだけで走る）:** §6 のスクリプトのテストである。
  - 移すのは、`review_records_test.go`（上の 3 つを除く）・`high_review_decision_test.go`（呼び出しの箇所のガードを除く）・`adr_candidates_docs_test.go`（同）・`cross_check_state_docs_test.go`・`harness_mapping_cases_test.go` である。
  - あわせて、本書で §6 に加えたフィクスチャを確かめるテスト（`fixture_snapshot_test.go`）と、補助の `test_helpers_bash.go`・`test_helpers_gitfixture.go`、`testdata/review_records/` を移す。
  - フィクスチャの写しを用意する部分（今の `TestMain` の `snapshottest` の部分、`cmd/yt2column/main_test.go:61-77`）は、`internal/devscripts` の新しい `TestMain` に置く。

**タスク 0137 の後の当てはめ（H-04）:** 実装は 0137 の後に始め、そのときのテストに §6 の定めを当てはめる。0137 の設計は、起動スクリプトのテストを `cmd/yt2column` に置く（[0137 設計書](../0137_decision_script_language/02_architecture.md) §3.7）。このテストは `.claude/` の下のスクリプトを走らせるので、`internal/devscripts` へ移す。0137 が `internal/decide` に置くテストは、開発側のパッケージのテストなので、`internal/decide` に置いたまま開発側のジョブで走る。

**2 つのパッケージが使う補助:** 付録 A の「補助」の表のとおり、2 つ以上のパッケージが使う補助の関数と変数がある（例: `repositoryRoot`、`codeSpanRE`、`allowlistedEnv`、`requireSerial`、`docPathRefs`）。次のどちらかで扱う。どちらにするかは、補助ごとに計画で決める。

- **写す:** 小さな補助は、それぞれのパッケージに写す。
- **補助のパッケージに置く:** `internal/doctestutil` などのテストの補助のパッケージに、公開して置く。このとき、その補助のパッケージは、どの側の `_test.go` でないファイルからも取り込まない。取り込むと、補助のパッケージがその側のパッケージになり、境界のテスト（3.9）が失敗する。
- **`cmd/yt2column/test_helpers.go` の補助:** このファイルは `internal/config`・`internal/llm` などの製品のパッケージを取り込むので、`internal/devguard` からは使わない。

**移動の確かめ（AC-27・AC-28）:** テストを移すコミットごとに、その親を BASE とする `make coverage-compare` を走らせる。移動の前後のテストの関数の対応は、計画で一時的なスクリプトとして確かめる。`TestMain` は、`cmd/yt2column` の関数が残り、`internal/devscripts` に新しい関数ができる。残る関数が名前の対応を満たすので、新しい関数は AC-27 の対応の外の追加である。

### 3.8. make のターゲット（F-005、H-05・H-06）

| ターゲット | 用途 | パッケージ | フラグ | 続けて走らせるもの |
|---|---|---|---|---|
| `test-product` | 手元 | `testsplit packages product` | `-tags test -race -v` | `make test-parse-norace` |
| `test-dev` | 手元 | `testsplit packages dev` | `-tags test -race -v` | なし |
| `test-product-ci` | CI の製品側のジョブ | `testsplit packages product` | `-tags test -race -count=1` | なし（`test-parse-norace` と `build` は CI の別の手順） |
| `test-dev-ci` | CI の開発側のジョブ | `testsplit packages dev` | `-tags test -race -count=1` | なし |

- **一覧の取り方:** 各レシピは、`go run ./cmd/testsplit packages <側>` の出力を一覧として使う。コマンドが `0` 以外で終わったら、`go test` を走らせずに `0` 以外で終わる（AC-31）。
- **`make test`:** レシピを変えない（AC-30）。
- **`make test-ci`:** 消す（1.2）。`.PHONY`・`clean` の `coverage.out`・`CLAUDE.md` の記述・フラグを固定するテストもあわせて直す。
- **フラグの固定（AC-32）:** `TestPreCommitGoTestMatchesMakeTest`（移動の後は `internal/devguard`）が今 `make test-ci` のフラグを固定している（`cmd/yt2column/makefile_test.go:448-480`）。これを、4 つのターゲットの `go test` の引数を `make -n` で読んで固定するように改める。`make -n` でも、`$(shell)` を使わずレシピの中で `go run` を呼ぶ形なら、`go run` は走らない。テストは、レシピがパッケージの一覧に `testsplit packages <側>` の出力を使うことを確かめる。

### 3.9. 境界のテスト（H-07）

`internal/devguard` に、`internal/testsplit` で実際のモジュールの側とジョブを求めて確かめるテストを置く。`doc-guard` で、すべての PR で走る。

- **境界:** 製品側のジョブの各パッケージのテストのビルドの依存が、開発側だけのパッケージを含まない。開発側のジョブの各パッケージのテストのビルドの依存が、製品側だけのパッケージを含まない。
- **分割（AC-13）:** `go list -tags test ./...` の各パッケージが、ちょうど一方のジョブの一覧にある。`.go` のファイルを持つディレクトリ（Go が無視するものを除く）が、3.3 の 3 つの `go list` の和に含まれる。
- **宣言との一致（H-02）:** 求めた共有のパッケージが `SharedPackages` と一致する。`cmd/` の下の各コマンドが、製品側の起点か開発側の起点のどちらかちょうど一方にある。
- **AC-16・AC-17 の例:** `internal/writer`・`internal/transcript`・`internal/ytdlpsource` のディレクトリが、開発側のジョブを走らせるディレクトリにない。`internal/chief`・`internal/privatefile` のディレクトリが、製品側のジョブを走らせるディレクトリにない。

このテストはモジュールのすべてのパッケージを読むので、`doc-guard` のパッケージに置く（1.1）。

### 3.10. `doc-guard` の対象（AC-26・AC-34）

`Makefile` の `DOC_GUARD_PKGS` を次のとおりにする。

- **加えるパッケージ:** `./internal/devguard`・`./internal/config`・`./internal/coveragecompare` を加える。
- **残すパッケージ:** `./cmd/yt2column` は、製品の文書ガードを持つので残す。

`internal/devscripts` は加えない（AC-25）。今 `doc-guard` が走らせるテストのうち、スクリプトのテストでないものは、`cmd/yt2column` に残るか `internal/devguard` に移るので、すべて走り続ける（AC-26）。

### 3.11. 文書と ADR の更新（F-006・F-007）

- **`CLAUDE.md`:** 次の箇所を直す。
  - 「Test Commands」に 4 つのターゲットの項目を足し、`make test-ci` の言及を消す（AC-33）。
  - 「Development Notes」の CI の説明（`Test` ジョブと非コードの範囲）を直す（AC-36）。
  - `TestGitIsNotXcrunStub in cmd/yt2column` などの、移すテストのパッケージを名指す箇所を直す（AC-35）。
  - 「Declare, don't infer」に `internal/testsplit` の例外を足し、`internal/ciskip` の例外の範囲を直す（§5.3）。
- **`docs/dev/conventions/dev_tools.md`:** CI 専用ツールと都度ビルド型ツールの一覧に `testsplit` を加える。
- **`docs/dev/conventions/package_reference.md`:** `internal/testsplit`・`cmd/testsplit`・`internal/devguard`・`internal/devscripts` の行を足す（AC-35）。
- **移すテストを名指すほかの文書:** 付録 A の「移したテストを名指す文書」のとおりに直す（AC-35）。タスクの文書は直さない。`.claude/commands/_lib/` のスクリプトのコメントがテストのファイルを名指すものは、タスク 0137 でスクリプトが消える前なら直す。
- **ADR:** 次のとおりに更新する。
  - **ADR-0057:** 本書で決めたことを加え、決定の下の食い違いの文を実装の後に消す（AC-37・AC-39）。
  - **ADR-0054・ADR-0038:** 要件の時点で更新済みである。決定の下の食い違いの文を実装の後に消す（AC-38・AC-39）。
  - **ADR-0016:** 本書でスクリプトのテストの範囲を広げ、側の外を読むテストを `doc-guard` に置くことを足した。決定の下の食い違いの文を実装の後に消す（AC-38・AC-39）。

### 3.12. コンポーネントの責務

| ファイル | 種類 | 責務 | 変更で直すテスト |
|---|---|---|---|
| `cmd/testsplit/main.go` | 新規 | 2 つのサブコマンドの引数を読み、`internal/testsplit` を呼び、結果と一覧と終了コードを書く | 新しいテスト |
| `internal/testsplit/`（`.go`） | 新規 | 起点の宣言、側とジョブの一覧、規則の表、パッケージのディレクトリと変更の一覧の読み取りと上限 | 新しいテスト |
| `internal/ciskip/git.go`・`ciskip.go`・`github.go` | 変更 | 3.6 のとおり | `internal/ciskip/git_test.go`（非コードの表）、`github_test.go`（ジョブの一覧）、`ciskip_test.go` |
| `cmd/ciskip/main.go` | 変更 | 2 つの引数を足す | `cmd/ciskip/main_test.go`、`internal/ciskip/workflow_pin_test.go`（フラグの一致） |
| `.github/workflows/ci.yml` | 変更 | 3.5 のとおり | `internal/ciskip/workflow_pin_test.go`（`TestCIWorkflowCheckChangesPin`・`TestCIWorkflowCheckStepExecution`）、`internal/transcript/makefile_test.go` の `TestCIRunsParseNorace`、`internal/ghci/workflows_test.go` |
| `Makefile` | 変更 | 4 つのターゲットを足し、`test-ci` を消し、`DOC_GUARD_PKGS` を直す | `TestPreCommitGoTestMatchesMakeTest`・`TestMakeDocGuardTargets`（`DOC_GUARD_PKGS` に `./cmd/yt2column` があることを確かめる、`cmd/yt2column/makefile_test.go:565`） |
| `internal/devguard/`（`_test.go`） | 新規 | 3.7 の文書ガードと 3.9 の境界のテスト | — |
| `internal/devscripts/`（`_test.go`・`testdata/`） | 新規 | 3.7 のスクリプトのテスト | — |
| `cmd/yt2column/` のテストのファイル | 変更・削除 | 3.7 のとおり | — |
| `internal/llm/devfake/deps_test.go` | 変更 | `internal/privatefile` の取り込みを除く（3.2） | 自身 |
| `internal/godepstest/godepstest.go` | 変更 | 禁止のパターンが何も名指さないときに失敗させる（3.2） | `internal/godepstest/godepstest_test.go` |
| `internal/doctestutil/` | 変更（必要なとき） | 2 つ以上のパッケージが使う補助（3.7） | 自身 |
| `CLAUDE.md`・`AGENTS.md`・`docs/dev/` の下・`.claude/` の下の文書 | 変更 | 3.11 のとおり | 文書ガード |

## 4. エラー処理の設計

`testsplit classify` は、失敗をエラーで返さず、理由を持つ「両方を走らせる」結果にする。理由は宣言した値の 1 つで、ログの 1 行目に出す。

```go
// Reason says why both Go sides run regardless of the changed files.
type Reason string

const (
	ReasonNone           Reason = ""                // classified from the paths
	ReasonDiffFailed     Reason = "diff-failed"     // git merge-base or diff failed, or its output is malformed
	ReasonDiffTooLarge   Reason = "diff-too-large"  // the list exceeds the size or count limit
	ReasonGoListFailed   Reason = "go-list-failed"  // a go list run failed or printed nothing
	ReasonGoListOutside  Reason = "go-list-outside" // go list printed a directory outside the repository
	ReasonGoListTooLarge Reason = "go-list-too-large"
	ReasonTreeFailed     Reason = "tree-failed"     // git ls-tree of the base failed or is malformed
)
```

- **理由と出力の関係:** `ReasonNone` 以外のとき、結果は必ず両方 `true` である。両方 `true` でも、規則で両方になったときの理由は `ReasonNone` で、ログの規則の行がその根拠を示す。
- **パッケージのディレクトリの一覧を書けないとき:** 例えば `go list` の失敗である。結果のファイルには両方 `true` を書き、一覧のファイルは空にする。HEAD の一覧が空なので ciskip の検証が拒否し、スキップしない（AC-20）。
- **`testsplit packages` の失敗:** 標準エラーに `testsplit: ` で始まる 1 行で理由を書き、`1` で終わる。make のターゲットはそこで止まる。
- **ワークフローの側の失敗:** `go run` の失敗、結果のファイルの形の誤りは、ワークフローのシェルが両方 `true` にして、`testsplit: fallback to both sides (<理由>)` の形で 1 行を出す。

## 5. セキュリティ考慮事項

### 5.1. 条件付きのガイド

[docs/dev/security.md](../../dev/security.md) の条件（`yt-dlp` の起動、API キー、キャッシュのディレクトリ、LLM の API への送信、信頼できないテキストの埋め込み）には当たらないので N/A である（要件定義書 §4.2）。

### 5.2. 脅威モデル

矢印 A → B は「A の値が B に入る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    AUTH["PR の作者"]
    PATHS[("変更したファイルのパス")]
    TREE[("PR の Go のソースと go.mod")]
    TSC["testsplit classify"]
    LISTS[("パッケージのディレクトリの一覧")]
    CSK["ciskip"]
    OUT[("走らせるジョブ")]

    AUTH --> PATHS
    AUTH --> TREE
    PATHS --> TSC
    TREE --> TSC
    TSC --> LISTS
    LISTS --> CSK
    TSC --> OUT
    CSK --> OUT

    class PATHS,TREE,LISTS,OUT data
    class TSC,CSK newpkg
    class AUTH problem

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["本タスクで足すか変える処理"]
        L3["信頼できない入力の出どころ"]
    end
    class L1 data
    class L2 newpkg
    class L3 problem
```

- **信頼の前提:** `pull_request` のワークフローは、PR の木のワークフローと `testsplit` のコードで走る。PR の作者は、分類のコードもワークフローも書き換えて、テストのジョブを走らせないようにできる。これは今の `check-changes`（PR の `ci.yml` の `grep`）と同じで、新しい危険ではない。分類のコードとワークフローは R1 なので、それらを変えた PR では両方の側が走る。ただし、それを止める変更も同じ PR に書ける。守るのはマージの前のレビューである（[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) の前提と同じ）。
- **変更したファイルのパス（§4.2）:**
  - NUL で区切った一覧として読む。最後の要素も NUL で終わることを求め、長さ 0 の要素を拒否する。
  - 上限は 16 MiB と 100,000 件である（16 MiB は `internal/ciskip` の git の出力の上限 `defaultGitMaxOutput` と同じ）。
  - 拒否と上限の超過は、両方を走らせる（`ReasonDiffFailed`・`ReasonDiffTooLarge`）。
  - パスを正規化しない。制御文字はそのまま持ち、比べるのはバイト列の前方一致だけである。ログには `%q` で書く。
- **`go list` の出力（§4.2）:** 1 行に 1 つの絶対パスとして読む。リポジトリのルートの下でないもの（`ReasonGoListOutside`）、空の出力と失敗（`ReasonGoListFailed`）、1 回の出力が 16 MiB か 10,000 行を超えるもの（`ReasonGoListTooLarge`）は、両方を走らせる。`go list` は `GOFLAGS` を空にし、`GOTOOLCHAIN=local` で走らせる（CI の `ciskip` の呼び出しと同じ）。
- **`git ls-tree` の出力:** `-z` の NUL で区切った一覧として読み、変更したファイルの一覧と同じ形と上限で拒否する（`ReasonTreeFailed`）。
- **ciskip が読む一覧（§4.2、AC-20）:** 3.6 のとおりである。上限は、今の `--dep-dirs` と同じ 64 KiB とする。今のパッケージのディレクトリは 70 個ほどで、1 KiB 余りに収まる。
- **権限:** ワークフローの権限は変えない。`testsplit` はネットワークを使わず、書き込むのは `RUNNER_TEMP` の下の 3 つのファイルだけである。

### 5.3. 「Declare, don't infer」の例外

`internal/testsplit` は、外部の値の中身で振る舞いを選ぶ。

- **範囲:** 選ぶ材料は、変更したファイルのパス（R1〜R7 の前方一致と `.md` の拡張子）、`go list` の出力のディレクトリ、`git ls-tree` の出力のパスである。
- **理由:** これらは git と `go` が書く値で、型で表せない。また、パスで分類することがツールの目的である。
- **境界:** 受け入れる形でない入力は、直さずに両方を走らせる。

`internal/ciskip` の非コードの規則は、この分類を使うものに変わる。どちらも、`CLAUDE.md` の例外の段落を実装と同じ PR で直す。

### 5.4. 信頼の境界のガード

`fixprguard` の呼び出しの箇所とメンションの確かめのテスト（`fixpr_docs_test.go`・`review_mention_docs_test.go`）と、判定のスクリプトの呼び出しの箇所のガード 3 件は、`internal/devguard` へ移り、`doc-guard` ですべての PR で走り続ける（要件定義書 §4.2、AC-26）。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界を守るガードが走る PR は減らない。

## 6. 処理の流れの詳細

`testsplit classify` が 1 つのパスに規則を当てる流れを示す。

```mermaid
flowchart TD
    S(["パス"]) --> A{"R1 のファイルか"}
    A -->|"はい"| BOTH["両方の側"]
    A -->|"いいえ"| B{".claude/ の下か"}
    B -->|"はい"| DEV["開発側"]
    B -->|"いいえ"| C{"消したパッケージの<br>ディレクトリの下か"}
    C -->|"はい"| BOTH
    C -->|"いいえ"| D{"HEAD のパッケージの<br>ディレクトリの下か"}
    D -->|"はい"| PKG["そのディレクトリを<br>走らせるディレクトリに持つジョブ"]
    D -->|"いいえ"| E{"extension/ の下か"}
    E -->|"はい"| NONE["どの側でもない"]
    E -->|"いいえ"| F{"R6 の非コードか"}
    F -->|"はい"| NONE
    F -->|"いいえ"| BOTH
```

CI の全体での流れ（2.3 の図）と次の点が異なる。

- **ciskip がスキップを認めたとき:** `check-changes` の出力は 3 つとも `false` になる。
- **ciskip の呼び出しが失敗したとき:** ciskip が失敗するか結果が読めないときは、今と同じく通常の分類の値を使う。

## 7. テスト戦略

### 7.1. 単体のテスト

- **`internal/testsplit` の規則（AC-01〜AC-09）:** 規則の表のテストを、合成した `Layout` で行う。`Layout` は、HEAD のパッケージのディレクトリ、消したディレクトリ、各ジョブを走らせるディレクトリからなる。各規則には、1 つ上の規則だけが当たらない入力を、先に確かめてから使う（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。例えば、`.claude/` の下の `.md` で R2 を確かめるときは、その `.md` が R6 にも当たることを確かめた上で、R2 が先に当たることを確かめる。境界の比べ方（`internal/llm/` と `internal/llmx/`）、最も深いパッケージ、パッケージでないサブディレクトリ、制御文字を含むパス、名前の変更の両方の名前（`--no-renames` の出力を模した入力）を含める。
- **入力の検証と上限（AC-07・AC-08、§4.2）:** 偽の `git` と `go` の出力で、拒否する形と上限の超過が、両方を走らせる結果と宣言した理由になることを確かめる。
- **ciskip（AC-19〜AC-22）:** 非コードの表のテストを R6 の規則に合わせ、`.claude/` の下、パッケージのディレクトリの下の `.md`、消したパッケージのディレクトリの下の `.md` がスキップしないことを加える。一覧の検証の各拒否と、新しい `Reason` を確かめる。親コミットのジョブの一覧に 2 つのテストのジョブがあり、どちらかが欠けるとスキップしないことを確かめる。

### 7.2. 結合のテスト

- **実際のモジュールでの境界と分割（AC-13・AC-16・AC-17）:** 3.9 のテストである。`doc-guard` で走る。
- **一時的なリポジトリでの分類:** `go.mod` と少数のパッケージ（製品側の起点、開発側の起点、共有のパッケージ、テストの補助のパッケージ）を持つ一時的なリポジトリを作る。そのうえで `testsplit classify` を走らせ、AC-02〜AC-06・AC-09 の代表の変更が期待どおりのジョブになることを確かめる。消したパッケージ（R3）は、変更の前のコミットにあり HEAD にないパッケージで確かめる。
- **ワークフローの手順（AC-07・AC-14・AC-15）:** `internal/ciskip/workflow_pin_test.go` の、偽の `go` と `git` で手順のシェルを走らせる仕組み（`TestCIWorkflowCheckStepExecution`）を使う。`go run` の失敗、結果のファイルの形の誤り、ciskip の `skip=true` のそれぞれで、出力が期待どおりになることを確かめる。lint のジョブの `if:` が 2 つの出力の和であることを確かめる。
- **make のターゲット（AC-31・AC-32）:** 3.8 のフラグの固定に加え、偽の `go` で `testsplit packages` を失敗させ、`go test` が走らずに `0` 以外で終わることを確かめる。

### 7.3. 移動と、一度だけの確かめ

- **テストの対応（AC-27）:** 計画で一時的なスクリプトとして確かめる。移動の前と後で、トップレベルのテストの関数を、パッケージと名前の組で比べる。ビルドタグ `race`・`!race`・`integration` のファイルも含める。
- **カバレッジ（AC-28）:** テストを移す各コミットで `make coverage-compare` を走らせる。
- **キャッシュ（AC-29）:** 移動の後に 1 回、製品側だけのパッケージのファイルを変えて確かめ、結果を計画に記録する。
- **AC-25 の確かめ:** 付録 A の棚卸しを、実装の時点のテストで作り直し、PR のレビューで読む（`manual`。H-01）。
- **CI での確かめ（AC-02〜AC-06・AC-15）:** 実装の PR で、`.claude/` だけ、`extension/src/` だけ、製品のパッケージだけを変えた確かめの PR を作るかどうかは、計画で決める。

### 7.4. セキュリティのテスト

- **入力の境界:** 7.1 の入力の検証と上限が、信頼できない入力の境界のテストである。
- **ガードの移動:** 信頼の境界のガードのテストが `doc-guard` で走り続けることは、AC-26 の確かめ（`DOC_GUARD_PKGS` の一覧と付録 A の行き先）で見る。

## 8. 実装の優先順位

実装はタスク 0137 の後に始める（要件定義書 §5）。#1208 との順序は計画で決める。

1. **`internal/testsplit` と `cmd/testsplit`:** 起点の宣言、側とジョブの一覧、規則、2 つのサブコマンドを、テストとともに作る。この時点では、CI からはまだ呼ばない。
2. **`internal/llm/devfake` と `internal/godepstest`:** 製品側から開発側だけのパッケージへの取り込みを除く（3.2）。
3. **テストの移動:** `internal/devguard` と `internal/devscripts` へ、コミットごとに `make coverage-compare` で確かめながら移す（AC-28）。`DOC_GUARD_PKGS` を直す。
4. **境界のテスト:** 3.9 のテストを `internal/devguard` に置き、`SharedPackages` を移動の後の値にする。
5. **make のターゲット:** 4 つのターゲットを足し、`test-ci` を消し、フラグの固定のテストを改める。
6. **CI と ciskip:** ワークフローのジョブと分類、`internal/ciskip` の変更を、1 つの PR で入れる。ジョブの名前と ciskip の親コミットのジョブの一覧を同時に変えるためである。
7. **文書と ADR:** 3.11 のとおりに直し、ADR の食い違いの文を消す。

## 9. 将来の拡張性

- **製品のコマンドを足すとき:** `ProductRoots` か `ProductWasmRoots` に加える。忘れると、境界のテストが共有のパッケージの食い違いで失敗する（3.9）。
- **開発ツールのコマンドを足すとき:** 宣言を変えずに開発側の起点になる。
- **共有のパッケージを足すとき:** `SharedPackages` に加える。この加えることがレビューの対象になり、境界が気付かれずに広がることを防ぐ。
- **ディレクトリの組み替えや `go.mod` の分割:** 行わない。見直す条件は [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の「採らなかった案」にある。分類が実際の依存から求めるので、組み替えても `internal/testsplit` の宣言を直すだけで済む。
- **パッケージごとの細かさでテストを選ぶ:** 各ジョブを走らせるディレクトリは、パッケージごとにも求められる。将来、ジョブの中でパッケージを選ぶ場合は、同じ計算を使える（本タスクの範囲の外）。

## 付録 A: テストの行き先と読むファイルの棚卸し（H-01）

設計の時点（`4d6e3a00`）の棚卸しである。実装はタスク 0137 の後に始めるので、実装の時点でテストに当てはめ直す。「外で読むファイル」は、テストのパッケージのディレクトリの外のリポジトリのファイルで、テストが起こす子のプロセス（`make`・`bash`・`git`・`go list`）が読むものを含む。一時的なリポジトリの中のパスは数えない。

### A.1. `cmd/yt2column` のテスト

`func Test` で始まる行は 173 あるが、`deadcode_test.go:563`・`:578`・`:608` の 3 つはフィクスチャの文字列の中の文で、テストではない。実際のテストは、タグ `test` の 169 個（`TestMain` を含む）と、タグ `integration` の 1 個（`TestIntegrationCLI`）である。

| 行き先 | ファイル（テストの数） | 外で読むファイル |
|---|---|---|
| 残す | `run_test.go`（42）・`cost_test.go`（15）・`token_test.go`（13）・`outpath_test.go`（3）・`signal_test.go`（7）・`integration_env_test.go`（1）・`integration_test.go`（1、`integration`）・`devdeps_test.go`（1） | `docs/dev/guides/cli.md`（`TestRunHelp`）、`testdata/` の非 `.md`（R7）、`./cmd/yt2column` の依存のソース（`go list`、製品側） |
| 残す | `main_test.go` の `TestMain`（子のプロセスの振り分けとループバックの代理の部分） | なし |
| 残す | `docs_test.go`（11）・`readme_sync_test.go`（3）・`readme_structure_test.go`（1）・`extension_docs_test.go`（3）・`devbuild_docs_test.go`（1）・`output_layout_docs_test.go`（2）・`store_listing_test.go`（1）・`copied_transcript_docs_test.go`（1） | 製品の文書（`README.md`・`README.en.md`・`INSTALL.md`・`docs/dev/guides/` の 3 つ・`project_overview.md`・`production_profile.md`・`security.md`・`docs/store/chrome_web_store.md`・`testdata/README.md`）、`extension/static/` の manifest とカタログ、`Makefile`、`CLAUDE.md`（`TestExtensionDocumentation` の `ext-` のターゲットの確かめ、`TestReadmeLinks` のリンク先）。`cmd/yt2column` は `doc-guard` に残るので AC-25 の外である |
| 残す | `makefile_test.go` の `TestMakeTestIntegrationCLI`・`TestMakeOptInsAreTargetSpecific`・`TestCLIIntegrationSettings`・`TestCLIIntegrationTestBuildTag`・`TestMakeBuildBuildsOnlyTheCLI`・`TestMakeWasmCheck` | `Makefile` |
| 残す | `docpaths_test.go` の `TestDocPathRefs` | なし |
| `internal/devguard` | `makefile_test.go` の `TestPreCommitGoTestMatchesMakeTest`・`TestMakeDocGuardTargets`・`TestMakeDocGuardOutput`・`TestCoverageCompareRecipes`・`TestCoverageCompareRecipeForwardsSignal`・`TestCoverageCompareDocumented` | `Makefile`・`.pre-commit-config.yaml`・`CLAUDE.md` |
| `internal/devguard` | `docpaths_test.go` の `TestInstructionDocsIncludeSkills`・`TestInstructionDocPaths` | `CLAUDE.md`・`AGENTS.md`・`.claude/commands/` と `.agents/skills/` の `.md`・`docs/dev/` の `.md` とそのリンク先 |
| `internal/devguard` | `adr_test.go`（3）・`tasks_test.go`（2）・`settings_test.go`（2）・`skills_docs_test.go`（2）・`doc_guard_docs_test.go`（1）・`fixpr_docs_test.go`（10）・`review_mention_docs_test.go`（7）・`git_env_test.go`（2）・`deadcode_test.go`（5） | `docs/dev/adr/`・`docs/dev/conventions/adr.md`・`docs/tasks/`（ディレクトリの名前）・`.claude/settings.json`・`.claude/commands/` と `.agents/skills/`・`docs/dev/guides/fixprguard_guide.md`・`CLAUDE.md`・`AGENTS.md`・`.coderabbit.yaml`・`Makefile`、`jq`・`git`・`deadcode` の起動 |
| `internal/devguard` | `review_records_test.go` の `TestReviewRecordsCallSite`・`TestRecordLinePrefixesDistinct`・`TestRecordCommitsCheckMention`、`high_review_decision_test.go` の `TestHighReviewDecisionCallSite`、`adr_candidates_docs_test.go` の `TestADRCorrectionCandidatesCallSite` | `.claude/commands/` と `.agents/skills/` の `.md` |
| `internal/devscripts` | `review_records_test.go` の残りの 7 つ（`TestReviewRecordsCoverage`・`…Unreviewed`・`…Mode`・`…CrossCheck`・`…FableAlias`・`…ReviewRange`・`TestCrossCheckKindTable`）、`high_review_decision_test.go` の `TestHighReviewDecision`、`adr_candidates_docs_test.go` の `TestADRCorrectionCandidates`、`cross_check_state_docs_test.go` の `TestCrossCheckStateCheckBlock`、`fixture_snapshot_test.go` の 2 つ、`harness_mapping_cases_test.go`（表）、`test_helpers_bash.go`・`test_helpers_gitfixture.go`、`testdata/review_records/` | `.claude/commands/_lib/` のスクリプト（`review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh`）、`.claude/commands/_context.md`・`_lib/local-cli-review.md`・`_lib/cross-check-review.md`。すべて R2 である |

### A.2. `doc-guard` の外のパッケージで、パッケージのディレクトリの外を読むテスト

モジュールの全体を調べた（`cmd/yt2column` と今の `DOC_GUARD_PKGS` を除く）。

| パッケージ | テスト | 外で読むファイル | AC-25 |
|---|---|---|---|
| `internal/config` | `TestEnvAccessConfined`（`internal/config/envaccess_test.go:405`） | モジュールのすべての `*.go`（`docs/tasks/**/*.go` を含む） | 満たさない。`DOC_GUARD_PKGS` に加える（1.2） |
| `internal/coveragecompare` | `TestExtTestGlobMatchesPackageJSON`（`internal/coveragecompare/run_test.go:870-872`） | `extension/package.json`（R5） | 満たさない。`DOC_GUARD_PKGS` に加える（1.2） |
| `internal/ciskip` | 実際のスクリプトを使うテスト（`internal/ciskip/test_helpers.go:146-158`）、`workflow_pin_test.go` | `extension/scripts/has-extension-changes.sh`・`.github/workflows/ci.yml`（R1）、`cmd/ciskip/main.go`（R1、3.3） | 満たす |
| `internal/ghci` | `TestWorkflowTriggersKeepSingleHeadWorkflow` | `.github/workflows/`（R1） | 満たす |
| `internal/extjob` | `TestModuleDependencies` | `go.mod`（R1）、`cmd/yt2column-wasm`・`cmd/yt2column-wasm-dev`・`internal/extjob/jsmodule`・`internal/extjob/claudebackend`・`internal/extjob/devbackend`・`internal/llm/claude` のソース（すべて製品側のディレクトリで、製品側のジョブを走らせる） | 満たす |
| `internal/extjob/devbackend`・`internal/llm/devfake` | `TestDependencies` | `go.mod`（R1）、自分の依存のソース | 満たす |
| `internal/llm/claude`・`internal/llm/openai`・`internal/llm/deepseek`・`internal/publisher`・`internal/transcript`・`internal/mergepr` | `Makefile` を読むテスト（`internal/transcript` は `ci.yml` も読む） | `Makefile`・`.github/workflows/ci.yml`（R1） | 満たす |
| `internal/llm/claude`・`internal/llm/deepseek`・`internal/llm/openai`・`internal/llm/provider`・`internal/transcript`・`internal/writer`・`internal/ytdlpsource` | 直下の `testdata/` の試料を読むテスト | `testdata/` の非 `.md`（R7） | 満たす |

ほかのパッケージは、自分のディレクトリ、一時的なディレクトリ、一時的なリポジトリだけを読む。

### A.3. 移したテストを名指す文書（AC-35）

タスクの文書の外で、`cmd/yt2column` の移すテストのファイルかテストのパッケージを名指す箇所である（`4d6e3a00`）。

- **`CLAUDE.md`:** `TestGitIsNotXcrunStub` を `cmd/yt2column` のテストとして名指す箇所（「Development Notes」）。ほかに、パッケージを書かずに移すテストの名前を挙げる箇所（`TestCoverageCompareDocumented`・`TestADRRecords`・`TestFixprPhase6CountFilter`・`TestGitExecPathExists`）。
- **`.claude/commands/`:** `mktrans.md`（`readme_sync_test.go`。残すので変えない）。`_lib/adr-correction-candidates.sh`・`_lib/high-review-decision.sh`・`_lib/review-records.sh` のコメント（タスク 0137 で消えていなければ直す）。
- **`docs/dev/`:**
  - `conventions/adr.md`（`adr_test.go`、`TestInstructionDocPaths`）
  - `guides/fixprguard_guide.md`（`fixpr_docs_test.go`）
  - `security.md`（`integration_test.go`。残すので変えない）
  - ADR-0032（`copied_transcript_docs_test.go`。残すので変えない）
  - ADR-0046（`settings_test.go`）
  - ADR-0016・ADR-0037・ADR-0038・ADR-0057（パッケージの名前）

### A.4. 2 つ以上のパッケージが使う補助

移動の後に 2 つ以上のパッケージが使う補助である。扱いは 3.7 のとおり計画で決める。

| 補助（今の場所） | 使うパッケージ |
|---|---|
| `repositoryRoot`（`makefile_test.go:29`） | 3 つすべて |
| `codeSpanRE`・`codeTexts`・`firstCodeSpan`（`docs_test.go`） | 3 つすべて（`codeTexts`・`firstCodeSpan` は `internal/devguard`・`internal/devscripts`） |
| `markdownLinkRE`・`markdownLinkTargets`・`checkLinkCount`・`linkOpenerCount`（`docs_test.go`）、`docPathRefs` とその仲間（`docpaths_test.go`）、`claudePath`（`extension_docs_test.go`）、`makeDryRun`・`firstGoTestArguments`（`makefile_test.go`） | `cmd/yt2column`・`internal/devguard` |
| `allowlistedEnv`・`childEnvAllowlist`・`requireSerial`・`serialEnv`（`test_helpers.go`） | `cmd/yt2column`・`internal/devguard` |
| `contextPath`・`localReviewPath`・`fixprPath`・`requireSection`・`procedureStep`・`numberedStep`・`flat` ほか（`fixpr_docs_test.go`）、`headingSection`・`itemSection`・`mentionCheckCommand`（`review_mention_docs_test.go`）、`highReviewPath`・`reviewRecordsRef`・`crossCheckReviewPath`（`review_records_test.go`） | `internal/devguard`・`internal/devscripts` |

## 付録 B: `design_handoff.md` の項目の扱い

| 項目 | 扱い |
|---|---|
| H-01 | 付録 A に、テストの関数ごとの行き先と外で読むファイルの表をモジュールの全体で置いた。スクリプトのテストのファイルに同居する呼び出しの箇所のガードと、文書だけを読む 2 つのテストは、`internal/devguard` へ分ける（3.7）。`internal/config` と `internal/coveragecompare` は `DOC_GUARD_PKGS` に加える（1.2）。実装の時点に作り直し、PR のレビューで読む（7.3） |
| H-02 | 分類は `internal/testsplit` に置き、起点と共有のパッケージをそこに宣言する（3.1）。R1 の具体的な一覧は 3.3 にある。`cmd/` の下のコマンドは宣言しなくても開発側の起点になり、製品のコマンドの加え忘れは境界のテストが共有のパッケージの食い違いとして見つける（3.9）。AC-13 は境界のテストの分割の確かめで見る |
| H-03 | 必須のステータスチェックの設定を読み、ないことを確かめた（1.2）。名前に依存する場所は `internal/ciskip` の一覧とそのテストだけで、同じ PR で変える（3.5・8） |
| H-04 | 0139 はマージ済みで、`DOC_GUARD_PKGS` を直す前提で書いた（3.10）。0137 の後に始め、そのときのテストに当てはめる（3.7）。#1208 との順序は計画で決める |
| H-05 | `make test-ci` を消し、カバレッジのプロファイルを出さない（1.2・3.8）。フラグの固定のテストを 4 つのターゲットに改める |
| H-06 | 製品側の手元用のターゲットは、`make test` と同じく `make test-parse-norace` をレシピの中から呼ぶ（1.2・3.8） |
| H-07 | `go list` で境界を確かめるテストを `internal/devguard` に置き、`doc-guard` で走らせる（1.2・3.9）。テストのファイルを含めて、相手の側だけのパッケージを取り込まないことを確かめる |
| H-08 | 共有のパッケージとテストの補助のパッケージの割り当ての規則と、設計の時点の割り当てを 3.2 に置いた。`internal/cachelock` は製品側のジョブに置く。`cmd/yt2column` の取り込みは移動で、`internal/llm/devfake` の取り込みはパスを文字列で書いて除く（3.2）。`internal/pricing/testutil` は `go list -tags test ./...` が列挙するので、製品側のジョブの一覧に入る |
