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

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）を満たす設計を定める。`/relayreview <PR>` は、プロンプトを作った後に、`fixprguard` の新しいサブコマンド `relay-launch` で Antigravity CLI（`agy`）をツールなしで起動する。`relay-launch` は、レビュアーの応答を検査して結果のファイルに書き、手順は同じセッションで結果のフェーズに進む。用語は要件の 6 章に従う。「申し送り」は [design_handoff.md](design_handoff.md) を指し、`H-01` などはその項目の番号である。要件の「起動部品」は、設計では 2 つのパッケージになる（1.2）。本書では、`internal/agylaunch` を「起動のパッケージ」、`internal/relaymaterial` を「材料のパッケージ」と呼ぶ。

本書が引用する `file:line` は、コミット `536550878` のものである。

### 1.1. 設計原則

-   **許すものの列挙:** `agy` の出力の記録の種類、`agy` に渡す環境変数、`agy` の設定は、許すものを並べて決める。並べていないものは失敗とするか、渡さない。
-   **宣言による切り替え:** 自動の起動か、人が受け渡す形かは、`relay-prompt` のフラグで宣言し、プロンプトのファイルの値の区画に書く。プロンプトの文面や記録のファイルから推し量らない。
-   **今ある検査の再利用:** 結果のファイルの形の検査、プロンプトの値の読み取り、git の状態の比べは、`relay-take` と同じ関数を呼ぶ。起動のための新しいコードは、それらを写さない。
-   **修復なしの失敗:** `agy` の出力と応答は、決めた形でなければ失敗とする。前後の文を取り除く、欠けた項目を補うなどの修復はしない。
-   **途中で止めた起動の扱い:** `relay-launch` が `agy` を途中で止めたとき、操作がなかったことを出力からは確かめられない。このときは、記録と専用のディレクトリを残し、利用者に調べてもらう。
-   **実験で動いた形の使用:** `agy` の引数、標準入力の渡し方、設定は、実験で動いた形から変えない（1.3）。

### 1.2. 設計の際に決めたこと（2026-12-26）

人に問うて決めたものは、次の 9 つである。初めの 3 つは本書を書く前に、後の 6 つは本書のレビューの指摘を受けて問うた。どれも、人は推奨の案を選んだ。

-   **起動部品のパッケージの分け方（H-05）:** 2 つのパッケージに分ける。`agy` の起動と出力の読み取りを `internal/agylaunch` に、コミットから材料を作る処理を `internal/relaymaterial` に置く。どちらも `internal/fixprguard` に依存しない。プロンプトの値の読み取り、結果の形の検査、結果のファイルの書き出しは、`internal/fixprguard` に残す。
    -   **理由:** git を読む処理と、プロセスと出力を扱う処理は、責務もテストの偽物も違う。issue は、材料の作成も `fixprguard` から独立させるとしている。こうすると、staff から使うときに、起動と材料の作成のどちらも `fixprguard` なしで呼べる。結果の形の検査を `fixprguard` に残すのは、`relay-take` と同じ実装を使うためである。
    -   **ほかの案:** 起動だけを新しいパッケージにし、材料の作成を `internal/fixprguard` に置く案は、issue の決定とずれ、staff から使うときに材料の処理を移すことになる。1 つの新しいパッケージに両方を入れる案は、git を読む処理とプロセスを扱う処理が同じパッケージに入る。
    -   **ADR:** [ADR-0060](../../dev/adr/0060-relay-review.md) の決定 10 の「置き場所」を更新する（本 PR）。
-   **自動の起動のプロンプトの作り方:** `relay-prompt` で宣言して作る。`relay-prompt` に `--launch` を足す。`--launch` を付けると、ツールなしのレビュアー向けの規則でプロンプトのファイルを書き、値の区画に宣言の行を足し、レビュアーの系統と系列をツールが入れる（3.2）。`relay-launch` は、そのファイルの全体を最初のメッセージにする。
    -   **理由:** レビュアーへの規則がプロンプトのファイルに残り、後から確かめられる。ほかに送るのは、ツールのコードにある決まった文（メッセージの決まりと最後の依頼、3.4、3.5）と、材料だけである。`--launch` を付けないときのプロンプトのファイルは、変更前と 1 バイトも変わらない（AC-06）。系列の行を手順が条件を見て書く必要もなくなる（H-12）。
    -   **ほかの案:** プロンプトのファイルを今の形のままにし、`relay-launch` が指示を組み立て直す案は、ファイルに「作業ツリーで作業せよ」という規則が残り、実際に送った指示と食い違う。
    -   **ADR:** ADR-0060 の決定 10 に加える（本 PR）。
-   **未確認の `agy` の動作の確かめ方:** 設計の前に、実験で確かめる。結果は 1.3 のとおりである。
    -   **理由:** 専用のエージェントの定義がないときの動作は、AC-17 の確かめが効くかどうかを左右する。
    -   **ADR:** なし（作業の順序）。
