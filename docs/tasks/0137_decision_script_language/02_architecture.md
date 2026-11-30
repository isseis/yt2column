# アーキテクチャ設計書：判定のシェルスクリプトを、origin/main からビルドする Go の判定のツールに移す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `c2348bc3`（`origin/main`）で確かめた。`file:line` の行番号は、この commit での行番号である。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。

本書は、要件書 6 章の用語（判定のスクリプト・判定のツール・判定の契約）を、要件書と同じ意味で使う。そのほかに、次の用語を使う。

-   **`decide`:** 判定のツールの名前。`cmd/decide` と `internal/decide` の組である（3.2）。
-   **起動スクリプト:** `.claude/commands/_lib/decision-tool.sh`。手順が `origin/main` のコミットから取り出して走らせ、同じコミットのツリーから `decide` をビルドして走らせる、判定をしない小さなシェルスクリプトである（3.1）。
-   **main ビルド型ツール（main-built tool）:** 開発ツールの新しい種類の名前。手順が、呼び出しのたびに、解決した `origin/main` のコミットのツリーからビルドして走らせるツールである。今は `decide` だけがこれに当たる（3.6）。
-   **解決したコミット:** 手順が `git rev-parse --verify 'refs/remotes/origin/main^{commit}'` で得て記録した、40 桁のコミット ID。起動スクリプトの取り出しにも、`decide` のビルドにも、このコミットだけを使う。
-   **呼び出し元:** `.claude/commands/` の手順の文書のうち、判定を取り出して走らせる箇所（3.5）。
-   **共有の読み取り:** `internal/planmarker`。計画書の PR マーカーと実装モデル要件の読み方、および `_context.md` の古い値の表の読み方を、`decide` と `chief` が共有するパッケージである（3.3）。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **判定は Go に置き、起動のシェルは判定をしない。** 3 つの判定は、すべて `decide` が行う。起動スクリプトが受け持つのは、取り出し・環境の隔離・ビルド・実行・後始末だけで、モードも記録の行も知らない。判定をテストのある 1 か所に置くという ADR-0014 の決定 1 は、これで保たれる。
-   **ビルドするのは、解決したコミットのツリーだけである。** 起動スクリプトは、作業ツリー・ブランチ・ほかのコミットのファイルを読まない。git の plumbing のコマンドでオブジェクトを 1 つずつ書き出し、replace ref・graft・属性・フィルタが取り出しに効かないようにする（3.1.3）。
-   **判定の契約は、サブコマンドの後ろで今のまま保つ。** `decide <サブコマンド>` の後の引数・標準出力・終了コードは、今のスクリプトの引数・標準出力・終了コードと同じである（3.2.1）。手順の文書が成功の出力を読む規則は変わらない（AC-07・AC-09）。
-   **ビルドの失敗だけを、ほかの失敗から分ける。** 起動スクリプトは、ビルドの失敗に専用の終了コードを返す。手順はその終了コードで止まる（AC-15）。それ以外の失敗は、今のスクリプトの失敗と同じ安全側の判定になる（AC-12）。
-   **既存の部品を使い回す。** git の子プロセスの環境と大域の選択肢には `internal/cmdrunner` の `GitEnv`・`GitHardening`（`internal/cmdrunner/git.go:19`・`:36`）を、コマンドの実行には `cmdrunner.Runner`（`internal/cmdrunner/runner.go:96`）を使う。計画書の読み方は、`internal/chief/task.go` が持つものを共有の読み取りに移す（3.3）。

### 1.2. 設計の際に決めたこと（2026-11-30）

人に問うて決めた項目（決定 1〜6）と、要件と申し送りから設計が決めた項目（決定 7〜14）を挙げる。

1.  **取り出し・ビルド・実行は、`origin/main` から取り出す起動スクリプトが行う（人が選んだ）。** 呼び出し元は、今と同じ 3 行（コミットの解決・起動スクリプトの取り出し・`bash` での実行）を書く（3.5）。理由: 正しく動かすのに難しい部分（plumbing での取り出し、すべての経路での後始末、終了コードの区別）を、テストのある 1 か所にまとめられる。弱いモデルが走らせる `/runpr` の呼び出しも短いままで済む。比べた案は 2 つある。手順の文書にコマンドを並べる案は、取り出しを plumbing で書きにくく、後始末をエージェントの責任にし、`env` を挟む形が Antigravity の許可の照合に合わない（`.claude/commands/_lib/harness-antigravity.md:60-64`）。インストール型ツールに起動のサブコマンドを足す案は、利用者の入れ直しを要する（AC-06 の趣旨に反する）。ADR: [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) を更新する（本 PR。決定 1 の項目と「採らなかった案」）。
2.  **起動スクリプトは AC-01 に反しないと読む（人が選んだ）。** AC-01 の「判定のためにシェルスクリプトを走らせる手順は残らない」は、判定をするシェルスクリプト（要件書 6 章の「判定のスクリプト」）が残らないことを求めると読む。起動スクリプトは判定をせず、要件の目的（判定をテストのある Go に置く）は保たれるためである。要件書は変えない。AC-17 の「判定を行うシェルスクリプトは残らない」も同じく満たす。ADR: 要件の読み方はこのタスクの中で閉じるので、ADR はない。
3.  **判定のツールは 1 つにし、3 つのサブコマンドを置く（人が選んだ）。** `decide` の `review-records`・`high-review`・`adr-candidates` の 3 つである（3.2）。理由: ビルドの経路と「Harness model mapping」の表の構文解析を 1 か所にまとめられる（要件書 4.5）。ADR: 名前と構成はこのタスクの中で閉じるので、ADR はない。
4.  **計画書の読み方は、新しいパッケージ `internal/planmarker` で `chief` と共有する（人が選んだ）。** `chief` を切り替えるのは最後の PR（PR-4）である。`chief` のテストが通らない食い違いが出たら、止めて人に尋ねる。理由: 読み方の写しを Go の中に残さないためである（`CLAUDE.md` の DRY、申し送り H-02）。`chief` はインストール型ツールなので、PR-4 のマージの後に入れ直しが要る（プロトコル番号は変わらない。3.3.3）。ADR: パッケージの構成はこのタスクの中で閉じるので、ADR はない。
5.  **開発ツールの種類の名前は「main ビルド型ツール（main-built tool）」とする（人が選んだ）。** 都度ビルド型ツールの一種にはしない。作業ツリーからビルドする都度ビルド型ツールと読み違え、作業ツリーからビルドしてよいと誤解するおそれがあるためである（申し送り H-03）。用語集に加える（3.6）。ADR: ADR-0014 を更新する（本 PR。決定 1・4 の文でこの名前を使う）。
6.  **実装は 4 つの PR に分ける（人が選んだ）。** PR-1 で、起動スクリプト・共有の読み取り・`high-review`・`adr-candidates` を入れる。PR-2 で `review-records` を入れる。PR-3 で、呼び出し元をすべて切り替え、3 つのスクリプトを消し、規則を改める。PR-4 で `chief` を共有の読み取りに切り替える（8 章）。スクリプトごとに入れる PR と切り替える PR を交互に置く案は、途中の状態が増え、規則の文が最後まで食い違ったままになるので採らない。ADR: 実装の順序なので、ADR はない。
7.  **起動スクリプトの終了コードは、`0`・`1`（`decide` の終了コード）、`2`（起動か実行の失敗）、`3`（ビルドの失敗）の 4 つに限る（3.1.5）。** `decide` が `0`・`1` 以外で終わったとき（パニック、シグナルなど）は、`2` にする。理由: どの呼び出し元も、`0` 以外を今のスクリプトの失敗と同じ安全側の判定として読む（例: `.claude/commands/runpr.md:628-632`）。そのため、`2` は今の読み方のままで安全側になり、手順が新しく見分けるのは `3` だけで済む。ADR: 契約の細目なので、ADR はない（規則の本文は `dev_tools.md` に置く）。
8.  **取り出しには `git archive` を使わず、`git ls-tree` と `git cat-file blob` で 1 ファイルずつ書き出す（3.1.3）。** `git archive` は `$GIT_DIR/info/attributes` の `export-ignore`・`export-subst` に従い、この属性は設定で切れない。さらに、`git archive` は作業ツリーへの変換（属性の `text`・`eol`・`filter`）を通すので、エージェントが書ける `.git/config` と `info/attributes` から、取り出す中身を変えられる。`git cat-file blob` は、オブジェクトをそのまま書き出す。AC-02 の「git の属性は取り出すツリーを変えない」を満たすためである。ADR: ADR-0014 の決定 1 の「git の replace ref と graft は…効かない」の具体化なので、ADR の文は変えない。
9.  **ビルドの `HOME` と `GOPATH` は、起動スクリプトの一時ディレクトリの中にする（3.1.4）。** 2026-11-30 に手元で確かめた。`go` は、telemetry のモードが `on` のとき、`HOME` から決まる設定のディレクトリのデータを `https://telemetry.go.dev/` に送る（`go help telemetry`）。モードは環境変数で変えられない（`go help environment` の「not read from the environment」）。`HOME` を一時ディレクトリにすると、設定のファイルがないので、既定のモード `local`（送らない）になる。実際に、一時ディレクトリの `HOME` の下に telemetry のファイルが書かれ、利用者の設定のディレクトリには何も書かれなかった。AC-04（ネットワークに接続しない）と AC-05（終わった後に何も残らない）のためである。AC-05 は、ビルドに届く呼び出し元の環境変数を `PATH`・`HOME`・`TMPDIR` に限るので、`HOME` を一時ディレクトリに置き換えるのは、その範囲の中である。ADR: 決定 1 の細目なので、ADR はない。
10. **`go build` の失敗は、理由によらずビルドの失敗（終了コード `3`）とする。** 手元の Go が古いとき（`GOTOOLCHAIN=local` では `go: go.mod requires go >= … (running go …; GOTOOLCHAIN=local)` で終了コード 1。2026-11-30 に手元で確かめた）、書き込みを拒まれたとき、`origin/main` のコードがビルドできないときを区別しない。どれも、呼び直しても直らないためである。`origin/main` のコードがビルドできないことは CI が防ぐので、起きるとすれば `main` の異常であり、止まって報告するのが正しい。ADR: 要件の決定（ビルドできないときは最初の呼び出しで止まる）の範囲の中なので、ADR はない。
11. **起動スクリプトが取り出すパッケージは、固定の一覧にし、テストで `decide` の依存と一致させる（3.1.3）。** 一覧は `go.mod`・`cmd/decide`・`internal/decide`・`internal/planmarker`・`internal/cmdrunner` である。取り出すのは、それぞれの直下の `_test.go` でない `.go` ファイルと `go.mod` だけである。ツリーの全体を取り出さないのは、ファイルの数だけ git を起動する時間を避けるためである。一覧と依存がずれると、テスト（7.2）が CI で失敗する。ADR: 実装の細目なので、ADR はない。
12. **`decide` は、git の子プロセスの環境を自分で組み立てる（3.2.3）。** 起動スクリプトの `env -i` に頼らず、`decide` の中でも呼び出し元の `GIT_` の変数を除く。AC-10 の性質を、Go のテストで直接確かめられるようにするためである。ADR: 実装の細目なので、ADR はない。
13. **`/fixpr` の `adr-candidates` の取り出しにも、`--no-replace-objects` を付ける。** 要件の決定（replace ref と graft は 3 つの判定のどれにも効かない）による。今は付いていない（`.claude/commands/fixpr.md:730`）。ADR: 要件の決定の具体化なので、ADR の文は変えない。
14. **PR-1 と PR-2 の間は、計画書の読み方が `internal/chief` と `internal/planmarker` に 2 つ並ぶことを受け入れる。** 決定 4 で `chief` の切り替えを PR-4 にしたためである。PR-3 では、読み方の一致のテスト（`internal/chief/markers_parity_test.go:43`）を、消すスクリプトの代わりに `internal/planmarker` と比べる形に改める。PR-4 で、このテストを消す（7.4）。ADR: 実装の順序なので、ADR はない。

