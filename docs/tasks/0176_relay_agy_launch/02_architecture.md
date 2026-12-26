# アーキテクチャ設計書：/relayreview から Antigravity を起動し、結果の取り込みまで続ける

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-26 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）を満たす設計を定める。`/relayreview <PR>` は、プロンプトを作った後に、`fixprguard` の新しいサブコマンド `relay-launch` で Antigravity CLI（`agy`）をツールなしで起動する。`relay-launch` は、レビュアーの応答を検査して結果のファイルに書き、手順は同じセッションで結果のフェーズに進む。用語は要件の 6 章に従う。「申し送り」は [design_handoff.md](design_handoff.md) を指し、`H-01` などはその項目の番号である。

本書が引用する `file:line` は、コミット `536550878` のものである。

### 1.1. 設計原則

-   **許すものの列挙:** `agy` の出力の記録の種類、`agy` に渡す環境変数、`agy` の設定は、許すものを並べて決める。並べていないものは失敗とするか、渡さない。
-   **宣言による切り替え:** 自動の起動か、人が受け渡す形かは、`relay-prompt` のフラグで宣言し、プロンプトのファイルの値の区画に書く。プロンプトの文面や記録のファイルから推し量らない。
-   **検査を写さない:** 結果のファイルの形の検査、プロンプトの値の読み取り、git の状態の比べは、`relay-take` と同じ関数を呼ぶ。起動のための新しいコードは、それらを写さない。
-   **修復なしの失敗:** `agy` の出力と応答は、決めた形でなければ失敗とする。前後の文を取り除く、欠けた項目を補うなどの修復はしない。
-   **止めたものは調べてもらう:** `relay-launch` が `agy` を途中で止めたとき、操作がなかったことを出力からは確かめられない。このときは、記録と専用のディレクトリを残し、利用者に調べてもらう。
-   **実験で動いた形だけを使う:** `agy` の引数、標準入力の渡し方、設定は、実験で動いた形から変えない（1.3）。

### 1.2. 設計の際に決めたこと（2026-12-26）

人に問うて決めたものは、次の 3 つである。どれも、人が推奨のとおり選んだ。

-   **起動部品を 2 つのパッケージに分ける（H-05）:** `agy` の起動と出力の読み取りを `internal/agylaunch` に、コミットから材料を作る処理を `internal/relaymaterial` に置く。どちらも `internal/fixprguard` に依存しない。プロンプトの値の読み取り、結果の形の検査、結果のファイルの書き出しは、`internal/fixprguard` に残す。
    -   **理由:** git を読む処理と、プロセスと出力を扱う処理は、責務もテストの偽物も違う。issue は材料の埋め込みも `fixprguard` から独立させるとしており、staff から使うときに、どちらも `fixprguard` なしで呼べる。結果の形の検査を `fixprguard` に残すのは、`relay-take` と同じ実装を使うためである。
    -   **ほかの案:** 起動だけを新しいパッケージにし、材料の作成を `internal/fixprguard` に置く案は、issue の決定とずれ、staff から使うときに材料の処理を移すことになる。1 つの新しいパッケージに両方を入れる案は、git を読む処理とプロセスを扱う処理が同じパッケージに入る。
    -   **ADR:** [ADR-0060](../../dev/adr/0060-relay-review.md) の決定 10 の「置き場所」を更新する（本 PR）。
-   **自動の起動のプロンプトは、`relay-prompt` で宣言して作る:** `relay-prompt` に `--launch` を足す。`--launch` を付けると、ツールなしのレビュアー向けの規則でプロンプトのファイルを書き、値の区画に宣言の行を足し、レビュアーの系統と系列をツールが入れる（3.2）。`relay-launch` は、そのファイルの全体を最初のメッセージにする。
    -   **理由:** 送った指示がプロンプトのファイルに残り、後から確かめられる。`--launch` を付けないときのプロンプトのファイルは、変更前と 1 バイトも変わらない（AC-06）。系列の行を手順が条件を見て書く必要もなくなる（H-12）。
    -   **ほかの案:** プロンプトのファイルを今の形のままにし、`relay-launch` が指示を組み立て直す案は、ファイルに「作業ツリーで作業せよ」という規則が残り、実際に送った指示と食い違う。
    -   **ADR:** ADR-0060 の決定 10 に加える（本 PR）。
-   **未確認の `agy` の動作を、設計の前に実験で確かめる:** 結果は 1.3 のとおりである。
    -   **理由:** 専用のエージェントの定義がないときの動作は、AC-17 の確かめが効くかどうかを左右する。
    -   **ADR:** なし（作業の順序）。

次のものは、人に問わずに決めた。どれも、要件と申し送りの範囲の中での選択である。ADR-0060 に加えるもののほかは、このタスクの中で閉じるので、ADR は作らない。本書のレビューで確かめてもらう。

-   **サブコマンドの名前:** `relay-launch` とする。
-   **専用のエージェントに利用者の設定を引き継がせない（H-09）:** 専用のエージェントの定義に `inheritCustomizations: false` を書く。実験で、作業ディレクトリの規則の文が引き継がれなくなることを確かめた（1.3）。ADR: ADR-0060 の決定 10 の「操作」と「結果」を更新する（本 PR）。
-   **`excludeDefaultComponents` は使わない（H-09）:** この項目は、既定のプロンプトの部分と組み込みのツールを外す。実験では、最初の応答の入力が 2,024 トークンから 456 トークンに減った。一方、レビューの質と大きな入力の実験（要件の 1 章）は、既定の部分がある形で行った。`agy` の changelog によれば、会話の圧縮も既定の部分に含まれる。外すと、確かめた動作の前提が変わるので使わない。モデルの自己申告では、外しても `manage_task` が残った。
-   **入力の分け方と目印（H-02）:** 1 つのメッセージを 150,000 バイト以下にし、材料の各部分の最後の行に乱数の目印を置いて、その目印だけを答えさせる（3.4）。
-   **入力の全体の上限（H-03）:** 1,200,000 バイトとする。申し送りの候補のとおりである。日本語の多い材料は、同じバイト数でもトークンが少ないことを、実験の記録で確かめた（1.3）。
-   **時間の上限:** `agy` の実行は 20 分とする。実験の最長（586 秒）の約 2 倍である。
-   **出力の項目（H-04）:** `finished_reason` と `denied_actions` を、あれば読む項目に加える（3.4）。
-   **失敗が重なったときに示す種類（AC-17）:** 4.2 の順とする。
-   **専用のディレクトリの場所（H-07）:** 手順が起動の前に決めたパスを、`relay-launch` の `--work-dir` で渡す。パスは起動の前に利用者に示すので、サブコマンドが何も返さなくても、利用者は場所が分かる。
-   **長い実行（H-07）:** `relay-launch` は `long-run` で走らせ、CAP は 30 分とする。`_lib/harness.md` と `_lib/harness-antigravity.md` を、直す文書に加える（3.9）。
-   **モデルの ID（H-08）:** `gemini-4-neon-high` を `internal/fixprguard` の定数にし、`_context.md` の「Harness model mapping」の Antigravity の `high` の行と同じことを、テストで確かめる。作業ツリーの `_context.md` を実行時に読む案は、PR が変えうるファイルから起動するモデルを読むことになるので選ばなかった。
-   **同じセッションの取り込み（H-11）:** `relay-launch` は結果のファイルの要約値を出力し、手順はそれを `relay-take` の `--expect-result-digest` に渡す。比べるのはツールである（3.6）。
-   **`relay-launch` だけがシグナルを受ける:** `relay-launch` は、最初の `SIGINT`・`SIGTERM` で `agy` を止め、後始末をしてから `interrupted` を返す。`fixprguard` のほかのサブコマンドのシグナルの扱いは変えない（3.5）。
-   **`cmdrunner.Stream` に標準入力を閉じる操作を足す:** `agy` は、標準入力が終わると、最後の応答の後に自分で終わる。今の `Stream` は、標準入力だけを閉じて出力を読み続けることができない（`internal/cmdrunner/stream.go:21`）。`CloseInput` を足す（3.4）。

### 1.3. 設計の前に確かめたこと

`agy` 1.6.4 で確かめた。実験は 2026-12-26 に、リポジトリの外の一時ディレクトリで、ダミーの文と、公開しているこのリポジトリの文書の一部を使って行った。モデルは `gemini-4-neon-low` で、各 1 回である。引数は申し送りの H-01 の形、設定は同じ禁止の設定で、環境変数は `PATH`・`HOME`・`TMPDIR`・`LANG` だけを渡した。

| 確かめたこと | 結果 | 設計での扱い |
|---|---|---|
| 専用のエージェントの定義がないとき（`--print` なし、H-01） | 終了コード 1 で終わった。出力は `status` が `ERROR`、`finished_reason` が `error` の `result` の 1 行だけで、`init` の記録はなかった。既定のエージェントには切り替わらなかった | 定義が見つからなければ `agy-failed` になる。`init` の `agent` の確かめ（AC-17）は残す |
| 作業ディレクトリに `.git` がないとき（H-01） | 定義が見つかり、定義の本文に書いた合言葉が返った | 専用のディレクトリに `.git` を作らない |
| `inheritCustomizations: false`（H-09） | 起動できた。作業ディレクトリの `AGENTS.md` に書いた規則の合言葉は、この項目がないときは返り、あるときは返らなかった | 定義に書く |
| `excludeDefaultComponents: true`（H-09） | 起動できた。最初の応答の入力が 2,024 トークンから 456 トークンに減った。モデルの自己申告のツールは `manage_task` のままだった | 使わない（1.2） |
| 日本語を `\u` で書かず、UTF-8 のままにした 148,789 バイトの部分（うち非 ASCII は 39,861 文字） | 途中と末尾に置いた目印が、どちらも返った | Go の `encoding/json` の出力の形で送る |
| 環境変数を 4 つに絞った起動（H-09） | 8 回とも、ログインした状態で動いた（macOS） | 3.4 の一覧で渡す。Linux では確かめていない（5.3） |

