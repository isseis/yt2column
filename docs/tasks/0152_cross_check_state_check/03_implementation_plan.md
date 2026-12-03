# 実装計画書：クロスチェックの状態チェックを Go で書き直し、fixprguard の比べる処理とまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-03 |
| Review date | - |
| Reviewer | - |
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

-   **PR の分け方:** 設計書 8 章の 2 つの PR のうち、ツールの PR（設計書の PR-1）を、本書では PR-1〜PR-3 の 3 つに分ける。手順の PR（設計書の PR-2）は、本書の PR-4 である。設計書と本書の PR 番号は、次のとおり対応する。設計書の決定 12 など、設計書が「PR-2」と書く箇所は、本書の PR-4 を指す。

    | 本書 | 設計書 | 中身 |
    |---|---|---|
    | PR-1 | PR-1 の 8 章 1.1 | 共有のパッケージを作り、`fixprguard` の関数とテストを移す（振る舞いを変えない） |
    | PR-2 | PR-1 の 8 章 1.2 | エントリの記録を F-001 に合わせ、`info` を 5 つのファイルにし、基準値を `v4` にする |
    | PR-3 | PR-1 の 8 章 1.3〜1.5 | `worktree-state` を足し、起動スクリプトと規約の文書を合わせ、時間を測る |
    | PR-4 | PR-2 | 手順の文書を書き換え、シェル版のテストを消す |

-   **ツールと手順の順序:** PR-4 は、PR-3 が `main` に入った後に始める（`docs/dev/conventions/dev_tools.md` の Rule 4、要件書 4.4 節）。PR-3 が入ってから PR-4 が入るまでは、手順はシェル版のブロックを使い続ける。
-   **設計の詳細は設計書を参照する:** 型・関数の形は設計書 3.1.2、記録の規則は 3.1.3〜3.1.5、パートの求め方は 3.2.2〜3.2.6、失敗の分類と標準エラーの文は 4 章のとおりとし、本書では繰り返さない。名前は設計書の例を使うが、実装で変えてよい（設計書 3.1.2）。名前を変えたときは、本書の該当箇所も同じ commit で直す。
-   **Go のソースの言語:** コメント・識別子・文字列リテラルは英語で書く。日本語のリテラルは足さない。

### 1.3 既存コード調査結果（基準コミット `e6b95b98`）

`origin/main`（`e6b95b985c9d83af69a5d414d14469be3204775e`）で確かめた。設計書が行番号を確かめた `cafd2735` から、本書で扱う `internal/fixprguard`・`internal/decide`・`internal/cmdrunner`・`internal/devscripts`・`cmd/fixprguard`・起動スクリプト・`docs/dev/conventions/` には差分がない（`git diff --stat cafd2735 e6b95b98` は `internal/chief` と `CLAUDE.md` の別の節だけを挙げた）。そのため、設計書の `file:line` はそのまま使える。

-   **移す関数と、`internal/fixprguard` の中の呼び出し元**（`rg` で確かめた。テストを除く）:
    -   `locateGitDirs`（`gitstate.go:189`）: `CheckState`（`:587`）と `Baseline`（`:774`）。`WorktreeDir` の `joinName`・`resolveLocation`（`workdir.go:34`・`:44`）を使う。`fixprguard` は `CurrentDir()`（`"."`）で呼ぶので、`gitstate.Locate` は `"."` のような相対の最上位も今と同じ結果で受け付ける必要がある。
    -   `openRegular`（`gitstate.go:233`）: `readSmallFile`（`:258`）、`fileSHA256`（`:418`）、`write.go:29`、`changes.go:383`、`worktree.go:553`、`ignored.go:596`。`OpenRegularFile`（`:254`）は `cmd/fixprguard/main.go:725` が使う。
    -   `writeField`（`threads.go:431`）: `threads.go:412`〜`:427`、`changes.go:99`〜`:102`、`ignored.go:508`・`:509`、`gitstate.go` の記録の関数。`internal/coveragecompare/output.go` にも同じ名前の別の関数があるが、別のパッケージで、このタスクでは変えない。
    -   `digestPathType`・`digestPath`・`fileSHA256`・`digestEntry`・`hooksDigest`・`gitDirsDigest`・`infoDigest`（`gitstate.go:280`〜`:428`）: `fileDigests`（`:501`）と `hooksState`（`:550`）からだけ呼ばれる。
    -   監視の一覧（`ignored.go:43`〜`:167`）: `isWatched` は `selectTargets`・`walkIgnoredDir` など（`ignored.go:380`・`:448`・`:483`）、`foldEqual` は `checkTopDirGitNames`（`:411`）、`goBuildInputSuffixes` は `scope.go:60`・`:148` も使う。`WatchListPatterns`（`ignored.go:71`）は `cmd/fixprguard/docs_test.go:644` だけが使う。
    -   `parseIgnoredListing`・`validListedPath`（`ignored.go:327`〜`:362`）: `scanTargets`（`:298`）。
    -   `validOID`（`gitstate.go:140`）: `ParseBaseline`（`:113`）、`headState`（`:643`）、`commitObject`（`:676`・`:681`）、`remoteOID`（`:740`）。
    -   `nextConfigEntry`・`splitConfigName`（`configlist.go:63`・`:101`）: `configListDigest`（`configlist.go:29`）。
