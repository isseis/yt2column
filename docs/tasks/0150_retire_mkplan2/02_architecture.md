# アーキテクチャ設計書：/mkplan2 を廃止し、PR の境界の設計手順を共有手順に移す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-03 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書の行番号は、すべて `origin/main` の `5cc2eb1c17f2` 時点のものである。実装のときは、`origin/main` が進んでいれば行番号を確かめ直す。

### 1.1. 設計原則

- **手順の正本は 1 か所:** PR の境界を設計する手順、値の定義、挿入する形、境界のレビューのチェックリストは、新しい共有手順 `.claude/commands/_lib/pr-boundaries.md` だけに置く。`mkplan.md`・`_lib/simple-process.md`・`_context.md`・規約・ガイドは、この共有手順を節の見出しで参照し、規則を写さない（`01_requirements.md` の AC-02、[ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) の決定 2）。例外が 1 つ残る。`mkplan.md` の step 8 のチェックリストの、フェーズが 1 つの計画書の項目（`.claude/commands/mkplan.md:185`）は、`PR 構成` の節の形と値の集合を今も書き出している。AC-03 がこの項目に参照の書き換えしか認めないので、この重なりは残す。
- **移すのであって、変えない:** 移す文の内容は変えない。違いは、手順の番号、ファイルの名前、「this command」のようにコマンドとしての自分を指す語の書き換えに限る（AC-01、AC-11）。移し替えの誤りと仕様の変更を区別するためである。
- **呼び出し元ごとに使う部分を分ける:** 呼び出し元は、使う部分がそれぞれ違う。`/mkplan` は設計・挿入とレビューを使い、簡易な進め方の `/mkreq` は、設計・挿入だけを走らせ、チェックリストを 3 文書のレビューに渡す。承認済みの計画書に境界を入れる経路は、全体を使う。そのため、共有手順は「設計と挿入」「フェーズが 1 つの計画書」「境界のレビュー」「承認済みの計画書に境界を入れる」の 4 つの `##` 節に分け、呼び出し元は節の見出しで指す（要件定義書から引き継いだ論点を記す同じタスクの `design_handoff.md` の H-01）。
- **新しい仕組みを作らない:** 承認済みの計画書に境界を入れる経路は、PR を開くときに、既存の `/runpr` の作成の経路をそのまま使う。`/runpr`・`decide` ツール・`chief` のコードと振る舞いは変えない（`01_requirements.md` の「要件定義の際に決めたこと（2026-12-02）」の 6・7 つ目）。

### 1.2. 設計の際に決めたこと（2026-12-03）

- **共有手順のファイル名と、フェーズが 1 つのときの書き方の置き場所（H-01、AC-03）:** 共有手順のファイル名は `.claude/commands/_lib/pr-boundaries.md` とする。フェーズが 1 つのときの `PR 構成` の節の書き方（`mkplan.md` の step 8.5 のうち、節を置く場所、3 行の形と順序、値の決め方、すでに節があるときに直すこと）も、この共有手順の「Writing the PR structure of a single-phase plan」節に移す。`mkplan.md` の step 8.5 には、step 8 のチェックリストのフェーズが 1 つのときの項目で書いた節を自分で確かめる文だけを残す。この文は `/mkplan` に固有の手順だからである（3.4 節）。
  - 理由: PR マーカー、`3.2 PR 構成` の表、§6 の一覧、フェーズが 1 つのときの `PR 構成` の節という、境界の形を書く手順が 1 つの文書にそろう（`mkplan.md` の step 8 のチェックリストに残る重なりは 1.1 節のとおり）。値の定義（移す前の `mkplan2.md` の step 4）と、それを使うフェーズが 1 つのときの書き方が同じ文書に並ぶ。`cmd/chief/docs_test.go` も、2 つの形を同じ文書から読める。
  - 採らなかった案: フェーズが 1 つのときの書き方を `mkplan.md` の step 8.5 に残す案。差分は小さく、`docs_test.go` の `singleForm` も変えずに済むが、境界の形が 2 つの文書に分かれたままになる。
  - 人の答え: 推奨のとおり、`pr-boundaries.md` に集める。
  - ADR の判断: ADR はない。ファイル名と節の分け方はこのタスクの中で閉じるためである。ADR-0059 の決定 2 は、手順を共有手順に置くことだけを定めている。
- **承認済みの計画書に境界を入れる節でのブランチの用意（H-03、AC-11）:** 節は、ブランチを自分で用意する。規則は 3 つあり、`_lib/task-pr-handoff.md` の Part A steps 3・4 と同じく、今のブランチだけを見て決める（3.3.1 項の手順 2）。
  - 今のブランチが `_context.md` の「Feature branch name」の規約に従うこのタスクのブランチで、自分のコミットがなければ、それを使う。`/runplan` が step 2.5 で止まる前に Part A で作ったブランチが、ふつうはこれに当たる。そのブランチは issue に紐づいていることもある。
  - 今のブランチが規約どおりのこのタスクのブランチで、`origin/main` より先のコミットがあれば、止まる。境界を入れる途中の作業がある。
  - それ以外は、新しいブランチを `origin/main` から `git switch -c` で作る。`NN` は Part A step 4 と同じく、ローカルのブランチ、`origin` のブランチ、全 PR の head（`gh pr list --state all --limit 1000 --json headRefName`）でこのタスクのブランチが使った番号より 1 つ上にする。`origin` のブランチは `git ls-remote --heads origin` で読む。`git fetch origin main` はほかのブランチの参照を新しくしないので、手元の参照では、ほかのセッションが作った空のブランチを見落とすからである。そのうえで、選んだ名前を head とする PR がないこと（`gh pr list --head <branch> --state all --json number` が `[]` を出すこと）を確かめ、あれば `NN` を 1 つ上げて確かめ直す。全 PR の一覧は新しい順に 1000 件で切れるので、古いタスクのマージされた PR の head を見落とし、その名前を選ぶことがあるからである。境界を入れる計画書は古いタスクのものなので、この見落としに当たりやすい。選んだ名前に古い PR があると、引数なしの `/runpr` はその PR を `MERGED` と読んで止まる（`.claude/commands/runpr.md:137-149`）。新しいブランチは issue に紐づけない（`gh issue develop` を使わない）。

  ネットワークの操作（`git fetch origin main`、`git ls-remote --heads origin`、`gh api user`、`gh pr list`）は、`CLAUDE.md` の「Tool Execution Safety」のとおり、先に利用者に尋ねる。
  - 理由: 規約どおりの名前で番号を選べば、タスクのブランチの番号の重複を避けられ、ほかのセッションのブランチに push することもない。人に任せると、名前が規約から外れたときにこれが崩れる。PR の説明の `Refs #<issue>` は、ブランチの名前によらず、計画書を変えるので入る（`.claude/commands/runpr.md:205-208`）。今のブランチを使うのは、`/runplan` が残した空のブランチを放っておかないためである。途中の作業があれば止まるのは、`/mkplan2` が Part A step 3 で止まっていた場合と同じ守りを保つためで、見る範囲も Part A と同じ今のブランチに限る。新しいブランチを issue に紐づけないのは、`gh issue develop` が `origin` にブランチを作るネットワークの書き込みで、承認の範囲を広げることになるからである。そのため、新しいブランチの PR は issue の Development 欄に出ず、`runpr.md` の「Every task PR is linked to its issue through its branch」（`:1613-1614`）は、このブランチには当たらない。AC-07 が `runpr.md` の差分を `mkplan2` を除くことに限るので、この文は変えず、受け入れる。
  - 採らなかった案: 節はブランチを作らず、`main` でも detached `HEAD` でもないことだけを求める案。
  - 人の答え: 推奨のとおり、節がブランチを用意する。今のブランチを使う規則、途中の作業があれば止まる規則、`origin` のブランチを `git ls-remote` で読むことは、設計のレビューの指摘を受けて足した。どちらも、人が選んだ「節がブランチを用意する」の範囲の中の細部である。
  - ADR の判断: ADR はない。ADR-0059 の決定 3（「PR は `/runpr` の作成の経路で開く」）の範囲の中の手順の細部である。