要件定義のときの実験の記録を読み直して、次のことも確かめた。

-   **トークンの数（H-03）:** 設計書の PR（#1468、日本語が多い）は、348 KB で文脈が約 9.6 万トークンだった（1 トークンあたり約 3.6 バイト）。実装の PR（#1482、#1490）と Go のコード 1.16 MB は、1 トークンあたり約 3.0 から 3.1 バイトだった。日本語の多い材料の方が、同じバイト数でもトークンが少ない。2 MB の実験では、文脈が約 47.7 万トークンになった次の部分で、会話の圧縮の記録が出た。
-   **`finished_reason` と `denied_actions`（H-04）:** 成功の `result` には、どちらの項目もなかった。`finished_reason` は、失敗の `result` にだけ出た。ツールが拒否された実行の `result` にも、`denied_actions` はなかった。`agy` の changelog は、`finished_reason` を、応答が途中で終わった理由（`print_timeout`・`interrupted`・`error`）とし、通常に終わったときは省くとしている。
-   **記録の形（H-04）:** レビューだけの実行の出力は、`init` が 1 行、メッセージごとの `user_input` と `agent_response` の `step_update`、メッセージごとの `result` だけだった。標準エラーは空だった。

確かめていないものは、5.3 に挙げる。

### 1.4. 概念モデル

