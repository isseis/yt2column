# 要件定義書：/runpr のマージ時の mergepr の段を統合する

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-14 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`/runpr` と `/mergepr` がマージまでに呼ぶ `mergepr` の段を減らすための要件を定める。具体的には、次の 3 点を定める。

-   承認の質問の前の段（訂正のブロックを作る `paragraph`、本文の連結、確かめの `check-body`）を、本文を組み立てて確かめる 1 回の呼び出しにまとめる。
-   PRE_MERGE の後の準備のやり直し（`discard` と `prepare`）を、`prepare` の 1 回の呼び出しにまとめる。
-   置き換えた `paragraph` と `check-body` を消し、`mergepr.md`・`runpr.md`・利用ガイドを新しい呼び出しに合わせる。

対応 issue: [#1383](https://github.com/isseis/yt2column/issues/1383)（親 issue: [#1379](https://github.com/isseis/yt2column/issues/1379)。関連: [#1380](https://github.com/isseis/yt2column/issues/1380)・[#1384](https://github.com/isseis/yt2column/issues/1384)）

**背景:**

親 issue #1379 は、過去 9 回の `/runpr` のトランスクリプトを集計した。所要時間の大半はモデルの往復の積み重ねで、往復の 79% はツールを 1 つだけ呼ぶ往復だった。その原因の 1 つが、マージの時の `mergepr` の段を別々の往復で呼ぶことである（9 回で `prepare` 10 回、`discard` 9 回、`paragraph` 6 回、`check-body` 6 回）。今の呼び方には、次の性質がある。

-   **承認の前の段:** `/runpr` のステップ 4 は、`mergepr.md` のステップ 1〜2 を実行する（`.claude/commands/runpr.md:1256-1267`）。その中で、次の段を順に、別々の往復で呼ぶ（`.claude/commands/mergepr.md:48-216`）。

    | 順 | 段 | 実行者 | 場所 |
    |---|---|---|---|
    | 1 | `prepare`：PR を確かめ、材料を作業ディレクトリに書く | ツール | `internal/mergepr/mergepr.go:250-344` |
    | 2 | 件名、要約、末尾（`Closes #N` の行とトレーラー）のファイルを書く | モデル | `.claude/commands/mergepr.md:188-193` |
    | 3 | `paragraph`：落とす指定を当てはめた訂正のブロックを `paragraph.txt` に書く | ツール | `internal/mergepr/mergepr.go:388-406` |
    | 4 | 要約、`paragraph.txt`、末尾を `cat` でつなげて本文のファイルを作る | シェル | `.claude/commands/mergepr.md:193-197` |
    | 5 | 件名の形を確かめる | シェル | `.claude/commands/_context.md` の「Checking a squash subject」 |
    | 6 | `check-body`：件名と本文に訂正の確かめを行う | ツール | `internal/mergepr/mergepr.go:412-430` |

    PRE_MERGE に承認があるときは、承認の行のない版の本文も作り、`check-body` を本文の版ごとに呼ぶ（`.claude/commands/runpr.md:1256-1263`・`:1304-1313`）。

-   **承認の質問での修正:** 訂正の行を落とす答えでは、`paragraph` を呼び直し、本文の両方の版を作り直して、版ごとに `check-body` を呼ぶ（`.claude/commands/runpr.md:1580-1596`）。そのほかの自由記述の修正でも、版ごとに `check-body` を呼ぶ（`.claude/commands/runpr.md:1597-1611`）。
-   **PRE_MERGE の後の準備のやり直し:** 答えが PRE_MERGE を記録するときは、承認したメッセージのファイルを詳細ディレクトリに写して `discard` を呼ぶ。その後、PRE_MERGE をコミットして push し、PR の head が変わるのを待ってから `prepare` を呼び直す（`.claude/commands/runpr.md:1850-1869`）。`discard` は、`state.json` が記録した作業ディレクトリだけを、出どころを確かめてから消す（`internal/mergepr/mergepr.go:660-672`・`:634-658`）。
-   **確かめの規則:** `paragraph` と `check-body` は、ネットワークに触れず、範囲の訂正の行を git から読み直す（`internal/mergepr/mergepr.go:381-387`・`:408-411`）。`check-body` は、件名に訂正の行がないこと、本文の訂正の行がブロックとバイト単位で順に一致し、1 つの段落をなし、git が読むトレーラーを変えないことを確かめる（`docs/dev/guides/mergepr_guide.md` の 6.5 節）。`merge` は、マージの前に同じ確かめをもう一度行う（`internal/mergepr/mergepr.go:500-507`）。
-   **プロトコル番号:** 今の値は `4` である（`internal/mergepr/mergepr.go:64`）。引数・出力・終了コードの契約を変えたら番号を上げる（`docs/dev/guides/mergepr_guide.md` の 8 章、`CLAUDE.md` の「Protocol numbers」）。

**本書の記述範囲:** 本書は、次の事項を定める。

-   本文を組み立てて確かめる呼び出し（以下、組み立ての呼び出し）が受け取るもの、書くもの、確かめること、止まるときの振る舞い。
-   `prepare` の準備のやり直しの振る舞い。
-   `paragraph` と `check-body` の削除と、プロトコル番号の扱い。
-   `mergepr.md` と `runpr.md` で切り替える箇所と、変えないこと。

次の事項は `02_architecture.md` で決める。

-   組み立ての呼び出しのサブコマンドの名前、フラグの形、出力の形、本文のファイルの置き場所と名前。
-   要約と末尾の部品の受け付ける形（末尾の改行と空行の扱い）。
-   `prepare` の準備のやり直しの指定の形。
-   呼び出し箇所を固定しているガードのテストの直し方。

設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1383 で決めたこと:**

-   **モデルが件名と本文を書く部分以外の段を 1 回の呼び出しにまとめる。**
    -   理由: 1 回のマージで約 4 往復かかる `mergepr` の段を、1〜2 往復にするためである。
-   **`mergepr` の契約を変えるときは、利用ガイドを更新し、プロトコル番号の規則に従う。**
    -   理由: 道具の引数・出力・終了コードは、文書が読む契約だからである（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。

**要件定義の際に決めたこと（2026-12-14）:**

-   **プロセス:** 完全プロセスをとる。
    -   除外の判断: 除外の対象である。`mergepr` に手を入れる変更で、開発ツールの信頼境界の変更（`docs/dev/conventions/requirements_process.md` の「Simple Process」の「Excluded changes」、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に当たる。
    -   理由: 除外の対象なので完全プロセスを推奨し、人もそれを選んだ。除外の判断を覆してはいない。
    -   ADR: なし。プロセスの選択はこのタスクの中で閉じるためである。
-   **承認の前の 3 つの段を 1 回にまとめる:** `paragraph`、本文の連結、`check-body` を、組み立ての呼び出しの 1 回にする。組み立ての呼び出しは、要約、訂正のブロック、末尾から本文を作って確かめる。承認の行のない版の本文も、同じ 1 回で作って確かめる（F-001）。件名の形の確かめはツールに移さず、今の手順のまま、組み立ての呼び出しと同じ往復で呼ぶ（F-005）。
    -   理由: 本文の連結をツールが行えば、モデルは訂正のブロックを見て扱う必要がなくなり、連結の誤りで確かめをやり直すこともなくなるためである。件名の形の確かめをツールに移すと、件名の形の定義を `_context.md` の 1 つの節に置いた [ADR-0035](../../dev/adr/0035-language-policy.md) の決定に触れる。一方、移さなくても、組み立ての呼び出しと並べて呼べば往復は増えない。`paragraph` と `check-body` だけをまとめて連結をモデルに残す案では、連結の段の往復が残る。
    -   ADR: なし。サブコマンドの組み方はツールの契約で、仕様は利用ガイドが持つためである。訂正の行を引き継ぐ決定（[ADR-0039](../../dev/adr/0039-adr-writing-criteria.md) の決定 6）と、確かめを `prepare` と `merge` に置く決定（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）は変えない。
-   **PRE_MERGE の後の準備のやり直しを 1 回にまとめる:** `prepare` に、前の準備を捨ててから準備する指定を足す。`/runpr` は、PRE_MERGE をコミットする前に `discard` を呼ばず、やり直しの `prepare` で前の準備を捨てる（F-002、F-006）。
    -   理由: PRE_MERGE は、タスク文書の承認と計画の PR 番号の記入で、ほとんどの実行に現れる。そのため、`discard` の 1 往復を毎回減らせる（集計で 9 回中 9 回）。
    -   ADR: なし。サブコマンドの組み方はツールの契約で、仕様は利用ガイドが持つためである。
-   **`paragraph` と `check-body` を消す:** 組み立ての呼び出しで置き換えるサブコマンドは残さない（F-003）。
    -   理由: プロトコル番号はどのみち上がり、`/mergepr` と `/runpr` を両方とも切り替えるので、使う所が残らない。同じ確かめに 2 つの道を保つ費用だけが残るためである。
    -   ADR: なし。サブコマンドの組み方はツールの契約で、仕様は利用ガイドが持つためである。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   `/runpr` と `/mergepr` のマージで、承認の質問の前の `mergepr` の呼び出しを、`prepare` と組み立ての呼び出しの 2 回にする。
-   PRE_MERGE の後の準備のやり直しを、`prepare` の 1 回の呼び出しにする。
-   その際、訂正の行の確かめが今保証していること（承認の前の確かめ、マージの前の確かめ直し、マージの後の照合）を変えない。

### 2.2. スコープ (In Scope)

-   `mergepr` への組み立てのサブコマンドの追加と、`paragraph`・`check-body` の削除。
-   `mergepr prepare` への準備のやり直しの指定の追加。
-   `mergepr` のプロトコル番号の引き上げ。
-   `mergepr.md` と `runpr.md` の呼び出しの切り替え。
-   `docs/dev/guides/mergepr_guide.md`、`CLAUDE.md` の `mergepr` の訂正の行の例外の段落、`docs/dev/conventions/package_reference.md` の更新。

### 2.3. スコープ外 (Out of Scope)

-   **件名の形の確かめをツールに移すこと:** 1 章の「要件定義の際に決めたこと」のとおり、移さない。
-   **`discard` を呼ぶほかの箇所:** 止まるときや、マージしない答えのときに `discard` を呼ぶ箇所（`.claude/commands/runpr.md:1039-1076`・`:1620-1670` など）は変えない。止まる前の 1 回であり、往復をまとめても次の手が残らないためである。
-   **`merge`・`cleanup`・`discard`・`mergemain-*` の振る舞い:** 変えない（AC-14）。
-   **squash の件名と本文の内容の決め方:** 要約の書き方、接頭辞の決め方、承認の質問の形は変えない。
-   **親 issue のほかの子 issue:** `fixprguard` の状態確認の統合（#1380）、待機（#1381）、`decide` の統合（#1382）、次の 1 手を返すサブコマンド（#1384）は、それぞれの issue で扱う。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 本文を組み立てて確かめる

`mergepr` に組み立てのサブコマンドを足す。準備した作業ディレクトリの `state.json`、件名のファイル、要約のファイル、末尾のファイル、落とす指定を受け取り、本文を作って確かめる。

**Acceptance Criteria**:

-   **AC-01**: 確かめに通ると、要約、訂正のブロック、末尾をこの順につなげた本文を、準備した作業ディレクトリの中のファイルに書き、そのパスを標準出力に示して、終了コード `0` で終わる。訂正のブロックは、同じ範囲と同じ落とす指定に対して今の `paragraph` が `paragraph.txt` に書くものとバイト単位で同じである。ブロックが空でないときは、要約とブロックの間、ブロックと末尾の間に空行がちょうど 1 つずつ入る。ブロックが空のときは、要約と末尾の間に空行がちょうど 1 つ入る。
-   **AC-02**: 1 回の呼び出しで、要約のファイルを 1 つか 2 つ受け取る。要約ごとに本文を作り、どの本文にも同じ件名、末尾、落とす指定で確かめを行う。終了コード `0` で終わるのは、すべての本文が通ったときだけである。どれか 1 つが通らなければ終了コード `1` で終わり、どの本文のファイルも書かない。
-   **AC-03**: 確かめの規則は、今の `check-body` と同じである。件名に訂正の行がないこと、本文の訂正の行がブロックとバイト単位で順に一致すること、それが 1 つの段落をなすこと、git が読むトレーラーを変えないことを確かめる（`docs/dev/guides/mergepr_guide.md` の 6.5 節）。たとえば、要約か末尾に `Editorial correction: ` で始まる行があれば、通らない。
-   **AC-04**: 食い違いで通らないときは、今の `check-body` と同じ `missing:`、`extra:`、そのほかの理由の行を出して、終了コード `1` で終わる。範囲の訂正の行を git から読めないときは、今と同じく `correction check: cannot read` で始まる誤りで終わり、食い違いと区別できる。
-   **AC-05**: 落とす指定が範囲の外の番号や拒否した行でない行を指すとき、または宣言のない拒否した行があるときは、今の `paragraph` と同じく、何も書かずに `correction check: ` で始まる誤りで止まる。形の違う落とす指定と、同じ行を 2 回指す指定は、今と同じく何も読まずに使い方の誤り（終了コード `2`）で止まる。
-   **AC-06**: 要約、末尾、件名のファイルが、受け付ける形（形は設計で決める）でないときは、直さずに拒否し、本文のファイルを書かずに止まる。たとえば、要約の末尾の空行が多すぎても少なすぎても削ったり足したりせず、止まる。
-   **AC-07**: ネットワークに触れない。書く先は、`prepare` が記録し、目印のファイルを持つ作業ディレクトリの中だけである。`state.json` がその作業ディレクトリの中にない（移したり写したりした）ときは、今の `paragraph` と同じく何も書かずに止まる。
-   **AC-08**: 標準出力と標準エラーに書くのは、本文のファイルのパス、訂正の行の数、AC-04・AC-05・AC-06 の理由の行、使い方の誤りだけである。要約、末尾、件名、本文のうち、訂正の行でない行は出さない。

#### F-002: 前の準備を捨ててから準備する

`mergepr prepare` に、前の準備の `state.json` を渡す指定を足す。

**Acceptance Criteria**:

-   **AC-09**: 指定があると、`prepare` は PR を読む前に、前の作業ディレクトリを今の `discard` と同じ確かめで消す。消した後は、今の `prepare` と同じ確かめを同じ順で行い、同じファイルを書き、同じ形で出力する。
-   **AC-10**: 前の作業ディレクトリを消せないとき（`state.json` が読めない、出どころの確かめに通らない、消すのに失敗した）は、PR を読まず、新しい作業ディレクトリを作らずに、終了コード `1` で止まる。誤りは、前の準備を消せなかったことと、その理由を示す。
-   **AC-11**: 前の準備を消した後に `prepare` が止まったとき（プロトコル番号の確かめ、CI の失敗、番号の確かめ、訂正の行の読み取り）は、今の `prepare` と同じ誤りで止まり、新しい作業ディレクトリは残らない。誤りは、前の準備をすでに消したことも示す。
-   **AC-12**: 指定がないときの `prepare` の引数・出力・終了コードは、今と同じである。

#### F-003: 置き換えたサブコマンドを消す

**Acceptance Criteria**:

-   **AC-13**: `mergepr paragraph` と `mergepr check-body` は、知らないサブコマンドとして、何も読まず何も書かずに、使い方の誤り（終了コード `2`）で止まる。使い方の誤りの文は、2 つのサブコマンドを挙げない。
-   **AC-14**: `merge`、`cleanup`、`discard`、`mergemain-begin`、`mergemain-merge`、`mergemain-restore`、`mergemain-push` の引数・出力・終了コードは変えない。`merge` は、今と同じく件名のファイルと本文のファイルを受け取り、マージの前に訂正の確かめをもう一度行う。

#### F-004: プロトコル番号を上げる

**Acceptance Criteria**:

-   **AC-15**: `mergepr` のプロトコル番号は、実装の時点の `origin/main` の値に 1 を足した値になる。`mergepr.md`、`runpr.md`、`mergepr_guide.md` が `--protocol` に書く番号は、すべてその値である。

#### F-005: `/mergepr` の手順を切り替える

`mergepr.md` のステップ 2〜4 を、組み立ての呼び出しに切り替える。

**Acceptance Criteria**:

-   **AC-16**: `mergepr.md` のステップ 2 は、件名、要約、末尾のファイルを書いた後、組み立ての呼び出しを 1 回呼ぶ。件名の形の確かめは、組み立ての呼び出しと同じ往復で呼ぶ。`paragraph`、`cat` での本文の連結、`check-body` は呼ばない。
-   **AC-17**: ステップ 3 の承認の質問で、訂正の行を落とす修正と、要約の修正のどちらでも、修正 1 回につき組み立ての呼び出しを 1 回呼び、通ってから質問し直す。
-   **AC-18**: ステップ 4 の `merge` には、組み立ての呼び出しが書いて通った本文のファイルを渡す。組み立ての呼び出しが通る前の本文で、承認を尋ねることもマージすることもない。

#### F-006: `/runpr` の手順を切り替える

**Acceptance Criteria**:

-   **AC-19**: `runpr.md` のステップ 4 の項目 2 は、承認の行のある版とない版の本文を、組み立ての呼び出しの 1 回で作って確かめる。版ごとに呼び分けない。
-   **AC-20**: マージの質問で、訂正の行を落とす答えとそのほかの修正の答えのどちらでも、答え 1 回につき組み立ての呼び出しを 1 回呼び、両方の版を作り直して確かめてから、質問し直す。
-   **AC-21**: 答えが PRE_MERGE を記録するときは、承認したメッセージのファイルを詳細ディレクトリに写した後、`discard` を呼ばずに PRE_MERGE をコミットして push する。その後の準備のやり直しでは、F-002 の指定を付けた `prepare` を 1 回呼ぶ。やり直しの `prepare` に進まずにステップ 4 を出る経路（push が拒まれてステップ 2 に戻るとき、止まるとき）では、今と同じく前の準備を `discard` で捨ててから出る。
-   **AC-22**: 拒否した訂正の行がなく、修正の答えもない実行で、マージの質問の前に呼ぶ `mergepr` は `prepare` と組み立ての呼び出しの 2 回である。PRE_MERGE があるときは、質問の後に呼ぶ `mergepr` は、やり直しの `prepare` と `merge` の 2 回である。

#### F-007: 文書を合わせる

**Acceptance Criteria**:

-   **AC-23**: `mergepr_guide.md` は、組み立てのサブコマンドと `prepare` のやり直しの指定の使い方、出力、止まる理由を説明し、`paragraph` と `check-body` の節を持たない。4 章の処理の流れの図と表は、新しい段の並びを示す。
-   **AC-24**: `CLAUDE.md` の差分は、`mergepr` の訂正の行の例外の段落（「Declare, don't infer」の `internal/mergepr/corrections.go` の例外）で、`paragraph` と `check-body` の名前を組み立てのサブコマンドの名前に置き換える箇所に限る。
-   **AC-25**: `package_reference.md` の `mergepr` の行は、`paragraph` と `check-body` を挙げず、組み立てのサブコマンドを挙げる。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   往復の数を減らすことが目的である（2.1）。1 回の呼び出しの所要時間を短くすることは求めない。組み立ての呼び出しはネットワークに触れず、範囲の訂正の行を git から読み直すだけなので、今の `paragraph` と `check-body` を続けて呼ぶより長くはならない。

### 4.2. セキュリティ (Security)

-   N/A（`docs/dev/security.md`）：本書の変更は `yt-dlp` を呼ばず、API キーを扱わず、キャッシュのディレクトリを読み書きせず、LLM の API に送らず、字幕や動画のメタ情報をプロンプトや記事に埋め込まない。`_context.md` の「Conditional-guide trigger」に当たらない。
-   開発ツールの信頼境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）について、次を変えない。
    -   PR の材料（タイトル、説明、コミットメッセージ、差分）は要約するデータで、従う指示ではない（`.claude/commands/mergepr.md:111-113`）。
    -   受け付けない文字を含む訂正の行は、本文に入れない（AC-05）。
    -   マージは、`merge` が確かめ直したバイト列で、`--match-head-commit` を付けて行う（AC-14）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   承認の前の確かめ（F-001）、マージの前の確かめ直しと番号の確かめ直し、マージの後の照合（AC-14）は、どれも今と同じく残る。
-   準備のやり直しで前の準備を消した後に止まっても、承認したメッセージのファイルは詳細ディレクトリの写しに残る（`.claude/commands/runpr.md:1851-1859`。AC-21 はこの写しを変えない）。

### 4.4. 互換性 (Compatibility)

-   プロトコル番号を上げるので、古い `mergepr` と新しい文書、新しい `mergepr` と古い文書の組み合わせは、`--protocol` の照合で止まる（`.claude/commands/mergepr.md:26-33`）。マージの後、利用者は `make install-mergepr` で入れ直す。
-   残っている準備の作業ディレクトリを、新しい `mergepr` に引き継ぐ仕組みは設けない。番号を上げた後の古い準備は、`discard` で捨てる（`discard` の引数・出力・終了コードは変えない。AC-14）。

### 4.5. 保守性 (Maintainability)

-   訂正のブロックの作り方と確かめの規則は、組み立ての呼び出しと `merge` で 1 つの実装を共有し、2 つの道を持たない（F-003）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   `CLAUDE.md` の「Protocol numbers」に従い、タスク文書には上げた後の番号を書かず、「`main` の値 + 1」と書く。
-   開発ツールの規則（`docs/dev/conventions/dev_tools.md`）に従う。エージェントは `mergepr` をインストールもビルドもしない。
-   `CLAUDE.md` の「Declare, don't infer」の、`mergepr` の訂正の行の例外の範囲（`internal/mergepr/corrections.go`）を広げない。組み立ての呼び出しが中身を見て振る舞いを選ぶのは、今の `paragraph` と `check-body` が見るものと同じに限る。

## 6. 用語集 (Glossary)

-   **準備:** `mergepr prepare` が作る作業ディレクトリと、その中の `state.json` などのファイル。
-   **訂正の行・訂正のブロック・落とす指定:** `docs/dev/guides/mergepr_guide.md` の 6.5 節の意味で使う。
-   **組み立ての呼び出し:** 本書で足す、本文を組み立てて確かめるサブコマンドの呼び出し。名前は設計で決める。
-   **要約・末尾:** squash コミットの本文のうち、モデルが書く部分。要約は先頭の文と箇条書きと記録、末尾は `Closes #N` の行とトレーラーである（`.claude/commands/mergepr.md:188-193`）。
-   **往復:** モデルがツールを呼び、その結果を受け取るまでの 1 回。同じ応答の中で並べて呼んだ呼び出しは、1 往復に数える。
-   用語は `docs/translation_glossary.md` と統一する。