-   **移すテスト:** 移す関数を直接呼ぶテストは、`internal/fixprguard/ignored_test.go` の `TestIsWatched`（`:31`）・`TestFoldEqual`（`:132`）・`TestWatchListPatternsMatch`（`:156`）・`TestParseIgnoredListing`（`:263`）だけである。`internal/fixprguard/gitstate_test.go` には `locateGitDirs` などを直接呼ぶテストはなく、`TestBaselineDetectsChange`（`:87`）などが `Baseline` を通して確かめている。設計書 3.7 の「直接呼ぶテストは移す」は、これらには当たらない。`changes_test.go:194` の `openRegular` の FIFO のテストは、`fixprguard` に残す薄い包みを確かめるので残す。`configlist_test.go` の 2 つのテストは `configListDigest` を通して確かめるので残し、項目の分け方の単体テストを共有のパッケージに新しく書く。
-   **AC-25 の既存のテスト:** `TestGitNotLaunchedAfterConfigChange`（`gitstate_test.go:378`）と `TestConfigFileTypeCheckedBeforeGit`（`:419`）が、設定を比べる前に起動する git を数えている。PR-2 で、加わった `info` のファイルについて同じ形のケースを足す。
-   **`decide` の git:** `internal/decide/git.go:46` の `gitEnv` は設定のスコープを無効にする。`newGitClient`（`:69`）は `MaxOutput: 0` で、`StderrIsFailure`・`ProcessGroup` を使わない。状態チェックは、どちらも使わず、自分の git の実行の経路を持つ（設計書の決定 4・7・9）。`isHex40`（`git.go:29`）は 40 桁だけを受け付ける。
-   **`cmdrunner`:** `GitHardening`（`internal/cmdrunner/git.go:19`）は `--no-pager`・`--no-replace-objects` と 6 つの `-c` を返す。呼び出し元は 13 のパッケージにあり、テストは `TestGitHardeningReturnsFreshSlice`（`git_test.go:27`）だけである。`Options` の `MaxOutput` は標準出力と標準エラーの両方に掛かる（`runner.go:38`〜`:57`）。
-   **`decide` のテストの補助:** `internal/decide/test_helpers.go` の `repoFixture`（`newRepoFixture`）が、`HOME` と `TMPDIR` を分けた一時リポジトリを作る。状態チェックのテストもこれを使う。
-   **起動スクリプトのテスト:** `internal/devscripts/decide_launcher_test.go` の `TestDecideLauncherOfflineAndStdlibOnly`（`:270`）が `EXTRACT_PATHS` と `./cmd/decide` の依存を照合する。`TestDecideLauncherRealDecide`（`:226`）は、本物の `decide` を起動スクリプトから呼ぶ。AC-23 のケースはここに足す。
-   **基準値の版の例:** `v3` は、`internal/fixprguard/gitstate.go:32`、`cmd/fixprguard/main_test.go:32`・`:380`、`cmd/fixprguard/test_helpers.go:549`、`docs/dev/guides/fixprguard_guide.md` の `v3....` の 7 か所（`:159`・`:177`・`:178`・`:201`・`:215`・`:225`・`:715`）にある。
-   **手順の文書の「state check」の参照:** `rg -n -i 'state check|state-check' .claude/commands` は、設計書 3.5.3 の文書のほかに、`_lib/local-cli-review.md:155` を挙げた。そこは「The state check」の節を名前で指すだけで、ブロックを前提にする語句はない。PR-4 では、設計書 3.5.3 の文書とあわせて、ほかに直すところがないかを読む。
-   **シェル版のテスト:** `internal/devscripts/cross_check_state_docs_test.go` の補助（`crossCheckStateParts`・`crossCheckStatePartsIn`・`crossCheckStateBlock`）は、このファイルの中だけで使われる。`crossCheckReviewPath` は `review_records_test.go:55` にあり、ほかのテストも使うので残る。
-   **dead code:** `make deadcode` はテストも根に含めて調べる。PR-1・PR-2 で足す共有のパッケージの関数は、その PR の `fixprguard` かテストから呼ばれる必要がある。`worktree-state` だけが使う関数（`ParseConfigList` の値だけの形、`Entry` の問い合わせなど）は、使う PR か、単体テストを書く PR で足す。
-   **型による強制:** 設計書は、`Dirs`・`Entry`・`ConfigItem` を、公開しない欄を持つ型にし、零値を不正とする列挙型（`InfoFile`・`Kind`・`ConfigListForm`・`LocateReason`）で選ぶ（設計書 3.1.2）。`internal/gitstate` は葉のパッケージで、外のパッケージは欄を書けない。本書は、パッケージの中の組み立ての経路を列挙するガードを足さず、この形をとる。

### 1.4 計画の際に決めたこと（2026-12-03）

1.  **ツールの PR を 3 つに分ける（人に尋ねて決めた）:** 1.2 の表のとおり分ける。
    -   **理由:** 設計書の PR-1 は、関数の移動・`fixprguard` の振る舞いの変更・新しいサブコマンドを 1 つの PR に含み、レビューの量が多い。振る舞いを変えない移動を先に入れると、PR-2 の差分は振る舞いの変化だけになる。どの分け方でも、ツールと手順を別の PR にする規則（Rule 4）は保たれる。
    -   **ADR:** なし。PR の分け方はこのタスクの中で閉じる。
2.  **`CLAUDE.md` の「Declare, don't infer」の例外を分けて書く（人に尋ねて決めた）:** `internal/gitstate` が内容で選ぶこと（監視の一覧の当てはめ、無視されたファイルの一覧の形、設定の一覧の項目の名前、`.git` と `commondir` のファイルの形）は、新しい例外として PR-1 で書く。`worktree-state` が読む git の出力（`ls-files -v` の印、無視されたファイルの一覧の末尾の `/`、`symbolic-ref` の ref の名前）と、たどるときに名前で選ぶこと（`.git`、`.claude/worktrees/`）は、既存の決定のツールの例外の範囲に PR-3 で足す。
    -   **理由:** 共有のパッケージは `fixprguard` も使うので、決定のツールの例外の中に書くと範囲を誤って示す。今の `fixprguard` の監視の一覧の当てはめを覆う例外もないので、移すときに書く。
    -   **ADR:** なし。`CLAUDE.md` の規則の本文の範囲の書き足しで、判断の仕組みは変えない。