- **承認済みの計画書に境界を入れる節を走らせるモデル（AC-11）:** 節は、`_context.md` の「Command routing」の `task-documents` の行のエージェントとモデル（`/mkplan` と同じ）のセッションで走らせる、と書く。`/runplan` の止まるときの報告も、そう案内する。
  - 理由: 節が決める `実装モデル要件` は、後の実装の PR で上位モデルのレビューが走るかと、`chief` が送る先を決める。境界を入れる前の計画書には値がないので、`/runplan` が止まったセッションは、軽いモデルのこともある。そのまま節を走らせると、危険な PR に `low` が付き、上位モデルのレビューが外れるおそれがある。
  - 採らなかった案: 節が上位の役割のモデルを自分で確かめ、違えば止まる案。モデルを自分で確かめられないハーネス（Antigravity、OpenCode）では、節がまったく走らなくなる。今は境界のない承認済みの計画書が 0 件で、この節を使う見込みが低いので、案内で足りる。
  - 人の答え: 設計のレビューの指摘を受けて足した（人には尋ねていない）。
  - ADR の判断: ADR はない。ADR-0059 の決定 3 の範囲の中の手順の細部である。
- **承認済みの計画書に境界を入れる節で `make doc-guard` を走らせること（AC-11）:** 節は、引き渡しの前に `make doc-guard` を走らせる（3.3.1 項の手順 10）。
  - 理由: `/mkplan2` は push の前に Part B の CHECKS としてこれを走らせていた。`/runpr` の作成の経路は、直しのあとにしかビルドの確かめを走らせない（`.claude/commands/_lib/local-cli-review.md` step 5）。要件は Part B を移さないと決めたが、この確かめを落とすと、守りが今より弱くなる。
  - 採らなかった案: 走らせない案。文書の守りの失敗が、PR の CI で初めて見つかる。
  - 人の答え: 設計のレビューの指摘を受けて足した（人には尋ねていない）。
  - ADR の判断: ADR はない。ADR-0059 の決定 3 の範囲の中の手順の細部である。
- **実装の PR の分け方と順序（H-04、AC-18〜AC-21）:** 共有手順を作る、参照を替える、`mkplan2.md` と Antigravity の入口を消す、ADR-0059 と ADR-0050 の食い違いの記述を除く、ADR-0042 を訂正する、をすべて 1 本の実装の PR で行う。
  - 理由: PR を分けると、間の `main` では、手順が 2 か所にあるか、参照が消えたファイルを指す。後者は `TestInstructionDocPaths`（`internal/devguard/docpaths_test.go:38-58`）が、`review_system.md` から `mkplan2.md` へのリンクが解決できないとして落とす。
  - 採らなかった案: 共有手順の作成と参照の書き換えの PR と、削除と ADR の直しの PR に分ける案。
  - 人の答え: 推奨のとおり、1 本の PR とする。
  - ADR の判断: ADR はない（実装の順序はこのタスクの中で閉じる）。
- **`cmd/chief/docs_test.go` が形を読む場所（H-02、AC-05）:** PR マーカーの形は、次の方法で読む。まず、`pr-boundaries.md` の `## Designing the PR boundaries` 節を、`doctestutil.SectionOutsideBlocks`（`internal/doctestutil/markdown.go:44-47`）で取り出す。この関数は、コードブロックの中の行を見出しとして読まない。次に、その中の、PR マーカーを挿入する手順の始まりの文を目印にして、その後の最初の閉じたコードブロックを読む。フェーズが 1 つのときの形は、`## Writing the PR structure of a single-phase plan` 節を同じく見出しで取り出し、今と同じくコードスパンから組み立てる。人には尋ねず、設計で決めた。手順の文書を読むテストの細部であり、どの方法を選んでも結果の違いは小さいためである。ADR はない。

### 実装の際に決めたこと（2026-12-03）

- **PR #1312 が ADR-0013 と ADR-0050 に足した `/mkplan2` の扱い（AC-18・AC-20・AC-21）:** 実装の PR で、`docs/dev/adr/0013-review-setup.md` の決定 3（`PR を開く前の 1 回`）と結果（`受け入れた危険`）の `/mkplan2` および `docs/dev/adr/0050-fable-partial-review.md` の決定 1 の「。廃止まで残る `/mkplan2` を含む」を編集上の訂正として除き、ADR-0013 の「経緯」は残して AC-18 の許可対象に加える。
  - 理由: `01_requirements.md` の「実装の際に決めたこと（2026-12-03）」のとおり、現行の決定と結果から古い参照を除き、過去の記録である「経緯」だけを残すためである。
  - 人の答え: 推奨のとおり。
  - ADR の判断: 決定の変更なし（編集上の訂正のみ）。

### 1.3. 概念モデル

PR の境界の設計の手順は、共有手順 `pr-boundaries.md` の 4 つの節に分かれる。図は、呼び出し元がどの節を使うかを示す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    MKPLAN["/mkplan step 8.5"]
    SIMPLE["_lib/simple-process.md<br>(簡易な進め方の /mkreq)"]
    HUMAN["人かエージェント<br>(承認済みの計画書)"]
    RUNPLAN["/runplan step 2.5"]

    subgraph PRB["_lib/pr-boundaries.md"]
        DESIGN["Designing the PR boundaries"]
        SINGLE["Writing the PR structure of a single-phase plan"]
        REVIEW["Reviewing the PR boundaries"]
        ADD["Adding PR boundaries<br>to an approved plan"]
    end

    MKPLAN -->|"フェーズ 2 つ以上"| DESIGN
    MKPLAN -->|"フェーズ 2 つ以上"| REVIEW
    MKPLAN -->|"フェーズ 1 つ"| SINGLE
    SIMPLE -->|"フェーズ 2 つ以上"| DESIGN
    SIMPLE -->|"フェーズ 1 つ"| SINGLE
    SIMPLE -.->|"チェックリストを渡す"| REVIEW
    SIMPLE -->|"危険が高く<br>PR マーカーがあるとき"| REVIEW
    HUMAN --> ADD
    ADD --> DESIGN
    ADD --> REVIEW
    RUNPLAN -.->|"止まって案内する"| ADD

    class MKPLAN,SIMPLE,RUNPLAN enhanced
    class HUMAN process
    class DESIGN,SINGLE,REVIEW,ADD newpkg
