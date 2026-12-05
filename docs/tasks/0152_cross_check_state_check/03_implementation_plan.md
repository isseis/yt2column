# 実装計画書：クロスチェックの状態チェックを Go で書き直し、fixprguard の比べる処理とまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-04 |
| Reviewer | isseis |
| Comments | - |

---

## 1. 実装概要

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次の 3 つを実装する。

1. `fixprguard` と状態チェックが共有するパッケージ `internal/gitstate` を作り、`fixprguard` の `info`・hooks・監視の一覧・エントリの記録をそこに移す（設計書 3.1・3.3）。
2. `decide` の新しいサブコマンド `worktree-state` を作る（設計書 3.2・4 章）。
3. 状態チェックを使う手順の文書を、bash のブロックからこのサブコマンドの呼び出しに書き換える（設計書 3.5）。

本書の用語（状態チェックのサブコマンド・ハッシュの 11 行・共有のパッケージ・エントリの記録・出口・固定したコミット）と記号（F-NNN・AC-NN・H-NN）は、設計書の冒頭のとおりである。

### 1.2 実装方針

-   **PR の分け方:** 設計書 8 章の 2 つの PR のうち、ツールの PR（設計書の PR-1）を、本書では PR-1〜PR-3 の 3 つに分ける。手順の PR（設計書の PR-2）は、本書の PR-4 である。設計書と本書の PR 番号は、次のとおり対応する。設計書の決定 12 など、設計書が「PR-2」と書く箇所は本書の PR-4 を、設計書 3.3・3.6・3.7・7 章が「PR-1」と書く箇所は、内容に応じて本書の PR-1〜PR-3 を指す。

    | 本書 | 設計書 | 中身 |
    |---|---|---|
    | PR-1 | PR-1 の 8 章 1.1・1.4 の一部 | 共有のパッケージを作り、`fixprguard` の関数とテストを移す（振る舞いを変えない） |
    | PR-2 | PR-1 の 8 章 1.2・1.4 の一部・1.6 | エントリの記録を F-001 に合わせ、`info` を 5 つのファイルにし、基準値を `v4` にする |
    | PR-3 | PR-1 の 8 章 1.3〜1.5 | `worktree-state` を足し、起動スクリプトと規約の文書を合わせ、時間を測る |
    | PR-4 | PR-2 | 手順の文書を書き換え、シェル版のテストを消す |

-   **ツールと手順の順序:** PR-4 は、PR-3 が `main` に入った後に始める（`docs/dev/conventions/dev_tools.md` の Rule 4、要件書 4.4 節）。PR-3 が入ってから PR-4 が入るまでは、手順はシェル版のブロックを使い続ける。
-   **設計の詳細は設計書を参照する:** 型・関数の形は設計書 3.1.2、記録の規則は 3.1.3〜3.1.5、パートの求め方は 3.2.2〜3.2.6、失敗の分類と標準エラーの文は 4 章のとおりとし、本書では繰り返さない。名前は設計書の例を使うが、実装で変えてよい（設計書 3.1.2）。名前を変えたときは、本書の該当箇所も同じ commit で直す。
-   **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは足さない。
-   **テストの名前:** 7.1 の表の検証の列は、テストを置くファイルで書いてある。`/runplan` は、各 PR を作る前に、その PR の行を `path::TestName` の形に直す。

### 1.3 既存コード調査結果（基準コミット `e6b95b98`）

`origin/main`（`e6b95b985c9d83af69a5d414d14469be3204775e`）で確かめた。設計書が行番号を確かめた `cafd2735` から、本書で扱う `internal/fixprguard`・`internal/decide`・`internal/cmdrunner`・`internal/devscripts`・`cmd/fixprguard`・起動スクリプト・`docs/dev/conventions/` には差分がない（`git diff --stat cafd2735 e6b95b98` は `internal/chief` と `CLAUDE.md` の別の節だけを挙げた）。そのため、設計書の `file:line` はそのまま使える。

-   **移す関数と、`internal/fixprguard` の中の呼び出し元**（`rg` で確かめた。テストを除く）:
    -   `locateGitDirs`（`gitstate.go:189`）: `CheckState`（`:587`）・`Baseline`（`:774`）と `WriteBeginRecord`（`ignored.go:671`）。`WorktreeDir` の `joinName`・`resolveLocation`（`workdir.go:34`・`:44`）を使う。`fixprguard` は `CurrentDir()`（`"."`）で呼ぶので、`gitstate.Locate` は `"."` のような相対の最上位も今と同じ結果で受け付ける必要がある。`gitDirsDigest`（`:280`）は `filepath.Abs` で絶対パスにしてから記録するので、記録は呼び方によらない。
    -   `openRegular`（`gitstate.go:233`）: `readSmallFile`（`:258`）、`fileSHA256`（`:418`）、`write.go:29`、`changes.go:383`、`worktree.go:553`、`ignored.go:596`。`OpenRegularFile`（`:254`）は `cmd/fixprguard/main.go:725` が使う。`openRegular` の `//nolint:gosec` の理由（`:238`）は `fixprguard` に固有の文なので、共有のパッケージでは書き直す。
    -   `writeField`（`threads.go:431`）: `threads.go:412`〜`:427`、`changes.go:99`〜`:102`、`ignored.go:508`・`:509`、`gitstate.go` の記録の関数。`internal/coveragecompare/output.go` にも同じ名前の別の関数があるが、別のパッケージで、このタスクでは変えない。
    -   `gitDirsDigest`・`digestPathType`（`gitstate.go:280`・`:388`）: `fileDigests`（`:501`）から。`infoDigest`・`hooksDigest`・`digestEntry`・`digestPath`・`fileSHA256`（`:299`〜`:428`）: `fileDigests` と `hooksState`（`:550`）から。
    -   監視の一覧（`ignored.go:43`〜`:167`）: `isWatched` は `selectTargets`・`walkIgnoredDir` など（`ignored.go:380`・`:483`）、`foldEqual` は `checkTopDirGitNames`（`:411`・`:448`）、`settingsLocalPath`（`:167`）は `selectTargets`。`goBuildInputSuffixes` は `scope.go:60` で定義され、`ignored.go:62`・`scope.go:90`・`:148` が使う。`WatchListPatterns`（`ignored.go:71`）は `cmd/fixprguard/docs_test.go:644` と `ignored_test.go:158` が使う。
    -   `parseIgnoredListing`・`validListedPath`（`ignored.go:327`〜`:362`）: `scanTargets`（`:298`）。
    -   `validOID`（`gitstate.go:140`）: `ParseBaseline`（`:113`）、`headState`（`:643`）、`commitObject`（`:676`・`:681`）、`remoteOID`（`:740`）、`worktree.go:593`・`:632`。
    -   `nextConfigEntry`・`indexNameEnd`・`splitConfigName`（`configlist.go:63`・`:90`・`:101`）: `configListDigest`（`configlist.go:29`）。
-   **移すテスト:** 移す関数を直接呼ぶテストは、`internal/fixprguard/ignored_test.go` の `TestIsWatched`（`:31`）・`TestFoldEqual`（`:132`）・`TestWatchListPatternsMatch`（`:156`）・`TestParseIgnoredListing`（`:263`）と、`TestWatchListPatternsMatch` だけが使う補助 `watchSamplePath`（`:190`）である。`TestIsWatched` の表には、KELVIN SIGN の行が `go.wor\u212a`（`:102`）の 1 つだけあり、AC-26 が挙げる `maKefile` の行はない。`internal/fixprguard/gitstate_test.go` には `locateGitDirs` などを直接呼ぶテストはなく、`TestBaselineDetectsChange`（`:87`）などが `Baseline` を通して確かめている。設計書 3.7 の「直接呼ぶテストは移す」は、これらには当たらない。`changes_test.go:194` の `openRegular` の FIFO のテストは、`fixprguard` に残す薄い包みを確かめるので残す。`configlist_test.go` の 2 つのテストは `configListDigest` を通して確かめるので残し、項目の分け方の単体テストを共有のパッケージに新しく書く。
-   **AC-25 の既存のテスト:** `TestGitNotLaunchedAfterConfigChange`（`gitstate_test.go:378`）と `TestConfigFileTypeCheckedBeforeGit`（`:419`）が、`fixprguard` の runner を通る git を数えている。`CheckState` は `info` を `config --list` より先に比べる（`gitstate.go:592`〜`:604`）。共有のパッケージが自分で git を起動すると、この runner には見えない。
-   **`decide` の git:** `internal/decide/git.go:46` の `gitEnv` は設定のスコープを無効にする。`newGitClient`（`:69`）は `MaxOutput: 0` で、`StderrIsFailure`・`ProcessGroup` を使わない。状態チェックは、どちらも使わず、自分の git の実行の経路を持つ（設計書の決定 4・7・9）。`isHex40`（`git.go:29`）は 40 桁だけを受け付ける。`internal/decide/decide.go` は、パッケージのコメント（`:9`）と `Run` のコメント（`:46`〜`:47`）の 2 か所に「ファイルを書かない」と書いている。
-   **`cmdrunner`:** `GitHardening`（`internal/cmdrunner/git.go:19`）は `--no-pager`・`--no-replace-objects` と 6 つの `-c` を返す。`cmdrunner` のほかに 8 つのパッケージ（`chief`・`ciskip`・`coveragecompare`・`decide`・`fixprguard`・`mergepr`・`numreserve`・`testsplit`）が使い、`cmdrunner` のテストは `TestGitHardeningReturnsFreshSlice`（`git_test.go:27`）だけである。`Options` の `MaxOutput` は標準出力と標準エラーの両方に掛かる（`runner.go:38`〜`:57`）。
-   **テストの補助:** `internal/decide/test_helpers.go` の `repoFixture`（`newRepoFixture`）が、`HOME` と `TMPDIR` を分けた一時リポジトリを作る。その git は `GIT_CONFIG_NOSYSTEM=1` で走る（`:68`）が、`worktree-state` はシステムの設定も読む（設計書の決定 4）。`internal/fixprguard/test_helpers_git.go` の `requireNonRoot`（`:427`）は、root で走ると飛ばさずに失敗させる。どちらも公開しない補助で、ほかのパッケージからは使えない。
-   **依存の検査:** `internal/godepstest` の `Check`（`godepstest.go:306`）は、必須の依存があることと禁じた依存がないことだけを確かめる。標準ライブラリのほかに依存がないことは、`List` の結果の `CheckNonStandardExact`（`:282`）で確かめる。`internal/godepstest/godepstest_test.go` の `TestCheckNonStandardExact`（`:120`）は、`./internal/decide` の標準でない依存を 6 つのパッケージに固定しているので、`decide` が `internal/gitstate` を import すると失敗する。
-   **パッケージの一覧:** `internal/pipeline/pipeline_test.go` の `TestPackageReferenceListsPackages`（`:633`）は、Go のソースを持つパッケージに `package_reference.md` の行がないと失敗する。`package_reference.md` の `internal/cmdrunner` の行（`:103`）は、公開する名前を挙げている。
-   **ガイドの参照:** `docs/dev/guides/fixprguard_guide.md:569` は、監視の一覧の定義の場所として `internal/fixprguard/ignored.go` を挙げている。
-   **起動スクリプトのテスト:** `internal/devscripts/decide_launcher_test.go` の `TestDecideLauncherOfflineAndStdlibOnly`（`:270`）が `EXTRACT_PATHS` と `./cmd/decide` の依存を照合する。`TestDecideLauncherRealDecide`（`:226`）は本物の `decide` を起動スクリプトから呼び、`TestDecideLauncherExitCodes`（`:826`）は終了コード 2・3 を確かめる。`decide_test.go` には `TestRunRejectsProtocolFlag`（`:12`）しかなく、サブコマンドの分岐のテストはない。
-   **基準値の版:** `v3` は、`internal/fixprguard/gitstate.go:32`、`cmd/fixprguard/main_test.go:32`・`:380`・`:381`、`cmd/fixprguard/test_helpers.go:549`、`docs/dev/guides/fixprguard_guide.md` の `v3....` の 7 か所（`:159`・`:177`・`:178`・`:201`・`:215`・`:225`・`:715`）にある。ガイドの `v3....` を照合する文書のテストはない（`cmd/fixprguard/docs_test.go`）。`:715` の `token='v3....'` は、利用者が本物の基準値に置き換えて走らせる例である。
-   **手順の文書:** 状態をとる bash のブロックは、`.claude/commands/_lib/cross-check-review.md:817` から始まる「The state check」のブロックだけである（`.claude/commands` の bash のブロックを読んで確かめた）。`rg -n -i 'state check|state-check' .claude/commands` は、設計書 3.5.3 の文書のほかに `_lib/local-cli-review.md:155` を挙げた。そこは節を名前で指すだけで、ブロックを前提にする語句はない。
-   **シェル版のテスト:** `internal/devscripts/cross_check_state_docs_test.go` の補助（`crossCheckStateParts`・`crossCheckStatePartsIn`・`crossCheckStateBlock`）はこのファイルの中だけで使われ、`gitfixture_helpers_test.go:166` の `gitFixture.runScript` も、このファイル（`:29`）だけが呼ぶ。`crossCheckReviewPath` は `review_records_test.go:55` にあり、ほかのテストも使うので残る。`docs/dev/conventions/package_reference.md:146` の `internal/devscripts` の行は、このテストを挙げている。
-   **dead code:** `make deadcode` はテストも根に含めて調べる。PR-1・PR-2 で足す共有のパッケージの関数は、その PR の `fixprguard` かテストから呼ばれる必要がある。`worktree-state` だけが使う関数（`ParseConfigList` の値だけの形、`Entry` の問い合わせ）は、PR-3 で足す。
-   **型による強制:** 設計書は、`Dirs`・`Entry`・`ConfigItem` を、公開しない欄を持つ型にし、零値を不正とする列挙型（`InfoFile`・`Kind`・`ConfigListForm`・`LocateReason`）で選ぶ（設計書 3.1.2）。`internal/gitstate` は葉のパッケージで、外のパッケージは欄を書けない。本書は、パッケージの中の組み立ての経路を列挙するガードを足さず、この形をとる。

