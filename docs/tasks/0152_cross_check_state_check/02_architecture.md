# アーキテクチャ設計書：クロスチェックの状態チェックを Go で書き直し、fixprguard の比べる処理とまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-03 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `cafd2735`（`origin/main`）で確かめた。本書の `file:line` は、この commit での行番号である。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。

本書は、要件書 6 章の用語（状態チェック・パート・基準のハッシュ）を、要件書と同じ意味で使う。そのほかに、次の用語を使う。

-   **状態チェックのサブコマンド:** `decide` の新しいサブコマンド `worktree-state`。worktree の状態を 11 のパートのハッシュにして出力する（3.2）。
-   **ハッシュの 11 行:** 状態チェックのサブコマンドが成功したときに標準出力に出す、パートごとの `<part> <sha256>` の 11 行（3.2.1、AC-01）。
-   **共有のパッケージ:** `internal/gitstate`。状態チェックのサブコマンドと `fixprguard` が共有する読み取りを置く新しいパッケージである（3.1）。
-   **エントリの記録:** パスにあるもの 1 つについて、F-001 が定める項目（存在しないこと、種類、権限のビット、symlink の向き先とたどった先、通常のファイルの中身）をハッシュに書き込むこと。共有のパッケージが行う（3.1.3）。
-   **「記録」と「記録のファイル」:** 本書で「記録」と書くのは、ハッシュに欄を書き込むことである。`fixprguard` が git ディレクトリに書く `fixprguard-ignored-begin` などのファイルは、「記録のファイル」と呼んで区別する。
-   **出口:** ワーカーが終わった直後に行う状態チェックの呼び出し。出口の後の commit の直前の呼び出しとは別である。
-   **固定したコミット:** 1 回のレビューの実行で、ワーカーを起動する前の状態チェックの呼び出しが使った `origin/main` のコミット ID。その実行の状態チェックの呼び出しは、どれもこのコミットで行う（AC-32）。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **測るだけで、比べない。** 状態チェックのサブコマンドは、11 のパートのハッシュを出すだけである。基準と比べること、どのパートを比べるか（AC-35）、違ったときに止めることは、今と同じく手順が受け持つ。引数をとらず（AC-06）、出力の形はシェル版と同じなので、手順の側の比べ方は変わらない。
-   **同じ読み取りと記録は、1 つの実装にする。** `info`・hooks・監視の一覧の当てはめと、エントリの記録は、共有のパッケージに置き、状態チェックと `fixprguard` の両方がそこから呼ぶ（AC-28）。一方で、ツールごとの規則は、それぞれのツールに残す。入れ子のリポジトリのたどり方、`.claude/`・`.agents/` の下の `.git` の扱い、`fixprguard` の対象のファイルの上限と記録の仕方がそれに当たる（AC-26 の 3 つ目）。
-   **git が開くファイルは、git より先に読む。** `info` のファイルと git ディレクトリの場所は、それらを開く git（`status` など）を走らせる前に、ファイルだけから読む。`info` に FIFO が置かれても、状態チェックは待たずに失敗する（AC-12）。この順序は、`fixprguard` の `CheckState`（`internal/fixprguard/gitstate.go:583`）と同じ考え方である。
-   **全部とれたときだけ出力する。** 11 のパートを全部求めてから、まとめて出力する。途中で失敗したら、標準出力には何も書かない（AC-09・AC-20）。手順が一部だけの結果を基準のハッシュにすることはない。
-   **受け付けない形は直さずに拒む。** git の出力のうち形を解釈するものは、要件書 4.2 節の形だけを受け付け、それ以外は失敗にする。読めないものを空のファイルとして扱わない（AC-09）。
-   **既存の部品を使い回す。** 再利用するのは次のものである。
    -   git の大域の選択肢: `cmdrunner.GitHardening`（`internal/cmdrunner/git.go:19`）。
    -   コマンドの実行: `cmdrunner.NewOS` と、標準エラーへの出力を失敗にする `StderrIsFailure`（`internal/cmdrunner/runner.go:38`〜`:57`）。
    -   起動スクリプトとその取り出し・隔離・ビルドの規則（`.claude/commands/_lib/decide-launcher.sh`）。
    -   `fixprguard` の読み取りの関数（3.1 で共有のパッケージに移す）。

### 1.2. 設計の際に決めたこと（2026-12-03）

決定のうち、人に尋ねて決めたのは 6・8・12 である。それ以外は、要件・申し送り・確かめた結果（1.4）・設計のレビューを踏まえて、設計の際に決めた。

1.  **サブコマンドの名前と置き場所:** `decide` のサブコマンド `worktree-state` とし、`internal/decide/worktree_state.go` に置く。契約は、ほかのサブコマンドと同じく、そのファイルの冒頭のコメントに書く（`docs/dev/conventions/dev_tools.md` の Rule 4）。
    -   **理由:** 判定のサブコマンドと区別しやすい名前にする。パートの名前と同じ語（`state`）だけでは、何の状態か分からないためである。
    -   **ADR:** なし。名前と置き場所はこのタスクの中で閉じる。
