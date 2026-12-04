# 実装計画書：CPU 時間の大きいテストで、子プロセスの起動を減らす

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-04 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本計画の F-NNN・AC-NN は [01_requirements.md](01_requirements.md)（以下、要件書）の項番を指し、節番号は [02_architecture.md](02_architecture.md)（以下、設計書）の節を指す。用語は、要件書 6 章と設計書 1.3 のもの（対象のファイル、対象のテスト、起動、起動元の区分、1 回の実行、読み直し、重複した読み取り、まとめた読み取り、温めたキャッシュ、守り、ケースの前提の検査、BASE・AFTER）を同じ意味で使う。

-   **確かめたコミット:** 既存のコードについての記述は、`origin/main` の `a32f43c0` で確かめた。設計書が確かめた選定のコミット `bfa5a595` から、`internal/decide`・`internal/devscripts`・`internal/fixprguard`・`cmd/fixprguard`・`internal/gitstate`・`internal/cmdrunner`・`internal/fixprroute`・`internal/coveragecompare`・`internal/snapshottest`・`internal/testsplit`・`internal/devguard`・起動スクリプトには差分がない（`git diff --stat bfa5a595 a32f43c0 -- <これらのパス>` が空）。そのため、これらについての設計書の `file:line` はそのまま使える。`internal/mergepr` は #1331 で変わった（1.4）。
-   **申し送り:** `design_handoff.md` の H-01〜H-08 は、設計書の付録 A が扱いを記録している。本タスクに `implementation_handoff.md` はない。
-   **設計書の直し:** 本計画を書く際に、設計書 3.2.2 が古くなっていることが分かった。設計書を決定の変更として `draft` に戻し、`mergepr` を変えないことにした（1.3 の決定 1）。設計書は、本計画と同じ PR で再び承認を受ける。

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

本計画は、選定の 13 ファイル（設計書 2.1・付録 B）のテストの CPU 時間を、変更の前の 75% 以下にする（F-002）。手段は、子プロセスの起動を減らすことだけである（設計書 1.1）。

-   **テストの側:** 履歴を `git fast-import` で作り、重複した読み取りを除き、温めたキャッシュを使う（設計書 3.1）。
-   **ツールの側:** `decide` のオブジェクトの読み取りを `git cat-file --batch` にまとめ（設計書 3.2.1）、`fixprguard` の push 先を読み済みの設定の一覧から求める（設計書 3.2.3）。

その際、ケースの集まり、bash ごとの実行、git の設定に左右されないことの確かめ、ケースの前提の検査、ツールの守りを減らさない（F-003・F-004）。

### 1.2. 実装の原則

-   **テストとツールのコミットを分ける:** テストだけを変えるコミットと、ツールのコードを変えるコミットを分ける（AC-17）。最適化は、それを促した振る舞いの変更とは別のコミットにする（`CLAUDE.md` の「Performance」）。
-   **守りのテストを先に足す:** 変えるツールの関数の守りのうち、取り除くと失敗するテストがないものには、ツールを変える前に、テストだけのコミットでテストを足す（AC-20、設計書 3.5）。
-   **期待する出力を変えない:** 対象のテストとツールのテストの期待する出力と失敗の条件は変えない（設計書 3.7）。変えるのは、フィクスチャを作る関数と共有の準備だけである。
-   **並列の度合いを下げない:** `t.Parallel()` の呼び出しを除かず、ケースを直列に待たせる仕組みを足さない（AC-16）。
-   **ケースを削らない:** 削除は予定しない（設計書 3.4.2）。実装の際に削るときは、AC-11 の確かめを足す。
-   **確かめは実行して残す:** 計測と確かめは、`_checks/` の一時スクリプトで走らせ、結果を 7 章に記録する。コマンドを文書にだけ書くことはしない。

### 1.3. 計画の際に決めたこと（2026-12-04）

人間のレビュアーが決めたもの:

1.  **`mergepr` を変えない（設計書 3.2.2 の直し）:** 設計書 1.2 の決定 5 を、`decide`・`fixprguard` だけを変える形に直した。
    -   **理由:** 設計書 3.2.2 の 3 つの手段のうち 2 つが読み取る関数は、#1331 で共有のパッケージ `internal/gitmerge` に移った（`internal/gitmerge/gitmerge.go:306`・`:341`）。0151 の PR-4 では `decide` も使う予定である（`docs/tasks/0151_local_cli_review_per_pr/03_implementation_plan.md:429`）。残る blob の覚え置きで減る起動は、`mergemain_test.go` の全体で多くて 25 回、約 0.4 コア秒だった（`a32f43c0` で `PATH` に記録用の git を置き、`mergemain_test.go` の最上位のテスト関数を 1 回走らせて数えた。同じディレクトリで同じ blob を読んだ回数で、サブコマンドをまたぐ重複も含む上限）。正しさの義務に見合わない。
    -   **採らなかった案:** blob の覚え置きだけを残す案、2 つの手段を `internal/gitmerge` の変更として設計し直す案（見込みは約 74.4%）、`mergepr` をやめて予備の `testsplit` を入れる案（見込みは約 73%）、`/mkplan` を止めて設計書を先に別の PR で直す案。
    -   **ADR:** なし。このタスクの手段の範囲で、ほかのタスクを縛らない。
2.  **見込みが目標を超えても進める:** 見込みは約 75.2%（480.54 → 約 362 コア秒）になり、目標の 75% を約 1 コア秒超える（設計書 2.3）。目標は 75% のまま進め、PR ごとの実測で見込みを直す。設計書 2.3 の「諮る条件」に当たれば、次の PR に進む前に諮る。
    -   **理由:** 見込みは、起動 1 回あたりの CPU の偏りのために減る量を多く見積もりうるが、その誤差は目標との差より大きい。実測で決めるほうが確かである。
    -   **ADR:** なし（同上）。
3.  **PR-2 は 0151・0152 を待たない:** 0151（PR-2〜PR-5）と 0152（PR-3・PR-4）は、`internal/decide`・起動スクリプト・`decide_launcher_test.go` を変える。PR-2 は、それらのマージを待たずに始める。PR-2 を始める時点と、PR を作る前の `origin/main` で、まとめた読み取りを呼ぶ箇所と守りのテストを洗い直す（ステップ 3-1・3-7）。
    -   **理由:** 設計書 3.5.1 は、実装の時点の `origin/main` で洗い直すとしている。待つと、ほかのタスクの残りの PR の数だけ遅れる。
    -   **ADR:** なし（同上）。
4.  **計測の前に人が機械を空ける:** F-002 と起動の内訳の計測は、ほかの重い処理のない機械で行う（要件書 F-002）。どの PR も計測を含むので、3 つの PR の自動送信はすべて `hold` にする。人がほかの workspace を止めてから `/runplan` を送る。あわせて、`measure.sh` は、各回の前に 1 分間のロードアベレージを読み、4.0 を超えていたら止まる（作成者が決めた値。選定の計測の各回の前の値は 2.2〜3.6 だった。設計書 2.1）。
    -   **採らなかった案:** ロードアベレージの確かめだけに頼って自動で送る案。人が手で測る案。
    -   **ADR:** なし（このタスクの計測の手順で、このタスクの中で閉じる）。
5.  **テストの側は 1 つの PR にする:** 設計書 8 章の 3 つの PR の境目に従う（3.2）。
    -   **理由:** テストの側の変更は、主にフィクスチャの作り方で、期待する出力を変えない。PR を増やすと、計測と確かめ（AC-06〜AC-13）がそのたびに要り、割合の積の誤差も増える。
    -   **ADR:** なし（同上）。

