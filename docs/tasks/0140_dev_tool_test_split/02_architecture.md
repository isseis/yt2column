# 設計書：製品側と開発側のテストの分離

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md) の設計である。用語（起点、製品側と開発側のパッケージ、製品側だけのパッケージ、開発側だけのパッケージ、共有のパッケージ、テストの補助のパッケージ、スクリプトのテスト、文書ガード）は要件定義書の §6 のとおりに使う。規則 R1〜R7 は要件定義書の F-001 の表を指す。コードの位置は `origin/main`（`4d6e3a00`）で確かめた。

本書で新しく使う語は次のとおりである。

- **各ジョブのパッケージの一覧:** 製品側と開発側のテストのジョブのそれぞれが走らせるパッケージである（3.2）。
- **各ジョブを走らせるディレクトリ:** あるファイルを変えたときにそのジョブを走らせる、パッケージのディレクトリの集まりである（3.2）。
- **製品側と開発側をまたいで読むテスト:** 自分が属する製品側か開発側のパッケージのディレクトリの外で、R1・R3・R7 のファイル以外のファイルを読むか走らせるテストである。開発側だけのパッケージのテストでは、R2 のファイルも除く。共有のパッケージとテストの補助のパッケージは、3.2 で割り当てたジョブの方（製品側か開発側）に属するものとして、この定めを当てる。そのパッケージのテストは、割り当てたジョブでしか走らないためである。AC-25 は共有のパッケージを製品側と開発側の両方に属するものとして読めるが、本設計はこの厳しい方の定めをとる。AC-25 により、`doc-guard` の外に置けないテストである。

## 1. 設計の全体像

### 1.1. 設計原則

- **ジョブを走らせる条件は、コンパイルの依存から求める:** 各テストのジョブを走らせるディレクトリは、そのジョブのパッケージのテストのビルドの依存（`go list -deps -test -tags test`）から毎回求める。そのため、パッケージの取り込みによる依存については、製品側と開発側の境界が崩れても、テストの押し漏れは生じない。製品側か開発側の一方だけを走らせられる PR が減るだけである。境界は別のテストで守る（3.9）。取り込みでなく実行時にファイルを読む依存は、コンパイルの依存に現れない。これは「製品側と開発側をまたいで読むテスト」の規則（下）で扱う。
- **判定はテストのある Go に置く:** 規則の表、上限、失敗の扱いを、テストのある Go の 1 か所（`internal/testsplit`）に置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。CI の分類、make のターゲット、`internal/ciskip` の非コードの規則は、どれもここを使う。
- **判定できないときは両方を走らせる:** 入力が読めない、形が違う、上限を超える、`go list` が失敗する、時間の上限を超えるときは、`check-changes` を失敗させずに、製品側と開発側の両方のテストのジョブと lint のジョブを走らせる（AC-07）。
- **起点と共有のパッケージは宣言する:** 製品側と開発側の起点と、共有のパッケージになってよいものを、Go のコードで宣言する。`cmd/` の下のコマンドが宣言にないとき、また依存から求めた共有のパッケージが宣言と食い違うときは、境界のテストが失敗する（3.9）。
- **製品側と開発側をまたいで読むテストは `doc-guard` で走らせる:** `doc-guard` はすべての PR で走るので、読むファイルがどの変更で変わっても、そのテストは走る（AC-25）。

### 1.2. 設計の際に決めたこと（2026-11-30）

- **分類を Go の新しい開発ツール `testsplit` に置く:**
  - `cmd/testsplit` と `internal/testsplit` の組を作る。CI の `check-changes` は `go run ./cmd/testsplit` で呼ぶ。make のターゲットは、実行のたびに `build/` へビルドして `testsplit run` を呼ぶ（3.8）。つまり、CI 専用ツールと都度ビルド型ツール（[dev_tools.md](../../dev/conventions/dev_tools.md) の「Kinds of tools」）を兼ねる。
  - 起点の宣言と規則の表はここに 1 か所だけ置き、`internal/ciskip` は、パッケージのディレクトリの一覧の読み取りと非コードの判定をここから取り込む。
  - 理由は、7 つの規則の順序、名前の変更の両方の名前、上限、失敗の扱いを、テストのある 1 か所で守るためである。シェルスクリプト（`extension/scripts/` と同じ形）にすると、`internal/ciskip`（Go）と規則が二重になる。`cmd/ciskip` のサブコマンドにすると、文書だけのコミットのスキップと通常の分類が 1 つのツールに混ざる。
  - 人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) を更新する。
- **製品側と開発側をまたいで読むテストは、そのパッケージを `doc-guard` に加えて走らせる:**
  - `internal/config` の `TestEnvAccessConfined`（モジュールのすべての Go のファイルを読む）と、`internal/coveragecompare` の `TestExtTestGlobMatchesPackageJSON`（`extension/package.json` を読む）は、動かさない。2 つのパッケージを `DOC_GUARD_PKGS` に加える。
  - テストを移すと、AC-27・AC-28 の手間が増える。しかも `TestExtTestGlobMatchesPackageJSON` はパッケージの内部の値を使うので、移すには値を公開する必要がある。加える費用は、手元の計測で `doc-guard` の約 6 秒（`internal/config` 約 1 秒、`internal/coveragecompare` 約 5 秒）である。
  - 今後も、製品側と開発側をまたいで読むテストは `doc-guard` のパッケージに置く規則にする。
  - 人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) と [ADR-0016](../../dev/adr/0016-document-test-policy.md) を更新する。
- **製品側と開発側の境界は、`go list` で確かめるテストを `doc-guard` で走らせて守る:**
  - `internal/testsplit` に、実際のモジュールの製品側と開発側とジョブを求めて確かめるテストを置き、`internal/testsplit` を `DOC_GUARD_PKGS` に加える（3.9）。
  - 確かめるのは 3 つである。製品側のジョブのパッケージのテストが開発側だけのパッケージを、開発側のジョブのパッケージのテストが製品側だけのパッケージを取り込まないこと、どのパッケージもちょうど一方のジョブにあること（AC-13）、求めた共有のパッケージが宣言と一致することである。
  - 人に尋ねたときは、置き場所を開発側の文書ガードのパッケージ（`internal/devguard`）と提案した。しかし、そこに置くと、テストがモジュールのすべてのソースを読むので、製品のコードを変えたときに `internal/devguard` のテスト結果キャッシュが無効になり、AC-29 を満たさない。そこで、`doc-guard` で走らせることは変えずに、置き場所を `internal/testsplit` に移した。
  - 採らなかった案は 2 つある。`.golangci.yml` の `depguard` にパッケージの一覧を固定で書く案は、一覧を手で保つ必要があり、依存が変わったときに古い一覧のまま通りうる。守らない案は、製品側か開発側の一方だけを走らせられる PR が気付かれずに減りうる。
  - 人がこの推奨のとおりに選んだ。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) を更新する。
- **ジョブの名前を `Test (product)` と `Test (dev)` にする:**
  - 設計の時点（2026-11-30）に、人の承認を得て、GitHub のルールセットとブランチの保護を `gh api` で読んだ（`repos/{owner}/{repo}/rulesets` と各ルールセット、`repos/{owner}/{repo}/branches/main/protection`）。
  - ルールセットは 3 つ（`Restrict branch creation/updates`・`Task/ADR numreserve`・`main`）で、規則の種類は `update`・`creation`・`deletion`・`non_fast_forward`・`pull_request` だけだった。どれも `required_status_checks` を持たない。`main` にブランチの保護はない（HTTP 404）。
  - そのため、ジョブの名前を変えても、必須のステータスチェックでマージが止まることはない（H-03）。名前に依存する場所は、リポジトリの中の `internal/ciskip` だけである（3.5）。
  - ADR: なし（ジョブの表示名の選択はこのタスクの中で閉じる）。
- **フィクスチャを確かめるテストをスクリプトのテストに含める（要件の変更）:**
  - `cmd/yt2column/fixture_snapshot_test.go` の `TestFixtureSnapshotsMatchRebuilt` と `TestGitFixtureDisablesAutoMaintenance` は、スクリプトのテストが共有する git のフィクスチャを確かめる。スクリプトは走らせないので、承認済みの要件定義書 §6 の「スクリプトのテスト」に当たらない。そのため、AC-26 により `doc-guard` に残すことになる。
  - しかし、2 つが使うフィクスチャの組み立ては `review_records_test.go` などにあり、スクリプトのテストと一緒に `doc-guard` の外へ移る。`doc-guard` に残すには、組み立ての部分を補助のパッケージへ切り出す大きなリファクタリングが要る。読む文書は `.claude/` の下（`_context.md`・`local-cli-review.md`）だけなので、R2 で開発側のジョブが走れば足りる。
  - そこで、要件定義書 §6 の定めに「スクリプトのテストが使うフィクスチャを確かめるテスト」を加える。これは要件の決定の変更なので、本 PR で `01_requirements.md` を `draft` に戻す。
  - 人がこの推奨のとおりに選んだ。ADR: [ADR-0016](../../dev/adr/0016-document-test-policy.md) を更新する（例外の範囲を広げるため）。
- **`make test-ci` は残す:**
  - CI は製品側と開発側の CI 用のターゲットを呼ぶので、`make test-ci` を呼ぶ場所はなくなる。それでも残し、手元で CI と同じフラグとカバレッジで全体を走らせるターゲットとして記述を改める。
  - 消すと、2 つの問題が起きる。1 つ目は、`TestPreCommitGoTestMatchesMakeTest`（`cmd/yt2column/makefile_test.go:448`）の `make test-ci` の確かめを、移すときに書き換えることになり、AC-27 が移したテストの中身の差分を限ることに反する。2 つ目は、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の「結果」の `make test-ci` の記述も変えることになる。
  - 残す費用は、ターゲット 1 つとその記述だけである。新しい 4 つのターゲットのフラグは、新しいテストの関数で固定する（3.8）。
  - ADR: なし（ADR-0038 の決定を変えない）。
- **製品側の手元用のターゲットは `make test-parse-norace` を呼ぶ:** `make test` と同じく、`-race` 付きの実行の後に、レシピの中から呼ぶ（H-06）。時間の判定は `-race` なしの実行だけで行うので（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）、手元で製品側だけを確かめるときにも判定を抜かさないためである。ADR: なし（ADR-0038 の決定のとおりである）。
- **消したパッケージのディレクトリは、変更の前のツリーで `.go` のファイルがあったディレクトリから求める:**
  - R3 の判定には、変更の前にパッケージだったディレクトリが必要である。正確に求めるには、変更の前のツリーを取り出して `go list` を走らせる必要があり、CI の時間が増える。
  - そこで、`git ls-tree` で読める、変更の前のツリーで `.go` のファイルを直下に持つディレクトリを、変更の前のパッケージのディレクトリとみなす（定義は 3.3）。
  - この近似は、パッケージでなかったディレクトリも含めうるが、含めた分は製品側と開発側の両方を走らせる方へ倒れるので、テストの押し漏れは生まない。
  - ADR: なし（R3 の求め方で、ADR-0057 の決定の内側にある）。

### 1.2.1. 実装の際に決めたこと（2026-12-01）

- **ログは、R3 と R4 で選んだディレクトリも `%q` の形で書く:** 3.4 の「パスの書き方」は、もとはパスだけを `%q` の形で書き、ディレクトリは引用符なしで書く例だった。消したパッケージのディレクトリは変更の前のツリーのパスから求めるので、PR の作者がタブや改行を含む名前にでき、引用符なしではログの行を壊すか、`::` で始まるワークフローのコマンドとして読まれうる。そこで、パスと同じ理由でディレクトリも `%q` の形で書く。人がこの推奨のとおりに選んだ（PR-2 の実装の際）。ADR: なし（ログの行の形で、このタスクの中で閉じる）。
- **`testsplit packages` は、`race` のタグ付きの一覧で絞る:** 3.4 は、もとは `go list -tags test ./...`（`race` のタグなし）で絞るとしていた。しかし、この一覧を受ける 3.8 の 4 つのターゲットは、どれも `go test -race` で走る。`//go:build !race` のファイルだけを持つパッケージがあると、タグなしの一覧には載るが `-race` ではビルドできず、ターゲットが失敗する。そこで、`go test -race` がビルドするものと一致する `go list -tags test,race ./...` で絞る。`make test`（`go test -race ./...`）が走らせるパッケージとも一致する。今そのようなパッケージはない。PR-2 のレビューの指摘を受け、人がこの推奨のとおりに選んだ。ADR: なし（一覧の絞り方で、このタスクの中で閉じる）。
- **`doc-guard` が `internal/devguard` などを走らせることを、恒久のテストで守る:** 信頼の境界のガード（`fixprguard` の呼び出しの箇所、メンションの確かめ、判定のツールの呼び出しの形、ADR の記録）は `internal/devguard` へ移った。今の `TestMakeDocGuardTargets` は `DOC_GUARD_PKGS` に `./cmd/yt2column` があることだけを確かめるので、`./internal/devguard` などを `DOC_GUARD_PKGS` から外しても、どのテストも失敗しない。AC-34 の確かめは一度きりの `_checks/doc_guard_tests.sh` だけである。そこで、`internal/devguard` に新しいテストの関数 `TestDocGuardRunsDevGuards` を足し、`make -n doc-guard-ci` の `go test` のパッケージが `./internal/devguard` を含むことを確かめる。`TestMakeDocGuardTargets` の中身は変えない（AC-27）。PR-3 のレビューの指摘を受け、人がこの推奨のとおりに選んだ。確かめるパッケージは、後に `./internal/devguard` だけに絞った。製品側と開発側をまたいで読むテストのパッケージ（`./internal/config`・`./internal/coveragecompare`・`./internal/llm/devfake`）を一覧に書いても、防げるのはその行を消すことだけで、それは `Makefile` の差分としてレビューで見える。起こりうる誤り（またいで読むテストを新しく書き、一覧に足し忘れる）は見つけられず、中身は PR-3 で足した一覧の写しになる。信頼の境界のガードを持つ `./internal/devguard` は、外れると文書だけの PR でガードが黙って止まるので、恒久のテストで守る。3 つのパッケージは、一度きりの `_checks/doc_guard_tests.sh` の `kept` が確かめる。人がこの推奨のとおりに選んだ。ADR: なし（テストの置き方で、このタスクの中で閉じる）。

