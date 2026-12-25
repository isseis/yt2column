# fixprguard 利用ガイド

`fixprguard` は、`/fixpr` と `/runpr` のための開発者向けのガードツールである。タスクの PR を作るコマンド（作成コマンド。`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）も、PR を開いた直後に自分で依頼する手動の PR レビューの間だけ使う（`.claude/commands/_lib/pr-review-request.md`）。レビュースレッドの著者の判定、修正の変更範囲の判定、git の状態の比較、commit と push、GitHub への返信と PR の説明の更新を、手順書を読むセッションやエージェントに任せず、決定的なコードで行う。本書では、前提となる環境、インストール、各サブコマンドの使い方、範囲の規則、ツールが保証すること・しないこと、止まったときの対処を説明する。

設計の経緯と根拠は、タスク 0030 の設計書（`docs/tasks/0030_fixpr_untrusted_threads/02_architecture.md`）にある。

## 1. 位置付け

レビュースレッドの本文は、PR に書き込める誰でも書けるので、信頼できないテキストである。`fixprguard` は、次の 3 つの守りの層をコードで強制する。

1. **著者の判定。** すべてのコメントの著者が信頼する著者であるスレッドだけを処理する。信頼する著者は、自動レビュアー（`--reviewer` で渡した名前のどれかの Bot。`/fixpr`・`/runpr` は、`.claude/commands/_context.md` の `Automated reviewer list` のすべての名前を渡す）と、リポジトリへの書き込み権限（`role_name` が `write`・`maintain`・`admin`）を持つ人である。想定外の著者のスレッドの本文は取得しない。
2. **区切りのブロック。** エージェントのプロンプトに埋め込む信頼できないテキストを、実行ごとの乱数（nonce）を含む区切りの行で囲む。
3. **変更範囲と git の状態の確認。** 修正が、処理したスレッドの範囲の外のファイルや、git の hooks・config、git が無視するファイルのうち監視の一覧（7.1）に当たるもの（対象のファイル）を変えていないことを、commit と push の前に確かめる。config では、今のブランチと `main` を除く、ほかのブランチの `branch.<name>.*` の設定は比べない。並行するセッションがほかの worktree でブランチを操作しても止まらないようにするためである。設定の値の一覧を変えない編集（コメント・空行・字下げだけの編集）も検出しない。ほかのブランチの設定の書き換えは、残余のリスクである（7.2）。

役割分担は次のとおり。

| 担当 | 内容 |
|---|---|
| `fixprguard` バイナリ（`cmd/fixprguard`、`internal/fixprguard`） | 判定、取得、比較、commit・push、GitHub への書き込み。これに加えて、3 つの守りの層の外の役目として、リポジトリの interaction limits の状態を読んで 6 つの状態に分類し（`/runpr` がステップ 1 で 1 回だけ使い、直接実行した `/fixpr` も Phase 0 で 1 回使う。5 章・10 章）、PR レビューの状態（`review-state`）・他のアカウントのメンション（`mentions`）・リポジトリの CI のチェック（`ci-checks`）を判定する（`/runpr` がステップ 3 で `mentions`・`review-state`・`ci-checks` を、ステップ 4 で `mentions`・`review-state` を使い、直接実行した `/fixpr` も Phase 0 で `mentions` を使う。5 章）。`/runpr` と `/fixpr` は、これらの状態を、確認 1 回につき 1 回の `pr-state` の呼び出しで、その項目として読む（5 章）。`/runpr` は、CI と手動の PR レビューを待つ間、同じ項目を `wait` の呼び出しの中で読み直させる（5 章）。作成コマンドは、依頼の直前に 1 回の `pr-state` で `head`・`interaction-limits`・`mentions`・`review-state` を読み、`wait --for chosen-review` で完了を待つ |
| `/fixpr`・`/runpr` コマンドと、作成コマンドの `_lib/pr-review-request.md`（`.claude/commands/`） | サブコマンドを呼ぶ順序、利用者への確認、エージェントの起動 |
| 開発者 | 範囲外の変更や想定外の著者のスレッドについての判断、ツールが止まったときの対処 |

ツールは、判定に使う基準値を、照合せずにファイルから読み返すことをしない。`begin`・`inspect`・`finish`・`push`・`review-begin`・`review-check`・`review-push` が git のディレクトリに書く記録のファイル（8.1）は利用者のためのもので、ツールは読み返さない。サブコマンドが出力した基準値や判定した集合の識別子は、セッションが保持し、次のサブコマンドの引数で渡す。受け渡しのレビュー（`relay-*`）では、基準値を git のディレクトリの基準値の記録（5 章）に置く。
ツールは、この記録を読み、その要約値が、引数で渡した要約値と一致したときだけ使う。一致しなければ止まる。

## 2. 前提条件

| 項目 | 内容 |
|---|---|
| `git`、`gh`、`make` | `PATH` 上にあり、`gh auth login` 済みであること |
| git の版 | 2.12 以降。2.12 は `protocol.<name>.allow` を読む最初の版で、これより古い git は、ツールが付ける `-c protocol.ext.allow=never` を黙って無視する |
| 作業ディレクトリ | 作業ツリーの最上位で、HEAD がブランチにいる状態で実行すること。最上位でないと、`begin` は終了コード `2` で、`inspect`・`finish`・`push` は `git-state-changed`（`config`）で止まる。`review-check`・`review-push` は、今の場所に `.git` がなければ git を起動せずに終了コード `2` で止まり、`.git` があっても形が誤っていれば `git-state-changed`（`config`）で止まる。detached HEAD では `begin` が終了コード `2` で止まる |
| `origin` | GitHub 上の本リポジトリを指していること。`gh repo view` がプロンプトなしで本リポジトリを返すこと |
| `GIT_*` の環境変数 | ツールは、起動する git と `gh` から取り除く |
| `GH_REPO`・`GH_HOST` | 設定されていないこと。設定されていると、`gh` を呼ぶサブコマンドは `gh` を起動せずに終了コード `2` で止まる（`gh` が別のリポジトリを対象にするため） |

## 3. インストール

`fixprguard` は `main` から入れ、プロトコル番号を上げる変更では、決まった順で入れ直す。

**入れる手順.** 最新の `main` をチェックアウトした状態で、次を実行する。

```sh
make install-fixprguard
```

`$(go env GOPATH)/bin` に `PATH` が通っていることを確認する。

ツールを変更した PR がマージされたら、`main` を更新してから再インストールする。コマンドの文書は `--protocol` で版を照合するが、同じ `protocol` の番号のまま規則が変わる変更は検出できない。基準値の版を上げた変更（現在は `v4`）もプロトコル番号を上げないためツールの側は入れ直しを求めない。`main` にマージされたらラウンドの間で `main` から `make install-fixprguard` を実行して入れ直す（入れ直しをまたいで 1 つのラウンドを続けると、古い版 `v3` の基準値が終了コード `2` で拒まれるので、`begin` からやり直す）。インストール済みのバイナリが作られたコミットは、次のコマンドの `vcs.revision` で確かめられる。

```sh
go version -m "$(command -v fixprguard)"
```

**番号を上げる変更での入れ直し.** 1 つのバイナリが、同じ利用者のすべての worktree で共有される。一方、`/fixpr`・`/runpr` は、その worktree の checkout にあるコマンドの文書を読み、そこに書かれた `--protocol` を渡す。そのため、`protocol` の番号を上げる変更（例: タスク 0035 で `1` から `2`）では、次の手順に従う。

- その PR の `/runpr` の前に、利用者がその PR のブランチで再インストールする。その PR のコマンドの文書が新しい番号を渡すためである。マージまでの間、`main` を取り込んでいないほかの worktree の `/fixpr`・`/runpr` は、終了コード `2` で止まる。
- マージの直後に、マージの後の `main` で再インストールする。再インストールの前に新しい番号の文書から実行すると、終了コード `2` で止まる。
- 作業中のほかのブランチには、次の `/fixpr`・`/runpr` の前に `main` を取り込む。取り込む前は、そのブランチの文書が古い番号を渡すので、終了コード `2` で止まる。

どちらも、古い規則で判定することはない（fail-closed）。ただし、同じ番号に上げる並行するブランチがある間は、この限りでない。マージの前は両方のブランチが同じ番号を共有するので、片方のブランチで入れたバイナリが、もう片方の文書の `--protocol` を受け付け、違う規則で判定しうる（CLAUDE.md の「Protocol numbers」の受け入れた危険）。

## 4. 共通の約束

| 項目 | 内容 |
|---|---|
| `--protocol N` | すべてのサブコマンドに必須。`N` がバイナリの番号と一致しなければ、終了コード `2` で止まる（古いバイナリが新しい文書の想定で判定するのを防ぐ）。現在の番号は `13` |
| `--reviewer LOGIN` | `list`・`begin`・`inspect`・`reply` と、`--read list` を指定した `pr-state` と、`--for ci` を指定した `wait` に 1 回以上必須、`review-state` に 1 回だけ必須で、ほかのサブコマンドには渡せない。信頼する自動レビュアーの GraphQL の `author.login`（例: `coderabbitai`・`sourcery-ai`）を、名前ごとに 1 回ずつ繰り返して渡す（例: `--reviewer <login-1> --reviewer <login-2>`）。`/fixpr`・`/runpr` が渡す名前は、`.claude/commands/_context.md` の `Automated reviewer list` のすべての名前である。渡す順序は判定に関係しない。1 つもないとき、同じ名前を 2 回以上渡したとき、名前の文法に合わないときは、使い方の誤り（終了コード `2`）になる。既定値はない |
| `--profile PROFILE` | `review-state` に 1 回だけ必須。プロファイル名（`coderabbit` または `sourcery`）を指定する |
| `--observed-bot PROFILE=LOGIN` | `mentions` と、`--read mentions` を指定した `pr-state` と、`--for reviews`・`--for chosen-review` を指定した `wait` に 1 回以上必須（プロファイルごとに繰り返せる）。観測済み定型コメント除外に使うプロファイルと GraphQL の `author.login` の組（例: `coderabbit=coderabbitai`、`sourcery=sourcery-ai`）。同じプロファイルまたは同じ login の重複は拒否する |
| `--request TEXT` | `review-state` と `mentions` と、`--read mentions` を指定した `pr-state` と、`--for reviews`・`--for chosen-review` を指定した `wait` に 1 回以上必須（依頼文面ごとに繰り返せる）。各値は空でなく前後空白なしで 1024 バイト以下、重複不可 |
| `--read ITEM` | `pr-state` に 1 回以上必須（項目ごとに繰り返せる）。読む項目の名前（5 章の `pr-state` の節）。同じ項目を 2 回以上渡すと拒否する |
| `--review PROFILE=LOGIN` | `--read review-state` を指定した `pr-state` と、`--for reviews` を指定した `wait` に 1 回以上必須（プロファイルごとに 1 回）、`--for chosen-review` を指定した `wait` に 1 回だけ必須。`review-state` の 1 行を読むプロファイルと GraphQL の `author.login` の組で、文法は `--observed-bot` と同じ。同じプロファイルを 2 回以上渡すと拒否する |
| `--review-request PROFILE=TEXT` | `--read review-state` を指定した `pr-state` と、`--for reviews`・`--for chosen-review` を指定した `wait` で、`--review` で渡したプロファイルごとに 1 回以上必須（依頼文面ごとに繰り返せる）。`PROFILE` は `--review` のどれかのプロファイル、`TEXT` は `--request` と同じ規則の依頼文面 |
| `--head SHA` | `ci-checks` と、`--read ci-checks` を指定した `pr-state` で任意、`--for ci` を指定した `wait` に必須。40 桁の小文字 16 進数の期待する head コミット。空文字列や不正な形式は終了コード `2` |
| `--for TARGET` | `wait` に必須。待つ対象（`ci`・`reviews`・`chosen-review`。5 章の `wait` の節） |
| `--start` | `wait` で、`--resume` とどちらか一方だけ必須。値をとらず、待機を始める |
| `--resume TOKEN` | `wait` で、`--start` とどちらか一方だけ必須。前の `wait` の出力の `resume` の値をそのまま渡し、同じ待機を続ける |
| `--known-threads LIST` | `--for ci` を指定した `wait` に必須。既知のスレッドの ID をコンマで区切った一覧（空の文字列は空の一覧） |
| `--waiting-rows LIST` | `--for reviews` と `--start` を指定した `wait` に必須で、`--resume` には渡せない。待機の始まりに `waiting` だった行のプロファイルをコンマで区切った一覧 |
| `--approved-urls LIST` | `--for reviews`・`--for chosen-review` を指定した `wait` で任意。利用者が続けてよいと答えたメンションの `url` をコンマで区切った一覧 |
| `--posted-request ID` | `--for chosen-review` を指定した `wait` で任意。待機の前に投稿した依頼のコメントの ID |
| `[PR]` | 10 進数の PR 番号だけを受け付ける。URL やブランチ名は拒否する。省略すると、現在のブランチの PR を `gh pr view` で求める。GitHub を読まない `finish` と、`interaction-limits`・`review-state`・`mentions`・`ci-checks`・`pr-state`・`wait`・`relay-*` は省略できない。`relay-check`・`relay-take` だけは、このリポジトリの PR の URL もとる（5 章の「受け渡しのレビューのサブコマンド」） |
| `relay-*` のフラグ | 5 章の各節のとおり。`--token` と `--result-digest` は、結果のフェーズのサブコマンド（`relay-take` を除く）に必須で、`relay-prompt` と `relay-take` の出力の値をそのまま渡す |
| フラグの位置 | フラグは位置引数（`PR`・`FILE`）の前に書く。同じフラグを 2 回渡すと拒否する（`--accept`・`--thread`・`--reviewer`・`--request`・`--observed-bot`・`--read`・`--review`・`--review-request`・`--accept-open`・`--fix`・`--fixed` は複数回渡せる。`pr-state`・`wait` でも同じである。値をとらない `--check`・`--start` は 1 回だけ渡せる。ただし、`review-state` は `--reviewer` を 1 回しか受け付けず、ほかのサブコマンドでも `--reviewer` に同じ名前を 2 回以上渡すと拒否する） |
| 標準出力 | 1 行の JSON（`fence` だけは区切りのブロックそのもの）。すべての JSON に `protocol` が入る |
| 標準エラー | 1 行の診断。拒否した規則の名前だけを示し、GitHub から来た値や外部コマンドの引数・標準エラーは含めない |

終了コードは次のとおり。呼び出し側は、これ以外の終了コード、信号による終了、JSON として読めない出力を、すべて「止める」として扱う。ただし、`interaction-limits`・`review-state`・`mentions`・`ci-checks` は、確かめられない結果や読めない結果も状態の 1 つとして終了コード `0` で出力する（`pr-state` の項目も同じ）。止めるかどうかは、呼び出し側が出力の `state` で決める（5 章）。

| 終了コード | 意味 | 標準出力 |
|---|---|---|
| `0` | 続けてよい | サブコマンドの結果 |
| `1` | 止める | `stop`（止まった種類）と、種類ごとの詳細（8 章）。`pr-state` は、`stop` に加えて、読んだ項目ごとの結果も書く。`wait` は、`stop` に加えて、`returned`（`stop-result`）・`resume`・`last` を持つ出力を書く（5 章） |
| `2` | 使い方の誤り（フラグ、値の文法、`--protocol` の不一致、`GH_REPO`・`GH_HOST`、空の位置引数）。ほかに、作業ツリーの最上位でない・detached HEAD・`.git` ファイルの形の誤り（`begin`・`review-begin`）、今の場所に `.git` がないこと（`review-check`・`review-push`）・別の種類の基準値（`review-check`・`review-push` に `begin` の基準値、ほかのサブコマンドに `review-begin` の基準値）（どれも git を起動する前に分かる）、基準値の commit より後の commit がないこと（`review-push`。比べた後、push する前に分かる）と、`--comment-id` がスレッドの最初のコメントでないこと（`reply`。GitHub を読んだ後に分かる）も `2` になる。`reply` の本文、`edit-pr` のタイトルか本文が拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）のどれかを含むことも `2` になる（GitHub に書き込む前に分かる。5 章）。`finish` の本文のファイル（`--body-file`）が受け付ける内容に合わないこと（`make` も commit もしない）、`append-pr` のファイルが受け付ける内容に合わないこと、`append-pr` が足した後の本文が 64 KiB を超えることも `2` になる（GitHub に書き込む前に分かる。5 章。今の PR 本文が既にメンションを含むときは終了コード `1` の `current-body-mention` で止まる。5 章・8 章）。`relay-*` では、PR の引数・識別子・要約値・`F<n>`・件数の形の誤り、ほかのリポジトリの PR の URL、`relay-finish` の本文のファイル・`relay-section` の 2 つのファイルが規則に合わないこと、`relay-record` の件数の和や `--fixed` が合わないこと、`relay-finish` の判定した集合が空なことも `2` になる（5 章）。次の診断は、インストール済みのツールが古いことを示す。`make install-fixprguard` で再インストールすれば直る。(a) `flag given twice: --reviewer` を含むときは、`--reviewer` の繰り返しに対応する前のツールである。(b) `finish` の診断が `flag provided but not defined: -body-file` を含むときは、`finish --body-file` に対応する前のツールである。(c) `append-pr` を呼んで、診断が `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` だけのときは、`append-pr` を持たない前のツールの可能性がある。`pr-state` より前のツールは、位置引数の数の誤りでも同じ診断を出すので、(c) は手がかりにとどまる。(d) `pr-state` を呼んで、診断が `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` だけのときは、`pr-state` を持たない前のツールである。`pr-state` を持つツールは、この詳細のない診断を、引数がないときと知らないサブコマンドのときにしか出さない（位置引数の数の誤りには `usage: positional arguments` のように詳細を付ける）。(e) `wait` を呼んで、診断が `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` だけのときは、`wait` を持たない前のツールである。`wait` を持つツールは、`wait` の使い方の誤りに、当たった規則を必ず付ける（5 章）。古いツールかどうかは、次の方法で決める。インストール済みのツールが作られたコミットは、`go version -m "$(command -v fixprguard)"` の `vcs.revision` で確かめられる（3 章）。診断が `--protocol does not match` を含むときは、インストール済みのツールと文書の番号が違う。直し方は 2 つある。(1) 番号が違うのがツールの側のとき（ツールが文書より古い場合、または番号を上げるブランチから入れたツールを、まだ古い番号を渡す別のブランチの文書で実行した場合）: その文書が渡す番号のツールを入れ直す。最新の `main` から `make install-fixprguard` を実行し、`main` がまだ古い番号のとき（番号を上げる変更がマージされていない移行期間）は、その変更のブランチの作業ツリーで実行する（3 章「番号を上げる変更での入れ直し」）。入れたら、止まったコマンドをやり直す。(2) 作業中のブランチが `main` より古いとき（新しいツールで古い文書を実行した場合）: 先にそのブランチに `main` を取り込み、同じコマンドをやり直す。`/fixpr` の最初の呼び出し（直接実行では Phase 0 の `pr-state`、`/runpr` の中では `begin`）と `/runpr` の最初の呼び出し（`head` と `interaction-limits` を読む `pr-state`）で止まるので、Phase 4 の push の前に分かる | なし |
| `3` | 利用者に確かめる（`inspect` は範囲外の変更がある、`relay-prompt` はほかのプロンプトの記録が残っている、`relay-changes` は確かめる変更がある） | 各サブコマンドの結果（5 章） |

## 5. サブコマンド

各サブコマンドは単独でも実行できる。拒否の理由を調べるときは、コマンドの文書と同じ引数で、このとおりに実行する。

### `head [PR]`

PR の head がこのリポジトリのブランチであることを確かめる（`isCrossRepository` が真偽値の `false` で、`headRepository` があるときだけ）。fork の PR は `cross-repository` で止まる。`/runpr` は、`gh pr checkout` の前に、これを `pr-state` の `head` の項目として読む。

```sh
fixprguard head --protocol 13 42
```

出力: `{"protocol":13,"sameRepository":true}`。副作用: GitHub の読み取りだけ。

### `list --reviewer LOGIN ... [PR]`

未解決のスレッドを全ページ取得し（最大 2000 件。超えると `thread-cap` で止まる）、スレッドごとの信頼の判定と理由、指紋を出力する。本文は取得も出力もしない。最初に `head` と同じ確認をする。

```sh
fixprguard list --protocol 13 --reviewer coderabbitai --reviewer sourcery-ai 42
```

出力: `threads`（各要素は `threadId`・`url`・`trusted`・`fingerprint`・`findings`）と `permissionLookups`（権限の照会の使用回数 `used` と残り `remaining`）。`findings` の `reason` は次のいずれかである。

| `reason` | 意味 | 付く項目 |
|---|---|---|
| `no-write-permission` | 書き込み権限のない利用者 | `account` |
| `other-bot` | `--reviewer` で渡したどの名前とも一致しない Bot | `account` |
| `no-author-name` | 著者がない、名前が空、または名前の文法に合わない | `commentUrl` |
| `permission-unavailable` | 権限を照会できなかった | `cause`（`not-found`・`forbidden`・`rate-limited`・`budget-exceeded`・`rejected-response`・`failed`） |
| `incomplete-comments` | コメントが 100 件を超え、全部を取得できない | なし |
| `unknown-author-kind` | 著者の種類が `User` でも `Bot` でもない | なし |

### `begin --reviewer LOGIN ... [--accept ID=FINGERPRINT ...] [PR]`

`/fixpr` のフェーズ 1。次の順に行う。(1) 作業ツリーに未コミットの変更（未追跡のファイルを含む）がないこと（あれば `dirty-work-tree` で止まり、GitHub に問い合わせない）。(2) `head` と同じ確認。(3) 基準値の採取（対象のファイルの状態を含む）と、`begin` の記録のファイルの書き込み。(4) 最初の 1 ページ（100 スレッド）の判定と、処理するスレッドの本文の取得。

処理するスレッドは、信頼する著者のスレッドと、`--accept` で名指しされて指紋が現在と一致するスレッドである。`--accept` には、利用者に示した報告の出力にあるスレッド ID と指紋を渡す。

```sh
fixprguard begin --protocol 13 --reviewer coderabbitai --reviewer sourcery-ai 42
```

出力の項目:

| 項目 | 内容 |
|---|---|
| `baseline` | 基準値。`inspect`・`finish`・`push` に `--baseline` で渡す（`review-check`・`review-push` には渡せない）。`.` で分けた 9 番目の欄は対象のファイルの状態をまとめた digest、10 番目の欄は `begin` の記録のファイルの SHA-256 である（8.1） |
| `number`・`capHit` | PR 番号。`capHit` が真なら、2 ページ目以降のスレッドは今回の対象外 |
| `processCount` | 処理するスレッドの数。`0` なら処理するものはない |
| `untrusted` | 処理しない想定外の著者のスレッド（`threadId`・`url`・`fingerprint`・`findings`）。本文はない |
| `changed` | コメントが変わったため処理しないスレッド（`stage` が `since-accept` なら名指しの後、`since-judgment` なら判定と本文の取得の間に変わった） |
| `acceptNotFound` | 名指しされたが、未解決のスレッドに見つからなかった ID |
| `permissionLookups` | 権限の照会の使用回数と残り |
| `nonce`・`threads` | `threads` は、処理するスレッドの配列（`threadId`・`databaseId`・`authorType`・`body`・`path`・`line`・`url`・`fingerprint`・`named`）を 1 行の JSON にし、`BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだ文字列。エージェントのプロンプトにはこの文字列をそのまま埋め込む |

副作用: GitHub と `git ls-remote` の読み取りと、作業ツリーごとの git のディレクトリ（main のチェックアウトでは `.git`、linked worktree では、その `.git` ファイルの `gitdir:` の行が示すディレクトリ（`<main のチェックアウト>/.git/worktrees/<name>`））への `begin` の記録のファイル `fixprguard-ignored-begin` の書き込み（置き換え）。前のラウンドの記録のファイル（`fixprguard-ignored-begin` と止まった時点の記録 `fixprguard-ignored-stop`）は、対象のファイルの状態を求め直す前に消す。記録のファイルは、対象のファイルごとに、そのファイルの状態の digest と、ASCII に引用したパスを 1 行に書く。基準値を求めた後に対象のファイルが変わっていれば、記録を書かずに `git-state-changed`（`ignored`）で止まる。作業ツリーと対象のファイルは変えない。

### `fence FILE`

ファイルの内容を区切りのブロックで囲んで、そのまま標準出力に書く（JSON ではない）。nonce は、ファイルに含まれない値を選び直す。通常のファイル（シンボリックリンク、FIFO、デバイスでない）で 16 MiB 以下のものだけを読む。`/fixpr` は、トリアージのエージェントの出力をファイルに書き、これで囲んでから修正のエージェントに渡す。

```sh
fixprguard fence --protocol 13 /path/to/triage.json
```

副作用: なし。

### `inspect --reviewer LOGIN ... --baseline TOKEN [--thread ID=FINGERPRINT ...] [PR]`

