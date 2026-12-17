# mergepr 利用ガイド

`mergepr` は、PR を squash merge し、マージ後のローカルブランチを片付けるための開発者向けツールである。Claude Code の `/mergepr` コマンドから使うことを想定している。本書では、前提となる環境、使い方、ツールが保証すること・しないこと、止まったときの対処を説明する。

本リポジトリでは、すべての PR を squash merge する（`.claude/commands/_context.md` の「PR merge method」）。`main` に残るのは squash commit だけなので、そのコミットメッセージには、CLAUDE.md がコミットメッセージに記録するよう求める内容（実装を壊してテストが失敗することを確認した記録など）を引き継ぐ必要がある。`/mergepr` は、そのメッセージを PR の材料から下書きし、承認を得てからマージする。

本文は、PR の最終的な状態を簡潔にまとめたものとする。コミット済みの文書（タスクの `03_implementation_plan.md` など）に既に記録されている詳細は、その文書を参照し、そこに定められた手順（実装を壊してテストが失敗することを確認する手順など）を実施したこと、および名前の挙がった各テストが失敗することを確認したことを書く。リポジトリのどこにも記録されていない検証の記録、正当化の理由、義務、カバレッジの確認は、本文に 1 行程度の記録として残す。squash merge の後は、PR のコミットも `log.txt` も `main` から辿れなくなるためである。下書きの詳しい規則は `.claude/commands/mergepr.md` の手順 2 にある。

## 1. 位置付け

`mergepr` は、PR を作成した本人が自分の PR をマージするための内部ツールである。悪意のある利用者・設定・PR 内容に対する防御は行わない。標準的な環境で使うことを前提とし、その前提を 2 章に示す。

役割分担は次のとおり。

| 担当 | 内容 |
|---|---|
| `mergepr` バイナリ（`cmd/mergepr`、`internal/mergepr`） | PR 情報と材料の取得、プロトコル番号の確かめ（6.3 節）、CI 待ち、マージ、マージ後の片付け。`/mergemain` のための `origin/main` の取り込みの判定（`mergemain-*`、5.4 節） |
| `/mergepr` コマンド（`.claude/commands/mergepr.md`） | 上記の呼び出し順の制御、コミットメッセージの下書き、ユーザーへの承認依頼 |
| 開発者 | メッセージの確認と承認、ツールが止まったときの対処 |

## 2. 前提条件

| 項目 | 内容 |
|---|---|
| `git`、`gh` | `PATH` 上にあり、`gh auth login` 済みであること |
| `origin` | GitHub 上の本リポジトリを指していること |
| gh のデフォルトリポジトリ | `gh` がプロンプトなしで `origin` を選ぶこと。リモートが複数あるときは `gh repo set-default` で設定する |
| リモートブランチの自動削除 | GitHub のリポジトリ設定「Automatically delete head branches」が有効であること。`mergepr` はリモートの head ブランチを削除しない |
| merge queue | 使用しないこと |
| CI | PR の head コミットに GitHub Actions（`github-actions`）のチェックが現れること（`ci.yml` は base が `main` の PR でだけ起動するので、base が `main` 以外の PR では現れない。そのとき `prepare` は 5 分後に止まるが、手動の `Code Review` の実行が先に head に付いていれば、そのスイートだけで判定して通る。6.2 節）。`prepare` は CodeRabbit・Sourcery AI などの外部レビュアーのチェックを待たず、判定にも使わない。GitHub Actions のチェックが 5 分たっても現れない PR では、`prepare` が止まる |

リモートブランチの自動削除が有効かどうかは、次のコマンドで確認できる（`true` なら有効）。

```sh
gh api repos/isseis/yt2column --jq .delete_branch_on_merge
```

## 3. インストール

`mergepr` は `main` から入れ、道具を変えたマージの後に入れ直す。プロトコル番号を上げる PR では、その PR のブランチでも入れ直す。

**入れる手順.** 最新の `main` をチェックアウトした状態で、次を実行する。

```sh
make install-mergepr
```

`$(go env GOPATH)/bin` に `PATH` が通っていることを確認する。ツール自体を変更した PR がマージされたら、`main` を更新してから再インストールする。

**プロトコル番号の照合.** `mergepr` は、すべてのサブコマンドで `--protocol` を必須とし、自分のプロトコル番号（`internal/mergepr` の `Protocol`。現在の番号は `5`）と文字列として照合する。`/mergepr`・`/runpr` の定義は、`mergepr` を呼ぶたびに `--protocol 5` を渡す。番号が違うか渡されないとき、`mergepr` は何も読まず、何も書かずに止まる（7 章）。

**番号を上げる PR での入れ直し.** `mergepr` の `Protocol` を上げる PR では、その PR の `/runpr` が最初に `mergepr` を呼ぶ前に、利用者がその PR のブランチで再インストールし、マージの直後に `main` から再インストールする。その間、`main` を取り込んでいないほかの worktree の `/mergepr`・`/runpr` は番号の不一致で止まる。途中でほかの PR をマージする必要が生じたら、`main` から再インストールすれば、ほかの worktree は元どおり進める。

**入れ替える前の確かめ.** どの worktree にも準備したままの作業ディレクトリ（`mergepr-*`）と終わっていない `cleanup` がないことを確かめる。新しい `mergepr` は、古い番号の `--protocol` を書いた `discard`・`cleanup` を拒むので、残っていたら新しい `mergepr` で `mergepr discard --protocol 5 --state <state-file>`（片付けなら `mergepr cleanup --protocol 5 --state <state-file>`）を手で実行する。

**導入する PR そのもの.** `mergepr` を導入する PR そのものは、まだ `main` にツールが無いため `/mergepr` ではマージできない。`gh pr merge --squash` など、別の手段でマージする。

