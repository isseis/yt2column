# 実装計画書：/mkplan2 を廃止し、PR の境界の設計手順を共有手順に移す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-03 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装概要 (Implementation Overview)

### 1.1. 目的

`01_requirements.md`（F-001〜F-006・AC-01〜AC-21）と `02_architecture.md` に基づき、PR の境界を設計する手順を新しい共有手順 `.claude/commands/_lib/pr-boundaries.md` に移し、`/mkplan2` のコマンドの定義と Antigravity の入口を消し、参照・ガイド・用語集・ADR・`chief` のテストとコメントをそろえる。

### 1.2. 実装方針

-   **移すのであって、変えない:** 移す文は、2.1 節の参照の対応表にある書き換えのほかは、一字も変えない（`02_architecture.md` の 1.1 節）。対応表にない違いが要るときは、実装を止めて、決定の変更として扱う。
-   **1 本の PR:** すべての変更を 1 つのフェーズ・1 本の PR で行う（`02_architecture.md` の 1.2 節の 5 つ目の決定）。ステップの順序は `02_architecture.md` の 8 章に従う。ステップ 1-2〜1-6 の途中のコミットでは、`cmd/chief` の 2 つのテストと `TestInstructionDocPaths` が落ちてよい（5 章のリスク 3）。`main` に入る単位は、squash で 1 つのコミットになる PR であり、PR の head ではグリーンゲートが通る。
-   **設計の細部は設計書を参照する:** 各ステップは、書き換えの中身を `02_architecture.md` の 3.3〜3.9 節から取り、ここに写さない。
-   **確かめは、実行できるもので行う:** 移した文の一致と `mkplan2` の残りは、`_checks/` の一時スクリプトで確かめる。小さい文書の変更は、記録した差分の読み取りで確かめる（7 章）。古い名前がないことを確かめる恒久的なテストは足さない（`CLAUDE.md` の「Testing Strategy」）。

### 1.3. 既存コード調査結果

コミット `cafd27359a45` 時点の調査結果は次のとおりである。`02_architecture.md` の行番号（`5cc2eb1c17f2` 時点）からずれたものは、ずれた後の値を書く。実装のときは、`origin/main` が進んでいれば、行番号ではなく下に挙げた検索のパターンで場所を探し直す。

-   **`mkplan2` の当たり:** `git grep -n mkplan2 -- ':!docs/tasks' ':!internal/chief/testdata'` の当たりは、次のファイルにある。どれも `02_architecture.md` の 3.2 節の表に行がある。
    -   `.agents/skills/mkplan2/SKILL.md`、`.claude/commands/mkplan2.md`（消す）。
    -   `.claude/commands/_context.md:52`・`:66`・`:147`・`:261`・`:267`。
    -   `.claude/commands/_lib/cross-check-review.md:50`・`:68`、`.claude/commands/crosscheck.md:38`。
    -   `.claude/commands/_lib/simple-process.md:21`・`:160`・`:165`・`:206`・`:223-224`。
    -   `.claude/commands/_lib/task-pr-handoff.md:8`・`:57`・`:103`、`.claude/commands/runpr.md:78`。
    -   `.claude/commands/mkplan.md:55`・`:185`・`:209`・`:220`、`.claude/commands/runplan.md:54`。
    -   `CLAUDE.md:258`・`:264`・`:271`・`:282`。
    -   `docs/dev/conventions/requirements_process.md:89`・`:291`。
    -   `docs/dev/guides/review_system.md:47`・`:516`・`:523`・`:547`・`:600`・`:686`。
    -   `docs/translation_glossary.md:213`（設計書の `:212` から 1 行ずれた）。
    -   `docs/dev/adr/0042-implementation-model-tiers.md:28`（設計書の `:27` から 1 行ずれた）、`docs/dev/adr/0050-fable-partial-review.md:45`・`:146`・`:263`、`docs/dev/adr/0055-harness-independent-commands.md:11`、`docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md` の全体。
    -   `cmd/chief/docs_test.go:60`・`:69`・`:81`・`:85`・`:88`・`:92`・`:161`・`:171`、`internal/chief/reset.go:25`。
-   **`mkplan.md` step 8.5 を指す参照:** `git grep -n "step 8\.5"` の当たりのうち、変えるのは `.claude/commands/_context.md:66-70`（part 1 の Values）、`.claude/commands/_lib/simple-process.md:165`、`cmd/chief/docs_test.go` のコメントと失敗の文である。`.claude/commands/mkplan.md:23`・`:155`・`:242` と `.claude/commands/_lib/simple-process.md:162` は、step 8.5 が引き続き境界の設計を走らせるので変えない（`02_architecture.md` の 3.4 節・3.5 節）。`.claude/commands/mkplan.md:185` は、`mkplan2.md` への参照を書き換えるが（上の一覧）、2 つの「step 8.5」の語は変えない。
-   **`cmd/chief/docs_test.go` が形を読む方法:** `markerForm`（`:83-100`）は、`mkplan2.md` の本文から step 6 の始まりの行（`6. Insert` で始まり、`### PR-N` を挙げる行）を探し、`doctestutil.FencedBlocks` で最初のコードブロックを読む。`singleForm`（`:192-226`）は、`mkplan.md` の `"\n8.5. "` と `"\n9. "` の間のコードスパンから、`numberedHeading`（`:37`、`^### [0-9]+\.`）に当たる最初の見出しと、`**` で始まり `**: ` を含むフィールドの行を集める。`doctestutil.SectionOutsideBlocks`（`internal/doctestutil/markdown.go:47`）は、コードブロックの中の行を見出しとして読まずに節を取り出す。
-   **変えずに通るテスト:**
    -   `internal/devguard/skills_docs_test.go::TestSkillsMatchCommands`（`:201`）。`skillCommands`（`:29-44`）は、`.claude/commands/` の直下の `.md` のうち `_` で始まるものと `chief` を除いて数え、ディレクトリは数えない。`mkplan2.md` と入口を両方消すので対応はそろい、`_lib/pr-boundaries.md` は数えない。
    -   `internal/devguard/docpaths_test.go::TestInstructionDocPaths`（`:38`）。`pr-boundaries.md` の相対リンクとパスも対象になる。
    -   `internal/devscripts/review_records_test.go::TestCrossCheckKindTable`（`:2567-2610`）。「The PR kind」の表を列の名前で読み、行の集合を固定しないので、`mkplan2` の行を除いても通る。
    -   `internal/devguard/adr_test.go::TestADRRecords`（`:425`）。ADR の訂正の後も通る必要がある。
-   **定義の唯一の場所の文:** `the only place that defines` は、`docs/tasks/` の外では `.claude/commands/mkplan2.md:47` にだけある。
-   **`internal/decide`:** `review_records.go:108` のコメントが「PR kind」に触れるが、`mkplan2` は含まない。変えない。
-   **テストのヘルパー:** 新しいヘルパーは要らない。具体型で振る舞いを分ける設計もない（構築の経路を数える確かめは該当しない）。

### 1.4. 計画の際に決めたこと（2026-12-03）

-   **実装モデル要件:** `standard+high-review` にする（人の判断で引き上げた）。
    -   理由: 判定の条件を字面どおりに当てはめると `low` になる。前例のない設計の判断も競合する案もなく、当てはまる Conditional check は「複数の成果物が固定している成果物を変える手順」の 1 つだけだからである。しかし、作業の中心は、手順の文を対応表のほかは変えずに移すこと、約 20 のファイルの参照の書き換え、移した文の一致を確かめる `diff` のスクリプトである。軽いモデルでは、規則の文が少し変わる、参照が古い番号を指したまま残る、スクリプトが何も比べずに通る、といった誤りが起きやすい。
    -   採らなかった案: `low`（字面どおりの値）、`high`（全体を上位モデルで実装する）。
    -   人の答え: `standard+high-review`。
    -   ADR: なし（値の選択はこのタスクの中で閉じるため）。
-   **一時スクリプトの実行の時点:** PR を作る前とマージの直前に走らせる。
    -   理由: `/runpr` の PRE_MERGE は記録した差分の読み取りを確かめ直すが、`_checks/` のスクリプトは走らせない（`docs/dev/conventions/requirements_process.md` の「`diff` verification」の「Recheck」）。PR を開いた後に `/fixpr` が `pr-boundaries.md` の文を直すと、PR を作る前の実行の結果は、マージする head を確かめたものでなくなる。
    -   採らなかった案: PR を作る前の 1 回だけにし、後の変化は PR のレビューで差分を読んで確かめる。
    -   人の答え: PR を作る前とマージの直前。
    -   ADR: なし（確かめの時点はこのタスクの中で閉じるため）。
-   **人に問わずに決めたこと:**
    -   1 つのフェーズにする。設計が 1 本の PR と決めており（`02_architecture.md` の 1.2 節の 5 つ目の決定）、フェーズを分けると PR マーカーが要る。PR のレビューで、この分け方を確かめる。
    -   一時スクリプトは 2 つとも shell で書く。テストはコミットしない（`docs/dev/conventions/requirements_process.md` の「Temporary scripts (`_checks/`)」の既定）。
    -   自動送信は `auto` にする。このタスクの実装の PR は 1 本で、その前に `/runplan` の外で行う作業がない。
    -   ADR: どれもなし（このタスクの中で閉じるため）。

### 実装の際に決めたこと（2026-12-03）

-   **PR #1312 が ADR-0013 と ADR-0050 に足した `/mkplan2` の扱い（AC-18・AC-20・AC-21）:** ステップ 1-7 で `docs/dev/adr/0013-review-setup.md` の決定 3（`PR を開く前の 1 回`）と結果（`受け入れた危険`）の `/mkplan2` および `docs/dev/adr/0050-fable-partial-review.md` の決定 1 の「。廃止まで残る `/mkplan2` を含む」を編集上の訂正として除き、ADR-0013 の「経緯」は残して AC-18 と `_checks/mkplan2_refs.sh` の許可対象に加える。あわせて 7.3 節の AC-21 の差分の記録に `docs/dev/adr/0013-review-setup.md` を加える。
    -   理由: 計画書作成（`cafd2735`）後にマージされた PR #1312（`abc6f6d6`）がこれらの記述を足した。F-005 の方針に沿い、現行の決定と結果から古い参照を除き、過去の記録である「経緯」だけを残すためである。
    -   人の答え: 推奨のとおり。
    -   ADR: 決定の変更なし（編集上の訂正のみ）。

## 2. 実装ステップ (Implementation Steps)

### 2.1. 参照の対応表

移した文の中の参照の書き換えは、次の表に限る（AC-01、AC-11 の「参照の書き換え」）。ステップ 1-1 の書き換え、ステップ 1-2 以降の参照、7 章の `_checks/moved_text.sh` の書き換えの組は、どれもこの表から作る。表にない書き換えが要るときは、この表を先に直す（決定の変更）。同じ旧い参照でも、移した先の節によって新しい参照が違うものは、節ごとの行に分けた。表の step の番号は、`mkplan2.md` が自分の step を指す参照だけを指す。移す文の中の、ほかのファイルの step や部分を指す参照（「`mkplan.md` step 8」、「`runplan.md` step 5a」、`_context.md` の部分など）は書き換えない。書き換えの組の旧い文字列は、番号だけでなく、`mkplan2.md` の自分の step を指すことがわかる前後の語（「principle in step 4」など）を含める。step の番号に限らず、同じ節の中で 2 か所以上に当たり得る組は、書き換える箇所だけに当たる前後の語を旧い文字列に含める。

| 移す前 | 移した後 |
|---|---|
| `mkplan2.md` step 4（「Analyse the implementation steps and design PR groupings」） | `_lib/pr-boundaries.md`、「Designing the PR boundaries」の手順 1 |
| `mkplan2.md` step 4 の「Model requirement」・「Auto-send」 | 同じ節の手順 1 の「Model requirement」・「Auto-send」 |
| `mkplan2.md` step 5・6・7・8 | 同じ節の手順 2・3・4・5 |
| `mkplan2.md` step 9 と「PR boundary review checklist」 | `_lib/pr-boundaries.md`、「Reviewing the PR boundaries」と、その中の「PR boundary review checklist」 |
| `mkplan.md` step 8.5 のうち、フェーズが 1 つのときの `PR 構成` の節の書き方 | `_lib/pr-boundaries.md`、「Writing the PR structure of a single-phase plan」 |
| `mkplan2.md` の冒頭の読み込み（`:6-8` の `_context.md` を読む文と、`:14-17` のハーネスの段落）と steps 1・2・3・8.5・9.5・10 | `_lib/pr-boundaries.md`、「Adding PR boundaries to an approved plan」の前文と手順 1・3・4・6・8・9（`02_architecture.md` の 3.3.1 項） |
| 「Adding PR boundaries to an approved plan」の中の step 9・9.5 を指す参照（step 10 の「steps 9 and 9.5」など） | 同じ節の手順 7・8 |
| 「Adding PR boundaries to an approved plan」の中の steps 4〜8 を指す参照 | 同じ節の手順 5 |
| `mkplan2.md` の「this command」（コマンドとしての自分を指す語。`git grep -n -i "this command" cafd27359a45 -- .claude/commands/mkplan2.md` の当たりは `:7`・`:14`・`:21`・`:133` で、`:21` は移さない前置きにある）。組は次の 3 つに限る: `:7` の「value this command names」、`:14` の「operation this command and its shared procedures」、`:133` の「the Japanese text this command adds」 | 「Adding PR boundaries to an approved plan」の前文の「value this procedure names」と「operation this procedure and its shared procedures」、手順 8 の「the Japanese text this procedure adds」 |
| フェーズが 1 つのときの書き方の、複数フェーズとの対比の語（「(no other place: `/runplan` reads the value only from there) instead:」の「 instead」。同じ文の中の「update it instead;」は書き換えない） | 除く（「... from there):」とする） |

**比べる単位:** 移す元と移した先は、段落（リストの項目は 1 項目を 1 段落とする）ごとに比べる。段落は、移す元と移した先とで同じ順に 1 対 1 で対応させ、どちらかにだけある段落や、順序の入れ替わりも違いとして出す。比べる前の正規化は次のとおりである。