```

矢印 A → B は「A が B の節の手順を走らせる」ことを表す。点線の矢印は、走らせずに名前で示すこと（チェックリストを別のレビューに渡す、利用者に案内する）を表す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    subgraph Legend["Legend"]
        L1["変えない構成要素・人"]
        L2["参照を書き換える既存の手順"]
        L3["新しい共有手順の節"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

## 2. システム構成 (System Structure)

### 2.1. 全体構成

このタスクは、手順の文書の置き場所を移し、参照を書き換える。実行時の構成要素はない。変える前と後の、手順の置き場所と参照の向きを図に示す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    subgraph Before["Before"]
        B_MK2["mkplan2.md"]
        B_SKILL[".agents/skills/mkplan2/SKILL.md"]
        B_MK["mkplan.md step 8.5"]
        B_SP["_lib/simple-process.md"]
        B_CTX["_context.md"]
        B_RP["runplan.md step 2.5"]
        B_TEST["cmd/chief/docs_test.go"]
        B_MK -->|"steps 4〜9"| B_MK2
        B_SP -->|"steps 4〜8・9"| B_MK2
        B_SP -->|"フェーズが 1 つ"| B_MK
        B_CTX -->|"値の定義・ひな形"| B_MK2
        B_RP -->|"/mkplan2 を案内"| B_MK2
        B_SKILL --> B_MK2
        B_TEST -->|"PR マーカーの形"| B_MK2
        B_TEST -->|"フェーズが 1 つのときの形"| B_MK
    end

    subgraph After["After"]
        A_PRB["_lib/pr-boundaries.md"]
        A_MK["mkplan.md step 8.5"]
        A_SP["_lib/simple-process.md"]
        A_CTX["_context.md"]
        A_RP["runplan.md step 2.5"]
        A_TEST["cmd/chief/docs_test.go"]
        A_MK --> A_PRB
        A_SP --> A_PRB
        A_CTX -->|"値の定義・ひな形"| A_PRB
        A_RP -->|"節を案内"| A_PRB
        A_TEST -->|"2 つの形"| A_PRB
    end

    class B_MK2,B_SKILL problem
    class B_MK,B_SP,B_CTX,B_RP,B_TEST process
    class A_PRB newpkg
    class A_MK,A_SP,A_CTX,A_RP,A_TEST enhanced
```

矢印 A → B は「A が B の手順や形を参照する（読む）」ことを表す。ラベルは参照する部分である。Before の `mkplan2.md` と Antigravity の入口は、After では削除する。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    subgraph Legend["Legend"]
        L1["変える前の既存の文書"]
        L2["削除する文書"]
        L3["参照を書き換える文書"]
        L4["新しい共有手順"]
    end
    class L1 process
    class L2 problem
    class L3 enhanced
    class L4 newpkg
```

### 2.2. コンポーネント配置

- **新しい共有手順:** `.claude/commands/_lib/pr-boundaries.md`（英語。`CLAUDE.md` の「Document language」の原則 (b)）。ほかの `_lib/` の文書と同じく、front matter の `description` は `Internal:` で始め、コマンドではないと書く。`internal/devguard/skills_docs_test.go:25-44` は `_` で始まるファイルをコマンドとして数えないので、Antigravity の入口は要らない。
- **削除する文書:** `.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/`。
- **参照を書き換える文書:** 3.2 節の表に挙げる。

### 2.3. データの流れ

承認済みの計画書に境界を入れる経路の流れを 6.1 節に、`/runplan` が境界のない計画書で止まる流れを 6.2 節に示す。`/mkplan` と簡易な進め方の `/mkreq` の流れは、参照の向け先が変わるだけで変わらない。

## 3. コンポーネント設計 (Component Design)

### 3.1. データ構造・インターフェース

N/A。Go の型もインターフェースも足さず、変えない。計画書の形（PR マーカー、`3.2 PR 構成` の表、§6 の一覧、フェーズが 1 つのときの `PR 構成` の節）も変えない（`01_requirements.md` の 4.4 節）。

### 3.2. コンポーネント責務と変更対象ファイル一覧

| ファイル | 変更内容 | 対応 AC |
|---|---|---|
| `.claude/commands/_lib/pr-boundaries.md`（新規） | 4 つの節を持つ共有手順（3.3 節） | AC-01、AC-02、AC-11 |
| `.claude/commands/mkplan2.md` | 削除 | AC-06 |
| `.agents/skills/mkplan2/SKILL.md` | 削除（ディレクトリごと） | AC-06 |
| `.claude/commands/mkplan.md` | step 3 の止まり方の文、step 8 のチェックリストのフェーズが 1 つのときの項目の参照、step 8.5 の書き換え（3.4 節） | AC-03、AC-10 |
| `.claude/commands/_lib/simple-process.md` | 冒頭の「Steps of other commands this file uses」の段落、「Writing the three documents」の step 2、「Reviewing the three documents」の CRITERIA と危険が高いときのレビューの参照（3.5 節） | AC-04 |
| `.claude/commands/runplan.md` | step 2.5 の止まるときの報告（3.6 節） | AC-12 |
| `.claude/commands/_context.md` | Reviewer ping の行、「PR marker conventions」の part 1、「Auto-send field」、「PR title and squash subject」の前文と「Task-document PR title」の行（3.7 節） | AC-02、AC-07 |
| `.claude/commands/_lib/cross-check-review.md` | COMMAND の値の行と「The PR kind」の表から `mkplan2` を除く | AC-07、AC-08 |
| `.claude/commands/crosscheck.md` | `<command>` の値の一覧から `mkplan2` を除く | AC-07、AC-08 |
| `.claude/commands/_lib/task-pr-handoff.md` | 冒頭の呼び出し元の一覧、CROSS_CHECK の COMMAND の値、Part A step 3 の `/runplan` の条件から `mkplan2` を除く | AC-07、AC-09 |
| `.claude/commands/runpr.md` | 冒頭の呼び出し元の一覧から `mkplan2` を除く | AC-07 |
| `CLAUDE.md` | コマンドの一覧の `/mkplan2` の行を消し、`/crosscheck` の行・タスクの PR を作るコマンドの段落・軽い側の一覧から除く（3.8 節） | AC-14 |
| `docs/dev/conventions/requirements_process.md` | 「Review Flow」の段落と、変更履歴の PR 番号の項目の例（3.8 節） | AC-13 |
| `docs/dev/guides/review_system.md` | 図の前の文、§2.2 の見出しと表、§2.4 のクロスチェックの行、§3.1 の正本、§5.1 の表（3.8 節） | AC-15 |
| `docs/translation_glossary.md` | 「軽い側の役割」の行 | AC-16 |
| `internal/chief/reset.go` | `prMaker` のコメント（3.9 節） | AC-17 |
| `cmd/chief/docs_test.go` | 形を読む場所、コメント、失敗の文（3.9 節） | AC-05 |
| `docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md` | 決定の食い違いの記述を除き、仕様の所在に共有手順を足す（編集上の訂正） | AC-19 |
| `docs/dev/adr/0050-fable-partial-review.md` | 決定 1 の食い違いの記述と「。廃止まで残る `/mkplan2` を含む」を除く（編集上の訂正） | AC-20 |
| `docs/dev/adr/0042-implementation-model-tiers.md` | 「決定」の手順の所在で、`mkplan2.md` をコマンドの定義の一覧から除き、`_lib/pr-boundaries.md` を `_lib/high-review.md` と並ぶ共有手順として挙げる（編集上の訂正） | AC-21 |
| `docs/dev/adr/0013-review-setup.md` | 決定 3 の「PR を開く前の 1 回」と結果の「受け入れた危険」から `/mkplan2` を除く（編集上の訂正）。経緯は残す | AC-21 |
| `docs/tasks/0150_retire_mkplan2/_checks/`（新規） | 移した文の一致と `mkplan2` の残りを確かめる一時スクリプト（7 章） | AC-01、AC-11、AC-18 |

ADR-0050 の決定 1・4 の一覧と「採らなかった案」と経緯は、要件定義書の PR（#1287）ですでに直した。ADR-0059 も同じ PR で作った。実装の PR で ADR に加えるのは、上の表の 4 つの編集上の訂正だけである。

**更新が要る既存のテスト:** `cmd/chief/docs_test.go` の `TestMarkerFormsCarryAutoSend` と `TestMarkerFormsCarryModelRequirement`（読む文書が変わる）。ほかのテストは、変えずに通る必要がある。`internal/devguard/skills_docs_test.go` のコマンドと入口の対応は、`mkplan2.md` と入口を両方消すので通る。`internal/devguard/docpaths_test.go` の `TestInstructionDocPaths` は、`review_system.md` と入口の `mkplan2.md` へのリンクがすべて消えることで通る。新しい `pr-boundaries.md` に書くリンクとパスも、このテストの対象になる。

### 3.3. 共有手順 `pr-boundaries.md` の構成

共有手順は、次の 4 つの `##` 節と、冒頭の段落を持つ。節の見出しは英語の固定の文字列で、呼び出し元とテストはこの見出しで節を指す。

