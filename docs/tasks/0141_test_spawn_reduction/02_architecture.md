# アーキテクチャ設計書：CPU 時間の大きいテストで、子プロセスの起動を減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-04 |
| Review date | 2026-12-10 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。F-NNN・AC-NN は要件書の項番を指す。

-   **確かめたコミット:** 既存のファイルについての記述は、選定のコミット `bfa5a595`（2.1）のファイルで確かめた。`file:line` は、このコミットの行番号を指す。`internal/mergepr` の記述だけは例外で、#1331（タスク 0151 の PR-1）が選定のコミットの後に一部の関数を `internal/gitmerge` へ移した。そのため、3.2.2 は `a32f43c0` のファイルで確かめた（1.2 の決定 5 の経緯）。
-   **申し送り:** 要件の起草で設計に申し送られた事項（[design_handoff.md](design_handoff.md) の H-01〜H-08）への対応は、付録 A にまとめる。
-   **計測の機械:** 本書の計測は、すべて次の機械で行った。
    -   **機械:** Apple M3 Pro（12 コア）、macOS 26.6.2（Darwin 25.6.0、arm64）。
    -   **ツール:** Go 1.27.1。`PATH` の最初の git は `/Library/Developer/CommandLineTools/usr/bin/git`（2.50.1、Apple Git-155）で、xcrun のスタブではない。`PATH` の bash は `/opt/homebrew/bin/bash`（5.3.15）、`/bin/bash` は 3.2.57 である。
    -   **`GOMAXPROCS`:** 設定しない。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **起動の数を減らす:** CPU 時間を減らす手段は、子プロセスの起動の数を減らすことだけにする。並列の度合いは下げない（AC-16）。起動 1 回あたりの費用を下げる手段（起動を代わりに行う小さなプロセスを置く、など）も採らない（9 章）。要件書は、起動を 1 つも減らさずに目標に届く手段を、issue の目的に反するとして退けているためである（要件書 1 章の「並列の度合いを下げる手段は許さない」）。
-   **テストの側を先に減らす:** 費用が大きく危険の小さいテストの側から減らす。ツールの側は、人が選んだ 2 つのツール（`decide`・`fixprguard`）の内部だけを変える。契約（引数・出力・終了コード）は変えない（1.2 の決定 5・6）。
-   **守りの読み直しは消さない:** 守りとは、ツールが誤った判定や書き込みを防ぐための確かめと止まり方である（一覧は 3.5）。ツールの中で減らすのは、次の 2 つだけである。
    -   **重複した読み取り:** 1 回のサブコマンドの実行の中で、同じ答えが返ると決まっている読み取りの繰り返し。同じ答えが返ると決まっているのは、次のどちらかである。
        -   答えが、書き換えられないオブジェクト（ID で指したコミット・木・blob）と、明示した引数と設定だけで決まる。
        -   読み取りの間に、結果を変えうるもの（書き込み、hook、ビルド、ネットワークの待ち、ほかのサブコマンド）を挟まない。
    -   **まとめられる読み取り:** 同じ情報を 1 回の起動で返せる読み取りの組。

    この 2 つに当たっても、3.5 の一覧に守りとして挙げた読み取りは残す。サブコマンドの間や、コミット・hook・ビルドの前と後の読み直しも、守り（AC-20）なので残す。
-   **証拠は機械で取る:** 検証の強度は、次の 4 つで確かめる（3.4）。名前の集まり（AC-10）、カバレッジ（AC-11・AC-12・AC-17）、ツールの振る舞いの差分（AC-17）、壊したときの失敗（AC-13・AC-17・AC-20）。期待する出力を読むことは、PR のレビューに残す（要件書 4.5）。
-   **計測の手順は 1 つにする:** 選定・見込み・F-002 の判定・起動の内訳は、すべて `_checks/measure.sh` の同じ手順で測る（2.1、3.4）。ただし、F-002 の判定と最後の PR の全体の CPU 時間は、`-race` を付けずに測る（1.2.2）。

### 1.2. 設計の際に決めたこと（2026-12-04）

本節が使う語は 1.3 で定義する。

人間のレビュアーが決めたもの:

1.  **計測の手順（H-01）:** パッケージごとのテストのバイナリを先に `go test -c` でビルドし、その実行だけを `/usr/bin/time -l` で測る。パッケージの準備の費用は、関数を 1 つも選ばない実行（`-test.run '^$'`）で別に測る。
    -   **理由:** ファイルごとに `go test` を走らせると、そのたびにテストのバイナリのリンク（約 2 コア秒）が入り、テストを変えないファイルの値も揺れる。
    -   **採らなかった案:** ファイルごとに `go test -run` を走らせ、リンクも含めて測る案。
    -   **ADR:** なし。このタスクの計測の手順で、このタスクの中で閉じる。
2.  **起動元の見分け方（H-02）:** `PATH` に置いた記録用のラッパーで、起動したコマンドの種類を数える。起動元は、テストのバイナリの実行トレース（`-test.trace`）の、起動ごとのスタックで分ける（2.2）。
    -   **理由:** `fixprguard`・`mergepr`・`decide` は、テストと同じプロセスの中で関数として呼ばれる。そのため、`PATH` の記録だけでは起動元を見分けられない。スタックなら、起動を呼んだコードのファイルで分けられる。
    -   **採らなかった案:** テストの補助の関数の側で起動を数える案。補助の関数を変えることになり、計測のためにテストを変える。
    -   **ADR:** なし（同上）。
3.  **対象のファイル（AC-02）:** 選定の規則が選んだ 13 ファイルのすべてを対象にする。規則が選んだ数は、上限の 10 ファイルを超えた（2.1）。
    -   **理由:** 規則のとおりに選んだので、要件書は変わらない。上限は範囲が際限なく広がるのを防ぐためのもので、13 は有限である。小さいファイルは、変えずに残してもよい。
    -   **採らなかった案:** 境目までの 9 ファイルにする案（AC-02 の決定の変更になる）と、設計を始めずに選び方を見直す案。
    -   **ADR:** なし。このタスクの範囲で、ほかのタスクを縛らない。
4.  **目標の値（AC-04）:** 75% にする。見込みは約 76.3% である（2.3。`mergepr` を変えないことにする前は約 74%、修正版 `measure.sh` で再計測する前は約 76.4%）。要件書の決定の変更として、要件書を `draft` に戻した。
    -   **経緯:** 初めは、見込みが約 69% だったので 70% のままにした。その後、PR のレビュー（Gemini）で、`decide_launcher_test.go` の温めたキャッシュで減る量を見積もり直した。温めたキャッシュに置き換えられる空のキャッシュのビルドは 4 回で、本物の `decide` のビルドは今も 1 回なので減らない。減る量は約 43 コア秒ではなく約 17 コア秒になり、見込みは約 74% になった。人は、そのうえで目標を 75% に変えた（2026-12-04）。
    -   **理由:** 70% には、予備の `testsplit`（約 -10 コア秒）を足しても届かない見込みである。届かないときは、AC-06 のとおり、最後の実装の PR の前に止まって諮る。
    -   **採らなかった案:** 70% のまま `testsplit` も変える案（見込みは約 72% で、届かない）。70% のまま進み、最後の PR の前に諮る案（見込みの時点で届かないと分かっている）。80% に緩める案（見込みより大きく緩い）。
    -   **計画の際の見込みの直し（2026-12-04）:** `/mkplan` で `mergepr` を変えないことにした（決定 5）。そのため、見込みは約 75.2% になり、目標をわずかに超えた（2.3）。人は、目標を 75% のまま進め、PR ごとの実測で見直すことにした。予備の `testsplit` も、この時点では入れない。
    -   **PR のレビューの後の見込みの直し（2026-12-05）:** PR のレビュー（Gemini）で、`mergemain_test.go` の分（約 5.5 コア秒）が 3.1 では減らないことがわかった（3.2.2）。見込みは約 76.4% になった。人は、このときも目標を 75% のまま進め、PR ごとの実測で見直すことにした。
    -   **見込みの確かさ:** 見込みの誤差は、目標までの余裕より大きいおそれがある（2.3）。そこで、実装の PR ごとに実測で見込みを直し、届かないおそれが分かった時点で諮る（2.3 の「確かめる時点」）。
    -   **ADR:** なし。このタスクの目標で、ほかのタスクを縛らない。
5.  **変えるツール（AC-05、要件書 1 章の「ツールごとに、変えてよい範囲を分ける」）:** `decide`（内部だけ）と `fixprguard` の内部を変える。`mergepr` とほかの開発ツールは変えない（2.4）。変えないのは、`mergepr`・`testsplit`・`coveragecompare`・`fixprroute`・cross-check の状態チェックの手順の文書のスクリプト・`make deadcode` の手順である。
    -   **理由:** 2 つのツールで、ツールの側の起動の約 4 分の 3 を占める（2.2）。`testsplit` は約 10 コア秒減らせる見込みがあるが、ほかの開発ツールを変える費用（守りの一覧と証拠）に見合わない。目標に届かないときの予備にする（9 章）。
    -   **経緯（2026-12-04、`/mkplan`）:** 初めは `mergepr` も変えることにしていた。その後、#1331（タスク 0151 の PR-1）が、`renamedPaths`・`changedOnBothSides`・`checkMergeDrivers` の中身を共有のパッケージ `internal/gitmerge` に移した（`internal/gitmerge/gitmerge.go:230`・`:306`・`:341`、`a32f43c0`）。0151 の PR-4 では、`decide` もこのパッケージを使う。そのため、3 つの手段のうち 2 つは、`decide` も使う共有のパッケージの公開の形を変えないと実現できなくなった。残る blob の覚え置きで減る起動は、`mergemain_test.go` の全体で多くて 25 回（約 0.4 コア秒）だった（`/mkplan` が `a32f43c0` で、`PATH` の記録用の git で数えた）。人は、`mergepr` を変えないことを選んだ。
    -   **採らなかった案:** `testsplit` も変える案と、`decide` だけを変える案（見込みが目標に届かない）。`mergepr` の 2 つの手段を `internal/gitmerge` の変更として設計し直す案（共有のパッケージの公開の形が変わり、0151 の `decide` の使い方にも及ぶ）。`mergepr` の blob の覚え置きだけを残す案（正しさの義務に見合わない）。`mergepr` をやめて `testsplit` を入れる案。
    -   **ADR:** なし。このタスクの手段の範囲で、ツールの契約を変えない。
6.  **`fixprguard` の契約:** 変えない。プロトコル番号も上げない。`mergepr` は変えない（決定 5）。
    -   **理由:** 内部の変更だけで見込みが目標に届く。プロトコル番号を上げると、利用者の入れ直しと、手順の文書の変更が要る。
    -   **採らなかった案:** 効果が大きければ契約も変える案。
    -   **ADR:** なし。既存の契約を保つだけである。
7.  **契約の読み方（要件書 1 章の「契約の定め方」）:** 子プロセスの数と種類は、契約に含めない。
    -   **契約として保つもの:** 次の 3 つである。
        -   **残す結果:** ツールがリポジトリ・ref・ファイルに残す結果は変えない。
        -   **ネットワーク:** ネットワークに触れるコマンドの種類・呼び方・回数・順序を変えない。新しく足す読み取りは、ネットワークに触れてはならない（部分クローンの遅延取得も、ネットワークに触れることに当たる）。
        -   **守り:** 止まる条件・拒否・読み直しを除いたり、それらの順序を変えたりしない。リポジトリが中身を決めるコード（hook、フィルタ、fsmonitor など）を動かしうる起動を、今までなかった位置に足したり、今より前に行ったりしない。これらは守りの変更として扱う。
    -   **理由:** 起動を減らす変更のたびにプロトコル番号を上げないで済む。一方、`CLAUDE.md` の「Tool Execution Safety」はコマンドの種類ごとにネットワークの操作を承認している。また、ツールの守りは子プロセスの起動の並びで成り立っている。そのため、ネットワークと守りは、この理由からも契約として保つ。
    -   **採らなかった案:**
        -   子プロセスの数と種類も契約に含める案。起動を減らすだけの変更のたびにプロトコル番号が上がり、利用者の入れ直しが要る。
        -   ネットワークに触れるコマンドも契約に含めない案。コマンドの種類ごとに与えた承認の及ぶ範囲が、契約を変えない変更で黙って変わりうる。
        -   この読み方を、このタスクの文書だけに書く案。後のタスクを縛れない。
    -   **ADR:** [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) を更新した（決定 3）。インストール型ツール全般の契約の読み方で、後のタスクも縛るためである。規約の本文は [dev_tools.md](../../dev/conventions/dev_tools.md) の Rule 4 に足した。
8.  **`decide` の変え方:** オブジェクトの読み取りを、`decide` の 1 回の実行ごとに 1 つの `git cat-file --batch` のプロセスにまとめる（3.2.1）。
    -   **理由:** 1 回の実行の中の同じ読み取りの重複は 1 割に満たない（2.4）。覚えておくだけでは、ほとんど減らない。
    -   **採らなかった案:** 同じ問い合わせを覚えておくだけにする案。約 -5 コア秒で、目標に届かない見込みになる。
    -   **ADR:** なし。ツールの中で閉じる実装の選択で、0137 の決定（replace ref と graft を無視する、git の失敗を契約の失敗として扱う）は保つ。batch のプロセスを始める関数は、共有のパッケージ `internal/cmdrunner` に足す（設計で決めたもの）。
9.  **`decide_launcher_test.go` のビルド:** 起動スクリプトは変えない。空のキャッシュでのビルドを確かめる対象にしないケースだけ、パッケージで 1 回温めたビルドキャッシュを、ケースの実行の ID の場所にコピーして使う（3.1.3）。
    -   **理由:** 実測で、小さい `decide` のフィクスチャのビルドは、空のキャッシュで約 6.6 コア秒かかった。コピーしたキャッシュでは 0.47 コア秒で、コピーの費用は 0.22 コア秒だった（2.3）。キャッシュの隔離を確かめるケースは、空のキャッシュのまま残すので、0137 の隔離（H-06）は弱めない。
    -   **採らなかった案:** 変えない案。約 17 コア秒が減らず、目標に届かない。
    -   **ADR:** なし。テストの作りで、起動スクリプトとその決定（ADR-0014 の決定 1 のビルドキャッシュ）を変えない。
10. **`fixprguard` の push 先の読み方:** すでに読んだ `git config --list --show-origin -z` の出力から push 先を求め、`git config --get` を使わない（3.2.3）。
    -   **理由:** `fixprguard` で最も多い起動元である（`worktree_flow_test.go` で 724 回）。push 先の remote の名前は、基準と比べ終えた一覧から読むことになるので、比べた後に書き換えられうる時間が短くなる。
    -   **採らなかった案:** 状態を確かめるだけの実行（`finish`・`check`）では push 先を求めない案。新しい読み取りはないが、減り方が小さい（約 -7 コア秒）。
    -   **ADR:** なし。ツールの中で閉じる。設定の名前で項目を選ぶ読み方は `internal/gitstate` に置き、`CLAUDE.md` の「Declare, don't infer」の `internal/gitstate` の例外の文を、実装の PR で広げる（3.2.3）。

設計で決めたもの（人間のレビュアーに諮らず、理由とともに記す。PR のレビューで確かめる）:

-   **batch のプロセスを始める関数の置き場所:** `internal/cmdrunner` に、入力と出力を開いたままにする起動の関数を足す（3.2.1）。今の `Run` と `RunInput` は変えない。
    -   **理由:** `internal/cmdrunner` は、プロセスのグループ、取り消しのときの止め方、標準エラーの上限つきの読み取りを、`Options` で選べる形ですでに持つ（`internal/cmdrunner/runner.go:52-60`）。`internal/decide` で `os/exec` を直に使うと、これらを写すことになる（`CLAUDE.md` の「DRY」）。`internal/cmdrunner` は起動スクリプトが取り出すパスにすでにある（`.claude/commands/_lib/decide-launcher.sh:49-58`）ので、起動スクリプトは変わらない。ほかのツールは新しい関数を使わないので、振る舞いは変わらない。
    -   **採らなかった案:** `internal/decide` に直に書く案と、新しいパッケージに置く案（起動スクリプトの取り出すパスが変わる）。
    -   **ADR:** なし。共有のパッケージに関数を足すだけで、ほかのツールを縛らない。
-   **履歴を作る補助を共有する:** `mergepr` のテストの `git fast-import` の補助（`internal/mergepr/test_helpers_git.go:572`）を広げて、テストだけの新しいパッケージ `internal/fastimporttest` へ移す。`internal/devscripts`・`internal/fixprroute`・`internal/fixprguard`・`cmd/fixprguard`・`internal/coveragecompare` のフィクスチャも、これで履歴を作る（3.1.1）。
    -   **理由:** `internal/mergepr` を含めて 6 つのパッケージが同じ書き出しが要るので、写さずに共有する（`CLAUDE.md` の「DRY」）。
    -   **ADR:** なし。テストのコードの置き場所で、製品のコードはこのパッケージに依らない。
-   **ツールの振る舞いの差分の確かめ方（H-08）:** 変えるのは読み取りだけで、書き込みとネットワークのコマンドの経路は変えない（3.2 の各節）。そのうえで、コミットの前と後で、書き込みかネットワークに当たるコマンドの並びと、残した木とインデックスを比べる（3.4.4）。読み取りの誤りが書く中身に及んだときも、これで見分ける。ADR: なし。このタスクの確かめの手順である。
-   **比べのコミットへの AC-17 の当て方:** 3.4.5 の比べのコミットと戻すコミットには、AC-17 の確かめを当てない。理由: 比べのコミットは確かめのためだけにあり、戻したコミットの木は、AC-17 を確かめたコミットの木と同じである。ADR: なし。このタスクの確かめの手順である。
-   **ツールのコミットのカバレッジの比べ方（H-07）:** 関数ごとに、テストから実行されない文の数を比べる一時スクリプトを置く（3.4.3）。ADR: なし（同上）。

