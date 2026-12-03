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
    -   [ ] `mkplan.md` の step 3、step 8 のチェックリストのフェーズが 1 つのときの項目、step 8.5 を、`02_architecture.md` の 3.4 節のとおりに書き換える。冒頭の段落は変えない。
    -   [ ] `_lib/simple-process.md` の冒頭の段落、「Writing the three documents」の step 2、「Reviewing the three documents」の CRITERIA と危険が高いときのレビューを、`02_architecture.md` の 3.5 節のとおりに書き換える。
    -   [ ] `runplan.md` の step 2.5 の報告の文を、`02_architecture.md` の 3.6 節のとおりに書き換える。止まる判定は変えない。
    -   [ ] `_context.md` の Reviewer ping の行、「PR marker conventions」の part 1、「Auto-send field」、「PR title and squash subject」の前文と「Task-document PR title」の行を、`02_architecture.md` の 3.7 節のとおりに書き換える。
-   **完了基準:**
    -   `make doc-guard` が、`cmd/chief` の `TestMarkerFormsCarryAutoSend` と `TestMarkerFormsCarryModelRequirement`（この 2 つはステップ 1-4 で直す）を除いて通ること。

#### ステップ 1-3: PR の種類から `mkplan2` を除く（F-002）

-   **変更対象ファイル:**
    -   `.claude/commands/_lib/cross-check-review.md`、`.claude/commands/crosscheck.md`、`.claude/commands/_lib/task-pr-handoff.md`、`.claude/commands/runpr.md`
-   **作業内容:**
    -   [ ] `_lib/cross-check-review.md` の COMMAND の値の行と「The PR kind」の表から `mkplan2` を除く。
    -   [ ] `crosscheck.md` の `<command>` の値の一覧から `mkplan2` を除く。
    -   [ ] `_lib/task-pr-handoff.md` の冒頭の呼び出し元の一覧、CROSS_CHECK の COMMAND の値、Part A step 3 の `/runplan` の条件から `mkplan2` を除く（AC-09）。
    -   [ ] `runpr.md` の冒頭の呼び出し元の一覧から `mkplan2` を除く。
    -   [ ] 4 つのファイルの差分が、`mkplan2` を除く書き換えだけであることを、`git diff` を読んで確かめる（AC-07）。
-   **完了基準:**
    -   `make test` のうち `internal/devscripts` の `TestCrossCheckKindTable` が通ること。

#### ステップ 1-4: `chief` のテストとコメントを直す（F-001・F-004）

-   **変更対象ファイル:**
    -   `cmd/chief/docs_test.go`、`internal/chief/reset.go`
-   **作業内容:**
    -   [ ] `markerForm` を、`pr-boundaries.md` の `## Designing the PR boundaries` 節を `doctestutil.SectionOutsideBlocks` で取り出し、PR マーカーを挿入する手順の始まりの文に続く最初のコードブロック（閉じているもの）を読むように直す（`02_architecture.md` の 3.9 節）。
    -   [ ] `singleForm` を、`## Writing the PR structure of a single-phase plan` 節を同じく取り出し、今と同じ方法でコードスパンから節を組み立てるように直す。
    -   [ ] 2 つのテスト、および `numberedHeading`・`markerForm`・`singleForm` のコメントと失敗時のメッセージにある `mkplan2.md step 6` と `mkplan.md step 8.5` を、新しい節の名前に書き換える。確かめる中身は変えない。
    -   [ ] 読む節の見出しと、手順の始まりの文の目印を、それぞれ一時的に壊して、2 つのテストが落ちることを確かめ、元に戻す。確かめたことをコミットメッセージに書く。
    -   [ ] `internal/chief/reset.go` の `prMaker` のコメントから「/mkplan2 or of」を除く（`02_architecture.md` の 3.9 節）。コメントのほかは変えない。
    -   [ ] `make fmt` を走らせる。
-   **完了基準:**
    -   `go test -tags test ./cmd/chief/ ./internal/chief/` が通ること。

#### ステップ 1-5: `/mkplan2` のコマンドの定義と入口を消す（F-002）