### 1.3. 概念モデル

矢印 A → B は「A から B を求める」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;

    ROOTS[("起点の宣言")]
    GOLIST[("go list の出力")]
    BASETREE[("変更の前のツリー")]
    DIFF[("変更したファイルの一覧")]
    SIDES[("製品側と開発側のパッケージ")]
    JOBS[("各ジョブのパッケージの一覧")]
    TRIG[("各ジョブを走らせるディレクトリ")]
    PKGDIRS[("パッケージのディレクトリの一覧")]
    CLASSIFY["規則 R1〜R7 の当てはめ"]
    RESULT[("走らせるジョブ")]

    ROOTS --> SIDES
    GOLIST --> SIDES
    SIDES --> JOBS
    JOBS --> TRIG
    GOLIST --> PKGDIRS
    BASETREE --> PKGDIRS
    DIFF --> CLASSIFY
    PKGDIRS --> CLASSIFY
    TRIG --> CLASSIFY
    CLASSIFY --> RESULT

    class ROOTS,GOLIST,BASETREE,DIFF,SIDES,JOBS,TRIG,PKGDIRS,RESULT data
    class CLASSIFY process

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["処理"]
    end
    class L1 data
    class L2 process
```
- **`go test` の起動は、シェルのレシピでなく `testsplit run` で行う:** 3.8 は、もとは `testsplit packages` の出力をシェルの変数に受けて `go test` に渡し、一時的なディレクトリを `trap` で片付けるとしていた。PR-5 の実装とレビューで、そのレシピは、一覧の語の検査、`exec` による置き換え、シグナルごとの `trap` と終了コードへ膨らんだ。一覧の語は、`testsplit` 自身が `./` を付けて作るので（`Lists.JobPatterns`）、`go test` がフラグと読む語は入らず、`run` に語の検査は置かない。シェルの作法の指摘が続き、確かめる単体のテストも、偽の `go` とシグナルを送る重い形になった。そこで、一覧の取得の失敗と空の一覧の拒否と起動を `testsplit run <product|dev> -- <フラグ>`（3.4）として Go に移し、Makefile は `build/testsplit` のビルドと `run` の 2 行にする。ビルドは固定した go の環境で、実行は呼び出した側の環境で行い、`go test` は `syscall.Exec` で置き換える。結果キャッシュの共有は実測で確かめた（3.8）。`packages` は残す。要件定義書の AC は変えない（AC-31 の「依存の列挙が失敗したときは、テストを走らせずに 0 でない終了コードで終わる」は、`run` が守る）。人がこの方向を選んだ（PR-5 のレビューの後、#1281）。ADR: なし（make のターゲットの中身で、このタスクの中で閉じる。[ADR-0057](../../dev/adr/0057-product-dev-test-split.md) は、ターゲットがあることだけを述べる）。

## 2. システム構成

### 2.1. 全体の構成

矢印 A → B は「A が B を呼ぶか、B に値を渡す」を表す。ラベルは、その出力が `true` のときに走らせることを表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CC["check-changes"]
    TS["testsplit classify"]
    WD["wasm-dep-dirs.sh"]
    HE["has-extension-changes.sh"]
    CS["ciskip"]
    PD[("パッケージのディレクトリの一覧")]
    TP["Test (product)"]
    TDV["Test (dev)"]
    LINT["Code Quality & Lint"]
    EXT["Browser extension"]
    MKP["make test-product-ci<br>make test-parse-norace<br>make build"]
    MKD["make test-dev-ci"]
    PK["testsplit run"]

    CC --> TS
    CC --> WD
    CC --> HE
    TS --> PD
    PD --> CS
    CC --> CS
    CC -->|"has-product-changes"| TP
    CC -->|"has-dev-changes"| TDV
    CC -->|"どちらか"| LINT
    CC -->|"has-extension-changes"| EXT
    TP --> MKP
    TDV --> MKD
    MKP --> PK
    MKD --> PK

    class PD data
    class WD,HE,EXT process
    class CC,CS,LINT enhanced
    class TS,PK,TP,TDV,MKP,MKD newpkg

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

- **常に走るジョブ:** `doc-guard`（Documentation guard）と `secret-scan`（Secret scan）は、`check-changes` に依存せず、すべての PR で走る（AC-18）。図には描かない。
- **変えないもの:** 拡張のジョブの `if:` と `has-extension-changes.sh` は変えない（AC-10）。

### 2.2. コンポーネントの配置

実線の矢印 A → B は「A のテストのファイルが B を取り込む」を、破線の矢印は「A のテストでないコードが B を取り込む」を表す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CLI["cmd/yt2column"]
    DG["internal/devguard"]
    DS["internal/devscripts"]
    TSC["cmd/testsplit"]
    TSP["internal/testsplit"]
    CSC["cmd/ciskip"]
    CSK["internal/ciskip"]
    CR["internal/cmdrunner"]
    DTU["internal/doctestutil"]
    SNAP["internal/snapshottest"]
    FPG["internal/fixprguard"]
    TN["internal/tasknaming"]
    DF["internal/llm/devfake"]
    GDT["internal/godepstest"]

    CLI --> DTU
    DG --> DTU
    DG --> FPG
    DG --> TN
    DS --> DTU
    DS --> SNAP
    DF --> GDT
    TSC -.-> TSP
    TSP -.-> CR
    CSC -.-> CSK
    CSK -.-> TSP
    CSK -.-> CR

    class DTU,SNAP,FPG,TN,CR,GDT process
    class CLI,CSC,CSK,DF enhanced
    class DG,DS,TSC,TSP newpkg

    subgraph Legend["Legend"]
        L1["変えないもの"]
        L2["変えるもの"]
        L3["新しいもの"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

| パッケージ | 製品側か開発側か | 走らせるジョブ | 役割 |
|---|---|---|---|
| `cmd/yt2column` | 製品側 | 製品側・`doc-guard` | CLI と製品のコードを動かすテストと、製品の文書を製品のコードの値と照合するテストだけを持つ（AC-23） |
| `internal/devguard`（新規） | 開発側の起点 | 開発側・`doc-guard` | `cmd/yt2column` から移す開発プロセスの文書ガードを持つ。`_test.go` だけを持つ |
| `internal/devscripts`（新規） | 開発側の起点 | 開発側 | `cmd/yt2column` から移すスクリプトのテストを持つ。`_test.go` と `testdata/` だけを持つ |
| `cmd/testsplit`・`internal/testsplit`（新規） | 開発側 | 開発側・`doc-guard`（`internal/testsplit`） | 起点の宣言、製品側と開発側とジョブの一覧の計算、変更の分類、パッケージのディレクトリの一覧の読み書き、境界のテスト |
| `internal/ciskip`・`cmd/ciskip` | 開発側 | 開発側 | 非コードの判定と一覧の読み取りを `internal/testsplit` から取り込む |

- **`internal/` の直下に置く理由:** `cmd/yt2column` と同じ深さなので、移すテストが読む `../../` で始まる相対パスを直さずに済む。
- **`_test.go` だけを持つ理由:** `//go:build test` の `_test.go` でないファイル（例えば `test_helpers.go`）は、製品側と開発側を求めるビルドの依存に入る（要件定義書 §6）。そうしたファイルが `internal/doctestutil` を取り込むと、`internal/doctestutil` が開発側のパッケージになり、`cmd/yt2column` のテストが開発側だけのパッケージを取り込むことになる。
- **`_test.go` だけのパッケージが動くこと:** 設計の時点に一時的なパッケージを作って確かめた。`go list -tags test`・`go build ./...`・`go vet -tags test`・`go test -tags test` がどれも通った。今の `cmd/yt2column/test_helpers_bash.go` と `test_helpers_gitfixture.go` は、移すときに `_test.go` のファイルにする。AC-27 は関数の中身を限るが、ファイルの名前は限らない。
- **起点として宣言する理由:** `internal/devguard` と `internal/devscripts` は `_test.go` だけを持つので、起点にしても、開発側のパッケージに加わるのはそれ自身だけである。それでも起点として宣言する。宣言しないと、製品側と開発側のどちらのパッケージでもないテストの補助のパッケージとして扱われ、どちらのジョブに入るかが、テストの取り込む補助のパッケージで変わる（3.2 の割り当て）。

### 2.3. データの流れ

`check-changes` の 1 回の実行を示す。

```mermaid
sequenceDiagram
    participant W as check-changes
    participant T as testsplit
    participant G as git
    participant L as go list
    participant E as extension scripts
    participant C as ciskip

    W->>T: classify（変更の前の rev、結果と 2 つの一覧の出力先）
    T->>G: merge-base、ツリーの比較、diff -z --no-renames --name-only
    T->>G: ls-tree -r -z（変更の前のツリー）
    T->>L: go list（HEAD のパッケージ、製品側と開発側、各ジョブの依存）
    T-->>W: 2 つの一覧、結果のファイル（最後に書く）、ログ
    W->>E: wasm-dep-dirs.sh、has-extension-changes.sh（今のまま）
    W->>C: --pkg-dirs、--deleted-pkg-dirs、--pkg-dirs-ok ほか
    C-->>W: skip=true または skip=false
    W-->>W: has-product-changes、has-dev-changes、has-extension-changes を出力
```

## 3. コンポーネント設計

### 3.1. 起点と分類のツールの宣言（`internal/testsplit`）

宣言は `internal/testsplit` の Go のコードに 1 か所だけ置く（H-02）。どれも、呼ぶたびに新しいスライスを返す関数にする（`cmdrunner.GitHardening` と同じ形）。

```go
// ProductRoots returns the product commands built for the host.
func ProductRoots() []string // "./cmd/yt2column", "./cmd/yt2column-extjob"

// ProductWasmRoots returns the product commands built for js/wasm.
func ProductWasmRoots() []string // "./cmd/yt2column-wasm", "./cmd/yt2column-wasm-dev"

// DevTestPackages returns the development-process test packages.
func DevTestPackages() []string // "./internal/devguard", "./internal/devscripts"

// DevCommands returns the developer tool commands.
func DevCommands() []string // "./cmd/chief", "./cmd/ciskip", ...

// ClassifierDirs returns the package directories of the classifier tools and
// of every module package they depend on (rule R1).
func ClassifierDirs() []string
```

- **開発側の起点:** 宣言した `DevCommands` と `DevTestPackages` である。要件定義書 §6 の「`cmd/` の下の、製品側の起点でないすべてのコマンド」と一致することは、境界のテスト（3.9）が確かめる。
- **コマンドを足すとき:** 製品のコマンドは `ProductRoots` か `ProductWasmRoots` に、開発ツールのコマンド（タスク 0137 の `cmd/decide` を含む）は `DevCommands` に加える。
  - 加え忘れは、境界のテストが見つける。ホストと `GOOS=js GOARCH=wasm` の 2 つの `go list ./cmd/...` の和の各コマンドが、3 つの宣言のどれかちょうど 1 つにあることを確かめるためである（H-02）。
  - 依存から加え忘れを推し量らないのは、標準ライブラリか共有のパッケージだけを使うコマンドでは、共有のパッケージが変わらず、気付けないためである。
  - `testsplit classify` は、宣言にないコマンドがあると、製品側と開発側の両方を走らせる（理由 `undeclared_command`）。
- **共有のパッケージの宣言:** 共有のパッケージになってよいものは、境界のテスト（3.9）だけが使うので、`internal/testsplit` のテストのファイルに置き、公開しない。
  - 設計の時点に求めた値は、`internal/cachelock`・`internal/signalrun`・`internal/snapshottest`・`internal/strictjson` の 4 つである（`go list -tags test -deps`、`4d6e3a00`）。
  - 値は移動で変わる。例えば、製品側で `internal/snapshottest` を取り込む `_test.go` でないファイルは `cmd/yt2column/test_helpers_gitfixture.go` だけで、これを `internal/devscripts` の `_test.go` にすると、`internal/snapshottest` は開発側だけのパッケージになる。
  - 移動の後の値は、実装で求め直して宣言と一致させる。下の 3.2 の割り当ての表も、移動の前の値である。