2.  **共有のパッケージ:** 新しいパッケージ `internal/gitstate` を作り、起動スクリプトの `EXTRACT_PATHS`（`.claude/commands/_lib/decide-launcher.sh:49`）に足す。標準ライブラリだけに依存させ、`internal/decide` と `internal/fixprguard` のどちらにも依存しない（申し送り H-03）。
    -   **理由:** どちらかのツールのパッケージに置くと、もう一方がそのツール全体に依存する。`decide` が `internal/fixprguard` に依存すると、起動スクリプトが取り出してビルドするパスに `fixprguard` 全体が加わる。
    -   **ADR:** なし。共有のパッケージにすることは、[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定 6 がすでに定めている。名前はこのタスクの中で閉じる。
3.  **`info` の 5 つのファイルの場所は、git を使わずにファイルから求める（申し送り H-03）:** 共有のパッケージが、`.git` のファイルと `commondir` のファイルから、worktree ごとの git ディレクトリと共有の git ディレクトリを求める。そのうえで、`info/sparse-checkout` を worktree ごとの git ディレクトリに、ほかの 4 つ（`info/exclude`・`info/attributes`・`info/grafts`・`shallow`）を共有の git ディレクトリに置く。状態チェックと `fixprguard` の両方がこの場所を使う。状態チェックは、さらに git の答え（`git rev-parse --git-dir --git-common-dir` と、5 つのファイルそれぞれの `git rev-parse --git-path <name>`）が、共有のパッケージの求めた場所と同じことを確かめ、違えば失敗する。比べ方は 3.2.4 に書く。
    -   **理由:** `fixprguard` は、設定を基準値と比べる前に、`git config --list` のほかの git を起動しない（AC-25）。そのため、`info` の場所はファイルから求める必要がある。状態チェックも同じ関数で求めれば、`info` の場所の規則が一つになる（AC-28）。git の答えとの照合は、状態チェックで AC-24 の「git が `--git-path` で示す場所」を保つための守りである。照合の git（`rev-parse`）は、`info` のファイルを開かない（1.4）。照合は、5 つの場所を git に尋ねる呼び出しを 1 回足すだけである。
    -   **前提とその根拠:** git は、`--git-path` の場所を、環境変数（`GIT_DIR`・`GIT_COMMON_DIR`・`GIT_GRAFT_FILE` など）と git ディレクトリの場所から決める。`core.worktree` などの設定では動かない。どちらのツールも `GIT_` で始まる変数を消して git を走らせる（起動スクリプトの冒頭、`cmdrunner.GitEnv` の `internal/cmdrunner/git.go:36`）。そのため、git ディレクトリの場所が同じなら、5 つの場所も同じになる。この対応は、1.4 のとおり手元の git で確かめ、テストでも固定する（7.1）。
    -   **ADR:** なし。ADR-0050 の決定 6 が定める「`--git-path` の場所で比べる」の実現の方法で、このタスクの中で閉じる。
4.  **git の環境と選択肢（申し送り H-01・H-04）:** 状態チェックの git は、`decide` の判定のサブコマンドの環境（`internal/decide/git.go:46` の `gitEnv`）を使わない。次の環境で走らせる。
    -   変数は、`Invocation` の `PATH`・`HOME`・`TMPDIR` と、`LC_ALL=C`・`GIT_OPTIONAL_LOCKS=0`・`GIT_TERMINAL_PROMPT=0`・`GIT_NO_LAZY_FETCH=1`・`GIT_ALLOW_PROTOCOL=`（空）だけである。設定のスコープを無効にする変数（`GIT_CONFIG_NOSYSTEM`・`GIT_CONFIG_GLOBAL`・`GIT_ATTR_NOSYSTEM`・`GIT_GRAFT_FILE`）は付けない。
    -   git は、どれも作業ツリーの最上位をディレクトリにして走らせる。呼び出し元のディレクトリで走らせると、`ls-files` が下の階層の項目しか出さず、`flags` と `watched` が一部しか記録されないためである（1.4）。
    -   選択肢は、`cmdrunner.GitHardening()`（`internal/cmdrunner/git.go:19`）の `-c` の選択肢（`core.fsmonitor=false` で filesystem monitor を止めるものなど）と `--no-pager` に、助言を止める `-c` の 2 つ（決定 7）を足したものである。`GitHardening` の `--no-replace-objects` は付けない。どちらの選択肢の並びを `decide` の中でどう組み立てるかは、計画で決める。
    -   **理由:** 設定のスコープを無効にしないので、git はセッションの git と同じく、システム・利用者の全体・リポジトリ・worktree の設定と、それらが include するファイルを読む（AC-14）。graft のファイルも読む（AC-15）。`GIT_NO_LAZY_FETCH` と空の `GIT_ALLOW_PROTOCOL` は、partial clone で足りないオブジェクトを取りに行く通信を止める（AC-19）。どちらも、読む設定のスコープは変えない。`GIT_NO_LAZY_FETCH` は git 2.44 から効く。それより古い git では、空の `GIT_ALLOW_PROTOCOL` だけが通信を止める。`--no-replace-objects` を付けないのは、要件書 F-001 がパートの求め方をシェル版と同じとし（シェル版は replace ref を通して読む）、ADR-0014 の決定 1 も「状態チェックのサブコマンドは、それらを含めてセッションの git と同じものを読む」と定めるためである。replace ref の追加と削除は、`replace` のパートが記録する。
    -   **hook を起動しないこと（AC-16）:** 次の 2 つによる。
        -   `write-tree` は、写しのインデックスを書き込むときに `post-index-change` の hook を走らせる（1.4）。そのため、`write-tree` の呼び出しにだけ、一時ディレクトリの中の空のディレクトリを指す `-c core.hooksPath=<空のディレクトリ>` を付ける。`hooks` のパートは別の呼び出し（`rev-parse --git-path hooks`）で場所を求めるので、この `-c` の影響を受けない。
        -   ほかのサブコマンド（`rev-parse`・`config`・`for-each-ref`・`symbolic-ref`・`ls-files`・`status`）は、`GIT_OPTIONAL_LOCKS=0` のもとではインデックスを書かず、hook を走らせない（1.4）。
    -   **テストでの固定:** どちらも、キャッシュされたツリーを無効にしたインデックスを使うテストで固定する（7.2）。キャッシュされたツリーが有効なままでは、`write-tree` がインデックスを書かず、hook の起動を確かめられないためである。
    -   **ADR:** なし。要件書と ADR-0050 の決定 6 が定めた「セッションの git と同じものを読む」の実現の方法である。
5.  **パートを求める順序:** 作業ツリーの最上位を `git rev-parse --show-toplevel` で求めた後、git ディレクトリの場所と `info` のファイルを、ファイルだけから読む。次に、設定・hooks を読み、最後に `status` などの、`info` のファイルや設定を読んで動く git を走らせる（3.2.4）。出力の順序は、求める順序と関係なく、AC-01 の順序である。
    -   **理由:** `info` の場所に FIFO が置かれても、git が待つ前に失敗できるようにするためである（AC-12）。`rev-parse --show-toplevel` は `info` のファイルを開かない（1.4）。
    -   **ADR:** なし。
6.  **`index` のパートは、`TMPDIR` に作る一時ディレクトリで求める（申し送り H-02。人に尋ねて決めた）:** 状態チェックのサブコマンドは、呼び出し元の `TMPDIR` に、権限 0700 の一時ディレクトリを作る。そこにインデックスのファイルを写し、その写しを `GIT_INDEX_FILE` で指して `git write-tree` を走らせる（hook を止める `-c` は決定 4）。一時ディレクトリは、サブコマンドが自分で終わるときは、どの終わり方でも消す（シグナルで止められたときと、返らない読み込みを待つのをあきらめたときは残りうる。5.2）。これを `decide` の「ファイルを書かない」約束（`internal/decide/decide.go:9`）の唯一の例外とする。なお、`write-tree` はオブジェクトの格納場所にオブジェクトを足すが、これは AC-18 が許す。
    -   **理由:** `git write-tree` は、`GIT_OPTIONAL_LOCKS=0` でも、cache-tree を足してインデックスを書き直す（1.4）。インデックスをそのまま渡すと、作業ツリーの git ディレクトリを書き換え、AC-18 に反する。写しを使えば、シェル版と同じく、インデックスのエントリとキャッシュされたツリーの両方を、インデックスを書かずに記録できる。
    -   **採らなかった案:** インデックスのファイルを Go で解析し、エントリとキャッシュされたツリーを読む案（形式 v2〜v4・split index・sparse index への対応が要り、コードが大きい）。`write-tree` をやめて `ls-files -s` だけを記録する案（キャッシュされたツリーの偽装を見落とし、パートの意味が変わる。要件書 2.3 節に反する）。
    -   **ADR:** [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1 を更新する。`decide` の「ファイルを書かない」約束は `decide-tool.md` と `decide.go` にあり、以後のサブコマンドも縛るためである。
7.  **git の標準エラー（申し送り H-05）:** 状態チェックの git は、どれも `StderrIsFailure` で走らせ、標準エラーへの出力を失敗にする。状態に関わらない助言は、`-c advice.graftFileDeprecated=false` と `-c advice.sparseIndexExpanded=false` で、出さないようにして呼ぶ。この 2 つのほかに除くものはない。
    -   **理由:** コマンドラインの `-c` は、どの設定ファイルの値よりも優先される。そのため、ワーカーが設定で助言を出すように変えても、失敗の判定は緩まない。知らない助言や警告は、失敗の側に倒れる。新しい git が別の助言を出すようになったら、`origin/main` のツールを直す PR で `-c` を足す。
    -   **ADR:** なし。
8.  **`git status` が起動する clean フィルタは受け入れる（人に尋ねて決めた）:** `git status` は、アトリビュートで指定され、設定で定義された clean フィルタを起動する（1.4）。状態チェックはこれを無効にしない。
    -   **起きること:** ワーカーが仕込んだフィルタは、出口の呼び出しの `git status` の中で実際に起動する。比べるのはサブコマンドが終わった後のセッションなので、起動そのものは防げない。サブモジュールがあれば、`git status` はサブモジュールの中の `git status` も走らせ、サブモジュールの設定のフィルタも起動しうる。どのパートもサブモジュールの設定・`info`・hooks を記録しない。そのため、すでにあるサブモジュールの設定にフィルタを足すことは、どのパートにも現れない。
    -   **理由:** 新しいフィルタのコマンドを定義するには、git が読む設定を変える必要がある。上位のリポジトリの設定は `config` のパートが記録するので、その変更は手順の比較で止まる（サブモジュールを足すことも、`index` と `status` のパートに現れる）。すでにあるサブモジュールの設定に足したフィルタは見つけられず、受け入れる危険とする。このリポジトリには今サブモジュールがない。起動されたフィルタは、ワーカーが自分で走らせられるものと変わらず、ワーカーが残したプロセスと同じ種類の危険である。基準の時点からあるフィルタ（利用者の git-lfs など）は、利用者が自分で設定したものである。フィルタを無効にすると、lfs が管理するファイルがいつも変更ありと表示され、その後の書き換えを `status` のパートで見落とす。
    -   **採らなかった案:** 設定の一覧にあるフィルタを、すべて `-c filter.<name>.clean=` などで空にする案。
    -   **ADR:** ADR-0050 の決定 6 の「受け入れる危険」に追記する。状態チェックが守る範囲の前提だからである。
    -   **要件書との関係:** 要件書 F-003 は、状態をとること自体がワーカーの仕込んだものを実行してはならないとする。この決定は、clean フィルタについてその例外を受け入れる。要件書の文の扱いは、決定 16 と同じく本書の PR のレビューで決める。
    -   **書き方の注意:** フィルタを起動しないとは書かない。比較で止まる範囲と、見つけられない範囲（受け入れる危険）を分けて書く。
9.  **時間と出力の上限（AC-22・要件書 4.2 節）:** 状態チェックのサブコマンドは、全体に 5 分の期限を持つ。git の呼び出しは、その期限を持つ `context.Context` で、プロセスグループの先頭として走らせ（`cmdrunner.Options` の `ProcessGroup`・`WaitDelay`）、期限で止めるときは、git が起動した子のプロセスも止める。解釈せずにハッシュをとる git の出力も含め、git の呼び出し 1 回の標準出力の上限を 64 MiB とし、超えたら失敗する。ファイルの数と大きさには上限を設けない（要件書 4.2 節）。
    -   **理由:** このリポジトリの worktree では、`git ls-files` が 1,950 項目、無視されたファイルの一覧が 4,759 項目で（1.4）、どちらも 1 MiB に届かない。64 MiB は、その 60 倍以上の余裕を持つ。期限の 5 分は、`fixprguard` の git の上限（`gitTimeout` の 2 分、`internal/fixprguard/gitstate.go:28`）の倍より長く、ワーカーの上限（30 分）より十分短い。
    -   **`decide` を起動する前の、起動スクリプトの待ち:** 起動スクリプトは、`decide` を起動する前に自分の git（`rev-parse`・`cat-file`）を走らせ、それらには期限がない。`.git/config` が FIFO に置き換えられると、そこで待つ（1.4）。手順が起動スクリプトを取り出す `git rev-parse`・`git show` も同じく待つ。そのため、手順は状態チェックの呼び出しの各行を、ハーネスのコマンドの時間の上限を 10 分にして走らせ、時間切れを失敗と同じに扱う（3.5.1）。Claude Code は、上限を過ぎたコマンドを止めずにバックグラウンドに移すので、手順はそのコマンドをハーネスの停止の操作（Claude Code では `TaskStop`）で止めてから止まる（`mergemain.md` の step 7 の `make ext-install` と同じ扱い）。起動スクリプトは変えない（要件書 2.3 節）。
    -   **ADR:** なし。
10. **止まったまま返らない読み込みの扱い:** パートを求める処理は、別の goroutine で走らせる。サブコマンドは、期限に少しの猶予を足した時間だけ待ち、終わらなければ失敗として終わる。そのとき、処理していたパートの名前を示す。この形は、`fixprguard` の `collectTargetsWith`（`internal/fixprguard/ignored.go:273`）と同じである。一時ディレクトリは、処理の goroutine が返るときに消す。待つのをあきらめたときは、サブコマンドも消すことを試みる。読み込みが返らないまま残った一時ディレクトリは、5.2 の受け入れる危険とする。
    -   **理由:** ネットワークのファイルシステムを指す symlink などでは、ファイルの読み込みを取り消せないので、`context.Context` の期限だけでは返らないことがあるためである。
    -   **ADR:** 残った一時ディレクトリは、ADR-0014 の決定 1 の例外の文と、ADR-0050 の決定 6 の受け入れる危険に含める。
11. **手順の呼び出しの形（AC-32）:** 状態チェックの呼び出しは、`_lib/decide-tool.md` に、ほかのサブコマンドの呼び出しとは別の形として書く。ワーカーを起動する前の呼び出しだけが `refs/remotes/origin/main` を解決し、そのコミット ID を固定したコミットとして、基準のハッシュと一緒にセッションの文脈に持つ。以後の呼び出しは、毎回、固定したコミットから起動スクリプトを新しいスクラッチパッドのファイルに取り出し直して走らせる。実行の識別子は、そのコマンドの実行のもの（ほかの `decide` の呼び出しと同じ）を使う（3.5.1）。
    -   **理由:** 起動の前と後で同じツールの出力を比べるためである。実行の識別子を同じにすると、同じ実行の前の `decide` の呼び出しのビルドキャッシュを使える（1.4 の実測）。
    -   **引き換えにするもの:** その実行のビルドキャッシュのディレクトリは、ワーカーが動いている間も存在し、場所が分かる。ワーカーがそれを狙って書き換えやすくなる。ただし、新しいディレクトリを使っても、同じユーザーが書き換えうる `PATH` の Go が残るので、穴は閉じない。ADR-0050 の決定 6 の受け入れる危険（道具の改ざん）に含まれる。
    -   **時間の上限と Antigravity:** 状態チェックの呼び出しは、ハーネスのコマンドの時間の上限を 10 分にして走らせる（決定 9）。Antigravity では、ワーカーを起動する前の呼び出しのモードを、ADR-0055 の決定 3 のとおりに決める（標準のサンドボックスで先に試し、拒まれたときだけ昇格する）。同じレビューの実行のそれ以後の呼び出しは、そのモードで走らせ、失敗しても別のモードで呼び直さない。
    -   **Antigravity のモードの理由:** 最初から昇格すると、ワーカーが仕込んだ clean フィルタ（決定 8）が、サンドボックスで済んだはずのセッションでもサンドボックスの外で起動する。モードを決めるのはワーカーを起動する前なので、ワーカーはその決定を変えられない。出口で昇格して呼び直すと、基準と出口で見えるファイルが違い、誤った停止や見落としになる。サンドボックスに拒まれて昇格したセッション（外部の worktree など）では、出口の呼び出しも昇格したまま走り、仕込まれたフィルタはサンドボックスの外で起動する。これはシェル版の今の振る舞いと同じで、受け入れる危険とする。
    -   **ADR:** 呼び出しの形は、ADR-0014 の決定 1 と ADR-0050 の決定 6 が、要件定義の段階ですでに定めている。Antigravity のモードは、ADR-0055 の決定 3 の「拒まれたときに昇格する」を、状態チェックではレビューの実行の最初の呼び出しに限るので、ADR-0055 の決定 3 に追記する。
12. **エスカレーションの基準 4 の関門の一覧に加える（申し送り H-07。人に尋ねて決めた）:** `pr-review-escalation.md` の基準 4 に挙げるレビューの関門に、状態チェックのサブコマンドと共有のパッケージを加える。手順の文書を変える後の PR（8 章の PR-2）で行う。
    -   **理由:** 状態チェックは、クロスチェックの部分レビュー・上位モデルのレビュー・エスカレーションの 3 つの手順を守る関門である。その変更は、関門の変更として PR レビューを勧めるべきである。
    -   **ADR:** なし。既存の一覧に項目を足すだけで、エスカレーションの判断の仕組みは変えない。
13. **`fixprguard` の設定の一覧の読み方の共有:** `git config --list -z` の出力を項目に分け、名前を区切る処理（`internal/fixprguard/configlist.go:29` の `configListDigest` が使う `nextConfigEntry`・`splitConfigName`）を、共有のパッケージに移す。項目の形（`--show-origin` で元のファイルが付く形か、付かない形か）は、呼び出し元が列挙型で宣言する。どのブランチの設定を比べるかは、それぞれのツールが決める。
    -   **理由:** 要件書は `config` のパートを共有の範囲に含めていない。ただし、項目の分け方は同じなので、同じ処理をもう 1 つ書くと DRY に反する。状態チェックの `config` は、今のシェル版と同じく値だけを記録するので（要件書 4.2 節の「設定の一覧」の形）、元のファイルの付かない形で呼ぶ。
    -   **ADR:** なし。
14. **`fixprguard` の失敗の出力は変えない:** 共有のパッケージは自分の番兵のエラーを返し、`fixprguard` はそれを今までと同じ `ErrGitFailed` の規則の名前（`read info`・`read hooks`・`read config` など）に包み直す。共有に移す `openRegular` も、`fixprguard` の中では今と同じエラーを返すように包む。
    -   **理由:** AC-29 は、`fixprguard` の観測できる振る舞いの差分を、`info`・hooks の記録と基準値の版に限る。止まったときの診断の文も、その外にある。
    -   **ADR:** なし。
15. **無視されたファイルの一覧の形の検査も共有する:** `fixprguard` の `parseIgnoredListing`・`validListedPath`（`internal/fixprguard/ignored.go:327`〜`:362`）を共有のパッケージに移し、状態チェックも使う。`fixprguard` は、共有のパッケージの番兵のエラーを今の `errListIgnoredShape` に包む。
    -   **理由:** 要件書 4.2 節の形は、今の `fixprguard` の検査と同じである。同じ処理をもう 1 つ書くと DRY に反する。
    -   **ADR:** なし。
16. **失敗の理由を、決まった語で示す:** 標準エラーの 1 行目に、失敗の種類とパートに加えて、決まった語の集まりから選んだ理由を示す（4.2）。パス・値・git の標準エラーは、今までどおり出さない。
    -   **理由:** 失敗の原因を探す手がかりにするためである。例えば `timeout`・`locate`・`link-to-dir` は、原因の候補を絞る。`stderr` は、新しい git の助言（決定 7）とワーカーの書き換えによる警告のどちらでも出るので、見分けるには手で git を走らせ直す必要がある。どの語も、決まった英単語で、外から来た文字を含まない。
    -   **要件書との関係:** 要件書 4.2 節は、標準エラーに出すのを「失敗の種類とパートの名前だけ」とする。理由の語はこれに 3 つ目の要素を足す。要件書の目的（ファイルの中身・値・パスを出さないこと）は、決まった語だけを足すので保たれる。要件書の文の扱いは、本書の PR のレビューで決める。
    -   **ADR:** なし。

### 1.3. なぜ今の仕組みでは足りないか

今のシェル版（`.claude/commands/_lib/cross-check-review.md:802` の「The state check」）を直して使い続ける案は、次の理由でとらない。

-   シェル版の弱点（要件書 1 章）は、`shasum` とコマンド置換の組み合わせから来る。読めないことと存在しないことを分け、ファイルの種類を確かめ、FIFO を待たずに開くには、`stat` の出力を解釈し、開き方を変える必要がある。macOS と Linux で `stat` の書式が違い、bash 3.2 でそれを正しく書くのは難しい。
-   同じ規則を `fixprguard` が Go で持っている。シェル版を直しても、二つの実装が残り、`info` と監視の一覧の定義がずれ続ける（要件書 1 章の 5 つの違い）。
-   開発ツールは Go で書いてテストを付けるという規約（`dev_tools.md` の Rule 1）に合わない。シェル版の今のテスト（`internal/devscripts/cross_check_state_docs_test.go`）は、文書からブロックを抜き出して走らせるので、壊して確かめる範囲が限られる。

### 1.4. 確かめたことと実測（H-06）

2026-12-03 に、git 2.50.1（Apple Git-155）、Go 1.27.1、Apple M3 Pro の macOS で確かめた。測ったときの負荷平均は 10〜17 で、ほかのセッションが並行して動いていた。

**git の動作。**

| 確かめたこと | 結果 | 本書での使い方 |
|---|---|---|
| linked worktree（この worktree）での `git rev-parse --git-path` の答え | `info/sparse-checkout` と `index` は worktree ごとの git ディレクトリ（`.git/worktrees/issue-1297/`）に、`info/exclude`・`info/attributes`・`info/grafts`・`shallow`・`hooks` は共有の git ディレクトリ（`.git/`）にある | 決定 3 |
| 5 つの `info` の場所をすべて FIFO にしたリポジトリの、下の階層から走らせた git | `rev-parse --show-toplevel`・`config --list -z`・`rev-parse --git-dir --git-common-dir` は待たずに終了コード 0 で終わった（`--git-path` の 5 つを足した呼び出しも、待たずに 0 で終わった。設計のレビューで確かめた）。`status --porcelain` は止まり、5 秒の alarm で終わった | 決定 3・5 |
| インデックスに足した直後（cache-tree が無効）の `GIT_OPTIONAL_LOCKS=0 git write-tree` | インデックスのファイルが書き直された（190 バイトから 209 バイト、更新時刻も変わった） | 決定 6 |
| キャッシュされたツリーが無効なインデックスの写しへの `GIT_OPTIONAL_LOCKS=0 GIT_INDEX_FILE=<写し> git -c core.splitIndex=false write-tree` | hooks のディレクトリの `post-index-change` が起動した。`-c core.hooksPath=<空のディレクトリ>` を足すと起動しなかった。同じ条件の `git status`・`git ls-files -s` は起動しなかった | 決定 4 |
| 下の階層から走らせた `git ls-files -z --others --ignored --exclude-standard`・`git ls-files -v` と `git rev-parse` | `ls-files` は下の階層の項目だけを出した。`rev-parse --git-common-dir` は、下の階層からは相対パスで答えた（設計のレビューで確かめた） | 決定 4、3.2.4 |
| `.git/config` を FIFO にしたリポジトリの `git rev-parse --show-toplevel` | 待ち続けた（設計のレビューで確かめた） | 決定 9 |
| アトリビュートで指定し、設定で定義した clean フィルタがあるときの `git status --porcelain` | フィルタのコマンドが起動した。`-c filter.<name>.clean=` を付けると起動しなかった | 決定 8 |
| サブモジュールの設定だけで定義した clean フィルタがあるときの、上位のリポジトリの `git status --porcelain=v1 -z --untracked-files=all --ignore-submodules=none` | フィルタが起動した。サブモジュールの filesystem monitor は、`-c core.fsmonitor=false` が子に渡るので起動しなかった（設計のレビューで確かめた） | 決定 8 |
| `core.splitIndex=true` のリポジトリでの、写しへの `-c core.splitIndex=false` の `write-tree` | git ディレクトリに新しいファイルはできなかった。`sharedindex.*` の更新時刻は変わった（`git status` なども同じく変える）（設計のレビューで確かめた） | 3.2.5 |

**ビルドの時間（申し送り H-06）。** `origin/main`（`cafd2735`）から起動スクリプトを取り出し、存在しないサブコマンドで呼んで、起動スクリプトの全体の時間を測った（`decide` は使い方の誤りで 1 を返す）。新しい実行の識別子での 1 回目が、キャッシュのないビルドである。

| 測った回 | キャッシュのないビルド | キャッシュのあるビルド |
|---|---|---|
| 1 回目の組 | 3.88 秒 | 1.32 秒・5.01 秒 |
| 2 回目の組 | 6.67 秒 | 5.60 秒・4.47 秒・2.37 秒・1.44 秒・1.63 秒 |

負荷の低いときは、キャッシュのある呼び出しが 1.3〜1.6 秒で終わる。高い値は、並行して動くほかのセッションの負荷による。共有のパッケージと状態チェックのサブコマンドが加わっても、ビルドの対象は数ファイル増えるだけなので、桁は変わらないと見込む。実装の後に、同じ方法で測り直して計画書に記録する（8 章）。

**呼び出しの回数。** 1 回のレビューの実行での状態チェックの呼び出しは、起動の前に 1 回、出口に 1 回、出口の後の commit の直前に 1 回ずつである。

| 手順 | 呼び出しの回数 | ビルドキャッシュ |
|---|---|---|
| クロスチェックの部分レビュー・merge の後の確認 | 2 回と、出口の後の commit の数（修正の commit と記録の commit。ふつうは 1〜3） | 同じ実行の前の `review-records` の呼び出しのキャッシュがある |
| 上位モデルのレビュー（`/runplan` から） | 同上（2 つのワーカーは、起動の前の 1 回を共有する） | 同じ実行の前の `high-review` の呼び出しのキャッシュがある |
| 上位モデルのレビュー（`/weakreview` から） | 同上 | 最初の呼び出しはキャッシュがない |
| PR レビューのエスカレーション | 2 回 | 同じ実行の前の `review-records` の呼び出しのキャッシュがある |
| Antigravity の `subagent-role` | ワーカー 1 つにつき 2 回 | 最初の呼び出しはキャッシュがない |

シェル版のブロックは、この worktree で 1 回 0.4〜0.5 秒だった。状態チェックのサブコマンドでは、1 回につきビルドの 1.3〜6 秒ほどが加わり、1 回のレビューの実行で多くて 30 秒ほど延びる。ワーカーの実行（数分から 30 分）に比べて小さいので、要件書 4.1 節を満たす。状態チェックのサブコマンド自体の実行の時間は、実装の後に測って計画書に記録する（8 章）。

### 1.5. 概念モデル

矢印 A → B は、「A が B を使う、または B を出力する」を表す。セッションの文脈には、固定したコミットと基準のハッシュを持つ。パートのハッシュは、ハッシュの 11 行である。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    SESSION["セッション<br>（手順の文書）"]
    CTX[("セッションの文脈")]
    LAUNCHER["起動スクリプト<br>decide-launcher.sh"]
    WS["状態チェックのサブコマンド<br>decide worktree-state"]
    OUT[("パートのハッシュ")]
    GS["共有のパッケージ<br>internal/gitstate"]
    FPG["fixprguard"]
    BASE[("fixprguard の基準値<br>v4")]
    WT[("worktree と git ディレクトリ")]

    SESSION --> CTX
    SESSION --> LAUNCHER
    LAUNCHER --> WS
    WS --> OUT
    WS --> GS
    FPG --> GS
    FPG --> BASE
    GS --> WT
    WS --> WT

    class CTX,OUT,BASE,WT data
    class LAUNCHER enhanced
    class SESSION,WS,FPG enhanced
    class GS newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L3["変える・足す部品"]
        L4["新しいパッケージ"]
    end
    class L1 data
    class L3 enhanced
    class L4 newpkg
```

### 1.6. 実装の際に決めたこと（2026-12-04）

-   **追跡しているファイルの中身を `status` で記録する（人に尋ねて決めた）:** `status` のパートの入力に、`git ls-files -z --deduplicate` の各パスについて、パスとエントリの記録を足す（3.2.2）。パスの一覧は、無視されたファイルの一覧と同じ規則（`gitstate.ValidListedPath`、重ならない）で受け付け、違う形は `shape` の失敗にする。
    -   **理由:** `git status` は、インデックスにある stat の情報が作業ツリーのファイルと合えば、中身を確かめずに変わっていないとみなす。ワーカーは、追跡しているファイルを書き換えた後、インデックスのそのエントリの stat の情報を書き換えた後のファイルに合わせられる。そうすると、`git status`・`git ls-files -s`・`git write-tree` のどれも変わらず、どのパートにも現れない。PR-3 のクロスチェックの部分レビューが、git 2.50.1 で確かめた。キャッシュされたツリーの偽装（設計書の決定 6）と同じ種類の危険で、今のシェル版にも同じ穴がある。
    -   **採らなかった案:** 受け入れる危険として ADR-0050 の決定 6 に記録し、直すのは別の issue にする案。`git hash-object --no-filters --stdin-paths` で中身のハッシュをとる案は、改行を含むパスを渡せないので採らない。
    -   **影響:** 1 回の呼び出しで、追跡しているファイルをすべて読む。この worktree（約 2,000 ファイル、約 47 MB）では、読む時間はビルドの時間に比べて小さい。skip-worktree の印のファイルの中身の変化は、`flags` に加えて `status` にも現れる。
    -   **ADR:** なし。比べるパートの組と受け入れる危険は変わらず、パートの入力の決め方はこのタスクの中で閉じるためである。
-   **追跡しているディレクトリの `.git` を `watched` で記録する（Gemini のレビューの指摘を受け、人に尋ねて決めた）:** `watched` のエントリの集まりに、`git ls-files -z --deduplicate` の各パスの上にあるディレクトリ（最上位を除く）について、その直下で名前が `.git` と case folding で一致するエントリを足す（3.2.6 の項目 4）。一覧は `status` と同じ規則（`parsePathListing`）で受け付け、違う形は `watched` の `shape` の失敗にする。
    -   **理由:** 追跡しているファイルのあるディレクトリの `.git` は、`git status` にも無視されたファイルの一覧にも出ない。そのディレクトリで走る git は、そこをリポジトリとみなし、その設定と hook を読む（要件書「実装の際に決めたこと（2026-12-04）」）。
    -   **採らなかった案:** 受け入れる危険とする案。作業ツリーの全体をたどる案（無視された大きなディレクトリまでたどることになり、追跡していないディレクトリの `.git` は `status` に現れるので、要らない）。
    -   **影響:** 1 回の呼び出しで、追跡しているパスを持つディレクトリ（この worktree では約 400）を 1 回ずつ読む。`.claude/` と `.agents/` の下と重なるパスは 1 回だけ記録する。
    -   **ADR:** ADR-0050 の決定 6 の「比べる道具」に足す。
-   **入れ子のリポジトリの中の `.claude/worktrees/` の下の普通のディレクトリ（Gemini のレビューの指摘を受けて直した）:** 入れ子のリポジトリの中をたどる間に `.claude/worktrees/` の下のディレクトリに出会ったら、直下に `.git` のエントリがあるときだけ、そのディレクトリと `.git` のエントリを記録してその中をたどらない。ないときは、普通のディレクトリとしてたどり続ける（3.2.6 の項目 2）。項目 3 の `.claude/` の下のたどり方と同じで、`.claude/worktrees/` の下の入れ子のリポジトリだけを除くという AC-07a のとおりにする。
-   **サブディレクトリのキャッシュされたツリーの偽装を受け入れる（Gemini のレビューの指摘を受け、人に尋ねて決めた）:** 決定 6 の `write-tree` は根のツリーしか返さないので、根の項目を残してサブディレクトリの項目だけを偽装したインデックスは、どのパートにも現れない。受け入れる危険とする（5.2）。
    -   **理由と採らなかった案:** 要件書「実装の際に決めたこと（2026-12-04）」のとおりである。
    -   **ADR:** ADR-0050 の決定 6 の「受け入れる危険（道具の改ざん）」に足す。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は、「A が B を import する、または起動する」を表す。点線の矢印は、ファイルを取り出す関係を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    DOCS["手順の文書<br>cross-check-review.md など"]
    COMMIT[("固定したコミットのツリー")]
    LAUNCHER["decide-launcher.sh"]
    CMDDECIDE["cmd/decide"]
    DECIDE["internal/decide<br>worktree_state.go"]
    GS["internal/gitstate"]
    CMDRUN["internal/cmdrunner"]
    CMDFPG["cmd/fixprguard"]
    FPG["internal/fixprguard"]
    GIT["git"]

    DOCS --> LAUNCHER
    COMMIT -.->|"取り出す"| LAUNCHER
    LAUNCHER --> CMDDECIDE
    CMDDECIDE --> DECIDE
    DECIDE --> GS
    DECIDE --> CMDRUN
    CMDFPG --> FPG
    FPG --> GS
    FPG --> CMDRUN
    DECIDE --> GIT
    FPG --> GIT

    class COMMIT data
    class CMDDECIDE,CMDRUN,GIT process
    class DOCS,LAUNCHER,DECIDE,CMDFPG,FPG enhanced
    class GS newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["変えない部品"]
        L3["変える・足す部品"]
        L4["新しいパッケージ"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

-   `cmd/decide` は変えない。新しいサブコマンドは `internal/decide` の `runWithErr`（`internal/decide/decide.go:53`）の分岐に足す。
-   起動スクリプトは、`EXTRACT_PATHS` に `internal/gitstate` を足すだけである。契約（終了コード 0〜3、ビルドの失敗の行）は変えない（要件書 2.3 節）。
-   `cmd/fixprguard` は、監視の一覧のパターンを `internal/gitstate` から読むようにガードのテストを変える（3.3）。

### 2.2. コンポーネント配置

| 置き場所 | 置くもの | PR |
|---|---|---|
| `internal/gitstate/` | git ディレクトリの場所、`info` の場所、エントリの記録、hooks の記録、監視の一覧の当てはめ、設定の一覧の項目の分け方、ブロックしない開き方 | PR-1 |
| `internal/decide/worktree_state.go` | 状態チェックのサブコマンド。冒頭のコメントが契約 | PR-1 |
| `internal/decide/decide.go` | サブコマンドの分岐、パッケージのコメントの約束の例外 | PR-1 |
| `internal/fixprguard/` | 共有に移した関数の呼び出し、基準値の版 `v4` | PR-1 |
| `.claude/commands/_lib/decide-launcher.sh` | `EXTRACT_PATHS` に `internal/gitstate` を足す | PR-1 |
| 手順の文書（`.claude/commands/`） | シェル版のブロックの削除と、状態チェックのサブコマンドの呼び出し | PR-2 |

### 2.3. データフロー

クロスチェックの部分レビューの、起動の前・出口・出口の後の commit の直前の流れを示す。上位モデルのレビューとエスカレーションも、ワーカーの数とパートの組が違うだけで同じ形である。実線の矢印は呼び出しを、点線の矢印は返す値を表す。

```mermaid
sequenceDiagram
    participant S as セッション
    participant L as 起動スクリプト
    participant D as decide worktree-state
    participant W as ワーカー

    S->>S: refs/remotes/origin/main を解決し、固定したコミットとして文脈に持つ
    S->>L: 固定したコミットから取り出して走らせる
    L->>D: ビルドして走らせる
    D-->>S: ハッシュの 11 行（基準のハッシュ）
    S->>S: 基準のハッシュを文脈に持つ
    S->>W: 起動する
    W-->>S: 結果（または時間切れ・エラー）
    S->>L: 固定したコミットから取り出し直して走らせる
    L->>D: ビルド（キャッシュあり）して走らせる
    D-->>S: ハッシュの 11 行
    alt 11 のパートのどれかが違う、または呼び出しが失敗した
        S->>S: 結果を使わず、commit を作らず、呼び出し元のコマンドを止める
    else すべて同じ
        S->>S: 7 つのパートのハッシュを新しい基準として持つ
        loop 出口の後の commit の直前ごと
            S->>L: 固定したコミットから取り出し直して走らせる
            L->>D: 走らせる
            D-->>S: ハッシュの 11 行
            S->>S: 7 つのパートを比べ、違うか失敗なら止める
        end
    end
```

## 3. コンポーネント設計 (Component Design)

### 3.1. 共有のパッケージ `internal/gitstate`（F-005、AC-24〜AC-28、決定 2・3・13・14・15）

#### 3.1.1. 置くもの

共有のパッケージに置くのは、git の状態を記録するために 2 つのツールが同じ規則で読むもの（ファイル・ディレクトリ・git の出力）の読み方である。比べることと、どこまでたどるか・何を失敗にするかというツールの規則は置かない。

`internal/fixprguard` の次の関数を、振る舞いを F-001 に合わせたうえで移す。

| 今の場所 | 移した後に置くもの | 振る舞いの変化 |
|---|---|---|
| `locateGitDirs`（`internal/fixprguard/gitstate.go:189`）と `readSmallFile`（`:257`） | git ディレクトリの場所を求める関数 | なし |
| `gitDirsDigest`（`:280`） | git ディレクトリの場所と設定ファイルの種類の記録 | なし |
| `infoDigest`（`:299`） | `info` の記録 | 比べるファイルが 2 つから 5 つになり、場所が 3.1.2 の規則になる。エントリの記録が 3.1.3 になる |
| `hooksDigest`（`:314`）・`digestEntry`（`:357`） | hooks の記録 | エントリの記録が 3.1.3 になる（symlink の向き先の権限のビットが加わる） |
| `digestPath`（`:372`）・`digestPathType`（`:388`）・`fileSHA256`（`:417`） | エントリの記録（`WriteEntry`）と、種類だけの記録（`WriteEntryType`） | `WriteEntry` は 3.1.3 のとおり。`WriteEntryType` は今の `digestPathType` と同じ |
| `writeField`（`internal/fixprguard/threads.go:431`） | 欄の書き込み（`WriteField`） | なし。`fixprguard` のほかの呼び出し（`threads.go`・`changes.go`・`ignored.go` の `targetStateOf`）も共有のものを使う |
| `openRegular`（`internal/fixprguard/gitstate.go:233`） | ブロックしない開き方 | なし。`fixprguard` は薄い包みを残し、今の呼び出し（`write.go:29`・`changes.go:383`・`worktree.go:553`・`ignored.go:596`、`cmd/fixprguard/main.go:725` が使う `OpenRegularFile`）に今と同じエラー（開けないときは OS のエラー、通常のファイルでないときは `ErrGitFailed`）を返す（決定 14） |
| `parseIgnoredListing`・`validListedPath`（`internal/fixprguard/ignored.go:327`〜`:362`） | 無視されたファイルの一覧の形の検査（決定 15） | なし |
| `validOID`（`internal/fixprguard/gitstate.go:140`） | オブジェクト ID の形の検査（`ValidObjectID`） | なし。状態チェックも使う（`decide` の `isHex40` は 40 桁だけを受け付けるので使わない）。digest の検査に使う `validHex` は `fixprguard` に残す |
| 監視の一覧（`internal/fixprguard/ignored.go:43`〜`:110`）、`foldEqual`（`:153`）・`hasFoldSuffix`（`:160`）、`settingsLocalPath`（`:167`）、`goBuildInputSuffixes`（`internal/fixprguard/scope.go:60`） | 監視の一覧の当てはめ、最上位の 2 つのディレクトリの名前（`.claude`・`.agents`）、`.claude/settings.local.json` のパス | なし（状態チェックには AC-26 の変化が生じる）。`fixprguard` の `watchTopDirs` は、ディレクトリの名前を共有のパッケージから受け取り、`errClaudeGitName`・`errAgentsGitName` との組み合わせだけを自分で持つ |
| `nextConfigEntry`・`splitConfigName`（`internal/fixprguard/configlist.go`） | 設定の一覧の項目の分け方（決定 13） | なし |

`fixprguard` に残すものは、次のとおりである。

-   対象のファイル（`ignored`）の記録（`targetEntry`・`linkTarget`・`readTarget`、`internal/fixprguard/ignored.go:528`〜`:610`）。記録の仕方は変えない（AC-28）。
-   無視されたファイルの一覧のたどり方と上限（`selectTargets`・`walkIgnoredDir`・`checkTopDirGitNames`）。
-   `.claude/`・`.agents/` の下の `.git` で失敗にする規則（`errClaudeGitName`・`errAgentsGitName`）。ディレクトリの名前は共有のパッケージから受け取る。
-   設定の一覧のうち、基準値のブランチの digest でブランチの設定を選ぶ規則（`configName.compared`）。

範囲の規則（`internal/fixprguard/scope.go`）は、`goBuildInputSuffixes` を共有のパッケージから参照する。拒否リストの中身は変わらない。

#### 3.1.2. 型と入口

コードの例は、型と入口の形だけを示す。名前は実装で変わりうる。

```go
package gitstate

// Dirs are the per-worktree git directory and the common one, located from
// the .git and commondir files alone, never by running git.
type Dirs struct{ /* unexported fields */ }

// Locate finds the git directories of the work tree whose top is top.
func Locate(top string) (Dirs, error)

// GitDir and CommonDir return the locations as Locate found them: a
// location the files give as absolute stays absolute; a relative one is
// joined with top (commondir's with GitDir), so it is relative when top is ".".
func (d Dirs) GitDir() string
func (d Dirs) CommonDir() string

// InfoFile names one of the files git reads below the git directories.
// The zero value is not a valid InfoFile.
type InfoFile int

const (
	InfoExclude InfoFile = iota + 1
	InfoAttributes
	InfoSparseCheckout
	InfoGrafts
	InfoShallow
)

// InfoFiles lists the five files in the order they are recorded.
func InfoFiles() []InfoFile

// Path is where git rev-parse --git-path puts the file, with no GIT_*
// variable set: info/sparse-checkout in the per-worktree directory, the
// others in the common one. It fails on the zero Dirs and on an InfoFile
// that InfoFiles does not list.
func (d Dirs) Path(f InfoFile) (string, error)

// LocationsDigest records where the git directories are and the type of the
// repository and worktree configuration files, with WriteEntryType.
func LocationsDigest(d Dirs) (string, error)

// InfoDigest records the five info files with WriteEntry and returns what
// it found at each, in InfoFiles order, for a caller whose rule depends on it.
func InfoDigest(d Dirs) (string, []Entry, error)

// DirDigest records the root and every entry below it, each with its path
// relative to root, without following a link below the root. followRoot
// follows the root itself when it is a symbolic link (the hooks directory);
// otherwise a link at the root is recorded as a link (the ops entries).
func DirDigest(h hash.Hash, root string, followRoot bool) error

// HooksDigest is DirDigest of the hooks directory with followRoot.
func HooksDigest(dir string) (string, error)

// Kind is what a path holds, a link followed. The zero value is not a
// valid Kind.
type Kind int

const (
	KindAbsent Kind = iota + 1 // nothing there, or an element is not a directory
	KindUnresolved             // a link with nothing to resolve to, or a loop
	KindRegular
	KindDirectory
	KindOther // FIFO, socket, device
)

// Entry is what WriteEntry found at a path.
type Entry struct{ /* unexported fields */ }

func (e Entry) IsLink() bool   // the path itself is a symbolic link
func (e Entry) Resolved() Kind // what it holds, the link followed

// WriteEntry writes the record of the path into h, as F-001 defines it.
func WriteEntry(h hash.Hash, name string) (Entry, error)

// WriteEntryType writes only a missing marker or the type, following a
// link, as fixprguard's digestPathType does today; it never reads content.
func WriteEntryType(h hash.Hash, name string) (regular bool, err error)

// WriteField writes one field, quoted and ended by a newline.
func WriteField(h hash.Hash, s string)

// IsWatched reports whether a repository-relative slash path is on the
// watch list; FoldEqual is the case folding it uses.
func IsWatched(p string) bool
func FoldEqual(a, b string) bool
func WatchListPatterns() []string
func GoBuildInputSuffixes() []string

// WatchTopDirs lists the top-level directories of the watch list (".claude",
// ".agents"); SettingsLocalPath is ".claude/settings.local.json".
func WatchTopDirs() []string

const SettingsLocalPath = ".claude/settings.local.json"

// ParseIgnoredListing splits git ls-files -z --others --ignored output into
// file items and nested-repository items, rejecting any other shape.
func ParseIgnoredListing(out []byte) (files, dirs []string, err error)

// ValidObjectID accepts a lowercase hex SHA-1 or SHA-256 object ID.
func ValidObjectID(s string) bool

// ConfigListForm declares the shape of a git config --list -z output.
// The zero value is not a valid form.
type ConfigListForm int

const (
	ConfigWithOrigin ConfigListForm = iota + 1 // --show-origin -z
	ConfigValuesOnly                          // -z
)

// ConfigItem is one item of the listing, whole, and its name split at the
// first and last ".".
type ConfigItem struct{ /* unexported fields */ }

func (it ConfigItem) Raw() []byte // the item with its delimiters
func (it ConfigItem) BranchName() (name []byte, ok bool)

// ParseConfigList splits the listing into items, rejecting any other shape.
func ParseConfigList(out []byte, form ConfigListForm) ([]ConfigItem, error)

// OpenRegular opens name without blocking and fails unless the opened file
// is a regular file. follow false refuses a symbolic link.
func OpenRegular(name string, follow bool) (*os.File, error)
```

-   **場所の規則（決定 3）:** `Path` は、`InfoSparseCheckout` を worktree ごとの git ディレクトリに、ほかの 4 つを共有の git ディレクトリに置く。git ディレクトリが 1 つのリポジトリでは、2 つの場所は同じである。
-   **欄の区切り:** `ConfigItem.Raw` は項目を区切りの NUL と改行ごと返し、状態チェックはそれをハッシュに書く。ある設定を前の設定の複数行の値に見せかけて、ハッシュを変えずに済ませることはできない。
-   **列挙型の零値:** `InfoFile`・`Kind`・`ConfigListForm` の零値は、どの値でもない。零値を受け取った関数は失敗する（`CLAUDE.md` の「Declare, don't infer」）。
-   **ツールの規則は呼び出し元に残す:** 監視の一覧に当たるかを答えるのは `IsWatched` だけで、どのファイルを一覧に載せるか、どこをたどるか、何を失敗にするかは、呼び出し元が決める（AC-26 の 3 つ目）。`info` の場所に開けない種類のものがあるときに失敗にする規則（AC-12）も、状態チェックが `InfoDigest` の返す `Entry` を見て決める。`fixprguard` は今と同じく失敗にしない（AC-29）。

#### 3.1.3. エントリの記録（F-001・F-002、AC-08〜AC-13a）

`WriteEntry` は、パスにあるもの 1 つについて、次の欄をハッシュに書き込む。各欄は、`writeField` と同じく引用して改行で区切るので、パスや symlink の向き先の文字で欄の境目は動かない。

| `os.Lstat` の結果 | 書き込む欄 |
|---|---|
| 存在しない（`ENOENT`）、または途中の要素がディレクトリでない（`ENOTDIR`） | `absent` |
| 通常のファイル | 種類、権限のビット（9 ビット）、中身の SHA-256 |
| ディレクトリ | 種類、権限のビット（中身はたどらない。たどるかは呼び出し元が決める） |
| symlink | `link`、向き先の文字列、さらにたどった先の記録（次のどれか）: `os.Stat` で存在しない・ループ・途中がディレクトリでない（`ENOENT`・`ELOOP`・`ENOTDIR`）なら `unresolved`。通常のファイルなら種類・権限のビット・中身の SHA-256。それ以外なら種類と権限のビット |
| FIFO・ソケット・デバイスファイル | 種類、権限のビット（開かない） |
| それ以外の失敗（`EACCES` など） | 書き込まずに `ErrRead` を返す |

-   **ブロックしない読み方:** 通常のファイルの中身は、`OpenRegular` で `O_NONBLOCK` を付けて開き、開いたファイルの種類を確かめてから読む。`lstat` の後に FIFO に置き換えられても待たない（AC-12）。権限のビットも、開いたファイルの `Stat` から読む。`lstat` の後に置き換えられたファイルの、古いビットと新しい中身を組にしないためである。
-   **記録しないもの:** 更新時刻・所有者・大きさ・リンクの数は記録しない（F-001）。
-   **今の `fixprguard` との違い:** `WriteEntry` は、今の `digestPath`・`digestPathType`（`internal/fixprguard/gitstate.go:372`・`:388`）と次の点で違う。`fixprguard` では、`info` と hooks の記録だけがこの違いを受ける（AC-29 の「`info`・hooks のエントリの記録の仕方」）。`config` の設定ファイルの種類の記録は `WriteEntryType` が今のまま行うので、変わらない。
    -   権限のビットを記録する（`info`。hooks は `digestEntry` がすでに記録していた。`:363`）。
    -   symlink のたどった先の権限のビットを記録する。
    -   向き先のない symlink の印が、`dangling` から `unresolved` に変わる。
    -   symlink の先のループと、途中がディレクトリでない symlink は、今は読み込みの失敗で止まる。これからは `unresolved` として記録する（AC-13）。ただし、`info` の `exclude`・`attributes`・`grafts` がループした symlink のときは、git が `status` や無視されたファイルの一覧で「unable to access」の警告を標準エラーに出す（git 2.50.1 で確かめた）。状態チェックは `status` のパートの `stderr` の失敗で止まり、`fixprguard` も無視されたファイルの一覧の失敗で止まる。止まる側に倒れるので、git より先に見つけて失敗にする仕組みは足さない。
    -   パスの途中がディレクトリでないとき（`ENOTDIR`）は、今は失敗で止まる。これからは `absent` として記録する（AC-09）。

#### 3.1.4. hooks の記録（AC-27）

根（hooks のディレクトリ）も、3.1.3 の規則で記録する。存在しないか、途中がディレクトリでなければ（`ENOENT`・`ENOTDIR`）、`absent` を記録して終える。symlink なら、向き先を記録してからたどり、たどった先が存在しない・ループ・途中がディレクトリでない（`ENOENT`・`ELOOP`・`ENOTDIR`）なら、`unresolved` を記録して終える。権限がないなどのほかの失敗は `ErrRead` にする（AC-09・AC-13）。ディレクトリの中は、`DirDigest` が `filepath.WalkDir` で、symlink をたどらずにたどり、各エントリについて、ディレクトリからの相対パスと `WriteEntry` の欄を書き込む。これは今の `hooksDigest` と同じ形で、根とエントリの記録が 3.1.3 になる。今の `hooksDigest` は、根の `ENOENT` だけを `absent` にし、根の `ENOTDIR` とたどった先の `ELOOP`・`ENOTDIR` で失敗する（`internal/fixprguard/gitstate.go:317`〜`:337`）。状態チェックの `ops` も、同じ `DirDigest` を、根の symlink をたどらずに使う。

#### 3.1.5. 監視の一覧（AC-26）

監視の一覧の項目と当てはめ方は、今の `fixprguard`（`internal/fixprguard/ignored.go:26`〜`:163`）と同じである。大文字と小文字は、Unicode の単純な case folding で同一視し、不正なバイトは同じバイトとだけ等しい。状態チェックには、ASCII の小文字化から単純な case folding への変化が生じる（AC-26 の 1 つ目）。

### 3.2. 状態チェックのサブコマンド `worktree-state`（F-001〜F-004、AC-01〜AC-23）

#### 3.2.1. 契約

`internal/decide/worktree_state.go` の冒頭のコメントに、次を書く。

-   **呼び出し:** `bash <launcher> --run <command-run> <固定したコミット> worktree-state`。サブコマンドは、ほかの引数を受け取らない。引数があれば、標準出力に何も出さずに 1 で終わる（AC-06）。
-   **入力:** 起動スクリプトが走らせたディレクトリ（`Invocation.Dir`）を含む worktree。読むのは、その worktree の作業ツリー、git ディレクトリ、git が読む設定のファイル、`PATH`・`HOME`・`TMPDIR` である。標準入力と `os.Environ` は読まない。
-   **成功:** 終了コード 0 で終わり、標準出力にハッシュの 11 行（`<part> <sha256>` の 11 行）を、`replace`・`ops`・`config`・`info`・`hooks`・`index`・`status`・`head`・`flags`・`watched`・`settings` の順に出す（AC-01）。標準エラーには何も出さない。
-   **失敗:** 1 で終わり、標準出力には何も出さない。標準エラーの 1 行目は 4 章の形である（AC-20・AC-21）。
-   **書くもの:** `TMPDIR` の一時ディレクトリ（決定 6）と、`write-tree` が足すオブジェクトだけである（AC-18）。
-   **通信:** しない（AC-19）。

起動スクリプトを通した終了コードは、起動スクリプトの契約のとおりで、成功が 0、サブコマンドの失敗が 1、起動の失敗が 2、ビルドの失敗が 3 である（AC-23）。

#### 3.2.2. パートの求め方

各パートのハッシュは、下の表の入力を順に書き込んだ SHA-256 である。「エントリの記録」は 3.1.3 の `WriteEntry` を、「ハッシュをとる出力」は git の標準出力のバイトをそのまま書き込むことを指す。

| パート | 入力 | シェル版からの変化 |
|---|---|---|
| `replace` | `git for-each-ref --format='%(refname) %(objectname)' refs/replace` の出力（ハッシュをとる出力） | なし |
| `ops` | worktree ごとの git ディレクトリの `MERGE_HEAD`・`CHERRY_PICK_HEAD`・`REVERT_HEAD`・`BISECT_LOG`・`rebase-merge`・`rebase-apply`・`sequencer` について、名前と `DirDigest`（根の symlink はたどらない） | `ls -lR` の出力（更新時刻・所有者など）をやめ、エントリの記録にする。存在しない名前も `absent` として記録する |
| `config` | `LocationsDigest`（git ディレクトリの場所と設定ファイルの種類）と、`git config --list -z` の項目のうち、ブランチの設定（`branch.<name>.*`）で `<name>` が今のブランチでも `main` でもないものを除いた項目（`ParseConfigList` の `ConfigValuesOnly`） | git ディレクトリの場所と設定ファイルの種類が加わる（F-001）。複数行の値を項目の中にとどめる（AC-05） |
| `info` | `InfoDigest`（5 つのファイル） | `shallow` が加わる。権限のビットと symlink の先の種類・権限・中身が加わる |
| `hooks` | `git rev-parse --git-path hooks` の答えの場所の `HooksDigest` | `ls -ld` の出力をやめ、エントリの記録にする |
| `index` | `git ls-files -s -z` の出力と、写しへの `git write-tree` の出力（どちらもハッシュをとる出力。3.2.5） | なし |
| `status` | `git status --porcelain=v1 -z --untracked-files=all --ignore-submodules=none` の出力（ハッシュをとる出力）と、`git ls-files -z --deduplicate` の各パスについて、パスとエントリの記録を、一覧の順に（1.6） | 追跡しているファイルのエントリの記録が加わる。インデックスの stat の情報を書き換えて `git status` から隠した中身の変化も見つける |
| `head` | `git rev-parse --verify HEAD^{commit}` の ID、`git symbolic-ref -q HEAD` の ref の名前（なければ空）、その ref の `git rev-parse --verify` の ID | なし |
| `flags` | `git ls-files -v -z` の項目のうち、印が `S` か小文字のものについて、印の文字、パス、作業ツリーのそのパスのエントリの記録を、一覧の順に | 権限のビットと種類が加わる。存在しないパスを `absent` と記録する（AC-08）。印の文字を記録する。シェル版は印を捨てていたので、skip-worktree（`S`）を assume-unchanged（`h`）に付け替えても変わらなかった。2 つは `git checkout -- <path>` で手元の変更を守るかどうかが違う |
| `watched` | 3.2.6 のエントリの集まりについて、パスとエントリの記録を、パスのバイト順に | 3.2.6 のとおり |
| `settings` | `.claude/settings.local.json` のエントリの記録 | `ls -ld` の出力をやめ、エントリの記録にする |

-   **今のブランチ:** `config` の今のブランチは、`git symbolic-ref -q HEAD` の答えから `refs/heads/` を除いた名前である。HEAD が切り離されているときは、今のブランチはなく、`main` の設定だけを残す。シェル版も、切り離された HEAD では `main` の設定だけを残していた。
-   **ブランチの設定の判定:** 項目の名前の section が `branch` で subsection があるもの（`ConfigItem.BranchName`）を、ブランチの設定とする。subsection はバイトで今のブランチ・`main` と比べる。`fixprguard` の `configName.compared`（`internal/fixprguard/configlist.go`）と同じ規則で、比べる相手だけが違う。`fixprguard` は基準値が持つブランチ名の digest と比べ、状態チェックは名前そのものと比べるので、比べる関数はそれぞれに置く（決定 13）。

#### 3.2.3. 形を解釈する git の出力

要件書 4.2 節の「形を解釈する git の出力」の形だけを受け付け、それ以外は git の失敗とする。受け付ける形と、その出力を使う場所は次のとおりである。

| 出力 | 受け付ける形 | 使う場所 |
|---|---|---|
| `rev-parse --show-toplevel` | 1 行の絶対パス | 作業ツリーの最上位 |
| `rev-parse --git-dir --git-common-dir --git-path <5 つ>` | 7 行の空でないパス | 決定 3 の照合 |
| `rev-parse --git-path hooks` | 1 行の空でないパス | `hooks` |
| `rev-parse --verify` | 1 行のオブジェクト ID（小文字の 16 進数 40 桁か 64 桁） | `head` |
| `symbolic-ref -q HEAD` | ref の名前 1 行、または終了コード 1 で出力なし | `head`・`config` |
| `ls-files -v -z` | NUL で終わる項目の並び。項目は、印の 1 文字と空白と相対パス | `flags` |
| `ls-files -z --others --ignored --exclude-standard` | NUL で終わる項目の並び。項目は相対パスで、入れ子のリポジトリの項目だけが末尾に `/` を持つ | `watched` |
| `config --list -z` | `ParseConfigList` の `ConfigValuesOnly` の形。空の一覧は拒む | `config` |

相対パスは、`/` で始まらず、空の要素と `.`・`..` の要素を含まず、一覧の中で重複しない。無視されたファイルの一覧は、共有のパッケージの `ParseIgnoredListing` で検査する（決定 15）。`ls-files -v -z` の相対パスも、同じ規則で検査する。オブジェクト ID は `ValidObjectID` で検査する。

#### 3.2.4. 処理の順序（決定 3・5）

1.  引数を確かめる（AC-06）。
2.  `Invocation.Dir` で `git rev-parse --show-toplevel` を走らせ、作業ツリーの最上位を求める。以後の git は、どれも最上位をディレクトリにして走らせ、git が答える相対パスは最上位に対して解く（決定 4）。
3.  共有のパッケージの `Locate` で git ディレクトリを求め、最上位で走らせた `git rev-parse --git-dir --git-common-dir --git-path info/exclude --git-path info/attributes --git-path info/sparse-checkout --git-path info/grafts --git-path shallow` の答えと照合する。比べ方は次の 2 つで、どちらかが違えば git の失敗とする。
    -   **2 つのディレクトリ:** git の `--git-dir`・`--git-common-dir` の答えを最上位に対して絶対パスにし、`Dirs` の 2 つとともに `filepath.EvalSymlinks` で symlink を解いてから、バイトで比べる。macOS の `/var` と `/private/var` のような違いで誤って止まらないためである。2 つのディレクトリは必ず存在するので、解ける。
    -   **5 つのファイル:** `--git-path` の答えを最上位に対して絶対パスにし、git の `--git-dir` か `--git-common-dir` の答え（同じく絶対パスにし、symlink は解かない）に、固定の相対パス（`info/exclude` など、`shallow`）をつないだものと、字句で比べる。どちらのディレクトリにつなぐかは、`Dirs.Path` の規則（3.1.2）と同じである。ファイルとその親のディレクトリ（linked worktree の `info/` など）は存在しないことがあるので、symlink を解かない。
4.  `info` を記録する。5 つの場所のどれかに、FIFO・ソケット・デバイスファイル・ディレクトリ（それを指す symlink を含む）があれば、ここで読み込みの失敗として終える（AC-12）。git は、これらを `status` などで自分で開くためである。
5.  `config` を記録する（`LocationsDigest`、`symbolic-ref`、`config --list -z`）。
6.  `hooks` を記録する（`rev-parse --git-path hooks` と `HooksDigest`）。
7.  `replace`・`ops`・`head` を記録する。
8.  `index`・`flags`・`status`・`watched`・`settings` を記録する。最初に一時ディレクトリを作ってインデックスのファイルを写し（3.2.5）、その後でインデックスを読む git を走らせる。インデックスが FIFO などなら、git が待つ前に失敗にするためである。一時ディレクトリは出口で消す。
9.  11 のパートがそろったら、AC-01 の順に出力する。

`info` を記録した後、`status` を走らせる前に、ワーカーが残したプロセスが `info` の場所を FIFO に置き換えると、`status` が待つ。そのときは、決定 9・10 の期限で失敗する（AC-22）。

#### 3.2.5. `index` のパートの写し（決定 6、AC-02・AC-18）

-   **一時ディレクトリ:** `Invocation.TmpDir`（空なら `/tmp`。起動スクリプトの `${TMPDIR:-/tmp}` と同じで、`os.Environ` は読まない）に、`os.MkdirTemp` で権限 0700 の一時ディレクトリを作る。出口では、成功でも失敗でも消す。
-   **写し:** worktree ごとの git ディレクトリの `index` を、`OpenRegular(<index>, false)` で開いて、一時ディレクトリの `index` に写す。symlink と通常のファイルでないものは、`not-regular` の読み込みの失敗にする。インデックスのファイルが存在しない（`ENOENT`）ときだけ写さない。git は、そのときを空のインデックスとして扱う。
-   **`write-tree`:** `GIT_INDEX_FILE` に写しを指し、`-c core.splitIndex=false` と、一時ディレクトリの中の空のディレクトリを指す `-c core.hooksPath` を付けて `git write-tree` を走らせる（決定 4）。`core.splitIndex=false` は、split index を使うリポジトリでも、git が写しを 1 つのファイルとして書き、git ディレクトリに `sharedindex.*` を作らないようにするためである。git は、そのとき既存の `sharedindex.*` の更新時刻を変える（1.4）。`git status` なども同じく変えるもので、ファイルの一覧と中身は変わらないので、AC-18 は満たす。AC-18 のテストは、ファイルの一覧と中身を比べ、更新時刻は比べない（7.2）。
-   **AC-02:** `ls-files -s` と `write-tree` の出力は、インデックスのファイルの stat の情報に左右されない。`git status` がインデックスを書き直しても、エントリとツリーが同じなら `index` のパートは変わらない。
-   **マージの衝突:** インデックスに衝突中のエントリがあると、`write-tree` は失敗する。そのときは状態チェックも失敗する。シェル版も同じである。手順は、作業ツリーに変更がないときに起動の前の状態をとるので（`_lib/local-cli-review.md` の step 1）、衝突中のエントリが現れたなら、それ自体がワーカーによる変化である。

#### 3.2.6. `watched` のエントリの集まり（F-001、AC-07・AC-07a・AC-07b・AC-26）

`watched` は、次の 4 つで集めたパスの和集合を、パスのバイト順に記録する。同じパスは 1 回だけ記録する。`SettingsLocalPath` とバイトで一致するパスは、どの集め方で見つけても記録しない（`settings` が記録する。AC-26 の 2 つ目）。

1.  **無視されたファイルの一覧の、ファイルの項目:** `IsWatched` が当たり、`SettingsLocalPath` とバイトで一致しないもの（AC-26 の 2 つ目）。`.claude/settings.local.json` は `settings` が記録する。
2.  **入れ子のリポジトリの中:** 一覧の、末尾が `/` の項目ごとに、その中を `filepath.WalkDir` で、symlink をたどらずにたどる。名前が `.git` と case folding で一致するエントリは、そのエントリが `IsWatched` に当たれば記録するが、中へは入らない。そのほかのエントリは、`IsWatched` に当たれば記録する。`.claude/worktrees/` の下の項目（`.claude` と `worktrees` を case folding で比べる）は中をたどらず、項目自体と、その直下で名前が `.git` と case folding で一致するエントリ（`os.ReadDir` で探す）だけを記録する（AC-07a）。たどる途中で `.claude/worktrees/` の下のディレクトリに出会ったときも、直下にそのエントリがあれば同じく記録してたどらず、なければたどり続ける（1.6）。
3.  **`.claude/` と `.agents/` の下の `.git`:** 作業ツリーの最上位の `WatchTopDirs` の 2 つがディレクトリなら、その中を symlink をたどらずにたどる。名前が `.git` と case folding で一致するエントリを記録し、その中へは入らない。上の項目 2 でたどった入れ子のリポジトリの中と、`.claude/worktrees/` の下の入れ子のリポジトリの中は、たどらない。git は、名前が `.git` のディレクトリの中を一覧に出さないので、ここで見つける（AC-07）。最上位の `.claude` や `.agents` が symlink なら、ここではたどらない。無視されていれば上の項目 1 として記録され、ディレクトリを指すなら失敗する。無視されていなければ `status` のパートに現れる。
4.  **追跡しているディレクトリの `.git`:** `git ls-files -z --deduplicate` の各パスの上にあるディレクトリ（最上位を除く）ごとに、その直下で名前が `.git` と case folding で一致するエントリ（`os.ReadDir` で探す。ディレクトリでないか symlink なら探さない）を記録する。git は、追跡しているファイルのあるディレクトリの `.git` を、`status` にも無視されたファイルの一覧にも出さないので、ここで見つける（1.6）。

-   **ディレクトリを指す symlink:** 集めたパスのエントリの記録で、symlink がディレクトリを指していたら（`Entry.IsLink` で `Entry.Resolved` が `KindDirectory`）、読み込みの失敗として終える（AC-07b）。`fixprguard` の `errIgnoredLinkToDir`（`internal/fixprguard/ignored.go:221`）と同じ規則で、実装は別々である（エントリの記録の仕方が違うため）。
-   **上限:** ファイルの数・大きさ・たどるエントリの数に上限を設けない（要件書 4.2 節）。時間は決定 9・10 の期限で抑える。`.claude/worktrees/` の下をたどらないので、ほかの作業のための worktree の `node_modules` などはたどらない。
-   **シェル版との違い:** シェル版は、パスと中身だけを記録し、入れ子のリポジトリの中をたどらず、`.claude/`・`.agents/` の下の `.git` を `find -iname` で ASCII の大文字と小文字だけ同一視して見つけていた。

### 3.3. `fixprguard` の変更（F-005、AC-24・AC-25・AC-27〜AC-29）

-   **共有に移す:** 3.1.1 の表の関数を、共有のパッケージの呼び出しに置き換える。`CheckState`（`internal/fixprguard/gitstate.go:583`）と `Baseline`（`:773`）の順序は変えない。`info` の場所は `Dirs.Path` で求めるので、git を起動しない（AC-25）。
-   **基準値の版:** `baselineVersion`（`:32`）を `v4` にする。欄の数と形は変えない。`ParseBaseline` は、`v3` の基準値を形の違う入力として拒む（AC-29）。
-   **AC-29 の文との関係:** AC-29 は、エントリの記録に加わるのを `info` の権限のビットと symlink が指すものの権限のビットとする。3.1.3 の 5 つの違いのうち、ループした symlink と途中がディレクトリでないパスは、今は `fixprguard` を失敗で止め、これからは記録して通す（`info` の 3 つのファイルのループは、git の警告で今と同じく止まる。3.1.3）。これは AC-29 の文を超える。要件書の AC-12・AC-13 が求める記録の仕方に揃えるためで、扱いは本書の PR のレビューで決める。
-   **観測できる差分:** `info` の比べる範囲（5 つのファイル）と、`info`・hooks のエントリの記録（3.1.3 の「今の `fixprguard` との違い」の 5 つ）と、基準値の版だけである。`config` の設定ファイルの種類の記録は、`WriteEntryType` が今のまま行う。`info` の場所に FIFO などがあっても、`fixprguard` は今と同じく種類を記録し、失敗にしない。引数・出力の形・終了コード・止まったときの規則の名前は変えないので、プロトコル番号は上げない（要件書 2.3 節）。
-   **ガイド:** `docs/dev/guides/fixprguard_guide.md` の 5 章（`begin` などの比べる範囲の説明）、7.1 節（保証の表と監視の一覧）、8 章（止まったときの対処）の `info` と hooks の記述を、5 つのファイルとエントリの記録に合わせる。5 章・8 章のコマンドの例の `v3....` を `v4....` にする。基準値の版が変わるので、利用者が `fixprguard` を `main` から入れ直す必要があることを、ガイドと PR-1 の説明に目立つように書く（プロトコル番号を上げないので、ツールの側は入れ直しを求めない）。
-   **ガードのテスト:** `cmd/fixprguard/docs_test.go` が監視の一覧の表と照合する相手を、`gitstate.WatchListPatterns` にする。`cmd/fixprguard/main_test.go` の基準値の例を `v4` にする。

### 3.4. 起動スクリプト（要件書 5 章）

`EXTRACT_PATHS`（`.claude/commands/_lib/decide-launcher.sh:49`）に `internal/gitstate` を足す。`internal/devscripts/decide_launcher_test.go` は、`cmd/decide` の標準ライブラリ以外の推移的な依存と `EXTRACT_PATHS` が一致することを確かめているので、足さなければこのテストが失敗する。ほかは変えない。

### 3.5. 手順の文書（F-006、AC-30〜AC-35、決定 11・12）

#### 3.5.1. 呼び出しの形（AC-32）

`_lib/decide-tool.md` に「The state check call」の節を足す。

-   **起動の前:** 「The call」の 3 行のとおり `refs/remotes/origin/main` を解決し、その ID を固定したコミットとする。取り出しと実行は、ほかのサブコマンドと同じ形で、サブコマンドを `worktree-state` にする。固定したコミットとハッシュの 11 行を、セッションの文脈に持つ。
-   **出口と、出口の後の commit の直前:** `refs/remotes/origin/main` を解決しない。固定したコミットから、`git --no-replace-objects show <固定したコミット>:.claude/commands/_lib/decide-launcher.sh` で新しいスクラッチパッドのファイルに起動スクリプトを取り出し直し、`bash <そのファイル> --run <command-run> <固定したコミット> worktree-state` を走らせる。前の呼び出しで書き出したファイルは使わない。
-   **実行の識別子:** そのコマンドの実行の `<command-run>`（「The run identifier」）を使う。まだ選んでいない手順（`/weakreview` や Antigravity の `subagent-role` を呼ぶコマンド）は、最初の呼び出しの前に同じ規則で選ぶ。
-   **時間の上限:** どの呼び出しも、`refs/remotes/origin/main` の解決・起動スクリプトの取り出し・起動スクリプトの実行の各行を、ハーネスのコマンドの時間の上限を 10 分にして走らせる。`.git/config` が FIFO なら、取り出しの `git show` も待つためである。上限で切られたら失敗と同じに扱う。ハーネスがコマンドを止めずにバックグラウンドに移したときは、ハーネスの停止の操作で止めてから止まる（決定 9）。Antigravity でコマンドに時間の上限をかけて止める方法は、`_lib/harness-antigravity.md` の `shell-run` に定めがないので、PR-2 の計画で確かめて、そのアダプタに書く（3.5.3）。
-   **Antigravity のモード:** ワーカーを起動する前の呼び出しのモードを、標準のサンドボックスで先に試して決め、同じ実行のそれ以後の呼び出しはそのモードで走らせ、失敗しても別のモードで呼び直さない（決定 11）。
-   **文脈から消えたとき:** 固定したコミットか基準のハッシュが、文脈にそのまま残っていないときは、差分があったときと同じに止める。

#### 3.5.2. 結果の読み方（AC-33・AC-35）

-   **成功:** 終了コードが 0 で、標準出力がちょうどハッシュの 11 行の形（`<part> <sha256>` の 11 行）のときだけ、ハッシュとして使う。終了コードが 0 でも形が違えば、失敗と同じに扱う。
-   **失敗:** 終了コードが 0 以外（ビルドの失敗の 3 を含む）なら、差分があったときと同じに止める。起動の前ならワーカーを起動しない。結果を使わず、commit を作らない。報告には、状態チェックのツールが失敗したことと、起動スクリプトの標準エラーの 1 行目を示し、3 のときは `_lib/decide-tool.md` の「A build failure」の対処を示す。
-   **止まったときの結末:** 手順ごとの差分の結末に従う（AC-33）。クロスチェックの部分レビューと merge の後の確認、エスカレーションでは、呼び出し元のコマンドを止める。上位モデルのレビュー（`/weakreview` から呼ぶ場合を含む）では `stopped-error` を返す。Antigravity の `subagent-role` では、結果を捨てて呼び出し元のコマンドを止める。
-   **比べるパートの組:** 出口の比較では 11 のパートを、出口の後の commit の直前の比較では `replace`・`ops`・`flags`・`config`・`info`・`hooks`・`watched` を比べる。今の「Post-exit comparison」（`.claude/commands/_lib/cross-check-review.md:881`）と同じである。

#### 3.5.3. 変える文書

| 文書 | 変えること |
|---|---|
| `.claude/commands/_lib/cross-check-review.md` | 「The state check」の bash のブロックと、ブロックの文を書き出して走らせる指示を消し、3.5.1・3.5.2 の呼び出しと読み方に置き換える。パートの説明は、ツールの契約を指す形に短くする。「The merge check」などのこの節への参照は、名前が変わらないので変えない |
| `docs/dev/guides/review_system.md` | 4.2 節の「判定のツール `decide` が決めること」に、ワーカーの前後で状態が変わったかを求めるハッシュを足す（全体像の水準の事実なので、同じ PR で直す） |
| `.claude/commands/_lib/high-review.md` | `:34` と `:467` の「ブロック」の記述を、状態チェックの呼び出しに直す |
| `.claude/commands/_lib/pr-review-escalation.md` | step 2 の参照の記述を直す。基準 4 の関門の一覧に、`decide` の `worktree-state` と `internal/gitstate` を加える（決定 12） |
| `.claude/commands/_lib/harness-claude.md` | 8 節の「Worktree state check」の、ブロックの文を文脈に持つという記述を、固定したコミットを文脈に持つという記述に直す。Fail-Closed の記述は残す（AC-34） |
| `.claude/commands/_lib/harness-antigravity.md` | 7 節・8 節の step 5 の、スクリプトの文を文脈に持つという記述を、同じく直す。4 節の rule 3 の「state-check script invoked as `bash <script>`」を状態チェックの呼び出しに直し、状態チェックのモードを最初の呼び出しで決めて変えないこと（3.5.1）を書く。状態チェックの呼び出しの各行に 10 分の時間の上限をかけ、超えたコマンドを止める方法を書く（3.5.1）。git の入力をスクラッチパッドに書き出してから状態をとる順序（step 4・5）は変えない（AC-34） |
| `.claude/commands/runplan.md`・`.claude/commands/crosscheck.md`・`.claude/commands/weakreview.md` | 「The state check」を参照する記述のうち、ブロックを前提にする語句があれば直す |
| `.claude/commands/_lib/decide-tool.md` | 冒頭のサブコマンドの説明、契約の置き場所の一覧（「The contract」）に `worktree-state` を足し、3.5.1 の節（時間の上限を含む）を足す。「It reads no source file of the work tree, writes nothing in the work tree」は起動スクリプトの約束なので変えない |

手順の文書は、ブランチの文書を読み、ツールは `origin/main` からビルドするので、これらは状態チェックのサブコマンドが `main` に入った後の PR で変える（`dev_tools.md` の Rule 4、要件書 4.4 節）。

### 3.6. 規則と文書

| 文書 | 変えること | PR |
|---|---|---|
| `internal/decide/decide.go` のパッケージのコメント | サブコマンドの一覧に `worktree-state` を足し、「writes no files」に決定 6 の例外を書く | PR-1 |
| `docs/dev/conventions/dev_tools.md` | Rule 4 の契約の置き場所の一覧に `internal/decide/worktree_state.go` を足す | PR-1 |
| `docs/dev/conventions/package_reference.md` | `internal/decide` の行に `worktree-state` を足し、`internal/gitstate` の行を足し、`internal/fixprguard` の行を、規則が移ったことに合わせて直す | PR-1 |
| `CLAUDE.md` の「Declare, don't infer」 | 決定のツールの例外（`internal/decide`）の範囲に、`worktree-state` が読む git の出力（`ls-files -v` の印、無視されたファイルの一覧の末尾の `/`、`symbolic-ref` の ref の名前、設定の一覧の項目の名前）を足す。共有のパッケージが内容で選ぶこと（監視の一覧の当てはめ、無視されたファイルの一覧の形、設定の一覧の項目の名前）と、状態チェックが名前で選ぶこと（`.git` の名前、`.claude/worktrees/`）を、同じ例外か新しい例外の範囲に書く。どちらにするかは計画で決める | PR-1 |
| ADR | 3.6.1 のとおり | 本書の PR |

#### 3.6.1. ADR

-   **[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1:** 状態チェックのサブコマンドが、`index` を求めるために `TMPDIR` に一時ディレクトリを作り、自分で終わるときは消すことを、`decide` の「ファイルを書かない」約束の唯一の例外として書く。採らなかった案（インデックスを Go で解析する案、`write-tree` をやめる案）と、経緯の 1 行を足す（決定 6）。
-   **[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定 6:** 「受け入れる危険」に、`git status` が起動する clean フィルタを足す。採らなかった案（フィルタを無効にする案）と、経緯の 1 行を足す（決定 8）。5.2 の、測る間の窓・commit までの窓・後始末の残り・インデックスの写しの書き換えも、受け入れる危険として足す。
-   **[ADR-0055](../../dev/adr/0055-harness-independent-commands.md) の決定 3:** Antigravity の状態チェックの呼び出しのモードを、レビューの実行の最初の呼び出しで決めて変えないことを、例外として足す。経緯の 1 行を足す（決定 11）。


### 3.7. 既存のテストへの影響

| テスト | 影響 | PR |
|---|---|---|
| `internal/fixprguard/gitstate_test.go` | `locateGitDirs`・`infoDigest`・`hooksDigest`・`digestPathType` を直接呼ぶテストは、共有のパッケージのテストに移す。`info` のテストは 5 つのファイルとエントリの記録に合わせて期待を変える | PR-1 |
| `internal/fixprguard/ignored_test.go` | `TestIsWatched`（`:31`）・`TestFoldEqual`（`:132`）・`TestWatchListPatternsMatch`（`:156`）は、共有のパッケージのテストに移す。`TestCollectTargetsWatchedDirGitNames`（`:425`）など、対象のファイルの規則のテストは残す | PR-1 |
| `internal/fixprguard/configlist_test.go` | 項目の分け方のテストは共有のパッケージに移し、ブランチの設定の選び方のテストは残す | PR-1 |
| `cmd/fixprguard/main_test.go`・`cmd/fixprguard/test_helpers.go`・`cmd/fixprguard/docs_test.go` | 基準値の例と、テストの基準値を作る補助（`test_helpers.go:549`）を `v4` に、監視の一覧の照合の相手を `gitstate.WatchListPatterns` にする | PR-1 |
| `internal/devscripts/decide_launcher_test.go` | `worktree-state` の 0 と 1 の終了コードが起動スクリプトを通ることを確かめるケースを 1 つ足す（AC-23）。`EXTRACT_PATHS` に足した `internal/gitstate` との一致は、変更なしで通る | PR-1 |
| `internal/decide/decide_test.go` | サブコマンドの分岐のテストに `worktree-state` を足す | PR-1 |
| `internal/fixprguard/ignored_test.go` の一覧の形のテスト、`threads_test.go`・`changes_test.go` | `parseIgnoredListing` のテストは共有のパッケージに移す。`writeField`・`openRegular` を使うテストは、変更なしで通ることを確かめる | PR-1 |
| `internal/devguard/review_records_test.go` の `TestDecideToolCallForm` | 状態チェックの呼び出しの形を固定する。起動の前の呼び出しだけが `refs/remotes/origin/main` を解決し、出口と commit の直前の取り出しは、固定したコミットの印（例えば `<pinned-commit>`）で書き、その形は `_lib/decide-tool.md` の「The state check call」の節にだけ許す。`bash <launcher> --run <command-run> <commit> worktree-state` を `decideRuns` に、`worktree-state` と `internal/decide/worktree_state.go` を `decideToolNames` と `namesDecideTool` に足す。正確な形は計画で決める | PR-2 |
| `internal/devscripts/cross_check_state_docs_test.go` | シェル版のブロックとともに消す。確かめていたケースは、PR-1 の状態チェックのテストで確かめる（7.3） | PR-2 |

移すテストは、消すテストではなく、同じ関数を新しい場所で確かめるテストである。ただし、`internal/fixprguard` から関数とテストを消す commit は、`CLAUDE.md` の「Deleting a test is a claim that must be checked」に従い、カバレッジの比較を記録する（7.6）。

### 3.8. コンポーネントの責務（新しく作るファイルと変えるファイル）

| ファイル | 責務 | 新規・変更 |
|---|---|---|
| `internal/gitstate/*.go` | git ディレクトリと `info` の場所、エントリ・hooks・`info` の記録、監視の一覧、設定の一覧の項目の分け方、ブロックしない開き方 | 新規 |
| `internal/gitstate/*_test.go` | 上の単体テストと、`--git-path` との照合（7.1） | 新規 |
| `internal/decide/worktree_state.go` | 状態チェックのサブコマンドと契約 | 新規 |
| `internal/decide/worktree_state_test.go` | 状態チェックのテスト（7.2・7.3） | 新規 |
| `internal/decide/decide.go` | 分岐とパッケージのコメント | 変更 |
| `internal/decide/decide_test.go` | 分岐のテスト | 変更 |
| `internal/fixprguard/gitstate.go`・`ignored.go`・`configlist.go`・`scope.go`・`threads.go`・`changes.go`・`write.go`・`worktree.go`・`errors.go` | 共有のパッケージの呼び出しへの置き換え、番兵のエラーの包み（4.1）、`v4` | 変更 |
| `internal/fixprguard/*_test.go` | 3.7 のとおり | 変更 |
| `cmd/fixprguard/docs_test.go`・`main_test.go`・`test_helpers.go` | 3.7 のとおり | 変更 |
| `internal/devscripts/decide_launcher_test.go` | 3.7 のとおり | 変更 |
| `.claude/commands/_lib/decide-launcher.sh` | `EXTRACT_PATHS` | 変更 |
| `docs/dev/guides/fixprguard_guide.md` | 3.3 のとおり | 変更 |
| `docs/dev/conventions/dev_tools.md`・`package_reference.md`、`CLAUDE.md` | 3.6 のとおり | 変更 |
| `docs/dev/adr/0014-deterministic-checks-in-go.md`・`0050-fable-partial-review.md`・`0055-harness-independent-commands.md` | 3.6.1 のとおり | 変更（本書の PR） |
| `.claude/commands/` の 3.5.3 の文書と `docs/dev/guides/review_system.md` | 3.5 のとおり | 変更（PR-2） |
| `internal/devguard/review_records_test.go` | 3.7 のとおり | 変更（PR-2） |
| `internal/devscripts/cross_check_state_docs_test.go` | 消す | 削除（PR-2） |

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 失敗の分類

| 種類 | 起こるとき | 番兵のエラー |
|---|---|---|
| 引数の誤り | `worktree-state` の後に引数がある | `errUsage`（既存。`internal/decide/decide.go:28`） |
| git の失敗 | git を起動できない、git が 0 以外で終わる、子のプロセスが出力を閉じない、標準エラーに出力する、期限を超える、出力の上限を超える、出力が受け付ける形でない（設定の一覧と無視されたファイルの一覧を含む）、`Locate` と git の答えが違う、git ディレクトリを示すファイル（`.git`・`commondir`）がない・形が違う | `errGit`（既存。`:29`） |
| 読み込みの失敗 | 比べるファイル・ディレクトリが存在するのに読めない、`info` の場所に開けない種類のものがある、監視の一覧に当たる symlink がディレクトリを指す、一時ディレクトリを作れない・写せない、読み込みが期限を超えて返らない | `errRead`（新規） |

`errors.Is` で 3 つを見分けられるようにする（要件書 4.2 節の「番兵のエラー」）。共有のパッケージは次の番兵のエラーを返し、2 つのツールは次の表のとおりに包む（決定 14）。`fixprguard` の列は、今それぞれの場所で返しているエラーである（`internal/fixprguard/gitstate.go:193`〜`:220`・`:245`・`:503`〜`:506`・`:561`、`internal/fixprguard/errors.go:72`）。

| 共有のパッケージ | `decide` | `fixprguard` |
|---|---|---|
| `ErrLocate`（`*LocateError`） | `errGit` | `ErrInvalidInput`。`LocateError.Reason` ごとに、今の 6 つの文（`not at the top of a work tree`・`read .git file`・`.git file shape`・`.git is not a directory or a file`・`read commondir file`・`commondir file shape`）のどれかに包む。大きすぎるファイルと通常のファイルでないものは、今と同じく、読んだファイルの読み込みの文になる（`internal/fixprguard/gitstate.go:199`・`:212`） |
| `ErrRead`・`ErrNotRegular` | `errRead` | `ErrGitFailed`（`read config`・`read info`・`read hooks`・`not a regular file` の、呼んだ場所の今の文） |
| `ErrConfigList`・`ErrIgnoredListing` | `errGit` | `ErrGitFailed`（`errConfigList`・`errListIgnoredShape` の今の文） |

`fixprguard` の `CheckState` は、今と同じく、git ディレクトリを求める失敗と設定の一覧の形の失敗を `config` のパートの差分として返す（`internal/fixprguard/gitstate.go:589`〜`:591`・`:611`〜`:612`）。`ErrLocate` と `ErrConfigList` の行の文が出力に出るのは、`Baseline` の失敗のときである。

```go
package gitstate

var (
	// ErrRead: a path exists but cannot be read (permission, I/O).
	ErrRead = errors.New("gitstate: cannot read")
	// ErrNotRegular: a file that must be opened as a regular file is not one.
	ErrNotRegular = errors.New("gitstate: not a regular file")
	// ErrLocate: the .git or commondir file is missing or of another shape;
	// Locate returns it inside a *LocateError.
	ErrLocate = errors.New("gitstate: cannot locate the git directories")
	// ErrConfigList: a git config --list -z output of another shape.
	ErrConfigList = errors.New("gitstate: config list of another shape")
	// ErrIgnoredListing: a git ls-files --others --ignored output of
	// another shape.
	ErrIgnoredListing = errors.New("gitstate: ignored listing of another shape")
)
```

```go
package gitstate

// LocateReason says which rule of Locate failed, so fixprguard can keep its
// own text for each without reading the message. The zero value is not a
// valid LocateReason.
type LocateReason int

const (
	LocateNotTop          LocateReason = iota + 1 // .git is absent at top
	LocateReadGitFile                             // the .git file cannot be read (also too large or not regular)
	LocateGitFileShape                            // the .git file has another shape
	LocateGitNotDirOrFile                         // .git is neither
	LocateReadCommondir                           // the commondir file cannot be read (also too large or not regular)
	LocateCommondirShape                          // the commondir file has another shape
)

// LocateError is what Locate returns on failure; it matches ErrLocate.
type LocateError struct{ Reason LocateReason }

func (e *LocateError) Error() string
func (e *LocateError) Unwrap() error // ErrLocate
```

```go
package decide

// errRead classifies a file or directory the state check could not read.
var errRead = errors.New("decide: a file cannot be read")

// statePart names one of the eleven parts; its order is the output order
// (AC-01). The zero value is no part: a failure before the parts.
type statePart int

// failReason is a fixed word for why the state check failed (4.2).
type failReason int

// statePartError names the part and the reason of a state check failure;
// both print as fixed words, never a path or a value.
type statePartError struct {
	part   statePart
	reason failReason
	err    error // wraps errGit or errRead
}
```

### 4.2. 標準エラーの文

失敗したときの標準エラーの 1 行目は、次のどれかである（AC-21、決定 16）。`<part>` は 11 のパートの名前のどれかで、パートに属さない失敗（最上位と git ディレクトリを求めるところ）では `in part <part>` を付けない。`<reason>` は次の表の語のどれかである。

```text
decide: worktree-state: arguments of another form
decide: worktree-state: git failed in part <part>: <reason>
decide: worktree-state: read failed in part <part>: <reason>
decide: worktree-state: git failed: <reason>
```

パートに属さない失敗は、どれも git の失敗である。`Locate` の読み込みの失敗と照合の違いは `locate`、その間に期限を超えたときは `timeout` になる。

| 種類 | `<reason>` | 起こるとき |
|---|---|---|
| git の失敗 | `exit` | git が 0 以外で終わった |
| git の失敗 | `run` | 終了コードを持たない失敗。git を起動できない、git が終わった後も子のプロセスが出力を閉じない（`exec.ErrWaitDelay`）など |
| git の失敗 | `stderr` | git が終了コード 0 で終わったが、標準エラーに出力した（新しい助言の疑いを含む） |
| git の失敗 | `timeout` | 全体の期限を超えた |
| git の失敗 | `output-cap` | 出力の上限を超えた |
| git の失敗 | `shape` | 出力が受け付ける形でない |
| git の失敗 | `locate` | git ディレクトリを示すファイルがない・形が違う、または `Locate` と git の答えが違う |
| 読み込みの失敗 | `unreadable` | 存在するのに読めない |
| 読み込みの失敗 | `not-regular` | `info` の場所などに、開けない種類のものがある |
| 読み込みの失敗 | `link-to-dir` | 監視の一覧に当たる symlink がディレクトリを指す |
| 読み込みの失敗 | `temp-dir` | 一時ディレクトリを作れない・写せない |
| 読み込みの失敗 | `timeout` | 読み込みが期限を超えて返らない |

ファイルの中身、設定の値、パス、git の標準エラーは出さない。`cmdrunner` が返すエラーは、`ExitError` も、それ以外の文（`internal/cmdrunner/runner.go:135`）も、コマンドの行や標準エラーを含むので、どれも文字列にして出さない（`:89` のコメントと同じ注意）。

### 4.3. 手順の側の扱い

手順は、終了コードと標準出力の形で成功と失敗を見分け、失敗はどれも差分と同じに止める（3.5.2）。標準エラーの 1 行目は報告に示すだけで、その文で振る舞いを変えない。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。変更は開発ツールと手順の文書だけで、拡張と CLI の製品のコードには及ばない（要件書 4.2 節）。

### 5.2. 開発ツールの信頼の境界

前提は要件書 4.2 節のとおりである。ワーカーは同じ OS ユーザーで動き、worktree・git ディレクトリ・スクラッチパッド・ビルドキャッシュ・`TMPDIR`・共有の ref を書き換えうる。状態チェックは、作業ツリーと git の状態の変化を見つけるための仕組みで、サンドボックスではない。

矢印 A → B は、「A が B に対して、ラベルの操作をする」を表す。赤い部品は、信頼の境界の外にあるもの（ワーカー）を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    WORKER["ワーカー<br>（同じ OS ユーザー）"]
    WT[("作業ツリー・git ディレクトリ")]
    CFG[("設定のファイル<br>システム・全体・リポジトリ")]
    CACHE[("ビルドキャッシュ・TMPDIR")]
    REF[("refs/remotes/origin/main")]
    CTX[("セッションの文脈")]
    TOOL["decide worktree-state"]

    WORKER -->|"書き換えうる"| WT
    WORKER -->|"書き換えうる"| CFG
    WORKER -->|"書き換えうる"| CACHE
    WORKER -->|"書き換えうる"| REF
    TOOL -->|"読む"| WT
    TOOL -->|"読む"| CFG
    TOOL -->|"一時ディレクトリを作る"| CACHE
    CTX -->|"固定したコミットを渡す"| TOOL

    class WT,CFG,CACHE,REF,CTX data
    class WORKER problem
    class TOOL enhanced

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["信頼しないもの"]
        L3["変える・足す部品"]
    end
    class L1 data
    class L2 problem
    class L3 enhanced
```

| 脅威 | 対処 |
|---|---|
| ワーカーが、比べる場所のファイルを、読めないもの・種類の違うもの・FIFO に置き換える | 読めないものは失敗にし（AC-09）、種類と向き先を記録し（AC-10〜AC-13a）、FIFO は開かない。`info` の場所の FIFO は、git より先に見つけて失敗にする（AC-12） |
| ワーカーが、追跡しているファイルを書き換え、インデックスのそのエントリの stat の情報を合わせて `git status` から隠す | `status` のパートが、追跡している各パスのエントリの記録を含むので、中身の変化が現れる（1.6） |
| ワーカーが、追跡しているファイルのあるディレクトリに `.git` を作り、そこで走る git に設定や hook を読ませる | `watched` のパートが、そのディレクトリの直下の `.git` のエントリを記録するので、比較で止まる（1.6、3.2.6 の項目 4） |
| ワーカーが、インデックスのキャッシュされたツリーのうち、サブディレクトリの項目だけを偽装する | 受け入れる危険（ADR-0050 の決定 6）。`write-tree` は根の項目が有効ならそれを返すので、どのパートも変わらない。インデックスのバイナリとチェックサムを作り直す必要があり、ビルドキャッシュの書き換えと同じ種類の危険である（1.6） |
| ワーカーが、設定に hook・filesystem monitor・通信を仕込み、状態チェックの git に起動させる | `write-tree` は空のディレクトリを `core.hooksPath` にして hook を止め、ほかのサブコマンドは `GIT_OPTIONAL_LOCKS=0` のもとで hook を走らせない。`core.fsmonitor=false`・`GIT_NO_LAZY_FETCH=1`・空の `GIT_ALLOW_PROTOCOL` で止める（決定 4、AC-16・AC-17・AC-19） |
| ワーカーが、clean フィルタを仕込み、`status` に起動させる（サブモジュールの設定を通すものを含む） | フィルタは出口の呼び出しの中で起動する。フィルタを定義する上位のリポジトリの設定の変化は `config` のパートに現れ（サブモジュールの追加は `index`・`status` に現れ）、手順の比較で止まる。すでにあるサブモジュールの設定に足したフィルタは見つけられない（受け入れる危険）。起動されたフィルタは、ワーカーが自分で走らせられるものと変わらない（決定 8、受け入れる危険） |
| ワーカーが、助言を出す設定で標準エラーを出させる、または助言を消して警告を隠す | 標準エラーへの出力はすべて失敗にし、除く 2 つの助言は `-c` で止める。`-c` は設定ファイルより優先する（決定 7） |
| ワーカーが、`refs/remotes/origin/main` を動かして、出口の比較を別のツールで行わせる | 出口と commit の直前の呼び出しは ref を解決せず、固定したコミットを使う（AC-32） |
| ワーカーが、スクラッチパッドの起動スクリプトの写しを書き換える | 呼び出しのたびに、固定したコミットから新しいファイルに取り出し直す（AC-32） |
| ワーカーが、ビルドキャッシュやビルドしたバイナリ、`index` の写しの一時ディレクトリを書き換え、偽のハッシュを出させる | 受け入れる危険（ADR-0050 の決定 6）。一時ディレクトリは、推測できない名前で権限 0700 に作るが、同じユーザーの書き込みは防げない。ビルドキャッシュの書き換えと同じ種類の危険である |
| 出力から秘密が漏れる | 標準出力はパートの名前とハッシュだけ、標準エラーは失敗の種類とパートの名前と理由の語だけである（4.2） |
| 一時ディレクトリが残る | 起動スクリプトがシグナルで `decide` を止めたときと、読み込みが返らないまま期限で返ったときは、`TMPDIR` に権限 0700 の一時ディレクトリが残りうる。中身はインデックスの写しで、利用者だけが読める。残ることを受け入れる |
| 期限で止めた git の子のプロセスが残る | git はプロセスグループの先頭として走らせ、期限で止めるときはグループごと止める（決定 9）。起動スクリプトがシグナルで `decide` を止めたときは、`decide` が後始末をしないので、git のプロセスグループが残りうる。残ったプロセスと同じく受け入れる危険とする |
| ワーカーが残したプロセスが、状態チェックの始まりを見て、測る間だけ元の状態に戻す | 受け入れる危険（ADR-0050 の決定 6 に足す）。状態チェックは時点の比較で、測る間の外の変化を見つける仕組みではない |
| 出口の後の最後の状態チェックから `git commit` までの間の変化 | 受け入れる危険。`git commit` はセッションの git で、その間はワーカーのプロセスが残っているときにだけ起こる。残ったプロセスと同じ種類の危険である |

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 状態チェックのサブコマンド

```mermaid
flowchart TD
    Start(["呼ばれる"]) --> Args{"引数がない?"}
    Args -->|"いいえ"| FailUsage(["終了コード 1 で終わる<br>引数の誤り"])
    Args -->|"はい"| Top["最上位を求める"]
    Top --> Locate["Locate と<br>git rev-parse の答えの照合"]
    Locate --> Info["info の 5 つのファイルを記録"]
    Info --> InfoOK{"開けない種類のものがない?"}
    InfoOK -->|"いいえ"| FailRead(["終了コード 1 で終わる<br>読み込みの失敗"])
    InfoOK -->|"はい"| Config["config を記録"]
    Config --> Hooks["hooks を記録"]
    Hooks --> Refs["replace・ops・head を記録"]
    Refs --> Rest["index・flags・status・watched・settings を記録"]
    Rest --> Out["ハッシュの 11 行を<br>AC-01 の順に出力"]
    Out --> Done(["終了コード 0 で終わる"])

    Top -.->|"失敗"| FailGit(["終了コード 1 で終わる<br>git の失敗"])
    Locate -.->|"失敗"| FailGit
    Info -.->|"読めない"| FailRead
    Config -.->|"失敗"| FailGit
    Hooks -.->|"失敗"| FailGit
    Refs -.->|"失敗"| FailGit
    Config -.->|"読めない"| FailRead
    Refs -.->|"読めない"| FailRead
    Rest -.->|"失敗"| FailGit
    Hooks -.->|"読めない"| FailRead
    Rest -.->|"読めない"| FailRead
```

実線の矢印は処理の順序を、点線の矢印は、そのステップの失敗で終わる道を表す。図の部品は 1 つの種類だけなので、Legend を置かない。どの失敗でも標準出力には何も出さず、一時ディレクトリを消す。全体の期限（決定 9・10）を超えたときも、そのとき処理していたパートの失敗として 1 で終わる。

### 6.2. 手順の側

```mermaid
flowchart TD
    RunStart(["レビューの実行"]) --> ResolveMain["origin/main を解決し<br>固定したコミットとして持つ"]
    ResolveMain --> PreCall["起動の前の呼び出し"]
    PreCall --> PreCheck{"終了コード 0 で、<br>ハッシュの 11 行が出た?"}
    PreCheck -->|"いいえ"| StopRun(["差分と同じに止める"])
    PreCheck -->|"はい"| LaunchWorker["ワーカーを起動"]
    LaunchWorker --> ExitCall["出口の呼び出し<br>（固定したコミットから取り出し直す）"]
    ExitCall --> ExitCheck{"終了コード 0 で、ハッシュの 11 行が出て、<br>11 のパートが基準と同じ?"}
    ExitCheck -->|"いいえ"| StopRun
    ExitCheck -->|"はい"| NeedCommit{"この後に commit を作る?"}
    NeedCommit -->|"はい"| PostCall["commit の直前の呼び出し"]
    PostCall --> PostCheck{"終了コード 0 で、ハッシュの 11 行が出て、<br>7 つのパートが基準と同じ?"}
    PostCheck -->|"いいえ"| StopRun
    PostCheck -->|"はい"| MakeCommit["commit を作る"]
    MakeCommit --> NeedCommit
    NeedCommit -->|"いいえ"| UseResult(["結果を使う"])
```

矢印は処理の順序を表す。図の部品は 1 つの種類だけなので、Legend を置かない。

## 7. テスト戦略 (Test Strategy)

テストは git と一時ディレクトリを使い、ネットワークに接続しない。各テストは、壊して失敗することを確かめる（`CLAUDE.md` の「Every test must be able to fail for its stated reason」）。

### 7.1. 共有のパッケージのテスト（AC-08〜AC-13a・AC-24・AC-26・AC-27）

-   **`--git-path` との照合（決定 3）:** 通常のリポジトリと linked worktree のそれぞれで、5 つの `InfoFile` の `Dirs.Path` が、`GIT_` で始まる変数を消した `git rev-parse --git-path <name>` の答えと同じことを確かめる。
-   **エントリの記録:** 3.1.3 の表の各行について、記録が変わるべき変更（向き先の変更、同じ中身の別の種類への置き換え、symlink の先の中身と権限の変更、FIFO への置き換え）で変わり、変わるべきでない変更（更新時刻だけの変更）で変わらないことを確かめる。権限のない読み込みで `ErrRead` になることを確かめる。FIFO を開いて待たないことは、テストの時間の上限の中で終わることで確かめる。
-   **hooks とディレクトリの記録:** `HooksDigest`・`DirDigest` について、根が存在しない・途中がディレクトリでない（`absent`）、根の symlink の向き先の変更、根の symlink がループする・たどった先が存在しない（`unresolved`）、`followRoot` が偽なら根の symlink をたどらないこと、中のエントリの追加・削除・権限の変更で変わることを確かめる（AC-27）。
-   **監視の一覧:** `internal/fixprguard/ignored_test.go` から移す表のテストに、KELVIN SIGN を使った `maKefile` の行を足す（AC-26）。
-   **設定の一覧:** `ConfigWithOrigin` と `ConfigValuesOnly` のそれぞれで、受け付ける形と拒む形（区切りの欠けた末尾、空の一覧、空の名前、零値の `ConfigListForm`）を確かめる。

### 7.2. 状態チェックのサブコマンドのテスト（AC-01〜AC-23）

`internal/decide/worktree_state_test.go` は、`Invocation` を組み立てて `runWithErr` を呼び、終了コード・標準出力・番兵のエラーを確かめる。

| AC | テストの形 |
|---|---|
| AC-01・AC-02 | ハッシュの 11 行の順序と形。2 回続けて呼んで同じ。`git status` の後でも `index` が同じ |
| AC-03・AC-04 | 要件書の表の変更を 1 つずつ行い、表のパートが変わり、ほかのパート（`index`・`status`・`head` の組を除く）が変わらないことを、表駆動で確かめる |
| AC-05 | ほかのブランチの ref と設定（複数行の値を含む）、`main` と `origin/*` の ref、stash、worktree の一覧、比べない `info/` のファイルを変えても、どの行も変わらない |
| AC-06 | 引数があると、標準出力が空で 1 |
| AC-07・AC-07a・AC-07b | `.claude/` の下の `.git` のファイル・ディレクトリの追加と削除、入れ子のリポジトリ（`.claude/` の下と `build/`）の中の監視の一覧に当たるファイルの書き換え、入れ子の `.git` の中と `.claude/worktrees/` の下の中の書き換え（変わらない）、`.claude/worktrees/<wt>/.git` の書き換えと `.claude/worktrees/<wt>` の削除（変わる）、ディレクトリを指す symlink（失敗） |
| AC-08〜AC-13a | 7.1 の記録の変化が、実際のパート（`info`・`hooks`・`flags`・`watched`・`settings`）に現れること。`info` の FIFO・ディレクトリで、待たずに失敗すること |
| AC-14・AC-15 | `HOME` を一時ディレクトリにして `$HOME/.gitconfig` の `core.hooksPath`・`core.excludesFile` を変えると、`config` と、`hooks` または `status`・`watched` が変わる。graft のファイルを置くと、`info` が変わって成功する |
| AC-16・AC-17 | `core.hooksPath` を設定しないリポジトリの `.git/hooks/` と、`core.hooksPath` を設定したリポジトリのその場所の 2 つの場合に分けて、すべての hook の名前で印のファイルを作るスクリプトを置き、`core.fsmonitor` にも同じスクリプトを設定する（`core.hooksPath` を設定すると git は `.git/hooks/` を読まないので、1 つのリポジトリで両方を確かめると、片方は落ちえない）。インデックスのキャッシュされたツリーを無効にしてから呼び（`git add` の後に commit しない）、呼んだ後に印のファイルがないことを確かめる。`write-tree` の `-c core.hooksPath` を外すと失敗することを確かめる |
| 下の階層からの呼び出し | 作業ツリーの下の階層の `Invocation.Dir` で呼んでも、最上位で呼んだときと同じハッシュの 11 行になる（決定 4） |
| `Locate` の照合 | `/var` と `/private/var` のように symlink を含む場所の一時ディレクトリのリポジトリと linked worktree で、照合が通る（3.2.4） |
| AC-18 | インデックスのキャッシュされたツリーを無効にしてから呼ぶ（`git add` の後に commit しない。有効なままだと、インデックスに直接 `write-tree` を走らせても何も書かれず、写しを使わない実装でも通るため）。呼ぶ前と後で、作業ツリーと git ディレクトリのファイルの一覧と中身が、オブジェクトの格納場所を除いて同じ（更新時刻は比べない）で、オブジェクトの格納場所にはオブジェクトが足されている。続けてもう 1 回呼び、ハッシュの 11 行が同じ（足したオブジェクトがどのパートも変えない）。`core.splitIndex=true` のリポジトリでも確かめる。`TMPDIR` に一時ディレクトリが残らない |
| AC-19 | ローカルの partial clone で、足りないオブジェクトを取りに行かない（オブジェクトの数が増えない。失敗で終わってよい） |
| AC-20・AC-21 | 壊れたインデックス、読めないディレクトリでの `git status` の警告、受け付けない形の出力を差し込んだ runner で、標準出力が空で 1、標準エラーの 1 行目が 4.2 の形（理由の語を含む）、パスを含まない |
| AC-22 | 期限を小さくする内部の値でテストし、`core.excludesFile` を FIFO にして `status` が待つと、期限で失敗する |
| AC-23 | 起動スクリプトのテスト（`internal/devscripts/decide_launcher_test.go`）に、`worktree-state` の 0 と 1 の終了コードが起動スクリプトを通ることを確かめるケースを 1 つ足す |
| AC-26 の 2 つ目・3 つ目 | 無視された `.claude/Settings.local.json` で `watched` が変わり、`.claude/settings.local.json` では `watched` が変わらない。`.claude/Worktrees/` の下（`core.ignorecase=true`）の書き換えで変わらない |

### 7.3. シェル版のテストのケース（AC-31）

PR-1 で、シェル版のテストのすべてのケースを、状態チェックのサブコマンドのテストで確かめる。

| シェル版のテスト（`internal/devscripts/cross_check_state_docs_test.go`） | ケース | 状態チェックのテスト |
|---|---|---|
| `TestCrossCheckStateCheckInfoInLinkedWorktree`（`:68`） | linked worktree で、`info/refs` と共有の git ディレクトリの `info/sparse-checkout` では `info` が変わらない | AC-05 の行 |
| 同上 | 共有の `info/attributes` に dangling の symlink を置くと変わり、消すと戻る | AC-13 の行 |
| 同上 | worktree の `info/sparse-checkout` と、共有の `info/exclude`・`info/attributes`・`info/grafts` の変更で変わる | AC-03・AC-24 の行（linked worktree で） |
| `TestCrossCheckStateCheckBlock`（`:137`） | skip-worktree のファイルの中身の変更で `flags` が変わり、`git status` は変わらない | AC-03 の行 |
| 同上 | hooks のディレクトリへのファイルの追加で `hooks` が変わる | AC-03 の行 |
| 同上 | replace ref の追加で `replace` が変わる | AC-03 の行 |
| 同上 | `MERGE_HEAD` の追加と中身の変更で `ops` が変わり、ほかのパートは変わらない | AC-03 の行 |
| 同上 | `info/refs` では `info` が変わらず、4 つの `info` のファイルの変更で変わる | AC-05・AC-03 の行 |
| 同上 | `.agents/` の下の無視された `SKILL.md`、`AGENTS.md`・`AGENT.md`・`GEMINI.md`・深い階層の `AGENTS.override.md` で `watched` が変わり、`git status` は変わらない | AC-03 の行 |
| 同上 | `.claude/nested/.git/HEAD`・`.agents/nested/.GIT/HEAD`（`core.ignorecase=true`）・`.agents/lower/.git/HEAD` で `watched` が変わる | AC-07 の行。git が一覧に出さず、3.2.6 の 3 のたどりだけが見つける入力で確かめる。先に git が一覧に出すかどうかを確かめ、出すなら対象を変える（シェル版のテストと同じ注意） |
| 同上 | 壊れたインデックスで失敗する | AC-20 の行 |

### 7.4. `fixprguard` のテスト（AC-24・AC-25・AC-28・AC-29）

-   **`info` の 5 つのファイル:** `begin` の後に、加わった 3 つのファイル（`info/sparse-checkout`・`info/grafts`・`shallow`）のどれかを足すか書き換えると、`check` が `info` で止まることを確かめる。
-   **git を起動しない:** 設定を比べる前の git の呼び出しが `config --list` だけであることを、記録する runner で確かめる（AC-25）。
-   **`v3` の拒否:** `v3` の基準値が `ErrInvalidInput` で拒まれる（AC-29）。
-   **記録の仕方の差分:** `info` のファイルの権限のビットの変更と、hooks の symlink が指すファイルの権限のビットの変更で、`check` が止まる。`config` の設定ファイルの種類の記録が変わらないことは、移す前と後で同じ基準値の `config` の値になることで確かめる（AC-29）。
-   **1 つの実装:** `internal/fixprguard` に、監視の一覧・`info`・hooks・エントリの記録の規則を書いたコードが残らないことは、コードのレビューで確かめる。共有のパッケージの関数を壊すと、`fixprguard` と状態チェックの両方のテストが失敗することで確かめる（AC-28）。

### 7.5. 文書のガードのテスト

-   `cmd/fixprguard/docs_test.go` の監視の一覧の照合（3.3）。
-   `internal/devscripts/decide_launcher_test.go` の `EXTRACT_PATHS` の照合（3.4）。
-   PR-2 で、`internal/devguard/review_records_test.go` の `TestDecideToolCallForm` に、状態チェックの呼び出しの形を足す（3.7、AC-32）。
-   PR-2 で、`cross-check-review.md` から bash のブロックが消えたことは、そのブロックを抜き出すテストを消すので、`diff` の確かめで行う（AC-30）。

### 7.6. テストの削除

-   **PR-1:** `internal/fixprguard` から共有のパッケージに移すテストは、移す先のテストを足す commit と、元のテストを消す commit に分ける。消す commit では `make coverage-compare BASE=<親の commit>` を走らせ、結果を commit メッセージと PR の説明に書く。
-   **PR-2:** `internal/devscripts/cross_check_state_docs_test.go` を消す commit でも、同じくカバレッジを比べる。このテストはシェルのブロックを走らせるので、カバレッジの比較では消失を見つけられない。7.3 の対応を PR の説明に示して確かめる（AC-31）。

## 8. 実装の優先順位 (Implementation Priorities)

`dev_tools.md` の Rule 4 に従い、ツールと手順を別の PR にする（要件書 4.4 節）。

1.  **PR-1（ツール）:**
    1.  共有のパッケージを作り、`fixprguard` の関数とテストを移す（振る舞いを変えない移動）。
    2.  エントリの記録を F-001 に合わせ、`info` を 5 つのファイルにし、`fixprguard` の基準値を `v4` にする。`fixprguard_guide.md` とガードを合わせる。
    3.  状態チェックのサブコマンドを足し、テスト（7.2・7.3）を書く。`EXTRACT_PATHS` に足す。
    4.  `decide.go` のコメント、`dev_tools.md`・`package_reference.md`・`CLAUDE.md` を直す。
    5.  1.4 の方法でビルドの時間を測り直し、計画書に記録する。
    6.  利用者が `fixprguard` を `main` から入れ直すことを、PR の説明に書く（基準値の版が変わるため）。
2.  **PR-2（手順）:** PR-1 が `main` に入った後に、3.5 の文書を変え、シェル版のテストを消す。

PR-1 が `main` に入ってから PR-2 が入るまでは、手順はシェル版のブロックを使い続ける（要件書 4.4 節）。

## 9. 将来の拡張性 (Future Extensibility)

-   **パートを足すとき:** 状態チェックのサブコマンドの出力の行を足すと、手順の「ちょうどハッシュの 11 行」の確かめが失敗するので、ツールと手順を別の PR で変える手順が要る。古い手順のブランチを止めないには、手順の側を「既知のパートを含む」読み方にしてから行を足す。今は足す予定がないので、要件書の「ちょうど 11 行」のままとする（YAGNI）。
-   **`fixprguard` の残りのパートとの共有:** `fixprguard` の `config` のブランチの選び方や、対象のファイルの記録を、状態チェックと揃える必要が出たら、共有のパッケージに足せる。今はツールごとの規則として分けておく（要件書 2.3 節）。
-   **新しい助言:** git が新しい助言を出すようになったら、決定 7 の `-c` に足す。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | とった方法 |
|---|---|
| H-01: 起動スクリプトが渡す環境と、git が読む設定の食い違い | 状態チェックの git は、設定のスコープを無効にする変数を付けずに走らせる（決定 4）。起動スクリプトは変えない。起動スクリプトが消す変数によるずれは、要件書 4.2 節の受け入れる危険のままとする |
| H-02: `index` のパートを、インデックスを書かずに求める方法 | `TMPDIR` の一時ディレクトリに写しを作り、`write-tree` を走らせる。`decide` の約束の例外とし、ADR-0014 を更新する（決定 6、3.2.5）。足したオブジェクトがどのパートも変えないことは、AC-18 のテストで確かめる |
| H-03: 共有のパッケージの置き場所と、`fixprguard` が git を使わずに読む場所 | `internal/gitstate` に置き、`EXTRACT_PATHS` に足す（決定 2）。`info` の 5 つの場所は、git ディレクトリの場所から固定の規則で求める。git の場所の規則は環境変数と git ディレクトリだけで決まり、設定では動かないので、`core.worktree` などは場所を変えない。状態チェックは git の答えと照合する（決定 3） |
| H-04: hook と filesystem monitor を起動しない仕組み | `write-tree` は写しのインデックスを書くときに `post-index-change` を走らせるので、空のディレクトリを `core.hooksPath` にして止める。ほかのサブコマンドは `GIT_OPTIONAL_LOCKS=0` のもとで hook を走らせない。`cmdrunner.GitHardening` の `core.fsmonitor=false` で filesystem monitor を止める。設定のスコープを無効にしないことと両立する（決定 4）。clean フィルタは受け入れる（決定 8） |
| H-05: git の標準エラーの扱い | `StderrIsFailure` で標準エラーへの出力を失敗にし、2 つの助言だけを `-c` で止める。`-c` は設定より優先するので、ワーカーの設定で判定は緩まない（決定 7） |
| H-06: ビルドの時間の測定 | 1.4 に記録した。実装の後に測り直す（8 章） |
| H-07: エスカレーションの基準 4 のレビューの関門の一覧 | 加える。PR-2 で行う（決定 12） |

## 付録 A. 受け入れ基準との対応

| AC | 設計の箇所 | 確かめ方 |
|---|---|---|
| AC-01・AC-02 | 3.2.1・3.2.2・3.2.5 | 7.2 |
| AC-03〜AC-05 | 3.2.2 | 7.2・7.3 |
| AC-06 | 3.2.1 | 7.2 |
| AC-07・AC-07a・AC-07b | 3.2.6 | 7.2・7.3 |
| AC-08〜AC-13a | 3.1.3・3.2.4 | 7.1・7.2 |
| AC-14・AC-15 | 決定 4・7 | 7.2 |
| AC-16・AC-17 | 決定 4 | 7.2 |
| AC-18 | 決定 6、3.2.5 | 7.2 |
| AC-19 | 決定 4 | 7.2 |
| AC-20・AC-21 | 決定 7、3.2.3、4 章 | 7.2 |
| AC-22 | 決定 9・10 | 7.2 |
| AC-23 | 3.2.1 | 7.2（起動スクリプトのテスト） |
| AC-24・AC-25 | 決定 3、3.1.2、3.3 | 7.1・7.4 |
| AC-26 | 3.1.5・3.2.6 | 7.1・7.2 |
| AC-27 | 3.1.4 | 7.1 |
| AC-28 | 3.1.1 | 7.4 |
| AC-29 | 3.3 | 7.4 |
| AC-30 | 3.5.3 | 7.5 |
| AC-31 | 7.3・7.6 | PR の説明 |
| AC-32 | 決定 11、3.5.1 | 7.5（`TestDecideToolCallForm`）と手順の文書のレビュー |
| AC-33 | 3.5.2 | 手順の文書のレビュー |
| AC-34 | 3.5.3 | 手順の文書のレビュー |
| AC-35 | 3.5.2 | 手順の文書のレビュー |

## 変更履歴

- 2026-12-03 承認（isseis、#1310）
- 2026-12-04 セッション中の再承認：追跡しているファイルの中身を status のパートで記録する（isseis、#1333）
- 2026-12-04 セッション中の再承認：追跡しているディレクトリの .git を watched のパートで記録し、サブディレクトリのキャッシュされたツリーの偽装を受け入れる危険とする（isseis、#1333）