作成者が決めたもの（人に諮らず、理由とともに記す。PR のレビューで確かめる）:

6.  **batch のプロセスの止め方の値:** `GroupStopGrace` と `WaitDelay` は、どちらも 5 秒にする（設計書 3.2.1 が計画に任せた値）。理由: `decide` の `fixprRouteWaitDelay`（`internal/decide/fixpr_route.go:96`）と `testsplit` の `gitWaitDelay`（`internal/testsplit/classify.go:61`）と同じ値で、ほかのツールとそろう。ADR: なし。
7.  **一時スクリプトの言語:** `measure.sh` と、コマンドを記録するラッパーは shell にする。次の 3 つの比べは Go にし、`go run` で走らせる。どれも、shell では入力を厳密に読んで失敗で止まることが難しいためである。
    -   名前の集まりの比べ: `go test -json` の事象を、形にない行で止まりながら読む。
    -   関数ごとのカバレッジの比べ: `go/ast` で関数の範囲を求める。
    -   コマンドの並びの比べ: オブジェクトの ID を、まとまりごとの番号に置き換える。

    ADR: なし。
8.  **選定のコミットでの走らせ直しの扱い（設計書 3.4.1）:** 直した `measure.sh` の値で、設計書 2.1〜2.3 の値を置き換える。選ぶファイル（13 ファイル）と設計書の決定が変わらないときは、編集上の訂正として扱う（`requirements_process.md` の「Editing an approved document」）。選ぶファイルか、見込みが目標に届くかどうかが変わるときは、作業を止めて人に諮る。ADR: なし。
9.  **F-002 から除く関数:** #1331 が選定のコミットの後に `mergemain_test.go` に足した `TestMergemainMergeIgnoresRerere`（`internal/mergepr/mergemain_test.go:1223`）を、F-002 の計測から除く（要件書 F-002 の「測るもの」）。PR ごとの BASE の時点で、ほかにも足された関数があれば同じく除き、7.1 に記録する。ADR: なし。

### 1.4. 既存コード調査結果

`a32f43c0` で確かめた。

-   **`mergepr` の移動（1.3 の決定 1）:** #1331 が、`mergepr` の merge の設定と拒む規則を `internal/gitmerge` に移した。`CheckMergeDrivers`（`internal/gitmerge/gitmerge.go:230`）は、中で `ChangedOnBothSides`（`:306`）と `RenamedPaths`（`:341`）を呼ぶ。`mergepr` の `classifyConflicts` も、`RenamedPaths` を別に呼ぶ（`internal/mergepr/mergemain.go:801`）。blob を読む `Mergemain.blob` は `mergemain.go:927` にあり、5 か所から呼ばれる（`mergemain.go:849`・`:1227`、`mergemain_restore.go:218`・`:322`、`mergemain_push.go:211`）。
-   **`fast-import` の補助（設計書 3.1.1）:**
    -   **今の補助:** `internal/mergepr/test_helpers_git.go` の `Setup`（`:548-568`）、`writeFastImportCommit`（`:570-599`）、`quoteFastImportPath`（`:601-619`）、`readFastImportMarks`（`:621-641`）がある。シンボリックリンクと削除は、中身の印で見分ける（`deletedFile` `:281`、`symlinkPrefix` `:285`）。
    -   **書けないもの:** 作者は `Test <test@example.com>` に固定である（`:574-575`）。マージ（2 つ目の親）と、ID で指す親は書けない。`quoteFastImportPath` は `\`・`"`・LF だけをエスケープする。
    -   **呼び出し元:** `Setup` だけが呼ぶ。`Setup` の呼び出し元は 23 か所（`mergemain_test.go` に 22、`takein_snapshot_test.go:221`）である。`setup_matches_legacy` は `internal/mergepr/takein_snapshot_test.go:214-242` にある。
-   **フィクスチャの補助（設計書 3.1.1 の「使う場所」）:**
    -   **`internal/devscripts`:** 汎用の `commit`（`gitfixture_helpers_test.go:138-142`）と、共有の準備の `buildRRBase`（`review_records_test.go:178-194`）・`buildHRDBase`（`high_review_decision_test.go:45-63`）がある。準備の形は `repoShape`（`fixture_snapshot_test.go:28-41`）が、ref・設定・`ls-files -s` で比べる。`rrFixture` の `work`（`review_records_test.go:203`）と `hrdFixture` の `work`（`high_review_decision_test.go:70`）は、作業ツリーのファイルを読んでからコミットする。
    -   **`internal/fixprroute`:** `newRepo`（`test_helpers.go:134`）・`commit`（`:231-236`）・`branch`（`:248`）・`setOriginMain`（`:254`）で、main のコミット、`setOriginMain`、枝、枝のコミットの順に作る（例: `fixprroute_test.go:33-53`）。
    -   **`internal/fixprguard`:** 雛形を `TestMain` で 1 回作る（`buildTestRepo`、`test_helpers_git.go:231-287`、`testmain_test.go:21`）。`newReviewRound`（`review_test.go:26-39`）と `addReviewCommits`（`:42-47`）が、`push` と基準の記録を挟みながら最大 33 個のコミットを作る。
    -   **`cmd/fixprguard`:** `reviewRepo`（`main_test.go:1918-1933`）が、基準の記録と `push` を挟んで 1〜2 個のコミットを作る。
    -   **`internal/coveragecompare`:** `goRepo`（`run_test.go:31`）・`extRepo`（`:71`）・`twoDeletionsRepo`（`:813`）が 2 個ずつ、`commitAll`（`test_helpers.go:640-645`）で作る。ツールはきれいな作業ツリーを求める（`precheck.go:99`・`:104`、`run.go:60`）。
    -   **git の起動を残す箇所の例:** 次の箇所は、作った後の git の状態か、普通の git の振る舞いに依る。
        -   `--cleanup=verbatim`（`review_records_test.go:433`）。
        -   replace ref（`:500-501`・`:2052`）と graft。
        -   `.gitattributes` を `git diff` で確かめるもの（`:735-740`・`:1663-1668`）。
        -   `reset --hard`（`:1482`・`:1987`・`:2092`）と `hash-object --literally`（`:2083-2091`）。
        -   サブモジュール（`rrSubmodule` `:370`、`fixprroute_test.go:532-546`）。
        -   設定のシナリオ（`:913-919`）。
        -   フックと作業ツリーの状態を前提にする `fixprguard` のケース。
-   **重複した読み取り（設計書 3.1.2）:**
    -   **`originMainOID`:** `gitfixture_helpers_test.go:202-212` は `exec.Command` で直に git を起動する。呼び出し元は `runReviewRecords`（`review_records_test.go:25`、呼び出しは 12 か所）と `adr_candidates_docs_test.go:111` である。`high_review_decision_test.go` には、同じ働きの `tryRevCommit`（`:110-119`）がある。
    -   **HEAD の読み取り:** `rrFixture.head`（`review_records_test.go:196`）の呼び出しは 60 か所、`hrdFixture.head`（`high_review_decision_test.go:65`）は 5 か所である。
    -   **名前のついたメソッドを通らない ref の書き込み:** ケースの本体で、汎用の `git` で `origin/main` を書く箇所（`update-ref` `:585`・`:1581`・`:1958`・`:1981`・`:2081`・`:2309`、削除 `:769`、木を指す `:773`）と、HEAD を動かす箇所（`:433`・`:1482`・`:1584`・`:1656`・`:1658`・`:1987`・`:2047`・`:2049`・`:2062`・`:2064`・`:2092`）がある。`high_review_decision_test.go` にも、`:384-389`・`:620`・`:672` がある。
    -   **準備の写し:** 共有の準備（`rrPrepShared`）は別の `gitFixture` で作り、ケースは写しに対して新しい `gitFixture` を使う（`review_records_test.go:972-975`）。そのため、覚えた値は準備からケースへ持ち越されない。
