# アーキテクチャ設計書：fixprguard finish の build-checks-failed の出力に失敗箇所を残す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-07 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下、要件定義書）の F-001〜F-003 を実現する設計を定める。本書が挙げるコードの行は、`origin/main` の `56bac614` で読んだものである。

変更は 2 つの部分からなる。

- **テストの実行経路のフラグ（F-001）:** `make test` の 1 つ目の `go test` と、それと同じフラグで走らせる 4 つの実行経路から `-v` を外し、`-tags test -race` にそろえる。
- **`finish` が返す末尾の上限（F-002）:** `fixprguard` の定数 `maxBuildOutputTail` を 8 KiB から 16 KiB にする。

`-v` がなければ、`go test` は通ったパッケージについて `ok` の要約の行を 1 行だけ出す。そのため、失敗したパッケージより後ろの出力は 1 パッケージ 1 行になり、`finish` が切り出す末尾に、失敗したテストとパッケージの行が残る。`finish` は出力の中身を読まず、切り出す量だけが変わる。

### 1.1. 設計原則

- **出力の中身で振る舞いを選ばない:** `finish` は、make のターゲットの出力を解析しない。失敗箇所を末尾に残す役目は、`go test` の出力の形（`-v` なしで 1 パッケージ 1 行）に任せる。`CLAUDE.md` の「Declare, don't infer」に新しい例外を足さない（要件定義書「issue #1356 で決めたこと」）。
- **契約を変えない:** `finish` の出力の形（`stop`・`stage`・区切りのブロックの `output`）、番兵、終了コード、プロトコル番号を変えない。`/fixpr` と `/runpr` の手順書（`.claude/commands/fixpr.md`・`runpr.md`）も変えない（AC-08・AC-09）。
- **フラグの一致を保つ:** フラグをそろえている 5 つの実行経路から `-v` を一度に外す。一致は、既存のガードのテストが引き続き確かめる（AC-03・AC-05）。
- **1 回だけの確かめは一時スクリプトにする:** 実際の `make test` の出力に頼る確かめ（AC-06・AC-10）は、恒久のテストにせず、タスクの `_checks/` の一時スクリプトで PR ごとに行う（[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」）。

### 1.2. 概念モデル

矢印 A → B は「A のデータから B が作られる」ことを表す。緑のノードが、このタスクで変える箇所である。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    FLAGS[("go test のフラグ<br>-tags test -race")]
    GOTEST["go test ./..."]
    OUT[("make の標準出力と<br>標準エラー出力")]
    TAIL["runMake の末尾の切り出し<br>(maxBuildOutputTail = 16 KiB)"]
    FENCE["Fence"]
    BLOCK[("区切りのブロック")]
    JSON[("finish の 1 行の JSON<br>(stop・stage・output)")]
    AGENT["/fixpr の Phase 4"]

    FLAGS --> GOTEST
    GOTEST --> OUT
    OUT --> TAIL
    TAIL --> FENCE
    FENCE --> BLOCK
    BLOCK --> JSON
    JSON --> AGENT

    class OUT,BLOCK,JSON data
    class GOTEST,FENCE,AGENT process
    class FLAGS,TAIL enhanced

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["変えない構成要素"]
        L3["このタスクで変える箇所"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

### 1.3. 末尾に何が残るか

次の図は、パッケージの並びで前の方にあるパッケージが 1 つ失敗したときの、連結した出力の並び（上から下）を、変更の前後で比べたものである。矢印は出力の並びの順を表す。赤のノードが末尾から押し出される部分、緑のノードが末尾に残る部分である。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    subgraph Before["変更の前 (-v あり、末尾 8 KiB)"]
        B1[("失敗したパッケージの出力<br>(--- FAIL の行と FAIL の行)")]
        B2[("後ろのパッケージの<br>通ったテストのログ (数百 KiB)")]
        B3[("標準エラー出力<br>(make のエラーの行)")]
        B1 --> B2 --> B3
        class B1 problem
        class B2,B3 data
    end

    subgraph After["変更の後 (-v なし、末尾 16 KiB)"]
        A1[("失敗したパッケージの出力<br>(--- FAIL の行と FAIL の行)")]
        A2[("後ろのパッケージの ok の行<br>(全体で約 4.8 KB)")]
        A3[("標準エラー出力<br>(make のエラーの行)")]
        A1 --> A2 --> A3
        class A1 enhanced
        class A2,A3 data
    end

    subgraph Legend["Legend"]
        L1[("末尾から押し出される部分")]
        L2[("末尾に残る、失敗の手がかり")]
        L3[("そのほかの出力")]
    end
    class L1 problem
    class L2 enhanced
    class L3 data
```

変更の後、後ろのパッケージの行は全体で 4,850 バイトである（要件定義書 §1 の計測）。16 KiB の末尾のうち、残りの約 11 KiB を失敗したパッケージ自身の出力に使える。末尾に残らない場合（パッケージ自身の出力が大きい失敗、2 つ以上のパッケージの失敗、30 分の制限時間による停止）は、要件定義書 F-002「末尾に残らない場合」のとおり受け入れる。

### 1.4. 設計の際に決めたこと（2026-12-07）

- **AC-10 の確かめ方（[design_handoff.md](design_handoff.md) H-01）:** タスクの `_checks/` の一時スクリプトで確かめ、確かめのラベルは `test` とする。人が推奨案を選んだ。理由: 実際の `make test` の出力の形に依存する確かめを恒久のテストにすると、`make test` の中で `make test` を走らせることになる。また、手で走らせて記録するだけでは、AC-10 に当てはまる確かめのラベル（`test`・`static`・`diff`・`manual`）がない。`manual` は文の内容だけを定める AC に使うラベルである。スクリプトの性質は §7.3 に定める。ADR: なし（このタスクの確かめ方の選択で、ほかのタスクを縛らない）。
- **上限の値の確かめ方（H-02）:** 既存の `TestFinishBuildCheckFailureOutput` を、16,384 バイトより長い出力を偽の runner に返させ、`output` の中身の長さをテストの中に書いた値（16,384）と比べる形に改める。あわせて、連結が 16,384 バイト以下のときに全体を返す事例を足す。人が推奨案を選んだ。理由: 定数で長さを参照する今の形では、定数の値を変えても通り、上限が 16 KiB であることを確かめられない。値の `static` の確かめは、末尾を切り出すことまでは確かめない。また、16,384 バイト以下の事例を確かめるテストは、今はない（`internal/fixprguard/worktree_flow_test.go:547-567` は長い出力の事例だけを持つ）。ADR: なし（テストの作りの選択である）。
- **ガイドの値を照合しないこと（H-03）:** [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の上限の値を実装と照合する文書のテストは足さず、PR のレビューで読む（`manual`）。人が推奨案を選んだ。理由: この値はめったに変わらず、ずれたときの害はガイドの数字が古くなることにとどまる。一方で、表の行を見つけて値を取り出すガードは、表の書き方が変わるたびに直す必要があり、維持の費用が見合わない。`CLAUDE.md` の「Testing Strategy」と [ADR-0016](../../dev/adr/0016-document-test-policy.md) は、誤りが起きにくい、害が小さい、または維持の費用が見合わない文書の確かめを足さないと定めている。ADR: なし（ADR-0016 の既存の規則を当てはめる判断である）。
- **各ハーネスで `finish` の出力がまるごと届くこと（H-04）:** 3 つのハーネスで、`/fixpr` が `stdout` を読む方法（ファイルを読むツール）で 16 KiB の `output` を持つ JSON を読ませ、末尾まで届くことを確かめた。人が推奨案（人が実機で確かめる）を選んだ。結果は §6.2 に記録する。`fixpr.md` は変えない（AC-09）。ADR: なし（確かめた結果の記録で、決定を変えない）。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

矢印 A → B は「A が B を走らせる」ことを、点線の矢印 A -.-> B は「A が B の値を読んで確かめる」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    MK[("Makefile<br>test・test-product・test-dev・doc-guard")]
    PC[(".pre-commit-config.yaml<br>go-test フック")]
    GUARD["internal/devguard<br>フラグの一致のガード"]
    FIXPR["/fixpr Phase 4"]
    FINISH["fixprguard finish<br>(internal/fixprguard runMake)"]
    MAKE["make fmt・test・lint"]
    COMMIT["git commit<br>(pre-commit のフック)"]
    GOTEST["go test -tags test -race ./..."]

    FIXPR --> FINISH
    FINISH --> MAKE
    FINISH --> COMMIT
    MAKE --> GOTEST
    COMMIT --> GOTEST
    GUARD -.-> MK
    GUARD -.-> PC

    class FIXPR,MAKE,COMMIT,GOTEST process
    class FINISH,GUARD enhanced
    class MK,PC enhanced

    subgraph Legend["Legend"]
        L1[("設定のファイル")]
        L2["変えない構成要素"]
        L3["このタスクで変える構成要素と設定"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

`MK` と `PC` は設定のファイル（データ）であり、このタスクで変えるので緑で示す。

### 2.2. コンポーネントの配置

新しいパッケージも、新しい型も足さない。変えるのは既存のファイルの値と、文書・テスト・一時スクリプトである（§3.3 の表）。

### 2.3. データの流れ

`/fixpr` の Phase 4 から、失敗の出力がエージェントに届くまでの流れを示す。この流れの手順は今と同じで、変わるのは `runMake` が切り出す量と、`go test` の出力の中身だけである。

```mermaid
sequenceDiagram
    participant F as /fixpr Phase 4
    participant L as long-run
    participant G as fixprguard finish
    participant M as make test
    participant T as go test

    F->>L: finish を CAP none で起動
    L->>G: 実行 (stdout・stderr を実行ごとのディレクトリへ)
    G->>M: make test (30 分の制限時間)
    M->>T: go test -tags test -race ./...
    T-->>M: 失敗 (出力: 失敗したパッケージの出力と、後ろの ok の行)
    M-->>G: 終了コード 2 と、標準出力・標準エラー出力
    G->>G: 連結の末尾 16,384 バイトを Fence で囲む
    G-->>L: 1 行の JSON (stop: build-checks-failed, stage: test, output)
    L-->>F: finished (終了コード 1)
    F->>F: stdout をファイルを読むツールで読み、output をデータとして報告する
```

## 3. コンポーネント設計 (Component Design)

### 3.1. データ構造

型は変えない。`finish` が失敗を返す既存の型は次のとおりである（`internal/fixprguard`）。

```go
// BuildCheckError reports a build check stage that exited unsuccessfully,
// with the fenced tail of its output. Unchanged by this task.
type BuildCheckError struct {
	Stage  string
	Output Block
}
```

変えるのは、末尾の上限の定数の値だけである（`internal/fixprguard/worktree.go:31-33`）。型は `internal/fixprguard/worktree.go:206-209` にある。

```go
const (
	// maxBuildOutputTail is how much of a failed target's output finish
	// returns.
	maxBuildOutputTail = 16 << 10 // was 8 << 10
)
```

### 3.2. フラグの変更

| 実行経路 | 場所 | 今のフラグ | 変更の後 |
|---|---|---|---|
| `make test` の 1 つ目の `go test` | `Makefile:95-96` | `-tags test -race -v ./...` | `-tags test -race ./...` |
| `make test-product` | `Makefile:130-132` | `-tags test -race -v` | `-tags test -race` |
| `make test-dev` | `Makefile:134-135` | `-tags test -race -v` | `-tags test -race` |
| `make doc-guard` | `Makefile:187-194` | `-tags test -race -v` | `-tags test -race` |
| pre-commit の `go-test` フック | `.pre-commit-config.yaml:10-15` | `entry` が `tools/without-git-exec-path.sh go test -tags test -race -v ./...` | `tools/without-git-exec-path.sh go test -tags test -race ./...` |

変えないターゲットは次のとおりである。

- `make test-parse-norace`（`Makefile:157-158`）と `make readme-sync-check`（`Makefile:166-169`）は、`-v` を残す（要件定義書「要件定義の際に決めたこと（2026-12-07）」）。
- CI のターゲット（`make test-product-ci`・`make test-dev-ci`・`make doc-guard-ci`・`make test-ci`）は、すでに `-v` なしなので変えない。
- 結合テストのターゲット（`Makefile:346`・`:366`・`:390`）は、要件の範囲外なので変えない。

**`make doc-guard` の出力:** `doc-guard` のレシピは、成功したときに出力から `^ok` で始まる行だけを出し、失敗したときに全体を出す（`Makefile:187-194`）。`-v` を外しても、`go test` は各パッケージの `ok` の行を出すので、この振る舞いは変わらない。`TestMakeDocGuardOutput`（`internal/devguard/makefile_test.go:130`）は偽の `go` の出力でこのレシピを確かめており、フラグに依存しないので変えずに通る。

**コメント:** `Makefile` と `.pre-commit-config.yaml` のコメントのうち、フラグや出力を説明するものを読んだ（`56bac614`）。`-v` に触れるコメントも、`-v` があることを前提とする出力の説明もなかった。AC-04 はそうしたコメントの直しを認めているが、この設計では直す箇所を見込まない。実装で見つかったら AC-04 の範囲で直す。

### 3.3. コンポーネントの責務と変更するファイル

| ファイル | 種類 | 変更の内容 | 関わる AC |
|---|---|---|---|
| `Makefile` | 変更 | §3.2 の 4 つのレシピから `-v` を外す | AC-01・AC-03・AC-04 |
| `.pre-commit-config.yaml` | 変更 | `go-test` フックの `entry` から `-v` を外す | AC-02・AC-04 |
| `internal/devguard/makefile_test.go` | 変更 | `TestPreCommitGoTestMatchesMakeTest` の期待値 `wantTest`（`:40`）から `-v` を外す。確かめる項目は減らさない | AC-05 |
| `internal/fixprguard/worktree.go` | 変更 | `maxBuildOutputTail` を `16 << 10` にする（`:31-33`） | AC-07 |
| `internal/fixprguard/worktree_flow_test.go` | 変更 | `TestFinishBuildCheckFailureOutput`（`:547-567`）を、長さをテストの中の値と比べる形に改め、16,384 バイト以下の事例を足す（§7.1） | AC-07 |
| `CLAUDE.md` | 変更 | 「Test Commands」の `make test-product` の項（`:221`）と pre-commit の `go-test` フックの項（`:226`）、「Development Notes」の pre-commit の `go test` の記述（`:1171`）から `-v` を外す | AC-12 |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | 8 章の `build-checks-failed` の行（`:705`）の上限の値を 8 KiB から 16 KiB にする | AC-11 |
| `docs/dev/adr/0038-deadcode-and-race-free-timing.md` | 変更 | 「決定 1」の食い違いの項（`:47`）を除く。そのほかの AC-13 の項目は要件定義書の PR が書いた | AC-13 |
| `docs/tasks/0155_build_check_failure_log/_checks/` の下 | 新規（一時スクリプト） | AC-06 と AC-10 を確かめる一時スクリプト。ファイルの名前と数は計画で決める（§7.3） | AC-06・AC-10 |

変えないファイルは次のとおりである。

- **`internal/devguard/product_dev_targets_test.go` と `TestMakeDocGuardTargets`（`internal/devguard/makefile_test.go:86`）:** `make test` のフラグを実行のたびに読んで比べるので、変えずに通る（AC-05）。
- **`cmd/fixprguard/main.go`:** `stopOutput`（`:377-390`）と `encode`（`:392-401`）は、`BuildCheckError` の中身を JSON に移すだけで、上限を持たない。
- **`.claude/commands/fixpr.md`・`runpr.md`:** 差分を持たない（AC-09）。

**古い振る舞いを確かめる既存のテスト:** 古いフラグを文字列で持つテストは `TestPreCommitGoTestMatchesMakeTest` だけである（`internal/devguard/makefile_test.go:40`）。上限の値は、`TestFinishBuildCheckFailureOutput` が定数で参照している（`internal/fixprguard/worktree_flow_test.go:551`・`:564`）。上の表のとおり、どちらも直す。

### 3.4. 既存の方針との関係

フラグの統一の方針は [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) にあり、要件定義書の PR がすでに「`-v` を付けない」決定（決定 1）に更新した。本書はこの決定に従うだけで、新しい例外を作らない。ADR-0038 の決定 1 の食い違いの項は、実装の PR が除く（[adr.md](../../dev/conventions/adr.md) の「Discrepancy statements」）。

## 4. エラーハンドリング設計 (Error Handling Design)

新しいエラーの型も番兵も足さない。失敗は今と同じ番兵 `ErrBuildChecksFailed`（`internal/fixprguard/errors.go:56`）と型 `BuildCheckError` で表す（AC-08）。

| 状況 | `finish` の標準出力の JSON | 変更 |
|---|---|---|
| make のターゲットが失敗した | `stop` が `build-checks-failed`、`stage` と `output`（連結の末尾 16,384 バイトを区切りのブロックにしたもの） | 末尾の量だけが変わる |
| make を起動できなかった | `stop` が `build-checks-failed`、`stage` と `output` なし | なし |
| 標準出力か標準エラー出力が 64 MiB を超えた | 同上 | なし |
| 区切りのブロックを作れなかった | 同上 | なし |

**`/fixpr` が JSON を読めないとき:** 届いた JSON が途中で切れているなど、`stdout` を JSON として読めないとき、`/fixpr` は `build-checks-failed` ではなく「`finish` interrupted or unreadable」として止まる（`.claude/commands/fixpr.md:1076-1080`）。失敗を通ったと読み違えることはなく、安全側に止まる。§6.2 の確かめのとおり、ふつうの `go test` の出力ではこの停止は起きない。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. `docs/dev/security.md` の適用

N/A。本タスクは、開発ツールのフラグと `fixprguard` の 1 つの定数の変更である。`yt-dlp` の起動、API キーの扱い、字幕のキャッシュの読み書き、LLM API との通信、プロンプトや記事への信頼できないテキストの埋め込みのいずれにも当たらない（要件定義書 §4.2）。

### 5.2. 開発ツールの信頼の境界

[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界のうち、`finish` がエージェントに返す信頼できないテキストの量の上限が、8 KiB から 16 KiB に増える。守りの仕組みは変えない。

矢印 A → B は「A の出力が B に渡る」ことを表す。赤のノードが信頼できない入力の出どころ、緑のノードが守りである。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    CODE["修正のラウンドが<br>変えたかもしれないコード"]
    OUT[("make の出力<br>(任意のバイト列)")]
    TAIL["末尾の切り出し<br>(16,384 バイト)"]
    FENCE["Fence<br>(実行ごとの nonce)"]
    JSON[("1 行の JSON の output")]
    R6["/fixpr の規則 R6<br>(output をデータとして読む)"]

    CODE --> OUT
    OUT --> TAIL
    TAIL --> FENCE
    FENCE --> JSON
    JSON --> R6

    class CODE problem
    class OUT,JSON data
    class TAIL process
    class FENCE,R6 enhanced

    subgraph Legend["Legend"]
        L1["信頼できない入力の出どころ"]
        L2[("データ")]
        L3["変えない処理"]
        L4["守り (変えない)"]
    end
    class L1 problem
    class L2 data
    class L3 process
    class L4 enhanced
```

変えない守りは次のとおりである。

- **区切りのブロック:** 出力を、実行ごとの乱数を含む行で囲んで返す（`internal/fixprguard/fence.go:33-58`）。出力に含まれない nonce を選べなければ、`output` を返さない（AC-08）。
- **中身で振る舞いを選ばない:** `finish` は出力を解析しない（§1.1）。
- **データとして読む規則:** `/fixpr` は `output` をデータとして読む（`.claude/commands/fixpr.md` の規則 R6。AC-09）。

**残余リスク:** 区切りのブロックの中の文は、エージェントへの指示に見える文を含みうる。量が増えれば、そうした文を含む余地も増える。これは区切りのブロックと規則 R6 で扱う既存のリスクであり、本タスクは守りの仕組みを変えない（要件定義書 §4.2）。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 末尾の切り出し

`runMake`（`internal/fixprguard/worktree.go:385-401`）は、失敗した make のターゲットの標準出力と標準エラー出力をこの順に連結し、末尾 `maxBuildOutputTail` バイトを `Fence` で囲む。切り出しはバイトの位置で行うので、先頭が UTF-8 の文字の途中から始まりうる。JSON に書くとき、`encoding/json` は UTF-8 として不正なバイトを U+FFFD に置き換える（要件定義書 §3.2）。この流れは変わらず、変わるのは定数の値だけである。

### 6.2. エージェントへの届き方（H-04 の確かめ）

`finish` は結果を 1 行の JSON で標準出力に書き、`/fixpr` は `long-run` の実行ごとのディレクトリにある `stdout` を、ファイルを読むツールで読む（`.claude/commands/_lib/harness.md`「The `long-run` contract」）。

**確かめた方法（2026-12-07）:** `finish` の出力に似せた 1 行の JSON を作った。中身は、`--- FAIL:` の行と `FAIL` の行の後に `ok` の行が並ぶ 16,384 バイトの出力を、`BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだ `output` を持つ。JSON の 1 行は 17,302 文字だった（区切りの行と JSON のメンバの名前を除くと、ふつうの `go test` の出力が JSON のエスケープで増えた分は約 5% だった）。各ハーネスで、シェルを使わずにファイルを読むツールだけで読ませ、行の終わり（`END-UNTRUSTED-<nonce>\n"}`）まで届くかを見た。

| ハーネス | 読んだツール | 結果 | 確かめた者 |
|---|---|---|---|
| Claude Code | Read | 行の終わりまで届いた。切り詰めの印なし | 本書を書いたセッション |
| OpenCode（v2.4.3） | `read` | 行の終わりまで届いた。切り詰めの印なし | 人（2026-12-07） |
| Antigravity（`agy`） | `read_file` | 行の終わりまで届いた（`Showing lines 1-1 of 1`、17,302 文字）。切り詰めの印なし | 人（2026-12-07） |

したがって、ふつうの `go test` の出力なら、16 KiB の `output` を持つ JSON は 3 つのハーネスのどれでもまるごと会話に入り、`fixpr.md` の読み方を変える必要はない（AC-09）。

**確かめていない場合（受け入れるリスク）:** 制御文字が多い出力は、JSON のエスケープで長くなる（各バイトが `\u0001` などの 6 文字になる）。16,384 バイトがすべて制御文字なら約 98,000 文字になり、Claude Code がシェルの出力をファイルに退避する約 30,000 文字や、Antigravity の `read_file` が 1 回で返す 46,080 バイトを超えうる。今の 8 KiB でも、同じ出力は約 49,000 文字になり、同じことが起きうる。この場合の読み方は、各ハーネスのファイルを読むツールの扱い（Antigravity はページ送り）に任せる。読めなければ、`/fixpr` は §4 のとおり安全側に止まる。要件定義書 §2.3「大きな失敗の出力をすべて残すこと」の範囲として受け入れ、全出力をファイルに残す方法は、足りないと分かったときに別の issue で扱う。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

- **`TestFinishBuildCheckFailureOutput`（変更）:** 偽の runner に、16,384 バイトより長い標準出力と、短い標準エラー出力を返させる。`output` の区切りのブロックの中身の長さが 16,384 バイトであることを、定数ではなくテストの中に書いた値と比べる。中身が標準エラー出力で終わることも確かめる。
- **16,384 バイト以下の事例（追加）:** 連結が 16,384 バイト以下のとき、区切りのブロックの中身が標準出力と標準エラー出力の連結の全体と一致することを確かめる。同じテストの表の 1 行にするか、別のテストにするかは計画で決める。
- **`TestPreCommitGoTestMatchesMakeTest`（変更）:** 期待値から `-v` を外す。確かめる項目は今のまま。
- **変えずに通る既存のテスト:** `TestMakeDocGuardTargets`、`wantGoTestFlags` を使う検査、`TestMakeDocGuardOutput`、`TestFinishBuildCheckRunnerFailure`（`internal/fixprguard/worktree_flow_test.go:374`）、`cmd/fixprguard/main_test.go` の `build_output` の事例（`:1446`）。

どのテストも、`CLAUDE.md` の「Testing Strategy」に従い、対応する実装を壊して失敗することを確かめる。壊し方は計画に並べない。

**1 つのコミットで変えるもの:** pre-commit の `go-test` フックは、コミットのたびに `internal/devguard` のテストを走らせる。そのため、`Makefile`・`.pre-commit-config.yaml`・`internal/devguard/makefile_test.go` の 3 つは、同じコミットで変える。分けると、間のコミットで `TestPreCommitGoTestMatchesMakeTest` が失敗し、コミットできない。

### 7.2. 結合テスト

恒久の結合テストは足さない。実際の `make test` を走らせる確かめは、§7.3 の一時スクリプトで行う。

### 7.3. 一時スクリプト（`_checks/`）

[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」に従う。必須の 4 つの性質（目的のものを検出する、正常なときに検出しない、フェイルクローズする、呼び出し元を汚さない）を持ち、それを超える防御は求めない。想定運用環境は既定（手元の作業ツリー）とし、言語は計画で決める。テストはコミットしない。

**AC-10 の確かめ:**

- **何をするか:** テストを持つ最初のパッケージ（`go list -tags test ./...` の順でテストのファイルを持つ最初のもの）に、`t.Error` を 1 回呼ぶだけのテストのファイルを一時的に置く。`make test` を走らせ、標準出力と標準エラー出力をこの順に連結した出力の末尾 16,384 バイトに、そのテストの `--- FAIL: <テスト名>` の行と、そのパッケージの `FAIL` の行（`FAIL`、タブ、インポートパス）の両方があるかを確かめる。
- **フェイルクローズ:** パッケージを選べないとき、置くファイルの名前のファイルがすでにあるとき、`make test` が成功したとき（失敗が起きていない）、どちらかの行がないときは、通ったと報告しない。
- **呼び出し元を汚さない:** 置いたファイルは、スクリプトがどう終わっても消す。ほかのファイルは変えない。`make test` が作るビルドキャッシュとテスト結果キャッシュは、作業ツリーの外にあり、ふだんの `make test` も作るものなので、汚すものに数えない。

**AC-06 の確かめ:** 変更の前（マージの基点）と後（PR の head）のそれぞれで、`make test` を走らせて通し、同じシェルから同じ `PATH` で 1 つ目の `go test` をもう一度走らせて、結果が `(cached)` にならないパッケージの集合を取り出す。後の集合が前の集合と同じか、その一部であることと、前の 2 回目でテストを持つパッケージの少なくとも 1 つが `(cached)` であることを確かめる。マージの基点の状態をどう用意するか（呼び出し元を汚さない方法を含む）は、計画で決める。

### 7.4. そのほかの確かめ

`diff`・`static`・`manual` の確かめ（AC-04・AC-05 の差分、AC-09・AC-11・AC-12・AC-13 など）の形と、記録した差分の読み取りにするかスクリプトにするかは、計画で決める。AC-11 の値の照合は、§1.4 のとおり文書のテストにせず、PR のレビューで読む。

### 7.5. セキュリティのテスト

出力を区切りのブロックで返すことは、既存の `TestFinishBuildCheckFailureOutput` の区切りの確かめ（`internal/fixprguard/worktree_flow_test.go:559-561`）と、`fence.go` の既存のテストが確かめ続ける。新しいセキュリティのテストは足さない。

## 8. 実装の優先順位 (Implementation Priorities)

1 つの実装 PR を想定する。PR の境界とフェーズの分け方は計画で決める。依存の順は次のとおりである。

1. **フラグ:** `Makefile`・`.pre-commit-config.yaml`・`internal/devguard/makefile_test.go` を 1 つのコミットで変える（§7.1）。`CLAUDE.md` の 3 か所と ADR-0038 の食い違いの項の削除は、同じ PR に入れる。
2. **上限:** `maxBuildOutputTail` と `TestFinishBuildCheckFailureOutput` を変え、16,384 バイト以下の事例を足す。ガイドの 8 章の行を直す。
3. **一時スクリプト:** AC-06 と AC-10 の一時スクリプトを書き、壊し確認をして、計画のとおりに走らせて記録する。AC-10 は 1 と 2 の後に走らせる。AC-06 は 1 の後の head と、マージの基点で走らせる。

実装 PR のマージの後、利用者は最新の `main` から `make install-fixprguard` で入れ直す。プロトコル番号は上げないので、入れ直すまでは古いバイナリが 8 KiB の末尾を返す（要件定義書 §4.4）。変更の後の最初の `make test` と pre-commit の `go-test` フックは、`-v` 付きのテスト結果キャッシュを使えないので、1 回だけ全パッケージを走らせ直す（要件定義書 §4.1）。

## 9. 将来の拡張性 (Future Extensibility)

- **全出力の保存:** 失敗したパッケージ自身の出力が大きいときや、2 つ以上のパッケージが失敗したときに末尾から押し出される手がかりは、全出力を本人だけが読めるファイル（`internal/privatefile`）に残し、`finish` がそのパスを返す方法で扱える（issue #1356 の補足案）。`finish` の出力にメンバを足すので契約が変わり、プロトコル番号を上げる必要がある。足りないと分かったときに別の issue で扱う。
- **上限の値:** 末尾の上限をさらに上げると、§6.2 の各ハーネスの読み取りの上限に近づく。上げるときは、同じ方法でハーネスごとに届くかを確かめ直す。
