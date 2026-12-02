# 設計への申し送り（0152）

要件定義の段階で挙がった設計事項である。`02_architecture.md` は、各項目にとった方法、または当てはまらない理由を記録する。

## H-01: 起動スクリプトが渡す環境と、git が読む設定の食い違い

起動スクリプトは、`PATH`・`HOME`・`TMPDIR` だけを残して環境を空にし、`GIT_` で始まる変数を消す（`.claude/commands/_lib/decide-launcher.sh` の冒頭）。シェル版のブロックは、セッションの環境のまま `git config --list` を走らせていた。そのため、`XDG_CONFIG_HOME` や `GIT_CONFIG_GLOBAL` などで読む設定のファイルが、セッションの後の git とツールとで食い違いうる。`config` パートが、セッションの git が読む設定を表すようにする方法を決める。例えば、必要な変数だけを起動スクリプトが通す案や、違いを受け入れる危険として記録する案がある。関連: AC-03・AC-29。

## H-02: `index` パートを、インデックスを書かずに求める方法

シェル版は、インデックスの写しを一時ファイルに作り、`GIT_INDEX_FILE` でそれを指して `git write-tree` を走らせていた。`decide` は「ファイルを書かない」と約束している（`internal/decide/decide.go` の冒頭のコメント）。キャッシュされたツリーを含めて比べる方法を決める。例えば、インデックスのファイルのバイトを直接ハッシュする案や、一時ファイルを `decide` の約束の例外とする案がある。関連: AC-03・AC-13。

## H-03: 共有のパッケージの置き場所と、`fixprguard` が git を使わずに読む場所

`fixprguard` は、git ディレクトリの場所をファイルだけから求め（`internal/fixprguard/gitstate.go` の `locateGitDirs`）、`info` のファイルを git を走らせずに読む。設定を基準値と比べる前に git を走らせないためである（同 `CheckState` のコメント）。`info` の 4 つのファイルを `--git-path` の場所で読むとき、この順序を保つ方法を決める（`sparse-checkout` は worktree ごとの git ディレクトリにあり、ほかの 3 つは共有の git ディレクトリにある）。共有のパッケージの名前と置き場所、起動スクリプトの `EXTRACT_PATHS` に足すパスも決める。関連: AC-19・AC-22。

## H-04: 状態チェックのサブコマンドが、hook と filesystem monitor を起動しない仕組み

シェル版は、`settings`・`info`・hooks を git より先に読み、git は `core.fsmonitor=false` で走らせていた。`fixprguard` は `cmdrunner.GitHardening` を使う。状態チェックのサブコマンドが、どの手段で AC-11・AC-12 を満たすかを決める。`decide` がすでに使う git の起動の仕方（`internal/decide/git.go`）との関係も決める。

## H-05: ビルドの時間の測定

起動スクリプトは、コマンドの実行ごとのビルドキャッシュを使う。1 回のレビューの実行での呼び出しの回数（起動の前、出口、commit の直前ごと）と、キャッシュのない最初のビルド・ある場合のビルドの時間を測り、記録する。関連: 4.1。