-   **`internal/snapshottest`:** `Load`（`snapshot.go:118`）が、準備の失敗と skip を、それに依るケースへ伝える（`runBuild` `:161-200`、`Load` の `:147`・`:150`・`:152`）。`internal/devscripts` と `internal/mergepr` が使う。
-   **`decide`（設計書 3.2.1）:**
    -   **`readCommitObject` の呼び出し元:** `readCommit`（`internal/decide/git.go:190`）と `(*rrState).commit`（`review_records.go:670`）である。`readCommit` は `high_review.go:277`・`:353`・`:451` から、`commit` は `review_records.go` の 11 か所（`:786` など）から呼ばれる。多くは `rev-list` の出力か、`resolveShortCommit`・`objectType` で確かめた ID を渡す。すべての呼び出し元がコミットと確かめた ID だけを渡すことは、まだ確かめていない（ステップ 3-1 の作業）。
    -   **止め方の値の先例:** `fixprRouteWaitDelay = 5 * time.Second`（`internal/decide/fixpr_route.go:96`）と `gitWaitDelay`（`internal/testsplit/classify.go:61`）がある。
-   **守りのテスト（設計書 3.5）:** 設計書 3.5.1 と 3.5.3 の表で「なし（足す）」の守りには、今も取り除くと失敗するテストがない。設計書が計画に任せた行は、次のとおりである。
    -   **取り消された context:** `decide` を通るテストはない。近いものは `internal/decide/fixpr_route_test.go:332` だけで、`fixpr-route` の git を確かめる。
    -   **`adr-candidates` の `origin/main` がコミットを指さない:** `internal/devscripts/adr_candidates_docs_test.go:232`（blob）・`:236`（木）がある。
    -   **`fixprguard` の push 先:** どのテストも `origin` だけを使う（`internal/fixprguard/test_helpers_git.go:22`）。名前の拒否（`internal/fixprguard/gitstate.go:508`）のテストもない。
    -   **一覧の形の検査:** `TestParseConfigListRejects` は `internal/fixprguard` ではなく `internal/gitstate/configlist_test.go:78` にある（設計書 3.5.3 の表は、パッケージを書いていない）。
-   **git の設定のシナリオ（AC-15）:** 13 ファイルのうち、設定を変えても結果が変わらないことを確かめるものは次のとおりである。どれも、設定を入れたリポジトリでツールを走らせる今の作りを残す。
    -   `review_records_test.go`: `checkConfigScenarios`（`:887`、`TestReviewRecordsCoverage` の `:1111` から）、`submodule.sub.ignore`（`:513`）。
    -   `decide_launcher_test.go`: `TestDecideLauncherTreeIsolation`（`:408`）、`TestDecideLauncherEnvAndCacheIsolation`（`:547`）。
    -   `mergemain_test.go`: `:194`、`TestMergemainMergeIgnoresConfiguredMergeOptions`（`:1205`）、`TestMergemainMergeIgnoresRerere`（`:1223`、F-002 の外）、`TestNewMergemainIgnoresTheCallersGitEnvironment`（`:1281`）。
    -   `worktree_flow_test.go`: `TestRoundIgnoresOtherBranchConfig`（`:806`）、`TestWorktreeIgnoresProcessDir`（`:884`）、`TestPushExplicitRefspec`（`:680`）。
    -   `gitstate_test.go`: `TestOtherBranchConfigIgnored`（`:489`）。
    -   `fixprguard/review_test.go`: `TestPushReviewed` の「explicit_refspec」（`:298`）。
    -   `coveragecompare/run_test.go`: `TestDiffIgnoresUserGitConfig`（`:712`）。
    -   `fixprroute_test.go`: `TestClassifyIgnoresGitConfiguration`（`:477`）。

    設定の変化で止まることを確かめるケース（例: `TestBaselineDetectsChange`、`gitstate_test.go:92`）も、同じく今の作りを残す。
-   **bash ごとのサブテスト（AC-14）:** `TestDecideLauncherBash32`（`decide_launcher_test.go:1022`）だけが、`scriptBashes`（`bash_helpers_test.go:21`）で `path-bash` と `bin-bash-3` のサブテストを作る。
-   **ほかのタスクとの重なり（1.3 の決定 3）:**
    -   **0151:** PR-4 で `decide` が `internal/gitmerge` を使い、起動スクリプトの `EXTRACT_PATHS` と `TMPDIR` の渡し方、`decide_launcher_test.go` を変える（0151 の計画 `:277-278`）。
    -   **0152:** PR-3 で `decide` に `worktree-state` を足し、`EXTRACT_PATHS` に `internal/gitstate` を足す。PR-4 で状態チェックの呼び出し元を移す。

    どちらも、対象のファイルを変えうる。F-002 は PR ごとの BASE で比べるので、ほかのタスクの変化は比べに入らない。
-   **型による強制:** 設計書が置く新しい型（`fastimporttest.EntryKind`・`gitstate.ConfigKey`・`decide` の `batchKind`）は、零値を不正とする列挙か、比べに使う値の組である。具体的な型で振る舞いを選ぶ設計ではないので、組み立ての経路を列挙するガードは置かない。

## 2. 実装のステップ (Implementation Steps)

### フェーズ 1: 計測と確かめの一時スクリプト（設計書 3.4.1・3.4.2、8 章の 1）

- [ ] **ステップ 1-1: `measure.sh` の欠けを直し、F-002 の計測を足す**
  - 対象: `docs/tasks/0141_test_spawn_reduction/_checks/measure.sh`・`forkorigin.go`・`listtests.go`
  - 設計書 3.4.1 の「直す欠け」の 4 つを直す（同じ出力先で走らせ直すと古い行が残る、`select` が数を確かめない、`spawns` の末端の名前、事象のないトレース）。
  - F-002 の計測のサブコマンドを足す。設計書 3.4.1 の「F-002 の計測」のとおり、関数の一覧を受け取る。BASE と AFTER を作業ツリーで交互に取り出し、対象のファイルごとに 3 回ずつ測る。バイナリと関数の一覧はコミットの ID ごとに置く。関数ごとの終わり方が BASE と AFTER で違えば止まる。出力は、中央値と PR の割合である。
  - 各回の前にロードアベレージを読み、4.0 を超えていれば止まる（1.3 の決定 4）。`files` と `overall` にも同じ確かめを入れる。
  - `spawns` を、同じ関数の一覧で BASE と AFTER について走らせられるようにする（AC-08）。
  - 走らせた後に、元のブランチに戻っていることを確かめる。
  - 各判定が少なくとも 1 つの壊し方で失敗することを確かめ、7.5 の壊し方の記録に書く。