### 1.2.1. 実装の際に決めたこと（2026-12-06）

1.  **修正版 `measure.sh` による再計測値への置き換え（計画 1.3 の決定 8、ステップ 1-4）:** ステップ 1-1 で欠けを直しフェーズ 1 レビュー指摘も反映した `measure.sh` と `forkorigin.go`（ロードアベレージ 4.0 以下の待機、再実行時の出力初期化、`select` の数値検証、`pass`/`skip`/`fail` 全体からの末端名計算、空トレース拒否、未知ファイル等のフェイルクローズ）を用い、選定コミット `bfa5a59593e948334b6ae08fcb5ce5f555a9056f` で `overall`・`files`・`select`・`spawns`・`funcs` を走らせ直した。選定結果は前回と同じ 13 ファイルで、見込みは 477.04 → 約 364 コア秒（約 76.3%、目標 75% の 357.78 コア秒を約 6.3 コア秒超過）と結論が変わらないことを確認し、人の承認を得て 2.1〜2.4・1.2 決定 4・8 章・付録 A の値を再計測値に置き換えた。
    -   **理由:** 設計書 3.4.1 と計画 1.3 の決定 8 の定めどおり、欠けを直した計測スクリプトの値で選定と内訳の基準を確定するため。
    -   **ADR:** なし（このタスクの計測記録の更新で、ほかのタスクを縛らない）。

### 1.2.2. 実装の際に決めたこと（2026-12-14）

1.  **F-002 の計測を `-race` なしに統一する（要件書の「実装の際に決めたこと（2026-12-14）」）:** `measure.sh` の `go test -c`（`files`・`spawns`・`f002`・`spawns-pair` のバイナリ）と `overall` から `-race` を外す。F-002 の割合は、PR-2・PR-3 をそれぞれのマージのコミットの親とマージのコミットで、PR-4 を merge-base と AFTER で、`-race` なしで測る。最後の PR の全体の CPU 時間（8 章、H-05）も `-race` なしで測る。
    -   **理由:** タスク 0156 で、ローカルの `make test` は `-race` を付けずに走るようになった。このタスクの目的はその時間を縮めることである。
    -   **変えないもの:** 2.1〜2.4 の選定の計測と見込みは、`-race` を付けて測った値のままにする。`-race` は Go のコードの CPU を膨らませるが、git の子プロセスの CPU は膨らませない。そのため、`-race` なしでは子プロセスの割合が大きくなり、2.3 の見込みより減る割合が大きくなると見込んだ（測っていなかった）。実測では、そうならなかった。`-race` なしのこのタスクの割合は約 79.4% で、2.3 の見込み（約 76.3%）より減りが小さく、PR-2 の割合も `-race` 付きとほぼ同じだった（実装計画 7.1 の「`-race` なしの計測」）。名前の集まり（3.4.2）とカバレッジの比べ（3.4.3）は、`-race` を付けたままにする。
    -   **ADR:** なし（このタスクの計測の手順である）。
2.  **目標の値を 80% に変える（要件書の「実装の際に決めたこと（2026-12-14）」）:** PR-2〜PR-4 の `-race` なしの割合の積は約 79.4% で、75% に届かなかった。人が、実測を受け入れて目標を 80% にし、予備の手段（2.3）を足さないと決めた。2.3 の見込みと「諮る条件」は、設計の時点の 75% の記録として残す。
    -   **理由:** 予備の手段を足しても、見込みは約 76.8% で 75% に届かない。
    -   **ADR:** なし（このタスクの受け入れ基準の値である）。

### 1.3. 用語

本書は、要件書 6 章の用語を同じ意味で使う。ほかに次の用語を使う。

-   **起動:** 子プロセスを 1 つ始めること。`fork` と `exec` の組を 1 回と数える。
-   **起動元の区分:** 実行トレースのスタックで決める、起動の分け方（2.2）。
    -   **テスト:** テストのコードが起動したもの（フィクスチャの組み立てや、状態の確かめ）。
    -   **ツール:** 検証の対象のツールのコードが起動したもの。テストが渡した実行の手段を通したものも含む。
    -   **共有の準備:** `internal/snapshottest` の共有の状態か、`TestMain` が作るものの中で起動したもの。
-   **1 回の実行:** ツールのサブコマンドを 1 回呼んでから返るまで。`decide` では、`decide.Run` の 1 回の呼び出しを指す。
-   **読み直し:** 前に読んだ状態を、間に何かが起きた後に読んで比べること。守りの一種である（AC-20）。
-   **重複した読み取り:** 1 回の実行の中で、同じ答えが返ると決まっている読み取りの繰り返し（1.1）。読み直しとは違い、守りではない。
-   **まとめた読み取り:** 複数の読み取りの問いに、1 つの起動で答えること。`decide` の `cat-file --batch` が当たる。
-   **温めたキャッシュ:** `decide` の起動スクリプトが 1 回ビルドした後の、実行ごとのビルドキャッシュのディレクトリ。

### 1.4. 概念モデル

テストのファイル、ツール、子プロセス、計測の関係を示す。実線の矢印 A → B は「A が B を呼ぶか起動する」ことを、点線の矢印 A -.-> B は「A が B を書き出す」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    TEST["対象のテスト"]
    HELPER["フィクスチャの補助"]
    FI["internal/fastimporttest"]
    TOOL["検証の対象のツール"]
    RUNNER["internal/cmdrunner"]
    CHILD["子プロセス"]
    MEASURE["計測の一時スクリプト"]
    RECORD[("計測の記録")]

    TEST --> HELPER
    TEST --> TOOL
    HELPER --> FI
    HELPER --> CHILD
    FI --> CHILD
    TOOL --> RUNNER
    RUNNER --> CHILD
    MEASURE --> TEST
    MEASURE -.-> RECORD

    class TEST,CHILD process
    class HELPER,TOOL,RUNNER enhanced
    class FI,MEASURE newpkg
    class RECORD data

    subgraph Legend["Legend"]
        L1["変えない要素"]
        L2["このタスクが変える要素"]
        L3["このタスクが足す要素"]
        L4[("記録")]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
    class L4 data