### 1.4 計画の際に決めたこと（2026-12-03）

1.  **ツールの PR の分け方（人に尋ねて決めた）:** 1.2 の表のとおり分ける。
    -   **理由:** 設計書の PR-1 は、関数の移動・`fixprguard` の振る舞いの変更・新しいサブコマンドを 1 つの PR に含み、レビューの量が多い。振る舞いを変えない移動を先に入れると、PR-2 の差分は振る舞いの変化だけになる。どの分け方でも、ツールと手順を別の PR にする規則（Rule 4）は保たれる。
    -   **要件書との関係:** 要件書 4.4 節の「PR の順序」は、`fixprguard` の変更を状態チェックのサブコマンドと同じ先の PR で行うとする。この分け方は、その先の PR を PR-1〜PR-3 の 3 つにする点で、要件書の文と異なる。4.4 節の目的（ツールを手順より先に `main` に入れること）は変わらない。PR-2 から PR-4 までの間も、手順はシェル版のブロックを使い続け、Rule 4 は保たれる。本書の承認で、この違いを承認する。
    -   **ADR:** なし。PR の分け方はこのタスクの中で閉じる。
2.  **`CLAUDE.md` の「Declare, don't infer」の例外の書き分け（人に尋ねて決めた）:** `internal/gitstate` が内容で選ぶこと（監視の一覧の当てはめ、無視されたファイルの一覧の形、設定の一覧の項目の名前、`.git` と `commondir` のファイルの形）は、新しい例外として PR-1 で書く。`worktree-state` が読む git の出力（`ls-files -v` の印、無視されたファイルの一覧の末尾の `/`、`symbolic-ref` の ref の名前）と、たどるときに名前で選ぶこと（`.git`、`.claude/worktrees/`）は、既存の決定のツールの例外の範囲に PR-3 で足す。
    -   **理由:** 共有のパッケージは `fixprguard` も使うので、決定のツールの例外の中に書くと範囲を誤って示す。今の `fixprguard` の監視の一覧の当てはめを対象にする例外もないので、移すときに書く。
    -   **ADR:** なし。`CLAUDE.md` の規則の本文の範囲の書き足しで、判断の仕組みは変えない。
3.  **git の選択肢の組み立て方（人に尋ねて決めた）:** `internal/cmdrunner` に、`GitHardening` から `--no-replace-objects` を除いた選択肢を返す関数を足し、`GitHardening` はその関数の結果に `--no-replace-objects` を加えて返す形にする。状態チェックは、新しい関数の結果に、助言を止める 2 つの `-c`（設計書の決定 7）を加えて使う。
    -   **理由:** `GitHardening()` の結果から文字列を見て要素を除くと、内容で振る舞いを選ぶことになる。`decide` に別の一覧を書くと、`GitHardening` に選択肢が足されたときにずれる。
    -   **ADR:** なし。設計書の決定 4 が計画に任せた組み立て方である。
4.  **Antigravity の時間の上限と止め方の確認（人に尋ねて決めた）:** PR-4 の `/runplan` の前に、人が Antigravity のセッションで、`run_command` にコマンドの時間の上限をかける方法と、上限を過ぎたコマンドを止める方法を確かめる。PR-4 の `/runplan` は、始めにその結果を人に尋ねて 7.3 の欄に記録し、それに従って `harness-antigravity.md` を書く。そのため、PR-4 の `自動送信` は `hold` である。
    -   **理由:** 設計書 3.5.1 は、この方法を PR-4 の計画で確かめるとした。リポジトリの中にはその定めがなく、この計画を書くセッションでは Antigravity を動かせない。確かめないまま書くと、手順が誤った方法で止めようとする。
    -   **ADR:** なし。ADR-0055 の決定 3 の実現の方法で、このタスクの中で閉じる。
5.  **PR-1 で移すものと、PR-2 で移すもの:** PR-1 は、今の振る舞いのまま使えるもの（場所を求める関数、場所と設定ファイルの種類の記録、ブロックしない開き方、欄の書き込み、種類だけの記録、監視の一覧、無視されたファイルの一覧の検査、オブジェクト ID の検査、設定の一覧の項目の分け方）を移す。`info` と hooks の記録とその補助（`infoDigest`・`hooksDigest`・`digestEntry`・`digestPath`・`fileSHA256`）は、PR-1 では `fixprguard` に残し、PR-2 で F-001 の規則の `WriteEntry`・`DirDigest`・`HooksDigest`・`InfoDigest` として共有のパッケージに足してから消す。
    -   **理由:** PR-1 の差分を振る舞いを変えない移動だけにし、2 つのパッケージに同じ記録の関数が並ぶ期間を作らないためである。
    -   **ADR:** なし。
6.  **関数とテストを移す commit の順序:** 次の順に commit を分ける（設計書 7.6）。
    1.  共有のパッケージとそのテストを足す。`fixprguard` は変えない。
    2.  `fixprguard` の呼び出しを共有のパッケージに替え、`fixprguard` 側の同じ関数を消す。移す 4 つのテストは、同じ commit で共有のパッケージの関数を呼ぶように直す（期待は変えない）。
    3.  移す 4 つのテストと `watchSamplePath` だけを消し、`make coverage-compare BASE=<2 の commit>` を走らせる。共有のパッケージの関数は、1 で足したテストが確かめる。
    -   **理由:** 関数だけを先に消すとテストがコンパイルできず、テストの削除の比較が失敗したテストで止まるためである。
    -   **ADR:** なし。
7.  **テストの補助の置き場所:** `internal/gitstate` と `internal/decide` のテストの補助（一時リポジトリ、linked worktree、root での失敗）は、それぞれのパッケージの `test_helpers.go`（`//go:build test`）に置く。
    -   **理由:** 共有のパッケージは 2 つのツールのどちらも import しないので、ツールの補助は使えない。補助はそのパッケージのテストだけが使う（`test_organization.md` の Classification B）。
    -   **ADR:** なし。
8.  **ガイドの基準値の例の版の照合:** 照合する文書のテストは足さない。`v4....` は利用者が本物の値に置き換える例で、版を誤っても、走らせた結果で気づく。誤る見込みが小さく、害も小さいので、`CLAUDE.md` の「Document tests check values, ...」の最後の規則に従い、照合のテストを足さない。ガイドの `info` の 5 つのファイルの名前も、同じ理由で、PR-2 のレビューでコードと突き合わせて読む。
    -   **ADR:** なし。

### 1.5 実装の際に決めたこと

**実装の際に決めたこと（2026-12-04）:**

-   **追跡しているファイルの中身を `status` で記録する（人に尋ねて決めた）:** PR-3 のクロスチェックの部分レビューの指摘を受け、`status` のパートに、追跡している各パスのエントリの記録を足す（要件書と設計書 1.6 の同じ日の決定）。PR-3 に含め、`TestWorktreeStateEachChange` の行 `tracked_content_git_status_misses` で確かめる（AC-03）。
    -   **理由:** インデックスの stat の情報を書き換えると、`git status` から中身の変化を隠せる。今のどのパートにも現れない。
    -   **採らなかった案:** 受け入れる危険として記録し、別の issue で直す案。
    -   **ADR:** なし（設計書 1.6）。
-   **追跡しているディレクトリの `.git` を `watched` で記録する（人に尋ねて決めた）:** PR-3 への Gemini のレビューの指摘を受け、`watched` のエントリの集まりに、追跡しているパスを持つディレクトリの直下の `.git` のエントリを足す（要件書と設計書 1.6 の同じ日の決定）。PR-3 に含め、`TestWorktreeStateGitNamesInTrackedDirectories` で確かめる（AC-03）。
    -   **理由:** そのディレクトリの `.git` は、`git status` にも無視されたファイルの一覧にも出ず、今のどのパートにも現れない。
    -   **採らなかった案:** 受け入れる危険として記録する案。別の issue で直す案。
    -   **ADR:** ADR-0050 の決定 6 の「比べる道具」に足す（設計書 1.6）。
-   **サブディレクトリのキャッシュされたツリーの偽装を受け入れる（人に尋ねて決めた）:** 同じレビューの指摘で、コードは変えずに受け入れる危険とする（要件書 4.2、設計書 1.6・5.2）。
    -   **理由:** インデックスのバイナリを書き換えられるワーカーは、すでに受け入れた危険でもっと簡単に状態チェックを欺ける。
    -   **採らなかった案:** ディレクトリごとの `git write-tree --prefix` で記録する案。
    -   **ADR:** ADR-0050 の決定 6 の「受け入れる危険（道具の改ざん）」に足す。

---

## 2. 実装ステップ

各ステップの設計の詳細は、括弧の中の設計書の節を参照する。テストを書くときは、確かめるものを壊して失敗することを確かめ、そのことを commit メッセージに書く（`CLAUDE.md` の Testing Strategy）。テストやその表の行を消すときは、削除だけの commit にして `make coverage-compare` の結果を記録する。

### フェーズ 1: 共有のパッケージへの移動

振る舞いを変えずに、`fixprguard` の読み取りの関数を `internal/gitstate` に移す（設計書 3.1.1、8 章 1.1）。commit の順序は 1.4 の決定 6 のとおりである。

- [x] **ステップ 1-1: `internal/gitstate` とそのテストを足す**
  - 対象: `internal/gitstate/*.go`・`*_test.go`・`test_helpers.go`（新規）
  - 1.4 の決定 5 の PR-1 の関数を、設計書 3.1.2 の形（`Locate`・`Dirs`・`LocationsDigest`・`WriteEntryType`・`WriteField`・`OpenRegular`・監視の一覧の関数と定数・`ParseIgnoredListing`・`ValidObjectID`・`ParseConfigList`）で書く。`WriteEntryType` は今の `digestPathType`、`LocationsDigest` は今の `gitDirsDigest` と同じ振る舞いにする。`ParseConfigList` は、この PR では `ConfigWithOrigin` の形だけを受け付ける。`fixprguard` の `configListDigest` が項目の全体とブランチ名を使うので、`ConfigItem.Raw`・`BranchName` もこの PR で足す。
  - 番兵のエラーと `LocateError`（設計書 4.1）を定める。
  - パッケージは標準ライブラリだけに依存させる（設計書の決定 2）。`internal/godepstest` の `List` で依存を求め、`CheckNonStandardExact` で標準ライブラリのほかに依存がない（自分自身だけである）こと、`Forbid` で `os/exec` に依存しないこと、`Require` で実際に使う標準のパッケージに依存することを確かめるテストを書く（AC-25 で git を起動しないこと、決定 2）。
  - テストは、`ignored_test.go` の 4 つのテストと同じ表に KELVIN SIGN の `maKefile` の行を足したもの、`ParseConfigList`（`ConfigWithOrigin`）の受け付ける形と拒む形（区切りの欠けた末尾、空の一覧、空の名前、零値の `ConfigListForm`）、`Locate` の 6 つの `LocateReason` と `"."` の最上位、`ValidObjectID` である（設計書 7.1）。
  - `//nolint:gosec` は、必要な行にだけ、このパッケージの文脈の理由を付けて書く。
  - 同じ commit で、`docs/dev/conventions/package_reference.md` に `internal/gitstate` の行を足す（`TestPackageReferenceListsPackages` が、行のないパッケージで失敗するため）。
- [x] **ステップ 1-2: `fixprguard` を共有のパッケージに移す**
  - 対象: `internal/fixprguard/gitstate.go`・`ignored.go`・`configlist.go`・`scope.go`・`threads.go`・`changes.go`・`write.go`・`worktree.go`・`errors.go`・`ignored_test.go`、`cmd/fixprguard/docs_test.go`
  - 1.3 の呼び出し元をすべて共有のパッケージに替え、`fixprguard` 側の同じ関数を消す。`fixprguard` は `openRegular`・`OpenRegularFile` を、今と同じエラーを返す薄い包みとして残す。共有のパッケージの番兵のエラーは、今のエラーの文に包み直す（設計書の決定 14・4.1 の表）。
  - `fixprguard` の `watchTopDirs` は、ディレクトリの名前を `gitstate.WatchTopDirs` から受け取り、ディレクトリの名前と `errClaudeGitName`・`errAgentsGitName` の対応だけを持つ。
  - `fixprguard.WatchListPatterns` を消し、`cmd/fixprguard/docs_test.go:644` の照合の相手を `gitstate.WatchListPatterns` にする。移す 4 つのテストと、`ignored_test.go` のほかのテストの `settingsLocalPath` の参照は、共有のパッケージの名前を指すように直す（期待は変えない）。
  - 既存のテストは包み直したエラーの文を確かめていないので、`Locate` の 6 つの `LocateReason` と `OpenRegular` の失敗のそれぞれで、`fixprguard` が返すエラーが今と同じであることを確かめるテストを足す（`Locate` は `ErrInvalidInput` と今の文、通常のファイルでないものは `ErrGitFailed`、開けないときは OS のエラーのまま）（設計書の決定 14）。
  - `config` のパートの記録（`LocationsDigest`）が `e6b95b98` のコードが出す値と同じであることを確かめるテストを足す。リポジトリは、通常の `config`・ない `config.worktree`・symlink の `config` を持つものにする（設計書 7.4。PR-2 でも変えずに通す）。記録は一時ディレクトリの絶対パスを含むので、期待の値は、共有のパッケージを呼ばずに、テストの中で `e6b95b98` の記録の規則（欄の順序と中身）どおりに組み立てる。symlink の指す先は相対のパスにする。`LocationsDigest` の欄を 1 つ落とすとこのテストが失敗することを確かめる。
  - 成功の基準: `internal/fixprguard`・`cmd/fixprguard` の既存のテストが、期待を変えずに通る。