### 1.3. なぜ今の仕組みでは足りないか

今の 3 つのスクリプトが行う判定を、Go に移すべき理由は要件書 1 章が述べる（表の構文解析の写し、失敗の処理の付け忘れ、bash の版の食い違い、防御のコード）。本書が新しく決めるのは、取り出しとビルドの仕組みである。今の仕組みのどれも、それには使えない。

-   **今の取り出し（`git --no-replace-objects show <commit>:<path>`）:** ファイルを 1 つしか取り出せない。Go のツールのビルドには、`go.mod` と依存するパッケージのファイルが要る。
-   **`make coverage-compare` の作り（`Makefile:148`・`:180`）:** 環境変数の値（`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`）は使える。ただし、ビルドするのは作業ツリーのツールで、`Makefile` 自体も作業ツリーのものである。審査されるブランチが判定を変えられないという性質（AC-02）を満たさない。また、呼び出し元の `GOCACHEPROG`・`GOROOT` などは残る（AC-05）。
-   **`git archive`:** 属性と変換が取り出しに効く（決定 8）。

そのため、plumbing で取り出し、環境を組み立ててビルドする起動スクリプトを新しく作る。シェルにするのは、判定のツールをビルドする前に動く必要があり、Go では自分自身をビルドできないためである（決定 1 の比べた案）。

### 1.4. 実測の結果（H-06）

**ビルドの時間。** 判定のツールはまだないので、同じ規模の `cmd/ciskip` で測った。依存する標準ライブラリのパッケージは、`cmd/ciskip` が 94 個、`cmd/coveragecompare` が 98 個である（`go list -deps` で数えた）。`decide` は、`os/exec`・`bufio`・`bytes`・`strings` などを使う同じ種類のツールなので、ビルドの時間は同じ程度と見込む。`decide` そのものの時間は、PR-1 で測り直して計画書に記録する（7.5）。

-   **測り方:** 2026-11-30 に手元で、`origin/main`（`c2348bc3`）から `go.mod` と `cmd/ciskip` とその依存のパッケージを取り出した。決定 9 と同じ環境（`env -i` で `PATH`・`TMPDIR` を残し、`HOME`・`GOCACHE`・`GOPATH` を一時ディレクトリにし、`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`）と空のビルドキャッシュで、`go build -trimpath` を 3 回走らせた。
-   **環境:** Apple シリコンの macOS、12 コア、Go 1.27.1。負荷の平均は 3.4〜4.9 で、重い処理は並んで走っていなかった。

| 回 | 壁時計 | user | sys | ビルドキャッシュの大きさ |
|---|---|---|---|---|
| 1 | 3.93 秒 | 17.26 秒 | 3.83 秒 | 115 MB |
| 2 | 3.73 秒 | 17.37 秒 | 3.87 秒 | 115 MB |
| 3 | 3.74 秒 | 17.09 秒 | 4.22 秒 | 115 MB |

1 回の呼び出しに、壁時計で 4 秒ほど、CPU 時間で 21 秒ほど加わる。一時ディレクトリには、呼び出しの間だけ 115 MB ほどが書かれ、終わると消える。

**手順ごとの呼び出しの回数。** 次の表は、`c2348bc3` の手順の文書と、タスク 0131 の PR-2 が足す `/crosscheck`（[0131 実装計画書](../0131_cross_check_light_role/03_implementation_plan.md) のステップ 4-1）から数えた。

| 手順 | 通常 | 最大 | 内訳 |
|---|---|---|---|
| タスクの文書の PR を開く（`/mkreq`・`/mkarch`・`/mkplan`・`/mkplan2`） | 5 | 8 | 起動の入口 1（`.claude/commands/_lib/cross-check-review.md:189`）、チェックポイントの入口 1〜2（`:300`・`:311`）、Part B step 2.5 の `coverage` 1（`.claude/commands/_lib/task-pr-handoff.md:229-231`）、push の直前の入口 1〜2（`cross-check-review.md:337`・`:359`）、`HEAD` が `D` と違うときのやり直し 0〜1（`task-pr-handoff.md` Part B step 3）、`unreviewed` 1（`:341-343`） |
| `/runplan` で PR を開く | 6 | 10 | 上の行に、上位モデルのレビューの判断 1（`.claude/commands/_lib/high-review.md:201-203`）と、remedy の後のやり直し 0〜1（AFTER_REMEDY）を足す |
| `/runpr` の 1 回の待ち受け | 1 | 1 | COVERAGE（`.claude/commands/runpr.md:620-622`） |
| `/fixpr` の 1 回の修正 | 0 | 1 | ADR の項目があるときの照合（`.claude/commands/fixpr.md:729-731`） |
| `/crosscheck`（0131 の PR-2 で加わる） | 1 | 1 | `review-range` |

タスクの文書の PR を開く通常の手順では、壁時計で 20 秒ほど、CPU 時間で 1 分 45 秒ほどが加わる。この値が受け入れられるかは、本書の PR のレビューで人が確かめる（要件書 4.1）。

### 1.5. 概念モデル