- [ ] **ステップ 1-2: 名前の集まりの比べを足す（AC-10）**
  - 対象: `_checks/names.go`（新規）と、それを走らせる `measure.sh` のサブコマンド
  - 設計書 3.4.2 のとおり。BASE と AFTER で `go test -tags test -race -count=1 -json` を走らせ、`pass` と `skip` の名前の集まりを、最上位のテスト関数ごとに比べる。
  - 名前の対応、削ったケース、足した名前の一覧は、ファイルで受け取る。
  - 走らせるパッケージは、AC-10 の 4 つの種類から PR ごとに求め、7.2 に記録する。
  - 各判定が少なくとも 1 つの壊し方で失敗することを確かめ、7.6 に書く。
- [ ] **ステップ 1-3: 選定のコミットで走らせ直す（設計書 3.4.1、1.3 の決定 8）**
  - 人に機械を空けてもらってから行う。
  - `bfa5a595` に、ステップ 1-1 の `_checks/` を載せた一時的なコミットを作業ツリーで作る。そこで `overall`・`files`・`select`・`spawns` を走らせる。一時的なコミットは push せず、終わったら元のブランチに戻る。
  - 選ぶファイルが同じ 13 ファイルで、見込みの結論が変わらないときは、設計書 2.1〜2.3 の値を直した版の値に置き換える。これは編集上の訂正である。コミットのメッセージと PR の説明に、訂正の段落を書く。
  - 選ぶファイルか、見込みが目標に届くかどうかが変わったときは、作業を止めて人に諮る。

**完了条件:** 一時スクリプトの壊し方の記録が 7.5・7.6 にある。選定のコミットでの走らせ直しの結果が、設計書と 7.1 にある。

### フェーズ 2: テストの側（設計書 3.1、8 章の 1）

- [ ] **ステップ 2-1: `internal/fastimporttest` を作る**
  - 対象: `internal/fastimporttest/`（新規。`//go:build test` のファイルだけ）、`docs/dev/conventions/package_reference.md`
  - 設計書 3.1.1 の `EntryKind`・`Entry`・`Parent`・`Commit`・`Write` を置く。マージ（2 つ目の親）と、ID で指す親を書けるようにする。パスのエスケープは、`fast-import` の引用の規則のとおりにする。今の `quoteFastImportPath` の 3 文字だけのエスケープは写さない。
  - 作者を受け取るかどうかは、使う箇所で作者に依るケースがあるかを見て決める。
  - パッケージの限り（`.gitignore` に当たるパスも書く、変換やフィルタを通さない）を doc コメントに書く。
  - 設計書 3.1.1 の「同じであることの確かめ」のテストを 1 つ置く。比べるのは木・親・メッセージで、種類ごとに 1 つずつ含める。
  - `package_reference.md` に行を足す（`TestPackageReferenceListsPackages`）。
- [ ] **ステップ 2-2: `internal/mergepr` のテストの補助を `internal/fastimporttest` に替える**
  - 対象: `internal/mergepr/test_helpers_git.go`
  - `Setup` が `fastimporttest.Write` を使うようにする。`writeFastImportCommit` と `quoteFastImportPath` を消す。`setup_matches_legacy` は変えずに残す（設計書 3.1.1）。
- [ ] **ステップ 2-3: `internal/devscripts` の履歴を流れで作る**
  - 対象: `internal/devscripts/gitfixture_helpers_test.go`・`review_records_test.go`・`high_review_decision_test.go`
  - 続けて複数のコミットを作る箇所を、`fastimporttest.Write` の 1 回の取り込みに替える。対象は、`buildRRBase`・`buildHRDBase` と、ケースの準備のコミットの列（例: `review_records_test.go:690-694`、`rrConfigBranch` `:806-815`、`high_review_decision_test.go:343-351`）である。
  - 1.4 の「git の起動を残す箇所」に当たる箇所と、作った後の作業ツリー・インデックス・設定・フックに依る箇所は残す（設計書 3.1.1）。移さない箇所の判断は、コミットのメッセージに書く。
  - 共有の準備は、取り込んだ後のインデックスと作業ツリーが今と同じになるようにする。`repoShape` の比べが通ることで確かめる。
- [ ] **ステップ 2-4: `internal/devscripts` の重複した読み取りを除く**
  - 対象: 同上
  - 設計書 3.1.2 のとおり、`refs/remotes/origin/main` と HEAD の値を覚える。覚えるのは名前のついたメソッドが書いた時で、ほかの git を起動するメソッドが呼ばれた時に捨てる。
  - フィクスチャを通らない git の起動（`originMainOID` と `tryRevCommit` の直の起動、1.4 の「名前のついたメソッドを通らない ref の書き込み」）は、フィクスチャを通すか、その後で値を捨てるようにする。
  - ケースの本体の汎用の `git` で ref を書いた後に、覚えた値を読まないことを確かめるテストを 1 つ足す。
- [ ] **ステップ 2-5: `decide_launcher_test.go` に温めたキャッシュを入れる**
  - 対象: `internal/devscripts/decide_launcher_test.go`
  - 設計書 3.1.3 のとおり。キャッシュを作る実行、写す先と権限、前提の検査を置く。
  - 空のキャッシュのまま残すケースは、設計書 3.1.3 に挙げたサブテストである。`TestDecideLauncherEnvAndCacheIsolation` のキャッシュの共有・根の確かめ・24 時間の掃除・相対の `TMPDIR`、`TestDecideLauncherExitCodes` のビルドの失敗、`TestDecideLauncherBash32` の `bin-bash-3` がこれに当たる。実装の時点で、ほかにこの 3 つの性質を確かめるケースが見つかれば、それも残し、コミットのメッセージに書く。
  - 前提の検査が、写しを置かずに空のキャッシュでビルドしたときに失敗することを確かめ、コミットのメッセージに書く（AC-13）。
- [ ] **ステップ 2-6: `internal/fixprroute` の履歴を流れで作る**
  - 対象: `internal/fixprroute/test_helpers.go`・`fixprroute_test.go`
  - main のコミット、`setOriginMain`、枝、枝のコミットの列（例: `fixprroute_test.go:33-53`・`:190-212`）を流れに替える。1.4 の「git の起動を残す箇所」と、`TestClassifyIgnoresGitConfiguration`（`:477`）の作りは残す。
- [ ] **ステップ 2-7: `internal/fixprguard` と `cmd/fixprguard` の履歴を流れで作る**
  - 対象: `internal/fixprguard/test_helpers_git.go`・`review_test.go`、`cmd/fixprguard/test_helpers.go`・`main_test.go`
  - `addReviewCommits` などの、基準の記録や `push` を挟まないコミットの列を流れに替える。`Before` のフックの中で呼ぶ箇所（`review_test.go:285`）と、作業ツリー・インデックス・フックに依る箇所は残す。
- [ ] **ステップ 2-8: `internal/coveragecompare` の履歴を流れで作る**
  - 対象: `internal/coveragecompare/test_helpers.go`・`run_test.go`・`precheck_test.go`
  - `goRepo`・`extRepo`・`twoDeletionsRepo` などのコミットの列を流れに替える。ツールはきれいな作業ツリーを求めるので、取り込んだ後に作業ツリーとインデックスを HEAD に合わせる。