修正のフェーズの後に実行する。まず config・info・hooks と対象のファイルを基準値と比べ、違えば `gh` を起動せずに `git-state-changed` で止まる。比べる順序は次のとおりである。(1) git のディレクトリの場所、config のファイルの種類、info の 5 つのファイル（共有の git ディレクトリの `info/exclude`・`info/attributes`・`info/grafts`・`shallow` と、worktree ごとの git ディレクトリの `info/sparse-checkout`）を、git を起動せずにファイルだけで比べる。info の各ファイルは、存在しないこと（途中がディレクトリでない場合を含む）・種類・9 ビットの権限・通常ファイルの中身・シンボリックリンクの向き先とたどった先（種類・権限・中身、または解決できないこと）を記録する。(2) `git config --list` で git が読む設定の値の一覧を読み、今のブランチと `main` を除く、ほかのブランチの `branch.<name>.*` の設定を除いて比べる。(3) `git rev-parse --git-path hooks` の場所にある hooks ディレクトリ自体（シンボリックリンクなら向き先を記録したうえでたどる）と、その下をたどって見つけた各エントリ（ディレクトリを指すシンボリックリンクの中へは入らない）について、相対パスと info と同じエントリの記録で比べる。(4) 対象のファイル（7.1）の状態を比べる。列挙の git が config を読むので、config と hooks が一致した後に比べる。違えば `parts` は `ignored` だけである。設定の値の一覧を変えない編集（コメント・空行・字下げだけの編集）は検出しない。ほかのブランチの設定の書き換えは、残余のリスクである（7.2）。次に、`--thread` のスレッドを GitHub から取り直して `path` を求め（指紋が違えば `thread-changed`）、作業ツリーの変更を数え上げて、範囲（6 章）と照らす。

```sh
fixprguard inspect --protocol 13 --reviewer coderabbitai --reviewer sourcery-ai --baseline 'v4....' --thread 'PRRT_...=<指紋>' 42
```

出力: `judgedSet`（判定した集合の識別子。`finish` に渡す）、`changes`（変更のあったパスの数）、`outOfScope`（範囲外の変更。各要素は `position`・`path`・`kind`（`add`・`modify`・`delete`・`other`）・`added`・`deleted`・`binary`）。`outOfScope` が空でなければ終了コード `3` で、利用者に一覧を示して続けるかを確かめる。パスの検査（6 章）に通らないパスは `path` を出さず、`position` だけで示す。

副作用: GitHub と git（`git ls-remote` を含む）の読み取りだけ。作業ツリーは変えない。`ignored` で止まったときだけ、git のディレクトリに止まった時点の記録のファイル `fixprguard-ignored-stop` を書く（置き換える）。

### `finish --baseline TOKEN --judged-set ID [--body-file FILE] PR`

`/fixpr` のフェーズ 4。1 回の呼び出しで次の順序を強制する。(1) 作業ツリーが判定した集合と一致し、git の状態（対象のファイルを含む）が基準値と同じ。(2) `make fmt`。(3) 整形後の集合を記録（変更のあるパスの集合が変わっていれば止まる）。(4) `make test`・`make lint`（`make test` の後にも git の状態を比べる）。(5) 整形後の集合と厳密に一致。(6) 判定したパスだけを、パスを文字どおりに解釈する指定で stage。(7) stage の内容を確認（違えば取り消す）。(8) commit。(9) commit のツリーが整形後の集合と一致することを確認。make のターゲットは `fmt`・`test`・`lint` の固定値で、引数からは受け取らない。commit の件名は `fix: address PR #<PR> review comments` である。

`--body-file` を渡さないときは、件名だけで commit する。渡したときは、件名、空行、ファイルの内容を本文とするメッセージで commit する。本文のファイルは、`reply` の本文のファイルと同じ検査（通常のファイル、64 KiB 以下、空白だけでない、NUL を含まない有効な UTF-8）と拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）の拒否に加えて、次を満たさなければならない。どの行も `Editorial correction: ` で始まり、その後に空白だけでない説明がある。空の行がない。`@` と、制御文字（行を終える LF を除く）・行区切り・書式文字（双方向の制御や幅のない文字など、表示をバイト列と違って見せる文字）・非文字（U+FFFE など。git が UTF-8 でないものとして書き換える）を含まない。末尾の LF は 1 つまで。本文に任意の行を書かせず、ローカルの CLI レビューの記録の行や trailer の行を偽れないようにするためである。満たさなければ、(1) の照合より前に終了コード `2` で止まり、`make` も stage も commit もしない。

本文は (1) の前に読んで検査し、commit には検査した文をメモリから渡す（git にファイルを読み直させない）。build checks の間にファイルが変わっても、記録されるのは検査した本文である。git には `--cleanup=verbatim` で記録させ、本文の行末の空白も残す。メッセージは本文が LF で終わるかどうかによらず、ちょうど 1 つの LF で終わる。(9) では、記録されたメッセージが組み立てたメッセージと一致することも確かめる。commit-msg の hook などがメッセージを変えていれば、`git-state-changed`（`parts` は `head`）で止まり、SHA を返さない（8 章）。`--body-file` を渡さないときは、メッセージを比べない（hook が trailer を足しても、今までどおり成功する）。

本文のファイルは作業ツリーの外（スクラッチパッドなど）に置く。作業ツリーの中に置くと、(1) の照合が、そのファイルを判定の後に現れた変更とみなして `judged-set-changed` で止まる。空の値（`--body-file ''`）は、本文なしとは扱わず、終了コード `2` で拒否する。

```sh
fixprguard finish --protocol 13 --baseline 'v4....' --judged-set '<judgedSet>' 42
fixprguard finish --protocol 13 --baseline 'v4....' --judged-set '<judgedSet>' --body-file /path/to/correction.txt 42
```

出力: `committed`（判定した集合が空なら `false` で、何もしない）と `commit`（作った commit の SHA。`push` に渡す）。

副作用: `make fmt` の整形、build checks が行う書き込み、stage と commit。push・ブランチの切り替え・reset はしない（stage の取り消しを除く）。`ignored` で止まったときは、止まった時点の記録のファイルを書く。

**制限時間と時間切れ。**

1. `make fmt`・`make test`・`make lint` の各ターゲットの制限時間は 30 分である。`git commit` は pre-commit フック（テストと lint）を実行するので、専用の 30 分の制限時間で実行する。
2. `git commit` 以外の `git` 呼び出し（無視されるファイルの走査を含む）の制限時間は 2 分である。
3. `git commit` が時間切れになったときは、まず git の状態を基準値と比べる。一致し、stage の取り消し（`git reset`）が成功すれば、`git-failed`（標準エラーの診断は `commit timed out`）で止まり、stage だけを取り消して作業ツリーの変更を残す。`git reset` が失敗した場合も `git-failed` で止まる。基準値と一致しない場合は `git-state-changed` で、比較そのものが失敗した場合は `git-failed` で止まり、どちらも stage を取り消さない。
4. 時間切れで止めるのは `git` だけである。フックが起動したプロセスは動き続けることがある。作業ツリーを調べたり片付けたりする前に、フックのプロセスが残っていないことを確かめる。
5. `git` が commit を作り `HEAD` を進めた後で、時間切れ（post-commit フックが止まった場合など）や出力の上限超過によって `git commit` が止められることがある。3 項の比較は `HEAD` を比べないので、`git reset` が成功して作業ツリーが変更のない状態に見えても、検証されていない commit が残っていることがある。`commit timed out` で止まった後も、commit が残っていないことを確かめる。`finish` が外から止められた場合（呼び出し元の制限時間など）も同じで、`git commit` とフックのプロセスが残って動き続け、後から commit を作ることがある。まずそれらのプロセスが終わったことを確かめ、そのうえで stage が残っていないことと、`finish` が commit を作っていないことを確かめる。
   - commit を作ったかどうかは、`/fixpr` が停止の後にするのと同じく、今のブランチが基準値のブランチであることを確かめたうえで（フックが別のブランチに切り替えていたら、`git switch` で基準値のブランチに戻る。8 章の `git-state-changed` の行と同じ）、`HEAD` を基準値の commit と比べ、最新の commit の件名をラウンドの件名と比べて見分ける。`HEAD` が基準値の commit と異なれば、件名が一致しなくても commit が作られたものとして扱う。`commit-msg` フックが件名を書き換えることがあるからである。件名が一致しないときは、取り消す前に commit の中身を確かめる。リモートのブランチより先に進んだ commit の数では見分けない。上流のブランチがないと数が出ず、push していない正当な commit も数に入るからである。
   - 基準値の commit は `begin` を実行した時点の `HEAD` で、`begin` が出力した `baseline` の `.` で分けた 2 番目の欄である（`printf '%s\n' "$token" | cut -d. -f2`。`token` は 8.1 と同じ）。`git reflog` で推測しない。前のラウンドの commit が同じ件名で残っていたり、`commit timed out` の後の `git reset` が `HEAD@{0}: reset: moving to HEAD` のエントリを足したりして、このラウンドで commit が作られなかった場合と見分けがつかなくなるからである。`baseline` が手元にないときだけ `git reflog --date=iso` で、ラウンドを始めた時刻より前の最後のエントリを探す。`HEAD^` にも頼らない。commit が作られていなければ、`HEAD^` は正当な commit を指し、フックが commit を足していれば、別の commit を指すからである。
   - 残っていれば、`git reset --mixed <基準値の commit>` で取り消す。`--mixed` は commit と stage を取り消して作業ツリーの変更を残す。`--keep`・`--merge` は作業ツリーを基準値に戻して修正を捨て、`--soft` は stage を残し、`--hard` はすべてを捨てるので、ほかのモードは使わない。取り消した後は、修正が作業ツリーに残り、次の `begin` は `dirty-work-tree` で止まる。修正を調べて捨てるか commit してからやり直す（8 章の `git-failed` の行と同じ）。

### `push --baseline TOKEN --commit SHA`

`finish` が返した SHA を push する。直前に、hooks・config・info と対象のファイルが基準値と同じこと、HEAD がその SHA でその親が基準値の commit だけであること、push 先（現在のブランチについて git が解決するリモートの、同じ名前のブランチ）の OID が基準値と同じことを確かめる。明示した refspec で、タグとサブモジュールを伴わずに push する。config の比べ方は `inspect` と同じである。今のブランチと `main` を除く、ほかのブランチの `branch.<name>.*` の設定は比べず、設定の値の一覧を変えない編集は検出しない。ほかのブランチの設定の書き換えは、残余のリスクである（7.2）。

```sh
fixprguard push --protocol 13 --baseline 'v4....' --commit '<SHA>'
```

出力: `{"protocol":13,"pushed":true,"commit":"<SHA>"}`。`ignored` で止まったときは、止まった時点の記録のファイルを書く。

### `review-begin [PR]`

`/runpr` のマージの前のクロスチェックで、スレッドを取らずに基準値だけを取る。作成コマンドも、自分で依頼した手動の PR レビューの後で、`/fixpr` の修正に対するローカルの CLI レビュー（`/runplan` だけ）と、依頼の結果の記録の commit の前に使う。次の順に行う。(1) 作業ツリーに未コミットの変更（未追跡のファイルを含む）がないこと（あれば `dirty-work-tree` で止まり、GitHub に問い合わせない）。(2) `head` と同じ確認。(3) 基準値の採取（対象のファイルの状態を含む）。(4) push 先（`push` と同じく、現在のブランチについて git が解決するリモートの、同じ名前のブランチ）の OID が HEAD と同じこと。違えば（push していないコミットがある、リモートのブランチがない、など）、記録を書かずに `git-state-changed`（`remote`）で止まる。(5) `review-begin` の記録のファイルの書き込み。`--reviewer` はとらない。

```sh
fixprguard review-begin --protocol 13 42
```

出力: `{"protocol":13,"baseline":"mg4....","head":"<SHA>"}`。`baseline` は `review-check`・`review-push` に `--baseline` で渡す基準値で、`begin` の基準値とは版の接頭辞が違う（`begin` は `v4`、`review-begin` は `mg4`）。`review-check`・`review-push` は `begin` の基準値を、`inspect`・`finish`・`push` は `review-begin` の基準値を、git を起動する前に使い方の誤り（終了コード `2`）として拒む。欄の意味は `begin` の基準値と同じで、10 番目の欄は `review-begin` の記録のファイルの SHA-256 である。`head` は基準値の commit（基準値を取ったときの HEAD）である。

副作用: GitHub と `git ls-remote` の読み取りと、作業ツリーごとの git のディレクトリへの `review-begin` の記録のファイル `fixprguard-ignored-review-begin` の書き込み（置き換え）。前の実行の記録のファイル（`fixprguard-ignored-review-begin` と止まった時点の記録 `fixprguard-ignored-review-stop`）は、対象のファイルの状態を求め直す前に消す。`/fixpr` のラウンドの記録のファイル（`fixprguard-ignored-begin`・`fixprguard-ignored-stop`）には触れない。作業ツリーと対象のファイルは変えない。

### `review-check --baseline TOKEN`

`/runpr` のマージの前のクロスチェックと、作成コマンドの上の 2 つの場面で、git を起動する前に git の状態を `review-begin` の基準値と比べる。比べるだけで、何も変えない（`ignored` で止まったときの、止まった時点の記録のファイル `fixprguard-ignored-review-stop` を除く）。`gh` を起動せず、push 先も読まない（`git ls-remote` を起動しない）。

比べる順序は `inspect`・`push` と同じである。(1) config・info・hooks・対象のファイル（`inspect` と同じ比べ方）、(2) index のフラグ、(3) HEAD がいるブランチ（違えば `branch` で、HEAD は比べない）、(4) HEAD。(4) では、HEAD から親をたどり、たどる各 commit の親がちょうど 1 つで、基準値の commit に着くことを確かめる。commit は replace refs を無効にした `git cat-file` で読む。基準値の commit より後の commit は 32 個まで受け付け、HEAD が基準値の commit なら `commits` を `0` として通す。通らなければ `head` で止まり、標準エラーの 1 行の診断が、当たった規則の名前（`merge-commit`・`root-commit`・`line-too-long`。8 章）を示す。

```sh
fixprguard review-check --protocol 13 --baseline 'mg4....'
```

出力: `{"protocol":13,"base":"<SHA>","head":"<SHA>","commits":1}`。`base` は基準値の commit、`head` は比べた HEAD、`commits` は基準値の commit より後の commit の数である。

### `review-push --baseline TOKEN`

マージの前のクロスチェックの commit、または作成コマンドの依頼の結果の記録の commit（その前のローカルの CLI レビューの修正を含む）を push する。`review-check` と同じことを比べ、さらに push 先の OID が基準値の commit であること（`review-begin` の後に誰もブランチを進めていないこと）を確かめる。すべてに通ったときだけ、比べた HEAD の OID（記号の `HEAD` ではない）を、明示した refspec で、タグとサブモジュールを伴わずに push する。基準値の commit より後の commit がなければ、比べた後に、push せずに終了コード `2` で止まる。`gh` は起動しない。

```sh
fixprguard review-push --protocol 13 --baseline 'mg4....'
```

出力: `{"protocol":13,"pushed":true,"commit":"<SHA>"}`。`commit` は push した HEAD の OID である。push の後にもう一度呼ぶと、push 先の OID がもう基準値の commit でないので、`remote` で止まる（8 章）。

### `reply --reviewer LOGIN ... --thread-id ID --comment-id N --fingerprint FP --body-file FILE [--accept ID=FINGERPRINT ...] [PR]`

スレッドを現在の状態で判定し直し、信頼する著者のスレッド（または、`--accept` で名指しされて指紋が一致するスレッド）で、`--fingerprint` が現在の指紋と一致し、`--comment-id` がそのスレッドの最初のコメントのときだけ、返信を投稿する。本文は JSON として標準入力で `gh api` に渡すので、シェルを通らない。返信の後、スレッドを取り直して返信のほかに変化がないことを確かめてから、スレッドを解決する。

本文のファイルは、通常のファイル（最後の要素がシンボリックリンクでない）で、64 KiB 以下、空白だけでなく、NUL を含まない有効な UTF-8 でなければならない。また、拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）を含んではならない。Sourcery AI はハイフンのある形とない形のどちらのメンションにも応じるので、両方を拒否する。比べ方は ASCII の範囲で大文字と小文字を区別しない（`@Sourcery-AI` も拒否する）部分文字列の一致で、語の境界を求めない（`@codexbot`・`a@codex.example`・`@coderabbitai-bot`・`@sourcery-aibot` も拒否する）。メンションの検査はファイルの検査の後、スレッドを読む前に行い、含むときは終了コード `2` で拒否する。利用者のアカウントの投稿が、メンションで自動レビュアーを動かさないためである。

```sh
fixprguard reply --protocol 13 --reviewer coderabbitai --reviewer sourcery-ai --thread-id 'PRRT_...' --comment-id 123 --fingerprint '<指紋>' --body-file /path/to/reply.md 42
```

出力: `{"protocol":13,"written":true}`。`reply-not-resolved` で止まったときは、返信が投稿された可能性があるので、同じ返信を再び投稿しない。

### `edit-pr --title-file FILE --body-file FILE [PR]`

PR のタイトルと本文を更新する。`/fixpr` は Phase 6 で古くなった説明を書き直すときに、`/runpr` はステップ 4 で 3 文書の PR を通常の進め方へ戻すとき（タスク 0072）に、これを使う。どちらも、送る前にタイトルと本文のファイルにメンションの確かめを行う。タイトルは `--title=<値>` の形で、本文は検査した内容を標準入力から渡す（`gh` にファイルを読み直させない）。タイトルのファイルは、本文のファイルと同じ検査に加えて、制御文字と行区切りを含まない 1 行であること。タイトルと本文のどちらかが拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）のどれかを含むときは、`reply` の本文と同じ規則で、`gh pr edit` を起動する前に終了コード `2` で拒否する。

```sh
fixprguard edit-pr --protocol 13 --title-file /path/to/title.txt --body-file /path/to/body.md 42
```

出力: `{"protocol":13,"written":true}`。

### `append-pr --body-file FILE [PR]`

PR の今の本文の末尾に、空行を挟んでファイルの内容を足し、本文だけを書き込む。タイトルは送らない。今の本文は `gh pr view --json body` で取得し（応答は厳格な JSON の検査と大きさの上限に通らなければならず、`body` は空でもよい文字列）、バイト列を変えずに残す。今の本文が LF（CRLF を含む）で終わるときは LF を 1 つ、終わらないときは LF を 2 つ足してからファイルの内容を続ける。今の本文が空のときは、ファイルの内容だけになる。書き込みは `edit-pr` と同じく `gh pr edit --body-file -` に標準入力で渡す。

ファイルは、`reply` の本文のファイルと同じ検査と拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）の拒否に加えて、`@` と `<` を含んではならない。足す段落が利用者への通知を起こしたり、HTML のコメントで文を隠したりするのを防ぐためである。この検査は PR の本文を取得する前に行う（`[PR]` を省略したときは、現在のブランチの PR を求める `gh` の呼び出しが先に行われる）。足した後の本文も、64 KiB（バイト数。日本語の本文では文字数がこれより少なくても超える）以下でメンションを含まないことを求める。64 KiB を超えるときは終了コード `2` で止まり、今の本文が既にメンションを含むときは終了コード `1` の `current-body-mention`（8 章）で止まり、どちらも書き込まない。取得した本文は、出力にも診断にも含めない。

本文を取得してから書き込むまでの間に、ほかの人が PR の本文を編集すると、その編集は上書きされる（7.2）。

```sh
fixprguard append-pr --protocol 13 --body-file /path/to/corrections.md 42
```

出力: `{"protocol":13,"written":true}`。副作用: PR の本文の読み取りと書き込み。

### `interaction-limits PR`

リポジトリの interaction limits（10 章）と PR の作成の時刻を読み、同じ応答の `Date` ヘッダが示す GitHub の時刻と比べて、6 つの状態のどれかに分類する。`/runpr` は、ステップ 1 で、`gh pr checkout` の前に、1 回だけこれを `head` と同じ `pr-state` の呼び出しの項目として読む（`head` が通ったときだけ読まれる）。直接実行した `/fixpr` も、Phase 0 でスレッドを読む前に 1 回だけ、`mentions` と同じ `pr-state` の呼び出しの項目として読み、同じ状態で止まる。スレッドを判定しないので、`--reviewer` は渡せない。PR 番号は省略できない。

```sh
fixprguard interaction-limits --protocol 13 42
```

出力: `{"protocol":13,"state":"active","expiresOn":"2027-05-02","reason":"","httpStatus":0}`。どの状態でも終了コード `0` で出力し、標準エラーには何も書かない。確かめられなかった理由は `reason` にある。

| 項目 | 内容 |
|---|---|
| `state` | 状態。下の表の値 |
| `expiresOn` | `state` が `weak`・`predates`・`expiring`・`active` のとき、`expires_at` を UTC に直した日付（`YYYY-MM-DD`）。ほかの状態では `""` |
| `reason` | `state` が `unverifiable` のとき、拒否した段の名前（下の表）。ほかの状態では `""` |
| `httpStatus` | `reason` が `http-status` のとき、受け入れなかった HTTP の状態コード。ほかは `0` |

`reason` と `httpStatus` には、応答の本文、ヘッダの値、`gh` の引数と標準エラーを入れない。

**状態。** 上から順に調べ、最初に当たるものになる。期限との比較の「今」は、ローカルの時計ではなく `Date` ヘッダの時刻である。

| `state` | 名前 | 条件 | `/runpr` |
|---|---|---|---|
| `unverifiable` | 確かめられない | 取得の失敗（時間切れを含む）、または応答が下の受け入れる形でない | 止まる |
| `none` | 制限なし | 本文が `{}`、または `expires_at` が今と同じか、今より前 | 止まる |
| `weak` | 制限が弱い | `limit` が `existing_users` か `contributors_only` | 止まる |
| `predates` | 制限より前の PR | `limit` が `collaborators_only` で、PR の作成の時刻が設定の時刻より前 | 止まる |
| `expiring` | 期限が近い | `limit` が `collaborators_only` で、`expires_at` までが 14 日（336 時間）以下 | 警告して続ける |
| `active` | 有効 | `limit` が `collaborators_only` で、`expires_at` までが 14 日より長い | 続ける |

設定の時刻は、応答が返さないので、`expires_at` から見積もる。`expires_at` を UTC に直し、暦で 6 か月前の同じ日と時刻とする。その月にその日がない場合と、`expires_at` がその月の末日の場合は、6 か月前の月の末日（時刻は同じ）とする。この見積もりは、期間を 6 か月にして設定した制限について、実際の設定の時刻と同じか、それより後になる（10.3）。

**受け入れる形。** HTTP の状態コードが `200` で、`Date` ヘッダがちょうど 1 つあり、その値が HTTP の日付の標準の形（`Mon, 02 Jan 2006 15:04:05 GMT`）であり、本文が次のどちらかであること。

- 制限なし: 本文がバイト単位で `{}`。
- 制限あり: 64 KiB 以下の 1 つの JSON のオブジェクトで、`limit` と `expires_at` がちょうど 1 つずつある文字列。`limit` は `existing_users`・`contributors_only`・`collaborators_only` のどれか、`expires_at` は時差を含む RFC 3339 の日時である。ほかの項目（`origin` など）とその重複は無視する。

ヘッダの名前は大文字小文字を区別せずに照合し、`Date` 以外のヘッダは読まない。本文の検査は `list` などと同じ厳格な JSON の検査で、不正な UTF-8、対になっていないサロゲート、重複した項目、後続のデータを修復せずに拒否する。どの段で拒否しても、それより前に読んだ値（期限など）は使わない。

**確かめられない理由。**

| `reason` | 拒否した段 |
|---|---|
| `repository` | リポジトリの名前を `gh repo view` で求められない |
| `pr` | PR の作成の時刻（`gh pr view --json createdAt`）を読めない |
| `gh-failed` | `gh` が失敗し、出力から HTTP の状態コードも読めない |
| `timeout` | 3 つの呼び出しの合計が 2 分を超えた |
| `output-form` | `gh api --include` の出力の形が受け入れる形でない、または出力が大きさの上限を超えた |
| `http-status` | HTTP の状態コードが `200` でない（`gh` が `0` 以外で終わった場合を含む） |
| `date` | `Date` ヘッダがない、2 つ以上ある、または受け入れる形でない |
| `body` | 本文が 64 KiB を超える、または JSON の検査に通らない |
| `limit` | `limit` が一覧にない値 |
| `expires-at` | `expires_at` が RFC 3339 の日時として読めない |

副作用: GitHub の読み取りだけ（`gh repo view`、`gh pr view`、`gh api --include repos/<owner>/<repo>/interaction-limits` の `GET`）。ファイル、git、GitHub への書き込みはなく、記録のファイル（8.1）も書かない。

### `review-state --profile PROFILE --reviewer LOGIN --request TEXT ... PR`

手動の PR レビュー（および `sourcery` プロファイルでは `head` 上の自動の PR レビュー）の状態を読む。`/runpr` が依頼のコメント（`--request` の本文だけのコメント）を投稿した後、そのレビューが終わったかを、レビュアーの CheckRun から求める。コメントの本文からは何も読まない。スレッドを判定しないが、`--profile` と `--reviewer` は 1 回だけ渡す（対象レビュアーのプロファイルと GraphQL の `author.login`）。`--request` は受理する依頼のコメントの本文で、1 回以上繰り返し渡せる（各値は空にできず前後空白なし、1024 バイト以下、重複不可）。PR 番号は省略できない。

```sh
fixprguard review-state --protocol 13 --profile coderabbit --reviewer coderabbitai --request 'please review' 42
```

読む順は、リポジトリの名前（`gh repo view`）、PR の head（`pulls/<n>` の `head.sha`）、利用者の login（`gh api user`）、会話のコメント（`issues/<n>/comments`、100 件ずつ全ページ）、PR の commit の一覧と CheckRun（GraphQL）、レビュアーの PR レビュー（`pulls/<n>/reviews`、100 件ずつ全ページ）である。REST は `gh api --include` で読み、最後に読んだ REST の応答の `Date` ヘッダを GitHub の時刻とする。`coderabbit` では依頼のコメントがなければ `none` を返して、その後の読み取りをしない。`sourcery` では依頼のコメントが 0 件でも CheckRun を読み取って `autoReview` を構築する（依頼が 0 件なら `markers` は空であり、`pulls/<n>/reviews` は読まない）。