| 節の見出し | 中身 | 移す元 | 使う呼び出し元 |
|---|---|---|---|
| 冒頭の段落（見出しなし） | どの呼び出し元がどの節を使うか。節の見出し、手順の番号、原則の名前（「Model requirement」「Auto-send」）、値の集合、節の働きのどれかを変えるときに、同じ PR で確かめるファイルの一覧。一覧に挙げるのは、`mkplan.md`・`_lib/simple-process.md`・`_context.md`・`runplan.md`・`docs/dev/conventions/requirements_process.md`・`docs/dev/guides/review_system.md`・ADR-0042・ADR-0059・`cmd/chief/docs_test.go`。手順 1 が `mkplan.md` の step 8 の panel mode の条件と Conditional checks を参照していること。移植するときに書き換える部分（`internal/` を `cmd/` より先にする原則と、独立したビルドの関門）の案内 | `mkplan2.md:6-10`・`:21` の文を書き換える | - |
| `## Designing the PR boundaries` | 番号付きの手順 1〜5。1 は境界の設計の原則（Model requirement と Auto-send を含む）、2 は手順の並べ替え、3 は PR マーカーの挿入とその形、4 は `3.2 PR 構成` の表、5 は §6 を PR ごとにすること | `mkplan2.md` の steps 4〜8（`:39-123`） | `/mkplan` step 8.5、簡易な進め方の `/mkreq`、4 つ目の節 |
| `## Writing the PR structure of a single-phase plan` | フェーズが 1 つの計画書に書く `### 3.2 PR 構成` の節の置き場所、3 行の形と順序、値の決め方、すでに節があるときに直すこと | `mkplan.md` step 8.5 のフェーズが 1 つのときの書き方（`:211-225` のうち、`/mkplan` に固有の確かめの文を除く部分） | `/mkplan` step 8.5、簡易な進め方の `/mkreq` |
| `## Reviewing the PR boundaries` | 批判的レビューの手順（ARTIFACT・PERSONA・FILES・CRITERIA）と、今と同じ太字の行「**PR boundary review checklist (use verbatim as evaluation criteria in the subagent prompt above):**」で始まるチェックリスト。小見出しには変えない | `mkplan2.md` の step 9 とチェックリスト（`:127-131`、`:137-151`） | `/mkplan` step 8.5、簡易な進め方の `/mkreq`（チェックリストか、危険が高いときは節）、4 つ目の節 |
| `## Adding PR boundaries to an approved plan` | 承認済みの計画書に境界を入れる手順（3.3.1 項） | `mkplan2.md` の冒頭の読み込み（`:6` の `_context.md` を読む文と、`:14-17` のハーネスの段落）と steps 1・2・3・8.5・9.5・10（`:25`、`:32-37`、`:125`、`:133-135`） | 人かエージェント |

- **値の定義の所在（AC-02）:** 実装モデル要件の値・判定の条件・`**判定理由**` の書き方と、自動送信の値を当てる条件は、`## Designing the PR boundaries` の手順 1 の「Model requirement」と「Auto-send」だけにある。移す前の step 4 の「This step is the only place that defines the values」は、「This step is the only place ...」のまま、手順 1 を指す文として残る。
- **番号の書き換え:** 節の中の手順は 1〜5 に振り直し、手順どうしの参照（step 6 の「the **Model requirement** principle in step 4」など）も新しい番号に替える。step 9 の CRITERIA の「the PR boundary review checklist below」は、そのまま節の中のチェックリストを指す。呼び出し元は、このチェックリストを「`_lib/pr-boundaries.md`, "Reviewing the PR boundaries" の PR boundary review checklist」と呼ぶ。どれも AC-01 の「参照の書き換え」に当たる。
- **`mkplan.md` の panel mode と Conditional checks への参照:** 移す前の step 4 は、`high` と `standard+high-review` の条件で `mkplan.md` step 8 の panel mode の条件と Conditional checks を参照する（`.claude/commands/mkplan2.md:48-49`）。これらは `mkplan.md` に残るので、参照はそのまま `mkplan.md` を指す。

#### 3.3.1. 「Adding PR boundaries to an approved plan」節の手順

節は、最初に読むもの（`_context.md`、`_lib/harness.md` とそれが選ぶアダプタ）と、走らせるセッションのモデル（1.2 節の 3 つ目の決定）を挙げる。そのあと、次の手順をこの順に持つ。手順 1・3・4・6・8・9 の内容は `mkplan2.md` の対応する箇所と同じで、違いは参照の書き換えに限る（AC-11）。手順 5 と手順 7 は、`mkplan2.md` の steps 4〜8 と step 9 を移した節（設計と挿入の節、レビューの節）を名前で参照する。移した文の一致は、それらの節の側で確かめる。手順 2・10・11 は、この節で新しく書く。

