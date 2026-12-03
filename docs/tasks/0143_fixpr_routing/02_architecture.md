# アーキテクチャ設計書：/fixpr を PR の振り分けの区分ごとの送り先へ送り、直接実行したときにもガードと案内を行う

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-01 |
| Review date | 2026-12-01 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `fde12bd3`（`origin/main`。タスク 0137 の PR-3 を含み、PR-4 を含まない）で確かめた。`file:line` の行番号は、この commit での行番号である。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。

本書は、要件書 6 章の用語（振り分けの区分・文書の PR・その他の PR・未解決のスレッド・プランの PR・想定外の著者のスレッド）を、要件書と同じ意味で使う。そのほかに、次の用語を使う。

-   **区分の判定パッケージ:** 新しく作る Go のパッケージ `internal/fixprroute`。PR の振り分けの区分を決める規則（F-002）と、そのための git の読み取りを持つ唯一の場所で、`chief` と判定のツール `decide` の両方がこれを使う（3.1）。
-   **判定のツール `decide`:** タスク 0137 が作った、`origin/main` のコミットから呼び出しのたびにビルドして走らせる開発ツール（`cmd/decide` と `internal/decide`）。手順は、`.claude/commands/_lib/decide-tool.md` の形で、起動スクリプト `.claude/commands/_lib/decide-launcher.sh` を通して呼ぶ。本タスクは、これにサブコマンド `fixpr-route` を足す（3.3）。
-   **C（解決した `origin/main`）:** 1 回の区分の判定の初めに `refs/remotes/origin/main` を解いて得た、40 桁のコミット ID。その判定で読む計画書・旧値の表・送り先の表は、すべて C から読む（決定 1）。
-   **H（判定するコミット）:** 1 回の区分の判定の初めに worktree の `HEAD` を解いて得た、40 桁のコミット ID。PR の head のコミットと一致するときだけ判定を続け、以後は ref を読み直さず、H の木だけを読む。
-   **PR の事実:** 区分の判定が GitHub から受け取る値。PR の番号・URL・head のコミット・head のブランチの名前・ベースのブランチの名前の 5 つである（3.1.2）。タイトル・説明・スレッドは含まない。
-   **区分を決めない:** 区分の判定が、入力を読めないか、入力があいまいなために、区分を 1 つに決めないこと（AC-11）。理由を伴う結果であって、道具の失敗ではない。
-   **判定できない:** `decide fixpr-route` の呼び出しそのものが失敗したこと（起動スクリプトの失敗やビルドの失敗）。区分を決めないこととは分けて示す（3.9.2）。
-   **スレッドの状態:** `chief` が GitHub から読む、PR のレビューのスレッドごとの解決済みかどうかの真偽値の一覧と、それから数えた未解決のスレッドの数（F-004、3.5）。
-   **定義の一致:** H の `.claude/commands/fixpr.md` と `.claude/commands/runpr.md` が、それぞれ C の同じパスのファイルとバイト列で同じであること（決定 6、3.6.3）。
-   **`/fixpr` の提案:** `chief detail` が出力する、`/fixpr` を送れるか、送り先、区分、未解決のスレッドの数、送れないときの理由の組（3.6）。
-   **ガード:** `/fixpr` を直接実行したときに、スレッドを読む前に行う、interaction limits とメンションの確かめ（F-005 の AC-30a）。
-   **案内:** `/fixpr` を直接実行したときに示す、区分と推奨のエージェントとモデル（F-005 の AC-30〜AC-32）。
-   **`/runpr` の宣言:** `runpr.md` が `fixpr.md` を走らせるときに、その 1 回の実行について「`/runpr` から呼んでいる」と述べる指示（3.9.1）。
-   **直接実行:** `fixpr.md` の実行のうち、`/runpr` の宣言のないものすべて。人が打った `/fixpr` と、`chief` が送った `/fixpr` は、どちらも直接実行である。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **区分の判定の置き場所:** Go の 1 か所に置く。区分の規則（F-002）と、そのための git の読み取り（引数・上限・出力の読み方）は、`internal/fixprroute` だけが持つ。`chief` と `decide` は、git を走らせる口（`GitRunner`。環境の守りと時間の上限だけを受け持つ）を渡すだけである。決定的な判定をエージェントに任せず、テストのある Go の道具に置くという [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定に従い、`chief` と案内が、同じコミットの同じ規則で同じ区分を決めるようにする（要件書 4.5）。
-   **区分の入力:** 区分は、宣言された入力だけから決める。入力は、PR の事実、H の木、C の木の 3 つである。PR のタイトル・説明・スレッドの本文は、判定の入力の型に入れない（AC-12）。読めない入力は推し量らず、区分を決めない（AC-11）。
-   **判定の範囲:** 1 回の判定は、2 つのコミット ID の上で閉じる。呼び出し元が判定の初めに H と C を解いて渡し、`internal/fixprroute` は ref を読み直さない。判定の途中で `origin/main` が進んでも、ある版の計画書と別の版の送り先の表を組み合わせることはない（申し送り H-02）。
-   **ガード:** `chief` が送る `/fixpr` では、ブランチの定義に頼らない。`chief` が送る `/fixpr` のガードは、pane のエージェントが読む worktree の `fixpr.md` の中にある。そこで、`chief` は定義の一致を満たすときだけ `/fixpr` を示して送る（決定 6）。ガードが読む `_context.md` の表は C から読む（3.9.2）。人が PR の worktree で直接実行する `/fixpr` と `/runpr` は worktree の定義を読むので、この守りの外にある（5.5）。
-   **送る入力の範囲:** 型で縛る。`chief` が新しく送るのは `/fixpr <PR 番号>` だけである。これを `paneinput` のコマンドの種類に 1 つ足して表し、自由な文を受け取る口を作らない（AC-18）。
-   **示すことと送る条件:** 分ける。作業中のコマンドの表示では `/fixpr` を読むが、自動送信とリセットの条件では、今のとおり人の入力として読む（AC-24・AC-25）。両者を 1 回の transcript の走査から、別々の値として返す（3.8）。
-   **既存の部品:** 使い回す。再利用するのは次のものである。
    -   計画書の行・フェンス・PR マーカー・実装モデル要件・旧値の読み方: `internal/planmarker`（タスク 0137）。
    -   ブランチの名前とタスクのディレクトリの名前の形: `internal/tasknaming`。
    -   JSON の厳しい読み方: `internal/strictjson`。
    -   送信の手順（pane の確かめ・`/clear`・`/model`・`/new`・送信の記録・停止）: `internal/chief` の `sendContext.sendCommand`（`internal/chief/send.go:409-443`）。
    -   pane の報告の控え: `keepPaneReport`（`internal/chief/detail.go:657-681`）。
    -   定義の一致の確かめ方: 人が選んで送る `/mergemain` の `checkMergemainDef`（`internal/chief/conflict.go:608-618`）。
    -   会話が消えることの判定: コンフリクトの項目の `ConversationLost` と同じ判定（`internal/chief/conflict.go:406`）。
    -   interaction limits とメンションの確かめ: `fixprguard interaction-limits` と `fixprguard mentions`（道具は変えない）。

### 1.2. 設計の際に決めたこと（2026-12-01）

以下をレビュアーと確認して決めた。

-   **決定 1. 区分の判定の置き場所（H-02）:**
    -   **決定と理由:** 区分の判定を、新しい共有のパッケージ `internal/fixprroute` に置く。`chief` はこれを直接呼ぶ。`/fixpr` の案内は、`decide` の新しいサブコマンド `fixpr-route` としてこれを呼ぶ。`decide fixpr-route` は区分と送り先の表の行の名前（`fixpr-high` など）を返し、案内は C の `_context.md` のその行からエージェントとモデルを示す。これは `/runplan` の案内（`.claude/commands/_context.md` の「PR marker conventions」の 5）と同じ形である。判定を Go の 1 か所に置けば、同じコミットの `chief` と案内の区分が食い違わないことを、テストで守れる（要件書 4.5、ADR-0014）。`decide` は `origin/main` から毎回ビルドされるので、`/fixpr` を走らせるブランチの版によらず、`main` の規則で判定する。
    -   **採らなかった案:** `chief` の中だけで判定し、`/fixpr` の案内は `fixpr.md` に書いた手順をエージェントがたどる案。作る量は少ないが、2 つの判定が食い違いうるうえ、決定的な判定をエージェントに任せることになり、ADR-0014 に合わない。
    -   **ADR の判断:** [ADR-0046](../../dev/adr/0046-chief-of-staff.md) を更新する（決定 3「区分の判定を、chief と判定のツールが共有する Go のパッケージ 1 か所に置く」）。区分の判定の置き場所は、`chief` と `/fixpr` の 2 つの構成要素を縛るためである。あわせて [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) を更新する（決定 5「`/fixpr` の案内の区分も判定のツールに置き、ビルドできないときは止まらない」）。ADR-0014 の決定 1 は、判定のツールに置く判定を「副作用を持たない 3 つの判定」に限り、ビルドできないときは手順が止まるとしており、本タスクはその両方に例外を足すためである。
-   **決定 2. タスク 0137 との順序:**
    -   **決定と理由:** 本タスクの実装は、タスク 0137 の PR-4（`chief` の計画書の読み取りを `internal/planmarker` へ切り替える）がマージされてから始める。そうすれば、`chief` が `/runplan` の送り先のために読む実装モデル要件の値と、区分の判定が読む値が、同じ `planmarker` の読み方になる。`decide` の呼び出しの決まり（`.claude/commands/_lib/decide-tool.md`）は、0137 の PR-3 ですでに `main` に入っている。
    -   **採らなかった案:** 0137 の PR-4 を待たずに始める案。PR-4 と `internal/chief` の変更が重なり、しばらくは `chief` の中に 2 つの読み方が並ぶ。
    -   **ADR の判断:** ADR なし（タスク内の実装の順序であり、タスクの中で閉じるため）。
-   **決定 3. スレッドの状態を読む回数（要件書 4.1、H-03）:**
    -   **決定と理由:** `chief` は、スレッドの状態を `chief detail` で詳細を示すときと、`/fixpr` の `chief send` で送る直前の 2 回だけ読む。待ち受けのラウンドでは読まず、状況の表に未解決のスレッドの数を出さない。`/fixpr` を示すかどうかは詳細を示すときにだけ決めればよく（AC-14）、ラウンドごとに読むと、GitHub の API の呼び出しがレビュー待ちの PR の数とラウンドの数に比例して増えるためである。
    -   **採らなかった案:** 待ち受けのラウンドごとに、レビュー待ちのすべての PR について読み、状況の表に件数を出す案。
    -   **ADR の判断:** ADR なし（読む操作の種類は ADR-0046 の決定 1 と `CLAUDE.md` の承認が持ち、回数はタスクの中で閉じるため）。
-   **決定 4. `origin/main` を取り直せていることの確かめ（AC-11、H-02）:**
    -   **決定と理由:** `chief detail` と、`/fixpr` の `chief send` は、区分を決める前に、`chief` の worktree で `git fetch origin main` を自分で行う。失敗したら区分を決めない（`origin/main` を取り直せていない）。この操作は `/chief` の起動ですでに承認されており（`CLAUDE.md` の「Tool Execution Safety」）、人が選んで送る `/mergemain` も送る直前に同じことをしている（`internal/chief/request.go:355`）。
    -   **採らなかった案:** 待ち受けのラウンドの fetch の結果を記録に残し、`chief detail` と `chief send` がそれを読む案。記録の形が増え、記録を書いた後に別の fetch が走った場合の扱いも要る。
    -   **ADR の判断:** ADR なし（承認済みの操作を使う、タスク内の手順の選択であるため）。
-   **決定 5. `/fixpr` を直接実行したときのメンションの読み取りの失敗（H-08）:**
    -   **決定と理由:** `/fixpr` のガードは `fixprguard mentions` を 1 回だけ読み、結果が `call-failed` なら読み直さずに止まって報告する。`/runpr` は待ち受けの中で約 15 分まで読み直す（`.claude/commands/runpr.md:472-474`）が、`/fixpr` には待ち受けの繰り返しがない。止まっても、人が `/fixpr` を実行し直せば済む。
    -   **採らなかった案:** `/runpr` と同じく約 30 秒ごとに約 15 分まで読み直す案。一時的な失敗で止まりにくくなるが、`chief` が送った pane が最大 15 分止まったままになり、手順も長くなる。
    -   **ADR の判断:** ADR なし。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 1 は「`/runpr` が止まる結果のときは止まる」を持ち、読めないときに止まることはそれに含まれる。読み直すかどうかはタスクの中で閉じる。
-   **決定 6. `chief` が送る `/fixpr` の定義の一致（設計のレビューの指摘の後に決めた）:**
    -   **決定と理由:** `chief` は、定義の一致（H の `fixpr.md` と `runpr.md` が C と同じ）を満たすときだけ `/fixpr` を示し、送る直前にも確かめ直す。ガードの Phase 0 が使う `_context.md` の表（「PR reviewers」）は、C から読む。これは、pane のエージェントが worktree（PR のブランチ）の `fixpr.md` を読んで実行するので、ガードを足す前のブランチや、`fixpr.md` か `runpr.md` を書き換えたブランチに送ると、`chief` が送る `/fixpr` がガードのない経路になるためである。人が選んで送る `/mergemain` が、ブランチの `mergemain.md` が `origin/main` と同じときだけ送るのと同じ形である（`internal/chief/conflict.go:608-618`）。`_context.md` を条件に含めず、表を C から読むのは、`_context.md` を変える PR でも `chief` から送れるようにするためである。あわせて、ガードを足す PR を、`chief` が `/fixpr` を送る PR より先にマージする（8 章）。
    -   **採らなかった案:** `_context.md` の一致も条件にする案（`_context.md` を変える PR では `chief` から送れなくなる）。条件を足さずに危険を受け入れる案（要件書が退けた、ガードのない経路が残る）。
    -   **残る危険（クロスチェックの指摘の後に決めた）:** 比べない `CLAUDE.md` や skill のファイルをブランチで書き換えてガードを外す経路は、`/mergemain` と同じく受け入れる。比べる範囲を `CLAUDE.md` と `.claude/`・`.agents/` の全体に広げる案は、開発ツールのタスクの PR の多くに `chief` から送れなくするので採らない（5.5）。
    -   **ADR の判断:** ADR-0046 を更新する（決定 4「chief が送る `/fixpr` は、PR の head の `fixpr.md` と `runpr.md` が `origin/main` と同じときだけ示して送る」）。`chief` が送る条件と、開発ツールの信頼の境界の前提を変えるためである。

### 1.3. なぜ今の仕組みでは足りないか

-   **`/runpr` の中の `/fixpr`:** `/runpr` は未解決のスレッドがある間、自分のセッションで `/fixpr` を走らせる（`.claude/commands/runpr.md:559-561`）。`/runpr` の送り先は区分によらず OpenCode の Flash である（`.claude/commands/_context.md:180`）ので、この経路のままでは、区分ごとのモデルで直すこと（要件書 2.1）ができない。
-   **`chief` が送れる入力:** `paneinput` のコマンドの種類は 6 つで、`/fixpr` はない（`internal/chief/paneinput/paneinput.go:92-109`）。`chief send` の `--command` も `/fixpr` を受け付けない（`internal/chief/request.go:60-68`）。
-   **送り先の表:** `chief` は送り先の表の 7 行の名前を固定で持ち、知らない行のある表を拒む（`internal/chief/routing.go:27-35,117-121`）。区分ごとの行を足すには、`chief` の読み方も変える必要がある。
-   **スレッドの状態:** `chief` が読む `gh pr view` の項目には、スレッドが解決済みかどうかがない（`internal/chief/detail.go:29`）。`gh pr view` からは読めないので、新しい問い合わせが要る。
-   **区分の判定:** 今の「Plan PR」の判定（`.claude/commands/_context.md` の「Plan PR」）は、PR マーカーとの結びつけ（AC-06）も実装モデル要件の値も扱わない。`chief` の計画書の読み方（`internal/chief/task.go` の `ParsePlan`・`NextPR`）は `origin/main` の計画書だけを読み、head の木の `PR を作成した` の行の位置を読まない。
-   **直接実行のガード:** 単独で実行した `/fixpr` は、interaction limits もメンションも確かめない（`docs/dev/guides/fixprguard_guide.md:651`）。

### 1.4. 概念モデル

図 1-1 は、本設計の主な概念と、その間の関係を示す。矢印 A → B は「A から B が決まる」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    FACTS[("PR の事実")]
    HTREE[("H の木")]
    CTREE[("C の木")]
    THREADS[("スレッドの状態")]
    CLASS["振り分けの区分"]
    ROW["送り先の表の行"]
    ROUTE["送り先"]
    DEF["定義の一致"]
    OFFER["/fixpr の提案"]
    GUIDE["案内"]

    FACTS --> CLASS
    HTREE --> CLASS
    CTREE --> CLASS
    CLASS --> ROW
    CTREE --> ROW
    ROW --> ROUTE
    HTREE --> DEF
    CTREE --> DEF
    ROUTE --> OFFER
    THREADS --> OFFER
    DEF --> OFFER
    ROUTE --> GUIDE

    class FACTS,HTREE,CTREE,THREADS data
    class CLASS newpkg
    class ROW,ROUTE,DEF,OFFER,GUIDE enhanced
```

**凡例（図 1-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("判定に使う入力")]
    L2["新しいパッケージが決めるもの"]
    L3["本タスクで足すか変えるもの"]

    class L1 data
    class L2 newpkg
    class L3 enhanced
```

-   区分は、PR の事実・H の木・C の木だけから決まる。スレッドの状態と定義の一致は区分に入らず、`/fixpr` を示すかどうかだけを決める（AC-14・AC-15、決定 6）。
-   区分は送り先の表の行の名前を 1 つ決め、送り先そのもの（エージェントとモデル）は C の送り先の表のその行が決める（AC-01・AC-03・AC-23）。

### 1.5. 実装の際に決めたこと（2026-12-01）

以下をレビュアーとセッション中に確認して決めた。

-   **PR マーカーのない計画書の次の PR の読み方（F-002 の AC-06、PR #1271 の実装の際に決めた）:**
    -   **決定と理由:** PR マーカーのない計画書では、ただ 1 つの PR の記録がないか、その `PR を作成した` が未チェックのとき、ただ 1 つの PR はまだ作られていないと読む。`origin/main` の計画書がこの状態のときだけ、URL の行を計画書のどこにあってもよいものとして結びつける。チェック済み（`- [x]`・`- [-]`）なら、ほかの PR マーカーの中の行と同じく、次の PR でない行として扱う。これは `chief` が `/runplan` を送る次の PR の読み方と同じであり、両者は `internal/planmarker` の 1 つの関数（`Progress.NextUncreated`）から決まる。承認した時点の文書は「`PR を作成した` の行が 1 つもない」ことを条件にしていた。しかし、PR マーカーのない計画書は、作成時からチェックリストの節に未チェックの `- [ ] PR を作成した` を置いて書かれることがある（タスク 0111 の計画書、`internal/chief/testdata/plans/real-0111.md`）。行の数で読むと、まだ PR のない計画書を作成済みと読み、`chief` が `/runplan` を送れなくなり、区分の判定もそのプランの PR をその他の PR にしてしまう。
    -   **採らなかった案:** 行の数で読む案（承認した時点の規則）。上の理由で、未チェックの記録を置いた計画書を読み違える。
    -   **ADR の判断:** ADR なし（区分の判定の読み方の細部であり、タスクの中で閉じるため）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

図 2-1 は、構成要素と、その間の呼び出しと読み取りを示す。矢印 A → B は「A が B を呼ぶか読む」を表す。点線の矢印は、人の選択を経て起きる呼び出しと送信を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CHIEFMD["chief.md"]
    DETAIL["chief detail"]
    SEND["chief send"]
    THREADS["スレッドの状態の読み取り"]
    ROUTING["送り先の表の読み取り"]
    PANEINPUT["internal/chief/paneinput"]
    RUNNING["作業中のコマンドの読み取り"]
    CHIEFRUN["chief の GitRunner"]
    FIXPRROUTE["internal/fixprroute"]
    PLANMARKER["internal/planmarker"]
    DECIDE["decide fixpr-route"]
    DECIDERUN["decide の GitRunner"]
    FIXPRMD["fixpr.md"]
    RUNPRMD["runpr.md"]
    FIXPRGUARD["fixprguard"]
    GH[("GitHub")]
    GIT[("git の木")]
    CONTEXT[("C の _context.md")]
    PANE["作業側の pane"]

    CHIEFMD --> DETAIL
    CHIEFMD -.-> SEND
    DETAIL --> FIXPRROUTE
    DETAIL --> THREADS
    DETAIL --> ROUTING
    DETAIL --> RUNNING
    DETAIL --> GH
    SEND --> FIXPRROUTE
    SEND --> THREADS
    SEND --> ROUTING
    SEND --> PANEINPUT
    SEND --> GH
    SEND -.-> PANE
    THREADS --> GH
    ROUTING --> CONTEXT
    ROUTING --> PANEINPUT
    RUNNING --> PANEINPUT
    FIXPRROUTE --> PLANMARKER
    FIXPRROUTE --> CHIEFRUN
    FIXPRROUTE --> DECIDERUN
    CHIEFRUN --> GIT
    DECIDERUN --> GIT
    DECIDE --> FIXPRROUTE
    FIXPRMD --> FIXPRGUARD
    FIXPRMD --> GH
    FIXPRMD --> DECIDE
    FIXPRMD --> CONTEXT
    FIXPRGUARD --> GH
    RUNPRMD --> FIXPRMD

    class CHIEFMD,DETAIL,SEND,THREADS,ROUTING,PANEINPUT,RUNNING,CHIEFRUN,DECIDE,DECIDERUN,FIXPRMD,RUNPRMD,PLANMARKER enhanced
    class FIXPRROUTE newpkg
    class FIXPRGUARD,PANE process
    class GH,GIT,CONTEXT data
```

**凡例（図 2-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("外部の入力")]
    L2["変えない構成要素"]
    L3["本タスクで変える構成要素"]
    L4["新しいパッケージ"]

    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

-   `internal/fixprroute` は、git を走らせる口（3.1.1 の `GitRunner`）を通して git を読む。`GitRunner` の実装は `chief` と `decide` がそれぞれ持ち、環境の守りと時間の上限だけを受け持つ。git の引数と出力の読み方は `internal/fixprroute` が持つ。
-   `chief` と `decide` は、どちらも `internal/fixprroute` を呼び、互いを呼ばない。`decide` は `internal/chief` を import しない（`decide` は呼び出しのたびにビルドされるので、依存を小さく保つ）。
-   `fixprguard` は変えない。`/fixpr` の定義が、`/runpr` と同じ 2 つのサブコマンドを呼ぶ形を足すだけである。

### 2.2. コンポーネント配置

| 置き場所 | 何を持つか | 新規・変更 |
|---|---|---|
| `internal/fixprroute` | 区分の型、PR の事実の型と読み方、区分の判定、そのための git の読み取り（引数・上限・出力の読み方）、区分から送り先の表の行の名前への対応 | 新規 |
| `internal/planmarker` | `PR を作成した` の行とそれを含む PR マーカーの番号、次の PR マーカー、実装モデル要件の読み方の種類（3.2） | 変更 |
| `internal/decide` | サブコマンド `fixpr-route` と、git を走らせる口の実装 | 変更 |
| `.claude/commands/_lib/decide-launcher.sh` | 取り出すパッケージの一覧（`EXTRACT_PATHS`）に `internal/fixprroute` と、それが使うパッケージを足す（3.3.3） | 変更 |
| `internal/chief/paneinput` | コマンドの種類 `CommandFixpr`、`/fixpr` の行の 5 つの経路の鍵、`NewFixpr` | 変更 |
| `internal/chief` | 送り先の表の 5 行の読み取り、git を走らせる口の実装、スレッドの状態の読み取り、定義の一致、`/fixpr` の提案と送信、送信の記録、作業中のコマンドの表示と条件の読み分け、`NextPR` の `planmarker` への寄せ、プロトコル番号 | 変更 |
| `cmd/chief` | `send --command fixpr` の受け付け（`internal/chief` の検証を呼ぶだけ） | 変更 |
| `.claude/commands/_context.md` | 送り先の表の 5 行と、表・PR marker conventions・Plan PR・Harness model mapping の説明 | 変更 |
| `.claude/commands/_lib/decide-tool.md` | `fixpr-route` の契約の置き場所、ビルドの失敗で止まらない呼び出しの例外 | 変更 |
| `.claude/commands/fixpr.md` | 直接実行のガード（新しい Phase 0）と案内（Phase 1 の中）、`/runpr` の宣言の読み方、承認 | 変更 |
| `.claude/commands/runpr.md` | `fixpr.md` のすべての実行に `/runpr` の宣言を添える指示 | 変更 |
| `.claude/commands/chief.md` | 詳細の示し方と `/fixpr` を送る選択肢、`detail` の時間の上限、`--protocol` | 変更 |

### 2.3. データの流れ

`chief` の中では、区分の判定の入力と出力は次の順に流れる。

1.  `chief` の worktree で `git fetch origin main` を行い、失敗したら区分を決めない（決定 4）。
2.  `internal/fixprroute` の関数で、C（`chief` の worktree の `refs/remotes/origin/main`）と H（PR のある workspace の worktree の `HEAD`）を、それぞれ 40 桁のコミット ID に解く。`chief` の worktree と workspace の worktree は、同じリポジトリのオブジェクトを共有するので、C のコミットを workspace の worktree から読める。
3.  `gh pr view` の出力から PR の事実を作る。
4.  `internal/fixprroute` に PR の事実・H・C を渡し、区分（またはその他の PR の理由、または区分を決めない理由）を受け取る。
5.  C の `_context.md` の送り先の表を読み、区分の行から送り先を得る。
6.  定義の一致を確かめる。
7.  スレッドの状態を読み、未解決のスレッドの数を数える。
8.  行の状態（レビュー待ちか）と pane の数と送信の停止を合わせて、`/fixpr` の提案を作る。

`/fixpr` の案内では、エージェントが `gh pr view` の出力をスクラッチパッドのファイルに書き、`decide fixpr-route` にそのファイルを渡す。`decide` は 2 と 4 を行い、区分と行の名前を出力する。エージェントは C の `_context.md` から行を引いて示す（3.9.2）。

## 3. コンポーネント設計 (Component Design)

### 3.1. 区分の判定 `internal/fixprroute`（F-002、AC-05〜AC-12、決定 1、申し送り H-02）

#### 3.1.1. 型と入口

型と入口の形を次に示す（名前は計画で確かめる）。

```go
// CommitID is a 40-hex lowercase commit ID; only ParseCommitID makes one.
type CommitID struct{ /* unexported */ }

func ParseCommitID(s string) (CommitID, error)

// Class is the routing class of a PR for /fixpr. The zero value is
// ClassUnknown, which no decided classification has and which has no row.
type Class int

const (
	ClassUnknown Class = iota
	ClassDocuments          // a documents PR
	ClassHigh               // a plan PR whose requirement is high
	ClassStandardHighReview // a plan PR whose requirement is standard+high-review
	ClassLow                // a plan PR whose requirement is low
	ClassOther              // any other PR
)

// RoutingRow returns the routing-table row of c, such as "fixpr-high", or ""
// for ClassUnknown and a value outside the range. It is the only place that
// maps a class to a row.
func (c Class) RoutingRow() string

// OtherReason says why a PR is ClassOther. The zero value is OtherNone.
type OtherReason int

const (
	OtherNone            OtherReason = iota
	OtherAnotherTask                 // the line is in a plan of a task the branch does not name
	OtherNoPlanOnMain                // origin/main has no plan at the line's path
	OtherNotNextMarker               // the line is not in origin/main's next marker, or the single PR was already created
	OtherValueUnreadable             // the marker's value cannot be read
	OtherValueAbsent                 // the marker has no value
	OtherNoPlanLine                  // no line and no task document added or modified
)

// UndecidedReason says why no class is decided. The zero value is
// UndecidedNone.
type UndecidedReason int

const (
	UndecidedNone           UndecidedReason = iota
	UndecidedFetch                          // origin/main could not be fetched again (the caller)
	UndecidedPRView                         // the PR's facts could not be read (the caller)
	UndecidedGit                            // a git read failed
	UndecidedTooLarge                       // a read went past its cap
	UndecidedHeadMismatch                   // H is not the PR's head commit
	UndecidedBaseNotMain                    // the PR's base branch is not main
	UndecidedMergeBases                     // origin/main and H have no single merge base
	UndecidedSeveralLines                   // two or more lines name the PR's URL
	UndecidedPlanUnreadable                 // a plan or _context.md cannot be read in its fixed form
)

// PRFacts are the PR's facts the decision reads; only NewPRFacts and
// ParsePRView make one.
type PRFacts struct{ /* unexported: number, url, head, headRef, baseRef */ }

// NewPRFacts validates the five facts: a PR number, a URL of the form
// https://github.com/<owner>/<repo>/pull/<number> naming the same number, a
// head commit, a non-empty head branch name, and a base branch name.
func NewPRFacts(number int, url string, head CommitID, headRef, baseRef string) (PRFacts, error)

// ParsePRView reads `gh pr view --json number,url,headRefOid,headRefName,baseRefName`
// strictly (strictjson, exactly these members) into PRFacts.
func ParsePRView(out []byte) (PRFacts, error)

// GitRunner runs one git command in the worktree it was made for, with the
// caller's hardening and time limit, and returns at most maxOutput bytes of
// standard output and the exit status. err is set only when git did not run
// to an exit status (not started, signal, timeout) or its output went past
// maxOutput (errors.Is ErrOutputTooLarge).
type GitRunner interface {
	Git(ctx context.Context, args []string, maxOutput int) (stdout []byte, exit int, err error)
}

// ResolveHead and ResolveOriginMain resolve HEAD and refs/remotes/origin/main
// to commit IDs once, for the caller to pass to Classify.
func ResolveHead(ctx context.Context, git GitRunner) (CommitID, error)
func ResolveOriginMain(ctx context.Context, git GitRunner) (CommitID, error)

// Classification is what the decision found; only Classify and Undecided make
// one, so a class never comes with an undecided reason.
type Classification struct{ /* unexported */ }

func (c Classification) Class() Class
func (c Classification) Other() OtherReason
func (c Classification) Undecided() UndecidedReason
// Plan returns, once the URL line is bound to origin/main's next marker
// (a plan PR, and ClassOther with OtherValueUnreadable or OtherValueAbsent),
// its task, the marker target (N or single), the plan's path, and the
// requirement as read from C, the text of an unreadable value included; ok
// is false otherwise.
func (c Classification) Plan() (task tasknaming.Number, target planmarker.Target, path string, value planmarker.Reading, ok bool)

// Undecided returns a classification the caller decided before Classify
// could run (UndecidedFetch, UndecidedPRView).
func Undecided(r UndecidedReason) Classification

// Classify decides the routing class of pr at head with originMain as C. It
// reads only through git, by commit ID, never a ref and never the network.
func Classify(ctx context.Context, git GitRunner, pr PRFacts, head, originMain CommitID) Classification
```

-   **区分を決めないことの表し方:** `Classification.Undecided` が `UndecidedNone` でないとき、`Class` は `ClassUnknown` である。値は公開しないフィールドに持ち、`Classify` と `Undecided` だけが作るので、区分と区分を決めない理由が同時に立つ値は作れない。呼び出し元は、`ClassUnknown` から送り先を引けない（`RoutingRow` が空を返す）。区分を決めないことと、その他の PR（`ClassOther`）とは、型の上で別の値である（AC-11 の「その他の PR にもしない」）。
-   **呼び出し元が付ける理由:** `UndecidedFetch` と `UndecidedPRView` は、`Classify` を呼ぶ前に呼び出し元が決め、`Undecided` で作る。`chief` の出力と `decide` の出力は同じ型から同じ名前を使う（4.1）。
-   **H を解く場所:** 呼び出し元が `ResolveHead` で H を 1 回だけ解き、同じ H を `Classify` と項目の ID（3.6.4）の両方に使う。`Classify` は H を解き直さない。
-   **`CommitID`:** `internal/fixprroute` が持つ。`internal/chief` の `CommitID`（`ParseCommitID`）は動かさず、境界で文字列を `fixprroute.ParseCommitID` に通して渡す。`internal/fixprroute` は `internal/chief` を import できない（`decide` が使うため）ので、`chief` の型は使えない。

#### 3.1.2. PR の事実

-   **読む項目:** `number`・`url`・`headRefOid`・`headRefName`・`baseRefName` の 5 つだけである。`title`・`body`・`reviews` などは型に入らない（AC-12）。
-   **URL の形:** `https://github.com/<owner>/<repo>/pull/<number>` で、`<number>` が `number` と同じでなければ拒む。この URL の全体を、計画書の行の照合に使う（3.1.3 の 3）。
-   **`chief` の読み方:** `chief` は今の `gh pr view` の項目（`internal/chief/detail.go:29`）に `baseRefName` を足し、`parsePRView` の結果から `NewPRFacts` を呼ぶ。新しい `gh` の呼び出しは足さない。
-   **`decide` の読み方:** `/fixpr` のエージェントが書いた `gh pr view --json number,url,headRefOid,headRefName,baseRefName` の出力のファイルを `ParsePRView` で読む。値をシェルの引数として渡さないので、ブランチの名前に含まれうる文字を引用する必要がない（3.3）。

#### 3.1.3. 判定の順序

図 3-1 は、`Classify` が区分を決める順序を示す。矢印は、判定の次の段への移り方を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    Start(["PR の事実・H・C"]) --> Base{"ベースのブランチが<br>main か"}
    Base -->|"いいえ"| UBase["区分を決めない<br>base_not_main"]
    Base -->|"はい"| Head{"H が PR の<br>head のコミットか"}
    Head -->|"いいえ"| UHead["区分を決めない<br>head_mismatch"]
    Head -->|"はい"| Lines["H の計画書の<br>URL の行を数える"]
    Lines -->|"2 つ以上"| USev["区分を決めない<br>several_lines"]
    Lines -->|"読めない計画書"| UPlan["区分を決めない<br>plan_unreadable"]
    Lines -->|"0"| Docs{"タスク文書を<br>加えるか変えるか"}
    Docs -->|"はい"| CDocs["文書の PR"]
    Docs -->|"いいえ"| CNoLine["その他の PR<br>no_plan_line"]
    Lines -->|"1"| Task{"ブランチの<br>タスクの計画書か"}
    Task -->|"いいえ"| CTask["その他の PR<br>another_task"]
    Task -->|"はい"| Main{"C に同じ<br>計画書があるか"}
    Main -->|"いいえ"| CMain["その他の PR<br>no_plan_on_main"]
    Main -->|"はい"| Next{"C の次の<br>PR マーカーの中か"}
    Next -->|"C の計画書を読めない"| UPlan
    Next -->|"いいえ"| CNext["その他の PR<br>not_next_marker"]
    Next -->|"はい"| Value{"C の<br>実装モデル要件"}
    Value -->|"値を読めた"| CPlan["同じ名前の区分"]
    Value -->|"読めない値"| CUnr["その他の PR<br>value_unreadable"]
    Value -->|"値がない"| CAbs["その他の PR<br>value_absent"]

    class Base,Head,Lines,Docs,Task,Main,Next,Value process
    class CDocs,CPlan,CNoLine,CTask,CMain,CNext,CUnr,CAbs enhanced
    class UBase,UHead,USev,UPlan problem
```

**凡例（図 3-1）**

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    L1["判定の段"]
    L2["決まった区分"]
    L3["区分を決めない"]

    class L1 process
    class L2 enhanced
    class L3 problem
```

順序の各段は次のとおりである。git の読み取りがどこかで失敗したら、その時点で区分を決めない（`UndecidedGit`。上限を超えたときは `UndecidedTooLarge`）。

1.  **ベースのブランチ（AC-05・AC-11）:** `baseRefName` が `main` でなければ区分を決めない。
2.  **H（AC-05・AC-11）:** 呼び出し元が渡した H を、PR の head のコミットと比べる。違えば区分を決めない。以後、H の木はコミット ID で読み、作業ツリーのコミットしていない変更は読まない。
3.  **URL の行（AC-06・AC-11）:** H の木で、パスの指定 `:(top,glob)docs/tasks/*/03_implementation_plan.md`（`*` が `/` をまたがない形。`top` で作業ディレクトリによらずリポジトリの最上位から当てる）に当たる計画書のうち、PR の URL を含むものを固定文字列の検索（`git grep -F`）で絞る。絞った計画書は、ファイルの終わりまで読んで `planmarker` で解析し（3.2）、コードフェンスの外にあり、`PR を作成した` の行であり、その行に PR の URL が完全に含まれる行を数える。「完全に含まれる」とは、URL の後ろが数字で続かないことである（`.../pull/41` を探すとき `.../pull/410` を数えない。`.claude/commands/_context.md` の「Plan PR」の「Match」と同じ）。
    -   絞った計画書のどれかを決まった形で読めないとき（閉じていないコードフェンス、受け付けない PR マーカーの見出し、PR マーカーの番号の重なり）は、区分を決めない（`UndecidedPlanUnreadable`）。番号の重なりを拒むのは、偽の `### PR-N` の見出しで C の次の PR マーカーと同じ番号の節を作り、行をそこに置けないようにするためである。
    -   すべての計画書を合わせて 2 つ以上あれば、区分を決めない（`UndecidedSeveralLines`）。同じ計画書の中に 2 つある場合も含む。
4.  **行がないとき（AC-08・AC-09）:** C と H のマージベースを `git merge-base --all` で求める。ちょうど 1 つでなければ区分を決めない（`UndecidedMergeBases`）。そのマージベースから H までの変更を、rename の検出を切り、NUL で区切り、外部の diff と変換を使わない形で読む。件数で切らずに、すべての変更を読む（読む量の上限は 3.1.4）。`docs/tasks/<タスクのディレクトリ>/` の直下の `01_requirements.md`・`02_architecture.md`・`03_implementation_plan.md` のどれかを加えるか変える変更（状態が `A`・`M`・`T`）があれば文書の PR、なければその他の PR（`OtherNoPlanLine`）とする。`<タスクのディレクトリ>` は `tasknaming.ParseTaskDir` の形に合うものだけを数える。消すだけの変更（`D`）は数えない。
5.  **行が 1 つのとき（AC-06・AC-07）:** 次の順に確かめる。
    1.  行のある計画書のディレクトリが、PR の head のブランチの名前が示すタスクのものか。`tasknaming.ParseBranch` でブランチの名前からタスクの番号とスラグを得て、ディレクトリの名前の番号が同じで、`_` を `-` に替えたものがスラグと同じときだけ、そのタスクのものとする。`chief` が workspace のタスクを決める規則（`internal/chief/task.go` の `branchTask`・`taskDirMatches`）と同じで、この照らし合わせを `internal/tasknaming` の 1 つの関数に移し、`chief` と `internal/fixprroute` の両方が使う（`internal/tasknaming` は起動スクリプトの取り出す一覧にすでにある）。違えば `OtherAnotherTask`。
    2.  C に同じパスの計画書があるか。なければ `OtherNoPlanOnMain`。
    3.  C の計画書の PR マーカーを、`planmarker` の次の PR マーカーの読み方（3.2）で読む。読めなければ、区分を決めない（`UndecidedPlanUnreadable`）。
    4.  C の計画書が PR マーカーを持つとき: `PR を作成した` が未チェックの最初の PR マーカーの番号 N を得る。チェックボックスを飛ばした（`- [-]`）PR マーカーは、`chief` の今の読み方（`internal/chief/task.go:630-651` の `progress`）と同じく、チェックしたものとして数える。H の計画書で、行を含む PR マーカーの番号が N でなければ `OtherNotNextMarker`。行がどの PR マーカーにも含まれないときも、未チェックの PR マーカーがないときも同じである。PR マーカーの対応は、見出しの全体ではなく、`### PR-N 作成ポイント` の番号 N で取る（申し送り H-02 の 1 つ目）。見出しの英語の要約は計画の改訂で変わりうるが、番号は PR を指す名前として変わらないためである。
    5.  C の計画書が PR マーカーを持たないとき: C の計画書に、ただ 1 つの PR の記録がないか、その `PR を作成した` が未チェックなら（唯一の PR がまだ作られていない。次の PR マーカーの読み方（3.2）で決まる）、行は H の計画書のどこにあってもよい。チェック済み（`- [x]`・`- [-]`）なら `OtherNotNextMarker`。H の計画書に PR マーカーがあるかどうかは見ない（`runplan.md` は PR マーカーのない計画書では記録をチェックリストの節に書くが、行の位置は条件にしない。AC-06）。
    6.  値（AC-06・AC-07）: C の計画書の、そのターゲット（N か `single`）の実装モデル要件を `planmarker.ReadRequirement` で読み、`planmarker` の読み方の種類（3.2）で次のとおり区分にする。旧値の表は C の `_context.md` から `planmarker.ParseOldValues` で読む。

        | `planmarker` の読み取り | 区分 |
        |---|---|
        | 値の行が 1 つで、`high`・`standard+high-review`・`low` | 同じ名前の区分 |
        | 値の行が 1 つで、旧値の表にある値 | 旧値を読み替えた名前の区分 |
        | 値の行が 1 つで、ほかの文字 | その他の PR（`OtherValueUnreadable`） |
        | 値の行が 2 つ以上（`PlaceMultiple`） | その他の PR（`OtherValueUnreadable`） |
        | 値の行がない（`PlaceAbsent`）、PR マーカーのない計画書に「PR 構成」の節がない（`PlaceNoSection`） | その他の PR（`OtherValueAbsent`） |

        この対応は、`chief` が `/runplan` の送り先のために値を読む対応（`internal/chief/task.go:438-453` の `readRequirement`）と同じで、両者が同じ関数を使う（3.2）。

-   **ブランチの編集で選べる値（AC-10）:** 値は C から読むので、H の計画書で値を書き換えても区分は変わらない。行を H の別の PR マーカーの下に移すと、5.4 の確かめで `OtherNotNextMarker` になる。ブランチの編集で選べるのは、C の次の PR マーカーの値だけである。
-   **読まないもの（AC-12）:** 型に入らないので、タイトル・説明・スレッドの本文は判定に使われない。PR の head のブランチの名前は、タスクを決めるためにだけ使う。
-   **`/fixpr` の Phase 1 の「PR の種類」との関係:** `fixpr.md` の Phase 1 は、簡易な進め方のトリアージのために、`_lib/simple-process.md` の「Identifying the PR kind」で PR の種類（3 文書の PR・実装の PR・それ以外）を決める。区分は、送り先と案内のための別の判定で、要件書 6 章のとおり PR の種類とは別のものである。両者は、PR の URL を持つ行の数え方が違う（区分の判定は、同じ計画書の中に 2 つあるときも区分を決めない）ので、食い違いうる。食い違っても、PR の種類はトリアージの規則だけを、区分は案内の表示だけを左右し、互いに入力にならない。

#### 3.1.4. git の引数と読む量の上限

`internal/fixprroute` は、すべての git の呼び出しの引数と上限を自分で決め、`GitRunner` に渡す。結果が利用者の git の設定に左右されないように、引数で振る舞いを固定する。

-   **引数で固定するもの:** replace ref を使わない（大域の選択肢 `--no-replace-objects`）、rename の検出を切る（`--no-renames`）、外部の diff と変換を使わない（`--no-ext-diff`・`--no-textconv`）、パスを NUL で区切る（`-z`）、パスの指定を glob としてリポジトリの最上位から読む（`:(top,glob)`）、検索を固定文字列にする（`git grep -F`）、相対パスにしない（`--no-relative`）、サブモジュールの変更を省かない（`--ignore-submodules=none`）、変更の順序のファイルを読まない（`-O/dev/null`）。`chief` と `decide` の口の環境が違っても（`decide` は利用者の大域の設定を切り、`chief` は切らない）、これらの振る舞いは同じになる。
-   **読む量の上限:** 上限を超えた読み取りは、上限を超えた分を捨てて、区分を決めない（`UndecidedTooLarge`）。上限で切った結果で判定しない。上限を超えた分を読み捨てる間も、git の呼び出しは時間の上限で切れる。
    -   計画書 1 つ: 1 MiB。`main` の最も大きい計画書は約 167 KB である（`docs/tasks/0137_decision_script_language/03_implementation_plan.md`、`fde12bd3`）。H の計画書はブランチで書き換えられる信頼できない入力なので、上限を置く。C の計画書にも同じ上限を当てる。
    -   `_context.md`: 1 MiB。`fde12bd3` で約 30 KB であり、計画書と同じ上限で足りる。
    -   変更の一覧と、URL を含む計画書の一覧: 4 MiB。件数では切らない（AC-05 の「件数で切った一覧を使わない」）。4 MiB は、`chief` の今の外部コマンドの出力の上限（`internal/chief/runner.go:52`）と同じで、NUL で区切ったパスで数万件に当たる。
-   **時間の上限:** 1 回の git の呼び出しの時間の上限は、口の実装が持つ。`chief` は今の上限（`internal/chief/runner.go:39`）を使い、`decide` の口も同じ 30 秒の上限を 1 回の呼び出しごとに持つ（0137 の起動スクリプトは時間の上限を持たない）。時間切れは `UndecidedGit` になる。

#### 3.1.5. 日本語のリテラル

`PR を作成した` などの計画書の文字に一致させる日本語のリテラルは、`internal/fixprroute` に置かない。必要な読み方は `internal/planmarker` に足し（3.2）、`internal/fixprroute` はその関数を呼ぶ。`CLAUDE.md` の「Go Idioms」の `internal/planmarker` の例外の範囲に収め、新しい例外を作らないためである。

### 3.2. `internal/planmarker` に足す読み方（申し送り H-02）

区分の判定に要る、次の 3 つの読み方を `internal/planmarker` に足す。どれも、今の `Lines`（フェンスの追跡）・`IsMarkerHeading`・`ReadCheckbox`・`ReadRequirement` の上に組み、PR マーカーの見出しと `PR を作成した` のチェックボックスの読み方を新しく書かない。

-   **URL を持つ `PR を作成した` の行の位置:** 計画書と URL を受け取り、コードフェンスの外で `PR を作成した` のチェックボックスであり、URL の全体を含む行を、それぞれを含む PR マーカーの番号（どの PR マーカーにも含まれないときはそのこと）とともに返す。
-   **次の PR マーカー:** 計画書を受け取り、`PR を作成した` が未チェックの最初の PR マーカーの番号（ないときはそのこと）を返す。PR マーカーのない計画書では、ただ 1 つの PR の記録がないか、その `PR を作成した` が未チェックのとき、計画書自体（`single`）を返す（1.5）。
-   **実装モデル要件の読み方の種類:** `ReadRequirement` の結果と旧値の表から、3.1.3 の 5.6 の表の種類（値・旧値・読めない値・値がない）を返す。

**拒む形:** 上の 2 つは、計画書を決まった形で読めないときにエラーを返す。拒むのは、閉じていないコードフェンス、`IsMarkerHeading` が受け付けない PR マーカーの見出し、PR マーカーの番号の重なり、PR マーカーの中で `PR を作成した` か `PR がマージされた` のチェックボックスが欠けるか重なること、チェック済みにも未チェックにも読めない進み具合のチェックボックスの形である。これは、今の `chief` の `ParsePlan` が PR マーカーと進み具合について拒む形（`internal/chief/task.go:546-655` の見出しの確かめ・`progress`・`progressLike`）と同じである。`ParsePlan` が文書の状態の表（`readDocInfo`）で拒む形は、区分の判定に関わらないので移さない。

**唯一の読み方にする:** 本タスクで、`chief` の `ParsePlan` の PR マーカーと進み具合の読み方、`NextPR`、`readRequirement` の対応を、上の関数の上に組み替える。0137 の PR-4 の後、`chief` の計画書の読み取りはすでに `planmarker` の上にあるので（0137 の設計書 3.3.3）、組み替えるのは次の PR マーカーの選び方と値の読み方の種類である。これで、`chief` が `/runplan` を送る次の PR と、区分の判定が結びつける次の PR マーカーが、同じ関数から決まる（AC-06 の「`chief` が次の PR として読むもの」）。

### 3.3. `decide fixpr-route`（F-005 の AC-30・AC-32、決定 1）

#### 3.3.1. 契約

| 項目 | 内容 |
|---|---|
| 呼び出し | `_lib/decide-tool.md` の形で、`fixpr-route <PR の事実のファイル>`。ファイルは `gh pr view <番号> --json number,url,headRefOid,headRefName,baseRefName` の出力である |
| 読むもの | 引数のファイル、`Dir` の worktree の git（`HEAD` と、起動スクリプトが渡した C）。標準入力・環境の一覧・ネットワークは読まない |
| 書くもの | 標準出力と標準エラーだけ。ファイルは書かない |
| 終了コード `0` | 区分を決めたか、区分を決めないと分かった。標準出力に結果の行を書く |
| 終了コード `1` | 契約の失敗（引数の誤り、ファイルを読めない、PR の事実の形の誤り）。標準出力に何も書かず、標準エラーに理由を書く |

標準出力の行の形は次のとおりである。行の順と綴りは計画で固める。

-   区分を決めたとき: `CLASS <区分の名前>`（`documents`・`high`・`standard+high-review`・`low`・`other`）と、`ROW <送り先の表の行の名前>`。その他の PR では `OTHER <理由の名前>` を書く。
-   `VALUE` の行: 行を C の次の PR マーカーに結びつけたとき（`Classification.Plan` の `ok` が真のとき）に書く。プランの PR では読んだ実装モデル要件を書き、旧値から読み替えたときはもとの値も書く。その他の PR のうち `value_unreadable` では読めない値の文字を、`value_absent` では値がないことを、`OTHER` の行と並べて書く。案内が、これらの PR でも読んだ値を示せるようにするためである（AC-30、`chief` の出力の「読んだ値」と同じ範囲。3.6.5）。
-   区分を決めないとき: `UNDECIDED <理由の名前>` の 1 行だけを書く。

-   **値の文字:** 標準出力に書く読めない値は、C の計画書に書かれた文字そのものである。C の文書はレビューとマージを経た入力だが、1 行に収めるため、制御文字を見える形に置き換えて書く。
-   **`decide` の今の契約との関係:** `decide` の今のサブコマンドと同じく、ファイルを書かず、ネットワークに接続しない（`internal/decide/decide.go:1-7`）。C は起動スクリプトが渡す値を使い、`refs/remotes/origin/main` を読み直さない。H は `ResolveHead` で 1 回だけ解く。区分を決めないことは結果であって失敗ではないので、終了コード `0` で返す。
-   **移す元のない判定:** 今の 3 つのサブコマンドは、移す前のシェルスクリプトの契約を保つ（ADR-0014 の決定 1）。`fixpr-route` は移す元がない新しい判定で、契約は本書が定め、実装するソースの冒頭の注記に置く（0137 の決定 17 の置き場所と同じ）。`internal/decide` のパッケージの注記（「each subcommand preserves … the shell script it replaces」）を、移した 3 つと新しい判定を分けて述べる形に改める。

#### 3.3.2.ビルドの失敗と、止まらない呼び出し（ADR-0014 の例外）

-   **元の規則と場所:** `decide` をビルドできないとき（起動スクリプトの終了コード `3`）、手順はその呼び出しで止まって対処を示す。この規則は、ADR-0014 の決定 1（「ビルドできないとき…手順はその呼び出しで止まって対処を示す」）、[0137 設計書](../0137_decision_script_language/02_architecture.md) の AC-15 と決定 16、`.claude/commands/_lib/decide-tool.md` の「A build failure」に書かれている。理由は、安全側の判定に進むと、PR を開く手順がレビューを無駄に走らせた後で止まるためである。
-   **例外とその理由:** `fixpr.md` の案内のための `fixpr-route` の呼び出しは、終了コード `3` でも止まらず、「判定できない」ことと、`decide-tool.md` が示す対処を示して続ける。要件書の AC-33 が、案内は `/fixpr` の動作を変えず、判定できないときも止まらないと定めているためである。案内は判定を何にも使わないので、元の規則の理由（後で止まるのに無駄な作業をする）は、この呼び出しには当たらない。終了コード `1`・`2` も同じく「判定できない」として示して続ける。run の識別子を選ぶ `openssl rand` が失敗したときも、`decide-tool.md` は止まるとするが、案内の呼び出しだけは案内を飛ばして続ける。
-   **ほかの呼び出しは変えない:** 同じ `/fixpr` の Phase 3 の `adr-candidates` の呼び出しは、今のとおり終了コード `3` で止まる。ビルドの失敗は環境が原因なので、案内で示した後、Phase 3 で `adr-candidates` を呼ぶ場合はそこで止まりうる。案内の呼び出しで止まれば Phase 3 まで進まずに済むが、AC-33 を優先する。
-   **規則の置き場所:** `decide-tool.md` の「A build failure」に、呼び出し元が「その呼び出しの結果を表示にだけ使い、止まらない」と定めた呼び出しの例外を足し、その呼び出し元として `fixpr.md` の案内を挙げる。例外の本文は `fixpr.md` に置く。

#### 3.3.3. 起動スクリプトと文書

-   **取り出すパッケージ:** `decide-launcher.sh` の `EXTRACT_PATHS`（`.claude/commands/_lib/decide-launcher.sh:49-56`）に、`internal/fixprroute` と、それが import するパッケージのうちまだない `internal/strictjson` を足す。足し忘れると、`cmd/decide` のビルドが失敗し、すべてのサブコマンド（上位モデルのレビューの判断、レビューの記録、ADR の訂正の候補）が止まる。`cmd/yt2column/decide_launcher_test.go` が、`origin/main` のツリーからビルドできることを確かめる。計画で、このテストが一覧の足し忘れを捕らえることを、壊して確かめる。
-   **`decide-tool.md`:** 冒頭の判定の一覧と「The contract」のソースの一覧に `fixpr-route` を足し、3.3.2 の例外を足す。
-   **`dev_tools.md`:** Rule 4 の契約の一覧に `fixpr-route` を足す。

### 3.4. 送り先の表と `paneinput`（F-001、AC-01〜AC-04・AC-23、申し送り H-01）

#### 3.4.1. `_context.md` の 5 行

送り先の表（`.claude/commands/_context.md:173-181`）の `mergemain` の行の後に、次の 5 行を足す。

| Row | Command | Agent | Model |
|---|---|---|---|
| `fixpr-documents` | `/fixpr` for a documents PR | Claude Code | `opus` |
| `fixpr-high` | `/fixpr` for a plan PR of the requirement `high` | Claude Code | `opus` |
| `fixpr-standard+high-review` | `/fixpr` for a plan PR of the requirement `standard+high-review` | Claude Code | `opus` |
| `fixpr-low` | `/fixpr` for a plan PR of the requirement `low` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` |
| `fixpr-other` | `/fixpr` for any other PR | Claude Code | `opus` |

-   **行の名前（H-01）:** `/runplan` の行（`runplan-high` など）と同じく、コマンドの名前と区分の名前を `-` でつないだ形にする。区分から行の名前への対応は `Class.RoutingRow` だけが持ち、`chief` と `decide` はどちらもこの関数から行の名前を得る。
-   **表の説明の直し（AC-43）:** 「`runplan.md` and `runpr.md` show them from here」に `fixpr.md` を加え、「each of the seven rows above must stay, once」を 12 行に改める。区分の定義は `_context.md` に写さず、`internal/fixprroute` の注記と本書を指す。
-   **ほかの読み手に入らないこと（H-01）:** `ParseOldValues`（`internal/planmarker` と `internal/chief/task.go:284`）は「PR marker conventions」の節の 2 列の行だけを旧値として読み、節は `### Command routing` の見出しで終わる。送り先の表の行は 4 列なので、どの旧値の読み方にも入らない。「Harness model mapping」の読み方も、見出しと 5 列の固定の見出し行で表を探すので入らない。計画で、5 行を足した `_context.md` に対してこれらの読み方のテストを走らせて確かめる。

#### 3.4.2. `paneinput` と `chief` の読み方

-   **経路の鍵:** `RouteKey` に `/fixpr` の 5 つの鍵を足し、`RouteKeys` に表の順で加える。`ParseRouting` は今のとおり、すべての鍵の行がちょうど 1 つずつある表だけを受け付ける（`internal/chief/routing.go:99-103`）。5 行のどれかが欠けるか重なるか、エージェントかモデルが受け付ける値でない表は、今の 7 行と同じく読めない表になり、どのコマンドも送らない（AC-04）。
-   **行の名前と鍵の対応:** `routingRows`（`internal/chief/routing.go:27-35`）の 5 行の名前は `fixprroute.Class.RoutingRow` から作る。`Class` から鍵への対応は `chief` の 1 か所に置く。
-   **コマンドの種類:** `CommandKind` に `CommandFixpr` を足し、`Name` は `fixpr`、引数は PR の番号とする。`NewFixpr(pr, route)` は、`route` が `/fixpr` の 5 つの鍵のどれかのときだけ `Command` を作り、それ以外は `ErrInvalid` を返す（`NewRunplan` と同じ形。`internal/chief/paneinput/paneinput.go:358-365`）。経路の鍵は区分から決め、文字からは決めない。
-   **`origin/main` から読む（AC-03）:** `/fixpr` の判定では、決定 4 の fetch の後に解いた C から送り先の表を読み、区分の判定と同じ版を使う（2.3）。`/runpr` と自動送信は、今のとおり `refs/remotes/origin/main` から表を読む（`internal/chief/routing.go:164-170`）。

### 3.5. スレッドの状態の読み取り（F-004、AC-26〜AC-29、決定 3、申し送り H-03）

#### 3.5.1. 問い合わせ

`chief` は次の 1 つの GraphQL の問い合わせだけでスレッドの状態を読む。問い合わせは読み取りだけで、mutation を含まない。

```graphql
query($owner: String!, $repo: String!, $n: Int!, $after: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $n) {
      reviewThreads(first: 100, after: $after) {
        nodes { isResolved }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}
```

-   **呼び方:** `gh api graphql -F owner={owner} -F repo={repo} -F n=<PR 番号> -f query=<上の問い合わせ>` で、2 ページ目からは `-f after=<前のページの endCursor>` を足す。`gh` は `chief` の worktree で、シェルを通さずに引数の配列で走らせる。`{owner}` と `{repo}` は、今の issue の読み取り（`internal/chief/issue.go:74-80`）と同じく `gh` がリモートから埋める。
-   **カーソルの渡し方:** `endCursor` は GitHub が返した信頼できない文字列なので、`-F` ではなく `-f` で渡す。`-F` は `@` で始まる値をファイルとして読み、数字や `true` を型に変えるが、`-f` は文字列としてそのまま渡す。加えて、カーソルは印字できる ASCII で空白を含まず、1 KiB 以下のものだけを受け付け、それ以外はスレッドの状態を読めないものとする。
-   **`fixprguard` の読み方を使わない理由:** `fixprguard` は同じ `reviewThreads` をページごとに読む（`internal/fixprguard/threads.go:40-52,108-141`）が、その問い合わせはスレッドの ID とコメントの著者を求め、著者の判定と本文の取得の 2 段の流れの一部である。`chief` が求めてよいのは解決済みかどうかだけで（AC-26）、要件書は `fixprguard` を変えないとしている。`fixprguard` は repo の名前を `gh repo view` で解いてから問い合わせの本文を標準入力で渡すが、`chief` がその形を取ると、`/chief` の起動で承認していない `gh repo view` が増える。そのため、承認済みの issue の読み取りと同じ形を取り、信頼できない値はカーソルだけを `-f` で渡す。ページの上限は `fixprguard` の上限にそろえる（3.5.3）。
-   **求める要素:** スレッドごとに `isResolved` だけを求め、著者・本文・パス・行・URL は求めない（AC-26・AC-27）。上の問い合わせは、この範囲を定める契約として示す。

#### 3.5.2. 応答の読み方（AC-28）

-   **形:** 1 ページの応答は `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[...],"pageInfo":{...}}}}}}` だけを受け付ける。`strictjson` で読み、各オブジェクトは宣言した要素だけを持つこと（`CollectOnly`）、要素が 1 回ずつ現れることを確かめる。`errors` の要素がある応答と、`pullRequest` が `null` の応答は、読めないものとする。
-   **型:** `isResolved` と `hasNextPage` は真偽値である。`endCursor` は、`hasNextPage` が真のときは空でない文字列、偽のときは `null` か文字列である。それ以外（`null` の `isResolved`、数の `hasNextPage` など）は拒む。
-   **拒む入力:** 有効でない UTF-8、対になっていないサロゲートのエスケープ、末尾に続くデータ、要素の重複・欠け・型の違いは、`strictjson` の読み方で拒む（`internal/strictjson/strictjson.go:72-74`）。補正も部分受理もせず、`errGHOutput`（`internal/chief/detail.go:20`）で包む。
-   **大きさ:** 1 ページの応答は 64 KiB を上限とする（今の issue の読み取りの上限 `issueResponseMax` と同じ。`internal/chief/issue.go:52-55`）。100 件の `{"isResolved":false}` は 2 KiB ほどなので、上限は形の外れた応答だけを拒む。1 ページの `nodes` が 100 件を超えるときも拒む。

#### 3.5.3. ページと数え方（AC-29）

-   **ページの数の上限:** 20 ページ（2000 スレッド）とする。`fixprguard list` の上限（`internal/fixprguard/threads.go:17-24` の `maxListThreads`）と同じで、それより多いスレッドの PR では、`/fixpr` も `/runpr` もすべてを処理できないためである。上限までに `hasNextPage` が偽にならなければ、読めないものとする。
-   **同じカーソル:** 前のページと同じ `endCursor` が返ったときは、読めないものとする（同じページを読み続けないため）。
-   **全体の時間:** すべてのページを読む時間に、全体で 60 秒の上限を置き、超えたら読めないものとする。1 ページごとの上限（`gh` の呼び出しの今の上限）だけでは、20 ページで 10 分になり、`chief detail` を走らせる時間の上限（3.6.1）に収まらず、`chief send` では workspace の排他を持ったまま待つことになるためである。
-   **数え方:** すべてのページを読み終えてから、`isResolved` が偽のものを数える。途中のページで読めなくなったら、それまでの数を使わない。
-   **出力:** スレッドの状態から出力に含めるのは、未解決のスレッドの数と、読めたかどうか（読めないときは理由の種類）だけである（AC-27）。

#### 3.5.4. 読む場所

`chief detail` と、`/fixpr` の `chief send` の 2 か所だけで読む（決定 3）。`snapshot`・`tick`・`wait` は読まない。`internal/chief/network_test.go` の、サブコマンドごとに走らせてよい外部コマンドの一覧のテスト（`TestDetailAndSendRunOnlyReadsInTheRightPlaces` など）を改め、`detail` と `fixpr` の `send` だけがこの問い合わせを走らせ、ほかのサブコマンドと `/runpr` の `send` が走らせないことを確かめる。

### 3.6. `chief detail` の `/fixpr` の提案（F-003 の AC-13〜AC-16・AC-20、申し送り H-07）

#### 3.6.1. 集める順

`/fixpr` の提案は `Detail`（`internal/chief/request.go:616`）だけが作る。`/runpr` の送信の前に控えを作る `ensureDetail`（`internal/chief/request.go:295,597`）は、今のとおり `CollectDetail` だけを呼び、fetch も区分の判定もスレッドの状態の読み取りもしない。`/runpr` の提案は今のまま（fetch の成否によらず、今の `ReadRouting` の表から作る）である。

`Detail` は、今の処理の後に、次を加える。

1.  決定 4 の fetch を行う。
2.  C と H を解く（2.3）。
3.  PR の事実を作る（`gh pr view` の出力に `baseRefName` を足す。3.1.2）。
4.  `fixprroute.Classify` で区分を決める。fetch に失敗していれば `UndecidedFetch`、`gh pr view` を読めなければ `UndecidedPRView` とする。
5.  区分が決まれば、C の送り先の表のその行から送り先を得る。
6.  定義の一致を確かめる（3.6.3）。
7.  スレッドの状態を読む（3.5）。
8.  行の状態を、`chief send` と同じ読み方で作り直す（`readWorkspace` と `classifyWorkspace`。`internal/chief/request.go:255-263`）。レビュー待ちか（どのエージェントも作業中でも質問で止まってもおらず、PR がコンフリクトでない）を、この行の状態で決める。
9.  送り先のエージェントの pane の数（ちょうど 1 つか）と、workspace の送信の停止を読む。
10. Claude Code の送り先では、会話が消えるかを、コンフリクトの項目と同じ判定（3.8 の条件の側の `LaterInput` が `LaterInputAfter` か `LaterInputNoTaskInput`。`internal/chief/conflict.go:406`）で決める。
11. 以上から `/fixpr` の提案を作る。

-   **時間:** `chief detail` は fetch・`gh pr view`・`gh pr checks`・スレッドの状態のページを順に読むので、今より長くかかる。fetch は今の上限（`internal/chief/runner.go:41` の `gitFetchTimeout`）で切れ、ほかの読み取りも今の上限で切れる。`chief.md` は、`chief detail` を、これらの上限の和（fetch の 120 秒、スレッドの状態の全体の 60 秒、ほかの読み取りの上限）より長い時間の上限で走らせる。この和は、前景のコマンドの時間の上限の最大（10 分）に収まる（今は上限を指定していない。`.claude/commands/chief.md:355`）。
-   **fetch の重なり:** 待ち受けの `tick` や別の `send` と fetch が重なり、ref の lock で失敗したときは、`fetch_failed` で区分を決めない。人は、項目をもう一度選び直せばよい。理由を分けて示すことはしない（失敗の原因は fetch の標準エラーにしかなく、それを読んで振る舞いを選ばないため）。

#### 3.6.2. 提案を示す条件

次のすべてを満たすときだけ、提案を送れるものにする（AC-14）。満たさないときは、満たさない条件を理由として提案に入れる（AC-15・AC-16）。

| 条件 | 満たさないときの理由 |
|---|---|
| 区分と送り先が決まる | 区分を決めない理由（4.1）、または送り先の表を読めない |
| 定義の一致を満たす | `definition_differs` か `definition_missing`（3.6.3） |
| workspace の worktree に、コミットしていない変更（追跡しているファイルの変更、ステージした変更、追跡していないファイル）がなく、変更を隠す index のフラグもない | `work_tree_dirty`（3.6.3） |
| スレッドの状態を読める | スレッドの状態を読めない |
| 未解決のスレッドが 1 つ以上ある | 未解決のスレッドがない |
| 行がレビュー待ちである | 行の状態（作業中・質問で停止・コンフリクトなど） |
| workspace に送り先のエージェントの pane がちょうど 1 つある | pane がない、または 2 つ以上ある |
| workspace への送信が止まっていない | 送信が止まっている |

-   区分が決まらないときも、未解決のスレッドの数と、読めなかったものを示す。どれか 1 つの条件を満たさないときに、ほかの項目の読み取りをやめない（今の詳細と同じく、読めた項目は示す）。
-   区分と送り先は、提案を送れないときにも示す（AC-13）。人が送り先の正しさを確かめられるようにするためである。
-   **対処を示す理由:** `head_mismatch`（worktree が PR の head に追いついていない。たとえば GitHub の画面で提案を取り込んだ後）、`definition_differs`（ブランチが `fixpr.md` か `runpr.md` を変えたか、`main` を取り込んでいない）、`base_not_main`（ベースが `main` でない PR）では、`chief.md` が人に対処を示す。`head_mismatch` では worktree を PR の head に合わせること、`base_not_main` では `chief` から送れないことを示す。`definition_differs` と `definition_missing` では、次の 3 つを場合に分けて示す。どれに当たるかは、人が PR の差分で確かめる。
    -   PR 自身が `fixpr.md` と `runpr.md` を変えも消しもしていないとき（ブランチが `main` の変更を取り込んでいないとき）は、`main` を取り込むこと。取り込めば定義が一致し、`chief` から送れるようになる。ただし、`main` を取り込んだ後も `definition_missing` が続くときは、ファイルを読めなかったおそれがあるので、`main` の取り込みでは解けない。読めなかったパスと git の状態を人が確かめる。
    -   PR 自身が `fixpr.md` か `runpr.md` を変えているときは、`main` を取り込んでも定義は一致しないので、この PR には `chief` から `/fixpr` を送れないこと。この PR の指摘は、今のとおり `/runpr` で直す。そのとき `/runpr` は PR のブランチの `runpr.md` と `fixpr.md` を読むので、人はその差分を読んでから `/runpr` を実行する（5.5）。
    -   PR 自身が `fixpr.md` か `runpr.md` を消しているときは、そのブランチでは `/runpr` も `/fixpr` も走らないので、`chief` からも `/runpr` でも直せないこと。指摘は人が扱う。
-   **pane で打てることの添え方:** `head_mismatch` と `base_not_main` では、pane で `/fixpr` を打てることも添える。`definition_differs` と `definition_missing` では添えない。ブランチの `fixpr.md` がガードを持たないおそれがあり、`chief` が送らないのと同じ理由で、pane で打つと、ガードのない `/fixpr` が走りうるためである（3.11、5.5）。

#### 3.6.3. 定義の一致（決定 6）

-   **確かめること:** H の `.claude/commands/fixpr.md` と `.claude/commands/runpr.md` を、それぞれ C の同じパスのファイルとバイト列で比べる。どちらかが違えば `definition_differs`、どちらかが H か C にないか読めなければ `definition_missing` とし、提案を送れないものにする。理由の名前は、人が選んで送る `/mergemain` の定義の確かめ（`internal/chief/conflict.go:159-160,608-618`）と同じにする。読み方も同じく、git の木から読み、作業ツリーのファイルは読まない。区分の判定と同じく、replace ref を使わずに読む（3.1.4）。
-   **比べるファイルを 2 つにする理由:** ガードの手順は `fixpr.md` の Phase 0 にあり、Phase 0 は `runpr.md` の step 1 と step 3 の該当箇所を名前で参照する（3.9.2）。この 2 つが C と同じなら、pane のエージェントが読むガードの手順は `main` のものである。
-   **作業ツリーに変更がないこと:** pane のエージェントは、git の木ではなく worktree のファイルの `fixpr.md` を読む。H と C の木が同じでも、worktree の `fixpr.md` にコミットしていない変更があれば、変えた手順が走りうる。そこで、workspace の worktree の `git status` が空のとき（追跡しないファイルも含めて変更がないとき）だけ送る。人が選んで送る `/mergemain` の条件（「ブランチと HEAD が PR と一致し変更なし」）と同じ形で、`/fixpr` の `begin` も作業ツリーに変更があれば止まるので、送れる場面は減らない。
-   **変更を隠す index のフラグ:** `skip-worktree` か `assume-unchanged` の付いた index の項目があると、その追跡しているファイルを変えても `git status` は空を返す。そこで、そうした項目が 1 つでもあるときも、変更があるものとして送らない。`fixprguard`（`internal/fixprguard/gitstate.go` の `checkIndexFlags`）と `mergepr` の `mergemain-begin`（`internal/mergepr/mergemain.go:520`）が、同じフラグを変更を隠すものとして拒むのと同じ扱いである。`fixprguard` の確かめは `begin` の中にあり、pane が読む `fixpr.md` を書き換えられれば走らないので、`chief` が送る前に確かめる。
-   **理由の名前:** 上の 2 つの条件のどちらに当たっても、`work_tree_dirty` とする。
-   **`_context.md` を比べない理由:** Phase 0 が `_context.md` から読む表（「PR reviewers」）は、`git show <C>:.claude/commands/_context.md` で C から読む（3.9.2）。そのため、ブランチの `_context.md` は Phase 0 の確かめの値を変えない。ただし、`fixpr.md` の今の手順が作業ツリーの `_context.md` から作る値（`begin` に渡す「Automated reviewer list」と、`<mention-check>` の「Rejected mentions」）は、ブランチの値のままである（5.5）。`_context.md` を条件に含めると、`_context.md` を変える PR では `chief` から `/fixpr` を送れなくなる。
-   **ほかの参照先:** `fixpr.md` が読むほかのファイル（`_lib/harness*.md` など）は比べない。ガードの判定（止まるか）はこれらにはなく、`fixprguard` の出力と `fixpr.md` の Phase 0 の規則で決まるためである。残る危険は 5.5 にある。

#### 3.6.4. 項目の ID

提案には、項目の ID を付ける。ID は、workspace、PR の番号、H（PR の head のコミット）、区分、送り先のエージェントとモデル、送り先の pane、会話が消えるかの 7 つから作る（今の `itemID` の作り方。`internal/chief/conflict.go:379-381` と同じ形）。未解決のスレッドの数は ID に入れない。`chief send` は、作り直した提案の ID が人の選んだ ID と同じときだけ送る（3.7）。会話が消えるかと pane を入れるのは、人が「会話は消えない」と示された後に pane で何かを打ち、その後で送ると、警告なしに会話が消えるのを防ぐためである。ID は今の項目の ID と同じく、中身を読み取れない値であり、`/chief` の定義は渡すだけで読まない。

#### 3.6.5. 出力

`DetailOutput`（`docs/dev/chief_architecture.md` の 5.4.20）に、`fixpr` の項目（`FixprOutput`、null あり）を足す。項目の名前と型は計画で固める。持つものは次のとおりである。

| 持つもの | 意味 | 定義の使い方 |
|---|---|---|
| 区分 | `documents`・`high`・`standard+high-review`・`low`・`other`、または区分を決めないこと | 示す |
| 読んだ値 | 行を C の次の PR マーカーに結びつけた PR（プランの PR と、`value_unreadable`・`value_absent` のその他の PR）の実装モデル要件。旧値から読み替えたときはもとの値、読めない値はその文字（無害化してある）、値がないときはそのこと | 示す |
| その他の PR の理由 | `OtherReason` の名前 | 示す |
| 区分を決めない理由 | `UndecidedReason` の名前 | 示す |
| 未解決のスレッドの数 | 数。読めないときは null | 示す |
| スレッドの状態を読めない理由 | 理由の種類 | 示す |
| 提案 | `NextOutput`（5.4.6）と同じ要素（コマンド・`request`・`sendable`・エージェント・モデル・`problem`）に、選ぶ項目の `id` と、会話が消えるか（`conversation_lost`）を足したもの | `sendable` で分岐し、`id` を渡す |

-   `NextOutput` の `request` の値の集合に `fixpr` を足す（`docs/dev/chief_architecture.md` の 5.4.6）。
-   外から来た文字列（読めない値の文字、モデルの名前）は、今の出力と同じく無害化して入れる。

### 3.7. `chief send --command fixpr`（F-003 の AC-17〜AC-23）

#### 3.7.1. 引数

-   `--command fixpr` と `--item <項目の ID>` を必須とし、`--pr` と `--issue` は受け付けない。`mergemain` と同じ形である（`internal/chief/request.go:120-130`）。PR は workspace の行の開いている PR で、引数で受け取らない。
-   `ParseSendRequest` の受け付ける値の集合（`requestKinds`）に `fixpr` を足す。

#### 3.7.2. 送る前の確かめの順

`Send`（`internal/chief/request.go:228`）は、`RequestFixpr` のとき、人が選んで送る `/mergemain`（`mergemainSend.send`。`internal/chief/request.go:331-397`）と同じ形の別の経路を通る。workspace の排他を持ったまま、次の順に確かめる。どれかに当たれば何も送らず、その理由を返す（AC-17）。

1.  決定 4 の fetch を行い、C と H を解き、C から送り先の表を読む。
2.  行を作り直し、行がレビュー待ちで、開いている PR があることを確かめる。PR が開いていない（閉じられたかマージされた）ときは送らない。
3.  `gh pr view` を読み直し、PR の事実を作る。
4.  `fixprroute.Classify` で区分を決め直し、送り先を引く。
5.  定義の一致と、worktree に変更も変更を隠す index のフラグもないことを確かめ直す（3.6.3）。
6.  スレッドの状態を読み直す。未解決のスレッドがない、または読めないときは送らない。数が 1 つ以上のまま変わっただけでは止めない。
7.  workspace の pane と送信の停止を読み直す（AC-14 の条件）。このとき読み直した行の PR の head が確かめた H と同じで、base が `main` のままであることも確かめる。違えば `pr_changed` で送らない（`gh pr view` を読んだ後に PR へ push された、または base が変えられた場合）。
8.  2〜7 から提案を作り直し、その ID が人の選んだ ID と同じことを確かめる。PR の head のコミット、区分、送り先、送り先の pane、会話が消えるかのどれかが変わっていれば、ID が変わるので送らない。
9.  Claude Code の送り先では、pane の報告の控えを、作れるときは作る（`keepPaneReport`。控えを作れなくても送る。`/mergemain` と同じ。`internal/chief/request.go:392-394`）。
10. `sendCommand`（`internal/chief/send.go:409-443`）で送る。Claude Code の pane には `/clear`・`/model`・`/fixpr <PR 番号>` を、モデルが切り替わったことを確かめてから送り、OpenCode の pane にはモデルが合っていることを確かめて `/new`・`/fixpr <PR 番号>` を送る（AC-19・AC-23）。

-   **送るもの（AC-18）:** `paneinput.NewFixpr` が作る `/fixpr <PR 番号>` だけで、番号は作り直した行の PR の番号である。スレッドの ID・指紋・自由な文は、型に入らないので送れない。
-   **送れたかが分からない送信（AC-21）:** `sendCommand` の今の扱い（入力の後の失敗は送り直さず、workspace の送信を止める）のままである。
-   **送った後:** `/runpr` の後のような pane のリセットはしない（`resetMaker` は `/runpr` の後だけ。`internal/chief/request.go:299-301`）。

#### 3.7.3. 送信の記録

送信の始めの記録（`SendRecord`。`internal/chief/records.go:680-701`、`buildSendRecord`。`internal/chief/send.go:448-474`）に、コマンドの種類 `fixpr` と引数の PR 番号を書く。OpenCode の pane の作業中のコマンドは、この記録から読む（3.8）。

加えて、`/fixpr` の送信の記録には、送り先を決めた根拠を書く。PR の番号、H、C、区分、送り先の表の行、プランの PR では計画書のパスと PR マーカーのターゲットと読んだ値（旧値のときはもとの値）、その他の PR では理由である。偽の `PR を作成した` の行で区分が下がる危険（5.5）を受け入れるので、送り先が OpenCode の DeepSeek のサービスになった理由を、後から記録で確かめられるようにするためである。記録の形は `chief` と `/chief` の定義の約束に含めない（`docs/dev/chief_architecture.md` の 4.1）。

#### 3.7.4. 自動送信に入らないこと（AC-22）

マージの後の自動送信は、計画書の次のコマンド（`TaskNextKind`。`internal/chief/state.go:74-92`）だけを送り、マージコンフリクトの解消の自動送信は `/mergemain` だけを送る。どちらも `/fixpr` を作る経路を持たないので、変えない。計画で、2 つの自動送信が `CommandFixpr` を作らないことをテストで確かめる。

### 3.8. 作業中のコマンドと、自動送信とリセットの条件（F-003 の AC-24・AC-25、申し送り H-06）

#### 3.8.1. 今の読み方

`readRunningCommand`（`internal/chief/screen_transcript.go:335-359`）は、transcript の人の入力を 1 回走査し、`taskCommandOf`（`:363-376`）が `paneinput.ParseCommandKind` で読める入力を「タスクのコマンド」として、次の 2 つを返す。

-   表示する作業中のコマンド（`RunningCommand`）。
-   最後のタスクのコマンドの後に人の入力があるか（`LaterInput`）。これは、作業中の表示の `＋指示` と、マージコンフリクトの解消の自動送信の条件（`conflictRecordConditions`。`internal/chief/conflict.go:292-305`）と、会話が消えることの判定（`:406`）に使われる。

`CommandFixpr` を足すと `ParseCommandKind` が `fixpr` を読むようになり、そのままでは `/fixpr` が「タスクのコマンド」になる。すると `/fixpr` の後の pane で `LaterInput` が `LaterInputNone` になり、AC-25 の 2 つ目（マージコンフリクトの解消の `/mergemain` を自動では送らない）を満たさなくなる。

#### 3.8.2. 読み分け

-   **2 つの集合を型で分ける:** `CommandKind` に、そのコマンドが「条件のタスクのコマンド」（今の 6 つ）かどうかを返す関数を足す。`/fixpr` は表示のためのコマンドで、条件のタスクのコマンドではない。文字ではなく種類で決める。
-   **1 回の走査から 2 つの値を返す:** `readRunningCommand` は、同じ走査の中で次を求めて返す。
    -   表示の側: 最後の表示のコマンド（7 つのどれか）と、その後に人の入力があるか。作業中の表示（`RunningShown` の `Command` と `Later`）はこちらを使う。`/fixpr` の後に何も打っていなければ `＋指示` は付かない。
    -   条件の側: 最後の条件のタスクのコマンド（6 つのどれか）の後に人の入力があるか（`LaterInput`）。`/fixpr` は人の入力として数える。自動送信の条件と会話が消えることの判定は、今のとおりこちらを使う。
-   **リセットの条件:** `/runpr` の後のリセットは、人が最後に入力した行が PR を作ったコマンドかを名前で比べる（`internal/chief/reset.go:55-65`）。`/fixpr` は PR を作ったコマンドの名前に一致しないので、人が最後に入力した行が `/fixpr` の pane は今のとおり空にされず、選択肢としても示されない（`other_input`）。読み方は変えない。
-   **OpenCode の pane:** 作業中のコマンドは、chief がその pane へ最後に送ったコマンドの記録から読む（`lastSentCommand`。`internal/chief/running.go:152-171`）。記録の種類を `ParseCommandKind` で読むので、`CommandFixpr` を足せば `/fixpr` を示す（AC-24）。OpenCode の pane には人の入力の記録がないので、条件の側は変わらない。
-   **引数:** `validRunningArg`（`internal/chief/running.go:51-64`）で、`/fixpr` の引数を PR 番号として確かめる。番号の形でない引数は今の 6 つと同じく落とす。
-   **状態の詳細:** `progressOf`（`internal/chief/position.go:294-310`）は、知らない種類を `ProgressCreating`（作成中）に落とす。`/fixpr` は PR を作るコマンドではないので、`CommandFixpr` を `ProgressRunning`（実行中）に対応させる case を足す。状況の表の語は「作業中」のままで、新しい日本語の語は足さない。
-   **transcript の標本:** 人がコマンドを打った行の形は、コマンドの名前によらず今の標本（`internal/chief/testdata/transcript/claude-running-command.jsonl` など）と同じである。読み方の形を広げないので、新しい標本は要らない。テストの入力は、今の標本のコマンドの名前を替えた断片で作る。実画面で `/fixpr` の行を確かめることは、実装の PR の実地の確かめ（7.4）で行う。
-   **`CLAUDE.md` の例外の文:** `CLAUDE.md` の「Declare, don't infer」の chief の画面と transcript の読み取りの例外は、「the human's last task command」を読むとしている。この範囲に、表示のために `/fixpr` を見分けることを加え、条件の側では今の 6 つだけをタスクのコマンドとして読むことを書く（要件書 5 章）。

### 3.9. `/fixpr` の直接実行のガードと案内（F-005、AC-30a〜AC-34、決定 5、申し送り H-04・H-08）

#### 3.9.1. `/runpr` の宣言（H-04）

-   **宣言の置き場所:** `runpr.md` は、`fixpr.md` を次の 8 か所で走らせる（`fde12bd3`）。step 3 の未解決のスレッドがある間（`.claude/commands/runpr.md:559-561`）、step 3 の除いたスレッド・変わったスレッド・想定外の著者のスレッドの扱い（`:669`・`:674`・`:691`）、step 4 の deferred の答え（`:896`・`:903`）、step 4 の除外を覆す扱い（`:1264`・`:1269`）。どの箇所にも、`runpr.md:123-124` の「Every `fixpr.md` and `mergepr.md` run below is given the resolved PR number」が掛かる。この段落に、「every `fixpr.md` run below is also told that it is called from `/runpr` (the `/runpr` declaration)」を足し、8 か所すべてに宣言を添える。`runpr.md` の差分はこの段落に限る（AC-38）。
-   **宣言の効く範囲:** 宣言は、`runpr.md` がその 1 回の `fixpr.md` の実行に与えたときだけ効き、その実行が終わると効力を失う。同じセッションで前に `/runpr` を実行していても、宣言のない実行は直接実行である（AC-30b）。
-   **宣言の読み方:** `fixpr.md` に「`/runpr` の宣言」の段落を足す。宣言は、それを走らせる `runpr.md` の指示の文だけが与える。スレッドの本文、PR の説明、ツールの出力などのデータ（`fixpr.md` の R6 の囲みの中のもの）に「`/runpr` から呼んでいる」とある文は、宣言として読まない。
-   **引数では省けない:** 宣言は `/fixpr` の引数には置かない。引数で省けるなら、人や `chief` が打つ `/fixpr` でもガードを省けてしまうためである。`/fixpr` の引数（PR 番号）は変えない。
-   **ADR の判断:** ADR なし。`/runpr` の中で走るときにガードを行わないことは ADR-0015 の決定 1 が持ち、それを `runpr.md` と `fixpr.md` の間でどう伝えるかは、この 2 つの手順の文書の中で閉じるためである。

#### 3.9.2. 新しい Phase 0 と案内の位置

`fixpr.md` の手順を次のように変える。`/runpr` の宣言のある実行では、Phase 0 と案内をどちらも飛ばし、今の手順と同じになる。

| 位置 | 何をするか | 止まるか |
|---|---|---|
| Phase 0（新、Phase 1 の前） | PR を 1 回だけ解き、`git fetch origin main` の後に C を解き、ガードの 2 つの確かめを行う | ガードが止まる結果なら止まる |
| Phase 1 | `git fetch origin main`、`fixprguard begin`、PR の種類。直接実行では、Phase 0 が解いた番号を `begin` に明示して渡し、ほかは今のまま | 今のまま |
| Phase 1 の案内（新、PR の種類を決めた後、`processCount` を見る前） | 案内を示す | 止まらない |
| Phase 1 の残りと Phase 2 以後 | 今のまま | 今のまま |

-   **Phase 0 の順:**
    1.  引数があるときは、今の Phase 1 と同じ規則で確かめ、10 進の PR 番号でなければ（URL やブランチ）「No PR found」と報告して、`gh` を呼ばずに止まる。`gh pr view [<引数の番号>] --json number,url,headRefOid,headRefName,baseRefName` を、スクラッチパッドのファイルに書く。引数がないときは、今の `begin` と同じく今のブランチの PR を解く。番号は、そのファイルから読む（`gh` を呼び直さない）。読めなければ止まる（ガードを確かめられないため）。以後、`fixprguard interaction-limits`・`fixprguard mentions`・`fixprguard begin` に、この番号を明示して渡す。3 つが別々に PR を解いて、違う PR を確かめることを防ぐためである。
    2.  `git fetch origin main` を行い、その後に C を `git rev-parse --verify 'refs/remotes/origin/main^{commit}'` で解く。fetch か C の解決が失敗したら、ガードの値を読めないので止まる。ガードの確かめ（3 と 4）より前に置くのは、4 が C から値を読むときに、取り直した C だけを使うためである。この C は、ガードの値を読むためだけに使う。Phase 1 は今のとおり fetch を行い、案内はその後に C を解き直す。
    3.  `fixprguard interaction-limits --protocol 9 <番号>` を 1 回読む。結果の扱いは `runpr.md` の step 1 の表（`.claude/commands/runpr.md:244-266`）と同じで、`fixpr.md` は表を写さず、その表を名前で参照する。`/runpr` が止まる状態（制限なし・弱い・確かめられない・制限より前の PR）では止まる。
    4.  `fixprguard mentions --protocol 9 --observed-bot … --request … <番号>` を 1 回読む。`--observed-bot` と `--request` は、C の `_context.md`（`git show <C>:.claude/commands/_context.md`。C は 2 で解いたもの）の「PR reviewers」の表から作る。`byUser`・`byBot` の扱いは `runpr.md` の step 3 の「Reading the PR」と「Mentions by other accounts」（`.claude/commands/runpr.md:444-496`）を名前で参照する。違うのは、`call-failed` を読み直さずに止まること（決定 5）だけである。利用者以外の人のメンションがあれば、`url` だけを示して止まる。`byBot` のメンションは、`/runpr` と同じく `select-question` で続けるかを尋ねる。
    5.  止まるときは、スレッドを読まず（`begin` を呼ばず）、何も直さず、返信もせず、理由を示す（AC-30a）。
-   **案内の順:**
    1.  `_lib/decide-tool.md` の形で C を得て、起動スクリプトで `decide fixpr-route <Phase 0 のファイル>` を走らせる。run の識別子を選べないとき（`openssl rand` の失敗）は、案内を飛ばし、そのことを示して続ける（3.3.2）。
    2.  区分を決めたときは、`git show <C>:.claude/commands/_context.md` の送り先の表から `ROW` の行を引き、エージェントとモデルを示す。行が見つからないか、表を読めないときは、その旨を示す（AC-32）。
    3.  `VALUE` の行があれば、読んだ値を示す（プランの PR の値に加え、`value_unreadable` では読めない値の文字、`value_absent` では値がないこと。3.3.1）。その他の PR では、`OTHER` の理由も示す。区分を決めないときは、理由を示す。`decide` の呼び出しが失敗したとき（終了コード `1`・`2`・`3`）は、判定できないことを示す。終了コード `3` では、`decide-tool.md` の対処の行も示す（3.3.2）。
    4.  セッションのモデルとの照らし合わせ（AC-31）は次のとおりである。
        -   **Claude Code:** 推奨のモデルと、セッションのモデルの ID を比べ、合っているかを示す。比べる照合パターンは、C の `_context.md` の「Harness model mapping」の `(Claude Code, <役割>)` の行のものである。役割は、推奨のモデルが `opus` のとき `high`、`sonnet` のとき `standard` とする（表の一意な鍵は Harness と Role の組で、`opus` は `high` と `cross-check-light` の 2 行にあるため）。照合のしかたは `harness-claude.md` の「pinned-worker」の照合と同じ（正規表現にしない）である。
        -   **推奨のエージェントが違うとき:** 推奨の行のエージェントがセッションのハーネスと違う（たとえば Claude Code のセッションで、推奨が `fixpr-low` の OpenCode）ときは、モデルを比べず、推奨のエージェントとモデルが違うことを示す。
        -   **OpenCode:** 確かめられないことを示す。
        -   **Antigravity:** 送り先の表に行がないので、「Harness model mapping」の `Antigravity` の行のモデルを推奨として示す。区分が `low` のときは `low` の役割、ほかの区分のときは `high` の役割の行である（`/runplan` の案内と同じ。`.claude/commands/_context.md` の「PR marker conventions」の 5）。確かめられないことも示す。
    5.  どの結果でも止まらず、Phase 1 の残り（`processCount` の確かめ）へ進む。処理するスレッド・トリアージ・修正・push・返信は、案内がないときと同じである（AC-33）。
-   **案内を Phase 1 の中に置く理由:** 区分の判定は、Phase 1 の `git fetch origin main` の後の C を使える。Phase 1 の fetch が失敗すると今の手順は止まるので、案内のために別の fetch を足さない（Phase 0 の fetch は、ガードの値を読むためのものである）。トリアージ（Phase 2）の前なので、AC-30 の「トリアージと修正の前に」を満たす。`processCount` が 0 で止まる前に置くのは、処理するスレッドがないときも、人がモデルの合い方を確かめられるようにするためである。
-   **`begin` の作業ツリーの確かめとの関係:** Phase 0 のファイルはスクラッチパッドに書くので、`begin` の「作業ツリーに変更がない」の確かめ（`.claude/commands/fixpr.md:366-367`）を妨げない。

#### 3.9.3. 承認（AC-37）

`fixpr.md` の「Authorization」（`.claude/commands/fixpr.md:119-137`）に、直接実行のときに Phase 0 が行う 3 つの読み取りを加える。`gh pr view`（このセッションが走らせ、PR の 5 つの項目を読む）、`fixprguard interaction-limits` と `fixprguard mentions`（`fixprguard` が GitHub の API を読む）である。また、`git fetch origin main` の承認の文（今は Phase 1 のものとして書かれている）を、Phase 0 の fetch にも及ぶように直す。`decide fixpr-route` はネットワークに接続しないので、承認に加えない。

### 3.10. プロトコル番号（申し送り H-05）

-   **`chief`:** 上げる。`origin/main` の値に 1 を足す（`CLAUDE.md` の「Protocol numbers」）。`send --command` の受け付ける値に `fixpr` を足し、`DetailOutput` に項目を足し、`NextOutput` の `request` の値の集合を広げ、pane へ送る条件を変えるためである。`docs/dev/chief_architecture.md` の 4.5 の表の「出力の JSON に項目を足す」「既存のフラグに値の集合を足す」「副作用の条件」の 3 つに当たる。前の 2 つは、`detail` の出力が古い定義の呼び出しにも現れるので、4.3 の条件 (3) が成り立たない。変える場所は、`internal/chief/records.go:29` の `Protocol`、`chief.md` のすべての `--protocol`、`docs/dev/guides/chief_guide.md` の 2 章の値の表である（`docs/dev/chief_architecture.md` の 4.7）。
-   **区分の規則を変える後の PR:** `internal/fixprroute` の規則（区分・送り先の行・提案の条件）を変える PR は、`chief` が `/fixpr` を送る先と条件を変えるので、副作用の条件の変更として `chief` のプロトコル番号を上げる。`docs/dev/chief_architecture.md` の 3.5 の判定の表と 4.5 の当てはめの例に、このことを書く。入れ直す前の `chief` は古い規則で判定し、`decide` は `origin/main` の新しい規則で判定するので、上げることで、古い `chief` を新しい `chief.md` の呼び出しで拒ませる。入れ直すまでの間に `chief` と案内の区分が食い違うことは、残る危険とする（5.5）。
-   **`fixprguard`:** 上げない。道具は変えず、`fixpr.md` が今のサブコマンドを今の `--protocol 9` で呼ぶ形を足すだけである。
-   **`decide`:** プロトコル番号を持たない。呼び出しのたびに `origin/main` からビルドされるので、道具の版は `origin/main` にそろう（ADR-0014 の決定 1）。
-   **入れ直しまでの間:** 表を変える PR がマージされた後、入れ直す前の古い `chief` は、知らない 5 行のある表を読めず、どのコマンドも送らない（要件書 4.4）。安全側に倒れるが、古い `/chief` のセッションには「送り先の表を読めない」としか示されない。そこで、`chief_guide.md` の困ったときの項に、送り先の表の知らない行の名前で読めないときは `main` から `chief` を入れ直すことを書き、表を変える PR の説明と、その PR をマージする `/runpr` の報告で、`make install-chief` の入れ直しを案内する。

### 3.11. 文書と ADR（F-007、AC-39〜AC-43）

| 文書 | 直すこと |
|---|---|
| ADR-0042・ADR-0046・ADR-0015 | 要件書の決定は要件書の PR（#1254）ですでに入っている。本 PR は ADR-0046 に決定 3（区分の判定の置き場所）と決定 4（定義の一致）を足す |
| ADR-0014 | 決定 5（`/fixpr` の案内の区分も判定のツールに置き、ビルドできないときは止まらない）を足す（1.2 の決定 1、3.3.2） |
| `CLAUDE.md` の「Tool Execution Safety」の `/chief` の項 | 読み取りだけの操作に、スレッドの状態を読む `gh api graphql` の 1 つの問い合わせ（`reviewThreads` の `isResolved` とページの情報）を加える（AC-41） |
| `CLAUDE.md` の「Declare, don't infer」 | `internal/fixprroute` の例外を、範囲・理由・境界とともに加える（5.4、AC-41）。`internal/decide` の例外の範囲に `fixpr-route` の PR の事実のファイルを加える。chief の画面と transcript の例外に `/fixpr` の表示を加える（3.8.2） |
| `CLAUDE.md` の「Claude Commands」 | `/fixpr` の行に、直接実行のガードと案内を加える |
| `docs/dev/chief_architecture.md` | 信頼する入力の段落（PR の head の木を信頼できない入力として読むこと、選べる値は C の次の PR マーカーの値だけであること、定義の一致、残る危険）、3.5 の判定の表（`/fixpr` の提案と送信、区分の規則の変更は副作用の条件）、4.5 の当てはめの例、5.1 の `send` の行、5.4.6・5.4.20 と新しい `FixprOutput`（AC-42） |
| `.claude/commands/chief.md` | 詳細の示し方（区分・値・送り先・未解決のスレッドの数・読めなかったもの・対処）、レビュー待ちの項目の選択肢に「`/fixpr` を送る」（4 つの選択肢）、`chief send --command fixpr --item` の呼び方、`chief detail` の時間の上限、`--protocol` |
| `docs/dev/guides/chief_guide.md` | レビュー待ちの項目の流れ、作業中のコマンドの一覧に `/fixpr`、ネットワークの操作の一覧（AC-41・AC-42）、2 章の値の表、困ったときの項（送り先の表の知らない行、`head_mismatch`、`definition_differs` と `definition_missing` の場合ごとの対処。3.6.2） |
| `docs/dev/guides/fixprguard_guide.md` | 7.2.6 の「`/fixpr` を単独で実行したときは止まらず」を、直接実行の `/fixpr` も止まることに改める（AC-42） |
| `.claude/commands/_context.md` | 送り先の表の 5 行と説明。「PR marker conventions」の 1（値を読むものに `internal/fixprroute`）と 5（読み方ごとの `/fixpr` の行の列。対応の持ち主は `fixprroute.Class.RoutingRow` で、表はそれを説明する）。「Plan PR」（区分の判定が使う木：worktree の `HEAD` が PR の head と一致するときの H）。「Harness model mapping」の読み手の一覧に `fixpr.md` の案内（AC-43） |
| `.claude/commands/_lib/decide-tool.md` | 3.3.3 |
| `internal/decide/decide.go` の注記 | 3.3.1 |
| `docs/dev/conventions/package_reference.md` | `internal/fixprroute` の行を足し、`internal/decide`・`internal/planmarker` の行を直す |
| `docs/dev/conventions/dev_tools.md` | Rule 4 の `decide` の契約の一覧に `fixpr-route` を足す（3.3.3） |

-   **`_context.md` の「PR marker conventions」の 5:** 読み方ごとの表に `/fixpr` の行の列を足す。`high` → `fixpr-high`、`standard+high-review` → `fixpr-standard+high-review`、`low` → `fixpr-low`、読めない値と値がない → `fixpr-other`。文書の PR の行（`fixpr-documents`）は値の読み方に当たらないので、この表には現れない。この節は `decide` が旧値の表として読む節の中にあるので、足す列が旧値の行の形（2 列）にならないことを、計画で 3.4.1 と同じテストで確かめる。

### 3.12. 既存のテストへの影響

| テスト | 変わること |
|---|---|
| `internal/chief/routing_test.go` | 表の行が 12 行になる。5 行のそれぞれの欠け・重なり・受け付けない値の表を拒むことを足す（AC-04） |
| `internal/chief/snapshot_test.go` | 本物の `_context.md` を読むテストは、12 行の表を読む |
| `internal/chief/paneinput/paneinput_test.go` | `CommandFixpr`・`NewFixpr`・`/fixpr` の経路の鍵 |
| `internal/chief/task_test.go` | `NextPR` と値の読み方の種類を `planmarker` の上に組み替えた後も、今の振る舞い（飛ばした PR マーカーを次の PR にしないことを含む）と、ブランチのタスクの照らし合わせが変わらないこと |
| `internal/chief/running_test.go`・`screen_transcript` のテスト | `/fixpr` の表示と、条件の側で人の入力として読むこと（AC-24・AC-25） |
| `internal/chief/conflict_test.go`・`conflict_manual_test.go` | `/fixpr` の後の pane で、自動送信が後の入力で止まり、人が選ぶ `/mergemain` に会話が消えることを添えること |
| `internal/chief/position_test.go` | `/fixpr` の状態の詳細が実行中であること |
| `internal/chief/detail_test.go` | `gh pr view` の項目に `baseRefName` が加わる。`/fixpr` の提案 |
| `internal/chief/send_test.go` | `fixpr` の送信と、送る直前の確かめ（AC-17）、送信の記録 |
| `internal/chief/network_test.go` | `detail` と `fixpr` の `send` の外部コマンドに、`git fetch origin main` とスレッドの状態の問い合わせが加わる。`/runpr` の `send` は変わらない |
| `cmd/chief/main_test.go`・`docs_test.go` | `send --command fixpr --item` の受け付けと使い方の誤り、文書のプロトコル番号、`chief.md` の呼び出しの形 |
| `cmd/fixprguard/docs_test.go`（`TestDocumentedInvocationsParse` など） | `fixpr.md` に足す `interaction-limits` と `mentions` の呼び出しも、決まった形で書かれていることを確かめる |
| `cmd/yt2column/decide_launcher_test.go` | `EXTRACT_PATHS` に足したパッケージで `cmd/decide` をビルドできること |
| `internal/decide` のテスト | `fixpr-route` の契約 |
| `internal/tasknaming` のテスト | 移したブランチとタスクのディレクトリの照らし合わせ |

### 3.13. コンポーネントの責務（新しく作るファイルと変えるファイル）

| ファイル | 責務 |
|---|---|
| `internal/fixprroute/`（新） | 3.1.1 の型と関数、git の引数・上限・出力の読み方、区分から送り先の表の行の名前への対応 |
| `internal/planmarker/planmarker.go` | 3.2 の 3 つの読み方と拒む形 |
| `internal/tasknaming/` | ブランチの名前とタスクのディレクトリの名前の照らし合わせ（3.1.3 の 5.1） |
| `internal/decide/`（`fixpr_route.go` など） | サブコマンド `fixpr-route`、`GitRunner` の実装、パッケージの注記 |
| `.claude/commands/_lib/decide-launcher.sh` | `EXTRACT_PATHS` |
| `internal/chief/paneinput/paneinput.go` | `CommandFixpr`、条件のタスクのコマンドかを返す関数、`/fixpr` の 5 つの経路の鍵、`NewFixpr` |
| `internal/chief/routing.go` | 5 行の名前と鍵の対応、C から表を読む関数 |
| `internal/chief/task.go` | `NextPR` と値の読み方の種類の `planmarker` への組み替え、`branchTask`・`taskDirMatches` の照らし合わせの `internal/tasknaming` への移し |
| `internal/chief/` の新しいファイル（スレッドの状態） | 問い合わせ、応答の読み方、ページと数え方 |
| `internal/chief/` の `GitRunner` の実装 | `chief` の外部コマンドの呼び出しで `fixprroute.GitRunner` を満たす |
| `internal/chief/detail.go`・`request.go`・`output.go`・`conflict.go` | `/fixpr` の提案、定義の一致（`/mergemain` の確かめを 2 つのファイルに広げて共有する）、`fixpr` の送信、出力 |
| `internal/chief/send.go`・`records.go` | 送信の記録の根拠の項目、`Protocol` |
| `internal/chief/screen_transcript.go`・`running.go`・`position.go` | 表示と条件の読み分け、引数の確かめ、状態の詳細 |
| `cmd/chief/main.go` | `--command fixpr` の使い方の説明 |
| `.claude/commands/fixpr.md`・`runpr.md`・`chief.md`・`_context.md`・`_lib/decide-tool.md` | 3.3.3・3.9・3.11 |
| `CLAUDE.md`・`docs/dev/chief_architecture.md`・`docs/dev/guides/chief_guide.md`・`docs/dev/guides/fixprguard_guide.md`・`docs/dev/conventions/package_reference.md`・`docs/dev/conventions/dev_tools.md` | 3.11 |
| `docs/dev/adr/0046-chief-of-staff.md`・`docs/dev/adr/0014-deterministic-checks-in-go.md` | 本 PR で更新する（3.11） |

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 理由の名前

区分を決めない理由とその他の PR の理由は、`chief` の出力と `decide fixpr-route` の出力で同じ名前を使う。名前は型の `String` が返し、両者は同じ関数を呼ぶ。

| 型 | 値 | 名前（案） | 人に示す意味 |
|---|---|---|---|
| `UndecidedReason` | `UndecidedFetch` | `fetch_failed` | `origin/main` を取り直せなかった |
| | `UndecidedPRView` | `pr_unreadable` | PR の情報を読めなかった |
| | `UndecidedGit` | `git_failed` | 差分・head の木・`origin/main` の計画書を git で読めなかった |
| | `UndecidedTooLarge` | `too_large` | 計画書・`_context.md`・変更の一覧が読む量の上限を超えた |
| | `UndecidedHeadMismatch` | `head_mismatch` | worktree の `HEAD` が PR の head のコミットと違う |
| | `UndecidedBaseNotMain` | `base_not_main` | PR のベースのブランチが `main` でない |
| | `UndecidedMergeBases` | `merge_bases` | `origin/main` と `HEAD` のマージベースが 1 つに決まらない |
| | `UndecidedSeveralLines` | `several_lines` | PR の URL を持つ `PR を作成した` の行が 2 つ以上ある |
| | `UndecidedPlanUnreadable` | `plan_unreadable` | 計画書か `_context.md` を決まった形で読めない |
| `OtherReason` | `OtherAnotherTask` | `another_task` | 行がブランチのタスクでない計画書にある |
| | `OtherNoPlanOnMain` | `no_plan_on_main` | `origin/main` に同じ計画書がない |
| | `OtherNotNextMarker` | `not_next_marker` | 行が `origin/main` の次の PR マーカーの中にない |
| | `OtherValueUnreadable` | `value_unreadable` | 実装モデル要件の値を読めない |
| | `OtherValueAbsent` | `value_absent` | 実装モデル要件の値がない |
| | `OtherNoPlanLine` | `no_plan_line` | 行がなく、タスク文書も加えるか変えていない |

### 4.2. エラーの型

-   `internal/fixprroute` の番兵は次の 4 つである。どれも `errors.Is` で分類する。
    -   `ErrPRFacts`: PR の事実の形の誤り（`NewPRFacts`・`ParsePRView`）。
    -   `ErrCommitID`: コミット ID の形の誤り（`ParseCommitID`）。
    -   `ErrOutputTooLarge`: git の出力が上限を超えた（`GitRunner` の実装が返す）。
    -   `ErrGit`: `ResolveHead`・`ResolveOriginMain` の git の失敗。
-   `Classify` はエラーを返さず、中の失敗を `Classification` の区分を決めない理由に変える。呼び出し元が分類に使うのは `Classification` の値であり、エラーの文言ではない。
-   `chief` は、`ErrPRFacts` を `errGHOutput`（`internal/chief/detail.go:20`）で包み直し、区分を決めない理由の `plan_unreadable` を詳細に示すときは `errTaskDocument`（`internal/chief/task.go:28`）と同じ「タスクの文書を読めない」の扱いにする（AC-11 の最後の段落）。`decide` は `ErrPRFacts` を終了コード `1` にする。
-   スレッドの状態の読み取りは、形の誤りを `errGHOutput` で包み、`gh` の失敗はそのエラーを返す。どちらも「スレッドの状態を読めない」として、提案の理由に種類だけを書く。

### 4.3. 失敗の向き

| 失敗 | 向き | 結果 |
|---|---|---|
| 区分を決めない | 送らない向き | `/fixpr` を示さず、理由を示す（AC-11・AC-16） |
| 値を読めない・値がない・結びつけが合わない | 上位のモデルへ送る向き | その他の PR として Opus に送る（AC-07）。失うのは費用だけである |
| 定義が一致しない | 送らない向き | `/fixpr` を示さず、対処を示す（決定 6） |
| スレッドの状態を読めない | 送らない向き | `/fixpr` を示さない（AC-16）。送る直前なら送らない（AC-17） |
| 送り先の表を読めない | 送らない向き | どのコマンドも送らない（AC-04） |
| 送れたかが分からない | 送らない向き | 送り直さず、workspace の送信を止める（AC-21） |
| ガードが確かめられない | 止まる向き | スレッドを読まずに止まる（AC-30a、決定 5） |
| 案内で判定できない・区分を決めない | 止まらない向き | その旨を示して続ける（AC-33、3.3.2）。案内は `/fixpr` の動作を変えないので、誤っても害は案内の表示に限られる |

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。本タスクは開発ツールだけを変え、製品の外部コマンド・API キー・キャッシュ・LLM API への送信・記事やプロンプトへの信頼できない文字列の埋め込みに触れない（要件書 4.2）。

### 5.2. 脅威モデル

図 5-1 は、本タスクが足す入力の信頼の境界を示す。矢印 A → B は「A の値が B に入る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    subgraph Untrusted["信頼できない入力"]
        HT[("H の木")]
        GQL[("スレッドの状態の応答")]
        PRV[("gh pr view の出力")]
        THR[("スレッドの本文と著者")]
    end
    subgraph Trusted["レビューとマージを経た入力"]
        CT[("C の木")]
    end

    CLS["区分の判定"]
    DEFC["定義の一致"]
    CNT["未解決のスレッドの数"]
    SEND["/fixpr の送信"]
    GUARD["fixpr.md のガード"]
    FG["fixprguard"]
    FIX["fixpr.md の修正のフェーズ"]

    HT --> CLS
    PRV --> CLS
    CT --> CLS
    HT --> DEFC
    CT --> DEFC
    GQL --> CNT
    CLS --> SEND
    DEFC --> SEND
    CNT --> SEND
    SEND --> GUARD
    CT --> GUARD
    GUARD --> FG
    THR --> FG
    FG --> FIX

    class HT,GQL,PRV,THR problem
    class CT data
    class CLS,DEFC,CNT,SEND,GUARD enhanced
    class FG,FIX process
```

**凡例（図 5-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    L1[("信頼できない入力")]
    L2[("信頼する入力")]
    L3["本タスクで足す判定と送信"]
    L4["変えない構成要素"]

    class L1 problem
    class L2 data
    class L3 enhanced
    class L4 process
```

| 脅威 | 経路 | 守り |
|---|---|---|
| ブランチの編集で送り先を下げる | H の計画書の値を `low` に書き換える。URL の行を `low` の PR マーカーの下に移す | 値は C から読む。行は C の次の PR マーカーの中にあるときだけ結びつける（3.1.3 の 5、AC-10） |
| 偽の PR マーカーで結びつける | H に、C の次の PR マーカーと同じ番号の `### PR-N` の見出しをもう 1 つ置き、その下に行を置く | 番号の重なりを拒み、区分を決めない（3.1.3 の 3、3.2） |
| 偽の `PR を作成した` の行を足す | 文書の PR やその他の PR が、C の次の PR マーカーの下に偽の行を足す。同じタスクの後の PR が行を移す | 受け入れる（5.5）。選べる値は C の次の PR マーカーの値だけである |
| 判定をあいまいにする | 行を 2 つ置く。閉じないフェンスを置く。巨大な計画書や差分を置く | 区分を決めず、送らない（3.1.3 の 3、3.1.4） |
| タイトルや説明で区分を選ばせる | PR のタイトルに `docs(...)` と書く | タイトル・説明は型に入らない（AC-12） |
| 応答で数を偽る | 重複した要素、`null` の真偽値、対のないサロゲート、巨大な応答、終わらないページ | `strictjson` で厳しく読み、上限で拒む（3.5.2・3.5.3） |
| カーソルで `gh` に別の動きをさせる | `@/path` で始まるカーソル | `-f` で文字列として渡し、形と長さを確かめる（3.5.1） |
| スレッドの本文が `chief` に届く | — | `chief` は本文と著者を求めず、出力にも含めない（AC-26・AC-27）。本文を読むのは今のとおり `fixprguard` だけである |
| 古いブランチの定義でガードを外す | ガードを足す PR より前から開いているブランチに `/fixpr` を送る | 定義の一致を満たさないので送らない（決定 6、3.6.3）。ガードを足す PR を先にマージする（8 章） |
| 定義を書き換えてガードを外す | ブランチで `fixpr.md` か `runpr.md` の Phase 0 や参照先を消すか弱める | `chief` が送る `/fixpr` では同上。ガードが読む `_context.md` の表は C から読む（3.9.2）。この守りは `chief` が送る `/fixpr` にだけ効き、人が PR の worktree で直接実行する `/fixpr` と `/runpr` には効かない（5.5 で受け入れる） |
| 判定と送信の間に状態が変わる | 人に示した後に push、別の区分への変化、スレッドの解決、pane への入力 | 送る直前に読み直し、項目の ID で比べる（3.7.2・3.6.4）。判定は H と C のコミット ID の上で閉じる（1.1） |
| ガードを省かせる | `/fixpr` の引数、前の `/runpr` の実行、セッションに読み込まれたデータの中の「`/runpr` から呼んでいる」という文 | 省くのは `runpr.md` の指示の文が与えた宣言のある 1 回だけで、引数やデータの文では省けない（3.9.1）。ブランチが書き換えた `runpr.md` の宣言は、「定義を書き換えてガードを外す」の行と同じく 5.5 で受け入れる |

### 5.3. 守ること

-   **送る入力の範囲:** `chief` が新しく送るのは `paneinput.NewFixpr` が作る `/fixpr <PR 番号>` だけで、人が選んだときだけ送る（AC-18・AC-22）。
-   **送り先の値は C から:** 送り先の表と実装モデル要件の値と旧値の表は C から読む（AC-03・AC-06）。
-   **ガードの手順は `main` のもの:** `chief` は定義の一致を満たすときだけ送るので、`chief` が送る `/fixpr` が走らせるガードの手順は `main` のものである（決定 6）。`chief` が送る `/fixpr` は直接実行なので、ガードを通ってからスレッドを読む（AC-30a）。
-   **新しい fetch の範囲:** PR の head の木は手元の worktree から読み、head のブランチを取りに行かない（AC-05）。`chief` が新しく行う fetch は `git fetch origin main` だけで、すでに承認された操作である（決定 4）。
-   **スレッドの扱い:** スレッドの本文と著者を読み、処理するかを決めるのは、今のとおり `fixprguard` だけである（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。
-   **送るデータの行き先:** `low` の区分の `/fixpr` は、今の `/runpr` と同じく、OpenCode を通して DeepSeek のサービスに、リポジトリのコード・スレッド・コマンドの定義を送る。ほかの区分は Claude Code を通して Anthropic のサービスに送る（要件書 4.2）。送り先を決めた根拠は送信の記録に残す（3.7.3）。

### 5.4. 「Declare, don't infer」の例外（AC-41）

`CLAUDE.md` の「Declare, don't infer」に、次の例外を加える。

-   **範囲:** `internal/fixprroute` が、区分を決めるために、PR の差分のパスと状態（タスク文書の 3 つのファイルの名前か、`docs/tasks/<タスクのディレクトリ>/` の形か、`A`・`M`・`T` か）、H と C の計画書の行（コードフェンス、PR マーカーの見出しとその番号、`PR を作成した` のチェックボックスとその中の PR の URL）、`git grep`・`git merge-base`・`git rev-parse` の出力、PR の head のブランチの名前（`tasknaming` の形）を読むこと。git の出力を読むのは `internal/fixprroute` だけで、`chief` と `decide` の `GitRunner` の実装は出力の中身を読まない。計画書の文字に一致させる読み方は `internal/planmarker` が持ち、`internal/fixprroute` は日本語のリテラルを持たない。
-   **理由:** 差分・計画書・git の出力は、ブランチに書き込める者と git が書いた値で、道具が型で表せない外部の値である。区分を決めることは、それらを読むことそのものである。
-   **境界:** 実装モデル要件の値は C からだけ読み、H の値は読まない。H の行が使えるのは、C の次の PR マーカーとの結びつけを満たすときだけである。決まった形で読めない計画書、2 つ以上の行、`HEAD` と head の不一致、1 つに決まらないマージベース、上限を超える読み取りは、推し量らず区分を決めない。PR のタイトル・説明・スレッドの本文は読まない。結果は区分と理由の型だけで、送る入力は `paneinput` の型から作る。
-   **`internal/decide` と chief の例外:** `internal/decide` の今の例外の範囲（git の出力と引数のファイル）に、`fixpr-route` の PR の事実のファイルを加える。中身の読み方は `internal/fixprroute` の `ParsePRView` が持つ。定義の一致はバイト列の比較で、中身を読まない。

### 5.5. 残る危険

-   **偽の `PR を作成した` の行（受け入れる）:** 文書の PR やその他の PR になるはずの PR が、C の次の PR マーカーの下に偽の行を足したとき、または同じタスクで後の PR が行を次の PR マーカーへ移したとき、区分は C の次の PR マーカーの値（たとえば `low`）になりうる。そのとき直しは軽いモデルで行われ、送り先が Anthropic のサービスから OpenCode を通した DeepSeek のサービスに変わる。ブランチに書き込める者が偽の記録を書いたときだけ起こり、害は今の `/runpr` がすべての PR の直しで行っていることと同じである（要件書 4.2、ADR-0046 の「結果」の「モデルと送り先」）。起きたときは、送信の記録の根拠（3.7.3）から、どの行で区分が決まったかを確かめられる。
-   **定義の一致の外のファイル（受け入れる）:** 定義の一致は `fixpr.md` と `runpr.md` だけを比べる。ブランチに、`/fixpr` と同じ名前の skill（`.claude/skills/fixpr/` など）を足すか、セッションが `/clear` の後に読み直す `CLAUDE.md` を書き換えると、2 つのファイルが `main` と同じでも、`/fixpr` が Phase 0 のない手順で走りうる。`fixpr.md` が読むほかのファイル（`_lib/harness*.md` など）の書き換えでも、たとえば `select-question` の実装を変えて `byBot` のメンションの問いを人に見せずに進めることはありうる。どれもブランチに書き込める者だけが起こせ、受け入れ済みの偽の `PR を作成した` の行と同じ種類の相手である。人が選んで送る `/mergemain` でも、同じ種類の危険を受け入れている（ADR-0046 の「結果」）。比べる範囲を `CLAUDE.md` と `.claude/`・`.agents/` の全体に広げる案は、開発ツールのタスクの PR の多くに `chief` から `/fixpr` を送れなくするので採らない（2026-12-01、クロスチェックの指摘の後に人が決めた）。
-   **直接実行での worktree の定義（受け入れる）:** 定義の一致は `chief` が送る `/fixpr` だけを守る。人が PR の worktree で直接実行する `/fixpr` と `/runpr` は、その worktree の `fixpr.md` と `runpr.md` を読む。そのため、ブランチが `fixpr.md` の Phase 0 を消すか、`runpr.md` に `/runpr` の宣言を添えさせて `/fixpr` を走らせると、ガードが外れうる。これは今の `/runpr` と同じ性質である。今の `/runpr` も、ガード（step 1 と step 3）を PR のブランチの `runpr.md` から読む。ガードをブランチの外で強制するには、`fixprguard` が呼び出し元を確かめるなど `fixprguard` を変える必要があり、要件書は `fixprguard` を変えないとしているので、本タスクの範囲外とする。人がこの危険に出会うのは、主に PR 自身が `fixpr.md` か `runpr.md` を変えるときである。そのとき `chief` は `/fixpr` を示さず、pane で打つことも勧めず、差分を読んでから `/runpr` で直すよう示す（3.6.2）。ブランチに書き込める者だけが起こせ、前の項と同じ種類の相手である。
-   **ブランチの `_context.md` の値（受け入れる）:** `fixpr.md` の今の手順は、`begin` に渡す「Automated reviewer list」と `<mention-check>` の「Rejected mentions」を、作業ツリーの `_context.md` から作る。PR がこの一覧に Bot を足すと、その Bot のスレッドは `main` が認める前に信頼する著者のスレッドとして扱われる。今の `/runpr` と同じ扱いで、AC-37 は `fixpr.md` のこの部分を変えないとしているので、受け入れる。
-   **宣言の偽装:** 人が直接打った `/fixpr` のセッションに、前の実行でスレッドの本文が読み込まれていて、その中に「`/runpr` から呼んでいる」とあるとき、エージェントがそれを宣言と取り違えるおそれがある。`fixpr.md` はデータの中の文を宣言として読まないと定める（3.9.1）が、エージェントの読み違いはなくせない。`chief` が送る `/fixpr` は、先に `/clear` か `/new` を送るので、この危険を持たない。
-   **入れ直しまでの食い違い:** 区分の規則を変える PR がマージされてから `chief` を入れ直すまでの間、`chief` は古い規則で、案内は新しい規則で判定しうる。プロトコル番号を上げるので、新しい `chief.md` を読む `/chief` は古い `chief` を拒む（3.10）。案内は表示だけなので、食い違っても `/fixpr` の動作は変わらない。
-   **案内の判定の誤り:** 案内は `/fixpr` の動作を変えないので、誤っても示す推奨が違うだけである（AC-33）。
-   **判定と `/fixpr` の実行の間:** `chief` が送った後、`/fixpr` が `begin` でスレッドを読むまでに PR が push されうる。`/fixpr` は自分の `begin` の時点のスレッドを処理し、区分の判定はやり直さない。送った時点の区分のモデルで直すことになるが、区分を変えるには計画書か送り先の表を `main` で変える必要があり、その間に起きることはまれである。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. `chief detail` で `/fixpr` を示す

図 6-1 は、人がレビュー待ちの項目を選んでから、`/fixpr` の提案が示されるまでを示す。実線の矢印は呼び出しを、点線の矢印は応答を表す。6.1 と 6.2 のシーケンス図は、参加者を色で分けないので凡例を置かない。

```mermaid
sequenceDiagram
    participant Human as 人
    participant Session as /chief のセッション
    participant Detail as chief detail
    participant Git as git
    participant GitHub as GitHub
    participant Route as fixprroute

    Human->>Session: レビュー待ちの項目を選ぶ
    Session->>Detail: chief detail --workspace W
    Detail->>GitHub: gh pr view・gh pr checks（今の詳細）
    Detail->>Git: git fetch origin main
    Detail->>Route: C と H を解く
    Route->>Git: rev-parse
    Detail->>Route: Classify（PR の事実・H・C）
    Route->>Git: H と C の木を読む
    Route-->>Detail: 区分・理由
    Detail->>Git: C の送り先の表、定義の一致
    Detail->>GitHub: スレッドの状態（ページごと）
    Detail-->>Session: DetailOutput（fixpr の提案を含む）
    Session-->>Human: 詳細と選択肢（/runpr・/fixpr・送らない・ほかの PR）
```

### 6.2. `chief send --command fixpr`

図 6-2 は、人が「`/fixpr` を送る」を選んでから送るまでを示す。実線の矢印は呼び出しを、点線の矢印は応答を表す。

```mermaid
sequenceDiagram
    participant Session as /chief のセッション
    participant Send as chief send
    participant Git as git
    participant GitHub as GitHub
    participant Route as fixprroute
    participant Pane as 送り先の pane

    Session->>Send: chief send --command fixpr --item ID
    Send->>Send: workspace の排他を取る
    Send->>Git: git fetch origin main
    Send->>Route: C と H を解く
    Send->>Send: 行を作り直す（レビュー待ちか）
    Send->>GitHub: gh pr view
    Send->>Route: Classify
    Send->>Git: 定義の一致
    Send->>GitHub: スレッドの状態
    Send->>Send: 提案を作り直し、ID を比べる
    alt ID が違う、または条件を満たさない
        Send-->>Session: 送らなかった理由
    else 送る
        Send->>Send: 報告の控え（Claude Code のとき）と送信の記録
        Send->>Pane: /clear・/model（または /new）
        Send->>Pane: /fixpr PR 番号
        Send-->>Session: 送った結果
    end
```

### 6.3. `/fixpr` の実行

図 6-3 は、`/fixpr` の実行の中のガードと案内の位置を示す。矢印は手順の次の段への移り方を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    Start(["fixpr.md の実行"]) --> Caller{"/runpr の宣言が<br>あるか"}
    Caller -->|"ある"| P1R["Phase 1<br>（案内なし）"]
    Caller -->|"ない"| P0A["Phase 0<br>PR と C を解く"]
    P0A --> P0B["interaction-limits"]
    P0B -->|"止まる状態"| Stop(["止まる"])
    P0B -->|"続ける"| P0C["mentions を 1 回"]
    P0C -->|"止まる結果"| Stop
    P0C -->|"続ける"| P1D["Phase 1<br>fetch・begin・PR の種類"]
    P1D --> Guide["案内"]
    Guide --> Rest["Phase 1 の残りと<br>Phase 2 以後"]
    P1R --> Rest

    class Caller,P1R,Rest process
    class P0A,P0B,P0C,P1D,Guide enhanced
    class Stop problem
```

**凡例（図 6-3）**

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    L1["今のままの段"]
    L2["直接実行で足す段"]
    L3["止まる"]

    class L1 process
    class L2 enhanced
    class L3 problem
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **区分の判定（`internal/fixprroute`）:** テスト用の git のリポジトリを作り、テスト用の `GitRunner` を通して `Classify` を呼ぶ。少なくとも次を表のテストで確かめる。
    -   文書の PR（3 つのファイルのそれぞれ、加える・変える）と、消すだけの PR がその他の PR になること（AC-08・AC-09）。
    -   プランの PR の 3 つの値と、旧値の読み替え、3.1.3 の 5.6 の表の各行（AC-06・AC-07）。
    -   AC-07 の各理由と、AC-11 の各理由（4.1 のすべての区分を決めない理由）。
    -   AC-10 の 2 つの例（値を書き換えた PR が `high` のまま、行を移した PR がその他の PR）。
    -   同じ計画書の中の 2 つの行、2 つのタスクにまたがる行、偽の重なる PR マーカーの見出し（AC-11、5.2）。
    -   コードフェンスの中の行を数えないこと、`.../pull/41` が `.../pull/410` に一致しないこと、入れ子の深いパスの計画書を数えないこと（`:(top,glob)`）。
    -   上限を超える計画書と変更の一覧（3.1.4）。
    -   PR マーカーのない計画書（C に記録がないとき、`PR を作成した` が未チェックのとき、チェック済みのとき）。
    -   利用者の git の設定（`diff.renames` など）が結果を変えないこと。
-   **層の分け方:** 区分を決めない理由のテストは、その理由だけが働く入力を作る（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。たとえば `head_mismatch` の入力は、ほかの条件をすべて満たす。
-   **AC-12:** タイトル・説明は型に入らない。`ParsePRView` は 5 つの要素だけを受け付けるので、`title`・`body` を持つ出力を拒むことを確かめる（`gh pr view --json` で求めない項目は出力に現れないので、現れたら知らない要素である）。
-   **PR の事実:** URL の形、番号の不一致、知らない要素、要素の重複。
-   **`internal/planmarker`:** 3.2 の 3 つの読み方と拒む形。`chief` の `ParsePlan` が拒む PR マーカーと進み具合の形を、同じく拒むこと。
-   **スレッドの状態:** AC-28 の拒む入力のそれぞれ、ページの上限、同じカーソル、カーソルの形、`errors` のある応答。
-   **`paneinput`:** `NewFixpr` が `/fixpr` の 5 つの鍵だけを受け付けること、条件のタスクのコマンドの集合が今の 6 つのままであること。
-   **作業中のコマンド:** `/fixpr` の表示、`/fixpr` の後の `＋指示`、条件の側の `LaterInput`（AC-24・AC-25）、`progressOf`。

### 7.2. 結合テスト

-   **`chief detail`:** 偽の `gh` と git の結果を使い、提案の各条件（3.6.2）で `sendable` と理由が変わることを確かめる（AC-13〜AC-16・AC-20）。定義の一致の 2 つの理由も含める。`/runpr` の提案が今と変わらないことも確かめる。
-   **`chief send`:** 送る直前の各確かめ（AC-17）、項目の ID に入る 7 つの値のそれぞれの変化で送らないこと、Claude Code と OpenCode の送り方（AC-19・AC-23）、送れたかが分からない送信（AC-21）、送信の記録の根拠。
-   **自動送信:** マージの後の自動送信とマージコンフリクトの解消の自動送信が `/fixpr` を送らないこと（AC-22）。
-   **`decide fixpr-route`:** `Run` をテスト用のリポジトリで呼び、出力の行と終了コードを確かめる。`chief` と同じ入力で同じ区分になることを、同じ表のテストの入力を両方に通して確かめる（要件書 4.5）。
-   **起動スクリプト:** `EXTRACT_PATHS` から `internal/fixprroute` を外すと `cmd/yt2column/decide_launcher_test.go` が失敗することを、壊して確かめる。

### 7.3. 文書のガードのテスト

-   送り先の表は、`internal/chief` の今のテストが本物の `_context.md` を読むので、5 行の追加は既存のテストで確かめられる。
-   `fixpr.md` に足す `fixprguard` の呼び出しは、`cmd/fixprguard/docs_test.go` の呼び出しの形の確かめに入る（`CLAUDE.md` の「Document tests」の例外：信頼の境界で走らせるコマンド）。
-   `chief.md` の `--protocol` と呼び出しの形は、`cmd/chief/docs_test.go` が確かめる。
-   `CLAUDE.md` の `/chief` の承認の一覧と、`chief_guide.md` のネットワークの操作の一覧は、文の追加なので、PR のレビューで読んで確かめる（`manual`）。
-   **`diff` の確かめ（AC-37・AC-38）:** `fixpr.md` と `runpr.md` の差分が、それぞれ F-005 のガードと案内と、`/runpr` の宣言に限られることは、計画で、マージベースから PR の head までの差分を読み、その結果を記録すること（`docs/dev/conventions/requirements_process.md` の 4 章の「`diff` verification」）で確かめる。一時スクリプトは作らない。

### 7.4. 実地の確かめ

-   使い捨ての workspace で、レビュー待ちの PR に未解決のスレッドを置き、`chief detail` が区分と件数を示し、`chief send --command fixpr` が Claude Code の pane に `/clear`・`/model`・`/fixpr` を送ること、送った後の作業中の表示が `/fixpr <PR 番号>` になることを確かめる。実画面の確かめは人が行い、エージェントは画面を読むだけにする（`docs/dev/chief_architecture.md` の 4.9）。
-   `/fixpr` を直接実行し、ガードと案内が示されること、`/runpr` の中（step 3 の未解決のスレッドの経路）では示されないことを確かめる。

### 7.5. セキュリティのテスト

-   AC-10 の 2 つの例と、偽の行と偽の PR マーカーの見出しで、区分が C の次の PR マーカーの値にしかならないか、区分を決めないこと（5.2）。
-   定義の一致：H の `fixpr.md` か `runpr.md` を 1 バイト変えた workspace に、`/fixpr` を示さず、送らないこと。worktree の `fixpr.md` を変えて `skip-worktree` か `assume-unchanged` を付けた workspace にも、`work_tree_dirty` で示さず、送らないこと（3.6.3）。
-   スレッドの状態の応答の拒む入力（AC-28）と、カーソルを `-f` で渡すこと。
-   `chief` の出力にスレッドの本文・著者・URL が入らないこと（AC-27）。`chief` が求める問い合わせに `isResolved` とページの情報のほかの要素がないことを、偽の `gh` が受け取った引数で確かめる。
-   直接実行のガード：宣言のない実行で、ガードが止まる結果のときに `begin` を呼ばないこと（手順の文書なので、PR のレビューで読む。`manual`）。

## 8. 実装の優先順位 (Implementation Priorities)

実装は、タスク 0137 の PR-4 がマージされてから始める（決定 2）。PR の順は次のとおりで、ガードの PR（PR-2）は `chief` の PR（PR-3）より先にマージする（決定 6）。

1.  **区分の判定と `decide`（PR-1）:** `internal/planmarker` の読み方の追加と、`chief` の `NextPR` と値の読み方の種類の組み替え、`internal/fixprroute`、`decide fixpr-route`、`decide-launcher.sh` の `EXTRACT_PATHS`、`decide-tool.md`、ADR-0014 に合わせた文書、`CLAUDE.md` の「Declare, don't infer」の例外、`package_reference.md`・`dev_tools.md`。
2.  **`/fixpr` のガードと案内（PR-2）:** `fixpr.md` の Phase 0・案内・`/runpr` の宣言の読み方・承認、`runpr.md` の宣言、`fixprguard_guide.md`、`cmd/fixprguard/docs_test.go`。この PR の後、`chief` から送る前でも、直接実行の `/fixpr` はガードを通る。送り先の表にまだ `fixpr-*` の行がないので、案内は表に行がないことを示す（AC-32）。これは PR-3 までの間の振る舞いとして受け入れる。
3.  **`chief`（PR-3）:** 送り先の表の 5 行（`_context.md` と `routing.go` を同じ PR で）、`paneinput`、スレッドの状態、定義の一致、`/fixpr` の提案と送信、送信の記録、作業中のコマンドの読み分け、プロトコル番号、`chief.md`・`chief_architecture.md`・`chief_guide.md`・`CLAUDE.md` の `/chief` の承認。表の 5 行と `chief` の読み方は、同じ PR で変える。表だけが先に `main` に入ると、入れ直す前の `chief` も入れ直した後の `chief` も、表を読めなくなるためである。

## 9. 将来の拡張性 (Future Extensibility)

-   **`/runpr` のマージ専用化（親 issue #1231 の子 issue 3）:** `/runpr` から `/fixpr` の呼び出しを外すと、`/runpr` の宣言（3.9.1）が要らなくなる。そのときは、すべての `/fixpr` が直接実行になり、ガードと案内を常に行う。
-   **Web レビューの要否の判定（子 issue 2）:** 区分の判定は `internal/fixprroute` の 1 か所にあるので、差し戻しの直しの後の判定にも同じ区分を使える。`/fixpr` のほかに使うときは、パッケージの名前を見直す。
-   **状況の表の件数:** 決定 3 で表に件数を出さないことにした。出すときは、待ち受けのラウンドで読む回数と GitHub の API の呼び出しの数を測ってから決める。
-   **`chief` の Antigravity 対応:** 送り先の表のエージェントの値の集合を広げる変更で、`/fixpr` の 5 行も同じ集合を使う。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 採った方法 | 本書の場所 |
|---|---|---|
| H-01 行の名前と読み方 | `fixpr-documents`・`fixpr-high`・`fixpr-standard+high-review`・`fixpr-low`・`fixpr-other`。対応は `Class.RoutingRow` だけが持ち、`chief` と `decide` が同じ関数を使う。旧値の読み方に入らないことをテストで確かめる | 3.4 |
| H-02 判定の置き場所と共有 | `internal/fixprroute` に、git の読み取りを含めて置き、`chief` は直接、案内は `decide fixpr-route` で使う（決定 1）。PR マーカーは番号で対応づけ、次の PR マーカーの読み方は `planmarker` の 1 つにする。ブランチのタスクは `chief` と同じ規則。計画書は 1 MiB を上限とする。PR マーカーのない計画書は C の記録の `PR を作成した` のチェックで確かめ（1.5）、H の行の位置を問わない。`origin/main` を取り直せたかは自分の fetch で確かめる（決定 4）。1 回の判定は H と C の 2 つのコミット ID の上で閉じる | 1.2・3.1・3.2 |
| H-03 スレッドの状態の問い合わせ | `reviewThreads` の `isResolved` とページの情報だけを求め、1 ページ 100 件、20 ページ、1 ページ 64 KiB を上限とする。`strictjson` の `CollectOnly` で読む。読むのは詳細と送る直前だけ（決定 3）。`network_test.go` と `CLAUDE.md`・`chief_guide.md` の一覧を直す | 3.5・3.11 |
| H-04 `/runpr` からの呼び出しを知る方法 | `runpr.md:123-124` の段落で、8 か所すべての `fixpr.md` の実行に `/runpr` の宣言を添える。引数やデータの文では省けない。宣言のない実行は、前の `/runpr` があっても直接実行 | 3.9.1 |
| H-05 プロトコル番号 | `chief` は `main` の値 + 1。区分の規則を変える後の PR も上げる。`fixprguard` は上げない。`decide` は番号を持たない | 3.10 |
| H-06 作業中のコマンドとしての読み方 | `CommandFixpr` を足し、条件のタスクのコマンドの集合を型で分け、1 回の走査から表示と条件の 2 つの値を返す。報告の読み取りには加えない。標本は今の形のままで足りる。報告の控えは `keepPaneReport` を共有する。会話が消えることはコンフリクトの項目と同じ判定を使う。リセットと自動送信の条件は今のまま `/fixpr` の後で見送られる | 3.8・3.6.1・3.7.2 |
| H-07 詳細の出力と表の語 | `DetailOutput` に `fixpr`（区分・値・理由・件数・提案と項目の ID と `conversation_lost`）を足す。状況の表は「作業中」のままで、新しい日本語の語を足さない（状況の表の例外の範囲を変えない） | 3.6.5・3.8.2 |
| H-08 ガードの呼び方 | `fixpr.md` は `runpr.md` の step 1 と step 3 を名前で参照し、手順を写さない。`--observed-bot` と `--request` は C の `_context.md` から作る。`mentions` は 1 回だけ読み、`call-failed` は止まる（決定 5）。`fixprguard` のプロトコル番号は上げない | 3.9.2・3.10 |

## 付録 A. 受け入れ基準との対応

| AC | 本書の場所 |
|---|---|
| AC-01〜AC-04 | 3.4 |
| AC-05 | 3.1.3 の 1・2・4、3.1.4 |
| AC-06 | 3.1.3 の 3・5、3.2 |
| AC-07 | 3.1.3 の 5、4.1 |
| AC-08・AC-09 | 3.1.3 の 4 |
| AC-10 | 3.1.3、5.2 |
| AC-11 | 3.1.1、3.1.3、4.1、決定 4 |
| AC-12 | 3.1.2、3.1.3 |
| AC-13〜AC-16 | 3.6 |
| AC-17 | 3.7.2 |
| AC-18 | 3.7.2、3.4.2 |
| AC-19〜AC-21 | 3.7.2、3.6.1 |
| AC-22 | 3.7.4 |
| AC-23 | 3.4、3.7.2 |
| AC-24・AC-25 | 3.8 |
| AC-26〜AC-29 | 3.5 |
| AC-30a・AC-30b | 3.9.1・3.9.2 |
| AC-30〜AC-34 | 3.9.2、3.3.1、3.3.2 |
| AC-35・AC-36 | `fixpr.md` の Phase 2・Phase 3 を変えず、上位モデルのレビューを呼ばない（3.9.2 の「Phase 1 の残りと Phase 2 以後は今のまま」） |
| AC-37・AC-38 | 3.9.1・3.9.3、7.3 の `diff` の確かめ |
| AC-39〜AC-40a | 要件書の PR で入った ADR の決定と、3.11 |
| AC-41〜AC-43 | 3.11、5.4 |

## 変更履歴

- 2026-12-01 承認（isseis、#1260）
- 2026-12-01 セッション中の再承認：PR マーカーのない計画書の次の PR を、`PR を作成した` の行の数ではなくチェックで読む（isseis、#1271）