3.  **git の選択肢は `cmdrunner` で分けて組み立てる（人に尋ねて決めた）:** `internal/cmdrunner` に、`GitHardening` から `--no-replace-objects` を除いた選択肢を返す関数を足し、`GitHardening` はその関数の結果に `--no-replace-objects` を加えて返す形にする。状態チェックは、新しい関数の結果に、助言を止める 2 つの `-c`（設計書の決定 7）を加えて使う。
    -   **理由:** `GitHardening()` の結果から文字列を見て要素を除くと、内容で振る舞いを選ぶことになる。`decide` に別の一覧を書くと、`GitHardening` に選択肢が足されたときにずれる。
    -   **ADR:** なし。設計書の決定 4 が計画に任せた組み立て方である。
4.  **Antigravity の時間の上限と止め方は、PR-4 の前に人が確かめる（人に尋ねて決めた）:** PR-4 の `/runplan` の前に、人が Antigravity のセッションで、`run_command` にコマンドの時間の上限をかける方法と、上限を過ぎたコマンドを止める方法を確かめる。PR-4 の `/runplan` は、始めにその結果を人に尋ねて 7.3 の欄に記録し、それに従って `harness-antigravity.md` を書く。そのため、PR-4 の `自動送信` は `hold` である。
    -   **理由:** 設計書 3.5.1 は、この方法を PR-4 の計画で確かめるとした。リポジトリの中にはその定めがなく、この計画を書くセッションでは Antigravity を動かせない。確かめないまま書くと、手順が誤った方法で止めようとする。
    -   **ADR:** なし。ADR-0055 の決定 3 の実現の方法で、このタスクの中で閉じる。
5.  **PR-1 で移すものと、PR-2 まで残すもの:** PR-1 は、今の振る舞いのまま使えるもの（場所を求める関数、ブロックしない開き方、欄の書き込み、種類だけの記録、hooks の記録、監視の一覧、無視されたファイルの一覧の検査、オブジェクト ID の検査、設定の一覧の項目の分け方）を移す。`infoDigest` と、F-001 に合わせて変える記録（`WriteEntry`・`DirDigest`・`InfoDigest`）は、PR-2 で共有のパッケージに足し、`fixprguard` の `infoDigest`・`digestPath` を消す。
    -   **理由:** PR-1 の差分を、振る舞いを変えない移動だけにするためである。
    -   **ADR:** なし。
6.  **テストを移す commit と消す commit を分ける:** 共有のパッケージにテストを足す commit と、`internal/fixprguard` から元のテストと関数を消す commit を分け、消す commit で `make coverage-compare` を走らせる（設計書 7.6）。
    -   **ADR:** なし。

### 1.5 実装の際に決めたこと

（`/runplan` が、実装の際に人と決めたことをここに記録する。）

---

## 2. 実装ステップ

各ステップの設計の詳細は、括弧の中の設計書の節を参照する。

### フェーズ 1: 共有のパッケージへの移動

振る舞いを変えずに、`fixprguard` の読み取りと記録の関数を `internal/gitstate` に移す（設計書 3.1.1、8 章 1.1）。

- [ ] **ステップ 1-1: `internal/gitstate` を作り、関数を移す**
  - 対象: `internal/gitstate/*.go`（新規）、`internal/fixprguard/gitstate.go`・`ignored.go`・`configlist.go`・`scope.go`・`threads.go`・`changes.go`・`write.go`・`worktree.go`・`errors.go`
  - 1.4 の決定 5 の関数を、設計書 3.1.2 の形で `internal/gitstate` に移す。`WriteEntryType` は今の `digestPathType` と同じ振る舞い、hooks の記録は今の `hooksDigest` と同じ振る舞いで移す。`ParseConfigList` は、この PR では `ConfigWithOrigin` の形だけを受け付ける（`ConfigValuesOnly` は PR-3 で足す）。
  - パッケージは標準ライブラリだけに依存させ、`internal/decide`・`internal/fixprguard` を import しない（設計書の決定 2）。
  - 番兵のエラーと `LocateError`（設計書 4.1）を定め、`fixprguard` の側で今のエラーの文に包み直す（設計書の決定 14）。`fixprguard` は `openRegular`・`OpenRegularFile` を、今と同じエラーを返す薄い包みとして残す。
  - `fixprguard` の `watchTopDirs` は、ディレクトリの名前を `gitstate.WatchTopDirs` から受け取り、`errClaudeGitName`・`errAgentsGitName` との組み合わせだけを持つ。`scope.go` は `GoBuildInputSuffixes` を参照する。
  - `fixprguard.WatchListPatterns` を消し、`cmd/fixprguard/docs_test.go:644` の照合の相手を `gitstate.WatchListPatterns` にする。
  - 成功の基準: `internal/fixprguard`・`cmd/fixprguard` の既存のテストが、期待を変えずに通る。
- [ ] **ステップ 1-2: 共有のパッケージのテストを足す**
  - 対象: `internal/gitstate/*_test.go`（新規）、必要なら `internal/gitstate/test_helpers.go`（`//go:build test`）
  - `ignored_test.go` の `TestIsWatched`・`TestFoldEqual`・`TestWatchListPatternsMatch`・`TestParseIgnoredListing` と同じ表を、共有のパッケージのテストとして書く。
  - `ParseConfigList`（`ConfigWithOrigin`）の受け付ける形と拒む形（区切りの欠けた末尾、空の一覧、空の名前、零値の `ConfigListForm`）、`Locate` の 6 つの `LocateReason`、`ValidObjectID` の単体テストを書く（設計書 7.1）。
  - 各テストは、確かめるものを壊して失敗することを確かめ、そのことを commit メッセージに書く（`CLAUDE.md` の Testing Strategy）。