1. **タスクを特定する**（`mkplan2.md` の step 1）: `docs/dev/conventions/task_identification.md` に従う。
2. **ブランチを用意する**（1.2 節の 2 つ目の決定。`mkplan2.md` の step 1.5 の代わり）: 作業ツリーがきれいであることを確かめる。ネットワークの操作（`git fetch origin main`、`git ls-remote --heads origin`、`gh api user`、`gh pr list`）は先に利用者に尋ね、`git fetch origin main` を走らせる。次の規則を当てる。
   - 今のブランチが規約どおりのこのタスクのブランチで、自分のコミットがなければ、それを使い、`git merge --ff-only origin/main` で進める。
   - 今のブランチが規約どおりのこのタスクのブランチで、`origin/main` より先のコミットがあれば、止まる。
   - それ以外は、`NN` を 1.2 節の 2 つ目の決定のとおりに選び（`origin` のブランチは `git ls-remote --heads origin` で読み、選んだ名前を head とする PR がないことを `gh pr list --head <branch> --state all` で確かめる）、`git switch -c <branch> origin/main` する。
   - いずれかの操作が失敗したら、何もコミットせずに止まる。この手順で新しく作ったブランチがあり、後の手順で止まったときは、そのブランチの名前を報告する（利用者が消す）。
3. **計画書を確かめる**（step 2）: `approved` でなければ止まる。`### PR-` の節がすでにあれば、利用者が求めない限り止まる。`### フェーズ` の見出しが 2 つ未満なら止まる。
4. **前の文書を読む**（step 3）。
5. **境界を設計して入れる:** `## Designing the PR boundaries` の手順 1〜5 を走らせる。写さずに節の名前で参照する（design_handoff.md の H-03）。
6. **`draft` に戻してコミットする**（step 8.5）: 計画書の状態を `draft` に戻し、`Comments` と変更履歴の `draft` に戻した行（要旨は `PR 境界を加えた`、PR 番号は `#未記入`）を書く。変更履歴のない計画書は先に移し替える。そのうえで、境界の最初の版を、PR の分け方の理由を述べるメッセージでコミットする。
7. **境界をレビューする:** `## Reviewing the PR boundaries` を走らせる（step 9）。
8. **`japrose`**（step 9.5）。
9. **直しをコミットする**（step 10）。
10. **文書の守りを走らせる:** `make doc-guard` を走らせ、落ちれば直してコミットする。`/mkplan2` は push の前に Part B の CHECKS としてこれを走らせていた。要件は Part B を移さないと決めたが（AC-11）、`/runpr` の作成の経路はこれを走らせないので、Part B のうちこの確かめだけを、設計で足す（1.2 節の 4 つ目の決定）。
11. **引き渡す**（`mkplan2.md` の steps 11・12 の代わり）: 節は PR を開かない。利用者に、このブランチをチェックアウトした作業ツリーで、この節を走らせたのと同じセッションで、引数なしの `/runpr` を走らせるよう報告する。作成の経路のローカルの CLI レビューの直し（`実装モデル要件` の値を含む）を、`task-documents` の行のモデルで行うためである（1.2 節の 3 つ目の決定）。報告には、次のことを含める。
   - PR がないブランチで `/runpr` を引数なしで走らせると、作成の経路に入る。この経路は、ローカルの CLI レビューを走らせてから PR を開く（`.claude/commands/runpr.md:151-198`）。
   - `/runpr <task>` は、開いている PR がなければ止まる（`.claude/commands/runpr.md:130-134`）。
   - ほかのチェックアウトから `/runpr <branch>` で開くと、ローカルの CLI レビューが走らない（`.claude/commands/runpr.md:155-158`）。そのため、この形は使わない。
   - この PR では、クロスチェックの部分レビューは走らない（ADR-0059 の決定 3）。PR のレビューでは、そのことを踏まえて読む。
   - `/runpr` のマージの質問で計画書が承認され、次のコマンドとして `/runplan <task>` が示される（6.1 節）。

手順 2 は `main` にも detached `HEAD` にも留まらないので、節は `main` と detached `HEAD` の上でコミットしない（AC-11）。

### 3.4. `mkplan.md` の書き換え

`mkplan.md` の差分は、AC-03 の 3 つと AC-10 に限る。

- **step 3（AC-10）:** 計画書がすでにあるときの止まり方の文の後半（`.claude/commands/mkplan.md:55` の「adding PR boundaries to an older plan is `/mkplan2`」）を、「adding PR boundaries to an approved plan without them follows `_lib/pr-boundaries.md`, "Adding PR boundaries to an approved plan"」に替える。
- **step 8 のチェックリストのフェーズが 1 つのときの項目（`:185`）:** `mkplan2.md` step 4 の「Model requirement」と「Auto-send」を、`_lib/pr-boundaries.md` の「Designing the PR boundaries」手順 1 の同じ名前の原則に替える。`mkplan2.md` step 9 のチェックリストを、`_lib/pr-boundaries.md` の「PR boundary review checklist」に替える。
- **step 8.5（`:207-225`）:** 2 つ以上のフェーズでは、`_lib/pr-boundaries.md` の「Designing the PR boundaries」と「Reviewing the PR boundaries」を走らせる。後者は移す前の step 9 である。フェーズが 1 つなら、同じ共有手順の「Writing the PR structure of a single-phase plan」に従う。`mkplan2.md` のほかの手順（承認の確かめ、ブランチ、状態、コミット、`japrose`、PR）は当てはまらないと述べる括弧書きは、消す。設計と挿入の節とレビューの節には、もうそれらの手順がないからである。step 8 のフェーズが 1 つのときの項目で、書いた節を自分で確かめて step 9 の前に直す文は、`mkplan.md` に残す。
- **冒頭の段落（`:23-26`）:** `/mkreq` が `_lib/simple-process.md` を通して `mkplan.md` の手順を使うと述べる文は変えない。`_lib/simple-process.md` は、境界の設計を引き続き「`mkplan.md` step 8.5 のように」と述べるので（3.5 節）、この文は正しいままである。

### 3.5. `_lib/simple-process.md` の書き換え

差分は、`mkplan2.md` と `mkplan.md` step 8.5 のフェーズが 1 つのときの書き方を指す参照を共有手順に替えるものと、段落の見出しの語の直しに限る（AC-04）。

- **冒頭の段落（`:19-27`）:** 太字の見出しを「Steps of other commands and shared procedures this file uses」に替え、`mkplan2.md` を `_lib/pr-boundaries.md` の節に替える。段落の最後の文（手順の番号を変えるときに確かめる）は変えない。AC-04 が差分を 3 つに限るためである。共有手順の節を変えるときにこのファイルを確かめることは、共有手順の冒頭の段落の一覧が受け持つ。
- **「Writing the three documents」の step 2（`:158-166`）:** 2 つ以上のフェーズでは「Designing the PR boundaries」を走らせ、フェーズが 1 つなら「Writing the PR structure of a single-phase plan」に従う。「Reviewing the PR boundaries」は走らせず、そのチェックリストは「Reviewing the three documents」に渡す。「as `mkplan.md` step 8.5 ("Design the PR boundaries") does」（`:162`）はそのまま残す。step 8.5 は引き続き同じ節を走らせるからである。フェーズが 1 つのときの書き方を指す「as `mkplan.md` step 8.5 says」（`:165`）は、「Writing the PR structure of a single-phase plan」に替える（AC-04 の最後の文）。
- **「Reviewing the three documents」（`:202-206`、`:223-224`）:** CRITERIA の `mkplan2.md` step 9 のチェックリストを、「PR boundary review checklist」に替える。危険が高いときのレビューの `mkplan2.md` step 9 を、「Reviewing the PR boundaries」に替える。

