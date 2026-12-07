# アーキテクチャ設計書：fixprguard finish の build-checks-failed の出力に失敗箇所を残す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-07 |
| Review date | 2026-12-07 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下、要件定義書）の F-001〜F-003 を実現する設計を定める。本書が挙げるコードの行番号は、`origin/main` の `56bac614` で読んだものである。

変更は 2 つの部分からなる。

- **テストの実行経路のフラグ（F-001）:** `make test` の 1 つ目の `go test` と、それと同じフラグで走らせる 4 つの実行経路から `-v` を外し、`-tags test -race` にそろえる。
- **`finish` が返す末尾の上限（F-002）:** `fixprguard` の定数 `maxBuildOutputTail` を 8 KiB から 16 KiB にする。

`-v` がなければ、`go test` は通ったパッケージについて `ok` の要約の行を 1 行だけ出す。そのため、失敗したパッケージより後ろの出力は 1 パッケージ 1 行になり、`finish` が切り出す末尾に、失敗したテストとパッケージの行が残る。`finish` は出力の中身を読まず、切り出す量だけが変わる。

### 1.1. 設計原則

- **出力の中身で振る舞いを選ばない:** `finish` は、make のターゲットの出力を解析しない。失敗箇所を末尾に残す役目は、`go test` の出力の形（`-v` なしで 1 パッケージ 1 行）に任せる。`CLAUDE.md` の「Declare, don't infer」に新しい例外を足さない（要件定義書「issue #1356 で決めたこと」）。
- **契約を変えない:** `finish` の出力の形（`stop`・`stage`・区切りのブロックの `output`）、番兵、終了コード、プロトコル番号を変えない。`/fixpr` と `/runpr` の手順書（`.claude/commands/fixpr.md`・`runpr.md`）も変えない（AC-08・AC-09）。
- **フラグの一致を保つ:** フラグをそろえている 5 つの実行経路から `-v` を一度に外す。一致は、既存のガードのテストが引き続き確かめる（AC-03・AC-05）。
- **1 回だけの確かめは一時スクリプトにする:** 実際の `make test` の出力に頼る確かめ（AC-06・AC-10）は、恒久のテストにせず、タスクの `_checks/` の一時スクリプトで、実装の PR で 1 回行う（[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」）。

### 1.2. 概念モデル

矢印 A → B は「A が B の入力になる」ことを表す。緑のノードが、このタスクで変える箇所である（変更の後の値は §3.1・§3.2 にある）。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    FLAGS[("go test のフラグ")]
    GOTEST["go test ./..."]
    OUT[("make の標準出力と<br>標準エラー出力")]
    TAIL["runMake の末尾の切り出し"]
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

次の図は、パッケージの並びで前の方にあるパッケージが 1 つ失敗したときの、連結した出力（標準出力に標準エラー出力を続けたもの）の並び（上から下）を、変更の前後で比べたものである。矢印は出力の並びの順を表す。この図に限り、色は変更の有無ではなく、末尾に残るかどうかを表す。赤のノードが末尾から押し出される部分、緑のノードが末尾に残る部分である。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    subgraph Before["変更の前 (-v あり、末尾 8 KiB)"]
        B1[("失敗したパッケージの出力<br>(--- FAIL の行と FAIL の行)")]
        B2[("後ろのパッケージの<br>通ったテストのログ")]
        B3[("標準エラー出力<br>(make のエラーの行)")]
        B1 --> B2 --> B3
        class B1 problem
        class B2,B3 data
    end

    subgraph After["変更の後 (-v なし、末尾 16 KiB)"]
        A1[("失敗したパッケージの出力<br>(--- FAIL の行と FAIL の行)")]
        A2[("後ろのパッケージの ok の行")]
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

変更の後、後ろのパッケージの行は、全パッケージ分でも約 4,950 バイトである（`56bac614` で数えると 82 行で 4,949 バイト。要件定義書 §1 の計測は、それより前のコミットで 80 行、4,850 バイトだった）。16 KiB の末尾のうち、11 KiB 以上を失敗したパッケージ自身の出力に使える。末尾に残らない場合（パッケージ自身の出力が大きい失敗、2 つ以上のパッケージの失敗、30 分の制限時間による停止）は、要件定義書 F-002「末尾に残らない場合」のとおり受け入れる。

### 1.4. 設計の際に決めたこと（2026-12-07）

- **AC-10 の確かめ方（[design_handoff.md](design_handoff.md) H-01）:** タスクの `_checks/` の一時スクリプトで確かめ、確かめのラベルは `test` とする。人が推奨案を選んだ。理由: 実際の `make test` の出力の形に依存する確かめを恒久のテストにすると、`make test` の中で `make test` を走らせることになる。また、手で走らせて記録するだけでは、AC-10 に使える確かめのラベル（`test`・`static`・`diff`・`manual`）のどれにも当たらない。`manual` は文の内容だけを定める AC に使うラベルである。スクリプトの性質は §7.3 に定める。ADR: なし（このタスクの確かめ方の選択で、ほかのタスクを縛らない）。
- **上限の値の確かめ方（H-02）:** 既存の `TestFinishBuildCheckFailureOutput` を、16,384 バイトより長い出力を偽の runner に返させ、`output` の中身を、テストの中に書いた値（16,384）で求めた連結の末尾と比べる形に改める。あわせて、連結が 16,384 バイト以下のときに全体を返す事例を足す。人が推奨案を選んだ。理由: テストが長さを定数で参照する今の形では、定数の値を変えても通り、上限が 16 KiB であることを確かめられない。定数の値だけを確かめる `static` の確かめでは、末尾を切り出すことまでは確かめられない。また、16,384 バイト以下の事例を確かめるテストは、今はない（`internal/fixprguard/worktree_flow_test.go:547-568` は長い出力の事例だけを持つ）。ADR: なし（テストの作りの選択である）。
- **ガイドの値を照合しないこと（H-03）:** [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の上限の値を実装と照合する文書のテストは足さず、PR のレビューで読む（`manual`）。人が推奨案を選んだ。理由は次のとおりである。
  - `CLAUDE.md` の「Testing Strategy」は、文書に書いた値を変えるときは対応するテストが必要だとする一方で、誤りが起きにくい、害が小さい、または維持の費用が見合わない文書の確かめは足さないとも定めている（[ADR-0016](../../dev/adr/0016-document-test-policy.md)）。この値には後者が当たると判断した。
  - この値はめったに変わらず、ずれたときの害は、ガイドの数字が古くなることにとどまる。`/fixpr` も文書のガードも、この値を読まない（要件定義書「プロトコル番号」）。

  ADR: なし（ADR-0016 の既存の規則を当てはめる判断である）。
- **各ハーネスで `finish` の出力がまるごと届くこと（H-04）:** 16 KiB の `output` を持つ JSON を 3 つのハーネスのファイルを読むツールで読ませ、末尾まで届くことを確かめた。人が推奨案を選んだ。推奨案は、まだ確かめていなかった OpenCode と Antigravity を人が実機で確かめることである。Claude Code は、本書を書いたセッションが先に確かめていた。結果と、確かめていない読み方は §6.2 に記録する。Gemini のレビューが Antigravity のシェルでの切り捨てを報告した後も、§6.2 の判断（`fixpr.md` の読み方を変えない）を保つことを人が選んだ（2026-12-07）。`fixpr.md` は変えない（AC-09）。ADR: なし（確かめた結果の記録で、決定を変えない）。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

矢印 A → B は「A が B を走らせる」ことを、点線の矢印 A -.-> B は「A が B の値を読む」ことを表す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    MK[("Makefile")]
    PC[(".pre-commit-config.yaml")]
    GUARD["internal/devguard<br>フラグの一致のガード"]
    FIXPR["/fixpr Phase 4"]
    FINISH["fixprguard finish<br>(runMake)"]
    MAKE["make fmt・test・lint"]
    COMMIT["git commit<br>(pre-commit のフック)"]
    GOTEST["go test"]

    FIXPR --> FINISH
    FINISH --> MAKE
    FINISH --> COMMIT
    MAKE --> GOTEST
    COMMIT --> GOTEST
    MAKE -.-> MK
    COMMIT -.-> PC
    GUARD -.-> MK
    GUARD -.-> PC

    class FIXPR,MAKE,COMMIT,GOTEST process
    class FINISH,GUARD,MK,PC enhanced

    subgraph Legend["Legend"]
        L1[("このタスクで変える設定のファイル")]
        L2["このタスクで変える構成要素"]
        L3["変えない構成要素"]
    end
    class L1,L2 enhanced
    class L3 process
```

`go test` のフラグは、`make` が `Makefile` から、pre-commit のフックが `.pre-commit-config.yaml` から読む（§3.2）。`finish` がエージェントに出力の末尾を返すのは、`MAKE` の経路（`runMake`）だけである。`COMMIT` の経路でフックの `go test` が失敗すると、`finish` は git の失敗（`git-failed`）として止まり、`output` を持たない（`internal/fixprguard/worktree.go:329-330`、`internal/fixprguard/gitstate.go:310-348`）。この振る舞いは変えない（§4）。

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
    F->>F: stdout を読み (読み方は §6.2)、output をデータとして報告する
```

## 3. コンポーネント設計 (Component Design)

### 3.1. データ構造

型は変えない。`finish` が失敗を返す既存の型は次のとおりである（`internal/fixprguard/worktree.go:206-209`）。

```go
type BuildCheckError struct {
	Stage  string
	Output Block
}
```

変えるのは、末尾の上限の定数の値だけである（`internal/fixprguard/worktree.go:31-33`）。

```go
const (
	// maxBuildOutputTail is how much of a failed target's output finish
	// returns.
	maxBuildOutputTail = 16 << 10 // was 8 << 10
)
```

### 3.2. フラグの変更

| 実行経路 | 場所 | 変更の前のフラグ | 変更の後のフラグ |
|---|---|---|---|
| `make test` の 1 つ目の `go test` | `Makefile:95-96` | `-tags test -race -v ./...` | `-tags test -race ./...` |
| `make test-product` | `Makefile:130-132` | `-tags test -race -v` | `-tags test -race` |
| `make test-dev` | `Makefile:134-135` | `-tags test -race -v` | `-tags test -race` |
| `make doc-guard` | `Makefile:187-194` | `-tags test -race -v` | `-tags test -race` |
| pre-commit の `go-test` フック | `.pre-commit-config.yaml:10-15` | `entry` が `tools/without-git-exec-path.sh go test -tags test -race -v ./...` | `tools/without-git-exec-path.sh go test -tags test -race ./...` |

変えないターゲットは次のとおりである。

- `make test-parse-norace`（`Makefile:157-158`）と `make readme-sync-check`（`Makefile:166-169`）は、`-v` を残す（要件定義書「要件定義の際に決めたこと（2026-12-07）」）。
- CI のターゲット（`make test-product-ci`・`make test-dev-ci`・`make doc-guard-ci`・`make test-ci`）は、すでに `-v` なしなので変えない。
- 結合テストのターゲット（`Makefile:346`・`:366`・`:390`・`:412`・`:431`）は、要件の範囲外なので変えない。

**`make doc-guard` の出力:** `doc-guard` のレシピは、成功したときに出力から `^ok` で始まる行だけを出し、失敗したときに全体を出す（`Makefile:187-194`）。今は、この絞り込みが `-v` の出す `=== RUN`・`--- PASS` の行を除いている。`-v` を外した後も、絞り込みは残す。`-v` がなければ、成功したときの出力はほぼ `ok` の行だけになり、絞り込みは結果を変えないからである。また、AC-04 は `Makefile` の差分を `-v` の削除とコメントの直しに限っている。`TestMakeDocGuardOutput`（`internal/devguard/makefile_test.go:130`）の偽の `go` は `-v` の形の行も出すが、レシピの絞り込みを確かめるための入力なので変えない。

**コメント:** `Makefile` と `.pre-commit-config.yaml` のコメントは、`-v` の文字を含まない（`56bac614`）。`doc-guard` のコメント（`Makefile:171-181`）は成功したときに結果の行だけを出すと述べており、`-v` を外した後も正しい。そのため、直すコメントは見込まない。実装でずれたコメントが見つかったら、AC-04 の範囲で直す。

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
| `docs/dev/adr/0038-deadcode-and-race-free-timing.md` | 変更 | 「決定 1」の食い違いの項（`:47`）を削る。そのほかの AC-13 の項目は要件定義書の PR が書いた | AC-13 |
| `docs/tasks/0155_build_check_failure_log/_checks/` の下 | 新規（一時スクリプト） | AC-06 と AC-10 を確かめる一時スクリプト。ファイルの名前と数は計画で決める（§7.3） | AC-06・AC-10 |

変えないファイルは次のとおりである。

- **`internal/devguard/product_dev_targets_test.go` と `TestMakeDocGuardTargets`（`internal/devguard/makefile_test.go:86`）:** `make test` のフラグを実行のたびに読んで比べるので、変えずに通る（AC-05）。
- **`cmd/fixprguard/main.go`:** `stopOutput`（`:377-390`）と `encode`（`:392-401`）は、`BuildCheckError` の中身を JSON に移すだけで、上限を持たない。
- **`.claude/commands/fixpr.md`・`runpr.md`:** 差分を持たない（AC-09）。

**古い値を持つ既存のテスト:** 古いフラグを文字列で持つテストは `TestPreCommitGoTestMatchesMakeTest` だけである（`internal/devguard/makefile_test.go:40`）。上限の値は、`TestFinishBuildCheckFailureOutput` が定数で参照している（`internal/fixprguard/worktree_flow_test.go:551`・`:564`）。上の表のとおり、どちらも直す。

### 3.4. 既存の方針との関係

フラグの統一の方針は [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) にあり、要件定義書の PR がこれを「`-v` を付けない」決定（決定 1）に更新済みである。本書はこの決定に従うだけで、新しい例外を作らない。ADR-0038 の決定 1 の食い違いの項は、実装の PR が削る（[adr.md](../../dev/conventions/adr.md) の「Discrepancy statements」）。

## 4. エラーハンドリング設計 (Error Handling Design)

新しいエラーの型も番兵も足さない。失敗は今と同じ番兵 `ErrBuildChecksFailed`（`internal/fixprguard/errors.go:56`）と型 `BuildCheckError` で表す（AC-08）。

| 状況 | `finish` の標準出力の JSON | 変更 |
|---|---|---|
| make のターゲットが失敗した | `stop` が `build-checks-failed`、`stage` と `output`（連結の末尾 16,384 バイトを区切りのブロックにしたもの） | 末尾の量だけが変わる |
| make を起動できなかった | `stop` が `build-checks-failed`、`stage` と `output` なし | なし |
| 標準出力か標準エラー出力が 64 MiB を超えた | 同上 | なし |
| 区切りのブロックを作れなかった | 同上 | なし |
| `finish` の `git commit` で、pre-commit のフックの `go test` が失敗した | git の失敗（`git-failed`）。`output` なし（§2.1） | なし |

最後の行の失敗は起きにくい。`finish` は直前に同じフラグで `make test` を通しており、フックはそのキャッシュを使うためである。

**`/fixpr` が JSON を読めないとき:** 届いた JSON が途中で切れているなど、`stdout` を JSON として読めないとき、`/fixpr` は `build-checks-failed` ではなく「`finish` interrupted or unreadable」として止まる（`.claude/commands/fixpr.md:1076-1080`）。失敗を通ったと読み違えないのは、`finish` の終了コードが `1` だからである。JSON を読めるかどうかは、どちらの停止として報告するかを決めるだけである。実行ごとのディレクトリは消されず、止まったときの報告がその場所を示す（`.claude/commands/_lib/harness.md`「The `long-run` contract」の規則 1）。そのため、エージェントが読めなかった JSON も、人がそこで読める。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. `docs/dev/security.md` の適用

N/A。本タスクは、開発ツールのフラグと `fixprguard` の 1 つの定数の変更である。`yt-dlp` の起動、API キーの扱い、字幕のキャッシュの読み書き、LLM API との通信、プロンプトや記事への信頼できないテキストの埋め込みのいずれにも当たらない（要件定義書 §4.2）。

### 5.2. 開発ツールの信頼の境界

[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界のうち変わるのは、`finish` がエージェントに返す信頼できないテキストの量の上限が 8 KiB から 16 KiB に増えることだけである。守りの仕組みは変えない。

矢印 A → B は「A の出力が B に渡る」ことを表す。色の意味は §1.2・§2.1 と同じで、緑のノードがこのタスクで変える箇所である。赤のノードは信頼できない入力の出どころ、橙のノードは変えない守りである。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    CODE["/fixpr の修正が<br>変えたかもしれないコード"]
    OUT[("make の出力<br>(任意のバイト列)")]
    TAIL["runMake の末尾の切り出し"]
    FENCE["Fence"]
    JSON[("1 行の JSON の output")]
    R6["/fixpr の規則 R6"]

    CODE --> OUT
    OUT --> TAIL
    TAIL --> FENCE
    FENCE --> JSON
    JSON --> R6

    class CODE problem
    class OUT,JSON data
    class TAIL enhanced
    class FENCE,R6 process

    subgraph Legend["Legend"]
        L1["信頼できない入力の出どころ"]
        L2[("データ")]
        L3["このタスクで変える箇所"]
        L4["変えない守り"]
    end
    class L1 problem
    class L2 data
    class L3 enhanced
    class L4 process
```

変えない守りは次のとおりである。

- **区切りのブロック:** 出力を、実行ごとの乱数を含む行で囲んで返す（`internal/fixprguard/fence.go:33-58`）。出力に含まれない nonce を選べなければ、`output` を返さない（AC-08）。
- **中身で振る舞いを選ばない:** `finish` は出力を解析しない（§1.1）。
- **データとして読む規則:** `/fixpr` は `output` をデータとして読む（`.claude/commands/fixpr.md` の規則 R6。AC-09）。

**残余リスク:** 区切りのブロックの中の出力は、エージェントへの指示に見える文を含みうる。量が増えれば、その余地も増える。これは区切りのブロックと規則 R6 で扱う既存のリスクであり、本タスクは守りの仕組みを変えない（要件定義書 §4.2）。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 末尾の切り出し

`runMake`（`internal/fixprguard/worktree.go:385-402`）は、失敗した make のターゲットの標準出力と標準エラー出力をこの順に連結し、末尾 `maxBuildOutputTail` バイトを `Fence` で囲む。切り出しはバイトの位置で行うので、先頭が UTF-8 の文字の途中から始まりうる。JSON に書くとき、`encoding/json` は UTF-8 として不正なバイトを U+FFFD に置き換える（要件定義書 §3.2）。この流れは変わらず、変わるのは定数の値だけである。

### 6.2. エージェントへの届き方（H-04 の確かめ）

`finish` は結果を 1 行の JSON で標準出力に書き、`/fixpr` は `long-run` の実行ごとのディレクトリにある `stdout` を読む（`.claude/commands/_lib/harness.md`「The `long-run` contract」、`.claude/commands/fixpr.md:1035`）。ファイルを読むことは、ハーネスの操作の一覧では `file-io` に当たり（`.claude/commands/_lib/harness.md` の操作の表の 2）、各アダプタがそれぞれのファイルを読むツールに割り当てる（Antigravity では `read_file`。`.claude/commands/_lib/harness-antigravity.md:26-28`）。ただし、`fixpr.md` は `stdout` を `file-io` で読むとは名指していないので、エージェントがシェルのコマンド（`cat` など）で読むこともありうる。

**確かめた方法（2026-12-07）:** `finish` の出力に似せた 1 行の JSON を作った。この JSON の `output` には、`--- FAIL:` の行と `FAIL` の行の後に `ok` の行が並ぶ 16,384 バイトの出力を、`BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだものを入れた。JSON の 1 行は 17,302 文字だった（区切りの行と JSON のメンバの名前を除くと、JSON のエスケープによる増加は、ふつうの `go test` の出力に対して約 5% だった）。各ハーネスで、シェルを使わずにファイルを読むツールだけで読ませ、行の終わり（`END-UNTRUSTED-<nonce>\n"}`）まで、途中を欠かさずに届くかを見た。

| ハーネス（版） | 読んだツール | 結果 | 確かめた者 |
|---|---|---|---|
| Claude Code（2.1.337） | Read | 行の終わりまで届いた。`ok` の行は `pkg00` から `pkg280` まで欠けずに並んでいた。切り詰めの印なし | 本書を書いたセッション（JSON を作ったのも同じセッションである） |
| OpenCode（v2.4.3） | `read` | 行の終わりまで届いた。`ok` の行は `pkg00` から `pkg280` まで約 281 行と報告した。切り詰めの印なし | 人 |
| Antigravity（`agy` 1.5.25） | `read_file` | 行の終わりまで届いた（`Showing lines 1-1 of 1`、17,302 文字と報告した）。切り詰めの印なし | 人 |

したがって、ふつうの `go test` の出力を持つ JSON は、ファイルを読むツールで読む限り、3 つのハーネスのどれでもまるごと会話に入る。`fixpr.md` の読み方を変える必要はない（AC-09）。

**シェルで読む場合:** Claude Code は、シェルのコマンドの出力が約 30,000 文字を超えると、先頭の約 2 KB だけを会話に入れる（要件定義書 §1）。17,302 文字の JSON はこの上限より小さい。Antigravity の `run_command` は、約 10 KiB を超える出力の中央を切り捨て、先頭と末尾を約 5 KiB ずつ残す。これは Gemini のレビューが実機で確かめて報告したもので、本書を書いたセッションは確かめていない。報告では、16 KiB の `output` を持つ JSON（16,856 バイト）を読ませると、`--- FAIL:` の行と `FAIL` の行が、切り捨てられた中央に入った。8 KiB の `output` を持つ JSON（約 8.8 KB）は切り捨てられない。そのため、この読み方で手がかりを失うことは、上限を上げることで新しく起きる。OpenCode のシェルの出力の上限は確かめていない。

**確かめていない場合（受け入れるリスク）:** 次の場合は、エージェントに `output` の末尾が届かないことがありうる。
- **エスケープで長くなる出力:** 制御文字が多い出力は、JSON のエスケープで長くなる（各バイトが `\u0001` などの 6 文字になる）。16,384 バイトがすべて制御文字なら約 98,000 文字になる。`%q` で書いた表駆動テストの差分のように `\` と `"` が多い出力も、1 文字が 2 文字になる。ファイルを読むツールの上限で分かっているのは、次の 2 つである。Antigravity の `read_file` は、1 回に 800 行か 46,080 バイトまでを返し、超える分は `ByteOffset` でページ送りして読める（`.claude/commands/_lib/harness-antigravity.md:26-28`）。OpenCode（v2.4.3）の `read` は、インストール済みのバイナリの中身を読むと、1 回に 51,200 バイトまでを返し、上限を超える長さの 1 行は先頭の 2,000 文字だけを返す。位置は行で指定するので、その 1 行の続きは読めない（走らせて確かめてはいない）。Claude Code の Read が長い 1 行をどこまで返すかは、確かめていない。不正な UTF-8 のバイトは、置換文字（U+FFFD、3 バイト）になるので、16,384 バイトがすべて不正なバイトなら約 49,000 バイトになる。今の 8 KiB では、制御文字だけの出力でも約 49,000 バイトで、OpenCode の 51,200 バイトに届かない。OpenCode の上限を超えて続きを読めなくなることは、上限を上げることで新しく起きる。Antigravity の 46,080 バイトは今の 8 KiB でも超えうるが、`ByteOffset` で続きを読める。
- **シェルで読み、出力が上限を超える場合:** 上の「シェルで読む場合」の段落のとおりである。

本書は、これらの場合のために `fixpr.md` の読み方を変えないと判断する（H-04 の候補の「読み方を変える必要があるかを判断し」に当たる判断である）。理由は次の 2 つである。
- ふつうの `go test` の出力を持つ JSON は、3 つのハーネスのどれでもファイルを読むツールで届くことを確かめた。ファイルを読むのは `file-io` であり、シェルで読むのは手順の想定から外れた読み方である。
- 届かない場合も、`/fixpr` が失敗を通ったと読み違えることはなく、安全側に止まる。止まったときの報告が示す実行ごとのディレクトリで、人が出力を読める（§4）。

人は 2026-12-07 に、Gemini のレビューが報告した Antigravity のシェルでの切り捨てを踏まえても、この判断を保つことを選んだ。全出力をファイルに残す方法は、足りないと分かったときに別の issue で扱う。

**実際の経路の確かめ:** 本書の確かめは、作った JSON を使った。実際の `finish` が実際の `make test` の失敗で返す JSON を、エージェントが読む経路は、マージの前には確かめない。理由は次のとおりである。インストール済みのツールは `main` から作られ、末尾の上限が 8 KiB である。ブランチのツールは、開発のための例外（`docs/dev/conventions/dev_tools.md`「Development exception」）でビルドして走らせられる。しかし、`finish` は `begin` が作る基準値を必要とし、`begin` は PR を GitHub から読む（`docs/dev/guides/fixprguard_guide.md:142`）。ネットワークを使う操作には人の承認が必要なので（`CLAUDE.md` の「Tool Execution Safety」）、本書はこの経路の確かめを求めない。そのため、AC-10 の一時スクリプトは `finish` を呼ばず、`finish` と同じ方法で末尾を取り出す（§7.3）。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

- **`TestFinishBuildCheckFailureOutput`（変更）:** 偽の runner に、連結が 16,384 バイトより長くなる標準出力と標準エラー出力を返させる。`output` の区切りのブロックの中身が、連結の末尾 16,384 バイトとバイト単位で一致することを、定数ではなくテストの中に書いた値（16,384）で確かめる。標準出力は一様な文字にせず、切り出す位置の前と後で違う内容にする。一様な文字では、先頭から切り出す誤った実装でも、長さと末尾が合ってしまうからである。標準出力だけでは 16,384 バイト以下で、連結が 16,384 バイトを超える事例も含め、切り出しが標準出力だけでなく連結に対して行われることを確かめる。
- **16,384 バイト以下の事例（追加）:** 連結がちょうど 16,384 バイトのときを含め、16,384 バイト以下のとき、区切りのブロックの中身が標準出力と標準エラー出力の連結の全体と一致することを確かめる。`Fence` は、データが改行で終わらないときに改行を足す（`internal/fixprguard/fence.go:49-51`）。そのため、入力は改行で終わらない値にして、中身を一意に取り出せるようにする。同じテストの表の 1 行にするか、別のテストにするかは計画で決める。
- **`TestPreCommitGoTestMatchesMakeTest`（変更）:** 期待値から `-v` を外す。確かめる項目は今のまま。
- **変えずに通る既存のテスト:** `TestMakeDocGuardTargets`、`wantGoTestFlags` を使う検査、`TestMakeDocGuardOutput`、`TestFinishBuildCheckRunnerFailure`（`internal/fixprguard/worktree_flow_test.go:374`）、`cmd/fixprguard/main_test.go` の `build_output` の事例（`:1446`）、`TestMakeTestRunsParseNorace`（`internal/transcript/makefile_test.go:106`）。

どのテストも、`CLAUDE.md` の「Testing Strategy」に従い、対応する実装を壊して失敗することを確かめる（壊し確認）。壊し方は計画に並べない。

**1 つのコミットで変えるもの:** `Makefile`・`.pre-commit-config.yaml`・`internal/devguard/makefile_test.go` の 3 つは、同じコミットで変える。分けると、途中のコミットで `TestPreCommitGoTestMatchesMakeTest` が失敗し、`make test` が通らない。ただし pre-commit の `go-test` フックは Go のファイルを変えるコミットだけで走る（`.pre-commit-config.yaml:14` の `types: [go]`）ので、分けた場合にフックが止めるのは、`makefile_test.go` を含むコミットだけである。また、pre-commit は、`.pre-commit-config.yaml` の変更がステージされていない間、どのコミットも拒む（pre-commit 4.3.0 の `commands/run.py:352-354`）。

### 7.2. 結合テスト

恒久の結合テストは足さない。実際の `make test` を走らせる確かめは、§7.3 の一時スクリプトで行う。

### 7.3. 一時スクリプト（`_checks/`）

[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」に従う。必須の 4 つの性質（目的のものを検出する、正常なときに検出しない、フェイルクローズする、呼び出し元を汚さない）を持ち、それを超える防御は求めない。想定運用環境は既定（手元の作業ツリー）とし、言語は計画で決める。一時スクリプトのテストはコミットしない。

**AC-10 の確かめ:**

- **何をするか:** テストを持つ最初のパッケージ（`go list -tags test ./...` の順でテストのファイルを持つ最初のもの）に、`t.Error` を 1 回呼ぶだけのテストのファイルを一時的に置く。`make test` を走らせ、標準出力と標準エラー出力をこの順に連結する。その末尾 16,384 バイトに、そのテストの `--- FAIL: <テスト名>` の行と、そのパッケージの `FAIL` の行（`FAIL`、タブ、インポートパス）の両方があるかを確かめる。
- **フェイルクローズ:** パッケージを選べないとき、置こうとする名前のファイルがすでにあるとき、`make test` が成功したとき（失敗が起きていない）、上の 2 つの行のどちらかがないときは、通ったと報告しない。次のとき（ほかのテストがすべて走って通るという AC-10 の前提が崩れたとき）も、通ったと報告しない。連結した出力の全体に、置いたテスト以外の `--- FAIL:` の行か、そのパッケージ以外の `FAIL` の行があるとき。ほかの各パッケージの結果の行（`ok` か `?`）が、出力の全体にないとき。
- **呼び出し元を汚さない:** 置いたファイルは、スクリプトがどう終わっても消す。ほかのファイルは変えない。`make test` が作るビルドキャッシュとテスト結果キャッシュは、作業ツリーの外にあり、ふだんの `make test` も作るものなので、汚すものに数えない。

**AC-06 の確かめ:**

- **何をするか:** 変更の前（マージの基点）と後（PR の head）のそれぞれで、次の手順を行う。まず `make test` を走らせ、通ることを確かめる。次に、同じシェルから同じ `PATH` で 1 つ目の `go test` をもう一度走らせ、結果が `(cached)` にならないパッケージの集合を取り出す。もう一度走らせるコマンドは、確かめる側の作業ツリーの `make -n test` から読む（変更の前では `-v` 付き、後では `-v` なしになる。フラグを決め打ちにすると、変更の前の集合を違うフラグで測ることになる）。確かめるのは次の 2 点である。(1) 変更の後の集合が、変更の前の集合と同じか、その一部であること。(2) 変更の前の 2 回目の実行で、テストを持つパッケージの少なくとも 1 つが `(cached)` であること。
- **フェイルクローズ:** 変更の前の出力は `-v` 付きなので、テストのログが結果の行と混ざる。結果の行は、`go list -tags test ./...` が挙げるパッケージごとに、ちょうど 1 行ずつ取り出す。結果の行に数えるのは、行頭の `ok` と `?` の行だけで、`FAIL` の行とテストのログの行は数えない。次のときは、通ったと報告しない。ちょうど 1 行にならないパッケージがあるとき。`go list` がパッケージを 1 つも挙げないとき。2 回目の `go test` が、変更の前と後のどちらかで終了コード 0 で終わらないとき。
- **失敗したとき:** [requirements_process.md](../../dev/conventions/requirements_process.md)「A run that fails」に従う。原因を調べて実装か前提を直し、その内容をコミットしてから走らせ直す。内容を変えずに走らせ直し、通った実行だけを採ることはしない。
- **計画で決めること:** マージの基点の状態をどう用意するか（呼び出し元を汚さない方法を含む）。

### 7.4. そのほかの確かめ

- **AC-01・AC-03:** フラグは `TestPreCommitGoTestMatchesMakeTest`・`TestMakeDocGuardTargets`・`wantGoTestFlags` を使う検査が確かめる。`make test` が続けて `make test-parse-norace` を走らせることは、既存の `TestMakeTestRunsParseNorace`（`internal/transcript/makefile_test.go:106`）が確かめる。`Makefile` の差分（AC-04）でも、変わらないことを確かめる。
- **AC-08:** 区切りのブロックの `output` を持つ場合は `TestFinishBuildCheckFailureOutput` と `cmd/fixprguard/main_test.go` の `build_output` の事例が確かめる。make を起動できなかった場合と 64 MiB を超えた場合は、どちらも `cmdrunner.ExitError` でない失敗として `TestFinishBuildCheckRunnerFailure` の経路を通る（`internal/fixprguard/worktree.go:392-395`）。区切りのブロックを作れなかった場合は、`Fence` 単体の失敗を `internal/fixprguard/fence_test.go` が確かめるだけで、`finish` からこの分岐（`internal/fixprguard/worktree.go:397-400`）を通すテストはない。いずれもこのタスクで変えない振る舞いである。この分岐のテストを足すかどうかは、計画で決める。
- **そのほか:** `diff`・`static`・`manual` の確かめ（AC-04・AC-05 の差分、AC-09・AC-11・AC-12・AC-13 など）をどんな形にするか（記録した差分の読み取りにするか、スクリプトにするか）は、計画で決める。AC-11 の値の照合は、§1.4 のとおり文書のテストにせず、PR のレビューで読む。

### 7.5. セキュリティのテスト

出力を区切りのブロックで返すことは、既存の `TestFinishBuildCheckFailureOutput` の区切りの確かめ（`internal/fixprguard/worktree_flow_test.go:560-562`）と、`fence.go` の既存のテストが確かめ続ける。新しいセキュリティのテストは足さない。

## 8. 実装の優先順位 (Implementation Priorities)

1 つの実装 PR を想定する。PR の境界とフェーズの分け方は計画で決める。依存の順は次のとおりである。

1. **フラグ:** `Makefile`・`.pre-commit-config.yaml`・`internal/devguard/makefile_test.go` を 1 つのコミットで変える（§7.1）。`CLAUDE.md` の 3 か所と ADR-0038 の食い違いの項の削除は、同じ PR に入れる。
2. **上限:** `maxBuildOutputTail` と `TestFinishBuildCheckFailureOutput` を変え、16,384 バイト以下の事例を足す。ガイドの 8 章の行を直す。
3. **一時スクリプト:** AC-06 と AC-10 の一時スクリプトを書き、壊し確認をして、計画のとおりに走らせて記録する。AC-10 は上の 1 と 2 の後に走らせる。AC-06 は、上の 1 の後の PR の head と、マージの基点のそれぞれで走らせる。

実装 PR のマージの後、利用者は最新の `main` から `make install-fixprguard` で入れ直す。プロトコル番号は上げないので、入れ直すまでは古いバイナリが 8 KiB の末尾を返す（要件定義書 §4.4）。変更の後の最初の `make test` と pre-commit の `go-test` フックは、`-v` 付きのテスト結果キャッシュを使えないので、1 回だけ全パッケージを走らせ直す（要件定義書 §4.1）。

`finish` は、PR のブランチの `Makefile` で make のターゲットを走らせる。そのため、`-v` を外した効果は、ブランチが `main` を取り込んだ後に届く。マージの前に作られた PR のブランチでは、`main` を取り込むまで、`/fixpr` が PR #1352 と同じ形で手がかりを失いうる。

## 9. 将来の拡張性 (Future Extensibility)

- **全出力の保存:** 失敗したパッケージ自身の出力が大きいときや、2 つ以上のパッケージが失敗したときに末尾から押し出される手がかりは、全出力を本人だけが読めるファイル（`internal/privatefile`）に残し、`finish` がそのパスを返す方法で扱える（issue #1356 の補足案）。`finish` の出力にメンバを足すので契約が変わり、プロトコル番号を上げる必要がある。足りないと分かったときに別の issue で扱う。
- **上限の値とハーネスの変更:** 末尾の上限をさらに上げるときや、ハーネスのファイルを読むツールの扱いが変わったときは、§6.2 と同じ方法で、ハーネスごとに届くかを確かめ直す。

## 変更履歴

- 2026-12-07 承認（isseis、#1359）