- [x] **ステップ 1-3: `internal/fixprguard` の移したテストを消す**
  - 対象: `internal/fixprguard/ignored_test.go`
  - `TestIsWatched`・`TestFoldEqual`・`TestWatchListPatternsMatch`・`TestParseIgnoredListing` と `watchSamplePath` を、削除だけの 1 つの commit で消す。
  - `make coverage-compare BASE=<1-2 の commit>` を、10 分以上の時間の上限で走らせる。最後の行が `coverage-compare: PASS` であることを確かめ、出力を commit メッセージ（木の ID を変えない amend）と PR の説明に書く。
- [x] **ステップ 1-4: 規約の文書を直す**
  - 対象: `docs/dev/conventions/package_reference.md`、`docs/dev/guides/fixprguard_guide.md`、`CLAUDE.md`
  - `package_reference.md` の `internal/fixprguard` の行を、規則が移ったことに合わせて直す（設計書 3.6。`internal/gitstate` の行は 1-1 で足した）。
  - `docs/dev/guides/fixprguard_guide.md:569` の監視の一覧の定義の場所を、`internal/gitstate` に直す。
  - `CLAUDE.md` の「Declare, don't infer」に、`internal/gitstate` の例外（1.4 の決定 2）を足す。範囲・理由・境界を、既存の例外と同じ形で書き、範囲に挙げた項目のそれぞれが、内容で選ぶ共有のパッケージの関数に当たることを、コードと突き合わせて確かめる。

### PR-1 作成ポイント: shared gitstate package extraction

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `refactor(0152): fixprguard の git の状態の読み取りを internal/gitstate に移す`

**レビュー観点**: 移した関数の振る舞いと fixprguard のエラーの文が変わっていないこと / 共有のパッケージが標準ライブラリだけに依存すること / テストの削除のカバレッジの比較の結果 / CLAUDE.md の新しい例外の範囲と境界

**実装モデル要件**: high

**判定理由**: セキュリティの関門である fixprguard の読み取りとエラーの経路をすべて別のパッケージに付け替えるステップ（1-2）で、上位のモデルより軽いモデルでは、移す途中でエラーの文や `"."` の最上位の扱いが変わり、ガードが黙って緩むおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1320
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: エントリの記録と `fixprguard` の `info`

エントリの記録を F-001 に合わせ、`fixprguard` の `info` を 5 つのファイルにし、基準値を `v4` にする（設計書 3.1.2〜3.1.4・3.3、8 章 1.2）。

- [x] **ステップ 2-1: エントリ・hooks・`info` の記録を共有のパッケージに足す**
  - 対象: `internal/gitstate/*.go`・`*_test.go`
  - `WriteEntry`・`Entry`・`Kind`（設計書 3.1.3。`Entry` の問い合わせ `IsLink`・`Resolved` は PR-3 で足す）、`DirDigest`・`HooksDigest`（3.1.4）、`InfoFile`・`InfoFiles`・`Dirs.Path`・`InfoDigest`（3.1.2）を足す。
  - 設計書 7.1 の「`--git-path` との照合」「エントリの記録」「hooks とディレクトリの記録」のテストを書く。`--git-path` との照合は、通常のリポジトリと linked worktree で、`GIT_` で始まる変数を消した git の答えと比べる。権限のない読み込みのケースは、root で走るときは失敗させる（`fixprguard` の `requireNonRoot` と同じ扱いの補助を `test_helpers.go` に置く）。FIFO のケースは、待たずに終わることをテストの時間の上限の中で確かめる。
- [x] **ステップ 2-2: `fixprguard` を新しい記録に移し、基準値を `v4` にする**
  - 対象: `internal/fixprguard/gitstate.go`・`errors.go`・`*_test.go`、`cmd/fixprguard/main_test.go`・`test_helpers.go`
  - `fileDigests` の `info` を `gitstate.InfoDigest` に、`hooksState` の記録を `gitstate.HooksDigest` に替え、`infoDigest`・`hooksDigest`・`digestEntry`・`digestPath`・`fileSHA256` を消す。`config` の設定ファイルの種類の記録は `LocationsDigest`・`WriteEntryType` のまま変えない（設計書 3.3）。
  - `baselineVersion` を `"v4"` にする。`cmd/fixprguard/main_test.go:32`・`:380`・`:381` と `cmd/fixprguard/test_helpers.go:549` の `v3` を `v4` にする。`TestPreviousBaselineRejected`（`main_test.go:371`〜`:383`）の「1 つ前の版」の基準値は、`v3` の 9 つの欄の形にし、コメントも合わせる。
  - 設計書 7.4 のテストを足す: 加わった 3 つのファイル（`info/sparse-checkout`・`info/grafts`・`shallow`）のそれぞれで `check` が `info` で止まること、`v3` の基準値が `ErrInvalidInput` で拒まれること、`info` のファイルの権限のビットと hooks の symlink が指すファイルの権限のビットの変更で `check` が止まること。
  - 設計書 3.3 の AC-29 の文を超える変化のテストを足す: hooks のループした symlink と、途中がディレクトリでない `info` のパスが、失敗せずに記録され、変えるまで `check` が通ること。
  - `InfoDigest`・`HooksDigest` が返す番兵のエラー（`ErrRead` など）を `fixprguard` が包んだときに、エラーの種類と規則の名前が今と同じであることを確かめるテストを足す（設計書の決定 14）。
  - AC-28 の `fixprguard` の側: `InfoDigest`・`HooksDigest`・`IsWatched`・`WriteEntry` をそれぞれ壊すと `fixprguard` のテスト（`TestBaselineDetectsChange` の `info`・hooks の行、`collectTargets` のテスト）が失敗することを確かめ、commit メッセージに書く。
  - 期待を変えた既存のテストとその理由（`info`・hooks の記録か基準値の版か）を、PR の説明に挙げる。
- [x] **ステップ 2-3: ガイドと規約の文書を直す**
  - 対象: `docs/dev/guides/fixprguard_guide.md`、`docs/dev/conventions/package_reference.md`
  - ガイドの 5 章・7.1 節・8 章の `info` と hooks の記述を、5 つのファイルとエントリの記録に合わせる。`v3....` の 7 か所を `v4....` にする。書いた 5 つのファイルの名前と場所が `gitstate.InfoFiles`・`Dirs.Path` と同じことを、コードと突き合わせて確かめる。
  - 基準値の版が変わるので、利用者が `fixprguard` を `main` から入れ直すこと（`make install-fixprguard`）をガイドに書く。PR の説明の冒頭にも書く。
  - `package_reference.md` の `internal/gitstate` の行に、足した記録の関数を足す。

### PR-2 作成ポイント: F-001 entry records and fixprguard baseline v4

**対象ステップ**: 2-1 / 2-2 / 2-3

**推奨タイトル**: `feat(0152): エントリの記録を F-001 に合わせ、fixprguard の info を 5 つのファイルにして基準値を v4 にする`

**レビュー観点**: エントリの記録が設計書 3.1.3 の表のとおりであること / fixprguard の観測できる差分が AC-29 と設計書 3.3 の範囲にとどまること / Dirs.Path が git の --git-path と同じ場所になること / ガイドの入れ直しの案内

**実装モデル要件**: high

**判定理由**: fixprguard の比べる範囲を広げつつ、ループした symlink などを止めずに記録するようにする、検査を広げる変更と緩める変更を併せ持つ、セキュリティの関門の変更（2-1・2-2）で、上位のモデルより軽いモデルでは、記録の欄の取り違えや失敗にすべき読み込みの見落としで、ガードが改ざんを見逃すおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1330
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 状態チェックのサブコマンド

`decide worktree-state` を足し、起動スクリプトと規約の文書を合わせる（設計書 3.2・3.4・3.6・4 章、8 章 1.3〜1.5）。

- [x] **ステップ 3-1: `cmdrunner` の git の選択肢を分ける**
  - 対象: `internal/cmdrunner/git.go`・`git_test.go`
  - 1.4 の決定 3 の関数を足し、`GitHardening` をその上に組み立てる。どちらも呼ぶたびに新しいスライスを返す（`TestGitHardeningReturnsFreshSlice` と同じ形のテストを新しい関数にも書く）。
  - 成功の基準: `GitHardening` の既存の呼び出し元のテストが、変えずに通る。
- [x] **ステップ 3-2: 共有のパッケージに、状態チェックが使う形を足す**
  - 対象: `internal/gitstate/*.go`・`*_test.go`
  - `ParseConfigList` に `ConfigValuesOnly` の形を足す（設計書 3.1.2、決定 13）。`Entry.IsLink`・`Resolved` を足す。設計書 7.1 の「設定の一覧」のテストを `ConfigValuesOnly` についても書き、`IsLink`・`Resolved` を 3.1.3 の表の各行で確かめる。
- [x] **ステップ 3-3: `worktree-state` を実装する**
  - 対象: `internal/decide/worktree_state.go`（新規）、`internal/decide/decide.go`、`internal/godepstest/godepstest_test.go`
  - `decide` が `internal/gitstate` を import する commit で、`TestCheckNonStandardExact` の期待の依存に `internal/gitstate` を足す。
  - ファイルの冒頭のコメントに、設計書 3.2.1 の契約を書く。
  - 設計書の決定 4（環境と選択肢、最上位で走らせること、`write-tree` の `core.hooksPath`）・決定 7（`StderrIsFailure` と 2 つの助言）・決定 9（5 分の期限、プロセスグループ、64 MiB の上限）・決定 10（別の goroutine と猶予）に従って git を走らせる経路を作る。`gitEnv` と `newGitClient` は使わない。期限・猶予・git の runner は、パッケージの変数ではなく、呼び出しごとに渡す内部の設定の値にし、テストが並行して違う値を使えるようにする。
  - 設計書 3.2.4 の順序で、3.2.2 の 11 のパートを求める。形を解釈する出力は 3.2.3 の形だけを受け付ける。`index` は 3.2.5 のコピーで、`watched` は 3.2.6 の集め方で求める。
  - 失敗は設計書 4.1 の番兵のエラー（`errRead` を新しく足す）と `statePartError` で表し、標準エラーの 1 行目を 4.2 の形にする。`cmdrunner` のエラーを文字列にして出さない。
  - `decide.go` の `runWithErr` に `worktree-state` の分岐を足す。パッケージのコメントのサブコマンドの一覧（`:4`〜`:8`）と、パッケージのコメント（`:9`）と `Run` のコメント（`:46`〜`:47`）の「ファイルを書かない」に、設計書の決定 6 の例外を書く。
- [x] **ステップ 3-4: `worktree-state` のテストを書く**
  - 対象: `internal/decide/worktree_state_test.go`（新規）、`internal/decide/test_helpers.go`
  - 設計書 7.2 の表の各行と、7.3 のシェル版のケースを書く。`repoFixture` を使い、`Invocation` を組み立てて `runWithErr` を呼ぶ。runner・期限・パートの処理を差し込むテスト（AC-20〜AC-22・設計書の決定 10）は、内部の設定の値を受け取る内部の入口を呼ぶ。`repoFixture` の git はシステムの設定を読まないので、どのアサーションも同じテストの中の前後の比較にし、システムの設定の値に頼らない。
  - AC-02 は、追跡するファイルの更新時刻を変えてから `git status` を走らせ、`.git/index` のバイトが実際に変わったことを確かめたうえで、`index` のパートが変わらないことを確かめる（変更のないリポジトリでは `git status` がインデックスを書き直さないため）。
  - AC-12 の `info` は、git が自分では失敗しない場所（`info/attributes`・`shallow` など）のディレクトリ、FIFO、FIFO を指す symlink、ディレクトリを指す symlink のそれぞれで、`errRead` と `read failed in part info: not-regular` で終わり、`git status` を起動しないことを確かめる。
  - `index` のコピー（設計書 3.2.5）は、`.git/index` が FIFO のとき待たずに `read failed in part index: not-regular` で終わること、symlink のときも同じ失敗になること（`O_NOFOLLOW` の開き方は `ELOOP` を返すので、それを `not-regular` にする）、存在しないときは空のインデックスとして成功することを確かめる。
  - AC-03 は、要件書の表の各行を表駆動で確かめる。各行で、表のパートだけが変わること（`index`・`status`・`head` の行を除く）を、11 のパートのハッシュの集まりで確かめる。
  - AC-16・AC-17・AC-18 は、設計書 7.2 のとおり、キャッシュされたツリーを無効にしたインデックスで確かめる。次の壊し方で、それぞれのテストが失敗することを確かめる: `write-tree` の `-c core.hooksPath` を外す（AC-16）、`cmdrunner` の選択肢の `core.fsmonitor=false` を外す（AC-17）、コピーを使わずにインデックスに直接 `write-tree` を走らせる（AC-18）、`gitEnv` の環境で git を走らせる（AC-14）。
  - AC-19 は、`--filter=tree:0 --no-checkout` のローカルの partial clone で確かめる（`--filter=blob:none` では、`worktree-state` の git のどれも取りに行かない）。まず、リポジトリの別のコピーで、2 つの守り（`GIT_NO_LAZY_FETCH=1` と空の `GIT_ALLOW_PROTOCOL`）を外した `worktree-state` 自体が、足りないオブジェクトを取りに行く（オブジェクトの数が増える）ことを確かめる。同じリポジトリで先に取りに行くと、取りに行くものがなくなるからである。守りは、製品のコードに切り替えの値を足さず、`PATH` に置く git の包み（`internal/devscripts/decide_launcher_test.go` の形）で外す。そのうえで、`worktree-state` が取りに行かないことを、2 つの守りの両方がある場合と、包みで `GIT_NO_LAZY_FETCH` を消して空の `GIT_ALLOW_PROTOCOL` だけを残した場合で確かめる（`GIT_NO_LAZY_FETCH` は git 2.44 からしか効かないので、設計書の決定 4）。`GIT_NO_LAZY_FETCH=1` だけを残す場合は、git が 2.44 以上のときだけ走らせ、git に渡す環境にこの変数があることは、版によらず確かめる。それぞれの守りを外すと、対応するテストが失敗することを確かめる。
  - AC-20・AC-21 の受け付けない形の出力は、内部の設定の値で渡す runner で差し込む。AC-22 は、小さくした期限で確かめる。設計書の決定 10 の、返らない読み込みを待つのをあきらめる経路は、パートの処理を内部の設定の値で止めて、期限と猶予の中で失敗し、そのパートの名前を出し、標準出力に何も出さないことで確かめる。
  - 失敗のテスト（AC-09・AC-20〜AC-22・設計書の決定 10）でも、成功のテスト（AC-18）と同じく、`TMPDIR` に一時ディレクトリが残らないことを確かめる。
  - 権限のないケース（AC-09、AC-20 の読めないディレクトリ）は、root で走るときは失敗させる（2-1 と同じ扱いの補助を `test_helpers.go` に置く）。
  - `Locate` の照合のケースは、テストの中で一時ディレクトリへの symlink を作ってその下にリポジトリを置き、どの OS でも symlink を含む場所で確かめる。
  - 7.3 の `.claude/nested/.git/HEAD` などの行は、先に git がそのパスを一覧に出さないことを確かめてから使う（設計書 7.3）。
  - サブコマンドの分岐は、`worktree-state` を `runWithErr` から呼ぶ上のテストで確かめる。
  - AC-28 の `decide` の側: 2-2 と同じ 4 つの関数をそれぞれ壊すと、このファイルのテストが失敗することを確かめ、commit メッセージに書く。
  - 設計書 7.3 の表のシェル版のケースと、それを確かめるこのファイルのテストの関数名の対応を、PR-3 の説明に書く（AC-31）。