### 3.6. `/runplan` の止まるときの報告

step 2.5（`.claude/commands/runplan.md:53-55`）は、今と同じ判定で止まる。`### フェーズ` が 2 つ以上あり、`### PR-` の節がないときである。報告の文だけを替える（AC-12）。

- PR の境界がないこと（計画書が、`/mkplan` が境界を設計するより前に書かれたか、手で書かれた）。
- `_lib/pr-boundaries.md` の「Adding PR boundaries to an approved plan」に従って境界を入れ、`/runpr` で計画書の PR の承認を受けてから `/runplan` を走らせ直すこと。
- その節は、`_context.md` の「Command routing」の `task-documents` の行のエージェントとモデルのセッションで走らせること（1.2 節の 3 つ目の決定）。
- `/runplan` は自分で境界を入れない（今の「Do not invoke `/mkplan2` yourself」を置き換える）。

### 3.7. `_context.md` の書き換え

- **Reviewer ping の行（`:52`）:** タスク文書のコマンドの一覧を `mkreq.md`・`mkarch.md`・`mkplan.md` にする。
- **「PR marker conventions」の part 1（`:66-77`）:** 値を当てる場所を `_lib/pr-boundaries.md` の「Designing the PR boundaries」手順 1 の「Model requirement」とする。その節を走らせるのは `mkplan.md` step 8.5 と簡易な進め方の `/mkreq` と、承認済みの計画書に境界を入れる節である。フェーズが 1 つのときの計画書の値は、同じ共有手順の「Writing the PR structure of a single-phase plan」が書く。値の意味・条件・`**判定理由**` の書き方はそこだけで定めるという文は、そのまま残す。
- **「Auto-send field」（`:145-158`）:** 値を当てる場所を、同じ共有手順の手順 1 の「Auto-send」にする。
- **「PR title and squash subject」の前文（`:259-261`）:** `推奨タイトル` の形を書き出す唯一の例外を、「`_lib/pr-boundaries.md` が挿入する PR マーカーのひな形」にする。
- **「Task-document PR title」の行（`:267`）:** コマンドの一覧を `mkreq.md`・`mkarch.md`・`mkplan.md` にする。

### 3.8. `CLAUDE.md`・規約・ガイド・用語集の書き換え

- **`CLAUDE.md`（AC-14）:** `/mkplan2 <task>` の行（`:258`）を消す。`/crosscheck` の行（`:264`）、タスクの PR を作るコマンドの段落（`:271`）、軽い側の一覧（`:282`）から `/mkplan2` と `mkplan2` を除く。承認済みの計画書に境界を入れる経路は、コマンドではないので、コマンドの一覧に足さない。
- **`requirements_process.md`（AC-13）:**
  - 「Review Flow」の段落（`:89`）で、`/mkplan2` の文を差し替える。新しい文は、承認済みの計画書に境界を入れるとき、`.claude/commands/_lib/pr-boundaries.md` の「Adding PR boundaries to an approved plan」が計画書を `draft` に戻し、その PR を `/runpr` が開く、と述べる。
  - 変更履歴の PR 番号の項目（`:291`）の例の一覧の `/mkplan2` を、同じ節に替える。この節も、PR より前に `draft` に戻した行を書くからである。
- **`review_system.md`（AC-15）:**
  - 図の前の文（`:47`）の「`/mkplan2` は廃止の予定なので、図に含めない」を除く。代わりに、承認済みの計画書に境界を入れる経路は共通の引き渡しを通らず、`/runpr` の作成の経路で PR を開く、と述べる。
  - §2.2 の見出し（`:516`）から `/mkplan2` を除く。
  - §2.2 の PR の境界のレビューの行（`:523`）は、正本を `pr-boundaries.md` にする。走る条件は「`/mkplan` で計画のフェーズが 2 つ以上のとき、または承認済みの計画書に境界を入れるとき」とする。
  - §2.4 のクロスチェックの行（`:547`）の軽い側を `/mkplan` だけにする。
  - §3.1 の正本の一覧（`:600`）では、`mkplan2.md` を「各コマンドの定義」から除き、`pr-boundaries.md` を共有手順として `simple-process.md` の隣に挙げる。§5.1 の表（`:686`）では、`mkplan2.md` を除き、`pr-boundaries.md` の行を共有手順として足す。共有手順をコマンドの定義として挙げないためである。`:686` の行の「何の正本か」の列は「文書のコマンドのセルフレビュー」だけにし、「PR の境界のレビュー」は新しい `pr-boundaries.md` の行が受け持つ。
  - 簡易な進め方の行（`:524`）は変えない。
- **用語集（AC-16）:** 「軽い側の役割」の行（`docs/translation_glossary.md:212`）のコマンドを `/mkplan`・`/runplan` にする。

### 3.9. `chief` のコメントとテスト

- **`internal/chief/reset.go:24-26`（AC-17）:** 次のコマンドが決まらない例から「/mkplan2 or of」を除き、ほかの例はそのまま残す。コメント以外は変えない。`chief` のプロトコル番号は変えない。
- **`cmd/chief/docs_test.go`（AC-05）:**
  - `markerForm` は、`pr-boundaries.md` の `## Designing the PR boundaries` 節から、PR マーカーを挿入する手順の始まりの文の後の最初の閉じたコードブロックを読む（1.2 節の 6 つ目の決定）。
  - `singleForm` は、`## Writing the PR structure of a single-phase plan` 節のコードスパンから、今と同じ方法で節を組み立てる。
  - 2 つのテストと、そのヘルパー（`numberedHeading`、`markerForm`、`singleForm`）のコメント、失敗の文の `mkplan2.md step 6` と `mkplan.md step 8.5` を、新しい節の名前に替える。`numberedHeading` のコメント（`cmd/chief/docs_test.go:34-36`）は `mkplan2` を含まないので、AC-18 の確かめでは見つからない。
  - 確かめる中身（ツールが値をどう読むか、`_context.md` がフィールドを挙げているか）は変えない。
  - 目印が見つからないか、コードブロックが閉じていないときは、今と同じく `t.Fatal` で落ちる。別のコードブロックを形として読んだときも、`labelOfValues` が値の行を 1 つに絞れずに落ちる（`cmd/chief/docs_test.go:110-133`）。

## 4. エラーハンドリング設計 (Error Handling Design)

Go のエラー型は足さない。手順が止まる場合と、その報告は次のとおりである。