-   **字下げ:** 移す単位（1 つの手順、チェックリスト、フェーズが 1 つのときの書き方）ごとに、その単位の基準の字下げだけを除く。単位の中の相対的な字下げ（入れ子の深さ）は残して比べる。
-   **リストの番号:** 除かない。移す元の番号を、2.1 節の表の新しい番号（`mkplan2.md` の steps 4〜8 は手順 1〜5、steps 1・2・3・8.5・9.5・10 は 3.3.1 項の手順 1・3・4・6・8・9）に替えてから比べる。レビューの節に移す step 9 は、`02_architecture.md` の 3.3 節が決めた形に替えて比べる。
-   **コードブロックの外:** 折り返しの改行を空白に替え、行の途中の連続する空白を 1 つにする。行頭の字下げは、この正規化に含めず、上の字下げの規則のとおりに比べる。
-   **コードブロックの中:** 基準の字下げを除くほかは、行ごとにそのまま比べる（改行、空白、字下げ、表の行を変えない）。
-   **引用の記号:** `mkplan2.md` の冒頭の読み込みの行頭の `> ` を除く（移した先は引用にしない）。

この正規化のほかに、違いを見逃す処理は置かない。`mkplan.md` の step 8.5 のうち `/mkplan` に残す文（「Step 8 ran before this subsection existed」で始まる文）は、移す範囲に含めない。

### フェーズ 1: 共有手順への移し替えと /mkplan2 の廃止

#### ステップ 1-1: 共有手順 `pr-boundaries.md` を作る（F-001・F-003）

-   **変更対象ファイル:**
    -   `.claude/commands/_lib/pr-boundaries.md`（新規、英語）
-   **作業内容:**
    -   [x] front matter の `description` を、ほかの `_lib/` の文書と同じく `Internal:` で始め、コマンドではないと書く（`02_architecture.md` の 2.2 節）。
    -   [x] 冒頭の段落を、`02_architecture.md` の 3.3 節の表の 1 行目のとおりに書く（呼び出し元と使う節、同じ PR で確かめるファイルの一覧、`mkplan.md` の step 8 への参照、移植の案内）。
    -   [x] `## Designing the PR boundaries` に、`mkplan2.md` の steps 4〜8 を手順 1〜5 として移す。参照は 2.1 節の表のとおりに書き換え、ほかは変えない。`mkplan.md` の panel mode と Conditional checks への参照は `mkplan.md` を指したまま残す（`02_architecture.md` の 3.3 節）。
    -   [x] `## Writing the PR structure of a single-phase plan` に、`mkplan.md` の step 8.5 のフェーズが 1 つのときの書き方を移す。`/mkplan` に固有の、書いた節を自分で確かめる文は移さない（`02_architecture.md` の 1.2 節の 1 つ目の決定）。
    -   [x] `## Reviewing the PR boundaries` に、`mkplan2.md` の step 9 とチェックリストを移す。チェックリストは、今と同じ太字の行で始める（小見出しにしない）。
    -   [x] `## Adding PR boundaries to an approved plan` を、`02_architecture.md` の 3.3.1 項の手順 1〜11 と、走らせるセッションのモデルの案内のとおりに書く。手順 5 と手順 7 は、ほかの節を名前で参照し、写さない。
    -   [x] 新しく書く手順 2・10・11 と、走らせるモデルの案内には、ほかの手順の振る舞い（`/runpr` の作成の経路、`/runpr <task>` の止まり方、`_lib/task-pr-handoff.md` の Part A step 4 の `NN` の選び方、「Command routing」の行）についての記述がある。その記述を、その時点の `runpr.md`・`_lib/task-pr-handoff.md`・`_context.md` と照合して読む。
-   **完了基準:**
    -   `make doc-guard` が通ること（この時点では `mkplan2.md` と `mkplan.md` の step 8.5 がまだあるので、`cmd/chief` のテストも通る）。

#### ステップ 1-2: 呼び出し元の参照を共有手順に替える（F-001・F-003）

-   **変更対象ファイル:**
    -   `.claude/commands/mkplan.md`、`.claude/commands/_lib/simple-process.md`、`.claude/commands/runplan.md`、`.claude/commands/_context.md`
-   **作業内容:**
    -   [x] `mkplan.md` の step 3、step 8 のチェックリストのフェーズが 1 つのときの項目、step 8.5 を、`02_architecture.md` の 3.4 節のとおりに書き換える。冒頭の段落は変えない。
    -   [x] `_lib/simple-process.md` の冒頭の段落、「Writing the three documents」の step 2、「Reviewing the three documents」の CRITERIA と危険が高いときのレビューを、`02_architecture.md` の 3.5 節のとおりに書き換える。
    -   [x] `runplan.md` の step 2.5 の報告の文を、`02_architecture.md` の 3.6 節のとおりに書き換える。止まる判定は変えない。
    -   [x] `_context.md` の Reviewer ping の行、「PR marker conventions」の part 1、「Auto-send field」、「PR title and squash subject」の前文と「Task-document PR title」の行を、`02_architecture.md` の 3.7 節のとおりに書き換える。
-   **完了基準:**
    -   `make doc-guard` が、`cmd/chief` の `TestMarkerFormsCarryAutoSend` と `TestMarkerFormsCarryModelRequirement`（この 2 つはステップ 1-4 で直す）を除いて通ること。

#### ステップ 1-3: PR の種類から `mkplan2` を除く（F-002）

-   **変更対象ファイル:**
    -   `.claude/commands/_lib/cross-check-review.md`、`.claude/commands/crosscheck.md`、`.claude/commands/_lib/task-pr-handoff.md`、`.claude/commands/runpr.md`
-   **作業内容:**
    -   [x] `_lib/cross-check-review.md` の COMMAND の値の行と「The PR kind」の表から `mkplan2` を除く。
    -   [x] `crosscheck.md` の `<command>` の値の一覧から `mkplan2` を除く。
    -   [x] `_lib/task-pr-handoff.md` の冒頭の呼び出し元の一覧、CROSS_CHECK の COMMAND の値、Part A step 3 の `/runplan` の条件から `mkplan2` を除く（AC-09）。
    -   [x] `runpr.md` の冒頭の呼び出し元の一覧から `mkplan2` を除く。
    -   [x] 4 つのファイルの差分が、`mkplan2` を除く書き換えだけであることを、`git diff` を読んで確かめる（AC-07）。
-   **完了基準:**
    -   `make test` のうち `internal/devscripts` の `TestCrossCheckKindTable` が通ること。

#### ステップ 1-4: `chief` のテストとコメントを直す（F-001・F-004）

-   **変更対象ファイル:**
    -   `cmd/chief/docs_test.go`、`internal/chief/reset.go`
-   **作業内容:**
    -   [x] `markerForm` を、`pr-boundaries.md` の `## Designing the PR boundaries` 節を `doctestutil.SectionOutsideBlocks` で取り出し、PR マーカーを挿入する手順の始まりの文に続く最初のコードブロック（閉じているもの）を読むように直す（`02_architecture.md` の 3.9 節）。
    -   [x] `singleForm` を、`## Writing the PR structure of a single-phase plan` 節を同じく取り出し、今と同じ方法でコードスパンから節を組み立てるように直す。
    -   [x] 2 つのテスト、および `numberedHeading`・`markerForm`・`singleForm` のコメントと失敗時のメッセージにある `mkplan2.md step 6` と `mkplan.md step 8.5` を、新しい節の名前に書き換える。確かめる中身は変えない。
    -   [x] 読む節の見出しと、手順の始まりの文の目印を、それぞれ一時的に壊して、2 つのテストが落ちることを確かめ、元に戻す。確かめたことをコミットメッセージに書く。
    -   [x] `internal/chief/reset.go` の `prMaker` のコメントから「/mkplan2 or of」を除く（`02_architecture.md` の 3.9 節）。コメントのほかは変えない。
    -   [x] `make fmt` を走らせる。
-   **完了基準:**
    -   `go test -tags test ./cmd/chief/ ./internal/chief/` が通ること。

#### ステップ 1-5: `/mkplan2` のコマンドの定義と入口を消す（F-002）

-   **変更対象ファイル:**
    -   `.claude/commands/mkplan2.md`（削除）、`.agents/skills/mkplan2/`（ディレクトリごと削除）
-   **作業内容:**
    -   [x] `.claude/commands/mkplan2.md` を消す。
    -   [x] `.agents/skills/mkplan2/` を消す。
-   **完了基準:**
    -   `internal/devguard` の `TestSkillsMatchCommands` が通ること（`TestInstructionDocPaths` は、`review_system.md` のリンクが残るので、ステップ 1-6 まで落ちてよい）。

#### ステップ 1-6: `CLAUDE.md`・規約・ガイド・用語集を直す（F-003・F-004）

-   **変更対象ファイル:**
    -   `CLAUDE.md`、`docs/dev/conventions/requirements_process.md`、`docs/dev/guides/review_system.md`、`docs/translation_glossary.md`
-   **作業内容:**
    -   [x] `CLAUDE.md` の `/mkplan2 <task>` の行を消し、`/crosscheck` の行、タスクの PR を作るコマンドの段落、軽い側の一覧から `/mkplan2` と `mkplan2` を除く（`02_architecture.md` の 3.8 節）。
    -   [x] `requirements_process.md` の「Review Flow」の段落と、変更履歴の PR 番号の項目の例を、`02_architecture.md` の 3.8 節のとおりに書き換える。
    -   [x] `review_system.md` の図の前の文、§2.2 の見出しと PR の境界のレビューの行、§2.4 のクロスチェックの行、§3.1 の正本の一覧、§5.1 の表を、`02_architecture.md` の 3.8 節のとおりに書き換える。簡易な進め方の行は変えない。
    -   [x] 用語集の「軽い側の役割」の行のコマンドを `/mkplan`・`/runplan` にする。
    -   [x] 書き換えた文と表の行を、`pr-boundaries.md` と、書き換えた後の各コマンドの定義と照合して読む。
-   **完了基準:**
    -   `make doc-guard` が通ること。

#### ステップ 1-7: ADR の食い違いの記述を除き、ADR-0042・ADR-0013 を訂正する（F-006）

-   **変更対象ファイル:**
    -   `docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md`、`docs/dev/adr/0050-fable-partial-review.md`、`docs/dev/adr/0042-implementation-model-tiers.md`、`docs/dev/adr/0013-review-setup.md`
-   **作業内容:**
    -   [x] ADR-0059 の決定の「食い違い」の項目を除き、仕様の所在の文に共有手順 `_lib/pr-boundaries.md` へのリンクを足す（AC-19）。
    -   [x] ADR-0050 の決定 1 の「食い違い」の項目と、PR #1312 が決定 1 の「選んだもの」に足した「。廃止まで残る `/mkplan2` を含む」を除く（AC-20）。ほかは変えない。
    -   [x] ADR-0042 の「決定」の手順の所在で、`mkplan2.md` をコマンドの定義の一覧から除き、`_lib/pr-boundaries.md` を `_lib/high-review.md` と並ぶ共有手順として挙げる（AC-21、`02_architecture.md` の 3.2 節）。
    -   [x] ADR-0013 の決定 3（「PR を開く前の 1 回」）と結果（「受け入れた危険」）から `/mkplan2` を除く（AC-21）。「経緯」は変えない。
    -   [x] 4 つの直しは編集上の訂正なので、このコミットのメッセージに、ADR ごとに訂正の行（`Editorial correction: `）を書く（`docs/dev/conventions/adr.md` の「Editorial corrections」）。
-   **完了基準:**
    -   `internal/devguard` の `TestADRRecords` と `TestInstructionDocPaths` が通ること。

#### ステップ 1-8: 一時スクリプトと差分の記録で確かめる（F-001〜F-006）

-   **変更対象ファイル:**
    -   `docs/tasks/0150_retire_mkplan2/_checks/moved_text.sh`（新規）、`docs/tasks/0150_retire_mkplan2/_checks/mkplan2_refs.sh`（新規）
    -   `docs/tasks/0150_retire_mkplan2/03_implementation_plan.md`（7 章の記録）
-   **作業内容:**
    -   [x] `_checks/moved_text.sh` を、7.2 節の記録の枠のとおりに書き、コミットする。書き換えの組（移す元の節、移した先の節、旧い文字列、新しい文字列）は、スクリプトの中に節ごとに持ち、2.1 節の表から作る。
    -   [x] スクリプトが出力する書き換えの組のそれぞれが、2.1 節の表のどれか 1 行に当たることを確かめる。当たらない組は書き換えとして認めず、その違いを直すか、決定の変更として扱う。
    -   [x] `_checks/mkplan2_refs.sh` を、7.2 節の記録の枠のとおりに書き、コミットする。
    -   [x] 2 つのスクリプトの各確かめが、少なくとも 1 つの壊し方で落ちることを確かめ、7.2 節の壊し確認の記録に書く。
    -   [x] 2 つのスクリプトを走らせ、PR を作る前の分の実行の記録を書く（`moved_text.sh` は「Script record (AC-01, AC-02, AC-03, AC-11)」、`mkplan2_refs.sh` は 7.2 節）。
    -   [x] 7.3 節の差分の記録を、`requirements_process.md` の「Fixed commands」のコマンドで書く。
    -   [x] グリーンゲート（`make test && make lint`）を走らせ、通ることを確かめる。
    -   [ ] PR を作るとき、PR の説明に、マージの直前に 2 つの一時スクリプトを走らせ直すこと（3.1 節の M2 の手順）を書く。
-   **完了基準:**
    -   グリーンゲートが通り、2 つのスクリプトが通り、7 章の記録がそろっていること。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1（フェーズ 1 の完了）:** 共有手順ができ、`/mkplan2` が消え、参照・ガイド・用語集・ADR・`chief` のテストとコメントがそろい、グリーンゲートと 2 つの一時スクリプトが通り、7 章の記録が書かれ、PR を作れる状態。