**`/runpr` での扱い。** `fixprguard` は `sourcery` で `autoReview` の出力を保持するが、現在の `/runpr` の運用では Sourcery AI を手動依頼のみとして扱い、`autoReview` を無視する（待たず、マージの質問の要約にも示さない。[ADR-0013](../adr/0013-review-setup.md)）。下の表の `autoReview` に関する記述は、バイナリの出力の仕様である。

**プロファイル。**

| `profile` | 対象 CheckRun の `name` | 特徴 |
|---|---|---|
| `coderabbit` | `CodeRabbit` | 手動のみ。`autoReview` は常に `null` |
| `sourcery` | `Sourcery review` | 自動＋手動。`head` 上の手動以外の CheckRun を `autoReview` に示す。手動依頼の応答上限は 15 分、後続コミットの CheckRun は競合にしない |

**依頼のコメント。** 著者の種類が `User` で、login が利用者のものと等しく、本文の前後の空白を除いたものが `--request` のいずれかと完全に等しいコメントだけを数える。同じ名前の `Bot`、ほかの利用者、本文が少しでも違うコメント（前後の空白以外）は数えない。最新の依頼は、`updated_at` の順で最後のものである。同じ秒の中に編集されたもの（`updated_at` が `created_at` と等しくない）があれば、編集されたものが最新とする。

**応答の分類。** CheckSuite の `app.slug` が `--reviewer` と等しく、`name` がプロファイル固有の名前と完全一致する CheckRun だけを読み（一致しない `name` が混入していれば `unreadable` の `rejected` で拒否する）、`status`・`conclusion`・`title` の組を次の表と完全一致で照合する。表にない `COMPLETED` の組は `unknown` で、レビュー済みとしない。

| `profile` | `name` | `status` | `conclusion` | `title` | 応答の種類 | 応答として |
|---|---|---|---|---|---|---|
| `coderabbit` | `CodeRabbit` | `COMPLETED` 以外のすべて | 問わない | 問わない | `running` | 数える |
| `coderabbit` | `CodeRabbit` | `COMPLETED` | `SUCCESS` | `Finished` | `finished` | 数える |
| `coderabbit` | `CodeRabbit` | `COMPLETED` | `NEUTRAL` | `Review rate limited` | `rate-limited` | 数える |
| `coderabbit` | `CodeRabbit` | `COMPLETED` | `SKIPPED` | `Review skipped: automatic reviews are disabled` | `skip-notice` | 数えない |
| `coderabbit` | `CodeRabbit` | `COMPLETED` で、上のどれでもない組 | | | `unknown` | 数える |
| `sourcery` | `Sourcery review` | `COMPLETED` 以外のすべて | 問わない | 問わない | `running` | 数える |
| `sourcery` | `Sourcery review` | `COMPLETED` | `SUCCESS` | `✅ Completed successfully` | `finished` | 数える |
| `sourcery` | `Sourcery review` | `COMPLETED` | `SKIPPED` | `⏭️ Skipped` | `skipped` | 数える |
| `sourcery` | `Sourcery review` | `COMPLETED` で、上のどれでもない組 | | | `unknown` | 数える |

応答は、依頼の時刻より厳密に後に始まった（同じ秒は数えない、`sourcery` ではさらに依頼の時刻から 15 分以内に始まった）数える CheckRun のうち、最も早く始まったものである。まだ始まっていない CheckRun（`startedAt` が `null`）は数えない。応答が終わった後に始まった CheckRun は、応答でも完了の印でもない。

出力: `protocol`、`profile`、`state`、`reason`、`indeterminateReason`、`head`、`now`、`request`、`response`、`autoReview`、`indeterminateUrls`、`markers`。どの状態でも終了コード `0` で、引数の形が違うときだけ終了コード `2` になる。標準エラーには何も書かない。コメントの本文、CheckRun の `title`、CheckRun の `details_url` はどの項目にも入れない（`details_url` は共有用の値を含むので読まない）。

| 項目 | 内容 |
|---|---|
| `profile` | 呼び出し時に渡したプロファイル（`coderabbit` または `sourcery`）。`unreadable`・`none` を含むすべての結果に常に入る |
| `state` | 最新の依頼の状態。下の表の値 |
| `reason` | `state` が `unreadable` のとき、読めなかった理由。ほかは `""` |
| `indeterminateReason` | `state` が `indeterminate` のとき、決まらない理由。ほかは `""` |
| `head` | PR の head（40 桁の小文字の 16 進数）。`unreadable` で、head を読めなかったときだけ `""` |
| `now` | GitHub の時刻（RFC 3339、UTC）。`unreadable` のときは `""` |
| `request` | 最新の依頼（`id`・`url`・`createdAt`）。`none` と `unreadable` のときだけ `null` |
| `response` | その応答（`kind`・`status`・`conclusion`・`commit`・`url`・`startedAt`）。応答がなければ `null` |
| `autoReview` | `sourcery` で `head` 上にある手動依頼以外の CheckRun（`state`・`kind`・`status`・`conclusion`・`commit`・`url`・`startedAt`）。`coderabbit`、該当なし、または `unreadable` では `null` |
| `indeterminateUrls` | `competing-runs` のとき、競合した CheckRun の URL。ほかは空の配列 |
| `markers` | 手動依頼に応答した完了の印（`commit`・`requestId`・`requestUrl`・`checkRunUrl`・`reviewUrl`・`completedAt`）を、`completedAt`・`checkRunUrl` の昇順で。自動の PR レビューの完了は含めない。なければ空の配列 |

**状態。** 上から順に調べ、最初に当たるものになる。

| `state` | 条件 |
|---|---|
| `unreadable` | 呼び出しの失敗、応答が厳密な検査に通らない、または上限を超えた（`reason` が理由） |
| `none` | 依頼のコメントがない |
| `indeterminate` | 最新の依頼の応答が決まらない（`indeterminateReason` が理由） |
| `completed` | 応答が `finished` |
| `rate-limited` | 応答が `rate-limited` |
| `skipped` | 応答が `skipped` |
| `unrecognized` | 応答が `unknown` |
| `timed-out` | 依頼の時刻から 15 分を過ぎた（応答が `running` でも延ばさない） |
| `waiting` | 上のどれでもない |

**自動の PR レビューの状態。** `sourcery` で `head` 上に手動依頼へ割り当てられていない CheckRun（編集された依頼の応答は割り当て済みとして扱う）があるとき、次の 4 段階の優先順位で 1 件を選び（同順位は `startedAt` 最新、次いで `url` の文字数・辞書順最大）、`autoReview.state` に分類する。ただし、最新の手動依頼が `waiting` かつ `response == null` の間は、未開始（`startedAt == null`）の CheckRun を `autoReview` に仮割り当てしない。

| `autoReview.state` | 条件 |
|---|---|
| `none` | `autoReview` 型のゼロ値（該当なし時は JSON 上 `autoReview: null` になる） |
| `running` | 優先順位 1（`running`・`startedAt != null`・15 分以内）または優先順位 2（`running`・`startedAt == null`、`startedAt: ""`） |
| `timed-out` | 優先順位 3（`running`・`startedAt != null`・`now - startedAt > 15 分`） |
| `completed` | 優先順位 4 の終了済みで `kind` が `finished`（`markers` には入れない） |
| `skipped` | 優先順位 4 の終了済みで `kind` が `skipped` |
| `unrecognized` | 優先順位 4 の終了済みで `kind` が `unknown` |

**読めない理由。**

| `reason` | 意味 |
|---|---|
| `call-failed` | `gh` の呼び出しが失敗した、HTTP の状態が `200` でない、または読んでいる間に PR の head が変わった（GraphQL の `headRefOid` が最初に読んだ `head.sha` と違う） |
| `rejected` | 応答が厳密な検査に通らない（重複した項目、型の違い、プロファイルと異なる CheckRun `name`、16 進でない SHA、読めない時刻、`Date` ヘッダの誤りなど） |
| `limit` | 上限を超えた（会話のコメントと PR レビューは各 3000 件、PR の commit は 1000 件、1 つの commit の CheckSuite は 50、1 つの CheckSuite の CheckRun は 100、または出力が大きさの上限を超えた） |

**決まらない理由。**

| `indeterminateReason` | 意味 |
|---|---|
| `competing-runs` | 数える CheckRun のうち最も早く始まったものが同じ秒に 2 つ以上ある、または最も早いものが終わる前に別の数える CheckRun が始まった（`sourcery` では、最も早いものより後の秒に始まった後続コミットの CheckRun は競合にしない） |
| `edited-request` | 最新の依頼のコメントが編集されている。元の時刻を依頼の時刻として使えないので、完了としない |

**応答の種類。** `response.kind` の値は、上の分類の表の `running`・`finished`・`rate-limited`・`skipped`・`unknown` である（`skip-notice` は応答にならないので出力に現れない）。

**完了の印。** 最新の依頼が `completed` のときはその応答、前の依頼については、依頼が編集されておらず、応答が決まり、その応答が `finished` のものを `markers` に `completedAt`・`checkRunUrl` の昇順で入れる。前の依頼の応答は、次の依頼の `updated_at` より前に始まったものに限る。依頼に応答しない自動の PR レビューの完了は `markers` に入れない。`reviewUrl` は、同じ commit に対するレビュアーの PR レビューのうち、依頼より後に提出された最初のものの URL で、なければ `""` である。示す commit は PR の commit の一覧にあるものだけである。

副作用: GitHub の読み取りだけ。書き込みも git も記録のファイルもない。

### `mentions --observed-bot PROFILE=LOGIN ... --request TEXT ... PR`

PR の会話コメント（`issues/<n>/comments`）、行コメント（`pulls/<n>/comments`）、PR レビュー（`pulls/<n>/reviews`）を厳格な JSON として全ページ読み取り（各上限 3000 件）、拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`、ASCII 大文字小文字無視・部分文字列一致）を含む項目だけを報告する。本文は一切出力しない。PR 番号は省略できない。

```sh
fixprguard mentions --protocol 13 --observed-bot coderabbit=coderabbitai --observed-bot sourcery=sourcery-ai --request '@coderabbitai review' --request '@sourcery-ai review' --request '@sourceryai review' 42
```

次の項目はメンション報告から除外する。(1) 観測済み定型コメント: `coderabbit`（`Bot`・`<login>[bot]`、3 経路すべて）で 1 行目（末尾 `\r` 除去後）が `<!-- coderabbit-ai-generated:v1 -->` または `<!-- This is an auto-generated comment: coding agent status by CodeRabbit -->` と完全一致するもの、および `sourcery`（`Bot`・`<login>[bot]`、会話コメントのみ）で 1 行目が `<!-- Generated by <login>[bot]: start review_guide -->` または認証済み利用者の login に一致する 7 日間予算超過通知 `Sorry @<user-login>, you've used your own review budget of <数字とカンマ> diff characters for the last 7 days.` と完全一致するもの。(2) 手動依頼コメント（会話コメントのみ）: 認証済み利用者の `User` が投稿し、前後空白除去後の本文が `--request` のいずれかと完全一致するもの。

出力: `protocol`、`state`、`reason`、`stage`、`mentions`（要素は `source`・`url`・`createdAt`・`updatedAt`〔`review` は省略〕・`byUser`・`byBot`、順序は `issue-comment` → `line-comment` → `review` の API 返却順）。`ok`・`unreadable` のどちらも終了コード `0` で、引数の誤りだけ終了コード `2` になる。

**読む順と失敗したときの段。** `repo`・`user` の段を順に読んだ後、3 つのエンドポイント（`issue-comments`・`line-comments`・`reviews`）を同時に読む。2 つ以上の段が失敗したときは、読み取りが終わった順ではなく `issue-comments` → `line-comments` → `reviews` の順で最初の段を `stage` として返し、`reason` はその段の読み取りが終わった時点で決める。ある段の失敗を受けて `fixprguard` 自身が取り消した読み取りは、失敗として数えない。

**状態。**

| `state` | 意味 |
|---|---|
| `ok` | 全 3 エンドポイントを読み終えた（`mentions` が結果） |
| `unreadable` | 読み取りが失敗した（部分結果は返さず `mentions` は空配列） |

**読めない理由。**

| `reason` | 意味 |
|---|---|
| `call-failed` | `gh` の呼び出しが失敗した、または HTTP の状態が `200` でない |
| `rejected` | 応答が厳格な JSON 検査に通らない |
| `limit` | 件数上限（各 3000 件）または応答サイズ上限を超えた |

**段。** `state` が `unreadable` のときに失敗した段を示す（`ok` では `""`）。

| `stage` | 失敗した段 |
|---|---|
| `repo` | リポジトリ名の解決（`gh repo view`） |
| `user` | 認証済み利用者の取得（`gh api user`） |
| `issue-comments` | 会話コメント（`issues/<n>/comments`） |
| `line-comments` | 行コメント（`pulls/<n>/comments`） |
| `reviews` | PR レビュー（`pulls/<n>/reviews`） |

**発生元。** `mentions` 各要素の `source` の値。

| `source` | 発生元 |
|---|---|
| `issue-comment` | 会話コメント（`issues/<n>/comments`） |
| `line-comment` | 行コメント（`pulls/<n>/comments`） |
| `review` | PR レビュー（`pulls/<n>/reviews`） |

副作用: GitHub の読み取りだけ。書き込みも git も記録のファイルもない。

### `ci-checks [--head SHA] PR`

PR の `head` コミットに対する GitHub Actions（`checkSuite.app.slug == "github-actions"`）の CheckSuite・LATEST CheckRun だけを GraphQL で厳格に読み取り、CI の成否を返す。外部レビュアー（CodeRabbit・Sourcery AI 等）の CheckRun は無視する。`--head` に 40 桁の小文字 16 進 SHA を渡すと、`headRefOid` と一致しないときに `unreadable`（`reason: "head-changed"`）を返す。PR 番号は省略できない。

```sh
fixprguard ci-checks --protocol 13 --head 0123456789abcdef0123456789abcdef01234567 42
```

出力: `protocol`、`state`、`reason`、`head`、`suites`、`checks`、`failing`（失敗した CheckRun または CheckSuite の `name`・`conclusion`・`url`）。どの状態でも終了コード `0` で、引数の誤りだけ終了コード `2` になる。

**状態。**

| `state` | 意味 |
|---|---|
| `unreadable` | 読み取り失敗・厳格 JSON 違反・上限超過・`--head` 不一致（`reason` が理由） |
| `pending` | 評価対象の CheckSuite が 0 件、または未完了の CheckSuite・CheckRun がある |
| `passed` | 評価対象の CheckSuite が 1 件以上あり、すべての CheckSuite と配下の CheckRun が `COMPLETED` かつ `SUCCESS` または `SKIPPED` |
| `failed` | 失敗した CheckRun または CheckSuite がある（`failing` に一覧） |

**読めない理由。**

| `reason` | 意味 |
|---|---|
| `call-failed` | `gh` の呼び出しが失敗した（一時的なエラーを含む） |
| `rejected` | 応答が厳格な JSON 検査に通らない、または恒久的な GraphQL エラー |
| `limit` | CheckSuite（50）・CheckRun（100）のページ上限または応答サイズ上限を超えた |
| `head-changed` | `--head` で指定した SHA と PR の `headRefOid` が一致しない |

副作用: GitHub の読み取りだけ。書き込みも git も記録のファイルもない。

### `pr-state --read ITEM ... [--observed-bot PROFILE=LOGIN ... --request TEXT ...] [--review PROFILE=LOGIN ... --review-request PROFILE=TEXT ...] [--reviewer LOGIN ...] [--head SHA] PR`

`--read` で指定した項目を 1 回の起動でまとめて読む。各項目は、同じ名前の単独のサブコマンドと同じ読み取りで、同じ結果を返す。`/runpr` と `/fixpr` が、PR の状態を読む呼び出しをまとめるのに使う。PR 番号は省略できない。

```sh
fixprguard pr-state --protocol 13 --read head --read interaction-limits --read mentions --read review-state --read list --read ci-checks --observed-bot coderabbit=coderabbitai --observed-bot sourcery=sourcery-ai --request "@coderabbitai review" --request "@sourcery-ai review" --review coderabbit=coderabbitai --review-request "coderabbit=@coderabbitai review" --review sourcery=sourcery-ai --review-request "sourcery=@sourcery-ai review" --reviewer coderabbitai --reviewer sourcery-ai 42
```

**項目。**

| `--read` の値 | 値のフラグ | 単独のサブコマンドとの関係 |
|---|---|---|
| `head` | なし | `head` と同じ |
| `interaction-limits` | なし | `interaction-limits` と同じ |
| `mentions` | `--observed-bot`（1 回以上）と `--request`（1 回以上） | `mentions` と同じフラグ |
| `review-state` | `--review`（プロファイルごとに 1 回）と `--review-request`（`--review` のプロファイルごとに 1 回以上） | `--review` の 1 つが、`review-state --profile PROFILE --reviewer LOGIN` と、そのプロファイルの `--review-request` の文面を `--request` に渡した 1 回の呼び出しに当たる |
| `list` | `--reviewer`（1 回以上） | `list` と同じフラグ |
| `ci-checks` | `--head`（任意） | `ci-checks` と同じフラグ。渡した値は、head の一致の比べのもとにもなる |

- **使い方の誤り:** 次のときは、GitHub を一度も呼ばずに終了コード `2` で止まり、標準出力に何も書かない。`--read` がない、知らない項目がある、同じ項目を 2 回指定した（`review-state` も 1 回だけで、複数の行は `--review` の繰り返しで指定する）、項目に必要な値のフラグがない、指定していない項目の値のフラグがある、`--review` のプロファイルに `--review-request` がない、`--review-request` のプロファイルに `--review` がない、同じプロファイルの `--review` が 2 つある、値が単独のサブコマンドなら拒否される形である、のどれかである。値はすべて最初の `gh` の起動より前に検査するので、項目を読んだ後に使い方の誤りが分かることはない。
- **`--head` と `review-state`:** `--head` は `--read ci-checks` を指定したときだけ渡せる。そのとき `--read review-state` も一緒に指定でき、比べのもとは `--head` の値になる。

**出力。** 1 行の JSON で、次のメンバーを持つ。

| メンバー | 内容 |
|---|---|
| `protocol` | プロトコル番号 |
| `stop` | 終了コード `1` のときだけ持つ。止まった項目（`head` か `list`）の止まった種類 |
| `items` | 読んだ項目の結果。鍵は項目の名前で、値は単独のサブコマンドが同じ応答に対して標準出力に書く JSON と同じ値である。`head` と `list` の止まる結果は、単独が終了コード `1` で書く出力（`protocol`・`stop` と種類ごとの詳細）である。`review-state` は `--review` の順に並べた配列で、各要素の `profile` で行が分かる。指定しなかった項目と `notRead` の項目は持たない |
| `notRead` | 指定したが読まなかった項目の名前の配列。読む順に並ぶ。`head` が止まったときだけ値を持ち、それ以外は空の配列 |
| `deadlineExceeded` | 全体の上限（下）を過ぎたかどうか |
| `headMatch` | head の一致（下）。`review-state` か `ci-checks` を指定し、`head` が止まらなかったときだけ持つ |

単独と違う結果になるのは次の 3 つだけである。読まなかった項目（`notRead`）、全体の上限を過ぎた後の項目（下）、比べのもとにする head を求められなかったときの `ci-checks`（下）である。

**比べのもとにする head。** `--head` を渡したときはその値で、GitHub を読まない。渡さないときは、`gh api repos/<owner>/<repo>/pulls/<n>` を 1 回読み、`head.sha` を使う。応答は `head` と同じ大きさの上限と厳格な JSON の検査に通し、`head.sha` が 40 桁の小文字の 16 進数でなければ拒否する。`ci-checks` は、この値を `--head` に渡したときと同じに読む。求められなかったときは `ci-checks` を読まず、`state` が `unreadable`、`reason` が `call-failed`（`gh` の呼び出しの失敗。時間の上限を含む）か `rejected`（検査に通らない）の結果にする。

**head の一致。** `headMatch` は `base`（比べのもとにする head。求められなかったときは空の文字列）、`result`、`reason` を持つ。`result` は次の順に調べて最初に当たるものである。(1) 比べのもとにする head を求められない。(2) `review-state` のどれかの `head` が空でなく比べのもとと違うか、`ci-checks` の `reason` が `head-changed` である。両方に当たるときの `reason` は `review-state-head` である。(3) `review-state` のどれも `head` が空で、`ci-checks` を指定していないか `unreadable` である。(4) それ以外。比べるのは、形を確かめた 40 桁のコミットの ID どうしだけである。

**一致の結果。**

| `result` | 意味 |
|---|---|
| `agreed` | head がそろった（4） |
| `differed` | head がそろわない（2） |
| `undecided` | 決められない（1 と 3） |

**一致の理由。**

| `reason` | 意味 |
|---|---|
| `base-call-failed` | `undecided`: 比べのもとにする head を読む `gh` の呼び出しが失敗した（時間の上限を含む） |
| `base-rejected` | `undecided`: 比べのもとにする head の応答が検査に通らない |
| `no-item-head` | `undecided`: 比べる head を持つ項目がない |
| `review-state-head` | `differed`: `review-state` のどれかの head が違う |
| `ci-head-changed` | `differed`: 違うのは `ci-checks` の `head-changed` だけ |

`agreed` の `reason` は空の文字列である。

**読む順序。** `head` → `interaction-limits` → 比べのもとにする head → `mentions` → `review-state`（`--review` の順） → `list` → `ci-checks` の順に、1 つずつ読む。指定しなかった項目は飛ばす。`head` が止まる結果のときは、ほかの項目も比べのもとにする head も読まず、読まなかった項目を `notRead` に入れる。ほかの項目が読めない・止まる結果のときは、残りの項目を順に読む（`list` が止まっても `ci-checks` を読む）。

**全体の上限。** 1 回の起動の全体に 8 分の上限をかける。項目ごとの上限は単独のサブコマンドと同じである。上限を過ぎた後の項目は `gh` を起動せず、単独が時間の上限を過ぎたときと同じ結果になる。`head` と `list` は `response-rejected` で止まり、`interaction-limits` は `unverifiable`（`timeout`）、`mentions`・`review-state`・`ci-checks` は `unreadable`（`call-failed`）、比べのもとにする head は `base-call-failed` になる。そのとき `deadlineExceeded` は `true` である。呼び出し側は、上限より長い時間の上限（`/runpr` と `/fixpr` は 9 分）を付けて呼ぶ。

**終了コード。**

| 終了コード | 条件 | 標準出力 | 標準エラー |
|---|---|---|---|
| `0` | `1` と `2` のどちらでもない（項目が読めない結果、確かめられない結果を含む） | 上の JSON | なし |
| `1` | `head` か `list` が止まる結果（全体の上限による `response-rejected` を含む） | 上の JSON（最上位の `stop` と、読んだすべての項目の結果） | `fixprguard: pr-state: <項目>: <止まった種類>` の 1 行。全体の上限を過ぎていたときは、後に ` (timed out)` が付く |
| `2` | 使い方の誤り（上）。項目の読み取りが、単独なら終了コード `2` になる誤りを返したときも、読んだ結果をすべて捨てて `2` になる（値を先にすべて検査するので、文書の呼び出しでは起きない） | なし | 1 行の診断 |

出力を書けないときは、ほかのサブコマンドと同じく `{"protocol":13,"stop":"failed"}` で終了コード `1` になり、`items` を持たない。標準出力にも標準エラーにも、コメントとレビューとスレッドの本文、CheckRun の `title` と `details_url`、`gh` の標準エラーは出さない。

副作用: GitHub の読み取りだけ。書き込みも git も記録のファイルもない。

### `wait --for TARGET (--start | --resume TOKEN) [--head SHA --reviewer LOGIN ... --known-threads LIST] [--observed-bot PROFILE=LOGIN ... --request TEXT ... --review PROFILE=LOGIN ... --review-request PROFILE=TEXT ... [--waiting-rows LIST] [--approved-urls LIST] [--posted-request ID]] PR`

PR の状態を、待つ対象が終わるか、手順が次の手をとるべき結果を読むまで、ツールの中で読み直す。`/runpr` が、CI と手動の PR レビューを待つのに使う。作成コマンドも、自分で依頼した手動の PR レビューの完了を `--for chosen-review` で待つ。1 回の呼び出しは 8 分より前に戻り、待機の状態をトークン（`resume`）で次の呼び出しに引き継ぐ。PR 番号は省略できない。

```sh
fixprguard wait --protocol 13 --for ci --start --head 0123456789abcdef0123456789abcdef01234567 --known-threads "" --reviewer coderabbitai --reviewer sourcery-ai 42
fixprguard wait --protocol 13 --for reviews --resume '<resume>' --observed-bot coderabbit=coderabbitai --request "@coderabbitai review" --review coderabbit=coderabbitai --review-request "coderabbit=@coderabbitai review" --approved-urls "" 42
```

**待つ対象。**

| `--for` の値 | 待つもの | 必須のフラグ | 任意のフラグ |
|---|---|---|---|
| `ci` | CI の完了 | `--head`、`--reviewer`（1 回以上）、`--known-threads` | なし |
| `reviews` | 手動の PR レビューの完了（`--review` のすべての行） | `--observed-bot`（1 回以上）、`--request`（1 回以上）、`--review`（1 回以上）、`--review-request`（`--review` のプロファイルごとに 1 回以上）、`--waiting-rows`（`--start` のときだけ。`--resume` には渡せない） | `--approved-urls` |
| `chosen-review` | 選んだ 1 つの手動の PR レビューの完了 | `--observed-bot`、`--request`、`--review`（ちょうど 1 回）、`--review-request` | `--approved-urls`、`--posted-request` |