| 場面 | 振る舞い | 報告 |
|---|---|---|
| `/crosscheck mkplan2 <task>` | 引数の確かめ（`.claude/commands/crosscheck.md:59-61`）で止まる。ワーカーを起動せず、有効かの判定を走らせず、記録を書かない（AC-08） | 受け付ける値（`mkreq`・`mkarch`・`mkplan`・`runplan`） |
| 呼び出し元が「The PR kind」にない COMMAND を渡す | 今と同じく止まる（`.claude/commands/_lib/cross-check-review.md:71-74`） | 渡された値 |
| `/runplan` が境界のない複数フェーズの計画書に出会う | 実装に進まずに止まる（3.6 節） | 境界がないことと、共有手順の節の名前 |
| 承認済みの計画書に境界を入れる節で、作業ツリーが汚れている、ネットワークの操作が断られる | 何もコミットせず、ブランチも用意せずに止まる | 失敗した操作 |
| 同じ節で、計画書が `approved` でない、`### PR-` がある、フェーズが 1 つ | 止まる（`mkplan2.md` の step 2 と同じ確かめ）。手順 2 で新しく作ったブランチがあれば、その名前を報告する | 止まった理由 |
| 同じ節で、今のブランチが規約どおりのこのタスクのブランチで、`origin/main` より先のコミットがある | ブランチを用意せずに止まる。途中の作業がある | そのブランチ |
| 同じ節で、ブランチを作れない | 何もコミットせずに止まる | 失敗した操作 |
| 同じ節で、変更履歴のない計画書の移し替えが止まる | 何もコミットせずに止まる（`requirements_process.md` の「Documents without a change history」）。用意したブランチの作業ツリーに、境界を入れた計画書の編集が残る | その節が示す止まった理由。利用者は、編集を捨ててから直すか、移し替えの止まった理由を直して手順 6 からやり直す |
| 手順 2 の `git ls-remote` のあと、`/runpr` の push までに、ほかのセッションが同じ名前のブランチを `origin` に作る | 手順 2 は `origin` のブランチを `git ls-remote` で読んで `NN` を選ぶので、その時点で `origin` にあるブランチの名前は使わない。残るのは、その後に作られたブランチだけである。そのブランチにコミットがあれば、push は早送りでないとして断られ、`/runpr` は今と同じく PR を作らずに止まる。空のブランチ（`origin/main` の祖先の位置）なら、push は早送りとして通る。この隙間は、Part A step 4 の `NN` の選択と同じで、受け入れる | 断られた push。利用者は、ブランチの名前を次の `NN` に替えて `/runpr` をやり直す |
| `/runpr <task>` を、PR を開く前に走らせる | 今と同じく、PR がないとして止まる（`.claude/commands/runpr.md:130-134`） | 該当する PR がないこと |

境界を入れたブランチで、PR を開く前に `/runplan` を走らせても、計画書が `draft` なので step 2（`.claude/commands/runplan.md:51`）で止まる。`_lib/task-pr-handoff.md` の Part A step 3 から `mkplan2.md` の PR の境界のコミットの条件を除いても（AC-09）、このブランチで実装が始まることはない。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A。条件付きのガイド（`docs/dev/security.md`）の発動条件のどれにも当たらない。開発ツールの信頼の境界（ADR-0015）も変えない。

承認済みの計画書に境界を入れる節は、自分では承認を与えない。ネットワークの操作は、`CLAUDE.md` の「Tool Execution Safety」のとおり、先に利用者に尋ねる。PR の作成と、その本文のメンションの確かめは、`/runpr` の作成の経路の既存の規則に従う（`.claude/commands/runpr.md:179-196`）。脅威モデルの図は省く。新しい信頼の境界も、外部への送信もないためである。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. 承認済みの計画書に境界を入れる経路

```mermaid
sequenceDiagram
    participant U as 利用者
    participant A as エージェント
    participant G as GitHub
    participant R as /runpr

    U->>A: 共有手順の節を走らせるよう頼む（task-documents の行のモデル）
    A->>A: タスクを特定する
    A->>A: 作業ツリーがきれいか確かめる
    A->>U: ネットワークの操作を尋ねる
    U-->>A: 承認
    A->>G: git fetch origin main
    A->>G: git ls-remote・gh api user・gh pr list
    A->>A: ブランチを用意する（今のブランチを使うか、origin/main から作る）
    A->>A: 計画書を確かめる・前の文書を読む
    A->>A: Designing the PR boundaries
    A->>A: draft に戻し、最初の版をコミット
    A->>A: Reviewing the PR boundaries・japrose・直しのコミット
    A->>A: make doc-guard
    A-->>U: 引数なしの /runpr を走らせるよう報告
    U->>R: /runpr（ブランチをチェックアウトした作業ツリーで）
    R->>R: ローカルの CLI レビュー
    R->>G: push と PR の作成
    R->>U: マージの質問（計画書の承認、NEXT は /runplan）
```

- **PR の種類:** `/runpr` の step 2 は、この PR をタスク文書の PR と判定する（`.claude/commands/runpr.md:331-337`）。計画書の `PR を作成した` の行にこの PR の URL がないので、計画書の PR ではない。
- **承認と次のコマンド:** PRE_MERGE は `draft` の計画書を `approved` にし（`.claude/commands/runpr.md:366-378`）、変更履歴の `#未記入` を埋める（`.claude/commands/runpr.md:379-387`）。次のコマンドは `/runplan <task>` である（`.claude/commands/runpr.md:420-427`）。これは `mkplan2.md` の step 8.5 が述べていた振る舞い（`.claude/commands/mkplan2.md:125`）と同じである。
- **クロスチェックの記録がないこと:** `/runpr` は止まらない。未レビューの変更があるときだけ、マージの質問の要約に `なし` と示す（`.claude/commands/runpr.md:1146-1165`）。`なし` は、記録が失われたときと見分けがつかない。そのため、クロスチェックが走らないことは、節の引き渡しの報告（3.3.1 項の手順 11）でレビューする人に伝える。今は対象が 0 件なので、記録の行の形を足すことはしない。
- **PR のタイトル:** `/runpr` の作成の経路は、タイトルを「Task-document PR title」の行ではなく、作成の経路の一般の規則で作る（`.claude/commands/runpr.md:199-204`）。「Task-document PR title」は接頭辞を `docs(<task-id>): ` に固定するが、一般の規則は `<type>(<scope>)` を `git log origin/main` の書き方に合わせるよう求めるだけである。計画書だけを変える PR では、その書き方はふつう `docs(<task-id>)` になり、どちらも接頭辞のあとに日本語の要旨を書く形は同じである。接頭辞が固定されないことは受け入れ、扱いは変えない。
- **ローカルの CLI レビューの `unclear` と `deferred` の指摘:** Part B step 3 は、これらの指摘を、PR の説明のレビューで確かめてほしい点に挙げる。作成の経路は、ローカルの CLI レビューの SUMMARY を最後の報告とし（`.claude/commands/runpr.md:155-161`）、PR の説明にはレビューしていない範囲だけを書く。そのため、これらの指摘は PR の説明に出ず、コミットメッセージの記録の行と `/runpr` の最後の報告に残る。今は対象が 0 件なので、この差を受け入れる。

### 6.2. `/runplan` が境界のない計画書で止まる流れ