-   **M2（マージの直前）:** PR のレビューが終わった後、2 つの一時スクリプトをマージする head で走らせ直し、実行の記録を書いた状態。手順は次のとおりである。
    1.  `/runpr` のマージの質問で「マージしない」を選んで止める。
    2.  `git fetch origin main` をし、`origin/main` が PR の head の祖先でなければ `/mergemain` で取り込む。このときの `origin/main` のコミット ID を控える。
    3.  PR の head のブランチで、作業ツリーに変更がなく、head が `origin` の同じブランチと一致することを確かめてから、2 つのスクリプトを走らせる。両方が通ったときだけ、マージの直前の分の実行の記録（手順 2 で控えた `origin/main` のコミット ID を含める）を、ステップ 1-8 と同じ場所に書いてコミットし、push する。通らなければ、ここでは直さない。直すことを PR のレビューのスレッドに書き、`/runpr`（`/fixpr`）で直してから、手順 1 に戻る。スクリプトそのものを直したときは、`requirements_process.md` の「Temporary script record」の「Rewriting」のとおり、壊し確認をやり直し、記録を書き直す。
    4.  `/runpr` を走らせ直す。マージの質問でマージすると答える直前に、`git fetch origin main` をし、`origin/main` が手順 2 で控えたコミット ID のままであることと、PR の head が手順 3 で記録をコミットした head のままであることを確かめる。どちらかが違えば、マージせずに手順 1 に戻る。

    `/runplan` は、PR の説明に、この走らせ直しがまだ残っていることを書く（ステップ 1-8）。

### 3.2. PR 構成

この計画は 1 つのフェーズなので、PR マーカーは置かず、フェーズ 1 を終えたときに 1 つの PR を作る。

**実装モデル要件**: standard+high-review

**判定理由**: 人の判断で引き上げた（字面の条件は当てはまらない）。ステップ 1-1 の手順の文の移し替えとステップ 1-8 の diff のスクリプトは、軽いモデルでは、規則の文の小さな書き換えが起きたり、何も比べずに通るスクリプトができたりしやすい。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **恒久的なテスト（`test`）:** `cmd/chief/docs_test.go` の `TestMarkerFormsCarryAutoSend` と `TestMarkerFormsCarryModelRequirement` を、新しい節から形を読むように直す（AC-05）。読む節の目印を壊すと落ちることを、ステップ 1-4 で確かめる。ほかのテスト（`TestSkillsMatchCommands`・`TestInstructionDocPaths`・`TestCrossCheckKindTable`・`TestADRRecords`）は、変えずに通る。
-   **一時スクリプト:** 移した文の一致（`_checks/moved_text.sh`、`diff`）と `mkplan2` の残り（`_checks/mkplan2_refs.sh`、`test`）を確かめる（7.2 節）。PR を作る前とマージの直前に走らせる（1.4 節）。
-   **記録した差分の読み取り（`diff`）:** `mkplan.md`・`_lib/simple-process.md`・`runplan.md`・AC-07 に挙げた箇所・`review_system.md`・`internal/chief/reset.go` と変更したファイル全体の一覧・4 つの ADR と ADR-0055 の差分を記録し、PR のレビューで読む（7.3 節）。`/runplan` が PR を作る前に、`/runpr` が PRE_MERGE で確かめ直す。
-   **PR のレビューで読む（`manual`）:** 文の中身を定める AC と、共有手順の新しく書く手順（ブランチの用意、`make doc-guard`、引き渡しの報告、走らせるモデルの案内）を読む（7 章）。
-   **新しいテスト:** 足さない。テストを消すこともない。

## 5. リスク管理 (Risk Management)

-   **技術的リスク 1（移し替えの誤り）:** 移す文が、対応表にない形で変わるおそれがある。
    -   緩和策: 2.1 節の対応表を書き換えの唯一の根拠にし、`_checks/moved_text.sh` で、表を当てた後に違いが残らないことを確かめる。PR を開く前に上位モデルのレビューを走らせる（3.2 節）。
-   **技術的リスク 2（進行中のタスクとの衝突）:** 同じファイルを変える進行中のタスク（0151 のローカルの CLI レビュー、0152 のクロスチェックの状態の確かめなど）が先にマージされ、`mkplan2` を含む文や、移す元の文を変えるおそれがある。
    -   緩和策: PR を開く前とマージの前に `origin/main` をマージで取り込み、`mkplan2` の当たりと移した文の一致を、一時スクリプトで確かめ直す。移す元の文が `main` で変わったときは、変わった後の文を移す。
-   **技術的リスク 3（途中のコミットでテストが落ちる）:** ステップ 1-2〜1-6 の途中で、`cmd/chief` と `TestInstructionDocPaths` が落ちる。
    -   緩和策: 落ちてよい範囲を各ステップの完了基準に書き、ステップ 1-8 でグリーンゲートを確かめる。PR の head ではすべてが通る。
-   **スケジュールリスク:** 1 本の PR で終わるので、特別な余裕は要らない。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] フェーズ 1 の完了（ステップ 1-1〜1-8）
-   [x] `make test && make lint` が通ること
-   [x] 2 つの一時スクリプトの壊し確認の記録と、PR を作る前の実行の記録を書いたこと
-   [x] 7.3 節の差分の記録を書き、確かめ直したこと
-   [x] PR を作成した: https://github.com/isseis/yt2column/pull/1318
-   [ ] マージの直前に 2 つの一時スクリプトを走らせ直し、実行の記録を書いたこと
-   [x] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

### 7.1. AC と検証の対応

| AC | 種別 | 検証の対象と方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `diff` | `_checks/moved_text.sh`（7.2 節）が、マージベースの `mkplan2.md` の steps 4〜9 とチェックリストと、PR の head の `pr-boundaries.md` の対応する節を、2.1 節の表を当てて比べる。出力と 2 つのコミット ID は、表の後の「Script record (AC-01, AC-02, AC-03, AC-11)」に、実行ごとに分けて残す | 1-1、1-8 |
| AC-02 | `diff`、`test`、`manual` | 値の定義が変わらずに移ったことは `_checks/moved_text.sh`（「Script record (AC-01, AC-02, AC-03, AC-11)」）。定義の唯一の場所だと述べる文が `docs/tasks/` の外で `pr-boundaries.md` の「Designing the PR boundaries」に 1 つだけあることは `_checks/mkplan2_refs.sh`。その文を除いて写した定義がないことは、AC-07 の差分の記録の `_context.md` の部分と、AC-04 の差分の記録（`_lib/simple-process.md`）を読む（`02_architecture.md` の 7 章）。文の中身は PR のレビューで読む | 1-1、1-2、1-8 |
| AC-03 | `diff`、`manual` | AC-03 の差分の記録（`mkplan.md`）。フェーズが 1 つのときの書き方が変わらずに移ったことは `_checks/moved_text.sh`。書き換えた文は PR のレビューで読む | 1-1、1-2、1-8 |
| AC-04 | `diff`、`manual` | AC-04 の差分の記録（`_lib/simple-process.md`）。書き換えた文は PR のレビューで読む | 1-2、1-8 |
| AC-05 | `test` | `cmd/chief/docs_test.go::TestMarkerFormsCarryAutoSend`、`cmd/chief/docs_test.go::TestMarkerFormsCarryModelRequirement`（`make doc-guard`）。`mkplan2.md` を読まないことは `_checks/mkplan2_refs.sh` | 1-4、1-8 |
| AC-06 | `test` | `internal/devguard/skills_docs_test.go::TestSkillsMatchCommands`（`make doc-guard`）。2 つのパスが PR の head にないことは `_checks/mkplan2_refs.sh` | 1-5、1-8 |
| AC-07 | `diff`、`manual` | AC-07 の差分の記録（5 つのファイル）。差分が `mkplan2` を除く書き換えに限ることを PR のレビューで読む | 1-2、1-3、1-8 |
| AC-08 | `diff`、`manual` | AC-07 の差分の記録で、「The PR kind」の表と `crosscheck.md` の値の一覧から `mkplan2` が除かれ、表にない値で止まる文（`crosscheck.md` の引数の確かめと `_lib/cross-check-review.md` の「The PR kind」の後の文）が差分にないことを読む。止まり方の文は PR のレビューで読む | 1-3、1-8 |
| AC-09 | `diff`、`manual` | AC-07 の差分の記録の `_lib/task-pr-handoff.md` の Part A step 3 の部分を読む | 1-3、1-8 |
| AC-10 | `diff`、`manual` | AC-03 の差分の記録の step 3 の部分。止まり方の文は PR のレビューで読む | 1-2、1-8 |
| AC-11 | `diff`、`manual` | 移した手順（3.3.1 項の手順 1・3・4・6・8・9）と読むもの（`mkplan2.md` の冒頭の読み込み）は `_checks/moved_text.sh`。新しく書く手順（2・10・11）、手順の順序、走らせるモデルの案内、`main` と detached `HEAD` でコミットしないことは、PR のレビューで読む | 1-1、1-8 |
| AC-12 | `diff`、`manual` | AC-12 の差分の記録（`runplan.md`）で、止まる判定が変わらず報告の文だけが変わることを読む。報告の文は PR のレビューで読む | 1-2、1-8 |
| AC-13 | `manual`、`test` | 「Review Flow」と変更履歴の項目の文を PR のレビューで読む。`/mkplan2` を挙げないことは `_checks/mkplan2_refs.sh` | 1-6、1-8 |
| AC-14 | `manual`、`test` | `CLAUDE.md` の一覧と段落を PR のレビューで読む。`/mkplan2` を挙げないことは `_checks/mkplan2_refs.sh` | 1-6、1-8 |
| AC-15 | `diff`、`manual`、`test` | AC-15 の差分の記録（`review_system.md`）で、簡易な進め方の行に差分がないことを読む。`review_system.md` の書き換えた文と表を PR のレビューで読む。`pr-boundaries.md` へのリンクの先があることは `internal/devguard/docpaths_test.go::TestInstructionDocPaths`。`/mkplan2` と `mkplan2.md` を挙げないことは `_checks/mkplan2_refs.sh` | 1-6、1-8 |
| AC-16 | `manual`、`test` | 用語集の行を PR のレビューで読む。`/mkplan2` を挙げないことは `_checks/mkplan2_refs.sh` | 1-6、1-8 |
| AC-17 | `diff` | AC-17 の差分の記録。変更したファイル全体の一覧で、`internal/chief` の非テストのコードで変わるのが `reset.go` だけで、`internal/decide` に差分がないこと（プロトコル番号を宣言するファイルも変わらないこと）を読む。`reset.go` の差分がコメントだけであることを、そのパスの差分で読む | 1-4、1-8 |
| AC-18 | `test` | `_checks/mkplan2_refs.sh`（7.2 節） | 1-8 |
| AC-19 | `diff`、`test`、`manual` | AC-19 の差分の記録（ADR-0059）。`TestADRRecords` が ADR の構造と索引を確かめる。訂正の行がコミットメッセージと PR の説明にあることは PR のレビューで読む。issue #1284 の本文が ADR-0059 を挙げることは、PR のレビューで issue を開いて読む | 1-7、1-8 |
| AC-20 | `diff`、`manual` | AC-20 の差分の記録（ADR-0050）で、実装の PR の差分が食い違いの記述と決定 1 の「。廃止まで残る `/mkplan2` を含む」の削除に限ることを読む。決定 1・4 の一覧、「採らなかった案」、経緯は要件定義書の PR（#1287）で直した。訂正の行は PR のレビューで読む | 1-7、1-8 |
| AC-21 | `diff`、`manual` | AC-21 の差分の記録（ADR-0042・ADR-0013・ADR-0055）。ADR-0013 の「経緯」と ADR-0055 のパスの差分が空であることを読む。訂正の行は PR のレビューで読む | 1-7、1-8 |

Script record (AC-01, AC-02, AC-03, AC-11): `_checks/moved_text.sh` の実行ごとの記録（`/runplan` とマージの直前の実行者が書く）。各実行の記録は、その時点（PR を作る前、マージの直前）を書いた行で始める。

PR を作る前（確かめた内容: `607d52fca08a69d0371b18b8d9a4328fd84d6581`、マージベース: `226aabc55243de223a1f6d3ae11190672bc2c153`）:

````text
Merge-base: 226aabc55243de223a1f6d3ae11190672bc2c153
HEAD: 607d52fca08a69d0371b18b8d9a4328fd84d6581