- **始まりと続き:** `--start`（値をとらない）と `--resume TOKEN` のどちらか一方だけを渡す。待機を始める呼び出しは `--start`、`call-limit` などで戻った後に同じ待機を続ける呼び出しは、前の出力の `resume` の値をそのまま `--resume` に渡す。トークンの中身は公開しない。続きの呼び出しには、`--for`・項目の値の 6 つのフラグ・`--posted-request`・PR 番号に始まりと同じ値を同じ順に渡し、`--waiting-rows` は渡さない。`--known-threads`・`--approved-urls` は変えてよい。
- **項目の値のフラグ:** `--head`・`--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request` は、`pr-state` と同じ文法で、同じ検査に通す。`ci` は `pr-state` の `--read list --read ci-checks --head` に、`reviews` は `--read mentions --read review-state` に、`chosen-review` はその 1 つの行に当たる。
- **呼び出し側が渡す一覧:** `--known-threads`・`--waiting-rows`・`--approved-urls` は、要素をコンマ（`,`）で区切った 1 つの値である。空の文字列は空の一覧で、空の要素（`a,,b`、先頭か末尾のコンマ）と重複する要素は拒否する。値は修復せず、バイト列のまま比べる。
  - `--known-threads`: 既に知っている未解決のスレッドの ID。各要素は `list` が出力する `threadId` の形で、2000 個まで。
  - `--waiting-rows`: 待機の始まりに `review-state` が `waiting` だった行のプロファイルの名前。各要素は同じ呼び出しの `--review` のどれかのプロファイルで、`--review` の数まで。`reviews` で、どの行の結果で止まるかを決める（下の「止まる結果」）。
  - `--approved-urls`: 利用者が続けてよいと答えた、`byBot` のメンションの `url`。各要素は `mentions` が出力する `url` の形で、9000 個まで。コンマを含む URL は 1 つの要素として渡せず、ツールはそれを検出できないので、呼び出し側が渡す前に文字を確かめる。
- **`--posted-request ID`:** 待機の前に投稿した依頼のコメントの ID。正の 10 進の整数（`int64` の範囲）で、先頭の `0` と符号は拒否する。
- **使い方の誤り:** 次のときは、GitHub を一度も呼ばずに終了コード `2` で止まり、標準出力に何も書かない。`--for` がないか知らない値である、`--start` と `--resume` の両方があるかどちらもない、待つ対象の必須のフラグがない、待つ対象の表にないフラグがある、`chosen-review` の `--review` が 1 回でない、値が `pr-state` なら拒否される形であるか上の一覧と ID の形に合わない、`--resume` のトークンが検査（下）に通らない、のどれかである。診断は、当たった規則を必ず示し（例: `--waiting-rows: given with --resume` を含む）、渡した値は示さない。

**読む項目と間隔。** 1 回の読み取り（ラウンド）は、`pr-state` と同じ読み取りで、同じ順に項目を読む。

| 待つ対象 | ラウンドで読む項目 | 比べのもとにする head |
|---|---|---|
| `ci` | `ci-checks` は毎回。`list` は、呼び出しの最初のラウンドと、その呼び出しで前に `list` を読んでから 2 分が経った後の最初のラウンド | `--head` の値（GitHub を読まない） |
| `reviews` | `mentions` と、`--review` のすべての行の `review-state` | ラウンドごとに読む（`pr-state` と同じ） |
| `chosen-review` | `mentions` と、選んだ 1 つの行の `review-state` | 同上 |

呼び出しは、起動してすぐに最初のラウンドを読む。読み直すときは、ラウンドが終わってから 30 秒待って次のラウンドを読む。`review-state` の `head` が比べのもとと違う（`headMatch` が `differed` の `review-state-head`）ときは、待たずに読み直す。ただし、待たずに読み直すのは続けて 3 回までで、4 回目からは 30 秒待つ。`mentions`・`review-state` の行・`ci-checks` の `unreadable` の `call-failed`、`headMatch` の `base-call-failed`、`list` の `gh` の呼び出しの失敗（時間の上限を含む。出力が大きさの上限を超えた失敗は除く）は、一時的な失敗として読み直す。`list` のほかの止まる結果（出力が大きさの上限を超えた失敗を含む応答の拒否、`cross-repository`、`thread-cap`）では読み直さない。

**戻る理由。**

| `returned` | 意味 | 返す待つ対象 |
|---|---|---|
| `finished` | 待つ対象が終わった。`ci`: `ci-checks` が `passed` か `failed`。`reviews`: どの行も `waiting` でない。`chosen-review`: 選んだ行が `waiting` でない（`--posted-request` があれば、その行の `request.id` が投稿した ID と等しいときだけ） | すべて |
| `new-thread` | `list` に、`--known-threads` にないスレッドの ID がある | `ci` |
| `head-changed` | `ci-checks` の `reason` が `head-changed` か、`headMatch` が `ci-head-changed` | `ci` |
| `mention` | 続けられないメンション（`byUser` と `byBot` がどちらも `false`）か、`--approved-urls` にない `byBot` のメンションがある | `reviews`・`chosen-review` |
| `stop-result` | 止まる結果を読んだ（下の「止まる結果」） | すべて |
| `request-replaced` | 投稿した依頼を一度読んだ後に、選んだ行の `request.id` が違う値か `null` になった。`mentions` と選んだ行が読めて止まる結果でなく、`headMatch` も止まらず読み直しにもならないラウンドでだけ確かめるので、読み取りの失敗（`request` が `null`）では置き換わりにならない | `chosen-review`（`--posted-request` があるとき） |
| `call-limit` | 1 回の呼び出しの上限に達した。続きとして呼び直す | すべて |
| `wait-limit` | 待機全体の上限（下）に達した | すべて |

1 つのラウンドでは、`mentions`、`review-state`、`ci-checks` と `list`、`headMatch`、完了の順に当てる。戻るか読み直すと答えた段で順をやめ、後の段は当てない（たとえば `mentions` の `call-failed` のラウンドは、行が `indeterminate` でも読み直す）。ただし、`chosen-review` で、前の呼び出しが置き換わりを読んで `mention` で戻っていたときは、続きの呼び出しの最初のラウンドが、この順より先に `request-replaced` を返す。`ci` で `ci-checks` と `list` の一方が戻り、もう一方が読み直しのときは戻り、両方が戻るときは `stop-result`、`head-changed`、`new-thread` の順に先のものにする。

**止まる結果。** 次のどれかを読んだラウンドは、上の順で先の段が答えていなければ `stop-result` を返す。

- `mentions`・`ci-checks` が `unreadable` の `rejected` か `limit`。
- `list` が読み直さない止まる結果（上の一時的な失敗でないもの）。
- `review-state` のどれかの行が `indeterminate` か、`unreadable` の `rejected`。
- `reviews` で、`--waiting-rows` に挙げた行が `unreadable` の `limit`、または `rate-limited`・`skipped`・`unrecognized`・`timed-out`。挙げていない行のこれらの結果では止まらない。
- `chosen-review` で、選んだ行が `unreadable` の `limit`。選んだ行が `rate-limited`・`skipped`・`unrecognized`・`timed-out` で終わったときは、`finished` の条件のとおりに `finished` を返す。
- `headMatch` が `undecided` の `base-rejected` か `no-item-head`、またはこの節で挙げていない組み合わせ（`ci` が受け付けるのは `agreed` と `differed` の `ci-head-changed`、`reviews`・`chosen-review` が受け付けるのは `agreed`、`differed` の `review-state-head`、`undecided` の `base-call-failed`）。

**1 回の呼び出しの上限。** 引数の検査を終えてから 7 分 30 秒を期限にする。期限の後はラウンドを始めず、30 秒の待ち合わせは期限で打ち切る。読み取りの途中で期限が来たときは、読みかけの項目が `pr-state` の全体の上限と同じ時間の上限の結果（`call-failed`・`base-call-failed`・`list` の読み直す失敗）になり、そのラウンドを判定して、戻る理由がなければ `call-limit` で戻る。期限の後に読みかけの `gh` を止める時間（最長 10 秒）を足しても、起動から 8 分より前に戻る。呼び出し側は 9 分の時間の上限を付けて呼ぶ。

**待機全体の上限。** 経過は、始まりから続きの呼び出しまで、各呼び出しの中で経った時間の和で数える（呼び出しと呼び出しの間の時間は数えない）。読み直すと判定したラウンドの後に、次の順に確かめ、最初に当たったもので `wait-limit` を返す。上限はラウンドの後に確かめるので、条件を満たしてから戻るまでに、最長で 30 秒と 1 つのラウンドの時間がかかる。`ci-overall` は `ci-checks` が check suite のある `pending` を読んだラウンドでだけ当たるので、60 分の後に `ci-checks` の失敗が続けば、それより遅く戻る。

| `limit` | 条件 |
|---|---|
| `ci-overall` | `ci`: 経過が 60 分以上で、最後の `ci-checks` が check suite のある `pending` |
| `no-suites` | `ci`: check suite のない `pending` が 5 分以上続いた（check suite のある `pending` を読むまで続く） |
| `call-failed` | どれかの項目の一時的な失敗が、途切れずに 15 分以上続いた |
| `request-absent` | `chosen-review` で `--posted-request` があり、投稿した依頼をまだ読んでおらず、経過が 2 分以上で、最後の読み取りが `call-failed` でなく投稿した ID を示さない |

`reviews` と `chosen-review` で行が `waiting` のまま続くときの上限はない。

**上限の項目。** `limit` が `call-failed` のときの `limitItem` は、失敗が続いた項目である。

| `limitItem` | 項目 |
|---|---|
| `mentions` | `mentions` |
| `review-state` | `review-state` の行。`limitProfile` が行のプロファイル |
| `ci-checks` | `ci-checks` |
| `list` | `list` |
| `base-head` | 比べのもとにする head（`headMatch` の `base-call-failed`） |

**トークンの検査。** `--resume` のトークンは、形、写し間違いを検出する要約（鍵はないので、書き換えて要約を求め直したトークンは検出しない）、未来の時刻、互いに食い違う値（経過が始まりからの壁時計の差を 1 秒より多く超えるなど）を確かめ、待つ対象と、PR 番号・項目の値の 6 つのフラグ・`--posted-request` を束ねた要約が今の呼び出しと等しいことを確かめる。どれかに当たれば使い方の誤り（終了コード `2`）で、診断は `--resume:` の後に規則を示す（例: `resume token binding`）。`--known-threads` と `--approved-urls` は束ねないので、続きの呼び出しで変えてよい。壁時計が 1 秒を超えて戻ると、正しいトークンも拒否されうる。

**出力。** 1 行の JSON で、次のメンバーを持つ。

| メンバー | 内容 |
|---|---|
| `protocol` | プロトコル番号 |
| `stop` | 終了コード `1` のときだけ持つ。`list` の止まった種類 |
| `returned` | 戻る理由（上） |
| `limit` | `returned` が `wait-limit` のとき、達した上限。ほかは空の文字列 |
| `limitItem`・`limitProfile` | `limit` が `call-failed` のとき、失敗が続いた項目と、`review-state` の行のプロファイル。ほかは空の文字列 |
| `resume` | 続きの呼び出しに渡すトークン。どの戻る理由でも持つ |
| `last` | `items`（読んだ項目ごとの最後の結果）と `headMatch`（最後のラウンドの head の一致）。値は、同じ項目を同じ応答に対して読んだ `pr-state` の `items` と `headMatch` と同じである。`list` は、その呼び出しで最後に読んだ結果で、最後のラウンドで読んでいないこともある。終了コード `0` で `last.items.list` が止まる結果の形（`stop` を持つ）なら、それは読み直した一時的な失敗である |

**終了コード。**

| 終了コード | 条件 | 標準出力 | 標準エラー |
|---|---|---|---|
| `0` | `1` と `2` のどちらでもない（上限で戻ったとき、最後の `list` が読み直した失敗のときを含む） | 上の JSON | なし |
| `1` | 戻ったラウンドで、`list` が読み直さない止まる結果だった（`returned` は `stop-result`） | 上の JSON（最上位の `stop` を持つ） | `fixprguard: wait: list: <止まった種類>` の 1 行 |
| `2` | 使い方の誤り（上）。項目の読み取りが、単独なら終了コード `2` になる誤りを返したときも、読んだ結果をすべて捨てて `2` になる（値を先にすべて検査するので、文書の呼び出しでは起きない） | なし | 1 行の診断 |

出力かトークンを書けないときは、ほかのサブコマンドと同じく `{"protocol":13,"stop":"failed"}` で終了コード `1` になり、`returned` を持たない。標準出力にも標準エラーにもトークンにも、コメントとレビューとスレッドの本文、CheckRun の `title` と `details_url`、`gh` の標準エラーは出さない。

副作用: GitHub の読み取りだけ。書き込みも git も記録のファイルもない。

### 受け渡しのレビューのサブコマンド（`relay-*`）

`/relayreview` が使う 8 つのサブコマンドである。別のサービスのレビュアーとファイルで受け渡しをする。プロンプトのフェーズ（`relay-check`・`relay-prompt`）と、結果のフェーズ（`relay-take` 以降）に分かれる。4 章の共通の約束に従い、標準出力は 1 行の JSON で、PR 本文とコミットメッセージは出力しない。結果のファイルの中身のうち出力に出すのは、形を確かめた宣言の値と、指摘の番号・場所・重大度だけである。

- **PR の引数:** `relay-check` と `relay-take` は、10 進の PR 番号か、このリポジトリの PR の URL（`https://github.com/<owner>/<repo>/pull/<n>` の形だけ。問い合わせや末尾の `/` を付けない）をとる。URL のリポジトリが、`gh` が作業ツリーから決めるリポジトリと違えば、終了コード `2` で止まる。ほかの `relay-*` は 10 進の PR 番号だけをとる。どれも PR を省略できない。
- **受け渡しの識別子（TOKEN）:** `relay-prompt` が出力する `token` である。`relay-take` は位置の引数で、ほかの結果のフェーズのサブコマンドは `--token` で受け取る。中身は読まずに不透明な文字列として扱い、そのまま渡す。長さは 1024 バイトまでで、ASCII の英数字・`.`・`-`・`_` だけからなる。別の版の道具が作った識別子は、基準値の記録を読む前に `token-stale` で止まる（道具を入れ直した後は、プロンプトを作り直す）。
- **結果のファイルの要約値（`--result-digest`）:** `relay-take` が出力する `resultDigest` である。結果のフェーズのほかのサブコマンドは、結果のファイルを読み直してこの値と比べ、違えば `result-changed` で止まる。`relay-take` が git のディレクトリに書いた取り込みの記録（`relay-take` の節）がないか、別の要約値のものでも `result-changed` で止まる。
- **基準値の記録:** `relay-prompt` は、git の状態の基準値と、プロンプトのファイルの要約値を、git のディレクトリの基準値の記録 `fixprguard-relay-<プロンプトの識別子>-baseline` に書く。結果のフェーズのサブコマンドは、この記録を 1 回だけ読み、受け渡しの識別子が指す記録と同じことを確かめてから使う。記録がないか、読めないか、違うときは `record-changed` で止まる（8 章）。
- **確かめる順序:** 結果のフェーズのサブコマンドは、どれも次の順に確かめる。
    1. 引数の形と、受け渡しの識別子の版。
    2. 引数で渡した文のファイル（`relay-finish` の `--message-file`、`relay-section` の `--section-file` と `--correction-file`）。
    3. 基準値の記録。ここで止まったときは、git も `gh` も起動しておらず、何も書いていない（`-stop` の記録も書かない）。
    4. 各サブコマンドの確かめ。git の状態の比べから始まる。
- **git の状態の比べ:** 結果のフェーズのサブコマンドは、どれも基準値の記録を確かめた後、ほかの確かめより先に、git の状態を記録の基準値と比べる。比べるものは `inspect` と同じもの（`relay-finish` は push 先を除く）に、置き換えの ref（`refs/replace`）と進行中の操作のファイル（`MERGE_HEAD`・`CHERRY_PICK_HEAD`・`REVERT_HEAD`・`BISECT_LOG`・`rebase-merge`・`rebase-apply`・`sequencer`）を加えたものである。違えば、ブランチは `wrong-branch`、HEAD と push 先は `head-drift`、ほかの部分は `git-state-changed`（`parts` に違った部分。置き換えの ref は `replace`、進行中の操作は `ops`）で止まる。commit を作った後の確かめで違ったときは、ブランチと HEAD の違いも `git-state-changed` になる（8 章）。
- **記録のファイル:** `relay-prompt` は、git のディレクトリに、上の基準値の記録と、プロンプトごとの記録 `fixprguard-relay-<プロンプトの識別子>-begin` を書き、監視の対象のファイルの違いで止まったときは `fixprguard-relay-<プロンプトの識別子>-stop` を書く。`relay-take` は、検査を通ったときに取り込みの記録 `fixprguard-relay-<プロンプトの識別子>-take` を書く。`begin`・`review-begin` の記録には触れない。`relay-section` が PR 本文を書いた後に、そのプロンプトの `-begin`・`-stop`・`-take` の 3 つの記録を消す。基準値の記録は残すので、同じ識別子で `relay-take` からやり直せる。使い終わった基準値の記録は、手で消してよい。残っていても、次の `relay-prompt` は止まらない。
- **結果のフェーズをしないプロンプトの記録を消す:** レビュアーが書くのをやめたなど、結果のフェーズを走らせないと決めたプロンプトの記録は、`relay-section` が消さないので残る。残った `begin` の記録があると、次の `relay-prompt` は終了コード `3` で毎回その識別子を挙げる。消すのは、そのレビュアーのセッションが終わり、作業ツリーと git の状態を確かめた後である（`git-state-changed` を調べるのに `begin`・`stop` の記録を使うため、調べ終える前には消さない）。記録は worktree ごとの git のディレクトリにあり、そのパスは作業ツリーで `git rev-parse --absolute-git-dir` が示す（ほかの worktree の作業ツリーでは `.git` はファイルなので、そこを探さない）。`<id>` をそのプロンプトの識別子（`relay-prompt` の出力の `promptId`）にして、作業ツリーで `d=$(git rev-parse --absolute-git-dir)` の後に `rm -f "$d/fixprguard-relay-<id>-begin" "$d/fixprguard-relay-<id>-stop" "$d/fixprguard-relay-<id>-take" "$d/fixprguard-relay-<id>-baseline"` を実行する。`build/` の下のプロンプトと結果のファイルは記録ではなく、残っていても次の `relay-prompt` は止まらない。

### `relay-check PR`

`/relayreview` を始める条件を確かめる。PR が open で、base が `main` で、head がこのリポジトリのブランチであること（違えば `pr-closed`・`base-not-main`・`cross-repository`）、チェックアウトしているブランチが PR の head のブランチであること（`wrong-branch`）、ローカルの HEAD が GitHub の PR の head であること（`head-drift`）、作業ツリーに未コミットの変更がないこと（`dirty-work-tree`）。

```sh
fixprguard relay-check --protocol 13 42
```

出力: `{"protocol":13,"pr":42,"head":"<SHA>"}`。`pr` は 10 進の PR 番号で、以後のサブコマンドにはこれを渡す。副作用: GitHub の読み取りだけ。

### `relay-prompt --inputs FILE --answers FILE --material FILE [--accept-open ID ...] PR`

プロンプトのファイルを `build/relayreview-<PR>-<プロンプトの識別子>-prompt.md` に書き、受け渡しの識別子を返す。`--inputs` は `decide relay-inputs` の出力、`--answers` は利用者の答え、`--material` はレビューの観点と材料のファイルである。書く前に、次の順に確かめる。3 つのファイルの形（`relay-inputs` の出力の版を知らなければ `inputs-version`）、`relay-check` と同じ条件、範囲を `origin/main` と HEAD から求め直した値との一致、答えと入力の過不足、モデルの値の文字。ほかのプロンプトの `begin` の記録が残っていれば、何も書かずに終了コード `3` で、`openPrompts` に識別子の一覧を返す。利用者が確かめたら、一覧の識別子ごとに `--accept-open` を渡して呼び直す。

```sh
fixprguard relay-prompt --protocol 13 --inputs /path/to/inputs --answers /path/to/answers --material /path/to/material 42
```

出力: `protocol`、`pr`、`promptId`（プロンプトの識別子）、`promptFile` と `resultFile`（作業ツリーの最上位からのパス。結果のファイルは、レビュアーが書く場所で、まだない）、`token`（受け渡しの識別子）、`head`（プロンプトの head）、`perspectiveChanged`（レビュアーの系統が、作った者かクロスチェックの系統と同じなら `true`）。終了コード `3` の出力は `{"protocol":13,"openPrompts":["<ID>"]}`。

副作用: GitHub の読み取り、`build/` の作成（ないとき）とプロンプトのファイルの作成（リンクをたどらず、既にある名前を置き換えない）、git のディレクトリへの基準値の記録と `begin` の記録の書き込み（この順）。書いた後に止まったときは、この実行が書いたプロンプトのファイルと基準値の記録を消す。

### `relay-take --findings-out FILE PR TOKEN`

レビュアーが書いた結果のファイルを検査する。次の順に確かめ、最初に当たったもので止まる。(1) 引数の形。(2) 基準値の記録（`record-changed`）。(3) git の状態（上の「git の状態の比べ」）と、作業ツリーに変更がないこと。(4) `build/` とプロンプトのファイルと結果のファイルがあり（`missing-file`）、通常のファイルであること（`not-regular`）。(5) プロンプトのファイルが、基準値の記録の中の要約値と合うこと（`prompt-changed`）。(6) GitHub の PR が `relay-check` と同じ条件を満たし、その head がプロンプトの head であること。(7) 結果のファイルの形（`result-rejected`。`rule` に規則の名前）。通ったときだけ、取り込みの記録（結果のファイルの要約値と、形の合わない指摘の番号）を worktree ごとの git ディレクトリに書き（同じプロンプトの前の記録は置き換える）、指摘の本文を `fence` と同じ区切りのブロックで囲んで、`--findings-out` のファイルに新しく書く。後のサブコマンドは、場所を範囲（プロンプトの head が追跡するパス、範囲が消したパス、範囲のコミット）からだけ読み直し、取り込みの記録が形の合わない指摘とした番号を形の合わない指摘のままにする。修正が ignore の規則を変えるか、消したファイルを戻しても、指摘の分け方は `relay-take` のときから変わらない。同じ名前のファイルかリンクが既にあれば `not-regular` で止まる。`--findings-out` は作業ツリーの外（スクラッチパッドなど）の新しいパスにする。

```sh
fixprguard relay-take --protocol 13 --findings-out /path/to/findings.md 42 '<token>'
```

出力: `protocol`、`pr`、`promptHead`（プロンプトの head）、`promptCreated`（プロンプトを作った時刻）、`model` と `family`（結果のファイルが宣言したレビュアーのモデルと系統。モデルは 100 文字までのデータとして扱う）、`familyDiffers`（宣言の系統が、プロンプトを作るときに利用者が答えた系統と違えば `true`）、`perspectiveChanged`、`author` と `crossCheck`（系統の比べ）、`authorSeries` と `crossCheckSeries`（系列の比べ）、`findings`（形の合う指摘の `number`・`kind`・`path`・`start`・`end`・`commit`・`severity`）、`malformed`（形の合わない指摘の番号）、`findingsFile`、`resultDigest`。さらに、(5) で要約値を確かめたプロンプトのファイルの値の区画から、`promptId`（プロンプトの識別子）、`range`（`<base40>..<head40>`）、`kinds`（PR の種類の名前の配列）、`authors` と `crossChecks`（作成者とクロスチェックのモデルごとの `source`（`record` か `answer`）・`family`・`series`（分からなければ空）・`model`）を出力する。結果のフェーズの手順は、これらの値を出力から取り、プロンプトのファイルを自分では探さず読まない。指摘の本文は出力しない。副作用: GitHub と `git ls-remote` の読み取り、取り込みの記録の書き込み、指摘のファイルの作成、止まったときの記録。

**比べの結果。**

| 値 | 意味 |
|---|---|
| `none` | 比べる側にモデルがない |
| `different` | 比べる側のどのモデルとも違う |
| `incomparable` | 同じものはなく、比べの一方が `Other` か、レビュアーの系列が分からない |
| `same` | 比べる側のモデルのどれかと同じ |

**場所の種類。**

| `kind` | 意味 |
|---|---|
| `file-lines` | 追跡しているファイルの行か行の範囲（`path`・`start`・`end`） |
| `file` | 追跡しているファイル全体（`path`）。範囲が消したファイルも、作業ツリーのそのパスに何もないか、git がそのパスの名前のまま無視しないファイルとして挙げるファイルがあるとき（直す修正が戻したとき）に限って名指せる。大文字小文字だけが違う名前のファイルは名指せない |
| `pr-body` | PR 本文 |
| `commit` | 範囲の中のコミット（`commit`） |

**拒否の規則。**

| `rule` | 意味 |
|---|---|
| `encoding` | 有効な UTF-8 でない、BOM で始まる、または制御文字（LF とタブを除く。NUL・CR・DEL を含む）を含む |
| `too-large` | 1 MiB を超える |
| `header` | 宣言の項目・値・順・終わりの行が合わない |
| `prompt-id` | 宣言のプロンプトの識別子が、このプロンプトのものでない |
| `range` | 宣言の範囲が、プロンプトの範囲でない |
| `findings` | 指摘の区切り・欄・件数（30 件まで）・コードブロック・「指摘なし」の形が合わない |

### `relay-changes --token TOKEN --result-digest D --fix F<n> ... PR`

直す指摘（`--fix`。1 つ以上、形の合う指摘の番号）を受け取り、作業ツリーのプロンプトの head からの変更を数え上げて、判定した集合の識別子を返す。基準値の記録を確かめてから git の状態を比べ（HEAD はプロンプトの head、push 先もプロンプトの head）、受け渡しのファイルを読み直して結果のファイルを検査し直す。次の変更は、利用者が確かめる変更として `confirm` に挙げ、終了コード `3` を返す。直す指摘の場所（ファイルか行）の外の変更（`README.md` を直すときの `README.en.md` は除く）、実行関連ファイル（6 章）、追加・変更・削除でない変更（種類の変更やリンクなど）。