- [ ] **ステップ 1-3: `internal/fixprguard` の移したテストを消す**
  - 対象: `internal/fixprguard/ignored_test.go`
  - `TestIsWatched`・`TestFoldEqual`・`TestWatchListPatternsMatch`・`TestParseIgnoredListing` を、1 つの commit で消す。この commit は、テストの削除だけを含む。
  - `make coverage-compare BASE=<親の commit>` を、10 分以上の時間の上限で走らせる。最後の行が `coverage-compare: PASS` であることを確かめ、出力を commit メッセージ（木の ID を変えない amend）と PR の説明に書く。
- [ ] **ステップ 1-4: 規約の文書を直す**
  - 対象: `docs/dev/conventions/package_reference.md`、`CLAUDE.md`
  - `package_reference.md` に `internal/gitstate` の行を足し、`internal/fixprguard` の行を、規則が移ったことに合わせて直す（設計書 3.6）。
  - `CLAUDE.md` の「Declare, don't infer」に、`internal/gitstate` の例外（1.4 の決定 2）を足す。範囲・理由・境界を、既存の例外と同じ形で書く。

### PR-1 作成ポイント: shared gitstate package extraction

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `refactor(0152): fixprguard の git の状態の読み取りを internal/gitstate に移す`

**レビュー観点**: 移した関数の振る舞いと fixprguard のエラーの文が変わっていないこと / 共有のパッケージが標準ライブラリだけに依存すること / テストの削除のカバレッジの比較の結果 / CLAUDE.md の新しい例外の範囲と境界

**実装モデル要件**: standard+high-review

**判定理由**: 信頼境界のガードである fixprguard の記録とエラーの経路を別のパッケージに移す、孤立した危険の高いステップ（1-1）で、上位のモデルより軽いモデルでは、移す途中でエラーの文や `"."` の最上位の扱いが変わり、ガードが黙って緩むおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: エントリの記録と `fixprguard` の `info`

エントリの記録を F-001 に合わせ、`fixprguard` の `info` を 5 つのファイルにし、基準値を `v4` にする（設計書 3.1.2〜3.1.4・3.3、8 章 1.2）。

- [ ] **ステップ 2-1: エントリ・hooks・`info` の記録を共有のパッケージに足す**
  - 対象: `internal/gitstate/*.go`
  - `WriteEntry`・`Entry`・`Kind`（設計書 3.1.3）、`DirDigest`・`HooksDigest`（3.1.4。hooks の記録を F-001 の規則に変える）、`InfoFile`・`InfoFiles`・`Dirs.Path`・`InfoDigest`（3.1.2）を足す。
  - 成功の基準: 2-2 のテストが通る。
- [ ] **ステップ 2-2: 共有のパッケージの記録のテストを書く**
  - 対象: `internal/gitstate/*_test.go`
  - 設計書 7.1 の「`--git-path` との照合」「エントリの記録」「hooks とディレクトリの記録」を書く。`--git-path` との照合は、通常のリポジトリと linked worktree で、`GIT_` で始まる変数を消した git の答えと比べる。
  - 権限のない読み込みのケースは、root で走るときは飛ばす（`internal/fixprguard/test_helpers_git.go` の `requireNonRoot` と同じ扱い）。FIFO のケースは、待たずに終わることをテストの時間の上限の中で確かめる。
- [ ] **ステップ 2-3: `fixprguard` を新しい記録に移し、基準値を `v4` にする**
  - 対象: `internal/fixprguard/gitstate.go`・`errors.go`、`internal/fixprguard/*_test.go`、`cmd/fixprguard/main_test.go`・`test_helpers.go`
  - `fileDigests` の `info` を `gitstate.InfoDigest` に、`hooksState` の記録を `gitstate.HooksDigest` に置き換え、`infoDigest`・`digestPath`・`fileSHA256`・`digestEntry` と、PR-1 で残した hooks の記録の写しを消す。`config` の設定ファイルの種類の記録は `WriteEntryType` のまま変えない（設計書 3.3）。
  - `baselineVersion` を `"v4"` にする。`cmd/fixprguard/main_test.go:32`・`:380` と `cmd/fixprguard/test_helpers.go:549` の `v3` を `v4` にする。
  - 設計書 7.4 のテストを足す: 加わった 3 つのファイル（`info/sparse-checkout`・`info/grafts`・`shallow`）のそれぞれで `check` が `info` で止まること、`v3` の基準値が `ErrInvalidInput` で拒まれること、`info` のファイルの権限のビットと hooks の symlink が指すファイルの権限のビットの変更で `check` が止まること。
  - AC-25: 加わった `info` のファイルを FIFO などに置き換えたときも、設定を比べる前に起動する git が `config --list` だけであることを、`TestConfigFileTypeCheckedBeforeGit` と同じ形のケースで確かめる。
  - 既存のテストのうち、期待が変わるのは `info`・hooks の記録と基準値の版に関わるものだけであることを、PR の説明に挙げる。
- [ ] **ステップ 2-4: `fixprguard_guide.md` を直す**
  - 対象: `docs/dev/guides/fixprguard_guide.md`
  - 5 章・7.1 節・8 章の `info` と hooks の記述を、5 つのファイルとエントリの記録に合わせる。`v3....` の 7 か所を `v4....` にする。
  - 基準値の版が変わるので、利用者が `fixprguard` を `main` から入れ直すこと（`make install-fixprguard`）を、ガイドに書く。PR の説明の冒頭にも書く。
  - 書いた 5 つのファイルの名前と場所が `gitstate.InfoFiles`・`Dirs.Path` と同じことを、コードと突き合わせて確かめる。ガイドの基準値の例の版を確かめる文書のテストが `cmd/fixprguard/docs_test.go` にあるかを調べ、なければ `baselineVersion` と照合するテストを足す。