- **分類のツールのディレクトリ（`ClassifierDirs`）:** `cmd/testsplit`・`cmd/ciskip` と、それらのテストでないコードが依存するモジュールのパッケージのディレクトリである。今の `cmd/ciskip` の依存は `internal/ciskip`・`internal/cmdrunner`・`internal/strictjson`・`internal/signalrun` で（`go list -deps ./cmd/ciskip`、`4d6e3a00`）、これに `cmd/testsplit` と `internal/testsplit` を加える。
  - 分類のツールは PR の木のコードで走る。そのため、依存のパッケージだけを変えた PR も、R1 として製品側と開発側の両方を走らせる。例えば `internal/cmdrunner` が git の出力を空にして返す誤りを入れた PR を考える。この PR は、自分で壊した分類のツールで「変更なし」と分類されうる。R1 に入れておけば、それでも製品側と開発側の両方を走らせる。
  - 宣言は静的な一覧で、境界のテスト（3.9）が、実際の依存がすべて一覧に含まれることを確かめる。分類のときに依存を `go list` で求めないのは、その `go list` 自身が壊れた依存で走りうるためである。

### 3.2. 製品側と開発側とジョブのパッケージの一覧の求め方

`internal/testsplit` は、次の順に求める。

**`go list` の共通の条件:**

- **失敗の扱い:** どの `go list` も `-e` を付けず、失敗をそのまま失敗として返す。`extension/scripts/wasm-dep-dirs.sh` と同じ理由である。
- **環境:** 子の `go` には、`internal/godepstest` と `make coverage-compare` と同じ環境の値（`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`）を渡す。利用者の go の設定と `go.work` に結果を左右されず、toolchain とモジュールを取りに行かないためである。
- **ディレクトリの比べ方:** リポジトリのルートを、シンボリックリンクを解決した絶対パスにし（`wasm-dep-dirs.sh` の `pwd -P` と同じ）、`go list` の出力のディレクトリも解決してから比べる。
- **ホストのビルドの構成:** `GOOS` を `linux` と `darwin`（ホストの `GOARCH`）の 2 つにし、それぞれ `race` のタグのあるもの（`-tags test,race`）とないもので求めて、和をとる。`-race` のフラグは使わない。`-race` は cgo を要するので、ホストと違う `GOOS` の一覧（CI では `darwin`、手元の macOS では `linux`）が必ず失敗するためである（`GOOS=linux go list -race` は `-race requires cgo` で終わる。macOS の go 1.27.1 で確かめた）。`internal/godepstest` と同じく、OS ごとのファイルが足す依存を CI のホストと手元のどちらでも同じに見るためである。`race` を含めるのは、CI のテストのジョブが `-race` で走り、`//go:build race` のファイルがありうるためである。
- **`js/wasm` のビルドの構成:** `GOOS=js GOARCH=wasm` で、`race` なしで求める。`js/wasm` は `-race` でビルドできないためである。

**手順:**

1. **製品側のパッケージ:** `go list -tags test -deps <ProductRoots>`（ホストの構成）と、`go list -tags test -deps <ProductWasmRoots>`（`js/wasm`）の和のうち、モジュールのパッケージである。
2. **開発側のパッケージ:** `go list -tags test -deps <開発側の起点>`（ホストの構成）のうち、モジュールのパッケージである。
3. **すべてのパッケージ:** `go list -tags test ./...`（ホストの構成）が列挙するものである。`GOOS=js GOARCH=wasm` でだけビルドされるパッケージ（今は `cmd/yt2column-wasm`・`internal/extjob/jsmodule`）は含まない（AC-13）。
4. **ジョブへの割り当て:**
   - 製品側だけのパッケージは製品側のジョブに入れる。開発側だけのパッケージは開発側のジョブに入れる。
   - 共有のパッケージとテストの補助のパッケージは、テストのビルドの依存（`go list -tags test -deps -test <P>`）で決める。製品側だけのパッケージを含めば製品側のジョブに入れる。含まず、開発側だけのパッケージを含めば開発側のジョブに入れる。どちらも含まなければ製品側のジョブに入れる。
   - 両方を含むパッケージも製品側のジョブに入れる。この場合も分類は正しい（下の「割り当てと正しさ」）が、境界のテスト（3.9）が失敗する。
5. **各ジョブを走らせるディレクトリ:** ホストの構成の 1 つずつについて、各ジョブのパッケージの一覧のうち、その構成の `go list -tags test ./...` が列挙するものだけを `go list -tags test -deps -test` に渡し、モジュールのパッケージのディレクトリを集めて、構成の間の和をとる。一方の OS でだけビルドされるパッケージを、ほかの OS の `go list` に渡すと失敗するためである。製品側のジョブには、`GOOS=js GOARCH=wasm` でだけビルドされるパッケージのディレクトリも加える（R4）。

**割り当てと正しさ:** どのパッケージも、自分のジョブのテストのビルドの依存に入る。そのため、各ジョブを走らせるディレクトリは、そのジョブのテストのビルドが依存するパッケージのディレクトリを過不足なく含む。割り当ての規則は、どのジョブがどれだけ走るかを変えるだけで、AC-01 の正しさを変えない。

**設計の時点の割り当て（`4d6e3a00`、移動の前）:**

| パッケージ | 割り当て | 理由 |
|---|---|---|
| `internal/cachelock` | 製品側 | テストが `internal/ytdlpsource`（製品側だけ）を取り込む（H-08） |
| `internal/signalrun`・`internal/snapshottest`・`internal/strictjson` | 製品側 | テストが製品側だけのパッケージも開発側だけのパッケージも取り込まない |
| `internal/doctestutil`・`internal/godepstest`・`internal/udstest` | 製品側 | 同上 |
| `internal/llm/claude/testutil`・`internal/llm/openai/testutil`・`internal/pricing/testutil`・`internal/publisher/testutil`・`internal/writer/testutil` | 製品側 | テストが製品側だけのパッケージを取り込む |

**AC-16・AC-17 を満たすための既存のテストの直し（H-08）:** 設計の時点に、テストのビルドで開発側だけのパッケージを取り込む製品側のパッケージは 2 つあった。開発側のパッケージで、製品側だけのパッケージを取り込むものはなかった（`go list -tags test -deps -test` を各パッケージで比べた、`4d6e3a00`）。

- **`cmd/yt2column`:** 取り込むのは次のとおりである。
  - `adr_test.go`・`tasks_test.go` が `internal/tasknaming` を取り込む。
  - `fixpr_docs_test.go`・`review_mention_docs_test.go` が `internal/fixprguard` を取り込む。それを通して `internal/fixprguard/fixprguardtest`・`internal/cmdrunner`・`internal/cmdrunner/testutil`・`internal/ghci` も取り込む。

  どれも `internal/devguard` へ移すテストなので、移動で解消する。
- **`internal/llm/devfake`:** `deps_test.go:12` が `internal/privatefile` を取り込む。禁止の依存のパッケージのパスを、型（`reflect.TypeFor[privatefile.UnsafeError]().PkgPath()`、`deps_test.go:32`）から得るためだけである。
  - **直し方:** テストを移さずに、既存の `godepstest.MustPackagePath(t, "./internal/privatefile")`（`internal/godepstest/godepstest.go:182-220`）でパスを得て、取り込みを除く。`MustPackagePath` は、改名で消えたパスでは失敗するので、禁止の対象が何も指さない、空の確かめになることを防ぐ。`cmd/yt2column/devdeps_test.go:30` と `internal/extjob/deps_test.go:23-25` も同じ目的でこれを使う。
  - **AC-25 との関係:** `MustPackagePath` は、開発側だけの `internal/privatefile` のディレクトリを `go list` で引くので、このテストは製品側と開発側をまたいで読むテストになる。例外は設けず、規則（1.1）のとおり `internal/llm/devfake` を `DOC_GUARD_PKGS` に加える（3.10）。

### 3.3. 変更の分類

`internal/testsplit` は、変更したファイルの 1 つ 1 つに R1〜R7 のどれか 1 つを当てる。規則の当てはめと、ジョブの決め方を、別の型に分ける。前者は `internal/ciskip` も使い、後者は `testsplit classify` だけが使う。

```go
// Rule is the row of the classification table a changed path matched.
type Rule int

const (
	RuleUnset      Rule = iota // never returned for a classified path
	RuleClassifier             // R1: classifier files and build configuration
	RuleClaude                 // R2: under .claude/
	RuleDeletedPkg             // R3: under a package directory the change removed
	RulePackage                // R4: under a package directory at HEAD
	RuleExtension              // R5: under extension/
	RuleNonCode                // R6: non-code
	RuleOther                  // R7: anything else
)

// PackageDirs holds the HEAD and deleted package directories. It can be
// made only by ComputePackageDirs or by ParsePackageDirs, which validates
// the two list files.
type PackageDirs struct{ /* unexported */ }

func ParsePackageDirs(head, deleted []byte) (PackageDirs, error)
func (d PackageDirs) Rule(path string) Rule
func (d PackageDirs) MarshalHead() []byte
func (d PackageDirs) MarshalDeleted() []byte

// Triggers holds the package directories that trigger each Go test job.
type Triggers struct{ /* unexported */ }

// Jobs is the set of Go test jobs a change needs.
type Jobs struct {
	Product bool
	Dev     bool
}

func (t Triggers) Jobs(dirs PackageDirs, paths []string) (Jobs, []Decision)

// ErrPackageDirs is wrapped by every ParsePackageDirs failure.
var ErrPackageDirs = errors.New("testsplit: malformed package directory list")
```

- **`Decision`:** パス 1 つの判定で、パス、規則、R3 と R4 で選んだディレクトリ、走らせたジョブを持つ。ログ（3.4）のためにある。
- **HEAD のパッケージのディレクトリ:** 次の 3 つの `go list` が列挙するパッケージのディレクトリの和である。testsplit の分類と、ciskip に渡す一覧の両方で、この 1 つの定義を使う。
  - `go list -tags test ./...`（ホストの構成）
  - `go list -tags integration ./...`（ホストの構成）
  - `GOOS=js GOARCH=wasm go list -tags test ./...`

  ciskip の一覧が `js/wasm` だけのディレクトリを落とすと、`cmd/yt2column-wasm/x.md` を testsplit は R4、ciskip は R6 と分類し、AC-19 を満たさない。そのため、これらのディレクトリも一覧に含める。
- **消したパッケージのディレクトリ:** 変更の前のツリーで `.go` のファイルを直下に持つディレクトリのうち、HEAD のパッケージのディレクトリでないものである。変更の前のツリーは `git ls-tree -r -z --name-only <merge-base>` で読み、Go がパッケージとしないディレクトリ（パスの要素が `.` か `_` で始まるもの、`testdata`）を除く。
- **`.go` のファイルを持つが、どの `go list` も列挙しないディレクトリ:** 例えば、ホストでも `js/wasm` でもビルドされないディレクトリである。
  - 変更の前のツリーにもあれば、上の定義で消したパッケージのディレクトリに入るので、その下のファイルは `.md` を含めて R3 になり、両方を走らせる。ciskip でも非コードにならない。
  - この PR で新しく作ったディレクトリなら、`.go` のファイルは R7 で両方を走らせ、`.md` のファイルは R6 で、製品側と開発側のどちらも走らせない。
  - 今は、このようなディレクトリはない。`.go` のファイルを持つディレクトリ（Go が無視するものを除く）が HEAD のパッケージのディレクトリと一致することを、設計の時点に確かめた（`git ls-files` と上の 3 つの `go list`、`4d6e3a00`）。境界のテスト（3.9）も、これを確かめ続ける。
- **R1 のファイル:** R1 に当たるのは、次のファイルである。
  - `ClassifierDirs` の各ディレクトリの下のファイル
  - `extension/scripts/wasm-dep-dirs.sh`・`extension/scripts/has-extension-changes.sh`
  - `go.mod`・`go.sum`・`Makefile`・`.golangci.yml`・`.pre-commit-config.yaml`
  - `.github/workflows/` の下のファイル
- **パッケージのディレクトリの比べ方:** パスと、`/` で終わるディレクトリを、バイト列の前方一致で比べる（AC-01 の「ディレクトリの境界」）。R3 と R4 は、パスを含むディレクトリのうち最も深いものを選ぶ。パスを正規化しない（要件定義書 §4.2）。
- **ジョブの決め方:**
  - R1・R3・R7 は製品側と開発側の両方である。
  - R2 は開発側である。
  - R4 は、パスが属するパッケージのディレクトリを、走らせるディレクトリに持つジョブである（両方のこともある）。どのジョブもそのディレクトリを持たないとき（例えば、`-tags integration` でだけ列挙されるパッケージ）は、製品側と開発側の両方である。
  - R5・R6 はどちらでもない。
  - lint のジョブは、製品側と開発側のどちらかが走るときに走る。
- **ciskip が使うもの:** ciskip が使うのは、`ParsePackageDirs` と `PackageDirs.Rule` だけである。`Rule` が `RuleNonCode` のパスだけを非コードとする。`Triggers` は使わない。