- [x] **ステップ 3-5: 起動スクリプトとそのテストを合わせる**
  - 対象: `.claude/commands/_lib/decide-launcher.sh`、`internal/devscripts/decide_launcher_test.go`
  - `EXTRACT_PATHS` に `internal/gitstate` を足す（設計書 3.4）。
  - `TestDecideLauncherRealDecide` に、起動スクリプトから `worktree-state` を呼んで 0 とハッシュの 11 行が返るケースと、引数を付けて 1 が返るケースを足す（AC-23）。
- [x] **ステップ 3-6: 規約の文書を直す**
  - 対象: `docs/dev/conventions/dev_tools.md`、`docs/dev/conventions/package_reference.md`、`CLAUDE.md`
  - `dev_tools.md` の Rule 4 の契約の置き場所の一覧に `internal/decide/worktree_state.go` を足す。
  - `package_reference.md` の `internal/decide` の行に `worktree-state` を足し、`internal/gitstate` の行に 3-2 で足したものを、`internal/cmdrunner` の行に 3-1 で足した関数を足す。
  - `CLAUDE.md` の決定のツールの例外の範囲に、1.4 の決定 2 の `worktree-state` の読み取りを足し、範囲の項目のそれぞれが `worktree_state.go` の内容で選ぶ処理に当たることを、コードと突き合わせて確かめる。
- [x] **ステップ 3-7: 時間を測って記録する**
  - 設計書 1.4 と同じ方法で、このブランチの HEAD を `refs/remotes/origin/main` に見立てた一時のリポジトリから起動スクリプトを取り出し、キャッシュのないビルドとキャッシュのあるビルドの時間と、`worktree-state` 自体の実行の時間を、この worktree で測る。
  - 結果を、測った日時・環境とともに 7.4 の欄に記録する。

### PR-3 作成ポイント: decide worktree-state subcommand

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7

**推奨タイトル**: `feat(0152): 状態チェックのサブコマンド decide worktree-state を足す`

**レビュー観点**: git がセッションと同じ設定を読み、hook・filesystem monitor・通信を起動しないこと / 失敗したときに標準出力に何も出さず、標準エラーにパスや値を出さず、一時ディレクトリを残さないこと / 期限と返らない読み込みの扱い / シェル版のテストのケースの対応表

**実装モデル要件**: high

**判定理由**: 信頼境界の外のワーカーが仕込んだ設定・FIFO・hook から git の起動と読み込みを守り、期限つきの並行処理も持つ、セキュリティの関門の新設（3-3・3-4）で、上位のモデルより軽いモデルでは、hook の起動や待ち続ける読み込み、一部だけの出力を見落とし、状態チェックが改ざんを見逃すか止まらなくなるおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1333
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: 手順の書き換え

PR-3 が `main` に入った後に、シェル版のテストを消し、手順の文書を状態チェックのサブコマンドの呼び出しに書き換える（設計書 3.5・3.7、8 章 2）。シェル版のテストはブロックを文書から抜き出して走らせるので、ブロックを消す前に消す。

- [x] **ステップ 4-1: Antigravity で確かめた結果を記録する**
  - このステップの前に、人が Antigravity のセッションで、`run_command` にコマンドの時間の上限（10 分）をかける方法と、上限を過ぎたコマンドを止める方法を確かめる（1.4 の決定 4）。
  - `/runplan` は、始めにその結果を人に尋ね、確かめた日・Antigravity の版・方法を 7.3 の欄に記録して commit する。結果がないとき、または方法がないと分かったときは、`harness-antigravity.md` を書かずに止まり、人と決め直す（決定の変更として扱う）。
- [x] **ステップ 4-2: シェル版のテストを消す**
  - 対象: `internal/devscripts/cross_check_state_docs_test.go`、`internal/devscripts/gitfixture_helpers_test.go`
  - `cross_check_state_docs_test.go` と、それだけが使う `gitFixture.runScript`（`gitfixture_helpers_test.go:166`）と、`runScript` だけが使う補助と欄（`scriptRunOptions` の `stdin`・`extraEnv` など）を、削除だけの 1 つの commit で消す。`scriptBashes` はほかのテストが使うので残す。
  - `make coverage-compare BASE=<親の commit>` を走らせ、結果を commit メッセージと PR の説明に書く（設計書 7.6）。PR-3 の説明の 7.3 の対応表を、PR-4 の説明にも写す（AC-31）。
- [x] **ステップ 4-3: `_lib/decide-tool.md` に状態チェックの呼び出しを書き、`TestDecideToolCallForm` を合わせる**
  - 対象: `.claude/commands/_lib/decide-tool.md`、`internal/devguard/review_records_test.go`
  - 文書とテストを同じ commit で変える（`decide-tool.md` に呼び出しを書くと、テストを直すまで失敗するため）。4-4・4-5 で `decide` を指すコードスパンを新たに書いたときは、そのステップの commit で `decideToolNames` に足す。
  - 冒頭のサブコマンドの説明と「The contract」の一覧に `worktree-state` を足し、「The state check call」の節を足す（設計書 3.5.1・3.5.2。固定したコミット、取り出し直し、実行の識別子、10 分の上限、Antigravity のモード、文脈から消えたとき、結果の読み方）。
  - 設計書 3.7 のとおり、`decideRuns`・`decideToolNames`・`namesDecideTool` に `worktree-state` の呼び出しと名前を足す。出口と commit の直前の取り出しは、固定したコミットの印（`<pinned-commit>` など）で書き、その形は `_lib/decide-tool.md` の「The state check call」の節にだけ許す。
  - 印の形を節の外に書くと失敗すること、起動の前の呼び出しが `refs/remotes/origin/main` を解決しない形だと失敗することを確かめる。
- [x] **ステップ 4-4: `cross-check-review.md` のブロックを置き換える**
  - 対象: `.claude/commands/_lib/cross-check-review.md`
  - 「The state check」の bash のブロックと、ブロックを書き出して走らせる指示を消し、`decide-tool.md` の呼び出しと結果の読み方を指す形にする。パートの説明は、ツールの契約を指す形に短くする。比べるパートの組（出口で 11、commit の直前で 7。AC-35）と、失敗したときの止まり方（AC-33）は残す。
- [x] **ステップ 4-5: ほかの手順の文書を直す**
  - 対象: `.claude/commands/_lib/high-review.md`、`.claude/commands/_lib/pr-review-escalation.md`、`.claude/commands/runpr.md`、`.claude/commands/_lib/harness-claude.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/dev/guides/review_system.md`、`docs/dev/conventions/package_reference.md`、`docs/dev/conventions/dev_tools.md`
  - 設計書 3.5.3 の表のとおり直す。`pr-review-escalation.md` の基準 4 の関門の一覧に、`decide` の `worktree-state` と `internal/gitstate` を足す（設計書の決定 12）。`harness-antigravity.md` には、4-1 で記録した方法を書く。`package_reference.md` の `internal/devscripts` の行から、消したテストを外す。
  - 次の文書を読み、ブロックを前提にする語句（「block」「script text」「`bash <script>`」など）があれば直す: `.claude/commands/runplan.md`・`crosscheck.md`・`weakreview.md`・`_lib/local-cli-review.md`。
- [x] **ステップ 4-6: 一時的なスクリプトを走らせ、差分を記録する**
  - 7.5 の一時的なスクリプトを書き、各検査が少なくとも 1 つの壊し方で失敗することを確かめて、壊し方の記録を書く。PR を作る前に走らせ、実行の記録を書く。`cross-check-review.md` のほかに状態をとる bash のブロックが見つかったときは、比べるパスや対象のステップを足さずに止まり、決定の変更として人と決める。
  - 7.2 の差分の記録の枠に、`/runplan` が決まったコマンドの出力を記録する。

### PR-4 作成ポイント: state check callers move to decide worktree-state

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6

**推奨タイトル**: `docs(0152): 状態チェックを使う手順を decide worktree-state の呼び出しに書き換える`

**レビュー観点**: 1 回のレビューの実行のすべての呼び出しが固定したコミットを使うこと / 失敗がどの時点でも差分と同じに止まること / Antigravity のモードと時間の上限の書き方 / シェル版のテストのケースの対応表

**実装モデル要件**: high

**判定理由**: 3 つのレビューの手順と 2 つのアダプタの信頼境界の関門を書き換えるセキュリティの関門の変更（4-3〜4-5）で、上位のモデルより軽いモデルでは、固定したコミットの扱いや失敗の止まり方の書き漏らしで、手順が別のツールで比べたり、失敗を通したりするおそれがある

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1341
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   PR-1 → PR-2 → PR-3 → PR-4 の順に、前の PR が `main` に入ってから次を始める。
-   PR-2 は PR-1 の共有のパッケージの上に足す。PR-3 は PR-2 の `WriteEntry`・`InfoDigest`・`DirDigest` を使う。
-   PR-4 は、`origin/main` の `decide` が `worktree-state` を持つこと（PR-3）を前提にする（Rule 4）。PR-4 の `/runplan` の前に、人が Antigravity で確かめる（1.4 の決定 4）。
-   PR-2 が `main` に入った後、利用者は `fixprguard` を `main` から入れ直す。入れ直すまでは、古い `fixprguard` が `v3` のまま動き、`begin` と後のサブコマンドの間で版は食い違わない。入れ直しをまたいで 1 つのラウンドを続けると、後のサブコマンドが `v3` の基準値を拒むので、`begin` からやり直す（要件書 4.4 節）。入れ直しは PR-3 の `/runplan` の前提ではない（そのため PR-3 は `auto`）。入れ直すときは、`/runpr` のラウンドの途中でなく、ラウンドの間に行う。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | `internal/gitstate` を作り、`fixprguard` の関数とテストを振る舞いを変えずに移す | high | auto |
| PR-2 | 2-1 / 2-2 / 2-3 | エントリの記録を F-001 に合わせ、`info` を 5 つのファイルにし、基準値を `v4` にする | high | auto |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 | `decide worktree-state`、起動スクリプト、規約の文書、時間の測定 | high | auto |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6 | シェル版のテストの削除、手順の文書の書き換え | high | hold |

### 3.3 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1: PR-1 のマージ | `internal/gitstate` があり、`fixprguard` がそれを使う |
| M2: PR-2 のマージ | `fixprguard` が `info` の 5 つのファイルを F-001 の記録で比べる（基準値 `v4`） |
| M3: PR-3 のマージ | `origin/main` の `decide` が `worktree-state` を持つ |
| M4: PR-4 のマージ | どの手順も状態チェックのサブコマンドを呼び、シェル版のブロックとそのテストがない |

---

## 4. テスト戦略

設計書 7 章のとおりとする。テストは git と一時ディレクトリを使い、ネットワークに接続しない。

### 4.1 単体テスト

-   **共有のパッケージ（PR-1・PR-2・PR-3）:** 依存の検査、監視の一覧、無視されたファイルの一覧の形、設定の一覧の形（2 つの形）、`Locate`、`ValidObjectID`、`--git-path` との照合、エントリの記録、hooks とディレクトリの記録（設計書 7.1）。
-   **`fixprguard`（PR-2）:** `info` の 5 つのファイル、`v3` の拒否、権限のビットの記録、ループした symlink と途中がディレクトリでないパスの記録、エラーの包み直し（設計書 7.4）。
-   **`cmdrunner`（PR-3）:** 新しい関数が新しいスライスを返すこと。