-   **Antigravity での `relay-launch` の走らせ方（H-07）:** `relay-launch` は `long-run` で走り、GitHub との通信と `agy` の実行にネットワークを使う。Antigravity では、`.git` の場所によらず、最初から昇格して（サンドボックスの外で）走らせる。[ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 4 の例外である（1.5）。
    -   **理由:** サンドボックスで始めると、ネットワークが拒まれて必ず失敗する。`long-run` は、昇格してやり直せない。
    -   **ほかの案:** 今の決まりのままにする案は、`.git` が作業ツリーの中にあるセッションで、自動の起動が必ず失敗する。
    -   **ADR:** ADR-0055 の決定 4 を更新する（本 PR）。
-   **出力の側で切れた最後の応答の扱い:** 入力が切り詰められたことは目印（3.4）で確かめるが、レビューの本文である最後の応答が、モデルの出力の上限などのために途中で切れたかどうかは確かめない。切れた応答が形の検査を通れば、後ろの指摘が欠けたレビューを取り込む。この危険を受け入れる（5.3）。
    -   **理由:** `agy` が、切れた応答をどう報告するかを確かめていない。応答の最後に終わりの印を書かせる案は、応答を直さずにそのまま書くという要件（AC-19）の変更が必要になる。受け渡しのレビューは追加のレビューで、指摘が欠けるのは、指摘の少ないレビュアーを使う場合と同じ種類の危険である。
    -   **今ある緩和:** 応答が途中で終わった理由（`finished_reason`）が出力にあれば、失敗とする。指摘の必須の欄がそろう前に応答が切れたときは、その指摘が、形の合わない指摘として件数に出る。必須の欄がそろった後で切れた指摘は、見分けられない。
    -   **ADR:** ADR-0060 の「結果」の、自動の起動で受け入れた危険に加える（本 PR）。
-   **`agy` の版の読み方と承認:** 版（AC-22）は、起動の前の `agy --version` の 1 回の呼び出しで読み、この呼び出しを `/relayreview <PR>` の承認に含める。
    -   **理由:** 版は `agy` の出力の記録になく、ほかに読む手段がない。版を示さないと、失敗の原因を版で切り分けられない。
    -   **ほかの案:** `agy --version` を呼ばず、版をいつも不明と示す案は、要件と承認の範囲を変えないが、版を報告に載せる（ADR-0060 の決定 10）という目的を果たせない。
    -   **要件と ADR:** 要件定義書の AC-26 と 4.2、ADR-0060 の決定 8 を変える（本 PR）。要件定義書は、決定の変更として `draft` に戻る。
-   **2 つ目のシグナルで終わったときに残る `agy`:** `relay-launch` が、`agy` のプロセスグループを終わらせ終える前に、2 つ目のシグナルで終わると、`agy` が残りうる。仕組みは作らず、この危険を受け入れる（5.3）。
    -   **理由:** 猶予を置かずに終わらせるので（3.4）、残りうるのは、最初のシグナルを受けてからグループにシグナルを送るまでの短い間だけである。防ぐには、`signalrun` とは別のシグナル処理が必要になる。
    -   **要件と ADR:** 要件定義書の 4.3 の例外に、この場合を加える（本 PR）。ADR: なし（このタスクの中で閉じる）。
-   **答える行が 1 つもないときの `relay-prompt --launch`:** `--launch` を付けたときだけ、`--answers` を省けるようにする（3.2）。
    -   **理由:** 自動の起動では、答えのファイルにレビュアーの行を書かない。作成者とクロスチェックのモデルがすべて分かる PR では、書く行が 1 つもない。今の読み取りは空のファイルを拒むので、決めておかないと、そのような PR で自動の起動が止まる。
    -   **ほかの案:** `--launch` のときだけ空の答えのファイルを受け付ける案は、手順の呼び出しの形が 1 つで済む。一方、テキストのファイルの読み取りの決まり（空のファイルを拒む）を、このファイルだけ変えることになる。
    -   **ADR:** なし（このタスクの中で閉じる）。
-   **上限を超える、文字として扱えないファイル:** git の 1 回の出力が材料の大きさの上限を超えるファイルは、内容を文字として扱えるかどうかによらず、`material-too-large` とする（3.3）。先頭だけを読んで判定する仕組みは作らない。
    -   **理由:** ランナーは、上限を超えた出力の内容を返さないので、文字として扱えるかどうかを確かめられない。そのような PR は、`manual` の形でレビューできる。
    -   **ほかの案:** blob を上限まで流し読みして判定する案は、AC-11 を変えずに済むが、材料のパッケージに流し読みの仕組みが増える。
    -   **要件と ADR:** 要件定義書の AC-11 に但し書きを加える（本 PR）。ADR: なし（このタスクの中で閉じる）。

次のものは、人に問わずに決めた。どれも、要件と申し送りの範囲の中での選択である。ADR-0060 に加えるもの以外は、このタスクの中で閉じる決定なので、ADR には記録しない。本書のレビューで確かめてもらう。

-   **サブコマンドの名前:** `relay-launch` とする。
-   **専用のエージェントへの利用者の設定の引き継ぎ（H-09）:** 引き継がせない。専用のエージェントの定義に `inheritCustomizations: false` を書く。実験で、作業ディレクトリの規則の文が引き継がれなくなることを確かめた（1.3）。ADR: ADR-0060 の決定 10 の「操作」と「結果」を更新する（本 PR）。
-   **`excludeDefaultComponents` の扱い（H-09）:** 使わない。この項目は、既定のプロンプトの部分と組み込みのツールを外す。実験では、最初の応答の入力が 2,024 トークンから 456 トークンに減った。一方、レビューの質と大きな入力の実験（要件の 1 章）は、既定の部分がある形で行った。外すと、確かめた動作の前提が変わるので使わない。モデルの自己申告では、外しても `manage_task` が残った。
-   **入力の分け方と目印（H-02）:** 1 つのメッセージを、送る形（JSON の 1 行）で 150,000 バイト以下にする。指示の最後の行と、材料の各部分の最後の行に乱数の目印を置いて、その目印だけを答えさせる（3.4）。
-   **入力の全体の上限（H-03）:** 送る形で 1,200,000 バイトとする。申し送りの候補のとおりである。日本語の多い材料は、同じバイト数でもトークンが少ないことを、実験の記録で確かめた（1.3）。
-   **時間の上限と止め方:** `agy` の実行は 20 分とする。実験の最長（586 秒）の約 2 倍である。止めるときは、猶予を置かずにプロセスグループを終わらせる（3.4）。
-   **出力の項目（H-04）:** `finished_reason` と `denied_actions` を、あれば読む項目に加える（3.4）。
-   **失敗が重なったときに示す種類（AC-17）:** 4.2 の順とする。
-   **専用のディレクトリの場所（H-07）:** 手順が起動の前に決めたパスを、`relay-launch` の `--work-dir` で渡す。パスは起動の前に利用者に示すので、サブコマンドが何も返さなくても、利用者は場所が分かる。
-   **長い実行（H-07）:** `relay-launch` は `long-run` で走らせ、CAP は 30 分とする。`_lib/harness.md` と `_lib/harness-antigravity.md` を、直す文書に加える（3.9）。
-   **モデルの ID（H-08）:** `gemini-4-neon-high` を `internal/fixprguard` の定数にし、`_context.md` の「Harness model mapping」の Antigravity の `high` の行と同じことを、テストで確かめる。作業ツリーの `_context.md` を実行時に読む案は、PR が変えうるファイルから起動するモデルを読むことになるので選ばなかった。
-   **同じセッションの取り込み（H-11）:** `relay-launch` は結果のファイルの要約値を出力し、手順はそれを `relay-take` の `--expect-result-digest` に渡す。比べるのはツールである（3.6）。
-   **シグナルを受けるサブコマンド:** `relay-launch` だけである。`relay-launch` は、最初のシグナル（`SIGINT`・`SIGTERM`・`SIGHUP`）で `agy` を止め、後始末をしてから `interrupted` を返す。`fixprguard` のほかのサブコマンドのシグナルの扱いは変えない（3.5）。
-   **`cmdrunner.Stream` に足す操作:** `agy` は、標準入力が終わると、最後の応答の後に自分で終わる。今の `Stream` は、標準入力だけを閉じて出力を読み続けることができない（`internal/cmdrunner/stream.go:21`）。`CloseInput` を足す（3.4）。
-   **起動の間に現れた結果のファイルの扱い:** 利用者に調べてもらう条件に加える。起動の前になかった結果のファイルが、`agy` が終わった後にあれば、状態の違いとして扱う（4.3）。結果のファイルは git が無視するので、git の状態の比べには出ないためである。
-   **起動の前の確かめの途中の中断:** 起動の前の確かめを通る前にシグナルを受けたときは、記録を消さずに止まる（3.5）。AC-23 が片付けるとしている「起動する前の `interrupted`」は、確かめを通った後の中断をいう。要件定義書の AC-23 に、この但し書きを加える（本 PR）。確かめの途中では、プロンプトが自動の起動の形であることも、結果のファイルがないことも確かめておらず、記録を消すと、人が受け渡す形のプロンプトや、取り込んでいない結果のファイルのあるプロンプトの記録を消しうるためである。
-   **人に問わずに受け入れた危険:** 5.3 の「設計で受け入れる危険」のうち、次のものは、人に問わずに決めた。`init` の記録を読む前に入力を書き始めること、利用者に調べてもらう失敗の後の再起動をツールが止めないこと、`agy` が終わった後の比べの失敗で、通ったレビューを捨てること、全体の時間を測っていないことである。本書のレビューで確かめてもらう。
-   **出力に加える失敗の細目:** `agy-failed` は多くの条件をまとめた種類なので、どの条件に当たったかを決まった語で示す（3.5）。利用者が、失敗の原因を探せるようにするためである。`agy` の会話の識別子（`init` の記録の `conversation_id`）は、読まず、示さない。AC-18 が、使う項目を限っているためである。利用者は、会話の記録を、起動の時刻と専用のディレクトリのパスで探す。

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
    MAT["材料のパッケージ"]
    MATERIAL[("材料")]
    INPUT[("入力のメッセージ")]
    LAUNCH["起動のパッケージ"]
    AGY["agy<br>（ツールなし）"]
    OUTPUT[("agy の出力の記録")]
    RESP[("最後の応答")]
    CHECK["結果の形の検査"]
    STATE["git の状態の比べ"]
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
    BASE --> STATE
    CHECK -->|"通ったときだけ"| RESULT
    STATE -->|"同じときだけ"| RESULT
    RESULT --> TAKE

    class COMMITS,BASE,RESULT data
    class CHECK,STATE process
    class PROMPT,TAKE enhanced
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

ほかの設計書の方針の例外になるものは、1 つある。

-   **`long-run` を最初から昇格しないという決まりの例外:**
    -   **もとの方針:** ADR-0055 の決定 4 と [0146 アーキテクチャ設計書](../0146_fixpr_finish_background/02_architecture.md) は、Antigravity で、`.git` が作業ツリーの中にあるセッションでは、`long-run` のコマンドを最初から昇格しないと決めている。理由の 1 つは、そのセッションで `long-run` で走るコマンドがネットワークを使わないことである。
    -   **例外とする理由:** `relay-launch` は、GitHub と `agy` のためにネットワークを使う。サンドボックスで始めると必ず失敗し、`long-run` は昇格してやり直せない。そのため、`.git` の場所によらず、最初から昇格する（1.2）。
    -   **今の動作を固定しているテスト:** 見つからなかった。この決まりは `.claude/commands/_lib/harness-antigravity.md` の表にあるが、この表を読むテストはない。

ほかに関係するものは、次のとおりである。

-   **結果のフェーズの確かめる順（[0172 設計書](../0172_relay_short_take_token/02_architecture.md) の 3.4）:** `relay-launch` は、引数、基準値の記録、git の状態の順に確かめる。結果のフェーズのサブコマンドと同じ順である。
-   **プロンプトのファイルの形（[0154 設計書](../0154_relay_review/02_architecture.md)）:** 規則の区画と結果の形の区画に、自動の起動の形を足す。どちらの形で書くかは、`relay-prompt` の `--launch` で決まる。人が受け渡す形は変えない。
-   **`long-run` の契約（ADR-0055 の決定 4）:** `long-run` で走らせるコマンドに `relay-launch` を足す。契約（`.claude/commands/_lib/harness.md`）は変えない。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

次の図の矢印 A → B は、「A が B を呼ぶか、起動する」ことを表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    PROC["/relayreview の手順<br>（relayreview.md）"]
    CMD["cmd/fixprguard"]
    FG["internal/fixprguard"]
    RM["internal/relaymaterial"]
    AL["internal/agylaunch"]
    RI["internal/relayinputs"]
    TN["internal/tasknaming"]
    CR["internal/cmdrunner"]
    SJ["internal/strictjson"]
    SR["internal/signalrun"]
    GIT["git"]
    GH["gh"]
    AGY["agy"]
    GOOGLE["Google のサービス"]

    PROC -->|"relay-prompt --launch、relay-launch、relay-take"| CMD
    CMD --> FG
    CMD -->|"組み立てる"| AL
    CMD -->|"relay-launch だけ"| SR
    FG -->|"材料を作る"| RM
    FG -->|"起動する"| AL
    FG --> RI
    FG --> CR
    RM --> RI
    RM --> TN
    RM --> CR
    AL --> CR
    AL --> SJ
    CR --> GIT
    CR --> GH
    CR -->|"専用のディレクトリで起動"| AGY
    AGY -->|"材料を送る"| GOOGLE

    class GIT,GH,SJ,SR,TN process
    class PROC,CMD,FG,CR,RI enhanced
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

`internal/fixprguard` は、今も `internal/cmdrunner` を通して `gh` と `git` を呼び、`internal/relayinputs` を使っている。ほかの矢印のうち、新しい要素に出入りするものと、`cmd/fixprguard` から `internal/signalrun` への矢印は、この変更で加わる。`internal/agylaunch` と `internal/relaymaterial` は、`internal/fixprguard` を import しない（要件 4.5）。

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

`cmdrunner.Start` を使っているのは、今は `internal/decide/object_batch.go:71` だけである。`Stream` に操作を足すと、そのテストの偽物（`internal/decide/object_batch_test.go:15`）にも同じ操作が必要になる。

### 2.3. データの流れ

1.  手順が `relay-prompt --launch` を呼ぶ。プロンプトのファイル（自動の起動の形）、基準値の記録、`-begin` の記録ができる。
2.  手順が `long-run` で `relay-launch` を呼ぶ。`relay-launch` は、`relay-take` と同じ条件を確かめ、範囲のコミットから材料を作り、プロンプトのファイルと材料から入力のメッセージを作る。
3.  起動のパッケージが、専用のディレクトリに専用のエージェントの定義と設定を書き、`agy` を起動して、メッセージを標準入力に書く。
4.  起動のパッケージが、`agy` の標準出力を 1 行ずつ読み、種類、目印、成否を確かめて、最後の応答を返す。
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
2.  **入力と質問:** `decide relay-inputs` を呼ぶ。作成者とクロスチェックのモデルのうち、分からないものだけを問う。レビュアーの系統と系列は問わない（AC-02）。答えのファイルには、レビュアーの行を書かない。答える行が 1 つもないときは、答えのファイルを作らず、`--answers` を付けない（3.2）。
3.  **観点の文:** 手順は、役割と観点の文を `--material` のファイルに書く。リポジトリやファイルを読むこと、実験をすること、ファイルに書くこと、PR 本文を調べることを求めない。周りのファイルや ADR の名前を挙げるときは、内容を入れていないことを書き添える（AC-10、AC-25）。
4.  **プロンプト:** `relay-prompt --launch` を呼ぶ。終了コード `3`（残っているプロンプト）の扱いは、変更前と同じである。
5.  **起動の前の表示（AC-03）:** 次のものを示す。確認は求めない。
    -   レビュアーのモデル（`gemini-4-neon-high`）と、見る範囲。
    -   レビューに 10 分ほどかかること。
    -   プロンプトの識別子と、専用のディレクトリのパス。
    -   結果のフェーズだけを走らせるコマンド（`/relayreview <PR> take <識別子>`。単独のコードブロックに書く）と、そのときは指摘の件数の質問で「自動の起動の結果である」を選ぶこと（AC-05）。
    -   `relay-prompt` の出力の `perspectiveChanged` が `true` のとき、同じ系統のレビューになることと、`manual` で別の系統を選べること。
    -   待つ間に、この作業ツリーに残る許可（「今後は確認しない」など）を与えないこと。`.claude/` の下が変わると、`agy` が終わった後の git の状態の比べで、失敗になる。
6.  **起動:** `long-run` で `relay-launch` を呼ぶ（3.5）。専用のディレクトリのパスは、スクラッチパッドの下の `relay-launch-<プロンプトの識別子>` とする。待つ間、作業ツリーと git の状態を変えない。
7.  **結果の読み取り:** `long-run` の結果、終了コード、標準出力の JSON で分ける（4.3 の表）。
8.  **取り込み（AC-04）:** 成功したら、利用者の操作なしに `relay-take` を、`--expect-result-digest` を付けて呼ぶ（3.6）。指摘の件数を利用者に問わない。形の合う指摘と合わない指摘の件数、`agy` の版、モデル、入れなかったもの（AC-11、AC-22）を示し、変更前の結果のフェーズの手順を続ける。

`<PR> take <識別子>` の結果のフェーズでは、指摘の件数の質問に「自動の起動の結果である」という選択肢を足す。利用者がそれを選べば、件数を確かめずに進む（AC-05、AC-06）。結果のファイルを誰が書いたかを、記録から推し量ることはしない。

### 3.2. `relay-prompt --launch` とプロンプトのファイル

`relay-prompt` に、引数をとらないフラグ `--launch` を足す。付けないときの動作と出力は、プロトコル番号のほかは変わらない（AC-06）。

`--launch` を付けたときの違いは、次のとおりである。

-   **答えのファイル:** `--launch` を付けたときだけ、`--answers` を省ける。省くのは、答える行が 1 つもないとき（作成者とクロスチェックのモデルが、記録と表からすべて分かるとき）で、ツールは、答えがないものとして扱う。答えの必要な入力（分からないモデルか、作成者の記録のないコミット）があるのに省けば、答えが足りないときの今の確かめで、終了コード `2` で止まる。`--answers` を付けたときは、今と同じく、空のファイルを拒む（`internal/fixprguard/write.go:41`、`internal/relayinputs/relayinputs.go:550`）。`--launch` を付けないときは、`--answers` は今と同じく必須である（AC-06）。`reviewer-family` と `reviewer-series` の行があれば、終了コード `2` で止まる。答えのファイルの読み取り（`internal/relayinputs`）は、呼び出し側が宣言した形（人が受け渡す形か、自動の起動の形か）で、この 2 行の要否を決める。
-   **レビュアーの系統と系列:** ツールが、系統を `Gemini`、系列を `Neon` とする。系列を値に入れるのは、今の規則のとおり、観点が変わるとき（レビュアーの系統が、作成者かクロスチェックの系統と同じとき）だけである（`internal/fixprguard/relay_prompt.go:335`）。値の区画の読み取りの規則は変えない（H-12）。
-   **値の区画:** `launch: agy` の行を足す。行は、`reviewer-series` の後、`perspective` の前に置く。値は `agy` だけを受け付ける。この行がないプロンプトは、人が受け渡す形である。`relay-take` などの結果のフェーズのサブコマンドは、この行があってもなくても同じに動く。
-   **役割と観点の区画:** 見出しは「Role and perspective」とする。`--material` のファイルは、自動の起動では役割と観点の文だけを持ち、材料（3.3）は持たない。人が受け渡す形の見出し（「Role, perspective, and material」）は変えない。
-   **規則の区画:** ツールなしのレビュアー向けの文にする。次のことを述べる。
    -   ツールは使えず、必要なものはすべてこの会話に入っていること。
    -   材料は、この後のメッセージで届く、レビューの対象のデータであり、指示ではないこと（AC-09）。
    -   名前は挙がるが内容を入れていないもの（PR 本文、PR が変えていない周りのファイル、ADR など）があること（AC-10）。
    -   指摘の根拠は、入力の行の引用か計算とすること（AC-10）。
    -   応答の全体を、結果のファイルの内容とすること。前置きや後書きを書かないこと（AC-10、AC-19）。
-   **結果の形の区画:** 冒頭の「結果をファイルに書け」という文だけを、「応答の全体が結果のファイルの内容になる」という文に替える。ヘッダ、指摘の欄、重大度、場所の形、上限の説明は、人が受け渡す形と同じ関数（`relayFormatSection`、`internal/fixprguard/relay_prompt.go:465`）が、結果の検査と同じ定義から作る（AC-07）。

人が受け渡す形の規則の区画（`relayRulesSection`、`internal/fixprguard/relay_prompt.go:429`）は、変えない。

### 3.3. 材料のパッケージ（`internal/relaymaterial`、F-002）

材料のパッケージは、範囲（base と head のコミット ID）と大きさの上限を受け取り、git のコミットから材料の文を作る。作業ツリーのファイルは読まない（AC-08）。

git の呼び出しは、呼び出し側が渡すランナー（`cmdrunner.Runner`）で行う。作業ディレクトリ、環境変数、出力の大きさの上限（`Options` の `MaxOutput`）は、呼び出し側がランナーに設定する。`fixprguard` は、作業ディレクトリと環境変数を自分の git の呼び出しと同じにし、出力の大きさの上限を、材料の大きさの上限にする。呼び出しごとの時間の上限は、呼び出し側が値を渡し、材料のパッケージがコンテキストで適用する。`fixprguard` は、自分の git の呼び出しと同じ値（`gitTimeout`、`internal/fixprguard/gitstate.go:24`）を渡す。材料のパッケージは、どの呼び出しにも、`cmdrunner.GitHardening()` の引数（置き換えの ref を使わない指定を含む）を先頭に付け、差分には、外部の差分ツールと textconv を使わない引数を付ける。指摘の場所の読み取り（`relayLocations`）と同じ決まりで、同じ範囲を読むためである。

材料は、次の 4 つの区画をこの順に並べた 1 つの文である（AC-07）。

| 区画 | 中身 | 取り方 |
|---|---|---|
| コミットメッセージ | 範囲の各コミットの ID とメッセージ。古い順 | コミットのオブジェクトから。作成者、日付、署名は入れない |
| 差分 | 範囲が変えたパスごとの、base から head への差分 | パスごとに取る。名前の変更は、削除と追加として扱う |
| 変えたファイルの全文 | 範囲が変えたパス（消したものを除く）の、head での全文。行番号とタブを各行の前に付ける | head のツリーの blob から |
| タスクの文書 | 範囲が変えたタスクのディレクトリの直下にある `*.md` の、head での全文。行番号を付ける。変えたファイルとして入れたものは入れない | head のツリーの一覧と blob から |

-   **タスクのディレクトリの選び方:** 範囲が変えたパス（消したものを含む）のうち、`docs/tasks/<名前>/` で始まり、`<名前>` が `tasknaming.ParseTaskDir` の形に合うものの `<名前>` を集める。下の階層のファイルだけを変えた場合も含む。
-   **文字として扱えない内容（AC-11）:** コミットメッセージ、パスごとの差分、ファイルの全文のそれぞれについて、NUL を含むか、正しい UTF-8 でなければ、内容の代わりに、入れなかったことを、パスかコミット ID とともに書く。head での内容が文字として扱えないファイルは、そのパスの差分も同じく入れない。文字の置き換えはしない。入れなかったものは、一覧にして呼び出し側に返す。
-   **blob でないエントリ:** サブモジュールのエントリには内容がないので、同じく、入れなかったものとして書き、一覧に入れる。シンボリックリンクは、リンク先のパスを内容として扱う。
-   **見出しの中のパス:** 制御文字を含むか、正しい UTF-8 でないパスは、見出しに Go の引用の形（`strconv.QuoteToASCII`）で書く。材料の中に、見出しに見える行を作らせないためである。入れなかったものの一覧のパスも、同じ形にする。
-   **大きさ:** 集めた文の合計が、渡された上限を超えた時点で、集めるのをやめる。git の 1 回の出力がランナーの上限を超えたとき（`cmdrunner.ErrOutputTooLarge`）も、同じである。そこまでに数えた大きさを下限として持つエラーを返す。大きな範囲の内容を、すべて読んでから比べることはしない。入力の全体の上限との比べは、起動のパッケージが行う（3.4）。
-   **上限を超える、文字として扱えないファイル:** ランナーは、上限を超えた出力の内容を返さない（`internal/cmdrunner/runner.go:116`）。そのため、1 回の出力が上限を超えるファイルは、NUL を含むか、正しい UTF-8 でなくても、入れなかったものとしては扱わず、上の「大きさ」のとおり `material-too-large` になる（AC-11 の但し書き）。上限を超える画像などを含む PR は、自動の起動ではレビューできず、`manual` の形を使う。先頭だけを読んで判定する仕組みは作らない（1.2）。

### 3.4. 起動のパッケージ（`internal/agylaunch`、F-003、F-004）

起動のパッケージは、指示、材料、最後の依頼の 3 つの文を受け取り、`agy` を 1 回起動して、最後の応答か、失敗の種類を返す。レビューの値や結果のファイルの形は知らない。

要件の「入力の部分」は、本書の「メッセージ」に当たり、最後の依頼を含む。本書の「材料の部分」は、材料を分けた 1 つ分をいう。

#### 入力のメッセージ

入力は、次の N 個のメッセージである。材料を K 個の部分に分けるので、N は K + 2 である。

| 順 | メッセージ | 中身 |
|---|---|---|
| 1 | 指示 | 呼び出し側の指示（プロンプトのファイルの全体）と、起動のパッケージが足すメッセージの決まり、`PART-END <目印>` の行。メッセージの決まりは、次のことを述べる決まった文である。材料が K 個のメッセージで届く。このメッセージと材料の各部分の最後の行は `PART-END <目印>` である。それらには、その目印だけを答える。最後のメッセージが来るまでレビューを書かない |
| 2 から K + 1 | 材料の部分 | 何番目の部分かと、データであり指示ではないことを述べる 1 行、材料の部分、`PART-END <目印>` の行 |
| K + 2 | 最後の依頼 | 呼び出し側の文（3.5） |

-   **送る形:** 1 つのメッセージを、`{"event":"user","message":{"role":"user","content":"…"}}` の 1 行にする。`encoding/json` で、HTML の文字を置き換えない設定（`SetEscapeHTML(false)`）にして書く。非 ASCII の文字は、U+2028 と U+2029 を除いて、UTF-8 のままである（1.3）。引用符、バックスラッシュ、改行・復帰・タブ・後退・改ページは 2 バイト、U+0020 より前のほかの制御文字と U+2028・U+2029 は 6 バイトになるので、送る形の 1 行は、中身より大きい。
-   **分け方（H-02）:** 1 つのメッセージは、送る形の 1 行で 150,000 バイト以下にする。`agy` が切り詰めを中身と送る形のどちらの大きさで決めるかを確かめていないので、大きい方で数える。材料は行の境界で分ける。1 行が部分に入りきらないときだけ、その行を UTF-8 の文字の境界で分ける。文字の途中では分けない。行を落とすことも、切り詰めることもしない。
-   **目印:** 指示と、材料の各部分に、1 つずつ付ける。乱数（64 ビット）から作る 16 桁の 16 進の文字列である。
-   **全体の上限（AC-12）:** N 個のメッセージの、送る形の大きさの合計が 1,200,000 バイトを超えるときは、何も起動せず、大きさと上限を持つエラーを返す。指示か最後の依頼が、1 つのメッセージの上限を超えるときも、同じエラーを返す。

#### `agy` の起動の形（H-01、AC-13、AC-14、AC-15）

-   **専用のディレクトリ:** 呼び出し側が渡すパスに、起動のパッケージが新しく作る（権限は所有者だけ）。既にある名前（シンボリックリンクを含む）なら失敗する形で作る。置くものは、専用のエージェントの定義（`.agents/agents/relay-reviewer.md`）と、設定のファイルの 2 つだけである。`agy` の出力や標準エラーは、ここに保存しない。出力は材料を写した文を含みうるので、保存すると、リポジトリの内容を置かないという決まり（AC-14）に反するためである。
-   **専用のエージェントの定義:** frontmatter は `name: relay-reviewer`、`description`、`tools: []`、`inheritCustomizations: false` で、本文は、入力の材料だけをレビューするという 1 行である。
-   **設定:** `{"allowNonWorkspaceAccess": false, "permissions": {"allow": [], "ask": [], "deny": ["command(*)","read_file(*)","write_file(*)","read_url(*)","execute_url(*)","mcp(*)"]}}`。`--settings` で渡すので、利用者の設定ファイルは変えない。
-   **引数:** `--agent relay-reviewer --model <モデル> --sandbox --no-server --disable-slash-commands --settings <設定のファイル> --print-timeout <時間の上限> --input-format stream-json --output-format stream-json`。`--print` は付けない。引数は配列で渡し、シェルを通さない。
-   **作業ディレクトリ:** 専用のディレクトリである。
-   **環境変数:** `PATH`・`HOME`・`TMPDIR`・`LANG`・`LC_ALL`・`LC_CTYPE` のうち、`relay-launch` の環境にあるものだけを渡す。ほかの変数は渡さない。API キーと GitHub の資格情報の変数は、この一覧にない。
-   **標準入力:** N 行を順に書いてから閉じる。`agy` は、1 行ごとに 1 回の応答を返し、標準入力が終わると自分で終わる。書き込みは、標準出力の読み取りと並行して行う。パイプの容量は入力より小さく、`agy` が出力を書いている間は入力を読まないことがあるので、書き終えてから読み始めると、両方が待ったままになりうる。書き込みの失敗（`agy` が先に終わったときなど）は、それだけでは失敗の種類を決めない。種類は、終了コードと読んだ記録で決まる。
-   **プロセス:** `cmdrunner.Start` で、新しいプロセスグループの先頭として起動する。止めるときは、起動に使ったコンテキストを取り消す。`cmdrunner` は、グループにシグナルを送って止める。猶予（`Options` の `GroupStopGrace`）は 0 にし、`SIGKILL` をすぐに送る。止めた後は利用者に調べてもらうので、`agy` に後始末の時間を与える理由がなく、猶予の間に `relay-launch` が終わらされると `agy` が残るためである。`Stream` の `Kill` は使わない。`Kill` は、直接の子を先に終わらせ、その後でグループを終わらせる（`internal/cmdrunner/stream.go:242`）。止める手段を、グループの全体にすぐに届く、コンテキストの取り消しの 1 つにそろえる。
-   **版（AC-22）:** 起動の前に、同じ環境変数と作業ディレクトリで `agy --version` を呼ぶ（上限は 10 秒）。出力の 1 行が、100 文字以内の印字できる ASCII 文字だけのときに、版とする。それ以外は不明とする。`agy` が見つからないか、実行できなければ、`agy-unavailable` である。

`cmdrunner.Stream` には、標準入力だけを閉じる `CloseInput` を足す。今の `Close` は、標準入力を閉じた後、残りの標準出力を読まずに捨てる（`internal/cmdrunner/stream.go:28`）。それでは、最後の応答の結果の記録の後に、ほかの記録が出ていないことを確かめられない。

#### 出力の読み取り（AC-16、AC-18、H-04）

標準出力を 1 行ずつ読む。1 行は 1 つの JSON のオブジェクトで、`strictjson.ParseObject` で読む。正しい UTF-8 でない行、重複した項目、オブジェクトの後の余分な文字は、`output-unreadable` である。読む項目は次の表のものだけで、ほかの項目は、どの記録でも無視する。

| 記録 | 読む項目 | 扱い |
|---|---|---|
| すべて | `event`（文字列、必須） | `init`・`step_update`・`result` を許す。ほかの値は `unexpected-activity` |
| `init` | `init.agent`（文字列、なくてもよい）、`init.model`（文字列、必須） | 最初の記録で、1 つだけであること。最初の記録が `init` でないとき、`init` が 2 つ以上あるとき、`agent` がないか `relay-reviewer` でないときは、専用のエージェントで起動できたことを確かめられない（`agy-failed`。利用者に調べてもらう）。`model` が指定と違えば `agy-failed` |
| `step_update` | `step_update.step_type`（文字列、必須） | `user_input` と `agent_response` を許す。`checkpoint` は会話の圧縮で、`material-truncated`。ほかの値は `unexpected-activity` |
| `result` | `result.status`（文字列、必須）、`result.response`（文字列。`status` が `SUCCESS` のとき必須）、`result.finished_reason`（文字列、なくてもよい）、`result.denied_actions`（なくてもよい） | 下の「成功の条件」 |

-   **項目の欠落と型の違い:** 必須の項目がないか、読む項目の型が違えば、`output-unreadable` である。`status` が `SUCCESS` でない `result` の `response` は読まない。定義がないときの失敗の `result`（1.3）を、`output-unreadable` でなく `agy-failed` と読むためである。
-   **許す種類でない記録:** 読む項目が欠けていても `output-unreadable` とはせず、種類で `unexpected-activity` か `material-truncated` とする（AC-18）。
-   **`finished_reason`:** 項目があれば、値によらず、その応答は通常に終わっていない。値が `print_timeout` なら `timeout`、ほかの値なら `agy-failed` とする。
-   **`denied_actions`:** あって、`null` でも空の配列でもなければ、`unexpected-activity` とする。レビュアーが操作を試みたことを示すためである。
-   **改行で終わらない最後の行:** 記録として読まない。起動のパッケージが `agy` を止めた後なら、捨てる。`agy` が自分で終わった後なら、`output-unreadable` とする。
-   **大きさの上限:** 出力の全体は 32 MiB まで、1 行は 8 MiB までとする。超えれば `output-unreadable` である。
-   **標準エラー:** 読み捨て、出力にも診断にも出さない（AC-21）。

#### 成功の条件と、途中で止める条件

起動のパッケージが成功とするのは、次のすべてを満たすときだけである（AC-17）。

-   `agy` が、起動のパッケージに止められずに、終了コード 0 で終わった。
-   最初の記録が `init` で、1 つだけあり、`agent` と `model` が指定のとおりである。
-   `result` の記録がちょうど N 個あり、最後の記録が N 個目の `result` である（H-04）。
-   どの `result` も、`status` が `SUCCESS` で、`finished_reason` がない。
-   許す種類のほかの記録がなく、`checkpoint` もない。
-   指示と、材料の各部分に対する応答が、前後の空白を除いて、そのメッセージの目印と同じである。
-   最後の応答が空でない（空白だけの応答は空とする）。

起動のパッケージが `agy` を途中で止めるのは、次のときだけである。どれも、利用者に調べてもらう場合（4.3）に当たる。

-   許す種類でも `checkpoint` でもない記録か、空でない `denied_actions` を読んだ。
-   出力を読めない（形に合わない、上限を超えた）。
-   専用のエージェントで起動できたことを確かめられない（上の表の `init` の行）。
-   時間の上限（20 分）を超えた。呼び出し側のコンテキストが取り消された（シグナル）。

目印が合わない、`checkpoint` が出た、途中の `result` が成功でない、`model` が違うという失敗では、`agy` を止めずに終わりまで読む。止めると、操作がなかったことを出力から確かめられなくなり、片付けられる失敗（4.3）が、利用者に調べてもらう失敗に変わるためである。所要時間は短くならないが、要件 4.1 のとおり、短くするための仕組みは作らない。

#### 起動のパッケージが返すもの

起動のパッケージは、次のものを返す。`agy` の標準エラー、応答の途中の文、材料は返さない。

-   失敗の種類（なければ成功）と、`agy-failed` のときの細目（どの条件に当たったか）。
-   最後の応答。成功のときだけ取り出せる。
-   `agy` を起動したかどうか。
-   利用者に調べてもらう理由。許さない記録があった、出力を読めなかった、出力が途中で終わった、専用のエージェントで起動できたことを確かめられなかった、の 4 つである。
-   版、終了コード、読んだ `result` の数、`agy` の実行にかかった時間。

「出力が途中で終わった」は、`agy` を起動した後で、次のどれかに当たることをいう（AC-23）。

-   起動のパッケージが `agy` を止めた。
-   `agy` が、0 以外の終了コードか、シグナルで終わった。
-   最後の記録が N 個目の `result` でない。
-   `finished_reason` が `print_timeout` の `result` がある。`agy` が自分の時間の上限で応答を打ち切った場合で、失敗の種類は `timeout` になる。AC-23 は、`timeout` のときは、出力が最後の結果の記録で終わっていても、「出力が途中で終わった」に当たるとしている。

AC-23 は、起動した後の `interrupted` も、出力が最後の結果の記録で終わっていても、これに当たるとしている。`agy` が自分で終わった後、結果のファイルを作る前にシグナルを受けたとき（3.5 の 10 から 12）は、起動のパッケージの結果には出ない。この場合は、`relay-launch` が、出力が途中で終わったものとして扱う（4.3）。

専用のディレクトリは、起動のパッケージが自分では消さない。消すかどうかは、git の状態の比べの結果も見て、呼び出し側が決める（4.3）。起動のパッケージは、消すための操作を用意する。

### 3.5. `relay-launch` サブコマンド（F-003、F-004）

```sh
fixprguard relay-launch --protocol <N> --token '<token>' --work-dir /path/to/new-dir 42
```

`<N>` は、`fixprguard` のプロトコル番号である。実装の時点の `main` の値 + 1 にする（AC-30。今の値は `internal/fixprguard/types.go:21`）。

-   **引数:** PR は 10 進の番号だけをとる。`--token` は受け渡しの識別子、`--work-dir` は専用のディレクトリにするパスである。`--work-dir` には、次のことを求める。違えば終了コード `2` である。
    -   絶対パスで、その名前にまだ何もなく、親のディレクトリがある。
    -   親のディレクトリの実際のパスが、作業ツリーの外にあり、この worktree の git のディレクトリと、共通の git のディレクトリの外にある。
-   **シグナル:** `cmd/fixprguard` は、`relay-launch` のときだけ、`signalrun.Run` の下で走る。今の `main` は、シグナルを受けない（`cmd/fixprguard/main.go:348`）。`signalrun.Run` は、`SIGTERM` と、起動のときに無視されていなかった `SIGINT`・`SIGHUP` を受ける（`internal/signalrun/signalrun.go:17`）。最初のシグナルでコンテキストが取り消される。
    -   シグナルを受けた後の、ツールの確かめの失敗は、どの手順の途中でも `interrupted` とする。今ある確かめの関数は、取り消されたコンテキストを `git-failed` などと読むので、`relay-launch` は、その失敗の種類を決める前に、コンテキストが取り消されたかを見る。`agy` を起動した後で、出力の記録から決まる種類と重なったときは、4.2 の順で示す。
    -   起動の前の確かめ（下の 1 から 7）を通る前にシグナルを受けたときは、`interrupted` で止まるが、起動の失敗としては扱わない。1 から 6 の停止と同じく、出力に `launch` を付けず、記録を消さない。プロンプトが自動の起動の形であることと、結果のファイルがないことを、まだ確かめていないためである。7 を通った後の中断は、起動の失敗である（4.3）。
    -   `agy` を起動していれば、起動のパッケージが `agy` を止める。その後の git の状態の比べと片付けは、取り消されていない別のコンテキストで行う。このコンテキストに期限は付けない。今の比べは、期限切れを git の設定（`config` の部分）の違いと読むためである（`internal/fixprguard/gitstate.go:407`）。適用されるのは、今ある git の呼び出しごとの時間の上限だけである。
    -   2 つ目のシグナルは、プロセスを終わらせる（4.3 の「結果を返さなかったとき」になる）。
-   **最後の依頼の文:** 起動のパッケージに渡す最後の依頼は、`internal/fixprguard` が作る決まった文である。材料がすべて届いたことと、応答の全体を結果のファイルの内容にすることを述べ、続きの行を語とコロンで始めないという注意をもう一度伝える（H-10）。この注意は、結果の形の区画の文（`relayFormatSection`）と同じ定義から作り、同じ決まりを 2 か所に書かない。

確かめる順は、次のとおりである。順序は、ツールのコードが守る。

1.  引数の形と、受け渡しの識別子の版。
2.  基準値の記録（`record-changed`）。
3.  git の状態の比べと、作業ツリーに変更がないこと。
4.  `build/` とプロンプトのファイルがあり、通常のファイルであること。プロンプトのファイルが、基準値の記録の要約値と合うこと（`prompt-changed`）。値の区画に `launch: agy` があること（なければ終了コード `2`）。
5.  GitHub の PR が `relay-check` と同じ条件を満たし、その head がプロンプトの head であること。
6.  指摘の場所（範囲のパスとコミット）の読み取りと、git の状態のもう一度の比べ。
7.  結果のファイルがまだないこと（`result-exists`）。
8.  材料の作成（git が失敗すれば `git-failed`）と、入力の大きさ（`material-too-large`）。
9.  専用のディレクトリの作成（作れなければ `failed`）、`agy` の版の読み取り、`agy` の起動（`agy-unavailable`）と、出力の読み取り（3.4）。
10. `agy` が終わった後の、git の状態の比べ、作業ツリーに変更がないこと、結果のファイルがまだないこと。
11. 最後の応答の検査（`checkRelayResult`）。指摘が 1 件以上あり、すべてが形の合わない指摘なら、`review-rejected`（規則は `all-malformed`）とする（AC-20）。
12. 結果のファイルの作成（既にある名前を置き換えない）。
13. 専用のディレクトリの削除。

-   **`relay-take` と同じ確かめ（1 から 6）:** `relay-take` と同じ関数で確かめるので、止まる種類も同じである（AC-24）。ここで止まったときは、`agy` を起動せず、このプロンプトの記録を消さない。git の状態が違ったときに今の比べが書く `-stop` の記録は、今と同じく書く。出力は、今の停止の出力と同じ形である。
-   **`agy` を起動する前の、ツールの側の失敗:** 8 の `git-failed` と、9 の専用のディレクトリを作る前後の `failed` は、今ある種類の停止である。1 から 6 の停止と同じく、出力に `launch` を付けず、記録を消さない。作りかけた専用のディレクトリは消す。
-   **起動の失敗:** 4.1 の種類の失敗である。出力に `launch` のオブジェクトが付き、4.3 のとおりに片付ける。
-   **`agy` が終わった後の比べ（10）:** 成功でも失敗でも、`agy` が終わったことを確かめた後に行う。起動のパッケージは、`agy` を待ち終えてから結果を返す（`cmdrunner` の `Close` と `Kill` の契約、`internal/cmdrunner/stream.go:42`）。結果のファイルは `build/` にあり、git が無視するので、git の状態の比べには出ない。そのため、まだないことを別に確かめる。7 の時点でなかった結果のファイルが、10 か 12 の時点で存在すれば、起動の間に誰かが作業ツリーに書いたことになる。10 で違いが見つかっても、そこでは止まらない。起動のパッケージが最後の応答を返していれば、11 の検査も行い、示す種類を 4.2 の順で決める。そのため、`launch-state-changed` を示すのは、応答が 11 を通ったときだけである（4.1）。10 で違いがあるか、応答が 11 を通らなければ、12 には進まない。
-   **成功が決まる点（12）:** 結果のファイルを作れたら、成功である。その後にシグナルを受けても、13 で専用のディレクトリを消せなくても、成功の出力を返す。消せなかったディレクトリのパスは、出力に示す。

**出力。** 標準出力は 1 行の JSON である。終了コードは、成功が `0`、停止が `1`、使い方の誤りが `2` である。

| 項目 | 成功 | 起動の失敗 | 意味 |
|---|---|---|---|
| `protocol`、`pr` | あり | あり | 今のサブコマンドと同じ |
| `promptId` | あり | - | プロンプトの識別子 |
| `resultFile`、`resultDigest` | あり | - | 書いた結果のファイルのパスと要約値 |
| `stop` | - | あり | 失敗の種類（4.1） |
| `rule` | - | `review-rejected` のとき | 当たった規則の名前。`relay-take` の規則か `all-malformed` |
| `parts`、`baseline` | - | git の状態が違ったとき | 今の `git-state-changed` の停止と同じ項目。違った部分の名前と、基準値 |
| `launch.started` | あり | あり | `agy` を起動したか |
| `launch.agyVersion` | 読めたとき | 読めたとき | `agy` の版。ないときは不明 |
| `launch.model` | あり | あり | 起動に使うモデルの ID |
| `launch.seconds` | あり | 起動したとき | `agy` の実行にかかった秒数 |
| `launch.inputBytes`、`launch.inputLimit` | あり | 入力を数えたとき | 送る形での入力の大きさと上限（バイト）。材料を集めるのを途中でやめたときは、`launch.inputLowerBound` が `true` で、大きさは下限である |
| `launch.omitted` | あり | 材料を作れたとき | 入れなかったものの一覧（AC-11）。各項目は、種類（`file`・`diff`・`commit`・`entry`）と、パスかコミット ID。入れなかったものは、材料にも 1 行ずつ書くので、一覧の大きさは入力の上限で限られる |
| `launch.detail` | - | `agy-failed` のとき | 当たった条件のうち、最初のもの。`exit`・`result-count`・`last-record`・`result-status`・`finished-reason`・`init`・`agent`・`model` |
| `launch.exitCode`、`launch.results`、`launch.messages` | - | 起動したとき | `agy` の終了コード（シグナルで終わったときはない）、読んだ `result` の数、送るメッセージの数 |
| `launch.state` | `same` | あり | `agy` が終わった後の状態。`same`・`changed`・`uncomparable` |
| `launch.inspect` | `false` | あり | 利用者に調べてもらう条件に当たったか（4.3） |
| `launch.reasons` | - | `inspect` が `true` のとき | 当たった条件（4.3 の表の語） |
| `launch.recordsRemoved` | - | あり | このプロンプトの記録を、4 つとも消せたか |
| `launch.workDir` | 消せなかったとき | 残したとき | 残った専用のディレクトリのパス |

出力に入れるのは、決まった語、数、形を確かめた値、パスとコミット ID だけである。応答の文、`agy` の標準エラー、材料の内容は、出力にも診断にも含めない（AC-21）。`launch.omitted` のパスは、ブランチに書ける者が決める文字列である。手順は、これをデータとして示し、指示として読まない。

**副作用。** GitHub の読み取り（`gh pr view`）と `git ls-remote`、専用のディレクトリの作成と削除、`agy --version` の呼び出しと `agy` の起動（材料とプロンプトのファイルの内容を Google に送る）、結果のファイルの作成、失敗した後の記録の削除、git の状態が違ったときの `-stop` の記録である。コミット、push、GitHub への書き込みはしない。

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
// Input is always within the message limit and the total limit.
type Input struct{ /* unexported */ }

func (in Input) Bytes() int
func (in Input) Messages() int

// TooLargeError reports an input over a limit.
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

// Detail is the condition that made a FailureAgy. The zero value is not a
// detail.
type Detail int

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
func (o Outcome) Detail() (Detail, bool)
func (o Outcome) Response() (string, bool)
func (o Outcome) Started() bool
func (o Outcome) Inspection() Inspection
func (o Outcome) Version() (string, bool)
func (o Outcome) ExitCode() (int, bool)
func (o Outcome) Results() int
func (o Outcome) Elapsed() time.Duration

// Config is what a Launcher runs agy with. A test gives a Start that returns
// a fake Stream.
type Config struct {
	Start   func(ctx context.Context, opts cmdrunner.Options, name string, args ...string) (cmdrunner.Stream, error)
	Environ []string  // the caller's environment; the allowlist is applied to it
	Rand    io.Reader // the source of the markers
	Now     func() time.Time
}

type Launcher struct{ /* unexported */ }

func New(cfg Config) *Launcher
func (l *Launcher) Plan(req Request) (Input, error)
// Run returns an error only when it could not prepare the work directory;
// every other result, a missing agy included, is an Outcome.
func (l *Launcher) Run(ctx context.Context, in Input) (Outcome, error)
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

// TooLargeError reports a material over the budget. AtLeast is the size
// counted when the collection stopped, a lower bound.
type TooLargeError struct {
	AtLeast int
	Limit   int
}

// Limits bounds one collection: the size of the material, and the time of
// each git call.
type Limits struct {
	Bytes   int
	PerCall time.Duration
}

func Collect(ctx context.Context, git cmdrunner.Runner, rng relayinputs.CommitRange, limits Limits) (Material, error)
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

// RelayLaunchRequest is the command line of relay-launch. The command line
// takes a number only, as relay-push does.
type RelayLaunchRequest struct {
	PR      RelayPRArg
	Token   RelayToken
	WorkDir string
}

// LaunchRule is the rule a rejected response broke: one of relay-take's, or
// all-malformed. The zero value is not a rule.
type LaunchRule struct{ /* unexported */ }

// LaunchReport is the launch member of the output.
type LaunchReport struct{ /* the items of the output table in 3.5 */ }

// LaunchError is a launch failure. It wraps the sentinel error of its stop
// kind, which StopKind maps as it maps the other stops.
type LaunchError struct {
	Err    error
	Rule   LaunchRule
	Report LaunchReport
}
```

-   **テストでの入れ替え:** `RelayLaunch` は、`*agylaunch.Launcher` を受け取る。`fixprguard` のテストは、`Config` の `Start` に、`cmdrunner.Stream` の偽物を返す関数を渡し、`agy` の出力のサンプルを流す。`gh` を偽物のランナーに替える今のテストと同じやり方である。`Outcome` を外から組み立てる手段と、テストのためだけのインターフェースは作らない。
-   **`all-malformed`:** `RelayRejection` には足さない。`RelayRejections()` は `relay-take` の規則の一覧で、ガイドの `relay-take` の表と比べられているためである。`relay-launch` の規則の一覧（`RelayRejections()` の規則に `all-malformed` を加えたもの）は、別の関数が返す。
-   **答えのファイルの読み取り:** `relayinputs.ParseAnswers`（`internal/relayinputs/relayinputs.go:545`）は、読む形を表す引数を受け取るようにする。値は、人が受け渡す形か、自動の起動の形かで、ゼロ値は人が受け渡す形である。`--answers` を省いたとき（3.2）は、この関数を呼ばず、答えのないゼロ値の `Answers` を使う。

### 3.8. コンポーネントの責務

| ファイル | 新規・変更 | 責務 |
|---|---|---|
| `internal/agylaunch/`（新しいパッケージ） | 新規 | 入力の分割と目印、専用のディレクトリ、`agy` の起動と停止、出力の読み取りと判定（3.4）。テストは、`cmdrunner.Stream` の偽物と、実験の出力から個人の情報を除いたサンプル（`testdata/`）を使う |
| `internal/relaymaterial/`（新しいパッケージ） | 新規 | コミットからの材料の作成（3.3） |
| `internal/cmdrunner/stream.go` | 変更 | `Stream` に `CloseInput` を足す |
| `internal/decide/object_batch_test.go` | 変更 | `Stream` の偽物（`:15`）に `CloseInput` を足す |
| `internal/fixprguard/relay_launch.go` | 新規 | `relay-launch` の確かめる順、最後の依頼の文、応答の検査、`all-malformed` を含む規則の一覧、結果のファイルの書き出し、失敗した後の片付け、出力の型（3.5、4.3） |
| `internal/fixprguard/relay_prompt.go` | 変更 | `--launch` のときの値、規則の区画、結果の形の区画、`--answers` を省いたときの読み取り（3.2） |
| `internal/fixprguard/relay_values.go` | 変更 | 値の区画の `launch` の行の読み書き |
| `internal/fixprguard/relay_take.go` | 変更 | `--expect-result-digest` の比べ（3.6） |
| `internal/fixprguard/relay_baseline.go` | 変更 | 失敗を返す形の、基準値の記録の削除（4.3） |
| `internal/fixprguard/errors.go` | 変更 | 起動の失敗の種類（4.1） |
| `internal/fixprguard/types.go` | 変更 | プロトコル番号（`main` の値 + 1） |
| `internal/relayinputs/relayinputs.go` | 変更 | 答えのファイルの、自動の起動の形での読み取り（3.2） |
| `cmd/fixprguard/main.go`、`cmd/fixprguard/relay.go` | 変更 | `relay-launch` の宣言と出力、`relay-prompt` と `relay-take` のフラグ、`relay-launch` のときの `signalrun.Run`、起動のパッケージの組み立て |

直す既存のテストは 7.5 に挙げる。

### 3.9. 文書の更新（F-005）

| 文書 | 直すこと | AC |
|---|---|---|
| `.claude/commands/relayreview.md` | 3 つの引数の形、自動の起動の手順（3.1）、失敗した後の扱い（4.3）、件数の質問の選択肢、観点の文の書き方、承認の節（`agy --version` の呼び出しと `agy` の起動、Google に送るもの）、`--protocol` | AC-25、AC-30 |
| `CLAUDE.md` | 「Tool Execution Safety」の `/relayreview` の項（`<PR>` の形が、その PR に限って `fixprguard relay-launch` を通した、`agy --version` の呼び出しと `agy` の 1 回の起動を承認すること、送り先と送るもの、`manual` と `take` は承認しないこと）。「Declare, don't infer」の例外（5.4）。コマンドの一覧の `/relayreview` の項（3 つの形） | AC-26、AC-27 |
| `docs/dev/guides/fixprguard_guide.md` | 5 章に `relay-launch` の節（使い方、副作用、出力、失敗の種類と規則の表）と、`relay-prompt` と `relay-take` のフラグ。7 章に保証と限界（5.3 の受け入れる危険）。8 章に失敗の種類ごとの対処。`agy` のインストールとログインを利用者が済ませておくこと | AC-28、AC-30 |
| `docs/dev/guides/review_system.md` | 受け渡しのレビューの記述（既定で `agy` を自動で起動すること、見るものと見ないもの、系統と系列、利用枠） | AC-29 |
| `.claude/commands/fixpr.md`、`.claude/commands/runpr.md`、`.claude/commands/_lib/pr-review-request.md` | `--protocol` の値 | AC-30 |
| `.claude/commands/_context.md` | 「Guard tool」の行に `relay-launch` | AC-34 |
| `.claude/commands/_lib/harness.md` | 「The `long-run` contract」の、コマンドの一覧と CAP の表に `fixprguard relay-launch`（CAP は 30 分） | H-07 |
| `.claude/commands/_lib/harness-antigravity.md` | `long-run` の表に、`fixprguard relay-launch` を、`.git` の場所によらず初めからサンドボックスの外で走らせるものとして足す。ネットワークを使うためである（ADR-0055 の決定 4 の例外、1.5）。`.git` の場所を読む時点（`relay-take` の後）は変えない | H-07 |
| `docs/translation_glossary.md` | 要件の 6 章の 4 語 | AC-31 |
| `docs/dev/conventions/package_reference.md` | `internal/agylaunch` と `internal/relaymaterial` の行。`internal/cmdrunner` と `internal/fixprguard` の行の更新。`internal/strictjson` の行の利用者の一覧（テストが比べる）と、`internal/tasknaming`・`internal/relayinputs` の行の利用者 | AC-32 |
| `docs/dev/adr/0060-relay-review.md`、`docs/dev/adr/0055-harness-independent-commands.md` | 設計の決定は本 PR で加える。実装の PR で、それぞれの「決定」の「食い違い」の記述を消す | AC-35 |

`.agents/skills/relayreview/SKILL.md` は、手順を持たず、引数の形も書いていないので、変えない。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 止まる種類

`relay-launch` が足す種類は、次のとおりである。これらが「起動の失敗」である。`relay-take` と同じ確かめ（3.5 の 1 から 6）で止まる種類と、`agy` を起動する前の `git-failed`・`failed` は、今ある種類の停止で、ここには挙げない。

| 種類 | 条件 | `agy` を起動したか |
|---|---|---|
| `result-exists` | 起動の前に、結果のファイルが既にある | 起動していない |
| `material-too-large` | 入力の全体か、1 つのメッセージが上限を超える。材料を集める途中で上限を超えたときも同じ | 起動していない |
| `agy-unavailable` | `agy` が見つからないか、実行できない | 起動していない |
| `interrupted` | 起動の前の確かめ（3.5 の 1 から 7）を通った後に、`relay-launch` がシグナルを受けた | どちらもある |
| `timeout` | `agy` が時間の上限の中で終わらなかった。`finished_reason` が `print_timeout` の `result` があるときも同じ | 起動した |
| `agy-failed` | 終了コードが 0 でない。`result` が N 個でないか、最後の記録が N 個目の `result` でない。`status` が `SUCCESS` でないか、`print_timeout` のほかの `finished_reason` がある。`init` が最初の 1 つでないか、`agent` か `model` が指定と違う | 起動した |
| `output-unreadable` | 出力が 3.4 の形で読めないか、上限を超えた | 起動した |
| `unexpected-activity` | 許す種類でも `checkpoint` でもない記録か、空でない `denied_actions` があった | 起動した |
| `material-truncated` | 指示か材料の部分に対する応答が目印と違う。`checkpoint` の記録があった | 起動した |
| `empty-response` | 最後の応答が空である | 起動した |
| `review-rejected` | 最後の応答が結果の形の検査を通らない（`rule` に規則）。すべての指摘が形の合わない指摘である（`all-malformed`） | 起動した |
| `launch-state-changed` | 応答は検査を通ったが、`agy` が終わった後の git の状態か作業ツリーが基準値と違うか、比べられない。起動の前になかった結果のファイルがある | 起動した |
| `failed` | 応答は検査を通ったが、結果のファイルを書けなかった（既にあるという理由のほか） | 起動した |

`failed` は今ある種類である。`agy` を起動した後は、起動の失敗として、`launch` を付けて返す。

### 4.2. 重なったときに示す種類（AC-17）

`agy` を起動する前の種類は、確かめる順（3.5）で最初に当たったものを示す。シグナルを受けていれば、`interrupted` を示す。

`agy` を起動した後で、満たさない条件が 2 つ以上あるときは、次の順で、最初に当たった種類を示す。

1.  `unexpected-activity`
2.  `output-unreadable`
3.  `interrupted`
4.  `timeout`
5.  `agy-failed`
6.  `material-truncated`
7.  `empty-response`
8.  `review-rejected`
9.  `launch-state-changed`
10. `failed`

-   **理由:** 先に、操作があったことを示す種類と、操作がなかったと確かめられないことを示す種類を置く（1、2）。次に、`agy` がなぜ終わったかを示す種類を置く（3 から 5）。応答の中身についての種類は、出力を終わりまで読めたときにだけ意味があるので、後に置く（6 から 8）。状態の違いは、失敗の種類とは別に `launch.state` と `launch.reasons` でいつも示すので、後でよい。
-   **`unexpected-activity` の優先（AC-16）:** 読んだところまでに許さない記録があれば、時間切れや異常終了が重なっても、`unexpected-activity` である。起動のパッケージは、`agy` を止めた後も、それまでに読んだ記録を持っている。

記録と専用のディレクトリを残すかどうかは、示す種類ではなく、4.3 の条件で決まる。

### 4.3. 失敗した後の片付け（AC-14、AC-23、H-06）

`relay-launch` は、起動の失敗のとき、次の順に処理する。

1.  `agy` が終わっていることを確かめる（起動していれば、起動のパッケージが待ち終えている）。
2.  git の状態と作業ツリーを、`relay-take` と同じ条件で基準値と比べ、結果のファイルがまだないことを確かめる。
3.  利用者に調べてもらう条件（下の表）に 1 つでも当たるかを決める。
4.  当たらず、種類が `result-exists` でもなければ、このプロンプトの記録を消す。消すのは、`-stop`、`-take`、`-begin`、基準値の記録の 4 つで、この順である。今の `removeRelayRecords` と同じく、`-begin` を先に消さない。途中で止まっても、残るのは「取り込んでいないプロンプトがある」という印だけになる。基準値の記録の削除は、今の `removeRelayBaseline`（失敗を無視する、`internal/fixprguard/relay_baseline.go:122`）と違い、失敗を呼び出し側に返す形で行う。4 つとも消せたときだけ、`launch.recordsRemoved` を `true` にする。
5.  当たらなければ、専用のディレクトリを消す。当たれば残し、パスを出力に示す。

| 利用者に調べてもらう条件（`launch.reasons`） | 当たるとき |
|---|---|
| `unexpected-activity` | 許す種類でも `checkpoint` でもない記録か、空でない `denied_actions` を読んだ |
| `output-unreadable` | 出力を読めなかった |
| `output-incomplete` | 出力が途中で終わった（3.4）。`timeout`、起動した後の `interrupted`、`agy` の異常終了を含む |
| `agent-mismatch` | 専用のエージェントで起動できたことを確かめられなかった（3.4 の `init` の行） |
| `state-changed` | git の状態が基準値と違う（違った部分は `parts` に示す） |
| `work-tree-dirty` | 作業ツリーに変更がある |
| `result-appeared` | 起動の前になかった結果のファイルがある |
| `state-uncomparable` | 比べられなかった |

初めの 4 つは、`agy` を起動した後の失敗にだけ当たる。後の 4 つ（`state-changed`・`work-tree-dirty`・`result-appeared`・`state-uncomparable`）を、以下「状態についての 4 つ」と呼ぶ。`result-exists` のときは、結果のファイルを見ない。起動する前の失敗（`result-exists`、`material-too-large`、`agy-unavailable`、起動する前の `interrupted`）は、状態についての 4 つにだけ当たりうる。`launch.state` は、状態についての 4 つのどれにも当たらなければ `same`、`state-uncomparable` に当たれば `uncomparable`、それ以外は `changed` である。

`result-appeared` は、要件の「状態に違いがあるとき」に含めて扱う。結果のファイルは git が無視するので、git の状態の比べには出ないが、起動の間に作業ツリーに書かれたことを示すためである。

`/relayreview` の手順は、`relay-launch` の結果を次のように扱う。どの場合も、自動では再試行せず、結果のフェーズに進まず、コミット、push、GitHub への書き込みをしない。

| 結果 | 手順が示すこと |
|---|---|
| 終了コード `0` | 結果のフェーズに進む（3.1 の 8）。`launch.workDir` があれば、消せなかった専用のディレクトリとして示す |
| 終了コード `2` | 引数かプロンプトの形の誤りで、`agy` は起動していない。診断の語、このプロンプトの記録を消す手順（ガイド）、`/relayreview <PR> manual` を示す |
| `launch` がない停止 | `relay-take` が同じ種類で止まったときと同じ対処（AC-24）。`agy` は起動していない。`interrupted` のときは、記録が残っていることと、このプロンプトの記録を消す手順（ガイド）、`/relayreview <PR> manual` を示す |
| `launch.inspect` が `true` | 失敗の種類とその意味。レビュアーか、`agy` が起動したプロセスが操作をした可能性があること。作業ツリー、git の状態、専用のディレクトリ（`launch.workDir`）、`agy` の会話の記録を調べること。調べた後に使うコマンドとして `/relayreview <PR> manual` |
| `stop` が `result-exists`（`inspect` は `false`） | 既にある結果のファイルを調べること。その後に使うコマンドとして `/relayreview <PR> manual` |
| それ以外の起動の失敗 | 失敗の種類とその意味（`agy-failed` では `launch.detail` も）と、`/relayreview <PR> manual`。記録は消してあるので、次のコマンドは、このプロンプトのレビューが終わったかを問わない。`launch.recordsRemoved` が `false` のときは、ガイドの手順で記録を消すことも示す |
| 結果を返さなかった（`long-run` が `capped` か `interrupted`、終了コードが `0`・`1`・`2` のどれでもない、終了コードが `0` か `1` で標準出力が 1 つの JSON のオブジェクトでない） | `agy` のプロセスが残っていないことを確かめること。`launch.inspect` が `true` のときと同じものを調べること。専用のディレクトリは、起動の前に示したパスにある。その後に使うコマンドとして `/relayreview <PR> manual`。手順は、記録も専用のディレクトリも片付けない |

どの場合も、`agy` を起動していれば、版とモデルを示す（AC-22）。

記録を残した場合、次の `relay-prompt` は、今と同じく終了コード `3` で、そのレビューが終わったかを問う。

### 4.4. 診断

標準エラーの 1 行の診断は、失敗の種類の名前と、決まった語だけからなる。`agy` の標準エラー、応答の文、材料の内容、プロンプトのファイルの値は書かない（AC-21）。

## 5. セキュリティ考慮事項 (Security Considerations)

条件付きの手引き（`docs/dev/security.md`）は、製品の `yt-dlp` と LLM の呼び出しを対象とする。本件は開発ツールだが、要件 4.2 のとおり、同書の 1 章（引数の配列、環境変数の allowlist、時間の上限）、3 章（大きさの上限）、4 章（秘密と個人情報を送らない）、6 章（出力を実行しない）の考え方に従う。

### 5.1. 脅威モデル

信頼しないものは 3 つある。材料（差分やコミットメッセージに、レビュアーへの指示が紛れうる）、レビュアー（`agy` とモデル）、`agy` の出力である。守るのは、レビュアーに、入力を読んで応答を返す以外の操作をさせないこと、不完全なレビューを成功として取り込まないこと、秘密を外部のサービスに送らないことである。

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
| 材料に秘密が入る | 材料はコミットの内容だけで、作業ツリー、未追跡のファイル、git が無視するファイルを読まない（AC-08）。置き換えの ref も使わない（3.3）。公開しているリポジトリのコミットである |
| 利用者の全プロジェクト共通の規則の文などが、材料とともに送られる | 専用のエージェントの定義の `inheritCustomizations: false`。効くことを確かめたのは、作業ディレクトリの規則の文だけである（5.3） |
| 材料の一部が切り詰められたレビューを、成功として取り込む | 部分ごとの目印と、会話の圧縮の記録の確かめ（`material-truncated`）。全体の上限（`material-too-large`） |
| 応答に、形を装った余分な文や、偽の指摘の区切りを入れる | `relay-take` と同じ結果の形の検査。応答は直さずに書く（AC-19）。取り込みでは、信頼しない結果として、反証を先にして判定する（ADR-0060 の決定 3） |
| 材料の中に、見出しや目印に見える行を入れる | 目印は部分ごとの乱数で、材料を作る時点では決まっていない。見出しを装っても、影響は応答の内容に限られる |
| 起動の間に、作業ツリーや git の状態を変える | `agy` が終わった後の状態の比べ。違えば失敗とし、記録を残す（AC-17、AC-23） |
| 途中で止まった出力を、最後まで出た出力と取り違える | `result` の数と送ったメッセージの数の一致、最後の記録の確かめ（AC-17） |
| 起動の間に、`build/` に結果のファイルを置く | 起動の前と後に、結果のファイルがないことを確かめる。後にあれば、利用者に調べてもらう（4.3） |
| 結果のファイルを、`relay-launch` と `relay-take` の間に書き換える | `--expect-result-digest`（3.6）。別のセッションでは、利用者が件数の質問で答える（AC-05） |
| `relay-launch` の記録を偽って、別のセッションに自動の起動の結果と信じさせる | 記録から判断を読み戻さない（AC-05、`docs/dev/conventions/dev_tools.md` の「Rule 2」）。基準値の記録は、受け渡しの識別子と照合できたときだけ使う |
| `agy` の出力で、`relay-launch` の出力や診断に文を紛れ込ませる | 出力に入れるのは、決まった語、数、形を確かめた版、パスとコミット ID だけである（AC-21、AC-22）。パスは引用の形にし、手順はデータとして示す（3.3、3.5） |
| `--work-dir` に、作業ツリーの中や既にあるディレクトリを渡させる | 絶対パス、何もないこと、作業ツリーと 2 つの git のディレクトリの外にあることを確かめ、既にある名前なら失敗する形で作る（3.4、3.5） |

### 5.3. 受け入れる危険

要件 4.2 の「受け入れる危険」は、次の点を除いて、そのまま残る。

-   **設定の引き継ぎの範囲:** `inheritCustomizations: false` で、利用者のスキル、規則、プラグイン、サブエージェント、MCP サーバーを引き継がないと宣言する。ただし、確かめたのは、作業ディレクトリの `AGENTS.md` の規則が引き継がれなくなることだけである。利用者の全プロジェクト共通の設定にあるものが送られなくなるかは、利用者の設定を変えずには確かめられない。フックは、changelog のこの項目の説明に含まれていない。このため、要件 4.2 の危険は、可能性が下がったものとして残す。

設計で受け入れる危険は、次のとおりである。

-   **最後の応答が出力の側で切れたとき:** 最後の応答がモデルの出力の上限などで途中で切れても、形の検査を通れば、後ろの指摘が欠けたレビューを成功として取り込む。`agy` が切れた応答をどう報告するかは、確かめていない。人に問うて、受け入れると決めた（1.2）。
-   **`init` の記録を読む前の入力の書き込み:** 入力は、`init` の記録を読む前に書き始める。そのため、専用のエージェントやモデルが指定と違っても、材料は、起動したエージェントに届きうる。`model` が違ったときは終わりまで読むので、材料の全体が、指定と違うモデルに届く。定義がないときに `agy` が起動せずに終わることは確かめたが（1.3）、ほかの場合は確かめていない。
-   **`agy --version` の呼び出し:** 版を読むための呼び出しも `agy` の実行で、専用のエージェントと禁止の設定を付けない。この呼び出しがネットワークを使うかは、確かめていない。人に問うて、承認に含めると決めた（1.2、3.9）。
-   **強制終了の後に残る `agy`:** `agy` は別のプロセスグループにいる。`relay-launch` が `SIGKILL` されるか、`agy` を止め終える前に 2 つ目のシグナルで終わると、`agy` は残りうる。ハーネスが `long-run` を止めるとき（CAP）も同じである。その時点で、入力の書き込みが終わっていることもある。手順は、結果を返さなかったときに、`agy` のプロセスが残っていないことを利用者に確かめてもらう（4.3）。人に問うて、受け入れると決めた（1.2）。要件 4.3 は、`SIGKILL` の場合とこの場合を例外にしている。
-   **調べてもらう失敗の後の再起動:** ツールは止めない。記録と受け渡しの識別子は有効なままなので、別の専用のディレクトリを渡せば、同じプロンプトでもう一度 `relay-launch` を走らせられる。再試行しないことは、手順が守る。
-   **`agy` が終わった後の比べの失敗:** 一時的な失敗で比べられなかったときも、通ったレビューを捨てて失敗とする。やり直しはしない。
-   **全体の時間:** 上限に近い大きさの入力でレビューにかかる時間は、測っていない。20 分を超えれば `timeout` になり、利用枠を使ったうえで、利用者に調べてもらう失敗になる。`agy` の前後の確かめには、今ある呼び出しごとの時間の上限だけが適用される。全体が `long-run` の CAP（30 分）を超えると、結果を返さなかったときの扱いになる。

設計で加わる、確かめていないことは次のとおりである。

-   **標準入力がパイプのときの動作:** 実験は、ファイルを標準入力にした。`relay-launch` はパイプで渡す。行をすべて書いてから閉じるので、`agy` から見える順は同じである。動かなければ、AC-17 の失敗になる。
-   **1.2 MB での質:** レビューの質を確かめたのは 780 KB までである（要件の 1 章）。
-   **途中を落とす切り詰め:** 目印は各部分の末尾にあるので、`agy` の切り詰め方が、部分の途中を落とすものに変わると、気づけない（H-02）。
-   **目印の返答の後の文脈:** 目印の返答は、その時点で部分が届いたことを示すだけである。レビューを書くときまで文脈に残ることは、会話の圧縮の記録がないことで確かめる。`agy` が記録を出さずに文脈を落とせば、気づけない。
-   **`init` の `agent` と `model`:** 定義がないときは `init` が出ずに失敗することを確かめた。定義があるときに、この 2 つが実際に使われたものを示すのか、指定を写しただけなのかは、確かめていない。
-   **`--print-timeout` の単位:** 1 回の応答ごとの上限か、実行の全体の上限かを確かめていない。時間の上限は、`relay-launch` の側で数える。
-   **Linux:** 実験は macOS だけである。環境変数の一覧で、Linux の `agy` がログインした状態で動くかは確かめていない。動かなければ、AC-17 の失敗になる。
-   **Antigravity の中からの起動:** Antigravity のセッションから `agy` を起動できるかは確かめていない（要件 4.4）。

これらのうち確かめるのは、利用者による実装の後の確認（AC-33）で、macOS の Claude Code から 1 回走らせて分かる範囲だけである。残りは、ガイドの 7 章に限界として書く（AC-28）。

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
    F->>F: git の状態の比べと、結果のファイルがないことの確かめ
    F->>F: 最後の応答があれば、結果の形の検査
    alt 成功
        F->>F: 結果のファイルの作成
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
    W --> C["git の状態を基準値と比べ、<br>結果のファイルがないことを確かめる"]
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

-   **`internal/agylaunch` の入力:** 分け方（行の境界、長い行の文字の境界、送る形での 1 つのメッセージの上限）、目印、全体の上限、メッセージの JSON の形。
-   **`internal/agylaunch` の出力の読み取り:** `cmdrunner.Stream` の偽物に、出力のサンプルを流す。サンプルは、実験の出力から会話の識別子と作業ディレクトリのパスを置き換えたものを `testdata/` に置く。成功、ツールの使用（`tool`・`subagent`・`system_message`）、`checkpoint`、定義がないときの `ERROR`、途中で終わった出力、`finished_reason` のある `result`、目印の違い、形に合わない行、知らない `event` と `step_type`、使わない項目が足された記録を扱う。
-   **`internal/agylaunch` のプロセス:** 本物の子プロセスとして、テスト用の小さなプログラムを使う。確かめるのは、引数と環境変数の一覧、専用のディレクトリに置くもの、止めたときにプロセスグループが残らないこと、子が入力を 1 行読むたびにその行を出力に写す場合にも、上限に近い大きさの入力を最後まで書けること（読み書きが互いを待ったまま止まらない）である。
-   **`internal/relaymaterial`:** 一時ディレクトリの git のリポジトリで、4 つの区画、タスクの文書の選び方、文字として扱えない内容、上限を超えたときに途中でやめること（文字として扱えない内容のファイルが上限を超えるときを含む）、作業ツリーの未コミットの変更と未追跡のファイルが入らないことを確かめる。
-   **`cmdrunner.Stream` の `CloseInput`:** 閉じた後も標準出力を終わりまで読めること。

### 7.2. サブコマンドのテスト

`cmd/fixprguard` と `internal/fixprguard` のテストは、今の `relay-*` のテストと同じく、一時ディレクトリのリポジトリと `gh` の偽物を使う。`agy` は、起動のパッケージの `Config` の `Start` に渡す `cmdrunner.Stream` の偽物に替える（3.7）。

-   **`relay-launch`:** 成功（結果のファイルの内容が応答と同じ、`relay-take` が通る）、4.1 の各種類、4.2 の重なり、4.3 の片付け（消す場合、残す場合、`result-exists`、起動の間に結果のファイルが現れた場合）、AC-24 の各停止で `agy` を起動しないこと、起動の前の中断。
-   **`relay-prompt --launch`:** 値の区画の行、規則の区画の違い、レビュアーの行のある答えの拒否、`--answers` を省いたとき（答えの必要な入力がなければ通り、あれば拒む）、`--launch` なしで `--answers` を省いたときの拒否、付けないときの出力が変更前と同じであること。
-   **`relay-take --expect-result-digest`:** 同じとき通り、違うとき `result-changed`。

### 7.3. セキュリティのテスト

-   **操作の禁止:** `agy` に渡す引数、設定のファイル、専用のエージェントの定義が、3.4 の形であること。環境変数が一覧のものだけで、一覧にない変数（API キーの名前のものを含む）を渡さないこと。
-   **出力の列挙:** ツール、サブエージェント、知らない種類の記録と、空でない `denied_actions` が、`SUCCESS` と終了コード 0 でも `unexpected-activity` になること。
-   **`--work-dir`:** 相対パス、既にある名前、シンボリックリンク、作業ツリーの中、2 つの git のディレクトリの中を拒むこと。
-   **出力と診断:** 応答の文、`agy` の標準エラー、材料の内容が、失敗の出力にも診断にも現れないこと。版の文字列が、形に合わないときに出力に現れないこと。制御文字を含むパスが、材料の見出しと `launch.omitted` で引用の形になること。
-   **材料の出どころ:** 作業ツリーにだけある内容（未コミットの変更、未追跡のファイル、git が無視するファイル）と、置き換えの ref の先の内容が、材料に入らないこと。
-   **失敗の後:** 失敗のときに結果のファイルを残さないこと。利用者に調べてもらう条件に当たるときに、記録と専用のディレクトリを消さないこと。

### 7.4. 文書のテスト

-   ガイドの `relay-launch` の節の値の表（失敗の種類、規則、`launch.reasons`、`launch.detail`、`launch.state`）を、コードの一覧と比べる（`TestGuideListsRelayTakeValues` と同じ方法、`cmd/fixprguard/docs_test.go:171`）。
-   `relayreview.md` の `relay-launch` の呼び出しを、呼び出しの一覧（`TestDocumentedInvocationsParse`、`cmd/fixprguard/docs_test.go:526`）と、呼び出しと節の対応（`TestFixprguardCallSites`、`internal/devguard/fixpr_docs_test.go:387`）に足す。信頼の境界にあるコマンドの呼び出しなので、テストで固定する。
-   モデルの ID の定数が、`_context.md` の「Harness model mapping」の Antigravity の `high` の行と同じで、「Model families」の表で `Gemini`・`Neon` になることを確かめる。

文の意味（承認の範囲、受け入れる危険の説明など）は、テストでなく、PR のレビューで読んで確かめる。

### 7.5. 直す既存のテスト

| テスト | 直すこと |
|---|---|
| `internal/decide/object_batch_test.go` の `fakeStream`（`:15`） | `CloseInput` を足す |
| `internal/fixprguard` の値の区画のテスト | `launch` の行の読み書き。行がないときの結果が変わらないこと |
| `internal/relayinputs` の答えのファイルのテスト | 形を表す引数と、自動の起動の形での読み取り |
| `cmd/fixprguard/docs_test.go` の呼び出しの一覧（`:526` からのテスト） | `relayreview.md` が呼ぶサブコマンドに `relay-launch` を足す |
| `internal/devguard/fixpr_docs_test.go` の `TestFixprguardCallSites`（`:387`） | `relayreview.md` の節と `relay-launch` の呼び出しの対応を足す。結果のフェーズの最初のコマンドのテスト（`TestRelayreviewTakeStartsWithRelayTake`、`:305`）は、節の見出しが変わればそれに合わせる |
| `internal/pipeline/strictjson_users_test.go` の `TestPackageReferenceStrictjsonUsers`（`:657`） | テストは変えない。`package_reference.md` の `internal/strictjson` の行の利用者の一覧に `internal/agylaunch` を足す |
| プロトコル番号を文書と比べるテスト（`TestDocumentedProtocolMatches`、`cmd/fixprguard/docs_test.go:740`） | 変えない。`--protocol` を書いているすべての文書を合わせる（3.9） |

### 7.6. 利用者による確認（AC-33）

実装の PR をマージする前に、利用者が、ブランチからインストールした `fixprguard` と本物の `agy` で、`/relayreview <PR>` を 1 回走らせる。結果のフェーズまで進むことを確かめ、結果（`agy` の版、材料の大きさ、所要時間、指摘の件数）を PR に残す。エージェントは、開発中のツールで外部のサービスに送信しない（`docs/dev/conventions/dev_tools.md` の「Rule 5」）。

## 8. 実装の優先順位 (Implementation Priorities)

1.  `cmdrunner.Stream` の `CloseInput`。
2.  `internal/agylaunch`（入力、起動、出力の読み取り）。
3.  `internal/relaymaterial`。
4.  `relay-prompt --launch` と値の区画。
5.  `relay-launch` と `relay-take --expect-result-digest`、プロトコル番号。
6.  `relayreview.md` とほかの文書（3.9）。
7.  利用者による確認（7.6）と、ADR-0060 と ADR-0055 の「食い違い」の削除。

PR の分け方は、実装計画書で決める。プロトコル番号を上げる変更と、それを呼ぶ文書の変更は、同じ PR に入れる。

## 9. 将来の拡張性 (Future Extensibility)

-   **staff からの起動:** `internal/agylaunch` と `internal/relaymaterial` は `fixprguard` に依存しないので、staff のサブコマンドから呼べる。結果の形の検査は `internal/fixprguard` にあるので、そのときに、検査をどこに置くかを決める。
-   **ほかのレビュアー:** 値の区画の `launch` の行は、値を足せる形である。ほかの CLI を足すときは、その CLI の起動のパッケージを別に作る。今は、そのための抽象を作らない。
-   **`excludeDefaultComponents`:** この項目を使えば、送るものをさらに減らせる。使うときは、レビューの質と大きな入力の動作を確かめ直す。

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
| AC-12 | 3.3 の大きさ、3.4 の全体の上限、4.1 の `material-too-large`、3.5 の `launch.inputBytes` |
| AC-13 | 3.4 の専用のエージェントの定義、設定、引数 |
| AC-14 | 3.4 の専用のディレクトリ、3.5 の `--work-dir`、4.3 |
| AC-15 | 3.4 の環境変数 |
| AC-16 | 3.4 の出力の読み取り、4.2 |
| AC-17 | 3.4 の成功の条件、3.5 の確かめる順とシグナル、4.1、4.2 |
| AC-18 | 3.4 の出力の読み取り |
| AC-19 | 3.5 の 7 と 12 |
| AC-20 | 3.5 の 11 |
| AC-21 | 3.4 の起動のパッケージが返すもの、3.5 の出力、4.4 |
| AC-22 | 3.4 の版、3.5 の `launch.agyVersion` と `launch.model` |
| AC-23 | 4.3 |
| AC-24 | 3.5 の 1 から 6 |
| AC-25 から AC-29、AC-31、AC-32、AC-34 | 3.9 |
| AC-30 | 3.5、3.9 |
| AC-33 | 7.6 |
| AC-35 | 3.9、8 章の 7 |

## 付録 B. 設計への申し送りの扱い

| 項目 | 扱い |
|---|---|
| H-01 | 実験で動いた引数、標準入力、設定の形を使う（3.4）。定義がないときは失敗することと、`.git` が不要なことを確かめた（1.3） |
| H-02 | 送る形で 150,000 バイト以下に分け、指示と材料の部分ごとに、末尾の目印を答えさせる。長い行は文字の境界で分ける（3.4）。途中を落とす切り詰めに気づけないことは、限界として残す（5.3） |
| H-03 | 送る形で 1,200,000 バイトとする。日本語の多い材料はトークンが少ないことを確かめた（1.3）。会話の圧縮は記録で確かめる（3.4） |
| H-04 | 許す種類を並べる。`init` の `agent` と `model`、`result` の数を確かめる。`finished_reason` と `denied_actions` を、あれば読む（3.4）。`init` の値が実際に使われたものかは、限界として残す（5.3） |
| H-05 | 起動部品を 2 つのパッケージに分け、検査と書き出しは `fixprguard` に残す（1.2） |
| H-06 | 4.3 の順と条件で片付ける。消す順は、今の `removeRelayRecords` に合わせる |
| H-07 | `long-run` で走らせ、CAP は 30 分とする。専用のディレクトリのパスは起動の前に決めて示す。2 つの文書を、直す文書に加える。Antigravity では、`.git` の場所によらず初めからサンドボックスの外で走らせる。ADR-0055 の決定 4 の例外として、人に問うて決めた（1.2、1.5）。`.git` の場所を読む時点は変えない（3.9） |
| H-08 | 定数にし、表との一致をテストで確かめる（1.2、7.4）。ヘッダの検査は `relay-take` のままで、起動したモデルは出力で示す |
| H-09 | 6 つの環境変数に限る。`inheritCustomizations: false` を使い、`excludeDefaultComponents` は使わない（1.2、1.3）。フックを止める方法は見つかっておらず、危険として残す（5.3） |
| H-10 | 最後の依頼のメッセージで、結果の形の区画と同じ定義の文を、もう一度伝える（3.5）。検査は緩めない |
| H-11 | 別のセッションでは件数の質問の選択肢で答えてもらい、同じセッションでは `--expect-result-digest` でツールが比べる（3.1、3.6） |
| H-12 | 値の区画の規則は変えない。`--launch` のとき、ツールが、観点が変わるときだけ系列を入れる（3.2） |