矢印 A → B は、「A が B を使う、または A から B を得る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    PROC["呼び出し元の手順"]
    COMMIT[("解決したコミット<br>(refs/remotes/origin/main)")]
    LAUNCH["起動スクリプト<br>decision-tool.sh"]
    TREE[("取り出したツリー<br>(一時ディレクトリ)")]
    TOOL["decide<br>(main ビルド型ツール)"]
    OBJ[("git のオブジェクト<br>(記録の行・計画書・_context.md)")]
    RESULT[("判定の出力<br>(今の契約の形)")]

    PROC --> COMMIT
    PROC -->|"同じコミットから取り出す"| LAUNCH
    LAUNCH --> TREE
    TREE -->|"ビルド"| TOOL
    TOOL --> OBJ
    TOOL --> RESULT
    PROC --> RESULT

    class COMMIT,TREE,OBJ,RESULT data
    class PROC process
    class LAUNCH,TOOL newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["既存の構成要素"]
        L3["新しい構成要素"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
```

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は、「A が B を起動する、または B を読む」を表す。点線の矢印は、受け入れた危険として信頼する要素（`PATH` の `go`・`git`・`bash`）を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    DOCS["呼び出し元<br>(.claude/commands/ の手順)"]
    REF[("refs/remotes/origin/main")]
    ODB[("git のオブジェクトデータベース")]
    LAUNCH["起動スクリプト<br>.claude/commands/_lib/decision-tool.sh"]
    TMP[("一時ディレクトリ<br>src・cache・home・gopath")]
    GOCMD["PATH の go"]
    BIN["decide のバイナリ<br>(一時ディレクトリの中)"]
    GITCMD["PATH の git"]
    WT[("作業ツリーの ADR のファイル<br>(adr-candidates だけ)")]

    DOCS -->|"1. 解決"| REF
    DOCS -->|"2. 取り出し"| ODB
    DOCS -->|"3. bash で実行"| LAUNCH
    LAUNCH -->|"ls-tree・cat-file"| ODB
    LAUNCH --> TMP
    LAUNCH -->|"go build"| GOCMD
    GOCMD --> TMP
    GOCMD --> BIN
    LAUNCH -->|"実行"| BIN
    BIN --> GITCMD
    GITCMD --> ODB
    BIN --> WT
    LAUNCH -.->|"信頼する"| GOCMD
    BIN -.->|"信頼する"| GITCMD

    class REF,ODB,TMP,WT data
    class DOCS enhanced
    class GOCMD,GITCMD process
    class LAUNCH,BIN newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["既存の構成要素"]
        L3["変える構成要素"]
        L4["新しい構成要素"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

### 2.2. コンポーネント配置

矢印 A → B は、Go のパッケージ A が B を import することを表す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CMD["cmd/decide"]
    DEC["internal/decide"]
    PM["internal/planmarker"]
    RUN["internal/cmdrunner"]
    CHIEF["internal/chief"]

    CMD --> DEC
    DEC --> PM
    DEC --> RUN
    CHIEF -->|"PR-4 から"| PM
    CHIEF --> RUN

    class CMD,DEC,PM newpkg
    class RUN process
    class CHIEF enhanced

    subgraph Legend["Legend"]
        L1["既存のパッケージ"]
        L2["変えるパッケージ"]
        L3["新しいパッケージ"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

-   `internal/cmdrunner` は、標準ライブラリだけに依存する（`go list -deps ./internal/cmdrunner` で、リポジトリの中のパッケージは自分だけである）。`internal/planmarker` も標準ライブラリだけに依存させる。そのため、起動スクリプトが取り出す一覧は、決定 11 の 5 つで閉じる。
-   `internal/planmarker` は `internal/chief` を import しない。`chief` が `planmarker` を使う向きだけである（決定 4）。

### 2.3. データフロー

`/runpr` の COVERAGE を例に、1 回の呼び出しの流れを示す。ほかの呼び出し元も、3 行目のサブコマンドと引数が違うだけである。

```mermaid
sequenceDiagram
    participant A as エージェント（手順）
    participant G as git
    participant L as 起動スクリプト
    participant B as go build
    participant D as decide

    A->>G: rev-parse --verify 'refs/remotes/origin/main^{commit}'
    G-->>A: 解決したコミット C
    A->>G: --no-replace-objects show C:.claude/commands/_lib/decision-tool.sh
    G-->>A: 起動スクリプトの中身（スクラッチパッドに書く）
    A->>L: bash <launcher> C review-records coverage <LAST> <HEAD> [<PLAN>]
    L->>L: env -i で起動し直す・一時ディレクトリを作る
    L->>G: ls-tree -r -z C -- go.mod cmd/decide …
    L->>G: cat-file blob <oid>（ファイルごと）
    alt go がない・一時ディレクトリに書けない・ビルドが失敗する
        L-->>A: 終了コード 3、標準エラーに理由
        A->>A: 止まって対処を報告する
    else ビルドが成功する
        L->>B: 隔離した環境で go build
        B-->>L: decide のバイナリ
        L->>D: decide review-records coverage <LAST> <HEAD> [<PLAN>]
        D->>G: GIT_ を除いた環境で plumbing を読む
        D-->>L: 標準出力（ALL / PARTIAL <n>）と終了コード
        L->>L: 一時ディレクトリを消す
        L-->>A: decide の標準出力と終了コード（0・1、ほかは 2）
        A->>A: 今の規則で読む（0 以外は PARTIAL）
    end
```

## 3. コンポーネント設計 (Component Design)

### 3.1. 起動スクリプト `decision-tool.sh`（F-001、AC-02〜AC-06・AC-15、決定 1・7〜11）

#### 3.1.1. 置き場所と呼び出しの形

置き場所は `.claude/commands/_lib/decision-tool.sh` である。今のスクリプトと同じく、手順が解決したコミットから `git --no-replace-objects show` で取り出し、作業ツリーの外のスクラッチパッドに書いて走らせる。

```text
bash <launcher> <commit> <subcommand> [<argument>...]
```

-   `<commit>` は解決したコミットの 40 桁の小文字の 16 進である。起動スクリプトは、これが commit のオブジェクトであることを確かめ、このコミットのツリーだけを取り出す。`refs/remotes/origin/main` を自分では読み直さない。手順が起動スクリプトを取り出したコミットと、ビルドするコミットを同じにするためである（AC-02）。
-   `<subcommand>` とその後の引数は、そのまま `decide` に渡す。起動スクリプトはサブコマンドの名前を確かめない。モードを知らないままにして、判定の契約を変えるとき（#1228）に起動スクリプトを変えずに済むようにするためである。
-   起動スクリプトは bash 3.2 で動く。macOS の `/bin/bash` で動かせるようにし、`make test` の bash 4 の要件を外すためである（AC-21）。

#### 3.1.2. 処理の順序

1.  **環境の隔離:** `env -i` で `PATH`・`HOME`・`TMPDIR` だけを残して起動し直す。今のスクリプトと同じ形である（`.claude/commands/_lib/review-records.sh:281-286`）。`GIT_` の変数を除き、取り出しの git には、今の `review-records.sh` と同じ環境（`GIT_CONFIG_NOSYSTEM=1`・`GIT_CONFIG_GLOBAL=/dev/null`・`GIT_ATTR_NOSYSTEM=1`・`GIT_NO_REPLACE_OBJECTS=1`・`GIT_GRAFT_FILE=/dev/null`、`:293-294`）と `--no-replace-objects` を与える。
2.  **引数の確かめ:** `<commit>` が 40 桁の小文字の 16 進でないとき、commit のオブジェクトでないとき、サブコマンドがないときは、起動の失敗（`2`）にする。
3.  **一時ディレクトリ:** `mktemp -d "${TMPDIR:-/tmp}/decision-tool.XXXXXX"` で作る。作れないときは、ビルドの失敗（`3`、理由 `temp-dir`）にする。すべての経路（正常の終わり、失敗、`INT`・`TERM`・`HUP`）で消す。
4.  **取り出し:** 3.1.3 のとおり。失敗は起動の失敗（`2`）にする（AC-12 の「取り出しの失敗」）。
5.  **ビルド:** `go` が `PATH` にないときは、ビルドの失敗（`3`、理由 `no-go`）にする。3.1.4 の環境で `go build` を走らせ、失敗はビルドの失敗（`3`、理由 `go-build`）にする（決定 10）。
6.  **実行:** `decide` を、`env -i` で `PATH`・`HOME`・`TMPDIR`（呼び出し元の値）だけを渡し、標準入力を `/dev/null` にして、呼び出し元の作業ディレクトリで走らせる。標準出力と標準エラーは、そのまま通す。
7.  **後始末と終了:** 一時ディレクトリを消し、3.1.5 の終了コードで終わる。消すのに失敗したときは、標準エラーに書くが、終了コードは変えない。判定はすでに出ており、残ったディレクトリは信頼の境界に関わらないためである。

#### 3.1.3. 取り出し（決定 8・11）

-   `git ls-tree -r -z <commit> -- go.mod cmd/decide internal/decide internal/planmarker internal/cmdrunner` の項目を読む。`-z` の区切りは、bash 3.2 の `read -d ''` で読める。
-   取り出すのは、モードが `100644` か `100755`、種類が `blob` で、パスが `go.mod` であるか、上の 4 つのディレクトリの直下の `.go` ファイルで `_test.go` でないものだけである。サブディレクトリ（`internal/cmdrunner/testutil` など）は取り出さない。
-   パスは `[A-Za-z0-9._/-]` の文字だけを受け付ける。ほかの文字のパス、シンボリックリンク（`120000`）、サブモジュール（`160000`）が上の対象に当たるときは、取り出しの失敗にする。`go.mod` がないときも同じである。
-   中身は `git cat-file blob <oid>` で書き出す。`cat-file` は `--filters`・`--textconv` を付けなければ変換を通さないので、属性・フィルタ・行末の変換は効かない（決定 8）。

#### 3.1.4. ビルドの環境（AC-04・AC-05、決定 9）

`go build` は、次の環境変数だけを持つ環境で走らせる。呼び出し元から届くのは `PATH` と `TMPDIR` だけである。

| 変数 | 値 | 理由 |
|---|---|---|
| `PATH` | 呼び出し元の値 | `go` と、`go` が起動するツールを見つける |
| `TMPDIR` | 呼び出し元の値 | `go` の作業用のディレクトリ |
| `HOME` | `<一時ディレクトリ>/home` | telemetry の設定を読まない・書き込みを残さない（決定 9） |
| `GOPATH` | `<一時ディレクトリ>/gopath` | 利用者の `GOPATH` に書かない |
| `GOCACHE` | `<一時ディレクトリ>/cache` | 呼び出しごとに空のビルドキャッシュ |
| `GOTOOLCHAIN` | `local` | toolchain を取得しない |
| `GOENV` | `off` | Go の環境の設定ファイルを読まない |
| `GOFLAGS` | 空 | 呼び出し元の選択肢を届かせない |
| `GOPROXY` | `off` | モジュールを取得しない |
| `GOWORK` | `off` | 一時ディレクトリの親にある `go.work` を読まない |
| `CGO_ENABLED` | `0` | C のコンパイラを起動しない |

-   `go build` の選択肢は `-trimpath -buildvcs=false -o <一時ディレクトリ>/decide ./cmd/decide` である。`-buildvcs=false` は、ビルドが git を起動しないようにするためである。
-   `GOROOT`・`GOCACHEPROG`・`GOEXPERIMENT`・`GODEBUG` などは、`env -i` で届かない（AC-05）。
-   2026-11-30 に手元で、一時ディレクトリの親に `go.work` を置いて確かめた。`GOWORK=off` を付けないと `go env GOWORK` がその `go.work` を指し、付けると読まない。

#### 3.1.5. 終了コードと標準エラー（AC-12・AC-15、決定 7）

| 終了コード | 意味 | 標準出力 | 呼び出し元の扱い |
|---|---|---|---|
| `0`・`1` | `decide` が終えた | `decide` の出力 | 今のスクリプトの終了コードとして読む（AC-07） |
| `2` | 起動か実行の失敗（引数の誤り、取り出しの失敗、`decide` が `0`・`1` 以外で終わった） | 何もないか、`decide` が途中まで書いたもの | 今のスクリプトの失敗と同じ安全側の判定（AC-12） |
| `3` | ビルドの失敗 | 何も書かない | その呼び出しで止まり、対処を報告する（AC-15） |

-   ビルドの失敗のとき、標準エラーの 1 行目は `decision-tool: build failed: <理由>` である。`<理由>` は `no-go`・`temp-dir`・`go-build` のどれかで、`go-build` のときは、その後に `go` の標準エラーをそのまま続ける。
-   起動か実行の失敗のとき、標準エラーの 1 行目は `decision-tool: <理由の文>` である。
-   どの呼び出し元も、今は `0` 以外を失敗として読む（3.5.2）。そのため、`2` は今の読み方のまま安全側になる。`decide` が `2`・`3` で終わることはない（3.2.1）ので、起動スクリプトの `2`・`3` と混ざらない。

#### 3.1.6. 起動スクリプトがしないこと

-   判定をしない。モード・記録の行・計画書・`_context.md` を読まない。
-   作業ツリーにファイルを作らず、変えない（AC-03）。書くのは一時ディレクトリの中だけで、ビルドしたバイナリも、`PATH` が見つける場所には置かない。
-   ネットワークに接続しない（AC-04）。
-   `refs/remotes/origin/main` を読み直さない（3.1.1）。`/fixpr` が Fix エージェントの後で ref を読み直して比べる確かめは、今と同じく手順が行う（AC-02、`.claude/commands/fixpr.md:718-724`）。

### 3.2. 判定のツール `decide`（F-001・F-002・F-003、AC-01・AC-07〜AC-14、決定 3・12）

#### 3.2.1. サブコマンドと契約

| サブコマンド | 移す元 | 引数（サブコマンドの後） | 契約の正本 |
|---|---|---|---|
| `review-records` | `review-records.sh` | `coverage <LAST_REVIEWED> <HEAD> [<PLAN>]`、`unreviewed <HEAD> [<PLAN>]`、`cross-check <ENTRY> <HEAD> <PLAN> [<SIDE>]`、`fable …`（`cross-check` の別名）、`review-range <HEAD> <PLAN> <SIDE>` | `review-records.sh` の冒頭の注記（`:1-273`）と、それを読む手順の文書 |
| `high-review` | `high-review-decision.sh` | `<PLAN> <TARGET> <BASE>` | `high-review-decision.sh` の冒頭の注記（`:1-40`）と `.claude/commands/_lib/high-review.md` の「Entry 1」 |
| `adr-candidates` | `adr-correction-candidates.sh` | `[<path-file>...]` | `adr-correction-candidates.sh` の冒頭の注記（`:1-66`）と `.claude/commands/fixpr.md:705-746` |

-   **対象のモード:** 実装の最初の PR の基点の `origin/main` にあるすべてのモードである（AC-01・AC-24）。タスク 0131 の PR-2 が `cross-check` に 4 つ目の引数 `<SIDE>` を足したものと、0131 が足す規則（重い側と軽い側のパターンの重なりの検査など）を含む。上の表の引数は、0131 の PR-1 が足した形（`c2348bc3`）である。
-   **出力と終了コード:** 各モードの標準出力の行の形と、終了コードの意味は、今のスクリプトと同じである（AC-07）。失敗の形も同じである。例えば、`review-records` の `coverage` は `PARTIAL` だけを書いて `1` で終わり、`high-review` は `RUN` を書いて `0` で終わり、標準エラーに理由を書く（`.claude/commands/_lib/high-review-decision.sh:23-27`）。
-   **終了コードの範囲:** `decide` が返すのは `0` か `1` だけである。知らないサブコマンドは、標準エラーに理由を書いて `1` で終わる。呼び出し元は決まったサブコマンドしか渡さないので、手順の中では起きない。
-   **ファイルの書き込み:** `decide` はファイルを書かない。今のスクリプトの契約（「writes no file」）と同じである。

#### 3.2.2. 型と入口

`cmd/decide` は、`internal/decide` の入口を呼んで、その戻り値で終わるだけである。入口の形を次に示す（名前は計画で確かめる）。

```go
// Invocation is one run of the decision tool, as the launcher starts it.
type Invocation struct {
	Args   []string  // the subcommand and its arguments
	Dir    string    // the working directory the tool was started in
	Env    []string  // the caller's environment; only PATH, HOME, and TMPDIR are read
	Stdout io.Writer
	Stderr io.Writer
}

// Run runs one subcommand and returns the exit status, 0 or 1. It writes no
// file, reads standard input never, and connects to no network.
func Run(ctx context.Context, inv Invocation) int
```

-   テストは `Run` を、試験用のリポジトリを `Dir` にして直接呼ぶ。プロセスの作業ディレクトリと環境変数を変えないので、テストを並列に走らせられる。
-   サブコマンドごとの判定は、`internal/decide` の中の公開しない関数に置く。手順から見える契約は、`Run` の引数と出力と終了コードだけである。

#### 3.2.3. git の読み方（AC-10・AC-11・AC-14、決定 12）

-   **環境:** git の子プロセスの環境は、`Invocation.Env` の `PATH`・`HOME`・`TMPDIR` に、今のスクリプトが設ける値（`GIT_CONFIG_NOSYSTEM=1`・`GIT_CONFIG_GLOBAL=/dev/null`・`GIT_ATTR_NOSYSTEM=1`・`GIT_TERMINAL_PROMPT=0`・`GIT_OPTIONAL_LOCKS=0`・`GIT_NO_REPLACE_OBJECTS=1`・`GIT_GRAFT_FILE=/dev/null`・`GIT_NO_LAZY_FETCH=1`・`LC_ALL=C`）を足して組み立てる。`Invocation.Env` のほかの変数は使わない。`cmdrunner.GitEnv` で `GIT_` の変数を除いた後に足すので、呼び出し元の `GIT_DIR`・`GIT_CONFIG_PARAMETERS` なども届かない（申し送り H-04）。
-   **graft:** `GIT_GRAFT_FILE=/dev/null` は、3 つのサブコマンドのどれにも設ける。今は `review-records.sh` だけが設けている（`.claude/commands/_lib/review-records.sh:294`）。`high-review-decision.sh:61` と `adr-correction-candidates.sh:90-91` は設けていないので、これは要件書が決めた、意図した契約の変更である（要件書 1 章「replace ref と graft は、3 つの判定のどれにも効かない」）。
-   **大域の選択肢:** `cmdrunner.GitHardening` の選択肢（`--no-replace-objects` を含む）に、各スクリプトの `GIT_OVERRIDES` の `-c` の値（`review-records.sh:296-` など）を足す。今の `-c` の値は、判定を変える設定を固定するためのものなので、サブコマンドごとにそのまま移す。
-   **バイト列:** コミットメッセージ・計画書・`_context.md`・git の出力は、`[]byte` のまま比べる。`string` に変えて比べるときも、UTF-8 として置き換えない。`bufio.Scanner` は行の長さに上限があるので使わず、出力を全部読んでから分ける。行末の CR は落とさない（AC-11）。
-   **大きさ:** `cmdrunner.Options` の `MaxOutput` は 0（上限なし）にする。今のスクリプトは出力をすべて読むので、上限を置くと判定が変わりうるためである（要件書 4.2）。
-   **git の失敗:** git のコマンドが失敗したときは、その値を判定に使わず、そのモードの契約の失敗で終える（AC-14）。例えば、`git merge-base --is-ancestor` は、終了コード `0` を「祖先である」、`1` を「祖先でない」と読み、ほかの終了コード（128 など）は失敗にする。この区別は、`cmdrunner.ExitError` の `Code` で行う。

#### 3.2.4. 「Harness model mapping」の表の読み方

-   表の構文解析は、`internal/decide` の 1 か所に置く。`review-records` と `high-review` の両方が使う（要件書 4.5）。今は 2 つのスクリプトに写しがあり（例: `review-records.sh:348`・`high-review-decision.sh:119` の `parse_harness_mapping`）、共通のテスト入力（`cmd/yt2column/harness_mapping_cases_test.go`）で同期を保っている。
-   規則は、今と同じく `_context.md` の「Harness model mapping」の「Strict grammar」に従う。`decide` は、表を `origin/main` の `_context.md` から読む（今と同じく、`git cat-file` で `refs/remotes/origin/main` の木から読む）。
-   表は `chief` も使わないので、共有の読み取りには置かない。

### 3.3. 共有の読み取り `internal/planmarker`（決定 4・14、申し送り H-02）

#### 3.3.1. 置くもの

`_context.md` の「PR marker conventions」の part 2〜4 の読み方と、計画書の PR の進み具合のチェックボックスの文を置く。今は、同じ読み方が `high-review-decision.sh` と `internal/chief/task.go` に 2 つある。

| 置くもの | 今の `chief` の実装 | 今のスクリプトの実装 |
|---|---|---|
| フェンスの追跡（3 つ以上の `` ` `` か `~` の印、閉じないフェンス） | `internal/chief/task.go:182-230`（`docLines`・`fencedLines`・`fenceMarker`） | `high-review-decision.sh` の `locate_value` の中 |
| 古い値の表（part 4）の読み方 | `internal/chief/task.go:272-319`（`ParseOldValues`） | `high-review-decision.sh` の step 0 |
| 値の場所（PR マーカーの節、または §3 の `PR 構成`）と値の行の読み方（part 2・3） | `internal/chief/task.go:362-454`（`locateField`・`readRequirement`） | `high-review-decision.sh` の `locate_value` |
| PR の進み具合のチェックボックスの文 | `internal/chief/task.go:628-653`（`progress`） | `review-records.sh` の `checkbox_only` |

-   読み方は、今のスクリプトの契約に合わせる（AC-08）。`chief` の今の実装は、その形を作る元として使うが、両者が違うときはスクリプトに合わせる。今の一致のテストが確かめるのは区分（`NONE value-low`・`NONE value-absent`・`RUN`）だけである（`internal/chief/markers_parity_test.go:22-33`）。
-   `chief` だけが使う読み方（自動送信の欄 `**自動送信**`、ステップの読み方、`対応 issue` の行）は、`chief` に残す。`decide` だけが使う読み方（記録の行、表の読み方）は、`internal/decide` に置く。
-   日本語のリテラル（`作成ポイント`・`PR 構成`・`**実装モデル要件**: `・チェックボックスの文）は、`internal/planmarker` だけに置く。`internal/decide` には日本語のリテラルを置かない（3.6.3）。

#### 3.3.2. 入口の形

公開する名前の形を次に示す。型の細部は計画で決める。

```go
// Target names the place a plan holds a PR's values: a PR marker's number,
// or the single-PR record of a plan without markers.
type Target struct{ /* unexported */ }

func MarkerTarget(n int) (Target, error)
func SingleTarget() Target

// OldValues maps the old implementation model values to the current ones,
// read from _context.md's PR marker conventions, part 4.
type OldValues struct{ /* unexported */ }

func ParseOldValues(contextDoc []byte) (OldValues, error)

// Requirement is the reading of a plan's implementation model requirement
// for one target: a value, an old value read as a value, an unreadable value,
// no value, or two places that could hold it.
type Requirement struct{ /* unexported */ }

func ReadRequirement(plan []byte, target Target, old OldValues) Requirement
```

-   `ParseOldValues` が失敗を返すのは、今のスクリプトが `_context.md` を読めないとして失敗する場合である。`chief` の今の `ParseOldValues` は失敗を返さない（`internal/chief/task.go:284`）ので、PR-4 で `chief` の読み方がこの点で変わる。変わったことで `chief` のテストが通らないときは、決定 4 のとおり止めて人に尋ねる。

#### 3.3.3. `chief` への影響

-   `chief` の切り替えは PR-4 で行う（決定 6）。PR-1〜PR-3 の間は、`chief` の読み方はそのままで、2 つの読み方が並ぶ（決定 14）。
-   PR-4 の後、利用者は `make install-chief` で `chief` を入れ直す。`chief` の引数・出力・終了コード（`docs/dev/chief_architecture.md`）は変えないので、プロトコル番号は上げない。
-   `CLAUDE.md` の「Go Idioms」の、`chief` の計画書の読み取り（`internal/chief/task.go`）に当てた日本語のリテラルの例外は、PR-4 で、`chief` に残るリテラル（`**自動送信**: `・`ステップ`・`対応 issue: ` など）に範囲を狭める。

### 3.4. タスク 0131 の後の対象

実装は、タスク 0131 のすべての PR がマージされた後に始める（AC-24）。そのとき、0131 の PR-2 によって、次が `origin/main` にある見込みである（[0131 実装計画書](../0131_cross_check_light_role/03_implementation_plan.md) の PR-2 のステップ）。

-   `review-records.sh` の重い側と軽い側のパターンの重なりの検査（ステップ 2-1）。
-   `cross-check-review.md` の「The validity decision」の呼び出しへの `<SIDE>` の追加（ステップ 2-2）と、`task-pr-handoff.md` Part B step 3 のやり直しへの `<SIDE>` の追加（ステップ 3-2）。
-   新しいコマンド `.claude/commands/crosscheck.md` の `review-range` の呼び出し（ステップ 4-1）。

PR-1 の計画では、基点の `origin/main` の 3 つのスクリプトとその呼び出し元を、もう一度数え直す。本書の数（1.4・3.5）と違うときは、計画書に記録して、基点のものに従う。

### 3.5. 呼び出し元の手順（F-003・F-004、AC-09・AC-12・AC-13・AC-15・AC-16・AC-18、決定 1・7・13）

#### 3.5.1. 呼び出しの形

呼び出し元は、今と同じく 3 行を別々のコマンドとして書く。2 行目で取り出すファイルと、3 行目の形だけが変わる。`/runpr` の COVERAGE の例を示す。

```bash
git rev-parse --verify 'refs/remotes/origin/main^{commit}'
git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decision-tool.sh > <launcher>
bash <launcher> <origin-main-commit> review-records coverage <LAST_REVIEWED> <HEAD> [<PLAN>]
```

-   `<origin-main-commit>` は、1 行目が出した ID である。2 行目と 3 行目の両方に、同じ値を書く。
-   `/fixpr` の ADR の照合では、2 行目に `--no-replace-objects` を足す（決定 13）。`2> <error-file>` で標準エラーを残す形は変えない。
-   今の呼び出し元と、切り替えた後の 3 行目は次のとおりである。

| 呼び出し元（`c2348bc3`） | 切り替えた後の 3 行目 |
|---|---|
| `.claude/commands/_lib/task-pr-handoff.md:229-231`（Part B step 2.5） | `bash <launcher> <origin-main-commit> review-records coverage none <HEAD> [<PLAN>]` |
| `.claude/commands/_lib/task-pr-handoff.md:341-343`（Part B step 3） | `bash <launcher> <origin-main-commit> review-records unreviewed <HEAD> <PLAN>` |
| `.claude/commands/_lib/cross-check-review.md:102-104`（「The validity decision」） | `bash <launcher> <origin-main-commit> review-records cross-check <ENTRY> <HEAD> <PLAN> <SIDE>`（`<SIDE>` は 0131 の PR-2 の後の形） |
| `.claude/commands/_lib/high-review.md:201-203`（「Running the decision」） | `bash <launcher> <origin-main-commit> high-review <PLAN> <TARGET> <BASE>` |
| `.claude/commands/runpr.md:620-622`（step 3 の COVERAGE） | `bash <launcher> <origin-main-commit> review-records coverage <LAST_REVIEWED> <HEAD> [<PLAN>]` |
| `.claude/commands/fixpr.md:729-731`（Phase 3 の ADR の項目） | `bash <launcher> <origin-main-commit> adr-candidates <path-file>... 2> <error-file>` |
| `.claude/commands/crosscheck.md`（0131 の PR-2 で加わる） | `bash <launcher> <origin-main-commit> review-records review-range <HEAD> <PLAN> <SIDE>` |

#### 3.5.2. 結果の読み方（AC-09・AC-12・AC-15）

各呼び出し元の差分は、次の 4 種類に限る（AC-09）。

1.  取り出して走らせる 2 行目と 3 行目。
2.  それを説明する文（「`origin/main`'s copy of the … script」を「`origin/main`'s copy of the launcher, which builds the decision tool from that commit」のように改める）。
3.  失敗を数え上げる文（「the first or second line fails, the third exits with another status」）。3 行目の終了コード `3` を除く形に改める。
4.  ビルドの失敗で止まる文（下の表）。

成功の出力の読み方と、ビルドの失敗のほかの失敗を安全側のどの結果として読むかは変えない。今の各呼び出し元の失敗の読み方と、ビルドの失敗のときの止まり方を、次の表に示す。

| 呼び出し元 | 今の失敗の読み方（変えない） | ビルドの失敗（終了コード `3`）のとき |
|---|---|---|
| Part B step 2.5 | merge-base からの BASE で CLI レビューを走らせる（`task-pr-handoff.md:233-236`） | step 2.6 に進まず、push せず、止まる |
| Part B step 3 | `origin/main..<D>` のすべてを未レビューとして挙げる（`:345-352`） | PR を作らず、止まる |
| 「The validity decision」 | `MISSING <merge-base>`（Entry 3 の 2 回目と Entry 4 の最後の段では止まる。`cross-check-review.md:125-128`） | 入口に関わらず、remedy を走らせず、止まる |
| 「Running the decision」 | `RUN`、標準エラーを示す（`high-review.md:208-213`） | 上位モデルのレビューを走らせず、PR を開かず、止まる |
| `/runpr` step 3 | COVERAGE を `PARTIAL`（`runpr.md:628-632`） | マージの質問に進まず、止まる |
| `/fixpr` Phase 3 | ADR の項目をすべて落とす（`fixpr.md:738-745`） | ADR の項目を落としたうえで、Final report にビルドの失敗と対処を書く（下の注） |
| `/crosscheck` | 0131 の PR-2 が定める失敗の扱い | レビューを走らせず、止まる |

-   **報告:** 止まるときは、起動スクリプトの標準エラーと、対処を報告に出す。対処は、理由が `no-go` なら「`origin/main` の `go.mod` の版以上の Go を入れる」、`temp-dir` なら「書ける一時ディレクトリ（`TMPDIR`）を使う」、`go-build` なら「Go を `go.mod` の版に上げる。`go` の標準エラーがほかの理由を示すときは、それに従う」である（AC-15）。
-   **`/fixpr` の注:** `/fixpr` の ADR の照合は、修正の round の途中にある。ここで止まると、修正の round が commit されずに終わる。ADR の項目を落とすことは、今のスクリプトの失敗と同じ安全側の結果で、残りの修正には影響しない。そのため、`/fixpr` では、項目を落として round を続け、Final report でビルドの失敗と対処を示す。AC-15 の「それより後の判定・レビュー・push をしない」は、PR を開く手順とマージの手順に当てる。`/fixpr` は、そのどちらでもなく、この判定のほかに判定を呼ばない。この読み方は 7.3 のガードのテストで固定し、本書のレビューで人が確かめる。
-   **代わりの判定をしない（AC-13）:** どの呼び出し元も、失敗の代わりに作業ツリーのツールや残ったスクリプトを走らせない。この文は、今の「never the work tree's」と同じ位置に残す。

#### 3.5.3. 古いブランチ（AC-18）

PR-3 のマージの後、古い手順の文書を持つブランチは、2 行目で `review-records.sh` などを `origin/main` から取り出せずに失敗する。どの呼び出し元も、2 行目の失敗を安全側の判定として読む（3.5.2 の表の「今の失敗の読み方」）。そのため、成功の判定（`ALL`・`VALID`・`NONE`・`SKIP`・`match`）にはならない。クロスチェックの部分レビューの push の直前の確かめは止まり、そのブランチからは PR を開けない。対処（そのブランチに `origin/main` を取り込む）は、ADR-0014 の「結果」（すでに書いた）と、PR-3 の説明に書く。

### 3.6. 規則と文書（F-004、AC-17・AC-19〜AC-23）

#### 3.6.1. `docs/dev/conventions/dev_tools.md`

-   **「Kinds of tools」（`:10-28`）:** main ビルド型ツールの段落を足す。「手順が、呼び出しのたびに、解決した `origin/main` のコミットから取り出した起動スクリプトで、同じコミットのツリーからビルドして走らせる開発ツール。今は `decide` だけである」という内容である。
-   **Rule 4（`:58-72`）:** main ビルド型ツールの契約を変えるときの例外を足す。ツールを先に `main` に入れ、開いているブランチの古い呼び出しの形を受け付け続けるか、安全側で失敗させる。手順はブランチの文書を読み、ツールは `origin/main` からビルドするので、同じ PR で変えると、その PR 自身の手順が判定を得られないためである（理由の正本は ADR-0014）。
-   **Rule 5（`:74-168`）:** 「Per-run tools」「CI-only tools」と並べて、「Main-built tools」の節を足す。内容は次のとおりである。
    -   main ビルド型ツールは、この節のインストール型ツールの規則の対象外である。利用者は入れない。`--protocol` の番号を持たない（AC-06）。
    -   エージェントは、手順の中で、起動スクリプトを通してだけ、このツールをビルドして走らせる。起動スクリプトは解決したコミットから取り出し、作業ツリーの外で走らせる。作業ツリー・ブランチ・ほかのコミットからは、手順のためにビルドしない（AC-02・AC-13）。
    -   起動スクリプトの条件は、Rule 6 が今のスクリプトに課す条件を引き継ぐ。判定をしない、`origin/main` のコミットから取り出して作業ツリーの外で走らせる、ビルドの失敗をほかの失敗と分け、ほかの失敗は安全側の判定にする、性質を永続の Go のテストで確かめ、テストが壊したときに失敗することを確かめる、の 4 つである。
    -   開発のための例外（作業ツリーの `decide` をテストや手元の入力で走らせること）は、インストール型ツールと同じ条件で許す。
-   **「Cloud sessions」（`:160-163`）:** 「何もビルドしない」を、インストール型ツールに限る。main ビルド型ツールは、Go のない環境ではビルドの失敗で止まることを書く（要件書 4.4）。
-   **Rule 6（`:170-184`）:** 除く（AC-19）。「Not covered here」に Rule 6 への参照はない。

#### 3.6.2. `CLAUDE.md`・`AGENTS.md`・アダプタ・用語集

-   **`CLAUDE.md` の「Tool Execution Safety」（`:1257-`）:** 「The agents never install or build an installed developer tool」の後に、main ビルド型ツールは起動スクリプトを通して手順がビルドし、この禁止の対象外である、という 1 文を足す。インストール型ツールの禁止の文は変えない。
-   **`AGENTS.md:9`:** 同じ 1 文を足す。
-   **`.claude/commands/_lib/harness-antigravity.md`:** 「Prohibited Commands」の 1（`:77-79`）に、main ビルド型ツールを起動スクリプトで走らせることは、この禁止に当たらないと足す。「Sandbox Elevation Rules」の 3（`:57-59`）は、起動スクリプトの実行も「a single repository decision … script invoked as `bash <script>`」に当たることを書く。
-   **`CLAUDE.md` の「Development Notes」（`:971-975`）:** bash 4 の要件の項目を除く。PR-3 の後、bash 4 を要するテストは残らない。2026-11-30 に確かめた。`BASH_VERSINFO`・`bash 4`・`declare -A` などを使うのは、`high-review-decision.sh`、`cmd/yt2column/test_helpers_bash.go`、`review_records_test.go`、`internal/chief/markers_parity_test.go` と、タスク 0127 の `_checks/` だけである（`_checks/` は `make test` が走らせない）（AC-21）。
-   **`CLAUDE.md` の「Go Idioms」（`:1111-1126`）:** 2 つのスクリプトに当てた日本語のリテラルの例外を、`internal/planmarker` に当て直す。範囲は今と同じく、計画書の見出し・欄名・値の行の書き出し・チェックボックスの文と一致しなければならないリテラルに限る（AC-22）。
-   **`CLAUDE.md` の「Declare, don't infer」:** 例外を 1 つ足す。範囲・理由・境界は次のとおりである（AC-23）。
    -   **範囲:** `internal/decide` と `internal/planmarker` は、コミットメッセージの記録の行、計画書、`_context.md` の表、git の出力（`rev-list`・`diff-tree`・`ls-files` など）、引数のファイルの中身と ADR のファイルの名前を見て振る舞いを選ぶ。
    -   **理由:** これらは、エージェント・git・人が書く、型では表せない外の値であり、判定がその読み方そのものだからである。
    -   **境界:** 受け付けない形の入力は、ツールの失敗か、今の契約が定める安全側の結果にする。
-   **`CLAUDE.md` の「Claude Commands」の段落（`:306`）:** `_lib/review-records.sh` を `decide review-records` に改める。
-   **`docs/translation_glossary.md`:** 「main ビルド型ツール（main-built tool）」と「起動スクリプト（launcher script）」を、`:139-140` の「インストール型ツール」「都度ビルド型ツール」の並びに加える（AC-19）。
-   **`docs/dev/conventions/package_reference.md`:** `internal/decide` と `internal/planmarker` の行を足す。

#### 3.6.3. ADR

-   **ADR-0014:** 本 PR で更新する（決定 1・5）。決定 1 の項目「`origin/main` からビルドする判定のツール」に、起動スクリプトと種類の名前を書く。決定 4 の「選んだもの」の文で、種類の名前を使う。「採らなかった案」に、手順の文書にコマンドを並べる案と、インストール型ツールに起動のサブコマンドを足す案を足す。「経緯」に本書の行を足す。決定 1 の「食い違い」の記述（Rule 6 が残っていること）は、PR-3 で除く（AC-20）。
-   **ADR-0035:** 変えない。決定（日本語のリテラルを置いてよい場所を例外として限る）は変わらず、「`origin/main` からビルドする Go の判定のツールを含む」という今の文は、`internal/planmarker` を含む判定のツールにそのまま当てはまる。食い違いの記述（「この 2 つの判定はまだ … シェルスクリプト」）は、PR-3 で除く（AC-20）。
-   **ADR-0013・ADR-0050:** 決定は変わらない（要件書 5 章）。スクリプトの名前（ADR-0013 の `:59`、ADR-0050 の `:102`・`:150`）は、PR-3 で、古くなった参照の訂正として改める。

### 3.7. 既存のテストへの影響

| テスト | 今確かめていること | 変え方 |
|---|---|---|
| `cmd/yt2column/review_records_test.go`（2903 行。`TestReviewRecordsCoverage`・`…Unreviewed`・`…Mode`・`…CrossCheck`・`…FableAlias`・`…ReviewRange` ほか） | スクリプトを bash で走らせた結果 | PR-2 で、同じ表を `decide` でも走らせて、スクリプトとの一致を確かめる。PR-3 で、スクリプトを走らせる部分を除き、表を `decide` のテストとして残す（7.1） |
| `cmd/yt2column/high_review_decision_test.go`（`TestHighReviewDecision`） | 同上 | PR-1 で一致を確かめ、PR-3 でスクリプトの部分を除く |
| `cmd/yt2column/adr_candidates_docs_test.go`（`TestADRCorrectionCandidates`） | 同上 | 同上 |
| `cmd/yt2column/harness_mapping_cases_test.go` | 2 つのスクリプトの表の写しの同期 | PR-3 で、表の場合を `internal/decide` の表の読み方のテストに移す。写しの同期の目的はなくなる |
| `TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite` | 呼び出し元の 3 行の形 | PR-3 で、3.5.1 の形（起動スクリプトの取り出しと、`bash <launcher> <commit> <subcommand> …`）とビルドの失敗の文を確かめる形に改める |
| `cmd/yt2column/test_helpers_bash.go` | bash 3.2 と bash 4 で走らせる補助 | PR-3 で除く。起動スクリプトのテスト（7.2）は、`/bin/bash` があればそれでも走らせる |
| `internal/chief/markers_parity_test.go`（`TestMarkerReadingMatchesDecisionScript`） | `chief` の読み方と `high-review-decision.sh` の区分の一致 | PR-3 で、比べる相手を `internal/planmarker` の `ReadRequirement` に改める（Go どうし、bash 不要）。PR-4 で `chief` が `planmarker` を使うようになったら消す |
| `internal/chief/test_helpers.go:32` | コメントが `high-review-decision.sh` を名指す | PR-3 で改める |
| `internal/ciskip/git_test.go:296` | `.claude/commands/_lib/review-records.sh` を非コードのパスとして扱わない例 | PR-3 で、例のパスを `.claude/commands/_lib/decision-tool.sh` に改める（パスの規則の例であり、スクリプトの有無には依らない） |
| `internal/chief/task.go` のコメント（`:23`・`:184`・`:273`・`:280`・`:332`・`:363`） | スクリプトの名前を名指す | PR-3 で、`internal/planmarker` を名指す形に改める（PR-4 で、その多くは `planmarker` に移る） |

テストを消す PR（PR-3 のスクリプトの部分、PR-4 の一致のテスト）は、`CLAUDE.md` の「Testing Strategy」のとおり、消すコミットを単独にし、`make coverage-compare` を走らせる（7.4）。

### 3.8. コンポーネントの責務（新しく作るファイルと変えるファイル）

| ファイル | 種類 | 責務 | PR |
|---|---|---|---|
| `.claude/commands/_lib/decision-tool.sh` | 新規 | 取り出し・環境の隔離・ビルド・実行・後始末と、終了コードの区別（3.1） | PR-1 |
| `cmd/decide/main.go` | 新規 | `internal/decide.Run` を呼んで終わる | PR-1 |
| `internal/decide/`（`decide.go`・`git.go`・`mapping.go`・`highreview.go`・`adrcandidates.go`・`reviewrecords.go` など） | 新規 | サブコマンドの振り分け、git の読み方、表の読み方、3 つの判定（3.2） | PR-1（`reviewrecords.go` は PR-2） |
| `internal/planmarker/` | 新規 | 計画書の PR マーカーと実装モデル要件、古い値の表、チェックボックスの文（3.3） | PR-1 |
| `internal/decide/*_test.go`・`internal/planmarker/*_test.go` | 新規 | 判定と読み方の単体テスト | PR-1・PR-2 |
| `cmd/yt2column/decision_tool_test.go`（名前は計画で決める） | 新規 | 起動スクリプトのテストと、取り出す一覧と依存の一致（7.2） | PR-1 |
| `cmd/yt2column/review_records_test.go`・`high_review_decision_test.go`・`adr_candidates_docs_test.go`・`harness_mapping_cases_test.go`・`test_helpers_bash.go` | 変更 | 3.7 のとおり | PR-1〜PR-3 |
| `.claude/commands/_lib/review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh` | 削除 | — | PR-3 |
| `.claude/commands/_lib/task-pr-handoff.md`・`cross-check-review.md`・`high-review.md`・`runpr.md`・`fixpr.md`・`crosscheck.md` | 変更 | 呼び出しの形と、ビルドの失敗の扱い（3.5） | PR-3 |
| `.claude/commands/_context.md`（`:97`・`:158`・`:170`・`:202`・`:240-247`）・`_lib/pr-review-escalation.md:65`・`_lib/local-cli-review.md:323`・`runplan.md`（`:137`・`:173`・`:310`） | 変更 | スクリプトの名前を `decide` のサブコマンドの名前に改める | PR-3 |
| `.claude/commands/_lib/harness-antigravity.md` | 変更 | 3.6.2 のとおり | PR-3 |
| `docs/dev/conventions/dev_tools.md`・`CLAUDE.md`・`AGENTS.md`・`docs/translation_glossary.md`・`docs/dev/conventions/package_reference.md` | 変更 | 3.6.1・3.6.2 のとおり | PR-3（`package_reference.md` は PR-1 で足し、PR-3 で整える） |
| `docs/dev/adr/0014-deterministic-checks-in-go.md` | 変更 | 本 PR で決定を改め、PR-3 で食い違いの記述を除く | 本 PR・PR-3 |
| `docs/dev/adr/0035-language-policy.md`・`0013-review-setup.md`・`0050-fable-partial-review.md` | 変更 | 食い違いの記述を除く・名前の訂正（3.6.3） | PR-3 |
| `internal/chief/task.go`・`internal/chief/markers_parity_test.go`・`internal/chief/test_helpers.go` | 変更 | 3.3.3・3.7 のとおり | PR-3・PR-4 |
| `internal/ciskip/git_test.go` | 変更 | 3.7 のとおり | PR-3 |

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 失敗の分類

| 分類 | 起きる場所 | 例 | 結果 |
|---|---|---|---|
| 取り出しの失敗 | 手順の 1 行目・2 行目 | ref が commit を指さない、起動スクリプトが `origin/main` にない | 今のスクリプトの失敗と同じ安全側の判定（3.5.2） |
| 起動の失敗 | 起動スクリプト（終了コード `2`） | 引数の誤り、取り出しの失敗、受け付けないパス | 同上 |
| ビルドの失敗 | 起動スクリプト（終了コード `3`） | `go` がない、Go が古い、一時ディレクトリかビルドキャッシュに書けない | その呼び出しで止まり、対処を報告する（AC-15） |
| 実行の失敗 | 起動スクリプト（終了コード `2`） | `decide` のパニック、シグナル | 今のスクリプトの失敗と同じ安全側の判定 |
| 判定の中の失敗 | `decide`（終了コード `0`・`1`） | git の失敗、読めない計画書、表の文法の誤り | そのモードの契約が定める失敗の出力（AC-14） |

### 4.2. `decide` の中のエラーの型

`decide` の中のエラーは、手順には見せない。手順に見えるのは、各モードの契約の失敗の出力と、標準エラーの診断の文だけである。テストで失敗の種類を `errors.Is` で確かめられるように、次のような番兵のエラーを置く（名前は計画で決める）。

```go
var (
	ErrUsage       = errors.New("decide: arguments of another form")
	ErrGit         = errors.New("decide: a git step failed")
	ErrContextDoc  = errors.New("decide: origin/main's _context.md is missing or malformed")
	ErrPlan        = errors.New("decide: the plan cannot be read")
)
```

`internal/planmarker` も、読めない文書を番兵のエラーで返す（`ErrMalformed` など）。

### 4.3. 標準エラーの文

-   `decide` の診断の文は、今のスクリプトと同じ接頭辞（`review-records: `・`high-review-decision: `・`adr-correction-candidates: `）で始める。呼び出し元が標準エラーの内容を報告に出すとき（例: `.claude/commands/_lib/high-review.md:211-213`）に、どの判定の文かが分かるようにするためである（AC-12）。文の言い回しは契約ではない。
-   起動スクリプトの文は、`decision-tool: ` で始める（3.1.5）。ビルドの失敗の 1 行目の `<理由>` の 3 つの値は、手順が対処を選ぶのに使うので、契約に含める。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。製品のコードとデータに触れない。`docs/dev/security.md` の適用は N/A である（要件書 4.2）。

### 5.2. 開発ツールの信頼の境界

守る性質は、「審査されるブランチと、作業ツリーの外に書けるエージェントが、判定を変えられない」ことである（要件書 4.2）。次の図は、判定に届きうる経路と、それを断つ仕組みを示す。

矢印 A → B は、「A が B に影響しうる」を表す。点線の矢印は、受け入れた危険を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    BR["審査されるブランチ<br>(作業ツリー・コミット)"]
    AG["作業ツリーの外に書けるエージェント"]
    CFG[(".git/config・info/attributes<br>refs/replace・info/grafts")]
    REFM[("refs/remotes/origin/main")]
    ENV[("呼び出し元の環境変数<br>GOFLAGS・GIT_DIR など")]
    UCACHE[("利用者のビルドキャッシュ")]
    GOROOTS[("GOROOT・PATH の go・git・bash")]
    REC[("記録の行・計画書<br>引数のファイル・ADR のファイル")]
    L["起動スクリプト"]
    D["decide"]

    BR -->|"作業ツリーはビルドしない"| L
    AG --> CFG
    AG --> REFM
    AG --> UCACHE
    AG -.-> GOROOTS
    CFG -->|"plumbing・no-replace・GIT_GRAFT_FILE で断つ"| L
    REFM -->|"/fixpr が読み直して比べる"| L
    ENV -->|"env -i で断つ"| L
    UCACHE -->|"空のキャッシュで断つ"| L
    GOROOTS -.->|"受け入れた危険"| L
    REC -->|"今の契約どおりに読む"| D
    L --> D

    class CFG,REFM,ENV,UCACHE,GOROOTS,REC data
    class BR,AG problem
    class L,D newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["脅威の元"]
        L3["新しい構成要素"]
    end
    class L1 data
    class L2 problem
    class L3 newpkg
```

| 脅威 | 断つ仕組み | 根拠 |
|---|---|---|
| ブランチが判定のコードを変える | ビルドするのは解決したコミットのツリーだけ。起動スクリプトも同じコミットから取り出す | AC-02、3.1.1 |
| replace ref で、起動スクリプトかツールのソースか判定の入力を差し替える | 取り出しの `git --no-replace-objects show`、起動スクリプトの `GIT_NO_REPLACE_OBJECTS=1`、`decide` の `--no-replace-objects` | AC-02・AC-10、決定 13 |
| graft で、判定の読む履歴を差し替える | 起動スクリプトと `decide` の `GIT_GRAFT_FILE=/dev/null`（3 つのサブコマンドのすべて） | AC-10、3.2.3 |
| `info/attributes`・`.git/config` の属性とフィルタで、取り出す中身を変える | `git cat-file blob` で変換なしに書き出す | AC-02、決定 8 |
| `refs/remotes/origin/main` を動かして、別のコミットのツールを選ばせる | `/fixpr` は Fix エージェントの後で ref を読み直して比べ、記録したコミット ID から取り出す（今と同じ） | AC-02、`.claude/commands/fixpr.md:718-724` |
| 呼び出し元の環境変数（`GOFLAGS`・`GOTOOLCHAIN`・`GOCACHEPROG`・`GOROOT`・`GIT_DIR` など） | 起動スクリプトの `env -i` と 3.1.4 の固定の値、`decide` の git の環境の組み立て | AC-05・AC-10 |
| 共有のビルドキャッシュに置いたもの | 呼び出しごとの空のビルドキャッシュ | AC-05 |
| 一時ディレクトリの親の `go.work` | `GOWORK=off`（2026-11-30 に確かめた） | AC-05、3.1.4 |
| ビルドがネットワークに接続する（モジュール・toolchain・telemetry） | `GOPROXY=off`・`GOTOOLCHAIN=local`・`HOME` を一時ディレクトリに | AC-04、決定 9 |
| `GOROOT` の標準ライブラリのソースや、`PATH` の `go`・`git`・`bash` を書き換える | 断たない。受け入れた危険である（今のスクリプトも `PATH` の `bash`・`git` を信頼している） | 要件書 4.2 |

**信頼できない入力。** `decide` は、記録の行・計画書・引数のファイル・作業ツリーの ADR のファイルを、今のスクリプトの契約どおりに読む（AC-07・AC-10・AC-11、要件書 4.2）。受け付けない形の入力は、ツールの失敗か、今の契約の安全側の結果にする（AC-23 の境界）。引数のファイルの中身は、今と同じくコマンドの引数に渡さず、バイト列として比べるだけにする（`adr-correction-candidates.sh:9-11`）。

**後始末。** 一時ディレクトリには、取り出したソースとビルドしたバイナリがある。起動スクリプトが消すまでの間に、ほかのプロセスがバイナリを書き換えうる。これは、作業ツリーの外に書けるエージェントの危険の一部で、要件書 4.2 が受け入れた危険の範囲である。`mktemp -d` は、作ったディレクトリを利用者だけが書ける権限にする。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 起動スクリプト

矢印 A → B は、処理の順序を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    S(["bash launcher commit subcommand args"])
    ENVI["env -i で起動し直す"]
    ARG{"commit は 40 桁の<br>commit のオブジェクトか"}
    MK{"一時ディレクトリを作れたか"}
    EXT{"ls-tree と cat-file で<br>取り出せたか"}
    HASGO{"go が PATH にあるか"}
    BLD{"隔離した環境で<br>go build が成功したか"}
    RUN["decide を走らせる"]
    ST{"decide の終了コードは<br>0 か 1 か"}
    CLEAN["一時ディレクトリを消す"]
    E01(["0 か 1 で終わる"])
    E2(["2 で終わる<br>(安全側)"])
    E3(["3 で終わる<br>(止まる)"])

    S --> ENVI --> ARG
    ARG -->|"いいえ"| E2
    ARG -->|"はい"| MK
    MK -->|"いいえ"| E3
    MK -->|"はい"| EXT
    EXT -->|"いいえ"| CLEAN
    EXT -->|"はい"| HASGO
    HASGO -->|"いいえ"| CLEAN
    HASGO -->|"はい"| BLD
    BLD -->|"いいえ"| CLEAN
    BLD -->|"はい"| RUN --> ST
    ST --> CLEAN
    CLEAN -->|"取り出しの失敗・decide が 0・1 以外"| E2
    CLEAN -->|"go がない・ビルドの失敗"| E3
    CLEAN -->|"decide が 0 か 1"| E01

    class ENVI,RUN,CLEAN newpkg
    class ARG,MK,EXT,HASGO,BLD,ST process
    class E2,E3 problem

    subgraph Legend["Legend"]
        L1["判断"]
        L2["起動スクリプトの処理"]
        L3["失敗の終わり"]
    end
    class L1 process
    class L2 newpkg
    class L3 problem
```

### 6.2. PR を開く手順での止まり方

`/mkarch` で Part B を進めるとき、ビルドの失敗は、最初の判定の呼び出し（起動の入口、`cross-check-review.md:189`）で起きる。手順はそこで止まるので、クロスチェックの部分レビュー、CodeRabbit CLI のレビュー、push の直前の確かめは走らない。手元の Go を上げてから、同じコマンドを走らせ直す。これが、要件の決定「ビルドできないときは、最初の呼び出しで止まる」の形である。

## 7. テスト戦略 (Test Strategy)

### 7.1. 判定の契約のテスト（申し送り H-05、AC-07・AC-08・AC-10・AC-11・AC-14）

-   **一致の確かめ（PR-1・PR-2）:** 今のスクリプトのテストの表（`review_records_test.go` などの場合の一覧と、試験用のリポジトリを作る補助）を、そのまま `decide` にも使う。各場合で、スクリプトの結果と `decide.Run` の結果を並べ、標準出力が同じであることと、終了コードの区分（`0` か `0` 以外か）が同じであることを確かめる（AC-08）。今の期待値の確かめも残す。
-   **スクリプトを消した後（PR-3）:** スクリプトを走らせる部分を除き、同じ表を `decide.Run` の期待値のテストとして残す。表の場合は減らさない。
-   **環境（AC-10）:** `Invocation.Env` に `GIT_DIR`・`GIT_CONFIG_PARAMETERS`・`GIT_OBJECT_DIRECTORY` を置いた場合と、置かない場合で、出力が同じであることを確かめる。試験用のリポジトリに replace ref と graft を置き、判定が変わらないことを確かめる（`high-review`・`adr-candidates` では新しく加わる性質である）。
-   **バイト列（AC-11）:** 不正な UTF-8 の記録の行、CR の行末、`bufio.Scanner` の既定の上限（64 KiB）を超える長い行を持つ場合を置く。
-   **git の失敗（AC-14）:** `merge-base --is-ancestor` が 128 で終わる場合（存在しないオブジェクトを渡すなど）に、「祖先でない」として扱わず、契約の失敗になることを確かめる。
-   **壊して確かめる:** `CLAUDE.md` の「Testing Strategy」のとおり、各テストが述べた理由で失敗することを、実装を壊して確かめ、コミットのメッセージに書く。

### 7.2. 起動スクリプトのテスト（AC-02〜AC-05・AC-15）

試験用のリポジトリに、小さな Go のモジュール（`go.mod` と、引数と環境を出力するだけの `cmd/decide`）を持つコミットを作り、起動スクリプトをそのコミットで走らせる。`go` は本物を使う。1 回のビルドに数秒かかるので、場合は代表に絞る。

-   **取り出すツリー:** `info/attributes` に `export-ignore`・`export-subst` と `filter` を置いても、replace ref でブロブを差し替えても、ビルドされるソースが変わらないこと。作業ツリーに違う `cmd/decide` を置いても、それがビルドされないこと（AC-02）。
-   **作業ツリーと PATH:** 走らせる前後で、作業ツリーの状態（`git status --porcelain` と、追跡していないファイルの一覧）が変わらないこと。`$(go env GOPATH)/bin` にファイルが増えないこと（AC-03）。
-   **環境:** 呼び出し元に `GOFLAGS=-tags=x`・`GOTOOLCHAIN=go1.99`・`GOWORK`・`GOCACHE` を置いても、ビルドと出力が変わらないこと。一時ディレクトリの親に `go.work` を置いても同じこと（AC-05）。
-   **後始末:** 正常の終わりと、各失敗の終わりで、`TMPDIR` に起動スクリプトのディレクトリが残らないこと（AC-05）。
-   **終了コード:** `go` のない `PATH` で `3` と理由 `no-go`、`go.mod` の版が手元より新しいコミットで `3` と理由 `go-build`、書けない `TMPDIR` で `3` と理由 `temp-dir`、`decide` がパニックするコミットで `2`、`decide` が `1` で終わるコミットで `1` になること（AC-15、決定 7）。
-   **取り出す一覧（決定 11）:** 起動スクリプトの一覧が、`go list -deps ./cmd/decide` のリポジトリの中のパッケージと一致すること。
-   **bash 3.2:** `/bin/bash` が 3.2 の環境（macOS）では、それでも走らせる。

### 7.3. 文書のガードのテスト

-   **呼び出しの形:** `TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite` を、3.5.1 の 3 行の形と、3.5.2 のビルドの失敗の文を確かめる形に改める（PR-3）。`/fixpr` の取り出しに `--no-replace-objects` があることも確かめる。
-   **代わりの判定がないこと（AC-01・AC-13）:** `.claude/commands/` の文書に、3 つのスクリプトの名前の取り出し（`git … show …:…/review-records.sh` など）が残らないことは、PR-3 の `diff` の確かめで一度だけ確かめる。消した名前がないことを確かめる永続のテストは置かない（`CLAUDE.md` の「Testing Strategy」の「Document tests」）。

### 7.4. テストの削除

-   PR-3 でスクリプトを走らせるテストの部分（`runScript` とその補助、`test_helpers_bash.go`、`harness_mapping_cases_test.go` の同期の部分）を消すコミットと、PR-4 で一致のテストを消すコミットは、それぞれ単独にする。`make coverage-compare BASE=<親のコミット>` を走らせ、結果を最後の行までコミットのメッセージと PR の説明に書く（`CLAUDE.md` の「Testing Strategy」）。
-   消すのはスクリプトのテストなので、製品の Go の関数の網羅は下がらない見込みである。下がったときは、表の場合を `decide` のテストに移せていない印なので、移してから消す。

### 7.5. 実地の確かめ

-   **時間（要件書 4.1）:** PR-1 で、`decide` そのものを 1.4 と同じ条件でビルドし、壁時計と CPU 時間を計画書に記録する。
-   **手順の通し（PR-3）:** PR-3 の自身の手順（`/runplan` が PR を開く手順）が、`origin/main` の起動スクリプトと `decide` で判定することで、通しの確かめになる（AC-16）。
-   **Antigravity:** Antigravity のサンドボックスの中で `go build` が一時ディレクトリに書けるかは、確かめていない。書けないときは、ビルドの失敗（`3`、理由 `go-build` か `temp-dir`）で止まり、安全側である。PR-3 の後に Antigravity で 1 回走らせて確かめ、書けないときは「Sandbox Elevation Rules」の 2 の種類に起動スクリプトを加えることを、別の issue で扱う。

## 8. 実装の優先順位 (Implementation Priorities)

実装は、タスク 0131 のすべての PR がマージされた後に始める（AC-24）。PR の順序は決定 6 のとおりである。各 PR の後の `main` で、手順はいつも判定を得られる（AC-16）。

1.  **PR-1: 起動スクリプト・共有の読み取り・`high-review`・`adr-candidates`。**
    1.  `internal/planmarker`（3.3）とそのテスト。
    2.  `internal/decide` の入口・git の読み方・表の読み方（3.2.2〜3.2.4）。
    3.  `high-review` と `adr-candidates`。スクリプトとの一致のテスト（7.1）。
    4.  `cmd/decide` と起動スクリプト（3.1）、そのテスト（7.2）、`package_reference.md` の行。
    5.  手順の文書とスクリプトは変えない。`main` には、スクリプトと `decide` が並ぶ。
2.  **PR-2: `review-records`。** 5 つのモードと、スクリプトとの一致のテスト（7.1）。PR-1 と同じく、手順の文書とスクリプトは変えない。
3.  **PR-3: 切り替えと削除と規則。**
    1.  呼び出し元を 3.5 のとおりに切り替える。3 つのスクリプトを消す（AC-17）。
    2.  テストを 3.7 のとおりに改め、スクリプトのテストの部分を単独のコミットで消す（7.4）。
    3.  規則と文書を 3.6 のとおりに改める。ADR-0014・ADR-0035 の食い違いの記述を除く（AC-20）。
    4.  PR の説明に、古いブランチの対処（`origin/main` を取り込む）を書く（AC-18）。
4.  **PR-4: `chief` の切り替え。** `internal/chief/task.go` の 3.3.1 の読み方を `internal/planmarker` に置き換える。一致のテストを単独のコミットで消す（7.4）。マージの後に `chief` の入れ直しを利用者に頼む（3.3.3）。

## 9. 将来の拡張性 (Future Extensibility)

-   **判定の契約の見直し（#1228）:** 契約を Go に合わせて見直すときは、Rule 4 の例外（3.6.1）のとおり、`decide` を先に `main` に入れ、開いているブランチの古い呼び出しの形を受け付け続けるか、安全側で失敗させる。起動スクリプトはサブコマンドの名前を知らない（3.1.1）ので、見直しで起動スクリプトを変える必要はない。
-   **判定の追加:** 新しい副作用のない判定は、`decide` のサブコマンドとして足す。新しい依存のパッケージを足すときは、起動スクリプトの取り出す一覧も変える。一覧と依存の一致のテスト（7.2）が、変え忘れを CI で止める。
-   **ビルドの費用:** 1 回の呼び出しの費用は、壁時計で 4 秒ほどである（1.4）。この費用が問題になったら、ビルドの結果を信頼できる形で共有する方法（例えば、解決したコミットごとに、利用者だけが書けるディレクトリに置き、内容のハッシュで確かめる）を、別のタスクで検討する。要件書は共有のビルドキャッシュを使わないと決めたので、本タスクでは扱わない。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 扱い |
|---|---|
| H-01: 取り出し方とビルドの仕方 | 起動スクリプトが、plumbing（`ls-tree`・`cat-file blob`）で取り出し、3.1.4 の環境でビルドする（決定 1・8・9）。`git archive` は属性と変換が効くので使わない。graft は `GIT_GRAFT_FILE=/dev/null` で効かない形にする。起動スクリプト自体も `origin/main` から取り出す（候補案の 2 つ目） |
| H-02: ツールの数・名前・パッケージの構成 | 1 つのツール `decide` に 3 つのサブコマンドを置く（決定 3）。計画書の読み方は `internal/planmarker` で `chief` と共有し、`chief` の切り替えは PR-4 で行う（決定 4）。一致のテストは PR-4 で要らなくなる（3.7） |
| H-03: 種類の位置づけと規則の文 | 新しい種類「main ビルド型ツール」を立て、用語集に加える（決定 5）。Rule 5 に「Main-built tools」の節を足し、ビルドするのは解決したコミットのツリーだけであることを書く（3.6.1） |
| H-04: 環境からの切り離し | 起動スクリプトの `env -i` に加え、`decide` も git の環境を固定の一覧から組み立てる（決定 12、3.2.3）。テストで `GIT_` の変数を設定して確かめる（7.1） |
| H-05: ガードのテストの移し方 | PR-1・PR-2 で、同じ表でスクリプトと `decide` の一致を確かめる。PR-3 でスクリプトを消し、表を `decide` のテストとして残す（7.1）。消すテストはカバレッジの比較をする（7.4） |
| H-06: ビルドの所要時間 | 同じ規模のツールで測り、手順ごとの呼び出しの回数を数えた（1.4）。`decide` そのものの時間は PR-1 で測る（7.5） |

## 付録 A. 受け入れ基準との対応

| AC | 設計の箇所 |
|---|---|
| AC-01 | 3.2.1（対象のモード）、3.5（呼び出し元）、決定 2 |
| AC-02 | 3.1.1・3.1.3・3.1.6、5.2 |
| AC-03 | 3.1.6、7.2 |
| AC-04 | 3.1.4、決定 9 |
| AC-05 | 3.1.2・3.1.4、7.2 |
| AC-06 | 3.6.1（Rule 5 の「Main-built tools」） |
| AC-07 | 3.2.1 |
| AC-08 | 3.3.1、7.1 |
| AC-09 | 3.5.2 |
| AC-10 | 3.2.3、7.1 |
| AC-11 | 3.2.3、7.1 |
| AC-12 | 3.1.5、3.5.2、4.1 |
| AC-13 | 3.5.2、3.6.1 |
| AC-14 | 3.2.3、7.1 |
| AC-15 | 3.1.5、3.5.2、6.2、決定 10 |
| AC-16 | 8 章、7.5 |
| AC-17 | 8 章の PR-3、決定 2 |
| AC-18 | 3.5.3 |
| AC-19 | 3.6.1・3.6.2 |
| AC-20 | 3.6.3、8 章の PR-3 |
| AC-21 | 3.1.1、3.6.2 |
| AC-22 | 3.3.1、3.6.2 |
| AC-23 | 3.6.2 |
| AC-24 | 3.4、8 章 |
