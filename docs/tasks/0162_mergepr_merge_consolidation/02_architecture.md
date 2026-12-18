# アーキテクチャ設計書：/runpr のマージ時の mergepr の呼び出しをまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-14 |
| Review date | 2026-12-15 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。F-NNN・AC-NN は要件書の項番を指す。

-   **確かめたコミット:** 既存のファイルについての記述は、コミット `1f3992121`（要件書をマージした `main`）のファイルで確かめた。`file:line` は、このコミットの行番号を指す。
-   **申し送り:** 要件の起草で設計に申し送られた事項（[design_handoff.md](design_handoff.md) の H-01〜H-06）への対応は、付録 A にまとめる。
-   **プロトコル番号:** `CLAUDE.md` の「Protocol numbers」に従い、本書は上げた後の番号を書かず、「`main` の値 + 1」と書く。今の値は `4` である（`internal/mergepr/mergepr.go:64`）。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **確かめの実装は 1 つにする:** 組み立てのサブコマンドの確かめと `merge` の確かめ直しは、同じ関数を通す（要件書 4.5）。今の `checkCorrections`（`internal/mergepr/corrections.go:593-633`）は、期待するブロックを求める部分（確かめ 1〜3。確かめの番号は `mergepr_guide.md` の 6.5 節の「訂正の確かめ」のもの）を呼んだ後に、件名と本文をブロックと照らす（確かめ 4〜7）。後者を独立した関数に切り出し、`checkCorrections` は 2 つを順に呼ぶ合成として残す。組み立てのサブコマンドは、前者を 1 回、後者を本文の版ごとに呼ぶ。`merge` は今と同じく `checkCorrections` を呼ぶ。
-   **部品は直さずに拒む:** 本文の要約部と末尾は、決めた形（3.2）だけを受け付ける。形の違うものは直さずに拒否する（`CLAUDE.md` の「Reject, don't normalize」）。部品の間の空行はツールが入れるので、モデルは空行の数を気にしなくてよい。
-   **通っていない本文を残さない:** 組み立てのサブコマンドは、作業ディレクトリの確かめに通ったら、まず前の回の本文のファイルを消す。そのうえで、すべての版が通ったときだけ本文を書く（3.4）。承認とマージに使えるのは、通った呼び出しが書いた本文だけになる（AC-18）。
-   **やり直しの `prepare` は、今の `discard` と今の `prepare` を順につなげたものにする:** 前の準備を消す確かめは `discard` と同じ関数を通し、消した後の振る舞いは今の `prepare` から変えない（AC-09）。止まったときの出力だけに、決まった形の行を足す（AC-10・AC-11）。
-   **呼び出し側が読むのは、行の始まりだけにする:** 呼び出し側（`mergepr.md` と `runpr.md` のエージェント）が止まり方を区別する手掛かりは、決まった接頭辞で始まる行だけにする（4.3）。誤りの文の途中の語句を読ませない（`CLAUDE.md` の「Declare, don't infer」）。
-   **手順の文書は呼び出しの数だけを減らす:** `mergepr.md` と `runpr.md` の変更は、呼ぶサブコマンドの置き換えと、止まったときの扱いの書き直しに限る。squash の件名と本文の中身の決め方、承認の質問の形は変えない（要件書 2.3）。

**タスク 0106 の方針からの変更:** タスク 0106 は、ツールが訂正のブロックを `paragraph.txt` に書き、エージェントがそれを本文に連結する形にした（`docs/tasks/0106_squash_editorial_corrections/02_architecture.md:30` の設計原則 2）。本書は、連結をツールに移す。理由は要件書 1 章の「承認の前の 3 つの手順を 1 回にまとめる」のとおりで、0106 の目的（エージェントに訂正の行を打ち直させない）は保たれる。古い振る舞いを確かめているテストは、`TestParagraph`・`TestParagraphKeepsForgedWorkDirectory`・`TestCheckBody`（`internal/mergepr/mergepr_test.go:1317`・`:1383`・`:1433`）と、`paragraphBytes` を確かめる表（`internal/mergepr/corrections_test.go:454`）である。直し方は 3.11 に示す。

### 1.2. 設計の際に決めたこと（2026-12-14）

-   **件名の確かめと組み立ての呼び出しを、同じ応答で並べて呼ぶ（H-05）:** 2 つを `&&` でつながず、別々の `shell-run` として同じ応答で並べて呼ぶ。どのハーネスでも、文書には同じ文で書く。部品のファイルの書き込みは、この 2 つより前の応答で終える（3.8.1）。
    -   理由: Herdr の worktree のように `.git` が作業ツリーの外にあると、組み立ての呼び出しは git のオブジェクトを読むために Antigravity の昇格が必要になる。Antigravity のアダプタは、昇格したコマンドに別のコマンドを `&&` でつながないこと（`.claude/commands/_lib/harness-antigravity.md` の 4 節の規則 3）と、変数の展開を避けること（規則 4）を求める。件名の確かめは `R=` と `f=` の変数を使う（`.claude/commands/_context.md` の「Checking a squash subject」）。並べて呼ぶ書き方ならこれらに触れず、ハーネスごとに書き分ける必要もない。2 つはどちらもファイルを読むだけで、互いの結果を使わないので、並べて呼べる。
    -   受け入れる危険: 同じ応答で 2 つのツールを呼べるかは、ハーネスとモデルによる。`_lib/harness.md` の操作の一覧は、これを定めていない。本書はハーネスごとに確かめていない。並べて呼べないハーネスやモデルでは、2 つを順に呼び、往復が 1 つ増える。どちらの順で呼んでも、通った後に質問するという規則は同じなので、正しさは変わらない。
    -   ADR: なし。2 つの手順の文書の書き方であるが、ほかのタスクや部品を縛らず、1 つの PR で戻せる。ツールの契約も、ハーネスの操作の一覧も変えないためである。
-   **本文の要約部と末尾は厳格な形にし、部品の間の空行はツールが入れる（H-02）:** 形は 3.2 に、組み立て方は 3.3 に定める。末尾は空のファイル（0 バイト）を許す。
    -   理由: 「Reject, don't normalize」に沿う。今の形（要約部が空行で終わる）をそのまま受けると、空行が 2 つ続く要約部を直すか拒むかを決めることになり、境界があいまいになる。空行をツールが入れれば、モデルは段落の区切りを気にせずに済む。
    -   ADR: なし。ツールの契約で、仕様は利用ガイドが持つためである。
-   **組み立てのサブコマンドを `build-body` とし、2 つ目の要約部に専用のフラグを設ける（H-01・H-03）:** 呼び出しの形は 3.1 に、やり直しの `prepare` の指定は 3.5 に定める。2 つ目の要約部のフラグは `--alt-summary-file` とし、承認の意味を持たせない汎用の名前にする。
    -   理由: 版ごとにフラグと出力のキーを分ければ、どの本文がどの要約部から作られたかが出力から一意に分かる（AC-02、H-01）。`--summary-file` を繰り返して出力を番号で示す案では、どちらが承認の行のない版かを `runpr.md` が番号で覚えておく必要があり、取り違えやすい。汎用の名前にするのは、ツールが `/runpr` の都合（承認の行の有無）を知らずに済むようにするためである。
    -   ADR: なし。ツールの契約で、仕様は利用ガイドが持つためである。

要件書が決めた次の 3 つは、ADR を作らない判断とその理由も含めて、そのまま引き継ぐ（要件書 1 章の「要件定義の際に決めたこと」）。承認の前の 3 つの手順を 1 回にまとめること、準備のやり直しを `prepare` の 1 回にまとめること、`paragraph` と `check-body` を消すこと。[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)・[ADR-0035](../../dev/adr/0035-language-policy.md)・[ADR-0039](../../dev/adr/0039-adr-writing-criteria.md) の決定は変えない。

### 1.3. 用語

要件書 6 章の用語（準備、訂正の行、訂正のブロック、落とす指定、予約の接頭辞、組み立ての呼び出し、本文の要約部、末尾、往復）をそのまま使う。本書で足す用語は次のとおりである。

-   **部品:** 本文の材料として組み立ての呼び出しが読む、本文の要約部・別の要約部・末尾のファイル。件名は部品に含めず、「件名」と呼ぶ。
-   **別の要約部:** `--alt-summary-file` で渡す、2 つ目の本文の要約部。
-   **本文の版:** 組み立ての呼び出しが作る本文。本文の要約部から作る「主の版」と、別の要約部から作る「別の版」がある。`/runpr` では、承認の行のある版が主の版、承認の行のない版が別の版になる。
-   **本文のファイル:** 組み立ての呼び出しが作業ディレクトリに書く、本文の版のファイル。
-   **やり直しの `prepare`:** `--discard-state` を付けた `prepare`。前の準備を消してから準備する（F-002）。

### 1.4. 概念モデル