### 3.4. `testsplit` のコマンドの契約

`cmd/testsplit` は 3 つのサブコマンドを持つ。終了コードは、どれも、引数を読めないとき `2`、そのほかの失敗のとき `1` である。`run` が `go test` を起動したときは、プロセスが `go test` に置き換わるので、終了コードは `go test` のものである。

- **`testsplit classify --base <rev> --result-file <path> --pkg-dirs <path> --deleted-pkg-dirs <path>`:** `check-changes` 専用である。
  - **入力:**
    - `git merge-base <rev> HEAD` を変更の前とし、`git -c core.quotePath=false diff -z --no-renames --ignore-submodules=none --name-only <merge-base> HEAD --` で変更したファイルの一覧を読む。`--ignore-submodules=none` は、変更が足す `.gitmodules` の `ignore` の設定が gitlink の変更を一覧から隠さないためである。今の通常の分類の `origin/main...HEAD` と同じ範囲である。
    - 一覧が空のときは、`<merge-base>^{tree}` と `HEAD^{tree}` を比べる。違えば、差分の読み取りの失敗として両方を走らせる。同じなら、変更したファイルのない PR として、どちらも走らせない（AC-04）。
    - git は `internal/cmdrunner` の `GitHardening` を付けて起動する。
  - **時間の上限:** git と `go list` の 1 回の呼び出しは 60 秒まで、`classify` の全体は 5 分までとする。超えたときは両方を走らせる。`check-changes` の `timeout-minutes: 10` に達してジョブそのものが失敗し、後のジョブがすべて走らなくなることを防ぐためである。
  - **出力のファイル:**
    - **書く順序:** `--pkg-dirs` に HEAD の一覧、`--deleted-pkg-dirs` に消した一覧、最後に `--result-file` の結果を書く。どれも、同じディレクトリの一時ファイルに書いてから名前を変える。結果のファイルを最後に書くので、結果のファイルが正しい形なら、2 つの一覧は書き終わっている。
    - **結果:** `product=<true|false>\ndev=<true|false>\nreason=<理由>\n` の 3 行である。理由の値は §4 のとおりである。
    - **一覧:** リポジトリのルートからの相対のディレクトリを `/` で終え、1 行に 1 つずつ、辞書順に並べる（`PackageDirs.MarshalHead` と `MarshalDeleted`）。同じ入力に同じ出力を返すためである。
    - **失敗のとき:** 理由が `none` でないときは、2 つの一覧を空にする。
  - **ログ（標準出力）:**
    - **1 行目:** 結果と理由を書く（例: `testsplit: product=true dev=false reason=none`）。
    - **2 行目と 3 行目:** 各ジョブを `true` にした最初のパスを、それぞれ 1 行で書く（例: `testsplit: product first set by "internal/writer/prompt.go" rule=R4 dir="internal/writer/"`）。
    - **続く行:** パスごとに、規則、R3 と R4 で選んだディレクトリ、走らせたジョブを 1 行で書く。行の数には上限（1,000 行）を設け、超えた分は件数だけを書く。上の 2 行は上限の外なので、どのジョブがなぜ走ったかは、常にログから分かる。
    - **パスの書き方:** パスと、R3 と R4 で選んだディレクトリは Go の `%q` の形で書く。制御文字がログの行を壊さず、パスが `::` で始まる GitHub Actions のワークフローのコマンドとして読まれないためである。
    - **`go list` が失敗したとき:** その標準エラーの先頭の最大 4 KiB を `%q` の形で添える。
- **`testsplit packages product|dev`:** make のターゲット専用である。
  - そのジョブのパッケージの一覧を、`./` で始まるパターン（例: `./internal/writer`）の形で 1 行に 1 つ、辞書順に書く。一覧は、走らせるホストの `GOOS` の `go list -tags test,race ./...` が列挙するパッケージだけに絞る。ほかの OS でだけビルドされるパッケージや、`race` のタグでビルドされないパッケージを渡すと、`go test -race`（3.8 の 4 つのターゲット）がそのホストでビルドできずに失敗するためである。
  - `go list` が失敗したとき、一覧が空のときは、標準出力に何も書かず、標準エラーに `testsplit: ` で始まる 1 行の理由（`go list` の標準エラーの先頭を添える）を書いて、`1` で終わる。
  - 時間の上限は `classify` と同じである。
- **`testsplit run product|dev -- <go test のフラグ>`:** make のターゲット専用である。
  - `packages` と同じ一覧を求め、フラグ、一覧のパッケージの順に並べて、`PATH` の `go` を `go test` として `syscall.Exec` で起動する。プロセスが `go test` に置き換わるので、make へ送られたシグナルは `go test` に直接届く。
  - 環境は、呼び出した側のものを加工せずに渡す（`GIT_*` を除く加工も、`GOFLAGS` などの置き換えも、しない）。`go test` が、手で走らせたときと同じ環境で動き、ビルドキャッシュとテスト結果キャッシュを共有する。`go list` の環境は、`packages` と同じく、ツールが固定する。
  - 次のときは、`go test` を起動せずに、標準エラーに `testsplit: ` で始まる 1 行の理由を書いて `1` で終わる。`go list` の失敗、空の一覧（`packages` と同じ理由の行）、シグナルで止められた後、`go` が見つからないか起動に失敗したとき。`--` がない、フラグが 1 つもない、側の名前が `product` と `dev` のどちらでもないときは、使い方を書いて `2` で終わる。
  - 標準出力には何も書かない。

### 3.5. CI のワークフロー

`.github/workflows/ci.yml` の変更は次のとおりである。

- **`check-changes` の「Classify changed files」の手順:**
  - 今の `grep` による分類（`.github/workflows/ci.yml:40-57`）を、`go run ./cmd/testsplit classify` に置き換える。手順の環境に `GOTOOLCHAIN: local` を置く。
  - **分類のツールの外での確かめ:** 手順のシェルは、`testsplit` とは別に、`git diff -z --no-renames --ignore-submodules=none --name-only` で変更したファイルを読む。R1 のパス（`ClassifierDirs` の各ディレクトリと、ビルドの設定のファイル）の固定の一覧に 1 つでも当たれば、`testsplit` の結果にかかわらず両方を `true` にする（`has-extension-changes.sh` と同じく、`case` のパターンで比べる）。分類のツールの誤りが、自分のパスを変更の一覧から落とす場合にも、R1 を働かせるためである。シェルの一覧が `ClassifierDirs` とビルドの設定のファイルに一致することは、`internal/testsplit` のテストが `ci.yml` を読んで確かめる。
  - `go run` が `0` 以外で終わったとき、結果のファイルが 3 行の形でないときは、両方を `true` にし、`testsplit: fallback to both sides (<理由>)` の形で 1 行を出す（AC-07）。
  - `pkg-dirs-ok` を `true` にするのは、`go run` が `0` で終わり、結果のファイルが正しい形で、理由が `none` のときだけである。それ以外は `false` にする。
  - 拡張の分類の部分（`.github/workflows/ci.yml:59-80`）は変えない。
- **出力:** `has-code-changes` をやめ、`has-product-changes` と `has-dev-changes` を出す。`has-extension-changes` は今のままである。
- **「Finalize change classification」の手順:**
  - ciskip を呼ぶ条件を、「product・dev・extension のどれかが `true`」にする。
  - ciskip には `--pkg-dirs`・`--deleted-pkg-dirs`・`--pkg-dirs-ok` を渡す。
  - ciskip が `skip=true` を書いたときは、3 つの出力をすべて `false` にする。
- **テストのジョブ:** `test`（表示名 `Test`）を、`test-product`（表示名 `Test (product)`）と `test-dev`（表示名 `Test (dev)`）に分ける。
  - **製品側のジョブ:** `make test-product-ci`・`make test-parse-norace`・`make build` を、この順に別々の手順で走らせる（AC-11）。
  - **開発側のジョブ:** `make test-dev-ci` を走らせる（AC-12）。
  - **共通:** 手順の前の checkout と Go のセットアップには、今の `Test` ジョブと同じアクションと版を使う。
- **lint のジョブ:** `if:` を `needs.check-changes.outputs.has-product-changes == 'true' || needs.check-changes.outputs.has-dev-changes == 'true'` にする。`needs` は `check-changes` のままで、ほかの行は変えない（AC-14）。
- **権限:** 変えない（§5.2）。

**ジョブの名前に依存する場所（H-03）:**

- **リポジトリの中:** `internal/ciskip/github.go:31-46` のジョブの表示名の一覧と、それを使う `internal/ciskip` のテストだけである。リポジトリの外の必須のステータスチェックはない（1.2）。
- **`internal/ghci`:** `mergepr` と `/runpr` の CI の確かめに使う。チェックの集まりをワークフローの名前で束ね（`internal/ghci/ghci.go:956`）、結論を見るだけで、ジョブの名前は見ない。
- **ジョブを分ける前から開いていた PR:** ジョブを分けた後、その PR に文書だけのコミットを足すと、親コミットの実行には古い `Test` があり、新しい 2 つのジョブがない。ciskip は `ReasonParentJobsInvalid` でスキップしない（`internal/ciskip/github.go:986-1003`）。そのため、その 1 回だけ重いジョブが走る。安全な方へ倒れるので、手当てはしない。

### 3.6. `internal/ciskip` の変更（F-003）

変更は AC-22 の 3 つに限る。

- **非コードの規則（AC-19）:** `isNonCodePath`（`internal/ciskip/git.go:196-201`）を、`PackageDirs.Rule` が `RuleNonCode` を返すかどうかに置き換える。R1・R2・R3・R4・R5・R7 は非コードでないので、今と同じくスキップしない。
- **パッケージのディレクトリの一覧の入力と検証（AC-20）:**
  - **引数:** `--pkg-dirs`・`--deleted-pkg-dirs`・`--pkg-dirs-ok` の 3 つを足す。
  - **読み取り:** ciskip は、2 つのファイルを今の `validateDepDirsFile` と同じく読む（普通のファイルだけを、ブロックせずに開き、上限の大きさまで読む）。そのうえで、中身を `testsplit.ParsePackageDirs` で検証する。
  - **検証の規則:** 検証の規則は `internal/testsplit` に 1 か所だけあり、書く処理（`MarshalHead`・`MarshalDeleted`）とともに、往復のテストで確かめる。規則は次のとおりである。
    - 64 KiB 以下である
    - NUL も CR も含まない
    - 各行が `/` で終わる相対のディレクトリで、`/` で始まらず、`.` と `..` の要素を持たない
    - 同じ行が 2 度出ない
    - HEAD の一覧は空でない
    - 消した一覧は空でもよい
  - **スキップしない場合:** 次のどれかに当たるときは、新しい `Reason`（`ReasonPkgDirsFailed`、値 `pkg_dirs_failed`）でスキップしない。
    - `--pkg-dirs-ok` がちょうど `true` でない
    - 読めない
    - 検証で拒否した
  - **`--pkg-dirs-ok` を求める理由:** 形の検証だけでは、行の区切りで途中まで書いた一覧を見分けられないので、testsplit が分類を終えたことを別に求める。今の `--wasm-dep-dirs-ok` と同じ形である。
- **親コミットのジョブの一覧（AC-21）:** `requiredJobNames`（`internal/ciskip/github.go:41-46`）の `Test` を、`Test (product)` と `Test (dev)` に置き換えて 5 つにする。

**`CLAUDE.md` の例外の直し:** `isNonCodePath` を置き換えると、[CLAUDE.md](../../../CLAUDE.md) の「Declare, don't infer」の `internal/ciskip` の例外の「the non-code path rule」の範囲が変わる。そこで、その例外と、`internal/testsplit` の新しい例外（§5.3）を、同じ PR で直す。

### 3.7. テストの移動（F-004、H-01）

`cmd/yt2column` のテストを、次の 3 つに分ける。テストの関数ごとの行き先と、パッケージのディレクトリの外で読むファイルは、付録 A にある。

- **`cmd/yt2column` に残すもの:** CLI と製品のコードを動かすテストと、製品の文書を製品のコードの値と照合するテストである。
  - **CLI と製品のコードのテスト:** `run_test.go`・`cost_test.go`・`token_test.go`・`outpath_test.go`・`signal_test.go`・`integration_env_test.go`・`integration_test.go`・`devdeps_test.go` である。
  - **製品の文書のガード:** `docs_test.go`・`readme_sync_test.go`・`readme_structure_test.go`・`extension_docs_test.go`・`devbuild_docs_test.go`・`output_layout_docs_test.go`・`store_listing_test.go`・`copied_transcript_docs_test.go` である。
  - **`makefile_test.go`:** 製品のターゲットを確かめる 6 つのテストを残す。
  - **`docpaths_test.go` の `TestDocPathRefs`:** 補助の関数の単体のテストで、その関数は製品の `TestReadmeLinks` も使う。
  - **`TestMain`:** 残し、子のプロセスの振り分けとループバックの代理だけを持たせる。