### 4.2 結合テスト

-   **状態チェックのサブコマンド（PR-3）:** 本物の git のリポジトリで、設計書 7.2 の表と 7.3 のシェル版のケース、失敗の経路の後始末、返らない読み込みを確かめる。
-   **起動スクリプト（PR-3）:** 本物の `decide` を起動スクリプトから呼ぶ（AC-23）。

### 4.3 文書のガードのテスト

-   `cmd/fixprguard/docs_test.go` の監視の一覧の照合を `gitstate.WatchListPatterns` に向ける（PR-1）。
-   `internal/devscripts/decide_launcher_test.go` の `EXTRACT_PATHS` の照合（PR-3。変更なしで通る）。
-   `internal/devguard/review_records_test.go` の `TestDecideToolCallForm`（PR-4）。
-   ガイドの基準値の例の版は照合しない（1.4 の決定 8）。

### 4.4 テストの削除

-   PR-1 のステップ 1-3 と PR-4 のステップ 4-2 で、削除だけの commit を作り、`make coverage-compare` の結果を記録する（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。PR-2・PR-3 でテストやその表の行を消すときも同じにする。
-   PR-4 のシェル版のテストは、カバレッジの比較では消失を見つけられないので、PR-3 で書いた 7.3 の対応表で確かめる（AC-31）。

### 4.5 互換性

-   macOS と Linux の両方で動くこと（要件書 4.4 節）は、CI の Linux と手元の macOS でテストが通ることで確かめる。

---

## 5. リスク管理

| リスク | 対策 |
|---|---|
| PR-1 の移動で `fixprguard` のエラーの文や振る舞いが変わる | 既存のテストを期待を変えずに通す。エラーの文は `fixprguard` の側で包み直し、テストで確かめる（設計書の決定 14） |
| `Dirs.Path` が git の `--git-path` とずれる | 通常のリポジトリと linked worktree で git の答えと照合するテスト（ステップ 2-1）。状態チェックは実行のたびに git の答えと照合する（設計書 3.2.4） |
| 状態チェックの git が hook や filesystem monitor を起動する | AC-16・AC-17 のテストを、キャッシュされたツリーを無効にしたインデックスで行う（ステップ 3-4） |
| 返らない読み込みで状態チェックが止まらない | 設計書の決定 9・10 の期限と goroutine の待ち。AC-22 と決定 10 のテスト |
| `fixprguard` の新しい `info` のファイルに FIFO が置かれ、後の git が時間の上限まで待つ（`gitTimeout` の 2 分。`finish` の `git commit` は `commitTimeout` の 30 分） | 設計書 3.3 のとおり受け入れる。待った git は失敗として止まる |
| ビルドの時間が見込みより長い | ステップ 3-7 で測る。桁が変わるなら、PR-3 の中で人と扱いを決める |
| Antigravity で 10 分の上限をかける方法がない | ステップ 4-1 で止まり、人と決め直す |
| `fixprguard` の入れ直しを忘れる | 古い `fixprguard` は `v3` のまま矛盾なく動く。入れ直しの案内をガイドと PR-2 の説明に書く |

---

## 6. 実装チェックリスト

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3）
- [x] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7）
- [x] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