### PR-2 作成ポイント: F-001 entry records and fixprguard baseline v4

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4

**推奨タイトル**: `feat(0152): エントリの記録を F-001 に合わせ、fixprguard の info を 5 つのファイルにして基準値を v4 にする`

**レビュー観点**: エントリの記録が設計書 3.1.3 の表のとおりであること / fixprguard の観測できる差分が AC-29 の範囲にとどまること / Dirs.Path が git の --git-path と同じ場所になること / ガイドの入れ直しの案内

**実装モデル要件**: high

**判定理由**: fixprguard の比べる範囲を広げつつ、ループした symlink などを止めずに記録するようにする、振る舞いの上げと下げを同時に行うセキュリティの関門の変更（2-1・2-3）で、上位のモデルより軽いモデルでは、記録の欄の取り違えや失敗にすべき読み込みの見落としで、ガードが改ざんを見逃すおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 状態チェックのサブコマンド

`decide worktree-state` を足し、起動スクリプトと規約の文書を合わせる（設計書 3.2・3.4・3.6・4 章、8 章 1.3〜1.5）。

- [ ] **ステップ 3-1: `cmdrunner` の git の選択肢を分ける**
  - 対象: `internal/cmdrunner/git.go`・`git_test.go`
  - 1.4 の決定 3 の関数を足し、`GitHardening` をその上に組み立てる。どちらも呼ぶたびに新しいスライスを返す（`TestGitHardeningReturnsFreshSlice` と同じ形のテストを新しい関数にも書く）。
  - 成功の基準: `GitHardening` の既存の呼び出し元のテストが、変えずに通る。
- [ ] **ステップ 3-2: 共有のパッケージに、状態チェックが使う形を足す**
  - 対象: `internal/gitstate/*.go`・`*_test.go`
  - `ParseConfigList` に `ConfigValuesOnly` の形を足し、`ConfigItem.Raw`・`BranchName` を状態チェックが使えるようにする（設計書 3.1.2、決定 13）。設計書 7.1 の「設定の一覧」のテストを、`ConfigValuesOnly` についても書く。
- [ ] **ステップ 3-3: `worktree-state` を実装する**
  - 対象: `internal/decide/worktree_state.go`（新規）、`internal/decide/decide.go`
  - ファイルの冒頭のコメントに、設計書 3.2.1 の契約を書く。
  - 設計書の決定 4（環境と選択肢、最上位で走らせること、`write-tree` の `core.hooksPath`）・決定 7（`StderrIsFailure` と 2 つの助言）・決定 9（5 分の期限、プロセスグループ、64 MiB の上限）・決定 10（別の goroutine と猶予）に従って git を走らせる経路を作る。`gitEnv` と `newGitClient` は使わない。
  - 設計書 3.2.4 の順序で、3.2.2 の 11 のパートを求める。形を解釈する出力は 3.2.3 の形だけを受け付ける。`index` は 3.2.5 の写しで、`watched` は 3.2.6 の集め方で求める。
  - 失敗は設計書 4.1 の番兵のエラー（`errRead` を新しく足す）と `statePartError` で表し、標準エラーの 1 行目を 4.2 の形にする。`cmdrunner` のエラーを文字列にして出さない。
  - `decide.go` の `runWithErr` に `worktree-state` の分岐を足し、パッケージのコメントのサブコマンドの一覧と「writes no files」に、設計書の決定 6 の例外を書く。
- [ ] **ステップ 3-4: `worktree-state` のテストを書く**
  - 対象: `internal/decide/worktree_state_test.go`（新規）、`internal/decide/decide_test.go`、必要なら `internal/decide/test_helpers.go`
  - 設計書 7.2 の表の各行と、7.3 のシェル版のケースを書く。`repoFixture` を使い、`Invocation` を組み立てて `runWithErr` を呼ぶ。
  - AC-03 は、要件書の表の各行を表駆動で確かめる。各行で、表のパートだけが変わること（`index`・`status`・`head` の行を除く）を、11 のパートのハッシュの集まりで確かめる。
  - AC-16・AC-17・AC-18 は、設計書 7.2 のとおり、キャッシュされたツリーを無効にしたインデックスで確かめる。`write-tree` の `-c core.hooksPath` を外すと AC-16 のテストが失敗すること、写しを使わずにインデックスに直接 `write-tree` を走らせると AC-18 のテストが失敗することを確かめる。
  - AC-22 は、期限をテストから小さくできる内部の値で確かめる。
  - 7.3 の `.claude/nested/.git/HEAD` などの行は、先に git がそのパスを一覧に出さないことを確かめてから使う（設計書 7.3）。
  - `decide_test.go` のサブコマンドの分岐のテストに `worktree-state` を足す。
  - 各テストは、確かめるものを壊して失敗することを確かめ、そのことを commit メッセージに書く。
- [ ] **ステップ 3-5: 起動スクリプトとそのテストを合わせる**
  - 対象: `.claude/commands/_lib/decide-launcher.sh`、`internal/devscripts/decide_launcher_test.go`
  - `EXTRACT_PATHS` に `internal/gitstate` を足す（設計書 3.4）。
  - `TestDecideLauncherRealDecide` に、起動スクリプトから `worktree-state` を呼んで 0 とハッシュの 11 行が返るケースと、引数を付けて 1 が返るケースを足す（AC-23）。
- [ ] **ステップ 3-6: 規約の文書を直す**
  - 対象: `docs/dev/conventions/dev_tools.md`、`docs/dev/conventions/package_reference.md`、`CLAUDE.md`
  - `dev_tools.md` の Rule 4 の契約の置き場所の一覧に `internal/decide/worktree_state.go` を足す。
  - `package_reference.md` の `internal/decide` の行に `worktree-state` を足す。
  - `CLAUDE.md` の決定のツールの例外の範囲に、1.4 の決定 2 の `worktree-state` の読み取りを足す。