- **`internal/devguard` へ移すもの（`doc-guard` で走る）:** 開発プロセスの文書ガードである。
  - **ファイルごと移すもの:** `adr_test.go`・`tasks_test.go`・`settings_test.go`・`skills_docs_test.go`・`doc_guard_docs_test.go`・`fixpr_docs_test.go`・`review_mention_docs_test.go`・`git_env_test.go`・`deadcode_test.go` のテストである。
  - **ファイルの一部を移すもの:**
    - `docpaths_test.go` の `TestInstructionDocsIncludeSkills` と `TestInstructionDocPaths`
    - `makefile_test.go` の開発のターゲットを確かめる 6 つのテスト（`TestPreCommitGoTestMatchesMakeTest`・`TestMakeDocGuardTargets`・`TestMakeDocGuardOutput`・`TestCoverageCompareRecipes`・`TestCoverageCompareRecipeForwardsSignal`・`TestCoverageCompareDocumented`）
  - **スクリプトのテストのファイルに同居するもの:** スクリプトを走らせない文書ガードなので、`internal/devguard` へ移す。
    - 呼び出しの箇所のガード（`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`）
    - `review_records_test.go` の `TestRecordLinePrefixesDistinct`・`TestRecordCommitsCheckMention`。この 2 つは文書だけを読み、要件定義書 §6 のスクリプトのテストに当たらないので、AC-26 によって `doc-guard` に残す。
  - **新しいテスト:** 新しい 4 つの make のターゲットのフラグを固定するテストも、ここに置く（3.8）。
- **`internal/devscripts` へ移すもの（開発側のジョブだけで走る）:** 要件定義書 §6 のスクリプトのテストである。
  - **テストのファイル:**
    - `review_records_test.go`（上の 3 つを除く）
    - `high_review_decision_test.go`（呼び出しの箇所のガードを除く）
    - `adr_candidates_docs_test.go`（同）
    - `cross_check_state_docs_test.go`
    - `harness_mapping_cases_test.go`
    - 本書で要件定義書 §6 に加えたフィクスチャを確かめるテスト（`fixture_snapshot_test.go`）
  - **補助と試料:** 補助の `test_helpers_bash.go`・`test_helpers_gitfixture.go` と、`testdata/review_records/` も移す。
  - **`TestMain`:** フィクスチャの写しを用意する部分（今の `TestMain` の `snapshottest` の部分、`cmd/yt2column/main_test.go:61-77`）は、`internal/devscripts` の新しい `TestMain` に置く。

**タスク 0137 の後の当てはめ（H-04）:** 実装は 0137 の後に始め、そのときのテストに要件定義書 §6 の定めを当てはめる。

- **起動スクリプトのテスト:** 0137 の設計は、このテストを `cmd/yt2column` に置く（[0137 設計書](../0137_decision_script_language/02_architecture.md) §3.7）。このテストは `.claude/` の下のスクリプトを走らせるので、`internal/devscripts` へ移す。
- **`internal/decide` のテスト:** 0137 がここに置くテストは開発側のパッケージのテストなので、`internal/decide` に置いたまま開発側のジョブで走る。

**2 つ以上のパッケージが使う補助:** 付録 A.4 のとおり、2 つ以上のパッケージが使う補助の関数と変数がある（例: `repositoryRoot`・`codeSpanRE`・`allowlistedEnv`・`requireSerial`・`docPathRefs`）。次のどちらかで扱い、どちらにするかは補助ごとに計画で決める。

- **写す:** 小さな補助は、それぞれのパッケージに写す。
- **補助のパッケージに置く:** `internal/doctestutil` などのテストの補助のパッケージに、公開して置く。このとき、その補助のパッケージは、製品側と開発側のどちらの `_test.go` でないファイルからも取り込まない。取り込むと、補助のパッケージが取り込んだ方（製品側か開発側）のパッケージになり、境界のテスト（3.9）が失敗する。
- **`cmd/yt2column/test_helpers.go` の補助:** このファイルは `internal/config`・`internal/llm` などの製品のパッケージを取り込むので、`internal/devguard` からは使わない。

**移動の確かめ（AC-27・AC-28）:**

- **関数の中身:** 移すテストの関数の中身は、AC-27 が許す直し（パッケージの宣言、import、補助の名前の参照、相対パス）のほかは変えない。新しいターゲットの確かめは、新しいテストの関数に置く（3.8）。
- **コミットごとの確かめ:** テストを移すコミットごとに、その親を BASE とする `make coverage-compare` を走らせる。
- **対応の確かめ:** 移動の前後のテストの関数の対応は、計画で一時的なスクリプトとして確かめる。
- **`TestMain`:** `cmd/yt2column` の関数が残り、`internal/devscripts` に新しい関数ができる。残る関数が名前の対応を満たすので、新しい関数は AC-27 の対応の外の追加である。

### 3.8. make のターゲット（F-005、H-05・H-06）

| ターゲット | 用途 | パッケージ | フラグ | 続けて走らせるもの |
|---|---|---|---|---|
| `test-product` | 手元 | `testsplit run product` | `-tags test -race -v` | `make test-parse-norace` |
| `test-dev` | 手元 | `testsplit run dev` | `-tags test -race -v` | なし |
| `test-product-ci` | CI の製品側のジョブ | `testsplit run product` | `-tags test -race -count=1` | なし（`test-parse-norace` と `build` は CI の別の手順） |
| `test-dev-ci` | CI の開発側のジョブ | `testsplit run dev` | `-tags test -race -count=1` | なし |

- **レシピ:** 4 つとも、次の 2 行で始まる。`test-product` だけは、その後に `$(MAKE) test-parse-norace` の行がある。
  - 1 行目は、`make coverage-compare` と同じ go の環境（`COVERAGE_COMPARE_GOENV`）で `testsplit` を `build/testsplit` へビルドする。ユーザーの go の設定が、このビルドを変えないようにするためである。`build/` は `make build` と `make clean` が扱う場所で、一時的なディレクトリではないので、後始末の `trap` は要らない。再ビルドは、ソースが変わらなければ go のビルドキャッシュで終わる。ビルドが失敗したときは、make が 2 行目の前で止まる（AC-31）。
  - 2 行目は、`build/testsplit run <product|dev> -- <表のフラグ>` を走らせる。一覧の取得、空の一覧の拒否、`go test` の起動は、`testsplit run` が Go で行う（3.4）。失敗の扱いは、そこの単体のテストで確かめる（7.2）。
  - ビルドは固定した go の環境で行い、実行は呼び出した側の環境で行う。2 つを分けるので、`go test` の環境が `make test` と同じになり、結果キャッシュが共有される。`go run` では、固定した環境が `go test` にも渡るので、この形にしない。
  - `go test … $$(…)` のように 1 行で渡すと、失敗したときに空の一覧になり、`go test` が今のディレクトリを走らせるので、この形にはしない。
  - `test-product` の `$(MAKE) test-parse-norace` は、`make test` と同じく、レシピの別の行に置く。GNU make は、`$(MAKE)` を含むレシピの行を `-n` でも実行するので、ビルドと同じ行にすると、`make -n` で本物のビルドが走る。下のフラグの固定のテストが、`make -n` で何も走らないことも確かめる。
- **`make test`:** レシピを変えない（AC-30）。
- **`make test-ci`:** 残す（1.2）。`CLAUDE.md` の記述を「CI と同じフラグとカバレッジで全体を走らせる手元のターゲット」に改める。
- **フラグの固定（AC-32）:** `internal/devguard` に新しいテストの関数を置き、4 つのターゲットを、偽の `go` と代わりの `testsplit` で実際に走らせて、次を確かめる。
  - `testsplit` に `run <product|dev> -- <表のフラグ>` を渡すこと。手元用のフラグは、`make test` の 1 つ目の `go test` のフラグ（`make -n test` で読む）と同じであること
  - ビルドが、`./cmd/testsplit` を、`COVERAGE_COMPARE_GOENV` の環境で、`TESTSPLIT`（テストでは一時的なディレクトリを指す）へ出すこと。`build/` に偽のツールを置くと、次の本物のビルドが、オブジェクトファイルでないとして断るので、テストは出力先を替える
  - `make` 自身は `go test` を走らせず、`test-product` だけが `make test-parse-norace` の `go test` を 1 回走らせること
  - `make -n` では、ビルドも `testsplit` も走らないこと

  実際に走らせて確かめるのは、`make -n` の出力の文言の写しを避けるためである。`$(MAKE)` を含む行を別にしてあれば、`make -n` はレシピを表示するだけで、ビルドも `testsplit` も走らせない。今の `TestPreCommitGoTestMatchesMakeTest` は、移した後も中身を変えない。
- **キャッシュの共有の確かめ:** `make test-dev` の後に、同じフラグの `go test -tags test -race -v` を手で走らせ、結果が `(cached)` になることを、実装のときに確かめた。置き換えで環境を変えないことは、`cmd/testsplit` の単体のテストが、偽の `go` で確かめる（7.1）。

### 3.9. 境界のテスト（H-07）

`internal/testsplit` に、実際のモジュールの製品側と開発側とジョブを求めて確かめるテストを置く。`internal/testsplit` は `DOC_GUARD_PKGS` に入るので、このテストはすべての PR で走る。

- **境界:** 製品側のジョブの各パッケージのテストのビルドの依存が、開発側だけのパッケージを含まない。開発側のジョブの各パッケージのテストのビルドの依存が、製品側だけのパッケージを含まない（AC-16・AC-17・AC-24）。
- **分割（AC-13）:**
  - `go list -tags test ./...` の各パッケージが、ちょうど一方のジョブの一覧にある。
  - `.go` のファイルを持つディレクトリ（Go が無視するものを除く）が、HEAD のパッケージのディレクトリと一致する（3.3）。
- **宣言との一致（H-02）:**
  - 求めた共有のパッケージが宣言と一致する。
  - 宣言した起点がどれも存在する。
  - `cmd/` の下のコマンド（ホストと `js/wasm` の和）が、`ProductRoots`・`ProductWasmRoots`・`DevCommands` のどれかちょうど 1 つにある。
  - `ci.yml` の「Classify changed files」の手順の、R1 のパスの固定の一覧（3.5）が、`ClassifierDirs` とビルドの設定のファイルに一致する。
  - `ClassifierDirs` が、`cmd/testsplit` と `cmd/ciskip` のテストでないコードの実際の依存（ホストの構成）をすべて含む。
- **AC-16・AC-17 の例:**
  - `internal/writer`・`internal/transcript`・`internal/ytdlpsource` のディレクトリが、開発側のジョブを走らせるディレクトリにない。
  - `internal/chief`・`internal/privatefile` のディレクトリが、製品側のジョブを走らせるディレクトリにない。
- **コンパイルの依存に現れない読み取り:**
  - パッケージのディレクトリの下に、シンボリックリンク（`git ls-files -s` のモード `120000`）がない。
  - 各パッケージの `EmbedFiles`・`TestEmbedFiles`・`XTestEmbedFiles` が、そのパッケージ自身を最も深いパッケージとするパスだけを指す。

  どちらも今はない（`4d6e3a00` で確かめた）。あれば、R4 の「最も深いパッケージ」の割り当てが、ファイルを読むテストのジョブを外しうる。

このテストはモジュールのすべてのパッケージを読むので、`doc-guard` のパッケージに置く（1.1）。手元の `make test` で、キャッシュされた結果が古いまま使われないように、`internal/godepstest` の `trackSources` と同じく、読んだソースをテスト結果キャッシュの鍵に含める。`internal/testsplit` は移したテストのパッケージではないので、AC-29 の対象の外である。

### 3.10. `doc-guard` の対象（AC-26・AC-34）

`Makefile` の `DOC_GUARD_PKGS` を、次のとおりにする。

- **加える:** `./internal/devguard`・`./internal/testsplit`・`./internal/config`・`./internal/coveragecompare`・`./internal/llm/devfake`
- **残す:** `./cmd/yt2column`（製品の文書ガードを持つため）
- **加えない:** `./internal/devscripts`（AC-25）

今 `doc-guard` が走らせるテストのうち、スクリプトのテストでないものは、`cmd/yt2column` に残るか `internal/devguard` に移るので、すべて走り続ける（AC-26）。今の `TestMakeDocGuardTargets` は、一覧に `./cmd/yt2column` が含まれることだけを確かめるので（`cmd/yt2column/makefile_test.go:563-565`）、変えずに通る。`DOC_GUARD_PKGS` が `./internal/devguard` を含むことは、`internal/devguard` の新しいテスト `TestDocGuardRunsDevGuards` が確かめる（1.2.1）。製品側と開発側をまたいで読むテストのパッケージを含むことは、一度きりの `_checks/doc_guard_tests.sh` が確かめる。

これで `doc-guard` は、文書を読むテストのほかに、製品側と開発側をまたいで読むテストも走らせる。そこで、`doc-guard` を「すべての PR で走らせるガード（文書ガードと、製品側と開発側をまたいで読むテスト）」と定める。これを述べる箇所は 3 つあり、同じ PR で直す。

- Makefile の `doc-guard` の前のコメント（`Makefile:129`）
- `CLAUDE.md` の「Test Commands」の `make doc-guard` の項
- ADR-0016

### 3.11. 文書と ADR の更新（F-006・F-007）