- [ ] **ステップ 2-9: PR-1 の計測と確かめを記録する**
  - 人に機械を空けてもらってから、ステップ 1-1・1-2 のスクリプトを走らせる。記録は 7 章の各節に書く。
  - F-002 の計測、PR の割合、見込みの直し（設計書 2.3 の「確かめる時点」）を記録する（7.1）。諮る条件に当たれば、PR を作る前に止まって諮る。
  - AC-08 の起動の内訳（7.1）、AC-10 の名前の集まり（7.2）、AC-12 の `make coverage-compare`（7.3）を記録する。
  - AC-13 の前提の検査を崩す確かめをする。変えた検査と準備ごとに、そのコミットのメッセージに書き、7.4 に一覧を置く。
  - AC-14〜AC-16 の差分を読んだ結果を 7.4 に書く。
  - CI の記録（AC-09）は、PR を作った後に 7.1 に足す。

**完了条件:** グリーンゲートと `make doc-guard` が通る。ステップ 2-9 の記録が 7 章にある。

### PR-1 作成ポイント: test fixtures built with fast-import and a warm build cache

**対象ステップ**: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8 / 2-9

**推奨タイトル**: `test(0141): テストのフィクスチャの子プロセスの起動を減らす`

**レビュー観点**: 流れで作った履歴が、今の git で作った履歴と同じ木・親・メッセージになること / 温めたキャッシュの前提の検査が、写しを使わないビルドを見逃さないこと / 覚えた ref と HEAD が、ref を書いた後に古い値を返さないこと / 計測の記録と割合の計算

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 2-4・2-5 は、並列のケースが共有する準備と覚えた値を扱う、孤立した危険の高いステップである。上位より軽いモデルでは、古い値を返す経路や、空のキャッシュで黙って通る経路を見逃しやすい

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: `decide` のまとめた読み取り（設計書 3.2.1・3.4.3〜3.4.5・3.5.1、8 章の 2）

- [ ] **ステップ 3-1: 呼び出し元と守りのテストを洗い直す（1.3 の決定 3）**
  - その時点の `origin/main` で、まとめた読み取りを呼ぶサブコマンドとモードの関数を挙げる。0151 と 0152 が足したものも含める。設計書 3.2.1 の「閉じる時」の関数の一覧に足すものがあれば、7.7 に書く。
  - `readCommitObject` の呼び出し元のそれぞれが、コミットと確かめた ID だけを渡すことを確かめ、7.7 に書く（設計書 3.2.1）。タグの ID を渡しうる呼び出し元があれば、作業を止めて人に諮る。
  - 設計書 3.5.1 の表の守りのそれぞれについて、取り除くと失敗するテストを挙げ、7.7 に書く。
- [ ] **ステップ 3-2: ツールのコミットを確かめる一時スクリプトを足す（設計書 3.4.3・3.4.4）**
  - 対象: `_checks/toolcover.go`（新規。関数ごとのカバレッジの比べ）、`_checks/cmdtrace.sh`（新規。コマンドを記録するラッパーと、親とそのコミットでテストを走らせる手順）、`_checks/cmdtrace.go`（新規。記録の比べ）
  - 設計書 3.4.3 と 3.4.4 のとおり。カバレッジで時間に依って判定が落ちたときは、走らせ直さずに止まって人に尋ねる。
  - 各判定が少なくとも 1 つの壊し方で失敗することを確かめ、7.5 に書く。
- [ ] **ステップ 3-3: 守りのテストを先に足す（テストだけのコミット、AC-20）**
  - 対象: `internal/decide/*_test.go`、`internal/devscripts/review_records_test.go`
  - 設計書 3.5.1 の「なし（足す）」の守りと、ステップ 3-1 で取り除いても失敗するテストがないと分かった守りに、テストを足す。対象は次の守りである。
    -   `readCommitObject` の読めないとき。
    -   `objectType` の木か blob を指す HEAD。
    -   `resolveShortCommit` と `resolve12` のあいまいな短い名前。
    -   `resolve12` のほかの種類のオブジェクト。
    -   `catFileBlob` の blob でないもの。
    -   取り消された context。
  - 設計書 3.5.1 の「batch を通る守りのテスト」のとおり、モードの関数か `evalHighReview` を通して確かめるテストにする。
  - 足したテストのそれぞれについて、その守りを一時的に取り除くと失敗することを確かめ、コミットのメッセージに書く。
- [ ] **ステップ 3-4: `internal/cmdrunner` に `Start` を足す**
  - 対象: `internal/cmdrunner/`、`docs/dev/conventions/package_reference.md`
  - 設計書 3.2.1 の `Stream` と `Start` を足す。今の `Run` と `RunInput` は変えない。
  - テストは設計書 7.1 のとおり。標準エラーに大量に書く子でも止まらないこと、context で止まること、0 以外の終わりが `*ExitError` になることを確かめる。
  - `package_reference.md` の `internal/cmdrunner` の行の主な名前に足す。
  - このコミットに AC-17 の確かめを当てる（ステップ 3-6 と同じ。新しい関数がテストから実行されること）。
- [ ] **ステップ 3-5: `decide` のオブジェクトの読み取りを batch にまとめる**
  - 対象: `internal/decide/git.go`・`review_records.go`・`high_review.go`・`adr_candidates.go`・`*_test.go`
  - 設計書 3.2.1 のとおり、`objectBatch` を置く。対象は、まとめた読み取りの対象の 5 つの関数、batch に送らない問い、持ち主と閉じる時、失敗の順位、壊れた状態、出力の受け付ける形である。止め方の値は 1.3 の決定 6 のとおりにする。
  - テストは設計書 7.1 のとおりである。受け付ける形の答えと拒否する答え（設計書 3.2.1 の表の各行）を偽の答えで確かめる。拒否の後の読み取りと、閉じたときの失敗の順位も確かめる。まとめた読み取りの答えを、git のコマンドを直に走らせた答えと比べるテストも置く（LF か CR を含むパスと、`-` で始まる名前を含む）。
  - コミットのメッセージに、正しさの義務（同じ答え、答えの対応）を書く（AC-17）。
- [ ] **ステップ 3-6: `resolve12` と `isAncestor` の答えを 1 回の実行の中で覚える**
  - 対象: `internal/decide/review_records.go`・`*_test.go`
  - 設計書 3.2.1 の「まとめない読み取り」の後半のとおり、鍵は問いの全体で、失敗は覚えない。この義務を壊すと失敗するテストを置き、義務をコミットのメッセージに書く。ステップ 3-5 とは別のコミットにする。
- [ ] **ステップ 3-7: 比べのコミットと、それを戻すコミットを置く（設計書 3.4.5）**
  - ステップ 3-5 の後に、まとめた読み取りの答えを今のコマンドの答えと比べ、違えば止まる処理を足すコミットを置く。`internal/decide` と `internal/devscripts` のテスト全体を 1 回走らせ、結果を 7.7 に書く。
  - その前に、答えを 1 つ壊した版で同じテストを走らせ、比べが止まることを確かめて 7.7 に書く。
  - 次のコミットで比べのコミットを戻し、木の ID がステップ 3-6 のコミットと同じことを 7.7 に書く。
- [ ] **ステップ 3-8: 例外の文を直す（AC-21）**
  - 対象: `CLAUDE.md`
  - 「Declare, don't infer」の判定のツールの例外の範囲に、`cat-file --batch` の答えの形を読むことを足す（設計書 3.2.1 の「例外の文」）。