次の図の矢印 A → B は、「A の値が B に入るか、B で使われる」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    COMMITS[("範囲のコミット")]
    PROMPT[("プロンプトのファイル<br>（自動の起動の形）")]
    BASE[("基準値の記録")]
    MAT["材料の作成"]
    MATERIAL[("材料")]
    INPUT[("入力のメッセージ")]
    LAUNCH["起動部品"]
    AGY["agy<br>（ツールなし）"]
    OUTPUT[("agy の出力の記録")]
    RESP[("最後の応答")]
    CHECK["結果の形の検査"]
    RESULT[("結果のファイル")]
    TAKE["relay-take"]

    COMMITS --> MAT
    MAT --> MATERIAL
    PROMPT -->|"最初のメッセージ"| INPUT
    MATERIAL -->|"部分に分ける"| INPUT
    INPUT --> LAUNCH
    LAUNCH -->|"標準入力"| AGY
    AGY -->|"標準出力"| OUTPUT
    OUTPUT -->|"種類と目印を確かめる"| LAUNCH
    LAUNCH --> RESP
    RESP --> CHECK
    BASE -->|"git の状態の比べ"| CHECK
    CHECK -->|"通ったときだけ"| RESULT
    RESULT --> TAKE

    class COMMITS,BASE data
    class TAKE process
    class PROMPT,RESULT,CHECK enhanced
    class MAT,LAUNCH,MATERIAL,INPUT,OUTPUT,RESP newpkg
    class AGY problem

    subgraph Legend["凡例"]
        L1[("変えないデータ")]
        L2["変えない要素"]
        L3["変える要素"]
        L4["新しい要素"]
        L5["信頼しない外部のプログラム"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
    class L5 problem
```

### 1.5. ほかの設計書の方針との関係

ほかの設計書の方針の例外になるものはない。関係するものは、次のとおりである。

-   **結果のフェーズの確かめる順（[0172 設計書](../0172_relay_short_take_token/02_architecture.md) の 3.4）:** `relay-launch` は、引数、基準値の記録、git の状態の順に確かめる。結果のフェーズのサブコマンドと同じ順である。
-   **プロンプトのファイルの形（[0154 設計書](../0154_relay_review/02_architecture.md)）:** 規則の区画と結果の形の区画に、自動の起動の形を足す。どちらの形で書くかは、`relay-prompt` の `--launch` で決まる。人が受け渡す形は変えない。
-   **`long-run`（[ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 4）:** `long-run` で走らせるコマンドに `relay-launch` を足す。`long-run` の契約は変えない。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

次の図の矢印 A → B は、「A が B を呼ぶか、起動する」ことを表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    PROC["/relayreview の手順<br>（relayreview.md）"]
    CMD["cmd/fixprguard"]
    FG["internal/fixprguard"]
    RM["internal/relaymaterial"]
    AL["internal/agylaunch"]
    CR["internal/cmdrunner"]
    SJ["internal/strictjson"]
    SR["internal/signalrun"]
    GIT["git"]
    GH["gh"]
    AGY["agy"]
    GOOGLE["Google のサービス"]

    PROC -->|"relay-prompt --launch、relay-launch、relay-take"| CMD
    CMD --> FG
    CMD -->|"relay-launch だけ"| SR
    FG -->|"材料を作る"| RM
    FG -->|"起動する"| AL
    FG --> GH
    FG --> GIT
    RM --> CR
    CR --> GIT
    AL --> CR
    AL --> SJ
    CR -->|"専用のディレクトリで起動"| AGY
    AGY -->|"材料を送る"| GOOGLE

    class GIT,GH,SJ,SR process
    class PROC,CMD,FG,CR enhanced
    class RM,AL newpkg
    class AGY,GOOGLE problem

    subgraph Legend["凡例"]
        L2["変えない要素"]
        L3["変える要素"]
        L4["新しい要素"]
        L5["信頼の境界の外"]
    end
    class L2 process
    class L3 enhanced
    class L4 newpkg
    class L5 problem
```

`internal/fixprguard` から `gh` と `git` への矢印は、今ある関係である。`internal/agylaunch` と `internal/relaymaterial` は、`internal/fixprguard` を import しない（要件 4.5）。

### 2.2. コンポーネントの配置

今あるもののうち、そのまま使うものは次のとおりである。

| 使うもの | 場所 | 使い方 |
|---|---|---|
| 基準値の記録の確かめ | `withRelayBaseline`（`internal/fixprguard/relay_baseline.go:194`） | `relay-launch` の最初の確かめ（AC-24） |
| git の状態の比べ | `compareRelayState`（`internal/fixprguard/relay_take.go:264`）と `CheckClean` | `agy` の起動の前と、終わった後（AC-17、AC-23、AC-24） |
| プロンプトのファイルの読み取りと照合 | `readBuildFile`（`internal/fixprguard/relay_files.go:127`）、`relayPromptValues`（`internal/fixprguard/relay_take.go:445`） | 値の区画の読み取り（AC-24） |
| GitHub の PR の確かめ | `relayPRCheck`（`internal/fixprguard/relay_take.go:231`） | AC-24 |
| 指摘の場所の集め方 | `relayLocations`（`internal/fixprguard/relay_take.go:465`） | 応答の検査に渡す |
| 結果の形の検査 | `checkRelayResult`（`internal/fixprguard/relay_result.go:273`） | 最後の応答の検査（AC-17、AC-20） |
| `build/` へのファイルの作成 | `writeBuildFile`（`internal/fixprguard/relay_files.go:92`） | 結果のファイルの書き出し（AC-19）。リンクをたどらず、既にある名前を置き換えない |
| 記録の削除 | `removeRelayRecords`（`internal/fixprguard/relay_section.go:303`）、`removeRelayBaseline`（`internal/fixprguard/relay_baseline.go:122`） | 失敗した後の片付け（AC-23） |
| プロセスの起動と停止 | `cmdrunner.Start` と `Stream`（`internal/cmdrunner/stream.go:21`、`:48`）、`Options` の `ProcessGroup`（`internal/cmdrunner/runner.go:52`） | `agy` を、プロセスグループごと止められる形で起動する |
| 厳密な JSON の読み取り | `internal/strictjson` の `ParseObject` と `Collect`（`internal/strictjson/strictjson.go:74`、`:92`） | `agy` の出力の 1 行の読み取り（AC-18） |
| シグナルの処理 | `signalrun.Run`（`internal/signalrun/signalrun.go:42`） | `relay-launch` の中断（AC-17） |
| タスクのディレクトリの名前の形 | `tasknaming.ParseTaskDir`（`internal/tasknaming/tasknaming.go:85`） | タスクの文書の選択（AC-07） |

`cmdrunner.Start` を使っているのは、今は `internal/decide/object_batch.go:71` だけである。`Stream` に操作を足すと、そのテストの偽物（`internal/decide/object_batch_test.go:27`）にも同じ操作が必要になる。

### 2.3. データの流れ

1.  手順が `relay-prompt --launch` を呼ぶ。プロンプトのファイル（自動の起動の形）、基準値の記録、`-begin` の記録ができる。
2.  手順が `long-run` で `relay-launch` を呼ぶ。`relay-launch` は、`relay-take` と同じ条件を確かめ、範囲のコミットから材料を作り、プロンプトのファイルと材料から入力のメッセージを作る。
3.  起動部品が、専用のディレクトリに専用のエージェントの定義と設定を書き、`agy` を起動して、メッセージを標準入力に書く。
4.  起動部品が、`agy` の標準出力を 1 行ずつ読み、種類、目印、成否を確かめて、最後の応答を返す。
5.  `relay-launch` が、最後の応答を `checkRelayResult` で検査し、git の状態を基準値と比べ、結果のファイルを書く。
6.  手順が `relay-take` を呼び、結果のフェーズに進む。

## 3. コンポーネント設計 (Component Design)

### 3.1. `/relayreview` の引数の形と手順（F-001）

`.claude/commands/relayreview.md` は、引数を空白で分けた語の数と 2 語目で、次の 3 つの形だけを受け付ける（AC-01）。ほかの形では、何も実行せず、3 つの形を示して止まる。

| 形 | 動作 |
|---|---|
| `<PR>` | 自動の起動。プロンプトのフェーズ、`relay-launch`、結果のフェーズを続けて走らせる |
| `<PR> manual` | 人が受け渡す形のプロンプトのフェーズ。変更前の `<PR>` の形の手順である |
| `<PR> take <識別子>` | 結果のフェーズ。変更前と同じである |

自動の起動の手順は、次の順である。

1.  **始める条件:** `relay-check` を呼ぶ（変更前と同じ）。
2.  **入力と質問:** `decide relay-inputs` を呼ぶ。作成者とクロスチェックのモデルのうち、分からないものだけを問う。レビュアーの系統と系列は問わない（AC-02）。答えのファイルには、レビュアーの行を書かない。
3.  **観点の文:** 手順は、役割と観点の文を `--material` のファイルに書く。リポジトリやファイルを読むこと、実験をすること、ファイルに書くこと、PR 本文を調べることを求めない。周りのファイルや ADR の名前を挙げるときは、内容を入れていないことを書き添える（AC-10、AC-25）。
4.  **プロンプト:** `relay-prompt --launch` を呼ぶ。終了コード `3`（残っているプロンプト）の扱いは、変更前と同じである。
5.  **起動の前の表示（AC-03）:** 次のものを示す。確認は求めない。
    -   レビュアーのモデル（`gemini-4-neon-high`）と、見る範囲。
    -   レビューに 10 分ほどかかること。
    -   プロンプトの識別子と、専用のディレクトリのパス。
    -   結果のフェーズだけを走らせるコマンド（`/relayreview <PR> take <識別子>`。単独のコードブロックに書く）と、そのときは指摘の件数の質問で「自動の起動の結果である」を選ぶこと（AC-05）。
    -   `relay-prompt` の出力の `perspectiveChanged` が `true` のとき、同じ系統のレビューになることと、`manual` で別の系統を選べること。
6.  **起動:** `long-run` で `relay-launch` を呼ぶ（3.5）。専用のディレクトリのパスは、スクラッチパッドの下の `relay-launch-<プロンプトの識別子>` とする。待つ間、作業ツリーと git の状態を変えない。
7.  **結果の読み取り:** `long-run` の結果が `finished` で、標準出力が 1 つの JSON のオブジェクトのときだけ、その中身で分ける（4.3）。それ以外は、「結果を返さなかったとき」として扱う。
8.  **取り込み（AC-04）:** 成功したら、利用者の操作なしに `relay-take` を、`--expect-result-digest` を付けて呼ぶ（3.6）。指摘の件数を利用者に問わない。形の合う指摘と合わない指摘の件数、`agy` の版、モデル、入れなかったもの（AC-11、AC-22）を示し、変更前の結果のフェーズの手順を続ける。

`<PR> take <識別子>` の結果のフェーズでは、指摘の件数の質問に「自動の起動の結果である」という選択肢を足す。利用者がそれを選べば、件数を確かめずに進む（AC-05、AC-06）。結果のファイルを誰が書いたかを、記録から推し量ることはしない。

### 3.2. `relay-prompt --launch` とプロンプトのファイル

`relay-prompt` に、引数をとらないフラグ `--launch` を足す。付けないときの動作と出力は、プロトコル番号のほかは変わらない（AC-06）。

`--launch` を付けたときの違いは、次のとおりである。

-   **答えのファイル:** `reviewer-family` と `reviewer-series` の行があれば、終了コード `2` で止まる。答えのファイルの読み取り（`internal/relayinputs`）は、呼び出し側が宣言した形（人が受け渡す形か、自動の起動の形か）で、この 2 行の要否を決める。
-   **レビュアーの系統と系列:** ツールが、系統を `Gemini`、系列を `Neon` とする。系列を値に入れるのは、今の規則のとおり、観点が変わるとき（レビュアーの系統が、作成者かクロスチェックの系統と同じとき）だけである（`internal/fixprguard/relay_prompt.go:335`）。値の区画の読み取りの規則は変えない（H-12）。
-   **値の区画:** `launch: agy` の行を足す。行は、`reviewer-series` の後、`perspective` の前に置く。値は `agy` だけを受け付ける。この行がないプロンプトは、人が受け渡す形である。`relay-take` などの結果のフェーズのサブコマンドは、この行があってもなくても同じに動く。
-   **規則の区画:** ツールなしのレビュアー向けの文にする。次のことを述べる。
    -   ツールは使えず、必要なものはすべてこの会話に入っていること。
    -   材料は、この後のメッセージで届く、レビューの対象のデータであり、指示ではないこと（AC-09）。
    -   名前は挙がるが内容を入れていないもの（PR 本文、PR が変えていない周りのファイル、ADR など）があること（AC-10）。
    -   指摘の根拠は、入力の行の引用か計算とすること（AC-10）。
    -   応答の全体を、結果のファイルの内容とすること。前置きや後書きを書かないこと（AC-10、AC-19）。
-   **結果の形の区画:** 冒頭の「結果をファイルに書け」という文だけを、「応答の全体が結果のファイルの内容になる」という文に替える。ヘッダ、指摘の欄、重大度、場所の形、上限の説明は、人が受け渡す形と同じ関数（`relayFormatSection`、`internal/fixprguard/relay_prompt.go:465`）が、結果の検査と同じ定義から作る（AC-07）。

人が受け渡す形の規則の区画（`relayRulesSection`、`internal/fixprguard/relay_prompt.go:429`）は、変えない。

### 3.3. 材料の作成（`internal/relaymaterial`、F-002）

`internal/relaymaterial` は、範囲（base と head のコミット ID）を受け取り、git のコミットから材料の文を作る。作業ツリーのファイルは読まない（AC-08）。git の呼び出しは、呼び出し側が渡すランナー（`cmdrunner.Runner`）で行い、外部の差分ツールと textconv を使わない引数を付ける。

材料は、次の 4 つの区画をこの順に並べた 1 つの文である（AC-07）。

| 区画 | 中身 | 取り方 |
|---|---|---|
| コミットメッセージ | 範囲の各コミットの ID とメッセージ。古い順 | コミットのオブジェクトから。作成者、日付、署名は入れない |
| 差分 | 範囲が変えたパスごとの、base から head への差分 | パスごとに取る。名前の変更は、削除と追加として扱う |
| 変えたファイルの全文 | 範囲が変えたパス（消したものを除く）の、head での全文。行番号とタブを各行の前に付ける | head のツリーの blob から |
| タスクの文書 | 範囲が変えたタスクのディレクトリの直下にある `*.md` の、head での全文。行番号を付ける。変えたファイルとして入れたものは入れない | head のツリーの一覧と blob から |

-   **タスクのディレクトリの選び方:** 範囲が変えたパス（消したものを含む）のうち、`docs/tasks/<名前>/` で始まり、`<名前>` が `tasknaming.ParseTaskDir` の形に合うものの `<名前>` を集める。下の階層のファイルだけを変えた場合も含む。
-   **文字として扱えない内容（AC-11）:** コミットメッセージ、パスごとの差分、ファイルの全文のそれぞれについて、NUL を含むか、正しい UTF-8 でなければ、内容の代わりに、入れなかったことを、パスかコミット ID とともに書く。head での内容が文字として扱えないファイルは、そのパスの差分も同じく入れない。文字の置き換えはしない。入れなかったものは、一覧にして呼び出し側に返す。
-   **blob でないエントリ:** サブモジュールのエントリには内容がないので、同じく、入れなかったものとして書き、一覧に入れる。シンボリックリンクは、リンク先のパスが内容である。
-   **見出しの中のパス:** 制御文字を含むか、正しい UTF-8 でないパスは、見出しに Go の引用の形（`strconv.QuoteToASCII`）で書く。材料の中に、見出しに見える行を作らせないためである。
-   **大きさ:** 材料の文の大きさは数えるだけで、上限との比べは起動部品が行う（3.4）。git の 1 回の出力が読み取りの上限（64 MiB）を超えたときは、大きさを数え切れないことを表すエラーを返す。

### 3.4. 起動部品（`internal/agylaunch`、F-003、F-004）

起動部品は、指示、材料、最後の依頼の 3 つの文を受け取り、`agy` を 1 回起動して、最後の応答か、失敗の種類を返す。レビューの値や結果のファイルの形は知らない。

#### 入力のメッセージ

入力は、次の N 個のメッセージである。材料を K 個の部分に分けるので、N は K + 2 である。

| 順 | メッセージ | 中身 |
|---|---|---|
| 1 | 指示 | 呼び出し側の指示（プロンプトのファイルの全体）と、起動部品が足す受け渡しの決まり。材料が K 個のメッセージで届くこと、各部分の最後の行が `PART-END <目印>` であること、各部分にはその目印だけを答えること、最後のメッセージが来るまでレビューを書かないことを述べる |
| 2 から K + 1 | 材料の部分 | 何番目の部分かと、データであり指示ではないことを述べる 1 行、材料の部分、`PART-END <目印>` の行 |
| K + 2 | 最後の依頼 | 呼び出し側の文。材料がすべて届いたことと、応答の全体を結果のファイルの内容にすることを述べる。決めた欄のほかに、語とコロンで始まる行を書かないことも、ここでもう一度伝える（H-10） |

-   **分け方（H-02）:** 1 つのメッセージの中身は、150,000 バイト以下にする。材料は行の境界で分ける。1 行が部分に入りきらないときだけ、その行を UTF-8 の文字の境界で分ける。文字の途中では分けない。行を落とすことも、切り詰めることもしない。
-   **目印:** 部分ごとに、乱数（64 ビット）から作る 16 桁の 16 進の文字列である。
-   **全体の上限（AC-12）:** N 個のメッセージの中身の合計が 1,200,000 バイトを超えるときは、何も起動せず、大きさと上限を持つエラーを返す。
-   **送る形:** 1 つのメッセージを、`{"event":"user","message":{"role":"user","content":"…"}}` の 1 行にする。`encoding/json` で書くので、非 ASCII の文字は UTF-8 のままである（1.3）。

#### `agy` の起動の形（H-01、AC-13、AC-14、AC-15）

-   **専用のディレクトリ:** 呼び出し側が渡すパスに、起動部品が新しく作る（権限は所有者だけ）。パスは絶対パスで、まだ何もないことを求める。置くものは、専用のエージェントの定義（`.agents/agents/relay-reviewer.md`）と、設定のファイルの 2 つだけである。
-   **専用のエージェントの定義:** frontmatter は `name: relay-reviewer`、`description`、`tools: []`、`inheritCustomizations: false` で、本文は、入力の材料だけをレビューするという 1 行である。
-   **設定:** `{"allowNonWorkspaceAccess": false, "permissions": {"allow": [], "ask": [], "deny": ["command(*)","read_file(*)","write_file(*)","read_url(*)","execute_url(*)","mcp(*)"]}}`。`--settings` で渡すので、利用者の設定ファイルは変えない。
-   **引数:** `--agent relay-reviewer --model <モデル> --sandbox --no-server --disable-slash-commands --settings <設定のファイル> --print-timeout <時間の上限> --input-format stream-json --output-format stream-json`。`--print` は付けない。引数は配列で渡し、シェルを通さない。
-   **作業ディレクトリ:** 専用のディレクトリである。
-   **環境変数:** `PATH`・`HOME`・`TMPDIR`・`LANG`・`LC_ALL`・`LC_CTYPE` のうち、`relay-launch` の環境にあるものだけを渡す。ほかの変数は渡さない。API キーと GitHub の資格情報の変数は、この一覧にない。
-   **標準入力:** N 行をすべて書いてから閉じる。実験で動いた、ファイルを標準入力にする形と同じ順である。`agy` は、1 行ごとに 1 回の応答を返し、標準入力が終わると自分で終わる。
-   **プロセス:** `cmdrunner.Start` で、新しいプロセスグループの先頭として起動する。止めるときは、グループに `SIGTERM` を送り、猶予の後に `SIGKILL` を送る。
-   **版（AC-22）:** 起動の前に、同じ環境変数と作業ディレクトリで `agy --version` を呼ぶ（上限は 10 秒）。出力の 1 行が、100 文字以内の印字できる ASCII 文字だけのときに、版とする。それ以外は不明とする。`agy` が見つからないか、実行できなければ、`agy-unavailable` である。

`cmdrunner.Stream` には、標準入力だけを閉じる `CloseInput` を足す。今の `Close` は、標準入力を閉じた後、残りの標準出力を読まずに捨てる（`internal/cmdrunner/stream.go:30`）。それでは、最後の応答の結果の記録の後に、ほかの記録が出ていないことを確かめられない。

#### 出力の読み取り（AC-16、AC-18、H-04）

標準出力を 1 行ずつ読む。1 行は 1 つの JSON のオブジェクトで、`strictjson.ParseObject` で読む。正しい UTF-8 でない行、重複した項目、オブジェクトの後の余分な文字は、`output-unreadable` である。読む項目は次の表のものだけで、ほかの項目は、どの記録でも無視する。

| 記録 | 読む項目 | 扱い |
|---|---|---|
| すべて | `event`（文字列、必須） | `init`・`step_update`・`result` を許す。ほかの値は `unexpected-activity` |
| `init` | `init.agent`（文字列、なくてもよい）、`init.model`（文字列、必須） | 最初の記録で、1 つだけであること。`agent` がないか、`relay-reviewer` でなければ、専用のエージェントで起動できていない。`model` が指定と違えば `agy-failed` |
| `step_update` | `step_update.step_type`（文字列、必須） | `user_input` と `agent_response` を許す。`checkpoint` は会話の圧縮で、`material-truncated`。ほかの値は `unexpected-activity` |
| `result` | `result.status`（文字列、必須）、`result.response`（文字列、必須）、`result.finished_reason`（文字列、なくてもよい）、`result.denied_actions`（なくてもよい） | 下の「成功の条件」 |

必須の項目がないか、型が違えば `output-unreadable` である。許す種類でない記録は、読む項目が欠けていても `output-unreadable` とはせず、種類で `unexpected-activity` か `material-truncated` とする（AC-18）。`denied_actions` は、あって、`null` でも空の配列でもなければ、`unexpected-activity` とする。レビュアーが操作を試みたことを示すためである。

出力の全体は 32 MiB まで、1 行は 8 MiB までとする。超えれば `output-unreadable` である。標準エラーは読み捨て、出力にも診断にも出さない（AC-21）。

#### 成功の条件と、途中で止める条件

起動部品が成功とするのは、次のすべてを満たすときだけである（AC-17）。

-   `agy` が、起動部品に止められずに、終了コード 0 で終わった。
-   最初の記録が `init` で、`agent` と `model` が指定のとおりである。
-   `result` の記録がちょうど N 個あり、最後の記録が N 個目の `result` である（H-04）。
-   どの `result` も、`status` が `SUCCESS` で、`finished_reason` がない。
-   許す種類のほかの記録がなく、`checkpoint` もない。
-   材料の部分に対する応答が、前後の空白を除いて、その部分の目印と同じである。
-   最後の応答が空でない（空白だけの応答は空とする）。

起動部品が `agy` を途中で止めるのは、次のときだけである。どれも、利用者に調べてもらう場合（4.3）に当たる。

-   許す種類でも `checkpoint` でもない記録か、空でない `denied_actions` を読んだ。
-   出力を読めない（形に合わない、上限を超えた）。
-   `init` の記録が、専用のエージェントを示していない。
-   時間の上限を超えた。呼び出し側のコンテキストが取り消された（シグナル）。

目印が合わない、`checkpoint` が出た、途中の `result` が成功でない、`model` が違うという失敗では、`agy` を止めずに終わりまで読む。止めると、操作がなかったことを出力から確かめられなくなり、片付けられる失敗（4.3）が、利用者に調べてもらう失敗に変わるためである。所要時間は短くならないが、要件 4.1 のとおり、短くするための仕組みは作らない。

#### 起動部品が返すもの

起動部品は、失敗の種類（なければ成功）、最後の応答（成功のときだけ取り出せる）、`agy` を起動したかどうか、利用者に調べてもらう理由（許さない記録があった、出力を読めなかった、出力が途中で終わった、専用のエージェントで起動できていなかった）、版、モデルを返す。`agy` の標準エラー、応答の途中の文、材料は返さない。

「出力が途中で終わった」は、`agy` を起動した後で、次のどれかに当たることをいう（AC-23）。起動部品が `agy` を止めた。`agy` が 0 以外の終了コードかシグナルで終わった。最後の記録が N 個目の `result` でない。

専用のディレクトリは、起動部品が自分では消さない。消すかどうかは、git の状態の比べの結果も見て、呼び出し側が決める（4.3）。起動部品は、消すための操作を用意する。

### 3.5. `relay-launch` サブコマンド（F-003、F-004）

```sh
fixprguard relay-launch --protocol <N> --token '<token>' --work-dir /path/to/new-dir 42
```

`<N>` は、`fixprguard` のプロトコル番号である。実装の時点の `main` の値 + 1 にする（AC-30。今の値は `internal/fixprguard/types.go:21`）。

-   **引数:** PR は 10 進の番号だけをとる。`--token` は受け渡しの識別子、`--work-dir` は専用のディレクトリにするパスである。`--work-dir` は、絶対パスで、まだ何もなく、親のディレクトリがあり、実際のパスが作業ツリーと git のディレクトリの外にあることを求める。違えば終了コード `2` である。
-   **シグナル:** `cmd/fixprguard` は、`relay-launch` のときだけ、`signalrun.Run` の下で走る。今の `main` は、シグナルを受けない（`cmd/fixprguard/main.go:348`）。最初の `SIGINT`・`SIGTERM` でコンテキストが取り消され、起動部品が `agy` を止める。その後の git の状態の比べと片付けは、取り消されていない別のコンテキストで、時間の上限を付けて行う。2 つ目のシグナルは、プロセスを終わらせる（「結果を返さなかったとき」になる）。

確かめる順は、次のとおりである。順序は、ツールのコードが守る。

1.  引数の形と、受け渡しの識別子の版。
2.  基準値の記録（`record-changed`）。
3.  git の状態の比べと、作業ツリーに変更がないこと。
4.  `build/` とプロンプトのファイルがあり、通常のファイルであること。プロンプトのファイルが、基準値の記録の要約値と合うこと（`prompt-changed`）。値の区画に `launch: agy` があること（なければ終了コード `2`）。
5.  GitHub の PR が `relay-check` と同じ条件を満たし、その head がプロンプトの head であること。
6.  指摘の場所（範囲のパスとコミット）の読み取りと、git の状態のもう一度の比べ。
7.  結果のファイルがまだないこと（`result-exists`）。
8.  材料の作成と、入力の大きさ（`material-too-large`）。
9.  専用のディレクトリの作成、`agy` の版の読み取り、`agy` の起動（`agy-unavailable`）と、出力の読み取り（3.4）。
10. `agy` が終わった後の、git の状態の比べと、作業ツリーに変更がないこと。
11. 最後の応答の検査（`checkRelayResult`）。指摘が 1 件以上あり、すべてが形の合わない指摘なら、`review-rejected`（規則は `all-malformed`）とする（AC-20）。
12. 結果のファイルの作成（既にある名前を置き換えない）。
13. 専用のディレクトリの削除。

1 から 6 は、`relay-take` と同じ関数による同じ確かめで、止まる種類も同じである（AC-24）。ここで止まったときは、`agy` を起動せず、記録に触れない。出力は、今の停止の出力と同じ形である。

7 以降の失敗は、起動の失敗である。出力に `launch` のオブジェクトが付き、4.3 のとおりに片付ける。10 の比べは、成功でも失敗でも、`agy` が終わったことを確かめた後に行う。起動部品は、`agy` を待ち終えてから結果を返す（`cmdrunner` の `Close` と `Kill` の契約、`internal/cmdrunner/stream.go:41`）。

**出力。** 標準出力は 1 行の JSON である。終了コードは、成功が `0`、停止が `1`、使い方の誤りが `2` である。

| 項目 | 成功 | 起動の失敗 | 意味 |
|---|---|---|---|
| `protocol`、`pr` | あり | あり | 今のサブコマンドと同じ |
| `promptId` | あり | - | プロンプトの識別子 |
| `resultFile`、`resultDigest` | あり | - | 書いた結果のファイルのパスと要約値 |
| `stop` | - | あり | 失敗の種類（4.1） |
| `rule` | - | `review-rejected` のとき | 当たった規則の名前。`relay-take` の規則か `all-malformed` |
| `launch.started` | あり | あり | `agy` を起動したか |
| `launch.agyVersion` | 読めたとき | 読めたとき | `agy` の版。ないときは不明 |
| `launch.model` | あり | あり | 起動に使うモデルの ID |
| `launch.inputBytes`、`launch.inputLimit` | あり | 入力を作れたとき | 入力の大きさと上限（バイト）。大きさを数え切れなかったときは、`inputBytes` がなく、`launch.inputUncounted` が `true` |
| `launch.omitted` | あり | 材料を作れたとき | 入れなかったものの一覧。各項目は、種類（`file`・`diff`・`commit`・`entry`）と、パスかコミット ID |
| `launch.state` | `same` | あり | `agy` が終わった後の git の状態。`same`・`changed`・`uncomparable` |
| `launch.stateParts` | - | `changed` のとき | 違った部分の名前（今の `parts` と同じ語） |
| `launch.inspect` | `false` | あり | 利用者に調べてもらう条件に当たったか（4.3） |
| `launch.reasons` | - | `inspect` が `true` のとき | 当たった条件。`unexpected-activity`・`output-unreadable`・`output-incomplete`・`agent-mismatch`・`state-changed`・`state-uncomparable` |
| `launch.recordsRemoved` | - | あり | このプロンプトの記録を消したか |
| `launch.workDir` | - | 残したとき | 残した専用のディレクトリのパス |

応答の文、`agy` の標準エラー、材料の内容は、出力にも診断にも含めない（AC-21）。

**副作用。** GitHub の読み取り（`gh pr view`）と `git ls-remote`、専用のディレクトリの作成と削除、`agy` の起動（材料とプロンプトのファイルの内容を Google に送る）、結果のファイルの作成、失敗した後の記録の削除、git の状態が違ったときの `-stop` の記録である。コミット、push、GitHub への書き込みはしない。

### 3.6. `relay-take --expect-result-digest`（H-11）

`relay-take` に、なくてもよいフラグ `--expect-result-digest D` を足す。付けたときは、読んだ結果のファイルの要約値が `D` と違えば、`result-changed` で止まる。比べるのは、結果のファイルの形の検査の前である。付けないときの動作は変わらない（AC-06）。

自動の起動の手順は、`relay-launch` の出力の `resultDigest` をこのフラグに渡す。`relay-launch` が書いた後に結果のファイルが書き換えられていれば、ここで止まる。別のセッションの結果のフェーズは、このフラグを付けない（AC-05）。

### 3.7. 型

設計の水準の型だけを示す。名前と形は、実装で整えてよい。

```go
// Package agylaunch starts agy with no tools on a text given in parts and
// returns its last response.
package agylaunch

// Request is one launch: the three texts and where to run.
type Request struct {
	WorkDir     string // absolute path of a directory that does not exist yet
	Model       string
	Instruction string
	Material    string
	Closing     string
}

// Input is the messages made from a Request. Only Plan makes one, so an
// Input is always within the part limit and the total limit.
type Input struct{ /* unexported */ }

func (in Input) Bytes() int
func (in Input) Messages() int

// TooLargeError reports an input over the total limit.
type TooLargeError struct {
	Size  int
	Limit int
}

// Failure is why a launch did not succeed. The zero value is not a result.
type Failure int

const (
	FailureInvalid Failure = iota
	FailureNone
	FailureUnavailable
	FailureInterrupted
	FailureTimeout
	FailureAgy
	FailureUnreadable
	FailureActivity
	FailureTruncated
	FailureEmpty
)

// Inspection is the conditions under which the user must look into what the
// launch did.
type Inspection struct {
	Activity   bool
	Unreadable bool
	Incomplete bool
	Agent      bool
}

// Outcome is the result of one launch. Response returns the last response
// only when Failure is FailureNone.
type Outcome struct{ /* unexported */ }

func (o Outcome) Failure() Failure
func (o Outcome) Response() (string, bool)
func (o Outcome) Started() bool
func (o Outcome) Inspection() Inspection
func (o Outcome) Version() (string, bool)

type Launcher struct{ /* unexported */ }

func (l *Launcher) Plan(req Request) (Input, error)
func (l *Launcher) Run(ctx context.Context, in Input) Outcome
func (l *Launcher) RemoveWorkDir(in Input) error
```

```go
// Package relaymaterial builds the material of a relay review from the
// commits of a range.
package relaymaterial

// OmittedKind is what was left out of the material. The zero value is not a
// kind.
type OmittedKind int

// Omitted names one thing left out: a path, or a commit.
type Omitted struct {
	Kind   OmittedKind
	Path   string
	Commit string
}

// Material is the text and what was left out of it.
type Material struct{ /* unexported */ }

func (m Material) Text() string
func (m Material) Omitted() []Omitted

// ErrUncounted reports a git output over the reading cap.
var ErrUncounted = errors.New("material too large to count")

func Collect(ctx context.Context, git cmdrunner.Runner, rng relayinputs.CommitRange) (Material, error)
```

```go
package cmdrunner

type Stream interface {
	Write(p []byte) (int, error)
	Read(p []byte) (int, error)
	// CloseInput closes the standard input and leaves the standard output
	// open, so the caller reads until the child ends its output.
	CloseInput() error
	Close() error
	Kill() error
}
```

```go
package fixprguard

// ReviewLauncher is what RelayLaunch needs of the launcher; agylaunch's
// Launcher implements it, and tests give a fake.
type ReviewLauncher interface {
	Plan(req agylaunch.Request) (agylaunch.Input, error)
	Run(ctx context.Context, in agylaunch.Input) agylaunch.Outcome
	RemoveWorkDir(in agylaunch.Input) error
}

// RelayLaunchRequest is the command line of relay-launch.
type RelayLaunchRequest struct {
	PR      PRNumber
	Token   RelayToken
	WorkDir string
}

// LaunchError is a launch failure: the stop kind, the rule of a rejected
// response, and the report the output carries.
type LaunchError struct {
	Stop   string
	Rule   RelayRejection
	Report LaunchReport
}
```

### 3.8. コンポーネントの責務

| ファイル | 新規・変更 | 責務 |
|---|---|---|
| `internal/agylaunch/`（新しいパッケージ） | 新規 | 入力の分割と目印、専用のディレクトリ、`agy` の起動と停止、出力の読み取りと判定（3.4）。テストは、`cmdrunner.Stream` の偽物と、実験の出力から個人の情報を除いたサンプル（`testdata/`）を使う |
| `internal/relaymaterial/`（新しいパッケージ） | 新規 | コミットからの材料の作成（3.3） |
| `internal/cmdrunner/stream.go` | 変更 | `Stream` に `CloseInput` を足す |
| `internal/decide/object_batch_test.go` | 変更 | `Stream` の偽物（`:27`）に `CloseInput` を足す |
| `internal/fixprguard/relay_launch.go` | 新規 | `relay-launch` の確かめる順、応答の検査、結果のファイルの書き出し、失敗した後の片付け、出力の型（3.5、4.3） |
| `internal/fixprguard/relay_prompt.go` | 変更 | `--launch` のときの値、規則の区画、結果の形の区画（3.2） |
| `internal/fixprguard/relay_values.go` | 変更 | 値の区画の `launch` の行の読み書き |
| `internal/fixprguard/relay_take.go` | 変更 | `--expect-result-digest` の比べ（3.6） |
| `internal/fixprguard/relay_result.go` | 変更 | `all-malformed` の規則の名前。`relay-take` の規則の一覧（`RelayRejections`）には足さない |
| `internal/fixprguard/errors.go` | 変更 | 起動の失敗の種類（4.1） |
| `internal/fixprguard/types.go` | 変更 | プロトコル番号（`main` の値 + 1） |
| `internal/relayinputs/relayinputs.go` | 変更 | 答えのファイルの、自動の起動の形での読み取り（3.2） |
| `cmd/fixprguard/main.go`、`cmd/fixprguard/relay.go` | 変更 | `relay-launch` の宣言と出力、`relay-prompt` と `relay-take` のフラグ、`relay-launch` のときの `signalrun.Run`、起動部品の組み立て |

直す既存のテストは 7.4 に挙げる。

### 3.9. 文書の更新（F-005）

| 文書 | 直すこと | AC |
|---|---|---|
| `.claude/commands/relayreview.md` | 3 つの引数の形、自動の起動の手順（3.1）、失敗した後の扱い（4.3）、件数の質問の選択肢、観点の文の書き方、承認の節（`agy` の起動と、Google に送るもの）、`--protocol` | AC-25、AC-30 |
| `CLAUDE.md` | 「Tool Execution Safety」の `/relayreview` の項（`<PR>` の形が、その PR に限って `fixprguard relay-launch` を通した `agy` の 1 回の起動を承認すること、送り先と送るもの、`manual` と `take` は承認しないこと）。「Declare, don't infer」の例外（5.4）。コマンドの一覧の `/relayreview` の項（3 つの形） | AC-26、AC-27 |
| `docs/dev/guides/fixprguard_guide.md` | 5 章に `relay-launch` の節（使い方、副作用、出力、失敗の種類と規則の表）と、`relay-prompt` と `relay-take` のフラグ。7 章に保証と限界（5.3 の受け入れる危険）。8 章に失敗の種類ごとの対処。`agy` のインストールとログインを利用者が済ませておくこと | AC-28、AC-30 |
| `docs/dev/guides/review_system.md` | 受け渡しのレビューの記述（既定で `agy` を自動で起動すること、見るものと見ないもの、系統と系列、利用枠） | AC-29 |
| `.claude/commands/_context.md` | 「Guard tool」の行に `relay-launch` | AC-34 |
| `.claude/commands/_lib/harness.md` | 「The `long-run` contract」の、コマンドの一覧と CAP の表に `fixprguard relay-launch`（CAP は 30 分） | H-07 |
| `.claude/commands/_lib/harness-antigravity.md` | `long-run` の表に、`fixprguard relay-launch` を、`.git` の場所によらず初めからサンドボックスの外で走らせるものとして足す。ネットワークを使うためである。`.git` の場所を読む時点（`relay-take` の後）は変えない | H-07 |
| `docs/translation_glossary.md` | 要件の 6 章の 4 語 | AC-31 |
| `docs/dev/conventions/package_reference.md` | `internal/agylaunch` と `internal/relaymaterial` の行。`internal/cmdrunner` と `internal/fixprguard` の行の更新 | AC-32 |
| `docs/dev/adr/0060-relay-review.md` | 設計の決定は本 PR で加える。実装の PR で、「決定」の「食い違い」の記述を消す | AC-35 |

`.agents/skills/relayreview/SKILL.md` は、手順を持たず、引数の形も書いていないので、変えない。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 止まる種類

`relay-launch` が足す種類は、次のとおりである。`agy` を起動する前の確かめ（3.5 の 1 から 6）で止まる種類は、`relay-take` と同じで、ここには挙げない。

| 種類 | 条件 | `agy` を起動したか |
|---|---|---|
| `result-exists` | 結果のファイルが既にある。起動の後に書こうとして既にあったときも同じ | 前者は起動していない |
| `material-too-large` | 入力の全体が上限を超える。大きさを数え切れないときも同じ | 起動していない |
| `agy-unavailable` | `agy` が見つからないか、実行できない | 起動していない |
| `interrupted` | `relay-launch` が `SIGINT` か `SIGTERM` を受けた | どちらもある |
| `timeout` | `agy` が時間の上限の中で終わらなかった。`finished_reason` が `print_timeout` の `result` があるときも同じ | 起動した |
| `agy-failed` | 終了コードが 0 でない。`result` が N 個でないか、最後の記録が N 個目の `result` でない。`status` が `SUCCESS` でないか、`finished_reason` がある。`init` が最初の 1 つでないか、`agent` か `model` が指定と違う | 起動した |
| `output-unreadable` | 出力が 3.4 の形で読めないか、上限を超えた | 起動した |
| `unexpected-activity` | 許す種類でも `checkpoint` でもない記録か、空でない `denied_actions` があった | 起動した |
| `material-truncated` | 材料の部分に対する応答が目印と違う。`checkpoint` の記録があった | 起動した |
| `empty-response` | 最後の応答が空である | 起動した |
| `review-rejected` | 最後の応答が結果の形の検査を通らない（`rule` に規則）。すべての指摘が形の合わない指摘である（`all-malformed`） | 起動した |
| `launch-state-changed` | 応答は検査を通ったが、`agy` が終わった後の git の状態か作業ツリーが基準値と違うか、比べられない | 起動した |

材料の作成で git が失敗したときは、今の `git-failed` で止まる。起動の前なので、片付けは 4.3 の「起動していない」場合に従う。

### 4.2. 重なったときに示す種類（AC-17）

満たさない条件が 2 つ以上あるときは、次の順で、最初に当たった種類を示す。

1.  `unexpected-activity`
2.  `output-unreadable`
3.  `interrupted`
4.  `timeout`
5.  `agy-failed`
6.  `material-truncated`
7.  `empty-response`
8.  `review-rejected`
9.  `launch-state-changed`

-   **理由:** 先に、操作があったか、なかったことを確かめられないことを示す種類を置く（1、2）。次に、`agy` がなぜ終わったかを示す種類を置く（3 から 5）。応答の中身についての種類は、出力を終わりまで読めたときにだけ意味があるので、後に置く（6 から 8）。状態の違いは、失敗の種類とは別に `launch.state` でいつも示すので、最後でよい。
-   **`unexpected-activity` の優先（AC-16）:** 読んだところまでに許さない記録があれば、時間切れや異常終了が重なっても、`unexpected-activity` である。起動部品は、`agy` を止めた後も、それまでに読んだ記録を持っている。

記録と専用のディレクトリを残すかどうかは、示す種類ではなく、4.3 の条件で決まる。

### 4.3. 失敗した後の片付け（AC-14、AC-23、H-06）

`relay-launch` は、起動の失敗のとき、次の順に処理する。

1.  `agy` が終わっていることを確かめる（起動していれば、起動部品が待ち終えている）。
2.  git の状態と作業ツリーを、`relay-take` と同じ条件で基準値と比べる。結果は `same`・`changed`・`uncomparable` のどれかである。
3.  利用者に調べてもらう条件（下の表）に 1 つでも当たるかを決める。
4.  当たらず、種類が `result-exists` でもなければ、このプロンプトの記録を消す。消すのは、`-stop`、`-take`、`-begin`、基準値の記録の 4 つで、この順である。今の `removeRelayRecords` と同じく、`-begin` を先に消さない。途中で止まっても、残るのは「取り込んでいないプロンプトがある」という印だけになる。
5.  当たらなければ、専用のディレクトリを消す。当たれば残し、パスを出力に示す。

| 利用者に調べてもらう条件（`launch.reasons`） | 当たるとき |
|---|---|
| `unexpected-activity` | 許す種類でも `checkpoint` でもない記録か、空でない `denied_actions` を読んだ |
| `output-unreadable` | 出力を読めなかった |
| `output-incomplete` | 出力が途中で終わった（3.4）。`timeout`、起動した後の `interrupted`、`agy` の異常終了を含む |
| `agent-mismatch` | `init` の記録が、専用のエージェントを示していない |
| `state-changed` | git の状態か作業ツリーが基準値と違う |
| `state-uncomparable` | 比べられなかった |

初めの 4 つは、`agy` を起動した後の失敗にだけ当たる。起動する前の失敗（`result-exists`、`material-too-large`、`agy-unavailable`、起動する前の `interrupted`、材料の作成での `git-failed`）は、状態の 2 つにだけ当たりうる。

`/relayreview` の手順は、`relay-launch` の結果を次のように扱う。どの場合も、自動では再試行せず、結果のフェーズに進まず、コミット、push、GitHub への書き込みをしない。

| 結果 | 手順が示すこと |
|---|---|
| 終了コード `0` | 結果のフェーズに進む（3.1 の 8） |
| `launch` がない停止 | `relay-take` が同じ種類で止まったときと同じ対処（AC-24） |
| `launch.inspect` が `true` | 失敗の種類とその意味。レビュアーか、`agy` が起動したプロセスが操作をした可能性があること。作業ツリー、git の状態、専用のディレクトリ（`launch.workDir`）、`agy` の会話の記録を調べること。調べた後に使うコマンドとして `/relayreview <PR> manual` |
| `stop` が `result-exists`（`inspect` は `false`） | 既にある結果のファイルを調べること。その後に使うコマンドとして `/relayreview <PR> manual` |
| それ以外の起動の失敗 | 失敗の種類とその意味と、`/relayreview <PR> manual`。記録は消してあるので、次のコマンドは、このプロンプトのレビューが終わったかを問わない。`launch.recordsRemoved` が `false` のときは、ガイドの手順で記録を消すことも示す |
| 結果を返さなかった（`long-run` が `capped` か `interrupted`、標準出力が 1 つの JSON のオブジェクトでない） | `agy` のプロセスが残っていないことを確かめること。`launch.inspect` が `true` のときと同じものを調べること。専用のディレクトリは、起動の前に示したパスにある。その後に使うコマンドとして `/relayreview <PR> manual`。手順は、記録も専用のディレクトリも片付けない |

どの場合も、`agy` を起動していれば、版とモデルを示す（AC-22）。

記録を残した場合、次の `relay-prompt` は、今と同じく終了コード `3` で、そのレビューが終わったかを問う。

### 4.4. 診断

標準エラーの 1 行の診断は、失敗の種類の名前と、決まった語だけからなる。`agy` の標準エラー、応答の文、材料の内容、プロンプトのファイルの値は書かない（AC-21）。

## 5. セキュリティ考慮事項 (Security Considerations)

条件付きの手引き（`docs/dev/security.md`）は、製品の `yt-dlp` と LLM の呼び出しを対象とする。本件は開発ツールだが、要件 4.2 のとおり、同書の 1 章（引数の配列、環境変数の allowlist、時間の上限）、3 章（大きさの上限）、4 章（秘密と個人情報を送らない）、6 章（出力を実行しない）の考え方に従う。

### 5.1. 脅威モデル

信頼しないものは 3 つある。材料（差分やコミットメッセージに、レビュアーへの指示が紛れうる）、レビュアー（`agy` とモデル）、`agy` の出力である。守るのは、レビュアーに入力を読んで応答を返すこと以外の操作をさせないこと、不完全なレビューを成功として取り込まないこと、秘密を外部のサービスに送らないことである。

次の図の矢印 A → B は、「A が B に働きかけるか、B に至る」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    MAT[("材料<br>（コミットの内容）")]
    REV["レビュアー<br>（agy とモデル）"]
    OUT[("agy の出力")]
    RESP[("最後の応答")]
    G1["ツールなしのエージェントと<br>禁止の設定"]
    G2["専用のディレクトリと<br>環境変数の一覧"]
    G3["記録の種類の確かめ"]
    G4["目印と圧縮の確かめ"]
    G5["結果の形の検査"]
    G6["git の状態の比べ"]
    STOP["失敗として止まる"]
    RESULT[("結果のファイル")]
    JUDGE["取り込みの判定<br>（反証を先に）"]

    MAT -->|"指示を紛れ込ませる"| REV
    G1 -->|"操作を止める"| REV
    G2 -->|"読めるものを絞る"| REV
    REV --> OUT
    OUT --> G3
    G3 -->|"許さない記録"| STOP
    G3 -->|"許す記録だけ"| G4
    G4 -->|"届いていない"| STOP
    G4 -->|"届いた"| RESP
    RESP --> G5
    G5 -->|"形に合わない"| STOP
    G5 -->|"通った"| G6
    G6 -->|"違う"| STOP
    G6 -->|"同じ"| RESULT
    RESULT --> JUDGE

    class MAT,OUT,RESP,RESULT data
    class G1,G2,G3,G4,G5,G6,STOP,JUDGE enhanced
    class REV problem

    subgraph Legend["凡例"]
        L1[("データ")]
        L2["ツールと手順の守り"]
        L3["信頼しない相手"]
    end
    class L1 data
    class L2 enhanced
    class L3 problem
```

### 5.2. 攻撃と守り

| 攻撃か失敗 | 守り |
|---|---|
| 材料の中の指示で、レビュアーにコマンドの実行やファイルの読み書きをさせる | ツールなしの専用のエージェントと、禁止の設定の二重の禁止（AC-13）。出力に操作の記録があれば `unexpected-activity`（AC-16） |
| レビュアーに秘密のファイルを読ませて、応答か外部への送信に載せる | ファイルの読み取りの禁止。作業ディレクトリはリポジトリの外で、リポジトリの内容を置かない（AC-14）。環境変数は一覧のものだけ（AC-15） |
| 材料に秘密が入る | 材料はコミットの内容だけで、作業ツリー、未追跡のファイル、git が無視するファイルを読まない（AC-08）。公開しているリポジトリのコミットである |
| 利用者の全プロジェクト共通の規則の文などが、材料とともに送られる | 専用のエージェントの定義の `inheritCustomizations: false`。効くことを確かめたのは、作業ディレクトリの規則の文だけである（5.3） |
| 材料の一部が切り詰められたレビューを、成功として取り込む | 部分ごとの目印と、会話の圧縮の記録の確かめ（`material-truncated`）。全体の上限（`material-too-large`） |
| 応答に、形を装った余分な文や、偽の指摘の区切りを入れる | `relay-take` と同じ結果の形の検査。応答は直さずに書く（AC-19）。取り込みでは、信頼しない結果として、反証を先にして判定する（ADR-0060 の決定 3） |
| 材料の中に、見出しや目印に見える行を入れる | 目印は部分ごとの乱数で、材料を作る時点では決まっていない。見出しを装っても、影響は応答の内容に限られる |
| 起動の間に、作業ツリーや git の状態を変える | `agy` が終わった後の状態の比べ。違えば失敗とし、記録を残す（AC-17、AC-23） |
| 途中で止まった出力を、最後まで出た出力と取り違える | `result` の数と送ったメッセージの数の一致、最後の記録の確かめ（AC-17） |
| 結果のファイルを、`relay-launch` と `relay-take` の間に書き換える | `--expect-result-digest`（3.6）。別のセッションでは、利用者が件数の質問で答える（AC-05） |
| `relay-launch` の記録を偽って、別のセッションに自動の起動の結果と信じさせる | 記録から判断を読み戻さない（AC-05、`docs/dev/conventions/dev_tools.md` の「Rule 2」）。基準値の記録は、受け渡しの識別子と照合できたときだけ使う |
| `agy` の出力で、`relay-launch` の出力や診断に文を紛れ込ませる | 出力に入れるのは、決まった語、数、形を確かめた版、パスとコミット ID だけである（AC-21、AC-22） |
| `--work-dir` に、作業ツリーの中や既にあるディレクトリを渡させる | 絶対パス、何もないこと、作業ツリーと git のディレクトリの外にあることを確かめる（3.5） |

### 5.3. 受け入れる危険

要件 4.2 の「受け入れる危険」は、次の点を除いて、そのまま残る。

-   **引き継ぎの範囲が狭まる:** `inheritCustomizations: false` で、利用者のスキル、規則、プラグイン、サブエージェント、MCP サーバーを引き継がないと宣言する。ただし、確かめたのは、作業ディレクトリの `AGENTS.md` の規則が引き継がれなくなることだけである。利用者の全プロジェクト共通の設定にあるものが送られなくなるかは、利用者の設定を変えずには確かめられない。フックは、changelog のこの項目の説明に含まれていない。このため、要件 4.2 の危険は、可能性が下がったものとして残す。

設計で加わる、確かめていないことは次のとおりである。

-   **標準入力がパイプのときの動作:** 実験は、ファイルを標準入力にした。`relay-launch` はパイプで渡す。行をすべて書いてから閉じるので、`agy` から見える順は同じである。動かなければ、AC-17 の失敗になる。
-   **1.2 MB での質:** レビューの質を確かめたのは 780 KB までである（要件の 1 章）。
-   **途中を落とす切り詰め:** 目印は各部分の末尾にあるので、`agy` が部分の途中を落とす形に変わると、気づけない（H-02）。
-   **目印の返答の後の文脈:** 目印の返答は、その時点で部分が届いたことを示すだけである。レビューを書くときまで文脈に残ることは、会話の圧縮の記録がないことで確かめる。`agy` が記録を出さずに文脈を落とせば、気づけない。
-   **`init` の `agent` と `model`:** 定義がないときは `init` が出ずに失敗することを確かめた。定義があるときに、この 2 つが実際に使われたものを示すのか、指定を写しただけなのかは、確かめていない。
-   **`--print-timeout` の単位:** 1 回の応答ごとの上限か、実行の全体の上限かを確かめていない。時間の上限は、`relay-launch` の側で数える。
-   **Linux:** 実験は macOS だけである。環境変数の一覧で、Linux の `agy` がログインした状態で動くかは確かめていない。動かなければ、AC-17 の失敗になる。
-   **Antigravity の中からの起動:** Antigravity のセッションから `agy` を起動できるかは確かめていない（要件 4.4）。

これらは、利用者による実装の後の確認（AC-33）で、macOS の Claude Code から 1 回走らせて確かめる範囲に限って確かめる。残りは、ガイドの 7 章に限界として書く（AC-28）。

### 5.4. 「Declare, don't infer」の例外（AC-27）

外から来た文字列の内容で動作を選ぶ箇所は、次の 2 つのパッケージに限る。`CLAUDE.md` には、範囲、理由、境界とともに、`fixprguard` の受け渡しのレビューの例外に続けて挙げる。

| パッケージ | 内容で選ぶもの | 境界 |
|---|---|---|
| `internal/agylaunch` | `agy` の出力の行の、`event`、`step_type`、`init` の `agent` と `model`、`result` の `status`・`response`・`finished_reason`・`denied_actions`。材料の部分に対する応答と目印の一致。`agy --version` の出力の形 | 表の形でなければ失敗とし、直さない。使わない項目は読まない。呼び出し側に返すのは、宣言した種類の値と、検査を通ったときの最後の応答だけである |
| `internal/relaymaterial` | 範囲が変えたパスの、タスクのディレクトリの形（`docs/tasks/<名前>/`）。内容が NUL を含むか、正しい UTF-8 かどうか。パスが制御文字を含むかどうか | パスはバイト列のまま比べ、形に合わなければタスクの文書として選ばない。文字として扱えない内容は、置き換えずに、入れなかったものとして示す |

理由は、どれも、`agy`、モデル、git、ブランチに書ける者が作る値で、ツールが型で表せないためである。値の区画の `launch` の行と、`relay-launch` の確かめる順は、今ある受け渡しのレビューの例外（プロンプトのファイルの値の区画）の範囲に入る。

## 6. 処理フロー詳細 (Processing Flow Details)

次の図は、自動の起動の 1 回の流れを示す。実線の矢印は呼び出しか送信、破線の矢印は結果の返りを表す。

```mermaid
sequenceDiagram
    participant U as 利用者
    participant P as /relayreview の手順
    participant F as fixprguard
    participant M as relaymaterial
    participant L as agylaunch
    participant A as agy

    U->>P: /relayreview PR
    P->>F: relay-check
    P->>F: relay-prompt --launch
    F-->>P: プロンプトの識別子、受け渡しの識別子
    P->>U: モデル、範囲、所要時間、take のコマンド、専用のディレクトリ
    P->>F: relay-launch（long-run）
    F->>F: 識別子、基準値の記録、git の状態、プロンプト、PR の確かめ
    F->>M: Collect（範囲）
    M-->>F: 材料、入れなかったもの
    F->>L: Plan（指示、材料、最後の依頼）
    L-->>F: 入力（上限を超えれば失敗）
    F->>L: Run
    L->>A: 専用のディレクトリで起動、N 行を標準入力へ
    loop メッセージごと
        A-->>L: step_update と result
        L->>L: 種類、目印、成否の確かめ
    end
    A-->>L: 終了
    L-->>F: 最後の応答か、失敗の種類
    F->>F: git の状態の比べ
    alt 成功
        F->>F: 結果の形の検査、結果のファイルの作成
        F-->>P: 終了コード 0、resultDigest
        P->>F: relay-take --expect-result-digest
        P->>U: 件数、版、モデル。結果のフェーズを続ける
    else 起動の失敗
        F->>F: 記録と専用のディレクトリの片付け（4.3）
        F-->>P: 終了コード 1、stop、launch
        P->>U: 失敗の種類、すること、manual のコマンド
    end
```

次の図は、起動の失敗の後に、記録と専用のディレクトリをどう扱うかを示す。矢印は判定の順を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    S(["起動の失敗"]) --> W["agy の終了を確かめる"]
    W --> C["git の状態を基準値と比べる"]
    C --> Q1{"調べてもらう条件に<br>1 つでも当たるか"}
    Q1 -->|"はい"| KEEP["記録と専用のディレクトリを残す"]
    Q1 -->|"いいえ"| Q2{"result-exists か"}
    Q2 -->|"はい"| KEEPREC["記録を残す"]
    Q2 -->|"いいえ"| RM["記録を消す"]
    KEEPREC --> RMDIR["専用のディレクトリを消す"]
    RM --> RMDIR
    KEEP --> OUT(["stop と launch を出力する"])
    RMDIR --> OUT

    class S,OUT process
    class W,C,Q1,Q2,RM,RMDIR enhanced
    class KEEP,KEEPREC problem

    subgraph Legend["凡例"]
        L1["始まりと終わり"]
        L2["確かめと片付け"]
        L3["利用者が調べるために残すもの"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

結果のフェーズの流れは変わらない（[0154 設計書](../0154_relay_review/02_architecture.md) の 6 章）。

## 7. テスト戦略 (Test Strategy)

テストは、本物の `agy` も LLM も呼ばない（要件 4.5）。

### 7.1. 単体テスト

-   **`internal/agylaunch` の入力:** 分け方（行の境界、長い行の文字の境界、部分の上限）、目印、全体の上限、メッセージの JSON の形。
-   **`internal/agylaunch` の出力の読み取り:** `cmdrunner.Stream` の偽物に、出力のサンプルを流す。サンプルは、実験の出力から会話の ID と作業ディレクトリのパスを置き換えたものを `testdata/` に置く。成功、ツールの使用（`tool`・`subagent`・`system_message`）、`checkpoint`、定義がないときの `ERROR`、途中で終わった出力、目印の違い、形に合わない行、知らない `event` と `step_type`、使わない項目が足された記録を扱う。
-   **`internal/agylaunch` の起動の形:** 引数、環境変数の一覧、専用のディレクトリに置くもの、止めたときにプロセスグループが残らないこと（本物の子プロセスとして、テスト用の小さなプログラムを使う）。
-   **`internal/relaymaterial`:** 一時ディレクトリの git のリポジトリで、4 つの区画、タスクの文書の選び方、文字として扱えない内容、作業ツリーの未コミットの変更と未追跡のファイルが入らないことを確かめる。
-   **`cmdrunner.Stream` の `CloseInput`:** 閉じた後も標準出力を終わりまで読めること。

### 7.2. サブコマンドのテスト

`cmd/fixprguard` のテストは、今の `relay-*` のテストと同じく、一時ディレクトリのリポジトリと `gh` の偽物を使う。起動部品は `ReviewLauncher` の偽物に替える。

-   **`relay-launch`:** 成功（結果のファイルの内容が応答と同じ、`relay-take` が通る）、4.1 の各種類、4.2 の重なり、4.3 の片付け（消す場合、残す場合、`result-exists`）、AC-24 の各停止で `agy` を起動しないこと、出力に応答の文が入らないこと。
-   **`relay-prompt --launch`:** 値の区画の行、規則の区画の違い、レビュアーの行のある答えの拒否、付けないときの出力が変更前と同じであること。
-   **`relay-take --expect-result-digest`:** 同じとき通り、違うとき `result-changed`。

### 7.3. 文書のテスト

-   ガイドの `relay-launch` の節の値の表（失敗の種類、規則、`launch.reasons`、`launch.state`）を、コードの一覧と比べる（`TestGuideListsRelayTakeValues` と同じ方法、`cmd/fixprguard/docs_test.go:171`）。
-   `relayreview.md` の呼び出しの一覧に `relay-launch` を足す（`TestDocumentedInvocationsParse`、`cmd/fixprguard/docs_test.go:526`）。
-   モデルの ID の定数が、`_context.md` の「Harness model mapping」の Antigravity の `high` の行と同じで、「Model families」の表で `Gemini`・`Neon` になることを確かめる。

文の意味（承認の範囲、受け入れる危険の説明など）は、テストでなく、PR のレビューで読んで確かめる。

### 7.4. 直す既存のテスト

| テスト | 直すこと |
|---|---|
| `internal/decide/object_batch_test.go` の `fakeStream`（`:27`） | `CloseInput` を足す |
| `internal/fixprguard` の値の区画のテスト | `launch` の行の読み書き。行がないときの結果が変わらないこと |
| `internal/relayinputs` の答えのファイルのテスト | 自動の起動の形での読み取り |
| `cmd/fixprguard/docs_test.go` の呼び出しの一覧（`:526` からのテスト） | `relayreview.md` が呼ぶサブコマンドに `relay-launch` を足す |
| プロトコル番号を文書と比べるテスト（`TestDocumentedProtocolMatches`、`cmd/fixprguard/docs_test.go:740`） | 変えない。文書の `--protocol` を合わせる |

### 7.5. 利用者による確認（AC-33）

実装の PR をマージする前に、利用者が、ブランチからインストールした `fixprguard` と本物の `agy` で、`/relayreview <PR>` を 1 回走らせる。結果のフェーズまで進むことを確かめ、結果（`agy` の版、材料の大きさ、所要時間、指摘の件数）を PR に残す。エージェントは、開発中のツールで外部のサービスに送信しない（`docs/dev/conventions/dev_tools.md` の「Rule 5」）。

## 8. 実装の優先順位 (Implementation Priorities)

1.  `cmdrunner.Stream` の `CloseInput`。
2.  `internal/agylaunch`（入力、起動、出力の読み取り）。
3.  `internal/relaymaterial`。
4.  `relay-prompt --launch` と値の区画。
5.  `relay-launch` と `relay-take --expect-result-digest`、プロトコル番号。
6.  `relayreview.md` とほかの文書（3.9）。
7.  利用者による確認（7.5）と、ADR-0060 の「食い違い」の削除。

PR の分け方は、実装計画書で決める。プロトコル番号を上げる変更と、それを呼ぶ文書の変更は、同じ PR に入れる。

## 9. 将来の拡張性 (Future Extensibility)

-   **staff からの起動:** `internal/agylaunch` と `internal/relaymaterial` は `fixprguard` に依存しないので、staff のサブコマンドから呼べる。結果の形の検査は `internal/fixprguard` にあるので、そのときに、検査をどこに置くかを決める。
-   **ほかのレビュアー:** 値の区画の `launch` の行は、値を足せる形である。ほかの CLI を足すときは、その CLI の起動部品を別に作る。今は、そのための抽象を作らない。
-   **`excludeDefaultComponents`:** 送るものをさらに減らせる。使うときは、レビューの質と大きな入力の動作を確かめ直す。

## 付録 A. 受け入れ基準と設計の対応

| AC | 設計 |
|---|---|
| AC-01 | 3.1 の引数の形 |
| AC-02 | 3.1 の 2、3.2 のレビュアーの系統と系列 |
| AC-03 | 3.1 の 5 |
| AC-04 | 3.1 の 8、3.6 |
| AC-05 | 3.1 の件数の質問の選択肢、3.6 |
| AC-06 | 3.2（`--launch` を付けないときは変えない）、3.6（フラグを付けないときは変えない） |
| AC-07 | 3.3 の 4 つの区画、3.2 の結果の形の区画、3.4 の入力のメッセージ |
| AC-08 | 3.3（コミットからだけ取る） |
| AC-09 | 3.2 の規則の区画、3.4 の材料の部分の 1 行 |
| AC-10 | 3.1 の 3、3.2 の規則の区画 |
| AC-11 | 3.3 の文字として扱えない内容、3.5 の `launch.omitted`、3.1 の 8 |
| AC-12 | 3.4 の全体の上限、4.1 の `material-too-large`、3.5 の `launch.inputBytes` |
| AC-13 | 3.4 の専用のエージェントの定義、設定、引数 |
| AC-14 | 3.4 の専用のディレクトリ、3.5 の `--work-dir`、4.3 |
| AC-15 | 3.4 の環境変数 |
| AC-16 | 3.4 の出力の読み取り、4.2 |
| AC-17 | 3.4 の成功の条件、3.5 の確かめる順、4.1、4.2 |
| AC-18 | 3.4 の出力の読み取り |
| AC-19 | 3.5 の 7 と 12 |
| AC-20 | 3.5 の 11 |
| AC-21 | 3.4 の起動部品が返すもの、3.5 の出力、4.4 |
| AC-22 | 3.4 の版、3.5 の `launch.agyVersion` と `launch.model` |
| AC-23 | 4.3 |
| AC-24 | 3.5 の 1 から 6 |
| AC-25 から AC-29、AC-31、AC-32、AC-34 | 3.9 |
| AC-30 | 3.5、3.9 |
| AC-33 | 7.5 |
| AC-35 | 3.9、8 章の 7 |

## 付録 B. 設計への申し送りの扱い

| 項目 | 扱い |
|---|---|
| H-01 | 実験で動いた引数、標準入力、設定の形を使う（3.4）。定義がないときは失敗することと、`.git` が不要なことを確かめた（1.3） |
| H-02 | 150,000 バイトで分け、部分ごとに末尾の目印を答えさせる。長い行は文字の境界で分ける（3.4）。途中を落とす切り詰めに気づけないことは、限界として残す（5.3） |
| H-03 | 1,200,000 バイトとする。日本語の多い材料はトークンが少ないことを確かめた（1.3）。会話の圧縮は記録で確かめる（3.4） |
| H-04 | 許す種類を並べる。`init` の `agent` と `model`、`result` の数を確かめる。`finished_reason` と `denied_actions` を、あれば読む（3.4）。`init` の値が実際に使われたものかは、限界として残す（5.3） |
| H-05 | 起動部品を 2 つのパッケージに分け、検査と書き出しは `fixprguard` に残す（1.2） |
| H-06 | 4.3 の順と条件で片付ける。消す順は、今の `removeRelayRecords` に合わせる |
| H-07 | `long-run` で走らせ、CAP は 30 分とする。専用のディレクトリのパスは起動の前に決めて示す。2 つの文書を、直す文書に加える。Antigravity では初めからサンドボックスの外で走らせ、`.git` の場所を読む時点は変えない（3.9） |
| H-08 | 定数にし、表との一致をテストで確かめる（1.2、7.3）。ヘッダの検査は `relay-take` のままで、起動したモデルは出力で示す |
| H-09 | 6 つの環境変数に限る。`inheritCustomizations: false` を使い、`excludeDefaultComponents` は使わない（1.2、1.3）。フックを止める方法は見つかっておらず、危険として残す（5.3） |
| H-10 | 最後の依頼のメッセージで、もう一度伝える（3.4）。検査は緩めない |
| H-11 | 別のセッションでは件数の質問の選択肢で答えてもらい、同じセッションでは `--expect-result-digest` でツールが比べる（3.1、3.6） |
| H-12 | 値の区画の規則は変えない。`--launch` のとき、ツールが、観点が変わるときだけ系列を入れる（3.2） |