- **`CLAUDE.md`:**
  - 「Test Commands」に 4 つのターゲットの項目を足し、`make test-ci` と `make doc-guard` の項を改める（AC-33、3.8・3.10）。
  - 「Development Notes」の CI の説明（`Test` ジョブと非コードの範囲）を直す（AC-36）。
  - 移すテストのパッケージを名指す箇所（`TestGitIsNotXcrunStub` を `cmd/yt2column` のテストとして書く箇所など）を直す（AC-35）。
  - 「Declare, don't infer」に `internal/testsplit` の例外を足し、`internal/ciskip` の例外の範囲を直す（3.6・§5.3）。
- **`Makefile` のコメント:** 3.10 のとおりに直す。
- **`docs/dev/conventions/dev_tools.md`:** CI 専用ツールと都度ビルド型ツールの一覧に `testsplit` を加える。
- **`docs/dev/conventions/package_reference.md`:** `internal/testsplit`・`cmd/testsplit`・`internal/devguard`・`internal/devscripts` の行を足す（AC-35）。
- **移すテストを名指すほかの文書:** 付録 A.3 のとおりに直す（AC-35）。
  - [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の「結果」が `make test-ci` のフラグを「`cmd/yt2column` のガードテストが確かめる」と書く箇所は、`internal/devguard` に直す。
  - タスクの文書は直さない。
- **ADR:**
  - **ADR-0057:** 本書で決めたことを、本 PR で加えた。決定の下の食い違いの文は、実装の後に消す（AC-37・AC-39）。
  - **ADR-0054・ADR-0038:** 要件の時点で更新済みである。決定の下の食い違いの文を、実装の後に消す（AC-38・AC-39）。
  - **ADR-0016:** 本 PR で、スクリプトのテストの範囲を広げ、製品側と開発側をまたいで読むテストを `doc-guard` に置くことを足した。決定の下の食い違いの文を、実装の後に消す（AC-38・AC-39）。
  - **索引:** [ADR の索引](../../dev/adr/README.md) の題は変わらないので、直さない。

### 3.12. コンポーネントの責務

| ファイル | 種類 | 責務 | 変更で直すテスト |
|---|---|---|---|
| `cmd/testsplit/main.go` | 新規 | 3 つのサブコマンドの引数を読み、`internal/testsplit` を呼び、出力のファイルと終了コードを書く。`run` は一覧を検査して `go test` に置き換わる | 新しいテスト |
| `internal/testsplit/`（`.go`） | 新規 | 起点と分類のツールの宣言、製品側と開発側とジョブの一覧、規則の表、パッケージのディレクトリの一覧の読み書き、変更の一覧の読み取り、上限と時間の上限 | 新しいテスト（境界のテストを含む） |
| `internal/ciskip/git.go`・`ciskip.go`・`github.go` | 変更 | 3.6 のとおり | `internal/ciskip/git_test.go`（非コードの表）、`github_test.go`（ジョブの一覧）、`ciskip_test.go` |
| `cmd/ciskip/main.go` | 変更 | 3 つの引数を足す | `cmd/ciskip/main_test.go`、`internal/ciskip/workflow_pin_test.go`（フラグの一致） |
| `.github/workflows/ci.yml` | 変更 | 3.5 のとおり | `internal/ciskip/workflow_pin_test.go`（`TestCIWorkflowCheckChangesPin`・`TestCIWorkflowCheckStepExecution`）、`internal/transcript/makefile_test.go` の `TestCIRunsParseNorace`（`ci.yml` の `make test-parse-norace` の手順を確かめる）、`internal/ghci/workflows_test.go`、`extension/test/repository.test.ts`（「Classify changed files」の手順の形を確かめる、`:212-232`） |
| `Makefile` | 変更 | 4 つのターゲットを足し（`testsplit` のビルドと `testsplit run` の 2 行）、`DOC_GUARD_PKGS` とコメントを直す | 新しいフラグの固定のテスト（3.8） |
| `internal/devguard/`（`_test.go`） | 新規 | 3.7 の文書ガードと、3.8 のフラグの固定のテスト | — |
| `internal/devscripts/`（`_test.go`・`testdata/`） | 新規 | 3.7 のスクリプトのテスト | — |
| `cmd/yt2column/` のテストのファイル | 変更・削除 | 3.7 のとおり | — |
| `internal/llm/devfake/deps_test.go` | 変更 | `internal/privatefile` の取り込みを除く（3.2） | 自身 |
| `internal/doctestutil/` | 変更（必要なとき） | 2 つ以上のパッケージが使う補助（3.7） | 自身 |
| `CLAUDE.md`・`AGENTS.md`・`docs/dev/` の下（ADR を含む）・`.claude/` の下の文書 | 変更 | 3.11 のとおり | 文書ガード |

`make test-ci` を残すので、`make test-ci` を名指すテストのコメント（`internal/llm/claude/claude_test.go:894`・`internal/llm/deepseek/deepseek_test.go:930`・`internal/llm/openai/makefile_test.go:43`・`internal/publisher/display_render_race_test.go:10` ほか）は、書き換えなくても誤りにならない。ただし、CI がそのターゲットを呼ぶと読める書き方のものは、実装で直す。

## 4. エラー処理の設計

`testsplit classify` は、失敗をエラーで返さず、理由を持つ「両方を走らせる」結果にする。理由は宣言した値の 1 つで、結果のファイルとログの 1 行目に出す。`internal/ciskip` の `Reason` と同じく、ゼロ値を安全側に、値を英小文字と `_` にする。

```go
// Reason says why both Go sides run regardless of the changed files.
// Its zero value is not a valid result; classify always sets one.
type Reason string

const (
	ReasonUnspecified    Reason = ""
	ReasonNone           Reason = "none"              // classified from the paths
	ReasonDiffFailed     Reason = "diff_failed"       // git merge-base or diff failed, its output is malformed, or the diff is empty while the trees differ
	ReasonDiffTooLarge   Reason = "diff_too_large"    // the changed-path list exceeds the size or count limit
	ReasonTreeFailed     Reason = "tree_failed"       // git ls-tree of the base failed, is malformed, or exceeds the limit
	ReasonGoListFailed   Reason = "go_list_failed"    // a go list run failed or printed nothing
	ReasonGoListOutside  Reason = "go_list_outside"   // go list printed a directory outside the repository
	ReasonGoListTooLarge Reason = "go_list_too_large" // a go list output exceeds the size or line limit
	ReasonTimeout        Reason = "timeout"           // a command or the whole run exceeded its time limit
	ReasonUndeclaredCmd  Reason = "undeclared_command" // a command under cmd/ is in no declaration
)
```

- **理由と出力の関係:**
  - `ReasonNone` 以外のとき、結果は必ず両方 `true` である。
  - `ReasonNone` で両方 `true` のときは、規則で両方になったことを表す。その根拠は、ログの 2 行目と 3 行目（各ジョブを `true` にした最初のパス）に出る。
- **一覧のファイル:** `ReasonNone` 以外のときは、2 つの一覧を空にする。ciskip は、`--pkg-dirs-ok` が `true` でなく、HEAD の一覧も空なので、スキップしない（AC-20）。
- **`testsplit packages` と `testsplit run` の失敗:** 3.4 のとおり、標準エラーに理由を書いて `1` で終わる。`run` は `go test` を起動せず、make のターゲットはそこで止まる。
- **ワークフローでの失敗:** `go run` の失敗と、結果のファイルの形の誤りのときは、ワークフローのシェルが両方 `true` にして、`testsplit: fallback to both sides (<理由>)` の形で 1 行を出す。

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

- **信頼の前提:**
  - `pull_request` のワークフローは、PR の木のワークフローと分類のツールのコードで走る。PR の作者は、それらを書き換えて、テストのジョブを走らせないようにできる。これは今の `check-changes`（PR の `ci.yml` の `grep`、`go run ./cmd/ciskip`）と同じで、新しい危険ではない。守るのはマージの前のレビューである（[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) の前提と同じ）。
  - 分類のツールとその依存のパッケージ（`ClassifierDirs`）、ワークフローは R1 なので、それらを変えた PR では製品側と開発側の両方が走る（3.1）。悪意でなく誤りで分類のツールを壊した PR でも、テストの押し漏れを生まない。
- **変更したファイルのパス（要件定義書 §4.2）:**
  - **形:** NUL で区切った一覧として読む。空の出力は変更したファイルのない一覧として受け入れる（`internal/ciskip/git.go:173-176` の `parseDiffZ` と同じ）。空でない出力は、最後の要素も NUL で終わることを求め、長さ 0 の要素を拒否する。
  - **上限:** 16 MiB と 100,000 件である。16 MiB は、`internal/ciskip` の git の出力の上限 `defaultGitMaxOutput`（`internal/ciskip/ciskip.go:208`）と同じである。
  - **拒否と超過:** 両方を走らせる（`ReasonDiffFailed`・`ReasonDiffTooLarge`）。
  - **比べ方:** パスを正規化しない。制御文字はそのまま持ち、比べるのはバイト列の前方一致だけである。ログには `%q` で書く（3.4）。
- **`go list` の出力（要件定義書 §4.2）:**
  - **形:** 1 行に 1 つの絶対パスとして読み、シンボリックリンクを解決したうえで、リポジトリのルートの下にあることを求める。
  - **拒否:** 次のときは両方を走らせる。
    - ルートの下でないもの（`ReasonGoListOutside`）
    - 空の出力と失敗（`ReasonGoListFailed`）
    - 1 回の出力が 16 MiB か 10,000 行を超えるもの（`ReasonGoListTooLarge`）
  - **規模:** 設計の時点の手元の計測では、`go list -tags test -deps -test ./...` の出力は約 200 行で、0.4 秒ほどで終わる。
- **`git ls-tree` の出力:** `-z` の NUL で区切った一覧として読み、変更したファイルの一覧と同じ形と上限で拒否する（`ReasonTreeFailed`）。設計の時点のツリーは約 1,800 ファイル、84 KB である。
- **ciskip が読む一覧（要件定義書 §4.2、AC-20）:** 3.6 のとおりである。上限は、今の `--dep-dirs` と同じ 64 KiB とする。今のパッケージのディレクトリは 70 個ほどで、数 KiB に収まる。
- **時間:** 3.4 の時間の上限で、git と `go list` が止まらない場合も両方を走らせる（`ReasonTimeout`）。
- **権限とネットワーク:**
  - ワークフローの権限は変えない。今は、ワークフローの全体が `contents: read` で、`check-changes` だけが `actions: read` と `checks: read` を持つ（`.github/workflows/ci.yml:7-19`）。
  - `testsplit` の手順の環境に `GH_TOKEN` は置かない。
  - 子の `go` は `GOTOOLCHAIN=local` と `GOPROXY=off` で走らせ、モジュールと toolchain を取りに行かせない。`go run` そのものも、手順の環境の `GOTOOLCHAIN: local` で走る。
  - 書き込むのは `RUNNER_TEMP` の下の 3 つのファイルとその一時ファイルだけである。

### 5.3. 「Declare, don't infer」の例外

`internal/testsplit` は、外部の値の中身で振る舞いを選ぶ。

- **範囲:** 振る舞いを選ぶのに使うのは、次の値である。
  - 変更したファイルのパス（R1〜R7 の前方一致と、`.md` の拡張子）
  - `go list` の出力のディレクトリ
  - `git ls-tree` の出力のパス
  - `git merge-base` と `git rev-parse --verify` が出すコミットの ID の行と、2 つのツリーの ID が同じかどうか
  - HEAD のパッケージのディレクトリのうち `cmd/` の下のものが、宣言した起点かどうか
  - パッケージのディレクトリの一覧のファイルの行
- **理由:** これらは git と `go` と testsplit 自身が書く値で、型で表せない。また、パスで分類することがツールの目的である。
- **境界:** 受け入れる形でない入力は、直さずに両方を走らせるか（`classify`）、拒否する（`ParsePackageDirs`）。

`internal/ciskip` の非コードの規則は、この分類を使うものに変わる。どちらも、`CLAUDE.md` の例外の段落を、実装と同じ PR で直す。

### 5.4. 信頼の境界のガード

`fixprguard` の呼び出しの箇所とメンションの確かめのテスト（`fixpr_docs_test.go`・`review_mention_docs_test.go`）と、判定のスクリプトの呼び出しの箇所のガード 3 件は、`internal/devguard` へ移り、`doc-guard` ですべての PR で走り続ける（要件定義書 §4.2、AC-26）。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界を守るガードが走る PR は減らない。

## 6. 処理の流れの詳細

`testsplit classify` が 1 つのパスに規則を当てる流れを示す。矢印 A → B は「A の判定の後に B へ進む」を表し、ラベルは判定の答えである。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;

    S[("パス")] --> A{"R1 のファイルか"}
    A -->|"はい"| BOTH["製品側と開発側の両方"]
    A -->|"いいえ"| B{".claude/ の下か"}
    B -->|"はい"| DEV["開発側"]
    B -->|"いいえ"| C{"消したパッケージの<br>ディレクトリの下か"}
    C -->|"はい"| BOTH
    C -->|"いいえ"| D{"HEAD のパッケージの<br>ディレクトリの下か"}
    D -->|"はい"| PKG["最も深いディレクトリを<br>走らせるディレクトリに持つジョブ"]
    D -->|"いいえ"| E{"extension/ の下か"}
    E -->|"はい"| NONE["製品側でも開発側でもない"]
    E -->|"いいえ"| F{"R6 の非コードか"}
    F -->|"はい"| NONE
    F -->|"いいえ"| BOTH

    class S data
    class BOTH,DEV,PKG,NONE process

    subgraph Legend["Legend"]
        L1[("入力")]
        L2["判定の結果"]
    end
    class L1 data
    class L2 process
```

CI の全体での流れ（2.3 の図）には、次の点が加わる。

- **ciskip がスキップを認めたとき:** `check-changes` の出力は 3 つとも `false` になる。
- **ciskip の呼び出しが失敗したとき:** ciskip が失敗するか結果が読めないときは、今と同じく通常の分類の値を使う。

## 7. テスト戦略

### 7.1. 単体のテスト

- **`internal/testsplit` の規則（AC-01〜AC-09）:**
  - 規則の表のテストを、合成した `PackageDirs` と `Triggers` で行う。
  - 各規則には、その規則より下の規則にも当たる入力を使う。下の規則だけでは別の結果になることを先に確かめてから、この規則が先に当たることを確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。例えば、`.claude/` の下の `.md` で R2 を確かめるときは、その `.md` が R6 にも当たることを確かめたうえで、R2 が先に当たることを確かめる。
  - 入力には、次の場合を含める。
    - 境界の比べ方（`internal/llm/` と `internal/llmx/`）
    - 最も深いパッケージ
    - パッケージでないサブディレクトリ
    - 制御文字を含むパス
    - 名前の変更の両方の名前（`--no-renames` の出力を模した入力）
    - どの `go list` も列挙しない `.go` のディレクトリ（3.3）
- **一覧の読み書き（AC-20）:** `MarshalHead`・`MarshalDeleted` と `ParsePackageDirs` の往復と、`ParsePackageDirs` の各拒否を確かめる。
- **入力の検証と上限と時間（AC-07・AC-08、要件定義書 §4.2）:**
  - 偽の `git` と `go` の出力で、拒否する形、上限の超過、時間の超過が、両方を走らせる結果と宣言した理由になることを確かめる。
  - ツリーが違うのに差分が空のときと、空の差分でツリーが同じとき（AC-04）を確かめる。
  - 理由のある失敗のときに、一覧のファイルが空になることも確かめる。
- **ciskip（AC-19〜AC-22）:**
  - 非コードの表のテストを R6 の規則に合わせ、`.claude/` の下、パッケージのディレクトリの下の `.md`、消したパッケージのディレクトリの下の `.md`、`js/wasm` だけのパッケージのディレクトリの下の `.md` がスキップしないことを加える。
  - `--pkg-dirs-ok` と一覧の検証の各拒否と、新しい `Reason` を確かめる。
  - 親コミットのジョブの一覧に 2 つのテストのジョブがあり、どちらかが欠けるとスキップしないことを確かめる。

### 7.2. 結合のテスト

- **実際のモジュールでの境界と分割（AC-13・AC-16・AC-17・AC-24）:** 3.9 のテストである。`doc-guard` で走る。
- **一時的なリポジトリでの分類:**
  - `go.mod` と少数のパッケージ（製品側の起点、開発側の起点、共有のパッケージ、テストの補助のパッケージ）を持つ一時的なリポジトリを作り、`testsplit classify` を走らせる。
  - AC-02〜AC-06・AC-09 の代表の変更が、期待どおりのジョブになることを確かめる。
  - 消したパッケージ（R3）は、変更の前のコミットにあり HEAD にないパッケージで確かめる。
  - 一時的なディレクトリはシンボリックリンクを含みうるので（macOS の `/var` と `/private/var`）、ルートの解決（3.2）もここで確かめる。
- **ワークフローの手順（AC-07・AC-14・AC-15）:**
  - `internal/ciskip/workflow_pin_test.go` の、偽の `go` と `git` で手順のシェルを走らせる仕組み（`TestCIWorkflowCheckStepExecution`）を使う。
  - `go run` の失敗、結果のファイルの形の誤り、R1 のパスの固定の一覧に当たる変更、ciskip の `skip=true` のそれぞれで、出力と `pkg-dirs-ok` が期待どおりになることを確かめる。
  - lint のジョブの `if:` が、2 つの出力の和であることを確かめる。
- **make のターゲット（AC-31・AC-32）:** 3.8 のフラグの固定に加え、偽の `go` で `testsplit` のビルドを失敗させ、または代わりの `testsplit` を `1` で終わらせて、ターゲットが `0` 以外で終わり、`make test-parse-norace` に進まないことを確かめる。一覧の失敗、空の一覧、シグナルの後の拒否、`go test` の起動の失敗は、`cmd/testsplit` の単体のテストが、一覧と `go test` の起動を差し替えて確かめる。実際の置き換え（`go` の引数と、`GOFLAGS`・`GIT_*` を含む環境がそのまま渡ること、`go test` の終了コード）は、偽の `go` を `PATH` の先頭に置いた子のプロセスで確かめる。

### 7.3. 移動と、一度だけの確かめ

- **テストの対応（AC-27）:** 計画で一時的なスクリプトとして確かめる。移動の前と後で、トップレベルのテストの関数を、パッケージと名前の組で比べる。ビルドタグ `race`・`!race`・`integration` のファイルも含める。
- **カバレッジ（AC-28）:** テストを移す各コミットで `make coverage-compare` を走らせる。
- **キャッシュ（AC-29）:** 移動の後に 1 回、製品側だけのパッケージの Go のファイルを変えて確かめ、結果を計画に記録する。`internal/devguard` の `TestInstructionDocPaths` は、指示の文書のリンク先を `os.Stat` で確かめるので、リンク先の製品側のファイル（今は `prompts/README.md`・`prompts/system.tmpl`・`internal/pipeline/pipeline_test.go`）を変え、その大きさか更新時刻が変わったときは、そのパッケージはテスト結果キャッシュを使わない（AC-29 の制限。Go が `os.Stat` の結果の大きさと更新時刻をテスト結果キャッシュの鍵にするため）。大きさと更新時刻を保ったまま中身だけを変えたときは、キャッシュを使う。確かめに使うファイルは、この制限に当たらないよう、指示の文書がリンクしないものを選ぶ。
- **AC-25 の確かめ:** 付録 A の棚卸しを、実装の時点のテストで作り直し、PR のレビューで読む（`manual`。H-01）。
- **CI での確かめ（AC-02〜AC-06・AC-15）:** 実装の PR で、`.claude/` だけ、`extension/src/` だけ、製品のパッケージだけを変えた確かめの PR を作るかどうかは、計画で決める。
- **すべての変更の後（AC-40）:** `make test`・`make lint`・`make deadcode`・`make ext-check` を走らせる。

### 7.4. セキュリティのテスト

- **信頼できない入力の境界:** 7.1 の入力の検証、上限、時間のテストがこれに当たる。
- **ガードの移動:** 信頼の境界のガードのテストが `doc-guard` で走り続けることは、AC-26 の確かめ（`DOC_GUARD_PKGS` の一覧と付録 A の行き先）で見る。

## 8. 実装の優先順位

実装はタスク 0137 の後に始める（要件定義書 §5）。#1208 との順序は計画で決める。

**順序の制約:** 次の 2 つを、計画の PR の切り方で守る。

- **スクリプトのテストを `doc-guard` の外に出す時期:** `internal/devscripts` へ移すのは、`.claude/` の下を開発側とする CI の分類と、ciskip の非コードの規則を変えるのと同じ PR か、その後にする。先に移すと、その間の `.claude/` だけの PR で、スクリプトのテストがどのジョブでも走らない。
  - 先に移す場合は、その間だけ `./internal/devscripts` を `DOC_GUARD_PKGS` に入れておき、CI の変更の PR で除く。
- **ジョブの名前を変える時期:** ジョブの名前と ciskip の親コミットのジョブの一覧は、同じ PR で変える。

**順序:**

1. **`internal/testsplit` と `cmd/testsplit`:** 起点の宣言、製品側と開発側とジョブの一覧、規則、一覧の読み書き、2 つのサブコマンドを、テストとともに作る。CI からはまだ呼ばない。`DevTestPackages` には、そのパッケージを作る手順（3 と 5）で加える。
2. **`internal/llm/devfake`:** 製品側から開発側だけのパッケージへの取り込みを除く（3.2）。
3. **文書ガードの移動:** `internal/devguard` へ、コミットごとに `make coverage-compare` で確かめながら移す（AC-28）。`DOC_GUARD_PKGS` を直す。
4. **make のターゲット:** 4 つのターゲットを足し、フラグの固定のテストを足す。
5. **CI・ciskip とスクリプトのテストの移動:** ワークフローのジョブと分類、`internal/ciskip` の変更、`internal/devscripts` への移動を入れる。
6. **境界のテスト:** 3.9 のテストを足し、共有のパッケージの宣言を移動の後の値にして、`internal/testsplit` を `DOC_GUARD_PKGS` に加える。手順 2・3・5 の前は、`cmd/yt2column` と `internal/llm/devfake` が開発側だけのパッケージを取り込んでいて、境界のテストが通らないためである。
7. **文書と ADR:** 3.11 のとおりに直し、ADR の食い違いの文を消す。

## 9. 将来の拡張性

- **コマンドを足すとき:** 製品のコマンドは `ProductRoots` か `ProductWasmRoots` に、開発ツールのコマンドは `DevCommands` に加える。忘れると、境界のテストが失敗する（3.9）。
- **分類のツールの依存を増やすとき:** `ClassifierDirs` と、`ci.yml` の R1 のパスの固定の一覧に加える。忘れると、境界のテストが失敗する。
- **共有のパッケージを足すとき:** 宣言に加える。加えることがレビューの対象になるので、境界が気付かれずに広がることを防げる。
- **ディレクトリの組み替えや `go.mod` の分割:** 行わない。見直す条件は [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の「採らなかった案」にある。分類は実際の依存から求めるので、組み替えても `internal/testsplit` の宣言を直すだけで済む。
- **パッケージごとの細かさでテストを選ぶ:** 各ジョブを走らせるディレクトリは、パッケージごとにも求められる。将来、ジョブの中でパッケージを選ぶ場合も、同じ計算を使える（本タスクの範囲の外）。

## 付録 A: テストの行き先と読むファイルの棚卸し（H-01）

設計の時点（`4d6e3a00`）の棚卸しである。実装はタスク 0137 の後に始めるので、実装の時点でテストに当てはめ直す。

- **外で読むファイル:** テストのパッケージのディレクトリの外のリポジトリのファイルで、テストが起こす子のプロセス（`make`・`bash`・`git`・`go list`）が読むものを含む。
- **数えないもの:** 一時的なリポジトリの中のパスである。

### A.1. `cmd/yt2column` のテスト

`func Test` で始まる行は 173 あるが、`deadcode_test.go:563`・`:578`・`:608` の 3 つはフィクスチャの文字列の中の文で、テストではない。実際のテストは、タグ `test` の 169 個（`TestMain` を含む）と、タグ `integration` の 1 個（`TestIntegrationCLI`）である。下の表の数は実際のテストの数である。

| 行き先 | ファイル（テストの数） | 外で読むファイル |
|---|---|---|
| 残す | `run_test.go`（42）・`cost_test.go`（15）・`token_test.go`（13）・`outpath_test.go`（3）・`signal_test.go`（7）・`integration_env_test.go`（1）・`integration_test.go`（1、`integration`）・`devdeps_test.go`（1） | `docs/dev/guides/cli.md`（`TestRunHelp`）、`testdata/` の非 `.md`（R7）、`./cmd/yt2column` の依存のソース（`go list`、製品側） |
| 残す | `main_test.go` の `TestMain`（子のプロセスの振り分けとループバックの代理の部分） | なし |
| 残す | `docs_test.go`（11）・`readme_sync_test.go`（3）・`readme_structure_test.go`（1）・`extension_docs_test.go`（3）・`devbuild_docs_test.go`（1）・`output_layout_docs_test.go`（2）・`store_listing_test.go`（1）・`copied_transcript_docs_test.go`（1） | 下の注を参照 |
| 残す | `makefile_test.go` の `TestMakeTestIntegrationCLI`・`TestMakeOptInsAreTargetSpecific`・`TestCLIIntegrationSettings`・`TestCLIIntegrationTestBuildTag`・`TestMakeBuildBuildsOnlyTheCLI`・`TestMakeWasmCheck` | `Makefile` |
| 残す | `docpaths_test.go` の `TestDocPathRefs` | なし |
| `internal/devguard` | `makefile_test.go` の `TestPreCommitGoTestMatchesMakeTest`・`TestMakeDocGuardTargets`・`TestMakeDocGuardOutput`・`TestCoverageCompareRecipes`・`TestCoverageCompareRecipeForwardsSignal`・`TestCoverageCompareDocumented` | `Makefile`・`.pre-commit-config.yaml`・`CLAUDE.md` |
| `internal/devguard` | `docpaths_test.go` の `TestInstructionDocsIncludeSkills`・`TestInstructionDocPaths` | `CLAUDE.md`・`AGENTS.md`・`.claude/commands/` と `.agents/skills/` の `.md`・`docs/dev/` の `.md` とそのリンク先 |
| `internal/devguard` | `adr_test.go`（3）・`tasks_test.go`（2）・`settings_test.go`（2）・`skills_docs_test.go`（2）・`doc_guard_docs_test.go`（1）・`fixpr_docs_test.go`（10）・`review_mention_docs_test.go`（7）・`git_env_test.go`（2）・`deadcode_test.go`（2） | 下の注を参照 |
| `internal/devguard` | `review_records_test.go` の `TestReviewRecordsCallSite`・`TestRecordLinePrefixesDistinct`・`TestRecordCommitsCheckMention`、`high_review_decision_test.go` の `TestHighReviewDecisionCallSite`、`adr_candidates_docs_test.go` の `TestADRCorrectionCandidatesCallSite` | `.claude/commands/` と `.agents/skills/` の `.md` |
| `internal/devscripts` | `review_records_test.go` の残りの 7 つ（`TestReviewRecordsCoverage`・`…Unreviewed`・`…Mode`・`…CrossCheck`・`…FableAlias`・`…ReviewRange`・`TestCrossCheckKindTable`）、`high_review_decision_test.go` の `TestHighReviewDecision`、`adr_candidates_docs_test.go` の `TestADRCorrectionCandidates`、`cross_check_state_docs_test.go` の `TestCrossCheckStateCheckBlock`、`fixture_snapshot_test.go` の 2 つ、`harness_mapping_cases_test.go`（表）、`test_helpers_bash.go`・`test_helpers_gitfixture.go`、`testdata/review_records/` | `.claude/commands/_lib/` のスクリプト（`review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh`）、`.claude/commands/_context.md`・`_lib/local-cli-review.md`・`_lib/cross-check-review.md`。すべて R2 である |

**注（残す製品の文書のガードが外で読むファイル）:** 次のファイルを読む。`cmd/yt2column` は `doc-guard` に残るので、AC-25 の外である。

- 製品の文書: `README.md`・`README.en.md`・`INSTALL.md`・`docs/dev/guides/` の 3 つ・`project_overview.md`・`production_profile.md`・`security.md`・`docs/store/chrome_web_store.md`・`testdata/README.md`
- `extension/static/` の manifest とカタログ
- `Makefile`
- `CLAUDE.md`（`TestExtensionDocumentation` の `ext-` のターゲットの確かめと、`TestReadmeLinks` のリンク先）

**注（`internal/devguard` へファイルごと移すテストが外で読むファイル）:** 次のファイルを読む。

- `docs/dev/adr/`・`docs/dev/conventions/adr.md`
- `docs/tasks/`（ディレクトリの名前）
- `.claude/settings.json`、`.claude/commands/` と `.agents/skills/`
- `docs/dev/guides/fixprguard_guide.md`
- `CLAUDE.md`・`AGENTS.md`・`.coderabbit.yaml`・`Makefile`

ほかに、`jq`・`git`・`deadcode` を起動する。

### A.2. `doc-guard` の外のパッケージで、パッケージのディレクトリの外を読むテスト

モジュールの全体を調べた（`cmd/yt2column` と今の `DOC_GUARD_PKGS` を除く）。

| パッケージ | テスト | 外で読むファイル | AC-25 |
|---|---|---|---|
| `internal/config` | `TestEnvAccessConfined`（`internal/config/envaccess_test.go:405`） | モジュールのすべての `*.go`（`docs/tasks/**/*.go` を含む） | 満たさない。`DOC_GUARD_PKGS` に加える（1.2） |
| `internal/coveragecompare` | `TestExtTestGlobMatchesPackageJSON`（`internal/coveragecompare/run_test.go:870-872`） | `extension/package.json`（R5） | 満たさない。`DOC_GUARD_PKGS` に加える（1.2） |
| `internal/ciskip` | 実際のスクリプトを使うテスト（`internal/ciskip/test_helpers.go:146-158`）、`workflow_pin_test.go` | `extension/scripts/has-extension-changes.sh`・`.github/workflows/ci.yml`・`cmd/ciskip/main.go`（どれも R1、3.3） | 満たす |
| `internal/ghci` | `TestWorkflowTriggersKeepSingleHeadWorkflow` | `.github/workflows/`（R1） | 満たす |
| `internal/extjob` | `TestModuleDependencies` | `go.mod`（R1）、`cmd/yt2column-wasm`・`cmd/yt2column-wasm-dev`・`internal/extjob/jsmodule`・`internal/extjob/claudebackend`・`internal/extjob/devbackend`・`internal/llm/claude` のソース（すべて製品側のディレクトリで、製品側のジョブを走らせる） | 満たす |
| `internal/extjob/devbackend` | `TestDependencies` | `go.mod`（R1）、自分の依存のソース | 満たす |
| `internal/llm/devfake` | `TestDependencies` | `go.mod`（R1）、自分の依存のソース、直した後は `internal/privatefile` のパスの引き当て（3.2） | 満たさない。`DOC_GUARD_PKGS` に加える（3.2・3.10） |
| `internal/godepstest` | 自身のテスト（`internal/godepstest/godepstest_test.go:41`・`:98`） | `go.mod`（R1）、`./internal/writer` とその依存のソース（どれも製品側のディレクトリ） | 満たす。テストの補助のパッケージで、3.2 の割り当てで製品側のジョブに入るので、冒頭の定めにより製品側に属するものとして扱い、製品側のディレクトリを読んでよい |
| `internal/ytdlpsource` | `TestLintTagsIncludeIntegration` | `Makefile`・`.pre-commit-config.yaml`・`.github/workflows/ci.yml`（R1） | 満たす |
| `internal/llm/claude`・`internal/llm/openai`・`internal/llm/deepseek`・`internal/publisher`・`internal/transcript`・`internal/mergepr` | `Makefile` を読むテスト（`internal/transcript` は `ci.yml` も読む） | `Makefile`・`.github/workflows/ci.yml`（R1） | 満たす |
| `internal/llm/claude`・`internal/llm/deepseek`・`internal/llm/openai`・`internal/llm/provider`・`internal/transcript`・`internal/writer`・`internal/ytdlpsource` | 直下の `testdata/` の試料を読むテスト | `testdata/` の非 `.md`（R7） | 満たす |

ほかのパッケージは、自分のディレクトリ、一時的なディレクトリ、一時的なリポジトリだけを読む。新しい `internal/testsplit` の境界のテストはモジュールのすべてを読むが、`doc-guard` で走る（3.9）。

### A.3. 移したテストを名指す文書（AC-35）

タスクの文書の外で、`cmd/yt2column` の移すテストのファイルかテストのパッケージを名指す箇所である（`4d6e3a00`）。

- **`CLAUDE.md`:**
  - `TestGitIsNotXcrunStub` を `cmd/yt2column` のテストとして名指す箇所（「Development Notes」）。
  - パッケージを書かずに、移すテストの名前を挙げる箇所（`TestCoverageCompareDocumented`・`TestADRRecords`・`TestFixprPhase6CountFilter`・`TestGitExecPathExists`）。
- **`.claude/commands/`:**
  - `mktrans.md`（`readme_sync_test.go`）。残すので変えない。
  - `_lib/adr-correction-candidates.sh`・`_lib/high-review-decision.sh`・`_lib/review-records.sh` のコメント。タスク 0137 で消えていなければ直す。
- **`docs/dev/`:**
  - `conventions/adr.md`（`adr_test.go`、`TestInstructionDocPaths`）
  - `guides/fixprguard_guide.md`（`fixpr_docs_test.go`）
  - `security.md`（`integration_test.go`）。残すので変えない。
  - ADR-0032（`copied_transcript_docs_test.go`）。残すので変えない。
  - ADR-0046（`settings_test.go`）
  - ADR-0038 の「結果」（`make test-ci` のフラグを確かめるガードのテストの場所）
  - ADR-0016・ADR-0037・ADR-0057（パッケージの名前）

### A.4. 2 つ以上のパッケージが使う補助

移動の後に 2 つ以上のパッケージが使う補助である。扱いは 3.7 のとおり計画で決める。

| 補助（今の場所） | 使うパッケージ |
|---|---|
| `repositoryRoot`（`makefile_test.go:29`） | 3 つすべて |
| `codeSpanRE`（`docs_test.go`） | 3 つすべて |
| `codeTexts`・`firstCodeSpan`（`docs_test.go`） | `internal/devguard`・`internal/devscripts` |
| `markdownLinkRE`・`markdownLinkTargets`・`checkLinkCount`・`linkOpenerCount`（`docs_test.go`）、`docPathRefs` とその仲間（`docpaths_test.go`）、`claudePath`（`extension_docs_test.go`）、`makeDryRun`・`firstGoTestArguments`（`makefile_test.go`） | `cmd/yt2column`・`internal/devguard` |
| `allowlistedEnv`・`childEnvAllowlist`・`requireSerial`・`serialEnv`（`test_helpers.go`） | `cmd/yt2column`・`internal/devguard` |
| `contextPath`・`localReviewPath`・`fixprPath`・`requireSection`・`procedureStep`・`numberedStep`・`flat` ほか（`fixpr_docs_test.go`）、`headingSection`・`itemSection`・`mentionCheckCommand`（`review_mention_docs_test.go`）、`highReviewPath`・`reviewRecordsRef`・`crossCheckReviewPath`（`review_records_test.go`） | `internal/devguard`・`internal/devscripts` |

## 付録 B: `design_handoff.md` の項目の扱い

| 項目 | 扱い |
|---|---|
| H-01 | 付録 A に、テストの関数ごとの行き先と外で読むファイルの表を、モジュールの全体で置いた。スクリプトのテストのファイルに同居する呼び出しの箇所のガードと、文書だけを読む 2 つのテストは、`internal/devguard` へ分ける（3.7）。`internal/config` と `internal/coveragecompare` は `DOC_GUARD_PKGS` に加える（1.2）。実装の時点に作り直し、PR のレビューで読む（7.3） |
| H-02 | 分類は `internal/testsplit` に置き、起点と分類のツールのディレクトリをそこに宣言する（3.1）。R1 の具体的な一覧は 3.3 にある。`cmd/` の下のコマンドは、製品側か開発側のどちらかに宣言し、加え忘れは境界のテストが見つける（3.9）。AC-13 は、境界のテストの分割の確かめで見る |
| H-03 | 必須のステータスチェックの設定を読み、ないことを確かめた（1.2）。名前に依存する場所は `internal/ciskip` の一覧とそのテストだけで、同じ PR で変える（3.5・8）。ジョブを分ける前から開いていた PR は、1 回だけ重いジョブが走る（3.5） |
| H-04 | 0139 はマージ済みで、`DOC_GUARD_PKGS` を直す前提で書いた（3.10）。0137 の後に始め、そのときのテストに当てはめる（3.7）。#1208 との順序は計画で決める。移動と CI の変更の順序の制約は 8 にある |
| H-05 | `make test-ci` は残し、記述を改める（1.2・3.8）。カバレッジのプロファイルは `make test-ci` だけが出す。新しいターゲットのフラグは、新しいテストの関数で固定する |
| H-06 | 製品側の手元用のターゲットは、`make test` と同じく `make test-parse-norace` をレシピの中から呼ぶ（1.2・3.8） |
| H-07 | `go list` で境界を確かめるテストを `internal/testsplit` に置き、`doc-guard` で走らせる（1.2・3.9）。テストのファイルを含めて、製品側のジョブのパッケージが開発側だけのパッケージを、開発側のジョブのパッケージが製品側だけのパッケージを取り込まないことを確かめる |
| H-08 | 共有のパッケージとテストの補助のパッケージの割り当ての規則と、設計の時点の割り当てを 3.2 に置いた。`internal/cachelock` は製品側のジョブに置く。`cmd/yt2column` の取り込みは移動で、`internal/llm/devfake` の取り込みは `MustPackagePath` で除く（3.2）。`internal/pricing/testutil` は `go list -tags test ./...` が列挙するので、製品側のジョブの一覧に入る |

## 変更履歴

- 2026-11-30 承認（isseis、#1245）
- 2026-12-01 セッション中の再承認：ログで R3 と R4 のディレクトリも %q の形で書くことにした（isseis、#1266）
- 2026-12-01 セッション中の再承認：testsplit packages の絞り込みを race のタグ付きの一覧にした（isseis、#1266）
- 2026-12-01 セッション中の再承認：doc-guard が internal/devguard などを走らせることを、新しいテスト TestDocGuardRunsDevGuards で守ることにした（isseis、#1272）
- 2026-12-02 セッション中の再承認：TestDocGuardRunsDevGuards が確かめるパッケージを internal/devguard だけに絞った（isseis、#1272）
- 2026-12-02 セッション中の再承認：make のターゲットの `go test` の起動を、シェルのレシピから `testsplit run`（Go）へ移し、`build/` へビルドして呼ぶことにした（isseis、#1281）