- [ ] **ステップ 3-9: PR-2 の計測と確かめを記録する**
  - PR を作る前の `origin/main` を取り込み、ステップ 3-1 の洗い直しをもう一度する（1.3 の決定 3）。
  - ステップ 3-4〜3-6 のツールのコミットのそれぞれに、AC-17 の確かめを当てる。
    -   ステップ 3-2 のスクリプトでカバレッジとコマンドの並びを比べる。
    -   書き込みとネットワークの経路の差分を読む。
    -   ミューテーションをして、コミットのメッセージに書く。

    結果は 7.7 に書く。
  - ステップ 2-9 と同じく、F-002・AC-08・AC-10・AC-12（ステップ 3-3 の範囲）・AC-13・AC-16 を記録する。AC-19 は、`decide` の契約を確かめるテストの差分を読んで 7.4 に書く。

**完了条件:** グリーンゲートと `make doc-guard` が通る。ステップ 3-9 の記録が 7 章にある。

### PR-2 作成ポイント: decide object reads through one cat-file batch process

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8 / 3-9

**推奨タイトル**: `perf(0141): decide のオブジェクトの読み取りを cat-file --batch にまとめる`

**レビュー観点**: batch の答えの形の拒否と、壊れた状態の後の読み取り / batch の持ち主と閉じる時（エラーで返る経路を含む） / 先に足した守りのテストが batch を通ること / 比べのコミットの結果と、戻したコミットの木の ID

**実装モデル要件**: high

**判定理由**: ステップ 3-5 は、信頼の境界にある判定のツールの git の読み取りを、長く生きる子プロセスとの問いと答えの状態機械に替える、パネルのレビューの条件（セキュリティの関門）に当たる。上位より軽いモデルでは、答えの対応のずれや閉じ忘れで、安全な側に倒れない経路を作りやすい

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: `fixprguard` の push 先（設計書 3.2.3・3.5.3、8 章の 3）

- [ ] **ステップ 4-1: 守りのテストを先に足す（テストだけのコミット、AC-20）**
  - 対象: `internal/fixprguard/*_test.go`
  - 設計書 3.5.3 の「なし（足す）」の 5 つの守りに、テストを足す。優先の順序、名前の拒否、空の値を飛ばすこと、空のサブセクション、名前の項目がないときに次へ進むことである。どれも `origin` 以外の remote を置いたリポジトリで、`ls-remote` と `push` が向かう先を確かめる。
  - 足したテストのそれぞれについて、その守りを一時的に取り除くと失敗することを確かめ、コミットのメッセージに書く。
- [ ] **ステップ 4-2: `internal/gitstate` に `ConfigKey` と `LastValue` を足す**
  - 対象: `internal/gitstate/configlist.go`・`configlist_test.go`、`CLAUDE.md`、`docs/dev/conventions/package_reference.md`
  - 設計書 3.2.3 のとおり。本物の `git config --get` と結果を比べるテストを、設計書 3.2.3 の 7 つの場合で置く。
  - 値を読まないと書く注記（`internal/gitstate/configlist.go:30-33`）を直す。
  - 「Declare, don't infer」の `internal/gitstate` の例外の範囲に、`LastValue` が設定の名前の 3 つの部分と値を読むことを足す（AC-21）。
  - `package_reference.md` の `internal/gitstate` の行の主な名前に足す。
- [ ] **ステップ 4-3: `fixprguard` の push 先を比べた一覧から求める**
  - 対象: `internal/fixprguard/gitstate.go`・`configlist.go`
  - 設計書 3.2.3 の「変更」のとおり。公開の `CheckState` の形は変えない。`gitConfig` を消し、値を読まないと書く注記（`internal/fixprguard/configlist.go:22-25`）を直す。
  - コミットのメッセージに、正しさの義務（`git config --get` と同じに読む規則）を書く（AC-17）。
- [ ] **ステップ 4-4: PR-3 の計測と確かめを記録する**
  - ステップ 4-2・4-3 のツールのコミットのそれぞれに、ステップ 3-9 と同じく AC-17 の確かめを当てる（パッケージは `internal/fixprguard`・`cmd/fixprguard`。`internal/gitstate` を変えるステップ 4-2 では `internal/gitstate` も足す）。結果は 7.8 に書く。
  - ステップ 2-9 と同じく、F-002・AC-08・AC-10・AC-12（ステップ 4-1 の範囲）・AC-13・AC-16 を記録する。このタスクの割合（3 つの PR の積）を 7.1 に書く。
  - 75% に届かないときは、PR を作る前に止まって諮る（AC-06）。
  - BASE と AFTER の全体の CPU 時間を 1 回ずつ測り、7.1 に書く（設計書 8 章、H-05）。
  - AFTER で `make test` と `make lint` が通ることを確かめ、7.4 に書く（AC-22）。

**完了条件:** グリーンゲートと `make doc-guard` が通る。ステップ 4-4 の記録が 7 章にある。

### PR-3 作成ポイント: fixprguard push target from the compared config list

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4

**推奨タイトル**: `perf(0141): fixprguard の push 先を読み済みの設定の一覧から求める`

**レビュー観点**: `LastValue` と優先の順序が `git config --get` と同じに読むこと / 足した守りのテストが `origin` 以外の remote で push の向かう先を確かめること / 例外の文の範囲とコードの対応 / このタスクの割合と、目標に届いたかどうか

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 4-3 は、`ls-remote` と `push` の向かう先を決める守りの読み方を替える、孤立した危険の高いステップである。上位より軽いモデルでは、値なしの項目や空のサブセクションの読み方を `git config --get` とずらしやすい

**自動送信**: hold

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装の順序とマイルストーン (Implementation Order and Milestones)

### 3.1 マイルストーン

1.  **PR-1:** 一時スクリプトと選定のコミットでの走らせ直し、テストの側の変更。減る量が最も大きく、ツールを変えない（設計書 8 章）。
2.  **PR-2:** `decide` のまとめた読み取り。守りのテスト、`Start`、ツールのコミット、比べのコミットと戻すコミット、例外の文の順に入れる。
3.  **PR-3:** `fixprguard` の push 先。守りのテスト、`LastValue`、ツールのコミットの順に入れる。このタスクの割合と AC-22 を確かめる。

PR ごとに見込みを直し、設計書 2.3 の「諮る条件」に当たれば次の PR に進む前に諮る（1.3 の決定 2）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8 / 2-9 | 計測と名前の比べの一時スクリプト、`internal/fastimporttest`、フィクスチャと温めたキャッシュ | standard+high-review | hold |
| PR-2 | 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8 / 3-9 | `decide` のまとめた読み取りと `cmdrunner.Start` | high | hold |
| PR-3 | 4-1 / 4-2 / 4-3 / 4-4 | `fixprguard` の push 先と `gitstate.LastValue` | standard+high-review | hold |