- [ ] **ステップ 3-7: 時間を測って記録する**
  - 設計書 1.4 と同じ方法で、`origin/main` 相当のコミット（このブランチの HEAD を `refs/remotes/origin/main` に見立てた一時のリポジトリ）から起動スクリプトを取り出し、キャッシュのないビルドとキャッシュのあるビルドの時間、`worktree-state` 自体の実行の時間を、この worktree で測る。
  - 結果を、測った日時・環境とともに 7.4 の欄に記録する。

### PR-3 作成ポイント: decide worktree-state subcommand

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7

**推奨タイトル**: `feat(0152): 状態チェックのサブコマンド decide worktree-state を足す`

**レビュー観点**: git がセッションと同じ設定を読み、hook・filesystem monitor・通信を起動しないこと / 失敗したときに標準出力に何も出さず、標準エラーにパスや値を出さないこと / 期限と返らない読み込みの扱い / シェル版のテストのケースがすべて新しいテストにあること

**実装モデル要件**: high

**判定理由**: 信頼境界の外のワーカーが仕込んだ設定・FIFO・hook に対して git の起動と読み込みを守り、期限つきの並行処理を持つセキュリティの関門の新設（3-3・3-4）で、上位のモデルより軽いモデルでは、hook の起動や待ち続ける読み込み、一部だけの出力を見落とし、状態チェックが改ざんを見逃すか止まらなくなるおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: 手順の書き換え

PR-3 が `main` に入った後に、手順の文書を状態チェックのサブコマンドの呼び出しに書き換え、シェル版のテストを消す（設計書 3.5・3.7、8 章 2）。

- [ ] **ステップ 4-1: Antigravity で確かめた結果を記録する**
  - このステップの前に、人が Antigravity のセッションで、`run_command` にコマンドの時間の上限（10 分）をかける方法と、上限を過ぎたコマンドを止める方法を確かめる（1.4 の決定 4）。
  - `/runplan` は、始めにその結果を人に尋ね、確かめた日・Antigravity の版・方法を 7.3 の欄に記録して commit する。結果がないとき、または方法がないと分かったときは、`harness-antigravity.md` を書かずに止まり、人と決め直す（設計の変更として扱う）。
- [ ] **ステップ 4-2: `_lib/decide-tool.md` に状態チェックの呼び出しを書く**
  - 対象: `.claude/commands/_lib/decide-tool.md`
  - 冒頭のサブコマンドの説明と「The contract」の一覧に `worktree-state` を足し、「The state check call」の節を足す（設計書 3.5.1・3.5.2。固定したコミット、取り出し直し、実行の識別子、10 分の上限、Antigravity のモード、文脈から消えたとき、結果の読み方）。
- [ ] **ステップ 4-3: `cross-check-review.md` のブロックを置き換える**
  - 対象: `.claude/commands/_lib/cross-check-review.md`
  - 「The state check」の bash のブロックと、ブロックを書き出して走らせる指示を消し、`decide-tool.md` の呼び出しと結果の読み方を指す形にする。パートの説明は、ツールの契約を指す形に短くする。比べるパートの組（出口で 11、commit の直前で 7。AC-35）と、失敗したときの止まり方（AC-33）は残す。
- [ ] **ステップ 4-4: ほかの手順の文書を直す**
  - 対象: `.claude/commands/_lib/high-review.md`、`.claude/commands/_lib/pr-review-escalation.md`、`.claude/commands/_lib/harness-claude.md`、`.claude/commands/_lib/harness-antigravity.md`、`docs/dev/guides/review_system.md`
  - 設計書 3.5.3 の表のとおり直す。`pr-review-escalation.md` の基準 4 の関門の一覧に、`decide` の `worktree-state` と `internal/gitstate` を足す（設計書の決定 12）。`harness-antigravity.md` には、4-1 で記録した方法を書く。
  - 次の文書を読み、ブロックを前提にする語句（「block」「script text」「`bash <script>`」など）があれば直す: `.claude/commands/runplan.md`・`crosscheck.md`・`weakreview.md`・`_lib/local-cli-review.md`。
- [ ] **ステップ 4-5: `TestDecideToolCallForm` に状態チェックの呼び出しの形を足す**
  - 対象: `internal/devguard/review_records_test.go`
  - 設計書 3.7 のとおり、`decideRuns`・`decideToolNames`・`namesDecideTool` に `worktree-state` の呼び出しと名前を足す。出口と commit の直前の取り出しは、固定したコミットの印（`<pinned-commit>` など）で書き、その形は `_lib/decide-tool.md` の「The state check call」の節にだけ許す。
  - 印の形を節の外に書くと失敗すること、起動の前の呼び出しが `refs/remotes/origin/main` を解決しない形だと失敗することを確かめる。
- [ ] **ステップ 4-6: シェル版のテストを消す**
  - 対象: `internal/devscripts/cross_check_state_docs_test.go`
  - ファイルを消す commit を、ほかの変更と分ける。`make coverage-compare BASE=<親の commit>` を走らせ、結果を commit メッセージと PR の説明に書く（設計書 7.6）。
  - 設計書 7.3 の表（シェル版のテストのケースと、それを確かめる PR-3 のテスト）を、テストの関数名を添えて PR の説明に書く（AC-31）。
- [ ] **ステップ 4-7: AC-30 の差分を記録する**
  - 7.2 の差分の記録の枠に、`/runplan` が決まったコマンドの出力を記録する。

### PR-4 作成ポイント: state check callers move to decide worktree-state

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6 / 4-7

**推奨タイトル**: `docs(0152): 状態チェックを使う手順を decide worktree-state の呼び出しに書き換える`

