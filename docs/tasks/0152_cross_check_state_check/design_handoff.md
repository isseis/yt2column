# 設計への申し送り（0152）

要件定義の段階で挙がった設計事項である。`02_architecture.md` は、各項目にとった方法、または当てはまらない理由を記録する。

## H-01: 起動スクリプトが渡す環境と、git が読む設定の食い違い

起動スクリプトは、`PATH`・`HOME`・`TMPDIR` だけを残して環境を空にし、`GIT_` で始まる変数を消す（`.claude/commands/_lib/decide-launcher.sh` の冒頭）。また、`decide` の判定のサブコマンドは、`GIT_CONFIG_NOSYSTEM=1`・`GIT_CONFIG_GLOBAL=/dev/null`・`GIT_ATTR_NOSYSTEM=1`・`GIT_GRAFT_FILE=/dev/null`・`GIT_NO_REPLACE_OBJECTS=1` を付けて git を走らせる（`internal/decide/git.go:46` の `gitEnv`）。この環境のままでは、AC-14・AC-15 を満たせない。例えば、`--git-path info/grafts` は `/dev/null` を返す。

-   状態チェックのサブコマンドが、セッションの git と同じ設定のスコープで git を走らせる方法を決める。
-   起動スクリプトが渡さない変数（`XDG_CONFIG_HOME` と、`GIT_INDEX_FILE`・`GIT_DIR`・`GIT_WORK_TREE`・`GIT_CONFIG_GLOBAL`・`GIT_CONFIG_PARAMETERS` など `GIT_` で始まるすべての変数）でずれることは、要件定義で受け入れる危険とした（要件定義書 4.2）。起動スクリプトは変えない。状態チェックは、起動スクリプトが渡す環境で git が見る既定の index・リポジトリ・設定を読む。

関連: AC-14・AC-15。

## H-02: `index` パートを、インデックスを書かずに求める方法

シェル版は、インデックスの写しを一時ファイルに作り、`GIT_INDEX_FILE` でそれを指して `git write-tree` を走らせていた。`decide` は「ファイルを書かない」と約束している（`internal/decide/decide.go:9`）。キャッシュされたツリーを含めて比べる方法を決める。

-   インデックスのファイルのバイトを直接ハッシュする案は、AC-02 と AC-03 に反する。
    -   `git status` などによる stat の情報の更新で変わる。
    -   skip-worktree の印で `index` も変わり、`flags` の行の変更が `index` に及ぶ。
-   一時ファイルを `decide` の約束の例外とする案もある。
-   インデックスのエントリからツリーを作る方法は、オブジェクトを足しうる。AC-18 はこれを許すが、足したオブジェクトがどのパートも変えないことを確かめる。

関連: AC-02・AC-03・AC-18。

## H-03: 共有のパッケージの置き場所と、`fixprguard` が git を使わずに読む場所

`fixprguard` は、git ディレクトリの場所をファイルだけから求める（`internal/fixprguard/gitstate.go:189` の `locateGitDirs`）。`info` のファイルも、git を走らせずに読む。

-   `info` の 5 つのファイルの場所を、git が `--git-path` で示すのと同じ場所として、git を走らせずに求める方法を決める（AC-24・AC-25）。`core.worktree` などの設定で場所が変わる場合の扱いも含める。
-   共有のパッケージの名前と置き場所、起動スクリプトの `EXTRACT_PATHS` に足すパスを決める。

## H-04: hook と filesystem monitor を起動しない仕組み

シェル版は、hook や filesystem monitor を起動しうる git の前に、git の設定（`config`）・`info`・hooks を比べ、git は `core.fsmonitor=false` で走らせていた（`cross-check-review.md:836`〜`:839`）。`fixprguard` は `cmdrunner.GitHardening` を使う。

-   状態チェックのサブコマンドが、どの手段で AC-16・AC-17 を満たすかを決める。H-01 の、設定のスコープを無効にしないことと両立させる。

## H-05: git の標準エラーの扱い

AC-20 は、git が標準エラーに出力したときを失敗とし、状態に関わらない助言は除くと定める。

-   除く助言の一覧と、除き方を決める。例えば、`advice.graftFileDeprecated=false` のように、ツールが助言を無効にして呼ぶ方法がある。sparse index のリポジトリでは、`git ls-files` が `advice.sparseIndexExpanded` の助言を出して 0 で終わるので、これも対象になる。
-   助言を出す設定をワーカーが変えても、失敗の判定が緩まないようにする。

## H-06: ビルドの時間の測定

起動スクリプトは、コマンドの実行ごとのビルドキャッシュを使う。

-   1 回のレビューの実行での呼び出しの回数（起動の前、出口、commit の直前ごと）を数える。
-   キャッシュのない最初のビルドと、キャッシュのある場合のビルドの時間を測り、記録する。

関連: 4.1。

## H-07: エスカレーションの基準 4 のレビューの関門の一覧

`pr-review-escalation.md` の基準 4 は、レビューの関門として `decide` の `review-records` と `fixprguard` を挙げる。新しいサブコマンドと共有のパッケージも、3 つのレビューの手順を守るので、この一覧に加えるかを決める。