[Check 1] Designing the PR boundaries (mkplan2.md steps 4-8 -> pr-boundaries.md)
  rewrite (1x): 4. Analyse the implementation steps  ==>  1. Analyse the implementation steps
  rewrite (1x): 5. If reordering is needed  ==>  2. If reordering is needed
  rewrite (1x): 6. Insert `### PR-N   ==>  3. Insert `### PR-N
  rewrite (1x): 7. Add or update a `### 3.2 PR 構成`  ==>  4. Add or update a `### 3.2 PR 構成`
  rewrite (1x): 8. Update §6 (checklist  ==>  5. Update §6 (checklist
  rewrite (2x): **Model requirement** principle in step 4  ==>  **Model requirement** principle in step 1
  rewrite (1x): **Auto-send** principle in step 4  ==>  **Auto-send** principle in step 1
PASS: Designing the PR boundaries

[Check 2] Writing the PR structure of a single-phase plan (mkplan.md step 8.5 -> pr-boundaries.md)
  rewrite (1x): (no other place: `/runplan` reads the value only from there) instead:  ==>  (no other place: `/runplan` reads the value only from there):
  rewrite (1x): `mkplan2.md` step 4, "Model requirement", says  ==>  "Designing the PR boundaries", step 1, "Model requirement", says
PASS: Writing the PR structure of a single-phase plan

[Check 3] Reviewing the PR boundaries (mkplan2.md step 9 + checklist -> pr-boundaries.md)
  rewrite (1x): 9. Run the critical-review subagent procedure  ==>  Run the critical-review subagent procedure
PASS: Reviewing the PR boundaries

[Check 4] Adding PR boundaries to an approved plan (mkplan2.md preamble + steps 1,2,3,8.5,9.5,10 -> preamble + steps 1,3,4,6,8,9)
  rewrite (1x): value this command names  ==>  value this procedure names
  rewrite (1x): operation this command and its shared procedures  ==>  operation this procedure and its shared procedures
  rewrite (1x): 2. Read `03_implementation_plan.md`  ==>  3. Read `03_implementation_plan.md`
  rewrite (1x): 3. Read `02_architecture.md`  ==>  4. Read `02_architecture.md`
  rewrite (1x): 8.5. Set the plan's status back to  ==>  6. Set the plan's status back to
  rewrite (1x): 9.5. Run the Japanese prose-quality pass  ==>  8. Run the Japanese prose-quality pass
  rewrite (1x): after step 9's Critical and Major issues  ==>  after step 7's Critical and Major issues
  rewrite (1x): the Japanese text this command adds  ==>  the Japanese text this procedure adds
  rewrite (1x): 10. Commit the fixes from steps 9 and 9.5  ==>  9. Commit the fixes from steps 7 and 8
PASS: Adding PR boundaries to an approved plan

ALL CHECKS PASSED
````

**M2 のマージの直前の実行は行っていない。** 8 章の成功基準のうち「2 つの一時スクリプトが、PR を作る前とマージの直前に通っていること」のマージの直前の実行は未達であり、6 章の該当項目も未完了のままである。以下の記録は、マージ後にマージコミット `b6b5b2638e8a35751c3708dd7dcd00f249b14a42` で再実行した結果であり、マージ直前の記録の代わりではない。

マージの後（M2 の再実行。確かめた内容: `b6b5b2638e8a35751c3708dd7dcd00f249b14a42`、マージベース: `d55b92eb4b89df9a83258ff5177d83dbe98e8580`）:

````text
Merge-base: d55b92eb4b89df9a83258ff5177d83dbe98e8580
HEAD: b6b5b2638e8a35751c3708dd7dcd00f249b14a42

[Check 1] Designing the PR boundaries (mkplan2.md steps 4-8 -> pr-boundaries.md)
  rewrite (1x): 4. Analyse the implementation steps  ==>  1. Analyse the implementation steps
  rewrite (1x): 5. If reordering is needed  ==>  2. If reordering is needed
  rewrite (1x): 6. Insert `### PR-N   ==>  3. Insert `### PR-N
  rewrite (1x): 7. Add or update a `### 3.2 PR 構成`  ==>  4. Add or update a `### 3.2 PR 構成`
  rewrite (1x): 8. Update §6 (checklist  ==>  5. Update §6 (checklist
  rewrite (2x): **Model requirement** principle in step 4  ==>  **Model requirement** principle in step 1
  rewrite (1x): **Auto-send** principle in step 4  ==>  **Auto-send** principle in step 1
PASS: Designing the PR boundaries

[Check 2] Writing the PR structure of a single-phase plan (mkplan.md step 8.5 -> pr-boundaries.md)
  rewrite (1x): (no other place: `/runplan` reads the value only from there) instead:  ==>  (no other place: `/runplan` reads the value only from there):
  rewrite (1x): `mkplan2.md` step 4, "Model requirement", says  ==>  "Designing the PR boundaries", step 1, "Model requirement", says
PASS: Writing the PR structure of a single-phase plan

[Check 3] Reviewing the PR boundaries (mkplan2.md step 9 + checklist -> pr-boundaries.md)
  rewrite (1x): 9. Run the critical-review subagent procedure  ==>  Run the critical-review subagent procedure
PASS: Reviewing the PR boundaries

[Check 4] Adding PR boundaries to an approved plan (mkplan2.md preamble + steps 1,2,3,8.5,9.5,10 -> preamble + steps 1,3,4,6,8,9)
  rewrite (1x): value this command names  ==>  value this procedure names
  rewrite (1x): operation this command and its shared procedures  ==>  operation this procedure and its shared procedures
  rewrite (1x): 2. Read `03_implementation_plan.md`  ==>  3. Read `03_implementation_plan.md`
  rewrite (1x): 3. Read `02_architecture.md`  ==>  4. Read `02_architecture.md`
  rewrite (1x): 8.5. Set the plan's status back to  ==>  6. Set the plan's status back to
  rewrite (1x): 9.5. Run the Japanese prose-quality pass  ==>  8. Run the Japanese prose-quality pass
  rewrite (1x): after step 9's Critical and Major issues  ==>  after step 7's Critical and Major issues
  rewrite (1x): the Japanese text this command adds  ==>  the Japanese text this procedure adds
  rewrite (1x): 10. Commit the fixes from steps 9 and 9.5  ==>  9. Commit the fixes from steps 7 and 8
PASS: Adding PR boundaries to an approved plan

ALL CHECKS PASSED
````

### 7.2. 一時スクリプトの記録

#### `_checks/moved_text.sh`

-   **スクリプト:** `docs/tasks/0150_retire_mkplan2/_checks/moved_text.sh`（shell）。マージベースの `mkplan2.md` と `mkplan.md` の step 8.5 から、移す文を取り出す。2.1 節の表の書き換えを当て、2.1 節の「比べる単位」で正規化し、PR の head の `pr-boundaries.md` の対応する節と比べて、残る違いがないことを確かめる。当てた書き換えの組は、節ごとに出力する。承認済みの計画書の節の前文は、`mkplan2.md` の冒頭の読み込み（`:6-8` の文と `:14-17` の段落。`02_architecture.md` の 3.3 節の表）と比べる。前文のうち、走らせるセッションのモデルの案内は新しく書くので比べない。表にない違いや、読めない入力（節や手順が見つからない、取り出した文が空）では、通ったと報告しない。検証する AC: AC-01、AC-02（値の定義）、AC-03（3 つ目の項目）、AC-11（移した手順）。
-   **確かめ:** 設計と挿入の節、フェーズが 1 つの計画書の節、レビューの節とチェックリスト、承認済みの計画書の節から移した手順。各確かめは、少なくとも 1 つの壊し方で落ちる。
-   **実行の予定:** (1) PR を作る前（ステップ 1-8、`/runplan`）。(2) マージの直前（PR のレビューが終わった後、人か、人が指示したエージェント）。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** コミット `607d52fca08a69d0371b18b8d9a4328fd84d6581` に対して実施し、各壊し方で終了コード `1` で落ちることを確かめて元に戻した。
    -   設計と挿入の節: `.claude/commands/_lib/pr-boundaries.md` の `## Designing the PR boundaries` の `Prefer more, smaller PRs` を `Prefer fewer, smaller PRs` に変更して実行（終了コード `1`）。
    -   フェーズが 1 つの計画書の節: `## Writing the PR structure of a single-phase plan` の `the plan never has two.` を `the plan never has three.` に変更して実行（終了コード `1`）。
    -   レビューの節とチェックリスト: `## Reviewing the PR boundaries` の `not generic placeholders.` を `not generic placeholder.` に変更して実行（終了コード `1`）。
    -   承認済みの計画書の節から移した手順: `## Adding PR boundaries to an approved plan` の手順 6 の `PR 境界を加えた` を `PR 境界を追加` に変更して実行（終了コード `1`）。
-   **実行の記録:** 7.1 節の表の後の「Script record (AC-01, AC-02, AC-03, AC-11)」を指す。そこに、実行ごとに、確かめた内容のコミット ID、マージベースのコミット ID、出力（書き換えの組を含む）を、別々のコードブロックで残す。2 回目の実行は 1 回目を置き換えない。

#### `_checks/mkplan2_refs.sh`

-   **スクリプト:** `docs/tasks/0150_retire_mkplan2/_checks/mkplan2_refs.sh`（shell）。PR の head で、`git grep -n mkplan2` の当たりが AC-18 の許す場所だけにあること、`.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/` がないこと、定義の唯一の場所だと述べる文（`the only place that defines the values`）の `docs/tasks/` の外の当たりが、`pr-boundaries.md` の「Designing the PR boundaries」の中の 1 つだけであることを確かめる。検証する AC: AC-18、AC-02（補足）、AC-05・AC-06・AC-13〜AC-16 の `mkplan2` を挙げない部分。
-   **確かめ:** 許す場所の外の当たり、2 つのパスがないこと、定義の唯一の場所の文。ADR-0013・ADR-0050・ADR-0055 の当たりは、ファイルではなく AC-18 の挙げる場所で決める。ADR-0013 では「## 経緯」の節である。ADR-0050 では、「## 採らなかった案」の中の「`/mkplan2` の除外」で始まるリストの項目（見出しではない）と、「## 経緯」の節である。ADR-0055 では「背景」の節である。その節や項目が見つからなければ通さない。各確かめは、少なくとも 1 つの壊し方で落ちる。
-   **実行の予定:** (1) PR を作る前（ステップ 1-8、`/runplan`）。(2) マージの直前（PR のレビューが終わった後、人か、人が指示したエージェント）。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** コミット `607d52fca08a69d0371b18b8d9a4328fd84d6581` に対して実施し、各壊し方で終了コード `1` で落ちることを確かめて元に戻した。
    -   2 つのパスがないこと: `.claude/commands/mkplan2.md` を一時的に作成して実行（終了コード `1`）。
    -   許す場所の外の当たり: `docs/dev/adr/0013-review-setup.md` の `## 結果`（`## 経緯` の外）に `/mkplan2` を一時的に戻して実行（終了コード `1`）。
    -   定義の唯一の場所の文: `.claude/commands/_context.md` に `the only place that defines the values` を一時的に追加して実行（終了コード `1`）。
-   **実行の記録:**
    -   PR を作る前（確かめた内容: `607d52fca08a69d0371b18b8d9a4328fd84d6581`）:

````text
HEAD: 607d52fca08a69d0371b18b8d9a4328fd84d6581
PASS: removed paths absent (.claude/commands/mkplan2.md, .agents/skills/mkplan2)
PASS: all 560 mkplan2 matches are in AC-18 allowed locations
PASS: single-source statement appears once at .claude/commands/_lib/pr-boundaries.md:27 (inside Designing the PR boundaries)
ALL CHECKS PASSED
````
    -   マージの後（M2 の再実行。7.1 節の注記のとおりマージ直前の実行はない。確かめた内容: `b6b5b2638e8a35751c3708dd7dcd00f249b14a42`、マージベース: `d55b92eb4b89df9a83258ff5177d83dbe98e8580`）:

````text
HEAD: b6b5b2638e8a35751c3708dd7dcd00f249b14a42
PASS: removed paths absent (.claude/commands/mkplan2.md, .agents/skills/mkplan2)
PASS: all 614 mkplan2 matches are in AC-18 allowed locations
PASS: single-source statement appears once at .claude/commands/_lib/pr-boundaries.md:27 (inside Designing the PR boundaries)
ALL CHECKS PASSED
````

### 7.3. 差分の記録

`mkplan.md`・`_lib/simple-process.md`・`runplan.md`・AC-07 の箇所・`review_system.md`・`reset.go`・ADR の変更は、差分が小さい文書の変更なので、スクリプトを書かず、記録した差分の読み取りで確かめる。AC-02・AC-08・AC-09・AC-10 は、下の記録の該当する部分を読む。AC-17 は変わるファイルを限る AC なので、その記録には変更したファイル全体の一覧も書く。

Diff record (AC-03, AC-10):

- Compared paths: `.claude/commands/mkplan.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/.claude/commands/mkplan.md b/.claude/commands/mkplan.md
index 31d584c804f2e9a3431d38d0e40721f7bdb6178a..7ee8f8ca3743a9d89f1677ce1b09998d485c5d2b 100644
--- a/.claude/commands/mkplan.md
+++ b/.claude/commands/mkplan.md
@@ -52,7 +52,7 @@ Work in the following order.

 3. Verify that implementation planning is allowed.
 - Check the document status in `01_requirements.md` and `02_architecture.md`.
-- If `03_implementation_plan.md` already exists, stop and report: revising it goes through its PR (`/fixpr`, `/runpr`), and adding PR boundaries to an older plan is `/mkplan2`.
+- If `03_implementation_plan.md` already exists, stop and report: revising it goes through its PR (`/fixpr`, `/runpr`), and adding PR boundaries to an approved plan without them follows `_lib/pr-boundaries.md`, "Adding PR boundaries to an approved plan".
 - If either status is not `approved`, do not create `03_implementation_plan.md`.
 - In that case, stop and report that implementation planning cannot begin until both `01_requirements.md` and `02_architecture.md` are `approved`, naming which one is not.

@@ -182,7 +182,7 @@ Work in the following order.
 - [ ] The plan contains no counterfactual claims about unwritten code ("this row fails if the implementation is reverted to X", "this is the only thing that guarantees Y"). Such obligations appear as implementer tasks instead.
 - [ ] Statements about existing behavior (reachability, uniqueness, equivalence of two constructions) cite `file:line` and the commit they were verified against.
 - [ ] Every decision in the document that is major by the criterion in `CLAUDE.md`, "Design decisions (ADR)", has its ADR judgement recorded and is in this PR's ADR changes, and the `## 決定` section of each such ADR matches the document's current decision.
-- [ ] A plan with one `### フェーズ` header (this item applies only once step 8.5 has written the subsection: at step 8, before it exists, mark it N/A — N/A is not a finding; step 8.5 and `_lib/simple-process.md`, "Reviewing the three documents", apply it to the written plan) has exactly one `PR 構成` subsection under §3, ending with the three lines `**実装モデル要件**: <value>`, `**判定理由**: <one line>`, and `**自動送信**: <value>`, where the first value is one of `high`, `standard+high-review`, or `low` and the `判定理由` is written as `mkplan2.md` step 4, "Model requirement", says, and the last value is `auto` or `hold`, decided as its "Auto-send" says. A plan with two or more phases is checked by `mkplan2.md` step 9's checklist instead.
+- [ ] A plan with one `### フェーズ` header (this item applies only once step 8.5 has written the subsection: at step 8, before it exists, mark it N/A — N/A is not a finding; step 8.5 and `_lib/simple-process.md`, "Reviewing the three documents", apply it to the written plan) has exactly one `PR 構成` subsection under §3, ending with the three lines `**実装モデル要件**: <value>`, `**判定理由**: <one line>`, and `**自動送信**: <value>`, where the first value is one of `high`, `standard+high-review`, or `low` and the `判定理由` is written as `_lib/pr-boundaries.md`, "Designing the PR boundaries", step 1, "Model requirement", says, and the last value is `auto` or `hold`, decided as its "Auto-send" says. A plan with two or more phases is checked by `_lib/pr-boundaries.md`, "Reviewing the PR boundaries", "PR boundary review checklist" instead.

 **Conditional checks (apply each only when its trigger matches; mark N/A otherwise — N/A is not a finding):**
 - [ ] Integration tests touch external/long-lived state (containers, DBs, mailboxes, queues, files outside `t.TempDir`) → rerun isolation is planned: identifiers unique per run (not just per test name), and tests locate their own artifacts by a stable marker instead of assuming result length/ordering. When a unique identifier is length-limited (e.g. a 32-char mailbox name), the stable prefix is truncated first and the uniqueness suffix appended afterward, so truncation never drops the suffix.
@@ -206,21 +206,10 @@ Work in the following order.

 8.5. Design the PR boundaries, so the reviewer reviews the plan and its PR split
    in one PR. If the plan has two or more `### フェーズ` headers, follow
-   `.claude/commands/mkplan2.md` steps 4, 5, 6, 7, 8, and 9 on this draft plan
-   (its other steps — the approval check, branch, status, commit, japrose, and
-   PR steps — do not apply). With one
-   phase, there are no PR markers: `/runplan` opens the single PR when the
-   phase is done. Write one `### 3.2 PR 構成` subsection inside the `## 3.`
-   chapter (no other place: `/runplan` reads the value only from there) instead: it says
-   the work is one PR, and it ends with the three lines `**実装モデル要件**: <value>`,
-   `**判定理由**: <one line>`, and `**自動送信**: <value>`, each starting in the
-   first column, in this order, with a blank line between each two. `/runplan`
-   and `/runpr` read the model requirement, and the `chief` tool reads both values,
-   from the subsection whose heading text, without its number, is `PR 構成`. Decide the first value and write the
-   `判定理由` as `mkplan2.md` step 4, "Model requirement", says, and the last
-   value as its "Auto-send" says, applied to the
-   steps of the single phase. If the plan already has a `PR 構成` subsection, update
-   it instead; the plan never has two. Step 8 ran before this subsection existed, so check
+   `.claude/commands/_lib/pr-boundaries.md`, "Designing the PR boundaries" and
+   "Reviewing the PR boundaries", on this draft plan. With one phase, follow
+   `.claude/commands/_lib/pr-boundaries.md`, "Writing the PR structure of a
+   single-phase plan". Step 8 ran before this subsection existed, so check
    the written subsection yourself against the single-phase item of step 8's
    Technical correctness checklist and fix it before step 9.

````

Diff record (AC-04):

- Compared paths: `.claude/commands/_lib/simple-process.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/.claude/commands/_lib/simple-process.md b/.claude/commands/_lib/simple-process.md
index fc810faa403fc0783df506348bbb16648637c29c..2bf46c1e8859746daec07b045c73b73409b82eed 100644
--- a/.claude/commands/_lib/simple-process.md
+++ b/.claude/commands/_lib/simple-process.md
@@ -16,9 +16,11 @@ name instead of copying them. A calling command invokes a section by naming the
 file and the section's heading, as in `_lib/simple-process.md`, "Resuming a
 stopped run".

-**Steps of other commands this file uses.** "Writing the three documents" and
+**Steps of other commands and shared procedures this file uses.** "Writing the three documents" and
 "Reviewing the three documents" use steps of `mkreq.md`, `mkarch.md`,
-`mkplan.md`, and `mkplan2.md`, "When an excluded decision appears" uses
+`mkplan.md`, and `_lib/pr-boundaries.md` ("Designing the PR boundaries",
+"Writing the PR structure of a single-phase plan", and "Reviewing the PR
+boundaries"), "When an excluded decision appears" uses
 `runplan.md` step 5 ("Implement the selected phase group"), `fixpr.md` Phase 2
 ("Triage"), and `runpr.md` steps 3 and 4, and "Returning to the full process"
 is run from the return steps of `runpr.md` step 4 ("Confirm, record, and
@@ -157,13 +159,14 @@ open, changes no ADR's decision, and builds no new mechanism.
    "Create `02_architecture.md`"); then `03_implementation_plan.md`
    (`mkplan.md` steps 6 and 7, "Create `03_implementation_plan.md`" and "Apply
    test helper planning rules"). When the plan has two or more `### フェーズ`
-   headers, design its PR boundaries by `mkplan2.md` steps 4 to 8 ("Analyse
-   the implementation steps and design PR groupings" to "Update §6"), as
-   `mkplan.md` step 8.5 ("Design the PR boundaries") does; with one phase there
-   are no PR markers, and the plan gets the `PR 構成` subsection with the three
-   lines of the implementation model requirement, its reason, and the
-   auto-send field, as `mkplan.md` step 8.5 says. Do not run `mkplan2.md` step 9 (the PR boundary review):
-   its checklist goes to "Reviewing the three documents" below.
+   headers, design its PR boundaries by `_lib/pr-boundaries.md`, "Designing the
+   PR boundaries", as `mkplan.md` step 8.5 ("Design the PR boundaries") does;
+   with one phase there are no PR markers, and the plan gets the `PR 構成`
+   subsection with the three lines of the implementation model requirement, its
+   reason, and the auto-send field, as `_lib/pr-boundaries.md`, "Writing the PR
+   structure of a single-phase plan", says. Do not run `_lib/pr-boundaries.md`,
+   "Reviewing the PR boundaries": its checklist goes to "Reviewing the three
+   documents" below.
    Commit each document by itself, with the subject its step gives
    (`mkreq.md` step 6, `mkarch.md` step 7.5, `mkplan.md` step 7.5). Before
    each commit, make the ADR changes of that document's decisions (the work
@@ -203,7 +206,7 @@ in single-reviewer mode:
   `mkarch.md` step 8 (the critical-review procedure in panel mode); for
   `03_implementation_plan.md`, the three checklists of `mkplan.md` step 8 (the
   critical-review procedure) and, when the plan has PR markers, the PR
-  boundary review checklist of `mkplan2.md` step 9. Tell the reviewer to read
+  boundary review checklist of `_lib/pr-boundaries.md`, "Reviewing the PR boundaries". Tell the reviewer to read
   these items as follows:
   - "`01_requirements.md` is `approved`" and "`02_architecture.md` is
     `approved`" mean that the three documents are all `draft` and the process
@@ -220,9 +223,10 @@ or when the human overrode an exclusion judgment (in the first round, or by
 going on in "When an excluded decision appears"). Then, instead
 of the single review above, give each document the review of its own command:
 `mkreq.md` step 7 for `01_requirements.md`, `mkarch.md` step 8 (panel mode)
-for `02_architecture.md`, and `mkplan.md` step 8 and `mkplan2.md` step 9 for
-`03_implementation_plan.md` (`mkplan2.md` step 9 only when the plan has PR
-markers), with the same reading of the items.
+for `02_architecture.md`, and `mkplan.md` step 8 and `_lib/pr-boundaries.md`,
+"Reviewing the PR boundaries", for `03_implementation_plan.md` ("Reviewing the
+PR boundaries" only when the plan has PR markers), with the same reading of
+the items.

 Then run `japrose` on the three documents and on each ADR of the ADR changes,
 after the Critical and Major issues of the review are resolved; as a sub-step
````

Diff record (AC-02, AC-07, AC-08, AC-09):

- Compared paths: `.claude/commands/_lib/cross-check-review.md` `.claude/commands/crosscheck.md` `.claude/commands/_lib/task-pr-handoff.md` `.claude/commands/runpr.md` `.claude/commands/_context.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/.claude/commands/_context.md b/.claude/commands/_context.md
index e43652a21516ccc91469558cbd30db0fdaee504f..8859ff0f4aeeb541741d0f8bc6082cb6ec2413c3 100644
--- a/.claude/commands/_context.md
+++ b/.claude/commands/_context.md
@@ -49,7 +49,7 @@ what changes under which condition:
 | Task process record | The `Process` row of the requirements document's status table, which records whether the task takes the full process or the simple process. Its values, the states of the record, and who writes it are defined only in the requirements process guide, "Document Status Format" ("Process record"); the rules of the simple process are in its "Simple Process" section |
 | Draft issue label | `draft` — a label marks a draft issue only when its name is exactly `draft` in bytes. An open issue with that label is a draft issue: do not start a task from it. `/mkreq` stops in step 1, and the `chief` tool creates no workspace for it (`internal/chief/issue.go`). A closed issue is a closed issue whatever its labels. Removing the label makes the issue a regular issue |
 | Feature branch name | `<GitHub user name>/<slug>-<NN>`, where `<slug>` is the task directory name with each `_` replaced by `-`, and `-<NN>` is appended once: a two-digit sequence number starting at `01` (e.g. `isseis/0027-remove-context-menu-01`). `_lib/task-pr-handoff.md` Part A chooses `NN` for the commands that open a task PR, and `runpr.md` step 5 names the next branch after a merge |
-| Reviewer ping | After a task-document command (`mkreq.md`, `mkarch.md`, `mkplan.md`, `mkplan2.md`) or `runplan.md` opens its PR (`_lib/task-pr-handoff.md` Part B), notify the human reviewer with the `notify-user` operation of `_lib/harness.md` (the PR author cannot be requested as a GitHub reviewer of their own PR) and repeat the PR URL and the next action in the final report, which is the only channel when the harness has no notification tool or the notification is not sent |
+| Reviewer ping | After a task-document command (`mkreq.md`, `mkarch.md`, `mkplan.md`) or `runplan.md` opens its PR (`_lib/task-pr-handoff.md` Part B), notify the human reviewer with the `notify-user` operation of `_lib/harness.md` (the PR author cannot be requested as a GitHub reviewer of their own PR) and repeat the PR URL and the next action in the final report, which is the only channel when the harness has no notification tool or the notification is not sent |
 | PR merge method | Squash merge, run with `/mergepr`. The squash commit is the only commit of a PR that reaches `main`, so its message carries what CLAUDE.md requires commit messages to record, and every editorial correction line of the PR's commits, as `mergepr.md` says |
 | Document language | Japanese — the language of the task documents and the guides (`CLAUDE.md`, "Document language", principle (a)); instruction files and conventions are English |
 | Translation glossary | `docs/translation_glossary.md` — also the authority for the Japanese terms of a PR title and a PR description: read it before writing either, use its terms, and never use a term it marks as deprecated (旧称) or a rendering it says not to use. A term the text needs but the glossary lacks is not invented silently: name it in the final report, for the user to add to the glossary |
@@ -63,11 +63,13 @@ PR boundary markers embedded in the implementation plan use these labels:
 - Fields: `**対象ステップ**`, `**推奨タイトル**`, `**レビュー観点**`, `**実装モデル要件**`, `**判定理由**`, `**自動送信**`
 - `**推奨タイトル**`: the source `runplan.md` step 5a writes the PR title from. It is a PR title, not a squash subject (`mergepr.md` writes that at the merge); its form is in "PR title and squash subject" below
 - Implementation model requirement (`**実装モデル要件**`), in five parts:
-  1. **Values.** `high`, `standard+high-review`, and `low`. `mkplan2.md`
-     step 4, "Model requirement", assigns them (`mkplan.md` runs it as its
-     step 8.5, and `mkreq.md` runs it in the simple process; `mkplan.md` step
-     8.5 also writes the value of a single-phase plan, and `_lib/simple-process.md`,
-     "Writing the three documents", reaches it through `mkplan.md`); the meaning of
+  1. **Values.** `high`, `standard+high-review`, and `low`. `_lib/pr-boundaries.md`,
+     "Designing the PR boundaries", step 1, "Model requirement", assigns them
+     (`mkplan.md` step 8.5, `mkreq.md` in the simple process through
+     `_lib/simple-process.md`, and `_lib/pr-boundaries.md`, "Adding PR
+     boundaries to an approved plan", run that section; `_lib/pr-boundaries.md`,
+     "Writing the PR structure of a single-phase plan", writes the value of a
+     single-phase plan); the meaning of
      each value, when it applies, and how its `**判定理由**` is written are
      defined there only, not here. They are read by `runplan.md` (its
      guidance before a phase group), by `_lib/high-review.md` (entry 1, which
@@ -144,7 +146,7 @@ PR boundary markers embedded in the implementation plan use these labels:

 - Auto-send field (`**自動送信**`): whether the `chief` tool may send the
   `/runplan` that creates the PR by itself, after the previous PR's merge.
-  Its values are `auto` and `hold`; `mkplan2.md` step 4, "Auto-send",
+  Its values are `auto` and `hold`; `_lib/pr-boundaries.md`, "Designing the PR boundaries", step 1, "Auto-send",
   assigns them and says when `hold` applies. It is read from the place of
   the implementation model requirement (its part 2) by the line rule of its
   part 3: the line that starts in its first column with `**自動送信**: `,
@@ -258,13 +260,13 @@ reaches `main`, so its subject stays in English; `mergepr.md` step 2 writes it
 from the PR material and reads only the prefix from the PR title. This section
 is the one place that defines these forms: the commands refer to it by name
 instead of restating them. The one exception is the PR marker template that
-`mkplan2.md` inserts into a plan, which spells out the `推奨タイトル` form.
+`_lib/pr-boundaries.md` inserts into a plan, which spells out the `推奨タイトル` form.

 | Item | Form |
 |---|---|
 | PR title | `<type>(<scope>): <Japanese summary>`: an accepted prefix that has a `<scope>`, followed by a summary in Japanese. A PR title a command writes never uses the scope-less `<type>: ` form; that form exists only among accepted prefixes and squash subjects. The summary may contain command names, file names, and identifiers spelled as they are, without backquotes (see "Passing a title to `gh`") |
 | Accepted prefix | The prefix table below |
-| Task-document PR title | `docs(<task-id>): <Japanese summary>`, where the summary says what the documents the PR adds or changes contain. `mkreq.md`, `mkarch.md`, `mkplan.md`, and `mkplan2.md` use it through `_lib/task-pr-handoff.md` (PR_TEXT) |
+| Task-document PR title | `docs(<task-id>): <Japanese summary>`, where the summary says what the documents the PR adds or changes contain. `mkreq.md`, `mkarch.md`, and `mkplan.md` use it through `_lib/task-pr-handoff.md` (PR_TEXT) |
 | Plan PR title | The prefix is the `推奨タイトル`'s own when that value starts with an accepted prefix that has a `<scope>`, and `<type>(<task-id>): ` otherwise; the summary is in Japanese. `runplan.md` step 5a (with a PR marker) and step 8 (without one) give the procedure |
 | `推奨タイトル` | The source `runplan.md` step 5a writes the PR title from: a PR title, not a squash subject. A value written now has the form `<type>(<task-id>): <Japanese summary>`, with `<type>` from the prefix table. A value an older plan wrote in another form stays valid input for `runplan.md` step 5a, which never rewrites the plan |
 | Squash subject | `<type>(<scope>): <English summary> (#<number>)` or `<type>: <English summary> (#<number>)`, made only of printable ASCII characters. `mergepr.md` step 2 decides it and checks it as "Checking a squash subject" says |
diff --git a/.claude/commands/_lib/cross-check-review.md b/.claude/commands/_lib/cross-check-review.md
index 124414ecaa0e83e2624e9ebc57443992a60554b9..09a0c4fe24be2c4d40d7a3046c5ebb61c767a0ab 100644
--- a/.claude/commands/_lib/cross-check-review.md
+++ b/.claude/commands/_lib/cross-check-review.md
@@ -47,7 +47,7 @@ CROSS_CHECK, the input a caller passes, is these three values:

 | Input | Meaning |
 |---|---|
-| COMMAND | The name of the command whose PR this is: `mkreq`, `mkarch`, `mkplan`, `mkplan2`, or `runplan`. It decides the PR kind ("The PR kind") |
+| COMMAND | The name of the command whose PR this is: `mkreq`, `mkarch`, `mkplan`, or `runplan`. It decides the PR kind ("The PR kind") |
 | TASK_DIR | The task directory. The prior documents and the settled issues are read from it, and PLAN, its `03_implementation_plan.md`, is passed to the validity decision (the path is known even before the plan exists) |
 | SELF_REJECTED | The findings this session rejected in its earlier reviews (the self-review, the subagent reviews), each as its location and a summary in your own words; empty when there are none |

@@ -65,7 +65,6 @@ role, or a KIND.
 | `mkreq` | `heavy` | `cross-check` | `documents` |
 | `mkarch` | `heavy` | `cross-check` | `documents` |
 | `mkplan` | `light` | `cross-check-light` | `documents` |
-| `mkplan2` | `light` | `cross-check-light` | `documents` |
 | `runplan` | `light` | `cross-check-light` | `implementation` |

 `/mkreq` passes `mkreq` in the full and the simple process alike. A COMMAND
diff --git a/.claude/commands/_lib/task-pr-handoff.md b/.claude/commands/_lib/task-pr-handoff.md
index a12a95790f637a79c0317af57bc2fe7d7a63ba27..48d24553000eb685e8b80e335dd1f2d423ed0407 100644
--- a/.claude/commands/_lib/task-pr-handoff.md
+++ b/.claude/commands/_lib/task-pr-handoff.md
@@ -5,7 +5,7 @@ description: "Internal: shared branch setup and PR handoff for the commands that
 # Shared pattern: task branch and PR handoff

 The commands that produce a task PR — the task-document commands `mkreq.md`,
-`mkarch.md`, `mkplan.md`, and `mkplan2.md`, and `runplan.md` at a PR
+`mkarch.md`, and `mkplan.md`, and `runplan.md` at a PR
 checkpoint — each work on their own feature branch and end by opening the PR
 and handing it to the human reviewer. This file defines those two parts once. A
 calling command invokes them by saying "follow `_lib/task-pr-handoff.md`,
@@ -53,8 +53,8 @@ next command after the merge and never runs it (`runpr.md` steps 2, 4, and 5).
 - **CROSS_CHECK** — the `COMMAND`, `TASK_DIR`, and `SELF_REJECTED` passed to
   `_lib/cross-check-review.md` (Part B steps 1, 1.5, and 2.6), whose "The PR
   kind" table turns COMMAND into the side, the role, and KIND: for a
-  task-document command, COMMAND = its own name (`mkreq`, `mkarch`,
-  `mkplan`, or `mkplan2`), TASK_DIR, and SELF_REJECTED = the findings the
+  task-document command, COMMAND = its own name (`mkreq`, `mkarch`, or
+  `mkplan`), TASK_DIR, and SELF_REJECTED = the findings the
   calling command's self-review (and, in the simple process, its review of
   the three documents) rejected in this session, each as its location and
   your own summary (`_lib/cross-check-review.md`, "Inputs and outputs"); for
@@ -100,7 +100,7 @@ lands on, not from a stale checkout.
      `git merge --ff-only origin/main`; or
    - the calling command is `runplan.md`, the branch has commits beyond
      `origin/main`, none of them a task-document command's commit (a subject
-     starting `docs(<task-id>): draft` or a PR-boundary commit of `mkplan2.md`),
+     starting `docs(<task-id>): draft`),
      and it has no PR yet (`gh pr view <branch>` finds none): the PR group in
      progress, continued with its next phase group; or
    - the calling command is `mkreq.md`, continuing a stopped simple-process
diff --git a/.claude/commands/crosscheck.md b/.claude/commands/crosscheck.md
index 16d3e3645398ba57777d0344b3ff369ee452fdda..e2d88c532e0517c9a23b1bb4e1723592e02775c3 100644
--- a/.claude/commands/crosscheck.md
+++ b/.claude/commands/crosscheck.md
@@ -35,7 +35,7 @@ decided only by the decision tool built from `origin/main`

 - `<command>`: the command whose PR the branch is for, one of the COMMAND
   values of `_lib/cross-check-review.md`, "The PR kind" (`mkreq`, `mkarch`,
-  `mkplan`, `mkplan2`, `runplan`). That table gives the side, the role, and
+  `mkplan`, `runplan`). That table gives the side, the role, and
   KIND; this command never infers them from the branch.
 - `<task>`: the task, resolved by rule 1 of
   `docs/dev/conventions/task_identification.md`.
diff --git a/.claude/commands/runpr.md b/.claude/commands/runpr.md
index 97ac927228a81401c1da62dd390f513c823d6f9d..6ae9c1bdad0c84bd6e38c74c5378af3eaf25f12b 100644
--- a/.claude/commands/runpr.md
+++ b/.claude/commands/runpr.md
@@ -75,7 +75,7 @@ preceded by the deferred question when deferred review threads are left. This
 command shows the next command (NEXT) when there is one, and never runs it.

 This is the second half of a task PR. The command that opened it (`mkreq`,
-`mkarch`, `mkplan`, `mkplan2`, or `runplan`; `_lib/task-pr-handoff.md`)
+`mkarch`, `mkplan`, or `runplan`; `_lib/task-pr-handoff.md`)
 reviewed it locally and handed it to the human reviewer, who runs this command
 after reviewing it. It also drives a standalone change committed on the current
 branch without a task (a code change, a development-environment file), and
````

Diff record (AC-12):

- Compared paths: `.claude/commands/runplan.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/.claude/commands/runplan.md b/.claude/commands/runplan.md
index 976d51143f97481765c9a5bb71ddae0eb3b5ea2b..a876b2003674104a34d5b4911a034371b489f057 100644
--- a/.claude/commands/runplan.md
+++ b/.claude/commands/runplan.md
@@ -51,7 +51,7 @@ Work in order.
 2. Read `03_implementation_plan.md`. If the document status is not `approved`, stop and report.

 2.5. Check whether PR boundary design is needed.
-   - Count `### フェーズ` headers in the plan. If there are 2 or more and no `### PR-` sections exist, stop and report: PR boundary design is missing (the plan predates `/mkplan` designing them). Ask the user to run `/mkplan2`, which opens a PR for the reviewer, before re-running `/runplan`. Do not invoke `/mkplan2` yourself.
+   - Count `### フェーズ` headers in the plan. If there are 2 or more and no `### PR-` sections exist, stop and report: PR boundary design is missing (the plan predates `/mkplan` designing them, or was written by hand). Ask the user to add PR boundaries by following `.claude/commands/_lib/pr-boundaries.md`, "Adding PR boundaries to an approved plan", in a session running the agent and model of the `task-documents` row of `_context.md`, "Command routing", and get the plan PR approved through `/runpr` before re-running `/runplan`. Do not add PR boundaries yourself.
    - If PR markers already exist, skip this step and continue.

 3. Read `01_requirements.md`, `02_architecture.md` (both in the target task directory), and `docs/dev/conventions/test_organization.md`. Also read the task's process record from `origin/main` (after a `git fetch origin main`) by following `.claude/commands/_lib/simple-process.md`, "Reading the process record". Stop and report when the record is broken or the record and the documents disagree, as that section says.
````

Diff record (AC-15):

- Compared paths: `docs/dev/guides/review_system.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/docs/dev/guides/review_system.md b/docs/dev/guides/review_system.md
index 24beba60c5cb48867ba9db585c29044a17df98ba..d8ad5add1b9c5095f6f08b1644abcaaf3de41947 100644
--- a/docs/dev/guides/review_system.md
+++ b/docs/dev/guides/review_system.md
@@ -44,7 +44,7 @@

 ### 1.1. 文書の PR

-文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`）は、人に未決の判断を問うてから文書を書き、セルフレビューと `japrose` を経て、共通の引き渡しに入る。`/mkplan2` は廃止の予定なので、図に含めない。共通の引き渡しでは、ブランチ全体のローカルの CLI レビューとクロスチェックの部分レビューが並行して走る。その後、チェックポイントと push の直前の 2 か所で、クロスチェックの記録を確かめる。クロスチェックが見ていないコミットがあれば、そのコミットをクロスチェックで見直す（見ていないコミットのクロスチェック）。
+文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`）は、人に未決の判断を問うてから文書を書き、セルフレビューと `japrose` を経て、共通の引き渡しに入る。承認済みの計画書に PR の境界を入れる経路（[pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)）は共通の引き渡しを通らず、`/runpr` の作成の経路で PR を開く。共通の引き渡しでは、ブランチ全体のローカルの CLI レビューとクロスチェックの部分レビューが並行して走る。その後、チェックポイントと push の直前の 2 か所で、クロスチェックの記録を確かめる。クロスチェックが見ていないコミットがあれば、そのコミットをクロスチェックで見直す（見ていないコミットのクロスチェック）。

 一度で走り切れば、クロスチェックが見ていないコミットは残らない。ここでの「見た」は記録があることで、クロスチェックが走れずに「走らなかった」と記録した範囲も含む。その範囲は実際には見られないまま、PR の説明に「走らなかった」の行として載り、単独の `/crosscheck` で見直せる（2.6）。クロスチェックの記録を確かめる 3 つの判定は、記録を残さずに止まった範囲（引き継ぎなど）と、走らせ直す前にブランチに入ったコミット（人の手直し、前の実行の途中までのコミット、`main` の取り込みのマージコミット）を拾うためにある。

@@ -513,14 +513,14 @@ flowchart TD
     -   **Antigravity のハーネスの利用枠:** Gemini の利用枠と Claude の利用枠が別である。Claude の利用枠は、軽い側のクロスチェックと、利用者が Claude のモデルを選んだセッションが消費する。行ごとの書き分けは、2.7 の対応表で系統を引いて読む（Gemini の系統の行は Gemini の利用枠、Anthropic の系統の行は Claude の利用枠）。
 -   **確かめ直し:** セルフレビュー・コードのレビュー・テストのレビュー・`japrose`・README の同期の翻訳のレビューは、Critical か Major の指摘を直した後、確かめ直しのレビューを走らせる（[review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md)）。確かめ直しは、セッションが `high` の役割のモデルだと確かめられるときは `standard` の役割で走り、そうでないときはセッションのモデルで走る。ただし、役割を決めて走るレビュー（`japrose` は `standard`）は、確かめ直しも同じ役割で走る。

-### 2.2. 文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/mkplan2`、簡易な進め方）
+### 2.2. 文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`、簡易な進め方）

 | タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
 |---|---|---|---|---|---|---|---|
 | 要件定義書を書いてコミットした後（[mkreq.md](../../../.claude/commands/mkreq.md)） | 要件定義書と ADR の変更 | サブエージェント（単体） | 要件のチェックリスト（issue の網羅、AC の検証可能性、決定とその理由の記録、今の振る舞いの出典など） | 通常の進め方の `/mkreq` | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
 | 設計書を書いてコミットした後（[mkarch.md](../../../.claude/commands/mkarch.md)） | 設計書と ADR の変更 | サブエージェント 2 体のパネル（設計者と SRE、並行） | 設計者: 構造、境界、再実装、用語、Mermaid、AC との対応。SRE: 故障の扱い、安全側の倒し方、競合、運用、移行 | 毎回 | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
 | 計画書を書いてコミットした後（[mkplan.md](../../../.claude/commands/mkplan.md)） | 計画書と ADR の変更 | サブエージェント（既定は単体。危険が高いか大きい計画では、実装と検証に分けたパネル） | AC を実装と検証に漏れなく割り当てたか、再利用、テストの網羅、確かめの種類、一時スクリプトの釣り合い | 毎回 | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
-| PR の境界を設計した後（[mkplan2.md](../../../.claude/commands/mkplan2.md)） | 計画書の PR の境界 | サブエージェント（単体） | PR の大きさ、独立したビルド、危険の切り分け、実装モデル要件の値とその理由 | `/mkplan` で計画のフェーズが 2 つ以上のとき、または `/mkplan2` | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
+| PR の境界を設計した後（[pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)） | 計画書の PR の境界 | サブエージェント（単体） | PR の大きさ、独立したビルド、危険の切り分け、実装モデル要件の値とその理由 | `/mkplan` で計画のフェーズが 2 つ以上のとき、または承認済みの計画書に境界を入れるとき | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
 | 3 文書を書いてコミットした後（[simple-process.md](../../../.claude/commands/_lib/simple-process.md)） | 3 文書と ADR の変更 | サブエージェント（単体） | 3 つのコマンドのチェックリストを合わせたもの（PR の印のある計画書には PR の境界のチェックリストも）と、文書どうしの食い違い | 簡易な進め方の `/mkreq` で、危険が高くないとき | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
 | 3 文書を書いてコミットした後（[simple-process.md](../../../.claude/commands/_lib/simple-process.md)） | 3 文書のそれぞれ | 各コマンドのセルフレビューと同じ（設計書はパネル。PR の印のある計画書には PR の境界のレビューも） | 各コマンドのセルフレビューと同じ | 簡易な進め方の `/mkreq` で、危険が高いとき（`/mkplan` がパネルで見る計画か、除外の判断を人が上書きしたとき） | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
 | セルフレビューの指摘を直した後（[japrose.md](../../../.claude/commands/japrose.md)） | 書いた文書と ADR の変更 | サブエージェント | 日本語の文章の質（`japrose.md` の観点）。技術的な中身は変えない | 毎回 | `standard`（Antigravity で起動できないときはセッションのモデル） | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。Gemini を起動できずセッションのモデルで走るときは、そのモデルの提供元の利用枠） |
@@ -544,7 +544,7 @@ flowchart TD
 | タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
 |---|---|---|---|---|---|---|---|
 | セルフレビューと `japrose` の修正をコミットした後（[task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md)） | ブランチ全体 | CodeRabbit CLI | CodeRabbit の観点 | 文書のコマンドだけ（`/runplan` はフェーズグループごとに済ませている）。引き継ぎの後に走らせ直したときは走らない | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
-| 上のローカルの CLI レビューと並行（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | ブランチのうち、4 つの基準に当たる箇所（文書のコマンドでは、前の文書・ADR・同じ PR のほかの文書との食い違い） | クロスチェックのワーカー | 4 つの基準 | 文書のコマンドだけで、クロスチェックが見ていないコミットがあるとき。`/mkreq`・`/mkarch` は重い側、`/mkplan`・`/mkplan2` は軽い側 | 重い側か軽い側 | PR 作成前 | ハーネスの利用枠（重い側は Claude Code の利用枠で、Antigravity からは引き継ぐ。軽い側は Antigravity では Claude の利用枠。OpenCode ではどちらもなし（役割が走らない）） |
+| 上のローカルの CLI レビューと並行（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | ブランチのうち、4 つの基準に当たる箇所（文書のコマンドでは、前の文書・ADR・同じ PR のほかの文書との食い違い） | クロスチェックのワーカー | 4 つの基準 | 文書のコマンドだけで、クロスチェックが見ていないコミットがあるとき。`/mkreq`・`/mkarch` は重い側、`/mkplan` は軽い側 | 重い側か軽い側 | PR 作成前 | ハーネスの利用枠（重い側は Claude Code の利用枠で、Antigravity からは引き継ぐ。軽い側は Antigravity では Claude の利用枠。OpenCode ではどちらもなし（役割が走らない）） |
 | チェックポイントと push の直前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | クロスチェックが見ていないコミット | クロスチェックのワーカー（単独の部分レビュー） | 4 つの基準 | クロスチェックが見ていないコミットがあるとき | PR の種類の側（重い側か軽い側） | PR 作成前 | ハーネスの利用枠（重い側は Claude Code の利用枠で、Antigravity からは引き継ぐ。軽い側は Antigravity では Claude の利用枠。OpenCode ではなし（役割が走らない）） |
 | チェックポイントと push の直前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | 確かめていないマージコミット | 上位モデルのワーカー（merge check） | マージで入った食い違いや古い参照 | 記録は有効で、確かめていないマージコミットだけが残るとき | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode ではなし（役割が走らない）） |
 | 見ていないコミットのクロスチェックが何かを直した後（[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)） | 見ていないコミットのクロスチェックの修正 | CodeRabbit CLI | CodeRabbit の観点 | 見ていないコミットのクロスチェックが修正のコミットを作ったとき | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
@@ -597,7 +597,7 @@ flowchart TD
 -   **受け持つもの:** 作成コマンドが書いた文書（実装では、フェーズグループのコードとテスト）が、そのコマンドのチェックリストを満たすか。パネルのレビューは、2 人のレビュアーに受け持ちを分けて深く見る（設計書では設計者と SRE、計画書では実装と検証）。
 -   **見ないもの:** 日本語の文章の質（`japrose`）。セッションと違う系統の目（ローカルの CLI レビュー）。
 -   **補い合い:** 書いたセッションと同じ系統で走るので、同じ見落としをしやすい。CodeRabbit CLI は別の系統で、クロスチェックの部分レビューは別の役割と絞った範囲で、それを補う。Claude Code では、クロスチェックの部分レビューもセッションと同じ Anthropic の系統である。
--   **正本:** [review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md)、各コマンドの定義（[mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md)・[mkplan2.md](../../../.claude/commands/mkplan2.md)・[runplan.md](../../../.claude/commands/runplan.md)）、簡易な進め方の [simple-process.md](../../../.claude/commands/_lib/simple-process.md)。
+-   **正本:** [review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md)、各コマンドの定義（[mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md)・[runplan.md](../../../.claude/commands/runplan.md)）、PR の境界のレビューの [pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)、簡易な進め方の [simple-process.md](../../../.claude/commands/_lib/simple-process.md)。

 ### 3.2. `japrose`

@@ -683,7 +683,8 @@ flowchart TD

 | 正本 | 何の正本か |
 |---|---|
-| [mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md)・[mkplan2.md](../../../.claude/commands/mkplan2.md) | 文書のコマンドのセルフレビューと PR の境界のレビュー |
+| [mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md) | 文書のコマンドのセルフレビュー |
+| [pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md) | PR の境界のレビュー |
 | [simple-process.md](../../../.claude/commands/_lib/simple-process.md) | 簡易な進め方の 3 文書のレビュー |
 | [runplan.md](../../../.claude/commands/runplan.md) | フェーズグループごとのレビュー、PR の前の手順 |
 | [task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md) | 共通の引き渡し（Part B） |
````

Diff record (AC-17):

- Compared paths: `internal/chief/reset.go`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/internal/chief/reset.go b/internal/chief/reset.go
index 4f0eaebdfbd9206ad33f87d71dfdc6406f3c526f..ec414930cdebb3158a9191ccf595f879bfd8d565 100644
--- a/internal/chief/reset.go
+++ b/internal/chief/reset.go
@@ -22,7 +22,7 @@ type maker struct {
 // origin/main's documents give the task (the rules of the status table) is
 // the command that created it; a task branch whose task origin/main does not
 // have yet was opened by /mkreq. When no next command is decided (a PR of
-// /mkplan2 or of /runpr, documents that cannot be read, a route that cannot
+// /runpr, documents that cannot be read, a route that cannot
 // be read) there is no maker, so no pane is emptied.
 func prMaker(f workspaceFacts) (maker, string) {
 	if f.Docs != nil && f.Docs.Dir == "" && !f.Task.IsZero() {
````

File list:

````text
.agents/skills/mkplan2/SKILL.md
.claude/commands/_context.md
.claude/commands/_lib/cross-check-review.md
.claude/commands/_lib/pr-boundaries.md
.claude/commands/_lib/simple-process.md
.claude/commands/_lib/task-pr-handoff.md
.claude/commands/crosscheck.md
.claude/commands/mkplan.md
.claude/commands/mkplan2.md
.claude/commands/runplan.md
.claude/commands/runpr.md
CLAUDE.md
cmd/chief/docs_test.go
docs/dev/adr/0013-review-setup.md
docs/dev/adr/0042-implementation-model-tiers.md
docs/dev/adr/0050-fable-partial-review.md
docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md
docs/dev/conventions/requirements_process.md
docs/dev/guides/review_system.md
docs/tasks/0150_retire_mkplan2/01_requirements.md
docs/tasks/0150_retire_mkplan2/02_architecture.md
docs/tasks/0150_retire_mkplan2/03_implementation_plan.md
docs/tasks/0150_retire_mkplan2/_checks/mkplan2_refs.sh
docs/tasks/0150_retire_mkplan2/_checks/moved_text.sh
docs/translation_glossary.md
internal/chief/reset.go
````

Diff record (AC-19):

- Compared paths: `docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md b/docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md
index 567c380c194d9dbe1df87aae1e5a5d42cb42374e..92992b96025c0438354575d7472e5c1be90fdcc0 100644
--- a/docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md
+++ b/docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md
@@ -22,9 +22,7 @@

 PR の境界は、原則として計画書を書くとき（`/mkplan` と、簡易な進め方の `/mkreq`）に設計する。その手順は `.claude/commands/_lib/` の共有手順に置き、後から境界を入れる独立したコマンド `/mkplan2` は持たない。境界のない複数フェーズの計画書では、`/runplan` が止まり、共有手順の「承認済みの計画書に境界を入れる」節の経路を示す。

--   **食い違い:** 今の `.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/SKILL.md` は残っており、境界を設計する手順は `mkplan2.md` にある。`/runplan` は境界のない計画書で `/mkplan2` を案内する。共有手順とその「承認済みの計画書に境界を入れる」節は、まだない（共有手順のファイル名と、フェーズが 1 つのときの `PR 構成` の節の書き方の置き場所は、0150 の設計で決める）。決定に合わせるのは https://github.com/isseis/yt2column/issues/1284 である。
-
-仕様は [0150 要件定義書](../../tasks/0150_retire_mkplan2/01_requirements.md) の機能要件にある。実装の後は、手順そのものは共有手順に、値の読み方は [_context.md](../../../.claude/commands/_context.md) の「PR marker conventions」にある。
+仕様は [0150 要件定義書](../../tasks/0150_retire_mkplan2/01_requirements.md) の機能要件にある。手順そのものは共有手順 [_lib/pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md) に、値の読み方は [_context.md](../../../.claude/commands/_context.md) の「PR marker conventions」にある。

 ### 1. 後から境界を入れるコマンドを廃止する（論点 1）

````

Diff record (AC-20):

- Compared paths: `docs/dev/adr/0050-fable-partial-review.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/docs/dev/adr/0050-fable-partial-review.md b/docs/dev/adr/0050-fable-partial-review.md
index 5bc269c52480153bd070bf12be9d1128bf294105..ebdbde667c0fd059c0c994c3d63724b7bb0e0f3a 100644
--- a/docs/dev/adr/0050-fable-partial-review.md
+++ b/docs/dev/adr/0050-fable-partial-review.md
@@ -39,10 +39,9 @@ PR を開く前に、ハーネスごとに `_context.md` が定めるクロス

 ### 1. PR を開く前に、1 つの PR につき 1 回行う（PR を作成した後は決定 8）

--   **選んだもの：** タスクの PR を開くコマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）は、PR を開く前に、クロスチェックの部分レビューを行う。`/runplan` ではローカルの CLI レビューと並列に行う。タスク文書の PR（`/mkreq`・`/mkarch`・`/mkplan`。廃止まで残る `/mkplan2` を含む）ではローカルの CLI レビューを走らせないので（[ADR-0013](0013-review-setup.md) の決定 3）、部分レビューだけを行う。
+-   **選んだもの：** タスクの PR を開くコマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）は、PR を開く前に、クロスチェックの部分レビューを行う。`/runplan` ではローカルの CLI レビューと並列に行う。タスク文書の PR（`/mkreq`・`/mkarch`・`/mkplan`）ではローカルの CLI レビューを走らせないので（[ADR-0013](0013-review-setup.md) の決定 3）、部分レビューだけを行う。
 -   **理由：** PR を開く前に直せば、人のレビューは直した後の PR から始まるためである。PR を開いたときの PR レビューはない（[ADR-0013](0013-review-setup.md)）。この理由は [0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md) で改めたもので、それまでは Codex の最初の PR レビューが修正を見ることを理由にしていた。
 -   **回数：** `/runplan` でも phase group ごとではなく、PR につき 1 回とする。費用が phase group の数だけ増えるためである。
--   **食い違い:** 今のコマンドの定義（`_lib/cross-check-review.md` の「The PR kind」の表、`/crosscheck` の引数、`_lib/task-pr-handoff.md`、`runpr.md`）と `CLAUDE.md` は、廃止を決めた `/mkplan2`（[ADR-0059](0059-pr-boundary-design-in-plan-writing.md)）を、まだ PR の種類の 1 つとして扱う。決定に合わせるのは https://github.com/isseis/yt2column/issues/1284 である。
 -   **食い違い（タスク文書の PR）:** 今のコマンドの定義（`_lib/task-pr-handoff.md` の Part B step 1、`_lib/local-cli-review.md`、`_lib/cross-check-review.md`、`_lib/simple-process.md`）と `CLAUDE.md` は、タスク文書の PR でも部分レビューをローカルの CLI レビューと並列に走らせ、指摘をまとめてトリアージする。決定に合わせるのは https://github.com/isseis/yt2column/issues/1288 である。

 ### 2. 見る箇所を 4 つの基準に絞る
````

Diff record (AC-21):

- Compared paths: `docs/dev/adr/0042-implementation-model-tiers.md` `docs/dev/adr/0013-review-setup.md` `docs/dev/adr/0055-harness-independent-commands.md`
- Merge-base: `226aabc55243de223a1f6d3ae11190672bc2c153`
- Compared commit: `607d52fca08a69d0371b18b8d9a4328fd84d6581`

Path diff:

````text
diff --git a/docs/dev/adr/0013-review-setup.md b/docs/dev/adr/0013-review-setup.md
index 6b7c76f4d7be5c681e18fa593080803c8a3d55b6..711a1643f6e7611e76ee9dd14f06e391e67aed9c 100644
--- a/docs/dev/adr/0013-review-setup.md
+++ b/docs/dev/adr/0013-review-setup.md
@@ -116,7 +116,7 @@ PR レビューは CodeRabbit と Sourcery AI を手動で併用する。ロー
 ### 3. ローカルの CLI レビューは PR を開く前に 1 回とし、PR を作成した後の変更はマージの前のクロスチェックで見て、その記録も「見た」に数える（論点 3・4）

 -   **選んだもの：**
-    -   **PR を開く前の 1 回:** ローカルの CLI レビューは、PR を開く前に 1 回だけ行う。タスク文書の PR（`/mkreq`・`/mkarch`・`/mkplan`・`/mkplan2`。3 文書の PR を含む）では走らせず、PR を開く前のクロスチェックの部分レビューの指摘だけをトリアージする。PR を作成した後の変更は、ほかの PR と同じくマージの前のクロスチェックが見る。`/runplan` では PR の前の最後のフェーズグループで PR の全コミットを、単独の変更では PR を作る前にブランチ全体を見る。試行は範囲ごとに 1 回で、rate limit で失敗しても待たず、呼び直さない。PR を作る前の確かめ、クロスチェックの修正の後、通常の進め方に戻した後、`/fixpr` のラウンドの後には、ローカルの CLI レビューを走らせない。
+    -   **PR を開く前の 1 回:** ローカルの CLI レビューは、PR を開く前に 1 回だけ行う。タスク文書の PR（`/mkreq`・`/mkarch`・`/mkplan`。3 文書の PR を含む）では走らせず、PR を開く前のクロスチェックの部分レビューの指摘だけをトリアージする。PR を作成した後の変更は、ほかの PR と同じくマージの前のクロスチェックが見る。`/runplan` では PR の前の最後のフェーズグループで PR の全コミットを、単独の変更では PR を作る前にブランチ全体を見る。試行は範囲ごとに 1 回で、rate limit で失敗しても待たず、呼び直さない。PR を作る前の確かめ、クロスチェックの修正の後、通常の進め方に戻した後、`/fixpr` のラウンドの後には、ローカルの CLI レビューを走らせない。
     -   **マージの前のクロスチェック:** `/runpr` は、マージの質問の前に、エスカレーションの判定の範囲のうち「見た」と分からないコミットを、クロスチェックの部分レビューで見る（[ADR-0050](0050-fable-partial-review.md) の決定 8）。1 回の `/runpr` の実行につき多くても 1 回走らせる。このクロスチェックが修正したコミットは「見た」に数えない。`not run` になったとき（役割を起動できないハーネスを含む）は、止まらずに進み、次の `/runpr` で走らせ直す。
     -   **「見た」の範囲:** エスカレーションの判定は、ローカルの CLI レビューの見た範囲に加え、クロスチェックの部分レビューの `run` の記録の範囲を「見た」とする。PR を開く前の記録とマージの前の記録を区別しない。`not run` の記録は、理由が `no-target`（基準に当たる箇所がなく、ワーカーも指摘しなかった）のものだけを数える。重い側の PR では重い側の記録だけを数え（役割が読めない `no-target` の記録は数えない）、PR の種類が分からないときは重い側とする。`/runpr` が書く記帳の行（承認の Document Status の行と変更履歴の承認の行、PR 番号の書き込み、計画書の PR の進み具合のチェックボックス。`Process` の行は含まない）だけのコミットは問わない。ローカルの CLI レビューが `not run` と記録した範囲も、クロスチェックの `run` の記録の範囲に入っていれば「見た」とする。
     -   **`origin/main` の取り込み:** `origin/main` を取り込む merge commit のうち、tree が git の計算する merge の結果と同じもので、PR が参照する ADR・タスク文書・コマンドの定義を `main` の側で変えていないものは、「見たか」を問うコミットに数えない。手で衝突を解いたか変更を足したもの、PR が参照する文書を `main` の側で変えたもの、確かめられないもの（親が 2 つで第 2 親が `origin/main` にある形でないもの、git の計算が失敗したもの）は「見た」と分からないものとし、マージの前のクロスチェックが見る。見るのは、それぞれ merge の結果との違い、PR を開く前の merge check の `main-reference` と同じ箇所、PR の全体である。その後に書いた記録の範囲に入れば「見た」とする。取り込む前に書いた記録は、取り込んだ後も数える。
@@ -336,7 +336,7 @@ PR レビューは CodeRabbit と Sourcery AI を手動で併用し、ローカ
     -   補う仕組みは、[#1057](https://github.com/isseis/yt2column/issues/1057) の並走の結果を見てから、別のタスクで決める（[0118 要件定義書](../../tasks/0118_codex_removal/01_requirements.md)「要件定義の際に決めたこと（2026-11-20）」）。
 -   CodeRabbit CLI が失敗した範囲は、実装したハーネスのモデルとは別系統の CLI レビューを一度も受けずにマージされうる。その範囲は PR の説明に示し、利用者は手動の PR レビューを選べる（同上）。その範囲がクロスチェックの部分レビューの `run` の記録の範囲に入っていれば、エスカレーションの判定は「見た」とする。クロスチェックは自分の 4 つの基準に当たる箇所だけを見るが、それでも PR レビューは勧めない（エスカレーションの基準 4 に当たる変更を除く。[0151 要件定義書](../../tasks/0151_local_cli_review_per_pr/01_requirements.md)「要件定義の際に決めたこと（2026-12-02）」）。
 -   PR を開く前のローカルの CLI レビューの後にできるコミットと、PR を作成した後の変更は、別系統の CLI レビューを受けずにマージされうる。Claude Code では、それらを見るクロスチェックの部分レビューも、修正を書いたセッションと同じ Anthropic の系統である。修正が場合分けを取りこぼしたものは、クロスチェックの 4 つの基準に当たらないので、見落としうる。PR を開く前のローカルの CLI レビューの後にできるコミットは PR の説明の未レビュー一覧に、PR を作成した後の変更はマージの質問の要約に示し、利用者は手動の PR レビューを選べる。OpenCode で走る `/runpr` と、重い側の PR を Antigravity で走らせる `/runpr` では、マージの前のクロスチェックが `not run` になり、それらのコミットは見ていないまま残る（OpenCode ではエスカレーションの判定も走らないので、マージの質問は PR レビューを勧める。Antigravity ではエスカレーションの判定が走り、基準 1・2・3・5 に当たる変更では PR レビューを勧める）。git の自動の結果と同じ取り込みの merge commit のうち、PR が参照する文書を `main` の側で変えていないものは、どのレビューも見ない（[0151 要件定義書](../../tasks/0151_local_cli_review_per_pr/01_requirements.md)「要件定義の際に決めたこと（2026-12-02）」）。
--   タスク文書の PR は、ハーネスと別の系統の CLI レビューを受けずにマージされうる。Claude Code では、PR を開く前とマージの前のクロスチェックの部分レビューも、文書を書いたセッションと同じ Anthropic の系統であり、4 つの基準に当たらない誤りや、CLI だけが見つける文書の Major は見落としうる。`/mkplan` と `/mkplan2` の PR では、クロスチェックは軽い側で、文書を書いたセッションと同じモデルになりうる。PR を開く前のクロスチェックが `not run`（理由が `no-target` のものを除く）になると、PR はセッション自身のレビュー（セルフレビューと `japrose`）だけで開かれる。`make doc-guard` の直しなどでタスク文書の PR に入ったコード（Go のテスト、コマンドの定義、`CLAUDE.md`）も、CLI は見ない。`/runpr` を OpenCode で走らせると、マージの前のクロスチェックも `not run` になる。クロスチェックの `run` の記録が範囲を覆えば、エスカレーションの判定は基準 4 に当たる変更を除いて PR レビューを勧めず、利用者がマージの質問で手動の PR レビューを選ぶ（[0151 要件定義書](../../tasks/0151_local_cli_review_per_pr/01_requirements.md)「要件定義の際に決めたこと（2026-12-03）」）。
+-   タスク文書の PR は、ハーネスと別の系統の CLI レビューを受けずにマージされうる。Claude Code では、PR を開く前とマージの前のクロスチェックの部分レビューも、文書を書いたセッションと同じ Anthropic の系統であり、4 つの基準に当たらない誤りや、CLI だけが見つける文書の Major は見落としうる。`/mkplan` の PR では、クロスチェックは軽い側で、文書を書いたセッションと同じモデルになりうる。PR を開く前のクロスチェックが `not run`（理由が `no-target` のものを除く）になると、PR はセッション自身のレビュー（セルフレビューと `japrose`）だけで開かれる。`make doc-guard` の直しなどでタスク文書の PR に入ったコード（Go のテスト、コマンドの定義、`CLAUDE.md`）も、CLI は見ない。`/runpr` を OpenCode で走らせると、マージの前のクロスチェックも `not run` になる。クロスチェックの `run` の記録が範囲を覆えば、エスカレーションの判定は基準 4 に当たる変更を除いて PR レビューを勧めず、利用者がマージの質問で手動の PR レビューを選ぶ（[0151 要件定義書](../../tasks/0151_local_cli_review_per_pr/01_requirements.md)「要件定義の際に決めたこと（2026-12-03）」）。
 -   見たかどうかは、ローカルの CLI レビューかクロスチェックの部分レビューがその範囲をレビューしたかどうかだけで決める。次の 2 つの危険は、どちらも受け入れる（[0098 設計書](../../tasks/0098_fable_partial_review/02_architecture.md) 1.2 の決定 14、5.2）。
     -   `unclear`（要確認）や `deferred`（先送り）の指摘が残っていても、ほかの基準にだけ当たる変更では PR レビューを推奨しないことがある。
     -   見た範囲の記録の行（クロスチェックの `run` の記録を含む）はレビューを受ける側のセッションが書くので、レビューしていない範囲を形の正しい行で書けば、推奨されずに済んでしまう。
diff --git a/docs/dev/adr/0042-implementation-model-tiers.md b/docs/dev/adr/0042-implementation-model-tiers.md
index 130097d8bde851f8e3b60624fbfe2a99d6b1bcdd..d0b13b8934a442d6538fe8fa39d720869df2780f 100644
--- a/docs/dev/adr/0042-implementation-model-tiers.md
+++ b/docs/dev/adr/0042-implementation-model-tiers.md
@@ -25,7 +25,7 @@ PR を開いたときの PR レビューはなく、PR レビューは利用者

 実装モデル要件の値をモデル固有名から役割名（`high`・`standard+high-review`・`low`）へ改め、ハーネスごとの実モデルとの対応を `_context.md` に集約し、上位モデルで実装した記録がない commit を含む `high`・`standard+high-review` の PR では開く前にハーネスの `high` 役割モデルで上位モデルのレビューを行う。PR を開いた後のレビューの指摘の直しも、実装モデル要件の区分に合わせたモデルで行い、直しには上位モデルのレビューをかけない。上位モデルのレビューの直しは、PR を開く前のローカルの CLI レビューにかけず、マージの前のクロスチェックの部分レビューが見る。

-仕様は [0081 要件定義書](../../tasks/0081_implementation_model_choice/01_requirements.md)、[0081 設計書](../../tasks/0081_implementation_model_choice/02_architecture.md)、[0120 要件定義書](../../tasks/0120_harness_independent_commands/01_requirements.md) の F-003・F-004・F-008、[0143 要件定義書](../../tasks/0143_fixpr_routing/01_requirements.md) の F-001・F-005・F-006、および値・読み替え・ハーネス別のモデル対応表を定める [_context.md](../../../.claude/commands/_context.md) が持つ。手順はコマンドの定義（`mkplan2.md`・`mkplan.md`・`runplan.md`・`runpr.md`・`weakreview.md`・`fixpr.md`）と `.claude/commands/_lib/` の上位モデルのレビューの共有手順（[_lib/high-review.md](../../../.claude/commands/_lib/high-review.md)）およびハーネスのアダプタ（[ADR-0055](0055-harness-independent-commands.md)）が持つ。
+仕様は [0081 要件定義書](../../tasks/0081_implementation_model_choice/01_requirements.md)、[0081 設計書](../../tasks/0081_implementation_model_choice/02_architecture.md)、[0120 要件定義書](../../tasks/0120_harness_independent_commands/01_requirements.md) の F-003・F-004・F-008、[0143 要件定義書](../../tasks/0143_fixpr_routing/01_requirements.md) の F-001・F-005・F-006、および値・読み替え・ハーネス別のモデル対応表を定める [_context.md](../../../.claude/commands/_context.md) が持つ。手順はコマンドの定義（`mkplan.md`・`runplan.md`・`runpr.md`・`weakreview.md`・`fixpr.md`）と `.claude/commands/_lib/` の共有手順（[_lib/pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)・[_lib/high-review.md](../../../.claude/commands/_lib/high-review.md)）およびハーネスのアダプタ（[ADR-0055](0055-harness-independent-commands.md)）が持つ。

 ### 1. 実装モデル要件の値と読み替え

````

## 8. 成功基準 (Success Criteria)

-   7 章のすべての AC の検証が済んでいること。
-   グリーンゲート（`make test && make lint`）が通ること。
-   2 つの一時スクリプトが、PR を作る前とマージの直前に通っていること。

## 9. 次のステップ (Next Steps)

-   マージの後、issue #1284 を閉じる（`/runpr` が最後の計画書の PR の後に案内する）。

## 変更履歴

-   2026-12-03 承認（isseis、#1307）
-   2026-12-03 セッション中の再承認：PR #1312 が ADR-0013 と ADR-0050 に足した /mkplan2 の扱い（ステップ 1-7・AC-18・AC-20・AC-21・7.2・7.3 の更新）（isseis、#1318）