-   **境目の理由:** 設計書 8 章のとおり、ツールを変えないテストの側、信頼の境界にある `decide`、`fixprguard` に分ける。`mergepr` を変えないので、PR-3 は `fixprguard` だけになる（1.3 の決定 1）。
-   **自動送信:** どの PR も、人が機械を空けてから送る（1.3 の決定 4）。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計書 7.1 のとおり。`internal/fastimporttest` の同じであることのテスト、`cmdrunner.Start` のテスト、`decide` のまとめた読み取りの形と拒否と義務のテスト、`LastValue` を本物の git と比べるテストを足す（ステップ 2-1・3-4・3-5・3-6・4-2）。
-   **守りのテスト:** 設計書 3.5 の「なし（足す）」の守りに、ツールを変える前にテストを足す（ステップ 3-3・4-1）。
-   **結合テスト:** 既存の `internal/devscripts`・`internal/fixprguard`・`cmd/fixprguard` のテストが、変えたツールを通しで確かめる。期待する出力は変えない。
-   **検証の強度:** 名前の集まり（AC-10）、`make coverage-compare`（AC-12）、前提の検査を崩す確かめ（AC-13）、ツールのコミットのカバレッジ・振る舞いの差分・ミューテーション（AC-17）で確かめる。
-   **後方互換:** ツールの契約とプロトコル番号は変えない（設計書 1.2 の決定 6）。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| 目標に届かない（見込みは約 75.2%、1.3 の決定 2） | PR ごとに実測で見込みを直し、諮る条件に当たれば次の PR の前に諮る。予備の手段は `testsplit` の `go list` をまとめることである（設計書 9 章） |
| 流れで作った履歴が今の履歴と違い、ケースが別のものを確かめる | `internal/fastimporttest` の同じであることのテスト、`repoShape` の比べ、名前の集まり（AC-10）、前提の検査（AC-13） |
| 覚えた ref や HEAD が古いまま読まれる | 名前のついたメソッドだけが覚え、ほかの起動で捨てる。それを確かめるテスト（ステップ 2-4） |
| 温めたキャッシュの写しが使われず、空のキャッシュで黙って通る | 前提の検査（ステップ 2-5、設計書 3.1.3） |
| `decide` の batch で問いと答えがずれ、誤った判定をする | 答えと問いの対応の確かめ、壊れた状態、比べのコミット（ステップ 3-5・3-7） |
| 0151・0152 の `decide` の変更と衝突する | PR-2 を始める時点と PR を作る前の洗い直し（ステップ 3-1・3-9）。`main` の取り込みで解く |
| 計測が、ほかの重い処理で揺れる | 人が機械を空ける。`measure.sh` のロードアベレージの確かめ（1.3 の決定 4） |
| `coverage-compare` やツールのカバレッジが時間に依って落ちる | AC-12 の走らせ直しの定め。ツールのカバレッジは止まって人に尋ねる（設計書 3.4.3） |

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8 / 2-9）
- [ ] PR-2 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8 / 3-9）
- [ ] PR-3 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 種類 | 検証 |
|---|---|---|
| AC-01 | `manual` | 設計書 2.1 の記録を読む。条件は `/mkarch` が設計の前に確かめた。本計画も、`a32f43c0` で 0137 と 0140 の計画のすべての `PR がマージされた` に印があることを確かめた（0137 は 4 つ、0140 は 7 つ） |
| AC-02 | `test` | ステップ 1-3 の `measure.sh select` の出力（7.1）。スクリプトの記録は 7.5 |
| AC-03 | `test` | ステップ 1-3 の `measure.sh` の出力（機械と環境、コミット、3 回の値と中央値、コマンド）。スクリプトの記録は 7.5 |
| AC-03 | `manual` | PR のレビューで、設計書 2.1 が AC-03 の項目をすべて持つことを読む |
| AC-04 | `manual` | 設計書 1.2 の決定 4 の記録を読む（本計画で見込みを直した経緯を含む） |
| AC-05 | `test` | ステップ 1-3 の `measure.sh spawns` の出力（7.1）。スクリプトの記録は 7.5 |
| AC-05 | `manual` | 設計書 2.2・2.4 の比べを読む |
| AC-06 | `test` | PR ごとの `measure.sh` の F-002 の計測と、このタスクの割合（7.1）。スクリプトの記録は 7.5 |
| AC-07 | `test` | 同上の出力の全体（7.1） |
| AC-07 | `manual` | PR のレビューで、7.1 が AC-07 の項目（除いた関数とその PR を含む）をすべて持つことを読む |
| AC-08 | `test` | PR ごとの `measure.sh spawns` の BASE と AFTER の出力（7.1） |
| AC-09 | `manual` | PR ごとの CI のジョブ（対象のテストを走らせるジョブ。今は `Test (dev)`）の実時間を 7.1 に書く。参考の記録で、合否には使わない |
| AC-10 | `test` | PR ごとの `_checks/names.go` の比べ（7.2）。スクリプトの記録は 7.6 |
| AC-11 | `test` | 削除は予定しない。実装の際に削ったときだけ、削除のコミットごとの `make coverage-compare BASE=<親>` とミューテーション（7.3・コミットのメッセージ） |
| AC-12 | `test` | PR ごとの、テストだけを変えたコミットが続く範囲の `make coverage-compare BASE=<最初のコミットの親>`（7.3） |
| AC-13 | `test` | 変えた前提の検査と準備ごとの、前提を崩す確かめ（各コミットのメッセージ、一覧は 7.4）。温めたキャッシュの前提の検査（ステップ 2-5） |
| AC-14 | `test` | `_checks/names.go` の比べで、`TestDecideLauncherBash32` の `path-bash` と `bin-bash-3` の名前の集まりが BASE と同じであること（7.2） |
| AC-14 | `manual` | PR のレビューで、`bin-bash-3` のサブテストが空のキャッシュのまま、その bash で走ることを読む（ステップ 2-5） |
| AC-15 | `test` | `_checks/names.go` の比べで、1.4 の設定のシナリオの名前の集まりが BASE と同じであること（7.2） |
| AC-15 | `manual` | PR のレビューで、1.4 の設定のシナリオが、設定を入れたリポジトリでツールを走らせる作りを残すことを読む（7.4） |
| AC-16 | `manual` | PR ごとの差分を読み、Makefile と `.github/workflows/` のテストの手順、既定から外す条件、`t.Parallel()` の呼び出し、待ちを足していないことを 7.4 に書く |
| AC-17 | `test` | ツールのコミットごとの `_checks/toolcover.go` と `_checks/cmdtrace.sh` の比べ（7.7・7.8）。スクリプトの記録は 7.5 |
| AC-17 | `test` | 義務のテスト: ステップ 3-5 の同じ答えのテスト、ステップ 3-6 の覚えた答えのテスト、ステップ 4-2 の `git config --get` と比べるテスト。ミューテーションは各コミットのメッセージ |
| AC-17 | `test` | `decide` の比べのコミット（ステップ 3-7、7.7） |
| AC-17 | `manual` | 書き込みとネットワークの経路の差分を読んだ結果（7.7・7.8） |
| AC-18 | `manual` | 契約を変えないので当たらない（設計書 1.2 の決定 6）。PR のレビューで、プロトコル番号の宣言の行が変わっていないことを読む |
| AC-19 | `manual` | PR-2 の差分で、`decide` の契約を確かめるテストの期待する出力と終了コードの差分が空であることを読み、7.4 に書く |
| AC-20 | `test` | ステップ 3-3・4-1 で足した守りのテストと、7.7・7.8 に挙げた既存の守りのテスト。取り除いて失敗することは各コミットのメッセージ |
| AC-21 | `test` | 受け付ける形にない答えを与えるテスト（ステップ 3-5 の `decide` の batch、ステップ 4-2 の `LastValue` の入力） |
| AC-21 | `manual` | PR のレビューで、`CLAUDE.md` の例外の文の差分（ステップ 3-8・4-2）を読む |
| AC-22 | `test` | PR-3 の AFTER の `make test` と `make lint`（7.4） |

### 7.1. 計測の記録（AC-02・AC-03・AC-05〜AC-09）