-   **変更対象ファイル:**
    -   `.claude/commands/mkplan2.md`（削除）、`.agents/skills/mkplan2/`（ディレクトリごと削除）
-   **作業内容:**
    -   [ ] `.claude/commands/mkplan2.md` を消す。
    -   [ ] `.agents/skills/mkplan2/` を消す。
-   **完了基準:**
    -   `internal/devguard` の `TestSkillsMatchCommands` が通ること（`TestInstructionDocPaths` は、`review_system.md` のリンクが残るので、ステップ 1-6 まで落ちてよい）。

#### ステップ 1-6: `CLAUDE.md`・規約・ガイド・用語集を直す（F-003・F-004）

-   **変更対象ファイル:**
    -   `CLAUDE.md`、`docs/dev/conventions/requirements_process.md`、`docs/dev/guides/review_system.md`、`docs/translation_glossary.md`
-   **作業内容:**
    -   [ ] `CLAUDE.md` の `/mkplan2 <task>` の行を消し、`/crosscheck` の行、タスクの PR を作るコマンドの段落、軽い側の一覧から `/mkplan2` と `mkplan2` を除く（`02_architecture.md` の 3.8 節）。
    -   [ ] `requirements_process.md` の「Review Flow」の段落と、変更履歴の PR 番号の項目の例を、`02_architecture.md` の 3.8 節のとおりに書き換える。
    -   [ ] `review_system.md` の図の前の文、§2.2 の見出しと PR の境界のレビューの行、§2.4 のクロスチェックの行、§3.1 の正本の一覧、§5.1 の表を、`02_architecture.md` の 3.8 節のとおりに書き換える。簡易な進め方の行は変えない。
    -   [ ] 用語集の「軽い側の役割」の行のコマンドを `/mkplan`・`/runplan` にする。
    -   [ ] 書き換えた文と表の行を、`pr-boundaries.md` と、書き換えた後の各コマンドの定義と照合して読む。
-   **完了基準:**
    -   `make doc-guard` が通ること。

#### ステップ 1-7: ADR の食い違いの記述を除き、ADR-0042・ADR-0013 を訂正する（F-006）

-   **変更対象ファイル:**
    -   `docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md`、`docs/dev/adr/0050-fable-partial-review.md`、`docs/dev/adr/0042-implementation-model-tiers.md`、`docs/dev/adr/0013-review-setup.md`
-   **作業内容:**
    -   [ ] ADR-0059 の決定の「食い違い」の項目を除き、仕様の所在の文に共有手順 `_lib/pr-boundaries.md` へのリンクを足す（AC-19）。
    -   [ ] ADR-0050 の決定 1 の「食い違い」の項目と、PR #1312 が決定 1 の「選んだもの」に足した「。廃止まで残る `/mkplan2` を含む」を除く（AC-20）。ほかは変えない。
    -   [ ] ADR-0042 の「決定」の手順の所在で、`mkplan2.md` をコマンドの定義の一覧から除き、`_lib/pr-boundaries.md` を `_lib/high-review.md` と並ぶ共有手順として挙げる（AC-21、`02_architecture.md` の 3.2 節）。
    -   [ ] ADR-0013 の決定 3（「PR を開く前の 1 回」）と結果（「受け入れた危険」）から `/mkplan2` を除く（AC-21）。「経緯」は変えない。
    -   [ ] 4 つの直しは編集上の訂正なので、このコミットのメッセージに、ADR ごとに訂正の行（`Editorial correction: `）を書く（`docs/dev/conventions/adr.md` の「Editorial corrections」）。
-   **完了基準:**
    -   `internal/devguard` の `TestADRRecords` と `TestInstructionDocPaths` が通ること。

#### ステップ 1-8: 一時スクリプトと差分の記録で確かめる（F-001〜F-006）

-   **変更対象ファイル:**
    -   `docs/tasks/0150_retire_mkplan2/_checks/moved_text.sh`（新規）、`docs/tasks/0150_retire_mkplan2/_checks/mkplan2_refs.sh`（新規）
    -   `docs/tasks/0150_retire_mkplan2/03_implementation_plan.md`（7 章の記録）