**レビュー観点**: 1 回のレビューの実行のすべての呼び出しが固定したコミットを使うこと / 失敗がどの時点でも差分と同じに止まること / Antigravity のモードと時間の上限の書き方 / シェル版のテストのケースの対応表

**実装モデル要件**: standard+high-review

**判定理由**: 3 つのレビューの手順と 2 つのアダプタの信頼境界の関門を書き換える、セキュリティの関門の変更（4-2〜4-4）で、上位のモデルより軽いモデルでは、固定したコミットの扱いや失敗の止まり方の書き漏らしで、手順が別のツールで比べたり、失敗を通したりするおそれがある

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   PR-1 → PR-2 → PR-3 → PR-4 の順に、前の PR が `main` に入ってから次を始める。
-   PR-2 は PR-1 の共有のパッケージの上に足す。PR-3 は PR-2 の `WriteEntry`・`InfoDigest` を使う。
-   PR-4 は、`origin/main` の `decide` が `worktree-state` を持つこと（PR-3）を前提にする（Rule 4）。PR-4 の `/runplan` の前に、人が Antigravity で確かめる（1.4 の決定 4）。
-   PR-2 が `main` に入った後、利用者は `fixprguard` を `main` から入れ直す。入れ直すまでは、古い `fixprguard` が `v3` のまま動き、`begin` と後のサブコマンドの間で版は食い違わない。入れ直しをまたいで 1 つのラウンドを続けると、後のサブコマンドが `v3` の基準値を拒むので、`begin` からやり直す（要件書 4.4 節）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | `internal/gitstate` を作り、`fixprguard` の関数とテストを振る舞いを変えずに移す | standard+high-review | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 | エントリの記録を F-001 に合わせ、`info` を 5 つのファイルにし、基準値を `v4` にする | high | auto |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 | `decide worktree-state`、起動スクリプト、規約の文書、時間の測定 | high | auto |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6 / 4-7 | 手順の文書の書き換え、シェル版のテストの削除 | standard+high-review | hold |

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

-   **共有のパッケージ（PR-1・PR-2・PR-3）:** 監視の一覧、無視されたファイルの一覧の形、設定の一覧の形（2 つの形）、`Locate`、`ValidObjectID`、`--git-path` との照合、エントリの記録、hooks とディレクトリの記録（設計書 7.1）。
-   **`fixprguard`（PR-2）:** `info` の 5 つのファイル、AC-25 の git の数、`v3` の拒否、権限のビットの記録（設計書 7.4）。
-   **`cmdrunner`（PR-3）:** 新しい関数が新しいスライスを返すこと。

### 4.2 結合テスト

-   **状態チェックのサブコマンド（PR-3）:** 本物の git のリポジトリで、設計書 7.2 の表と 7.3 のシェル版のケースを確かめる。
-   **起動スクリプト（PR-3）:** 本物の `decide` を起動スクリプトから呼ぶ（AC-23）。

### 4.3 文書のガードのテスト

-   `cmd/fixprguard/docs_test.go` の監視の一覧の照合を `gitstate.WatchListPatterns` に向ける（PR-1）。
-   ガイドの基準値の例の版の照合（PR-2。ステップ 2-4）。
-   `internal/devscripts/decide_launcher_test.go` の `EXTRACT_PATHS` の照合（PR-3。変更なしで通る）。
-   `internal/devguard/review_records_test.go` の `TestDecideToolCallForm`（PR-4）。

### 4.4 テストの削除

-   PR-1 のステップ 1-3 と PR-4 のステップ 4-6 で、削除だけの commit を作り、`make coverage-compare` の結果を記録する（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。
-   PR-4 のシェル版のテストは、カバレッジの比較では消失を見つけられないので、7.3 の対応を PR の説明に書く（AC-31）。

### 4.5 互換性

-   macOS と Linux の両方で動くこと（要件書 4.4 節）は、CI の Linux と手元の macOS でテストが通ることで確かめる。
-   `fixprguard` の `v3` の基準値の拒否は 4.1 のとおり。

---

## 5. リスク管理

| リスク | 対策 |
|---|---|
| PR-1 の移動で `fixprguard` のエラーの文や振る舞いが変わる | 既存のテストを期待を変えずに通す。エラーの文は `fixprguard` の側で包み直す（設計書の決定 14） |
| `Dirs.Path` が git の `--git-path` とずれる | 通常のリポジトリと linked worktree で git の答えと照合するテスト（ステップ 2-2）。状態チェックは実行のたびに git の答えと照合する（設計書 3.2.4） |
| 状態チェックの git が hook やフィルタ以外のものを起動する | AC-16・AC-17 のテストを、キャッシュされたツリーを無効にしたインデックスで行う（ステップ 3-4） |
| 返らない読み込みで状態チェックが止まらない | 設計書の決定 9・10 の期限と goroutine の待ち。AC-22 のテスト |
| ビルドの時間が見込みより長い | ステップ 3-7 で測る。桁が変わるなら、PR-3 の中で人と扱いを決める |
| Antigravity で 10 分の上限をかける方法がない | ステップ 4-1 で止まり、人と決め直す |
| `fixprguard` の入れ直しを忘れる | 古い `fixprguard` は `v3` のまま矛盾なく動く。入れ直しの案内をガイドと PR-2 の説明に書く |

---

## 6. 実装チェックリスト

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4）
- [ ] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7）
- [ ] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4 / 4-5 / 4-6 / 4-7）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

テストの名前は実装で決まる。`/runplan` は、テストを書いたときに、この表の「検証」の列を `path::TestName` の形に直す。下の表の `internal/decide/worktree_state_test.go` などは、テストを置くファイルである。