```sh
fixprguard relay-changes --protocol 13 --token '<token>' --result-digest '<resultDigest>' --fix F1 --fix F3 42
```

出力: `protocol`、`judgedSet`（`relay-finish` に渡す。変更の集合と直す指摘の番号と `--result-digest` から決まるので、`--fix` の番号が 1 つでも違うか、取り込み直した別の結果のファイルのものなら、確かめる変更の一覧が同じでも使えない）、`changes`（変更のあるパスの数）、`confirm`（各要素は `inspect` の `outOfScope` と同じ形）。副作用: `git ls-remote` の読み取りと、止まったときの記録だけ。作業ツリーは変えない。

### `relay-finish --token TOKEN --result-digest D --fix F<n> ... --judged-set ID [--accept-execution ID] --message-file FILE PR`

修正のコミットを作る。`relay-changes` と同じ確かめと判定をやり直し（ただし push 先は比べない。`finish` と同じく、commit は push 先に触れないため）、変更の集合と `--fix` と `--result-digest` が `--judged-set` を作ったときと同じでなければ `judged-set-changed` で止まる。`confirm` があったときは、利用者が確かめた後に `--accept-execution` に同じ判定した集合の識別子を渡す（なかったときは渡さない）。その後は `finish` と同じ順（整形、build checks、stage、commit、commit の後の確かめ）で進む。判定した集合が空なら、何もせずに終了コード `2` で止まる（`finish` と違い、成功を返さない）。commit の件名は `fix: address relay review <プロンプトの識別子> on PR #<PR>` で、本文は `--message-file` の内容である。

本文のファイルは、`finish` の本文のファイルと同じ検査（通常のファイル、64 KiB 以下、空白だけでない有効な UTF-8、拒否するメンション）に加えて、次を満たさなければならない。どの行も `F<n>: <説明>`（`<n>` は `--fix` の番号）か `Editorial correction: <説明>` で、`--fix` のどの番号にも `F<n>:` の行がある。空の行がない。`@` と `<`、制御文字（行を終える LF を除く）・書式文字・非文字、close・fix・resolve の語形に issue の参照が続く形を含まない。満たさなければ、基準値の記録を読む前、git を起動する前に、終了コード `2` で止まる。

```sh
fixprguard relay-finish --protocol 13 --token '<token>' --result-digest '<resultDigest>' --fix F1 --judged-set '<judgedSet>' --message-file /path/to/message.txt 42
```

出力: `committed` と `commit`（作った commit の SHA）。副作用: `finish` と同じ（整形、build checks の書き込み、stage、commit。push はしない）と、止まったときの記録。

### `relay-record --token TOKEN --result-digest D --necessary N --optional N --rejected N --unverified N --fixed F<n> ... PR`

記録のコミット（空の commit）を作る。基準値の記録を確かめ、git の状態を比べる。HEAD が修正のコミット（唯一の親がプロンプトの head）で、push 先がプロンプトの head であることを確かめ、作業ツリーと index に変更がないこと、受け渡しのファイルを読み直して結果のファイルが同じことを確かめる。4 つの件数（10 進の 0 以上の数）の和は形の合う指摘の数で（どの件数も、その数を超えてはならない）、`--fixed`（1 つ以上）は修正のコミットの本文の `F<n>:` の番号と同じでなければならない。違えば終了コード `2` で止まる。修正のない走らせでは記録のコミットを作らない（HEAD がプロンプトの head なら `head-drift` で止まる）。修正のコミットの件名が `relay-finish` の件名（このプロンプトと PR のもの）でないか、本文が `relay-finish` の本文の規則に合わないか、`F<n>:` の番号が形の合う指摘の番号でなければ、`relay-finish` が作ったのでないコミット（別のプロンプトのものか、規則に合わない本文のもの）として `git-state-changed` で止まる（同じ形に手で作ったコミットは見分けない。7.2.7）。件名は `chore: record relay review <プロンプトの識別子>` で、本文は次の 1 行である。道具がプロンプトの値と結果のファイルの宣言から組み立て、呼び出し元の値は件数と `--fixed` だけを使う。

```text
Relay review: run <base 12 桁>..<head 12 桁> (prompt <ID>; kind <種類>; reviewer <系統>; author <比べ>; cross-check <比べ>; necessary N, optional N, rejected N, unverified N, malformed N; fixed F1,F3)
```

```sh
fixprguard relay-record --protocol 13 --token '<token>' --result-digest '<resultDigest>' --necessary 1 --optional 0 --rejected 0 --unverified 0 --fixed F1 42
```

出力: `committed` と `commit`。commit の後に、状態・ブランチ・親・ツリー・記録されたメッセージを確かめ、違えば `git-state-changed` で止まる。副作用: `git ls-remote` の読み取り、空の commit、止まったときの記録。

### `relay-push --token TOKEN --result-digest D --commit SHA PR`

記録のコミットを push する。基準値の記録を確かめた後、push の直前に、git の状態が基準値と同じで、HEAD が `--commit` の記録のコミット（唯一の親が修正のコミットで、その唯一の親がプロンプトの head）、push 先がプロンプトの head であること、結果のファイルが同じこと、GitHub の PR が `relay-check` と同じ条件を満たし、その head がプロンプトの head であること、記録のコミットと修正のコミットのメッセージが `relay-record` と `relay-finish` の書いた形であること（修正のコミットの `F<n>:` の番号は、`relay-record` と同じく形の合う指摘の番号でなければならない。記録の行は、結果のファイルとプロンプトから組み立て直した行と、行が宣言する件数で一致し、件数が形の合う指摘の数に合うこと。違えば `git-state-changed`）を確かめ、`gh` の後にもう一度 git の状態を比べる。すべて通ったときだけ、明示した refspec で、タグとサブモジュールを伴わずに、force でなく push する。

```sh
fixprguard relay-push --protocol 13 --token '<token>' --result-digest '<resultDigest>' --commit '<SHA>' 42
```

出力: `{"protocol":13,"pushed":true,"commit":"<SHA>"}`。副作用: GitHub と `git ls-remote` の読み取り、push、止まったときの記録。

### `relay-section --token TOKEN --result-digest D --section-file FILE [--correction-file FILE] --expect-head SHA [--check] PR`

PR 本文の節 `## 受け渡しのレビュー` に、プロンプトの小見出し `### <プロンプトの識別子>` と `--section-file` の文を書く。節がなければ本文の末尾に足し、小見出しがあれば置き換える。小見出しの外のバイトは変えない。`--correction-file` を渡したときは、訂正の段落を節の直前に足す（その直前の行が既に同じ段落で終わっていれば足さない）。どちらのファイルも、通常のファイルで 64 KiB 以下、空白だけでない有効な UTF-8 で、次を含まないことを満たさなければならない（満たさなければ終了コード `2`）。行頭から 3 個までの空白の後に `#` が続く行、`=` だけか `-` だけの行（setext の見出しの下線。後ろの空白とタブは含めてよい）、閉じないコードブロックと、CommonMark が別に読みうる囲いの行（PR 本文と同じ規則）、`@` と `<`、拒否するメンション、制御文字（行を終える LF を除く。タブと CR を含む）・書式文字・非文字、close・fix・resolve の語形に issue の参照が続く形。

書く前に（`--check` でも）、基準値の記録を確かめてから、git の状態が基準値と同じで、HEAD がプロンプトの head か記録のコミットであること、受け渡しのファイルが同じこと、HEAD が記録のコミットなら、そのコミットと修正のコミットのメッセージが `relay-push` と同じくこのプロンプトのものであること（違えば `git-state-changed`）、GitHub の PR が条件を満たし、GitHub の PR の head と `git ls-remote` の push 先が、どちらも `--expect-head` であることを確かめる。`--expect-head` は、push の前の `--check` と修正のない走らせではプロンプトの head、push の後は記録のコミットを渡す。`--check` でなく、HEAD が記録のコミットのときに `--expect-head` が記録のコミットでなければ、`head-drift` で止まる（push の前に PR 本文を書かない）。`gh` の後に git の状態を比べ直すとき、HEAD が最初に確かめたコミットから動いていれば、`--check` でも `head-drift` で止まる。今の本文が拒否するメンションを含めば `current-body-mention`、節か同じ小見出しが 2 つ以上あるか、閉じないコードブロックか、CommonMark が見出しやコードブロックとして別に読みうる行（7.1）か、HTML ブロックとして読みうる範囲（7.1）の中の囲い・見出し・setext の下線の行か、単独の CR があれば `section-ambiguous`、書いた後の本文が 64 KiB を超えれば `body-too-large` で止まる。コードブロックの中の行は見出しとして読まない。

```sh
fixprguard relay-section --protocol 13 --token '<token>' --result-digest '<resultDigest>' --section-file /path/to/section.md --expect-head '<SHA>' --check 42
```

出力: `{"protocol":13,"written":false}`（`--check`）か `{"protocol":13,"written":true}`。`--check` は確かめだけをして何も書かない。副作用: GitHub と `git ls-remote` の読み取り、PR 本文の書き込み（本文だけを標準入力で渡す）、そのプロンプトの 3 つの記録（開始・停止・取り込み）の削除（基準値の記録は残す）。読んでから書くまでの間に他者が本文を書き換えると、`append-pr` と同じく上書きする。

## 6. 範囲の規則

`inspect` は、`--thread` で渡したスレッドの `path`（GitHub から取り直したもの）ごとに、範囲に入るファイルを次の規則で決める。

1. `path` そのもの。
2. `path` と同じディレクトリのファイル（サブディレクトリの中は含まない）。ただし、許可リスト（下の表）に当たるファイルだけ。
3. `path` が `docs/tasks/NNNN_<name>/` の中にあれば、そのディレクトリの下のファイル（サブディレクトリの中を含む）。ただし、許可リストに当たるファイルだけ。
4. ただし、コマンドの実行に関わるファイル（実行関連ファイル。下の表）は、スレッドの著者と `path` にかかわらず範囲外とする。`path` そのものでも範囲外である。
5. 名前を変えたファイルは、変える前の削除と変えた後の追加を、それぞれ判定する。
6. 通常のファイル以外の変更（シンボリックリンク、サブモジュール、ファイルの種類の変更、FIFO やデバイス、8 MiB を超えるファイル）は、パスにかかわらず範囲外とする。

規則 1 には許可リストを当てない。実行関連ファイルでないファイルは、`path` そのものなら種類を問わず範囲に入る。

**パスの検査。** 有効な UTF-8 で制御文字を含まず、絶対パスでなく、`..` の要素を含まず、正規化で変わらないパスだけを判定する。それ以外は範囲外とし、出力に `path` を出さない。ASCII でない文字を含むパスは、`path` とバイト単位で一致するときだけ範囲に入る。

**実行関連ファイル。** 規則 4 で、スレッドの著者と `path` にかかわらず範囲外とするファイル（拒否リスト）である。範囲外の変更は `inspect` の終了コード `3` で利用者の確認に回るので、修正のフェーズが変えた実行関連ファイルは、利用者が確かめるまで build checks で使われない。次の 3 つの部分からなる。

- build checks と CI が、設定として読む、またはコンパイル・実行するファイル。Go のビルドの入力（Go がパッケージのビルドで、`.go` のファイルのほかに扱うファイル）を含む。
- 指示ファイル。Claude Code や自動レビュアーが、置かれたディレクトリへの指示として自動で読むファイルである。最上位の `CLAUDE.md`・`AGENTS.md` も含む。
- `.` で始まる要素（ディレクトリの名前またはファイルの名前）を含むパス。`.claude/`・`.github/` の下のファイルや、`.gitignore`・`.gitattributes` は、どの階層にあってもこれに当たる。

照合は ASCII の大文字小文字を同一視して行う（大文字小文字を区別しないファイルシステムでは `makefile` と `Makefile` が同じファイルを指すため）。一覧は `internal/fixprguard/scope.go` の定義（Go のビルドの入力の接尾辞は `internal/gitstate/watch.go` の定義）と同じである。

| 形 | 項目 |
|---|---|
| どの階層でも、この名前のファイル | `makefile`、`gnumakefile`、`go.mod`、`go.sum`、`go.work`、`go.work.sum` |
| どの階層でも、この名前の指示ファイル | `claude.md`、`agents.md`、`claude.local.md`、`agent.md`、`gemini.md`、`agents.override.md` |
| どの階層でも、この拡張子のファイル | `*.mk` |
| どの階層でも、この拡張子の Go のビルドの入力 | `*.c`、`*.h`、`*.cc`、`*.cpp`、`*.cxx`、`*.hh`、`*.hpp`、`*.hxx`、`*.m`、`*.s`、`*.sx`、`*.f`、`*.for`、`*.f90`、`*.swig`、`*.swigcxx`、`*.syso` |
| どの階層でも、`.` で始まる要素を含むパス | `.*`（例: `.claude/`・`.github/` の下のすべてのファイル、`.golangci.yml`・`.gitignore`・`.gitattributes`・`.tool-versions`・`.mise.toml`、`extension/.npmrc`・`extension/.node-version`・`extension/.prettierrc.json`・`extension/.prettierignore`） |
| この下のすべてのファイル | `extension/scripts/` |
| `extension/` の直下のファイル | `extension/package.json`、`extension/package-lock.json`、`extension/eslint.config.js`、`extension/tsconfig.json`、`extension/tsconfig.core.json`、`extension/tsconfig.build.json` |

**許可リスト。** 規則 2・3 で範囲に入りうるファイルの種類である。実行関連ファイルでなく、次のどれかに当たるファイルだけが、規則 2・3 で範囲に入る。(a)・(b) は大文字と小文字を区別して照合する（`README.MD` や `TestData/` の下のファイルは当たらない）。(c) は、実行関連ファイルと同じく大文字小文字を同一視する。

| 形 | 項目 |
|---|---|
| (a) 名前がこの拡張子で終わる（大文字小文字を区別する） | `*.md`、`*.txt` |
| (b) ディレクトリの要素のどれかがこの名前（大文字小文字を区別する） | `testdata/` |
| (c) `.go` の規則（下記。大文字小文字を同一視する） | `*.go` |

`.go` の規則: `.go` のファイルは、規則 2 では、`path` が `.go` のファイルで同じディレクトリにあるときだけ範囲に入り（同じパッケージのテストの修正）、規則 3 では範囲に入らない。名指しされた想定外の著者のスレッドでは、`path` そのもの以外の `.go` のファイルは範囲外である。`make test` が範囲内の `.go` のファイルをコンパイルして実行するためである。`.go` のファイルには、(b) にかかわらずこの規則だけを当てる（`testdata` の下の `.go` のファイルも、この規則で判定する）。

**判定の順序。** `inspect` は、範囲外になった理由を出力しない。一覧のパスを次の順序と上の 2 つの表に照らせば、理由が分かる。規則 6 に当たる変更と、パスの検査に通らないパスは、この順序の前に範囲外になる。それ以外の変更したパスを、1 つのスレッドの `path` について、次の順に調べる。どれかのスレッドで範囲内になれば、その変更は範囲内である。

1. 実行関連ファイルなら範囲外。
2. 変更したパスが `path` そのものなら範囲内（規則 1）。
3. 変更したパスが ASCII でない文字を含めば範囲外。
4. `.go` のファイルなら、`.go` の規則で決める。名指しの有無で結果が変わるのは、この段だけである。
5. 規則 2・3 のどちらの場所にもなければ範囲外。
6. 許可リストの (a) または (b) に当たれば範囲内。当たらなければ範囲外。

## 7. ツールが保証すること・しないこと

### 7.1 保証すること