-   **作業内容:**
    -   [ ] `_checks/moved_text.sh` を、7.2 節の記録の枠のとおりに書き、コミットする。書き換えの組（移す元の節、移した先の節、旧い文字列、新しい文字列）は、スクリプトの中に節ごとに持ち、2.1 節の表から作る。
    -   [ ] スクリプトが出力する書き換えの組のそれぞれが、2.1 節の表のどれか 1 行に当たることを確かめる。当たらない組は書き換えとして認めず、その違いを直すか、決定の変更として扱う。
    -   [ ] `_checks/mkplan2_refs.sh` を、7.2 節の記録の枠のとおりに書き、コミットする。
    -   [ ] 2 つのスクリプトの各確かめが、少なくとも 1 つの壊し方で落ちることを確かめ、7.2 節の壊し確認の記録に書く。
    -   [ ] 2 つのスクリプトを走らせ、PR を作る前の分の実行の記録を書く（`moved_text.sh` は「Script record (AC-01, AC-02, AC-03, AC-11)」、`mkplan2_refs.sh` は 7.2 節）。
    -   [ ] 7.3 節の差分の記録を、`requirements_process.md` の「Fixed commands」のコマンドで書く。
    -   [ ] グリーンゲート（`make test && make lint`）を走らせ、通ることを確かめる。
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
-   **記録した差分の読み取り（`diff`）:** `mkplan.md`・`_lib/simple-process.md`・`runplan.md`・AC-07 に挙げた箇所・`review_system.md`・`internal/chief/reset.go` と変更したファイル全体の一覧・3 つの ADR と ADR-0055 の差分を記録し、PR のレビューで読む（7.3 節）。`/runplan` が PR を作る前に、`/runpr` が PRE_MERGE で確かめ直す。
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

-   [ ] フェーズ 1 の完了（ステップ 1-1〜1-8）
-   [ ] `make test && make lint` が通ること
-   [ ] 2 つの一時スクリプトの壊し確認の記録と、PR を作る前の実行の記録を書いたこと
-   [ ] 7.3 節の差分の記録を書き、確かめ直したこと
-   [ ] PR を作成した
-   [ ] マージの直前に 2 つの一時スクリプトを走らせ直し、実行の記録を書いたこと
-   [ ] PR がマージされた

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

### 7.2. 一時スクリプトの記録

#### `_checks/moved_text.sh`

-   **スクリプト:** `docs/tasks/0150_retire_mkplan2/_checks/moved_text.sh`（shell）。マージベースの `mkplan2.md` と `mkplan.md` の step 8.5 から、移す文を取り出す。2.1 節の表の書き換えを当て、2.1 節の「比べる単位」で正規化し、PR の head の `pr-boundaries.md` の対応する節と比べて、残る違いがないことを確かめる。当てた書き換えの組は、節ごとに出力する。承認済みの計画書の節の前文は、`mkplan2.md` の冒頭の読み込み（`:6-8` の文と `:14-17` の段落。`02_architecture.md` の 3.3 節の表）と比べる。前文のうち、走らせるセッションのモデルの案内は新しく書くので比べない。表にない違いや、読めない入力（節や手順が見つからない、取り出した文が空）では、通ったと報告しない。検証する AC: AC-01、AC-02（値の定義）、AC-03（3 つ目の項目）、AC-11（移した手順）。
-   **確かめ:** 設計と挿入の節、フェーズが 1 つの計画書の節、レビューの節とチェックリスト、承認済みの計画書の節から移した手順。各確かめは、少なくとも 1 つの壊し方で落ちる。
-   **実行の予定:** (1) PR を作る前（ステップ 1-8、`/runplan`）。(2) マージの直前（PR のレビューが終わった後、人か、人が指示したエージェント）。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** `/runplan` がステップ 1-8 で、この項目の下に書く。
-   **実行の記録:** 7.1 節の表の後の「Script record (AC-01, AC-02, AC-03, AC-11)」を指す。そこに、実行ごとに、確かめた内容のコミット ID、マージベースのコミット ID、出力（書き換えの組を含む）を、別々のコードブロックで残す。2 回目の実行は 1 回目を置き換えない。