| AC | 種類 | 検証 | PR |
|---|---|---|---|
| AC-01 | test | `internal/decide/worktree_state_test.go`（ハッシュの 11 行の順序と形） | PR-3 |
| AC-02 | test | `internal/decide/worktree_state_test.go`（2 回の呼び出しと `git status` の後の `index`） | PR-3 |
| AC-03 | test | `internal/decide/worktree_state_test.go`（要件書の表の各行を表駆動で） | PR-3 |
| AC-04 | test | `internal/decide/worktree_state_test.go`（今のブランチと `main` のブランチの設定） | PR-3 |
| AC-05 | test | `internal/decide/worktree_state_test.go`（ほかの worktree と共有する状態） | PR-3 |
| AC-06 | test | `internal/decide/worktree_state_test.go`（引数） | PR-3 |
| AC-07・AC-07a・AC-07b | test | `internal/decide/worktree_state_test.go`（設計書 7.2 の該当行と 7.3 の `.git` の行） | PR-3 |
| AC-08〜AC-13a | test | `internal/gitstate/*_test.go`（エントリの記録。PR-2）と `internal/decide/worktree_state_test.go`（各パートへの現れ方と `info` の FIFO。PR-3） | PR-2・PR-3 |
| AC-14・AC-15 | test | `internal/decide/worktree_state_test.go`（`HOME` の設定、graft のファイル） | PR-3 |
| AC-16・AC-17 | test | `internal/decide/worktree_state_test.go`（2 つの hooks の場所と `core.fsmonitor`） | PR-3 |
| AC-18 | test | `internal/decide/worktree_state_test.go`（ファイルの一覧と中身、`core.splitIndex=true`、一時ディレクトリが残らないこと） | PR-3 |
| AC-19 | test | `internal/decide/worktree_state_test.go`（ローカルの partial clone） | PR-3 |
| AC-20・AC-21 | test | `internal/decide/worktree_state_test.go`（壊れたインデックス、`git status` の警告、受け付けない形の出力） | PR-3 |
| AC-22 | test | `internal/decide/worktree_state_test.go`（小さくした期限と FIFO の `core.excludesFile`） | PR-3 |
| AC-23 | test | `internal/devscripts/decide_launcher_test.go::TestDecideLauncherRealDecide` | PR-3 |
| AC-24 | test | `internal/gitstate/*_test.go`（`--git-path` との照合。PR-2）、`internal/fixprguard/*_test.go`（加わった 3 つのファイル。PR-2）、`internal/decide/worktree_state_test.go`（linked worktree の `info`。PR-3） | PR-2・PR-3 |
| AC-25 | test | `internal/fixprguard/gitstate_test.go::TestConfigFileTypeCheckedBeforeGit` と、ステップ 2-3 で足すケース | PR-2 |
| AC-26 | test | `internal/gitstate/*_test.go`（監視の一覧と KELVIN SIGN。PR-1・PR-3）、`internal/decide/worktree_state_test.go`（`settings.local.json` と `.claude/Worktrees/`。PR-3） | PR-1・PR-3 |
| AC-27 | test | `internal/gitstate/*_test.go`（hooks とディレクトリの記録） | PR-2 |
| AC-28 | test・manual | test: 共有のパッケージの記録の関数を壊すと、`internal/fixprguard` と `internal/decide` の両方のテストが失敗することを、PR-3 の実装のときに確かめ、commit メッセージに書く。manual: `internal/fixprguard` に同じ規則を別に書いたコードが残らないことを、PR-2・PR-3 のレビューで読む | PR-2・PR-3 |
| AC-29 | test・manual | test: `internal/fixprguard/*_test.go`（`v3` の拒否、`info` の 5 つのファイル、権限のビット）。manual: 既存のテストのうち期待が変わったものが `info`・hooks・基準値の版に関わるものだけであることを、PR-2 のレビューで読む | PR-2 |
| AC-30 | diff・manual | diff: 7.2 の差分の記録（`cross-check-review.md`）。manual: ほかの手順の文書に状態をとる bash のブロックがないことを、PR-4 のレビューで読む | PR-4 |
| AC-31 | test・manual | test: PR-3 の `internal/decide/worktree_state_test.go`（設計書 7.3 の各行）。manual: PR-4 の説明の対応表を読む | PR-3・PR-4 |
| AC-32 | static・manual | static: `internal/devguard/review_records_test.go::TestDecideToolCallForm`。manual: `_lib/decide-tool.md` の「The state check call」の文を読む | PR-4 |
| AC-33 | manual | 手順の文書の止まり方の記述を、PR-4 のレビューで読む（手順の文書の自然言語の内容だけを定める AC） | PR-4 |
| AC-34 | manual | 2 つのアダプタの記述を、PR-4 のレビューで読む（同上） | PR-4 |
| AC-35 | manual | `cross-check-review.md` の比べるパートの組の記述を、PR-4 のレビューで読む（同上） | PR-4 |

### 7.2 差分の記録の枠（PR-4 で記入）

AC-30 は、記録した差分を読んで確かめる。`cross-check-review.md` の「The state check」の節の変更は、ブロックの削除と、呼び出しを指す短い文への置き換えなので、差分は小さいと判断した。

Diff record (AC-30):

- Compared paths: `.claude/commands/_lib/cross-check-review.md`

（`/runplan` が、ステップ 4-7 で、merge-base・比べたコミット・差分を書き足す。）

### 7.3 Antigravity で確かめた結果（PR-4 で記入）

（ステップ 4-1 で、`/runplan` が人から聞いた結果を書く。確かめた日、Antigravity の版、時間の上限のかけ方、上限を過ぎたコマンドの止め方。）

### 7.4 時間の測定の記録（PR-3 で記入）

（ステップ 3-7 で、`/runplan` が書く。測った日時、git・Go の版、機械、負荷平均、キャッシュのないビルドとキャッシュのあるビルドの時間、`worktree-state` 自体の実行の時間。）

### 7.5 一時的なスクリプト

`_checks/` のスクリプトは作らない。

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