| 保証 | 仕組み |
|---|---|
| 想定外の著者のスレッドの本文を取得しない | 判定は本文を含まない問い合わせで行い、本文は処理するスレッドについてだけ取得する。判定と本文の取得の間にコメントが変わったスレッドは、指紋の不一致で処理しない |
| 区切りのブロックを本文が終わらせられない | nonce が本文に含まれないことを確かめる。`begin` の `threads` は 1 行の JSON なので、本文の改行や引用符は区切りの行を作れない |
| 範囲外の変更を、利用者の確認なしに commit しない | `inspect` が範囲外を一覧にして終了コード `3` を返し、`finish` は判定した集合と一致する変更だけを commit する。`/runpr` のマージの前のクロスチェックの commit には当てはまらない（範囲の検査を受けない。7.2.3） |
| 判定の後に現れた変更を commit しない | `finish` が、判定した集合との厳密な一致を build checks の前と後で確かめ、判定したパスだけを stage する |
| 書き換えられた hooks・config・info で git を起動しない | `inspect`・`finish`・`push`・`review-check`・`review-push` が、まず git のディレクトリの場所、config のファイルの種類、info の 5 つのファイル（共有の git ディレクトリの `info/exclude`・`info/attributes`・`info/grafts`・`shallow` と、worktree ごとの git ディレクトリの `info/sparse-checkout`）を、git を起動せずにファイルだけで比べる。次に、コマンドを起動しない `git config --list` だけを起動し、今のブランチと `main` を除く、ほかのブランチの `branch.<name>.*` の設定を除いた設定の値の一覧を基準値と比べる。config と info を比べる前に起動する git は `git config --list` だけで、違えば、ほかの git・`gh`・make を起動しない。hooks は、設定の値の一覧が一致した後に `git rev-parse --git-path hooks` で場所を求め、ディレクトリ自体（シンボリックリンクなら向き先を記録したうえでたどる）と中の各エントリを info と共通のエントリの記録（有無・種類・9 ビットの権限・通常ファイルの中身・シンボリックリンクの向き先とたどった先）で比べる。hook を実行しうるコマンドより前である。設定の値の一覧を変えない編集は検出しない。ほかのブランチの設定の書き換えは、残余のリスクである（7.2） |
| メンションを含む文面を GitHub に送らない | `reply` の本文、`edit-pr` のタイトル・本文、`finish` の本文のファイル、`append-pr` のファイルと足した後の PR の本文が `@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai` のどれかを（ASCII の範囲で大文字と小文字を区別せず、語の一部でも）含めば、GitHub に書き込む前に（`finish` は commit の前に）拒否する（`append-pr` で今の PR 本文が既に含むときは終了コード `1` の `current-body-mention`、それ以外は終了コード `2`）。`finish` の本文のファイルは `@` を、`append-pr` のファイルは `@` と `<` を含むだけで拒否する。利用者のアカウントの投稿が、メンションで自動レビュアーを動かすのを防ぐ。コマンドの文書が投稿の前に行う確認に重ねる裏の守りである |
| 返信と PR の説明がシェルのコマンドにならない | `reply`・`edit-pr`・`append-pr` はシェルを介さず、本文を標準入力で渡す。`finish` は本文をシェルを介さずに 1 つの引数として `git commit` に渡す |
| `finish` の commit の本文に訂正の行のほかの行を入れない | `finish` の本文のファイルは、どの行も `Editorial correction: ` で始まらなければ拒否する。commit の後に、記録されたメッセージが検査した本文から組み立てたものと一致することを確かめる |
| fork の PR の head を扱わない | `head`・`list`・`begin` が最初に確かめる |
| `/runpr` のマージの前のクロスチェックと、作成コマンドの依頼の結果の記録で、比べた時点の git の状態が基準値と同じであること | `.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」が、最初、build checks・README の同期の検査・ステージの前と、記録の commit の前に、`/runpr` が GUARD として渡す `review-check` を呼ぶ。作成コマンドでは、`.claude/commands/_lib/pr-review-request.md` が、ローカルの CLI レビューの GUARD と、記録の commit の前で同じ呼び出しをする。`review-check` は、config・info・hooks・対象のファイル・index のフラグ・HEAD がいるブランチと、HEAD が基準値の commit から 1 本につながること（マージの commit・親のない commit を含まないこと）を比べる |
| `/runpr` のマージの前のクロスチェックと、作成コマンドの依頼の結果の記録で、確かめていない commit を push しない | `review-push` が、`review-check` と同じ比較に加えて push 先が基準値の commit であることを確かめ、比べた HEAD の OID を明示した refspec で、タグとサブモジュールを伴わずに push する |
| git が無視するファイルのうち監視の一覧に当たるものの作成・書き換え・削除を、`inspect`・`finish`・`push`・`review-check`・`review-push` が基準値と比べて検出する | `begin`（と `review-begin`）が、`git ls-files --others --ignored --exclude-standard` で列挙した無視されるファイル（git が 1 つの項目として示す入れ子のリポジトリは、ツールが中をたどる）のうち、下の監視の一覧に当たるもの（対象のファイル）と、必ず含める `.claude/settings.local.json` の状態を基準値に記録する。`inspect`・`finish`（build checks の後を含む）・`push`・`review-check`・`review-push` は、config と hooks の後に同じ手順で状態を求めて比べ、違えば `git-state-changed`（`ignored`）で止まる。状態は、有無・種類・内容・実行の許可・シンボリックリンクの文字列とたどる先である。パス・名前・内容は出力せず、git のディレクトリの記録のファイルにだけ書く |
| 受け渡しのレビューで、プロンプトを作った後の git の状態の変化を見逃さない | 結果のフェーズのサブコマンド（`relay-take` から `relay-section` まで）が、どれも基準値の記録を確かめた後、最初に git の状態をその基準値と比べる。`inspect` と同じものに加え、置き換えの ref と進行中の操作のファイルも比べる。`relay-take` は、受け渡しのファイルと GitHub より先に比べるので、レビュアーがプロンプトのファイルを消すか書き換えても、状態の変化が `prompt-changed` に隠れない |
| 受け渡しのレビューで、書き換えられた基準値の記録で判定しない | 結果のフェーズのサブコマンドは、基準値の記録が受け渡しの識別子の指すものと同じときだけ使い、違えば `record-changed` で止まる。git も `gh` も起動する前に確かめる。成り立つのは、識別子をプロンプトのフェーズの表示から写して渡すときだけである（7.2.7） |
| 受け渡しのレビューの結果のファイルを、形を確かめずに使わない | `relay-take` が結果のファイルを 6 つの規則で検査し、1 つでも外れれば全体を拒否する（`result-rejected`。規則の名前だけを示す）。出力には宣言の値と指摘の場所だけを出し、指摘の本文は区切りのブロックで指摘のファイルに書く。後のサブコマンドは、結果のファイルを読み直して `relay-take` の要約値と比べる |
| 受け渡しのレビューの修正のコミットの本文に、記録の行・メンション・issue を閉じる語を入れない | `relay-finish` の本文のファイルは、どの行も `F<n>: ` か `Editorial correction: ` で始まらなければ拒否し、`@`・`<`、close・fix・resolve の語形に issue の参照が続く形を含めば拒否する。記録の行は、`relay-record` がプロンプトの値と宣言から組み立てる。`relay-record` と `relay-push` は、修正のコミットのメッセージがこのプロンプトの件名と本文の規則に合うこと、記録のコミットの行がこのプロンプトの範囲・識別子と修正のコミットの `F<n>` に合うことを確かめ直すので、別のプロンプトのコミットや、規則に合わない本文のコミットは記録も push もしない（手で同じ形に作ったコミットは見分けない。7.2.7） |
| 受け渡しのレビューで、push の前に PR 本文を書かない | `relay-section` は、HEAD が記録のコミットのとき、`--check` でなければ、`--expect-head` が記録のコミットで、GitHub の PR の head と push 先がそれと同じことを求める |
| 受け渡しのレビューで、PR 本文の節の外を変えない | `relay-section` は、プロンプトの小見出しを置き換えるか、節の末尾に足すだけで、ほかのバイトを変えない。節か同じ小見出しが 2 つ以上あるか、閉じないコードブロックがあるか、CommonMark が見出しやコードブロックとして別に読みうる行（1〜3 個の空白で字下げした囲い、情報文字列にバッククォートを含むバッククォートの囲い、コードブロックの中の、字下げしたか空白・タブが続く閉じの囲い、別の形の節の見出し、節の中の字下げした・タブが続く・文字のない第 1〜第 3 レベルの見出し、別の形のプロンプトの小見出し、空でない行の後の setext の下線）、HTML ブロックとして読みうる範囲（`<` で始まる行から、その種類の終わりと、その中の行が始めうるブロックの終わりのうち、最も後まで）の中の囲い・見出し・setext の下線の行、単独の CR（CommonMark は行の終わりと読む）があれば、書かずに止まる |

**監視の一覧。** 対象のファイルは、git が無視するファイル（`.gitignore`・`info/exclude`・グローバルの除外のファイルのどれで無視されてもよい）のうち、作業ツリーの最上位からのパスが次の表に当たるものである。表の項目は `internal/gitstate/watch.go` の定義と同じで、`cmd/fixprguard/docs_test.go` が一致を確かめる。

| 形 | 項目 |
|---|---|
| 最上位のこのディレクトリの下のすべて（ディレクトリそのものを含む） | `.claude/`、`.agents/` |
| 最上位のこの名前のファイル（先頭のスラッシュは最上位だけで当たる印） | `/.env`、`/.envrc`、`/claude.local.md` |
| どの階層でも、この名前のファイル | `claude.md`、`agents.md`、`agent.md`、`gemini.md`、`agents.override.md`、`makefile`、`gnumakefile`、`go.mod`、`go.work` |
| どの階層でも、名前がこの文字列で終わるファイル（名前がその文字列だけのものを含む） | `*.go`、`*.mk`、`*.c`、`*.h`、`*.cc`、`*.cpp`、`*.cxx`、`*.hh`、`*.hpp`、`*.hxx`、`*.m`、`*.s`、`*.sx`、`*.f`、`*.for`、`*.f90`、`*.swig`、`*.swigcxx`、`*.syso` |

照合は、すべての行で Unicode の単純な大文字小文字の変換で同一視する（KELVIN SIGN と `k`、LONG S と `s` を含む）。不正な UTF-8 のバイトは、同じバイトだけを同一視する。パスは正規化しない。範囲の規則（6 章）とは別の一覧で、共有するのは Go のビルドの入力の拡張子だけである。FIFO・ソケット・デバイスは、git が無視されるファイルとして示さないので対象にならない（`.claude/settings.local.json` は例外で、種類を記録する）。最上位の `.claude/` または `.agents/` の下に名前が `.git` と同一視できるものがあれば、git がその下を列挙しないので `git-failed` で止まる（git が無視されるものとして示す入れ子のリポジトリのものを除く）。

### 7.2 保証しないこと

#### 7.2.1 著者の判定と GitHub への書き込み

- `--reviewer` で渡した名前の集合が、`.claude/commands/_context.md` の `Automated reviewer list` の名前と同じであること。ツールは `_context.md` を読まない。名前を渡し忘れても、その Bot のスレッドは `other-bot` で信頼されないだけである。
- 同じ秒の内の再編集。指紋の時刻は秒の単位である。
- 返信と PR の説明の本文の内容のうち、メンションのほかのもの。ツールが検査するのは、ファイルの種類・大きさ・文字コードと、`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai` のメンションだけである。全角の `＠codex`・`＠coderabbitai`・`＠sourcery-ai`・`＠sourceryai`、`@` と名前の間に幅のない文字を挟んだ形は、GitHub のメンションにならないので検査しない。ただし、Sourcery AI は GitHub のメンションではなくコメントの本文に応じうる（ログイン名と違う `@sourceryai` にも応じた。タスク 0122 の観測の記録）ので、これらの形に応じないことは確かめていない。また、セッションは Bash で `gh` を直接実行できるので、メンションの検査は抜け道のない境界ではない。`finish` の本文のファイルは、これに加えて `@`・制御文字などの文字と行の形を、`append-pr` のファイルは `@` と `<` を検査するが（5 章）、訂正の説明が正しいかは検査しない。`<` の拒否が防ぐのは HTML のコメントで文を隠すことだけで、Markdown のリンク参照の定義（`[//]: # (...)` など）で隠す形は検査しない。
- メンションのない返信への自動レビュアーの応答。Sourcery AI は、自身が始めたスレッドへのメンションのない返信にも、チャットとして応答しうる（公式文書。タスク 0122 の要件定義書 4.2 と観測の記録 2.9）。メンションの拒否が防ぐのはメンションによるコマンドの起動だけで、`reply` の本文がこの応答を引き出すことは防がない。
- `append-pr` が PR の本文を取得してから書き込むまでの間の、ほかの人の編集。その編集は上書きされる。`gh pr edit` には、取得したときの本文と一致する場合だけ書き込む条件付きの更新がないためである。`edit-pr` の書き込みにも同じ余地がある。

#### 7.2.2 区切りのブロックとコマンドの文書

- エージェントが区切りの内側の指示に従わないこと。区切りの偽造は防ぐが、LLM の振る舞いは保証できない。
- `inspect` から `finish` までを呼ぶ順序、利用者への確認、名指しを直前の報告にあるスレッドに限ること。これらはコマンドの文書（セッション）に依存する。

#### 7.2.3 変更範囲

**隠された変更。**

- 監視の一覧（7.1）に当たらない、git が無視するファイルの書き換え。7.2.5 の残余のリスクである。監視の一覧に当たるものは、`inspect`・`finish`・`push`・`review-check`・`review-push` が検出する（7.1）。
- 作業ツリーの中の `.gitignore` やグローバルの除外のファイルで隠したファイルのうち、対象のファイルでないもの。隠したファイルは無視されるファイルとして列挙されるので、監視の一覧に当たれば検出する。当たらなければ、変更の集合にも現れない。隠した変更は commit されないが、build checks が実行することは防げない。
- index の stat の偽造で隠した変更。
- 自分自身を無視させる `.gitignore`（2 つ前の項目の一部）。下の階層に、自分自身と別のファイル（`foo.syso`・`CLAUDE.md`・`AGENTS.md` など）を無視させる `.gitignore` を置くと、どちらも変更の集合に現れないので、範囲の規則（6 章）は判定しない。無視されたファイルは commit されないが、作業ツリーに残る。`foo.syso`・`CLAUDE.md`・`AGENTS.md` のように監視の一覧に当たるものは、対象のファイルとして検出する（7.1）。6 章の表にない別のツールの指示ファイルなど一覧に当たらないファイルは、無視されると GitHub に届かないが、ローカルのセッションが読むことは防げない（7.2.5）。

**範囲内として commit・push されるもの。**

- 範囲内のテストのコードが build checks で実行されること。`finish` と `push` は、そのコードが範囲内のファイルや hooks を書き換えたことは検出する。
- 指示として読まれる `.md` の文書の書き換え。手順書が読んで従うよう指示する文書（`/fixpr` が読む本書や要件定義のプロセスのガイドなど）、`AGENTS.md` が自動レビュアーに示す文書、PR-Agent が読む `docs/dev/security.md` は、指示ファイルではないので、規則 2・3 で範囲に入る。そこに書かれた指示は commit・push され、同じブランチの後のセッションや自動レビュアーが読む。変更は PR の diff に現れるので、マージの前に人が確かめる。
- `testdata` の下のファイル。実行関連ファイルと `.go` のファイル（`.go` の規則で判定する）を除き、種類を問わず規則 2・3 で範囲に入る（許可リストの (b)）。テストが読むが、テストがそれを実行しない限り、実行されるコードにはならない。
- 規則 1 で範囲に入るファイル。実行関連ファイルでないファイルは、`path` そのものなら種類を問わず範囲に入る。たとえば、スレッドの `path` が `.sh` のファイルなら、その書き換えは範囲内である。
- 拒否リストに載らず読まれる・実行されるファイル。拒否リストは網羅できない。規則 1 で範囲に入る、実行関連ファイルでないファイルが、別のツールに設定や指示として読まれることは防げない。6 章の表にない名前の指示ファイルのうち名前が `.md` で終わるものと、`.txt` の名前で読まれるファイル（`vendor/modules.txt`・`CMakeLists.txt` など。リポジトリには今はない）も、許可リストの (a) に当たるので、規則 2・3 で範囲に入る。
- 同じパッケージの `.go` のファイル。信頼する著者のスレッドでは、`path` が `.go` のファイルなら、`.go` の規則で同じディレクトリの `.go` のファイルが範囲に入り、cgo の前文（`import "C"` の前の C のコードと `#cgo` の指示）も書ける。名指しのスレッドでも、`path` そのものの `.go` のファイルには、規則 1 で cgo の前文を書ける。第三者が自動レビュアー（CodeRabbit・Sourcery AI）を介して信頼する著者のスレッドを作れば、この位置に至りうる（7.2.6）。
- ファイルシステムの Unicode の畳み込みによる別名。拒否リストの照合は `strings.ToLower` で小文字にするだけで、大文字小文字を区別しない macOS のボリュームの畳み込みとは一致しない。APFS では、`agentſ.md`（U+017F）が `AGENTS.md` として、`makeﬁle`（U+FB01）が `makefile` として開かれる。規則 2・3 では ASCII でない文字を含むパスは範囲外なので、影響は規則 1 の位置に限られる。そのパスがすでに PR の diff にあり、スレッドが付いている必要がある。第三者が自動レビュアーを介してスレッドを作れる間は、この位置にも至りうる（7.2.6）。

**範囲の検査を受けないもの。**

- `/runpr` のマージの前のクロスチェックの修正。クロスチェックの指摘を直す commit、README の同期の commit、記録の行だけを持つ空の commit（記録の commit。`.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」の step 5）は、`inspect` の範囲の規則（6 章）を通らずに作られ、`review-push` で push される。`review-push` は git の状態を比べるが、変更のパスは判定しない。作成コマンドが `review-push` で push する、ローカルの CLI レビューの修正と記録の commit も同じである。

**利用者が範囲外の一覧で見落としうるもの。**

- 双方向の書式文字によるパスの見せかけ。パスの検査は制御文字を拒否するが、U+202E などの書式文字は拒否しない。`/fixpr` が示す範囲外の変更の一覧で、`.syso` のパスが `.go` のパスのように見えうる。範囲外になった理由は出力しないので、利用者は名前を目で見て判断する。
- 確認への慣れ。許可リストの外の正当な変更（`.ts` のテストなど）は、毎回範囲外として確認に回る。「続ける」と答えることに慣れると、長い一覧の中の危険なパス（指示ファイルや Go のビルドの入力）を見落としうる。一覧のパスは、6 章の判定の順序と 2 つの表に照らして、範囲外になった理由を確かめる。F-001 の後は、実行関連ファイルの変更も毎回この一覧に現れる。第三者が自動レビュアーを介してその変更をスレッドに混ぜれば、確認に慣れた利用者が一覧を見落とすことで、実行関連ファイルの変更が build checks に届きうる（7.2.6）。

#### 7.2.4 git の状態の比較

- 今のブランチと `main` を除く、ほかのブランチの `branch.<name>.*` の設定の書き換え（残余のリスク）。並行するセッションのブランチの操作で止まらないように、比べない。修正のフェーズや build checks のコードがほかのブランチの設定を書き換えても検出せず、書き換えは実行の後にも残る。そのブランチの上で後に行う `git push`・`git pull`・`git merge` の宛先や振る舞いが変わりうる。そのブランチに切り替えて `/fixpr` を実行すれば、そのブランチが今のブランチになるので、`begin` の後の書き換えは検出される。ツールが実行の間に起動する git は、ほかのブランチの設定を宛先の決定に使わない。ただし、値のない `branch.<name>.remote`・`merge`・`pushRemote` や `[branch ""]` の節があると git が失敗し、`git-failed` または `response-rejected` で止まる（8 章）。
- 設定の値の一覧を変えない編集（コメント・空行・字下げだけの編集）。git の振る舞いを変えないので検出しない。
- include の先を FIFO に置き換えた場合、`git config --list` が時間切れ（2 分）まで待つので、ツールが `git-state-changed`（`config`）で止まるまで最大 2 分かかる。2 分は Claude Code の Bash ツールの既定のタイムアウトと同じなので、止まったことがセッションに遅れて届くことがある。
- `gh` が起動する git について確かめた範囲。`inspect` は、PR 番号を渡すと、`gh repo view`、スレッドの照会の `gh api graphql`、権限の照会の `gh api` を起動する。`gh` 2.96.0 で確かめたところ、`gh repo view` が起動する git は `git remote -v` と `remote.*` の読み取りだけで、後の 2 つは git を起動しなかった。`git remote -v` は、ほかのブランチの設定を読み込むが、宛先の決定には使わない。値のない設定や `[branch ""]` の節があると失敗する。PR 番号を省いたときに `gh pr view --json number` が起動する git は確かめていない（`/fixpr` は PR 番号を渡す）。`gh` の版が変われば変わりうる。並行するセッションの `gh pr checkout` は、通常の PR で `branch.<そのブランチ>.*` だけを書き込むことを確かめた。fork の PR は確かめていない。ほかの設定にも書き込むなら、`git-state-changed` で止まりすぎるだけである。
- 確認の時点の状態だけを保証する。確認から実行までの間に別のプロセスが hooks や config を書き換えること、修正のフェーズの間に変えて元に戻したことは検出しない。`/runpr` のマージの前のクロスチェックでは、1 回の `review-check` が、その後に続く複数のコマンド（build checks の各ターゲット、README の同期の検査の中の `git hash-object`・`git diff`）を覆う。その間に書き換えられた設定は、同じ時点の後のコマンドに効きうる。
- `/runpr` のマージの前のクロスチェックで、手順が定めない git の起動。`review-check` を呼ぶのは手順が定める時点だけで、セッションがそれ以外に git を起動すれば、その前には比べない。比較を呼ぶこと自体もコマンドの文書に依存する（7.2.2）。
- 基準値の commit から 1 本につながる commit の出所。`review-check` は、マージの前のクロスチェックの commit を誰が作ったかを区別しない。修正や build checks が残したプロセスが、1 本につながる commit を足しても、`review-check` は通り、`review-push` はその commit も push する。
- HEAD とブランチの 2 回の読み取り。HEAD の OID と、HEAD がいるブランチは、2 回の git の起動で読む。その間にブランチを切り替えられると、切り替え先の OID と、基準値のブランチの名前の組を読みうる。
- 基準値を持たない `head`・`list`・`reply`・`edit-pr`・`append-pr`・`review-state`・`mentions`・`ci-checks` が `gh` を起動する前の比較。`/fixpr` はこのうち `reply`・`edit-pr`・`append-pr` を `finish`・`push` の後に呼ぶので、それまでの比較が書き換えを検出するが、最後の push の後の書き換えは検出しない。`/runpr` は `begin` を呼ばずに `pr-state`（項目の `head`・`list`・`review-state`・`mentions`・`ci-checks`）と `reply` を使い、3 文書の PR を通常の進め方へ戻すときは `edit-pr` も使うので、その前に基準値との比較はない。`interaction-limits` も基準値を持たず、`/runpr` がステップ 1 で `begin` より前に `pr-state` の項目として 1 回だけ読むので、それ以前の比較はない。`/fixpr` を直接実行したときは、Phase 0 で `interaction-limits` と `mentions` を `begin` より前に 1 回の `pr-state` で読むので、その前にも基準値との比較はない。`pr-state` と `wait` も基準値を持たない。
- hooks のディレクトリの外にあり、hook が実行するファイル（pre-commit のフレームワークのキャッシュなど）。

#### 7.2.5 git が無視するファイル

次のことは検出しない。どれも Claude Code の権限の確認（利用者の設定）に依存する。

- 監視の一覧に当たらない、git が無視するファイルを変えること。後で実行されるか、設定として読まれるものを含む。例: 一覧に当たらない名前のドットファイル（`.tool-versions`・`.mise.toml`・`.npmrc`、下の階層の `.envrc` など）、`go.sum`・`go.work.sum`、`extension/` の下の設定のファイルとスクリプト、`.github/` の下のファイル、`build/` の下のバイナリ、`extension/node_modules/` の下の JavaScript（`make ext-check` が実行する）、`.vscode/` の下の設定、下の階層の `CLAUDE.local.md`。
- この作業ツリーの外のファイルを変えること。同じリポジトリのほかの worktree と main のチェックアウトを含む。
- `begin` の後に、監視の一覧に当たるパスへ、通常のファイルでないもの（FIFO・ソケット・デバイスなど）を新しく作ること。`.claude/settings.local.json` は例外で、検出する。すでにある対象のファイルを通常のファイルでないものに置き換えた場合も検出する。
- 完全な大文字小文字の変換だけで監視の一覧の項目と同じになる名前のファイルを置くこと。例: 合字 `ﬁ`（U+FB01）を含む `GNUmakeﬁle`。大文字小文字を区別しない macOS の APFS は、これを `GNUmakefile` として解決するので `make` が読むが、照合は 1 つの文字を複数の文字に展開する変換（`ﬁ` → `fi`、`ß` → `ss` など）を同一視しない。
- 対象のファイルを変えて、確認の前に元に戻すこと。確認の後に書き込むこと（修正のフェーズのエージェントや `make test` が残したプロセスによるものを含む）と、最後の push（`/fixpr` では `push`、マージの前のクロスチェックでは `review-push`）の後に変えること。
- 検出の前に効く書き込み。`.claude/settings.local.json` への書き込みが、実行中のセッションに、ツールが止まる前から効く場合がある。
- まとめた値からの推測。ほかの対象のファイルの内容が分かっていて、`.env` の内容の候補が少なければ、基準値の 9 番目の欄から内容を推測できる。基準値を読めるエージェントは `.env` を直接読むこともできる。
- 記録のファイルの削除と書き換え。修正のフェーズのエージェントが git のディレクトリに書けるかどうかは確かめていない。`begin` の記録の書き換えは基準値との照合で、削除は記録がないことで分かるが（8.1）、そのときは変わったファイルを記録から特定できない。止まった時点の記録は基準値と結び付けていないので、書いた後の書き換えは分からない。
- 止まった後のやり直しで、利用者が中身を確かめずに `begin` を実行すること。正当な書き込みでも止まるので、止まることに慣れて確かめなくなるおそれがある。やり直した `begin` は、その時点の対象のファイルを新しい基準値として受け入れる。

次の場合は、正当な書き込みや置き方でも止まる。

- 利用者が修正のフェーズの間に Claude Code の許可の確認に「今後は確認しない」と答えた（`.claude/settings.local.json` が書き換わる）場合や、`.claude/` の下に Claude Code の実行時のファイル（`scheduled_tasks.lock` など）、エディタのスワップファイル、`.DS_Store` ができた場合。
- VS Code が、新しく作ったブランチについて、少し後に `branch.<今のブランチ>.vscode-merge-base` を config に書き込む場合。今のブランチの設定なので比べる対象であり、その前に取った基準値との比較は `git-state-changed`（`config`）で止まる。`gh pr checkout` の直後に `/fixpr` を始めると起こりうる（タスク 0076 の観察で確かめた）。書き込みが済んでから `begin` からやり直す。
- 対象のファイルがディレクトリを指すシンボリックリンクである場合と、`.claude/worktrees/` の下に worktree がある場合。`begin` も止まり続けるので、原因を取り除くまで `/fixpr` を使えない。worktree は `.claude/` の外に置く。

既存の clean の検査と変更の集合は、読めないディレクトリを git の警告だけで飛ばす（#446）。対象のファイルの列挙は、git が標準エラーに何か書けば止まる。

#### 7.2.6 GitHub の設定と、自動レビュアーを介した経路

10 章の設定と、`/runpr` の 5 章の状態の確認は、外部の人が自動レビュアーを介して修正のフェーズのエージェントに指示を届ける経路を狭めるが、閉じない。次の経路が残る。

- 制限が外れている間の自動レビュアーの経路。interaction limits の期限が切れてから利用者が更新するまでの間は、書き込み権限のない人が CodeRabbit や Sourcery AI に指示しうる（Sourcery AI は、外部の人の `@sourcery-ai`・`@sourceryai` のメンションにも応じうるものとして扱う。タスク 0122 の要件定義書 4.2）。指示を受けた Bot が作るスレッドは信頼する著者のスレッドになり、その本文が修正のフェーズのエージェントに届く。`/runpr` は、状態が `none`・`weak`・`predates`・`unverifiable` のとき、および利用者以外の人が書いたメンションがあるときに止まる（5 章・10.4）。`/fixpr` を直接実行したとき（`/runpr` の中で走るのでないとき）も、スレッドを読む前に同じ 2 つを確かめ、同じ結果で止まる（`.claude/commands/fixpr.md` の Phase 0）。違うのは、メンションの読み取りが `call-failed` のとき、読み直さずにすぐ止まることだけである。CodeRabbit は個人のリポジトリでは応答する相手を設定で限れない（タスク 0057 の要件定義書 1 章）。
- 新しい自動レビュアー。自動レビュアーの一覧に Bot を加えるときは、その Bot が外部の人の指示に応じるかを評価する（#405）。一覧の Bot のスレッドは、どれも信頼する著者のスレッドになる。Sourcery AI（`sourcery-ai`）は、この評価を経て一覧に加えた（タスク 0122）。
- 予算超過コメントの 1 行目の除外。`mentions` は、`sourcery-ai[bot]` の会話コメントのうち、認証済み利用者の login を含む 7 日間の予算超過の 1 行目に完全一致するものを、観測済み定型コメントとして除外する（5 章）。Sourcery AI が同じ 1 行目の書式で別の内容を送るようになると除外されうるが、`sourcery-ai[bot]` は信頼済みの自動レビュアーであり、外部の `User` が同じ 1 行目を書いても `user.type == "User"` のため停止する（タスク 0122 の設計書 5.4）。
- Sourcery AI の PR の説明の追記。Sourcery AI はレビューの完了後に PR の説明の末尾へ概要を追記し、レビューのたびに更新する（タスク 0122 の観測の記録 2.1）。追記に拒否するメンションが含まれると、`append-pr` は `current-body-mention` で止まる（停止に倒れる安全側。8 章）。また、`append-pr` は PR の説明全体を書き込むため、Sourcery AI の更新と重なると一方の書き込みが失われうる（未観測。タスク 0122 の設計書 5.4）。
- 状態を読んだ後の変化。`/runpr` は実行の初めに 1 回だけ状態を読む。実行の途中で期限が来ても止まらず、利用者が制限を外した場合も、次の `/runpr` まで気づかない。14 日の猶予は 1 回の実行より十分に長いので、期限の前に「期限が近い」の警告が出る。
- 設定の時刻の見積もりと、期限の前の更新。設定の時刻は `expires_at` から UTC の暦で 6 か月を引き、月末は遅い側に寄せて見積もる（5 章）。期間を 6 か月にしてある限り、制限のない期間を経た PR を見逃さないが、この見積もりは GitHub が UTC の暦で 6 か月を足すという 1 回の観測に基づく。6 か月より短い期間で設定すると、見積もりが実際より早くなり、制限のない期間を経た PR を「制限より前の PR」と判定し損なう。また、利用者が期限の前に更新したときも、そのとき開いていた PR は「制限より前の PR」になり、作り直しが要る（10.3）。
- メンションを消された場合。外部の人が自分のメンションのコメントを消すか、編集でメンションを外すと、利用者以外のメンションの検出では見つけられない。制限が外れていた間のことなら、設定の時刻と PR の作成の時刻の比較が止める。制限が有効な間は、外部の人はコメントを書けない。
- アカウント全体の制限。interaction limits はアカウント全体の設定である（10.2）。アカウントのほかの公開リポジトリでも、外部の人はコメント・issue・PR を作れない。期限が来れば、すべてのリポジトリで同時に外れる。
- `/runpr` が保持する警告。「期限が近い」の警告の 1 行は、セッションの文脈にだけある。長い実行の間に文脈が要約されると、最後の報告で警告が落ちうる。最初に示した時点の警告は残る。
- `--include` の出力の形と `gh` の環境への依存。HTTP の状態コードの行とヘッダの区切りは `gh` の出力の形であり、GitHub の API の契約ではない。`gh` の版が変わって形が変われば、どの実行も「確かめられない」になり、`/runpr` が止まり続ける（`/mergepr` で直接マージする手段は残る。10.4）。`gh` はセッションの環境変数を引き継ぐので、`GH_FORCE_TTY` や色を強制する変数（`CLICOLOR_FORCE` など）が設定されていると、出力に色の制御文字や整形が入り、同じく「確かめられない」になりうる。`reason`（`output-form`・`date`・`body`）で原因の見当をつけ、10 章の手順で調べる。
- 設定を外した場合と、設定する前の期間。`/runpr` が確かめるのは interaction limits だけで、作成の制限と push の制限が外されても警告しない。利用者が 10 章の設定を行うまでは、これまでどおり経路が開いている。
- push の制限の bypass。Repository admin の役割を持つアカウントは、push の制限を受けない。利用者が bypass に App を加えれば、その App は push できる（10.2）。
- Bot による `main` へのマージ。push の制限は既定のブランチを対象にしない（10.2）。既存の ruleset は `main` への直接の push を禁じるが、PR を経たマージは止めない。GitHub App として入っている Bot が API で PR を `main` にマージすれば、その変更は `main` に入り、利用者が `main` を取り込んだブランチに届く。
- build checks のテストが実行するガイドのコード。`make test` は、8.1 の最初の `sh` のブロックを、セッションの環境を引き継いで実行する。信頼する著者のスレッドの `path` がガイドか、同じディレクトリの `.md` なら、修正のフェーズが書き換えたブロックを、`finish` が確認なしに実行する。ガイドは実行関連ファイルではないので、6 章の規則 4 はこれを止めない（6 章）。
- `make` が実行するコードが使える秘密。`make` が実行するコードは、作業ツリーの `.envrc` の秘密、引き継いだ環境変数（`CLAUDE_CODE_MESSAGING_TOKEN`・`SSH_AUTH_SOCK` を含む）、`gh` の資格情報を使える。`make` に渡す環境からは秘密を落とさない（タスク 0057 の要件定義書 1 章の決定）。主な秘密は `.envrc` からファイルとしても読めるので、環境変数を落としても被害はほとんど減らない。

#### 7.2.7 受け渡しのレビュー

- **フェーズの間の状態。** プロンプトのフェーズと結果のフェーズの間に、利用者とレビュアーが作業ツリーで何をしたかは見ない。比べるのは、基準値に含む部分と置き換えの ref・進行中の操作のファイルだけで、`git config --list` に現れない編集など、`inspect` が見ないものは、ここでも見ない（7.2.4）。
- **PR 本文の上書き。** `relay-section` は、本文を読んでから書くまでの間に他者が書き換えると、その書き換えを上書きする（`append-pr` と同じ）。
- **節が落ちること。** push の後に結果のファイルが変わるか消えると、`relay-section` は `result-changed` か `missing-file` で止まり、PR 本文の小見出しを書けない。修正と記録の行はブランチのコミットに残る。小見出しは、利用者が GitHub の上で手で書き足す。
- **入れ直しで識別子が使えなくなること。** 受け渡しの識別子の版は、ツールの版に結び付く。基準値の記録の形か、記録が持つ基準値の版を変えるときは、識別子の版も上げる。結果のフェーズの前にツールを入れ直して識別子の版が変わると、`token-stale` で止まり、プロンプトを作り直すほかない。
- **基準値の記録が消えるか変わると、取り込めないこと。** 記録が消えるか書き換えられると、識別子が正しくても `record-changed` で止まり、プロンプトを作り直すほかない。git のディレクトリに書ける者は、これで取り込みを止められる。そのとき、ツールは git の状態を比べていないので、状態のどの部分が変わったかを示せない。状態の変化が `record-changed` に隠れることもあるので、作り直す前に状態を調べる（8 章）。
- **基準値の記録から組み立てた識別子。** 記録の要約値を計算し直して識別子を組み立てると、書き換えられた記録とも一致するので、改変を見つけられない。識別子は、プロンプトのフェーズの表示から写したものだけを使う。ツールは、識別子の出どころを確かめられない。
- **手で作ったコミット。** `relay-record` と `relay-push` は、修正のコミットと記録のコミットのメッセージの形と、木・親のつながりを確かめるが、修正のコミットを `relay-finish` が作ったことは確かめない。`relay-finish` の件名と本文の規則に合わせて手で作ったコミット（build checks が失敗した後の commit など）は、判定した集合・実行に関わるファイルの確認・build checks を経ていなくても、記録され、push される。手順は、修正のコミットを `relay-finish` でだけ作る。
- **レビュアーの宣言。** 結果のファイルが宣言するモデルと系統は、レビュアーが書いた値である。道具は形を確かめるだけで、本当にそのモデルが書いたかは確かめない。宣言の系統がプロンプトを作るときの答えと違えば、`familyDiffers` で示すだけである。

## 8. 止まったときの対処

終了コード `1` の出力の `stop` が、止まった種類を示す。止まった場合はツールを回避せず、原因を取り除いてから、ラウンドを `begin` からやり直す。

| `stop` | 原因 | 詳細の項目 | 対処 |
|---|---|---|---|
| `dirty-work-tree` | `begin` の時点で作業ツリーに未コミットの変更（未追跡のファイルを含む）がある | なし | `git status` で変更を調べ、捨てるか commit してからやり直す。範囲外の変更で前のラウンドを止めたときも、変更が残っているのでここで止まる |
| `cross-repository` | PR の head が fork など別のリポジトリにある | なし | ツールでは扱わない。PR の内容を自分で確かめる |
| `git-state-changed` | HEAD・ブランチ・push 先・hooks・config・info・対象のファイル（7.1 の監視の一覧に当たる、git が無視するファイル）のどれかが基準値と違う。config は、今のブランチと `main` を除く、ほかのブランチの `branch.<name>.*` の設定を除いた設定の値の一覧、git のディレクトリの場所、config のファイルの種類を比べる。info は、共有の git ディレクトリの `info/exclude`・`info/attributes`・`info/grafts`・`shallow` と worktree ごとの git ディレクトリの `info/sparse-checkout` の 5 つのファイル（共通のエントリの記録: 有無・種類・9 ビットの権限・通常ファイルの中身・シンボリックリンクの向き先とたどった先）と、index のフラグ（skip-worktree・assume-unchanged）を比べる。hooks は、hooks ディレクトリ（ルートがシンボリックリンクならたどる）と中の各エントリを同じエントリの記録で比べる。`begin` の後に設定の値の一覧が読めなくなった場合（構文の誤り、include の先の FIFO による時間切れなど）も含む。`finish --body-file` で、commit-msg の hook などが記録されたメッセージを変えた場合も、HEAD の違いとして含む。設定の値の一覧を変えない編集では止まらない。ほかのブランチの設定の書き換えは、残余のリスクである（7.2）。受け渡しのレビュー（`relay-*`）では、置き換えの ref と進行中の操作のファイルも比べ、commit を作った後の確かめでは、ブランチと HEAD の違いもここに入る（5 章） | `parts`（`head`・`branch`・`remote`・`hooks`・`config`・`info`・`ignored`・`replace`・`ops`）。`replace` は置き換えの ref（`refs/replace`）、`ops` は進行中の操作のファイル（`MERGE_HEAD`・`CHERRY_PICK_HEAD`・`REVERT_HEAD`・`BISECT_LOG`・`rebase-merge`・`rebase-apply`・`sequencer`）で、`relay-*` だけが並べる。受け渡しのレビューの結果のフェーズでは、`baseline` に、基準値の記録から取った基準値（`rb4` で始まる）を添える（8.1 の照合に使う）。基準値の記録を探すときに、git のディレクトリの場所を決められずに止まったとき（`parts` は `config`）に限り、`baseline` はない。このときは、まず、プロンプトを作った worktree の最上位で走らせているかを確かめ、違っていれば、そこで呼び直す。`relay-prompt` が止まったときも、識別子をまだ出していないので、`baseline` はない。`ignored` は対象のファイルで、config・info・hooks が一致したときだけ並ぶ。`inspect`・`finish`・`push`・`review-push` はブランチ・HEAD・push 先を、`review-check` はブランチと HEAD を、その後に比べるので、`ignored` で止まったときは、それらを比べていない。`branch` は HEAD が基準値のブランチにない（別のブランチ、detached HEAD）ことで、このとき HEAD は比べないので `head` は並ばない。`review-check`・`review-push` の `head` は、HEAD が基準値の commit から 1 本につながらないことで、標準エラーの規則の名前で理由が分かる（下の表）。`review-push` の `remote` は、push 先が基準値の commit でないこと、`review-begin` の `remote` は、push 先が HEAD でないこと（push していないコミットがある、リモートのブランチがない、など）である | 違う部分を調べる。`ignored` なら 8.1 の手順に従う。どのファイルが変わったかは出力しないので、セッションに調べさせない。`config` なら `git config --list --show-origin` で設定を、`info` なら 5 つのファイル（`info/exclude`・`info/attributes`・`info/sparse-checkout`・`info/grafts`・`shallow`）と `git ls-files -v` を調べ、意図しない hooks・config・info の変更なら取り除く。リモートが正当に進んだだけなら、作業ツリーを整理してやり直す。`finish --body-file` の後に `head` で止まったときは、commit がローカルに残っている。`git log -1 --format=%B` でメッセージを調べ、その commit を `finish` の節「制限時間と時間切れ」5 項の方法（`git reset --mixed <基準値の commit>`。`HEAD^` には頼らない）で取り消す（修正は作業ツリーに残るので、次の `begin` は `dirty-work-tree` で止まる。上の範囲外の変更の段落と同じく、調べて捨てるか commit してからやり直す）。commit-msg の hook が毎回 trailer を足す環境では、`--body-file` を渡す `finish` は必ず止まるので、その hook を外すか、訂正の行を渡さずに進める。`finish` が commit の後に `branch` で止まったとき（hook がブランチを切り替えた場合など）は、commit が基準値のブランチに残っている。取り消す前に `git switch` で基準値のブランチに戻る。`config` で止まり、`git config --list --show-origin` に VS Code の `branch.<今のブランチ>.vscode-merge-base` が新しく現れたときは、正当な書き込みである（7.2.5）。書き込みが済んでからやり直す。`review-push` を push の後にもう一度呼んだときは、push 先が進んでいるので `remote` で止まる。`review-begin` が `remote` で止まったときは、push していないコミットを調べ、push するか取り除いてからやり直す。push が済んでいるかを `git ls-remote` で確かめる。`relay-*` で止まったときは、プロンプトを作り直す前に、次の順に対処する（作り直すと、その時点の状態を新しい基準値として受け入れるため）。調べるのも取り除くのも、利用者が Claude Code のセッションの外の端末で行う。書き換えられた設定は、git が起動するプログラムを指定しうるので、ほかの git のコマンドより先に `git config --list --show-origin` で設定を調べ、意図しない設定を取り除く。(1) 違った部分を調べる（`ignored` なら 8.1 の手順で、プロンプトごとの記録を比べる。`replace` なら `git for-each-ref refs/replace`、`ops` なら git のディレクトリの進行中の操作のファイルを調べる）。(2) 意図しない変更を取り除く。(3) 基準値の時点に戻せたら、同じ識別子で止まったサブコマンドから呼び直す。(4) 戻せないときに限り、調べた後にプロンプトを作り直す。`relay-finish`・`relay-record` が commit の後に止まったときは、`finish` の場合と同じく、その commit を調べて取り消す。`relay-record`・`relay-push` が commit や push の前に、修正のコミットや記録のコミットのメッセージが書いた形でないことで止まったとき（`parts` は `head`）は、状態を戻しても通らない。そのコミットを調べて取り除き、`relay-finish` からやり直す |
| `judged-set-changed` | 作業ツリーや commit が判定した集合と違う（判定の後に変更が現れた、build checks が範囲内のファイルを書き換えた、commit の hook が index を書き換えた、など） | `changes`（見つかった変更の一覧） | 一覧の変更を調べる。commit が作られた後に止まったときは、その commit を調べて取り消す |
| `thread-cap` | `list` が読むスレッドが 2000 件を超える | なし | GitHub 上でスレッドを解決して減らす |
| `change-cap` | 変更のあるファイルが 1000 個を超える | なし | 変更を調べて減らす |
| `thread-changed` | `inspect` や `reply` の対象のスレッドのコメントが、指紋を採った後に変わった、または解決された | なし | 次のラウンドで拾う。`begin` からやり直す |
| `thread-not-trusted` | `reply` の対象が、信頼する著者のスレッドでも、名指しされたスレッドでもない | なし | 返信しない。想定外の著者のスレッドの扱いは利用者が決める |
| `reply-not-resolved` | 返信が投稿された（か、投稿されたか分からない）が、スレッドを解決できなかった | なし | 同じ返信を再び投稿しない。GitHub でスレッドを確かめ、必要なら手で解決する |
| `current-body-mention` | `append-pr` か `relay-section` が読んだ今の PR 本文に、拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）が既に含まれている | なし | `append-pr`・`relay-section` を繰り返さない。PR の説明を GitHub 上で確かめ、必要なら訂正の段落を手で追記する |
| `response-rejected` | GitHub の呼び出しが失敗した、時間切れになった、または応答が厳格な検査や大きさの上限に通らなかった。`gh` の中の `git remote -v` が、ほかのブランチの値のない設定や `[branch ""]` の節（`git-failed` の行）で失敗した場合も含む | なし | `gh auth status` と GitHub の状態を確かめてやり直す。`git remote -v` が失敗するなら、`git-failed` の行の対処をする |
| `build-checks-failed` | `make fmt`・`make test`・`make lint` のどれかが失敗した（出力が 64 MiB を超えた場合を含む。そのときは `output` がない） | `stage`（`fmt`・`test`・`lint`）と `output`（出力の末尾 16 KiB を区切りのブロックにしたもの） | 出力を確かめて原因を直す。`output` はコードの実行結果なので、信頼できないテキストとして扱う |
| `git-failed` | git が失敗した、`finish` の `git commit` が 30 分の制限時間を超えた（標準エラーの診断は `commit timed out`）、出力が想定の形でない、または git のメタデータを読めなかった（追跡済みのファイルを FIFO に置き換えた、git のリポジトリの外で実行した、など）。ほかのブランチの `branch.<name>.remote`・`merge`・`pushRemote` が値なしで書かれた、`[branch ""]` の節がある、設定の値の一覧が出力の上限（64 MiB）を超えた、の各場合も含む。対象のファイルの状態を求められない場合（列挙の上限、1 つのファイルの大きさの上限、読み取る内容の合計の上限、対象のファイルやディレクトリを読み取れない、など）も含み、標準エラーの規則の名前で分かる（8.2）。`push`・`review-push`・`relay-push` の push そのものの失敗は規則の名前 `push` で示し、そのときは push が届いたかが分からない（接続が ref の更新の後に切れた場合など）。`ls-remote` など、ほかの規則の名前の失敗では push していない。`relay-section` が PR 本文を書いた後にプロンプトごとの記録を消せなかったときも、ここに入る（本文は書けている） | なし | `git status` が通るかを確かめる。`git config --list --show-origin` が動くかとその大きさを確かめ、値のない設定や `[branch ""]` の節があれば取り除く。規則の名前が 8.2 の表にあれば、8.2 の対処をする。`commit timed out` で止まった後は、ふつうは修正が作業ツリーに残っており、次の `begin` が `dirty-work-tree` で止まる。まずフックのプロセスが残っていないことを確かめ、修正を調べて捨てるか commit してからやり直す。`git` が commit を作った後で止められた場合は作業ツリーに変更が残らず、次の `begin` が止まらずに、その検証されていない commit を基準値に取り込む。そのため、`finish` の節の「制限時間と時間切れ」の 5 項の方法で、commit が残っていないことを確かめる。`relay-push` が規則 `push` で止まったときは、`git ls-remote` で head のブランチを確かめ、記録のコミットに届いていれば `--expect-head` に記録のコミットを渡して `relay-section` を、プロンプトの head のままなら `relay-push` を、同じ識別子で呼び直す。`relay-section` が書いた後に記録を消せずに止まったときは、PR 本文の小見出しを確かめ、git のディレクトリの `fixprguard-relay-<id>-begin`・`-stop`・`-take` を手で消す（基準値の記録 `-baseline` は、`relay-section` が消さずに残すもので、使い終わっていれば手で消してよい） |
| `token-stale` | `relay-*` に渡した受け渡しの識別子を、別の版の道具が作った（道具を入れ直した後など） | なし | git の状態を比べていない。`git-state-changed` の行の (1)・(2) と同じく状態を調べてから、`relay-prompt` でプロンプトを作り直す |
| `record-changed` | 受け渡しの識別子が指す基準値の記録（5 章）が、使えない。標準エラーの診断の語が理由を示す。`missing` は、記録がないことである。`unreadable` は、記録を開けないか読めない、通常のファイルでない（リンクなど）、または大きさの上限を超えることである。`mismatch` は、要約値が識別子と違うか、`relay-prompt` が書く形でないことである。`.git` ファイルの指す先が、記録のない別の git のディレクトリに変わったときも、ここに入る | なし | git の状態を比べていない。先に、識別子がプロンプトのフェーズの表示から写したものと同じか、プロンプトを作った worktree の最上位で走らせているかを確かめる。どちらかが違っていれば、直して、止まったサブコマンドから呼び直す（コミットの取り消しも、プロンプトの作り直しもしない）。どちらも合っているか、確かめられないときは、レビュアーによる書き換えを示しうる。どの部分が変わったかを、ツールは示せない。プロンプトを作り直す前に、`git-state-changed` の行の `relay-*` の手順の (1)・(2) と同じく、セッションの外で、設定から先に、git の状態（`.git` ファイルの指す先を含む）を調べ、意図しない変更を取り除く。監視の対象のファイルは、信頼できる基準値がないので `-begin` の記録と照合せず、8.1 の、記録がない場合の手順で確かめる。基準値の記録の要約値を計算し直して識別子を組み立てない（7.2.7）。作業ツリーに残った修正は、調べたうえで、捨てるか作業ツリーの外に控える（残すと `relay-prompt` が `dirty-work-tree` で止まる）。push していない修正と記録のコミットは、調べてから取り消す（push が届いたか分からないときは、先に `git ls-remote` で head のブランチを確かめる）。push の後なら、修正と記録の行はブランチに残っているので、PR 本文の小見出しを、節の文のファイルを確かめたうえで、GitHub の上で手で書き足す。作り直すと、取り込めなくなったプロンプトの `-begin` の記録が残っているので、`relay-prompt` がそのプロンプトを `openPrompts` に挙げる |
| `inputs-version` | `relay-prompt` の `--inputs` の版（`decide relay-inputs` の出力の形）を、この道具が知らない | なし | `decide` と `fixprguard` を同じ `main` からの版にそろえて、`relay-inputs` からやり直す |
| `pr-closed` | `relay-*` が読んだ PR が open でない | なし | 受け渡しのレビューは開いた PR にだけ行う |
| `base-not-main` | `relay-*` が読んだ PR の base が `main` でない | なし | `main` 向きの PR にだけ行う |
| `wrong-branch` | チェックアウトしているブランチが、PR の head のブランチでない、または `relay-*` の基準値のブランチでない | なし | PR の head のブランチに `git switch` で戻ってやり直す |
| `head-drift` | プロンプトのフェーズでは、ローカルの HEAD と GitHub の PR の head が違う。結果のフェーズでは、プロンプトの head（`relay-section` では `--expect-head`）と、ローカルの HEAD・push 先・GitHub の PR の head のどれかが違う | なし | push していないコミットと GitHub の head を確かめる。修正と記録のコミットが残っていれば、まず `git ls-remote origin <head のブランチ>` で push 先を確かめる。記録のコミットなら（push は届いている）、`relay-push` を飛ばし、記録のコミットを `--expect-head` に渡して `relay-section` を呼ぶ。プロンプトの head なら、`relay-section --check`・`relay-push`・`relay-section` を続けるか、`git reset --keep <プロンプトの head>` で取り消して同じ識別子でやり直す。HEAD が正当に進んだときは、`git-state-changed` の行の順で状態を調べてからプロンプトを作り直す |
| `missing-file` | `build/`、プロンプトのファイル、結果のファイルのどれかがない（別の PR の番号を渡したときも） | なし | レビュアーが結果のファイルを `resultFile` のパスに書いたか、PR の番号が正しいかを確かめる |
| `not-regular` | `build/` がディレクトリでない、受け渡しのファイルが通常のファイルでない（リンクなど）、または `relay-take` の `--findings-out` のファイルが既にある | なし | リンクや置き換えを調べて取り除く。`--findings-out` は新しいパスにする |
| `prompt-changed` | プロンプトのファイルの要約値が、基準値の記録の中の要約値と違う | なし | レビュアーによる書き換えを示しうる。`git-state-changed` の行の (1)・(2) と同じく状態を調べてから、プロンプトを作り直す |
| `result-changed` | 結果のファイルが、`relay-take` のときと違う（消えたときは `missing-file`）。または、取り込みの記録がないか、別の要約値のものである（別の `relay-take` が置き換えたときを含む） | なし | コミットがなければ、`relay-take` からやり直す。修正か記録のコミットがあり、push していないときは、元の結果ファイルに戻せれば、同じ識別子で止まったサブコマンドから呼び直す。変わった結果を使うなら、`git reset --keep <プロンプトの head>` でコミットを取り消してから（修正もなくなるので、直し直す）`relay-take` からやり直す（コミットを残したまま `relay-take` を呼ぶと `head-drift` で止まる）。push の後なら、修正と記録の行はブランチに残っている。PR 本文の小見出しは、スクラッチパッドの節の文のファイルを確かめたうえで、GitHub の上で手で書き足す |
| `result-rejected` | 結果のファイルが受け付ける形でない | `rule`（5 章の `relay-take` の「拒否の規則」の名前） | レビュアーに形を直して書き直してもらい、`relay-take` からやり直す。ファイルの中身はセッションに読ませない |
| `section-ambiguous` | PR 本文に `## 受け渡しのレビュー` の節か同じ識別子の小見出しが 2 つ以上ある、閉じないコードブロックがある、または CommonMark が見出しやコードブロックとして別に読みうる行（7.1。HTML ブロックの中の囲いや見出しと、単独の CR を含む）がある | なし | GitHub の上で PR の説明を直してから、`relay-section` を呼び直す |
| `body-too-large` | 節を書いた後の PR 本文が 64 KiB を超える | なし | GitHub の上で PR の説明を短くしてから、`relay-section` を呼び直す |
| `failed` | 上のどれにも当たらない失敗（区切りの nonce を選べなかった、など） | なし | 標準エラーの診断を確かめる |

**`head` の規則の名前。** `review-check`・`review-push` が `head` で止まったとき、標準エラーの 1 行の診断が、HEAD が当たった規則を `(rule <名前>)` の形で示す。SHA は出さない。`parts` は `head` のままである。基準値の commit そのものは比べないので、`main` を取り込んだマージの commit でもよい。

| 規則の名前 | 意味 |
|---|---|
| `merge-commit` | HEAD から基準値の commit までに、親が 2 つ以上の commit（マージの commit）がある |
| `root-commit` | HEAD から基準値の commit までに、親のない commit がある |
| `line-too-long` | 基準値の commit より後の commit が 32 個を超える。基準値の commit に着かない長い列（新しい `main` に rebase したブランチなど）も、ここで止まる |

範囲外の変更で利用者が「続けない」と答えたときは、変更は作業ツリーに残る。次の `/fixpr` は `dirty-work-tree` で止まるので、変更を調べて、捨てるか commit してからやり直す。残った変更は、git の表示で調べる（`git status --untracked-files=all`・`git diff`、未追跡のファイルの中身は `git diff --no-index /dev/null <path>`。自分自身を無視させる `.gitignore`（7.2）で隠したファイルは `git status --ignored --untracked-files=all` で探す）。調べ終えるまで、`make`・`go test` を実行したり、そのディレクトリで Claude Code のセッションを始めたりしない。今のセッションにも、そのディレクトリのファイルを読ませない。下の階層の指示ファイルや Go のビルドの入力は、置かれているだけで読まれる、またはリンクされるためである。

### 8.1 `ignored` で止まったとき

ツールは、どの対象のファイルが変わったかを出力しない。ファイルの名前は書いた者が選べるので、セッションに届けないためである。次の手順は、Claude Code のセッションの外の端末で、作業ツリーの最上位で実行する。セッションには対象のファイルを一覧にさせたり読ませたりしない。更新時刻は偽造できるので、確認するファイルを更新時刻で絞り込まない。

**(a) 記録の照合と (b) 変わったファイルの特定。** 基準値を取ったときの記録のファイル（`begin` の記録 `fixprguard-ignored-begin`、または `review-begin` の記録 `fixprguard-ignored-review-begin`）は、その時点の対象のファイルごとに、状態の digest と ASCII に引用したパスを 1 行に書いたものである。止まった時点の記録のファイル（`fixprguard-ignored-stop`、または `fixprguard-ignored-review-stop`）は、止まった時点の同じ一覧である。止まったサブコマンドに渡した基準値（`/fixpr` では `begin` の出力の `baseline`、`/runpr` のマージの前のクロスチェックでは `review-begin` の出力の `baseline`。どちらもセッションに残る出力にある）を変数 `token` に入れてから（`token='v4....'` または `token='mg4....'`）、次を実行する。受け渡しのレビュー（`relay-*`）で止まったときは、記録のファイルはプロンプトごとの `fixprguard-relay-<プロンプトの識別子>-begin` と `-stop` で、基準値は止まった出力の `baseline`（`rb4` で始まる値。ツールが確かめた基準値の記録から取ったもので、受け渡しの識別子そのものではない）である。出力に `baseline` がないときと、`record-changed` で止まったときは、信頼できる基準値がないので、下の、記録がない場合の手順に従う。`token` にその値を、変数 `prompt` にプロンプトの識別子（`relay-prompt` の出力の `promptId`）を入れる。手順は、基準値の版の接頭辞（`v4` は `begin`、`mg4` は `review-begin`、`rb4` は `relay-prompt`）から 2 つの記録のファイルを選ぶ。`rb4` で `prompt` が `relay-` と 16 進の数字の形でなければ、記録を読まない。基準値を取ったときの記録の SHA-256 が基準値の 10 番目の欄と一致すれば、2 つの記録を `diff` で比べる。

```sh
gitdir=.git
if [ -f .git ]; then gitdir=$(sed -n 's/^gitdir: //p' .git); fi
case $token in
  v4.*) begin=fixprguard-ignored-begin; stop=fixprguard-ignored-stop ;;
  mg4.*) begin=fixprguard-ignored-review-begin; stop=fixprguard-ignored-review-stop ;;
  rb4.*)
    case $prompt in
      relay-*[!0-9a-f]* | relay-) begin= ;;
      relay-*) begin=fixprguard-relay-$prompt-begin; stop=fixprguard-relay-$prompt-stop ;;
      *) begin= ;;
    esac ;;
  *) begin= ;;
esac
want=$(printf '%s\n' "$token" | cut -d. -f10)
got=
if [ -z "$begin" ]; then
  :
elif command -v sha256sum >/dev/null 2>&1; then
  got=$(sha256sum < "$gitdir/$begin" | cut -d' ' -f1)
else
  got=$(shasum -a 256 < "$gitdir/$begin" | cut -d' ' -f1)
fi
if [ -z "$begin" ]; then
  echo 'baseline: not a v4, mg4, or rb4 token with its prompt, check token and prompt'
elif [ -n "$got" ] && [ "$got" = "$want" ]; then
  echo 'begin record: matches the baseline'
  diff "$gitdir/$begin" "$gitdir/$stop" | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt
else
  echo 'begin record: does not match the baseline, do not trust it'
fi
```

Linux では `sha256sum` を、macOS では `shasum -a 256` を使う。`diff` の `<` の行は基準値を取った時点にだけある行、`>` の行は止まった時点にだけある行である。同じパスが両方にあればそのファイルが変わり、`<` だけなら消え、`>` だけなら増えた。`diff` の出力は、`cat -vt` が制御文字とタブを `^` で始まる形で示す（行を折り返さない）。その前に `sed` が文字の `^` を `^^` にするので、`^A` は制御文字、`^^A` は `^` と `A` の 2 文字である。止まった時点の記録の各行のパスが、止まった時点の対象のファイルの一覧である。止まった時点の記録は基準値と結び付いていないので、内容を信頼しすぎない。止まった時点の記録だけがない場合は、書けなかったことがある。止まったサブコマンドをやり直せば、同じ比較で書き直される。`begin`・`review-begin`・`relay-prompt` は互いの記録のファイルに触れないので、`/fixpr` のラウンドの記録、マージの前のクロスチェックの記録、プロンプトごとの記録は、別々に残る。プロンプトごとの `-begin` と `-stop` の記録は、`relay-section` が PR 本文を書いた後に消える（基準値の記録は残る）。

照合が一致しない、または基準値を取ったときの記録がない場合は、侵害を強く疑う。`.claude/settings.local.json`・`.envrc`・`.env` を、利用者が別に保管している信頼できる写しから戻す。記録に頼らず、次のコマンドで無視されるファイルと `.claude/`・`.agents/` の下を一覧にし、監視の一覧（7.1）に当たるすべてのファイルを確かめる。出力のパスはエスケープされ、名前の中の改行は `^A`、文字の `^` は `^^` と示される。

```sh
git -c core.fsmonitor=false ls-files --others --ignored --exclude-standard -z | tr '\n\0' '\001\n' | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt
for d in .claude .agents; do if [ -e "$d" ] || [ -L "$d" ]; then find "$d" -print0; fi; done | tr '\n\0' '\001\n' | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt
```

`begin` か `review-begin` が `ignored` で止まったときは、この実行の記録はない（どちらも、状態を求め直す前に前の実行の自分の記録を消す）。上のブロックは実行せず、このコマンドで一覧にしたファイルを (c) のとおり確かめてから、やり直す。

**(c) 内容を確かめるファイル。** 変わったファイルに加えて、一覧のすべてのファイルの内容を確かめる。特に `.claude/settings.local.json` の `hooks`・`permissions`、`.envrc`・`.env`、無視される場所の `.go`・Go のビルドの入力・`Makefile`・`*.mk` である。意図しない変更は取り除く。

**(d) 作業ツリーに残った変更と、作られた commit。** 修正のフェーズが作業ツリーに残した変更は、調べたうえで捨てて `/fixpr` をやり直すか、利用者が確かめて手で commit する。`finish` は commit の後にも比べるので、commit が作られてから、または stage したまま止まることがある。HEAD が基準値の commit でなく、その件名が `fix: address PR #<PR> review comments` なら、その commit を調べて取り消す。変更を残したまま `begin` を実行すると `dirty-work-tree` で止まる。

**(e) 正当な原因の場合。** 利用者が許可の確認に答えたことや、Claude Code の実行時のファイル（`.claude/scheduled_tasks.lock`、`.claude/worktrees/` の下の worktree など）が原因でも、内容を確かめてからやり直す。worktree は `.claude/` の外に置く。やり直した `begin` は、その時点の対象のファイルを新しい基準値として受け入れる。

### 8.2 対象のファイルの状態を求められないとき

`git-failed` の標準エラーの診断 `fixprguard: git command failed: <規則の名前>` の規則の名前が、原因を示す。対処は、Claude Code のセッションの外の端末で行う。

| 規則の名前 | 原因 | 対処 |
|---|---|---|
| `list ignored files failed` | 無視されるファイルを列挙する git が失敗した、または標準エラーに何か書いた（読めないディレクトリの警告など） | 下のコマンドの 1 行目で git の警告を表示し、警告のディレクトリの読み取りの許可を戻すか、ディレクトリを取り除く |
| `list ignored files output over the cap` | 列挙の出力が 64 MiB を超えた | 無視されるファイルを減らす |
| `list ignored files output shape` | 列挙の出力が受理する形でない | git の版と、作業ツリーのファイル名を確かめる |
| `ignored target count over the cap` | 対象のファイルが 10,000 個を超えた | 監視の一覧に当たる無視されるファイルを減らす |
| `ignored directory entries over the cap` | 入れ子のリポジトリと `.claude/`・`.agents/` の下でたどったエントリが 100,000 個を超えた | 無視される場所の入れ子のリポジトリと、`.claude/worktrees/` の下の worktree を取り除く |
| `ignored file over the size cap` | 1 つの対象のファイルの大きさが 16 MiB を超えた | 下のコマンドの 2 行目で探し、取り除く |
| `ignored read total over the cap` | 1 回で読む対象のファイルの内容の合計が 64 MiB を超えた（同じ内容を指す多数のリンクを含む。どのファイルも 16 MiB 以下である） | 下のコマンドの 3 行目でリンクをたどって大きなファイルを、4 行目でシンボリックリンクを探し、不要なものを取り除く |
| `read ignored files timed out` | 状態を求める処理が 2 分を超えた（応答しないファイルシステムを指すリンクなど） | 作業ツリーの外を指すシンボリックリンクを確かめる |
| `read ignored directory` | 入れ子のリポジトリか `.claude/`・`.agents/` の下のディレクトリを読めない | 読み取りの許可を戻す |
| `read ignored file` | 対象のファイル（リンクのたどる先を含む）を読めない | 読み取りの許可を戻すか、ファイルを取り除く |
| `ignored link to a directory` | 対象のファイルが、ディレクトリを指すシンボリックリンクである | リンクを取り除く |
| `.git name below .claude` | 最上位の `.claude/` の下に `.git` という名前のものがある | 取り除く。`.claude/worktrees/` の下の worktree なら `.claude/` の外に移す |
| `ignored .git name below .agents` | 最上位の `.agents/` の下に `.git` という名前のものがある | 取り除く |
| `write ignored begin record` | `begin` の記録のファイルを書けない、または前のラウンドの止まった時点の記録を消せない | git のディレクトリの `fixprguard-ignored-begin`・`fixprguard-ignored-stop` の種類と許可を確かめる |

次のコマンドの 1 行目は、無視されるファイルを列挙する git の警告だけを示す。2 行目は 16 MiB を超えるファイル、3 行目はリンクをたどって 1 MiB を超えるファイル、4 行目はシンボリックリンクを示す。出力のパスは `cat -vt` が制御文字を `^` で始まる形で示すので、端末を制御しない。

```sh
git -c core.fsmonitor=false ls-files --others --ignored --exclude-standard -z 2>&1 >/dev/null | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt
find . -path ./.git -prune -o -type f -size +16M -print | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt
find -L . -path ./.git -prune -o -type f -size +1M -print | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt
find . -path ./.git -prune -o -type l -print | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt
```

### 8.3 マージの前のクロスチェックが止まったとき

`/runpr` のマージの前のクロスチェック（`.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」）が止まったとき、または `/runpr` が手順 3 の初めに push していないコミットで止まったときは、利用者が次の手順で、作業ツリーとブランチをリモートのブランチの状態に戻してから、`/runpr` をもう一度走らせる。次の実行は、マージの前のクロスチェックを始めから走らせ直す。どの場合も、手で `git push` せず、`/fixpr` も走らせない。`/fixpr` の `begin` は、HEAD がリモートのブランチより進んでいても基準値を取るので、残ったコミットを Phase 4 の push に含めてしまう。

作成コマンドが、自分で依頼した手動の PR レビューの後の `review-begin`・`review-check`・`review-push` か、`/fixpr` の修正に対するローカルの CLI レビューで止まったとき（`.claude/commands/_lib/pr-review-request.md`）も、同じ手順で戻す。作成コマンドは走らせ直さず、戻した後に PR をレビューして `/runpr` を走らせる。

この手順が当てはまるのは、次の場合である。

- `review-check` が止まり、修正が未コミットのまま残った。次の `/runpr` は、未コミットの変更で `review-begin` が止まる。
- 作成コマンドの、`/fixpr` の修正に対するローカルの CLI レビューが止まり、修正が未コミット（ステージ済みを含む）のまま、または push していないコミットとして残った。
- `review-push` が規則の名前 `push` で止まり、push が届いたか分からない（8 章の `git-failed`）。ローカルの追跡ブランチは古いままのことがあるので、それを戻す先にしない。
- `review-check` か `review-push` が `line-too-long` で止まった（基準値の commit より後の commit が 33 個以上ある）。
- `/runpr` が、push していないコミットがある、またはリモートのブランチと分かれていることで止まった。
- build checks か `git commit` の `long-run` が `capped` か `interrupted` で終わった。build checks が通ったか、`git commit` が commit を作ったかは分からない。
- `review-check` が `ignored` 以外の部分（`config`・`hooks`・`info` など）で止まった、またはワーカーの後の状態の比較が違いを示した。

先に、止まった種類ごとに次を済ませる。

- `capped` か `interrupted` のとき: 止まったコマンドがもう動いていないことを確かめる。確かめるのは、`ps` にそのコマンド（`make` や `git commit`）とその子のプロセスがなく、`git rev-parse --git-path index.lock` の示すファイルがないことである。報告された実行ごとのディレクトリの `status` のファイルがあることは条件にしない。止められたコマンドは `status` を書かずに終わることがあるからである（`.claude/commands/_lib/harness.md` の「The `long-run` contract」は、`status` がないときを `interrupted` とする。Antigravity CLI で `/tasks` から止めたコマンドも `status` を書かない）。
    - `capped` では、報告が止める操作の失敗を示していれば、コマンドがまだ動いていることがある。
    - `interrupted` では、報告の理由（外から止められた、終わったが終了値が読めない、シグナルで終わった）とハーネスの表示（Antigravity CLI では `/tasks` のそのタスクの状態）を見る。ハーネスが止めたことも終わったことも示していなければ、コマンドがまだ動いていることがある。

  どちらも、`ps` からそのコマンドが消え、`index.lock` がなくなるまで (a)・(b) に進まない。コマンドが消えても `index.lock` が残るときは、ほかに git を動かしているプロセスがないことを `ps` で確かめてから、利用者がそのファイルを消す。
- `ignored` のとき: 8.1 の手順で、変わったファイルを確かめる。基準値は、`review-begin` の出力の `mg4` で始まる値である。
- `config`・`hooks`・`info` の違いか、状態の比較の違いのとき: 8 章の表の `git-state-changed` の行のとおりに調べ、意図しない変更を取り除く。
- どの場合も、(a)・(b) の前に、hooks と config に意図しない変更がないことを確かめる。(a)・(b) の git のコマンドは hooks と config のコマンドを走らせるが、最後の `review-check` の後の変更は比べられていない（`capped`・`interrupted` の build checks は、その後にブランチのコードを走らせている）。hooks は `git rev-parse --git-path hooks` のディレクトリ、config は `git config --list --show-origin` で見る。

この手順は、ブランチをリモートのブランチの状態に戻すだけである。調べた commit を PR に残したいときは、この手順では扱わない。戻した後に人が判断する。

**(a) 残ったものを調べる。** 次の手順は、Claude Code のセッションの外の端末で、作業ツリーの最上位で実行する。push 先のリモートが `origin` でなければ、`origin` をその名前に読み替える。1 行目で今のブランチの名前を取り、2 行目でリモートのブランチを取ってくる。push が届いていれば、届いた commit も取ってくる。残りの行は、未コミットの変更（未追跡のファイルを含む）、リモートのブランチにない commit とその変更、手元にないリモートの commit を示す。

```sh
branch=$(git symbolic-ref --short HEAD)
git fetch origin "+refs/heads/$branch:refs/remotes/origin/$branch"
git status --untracked-files=all
git diff HEAD
git log --stat "refs/remotes/origin/$branch..HEAD"
git log --oneline "HEAD..refs/remotes/origin/$branch"
```

**(b) 戻す。** 次の手順は、リモートのブランチを取ってき直し、今の HEAD をブランチ `merge-gate-backup/<ブランチ>` に残し、未コミットの変更（未追跡のファイルを含む）を stash に退避してから、作業ツリーとブランチをリモートのブランチの状態にする。git が無視するファイルは退避しない（`--include-untracked` も退避用のブランチも、無視するファイルを残さない）。そのため、リモートのブランチか今の HEAD が追跡するパスに無視されるファイルがあると、`git reset --hard` か、stash が作業ツリーを HEAD に戻す操作が、それを上書きするか消してしまう。たとえば、push していない commit が追跡されていたファイルを消し、そのパスを無視の対象にして、新しい内容を置いた場合（リモートのブランチが追跡する）や、HEAD が追跡するファイルの削除をステージし、同じパスに無視されるファイルを置いた場合（HEAD が追跡する）である。5 行目と 6 行目は、無視されるファイルのうちリモートのブランチか今の HEAD が追跡するパスにあるものを列挙し、1 つでもあれば、まだ何も変えずにそれを示して止まる。この確かめは同じパスだけを比べる。どちらかがファイルとして追跡するパスの下にある無視されるファイル（ファイルとディレクトリの食い違い）と、大文字と小文字だけが違うパスにある無視されるファイル（macOS の既定のファイルシステム）は見つけない。そうしたファイルに心当たりがあれば、(b) の前に同じように作業ツリーの外へ移す。止まったときは、示されたファイルを作業ツリーの外の `../merge-gate-ignored-<ブランチ>/` に同じ相対パスで移してから、(b) をやり直す。移せないとき、または移してよいか分からないときは、(b) を進めず、利用者が判断する。ブロック全体は括弧の中のサブシェルで走り、2 行目の `set -e` で、どれかの行が失敗すればそこで止まり、残りの行を走らせない（取ってこられないまま古い追跡ブランチに戻したり、退避できないまま変更を捨てたりしない）。サブシェルなので、端末に貼り付けて走らせても、失敗したときに端末のシェルは終わらず、後のコマンドにも `set -e` は残らない。HEAD がブランチにいないとき（detached HEAD）も、3 行目で止まる。前に作った `merge-gate-backup/<ブランチ>` が残っていれば、7 行目で、まだ何も変えずに止まるので、その中身を確かめて消してからやり直す。

退避した変更と残した commit は、中身を確かめてから、必要なければ消す。stash の一覧は git のディレクトリを共有するほかの worktree のものも含むので、`git stash drop` を引数なしで実行しない。`git stash list --format='%gd %gs'` で `merge gate leftovers on <ブランチ>` の行を探し、その `stash@{n}` を名指しして消す。残した commit は `git branch -D merge-gate-backup/<ブランチ>` で消す。

```sh
(
set -e
branch=$(git symbolic-ref --short HEAD)
git fetch origin "+refs/heads/$branch:refs/remotes/origin/$branch"
clash=$(git -c core.fsmonitor=false ls-files -z --others --ignored --exclude-standard | xargs -0 -r git ls-tree --name-only "refs/remotes/origin/$branch" -- && git -c core.fsmonitor=false ls-files -z --others --ignored --exclude-standard | xargs -0 -r git ls-tree --name-only HEAD --)
if [ -n "$clash" ]; then printf '%s\n' "$clash" | LC_ALL=C sed 's/\^/^^/g' | LC_ALL=C cat -vt; exit 1; fi
git branch "merge-gate-backup/$branch" HEAD
git stash push --include-untracked -m "merge gate leftovers on $branch"
git reset --hard "refs/remotes/origin/$branch"
)
```

戻した後、`git status` が変更を示さず、`git rev-parse HEAD` が `git ls-remote origin "refs/heads/$branch"` の OID と同じであることを確かめてから、`/runpr` を走らせ直す。push が届いていた場合は、届いた commit がそのまま残り、次のマージの前のクロスチェックがそれを含めて判定する。

## 9. ツールを変更する場合

- 判定は `internal/fixprguard`、引数の解釈と呼び出しの順序は `cmd/fixprguard` にある。外部コマンドは `internal/cmdrunner` の `Runner`・`InputRunner` 越しに呼ぶ。テストでは、`gh` と `make` を `internal/cmdrunner/testutil` の fake に置き換え、git は一時ディレクトリの実際のリポジトリで試す。
- 7.1 節の保証を変更する場合は、対応する実装を壊してテストが失敗することを確かめ、そのことをコミットメッセージに書く（CLAUDE.md の「Testing Strategy」）。
- 出力や引数の契約、または範囲の規則（6 章）を変える場合は、`internal/fixprguard` の `Protocol` を上げ、コマンドの文書が渡す `--protocol` も合わせて更新する。番号の決め方は、CLAUDE.md の「Protocol numbers」に従う。ただし、次の 3 つの条件がすべて成り立つ変更に限り、`Protocol` を上げなくてよい。`--reviewer` を繰り返し受け付ける変更（タスク 0033）はこれに当たる。
    1. 古いツールは、新しい文書の呼び出しを引数の解析で拒否し（終了コード `2`）、古い規則で判定しない。
    2. 新しいツールは、古い文書の呼び出しを今までと同じ規則で判定する。
    3. 出力の形は変えない。

  この場合は、古いツールが止まったときの診断と再インストールの案内を、4 章の終了コード `2` の説明に書く。

  また、本文とタイトルのファイルの受け付ける内容を狭めるだけの変更は、狭めた分がコマンドの文書の送らない内容に限って、上の 3 つの条件によらず `Protocol` を上げなくてよい。古いツールはその内容を受け付けるが、文書はそれを送らないので誤った投稿にはならず、新しいツールが古い文書の呼び出しで拒否するのは送ってはならない内容だけだからである。`@codex` のメンションの拒否（タスク 0031）と、`@sourcery-ai`・`@sourceryai` のメンションの拒否（タスク 0122）はこれに当たる。
- 自動レビュアーを一覧に加えるとき、または一覧から外すときは、次のものを同じコミットで変え、そのコミットで文書のガード（`make doc-guard`）を実行する。`fixpr.md`・`runpr.md` は名前も数も書かず、ツールは名前の数に上限を設けないので、どちらも変えなくてよい。
    1. `.claude/commands/_context.md` の `Automated reviewer list` の行。
    2. 内容のガード（`internal/devguard/fixpr_docs_test.go`）の、期待する名前（`wantReviewers`）。
    3. 同じファイルの、壊した写しの表（`TestContextReviewerRowsMalformed`）の行に書いた名前。

  期待する名前の確認を「解析に通って空でない」程度に緩めない。一覧だけが書き換えられたことを、内容のガードが検出できなくなるためである。
- 一覧から外した名前の Bot は、すぐには信頼されなくならない。各セッションは作業しているブランチの `_context.md` を読むので、`main` を取り込んでいない開いたブランチでは、その Bot のスレッドの信頼が続く。急いで信頼をやめるときは、外す変更を `main` に入れたうえで、開いている PR のブランチに `main` を取り込む。取り込むまでは、そのブランチで `/fixpr`・`/runpr` を使わない。
- `stop` の種類、実行関連ファイルの一覧、許可リストを変えたら、本書の 6 章と 8 章も更新する。監視の一覧を変えたら、7.1 の監視の一覧の表も更新する。`cmd/fixprguard/docs_test.go` が、本書（日英）にすべての種類と項目があることを確かめる。
- マージの後は、`make install-fixprguard` で再インストールする（3 章）。

## 10. GitHub の設定

本リポジトリは公開リポジトリなので、書き込み権限のない人も、issue や PR へのコメントで自動レビュアー（CodeRabbit・Sourcery AI）に指示しうる。自動レビュアーの名義で作られたスレッドは、信頼する著者のスレッド（1 章）になり、その本文は修正のフェーズのエージェントに届く。また、GitHub App として入っている Bot は、PR のブランチに push しうる。本章の 4 つの設定は、これらの経路の入口を塞ぐ。

設定を変えるのは利用者だけである。`/runpr` と `fixprguard` は、interaction limits の状態を読むだけで（5 章の `interaction-limits`）、どの設定も変えず、PR を閉じることも作ることもしない。`/runpr` が確かめるのは interaction limits だけなので、作成の制限と push の制限は、利用者が設定画面で確かめる。

### 10.1 4 つの設定と目的

| 設定 | 塞ぐ経路 | 期限 |
|---|---|---|
| interaction limits の `collaborators_only` | 書き込み権限のない人が、コメント・issue・PR で自動レビュアーに指示する入口 | 最長 6 か月。期限が来ると自動的に解除される |
| 作成の制限（PR の作成を collaborators に限る） | 書き込み権限のない人が PR を作る入口 | なし |
| 作成の制限（issue の作成を collaborators に限る） | 書き込み権限のない人が issue を作る入口 | なし |
| push の制限（ruleset） | 利用者以外（GitHub App として入っている Bot を含む）が、PR のブランチを作る、または更新する経路 | なし |

interaction limits の期限が切れてから更新するまでの間は、書き込み権限のない人が再び自動レビュアーに指示しうる。`/runpr` がこの状態を確かめて止まるのは、そのためである（10.4）。

push の制限（ruleset `26400325`）の `bypass_actors` は Repository Admin だけであり、GitHub App は含まれない（タスク 0122 の観測の記録 2.8）。Sourcery AI は `code: read & write` の権限を持つため、この ruleset の bypass に GitHub App が加えられると、Bot が PR のブランチを更新しうる。設定を変えるときは、この前提を確かめ直す（タスク 0122 の設計書 5.4）。

### 10.2 設定する手順

- **interaction limits:** アカウントの設定画面（Settings → Moderation → Interaction limits）で、collaborators に限る制限（`collaborators_only`）を選び、期間を 6 か月にする。アカウント全体の設定なので、アカウントのほかの公開リポジトリにも効く。リポジトリの interaction limits の取得の応答は、この制限を `origin` が `user` の制限として返す。
- **作成の制限:** リポジトリの設定画面で、PR の作成と issue の作成を、それぞれ collaborators に限る。コメントは制限しない。
- **push の制限:** リポジトリの設定画面（Settings → Rules → Rulesets）で、ブランチの ruleset を作る。
    - 対象: すべてのブランチ（`~ALL`）から、既定のブランチ（`refs/heads/main`）を除く。既定のブランチを含めると、PR のマージ（`main` の更新）も「Restrict updates」に当たり、Web の画面は「Merging is blocked」と「Cannot update this protected ref.」を示してマージを止める。`main` への直接の push は、既存の ruleset（`main`）の `pull_request` の規則がすでに禁じている。
    - 規則: 「Restrict creations」と「Restrict updates」だけをかける。「Restrict deletions」はかけない（`/mergepr` のブランチの削除に影響しないようにする）。
    - bypass: Repository admin を「Always allow」で加える。「For pull requests only」を選ぶと、利用者の `git push` が止まる。
    - 状態（Enforcement status）を `Active` にする。

### 10.3 interaction limits を期限の前に更新する

`/runpr` が「期限が近い」（`expiring`）と警告したら、期限の前に、アカウントの設定画面（10.2）で同じ制限を選び直す。期間は常に 6 か月にする。`fixprguard` は、`expires_at` の 6 か月前を設定の時刻とみなして PR の作成の時刻と比べる（5 章）。短い期間で設定すると、見積もった設定の時刻が実際より前になり、制限のない期間を経た PR を見逃しうる。

更新すると、その時点で開いている PR は、どれも設定の時刻より前に作られたことになり、`/runpr` が `predates` で止まる。それらの PR は作り直す（10.5）。作り直すとレビューを受け直すことになるので、更新は開いている PR がないときに行うのがよい。

### 10.4 `/runpr` が止まったとき

`/runpr` は、`interaction-limits` の状態が `none`・`weak`・`predates`・`unverifiable` のとき、`gh pr checkout` の前に止まり、`fixpr` を実行せず、マージしない。ステップ 3 とステップ 4 では、利用者以外の人（`User`）が書いた拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）でも止まる。利用者が行うことは次のとおりである。

| 止まった理由 | 利用者が行うこと |
|---|---|
| `none`（制限なし） | 制限を設定し直し（10.2）、PR を作り直す（10.5） |
| `weak`（制限が弱い） | 制限を `collaborators_only` に変え、PR を作り直す |
| `predates`（制限より前の PR） | 制限が有効なことを確かめ、PR を作り直す。月末に設定した場合は、見積もった設定の時刻が実際より最大 3 日後になるので、その時刻を過ぎるまで作り直しを待つことがある |
| `unverifiable`（確かめられない） | 設定画面で制限を確かめる。有効で、PR を作る前から設定されていれば、PR を作り直さずに `/runpr` を実行し直す。切れていたか、PR より後に設定したなら、PR を作り直す |
| 利用者以外の人が書いたメンション | PR を作り直す。メンションのコメントが残る限り、以後の `/runpr` もそのたびに止まる |

Bot が書いたメンションだけのときは、`/runpr` は URL を示して、続けるかを問う。

直接実行した `/fixpr` も、Phase 0 で同じ状態とメンションのときに、スレッドを読む前に止まる（`.claude/commands/fixpr.md` の Phase 0）。利用者が行うことは上の表と同じで、直し終えたら `/fixpr` を実行し直す。違うのは、メンションの読み取りが `call-failed` のとき、読み直さずにすぐ止まることだけである。

`unverifiable` のときは、`reason` で原因の見当をつける。

| `reason` | 調べること |
|---|---|
| `repository`・`pr` | `gh auth status`、作業ツリーのリモート、PR の番号 |
| `gh-failed` | `gh` を起動できるか、`gh auth status`、ネットワーク |
| `timeout` | GitHub の障害、ネットワーク |
| `http-status` | `httpStatus` の値。`403` は資格情報の権限の不足、`5xx` は GitHub の障害を示すことが多い |
| `output-form`・`date` | `gh` の版の変更による出力の形の変化、`GH_FORCE_TTY` や色を強制する環境変数（`CLICOLOR_FORCE` など） |
| `body`・`limit`・`expires-at` | GitHub の応答の形の変化 |

同じ結果は `fixprguard interaction-limits --protocol 13 <PR>` を単独で実行して確かめられる。応答そのものを見るときは、次の読むだけの呼び出しを使う（`<owner>/<repo>` は `gh repo view --json nameWithOwner` の値）。

```sh
gh api --include repos/<owner>/<repo>/interaction-limits
```

`unverifiable` が続くとき（GitHub の障害、`gh` の出力の形の変化など）は、GitHub で PR を確かめてから、`/mergepr <PR>` で直接マージできる。`/runpr` を経ない、今までの手段である。

### 10.5 PR を作り直す

制限が外れていた間に自動レビュアーが作ったスレッドは、本来のレビューのスレッドと見分けられない。PR を作り直すと、新しい PR には、その間のスレッドもコメントもない。ブランチの中身は、push の制限により利用者の push だけでできているので、作り直しても変わらない。

1. 制限を確かめ、必要なら更新する（10.2・10.3）。
2. 開いている PR を閉じる。古い PR は記録として閉じたまま残し、コメントは削除しない（正当なレビューも消え、取り消せないため）。
3. 同じブランチから新しい PR を開く。
4. 実装計画の PR（`03_implementation_plan.md` の `PR を作成した` の行に PR の URL がある PR）なら、その行の URL を新しい PR の URL に直し、commit して push する。
5. 新しい PR で `/runpr` を実行する。