```mermaid
flowchart TD
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;

    S(["/runplan step 2.5"]) --> C{"フェーズ 2 つ以上<br>かつ PR マーカーなし?"}
    C -->|"はい"| STOP["止まって報告<br>(共有手順の節を案内)"]
    C -->|"いいえ"| NEXT["step 3 へ進む"]

    class STOP enhanced
    class S,C,NEXT process
```

矢印 A → B は「A の次に B に進む」ことを表す。

```mermaid
flowchart LR
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;

    subgraph Legend["Legend"]
        L1["変えない判定と処理"]
        L2["報告の文だけを替える処理"]
    end
    class L1 process
    class L2 enhanced
```

## 7. テスト戦略 (Test Strategy)

文書のテストは、値・構造・実行できる例だけを確かめる。古い名前がないことを確かめる恒久的なテストは足さない（`CLAUDE.md` の「Testing Strategy」、[ADR-0016](../../dev/adr/0016-document-test-policy.md)）。

- **恒久的なテスト（`test`）:**
  - `cmd/chief/docs_test.go` の 2 つのテストを、新しい置き場所から形を読むように直す（AC-05）。それぞれ、読む節の目印を壊すと落ちることを確かめる。
  - `internal/devguard/skills_docs_test.go`（AC-06）と `internal/devguard/docpaths_test.go` は、変えずに通る。
  - `make test`・`make lint`・`make doc-guard` が通ることを、PR の前に確かめる。
- **一時スクリプト（`_checks/`）:** 次の 2 つは、一時スクリプトで確かめる。
  - **移した文の一致（AC-01、AC-11、AC-03 の 3 つ目。`diff`）:** ファイルの間で文を移すので、`requirements_process.md` の固定のコマンドでは比べられない。変更の前と後の関係を述べる AC なので、スクリプトでも `diff` の確かめとする（`requirements_process.md` の「`diff` verification」）。 マージベースの `mkplan2.md` と `mkplan.md` step 8.5 の該当する部分と、PR の head の `pr-boundaries.md` の各節を取り出す。宣言した参照の書き換えの表を当てたうえで比べ、残る違いがないことを確かめる。表にない違いや、読めない入力では、通ったと報告しない。
  - **`mkplan2` の残り（AC-18。`test`）:** `git grep -n mkplan2` の当たりが、AC-18 の許す場所だけにあることを確かめる。
  - どちらも、`requirements_process.md` の「Temporary scripts (`_checks/`)」の 4 つの性質を持つ。テストはコミットしない。
- **`diff` の読み取り（`diff`）:** `mkplan.md`・`_lib/simple-process.md`・AC-07 に挙げた箇所・`_lib/task-pr-handoff.md` の Part A step 3 の差分は、小さい文書の変更なので、記録した差分の読み取りで確かめる（AC-03、AC-04、AC-07、AC-09）。ADR-0050 の差分が食い違いの記述と決定 1 の「。廃止まで残る `/mkplan2` を含む」の削除に限ること（AC-20）と、ADR-0013 の「経緯」と ADR-0055 に差分がないこと（AC-21）も、同じく記録した差分の読み取りで確かめる。
- **AC-02:** `_context.md` の該当する箇所の差分は、記録した差分の読み取りで確かめる。値の定義が移ったことは、移した文の一致の一時スクリプトが確かめる。ほかの場所に定義が残っていないことは、`mkplan2` の残りを確かめる一時スクリプトで補う。このスクリプトは、値を定める唯一の場所だと述べる文（「the only place that defines the values」）が `docs/tasks/` の外で `git grep` に当たる場所も調べ、それが `pr-boundaries.md` だけであることを確かめる。この確かめが見つけるのは文であって、定義ではない。その文を除いて定義を写したものは、`_context.md` と `_lib/simple-process.md` の差分の読み取りで見つける。`mkplan.md` の step 8 のチェックリストの項目が値の集合を書き出していることは、1.1 節のとおり受け入れた重なりで、定義ではない。
- **読み取り（`manual`）:** 文の中身を定める AC は、PR のレビューで読む（AC-08、AC-10、AC-12〜AC-16、AC-19〜AC-21）。AC-20 と AC-21 は、上の `diff` の読み取りもする。AC-11 のうち、この節で新しく書く手順（ブランチの用意、`make doc-guard`、引き渡しの報告）と手順の順序、走らせるモデルの案内も、ここで読む。
- **AC-17:** `internal/chief` の非テストのコードのうち変わるファイルが `internal/chief/reset.go` だけであることと、`internal/decide` に差分がないことは、ファイルの一覧（File list）の `diff` の記録で確かめる。`reset.go` の差分がコメントだけであることは、ファイルの一覧では分からないので、そのファイルの差分（Path diff）の記録で確かめる。

どの AC をどの方法で確かめるかの割り当ての細部は、実装計画書で決める。

## 8. 実装の優先順位 (Implementation Priorities)

1 本の実装の PR で、次の順に行う（1.2 節の 5 つ目の決定）。

1. `pr-boundaries.md` を作り、`mkplan2.md` と `mkplan.md` step 8.5 から文を移す。
2. `mkplan.md`・`_lib/simple-process.md`・`runplan.md`・`_context.md` の参照を書き換える。
3. PR の種類の記述（`_lib/cross-check-review.md`・`crosscheck.md`・`_lib/task-pr-handoff.md`・`runpr.md`）から `mkplan2` を除く。
4. `cmd/chief/docs_test.go` と `internal/chief/reset.go` を直す。
5. `mkplan2.md` と `.agents/skills/mkplan2/` を消す。
6. `CLAUDE.md`・規約・ガイド・用語集を直す。
7. ADR-0059・ADR-0050 の食い違いの記述（および ADR-0050 決定 1 の暫定記述）を除き、ADR-0042 と ADR-0013 を訂正する（編集上の訂正として、コミットメッセージに訂正の行を残す）。
8. 一時スクリプトで確かめる。

上の 1〜5 の間は、PR の中の途中のコミットでテストが落ちてもよいが、PR の head ではすべてが通る。

## 9. 将来の拡張性 (Future Extensibility)

- **境界の規則を変えるとき:** 規則は `pr-boundaries.md` の 1 か所にあるので、そこを変えれば `/mkplan`・簡易な進め方の `/mkreq`・承認済みの計画書の経路のすべてに及ぶ。節の見出しを変えるときは、冒頭の段落が挙げる参照元と `cmd/chief/docs_test.go` を同じ PR で直す。`実装モデル要件` や `自動送信` の値の集合、`PR 構成` の節の形を変えるときは、それらを書き出している `mkplan.md` の step 8 のチェックリストの、フェーズが 1 つの計画書の項目も同じ PR で直す（1.1 節の例外）。
- **承認済みの計画書の経路にクロスチェックを足すとき:** 今は対象が 0 件なので足さない（ADR-0059 の決定 3）。この経路が頻繁に使われるようになったら、専用のコマンドを設けて PR の種類に戻すかを、ADR-0059 を変える判断として改めて決める。

## 変更履歴

- 2026-12-03 承認（isseis、#1295）
- 2026-12-03 セッション中の再承認：PR #1312 が ADR-0013 と ADR-0050 に足した /mkplan2 の扱い（編集上の訂正と AC-18・検証の更新）（isseis、#1318）