組み立ての呼び出しが読むものと書くものを示す。矢印 A → B は「B が A を入力として読む」か「A が B を書く」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    State[("state.json")]
    Git[("PR のコミットの<br>訂正の行")]
    Drops[("落とす指定")]
    Expected["expectedBlock"]
    Block[("期待する訂正のブロック")]
    Subject[("件名のファイル")]
    Summary[("要約部のファイル")]
    Alt[("別の要約部のファイル<br>（任意）")]
    Tail[("末尾のファイル")]
    Build["build-body"]
    Body[("主の版の本文のファイル")]
    AltBody[("別の版の本文のファイル")]

    State --> Expected
    Git --> Expected
    Drops --> Expected
    Expected --> Block
    Block --> Build
    Subject --> Build
    Summary --> Build
    Alt --> Build
    Tail --> Build
    Build --> Body
    Build --> AltBody

    class State,Git,Drops,Block,Subject,Summary,Alt,Tail,Body,AltBody data
    class Expected process
    class Build enhanced

    subgraph Legend["Legend"]
        L1[("ファイルと入力")]
        L2["今もある処理"]
        L3["本書で足す処理"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

`expectedBlock` は、今の `correctionParagraph`（`internal/mergepr/corrections.go:574-584`）の名前を変えたものである。`paragraph` がなくなるので、働きに合った名前にする。`build-body` は件名と各本文の版をこのブロックと照らし、すべて通ったときだけ本文のファイルを書く。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

承認の質問までの `mergepr` の呼び出しの並びを、今と変更後で比べる。矢印 A → B は「A の後に B を行う」を表す。

```mermaid
flowchart TB
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    subgraph Before["今"]
        B1["prepare"] --> B2["paragraph"]
        B2 --> B3["件名・要約部・末尾を書く<br>（モデル）"]
        B3 --> B4["cat で本文をつなげる"]
        B4 --> B5["件名の確かめ"]
        B5 --> B6["check-body<br>（本文の版ごと）"]
        B6 --> B7["承認の質問"]
    end

    subgraph After["変更後"]
        A1["prepare"] --> A3["件名・要約部・末尾を書く<br>（モデル）"]
        A3 --> A5["件名の確かめと build-body<br>（同じ応答で並べて呼ぶ）"]
        A5 --> A7["承認の質問"]
    end

    class B1,B3,B5,B7,A1,A3,A7 process
    class B2,B4,B6 problem
    class A5 enhanced

    subgraph Legend["Legend"]
        L1["変えない段階"]
        L2["往復を増やしている段階"]
        L3["変更後の段階"]
    end
    class L1 process
    class L2 problem
    class L3 enhanced
```

PRE_MERGE の後の並びも同じように縮む。今は「コピー → `discard` → コミット・push → head の待機 → `prepare` → `merge`」である（`.claude/commands/runpr.md:1850-1869`）。変更後は「コピー → コミット・push → head の待機 → やり直しの `prepare` → `merge`」になる（3.8.2）。

### 2.2. コンポーネント配置

| 置き場所 | 変更 |
|---|---|
| `internal/mergepr/corrections.go` | 部品の形の確かめと本文の組み立てを足す。確かめ 4〜7 を独立した関数に切り出し、`correctionParagraph` を `expectedBlock` に改名する。`paragraphBytes` を消す。 |
| `internal/mergepr/mergepr.go` | `Tool.BuildBody` と `Tool.Reprepare` を足し、`Tool.Paragraph` と `Tool.CheckBody` を消す。`Discard` と `Reprepare` が共有する削除の関数を足す。`Protocol` を `main` の値 + 1 にする。 |
| `internal/mergepr/errors.go` | 4.1 の型と番兵を足す。 |
| `cmd/mergepr/main.go` | `build-body` と `prepare --discard-state` の解析と出力。`paragraph` と `check-body` を消す。使い方の誤りの文を直す。 |
| `.claude/commands/mergepr.md`・`runpr.md`・`mergemain.md` | 3.8 の切り替えと `--protocol` の値。 |
| `docs/dev/guides/mergepr_guide.md` | 3.9 の更新。 |
| `CLAUDE.md`・`docs/dev/conventions/package_reference.md` | 3.9 の更新。 |

-   **新しいパッケージもファイルも作らない:** 部品の形の確かめと本文の組み立ては、`corrections.go` に置く。部品の中身を見て振る舞いを選ぶコードを、`CLAUDE.md` の「Declare, don't infer」の `mergepr` の例外が場所として挙げる `internal/mergepr/corrections.go`（`CLAUDE.md:828`）の中に収めるためである。こうすれば、例外の段落の差分を要件書の AC-30 の 3 つに限れる。ブロックの作り方（`correctionBlock`）と確かめの規則（`checkCorrections`）を共有することにもなる。
-   **書き込みは今の作業ディレクトリのファイルと同じ権限で行う:** 本文のファイルは、すでに何かがある名前には作らない排他の作成（`os.OpenFile` に `O_CREATE` と `O_EXCL`）で書く（3.4）。`internal/privatefile` は使わない。`internal/privatefile` は `internal/chief` のための部品として文書（`CLAUDE.md`・`docs/dev/security.md` の 8.2 節・`package_reference.md`）に書かれており、unix だけでビルドされる。`internal/mergepr` から使うと、それらの文書を直す必要が生じ、AC-30 の `CLAUDE.md` の差分の限りも越えるためである。

### 2.3. データフロー

`/runpr` のステップ 4 で、PRE_MERGE に承認があり、拒否した訂正の行も修正の答えもないときの流れを示す。実線の矢印は呼び出し、点線の矢印は結果を表す。

```mermaid
sequenceDiagram
    participant R as /runpr（エージェント）
    participant M as mergepr
    participant G as git・GitHub

    R->>M: prepare
    M->>G: PR を読む・fetch・CI を待つ
    M-->>R: state: <state-file>
    R->>R: 件名・要約部・別の要約部・末尾を書く
    par 次の応答で並べて呼ぶ
        R->>R: 件名の確かめ
    and
        R->>M: build-body（要約部 2 つ）
        M->>G: 範囲の訂正の行を読む（ローカル）
        M-->>R: body: / alt-body: / corrections:
    end
    R->>R: マージの質問（答えが PRE_MERGE を記録する）
    R->>R: 本文のファイルを詳細ディレクトリにコピー
    R->>G: PRE_MERGE をコミット・push・head の変化を待つ
    R->>M: prepare --discard-state <state-file>
    M->>M: 前の準備を消す
    M->>G: PR を読む・fetch・CI を待つ
    M-->>R: state: <新しい state-file>
    R->>M: merge（コピーした件名と本文）
    M->>G: 確かめ直し・gh pr merge・片付け
    M-->>R: merge commit / corrections carried
```

このときに呼ぶ `mergepr` は、質問の前が `prepare` と `build-body` の 2 回、質問の後がやり直しの `prepare` と `merge` の 2 回である（AC-27）。

## 3. コンポーネント設計 (Component Design)

### 3.1. `build-body` のコマンドライン契約（F-001、H-01）

```sh
mergepr build-body --protocol N --state FILE --subject-file FILE --summary-file FILE [--alt-summary-file FILE] --tail-file FILE [DROPS]
```

-   **フラグ:** `--state`・`--subject-file`・`--summary-file`・`--tail-file` は必須、`--alt-summary-file` は任意である。落とす指定（`--drop`・`--drop-rejected`）は今の `merge` と同じ形で受け取る。位置引数は受け取らない。
-   **要約部の数（AC-02）:** 要約部は `--summary-file` と `--alt-summary-file` で 1 つか 2 つになる。`--summary-file` がない（0 個）ときと、`--summary-file` か `--alt-summary-file` を 2 回以上渡した（3 個以上か、同じ版を 2 回）ときは、使い方の誤りで止まる。
-   **2 回目の指定:** 今の解析は、同じ名前のフラグを 2 回渡すと後の値で黙って上書きする（`cmd/mergepr/main.go:192-197` の `flags.StringVar`）。新しいフラグ（`--summary-file`・`--alt-summary-file`・`--tail-file`・`--discard-state`）は、2 回目の指定を拒む値の型で受ける。今のフラグ（`--state`・`--subject-file`・`--body-file` など）の振る舞いは変えない。これらは `merge`・`cleanup`・`discard` と共有しており、AC-14 がその 3 つの引数の振る舞いを変えないと定めているためである。
-   **出力（成功のとき、標準出力）:** 次の行を、この順に出す。`alt-body:` の行は、`--alt-summary-file` を渡したときだけ出す。

    ```text
    body: /repo/.git/mergepr-123456/message-body.txt
    alt-body: /repo/.git/mergepr-123456/message-body-alt.txt
    corrections: 3 line(s) checked
    ```

    `body:` と `alt-body:` の値は、本文のファイルの絶対パスである。作業ディレクトリのパスは、`prepare` が改行を含まないことを確かめている（`internal/mergepr/mergepr.go:302-305`）ので、1 行で曖昧さなく示せる。`corrections:` の数は、訂正のブロックの行数である（今の `check-body` の出力と同じ。`cmd/mergepr/main.go:315`）。
-   **本文のファイル:** 準備した作業ディレクトリの中の `message-body.txt`（主の版）と `message-body-alt.txt`（別の版）である。名前は固定し、呼び出しのたびに書き直す。`prepare` が書く `body.txt`（PR の説明。`internal/mergepr/mergepr.go:44`）とは別の名前にする。利用ガイドは、この名前を出力の例として示すが、呼び出し側は名前を組み立てず、出力の `body:` と `alt-body:` のパスを使う（3.7）。
-   **有効な出力:** 本文のファイルのパスとして使えるのは、終了コード `0` で終わった最後の呼び出しの出力だけである。呼び出しのたびに 2 つの本文のファイルを書き直すので、前の呼び出しが示したパスの中身は、後の呼び出しで変わる。
-   **終了コード:** すべての版が通れば `0`、それ以外はすべて `1` である（今の `mergepr` と同じ。`cmd/mergepr/main.go:75-84`）。

### 3.2. 部品と件名の受け付ける形（AC-06、H-02）

部品のファイルは、バイト列として次の形だけを受け付ける。形の違うものは直さずに拒否する。

| 対象 | 受け付ける形 |
|---|---|
| 件名 | 今の `merge` と同じ読み方（`readSubject`、`internal/mergepr/mergepr.go:788-797`）。ファイルの末尾に続く LF をすべて除いた残りが、空でなく、CR と LF を含まない。 |
| 本文の要約部・別の要約部 | 1 行以上の行。各行は LF で終わる（最後の行も）。最初の行と最後の行は空でない。 |
| 末尾 | 0 バイト、または本文の要約部と同じ形。 |

部品は、さらに次の条件を満たす。

-   NUL（U+0000）と CR（U+000D）を含まない。
-   UTF-8 として不正なバイト列を含まない。
-   先頭が BOM（U+FEFF）でない。
-   部品のパスが、2 つの本文のファイル（`message-body.txt` と `message-body-alt.txt`。別の要約部を渡さないときも両方）のどちらのパスとも同じでない。本文のファイルは 3.4 の 3 で両方とも消すので、同じパスの部品は読めなくなるためである。
-   別の要約部のパスが、本文の要約部のパスと同じでない。同じファイルから 2 つの版を作ると、承認の行の有無を取り違えたことが出力から分からないためである。

パスが同じかは、2 つの方法で確かめ、どちらかで同じなら同じと見なす。1 つは、`filepath.Abs` で絶対パスにして `filepath.Clean` した文字列の比べである。もう 1 つは、ある本文のファイルと部品を `os.Stat` で読み、`os.SameFile` で同じファイルかを比べるものである。後者は、シンボリックリンク、ハードリンク、大文字と小文字を区別しないファイルシステムでの別の綴りで同じファイルを指すパスを見つける。ハードリンクの部品は本文のファイルを消した後も前の回の中身のまま読めるので、文字列の比べだけでは、前の回の本文から新しい本文を作ってしまうためである。後者は本文のファイルがあるときにしか比べられないので、3.4 の 3 で消す直前に比べて結果を持っておき、消した後の 4 で、文字列の比べの結果と合わせて `output-path` として示して止まる。止まるのは 3 の後なので、AC-02 のとおり前の回の本文のファイルは残らない。件名のパスにも同じ規則を当て、本文のファイルのパスと同じなら部品と同じ `output-path` の理由で示す（4.2 の行の `<part>` は `subject`）。

この比べが見つけるのは、本文のファイルがまだある呼び出しの中だけである。`output-path` で止まった後の呼び出しでは本文のファイルはもうないので、ハードリンクだった部品は、前の回の本文の中身を持つただのファイルになり、ほかの中身の部品と区別できない。部品の中身が前の回の本文かどうかを、ツールは確かめない（`merge` も確かめない。5 章の T3）。これを防ぐのは手順の規則で、呼び出しのたびに部品を決まった名前に書き直してから呼ぶ（3.8.1）。

空行とは、長さ 0 の行である。空白だけの行は空行と見なさない（今の `check-body` の段落の判定と同じく、バイトで判定する）。要約部の途中の空行（段落の区切り）は受け付ける。

-   **誤りの順:** パスの比べ（`output-path`・`same-as-summary`）をファイルを読む前に行い、続けて件名の形を確かめる。件名の形が違えば、部品を確かめずに今の `errInvalidSubject` で止まる。件名が通れば、すべての部品を確かめ、誤りのある部品とその理由をすべて示して止まる（4.2）。部品の中身は出さない。
-   **予約の接頭辞で始まる行:** 扱いは今の `check-body` と同じである（AC-03）。要約部か末尾に予約の接頭辞で始まる行があれば、本文の訂正の行がブロックと一致しないので、`extra:` の行を出して通らない。形の確かめでは拒まない。

### 3.3. 本文の組み立て（AC-01）

本文の版は、空でない部品を、要約部・訂正のブロック・末尾の順に、間に空行を 1 つずつ置いてつなげたものである。訂正のブロックは、ブロックの各行の後ろに LF を置いたものとする。ブロックが空なら、ブロックの部品はないものとして扱う。末尾が 0 バイトのときも同様である。

| ブロック | 末尾 | 本文 |
|---|---|---|
| 空でない | 空でない | 要約部、空行、ブロック、空行、末尾 |
| 空でない | 空 | 要約部、空行、ブロック |
| 空 | 空でない | 要約部、空行、末尾 |
| 空 | 空 | 要約部 |

末尾が空でないとき、この本文は、今の手順で作る本文とバイト単位で同じになる。今の手順は「空行を 1 つ置いて終わる要約部、`paragraph.txt`、末尾」を `cat` でつなげる（`.claude/commands/mergepr.md:188-197`）。`paragraph.txt` は、ブロックが空でなければ各行の後ろに LF を置き、最後にもう 1 つ LF を足したもの、空なら 0 バイトである（`paragraphBytes`、`internal/mergepr/corrections.go:550-566`）。最後に足した LF が、ブロックと末尾の間の空行になる。末尾が空のときは、今の手順では本文が空行で終わる。変更後は空行で終わらない（表の 2 行目と 4 行目）。

この組み立ての規則は、部品の形（3.2）を前提とする。どの部品も最後の行を LF で終え、先頭と末尾に空行を持たないので、部品の間の空行はちょうど 1 つになる。

### 3.4. 確かめと書き込みの順序（AC-02・AC-05・AC-07）

`build-body` は、次の順に処理する。各段で止まったときに何が残るかを右の列に示す。

| 順 | 処理 | 止まったときに残るもの |
|---|---|---|
| 0 | 引数の解析（落とす指定の形、`--protocol`、サブコマンドの形）。`cmd/mergepr` が行う。 | 何も読まず、何も書かず、何も消さない。 |
| 1 | `state.json` を読む（`loadState`）。 | 何も書かず、何も消さない。件名・部品・git は読まない。 |
| 2 | 作業ディレクトリを確かめる（`checkWorkDir`、`internal/mergepr/mergepr.go:639-663`）。 | 同上。 |
| 3 | 作業ディレクトリの 2 つの本文のファイルを消す（ないものは飛ばす）。 | 消せなかったときは、OS の誤りとファイルのパスを示して止まる。 |
| 4 | 件名と部品のファイルを読み、形を確かめる（3.2）。 | 前の回の本文は 3 で消えている。新しい本文は書かない。 |
| 5 | 範囲の訂正の行を git から読み、落とす指定を当てはめて、期待するブロックを作る（`expectedBlock`）。 | 同上。 |
| 6 | 本文の版を組み立て（3.3）、版ごとに、件名と合わせてブロックと照らす（確かめ 4〜7）。食い違いでは、残りの版も照らしてから止まる。git を読めないとき（確かめ 7 のトレーラーの読み取り）は、残りの版を照らさずにすぐ止まる。 | 同上。 |
| 7 | 各版の本文のファイルを、排他の作成で書く。 | 書き込みに失敗したら、この呼び出しが書いた本文のファイルを消して止まる。消せなかったときは、誤りが残ったファイルのパスをすべて示す。 |

-   **前の回の本文を残さない（AC-02）:** 3 で消すので、4 以降のどこで止まっても、前の回の本文のファイルは残らない。2 より前で止まったときは、作業ディレクトリかどうかが確かでないので、何も消さない。
-   **書き込みの仕方（7）:** `O_CREATE` と `O_EXCL` を付けて開くと、その名前に何か（シンボリックリンクを含む）があれば失敗し、リンクの先をたどらない。3 で消した名前に、4〜6 の間に別のファイルが置かれていれば、上書きせずに止まる。所有者だけが読み書きできる、今の作業ディレクトリのファイルと同じ権限（`fileMode`、`internal/mergepr/mergepr.go:56`）で作る。書き込みの関数は、今の `writeFile`（`internal/mergepr/mergepr.go:238-240`）と同じく、テストが失敗を起こせる変数にする。
-   **書き込みの原子性:** 本文のファイルは目的の名前に直接書くので、1 つの版の書き込みも原子的でない。2 つの版を 1 つの操作で書くこともしない。7 の途中でプロセスが殺されると、途中までしか書いていない主の版の本文のファイル、または書き終えた主の版と途中までの別の版の本文のファイルが残りうる。途中までの本文は、末尾（`Closes #N` やトレーラー）を欠いていても `merge` の確かめに通りうる。それでも、そのときは終了コード `0` で終わらないので、呼び出し側はそのパスを使わない（3.1 の「有効な出力」と 3.8.1 のステップ 4 の規則）。残ったファイルは、次の呼び出しの 3 で消える。`privatefile.Create` を使わないことで失う保証（殺されても目的の名前に途中までのファイルを置かない）は、この規則が代わりに守る。
-   **一時ファイル（AC-07）:** 本文のファイルは目的の名前に直接書くので、7 は一時ファイルを作らない。途中まで書いたファイルは、7 の行のとおり、この呼び出しが書いたものとして消す。確かめ 7 のトレーラーの読み取りが作る一時ディレクトリは、今と同じく返る前に消す（`trailers`、`internal/mergepr/corrections.go:131-156`）。
-   **書き込みの先（AC-07）:** 書くのは、2 で確かめた作業ディレクトリの中だけである。件名と部品のファイルを読む場所は限らない。今の `check-body` と同じく、利用者が渡したパスを読む。
-   **範囲の読み取りは 1 回にする:** 5 は版の数によらず 1 回だけ行う。期待するブロックは件名と本文によらないので、版ごとに読み直す必要がない。今の `runpr.md` は版ごとに `check-body` を呼び、そのたびに範囲を読み直している（`.claude/commands/runpr.md:1304-1313`）。
-   **落とす指定の誤りは食い違いより先に出る（AC-05）:** 5 で止まる落とす指定の誤りと、6 で止まる食い違いが、1 回の呼び出しで同時に出ることはない。出力の区別は 4.3 に示す。

### 3.5. やり直しの `prepare`（F-002、H-03）

```sh
mergepr prepare --protocol N --discard-state FILE [PR]
```

-   **形:** `--discard-state` は `prepare` だけが受け取る任意のフラグで、前の準備の `state.json` のパスを取る。2 回以上渡すと使い方の誤りになる（3.1）。ほかのサブコマンドに渡すと、今のほかのフラグと同じく使い方の誤りになる（`shapeFits`、`cmd/mergepr/main.go:260-271`）。
-   **前の準備を消す（AC-09）:** 引数の解析の後、PR を読む（`gh pr view`）より前に、前の作業ディレクトリを消す。消す関数は、`Discard` と共有する（3.7）。読み方と出どころの確かめは `loadState` と `checkWorkDir` で、`discard` と広さも狭さも変えない（要件書 4.2）。
-   **消せないとき（AC-10）:** `state.json` を読めない、出どころの確かめに通らない、消すのに失敗した、のどれでも、PR を読まず、新しい作業ディレクトリを作らずに止まる。誤りは、前の準備を消せなかったことを示す番兵（4.1 の `errPreviousNotDiscarded`）で包み、元の理由を続ける。`state.json` がないときは、理由を決まった語で示す（4.2）。呼び出し側は、この語があっても、片付けるものがないとは読まない（3.8.2）。渡したパスが違うだけのことがあるためである。
-   **消した後に止まったとき（AC-11）:** 今の `prepare` の誤りを、前の準備を消したことを示す型（4.1 の `PreviousDiscardedError`）で包む。新しい作業ディレクトリを作った後に止まったときの後始末（`internal/mergepr/mergepr.go:312-320` の `defer`）は今のままである。そこで新しい作業ディレクトリを消せなかったときは、今と同じく誤りの文がそのパスを示すうえに、そのパスを型の値としても持ち、決まった形の行で示す（4.2）。
-   **成功のとき（AC-09）:** 出力は今の `prepare` と同じで、前の準備を消したことは出さない。
-   **指定がないとき（AC-12）:** 今の `prepare` と同じ。誤りの出力にも行を足さない。
-   **同じ呼び出しを繰り返さない:** やり直しの `prepare` は、前の準備を消してから CI を待つので、途中で止められると、前の準備はもうないことがある。同じコマンドを打ち直すと、前の `state.json` がないことで止まる（AC-10）。`runpr.md` は、やり直しの `prepare` を打ち直さない（3.8.2）。

PR の番号が前の準備と同じかは確かめない。要件書は、前の準備を消す確かめを今の `discard` と同じにすると定めており（AC-09）、`discard` は PR の番号を見ないためである。

### 3.6. 消すサブコマンドと使い方の誤りの文（F-003）

-   `cmd/mergepr/main.go` の `shapes`（`:248-259`）と `execute`（`:294-334`）から `paragraph` と `check-body` を消し、`build-body` を足す。知らないサブコマンドは、今と同じく `shapeFits` が拒み、使い方の誤りになる（AC-13）。引数の確かめの順（落とす指定の形、`--protocol`、サブコマンドの形。`cmd/mergepr/main.go:203-212`）は変えない。
-   `internal/mergepr` から `Tool.Paragraph`・`Tool.CheckBody`・`paragraphFileName`・`paragraphBytes` を消す。
-   使い方の誤りの文（`errUsage`、`cmd/mergepr/main.go:46-55`）は、`paragraph` と `check-body` を挙げず、次の 2 つを挙げる。

    ```text
    mergepr prepare --protocol N [--discard-state FILE] [PR]
    mergepr build-body --protocol N --state FILE --subject-file FILE --summary-file FILE [--alt-summary-file FILE] --tail-file FILE [DROPS]
    ```

    この文はすべてのサブコマンドが共有するので、ほかのサブコマンドの使い方の誤りの文もこの分だけ変わる（AC-12・AC-14 の例外）。
-   `Protocol` を `main` の値 + 1 にする（F-004）。
-   消したサブコマンドと関数を挙げるコメントを直す。パッケージの説明（`internal/mergepr/mergepr.go:1-16`、`cmd/mergepr/main.go:1-26`）、`Drops` の説明（`internal/mergepr/corrections.go:400`）、`correctionParagraph` の説明（`:568-573`）、`checkWorkDir` の説明（`internal/mergepr/mergepr.go:635-638`）である。

### 3.7. 型とインターフェース

`internal/mergepr` に足す、外から使う型と関数の形を示す。

```go
// BuildInputs names the files build-body reads. AltSummaryPath is empty
// when only one version of the body is built.
type BuildInputs struct {
	SubjectPath    string
	SummaryPath    string
	AltSummaryPath string
	TailPath       string
}

// BuiltBody is what BuildBody wrote: the absolute path of each version's
// body file (AltPath empty when no alternative summary was given) and the
// number of lines of the correction block.
type BuiltBody struct {
	Path    string
	AltPath string
	Lines   int
}

// BuildBody builds each version of the squash body from its parts and the
// correction block, checks each against the subject, and writes the body
// files into the prepared work directory only when every version passes.
func (t *Tool) BuildBody(ctx context.Context, statePath string, in BuildInputs, drops Drops) (BuiltBody, error)

// Reprepare removes the preparation previousStatePath names, with the
// checks Discard applies, before it reads the PR, then prepares as Prepare
// does.
func (t *Tool) Reprepare(ctx context.Context, prArg, previousStatePath string) (Prepared, error)
```

-   **`Prepare` は変えない:** やり直しは別の関数 `Reprepare` にする。`Prepare` に 3 つ目の文字列の引数を足すと、隣り合う 2 つの文字列を取り違えやすく、今の `Prepare` を呼ぶテスト（`internal/mergepr/mergepr_test.go` の 19 か所）もすべて変わるためである。
-   **削除の共有:** `Discard` と `Reprepare` は、`state.json` のパスを受けて、出どころを確かめてから作業ディレクトリを消し、消したディレクトリのパスを返す内部の関数を共有する。今の `Discard`（`internal/mergepr/mergepr.go:666-672`）と `removeWorkDir`（`:626-632`）は誤りだけを返すので、パスも返す形にする。`Discard` の引数・出力・終了コードは変えない（AC-14）。
-   **確かめの分割:** `checkCorrections` は、`expectedBlock`（確かめ 1〜3）と、件名と 1 つの本文を渡されたブロックと照らす関数（確かめ 4〜7）を順に呼ぶ合成として残す。`merge` と `checkCorrections` を直接呼ぶ今のテスト（`internal/mergepr/corrections_test.go:577` など 5 か所）は変わらない。
-   **本文のファイルの名前:** 呼び出し側は、出力の `body:` と `alt-body:` のパス（`BuiltBody` の 2 つの値）を使い、名前を組み立てない（`CLAUDE.md` の「Keep internals unobservable」）。名前は 3.1 のとおり固定し、利用ガイドは出力の例として示す。

### 3.8. 手順の文書の切り替え

#### 3.8.1. `mergepr.md`（F-005）

-   **ステップ 1:** 拒否した行を落とす指定（`--drop-rejected`）を渡す先を「`paragraph`・`check-body`・`merge`」から「`build-body`・`merge`」に直す。
-   **ステップ 2（AC-16）:** 下書きの後、件名・要約部・末尾の 3 つのファイルを、準備した作業ディレクトリに `file-io` で書く。名前は決まった名前（`subject.txt`・`summary.txt`・`tail.txt`。`/runpr` の別の要約部は `summary-alt.txt`）にする。要約部と末尾の形（3.2）を書き方として示す。末尾がないとき（`Closes #N` もトレーラーもないとき）は空のファイルにする。
    -   **書き込みを先に終える:** ファイルの書き込みは、次の 2 つの呼び出しより前の応答で終える。書き込みと 2 つの呼び出しを同じ応答に並べない。書き込みの途中や前に `build-body` が読むと、読めないファイルで止まるか、前の回の部品で本文を作るためである。
    -   **並べて呼ぶ:** 書き込みが終わった次の応答で、次の 2 つを別々の `shell-run` として並べて呼ぶ。
        -   件名の確かめ（`_context.md` の「Checking a squash subject」）。
        -   `mergepr build-body --protocol N --state <state-file> --subject-file <subject-file> --summary-file <summary-file> --tail-file <tail-file>` に、この実行の落とす指定を足したもの。
    -   `paragraph`、`cat` での本文の連結、`check-body` は呼ばない。どちらかが通らなければ、直してから 2 つとも並べて呼び直す。`build-body` は件名も確かめるので、件名を直したときも呼び直す。
    -   **ハーネスの規則:** 手順の文書には、サンドボックスや昇格の規則を書かない。`build-body` をサンドボックスで走らせるか昇格して走らせるかは、ほかのコマンドと同じく、アダプタの `shell-run` の規則（Antigravity では `_lib/harness-antigravity.md` の 4 節。まずサンドボックスで試し、拒まれた種類だけを昇格する）が決める（[ADR-0055](../../dev/adr/0055-harness-independent-commands.md)）。Antigravity のアダプタは、外部の worktree の `.git` がサンドボックスの中では git の失敗（`fatal: not a git repository`）として現れると書いている（`_lib/harness-antigravity.md` の 4 節の規則 1）。Herdr の worktree でサンドボックスの中で走らせた `build-body` は、その失敗を `correction check: cannot read` として返す。この種類（外部の worktree の `.git` を読む）は、`prepare` が同じ `.git` を読んだときに拒まれたと分かっているので、規則 2 により `build-body` を最初から昇格して走らせてよい。受け入れる危険: エージェントがサンドボックスの中で走らせ、`correction check: cannot read` で止まったときは、「止まったとき」のとおり作り直さずに止まって報告する（`/runpr` は準備を捨てて止まる）。間違った本文でマージすることはない。報告を受けた利用者が、昇格して走らせる実行でやり直す。
-   **止まったとき（AC-19）:** 4.3 の区別に従う。部品を直して呼び直すのは、食い違い・部品の形・件名の形のとき。落とす指定を直して呼び直すのは、落とす指定の誤りのとき。作り直さずに止まって報告するのは、それ以外のとき（訂正の行を読めない、作業ディレクトリの確かめ、入力のファイルを読めない、本文のファイルを消せない・書けない、使い方の誤り）。ツールが出した理由の行を、そのまま利用者に示す。
-   **ステップ 3（AC-17）:** 件名、要約部、末尾、落とす指定のどれを直しても、直すたびに、ファイルを書き終えてから 2 つを並べて呼び直し、通ってから質問し直す。今の「`paragraph` を呼び直して本文を作り直す」と「`check-body` を呼び直す」は、この 1 つにまとめる。
-   **ステップ 4（AC-18）:** `merge` の `--body-file` には、最後に通った `build-body` が `body:` に示したパスを渡す。`build-body` が通る前に承認を尋ねることも、止まった `build-body` の後でマージすることもしない。3.4 の 4 以降で止まった呼び出しの後は、前の回の本文のファイルが消えている。0〜2 で止まった呼び出し（使い方の誤り、`state.json` を読めない、作業ディレクトリの確かめ）は何も消さないので、前の回の本文のファイルが残る（AC-02 が、作業ディレクトリの確かめより前に何も消さないことを求めるため）。3 で止まった呼び出し（本文のファイルを消せない）の後も、消せなかったファイルが残る。そのため、前の回の本文を使わないことは、ツールではなく、この規則（最後に通った呼び出しのパスだけを使い、止まった後は、後の呼び出しが通るまで質問もマージもしない）が守る。

#### 3.8.2. `runpr.md`（F-006）

-   **ステップ 4 の項目 2（AC-20）:** 下書きで、件名、要約部、末尾を書く。PRE_MERGE に承認があるときは、承認の行のある要約部と、ない要約部の 2 つを書く。書き込みを終えた次の応答で、件名の確かめと `build-body` を並べて呼ぶ（3.8.1 と同じ）。`build-body` には、承認の行のある要約部を `--summary-file`、ない要約部を `--alt-summary-file` に渡す。承認がないときは `--summary-file` だけを渡す。2 つの要約部は、1 回の呼び出しで渡す。版ごとに呼び分けない。
    -   **承認したメッセージのファイル:** 件名のファイルと、最後に通った `build-body` が示した本文のファイル（`body:` と、あれば `alt-body:`）である。今の「承認の行のない版の本文を書く」と「版ごとの `check-body`」はなくなる。
    -   **拒否した行の質問:** 「すべて落としてマージへ進む」の落とす指定を渡す先を、`build-body` と `merge` に直す。
-   **止まったとき（AC-22）:** 部品を直して呼び直すのは、食い違い・部品の形・件名の形のとき。それ以外（訂正の行を読めない、落とす指定の誤り、作業ディレクトリの確かめ、そのほか）は、`mergepr discard` で準備を捨てて止まり、ツールが出した理由の行を報告する。`discard` も止まったときは、作業ディレクトリのパスと片付け方（`mergepr_guide.md` の 7 章）を報告する。どの場合も、PRE_MERGE のコミットも push もしない。
-   **マージの質問の修正（AC-21）:** 訂正の行を落とす答えでも、そのほかの修正の答えでも、答え 1 回につき、ファイルを書き終えてから、件名の確かめと `build-body` を 1 回ずつ並べて呼ぶ。そのうえで、AC-20 の版をすべて作り直して確かめてから、質問し直す。止まったときは AC-22 と同じ扱いである。今の「`paragraph` を呼び直す」（`.claude/commands/runpr.md:1580-1596`）と「版ごとの `check-body`」（`:1597-1611`）はなくなる。
-   **ステップ 4 の項目 4（AC-23〜AC-26、H-04）:** 次の順にする。
    1.  承認したメッセージのファイルを、詳細ディレクトリに `approved-<round>.subject` と `approved-<round>.body` としてコピーする（今と同じ）。`discard` は呼ばない。
    2.  PRE_MERGE の編集をする（今と同じ）。
    3.  PRE_MERGE が変えた文書のファイルだけを、パスで名指しして `git add -- <path>...` でステージし、`git commit` する。ステージには、作業ツリー全体やディレクトリを指す書き方（`git add -A`・`git add .`・`git commit -a` など）を使わない。
    4.  push の前に、`git diff --name-only <noted headRefOid> HEAD` が、手順 3 で名指ししたファイルだけを示すことを確かめる（同じコマンドを、今は push の後の範囲の確かめに使っている）。前の準備の作業ディレクトリ（`prepare` が示した `dir:` の、作業ツリーのルートからの相対の名前）で始まるパスが 1 つでもあれば、その時点で止まる。止まるときは push せず、4.4 の規則で準備を捨てて止まる（AC-25）。報告は、push していないコミットがブランチに残ること、次に `/runpr` を実行するとステップ 3 の始めの確かめ（`.claude/commands/runpr.md:595-606`）がそのコミットで止まるので、利用者がそのコミットを調べて取り除くまで進まないことを示す。
    5.  push する。head の変化を待つ（今と同じ）。
    6.  `mergepr prepare --protocol N --discard-state <state-file> <number>` を 1 回呼ぶ。`<state-file>` は前の準備の state ファイルである。
    7.  以降（`git diff --name-only` の確かめ、スレッドの読み直し、`merge`）は今と同じである。
-   **やり直しの `prepare` に進まずに出る経路（AC-24）:** 手順 1 のコピーから手順 6 までの間に、手順 6 に進まずにステップ 4 を出る経路では、前の準備を `mergepr discard` で捨ててから止まるか戻る。この規則は、経路を問わず 1 つの文で書く。今ある経路（コピーに失敗した、変更履歴のない文書で止まる、PRE_MERGE のコミットに失敗した、4 の確かめで止まる、push が拒まれて `git pull --rebase` してステップ 2 に戻る、push か `git pull --rebase` がそのほかの理由で失敗した、head の変化を待つのをやめた）は、その文の例として挙げる。
-   **やり直しの `prepare` が止まったとき（AC-26）:** `/runpr` は止まる。報告は、出力の決まった形の行（4.2）で分ける。
    -   **`mergepr: previous preparation discarded:` の行があり、`mergepr: work directory left:` の行がない:** ツールの誤りを報告し、片付けるものはないとする。
    -   **`mergepr: previous preparation discarded:` の行と `mergepr: work directory left:` の行がある:** 後者が示すパスと片付け方を報告する。
    -   **`mergepr: previous preparation discarded:` の行がない:** 前の準備を消せなかった（AC-10）か、引数や `--protocol` の誤りで何も消さずに止まった。前の準備の作業ディレクトリのパスと片付け方を報告する。前の `state.json` がないことを示す語（4.2）があるときも同じく報告する。渡したパスが違うだけで、前の準備が残っていることがあるためである。どの場合も、前の準備の作業ディレクトリがディレクトリとしてあるかを `test -d <dir>` で確かめ、その結果も報告する。
    -   **結果が分からない:** やり直しの `prepare` が、終了コードを読めないまま終わったとき（ハーネスが止めた、時間の上限に達した、背景に移った後に分からなくなった）は、同じコマンドを打ち直さない。呼び出しが終わったかどうかの確かめ方と、その間にしてよいことは、ハーネスの規則（3.8.1 のとおりアダプターに任せる）に従う。その規則で、呼び出しが終わって終了コードと出力を読めたと分かったときは、この項ではなく、ふつうの続きか上の 3 つの項で扱う。終わったと確かめられないときは、呼び出しがまだ続いていて、この後で新しい作業ディレクトリができうることも報告する。そのうえで、前の準備の作業ディレクトリがまだあるかを、パスがディレクトリとしてあるかの確かめ（`test -d <dir>`）で確かめて報告する。あわせて、新しい準備が残っていないかを確かめて報告し、止まる。前の準備を消した後、新しい作業ディレクトリの作成から後始末（3.5 の AC-11）までの間に止められると、そのディレクトリが残るためである。linked worktree では、残ったディレクトリが次の `/runpr` をステップ 3 で止める（下の、`mergepr-*` を `.gitignore` で無視しない理由の段落）。新しい作業ディレクトリは、前の準備と同じ親ディレクトリ（`workDirBase`、`internal/mergepr/mergepr.go:432-443`）に `mergepr-` で始まる名前で作られる（`:306`）。そこにある `mergepr-` で始まるディレクトリのうち前の準備のもの以外は、候補にすぎない。主のチェックアウトでは親ディレクトリが `.git` で、`git status --porcelain` に出ないので、ほかの PR の準備や、片付けが終わっていない準備（`cleanup` で終えるもの。`mergepr_guide.md` の 5.2）が前から残っていることがある。そこで、候補ごとに `state.json` を読み、その PR 番号と head が、この PR と手順 5 で push した head に一致するものだけを新しい準備として、その `state.json` を渡す `discard` を片付け方として報告する。一致しないものは、この実行の準備ではないとしてパスだけを報告し、片付け方を示さない。`state.json` がない、読めない、または目印のファイルがないものは、書き込みの途中で止められた新しい準備かもしれないが、どの準備かを示せないので、パスと、確かめたうえで手で消すほかないこと（`mergepr_guide.md` の 7 章）を報告する。

    片付け方は、`mergepr_guide.md` の 7 章が示すもの（`prepare` が表示した state ファイルを渡す `discard`、それも止まるなら確かめたうえで手で消す）である。どの場合も、PRE_MERGE のコミットは push 済みでブランチに残ること、`/runpr` を実行し直せば PRE_MERGE はすでに記録されていると分かることを報告する。

前の準備の作業ディレクトリは、PRE_MERGE のコミットから 6 までの間、作業ツリーに残る。linked worktree では、作業ツリーのルートの `mergepr-*` として残り、`.gitignore` で無視されない（`internal/mergepr/mergepr.go:432-443` の `workDirBase`、`.gitignore`）。この間に走る手順は次のとおりで、どれも作業ツリーが追跡していないファイルで止まらない。これは、作業ディレクトリがあることで手順が止まらないこと（AC-25 の後半）の根拠である。

-   **PRE_MERGE の編集と diff の記録の確かめ:** 文書のファイルと `git diff` の出力を読み書きするだけである（`docs/dev/conventions/requirements_process.md` の「Rechecking a record」）。
-   **`git commit` の pre-commit の hook:** ステージしたファイルにだけ当たる。`go-test` は Go のファイルが変わったときだけ走り、PRE_MERGE は Go のファイルを変えない（`.pre-commit-config.yaml:10-15`）。
-   **`git push`・`git pull --rebase`・`gh pr view`:** 追跡していないファイルを読まない。`git pull --rebase` が止まるのは、取り込むコミットが同じパスにファイルを加えるときだけで、`mergepr-` で始まる名前のファイルはリポジトリにない。
-   **作業ツリーがきれいかの確かめ:** この間には走らない。ステップ 3 の `git status --porcelain`（`.claude/commands/runpr.md:763-764`）は、ステップ 2 に戻った後に走るが、AC-24 で戻る前に準備を捨てるので、そこでは止まらない。

`mergepr-*` を `.gitignore` で無視する案は採らない。要件書 4.3 は、中断で残った作業ディレクトリを、linked worktree の `git status --porcelain` が示し、やり直した `/runpr` がステップ 3 で止まることを、残った準備に気づく手段としている。無視すると、この手段がなくなる。

#### 3.8.3. `mergemain.md`

`--protocol` の値だけを `main` の値 + 1 に直す（AC-15）。`mergemain-*` の呼び方は変えない（AC-14）。

### 3.9. 文書の更新（F-007）

-   **`mergepr_guide.md`（AC-28）:** 次の箇所を直す。
    -   4 章の図と表を、2.1 の変更後の並びにする。図から `paragraph` と `check-body` を消して `build-body` を置き、承認の後の矢印のラベル「(1)(2) で落とすなら paragraph から」（`docs/dev/guides/mergepr_guide.md:75`）を直す。表の行「`paragraph`・`check-body`」（`:98`）を「`build-body`」にする（ネットワーク操作なし、作業ディレクトリに書くだけ）。
    -   5.2 節の冒頭の説明とコマンドの一覧（`:123-134`）から `paragraph` と `check-body` を消し、`build-body` を足す。
    -   5.2 節の `#### paragraph` と `#### check-body` の節（`:193-205`）を消し、`#### build-body` の節を足す。その節は、受け取るもの（3.1）、件名と部品の形（3.2）、本文の組み立て（3.3）、処理の順序（3.4）、出力、止まる理由（4.2・4.3）を示す。
    -   5.2 節の `#### prepare [PR]` に `--discard-state` を足し、その振る舞い（3.5）と、止まったときに出る行（4.2）を示す。
    -   6.1 節の保証の行（`:324`）の `check-body` を `build-body` に直す。
    -   6.5 節の「訂正の確かめ」（`:395`）の「`paragraph` は 1〜3 を、`check-body` と `merge` は 1〜7 を」を「`build-body` と `merge` は 1〜7 を」に直し、`paragraph.txt` を読み返さない旨を消す。
    -   7 章の表と本文（`:418-419`・`:448`）を直し、`build-body` の止まる理由と、やり直しの `prepare` の止まる理由を足す。
    -   すべての `--protocol` の値を、`main` の値 + 1 にする。
-   **`CLAUDE.md`（AC-30）:** 「Declare, don't infer」の `mergepr` の訂正の行の例外の段落だけを直す。差分は次の 3 つに限る。
    -   段落の中の `paragraph` と `check-body` の名前を、すべて `build-body` にする。1f3992121 では 2 か所ある。`prepare`、`paragraph`、`check-body`、`merge` を並べた箇所（`CLAUDE.md:834`）と、「which `check-body` and `merge` compare」の箇所（`CLAUDE.md:837`）である。2 か所とも、この 1 つ目の変更に含める。
    -   「the subject and body files an agent writes」を、件名・本文の要約部・末尾のファイル（the subject, summary, and tail files an agent writes）にする。
    -   範囲（Scope）と境界（Boundary）に、`build-body` が本文の要約部と末尾の形（3.2）を確かめることを足す。範囲には、形の確かめが見るもの（LF、空行、NUL、CR、UTF-8 として不正なバイト列、先頭の BOM）を、境界には、形の違う部品を直さずに拒むことを足す。

    形の確かめは `corrections.go` に置く（2.2）ので、例外が挙げるファイルは変えない。
-   **`package_reference.md`（AC-31）:** `cmd/mergepr` の行の「(`paragraph`, `check-body`)」を「(`build-body`)」にし、`internal/mergepr` の行の「(`Tool.Paragraph`, `Tool.CheckBody`)」を「(`Tool.BuildBody`)」にする。外から使う名前の一覧に、足した名前（`Tool.Reprepare`、`BuildInputs`、`BuiltBody`、`BodyPart`、`BodyPartReason`、`BodyPartProblem`、`BodyPartError`、`BodyVersion`、`VersionMismatch`、`BodyMismatchError`、`PreviousDiscardedError`）を足す。
-   **そのほかの文書（AC-29）:** `.claude/commands/` の下の文書と `docs/dev/guides/` の下のガイドから、`paragraph` と `check-body` の呼び出しと、今あるサブコマンドとしての言及、本文の部品としての `paragraph.txt` を消す。1f3992121 で該当するのは、`mergepr.md`・`runpr.md`・`mergepr_guide.md` の 3 つである（`grep -rln 'check-body\|paragraph' .claude/commands docs/dev/guides` を読み、ほかの文書の「paragraph」が別の意味であることを確かめた）。

### 3.10. コンポーネントの責務

| ファイル | 新規・変更 | 責務 |
|---|---|---|
| `internal/mergepr/corrections.go` | 変更 | 部品の形の確かめ（3.2）、本文の版の組み立て（3.3）、確かめ 4〜7 の切り出しと `checkCorrections` の合成（3.7）、`expectedBlock` への改名、`paragraphBytes` の削除。 |
| `internal/mergepr/mergepr.go` | 変更 | `Tool.BuildBody` の処理の順序（3.4）と本文のファイルの書き込み。`Tool.Reprepare`（3.5）。`Discard` と共有する削除の関数。`Tool.Paragraph`・`Tool.CheckBody` の削除。`Protocol` の値。 |
| `internal/mergepr/errors.go` | 変更 | 4.1 の型と番兵。 |
| `cmd/mergepr/main.go` | 変更 | 2 回目の指定を拒むフラグの値の型、`build-body` と `prepare --discard-state` の形、出力、誤りの行（4.2）、使い方の誤りの文。 |
| `cmd/mergepr/docs_test.go`・`cmd/mergepr/main_test.go` | 変更 | 3.11 のとおり。 |
| `internal/mergepr/mergepr_test.go`・`internal/mergepr/corrections_test.go` | 変更 | 3.11 のとおり。 |
| `.claude/commands/mergepr.md`・`runpr.md`・`mergemain.md` | 変更 | 3.8。 |
| `docs/dev/guides/mergepr_guide.md` | 変更 | 3.9。 |
| `CLAUDE.md`・`docs/dev/conventions/package_reference.md` | 変更 | 3.9。 |

### 3.11. 変わる既存のテスト（H-06）

-   **`cmd/mergepr/docs_test.go`:**
    -   `definitionCalls`（`:39-43`）の `mergepr.md` の行を `prepare`・`build-body`・`merge`・`cleanup`・`discard` に、`runpr.md` の行を `prepare`・`build-body`・`cleanup`・`discard` にする。文書に `paragraph` や `check-body` の呼び出しが残れば、`TestDocumentedInvocationsParse` が使い方の誤りとして見つける（AC-13 で知らないサブコマンドになるため）。
    -   `placeholderValues`（`:106-123`）に、文書が使う部品のファイルの置き換え先（`<summary-file>`、`<alt-summary-file>`、`<tail-file>`）を足す。やり直しの `prepare` は、`--discard-state <state-file>` として既存の `<state-file>` を使う。
    -   地の文での `paragraph` や `check-body` への言及を確かめるテストは足さない。消した名前が文書にないことを確かめるテストは、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」が禁じている。AC-29 は、PR の差分の読み取りと 7.4 の確かめで扱う。
    -   `TestDocumentedProtocolMatches` は変えない。`Protocol` を上げれば、文書の `--protocol` の値の食い違いを見つける。
-   **`cmd/mergepr/main_test.go`:** `TestParseRequiresProtocol` の表（`:26-140`）の `paragraph`・`check-body` の行を、`build-body` とやり直しの `prepare` の行に置き換える。2 回目の指定の拒否、要約部の数の誤り、`paragraph`・`check-body` が知らないサブコマンドになることの行を足す。`TestPrintErrorListsCorrectionMismatch`（`:255`）に、版ごとの見出しの行（4.2）の場合を足す。やり直しの `prepare` の行（4.2）を確かめる場合を足す。
-   **`internal/mergepr/mergepr_test.go`:** `TestParagraph`（`:1317`）、`TestParagraphKeepsForgedWorkDirectory`（`:1383`）、`TestCheckBody`（`:1433`）を、`BuildBody` のテストに置き換える。3 つのテストの場合は、`BuildBody` のテストで同じ規則を確かめる場合として引き継ぐ。テストの削除になるので、`CLAUDE.md` の「Deleting a test is a claim that must be checked」に従い、削除のコミットを分けてカバレッジを比べる。`Reprepare` のテスト（7.1）を足す。今の `Prepare` を呼ぶテストは変えない。
-   **`internal/mergepr/corrections_test.go`:** `paragraphBytes` を確かめる表（`:454`）を、本文の組み立ての表に置き換える（7.1）。`checkCorrections` を呼ぶ 5 か所は変えない（3.7）。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 誤りの型と番兵

```go
// errInvalidBodyPart reports a summary, alternative summary, or tail file
// that is not of the accepted form. Its message starts with "body part: ".
var errInvalidBodyPart = errors.New("body part: not of the accepted form")

// errPreviousNotDiscarded reports that prepare --discard-state could not
// remove the previous preparation, so it read no PR and created nothing.
var errPreviousNotDiscarded = errors.New("cannot discard the previous preparation; nothing was prepared")

// BodyPart names a part: summary, alt-summary, or tail. A subject path
// equal to an output path is reported as the part subject.
type BodyPart int

// BodyPartReason names why a part is not of the accepted form.
type BodyPartReason int

// BodyVersion names a version of the body: body or alt-body.
type BodyVersion int

// BodyPartError lists, for each part that failed, why it failed. It never
// holds the part's content. Unwrap returns errInvalidBodyPart.
type BodyPartError struct {
	Parts []BodyPartProblem // in the order subject, summary, alt-summary, tail
}

// BodyPartProblem is one failed part and its reasons, in the fixed order
// of BodyPartReason.
type BodyPartProblem struct {
	Part    BodyPart
	Reasons []BodyPartReason
}

// BodyMismatchError lists the versions of the body that did not pass the
// correction check, in the order body, alt-body. Unwrap returns
// errCorrectionMismatch.
type BodyMismatchError struct {
	Versions []VersionMismatch
}

// VersionMismatch is one version that failed and why.
type VersionMismatch struct {
	Version  BodyVersion
	Mismatch *CorrectionMismatchError
}

// PreviousDiscardedError wraps a Reprepare error that happened after the
// previous preparation was removed. Dir is the removed work directory;
// LeftDir is the new work directory Reprepare created but could not remove,
// or empty. Unwrap returns Err.
type PreviousDiscardedError struct {
	Dir     string
	LeftDir string
	Err     error
}
```

-   **列挙の語:** `BodyPart`・`BodyPartReason`・`BodyVersion` は、文字列を中身から読まない列挙の型で、出力の語は `String` が返す。
    -   `BodyPart`: `subject`・`summary`・`alt-summary`・`tail`（`subject` は `output-path` の理由だけに使う）。
    -   `BodyVersion`: `body`・`alt-body`。
    -   `BodyPartReason`（この順に並べる）: `output-path`（本文のファイルのパスと同じ）、`same-as-summary`（別の要約部が本文の要約部と同じパス）、`empty`（要約部が 0 バイト）、`nul`、`cr`、`invalid-utf8`、`bom`、`no-final-lf`、`leading-empty-line`、`trailing-empty-line`。
-   **件名:** 件名の形の誤りは、今の `errInvalidSubject` をそのまま使う。
-   **`BodyMismatchError` の文:** `Error` は、今の `CorrectionMismatchError` の文と同じく `correction check: the message does not match the PR's correction lines: ` で始め、続けて版ごとに `<version>: ` と理由の数を `; ` で区切って並べる。
-   **git を読めないとき:** 確かめ 7 で git を読めないと、`build-body` は `errCorrectionUnreadable` を包まずに返す（3.4 の 6）。最後の誤りの行は今と同じく `correction check: cannot read` で始まり、版の見出しの行は出さない。
-   **`PreviousDiscardedError` の `Unwrap`:** 包んだ誤りを返す。`printError` が `errors.AsType` で見つける今の型（`*NumberIssuesError`・`*CorrectionMismatchError`。`cmd/mergepr/main.go:89-121`）の行は、包んだ後も今と同じく出る。`LeftDir` は、`Prepare` の後始末（`internal/mergepr/mergepr.go:312-320`）が新しい作業ディレクトリを消せなかったとき、誤りの文からではなく、型の値として受け取る。今の後始末はパスを誤りの文に入れるだけなので、`Prepare` と `Reprepare` が共有する内部の準備の関数が、消せなかったディレクトリを値として返す形にする。指定のない `prepare` の誤りの文は、今とバイト単位で同じに保つ（AC-12）。

### 4.2. 誤りの出力の形

誤りの行は、今と同じく `mergepr: ` で始め、`printError`（`cmd/mergepr/main.go:85-124`）が出す。足す行は次のとおりである。

| 場面 | 出す行 |
|---|---|
| 部品の形（AC-06） | 誤りのある部品と理由ごとに `mergepr: body part: <part>: <reason>`。最後に誤りの行。 |
| 版の食い違い（AC-04） | 通らなかった版ごとに、見出しの行 `mergepr: build-body: <version>: does not pass the correction check` を出し、続けて今の `check-body` と同じ理由の行（`mergepr: correction check: missing: …`・`extra: …` など）を出す。最後に誤りの行。 |
| 落とす指定の誤り（AC-05） | 今の `paragraph` と同じ行（`mergepr: correction check: names no line: …` と、宣言のない拒否した行ごとの `mergepr: correction rejected: …`）。版の見出しの行は出さない。 |
| 前の準備を消した後に `prepare` が止まる（AC-11） | 最初に `mergepr: previous preparation discarded: <dir>`。新しい作業ディレクトリを消せなかったときは、続けて `mergepr: work directory left: <dir>`。そのあとに、今の `prepare` と同じ行。 |
| 前の準備を消せない（AC-10） | `mergepr: cannot discard the previous preparation; nothing was prepared: <理由>`。前の `state.json` がないときは、`<理由>` が `previous state file not found` で始まる。 |

-   **出さないもの（AC-08）:** 本文の要約部、別の要約部、末尾、件名の行のうち、予約の接頭辞で始まらない行は出さない。部品の形の誤りは、部品の名前と理由の語だけを出す。予約の接頭辞で始まる行は、今と同じく表示形（`mergepr_guide.md` の 6.5 節）で出す。
-   **件名の予約の行:** 件名に予約の接頭辞で始まる行があると、件名はどの版にも共通なので、同じ `extra:` の行が版ごとの見出しの下に 1 回ずつ出る。版ごとに理由をそろえて示すためで、同じ行が版ごとに繰り返し出るのは誤りではない。
-   **`<dir>` の値:** 作業ディレクトリのパスで、`prepare` が改行を含まないことを確かめたものである（`internal/mergepr/mergepr.go:302-305`）。
-   **指定がない `prepare`:** 足す行はどれも出さない（AC-12）。

### 4.3. 呼び出し側が止まり方を区別する手掛かり

`mergepr.md` と `runpr.md` は、止まり方を次の手掛かりで区別する（AC-19・AC-22・AC-26）。手掛かりは、出力の行の始まりだけである。

`build-body` の止まり方:

| 止まり方 | 手掛かり |
|---|---|
| 食い違い | `mergepr: build-body: ` で始まる見出しの行がある。 |
| 部品の形 | `mergepr: body part: ` で始まる行がある。 |
| 件名の形 | 誤りの行が `mergepr: squash subject is not a non-empty single line` である。 |
| 落とす指定の誤り | `mergepr: correction check: names no line:` か `mergepr: correction rejected:` で始まる行があり、見出しの行がない。 |
| 訂正の行を読めない | 誤りの行が `mergepr: correction check: cannot read` で始まる。 |
| そのほか | 上のどれでもない（作業ディレクトリの確かめ、入力のファイルを読めない、本文のファイルを消せない・書けない、使い方の誤り）。 |

件名の形の誤りと部品の形の誤りは、範囲を読む前（3.4 の 4）に止まるので、食い違いや落とす指定の誤りと同じ呼び出しで出ることはない。

やり直しの `prepare` の止まり方は、3.8.2 の AC-26 の項に示した、`mergepr: previous preparation discarded: `・`mergepr: work directory left: `・`mergepr: cannot discard the previous preparation` で始まる行の有無で区別する。

### 4.4. `/runpr` が準備を捨てる規則

3.8.2 の AC-22・AC-24・AC-25 で準備を捨てるときは、今の `runpr.md` の止まり方と同じく `mergepr discard --protocol N --state <state-file>` を呼ぶ。`discard` も止まったときは、作業ディレクトリのパスと片付け方（`mergepr_guide.md` の 7 章）を報告して止まる。

## 5. セキュリティ考慮事項 (Security Considerations)

-   **製品のセキュリティ:** N/A（`docs/dev/security.md`）。要件書 4.2 のとおり、`yt-dlp`・API キー・キャッシュ・LLM の API・字幕を扱わない。
-   **開発ツールの信頼境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）:** 変えないもの（PR の材料はデータであること、受け付けない文字を含む訂正の行を本文に入れないこと、`merge` が確かめ直したバイト列で `--match-head-commit` を付けてマージすること）は、どれも変えない。

脅威と、それを止める確かめを示す。矢印 A → B は「A を B が止める」を表す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    T1["要約部か末尾の<br>予約の接頭辞の行"]
    T2["形の違う部品"]
    T3["前の回の本文による<br>承認やマージ"]
    T4["偽の state ファイル"]
    T5["コミットに入る<br>前の準備"]

    C1["訂正の確かめ"]
    C2["部品の形の確かめ"]
    C3["本文のファイルの<br>消去と書き込みの順序"]
    C4["checkWorkDir"]
    C5["名指しのステージと<br>push の前の確かめ"]

    T1 --> C1
    T2 --> C2
    T3 --> C3
    T4 --> C4
    T5 --> C5

    class T1,T2,T3,T4,T5 problem
    class C1,C4 process
    class C2,C3,C5 enhanced

    subgraph Legend["Legend"]
        L1["脅威"]
        L2["今もある確かめ"]
        L3["本書で足す確かめ"]
    end
    class L1 problem
    class L2 process
    class L3 enhanced
```

-   **予約の接頭辞の行（T1）:** 今の `check-body` と同じく、本文の予約の接頭辞の行がブロックとバイト単位で一致しなければ通らない（AC-03）。`build-body` は版ごとに、`merge` は渡された 1 つの本文に、同じ関数で確かめる。
-   **前の回の本文（T3）:** `merge` は、本文の要約部が前の回のものかを調べない（`internal/mergepr/mergepr.go:462-545` の `Tool.Merge`。H-02）。そのため、`build-body` は、作業ディレクトリの確かめに通った後に止まった呼び出しでは前の回の本文を残さず（3.4。それより前で止まったときと、3 で消せなかったときは残る）、文書は最後に通った呼び出しの出力のパスだけを使う（3.8.1）。部品の書き込みを先の応答で終えるのも（3.8.1）、前の回の部品で本文を作らないためである。
-   **偽の state ファイル（T4）:** `build-body` の書き込みと、やり直しの `prepare` の削除は、どちらも `checkWorkDir` を通す。消す先は、`state.json` の値ではなく、ファイルのあるディレクトリの位置、`mergepr-` の接頭辞、目印のファイルの一致で決まる（要件書 4.2）。本文のファイルは、すでに何かがある名前には作らない（3.4 の排他の作成）。
-   **前の準備がコミットに入る（T5）:** 3.8.2 の項目 4 の 3 と 4。主のチェックアウトでは作業ディレクトリは `.git` の中にあり、git が追跡できない。

## 6. 処理フロー (Processing Flow Details)

### 6.1. `build-body` の処理

矢印 A → B は「A の後に B を行う」を表し、ラベルは分岐の条件である。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    S(["build-body"]) --> P0{"引数の解析"}
    P0 -->|"誤り"| U["使い方の誤り<br>（何も読まない）"]
    P0 -->|"通る"| P1{"state.json と<br>作業ディレクトリの確かめ"}
    P1 -->|"誤り"| E1["止まる<br>（何も消さない）"]
    P1 -->|"通る"| P2{"前の回の本文の<br>ファイルの消去"}
    P2 -->|"消せない"| E5["止まる<br>（パスを示す）"]
    P2 -->|"消した"| P3{"件名と部品の形"}
    P3 -->|"誤り"| E2["止まる<br>（件名か部品と理由）"]
    P3 -->|"通る"| P4{"期待するブロック"}
    P4 -->|"読めない・落とす指定の誤り"| E3["止まる"]
    P4 -->|"通る"| P5{"版ごとの組み立てと<br>訂正の確かめ"}
    P5 -->|"どれかが通らない"| E4["止まる<br>（版ごとの理由）"]
    P5 -->|"すべて通る"| P6{"本文のファイルの書き込み"}
    P6 -->|"失敗"| E6["書いたものを消して止まる"]
    P6 -->|"書いた"| O(["パスと行数を出す"])

    class P0,P1,P4 process
    class P2,P3,P5,P6 enhanced

    subgraph Legend["Legend"]
        L1["今の処理を使う段階"]
        L2["本書で足す段階"]
    end
    class L1 process
    class L2 enhanced
```

### 6.2. やり直しの `prepare` の処理

矢印 A → B は「A の後に B を行う」を表し、ラベルは分岐の条件である。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    S(["prepare --discard-state"]) --> D{"前の準備の削除<br>（discard と同じ確かめ）"}
    D -->|"消せない"| E1["止まる<br>（PR を読まない）"]
    D -->|"消した"| P{"今の prepare"}
    P -->|"止まる"| E2["止まる<br>（消したことを示す行を足す）"]
    P -->|"通る"| O(["今と同じ出力"])

    class P process
    class D enhanced

    subgraph Legend["Legend"]
        L1["今の処理"]
        L2["本書で足す段階"]
    end
    class L1 process
    class L2 enhanced
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **件名と部品の形（AC-06）:** 3.2 の各規則と 4.1 の各理由について、通る形と、その規則だけに反する形の組で確かめる。件名の形の誤りがあると部品の誤りを示さないことも確かめる。
-   **本文の組み立て（AC-01）:** 3.3 の表の 4 つの場合を確かめる。末尾が空でない 2 つの場合は、今の手順の本文（空行で終わる要約部、`paragraphBytes` の返すバイト列、末尾をつなげたもの）と、バイト単位で一致することを確かめる。`paragraphBytes` は消すので、期待するバイト列は、消す前のコミットの `paragraphBytes` で作ってテストの表に置く。
-   **確かめの規則（AC-03〜AC-05）:** 今の `TestCheckBody` と `TestParagraph` の場合を、`BuildBody` で確かめる。版が 2 つのとき、片方だけが通らない場合に、どちらの版も書かれず、通らなかった版の見出しが出ることを確かめる。git を読めないときに、版の見出しなしで止まることを確かめる。
-   **書くものと消すもの（AC-02・AC-07）:** 前の回の本文のファイルを置いてから、各段（3.4 の 1〜7）で止まる場合を作り、止まった段に応じて前の本文が残るか消えるかを確かめる。`state.json` を移した場合と、目印のファイルがない場合に、何も書かず何も消さないことを確かめる。書き込みの失敗は、今の `writeFile` の差し替え（`internal/mergepr/mergepr.go:238-240`）と同じく、差し替えられる変数で起こす。
-   **`Reprepare`（AC-09〜AC-11）:** 偽の `Runner` で、前の準備を消した後に PR の読み取りが始まること、消せないときに `gh` を呼ばないこと、前の `state.json` がないときの理由の語、消した後の各段で止まったときに `PreviousDiscardedError` が返ること、新しい作業ディレクトリを消せないときに `LeftDir` が入ることを確かめる。
-   **指定のない `prepare`（AC-12）:** 今の `TestPrepare` の系列が変わらずに通ることで確かめる。
-   **解析と出力（AC-02・AC-13）:** `TestParseRequiresProtocol` の表と、`printError` のテストで、3.11 の場合を確かめる。

### 7.2. 結合テスト

`internal/mergepr` の今の結合の仕方（実際の git のリポジトリを `test_helpers_git.go` で作る）で、`BuildBody` の後に `Merge` の確かめ直しが同じ本文を通すことを確かめる。`gh pr merge` は今と同じく偽の `Runner` で受ける。

### 7.3. セキュリティのテスト

-   要約部か末尾に予約の接頭辞の行を置くと通らないこと（AC-03）。
-   3.4 の 4 以降で止まった呼び出しの後に、前の回の本文のファイルが残らないこと（AC-02）。
-   偽の state ファイル（移したもの、接頭辞のないディレクトリ、目印のないディレクトリ）で、`build-body` が書かず、やり直しの `prepare` が消さず PR を読まないこと（AC-07・AC-10）。
-   本文のファイルの名前に、3.4 の 3 の後でシンボリックリンクが置かれていると、上書きせずに止まること。
-   本文のファイルがあるときに、部品がそのハードリンクかシンボリックリンクなら、`output-path` で止まり、前の回の本文から本文を作らず、本文のファイルも残さないこと。
-   誤りの出力に、予約の接頭辞で始まらない件名と部品の行が出ないこと（AC-08）。

### 7.4. 受け入れ基準の検証

| AC | 検証 | 方法 |
|---|---|---|
| AC-01〜AC-08 | test | 7.1・7.3 |
| AC-09〜AC-12 | test | 7.1 |
| AC-13 | test | `TestParseRequiresProtocol` |
| AC-14 | test | 既存の `merge`・`cleanup`・`discard`・`mergemain-*` のテストが、使い方の誤りの文のほかは変えずに通ること |
| AC-15 | test | `TestDocumentedProtocolMatches`・`TestProtocolToolsAgree` |
| AC-16〜AC-26 | manual | `mergepr.md` と `runpr.md` の差分を PR のレビューで読む。呼び出しの形は `TestDocumentedInvocationsParse` が確かめる |
| AC-27 | manual | `runpr.md` の手順を数える |
| AC-28・AC-29 | manual | 文書の差分を読む。実装の PR で、`grep -rn 'check-body\|paragraph' .claude/commands docs/dev/guides` の出力を一度読み、消したサブコマンドと `paragraph.txt` への言及が残っていないことを記録する |
| AC-30 | diff | `CLAUDE.md` の差分が例外の段落の 3 つの変更に限ること。記録した diff の読み取りで確かめる（`requirements_process.md` の「`diff` verification」） |
| AC-31 | manual | `package_reference.md` の 2 つの行を読む |

## 8. 実装の優先順位 (Implementation Priorities)

プロトコル番号を上げる変更と、それを呼ぶ文書の変更は、同じ PR に置く。番号を上げた `mergepr` と古い文書は組み合わせられないためである（要件書 4.4）。

1.  **`internal/mergepr`:** 確かめ 4〜7 の切り出しと `expectedBlock` への改名（振る舞いを変えない）。続けて、部品の形の確かめと本文の組み立て、`BuildBody`、`Reprepare` を足す。
2.  **`cmd/mergepr`:** `build-body` と `--discard-state` の解析と出力、誤りの行。
3.  **`Protocol` を上げ、手順の文書を切り替える:** `main` の値 + 1。`mergepr.md`・`runpr.md`・`mergemain.md`・`mergepr_guide.md`。
4.  **消すもの:** `paragraph`・`check-body`、`Tool.Paragraph`・`Tool.CheckBody`・`paragraphBytes`、そのテスト（削除のコミットを分けてカバレッジを比べる）。3 より後に置くのは、カバレッジの比べが削除の前後どちらでもテストが通ることを求め、文書が消したサブコマンドを呼んでいると文書のガードが落ちるためである。
5.  **残りの文書:** `CLAUDE.md`・`package_reference.md`。

利用者は、この PR の `/runpr` が最初に `mergepr` を呼ぶ前に、この PR のブランチから `mergepr` を入れ直し、マージの直後に `main` から入れ直す（`mergepr_guide.md` の「番号を上げる PR での入れ直し」）。PR の分け方は実装計画で決める。

## 9. 将来の拡張性 (Future Extensibility)

-   **件名の形の確かめをツールに移す:** 本書は移さない（要件書 2.3）。移すときは、`build-body` が件名の形も確かめれば、並べて呼ぶ 2 つの呼び出しが 1 つになる。[ADR-0035](../../dev/adr/0035-language-policy.md) の件名の形の定義の置き場所を変える判断になる。
-   **次の 1 手を返すサブコマンド（#1384）:** `build-body` の止まり方の区別（4.3）を、呼び出し側が行の始まりで読む代わりに、ツールが種類として返す形にできる。本書は出力の契約を今の `mergepr` の行の形に揃え、種類の行は足さない。

## 付録 A. 申し送りへの対応

| 項目 | 対応 |
|---|---|
| H-01 | 3.1。サブコマンドは `build-body`、要約部は `--summary-file` と `--alt-summary-file`、出力は `body:` と `alt-body:` の行、本文のファイルは作業ディレクトリの中の固定の名前（1.2 の決定 3）。 |
| H-02 | 3.2〜3.4。部品は厳格な形で受け、空行はツールが入れる（1.2 の決定 2）。末尾が空のときは本文が空行で終わらない（3.3）。前の回の本文は、作業ディレクトリの確かめの後に最初に消し、すべての版が通ったときだけ書く（3.4）。 |
| H-03 | 3.5・3.7。`prepare --discard-state FILE`。`Discard` と共有する削除の関数を、引数の解析の後、PR を読む前に呼ぶ。 |
| H-04 | 3.8.2。PRE_MERGE のコミットは名指しのステージにし、push の前に範囲のファイルを確かめる。その間に走る手順が、追跡していない作業ディレクトリで止まらないことも確かめた。`.gitignore` で無視する案を採らない理由も同じ節に示す。 |
| H-05 | 1.2 の決定 1 と 3.8.1。`&&` でつながず、部品の書き込みを終えた次の応答で、2 つの `shell-run` を並べて呼ぶ。Antigravity の規則 3・4 に触れず、ハーネスごとに書き分けない。サンドボックスと昇格はアダプタの規則に任せる。 |
| H-06 | 3.11。`definitionCalls` と `placeholderValues` を直す。地の文の言及を確かめるテストは足さず、レビューと 1 回の `grep` で確かめる。`CLAUDE.md` の例外の段落は 3.9 のとおり直す。 |

## 変更履歴

- 2026-12-15 承認（isseis、#1421）