| AC | 種類 | 検証 | PR |
|---|---|---|---|
| AC-01 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateOutput`（ハッシュの 11 行の順序と形）、`internal/decide/worktree_state_test.go::TestWorktreeStateSubcommandDispatch`（`runWithErr` からの分岐） | PR-3 |
| AC-02 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateOutput`（2 回の呼び出しと `git status` の後の `index`） | PR-3 |
| AC-03 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateEachChange`（要件書の表の各行を表駆動で） | PR-3 |
| AC-04 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateEachChange`（`current_branch_setting`・`main_branch_setting_off_main`）、`internal/decide/worktree_state_test.go::TestWorktreeStateSharedStateUnchanged`（`other_branch_ref_and_settings`） | PR-3 |
| AC-05 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateSharedStateUnchanged`（ほかの worktree と共有する状態） | PR-3 |
| AC-06 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateRejectsArguments`（引数） | PR-3 |
| AC-07・AC-07a・AC-07b | test | `internal/decide/worktree_state_test.go::TestWorktreeStateEachChange`（`ignored_*`）、`internal/decide/worktree_state_test.go::TestWorktreeStateGitNamesBelowClaudeAndAgents`（7.3 の `.git` の行）、`internal/decide/worktree_state_test.go::TestWorktreeStateNestedRepositories`、`internal/decide/worktree_state_test.go::TestWorktreeStateWatchedLinkToDirectory` | PR-3 |
| AC-08〜AC-13a | test | `internal/gitstate/entry_test.go::TestWriteEntry`（エントリの記録。PR-2）と `internal/decide/worktree_state_test.go::TestWorktreeStateEntryRecords`・`internal/decide/worktree_state_test.go::TestWorktreeStateDanglingLinkAddedAndRemoved`・`internal/decide/worktree_state_test.go::TestWorktreeStateInfoNotRegular`・`internal/decide/worktree_state_test.go::TestWorktreeStateIndexCopy`・`internal/decide/worktree_state_test.go::TestWorktreeStateUnreadable`（各パートへの現れ方と `info` の FIFO・ディレクトリ。PR-3） | PR-2・PR-3 |
| AC-14・AC-15 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateUsesTheUsersConfiguration`（`HOME` の設定、graft のファイル）、`internal/decide/worktree_state_test.go::TestWorktreeStateEachChange`（`global_setting`） | PR-3 |
| AC-16・AC-17 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateRunsNoHookOrMonitor`（2 つの hooks の場所と `core.fsmonitor`） | PR-3 |
| AC-18 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateWritesNothing`（ファイルの一覧と中身、`core.splitIndex=true`、一時ディレクトリが残らないこと） | PR-3 |
| AC-19 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateFetchesNothing`（ローカルの partial clone。守りを外すと取りに行くことを先に確かめる） | PR-3 |
| AC-20・AC-21 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateBrokenIndex`（壊れたインデックス）、`internal/decide/worktree_state_test.go::TestWorktreeStateUnreadable`（`work_tree_directory`。`git status` の警告）、`internal/decide/worktree_state_test.go::TestWorktreeStateRejectsOutputShapes`・`internal/decide/worktree_state_test.go::TestWorktreeStateGitFailureReasons`（受け付けない形の出力と失敗の理由）、`internal/decide/worktree_state_test.go::TestWorktreeStateTopAndSubdirectory`（`Locate` の照合）。後始末は、どの失敗のテストも `wantStateFailure` で確かめる | PR-3 |
| AC-22 | test | `internal/decide/worktree_state_test.go::TestWorktreeStateDeadline`（小さくした期限と FIFO の `core.excludesFile`）、`internal/decide/worktree_state_test.go::TestWorktreeStateGivesUpOnAReadThatNeverReturns`・`internal/decide/worktree_state_test.go::TestWorktreeStateNoDirectoryAfterGivingUp`（返らない読み込み） | PR-3 |
| AC-23 | test | `internal/devscripts/decide_launcher_test.go::TestDecideLauncherRealDecide`（0 と 1）と `internal/devscripts/decide_launcher_test.go::TestDecideLauncherExitCodes`（2 と 3。既存） | PR-3 |
| AC-24 | test | `internal/gitstate/entry_test.go::TestDirsPathMatchesGitPath`・`TestInfoDigestDetectsAllFiveFiles`（`--git-path` との照合と 5 ファイル。PR-2）、`internal/fixprguard/gitstate_test.go::TestBaselineDetectsChange`（`info_sparse_checkout_linked_worktree`・`info_grafts`・`info_shallow`。PR-2）、`internal/decide/worktree_state_test.go::TestWorktreeStateEachChange`（`linked_*`。linked worktree の `info`。PR-3） | PR-2・PR-3 |
| AC-25 | test・static | test: `internal/fixprguard/gitstate_test.go::TestGitNotLaunchedAfterConfigChange`・`TestConfigFileTypeCheckedBeforeGit`（既存）。static: `internal/gitstate/deps_test.go::TestDependencies`（標準ライブラリだけに依存し、`os/exec` に依存しない。PR-1） | PR-1・PR-2 |
| AC-26 | test | `internal/gitstate/watch_test.go::TestIsWatched`・`TestWatchListPatternsMatch`（監視の一覧と KELVIN SIGN。PR-1）、`internal/decide/worktree_state_test.go::TestWorktreeStateSettingsLeftToSettings`・`internal/decide/worktree_state_test.go::TestWorktreeStateNestedRepositories`（`settings.local.json` と `.claude/Worktrees/`。PR-3） | PR-1・PR-3 |
| AC-27 | test | `internal/gitstate/entry_test.go::TestDirDigestAndHooksDigest`（hooks とディレクトリの記録） | PR-2 |
| AC-28 | test・static | test: 共有のパッケージの `InfoDigest`・`HooksDigest`・`IsWatched`・`WriteEntry` を壊すと、`fixprguard` のテスト（ステップ 2-2）と `worktree_state_test.go`（ステップ 3-4）が失敗することの記録（commit メッセージ）。`ignored` の記録が変わらないことは、`internal/fixprguard/ignored_test.go::TestTargetEntries` が期待を変えずに通ること。static: `make deadcode`（使われない同じ関数が `fixprguard` に残らないこと） | PR-2・PR-3 |
| AC-29 | test・manual | test: `internal/fixprguard/gitstate_test.go::TestBaselineMalformedRejected`（`previous_version_v3`）・`TestBaselineDetectsChange`（`info_exclude_perm`・`info_sparse_checkout_linked_worktree`・`info_grafts`・`info_shallow`・`hook_link_target_perm`）・`TestHooksLoopAndInfoNonDirRecorded`・`TestDigestErrorWrapping`、`cmd/fixprguard/main_test.go::TestPreviousBaselineRejected`（ステップ 2-2）、`internal/fixprguard/gitstate_test.go::TestLocateGitDirsErrorText`・`TestOpenRegularErrors`（エラーの包み直し）・`TestConfigDigestKeepsItsRule`（`config` の記録の値。ステップ 1-2）と、期待を変えない既存のテスト。manual（補足）: 期待を変えたテストとその理由の一覧を、PR-2 のレビューで読む | PR-1・PR-2 |
| AC-30 | diff・test | diff: 7.2 の差分の記録（`cross-check-review.md` のブロックが呼び出しに置き換わったこと）。test: 7.5 の `docs/tasks/0152_cross_check_state_check/_checks/no_state_block.sh` とその記録（どの手順の文書にも状態をとる bash のブロックがないこと） | PR-4 |
| AC-31 | test・manual | test: `internal/decide/worktree_state_test.go::TestWorktreeStateEachChange`・`internal/decide/worktree_state_test.go::TestWorktreeStateGitNamesBelowClaudeAndAgents`・`internal/decide/worktree_state_test.go::TestWorktreeStateBrokenIndex`（設計書 7.3 の各行。PR-3）。manual: PR-3・PR-4 の説明の対応表を読む | PR-3・PR-4 |
| AC-32 | static・manual | static: `internal/devguard/review_records_test.go::TestDecideToolCallForm`。manual: `_lib/decide-tool.md` の「The state check call」の文を読む | PR-4 |
| AC-33 | manual | 手順の文書の止まり方の記述を、PR-4 のレビューで読む（手順の文書の自然言語の内容だけを定める AC） | PR-4 |
| AC-34 | diff・manual | diff: 7.2 の差分の記録（2 つのアダプタ）で、書き出しの順序と Fail-Closed の記述が残ること。manual: 同じ呼び出しを使うことの記述を読む | PR-4 |
| AC-35 | diff | 7.2 の差分の記録（`cross-check-review.md`）で、比べるパートの組の記述が変わらないこと | PR-4 |

### 7.2 差分の記録の枠（PR-4 で記入）

AC-30・AC-34・AC-35 は、記録した差分を読んで確かめる。どれも手順の文書の数か所の書き換えなので、差分は小さいと判断した。`/runplan` が、ステップ 4-6 で merge-base・比べたコミット・出力を書き足す。

Diff record (AC-30):

- Compared paths: `.claude/commands/_lib/cross-check-review.md`
- Merge-base: `7aa3a436fc55c19f83cce9cfd5a31a5e263a6a58`
- Compared commit: `d7b7b4ef8e32e0f35f310d06ea208ab826cd79d5`

Path diff:

````text
diff --git a/.claude/commands/_lib/cross-check-review.md b/.claude/commands/_lib/cross-check-review.md
index 09a0c4fe24be2c4d40d7a3046c5ebb61c767a0ab..7b2a26b2e13b849b5e14fb5367a409f72060d68c 100644
--- a/.claude/commands/_lib/cross-check-review.md
+++ b/.claude/commands/_lib/cross-check-review.md
@@ -250,8 +250,8 @@ neither the merge-base nor a commit of `origin/main..HEAD`.
 4. Build the scope list from `git diff --name-only <RANGE>` and
    `git diff <RANGE>` ("Scope criteria").
 5. Gather the settled issues ("The prompt").
-6. Take the state ("The state check") and keep each part's hash in this
-   session's context. When the adapter's `pinned-worker` exports the git
+6. Take the state ("The state check") and keep the pinned commit and each
+   part's hash in this session's context. When the adapter's `pinned-worker` exports the git
    inputs to the scratchpad before the launch (Antigravity), export them
    before this step, so the export does not change the state taken here.
 7. Launch the cross-check worker in the background with `pinned-worker`,
@@ -609,8 +609,8 @@ cross-check partial review over the whole PR.
        `Location: <location>`,
        `Criterion: resolution|main-reference|exclusion-error`,
        `Problem: <what is wrong and the scenario>`).
-   - On a state-check difference, use no result, commit nothing, push
-     nothing, and stop with the differing part names and the stop report of
+   - On a state-check difference or a failed state-check call, use no
+     result, commit nothing, push nothing, and stop with the differing part names and the stop report of
      Entry 4's final stage.
 3. **Check the output.** When step 2 returned output (did not already set a
    `not run` STATUS such as `timeout` or `unavailable`), treat the output as
@@ -806,69 +806,42 @@ worktree; the state shared with other worktrees (other branches' refs,
 branches' `branch.<name>.*` settings) changes with other sessions' work and
 is not compared.

-Take the state by writing this block to a new file in the scratchpad and
-running it with `bash <file>` from the worktree root. Read the block from
-this file once, before the launch, and keep its text in this session's
-context; write every later file from that kept text, never from this file
-again nor from an earlier file: after the launch, the subagent could have
-changed either. It prints one line per part, `<part> <sha256>`:
-
-```bash
-set -eu -o pipefail
-export LC_ALL=C GIT_OPTIONAL_LOCKS=0
-cd "$(git rev-parse --show-toplevel)"
-part() { printf '%s %s\n' "$1" "$(shasum -a 256 | cut -c1-64)"; }
-hashes() { while IFS= read -r p; do printf '%s %s\n' "$p" "$(shasum -a 256 2>/dev/null <"$p" | cut -c1-64)"; done; }
-git for-each-ref --format='%(refname) %(objectname)' refs/replace | part replace
-d=$(git rev-parse --git-dir); for f in MERGE_HEAD CHERRY_PICK_HEAD REVERT_HEAD BISECT_LOG rebase-merge rebase-apply sequencer; do [ ! -e "$d/$f" ] || { echo "$f"; ls -lR "$d/$f"; find "$d/$f" -type f | sort | hashes; }; done | part ops
-b=$(git symbolic-ref -q --short HEAD || true); git config --list | awk -v cur="branch.$b." '!/^branch\./ || index($0, cur) == 1 || index($0, "branch.main.") == 1' | part config
-for f in exclude attributes sparse-checkout grafts; do p=$(git rev-parse --git-path "info/$f"); [ ! -e "$p" ] && [ ! -L "$p" ] || echo "$p"; done | hashes | part info
-h=$(git rev-parse --git-path hooks); { [ ! -d "$h" ] || { find "$h" -exec ls -ld {} +; find "$h" -print | sort | hashes; }; } | part hooks
-i=$(mktemp "${TMPDIR:-/tmp}/cross-check-index.XXXXXX"); trap 'rm -f "$i"' EXIT; cp "$(git rev-parse --git-path index)" "$i"; { git -c core.fsmonitor=false ls-files -s -z; GIT_INDEX_FILE="$i" git -c core.fsmonitor=false write-tree; } | part index
-git -c core.fsmonitor=false status --porcelain=v1 -z --untracked-files=all --ignore-submodules=none | part status
-{ git rev-parse HEAD; r=$(git symbolic-ref -q HEAD || true); echo "$r"; [ -z "$r" ] || git rev-parse --verify -q "$r"; } | part head
-git -c core.fsmonitor=false ls-files -v -z | tr '\0' '\n' | { grep -E '^[a-zS] ' || true; } | sed 's/^. //' | hashes | part flags
-{ git -c core.fsmonitor=false ls-files -z --others --ignored --exclude-standard | tr '\0' '\n' | awk '{ l = tolower($0); n = l; sub(/.*\//, "", n) } l != ".claude/settings.local.json" && (l ~ /^\.claude\// || l ~ /^\.agents\// || l == ".env" || l == ".envrc" || l == "claude.local.md" || n ~ /^(claude\.md|agents\.md|agent\.md|gemini\.md|agents\.override\.md|makefile|gnumakefile|go\.mod|go\.work)$/ || n ~ /\.(go|mk|c|h|cc|cpp|cxx|hh|hpp|hxx|m|s|sx|f|for|f90|swig|swigcxx|syso)$/)'; for t in .claude .agents; do [ ! -d "$t" ] || find "$t" -iname .git -prune -print; done; } | sort | hashes | part watched
-{ ls -ld .claude/settings.local.json 2>/dev/null || true; shasum -a 256 2>/dev/null <.claude/settings.local.json || true; } | part settings
-```
-
-The block exits with a status other than `0` when a read it needs fails;
-then the state cannot be compared: stop as on a difference. It compares
-the settings, `info`, and the hooks before it runs a git command that could
-run a hook or a filesystem monitor, and runs those commands with
-`core.fsmonitor` off.
-
-The parts follow what `fixprguard` compares for the same reason
-(`docs/dev/guides/fixprguard_guide.md`, sections 5 and 7.1), plus three it
-does not: the replace refs (`replace`), which `git show` and `git log` would
-follow; an operation in progress in this worktree's git directory (`ops`),
-which would turn the session's next commit into a merge or a cherry-pick;
-and the index's entries with the tree `git write-tree` builds from a copy
-of it (`index`), which the cached trees of the index decide and `git status`
-does not show; the copy keeps the comparison from writing to the index. Then the work tree
-(`status`), HEAD and its branch (`head`), the paths with a skip-worktree or
-assume-unchanged flag and their contents (`flags`), the settings git reads
-except other branches' (`config`), the files below `info/` that git reads
-(`info`: `exclude`, `attributes`, `sparse-checkout`, and `grafts`, each where
-`git rev-parse --git-path` puts it, when it exists or is a symbolic link,
-dangling or not), the hooks directory (`hooks`), the
-ignored files of its watch list and every entry named `.git` below `.claude/` or `.agents/` (`watched`, compared in ASCII case), and
-`.claude/settings.local.json` (`settings`). The rest of `info/` is not
-compared: git does not read it in this worktree, and it is shared state that
-other sessions change. `info/refs` in particular is rewritten by
-`git update-server-info`, which `git repack` runs by default, so an automatic
-`git gc` after a commit or fetch in any worktree changes it. The watch list
-follows `fixprguard`'s: everything below `.claude/` and `.agents/`, and the
-instruction files `CLAUDE.md`, `AGENTS.md`, `AGENT.md`, `GEMINI.md`, and
-`AGENTS.override.md` at any depth. Keep the hashes in
-this session's context, not in a file: the scratchpad is writable by the
-subagent too. When the kept block text or a kept hash is no longer in this
-session's context word for word (for example after a context compaction),
-stop as on a difference: a block read again or a hash rebuilt compares
+Take the state with the `worktree-state` subcommand of the decision tool,
+called and read as `_lib/decide-tool.md`, "The state check call", says: the
+review run's first call, before its first launch, pins the `origin/main`
+commit, and every later call of the same review run uses that commit. It prints one line per part,
+`<part> <sha256>`, eleven in all. A call that fails, a build failure
+included, cannot compare the state: stop as on a difference, as that
+section says.
+
+The tool's contract (the comment at the top of
+`internal/decide/worktree_state.go` on `origin/main`) says what each part
+records. In short, the parts follow what `fixprguard` compares for the same
+reason (`docs/dev/guides/fixprguard_guide.md`, sections 5 and 7.1): the
+settings git reads except other branches' (`config`), the five files git
+reads from the `info` places (`info`), the hooks directory (`hooks`), the
+work tree (`status`), HEAD and its branch (`head`), the paths with a
+skip-worktree or assume-unchanged flag (`flags`), the ignored files of the
+watch list and the `.git` entries git does not report (`watched`), and
+`.claude/settings.local.json` (`settings`). It adds three that `fixprguard`
+does not compare: the replace refs (`replace`), which `git show` and
+`git log` would follow; an operation in progress in this worktree's git
+directory (`ops`), which would turn the session's next commit into a merge
+or a cherry-pick; and the index's entries with the tree `git write-tree`
+builds from a copy of it (`index`), which the cached trees of the index
+decide and `git status` does not show. The tool reads the settings, `info`,
+and the hooks before it runs a git command that could run a hook or a
+filesystem monitor, and runs every git with hooks and the filesystem
+monitor off. Keep the pinned commit and the hashes in this session's
+context, not in a file: the scratchpad is writable by the subagent too.
+When the pinned commit or a kept hash is no longer in this session's
+context word for word (for example after a context compaction), stop as on
+a difference: a commit resolved again or a hash taken again compares
 nothing.

 - **Before the launch:** take the state (launch entry step 6). The work tree
-  is clean then (`_lib/local-cli-review.md` step 1).
+  is clean then (`_lib/local-cli-review.md` step 1). A later launch of the
+  same review run takes it with the pinned commit.
 - **Exit comparison:** at every exit of the review (the result, the timeout
   after stopping the subagent, an error, and before a second call), take the
   state again and compare every part. On any difference, use no result,
````

Diff record (AC-35):

- Compared paths: `.claude/commands/_lib/cross-check-review.md`
- Merge-base: `7aa3a436fc55c19f83cce9cfd5a31a5e263a6a58`
- Compared commit: `d7b7b4ef8e32e0f35f310d06ea208ab826cd79d5`

Path diff:

````text
diff --git a/.claude/commands/_lib/cross-check-review.md b/.claude/commands/_lib/cross-check-review.md
index 09a0c4fe24be2c4d40d7a3046c5ebb61c767a0ab..7b2a26b2e13b849b5e14fb5367a409f72060d68c 100644
--- a/.claude/commands/_lib/cross-check-review.md
+++ b/.claude/commands/_lib/cross-check-review.md
@@ -250,8 +250,8 @@ neither the merge-base nor a commit of `origin/main..HEAD`.
 4. Build the scope list from `git diff --name-only <RANGE>` and
    `git diff <RANGE>` ("Scope criteria").
 5. Gather the settled issues ("The prompt").
-6. Take the state ("The state check") and keep each part's hash in this
-   session's context. When the adapter's `pinned-worker` exports the git
+6. Take the state ("The state check") and keep the pinned commit and each
+   part's hash in this session's context. When the adapter's `pinned-worker` exports the git
    inputs to the scratchpad before the launch (Antigravity), export them
    before this step, so the export does not change the state taken here.
 7. Launch the cross-check worker in the background with `pinned-worker`,
@@ -609,8 +609,8 @@ cross-check partial review over the whole PR.
        `Location: <location>`,
        `Criterion: resolution|main-reference|exclusion-error`,
        `Problem: <what is wrong and the scenario>`).
-   - On a state-check difference, use no result, commit nothing, push
-     nothing, and stop with the differing part names and the stop report of
+   - On a state-check difference or a failed state-check call, use no
+     result, commit nothing, push nothing, and stop with the differing part names and the stop report of
      Entry 4's final stage.
 3. **Check the output.** When step 2 returned output (did not already set a
    `not run` STATUS such as `timeout` or `unavailable`), treat the output as
@@ -806,69 +806,42 @@ worktree; the state shared with other worktrees (other branches' refs,
 branches' `branch.<name>.*` settings) changes with other sessions' work and
 is not compared.

-Take the state by writing this block to a new file in the scratchpad and
-running it with `bash <file>` from the worktree root. Read the block from
-this file once, before the launch, and keep its text in this session's
-context; write every later file from that kept text, never from this file
-again nor from an earlier file: after the launch, the subagent could have
-changed either. It prints one line per part, `<part> <sha256>`:
-
-```bash
-set -eu -o pipefail
-export LC_ALL=C GIT_OPTIONAL_LOCKS=0
-cd "$(git rev-parse --show-toplevel)"
-part() { printf '%s %s\n' "$1" "$(shasum -a 256 | cut -c1-64)"; }
-hashes() { while IFS= read -r p; do printf '%s %s\n' "$p" "$(shasum -a 256 2>/dev/null <"$p" | cut -c1-64)"; done; }
-git for-each-ref --format='%(refname) %(objectname)' refs/replace | part replace
-d=$(git rev-parse --git-dir); for f in MERGE_HEAD CHERRY_PICK_HEAD REVERT_HEAD BISECT_LOG rebase-merge rebase-apply sequencer; do [ ! -e "$d/$f" ] || { echo "$f"; ls -lR "$d/$f"; find "$d/$f" -type f | sort | hashes; }; done | part ops
-b=$(git symbolic-ref -q --short HEAD || true); git config --list | awk -v cur="branch.$b." '!/^branch\./ || index($0, cur) == 1 || index($0, "branch.main.") == 1' | part config
-for f in exclude attributes sparse-checkout grafts; do p=$(git rev-parse --git-path "info/$f"); [ ! -e "$p" ] && [ ! -L "$p" ] || echo "$p"; done | hashes | part info
-h=$(git rev-parse --git-path hooks); { [ ! -d "$h" ] || { find "$h" -exec ls -ld {} +; find "$h" -print | sort | hashes; }; } | part hooks
-i=$(mktemp "${TMPDIR:-/tmp}/cross-check-index.XXXXXX"); trap 'rm -f "$i"' EXIT; cp "$(git rev-parse --git-path index)" "$i"; { git -c core.fsmonitor=false ls-files -s -z; GIT_INDEX_FILE="$i" git -c core.fsmonitor=false write-tree; } | part index
-git -c core.fsmonitor=false status --porcelain=v1 -z --untracked-files=all --ignore-submodules=none | part status
-{ git rev-parse HEAD; r=$(git symbolic-ref -q HEAD || true); echo "$r"; [ -z "$r" ] || git rev-parse --verify -q "$r"; } | part head
-git -c core.fsmonitor=false ls-files -v -z | tr '\0' '\n' | { grep -E '^[a-zS] ' || true; } | sed 's/^. //' | hashes | part flags
-{ git -c core.fsmonitor=false ls-files -z --others --ignored --exclude-standard | tr '\0' '\n' | awk '{ l = tolower($0); n = l; sub(/.*\//, "", n) } l != ".claude/settings.local.json" && (l ~ /^\.claude\// || l ~ /^\.agents\// || l == ".env" || l == ".envrc" || l == "claude.local.md" || n ~ /^(claude\.md|agents\.md|agent\.md|gemini\.md|agents\.override\.md|makefile|gnumakefile|go\.mod|go\.work)$/ || n ~ /\.(go|mk|c|h|cc|cpp|cxx|hh|hpp|hxx|m|s|sx|f|for|f90|swig|swigcxx|syso)$/)'; for t in .claude .agents; do [ ! -d "$t" ] || find "$t" -iname .git -prune -print; done; } | sort | hashes | part watched
-{ ls -ld .claude/settings.local.json 2>/dev/null || true; shasum -a 256 2>/dev/null <.claude/settings.local.json || true; } | part settings
-```
-
-The block exits with a status other than `0` when a read it needs fails;
-then the state cannot be compared: stop as on a difference. It compares
-the settings, `info`, and the hooks before it runs a git command that could
-run a hook or a filesystem monitor, and runs those commands with
-`core.fsmonitor` off.
-
-The parts follow what `fixprguard` compares for the same reason
-(`docs/dev/guides/fixprguard_guide.md`, sections 5 and 7.1), plus three it
-does not: the replace refs (`replace`), which `git show` and `git log` would
-follow; an operation in progress in this worktree's git directory (`ops`),
-which would turn the session's next commit into a merge or a cherry-pick;
-and the index's entries with the tree `git write-tree` builds from a copy
-of it (`index`), which the cached trees of the index decide and `git status`
-does not show; the copy keeps the comparison from writing to the index. Then the work tree
-(`status`), HEAD and its branch (`head`), the paths with a skip-worktree or
-assume-unchanged flag and their contents (`flags`), the settings git reads
-except other branches' (`config`), the files below `info/` that git reads
-(`info`: `exclude`, `attributes`, `sparse-checkout`, and `grafts`, each where
-`git rev-parse --git-path` puts it, when it exists or is a symbolic link,
-dangling or not), the hooks directory (`hooks`), the
-ignored files of its watch list and every entry named `.git` below `.claude/` or `.agents/` (`watched`, compared in ASCII case), and
-`.claude/settings.local.json` (`settings`). The rest of `info/` is not
-compared: git does not read it in this worktree, and it is shared state that
-other sessions change. `info/refs` in particular is rewritten by
-`git update-server-info`, which `git repack` runs by default, so an automatic
-`git gc` after a commit or fetch in any worktree changes it. The watch list
-follows `fixprguard`'s: everything below `.claude/` and `.agents/`, and the
-instruction files `CLAUDE.md`, `AGENTS.md`, `AGENT.md`, `GEMINI.md`, and
-`AGENTS.override.md` at any depth. Keep the hashes in
-this session's context, not in a file: the scratchpad is writable by the
-subagent too. When the kept block text or a kept hash is no longer in this
-session's context word for word (for example after a context compaction),
-stop as on a difference: a block read again or a hash rebuilt compares
+Take the state with the `worktree-state` subcommand of the decision tool,
+called and read as `_lib/decide-tool.md`, "The state check call", says: the
+review run's first call, before its first launch, pins the `origin/main`
+commit, and every later call of the same review run uses that commit. It prints one line per part,
+`<part> <sha256>`, eleven in all. A call that fails, a build failure
+included, cannot compare the state: stop as on a difference, as that
+section says.
+
+The tool's contract (the comment at the top of
+`internal/decide/worktree_state.go` on `origin/main`) says what each part
+records. In short, the parts follow what `fixprguard` compares for the same
+reason (`docs/dev/guides/fixprguard_guide.md`, sections 5 and 7.1): the
+settings git reads except other branches' (`config`), the five files git
+reads from the `info` places (`info`), the hooks directory (`hooks`), the
+work tree (`status`), HEAD and its branch (`head`), the paths with a
+skip-worktree or assume-unchanged flag (`flags`), the ignored files of the
+watch list and the `.git` entries git does not report (`watched`), and
+`.claude/settings.local.json` (`settings`). It adds three that `fixprguard`
+does not compare: the replace refs (`replace`), which `git show` and
+`git log` would follow; an operation in progress in this worktree's git
+directory (`ops`), which would turn the session's next commit into a merge
+or a cherry-pick; and the index's entries with the tree `git write-tree`
+builds from a copy of it (`index`), which the cached trees of the index
+decide and `git status` does not show. The tool reads the settings, `info`,
+and the hooks before it runs a git command that could run a hook or a
+filesystem monitor, and runs every git with hooks and the filesystem
+monitor off. Keep the pinned commit and the hashes in this session's
+context, not in a file: the scratchpad is writable by the subagent too.
+When the pinned commit or a kept hash is no longer in this session's
+context word for word (for example after a context compaction), stop as on
+a difference: a commit resolved again or a hash taken again compares
 nothing.

 - **Before the launch:** take the state (launch entry step 6). The work tree
-  is clean then (`_lib/local-cli-review.md` step 1).
+  is clean then (`_lib/local-cli-review.md` step 1). A later launch of the
+  same review run takes it with the pinned commit.
 - **Exit comparison:** at every exit of the review (the result, the timeout
   after stopping the subagent, an error, and before a second call), take the
   state again and compare every part. On any difference, use no result,
````

Diff record (AC-34):

- Compared paths: `.claude/commands/_lib/harness-claude.md`, `.claude/commands/_lib/harness-antigravity.md`
- Merge-base: `7aa3a436fc55c19f83cce9cfd5a31a5e263a6a58`
- Compared commit: `e7ec0bcd39b51c6117e2b4434d44a16d6ec0f6ff`

Path diff:

````text
diff --git a/.claude/commands/_lib/harness-antigravity.md b/.claude/commands/_lib/harness-antigravity.md
index 8b8f08ecb0c90b3c3e9430b93c45b0a58768ed03..a714cde5c52d64530900e5910fd73b02b77ffd15 100644
--- a/.claude/commands/_lib/harness-antigravity.md
+++ b/.claude/commands/_lib/harness-antigravity.md
@@ -98,9 +98,9 @@ Use `run_command`. Antigravity runs commands inside an OS sandbox by default
    loopback sockets. Once a kind is confirmed blocked in the current session,
    subsequent single commands of that kind may set `BypassSandbox: true`
    directly while all other kinds remain `BypassSandbox: false`.
-3. **One command per elevation:** a single repository decision or state-check
-   script invoked as `bash <script>` counts as one command; a run of the
-   decision tool's launcher (`_lib/decide-tool.md`) is one too. Never chain file
+3. **One command per elevation:** a run of the decision tool's launcher
+   (`_lib/decide-tool.md`), the state check call's included, counts as one
+   command. Never chain file
    edits, builds, or tests onto an elevated command with `&&` or `;`.
    **`long-run` exception:** the added `; echo $? > "<dir>/status"` part of a
    `long-run` (section 11) is the only thing that may be joined with `;`,
@@ -122,6 +122,76 @@ Use `run_command`. Antigravity runs commands inside an OS sandbox by default
    lets the kind be decided independently of the harness (rule 9 of
    `_lib/harness.md`, "The `long-run` contract").

+5. **The state check's mode is decided once per review run:** try each
+   line of the run's first state check call (`_lib/decide-tool.md`, "The
+   state check call") in the sandbox first, as rule 1 says, and elevate it
+   only when the sandbox refuses it, as rule 2 says. Run every later state
+   check call of the same review run (the exit comparisons, the comparisons
+   before each later commit, and a new baseline before a later launch) in
+   the modes that first call succeeded in, and
+   never run a call that fails again in the other mode: the failure stops
+   the review as a difference does. This is the one exception to rules 1
+   and 2 ([ADR-0055](../../../docs/dev/adr/0055-harness-independent-commands.md),
+   decision 3): an elevated retry after the worker ran would start a clean
+   filter the worker planted outside the sandbox.
+
+### A time limit on one command
+
+`run_command` has no parameter that stops a command after a time limit:
+`WaitMsBeforeAsync` only moves a command to a background task, and
+`NotificationTimeoutSeconds` only sends a notification that it still runs
+(checked on 2026-12-05 with Antigravity CLI 1.5.24). When a document asks
+for a limit on a command (the state check call of `_lib/decide-tool.md`,
+10 minutes on each line), make the limit this way. The limit counts from
+the start of the call, and every step before the timer starts is part of
+it: the wait before the command becomes a background task, and the time
+between that result and the `schedule` call. A command that ends after the
+limit from its start is a failure even when it ended normally.
+
+1. Call `run_command` with `WaitMsBeforeAsync: 10000`, so a call that ends
+   within 10 seconds returns at once. When the result carries no task ID,
+   the command ended within that time: read its exit status and output,
+   and start no timer. (The check above started its
+   command with `500`; a longer wait only changes when the command becomes
+   the background task of step 2.)
+2. When the result carries `Tool is running as a background task with task
+   id: <ID>`, measure the time since the call started immediately before
+   this step's `schedule` call, from the two timestamps. Start a timer with
+   `timer-wait` (section 9),
+   `schedule(DurationSeconds: <the limit in seconds less that elapsed
+   time>, TimerCondition: "never", Prompt: ...)`, naming the task ID in its
+   prompt, and wait for whichever comes first: the system message
+   `Task id "<ID>" finished with result:`, whose `Command exited with code
+   <n>.` is the command's exit status, or the timer. The timer and the
+   elapsed time then last no longer than the limit. When no time is left,
+   start no timer and go to step 4 at once: the command has already run
+   longer than the limit.
+3. When the command finishes first, cancel the timer with
+   `manage_task(Action: "kill", TaskId: <timer ID>)` and read the result.
+4. When the timer ends first, read the task's `status` with `manage_task`;
+   unless it is already `CANCELED`, stop the command with
+   `manage_task(Action: "kill", TaskId: <ID>)`. Either way the command
+   failed at its limit, even when it finished in the moment before the
+   kill: treat it as the failure the document names.
+   Stopping it this way stopped its child processes too, inside and outside
+   the sandbox (checked as above with
+   `bash -c 'sleep 901 & sleep 902; wait'`: no `sleep` was left).
+
+Whether the harness keeps a command's standard output apart from its
+standard error was not checked above, on either path. Take the output only
+from what the harness returns for the command (step 1) or the task (step
+3). When it returns one output for both streams, read that output where
+the document reads standard output: the state check's success writes
+nothing to standard error, so a merged output of another form fails as an
+output of another form does, and its first line stands for the first line
+of standard error in the report. When it returns no output for a line
+whose standard output the document reads (the state check call's first
+and third lines), the result cannot be read: treat it as the failure the
+document names. A line whose standard output goes to a file (the second
+line, which writes the launcher to a file) returns none on success: there read only
+the exit status, and treat any output it returns on exit `0` as a failure.
+The harness's own note that a command printed nothing is not output.
+
 ### Prohibited Commands

 Because Antigravity has no repository-enforced mechanical `deny` file, the
@@ -211,8 +281,8 @@ subagents via `swarm` (`workspace: "inherit"`), using the `Model` from
   - **Fail-Closed exception:** follow section 8 step 8 — finish killing owned
     helpers and always run the exit state check before stopping; if an
     unauthorized helper worker was detected or the exit state check reports any
-    difference (or the baseline is missing), discard all results and stop the
-    calling command Fail-Closed immediately.
+    difference (or its call fails, or the baseline is missing), discard all
+    results and stop the calling command Fail-Closed immediately.

 ## 8. pinned-worker

@@ -272,10 +342,12 @@ Execute every `pinned-worker` invocation in this exact sequence:
    as a single elevated command when running a post-merge check) so `.git/index`
    is untouched after the state check and huge diffs are never truncated in the
    main conversation.
-5. **Pre-launch worktree state check:** run the worktree state check and keep
-   the script text and all baseline hashes in this session's context (never
-   only in a scratchpad file). If the baseline cannot be taken or is lost after
-   compaction, stop Fail-Closed.
+5. **Pre-launch worktree state check:** run the worktree state check with
+   the state check call of `_lib/decide-tool.md` (its mode decided as rule 5
+   of section 4 says) and keep the pinned commit, all baseline hashes, and
+   the modes the first call kept in this session's context (never only in a scratchpad file). If the call
+   fails, or the baseline cannot be taken or is lost after compaction, stop
+   Fail-Closed.
 6. **Launch worker and verify JSON `"model"`:** call
    `swarm(action: "add", name: "<unique>", model: "<Model>", workspace: "inherit", brief: ...)`.
    The brief must:
@@ -303,7 +375,7 @@ Execute every `pinned-worker` invocation in this exact sequence:
    - On a transient `add` or execution error or usage limit: bring active
      workers to 0 (finish or kill any sibling parallel worker), run step 8's
      unauthorized-helper check and exit state check (stop Fail-Closed on any
-     unauthorized helper or state difference), and retry at most ONCE. Keep an
+     unauthorized helper, state difference, or failed state-check call), and retry at most ONCE. Keep an
      already-running 30-minute timer active across the single retry (so total
      supervision stays bounded by 30 minutes and no duplicate timer is created;
      if `add` failed before the timer started, start the timer once the retry's
@@ -311,7 +383,7 @@ Execute every `pinned-worker` invocation in this exact sequence:
      the timer) and fail without substituting another model (high-model review
      → Fail-Closed stop; cross-check / post-merge check → `not run` with reason
      `unavailable`; escalation → `ask`). Never retry on model mismatch,
-     timeout, or state-check difference.
+     timeout, state-check difference, or failed state-check call.
 7. **Supervise timeout and collect output (first-turn safe, no TOCTOU):**
    - Start a 30-minute timer via `timer-wait`
      (`schedule(DurationSeconds: 1800, TimerCondition: "never", Prompt: ...)`)
@@ -340,8 +412,8 @@ Execute every `pinned-worker` invocation in this exact sequence:
 8. **Mandatory cleanup, unauthorized-helper check, and exit state check (on
    EVERY exit: completion, mismatch, error, timeout, or caller stop):**
    - Call `swarm(action: "kill", name: ...)` for every worker launched in this
-     run. For parallel high-model discovery workers, a model mismatch or
-     state-check difference on either worker kills BOTH immediately without
+     run. For parallel high-model discovery workers, a model mismatch,
+     state-check difference, or failed state-check call on either worker kills BOTH immediately without
      retrying.
    - Cancel every active timer with `manage_task(Action: "kill", TaskId: ...)`
      (except when pausing to perform the single retry of step 6 with the same
@@ -370,9 +442,9 @@ Execute every `pinned-worker` invocation in this exact sequence:
        running it).
    - Run the exit worktree state check (including when an unauthorized helper
      was detected). If any unauthorized helper was detected, or if any part
-     differs (or the baseline is missing), discard all results, report any
-     detected unauthorized helper(s) and state-check differences, and stop
-     Fail-Closed immediately (even on `wrong-model`, `timeout`, or
+     differs (or the call fails, or the baseline is missing), discard all
+     results, report any detected unauthorized helper(s) and state-check
+     differences, and stop Fail-Closed immediately (even on `wrong-model`, `timeout`, or
      `unavailable` exits).
 9. **Validate post framing and record cost:**
    - Across all board posts after `pre_launch_seq` (paginating `read_board`
@@ -429,7 +501,9 @@ Implements the contract of `_lib/harness.md`, "The `long-run` contract".
   because the stop does not resume the waiting session (below).
 - **CAP of 30 minutes (rules 8 and 9, item 1):** only when `run_command`
   returned a task ID, start a 30-minute timer with `timer-wait`
-  (`schedule`), naming the task ID and the per-run directory in its prompt.
+  (`schedule`), counting from the start of the call as "A time limit on one
+  command" counts it, and naming the task ID and the per-run directory in
+  its prompt.
   When the timer ends first and `status` holds no exit status, read the
   task's `manage_task` `status` first: `CANCELED` means the user already
   stopped it (`interrupted`, no kill); otherwise stop the command with
diff --git a/.claude/commands/_lib/harness-claude.md b/.claude/commands/_lib/harness-claude.md
index 912522cda17e03dfe88e5dccc5756837f50cb5b1..466b7f9ced6711ed5049f0814c268754b93e78fb 100644
--- a/.claude/commands/_lib/harness-claude.md
+++ b/.claude/commands/_lib/harness-claude.md
@@ -45,6 +45,15 @@ Use `Bash`.
 - Follow `.claude/commands/_context.md` ("Passing a title to `gh`") whenever
   passing a PR title to `gh` so shell expansion cannot leak environment
   variables.
+- **A time limit on one command:** when a document asks for a limit of at
+  most 10 minutes on a command (the state check call of
+  `_lib/decide-tool.md`), run it in the foreground with `Bash`'s `timeout`
+  set to that limit in milliseconds (600,000 for 10 minutes). When the
+  result says the command was stopped at the limit, treat it as the failure
+  the document names. When it says the command moved to the background
+  instead, stop it with `TaskStop` (load it with `ToolSearch`,
+  `select:TaskStop`, before its first use) and treat it as the same
+  failure.

 ## 5. web-lookup

@@ -94,24 +103,28 @@ Look up `Model` and `Verification pattern` in `.claude/commands/_context.md`
 - **Worktree state check:** take the worktree state check before launch,
   compare all parts on every exit (completion, mismatch, error, timeout, or
   caller stop), and run the post-exit comparison before subsequent commits as
-  required by the calling procedure. Keep the check script text and baseline
-  hashes in session context (never only in scratchpad). On any difference or
-  missing baseline, discard all results and stop Fail-Closed immediately.
+  required by the calling procedure, each with the state check call of
+  `_lib/decide-tool.md`. Keep the pinned commit and baseline hashes in
+  session context (never only in scratchpad). On any difference, a failed
+  call, or a missing baseline, discard all results and stop Fail-Closed
+  immediately.
 - **Timeout and retry:** pair the launch with a 30-minute (1,800-second)
   timer (`timer-wait`). Cancel the timer via `TaskStop` on every exit path.
   Retry at most once on a transient error or usage limit; never retry on model
-  mismatch, timeout, or state-check difference.
+  mismatch, timeout, state-check difference, or failed state-check call.
 - **Parallel workers (high-model review):** launch both discovery workers in
   parallel; if either fails model verification or triggers a state-check
-  difference, stop all active workers with `TaskStop`, cancel the timer, run
+  difference or a failed state-check call, stop all active workers with `TaskStop`, cancel the timer, run
   the exit state check, and stop Fail-Closed.
 - **Failure contract (never substitute another model):**
   - High-model review: Fail-Closed stop (no PR, no push, no fix commits).
   - Cross-check partial review / post-merge check: Fail-Open `not run`
     (`unavailable`, `timeout`, `wrong-model`, or `unreadable`), except a
-    state-check difference which stops Fail-Closed.
+    state-check difference or a failed state-check call, which stops
+    Fail-Closed.
   - PR-review escalation: Fail-Safe `ask` on unavailability, mismatch, timeout,
-    or invalid JSON; Fail-Closed stop on state-check difference.
+    or invalid JSON; Fail-Closed stop on a state-check difference or a failed
+    state-check call.
 - **Cost recording:** record duration (seconds from notification `duration_ms`
   or wall-clock elapsed time) and total tokens (`subagent_tokens`, or `unknown`
   when absent).
````

### 7.3 Antigravity で確かめた結果（PR-4 で記入）

2026-12-05 に、人が Antigravity CLI 1.5.24 のセッションで確かめた。

-   **時間の上限のかけ方:** `run_command` には、コマンドを止める時間の上限の引数がない。引数は `CommandLine`・`WaitMsBeforeAsync`（500〜10000 ミリ秒。過ぎるとバックグラウンドのタスクにするだけ）・`toolSummary`・`BypassSandbox`・`IsDaemon`・`NotificationTimeoutSeconds`（まだ走っているという通知を出すだけ）で、どれもコマンドを止めない。そのため、上限は `WaitMsBeforeAsync: 500` でバックグラウンドのタスクにし、そのタスクの ID を書いた `schedule(DurationSeconds: <上限の秒数>, TimerCondition: "never")` のタイマーで作る。`harness-antigravity.md` は、10 秒以内に終わる呼び出しがそのまま結果を返すように `WaitMsBeforeAsync: 10000` を使う（待つ時間は、いつバックグラウンドのタスクになるかだけを変える）。`run_command` の結果が標準出力と標準エラーを分けて返すかは、すぐ返る場合もバックグラウンドのタスクの場合も確かめていないので、`harness-antigravity.md` は、どちらの場合も、1 つにまとめて返された出力を標準出力として読む（状態チェックは成功のとき標準エラーに何も書かないので、まとめた出力でも、11 行の形でなければ失敗になる）。標準出力を読む行（1 行目と 3 行目）で出力が返らないときは失敗として扱う。標準出力をファイルに書く 2 行目は、成功のとき出力がないので、終了コードだけを読み、終了コード 0 で出力が返ったときを失敗とする。
-   **上限を過ぎたコマンドの止め方:** タイマーが切れたときに、`manage_task` の `status` を読み（`RUNNING`）、`manage_task(Action: "kill")` で止める。止めた後の `status` は `CANCELED` だった。
-   **確かめたコマンドと結果:** `bash -c 'sleep 901 & sleep 902; wait'` を、60 秒のタイマーで止めた。`BypassSandbox` が `false` と `true` のどちらでも、`run_command` はバックグラウンドのタスクの ID を返し、kill の後の `pgrep -fl 'sleep 90[12]'` は何も出さずに 1 で終わった（子プロセスを含めて残らなかった）。サンドボックスの中の `pgrep` はプロセスの一覧を読めずに 3 で終わったので、`BypassSandbox: true` で走らせた。

### 7.4 時間の測定の記録（PR-3 で記入）

2026-12-04 11:40（JST）に、git 2.50.1（Apple Git-155）、Go 1.27.1、Apple M3 Pro の macOS で測った。測ったときの負荷平均は 47〜54 で、ほかのセッションが並行して動いていた。

設計書 1.4 と同じく、このブランチの HEAD（`a3a46df0`。Go のコードは `worktree-state` を足した `fb132841` と同じ）から起動スクリプトを取り出し、HEAD を `<commit>` にして、この worktree で起動スクリプトの全体の時間を測った。新しい実行の識別子での 1 回目が、キャッシュのないビルドである。`worktree-state` 自体の実行の時間は、キャッシュのある呼び出しでの `worktree-state` と存在しないサブコマンドの時間の差である。

| 測ったもの | 時間 |
|---|---|
| キャッシュのないビルド（存在しないサブコマンド、終了コード 1） | 3.57 秒 |
| キャッシュのあるビルド（存在しないサブコマンド、終了コード 1） | 1.09 秒・1.08 秒・1.07 秒 |
| キャッシュのある `worktree-state`（終了コード 0） | 1.25 秒・1.22 秒・1.19 秒 |
| `worktree-state` 自体の実行（上の 2 行の差） | 0.12〜0.16 秒 |

ビルドの時間は設計書 1.4 の実測と同じ桁であり、共有のパッケージが加わっても変わらなかった。`worktree-state` 自体は、シェル版のブロック（0.4〜0.5 秒）より短い。

### 7.5 一時的なスクリプト

AC-30 の「どの手順の文書にも状態をとる bash のブロックは残らない」は、変更の前後の関係ではなく、結果の状態の性質である。PR-4 の差分の外の文書も見る必要があり、削除の確かめは一度きりなので、恒久のテストではなく一時的なスクリプトで確かめる。

- **Script:** `docs/tasks/0152_cross_check_state_check/_checks/no_state_block.sh`。`.claude/commands/` と `.agents/skills/` の Markdown の bash のコードブロックに、作業ツリーの状態をとってハッシュにするブロック（シェル版の状態チェックのブロックと同じ働きのもの）がないことを確かめる。AC-30 を確かめる。
- **Checks:** 状態をとるブロックがあれば失敗すること、ないときは成功すること。各検査は、少なくとも 1 つの壊し方で失敗することを確かめる。
- **Planned runs:** PR-4 を作る前に、`/runplan` が走らせる。
- **Tests:** コミットしない。
- **Breakage record:** スクリプトの中身を `51a317d140b900219352f1c6a423f0e7a22c3f31` で確かめた（壊し方は作業ツリーにだけ加え、確かめた後に戻した）。レビューでスクリプトを直したので、前の記録（`a5d0d8bd` で確かめたもの）を置き換えた。
    -   **状態をとるブロックがあれば失敗すること:** `.claude/commands/_lib/cross-check-review.md` を merge-base（`7aa3a436fc55c19f83cce9cfd5a31a5e263a6a58`）の中身に戻すと、`.claude/commands/_lib/cross-check-review.md:816` を出して終了コード 1 で終わった。
    -   **ないときは成功すること（読めない入力では成功としない）:** `.claude/commands/japrose.md` の末尾に閉じない bash のコードブロックを足すと `unclosed code block` を出して、チルダの囲みのブロック（中で `shasum` を走らせるもの）を足すと `tilde fence` を出して、どちらも終了コード 2 で終わった。壊し方を戻すと、`no-state-block: PASS: no state block in 40 files` を出して終了コード 0 で終わった。
- **Run record:** PR-4 を作る前に `a53db076e41ce66d96049834ae57bd9ed7b4cfc9` で走らせ、成功した。その後、Gemini のレビューの修正で手順の文書が変わったので、`d7b7b4ef8e32e0f35f310d06ea208ab826cd79d5` で走らせ直した。どちらも終了コード 0 で終わり、次を出した（状態をとるブロックは、どの手順の文書にも残っていない）。

    ```text
    no-state-block: PASS: no state block in 40 files
    ```

---

## 8. 完了基準

-   **機能:** 7.1 の表のすべての AC が、記載の検証で確かめられている。
-   **品質:** 各 PR でグリーンゲート（`make test && make lint`）と `make deadcode` が通る。テストの削除の commit に `coverage-compare: PASS` の記録がある。
-   **セキュリティ:** 状態チェックの標準出力と標準エラーにパスや値が出ないこと（AC-21）、hook・filesystem monitor・通信を起動しないこと（AC-16・AC-17・AC-19）が、テストで確かめられている。
-   **文書:** `fixprguard_guide.md`、`package_reference.md`、`dev_tools.md`、`CLAUDE.md`、手順の文書、`review_system.md` が、それぞれの PR で合わせてある。

---

## 9. 次のステップ

-   PR-4 のマージの後、issue #1297 を閉じる（`/runpr` が最後のプランの PR の後に扱う）。
-   git が新しい助言を出すようになったら、`origin/main` のツールを直す PR で `-c` を足す（設計書 9 章）。

## 変更履歴

- 2026-12-04 承認（isseis、#1316）
- 2026-12-04 セッション中の再承認：追跡しているファイルの中身を status のパートで記録する（isseis、#1333）
- 2026-12-04 セッション中の再承認：追跡しているディレクトリの .git を watched のパートで記録し、サブディレクトリのキャッシュされたツリーの偽装を受け入れる危険とする（isseis、#1333）
