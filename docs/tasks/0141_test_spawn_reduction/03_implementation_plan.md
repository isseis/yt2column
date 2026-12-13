# 実装計画書：CPU 時間の大きいテストで、子プロセスの起動を減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-04 |
| Review date | 2026-12-10 |
| Reviewer | isseis |
| Comments | - |

本計画の F-NNN・AC-NN は [01_requirements.md](01_requirements.md)（以下、要件書）の項番を指し、節番号は [02_architecture.md](02_architecture.md)（以下、設計書）の節を指す。用語は、要件書 6 章と設計書 1.3 のもの（対象のファイル、対象のテスト、起動、起動元の区分、1 回の実行、読み直し、重複した読み取り、まとめた読み取り、温めたキャッシュ、守り、ケースの前提の検査、BASE・AFTER）を同じ意味で使う。

-   **確かめたコミット:** 既存のコードについての記述は、`a32f43c0` で確かめた。設計書が確かめた選定のコミット `bfa5a595` から `a32f43c0` までに、`internal/decide`・`internal/devscripts`・`internal/fixprguard`・`cmd/fixprguard`・`internal/gitstate`・`internal/cmdrunner`・`internal/fixprroute`・`internal/coveragecompare`・`internal/snapshottest`・`internal/testsplit`・`internal/devguard`・起動スクリプトの差分はない（`git diff --stat bfa5a595 a32f43c0 -- <これらのパス>` が空）。そのため、これらについての設計書の `file:line` は `a32f43c0` でもそのまま使える。`internal/mergepr` は #1331 で変わった（1.4）。
-   **その後の `origin/main`:** 本計画を書いている間に、0152 の PR-3（#1333、`7aa3a436`）がマージされた。`internal/gitstate`・`internal/decide`・`internal/cmdrunner/git.go`・`decide_launcher_test.go`・起動スクリプト・`CLAUDE.md` が変わった（1.4 の「ほかのタスクとの重なり」）。これらに触れる記述は、`7aa3a436` の行番号をあわせて書く。どの PR も、触れる箇所を始める時点で洗い直す（ステップ 2-8・3-1・4-1）。
-   **申し送り:** `design_handoff.md` の H-01〜H-08 は、設計書の付録 A が扱いを記録している。本タスクに `implementation_handoff.md` はない。
-   **設計書の直し:** 本計画を書く際に、設計書 3.2.2 が古くなっていることが分かった。設計書を決定の変更として `draft` に戻し、`mergepr` を変えないことにした（1.3 の決定 1）。設計書は、本計画と同じ PR で再び承認を受ける。

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

本計画は、選定の 13 ファイル（設計書 2.1・付録 B）のテストの CPU 時間を、変更の前の 80% 以下にする（F-002。初めの 75% を、PR-4 の実測をもとに直した。1.3.4 の決定 2）。手段は、子プロセスの起動を減らすことだけである（設計書 1.1）。

-   **テストの側:** 履歴を `git fast-import` で作り、重複した読み取りを除き、温めたキャッシュを使う（設計書 3.1）。
-   **ツールの側:** `decide` のオブジェクトの読み取りを `git cat-file --batch` にまとめ（設計書 3.2.1）、`fixprguard` の push 先を読み済みの設定の一覧から求める（設計書 3.2.3）。

その際、ケースの集まり、bash ごとの実行、git の設定に左右されないことの確かめ、ケースの前提の検査、ツールの守りを減らさない（F-003・F-004）。

### 1.2. 実装の原則

-   **テストとツールのコミットを分ける:** テストだけを変えるコミットと、ツールのコードを変えるコミットを分ける（AC-17）。最適化は、それを促した振る舞いの変更とは別のコミットにする（`CLAUDE.md` の「Performance」）。
-   **守りのテストを先に足す:** 変えるツールの関数の守りのうち、取り除くと失敗するテストがないものには、ツールを変える前に、テストだけのコミットでテストを足す（AC-20、設計書 3.5）。
-   **期待する出力を変えない:** 対象のテストとツールのテストの期待する出力と失敗の条件は変えない（設計書 3.7）。変えるのは、フィクスチャを作る関数と共有の準備だけである。
-   **並列の度合いを下げない:** `t.Parallel()` の呼び出しを除かず、ケースを直列に待たせる仕組みを足さない（AC-16）。
-   **ケースを削らない:** 削除は予定しない（設計書 3.4.2）。実装の際に削るときは、AC-11 の確かめを足す。
-   **壊し確認はそのコミットでする:** テストや前提の検査を足すコミットと変えるコミットは、作るときに壊し確認をし、結果をコミットのメッセージに書く。PR を作る前のステップには、コミットをまたぐ確かめ（計測と比べ）だけを置く。
-   **確かめは実行して残す:** 計測と確かめは `_checks/` の一時スクリプトで走らせ、結果を 7 章に記録する。コマンドを文書にだけ書くことはしない。

### 1.3. 計画の際に決めたこと（2026-12-04）

人間のレビュアーが決めたもの:

1.  **`mergepr` を変えない（設計書 3.2.2 の直し）:** 設計書 1.2 の決定 5 を、`decide`・`fixprguard` だけを変える形に直した。
    -   **理由:** 設計書 3.2.2 の 3 つの手段のうち 2 つが読み取る関数は、#1331 で共有のパッケージ `internal/gitmerge` に移った（`internal/gitmerge/gitmerge.go:306`・`:341`）。0151 の PR-4 では `decide` もこのパッケージを使う予定である（`docs/tasks/0151_local_cli_review_per_pr/03_implementation_plan.md:429`）。残る blob の覚え置きで減る起動は少ない。`a32f43c0` で `PATH` に記録用の git を置き、`mergemain_test.go` の最上位のテスト関数を 1 回走らせた。`cat-file blob` は 118 回で、同じディレクトリで同じ blob を読み直したのは 25 回（約 0.4 コア秒）だった。これでは正しさの義務に見合わない。
    -   **採らなかった案:**
        -   blob の覚え置きだけを残す案。
        -   2 つの手段を `internal/gitmerge` の変更として設計し直す案（見込みは約 74.4%）。
        -   `mergepr` をやめて予備の `testsplit` を入れる案（見込みは約 73%）。
        -   `/mkplan` を止め、設計書を先に別の PR で直す案。
    -   **ADR:** なし。このタスクの手段の範囲で、ほかのタスクを縛らない。
2.  **見込みが目標を超えても進める:** 見込みは約 75.2%（480.54 → 約 362 コア秒）になり、目標の 75% を約 1 コア秒超える（設計書 2.3）。目標は 75% のまま進め、PR ごとの実測で見込みを直す。設計書 2.3 の「諮る条件」に当たれば、次の PR に進む前に諮る。見込みはその後、約 76.4% に直した（決定 11）。
    -   **理由:** 見込みの誤差は、目標との差より大きい。そのため、実測で決めるほうが確かである。
    -   **ADR:** なし（同上）。
3.  **ほかのタスクのマージを待たない:** 0151（PR-2〜PR-5）と 0152（PR-4）は、`internal/decide`・起動スクリプト・`decide_launcher_test.go` を変える。どの PR も、それらのマージを待たずに始める。それぞれの PR で、触れる箇所を始める時点と PR を作る前の `origin/main` で洗い直す。PR-2 は温めたキャッシュ（設計書 3.1.3）が依る起動スクリプトの振る舞い（ステップ 2-8・2-9）、PR-3 は触れる関数と守りのテスト（ステップ 3-1・3-8）、PR-4 は `internal/gitstate` とそれを使うパッケージ（ステップ 4-1・4-5）である。
    -   **理由:** 設計書 3.5.1 は、実装の時点の `origin/main` で洗い直すとしている。待つと、ほかのタスクの残りの PR の数だけ遅れる。
    -   **ADR:** なし（同上）。
4.  **計測の前に人が機械を空ける:** F-002 と起動の内訳の計測は、ほかの重い処理のない機械で行う（要件書 F-002）。どの PR も計測を含むので、4 つの PR の自動送信はすべて `hold` にする。人は、計測の段取り（ほかの workspace をいつ止めるか）を決めてから `/runplan` を送る。`/runplan` は、計測の直前にも人に機械を空けてもらう。
    -   **`measure.sh` の確かめ:** `measure.sh` は、`go test` を 1 回走らせる直前に毎回、1 分間のロードアベレージを読む。1 回とは、`overall` の 1 巡、`files` と F-002 の 1 ファイルの 1 回、`spawns` と `funcs` の 1 回である。値が 4.0 以下になるまで待ち、10 分待っても下がらなければ止まる。各回に使った値を出力に書く。
    -   **値の出どころ:** 作成者が決めた。選定の計測で、`files` の各巡（すべてのファイルを 1 回ずつ）の前の値は 2.2〜3.6 だった（設計書 2.1）。新しい確かめは 1 ファイルの 1 回ごとに読むので、重いファイルの後は値が下がるまで待つことがある。その分、計測の時間が延びることは受け入れる。
    -   **採らなかった案:** ロードアベレージの確かめだけに頼って自動で送る案。人が手で測る案。
    -   **ADR:** なし（このタスクの計測の手順で、このタスクの中で閉じる）。
5.  **PR の分け方:** 計測と確かめの道具を最初の PR（PR-1）に分け、テストの側は 1 つの PR（PR-2）にする。続く PR-3 と PR-4 は、`decide` と `fixprguard` の PR である（3.2）。PR の番号は、設計書 8 章の番号と同じである。
    -   **理由:** テストの側の変更は、主にフィクスチャの作り方で、期待する出力を変えない。テストの側を分けると、計測と確かめ（AC-06〜AC-13）がそのたびに要り、割合の積の誤差も増える。
    -   **経緯（2026-12-05）:** 初めはテストの側を、道具も含めて 1 つの PR にしていた。PR の境目のレビューで、その PR が大きすぎると指摘された。人は、道具だけを先に分けることを選んだ。
    -   **道具の PR の扱い:** PR-1 は、タスクのディレクトリの中のファイル（`_checks/`、設計書、本計画）だけを変え、テストのコードもツールのコードも変えない。そのため、本計画では実装の PR に数えず、7 章の PR ごとの記録をしない。このタスクの割合は、PR-2〜PR-4 の割合の積である。PR-1 の差分がタスクのディレクトリの中に収まることは、ステップ 1-4 で確かめて 7.4 に書く。
    -   **採らなかった案:** 道具を含めて 1 つの PR のまま、危険の高いステップを最後に回す案。テストの側をさらに `internal/devscripts` とほかのパッケージに分ける案（実装の PR が増え、計測も増える）。
    -   **ADR:** なし（同上）。

作成者が決めたもの（人に諮らず、理由とともに記す。PR のレビューで確かめる）:

6.  **batch のプロセスの止め方の値:** `WaitDelay` は 5 秒、`GroupStopGrace` は 1 秒にする（設計書 3.2.1 が計画に任せた値）。理由: 同じ `decide` の `worktree-state` の `stateWaitDelay` と `stateGroupStopGrace`（`internal/decide/worktree_state.go:245-250`、`7aa3a436`）と同じ値で、パッケージの中でそろう。ADR: なし。
7.  **一時スクリプトの言語:** `measure.sh`、名前の集まりの比べ（`names.sh`）、差分の確かめ（`unchanged.sh`）、コマンドを記録するラッパーは shell にする。名前の比べは、`measure.sh` がすでに使う `jq` で `go test -json` を読む。関数ごとのカバレッジの比べ（`toolcover.go`）とコマンドの並びの比べ（`cmdtrace.go`）は Go にし、`go run` で走らせる。前者は `go/ast` で関数の範囲を求める必要があり、後者は、オブジェクトの ID をまとまりごとの番号に置き換え、重複を数えた集まりで比べる必要がある。どちらも shell で書くと読み手の負担が大きい。ADR: なし。
8.  **選定のコミットでの走らせ直しの扱い（設計書 3.4.1）:** 直した `measure.sh` の値で、設計書 2.1〜2.3 の値と、それから求めた値（2.4 の内訳、1.2 の決定の数値、8 章の量）を置き換える。値の置き換えは新しい計測の記録なので、編集上の訂正ではなく決定の変更として扱う。`/runplan` が置き換える値を人に見せて尋ね、人の答えをセッションでの再承認として設計書に記録する（`requirements_process.md` の「Editing an approved document」）。人が認めないときと、選ぶファイルか見込みが目標に届くかどうかが変わるときは、作業を止めて人に諮る。ADR: なし。
9.  **F-002 から除く関数:** #1331 が選定のコミットの後に `mergemain_test.go` に足した `TestMergemainMergeIgnoresRerere`（`internal/mergepr/mergemain_test.go:1223`）を、F-002 の計測から除く（要件書 F-002 の「測るもの」）。PR ごとの BASE の時点で、ほかにも足された関数があれば同じく除き、7.1 に記録する。ADR: なし。

PR のレビュー（Gemini）の後に人と決めたもの（2026-12-05）:

10. **覚え置きは共有の準備の値で始める（設計書 3.1.2 の直し）:** `review_records_test.go` の共有の準備のケース（約 240）は、コピーから新しいフィクスチャで始まる。初めの設計では、覚えた値が準備から持ち越されないため、覚え置きがほとんど当たらなかった。準備を作るときに `refs/remotes/origin/main` と HEAD の値を記録し、コピーしたフィクスチャの覚えた値をその値で始める。
    -   **理由:** コピーは準備とバイトの単位で同じなので、記録した値は正しい。見込みの約 4.8 コア秒（`originMainOID` の 290 回）を保てる。
    -   **採らなかった案:** 覚え置きをやめる案（正しさの義務が減るが、見込みがさらに約 5 コア秒下がる）。
    -   **ADR:** なし（テストの補助の作りで、このタスクの中で閉じる）。
11. **見込みが約 76.4% になっても進める:** `mergemain_test.go` は `Setup` がすでに `fast-import` を使い、残るテストの側の起動は 1 回ずつの読み取りと操作なので、設計書 3.1 では減らない。その分（約 5.5 コア秒）を除くと、見込みは約 76.4%（480.54 → 約 367 コア秒）になり、目標の 75% を約 6.7 コア秒超える。目標は 75% のまま進め、決定 2 のとおり PR ごとの実測で見直す。
    -   **理由:** 見込みは実測で外れうる。ステップ 2-9 の計測の後に設計書 2.3 の「諮る条件」に当たれば、そこで予備の手段を含めて諮る。
    -   **採らなかった案:** 予備の手段（`testsplit` の `go list` をまとめる）を今の計画に入れる案。目標を 77% に上げる案。
    -   **ADR:** なし（同上）。

### 1.3.1. 実装の際に決めたこと（2026-12-06）

1.  **設計書の再計測値の置き換えに伴う見込みの更新（1.3 の決定 8）:** 修正版 `measure.sh`（コミット `9351ea357c5de5cf105c98081f3c7ce54e06876f`）による選定コミット `bfa5a59593e948334b6ae08fcb5ce5f555a9056f` の再計測で、対象の 13 ファイルは同じであり、見込みは 477.04 → 約 364 コア秒（約 76.3%、目標 75% の 357.78 コア秒を約 6.3 コア秒超過）と結論が変わらないことを確認した。人の承認を得て設計書 2.1〜2.4・1.2 決定 4・8 章・付録 A を置き換えたのに合わせ、本計画 5 章の見込みも約 76.3% に合わせた。
    -   **ADR:** なし（このタスクの計測記録の更新で、ほかのタスクを縛らない）。

### 1.3.2. 実装の際に決めたこと（2026-12-09）

1.  **batch に送らない問いを今のコマンドで読まない（設計書 3.2.1）:** `verifyCommit` と `catFileBlob` から、batch に送らない問い（LF・CR・NUL を含む、`-` で始まる、空）を今のコマンドで読む経路を外し、git に問わずに `errGit` にした。
    -   **理由:** このような問いが届くのは high-review の BASE と計画のパスだけで、手順が渡す値（`git merge-base` の 40 桁の ID、タスクのディレクトリの名前の形のパス）はこの形にならない。変わるのは LF か CR を含む名前とパスだけで、その場合も安全側の判定（`errGit`、high-review では `RUN`）になる。同じ読み取りを 2 つの経路で実装する義務と、通らない経路が傷むおそれをなくす。
    -   **採らなかった案:** 今のコマンドで読む経路を残す案（PR を作った時点の設計）。
    -   **確かめ:** `TestObjectBatchSameAnswers` は、LF と CR のパスを今のコマンドが読めることを確かめたうえで `errGit` を求め、その後も batch で読めることを求める。`TestObjectReadNameWithLF` は、git が解決する LF を含む BASE で high-review が `RUN` と `errGit` を返すことを求める。今のコマンドの経路を戻すと、両方が失敗することを確かめた。拒んだ問いで batch を壊れたとして扱うようにすると、`TestObjectBatchSameAnswers` が失敗することも確かめた。
    -   **ADR:** なし（ツールの中で閉じる実装の選択で、設計書 1.2 の決定 8 の ADR の判断と同じ）。

### 1.3.3. PR のレビューの際に決めたこと（2026-12-10）

PR-3 の merge gate のクロスチェックで見つかったことについて、人が決めた。

1.  **AC-19 の例外を AC-17 の例外にもする:** 要件書の「PR のレビューの際に決めたこと（2026-12-10）」のとおり。`8d36814b` が変えた `TestObjectReadNameWithLF` と `TestObjectBatchSameAnswers` の期待は、この例外に当たる（7.4）。
    -   **ADR:** なし（要件書と同じ）。
2.  **PR を作った後のツールのコミットにも AC-17 の比べを走らせる:** `65049360` と `8d36814b` に、`toolcover.go` と `cmdtrace.sh` を走らせて 7.7 に記録した。`cmdtrace.sh` の不一致には、2026-12-08 の判断（ツールの振る舞いの違いではない）を当てた。
    -   **理由:** AC-17 は、ツールのコードを変えるコミットのすべてに比べを求める。
    -   **採らなかった案:** 改名だけのコミットと、AC-19 の例外の範囲のコミットだとして、走らせない案。
    -   **ADR:** なし（このタスクの確かめの手順である）。
3.  **PR-3 の 2 度めの計測を受け入れる:** 7.1 の「PR-3 の 2 度めの計測し直し」は、人が機械を空けたことを確かめずに、`measure.sh` のロードアベレージの待ちだけで測った（1.3 の決定 4 から外れる）。この計測を PR-3 の値として使う。
    -   **理由:** 計算は正しく、各回の前の負荷平均は 4.0 以下だった。PR-3 の割合は、目標の判断（AC-06）を PR-4 の実測まで送る材料で、PR-4 の計測は決定 4 のとおり人が機械を空けて行う。
    -   **採らなかった案:** 人が機械を空けて測り直す案。
    -   **ADR:** なし（同上）。
4.  **ステップ 3-5 の比べのやり直しを、比べのコミットなしで受け入れる:** 7.7 の「ステップ 3-5 の比べのやり直し」は、設計書 3.4.5 が求める比べのコミットと戻すコミットを置かず、作業ツリーの外のクローンでコミットせずに行った。この方法を受け入れる。
    -   **理由:** `/fixpr` のラウンドの中で、PR に比べのコミットを置けなかった。比べの変更と壊し確認は記録にあり、結果は今のコードの読み取りと合う。
    -   **採らなかった案:** 比べのコミットと戻すコミットを PR に置いてやり直す案。
    -   **ADR:** なし（同上）。

### 1.3.4. 実装の際に決めたこと（2026-12-14）

1.  **F-002 の計測を `-race` なしに統一する（要件書の「実装の際に決めたこと（2026-12-14）」、設計書 1.2.2）:** ステップ 4-5 で、`measure.sh` から `-race` を外し、壊し確認をやり直す（7.5）。そのうえで、`-race` なしで次を測る。
    -   **PR-2・PR-3 の測り直し:** BASE はマージのコミットの親、AFTER はマージのコミット（PR-2 は `0804d698`、PR-3 は `1612f2f5`）。対象の関数は、それぞれのコミットの対象のファイルから、要件書 F-002 の規則で求める。
    -   **PR-4:** BASE は取り込んだ後の merge-base、AFTER は PR-4 のテストとツールの変更をすべて含むコミット。
    -   **このタスクの割合:** 3 つの PR の `-race` なしの割合の積。7.1 の `-race` 付きの記録（PR-2・PR-3）は、経緯として残す。
    -   **全体の CPU 時間:** PR-4 の BASE と AFTER で、`-race` なしで 1 回ずつ。
    -   **理由:** タスク 0156（#1363）で、ローカルの `make test` は `-race` を付けずに走るようになった。人が、目標が `make test` の時間なので `-race` なしで統一すると決めた。
    -   **採らなかった案:** PR-4 だけを `-race` なしで測る案（積に 2 つの条件が混ざる）。PR-2 と PR-3 を、記録した BASE と AFTER（`8f0cdaf6..bd247597`、`e1feb2d5..c8a92530`）で測り直す案（PR のブランチのコミットで、マージのコミットのほうが `main` に入った変更そのものである）。
    -   **ADR:** なし（このタスクの計測の手順である）。
2.  **目標の値を 80% に変える（要件書の「実装の際に決めたこと（2026-12-14）」、設計書 1.2.2 の決定 2）:** このタスクの割合（`-race` なし）は約 79.4% で、75% に届かなかった（7.1）。ステップ 4-5 のとおり PR を作る前に諮り、人が、実測を受け入れて目標を 80% にし、予備の手段を足さないと決めた。
    -   **ADR:** なし（同上）。

### 1.4. 既存コード調査結果

`a32f43c0` で確かめた（`7aa3a436` と書いたものを除く）。

-   **`mergepr` の移動（1.3 の決定 1）:** #1331 が、`mergepr` の merge の設定と拒む規則を `internal/gitmerge` に移した。`CheckMergeDrivers`（`internal/gitmerge/gitmerge.go:230`）は、中で `ChangedOnBothSides`（`:306`）と `RenamedPaths`（`:341`）を呼ぶ。`mergepr` の `classifyConflicts` も、`RenamedPaths` を別に呼ぶ（`internal/mergepr/mergemain.go:801`）。blob を読む `Mergemain.blob` は `mergemain.go:927` にあり、5 か所から呼ばれる（`mergemain.go:849`・`:1227`、`mergemain_restore.go:218`・`:322`、`mergemain_push.go:211`）。
-   **`fast-import` の補助（設計書 3.1.1）:**
    -   **今の補助:** `internal/mergepr/test_helpers_git.go` に、次の関数がある。
        -   `Setup`（`:548-568`）は、取り込みの後に `git checkout -q -f` で作業ツリーを合わせる（`:564`）。
        -   `writeFastImportCommit`（`:570-599`）。
        -   `quoteFastImportPath`（`:601-619`）。
        -   `readFastImportMarks`（`:621-641`、`//nolint:gosec` 付き）。

        シンボリックリンクと削除は、中身の印で見分ける（`deletedFile` `:281`、`symlinkPrefix` `:285`）。
    -   **書けないもの:** 作者は `Test <test@example.com>` に固定である（`:574-575`）。マージ（2 つ目の親）と、ID で指す親は書けない。
    -   **パスの引用:** `quoteFastImportPath` は LF・`\`・`"` だけをエスケープする。これは `git help fast-import`（2.50.1）の `<path>` の規則に合う。引用した文字列で必ずエスケープするのはこの 3 つで、ほかのバイトはそのまま書ける。
    -   **呼び出し元:** `Setup` だけが呼ぶ。`Setup` を呼ぶ行は 23 ある（`mergemain_test.go` に 22 で、うち 1 つは `conflictSetup` の中、`takein_snapshot_test.go:221` に 1）。`setup_matches_legacy` は `internal/mergepr/takein_snapshot_test.go:214-242` にある。
    -   **流れの外の状態:** `git fast-import` は ref とオブジェクトだけを書き、インデックスと作業ツリーを変えない。
-   **フィクスチャの補助（設計書 3.1.1 の「使う場所」）:**
    -   **`internal/devscripts`:**
        -   汎用の `commit`（`gitfixture_helpers_test.go:138-142`）がある。作者は `Octo User`（`:105-107`）である。
        -   共有の準備に、`buildRRBase`（`review_records_test.go:178-194`）と `buildHRDBase`（`high_review_decision_test.go:45-63`）がある。
        -   準備の形は `repoShape`（`fixture_snapshot_test.go:28-41`）が比べる。比べるのは、準備のコピーと、同じ組み立ての関数で作り直したものである。比べる中身は、ref・設定・`ls-files -s` と、コミットの木・件名・親の数である。
        -   `rrFixture.work`（`review_records_test.go:203`）と `hrdFixture.work`（`high_review_decision_test.go:70`）は、作業ツリーのファイルを読んでからコミットする。
        -   `rrFixture.merge`（`review_records_test.go:239-243`）は `git merge --no-ff --no-edit` でマージする。
    -   **`internal/fixprroute`:** `newRepo`（`test_helpers.go:134`）・`commit`（`:231-236`）・`branch`（`:248`）・`setOriginMain`（`:254`）がある。ケースは、main のコミット、`setOriginMain`、枝、枝のコミットの順に作る（例: `fixprroute_test.go:33-53`）。
    -   **`internal/fixprguard`:** 雛形は `TestMain` で 1 回作る（`buildTestRepo`、`test_helpers_git.go:231-287`、`testmain_test.go:21`）。`newReviewRound`（`review_test.go:26-39`）と `addReviewCommits`（`:42-47`）が、`push` と基準の記録を挟みながら、最大 33 個のコミットを作る。
    -   **`cmd/fixprguard`:** `reviewRepo`（`main_test.go:1917-1933`）が、基準の記録と `push` を挟んで 1〜2 個のコミットを作る。
    -   **`internal/coveragecompare`:** `goRepo`（`run_test.go:31`）・`extRepo`（`:71`）・`twoDeletionsRepo`（`:813`）が、`commitAll`（`test_helpers.go:640-645`）で 2 個ずつ作る。ツールはきれいな作業ツリーを求める（`precheck.go:99`・`:104`、`run.go:60`）。
    -   **前のコミットの ID を使うコミット:** 次のコミットは、同じ列の前のコミットの ID をメッセージか中身に書く。そのため、1 つの流れに収まらない。
        -   `seen` は `end[:12]` をメッセージに書く（`review_records_test.go:226-229`）。例: `:690-694`、`rrConfigBranch` の `:806-815`。
        -   `high_review_decision_test.go:343-347` は `c1[:12]`・`c2[:12]` を書く。
        -   `addReviewCommits` は `p.r.Head()` を中身に書く（`internal/fixprguard/review_test.go:42-47`）。
    -   **git の起動を残す箇所の例:** 次の箇所は、作った後の git の状態か、普通の git の振る舞いに依る。
        -   `--cleanup=verbatim`（`review_records_test.go:433`）。
        -   replace ref（`:500-501`・`:2052`）と graft（`:2067`）。
        -   `.gitattributes` を `git diff` で確かめるもの（`:735-740`・`:1663-1668`）。
        -   `reset --hard`（`:1482`・`:1987`・`:2092`）と `hash-object --literally`（`:2083-2091`）。
        -   サブモジュール（`rrSubmodule` `:370`、`fixprroute_test.go:532-546`）。
        -   設定のシナリオ（`:913-919`）。
        -   フックと作業ツリーの状態を前提にする `fixprguard` のケース。
    -   **gosec の先例:** テストの補助（`_test.go` でない `test_helpers.go`）で git を起動する箇所は、`//nolint:gosec` に理由を添えている（`internal/fixprroute/test_helpers.go:169`）。`_test.go` に対する lint の除外は、これらのファイルには当たらない（`.golangci.yml:119-125`）。
-   **重複した読み取り（設計書 3.1.2）:**
    -   **`originMainOID`:** `gitfixture_helpers_test.go:202-212` は、`exec.Command` で直に git を起動する。呼び出し元は `runReviewRecords`（`review_records_test.go:25`、呼び出しは 12 か所）と `adr_candidates_docs_test.go:111` である。`high_review_decision_test.go` には、同じ働きの `tryRevCommit`（`:110-119`）がある。
    -   **HEAD の読み取り:** `rrFixture.head`（`review_records_test.go:196`）を呼ぶ行は 60 行、`hrdFixture.head`（`high_review_decision_test.go:65`）は 5 か所である。
    -   **名前のついたメソッドを通らない ref の書き込み:** ケースの本体には、汎用の `git` で `origin/main` を書く箇所と、HEAD を動かす箇所がある。
        -   `origin/main` を書く: `update-ref` の `:585`・`:1581`・`:1958`・`:1981`・`:2081`・`:2309`、削除の `:769`、木を指す `:773`。
        -   HEAD を動かす: `:433`・`:1482`・`:1584`・`:1656`・`:1658`・`:1987`・`:2047`・`:2049`・`:2062`・`:2064`・`:2092`。
        -   `high_review_decision_test.go` には、`:384-389`・`:620`・`:672` がある。
    -   **フィクスチャの外の書き込み:** 次の 2 つも、ref と `.git` の中身を変えうる。
        -   スクリプトと `decide` の実行（`runScript`・`runDecideTool`、`gitfixture_helpers_test.go:166`・`:219`）。
        -   `f.write` による `.git` の下への書き込み（例: graft の `:2067`）。
    -   **準備のコピー:** 共有の準備（`rrPrepShared`）は別の `gitFixture` で作る。ケースは、コピーに対して新しい `gitFixture` を使う（`review_records_test.go:972-975`）。そのため、準備を作るときに `refs/remotes/origin/main` と HEAD の値も記録し、コピーしたフィクスチャの覚えた値をその値で始める（1.3 の決定 10）。コピーは準備とバイトの単位で同じなので、その値は正しい。
-   **`internal/snapshottest`:** `Load`（`snapshot.go:118`）が、準備の失敗と skip を、それに依るケースへ伝える（`runBuild` `:161-200`、`Load` の `:147`・`:150`・`:152`）。準備は 1 回だけ作り、それを待つケースは作り終えた後に並列で走る（`:124-136`）。`internal/devscripts` と `internal/mergepr` が BASE で使っている。
-   **テストだけのパッケージの登録:** テストだけのコードを持つパッケージは `testOnlyPackageDirs`（`internal/pipeline/pipeline_test.go:540`）に挙げる。挙げると、`//go:build test` の制約が確かめられる。`internal/snapshottest` も挙がっている。
-   **`coverage-compare` と `_checks`:** `make coverage-compare` は、どの深さの `*.go` の差分も読む（`internal/coveragecompare/target_go.go:12`）。`//go:build` の行のないファイルは製品のコードとして扱う（`product.go:20-40`）。`_checks/` の Go のファイルには、その行がない。
-   **`decide`（設計書 3.2.1）:**
    -   **`readCommitObject` の呼び出し元:** `readCommit`（`internal/decide/git.go:190`）と `(*rrState).commit`（`review_records.go:670`）である。`readCommit` は `high_review.go:277`・`:353`・`:451` から、`commit` は `review_records.go` の 11 か所（`:786` など）から呼ばれる。多くは `rev-list` の出力か、`resolveShortCommit`・`objectType` で確かめた ID を渡す。すべての呼び出し元がコミットと確かめた ID だけを渡すことは、まだ確かめていない（ステップ 3-1 の作業）。
    -   **止め方の値の先例:** `stateWaitDelay = 5 * time.Second`・`stateGroupStopGrace = time.Second`（`internal/decide/worktree_state.go:245-250`、`7aa3a436`）がある。
-   **守りのテスト（設計書 3.5）:** 設計書 3.5.1 と 3.5.3 の表で「なし（足す）」の守りを狙うテストは、`a32f43c0` で探した限り見つからなかった。取り除いて失敗しないことは、ステップ 3-1・3-2・4-2 で確かめる。設計書が計画に任せた行は、次のとおりである。
    -   **取り消された context:** `decide` を通るテストは見つからなかった。近いものは `internal/decide/fixpr_route_test.go:332` だけで、`fixpr-route` の git を確かめる。
    -   **`adr-candidates` の `origin/main` がコミットを指さない:** `internal/devscripts/adr_candidates_docs_test.go:232`（blob）・`:236`（木）がある。
    -   **`fixprguard` の push 先:** どのテストも `origin` だけを使う（`internal/fixprguard/test_helpers_git.go:22`）。名前の拒否（`internal/fixprguard/gitstate.go:508`）のテストもない。
        -   **BASE で git が担う守り:** 最後の値をとる規則、空のサブセクションの区別、NUL を含む名前は、BASE では `git config --get` が担う（`gitstate.go:277-286`・`:492-509`）。そのため、BASE では取り除けない。
    -   **一覧の形の検査:** `TestParseConfigListRejects` は、`internal/fixprguard` ではなく `internal/gitstate/configlist_test.go:78` にある（設計書 3.5.3 の表は、パッケージを書いていない）。
-   **git の設定のシナリオ（AC-15）:** 13 ファイルのうち、設定を変えても結果が変わらないことを確かめるものは次のとおりである。どれも、設定を入れたリポジトリでツールを走らせる今の作りを残す。
    -   `review_records_test.go`: `checkConfigScenarios`（`:887`、`TestReviewRecordsCoverage` の `:1111` から）、`submodule.sub.ignore`（`:513`）。
    -   `decide_launcher_test.go`: `TestDecideLauncherTreeIsolation`（`:405`、`7aa3a436` では `:424`）、`TestDecideLauncherEnvAndCacheIsolation`（`:544`、同 `:563`）。
    -   `mergemain_test.go`:
        -   `TestMergemainBeginPremisesAndNothingToTakeIn` の `ok`（`:194`、設定は `:212`）。
        -   `TestMergemainMergeIgnoresConfiguredMergeOptions`（`:1205`）。
        -   `TestMergemainMergeIgnoresRerere`（`:1223`、F-002 の外）。
        -   `TestNewMergemainIgnoresTheCallersGitEnvironment`（`:1281`）。
    -   `worktree_flow_test.go`: `TestRoundIgnoresOtherBranchConfig`（`:806`）、`TestWorktreeIgnoresProcessDir`（`:884`）、`TestPushExplicitRefspec`（`:680`）。
    -   `gitstate_test.go`: `TestOtherBranchConfigIgnored`（`:489`）。
    -   `fixprguard/review_test.go`: `TestPushReviewed` の「explicit_refspec」（`:298`）。
    -   `coveragecompare/run_test.go`: `TestDiffIgnoresUserGitConfig`（`:712`）。
    -   `fixprroute_test.go`: `TestClassifyIgnoresGitConfiguration`（`:477`）。

    設定の変化で止まることを確かめるケース（例: `TestBaselineDetectsChange`、`gitstate_test.go:92`）も、同じく今の作りを残す。
-   **bash ごとのサブテスト（AC-14）:** `TestDecideLauncherBash32`（`decide_launcher_test.go:1022`、`7aa3a436` では `:1041`）だけが、`scriptBashes`（`bash_helpers_test.go:21`）で `path-bash` と `bin-bash-3` のサブテストを作る。`cross_check_state_docs_test.go` は `path-bash` だけを走らせる（`:29`・`:256`）。設計書 7.4 の AC-14 の行も、本計画で直した。
-   **ほかのタスクとの重なり（1.3 の決定 3）:**
    -   **0152 の PR-3（マージ済み、`7aa3a436`）:** `decide` に `worktree-state` を足した。
        -   `decide` が `gitstate.ParseConfigList` を使うようになった（`internal/decide/worktree_state.go:740`）。
        -   起動スクリプトの `EXTRACT_PATHS` に `internal/gitstate` が入った。
        -   `ParseConfigList` は `ConfigValuesOnly` の形を受け付け、名前の検査を強めた。値を読まないと書く注記は `internal/gitstate/configlist.go:33-36` に移った。
        -   `CLAUDE.md` の `internal/gitstate` と判定のツールの例外の文が変わった。
    -   **0152 の PR-4:** 状態チェックの呼び出し元を移す。
    -   **0151 の PR-4:** `decide` が `internal/gitmerge` を使い、起動スクリプトの `EXTRACT_PATHS` と `TMPDIR` の渡し方、`decide_launcher_test.go` を変える（0151 の計画 `:276-277`）。

    どれも、対象のファイルを変えうる。F-002 は PR ごとの BASE で比べるので、ほかのタスクの変化は比べに入らない。
-   **型による強制:** 設計書が置く新しい型（`fastimporttest.EntryKind`・`gitstate.ConfigKey`・`decide` の `batchKind`）は、零値を不正とする列挙か、比べに使う値の組である。具体的な型で振る舞いを選ぶ設計ではないので、組み立ての経路を列挙するガードは置かない。

## 2. 実装のステップ (Implementation Steps)

### フェーズ 1: 計測と確かめの一時スクリプト（設計書 3.4.1〜3.4.4）

- [x] **ステップ 1-1: `measure.sh` の欠けを直し、F-002 の計測を足す**
  - 対象: `docs/tasks/0141_test_spawn_reduction/_checks/measure.sh`・`forkorigin.go`・`listtests.go`
  - 設計書 3.4.1 の「直す欠け」の 4 つを直す（同じ出力先で走らせ直すと古い行が残る、`select` が数を確かめない、`spawns` の末端の名前、事象のないトレース）。
  - 最初の取り出しの前に、`measure.sh` は自分と補助を作業ツリーの外の出力先にコピーし、そこから走らせる。コピーは、測る作業ツリーを自分の場所から求めず、コピーの前に決めた最上位のパスを受け取る。出力先が、そのリポジトリのどの作業ツリー（`git worktree list`）の中にもないことを確かめる。コピーした補助のコミットを出力に書く。
  - コミットを取り出すサブコマンド（F-002 の計測と、BASE と AFTER の `spawns`）は、始める前に、HEAD が想定のブランチであることを確かめる。`trap` で元のブランチに戻せるのは、受け取れるシグナルで終わるときだけである（`SIGKILL` では戻せない）。そのため、`/runplan` は長い計測をバックグラウンドで走らせ、コマンドの時間の上限で切られないようにする。
  - F-002 の計測のサブコマンドを足す。設計書 3.4.1 の「F-002 の計測」のとおり、関数の一覧を受け取る。
    -   BASE と AFTER を作業ツリーで交互に取り出し、対象のファイルごとに 3 回ずつ測る。
    -   バイナリと関数の一覧は、コミットの ID ごとに置く。
    -   選んだ関数のどれかが `pass` 以外で終われば止まる（F-002 の「すべて走って合格した」）。
    -   出力は、中央値と PR の割合である。
  - ロードアベレージの確かめ（1.3 の決定 4）を、すべてのサブコマンドの各回の前に入れる。
  - `spawns` を、同じ関数の一覧で BASE と AFTER について走らせられるようにする（AC-08）。バイナリと関数の一覧は、F-002 の計測と同じく、コミットの ID ごとに置く。
  - 各判定が少なくとも 1 つの壊し方で失敗することを確かめ、7.5 の壊し確認の記録に書く。
- [x] **ステップ 1-2: 名前の集まりの比べと、差分の確かめを足す（AC-10・AC-16・AC-18・AC-19）**
  - 対象: `_checks/names.sh`（新規）と `_checks/unchanged.sh`（新規）
  - `names.sh` は、設計書 3.4.2 のとおりに作る。
    -   BASE と AFTER で `go test -tags test -race -count=1 -json` を走らせる。`pass` と `skip` の名前の集まりを、最上位のテスト関数ごとに比べる。
    -   名前の対応、削ったケース、足した名前の一覧は、ファイルで受け取る。
    -   走らせるパッケージは、AC-10 の 4 つの種類を `go list` の依存の一覧から求める。共有のパッケージ（`internal/cmdrunner`・`internal/gitstate`）を変える PR では、それに依るテストのパッケージもすべて含める。求めたコマンドと一覧を 7.2 に書く。
  - `unchanged.sh` は、PR の merge-base と head を比べる。
    -   Makefile と `.github/workflows/` に差分がないこと（AC-16）。
    -   どのツールの `const Protocol` の行も変わっていないこと（AC-18）。
    -   `decide` の契約を確かめるテストのファイルの差分の塊を出すこと（AC-19）。対象は、`decide` を走らせる `internal/devscripts` のテストのファイルと `internal/decide` のテストのファイルである。集まりは、BASE と AFTER のそれぞれで求めた和にする（AFTER で `decide` の呼び出しを削ったファイルも含めるため）。対象のファイルの集まりを求められないときと、空のときは止まる。
  - `names.sh` と、ステップ 1-3 の `toolcover.go`・`cmdtrace.sh` は、2 つのコミットを、作業ツリーの外の一時的な `--shared` のクローンで取り出す（`internal/coveragecompare/checkout.go` と同じ）。作業ツリーは取り出さない。
  - 各判定が少なくとも 1 つの壊し方で失敗することを確かめ、7.6 と 7.11 に書く。
- [x] **ステップ 1-3: ツールのコミットを確かめる一時スクリプトを足す（設計書 3.4.3・3.4.4）**
  - 対象: `_checks/toolcover.go`（新規。関数ごとのカバレッジの比べ）、`_checks/cmdtrace.sh`（新規。コマンドを記録するラッパーと、親とそのコミットでテストを走らせる手順）、`_checks/cmdtrace.go`（新規。記録の比べ）
  - 設計書 3.4.3 と 3.4.4 のとおり。実行のタイミングによってカバレッジの判定が落ちたときは、走らせ直さずに止まって人に尋ねる。
  - 各判定が少なくとも 1 つの壊し方で失敗することを確かめ、7.9 と 7.10 に書く。
- [x] **ステップ 1-4: 選定のコミットで走らせ直す（設計書 3.4.1、1.3 の決定 8）**
  - 人に機械を空けてもらってから行う。
  - `bfa5a595` を detached HEAD で取り出し、ステップ 1-1 の `_checks/` を載せた一時的なコミットを作る。名前のついたブランチは作らない。そこで `overall`・`files`・`select`・`spawns`・`funcs` を走らせる。一時的なコミットは push せず、終わったら元のブランチに戻る。`bfa5a595` と、コピーした `_checks/` を持つブランチのコミットの ID を 7.1 に書く。
  - 選ぶファイルが同じ 13 ファイルで、見込みの結論が変わらないときは、置き換える値を人に見せて尋ねる。人が認めたら、設計書 2.1〜2.3 の値とそれから求めた値（1.3 の決定 8）を直した版の値に置き換え、セッションでの再承認として記録する（1.3 の決定 8）。PR の説明にも、その決定の変更を書く。
  - 人が認めないときと、選ぶファイルか見込みが目標に届くかどうかが変わったときは、作業を止めて人に諮る。
  - PR を作る前に、merge-base からの差分のファイルの名前がすべて `docs/tasks/0141_test_spawn_reduction/` の下にあることを確かめ、名前の一覧と 2 つのコミットの ID を 7.4 に書く（1.3 の決定 5）。

**完了条件:** グリーンゲートと `make doc-guard` が通る。一時スクリプトの壊し確認の記録が 7.5・7.6・7.9・7.10・7.11 にある。選定のコミットでの走らせ直しの結果が、設計書と 7.1 にある。

### PR-1 作成ポイント: measurement and verification scripts

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `chore(0141): 計測と確かめの一時スクリプトを足し、選定を測り直す`

**レビュー観点**: `measure.sh` の BASE と AFTER の取り出しと、どの終わり方でも元のブランチに戻ること / F-002 の、選んだ関数がすべて `pass` で終わることの確かめ / 各スクリプトの判定と壊し確認の記録 / 設計書 2.1〜2.3 の値の置き換えと、セッションでの再承認

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-1・1-4 は、作業ツリーで BASE と AFTER を取り出し、どの終わり方でも元のブランチに戻す回復の流れを持つ、孤立した危険の高いステップである。上位より軽いモデルでは、途中で止まったときに作業ツリーを BASE のまま残す経路や、計測の判定が黙って通る経路を作りやすい

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1348
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: テストの側（設計書 3.1、8 章の 2）

フィクスチャを流れに移すステップ（2-2・2-3・2-4・2-5・2-6）には、次の決まりを当てる。

-   **流れを分ける:** 同じ列の前のコミットの ID をメッセージか中身に使うコミットの前で、流れを分ける（1.4 の「前のコミットの ID を使うコミット」）。分けた間では、ID を印のファイルから読み、git を起動しない。
-   **作業ツリーを合わせる:** 取り込みがチェックアウト中のブランチに書いたときは、作業ツリーやインデックスを読む操作、または git でコミットする操作の前に、git を 1 回起動して作業ツリーとインデックスを HEAD に合わせる（先例は `Setup` の `:564`）。
-   **今の作り方と比べる:** 移した補助ごとに、今の git の作り方を `legacy` の補助としてテストに残し、比べるテストを置く（先例は `setup_matches_legacy`）。比べるのは、木・親・メッセージのバイト・作者と記録者の名前とメールアドレス・インデックス・作業ツリーである。比べるテストは、対象のファイルの外の新しいテストのファイルに置く。F-002 の計測に入れないためである。`repoShape` は、同じ組み立ての関数どうしを比べるので、これに代わらない。今の作者（`Octo User` など）とメッセージの形（`git commit` の整形、`git merge` の生成するメッセージ）は保つ。コミットの時刻は、列の中で 1 つずつ増やす。同じ時刻のコミットが並ぶと、`--topo-order` のない `rev-list` の順序が今と変わりうるためである。
-   **前提の検査を崩す（AC-13）:** そのステップが変える準備に当たる設計書付録 C の前提の検査を挙げる。崩して失敗することを確かめ、そのコミットのメッセージに書く。
-   **lint:** `_test.go` でない補助（`internal/fastimporttest` を含む）で、git の起動や印のファイルの読み取りを gosec が指すときは、その呼び出しだけに `//nolint:gosec` と理由を添える（1.4 の「gosec の先例」、`internal/mergepr/test_helpers_git.go:625`）。

- [x] **ステップ 2-1: `internal/fastimporttest` を作る**
  - 対象: `internal/fastimporttest/`（新規。`//go:build test` のファイルだけ）、`internal/pipeline/pipeline_test.go`（`testOnlyPackageDirs`）、`docs/dev/conventions/package_reference.md`
  - 設計書 3.1.1 の `EntryKind`・`Entry`・`Parent`・`Commit`・`Write` を置く。
    -   マージ（2 つ目の親）と、ID で指す親を書けるようにする。
    -   作者と記録者は、呼び出し元が渡す。
    -   パスの引用は、今の `quoteFastImportPath` と同じく LF・`\`・`"` をエスケープする（1.4）。NUL を含むパスは拒む。
  - 印のファイルを読む関数も、このパッケージに移す（今の `readFastImportMarks`）。各パッケージに同じ関数を置かない。
  - パッケージの制約（`.gitignore` に当たるパスも書く、変換やフィルタを通さない）を doc コメントに書く。
  - 次のテストを置く。それぞれ、確かめるものを壊すと失敗することを確かめ、コミットのメッセージに書く。
    -   設計書 3.1.1 の「同じであることの確かめ」のテスト。種類ごとに 1 つずつと、引用が要るパス（LF・`"`・`\`・先頭の空白・ASCII でない文字）を含める。
    -   拒否のテスト（零値の `EntryKind`、2 つとも、またはどちらも設定した `Parent`、NUL を含むパス）。
  - `testOnlyPackageDirs` と `package_reference.md` に足す（`TestFakesCarryBuildTag`・`TestPackageReferenceListsPackages`）。
- [x] **ステップ 2-2: `internal/mergepr` のテストの補助を `internal/fastimporttest` に替える**
  - 対象: `internal/mergepr/test_helpers_git.go`
  - `Setup` が `fastimporttest.Write` と印を読む関数を使うようにする。`writeFastImportCommit`・`quoteFastImportPath`・`readFastImportMarks` を消す。`setup_matches_legacy` は変えずに残す（設計書 3.1.1）。
- [x] **ステップ 2-3: `internal/devscripts` の履歴を流れで作る**
  - 対象: `internal/devscripts/gitfixture_helpers_test.go`・`review_records_test.go`・`high_review_decision_test.go`
  - 続けて複数のコミットを作る箇所を、`fastimporttest.Write` の取り込みに替える。対象は、`buildRRBase`・`buildHRDBase` と、ケースの準備のコミットの列（例: `review_records_test.go:690-694`、`rrConfigBranch` `:806-815`、`high_review_decision_test.go:343-351`）である。
  - 1.4 の「git の起動を残す箇所」に当たる箇所と、作った後の作業ツリー・インデックス・設定・フックに依る箇所は残す（設計書 3.1.1）。移さない箇所の判断は、コミットのメッセージに書く。
- [x] **ステップ 2-4: `internal/fixprroute` の履歴を流れで作る**
  - 対象: `internal/fixprroute/test_helpers.go`・`fixprroute_test.go`
  - main のコミット、`setOriginMain`、枝、枝のコミットの列（例: `fixprroute_test.go:33-53`・`:190-212`）を流れに替える。1.4 の「git の起動を残す箇所」と、`TestClassifyIgnoresGitConfiguration`（`:477`）の作りは残す。
- [x] **ステップ 2-5: `internal/fixprguard` と `cmd/fixprguard` の履歴を流れで作る**
  - 対象: `internal/fixprguard/test_helpers_git.go`・`review_test.go`、`cmd/fixprguard/test_helpers.go`・`main_test.go`
  - 基準の記録や `push` を挟まないコミットの列を流れに替える。`addReviewCommits` は前のコミットの ID を中身に書くので、フェーズ 2 の決まりのとおり分けるか、git の起動を残す。`Before` のフックの中で呼ぶ箇所（`review_test.go:285`）と、作業ツリー・インデックス・フックに依る箇所は残す。
- [x] **ステップ 2-6: `internal/coveragecompare` の履歴を流れで作る**
  - 対象: `internal/coveragecompare/test_helpers.go`・`run_test.go`・`precheck_test.go`
  - `goRepo`・`extRepo`・`twoDeletionsRepo` などのコミットの列を流れに替える。ツールはきれいな作業ツリーを求めるので、取り込んだ後に作業ツリーとインデックスを HEAD に合わせる。
- [x] **ステップ 2-7: `internal/devscripts` の重複した読み取りを除く**
  - 対象: `internal/devscripts/gitfixture_helpers_test.go`・`review_records_test.go`・`high_review_decision_test.go`
  - 設計書 3.1.2 のとおり、`refs/remotes/origin/main` と HEAD の値を覚える。
    -   覚えるのは、名前のついたメソッドが書いた時と、共有の準備のコピーでフィクスチャを始めた時（準備を作ったときに記録した値）である。
    -   捨てるのは、ほかの経路で ref が変わりうる時である。1.4 の「名前のついたメソッドを通らない ref の書き込み」と「フィクスチャの外の書き込み」の経路のすべてで捨てる。
  - `originMainOID` と `tryRevCommit` は読むだけなので、覚えた値から読むようにする。
  - 捨てることを確かめるテストを足す。直の起動の経路と、汎用の `git` の経路の両方を確かめる。共有の準備の値で始めたフィクスチャが、ケースの書き込みの後に古い値を返さないことも確かめる。テストは、書く前に値を覚えていることを確かめてから、書いた後に新しい値を読むことを確かめる。捨てる処理を外すと失敗することを確かめ、コミットのメッセージに書く。
- [x] **ステップ 2-8: `decide_launcher_test.go` に温めたキャッシュを入れる**
  - 対象: `internal/devscripts/decide_launcher_test.go`
  - 始める時点の `origin/main` で、温めたキャッシュが依る起動スクリプトの振る舞い（キャッシュの場所、`TMPDIR` の渡し方、`EXTRACT_PATHS`）と `decide_launcher_test.go` を洗い直す（1.3 の決定 3）。設計書 3.1.3 の前提が崩れていれば、作業を止めて人に諮る。結果は 7.4 に書く。
  - 設計書 3.1.3 のとおり。キャッシュを作る実行、コピー先と権限、前提の検査を置く。キャッシュを作る実行は、温めたキャッシュを使うどのケースとも違うタグを使う。前提の検査の増えた数は、ケースの最初の起動スクリプトの呼び出しで数える。
  - 空のキャッシュのまま残すケースは、設計書 3.1.3 に挙げたサブテストである。
    -   `TestDecideLauncherEnvAndCacheIsolation` のキャッシュの共有・根の確かめ・24 時間の掃除・相対の `TMPDIR`。
    -   `TestDecideLauncherExitCodes` のビルドの失敗。
    -   `TestDecideLauncherBash32` の `bin-bash-3`。

    実装の時点で、ほかにこれらの性質を確かめるケースが見つかれば、それも残し、コミットのメッセージに書く。
  - 次の壊し方で、それぞれテストが失敗することを確かめ、コミットのメッセージに書く（AC-13）。
    -   コピーを置かない。
    -   コピーを違う実行の ID の場所に置く。
    -   キャッシュを作る実行で、起動スクリプトが作業ツリーか `PATH` に書く。今は `TestDecideLauncherNoWorktreeOrPathWrite`（`:499`、`7aa3a436` では `:518`）が確かめているので、温めたキャッシュの構築に移っても見逃さないことを確かめる。
  - 前提の検査の値（増えるキャッシュのファイルの数など）が本物の実行で成り立たないときは、作業を止めて人に諮る。
  - 共有の準備を待つことが「直列に待たせる」に当たらないと判断した理由を、7.4 に書く（AC-16）。
- [x] **ステップ 2-9: PR-2 の計測と確かめを記録する**
  - PR を作る前の `origin/main` を取り込み、ステップ 2-8 の洗い直しをもう一度する（1.3 の決定 3）。
  - 人に機械を空けてもらってから、ステップ 1-1・1-2 のスクリプトを走らせる。記録は 7 章の各節に書く。
  - F-002 の計測、PR の割合、見込みの直し（設計書 2.3 の「確かめる時点」）を 7.1 に書く。流れを分けたことで減る量が変わったときは、それも見込みに入れる。諮る条件に当たれば、PR を作る前に止まって諮る。
  - AC-08 の起動の内訳を 7.1 に書く。
  - AC-10・AC-14・AC-15 の名前の集まりを 7.2 に書く。
  - AC-12 の `make coverage-compare` を 7.3 に書く。範囲は、テストだけを変えたコミットが続く範囲である。`_checks/` の Go のファイルを変えたコミットはこの範囲に含めず、範囲の中にあれば、そこで範囲を分ける（1.4 の「`coverage-compare` と `_checks`」）。
  - `unchanged.sh` の結果と、AC-16・AC-19 の差分を読んだ結果を 7.4 に書く。
  - AC-13 で崩した前提の検査の一覧と、それを書いたコミットを 7.4 に書く。
  - CI の記録（AC-09）は、PR を作った後に 7.1 に足す。

**完了条件:** グリーンゲートと `make doc-guard` が通る。ステップ 2-9 の記録が 7 章にある。

### PR-2 作成ポイント: test fixtures built with fast-import and a warm build cache

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8 / 2-9

**推奨タイトル**: `test(0141): テストのフィクスチャの子プロセスの起動を減らす`

**レビュー観点**: 流れで作った履歴が、今の作り方の履歴と同じになること（`legacy` の比べ） / 取り込みの後に作業ツリーを合わせること / 温めたキャッシュの前提の検査が、コピーを使わないビルドを見逃さないこと / 覚えた ref と HEAD が、ref を書いた後に古い値を返さないこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 2-7 は名前のついたメソッドの外の書き込みの後に古い ref と HEAD を返しうる覚え置きを、ステップ 2-8 は並列のケースが共有する温めたキャッシュを扱う、孤立した危険の高いステップである。多くのテストを変えるが、変えるのはフィクスチャだけで、今の作り方との比べと名前の集まりで機械的に確かめるので、`high` の条件には当たらないとした。上位より軽いモデルでは、値を捨てる経路の漏れや、コピーを使わずに黙って通る経路を見逃しやすい

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1352
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: `decide` のまとめた読み取り（設計書 3.2.1・3.4.3〜3.4.5・3.5.1、8 章の 3）

ツールのコミット（ステップ 3-3・3-4・3-6）は、作るときにミューテーションテストをし、結果をそのコミットのメッセージに書く（AC-17）。

- [x] **ステップ 3-1: 呼び出し元と守りのテストを洗い直す（1.3 の決定 3）**
  - その時点の `origin/main` で、まとめた読み取りを呼ぶサブコマンドとモードの関数を挙げる。0151 と 0152 が足したもの（`worktree-state` など）も含める。設計書 3.2.1 の「閉じる時」の関数の一覧に足すものがあれば、7.7 に書く。
  - `readCommitObject` の呼び出し元のそれぞれが、コミットと確かめた ID だけを渡すことを確かめ、7.7 に書く（設計書 3.2.1）。タグの ID を渡しうる呼び出し元があれば、作業を止めて人に諮る。
  - 設計書 3.5.1 の表の守りのそれぞれについて、取り除くと失敗するテストを挙げ、7.7 に書く。
  - `CLAUDE.md` の判定のツールの例外の文の、その時点の形を確かめる（ステップ 3-7）。
- [x] **ステップ 3-2: 守りのテストを先に足す（テストだけのコミット、AC-20）**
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
- [x] **ステップ 3-3: `internal/cmdrunner` に `Start` を足す**
  - 対象: `internal/cmdrunner/`、`docs/dev/conventions/package_reference.md`
  - 設計書 3.2.1 の `Stream` と `Start` を足す。今の `Run` と `RunInput` は変えない。
  - 設計書 3.2.1 の `Stream` の約束のそれぞれを、テストで確かめる。
    -   標準エラーに大量に書く子プロセスでも止まらないこと。`MaxOutput` を超えた標準エラーはエラーにせず、0 以外の終わりでは先頭を残すこと。
    -   context で止まること。止まった後の `Write` と `Read` が戻ること。
    -   `Kill` で止まること。
    -   パイプを開いたままの子孫プロセスがいても、`WaitDelay` の後に戻ること。
    -   0 以外の終わりが `*ExitError` になること。
    -   `Close` が、残りの標準出力を捨てて終わりを待つこと。
  - 各テストについて、確かめるものを壊すと失敗することを確かめ、コミットのメッセージに書く。
  - `package_reference.md` の `internal/cmdrunner` の行の主な名前に足す。
- [x] **ステップ 3-4: `decide` のオブジェクトの読み取りを batch にまとめる**
  - 対象: `internal/decide/git.go`・`review_records.go`・`high_review.go`・`adr_candidates.go`・`*_test.go`
  - 設計書 3.2.1 のとおり、`objectBatch` を置く。
    -   置くものは、まとめた読み取りの 5 つの関数、batch に送らない問い、持ち主と閉じる時、失敗の順位、壊れた状態、出力として受け付ける形である。
    -   止め方の値は、1.3 の決定 6 のとおりにする。
  - テストは設計書 7.1 のとおりである。
    -   受け付ける形の答えと拒否する答え（設計書 3.2.1 の表の各行）を、偽の答えで確かめる。
    -   拒否の後の読み取りと、閉じたときの失敗の順位を確かめる。
    -   まとめた読み取りの答えを、git のコマンドを直に走らせた答えと比べるテストを置く（LF か CR を含むパスと、`-` で始まる名前を含む）。
    -   閉じる時を確かめるテストを置く。設計書 3.2.1 の「閉じる時」の関数（モードの関数、`evalHighReview`、`evalADRCandidates` と、ステップ 3-1 で足したもの）の、エラーで戻る経路を含むすべての戻り方で閉じることを、偽の `objectBatch` で閉じた回数を数えて確かめる。壊れた batch を閉じると `Kill` を呼ぶことは、偽の `Stream` で確かめる。
  - 変えた後のコードで、batch に移った守り（設計書 3.5.1 の表の、EOF・終了コード 128・形にない答えで `errGit` を返すことなど）を 1 つずつ取り除き、失敗するテストをコミットのメッセージに書く。
  - コミットのメッセージに、正しさの義務（同じ答え、答えの対応）を書く。
- [x] **ステップ 3-5: 比べのコミットと、それを戻すコミットを置く（設計書 3.4.5）**
  - ステップ 3-4 のすぐ後に、まとめた読み取りの答えを今のコマンドの答えと比べ、違えば止まる処理を足すコミットを置く。`internal/decide` と `internal/devscripts` のテスト全体を 1 回走らせ、結果を 7.7 に書く。
  - その前に、答えを 1 つ壊した版で同じテストを走らせ、比べが止まることを確かめて 7.7 に書く。
  - 次のコミットで比べのコミットを戻し、木の ID がステップ 3-4 のコミットと同じことを 7.7 に書く。
- [x] **ステップ 3-6: `resolve12` と `isAncestor` の答えを 1 回の実行の中で覚える**
  - 対象: `internal/decide/review_records.go`・`*_test.go`
  - 設計書 3.2.1 の「まとめない読み取り」の後半のとおり、鍵は問いの全体で、失敗は覚えない。この義務を壊すと失敗するテストを置き、義務をコミットのメッセージに書く。
- [x] **ステップ 3-7: 例外の文を直す（AC-21）**
  - 対象: `CLAUDE.md`
  - 「Declare, don't infer」の判定のツールの例外の範囲に、`cat-file --batch` の答えの形を読むことを足す（設計書 3.2.1 の「例外の文」）。
- [x] **ステップ 3-8: PR-3 の計測と確かめを記録する**
  - PR を作る前の `origin/main` を取り込み、ステップ 3-1 の洗い直しをもう一度する（1.3 の決定 3）。
  - ツールのコミット（ステップ 3-3・3-4・3-6）のそれぞれで、ステップ 1-3 のスクリプトを使い、カバレッジとコマンドの並びを比べる。書き込みとネットワークの経路の差分も読む。結果は 7.7 に書く（AC-17）。
    -   パッケージは `internal/decide`・`internal/devscripts` である。
    -   ステップ 3-3 では `internal/cmdrunner` も足す。`Start` は関数を足すだけなので、今の関数を使うほかのツールは、カバレッジの比べ（変えていない関数が下がらないこと）で確かめる。
  - ステップ 2-9 と同じ記録をすべてする。AC-12 の範囲は、ステップ 3-2 のコミットを含む、テストだけを変えたコミットが続く範囲のすべてである。

**完了条件:** グリーンゲートと `make doc-guard` が通る。ステップ 3-8 の記録が 7 章にある。

### PR-3 作成ポイント: decide object reads through one cat-file batch process

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8

**推奨タイトル**: `perf(0141): decide のオブジェクトの読み取りを cat-file --batch にまとめる`

**レビュー観点**: batch の答えの形の拒否と、壊れた状態の後の読み取り / batch の持ち主と閉じる時（エラーで戻る経路を含む）と、`Start` の止め方の約束 / 先に足した守りのテストが batch を通ることと、覚え置きの鍵と失敗を覚えないこと / 比べのコミットの結果と、戻したコミットの木の ID

**実装モデル要件**: high

**判定理由**: ステップ 3-4 は、信頼の境界にある判定のツールの git の読み取りを、長く生きる子プロセスとの問いと答えの状態機械に替える。これはパネルのレビューの条件（セキュリティの関門）に当たる。上位より軽いモデルでは、答えの対応のずれや閉じ忘れで、安全な側に倒れない経路を作りやすい

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1373
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: `fixprguard` の push 先（設計書 3.2.3・3.5.3、8 章の 4）

ツールのコミット（ステップ 4-3・4-4）は、作るときにミューテーションテストをし、結果をそのコミットのメッセージに書く（AC-17）。

- [x] **ステップ 4-1: 洗い直す（1.3 の決定 3）**
  - その時点の `origin/main` で、次のものを確かめる。結果は 7.8 に書く。
    -   `internal/gitstate` の一覧の読み方と、それを使うパッケージ（`internal/fixprguard`、`internal/decide` の `worktree-state` など）。
    -   `CLAUDE.md` の `internal/gitstate` の例外の文の形。
    -   設計書 3.5.3 の表の守りと、それを確かめるテスト。
  - `internal/gitstate` を使うパッケージが増えていれば、AC-10 と AC-17 で走らせるパッケージに足す。
- [x] **ステップ 4-2: 守りのテストを先に足す（テストだけのコミット、AC-20）**
  - 対象: `internal/fixprguard/*_test.go`
  - 設計書 3.5.3 の「なし（足す）」の 5 つの守りに、テストを足す。優先の順序、名前の拒否、空の値を飛ばすこと、空のサブセクション、名前の項目がないときに次へ進むことである。どれも `origin` 以外の remote を置いたリポジトリで確かめる。
    -   名前の拒否のテストは、止まることと、`ls-remote` も `push` も走らないことを確かめる。
    -   ほかのテストは、`ls-remote` と `push` が向かう先を確かめる。
  - 足したテストのそれぞれについて、その守りを一時的に取り除くと失敗することを確かめ、コミットのメッセージに書く。BASE で git が担う守り（1.4）は取り除けないので、そう書き、ステップ 4-4 で確かめる。
- [x] **ステップ 4-3: `internal/gitstate` に `ConfigKey` と `LastValue` を足す**
  - 対象: `internal/gitstate/configlist.go`・`configlist_test.go`、`CLAUDE.md`、`docs/dev/conventions/package_reference.md`
  - 設計書 3.2.3 のとおり。本物の `git config --get` と結果を比べるテストを、設計書 3.2.3 の 7 つの場合で置く。
  - 値を読まないと書く注記（`internal/gitstate/configlist.go:33-36`、`7aa3a436`）を直す。
  - 「Declare, don't infer」の `internal/gitstate` の例外の範囲に、`LastValue` が設定の名前の 3 つの部分と値を読むことを足す（AC-21）。ステップ 4-1 で確かめた文の形に足す。
  - `package_reference.md` の `internal/gitstate` の行の主な名前に足す。
- [x] **ステップ 4-4: `fixprguard` の push 先を比べた一覧から求める**
  - 対象: `internal/fixprguard/gitstate.go`・`configlist.go`
  - 設計書 3.2.3 の「変更」のとおり。公開の `CheckState` の形は変えない。`gitConfig` を消し、値を読まないと書く注記（`internal/fixprguard/configlist.go:22-25`）を直す。
  - 変えた後のコードで、ステップ 4-2 の守り（BASE で git が担っていたものを含む）を 1 つずつ取り除き、失敗するテストをコミットのメッセージに書く。
  - コミットのメッセージに、正しさの義務（`git config --get` と同じに読む規則）を書く。
- [x] **ステップ 4-5: PR-4 の計測と確かめを記録する**
  - PR を作る前の `origin/main` を取り込み、ステップ 4-1 の洗い直しをもう一度する。
  - ツールのコミット（ステップ 4-3・4-4）のそれぞれで、ステップ 3-8 と同じく、カバレッジとコマンドの並びを比べ、差分を読む。結果は 7.8 に書く。
    -   パッケージは `internal/fixprguard`・`cmd/fixprguard` である。
    -   `internal/gitstate` を変えるステップ 4-3 では、`internal/gitstate` と、それを使う `internal/decide`・`internal/devscripts` も足す。
  - ステップ 2-9 と同じ記録をすべてする。AC-12 の範囲は、ステップ 4-2 のコミットを含む、テストだけを変えたコミットが続く範囲のすべてである。
  - `measure.sh` から `-race` を外し、壊し確認をやり直して 7.5 に書く（1.3.4）。
  - PR-2・PR-3 を、それぞれのマージのコミットの親とマージのコミットで、`-race` なしで測り直し、7.1 に書く（1.3.4）。
  - このタスクの割合（PR-2〜PR-4 の `-race` なしの割合の積）を 7.1 に書く。75% に届かないときは、PR を作る前に止まって諮る（AC-06）。届かなかったので諮り、目標を 80% にした（1.3.4 の決定 2）。
  - BASE と AFTER の全体の CPU 時間を、`-race` なしで 1 回ずつ測り、7.1 に書く（設計書 8 章、H-05）。
  - AFTER で `make test` と `make lint` が通ることを確かめ、7.4 に書く（AC-22）。
  - 予備の手段の PR を足すことになったときは（「Adding PR boundaries to an approved plan」）、このステップが記録するこのタスクの割合と全体の CPU 時間、および AC-22 の確かめを、新しい最後の PR に移す。

**完了条件:** グリーンゲートと `make doc-guard` が通る。ステップ 4-5 の記録が 7 章にある。

### PR-4 作成ポイント: fixprguard push target from the compared config list

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4 / 4-5

**推奨タイトル**: `perf(0141): fixprguard の push 先を読み済みの設定の一覧から求める`

**レビュー観点**: `LastValue` と優先の順序が `git config --get` と同じに読むこと / 足した守りのテストが `origin` 以外の remote で push の向かう先と止まることを確かめること / `decide` も使う `internal/gitstate` の変更の範囲と例外の文 / このタスクの割合と、目標に届いたかどうか

**実装モデル要件**: high

**判定理由**: ステップ 4-3・4-4 は、信頼の境界にある `fixprguard` の `ls-remote` と `push` の向かう先を決める読み方を替え、`decide` も取り込む `internal/gitstate` を変える。PR-3 と同じく、パネルのレビューの条件（セキュリティの関門）に当たる。上位より軽いモデルでは、最後の値、値なしの項目、空のサブセクションの読み方を `git config --get` とずらし、push を違う remote に向けやすい

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1412
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装の順序とマイルストーン (Implementation Order and Milestones)

### 3.1 マイルストーン

1.  **PR-1:** 計測と確かめの一時スクリプトと、選定のコミットでの走らせ直し。テストのコードもツールのコードも変えない（1.3 の決定 5）。
2.  **PR-2:** テストの側の変更。減る量が最も大きく、ツールを変えない（設計書 8 章）。フィクスチャの移行の後に、危険の高い覚え置きと温めたキャッシュを置く。
3.  **PR-3:** `decide` のまとめた読み取り。守りのテスト、`Start`、batch のコミット、比べのコミットと戻すコミット、覚え置きのコミット、例外の文の順に入れる。
4.  **PR-4:** `fixprguard` の push 先。洗い直し、守りのテスト、`LastValue`、ツールのコミットの順に入れる。このタスクの割合と AC-22 を確かめる。

PR ごとに見込みを直し、設計書 2.3 の「諮る条件」に当たれば次の PR に進む前に諮る（1.3 の決定 2）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | 計測と確かめの一時スクリプトと、選定のコミットでの走らせ直し | standard+high-review | hold |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8 / 2-9 | `internal/fastimporttest`、フィクスチャ、覚え置き、温めたキャッシュ | standard+high-review | hold |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8 | `decide` のまとめた読み取りと `cmdrunner.Start` | high | hold |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 / 4-5 | `fixprguard` の push 先と `gitstate.LastValue` | high | hold |

-   **境目の理由:** 計測と確かめの道具を先に分ける（1.3 の決定 5）。その後は設計書 8 章のとおり、ツールを変えないテストの側、信頼の境界にある `decide`、`fixprguard` に分ける。`mergepr` を変えないので、PR-4 は `fixprguard` だけになる（1.3 の決定 1）。
-   **自動送信:** どの PR も、人が機械を空けてから送る（1.3 の決定 4）。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計書 7.1 のとおり、次のテストを足す（ステップ 2-1・3-3・3-4・3-6・4-3）。
    -   `internal/fastimporttest` の同じであることのテストと拒否のテスト。
    -   `cmdrunner.Start` の約束のテスト。
    -   `decide` のまとめた読み取りの形・拒否・閉じる時・義務のテスト。
    -   `LastValue` を本物の git と比べるテスト。
-   **今の作り方との比べ:** フィクスチャを移した補助ごとに、`legacy` の補助と比べるテストを置く（フェーズ 2 の決まり）。
-   **守りのテスト:** 設計書 3.5 の「なし（足す）」の守りに、ツールを変える前にテストを足す（ステップ 3-2・4-2）。変えた後にも、移った守りを取り除いて失敗することを確かめる（ステップ 3-4・4-4）。
-   **結合テスト:** 既存の `internal/devscripts`・`internal/fixprguard`・`cmd/fixprguard` のテストが、変えたツールを通しで確かめる。期待する出力は変えない。
-   **検証の強度:** 次のもので確かめる。
    -   名前の集まり（AC-10）。
    -   `make coverage-compare`（AC-12）。
    -   前提の検査を崩す確かめ（AC-13）。
    -   ツールのコミットのカバレッジ・振る舞いの差分・ミューテーション（AC-17）。
    -   `unchanged.sh`（AC-16・AC-18・AC-19）。
-   **後方互換:** ツールの契約とプロトコル番号は変えない（設計書 1.2 の決定 6）。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| 目標に届かない（見込みは約 76.3%、1.3 の決定 2・11、1.3.1） | PR ごとに実測で見込みを直し、諮る条件に当たれば次の PR の前に諮る。予備の手段は `testsplit` の `go list` をまとめることである（設計書 9 章） |
| 前のコミットの ID を使う列で流れを分けると、減る量が見込みより小さくなる | ステップ 2-9 で実測し、見込みに入れる。git の起動を残す判断はコミットのメッセージに書く |
| 流れで作った履歴が今の履歴と違い、ケースが別のものを確かめる | 補助ごとの `legacy` の比べ（フェーズ 2 の決まり）、`internal/fastimporttest` の同じであることのテスト、名前の集まり（AC-10）、前提の検査（AC-13） |
| 取り込みの後の古い作業ツリーから、取り込みを打ち消すコミットを作る | 取り込みの後に作業ツリーとインデックスを合わせる決まり（フェーズ 2）と、`legacy` の比べのインデックスと作業ツリー |
| 覚えた ref や HEAD が古いまま読まれる | 名前のついたメソッドだけが覚え、ほかの経路で捨てる。それを確かめるテスト（ステップ 2-7） |
| 温めたキャッシュのコピーが使われず、空のキャッシュで黙って通る | 前提の検査と、その壊し確認（ステップ 2-8、設計書 3.1.3） |
| `decide` の batch で問いと答えがずれ、誤った判定をする | 答えと問いの対応の確かめ、壊れた状態、閉じる時のテスト、比べのコミット（ステップ 3-4・3-5） |
| 0151・0152 の変更と衝突する | 始める時点と PR を作る前の洗い直し（ステップ 3-1・3-8・4-1・4-5）。`main` の取り込みで解く |
| 計測が、ほかの重い処理で揺れる | 人が機械を空ける。`measure.sh` のロードアベレージの確かめ（1.3 の決定 4） |
| `coverage-compare` やツールのカバレッジが実行のタイミングによって落ちる | AC-12 の走らせ直しの定め。ツールのカバレッジは止まって人に尋ねる（設計書 3.4.3） |

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 / 2-8 / 2-9）
- [x] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4 / 3-5 / 3-6 / 3-7 / 3-8）
- [x] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4 / 4-5）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

この章の「PR ごと」は、実装の PR（PR-2〜PR-4）ごとを指す。PR-1 は実装の PR に数えない（1.3 の決定 5）。

| AC | 種類 | 検証 |
|---|---|---|
| AC-01 | `manual` | 設計書 2.1 の記録を読む。条件は `/mkarch` が設計書を書く前に確かめた。本計画も、`bfa5a595` と `a32f43c0` のそれぞれで、0137 と 0140 の計画のすべての `PR がマージされた` に印があることを確かめた（`git show <commit>:<計画>` の行を数えた。0137 は 4/4、0140 は 7/7） |
| AC-02 | `test` | ステップ 1-4 の `measure.sh select` の出力（7.1）。スクリプトの記録は 7.5 |
| AC-03 | `test` | ステップ 1-4 の `measure.sh` の出力（機械と環境、コミット、3 回の値と中央値、コマンド）。スクリプトの記録は 7.5 |
| AC-03 | `manual` | PR のレビューで、設計書 2.1 が AC-03 の項目をすべて持つことを読む |
| AC-04 | `manual` | 設計書 1.2 の決定 4 の記録を読む（本計画で見込みを直した経緯を含む） |
| AC-05 | `test` | ステップ 1-4 の `measure.sh spawns` の出力（7.1）。スクリプトの記録は 7.5 |
| AC-05 | `manual` | 設計書 2.2・2.4 の比べを読む |
| AC-06 | `test` | PR ごとの `measure.sh` の F-002 の計測と、このタスクの割合（7.1）。スクリプトの記録は 7.5 |
| AC-07 | `test` | 同上の出力の全体（7.1） |
| AC-07 | `manual` | PR のレビューで、7.1 が AC-07 の項目（除いた関数とその PR を含む）をすべて持つことを読む |
| AC-08 | `test` | PR ごとの `measure.sh spawns` の BASE と AFTER の出力（7.1） |
| AC-09 | `manual` | PR ごとに、CI のジョブ（対象のテストを走らせるジョブ。今は `Test (dev)`）の実時間を 7.1 に書く。参考の記録で、合否には使わない |
| AC-10 | `test` | PR ごとの `_checks/names.sh` の比べ（7.2）。スクリプトの記録は 7.6 |
| AC-11 | `test` | 削除は予定しない。実装の際に削ったときだけ、削除のコミットごとの `make coverage-compare BASE=<親>` とミューテーション（7.3・コミットのメッセージ） |
| AC-12 | `test` | PR ごとの、テストだけを変えたコミットが続く範囲の `make coverage-compare BASE=<最初のコミットの親>`（7.3）。範囲は、`_checks/` の Go のファイルを変えたコミットで分ける |
| AC-13 | `test` | 準備を変えたステップごとの、前提の検査を崩す確かめ（各コミットのメッセージ、一覧は 7.4）。温めたキャッシュの前提の検査の壊し確認（ステップ 2-8） |
| AC-14 | `test` | `_checks/names.sh` の比べで、`TestDecideLauncherBash32` の `path-bash` と `bin-bash-3` の名前の集まりが BASE と同じであること（7.2） |
| AC-14 | `manual` | PR のレビューで、`bin-bash-3` のサブテストが空のキャッシュのまま、その bash で走ることを読む（ステップ 2-8） |
| AC-15 | `test` | `_checks/names.sh` の比べで、1.4 の設定のシナリオの名前の集まりが BASE と同じであること（7.2） |
| AC-15 | `manual` | PR のレビューで、1.4 の設定のシナリオが、設定を入れたリポジトリでツールを走らせる作りを残すことを読む（7.4） |
| AC-16 | `diff` | PR ごとの `_checks/unchanged.sh` の Makefile と `.github/workflows/` の確かめ。出力と 2 つのコミットの ID は 7.4。スクリプトの記録は 7.11 |
| AC-16 | `manual` | PR ごとの差分を読み、既定から外す条件、`t.Parallel()` の呼び出し、待ちを足していないことを 7.4 に書く。共有の準備を待つことの判断（ステップ 2-8）も 7.4 に書く |
| AC-17 | `test` | ツールのコミットごとの `_checks/toolcover.go` と `_checks/cmdtrace.sh` の比べ（7.7・7.8）。スクリプトの記録は 7.9・7.10 |
| AC-17 | `test` | 義務のテスト: ステップ 3-4 の同じ答えのテストと閉じる時のテスト、ステップ 3-6 の覚えた答えのテスト、ステップ 4-3 の `git config --get` と比べるテスト。ミューテーションは各コミットのメッセージ |
| AC-17 | `test` | `decide` の比べのコミット（ステップ 3-5、7.7） |
| AC-17 | `manual` | 書き込みとネットワークの経路の差分を読んだ結果（7.7・7.8） |
| AC-18 | `diff` | 契約を変えないので当たらない（設計書 1.2 の決定 6）。PR ごとの `_checks/unchanged.sh` で、`const Protocol` の行が変わっていないことを確かめる（7.4） |
| AC-19 | `diff` | PR ごとの `_checks/unchanged.sh` が、`decide` の契約を確かめるテストのファイルの差分の塊を出すこと（出力と 2 つのコミットの ID は 7.4） |
| AC-19 | `manual` | PR のレビューで、`unchanged.sh` が出した塊を読み、期待する出力と終了コードの差分が、AC-19 の例外に当たるものを除いて空で、変更がテストの準備と名前の対応を記録した移動に限られることを確かめる。読んだ結果は 7.4 に書く |
| AC-20 | `test` | ステップ 3-2・4-2 で足した守りのテストと、7.7・7.8 に挙げた既存の守りのテスト。ツールを変える前と後の両方で、取り除くと失敗すること（各コミットのメッセージ） |
| AC-21 | `test` | `decide`: 受け付ける形にない batch の答えを与えるテスト（ステップ 3-4）。`fixprguard`: 一覧の形の検査は既存の `TestParseConfigListRejects`（`internal/gitstate`）と `TestConfigListUnreadable`（`internal/fixprguard`）が確かめる。push 先がその一覧だけから求まることは、ステップ 4-4 の差分を読んで 7.8 に書く |
| AC-21 | `manual` | PR のレビューで、`CLAUDE.md` の例外の文の差分（ステップ 3-7・4-3）を読む |
| AC-22 | `test` | PR-4 の AFTER の `make test` と `make lint`（7.4） |

### 7.1. 計測の記録（AC-02・AC-03・AC-05〜AC-09）

#### 選定コミットでの再計測（PR-1、設計書 3.4.1・1.3 の決定 8）

-   **計測前の人の確認:** 2026-12-06 に人が機械を空けたことを確認し、フェーズ 1 レビュー修正後の `measure.sh`（コミット `9351ea357c5de5cf105c98081f3c7ce54e06876f`）での再計測・記録置き換えの承認を得た。
-   **選定のコミット:** `bfa5a59593e948334b6ae08fcb5ce5f555a9056f`
-   **コピーした `_checks/` を持つブランチのコミット:** `6362bd35107a0890a4045d799548fd5da578583d`（`measure.sh` 最終変更 `9351ea357c5de5cf105c98081f3c7ce54e06876f`）
-   **実行に使った一時コミット（detached HEAD、push せず破棄）:** `44b62a2a80014f8b2fca15dc2ad88987fbfc056d`
-   **全ファイル・準備の集計:** 296 ファイル単独中央値の合計 616.68 コア秒（全体中央値との差 181.88 コア秒）、76 パッケージの準備中央値の合計 0.22 コア秒。`files` 各回前のロードアベレージは 1.25〜4.00（全回 4.0 以下）。
-   **`measure.sh overall`（3 巡）の出力:**

```text
== environment ==
commit: 44b62a2a80014f8b2fca15dc2ad88987fbfc056d
helper-commit: 44b62a2a80014f8b2fca15dc2ad88987fbfc056d
os: Darwin 25.6.0 arm64 26.6.2
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.50.1 (Apple Git-155)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 16.80 10.95 12.60 }
load before round 1: 3.95
overall	1	318.01	482.21
load before round 2: 3.96
overall	2	321.01	469.13
load before round 3: 3.94
overall	3	325.90	472.66
```

-   **`measure.sh select` の出力（exit 2: 10 ファイル超のため確認停止、設計書 1.2 の決定 3 のとおり 13 ファイルを採用）:**

```text
overall: 800.22 790.14 798.56 median 798.56 half 399.28
selected	internal/devscripts/review_records_test.go	131.91	131.91	 134.79 122.01 131.91
selected	internal/devscripts/decide_launcher_test.go	84.33	216.24	 84.33 82.32 85.06
selected	internal/mergepr/mergemain_test.go	51.00	267.24	 51.00 50.07 52.91
selected	internal/fixprguard/worktree_flow_test.go	42.89	310.13	 42.59 42.89 46.20
selected	internal/coveragecompare/run_test.go	32.36	342.49	 32.83 32.34 32.36
selected	internal/fixprguard/review_test.go	22.37	364.86	 22.37 22.79 22.30
selected	internal/testsplit/boundary_test.go	17.82	382.68	 17.82 18.63 17.76
selected	internal/fixprroute/fixprroute_test.go	17.70	400.38	 17.76 17.70 17.42
selected	internal/fixprguard/gitstate_test.go	17.12	417.50	 17.26 17.12 16.80
selected	cmd/fixprguard/main_test.go	15.81	433.31	 17.44 15.81 15.47
selected	internal/devscripts/high_review_decision_test.go	14.96	448.27	 15.28 14.86 14.96
selected	internal/devguard/deadcode_test.go	14.67	462.94	 14.78 14.67 14.59
selected	internal/devscripts/cross_check_state_docs_test.go	14.10	477.04	 14.34 13.83 14.10
next	internal/fixprguard/ignored_test.go	11.59	488.63	 11.59 11.55 11.82
selected files: 13
measure: STOP: more than 10 files selected
```

-   **`measure.sh spawns`（13 ファイル）の要約（詳細表は設計書 2.2 に反映済み）:**

```text
internal/devscripts/review_records_test.go        leaves=246 wrap=8148 from_test=8142 trace=8166 (test=1061 tool=5377 shared=1728) load=1.32
internal/devscripts/decide_launcher_test.go       leaves=23  wrap=1119 from_test=244  trace=212  (test=212  tool=0    shared=0)    load=3.86
internal/mergepr/mergemain_test.go                leaves=95  wrap=3537 from_test=3537 trace=3566 (test=523  tool=2915 shared=128)  load=3.85
internal/fixprguard/worktree_flow_test.go         leaves=54  wrap=3997 from_test=3975 trace=4007 (test=171  tool=3836 shared=0)    load=3.90
internal/coveragecompare/run_test.go              leaves=41  wrap=1728 from_test=1653 trace=1792 (test=685  tool=1107 shared=0)    load=3.90
internal/fixprguard/review_test.go                leaves=29  wrap=1303 from_test=1303 trace=1291 (test=651  tool=640  shared=0)    load=3.72
internal/testsplit/boundary_test.go               leaves=5   wrap=304  from_test=106  trace=106  (test=8    tool=98   shared=0)    load=3.98
internal/fixprroute/fixprroute_test.go            leaves=69  wrap=1012 from_test=1012 trace=1013 (test=774  tool=239  shared=0)    load=3.89
internal/fixprguard/gitstate_test.go              leaves=93  wrap=1244 from_test=1244 trace=1238 (test=110  tool=1128 shared=0)    load=3.96
cmd/fixprguard/main_test.go                       leaves=220 wrap=1563 from_test=1561 trace=1557 (test=166  tool=1391 shared=0)    load=3.97
internal/devscripts/high_review_decision_test.go  leaves=44  wrap=1121 from_test=1121 trace=1124 (test=233  tool=706  shared=185)  load=3.59
internal/devguard/deadcode_test.go                leaves=23  wrap=149  from_test=24   trace=24   (test=24   tool=0    shared=0)    load=3.98
internal/devscripts/cross_check_state_docs_test.go leaves=2  wrap=2981 from_test=64   trace=64   (test=64   tool=0    shared=0)    load=3.87
```

-   **`measure.sh funcs`（13 ファイル、全 164 最上位テスト関数）:** 全 164 関数がロードアベレージ 4.0 以下（最大 3.97）で合格して計測完了した。上位の関数は `TestReviewRecordsCrossCheck`（68.36 コア秒）、`TestReviewRecordsCoverage`（32.64 コア秒）、`TestDecideLauncherEnvAndCacheIsolation`（23.12 コア秒）、`TestBoundaryJobDependencies`（16.08 コア秒）、`TestMakeDeadcodeScope`（15.81 コア秒）、`TestHighReviewDecision`（15.26 コア秒）、`TestReviewRecordsReviewRange`（14.96 コア秒）、`TestDecideLauncherBash32`（14.30 コア秒）。

#### PR-2（フェーズ 2: テストの側）の計測（F-002・AC-06〜AC-08）

-   **計測前の人の確認:** 2026-12-07 に人が機械を空けたことを確認してから `measure.sh f002`（3 巡）と `measure.sh spawns-pair` を連続実行した。
-   **BASE コミット:** `8f0cdaf6f66dba995037d58c42c0e9469cdf40c2`（`origin/main` との merge-base）
-   **AFTER コミット:** `715011d25bed2451d2f2ebc6975685003024fab4`（PR-2 のテスト変更をすべて含むコミット）
-   **計測環境:** Darwin 25.6.0 arm64 26.6.2 / Apple M3 Pro (`cores=12`) / `go version go1.27.1 darwin/arm64` / `path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.50.1 (Apple Git-155)` / `path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release` / `bin-bash: /bin/bash 3.2.57(1)-release` / `GOMAXPROCS: unset`（全回ロードアベレージ 4.00 以下で計測）
-   **選定コミット以降の差分による対象関数の調整（F-002）:**
    -   削除された対象ファイル（本タスク外）: `internal/devscripts/cross_check_state_docs_test.go`（2 関数: `TestCrossCheckStateCheckBlock`・`TestCrossCheckStateCheckInfoInLinkedWorktree`、PR #1341 コミット `3613e4ab` で削除）。
    -   除外した追加関数（本タスク外、計 3 関数）:
        -   `internal/mergepr/mergemain_test.go`: `TestMergemainMergeIgnoresRerere`（PR #1331 コミット `25af738c`）
        -   `internal/devscripts/review_records_test.go`: `TestReviewRecordsCliAttempts`・`TestReviewRecordsCrossCheckFixes`（PR #1339 コミット `0583b779`）
    -   計測対象: 残る 12 ファイル・162 最上位テスト関数（BASE・AFTER 共通の一覧、全関数が全巡 `pass` で終了）。
-   **計測コマンド:**
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh f002 /Users/issei/.gemini/antigravity-cli/brain/e1fa4859-f972-4044-8d2a-cff8ffc48ef6/scratch/pr2-f002 isseis/0141-test-spawn-reduction-05 8f0cdaf6f66dba995037d58c42c0e9469cdf40c2 715011d25bed2451d2f2ebc6975685003024fab4 3 /Users/issei/.gemini/antigravity-cli/brain/e1fa4859-f972-4044-8d2a-cff8ffc48ef6/scratch/f002_funcs.tsv /Users/issei/.gemini/antigravity-cli/brain/e1fa4859-f972-4044-8d2a-cff8ffc48ef6/scratch/f002_funcs.tsv`
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh spawns-pair /Users/issei/.gemini/antigravity-cli/brain/e1fa4859-f972-4044-8d2a-cff8ffc48ef6/scratch/pr2-spawns isseis/0141-test-spawn-reduction-05 8f0cdaf6f66dba995037d58c42c0e9469cdf40c2 715011d25bed2451d2f2ebc6975685003024fab4 /Users/issei/.gemini/antigravity-cli/brain/e1fa4859-f972-4044-8d2a-cff8ffc48ef6/scratch/f002_funcs.tsv /Users/issei/.gemini/antigravity-cli/brain/e1fa4859-f972-4044-8d2a-cff8ffc48ef6/scratch/f002_funcs.tsv`
-   **`measure.sh f002` の出力（環境・各回の実測とロードアベレージ・中央値・要約）:**

```text
== environment ==
commit: 715011d25bed2451d2f2ebc6975685003024fab4
helper-commit: 715011d25bed2451d2f2ebc6975685003024fab4
os: Darwin 25.6.0 arm64 26.6.2
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.50.1 (Apple Git-155)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 4.74 3.28 2.44 }
branch: isseis/0141-test-spawn-reduction-05
base: 8f0cdaf6f66dba995037d58c42c0e9469cdf40c2
after: 715011d25bed2451d2f2ebc6975685003024fab4
rounds: 3
base	cmd/fixprguard/main_test.go	1	5.11	10.89	3.98
base	internal/coveragecompare/run_test.go	1	8.99	23.18	3.59
base	internal/devguard/deadcode_test.go	1	11.43	3.24	3.87
base	internal/devscripts/decide_launcher_test.go	1	65.66	22.03	3.64
base	internal/devscripts/high_review_decision_test.go	1	3.90	11.25	3.97
base	internal/devscripts/review_records_test.go	1	43.70	181.27	3.80
base	internal/fixprguard/gitstate_test.go	1	4.26	12.84	3.81
base	internal/fixprguard/review_test.go	1	5.83	17.83	3.81
base	internal/fixprguard/worktree_flow_test.go	1	12.66	33.85	3.72
base	internal/fixprroute/fixprroute_test.go	1	3.58	14.60	3.99
base	internal/mergepr/mergemain_test.go	1	12.70	39.39	3.78
base	internal/testsplit/boundary_test.go	1	7.90	10.12	3.70
after	cmd/fixprguard/main_test.go	1	5.00	10.86	3.18
after	internal/coveragecompare/run_test.go	1	7.71	19.53	3.09
after	internal/devguard/deadcode_test.go	1	11.61	3.36	3.64
after	internal/devscripts/decide_launcher_test.go	1	46.33	18.31	3.87
after	internal/devscripts/high_review_decision_test.go	1	3.44	10.58	3.81
after	internal/devscripts/review_records_test.go	1	39.23	151.44	3.80
after	internal/fixprguard/gitstate_test.go	1	4.25	11.90	3.70
after	internal/fixprguard/review_test.go	1	5.06	15.78	3.70
after	internal/fixprguard/worktree_flow_test.go	1	12.58	32.89	3.95
after	internal/fixprroute/fixprroute_test.go	1	1.98	10.58	3.88
after	internal/mergepr/mergemain_test.go	1	12.72	37.67	3.88
after	internal/testsplit/boundary_test.go	1	7.99	10.16	3.98
base	cmd/fixprguard/main_test.go	2	5.00	10.76	3.81
base	internal/coveragecompare/run_test.go	2	8.85	23.30	3.45
base	internal/devguard/deadcode_test.go	2	11.33	3.22	3.26
base	internal/devscripts/decide_launcher_test.go	2	65.28	21.29	3.00
base	internal/devscripts/high_review_decision_test.go	2	3.85	11.19	3.87
base	internal/devscripts/review_records_test.go	2	43.55	168.02	3.87
base	internal/fixprguard/gitstate_test.go	2	4.21	12.70	3.77
base	internal/fixprguard/review_test.go	2	5.60	16.15	3.47
base	internal/fixprguard/worktree_flow_test.go	2	12.47	32.91	3.47
base	internal/fixprroute/fixprroute_test.go	2	3.51	13.64	3.72
base	internal/mergepr/mergemain_test.go	2	12.67	39.46	3.86
base	internal/testsplit/boundary_test.go	2	7.94	10.12	3.91
after	cmd/fixprguard/main_test.go	2	4.95	10.51	3.54
after	internal/coveragecompare/run_test.go	2	7.65	20.89	3.57
after	internal/devguard/deadcode_test.go	2	11.66	3.32	3.74
after	internal/devscripts/decide_launcher_test.go	2	45.63	17.86	3.70
after	internal/devscripts/high_review_decision_test.go	2	3.37	10.09	3.92
after	internal/devscripts/review_records_test.go	2	38.73	146.75	3.86
after	internal/fixprguard/gitstate_test.go	2	4.18	12.17	3.95
after	internal/fixprguard/review_test.go	2	5.09	15.53	3.88
after	internal/fixprguard/worktree_flow_test.go	2	12.55	30.71	3.95
after	internal/fixprroute/fixprroute_test.go	2	1.94	12.48	3.93
after	internal/mergepr/mergemain_test.go	2	12.46	38.28	3.93
after	internal/testsplit/boundary_test.go	2	7.98	10.25	3.85
base	cmd/fixprguard/main_test.go	3	5.00	10.81	3.63
base	internal/coveragecompare/run_test.go	3	8.88	22.76	3.50
base	internal/devguard/deadcode_test.go	3	11.19	3.36	3.87
base	internal/devscripts/decide_launcher_test.go	3	64.86	21.09	3.72
base	internal/devscripts/high_review_decision_test.go	3	3.84	11.19	3.86
base	internal/devscripts/review_records_test.go	3	42.50	162.12	3.86
base	internal/fixprguard/gitstate_test.go	3	4.20	11.77	3.97
base	internal/fixprguard/review_test.go	3	5.74	17.96	3.81
base	internal/fixprguard/worktree_flow_test.go	3	12.53	30.56	3.87
base	internal/fixprroute/fixprroute_test.go	3	3.51	13.70	3.87
base	internal/mergepr/mergemain_test.go	3	12.73	40.58	3.64
base	internal/testsplit/boundary_test.go	3	7.96	10.18	3.99
after	cmd/fixprguard/main_test.go	3	4.95	10.43	3.68
after	internal/coveragecompare/run_test.go	3	7.63	20.19	3.75
after	internal/devguard/deadcode_test.go	3	11.26	3.32	3.85
after	internal/devscripts/decide_launcher_test.go	3	45.81	17.85	3.70
after	internal/devscripts/high_review_decision_test.go	3	3.42	9.89	4.00
after	internal/devscripts/review_records_test.go	3	38.81	145.49	4.00
after	internal/fixprguard/gitstate_test.go	3	4.19	12.28	3.90
after	internal/fixprguard/review_test.go	3	5.01	15.97	3.82
after	internal/fixprguard/worktree_flow_test.go	3	12.55	30.94	3.59
after	internal/fixprroute/fixprroute_test.go	3	1.95	11.03	3.84
after	internal/mergepr/mergemain_test.go	3	12.77	42.64	3.84
after	internal/testsplit/boundary_test.go	3	8.00	10.26	3.96
median	cmd/fixprguard/main_test.go	base=15.81 ( 16.00 15.76 15.81)	after=15.46 ( 15.86 15.46 15.38)
median	internal/coveragecompare/run_test.go	base=32.15 ( 32.17 32.15 31.64)	after=27.82 ( 27.24 28.54 27.82)
median	internal/devguard/deadcode_test.go	base=14.55 ( 14.67 14.55 14.55)	after=14.97 ( 14.97 14.98 14.58)
median	internal/devscripts/decide_launcher_test.go	base=86.57 ( 87.69 86.57 85.95)	after=63.66 ( 64.64 63.49 63.66)
median	internal/devscripts/high_review_decision_test.go	base=15.04 ( 15.15 15.04 15.03)	after=13.46 ( 14.02 13.46 13.31)
median	internal/devscripts/review_records_test.go	base=211.57 ( 224.97 211.57 204.62)	after=185.48 ( 190.67 185.48 184.30)
median	internal/fixprguard/gitstate_test.go	base=16.91 ( 17.10 16.91 15.97)	after=16.35 ( 16.15 16.35 16.47)
median	internal/fixprguard/review_test.go	base=23.66 ( 23.66 21.75 23.70)	after=20.84 ( 20.84 20.62 20.98)
median	internal/fixprguard/worktree_flow_test.go	base=45.38 ( 46.51 45.38 43.09)	after=43.49 ( 45.47 43.26 43.49)
median	internal/fixprroute/fixprroute_test.go	base=17.21 ( 18.18 17.15 17.21)	after=12.98 ( 12.56 14.42 12.98)
median	internal/mergepr/mergemain_test.go	base=52.13 ( 52.09 52.13 53.31)	after=50.74 ( 50.39 50.74 55.41)
median	internal/testsplit/boundary_test.go	base=18.06 ( 18.02 18.06 18.14)	after=18.23 ( 18.15 18.23 18.26)
summary	base_sum=549.04	after_sum=483.48	ratio=0.8806 (88.06%)
```
-   **F-002 CPU 時間（6 回すべて・中央値・PR-2 の割合）:**

| ファイル | BASE 3 回 (user+sys) | BASE 中央値 | AFTER 3 回 (user+sys) | AFTER 中央値 | 差分 (コア秒) |
|---|---:|---:|---:|---:|---:|
| `cmd/fixprguard/main_test.go` | 16.00 / 15.76 / 15.81 | 15.81 | 15.86 / 15.46 / 15.38 | 15.46 | -0.35 |
| `internal/coveragecompare/run_test.go` | 32.17 / 32.15 / 31.64 | 32.15 | 27.24 / 28.54 / 27.82 | 27.82 | -4.33 |
| `internal/devguard/deadcode_test.go` | 14.67 / 14.55 / 14.55 | 14.55 | 14.97 / 14.98 / 14.58 | 14.97 | +0.42 |
| `internal/devscripts/decide_launcher_test.go` | 87.69 / 86.57 / 85.95 | 86.57 | 64.64 / 63.49 / 63.66 | 63.66 | -22.91 |
| `internal/devscripts/high_review_decision_test.go` | 15.15 / 15.04 / 15.03 | 15.04 | 14.02 / 13.46 / 13.31 | 13.46 | -1.58 |
| `internal/devscripts/review_records_test.go` | 224.97 / 211.57 / 204.62 | 211.57 | 190.67 / 185.48 / 184.30 | 185.48 | -26.09 |
| `internal/fixprguard/gitstate_test.go` | 17.10 / 16.91 / 15.97 | 16.91 | 16.15 / 16.35 / 16.47 | 16.35 | -0.56 |
| `internal/fixprguard/review_test.go` | 23.66 / 21.75 / 23.70 | 23.66 | 20.84 / 20.62 / 20.98 | 20.84 | -2.82 |
| `internal/fixprguard/worktree_flow_test.go` | 46.51 / 45.38 / 43.09 | 45.38 | 45.47 / 43.26 / 43.49 | 43.49 | -1.89 |
| `internal/fixprroute/fixprroute_test.go` | 18.18 / 17.15 / 17.21 | 17.21 | 12.56 / 14.42 / 12.98 | 12.98 | -4.23 |
| `internal/mergepr/mergemain_test.go` | 52.09 / 52.13 / 53.31 | 52.13 | 50.39 / 50.74 / 55.41 | 50.74 | -1.39 |
| `internal/testsplit/boundary_test.go` | 18.02 / 18.06 / 18.14 | 18.06 | 18.15 / 18.23 / 18.26 | 18.23 | +0.17 |
| **合計** | | **549.04** | | **483.48** | **-65.56** |

-   **PR-2 の割合 / 累計のタスク割合:** `483.48 / 549.04 = 0.8806`（**88.06%**）。
-   **見込みの直し（設計書 2.3「確かめる時点」）と人への相談結果（AC-06）:**
    -   実測の起動 1 回あたり CPU: `review_records_test.go` 13.71 ms（-26.09 / -1,903）、`high_review_decision_test.go` 7.15 ms（-1.58 / -221）、`fixprguard/review_test.go` 10.60 ms（-2.82 / -266）、`coveragecompare/run_test.go` 11.86 ms（-4.33 / -365）、`fixprroute_test.go` 7.43 ms（-4.23 / -569）。
    -   PR-3（`decide` `cat-file --batch`）見込み直し: `review_records_test.go` の正味削減約 2,700〜3,100 回 × 13.71 ms（約 37〜42 コア秒）から batch 費用を引いた小計約 35〜40 コア秒に、`high_review_decision_test.go` の約 320 回 × 7.15 ms（約 2 コア秒）を足して、計 **約 37〜42 コア秒**（中央値想定約 40 コア秒、PR-3 割合約 91.7%）。
    -   PR-4（`fixprguard` push 先）見込み直し: 4 ファイルの `git config --get` 削減約 1,300 回 × 上限 10.60 ms ≒ **約 12〜14 コア秒**（中央値想定約 13 コア秒、PR-4 割合約 97.1%）。
    -   タスク全体の見込み積: `483.48 - 40 - 13 = 430.48` / `549.04` = **約 78.4%**（範囲 77.9%〜79.1%）。#1339 による `TestReviewRecordsCrossCheck` 拡大（分母 477.04 → 549.04）およびテスト側 5 ファイルの 1 起動単価の下振れにより目標 75% を超過し、設計書 2.3 の諮る条件に該当した。
    -   **人の判断（2026-12-07）:** PR-2 をこのまま進め、予備の手段（`testsplit` の `go list` 統合、約 -10 コア秒）の採否や目標値の見直しは PR-3 実測後に判断する。
-   **AC-08 起動の内訳（BASE `8f0cdaf6` vs AFTER `715011d2`）:**

| ファイル | 側 | 末端数 | 総起動 (wrapper) | 1 ケースあたり | コマンド別内訳 | 起動元 (trace: test / tool) | 共有準備 (trace: shared) |
|---|---|---:|---:|---:|---|---|---:|
| `cmd/fixprguard/main_test.go` | BASE | 220 | 1,563 | 7.1 | git:1561, env:2 | test:166 / tool:1385 | 0 |
| `cmd/fixprguard/main_test.go` | AFTER | 220 | 1,551 | 7.0 | git:1549, env:2 | test:154 / tool:1389 | 0 |
| `internal/coveragecompare/run_test.go` | BASE | 41 | 1,728 | 42.1 | git:1728 | test:683 / tool:1105 | 0 |
| `internal/coveragecompare/run_test.go` | AFTER | 41 | 1,363 | 33.2 | git:1363 | test:314 / tool:1107 | 5 |
| `internal/devguard/deadcode_test.go` | BASE | 23 | 149 | 6.5 | cat:42, go:31, mktemp:31, make:19, rm:16, deadcode:10 | test:24 / tool:0 | 0 |
| `internal/devguard/deadcode_test.go` | AFTER | 23 | 149 | 6.5 | cat:42, go:31, mktemp:31, make:19, rm:16, deadcode:10 | test:24 / tool:0 | 0 |
| `internal/devscripts/decide_launcher_test.go` | BASE | 23 | 1,548 | 67.3 | git:565, env:425, mkdir:283, rm:77, ls:53, bash:36, id:26, mktemp:26, touch:25, go:23, cat:4, find:3, chmod:1, sleep:1 | test:213 / tool:0 | 0 |
| `internal/devscripts/decide_launcher_test.go` | AFTER | 23 | 1,580 | 68.7 | git:580, env:435, mkdir:281, rm:80, ls:55, bash:37, id:27, mktemp:27, touch:26, go:24, cat:4, find:3, chmod:1 | test:214 / tool:0 | 9 |
| `internal/devscripts/high_review_decision_test.go` | BASE | 44 | 1,121 | 25.5 | git:1121 | test:234 / tool:707 | 184 |
| `internal/devscripts/high_review_decision_test.go` | AFTER | 44 | 900 | 20.5 | git:900 | test:80 / tool:709 | 115 |
| `internal/devscripts/review_records_test.go` | BASE | 338 | 12,363 | 36.6 | git:12357, tr:4, true:2 | test:1352 / tool:8515 | 2,533 |
| `internal/devscripts/review_records_test.go` | AFTER | 338 | 10,460 | 30.9 | git:10454, tr:4, true:2 | test:752 / tool:8510 | 1,222 |
| `internal/fixprguard/gitstate_test.go` | BASE | 93 | 1,244 | 13.4 | git:1244 | test:111 / tool:1132 | 0 |
| `internal/fixprguard/gitstate_test.go` | AFTER | 93 | 1,244 | 13.4 | git:1244 | test:111 / tool:1124 | 0 |
| `internal/fixprguard/review_test.go` | BASE | 29 | 1,303 | 44.9 | git:1303 | test:651 / tool:643 | 0 |
| `internal/fixprguard/review_test.go` | AFTER | 29 | 1,037 | 35.8 | git:1037 | test:385 / tool:640 | 0 |
| `internal/fixprguard/worktree_flow_test.go` | BASE | 54 | 3,997 | 74.0 | git:3975, sed:22 | test:171 / tool:3815 | 0 |
| `internal/fixprguard/worktree_flow_test.go` | AFTER | 54 | 3,994 | 74.0 | git:3972, sed:22 | test:167 / tool:3834 | 0 |
| `internal/fixprroute/fixprroute_test.go` | BASE | 69 | 1,012 | 14.7 | git:1012 | test:774 / tool:239 | 0 |
| `internal/fixprroute/fixprroute_test.go` | AFTER | 69 | 443 | 6.4 | git:443 | test:201 / tool:240 | 3 |
| `internal/mergepr/mergemain_test.go` | BASE | 95 | 3,711 | 39.1 | git:3711 | test:519 / tool:3084 | 136 |
| `internal/mergepr/mergemain_test.go` | AFTER | 95 | 3,711 | 39.1 | git:3711 | test:522 / tool:3088 | 136 |
| `internal/testsplit/boundary_test.go` | BASE | 5 | 304 | 60.8 | git:200, go:104 | test:8 / tool:98 | 0 |
| `internal/testsplit/boundary_test.go` | AFTER | 5 | 304 | 60.8 | git:200, go:104 | test:8 / tool:98 | 0 |

-   **AC-09 CI の記録（PR-2）:**
    -   **AFTER:** PR #1352 の実行 https://github.com/isseis/yt2column/actions/runs/47776950304（コミット `b05c5fb5`。この PR の実行のうち、`Test (dev)` が実際に走った最も新しいもの）のジョブ https://github.com/isseis/yt2column/actions/runs/47776950304/job/146486651904 は、2026-12-07T08:04:22Z〜08:07:22Z の 3 分 0 秒（180 秒）。最終の head `8438cb6b` の実行 https://github.com/isseis/yt2column/actions/runs/47779972926 は文書だけのコミットなので `Test (dev)` は skipped であり、記録に使わない。
    -   **BASE:** `8f0cdaf6` までに `main` に入った PR のうち、`Test (dev)` が走った最も新しいものは PR #1347 である。BASE の PR #1348 は文書だけの変更で `Test (dev)` が skipped、#1347 の最新の head `64fb7a7e` の実行も文書だけのコミットで skipped だったため、#1347 の `Test (dev)` が走った最新の実行 https://github.com/isseis/yt2column/actions/runs/47617682759（コミット `8e2362c4`）を採る。そのジョブ https://github.com/isseis/yt2column/actions/runs/47617682759/job/145981565929 は、2026-12-06T06:24:08Z〜06:26:27Z の 2 分 19 秒（139 秒）。

#### PR-3（フェーズ 3: `decide` のまとめた読み取り）の計測（F-002・AC-06〜AC-08）

-   **置き換え:** この計測の割合と見込みは、下の「PR-3 の計測し直し」で置き換えた。AFTER の後のテストとツールの変更を含めるためである。
-   **計測前の人の確認:** 2026-12-09 に人が機械を空けたことを確認してから、`measure.sh f002`（3 巡）と `measure.sh spawns-pair` を続けて走らせた。
-   **BASE コミット:** `50e4e46e99de3e6294727ba1bc359d8df48d8de3`（`origin/main` との merge-base）
-   **AFTER コミット:** `65a3dfd1eaad3763c823d086c8d9492f7b90e40e`（この計測の時点で、PR-3 のツールの変更をすべて含み、`origin/main` `50e4e46e` を取り込んでいたコミット。その後の変更を含めた計測は、下の「PR-3 の計測し直し」）
-   **計測環境:** Darwin 25.6.0 arm64 26.6.2 / Apple M3 Pro (`cores=12`) / `go version go1.27.1 darwin/arm64` / `path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.50.1 (Apple Git-155)` / `path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release` / `bin-bash: /bin/bash 3.2.57(1)-release` / `GOMAXPROCS: unset`（どの回もロードアベレージ 4.00 以下で計測）
-   **PR-2 以降の差分による対象関数の調整（F-002）:**
    -   PR-2 の一覧（12 ファイル・162 関数）から、0151（PR #1350、コミット `3f36e81b`）が消した 9 関数を除いた。
        -   `cmd/fixprguard/main_test.go`: `TestCheckCommand`・`TestPushReviewCommand`・`TestReviewCommandsRefuse`
        -   `internal/fixprguard/review_test.go`: `TestCheckReviewStateInput`・`TestCheckReviewStateLine`・`TestCheckReviewStateOrder`・`TestGitStateErrorText`・`TestPushReviewed`・`TestPushReviewedStops`（このファイルの対象の関数はなくなった）
    -   除いた追加の関数（本タスクの外）: PR-2 で除いた 3 関数に加え、`internal/fixprguard/worktree_flow_test.go` の `TestFinishBuildCheckFenceFailure`（PR #1366、コミット `dea292c4`）。
    -   計測の対象: 残る 11 ファイル・153 の最上位のテスト関数（BASE と AFTER で同じ一覧。BASE と AFTER の 11 ファイルの最上位のテスト関数は同じで、どの関数もどの巡でも `pass` で終わった）。
-   **計測コマンド:**
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh f002 /private/tmp/claude-501/s/693199211212/scratchpad/pr3-f002 isseis/0141-test-spawn-reduction-06 50e4e46e99de3e6294727ba1bc359d8df48d8de3 65a3dfd1eaad3763c823d086c8d9492f7b90e40e 3 /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv`
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh spawns-pair /private/tmp/claude-501/s/693199211212/scratchpad/pr3-spawns isseis/0141-test-spawn-reduction-06 50e4e46e99de3e6294727ba1bc359d8df48d8de3 65a3dfd1eaad3763c823d086c8d9492f7b90e40e /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv`
-   **`measure.sh f002` の出力（環境・各回の実測とロードアベレージ・中央値・要約）:**

```text
== environment ==
commit: 65a3dfd1eaad3763c823d086c8d9492f7b90e40e
helper-commit: 65a3dfd1eaad3763c823d086c8d9492f7b90e40e
os: Darwin 25.6.0 arm64 26.6.2
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.50.1 (Apple Git-155)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 2.96 3.24 2.67 }
branch: isseis/0141-test-spawn-reduction-06
base: 50e4e46e99de3e6294727ba1bc359d8df48d8de3
after: 65a3dfd1eaad3763c823d086c8d9492f7b90e40e
rounds: 3
base	cmd/fixprguard/main_test.go	1	6.40	13.90	4.00
base	internal/coveragecompare/run_test.go	1	7.80	20.18	3.76
base	internal/devguard/deadcode_test.go	1	11.87	3.41	3.62
base	internal/devscripts/decide_launcher_test.go	1	46.61	18.64	3.57
base	internal/devscripts/high_review_decision_test.go	1	3.47	10.25	3.86
base	internal/devscripts/review_records_test.go	1	40.25	156.60	3.55
base	internal/fixprguard/gitstate_test.go	1	4.21	12.31	3.98
base	internal/fixprguard/worktree_flow_test.go	1	12.92	31.34	3.98
base	internal/fixprroute/fixprroute_test.go	1	1.98	11.95	3.86
base	internal/mergepr/mergemain_test.go	1	12.75	37.48	3.63
base	internal/testsplit/boundary_test.go	1	8.14	10.33	3.98
after	cmd/fixprguard/main_test.go	1	6.36	13.93	3.08
after	internal/coveragecompare/run_test.go	1	7.69	20.85	3.62
after	internal/devguard/deadcode_test.go	1	11.45	3.12	3.97
after	internal/devscripts/decide_launcher_test.go	1	46.71	18.84	3.93
after	internal/devscripts/high_review_decision_test.go	1	2.37	8.91	4.00
after	internal/devscripts/review_records_test.go	1	31.76	130.79	3.76
after	internal/fixprguard/gitstate_test.go	1	4.27	12.68	3.90
after	internal/fixprguard/worktree_flow_test.go	1	13.03	32.63	3.90
after	internal/fixprroute/fixprroute_test.go	1	1.96	12.21	3.93
after	internal/mergepr/mergemain_test.go	1	12.78	42.43	3.61
after	internal/testsplit/boundary_test.go	1	8.18	10.43	3.84
base	cmd/fixprguard/main_test.go	2	6.38	13.35	3.92
base	internal/coveragecompare/run_test.go	2	7.64	19.93	3.89
base	internal/devguard/deadcode_test.go	2	11.44	3.15	3.86
base	internal/devscripts/decide_launcher_test.go	2	46.79	18.42	3.86
base	internal/devscripts/high_review_decision_test.go	2	3.44	10.20	3.87
base	internal/devscripts/review_records_test.go	2	39.20	141.76	3.99
base	internal/fixprguard/gitstate_test.go	2	4.20	12.46	3.98
base	internal/fixprguard/worktree_flow_test.go	2	12.88	32.85	3.74
base	internal/fixprroute/fixprroute_test.go	2	1.96	11.90	3.93
base	internal/mergepr/mergemain_test.go	2	12.65	41.18	3.93
base	internal/testsplit/boundary_test.go	2	8.18	10.48	3.77
after	cmd/fixprguard/main_test.go	2	6.29	13.84	3.42
after	internal/coveragecompare/run_test.go	2	7.62	19.90	3.62
after	internal/devguard/deadcode_test.go	2	11.56	3.30	3.94
after	internal/devscripts/decide_launcher_test.go	2	46.42	18.72	3.81
after	internal/devscripts/high_review_decision_test.go	2	2.38	8.66	3.85
after	internal/devscripts/review_records_test.go	2	31.79	136.06	3.75
after	internal/fixprguard/gitstate_test.go	2	4.19	12.94	3.75
after	internal/fixprguard/worktree_flow_test.go	2	12.89	33.59	3.53
after	internal/fixprroute/fixprroute_test.go	2	1.96	11.19	3.64
after	internal/mergepr/mergemain_test.go	2	12.67	42.81	3.88
after	internal/testsplit/boundary_test.go	2	8.18	10.41	3.98
base	cmd/fixprguard/main_test.go	3	6.31	13.98	3.74
base	internal/coveragecompare/run_test.go	3	7.60	19.52	3.84
base	internal/devguard/deadcode_test.go	3	11.53	3.19	3.91
base	internal/devscripts/decide_launcher_test.go	3	45.87	18.78	3.99
base	internal/devscripts/high_review_decision_test.go	3	3.44	10.10	3.89
base	internal/devscripts/review_records_test.go	3	40.18	159.47	3.95
base	internal/fixprguard/gitstate_test.go	3	4.26	11.86	3.88
base	internal/fixprguard/worktree_flow_test.go	3	12.87	31.70	3.81
base	internal/fixprroute/fixprroute_test.go	3	1.99	10.59	3.82
base	internal/mergepr/mergemain_test.go	3	12.81	43.08	3.82
base	internal/testsplit/boundary_test.go	3	8.09	10.26	3.69
after	cmd/fixprguard/main_test.go	3	6.27	13.67	3.52
after	internal/coveragecompare/run_test.go	3	7.65	19.93	3.39
after	internal/devguard/deadcode_test.go	3	11.34	3.28	3.92
after	internal/devscripts/decide_launcher_test.go	3	46.18	18.60	3.55
after	internal/devscripts/high_review_decision_test.go	3	2.38	8.79	3.99
after	internal/devscripts/review_records_test.go	3	31.36	132.65	3.97
after	internal/fixprguard/gitstate_test.go	3	4.22	11.86	3.98
after	internal/fixprguard/worktree_flow_test.go	3	12.84	34.03	3.74
after	internal/fixprroute/fixprroute_test.go	3	1.96	10.54	3.97
after	internal/mergepr/mergemain_test.go	3	12.65	43.51	3.97
after	internal/testsplit/boundary_test.go	3	8.17	10.42	3.87
median	cmd/fixprguard/main_test.go	base=20.29 ( 20.30 19.73 20.29)	after=20.13 ( 20.29 20.13 19.94)
median	internal/coveragecompare/run_test.go	base=27.57 ( 27.98 27.57 27.12)	after=27.58 ( 28.54 27.52 27.58)
median	internal/devguard/deadcode_test.go	base=14.72 ( 15.28 14.59 14.72)	after=14.62 ( 14.57 14.86 14.62)
median	internal/devscripts/decide_launcher_test.go	base=65.21 ( 65.25 65.21 64.65)	after=65.14 ( 65.55 65.14 64.78)
median	internal/devscripts/high_review_decision_test.go	base=13.64 ( 13.72 13.64 13.54)	after=11.17 ( 11.28 11.04 11.17)
median	internal/devscripts/review_records_test.go	base=196.85 ( 196.85 180.96 199.65)	after=164.01 ( 162.55 167.85 164.01)
median	internal/fixprguard/gitstate_test.go	base=16.52 ( 16.52 16.66 16.12)	after=16.95 ( 16.95 17.13 16.08)
median	internal/fixprguard/worktree_flow_test.go	base=44.57 ( 44.26 45.73 44.57)	after=46.48 ( 45.66 46.48 46.87)
median	internal/fixprroute/fixprroute_test.go	base=13.86 ( 13.93 13.86 12.58)	after=13.15 ( 14.17 13.15 12.50)
median	internal/mergepr/mergemain_test.go	base=53.83 ( 50.23 53.83 55.89)	after=55.48 ( 55.21 55.48 56.16)
median	internal/testsplit/boundary_test.go	base=18.47 ( 18.47 18.66 18.35)	after=18.59 ( 18.61 18.59 18.59)
summary	base_sum=485.53	after_sum=453.30	ratio=0.9336 (93.36%)
```

-   **F-002 CPU 時間（6 回すべて・中央値・PR-3 の割合）:**

| ファイル | BASE 3 回 (user+sys) | BASE 中央値 | AFTER 3 回 (user+sys) | AFTER 中央値 | 差分 (コア秒) |
|---|---:|---:|---:|---:|---:|
| `cmd/fixprguard/main_test.go` | 20.30 / 19.73 / 20.29 | 20.29 | 20.29 / 20.13 / 19.94 | 20.13 | -0.16 |
| `internal/coveragecompare/run_test.go` | 27.98 / 27.57 / 27.12 | 27.57 | 28.54 / 27.52 / 27.58 | 27.58 | +0.01 |
| `internal/devguard/deadcode_test.go` | 15.28 / 14.59 / 14.72 | 14.72 | 14.57 / 14.86 / 14.62 | 14.62 | -0.10 |
| `internal/devscripts/decide_launcher_test.go` | 65.25 / 65.21 / 64.65 | 65.21 | 65.55 / 65.14 / 64.78 | 65.14 | -0.07 |
| `internal/devscripts/high_review_decision_test.go` | 13.72 / 13.64 / 13.54 | 13.64 | 11.28 / 11.04 / 11.17 | 11.17 | -2.47 |
| `internal/devscripts/review_records_test.go` | 196.85 / 180.96 / 199.65 | 196.85 | 162.55 / 167.85 / 164.01 | 164.01 | -32.84 |
| `internal/fixprguard/gitstate_test.go` | 16.52 / 16.66 / 16.12 | 16.52 | 16.95 / 17.13 / 16.08 | 16.95 | +0.43 |
| `internal/fixprguard/worktree_flow_test.go` | 44.26 / 45.73 / 44.57 | 44.57 | 45.66 / 46.48 / 46.87 | 46.48 | +1.91 |
| `internal/fixprroute/fixprroute_test.go` | 13.93 / 13.86 / 12.58 | 13.86 | 14.17 / 13.15 / 12.50 | 13.15 | -0.71 |
| `internal/mergepr/mergemain_test.go` | 50.23 / 53.83 / 55.89 | 53.83 | 55.21 / 55.48 / 56.16 | 55.48 | +1.65 |
| `internal/testsplit/boundary_test.go` | 18.47 / 18.66 / 18.35 | 18.47 | 18.61 / 18.59 / 18.59 | 18.59 | +0.12 |
| **合計** | | **485.53** | | **453.30** | **-32.23** |

-   **PR-3 の割合:** `453.30 / 485.53 = 0.9336`（**93.36%**）。見込み（約 91.7%）より約 1.7 ポイント小さい減りである。
-   **累計のタスク割合:** PR-2 の割合と PR-3 の割合の積は `0.8806 × 0.9336 = 0.8221`（**82.21%**）。
-   **見込みの直し（設計書 2.3「確かめる時点」）と人への相談結果（AC-06）:**
    -   **実測の起動 1 回あたりの CPU（batch のプロセスの CPU を含む正味）:** `review_records_test.go` 11.29 ms（-32.84 / -2,909）、`high_review_decision_test.go` 7.08 ms（-2.47 / -349）。`review_records_test.go` の AFTER には、ステップ 3-2 で足した 4 ケースの起動も入る。
    -   **PR-4（`fixprguard` の push 先）の見込み:** PR-2 の時点の見込み（約 -13 コア秒）を変える材料は PR-3 の計測にない（`fixprguard` の起動 1 回あたりの CPU は測っていない）。PR-3 の AFTER の合計に当てると、PR-4 の割合は `(453.30 - 13) / 453.30 ≒ 97.1%` である。ただし、0151 が `internal/fixprguard/review_test.go` の対象の関数を消したので、減る起動の数は PR-2 の時点の見込み（約 1,300 回）より少ないおそれがある。PR-4 の実測で直す。
    -   **タスク全体の見込みの積:** `0.8806 × 0.9336 × 0.971 ≒ 0.799`（**約 79.9%**）。目標の 75% を超え、設計書 2.3 の諮る条件に当たった。予備の手段（`testsplit` の `go list` をまとめる、約 -10 コア秒）を足しても、約 78.0% で届かない。
    -   **人の判断（2026-12-09）:** PR-3 をこのまま作る。目標の見直しか予備の手段の採否は、AC-06 のとおり、最後の実装の PR（PR-4）を作る前に、PR-4 の実測をもとに判断する。
-   **AC-08 起動の内訳（BASE `50e4e46e` と AFTER `65a3dfd1`）:**

| ファイル | 側 | 末端数 | 総起動 (wrapper) | 1 ケースあたり | コマンド別内訳 | 起動元 (trace: test / tool) | 共有準備 (trace: shared) |
|---|---|---:|---:|---:|---|---|---:|
| `cmd/fixprguard/main_test.go` | BASE | 242 | 1871 | 7.7 | git:1869, env:2 | test:215 / tool:1655 | 0 |
| `cmd/fixprguard/main_test.go` | AFTER | 242 | 1871 | 7.7 | git:1869, env:2 | test:212 / tool:1653 | 0 |
| `internal/coveragecompare/run_test.go` | BASE | 41 | 1363 | 33.2 | git:1363 | test:312 / tool:1110 | 5 |
| `internal/coveragecompare/run_test.go` | AFTER | 41 | 1363 | 33.2 | git:1363 | test:312 / tool:1106 | 5 |
| `internal/devguard/deadcode_test.go` | BASE | 23 | 149 | 6.5 | cat:42, mktemp:31, go:31, make:19, rm:16, deadcode:10 | test:24 / tool:0 | 0 |
| `internal/devguard/deadcode_test.go` | AFTER | 23 | 149 | 6.5 | cat:42, go:31, mktemp:31, make:19, rm:16, deadcode:10 | test:25 / tool:0 | 0 |
| `internal/devscripts/decide_launcher_test.go` | BASE | 23 | 1791 | 77.9 | git:664, env:496, mkdir:336, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1, sleep:1 | test:4 / tool:0 | 9 |
| `internal/devscripts/decide_launcher_test.go` | AFTER | 23 | 1816 | 79.0 | git:665, env:508, mkdir:348, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1, sleep:1 | test:4 / tool:0 | 9 |
| `internal/devscripts/high_review_decision_test.go` | BASE | 44 | 900 | 20.5 | git:900 | test:80 / tool:709 | 115 |
| `internal/devscripts/high_review_decision_test.go` | AFTER | 44 | 551 | 12.5 | git:551 | test:80 / tool:356 | 115 |
| `internal/devscripts/review_records_test.go` | BASE | 343 | 10824 | 31.6 | git:10818, tr:4, true:2 | test:784 / tool:8832 | 1243 |
| `internal/devscripts/review_records_test.go` | AFTER | 347 | 7915 | 22.8 | git:7909, tr:4, true:2 | test:787 / tool:5901 | 1240 |
| `internal/fixprguard/gitstate_test.go` | BASE | 93 | 1244 | 13.4 | git:1244 | test:110 / tool:1126 | 0 |
| `internal/fixprguard/gitstate_test.go` | AFTER | 93 | 1244 | 13.4 | git:1244 | test:113 / tool:1125 | 0 |
| `internal/fixprguard/worktree_flow_test.go` | BASE | 56 | 4118 | 73.5 | git:4096, sed:22 | test:171 / tool:3946 | 0 |
| `internal/fixprguard/worktree_flow_test.go` | AFTER | 56 | 4118 | 73.5 | git:4096, sed:22 | test:172 / tool:3937 | 0 |
| `internal/fixprroute/fixprroute_test.go` | BASE | 69 | 443 | 6.4 | git:443 | test:201 / tool:239 | 3 |
| `internal/fixprroute/fixprroute_test.go` | AFTER | 69 | 443 | 6.4 | git:443 | test:201 / tool:240 | 3 |
| `internal/mergepr/mergemain_test.go` | BASE | 95 | 3711 | 39.1 | git:3711 | test:521 / tool:3075 | 138 |
| `internal/mergepr/mergemain_test.go` | AFTER | 95 | 3711 | 39.1 | git:3711 | test:521 / tool:3086 | 137 |
| `internal/testsplit/boundary_test.go` | BASE | 5 | 304 | 60.8 | git:200, go:104 | test:7 / tool:98 | 0 |
| `internal/testsplit/boundary_test.go` | AFTER | 5 | 304 | 60.8 | git:200, go:104 | test:7 / tool:98 | 0 |

-   **AC-08 の読み:** 減ったのは `decide` を走らせる 2 ファイルの、ツールの側の起動だけである（`review_records_test.go` は tool 8,832 → 5,901、`high_review_decision_test.go` は 709 → 356）。テストの側（test）と共有の準備（shared）の起動は変わらない。ほかのファイルの差は数件である。`decide_launcher_test.go` の総起動の差（+25。`env` +12・`mkdir` +12・`git` +1）は起動スクリプトの中のコマンドで、PR-3 は起動スクリプトを変えていない。このファイルの trace の tool は BASE と AFTER とも 0 で、`decide` のオブジェクトの読み取りの起動は数えられていない。差の原因は確かめていない。
-   **AC-09 CI の記録（PR-3）:** PR を作った後に足す。

#### PR-3 の計測し直し（F-002・AC-06〜AC-08）

-   **置き換え:** この計測は、下の「PR-3 の 2 度めの計測し直し」で置き換えた。AFTER（`d6ddfcbe`）の後に、`internal/decide` のツールとテストを変えたコミットがあるためである。
-   **測り直した理由:** 上の計測の AFTER（`65a3dfd1`）の後に、PR を作る前のレビューの修正でテストとツールを変えた（`ba7989f6`・`2604cee3`・`02ad0025`）。`origin/main` `8a503ebd` も取り込み（`3e3cfdd3`）、受け渡しのレビューの修正（`6e5876a0`）でも `decide` を変えた。F-002 の BASE と AFTER に合わせるため、測り直した。
-   **計測前の人の確認:** 2026-12-09 に人が機械を空けたことを確認してから、`measure.sh f002`（3 巡）と `measure.sh spawns-pair` を続けて走らせた。
-   **BASE コミット:** `8a503ebd1deaf332edeca6aad39c017d30b49fe2`（`origin/main` を取り込んだ後の merge-base）
-   **AFTER コミット:** `d6ddfcbe636847562d725d7fa098ac812afeca1c`（この計測の時点の head。その後に `65049360` と `8d36814b` がツールとテストを変えたので、PR-3 の最後の変更を含まない）
-   **対象の関数:** 上の計測と同じ 11 ファイル・153 関数。`8a503ebd` と `d6ddfcbe` の 11 ファイルの最上位のテスト関数は、`50e4e46e` と `65a3dfd1` のものと同じである。どの関数もどの巡でも `pass` で終わった（各回の `go test -json` の出力で確かめた）。
-   **計測コマンド:**
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh f002 /private/tmp/claude-501/s/693199211212/scratchpad/pr3b-f002 isseis/0141-test-spawn-reduction-06 8a503ebd1deaf332edeca6aad39c017d30b49fe2 d6ddfcbe636847562d725d7fa098ac812afeca1c 3 /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv`
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh spawns-pair /private/tmp/claude-501/s/693199211212/scratchpad/pr3b-spawns isseis/0141-test-spawn-reduction-06 8a503ebd1deaf332edeca6aad39c017d30b49fe2 d6ddfcbe636847562d725d7fa098ac812afeca1c /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv /private/tmp/claude-501/s/693199211212/scratchpad/pr3_funcs.tsv`
-   **`measure.sh f002` の出力:**

```text
== environment ==
commit: d6ddfcbe636847562d725d7fa098ac812afeca1c
helper-commit: d6ddfcbe636847562d725d7fa098ac812afeca1c
os: Darwin 25.6.0 arm64 26.6.2
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.50.1 (Apple Git-155)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 1.71 2.29 2.41 }
branch: isseis/0141-test-spawn-reduction-06
base: 8a503ebd1deaf332edeca6aad39c017d30b49fe2
after: d6ddfcbe636847562d725d7fa098ac812afeca1c
rounds: 3
base	cmd/fixprguard/main_test.go	1	6.54	14.04	1.79
base	internal/coveragecompare/run_test.go	1	7.76	20.34	1.89
base	internal/devguard/deadcode_test.go	1	11.46	3.43	1.98
base	internal/devscripts/decide_launcher_test.go	1	49.15	19.96	1.97
base	internal/devscripts/high_review_decision_test.go	1	3.46	10.25	4.00
base	internal/devscripts/review_records_test.go	1	41.39	164.18	3.83
base	internal/fixprguard/gitstate_test.go	1	4.31	12.66	3.80
base	internal/fixprguard/worktree_flow_test.go	1	13.29	35.89	3.66
base	internal/fixprroute/fixprroute_test.go	1	1.96	9.96	3.85
base	internal/mergepr/mergemain_test.go	1	12.72	40.97	3.85
base	internal/testsplit/boundary_test.go	1	8.27	10.36	3.78
after	cmd/fixprguard/main_test.go	1	6.43	13.93	3.30
after	internal/coveragecompare/run_test.go	1	7.96	19.58	3.18
after	internal/devguard/deadcode_test.go	1	11.55	3.24	3.41
after	internal/devscripts/decide_launcher_test.go	1	47.48	19.01	3.30
after	internal/devscripts/high_review_decision_test.go	1	2.41	8.20	3.67
after	internal/devscripts/review_records_test.go	1	35.02	132.16	3.67
after	internal/fixprguard/gitstate_test.go	1	4.80	12.83	3.81
after	internal/fixprguard/worktree_flow_test.go	1	14.69	32.59	3.74
after	internal/fixprroute/fixprroute_test.go	1	2.02	9.76	3.76
after	internal/mergepr/mergemain_test.go	1	13.42	38.19	3.76
after	internal/testsplit/boundary_test.go	1	8.49	10.66	3.85
base	cmd/fixprguard/main_test.go	2	6.60	13.99	3.56
base	internal/coveragecompare/run_test.go	2	8.10	20.81	3.82
base	internal/devguard/deadcode_test.go	2	11.73	3.24	3.81
base	internal/devscripts/decide_launcher_test.go	2	48.27	19.26	3.89
base	internal/devscripts/high_review_decision_test.go	2	3.62	10.44	3.74
base	internal/devscripts/review_records_test.go	2	46.09	151.02	3.88
base	internal/fixprguard/gitstate_test.go	2	4.40	12.51	3.77
base	internal/fixprguard/worktree_flow_test.go	2	13.48	32.39	3.94
base	internal/fixprroute/fixprroute_test.go	2	2.04	9.49	3.85
base	internal/mergepr/mergemain_test.go	2	13.41	41.31	3.85
base	internal/testsplit/boundary_test.go	2	8.40	10.43	3.75
after	cmd/fixprguard/main_test.go	2	6.67	14.26	3.55
after	internal/coveragecompare/run_test.go	2	8.71	19.66	3.94
after	internal/devguard/deadcode_test.go	2	11.51	3.27	3.86
after	internal/devscripts/decide_launcher_test.go	2	46.91	18.98	3.87
after	internal/devscripts/high_review_decision_test.go	2	2.54	8.27	3.97
after	internal/devscripts/review_records_test.go	2	33.04	130.45	3.89
after	internal/fixprguard/gitstate_test.go	2	4.47	11.93	3.99
after	internal/fixprguard/worktree_flow_test.go	2	13.69	32.33	3.67
after	internal/fixprroute/fixprroute_test.go	2	2.01	9.54	3.94
after	internal/mergepr/mergemain_test.go	2	12.95	38.71	3.94
after	internal/testsplit/boundary_test.go	2	8.29	10.42	3.77
base	cmd/fixprguard/main_test.go	3	6.63	13.60	3.57
base	internal/coveragecompare/run_test.go	3	7.84	19.19	3.97
base	internal/devguard/deadcode_test.go	3	11.47	3.30	3.89
base	internal/devscripts/decide_launcher_test.go	3	46.88	19.03	4.00
base	internal/devscripts/high_review_decision_test.go	3	3.56	10.36	3.71
base	internal/devscripts/review_records_test.go	3	43.03	154.90	3.87
base	internal/fixprguard/gitstate_test.go	3	4.45	12.35	3.81
base	internal/fixprguard/worktree_flow_test.go	3	13.63	32.78	3.81
base	internal/fixprroute/fixprroute_test.go	3	1.97	9.94	3.73
base	internal/mergepr/mergemain_test.go	3	13.06	41.49	3.92
base	internal/testsplit/boundary_test.go	3	8.26	10.33	3.99
after	cmd/fixprguard/main_test.go	3	6.72	14.03	3.93
after	internal/coveragecompare/run_test.go	3	8.60	16.75	3.98
after	internal/devguard/deadcode_test.go	3	11.48	3.28	3.99
after	internal/devscripts/decide_launcher_test.go	3	47.54	18.55	3.91
after	internal/devscripts/high_review_decision_test.go	3	2.48	8.29	3.85
after	internal/devscripts/review_records_test.go	3	33.79	128.50	3.62
after	internal/fixprguard/gitstate_test.go	3	4.61	12.65	3.84
after	internal/fixprguard/worktree_flow_test.go	3	13.59	33.16	3.93
after	internal/fixprroute/fixprroute_test.go	3	2.01	10.50	3.85
after	internal/mergepr/mergemain_test.go	3	13.09	41.50	3.85
after	internal/testsplit/boundary_test.go	3	8.29	10.52	3.96
median	cmd/fixprguard/main_test.go	base=20.58 ( 20.58 20.59 20.23)	after=20.75 ( 20.36 20.93 20.75)
median	internal/coveragecompare/run_test.go	base=28.10 ( 28.10 28.91 27.03)	after=27.54 ( 27.54 28.37 25.35)
median	internal/devguard/deadcode_test.go	base=14.89 ( 14.89 14.97 14.77)	after=14.78 ( 14.79 14.78 14.76)
median	internal/devscripts/decide_launcher_test.go	base=67.53 ( 69.11 67.53 65.91)	after=66.09 ( 66.49 65.89 66.09)
median	internal/devscripts/high_review_decision_test.go	base=13.92 ( 13.71 14.06 13.92)	after=10.77 ( 10.61 10.81 10.77)
median	internal/devscripts/review_records_test.go	base=197.93 ( 205.57 197.11 197.93)	after=163.49 ( 167.18 163.49 162.29)
median	internal/fixprguard/gitstate_test.go	base=16.91 ( 16.97 16.91 16.80)	after=17.26 ( 17.63 16.40 17.26)
median	internal/fixprguard/worktree_flow_test.go	base=46.41 ( 49.18 45.87 46.41)	after=46.75 ( 47.28 46.02 46.75)
median	internal/fixprroute/fixprroute_test.go	base=11.91 ( 11.92 11.53 11.91)	after=11.78 ( 11.78 11.55 12.51)
median	internal/mergepr/mergemain_test.go	base=54.55 ( 53.69 54.72 54.55)	after=51.66 ( 51.61 51.66 54.59)
median	internal/testsplit/boundary_test.go	base=18.63 ( 18.63 18.83 18.59)	after=18.81 ( 19.15 18.71 18.81)
summary	base_sum=491.36	after_sum=449.68	ratio=0.9152 (91.52%)
```

-   **F-002 CPU 時間（6 回すべて・中央値・PR-3 の割合）:**

| ファイル | BASE 3 回 (user+sys) | BASE 中央値 | AFTER 3 回 (user+sys) | AFTER 中央値 | 差分 (コア秒) |
|---|---:|---:|---:|---:|---:|
| `cmd/fixprguard/main_test.go` | 20.58 / 20.59 / 20.23 | 20.58 | 20.36 / 20.93 / 20.75 | 20.75 | +0.17 |
| `internal/coveragecompare/run_test.go` | 28.10 / 28.91 / 27.03 | 28.10 | 27.54 / 28.37 / 25.35 | 27.54 | -0.56 |
| `internal/devguard/deadcode_test.go` | 14.89 / 14.97 / 14.77 | 14.89 | 14.79 / 14.78 / 14.76 | 14.78 | -0.11 |
| `internal/devscripts/decide_launcher_test.go` | 69.11 / 67.53 / 65.91 | 67.53 | 66.49 / 65.89 / 66.09 | 66.09 | -1.44 |
| `internal/devscripts/high_review_decision_test.go` | 13.71 / 14.06 / 13.92 | 13.92 | 10.61 / 10.81 / 10.77 | 10.77 | -3.15 |
| `internal/devscripts/review_records_test.go` | 205.57 / 197.11 / 197.93 | 197.93 | 167.18 / 163.49 / 162.29 | 163.49 | -34.44 |
| `internal/fixprguard/gitstate_test.go` | 16.97 / 16.91 / 16.80 | 16.91 | 17.63 / 16.40 / 17.26 | 17.26 | +0.35 |
| `internal/fixprguard/worktree_flow_test.go` | 49.18 / 45.87 / 46.41 | 46.41 | 47.28 / 46.02 / 46.75 | 46.75 | +0.34 |
| `internal/fixprroute/fixprroute_test.go` | 11.92 / 11.53 / 11.91 | 11.91 | 11.78 / 11.55 / 12.51 | 11.78 | -0.13 |
| `internal/mergepr/mergemain_test.go` | 53.69 / 54.72 / 54.55 | 54.55 | 51.61 / 51.66 / 54.59 | 51.66 | -2.89 |
| `internal/testsplit/boundary_test.go` | 18.63 / 18.83 / 18.59 | 18.63 | 19.15 / 18.71 / 18.81 | 18.81 | +0.18 |
| **合計** | | **491.36** | | **449.68** | **-41.68** |

-   **PR-3 の割合:** `449.68 / 491.36 = 0.9152`（**91.52%**）。上の計測（93.36%）より約 1.8 ポイント小さい。
-   **累計のタスク割合:** `0.8806 × 0.9152 = 0.8059`（**80.59%**）。
-   **見込みの直し:** PR-4 の見込み（約 -13 コア秒）をこの AFTER の合計に当てると、PR-4 の割合は `(449.68 - 13) / 449.68 ≒ 97.1%`、タスク全体の見込みの積は `0.8806 × 0.9152 × 0.9711 ≒ 0.783`（**約 78.3%**）である。目標の 75% にはまだ届かない。目標の見直しか予備の手段の採否は、上の人の判断（2026-12-09）のとおり、PR-4 の実測をもとに判断する。
-   **AC-08 起動の内訳（BASE `8a503ebd` と AFTER `d6ddfcbe`）:**

| ファイル | 側 | 末端数 | 総起動 (wrapper) | 1 ケースあたり | コマンド別内訳 | 起動元 (trace の区分 パッケージ:数) |
|---|---|---:|---:|---:|---|---|
| `cmd/fixprguard/main_test.go` | BASE | 242 | 1871 | 7.7 | git:1869, env:2 | test cmd/fixprguard:211・tool internal/fixprguard:1658 |
| `cmd/fixprguard/main_test.go` | AFTER | 242 | 1871 | 7.7 | git:1869, env:2 | test cmd/fixprguard:212・tool internal/fixprguard:1655 |
| `internal/coveragecompare/run_test.go` | BASE | 41 | 1363 | 33.2 | git:1363 | shared internal/snapshottest:5・test internal/coveragecompare:312・tool internal/coveragecompare:1108 |
| `internal/coveragecompare/run_test.go` | AFTER | 41 | 1363 | 33.2 | git:1363 | shared internal/snapshottest:5・test internal/coveragecompare:313・tool internal/coveragecompare:1107 |
| `internal/devguard/deadcode_test.go` | BASE | 23 | 149 | 6.5 | cat:42, mktemp:31, go:31, make:19, rm:16, deadcode:10 | test internal/devguard:24 |
| `internal/devguard/deadcode_test.go` | AFTER | 23 | 149 | 6.5 | cat:42, mktemp:31, go:31, make:19, rm:16, deadcode:10 | test internal/devguard:24 |
| `internal/devscripts/decide_launcher_test.go` | BASE | 23 | 1791 | 77.9 | git:664, env:496, mkdir:336, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1, sleep:1 | shared internal/snapshottest:9・test internal/devscripts:215・test internal/godepstest:4 |
| `internal/devscripts/decide_launcher_test.go` | AFTER | 23 | 1816 | 79.0 | git:665, env:508, mkdir:348, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1, sleep:1 | shared internal/snapshottest:9・test internal/devscripts:216・test internal/godepstest:4 |
| `internal/devscripts/high_review_decision_test.go` | BASE | 44 | 900 | 20.5 | git:900 | shared internal/snapshottest:115・test internal/devscripts:80・tool internal/decide:706 |
| `internal/devscripts/high_review_decision_test.go` | AFTER | 44 | 551 | 12.5 | git:551 | shared internal/snapshottest:117・test internal/devscripts:80・tool internal/decide:357 |
| `internal/devscripts/review_records_test.go` | BASE | 343 | 10824 | 31.6 | git:10818, tr:4, true:2 | shared internal/snapshottest:1241・test internal/devscripts:784・tool internal/decide:8815 |
| `internal/devscripts/review_records_test.go` | AFTER | 347 | 7915 | 22.8 | git:7909, tr:4, true:2 | shared internal/snapshottest:1243・test internal/devscripts:789・tool internal/decide:5907 |
| `internal/fixprguard/gitstate_test.go` | BASE | 93 | 1244 | 13.4 | git:1244 | test internal/fixprguard:111・tool internal/fixprguard:1125 |
| `internal/fixprguard/gitstate_test.go` | AFTER | 93 | 1244 | 13.4 | git:1244 | test internal/fixprguard:111・tool internal/fixprguard:1128 |
| `internal/fixprguard/worktree_flow_test.go` | BASE | 56 | 4118 | 73.5 | git:4096, sed:22 | test internal/fixprguard:174・tool internal/fixprguard:3951 |
| `internal/fixprguard/worktree_flow_test.go` | AFTER | 56 | 4118 | 73.5 | git:4096, sed:22 | test internal/fixprguard:173・tool internal/fixprguard:3940 |
| `internal/fixprroute/fixprroute_test.go` | BASE | 69 | 443 | 6.4 | git:443 | shared internal/snapshottest:3・test internal/fixprroute:201・tool internal/fixprroute:239 |
| `internal/fixprroute/fixprroute_test.go` | AFTER | 69 | 443 | 6.4 | git:443 | shared internal/snapshottest:3・test internal/fixprroute:201・tool internal/fixprroute:239 |
| `internal/mergepr/mergemain_test.go` | BASE | 95 | 3711 | 39.1 | git:3711 | shared internal/snapshottest:138・test internal/mergepr:524・tool internal/mergepr:3092 |
| `internal/mergepr/mergemain_test.go` | AFTER | 95 | 3711 | 39.1 | git:3711 | shared internal/snapshottest:137・test internal/mergepr:520・tool internal/mergepr:3078 |
| `internal/testsplit/boundary_test.go` | BASE | 5 | 304 | 60.8 | git:200, go:104 | test internal/godepstest:1・test internal/testsplit:7・tool internal/testsplit:98 |
| `internal/testsplit/boundary_test.go` | AFTER | 5 | 304 | 60.8 | git:200, go:104 | test internal/godepstest:1・test internal/testsplit:7・tool internal/testsplit:98 |

-   **AC-08 の読み:** 上の計測と同じく、減ったのは `decide` を走らせる 2 ファイルの、ツールの側の起動だけである（`review_records_test.go` は tool 8,815 → 5,907、`high_review_decision_test.go` は 706 → 357）。ほかのファイルの差は数件で、`decide_launcher_test.go` の総起動の差（+25）は上の計測と同じである。


#### PR-3 の 2 度めの計測し直し（F-002・AC-06〜AC-08）

-   **測り直した理由:** 上の計測の AFTER（`d6ddfcbe`）の後に、`65049360`（batch の判定の関数の改名）と `8d36814b`（batch に送れない問いを今のコマンドで読む経路を外し、テストを変えた）が `internal/decide` のツールとテストを変えた。そのため、`d6ddfcbe` は F-002 の「その PR のテストとツールの変更をすべて含む head」ではなかった。`origin/main` `e1feb2d5` も取り込んだ（`97f2b4c4`）。F-002 の BASE と AFTER に合わせて測り直した。PR-3 の割合は、この計測の値を使う（上の 2 つの計測は、経緯として残す）。
-   **BASE コミット:** `e1feb2d5daaf189b8218c224f2e1f6b620bce110`（`origin/main` を取り込んだ後の merge-base）
-   **AFTER コミット:** `c8a9253075ef416fe6387400c4a28d7fa7161932`（PR-3 のテストとツールの変更をすべて含む最後のコミット。`8d36814b` の後のコミットは、記録のコミット（`a1a16ae9`・`c8a92530`）と `origin/main` の取り込み（`97f2b4c4`）だけである。この記録のコミットとは、タスクのディレクトリの下だけが異なる）
-   **計測の場所:** `/fixpr` のラウンドの中で測ったため、作業ツリーのリポジトリの `.git` に書かないよう、作業ツリーの外のクローン（`git clone --no-hardlinks -b isseis/0141-test-spawn-reduction-06`、HEAD は `c8a92530`）で `measure.sh` を走らせた。コミットの ID は作業ツリーのものと同じで、`measure.sh` が取り出したのはそのクローンの作業ツリーである。
-   **計測前の確認:** 人に機械を空けたことは確かめていない。`measure.sh` は、どの回の前でも 1 分の負荷平均が 4.0 以下になるまで待つ（下の各行の最後の列が、その値である）。計測の途中でほかの処理が負荷を上げ、スクリプトが待ってから続けた回がある。
-   **人の判断（2026-12-10）:** この計測を PR-3 の値として使う（1.3.3 の決定 3）。
-   **対象の関数:** 上の計測と同じ 11 ファイル・153 関数。11 ファイルは `8a503ebd..e1feb2d5` でも `d6ddfcbe..c8a92530` でも変わっていない（`git diff --stat` が空）。どの関数もどの巡でも `pass` で終わった（`measure.sh` が各回の `go test -json` の出力で確かめた）。
-   **計測コマンド（クローンの中で走らせた）:**
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh f002 /private/tmp/claude-501/s/252870564468/scratchpad/pr3c-f002 isseis/0141-test-spawn-reduction-06 e1feb2d5daaf189b8218c224f2e1f6b620bce110 c8a9253075ef416fe6387400c4a28d7fa7161932 3 /private/tmp/claude-501/s/252870564468/scratchpad/pr3_funcs.tsv /private/tmp/claude-501/s/252870564468/scratchpad/pr3_funcs.tsv`
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh spawns-pair /private/tmp/claude-501/s/252870564468/scratchpad/pr3c-spawns isseis/0141-test-spawn-reduction-06 e1feb2d5daaf189b8218c224f2e1f6b620bce110 c8a9253075ef416fe6387400c4a28d7fa7161932 /private/tmp/claude-501/s/252870564468/scratchpad/pr3_funcs.tsv /private/tmp/claude-501/s/252870564468/scratchpad/pr3_funcs.tsv`
-   **`measure.sh f002` の出力:**

```text
== environment ==
commit: c8a9253075ef416fe6387400c4a28d7fa7161932
helper-commit: c8a9253075ef416fe6387400c4a28d7fa7161932
os: Darwin 25.6.0 arm64 26.6.2
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.50.1 (Apple Git-155)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 1.55 2.17 2.89 }
branch: isseis/0141-test-spawn-reduction-06
base: e1feb2d5daaf189b8218c224f2e1f6b620bce110
after: c8a9253075ef416fe6387400c4a28d7fa7161932
rounds: 3
base	cmd/fixprguard/main_test.go	1	6.71	13.72	2.59
base	internal/coveragecompare/run_test.go	1	8.00	19.51	2.87
base	internal/devguard/deadcode_test.go	1	11.00	3.23	2.58
base	internal/devscripts/decide_launcher_test.go	1	47.48	19.09	2.53
base	internal/devscripts/high_review_decision_test.go	1	3.63	10.33	3.75
base	internal/devscripts/review_records_test.go	1	41.31	150.12	3.75
base	internal/fixprguard/gitstate_test.go	1	4.26	13.23	3.86
base	internal/fixprguard/worktree_flow_test.go	1	13.19	31.92	3.86
base	internal/fixprroute/fixprroute_test.go	1	1.98	11.44	3.72
base	internal/mergepr/mergemain_test.go	1	12.85	39.58	3.93
base	internal/testsplit/boundary_test.go	1	8.23	10.36	3.89
after	cmd/fixprguard/main_test.go	1	6.75	13.58	3.08
after	internal/coveragecompare/run_test.go	1	7.89	20.26	3.78
after	internal/devguard/deadcode_test.go	1	11.52	3.15	3.91
after	internal/devscripts/decide_launcher_test.go	1	46.89	19.29	3.69
after	internal/devscripts/high_review_decision_test.go	1	2.48	8.60	3.89
after	internal/devscripts/review_records_test.go	1	33.42	133.13	3.74
after	internal/fixprguard/gitstate_test.go	1	4.32	12.69	3.85
after	internal/fixprguard/worktree_flow_test.go	1	13.11	32.73	3.81
after	internal/fixprroute/fixprroute_test.go	1	2.01	10.09	3.91
after	internal/mergepr/mergemain_test.go	1	12.91	42.04	3.91
after	internal/testsplit/boundary_test.go	1	8.18	10.51	3.99
base	cmd/fixprguard/main_test.go	2	6.38	13.76	3.77
base	internal/coveragecompare/run_test.go	2	7.85	20.36	3.42
base	internal/devguard/deadcode_test.go	2	11.79	3.26	3.79
base	internal/devscripts/decide_launcher_test.go	2	46.91	18.98	3.56
base	internal/devscripts/high_review_decision_test.go	2	3.49	10.19	3.83
base	internal/devscripts/review_records_test.go	2	41.08	159.62	3.83
base	internal/fixprguard/gitstate_test.go	2	4.30	12.53	3.87
base	internal/fixprguard/worktree_flow_test.go	2	13.18	34.37	3.87
base	internal/fixprroute/fixprroute_test.go	2	2.01	10.90	3.87
base	internal/mergepr/mergemain_test.go	2	13.03	38.60	3.64
base	internal/testsplit/boundary_test.go	2	8.25	10.86	3.94
after	cmd/fixprguard/main_test.go	2	6.40	13.76	3.79
after	internal/coveragecompare/run_test.go	2	7.81	19.97	3.90
after	internal/devguard/deadcode_test.go	2	11.49	3.42	3.88
after	internal/devscripts/decide_launcher_test.go	2	48.76	19.81	3.99
after	internal/devscripts/high_review_decision_test.go	2	2.47	8.73	3.81
after	internal/devscripts/review_records_test.go	2	32.55	129.76	3.81
after	internal/fixprguard/gitstate_test.go	2	4.60	12.24	3.69
after	internal/fixprguard/worktree_flow_test.go	2	14.08	32.65	3.69
after	internal/fixprroute/fixprroute_test.go	2	1.96	11.45	3.94
after	internal/mergepr/mergemain_test.go	2	14.18	36.47	3.94
after	internal/testsplit/boundary_test.go	2	8.31	10.63	3.92
base	cmd/fixprguard/main_test.go	3	6.42	13.63	3.54
base	internal/coveragecompare/run_test.go	3	7.79	20.49	3.42
base	internal/devguard/deadcode_test.go	3	11.12	3.33	3.77
base	internal/devscripts/decide_launcher_test.go	3	47.23	19.37	3.78
base	internal/devscripts/high_review_decision_test.go	3	3.44	10.29	3.97
base	internal/devscripts/review_records_test.go	3	41.05	156.66	3.97
base	internal/fixprguard/gitstate_test.go	3	4.26	12.73	3.87
base	internal/fixprguard/worktree_flow_test.go	3	13.09	34.52	3.71
base	internal/fixprroute/fixprroute_test.go	3	1.99	10.29	3.79
base	internal/mergepr/mergemain_test.go	3	12.65	37.20	3.73
base	internal/testsplit/boundary_test.go	3	8.23	10.42	3.94
after	cmd/fixprguard/main_test.go	3	6.32	13.64	3.80
after	internal/coveragecompare/run_test.go	3	7.80	20.40	3.87
after	internal/devguard/deadcode_test.go	3	11.17	3.26	3.95
after	internal/devscripts/decide_launcher_test.go	3	46.93	18.81	3.71
after	internal/devscripts/high_review_decision_test.go	3	2.43	8.80	3.86
after	internal/devscripts/review_records_test.go	3	34.50	125.80	3.97
after	internal/fixprguard/gitstate_test.go	3	4.22	11.95	3.74
after	internal/fixprguard/worktree_flow_test.go	3	13.01	31.20	3.68
after	internal/fixprroute/fixprroute_test.go	3	2.01	12.18	3.89
after	internal/mergepr/mergemain_test.go	3	12.84	39.72	3.74
after	internal/testsplit/boundary_test.go	3	8.27	10.42	3.98
median	cmd/fixprguard/main_test.go	base=20.14 ( 20.43 20.14 20.05)	after=20.16 ( 20.33 20.16 19.96)
median	internal/coveragecompare/run_test.go	base=28.21 ( 27.51 28.21 28.28)	after=28.15 ( 28.15 27.78 28.20)
median	internal/devguard/deadcode_test.go	base=14.45 ( 14.23 15.05 14.45)	after=14.67 ( 14.67 14.91 14.43)
median	internal/devscripts/decide_launcher_test.go	base=66.57 ( 66.57 65.89 66.60)	after=66.18 ( 66.18 68.57 65.74)
median	internal/devscripts/high_review_decision_test.go	base=13.73 ( 13.96 13.68 13.73)	after=11.20 ( 11.08 11.20 11.23)
median	internal/devscripts/review_records_test.go	base=197.71 ( 191.43 200.70 197.71)	after=162.31 ( 166.55 162.31 160.30)
median	internal/fixprguard/gitstate_test.go	base=16.99 ( 17.49 16.83 16.99)	after=16.84 ( 17.01 16.84 16.17)
median	internal/fixprguard/worktree_flow_test.go	base=47.55 ( 45.11 47.55 47.61)	after=45.84 ( 45.84 46.73 44.21)
median	internal/fixprroute/fixprroute_test.go	base=12.91 ( 13.42 12.91 12.28)	after=13.41 ( 12.10 13.41 14.19)
median	internal/mergepr/mergemain_test.go	base=51.63 ( 52.43 51.63 49.85)	after=52.56 ( 54.95 50.65 52.56)
median	internal/testsplit/boundary_test.go	base=18.65 ( 18.59 19.11 18.65)	after=18.69 ( 18.69 18.94 18.69)
summary	base_sum=488.54	after_sum=450.01	ratio=0.9211 (92.11%)
```

-   **F-002 CPU 時間（6 回すべて・中央値・PR-3 の割合）:**

| ファイル | BASE 3 回 (user+sys) | BASE 中央値 | AFTER 3 回 (user+sys) | AFTER 中央値 | 差分 (コア秒) |
|---|---:|---:|---:|---:|---:|
| `cmd/fixprguard/main_test.go` | 20.43 / 20.14 / 20.05 | 20.14 | 20.33 / 20.16 / 19.96 | 20.16 | +0.02 |
| `internal/coveragecompare/run_test.go` | 27.51 / 28.21 / 28.28 | 28.21 | 28.15 / 27.78 / 28.20 | 28.15 | -0.06 |
| `internal/devguard/deadcode_test.go` | 14.23 / 15.05 / 14.45 | 14.45 | 14.67 / 14.91 / 14.43 | 14.67 | +0.22 |
| `internal/devscripts/decide_launcher_test.go` | 66.57 / 65.89 / 66.60 | 66.57 | 66.18 / 68.57 / 65.74 | 66.18 | -0.39 |
| `internal/devscripts/high_review_decision_test.go` | 13.96 / 13.68 / 13.73 | 13.73 | 11.08 / 11.20 / 11.23 | 11.20 | -2.53 |
| `internal/devscripts/review_records_test.go` | 191.43 / 200.70 / 197.71 | 197.71 | 166.55 / 162.31 / 160.30 | 162.31 | -35.40 |
| `internal/fixprguard/gitstate_test.go` | 17.49 / 16.83 / 16.99 | 16.99 | 17.01 / 16.84 / 16.17 | 16.84 | -0.15 |
| `internal/fixprguard/worktree_flow_test.go` | 45.11 / 47.55 / 47.61 | 47.55 | 45.84 / 46.73 / 44.21 | 45.84 | -1.71 |
| `internal/fixprroute/fixprroute_test.go` | 13.42 / 12.91 / 12.28 | 12.91 | 12.10 / 13.41 / 14.19 | 13.41 | +0.50 |
| `internal/mergepr/mergemain_test.go` | 52.43 / 51.63 / 49.85 | 51.63 | 54.95 / 50.65 / 52.56 | 52.56 | +0.93 |
| `internal/testsplit/boundary_test.go` | 18.59 / 19.11 / 18.65 | 18.65 | 18.69 / 18.94 / 18.69 | 18.69 | +0.04 |
| **合計** | | **488.54** | | **450.01** | **-38.53** |

-   **PR-3 の割合:** `450.01 / 488.54 = 0.9211`（**92.11%**）。上の計測（91.52%）より約 0.6 ポイント大きい。減ったのは、上の計測と同じく `decide` を走らせる 2 ファイルである（`review_records_test.go` -35.40、`high_review_decision_test.go` -2.53）。
-   **累計のタスク割合:** `0.8806 × 0.9211 = 0.8111`（**81.11%**）。
-   **見込みの直し:** PR-4 の見込み（約 -13 コア秒）をこの AFTER の合計に当てると、PR-4 の割合は `(450.01 - 13) / 450.01 ≒ 97.1%`、タスク全体の見込みの積は `0.8806 × 0.9211 × 0.9711 ≒ 0.788`（**約 78.8%**）である。目標の 75% にはまだ届かない。目標の見直しか予備の手段の採否は、上の人の判断（2026-12-09）のとおり、PR-4 の実測をもとに判断する。
-   **AC-08 起動の内訳（BASE `e1feb2d5` と AFTER `c8a92530`）:**

| ファイル | 側 | 末端数 | 総起動 (wrapper) | 1 ケースあたり | コマンド別内訳 | 起動元 (trace の区分 パッケージ:数) |
|---|---|---:|---:|---:|---|---|
| `cmd/fixprguard/main_test.go` | BASE | 242 | 1871 | 7.7 | git:1869, env:2 | test cmd/fixprguard:214・tool internal/fixprguard:1656 |
| `cmd/fixprguard/main_test.go` | AFTER | 242 | 1871 | 7.7 | git:1869, env:2 | test cmd/fixprguard:211・tool internal/fixprguard:1655 |
| `internal/coveragecompare/run_test.go` | BASE | 41 | 1363 | 33.2 | git:1363 | shared internal/snapshottest:5・test internal/coveragecompare:314・tool internal/coveragecompare:1110 |
| `internal/coveragecompare/run_test.go` | AFTER | 41 | 1363 | 33.2 | git:1363 | shared internal/snapshottest:5・test internal/coveragecompare:312・tool internal/coveragecompare:1107 |
| `internal/devguard/deadcode_test.go` | BASE | 23 | 149 | 6.5 | cat:42, go:31, mktemp:31, make:19, rm:16, deadcode:10 | test internal/devguard:24 |
| `internal/devguard/deadcode_test.go` | AFTER | 23 | 149 | 6.5 | cat:42, go:31, mktemp:31, make:19, rm:16, deadcode:10 | test internal/devguard:24 |
| `internal/devscripts/decide_launcher_test.go` | BASE | 23 | 1790 | 77.8 | git:664, env:496, mkdir:336, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1 | shared internal/snapshottest:9・test internal/devscripts:215・test internal/godepstest:4 |
| `internal/devscripts/decide_launcher_test.go` | AFTER | 23 | 1816 | 79.0 | git:665, env:508, mkdir:348, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1, sleep:1 | shared internal/snapshottest:9・test internal/devscripts:215・test internal/godepstest:4 |
| `internal/devscripts/high_review_decision_test.go` | BASE | 44 | 900 | 20.5 | git:900 | shared internal/snapshottest:115・test internal/devscripts:80・tool internal/decide:714 |
| `internal/devscripts/high_review_decision_test.go` | AFTER | 44 | 551 | 12.5 | git:551 | shared internal/snapshottest:115・test internal/devscripts:80・tool internal/decide:356 |
| `internal/devscripts/review_records_test.go` | BASE | 343 | 10824 | 31.6 | git:10818, tr:4, true:2 | shared internal/snapshottest:1241・test internal/devscripts:786・tool internal/decide:8824 |
| `internal/devscripts/review_records_test.go` | AFTER | 347 | 7915 | 22.8 | git:7909, tr:4, true:2 | shared internal/snapshottest:1241・test internal/devscripts:787・tool internal/decide:5899 |
| `internal/fixprguard/gitstate_test.go` | BASE | 93 | 1244 | 13.4 | git:1244 | test internal/fixprguard:113・tool internal/fixprguard:1127 |
| `internal/fixprguard/gitstate_test.go` | AFTER | 93 | 1244 | 13.4 | git:1244 | test internal/fixprguard:110・tool internal/fixprguard:1128 |
| `internal/fixprguard/worktree_flow_test.go` | BASE | 56 | 4118 | 73.5 | git:4096, sed:22 | test internal/fixprguard:173・tool internal/fixprguard:3953 |
| `internal/fixprguard/worktree_flow_test.go` | AFTER | 56 | 4118 | 73.5 | git:4096, sed:22 | test internal/fixprguard:171・tool internal/fixprguard:3941 |
| `internal/fixprroute/fixprroute_test.go` | BASE | 69 | 443 | 6.4 | git:443 | shared internal/snapshottest:3・test internal/fixprroute:201・tool internal/fixprroute:239 |
| `internal/fixprroute/fixprroute_test.go` | AFTER | 69 | 443 | 6.4 | git:443 | shared internal/snapshottest:3・test internal/fixprroute:202・tool internal/fixprroute:239 |
| `internal/mergepr/mergemain_test.go` | BASE | 95 | 3711 | 39.1 | git:3711 | shared internal/snapshottest:136・test internal/mergepr:519・tool internal/mergepr:3089 |
| `internal/mergepr/mergemain_test.go` | AFTER | 95 | 3711 | 39.1 | git:3711 | shared internal/snapshottest:138・test internal/mergepr:521・tool internal/mergepr:3078 |
| `internal/testsplit/boundary_test.go` | BASE | 5 | 304 | 60.8 | git:200, go:104 | test internal/godepstest:1・test internal/testsplit:7・tool internal/testsplit:98 |
| `internal/testsplit/boundary_test.go` | AFTER | 5 | 304 | 60.8 | git:200, go:104 | test internal/godepstest:1・test internal/testsplit:7・tool internal/testsplit:98 |

-   **AC-08 の読み:** 上の 2 つの計測と同じく、減ったのは `decide` を走らせる 2 ファイルの、ツールの側の起動だけである（`review_records_test.go` は tool 8,824 → 5,899、`high_review_decision_test.go` は 714 → 356）。ほかのファイルの差は数件で、`decide_launcher_test.go` の総起動の差（+26）は上の計測と同じく起動スクリプトの中のコマンド（`env`・`mkdir`）である。

#### `-race` なしの計測（PR-2〜PR-4、F-002・AC-06〜AC-09、1.3.4）

-   **測り直した理由:** 1.3.4 の決定 1 のとおり、F-002 の割合を `-race` なしに統一した。PR-2・PR-3 は、それぞれのマージのコミットの親（BASE）とマージのコミット（AFTER）で、PR-4 は取り込んだ後の merge-base（BASE）と PR-4 のテストとツールの変更をすべて含むコミット（AFTER）で測った。上の `-race` 付きの記録（PR-2・PR-3）は、経緯として残す。
-   **比べる組:**
    -   **PR-2:** BASE `58841c27c7e5ae60935c4a8ae05385c9b22711dc` → AFTER `0804d698353a1ca01ab4653df3571ea632b131dc`（PR-2 のマージのコミット）
    -   **PR-3:** BASE `5d59ec1f8c2bd2a5a5aa8c9671917737f1d5e6fe` → AFTER `1612f2f5c356b5cb85df13dc1d4579f3db147cff`（PR-3 のマージのコミット）
    -   **PR-4:** BASE `d764424f18cdfcd34abf894b5b11dc4d986de6c6`（`origin/main` を取り込んだ後の merge-base）→ AFTER `55a1dd8d2dbad87e6becd5fec8d23a96053a4d69`（その取り込みのコミット。PR-4 のテストとツールの変更をすべて含み、後のコミットはタスクのディレクトリの下だけを変える）
-   **計測の道具:** `measure.sh` は `-race` を外した版（コミット `90961ad17b5821cbadcfe3f45ff773b7981db74e`、壊し確認は 7.5 の 2026-12-14 の記録）。`f002` は作業ツリーで各コミットを取り出して測り、`overall` は作業ツリーの外のクローン（`git clone --no-hardlinks` を BASE か AFTER に取り出したもの）を `MEASURE_WORKTREE_ROOT` に渡し、同じ版の `measure.sh` の写しで測った。
-   **計測前の確認:** 2026-12-14 に人が機械を空けたことを確かめてから走らせた。初めの試み（04:00〜05:39）は、ほかの処理で 1 分の負荷平均が 600 秒の間 4.0 を超えたままになり、どの計測も `measure.sh` が `FAIL` で止めた（値は出ていない）。負荷が 4.0 以下に下がってから（06:23）、すべてを初めから走らせ直した。下の値は、その走らせ直しのものである。各回の前の負荷平均は 4.0 以下だった（`f002` の各行の最後の列）。
-   **対象の関数:** 11 ファイル・153 関数（上の PR-3 の計測と同じ 11 ファイルから、F-002 の規則で除いた関数を除く）。3 つの組の 6 つのコミットのどれでも、同じ 153 関数になることを確かめた。除いた関数は、`TestMergemainMergeIgnoresRerere`・`TestReviewRecordsCliAttempts`・`TestReviewRecordsCrossCheckFixes`・`TestFinishBuildCheckFenceFailure` と、0158 が `cmd/fixprguard/main_test.go` に足した `TestUsageDiagnosticDetail`（BASE の一部にない）である。0151 が消した 9 関数は、どのコミットにもない。どの関数もどの巡でも `pass` で終わった。
-   **条件の注記:** 組の間で、`main` に入ったほかの変更が対象のファイルの値を変えた。例えば、PR-4 の組だけが、0156（`ab854db6`）が `internal/fixprguard` のテストに入れた `debug.SetGCPercent(10)` を含む。また、`cmd/fixprguard/main_test.go` は PR-2 の組で約 9.8、PR-3 の組で約 14.3 コア秒で、その間に `main` に入ったツールとテストの変更（0154・0155 など）による。割合は組の中の BASE と AFTER の比なので、組の間の違いは割合を損なわない。
-   **計測コマンド（`F`=`/private/tmp/claude-501/s/930605043145/scratchpad/funcs153.tsv`）:**
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh f002 /private/tmp/claude-501/s/930605043145/scratchpad/m-pr2 isseis/0141-test-spawn-reduction-07 58841c27c7e5ae60935c4a8ae05385c9b22711dc 0804d698353a1ca01ab4653df3571ea632b131dc 3 $F $F`
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh f002 /private/tmp/claude-501/s/930605043145/scratchpad/m-pr3 isseis/0141-test-spawn-reduction-07 5d59ec1f8c2bd2a5a5aa8c9671917737f1d5e6fe 1612f2f5c356b5cb85df13dc1d4579f3db147cff 3 $F $F`
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh f002 /private/tmp/claude-501/s/930605043145/scratchpad/m-pr4 isseis/0141-test-spawn-reduction-07 d764424f18cdfcd34abf894b5b11dc4d986de6c6 55a1dd8d2dbad87e6becd5fec8d23a96053a4d69 3 $F $F`
    -   `bash docs/tasks/0141_test_spawn_reduction/_checks/measure.sh spawns-pair /private/tmp/claude-501/s/930605043145/scratchpad/m-pr4s isseis/0141-test-spawn-reduction-07 d764424f18cdfcd34abf894b5b11dc4d986de6c6 55a1dd8d2dbad87e6becd5fec8d23a96053a4d69 $F $F`
    -   `MEASURE_WORKTREE_ROOT=<BASE か AFTER のクローン> MEASURE_HELPER_COMMIT=90961ad17b5821cbadcfe3f45ff773b7981db74e bash <measure.sh の写し> overall <出力> 1`（BASE と AFTER に 1 回ずつ）

##### PR-2（`-race` なし）

```text
== environment ==
commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
helper-commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
os: Darwin 27.2.0 arm64 27.2.1
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.54.0 (Apple Git-157)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 3.99 15.41 14.47 }
branch: isseis/0141-test-spawn-reduction-07
base: 58841c27c7e5ae60935c4a8ae05385c9b22711dc
after: 0804d698353a1ca01ab4653df3571ea632b131dc
rounds: 3
...
median	cmd/fixprguard/main_test.go	base=9.81 ( 9.90 9.56 9.81)	after=9.75 ( 9.75 9.65 9.85)
median	internal/coveragecompare/run_test.go	base=18.04 ( 18.40 17.91 18.04)	after=15.01 ( 15.24 14.83 15.01)
median	internal/devguard/deadcode_test.go	base=14.67 ( 14.68 14.67 14.57)	after=14.45 ( 14.45 14.69 14.09)
median	internal/devscripts/decide_launcher_test.go	base=84.19 ( 84.19 84.48 83.30)	after=61.33 ( 61.33 61.07 61.74)
median	internal/devscripts/high_review_decision_test.go	base=10.59 ( 10.59 10.65 10.39)	after=9.33 ( 9.44 9.26 9.33)
median	internal/devscripts/review_records_test.go	base=128.53 ( 128.89 128.53 127.61)	after=116.28 ( 116.30 116.25 116.28)
median	internal/fixprguard/gitstate_test.go	base=10.93 ( 10.95 10.93 10.77)	after=10.89 ( 10.89 10.79 10.97)
median	internal/fixprguard/worktree_flow_test.go	base=29.47 ( 29.47 30.13 28.85)	after=29.58 ( 29.72 29.58 29.56)
median	internal/fixprroute/fixprroute_test.go	base=10.18 ( 10.24 10.18 10.07)	after=5.95 ( 6.02 5.93 5.95)
median	internal/mergepr/mergemain_test.go	base=33.41 ( 33.57 32.93 33.41)	after=32.32 ( 33.01 32.32 32.22)
median	internal/testsplit/boundary_test.go	base=18.11 ( 18.11 18.15 18.10)	after=18.30 ( 18.21 18.30 18.33)
summary	base_sum=367.93	after_sum=323.19	ratio=0.8784 (87.84%)
```

| ファイル | BASE 3 回 (user+sys) | BASE 中央値 | AFTER 3 回 (user+sys) | AFTER 中央値 | 差分 (コア秒) |
|---|---:|---:|---:|---:|---:|
| `cmd/fixprguard/main_test.go` | 9.90 / 9.56 / 9.81 | 9.81 | 9.75 / 9.65 / 9.85 | 9.75 | -0.06 |
| `internal/coveragecompare/run_test.go` | 18.40 / 17.91 / 18.04 | 18.04 | 15.24 / 14.83 / 15.01 | 15.01 | -3.03 |
| `internal/devguard/deadcode_test.go` | 14.68 / 14.67 / 14.57 | 14.67 | 14.45 / 14.69 / 14.09 | 14.45 | -0.22 |
| `internal/devscripts/decide_launcher_test.go` | 84.19 / 84.48 / 83.30 | 84.19 | 61.33 / 61.07 / 61.74 | 61.33 | -22.86 |
| `internal/devscripts/high_review_decision_test.go` | 10.59 / 10.65 / 10.39 | 10.59 | 9.44 / 9.26 / 9.33 | 9.33 | -1.26 |
| `internal/devscripts/review_records_test.go` | 128.89 / 128.53 / 127.61 | 128.53 | 116.30 / 116.25 / 116.28 | 116.28 | -12.25 |
| `internal/fixprguard/gitstate_test.go` | 10.95 / 10.93 / 10.77 | 10.93 | 10.89 / 10.79 / 10.97 | 10.89 | -0.04 |
| `internal/fixprguard/worktree_flow_test.go` | 29.47 / 30.13 / 28.85 | 29.47 | 29.72 / 29.58 / 29.56 | 29.58 | +0.11 |
| `internal/fixprroute/fixprroute_test.go` | 10.24 / 10.18 / 10.07 | 10.18 | 6.02 / 5.93 / 5.95 | 5.95 | -4.23 |
| `internal/mergepr/mergemain_test.go` | 33.57 / 32.93 / 33.41 | 33.41 | 33.01 / 32.32 / 32.22 | 32.32 | -1.09 |
| `internal/testsplit/boundary_test.go` | 18.11 / 18.15 / 18.10 | 18.11 | 18.21 / 18.30 / 18.33 | 18.30 | +0.19 |
| **合計** | | **367.93** | | **323.19** | **-44.74** |

-   **PR-2 の割合:** `323.19 / 367.93 = 0.8784`（**87.84%**）。`-race` 付きの値（88.06%）とほぼ同じである。

##### PR-3（`-race` なし）

```text
== environment ==
commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
helper-commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
os: Darwin 27.2.0 arm64 27.2.1
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.54.0 (Apple Git-157)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 3.42 4.64 6.97 }
branch: isseis/0141-test-spawn-reduction-07
base: 5d59ec1f8c2bd2a5a5aa8c9671917737f1d5e6fe
after: 1612f2f5c356b5cb85df13dc1d4579f3db147cff
rounds: 3
...
median	cmd/fixprguard/main_test.go	base=14.34 ( 14.32 14.47 14.34)	after=14.32 ( 14.32 14.19 14.36)
median	internal/coveragecompare/run_test.go	base=14.70 ( 14.64 14.82 14.70)	after=14.96 ( 15.29 14.64 14.96)
median	internal/devguard/deadcode_test.go	base=14.53 ( 14.53 14.71 14.11)	after=14.51 ( 14.55 14.51 14.15)
median	internal/devscripts/decide_launcher_test.go	base=61.65 ( 60.97 61.65 62.34)	after=61.48 ( 61.74 61.28 61.48)
median	internal/devscripts/high_review_decision_test.go	base=9.27 ( 9.27 9.28 9.17)	after=6.70 ( 6.70 6.79 6.52)
median	internal/devscripts/review_records_test.go	base=116.85 ( 116.85 117.67 115.96)	after=94.87 ( 94.87 94.47 95.58)
median	internal/fixprguard/gitstate_test.go	base=10.81 ( 10.79 10.81 10.89)	after=10.70 ( 10.70 10.93 10.68)
median	internal/fixprguard/worktree_flow_test.go	base=30.66 ( 30.76 30.66 30.18)	after=30.80 ( 31.15 30.80 30.75)
median	internal/fixprroute/fixprroute_test.go	base=5.97 ( 5.91 6.00 5.97)	after=5.97 ( 5.92 5.97 5.97)
median	internal/mergepr/mergemain_test.go	base=33.22 ( 32.70 33.32 33.22)	after=32.89 ( 33.03 32.89 32.74)
median	internal/testsplit/boundary_test.go	base=18.47 ( 18.47 18.48 18.39)	after=18.50 ( 18.52 18.50 18.42)
summary	base_sum=330.47	after_sum=305.70	ratio=0.9250 (92.50%)
```

| ファイル | BASE 3 回 (user+sys) | BASE 中央値 | AFTER 3 回 (user+sys) | AFTER 中央値 | 差分 (コア秒) |
|---|---:|---:|---:|---:|---:|
| `cmd/fixprguard/main_test.go` | 14.32 / 14.47 / 14.34 | 14.34 | 14.32 / 14.19 / 14.36 | 14.32 | -0.02 |
| `internal/coveragecompare/run_test.go` | 14.64 / 14.82 / 14.70 | 14.70 | 15.29 / 14.64 / 14.96 | 14.96 | +0.26 |
| `internal/devguard/deadcode_test.go` | 14.53 / 14.71 / 14.11 | 14.53 | 14.55 / 14.51 / 14.15 | 14.51 | -0.02 |
| `internal/devscripts/decide_launcher_test.go` | 60.97 / 61.65 / 62.34 | 61.65 | 61.74 / 61.28 / 61.48 | 61.48 | -0.17 |
| `internal/devscripts/high_review_decision_test.go` | 9.27 / 9.28 / 9.17 | 9.27 | 6.70 / 6.79 / 6.52 | 6.70 | -2.57 |
| `internal/devscripts/review_records_test.go` | 116.85 / 117.67 / 115.96 | 116.85 | 94.87 / 94.47 / 95.58 | 94.87 | -21.98 |
| `internal/fixprguard/gitstate_test.go` | 10.79 / 10.81 / 10.89 | 10.81 | 10.70 / 10.93 / 10.68 | 10.70 | -0.11 |
| `internal/fixprguard/worktree_flow_test.go` | 30.76 / 30.66 / 30.18 | 30.66 | 31.15 / 30.80 / 30.75 | 30.80 | +0.14 |
| `internal/fixprroute/fixprroute_test.go` | 5.91 / 6.00 / 5.97 | 5.97 | 5.92 / 5.97 / 5.97 | 5.97 | +0.00 |
| `internal/mergepr/mergemain_test.go` | 32.70 / 33.32 / 33.22 | 33.22 | 33.03 / 32.89 / 32.74 | 32.89 | -0.33 |
| `internal/testsplit/boundary_test.go` | 18.47 / 18.48 / 18.39 | 18.47 | 18.52 / 18.50 / 18.42 | 18.50 | +0.03 |
| **合計** | | **330.47** | | **305.70** | **-24.77** |

-   **PR-3 の割合:** `305.70 / 330.47 = 0.9250`（**92.50%**）。

##### PR-4（`-race` なし）

```text
== environment ==
commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
helper-commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
os: Darwin 27.2.0 arm64 27.2.1
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.54.0 (Apple Git-157)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 4.09 4.42 5.15 }
branch: isseis/0141-test-spawn-reduction-07
base: d764424f18cdfcd34abf894b5b11dc4d986de6c6
after: 55a1dd8d2dbad87e6becd5fec8d23a96053a4d69
rounds: 3
...
median	cmd/fixprguard/main_test.go	base=14.42 ( 14.37 14.42 14.42)	after=12.66 ( 12.71 12.66 12.57)
median	internal/coveragecompare/run_test.go	base=15.13 ( 15.13 15.02 15.41)	after=15.09 ( 14.85 15.09 15.21)
median	internal/devguard/deadcode_test.go	base=14.54 ( 14.39 14.72 14.54)	after=14.67 ( 14.43 14.67 14.80)
median	internal/devscripts/decide_launcher_test.go	base=62.19 ( 62.19 62.33 61.53)	after=62.21 ( 62.48 62.21 61.54)
median	internal/devscripts/high_review_decision_test.go	base=6.73 ( 6.73 6.77 6.68)	after=6.79 ( 6.79 6.79 6.85)
median	internal/devscripts/review_records_test.go	base=95.74 ( 95.80 95.72 95.74)	after=95.91 ( 96.61 95.91 94.88)
median	internal/fixprguard/gitstate_test.go	base=11.04 ( 11.13 11.04 10.98)	after=9.51 ( 9.55 9.51 9.45)
median	internal/fixprguard/worktree_flow_test.go	base=30.92 ( 30.85 31.12 30.92)	after=26.79 ( 27.01 26.79 26.69)
median	internal/fixprroute/fixprroute_test.go	base=5.98 ( 5.97 6.01 5.98)	after=5.94 ( 6.01 5.94 5.94)
median	internal/mergepr/mergemain_test.go	base=33.16 ( 33.36 33.16 32.91)	after=33.40 ( 32.84 33.40 33.57)
median	internal/testsplit/boundary_test.go	base=18.56 ( 18.50 18.56 18.63)	after=18.51 ( 18.51 18.42 18.58)
summary	base_sum=308.41	after_sum=301.48	ratio=0.9775 (97.75%)
```

| ファイル | BASE 3 回 (user+sys) | BASE 中央値 | AFTER 3 回 (user+sys) | AFTER 中央値 | 差分 (コア秒) |
|---|---:|---:|---:|---:|---:|
| `cmd/fixprguard/main_test.go` | 14.37 / 14.42 / 14.42 | 14.42 | 12.71 / 12.66 / 12.57 | 12.66 | -1.76 |
| `internal/coveragecompare/run_test.go` | 15.13 / 15.02 / 15.41 | 15.13 | 14.85 / 15.09 / 15.21 | 15.09 | -0.04 |
| `internal/devguard/deadcode_test.go` | 14.39 / 14.72 / 14.54 | 14.54 | 14.43 / 14.67 / 14.80 | 14.67 | +0.13 |
| `internal/devscripts/decide_launcher_test.go` | 62.19 / 62.33 / 61.53 | 62.19 | 62.48 / 62.21 / 61.54 | 62.21 | +0.02 |
| `internal/devscripts/high_review_decision_test.go` | 6.73 / 6.77 / 6.68 | 6.73 | 6.79 / 6.79 / 6.85 | 6.79 | +0.06 |
| `internal/devscripts/review_records_test.go` | 95.80 / 95.72 / 95.74 | 95.74 | 96.61 / 95.91 / 94.88 | 95.91 | +0.17 |
| `internal/fixprguard/gitstate_test.go` | 11.13 / 11.04 / 10.98 | 11.04 | 9.55 / 9.51 / 9.45 | 9.51 | -1.53 |
| `internal/fixprguard/worktree_flow_test.go` | 30.85 / 31.12 / 30.92 | 30.92 | 27.01 / 26.79 / 26.69 | 26.79 | -4.13 |
| `internal/fixprroute/fixprroute_test.go` | 5.97 / 6.01 / 5.98 | 5.98 | 6.01 / 5.94 / 5.94 | 5.94 | -0.04 |
| `internal/mergepr/mergemain_test.go` | 33.36 / 33.16 / 32.91 | 33.16 | 32.84 / 33.40 / 33.57 | 33.40 | +0.24 |
| `internal/testsplit/boundary_test.go` | 18.50 / 18.56 / 18.63 | 18.56 | 18.51 / 18.42 / 18.58 | 18.51 | -0.05 |
| **合計** | | **308.41** | | **301.48** | **-6.93** |

-   **PR-4 の割合:** `301.48 / 308.41 = 0.9775`（**97.75%**）。減ったのは、push 先を読む `git config --get` を消した `fixprguard` の 3 ファイル（`worktree_flow_test.go` -4.13、`cmd/fixprguard/main_test.go` -1.76、`gitstate_test.go` -1.53）である。見込み（約 -13 コア秒）より小さいのは、見込みが `-race` 付きの起動 1 回あたりの CPU で見積もったためと読む（`-race` は git の子プロセスを膨らませないが、見込みの単価はテストのプロセスの CPU を含んでいた）。

##### このタスクの割合（AC-06）

-   **積:** `0.8784 × 0.9250 × 0.9775 = 0.7942`（**約 79.4%**）。目標の 75% に届かなかった。
-   **人の判断（2026-12-14）:** ステップ 4-5 のとおり PR を作る前に諮った。人は、実測を受け入れて目標を 80% にし、予備の手段（`testsplit` の `go list` をまとめる、約 -10 コア秒。足しても見込みは約 76.8%）を足さないと決めた（1.3.4 の決定 2）。80% 以下なので、AC-06 を満たす。

##### PR-4 の起動の内訳（AC-08、BASE `d764424f` と AFTER `55a1dd8d`）

| ファイル | 側 | 末端数 | 総起動 (wrapper) | 1 ケースあたり | コマンド別内訳 | 起動元 (trace の区分 パッケージ:数) |
|---|---|---:|---:|---:|---|---|
| `cmd/fixprguard/main_test.go` | BASE | 244 | 1871 | 7.7 | git:1869, env:2 | test cmd/fixprguard:211・tool internal/fixprguard:1649 |
| `cmd/fixprguard/main_test.go` | AFTER | 244 | 1538 | 6.3 | git:1536, env:2 | test cmd/fixprguard:211・tool internal/fixprguard:1316 |
| `internal/coveragecompare/run_test.go` | BASE | 41 | 1363 | 33.2 | git:1363 | shared internal/snapshottest:5・test internal/coveragecompare:313・tool internal/coveragecompare:1105 |
| `internal/coveragecompare/run_test.go` | AFTER | 41 | 1363 | 33.2 | git:1363 | shared internal/snapshottest:5・test internal/coveragecompare:314・tool internal/coveragecompare:1106 |
| `internal/devguard/deadcode_test.go` | BASE | 23 | 149 | 6.5 | cat:42, mktemp:31, go:31, make:19, rm:16, deadcode:10 | test internal/devguard:24 |
| `internal/devguard/deadcode_test.go` | AFTER | 23 | 149 | 6.5 | cat:42, mktemp:31, go:31, make:19, rm:16, deadcode:10 | test internal/devguard:24 |
| `internal/devscripts/decide_launcher_test.go` | BASE | 23 | 1816 | 79.0 | git:665, env:508, mkdir:348, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1, sleep:1 | shared internal/snapshottest:9・test internal/devscripts:215・test internal/godepstest:5 |
| `internal/devscripts/decide_launcher_test.go` | AFTER | 23 | 1815 | 78.9 | git:665, env:508, mkdir:348, rm:83, ls:57, bash:38, id:28, mktemp:28, touch:27, go:25, cat:4, find:3, chmod:1 | shared internal/snapshottest:9・test internal/devscripts:215・test internal/godepstest:4 |
| `internal/devscripts/high_review_decision_test.go` | BASE | 44 | 551 | 12.5 | git:551 | shared internal/snapshottest:115・test internal/devscripts:80・tool internal/decide:357 |
| `internal/devscripts/high_review_decision_test.go` | AFTER | 44 | 551 | 12.5 | git:551 | shared internal/snapshottest:115・test internal/devscripts:80・tool internal/decide:358 |
| `internal/devscripts/review_records_test.go` | BASE | 347 | 7915 | 22.8 | git:7909, tr:4, true:2 | shared internal/snapshottest:1239・test internal/devscripts:786・tool internal/decide:5892 |
| `internal/devscripts/review_records_test.go` | AFTER | 347 | 7915 | 22.8 | git:7909, tr:4, true:2 | shared internal/snapshottest:1238・test internal/devscripts:786・tool internal/decide:5887 |
| `internal/fixprguard/gitstate_test.go` | BASE | 93 | 1244 | 13.4 | git:1244 | test internal/fixprguard:111・tool internal/fixprguard:1125 |
| `internal/fixprguard/gitstate_test.go` | AFTER | 93 | 968 | 10.4 | git:968 | test internal/fixprguard:112・tool internal/fixprguard:852 |
| `internal/fixprguard/worktree_flow_test.go` | BASE | 56 | 4122 | 73.6 | git:4096, sed:26 | test internal/fixprguard:171・tool internal/fixprguard:3947 |
| `internal/fixprguard/worktree_flow_test.go` | AFTER | 56 | 3374 | 60.2 | git:3352, sed:22 | test internal/fixprguard:173・tool internal/fixprguard:3187 |
| `internal/fixprroute/fixprroute_test.go` | BASE | 69 | 443 | 6.4 | git:443 | shared internal/snapshottest:3・test internal/fixprroute:201・tool internal/fixprroute:239 |
| `internal/fixprroute/fixprroute_test.go` | AFTER | 69 | 443 | 6.4 | git:443 | shared internal/snapshottest:3・test internal/fixprroute:201・tool internal/fixprroute:239 |
| `internal/mergepr/mergemain_test.go` | BASE | 95 | 3711 | 39.1 | git:3711 | shared internal/snapshottest:136・test internal/mergepr:519・tool internal/mergepr:3064 |
| `internal/mergepr/mergemain_test.go` | AFTER | 95 | 3711 | 39.1 | git:3711 | shared internal/snapshottest:136・test internal/mergepr:520・tool internal/mergepr:3063 |
| `internal/testsplit/boundary_test.go` | BASE | 5 | 304 | 60.8 | git:200, go:104 | test internal/godepstest:1・test internal/testsplit:8・tool internal/testsplit:98 |
| `internal/testsplit/boundary_test.go` | AFTER | 5 | 304 | 60.8 | git:200, go:104 | test internal/godepstest:1・test internal/testsplit:7・tool internal/testsplit:98 |

-   **AC-08 の読み:** 減ったのは `fixprguard` の 3 ファイルの、ツールの側の `git config` だけである（`cmd/fixprguard/main_test.go` 499 → 166、`gitstate_test.go` 433 → 157、`worktree_flow_test.go` 1,106 → 362。計 1,353 回減）。見込み（約 1,300 回）と合う。`mergemain_test.go` の `git config`（340）は `mergepr` の読み取りで、変わらない。ほかのファイルの差は数件で、上の計測と同じく、並列のテストの順序や起動スクリプトの中のコマンドによる。

-   **AC-09 CI の記録（PR-4）:** PR を作った後に足す。

##### 全体の CPU 時間（H-05、`-race` なし）

```text
== BASE ==
== environment ==
commit: d764424f18cdfcd34abf894b5b11dc4d986de6c6
helper-commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
os: Darwin 27.2.0 arm64 27.2.1
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.54.0 (Apple Git-157)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 4.13 4.53 4.65 }
load before round 1: 3.91
overall	1	318.64	482.64	d764424f18cdfcd34abf894b5b11dc4d986de6c6
== AFTER ==
== environment ==
commit: 55a1dd8d2dbad87e6becd5fec8d23a96053a4d69
helper-commit: 90961ad17b5821cbadcfe3f45ff773b7981db74e
os: Darwin 27.2.0 arm64 27.2.1
cpu: Apple M3 Pro cores=12
go: go version go1.27.1 darwin/arm64
path-git: /Library/Developer/CommandLineTools/usr/bin/git git version 2.54.0 (Apple Git-157)
path-bash: /opt/homebrew/bin/bash 5.3.15(1)-release
bin-bash: /bin/bash 3.2.57(1)-release
GOMAXPROCS: unset
load: { 28.85 15.41 9.02 }
load before round 1: 3.79
overall	1	308.83	460.83	55a1dd8d2dbad87e6becd5fec8d23a96053a4d69
```

-   **値:** 列は回、user、sys（コア秒）、コミットである。BASE は `318.64 + 482.64 = 801.28`、AFTER は `308.83 + 460.83 = 769.66` コア秒で、約 31.6 コア秒（約 3.9%）減った。
-   **注記:** 1 回ずつの計測なので、ぶれを含む。AFTER の始めの前には、ほかの処理で負荷平均が 28.85 まで上がり、`measure.sh` が 3.79 に下がるまで待ってから測った。全体の CPU 時間は目標にしない（要件書 2.3）。

### 7.2. 名前の集まりの記録（AC-10・AC-14・AC-15）

#### PR-2（BASE `8f0cdaf6f66dba995037d58c42c0e9469cdf40c2` → AFTER `bd2475971369dce046b654533c4018f1b94c26c9`）

-   **走らせたパッケージの算出（AC-10 の 4 区分、ステップ 1-2）:**
    1.  **対象のテストのパッケージ（8）:** 設計書 2.1 の選定 13 ファイルから本タスク外で削除された `internal/devscripts/cross_check_state_docs_test.go`（#1341）を除いた 12 ファイルが属する 8 パッケージ。
        -   算出コマンド: `go list -tags test -f '{{.ImportPath}}' ./cmd/fixprguard ./internal/coveragecompare ./internal/devguard ./internal/devscripts ./internal/fixprguard ./internal/fixprroute ./internal/mergepr ./internal/testsplit`
        -   結果（8）: `cmd/fixprguard`・`internal/coveragecompare`・`internal/devguard`・`internal/devscripts`・`internal/fixprguard`・`internal/fixprroute`・`internal/mergepr`・`internal/testsplit`
    2.  **変えた補助の関数を使うテストのパッケージ:** PR-2 が新設・変更したパッケージ横断の補助は `internal/fastimporttest` のみ（各パッケージ内の `test_helpers*.go`・`*_test.go` の変更はいずれも非公開補助で、呼び出し元は自パッケージ内に閉じる）。
        -   算出コマンド: `go list -tags test -f '{{.ImportPath}} {{.Imports}} {{.TestImports}} {{.XTestImports}}' ./... | grep -E 'github\.com/isseis/yt2column/internal/fastimporttest([ \]])' | awk '{print $1}' | sort -u`
        -   結果（`bd247597` 時点の 6 パッケージ。すべて区分 1 に含まれる）: `cmd/fixprguard`・`internal/coveragecompare`・`internal/devscripts`・`internal/fixprguard`・`internal/fixprroute`・`internal/mergepr`（なお `origin/main` `3f36e81b` を取り込んだ `af1cfc75` 以降は、`cmd/fixprguard`・`internal/fixprguard` を除いた 4 パッケージ）
    3.  **PR-2 がテストを変えたパッケージ（BASE 存在分、7）:** BASE〜AFTER 間で `.go` ファイルに差分があり、BASE に存在するパッケージ。
        -   算出コマンド: `git diff --name-only 8f0cdaf6f66dba995037d58c42c0e9469cdf40c2..bd2475971369dce046b654533c4018f1b94c26c9 -- '*.go' | xargs -n1 dirname | sort -u | while read -r d; do git cat-file -e "8f0cdaf6f66dba995037d58c42c0e9469cdf40c2:$d" 2>/dev/null && printf './%s\n' "$d"; done | xargs go list -tags test -f '{{.ImportPath}}'`
        -   結果（7）: `cmd/fixprguard`・`internal/coveragecompare`・`internal/devscripts`・`internal/fixprguard`・`internal/fixprroute`・`internal/mergepr`・`internal/pipeline`（`pipeline_test.go` の `testOnlyPackageDirs` 更新。新規の `internal/fastimporttest` は BASE に存在せず比較対象外）
    4.  **PR-2 が変えたツールのパッケージに依るテストのパッケージ（0）:** PR-2 はツール・製品パッケージ（共有の `internal/cmdrunner`・`internal/gitstate` を含む）を変更していない。
        -   算出コマンド: `git diff --name-only 8f0cdaf6f66dba995037d58c42c0e9469cdf40c2..bd2475971369dce046b654533c4018f1b94c26c9 -- '*.go' | grep -Ev '_test\.go$|/test_helpers[^/]*\.go$|^internal/fastimporttest/'`（出力 0 行のため、依存探索の `go list` 対象なし）
    -   **4 区分の和集合（計 9 パッケージ）:** `./cmd/fixprguard`・`./internal/coveragecompare`・`./internal/devguard`・`./internal/devscripts`・`./internal/fixprguard`・`./internal/fixprroute`・`./internal/mergepr`・`./internal/pipeline`・`./internal/testsplit` を対象として `names.sh` を実行した。
-   **名前の対応（`--map`）:** なし（既存の最上位テスト関数の移動・分割・改名なし）。
-   **削ったケース（`--deleted`）:** なし。
-   **既存最上位テスト関数の下に足した名前（`--added`）:**
    -   `github.com/isseis/yt2column/internal/pipeline	TestFakesCarryBuildTag/../../internal/fastimporttest/fastimport.go`（理由: ステップ 2-1 で追加したテスト専用パッケージ `internal/fastimporttest` を `testOnlyPackageDirs` に登録したため、`TestFakesCarryBuildTag` が同ファイルの `//go:build test` 制約を検証するサブテストが増えた）
-   **新しく足した最上位テスト関数（AC-10 により BASE 比較対象外、新規ファイルに配置）:**
    -   `internal/fastimporttest/fastimport_test.go`: `TestWriteMatchesGit`・`TestWriteRejectsInvalidInputs`・`TestWriteResetRejectsInvalidInputs`・`TestReadMarksRejectsMalformedInput`・`TestWriteMarkZeroOmitsMarkLine`
    -   `internal/devscripts/fastimport_legacy_test.go`: `TestDevscriptsFastImportMatchesLegacy`
    -   `internal/devscripts/fixture_cache_test.go`: `TestGitFixtureRefCacheInvalidation`・`TestSharedSnapshotPreservesWorkTreeDirty`・`TestGitFixtureShadowStateInvalidation`
    -   `internal/fixprroute/fastimport_legacy_test.go`: `TestFixprrouteFastImportMatchesLegacy`
    -   `internal/fixprguard/fastimport_legacy_test.go`: `TestFixprguardFastImportMatchesLegacy`
    -   `cmd/fixprguard/fastimport_legacy_test.go`: `TestCmdFixprguardFastImportMatchesLegacy`
    -   `internal/coveragecompare/fastimport_legacy_test.go`: `TestCoveragecompareFastImportMatchesLegacy`
-   **`_checks/names.sh` の出力:**

```text
compared_top_funcs=539 base_pass=4099 base_skip=0
base: 8f0cdaf6f66dba995037d58c42c0e9469cdf40c2
after: bd2475971369dce046b654533c4018f1b94c26c9
packages: ./cmd/fixprguard ./internal/coveragecompare ./internal/devguard ./internal/devscripts ./internal/fixprguard ./internal/fixprroute ./internal/mergepr ./internal/pipeline ./internal/testsplit
names: PASS
```

#### PR-3（BASE `50e4e46e99de3e6294727ba1bc359d8df48d8de3` → AFTER `65a3dfd1eaad3763c823d086c8d9492f7b90e40e`）

-   **置き換え:** この比べは、下の「PR-3 の比べ直し」で置き換えた。AFTER の後のテストとツールの変更を含めるためである。
-   **走らせたパッケージの算出（AC-10 の 4 区分、ステップ 1-2）:**
    1.  **対象のテストのパッケージ（8）:** PR-2 と同じ 8 パッケージ（`cmd/fixprguard`・`internal/coveragecompare`・`internal/devguard`・`internal/devscripts`・`internal/fixprguard`・`internal/fixprroute`・`internal/mergepr`・`internal/testsplit`）。
    2.  **変えた補助の関数を使うテストのパッケージ（0）:** PR-3 は、パッケージをまたぐ補助を変えていない（`internal/decide/test_helpers.go` の変更は、このパッケージの中だけで使う）。
    3.  **PR-3 がテストを変えたパッケージ（3）:** `internal/cmdrunner`・`internal/decide`・`internal/devscripts`。
        -   算出コマンド: `git diff --name-only 50e4e46e..65a3dfd1 -- '*.go'` のディレクトリ。
    4.  **PR-3 が変えたツールのパッケージに依るテストのパッケージ（26）:** `internal/decide` か `internal/cmdrunner` に依るテストのパッケージ。
        -   算出コマンド: `go list -tags test -test -f '{{.ImportPath}} {{join .Deps " "}}' ./...` の出力から、依存に `internal/decide` か `internal/cmdrunner` を含むパッケージを選んだ。
    -   **4 区分の和集合（計 27 パッケージ）:** `./cmd/chief`・`./cmd/ciskip`・`./cmd/coveragecompare`・`./cmd/decide`・`./cmd/fixprguard`・`./cmd/iconpng`・`./cmd/mergepr`・`./cmd/numreserve`・`./cmd/testsplit`・`./internal/chief`・`./internal/chief/paneinput`・`./internal/ciskip`・`./internal/cmdrunner`・`./internal/cmdrunner/testutil`・`./internal/coveragecompare`・`./internal/decide`・`./internal/devguard`・`./internal/devscripts`・`./internal/fixprguard`・`./internal/fixprguard/fixprguardtest`・`./internal/fixprroute`・`./internal/ghci`・`./internal/gitmerge`・`./internal/iconpng`・`./internal/mergepr`・`./internal/numreserve`・`./internal/testsplit` を対象として `names.sh` を実行した。
-   **名前の対応（`--map`）:** なし。
-   **削ったケース（`--deleted`）:** なし。
-   **既存の最上位のテスト関数の下に足した名前（`--added`）:** ステップ 3-2 で `TestReviewRecordsCoverage` に足した 4 ケース。最初の実行（`--added` なし）は、この 4 つだけを `unlisted extra pass in AFTER` として `FAIL` した。
    -   `github.com/isseis/yt2column/internal/devscripts	TestReviewRecordsCoverage/HEAD_names_a_tree`
    -   `github.com/isseis/yt2column/internal/devscripts	TestReviewRecordsCoverage/HEAD_names_a_blob`
    -   `github.com/isseis/yt2column/internal/devscripts	TestReviewRecordsCoverage/HEAD_names_a_tag_of_a_commit`
    -   `github.com/isseis/yt2column/internal/devscripts	TestReviewRecordsCoverage/LAST_REVIEWED_names_a_tag_of_a_commit`
-   **新しく足した最上位のテスト関数（AC-10 により BASE との比べの外。新しいファイルに置いた）:**
    -   `internal/cmdrunner/stream_test.go`（ステップ 3-3）
    -   `internal/decide/object_read_guard_test.go`（ステップ 3-2 と、3-4 の前のテストだけのコミット）
    -   `internal/decide/object_batch_test.go`（ステップ 3-4）
    -   `internal/decide/memo_test.go`（ステップ 3-6）
-   **`_checks/names.sh` の出力:**

```text
compared_top_funcs=1437 base_pass=9147 base_skip=1
base: 50e4e46e99de3e6294727ba1bc359d8df48d8de3
after: 65a3dfd1eaad3763c823d086c8d9492f7b90e40e
packages: ./cmd/chief ./cmd/ciskip ./cmd/coveragecompare ./cmd/decide ./cmd/fixprguard ./cmd/iconpng ./cmd/mergepr ./cmd/numreserve ./cmd/testsplit ./internal/chief ./internal/chief/paneinput ./internal/ciskip ./internal/cmdrunner ./internal/cmdrunner/testutil ./internal/coveragecompare ./internal/decide ./internal/devguard ./internal/devscripts ./internal/fixprguard ./internal/fixprguard/fixprguardtest ./internal/fixprroute ./internal/ghci ./internal/gitmerge ./internal/iconpng ./internal/mergepr ./internal/numreserve ./internal/testsplit
names: PASS
```

#### PR-3 の比べ直し（BASE `8a503ebd1deaf332edeca6aad39c017d30b49fe2` → AFTER `d6ddfcbe636847562d725d7fa098ac812afeca1c`）

-   **置き換え:** この比べは、下の「PR-3 の 2 度めの比べ直し」で置き換えた。AFTER（`d6ddfcbe`）の後に、`internal/decide` のツールとテストを変えたコミットがあるためである。
-   **比べ直した理由:** 上の比べの AFTER（`65a3dfd1`）の後に、テストとツールを変えたコミット（`ba7989f6`・`2604cee3`・`02ad0025`・`6e5876a0`）と `origin/main` `8a503ebd` の取り込み（`3e3cfdd3`）がある。F-002 の BASE と AFTER に合わせて比べ直した。
-   **走らせたパッケージ:** 上と同じ 27 パッケージ。4 区分を `8a503ebd..d6ddfcbe` で算出し直しても、同じ集まりになった（PR-3 がテストを変えたパッケージは `internal/cmdrunner`・`internal/decide`・`internal/devscripts`）。
-   **`--map`・`--deleted`・`--added`:** 上と同じ（`--added` は、ステップ 3-2 の 4 ケース）。新しく足したテストのケース（`stream_test.go` と `object_batch_test.go` のもの）は、新しいファイルの最上位のテスト関数の下にあり、比べの外である。
-   **1 回めの実行:** AFTER の側の `TestWorktreeStateDeadline`（`internal/decide`。このタスクが変えていない `origin/main` のテスト）が、期限の切れる場所の違い（`part status` ではなく `part index`）で失敗し、`names: FAIL: go test failed for AFTER` で止まった。7.3 の 1 つめの範囲の 1 回めと同じ、機械の負荷による失敗である。同じ `--shared` のクローンで AFTER の側を走らせて、失敗したのがこのテストだけであることを確かめた。
-   **2 回めの実行（`_checks/names.sh` の出力）:**

```text
compared_top_funcs=1489 base_pass=9322 base_skip=1
base: 8a503ebd1deaf332edeca6aad39c017d30b49fe2
after: d6ddfcbe636847562d725d7fa098ac812afeca1c
packages: ./cmd/chief ./cmd/ciskip ./cmd/coveragecompare ./cmd/decide ./cmd/fixprguard ./cmd/iconpng ./cmd/mergepr ./cmd/numreserve ./cmd/testsplit ./internal/chief ./internal/chief/paneinput ./internal/ciskip ./internal/cmdrunner ./internal/cmdrunner/testutil ./internal/coveragecompare ./internal/decide ./internal/devguard ./internal/devscripts ./internal/fixprguard ./internal/fixprguard/fixprguardtest ./internal/fixprroute ./internal/ghci ./internal/gitmerge ./internal/iconpng ./internal/mergepr ./internal/numreserve ./internal/testsplit
names: PASS
```

#### PR-3 の 2 度めの比べ直し（BASE `e1feb2d5daaf189b8218c224f2e1f6b620bce110` → AFTER `c8a9253075ef416fe6387400c4a28d7fa7161932`）

-   **比べ直した理由:** 7.1 の「PR-3 の 2 度めの計測し直し」と同じく、上の比べの AFTER（`d6ddfcbe`）の後に `65049360` と `8d36814b` がツールとテストを変え、`origin/main` `e1feb2d5` も取り込んだ。F-002 の BASE と AFTER に合わせて比べ直した。
-   **走らせた場所:** 作業ツリーの外のクローン（7.1 の計測と同じもの）で `names.sh` を走らせた。`names.sh` は、そのクローンから `--shared` のクローンを作って BASE と AFTER を取り出す。
-   **走らせたパッケージ:** 上と同じ 27 パッケージ。4 区分を `e1feb2d5..c8a92530` で算出し直しても、同じ集まりになった（PR-3 がテストを変えたパッケージは `internal/cmdrunner`・`internal/decide`・`internal/devscripts`）。
-   **`--map`・`--deleted`・`--added`:** 上と同じ（`--added` は、ステップ 3-2 の 4 ケース）。
-   **1 回めの実行の欠け:** 1 回めの実行（`compared_top_funcs=1473 base_pass=9249 base_skip=1`、`names: PASS`）は、渡したパッケージの一覧から `./internal/fixprroute` が抜けていた（26 パッケージ）。PR-3 の merge gate のレビューで分かった。27 パッケージで走らせ直した結果が下である。
-   **`_checks/names.sh` の出力（27 パッケージで、作業ツリーで走らせ直した）:**

```text
compared_top_funcs=1491 base_pass=9335 base_skip=1
base: e1feb2d5daaf189b8218c224f2e1f6b620bce110
after: c8a9253075ef416fe6387400c4a28d7fa7161932
packages: ./cmd/chief ./cmd/ciskip ./cmd/coveragecompare ./cmd/decide ./cmd/fixprguard ./cmd/iconpng ./cmd/mergepr ./cmd/numreserve ./cmd/testsplit ./internal/chief ./internal/chief/paneinput ./internal/ciskip ./internal/cmdrunner ./internal/cmdrunner/testutil ./internal/coveragecompare ./internal/decide ./internal/devguard ./internal/devscripts ./internal/fixprguard ./internal/fixprguard/fixprguardtest ./internal/fixprroute ./internal/ghci ./internal/gitmerge ./internal/iconpng ./internal/mergepr ./internal/numreserve ./internal/testsplit
names: PASS
```


#### PR-4（BASE `d764424f18cdfcd34abf894b5b11dc4d986de6c6` → AFTER `90961ad17b5821cbadcfe3f45ff773b7981db74e`）

-   **比べた組:** BASE は `origin/main` を取り込んだ後の merge-base、AFTER は走らせた時点の HEAD である。AFTER は、F-002 の AFTER（`55a1dd8d`）とタスクのディレクトリの下だけが異なる。
-   **走らせたパッケージの算出（AC-10 の 4 区分、ステップ 1-2）:**
    1.  **対象のテストのパッケージ（8）:** PR-2 と同じ 8 パッケージ。
    2.  **変えた補助の関数を使うテストのパッケージ（0）:** PR-4 が変えた補助（`internal/gitstate/test_helpers.go`、`internal/fixprguard/test_helpers_git.go`）は、それぞれのパッケージの中だけで使う。
    3.  **PR-4 がテストを変えたパッケージ（2）:** `internal/fixprguard`・`internal/gitstate`（`git diff --name-only d764424f..HEAD -- '*.go'` のディレクトリ）。
    4.  **PR-4 が変えたツールのパッケージに依るテストのパッケージ（10）:** `go list -tags test -test -f '{{.ImportPath}} {{join .Deps " "}}' ./...` の出力から、依存に `internal/gitstate` か `internal/fixprguard` を含むパッケージを選んだ。
    -   **4 区分の和集合（計 14 パッケージ）:** 下の出力の `packages:` の行のとおり。
-   **名前の対応:** `--map`・`--deleted`・`--added` は渡していない（PR-4 はテストを移さず、消していない。足したテストはどれも BASE にない最上位の関数で、`names.sh` は BASE にない最上位の関数を比べない）。
-   **`_checks/names.sh` の結果（作業ツリーで走らせた）:** `FAIL`。`TestBatchClosedOnEveryPath`（`internal/decide`。このタスクが変えていない `origin/main` のテスト）の 11 のサブテストの名前が、BASE と AFTER で違った。名前の末尾に、そのテストが実行ごとに作る merge-base のコミットの ID の先頭 4 桁（`origin/main_<4 桁>`）が入るためである（例: `TestBatchClosedOnEveryPath/merge-gate_origin/main_318b`）。どちらの側にも 11 件ずつ欠けと余りが出て、ほかの違いはなかった。
-   **写しで走らせ直した結果:** 作業ツリーの外の写し（`names.sh` の 153 行めの名前の置き換えに `gsub("origin/main_(?!1111)[0-9a-f]{4}$"; "origin/main_<MB>")` を足し、一時ディレクトリを消さないようにしたもの）で走らせた。人に諮り、写しの `PASS` を記録すると判断した（2026-12-14）。`_checks/names.sh` は変えていない（変えると壊し確認と記録をやり直すことになる）。
    -   **負荷による失敗:** 写しの初めの 3 回は、BASE か AFTER の `go test` が `TestWorktreeStateDeadline`（`internal/decide`。このタスクが変えていない `origin/main` のテスト。7.3 の PR-3 の記録と同じもの）で失敗して止まった（1 分の負荷平均が約 20〜38 のとき）。負荷が 4.0 以下に下がってから走らせた 4 回めが下である。

```text
compared_top_funcs=1375 base_pass=8644 base_skip=0
base: d764424f18cdfcd34abf894b5b11dc4d986de6c6
after: 90961ad17b5821cbadcfe3f45ff773b7981db74e
packages: ./cmd/chief ./cmd/decide ./cmd/fixprguard ./internal/chief ./internal/chief/paneinput ./internal/coveragecompare ./internal/decide ./internal/devguard ./internal/devscripts ./internal/fixprguard ./internal/fixprroute ./internal/gitstate ./internal/mergepr ./internal/testsplit
names: PASS
```

### 7.3. カバレッジの比べの記録（AC-11・AC-12）

#### PR-2（AC-12: テストのみを変更したコミット範囲）

-   **初回チェックポイント範囲:** `8f0cdaf6f66dba995037d58c42c0e9469cdf40c2..f0f3e408a605f1cf0d754feeaa849226335e9dc2`（最新コードコミット `bd2475971369dce046b654533c4018f1b94c26c9`、ステップ 2-1〜2-8・ASCII 修正・レビュー修正。`_checks/` 配下の Go ファイル変更なし）
-   **`make coverage-compare BASE=8f0cdaf6f66dba995037d58c42c0e9469cdf40c2` の出力:**

```text
target    make coverage-compare BASE="8f0cdaf6f66dba995037d58c42c0e9469cdf40c2"
base      8f0cdaf6f66dba995037d58c42c0e9469cdf40c2
head      f0f3e408a605f1cf0d754feeaa849226335e9dc2 tree 7d9a25a6fe78e0a3a016b12bf9e1a8b2a2d8801e
toolchain go1.27.1
tests     base 2164 head 2176
files     base 240 head 240
functions base 2973 head 2973
deleted   0
no compared function lost coverage
coverage-compare: PASS
```

-   **後続テスト変更・`origin/main` 取り込みを含む累計範囲:** `3f36e81b5047447f0aa88d7038a69fe7d98c9d5a..47b507f177ebecff8938c5f7a383aafc481e2197`（`f0f3e408` 以降のテスト変更 `57275213`（`decide_launcher_test.go` 等）・`7ffdddc4` および `origin/main` `3f36e81b` の取り込み `af1cfc75` を含む PR-2 全テスト変更範囲。`_checks/` 配下の Go ファイル変更なし）
-   **`make coverage-compare BASE=3f36e81b5047447f0aa88d7038a69fe7d98c9d5a` の出力:**

```text
target    make coverage-compare BASE="3f36e81b5047447f0aa88d7038a69fe7d98c9d5a"
base      3f36e81b5047447f0aa88d7038a69fe7d98c9d5a
head      47b507f177ebecff8938c5f7a383aafc481e2197 tree 163847d30b8b52fbd394e47104d979a0f43d0f73
toolchain go1.27.1
tests     base 2184 head 2194
files     base 240 head 240
functions base 3031 head 3031
deleted   0
no compared function lost coverage
coverage-compare: PASS
```

#### PR-3（AC-12: テストだけを変えたコミット範囲）

PR-3 には、テストだけを変えたコミットが続く範囲が 3 つある。どの範囲も、`_checks/` の Go のファイルを変えていない。

-   **1 つめの範囲:** `7f35a273318095fc8a75f262540b5ed3730829af..d35d21e46415ad2065dffccf4f1c3c7f6d6ce5cc`（ステップ 3-2 の `d35d21e4` と、その前の記録だけのコミット `a2d806ba`・`fb656510`）。
    -   **1 回めの実行:** BASE の側の `TestWorktreeStateDeadline`（`internal/decide`。このタスクが変えていない `origin/main` のテスト）が、期限の切れる場所の違い（`part status` ではなく `part head`）で失敗し、`STOP test-failed` で止まった。期限が実行のどこで切れるかは、機械の負荷で変わる。比べた範囲のコミットは、このテストもそのツールのコードも変えていない。

```text
target    make coverage-compare BASE="7f35a273"
base      7f35a273318095fc8a75f262540b5ed3730829af
head      d35d21e46415ad2065dffccf4f1c3c7f6d6ce5cc tree c9e33ba1d3947b014d3b3e9a6f98a4c3b0532dd6
toolchain go1.27.1
stop      test-failed base go test -json test "TestWorktreeStateDeadline" package "github.com/isseis/yt2column/internal/decide": a test failed
excerpt   "=== RUN   TestWorktreeStateDeadline\n=== PAUSE TestWorktreeStateDeadline\n=== CONT  TestWorktreeStateDeadline\n    worktree_state_test.go:771: stderr = \"decide: worktree-state: git failed in part head: timeout\\n\", want \"decide: worktree-state: git failed in part status: timeout\\n\"\n--- FAIL: TestWorktreeStateDeadline (4.60s)"
rerun     at 7f35a273318095fc8a75f262540b5ed3730829af: go test -tags test -run '^TestWorktreeStateDeadline$' 'github.com/isseis/yt2column/internal/decide'
stop      test-failed base go test -json package "github.com/isseis/yt2column/internal/decide": a package failed to build or run
rerun     at 7f35a273318095fc8a75f262540b5ed3730829af: go test -tags test 'github.com/isseis/yt2column/internal/decide'
coverage-compare: STOP test-failed
make: *** [coverage-compare] Error 3
```

-   **2 回めの実行（同じ条件で走らせ直した）:** `PASS`。

```text
target    make coverage-compare BASE="7f35a273"
base      7f35a273318095fc8a75f262540b5ed3730829af
head      d35d21e46415ad2065dffccf4f1c3c7f6d6ce5cc tree c9e33ba1d3947b014d3b3e9a6f98a4c3b0532dd6
toolchain go1.27.1
tests     base 2289 head 2293
files     base 254 head 254
functions base 3275 head 3275
deleted   0
no compared function lost coverage
coverage-compare: PASS
```

-   **2 つめの範囲:** `76bf95a382659bf5c3e4318440a9929d97ca2baf..b603ad36d62bdb58ceeadc722e290fe3e357305b`（ステップ 3-4 の前に足したテストだけのコミット `b603ad36`）。

```text
target    make coverage-compare BASE="76bf95a3"
base      76bf95a382659bf5c3e4318440a9929d97ca2baf
head      b603ad36d62bdb58ceeadc722e290fe3e357305b tree 448532f2e21a890bad1302bdf245dd61bd9f4ba8
toolchain go1.27.1
tests     base 2304 head 2306
files     base 255 head 255
functions base 3288 head 3288
deleted   0
no compared function lost coverage
coverage-compare: PASS
```

-   **3 つめの範囲:** `f79d10a28ff67fc5ad3d3ab217a3f80745ee6661..2604cee32ee79dd5e4cd5bc4c11f59cfb0bf1fe3`（PR を作る前のレビューの指摘で直した、テストだけの 2 つのコミット `ba7989f6`・`2604cee3`）。

```text
target    make coverage-compare BASE="f79d10a2"
base      f79d10a28ff67fc5ad3d3ab217a3f80745ee6661
head      2604cee32ee79dd5e4cd5bc4c11f59cfb0bf1fe3 tree 3aaa5d1095905342d2e400ab44dfa4228341958e
toolchain go1.27.1
tests     base 2368 head 2368
files     base 260 head 260
functions base 3397 head 3397
deleted   0
no compared function lost coverage
coverage-compare: PASS
```


#### PR-4（AC-12: テストだけを変えたコミット範囲）

PR-4 には、テストだけを変えたコミットの範囲が 2 つある。どちらも、`_checks/` の Go のファイルを変えていない。比べは、作業ツリーの外のクローンを head に取り出して走らせた。

-   **1 つめの範囲:** `c51c4676e6638ca9b789b544f17a613f7ba44e10..bcae2c57754c294ec9d79e2a3ce5a7ed12f7317c`（ステップ 4-2 の守りのテストのコミット `bcae2c57`）。

```text
target    make coverage-compare BASE="c51c4676"
base      c51c4676e6638ca9b789b544f17a613f7ba44e10
head      bcae2c57754c294ec9d79e2a3ce5a7ed12f7317c tree 6f714970937e5bf54b117a272553c90e3139267d
toolchain go1.27.1
tests     base 2422 head 2424
files     base 262 head 262
functions base 3486 head 3486
deleted   0
no compared function lost coverage
coverage-compare: PASS
```

-   **2 つめの範囲:** `f3a3e11e807fc1e96b2b06ebd9383c9ed6cae138..c7fbf4cf72bca7417da604ce1a420d9718815cac`（PR を作る前のレビューの指摘で直した、テストだけのコミット `c7fbf4cf`）。

```text
target    make coverage-compare BASE="f3a3e11e"
base      f3a3e11e807fc1e96b2b06ebd9383c9ed6cae138
head      c7fbf4cf72bca7417da604ce1a420d9718815cac tree a2ba99c46d77148cbac98b3e0ae74b861eaae6a6
toolchain go1.27.1
tests     base 2427 head 2427
files     base 262 head 262
functions base 3488 head 3488
deleted   0
no compared function lost coverage
coverage-compare: PASS
```

### 7.4. 差分を読んだ記録と全体の確かめ（AC-13〜AC-16・AC-18・AC-19・AC-22）

#### PR-1 の差分がタスクのディレクトリに収まることの確かめ（1.3 の決定 5）

-   **Merge-base:** `c9404697fded325c6299fb56dc6a516b81a5a2e9`
-   **Compared commit:** `32e9be81654f62be67627b9a869c68b9813035bb`
-   **判定:** 全 9 ファイルが `docs/tasks/0141_test_spawn_reduction/` の下に収まっており、テストのコードもツールのコードも変更していない。

```text
docs/tasks/0141_test_spawn_reduction/02_architecture.md
docs/tasks/0141_test_spawn_reduction/03_implementation_plan.md
docs/tasks/0141_test_spawn_reduction/_checks/cmdtrace.go
docs/tasks/0141_test_spawn_reduction/_checks/cmdtrace.sh
docs/tasks/0141_test_spawn_reduction/_checks/forkorigin.go
docs/tasks/0141_test_spawn_reduction/_checks/measure.sh
docs/tasks/0141_test_spawn_reduction/_checks/names.sh
docs/tasks/0141_test_spawn_reduction/_checks/toolcover.go
docs/tasks/0141_test_spawn_reduction/_checks/unchanged.sh
```

#### PR-2 の洗い直し・差分確認・前提検査の壊し確認（AC-13〜AC-16・AC-18・AC-19）

-   **ステップ 2-8 の `origin/main` 洗い直し（`8f0cdaf6f66dba995037d58c42c0e9469cdf40c2`、PR 作成前も `git fetch origin main` で同一コミットを確認）:**
    -   `.claude/commands/_lib/decide-launcher.sh`: キャッシュ根 `${BASE_TMP_NORM}/decide-launcher-cache-${UID_NUM}`（`:248`）・実行ディレクトリ `${CACHE_ROOT_REAL}/${RUN_ID}`（`:259`）・本人書込権限検査 `is_dir_owner_only_writable`（`:252`・`:263`）・`GOCACHE="$RUN_DIR_REAL"`（`:400`）・`TMPDIR="$BASE_TMP_REAL"`（`:435`）・`EXTRACT_PATHS`（`:49-61`、`go.mod` と `cmd/decide` を含む 11 パス）がいずれも設計書 3.1.3 の前提どおりであることを確認した。
    -   `internal/devscripts/decide_launcher_test.go`: 温めたキャッシュを適用したのは 4 ケース（`TestDecideLauncherTreeIsolation` の隔離サブテスト、`TestDecideLauncherNoWorktreeOrPathWrite`、`TestDecideLauncherExitCodes` の `exit1`/`exit3`/`panic` サブテストの初回呼び出し、`TestDecideLauncherBash32/path-bash`）。空キャッシュのまま残したのは `TestDecideLauncherEnvAndCacheIsolation` 全 4 サブテスト、`TestDecideLauncherExitCodes` のビルド失敗系、`TestDecideLauncherBash32/bin-bash-3`、`TestDecideLauncherRealDecide`（本物の `decide` を自前の run キャッシュで再利用）。
-   **共有の準備の待ちが「直列に待たせる」に当たらない理由（AC-16）:**
    -   `internal/snapshottest.Load` はテストプロセス内で共有状態（空リポジトリや温めた `GOCACHE` の種ビルド）を 1 回だけ構築し、完了後は依存するすべてのケースが自分の `t.TempDir()` へコピーした上で `t.Parallel()` のまま完全に並列実行する（既存の `rrFixtureKind`・`hrdFixtureKind` と同じ仕組み）。ケース間の実行時ロックや直列化は追加していない。
    -   差分確認: `git diff 8f0cdaf6..bd247597` で `t.Parallel()` の削除は 0 行、新規ロック・`t.Skip`・`testing.Short()`・環境変数によるスキップの追加は 0 件。
-   **`_checks/unchanged.sh` の実行と出力（AC-16・AC-18・AC-19）:**
    -   Merge-base: `3f36e81b5047447f0aa88d7038a69fe7d98c9d5a`
    -   Compared commit: `47b507f177ebecff8938c5f7a383aafc481e2197`
    -   実行コマンド: `bash docs/tasks/0141_test_spawn_reduction/_checks/unchanged.sh 3f36e81b5047447f0aa88d7038a69fe7d98c9d5a 47b507f177ebecff8938c5f7a383aafc481e2197`

````text
base: 3f36e81b5047447f0aa88d7038a69fe7d98c9d5a
head: 47b507f177ebecff8938c5f7a383aafc481e2197
makefile_and_workflows: unchanged
const_protocol: unchanged (3 declarations)
decide_test_files (14):
  internal/decide/adr_candidates_test.go
  internal/decide/decide_test.go
  internal/decide/fixpr_route_test.go
  internal/decide/harness_mapping_test.go
  internal/decide/high_review_test.go
  internal/decide/merge_compute_test.go
  internal/decide/review_records_test.go
  internal/decide/worktree_state_test.go
  internal/devscripts/adr_candidates_docs_test.go
  internal/devscripts/decide_launcher_test.go
  internal/devscripts/fixture_cache_test.go
  internal/devscripts/gitfixture_helpers_test.go
  internal/devscripts/high_review_decision_test.go
  internal/devscripts/review_records_test.go
== decide test diff hunks ==
diff --git a/internal/devscripts/decide_launcher_test.go b/internal/devscripts/decide_launcher_test.go
index 4ce49d7d..e3d65b95 100644
--- a/internal/devscripts/decide_launcher_test.go
+++ b/internal/devscripts/decide_launcher_test.go
@@ -21,9 +21,174 @@ import (

 	"github.com/isseis/yt2column/internal/doctestutil"
 	"github.com/isseis/yt2column/internal/godepstest"
+	"github.com/isseis/yt2column/internal/snapshottest"
 )

-const decideLauncherPath = "../../.claude/commands/_lib/decide-launcher.sh"
+const (
+	decideLauncherPath     = "../../.claude/commands/_lib/decide-launcher.sh"
+	warmCacheSeedTag       = "warm-cache-seed"
+	warmCacheSeedRunID     = "warm-seed"
+	hexBucketNameLen       = 2
+	warmCacheMaxAddedDenom = 10
+)
+
+type warmLauncherCache struct {
+	entryCount int
+}
+
+var warmLauncherCacheKind = snapshottest.NewKind[warmLauncherCache]("warmLauncherCache", nil)
+
+func isHex2Dir(name string) bool {
+	if len(name) != hexBucketNameLen {
+		return false
+	}
+	for i := range hexBucketNameLen {
+		c := name[i]
+		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
+			return false
+		}
+	}
+	return true
+}
+
+func listGoCacheHexFiles(t *testing.T, runDir string) map[string]struct{} {
+	t.Helper()
+	buckets, err := os.ReadDir(runDir)
+	if err != nil {
+		t.Fatalf("read cache dir %s: %v", runDir, err)
+	}
+	files := make(map[string]struct{})
+	for _, b := range buckets {
+		if !b.IsDir() || !isHex2Dir(b.Name()) {
+			continue
+		}
+		entries, err := os.ReadDir(filepath.Join(runDir, b.Name()))
+		if err != nil {
+			t.Fatalf("read cache bucket %s/%s: %v", runDir, b.Name(), err)
+		}
+		for _, e := range entries {
+			if !e.IsDir() {
+				files[b.Name()+"/"+e.Name()] = struct{}{}
+			}
+		}
+	}
+	return files
+}
+
+func assertOnlyRunDirInCacheRoot(t *testing.T, cacheRoot, runID string) {
+	t.Helper()
+	entries, err := os.ReadDir(cacheRoot)
+	if err != nil {
+		t.Fatalf("read cache root %s: %v", cacheRoot, err)
+	}
+	names := make([]string, 0, len(entries))
+	for _, e := range entries {
+		names = append(names, e.Name())
+	}
+	if len(names) != 1 || names[0] != runID {
+		t.Fatalf("cache root %s entries = %v, want only [%s]", cacheRoot, names, runID)
+	}
+}
+
+func assertNoWorktreeOrPathWriteRun(t *testing.T, f *launcherFixture, runID string) scriptRun {
+	t.Helper()
+	callerGoPath := t.TempDir()
+	callerGoBin := filepath.Join(callerGoPath, "bin")
+	if err := os.MkdirAll(callerGoBin, 0o700); err != nil {
+		t.Fatal(err)
+	}
+	beforeStatus := f.git("status", "--porcelain", "--untracked-files=all")
+
+	res := f.runLauncher([]string{"--run", runID, f.commitID, "probe"}, launcherOptions{
+		pathEnv:  callerGoBin + ":" + os.Getenv("PATH"),
+		extraEnv: []string{"GOPATH=" + callerGoPath},
+	})
+	if res.code != 0 || res.stderr != "" {
+		t.Fatalf("launcher = %v, want exit 0", res)
+	}
+	if afterStatus := f.git("status", "--porcelain", "--untracked-files=all"); afterStatus != beforeStatus {
+		t.Fatalf("worktree changed: before=%q after=%q", beforeStatus, afterStatus)
+	}
+	if entries, err := os.ReadDir(callerGoBin); err != nil || len(entries) != 0 {
+		t.Fatalf("caller GOPATH/bin changed: entries=%d err=%v", len(entries), err)
+	}
+	if entries, err := os.ReadDir(filepath.Join(f.home, "go", "bin")); !errors.Is(err, fs.ErrNotExist) && (err != nil || len(entries) != 0) {
+		t.Fatalf("caller HOME/go/bin written: entries=%d err=%v", len(entries), err)
+	}
+	return res
+}
+
+// buildWarmLauncherCache runs an empty-cache build of the tiny decide fixture
+// under no-worktree/no-PATH-write checks with a tag distinct from every test
+// case, and copies the resulting per-run GOCACHE into dir. Never skips.
+func buildWarmLauncherCache(bt *testing.T, dir string) warmLauncherCache {
+	bt.Helper()
+	f := newTinyDecideFixture(bt, warmCacheSeedTag)
+	res := assertNoWorktreeOrPathWriteRun(bt, f, warmCacheSeedRunID)
+	if !strings.Contains(res.stdout, "tag="+warmCacheSeedTag+"\n") {
+		bt.Fatalf("warm cache seed stdout = %q, want tag=%s", res.stdout, warmCacheSeedTag)
+	}
+	srcRunDir := filepath.Join(f.tmp, fmt.Sprintf("decide-launcher-cache-%d", os.Getuid()), warmCacheSeedRunID)
+	seedCount := len(listGoCacheHexFiles(bt, srcRunDir))
+	if seedCount == 0 {
+		bt.Fatalf("warm cache seed build produced 0 hex cache files in %s", srcRunDir)
+	}
+	if err := os.CopyFS(dir, os.DirFS(srcRunDir)); err != nil {
+		bt.Fatalf("copy warm launcher cache into snapshot dir: %v", err)
+	}
+	return warmLauncherCache{entryCount: seedCount}
+}
+
+// seedWarmLauncherCache copies the shared warm tiny-decide GOCACHE into
+// tmpDir/decide-launcher-cache-<uid>/<runID> with owner-only permissions and
+// verifies pre-build cache placement. The returned function must be called
+// immediately after the case's first launcher invocation to verify that the
+// build reused the warm cache (every seed file kept, 1 <= added < 10% of
+// seedCount, no sibling dir).
+func seedWarmLauncherCache(t *testing.T, tmpDir, runID string) func() {
+	t.Helper()
+	sn := snapshottest.Load(t, snapshotStore, warmLauncherCacheKind, nil, buildWarmLauncherCache)
+	seedCount := sn.Value().entryCount
+	cacheRoot := filepath.Join(tmpDir, fmt.Sprintf("decide-launcher-cache-%d", os.Getuid()))
+	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
+		t.Fatalf("create cache root %s: %v", cacheRoot, err)
+	}
+	runDir := filepath.Join(cacheRoot, runID)
+	sn.CopyTo(t, runDir)
+	if err := os.Chmod(cacheRoot, 0o700); err != nil {
+		t.Fatalf("chmod cache root %s: %v", cacheRoot, err)
+	}
+	if err := os.Chmod(runDir, 0o700); err != nil {
+		t.Fatalf("chmod run cache dir %s: %v", runDir, err)
+	}
+	assertOnlyRunDirInCacheRoot(t, cacheRoot, runID)
+	beforeFiles := listGoCacheHexFiles(t, runDir)
+	if seedCount == 0 || len(beforeFiles) != seedCount {
+		t.Fatalf("warm cache copy in %s has %d hex files, want %d", runDir, len(beforeFiles), seedCount)
+	}
+	return func() {
+		t.Helper()
+		assertOnlyRunDirInCacheRoot(t, cacheRoot, runID)
+		afterFiles := listGoCacheHexFiles(t, runDir)
+		// Cache file names are content addressed, so a cold build into an
+		// emptied or recreated run dir writes most of the seed's names again
+		// and adds few. Only a build that kept the copy keeps all of them.
+		for name := range beforeFiles {
+			if _, ok := afterFiles[name]; !ok {
+				t.Fatalf("warm cache premise failed for run %s: seed file %s is gone after the build, so the build did not reuse the copy", runID, name)
+			}
+		}
+		added := 0
+		for name := range afterFiles {
+			if _, ok := beforeFiles[name]; !ok {
+				added++
+			}
+		}
+		if added < 1 || added*warmCacheMaxAddedDenom >= seedCount {
+			t.Fatalf("warm cache premise failed for run %s: added %d hex files (seed=%d, want 1 <= added < 10%% of seed)", runID, added, seedCount)
+		}
+	}
+}

 // parseLauncherExtractPaths reads the EXTRACT_PATHS=( ... ) list from
 // decide-launcher.sh so tests fail if the script and ./cmd/decide's
@@ -163,6 +328,7 @@ func (f *gitFixture) runLauncher(args []string, opts launcherOptions) scriptRun
 	var stdout, stderr strings.Builder
 	cmd.Stdout, cmd.Stderr = &stdout, &stderr
 	err = cmd.Run()
+	f.invalidateRefCache()
 	res := scriptRun{stdout: stdout.String(), stderr: stderr.String()}
 	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
 		res.code = exitErr.ExitCode()
@@ -456,10 +622,12 @@ func TestDecideLauncherTreeIsolation(t *testing.T) {
 		f.write("cmd/decide/main.go", tinyDecideSource("worktree-poison"))
 		f.write("sub/dir/marker.txt", "x\n")

+		verifyWarm := seedWarmLauncherCache(t, f.tmp, "iso-1")
 		res := f.runLauncher([]string{"--run", "iso-1", f.commitID, "probe", "arg1"}, launcherOptions{dir: "sub/dir"})
 		if res.code != 0 || res.stderr != "" {
 			t.Fatalf("launcher = %v, want exit 0", res)
 		}
+		verifyWarm()
 		if !strings.Contains(res.stdout, "tag=committed-v1\n") {
 			t.Errorf("stdout = %q, want tag=committed-v1", res.stdout)
 		}
@@ -520,29 +688,9 @@ func TestDecideLauncherNoWorktreeOrPathWrite(t *testing.T) {
 	t.Parallel()
 	f := newTinyDecideFixture(t, "clean-v1")

-	callerGoPath := t.TempDir()
-	callerGoBin := filepath.Join(callerGoPath, "bin")
-	if err := os.MkdirAll(callerGoBin, 0o700); err != nil {
-		t.Fatal(err)
-	}
-	beforeStatus := f.git("status", "--porcelain", "--untracked-files=all")
-
-	res := f.runLauncher([]string{"--run", "clean-1", f.commitID, "probe"}, launcherOptions{
-		pathEnv:  callerGoBin + ":" + os.Getenv("PATH"),
-		extraEnv: []string{"GOPATH=" + callerGoPath},
-	})
-	if res.code != 0 || res.stderr != "" {
-		t.Fatalf("launcher = %v, want exit 0", res)
-	}
-	if afterStatus := f.git("status", "--porcelain", "--untracked-files=all"); afterStatus != beforeStatus {
-		t.Errorf("worktree changed: before=%q after=%q", beforeStatus, afterStatus)
-	}
-	if entries, err := os.ReadDir(callerGoBin); err != nil || len(entries) != 0 {
-		t.Errorf("caller GOPATH/bin changed: entries=%d err=%v", len(entries), err)
-	}
-	if entries, err := os.ReadDir(filepath.Join(f.home, "go", "bin")); !errors.Is(err, fs.ErrNotExist) && (err != nil || len(entries) != 0) {
-		t.Errorf("caller HOME/go/bin written: entries=%d err=%v", len(entries), err)
-	}
+	verifyWarm := seedWarmLauncherCache(t, f.tmp, "clean-1")
+	_ = assertNoWorktreeOrPathWriteRun(t, f, "clean-1")
+	verifyWarm()

 	// TMPDIR inside worktree or .git must be rejected with exit 3 (temp-dir).
 	inWorktree := filepath.Join(f.repo, "nested-tmp")
@@ -955,10 +1103,12 @@ exit 0
 	t.Run("decide exit 1 passes through and abnormal exits normalize to exit 2", func(t *testing.T) {
 		t.Parallel()
 		f := newTinyDecideFixture(t, "v1")
+		verifyWarm := seedWarmLauncherCache(t, f.tmp, "rc-1")
 		res1 := f.runLauncher([]string{"--run", "rc-1", f.commitID, "exit1"}, launcherOptions{})
 		if res1.code != 1 || !strings.Contains(res1.stdout, "tag=v1\n") {
 			t.Errorf("decide exit 1 = %v, want exit 1 with stdout", res1)
 		}
+		verifyWarm()
 		// Both exit 3 (non-2 exit code that would spoof a build failure if not
 		// normalized) and panic must normalize to exit 2 with the observable
 		// abnormal-exit diagnostic prefix on stderr line 1.
@@ -1054,10 +1204,17 @@ func TestDecideLauncherBash32(t *testing.T) {
 		t.Run(b.name, func(t *testing.T) {
 			t.Parallel()
 			f := newTinyDecideFixture(t, "bash32-v1")
+			var verifyWarm func()
+			if b.name == "path-bash" {
+				verifyWarm = seedWarmLauncherCache(t, f.tmp, "bash32-run")
+			}
 			res := f.runLauncher([]string{"--run", "bash32-run", f.commitID, "probe"}, launcherOptions{bash: b.path})
 			if res.code != 0 || res.stderr != "" || !strings.Contains(res.stdout, "tag=bash32-v1\n") {
 				t.Errorf("%s (%s): got %v, want exit 0 tag=bash32-v1", b.name, b.path, res)
 			}
+			if verifyWarm != nil {
+				verifyWarm()
+			}
 		})
 	}
 }
diff --git a/internal/devscripts/fixture_cache_test.go b/internal/devscripts/fixture_cache_test.go
new file mode 100644
index 00000000..931d5b84
--- /dev/null
+++ b/internal/devscripts/fixture_cache_test.go
@@ -0,0 +1,235 @@
+//go:build test
+
+package devscripts
+
+import (
+	"testing"
+
+	"github.com/isseis/yt2column/internal/doctestutil"
+)
+
+// TestGitFixtureRefCacheInvalidation verifies that gitFixture caches HEAD and
+// refs/remotes/origin/main across named fast-import helpers and shared
+// snapshots, and returns fresh OIDs after mutations via generic git, direct
+// commit/merge/record-fallback calls, .git/ writes, and decide tool runs.
+func TestGitFixtureRefCacheInvalidation(t *testing.T) {
+	t.Parallel()
+	form := seenRangeForm(t)
+
+	t.Run("named_methods_keep_cache_matching_git", func(t *testing.T) {
+		t.Parallel()
+		f := newRRFixture(t, form)
+		if !f.cachedHeadOK || !f.cachedOriginMainOK {
+			t.Fatalf("newRRFixture cache not seeded: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
+		}
+		assertMatchesGit := func(step string) {
+			t.Helper()
+			if !f.cachedHeadOK || !f.cachedOriginMainOK {
+				t.Fatalf("%s: expected cached refs, got headOK=%v originMainOK=%v", step, f.cachedHeadOK, f.cachedOriginMainOK)
+			}
+			if got, want := f.head(), f.rev("HEAD"); got != want {
+				t.Errorf("%s: cached head = %s, git rev-parse = %s", step, got, want)
+			}
+			if got, want := f.originMainOID(), f.rev("refs/remotes/origin/main"); got != want {
+				t.Errorf("%s: cached origin/main = %s, git rev-parse = %s", step, got, want)
+			}
+		}
+		assertMatchesGit("initial")
+		f.work("c1")
+		assertMatchesGit("work")
+		f.workPair("c2", "c3")
+		assertMatchesGit("workPair")
+		f.record("rec", f.seen(f.mb, f.head(), "coderabbit"))
+		assertMatchesGit("record")
+		f.mainMerge("m1")
+		assertMatchesGit("mainMerge")
+		f.unconfirmableMerge("octopus")
+		assertMatchesGit("octopus")
+	})
+
+	t.Run("generic_git_invalidates_rr_cache", func(t *testing.T) {
+		t.Parallel()
+		f := newRRFixture(t, form)
+		c1 := f.work("c1")
+		if !f.cachedHeadOK || !f.cachedOriginMainOK {
+			t.Fatalf("cache not populated before generic git: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
+		}
+		if f.head() != c1 || f.originMainOID() != f.mb {
+			t.Fatalf("unexpected cached values before write: head=%s originMain=%s", f.head(), f.originMainOID())
+		}
+
+		f.git("update-ref", "refs/remotes/origin/main", f.m0)
+		f.git("reset", "-q", "--hard", f.m0)
+		if f.cachedHeadOK || f.cachedOriginMainOK {
+			t.Fatalf("generic git left cache valid: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
+		}
+		if got := f.originMainOID(); got != f.m0 {
+			t.Errorf("originMainOID after update-ref = %s, want %s", got, f.m0)
+		}
+		if got := f.head(); got != f.m0 {
+			t.Errorf("head after reset = %s, want %s", got, f.m0)
+		}
+	})
+
+	t.Run("generic_git_invalidates_hrd_tryRevCommit", func(t *testing.T) {
+		t.Parallel()
+		f := loadHRDFixture(t, doctestutil.ReadDoc(t, contextPath), markersPlanWith(t, "high"), "")
+		if !f.cachedOriginMainOK || f.tryRevCommit() != f.mb {
+			t.Fatalf("hrdFixture cache not seeded: originMainOK=%v got=%s want=%s", f.cachedOriginMainOK, f.tryRevCommit(), f.mb)
+		}
+		c1 := f.work("c1")
+		f.git("update-ref", "refs/remotes/origin/main", c1)
+		if f.cachedOriginMainOK {
+			t.Fatal("generic git left hrd origin/main cache valid")
+		}
+		if got := f.tryRevCommit(); got != c1 {
+			t.Errorf("tryRevCommit after update-ref = %s, want %s", got, c1)
+		}
+		// Point origin/main to a tree object; tryRevCommit must return "".
+		tree := f.rev(c1 + "^{tree}")
+		f.git("update-ref", "refs/remotes/origin/main", tree)
+		if got := f.tryRevCommit(); got != "" {
+			t.Errorf("tryRevCommit on tree ref = %q, want empty", got)
+		}
+		// Delete origin/main; tryRevCommit must return "".
+		f.git("update-ref", "-d", "refs/remotes/origin/main")
+		if got := f.tryRevCommit(); got != "" {
+			t.Errorf("tryRevCommit on deleted ref = %q, want empty", got)
+		}
+	})
+
+	t.Run("shared_snapshot_starts_cached_and_invalidates_on_write", func(t *testing.T) {
+		t.Parallel()
+		realContext := doctestutil.ReadDoc(t, contextPath)
+		rep := representativeCase(t)
+		sn := loadRRCase(t, []string{"TestGitFixtureRefCacheInvalidation", rep.name}, rep, form, crossCheckForms{}, realContext)
+		f := rrFixtureOverGroup(t, sn, form, crossCheckForms{}, realContext)
+		if !f.cachedHeadOK || !f.cachedOriginMainOK {
+			t.Fatalf("shared snapshot fixture did not start with cached refs: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
+		}
+		beforeHead := f.head()
+		beforeMain := f.originMainOID()
+		if beforeHead != f.rev("HEAD") || beforeMain != f.rev("refs/remotes/origin/main") {
+			t.Fatalf("seeded snapshot refs disagree with git: head=%s originMain=%s", beforeHead, beforeMain)
+		}
+
+		f.git("update-ref", "refs/remotes/origin/main", f.m0)
+		f.git("commit", "-q", "--allow-empty", "-m", "after copy")
+		if got := f.originMainOID(); got != f.m0 {
+			t.Errorf("originMainOID after write = %s, want %s", got, f.m0)
+		}
+		if got := f.head(); got == beforeHead || got != f.rev("HEAD") {
+			t.Errorf("head after commit = %s, want new HEAD %s (before=%s)", got, f.rev("HEAD"), beforeHead)
+		}
+	})
+
+	t.Run("direct_commit_merge_and_record_fallback_invalidate_head", func(t *testing.T) {
+		t.Parallel()
+		f := newRRFixture(t, form)
+		before := f.head()
+		if !f.cachedHeadOK {
+			t.Fatal("cachedHeadOK false before commit")
+		}
+		f.write("extra.txt", "hello\n")
+		f.commit("direct commit")
+		if f.cachedHeadOK {
+			t.Fatal("commit left cachedHeadOK true")
+		}
+		afterCommit := f.head()
+		if afterCommit == before || afterCommit != f.rev("HEAD") {
+			t.Fatalf("head after commit = %s, want %s (before=%s)", afterCommit, f.rev("HEAD"), before)
+		}
+
+		// Force record's direct gitIn commit fallback by leaving pendingWrites set.
+		if !f.cachedHeadOK {
+			t.Fatal("cachedHeadOK false before record fallback")
+		}
+		f.write("unstaged.txt", "x\n")
+		f.record("fallback record")
+		if f.cachedHeadOK {
+			t.Fatal("record fallback left cachedHeadOK true")
+		}
+		afterRecord := f.head()
+		if afterRecord == afterCommit || afterRecord != f.rev("HEAD") {
+			t.Fatalf("head after record fallback = %s, want %s (before=%s)", afterRecord, f.rev("HEAD"), afterCommit)
+		}
+
+		// rrFixture.merge moves HEAD while preserving cached origin/main.
+		f.side("merge-side", f.mb)
+		mergeOID := f.merge("merge-side")
+		if mergeOID == afterRecord || mergeOID != f.rev("HEAD") {
+			t.Fatalf("head after merge = %s, want %s (before=%s)", mergeOID, f.rev("HEAD"), afterRecord)
+		}
+		if !f.cachedOriginMainOK || f.originMainOID() != f.mb {
+			t.Errorf("merge corrupted origin/main cache: ok=%v got=%s want=%s", f.cachedOriginMainOK, f.originMainOID(), f.mb)
+		}
+
+		// hrdFixture.record fallback with pendingWrites set also returns new HEAD.
+		hf := loadHRDFixture(t, doctestutil.ReadDoc(t, contextPath), markersPlanWith(t, "high"), "")
+		hBefore := hf.head()
+		hf.write("unstaged.txt", "y\n")
+		hAfter := hf.record("hrd fallback record")
+		if hAfter == hBefore || hAfter != hf.rev("HEAD") {
+			t.Errorf("hrd record fallback head = %s, want %s (before=%s)", hAfter, hf.rev("HEAD"), hBefore)
+		}
+	})
+
+	t.Run("gitdir_write_and_tool_run_invalidate_cache", func(t *testing.T) {
+		t.Parallel()
+		f := newRRFixture(t, form)
+		c1 := f.work("c1")
+		if !f.cachedHeadOK || !f.cachedOriginMainOK || f.head() != c1 || f.originMainOID() != f.mb {
+			t.Fatalf("cache not populated before .git ref write: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
+		}
+		// Mutate loose ref files directly via f.write under .git/ and verify
+		// observable reads return the new OIDs rather than cached values.
+		f.write(".git/refs/remotes/origin/main", f.m0+"\n")
+		if got := f.originMainOID(); got != f.m0 {
+			t.Errorf("originMainOID after .git ref write = %s, want %s", got, f.m0)
+		}
+		// Re-populate HEAD cache before writing the feature ref so the next
+		// write is what invalidates cachedHeadOK.
+		if got := f.head(); got != c1 || !f.cachedHeadOK {
+			t.Fatalf("head before feature ref write = %s (cached=%v), want %s (cached=true)", got, f.cachedHeadOK, c1)
+		}
+		f.write(".git/refs/heads/feature", f.m0+"\n")
+		if got := f.head(); got != f.m0 {
+			t.Errorf("head after .git ref write = %s, want %s", got, f.m0)
+		}
+
+		f2 := newRRFixture(t, form)
+		f2.work("c1")
+		if !f2.cachedHeadOK || !f2.cachedOriginMainOK {
+			t.Fatal("cache not populated before runDecideTool")
+		}
+		_ = f2.runReviewRecords([]string{"coverage", "none", f2.head()})
+		if f2.cachedHeadOK || f2.cachedOriginMainOK {
+			t.Fatalf("runDecideTool left cache valid: headOK=%v originMainOK=%v", f2.cachedHeadOK, f2.cachedOriginMainOK)
+		}
+	})
+}
+
+// TestSharedSnapshotPreservesWorkTreeDirty verifies that a shared case whose
+// setup leaves workTreeDirty set via fast-import starts unsynced after copy
+// and aligns cleanly to HEAD when f.git triggers syncWorkTree.
+func TestSharedSnapshotPreservesWorkTreeDirty(t *testing.T) {
+	t.Parallel()
+	form := seenRangeForm(t)
+	realContext := doctestutil.ReadDoc(t, contextPath)
+	workCase := rrCase{
+		name: "work_dirty_snapshot",
+		prep: rrPrepShared,
+		setup: func(f *rrFixture) []string {
+			f.work("dirty-work")
+			return []string{"none", f.head()}
+		},
+	}
+	sn := loadRRCase(t, []string{"TestSharedSnapshotPreservesWorkTreeDirty", workCase.name}, workCase, form, crossCheckForms{}, realContext)
+	f := rrFixtureOverGroup(t, sn, form, crossCheckForms{}, realContext)
+	if before := f.gitRaw("status", "--porcelain"); before == "" {
+		t.Fatal("copied snapshot work tree was already clean before syncWorkTree, so test checks nothing")
+	}
+	if after := f.git("status", "--porcelain"); after != "" {
+		t.Errorf("git status after sync on copied snapshot = %q, want clean work tree", after)
+	}
+}
diff --git a/internal/devscripts/gitfixture_helpers_test.go b/internal/devscripts/gitfixture_helpers_test.go
index cdb3c0c8..697f2b08 100644
--- a/internal/devscripts/gitfixture_helpers_test.go
+++ b/internal/devscripts/gitfixture_helpers_test.go
@@ -3,26 +3,65 @@
 package devscripts

 import (
+	"bytes"
 	"context"
 	"fmt"
 	"os"
 	"os/exec"
 	"path/filepath"
+	"slices"
 	"strings"
 	"testing"
 	"time"

 	"github.com/isseis/yt2column/internal/decide"
+	"github.com/isseis/yt2column/internal/fastimporttest"
 	"github.com/isseis/yt2column/internal/snapshottest"
 )

+// octoIdentity is the fixed author and committer identity used by gitFixture.
+const octoIdentity = "Octo User <octo@example.invalid>"
+
 // gitFixture is a fixture git repository a test runs the decision tool or its
 // launcher on. home and tmp are the fixture's own empty HOME and TMPDIR, so
 // nothing of the test's own environment or configuration reaches git or the
 // tool.
 type gitFixture struct {
-	t               *testing.T
-	repo, home, tmp string
+	t                  *testing.T
+	repo, home, tmp    string
+	fastTime           int64
+	workTreeDirty      bool
+	pendingWrites      bool
+	onFeature          bool
+	srcContent         string
+	srcKnown           bool
+	cachedHead         string
+	cachedHeadOK       bool
+	cachedOriginMain   string
+	cachedOriginMainOK bool
+}
+
+// invalidateRefCache discards both cached ref OIDs so the next read queries
+// git directly. Call it on every path that can mutate refs outside named
+// fast-import helpers.
+func (f *gitFixture) invalidateRefCache() {
+	f.cachedHeadOK = false
+	f.cachedOriginMainOK = false
+}
+
+// invalidateHeadCache discards the cached HEAD OID when a commit moves HEAD
+// without changing refs/remotes/origin/main.
+func (f *gitFixture) invalidateHeadCache() {
+	f.cachedHeadOK = false
+}
+
+// setCachedRefs seeds the ref cache with known commit OIDs (empty means
+// unknown and leaves that entry uncached).
+func (f *gitFixture) setCachedRefs(head, originMain string) {
+	f.cachedHead = head
+	f.cachedHeadOK = head != ""
+	f.cachedOriginMain = originMain
+	f.cachedOriginMainOK = originMain != ""
 }

 // snapshotStore holds the fixture states that tests build once per test
@@ -95,11 +134,21 @@ func (f *gitFixture) env() []string {
 // gitIn runs git in dir with the fixture's environment and a fixed author,
 // failing t on an error, and returns its standard output.
 func (f *gitFixture) gitIn(dir string, args ...string) string {
+	f.t.Helper()
+	return f.gitInput(dir, nil, args...)
+}
+
+// gitInput runs git in dir with stdin (none when nil), the fixture's
+// environment, and a fixed author, failing t on an error.
+func (f *gitFixture) gitInput(dir string, stdin []byte, args ...string) string {
 	f.t.Helper()
 	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
 	defer cancel()
 	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git with the test's own arguments
 	cmd.Dir = dir
+	if stdin != nil {
+		cmd.Stdin = bytes.NewReader(stdin)
+	}
 	cmd.Env = append(f.env(),
 		"GIT_AUTHOR_NAME=Octo User", "GIT_AUTHOR_EMAIL=octo@example.invalid",
 		"GIT_COMMITTER_NAME=Octo User", "GIT_COMMITTER_EMAIL=octo@example.invalid")
@@ -111,19 +160,254 @@ func (f *gitFixture) gitIn(dir string, args ...string) string {
 	return stdout.String()
 }

+// syncWorkTree aligns the work tree and index to HEAD when fast-import wrote
+// to the checked-out branch without checking it out yet.
+//
+// Invariant: any operation that reads the work tree or index, or commits with
+// git, runs against a work tree and index that match HEAD.
+func (f *gitFixture) syncWorkTree() {
+	f.t.Helper()
+	if !f.workTreeDirty {
+		return
+	}
+	f.workTreeDirty = false
+	f.pendingWrites = false
+	f.gitIn(f.repo, "reset", "-q", "--hard", "HEAD")
+}
+
+// gitRaw runs git in the fixture repository without syncing the work tree;
+// callers use it only for pure object/ref queries that never touch the work
+// tree or index.
+func (f *gitFixture) gitRaw(args ...string) string {
+	f.t.Helper()
+	return f.gitIn(f.repo, args...)
+}
+
 func (f *gitFixture) git(args ...string) string {
 	f.t.Helper()
+	f.syncWorkTree()
+	f.onFeature = false
+	f.srcKnown = false
+	f.invalidateRefCache()
 	return f.gitIn(f.repo, args...)
 }

 func (f *gitFixture) rev(name string) string {
 	f.t.Helper()
-	return strings.TrimSpace(f.git("rev-parse", "--verify", name))
+	return strings.TrimSpace(f.gitRaw("rev-parse", "--verify", name))
+}
+
+func (f *gitFixture) head() string {
+	f.t.Helper()
+	if f.cachedHeadOK {
+		return f.cachedHead
+	}
+	h := f.rev("HEAD")
+	f.cachedHead = h
+	f.cachedHeadOK = true
+	return h
+}
+
+// nextTime returns a strictly increasing Unix timestamp for fast-import
+// commits on this fixture so commit ordering stays deterministic.
+func (f *gitFixture) nextTime() int64 {
+	now := time.Now().Unix()
+	if f.fastTime == 0 {
+		f.fastTime = now
+	} else {
+		f.fastTime++
+		if now > f.fastTime {
+			f.fastTime = now
+		}
+	}
+	return f.fastTime
+}
+
+// fastReset is a ref reset emitted at the end of a fast-import stream.
+type fastReset struct {
+	ref  string
+	from fastimporttest.Parent
+}
+
+// fastImport writes commits and resets in one git fast-import invocation and
+// returns the exported mark-to-OID map. When touchesCheckedOut is true,
+// workTreeDirty is set so any subsequent work-tree or git-commit operation
+// aligns the work tree and index to HEAD first.
+func (f *gitFixture) fastImport(commits []fastimporttest.Commit, resets []fastReset, touchesCheckedOut bool) map[int]string {
+	f.t.Helper()
+	var buf bytes.Buffer
+	for i := range commits {
+		c := commits[i]
+		if c.Author == "" {
+			c.Author = octoIdentity
+		}
+		if c.Committer == "" {
+			c.Committer = octoIdentity
+		}
+		if c.Time == 0 {
+			c.Time = f.nextTime()
+		}
+		if err := fastimporttest.Write(&buf, c); err != nil {
+			f.t.Fatalf("write fast-import commit %d (%s): %v", i, c.Ref, err)
+		}
+	}
+	for _, r := range resets {
+		if err := fastimporttest.WriteReset(&buf, r.ref, r.from); err != nil {
+			f.t.Fatalf("write fast-import reset %s: %v", r.ref, err)
+		}
+	}
+	marksPath := filepath.Join(f.t.TempDir(), "marks")
+	f.gitInput(f.repo, buf.Bytes(), "fast-import", "--quiet", "--export-marks="+marksPath)
+	marks, err := fastimporttest.ReadMarks(marksPath)
+	if err != nil {
+		f.t.Fatalf("read fast-import marks: %v", err)
+	}
+	if touchesCheckedOut {
+		f.workTreeDirty = true
+	}
+	headUpdated := false
+	for _, c := range commits {
+		if c.Ref == "refs/remotes/origin/main" {
+			if oid, ok := marks[c.Mark]; c.Mark > 0 && ok && oid != "" {
+				f.cachedOriginMain = oid
+				f.cachedOriginMainOK = true
+			} else {
+				f.cachedOriginMainOK = false
+			}
+		}
+		if c.Ref == "refs/heads/feature" && (touchesCheckedOut || f.onFeature) {
+			if f.onFeature {
+				f.workTreeDirty = true
+			}
+			if oid, ok := marks[c.Mark]; f.onFeature && c.Mark > 0 && ok && oid != "" {
+				f.cachedHead = oid
+				f.cachedHeadOK = true
+				headUpdated = true
+			} else {
+				f.cachedHeadOK = false
+			}
+		}
+	}
+	for _, r := range resets {
+		if r.ref == "refs/remotes/origin/main" {
+			switch {
+			case r.from.Mark > 0:
+				if oid, ok := marks[r.from.Mark]; ok && oid != "" {
+					f.cachedOriginMain = oid
+					f.cachedOriginMainOK = true
+				} else {
+					f.cachedOriginMainOK = false
+				}
+			case r.from.OID != "":
+				f.cachedOriginMain = r.from.OID
+				f.cachedOriginMainOK = true
+			default:
+				f.cachedOriginMainOK = false
+			}
+		}
+		if r.ref == "refs/heads/feature" && (touchesCheckedOut || f.onFeature) {
+			if !f.onFeature {
+				f.cachedHeadOK = false
+				continue
+			}
+			f.workTreeDirty = true
+			switch {
+			case r.from.Mark > 0:
+				if oid, ok := marks[r.from.Mark]; ok && oid != "" {
+					f.cachedHead = oid
+					f.cachedHeadOK = true
+					headUpdated = true
+				} else {
+					f.cachedHeadOK = false
+				}
+			case r.from.OID != "":
+				f.cachedHead = r.from.OID
+				f.cachedHeadOK = true
+				headUpdated = true
+			default:
+				f.cachedHeadOK = false
+			}
+		}
+	}
+	if touchesCheckedOut && !headUpdated {
+		f.cachedHeadOK = false
+	}
+	return marks
+}
+
+// fastMessage formats a commit message the way git commit -m does under its
+// default whitespace cleanup: strips trailing spaces/tabs per line while
+// preserving leading indentation, drops leading/trailing blank lines,
+// collapses consecutive blank lines, and ensures a trailing newline.
+func fastMessage(message string) []byte {
+	rawLines := strings.Split(message, "\n")
+	cleaned := make([]string, 0, len(rawLines))
+	prevEmpty := true
+	for _, line := range rawLines {
+		line = strings.TrimRight(line, " \t\r")
+		if line == "" {
+			if !prevEmpty {
+				cleaned = append(cleaned, "")
+				prevEmpty = true
+			}
+			continue
+		}
+		cleaned = append(cleaned, line)
+		prevEmpty = false
+	}
+	for len(cleaned) > 0 && cleaned[len(cleaned)-1] == "" {
+		cleaned = cleaned[:len(cleaned)-1]
+	}
+	if len(cleaned) == 0 {
+		return nil
+	}
+	return []byte(strings.Join(cleaned, "\n") + "\n")
+}
+
+// fastEntriesSorted converts a path-to-content map into sorted regular entries.
+func fastEntriesSorted(files map[string]string) []fastimporttest.Entry {
+	names := make([]string, 0, len(files))
+	for name := range files {
+		names = append(names, name)
+	}
+	slices.Sort(names)
+	entries := make([]fastimporttest.Entry, 0, len(names))
+	for _, name := range names {
+		entries = append(entries, fastimporttest.Entry{
+			Path:    name,
+			Kind:    fastimporttest.Regular,
+			Content: []byte(files[name]),
+		})
+	}
+	return entries
+}
+
+// fastCommit writes one commit via git fast-import and returns its OID.
+func (f *gitFixture) fastCommit(ref string, parents []fastimporttest.Parent, message string, entries []fastimporttest.Entry, touchesCheckedOut bool) string {
+	f.t.Helper()
+	marks := f.fastImport([]fastimporttest.Commit{{
+		Ref:     ref,
+		Mark:    1,
+		Parents: parents,
+		Message: fastMessage(message),
+		Entries: entries,
+	}}, nil, touchesCheckedOut)
+	return marks[1]
 }

 // write writes content to path in the work tree, creating its directory.
 func (f *gitFixture) write(path, content string) {
 	f.t.Helper()
+	f.syncWorkTree()
+	f.pendingWrites = true
+	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
+	if clean == ".git" || strings.HasPrefix(clean, ".git/") {
+		f.invalidateRefCache()
+	}
+	if clean == rrSource {
+		f.srcContent = content
+		f.srcKnown = true
+	}
 	full := filepath.Join(f.repo, filepath.FromSlash(path))
 	if err := os.MkdirAll(filepath.Dir(full), fixtureDirMode); err != nil {
 		f.t.Fatalf("create the directory of %s: %v", path, err)
@@ -136,8 +420,11 @@ func (f *gitFixture) write(path, content string) {
 // commit stages every change and commits it with message.
 func (f *gitFixture) commit(message string) {
 	f.t.Helper()
-	f.git("add", "-A")
-	f.git("commit", "-q", "--allow-empty", "-m", message)
+	f.syncWorkTree()
+	f.gitIn(f.repo, "add", "-A")
+	f.gitIn(f.repo, "commit", "-q", "--allow-empty", "-m", message)
+	f.pendingWrites = false
+	f.invalidateHeadCache()
 }

 // scriptRunOptions changes how runDecideTool runs decide: in dir (relative
@@ -162,6 +449,9 @@ func (r scriptRun) String() string {
 // checks for itself that origin/main names a commit.
 func (f *gitFixture) originMainOID() string {
 	f.t.Helper()
+	if f.cachedOriginMainOK {
+		return f.cachedOriginMain
+	}
 	cmd := exec.Command("git", "--no-replace-objects", "rev-parse", "--verify", "--quiet", "refs/remotes/origin/main") //nolint:gosec // git with the test's own arguments
 	cmd.Dir = f.repo
 	cmd.Env = f.env()
@@ -189,5 +479,6 @@ func (f *gitFixture) runDecideTool(originMain string, args []string, opts script
 		Stdout:     &stdout,
 		Stderr:     &stderr,
 	})
+	f.invalidateRefCache()
 	return scriptRun{code: code, stdout: stdout.String(), stderr: stderr.String()}
 }
diff --git a/internal/devscripts/high_review_decision_test.go b/internal/devscripts/high_review_decision_test.go
index e5226d16..b6d8d1a6 100644
--- a/internal/devscripts/high_review_decision_test.go
+++ b/internal/devscripts/high_review_decision_test.go
@@ -10,6 +10,7 @@ import (
 	"testing"

 	"github.com/isseis/yt2column/internal/doctestutil"
+	"github.com/isseis/yt2column/internal/fastimporttest"
 	"github.com/isseis/yt2column/internal/snapshottest"
 )

@@ -23,52 +24,91 @@ type hrdFixture struct {
 	mb string
 }

+// hrdBase is the value of an hrdFixture's shared state: origin/main's commit
+// and the last timestamp used to build it.
+type hrdBase struct {
+	mb       string
+	lastTime int64
+}
+
 // hrdFixtureKind is the kind of the shared state every hrdFixture starts
 // from; its value is the commit of origin/main. The key is the three contents
 // the repository holds, so it is built once per combination and copied into
 // each case (TestFixtureSnapshotsMatchRebuilt).
-var hrdFixtureKind = snapshottest.NewKind[string]("hrdFixture", nil)
+var hrdFixtureKind = snapshottest.NewKind[hrdBase]("hrdFixture", nil)

 // loadHRDFixture returns an hrdFixture whose origin/main holds the given
 // _context.md and plans (each omitted when "").
 func loadHRDFixture(t *testing.T, contextContent, markersPlan, singlePlan string) *hrdFixture {
 	t.Helper()
 	sn := snapshottest.Load(t, snapshotStore, hrdFixtureKind, []string{contextContent, markersPlan, singlePlan},
-		func(bt *testing.T, dir string) string {
+		func(bt *testing.T, dir string) hrdBase {
 			return buildHRDBase(bt, dir, contextContent, markersPlan, singlePlan)
 		})
-	return &hrdFixture{gitFixture: newGitFixtureFromSnapshot(t, sn), mb: sn.Value()}
+	base := sn.Value()
+	gf := newGitFixtureFromSnapshot(t, sn)
+	gf.fastTime = base.lastTime
+	gf.onFeature = true
+	gf.srcContent = "m0\n"
+	gf.srcKnown = true
+	gf.setCachedRefs(base.mb, base.mb)
+	return &hrdFixture{gitFixture: gf, mb: base.mb}
 }

 // buildHRDBase builds the repository of an hrdFixture under dir and returns
-// the commit of origin/main.
-func buildHRDBase(t *testing.T, dir, contextContent, markersPlan, singlePlan string) string {
+// the commit of origin/main and the timestamp used.
+//
+// Invariant: refs, commit trees, parents, author/committer, messages, index,
+// and work tree match legacyBuildHRDBase.
+func buildHRDBase(t *testing.T, dir, contextContent, markersPlan, singlePlan string) hrdBase {
 	t.Helper()
 	f := newGitFixtureIn(t, dir)
-	f.write(rrSource, "m0\n")
+	entries := []fastimporttest.Entry{
+		{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte("m0\n")},
+	}
 	if contextContent != "" {
-		f.write(contextDocRepoPath, contextContent)
+		entries = append(entries, fastimporttest.Entry{Path: contextDocRepoPath, Kind: fastimporttest.Regular, Content: []byte(contextContent)})
 	}
 	if markersPlan != "" {
-		f.write(rrMarkersPlan, markersPlan)
+		entries = append(entries, fastimporttest.Entry{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(markersPlan)})
 	}
 	if singlePlan != "" {
-		f.write(rrSinglePlan, singlePlan)
+		entries = append(entries, fastimporttest.Entry{Path: rrSinglePlan, Kind: fastimporttest.Regular, Content: []byte(singlePlan)})
 	}
-	f.commit("init origin/main")
-	mb := f.rev("HEAD")
-	f.git("update-ref", "refs/remotes/origin/main", mb)
-	f.git("switch", "-q", "-c", "feature")
-	return mb
-}
-
-func (f *hrdFixture) head() string {
-	f.t.Helper()
-	return f.rev("HEAD")
+	marks := f.fastImport(
+		[]fastimporttest.Commit{{
+			Ref:     "refs/heads/main",
+			Mark:    1,
+			Message: fastMessage("init origin/main"),
+			Entries: entries,
+		}},
+		[]fastReset{
+			{ref: "refs/remotes/origin/main", from: fastimporttest.Parent{Mark: 1}},
+			{ref: "refs/heads/feature", from: fastimporttest.Parent{Mark: 1}},
+		},
+		false,
+	)
+	f.gitIn(f.repo, "checkout", "-q", "-f", "feature")
+	f.onFeature = true
+	f.srcContent = "m0\n"
+	f.srcKnown = true
+	f.setCachedRefs(marks[1], marks[1])
+	return hrdBase{mb: marks[1], lastTime: f.fastTime}
 }

 func (f *hrdFixture) work(subject string) string {
 	f.t.Helper()
+	if f.onFeature && !f.pendingWrites && f.srcKnown {
+		f.srcContent += subject + "\n"
+		return f.fastCommit(
+			"refs/heads/feature",
+			[]fastimporttest.Parent{{OID: f.head()}},
+			subject,
+			[]fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
+			true,
+		)
+	}
+	f.syncWorkTree()
 	data, err := os.ReadFile(filepath.Join(f.repo, rrSource))
 	if err != nil {
 		f.t.Fatal(err)
@@ -84,13 +124,12 @@ func (f *hrdFixture) record(subject string, body ...string) string {
 	if len(body) > 0 {
 		message += "\n\n" + strings.Join(body, "\n")
 	}
-	f.git("commit", "-q", "--allow-empty", "-m", message)
-	return f.head()
-}
-
-func (f *hrdFixture) commitAndRev(message string) string {
-	f.t.Helper()
-	f.commit(message)
+	if f.onFeature && !f.pendingWrites {
+		return f.fastCommit("refs/heads/feature", []fastimporttest.Parent{{OID: f.head()}}, message, nil, true)
+	}
+	f.syncWorkTree()
+	f.gitIn(f.repo, "commit", "-q", "--allow-empty", "-m", message)
+	f.invalidateHeadCache()
 	return f.head()
 }

@@ -104,11 +143,14 @@ func (f *hrdFixture) run(plan, target, base string) scriptRun {
 // refs/remotes/origin/main names standing for the one the launcher resolves.
 func (f *hrdFixture) runDecide(args []string) scriptRun {
 	f.t.Helper()
-	return f.runDecideTool(f.tryRevCommit("refs/remotes/origin/main"), append([]string{"high-review"}, args...), scriptRunOptions{})
+	return f.runDecideTool(f.tryRevCommit(), append([]string{"high-review"}, args...), scriptRunOptions{})
 }

-func (f *hrdFixture) tryRevCommit(ref string) string {
-	cmd := exec.Command("git", "--no-replace-objects", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
+func (f *hrdFixture) tryRevCommit() string {
+	if f.cachedOriginMainOK {
+		return f.cachedOriginMain
+	}
+	cmd := exec.Command("git", "--no-replace-objects", "rev-parse", "--verify", "--quiet", "refs/remotes/origin/main^{commit}")
 	cmd.Dir = f.repo
 	cmd.Env = f.env()
 	out, err := cmd.Output()
@@ -341,14 +383,51 @@ func TestHighReviewDecision(t *testing.T) {
 			t.Parallel()
 			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
 			c1 := f.work("step 1")
-			f.record("record 1", "Implementation model: "+f.mb[:12]+".."+c1[:12]+" claude-opus-4-7")
-			c2 := f.work("step 2")
-			f.record("record 2", "Implementation model: "+c1[:12]+".."+c2[:12]+" claude-opus-4-6, claude-opus-4-7")
-			f.write(rrMarkersPlan, markersPlanWith(t, "high")+"\n")
-			f.commit("plan only")
-			f.write("README.en.md", "updated\n")
-			f.commit("readme only")
-			f.record("empty only")
+			f.srcContent += "step 2\n"
+			mid := f.fastImport([]fastimporttest.Commit{
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    1,
+					Parents: []fastimporttest.Parent{{OID: c1}},
+					Message: fastMessage("record 1\n\nImplementation model: " + f.mb[:12] + ".." + c1[:12] + " claude-opus-4-7"),
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    2,
+					Parents: []fastimporttest.Parent{{Mark: 1}},
+					Message: fastMessage("step 2"),
+					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
+				},
+			}, nil, true)
+			c2 := mid[2]
+			f.fastImport([]fastimporttest.Commit{
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    1,
+					Parents: []fastimporttest.Parent{{OID: c2}},
+					Message: fastMessage("record 2\n\nImplementation model: " + c1[:12] + ".." + c2[:12] + " claude-opus-4-6, claude-opus-4-7"),
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    2,
+					Parents: []fastimporttest.Parent{{Mark: 1}},
+					Message: fastMessage("plan only"),
+					Entries: []fastimporttest.Entry{{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(markersPlanWith(t, "high") + "\n")}},
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    3,
+					Parents: []fastimporttest.Parent{{Mark: 2}},
+					Message: fastMessage("readme only"),
+					Entries: []fastimporttest.Entry{{Path: "README.en.md", Kind: fastimporttest.Regular, Content: []byte("updated\n")}},
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    4,
+					Parents: []fastimporttest.Parent{{Mark: 3}},
+					Message: fastMessage("empty only"),
+				},
+			}, nil, true)
 			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "NONE all-high\n")
 		})

@@ -381,13 +460,31 @@ func TestHighReviewDecision(t *testing.T) {
 		t.Run("merge commit runs", func(t *testing.T) {
 			t.Parallel()
 			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
-			f.git("switch", "-q", "-c", "side")
-			f.write("side.txt", "side\n")
-			f.commit("side work")
-			f.git("switch", "-q", "feature")
-			f.work("feature work")
-			f.git("merge", "-q", "--no-ff", "--no-edit", "side")
-			m := f.head()
+			f.srcContent += "feature work\n"
+			marks := f.fastImport([]fastimporttest.Commit{
+				{
+					Ref:     "refs/heads/side",
+					Mark:    1,
+					Parents: []fastimporttest.Parent{{OID: f.mb}},
+					Message: fastMessage("side work"),
+					Entries: []fastimporttest.Entry{{Path: "side.txt", Kind: fastimporttest.Regular, Content: []byte("side\n")}},
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    2,
+					Parents: []fastimporttest.Parent{{OID: f.mb}},
+					Message: fastMessage("feature work"),
+					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    3,
+					Parents: []fastimporttest.Parent{{Mark: 2}, {Mark: 1}},
+					Message: fastMessage("Merge branch 'side' into feature"),
+					Entries: []fastimporttest.Entry{{Path: "side.txt", Kind: fastimporttest.Regular, Content: []byte("side\n")}},
+				},
+			}, nil, true)
+			m := marks[3]
 			f.record("record", "Implementation model: "+f.mb[:12]+".."+m[:12]+" claude-opus-4-7")
 			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
 		})
@@ -400,15 +497,32 @@ func TestHighReviewDecision(t *testing.T) {
 			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
 			c1 := f.work("step 1")
 			doneLine := "High review: done " + f.mb[:12] + ".." + c1[:12] + " (critical 0, major 0, minor 2)"
-			rec := f.record("record high review", doneLine)
-			f.write("README.en.md", "doc\n")
-			readme := f.commitAndRev("update readme")
-			f.write(rrMarkersPlan, markersPlanWith(t, "high")+"\n")
-			planCommit := f.commitAndRev("update plan")
+			tail := f.fastImport([]fastimporttest.Commit{
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    1,
+					Parents: []fastimporttest.Parent{{OID: c1}},
+					Message: fastMessage("record high review\n\n" + doneLine),
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    2,
+					Parents: []fastimporttest.Parent{{Mark: 1}},
+					Message: fastMessage("update readme"),
+					Entries: []fastimporttest.Entry{{Path: "README.en.md", Kind: fastimporttest.Regular, Content: []byte("doc\n")}},
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    3,
+					Parents: []fastimporttest.Parent{{Mark: 2}},
+					Message: fastMessage("update plan"),
+					Entries: []fastimporttest.Entry{{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(markersPlanWith(t, "high") + "\n")}},
+				},
+			}, nil, true)
 			want := "SKIP " + doneLine + "\n" +
-				rec[:12] + " record high review\n" +
-				readme[:12] + " update readme\n" +
-				planCommit[:12] + " update plan\n"
+				tail[1][:12] + " record high review\n" +
+				tail[2][:12] + " update readme\n" +
+				tail[3][:12] + " update plan\n"
 			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), want)
 		})

diff --git a/internal/devscripts/review_records_test.go b/internal/devscripts/review_records_test.go
index 82206528..42d7cc5e 100644
--- a/internal/devscripts/review_records_test.go
+++ b/internal/devscripts/review_records_test.go
@@ -12,6 +12,7 @@ import (
 	"testing"

 	"github.com/isseis/yt2column/internal/doctestutil"
+	"github.com/isseis/yt2column/internal/fastimporttest"
 	"github.com/isseis/yt2column/internal/snapshottest"
 )

@@ -122,6 +123,7 @@ type rrFixture struct {
 	forms      crossCheckForms
 	contextDoc string
 	m0, mb     string
+	mainMerged string
 }

 // sibling returns a new fixture with f's forms and contextDoc, for a setup
@@ -158,8 +160,12 @@ func newRRFixture(t *testing.T, form string) *rrFixture {
 	return newRRFixtureWithContext(t, form, doctestutil.ReadDoc(t, contextPath))
 }

-// rrBase is the value of an rrFixture's shared state: the two commits of main.
-type rrBase struct{ m0, mb string }
+// rrBase is the value of an rrFixture's shared state: the two commits of main
+// and the last commit timestamp used to build them.
+type rrBase struct {
+	m0, mb   string
+	lastTime int64
+}

 // rrFixtureKind is the kind of the shared state every rrFixture starts from.
 // Its key is the content of _context.md (the plan samples are fixed files of
@@ -174,9 +180,15 @@ func newRRFixtureWithContext(t *testing.T, form, contextDoc string) *rrFixture {
 	t.Helper()
 	sn := loadRRBase(t, contextDoc)
 	base := sn.Value()
+	gf := newGitFixtureFromSnapshot(t, sn)
+	gf.fastTime = base.lastTime
+	gf.onFeature = true
+	gf.srcContent = "m0\n"
+	gf.srcKnown = true
+	gf.setCachedRefs(base.mb, base.mb)
 	return &rrFixture{
-		gitFixture: newGitFixtureFromSnapshot(t, sn),
-		form:       form, contextDoc: contextDoc, m0: base.m0, mb: base.mb,
+		gitFixture: gf,
+		form:       form, contextDoc: contextDoc, m0: base.m0, mb: base.mb, mainMerged: base.mb,
 	}
 }

@@ -191,33 +203,68 @@ func loadRRBase(t *testing.T, contextDoc string) snapshottest.Snapshot[rrBase] {
 // buildRRBase builds the repository of an rrFixture under dir: main has two
 // commits (m0, then mb, which adds the plans and _context.md when provided),
 // refs/remotes/origin/main points at mb, and the branch feature forks from it.
+//
+// Invariant: refs, commit trees, parents, author/committer, messages, index,
+// and work tree match legacyBuildRRBase.
 func buildRRBase(t *testing.T, dir, contextDoc string) rrBase {
 	t.Helper()
 	f := newGitFixtureIn(t, dir)
-	f.write(rrSource, "m0\n")
-	f.commit("m0")
-	m0 := f.rev("HEAD")
-	f.write(rrMarkersPlan, rrPlanSample(t, "markers.md"))
-	f.write(rrSinglePlan, rrPlanSample(t, "single.md"))
+	mbEntries := []fastimporttest.Entry{
+		{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(t, "markers.md"))},
+		{Path: rrSinglePlan, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(t, "single.md"))},
+	}
 	if contextDoc != "" {
-		f.write(contextDocRepoPath, contextDoc)
+		mbEntries = append(mbEntries, fastimporttest.Entry{
+			Path:    contextDocRepoPath,
+			Kind:    fastimporttest.Regular,
+			Content: []byte(contextDoc),
+		})
 	}
-	f.commit("add the plans")
-	mb := f.rev("HEAD")
-	f.git("update-ref", "refs/remotes/origin/main", mb)
-	f.git("switch", "-q", "-c", "feature")
-	return rrBase{m0: m0, mb: mb}
-}
-
-func (f *rrFixture) head() string {
-	f.t.Helper()
-	return f.rev("HEAD")
+	marks := f.fastImport(
+		[]fastimporttest.Commit{
+			{
+				Ref:     "refs/heads/main",
+				Mark:    1,
+				Message: fastMessage("m0"),
+				Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte("m0\n")}},
+			},
+			{
+				Ref:     "refs/heads/main",
+				Mark:    2,
+				Parents: []fastimporttest.Parent{{Mark: 1}},
+				Message: fastMessage("add the plans"),
+				Entries: mbEntries,
+			},
+		},
+		[]fastReset{
+			{ref: "refs/remotes/origin/main", from: fastimporttest.Parent{Mark: 2}},
+			{ref: "refs/heads/feature", from: fastimporttest.Parent{Mark: 2}},
+		},
+		false,
+	)
+	f.gitIn(f.repo, "checkout", "-q", "-f", "feature")
+	f.onFeature = true
+	f.srcContent = "m0\n"
+	f.srcKnown = true
+	f.setCachedRefs(marks[2], marks[2])
+	return rrBase{m0: marks[1], mb: marks[2], lastTime: f.fastTime}
 }

 // work commits a change to the source file with subject and returns the
 // commit.
 func (f *rrFixture) work(subject string) string {
 	f.t.Helper()
+	if f.onFeature && !f.pendingWrites && f.srcKnown {
+		f.srcContent += subject + "\n"
+		return f.fastCommit(
+			"refs/heads/feature",
+			[]fastimporttest.Parent{{OID: f.head()}},
+			subject,
+			[]fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
+			true,
+		)
+	}
+	f.syncWorkTree()
 	data, err := os.ReadFile(filepath.Join(f.repo, rrSource))
 	if err != nil {
 		f.t.Fatal(err)
@@ -227,6 +274,36 @@ func (f *rrFixture) work(subject string) string {
 	return f.head()
 }

+// workPair commits two consecutive source changes in a single fast-import
+// stream and returns both commit IDs.
+func (f *rrFixture) workPair(first, second string) (string, string) {
+	f.t.Helper()
+	if !f.onFeature || f.pendingWrites || !f.srcKnown {
+		return f.work(first), f.work(second)
+	}
+	head := f.head()
+	c1Content := f.srcContent + first + "\n"
+	c2Content := c1Content + second + "\n"
+	marks := f.fastImport([]fastimporttest.Commit{
+		{
+			Ref:     "refs/heads/feature",
+			Mark:    1,
+			Parents: []fastimporttest.Parent{{OID: head}},
+			Message: fastMessage(first),
+			Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(c1Content)}},
+		},
+		{
+			Ref:     "refs/heads/feature",
+			Mark:    2,
+			Parents: []fastimporttest.Parent{{Mark: 1}},
+			Message: fastMessage(second),
+			Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(c2Content)}},
+		},
+	}, nil, true)
+	f.srcContent = c2Content
+	return marks[1], marks[2]
+}
+
 // record makes an empty commit whose message is subject and body.
 func (f *rrFixture) record(subject string, body ...string) {
 	f.t.Helper()
@@ -234,7 +311,13 @@ func (f *rrFixture) record(subject string, body ...string) {
 	if len(body) > 0 {
 		message += "\n\n" + strings.Join(body, "\n")
 	}
-	f.git("commit", "-q", "--allow-empty", "-m", message)
+	if f.onFeature && !f.pendingWrites {
+		f.fastCommit("refs/heads/feature", []fastimporttest.Parent{{OID: f.head()}}, message, nil, true)
+		return
+	}
+	f.syncWorkTree()
+	f.gitIn(f.repo, "commit", "-q", "--allow-empty", "-m", message)
+	f.invalidateHeadCache()
 }

 // seen is a seen-range line for start..end reviewed by cli, in the form of
@@ -246,6 +329,16 @@ func (f *rrFixture) seen(start, end, cli string) string {
 // plan writes the sample to the plan at path and commits it alone.
 func (f *rrFixture) plan(path, sample string) {
 	f.t.Helper()
+	if f.onFeature && !f.pendingWrites {
+		f.fastCommit(
+			"refs/heads/feature",
+			[]fastimporttest.Parent{{OID: f.head()}},
+			"update the plan with "+sample,
+			[]fastimporttest.Entry{{Path: path, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, sample))}},
+			true,
+		)
+		return
+	}
 	f.write(path, rrPlanSample(f.t, sample))
 	f.commit("update the plan with " + sample)
 }
@@ -254,7 +347,10 @@ func (f *rrFixture) plan(path, sample string) {
 // commit.
 func (f *rrFixture) merge(side string) string {
 	f.t.Helper()
-	f.git("merge", "-q", "--no-ff", "--no-edit", side)
+	f.syncWorkTree()
+	f.srcKnown = false
+	f.gitIn(f.repo, "merge", "-q", "--no-ff", "--no-edit", side)
+	f.invalidateHeadCache()
 	return f.head()
 }

@@ -262,12 +358,13 @@ func (f *rrFixture) merge(side string) string {
 // to its own file, comes back to feature, and returns the commit.
 func (f *rrFixture) side(name, base string) string {
 	f.t.Helper()
-	f.git("switch", "-q", "-c", name, base)
-	f.write(name+".txt", name+"\n")
-	f.commit(name)
-	commit := f.head()
-	f.git("switch", "-q", "feature")
-	return commit
+	return f.fastCommit(
+		"refs/heads/"+name,
+		[]fastimporttest.Parent{{OID: base}},
+		name,
+		[]fastimporttest.Entry{{Path: name + ".txt", Kind: fastimporttest.Regular, Content: []byte(name + "\n")}},
+		false,
+	)
 }

 // mainMerge moves origin/main on by a commit adding docs/<name>.md, merges it
@@ -282,21 +379,47 @@ func (f *rrFixture) mainMerge(name string) string {

 // mainMergeFiles is mainMerge with origin/main's commit, subject name,
 // writing files (path to content) instead.
+//
+// Invariant: next advances refs/remotes/origin/main with files and merge joins
+// feature and next with git merge's default commit message, keeping the
+// confirmable-merge premise check intact. Fast-import is used only when on
+// feature with no pending writes and oldMain is already merged into feature
+// (so first's tree contains all of oldMain's files); otherwise real git merge
+// computes the three-way merge tree.
 func (f *rrFixture) mainMergeFiles(name string, files map[string]string) string {
 	f.t.Helper()
 	first := f.head()
-	f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
-	for path, content := range files {
-		f.write(path, content)
-	}
-	f.commit(name)
-	next := f.head()
-	f.git("switch", "-q", "feature")
-	f.git("update-ref", "refs/remotes/origin/main", next)
-	merge := f.merge(next)
-	parents := strings.Fields(f.git("rev-list", "--parents", "-n", "1", merge))
-	branch := strings.Fields(f.git("rev-list", merge, "^refs/remotes/origin/main"))
-	base := strings.TrimSpace(f.git("merge-base", merge, "refs/remotes/origin/main"))
+	oldMain := f.originMainOID()
+	if oldMain == "" {
+		oldMain = f.rev("refs/remotes/origin/main")
+	}
+	var next, merge string
+	if f.onFeature && !f.pendingWrites && f.mainMerged != "" && oldMain == f.mainMerged {
+		entries := fastEntriesSorted(files)
+		next = f.fastCommit("refs/remotes/origin/main", []fastimporttest.Parent{{OID: oldMain}}, name, entries, false)
+		merge = f.fastCommit(
+			"refs/heads/feature",
+			[]fastimporttest.Parent{{OID: first}, {OID: next}},
+			"Merge commit '"+next+"' into feature",
+			entries,
+			true,
+		)
+		f.mainMerged = next
+	} else {
+		f.git("switch", "-q", "-d", oldMain)
+		for path, content := range files {
+			f.write(path, content)
+		}
+		f.commit(name)
+		next = f.head()
+		f.git("update-ref", "refs/remotes/origin/main", next)
+		f.git("switch", "-q", "feature")
+		f.git("merge", "-q", "--no-ff", "--no-edit", next)
+		merge = f.head()
+	}
+	parents := strings.Fields(f.gitRaw("rev-list", "--parents", "-n", "1", merge))
+	branch := strings.Fields(f.gitRaw("rev-list", merge, "^refs/remotes/origin/main"))
+	base := strings.TrimSpace(f.gitRaw("merge-base", merge, "refs/remotes/origin/main"))
 	if len(parents) != 3 || parents[1] != first || parents[2] != next ||
 		(!slices.Contains(branch, first) && first != base) {
 		f.t.Fatalf("the merge of origin/main %v is not a confirmable merge commit, so the case checks nothing", parents)
@@ -314,7 +437,28 @@ func (f *rrFixture) mainMergeFiles(name string, files map[string]string) string
 func (f *rrFixture) unconfirmableMerge(shape string) string {
 	f.t.Helper()
 	head := f.head()
-	old := f.rev("refs/remotes/origin/main")
+	old := f.originMainOID()
+	if old == "" {
+		old = f.rev("refs/remotes/origin/main")
+	}
+	if shape == "octopus" && f.onFeature && !f.pendingWrites {
+		marks := f.fastImport([]fastimporttest.Commit{
+			{
+				Ref:     "refs/remotes/origin/main",
+				Mark:    1,
+				Parents: []fastimporttest.Parent{{OID: old}},
+				Message: fastMessage("main moves on"),
+			},
+			{
+				Ref:     "refs/heads/feature",
+				Mark:    2,
+				Parents: []fastimporttest.Parent{{OID: head}, {Mark: 1}, {OID: old}},
+				Message: fastMessage("merge octopus"),
+			},
+		}, nil, true)
+		f.mainMerged = ""
+		return marks[2]
+	}
 	next := strings.TrimSpace(f.git("commit-tree", f.rev(old+"^{tree}"), "-p", old, "-m", "main moves on"))
 	f.git("update-ref", "refs/remotes/origin/main", next)
 	var parents []string
@@ -329,6 +473,7 @@ func (f *rrFixture) unconfirmableMerge(shape string) string {
 	args := append([]string{"commit-tree", f.rev(head + "^{tree}")}, parents...)
 	merge := strings.TrimSpace(f.git(append(args, "-m", "merge "+shape)...))
 	f.git("reset", "-q", "--hard", merge)
+	f.mainMerged = ""
 	return merge
 }

@@ -338,9 +483,9 @@ func (f *rrFixture) unconfirmableMerge(shape string) string {
 func (f *rrFixture) partial(ids ...string) []string {
 	f.t.Helper()
 	out := []string{"PARTIAL " + strconv.Itoa(len(ids))}
-	for c := range strings.FieldsSeq(f.git("rev-list", "--reverse", "HEAD", "^refs/remotes/origin/main")) {
+	for c := range strings.FieldsSeq(f.gitRaw("rev-list", "--reverse", "HEAD", "^refs/remotes/origin/main")) {
 		if slices.Contains(ids, c) {
-			subject := strings.TrimSpace(f.git("log", "-1", "--format=%s", c))
+			subject := strings.TrimSpace(f.gitRaw("log", "-1", "--format=%s", c))
 			out = append(out, c[:12]+" "+subject)
 		}
 	}
@@ -413,6 +558,35 @@ const rrReq = "docs/tasks/0001_markers/01_requirements.md"
 // Only the last commit is unseen unless it is a bookkeeping commit.
 func bookkept(before, after string) func(f *rrFixture) []string {
 	return func(f *rrFixture) []string {
+		if f.onFeature && !f.pendingWrites && f.srcKnown {
+			f.srcContent += "c1\n"
+			c1 := f.fastCommit(
+				"refs/heads/feature",
+				[]fastimporttest.Parent{{OID: f.head()}},
+				"c1",
+				[]fastimporttest.Entry{
+					{Path: rrReq, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, before))},
+					{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)},
+				},
+				true,
+			)
+			marks := f.fastImport([]fastimporttest.Commit{
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    1,
+					Parents: []fastimporttest.Parent{{OID: c1}},
+					Message: fastMessage("record\n\n" + f.seen(f.mb, c1, "coderabbit")),
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    2,
+					Parents: []fastimporttest.Parent{{Mark: 1}},
+					Message: fastMessage("bookkeeping"),
+					Entries: []fastimporttest.Entry{{Path: rrReq, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, after))}},
+				},
+			}, nil, true)
+			return []string{"none", marks[2]}
+		}
 		f.write(rrReq, rrPlanSample(f.t, before))
 		c1 := f.work("c1")
 		f.record("record", f.seen(f.mb, c1, "coderabbit"))
@@ -926,11 +1100,34 @@ func coverageCases() []rrCase {
 		// One seen-range line over the whole branch sees the commits of the
 		// earlier phase groups, which no record of their own covers.
 		{name: "branch-wide seen range over earlier phase groups", setup: func(f *rrFixture) []string {
-			f.work("group 1")
-			f.record("implementation record", "Implementation model: x")
-			f.work("group 2")
-			f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
-			return rrNone(f, "")
+			head := f.head()
+			s1 := f.srcContent + "group 1\n"
+			s2 := s1 + "group 2\n"
+			marks := f.fastImport([]fastimporttest.Commit{
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    1,
+					Parents: []fastimporttest.Parent{{OID: head}},
+					Message: fastMessage("group 1"),
+					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(s1)}},
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    2,
+					Parents: []fastimporttest.Parent{{Mark: 1}},
+					Message: fastMessage("implementation record\n\nImplementation model: x"),
+				},
+				{
+					Ref:     "refs/heads/feature",
+					Mark:    3,
+					Parents: []fastimporttest.Parent{{Mark: 2}},
+					Message: fastMessage("group 2"),
+					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(s2)}},
+				},
+			}, nil, true)
+			f.srcContent = s2
+			rec := f.fastCommit("refs/heads/feature", []fastimporttest.Parent{{OID: marks[3]}}, "record\n\n"+f.seen(f.mb, marks[3], "coderabbit"), nil, true)
+			return []string{"none", rec}
 		}, want: rrAll},
 		// The cross-check records coverage counts, by SIDE.
 		{name: "heavy run record at heavy", setup: func(f *rrFixture) []string {
@@ -1315,26 +1512,118 @@ func rrConfigScenarios() []rrConfigScenario {
 // plan checkbox commit, a seen commit, and an unseen commit whose file name
 // and subject are not ASCII (so core.quotePath and i18n.logOutputEncoding
 // change plain git's output).
+//
+// Invariant: commits, messages, author/committer, index, and work tree match
+// legacyRRConfigBranch.
 func rrConfigBranch(f *rrFixture) []string {
+	if !f.srcKnown {
+		f.syncWorkTree()
+		data, err := os.ReadFile(filepath.Join(f.repo, rrSource))
+		if err != nil {
+			f.t.Fatal(err)
+		}
+		f.srcContent = string(data)
+		f.srcKnown = true
+	}
 	// The attribute names a driver only the diff driver scenario defines.
-	f.write(".gitattributes", "*.md diff=upper\n")
-	f.commit("attributes")
-	f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
-	f.plan(rrMarkersPlan, "markers-created.md")
-	c := f.work("c1")
-	f.record("record", f.seen(f.mb, c, "coderabbit"))
-	f.write("caf\u00e9.txt", "x\n")
-	f.commit("unseen caf\u00e9")
-	return rrNone(f, rrMarkersPlan)
+	attrOID := f.fastCommit(
+		"refs/heads/feature",
+		[]fastimporttest.Parent{{OID: f.head()}},
+		"attributes",
+		[]fastimporttest.Entry{{Path: ".gitattributes", Kind: fastimporttest.Regular, Content: []byte("*.md diff=upper\n")}},
+		true,
+	)
+	f.srcContent += "c1\n"
+	mid := f.fastImport([]fastimporttest.Commit{
+		{
+			Ref:     "refs/heads/feature",
+			Mark:    1,
+			Parents: []fastimporttest.Parent{{OID: attrOID}},
+			Message: fastMessage("record\n\n" + f.seen(f.mb, attrOID, "coderabbit")),
+		},
+		{
+			Ref:     "refs/heads/feature",
+			Mark:    2,
+			Parents: []fastimporttest.Parent{{Mark: 1}},
+			Message: fastMessage("update the plan with markers-created.md"),
+			Entries: []fastimporttest.Entry{{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, "markers-created.md"))}},
+		},
+		{
+			Ref:     "refs/heads/feature",
+			Mark:    3,
+			Parents: []fastimporttest.Parent{{Mark: 2}},
+			Message: fastMessage("c1"),
+			Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
+		},
+	}, nil, true)
+	tail := f.fastImport([]fastimporttest.Commit{
+		{
+			Ref:     "refs/heads/feature",
+			Mark:    1,
+			Parents: []fastimporttest.Parent{{OID: mid[3]}},
+			Message: fastMessage("record\n\n" + f.seen(f.mb, mid[3], "coderabbit")),
+		},
+		{
+			Ref:     "refs/heads/feature",
+			Mark:    2,
+			Parents: []fastimporttest.Parent{{Mark: 1}},
+			Message: fastMessage("unseen caf\u00e9"),
+			Entries: []fastimporttest.Entry{{Path: "caf\u00e9.txt", Kind: fastimporttest.Regular, Content: []byte("x\n")}},
+		},
+	}, nil, true)
+	f.syncWorkTree()
+	return []string{"none", tail[2], rrMarkersPlan}
 }

 // rrConfigGroup is the shared state of one group of configuration scenarios:
-// the branch the build made, the arguments it returned, and the commits of
-// the fixture it started from. The repository is under "state/repo" of the
-// snapshot's directory.
+// the branch the build made, the arguments it returned, the commits of the
+// fixture it started from, and the fixture metadata (cached refs and lazy
+// fast-import state) observed at the end of the build. The repository is
+// under "state/repo" of the snapshot's directory.
 type rrConfigGroup struct {
-	args   []string
-	m0, mb string
+	args          []string
+	m0, mb        string
+	head          string
+	originMain    string
+	mainMerged    string
+	fastTime      int64
+	workTreeDirty bool
+	pendingWrites bool
+	onFeature     bool
+	srcContent    string
+	srcKnown      bool
+}
+
+func snapshotConfigGroup(f *rrFixture, args []string) rrConfigGroup {
+	g := rrConfigGroup{
+		args:          args,
+		m0:            f.m0,
+		mb:            f.mb,
+		mainMerged:    f.mainMerged,
+		fastTime:      f.fastTime,
+		workTreeDirty: f.workTreeDirty,
+		pendingWrites: f.pendingWrites,
+		onFeature:     f.onFeature,
+		srcContent:    f.srcContent,
+		srcKnown:      f.srcKnown,
+	}
+	if f.cachedHeadOK {
+		g.head = f.cachedHead
+	}
+	if f.cachedOriginMainOK {
+		g.originMain = f.cachedOriginMain
+	}
+	return g
+}
+
+func applyConfigGroupState(gf *gitFixture, g rrConfigGroup) {
+	gf.fastTime = g.fastTime
+	gf.workTreeDirty = g.workTreeDirty
+	gf.pendingWrites = g.pendingWrites
+	gf.onFeature = g.onFeature
+	gf.srcContent = g.srcContent
+	gf.srcKnown = g.srcKnown
+	gf.setCachedRefs(g.head, g.originMain)
 }

 // rrConfigGroupKind is the kind of the group branches. Decide is not run
@@ -1357,7 +1646,7 @@ func loadRRConfigGroup(t *testing.T, groupKey []string, form string, forms cross
 	return snapshottest.Load(t, snapshotStore, rrConfigGroupKind, groupKey, func(bt *testing.T, dir string) rrConfigGroup {
 		f := newRRBuildFixture(bt, dir, form, forms, contextDoc)
 		args := build(f)
-		return rrConfigGroup{args: args, m0: f.m0, mb: f.mb}
+		return snapshotConfigGroup(f, args)
 	})
 }

@@ -1370,9 +1659,14 @@ func newRRBuildFixture(bt *testing.T, dir, form string, forms crossCheckForms, c
 	stateDir := filepath.Join(dir, "state")
 	bs.CopyTo(bt, stateDir)
 	b := bs.Value()
+	gf := &gitFixture{
+		t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(stateDir, "repo"),
+		fastTime: b.lastTime, onFeature: true, srcContent: "m0\n", srcKnown: true,
+	}
+	gf.setCachedRefs(b.mb, b.mb)
 	return &rrFixture{
-		gitFixture: &gitFixture{t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(stateDir, "repo")},
-		form:       form, forms: forms, contextDoc: contextDoc, m0: b.m0, mb: b.mb,
+		gitFixture: gf,
+		form:       form, forms: forms, contextDoc: contextDoc, m0: b.m0, mb: b.mb, mainMerged: b.mb,
 	}
 }

@@ -1380,9 +1674,11 @@ func newRRBuildFixture(bt *testing.T, dir, form string, forms crossCheckForms, c
 func rrFixtureOverGroup(t *testing.T, sn snapshottest.Snapshot[rrConfigGroup], form string, forms crossCheckForms, contextDoc string) *rrFixture {
 	t.Helper()
 	g := sn.Value()
+	gf := newGitFixtureFromSnapshotAt(t, sn, "state/repo")
+	applyConfigGroupState(gf, g)
 	return &rrFixture{
-		gitFixture: newGitFixtureFromSnapshotAt(t, sn, "state/repo"),
-		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb,
+		gitFixture: gf,
+		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb, mainMerged: g.mainMerged,
 	}
 }

@@ -1447,9 +1743,11 @@ func rrFixtureOverGroupAt(bt *testing.T, sn snapshottest.Snapshot[rrConfigGroup]
 	copyDir := filepath.Join(dir, "state")
 	sn.CopyTo(bt, copyDir)
 	g := sn.Value()
+	gf := &gitFixture{t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(copyDir, "state", "repo")}
+	applyConfigGroupState(gf, g)
 	return &rrFixture{
-		gitFixture: &gitFixture{t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(copyDir, "state", "repo")},
-		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb,
+		gitFixture: gf,
+		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb, mainMerged: g.mainMerged,
 	}
 }

@@ -1516,7 +1814,8 @@ func loadRRCase(t *testing.T, key []string, c rrCase, form string, forms crossCh
 	t.Helper()
 	return snapshottest.Load(t, snapshotStore, rrCaseKind, key, func(bt *testing.T, dir string) rrConfigGroup {
 		bf := newRRBuildFixture(bt, dir, form, forms, contextDoc)
-		return rrConfigGroup{args: c.setup(bf), m0: bf.m0, mb: bf.mb}
+		args := c.setup(bf)
+		return snapshotConfigGroup(bf, args)
 	})
 }

@@ -1928,6 +2227,16 @@ func (f *rrFixture) localFixesAfterAttempt(start, end string) string {
 // readme commits a change to README.en.md alone.
 func (f *rrFixture) readme(content string) {
 	f.t.Helper()
+	if f.onFeature && !f.pendingWrites {
+		f.fastCommit(
+			"refs/heads/feature",
+			[]fastimporttest.Parent{{OID: f.head()}},
+			"sync README.en.md",
+			[]fastimporttest.Entry{{Path: "README.en.md", Kind: fastimporttest.Regular, Content: []byte(content)}},
+			true,
+		)
+		return
+	}
 	f.write("README.en.md", content)
 	f.commit("sync README.en.md")
 }
@@ -2126,60 +2435,51 @@ func crossCheckCases() []rrCase {
 		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.rev("HEAD~3")} }},
 		// The fixes of the same run.
 		{name: "fix inside a seen range of the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "coderabbit"))
 			return launch(f)
 		}, want: rrValid},
 		{name: "fix inside a not-run line of the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.fableRun(f.mb, c1), f.localNotRun(c1, fix))
 			return launch(f)
 		}, want: rrValid},
 		{name: "fix inside a fixes-after-the-attempt line of the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.localFixesAfterAttempt(c1, fix))
 			return launch(f)
 		}, want: rrValid},
 		{name: "fix inside a Cross-check fixes line of the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.crossCheckFixes(c1, fix))
 			return launch(f)
 		}, want: rrValid},
 		{name: "fix inside a Cross-check fixes line before a merge", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.crossCheckFixes(f.mb, fix))
 			f.mainMerge("m2")
 			return launch(f)
 		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
 		{name: "fix inside a Merge gate fixes line of the record's commit rejected", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.mergeGateFixes(c1, fix))
 			return launch(f)
 		}, want: rrMissing("HEAD~2")},
 		{name: "fix inside a malformed Cross-check fixes line rejected", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			line := f.crossCheckFixes(c1, fix)
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"),
 				"  "+line, line+" extra", "see "+line)
 			return launch(f)
 		}, want: rrMissing("HEAD~2")},
 		{name: "fix inside a local not-run line with nested parentheses", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"),
 				f.localNotRunKind(c1, fix, "other (retry)"))
 			return launch(f)
 		}, want: rrValid},
 		{name: "fix inside a malformed local not-run line rejected", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			base := f.localNotRun(c1, fix)
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"),
 				strings.TrimSuffix(base, ")"),
@@ -2187,39 +2487,33 @@ func crossCheckCases() []rrCase {
 			return launch(f)
 		}, want: rrMissing("HEAD~2")},
 		{name: "fix inside a Cross-check fixes line of a later commit rejected", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"))
 			f.record("fixes", f.crossCheckFixes(c1, fix))
 			return launch(f)
 		}, want: rrMissing("HEAD~3")},
 		{name: "fix inside a codex seen range of the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"))
 			return launch(f)
 		}, want: rrMissing("HEAD~2")},
 		{name: "fix with codex and coderabbit seen ranges on the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"), f.seen(f.mb, fix, "coderabbit"))
 			return launch(f)
 		}, want: rrValid},
 		{name: "fix with codex seen range and not-run line on the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"), f.localNotRun(c1, fix))
 			return launch(f)
 		}, want: rrValid},
 		{name: "fix outside every range of the record's commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			f.work("fix")
+			c1, _ := f.workPair("c1", "fix")
 			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, c1, "coderabbit"))
 			return launch(f)
 		}, want: rrMissing("HEAD~2")},
 		{name: "fix inside a range of a later commit", setup: func(f *rrFixture) []string {
-			c1 := f.work("c1")
-			fix := f.work("fix")
+			c1, fix := f.workPair("c1", "fix")
 			f.record("record", f.fableRun(f.mb, c1))
 			f.record("record", f.seen(f.mb, fix, "coderabbit"))
 			return launch(f)
@@ -3461,7 +3755,7 @@ func crossCheckFixesCases() []rrCase {
 	list := func(f *rrFixture, ids ...string) []string {
 		out := []string{"LIST " + strconv.Itoa(len(ids))}
 		for _, id := range ids {
-			subject := strings.TrimSpace(f.git("log", "-1", "--format=%s", id))
+			subject := strings.TrimSpace(f.gitRaw("log", "-1", "--format=%s", id))
 			out = append(out, id[:12]+" "+subject)
 		}
 		return out
unchanged: PASS
````

-   目視確認結果（`3f36e81b..47b507f1`）: `internal/decide/*_test.go` の変更は 0 件、`internal/devscripts/*_test.go` の変更はすべてフィクスチャ履歴生成・ref キャッシュ・温めたキャッシュ（`57275213` の種ファイル残存検査の強化を含む）・新規 `fixture_cache_test.go` のみで、`decide` の期待出力・終了コード・隔離の検証に変更がないことを確認した。
-   AC-14: `TestDecideLauncherBash32/bin-bash-3` は空キャッシュのまま実 `/bin/bash` で実行される。
-   AC-15: 対象ファイルの全 git 設定シナリオ（`checkConfigScenarios`、`TestClassifyIgnoresGitConfiguration`、`TestDiffIgnoresUserGitConfig`、`TestPushReviewed/explicit_refspec` 等）は設定を入れた実リポジトリでツールを走らせる構造を維持した。
-   **AC-13 前提の検査の壊し確認一覧（PR-2）:**

| コミット | 対象・前提の検査 | 壊し方と失敗結果 |
|---|---|---|
| `3441c459` | `internal/fastimporttest` 出力整合・入力拒否 | 根リセット省略、`EntryKind` 零値許容、`Parent` 不正許容、パス内 NUL 許容のいずれも該当テストが失敗 |
| `ebb385bb` | `review_records_test.go` `mainMergeFiles`（confirmable merge 前提） | 親の順序を入れ替え → `is not a confirmable merge commit, so the case checks nothing` で失敗 |
| `ebb385bb` | `review_records_test.go` `rrConfigBranch`（`core.quotePath` 変化前提） | 非 ASCII パスを ASCII へ変更 → `core.quotePath does not change plain git's output ..., so the scenario checks nothing` で失敗 |
| `e2afef80` | `internal/fixprguard/review_test.go` `TestPushReviewed/head_moved_after_the_check`（push 前 HEAD 移動前提） | `Before` フックを no-op 化 → `HEAD did not move before the push` で失敗 |
| `2d7d7f4a` | `internal/devscripts/fixture_cache_test.go` ref キャッシュ無効化 | `invalidateRefCache` / `invalidateHeadCache` を no-op 化 → 全 5 無効化サブテストが失敗 |
| `4d9619f1` | `internal/devscripts/decide_launcher_test.go` 温めたキャッシュ前提（コピー欠落） | `sn.CopyTo` を省略 → `has 0 hex files, want 415` で失敗 |
| `4d9619f1` | `internal/devscripts/decide_launcher_test.go` 温めたキャッシュ前提（別 run-ID 配置） | 誤った run-ID ディレクトリへ配置 → 事前検査（`entries = [clean-1-wrong], want only [clean-1]`）および事後検査（`entries = [clean-1 clean-1-wrong]`）で失敗 |
| `4d9619f1` | `internal/devscripts/decide_launcher_test.go` 種ビルドの作業ツリー/`PATH` 非書込 | 種ビルド中に作業ツリーまたは `callerGoBin` へ書き込み → `buildWarmLauncherCache` が失敗し依存ケースすべてへ伝播 |
| クロスチェックの修正 | `internal/devscripts/decide_launcher_test.go` 温めたキャッシュ前提（種のファイルがビルド後も残る） | ビルド前に実行のディレクトリを空にする → `seed file ... is gone after the build, so the build did not reuse the copy` で失敗。この検査を外すと、増えたファイルの数の検査だけでは通ることも確かめた |

クロスチェックの部分レビューの指摘を受けて、`ebb385bb` が準備を流れに移した `review_records_test.go` の付録 C の前提の検査のうち、上の 2 件のほかの検査も崩した（クロスチェックの後に実施。行は今のファイルの行）。どれも、ケースの名前を指定してテストを走らせると、その検査のメッセージで失敗した。

| 前提の検査 | 壊し方と失敗結果 |
|---|---|
| `:984` replace ref が普通の git から c1 の変更を隠す（付録 C の `:503`） | `git replace` を外す → `the replace ref does not hide c1's change from plain git` で失敗 |
| `:1409` 属性で普通の git が計画をバイナリとして示す（同 `:741`） | 属性を `*.txt binary` に変える → `the attributes do not make plain git show the plan as binary` で失敗 |
| `:2521` x の親が m2 で merge-base が m3 である（同 `:1586`） | `side` の起点を m3 に変える → `x's parent is not m2 or the merge-base is not m3` で失敗 |
| `:2604` 属性で普通の git が計画をバイナリとして示す（同 `:1669`） | 属性を `*.txt binary` に変える → `:1409` と同じメッセージで失敗 |
| `:3026` replace ref がマージの 2 つめの親を変える（同 `:2054`） | `git replace --graft` を外す → `the replace ref does not change the merge's second parent for plain git` で失敗 |
| `:3041` graft のファイルがマージの 2 つめの親を変える（同 `:2069`） | graft のファイルを書かない → `the grafts file does not change the merge's second parent for plain git` で失敗 |
| `:3067` 作ったコミットの親を git がちょうど 1 つ読む（同 `:2095`） | 2 つめの `parent` の行を `author` の前に移す → `git reads 2 parents of the crafted commit, not one` で失敗 |

#### PR-3 の差分確認（AC-13・AC-16・AC-18・AC-19）

-   **`_checks/unchanged.sh` の実行と出力（AC-16・AC-18・AC-19）:**
    -   Merge-base: `8a503ebd1deaf332edeca6aad39c017d30b49fe2`
    -   Compared commit: `0575e4572c165e2c5e84668324ad73197de5e825`
    -   実行コマンド: `bash docs/tasks/0141_test_spawn_reduction/_checks/unchanged.sh 8a503ebd1deaf332edeca6aad39c017d30b49fe2 0575e4572c165e2c5e84668324ad73197de5e825`
    -   PR を作る前の確かめで、走らせ直した。前の記録（merge-base `50e4e46e`、head `65a3dfd1`）の後に、PR を作る前のレビューの指摘でテストのファイルを変えた（`ba7989f6`・`2604cee3`・`02ad0025`）ためである。前の記録の head `65a3dfd1` と、その前の取り込みの後の head `bf427107` でも、`unchanged: PASS` だった。

````text
base: 8a503ebd1deaf332edeca6aad39c017d30b49fe2
head: 0575e4572c165e2c5e84668324ad73197de5e825
makefile_and_workflows: unchanged
const_protocol: unchanged (3 declarations)
decide_test_files (19):
  internal/decide/adr_candidates_test.go
  internal/decide/decide_test.go
  internal/decide/fixpr_route_test.go
  internal/decide/harness_mapping_test.go
  internal/decide/high_review_test.go
  internal/decide/memo_test.go
  internal/decide/merge_compute_test.go
  internal/decide/model_families_test.go
  internal/decide/object_batch_test.go
  internal/decide/object_read_guard_test.go
  internal/decide/relay_inputs_test.go
  internal/decide/review_records_test.go
  internal/decide/worktree_state_test.go
  internal/devscripts/adr_candidates_docs_test.go
  internal/devscripts/decide_launcher_test.go
  internal/devscripts/fixture_cache_test.go
  internal/devscripts/gitfixture_helpers_test.go
  internal/devscripts/high_review_decision_test.go
  internal/devscripts/review_records_test.go
== decide test diff hunks ==
diff --git a/internal/decide/high_review_test.go b/internal/decide/high_review_test.go
index d6791856..ef6b9978 100644
--- a/internal/decide/high_review_test.go
+++ b/internal/decide/high_review_test.go
@@ -187,23 +187,24 @@ func TestHighReviewGitExit128IsContractFailure(t *testing.T) {
 		const fakeRefName = "deadbeefcafe"
 		f.git("branch", fakeRefName, c1)
 		inv, _, _ := f.inv(c1)
-		g := newGitClient(f.dir, gitEnv(inv), highReviewGitOverrides)
+		g := batchedClient(t, inv, f.dir, highReviewGitOverrides)

-		if id, ok, err := resolveShortCommit(context.Background(), g, c1[:12]); id != c1 || !ok || err != nil {
+		if id, ok, err := resolveShortCommit(g, c1[:12]); id != c1 || !ok || err != nil {
 			t.Errorf("resolveShortCommit(known) = (%q, %v, %v), want (%q, true, nil)", id, ok, err, c1)
 		}
-		if id, ok, err := resolveShortCommit(context.Background(), g, "000000000000"); id != "" || ok || err != nil {
+		if id, ok, err := resolveShortCommit(g, "000000000000"); id != "" || ok || err != nil {
 			t.Errorf("resolveShortCommit(unknown) = (%q, %v, %v), want (\"\", false, nil)", id, ok, err)
 		}
-		if id, ok, err := resolveShortCommit(context.Background(), g, fakeRefName); id != c1 || !ok || err != nil {
+		if id, ok, err := resolveShortCommit(g, fakeRefName); id != c1 || !ok || err != nil {
 			t.Errorf("resolveShortCommit(12-hex branch ref) = (%q, %v, %v), want (%q, true, nil)", id, ok, err, c1)
 		}
-		// Running rev-parse inside a non-git directory exits 128.
-		gNonGit := newGitClient(t.TempDir(), gitEnv(inv), highReviewGitOverrides)
-		id, ok, err := resolveShortCommit(context.Background(), gNonGit, c1[:12])
-		exitErr, hasExit := errors.AsType[*cmdrunner.ExitError](err)
-		if id != "" || ok || !errors.Is(err, errGit) || !hasExit || exitErr.Code != 128 {
-			t.Errorf("resolveShortCommit(non-git) = (%q, %v, %v), want (\"\", false, errGit wrapping exit 128)", id, ok, err)
+		// git cat-file --batch inside a non-git directory fails (git exits
+		// 128) before it answers; the read is errGit, never "not found".
+		// The subtest keeps its name, though it no longer checks the exit
+		// code, so the set of test names stays the same.
+		gNonGit := batchedClient(t, inv, t.TempDir(), highReviewGitOverrides)
+		if id, ok, err := resolveShortCommit(gNonGit, c1[:12]); id != "" || ok || !errors.Is(err, errGit) {
+			t.Errorf("resolveShortCommit(non-git) = (%q, %v, %v), want (\"\", false, errGit)", id, ok, err)
 		}
 	})

diff --git a/internal/decide/memo_test.go b/internal/decide/memo_test.go
new file mode 100644
index 00000000..a8b583d5
--- /dev/null
+++ b/internal/decide/memo_test.go
@@ -0,0 +1,154 @@
+//go:build test
+
+package decide
+
+import (
+	"context"
+	"errors"
+	"strings"
+	"testing"
+
+	"github.com/isseis/yt2column/internal/cmdrunner"
+)
+
+// watchedRunner counts the git commands whose arguments hold match and
+// fails the next failNext of them without running them.
+type watchedRunner struct {
+	inner    cmdrunner.InputRunner
+	match    []string
+	calls    int
+	failNext int
+}
+
+var errInjected = errors.New("injected failure")
+
+func (w *watchedRunner) watch(args []string) error {
+	if !hasArgs(args, w.match) {
+		return nil
+	}
+	w.calls++
+	if w.failNext > 0 {
+		w.failNext--
+		return errInjected
+	}
+	return nil
+}
+
+func (w *watchedRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
+	if err := w.watch(args); err != nil {
+		return nil, err
+	}
+	return w.inner.Run(ctx, name, args...)
+}
+
+func (w *watchedRunner) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
+	if err := w.watch(args); err != nil {
+		return nil, err
+	}
+	return w.inner.RunInput(ctx, stdin, name, args...)
+}
+
+// memoState returns a state on a repository with commits c1 and c2 = c1's
+// child and an orphan commit x, whose git commands matching match go
+// through the returned runner.
+func memoState(t *testing.T, match ...string) (s *rrState, w *watchedRunner, c1, c2, x string) {
+	t.Helper()
+	f := newRepoFixture(t)
+	f.write("a.txt", []byte("1\n"))
+	c1 = f.commit("c1")
+	f.write("a.txt", []byte("2\n"))
+	c2 = f.commit("c2")
+	f.git("switch", "-q", "--orphan", "other")
+	f.write("b.txt", []byte("x\n"))
+	x = f.commit("x")
+	inv, _, _ := f.inv(c1)
+	g := batchedClient(t, inv, f.dir, reviewRecordsGitOverrides)
+	w = &watchedRunner{inner: g.runner, match: match}
+	g.runner = w
+	return &rrState{g: g, refs: map[string]struct{}{}}, w, c1, c2, x
+}
+
+// TestRRStateIsAncestorKept checks that isAncestor runs git once per
+// question, keyed by both commits, and keeps no failure.
+func TestRRStateIsAncestorKept(t *testing.T) {
+	t.Parallel()
+	ctx := context.Background()
+	t.Run("answers", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, c2, x := memoState(t, "merge-base", "--is-ancestor")
+		// Each pair shares one commit with an earlier pair in the same
+		// place, so a key of either commit alone returns a wrong answer.
+		questions := []struct {
+			ancestor, descendant string
+			want                 bool
+		}{{c1, c2, true}, {c1, x, false}, {x, c2, false}, {c2, c1, false}}
+		for round := range 2 {
+			for _, q := range questions {
+				if got, err := s.isAncestor(ctx, q.ancestor, q.descendant); err != nil || got != q.want {
+					t.Errorf("round %d: isAncestor(%.7s, %.7s) = %v, %v; want %v", round, q.ancestor, q.descendant, got, err, q.want)
+				}
+			}
+		}
+		if w.calls != len(questions) {
+			t.Errorf("git ran %d times for %d questions asked twice, want once each", w.calls, len(questions))
+		}
+	})
+	t.Run("failure", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, c2, _ := memoState(t, "merge-base", "--is-ancestor")
+		w.failNext = 1
+		if _, err := s.isAncestor(ctx, c1, c2); !errors.Is(err, errGit) {
+			t.Fatalf("first isAncestor = %v, want errGit", err)
+		}
+		if got, err := s.isAncestor(ctx, c1, c2); err != nil || !got {
+			t.Errorf("isAncestor after a failure = %v, %v; want the answer git gives", got, err)
+		}
+		if w.calls != 2 {
+			t.Errorf("git ran %d times, want twice: a failure is not kept", w.calls)
+		}
+	})
+}
+
+// TestRRStateResolve12Kept checks that resolve12 asks git once per prefix,
+// keyed by the whole prefix, and keeps no failure.
+func TestRRStateResolve12Kept(t *testing.T) {
+	t.Parallel()
+	ctx := context.Background()
+	t.Run("answers", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, c2, _ := memoState(t, "rev-parse")
+		// Prefixes of two commits and of no object, each asked twice: a
+		// key that does not tell the prefixes apart returns another
+		// prefix's answer.
+		none := strings.Repeat("f", 12)
+		if strings.HasPrefix(c1, none) || strings.HasPrefix(c2, none) {
+			t.Fatal("a commit starts with the prefix of no object, so the case checks nothing")
+		}
+		want := map[string]resolvedPrefix{c1[:12]: {c1, true}, c2[:12]: {c2, true}, none: {"", false}}
+		for round := range 2 {
+			for _, p := range []string{c1[:12], c2[:12], none} {
+				id, ok, err := s.resolve12(ctx, p)
+				if err != nil || id != want[p].id || ok != want[p].ok {
+					t.Errorf("round %d: resolve12(%s) = %q, %v, %v; want %+v", round, p, id, ok, err, want[p])
+				}
+			}
+		}
+		if w.calls != len(want) {
+			t.Errorf("git rev-parse ran %d times for %d prefixes asked twice, want once each", w.calls, len(want))
+		}
+	})
+	t.Run("failure", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, _, _ := memoState(t, "rev-parse")
+		w.failNext = 1
+		if _, _, err := s.resolve12(ctx, c1[:12]); !errors.Is(err, errGit) {
+			t.Fatalf("first resolve12 = %v, want errGit", err)
+		}
+		if id, ok, err := s.resolve12(ctx, c1[:12]); err != nil || !ok || id != c1 {
+			t.Errorf("resolve12 after a failure = %q, %v, %v; want %s", id, ok, err, c1)
+		}
+		if w.calls != 2 {
+			t.Errorf("git rev-parse ran %d times, want twice: a failure is not kept", w.calls)
+		}
+	})
+}
diff --git a/internal/decide/merge_compute_test.go b/internal/decide/merge_compute_test.go
index dbf6cf91..092e069a 100644
--- a/internal/decide/merge_compute_test.go
+++ b/internal/decide/merge_compute_test.go
@@ -90,7 +90,12 @@ func (m mergeShape) state(t *testing.T, dir, head string) *rrState {
 	if dir != "" {
 		inv.Dir = dir
 	}
-	s, err := loadBranch(context.Background(), inv, head, "")
+	slot := newBatchSlot(context.Background(), inv)
+	t.Cleanup(func() {
+		var err error
+		slot.closeInto(&err)
+	})
+	s, err := loadBranch(context.Background(), inv, slot, head, "")
 	if err != nil {
 		t.Fatalf("loadBranch: %v", err)
 	}
diff --git a/internal/decide/object_batch_test.go b/internal/decide/object_batch_test.go
new file mode 100644
index 00000000..5ced5a39
--- /dev/null
+++ b/internal/decide/object_batch_test.go
@@ -0,0 +1,424 @@
+//go:build test
+
+package decide
+
+import (
+	"bytes"
+	"context"
+	"errors"
+	"strings"
+	"testing"
+)
+
+// fakeStream answers a batch with fixed output and records what the batch
+// wrote and how it was stopped.
+type fakeStream struct {
+	out     *bytes.Reader
+	written bytes.Buffer
+	closes  int
+	kills   int
+}
+
+func newFakeStream(out string) *fakeStream { return &fakeStream{out: bytes.NewReader([]byte(out))} }
+
+func (f *fakeStream) Write(p []byte) (int, error) { return f.written.Write(p) }
+func (f *fakeStream) Read(p []byte) (int, error)  { return f.out.Read(p) }
+func (f *fakeStream) Close() error                { f.closes++; return nil }
+func (f *fakeStream) Kill() error                 { f.kills++; return nil }
+
+const (
+	batchTestID  = "0123456789abcdef0123456789abcdef01234567"
+	batchOtherID = "89abcdef0123456789abcdef0123456789abcdef"
+)
+
+// TestCatFileBatchAnswers reads one answer of each accepted form and of
+// each rejected form of the architecture's table through a fake process.
+func TestCatFileBatchAnswers(t *testing.T) {
+	t.Parallel()
+	accepted := []struct {
+		name, query, out string
+		want             batchResult
+	}{
+		{"found", "HEAD", batchTestID + " blob 3\nabc\n", batchResult{kind: batchFound, id: batchTestID, objType: "blob", content: []byte("abc")}},
+		{"found empty", "HEAD", batchTestID + " tree 0\n\n", batchResult{kind: batchFound, id: batchTestID, objType: "tree", content: []byte{}}},
+		{"found by its ID", batchTestID, batchTestID + " commit 1\nx\n", batchResult{kind: batchFound, id: batchTestID, objType: objectCommit, content: []byte("x")}},
+		{"found tag", "v1", batchTestID + " tag 1\nx\n", batchResult{kind: batchFound, id: batchTestID, objType: "tag", content: []byte("x")}},
+		{"missing", "a b", "a b missing\n", batchResult{kind: batchMissing}},
+		{"ambiguous", "0123", "0123 ambiguous\n", batchResult{kind: batchAmbiguous}},
+	}
+	for _, c := range accepted {
+		t.Run(c.name, func(t *testing.T) {
+			t.Parallel()
+			fs := newFakeStream(c.out)
+			b := newCatFileBatch(context.Background(), fs)
+			got, err := b.read(c.query)
+			if err != nil || got.kind != c.want.kind || got.id != c.want.id || got.objType != c.want.objType || !bytes.Equal(got.content, c.want.content) {
+				t.Fatalf("read = %+v, %v; want %+v", got, err, c.want)
+			}
+			if fs.written.String() != c.query+"\n" {
+				t.Errorf("written = %q, want the query and LF", fs.written.String())
+			}
+			if err := b.close(); err != nil || fs.closes != 1 || fs.kills != 0 {
+				t.Errorf("close = %v with %d closes, %d kills; want one Close", err, fs.closes, fs.kills)
+			}
+		})
+	}
+
+	long := strings.Repeat("x", len("HEAD")+batchHeaderSlack+1)
+	rejected := []struct{ name, query, out string }{
+		{"EOF before the answer", "HEAD", ""},
+		{"line without LF", "HEAD", "HEAD missing"},
+		{"found line without LF", "HEAD", batchTestID + " blob 0"},
+		{"missing for another query", "HEAD", "HEAD~ missing\n"},
+		{"ambiguous for another query", "HEAD", "HEA ambiguous\n"},
+		{"other word", "HEAD", "HEAD gone\n"},
+		{"two fields", "HEAD", batchTestID + " blob\n"},
+		{"four fields", "HEAD", batchTestID + " blob 1 x\nx\n"},
+		{"upper-case ID", "HEAD", strings.ToUpper(batchTestID) + " blob 1\nx\n"},
+		{"short ID", "HEAD", batchTestID[:39] + " blob 1\nx\n"},
+		{"unknown type", "HEAD", batchTestID + " note 1\nx\n"},
+		{"size not decimal", "HEAD", batchTestID + " blob 0x1\nx\n"},
+		{"size with a sign", "HEAD", batchTestID + " blob +1\nx\n"},
+		{"size with a leading 0", "HEAD", batchTestID + " blob 01\nx\n"},
+		{"size out of range", "HEAD", batchTestID + " blob 99999999999999999999\nx\n"},
+		{"content cut short", "HEAD", batchTestID + " blob 4\nabc"},
+		{"no LF after the content", "HEAD", batchTestID + " blob 3\nabcd\n"},
+		{"content then EOF", "HEAD", batchTestID + " blob 3\nabc"},
+		{"answer for another ID", batchTestID, batchOtherID + " commit 1\nx\n"},
+		{"line past the cap", "HEAD", long + "\n"},
+		{"double space", "HEAD", batchTestID + "  blob 1\nx\n"},
+	}
+	for _, c := range rejected {
+		t.Run(c.name, func(t *testing.T) {
+			t.Parallel()
+			// A second, well-formed answer follows output that ends in LF, so
+			// a read that went on after the rejection would find one; other
+			// output ends the stream.
+			out := c.out
+			if strings.HasSuffix(out, "\n") {
+				out += "HEAD missing\n"
+			}
+			fs := newFakeStream(out)
+			b := newCatFileBatch(context.Background(), fs)
+			if got, err := b.read(c.query); !errors.Is(err, errGit) {
+				t.Fatalf("read = %+v, %v; want errGit", got, err)
+			}
+			written := fs.written.Len()
+			if got, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, errBatchBroken) {
+				t.Errorf("read after the rejection = %+v, %v; want errGit of a broken batch", got, err)
+			}
+			if fs.written.Len() != written {
+				t.Errorf("the read after the rejection wrote %q to the process", fs.written.Bytes()[written:])
+			}
+			if err := b.close(); err != nil || fs.kills != 1 || fs.closes != 0 {
+				t.Errorf("close = %v with %d closes, %d kills; want one Kill", err, fs.closes, fs.kills)
+			}
+		})
+	}
+}
+
+// TestCatFileBatchLineCap checks that the first line of an answer is read
+// only up to its cap, so an endless line is not read whole.
+func TestCatFileBatchLineCap(t *testing.T) {
+	t.Parallel()
+	const total = 1 << 20
+	fs := newFakeStream(strings.Repeat("x", total) + "\n")
+	b := newCatFileBatch(context.Background(), fs)
+	if _, err := b.read("HEAD"); !errors.Is(err, errGit) {
+		t.Fatalf("read = %v, want errGit", err)
+	}
+	// The batch's reader buffers ahead, so allow it one buffer past the cap.
+	if read := total + 1 - fs.out.Len(); read > len("HEAD")+batchHeaderSlack+8192 {
+		t.Errorf("read %d bytes of an endless line, want at most the cap and one buffer", read)
+	}
+}
+
+// TestCatFileBatchQueriesNotSent checks that a query the batch must not
+// take fails without reaching the process.
+func TestCatFileBatchQueriesNotSent(t *testing.T) {
+	t.Parallel()
+	for _, q := range []string{"", "-x", "a\nb", "a\rb", "a\x00b", "a\r"} {
+		fs := newFakeStream("HEAD missing\n")
+		b := newCatFileBatch(context.Background(), fs)
+		if _, err := b.read(q); !errors.Is(err, errGit) {
+			t.Errorf("read(%q) = %v, want errGit", q, err)
+		}
+		if fs.written.Len() != 0 {
+			t.Errorf("read(%q) wrote %q", q, fs.written.String())
+		}
+	}
+}
+
+// TestCatFileBatchContextDone checks that a read under a done context fails
+// and breaks the batch, both before the exchange and when the context ends
+// during it.
+func TestCatFileBatchContextDone(t *testing.T) {
+	t.Parallel()
+	t.Run("before", func(t *testing.T) {
+		t.Parallel()
+		ctx, cancel := context.WithCancel(context.Background())
+		cancel()
+		fs := newFakeStream("HEAD missing\n")
+		b := newCatFileBatch(ctx, fs)
+		if _, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, context.Canceled) {
+			t.Errorf("read = %v, want errGit and context.Canceled", err)
+		}
+		if fs.written.Len() != 0 || !b.broken {
+			t.Errorf("written %q, broken %v; want nothing written and a broken batch", fs.written.String(), b.broken)
+		}
+	})
+	t.Run("during", func(t *testing.T) {
+		t.Parallel()
+		ctx, cancel := context.WithCancel(context.Background())
+		fs := &cancelOnRead{fakeStream: newFakeStream("HEAD missing\n"), cancel: cancel}
+		b := newCatFileBatch(ctx, fs)
+		if _, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, context.Canceled) {
+			t.Errorf("read = %v, want errGit and context.Canceled: an answer read as the context ended is not used", err)
+		}
+		if !b.broken {
+			t.Error("the batch is not broken")
+		}
+	})
+}
+
+// cancelOnRead ends a context at the first read of the answer.
+type cancelOnRead struct {
+	*fakeStream
+	cancel context.CancelFunc
+}
+
+func (c *cancelOnRead) Read(p []byte) (int, error) {
+	c.cancel()
+	return c.fakeStream.Read(p)
+}
+
+// fakeBatch is an objectBatch whose close fails with closeErr.
+type fakeBatch struct {
+	closeErr error
+	closes   int
+}
+
+func (f *fakeBatch) read(string) (batchResult, error) { return batchResult{kind: batchMissing}, nil }
+func (f *fakeBatch) close() error                     { f.closes++; return f.closeErr }
+
+// TestBatchSlotClose checks the order of failures at close: the
+// evaluation's own failure comes first, and a failed close is reported as
+// errGit only when there is no other failure; a closed slot reads no more.
+func TestBatchSlotClose(t *testing.T) {
+	t.Parallel()
+	closeErr := errors.New("close failed")
+	evalErr := errors.New("evaluation failed")
+	newSlot := func(fb *fakeBatch) *batchSlot {
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			return fb, nil
+		}})
+		newBatchedGitClient(slot, "", nil, nil)
+		if _, err := slot.read("HEAD"); err != nil {
+			t.Fatal(err)
+		}
+		return slot
+	}
+	t.Run("close fails alone", func(t *testing.T) {
+		t.Parallel()
+		fb := &fakeBatch{closeErr: closeErr}
+		slot := newSlot(fb)
+		var err error
+		slot.closeInto(&err)
+		if !errors.Is(err, errGit) || !errors.Is(err, closeErr) || fb.closes != 1 {
+			t.Errorf("err = %v after %d closes, want errGit wrapping the close failure after one", err, fb.closes)
+		}
+		if _, readErr := slot.read("HEAD"); !errors.Is(readErr, errGit) {
+			t.Errorf("read after close = %v, want errGit", readErr)
+		}
+		var again error
+		slot.closeInto(&again)
+		if again != nil || fb.closes != 1 {
+			t.Errorf("second close = %v after %d closes, want nothing closed again", again, fb.closes)
+		}
+	})
+	t.Run("evaluation failed first", func(t *testing.T) {
+		t.Parallel()
+		fb := &fakeBatch{closeErr: closeErr}
+		slot := newSlot(fb)
+		err := evalErr
+		slot.closeInto(&err)
+		if err != evalErr || fb.closes != 1 { //nolint:errorlint // the same error value must be kept
+			t.Errorf("err = %v after %d closes, want the evaluation's failure unchanged after one", err, fb.closes)
+		}
+	})
+	t.Run("not started", func(t *testing.T) {
+		t.Parallel()
+		started := false
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			started = true
+			return &fakeBatch{}, nil
+		}})
+		var err error
+		slot.closeInto(&err)
+		if err != nil || started {
+			t.Errorf("close of an unused slot = %v, started %v; want nothing", err, started)
+		}
+	})
+	t.Run("start fails", func(t *testing.T) {
+		t.Parallel()
+		startErr := errors.New("start failed")
+		calls := 0
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			calls++
+			return nil, startErr
+		}})
+		g := newBatchedGitClient(slot, "", nil, nil)
+		for range 2 {
+			if _, err := g.batchRead("HEAD"); !errors.Is(err, startErr) {
+				t.Errorf("read = %v, want the start failure", err)
+			}
+		}
+		if calls != 1 {
+			t.Errorf("start called %d times, want once", calls)
+		}
+	})
+	t.Run("second client", func(t *testing.T) {
+		t.Parallel()
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			return &fakeBatch{}, nil
+		}})
+		newBatchedGitClient(slot, "", nil, nil)
+		g := newBatchedGitClient(slot, "", nil, nil)
+		if _, err := g.batchRead("HEAD"); !errors.Is(err, errGit) {
+			t.Errorf("read through a slot bound twice = %v, want errGit", err)
+		}
+	})
+	t.Run("client without a batch", func(t *testing.T) {
+		t.Parallel()
+		if _, err := newGitClient("", nil, nil).batchRead("HEAD"); !errors.Is(err, errGit) {
+			t.Errorf("read = %v, want errGit", err)
+		}
+	})
+}
+
+// TestObjectBatchSameAnswers checks that each read through the batch
+// returns what the command it replaces returns, run on the same
+// repository: for each kind of answer, and for the queries the batch does
+// not take (a path with LF or CR, a name starting with '-'), which
+// verifyCommit and catFileBlob pass to the command and the reads given
+// only IDs (commitObject, objectType) fail, as the command does.
+func TestObjectBatchSameAnswers(t *testing.T) {
+	t.Parallel()
+	f, root := newRepoOnRoot(t, collisionCommitA)
+	other := f.writeObject("commit", collisionCommit(collisionCommitB))
+	f.write("dir/file.txt", []byte("file\n"))
+	f.write("a\nb.txt", []byte("lf\n"))
+	f.write("a\rb.txt", []byte("cr\n"))
+	f.write("-dash.txt", []byte("dash\n"))
+	head := f.commit("second\n\nbody line\r\n")
+	f.git("tag", "-a", "-m", "tag", "v1", head)
+	f.git("update-ref", "refs/heads/-dash", head)
+	tree := strings.TrimSpace(f.git("rev-parse", "HEAD^{tree}"))
+	blob := strings.TrimSpace(f.git("rev-parse", "HEAD:dir/file.txt"))
+	requirePrefixObjects(t, f, root[:12], root, other)
+	inv, _, _ := f.inv(head)
+	ctx := context.Background()
+	g := batchedClient(t, inv, f.dir, nil)
+	direct := newGitClient(f.dir, gitEnv(inv), nil)
+
+	// The commands the batch replaces, as the reads ran them before.
+	oldVerify := func(spec string) (string, bool) {
+		out, err := direct.run(ctx, "rev-parse", "--verify", "--quiet", spec+"^{commit}")
+		return strings.TrimSuffix(string(out), "\n"), err == nil
+	}
+	oldBytes := func(args ...string) ([]byte, bool) {
+		out, err := direct.run(ctx, args...)
+		return out, err == nil
+	}
+
+	for _, spec := range []string{head, head[:12], "HEAD", "v1", "refs/tags/v1", tree, blob, root[:12], "nothing", "HEAD~5", "-dash"} {
+		want, wantOK := oldVerify(spec)
+		got, err := g.verifyCommit(ctx, spec)
+		if (err == nil) != wantOK || (wantOK && got != want) {
+			t.Errorf("verifyCommit(%q) = %q, %v; the command gives %q, ok %v", spec, got, err, want, wantOK)
+		}
+		if spec == "-dash" {
+			// resolveShortCommit is given only a record line's 12-hex ID.
+			continue
+		}
+		id, ok, err := resolveShortCommit(g, spec)
+		if err != nil || ok != wantOK || (wantOK && id != want) {
+			t.Errorf("resolveShortCommit(%q) = %q, %v, %v; the command gives %q, ok %v", spec, id, ok, err, want, wantOK)
+		}
+	}
+	for _, path := range []string{"dir/file.txt", "a\nb.txt", "a\rb.txt", "-dash.txt", "dir", "none.txt"} {
+		want, wantOK := oldBytes("cat-file", "blob", head+":"+path)
+		got, err := g.catFileBlob(ctx, head, path)
+		if (err == nil) != wantOK || !bytes.Equal(got, want) {
+			t.Errorf("catFileBlob(%q) = %q, %v; the command gives %q, ok %v", path, got, err, want, wantOK)
+		}
+	}
+	for _, id := range []string{head, root, tree, blob, strings.Repeat("1", 40), "-dash"} {
+		want, wantOK := oldBytes("cat-file", objectCommit, id)
+		got, err := g.commitObject(id)
+		if (err == nil) != wantOK || !bytes.Equal(got, want) {
+			t.Errorf("commitObject(%q) = %q, %v; the command gives %q, ok %v", id, got, err, want, wantOK)
+		}
+	}
+	s := &rrState{g: g}
+	for _, name := range []string{head, tree, blob, "v1", "HEAD", root[:12], "nothing", "-dash"} {
+		out, wantOK := oldBytes("cat-file", "-t", name)
+		want := strings.TrimSuffix(string(out), "\n")
+		got, err := s.objectType(name)
+		if (err == nil) != wantOK || got != want {
+			t.Errorf("objectType(%q) = %q, %v; the command gives %q, ok %v", name, got, err, want, wantOK)
+		}
+	}
+}
+
+// TestBatchClosedOnEveryPath runs each function that owns a batch on a
+// path that succeeds or fails late and on one that fails at the batch's
+// first read, and checks that each run closed every batch it started
+// before it returned.
+func TestBatchClosedOnEveryPath(t *testing.T) {
+	t.Parallel()
+	f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
+	f.write("work.txt", []byte("step 1\n"))
+	head := f.commit("step 1")
+	noObject := strings.Repeat("1", 40)
+	runs := []struct {
+		name string
+		args []string
+	}{
+		{"coverage", []string{"review-records", "coverage", "none", head}},
+		{"unreviewed", []string{"review-records", "unreviewed", head}},
+		{"cross-check", []string{"review-records", "cross-check", "launch", head, testPlanPath}},
+		{"review-range", []string{"review-records", "review-range", head, testPlanPath, "heavy"}},
+		{"cli-attempts", []string{"review-records", "cli-attempts", head}},
+		{"cross-check-fixes", []string{"review-records", "cross-check-fixes", head}},
+		{"merge-reference", []string{"review-records", "merge-reference", head, head}},
+		{"merge-gate", []string{"review-records", "merge-gate", "none", head, testPlanPath, "heavy"}},
+		{"relay-inputs", []string{"relay-inputs", head}},
+		{"high-review", []string{"high-review", testPlanPath, "1", mb}},
+		{"adr-candidates", []string{"adr-candidates"}},
+	}
+	for _, r := range runs {
+		for _, om := range []string{mb, noObject} {
+			t.Run(r.name+" origin/main "+om[:4], func(t *testing.T) {
+				t.Parallel()
+				inv, _, stderr := f.inv(om, r.args...)
+				started, closed := 0, 0
+				inv.startBatch = func(ctx context.Context, dir string, env, args []string) (objectBatch, error) {
+					b, err := startCatFileBatch(ctx, dir, env, args)
+					if err == nil {
+						started++
+						b = &countedBatch{objectBatch: b, onClose: func(bool) { closed++ }}
+					}
+					return b, err
+				}
+				_, err := runWithErr(context.Background(), inv)
+				if om == noObject && err == nil {
+					t.Fatalf("the run passed with origin/main naming no object, stderr %q", stderr.String())
+				}
+				if started != 1 || closed != 1 {
+					t.Errorf("started %d batches and closed %d before returning (err %v); want one of each", started, closed, err)
+				}
+			})
+		}
+	}
+}
diff --git a/internal/decide/object_read_guard_test.go b/internal/decide/object_read_guard_test.go
new file mode 100644
index 00000000..ef5730f9
--- /dev/null
+++ b/internal/decide/object_read_guard_test.go
@@ -0,0 +1,422 @@
+//go:build test
+
+package decide
+
+import (
+	"context"
+	"errors"
+	"os"
+	"os/exec"
+	"path/filepath"
+	"strconv"
+	"strings"
+	"testing"
+	"time"
+)
+
+// The guards of decide's object reads (git cat-file and rev-parse
+// --verify) that no other test reaches: a commit git cannot read, an
+// abbreviated ID that names more than one object, a blob read of a tree, and
+// a run stopped while a git runs.
+
+// Objects whose IDs share their first 12 hexadecimal digits. Each commit is
+// collisionCommit(n), a root commit on the empty tree; each blob is
+// collisionBlob(n). The nonces were found once by a birthday search over
+// 2^26 commits and 2^26 blobs of these forms; the tests check the shared
+// prefixes before they rely on them.
+const (
+	// collisionCommitA and collisionCommitB are two commits whose IDs start
+	// with 7971ff0c4849.
+	collisionCommitA = 8432057
+	collisionCommitB = 22240283
+	// collisionCommitC is a commit and collisionBlobC a blob whose IDs start
+	// with 98ad7864f74f.
+	collisionCommitC = 873753
+	collisionBlobC   = 54071504
+)
+
+// emptyTreeID is the ID of the tree with no entries.
+const emptyTreeID = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
+
+func collisionCommit(n int) []byte {
+	return []byte("tree " + emptyTreeID + "\nauthor A <a@example.invalid> 1 +0000\ncommitter A <a@example.invalid> 1 +0000\n\nnonce " + strconv.Itoa(n) + "\n")
+}
+
+func collisionBlob(n int) []byte {
+	return []byte("nonce " + strconv.Itoa(n) + "\n")
+}
+
+// writeObject writes data to the fixture's object database as an object of
+// kind and returns its ID.
+func (f *repoFixture) writeObject(kind string, data []byte) string {
+	f.t.Helper()
+	file := filepath.Join(f.t.TempDir(), "object")
+	if err := os.WriteFile(file, data, 0o600); err != nil {
+		f.t.Fatal(err)
+	}
+	return strings.TrimSpace(f.git("hash-object", "-t", kind, "-w", file))
+}
+
+// newRepoOnRoot returns a fixture whose branch main starts at the root
+// commit collisionCommit(rootNonce), with the work tree and index empty.
+func newRepoOnRoot(t *testing.T, rootNonce int) (*repoFixture, string) {
+	t.Helper()
+	f := newRepoFixture(t)
+	if tree := f.writeObject("tree", nil); tree != emptyTreeID {
+		t.Fatalf("empty tree = %s, want %s", tree, emptyTreeID)
+	}
+	root := f.writeObject("commit", collisionCommit(rootNonce))
+	f.git("update-ref", "refs/heads/main", root)
+	return f, root
+}
+
+// requirePrefixObjects fails t unless git lists exactly want as the objects
+// whose IDs start with prefix.
+func requirePrefixObjects(t *testing.T, f *repoFixture, prefix string, want ...string) {
+	t.Helper()
+	got := strings.Fields(f.git("rev-parse", "--disambiguate="+prefix))
+	if len(got) != len(want) {
+		t.Fatalf("objects starting with %s = %v, want %v, so the case checks nothing", prefix, got, want)
+	}
+	for _, w := range want {
+		if !strings.Contains(" "+strings.Join(got, " ")+" ", " "+w+" ") {
+			t.Fatalf("objects starting with %s = %v, want %v, so the case checks nothing", prefix, got, want)
+		}
+	}
+}
+
+// TestObjectReadUnreadableCommit checks that a branch commit whose object
+// git cannot read fails the run. The commit-graph lets git rev-list and git
+// merge-base walk past the commit whose loose object is removed, so only the
+// read of the commit object itself meets the missing object.
+func TestObjectReadUnreadableCommit(t *testing.T) {
+	t.Parallel()
+	setup := func(t *testing.T) (*repoFixture, string, string) {
+		t.Helper()
+		f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
+		f.write("work.txt", []byte("step 1\n"))
+		c1 := f.commit("step 1")
+		f.write("work.txt", []byte("step 2\n"))
+		head := f.commit("step 2")
+		f.git("commit-graph", "write", "--reachable")
+		if err := os.Remove(filepath.Join(f.dir, ".git", "objects", c1[:2], c1[2:])); err != nil {
+			t.Fatal(err)
+		}
+		if got := strings.Fields(f.git("rev-list", mb+".."+head)); len(got) != 2 {
+			t.Fatalf("git rev-list without c1's object = %v, want two commits, so the case checks nothing", got)
+		}
+		probe := exec.Command("git", "cat-file", "-e", c1) //nolint:gosec // git with test fixture arguments
+		probe.Dir, probe.Env = f.dir, f.env()
+		if probe.Run() == nil {
+			t.Fatal("git still reads c1's object, so the case checks nothing")
+		}
+		return f, mb, head
+	}
+	t.Run("review-records", func(t *testing.T) {
+		t.Parallel()
+		f, mb, head := setup(t)
+		inv, stdout, stderr := f.inv(mb, "review-records", "cli-attempts", head)
+		code, err := runWithErr(context.Background(), inv)
+		if code != exitFail || !errors.Is(err, errGit) || stdout.String() != "FAIL\n" || stderr.Len() == 0 {
+			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 1, FAIL alone, errGit", code, err, stdout.String(), stderr.String())
+		}
+	})
+	t.Run("high-review", func(t *testing.T) {
+		t.Parallel()
+		f, mb, _ := setup(t)
+		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
+		code, err := runWithErr(context.Background(), inv)
+		if code != exitOK || !errors.Is(err, errGit) || stdout.String() != "RUN\n" || stderr.Len() == 0 {
+			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 0, RUN alone, errGit", code, err, stdout.String(), stderr.String())
+		}
+	})
+}
+
+// TestObjectReadAmbiguousPrefix checks how a record line's 12-digit ID that
+// names more than one object reads. Each case has a control without the
+// object that makes the ID ambiguous, so the record is known to count
+// otherwise.
+func TestObjectReadAmbiguousPrefix(t *testing.T) {
+	t.Parallel()
+
+	// An implementation record whose START names two commits is ignored,
+	// so the commit it would cover leaves the review to run; a failure of
+	// the run would be RUN too, so the error is checked.
+	highReview := func(t *testing.T, ambiguous bool) (string, error) {
+		t.Helper()
+		f, root := newRepoOnRoot(t, collisionCommitA)
+		f.write(contextDocRepoPath, []byte(minimalValidContext))
+		f.write(testPlanPath, readTestdata(t, "markers_high.md"))
+		mb := f.commit("init")
+		f.git("update-ref", "refs/remotes/origin/main", mb)
+		f.git("switch", "-q", "-c", "feature")
+		f.write("work.txt", []byte("step 1\n"))
+		x1 := f.commit("step 1")
+		f.commit("record\n\nImplementation model: " + root[:12] + ".." + x1[:12] + " claude-opus-4-7")
+		want := []string{root}
+		if ambiguous {
+			want = append(want, f.writeObject("commit", collisionCommit(collisionCommitB)))
+		}
+		requirePrefixObjects(t, f, root[:12], want...)
+		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
+		code, err := runWithErr(context.Background(), inv)
+		if code != exitOK {
+			t.Fatalf("code = %d, stderr %q", code, stderr.String())
+		}
+		return stdout.String(), err
+	}
+	t.Run("high-review control", func(t *testing.T) {
+		t.Parallel()
+		if out, err := highReview(t, false); out != "NONE all-high\n" || err != nil {
+			t.Errorf("got %q, %v; want NONE all-high", out, err)
+		}
+	})
+	t.Run("high-review START names two commits", func(t *testing.T) {
+		t.Parallel()
+		if out, err := highReview(t, true); out != "RUN\n" || err != nil {
+			t.Errorf("got %q, %v; want RUN with no error", out, err)
+		}
+	})
+
+	// A Cross-check fixes line whose START is the merge-base. cross-check-
+	// fixes fails when the line's range does not pass, so a START that names
+	// two commits fails the run, and a START whose ID a blob shares still
+	// names its one commit.
+	fixes := func(t *testing.T, rootNonce int, extra func(f *repoFixture) string) (int, string, error) {
+		t.Helper()
+		f, root := newRepoOnRoot(t, rootNonce)
+		f.git("switch", "-q", "-c", "feature")
+		f.write("work.txt", []byte("step 1\n"))
+		f.commit("step 1")
+		f.write("work.txt", []byte("step 2\n"))
+		c2 := f.commit("step 2")
+		head := f.commit("fixes\n\nCross-check fixes: " + root[:12] + ".." + c2[:12])
+		want := []string{root}
+		if extra != nil {
+			want = append(want, extra(f))
+		}
+		requirePrefixObjects(t, f, root[:12], want...)
+		inv, stdout, _ := f.inv(root, "review-records", "cross-check-fixes", head)
+		code, err := runWithErr(context.Background(), inv)
+		return code, stdout.String(), err
+	}
+	listed := func(t *testing.T, code int, out string, err error) {
+		t.Helper()
+		if code != exitOK || err != nil || !strings.HasPrefix(out, "LIST 2\n") {
+			t.Errorf("got code=%d err=%v stdout=%q, want exit 0 and LIST 2", code, err, out)
+		}
+	}
+	t.Run("review-records control", func(t *testing.T) {
+		t.Parallel()
+		code, out, err := fixes(t, collisionCommitA, nil)
+		listed(t, code, out, err)
+	})
+	// Each of the two commits is the root once, so a read that took either
+	// one of the two names would pass the range in one of the cases.
+	for _, pair := range [][2]int{{collisionCommitA, collisionCommitB}, {collisionCommitB, collisionCommitA}} {
+		t.Run("review-records START names two commits, root "+strconv.Itoa(pair[0]), func(t *testing.T) {
+			t.Parallel()
+			code, out, err := fixes(t, pair[0], func(f *repoFixture) string {
+				return f.writeObject("commit", collisionCommit(pair[1]))
+			})
+			if code != exitFail || !errors.Is(err, errUsage) || out != "FAIL\n" {
+				t.Errorf("got code=%d err=%v stdout=%q, want exit 1, FAIL alone, errUsage", code, err, out)
+			}
+		})
+	}
+	t.Run("review-records START names a commit and a blob", func(t *testing.T) {
+		t.Parallel()
+		code, out, err := fixes(t, collisionCommitC, func(f *repoFixture) string {
+			return f.writeObject("blob", collisionBlob(collisionBlobC))
+		})
+		listed(t, code, out, err)
+	})
+}
+
+// TestObjectReadBlobOfTree checks that a blob read of a path that names a
+// tree fails. Every caller checks first that the path is a regular file (git
+// ls-tree or git diff-tree), so no subcommand reaches this read with a tree;
+// the read is checked on its own.
+func TestObjectReadBlobOfTree(t *testing.T) {
+	t.Parallel()
+	f := newRepoFixture(t)
+	f.write("dir/file.txt", []byte("x\n"))
+	head := f.commit("init")
+	inv, _, _ := f.inv(head)
+	g := batchedClient(t, inv, f.dir, nil)
+	if out, err := g.catFileBlob(context.Background(), head, "dir"); !errors.Is(err, errGit) {
+		t.Errorf("catFileBlob of a tree = %q, %v; want errGit", out, err)
+	}
+	if out, err := g.catFileBlob(context.Background(), head, "dir/file.txt"); err != nil || string(out) != "x\n" {
+		t.Errorf("catFileBlob of a blob = %q, %v; want its content", out, err)
+	}
+}
+
+// TestObjectReadStoppedRun checks that a run whose context is cancelled
+// while one of its git commands runs fails, at each git command in turn:
+// a cancelled read never reads as an answer, such as "not found" or "not an
+// ancestor". Every git command after the cancelled one fails as well, so a
+// cancelled read misread as an answer fails this test only when no git
+// command follows it; each case ends with a read whose answer decides the
+// output. A fake git first on PATH counts its calls, and the request lines
+// a git cat-file --batch call is sent, and, at the chosen one, marks itself
+// started and waits; the test then cancels the run. It sets
+// PATH, so it does not run in parallel.
+func TestObjectReadStoppedRun(t *testing.T) {
+	realGit, err := exec.LookPath("git")
+	if err != nil {
+		t.Fatal(err)
+	}
+	bin := t.TempDir()
+	count, stopAt, started := filepath.Join(bin, "count"), filepath.Join(bin, "stop-at"), filepath.Join(bin, "started")
+	// step counts one call or request and, at the chosen one, marks the
+	// fake started and waits.
+	step := "n=$(( $(cat '" + count + "') + 1 ))\necho $n > '" + count + "'\n" +
+		"if [ \"$n\" -eq \"$(cat '" + stopAt + "')\" ]; then : > '" + started + "'; exec /bin/sleep 60; fi\n"
+	script := "#!/bin/sh\n" + step +
+		// A git cat-file --batch call also counts each request line it is
+		// sent, and waits at the chosen one before passing it on.
+		"case \" $* \" in *\" --batch \"*)\n" +
+		"while IFS= read -r q; do\n" + step + "printf '%s\\n' \"$q\"\ndone | '" + realGit + "' \"$@\"\nexit\n;;\nesac\n" +
+		"exec '" + realGit + "' \"$@\"\n"
+	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil { //nolint:gosec // an executable test script
+		t.Fatal(err)
+	}
+
+	cases := []struct {
+		name    string
+		failOut string
+		setup   func(t *testing.T) Invocation
+	}{
+		{
+			// A done record whose range resolves and whose later commit is
+			// excludable: SKIP, after rev-parse --verify of both IDs.
+			name:    "high-review",
+			failOut: "RUN\n",
+			setup: func(t *testing.T) Invocation {
+				t.Helper()
+				f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
+				f.write("work.txt", []byte("step 1\n"))
+				x1 := f.commit("step 1")
+				done := "High review: done " + mb[:12] + ".." + x1[:12] + " (critical 0, major 0, minor 0)"
+				f.commit("record\n\n" + done)
+				inv, _, _ := f.inv(mb, "high-review", testPlanPath, "1", mb)
+				return inv
+			},
+		},
+		{
+			// The attempt record is in the oldest commit, so cli-attempts
+			// reads every branch commit and its last git command is the
+			// read of that commit: SOME.
+			name:    "review-records",
+			failOut: "FAIL\n",
+			setup: func(t *testing.T) Invocation {
+				t.Helper()
+				f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
+				f.commit("attempt\n\nLocal CLI review: attempt started")
+				f.write("work.txt", []byte("step 1\n"))
+				head := f.commit("step 1")
+				inv, _, _ := f.inv(mb, "review-records", "cli-attempts", head)
+				return inv
+			},
+		},
+	}
+	for _, c := range cases {
+		t.Run(c.name, func(t *testing.T) {
+			inv := c.setup(t)
+			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
+			inv.Path = os.Getenv("PATH")
+			run := func(at int) (string, error) {
+				t.Helper()
+				for name, data := range map[string]string{count: "0", stopAt: strconv.Itoa(at)} {
+					if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
+						t.Fatal(err)
+					}
+				}
+				_ = os.Remove(started)
+				ctx, cancel := context.WithCancel(context.Background())
+				defer cancel()
+				go func() {
+					for ctx.Err() == nil {
+						if _, err := os.Stat(started); err == nil {
+							cancel()
+							return
+						}
+						time.Sleep(5 * time.Millisecond)
+					}
+				}()
+				var stdout, stderr strings.Builder
+				inv.Stdout, inv.Stderr = &stdout, &stderr
+				_, err := runWithErr(ctx, inv)
+				return stdout.String(), err
+			}
+			whole, err := run(0)
+			if err != nil || whole == c.failOut {
+				t.Fatalf("the run without a stop = %q, %v, so the case checks nothing", whole, err)
+			}
+			data, err := os.ReadFile(count) //nolint:gosec // the fake git's counter under t.TempDir
+			if err != nil {
+				t.Fatal(err)
+			}
+			calls, err := strconv.Atoi(strings.TrimSpace(string(data)))
+			if err != nil || calls < 2 {
+				t.Fatalf("git calls = %q, %v", data, err)
+			}
+			for at := 1; at <= calls; at++ {
+				if out, err := run(at); err == nil || out != c.failOut {
+					t.Errorf("stopped at git call %d of %d: got %q, %v; want %q and an error", at, calls, out, err, c.failOut)
+				}
+			}
+		})
+	}
+}
+
+// TestObjectReadNameWithLF checks that a name holding LF, which git reads
+// as a revision (here <id>^{/<text>}, the commit reachable from <id> whose
+// message matches <text>), names the commit it resolves to: the run's
+// answer is the same as with the commit's ID. The name is BASE of
+// high-review, the one name decide reads as a revision without requiring
+// 40 hexadecimal characters.
+func TestObjectReadNameWithLF(t *testing.T) {
+	t.Parallel()
+	f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
+	f.write("work.txt", []byte("step 1\n"))
+	x1 := f.commit("step 1")
+	f.commit("record\n\nHigh review: done " + mb[:12] + ".." + x1[:12] + " (critical 0, major 0, minor 0)")
+	// lfName names mb by a message search ending in the LF after "init".
+	lfName := mb + "^{/init\n}"
+	if got := strings.TrimSpace(f.git("rev-parse", "--verify", "--quiet", lfName+"^{commit}")); got != mb {
+		t.Fatalf("git resolves %q to %q, want %s, so the case checks nothing", lfName, got, mb)
+	}
+	run := func(base string) (int, string, error) {
+		inv, stdout, _ := f.inv(mb, "high-review", testPlanPath, "1", base)
+		code, err := runWithErr(context.Background(), inv)
+		return code, stdout.String(), err
+	}
+	wantCode, want, err := run(mb)
+	if err != nil || !strings.HasPrefix(want, "SKIP ") {
+		t.Fatalf("the run with BASE as an ID = %q, %v; want SKIP, so the case checks nothing", want, err)
+	}
+	if code, got, err := run(lfName); code != wantCode || got != want || err != nil {
+		t.Errorf("got code=%d stdout=%q err=%v, want code=%d stdout=%q as with BASE as an ID", code, got, err, wantCode, want)
+	}
+}
+
+// TestObjectReadOutsideRepository checks that an object read git fails
+// is errGit: the client runs in a directory that is not a repository, where
+// git exits 128. The blob read is of a path holding LF, which goes to its own
+// git command; the type read goes to git cat-file --batch.
+func TestObjectReadOutsideRepository(t *testing.T) {
+	t.Parallel()
+	f := newRepoFixture(t)
+	inv, _, _ := f.inv(emptyTreeID)
+	g := batchedClient(t, inv, t.TempDir(), nil)
+	ctx := context.Background()
+	if out, err := g.catFileBlob(ctx, "HEAD", "a\nb.txt"); !errors.Is(err, errGit) {
+		t.Errorf("catFileBlob = %q, %v; want errGit", out, err)
+	}
+	s := &rrState{g: g}
+	if typ, err := s.objectType(emptyTreeID); !errors.Is(err, errGit) {
+		t.Errorf("objectType = %q, %v; want errGit", typ, err)
+	}
+}
diff --git a/internal/devscripts/review_records_test.go b/internal/devscripts/review_records_test.go
index 243c8706..dc208604 100644
--- a/internal/devscripts/review_records_test.go
+++ b/internal/devscripts/review_records_test.go
@@ -1465,6 +1465,26 @@ func coverageCases() []rrCase {
 		{name: "LAST_REVIEWED names no commit", setup: func(f *rrFixture) []string {
 			return []string{strings.Repeat("0", 40), f.head()}
 		}},
+		// A tree or a blob as HEAD also stops git merge-base later; a tag
+		// of a commit is stopped only by the check of HEAD's object type,
+		// since git peels it everywhere else.
+		{name: "HEAD names a tree", setup: func(f *rrFixture) []string {
+			return []string{"none", f.rev("HEAD^{tree}")}
+		}},
+		{name: "HEAD names a blob", setup: func(f *rrFixture) []string {
+			return []string{"none", f.rev("HEAD:" + rrSource)}
+		}},
+		{name: "HEAD names a tag of a commit", setup: func(f *rrFixture) []string {
+			f.work("c1")
+			f.git("tag", "-a", "-m", "tag", "head-tag", "HEAD")
+			return []string{"none", f.rev("refs/tags/head-tag")}
+		}},
+		{name: "LAST_REVIEWED names a tag of a commit", setup: func(f *rrFixture) []string {
+			f.work("c1")
+			f.git("tag", "-a", "-m", "tag", "last-tag", "HEAD")
+			f.work("c2")
+			return []string{f.rev("refs/tags/last-tag"), f.head()}
+		}},
 		{name: "PLAN of another form", setup: func(f *rrFixture) []string {
 			return rrNone(f, "../"+rrMarkersPlan)
 		}},
unchanged: PASS
````

-   **AC-19 の塊を読んだ結果（`8a503ebd..0575e457`）:**
    -   **新しいファイル:** `internal/decide/memo_test.go`・`object_batch_test.go`・`object_read_guard_test.go` は、PR-3 が足したテストである。今のテストの期待する出力と終了コードを変えない。
    -   **`internal/devscripts/review_records_test.go`:** `coverageCases` に 4 ケースを足しただけで、今のケースは変えていない。
    -   **`internal/decide/merge_compute_test.go`:** `loadBranch` の新しい引数（batch の持ち主の `batchSlot`）を渡し、テストの終わりに閉じる。準備の変更で、期待する値は変えていない。
    -   **`internal/decide/high_review_test.go`（`TestHighReviewGitExit128IsContractFailure`）:** `resolveShortCommit` の新しい形（`context` を受けず、batch を通す）に合わせ、`batchedClient` で client を作る。リポジトリの外の読み取りの確かめは、`errGit` で失敗することを確かめ、`rev-parse` の終了コード 128 の確かめを外した。ステップ 3-4 の後、この読み取りは `rev-parse` を走らせず、`cat-file --batch` が答える前に終わる。この確かめは `decide` の内部の関数のもので、`decide` のサブコマンドの出力と終了コードは変わらない。`decide` の終了コードの区別は、`TestHighReviewGitExit128IsContractFailure` のほかのケースと `TestReviewRecordsGitExit128IsContractFailure` が、今までどおり確かめる。
-   **AC-19 の塊を読んだ結果（`0575e457..c8a92530` の PR-3 のコミット）:** `decide` のテストを変えたのは `6e5876a0` と `8d36814b` だけで、どちらも PR-3 が足したテストのファイル（`object_batch_test.go`・`object_read_guard_test.go`）である。`8d36814b` は、`TestObjectReadNameWithLF` の LF を含む BASE の期待を、ID で渡したときと同じ `SKIP` から `RUN` と `errGit` に変え、`TestObjectBatchSameAnswers` の LF と CR のパスの期待を、今のコマンドと同じ答えから `errGit` に変えた。どちらも要件書 AC-19 の例外（batch に送れない名前とパス）に当たる変化である。PR-3 の前からあるテストの期待する出力と終了コードは変えていない。
    -   **読み落としの補い（2026-12-10、merge gate のレビュー）:** `8d36814b` は、ほかにも次の 2 つを変えた。`TestObjectReadNameWithLF` から終了コードの確かめ（ID で渡したときと同じ終了コード）を外し、出力と `errGit` だけを確かめるようにした。`TestObjectReadOutsideRepository` の blob の読み取りのパスを `a\nb.txt` から `a.txt` に変え、読み取りごとに client を作るようにした。LF を含むパスは batch に送らないので、今のコマンドの経路を確かめるケースでなくなったためである。どちらも PR-3 が足したテストで、AC-19 の例外に当たる変化に伴うものである（1.3.3 の決定 1）。
-   **AC-16 の差分を読んだ結果（`8a503ebd..0575e457` のテストのファイル）:** 今のテストから `t.Parallel()` を外した行、`t.Skip`・`testing.Short()`・環境変数で既定から外す条件、待ちはない。差分の `time.Sleep`・`t.Setenv`・`sync.Mutex` は、どれも PR-3 が足したテスト（`internal/cmdrunner/stream_test.go`・`internal/decide/object_read_guard_test.go`）か補助（`internal/decide/test_helpers.go` の `closeChecked`）の中にある。
-   **`_checks/unchanged.sh` の走らせ直し（2026-12-10、merge gate のレビュー）:** 上の記録（`8a503ebd..0575e457`）の後のテストとツールの変更と `origin/main` `e1feb2d5` の取り込みを含めて、最後の merge-base から PR の head までで走らせ直した。AC-16 の Makefile と CI、AC-18 の `const Protocol`、AC-19 の塊を、この範囲でも確かめる。塊の読みは上の 2 つの項目のとおりである。
    -   Merge-base: `e1feb2d5daaf189b8218c224f2e1f6b620bce110`
    -   Compared commit: `18c886b72a29c43b1cbe70ca0955f162ead6483b`
    -   実行コマンド: `bash docs/tasks/0141_test_spawn_reduction/_checks/unchanged.sh e1feb2d5daaf189b8218c224f2e1f6b620bce110 18c886b72a29c43b1cbe70ca0955f162ead6483b`

````text
base: e1feb2d5daaf189b8218c224f2e1f6b620bce110
head: 18c886b72a29c43b1cbe70ca0955f162ead6483b
makefile_and_workflows: unchanged
const_protocol: unchanged (3 declarations)
decide_test_files (19):
  internal/decide/adr_candidates_test.go
  internal/decide/decide_test.go
  internal/decide/fixpr_route_test.go
  internal/decide/harness_mapping_test.go
  internal/decide/high_review_test.go
  internal/decide/memo_test.go
  internal/decide/merge_compute_test.go
  internal/decide/model_families_test.go
  internal/decide/object_batch_test.go
  internal/decide/object_read_guard_test.go
  internal/decide/relay_inputs_test.go
  internal/decide/review_records_test.go
  internal/decide/worktree_state_test.go
  internal/devscripts/adr_candidates_docs_test.go
  internal/devscripts/decide_launcher_test.go
  internal/devscripts/fixture_cache_test.go
  internal/devscripts/gitfixture_helpers_test.go
  internal/devscripts/high_review_decision_test.go
  internal/devscripts/review_records_test.go
== decide test diff hunks ==
diff --git a/internal/decide/high_review_test.go b/internal/decide/high_review_test.go
index d6791856..ef6b9978 100644
--- a/internal/decide/high_review_test.go
+++ b/internal/decide/high_review_test.go
@@ -187,23 +187,24 @@ func TestHighReviewGitExit128IsContractFailure(t *testing.T) {
 		const fakeRefName = "deadbeefcafe"
 		f.git("branch", fakeRefName, c1)
 		inv, _, _ := f.inv(c1)
-		g := newGitClient(f.dir, gitEnv(inv), highReviewGitOverrides)
+		g := batchedClient(t, inv, f.dir, highReviewGitOverrides)

-		if id, ok, err := resolveShortCommit(context.Background(), g, c1[:12]); id != c1 || !ok || err != nil {
+		if id, ok, err := resolveShortCommit(g, c1[:12]); id != c1 || !ok || err != nil {
 			t.Errorf("resolveShortCommit(known) = (%q, %v, %v), want (%q, true, nil)", id, ok, err, c1)
 		}
-		if id, ok, err := resolveShortCommit(context.Background(), g, "000000000000"); id != "" || ok || err != nil {
+		if id, ok, err := resolveShortCommit(g, "000000000000"); id != "" || ok || err != nil {
 			t.Errorf("resolveShortCommit(unknown) = (%q, %v, %v), want (\"\", false, nil)", id, ok, err)
 		}
-		if id, ok, err := resolveShortCommit(context.Background(), g, fakeRefName); id != c1 || !ok || err != nil {
+		if id, ok, err := resolveShortCommit(g, fakeRefName); id != c1 || !ok || err != nil {
 			t.Errorf("resolveShortCommit(12-hex branch ref) = (%q, %v, %v), want (%q, true, nil)", id, ok, err, c1)
 		}
-		// Running rev-parse inside a non-git directory exits 128.
-		gNonGit := newGitClient(t.TempDir(), gitEnv(inv), highReviewGitOverrides)
-		id, ok, err := resolveShortCommit(context.Background(), gNonGit, c1[:12])
-		exitErr, hasExit := errors.AsType[*cmdrunner.ExitError](err)
-		if id != "" || ok || !errors.Is(err, errGit) || !hasExit || exitErr.Code != 128 {
-			t.Errorf("resolveShortCommit(non-git) = (%q, %v, %v), want (\"\", false, errGit wrapping exit 128)", id, ok, err)
+		// git cat-file --batch inside a non-git directory fails (git exits
+		// 128) before it answers; the read is errGit, never "not found".
+		// The subtest keeps its name, though it no longer checks the exit
+		// code, so the set of test names stays the same.
+		gNonGit := batchedClient(t, inv, t.TempDir(), highReviewGitOverrides)
+		if id, ok, err := resolveShortCommit(gNonGit, c1[:12]); id != "" || ok || !errors.Is(err, errGit) {
+			t.Errorf("resolveShortCommit(non-git) = (%q, %v, %v), want (\"\", false, errGit)", id, ok, err)
 		}
 	})

diff --git a/internal/decide/memo_test.go b/internal/decide/memo_test.go
new file mode 100644
index 00000000..a8b583d5
--- /dev/null
+++ b/internal/decide/memo_test.go
@@ -0,0 +1,154 @@
+//go:build test
+
+package decide
+
+import (
+	"context"
+	"errors"
+	"strings"
+	"testing"
+
+	"github.com/isseis/yt2column/internal/cmdrunner"
+)
+
+// watchedRunner counts the git commands whose arguments hold match and
+// fails the next failNext of them without running them.
+type watchedRunner struct {
+	inner    cmdrunner.InputRunner
+	match    []string
+	calls    int
+	failNext int
+}
+
+var errInjected = errors.New("injected failure")
+
+func (w *watchedRunner) watch(args []string) error {
+	if !hasArgs(args, w.match) {
+		return nil
+	}
+	w.calls++
+	if w.failNext > 0 {
+		w.failNext--
+		return errInjected
+	}
+	return nil
+}
+
+func (w *watchedRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
+	if err := w.watch(args); err != nil {
+		return nil, err
+	}
+	return w.inner.Run(ctx, name, args...)
+}
+
+func (w *watchedRunner) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
+	if err := w.watch(args); err != nil {
+		return nil, err
+	}
+	return w.inner.RunInput(ctx, stdin, name, args...)
+}
+
+// memoState returns a state on a repository with commits c1 and c2 = c1's
+// child and an orphan commit x, whose git commands matching match go
+// through the returned runner.
+func memoState(t *testing.T, match ...string) (s *rrState, w *watchedRunner, c1, c2, x string) {
+	t.Helper()
+	f := newRepoFixture(t)
+	f.write("a.txt", []byte("1\n"))
+	c1 = f.commit("c1")
+	f.write("a.txt", []byte("2\n"))
+	c2 = f.commit("c2")
+	f.git("switch", "-q", "--orphan", "other")
+	f.write("b.txt", []byte("x\n"))
+	x = f.commit("x")
+	inv, _, _ := f.inv(c1)
+	g := batchedClient(t, inv, f.dir, reviewRecordsGitOverrides)
+	w = &watchedRunner{inner: g.runner, match: match}
+	g.runner = w
+	return &rrState{g: g, refs: map[string]struct{}{}}, w, c1, c2, x
+}
+
+// TestRRStateIsAncestorKept checks that isAncestor runs git once per
+// question, keyed by both commits, and keeps no failure.
+func TestRRStateIsAncestorKept(t *testing.T) {
+	t.Parallel()
+	ctx := context.Background()
+	t.Run("answers", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, c2, x := memoState(t, "merge-base", "--is-ancestor")
+		// Each pair shares one commit with an earlier pair in the same
+		// place, so a key of either commit alone returns a wrong answer.
+		questions := []struct {
+			ancestor, descendant string
+			want                 bool
+		}{{c1, c2, true}, {c1, x, false}, {x, c2, false}, {c2, c1, false}}
+		for round := range 2 {
+			for _, q := range questions {
+				if got, err := s.isAncestor(ctx, q.ancestor, q.descendant); err != nil || got != q.want {
+					t.Errorf("round %d: isAncestor(%.7s, %.7s) = %v, %v; want %v", round, q.ancestor, q.descendant, got, err, q.want)
+				}
+			}
+		}
+		if w.calls != len(questions) {
+			t.Errorf("git ran %d times for %d questions asked twice, want once each", w.calls, len(questions))
+		}
+	})
+	t.Run("failure", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, c2, _ := memoState(t, "merge-base", "--is-ancestor")
+		w.failNext = 1
+		if _, err := s.isAncestor(ctx, c1, c2); !errors.Is(err, errGit) {
+			t.Fatalf("first isAncestor = %v, want errGit", err)
+		}
+		if got, err := s.isAncestor(ctx, c1, c2); err != nil || !got {
+			t.Errorf("isAncestor after a failure = %v, %v; want the answer git gives", got, err)
+		}
+		if w.calls != 2 {
+			t.Errorf("git ran %d times, want twice: a failure is not kept", w.calls)
+		}
+	})
+}
+
+// TestRRStateResolve12Kept checks that resolve12 asks git once per prefix,
+// keyed by the whole prefix, and keeps no failure.
+func TestRRStateResolve12Kept(t *testing.T) {
+	t.Parallel()
+	ctx := context.Background()
+	t.Run("answers", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, c2, _ := memoState(t, "rev-parse")
+		// Prefixes of two commits and of no object, each asked twice: a
+		// key that does not tell the prefixes apart returns another
+		// prefix's answer.
+		none := strings.Repeat("f", 12)
+		if strings.HasPrefix(c1, none) || strings.HasPrefix(c2, none) {
+			t.Fatal("a commit starts with the prefix of no object, so the case checks nothing")
+		}
+		want := map[string]resolvedPrefix{c1[:12]: {c1, true}, c2[:12]: {c2, true}, none: {"", false}}
+		for round := range 2 {
+			for _, p := range []string{c1[:12], c2[:12], none} {
+				id, ok, err := s.resolve12(ctx, p)
+				if err != nil || id != want[p].id || ok != want[p].ok {
+					t.Errorf("round %d: resolve12(%s) = %q, %v, %v; want %+v", round, p, id, ok, err, want[p])
+				}
+			}
+		}
+		if w.calls != len(want) {
+			t.Errorf("git rev-parse ran %d times for %d prefixes asked twice, want once each", w.calls, len(want))
+		}
+	})
+	t.Run("failure", func(t *testing.T) {
+		t.Parallel()
+		s, w, c1, _, _ := memoState(t, "rev-parse")
+		w.failNext = 1
+		if _, _, err := s.resolve12(ctx, c1[:12]); !errors.Is(err, errGit) {
+			t.Fatalf("first resolve12 = %v, want errGit", err)
+		}
+		if id, ok, err := s.resolve12(ctx, c1[:12]); err != nil || !ok || id != c1 {
+			t.Errorf("resolve12 after a failure = %q, %v, %v; want %s", id, ok, err, c1)
+		}
+		if w.calls != 2 {
+			t.Errorf("git rev-parse ran %d times, want twice: a failure is not kept", w.calls)
+		}
+	})
+}
diff --git a/internal/decide/merge_compute_test.go b/internal/decide/merge_compute_test.go
index dbf6cf91..092e069a 100644
--- a/internal/decide/merge_compute_test.go
+++ b/internal/decide/merge_compute_test.go
@@ -90,7 +90,12 @@ func (m mergeShape) state(t *testing.T, dir, head string) *rrState {
 	if dir != "" {
 		inv.Dir = dir
 	}
-	s, err := loadBranch(context.Background(), inv, head, "")
+	slot := newBatchSlot(context.Background(), inv)
+	t.Cleanup(func() {
+		var err error
+		slot.closeInto(&err)
+	})
+	s, err := loadBranch(context.Background(), inv, slot, head, "")
 	if err != nil {
 		t.Fatalf("loadBranch: %v", err)
 	}
diff --git a/internal/decide/object_batch_test.go b/internal/decide/object_batch_test.go
new file mode 100644
index 00000000..c9f90d2a
--- /dev/null
+++ b/internal/decide/object_batch_test.go
@@ -0,0 +1,435 @@
+//go:build test
+
+package decide
+
+import (
+	"bytes"
+	"context"
+	"errors"
+	"strings"
+	"testing"
+)
+
+// fakeStream answers a batch with fixed output and records what the batch
+// wrote and how it was stopped.
+type fakeStream struct {
+	out     *bytes.Reader
+	written bytes.Buffer
+	closes  int
+	kills   int
+}
+
+func newFakeStream(out string) *fakeStream { return &fakeStream{out: bytes.NewReader([]byte(out))} }
+
+func (f *fakeStream) Write(p []byte) (int, error) { return f.written.Write(p) }
+func (f *fakeStream) Read(p []byte) (int, error)  { return f.out.Read(p) }
+func (f *fakeStream) Close() error                { f.closes++; return nil }
+func (f *fakeStream) Kill() error                 { f.kills++; return nil }
+
+const (
+	batchTestID  = "0123456789abcdef0123456789abcdef01234567"
+	batchOtherID = "89abcdef0123456789abcdef0123456789abcdef"
+)
+
+// TestCatFileBatchAnswers reads one answer of each accepted form and of
+// each rejected form of the architecture's table through a fake process.
+func TestCatFileBatchAnswers(t *testing.T) {
+	t.Parallel()
+	accepted := []struct {
+		name, query, out string
+		want             batchResult
+	}{
+		{"found", "HEAD", batchTestID + " blob 3\nabc\n", batchResult{kind: batchFound, id: batchTestID, objType: "blob", content: []byte("abc")}},
+		{"found empty", "HEAD", batchTestID + " tree 0\n\n", batchResult{kind: batchFound, id: batchTestID, objType: "tree", content: []byte{}}},
+		{"found by its ID", batchTestID, batchTestID + " commit 1\nx\n", batchResult{kind: batchFound, id: batchTestID, objType: objectCommit, content: []byte("x")}},
+		{"found tag", "v1", batchTestID + " tag 1\nx\n", batchResult{kind: batchFound, id: batchTestID, objType: "tag", content: []byte("x")}},
+		{"missing", "a b", "a b missing\n", batchResult{kind: batchMissing}},
+		{"ambiguous", "0123", "0123 ambiguous\n", batchResult{kind: batchAmbiguous}},
+	}
+	for _, c := range accepted {
+		t.Run(c.name, func(t *testing.T) {
+			t.Parallel()
+			fs := newFakeStream(c.out)
+			b := newCatFileBatch(context.Background(), fs)
+			got, err := b.read(c.query)
+			if err != nil || got.kind != c.want.kind || got.id != c.want.id || got.objType != c.want.objType || !bytes.Equal(got.content, c.want.content) {
+				t.Fatalf("read = %+v, %v; want %+v", got, err, c.want)
+			}
+			if fs.written.String() != c.query+"\n" {
+				t.Errorf("written = %q, want the query and LF", fs.written.String())
+			}
+			if err := b.close(); err != nil || fs.closes != 1 || fs.kills != 0 {
+				t.Errorf("close = %v with %d closes, %d kills; want one Close", err, fs.closes, fs.kills)
+			}
+		})
+	}
+
+	long := strings.Repeat("x", len("HEAD")+batchHeaderSlack+1)
+	rejected := []struct{ name, query, out string }{
+		{"EOF before the answer", "HEAD", ""},
+		{"line without LF", "HEAD", "HEAD missing"},
+		{"found line without LF", "HEAD", batchTestID + " blob 0"},
+		{"missing for another query", "HEAD", "HEAD~ missing\n"},
+		{"ambiguous for another query", "HEAD", "HEA ambiguous\n"},
+		{"other word", "HEAD", "HEAD gone\n"},
+		{"two fields", "HEAD", batchTestID + " blob\n"},
+		{"four fields", "HEAD", batchTestID + " blob 1 x\nx\n"},
+		{"upper-case ID", "HEAD", strings.ToUpper(batchTestID) + " blob 1\nx\n"},
+		{"short ID", "HEAD", batchTestID[:39] + " blob 1\nx\n"},
+		{"unknown type", "HEAD", batchTestID + " note 1\nx\n"},
+		{"size not decimal", "HEAD", batchTestID + " blob 0x1\nx\n"},
+		{"size with a sign", "HEAD", batchTestID + " blob +1\nx\n"},
+		{"size with a leading 0", "HEAD", batchTestID + " blob 01\nx\n"},
+		{"size out of range", "HEAD", batchTestID + " blob 99999999999999999999\nx\n"},
+		{"size max int truncated", "HEAD", batchTestID + " blob 9223372036854775807\n"},
+		{"content cut short", "HEAD", batchTestID + " blob 4\nabc"},
+		{"no LF after the content", "HEAD", batchTestID + " blob 3\nabcd\n"},
+		{"content then EOF", "HEAD", batchTestID + " blob 3\nabc"},
+		{"answer for another ID", batchTestID, batchOtherID + " commit 1\nx\n"},
+		{"line past the cap", "HEAD", long + "\n"},
+		{"double space", "HEAD", batchTestID + "  blob 1\nx\n"},
+	}
+	for _, c := range rejected {
+		t.Run(c.name, func(t *testing.T) {
+			t.Parallel()
+			// A second, well-formed answer follows output that ends in LF, so
+			// a read that went on after the rejection would find one; other
+			// output ends the stream.
+			out := c.out
+			if strings.HasSuffix(out, "\n") {
+				out += "HEAD missing\n"
+			}
+			fs := newFakeStream(out)
+			b := newCatFileBatch(context.Background(), fs)
+			if got, err := b.read(c.query); !errors.Is(err, errGit) {
+				t.Fatalf("read = %+v, %v; want errGit", got, err)
+			}
+			written := fs.written.Len()
+			if got, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, errBatchBroken) {
+				t.Errorf("read after the rejection = %+v, %v; want errGit of a broken batch", got, err)
+			}
+			if fs.written.Len() != written {
+				t.Errorf("the read after the rejection wrote %q to the process", fs.written.Bytes()[written:])
+			}
+			if err := b.close(); err != nil || fs.kills != 1 || fs.closes != 0 {
+				t.Errorf("close = %v with %d closes, %d kills; want one Kill", err, fs.closes, fs.kills)
+			}
+		})
+	}
+}
+
+// TestCatFileBatchLineCap checks that the first line of an answer is read
+// only up to its cap, so an endless line is not read whole.
+func TestCatFileBatchLineCap(t *testing.T) {
+	t.Parallel()
+	const total = 1 << 20
+	fs := newFakeStream(strings.Repeat("x", total) + "\n")
+	b := newCatFileBatch(context.Background(), fs)
+	if _, err := b.read("HEAD"); !errors.Is(err, errGit) {
+		t.Fatalf("read = %v, want errGit", err)
+	}
+	// The batch's reader buffers ahead, so allow it one buffer past the cap.
+	if read := total + 1 - fs.out.Len(); read > len("HEAD")+batchHeaderSlack+8192 {
+		t.Errorf("read %d bytes of an endless line, want at most the cap and one buffer", read)
+	}
+}
+
+// TestCatFileBatchQueriesNotSent checks that a query the batch must not
+// take fails without reaching the process.
+func TestCatFileBatchQueriesNotSent(t *testing.T) {
+	t.Parallel()
+	for _, q := range []string{"", "-x", "a\nb", "a\rb", "a\x00b", "a\r"} {
+		fs := newFakeStream("HEAD missing\n")
+		b := newCatFileBatch(context.Background(), fs)
+		if _, err := b.read(q); !errors.Is(err, errGit) {
+			t.Errorf("read(%q) = %v, want errGit", q, err)
+		}
+		if fs.written.Len() != 0 {
+			t.Errorf("read(%q) wrote %q", q, fs.written.String())
+		}
+	}
+}
+
+// TestCatFileBatchContextDone checks that a read under a done context fails
+// and breaks the batch, both before the exchange and when the context ends
+// during it.
+func TestCatFileBatchContextDone(t *testing.T) {
+	t.Parallel()
+	t.Run("before", func(t *testing.T) {
+		t.Parallel()
+		ctx, cancel := context.WithCancel(context.Background())
+		cancel()
+		fs := newFakeStream("HEAD missing\n")
+		b := newCatFileBatch(ctx, fs)
+		if _, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, context.Canceled) {
+			t.Errorf("read = %v, want errGit and context.Canceled", err)
+		}
+		if fs.written.Len() != 0 || !b.broken {
+			t.Errorf("written %q, broken %v; want nothing written and a broken batch", fs.written.String(), b.broken)
+		}
+	})
+	t.Run("during", func(t *testing.T) {
+		t.Parallel()
+		ctx, cancel := context.WithCancel(context.Background())
+		fs := &cancelOnRead{fakeStream: newFakeStream("HEAD missing\n"), cancel: cancel}
+		b := newCatFileBatch(ctx, fs)
+		if _, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, context.Canceled) {
+			t.Errorf("read = %v, want errGit and context.Canceled: an answer read as the context ended is not used", err)
+		}
+		if !b.broken {
+			t.Error("the batch is not broken")
+		}
+	})
+}
+
+// cancelOnRead ends a context at the first read of the answer.
+type cancelOnRead struct {
+	*fakeStream
+	cancel context.CancelFunc
+}
+
+func (c *cancelOnRead) Read(p []byte) (int, error) {
+	c.cancel()
+	return c.fakeStream.Read(p)
+}
+
+// fakeBatch is an objectBatch whose close fails with closeErr.
+type fakeBatch struct {
+	closeErr error
+	closes   int
+}
+
+func (f *fakeBatch) read(string) (batchResult, error) { return batchResult{kind: batchMissing}, nil }
+func (f *fakeBatch) close() error                     { f.closes++; return f.closeErr }
+
+// TestBatchSlotClose checks the order of failures at close: the
+// evaluation's own failure comes first, and a failed close is reported as
+// errGit only when there is no other failure; a closed slot reads no more.
+func TestBatchSlotClose(t *testing.T) {
+	t.Parallel()
+	closeErr := errors.New("close failed")
+	evalErr := errors.New("evaluation failed")
+	newSlot := func(fb *fakeBatch) *batchSlot {
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			return fb, nil
+		}})
+		newBatchedGitClient(slot, "", nil, nil)
+		if _, err := slot.read("HEAD"); err != nil {
+			t.Fatal(err)
+		}
+		return slot
+	}
+	t.Run("close fails alone", func(t *testing.T) {
+		t.Parallel()
+		fb := &fakeBatch{closeErr: closeErr}
+		slot := newSlot(fb)
+		var err error
+		slot.closeInto(&err)
+		if !errors.Is(err, errGit) || !errors.Is(err, closeErr) || fb.closes != 1 {
+			t.Errorf("err = %v after %d closes, want errGit wrapping the close failure after one", err, fb.closes)
+		}
+		if _, readErr := slot.read("HEAD"); !errors.Is(readErr, errGit) {
+			t.Errorf("read after close = %v, want errGit", readErr)
+		}
+		var again error
+		slot.closeInto(&again)
+		if again != nil || fb.closes != 1 {
+			t.Errorf("second close = %v after %d closes, want nothing closed again", again, fb.closes)
+		}
+	})
+	t.Run("evaluation failed first", func(t *testing.T) {
+		t.Parallel()
+		fb := &fakeBatch{closeErr: closeErr}
+		slot := newSlot(fb)
+		err := evalErr
+		slot.closeInto(&err)
+		if err != evalErr || fb.closes != 1 { //nolint:errorlint // the same error value must be kept
+			t.Errorf("err = %v after %d closes, want the evaluation's failure unchanged after one", err, fb.closes)
+		}
+	})
+	t.Run("not started", func(t *testing.T) {
+		t.Parallel()
+		started := false
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			started = true
+			return &fakeBatch{}, nil
+		}})
+		var err error
+		slot.closeInto(&err)
+		if err != nil || started {
+			t.Errorf("close of an unused slot = %v, started %v; want nothing", err, started)
+		}
+	})
+	t.Run("start fails", func(t *testing.T) {
+		t.Parallel()
+		startErr := errors.New("start failed")
+		calls := 0
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			calls++
+			return nil, startErr
+		}})
+		g := newBatchedGitClient(slot, "", nil, nil)
+		for range 2 {
+			if _, err := g.batchRead("HEAD"); !errors.Is(err, startErr) {
+				t.Errorf("read = %v, want the start failure", err)
+			}
+		}
+		if calls != 1 {
+			t.Errorf("start called %d times, want once", calls)
+		}
+	})
+	t.Run("second client", func(t *testing.T) {
+		t.Parallel()
+		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
+			return &fakeBatch{}, nil
+		}})
+		newBatchedGitClient(slot, "", nil, nil)
+		g := newBatchedGitClient(slot, "", nil, nil)
+		if _, err := g.batchRead("HEAD"); !errors.Is(err, errGit) {
+			t.Errorf("read through a slot bound twice = %v, want errGit", err)
+		}
+	})
+	t.Run("client without a batch", func(t *testing.T) {
+		t.Parallel()
+		if _, err := newGitClient("", nil, nil).batchRead("HEAD"); !errors.Is(err, errGit) {
+			t.Errorf("read = %v, want errGit", err)
+		}
+	})
+}
+
+// TestObjectBatchSameAnswers checks that each read through the batch
+// returns what the command it replaces returns, run on the same
+// repository, for each kind of answer and for a name starting with '-',
+// which both refuse. A path with LF or CR, which the command reads, fails
+// without reaching git and leaves the batch usable.
+func TestObjectBatchSameAnswers(t *testing.T) {
+	t.Parallel()
+	f, root := newRepoOnRoot(t, collisionCommitA)
+	other := f.writeObject("commit", collisionCommit(collisionCommitB))
+	f.write("dir/file.txt", []byte("file\n"))
+	f.write("a\nb.txt", []byte("lf\n"))
+	f.write("a\rb.txt", []byte("cr\n"))
+	f.write("-dash.txt", []byte("dash\n"))
+	head := f.commit("second\n\nbody line\r\n")
+	f.git("tag", "-a", "-m", "tag", "v1", head)
+	f.git("update-ref", "refs/heads/-dash", head)
+	tree := strings.TrimSpace(f.git("rev-parse", "HEAD^{tree}"))
+	blob := strings.TrimSpace(f.git("rev-parse", "HEAD:dir/file.txt"))
+	requirePrefixObjects(t, f, root[:12], root, other)
+	inv, _, _ := f.inv(head)
+	ctx := context.Background()
+	g := batchedClient(t, inv, f.dir, nil)
+	direct := newGitClient(f.dir, gitEnv(inv), nil)
+
+	// The commands the batch replaces, as the reads ran them before.
+	oldVerify := func(spec string) (string, bool) {
+		out, err := direct.run(ctx, "rev-parse", "--verify", "--quiet", spec+"^{commit}")
+		return strings.TrimSuffix(string(out), "\n"), err == nil
+	}
+	oldBytes := func(args ...string) ([]byte, bool) {
+		out, err := direct.run(ctx, args...)
+		return out, err == nil
+	}
+
+	for _, spec := range []string{head, head[:12], "HEAD", "v1", "refs/tags/v1", tree, blob, root[:12], "nothing", "HEAD~5", "-dash"} {
+		want, wantOK := oldVerify(spec)
+		got, err := g.verifyCommit(ctx, spec)
+		if (err == nil) != wantOK || (wantOK && got != want) {
+			t.Errorf("verifyCommit(%q) = %q, %v; the command gives %q, ok %v", spec, got, err, want, wantOK)
+		}
+		if spec == "-dash" {
+			// resolveShortCommit is given only a record line's 12-hex ID.
+			continue
+		}
+		id, ok, err := resolveShortCommit(g, spec)
+		if err != nil || ok != wantOK || (wantOK && id != want) {
+			t.Errorf("resolveShortCommit(%q) = %q, %v, %v; the command gives %q, ok %v", spec, id, ok, err, want, wantOK)
+		}
+	}
+	for _, path := range []string{"dir/file.txt", "-dash.txt", "dir", "none.txt"} {
+		want, wantOK := oldBytes("cat-file", "blob", head+":"+path)
+		got, err := g.catFileBlob(ctx, head, path)
+		if (err == nil) != wantOK || !bytes.Equal(got, want) {
+			t.Errorf("catFileBlob(%q) = %q, %v; the command gives %q, ok %v", path, got, err, want, wantOK)
+		}
+	}
+	for _, path := range []string{"a\nb.txt", "a\rb.txt"} {
+		if _, ok := oldBytes("cat-file", "blob", head+":"+path); !ok {
+			t.Fatalf("the command cannot read %q, so the case checks nothing", path)
+		}
+		if got, err := g.catFileBlob(ctx, head, path); !errors.Is(err, errGit) {
+			t.Errorf("catFileBlob(%q) = %q, %v; want errGit", path, got, err)
+		}
+		if got, err := g.catFileBlob(ctx, head, "dir/file.txt"); err != nil || string(got) != "file\n" {
+			t.Errorf("catFileBlob after %q = %q, %v; want the batch still usable", path, got, err)
+		}
+	}
+	for _, id := range []string{head, root, tree, blob, strings.Repeat("1", 40), "-dash"} {
+		want, wantOK := oldBytes("cat-file", objectCommit, id)
+		got, err := g.commitObject(id)
+		if (err == nil) != wantOK || !bytes.Equal(got, want) {
+			t.Errorf("commitObject(%q) = %q, %v; the command gives %q, ok %v", id, got, err, want, wantOK)
+		}
+	}
+	s := &rrState{g: g}
+	for _, name := range []string{head, tree, blob, "v1", "HEAD", root[:12], "nothing", "-dash"} {
+		out, wantOK := oldBytes("cat-file", "-t", name)
+		want := strings.TrimSuffix(string(out), "\n")
+		got, err := s.objectType(name)
+		if (err == nil) != wantOK || got != want {
+			t.Errorf("objectType(%q) = %q, %v; the command gives %q, ok %v", name, got, err, want, wantOK)
+		}
+	}
+}
+
+// TestBatchClosedOnEveryPath runs each function that owns a batch on a
+// path that succeeds or fails late and on one that fails at the batch's
+// first read, and checks that each run closed every batch it started
+// before it returned.
+func TestBatchClosedOnEveryPath(t *testing.T) {
+	t.Parallel()
+	f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
+	f.write("work.txt", []byte("step 1\n"))
+	head := f.commit("step 1")
+	noObject := strings.Repeat("1", 40)
+	runs := []struct {
+		name string
+		args []string
+	}{
+		{"coverage", []string{"review-records", "coverage", "none", head}},
+		{"unreviewed", []string{"review-records", "unreviewed", head}},
+		{"cross-check", []string{"review-records", "cross-check", "launch", head, testPlanPath}},
+		{"review-range", []string{"review-records", "review-range", head, testPlanPath, "heavy"}},
+		{"cli-attempts", []string{"review-records", "cli-attempts", head}},
+		{"cross-check-fixes", []string{"review-records", "cross-check-fixes", head}},
+		{"merge-reference", []string{"review-records", "merge-reference", head, head}},
+		{"merge-gate", []string{"review-records", "merge-gate", "none", head, testPlanPath, "heavy"}},
+		{"relay-inputs", []string{"relay-inputs", head}},
+		{"high-review", []string{"high-review", testPlanPath, "1", mb}},
+		{"adr-candidates", []string{"adr-candidates"}},
+	}
+	for _, r := range runs {
+		for _, om := range []string{mb, noObject} {
+			t.Run(r.name+" origin/main "+om[:4], func(t *testing.T) {
+				t.Parallel()
+				inv, _, stderr := f.inv(om, r.args...)
+				started, closed := 0, 0
+				inv.startBatch = func(ctx context.Context, dir string, env, args []string) (objectBatch, error) {
+					b, err := startCatFileBatch(ctx, dir, env, args)
+					if err == nil {
+						started++
+						b = &countedBatch{objectBatch: b, onClose: func(bool) { closed++ }}
+					}
+					return b, err
+				}
+				_, err := runWithErr(context.Background(), inv)
+				if om == noObject && err == nil {
+					t.Fatalf("the run passed with origin/main naming no object, stderr %q", stderr.String())
+				}
+				if started != 1 || closed != 1 {
+					t.Errorf("started %d batches and closed %d before returning (err %v); want one of each", started, closed, err)
+				}
+			})
+		}
+	}
+}
diff --git a/internal/decide/object_read_guard_test.go b/internal/decide/object_read_guard_test.go
new file mode 100644
index 00000000..d2ba1310
--- /dev/null
+++ b/internal/decide/object_read_guard_test.go
@@ -0,0 +1,422 @@
+//go:build test
+
+package decide
+
+import (
+	"context"
+	"errors"
+	"os"
+	"os/exec"
+	"path/filepath"
+	"strconv"
+	"strings"
+	"testing"
+	"time"
+)
+
+// The guards of decide's object reads (git cat-file and rev-parse
+// --verify) that no other test reaches: a commit git cannot read, an
+// abbreviated ID that names more than one object, a blob read of a tree, and
+// a run stopped while a git runs.
+
+// Objects whose IDs share their first 12 hexadecimal digits. Each commit is
+// collisionCommit(n), a root commit on the empty tree; each blob is
+// collisionBlob(n). The nonces were found once by a birthday search over
+// 2^26 commits and 2^26 blobs of these forms; the tests check the shared
+// prefixes before they rely on them.
+const (
+	// collisionCommitA and collisionCommitB are two commits whose IDs start
+	// with 7971ff0c4849.
+	collisionCommitA = 8432057
+	collisionCommitB = 22240283
+	// collisionCommitC is a commit and collisionBlobC a blob whose IDs start
+	// with 98ad7864f74f.
+	collisionCommitC = 873753
+	collisionBlobC   = 54071504
+)
+
+// emptyTreeID is the ID of the tree with no entries.
+const emptyTreeID = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
+
+func collisionCommit(n int) []byte {
+	return []byte("tree " + emptyTreeID + "\nauthor A <a@example.invalid> 1 +0000\ncommitter A <a@example.invalid> 1 +0000\n\nnonce " + strconv.Itoa(n) + "\n")
+}
+
+func collisionBlob(n int) []byte {
+	return []byte("nonce " + strconv.Itoa(n) + "\n")
+}
+
+// writeObject writes data to the fixture's object database as an object of
+// kind and returns its ID.
+func (f *repoFixture) writeObject(kind string, data []byte) string {
+	f.t.Helper()
+	file := filepath.Join(f.t.TempDir(), "object")
+	if err := os.WriteFile(file, data, 0o600); err != nil {
+		f.t.Fatal(err)
+	}
+	return strings.TrimSpace(f.git("hash-object", "-t", kind, "-w", file))
+}
+
+// newRepoOnRoot returns a fixture whose branch main starts at the root
+// commit collisionCommit(rootNonce), with the work tree and index empty.
+func newRepoOnRoot(t *testing.T, rootNonce int) (*repoFixture, string) {
+	t.Helper()
+	f := newRepoFixture(t)
+	if tree := f.writeObject("tree", nil); tree != emptyTreeID {
+		t.Fatalf("empty tree = %s, want %s", tree, emptyTreeID)
+	}
+	root := f.writeObject("commit", collisionCommit(rootNonce))
+	f.git("update-ref", "refs/heads/main", root)
+	return f, root
+}
+
+// requirePrefixObjects fails t unless git lists exactly want as the objects
+// whose IDs start with prefix.
+func requirePrefixObjects(t *testing.T, f *repoFixture, prefix string, want ...string) {
+	t.Helper()
+	got := strings.Fields(f.git("rev-parse", "--disambiguate="+prefix))
+	if len(got) != len(want) {
+		t.Fatalf("objects starting with %s = %v, want %v, so the case checks nothing", prefix, got, want)
+	}
+	for _, w := range want {
+		if !strings.Contains(" "+strings.Join(got, " ")+" ", " "+w+" ") {
+			t.Fatalf("objects starting with %s = %v, want %v, so the case checks nothing", prefix, got, want)
+		}
+	}
+}
+
+// TestObjectReadUnreadableCommit checks that a branch commit whose object
+// git cannot read fails the run. The commit-graph lets git rev-list and git
+// merge-base walk past the commit whose loose object is removed, so only the
+// read of the commit object itself meets the missing object.
+func TestObjectReadUnreadableCommit(t *testing.T) {
+	t.Parallel()
+	setup := func(t *testing.T) (*repoFixture, string, string) {
+		t.Helper()
+		f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
+		f.write("work.txt", []byte("step 1\n"))
+		c1 := f.commit("step 1")
+		f.write("work.txt", []byte("step 2\n"))
+		head := f.commit("step 2")
+		f.git("commit-graph", "write", "--reachable")
+		if err := os.Remove(filepath.Join(f.dir, ".git", "objects", c1[:2], c1[2:])); err != nil {
+			t.Fatal(err)
+		}
+		if got := strings.Fields(f.git("rev-list", mb+".."+head)); len(got) != 2 {
+			t.Fatalf("git rev-list without c1's object = %v, want two commits, so the case checks nothing", got)
+		}
+		probe := exec.Command("git", "cat-file", "-e", c1) //nolint:gosec // git with test fixture arguments
+		probe.Dir, probe.Env = f.dir, f.env()
+		if probe.Run() == nil {
+			t.Fatal("git still reads c1's object, so the case checks nothing")
+		}
+		return f, mb, head
+	}
+	t.Run("review-records", func(t *testing.T) {
+		t.Parallel()
+		f, mb, head := setup(t)
+		inv, stdout, stderr := f.inv(mb, "review-records", "cli-attempts", head)
+		code, err := runWithErr(context.Background(), inv)
+		if code != exitFail || !errors.Is(err, errGit) || stdout.String() != "FAIL\n" || stderr.Len() == 0 {
+			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 1, FAIL alone, errGit", code, err, stdout.String(), stderr.String())
+		}
+	})
+	t.Run("high-review", func(t *testing.T) {
+		t.Parallel()
+		f, mb, _ := setup(t)
+		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
+		code, err := runWithErr(context.Background(), inv)
+		if code != exitOK || !errors.Is(err, errGit) || stdout.String() != "RUN\n" || stderr.Len() == 0 {
+			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 0, RUN alone, errGit", code, err, stdout.String(), stderr.String())
+		}
+	})
+}
+
+// TestObjectReadAmbiguousPrefix checks how a record line's 12-digit ID that
+// names more than one object reads. Each case has a control without the
+// object that makes the ID ambiguous, so the record is known to count
+// otherwise.
+func TestObjectReadAmbiguousPrefix(t *testing.T) {
+	t.Parallel()
+
+	// An implementation record whose START names two commits is ignored,
+	// so the commit it would cover leaves the review to run; a failure of
+	// the run would be RUN too, so the error is checked.
+	highReview := func(t *testing.T, ambiguous bool) (string, error) {
+		t.Helper()
+		f, root := newRepoOnRoot(t, collisionCommitA)
+		f.write(contextDocRepoPath, []byte(minimalValidContext))
+		f.write(testPlanPath, readTestdata(t, "markers_high.md"))
+		mb := f.commit("init")
+		f.git("update-ref", "refs/remotes/origin/main", mb)
+		f.git("switch", "-q", "-c", "feature")
+		f.write("work.txt", []byte("step 1\n"))
+		x1 := f.commit("step 1")
+		f.commit("record\n\nImplementation model: " + root[:12] + ".." + x1[:12] + " claude-opus-4-7")
+		want := []string{root}
+		if ambiguous {
+			want = append(want, f.writeObject("commit", collisionCommit(collisionCommitB)))
+		}
+		requirePrefixObjects(t, f, root[:12], want...)
+		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
+		code, err := runWithErr(context.Background(), inv)
+		if code != exitOK {
+			t.Fatalf("code = %d, stderr %q", code, stderr.String())
+		}
+		return stdout.String(), err
+	}
+	t.Run("high-review control", func(t *testing.T) {
+		t.Parallel()
+		if out, err := highReview(t, false); out != "NONE all-high\n" || err != nil {
+			t.Errorf("got %q, %v; want NONE all-high", out, err)
+		}
+	})
+	t.Run("high-review START names two commits", func(t *testing.T) {
+		t.Parallel()
+		if out, err := highReview(t, true); out != "RUN\n" || err != nil {
+			t.Errorf("got %q, %v; want RUN with no error", out, err)
+		}
+	})
+
+	// A Cross-check fixes line whose START is the merge-base. cross-check-
+	// fixes fails when the line's range does not pass, so a START that names
+	// two commits fails the run, and a START whose ID a blob shares still
+	// names its one commit.
+	fixes := func(t *testing.T, rootNonce int, extra func(f *repoFixture) string) (int, string, error) {
+		t.Helper()
+		f, root := newRepoOnRoot(t, rootNonce)
+		f.git("switch", "-q", "-c", "feature")
+		f.write("work.txt", []byte("step 1\n"))
+		f.commit("step 1")
+		f.write("work.txt", []byte("step 2\n"))
+		c2 := f.commit("step 2")
+		head := f.commit("fixes\n\nCross-check fixes: " + root[:12] + ".." + c2[:12])
+		want := []string{root}
+		if extra != nil {
+			want = append(want, extra(f))
+		}
+		requirePrefixObjects(t, f, root[:12], want...)
+		inv, stdout, _ := f.inv(root, "review-records", "cross-check-fixes", head)
+		code, err := runWithErr(context.Background(), inv)
+		return code, stdout.String(), err
+	}
+	listed := func(t *testing.T, code int, out string, err error) {
+		t.Helper()
+		if code != exitOK || err != nil || !strings.HasPrefix(out, "LIST 2\n") {
+			t.Errorf("got code=%d err=%v stdout=%q, want exit 0 and LIST 2", code, err, out)
+		}
+	}
+	t.Run("review-records control", func(t *testing.T) {
+		t.Parallel()
+		code, out, err := fixes(t, collisionCommitA, nil)
+		listed(t, code, out, err)
+	})
+	// Each of the two commits is the root once, so a read that took either
+	// one of the two names would pass the range in one of the cases.
+	for _, pair := range [][2]int{{collisionCommitA, collisionCommitB}, {collisionCommitB, collisionCommitA}} {
+		t.Run("review-records START names two commits, root "+strconv.Itoa(pair[0]), func(t *testing.T) {
+			t.Parallel()
+			code, out, err := fixes(t, pair[0], func(f *repoFixture) string {
+				return f.writeObject("commit", collisionCommit(pair[1]))
+			})
+			if code != exitFail || !errors.Is(err, errUsage) || out != "FAIL\n" {
+				t.Errorf("got code=%d err=%v stdout=%q, want exit 1, FAIL alone, errUsage", code, err, out)
+			}
+		})
+	}
+	t.Run("review-records START names a commit and a blob", func(t *testing.T) {
+		t.Parallel()
+		code, out, err := fixes(t, collisionCommitC, func(f *repoFixture) string {
+			return f.writeObject("blob", collisionBlob(collisionBlobC))
+		})
+		listed(t, code, out, err)
+	})
+}
+
+// TestObjectReadBlobOfTree checks that a blob read of a path that names a
+// tree fails. Every caller checks first that the path is a regular file (git
+// ls-tree or git diff-tree), so no subcommand reaches this read with a tree;
+// the read is checked on its own.
+func TestObjectReadBlobOfTree(t *testing.T) {
+	t.Parallel()
+	f := newRepoFixture(t)
+	f.write("dir/file.txt", []byte("x\n"))
+	head := f.commit("init")
+	inv, _, _ := f.inv(head)
+	g := batchedClient(t, inv, f.dir, nil)
+	if out, err := g.catFileBlob(context.Background(), head, "dir"); !errors.Is(err, errGit) {
+		t.Errorf("catFileBlob of a tree = %q, %v; want errGit", out, err)
+	}
+	if out, err := g.catFileBlob(context.Background(), head, "dir/file.txt"); err != nil || string(out) != "x\n" {
+		t.Errorf("catFileBlob of a blob = %q, %v; want its content", out, err)
+	}
+}
+
+// TestObjectReadStoppedRun checks that a run whose context is cancelled
+// while one of its git commands runs fails, at each git command in turn:
+// a cancelled read never reads as an answer, such as "not found" or "not an
+// ancestor". Every git command after the cancelled one fails as well, so a
+// cancelled read misread as an answer fails this test only when no git
+// command follows it; each case ends with a read whose answer decides the
+// output. A fake git first on PATH counts its calls, and the request lines
+// a git cat-file --batch call is sent, and, at the chosen one, marks itself
+// started and waits; the test then cancels the run. It sets
+// PATH, so it does not run in parallel.
+func TestObjectReadStoppedRun(t *testing.T) {
+	realGit, err := exec.LookPath("git")
+	if err != nil {
+		t.Fatal(err)
+	}
+	bin := t.TempDir()
+	count, stopAt, started := filepath.Join(bin, "count"), filepath.Join(bin, "stop-at"), filepath.Join(bin, "started")
+	// step counts one call or request and, at the chosen one, marks the
+	// fake started and waits.
+	step := "n=$(( $(cat '" + count + "') + 1 ))\necho $n > '" + count + "'\n" +
+		"if [ \"$n\" -eq \"$(cat '" + stopAt + "')\" ]; then : > '" + started + "'; exec /bin/sleep 60; fi\n"
+	script := "#!/bin/sh\n" + step +
+		// A git cat-file --batch call also counts each request line it is
+		// sent, and waits at the chosen one before passing it on.
+		"case \" $* \" in *\" --batch \"*)\n" +
+		"while IFS= read -r q; do\n" + step + "printf '%s\\n' \"$q\"\ndone | '" + realGit + "' \"$@\"\nexit\n;;\nesac\n" +
+		"exec '" + realGit + "' \"$@\"\n"
+	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil { //nolint:gosec // an executable test script
+		t.Fatal(err)
+	}
+
+	cases := []struct {
+		name    string
+		failOut string
+		setup   func(t *testing.T) Invocation
+	}{
+		{
+			// A done record whose range resolves and whose later commit is
+			// excludable: SKIP, after rev-parse --verify of both IDs.
+			name:    "high-review",
+			failOut: "RUN\n",
+			setup: func(t *testing.T) Invocation {
+				t.Helper()
+				f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
+				f.write("work.txt", []byte("step 1\n"))
+				x1 := f.commit("step 1")
+				done := "High review: done " + mb[:12] + ".." + x1[:12] + " (critical 0, major 0, minor 0)"
+				f.commit("record\n\n" + done)
+				inv, _, _ := f.inv(mb, "high-review", testPlanPath, "1", mb)
+				return inv
+			},
+		},
+		{
+			// The attempt record is in the oldest commit, so cli-attempts
+			// reads every branch commit and its last git command is the
+			// read of that commit: SOME.
+			name:    "review-records",
+			failOut: "FAIL\n",
+			setup: func(t *testing.T) Invocation {
+				t.Helper()
+				f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
+				f.commit("attempt\n\nLocal CLI review: attempt started")
+				f.write("work.txt", []byte("step 1\n"))
+				head := f.commit("step 1")
+				inv, _, _ := f.inv(mb, "review-records", "cli-attempts", head)
+				return inv
+			},
+		},
+	}
+	for _, c := range cases {
+		t.Run(c.name, func(t *testing.T) {
+			inv := c.setup(t)
+			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
+			inv.Path = os.Getenv("PATH")
+			run := func(at int) (string, error) {
+				t.Helper()
+				for name, data := range map[string]string{count: "0", stopAt: strconv.Itoa(at)} {
+					if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
+						t.Fatal(err)
+					}
+				}
+				_ = os.Remove(started)
+				ctx, cancel := context.WithCancel(context.Background())
+				defer cancel()
+				go func() {
+					for ctx.Err() == nil {
+						if _, err := os.Stat(started); err == nil {
+							cancel()
+							return
+						}
+						time.Sleep(5 * time.Millisecond)
+					}
+				}()
+				var stdout, stderr strings.Builder
+				inv.Stdout, inv.Stderr = &stdout, &stderr
+				_, err := runWithErr(ctx, inv)
+				return stdout.String(), err
+			}
+			whole, err := run(0)
+			if err != nil || whole == c.failOut {
+				t.Fatalf("the run without a stop = %q, %v, so the case checks nothing", whole, err)
+			}
+			data, err := os.ReadFile(count) //nolint:gosec // the fake git's counter under t.TempDir
+			if err != nil {
+				t.Fatal(err)
+			}
+			calls, err := strconv.Atoi(strings.TrimSpace(string(data)))
+			if err != nil || calls < 2 {
+				t.Fatalf("git calls = %q, %v", data, err)
+			}
+			for at := 1; at <= calls; at++ {
+				if out, err := run(at); err == nil || out != c.failOut {
+					t.Errorf("stopped at git call %d of %d: got %q, %v; want %q and an error", at, calls, out, err, c.failOut)
+				}
+			}
+		})
+	}
+}
+
+// TestObjectReadNameWithLF checks that a name holding LF, which git reads
+// as a revision (here <id>^{/<text>}, the commit reachable from <id> whose
+// message matches <text>), is not resolved: the batch does not take it, so
+// high-review fails on the safe side with RUN, though git resolves the name
+// and the run with the commit's ID prints SKIP. The name is BASE of
+// high-review, the one name decide reads as a revision without requiring
+// 40 hexadecimal characters.
+func TestObjectReadNameWithLF(t *testing.T) {
+	t.Parallel()
+	f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
+	f.write("work.txt", []byte("step 1\n"))
+	x1 := f.commit("step 1")
+	f.commit("record\n\nHigh review: done " + mb[:12] + ".." + x1[:12] + " (critical 0, major 0, minor 0)")
+	// lfName names mb by a message search ending in the LF after "init".
+	lfName := mb + "^{/init\n}"
+	if got := strings.TrimSpace(f.git("rev-parse", "--verify", "--quiet", lfName+"^{commit}")); got != mb {
+		t.Fatalf("git resolves %q to %q, want %s, so the case checks nothing", lfName, got, mb)
+	}
+	run := func(base string) (string, error) {
+		inv, stdout, _ := f.inv(mb, "high-review", testPlanPath, "1", base)
+		_, err := runWithErr(context.Background(), inv)
+		return stdout.String(), err
+	}
+	if got, err := run(mb); err != nil || !strings.HasPrefix(got, "SKIP ") {
+		t.Fatalf("the run with BASE as an ID = %q, %v; want SKIP, so the case checks nothing", got, err)
+	}
+	if got, err := run(lfName); got != highReviewRunOut || !errors.Is(err, errGit) {
+		t.Errorf("got stdout=%q err=%v, want %q and errGit", got, err, highReviewRunOut)
+	}
+}
+
+// TestObjectReadOutsideRepository checks that an object read git fails
+// is errGit: the client runs in a directory that is not a repository, where
+// git cat-file --batch exits 128. Each read has its own client, so each
+// reaches git rather than a batch an earlier failure broke.
+func TestObjectReadOutsideRepository(t *testing.T) {
+	t.Parallel()
+	f := newRepoFixture(t)
+	inv, _, _ := f.inv(emptyTreeID)
+	dir := t.TempDir()
+	ctx := context.Background()
+	if out, err := batchedClient(t, inv, dir, nil).catFileBlob(ctx, "HEAD", "a.txt"); !errors.Is(err, errGit) {
+		t.Errorf("catFileBlob = %q, %v; want errGit", out, err)
+	}
+	s := &rrState{g: batchedClient(t, inv, dir, nil)}
+	if typ, err := s.objectType(emptyTreeID); !errors.Is(err, errGit) {
+		t.Errorf("objectType = %q, %v; want errGit", typ, err)
+	}
+}
diff --git a/internal/devscripts/review_records_test.go b/internal/devscripts/review_records_test.go
index 243c8706..dc208604 100644
--- a/internal/devscripts/review_records_test.go
+++ b/internal/devscripts/review_records_test.go
@@ -1465,6 +1465,26 @@ func coverageCases() []rrCase {
 		{name: "LAST_REVIEWED names no commit", setup: func(f *rrFixture) []string {
 			return []string{strings.Repeat("0", 40), f.head()}
 		}},
+		// A tree or a blob as HEAD also stops git merge-base later; a tag
+		// of a commit is stopped only by the check of HEAD's object type,
+		// since git peels it everywhere else.
+		{name: "HEAD names a tree", setup: func(f *rrFixture) []string {
+			return []string{"none", f.rev("HEAD^{tree}")}
+		}},
+		{name: "HEAD names a blob", setup: func(f *rrFixture) []string {
+			return []string{"none", f.rev("HEAD:" + rrSource)}
+		}},
+		{name: "HEAD names a tag of a commit", setup: func(f *rrFixture) []string {
+			f.work("c1")
+			f.git("tag", "-a", "-m", "tag", "head-tag", "HEAD")
+			return []string{"none", f.rev("refs/tags/head-tag")}
+		}},
+		{name: "LAST_REVIEWED names a tag of a commit", setup: func(f *rrFixture) []string {
+			f.work("c1")
+			f.git("tag", "-a", "-m", "tag", "last-tag", "HEAD")
+			f.work("c2")
+			return []string{f.rev("refs/tags/last-tag"), f.head()}
+		}},
 		{name: "PLAN of another form", setup: func(f *rrFixture) []string {
 			return rrNone(f, "../"+rrMarkersPlan)
 		}},
unchanged: PASS
````

-   **AC-13（PR-3）:** PR-3 は、今のテストの準備の流れを変えていない。足したテストの前提の検査（`TestObjectReadAmbiguousPrefix` の共有する接頭辞の確かめと、2 つめのオブジェクトのない対照など）は、それぞれのコミット（`d35d21e4`・`b603ad36`）のメッセージに、守りを取り除いて失敗することとあわせて書いた。


#### PR-4 の差分確認（AC-13・AC-16・AC-18・AC-19・AC-22）

-   **`_checks/unchanged.sh` の実行と出力（AC-16・AC-18・AC-19）:**
    -   Merge-base: `d764424f18cdfcd34abf894b5b11dc4d986de6c6`
    -   Compared commit: `5e970b3ff21554d9af4712e4ea69923d8b94cea8`（F-002 の AFTER `55a1dd8d` と、タスクのディレクトリの下だけが異なる）
    -   実行コマンド: `bash docs/tasks/0141_test_spawn_reduction/_checks/unchanged.sh d764424f18cdfcd34abf894b5b11dc4d986de6c6 5e970b3ff21554d9af4712e4ea69923d8b94cea8`
    -   取り込みの前の merge-base `d4df3540` と、その時の head でも、`unchanged: PASS` だった。

````text
base: d764424f18cdfcd34abf894b5b11dc4d986de6c6
head: 5e970b3ff21554d9af4712e4ea69923d8b94cea8
makefile_and_workflows: unchanged
const_protocol: unchanged (3 declarations)
decide_test_files (19):
  internal/decide/adr_candidates_test.go
  internal/decide/decide_test.go
  internal/decide/fixpr_route_test.go
  internal/decide/harness_mapping_test.go
  internal/decide/high_review_test.go
  internal/decide/memo_test.go
  internal/decide/merge_compute_test.go
  internal/decide/model_families_test.go
  internal/decide/object_batch_test.go
  internal/decide/object_read_guard_test.go
  internal/decide/relay_inputs_test.go
  internal/decide/review_records_test.go
  internal/decide/worktree_state_test.go
  internal/devscripts/adr_candidates_docs_test.go
  internal/devscripts/decide_launcher_test.go
  internal/devscripts/fixture_cache_test.go
  internal/devscripts/gitfixture_helpers_test.go
  internal/devscripts/high_review_decision_test.go
  internal/devscripts/review_records_test.go
== decide test diff hunks ==
(no diff)
unchanged: PASS
````

-   **並列の度合い（AC-16）:** `git diff d764424f..HEAD -- '*_test.go'` を読んだ。`t.Parallel()` を消した行はない（足した行は、新しいテストの 9 行）。BASE にあった最上位のテスト関数とサブテストは、消しも移しもしていない。既定から外す条件（`t.Skip`・`testing.Short`）と待ち（`time.Sleep`・同期の仕組み・`TestMain`）も足していない（`git diff d764424f..HEAD -- '*.go'` の足した行を探して確かめた）。
-   **ケースの前提の検査（AC-13）:** PR-4 が変えた既存のテストのファイルは、`internal/fixprguard/configlist_test.go`（`configListDigest` の戻り値が 1 つ増えたことに合わせた呼び方の変更だけ）と `internal/gitstate/configlist_test.go`（テストを足しただけで、消した行はない）である。補助の変更は、`internal/gitstate/test_helpers.go` の `runGit` を、コマンドを作る `gitCmd` と分けたこと、`internal/fixprguard/test_helpers_git.go` の古いコメントを直したことである。既存のケースの前提の検査は変えていない。
-   **`fixprguard` の契約（AC-18）:** 引数・出力・終了コードを変えていない（7.8）。`const Protocol` の宣言は 3 つとも変わっていない（上の出力）。ガイドと手順の文書は変えていない。
-   **`decide` のテスト（AC-19）:** `decide` のテストのファイル（19）に差分はない（上の出力の `(no diff)`）。
-   **AFTER の `make test` と `make lint`（AC-22）:** `5e970b3f`（F-002 の AFTER `55a1dd8d` とタスクのディレクトリの下だけが異なる）で、`make test` が終了コード 0 で終わり（`make test-parse-norace` を含む）、`make lint` が `0 issues.` と終了コード 0 で終わった（2026-12-14）。

### 7.5. 一時スクリプトの記録（`_checks/measure.sh`・`listtests.go`・`forkorigin.go`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/measure.sh` と、その補助の `listtests.go`・`forkorigin.go`。選定の計測、F-002 の計測、起動の内訳を出す（設計書 3.4.1）。AC-02・AC-03・AC-05〜AC-08 を確かめる。
-   **判定:**
    -   作業ツリーがきれいであること（前と後）
    -   作業ツリーの外にコピーしたスクリプトと補助から走ること
    -   ロードアベレージが、待てる時間のうちに閾値以下になること
    -   時間とラッパーの記録の値を読め、数であること
    -   選んだ関数がすべて `pass` で終わること
    -   バイナリと関数の一覧のコミットが、取り出したコミットと同じであること
    -   トレースに事象があること
    -   どの終わり方でも元のブランチに戻っていること
-   **壊し確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 1-1）。
-   **予定の実行:**
    -   ステップ 1-4（選定のコミット）と、PR ごとに、PR を作る前（ステップ 2-9・3-8・4-5）に、人が機械を空けた後に `/runplan` が実行する。
    -   記録の後に、タスクのディレクトリの外のファイルが変わったとき（レビューの直し、`origin/main` の取り込み）は、変えた人が人に尋ねてから実行し直す。スクリプトが変わったときは、壊し確認もやり直す（`requirements_process.md` の「Temporary script record」の「Rewriting」）。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** コミット `1c36ad9d903b253995f3d298ad738568b14d0d14`（`-race` を外した版、1.3.4）の内容で、正常系が通ることと、8 つの判定すべてが壊しで失敗すること（終了コード 1）を確かめた（2026-12-14）。前の記録（コミット `9351ea357c5de5cf105c98081f3c7ce54e06876f`）は、この記録で置き換えた。
    -   **正常系:** `CHECK_PKGS=github.com/isseis/yt2column/internal/fixprroute` で `files` を 1 巡走らせ、終了コード 0 で 2 ファイルの行を出した。作ったテストのバイナリの `go version -m` は `build -tags=test` だけを持ち、`-race` を持たない。
    -   **作業ツリーがきれいであること（前と後）:** 作業ツリーに未追跡ファイルを置いた状態で `files` を実行し、`the work tree is not clean (before)` で失敗（exit 1）。
    -   **作業ツリーの外にコピーしたスクリプトと補助から走ること:** 出力先に作業ツリー内のパスを渡した `select` が `path must be outside every git worktree` で失敗（exit 1）。また `MEASURE_WORKTREE_ROOT` を設定して作業ツリー内の `measure.sh` を直接起動した実行も同じ理由で失敗（exit 1）。
    -   **ロードアベレージが、待てる時間のうちに閾値以下になること:** `vm.loadavg` に `{ 99.00 99.00 99.00 }` を返す偽の `sysctl` を `PATH` の先頭に置き、`MEASURE_LOAD_TIMEOUT=1 MEASURE_LOAD_POLL=1` で `files` を実行し、`1-minute load average (99.00) stayed above 4.0 for 1s` で失敗（exit 1）。
    -   **時間とラッパーの記録の値を読め、数であること:** `overall.tsv` に非数値 `abc` を入れた `select` が `unreadable overall row 1` で失敗（exit 1）、`files.tsv` に非数値 `xyz` を入れた `select` が `unreadable file row 1` で失敗（exit 1）。また存在しないファイル `nonexistent.go` を渡した `funcs` が `unknown file nonexistent.go` で失敗（exit 1）。
    -   **選んだ関数がすべて `pass` で終わること:** `PATH` から `deadcode` のディレクトリを外して `internal/devguard/deadcode_test.go` の `TestMakeDeadcodeScope`（skip する）を `f002` で実行し、`TestMakeDeadcodeScope did not pass` で失敗（exit 1）。
    -   **バイナリと関数の一覧のコミットが、取り出したコミットと同じであること:** 出力先の `commits/<oid>/commit.txt` に別のコミット ID を書いた状態で `files` を実行し、`commit marker (...) does not match checked-out commit` で失敗（exit 1）。
    -   **トレースに事象があること:** 空入力（`/dev/null`）を `forkorigin.go` に渡し、`forkorigin: FAIL: no trace events in input` で失敗（exit 1）。
    -   **どの終わり方でも元のブランチに戻っていること:** 次の 3 つを確かめた。
        -   想定と異なるブランチ名を渡した `f002` が `HEAD is on branch ...; expected wrong-branch` で失敗（exit 1）。
        -   BASE（`HEAD^`）を detached HEAD で取り出した後に、存在しない関数名で `unknown function ...` と失敗させた `f002` が、終了コード 1 で終わった後に、`HEAD` が元のブランチ `isseis/0141-test-spawn-reduction-07` の元のコミットに戻っていた。
        -   同じ失敗で、元のブランチへの `checkout` だけを断る偽の `git` を `PATH` の先頭に置くと、`failed to restore branch isseis/0141-test-spawn-reduction-07` を報告して終了コード 1 で終わった（`HEAD` は BASE の detached のまま残り、手で戻した）。
-   **実行の記録:** （7.1 に置く）

### 7.6. 一時スクリプトの記録（`_checks/names.sh`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/names.sh`。BASE と AFTER の名前の集まりを比べる（設計書 3.4.2）。AC-10・AC-14・AC-15 を確かめる。
-   **判定:**
    -   作業ツリーが前と後で同じであること
    -   `go test` の終了コードが 0 で、`fail` の事象がないこと
    -   `go test -json` の行を読めること
    -   `pass` の名前の集まりが、最上位のテスト関数ごとに同じであること（対応と削ったケースを当てた後）
    -   `skip` の名前の集まりが同じであること
    -   増えた名前が、足した名前の一覧に入っていること
    -   入力のファイル（名前の対応、削ったケース、足した名前）を読めること
-   **壊し確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 1-2）。
-   **予定の実行:** PR ごとに、PR を作る前（ステップ 2-9・3-8・4-5）に、`/runplan` が実行する。走らせ直しは 7.5 と同じである。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** コミット `32e9be81654f62be67627b9a869c68b9813035bb` の内容で、7 つの判定すべてが壊しで失敗すること（終了コード 1）を確かめた。
    -   **作業ツリーが前と後で同じであること:** テスト実行中に作業ツリーへ未追跡ファイルを作る偽の `go` で実行し、`work tree state changed during names.sh run` で失敗（exit 1）。
    -   **`go test` の終了コードが 0 で、`fail` の事象がないこと:** 終了コード 1 を返す偽の `go` で `go test failed`（exit 1）、終了コード 0 のまま `Action: "fail"` を出力する偽の `go` で `fail event found in go test -json output`（exit 1）。
    -   **`go test -json` の行を読めること:** JSON でない文字列を出力する偽の `go` で `unreadable go test -json output` で失敗（exit 1）。
    -   **`pass` の名前の集まりが、最上位のテスト関数ごとに同じであること（対応と削ったケースを当てた後）:** AFTER で `TestA/sub2` を欠落させた偽の `go` で `missing pass in AFTER` で失敗（exit 1）。
    -   **`skip` の名前の集まりが同じであること:** BASE にあった `TestA/sk` の skip を AFTER で欠落させた偽の `go` で `missing skip in AFTER` で失敗（exit 1）。
    -   **増えた名前が、足した名前の一覧に入っていること:** AFTER に `TestA/extra` を増やし `--added` なしで実行して `unlisted extra pass in AFTER` で失敗（exit 1）。同じ入力を `--added` に載せると通過（exit 0）。
    -   **入力のファイル（名前の対応、削ったケース、足した名前）を読めること:** 2 列の不正な `--map`、存在しない `--deleted`、1 列の不正な `--added` のいずれも終了コード 1 で失敗。
-   **実行の記録:** （7.2 に置く）

### 7.7. `decide` のツールのコミットの記録（PR-3、AC-17・AC-20）

#### ステップ 3-1 の洗い直し（`origin/main` `7f35a273`）

-   **閉じる時の関数（設計書 3.2.1 に足すもの）:** 0151・0154 が、まとめた読み取りを呼ぶモードとサブコマンドを足した。どれも `loadBranch` を直に呼ぶ。そのため、設計書の一覧に次の 5 つを足す。
    -   `review-records`: `rrCliAttempts`・`rrCrossCheckFixes`（`internal/decide/review_records.go:885`・`:912`）、`rrMergeReference`（`internal/decide/merge_reference.go:52`）、`rrMergeGate`（`internal/decide/merge_gate.go:26`）。
    -   `relay-inputs`: `evalRelayInputs`（`internal/decide/relay_inputs.go:111`）。
    -   **足さないもの:** `fixpr-route`（`internal/decide/fixpr_route.go:245`）と `worktree-state` は `gitClient` を使わず、自分の実行の手段で git を起動する。`mergeGit` の一時のオブジェクトのディレクトリの client（`internal/decide/merge_compute.go:64`）は `git merge-tree` だけを走らせ、まとめた読み取りを呼ばない。
    -   **今の後始末との関係:** `rrState` には、0151 が足した一時のオブジェクトのディレクトリの後始末（`close`・`closeInto`、`merge_compute.go:69`・`:218`）がある。これを `defer` するのは `rrCoverage` と `rrMergeGate` だけである。batch は、設計書のとおり閉じる時の関数が作って `defer` で閉じ、この後始末とは別に持つ。
-   **`readCommitObject` の呼び出し元:** どれも、コミットと確かめた ID だけを渡す。タグの ID を渡しうる呼び出し元はない。
    -   **`readCommit`（`internal/decide/git.go:196`）:** `high_review.go:278`・`:354` は `rev-list` の出力を、`:452` は `rev-list` の出力（`checkDoneRecord` の `after`）を渡す。
    -   **`(*rrState).commit`（`review_records.go:1125`）:** 渡す ID は、次のどれかである。
        -   `rev-list` の出力（`branchList`・`ordered`・`judged`・`after` などの一覧と、その要素の `holder`）。
        -   `inBranch` で枝のコミットと確かめた引数（`merge_reference.go:66` の MERGE）。
        -   `resolve12` が種類を `commit` と確かめた答え（`namedMerges` の `m`）。
        -   `loadBranch` が `objectType` で `commit` と確かめた HEAD から、`inBranch` の間だけ親をたどる値（`bookkeeping.go:58`）。
-   **守りのテスト:** 設計書 3.5.1 の表の守りを、今のコードで 1 つずつ取り除き、`go test -tags test -count=1 -run <テスト>` で失敗するかを確かめた（取り除いた変更は作業ツリーで戻し、コミットしていない）。
    -   **取り除くと失敗するテストがあるもの:**
        -   replace ref（`gitEnv` の `GIT_NO_REPLACE_OBJECTS=1` と `--no-replace-objects` を外す）: `TestReviewRecordsCrossCheck/replace_ref_making_a_merge_look_confirmable`（`internal/devscripts`）、`TestHighReviewIgnoresReplaceRefAndGraft/ignores_refs/replace`。
        -   生のバイト（`readCommitObject` で CR を取り除く）: `TestReviewRecordsRawBytes/seen_line_ending_in_CR_does_not_count`、`TestHighReviewRawBytesCRInvalidUTF8AndLongLine/CR_on_record_line_does_not_match`。
        -   committer の後の `parent` の行（どの位置の `parent` も親として読む）: `TestReviewRecordsCrossCheck/parent_line_after_the_committer_making_a_commit_look_confirmable`。
        -   `origin/main` を読み直さない（`verifyCommit` が 40 桁の ID の代わりに `refs/remotes/origin/main` を読む）: `TestReviewRecordsOriginMainFixedWhenRefMoves`、`TestHighReviewOriginMainFixedWhenRefMoves`。
        -   部分クローンで遅延取得しない（`GIT_NO_LAZY_FETCH=1` と `GIT_ALLOW_PROTOCOL=` を外す）: `TestReviewRecordsPartialCloneNoFetch`、`TestHighReviewPartialCloneNoLazyFetch`。どちらか 1 つだけを外すと、もう一方が取得を止めるので通る。
        -   `resolve12` の枝の名前でもある短い名前（ref の一覧の確かめを外す）: `TestReviewRecordsCoverage/abbreviation_that_is_also_a_branch_name`。
        -   `resolveShortCommit` と `isAncestor` の終了コードの区別: `TestHighReviewGitExit128IsContractFailure`、`TestReviewRecordsGitExit128IsContractFailure`（設計書のとおり）。
        -   環境と git の設定: `TestDecideLauncherEnvAndCacheIsolation`、`TestReviewRecordsCoverage` の設定のシナリオ（`checkConfigScenarios`、`internal/devscripts/review_records_test.go:1710`）。
    -   **取り除いても失敗しないもの（ステップ 3-2 で足す）:**
        -   `readCommitObject` の読めないとき、`resolveShortCommit` と `resolve12` のあいまいな短い名前、`resolve12` のほかの種類のオブジェクト、`catFileBlob` の blob でないもの、取り消された context（設計書の「なし（足す）」）。取り消された context を `decide` の読み取りに通すテストは、`internal/decide/fixpr_route_test.go:354` のほかにない。
        -   **`objectType` の HEAD と LAST_REVIEWED:** 種類の確かめ（`review_records.go:1081`・`:748`）を外しても、`TestReviewRecordsCoverage/HEAD_names_no_commit` と `LAST_REVIEWED_names_no_commit` は通る。どちらも存在しない ID で、後の `merge-base` と `merge-base --is-ancestor` が同じく失敗にするためである。木か blob を指す HEAD も同じく後で止まる。そこで、種類の確かめだけが止める入力（コミットを指す注釈付きタグの ID）のケースを、木と blob のケースとあわせて足す。
    -   **取り除いても失敗しないが、足さないもの:**
        -   **graft:** `GIT_GRAFT_FILE=/dev/null` と replace ref の 2 つの守りを外しても、`TestReviewRecordsCrossCheck/grafts_file_making_a_merge_look_confirmable` と `TestHighReviewIgnoresReplaceRefAndGraft/ignores_info/grafts` は通る。`cat-file` は graft を当てずに生のオブジェクトを出し、`readCommitObject` は親をその中身から読むためである。この守りは読み方そのものにあり、batch も生のオブジェクトを返すので変わらない。
        -   **`verifyCommit` の `^{commit}`（`review-records`・`adr-candidates`）:** 外しても、`TestReviewRecordsCoverage/origin_main_names_a_tree` と `TestADRCorrectionCandidates/origin_main_names_a_tree`・`..._a_blob` は通る。後の `merge-base`・`ls-tree` などが同じく失敗にするためである。`^{commit}` は、タグを剥がしてコミットの ID にそろえる働きもする。batch でも問いの形（`<spec>^{commit}`）は変えないので、この働きは変わらない。
-   **`CLAUDE.md` の例外の文:** 判定のツールの例外（`CLAUDE.md:912`）は、読む git の出力を「`rev-list`、`diff-tree`、`ls-files`、`ls-tree`、`cat-file`、and the like」と書く。ステップ 3-7 は、この文に `cat-file --batch` の答えの形を足す。

#### ステップ 3-2 で足した守りのテスト（コミット `d35d21e4`）

テストだけのコミットである。足したテストのそれぞれについて、守りを作業ツリーで一時的に取り除くと失敗することを確かめ、結果をコミットのメッセージに書いた。

-   **`internal/decide/object_read_guard_test.go`（新しいファイル）:**
    -   **`TestObjectReadUnreadableCommit`:** オブジェクトを消したコミットを、commit-graph によって `rev-list` と `merge-base` は通り過ぎる。そのコミットの読み取りが、`cli-attempts`（`FAIL`、`errGit`）と `high-review`（`RUN`、`errGit`）を失敗にする。
    -   **`TestObjectReadAmbiguousPrefix`:** 2 つのオブジェクトが先頭の 12 桁を共有する ID を、記録の行に置く。オブジェクトは、誕生日探索で一度だけ見つけた、決まった中身の根のコミットと blob である。テストは、共有する接頭辞を確かめてから使い、ケースごとに 2 つめのオブジェクトのない対照を置く。`high-review` の実装の記録は無視され（`RUN`、エラーなし）、`cross-check-fixes` の行は失敗にする（2 つのコミットのそれぞれを根にした 2 ケース）。コミットと blob が共有する接頭辞は、コミットを指す（`LIST 2`）。
    -   **`TestObjectReadBlobOfTree`:** 木のパスの `catFileBlob` が `errGit` になる。呼び出し元はどれも先に通常のファイルであることを確かめるので、読み取りを単独で確かめる。
    -   **`TestObjectReadStoppedRun`:** PATH の先頭の偽の git が n 回めの呼び出しで止まり、テストが実行を取り消す。`high-review`（`SKIP` の経路）と `cli-attempts`（`SOME` の経路）のすべての n で、実行が失敗する。
-   **`internal/devscripts/review_records_test.go` の `coverage` のケース:** HEAD が木・blob・コミットを指す注釈付きタグのとき、LAST_REVIEWED がコミットを指す注釈付きタグのとき。タグのケースは、種類の確かめだけが止める。

#### ステップ 3-3・3-4 のミューテーションテスト

結果は、それぞれのコミット（`76bf95a3`・`bc1afb08`）のメッセージにある。どちらも、取り除いたすべての守りでテストが失敗した。テストで確かめられないものは、`Stream` の `Read` と `Write` の先頭の context の確かめだけである。これは、context が終わってから `watch` がパイプを閉じるまでの間だけに働き、その後は閉じたパイプと後の確かめが同じ結果を返す。この間をテストで保てないため、取り除いても通る。この理由は、ステップ 3-3 のコミットのメッセージに書いた。

#### ステップ 3-5 の比べ

-   **比べのコミット:** `7a425617`（作り直した後のステップ 3-4 `bc1afb08` の上に置き直した）。まとめた読み取りの 5 つの関数が、置き換えたコマンドも走らせる。context が生きている間に 2 つの答えが違えば、panic で実行を止める。
-   **壊した版:** 作業ツリーで `catFileBlob` の答えの末に 1 バイトを足して、`go test -tags test -count=1 ./internal/decide ./internal/devscripts` を走らせた。両方のパッケージが `panic: batch comparison: catFileBlob <commit>:.claude/commands/_context.md: …` で失敗した（`FAIL`）。変更は戻し、コミットしていない。
-   **全体の実行:** 比べのコミットで、`go test -tags test -race -count=1 ./internal/decide ./internal/devscripts` を 1 回走らせた。両方とも通った（`ok internal/decide 42.777s`、`ok internal/devscripts 72.349s`）。比べの panic は起きなかった。
-   **比べなかったもの（下の「やり直し」で補った）:** 比べたのは、答えがあったかどうかと答えの値である。失敗の種類（`errGit` か、見つからないか）は比べていない。`resolveShortCommit` は、まとめた読み取りが `errGit` を返したときに比べを飛ばす。そこで、短い名前の失敗の種類を作業ツリーの外の一時のリポジトリで確かめた。4 桁が同じ blob を 2 つ作ると、今のコマンド（`rev-parse --verify --quiet <名前>^{commit}`）は、あいまいな名前にも無い名前にも終了コード 1 を返した（見つからない）。batch は、あいまいな名前に `<名前>^{commit} missing` を返した（見つからない）。どちらも見つからないとして読まれ、種類は同じである。今のコマンドが 128 で終わるのはリポジトリを読めないときで、そのとき batch も起動できないか答えないので、どちらも `errGit` になる。
-   **戻したコミット:** `261edea5`。木の ID は `07f5ad6e5ecf0045b88195f2ea5c39d617563e4c` で、ステップ 3-4 のコミット `bc1afb08` の木の ID と同じである。

#### ステップ 3-5 の比べのやり直し（`c8a92530`、設計書 3.4.5）

-   **やり直した理由:** 上の比べは、設計書 3.4.5 が求める「値と失敗の種類」のうち失敗の種類を比べず、`resolveShortCommit` ではまとめた読み取りが `errGit` を返したときに比べを飛ばしていた。この飛ばし方では、今のコマンドが答えを返すか「見つからない」とし、まとめた読み取りが `errGit` を返す違いを見逃す。また、その後の `8d36814b` が `verifyCommit` と `catFileBlob` の今のコマンドの経路を外したので、最後のコードで比べ直した。
-   **比べた場所:** `/fixpr` のラウンドの中で行ったため、比べのコミットは置いていない。作業ツリーの外のクローン（HEAD は `c8a92530`）の作業ツリーに下の変更を入れ、コミットせずに走らせた。変更は、上の比べのコミット（`7a425617`）と同じく 5 つの読み取りを `...Batched` に改名し、元の名前の関数が今のコマンドも走らせて比べる。比べの後、クローンの変更は捨てた。`c8a92530` のツールのコードは、この比べのために変えていない。
-   **人の判断（2026-12-10）:** 比べのコミットを置かないこの方法を受け入れる（1.3.3 の決定 4）。
-   **比べたもの:** 5 つの読み取りのすべてで、答えの種類（見つかった、見つからない、`errGit`）を比べ、どちらも見つかったときは値も比べる。違えば panic で実行を止める。今のコマンドの側の種類は、まとめる前の読み方のとおりに決める。`resolveShortCommit` は終了コード 1（context が生きているとき）か 40 桁でない出力を「見つからない」、ほかの失敗を `errGit` とし、ほかの 4 つはどの失敗も `errGit` とする。`resolveShortCommit` の `errGit` の経路も、比べを飛ばさない。
-   **飛ばしたもの（宣言した例外だけ）:**
    -   **batch に送れない問い（`canBatch` が拒むもの）:** 設計書 3.2.1 の「batch に送らない問い」と要件書 AC-19 の例外で、まとめた後は `errGit` になると決めたものである。
    -   **context が終わった後の読み取り:** どちらの側も実行の取り消しで失敗し、今のコマンドが走るかどうかが時機による。上の比べと同じ扱いである。
-   **全体の実行:** `go test -tags test -race -count=1 ./internal/decide ./internal/devscripts` を 1 回走らせた。両方とも通った（`ok internal/decide 40.615s`、`ok internal/devscripts 71.495s`）。比べの panic は起きなかった。比べた回数（同じプロセスの中で呼ばれた読み取りが書いた記録を数えた）は次のとおりである。

| 読み取り | 見つかった（値も比べた） | 見つからない | `errGit` | 飛ばした（context の終わり） | 飛ばした（batch に送れない問い） |
|---|---:|---:|---:|---:|---:|
| `verifyCommit` | 836 | - | 19 | 12 | 2 |
| `resolveShortCommit` | 77 | 7 | 1 | 6 | 0 |
| `catFileBlob` | 988 | - | 6 | 6 | 2 |
| `commitObject` | 1653 | - | 5 | 9 | 1 |
| `objectType` | 1283 | - | 7 | 3 | 1 |

-   **壊して確かめた結果（どちらも変更は戻した）:**
    -   **失敗の種類だけを壊す:** まとめた読み取りの `resolveShortCommit` が、見つからないときに `errGit` を返すようにした。`go test -tags test -count=1 ./internal/decide ./internal/devscripts` で、`internal/decide` が `panic: batch comparison: resolveShortCommit "<ID>^{commit}": batch errGit "", command notfound ""` で失敗した（`FAIL`）。上の比べは、この違いを飛ばしていた。
    -   **値を壊す:** まとめた読み取りの `catFileBlob` の答えの末に 1 バイトを足した。同じコマンドで、両方のパッケージが `panic: batch comparison: catFileBlob "<ID>:.claude/commands/_context.md": batch found ...` で失敗した（`FAIL`）。
-   **後段の手動の確かめとの関係:** 上の「比べなかったもの」の、一時のリポジトリでのあいまいな短い名前の確かめは、テストの入力にないあいまいな名前の種類を補うもので、この比べとは別の確かめである。
-   **比べに入れた変更（クローンの作業ツリーの `git diff`。`batch_compare.go` は新しいファイル）:**

```diff
diff --git a/internal/decide/batch_compare.go b/internal/decide/batch_compare.go
new file mode 100644
index 00000000..35648b8b
--- /dev/null
+++ b/internal/decide/batch_compare.go
@@ -0,0 +1,154 @@
+package decide
+
+// Temporary comparison of plan step 3-5 (architecture 3.4.5), rerun on the
+// final code of PR-3: each batched read also runs the command it replaced
+// and stops the run when the two answers differ in their kind (found, not
+// found, errGit) or, when both found, in their value. The declared
+// exceptions are skipped: a query the batch does not take (canBatch) and a
+// context that has ended.
+
+import (
+	"bytes"
+	"context"
+	"errors"
+	"fmt"
+	"os"
+	"strings"
+
+	"github.com/isseis/yt2column/internal/cmdrunner"
+)
+
+const (
+	kindFound    = "found"
+	kindNotFound = "notfound"
+	kindErrGit   = "errGit"
+	kindOther    = "other"
+)
+
+func compareLog(line string) {
+	p := os.Getenv("BATCH_COMPARE_LOG")
+	if p == "" {
+		return
+	}
+	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
+	if err != nil {
+		panic(err)
+	}
+	defer f.Close()
+	if _, err := f.WriteString(line + "\n"); err != nil {
+		panic(err)
+	}
+}
+
+func newKind(err error) string {
+	switch {
+	case err == nil:
+		return kindFound
+	case errors.Is(err, errGit):
+		return kindErrGit
+	default:
+		return kindOther
+	}
+}
+
+// compareBatch panics when the two answers differ; it skips the declared
+// exceptions.
+func compareBatch(ctxs []context.Context, what, query string, newK, oldK string, newVal, oldVal []byte) {
+	for _, c := range ctxs {
+		if c.Err() != nil {
+			compareLog(what + " skip-context")
+			return
+		}
+	}
+	if !canBatch(query) {
+		compareLog(what + " skip-query")
+		return
+	}
+	if newK != oldK || (newK == kindFound && !bytes.Equal(newVal, oldVal)) {
+		panic(fmt.Sprintf("batch comparison: %s %q: batch %s %q, command %s %q", what, query, newK, newVal, oldK, oldVal))
+	}
+	compareLog(what + " " + newK)
+}
+
+func (g gitClient) batchContext() context.Context {
+	if g.batch == nil {
+		return context.Background()
+	}
+	return g.batch.ctx
+}
+
+func (g gitClient) verifyCommit(ctx context.Context, spec string) (string, error) {
+	id, err := g.verifyCommitBatched(ctx, spec)
+	out, oldErr := g.run(ctx, "rev-parse", "--verify", "--quiet", spec+"^{commit}")
+	old := strings.TrimSuffix(string(out), "\n")
+	oldK := kindFound
+	if oldErr != nil || !isHex40(old) {
+		oldK = kindErrGit
+	}
+	compareBatch([]context.Context{ctx, g.batchContext()}, "verifyCommit", spec+"^{commit}", newKind(err), oldK, []byte(id), []byte(old))
+	return id, err
+}
+
+func (g gitClient) catFileBlob(ctx context.Context, rev, path string) ([]byte, error) {
+	b, err := g.catFileBlobBatched(ctx, rev, path)
+	old, oldErr := g.run(ctx, "cat-file", objectBlob, rev+":"+path)
+	oldK := kindFound
+	if oldErr != nil {
+		oldK = kindErrGit
+	}
+	compareBatch([]context.Context{ctx, g.batchContext()}, "catFileBlob", rev+":"+path, newKind(err), oldK, b, old)
+	return b, err
+}
+
+func (g gitClient) commitObject(id string) ([]byte, error) {
+	ctx := g.batchContext()
+	b, err := g.commitObjectBatched(id)
+	old, oldErr := g.run(ctx, "cat-file", objectCommit, id)
+	oldK := kindFound
+	if oldErr != nil {
+		oldK = kindErrGit
+	}
+	compareBatch([]context.Context{ctx}, "commitObject", id, newKind(err), oldK, b, old)
+	return b, err
+}
+
+func (s *rrState) objectType(name string) (string, error) {
+	ctx := s.g.batchContext()
+	t, err := s.objectTypeBatched(name)
+	out, oldErr := s.g.run(ctx, "cat-file", "-t", name)
+	oldK := kindFound
+	if oldErr != nil {
+		oldK = kindErrGit
+	}
+	compareBatch([]context.Context{ctx}, "objectType", name, newKind(err), oldK, []byte(t), bytes.TrimSuffix(out, []byte("\n")))
+	return t, err
+}
+
+func resolveShortCommit(g gitClient, prefix string) (string, bool, error) {
+	ctx := g.batchContext()
+	id, ok, err := resolveShortCommitBatched(g, prefix)
+	newK := newKind(err)
+	if err == nil && !ok {
+		newK = kindNotFound
+	}
+	// The command and the reading of resolveShortCommit before the batch.
+	out, oldErr := g.run(ctx, "rev-parse", "--verify", "--quiet", prefix+"^{commit}")
+	old := strings.TrimSuffix(string(out), "\n")
+	oldK := kindFound
+	switch {
+	case oldErr != nil:
+		oldK = kindErrGit
+		if ctx.Err() == nil {
+			if exitErr, isExit := errors.AsType[*cmdrunner.ExitError](oldErr); isExit && exitErr.Code == 1 {
+				oldK = kindNotFound
+			}
+		}
+	case !isHex40(old):
+		oldK = kindNotFound
+	}
+	if oldK != kindFound {
+		old = ""
+	}
+	compareBatch([]context.Context{ctx}, "resolveShortCommit", prefix+"^{commit}", newK, oldK, []byte(id), []byte(old))
+	return id, ok, err
+}
diff --git a/internal/decide/git.go b/internal/decide/git.go
index 4883a44e..5ff56bc7 100644
--- a/internal/decide/git.go
+++ b/internal/decide/git.go
@@ -139,7 +139,7 @@ func (g gitClient) topLevel(ctx context.Context) (string, error) {
 // verifyCommit returns the commit spec names, peeling a tag; a spec that
 // names no commit, or more than one object, fails, and so does a spec the
 // batch does not take (canBatch).
-func (g gitClient) verifyCommit(_ context.Context, spec string) (string, error) {
+func (g gitClient) verifyCommitBatched(_ context.Context, spec string) (string, error) {
 	r, err := g.batchRead(spec + "^{commit}")
 	if err != nil {
 		return "", fmt.Errorf("%w: %s: %w", errGit, spec, err)
@@ -193,7 +193,7 @@ func (g gitClient) checkRegularFile(ctx context.Context, rev, path string) (exis
 // catFileBlob returns the content of the blob at path in rev; a path that
 // names no blob fails, and so does a path the batch does not take
 // (canBatch).
-func (g gitClient) catFileBlob(_ context.Context, rev, path string) ([]byte, error) {
+func (g gitClient) catFileBlobBatched(_ context.Context, rev, path string) ([]byte, error) {
 	r, err := g.batchRead(rev + ":" + path)
 	if err != nil {
 		return nil, fmt.Errorf("%w: %s:%s: %w", errGit, rev, path, err)
@@ -256,7 +256,7 @@ func (g gitClient) readCommitObject(_ context.Context, id string) (parents []str
 // commitObject returns the raw commit object id names; an object of
 // another type fails. Every caller passes a commit ID, a query the batch
 // always takes.
-func (g gitClient) commitObject(id string) ([]byte, error) {
+func (g gitClient) commitObjectBatched(id string) ([]byte, error) {
 	r, err := g.batchRead(id)
 	if err != nil {
 		return nil, fmt.Errorf("%w: commit %s: %w", errGit, id, err)
diff --git a/internal/decide/high_review.go b/internal/decide/high_review.go
index f9681cdd..5ea63d71 100644
--- a/internal/decide/high_review.go
+++ b/internal/decide/high_review.go
@@ -434,7 +434,7 @@ func checkAllHighCoverage(ctx context.Context, g gitClient, commits []string, pl
 // broken batch, exit 128, or context cancellation) fails closed as errGit.
 // Every caller passes a 12-hex ID a record line holds, a query the batch
 // always takes.
-func resolveShortCommit(g gitClient, prefix string) (string, bool, error) {
+func resolveShortCommitBatched(g gitClient, prefix string) (string, bool, error) {
 	r, err := g.batchRead(prefix + "^{commit}")
 	if err != nil {
 		return "", false, fmt.Errorf("%w: %s: %w", errGit, prefix, err)
diff --git a/internal/decide/review_records.go b/internal/decide/review_records.go
index 21f4e554..7b4983d3 100644
--- a/internal/decide/review_records.go
+++ b/internal/decide/review_records.go
@@ -1160,7 +1160,7 @@ func (s *rrState) inBranch(id string) bool {
 // no object, or more than one, fails. Every caller passes a 40-hex ID (an
 // argument checked as one, or rev-parse's output), a query the batch
 // always takes.
-func (s *rrState) objectType(name string) (string, error) {
+func (s *rrState) objectTypeBatched(name string) (string, error) {
 	r, err := s.g.batchRead(name)
 	if err != nil {
 		return "", fmt.Errorf("%w: %s: %w", errGit, name, err)
```

#### ステップ 3-8 の洗い直し（`origin/main` `50e4e46e`）

-   **取り込み:** PR を作る前に、`origin/main` を 2 回取り込んだ（`07413f3f` をマージした `bf427107`、`50e4e46e` をマージした `65a3dfd1`）。ローカルの CLI のレビューの前に、もう 1 回取り込んだ（`8a503ebd` をマージした `3e3cfdd3`）。この取り込みも、`internal/decide`・`internal/cmdrunner`・起動スクリプト・`internal/devscripts/decide_launcher_test.go` を変えず、`CLAUDE.md` の判定のツールの例外の文も変えなかった。
-   **`internal/decide` と起動スクリプト:** `7f35a273..50e4e46e` で、`internal/decide`・`internal/cmdrunner`・`.claude/commands/_lib/decide-launcher.sh`・`internal/devscripts/decide_launcher_test.go` を変えたコミットはない。ステップ 3-1 の洗い直しの結果（閉じる時の関数、`readCommitObject` の呼び出し元、守りのテスト）は変わらない。
-   **`CLAUDE.md` の例外の文:** `50e4e46e` までに `main` は `CLAUDE.md` を変えたが、判定のツールの例外の文は変えていない。取り込みは衝突せず、ステップ 3-7 の文はそのまま残る。

#### 歴史の作り直し（ステップ 3-4 のカバレッジ）

ステップ 3-8 の `toolcover.go` が、最初のステップ 3-4 のコミット（`e048ae14`）で `FAIL` した（8 件。出力は下）。人と諮り、push の前の歴史を作り直した。

-   **テストだけのコミットを 3-4 の前に足す（`b603ad36`）:** `internal/decide/object_read_guard_test.go` に次を足した。足したテストのそれぞれで、守りを取り除くと失敗することを確かめ、コミットのメッセージに書いた。
    -   **`TestObjectReadNameWithLF`:** `high-review` の BASE に LF を含む名前（`<mb>^{/init\n}`）を渡しても、ID で渡したときと同じ出力になる。BASE は、40 桁を求めずに名前として読む唯一の値である。
    -   **`TestObjectReadOutsideRepository`:** リポジトリの外で、LF を含むパスの `catFileBlob` と `objectType` が `errGit` になる。
    -   **`TestObjectReadStoppedRun` の偽の git:** `cat-file --batch` に送る問いの行も数え、選んだ行で止まる。ステップ 3-4 の後も、オブジェクトの読み取りを 1 つずつ止められる。
-   **ステップ 3-4 から届かない経路を外す（`bc1afb08`）:** `readCommitObject`・`objectType`・`resolveShortCommit` は、どの呼び出し元からも 40 桁の ID か記録の行の 12 桁の ID だけを受け、問いが batch に送れない形にならない。そこで、この 3 つから今のコマンドで読む経路を外した。設計書 3.2.1 の「batch に送らない問い」に、編集上の修正としてこのことを足した（コミットのメッセージの `Editorial correction:` の行）。
-   **作り直した後のコミット:** ステップ 3-4 は `bc1afb08`、ステップ 3-5 の比べは `7a425617`、それを戻すコミットは `261edea5`、ステップ 3-6 は `54fda89b`。ステップ 3-3（`76bf95a3`）とステップ 3-2（`d35d21e4`）は変えていない。

#### ツールのコミットのカバレッジの比べ（`_checks/toolcover.go`、AC-17）

-   **ステップ 3-3（`d35d21e4` → `76bf95a3`）:** モジュール全体（`./...`）で比べた。`internal/cmdrunner` を使うほかのツールの関数も、変えていない関数として比べる。

```text
base: d35d21e46415ad2065dffccf4f1c3c7f6d6ce5cc
after: 76bf95a382659bf5c3e4318440a9929d97ca2baf
pkgs: ./...
functions: changed=0 new=13 unchanged=3276 deleted=0
toolcover: PASS
```

-   **ステップ 3-4（作り直す前、`76bf95a3` → `e048ae14`）:** `FAIL`。上の作り直しの理由である。

```text
base: 76bf95a382659bf5c3e4318440a9929d97ca2baf
after: e048ae1400b3fb69e88e5b459f6dbeffbfcd13dd
pkgs: ./internal/decide ./internal/devscripts
functions: changed=20 new=15 unchanged=543 deleted=0
toolcover: DIFF: changed function uncovered statements increased: internal/decide::(*rrState).objectType (base=0 -> after=2)
toolcover: DIFF: unchanged function coverage dropped: internal/decide::checkDoneRecord (base=25/25 -> after=23/25)
toolcover: DIFF: changed function uncovered statements increased: internal/decide::gitClient.catFileBlob (base=0 -> after=2)
toolcover: DIFF: changed function uncovered statements increased: internal/decide::gitClient.verifyCommit (base=1 -> after=4)
toolcover: DIFF: changed function uncovered statements increased: internal/decide::initHighReviewGit (base=0 -> after=2)
toolcover: DIFF: unchanged function coverage dropped: internal/decide::isExcludableCommit (base=5/6 -> after=4/6)
toolcover: DIFF: unchanged function coverage dropped: internal/decide::readPlanClass (base=22/28 -> after=21/28)
toolcover: DIFF: changed function uncovered statements increased: internal/decide::resolveShortCommit (base=1 -> after=5)
toolcover: FAIL: 8 coverage regression(s)
exit status 1
```

-   **ステップ 3-4（作り直した後、`b603ad36` → `bc1afb08`）:**

```text
base: b603ad36d62bdb58ceeadc722e290fe3e357305b
after: bc1afb086614629a0965705f7cfd81204795e0cd
pkgs: ./internal/decide ./internal/devscripts
functions: changed=24 new=15 unchanged=539 deleted=0
toolcover: PASS
```

-   **ステップ 3-6（作り直す前、`8d5acf27` → `e0f19689`）:** `FAIL`。下がったのは、このコミットが変えていない `internal/cmdrunner` の `signalGroupWith` である。止める信号が届く時の差で通る文が変わる関数で、時間に依る下がりと読んだ。作り直した後のコミットが通ったことは、やり直しとして通ったとは数えない（設計 3.4.3）。人に諮り、時間に依る下がりとして受け入れると判断した（2026-12-09）。

```text
base: 8d5acf27654156195bc0bf49aee916b3ab6e00a1
after: e0f1968963e04539bdf66815a5e6a8e41a7f4828
pkgs: ./internal/decide ./internal/devscripts
functions: changed=7 new=2 unchanged=571 deleted=0
toolcover: DIFF: unchanged function coverage dropped: internal/cmdrunner::signalGroupWith (base=3/3 -> after=2/3)
toolcover: FAIL: 1 coverage regression(s)
exit status 1
```

-   **ステップ 3-6（作り直した後、`8d59c73d` → `54fda89b`）:** 同じ中身のコミットで、`signalGroupWith` の下がりは出なかった。

```text
base: 8d59c73d22f63a50076bba33dd8658f1b6b448f2
after: 54fda89bad4624efe8d30a55f3bb23083383798f
pkgs: ./internal/decide ./internal/devscripts
functions: changed=7 new=2 unchanged=571 deleted=0
toolcover: PASS
```

-   **PR を作る前のレビューの修正（`9c031089` → `02ad0025`）:** `internal/cmdrunner` の `watch` を直したコミットである。モジュール全体（`./...`）で比べ、`FAIL` した。下がったのは、このコミットが変えていない `internal/decide` の `(*catFileBatch).exchange` の、batch への書き込みが失敗して戻る文（`object_batch.go:132`）である。この文には、git が先に終わって書き込みが失敗したときだけ届くので、時間に依る。BASE の `9c031089` を `internal/decide` と `internal/devscripts`（`internal/decide` に依るテストのパッケージのすべて）で 3 回走らせると、3 回ともこの文は実行されなかった。人に諮り、時間に依る下がりとして受け入れると判断した（2026-12-09）。

```text
base: 9c031089bef87f6d4a979613205e11a93c035f7b
after: 02ad0025103543895d1ab2d7769c6573d3e68593
pkgs: ./...
functions: changed=3 new=0 unchanged=3483 deleted=0
toolcover: DIFF: unchanged function coverage dropped: internal/decide::(*catFileBatch).exchange (base=24/24 -> after=23/24)
toolcover: FAIL: 1 coverage regression(s)
exit status 1
```

-   **受け渡しのレビューの修正（`ff0fbac6` → `6e5876a0`）:** `exchange` が答えの宣言する大きさを先に確保せず、届いた分だけ読むようにしたコミットである。ステップ 3-4 と同じパッケージで比べた。

```text
base: ff0fbac6943f58b1f0709627fdbc17952a9966a0
after: 6e5876a0446617a5b81460d94eaf2d7b2da4a607
pkgs: ./internal/decide ./internal/devscripts
functions: changed=1 new=0 unchanged=579 deleted=0
toolcover: PASS
```

-   **PR を作った後のツールのコミット（`a147a784` → `65049360`、`65049360` → `8d36814b`）:** PR-3 の merge gate のレビューで記録がないと分かり、走らせた（1.3.3 の決定 2）。ステップ 3-4 と同じパッケージで比べた。`65049360` で消えた 2 つの関数は、名前を変えた関数である。

```text
base: a147a78466fc4dcdec37ddd324bcad89d0f767ea
after: 65049360367d6500ddcb792538a5b59a9acecd2f
pkgs: ./internal/decide ./internal/devscripts
functions: changed=4 new=2 unchanged=574 deleted=2
deleted: internal/decide::batchObjectType
deleted: internal/decide::batchQuery
toolcover: PASS
```

```text
base: 65049360367d6500ddcb792538a5b59a9acecd2f
after: 8d36814bac6768daa92ec94fa32636bea0f171a2
pkgs: ./internal/decide ./internal/devscripts
functions: changed=2 new=0 unchanged=578 deleted=0
toolcover: PASS
```

#### ツールのコミットのコマンドの並びの比べ（`_checks/cmdtrace.sh`、AC-17）

ステップ 3-3・3-4・3-6 の 3 つのコミットのすべてで `FAIL` した。人と諮り、下の分析をもとに、ツールの振る舞いの違いではないと判断した（2026-12-08）。PR を作る前のレビューの修正のコミット（`02ad0025`）と受け渡しのレビューの修正のコミット（`6e5876a0`）も `FAIL` し、同じ判断を当てた（下の出力）。

-   **コマンドの数:** どのコミットでも、BASE の 2 回と AFTER のコマンドの数が同じである（3-3: 4232、3-4: 4246、3-6: 4267）。
-   **ステップ 3-3 も同じ種類の不一致を出す:** ステップ 3-3 は `cmdrunner.Start` を足すだけで、呼び出し元がない。それでも 26 件の不一致が出るので、不一致はスクリプトの側から来る。
-   **不一致の種類:**
    -   **有無の不一致（`presence mismatch`）:** 並列のテストが作る一時ディレクトリの番号（`/001` と `/002` など）と `TestRecomputedSameTmpDir` の `TMPDIR=<n>` が実行ごとに変わり、同じまとまりが別の名前になる。BASE の 2 回の間でも起きている。
    -   **決まったまとまりの違い:** 並列のサブテストの順序が、BASE の 2 回でたまたま同じだったまとまりである（`TestReviewRecordsCrossCheck`・`TestRelayInputsNearbyCapAndDeleted`・`TestWorktreeStateFetchesNothing` など）。
    -   **`<ROOT>/internal/decide`:** HEAD の違う clone の状態のハッシュを含む `git version` の行である。
    -   **`TestDecideLauncherRealDecide`:** `decide` のソースをテストのリポジトリにコピーするフィクスチャで、ソースを変えたので木が変わる。
    -   **`yt2column-snapshots`:** 共有のスナップショットをどのテストが先に作るかの競合で、BASE の 2 回の間でも重複を数えた集まりが違う。
-   **記録を残した比べ:** 作り直す前のコミットで、記録を残すように変えた `cmdtrace.sh` の写しを走らせた。一時ディレクトリの番号、`TMPDIR=<n>`、40 桁と 12 桁の ID を置き換えて比べると、残った違いは `<ROOT>/internal/decide` の `git version`、`TestDecideLauncherRealDecide`、`yt2column-snapshots` の 3 種類だけで、書き込みとネットワークのコマンドに違いはなかった。作り直した後のコミットでは、この写しは走らせていない。作り直しは、どの入力も届かない今のコマンドの経路を除いただけである。人に諮り、上の判断が作り直した後のコミット（`bc1afb08`・`54fda89b`）にも及ぶと判断した（2026-12-09）。それらのコミットで書き込みとネットワークのコマンドが変わらないことは、下の差分の読み取りで確かめた。
-   **ステップ 3-3（`d35d21e4` → `76bf95a3`、`internal/cmdrunner`・`internal/decide`・`internal/devscripts`）の出力:**

```text
base: d35d21e46415ad2065dffccf4f1c3c7f6d6ce5cc
after: 76bf95a382659bf5c3e4318440a9929d97ca2baf
packages: github.com/isseis/yt2column/internal/cmdrunner github.com/isseis/yt2column/internal/decide github.com/isseis/yt2column/internal/devscripts
commands: base1=4232 base2=4232 after=4232 groups=503 nondeterministic=10
nondeterministic-group: <TMP>/TestDecideLauncherOfflineAndStdlibOnlypartial_clone_fails_offli<N>/001/repo
nondeterministic-group: <TMP>/TestDecideLauncherTreeIsolationrejects_unsafe_or_incomplete_ext<N>/001/repo
nondeterministic-group: <TMP>/TestObjectReadAmbiguousPrefixreview-records_START_names_two_com<N>/001/repo
nondeterministic-group: <TMP>/TestRelayInputsNearbyCapAndDeletednearby_<N>/001/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlappref<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/001/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/004/snapshot/repo
nondeterministic-group: <TMP>/TestWorktreeStateFetchesNothing<N>/001/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo
cmdtrace: DIFF: deterministic group <ROOT>/internal/decide differs between BASE (1 cmds) and AFTER (1 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestDecideLauncherRealDecide<N>/001/repo differs between BASE (11 cmds) and AFTER (11 cmds)
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/001/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/002/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/007 presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/007/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/008 presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/008/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/004 presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/004/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/005 presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/005/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004 presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005 presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.2606957263/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.316172398/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.4085641570/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=2224649/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=2558145055/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=959154772/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: deterministic group <TMP>/TestReviewRecordsCrossCheckfail-closed_context_validationzero_<N>/002/snapshot/repo differs between BASE (4 cmds) and AFTER (4 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlaplite<N>/002/snapshot/repo differs between BASE (8 cmds) and AFTER (8 cmds)
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo multiset differs between base1 and base2
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo multiset differs between base1 and base2
cmdtrace: FAIL: 26 trace mismatch(es)
```

-   **ステップ 3-4（`b603ad36` → `bc1afb08`）の出力:**

```text
base: b603ad36d62bdb58ceeadc722e290fe3e357305b
after: bc1afb086614629a0965705f7cfd81204795e0cd
packages: github.com/isseis/yt2column/internal/decide github.com/isseis/yt2column/internal/devscripts
commands: base1=4246 base2=4246 after=4246 groups=505 nondeterministic=10
nondeterministic-group: <TMP>/TestDecideLauncherOfflineAndStdlibOnlypartial_clone_fails_offli<N>/001/repo
nondeterministic-group: <TMP>/TestDecideLauncherTreeIsolationrejects_unsafe_or_incomplete_ext<N>/001/repo
nondeterministic-group: <TMP>/TestObjectReadAmbiguousPrefixreview-records_START_names_two_com<N>/001/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlaplite<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlappref<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/001/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/004/snapshot/repo
nondeterministic-group: <TMP>/TestWorktreeStateFetchesNothing<N>/001/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo
cmdtrace: DIFF: deterministic group <ROOT>/internal/decide differs between BASE (1 cmds) and AFTER (1 cmds)
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/001/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/002/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/005/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/006/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/009/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/010/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/013/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/014/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/017/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestCrossCheckKindTable<N>/018/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: deterministic group <TMP>/TestDecideLauncherRealDecide<N>/001/repo differs between BASE (11 cmds) and AFTER (11 cmds)
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004 presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005 presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.1308371568/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.1601804608/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.2016694573/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=1564261603/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=2904699134/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=3226516351/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: deterministic group <TMP>/TestRelayInputsNearbyCapAndDeletednearby_<N>/001/repo differs between BASE (18 cmds) and AFTER (18 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestReviewRecordsCrossCheckfail-closed_context_validationzero_<N>/002/snapshot/repo differs between BASE (4 cmds) and AFTER (4 cmds)
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo multiset differs between base1 and base2
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo multiset differs between base1 and base2
cmdtrace: FAIL: 26 trace mismatch(es)
```

-   **ステップ 3-6（`8d59c73d` → `54fda89b`）の出力:**

```text
base: 8d59c73d22f63a50076bba33dd8658f1b6b448f2
after: 54fda89bad4624efe8d30a55f3bb23083383798f
packages: github.com/isseis/yt2column/internal/decide github.com/isseis/yt2column/internal/devscripts
commands: base1=4267 base2=4267 after=4267 groups=503 nondeterministic=10
nondeterministic-group: <TMP>/TestDecideLauncherOfflineAndStdlibOnlypartial_clone_fails_offli<N>/001/repo
nondeterministic-group: <TMP>/TestDecideLauncherTreeIsolationrejects_unsafe_or_incomplete_ext<N>/001/repo
nondeterministic-group: <TMP>/TestObjectReadAmbiguousPrefixreview-records_START_names_two_com<N>/001/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckfail-closed_context_validationzero_<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlaplite<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlappref<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/001/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/004/snapshot/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo
cmdtrace: DIFF: deterministic group <ROOT>/internal/decide differs between BASE (1 cmds) and AFTER (1 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestDecideLauncherRealDecide<N>/001/repo differs between BASE (11 cmds) and AFTER (11 cmds)
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004 presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005 presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.1177783630/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.4290389276/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.99097051/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=1171399525/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=1213904791/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=3723157085/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: deterministic group <TMP>/TestRelayInputsNearbyCapAndDeletednearby_<N>/001/repo differs between BASE (18 cmds) and AFTER (18 cmds)
cmdtrace: DIFF: group <TMP>/TestReviewRecordsReviewRangeno_cross-check-light_patterns<N>/001/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestReviewRecordsReviewRangeno_cross-check-light_patterns<N>/002/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: deterministic group <TMP>/TestWorktreeStateFetchesNothing<N>/001/repo differs between BASE (12 cmds) and AFTER (12 cmds)
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo multiset differs between base1 and base2
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo multiset differs between base1 and base2
cmdtrace: FAIL: 18 trace mismatch(es)
```

-   **PR を作る前のレビューの修正（`9c031089` → `02ad0025`）の出力:** `FAIL`。コマンドの数は BASE の 2 回と AFTER で同じ（4307）である。残った不一致は、上の分析と同じ種類（一時ディレクトリの番号による有無の不一致、`<ROOT>/internal/decide` の `git version`、`TestDecideLauncherRealDecide`、並列のサブテストの順序）だけである。人に諮り、上の判断がこのコミットにも及ぶと判断した（2026-12-09）。

```text
base: 9c031089bef87f6d4a979613205e11a93c035f7b
after: 02ad0025103543895d1ab2d7769c6573d3e68593
packages: github.com/isseis/yt2column/internal/cmdrunner github.com/isseis/yt2column/internal/decide github.com/isseis/yt2column/internal/devscripts
commands: base1=4307 base2=4307 after=4307 groups=504 nondeterministic=9
nondeterministic-group: <TMP>/TestDecideLauncherOfflineAndStdlibOnlypartial_clone_fails_offli<N>/001/repo
nondeterministic-group: <TMP>/TestDecideLauncherTreeIsolationrejects_unsafe_or_incomplete_ext<N>/001/repo
nondeterministic-group: <TMP>/TestObjectReadAmbiguousPrefixreview-records_START_names_two_com<N>/001/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlaplite<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/001/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/004/snapshot/repo
nondeterministic-group: <TMP>/TestWorktreeStateFetchesNothing<N>/001/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo
cmdtrace: DIFF: deterministic group <ROOT>/internal/decide differs between BASE (1 cmds) and AFTER (1 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestDecideLauncherRealDecide<N>/001/repo differs between BASE (11 cmds) and AFTER (11 cmds)
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.3311872665/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.401436561/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.4132126161/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=1798136193/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=2930386844/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=3935362567/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: deterministic group <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlappref<N>/002/snapshot/repo differs between BASE (8 cmds) and AFTER (8 cmds)
cmdtrace: FAIL: 9 trace mismatch(es)
```

-   **受け渡しのレビューの修正（`ff0fbac6` → `6e5876a0`）の出力:** `FAIL`。コマンドの数は BASE の 2 回と AFTER で同じ（4307）である。残った不一致は、上の分析と同じ種類（一時ディレクトリの番号による有無の不一致、`<ROOT>/internal/decide` の `git version`、`TestDecideLauncherRealDecide`、並列のサブテストの順序、共有のスナップショット）だけである。人に諮り、上の判断がこのコミットにも及ぶと判断した（2026-12-09）。

```text
base: ff0fbac6943f58b1f0709627fdbc17952a9966a0
after: 6e5876a0446617a5b81460d94eaf2d7b2da4a607
packages: github.com/isseis/yt2column/internal/decide github.com/isseis/yt2column/internal/devscripts
commands: base1=4307 base2=4307 after=4307 groups=518 nondeterministic=10
nondeterministic-group: <TMP>/TestDecideLauncherOfflineAndStdlibOnlypartial_clone_fails_offli<N>/001/repo
nondeterministic-group: <TMP>/TestDecideLauncherTreeIsolationrejects_unsafe_or_incomplete_ext<N>/001/repo
nondeterministic-group: <TMP>/TestObjectReadAmbiguousPrefixreview-records_START_names_two_com<N>/001/repo
nondeterministic-group: <TMP>/TestRelayInputsNearbyCapAndDeletednearby_<N>/001/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlaplite<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/001/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/004/snapshot/repo
nondeterministic-group: <TMP>/TestWorktreeStateFetchesNothing<N>/001/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo
cmdtrace: DIFF: deterministic group <ROOT>/internal/decide differs between BASE (1 cmds) and AFTER (1 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestDecideLauncherRealDecide<N>/001/repo differs between BASE (11 cmds) and AFTER (11 cmds)
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/001/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/002/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/007 presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/007/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/008 presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/008/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/004 presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/004/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/005 presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/005/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004 presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005 presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestGitFixtureRefCacheInvalidationdirect_commit_merge_and_recor<N>/005/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestGitFixtureRefCacheInvalidationdirect_commit_merge_and_recor<N>/006/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestGitFixtureRefCacheInvalidationgeneric_git_invalidates_hrd_t<N>/001/snapshot/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestGitFixtureRefCacheInvalidationgeneric_git_invalidates_hrd_t<N>/002/snapshot/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/001/snapshot/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/002/snapshot/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/005/snapshot/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/006/snapshot/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionvalueslow<N>/001/snapshot/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionvalueslow<N>/002/snapshot/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.2910520349/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.3273881258/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.874528126/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=1667376768/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=650434537/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=746932228/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: deterministic group <TMP>/TestReviewRecordsCrossCheckfail-closed_context_validationzero_<N>/002/snapshot/repo differs between BASE (4 cmds) and AFTER (4 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlappref<N>/002/snapshot/repo differs between BASE (8 cmds) and AFTER (8 cmds)
cmdtrace: DIFF: group <TMP>/TestReviewRecordsReviewRangeno_cross-check-light_patterns<N>/001/snapshot/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestReviewRecordsReviewRangeno_cross-check-light_patterns<N>/002/snapshot/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestSharedSnapshotPreservesWorkTreeDirty<N>/004/snapshot/state/repo presence mismatch: base1=true base2=false after=true
cmdtrace: DIFF: group <TMP>/TestSharedSnapshotPreservesWorkTreeDirty<N>/005/snapshot/state/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo multiset differs between base1 and base2
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo multiset differs between base1 and base2
cmdtrace: FAIL: 40 trace mismatch(es)
```

-   **PR を作った後のツールのコミット（`a147a784` → `65049360`、`65049360` → `8d36814b`）の出力:** PR-3 の merge gate のレビューで記録がないと分かり、走らせた（1.3.3 の決定 2）。どちらも `FAIL` で、コマンドの数は BASE の 2 回と AFTER で同じ（4307）である。残った不一致は、上の分析と同じ種類（一時ディレクトリの番号による有無の不一致、`<ROOT>/internal/decide` の `git version`、`TestDecideLauncherRealDecide`、並列のサブテストの順序、共有のスナップショット）だけである。`8d36814b` の `TestHighReviewDecision` の `plan_structure_fail` の 2 つのまとまり（`001` が 2 → 5、`002` が 5 → 2）は、並列のサブテストの一時ディレクトリの番号が入れ替わったものである。2026-12-08 の判断を当てた（1.3.3 の決定 2）。

````text
base: a147a78466fc4dcdec37ddd324bcad89d0f767ea
after: 65049360367d6500ddcb792538a5b59a9acecd2f
packages: github.com/isseis/yt2column/internal/cmdrunner github.com/isseis/yt2column/internal/decide github.com/isseis/yt2column/internal/devscripts
commands: base1=4307 base2=4307 after=4307 groups=511 nondeterministic=10
nondeterministic-group: <TMP>/TestDecideLauncherOfflineAndStdlibOnlypartial_clone_fails_offli<N>/001/repo
nondeterministic-group: <TMP>/TestDecideLauncherTreeIsolationrejects_unsafe_or_incomplete_ext<N>/001/repo
nondeterministic-group: <TMP>/TestObjectReadAmbiguousPrefixreview-records_START_names_two_com<N>/001/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckfail-closed_context_validationzero_<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlaplite<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlappref<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/004/snapshot/repo
nondeterministic-group: <TMP>/TestWorktreeStateFetchesNothing<N>/001/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo
cmdtrace: DIFF: deterministic group <ROOT>/internal/decide differs between BASE (1 cmds) and AFTER (1 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestDecideLauncherRealDecide<N>/001/repo differs between BASE (11 cmds) and AFTER (11 cmds)
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/001/snapshot/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/002/snapshot/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/007 presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/007/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/008 presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestDevscriptsFastImportMatchesLegacyhrdFixture_work_and_record<N>/008/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/004 presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/004/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/005 presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuilthrd_fixture<N>/005/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004 presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004/repo presence mismatch: base1=true base2=true after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005 presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.1559141539/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.4174546730/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.4203812983/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=1578219922/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=3622714688/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=408374517/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: deterministic group <TMP>/TestRelayInputsNearbyCapAndDeletednearby_<N>/001/repo differs between BASE (18 cmds) and AFTER (18 cmds)
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo multiset differs between BASE and AFTER
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo multiset differs between BASE and AFTER
cmdtrace: FAIL: 25 trace mismatch(es)
````

````text
base: 65049360367d6500ddcb792538a5b59a9acecd2f
after: 8d36814bac6768daa92ec94fa32636bea0f171a2
packages: github.com/isseis/yt2column/internal/cmdrunner github.com/isseis/yt2column/internal/decide github.com/isseis/yt2column/internal/devscripts
commands: base1=4307 base2=4307 after=4307 groups=513 nondeterministic=10
nondeterministic-group: <TMP>/TestDecideLauncherOfflineAndStdlibOnlypartial_clone_fails_offli<N>/001/repo
nondeterministic-group: <TMP>/TestDecideLauncherTreeIsolationrejects_unsafe_or_incomplete_ext<N>/001/repo
nondeterministic-group: <TMP>/TestObjectReadAmbiguousPrefixreview-records_START_names_two_com<N>/001/repo
nondeterministic-group: <TMP>/TestRelayInputsNearbyCapAndDeletednearby_<N>/001/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlappref<N>/002/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/001/snapshot/repo
nondeterministic-group: <TMP>/TestReviewRecordsCrossCheckwork_then_merge_after_a_record_from_<N>/004/snapshot/repo
nondeterministic-group: <TMP>/TestWorktreeStateFetchesNothing<N>/001/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo
nondeterministic-group: <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo
cmdtrace: DIFF: deterministic group <ROOT>/internal/decide differs between BASE (1 cmds) and AFTER (1 cmds)
cmdtrace: DIFF: group <TMP>/TestDecideLauncherExitCodesdecide_exit_1_passes_through_and_abn<N>/002 presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestDecideLauncherExitCodesdecide_exit_1_passes_through_and_abn<N>/002/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestDecideLauncherNoWorktreeOrPathWrite<N>/002 presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestDecideLauncherNoWorktreeOrPathWrite<N>/002/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: deterministic group <TMP>/TestDecideLauncherRealDecide<N>/001/repo differs between BASE (11 cmds) and AFTER (11 cmds)
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004 presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/004/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005 presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestFixtureSnapshotsMatchRebuiltrr_fixture_without_context<N>/005/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionall-high_agent_coveragestandard+high-rev<N>/001/snapshot/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionall-high_agent_coveragestandard+high-rev<N>/002/snapshot/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/001/snapshot/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/002/snapshot/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/005/snapshot/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionreadings_and_failuresbad_arguments_and_g<N>/006/snapshot/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: deterministic group <TMP>/TestHighReviewDecisionreadings_and_failuresplan_structure_fail<N>/001/snapshot/repo differs between BASE (2 cmds) and AFTER (5 cmds)
cmdtrace: DIFF: deterministic group <TMP>/TestHighReviewDecisionreadings_and_failuresplan_structure_fail<N>/002/snapshot/repo differs between BASE (5 cmds) and AFTER (2 cmds)
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionvalueslow<N>/001/snapshot/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionvalueslow<N>/002/snapshot/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionvaluesstandard+high-review<N>/001/snapshot/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestHighReviewDecisionvaluesstandard+high-review<N>/002/snapshot/repo presence mismatch: base1=false base2=true after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.2864623224/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.3125864418/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=.519069628/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=1783748310/001/repo presence mismatch: base1=false base2=true after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=3106405082/001/repo presence mismatch: base1=true base2=false after=false
cmdtrace: DIFF: group <TMP>/TestRecomputedSameTmpDirTMPDIR=3127543103/001/repo presence mismatch: base1=false base2=false after=true
cmdtrace: DIFF: deterministic group <TMP>/TestReviewRecordsCrossCheckheavy_and_light_pattern_overlaplite<N>/002/snapshot/repo differs between BASE (8 cmds) and AFTER (8 cmds)
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/repo multiset differs between base1 and base2
cmdtrace: DIFF: non-deterministic group <TMP>/yt2column-snapshots-<N>/snapshot-<N>/state/repo multiset differs between base1 and base2
cmdtrace: FAIL: 31 trace mismatch(es)
````

#### 書き込みとネットワークの経路の差分を読んだ結果（AC-17）

-   **ステップ 3-3（`76bf95a3`）:** 子プロセスを起こすのは `cmdrunner.Start` の中の `exec.Command` だけで、呼び出し元はこのコミットにない。ファイルの書き込みとネットワークの経路はない。
-   **ステップ 3-4（`bc1afb08`）:** 変わるのは読み取りだけである。`rev-parse --verify` と `cat-file` を、`cat-file --batch` の 1 つのプロセスに替える。書き込みのコマンド、ネットワークのコマンド、ファイルの書き込みを足しも変えもしない。git の環境（`gitEnv`）と設定の上書きは、今の読み取りと同じものを `cat-file --batch` に渡す。
-   **ステップ 3-6（`54fda89b`）:** `resolve12` と `isAncestor` の答えを覚えるだけで、コマンドを足さない。
-   **PR を作る前のレビューの修正（`02ad0025`）:** 子が終わった後も `watch` が文脈を見続け、文脈が先に終わったときに親の側のパイプの端を閉じるだけである。コマンドを足しも変えもせず、ファイルの書き込みとネットワークの経路はない。
-   **受け渡しのレビューの修正（`6e5876a0`）:** `cat-file --batch` の答えの中身を読むバッファの持ち方を変えるだけで、コマンドを足しも変えもせず、ファイルの書き込みとネットワークの経路はない。
-   **PR を作った後のツールのコミット（`65049360`・`8d36814b`）:** `65049360` は、batch の判定の関数の名前を変えるだけである。`8d36814b` は、batch に送らない問いを読む `rev-parse --verify` と `cat-file` の読み取りのコマンドを外すだけで、コマンドを足さない。どちらも、ファイルの書き込みとネットワークの経路はない。

### 7.8. `fixprguard` のツールのコミットの記録（PR-4、AC-17・AC-20・AC-21）

#### ステップ 4-1 の洗い直し（`origin/main` `c51c4676`）とステップ 4-5 の洗い直し（`origin/main` `d764424f`）

-   **`internal/gitstate` を使うパッケージ:** どちらの時点でも、`internal/gitstate` を取り込むのは `cmd/fixprguard`（`docs_test.go` だけ）、`internal/decide`（`worktree_state.go`）、`internal/fixprguard` の 3 つである。`internal/decide` は `ParseConfigList` を `ConfigValuesOnly` で呼び、`ConfigItem.BranchName` だけを読む（`internal/decide/worktree_state.go:733`）。AC-10 と AC-17 で走らせるパッケージに足すものはない。
-   **`c51c4676..d764424f` の変化:** `internal/gitstate`・`internal/decide` は変わっていない。`internal/fixprguard` と `cmd/fixprguard` には、0158（`pr-state` のサブコマンド、PR の head の読み取り）と 0159（`mentions` の並行の読み取り）と 0156（テストの `GCPercent`）が入った。どれも push 先、`CheckState`、`internal/gitstate` を使わない。取り込みは衝突しなかった。
-   **`CLAUDE.md` の例外の文:** `internal/gitstate` の例外（`CLAUDE.md:682`）は、`ParseConfigList` と `ConfigItem.BranchName` が名前を読むことを書き、値を読むことを書いていなかった。ステップ 4-3 は、この文に `LastValue` を足した。`d764424f` までに `main` が変えた `CLAUDE.md` の行は、テストのコマンドの説明だけで、この文に触れない。
-   **設計書 3.5.3 の表の守りのテスト:** 「求めた先に `ls-remote` と `push` を向ける」以下の行のテスト（`TestBaselineDetectsChange` の remote_moved、`TestPushRechecks`、`TestPushExplicitRefspec`、`TestPushFailure`、`TestConfigListUnreadable`、`TestConfigListFailure`、`TestConfigListFailureKinds`、`TestGitNotLaunchedAfterConfigChange`、`TestConfigFileTypeCheckedBeforeGit`、`TestParseConfigListRejects`、`TestConfigListDigestRejects`、`TestGitCallTimeouts`）は、どれもある。git の呼び出しの数をそのまま確かめるテストはない。「なし（足す）」の 5 つは、ステップ 4-2 で足した（下）。

#### ステップ 4-2 で足した守りのテスト（コミット `bcae2c57`）

テストだけのコミットである。どのテストも、`origin` 以外の 3 つの remote（bare のリポジトリ）を置き、`branch.feature` の節を消したリポジトリで確かめる。足したテストのそれぞれについて、守りを作業ツリーで一時的に取り除くと失敗することを確かめ、結果をコミットのメッセージに書いた。

-   **`TestPushTarget`（`internal/fixprguard/push_target_test.go`）:** 優先の順序（`pushRemote`・`pushDefault`・`branch.remote`・`origin`）、空の値を飛ばすこと、最後の値、空のサブセクションの `remote..pushdefault` を `remote.pushDefault` と読まないこと、名前の項目がないときに次へ進むことの 9 行。HEAD を、求めるべき remote だけに置く。そのため、違う remote を選ぶと baseline の確かめで止まる。push の後に、HEAD が求めた remote にだけあることも確かめる。
-   **`TestPushTargetRejectsName`:** `.` の `pushRemote`、`-` で始まる `pushDefault`、LF を含む `branch.remote` の 3 行。どの行も、優先の低い設定に正しい名前を置く。baseline が `ErrGitFailed` で止まること、`ls-remote` が走らないことを確かめる（baseline は push しない。レビューの修正 `c7fbf4cf` で、走りえない push の確かめを外した）。
-   **BASE で git が担っていた守り:** 最後の値と空のサブセクションは、BASE では `git config --get` が担っていた。取り除けないので、そう書き、ステップ 4-4 の後のコードで確かめた（下）。
-   **NUL を含む名前:** 設計書 3.5.3 は「LF や NUL を含む名前を拒む」とするが、NUL を含む名前のテストはない。BASE の `git config --get` の出力も、ステップ 4-4 の後の `git config --list -z` の値も、NUL を含みえないので、この拒否には届かない。拒否は、安い守りとして残した。

#### ステップ 4-3・4-4 のミューテーションテスト

結果は、それぞれのコミット（`733b5d34`・`f3a3e11e`）のメッセージにある。どちらも、取り除いたすべての守りでテストが失敗した。ステップ 4-4 では、BASE で git が担っていた守り（最後の値、空のサブセクション）も、取り除くと失敗することを確かめた。

#### 足したテストの重なり（PR を作る前のレビュー）

-   **`TestResolvePushTargetMatchesGitConfigGet` と `TestLastValueMatchesGitConfigGet`:** 前者の 10 行のうち 7 行は、後者と同じ場合を本物の `git config --get` と比べる。前者は、`fixprguard` の git の実行の手段（`cmdrunner.GitHardening` と `fixprguardtest` の環境）での一覧を、3 つの設定の優先の順序と合わせて確かめるので、残した。
-   **`TestPushTarget` と `TestResolvePushTargetMatchesGitConfigGet`:** 最後の値・空の値・空のサブセクションの行が重なる。`TestPushTarget` は、ステップ 4-4 の前に足した守りのテスト（AC-20）で、`ls-remote` と `push` の向かう先を確かめる唯一のテストなので、残した。
-   **見送った指摘:** `CheckAfterBaseline` のコメント（`internal/fixprguard/worktree.go:791-794`）の「push 先を読まない」は、この PR の前から不正確である（今も前も、比べた一覧から push 先を求め、拒む名前で止まる）。ツールのコミットが増えるので、この PR では直さない。

#### ツールのコミットのカバレッジの比べ（`_checks/toolcover.go`、AC-17）

-   **ステップ 4-3（`bcae2c57` → `733b5d34`）:** `internal/gitstate` と、それを使う `internal/decide`・`internal/devscripts`、`internal/fixprguard`・`cmd/fixprguard` で比べた。

```text
base: bcae2c57754c294ec9d79e2a3ce5a7ed12f7317c
after: 733b5d34207764779ff8b89a3f94883715081014
pkgs: ./internal/gitstate ./internal/decide ./internal/devscripts ./internal/fixprguard ./cmd/fixprguard
functions: changed=2 new=2 unchanged=1142 deleted=0
toolcover: PASS
```

-   **ステップ 4-4（`733b5d34` → `f3a3e11e`）:** 消えた 2 関数は、消した `gitConfig` と、メソッドから関数に変えた `resolvePushTarget` である（新しい 2 関数の 1 つが、関数の `resolvePushTarget`、もう 1 つが `checkState`）。

```text
base: 733b5d34207764779ff8b89a3f94883715081014
after: f3a3e11e807fc1e96b2b06ebd9383c9ed6cae138
pkgs: ./internal/fixprguard ./cmd/fixprguard
functions: changed=4 new=2 unchanged=706 deleted=2
deleted: internal/fixprguard::(*Worktree).gitConfig
deleted: internal/fixprguard::(*Worktree).resolvePushTarget
toolcover: PASS
```

#### ツールのコミットのコマンドの並びの比べ（`_checks/cmdtrace.sh`、AC-17）

2 つのツールのコミットのどちらでも `FAIL` した。人に諮り、下の分析をもとに、ツールの振る舞いの違いではないと判断した（2026-12-14）。

-   **ステップ 4-4（`733b5d34` → `f3a3e11e`、`internal/fixprguard`・`cmd/fixprguard`）:** `commands: base1=3300 base2=3300 after=3300 groups=498 nondeterministic=58`、`cmdtrace: FAIL: 57 trace mismatch(es)`。57 件はすべて「順序が決まらないまとまりが BASE の 2 回の間で違う」もので（`TestRelayRecordRefuses`・`TestRelayRunThrough`・`TestRelaySection*` などの作業ツリー）、BASE と AFTER の間だけの違いはない。
    -   **記録を残した比べ:** 記録を消さないように変えた `cmdtrace.sh` の写しで走らせ直した（同じ数、同じ `FAIL`）。3 回の記録のそれぞれで、状態の要約を除き、一時ディレクトリの番号、40 桁と 12 桁の ID、relay の prompt ID（実行ごとの乱数）を同じ記号に置き換えて並べ替えると、3,300 のコマンド（道具、作業ディレクトリ、引数、終了コード、push したかどうか）は 3 回とも一致した。`ls-remote` と `push` の引数も同じである。残る違いは、実行ごとに時刻が変わるコミットの ID から来る、状態の要約だけである（BASE の 2 回の間でも同じだけ違う）。
-   **ステップ 4-3（`bcae2c57` → `733b5d34`、5 パッケージ）:** `commands: base1=7614 base2=7614 after=7614 groups=1008 nondeterministic=70`、`cmdtrace: FAIL: 80 trace mismatch(es)`。不一致の種類は、7.7 の PR-3 の分析と同じである。
    -   順序が決まらないまとまりの、BASE の 2 回の間の違い（60 件。relay のテストの作業ツリーと `yt2column-snapshots`）。
    -   一時ディレクトリの番号と `TMPDIR=<n>` による有無の不一致（`TestDevscriptsFastImportMatchesLegacy`・`TestFixtureSnapshotsMatchRebuilt`・`TestRecomputedSameTmpDir`、16 件）。
    -   決まったまとまりの違いのうち、`<ROOT>/internal/decide`（`git version` の行）、`TestDecideLauncherRealDecide`（ソースをコピーするフィクスチャ）、`TestReviewRecordsCrossCheck` の 2 つの並列のサブテスト（4 件）。
    -   ステップ 4-3 は、どのツールも呼ばない関数を足し、`ParseConfigList` が値を保つようにするだけで、コマンドを足しも変えもしない。

#### 書き込みとネットワークの経路の差分を読んだ結果（AC-17・AC-21）

-   **ステップ 4-3（`733b5d34`）:** `internal/gitstate` は git を起動しない。`ConfigKey`・`LastValue` を足し、`ParseConfigList` が各項目の変数の名前と値を保つ（一覧のバイトを共有し、長さで切る）ようにしただけである。`internal/decide` の `worktree-state` は `LastValue` を呼ばず、読むもの（`BranchName`）は変わらない。
-   **ステップ 4-4（`f3a3e11e`）:** 消えたのは、push 先を読む 3 つの `git config --get` だけである。`ls-remote` と `push` は、同じ場所で同じ引数で呼ぶ。
    -   **読む一覧（AC-21）:** push 先を求める項目は、`baselineOf` では、そこで要約を作った `configListDigest` の結果だけから、`compareStateWith` では、`checkState` が baseline の要約と一致を確かめた後に返す項目だけから来る。どちらの経路も、比べた一覧のほかから項目を読まない。
    -   **呼び出し元:** `Push`・`PushAfterBaseline`・`CheckAfterBaseline`、relay の take と section、`inspect` と `finish` の `compareState` は、どれもこの 2 つの関数を通る。公開の `CheckState` の形は変えていない。
-   **PR を作る前のレビューの修正（`c7fbf4cf`）:** テストだけを変え、ツールのコードを変えない。

### 7.9. 一時スクリプトの記録（`_checks/toolcover.go`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/toolcover.go`。ツールのコミットの親とそのコミットで、モジュールのテスト全体のカバレッジを関数ごとに比べる（設計書 3.4.3）。AC-17 のカバレッジを確かめる。
-   **判定:**
    -   作業ツリーが前と後で同じであること
    -   どちらの `go test` も終了コードが 0 であること
    -   プロファイルと関数の範囲を読めること
    -   変えた関数の実行されない文の数が増えないこと
    -   新しい関数の文が 1 つ以上実行されること
    -   変えていない製品の関数の文のカバレッジが下がらないこと
    -   変えていないのに AFTER で見つからない関数がないこと
-   **壊し確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 1-3）。
-   **予定の実行:** ツールのコミットごとに、PR を作る前（ステップ 3-8・4-5）に `/runplan` が実行する。走らせ直しは 7.5 と同じである。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** コミット `32e9be81654f62be67627b9a869c68b9813035bb` の内容で、`./internal/pipeline`（274 関数）での正常系通過（exit 0）と、7 つの判定すべてが壊しで失敗すること（終了コード 1）を確かめた。
    -   **作業ツリーが前と後で同じであること:** 実行中に作業ツリーへ未追跡ファイルを作る偽の `go` で実行し、`work tree state changed during toolcover run` で失敗（exit 1）。
    -   **どちらの `go test` も終了コードが 0 であること:** 一時リポジトリで AFTER に失敗するテストを入れて実行し、`AFTER (...) go test failed` で失敗（exit 1）。
    -   **プロファイルと関数の範囲を読めること:** `mode:` 行でないテキストを出力する偽の `go` で実行し、`unexpected coverage mode line` で失敗（exit 1）。
    -   **変えた関数の実行されない文の数が増えないこと:** 一時リポジトリで `Foo` に未実行分岐を足したコミットと比べ、`changed function uncovered statements increased: foo.go::Foo (base=0 -> after=1)` で失敗（exit 1）。
    -   **新しい関数の文が 1 つ以上実行されること:** 一時リポジトリで未呼び出しの新規関数 `Unused` を足したコミットと比べ、`new function has 0 executed statements: foo.go::Unused` で失敗（exit 1）。
    -   **変えていない製品の関数の文のカバレッジが下がらないこと:** 一時リポジトリでテストだけを変えて未変更関数 `Bar` の分岐呼び出しを削り、`unchanged function coverage dropped: foo.go::Bar (base=3/3 -> after=2/3)` で失敗（exit 1）。
    -   **変えていないのに AFTER で見つからない関数がないこと:** AFTER のプロファイルから未変更関数 `Bar` のブロックを削る偽の `go` で実行し、`unchanged function missing in AFTER: foo.go::Bar` で失敗（exit 1）。
-   **実行の記録:** （7.7・7.8 に置く）

### 7.10. 一時スクリプトの記録（`_checks/cmdtrace.sh`・`cmdtrace.go`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/cmdtrace.sh` と `cmdtrace.go`。ツールのコミットの親とそのコミットで、書き込みとネットワークのコマンドの並びと、残した木とインデックスを比べる（設計書 3.4.4）。AC-17 の振る舞いの差分を確かめる。
-   **判定:**
    -   作業ツリーが前と後で同じであること
    -   どちらのテストの実行も通ること
    -   記録を読めること
    -   どちらの実行にも、比べるコマンドが 1 つ以上あること
    -   まとまりごとの、比べるコマンドの並びが同じであること
    -   残した ref・木・インデックスが同じであること
    -   親の 2 回の実行で順序が決まらないまとまりが、重複を数えた集まりとして同じであること
-   **壊し確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 1-3）。
-   **予定の実行:** ツールのコミットごとに、PR を作る前（ステップ 3-8・4-5）に `/runplan` が実行する。走らせ直しは 7.5 と同じである。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** コミット `32e9be81654f62be67627b9a869c68b9813035bb` の内容で、本リポジトリの `./internal/fixprroute`（634 コマンド、64 グループ）での正常系通過（exit 0）と、7 つの判定すべてが壊しで失敗すること（終了コード 1）を確かめた。
    -   **作業ツリーが前と後で同じであること:** 実行中に呼び出し元の作業ツリーへ未追跡ファイルを作るテストで実行し、`work tree state changed during cmdtrace.sh run` で失敗（exit 1）。
    -   **どちらのテストの実行も通ること:** 一時リポジトリで AFTER に失敗するテストを入れて実行し、`go test failed for after` で失敗（exit 1）。また存在しないパッケージ `./does/not/exist` を混ぜた実行が `go list failed on BASE` で失敗（exit 1）。
    -   **記録を読めること:** JSON でない行を含む記録ファイルを `cmdtrace compare` に渡し、`unreadable trace record` で失敗（exit 1）。
    -   **どちらの実行にも、比べるコマンドが 1 つ以上あること:** git の書き込みを一切行わないテストだけで実行し、`base1 recorded 0 compared commands` で失敗（exit 1）。
    -   **まとまりごとの、比べるコマンドの並びが同じであること:** 一時リポジトリで AFTER に余分な `git branch extra` を足し、`deterministic group <TMP>/TestWrite<N>/001 differs between BASE (5 cmds) and AFTER (6 cmds)` で失敗（exit 1）。
    -   **残した ref・木・インデックスが同じであること:** 一時リポジトリでコマンド引数は変えずコミットするファイル内容だけを変え、`deterministic group <TMP>/TestWrite<N>/001 differs between BASE (5 cmds) and AFTER (5 cmds)` で失敗（exit 1）。
    -   **親の 2 回の実行で順序が決まらないまとまりが、重複を数えた集まりとして同じであること:** `base1` と `base2` で順序が逆の非決定グループを作り、重複集合が一致する AFTER では通過（exit 0）、要素がずれた AFTER では `non-deterministic group <TMP>/shared multiset differs between BASE and AFTER` で失敗（exit 1）。
-   **実行の記録:** （7.7・7.8 に置く）

### 7.11. 一時スクリプトの記録（`_checks/unchanged.sh`）

-   **スクリプト:** `docs/tasks/0141_test_spawn_reduction/_checks/unchanged.sh`。PR の merge-base と head を比べる（ステップ 1-2）。AC-16 の Makefile と CI、AC-18、AC-19 を確かめる。
-   **判定:**
    -   2 つのコミットを読めること
    -   Makefile と `.github/workflows/` に差分がないこと
    -   どのツールの `const Protocol` の行も変わっていないこと
    -   `decide` の契約を確かめるテストのファイルの集まりを求められ、空でないこと（差分の塊は出力として出す）
-   **壊し確認:** 各判定が少なくとも 1 つの壊し方で失敗することを確かめる（ステップ 1-2）。
-   **予定の実行:** PR ごとに、PR を作る前（ステップ 2-9・3-8・4-5）に、`/runplan` が実行する。記録の後に、比べたパスの内容が変わったときは、変えた人が実行し直す。記録だけを足すコミットでは、実行し直す必要はない（`requirements_process.md` の「`diff` verification」）。スクリプトが変わったときは、壊し確認もやり直す。
-   **テスト:** コミットしない。
-   **壊し確認の記録:** コミット `32e9be81654f62be67627b9a869c68b9813035bb` の内容で、4 つの判定すべてが壊しで失敗すること（終了コード 1）を確かめた。
    -   **2 つのコミットを読めること:** 存在しないコミット ID `0000000000000000000000000000000000000000` を BASE に渡し、`cannot resolve BASE commit` で失敗（exit 1）。
    -   **Makefile と `.github/workflows/` に差分がないこと:** 一時リポジトリで `Makefile` を変更した 2 コミットを比べ、`Makefile or .github/workflows/ changed` で失敗（exit 1）。
    -   **どのツールの `const Protocol` の行も変わっていないこと:** 一時リポジトリで `internal/foo/proto.go` の `const Protocol` を `1` から `2` に変更した 2 コミットを比べ、`const Protocol declarations changed` で失敗（exit 1）。
    -   **`decide` の契約を確かめるテストのファイルの集まりを求められ、空でないこと（差分の塊は出力として出す）:** 一時リポジトリで `internal/decide/*_test.go` と `internal/devscripts/*_test.go` が存在しないコミットを比べ、`no decide contract test files found` で失敗（exit 1）。
-   **実行の記録:** （7.4 に置く）

## 8. 成功基準 (Success Criteria)

-   **機能:** このタスクの割合が 80% 以下である（AC-06）。届かないときは、人に諮った結果がある。
-   **品質:** 名前の集まり、カバレッジ、前提の検査、ツールの守りが保たれている（AC-10〜AC-17・AC-20）。PR-4 の AFTER で `make test` と `make lint` が通る（AC-22）。
-   **セキュリティ:** `decide` と `fixprguard` の守りと隔離が変わらない（設計書 5 章、AC-20）。ネットワークのコマンドの種類・呼び方・回数・順序が変わらない（AC-17）。
-   **文書:** `package_reference.md` の行と、`CLAUDE.md` の例外の文が、コードと合っている。

## 9. 次のステップ (Next Steps)

-   本計画と設計書の承認の後、PR-1 を始める。人が機械を空けてから `/runplan 0141` を送る。
-   最後の PR のマージの後、`docs/tasks/0141_test_spawn_reduction/_checks/` を残すかどうかを人が決める。
-   起動を減らす `decide` の契約の案は、#1228 で扱う（AC-19）。

## 変更履歴

- 2026-12-05 承認（isseis、#1340）
- 2026-12-06 セッション中の再承認：設計書の再計測値の置き換えに伴い、見込みの数値を約 76.3% に合わせた（isseis、#1348）
- 2026-12-06 draft への戻し：ブランチ復帰の壊し確認に、復帰そのものが失敗する場合を足し、記録を取り直すことにした（#1348）
- 2026-12-06 承認（isseis、#1348）
- 2026-12-09 セッション中の再承認：設計書 3.2.1 の batch に送らない問いの扱いの変更を、実装の際に決めたことに記録した（isseis、#1373）
- 2026-12-10 draft への戻し：01_requirements.md の決定の変更に伴う；PR-3 の merge gate のレビューで、計測と比べの進め方についての人の判断を 1.3.3 に記録し、7 章の確かめを足した（#1373）
- 2026-12-10 承認（isseis、#1373）
- 2026-12-14 セッション中の再承認：F-002 の計測を `-race` なしに統一し、PR-2・PR-3 をマージのコミットで測り直すことを 1.3.4 とステップ 4-5 に記録した（isseis、#1412）
- 2026-12-14 セッション中の再承認：PR-4 の実測をもとに目標を 80% にし、予備の手段を足さないことを 1.3.4 に記録した（isseis、#1412）