## 4. 処理の流れ

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    Start(["/mergepr [PR]"]) --> Prepare["mergepr prepare<br>PR が OPEN か確認<br>git fetch origin<br>main を取得し番号を確かめる<br>GitHub Actions の CI 完了を待つ<br>PR が加える番号を確かめる<br>訂正の行を読む"]
    Prepare --> Files[("作業ディレクトリ<br>state.json / log.txt<br>stat.txt / body.txt<br>corrections.txt")]
    Files --> Rejected{"拒否した行が<br>あるか"}
    Rejected -->|"ブランチで直す"| Discard["mergepr discard<br>（止まる）"]
    Rejected -->|"ない、またはすべて落とす"| Draft["メッセージの下書き<br>（Claude が件名・要約部・末尾の<br>ファイルを書く）"]
    Draft --> Build["mergepr build-body<br>部品の形と訂正の確かめ<br>通ったときだけ本文を書く"]
    Build -->|"食い違い・部品の形の誤り"| Draft
    Build -->|"通る"| Approve{"開発者が承認?"}
    Approve -->|"修正依頼"| Draft
    Approve -->|"yes"| Merge["mergepr merge<br>OPEN と base を再確認<br>main を取得し番号を確かめ直す<br>訂正の確かめ<br>PR が加える番号を確かめ直す<br>gh pr merge --squash --body-file<br>--match-head-commit"]
    Merge --> Cleanup["cleanup<br>MERGED と head を確認<br>base を fast-forward<br>ローカル head ブランチを削除"]
    Cleanup --> After["マージの後の照合<br>squash コミットの訂正の行を<br>確かめた本文と比べる"]
    After --> End(["結果を報告"])

    class Files data
    class Draft,Approve,Rejected process
    class Prepare,Merge,Cleanup,Build,After,Discard enhanced

    subgraph Legend["Legend"]
        L1[("作業ディレクトリのファイル")]
        L2["Claude と開発者の段階"]
        L3["mergepr の段階"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

| 段階 | 実行者 | ネットワーク操作 | 取り消し |
|---|---|---|---|
| `prepare` | ツール | `gh pr view`、`git fetch origin`、`main` の取得（`git fetch origin +refs/heads/main:refs/remotes/origin/main`）、`gh repo view`、`gh api graphql`（head の GitHub Actions のチェックの読み取り）、PR が加える番号の確かめ（`git ls-remote origin` と、SHA を指定した `git fetch --no-tags --no-write-fetch-head origin <SHA>...`） | 不要（読み取りのみ） |
| `build-body` | ツール | なし（`prepare` が取得した `origin/<base>` を読む） | 不要（作業ディレクトリに書くだけ） |
| 下書き・承認 | Claude と開発者 | なし | 何度でもやり直せる |
| `merge` | ツール | `gh pr view`、`main` の取得（`prepare` と同じ）、PR が加える番号の確かめ（`prepare` と同じ）、`gh pr merge`、マージの後の照合のための base の取得（`git fetch origin +refs/heads/<base>:refs/remotes/origin/<base>`） | **不可** |
| `cleanup` | ツール | `git fetch --prune`、`--body-file` のときは `merge` と同じ base の取得 | ローカル操作のみ |

`/mergepr` を実行すると、`prepare` と `cleanup` のネットワーク操作は許可したものとして扱われる。マージは許可に含まれず、必ず承認の段階で開発者の明示的な yes を必要とする（CLAUDE.md の「Tool Execution Safety」）。

## 5. 使い方

### 5.1 `/mergepr` から使う（推奨）

Claude Code で次のように実行する。

```text
/mergepr          # 現在のブランチの PR
/mergepr 42       # PR 番号で指定
/mergepr https://github.com/isseis/yt2column/pull/42
```

Claude は `prepare` を実行してメッセージを下書きし、PR の URL、base ブランチ、CI の結果、件名と本文、接頭辞を決めた規則の記録を示して承認を求める。修正したい点があれば指示する。yes と答えるとマージと片付けが行われ、マージコミットと片付けの結果と、マージの後の照合の結果（`corrections carried:`）が報告される。

PR のコミットに受け付けない文字を含む訂正の行（6.5 節）があるときは、承認を求める前に、その行をすべて落とすか、ブランチで直すかを聞かれる。本文の訂正の行は、承認の質問で消したり書き換えたりできない。落とせるのは、レビュアーが訂正であることに異を唱えた行と、ブランチの中で後から戻した行だけで、どちらに当たるかを示して頼む（6.5 節）。

### 5.2 手動で使う

各サブコマンドは単独でも実行できる。どのサブコマンドも `--protocol 5` を位置引数より前に必要とする（3 章）。`build-body`、`merge`、`cleanup`、`discard` は `state.json` を入力に取るため、位置引数を渡すと usage エラーで止まる。

```sh
mergepr prepare --protocol 5 [PR]
mergepr prepare --protocol 5 --discard-state FILE [PR]
mergepr build-body --protocol 5 --state FILE --subject-file FILE --summary-file FILE --tail-file FILE
mergepr build-body --protocol 5 --state FILE --subject-file FILE --summary-file FILE --alt-summary-file FILE --tail-file FILE
mergepr merge --protocol 5 --state FILE --subject-file FILE --body-file FILE
mergepr cleanup --protocol 5 --state FILE
mergepr discard --protocol 5 --state FILE
```

`build-body` と `merge` は、落とす指定（6.5 節）を受け取る。受け付けた行を落とす `--drop <番号>:disputed` と `--drop <番号>:reverted`、拒否した行を落とす `--drop-rejected <コミット ID>:<行番号>` を、それぞれ何度でも渡せる。たとえば次のとおりである。

```sh
mergepr merge --protocol 5 --state FILE --subject-file FILE --body-file FILE --drop <drop> --drop-rejected <rejected-drop>
```

`<drop>` は `1:disputed` のような値、`<rejected-drop>` は 40 桁の小文字の 16 進数のコミット ID と行番号を `:` でつないだ値である。番号は 1 以上の 10 進数で、符号と先頭の `0` を付けない。形の違う値と、同じ行を 2 回指す指定（同じ番号を別の場合で指すものを含む）は、何も読まずに usage エラーで止まる。`prepare`、`cleanup`、`discard` は落とす指定を受け取らない。

#### `prepare [--discard-state FILE] [PR]`

PR を引数なし（現在のブランチ）、番号、URL のいずれかで指定する。引数はそのまま `gh pr view` に渡す。`--discard-state FILE` は任意で、前の準備の `state.json` のパスを取る（次の「やり直しの `prepare`」）。処理内容は次のとおり。

1. PR が OPEN であることを確認する。
2. `git fetch origin` を実行する。
3. `main` を、`refs/remotes/origin/main` へ取り込む refspec を明示して取得し、PR の head と base でプロトコル番号を確かめる（6.3 節）。止まれば作業ディレクトリを作らない。CI を待つ前に確かめるのは、番号の食い違いを早く示すためである。
4. head の GitHub Actions のチェックの完了を待つ。`gh repo view` でリポジトリを読み、`gh api graphql` で head コミットの `github-actions` のチェックスイートと最新のチェック実行を 30 秒おきに読む（出力は 32 MiB まで、1 回の読み取りは 2 分まで、全体で 60 分まで）。次の場合は、`CI checks failed` で止まる。
   - 失敗したチェックがある（失敗したジョブの名前と URL を示す）。
   - 読んでいる間に head が動いた（`head-changed`）。`prepare` が読んだ head の OID を固定して読むので、動いた後の head は判定しない。
   - 応答が読めない・上限を超えた（`rejected`・`limit`）、またはリポジトリを `gh repo view` で読めない。再試行せず、すぐに止まる。
   - `github-actions` のチェックが 5 分たっても現れない、または全体の 60 分を超える。

   一時的な呼び出しの失敗（`call-failed`）だけは、全体の 60 分まで再試行する。`github-actions` 以外の App（CodeRabbit・Sourcery AI など）のチェックは、失敗していても、いつまでも終わらなくても、読み飛ばす。これは、head コミットにチェックスイートを付けるワークフローが `ci.yml`（`pull_request` で起動）だけであることを前提にしている（6.2 節）。
5. PR の base が `main` なら、PR が加えるタスク番号と ADR 番号を確かめる（6.4 節）。見つけたものがあるか、確かめに要るものを読めなければ止まり、作業ディレクトリを作らない。CI を待った後に確かめるのは、CI を待つ数分の間に `main` に入った番号も見るためである。
6. 範囲の訂正の行を読み（6.5 節）、受け付けた行と拒否した行に分ける。読めなければ止まり、作業ディレクトリを作らない。拒否した行があっても止まらない。落とすことを選べるように、準備を残すためである。
7. 作業中のチェックアウト内に新しい作業ディレクトリを作成し、次のファイルを書き出す。本体のチェックアウトではリポジトリの git ディレクトリ配下（`.git/mergepr-*`）に、git ディレクトリが本体側にある worktree では worktree のルートに `mergepr-*` ディレクトリを作る。材料をチェックアウト内に保つことで、作業ツリーの外に触れずに済む。作業ディレクトリを作る場所のパスに改行（LF または CR）が含まれる場合、`dir:` と `state:` の行出力で曖昧さなく表せないため、`prepare` はディレクトリを作らずにエラーで止まる。
   ファイルの書き出しに失敗した場合、`prepare` は作業ディレクトリを削除し直すため、書きかけのディレクトリは残らない。
   `merge`、`cleanup`、`discard` が削除するのは、`state.json` 自身のあるディレクトリで、かつ `prepare` が生成した `mergepr-` 接頭辞の名前を持つものだけである。改ざんされた状態ファイルがチェックアウト本体を指していても何も削除しない。

| ファイル | 内容 |
|---|---|
| `state.json` | PR 番号、head ブランチ名と OID、base ブランチ名、タイトル、URL、準備した作業ディレクトリのパス。後続の `merge` と `cleanup` はこの値を使う |
| `log.txt` | `origin/<base>..<headOID>` の全コミットメッセージ |
| `stat.txt` | `origin/<base>...<headOID>` の diff stat |
| `body.txt` | PR の説明文 |
| `corrections.txt` | 受け付けた行を範囲の順に 1 行ずつ。`n` 行目が受け付けた行の番号 `n` で、`--drop` の番号はこれを指す。受け付けた行がなければ空 |

出力例（拒否した行が 1 つあるとき）:

```text
PR #42: feat(writer): add column heading
url:   https://github.com/isseis/yt2column/pull/42
head:  feature/foo at 2222222222222222222222222222222222222222
base:  main
protocol: passed; origin/main 4444444444444444444444444444444444444444, head 2222222222222222222222222222222222222222; origin/main tools: chief 7, fixprguard 8, mergepr 4; changed: none
CI:    all checks passed
corrections: 2 accepted, 1 rejected
correction rejected: 5555555555555555555555555555555555555555 line 4: invisible,at: "Editorial correction: aU+200Bb me@example.com"
dir:   /repo/.git/mergepr-123456 (state.json, log.txt, stat.txt, body.txt, corrections.txt)
state: /repo/.git/mergepr-123456/state.json
```

`correction rejected:` の行は、拒否した行が初めて現れたコミットの ID と、そのメッセージの何行目か（件名が 1 行目）、受け付けない文字の種類（`invisible`・`invalid-utf8`・`at`・`lt`）、行の表示形（6.5 節）を示す。

材料で足りないときは、リポジトリのルートで次を実行して個別ファイルの差分を見る。

```sh
git diff origin/<base>...<headOID> -- <path>
```

**やり直しの `prepare`.** `--discard-state FILE` を渡すと、引数の解析の後、PR を読む（`gh pr view`）より前に、前の準備を `discard` と同じ確かめで消してから、上の処理を行う。`/runpr` が準備の後に PRE_MERGE のコミットを push したとき、head が動いて準備が使えなくなるので、`discard` と `prepare` を 1 回で行うために使う。

- 前の準備を消せないとき（`state.json` を読めない、出どころの確かめに通らない、消すのに失敗した）は、PR を読まず、新しい作業ディレクトリを作らずに止まる。誤りの行は `mergepr: cannot discard the previous preparation; nothing was prepared: <理由>` で、`state.json` がないときの理由は `previous state file not found` で始まる。
- 前の準備を消した後に止まったとき（番号の確かめ、CI など）は、先頭に `mergepr: previous preparation discarded: <dir>` の行が出て、続けて今の `prepare` と同じ行が出る。新しい作業ディレクトリを作った後に止まり、それを消せなかったときは、`mergepr: work directory left: <dir>` の行も出る。
- 成功のときの出力は今の `prepare` と同じで、前の準備を消したことは出さない。指定がないときは、これらの行は出ない。
- 止められて結果が分からないときも、同じコマンドを打ち直さない。前の準備はもうないことがあり、打ち直すと前の `state.json` がないことで止まる。

#### `build-body --state FILE --subject-file FILE --summary-file FILE [--alt-summary-file FILE] --tail-file FILE`

承認の質問の前に、件名・要約部・末尾のファイルから本文を組み立て、訂正の確かめ（6.5 節）を通ったときだけ本文のファイルを作業ディレクトリに書く。`--state`・`--subject-file`・`--summary-file`・`--tail-file` は必須で、`--alt-summary-file` は任意である。落とす指定（6.5 節）も受け取る。位置引数は受け取らない。`--summary-file`・`--alt-summary-file`・`--tail-file` と `prepare` の `--discard-state` は、2 回目の指定と空の値を拒み、何も読まずに usage エラーで止まる。ほかのフラグは、今までどおり 2 回目の指定が後の値になる。

**部品の形.** 部品のファイルは、バイト列として次の形だけを受け付ける。形の違うものは直さずに拒む。

| 対象 | 受け付ける形 |
|---|---|
| 件名 | `merge` と同じ読み方。ファイルの末尾に続く LF をすべて除いた残りが、空でなく、CR と LF を含まない |
| 要約部・別の要約部 | 1 行以上の行。各行は LF で終わる（最後の行も）。最初の行と最後の行は空でない。途中の空行（段落の区切り）は受け付ける |
| 末尾 | 0 バイト、または要約部と同じ形 |

部品はさらに、NUL と CR を含まず、UTF-8 として不正なバイト列を含まず、先頭が BOM でない。部品と件名のパスは、2 つの本文のファイルのどちらとも同じファイルを指してはならず、別の要約部のパスは要約部のパスと同じであってはならない（シンボリックリンクとハードリンクも同じ扱い）。

**本文の組み立て.** 本文は、空でない部品を、要約部、訂正のブロック、末尾の順に、間に空行を 1 つずつ置いてつなげたものである。訂正のブロックが空のとき、末尾が 0 バイトのときは、その部品を置かない。別の要約部を渡したときは、別の要約部で同じ組み立てをもう 1 つの版として作る。

**処理の順序.** 次の順に処理し、どこで止まっても、止まった段までに書いたものは次のとおりである。

1. `state.json` を読み、作業ディレクトリを確かめる（`discard` と同じ確かめ）。ここまでで止まったときは、何も書かず、何も消さない。
2. 作業ディレクトリの 2 つの本文のファイル（`message-body.txt` と `message-body-alt.txt`）を消す。前の呼び出しの本文は、これ以後のどこで止まっても残らない。消せなかったときは、そのファイルのパスを示して止まる。
3. 件名と部品のファイルを読み、形を確かめる。
4. 範囲の訂正の行を git から 1 回だけ読み、落とす指定を当てはめて、期待するブロックを作る。
5. 版ごとに本文を組み立て、件名と合わせてブロックと照らす（6.5 節の確かめ 4〜7）。食い違った版があれば、残りの版も照らしてから止まる。
6. 各版の本文のファイルを、すでに何かがある名前には作らない排他の作成で書く。書き込みに失敗したら、この呼び出しが書いたファイルを消して止まる。

本文のファイルは目的の名前に直接書くので、書いている途中でプロセスが殺されると、途中までのファイルが残りうる。そのときは終了コード 0 で終わらないので、呼び出し側はそのパスを使わない。使ってよいのは、終了コード 0 で終わった最後の呼び出しの出力のパスだけである。

出力（成功のとき）は次のとおりである。`alt-body:` の行は、`--alt-summary-file` を渡したときだけ出る。呼び出し側は本文のファイルの名前を組み立てず、`body:` と `alt-body:` のパスを使う。

```text
body: /repo/.git/mergepr-123456/message-body.txt
alt-body: /repo/.git/mergepr-123456/message-body-alt.txt
corrections: 3 line(s) checked
```

止まったときの出力は、止まり方ごとに次のとおりである（対処は 7 章）。`body part:` の行は、部品の名前と理由の語だけを出す。予約の接頭辞で始まらない行は、内容を出さない。`missing:`・`extra:`・`correction rejected:` の行は、予約の接頭辞で始まる行を 6.5 節の表示形で出す。

| 止まり方 | 出力 |
|---|---|
| 版の食い違い | 通らなかった版ごとに `mergepr: build-body: <body または alt-body>: does not pass the correction check`、続けて `mergepr: correction check: missing:`・`extra:` などの理由の行 |
| 部品の形 | 誤りのある部品と理由ごとに `mergepr: body part: <subject・summary・alt-summary・tail>: <理由>`。理由は `output-path`・`same-as-summary`・`empty`・`nul`・`cr`・`invalid-utf8`・`bom`・`no-final-lf`・`leading-empty-line`・`trailing-empty-line` |
| 件名の形 | 誤りの行が `mergepr: squash subject is not a non-empty single line` |
| 落とす指定の誤り | `mergepr: correction check: names no line:` と、宣言のない拒否した行ごとの `mergepr: correction rejected:`。版の見出しの行は出ない |
| 訂正の行を読めない | 誤りの行が `mergepr: correction check: cannot read` で始まる |
| そのほか | 作業ディレクトリの確かめ、入力のファイルを読めない、本文のファイルを消せない・書けない、usage エラー |

#### `merge --state FILE --subject-file FILE --body-file FILE`

件名ファイルは空でない 1 行でなければならない（末尾の改行は除去される）。本文ファイルは最初に 1 回だけ読み、そのバイト列をそのまま使う。処理内容は次のとおり。

1. PR がまだ OPEN で、base が `state.json` と同じであることを確認する。
2. `main` を `prepare` と同じく取得し直し、`state.json` の head と base でプロトコル番号を確かめ直す（6.3 節）。`prepare` の後に `origin/main` が動いているかもしれないためである。止まればマージしない。
3. 落とす指定を当てはめて、読んだ件名と本文に訂正の確かめを行う（6.5 節）。止まればマージしない。
4. PR の base が `main` なら、`state.json` の head と head ブランチで、PR が加える番号を確かめ直す（6.4 節）。`prepare` の後にほかの PR が同じ番号を `main` に入れたかもしれないためである。止まればマージしない。
5. 確かめたバイト列を、作業ディレクトリの外の一時ファイル（所有者だけが読み書きできるもの）に書き、`gh pr merge --squash --body-file <そのファイル> --match-head-commit <headOID>` でマージする。一時ファイルは、マージの成否によらず `merge` が返る前に消す。本文を引数で渡さないのは、引数の長さに上限があるためである。
6. 続けて `cleanup` と同じ片付けを行う。
7. マージの後の照合を行う（6.5 節）。

#### `cleanup --state FILE [--body-file FILE]`

マージ後の片付けだけを行う。`merge` が片付けの途中で止まったときや、マージ自体は済んだのに `merge` がエラーを返したときに使う。`--body-file` に `merge` に渡した本文ファイルを渡すと、片付けの前に本文を読み、片付けの後にマージの後の照合を行う（6.5 節）。`merge` が誤りの文に示す `cleanup` のコマンドには、本文ファイルがすでに付いている。処理内容は次のとおり。

1. PR が MERGED であり、マージされた head の OID が `headOID` と同じであることを確認する。異なれば、ローカルのブランチには触れずに止まる。
2. `git fetch --prune origin` を実行する。
3. base ブランチの扱いを決める。
   - 現在のブランチが base なら、そのまま進む。
   - base が別の worktree でチェックアウトされているなら、ローカルのブランチには触れず、note を表示して正常終了する（5.3 節）。
   - それ以外なら、`git switch <base>` で切り替える。
4. `git merge --ff-only origin/<base>` で base を最新にする。
5. ローカルの head ブランチが `headOID` を指しているときだけ `git branch -D` で削除する。ブランチが無ければ何もしない。
6. 片付けが終わったら、準備した作業ディレクトリを削除する。エラーで止まった場合は、`cleanup` を再実行できるようディレクトリを残す。
7. `--body-file` を渡したときは、マージの後の照合を行う。

結果の出力例:

```text
protocol:             passed; origin/main 4444444444444444444444444444444444444444, head 2222222222222222222222222222222222222222; origin/main tools: chief 7, fixprguard 8, mergepr 4; changed: none
merge commit:         3333333333333333333333333333333333333333
base branch updated:  true
local branch deleted: true
corrections carried:  2 line(s) verified
```

`corrections carried:` の行は、PR がマージされたと分かったときに必ず出る。照合で一致したときは一致した行の数を、照合しなかったとき（マージコミットが分からなかったとき、`cleanup` に `--body-file` を渡さなかったとき、照合で食い違ったとき）は `not verified` を示す。

#### `discard --state FILE`

PR のマージを必要とせず、PR やローカルのブランチにも触れずに、準備した作業ディレクトリを削除する。head がマージ前に動いた場合など、準備を使えなくなったときに使う。材料をチェックアウト内に残さないためのコマンドである。`merge` と `cleanup` と同様に、削除するのは `state.json` が記録しているディレクトリだけであり、それは state ファイルを収めているディレクトリでもある。state ファイルを別の場所へ移動・コピーしていると別のディレクトリを指すため、`discard` は何も削除せずエラーで止まる。片付けが未完了の準備の削除には使わない。PR がマージ済みで `cleanup` が途中で止まった場合、base と head の片付けに state ファイルが要るため、表示された `cleanup` を先に実行する。

### 5.3 worktree で使う場合

`main` を本体のチェックアウトで開いたまま、別の worktree で作業していることがある。この場合、作業中の worktree では `main` に切り替えられない。`mergepr` はマージを行ったうえで、ローカルのブランチには触れずに次の note を表示する。

```text
note: main is checked out in another worktree; update it there and remove this worktree (or delete feature/foo) yourself
```

その後の作業は次のとおり。

1. `main` をチェックアウトしている worktree で `git merge --ff-only origin/main` を実行する。
2. 不要になった worktree を削除する。worktree を残すなら、別のブランチに切り替えてから head ブランチを削除する。

`/runplan` の次の PR に進むときは、更新した `main` から新しいブランチを作る。マージ済みのブランチから分岐してはならない。squash merge 後のブランチのコミットは `main` の祖先にならないため、分岐すると前の PR のコミットが次の PR に混入する。

### 5.4 取り込みのツール（`mergemain-*`）

`/mergemain` は、PR のブランチに `origin/main` を merge で取り込む判定を、次の 4 つのサブコマンドで行う。PR の番号は位置引数で渡す。`--head-branch`・`--base-head`・`--main` は `mergemain-begin` の出力をそのまま渡し、道具は推し量らない。

```sh
mergepr mergemain-begin --protocol 5 <PR>
mergepr mergemain-merge --protocol 5 --head-branch <head-branch> --base-head <base-head> --main <main-head> <PR>
mergepr mergemain-restore --protocol 5 --head-branch <head-branch> --base-head <base-head> --main <main-head> <PR>
mergepr mergemain-push --protocol 5 --base-head <base-head> --main <main-head> <PR>
```

PR の番号は 10 進の数字だけ 9 桁までで、先頭に `0` を付けない。形の違う番号は、何も読まずに `premise` の停止として出力する。

**出力.** どのサブコマンドも、標準出力に 1 行 1 項目の `key: value` を書く。1 行目は `status: ok` か `status: stop` である。`status: stop` のときは続けて `reason:` と `restore:` を書き、`detail:` に合わなかったことを書く。

| 項目 | 内容 |
|---|---|
| `reason` | `premise`・`nothing_to_take_in`・`out_of_scope`・`push_rejected`・`push_unknown`・`other_changes`・`unknown` のどれか。`/mergemain` はこれを [02_architecture.md](../../tasks/0115_chief_conflict_resolution/02_architecture.md) の 4.1 節の表で理由の種類に写す |
| `restore` | `needed`・`not_needed`・`unknown` のどれか。`needed` のときだけ `/mergemain` は `mergemain-restore` を呼ぶ。`unknown` は戻さない |
| `base_head` | `mergemain-begin` では取り込みの基準の head。`mergemain-restore` では戻した後の HEAD（基準の head） |
| `head_branch` | PR の head ブランチ |
| `main_head` | 取り込む `main` のコミット。`mergemain-begin` は同じ値を `refs/mergemain/<PR>/main` に記録する |
| `conflict` | `<分類> <パス>`。1 パス 1 行。分類は `markdown`（エージェントが両側の変更を保って解消する）・`protocol_only`（道具が番号を変えて解消済み）・`out_of_scope`（止まる）。停止したときも、分かっているパスを書く |
| `protocol_tool` | `<道具> <新しい番号>`。1 道具 1 行。番号を変えた道具と、その値 |
| `readme_changed` | `README.md` か `README.en.md` を、取り込みが変えたか衝突したか（`true`・`false`） |
| `adr_main_changed` | `docs/dev/adr/` が merge base の後に `main` で変わったか（`true`・`false`） |
| `adr_conflict_number` | ブランチが加えた ADR の番号のうち、`main` の ADR と重なる番号。1 番号 1 行 |
| `ext_check_hint` | 取り込みで `extension/` か `README.md`・`README.en.md`・`docs/dev/guides/development.md` が変わったか（`true`・`false`）。`make ext-check` の要否の見込みで、規則を当てた後は merge コミットと基準の head の差で決め直す |
| `new_head` | `mergemain-push` が push した merge コミット。PR の新しい head |
| `detail` | 停止したときの、合わなかった値と確かめ |

パス・`head_branch`・`detail` などの値に含まれる、行を終わらせたり並べ替えたりしうる文字は、1 行で書く。改行・復帰・タブ・バックスラッシュは `\n`・`\r`・`\t`・`\\`、それ以外の制御文字（C0・DEL・C1）・行区切りと段落区切り（U+2028・U+2029）・書式文字（双方向の制御などを含む）は `\xNN`・`\uNNNN`・`\U00NNNNNN`、無効な UTF-8 のバイトは `\xNN` の形にする。値が `status:` などの項目の行を偽装することはない。

**終了コードと使い方の誤り.** `status: ok` のときは 0、`status: stop` のときは 1 で終わる。コマンド行の形の誤り（位置引数の数、知らないフラグ、`--protocol` の欠けや不一致）は、`status:` の行を書かずに使い方の誤りとして 1 で止まる。値の形の誤りは停止として出力する。位置引数の PR の番号はどのサブコマンドでも最初に読み、10 進の数字だけ 9 桁までで先頭に `0` を付けない形に合わなければ `premise` の停止にする。`-` で始まる位置引数はフラグとして読まれるため、使い方の誤りになる。`--base-head` と `--main`（40 桁の小文字の 16 進数のコミット）と `--head-branch`（ブランチ名）が形に合わないときは、`mergemain-merge` と `mergemain-push` では `premise`、`mergemain-restore` では `other_changes` の停止になる。`status:` の行がない出力は、道具の版か呼び出しの誤りとして扱う。

**保証すること.** 各サブコマンドは、次を確かめてから先へ進む。確かめが合わなければ、その理由と戻すべきかを出力して止まる。

| サブコマンド | 確かめること |
|---|---|
| `mergemain-begin` | PR が開いていて、base が `main` で、head がこのリポジトリのブランチであること。`gh` が PR を読む先が `origin` だけであること（`GH_REPO` がなく、`gh repo set-default` の記録が `origin` 以外を指さない）。作業ツリーに、追跡していないファイルを含めて変更がないこと。今のブランチが PR の head ブランチで、HEAD と、取得した `refs/remotes/origin/<ブランチ>` と、GitHub の PR の head が同じコミットであること。取り込む `main` が HEAD の祖先でないこと。head ブランチの名前に `=` がないこと（`mergemain-merge` が `branch.<ブランチ>.mergeOptions` を空にする鍵に使うため）。head ブランチの名前が有効な UTF-8 で、C1 の制御文字・書式文字・行区切り・段落区切りを含まないこと（出力でエスケープされると、`mergemain-begin` の値をそのまま渡せないため）。ブランチ・インデックス・作業ツリーのファイルは変えず、書くのは取得した 2 つの ref（`refs/mergemain/<PR>/main` と `refs/remotes/origin/<ブランチ>`）と、その取得が git に書かせる `FETCH_HEAD`・オブジェクトだけである |
| `mergemain-merge` | 引数が `refs/mergemain/<PR>/main` と一致し、HEAD が基準の head のままであること。取り込む `main` が、無視されるファイルを上書きしないこと。`$GIT_DIR/info/attributes` がなく `merge.default` が設定されておらず、両側が変えたパスと名前の変更の元と先の `merge` 属性がテキストの合わせ（指定なしか `set`）であること。`branch.<ブランチ>.mergeOptions` は空にして取り込む（中身は確かめない）。`--no-ff --no-commit` で取り込み、衝突を分類し、プロトコル番号を `main` の値 + 1 にする。ネットワークを使わない |
| `mergemain-restore` | 戻してよい 2 つの状態（取り込みの途中か、push していない merge コミット）のどれかであること。ほかの変更、無視されたファイルがふさぐパス、追跡していないファイルがあれば戻さない。`git reset --hard` だけを使い、`git clean` も `git merge --abort` も使わない。ネットワークを使わない |
| `mergemain-push` | PR を読み直して、開いていて base が `main` で head ブランチが今のブランチで、その名前に `=` がないこと。HEAD が、基準の head と取り込む `main` を親とする merge コミットで、取り込む `main` が `refs/mergemain/<PR>/main` と一致し、`origin` から取り直した `main` の祖先であること。2 つの親を自動で合わせたときの衝突がすべて対象内で、merge コミットとの違いが `.md` と、番号を変えた道具の宣言の行だけであり、その値が `main` の値 + 1 であること。追跡しているファイルに変更がないこと。`origin` のブランチが基準の head のままであること。push の URL が取得の URL と同じであること。通れば force なしで push し、失敗したときは `origin` のブランチを読み直して、通った・拒まれた・結果が分からないのどれかを決める |

取り込みのツールも、`--protocol` が合わなければ何も読まずに止まる（3 章）。読み取りの範囲と、番号を変える規則は、[02_architecture.md](../../tasks/0115_chief_conflict_resolution/02_architecture.md) の 3.8 節が定める。

## 6. ツールが保証すること・しないこと

### 6.1 保証すること

| 保証 | 仕組み |
|---|---|
| `github-actions` のチェックが通った head だけをマージする（`ci.yml` が走ったことまでは保証しない。6.2 節） | `prepare` で、`prepare` が読んだ head の GitHub Actions のチェックを待ち（head の OID を固定する。外部レビュアーのチェックは対象外）、`merge` は `--match-head-commit` でその head の OID を指定する。`prepare` の後に head へ push があると、GitHub がマージを拒否する |
| 承認したメッセージでマージする | 件名と本文はファイルから読み、そのまま `gh pr merge` に渡す |
| 準備した base にマージする | マージ直前に、base が `state.json` と同じことを確認する |
| ローカルの未マージコミットを消さない | ローカル head ブランチは、`headOID` を指しているときだけ削除する。マージされた head が `headOID` と異なるときは、ローカルのブランチに触れない |
| プロトコル番号を変えた PR は、`origin/main` の値 + 1 でしかマージしない | `prepare` は CI を待つ前に、`merge` は `gh pr merge` の直前に、`main` を取得し直してから 6.3 節の確かめを行い、食い違うか読めなければ止まる |
| 定義と版の合わない `mergepr` でマージしない | すべてのサブコマンドが `--protocol` を照合し、合わなければ何も読まず、何も書かずに止まる |
| `main` に入れる PR が、重なるタスク番号と ADR 番号を持ち込まない | `prepare` は CI を待った後に、`merge` は `gh pr merge` の直前に 6.4 節の確かめを行い、見つけたものがあるか読めなければ止まる |
| PR のコミットの訂正の行を、欠けも余分もなく、書かれたバイト列のまま squash の本文に入れる | `build-body` は承認の前に、`merge` はプロトコル番号の確かめの後に、6.5 節の訂正の確かめをコミットオブジェクトから求め直して行い、合わないか読めなければ止まる。`merge` は確かめたバイト列だけを GitHub に渡す |
| 受け付けない文字を含む訂正の行を、宣言なしに本文に入れない | 拒否した行は、`--drop-rejected` で落とすと宣言しない限り、訂正の確かめが止まる。拒否した行そのものが本文にあれば、余分な行として止まる |
| マージされた訂正の行が渡した本文と違えば、それを報告する | マージの後に squash コミットを読み、確かめたバイト列と比べる（6.5 節）。マージは取り消さない |

### 6.2 保証しないこと

前提条件（2 章）を満たさない環境での動作は保証しない。特に次の点に注意する。5.4 節の取り込みのツールはこれとは別で、次のうち作業ツリーと git の設定についての項目は、`/mergepr` のマージ（`prepare`・`merge`・`cleanup`）に当たる。

- 特殊な git 設定（hooks、`push.*` 設定など）や、`origin` 以外を向いた gh の設定には対応しない。取り込みのツールは、`$GIT_DIR/info/attributes`・`merge.default`・テキストの合わせ以外のマージの属性・`branch.<ブランチ>.mergeOptions` があれば止まるか空にして取り込む（5.4 節）。
- リモートの head ブランチは削除しない。GitHub の自動削除設定に任せる。
- PR の作業ツリーの未コミット変更は確認しない。`git switch` が衝突すれば、git 自身のエラーで止まる。取り込みのツールは、取り込みを始めるときに追跡していないファイルを含めて、push の前に追跡しているファイルの変更がないことを確かめる（5.4 節）。
- 大きすぎる PR の材料も切り詰めずにそのまま書き出す。
- プロトコル番号について、次の 4 つは受け入れた危険である（CLAUDE.md の「Protocol numbers」）。(1) マージの前は、同じ道具の番号を上げる並行するブランチが同じ番号を共有する。(2) `merge` の確かめ直しと GitHub のマージの間の数秒に、ほかの PR が同じ番号でマージされうる。(3) 番号を上げたブランチを、同じ番号の入った `main` の上へ rebase するか、その上で履歴をまとめ直すと、確かめが衝突を見落としうる。(4) 一度消した道具を同じ名前で足し直すと、番号が `1` に戻る。
- 確かめを変える PR は、その PR のブランチから入れた `mergepr` で確かめられる。確かめの実装を変える PR は、変えた後の実装で確かめることになる。
- 入れ直していない古い `mergepr` と、`main` を取り込んでいない古い定義の組み合わせ（どちらも `--protocol` を知らない）は、確かめずにマージする。
- CI の判定は、head コミットにチェックスイートを付ける `github-actions` のワークフローが `ci.yml`（トリガーは `pull_request`）だけであることを前提にする。`.github/workflows/deepseek-review.yml`（ワークフロー名は `Code Review`）は、`pull_request` と `issue_comment` のトリガーをコメントアウトしてあり、`workflow_dispatch`（手動実行）だけが有効なので、PR の CI には加わらない。ただし、人が PR のブランチを選んで手動で実行すると、その head に `github-actions` のチェックスイートが付き、失敗すれば `prepare` が止まる。逆に、`ci.yml` が起動しなかった head（base が `main` 以外の PR、base と衝突している PR）では、その手動実行のスイートだけが判定の対象になり、成功すれば CI が走っていなくても `prepare` は通る。ワークフローの増減とトリガーの変更は `internal/ghci/workflows_test.go` が検出する。
- タスク番号と ADR 番号について、次の 4 つは受け入れた危険である。(1) `merge` の確かめ直しと GitHub のマージの間の数秒に、ほかの PR が同じ番号でマージされうる。(2) `/mergepr` を通らないマージと、入れ直していない古い `mergepr` は、番号を確かめない。`docs/tasks/` の形は CI の文書のガード（`TestTaskDirectoryForms`）でも確かめるが、記録・重複・ほかのブランチの確かめは CI にない。(3) `origin` が `isseis/yt2column` 以外を向いていると、確かめは別のリポジトリを読む。(4) しきい値以下の番号は、記録の tag がなくても通す（6.4 節）。
- 訂正の行について、次のことは確かめない。(1) `--drop <番号>:disputed` と `--drop <番号>:reverted` の場合に当たるか（人が示したとおりとする）。(2) 受け付けない文字に入らない見えにくい文字（U+3164 などの埋め草の文字、異体字セレクタ、私用領域の文字、似た形の文字）。(3) 訂正の行の `#N` や `fixes #N` などの、issue を閉じるキーワード。既定のブランチに入ったコミットのメッセージのキーワードで issue が閉じるかは確かめていない。(4) `/mergepr` を通らないマージと、入れ直していない古い `mergepr` は、訂正の行を引き継がない。
- マージの後の照合で食い違いが見つかっても、マージは取り消せない。直し方（後の PR の本文に記録するなど、`main` の履歴を書き換えない方法）は利用者が選ぶ。
- 番号に触れていない PR が、`main` を取り込むときの衝突を自分の側の値で解決すると、マージのコミットの値は PR の側の親と等しく、番号を変えたものにならない。その PR をマージすると `main` の番号が下がる（既知の限界。定義の見直しは [#947](https://github.com/isseis/yt2column/issues/947) で扱う）。

### 6.3 プロトコル番号の確かめ

確かめの仕様の正本は本節である（規則の決め方の正本は CLAUDE.md の「Protocol numbers」）。

- **道具.** `--protocol` で版を照合する開発用ツールで、`internal/<名前>/` の直下の `.go` ファイル（`_test.go` を除く。ビルドの制約のあるファイルは含む）に、`const Protocol = <整数>` の 1 行で番号を置く。確かめは、道具の一覧を持たず、この行のあるパッケージを道具として木から見つける。下の階層のパッケージ（`internal/llm/claude` など）は読まない。
- **読み取り.** 行頭の空白と `const` を除いた後に `Protocol` で始まり、その後に `=`（`==`・`!=`・`<=`・`>=`・`:=` の中のものを除く）がある行を宣言の行とする。そのうち、`const Protocol = ` に `1` から `9` で始まる 9 桁までの 10 進の数字だけが続く行だけを番号として読む。先頭の `0`、区切りの `_`、型の名前、行末のコメント、const ブロック、2 つ以上の宣言の行は、読めない値になる。宣言の行がなければ、その版にその道具は「ない」。
- **読む版.** `refs/remotes/origin/main`（同じ名前のローカルのブランチと取り違えないように完全な名前で指す）、PR の head、PR のコミット（`origin/main` から辿れず head から辿れるコミット。`main` を取り込んだマージのコミットを含む）と、そのすべての親である。git は `git grep` と `git rev-list` で読み、利用者の git の設定、`git replace`、`GIT_*` の環境変数に左右されない形で呼ぶ。
- **番号を変えた道具.** マージのコミットでないコミットは、親の値と違えば変えたものとする。マージのコミットは、その値がどの親の値とも違うときだけ変えたものとする。「ない」も 1 つの値として比べる。PR の途中のコミットと親の読めない値は、ほかのどの値とも違う値として扱う。
- **判定.** 変えた道具がなければ通す。変えた道具があり、PR の base が `main` でなければ止まる。PR のコミットが定数を消し、head にない道具は確かめない。変えた道具が head になく、PR のコミットも消していなければ止まる。それ以外の変えた道具は、head の値を期待する値（`origin/main` の値 + 1。`origin/main` にないときは `1`）と比べ、1 つでも違えば止まる。`origin/main` にあって head になく、PR のコミットの中で値が動かない道具（ブランチが道具より古い場合）は、変えたものにならないので確かめない。
- **読めないときは止める.** `main` の取得の失敗、コミットや親を読めないこと、shallow なリポジトリ、`origin/main` か head の読めない値、`origin/main` に道具が 1 つもないこと、変えた道具が head で受け付ける形になく PR のコミットも消していないことは、どれも「番号を変えていない」とはせずに止まる。
- **通ったとき.** 比べた `origin/main` と head のコミット ID、`origin/main` の道具と値、番号を変えた道具を、`protocol:` の 1 行で示す（5.2 節の出力例）。確かめの結果は `state.json` に書かず、`merge` も毎回 git の木から読み直す。

### 6.4 タスク番号と ADR 番号の確かめ

PR の base が `main` のときだけ確かめる。確かめの判定は `internal/numreserve`（`CheckAdded`）にあり、読み方と上限は番号を決める `numreserve` と同じである（[numreserve_guide.md](numreserve_guide.md)）。確かめは読むだけで、ref も記録の tag も書かない。

- **PR が加える番号.** PR の head と、最新の `origin/main`（`git ls-remote` で読み、SHA を指定して取得する）の merge-base を比べ、head の `docs/tasks/` にあって merge-base にないタスクのディレクトリと、head の `docs/dev/adr/` にあって merge-base にない ADR のファイルの番号である。最新の `origin/main` と比べないのは、PR が分かれた後に `main` で名前を変えたものが、古い head に残っているだけで「加えた」と数えられないようにするためである。番号を加えない PR では、記録の tag もほかのブランチも読まずに通す。
- **形.** PR が `docs/tasks/` の下に加えた項目が、タスクのディレクトリ名の形（`NNNN_<name>`）のディレクトリでなければ止まる（`malformed`）。
- **記録.** 加えた番号がしきい値より大きく、記録の tag（`refs/tags/task-number/NNNN` か `refs/tags/adr-number/NNNN`）がなければ止まる（`unreserved`）。しきい値はタスク番号が `0103`、ADR 番号が `0051` で、この確かめを入れたときに使われていた番号の最大値である（[0100 実装計画書](../../tasks/0100_number_reservation/03_implementation_plan.md) の §7「しきい値の記録」）。それより前に作った PR は記録の tag を持たないので、しきい値以下の番号は記録を求めない。
- **重複.** 加えた番号を、最新の `origin/main` の別の名前のディレクトリかファイルが使っていれば止まる（`in-use-on-main`）。同じ名前なら同じものとみなす。PR が消す項目（merge-base にあって head にない項目）は、マージの後に残らないので数えない。PR が同じ番号のまま名前を変えたときに止まらないためである。
- **ほかのブランチ.** 加えた番号を、PR の head ブランチと `main` でない `origin` のブランチが、`origin/main` にない別の名前で持っていれば止まる（`on-other-branch`）。同じ名前なら同じタスクか ADR とみなす。マージされずに残った古いブランチでも止まる。
- **読む空間.** 記録の tag とほかのブランチは、PR が番号を加える空間の分だけを読む。もう一方の空間の記録の tag が受け入れない形でも、止まらない。最新の `origin/main` の受け入れない形の項目は読み飛ばし、止まらない（その項目を消す PR を止めないため）。
- **読めないときは止める.** `git ls-remote` と取得の失敗、merge-base を求められないこと、読む記録の tag とブランチの受け入れない形、上限の超過は、どれもマージせずに止まる（`number check: cannot check the numbers the PR adds`）。止める理由の語は numreserve と同じである（numreserve_guide.md の 2 章）。
- **出力.** 見つけたものを 1 件 1 行で、`mergepr: number check: <種類> <空間> <番号> "<PR のパス>": <使っている所>` の形で標準エラーに出し、その後に誤りの行を出して、終了コード 1 で終わる。`malformed` の行は番号を持たず、`mergepr: number check: malformed task "<PR のパス>": not a task directory` の形である。パスとブランチ名は Go の引用の形で出す。

### 6.5 訂正の行の引き継ぎ

squash の本文は、PR のコミットメッセージにある編集上の訂正の行を運ぶ。訂正の行の形と、PR の説明の訂正の段落の作り方は [requirements_process.md](../conventions/requirements_process.md) の「Recording in the PR description」が定める。本節は、`mergepr` がそれを読み、確かめる仕様の正本である。

- **訂正の行.** コミットメッセージの、1 列目が `Editorial correction: `（大文字と小文字を区別する）で始まる行。件名の行も含む。字下げした行と文の途中の語句は含まない。行の残りの形は問わない。
- **範囲と順序.** `state.json` の head から辿れて `origin/<base>` から辿れないコミットを、`git rev-list --reverse --topo-order` の順に並べ、各コミットの中では行を書かれた順に並べる。`main` から取り込んだコミットは入らない。shallow なリポジトリでは止まる。
- **読み方.** 各コミットを `git cat-file commit` で読み、最初の空行より後ろをメッセージのバイト列とする。`git log` と違い、`encoding` ヘッダーや `i18n.logOutputEncoding` による変換をしない。git は `GIT_*` の環境変数を除き、置き換えのオブジェクト（`git replace`）を無視して呼ぶ。メッセージは LF で分け、行末の CR は行の一部として残す。
- **受け付けた行と拒否した行.** バイト列として同じ行は、初めて現れた位置の 1 つにまとめる。そのうえで、受け付けない文字を含む行を拒否した行とし、残りを受け付けた行として範囲の順に 1 から番号を振る。この番号が `corrections.txt` の行番号と `--drop` の番号である。拒否した行は番号を持たず、初めて現れたコミットの ID と行番号で指す。

| 種類（報告の語） | 受け付けない文字 |
|---|---|
| `invisible` | Unicode の一般カテゴリ Cc のうちタブ（U+0009）以外（行末の CR を含む）、Cf、Zl、Zp |
| `invalid-utf8` | UTF-8 として不正なバイト列と、非文字（U+FDD0〜U+FDEF と、各面の最後の 2 つの符号位置） |
| `at` | `@` |
| `lt` | `<` |

一般カテゴリは、ビルドに使った Go の `unicode` パッケージの表で判定する。タブを含む行は受け付ける。

- **落とす指定.** 訂正の行を本文から外せるのは、次の 3 つの場合だけである。(1) `--drop <番号>:disputed`: PR のレビュアーが訂正であることに異を唱えた受け付けた行。(2) `--drop <番号>:reverted`: ブランチの中で後から戻し、head でも戻したままの受け付けた行。(3) `--drop-rejected <コミット ID>:<行番号>`: 拒否した行。(1)(2) に当たるかは確かめない。
- **訂正のブロック.** 受け付けた行のうち落とさない行を番号の順に並べ、1 行以上を落とすときは、その後ろに落とした記録の行を 1 行置いたもの。落とした記録の行は次の形で、3 つの件数を 0 でも書く。訂正の行がなければブロックは空である。

```text
Dropped editorial corrections: <a> disputed by a reviewer, <b> reverted on the branch, <c> with rejected characters
```

- **訂正の確かめ.** `build-body` と `merge` は 1〜7 を、同じコードで行う。どちらも `corrections.txt` を読み返さず、コミットオブジェクトから求め直す。
  1. 範囲の受け付けた行と拒否した行を求め直す。読めなければ止まる（`correction check: cannot read`）。
  2. 落とす指定を当てはめる。範囲の外の番号、拒否した行を指さない `--drop-rejected`、宣言のない拒否した行があれば止まる。
  3. 期待する訂正のブロックを作る。
  4. 件名に、`Editorial correction: ` か `Dropped editorial corrections: `（予約した接頭辞）で始まる行があれば止まる。
  5. 本文の、1 列目が予約した接頭辞で始まる行を書かれた順に集め、ブロックとバイト列として一致しなければ止まる。欠けた行と余分な行（順序の違う行を含む）を示す。
  6. 集めた行が本文の中で 1 つの段落をなさなければ止まる。
  7. ブロックが空でないとき、件名・空行・本文をつなげたメッセージと、そこからブロックの段落を除いたメッセージに `git interpret-trailers --parse --no-divider` を実行し、出力が違えば止まる。ブロックを置いたことで、git がトレーラーとして読む行が変わる本文を止めるためである。この git は、空の一時ディレクトリで、system・global・リポジトリの設定を読ませずに呼ぶ。
- **マージの後の照合.** `merge` は片付けの後に、片付けが読んだマージコミットについて、`origin` から base を取得し、そのメッセージの予約した接頭辞で始まる行を、確かめた件名と本文の同じ行とバイト列として比べる。本文ファイルを読み直さない。`cleanup --body-file` は、渡された本文ファイルと比べる。食い違うか、マージコミットを読めなければ `post-merge check: ` で始まる誤りを返す。片付けも止まったときは、片付けの誤り、照合の誤りの順に並べる。
- **表示形.** `mergepr` が端末に出す訂正の行（拒否した行、欠けた行、余分な行）は、全体を `"` で囲み、見えない文字と非文字を `U+XXXX`、不正なバイトを `\xNN` に置き換える。食い違いの報告ではタブも `U+0009` にする。印字できる文字は、日本語や `@`・`<` も含めてそのまま出す。元の行に `U+200B` という文字列が書かれていると見分けられないので、そのときは報告のコミットと行番号から `git cat-file commit` で元のバイト列を読む。

## 7. 止まったときの対処

`mergepr` は、問題を見つけると理由と対処を表示して止まる。止まった場合はシェルコマンドで回避せず、原因を取り除いてから再実行する。

| メッセージ（抜粋） | 段階 | 原因 | 対処 |
|---|---|---|---|
| `--protocol is missing or does not match this binary's N` | すべて | インストールした `mergepr` と、呼び出したコマンドの定義の版が違う | `mergepr` が古いなら `main` から `make install-mergepr` で入れ直す。定義が古い（ブランチが `main` を取り込んでいない）なら、`origin/main` を取り込む |
| `flag provided but not defined: -protocol` | すべて | `--protocol` を知らない古い `mergepr` に、新しい定義が `--protocol` を渡した | `main` から `make install-mergepr` で入れ直す |
| `protocol check: number is not origin/main's value plus one` | `prepare`、`merge` | 番号を変えた道具の head の値が、`origin/main` の値 + 1 でない | 下の「番号が食い違ったとき」 |
| `protocol check: cannot check protocol numbers` | `prepare`、`merge` | 確かめに要るものを読めない（表示された理由を見る） | 下の「番号を読めないとき」 |
| `number check: N finding(s) on the numbers the PR adds` | `prepare`、`merge` | PR が加える番号に、記録がない・ほかのものが使っている・形が合わないものがある（その前の `mergepr: number check:` の行を見る） | 下の「番号の確かめで止まったとき」 |
| `number check: cannot check the numbers the PR adds` | `prepare`、`merge` | 確かめに要るものを読めない（続く止める理由の語を見る） | numreserve_guide.md の 2 章の、その理由の語の対処をしてから実行し直す |
| `correction check: cannot read the correction lines of the PR's commits` | `prepare`、`build-body`、`merge` | 範囲のコミットやトレーラーを読めない（shallow なリポジトリ、ref を解決できない、git の失敗。続く理由を見る） | 下の「訂正の確かめで止まったとき」 |
| `correction check: the message does not match the PR's correction lines` | `build-body`、`merge` | 件名と本文の訂正の行がブロックと合わない、1 つの段落でない、トレーラーの読まれ方が変わる、落とす指定が行を指さない、宣言のない拒否した行がある（その前の `mergepr: correction check:` と `mergepr: correction rejected:` の行を見る。`build-body` では、版ごとに `mergepr: build-body: <版>: does not pass the correction check` の見出しの行が付く） | 下の「訂正の確かめで止まったとき」 |
| `body part: not of the accepted form` | `build-body` | 要約部・別の要約部・末尾のどれかが、`build-body` の節の部品の形でない（その前の `mergepr: body part: <部品>: <理由>` の行を見る） | 理由の語が示すとおりに部品のファイルを直し、3 つのファイルを書き直して `build-body` をやり直す |
| `cannot discard the previous preparation; nothing was prepared` | `prepare --discard-state` | 前の `state.json` を読めない、または出どころの確かめに通らない、消せない（`previous state file not found` は渡したパスが違うだけのことがある） | 前の作業ディレクトリがあるかを確かめ、あれば、先の `prepare` が表示した `state:` の状態ファイルでの `discard` か、確かめたうえでの手での削除で片付ける |
| `post-merge check: the merged commit does not carry the body's correction lines` | `merge`、`cleanup` | マージコミットの訂正の行が、渡した本文と違う、またはマージコミットを読めない | 下の「マージの後の照合で食い違ったとき」 |
| `could not remove the body file`（`note:` の行） | `merge` | `merge` が作った一時ファイルを消せなかった。マージの成否には関わらない | 示されたファイルを自分で消す |
| `invalid drop` | すべて | `--drop` か `--drop-rejected` の値の形が違う、同じ行を 2 回指している | 5.2 節の形で指定し直す |
| `PR is not open` | `prepare` | PR がクローズまたはマージ済み | 対象の PR を確認する |
| `CI checks failed` | `prepare` | `github-actions` のチェックが失敗した、head が動いた（`head-changed`）、応答が読めない（`rejected`・`limit`）、リポジトリを読めない、チェックが現れない・60 分以内に終わらない（`deadline exceeded`）。失敗したジョブの名前と URL または理由コードが続く | 失敗したジョブなら、CI を直して push し、`prepare` からやり直す。`head-changed` なら、そのまま `prepare` からやり直す。`rejected`・`limit`・リポジトリを読めない場合は、`gh auth status` と `gh repo view` を確かめてからやり直す（CI を直しても解消しない）。チェックが現れない・期限超過なら、`ci.yml` が起動したか（base が `main` か、衝突していないか）を確かめる。`github-actions` 以外のチェックの失敗は、この停止の原因ではない |
| `CI checks failed`（CodeRabbit・Sourcery AI など外部レビュアーのチェックの失敗が原因に見える） | `prepare` | 入れ直していない古い `mergepr` は、`gh pr checks` で外部レビュアーのチェックも待つ | 下の「古い `mergepr` を見分けるとき」 |
| `squash subject is not a non-empty single line` | `build-body`、`merge` | 件名ファイルが空、または複数行 | 件名ファイルを直して `build-body`（`merge` の場合は `merge`）を再実行する |
| `PR is not open: state is MERGED` | `merge` | 前回の実行で既にマージされている | 表示された `mergepr cleanup --protocol 5 --state ...` を実行する |
| `PR base changed after prepare` | `merge` | PR の base が変更された | 表示された `mergepr prepare --protocol 5 <PR>` で、`prepare` からやり直す |
| `merge PR: ...` | `merge` | head が `prepare` 後に動いた、ブランチ保護に引っかかった、など | head が動いたなら、使えなくなった準備を `mergepr discard --protocol 5 --state ...` で破棄してから `prepare` からやり直す。PR がマージ済みなら表示された `cleanup` を実行する |
| `PR is not merged` | `cleanup` | まだマージされていない | マージを確認してから再実行する |
| `switch to <base>: ...` | `cleanup` | 未コミット変更が衝突した、など | 作業ツリーを整理して `cleanup` を再実行する |
| `fast-forward <base>: ...` | `cleanup` | ローカルの base に `origin` に無いコミットがある | base のコミットを整理して `cleanup` を再実行する |
| `local head branch moved after prepare; not deleted` | `cleanup` | `prepare` 後にローカル head ブランチへコミットした | そのコミットが必要か確認し、不要ならブランチを手動で削除する |
| `PR merged a different head than prepared` | `cleanup` | `prepare` 後に head が force-push され、その head がマージされた | ローカル head ブランチに PR に含まれなかったコミットが無いか確認し、base の更新とブランチの削除を手動で行う |
| `invalid state` | `merge`、`cleanup`、`discard` | `--state` に `prepare` が書いたファイル以外を指定した | `prepare` が表示したパスを指定する |
| `state file does not name a generated work directory it lives in` | `discard` | `--state` が、`prepare` が作ったディレクトリの外へ移動・コピーされた state ファイルを指している、またはそのディレクトリ名が `mergepr-` 接頭辞を持たない | `prepare` が表示したパスを指定する。安全と分かっているなら準備したディレクトリを自分で削除する |

**古い `mergepr` を見分けるとき.** 入れ直していない `mergepr` は、`prepare` の CI の待機が `gh pr checks --watch --fail-fast` のままで、外部レビュアーのチェックの失敗でも止まる。インストールした `mergepr` が、CI の待機を `github-actions` に限る変更を含むかは、次の 2 つで確かめる。`mergepr` のビルドは git の情報を埋め込んでいる。

```sh
go version -m "$(command -v mergepr)" | grep -E 'vcs\.(revision|modified)'
git log -1 --no-show-signature --format=%H -S'func (t *Tool) waitChecks' -- internal/mergepr/ci.go
git merge-base --is-ancestor <2 つ目に出たコミット> <1 つ目の vcs.revision の値> && echo up-to-date
```

`up-to-date` が出ないとき、または 1 つ目が `vcs.modified=true` を示したとき（コミットしていない変更を含んだビルド）は、必ず入れ直す（古い場合のほか、ローカルの clone にそのコミットがない場合、PR のブランチから入れた場合も、同じ扱いにする）。つまり、`main` を最新にしてから `make install-mergepr` で入れ直す。1 つ目で `vcs.revision` が出ないとき（git の情報なしでビルドしたとき）も、入れ直す。この確かめは `Protocol` の照合とは別である。この変更は CLI の引数・出力・終了コードを変えないので `Protocol` は上げておらず、古い `mergepr` でも `--protocol` は通る。

**訂正の確かめで止まったとき.** マージしていない。`cannot read` のときは、理由を取り除いてから実行し直す（shallow なリポジトリなら `git fetch --unshallow`）。`prepare` で止まったときは何も作っていないので、`prepare` をやり直す。`build-body` で止まったときは準備がそのまま使えるので、原因を取り除いてから、3 つのファイルを書き直して同じ呼び出しをやり直す。`merge` で止まったときは、もう一度だけ同じ `merge` を実行し、また止まれば準備を捨てて報告する。食い違いのときは、`mergepr: correction check:` の各行が直す所を示す。`build-body` の食い違いなら、要約部か末尾か件名を直して `build-body` をやり直す。`merge` で止まったなら、表示された `discard` で準備を捨て、本文か落とす指定を直して、承認を聞き直す。拒否した行の宣言がないときは、その行を `--drop-rejected` で落とすか、ブランチでコミットのメッセージを書き直して `prepare` からやり直す。`/runpr` の PRE_MERGE の commit と push の後に `merge` で止まったときは、その commit はブランチに残る。

**マージの後の照合で食い違ったとき.** PR はマージ済みなので、準備を捨てず、マージをやり直さない。誤りの前の `mergepr: post-merge check:` の行が、渡した本文にあってマージコミットにない行（`missing:`）と、その逆（`extra:`）を示す。マージは取り消せないので、`git cat-file commit <マージコミット>` で実際の行を確かめ、`main` の履歴を書き換えない直し方（後の PR の本文に記録するなど）を選ぶ。マージコミットを読めなかったとき（`could not read the merged commit`）は、片付けが終わっていれば作業ディレクトリはもうないので、`cleanup` では照合をやり直せない。`origin` に届くようになってから、`git fetch origin <base>` の後に `git cat-file commit <マージコミット>` で、`Editorial correction: ` と `Dropped editorial corrections: ` で始まる行を、承認した本文の同じ行と手で比べる。片付けも止まっていて照合で食い違ったときは、片付けを `cleanup --body-file` でやり直すと照合も繰り返されて同じ誤りで終わる。表示された誤りが `post-merge check:` だけなら片付けは終わっていて、作業ディレクトリはもうないので、`cleanup` をさらにやり直さない。

`merge` の確かめ直しで止まったときは、マージしていない。`origin/main` の取得に失敗したとき（`could not fetch origin/main`）は、準備はそのまま使えるので、`origin` に届くようになってから同じ `merge` を実行し直す。それ以外で止まったときは、表示された `mergepr discard --protocol 5 --state ...` で準備を捨ててから直す。

**番号が食い違ったとき.** 誤りの文は、食い違った道具ごとに、`origin/main` の値、head の値、期待する値と、番号を変えたコミットを示す。そのコミットがこの PR 自身のものか、ほかのブランチから来たものかを見て、直し方を選ぶ。

1. PR のブランチに `origin/main` をマージで取り込む（rebase しない）。
2. その道具の `Protocol` を期待する値にする。
3. コマンドの定義と手引きに書いた番号（`--protocol` の値を含む）を同じ値にする。
4. commit して push する。
5. 利用者が、その PR のブランチで、その道具を `make install-<道具>` で入れ直す。
6. マージをやり直す。`/runpr` から使ったときは `/runpr` を、単独のときは `/mergepr` を実行し直す。

head の値が `origin/main` の値と同じ道具があるとき（上げた番号が `main` の取り込みで吸収された場合と、上げてから元に戻した場合）は、`origin/main` の上で PR の履歴をまとめ直し、番号を変えたコミットを残さないことも直し方になる。まとめ直してよいのは、この PR 自身の変更が道具の約束を変えないとき（番号を変えたコミットがほかのブランチから来たか、上げてから元に戻したとき）に限る。そうでなければ、まとめ直しは衝突を隠すので、上の手順だけが直し方である。

**番号を読めないとき.** 表示された理由に応じて直す。shallow なリポジトリなら `git fetch --unshallow` を実行する。`main` の取得に失敗したなら、ネットワークと `origin` を確かめてから、止まったサブコマンド（`prepare` か `merge`）を同じ引数で実行し直す。読めない宣言の行なら、表示されたファイルの行を `const Protocol = <整数>` の形に直す。PR の base が `main` でないなら、番号を変えるコミットは `main` を base にした PR でマージする。

**番号の確かめで止まったとき.** `merge` で止まったときは、マージしていない。確かめに要るものを読めず、止める理由が `network-or-github` のときは、準備はそのまま使えるので、`origin` に届くようになってから同じ `merge` を実行し直す。それ以外は、準備を `mergepr discard --protocol 5 --state ...` で捨ててから、見つけたものの種類ごとに直す。

- **ADR 番号（`unreserved`・`in-use-on-main`・`on-other-branch`）.** PR のブランチの作業ツリーで `numreserve adr` を実行して新しい番号を決め、[adr.md](../conventions/adr.md) の「Taking in `main`」の手順 2 と同じ形で付け替える。commit して push し、マージをやり直す。
- **タスク番号（`unreserved`・`in-use-on-main`・`on-other-branch`）.** 番号はブランチ名にも入り、`chief` はブランチ名とディレクトリ名が一致することを求める。開いている PR の head ブランチの名前は変えられないので、`numreserve task` で新しい番号を決め、新しいブランチと PR で作り直す。止まった PR は閉じる。`/runpr` がマージの直前に積んだ記録の commit（文書の `approved` など）は、マージされない PR に残り、作り直した PR には引き継がれない。作り直した PR で `/runpr` を実行し、承認を記録し直す。
- **仕組みより前に作った PR の `unreserved`.** 番号がしきい値より大きいが、この仕組みより前に作った PR で、ほかに使っている所がないと確かめられたときは、利用者の承認のもとで、その番号の記録の tag を手で作ってもよい（CLAUDE.md の「Tool Execution Safety」の、承認を要る操作）。
- **`on-other-branch` のブランチが古い.** マージされずに残った古いブランチが同じ番号を持つときは、そのブランチを消すかどうかを利用者が決める。消せば、マージをやり直せる。
- **`malformed`.** PR が `docs/tasks/` の下に加えた項目を、タスクのディレクトリ（`NNNN_<name>`）にするか取り除いて push し、マージをやり直す。

**`main` に読めない値が入ったとき.** `origin/main` の番号が読めないと、それを直す PR を含め、すべての PR の `mergepr` が止まる。この場合に限り、次の手順で直す PR をマージしてよい。直す PR は、読めない宣言の行を受け付ける形に直す変更だけを含むこと。`origin/main` の各道具の番号と、PR の head の番号を `git grep -n -F Protocol <commit> -- ':(glob)internal/*/*.go' ':(glob,exclude)internal/*/*_test.go'` で手で確かめ、番号を変えた道具が `origin/main` の値 + 1 であるか、番号を変えていないことを確かめる。そのうえで、`gh pr merge <PR> --squash --match-head-commit <headOID>` でマージし、マージの後に `/mergepr` が通ることを確かめる。

`merge` は取り消せない段階である。その後に止まっても、マージ自体は完了していることがある。GitHub で PR の状態を確認し、マージ済みなら `cleanup` で片付けを再開する。`state.json` はチェックアウト内の作業ディレクトリ（本体のチェックアウトでは `.git/mergepr-*`、worktree では `mergepr-*`）にあるため、片付けが終わるまで削除しない。片付けが成功すると、ツールがディレクトリを削除する。使えなくなった準備（head がマージ前に動いた場合など）は、チェックアウト内に残さず `discard` で削除する。

## 8. ツールを変更する場合

- 実装は `internal/mergepr`、CLI は `cmd/mergepr` にある。外部コマンドは `Runner` インターフェース（定義は `internal/cmdrunner`。`mergepr.Runner` はその別名）越しに呼び出す。テストでは、期待するコマンド列を順に再生する `fakeRunner`（`internal/mergepr/test_helpers.go`）を使い、`git` や `gh` を実行しない。`Prepare` の CI の待機は専用の `ci` の `Runner` と `ghci.WaitOptions` を持ち、テストは `gh repo view` と GraphQL の応答を返す `fakeCI`（同じ `test_helpers.go`）と、待ち時間を省く `Sleep` を差し込む。`Prepare`・`Merge` のテストは、プロトコル番号の確かめとタスク番号・ADR 番号の確かめ（`mergepr.NumberChecker`）と訂正の行の読み取り（`correctionSource`）を差し替えて、呼ぶ位置と渡す値を確かめる。訂正の行の読み取りとトレーラーの読み取りは、一時ディレクトリの実際の git のリポジトリで試す（`internal/mergepr/corrections_test.go`）。`cmd/mergepr` は、`main` だけが本番の確かめ（`numreserve.New`）を渡す。
- プロトコル番号の確かめ（6.3 節）は、一時ディレクトリに実際の git のリポジトリを作り、履歴を組んで試す（`internal/mergepr/protocolcheck_test.go`）。宣言の行を持つ Go のソースは `_test.go` の中だけで組み立てる。`internal/mergepr` の `_test.go` 以外のファイル（`test_helpers.go` など）に `const Protocol = …` の行をもう 1 つ書くと、確かめは `mergepr` の番号を読めない値として止まる。
- 引数・出力・終了コードの契約を変えたら、`internal/mergepr` の `Protocol` を上げ、コマンドの定義と本書の `--protocol` も合わせて更新する。番号の決め方は CLAUDE.md の「Protocol numbers」に従う。
- 6.1 節の保証を変更する場合は、対応する実装を壊してテストが失敗することを確認し、そのことをコミットメッセージに書く（CLAUDE.md の「Testing Strategy」）。
- 手順や前提を変更したら、本書と `.claude/commands/mergepr.md` を合わせて更新する。