```

-   **検証の対象のツール:** `decide`・`mergepr`・`fixprguard` である。このタスクが変えるのは `decide` と `fixprguard` で、`mergepr` は変えない（1.2 の決定 5）。
-   **子プロセス:** 主に git で、ほかに bash と go がある。
-   **減らすもの:** このタスクは、子プロセスへ向かう矢印の起動の数を減らす。`TEST --> TOOL` の呼び出し（確かめる実行）の数は減らさない。

## 2. システム構成 (System Structure)

### 2.1. 選定の記録（AC-01〜AC-03）

**着手の条件（AC-01）:** 0137 と 0140 の実装計画のすべての PR に `PR がマージされた` の印が付いていることである。`/mkarch` は設計の前にこれを確かめ、その後の `origin/main` で計測した。

**計測したコミット:**

-   **選定のコミット:** `bfa5a595`（`origin/main`、#1330 のマージ。完全な ID: `bfa5a59593e948334b6ae08fcb5ce5f555a9056f`）。
-   **実際に走らせたコミット:** ステップ 1-1 で欠けを直しフェーズ 1 レビュー指摘も反映した `_checks/`（ブランチのコミット `6362bd35107a0890a4045d799548fd5da578583d`、`measure.sh` 最終変更 `9351ea357c5de5cf105c98081f3c7ce54e06876f`）を `bfa5a595` の detached HEAD 上に載せた一時コミット `44b62a2a80014f8b2fca15dc2ad88987fbfc056d`（`docs/tasks/0141_test_spawn_reduction/_checks/` の外のファイルは `bfa5a595` と同一）で、`overall`・`files`・`select`・`spawns`・`funcs` をすべて走らせた。一時コミットは push せず、計測後に元のブランチへ戻した（計画ステップ 1-4、1.2.1）。

**環境:** 本書の冒頭の計測の機械である。`measure.sh` は各テスト実行の直前に 1 分間ロードアベレージを読み、4.0 以下になるまで待機した。`overall` の各巡前の値は 3.94〜3.96、`files` の各回前の値は 1.25〜4.00、`spawns` の各ファイル前の値は 1.32〜3.98 だった。

**コマンド:**

-   **全体:** ビルドキャッシュを温めた後（`go test -tags test -race -count=1 -exec /usr/bin/true ./...`）、次を 3 回走らせた。

    ```
    /usr/bin/time -l -o <file> go test -tags test -race -count=1 ./...
    ```

-   **ファイルごと:** パッケージごとにテストのバイナリを作る。

    ```
    go test -c -tags test -race -o <bin> <package>
    ```

    パッケージのディレクトリで、ファイルの最上位のテスト関数だけを走らせる。これを、すべてのファイルについて 3 回行った。

    ```
    /usr/bin/time -l -o <file> <bin> -test.paniconexit0 -test.timeout=10m -test.count=1 -test.v=test2json -test.run '^(<関数>|<関数>...)$'
    ```

    最上位のテスト関数の一覧は `_checks/listtests.go` が求め、バイナリの `-test.list` と突き合わせる。どの実行でも、選んだ関数がすべて `pass` か `skip` で終わり、`fail` がないことを確かめた（3.4.1）。

-   **手順:** 手順の全体は `_checks/measure.sh` の `overall`・`files`・`select` である。

**全体の CPU 時間:**

| 回 | user | sys | 和 |
|---:|---:|---:|---:|
| 1 | 318.01 | 482.21 | 800.22 |
| 2 | 321.01 | 469.13 | 790.14 |
| 3 | 325.90 | 472.66 | 798.56 |

中央値は 798.56 コア秒で、半分は 399.28 コア秒である。

**ファイルごとの単独の CPU 時間**（コア秒。上位から、選んだ最後のファイルの次の 1 ファイルまで）:

| 順位 | ファイル | 3 回の値 | 中央値 | 累計 | 選定 |
|---:|---|---|---:|---:|---|
| 1 | `internal/devscripts/review_records_test.go` | 134.79 / 122.01 / 131.91 | 131.91 | 131.91 | 累計 |
| 2 | `internal/devscripts/decide_launcher_test.go` | 84.33 / 82.32 / 85.06 | 84.33 | 216.24 | 累計 |
| 3 | `internal/mergepr/mergemain_test.go` | 51.00 / 50.07 / 52.91 | 51.00 | 267.24 | 累計 |
| 4 | `internal/fixprguard/worktree_flow_test.go` | 42.59 / 42.89 / 46.20 | 42.89 | 310.13 | 累計 |
| 5 | `internal/coveragecompare/run_test.go` | 32.83 / 32.34 / 32.36 | 32.36 | 342.49 | 累計 |
| 6 | `internal/fixprguard/review_test.go` | 22.37 / 22.79 / 22.30 | 22.37 | 364.86 | 累計 |
| 7 | `internal/testsplit/boundary_test.go` | 17.82 / 18.63 / 17.76 | 17.82 | 382.68 | 累計 |
| 8 | `internal/fixprroute/fixprroute_test.go` | 17.76 / 17.70 / 17.42 | 17.70 | 400.38 | 境目 |
| 9 | `internal/fixprguard/gitstate_test.go` | 17.26 / 17.12 / 16.80 | 17.12 | 417.50 | 境目の近く |
| 10 | `cmd/fixprguard/main_test.go` | 17.44 / 15.81 / 15.47 | 15.81 | 433.31 | 境目の近く |
| 11 | `internal/devscripts/high_review_decision_test.go` | 15.28 / 14.86 / 14.96 | 14.96 | 448.27 | 境目の近く |
| 12 | `internal/devguard/deadcode_test.go` | 14.78 / 14.67 / 14.59 | 14.67 | 462.94 | 境目の近く |
| 13 | `internal/devscripts/cross_check_state_docs_test.go` | 14.34 / 13.83 / 14.10 | 14.10 | 477.04 | 境目の近く |
| 14 | `internal/fixprguard/ignored_test.go` | 11.59 / 11.55 / 11.82 | 11.59 | - | 選ばない（14.10 の 90% 未満） |

-   **規則の結果:** 規則は 13 ファイルを選び、上限の 10 を超えた。AC-02 のとおり設計を始めずに人に尋ね、人は 13 ファイルのすべてを選んだ（1.2 の決定 3）。
-   **対象の合計:** 13 ファイルの中央値の合計は 477.04 コア秒である。
-   **最上位のテスト関数:** 選んだファイルの最上位のテスト関数は、付録 B に挙げる。

**全体と単独の差（H-05）:**

-   **単独の値の合計:** 296 ファイルの単独の値の中央値の合計は 616.68 コア秒で、全体の中央値より 181.88 コア秒少ない。差は、全体の計測にだけ入るものである。
    -   約 76 個のテストのバイナリのリンク。
    -   並列のときの sys の膨らみ。
-   **パッケージの準備の費用:** 中央値の合計は 0.22 コア秒で、ファイルごとの値への影響はない。

### 2.2. 起動の内訳（AC-05）

選定のコミットで、対象のファイルごとに、そのファイルの最上位のテスト関数だけを 1 回走らせて数えた（`measure.sh spawns`）。

**数え方:**

-   **コマンドの種類:** `PATH` のラッパーが数える。親のプロセスの種類も記録する。
-   **起動元:** テストのバイナリの実行トレースで数える（`_checks/forkorigin.go`）。起動 1 回は、スタックに `syscall/forkpipe.go` の最初の `fcntl` を持つ 1 つの事象である。起動元の区分は、スタックのフレームのファイルで決める（1.3）。
    -   **共有の準備:** `internal/snapshottest` か `TestMain` のフレームがある。
    -   **ツール:** テストだけでビルドされるファイル（`_test.go` か `test` のビルドタグのファイル）でないモジュールのファイルのフレームがある。`internal/cmdrunner` は除く。
    -   **テスト:** そのほか。

| ファイル | 合格した末端の名前 | 総数（ラッパー） | 1 ケースあたり | git | bash | go | そのほか | テストのプロセスから（ラッパー） | トレースの総数 | テスト | ツール | 共有の準備 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `review_records_test.go` | 246 | 8148 | 33.1 | 8142 | 0 | 0 | 6 | 8142 | 8166 | 1061 | 5377 | 1728 |
| `decide_launcher_test.go` | 23 | 1119 | 48.7 | 419 | 34 | 21 | 645 | 244 | 212 | 212 | 0 | 0 |
| `mergemain_test.go` | 95 | 3537 | 37.2 | 3537 | 0 | 0 | 0 | 3537 | 3566 | 523 | 2915 | 128 |
| `worktree_flow_test.go` | 54 | 3997 | 74.0 | 3975 | 0 | 0 | 22 | 3975 | 4007 | 171 | 3836 | 0 |
| `coveragecompare/run_test.go` | 41 | 1728 | 42.1 | 1728 | 0 | 0 | 0 | 1653 | 1792 | 685 | 1107 | 0 |
| `fixprguard/review_test.go` | 29 | 1303 | 44.9 | 1303 | 0 | 0 | 0 | 1303 | 1291 | 651 | 640 | 0 |
| `boundary_test.go` | 5 | 304 | 60.8 | 200 | 0 | 104 | 0 | 106 | 106 | 8 | 98 | 0 |
| `fixprroute_test.go` | 69 | 1012 | 14.7 | 1012 | 0 | 0 | 0 | 1012 | 1013 | 774 | 239 | 0 |
| `gitstate_test.go` | 93 | 1244 | 13.4 | 1244 | 0 | 0 | 0 | 1244 | 1238 | 110 | 1128 | 0 |
| `cmd/fixprguard/main_test.go` | 220 | 1563 | 7.1 | 1561 | 0 | 0 | 2 | 1561 | 1557 | 166 | 1391 | 0 |
| `high_review_decision_test.go` | 44 | 1121 | 25.5 | 1121 | 0 | 0 | 0 | 1121 | 1124 | 233 | 706 | 185 |
| `deadcode_test.go` | 23 | 149 | 6.5 | 0 | 0 | 31 | 118 | 24 | 24 | 24 | 0 | 0 |
| `cross_check_state_docs_test.go` | 2 | 2981 | 1490.5 | 597 | 30 | 0 | 2354 | 64 | 64 | 64 | 0 | 0 |

**表の読み方:**

-   **1 ケースあたり:** ラッパーの総数を、合格した末端の名前の数で割った値である。
-   **共有の準備:** ケースの間で共有する準備の起動は「共有の準備」の列にあり、テストとツールの列とは別に数える（AC-08）。
-   **ツールの列の内訳:** 起動元のパッケージは次のとおりである。
    -   `review_records_test.go` と `high_review_decision_test.go`: `internal/decide`。
    -   `mergemain_test.go`: `internal/mergepr`。
    -   `fixprguard` の 4 ファイル: `internal/fixprguard`。
    -   `coveragecompare/run_test.go`・`boundary_test.go`・`fixprroute_test.go`: それぞれのパッケージ。

**数えられない起動（限界）:**

-   **絶対パスでの起動:** `/bin/bash`・`/bin/sh` などは、ラッパーに出ない。例: `internal/devscripts/bash_helpers_test.go:28`、起動スクリプトの `env -i` の後の起動。
-   **git の内部の補助:** git が自分の exec-path から起動する補助も、ラッパーに出ない。
-   **トレースの範囲:** トレースは、テストのプロセスが起動したものだけを数える。トレースの総数とラッパーの「テストのプロセスから」の差には、ラッパーを通らなかった起動（トレースが多くなる）と、次の 2 つ（ラッパーが多くなる）が入る。
-   **`TestMain` の準備:** 実行トレースは `m.Run` の中で始まるので、`TestMain` が `m.Run` の前に起動したものはトレースに出ない。例えば、`internal/fixprguard` と `cmd/fixprguard` の雛形のリポジトリの準備である。そのため、`fixprguard` の 4 ファイルの「共有の準備」の 0 は、この準備を含まない。ラッパーの数には入る。
-   **`exec` の数え方:** ラッパーは、起動ではなく `exec` ごとに 1 行を記録する。ほかのラッパーのコマンドを `exec` するプロセス（例: 起動スクリプトの `exec env -i`）は、1 回の起動で複数行になり、ラッパーの数はその分多くなる。
-   **種類と起動元の表:** 種類と起動元は別々に数えるので、両者の組の表にはならない。
-   **待たれない子孫（H-01）:** git の自動の保守のように、親が待たない子孫は CPU 時間に入らない。ラッパーでは、これがあったかどうかを確かめられない。git は自分の exec-path から保守を起動し、exec-path はラッパーより前にあるためである。`decide`・`mergepr`・`fixprguard` は、git を `-c gc.auto=0 -c maintenance.auto=false` で走らせる（`internal/cmdrunner/git.go:19-29`）ので、ツールの起動からは保守が始まらない。テストのフィクスチャの git からの保守は、数えられない起動の限界として残す。

**起動の主な呼び出し元**（`forkorigin.go -sites` で数えた。ツールの側は、起動を呼んだ関数とその呼び出し元）:

-   **`decide`（`review_records_test.go`）:** 実行は 246 回で、1 回あたり約 22 回の起動がある。
    -   `readCommitObject` 776、`(*rrState).objectType` 739、`revList` 717、`isAncestor` 652、`(*rrState).resolve12` 475。
    -   `topLevel` 260、`verifyCommit` 259、`mergeBase` 258、`loadBranch` 257、`contentless` 234、`catFileBlob` 234、`checkRegularFile` 174。
-   **`fixprguard`（`worktree_flow_test.go`）:**
    -   `gitConfig`（呼び出し元は `resolvePushTarget`）724、`enumerateChanges` 693、`scanTargets` 393、`hooksState` 332。
    -   `CheckState` の `configList` 281、`headState` 265、`checkIndexFlags` 242、`commitObject` 224。
-   **`mergepr`（`mergemain_test.go`）:** 多くの関数に散らばっていて、最大は `resolveCommit` 297・`renamedPaths` 172・`readRevision` 167 である。
-   **テストの側:**
    -   `review_records_test.go`: `gitFixture.git`（共有の準備 1680、ケース 767）、`originMainOID` 290。
    -   `fixprroute_test.go`: `repo.commit` 263、`newRepo` 192、`repo.head` 138。
-   **ビルドと外部のツール:**
    -   `decide_launcher_test.go`: CPU の 3 分の 2 以上が user で、起動スクリプトが走らせる `go build` が占める。
    -   `deadcode_test.go`: 外部の `deadcode` の解析が占める。
    -   `cross_check_state_docs_test.go`: 手順の文書のスクリプトが、ファイルごとに `shasum` と `cut` を起動する（924 回と 925 回）。

### 2.3. 目標の見込み（AC-04）

見込みは、手段ごとに減る起動の数を推定し、それにファイルごとの起動 1 回あたりの CPU（ファイルの単独の値を起動の総数で割った値。git の多いファイルで 11〜17 ミリ秒）を掛けて求めた。`decide_launcher_test.go` だけは、ビルドの実測から求めた。

| 手段 | 対象のファイル | 減る量（コア秒） | 根拠 |
|---|---|---:|---|
| 温めたキャッシュ（3.1.3） | `decide_launcher_test.go` | 約 17 | 小さい `decide` のフィクスチャを実際にビルドするケースは 8 回で、そのうち温めたキャッシュに置き換えるのは 4 回である（3.1.3）。空のキャッシュのビルド 1 回は約 6.6 コア秒、コピーしたキャッシュでは 0.47 コア秒、コピーの費用は 0.22 コア秒である。温めたキャッシュを作るビルド 1 回の分を引いた（4 × 約 5.9 − 約 6.6）。本物の `decide` のビルドは今も 1 回なので、減らない |
| 履歴を `fast-import` で作る、重複した読み取りを除く（3.1.1・3.1.2） | `review_records_test.go` | 約 27 | テストと共有の準備の 2789 回のうち、約 1700 回を減らす |
| 同上 | `fixprroute_test.go`・`coveragecompare/run_test.go`・`fixprguard/review_test.go`・`high_review_decision_test.go`・`cmd/fixprguard/main_test.go` | 約 27 | テストの側の起動の 6 割前後を減らす |
| `decide` のまとめた読み取り（3.2.1） | `review_records_test.go`・`high_review_decision_test.go` | 約 30 | 1 回の実行で正味約 7 回減る（まとめられる読み取りは 4 種類で計 2008 回。1 回の実行に batch のプロセスを 1 つ足す） |
| `fixprguard` の push 先（3.2.3） | `fixprguard` の 4 ファイル | 約 12 | `compareState` と `Baseline` の 1 回ごとに 3 回減る |
| 合計 | | 約 113 | 477.04 → 約 364（約 76.3%） |

-   **余裕:** 見込みは、目標の 75%（357.78 コア秒）を約 6.3 コア秒上回る。`mergepr` を変えないことにした（1.2 の決定 5）ためと、`mergemain_test.go` のテストの側の起動が 3.1 では減らない（3.2.2）ためである。
-   **見込みの誤差:** 誤差は、この差より大きいおそれがある。
    -   **起動 1 回あたりの CPU の偏り:** この値は、テストのプロセス自身の CPU と、重い起動（`git commit`・`go build`）を含む。減らすのは主に軽い読み取り（`cat-file`・`rev-parse`・`config --get`）なので、減る量を多く見積もっている。また、batch のプロセスと `fast-import` の CPU は引いていない。
    -   **先例:** 0127 では、設計の前の見込みが実装の際の計測で、割合で約 0.03 外れた（`docs/tasks/0127_git_fixture_test_speedup/02_architecture.md` の 1.2「実装の際に決めたこと」）。ここでは約 14 コア秒に当たる。
    -   **ぶれ:** `review_records_test.go` の値は、回の間で約 13 コア秒揺れた。
-   **確かめる時点（AC-06）:** 実装の PR（8 章）ごとに、次のように見込みを直す。
    -   **直し方:** その PR の計測（F-002）で、ファイルごとに、減った CPU と減った起動の数を測る。その比を、そのファイルの起動 1 回あたりの CPU として、残りの PR の見込みに使う。`decide` には、batch のプロセスの CPU を足す。
    -   **諮る条件:** それまでの PR の割合の積に、残りの PR の直した見込みを掛けた値が 75% を超えたら、次の PR に進む前に諮る。最後の実装の PR の前の判断は、AC-06 のとおりである。
    -   **予備の手段:** 諮るときの予備の手段は、`testsplit` の `go list` をまとめることである（約 -10 コア秒。9 章）。
-   **人の確かめ:** 人は、`mergepr` を変える前の見込み（約 74%）を見て目標を 75% にした。`mergepr` を変えないことにした後も、目標を変えずに進め、PR ごとの実測で見直すことにした（1.2 の決定 4）。PR-4 の実測（約 79.4%）を見て、目標を 80% にした（1.2.2 の決定 2）。

### 2.4. ツールごとの比べ（AC-05、H-03）

ツールごとに、2.2 の内訳を挙げて比べた。どのツールも、契約は変えない。

| ツール | ツールの起動（対象のファイルの合計） | 減らす手段 | 減る量 | 危険と費用 | 決定 |
|---|---:|---|---:|---|---|
| `decide` | 6083 | オブジェクトの読み取りを `cat-file --batch` にまとめる | 約 30 | git の出力を新しく読む（AC-21）。信頼の境界の判定のツールで、守りのテストのない箇所に先にテストを足す | 変える（内部だけ） |
| `fixprguard` | 6995 | push 先を読み済みの設定の一覧から求める | 約 12 | `internal/gitstate` が設定の値を新しく読む。例外の文を広げる。優先の順序と拒否のテストが今はない | 変える |
| `mergepr` | 2915 | 重複した読み取りを除き、同じ情報の読み取りをまとめる | 約 4（`internal/gitmerge` に移った 2 つの手段を除くと約 0.4） | 2 つの手段は、`decide` も使う予定の `internal/gitmerge` の公開の形を変える。残る blob の覚え置きは、正しさの義務に見合わない | 変えない（1.2 の決定 5） |
| `coveragecompare` | 1107 | git の読み取りをまとめる | 約 6 | ほかの開発ツール。守りの一覧と証拠の費用に見合わない | 変えない |
| `testsplit` | 98（`go list`） | `go list` を 1 回にまとめる | 約 10 | ほかの開発ツール。CI の振り分けの判定を変える | 変えない（予備） |
| `fixprroute` | 239 | blob の読み取りをまとめる | 約 1 | `decide` と `chief` が共有する。効果が小さい | 変えない |
| cross-check の状態チェックのスクリプト | 2354（`shasum`・`cut` など） | 1 回の `shasum` にまとめる | 約 6 | 手順の文書の中のスクリプトで、ほかの開発ツールに当たる | 変えない |
| `make deadcode` と外部の `deadcode` | 外部のツールの解析 | なし | - | 外部のツール | 変えない |

**重複した読み取りの調べ:** `review_records_test.go`・`mergemain_test.go`・`worktree_flow_test.go` を、git の引数と作業のディレクトリまで記録して走らせ、同じ読み取りの繰り返しを数えた。

-   **`decide`:** 同じ読み取りの繰り返しは少なかった。`rev-list` 56、`rev-parse --disambiguate` 49、`cat-file -t` 49、`diff-tree` 41、`merge-base --is-ancestor` 34 などである。
-   **`fixprguard`:** 繰り返しの多く（`ls-files --others --ignored` 331、`config --list` 286、`rev-parse --git-path hooks` 275 など）は、サブコマンドの間や、`make`・`git add`・`git commit` の前と後の読み直しで、守りである（3.5）。

### 2.5. 構成要素の置き場所

変える構成要素と、新しく足す構成要素の置き場所を示す。矢印 A → B は「A が B を呼ぶ」ことを表す。

```mermaid
flowchart TB
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    subgraph Tests["テスト"]
        FIX["各パッケージのフィクスチャ"]
        LT["decide_launcher_test.go"]
        FI["internal/fastimporttest"]
        SNAP["internal/snapshottest"]
    end

    subgraph Tools["検証の対象のツール"]
        DEC["internal/decide"]
        OB["objectBatch"]
        FG["internal/fixprguard"]
    end

    subgraph Shared["共有のパッケージ"]
        RUN["internal/cmdrunner"]
        GS["internal/gitstate"]
    end

    FIX --> FI
    FIX --> SNAP
    LT --> SNAP
    DEC --> OB
    OB --> RUN
    DEC --> RUN
    FG --> RUN
    FG --> GS

    class SNAP process
    class FIX,LT,DEC,FG,RUN,GS enhanced
    class FI,OB newpkg

    subgraph Legend["Legend"]
        L1["変えない要素"]
        L2["このタスクが変える要素"]
        L3["このタスクが足す要素"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

-   **`objectBatch`:** `internal/decide` の中に置く。`internal/cmdrunner` に足す `Start` で `git cat-file --batch` を始める（3.2.1）。
-   **`internal/gitstate`:** 設定の名前で項目を選ぶ `LastValue` を足す。`internal/fixprguard` は、その結果を push 先の求めに使う（3.2.3）。
-   **テスト:** フィクスチャは `internal/fastimporttest` で履歴を作り、共有の準備に `internal/snapshottest` を使う（3.1）。

## 3. コンポーネント設計 (Component Design)

### 3.1. テストの側

#### 3.1.1. 履歴を `git fast-import` で作る補助

-   **今の作り:** フィクスチャの多くは、ファイルを書くたびに `git add -A` と `git commit` を起動する。例: `internal/devscripts/review_records_test.go:203`（`work`）、`internal/fixprroute/test_helpers.go:231`（`commit`）。
-   **先例:** `internal/mergepr` のテストは、`git fast-import` に流れを渡して、複数のコミットを 1 回の起動で作る（`internal/mergepr/test_helpers_git.go:547-569`・`:572`）。今の補助は、普通のファイル・シンボリックリンク・削除と、印で指す 1 つの親だけを書く。シンボリックリンクと削除は、中身の文字列の印（`symlinkPrefix`・`deletedFile`）で見分けている。
-   **変更:** この補助を広げて、テストだけの新しいパッケージ `internal/fastimporttest` に移す。
    -   **使う場所:** 対象のファイルのフィクスチャの補助（`internal/devscripts`・`internal/fixprroute`・`internal/fixprguard`・`cmd/fixprguard`・`internal/coveragecompare`・`internal/mergepr`）のうち、続けて複数のコミットを作る箇所。
    -   **残す場所:** 次の 2 つは、git を起動する今の作りを残す。どの箇所を移すかは、実装計画で決める。
        -   作った後の git の状態（作業ツリー、インデックス、設定、hook）がケースの前提になる箇所。例: `git status` の結果を確かめるケース。
        -   普通の git の振る舞いを前提の検査が確かめる箇所（付録 C）。
    -   **置き場所:** テストの補助の規約（`docs/dev/conventions/test_organization.md`）は、パッケージをまたぐ補助を、そのパッケージの `testutil/` に置くとする。この補助は 1 つのパッケージに属さないので、先例の `internal/snapshottest` と同じく、`internal/` の直下に置く。
    -   **ファイルの属性:** パッケージは `test` のビルドタグのファイルだけを持つ。製品のコードは依らない。`docs/dev/conventions/package_reference.md` に行を足す。

```go
// EntryKind is the kind of one path entry. The zero value is invalid, so an
// entry whose kind was not set is rejected.
type EntryKind int

const (
	Regular EntryKind = iota + 1 // mode 100644; Content is the file's bytes
	Symlink                      // mode 120000; Content is the target
	Delete                       // removes Path; Content must be empty
)

// Entry is one path change of a commit.
type Entry struct {
	Path    string
	Kind    EntryKind
	Content []byte
}

// Parent names one parent: a mark of the same stream, or the full object
// ID of a commit already in the repository. Exactly one is set.
type Parent struct {
	Mark int
	OID  string
}

// Commit is one commit of a fast-import stream. Mark 0 writes no mark.
// Parents lists the first parent first. When it is empty, Write writes a
// reset of Ref before the commit, so the commit is a root commit even when
// the stream has already written Ref.
// Message is written byte for byte. Author and Committer are
// "Name <email>" and are written as given, so each package keeps its
// identity.
type Commit struct {
	Ref       string
	Mark      int
	Parents   []Parent
	Author    string
	Committer string
	Message   []byte
	Time      int64
	Entries   []Entry
}

// Write appends c to buf as git fast-import commands. It returns an error
// for an entry of the zero kind, a parent with both or neither field set,
// or a path fast-import cannot carry.
func Write(buf *bytes.Buffer, c Commit) error
```

-   **種類:** 種類は、使う箇所のあるものだけを置く。実行の権限やサブモジュールは、今の対象のフィクスチャに使う箇所がない。要る箇所が出たときに足す。
-   **書き方の限り:** `git add -A` と違い、流れは `.gitignore` に当たるパスも書き、改行の変換やフィルタを通さずにバイトのまま書く。これはパッケージの限りとして文書に書く。今の `Setup` の注記（`internal/mergepr/test_helpers_git.go:540-543`）と同じである。
-   **同じであることの確かめ:** パッケージのテストに、流れで作ったコミットと、`git add`・`git commit` で作ったコミットを比べるテストを 1 つ置く。比べるのは、木・親・メッセージである。対象の種類（普通のファイル、シンボリックリンク、削除、マージ、既存のコミットを親にするもの、同じ流れで書いた ref に書く根のコミット）を 1 つずつ含める。`internal/mergepr` の `setup_matches_legacy`（`internal/mergepr/takein_snapshot_test.go:214`）は、`Setup` の全体の確かめとして残す。

#### 3.1.2. 重複した読み取りを除く

-   **`originMainOID`:** `internal/devscripts/gitfixture_helpers_test.go:202` の `originMainOID` は、`decide` を走らせるたびに `git rev-parse` を起動する（`review_records_test.go` で 290 回）。
-   **HEAD:** `rrFixture.head`（`review_records_test.go:196`）も同じである。
-   **変更:** フィクスチャの値を覚える。
    -   **覚える時:** `refs/remotes/origin/main` か HEAD を書く名前のついたメソッド（例: `mainMerge`）が、書いた値を覚える。
    -   **捨てる時:** それ以外の、git を起動するフィクスチャのメソッド（汎用の `git` を含む）は、呼ばれるたびに覚えた値を捨てる。捨てた後は、今と同じく `git rev-parse` で読む。汎用の `git` で `update-ref` しても、覚えた値は残らない。
    -   **共有の準備のコピー:** 共有の準備を作るときに `refs/remotes/origin/main` と HEAD の値も記録し、コピーで始めるフィクスチャの覚えた値をその値で始める。共有の準備のケースは、ケースの中で名前のついたメソッドを呼ばずに `decide` を走らせるので、こうしないと覚え置きが当たらない。コピーは準備とバイトの単位で同じなので、記録した値は正しい（2026-12-05、人の判断）。
    -   **フィクスチャの外の起動:** フィクスチャを通らずに git を起動するテストのコードは、実装計画で洗い出し、フィクスチャを通すか、値を捨てる。読むだけの補助（`originMainOID`・`tryRevCommit`）は、覚えた値から読む。

#### 3.1.3. `decide_launcher_test.go` の温めたキャッシュ

**今の作り:** 各ケースは、自分の `TMPDIR` で起動スクリプト（`.claude/commands/_lib/decide-launcher.sh`）を走らせる。起動スクリプトは、`${TMPDIR}/decide-launcher-cache-<uid>/<実行の ID>` を実行ごとのビルドキャッシュにする（同 `:245-256`）。そのため、どのケースも空のキャッシュでビルドする。

**変更:** 共有の準備として、温めたキャッシュを作り、ケースにコピーする。

-   **作るもの:** 小さい `decide` のフィクスチャについて、起動スクリプトを 1 回走らせた後の実行ごとのキャッシュのディレクトリを、`internal/snapshottest` の共有の状態にする。本物の `decide` をビルドするのは `TestDecideLauncherRealDecide` だけで、そのケースは 1 回ビルドした後の 2 回めと 3 回めの実行で同じキャッシュを使う。そのため、本物の `decide` の温めたキャッシュは作らない。
-   **作る実行の確かめ:** キャッシュを作る実行は、空のキャッシュでのビルドである。この実行で、温めたキャッシュでは確かめられなくなるビルドの性質を確かめる。
    -   **性質:** 終了コードが 0 であること、作業ツリーと `PATH` に書かないこと。
    -   **条件:** 作業ツリーと `PATH` に書かないことを確かめる今のケース（`TestDecideLauncherNoWorktreeOrPathWrite`）と同じ条件で走らせる。ただし、フィクスチャのタグは、温めたキャッシュを使うどのケースとも違うものにする。同じタグでは、ケースのビルドが何も足さず、前提の検査に通らない。標準ライブラリだけであることは、ビルドではなく、`TestDecideLauncherOfflineAndStdlibOnly` の依存の確かめ（`go list`）が見る。このケースは変えない。
    -   **失敗の扱い:** 作る実行は skip しない。`internal/snapshottest` は作る実行の skip を、それに依るケースに伝える。そのため、作る実行が skip すると、依るケースがすべて skip し、計測の値だけが下がる。作れないときは失敗にする。
-   **コピー先:** 温めたキャッシュを使うケースは、ケースの `TMPDIR` のキャッシュの根に、ケースが渡す実行の ID の名前でコピーを置く。起動スクリプトは、キャッシュの根と実行のディレクトリが本人だけ書けることを確かめる（同 `:249`・`:260`）。`os.CopyFS` はディレクトリをこの権限で作らないので、コピーした後に権限を本人だけにする。
-   **空のキャッシュのまま残すケース:** 次の 3 つの性質のどれかを確かめるケースである。
    -   キャッシュのディレクトリの作り・中身・共有・掃除。
    -   呼び出し元の `GOCACHE` を使わないこと。
    -   ビルドそのものの出力。

    一覧は実装計画で決める。今の関数のうち当たるのは、次のサブテストである。
    -   `TestDecideLauncherEnvAndCacheIsolation` のキャッシュの共有・根の確かめ・24 時間の掃除・相対の `TMPDIR` の受け付け。
    -   `TestDecideLauncherExitCodes` のビルドの失敗。
    -   `TestDecideLauncherBash32` の `/bin/bash`（bash 3.2）のサブテスト。コピーを置くと、キャッシュの根と実行のディレクトリが先にできてしまい、起動スクリプトが bash 3.2 でそれらを作る経路を通らなくなるためである（AC-14）。`PATH` の bash のサブテストは温めたキャッシュを使う。`PATH` の bash で作る経路は、空のキャッシュのまま残すほかのケースが通る。
-   **起動スクリプトとの関係:** 起動スクリプトは変えない。キャッシュの隔離（ADR-0014 の決定 1 の、実行ごとのキャッシュ）は、本番の振る舞いとしてそのまま残る。テストは、自分の `TMPDIR` に、自分が作ったキャッシュを置くだけである。
-   **前提の検査（AC-13）:** コピーが使われずに空のキャッシュでビルドしても、ケースは通ってしまい、費用だけが戻る。これを見逃さないために、温めたキャッシュを使うケースは次を確かめる。
    -   **数える場所:** 起動スクリプトがそのケースで使う実行のディレクトリ（ケースの `TMPDIR` と、ケースが渡す実行の ID から求める）。ビルドの前に、そこにコピーがあり、キャッシュの項目の数が温めたキャッシュの数と同じことを確かめる。ほかの実行のディレクトリができていないことも確かめる。コピーを違う場所に置いたまま、見ていない場所で空のキャッシュからビルドされても通る、ということを防ぐためである。
    -   **数えるもの:** ケースの最初の起動スクリプトの呼び出しのビルドの後に、その実行のディレクトリのキャッシュの項目のディレクトリ（2 桁の 16 進数の名前）の下で増えたファイルの数。同じ実行の ID で続けて呼ぶ 2 回め以降（例: `TestDecideLauncherExitCodes`）は、何も足さないので数えない。
    -   **条件:** その数が、キャッシュを作る空のキャッシュでのビルドが足した数（数百）の 1 割に満たず、かつ 1 以上であること。
    -   **0 を求めない理由:** 小さい `decide` のフィクスチャは、ケースごとに違うタグを中身に持つ（例: `tag=bash32-v1`、`internal/devscripts/decide_launcher_test.go:1029`）。そのため、温めたキャッシュでも本体のパッケージだけはビルドし直す。

#### 3.1.4. 共有の準備の失敗と隔離（H-04）

-   **使う仕組み:** 準備を共有する箇所は、どれも `internal/snapshottest` を使う。新しい共有の仕組みは作らない。この仕組みは、準備の失敗と skip を、それに依るケースに伝える（`internal/snapshottest/snapshot.go:161`）。
-   **ケースの隔離:** 共有の状態をコピーした後も、ケースは自分の `HOME`・`TMPDIR` を持つ（`internal/devscripts/gitfixture_helpers_test.go:79-85`）。

### 3.2. ツールの側

どのツールでも、次の 3 つを守る。

-   **変えるのは読み取りだけ:** 書き込み（コミット、ref、インデックス、作業ツリー、記録のファイル）とネットワークに触れるコマンドの経路は変えない。
-   **最適化と振る舞いの変更を分ける:** 最適化は、それを促した振る舞いの変更とは別のコミットにする（`CLAUDE.md` の「Performance」）。正しさの義務を足すときは、義務をコミットのメッセージに書き、義務を壊すと失敗するテストを置く（AC-17）。
-   **守りのテストを先に足す:** 変える関数の守り（3.5）のうち、それを取り除くと失敗するテストがないものは、ツールを変える前に、テストだけを変えるコミットでテストを足す（AC-20）。

#### 3.2.1. `decide`: オブジェクトの読み取りをまとめる

**まとめた読み取りの対象:** 次の 5 つの関数の読み取り（今のコマンドでは 4 種類）を、1 つの `git cat-file --batch` のプロセスで答える。

| 今の読み取り | 今のコマンド | まとめた後の問い | 答えの扱い |
|---|---|---|---|
| `gitClient.readCommitObject`（`internal/decide/git.go:204`） | `cat-file commit <id>` | `<id>` | 種類が `commit` の答えだけを受け付ける。ほかの種類・`missing`・`ambiguous` は `errGit` |
| `(*rrState).objectType`（`internal/decide/review_records.go:657`） | `cat-file -t <name>` | `<name>` | 種類を返す。`missing`・`ambiguous` は `errGit` |
| `gitClient.verifyCommit`（`internal/decide/git.go:126`） | `rev-parse --verify --quiet <spec>^{commit}` | `<spec>^{commit}` | 見つかればその ID。`missing`・`ambiguous` は、今のどの失敗とも同じく `errGit`（同 `:126-136`） |
| `resolveShortCommit`（`internal/decide/high_review.go:433`） | 同上 | 同上 | 見つかればその ID。`missing`・`ambiguous` は、今の終了コード 1 と同じく「見つからない」（同 `:427-446`） |
| `gitClient.catFileBlob`（`internal/decide/git.go:178`） | `cat-file blob <rev>:<path>` | `<rev>:<path>` | 種類が `blob` の答えだけを受け付ける。ほかの種類・`missing`・`ambiguous` は `errGit` |

-   **今と同じ答え:** どの行も、同じ入力に今のコマンドと同じ結果を返すことを求める。これは、今の読み取りとの比べで確かめる（3.4.5）。ただし、下の「batch に送らない問い」は除く。
    -   **部分クローンの欠けた blob:** 今は終了コード 128 で `errGit` になる。まとめた後は `missing` で答えが返り、表のとおり `errGit` になる。
    -   **`readCommitObject` の問い:** 今の `cat-file commit` は、タグの ID を渡されると、タグを剥がしてコミットを読む。まとめた後は、種類が `tag` の答えを `errGit` にするので、タグの ID のときだけ結果が変わる。そこで、この設計は、`readCommitObject` にコミットであると確かめた ID だけを渡すことを求める。呼び出し元（`internal/decide/git.go:190`・`internal/decide/review_records.go:670`）がこれを満たすことは、実装計画で確かめる。
-   **答えと問いの対応:** `<id>` を問う読み取り（`readCommitObject`・`objectType` のうち ID で問うもの）は、答えの ID が問いの ID と同じことを確かめる。違えば `errGit` にする。
-   **batch に送らない問い:** 改行（LF）・CR・NUL を含む問い、`-` で始まる問い、空の問いは、batch に送らず、git に問わずに `errGit` にする。batch は壊れたとして扱わず、以後の読み取りは続けられる。
    -   **理由:** batch は、これらを今のコマンドと違って読む。git は batch の問いを行で読み、行の末の CR を落とす。また、batch は `-` で始まる名前を名前として読むが、今のコマンドはそれをオプションとして拒む。
    -   **届く入力:** 5 つの読み取りのうち、このような問いになりうるのは 2 つの引数だけである。
        -   **high-review の BASE（`verifyCommit`）:** 手順が渡すのは `git merge-base` の出力の 40 桁の ID である（`.claude/commands/_lib/high-review.md`）。
        -   **計画のパス（`catFileBlob`）:** `isPlanPath`（`internal/decide/high_review.go:474`）は LF か CR を含むディレクトリの名前も受け付けるが、タスクのディレクトリの名前の形（`internal/tasknaming`）は改行を含まない。
        -   ほかの問いは、40 桁の ID（`rev-list` などの出力か、引数を 40 桁と確かめたもの）、記録の行の 12 桁の ID、定数のパス、タスクのディレクトリの名前の形を確かめたパスだけから作られる。
    -   **今と変わる出力:** `-` で始まる名前と空の名前は、今のコマンドでも失敗するので変わらない。LF か CR を含む名前とパスは、今のコマンドなら読めることがあるが、まとめた後は `errGit` になる。どのサブコマンドでも `errGit` は安全側の判定である（high-review では `RUN`）。
    -   **採らなかった案:**
        -   これらの問いを今のコマンドで読む案（2026-12-09 までの設計）。同じ読み取りを 2 つの経路で実装し、2 つが同じ答えを返す義務を負う。一方の経路は実際の手順からは通らないので、傷んでも気づきにくい。
        -   `-z` などで batch の問いと答えの区切りを変える案。まれな入力のために、答えの読み方が増える。
-   **使うオプション:** `--batch` だけを使い、`--buffer`・`-z`・`-Z`・`--follow-symlinks` は使わない。`--buffer` を付けないので、git は答えごとに出力を流す。問いを 1 つ送って答えを 1 つ読む作りは、これに依る。種類だけを問う読み取りも中身を読むが、読むオブジェクトは小さいので、`--batch-check` との使い分けはしない。

**まとめない読み取り:**

-   **`checkRegularFile`:** モードを読む。`ls-tree` が重複するエントリを拒むので、`cat-file` では同じに読めない。
-   **`resolve12` の `--disambiguate`:** ref の名前の解き方と、タグの扱いが違う。
-   **そのほか:** `revList`・`isAncestor`・`mergeBase`・`topLevel`・`diff-tree`。

ただし、`resolve12` と `isAncestor` の答えは、1 回の実行の中で覚える。新しい読み取りは足さない。

-   **`isAncestor`:** 答えは 2 つのコミットの ID だけで決まる（replace ref と graft を無視するので、ID が同じなら履歴も同じ）。
-   **`resolve12`:** 答えは、`loadBranch` が 1 回だけ読んだ ref の一覧（`internal/decide/review_records.go:625-632`）と、オブジェクトの集まりに依る。今は同じ実行の中の 2 回の問いが、間にオブジェクトが増えると違う答えを返しうる。覚えると、同じ実行の中では同じ答えになる。
-   **正しさの義務:** 鍵は問いの全体にする。失敗した答えは覚えない。これを壊すと失敗するテストを置く（AC-17）。

**batch のプロセスの持ち主と寿命:**

-   **持ち主:** batch は、下の「閉じる時」の関数が作り、`defer` で閉じる。作った batch を、まとめた読み取りを呼ぶ `gitClient` を作る関数に渡す。こうすると、その関数がエラーで返っても、batch は閉じられる。
    -   `review-records` では `loadBranch`（`internal/decide/review_records.go:605-611`）の作業ツリーの根の client に渡す。`loadBranch` は、`verifyCommit` で batch のプロセスを始めた後にもエラーで返りうる（同 `:618-638`）。
    -   `high-review` では `initHighReviewGit`（`internal/decide/high_review.go:150-155`）の同じ client に渡す。
    -   `adr-candidates` では、`verifyCommit` を呼ぶ client（`internal/decide/adr_candidates.go:110`）に渡す。

    作業ツリーの根を探すだけの client（`probe`）と、`GIT_ATTR_SOURCE` を足した client（`internal/decide/adr_candidates.go:177`）は、まとめた読み取りを呼ばないので batch を持たない。1 回の実行で、batch は client ごとに高々 1 つである。
-   **共有:** `gitClient` は値で渡される（例: `resolveShortCommit(ctx, g gitClient, …)`）。batch はポインタで持ち、写した client も同じ batch を使う。プロセスは最初の読み取りで 1 回だけ始める。
-   **閉じる時:** 次の関数が batch を作り、結果を返す前に閉じる。どれも、batch の読み取りをすべて終えた後に結果を返す関数である。エラーで返るときも閉じる。閉じるとは、入力を閉じて、プロセスの終わりを待つことである。
    -   `review-records` では、モードの関数（`rrCoverage`・`rrUnreviewed`・`rrCrossCheck`・`rrReviewRange`）。`loadBranch` を直に呼ぶか、`judgeCrossCheck`（`internal/decide/review_records.go:1306`）を通して呼ぶ。`judgeCrossCheck` は閉じない。`rrReviewRange` が `judgeCrossCheck` の後にも読むためである。
    -   `high-review` では、`initHighReviewGit` を呼ぶ `evalHighReview`（`internal/decide/high_review.go:108-120`）。
    -   `adr-candidates` では、client を作る `evalADRCandidates`（`internal/decide/adr_candidates.go:105`）。この関数は、後で client を別の client に置き換える（同 `:114`）ので、batch は client とは別に持って閉じる。`adr-candidates` の読み取りは `verifyCommit` の 1 回だけで、起動は減らない。読み取りの経路を 1 つにするために batch を通す。

    結果を標準出力に書くのは、これらの関数より外の関数（例: `runReviewRecords`、`internal/decide/review_records.go:360-373`）である。そのため、閉じたときの失敗は、出力の前に、いつもの失敗の経路（安全な側の出力）に進む。
-   **失敗の順位:** 評価がすでに失敗を返そうとしているときは、その失敗を返す。閉じたときの失敗は、ほかに失敗がないときだけ `errGit` として返す。
-   **壊れた状態:** 受け付ける形にない答えを一度でも読んだら、batch を壊れたとして扱う。入力への書き込みか出力の読み取りが失敗したときも同じである。以後の読み取りは、プロセスに問わずに `errGit` を返す。答えと問いの対応がずれたまま読み続けないためである。壊れた batch を閉じるときは、入力を閉じて待つのではなく、プロセスを止めてから待つ（`Kill`）。読み残した出力で git が書き込みを待ち、終わらないことを防ぐためである。
-   **起動の仕組み:** `internal/cmdrunner` に足す関数で始める（1.2 の設計で決めたもの）。
    -   **`Options`:** 今の `gitClient` の `Options`（`internal/decide/git.go:70-77`）は、作業のディレクトリと環境だけを決め、プロセスのグループを使わず、出力に上限を置かない。batch のプロセスには、次を足す。
        -   **`ProcessGroup`:** 有効にする。context が終わったとき、プロセスのグループごと止める。
        -   **`GroupStopGrace`:** 止める合図（SIGTERM）から強く止める（SIGKILL）までの猶予を置く。値は実装計画で決める。
        -   **標準エラーの扱い:** 読み続け、初めの 64 KiB だけを失敗の理由のために残す。上限を超えても失敗にしない。git は、木を指す `^{commit}` やあいまいな短い名前の問いに、終了コード 0 のまま標準エラーへ 1 行（100 バイト前後）を書く。今の `decide` は 1 回の起動ごとに上限を置かない（`internal/decide/git.go:70-77`）ので、このような問いの多い実行でも失敗しない。上限を超えて失敗にすると、その実行が `errGit` に変わる。標準出力（答え）には上限を置かない。
        -   **`WaitDelay`:** 置く。止めた後に、パイプを受け継いだ子孫が残っても、待ちを有限にする（`docs/dev/conventions/requirements_process.md` の 1 章の「External-process output capture」）。値は実装計画で決める。
    -   **引数と環境:** 今の `gitClient` と同じ引数と環境（`buildArgs`、`internal/decide/git.go:81`、と `gitEnv`）で始めるので、`--no-replace-objects` と `-c` の設定、`GIT_NO_REPLACE_OBJECTS=1`・`GIT_GRAFT_FILE=/dev/null`・`GIT_NO_LAZY_FETCH=1`・`GIT_ALLOW_PROTOCOL=` は、そのまま当たる。

```go
// Stream is a child process whose standard input and output stay open
// across requests. Its standard error is read while it runs, so a child
// that writes warnings never blocks; the first Options.MaxOutput bytes are
// kept for the error a nonzero exit returns, and the rest is discarded
// without an error.
type Stream interface {
	// Write sends bytes to the child's standard input. It returns an error
	// once the context given to Start is done.
	Write(p []byte) (int, error)
	// Read reads the child's standard output. It returns an error once
	// the context given to Start is done.
	Read(p []byte) (int, error)
	// Close closes the standard input, discards what is left of the
	// standard output, and waits for the child. A nonzero exit is an
	// *ExitError.
	Close() error
	// Kill stops the child (its process group when Options.ProcessGroup
	// is set) and waits for it.
	Kill() error
}

// Start starts name with args under opts and returns it with its standard
// input and output open. When ctx is done the child (its process group
// when opts.ProcessGroup is set) is stopped, a blocked Read or Write
// returns, and the wait for the pipes is bounded by opts.WaitDelay.
func Start(ctx context.Context, opts Options, name string, args ...string) (Stream, error)
```

```go
// batchKind is the kind of one cat-file --batch answer. The zero value is
// invalid.
type batchKind int

const (
	batchFound batchKind = iota + 1
	batchMissing
	batchAmbiguous
)

// batchResult is one answer of git cat-file --batch.
type batchResult struct {
	kind    batchKind
	id      string // set when kind is batchFound
	objType string // set when kind is batchFound
	content []byte // set when kind is batchFound
}

// objectBatch answers the object reads of one gitClient through one
// git cat-file --batch process.
type objectBatch interface {
	read(query string) (batchResult, error)
	close() error
}
```

-   **context:** プロセスは、batch を作る関数が受け取った context で始める。読み取りは、その context でだけ止まる。context が終わったら、読み取りは `errGit` を返し、batch は壊れたとして扱う。今の `decide` の、取り消された context では安全な側に失敗する振る舞い（`internal/decide/high_review.go:427-432` の注記）を保つ。

**出力の受け付ける形（AC-21）:**

| 項目 | 定め |
|---|---|
| 見つかった答え | 1 行目は `<40 桁の小文字の 16 進数> SP <種類> SP <10 進の大きさ> LF`。種類は `commit`・`tree`・`blob`・`tag` のどれか。続いて大きさのとおりのバイトと、LF が 1 つ |
| 見つからない答え | `<問い> SP missing LF`。問いは送ったものとバイトで同じ |
| あいまいな答え | `<問い> SP ambiguous LF`。同上 |
| 拒否する出力 | 上のどれでもない行。大きさが 10 進でないもの、先頭の 0 のある大きさ、途中で終わった中身、中身の後に LF がないもの、問いと違う問いへの答え、答えの前の EOF。どれも直さず、`errGit` にして batch を壊れたとして扱う |
| 大きさの上限 | 1 行目は、問いの長さに 64 バイトを足した長さまで読む。中身には上限を置かない。今の `decide` は git の出力に上限を置いていない（`internal/decide/git.go:75`）ので、それを保つ |
| 標準エラー | 読み捨てずに上限つきで読み、失敗のときの理由に使う。中身で振る舞いを選ばない |
| 読む部分 | 1 行目の 3 つの欄と中身。中身は、今の読み取りと同じ関数が読む |

**例外の文:** `CLAUDE.md` の「Declare, don't infer」の、判定のツールの例外（`internal/decide`）は、読む git の出力に `cat-file` を挙げている。実装の PR で、`cat-file --batch` の答えの形を読むことと、git に渡す名前を batch に送れるかどうか（上の「batch に送らない問い」）を名前の中身で決めることを、その文に足す（AC-21 の 3 つめ）。

**正しさの義務（AC-17）:** 次の 3 つをコミットのメッセージに書き、壊すと失敗するテストを置く。

-   **同じ答え:** まとめた読み取りは、まとめる前の読み取りと同じ答えを返す。`internal/decide` に、選んだ入力（表の答えの種類ごと）で、まとめた読み取りの答えと git のコマンドを直に走らせた答えを比べるテストを置いて固定する。3.4.5 は、テスト全体の読み取りで一度だけ広く確かめるものである。 入力には、LF か CR を含むパスと、`-` で始まる名前も含める。
-   **答えの対応:** 問いと答えを 1 対 1 で、送った順に対応させる。
-   **覚えた答え:** `resolve12` と `isAncestor` の覚えた答えは、鍵の全体で引き、失敗を覚えない。

**守り:** 3.5.1 の一覧である。

#### 3.2.2. `mergepr`: 変えない

`mergepr` は変えない（1.2 の決定 5）。

-   **理由:** 初めの設計は、3 つの手段（名前の変わったパスの集まりを 1 回だけ求めて渡す、両側で変わったパスを `diff-tree -M` の出力から求める、blob を 1 回の実行の中で覚える）を採っていた。前の 2 つが読み取る関数は、選定のコミットの後に共有のパッケージ `internal/gitmerge` へ移った（`internal/gitmerge/gitmerge.go:306`・`:341`、`a32f43c0`）。0151 の PR-4 では `decide` も使う予定なので、2 つの手段は `mergepr` の内部で閉じなくなった。残る blob の覚え置きで減る起動は、約 0.4 コア秒にとどまる。
-   **`mergemain_test.go`:** 対象のテストとして残る。`Setup` はすでに `fast-import` を使い、残るテストの側の起動は 1 回ずつの読み取りと操作なので、3.1 では `Setup` を `internal/fastimporttest` に移すだけで、起動は減らない。

#### 3.2.3. `fixprguard`: push 先を読み済みの設定の一覧から求める

**今の作り:** `resolvePushTarget`（`internal/fixprguard/gitstate.go:492`）は、`branch.<b>.pushRemote`・`remote.pushDefault`・`branch.<b>.remote` を、`gitConfig`（同 `:277`）で 1 つずつ `git config --get` で読む。同じ実行の少し前に、`CheckState`（同 `:372`）か `Baseline`（同 `:562`）が `git config --list --show-origin -z` を読み、基準と比べている（同 `:312`・`:571`）。`compareState`（同 `:740`）では、`CheckState` と `resolvePushTarget` の間に、読み取り（インデックスの印と HEAD）しかない。

**変更:**

-   **一覧から求める:** 基準と比べた一覧の解析した項目を、同じ実行の `resolvePushTarget` に渡す。`resolvePushTarget` は、項目と枝の名前から push 先を求める関数にする。`gitConfig` は、ほかに呼び出し元がないので消す。
-   **項目の渡し方:** 公開の `CheckState` の形は変えない。一覧を比べる内部の関数が、解析した項目も返すようにし、`compareState` と `Baseline` はそれを使う。
-   **名前で項目を選ぶ場所:** 設定の名前で項目を選び、`git config --get` と同じく最後の値を返す関数は、`internal/gitstate` に置く。git の出力の読み方は `internal/gitstate` の責務で、`fixprguard` は宣言された結果だけを使うためである。`fixprguard` に残すのは、3 つの名前の優先の順序と、remote の名前の拒否（`internal/fixprguard/gitstate.go:508`）である。

```go
// ConfigKey names one setting as git lists it. HasSubsection tells
// remote.pushdefault (false) from remote..pushdefault (true, with an
// empty Subsection).
type ConfigKey struct {
	Section       string // lower-case
	Subsection    string // compared byte for byte
	HasSubsection bool
	Variable      string // lower-case
}

// LastValue returns what git config --get would for key: the value of
// the last item named key. found is false when no item has the name;
// hasValue is false when the last such item was listed without a value.
func LastValue(items []ConfigItem, key ConfigKey) (value []byte, hasValue, found bool)
```

-   **今と同じに読む規則（正しさの義務）:** 最後の値が値なしか空なら、今と同じく次の名前へ進む。節と変数の名前は、git が小文字で出すので、小文字のバイトで比べる。サブセクションは、枝の名前とバイトで比べ、サブセクションのない名前とある名前（空のサブセクションを含む）を区別する。一覧に載るのは、`--get` と同じ引数と環境で git が読む設定ファイル（include・includeIf の先を含む）の項目である。
-   **本物の git と比べるテスト:** 次の場合に、`LastValue` と優先の順序の結果が、本物の `git config --get` の結果と同じことを確かめる。
    -   同じ名前の項目が複数ある場合。
    -   名前の大文字と小文字。
    -   値のない項目と、空の値。
    -   include と `includeIf "onbranch:"`。
    -   空のサブセクション（`[remote ""] pushDefault = x`）。
    -   古い書き方の `[branch.Foo]`（git は `branch.foo` として出す）。
    -   `.` を含む枝の名前。

**出力の受け付ける形（AC-21）:** `config --list --show-origin -z` の項目の値を、新しく読む。

| 項目 | 定め |
|---|---|
| 受け付ける項目 | 今の `ParseConfigList` が受け付ける形（`internal/gitstate/configlist.go:63`）。値のある項目は、名前の後に LF と値が続き、NUL で終わる。値のない項目は、名前の後が NUL である |
| 拒否する項目 | 今と同じ。形にない一覧は、今の `configListDigest` と同じく `ErrGitFailed`（`internal/fixprguard/configlist.go:26`） |
| 大きさの上限 | 今の `configList` の起動の上限をそのまま使う |
| 読む部分 | 3 つの名前（`branch.<b>.pushremote`・`remote.pushdefault`・`branch.<b>.remote`）の項目の値。値はバイトのまま読み、直さない。ほかの項目の値は読まない |

**例外の文と、ほかの決定との関係:**

-   **例外の文:** `CLAUDE.md` の「Declare, don't infer」の `internal/gitstate` の例外は、今は「節 `branch` とサブセクションだけを読む」と書く。実装の PR で、`LastValue` が設定の名前の 3 つの部分と値を読むことを足す（AC-21 の 3 つめ）。`fixprguard` の例外の文は変えない。`fixprguard` は、`LastValue` の宣言された結果だけを使うためである。
-   **注記の更新:** 値を読まないと書く今の注記（`internal/gitstate/configlist.go:30-33`、`internal/fixprguard/configlist.go:22-25`）も、同じ PR で直す。
-   **読む一覧:** remote の名前は、基準と比べ終えた一覧から読む。比べた後に書かれた設定で remote の名前が変わりうる時間は短くなる。ただし、`ls-remote` と `push` の git は、今と同じく、その時点の設定から remote の URL などを読む。
-   **`ls-remote`:** 呼ぶ場所と呼び方は変えない（決定 7 の、ネットワークのコマンド）。

### 3.3. 変えないもの

-   **製品のコード:** 変えない（要件書 2.3）。
-   **起動スクリプト:** `.claude/commands/_lib/decide-launcher.sh` は変えない（AC-19）。
-   **`decide` のテスト:** 契約を確かめるテストの期待する出力と終了コードは変えない（AC-19）。例外は、AC-19 の例外（`git cat-file --batch` に送れない名前とパス）に当たる期待だけで、その変化は AC-17 でも契約の変更としない（要件書の「PR のレビューの際に決めたこと（2026-12-10）」）。
-   **並列の度合い:** すべての `t.Parallel()` の呼び出しは残す（AC-16）。
-   **テストの選び方:** Makefile のテストのターゲットと `.github/workflows/` のテストの手順は変えない（AC-16）。
-   **変えないツール:** 2.4 で「変えない」としたツールと、`cross_check_state_docs_test.go`・`deadcode_test.go`・`boundary_test.go` は変えない。これらのファイルは、対象のテストとして計測には入る。

### 3.4. 計測と確かめの一時スクリプト

一時スクリプトは、すべて `docs/tasks/0141_test_spawn_reduction/_checks/` に置く（3.4.5 は一時スクリプトではない）。要件書と `docs/dev/conventions/requirements_process.md` の「Temporary scripts (`_checks/`)」の必須の性質を満たし、大きさは変更に見合うものにする（ADR-0056）。

-   **必須の性質（4 つ）:** 目的のものを検出する、正常なときに検出しない、異常なときにフェイルクローズする、呼び出し元を汚さない。

どのスクリプトも、このタスクの計測の機械で、人の手元の作業ツリーで走らせる。CI では走らせない。

#### 3.4.1. 計測の手順（`measure.sh`・`listtests.go`・`forkorigin.go`、H-01・H-02）

すでにあるもの（この PR に入れた）:

-   **`overall`・`files`・`select`:** 2.1 の計測と選定である。
-   **`spawns`:** 2.2 の起動の内訳である。ラッパーは、`PATH` のすべての実行ファイルの名前に置く。
-   **`funcs`:** 最上位のテスト関数ごとの CPU を 1 回だけ測る。設計の参考で、F-002 の計測ではない。

どのサブコマンドも、作業ツリーがきれいなことを前と後で確かめる。計測の出力は作業ツリーの外に置く。読めない値は `measure: FAIL` で止まり、測っていない値を出さない。

実装計画で足すもの:

-   **F-002 の計測:** 走らせる関数の一覧を受け取り、BASE と AFTER のそれぞれで、対象のファイルごとに 3 回ずつ測る。中央値と PR の割合を出す。
    -   **関数の一覧:** そのコミットの対象のファイルの最上位のテスト関数から、このタスクの外の PR が選定のコミットの後に足した関数を除いたものである（要件書 F-002）。
    -   **BASE と AFTER:** 作業ツリーで交互に取り出して測る。git の worktree は作らない。
    -   **バイナリと一覧はコミットごと:** 今の `measure.sh` は、パッケージごとのバイナリがすでにあればビルドしない。BASE と AFTER を交互に取り出すと、もう一方のコミットのバイナリで測りうる。F-002 の計測では、バイナリと関数の一覧をコミットの ID ごとに分けて置き、取り出したコミットとバイナリのコミットが違えば止まる。
    -   **合格の確かめ:** 選んだ関数のどれかが、BASE か AFTER で `pass` 以外で終われば止まる。F-002 は、すべて走って合格した関数を測る（要件書 F-002）。skip した関数の値を、減った CPU として読まないためでもある。
-   **AC-08 の起動の内訳:** `spawns` を同じ関数の一覧で走らせる。

実装計画で直すもの（人の判断、2026-12-04）:

-   **直す欠け:** PR のレビュー（Gemini）で、次の欠けが見つかった。記録した値は、どのファイルもちょうど 3 回分で、これらの欠けの影響を受けていない。
    -   `overall`・`files`・`funcs` は、同じ出力先で走らせ直すと、前の行を残したまま行を足す。そのため、中央値に古い値が混ざりうる。
    -   `select` は、値の欄が数であることを確かめない。
    -   `spawns` の末端の名前は、`pass` の事象の名前だけから求める。要件書の用語集は、`pass`・`skip`・`fail` のどの事象の名前も含めて定めている。
    -   `forkorigin.go` は、入力にトレースの事象が 1 つもないときも、0 を出して通る。
-   **直す時点:** 実装計画で、F-002 の計測を足すときに、これらも直す。直した版で、選定のコミットの `overall`・`files`・`spawns` を走らせ直し、2.1〜2.3 の値を確かめ直す。2.1 の、前の版のスクリプトで測った値も、ここで直した版の値に置き換わる（`requirements_process.md` の「Rewriting」）。

#### 3.4.2. 名前の集まりの比べ（AC-10）

BASE と AFTER の `go test -tags test -race -count=1 -json` の出力から、名前の集まりを比べる。

-   **集める名前:** `pass` の事象と `skip` の事象の `Package` と `Test` の組を、別々の集まりに集める。
-   **実行ごとの ID:** `-g` と 12 桁の 16 進数を、同じ記号に置き換える。
-   **入力:** 名前の対応（関数とファイルの対応）と、削ったケースの一覧を、ファイルで受け取る。
-   **比べ方:** BASE の最上位のテスト関数ごとに、`pass` の集まりと `skip` の集まりのそれぞれが同じであることを確かめる。ただし、AC-10 のとおり、既存の最上位のテスト関数の下に足した名前は、AFTER に増えてよい。足した名前の一覧をファイルで受け取り、それに入らない増えた名前は失敗にする。`go test` の終了コードが 0 でないか、`fail` の事象（パッケージのものを含む）があれば失敗にする。
-   **削るケース:** この設計は、ケースを削ることを予定していない（AC-11）。実装の際に削るときは、AC-11 と AC-12 の確かめを足す。

#### 3.4.3. ツールのコミットのカバレッジ（AC-17、H-07）

`make coverage-compare` は、削除だけの変更を比べるツールで、ほかの変更では止まる（ADR-0037、`internal/coveragecompare/classify.go:58`）。そこで、別の一時スクリプトを置く。

-   **走らせ方:** そのコミットの親とそのコミットで、モジュールのテスト全体を `go test -tags test -count=1 -coverpkg=./... -coverprofile=<ファイル> ./...` で走らせる。どちらかの終了コードが 0 でなければ止まる。
-   **関数の対応:** 関数の範囲を `go/ast` で求める。関数は、パッケージと、受け手を含む名前で対応させる。行の位置がずれても、同じパッケージの中でファイルを移しても対応する。Go が同じパッケージに何度も書ける宣言（`init`、`_` の関数、`_` の変数の関数リテラル）は、1 つだけのときも、ファイルと、ファイルの中の順で区別する。
-   **数える値:** プロファイルのブロックから、関数ごとに実行されない文の数を数える。同じブロックが複数のテストのバイナリから出るときは、実行の回数の最大を使う。
-   **判定:**
    -   変えた関数で前と後の両方にあるものは、実行されない文の数が増えない。
    -   新しい関数は、文が 1 つ以上実行される。
    -   変えていない製品の関数は、文のカバレッジが下がらない。製品のコードの範囲は、`make coverage-compare` と同じである。
    -   そのコミットが消した関数（例: `fixprguard` の PR の `gitConfig`）は、失敗にせず一覧に挙げる。変えていないのに AFTER で見つからない関数があれば、止まる。
-   **割合で比べない理由:** 割合で比べると、実行された git の呼び出しを除いただけで割合が下がり、実行されない拒否の分岐を足すと割合が上がりうる。そのため、関数ごとの割合では比べない（H-07）。
-   **`coveragecompare` を広げない理由:** 比べ方が違ううえ、そのツールの範囲を広げると、ADR-0037 の決定に触れる。
-   **時間に依るカバレッジ:** 時間に依って実行が変わる関数（例: `internal/cmdrunner` の `signalGroup`）で判定が落ちたときも、走らせ直して通ったとは扱わない。AC-17 には AC-12 のような走らせ直しの定めがないので、作業を止めて人に尋ねる。

#### 3.4.4. ツールの振る舞いの差分（AC-17、H-08）

-   **出力と終了コード:** 既存のテストが確かめる。ツールのコミットでは、テストの期待する出力と終了コードを変えない（AC-17 の 1 つめ）。
-   **リポジトリ・ref・ファイルに残す結果と、ネットワークのコマンド:** 次の 2 つで確かめる。
    -   **差分を読む:** コミットの差分が、書き込みの経路（git の書き込みのコマンド、ファイルを書く Go のコード）とネットワークのコマンドの呼び出しを変えていないことを、差分を読んで確かめる。結果は実装計画に記録する。
    -   **コマンドの並びを比べる:** コミットの親とそのコミットで、そのツールを確かめるパッケージのテストを、引数まで記録するラッパーの下で走らせ、記録を比べる。
        -   **走らせるテスト:** 親にある最上位のテスト関数だけを走らせる。パッケージは、`decide` では `internal/decide` と `internal/devscripts`、`fixprguard` では `internal/fixprguard` と `cmd/fixprguard` である。
        -   **読み取りの一覧:** `merge-file -p`・`rev-parse`・`cat-file`・`config --get`・`config --list`・`ls-files`・`ls-tree`・`diff`・`diff-tree`・`merge-base`・`rev-list`・`for-each-ref`・`show-ref`・`symbolic-ref`（読む形）・`check-attr`・`check-ref-format`・`status`・`grep`・`log`。
        -   **比べるもの:** 読み取りの一覧に入らないコマンド、つまり書き込みのコマンドとネットワークのコマンド（`ls-remote`・`fetch`・`push`・`gh`）を、引数とともに比べる。
        -   **まとまり:** 記録したコマンドを、作業のディレクトリ（一時ディレクトリの乱数の部分だけを記号に置き換えたもの）ごとのまとまりに分ける。`git -C <dir>` は、`<dir>` を作業のディレクトリとして扱う。1 つのリポジトリのコマンドは、ほとんどが 1 つのテストから順に走るためである。
        -   **比べ方:** まとまりごとに、オブジェクトの ID（引数の中の 12 桁の略した ID を含む）を、比べるコマンド（書き込みとネットワークのコマンド）の中で初めて出た順に番号を振った記号に置き換える。こうすると、違う ID を push する変更を見分けられ、除いた読み取りで番号がずれることもない。まとまりごとに、記録した順の並びとして比べる。違いがあれば失敗にする。ネットワークのコマンドの順序と守りの順序も契約に含む（1.2 の決定 7）ので、順序の入れ替えも見分ける必要がある。
        -   **残した中身:** ラッパーは、比べるコマンドを子として走らせ、終わった後に、そのリポジトリの次のものを記録する。作業のディレクトリがリポジトリの中にないときは、記録しない。
            -   すべての ref について、名前と、指すコミットの木、親の数と親の木、メッセージのハッシュ。
            -   インデックスの項目。読めないインデックスは、空のインデックスと同じにせず、比較の失敗にする。
            -   `push` では、送るコミットの木・親の数と親の木・メッセージのハッシュ。

            違うコミットを ref に書く変更（例: `update-ref` に違う ID を渡す）や、メッセージや親が違うコミットを作る変更も、これで見分ける。ただし、中身に時刻で決まるコミットの ID を含むと、木と blob の ID は実行ごとに変わる（例: `internal/fixprguard/review_test.go:44` は HEAD の ID をファイルに書く）。そこで、木とインデックスは ID ではなく、パス・モード・中身のハッシュの一覧として記録する。blob の中身とメッセージは、12 桁と 40 桁の 16 進の並びを 1 つの記号に置き換えてからハッシュする。こうすると、実行ごとの ID の揺れを除いたまま、書く中身の違いを見分けられる。読み取りの誤りで書く中身が変わる変更（例: まとめた読み取りが違うコミットの中身を返し、それをもとに書く）は、コマンドと引数が同じでも、これで見分ける。ラッパーは、これらを本物の git を絶対パスで呼んで読むので、その呼び出しは記録に出ない。
        -   **順序が決まらないまとまり:** 並列のテストが同じリポジトリで書き込むと、番号の振り方と並びが実行ごとに変わりうる。そこで、コミットの親を 2 回走らせ、2 回で結果が違うまとまりは、ID（12 桁と 40 桁の 16 進を含む）をすべて 1 つの記号に置き換え、重複を数えた集まりとして比べる。記録にはそのまとまりを挙げ、その順序は差分を読むことで確かめる。誤って警告しないためである。
        -   **`status` と `diff`:** インデックスの stat の情報を書き直すことがあるが、中身を変えないので読み取りとして扱う。
-   **`gh`:** `fixprguard` と `cmd/fixprguard` のテストは、`gh` を起動せず、台本の実行の手段（`internal/cmdrunner` のテストの補助）で答える。`gh` の呼び出しは、台本が手順ごとに引数を確かめるので、既存のテストが確かめる。ラッパーでは見えない。

この比べには、見えないものがある。

-   **見えない起動:** 絶対パスでの起動、`PATH` でラッパーより前に置いたテストのスタブの git、git が自分の exec-path から起動する補助。
-   **確かめていない入力:** この比べは、テストが通らせたフィクスチャの上での振る舞いだけを見る。
-   **コミットにもインデックスにも入らないファイル:** ツールが書いて、コミットにもインデックスにも入れないファイルの中身は見えない。

これらは、差分を読むことと、ミューテーション（AC-17）で補う。

#### 3.4.5. `decide` のまとめた読み取りと今の読み取りの比べ（AC-17）

これは一時スクリプトではなく、`decide` の PR（8 章の PR-3）の中の一時的なコミットである。

`decide` は判定のツールで、マージの後、すべてのセッションがその版を使う。そこで、手で選んだケースだけでなく、`decide` のテスト全体の読み取りで、まとめた読み取りと今の読み取りの答えが同じことを確かめる。

-   **作り:** `decide` の PR（8 章の PR-3）の中で、まとめた読み取りを入れたコミットの後に、比べのコミットを 1 つ置く。このコミットは、`internal/decide` のまとめた読み取りに、今のコマンドも走らせて答え（値と失敗の種類）を比べ、違えば止まる処理を一時的に足す。`decide` のテストは `internal/devscripts` から同じプロセスの中で呼ばれるので、比べはテストのコードではなく、ツールのコードに置く。
-   **走らせる範囲:** `internal/decide` と `internal/devscripts` のテスト全体を、このコミットで 1 回走らせ、結果を実装計画に記録する。
-   **後始末:** 次のコミットで、比べのコミットを戻す（revert）。戻したコミットの木は、まとめた読み取りを入れたコミットの木と同じになるので、そのコミットの AC-17 の確かめがそのまま当たる。戻したことは、2 つの木の ID が同じことで確かめる。比べのコードを残すと、テストの起動が増え、このタスクの目的に反するためである。
-   **壊して確かめる:** 比べの結果を記録する前に、まとめた読み取りの答えを 1 つ壊した版（例: 種類の答えを入れ替える）で同じテストを走らせ、比べが止まることを確かめて、実装計画に記録する。比べが呼ばれない作りや、答えを自分自身と比べる作りを見逃さないためである（`CLAUDE.md` の「Every test must be able to fail for its stated reason」）。
-   **AC-17 との関係:** 比べのコミットと戻すコミットには、AC-17 の確かめを当てない。AC-17 の確かめは、まとめた読み取りを入れたコミットに当てる。戻したコミットの木はその木と同じなので、その結果が戻したコミットにも当たる（1.2 の設計で決めたもの）。

### 3.5. 変えるツールの関数の守り（AC-20）

変える関数ごとに、今の守りと、それを取り除くと失敗するテストを挙げる。「なし」の守りには、ツールを変える前に、テストだけを変えるコミットでテストを足す。

#### 3.5.1. `decide`

| 関数 | 守り | テスト |
|---|---|---|
| `readCommitObject` | replace ref を無視する | `internal/devscripts/review_records_test.go:2044` の「replace ref making a merge look confirmable」 |
| `readCommitObject` | graft を無視する | `review_records_test.go:2059`、`internal/decide/high_review_test.go` の `TestHighReviewIgnoresReplaceRefAndGraft` |
| `readCommitObject` | 生のバイト・CR・64 KiB を超える行を直さずに読む | `internal/decide/review_records_test.go` の `TestReviewRecordsRawBytes`、`high_review_test.go` の `TestHighReviewRawBytesCRInvalidUTF8AndLongLine` |
| `readCommitObject` | committer の後の `parent` の行を親として読まない | `review_records_test.go:2076` |
| `readCommitObject` | 読めないときは `errGit` | なし（足す） |
| `objectType` | HEAD か LAST_REVIEWED がコミットを指さなければ止める | `review_records_test.go:755`・`:758` |
| `objectType` | HEAD が木か blob を指せば止める | なし（足す） |
| `verifyCommit` | `^{commit}` で剥がし、コミットでなければ止める | `review_records_test.go:768`・`:772` |
| `verifyCommit` | `origin/main` を読み直さない | `TestReviewRecordsOriginMainFixedWhenRefMoves` と `high_review_test.go` の同じテスト |
| `resolveShortCommit` | 知っている名前・知らない名前・12 桁の枝の名前・終了コード 128 を分ける | `high_review_test.go` の `TestHighReviewGitExit128IsContractFailure` |
| `resolveShortCommit` | あいまいな短い名前 | なし（足す） |
| `verifyCommit`（`adr-candidates`、`internal/decide/adr_candidates.go:110`） | `origin/main` がコミットを指さなければ止める | 実装計画で、`adr-candidates` のテストから挙げる。なければ足す |
| `catFileBlob` | 部分クローンで遅延取得しない | `TestReviewRecordsPartialCloneNoFetch`、`TestHighReviewPartialCloneNoLazyFetch` |
| `catFileBlob` | blob でないものは失敗にする | なし（足す） |
| `resolve12` | 枝の名前でもある短い名前を拒む | `review_records_test.go:571` |
| `resolve12` | あいまいな短い名前、ほかの種類のオブジェクトの中の 1 つのコミット | なし（足す） |
| `isAncestor` | 終了コード 0・1・128 を分け、128 は契約の失敗 | `TestHighReviewGitExit128IsContractFailure`、`TestReviewRecordsGitExit128IsContractFailure` |
| すべて | 環境と git の設定に左右されない | `TestDecideLauncherEnvAndCacheIsolation`、`review_records_test.go:787-797` の設定のシナリオ |
| すべて | 取り消された context では `errGit` | 実装計画で挙げる。なければ足す |

-   **batch を通る守りのテスト:** 表の既存のテストのうち、`newGitClient` で client を直に作るもの（例: `TestHighReviewGitExit128IsContractFailure` の `resolveShortCommit`、`internal/decide/high_review_test.go:190`・`:202`）は、batch を通らない。まとめた読み取りの守りは、batch を持つ client で確かめるテスト（モードの関数か `evalHighReview` を通すもの）を足して確かめる。batch の失敗（EOF、終了コード 128、受け付ける形にない答え）を `errGit` にする経路を外すと失敗することを、AC-20 のとおり確かめる。
-   **呼び出し元の一覧:** 上の表は、選定のコミットの呼び出し元から作った。実装の時点の `origin/main` で、まとめた読み取りを呼ぶサブコマンドを洗い直し、守りのテストを実装計画に挙げる。

#### 3.5.2. `mergepr`

`mergepr` は変えない（3.2.2）ので、守りの一覧は置かない。

#### 3.5.3. `fixprguard`

| 関数 | 守り | テスト |
|---|---|---|
| `resolvePushTarget` | 優先の順序（`pushRemote`・`pushDefault`・`branch.remote`・`origin`） | なし（足す。今のテストはどれも `origin` を使う） |
| `resolvePushTarget` | `.`・`-` で始まる名前・LF や NUL を含む名前を拒む（`internal/fixprguard/gitstate.go:508`） | なし（足す） |
| `resolvePushTarget` | 空の値を飛ばす | なし（足す） |
| `resolvePushTarget` | 空のサブセクションの `remote..pushdefault` を `remote.pushDefault` と読まない | なし（足す） |
| `resolvePushTarget` | 名前の項目がないときに次の名前へ進む | なし（足す） |
| `resolvePushTarget` | 求めた先に `ls-remote` と `push` を向ける | `TestBaselineDetectsChange` の remote_moved、`TestPushRechecks`、`TestPushExplicitRefspec`、`TestPushFailure` |
| `configList` と `CheckState`（読み取りを使い回す元） | 読めない一覧と失敗の分け方 | `TestConfigListUnreadable`、`TestConfigListFailure`、`TestConfigListFailureKinds` |
| 同 | 設定が変わった後は `config --list` しか起動しない | `TestGitNotLaunchedAfterConfigChange` |
| 同 | git の前に設定のファイルの種類を確かめる | `TestConfigFileTypeCheckedBeforeGit` |
| 同 | 一覧の形の検査 | `TestParseConfigListRejects`、`TestConfigListDigestRejects` |
| 同 | git の呼び出しの時間の上限 | `TestGitCallTimeouts` |

変えない守り（読み直し）:

-   **`inspect`:** 2 回目の `CheckState`。間に `gh` とネットワークの待ちがある。
-   **`finish`:**
    -   3 回の変更の一覧の読み取り。
    -   `make test` の後の `CheckState`。
    -   `git add` と `git commit` の後の `CheckState`。
    -   `checkCommit` の `cat-file`。hook がオブジェクトを書き換えうるためである。
-   **`WriteBeginRecord`:** 2 回目の無視されたファイルの一覧（`internal/fixprguard/ignored.go:506-527`）。
-   **`hooksState`:** `rev-parse --git-path hooks`。git のパスの規則を写さないためである。

### 3.6. コンポーネントの責務

| ファイル | 種類 | 責務 |
|---|---|---|
| `internal/fastimporttest/`（新規、`test` のタグだけ） | テスト | `git fast-import` の流れを書く。流れで作ったコミットを、普通の git で作ったコミットと比べるテスト |
| `internal/cmdrunner/`（関数を足す） | 共有 | 入力と出力を開いたままにする起動（`Start`・`Stream`）と、そのテスト（標準エラーを大量に書く子、取り消し） |
| `internal/mergepr/test_helpers_git.go` | テスト | 流れを書く補助を `internal/fastimporttest` へ移す |
| `internal/devscripts/gitfixture_helpers_test.go`・`review_records_test.go`・`high_review_decision_test.go` | テスト | 履歴を流れで作る。ref と HEAD を覚える |
| `internal/devscripts/decide_launcher_test.go` | テスト | 温めたキャッシュを共有の準備にし、ケースにコピーする |
| `internal/fixprroute/test_helpers.go`、`internal/fixprguard/test_helpers_git.go`、`cmd/fixprguard/test_helpers.go`、`internal/coveragecompare/test_helpers.go` | テスト | 履歴を流れで作る |
| `internal/decide/git.go`・`review_records.go`・`high_review.go`・`adr_candidates.go` | ツール | まとめた読み取り（`objectBatch`）、batch の持ち主と閉じる時、1 回の実行の中で覚える値 |
| `internal/decide/*_test.go` | テスト | まとめた読み取りの形と拒否のテスト、先に足す守りのテスト |
| `internal/gitstate/configlist.go` | 共有 | `ConfigKey` と `LastValue`（設定の名前で項目を選び、最後の値を返す）。値を読まないと書く注記を直す |
| `internal/fixprguard/gitstate.go`・`configlist.go` | ツール | 比べた一覧の項目を push 先の求めに渡す。優先の順序と remote の名前の拒否。`gitConfig` を消す |
| `internal/fixprguard/*_test.go`、`internal/gitstate/*_test.go` | テスト | 先に足す守りのテスト、`git config --get` と同じに読むテスト |
| `CLAUDE.md` | 規則 | `internal/decide` と `internal/gitstate` の「Declare, don't infer」の例外の文 |
| `docs/dev/conventions/package_reference.md` | 文書 | `internal/fastimporttest` の行と、`internal/cmdrunner`・`internal/gitstate` の行の主な名前 |
| `docs/tasks/0141_test_spawn_reduction/_checks/` | 一時スクリプト | 3.4 の計測と確かめ |
| `docs/dev/adr/0014-deterministic-checks-in-go.md`、`docs/dev/conventions/dev_tools.md` | ADR と規約 | 契約の読み方（この PR で変えた） |

### 3.7. 変わる既存のテスト

-   **期待する出力は変えない:** 対象のテストの期待する出力と失敗の条件は変えない。変えるのは、フィクスチャを作る関数と、共有の準備だけである。
-   **前提の検査:** 前提の検査（付録 C）のうち、準備の作りを変えるものは、変えた後も同じ前提を検査する（AC-13）。
-   **ツールのテスト:** ツールのテストは、守りと義務のテストを足すだけで、既存のテストの期待する出力は変えない（AC-17）。

## 4. エラーハンドリング設計 (Error Handling Design)

| 失敗 | 扱い |
|---|---|
| `decide` の batch のプロセスが起動できない、受け付ける形にない答えを返す、0 以外で終わる | `errGit` にし、今の git の失敗と同じく契約の失敗として扱う。判定を呼ぶ手順は、安全側の判定に進む（ADR-0014 の決定 1）。受け付ける形にない答えの後は、batch を壊れたとして扱い、以後の読み取りもすべて `errGit` にする |
| `decide` の問いが LF・CR・NUL を含むか、`-` で始まるか、空である | batch に送らず、git に問わずに `errGit` にする。batch は壊れたとして扱わない（3.2.1） |
| `decide` の context が終わる | batch のプロセスのグループを止め、読み取りは `errGit` を返す |
| `decide` の batch を閉じたときの失敗 | 評価がほかの失敗を返そうとしていればそれを返し、なければ `errGit`。どちらも標準出力に書く前に決まる（3.2.1） |
| `decide` の batch のプロセスが標準エラーに書く | 上限つきで読み続けるので、プロセスは止まらない。失敗のときの理由に使う |
| `fixprguard` の設定の一覧が形にない | 今の `configListDigest` と同じく `ErrGitFailed`（`internal/fixprguard/configlist.go:26`） |
| `fixprguard` の push 先が拒む名前 | 今と同じく `ErrGitFailed`（`internal/fixprguard/gitstate.go:508`） |
| 共有の準備（温めたキャッシュ、流れで作る履歴）が作れない | `internal/snapshottest` が、それに依るケースを失敗させる。作る実行は skip しない（3.1.3） |
| 温めたキャッシュのコピーが起動スクリプトの権限の検査を通らない | ケースが失敗する（起動スクリプトの終了コード 3）。前提の検査で気づく |
| 一時スクリプトが値を読めない、バイナリのコミットが取り出したコミットと違う、選んだ関数が `pass` 以外で終わる | `FAIL` か `STOP` で止まり、値を出さない |

## 5. セキュリティ考慮事項 (Security Considerations)

-   **`docs/dev/security.md`:** N/A。このタスクは、テストと開発ツールの子プロセスの起動を減らすもので、条件付きのガイドの対象に当たらない（要件書 4.2）。
-   **開発ツールの信頼の境界:** 守り（3.5）は取り除かない。新しい入口もないので、脅威モデルの図は置かない。

    | 守り | どう保つか |
    |---|---|
    | `decide` の隔離 | batch のプロセスは、今の git と同じ引数と環境で起動する（3.2.1）。replace ref・graft・遅延取得の無視は、そのまま当たる。起動スクリプトとビルドキャッシュの隔離は変えない |
    | ネットワークの操作 | `ls-remote`・`fetch`・`push`・`gh` の種類・呼び方・回数・順序は変えない（1.2 の決定 7、3.4.4）。新しく足す読み取り（batch のプロセス）は、遅延取得をしない環境で走る。`CLAUDE.md` の「Tool Execution Safety」が承認する範囲は変わらない |
    | `fixprguard` の push 先 | remote の名前を、基準と比べ終えた一覧から読むので、比べた後に書かれた設定で remote の名前が変わりうる時間は短くなる。remote の URL は、今と同じく `ls-remote` と `push` の時点の設定から読まれる（3.2.3） |
    | `decide` の止まり方 | batch のプロセスは標準エラーを読み続け、context で止まる。今の `decide` と同じく、止まらずに待ち続けることはない（3.2.1） |
    | テストの隔離 | 温めたキャッシュのコピーは、ケースの `TMPDIR` の中だけに置く。利用者のキャッシュの根には書かない |

## 6. 処理フロー (Processing Flow Details)

### 6.1. `decide` のまとめた読み取り

`decide` の 1 回の実行の中の読み取りの流れを示す。実線の矢印は呼び出しを、点線の矢印は答えを表す。

```mermaid
sequenceDiagram
    participant E as batch を閉じる関数
    participant C as gitClient
    participant B as objectBatch
    participant G as git cat-file --batch

    E->>C: 読み取り（コミット・種類・blob・^{commit}）
    C->>B: read(query)
    alt 最初の読み取り
        B->>G: cmdrunner.Start で起動（今の git と同じ引数と環境）
    end
    B->>G: query LF
    G-->>B: 答えの 1 行目と中身
    alt 受け付ける形
        B-->>C: batchResult
    else 受け付ける形にない
        B-->>C: errGit（以後の読み取りも errGit）
    end
    C-->>E: 今と同じ値か errGit
    E->>B: close（入力を閉じて終わりを待つ）
    B-->>E: 失敗がなければ nil、あれば errGit
    Note over E: 結果を返した後に、呼ぶ側が標準出力に書く
```

### 6.2. 実装の PR ごとの確かめ

1 つの実装の PR で、計測と確かめをする流れを示す。矢印 A → B は「A の後に B をする」ことを表す。守りのテストを足すコミットもテストだけのコミットなので、`coverage-compare` で確かめる。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;

    T["テストだけのコミット"]
    TC["coverage-compare（AC-12）"]
    G["守りのテストを足すコミット（AC-20）"]
    K["ツールのコミット"]
    KC["カバレッジ・振る舞いの差分・ミューテーション（AC-17）"]
    N["名前の集まり（AC-10）"]
    M["BASE と AFTER の計測（F-002・AC-08）"]
    REC[("実装計画の検証の節")]

    T --> TC
    G --> TC
    G --> K
    K --> KC
    TC --> N
    KC --> N
    N --> M
    M --> REC

    class T,TC,G,K,KC,N,M process
    class REC data

    subgraph Legend["Legend"]
        L1["作業と確かめ"]
        L2[("記録")]
    end
    class L1 process
    class L2 data
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **`decide` のまとめた読み取り:** 受け付ける形の答えと、拒否する答え（3.2.1 の表のそれぞれ）を返す偽の答えで確かめる。拒否の後の読み取りも `errGit` であること、閉じたときの失敗の順位を確かめる。本物の git で、まとめる前と後の答えが同じであることを確かめる（正しさの義務、3.4.5）。
-   **`internal/cmdrunner` の `Start`:** 標準エラーに大量に書く子でも止まらないこと、context を終えると読み取りが返りプロセスのグループが止まること、0 以外の終わりが `*ExitError` になることを確かめる。
-   **`fixprguard` と `internal/gitstate`:** `LastValue` と優先の順序の結果を、本物の git の `git config --get` の結果と比べる。場合は 3.2.3 の一覧である。
-   **`internal/fastimporttest`:** 流れで作ったコミットを、普通の git で作ったコミットと比べるテストを 1 つ置く（3.1.1）。

### 7.2. 結合テスト

既存のツールのテスト（`internal/devscripts`・`internal/fixprguard`・`cmd/fixprguard`）が、変えたツールを通しで確かめる。

### 7.3. セキュリティのテスト

3.5 の守りのテストである。「なし」の守りには、ツールを変える前にテストを足す。

### 7.4. 受け入れ基準の検証

| AC | 設計 | 確かめ方 |
|---|---|---|
| AC-01 | 2.1 | `/mkarch` が設計の前に確かめた（本書 2.1） |
| AC-02 | 2.1、1.2 の決定 3 | 2.1 の表と `measure.sh select` の出力 |
| AC-03 | 2.1、付録 B | 本書の記録を読む |
| AC-04 | 2.3、1.2 の決定 4 | 本書の記録を読む |
| AC-05 | 2.2、2.4 | 本書の記録を読む |
| AC-06・AC-07 | 3.4.1 | 実装の PR ごとの計測（実装計画の検証の節） |
| AC-08 | 2.2、3.4.1 | `measure.sh spawns` の出力 |
| AC-09 | 8 章 | CI の実行のジョブの時間を記録する |
| AC-10 | 3.4.2 | 名前の集まりの比べのスクリプト |
| AC-11・AC-12 | 3.4.2、6.2 | ケースの削除は予定しない。テストだけのコミット（守りのテストを足すコミットを含む）は `make coverage-compare` とミューテーションで確かめる |
| AC-13 | 3.1、付録 C | 準備を変えたコミットで前提を崩し、ケースが失敗することを見る |
| AC-14 | 3.1.3 | bash ごとのサブテストを持つ対象のテスト（`decide_launcher_test.go` の `TestDecideLauncherBash32`。`cross_check_state_docs_test.go` は `path-bash` だけを走らせる。`:29`・`:256`）は、bash ごとの実行を残す。`TestDecideLauncherBash32` の bash 3.2 のサブテストは空のキャッシュのまま残す。PR の差分を読む |
| AC-15 | 3.1 | 設定のシナリオ（`review_records_test.go:887`、`mergemain_test.go` の `TestMergemainMergeIgnoresConfiguredMergeOptions`、`coveragecompare/run_test.go` の `TestDiffIgnoresUserGitConfig`、`fixprroute_test.go` の `TestClassifyIgnoresGitConfiguration` など）は、設定を入れたリポジトリでツールを走らせる今の作りを残す。13 ファイルの設定のシナリオの一覧は、実装計画で洗い出す。PR の差分を読む |
| AC-16 | 3.3 | PR の差分を読む |
| AC-17 | 3.2、3.4.3、3.4.4、3.4.5 | カバレッジ、振る舞いの差分、`decide` の今の読み取りとの比べ、ミューテーション、義務のテスト |
| AC-18 | 1.2 の決定 6 | 契約を変えないので当たらない |
| AC-19 | 3.3 | `decide` の契約のテストの差分が、AC-19 の例外に当たる期待の変更を除いて空であることを、PR の差分で読む |
| AC-20 | 3.5 | 守りのテストを取り除いて失敗を見る |
| AC-21 | 3.2.1、3.2.3 | 受け付ける形にない出力を与えるテスト、例外の文の差分 |
| AC-22 | 8 章 | 最後の実装の PR で `make test` と `make lint` |

## 8. 実装の優先順位 (Implementation Priorities)

PR は、次の 4 つに分ける（境目は実装計画の 3.2）。PR-1 は計測と確かめの道具だけを変えるので、実装の PR に数えない。2.3 の「実装の PR」は PR-2〜PR-4 である。

1.  **PR-1 計測と確かめの道具（3.4）:** 一時スクリプトを足し、選定のコミットで走らせ直す。テストのコードもツールのコードも変えない。
2.  **PR-2 テストの側（3.1）:** 減る量が最も大きく（約 71 コア秒）、ツールを変えない。`internal/fastimporttest`、温めたキャッシュ、各パッケージのフィクスチャを変える。
3.  **PR-3 `decide`（3.2.1）:** 判定のツールで、信頼の境界にある。単独の PR にして、守りのテストを足すコミット、`internal/cmdrunner` の `Start`、ツールのコミット、比べのコミット（3.4.5）とそれを戻すコミット、例外の文の順に入れる。契約を変えないので、ツールを先に `main` に入れる順序の制約（ADR-0014 の決定 1）は当たらない。
4.  **PR-4 `fixprguard`（3.2.3）:** 守りのテストを先に足す。`internal/gitstate` の例外の文も同じ PR で直す。契約を変えないので、プロトコル番号は上げない。利用者がツールを入れ直す必要もない（入れ直しても振る舞いは同じである）。

**PR ごとの記録:** 実装計画の検証の節に、次のものを記録する。

-   **計測:** PR ごとの割合（AC-06）、起動の内訳（AC-08）、CI のジョブの時間（AC-09）。
-   **見込みの直し:** 2.3 の「確かめる時点」の計算と、諮るかどうかの判断。
-   **全体の CPU 時間（H-05）:** 最後の PR では、BASE と AFTER の全体の CPU 時間も、`-race` を付けずに 1 回ずつ測る（1.2.2）。目標にはしない。

## 9. 将来の拡張性 (Future Extensibility)

-   **`testsplit`:** `go list` をまとめる手段は、目標に届かないときの予備である。使うときは、ほかの開発ツールを変えることとして、人に尋ねる（要件書 1 章）。
-   **`decide` の契約:** 起動をさらに減らす契約の案は、#1228 で扱う（AC-19）。
-   **Linux の CI:** CI の時間は記録だけにする（AC-09）。Linux では fork の費用が違うので、効果は別に読む。
-   **起動の費用を下げる手段:** 起動を代わりに行う小さなプロセスを置き、起動 1 回あたりの sys を下げる手段は、起動の数を減らさないので採らない（1.1）。

## 付録 A: 設計への申し送りと対応

| 項目 | 対応 |
|---|---|
| H-01 測り方 | 1.2 の決定 1、2.1。リンクの費用を除くために先にビルドする。パッケージの準備は別に測った（合計 0.22 コア秒）。待たれない子孫は、ツールの起動からは始まらない（2.2）。テストのフィクスチャの git からのものは、数えられない起動の限界として残した。すべての計測で、同じコマンド・フラグ・`GOMAXPROCS` を使う（3.4.1） |
| H-02 起動の内訳の数え方 | 1.2 の決定 2、2.2。ラッパーとトレース。数えられない起動の限界を 2.2 に記した |
| H-03 ツールの側の削減の比べ方 | 2.4。ツールごとに内訳と見込みと危険を並べ、人が決めた（1.2 の決定 5・6・8・10） |
| H-04 共有の準備の隔離と失敗 | 3.1.4。`internal/snapshottest` を使い、失敗はケースに伝える |
| H-05 sys の膨らみ | 2.1 に、全体と単独の合計の差（181.88 コア秒）を記した。最後の PR で全体の CPU 時間を測って記録する（8 章） |
| H-06 着手の時点のテストの形 | 2.2 と 3.1.3。`decide_launcher_test.go` が対象に入ったので、キャッシュの隔離を確かめるケースを空のキャッシュのまま残し、ほかのケースだけ温めたキャッシュをコピーする |
| H-07 ツールのコミットのカバレッジ | 3.4.3。関数ごとの実行されない文の数で比べる。時間に依るカバレッジで落ちたときは、走らせ直さずに止まって人に尋ねる |
| H-08 ツールの振る舞いの差分 | 3.4.4・3.4.5。差分を読むことと、書き込みとネットワークのコマンドの並びの比べ（オブジェクトの ID は出た順の記号で区別する）。`gh` は台本の実行の手段が確かめる。`decide` は、テスト全体の読み取りで今の読み取りと答えを比べる |

## 付録 B: 選んだファイルの最上位のテスト関数（AC-03）

選定のコミットの `_checks/listtests.go` の出力から作った。

-   **`internal/devscripts/review_records_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、7 関数）: `TestCrossCheckKindTable`・`TestReviewRecordsCoverage`・`TestReviewRecordsCrossCheck`・`TestReviewRecordsFableAlias`・`TestReviewRecordsMode`・`TestReviewRecordsReviewRange`・`TestReviewRecordsUnreviewed`
-   **`internal/devscripts/decide_launcher_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、7 関数）: `TestDecideLauncherBash32`・`TestDecideLauncherEnvAndCacheIsolation`・`TestDecideLauncherExitCodes`・`TestDecideLauncherNoWorktreeOrPathWrite`・`TestDecideLauncherOfflineAndStdlibOnly`・`TestDecideLauncherRealDecide`・`TestDecideLauncherTreeIsolation`
-   **`internal/mergepr/mergemain_test.go`**（`github.com/isseis/yt2column/internal/mergepr`、26 関数）: `TestMergemainBeginMergeRestoreFlow`・`TestMergemainBeginPremisesAndNothingToTakeIn`・`TestMergemainBeginRefusesSubdirectory`・`TestMergemainBeginRejectsInvalidPRArg`・`TestMergemainBlockingPathIgnoresLetterCase`・`TestMergemainConflictClassification`・`TestMergemainExtCheckHint`・`TestMergemainMergeChecksArguments`・`TestMergemainMergeIgnoresConfiguredMergeOptions`・`TestMergemainMergeNoFastForward`・`TestMergemainMergeRefusesIgnoredOverwrite`・`TestMergemainProtocolUpdateAndRuleFacts`・`TestMergemainPushAfterItLandedAsksNoRestore`・`TestMergemainPushAfterOriginHasItAsksNoRestore`・`TestMergemainPushChecksParentsAndMain`・`TestMergemainPushChecksProtocolValues`・`TestMergemainPushRejectsNonHeadOrForce`・`TestMergemainPushRejectsOutOfScope`・`TestMergemainPushSuccessRejectedAndUnknown`・`TestMergemainReadsNoAttributesOutsideTheBaseHead`・`TestMergemainRefusesOtherMergeDrivers`・`TestMergemainReportsADRConflictFacts`・`TestMergemainRestoreSafeAndRefusesOtherChanges`・`TestMergemainZeroPRStopsBeforeAnything`・`TestNewMergemainIgnoresTheCallersGitEnvironment`・`TestParseMergemainPRRejectsMalformedValues`
-   **`internal/fixprguard/worktree_flow_test.go`**（`github.com/isseis/yt2column/internal/fixprguard`、29 関数）: `TestFinishAbsorbsFormatting`・`TestFinishAfterOutOfScope`・`TestFinishBuildCheckFailureOutput`・`TestFinishBuildCheckRunnerFailure`・`TestFinishCommitBody`・`TestFinishCommitSubject`・`TestFinishCommitTimeoutStateChanged`・`TestFinishCommitTimeoutUndoFailures`・`TestFinishCommitTimeoutUndoesStage`・`TestFinishDetectsRewrittenMessage`・`TestFinishEmptyJudgedSet`・`TestFinishOrder`・`TestFinishPostCommitTreeCheck`・`TestFinishRefusesUnpinnedChange`・`TestFinishRejectsBodyFile`・`TestFinishStageRollback`・`TestFinishStagesJudgedPathsOnly`・`TestFinishStopsOnIgnoredChange`・`TestFinishStopsOnJudgedSetMismatch`・`TestFinishStopsWhenBuildChecksRewrite`・`TestFinishStopsWhenHooksChangeConfig`・`TestGitCallTimeouts`・`TestInspectLeavesWorkTree`・`TestPushExplicitRefspec`・`TestPushFailure`・`TestPushRechecks`・`TestRoundIgnoresOtherBranchConfig`・`TestRoundStopsAtRightPlace`・`TestWorktreeIgnoresProcessDir`
-   **`internal/coveragecompare/run_test.go`**（`github.com/isseis/yt2column/internal/coveragecompare`、8 関数）: `TestDiffIgnoresUserGitConfig`・`TestExtTestGlobMatchesPackageJSON`・`TestRunAcceptsLargeOutput`・`TestRunCleansUp`・`TestRunDetectsUserStateChange`・`TestRunEndToEnd`・`TestRunStopsOnBaseFailure`・`TestRunStopsOnHeadFailure`
-   **`internal/fixprguard/review_test.go`**（`github.com/isseis/yt2column/internal/fixprguard`、6 関数）: `TestCheckReviewStateInput`・`TestCheckReviewStateLine`・`TestCheckReviewStateOrder`・`TestGitStateErrorText`・`TestPushReviewed`・`TestPushReviewedStops`
-   **`internal/testsplit/boundary_test.go`**（`github.com/isseis/yt2column/internal/testsplit`、5 関数）: `TestBoundaryDeclarations`・`TestBoundaryEveryPackageInOneJob`・`TestBoundaryExampleDirectories`・`TestBoundaryJobDependencies`・`TestBoundaryNoHiddenReads`
-   **`internal/fixprguard/gitstate_test.go`**（`github.com/isseis/yt2column/internal/fixprguard`、18 関数）: `TestBaselineDetectsChange`・`TestBaselineIgnoresIndexAndFetchHead`・`TestBaselineMalformedRejected`・`TestCommitObjectMessage`・`TestConfigDigestAtCurrentDir`・`TestConfigDigestKeepsItsRule`・`TestConfigFileTypeCheckedBeforeGit`・`TestConfigListFailure`・`TestConfigListFailureKinds`・`TestConfigListUnreadable`・`TestDigestErrorWrapping`・`TestGitEnvKeepsGitOnTheWorktree`・`TestGitNotLaunchedAfterConfigChange`・`TestHooksLoopAndInfoNonDirRecorded`・`TestLocateGitDirsErrorText`・`TestOpenRegularErrors`・`TestOtherBranchConfigIgnored`・`TestTopDirGitNameErrsPairEveryWatchedDir`
-   **`internal/fixprroute/fixprroute_test.go`**（`github.com/isseis/yt2column/internal/fixprroute`、15 関数）: `TestClassifyBranchEditsCannotLowerClass`・`TestClassifyDocumentsPR`・`TestClassifyIgnoresGitConfiguration`・`TestClassifyLineMatching`・`TestClassifyOtherReasons`・`TestClassifyPlanPR`・`TestClassifyReadsCommittedTreeAndEveryChange`・`TestClassifyStandaloneAndDeletedDoc`・`TestClassifyUndecidedReasons`・`TestDecidedRejectsInconsistentVerdicts`・`TestNewPRFacts`・`TestParsePRViewRejectsUntrustedTextFields`・`TestResolveCommits`・`TestRoutingRow`・`TestUndecidedKeepsOnlyNamedReasons`
-   **`cmd/fixprguard/main_test.go`**（`github.com/isseis/yt2column/cmd/fixprguard`、38 関数）: `TestAcceptThreadFlagParsing`・`TestAppendPRRun`・`TestBeginNothingToProcess`・`TestBeginOrder`・`TestBeginOutputFenced`・`TestBeginWritesRecord`・`TestCIChecksRun`・`TestCheckCommand`・`TestConfigStopOmitsNames`・`TestFenceSubcommand`・`TestFinishBodyFileRun`・`TestGhRunsWithoutGitVariables`・`TestGhTargetEnvRejected`・`TestIgnoredOutputOmitsNames`・`TestInspectChecksGitStateBeforeGh`・`TestInspectExitCode`・`TestInspectTrustsEveryReviewer`・`TestInteractionLimitsRun`・`TestListRunnerRejectsStderr`・`TestMentionsRun`・`TestOmittedPRUsesCurrentBranch`・`TestParseAppendPR`・`TestParseFinishBodyFile`・`TestPostTextMentionExitsUsage`・`TestPreviousBaselineRejected`・`TestProtocolMismatch`・`TestPushReviewCommand`・`TestReviewCommandsRefuse`・`TestReviewStateRun`・`TestReviewerFlag`・`TestReviewerFlagRepeats`・`TestReviewerOrderIrrelevant`・`TestRoundWithUnchangedTargets`・`TestRunInProcessDir`・`TestSecondReviewerBeginReply`・`TestStopKinds`・`TestStopOutputDetails`・`TestStopReplyNotResolvedWins`
-   **`internal/devguard/deadcode_test.go`**（`github.com/isseis/yt2column/internal/devguard`、2 関数）: `TestMakeDeadcodeScope`・`TestMakeDeadcodeVerdict`
-   **`internal/devscripts/high_review_decision_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、1 関数）: `TestHighReviewDecision`
-   **`internal/devscripts/cross_check_state_docs_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、2 関数）: `TestCrossCheckStateCheckBlock`・`TestCrossCheckStateCheckInfoInLinkedWorktree`

## 付録 C: ケースの前提の検査の一覧（AC-13）

選定のコミットの対象のテストと、それが使うテストの補助にある前提の検査である。メッセージに `checks nothing` を含まないものも、ケースが何も確かめていない状態を失敗にするものは含めた。「CN」は、メッセージに `checks nothing` を含むものに印を付ける。

### `internal/devscripts/review_records_test.go`（22 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 76 | `recordTableForm` | 文書の記録の形が、それぞれの置き換えの印を 1 回ずつ持つ |  |
| 81 | `recordTableForm` | フィクスチャが書く元の記録の行が、文書にある |  |
| 136 | `(*rrFixture).requireProbe` | 試しの配置で、期待する出力が出る（7 か所から呼ぶ） | ○ |
| 277 | `(*rrFixture).mainMerge` | origin/main のマージが、確かめられるマージのコミットである | ○ |
| 323 | `(*rrFixture).partial` | 期待する ID がすべて枝にある |  |
| 380 | `rrSubmodule` | 普通の git がサブモジュールの移動を示さない | ○ |
| 435 | `coverageCases` | コミットのオブジェクトが末尾の空白を保つ | ○ |
| 503 | `coverageCases` | replace ref が、普通の git から c1 の変更を隠す | ○ |
| 741 | `coverageCases` | 属性で、普通の git が計画をバイナリとして示す | ○ |
| 907 | `checkConfigScenarios` | 設定のない実行が、期待する出力の始まりを出す | ○ |
| 920 | `checkConfigScenarios` | 設定のシナリオが、普通の git の出力を変える | ○ |
| 1214 | `TestReviewRecordsCoverage` | 使い回す一覧の名前が、どれもケースに当たる |  |
| 1219 | `TestReviewRecordsCoverage` | 上書きが、どれも使い回すケースに当たる |  |
| 1586 | `crossCheckCases` | x の親が m2 で、merge-base が m3 である | ○ |
| 1669 | `crossCheckCases` | 属性で、普通の git が計画をバイナリとして示す | ○ |
| 2054 | `crossCheckCases` | replace ref が、普通の git でマージの 2 つめの親を変える | ○ |
| 2069 | `crossCheckCases` | graft のファイルが、普通の git でマージの 2 つめの親を変える | ○ |
| 2095 | `crossCheckCases` | 作ったコミットの親を、git がちょうど 1 つ読む | ○ |
| 2580 | `TestCrossCheckKindTable` | PR の種類の表がある |  |
| 2584 | `TestCrossCheckKindTable` | 表に列と 1 行以上の行がある |  |
| 2588 | `TestCrossCheckKindTable` | 対応の表がある |  |
| 2592 | `TestCrossCheckKindTable` | 対応の表に Role の列がある |  |

### `internal/devscripts/decide_launcher_test.go`（9 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 35 | `parseLauncherExtractPaths` | EXTRACT_PATHS の宣言がある |  |
| 39 | `parseLauncherExtractPaths` | EXTRACT_PATHS の塊が閉じている |  |
| 50 | `parseLauncherExtractPaths` | EXTRACT_PATHS の一覧が空でない |  |
| 329 | `TestDecideLauncherOfflineAndStdlibOnly` | go list が、どのパターンのパッケージも返した |  |
| 398 | `TestDecideLauncherOfflineAndStdlibOnly` | 普通の git は、壊していない remote から遅延取得できる |  |
| 432 | `TestDecideLauncherTreeIsolation` | 普通の git は、毒の refs/replace を当てる |  |
| 756 | `TestDecideLauncherEnvAndCacheIsolation` | rm のスタブが削除を止めた（失敗を起こせた） |  |
| 785 | `TestDecideLauncherEnvAndCacheIsolation` | TMPDIR の値が本当に相対である |  |
| 1004 | `TestDecideLauncherExitCodes` | SIGTERM の前に偽の go が始まった |  |

### `internal/mergepr/mergemain_test.go`（0 件）
なし。使う補助（`internal/mergepr/test_helpers_git.go`・`test_helpers.go`）にもない。
### `internal/fixprguard/worktree_flow_test.go`（6 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 285 | `TestFinishPostCommitTreeCheck` | git commit をした（コミットの後の確かめに届く） |  |
| 817 | `TestRoundIgnoresOtherBranchConfig` | ほかのセッションの手順が、設定の一覧を変える |  |
| 1068 | `wantCommitAttempted` | 時間切れにする git commit のスタブに届いた |  |
| 1093 | `TestGitCallTimeouts` | Begin が git を呼んだ |  |
| 1103 | `TestGitCallTimeouts` | Inspect が git を呼んだ |  |
| 1117 | `TestGitCallTimeouts` | 無視されたファイルの一覧が、確かめる呼び出しに入っている |  |

### `internal/coveragecompare/run_test.go`（1 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 599 | `readPIDs` | 偽のテストが PID を書いた |  |

### `internal/fixprguard/review_test.go`（1 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 291 | `TestPushReviewed` | push の前に HEAD が本当に動いた |  |

### `internal/testsplit/boundary_test.go`（8 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 80 | `computeRealModule`（`:59` の `t.Fatal` で失敗にする） | DevCommands が空でない |  |
| 157 | `TestBoundaryJobDependencies` | 製品側だけと開発側だけのパッケージの集まりが空でない |  |
| 188 | `TestBoundaryJobDependencies` | この GOOS のビルドに、確かめるパッケージがある |  |
| 219 | `TestBoundaryEveryPackageInOneJob` | 2 つのジョブの一覧が空でない |  |
| 257 | `TestBoundaryDeclarations` | 根の宣言が空でない |  |
| 283 | `TestBoundaryDeclarations` | モジュールが 1 つ以上のコマンドを持つ |  |
| 374 | `TestBoundaryNoHiddenReads` | go list が、この環境のパッケージを出した |  |
| 401 | `workTreeGoFiles` | 作業ツリーに Go のファイルがある |  |

### `internal/fixprguard/gitstate_test.go`（6 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 289 | `TestBaselineDetectsChange` | 編集の前は compareState が通る |  |
| 341 | `TestBaselineIgnoresIndexAndFetchHead` | fetch が FETCH_HEAD を書いた |  |
| 355 | `TestBaselineIgnoresIndexAndFetchHead` | ステージし直しでインデックスのバイトが変わった |  |
| 552 | `TestOtherBranchConfigIgnored` | 編集が、設定のファイルを変え、一覧を変えない |  |
| 555 | `TestOtherBranchConfigIgnored` | 編集が一覧を変える |  |
| 964 | `TestHooksLoopAndInfoNonDirRecorded` | 編集の前は CheckState が通る |  |

### `internal/fixprroute/fixprroute_test.go`（0 件）
このファイルにはない。使う補助にあるものは、末尾の「テストの補助」の表に挙げる。
### `cmd/fixprguard/main_test.go`（10 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 98 | `TestReviewerFlag` | 正しい引数が --reviewer を持つ |  |
| 261 | `TestGhTargetEnvRejected` | usesGH が、台本の行と合う |  |
| 381 | `TestPreviousBaselineRejected` | 今の基準が v4 で、10 個の欄を持つ |  |
| 433 | `TestConfigStopOmitsNames` | 隠す値が、どれも git config --list にある |  |
| 974 | `TestBeginOutputFenced` | 偽の区切りが、ほかの nonce を使う |  |
| 1262 | `TestStopKinds` | 止まる種類ごとに、状況がある |  |
| 1271 | `TestStopKinds` | 状況の数が、止まる種類の数と同じ |  |
| 1320 | `TestPostTextMentionExitsUsage` | replyArgs が --body-file を持つ |  |
| 1799 | `entryDigests` | ダイジェストを読む記録のファイルがある |  |
| 2417 | `TestRunInProcessDir` | 連結した worktree の .git のファイルが gitdir の行である |  |

### `internal/devguard/deadcode_test.go`（2 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 779 | `TestMakeDeadcodeScope` | deadcode を直接走らせた隔離の実行が通る |  |
| 783 | `TestMakeDeadcodeScope` | フィクスチャが、どの関数も 1 つの根だけから届くようにしている |  |

### `internal/devscripts/high_review_decision_test.go`（9 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 128 | `markersPlanWith` | 見本が、置き換える ': opus' の値を持つ |  |
| 149 | `singlePlanWith` | 見本が、置き換える ': sonnet' の値を持つ |  |
| 179 | `markersPlanWithFencedValue` | 見本が、囲む ': opus' の行を持つ |  |
| 198 | `markersPlanWithTwoValues` | 見本が、2 つにする ': opus' の行を持つ |  |
| 210 | `replaceMappingSection` | 対応の節がある |  |
| 214 | `replaceMappingSection` | 対応の節の後に見出しがある |  |
| 225 | `replaceContextRow` | 行の置き換えが文書を変えた |  |
| 263 | `mappingValidTableWithout` | 役割の行が除かれた |  |
| 553 | `TestHighReviewDecision` | alsoAbsent の名前が、どれもケースに当たる |  |

### `internal/devscripts/cross_check_state_docs_test.go`（4 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 112 | `TestCrossCheckStateCheckInfoInLinkedWorktree` | 次の繰り返しの前に、info の部分が基準に戻った |  |
| 152 | `TestCrossCheckStateCheckBlock` | git status が skip-worktree の変更を示さない | ○ |
| 235 | `TestCrossCheckStateCheckBlock` | git が入れ子の .git のパスを一覧に出さない |  |
| 244 | `TestCrossCheckStateCheckBlock` | 見張るパスで、git status が変わらない | ○ |

### テストの補助（5 件）

| 場所 | 関数 | 前提 | 使う対象のファイル |
|---|---|---|---|
| `internal/fixprguard/test_helpers_git.go:430` | `requireNonRoot` | root でない（権限の失敗が起きる） | `gitstate_test.go` |
| `cmd/fixprguard/test_helpers.go:551` | `validBaseline` | テストの基準のトークンが解析できる | `cmd/fixprguard/main_test.go` |
| `cmd/fixprguard/test_helpers.go:562` | `requireNonRoot` | root でない（同上） | `cmd/fixprguard/main_test.go` |
| `internal/fixprroute/test_helpers.go:40` | `readPlanWords` | plan_words.txt のどの行も '=' を持つ | `fixprroute_test.go` |
| `internal/fixprroute/test_helpers.go:46` | `readPlanWords` | plan_words.txt がすべての語を持つ | `fixprroute_test.go` |

対象のファイルに 78 件、テストの補助に 5 件ある。

**数えなかったもの:**

-   **準備の失敗の扱い:** `t.Fatal(err)` のような準備の失敗、ツールが `PATH` にないときの扱い（`internal/devguard/deadcode_test.go:691` の `t.Skip` を含む）。
-   **表の整合の検査:** ケースの名前の重複などである。
-   **`internal/snapshottest` の共有の状態の整合の検査。**
-   **結果の確かめ:** スタブが走ったかどうかのように、期待する結果の表に入っているものは、結果の確かめとして扱った。

## 変更履歴

- 2026-12-04 承認（isseis、#1334）
- 2026-12-04 draft への戻し：`mergepr` を変えないことにし、PR を 4 つに分け、見込みと覚え置きを直した（#1340）
- 2026-12-05 承認（isseis、#1340）
- 2026-12-06 セッション中の再承認：修正版 measure.sh による選定コミットの再計測値で 2.1〜2.4・1.2・8 章・付録 A の値を置き換えた（isseis、#1348）
- 2026-12-06 draft への戻し：関数の対応をパッケージと名前に変え、push で送るコミットの要約と、読めないインデックスの扱いを定めた（#1348）
- 2026-12-06 承認（isseis、#1348）
- 2026-12-09 セッション中の再承認：batch に送らない問いを今のコマンドで読むのをやめ、`errGit` にした（isseis、#1373）
- 2026-12-10 draft への戻し：01_requirements.md の決定の変更に伴う；3.3 と 7 章の AC-19 の確かめに、AC-19 の例外に当たる期待の変更を除くことを足した（#1373）
- 2026-12-10 承認（isseis、#1373）
- 2026-12-14 セッション中の再承認：F-002 の計測と最後の PR の全体の CPU 時間を `-race` なしで測ることにした（1.2.2）（isseis、#1412）
- 2026-12-14 セッション中の再承認：PR-4 の実測をもとに目標を 80% にし、予備の手段を足さないことにした（1.2.2 の決定 2）（isseis、#1412）