#### `_checks/mkplan2_refs.sh`

-   **スクリプト:** `docs/tasks/0150_retire_mkplan2/_checks/mkplan2_refs.sh`（shell）。PR の head で、`git grep -n mkplan2` の当たりが AC-18 の許す場所だけにあること、`.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/` がないこと、定義の唯一の場所だと述べる文（`the only place that defines the values`）の `docs/tasks/` の外の当たりが、`pr-boundaries.md` の「Designing the PR boundaries」の中の 1 つだけであることを確かめる。検証する AC: AC-18、AC-02（補足）、AC-05・AC-06・AC-13〜AC-16 の `mkplan2` を挙げない部分。
-   **確かめ:** 許す場所の外の当たり、2 つのパスがないこと、定義の唯一の場所の文。ADR-0013・ADR-0050・ADR-0055 の当たりは、ファイルではなく AC-18 の挙げる場所で決める。ADR-0013 では「## 経緯」の節である。ADR-0050 では、「## 採らなかった案」の中の「`/mkplan2` の除外」で始まるリストの項目（見出しではない）と、「## 経緯」の節である。ADR-0055 では「背景」の節である。その節や項目が見つからなければ通さない。各確かめは、少なくとも 1 つの壊し方で落ちる。
-   **実行の予定:** (1) PR を作る前（ステップ 1-8、`/runplan`）。(2) マージの直前（PR のレビューが終わった後、人か、人が指示したエージェント）。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** `/runplan` がステップ 1-8 で、この項目の下に書く。
-   **実行の記録:** 実行ごとに、確かめた内容のコミット ID と出力を、この項目の下に別々のコードブロックで残す。

### 7.3. 差分の記録

`mkplan.md`・`_lib/simple-process.md`・`runplan.md`・AC-07 の箇所・`review_system.md`・`reset.go`・ADR の変更は、差分が小さい文書の変更なので、スクリプトを書かず、記録した差分の読み取りで確かめる。AC-02・AC-08・AC-09・AC-10 は、下の記録の該当する部分を読む。AC-17 は変わるファイルを限る AC なので、その記録には変更したファイル全体の一覧も書く。

Diff record (AC-03, AC-10):

- Compared paths: `.claude/commands/mkplan.md`

Diff record (AC-04):

- Compared paths: `.claude/commands/_lib/simple-process.md`

Diff record (AC-02, AC-07, AC-08, AC-09):

- Compared paths: `.claude/commands/_lib/cross-check-review.md` `.claude/commands/crosscheck.md` `.claude/commands/_lib/task-pr-handoff.md` `.claude/commands/runpr.md` `.claude/commands/_context.md`

Diff record (AC-12):

- Compared paths: `.claude/commands/runplan.md`

Diff record (AC-15):

- Compared paths: `docs/dev/guides/review_system.md`

Diff record (AC-17):

- Compared paths: `internal/chief/reset.go`

Diff record (AC-19):

- Compared paths: `docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md`

Diff record (AC-20):

- Compared paths: `docs/dev/adr/0050-fable-partial-review.md`

Diff record (AC-21):

- Compared paths: `docs/dev/adr/0042-implementation-model-tiers.md` `docs/dev/adr/0013-review-setup.md` `docs/dev/adr/0055-harness-independent-commands.md`

## 8. 成功基準 (Success Criteria)

-   7 章のすべての AC の検証が済んでいること。
-   グリーンゲート（`make test && make lint`）が通ること。
-   2 つの一時スクリプトが、PR を作る前とマージの直前に通っていること。

## 9. 次のステップ (Next Steps)

-   マージの後、issue #1284 を閉じる（`/runpr` が最後の計画書の PR の後に案内する）。

## 変更履歴

-   2026-12-03 承認（isseis、#1307）
-   2026-12-03 セッション中の再承認：PR #1312 が ADR-0013 と ADR-0050 に足した /mkplan2 の扱い（ステップ 1-7・AC-18・AC-20・AC-21・7.2・7.3 の更新）（isseis、#未記入）