（`/runplan` が書く。ステップ 1-3 の選定のコミットでの走らせ直しの出力。PR ごとに、計測の前の人の答え、BASE と AFTER の完全な ID、除いた関数とその PR、`measure.sh` の出力の全体、PR の割合、見込みの直しと諮るかどうか、起動の内訳、CI の記録。PR-3 の後に、このタスクの割合と、全体の CPU 時間）

### 7.2. 名前の集まりの記録（AC-10・AC-14・AC-15）

（`/runplan` が書く。PR ごとに、走らせたパッケージの一覧とその求め方、名前の対応、足した名前とその理由、`names.go` の出力と 2 つのコミットの ID）

### 7.3. カバレッジの比べの記録（AC-11・AC-12）

（`/runplan` が書く。PR ごとに、テストだけを変えたコミットが続く範囲と、`make coverage-compare` の出力の最後の行まで）

### 7.4. 差分を読んだ記録と全体の確かめ（AC-13〜AC-16・AC-19・AC-22）

（`/runplan` が書く。前提の検査を崩した一覧と、それを書いたコミット。AC-14〜AC-16 と AC-19 の差分を読んだ結果。PR-3 の `make test` と `make lint` の結果）

### 7.5. 一時スクリプトの記録（`_checks/measure.sh`・`listtests.go`・`forkorigin.go`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/measure.sh` と、その補助の `listtests.go`・`forkorigin.go`。選定の計測、F-002 の計測、起動の内訳を出す（設計書 3.4.1）。AC-02・AC-03・AC-05〜AC-08 を確かめる。
-   **判定:**
    -   作業ツリーがきれいであること（前と後）
    -   ロードアベレージが閾値以下であること
    -   時間とラッパーの記録の値を読め、数であること
    -   選んだ関数がすべて `pass` か `skip` で終わること
    -   バイナリと関数の一覧のコミットが、取り出したコミットと同じであること
    -   関数ごとの終わり方が BASE と AFTER で同じであること
    -   トレースに事象があること
    -   元のブランチに戻っていること
-   **壊し方の確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 1-1）。
-   **予定の実行:**
    -   ステップ 1-3（選定のコミット）と、PR ごとの PR を作る前（ステップ 2-9・3-9・4-4）に、人が機械を空けた後に `/runplan` が実行する。
    -   記録の後に、タスクのディレクトリの外のファイルが変わったとき（レビューの直し、`origin/main` の取り込み）は、変えた人が人に尋ねてから実行し直す。スクリプトが変わったときは、壊し方の確認もやり直す（`requirements_process.md` の「Temporary script record」の「Rewriting」）。
-   **テスト:** コミットしない。
-   **壊し方の記録:** （`/runplan` が書く）
-   **実行の記録:** （7.1 に置く）

### 7.6. 一時スクリプトの記録（`_checks/names.go`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/names.go` と、それを走らせる `measure.sh` のサブコマンド。BASE と AFTER の名前の集まりを比べる（設計書 3.4.2）。AC-10・AC-14・AC-15 を確かめる。
-   **判定:**
    -   `go test` の終了コードが 0 で、`fail` の事象がないこと
    -   `go test -json` の行を読めること
    -   `pass` の名前の集まりが、最上位のテスト関数ごとに同じであること（対応と削ったケースを当てた後）
    -   `skip` の名前の集まりが同じであること
    -   増えた名前が、足した名前の一覧に入っていること
    -   入力のファイル（名前の対応、削ったケース、足した名前）を読めること
-   **壊し方の確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 1-2）。
-   **予定の実行:** PR ごとの PR を作る前（ステップ 2-9・3-9・4-4）に、`/runplan` が実行する。走らせ直しは 7.5 と同じである。
-   **テスト:** コミットしない。
-   **壊し方の記録:** （`/runplan` が書く）
-   **実行の記録:** （7.2 に置く）

### 7.7. `decide` のツールのコミットの記録（PR-2、AC-17・AC-20）

（`/runplan` が書く。ステップ 3-1 の洗い直し（閉じる時の関数、`readCommitObject` の呼び出し元、守りのテスト）、ツールのコミットごとのカバレッジとコマンドの並びの比べの出力、差分を読んだ結果、比べのコミットの結果と壊した版の結果、戻したコミットの木の ID）

### 7.8. `fixprguard` のツールのコミットの記録（PR-3、AC-17・AC-20）

（`/runplan` が書く。守りのテストの一覧、ツールのコミットごとのカバレッジとコマンドの並びの比べの出力、差分を読んだ結果）

### 7.9. 一時スクリプトの記録（`_checks/toolcover.go`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/toolcover.go`。ツールのコミットの親とそのコミットで、モジュールのテスト全体のカバレッジを関数ごとに比べる（設計書 3.4.3）。AC-17 のカバレッジを確かめる。
-   **判定:**
    -   どちらの `go test` も終了コードが 0 であること
    -   プロファイルと関数の範囲を読めること
    -   変えた関数の実行されない文の数が増えないこと
    -   新しい関数の文が 1 つ以上実行されること
    -   変えていない製品の関数の文のカバレッジが下がらないこと
    -   変えていないのに AFTER で見つからない関数がないこと
-   **壊し方の確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 3-2）。
-   **予定の実行:** ツールのコミットごとに、PR を作る前（ステップ 3-9・4-4）に `/runplan` が実行する。
-   **テスト:** コミットしない。
-   **壊し方の記録:** （`/runplan` が書く）
-   **実行の記録:** （7.7・7.8 に置く）

### 7.10. 一時スクリプトの記録（`_checks/cmdtrace.sh`・`cmdtrace.go`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/cmdtrace.sh` と `cmdtrace.go`。ツールのコミットの親とそのコミットで、書き込みとネットワークのコマンドの並びと、残した木とインデックスを比べる（設計書 3.4.4）。AC-17 の振る舞いの差分を確かめる。
-   **判定:**
    -   どちらのテストの実行も通ること
    -   記録を読めること
    -   まとまりごとの、比べるコマンドの並びが同じであること
    -   残した ref・木・インデックスが同じであること
    -   親の 2 回の実行で順序が決まらないまとまりが、重複を数えた集まりとして同じであること
-   **壊し方の確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 3-2）。
-   **予定の実行:** ツールのコミットごとに、PR を作る前（ステップ 3-9・4-4）に `/runplan` が実行する。
-   **テスト:** コミットしない。
-   **壊し方の記録:** （`/runplan` が書く）
-   **実行の記録:** （7.7・7.8 に置く）

## 8. 成功基準 (Success Criteria)

-   **機能:** このタスクの割合が 75% 以下である（AC-06）。届かないときは、人に諮った結果がある。
-   **品質:** 名前の集まり、カバレッジ、前提の検査、ツールの守りが保たれている（AC-10〜AC-17・AC-20）。PR-3 の AFTER で `make test` と `make lint` が通る（AC-22）。
-   **セキュリティ:** `decide` と `fixprguard` の守りと隔離が変わらない（設計書 5 章、AC-20）。ネットワークのコマンドの種類・呼び方・回数・順序が変わらない（AC-17）。
-   **文書:** `package_reference.md` の行と、`CLAUDE.md` の例外の文が、コードと合っている。

## 9. 次のステップ (Next Steps)

-   本計画と設計書の承認の後、PR-1 を始める。人が機械を空けてから `/runplan 0141` を送る。
-   最後の PR のマージの後、`docs/tasks/0141_test_spawn_reduction/_checks/` を残すかどうかを人が決める。
-   起動を減らす `decide` の契約の案は、#1228 で扱う（AC-19）。
