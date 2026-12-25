# chief のテストデータ

`internal/chief` のテストが読む、実物から採ったサンプルである。タスク 0088 の PR-1（実装計画書のステップ 1-2〜1-4）で採った。リポジトリに置く実データの規則は [security.md](../../../docs/dev/security.md) §7 と [ADR-0032](../../../docs/dev/adr/0032-testdata-license.md) にある。

## 採った日と版

-   採った日: 2026-11-12
-   Herdr 0.9.1、Claude Code 2.1.322、OpenCode v2.2.6、gh 2.96.0
-   OpenCode のモデル: `DeepSeek V4.1 Flash 1017`（提供元 `OpenCode Go`）。Claude Code のモデル: Opus 5.5（`/model` で Sonnet 5.5 に切り替えたものを含む）

エージェントの版が上がって画面の形が変わったときは、同じ手順で採り直す。上の版で採った Claude Code の選択式の問いのサンプル（`claude-question-*.ansi` と `claude-merge-question.ansi`）は、下の「Claude Code 2.1.357 の問いの画面」で採り直して置き換えた。

## 採り方

-   **採取用の workspace。** 人が Herdr に使い捨ての workspace を用意し、Claude Code と OpenCode の pane を 1 つずつ起動した。エージェント（PR-1 の `/runplan` のセッション）が、その pane にだけ `herdr agent prompt` で頼んで状態を作り、`herdr agent send-keys` でキー入力を確かめた。今はリポジトリの `.claude/settings.json` がこの 2 つを拒む（[chief_guide.md](../../../docs/dev/guides/chief_guide.md) §6）。拒否は許可の設定より強いので、採り直すときは、人が採取用の pane で入力し、エージェントは画面を読む `herdr agent read`（拒まれない）だけを使う。
-   **画面。** `herdr agent read <pane> --format ansi` で読んだ。エージェントが `blocked` の間は `--source recent` を Herdr が拒むので、`--source visible --lines 200` で読んだ（pane に見えている行だけになる）。それ以外は `--source recent --lines 200` で読んだ。
-   **マージの確認。** 採った日には、どのタスクの workspace にも `/runpr` のマージの質問が出ていなかった。採取用の pane に、`.claude/commands/runpr.md` の step 4 の item 3 と同じ問いの文・選択肢の名前と説明・要約の行の形で問いを出させて採った。問いの部品の形は本物の `/runpr` と同じだが、要約の値（PR #123 など）は作ったものである。
-   **報告。** `claude-command-report.ansi` と `opencode-runpr-report.txt` は、実際のタスクの workspace に残っていた報告を、読み取りだけで採った。`opencode-runpr-report.txt` は、ANSI の形で採る前に pane が空にされたので、テキストの形だけである。
-   **Herdr の出力。** `herdr agent get`・`herdr agent list`・`herdr workspace list` の出力である。
-   **Claude Code の transcript。** `/clear` の後の新しいセッションで `/model sonnet` と `/model opus` を送った後の transcript のファイル（`~/.claude/projects/<作業ディレクトリから作った名前>/<セッション ID>.jsonl`）の写しである。
-   **gh の出力。** このリポジトリの PR について、`gh pr list`・`gh pr view`・`gh pr checks` を `--json` で走らせた出力である。`exits.txt` に各コマンドの終了コードがあり、`*.stderr` は空でなかった標準エラーである。

## 後から採ったもの

-   **OpenCode のバックグラウンドのシェル（2026-12-08、OpenCode v2.4.3、Herdr 0.9.1）。** タスク 0149 の PR-6 で、依頼の終わりの判定のために採った。人が使い捨ての workspace の OpenCode の pane で、`sleep 180` をバックグラウンドで実行して終わりを待たずに応答を終えるよう頼んだ。エージェントは `herdr agent list` と `herdr agent read <pane> --format ansi --source recent --lines 200` だけで、応答を終えた直後と、シェルが終わって OpenCode が通知に応答した後を読んだ。Herdr の状態は、前者で `idle`、後者で `done` だった。
-   **OpenCode 2.4.3 の空の入力欄（2026-12-09、OpenCode v2.4.3、Herdr 0.9.1）。** タスク 0157 の実装の PR（#1377）で、案内文の色の集合を確かめるために採った。人が、このタスクの worktree を開いた使い捨ての workspace に OpenCode v2.4.3 の pane を起動して `/new` を打ち、案内文が出ている入力待ちにした。`/new` の直後の画面だけを採り、作業の画面は混ぜていない。エージェントは `herdr agent read <pane> --format ansi --source recent --lines 200` だけで読んだ。読む前に、入力欄の行が案内文の形（`Ask anything… "..."`）に合い、見える文字がすべて `38;2;128;128;128` で描かれていることを確かめた。採った人を特定できる値は、上の「置き換えたもの」の表の規則で置き換えた。パスの行は `…` で切れているので、切れたログイン名の断片も、置き換え後のログイン名 `owner` の断片（`ow`）に置き換えた。

-   **Claude Code 2.1.357 の問いの画面（2026-12-23、Claude Code 2.1.357、Herdr 0.9.1、モデル Haiku 5.5、pane の幅 86 桁）。** タスク 0173 で、今の版の問いの画面の形を読むために採った。人が使い捨ての worktree（`issue-1477-sampling`）を開いた workspace の Claude Code の pane で、依頼の文を打ち、矢印と Enter と Esc で操作した。エージェントは `herdr agent read <pane> --format ansi --source visible --lines 200` で読むだけである。権限の確認だけは、Shift+Tab で確認を出すモードにしてから採った。
    -   **採った画面。** 1 つを選ぶ問い（`Which fruit do you prefer?`、選択肢 Apple・Banana・Cherry）の選択の位置が 1 と 3 の画面、複数を選ぶ問い（`Which colors do you like?`、Red・Green・Blue）、2 つの問いのタブ（`Which fruit?` と `Which drink?`）の 1 つめ・2 つめ・1 つめに戻った画面・確かめのページ、`.claude/commands/runpr.md` の step 4 の item 3 と同じ問いと要約の行を出させたマージの質問、86 桁を超える問いの文、86 桁を超える名前と説明の選択肢、説明が空文字の選択肢だけの問い、権限の確認（`touch /tmp/chief-sample-permission-check`）である。
    -   **置き換え。** 画面の上部は `~/.herdr/worktrees/...` で始まるパスで、下の表の対象になる値はなかったので、何も置き換えていない。

## 置き換えたもの

採った人を特定できる値を、コミットする前に次のとおり置き換えた。置き換えの後に、ホームのパスと利用者名が残っていないことを確かめた。

| 元の値 | 置き換えた値 |
|---|---|
| 利用者の GitHub のメールアドレス（`<番号>+<ログイン名>@users.noreply.github.com`） | `1+owner@users.noreply.github.com` |
| 利用者の GitHub のノード ID | `U_OWNER` |
| 利用者の氏名 | `Owner Name` |
| ホームのパス `/Users/<利用者名>`（transcript のディレクトリ名の `-Users-<利用者名>-` を含む） | `/Users/user`（`-Users-user-`） |
| GitHub のログイン名 | `owner` |
| そのほかの利用者名 | `user` |
| セッション ID などの UUID | `00000000-0000-4000-8000-<12 桁の通し番号>`。同じ値は同じ値に置き換えた |

置き換えた文字列は元より短いことがあるので、画面の行の幅は元と同じとは限らない。

## ファイル

### `screens/`

画面のサンプルで、`.ansi` は端末の色と属性の制御を含む。pre-commit の空白のフックと git の改行の変換から外している（`.pre-commit-config.yaml`・`.gitattributes`）。

| ファイル | 画面 |
|---|---|
| `claude-idle.ansi` | Claude Code の入力待ち。入力欄に薄い字（`ESC[2m`）の案内文がある |
| `claude-question-single.ansi` | 1 つを選ぶ問い。見出しは `Ask · Fruit`、下端は `↑/↓ to navigate · enter to select · esc to cancel`、選択の位置は 1 |
| `claude-question-single-cursor.ansi` | 同じ問いで、選択の位置を矢印で 3 に動かしたもの |
| `claude-question-multi.ansi` | 複数を選ぶ問い（`[ ]` の印と、自分で書く答えの次の `Submit` の行） |
| `claude-question-tabs.ansi` | 2 つの問い（タブ）の 1 つめ。2 つめの問いは画面にない |
| `claude-question-tabs-second.ansi` | 1 つめに答えた後の 2 つめ |
| `claude-question-tabs-review.ansi` | 両方に答えた後の確かめ（答えの一覧と `Submit answers`・`Cancel`） |
| `claude-question-tabs-back.ansi` | 2 つめから 1 つめに戻った画面。選んだ選択肢の名前の後に `✔` が付く |
| `claude-question-wrapped-text.ansi` | 折り返して 3 行になった問いの文。各行の前に縦線（`│ `）がある。1 行の問いの文には縦線がない |
| `claude-question-wrapped-option.ansi` | 名前と説明が折り返した選択肢。名前の続きの行は説明と同じ字下げになる |
| `claude-question-no-description.ansi` | 説明のない選択肢だけの 1 つを選ぶ問い |
| `claude-permission-current.ansi` | 権限の確認（2.1.357）。下端は `tab to amend · esc to cancel` |
| `claude-permission.ansi` | 権限の確認（`Bash command`、`Do you want to proceed?`） |
| `claude-permission-warning.ansi` | 権限の確認。折り返したコマンドの行に `│` が付き、`Do you want to proceed?` の前に警告の行と空行がある。タスク 0088 の PR-7 の実地の確かめで、2026-11-15 に Claude Code 2.1.325 の画面から採った |
| `claude-permission-wrapped.ansi` | 権限の確認。選択肢 2 のラベルが pane の幅を超え、ラベルの開始の桁に字下げした行に折り返している。タスク 0088 の PR-7 の実地の確かめで、2026-11-15 に Claude Code 2.1.322 の画面から採った |
| `claude-input-left.ansi` | 入力欄に送っていない文字が残っている |
| `claude-working.ansi` | 実行中 |
| `claude-after-clear.ansi` | `/clear` の後 |
| `claude-titled-rule.ansi` | `/clear` の後の入力待ち。入力欄の上の罫線に、セッションの名前（`Plan 0091 phase group`）が入っている。タスク 0088 の PR-7 の後、2026-11-16 に Claude Code 2.1.325 の画面から、読み取りだけで採った |
| `claude-started.ansi` | `herdr agent start` で起動した直後の Claude Code の入力待ち。まだ何も入力していない。下の「タスク 0092 の実地の確かめ」のとおり採った |
| `claude-after-model.ansi` | `/model sonnet` の後 |
| `claude-merge-question.ansi` | マージの確認（上の「マージの確認」のとおり再現したもの） |
| `claude-command-report.ansi` | PR に関わるコマンドの最後の報告。今は、入力欄の判定のテストと、画面にだけ報告がある pane のテストが使う。chief は Claude Code の pane の報告を画面から読まない（タスク 0095） |
| `claude-command-report-recap.ansi` | PR に関わるコマンドの最後の報告。実行の終わりの行と入力欄の間に、しばらく操作がなかった後の `※ recap:` の要約がある。タスク 0088 の PR-7 の実地の確かめで、2026-11-16 に Claude Code 2.1.325 の画面から、読み取りだけで採った。今は、入力欄の判定のテストが使う |
| `opencode-question-single.ansi` | 1 つを選ぶ問い。選択の位置は 1（色だけで示される） |
| `opencode-question-single-cursor.ansi` | 同じ問いで、選択の位置を 3 に動かしたもの |
| `opencode-question-multi.ansi` | 複数を選ぶ問い |
| `opencode-question-tabs.ansi` | 2 つの問い（タブ）の 1 つめ |
| `opencode-question-tabs-second.ansi` | 1 つめに答えた後の 2 つめ |
| `opencode-question-tabs-review.ansi` | 両方に答えた後の確かめ |
| `opencode-input-left.ansi` | 入力欄に送っていない文字が残っている |
| `opencode-done.ansi` | 応答を終えた後の入力待ち（入力欄は空で、案内文がない） |
| `opencode-after-new.ansi` | `/new` の後。灰色の案内文がある |
| `opencode-after-new-v2.4.3.ansi` | `/new` の後の入力待ち。灰色の案内文（`38;2;128;128;128`）がある |
| `opencode-model-no-effort.ansi` | 推論の強さを持たないモデル（DeepSeek V4 Pro）の入力待ち。状態の行の区切り ` · ` が 1 つだけ。タスク 0088 の PR-7 の実地の確かめで、2026-11-15 に OpenCode v2.2.6 の画面から採った |
| `opencode-merge-question.ansi` | マージの確認（上の「マージの確認」のとおり再現したもの） |
| `opencode-runpr-report.txt` | `/runpr` の最後の報告（テキストだけ） |
| `opencode-background-shell.ansi` | バックグラウンドのシェルが動いたまま応答を終えた入力待ち。入力欄の下のパスの行に `↓ 1 shell · ` がある（上の「後から採ったもの」） |
| `opencode-background-ended.ansi` | 同じ pane で、シェルが終わり、OpenCode が通知に応答した後の入力待ち。パスの行にシェルの数がない |

次のものは採れなかった。OpenCode の権限の確認は、採取に使った OpenCode の設定がどの操作も許していたためである。OpenCode で PR を作ったコマンドの報告は、その画面がどの pane にも残っていなかったためである。Claude Code の `/runpr` の報告は、画面では採らず、transcript のサンプル（下の「報告の transcript」）で採った。Claude Code のモデルの行と `/new` の後の画面は、chief が使わない（Claude Code は transcript と `agent_session` で確かめる）。自由に書く答えだけを求める問いには、どちらのエージェントにも専用の画面がない。エージェントが文で尋ねて止まると、入力欄の画面（`*-done.ansi` などと同じ形）になり、質問とは読まない。選択式の問いの「Type something else」（Claude Code）と「Type your own answer」（OpenCode）は、自分で書く答えに移る選択肢として、中継できる選択肢から除く。

### `herdr/`・`transcript/`・`gh/`

| ファイル | 中身 |
|---|---|
| `herdr/agent-get-*.json` | `herdr agent get` の出力（`blocked`・`idle`・`done` の各状態） |
| `herdr/agent-list.json`・`herdr/workspace-list.json` | `herdr agent list`・`herdr workspace list` の出力 |
| `transcript/claude-clear-model.jsonl` | Claude Code の transcript |
| `transcript/claude-queued-input.jsonl` | Claude Code がエージェントの作業中に届いた入力を記録する行（人の文、ほかのエージェントからの報告、タスクの通知）。下の「人の入力の transcript」のとおり採った |
| `transcript/claude-running-command.jsonl` | コマンド（`/runplan 0060`）が走っている途中の Claude Code の transcript。コマンドの行の後に、メタの行、ツールの呼び出しと結果、キューに積まれた task-notification、使用量の上限が解けた後の続行の入力（`origin` の `kind` が `auto-continuation`）があり、最後は結果が返っていないツールの呼び出しである。下の「実行中のセッションの transcript」のとおり採った |
| `transcript/claude-running-after-answer.jsonl` | コマンド（`/runplan 0093`）が走っている途中に、`AskUserQuestion` の問いに答えた後の transcript。答えは `origin` を持たない `tool_result` の行になる（人の入力の行にならない）。下の「実行中のセッションの transcript」のとおり採った |
| `transcript/claude-human-input.jsonl` | Claude Code の transcript の、人の入力とそれ以外の行。下の「人の入力の transcript」のとおり採った |
| `transcript/claude-runpr-report.jsonl` | Claude Code で走らせた `/runpr` の実行の終わり。PR の記録（`pr-link` の行）と、`NEXT: なし（…）` の行を含む最後の報告がある。下の「報告の transcript」のとおり採った |
| `transcript/claude-command-report.jsonl` | PR を作ったコマンド（`/mkplan`）の実行の終わり。PR を作った後の PR の記録、画面より長い報告、人の入力（`continue`）、その後の短い最後の報告、recap（`subtype` が `away_summary` の `system` の行）がある |
| `transcript/claude-recap-notification.jsonl` | 終わった応答の後の recap と、task-notification に応えて終わった応答。キューに積まれた task-notification の行を含む |
| `transcript/claude-synthetic.jsonl` | 終わった応答、人の入力、PR の記録、合成の応答（`message.model` が `<synthetic>`）、人の入力の順の行 |
| `transcript/claude-compact.jsonl` | 終わった応答、recap、PR の記録、compact の境目と要約（`isCompactSummary` が true の `user` の行）、その後の `attachment` の行 |
| `transcript/claude-auto-continuation.jsonl` | 思考と本文の 2 行に分かれた終わった応答の後の、origin の種類が `auto-continuation` の行と、続く応答 |
| `gh/pr-list-*.json` | `gh pr list --head <ブランチ> --json number,state,headRefName,title,url`（`pr-list-open-1144.json` は下の「タスク 0115 の実物の PR の確かめ」） |
| `gh/pr-view-*.json` | `gh pr view <番号> --json state,number,title,url,headRefName,headRefOid,additions,deletions,changedFiles,commits,files,body,reviews` |
| `gh/pr-checks-*.json` | `gh pr checks <番号> --json name,state,bucket,workflow` |
| `gh/exits.txt`・`gh/pr-view-missing.stderr` | 各コマンドの終了コードと、ない PR を読んだときの標準エラー |

CI のジョブのない PR は、採った時点のこのリポジトリになかったので採っていない。

### タスク 0092 の実地の確かめ

タスク 0092 の PR-1（実装計画書のステップ 1-2〜1-4）で、2026-11-17 に採った。版は Herdr 0.9.1、Claude Code 2.1.326、OpenCode v2.2.6、gh 2.96.0、git 2.50.1 である。

-   **採り方。** `/runplan` のセッションが、使い捨ての worktree（`~/.herdr/worktrees/yt2column/probe-0092`）を `origin/main` で detached に作り、それを開いた workspace（`probe-0092`）とタブを `herdr workspace create`・`herdr tab rename`・`herdr tab create` で作った。`.claude/settings.json` が拒む `herdr agent start` と `herdr workspace close` は、人がその workspace の外のシェルで打ち、標準出力・標準エラー・終了コードを保存した。エラーの応答は、名前の重なり、エージェントのいる pane への起動、`--timeout 3001` の時間切れ、存在しない workspace を閉じることで起こした。`pane-process-info-busy.json` は、人がシェルの pane で `sleep 600` を走らせている間に読んだ。確かめた後、workspace は閉じ、worktree は消した。`herdr/pane-list-agents.json` だけは、確かめ用の workspace でエージェントを起動した後の `herdr pane list` を採っていなかったので、`/runplan` のセッション自身のタスクの workspace（シェル、OpenCode、Claude Code の pane を 1 つずつ持つ）で、読み取りだけで採った。
-   **起動したばかりの Claude Code。** 新しい worktree でも、Claude Code はフォルダの信頼を問う画面を出さなかったので、その画面は採っていない。
-   **gh の応答。** chief の worktree で、`gh api graphql` の `issueOrPullRequest` の問い合わせ（タスク 0092 の設計書 3.3.1 の形。変数は `-F owner={owner} -F repo={repo} -F n=<番号>`）を走らせた出力である。閉じた issue #838、開いた issue #839、PR #897、存在しない #999999 を読んだ。PR-1 は、ラベルを足す前の問い合わせで採った。PR-2（実装計画書のステップ 2-5。決定 15）で、2026-11-17 に、`issue` の部分に `labels(first: 100) { totalCount nodes { name } }` を足した問い合わせ（`internal/chief/issue.go` の `issueQuery` と同じ文字列）で、上の 4 つを採り直し、ラベル `draft` が付いた開いた issue #932 を足した。PR #897 と存在しない #999999 の応答は、問い合わせの `issue` の部分に関わらないので、前と同じだった。
-   **git の出力。** 一時的なリポジトリに、detached の worktree、ブランチの worktree、理由のあるものとないものの 2 つの固定した（`locked`）worktree、ディレクトリを消して登録だけを残した worktree を作り、`git worktree list --porcelain` を走らせた出力である。リポジトリのパスは `/Users/user/src/repo` に置き換えた。`herdr/`・`gh/`・`git/` のファイルは、コマンドが書いたバイトのまま置き、pre-commit の空白と末尾の改行のフックから外している（`.pre-commit-config.yaml`）。git が最後に書く空行も、gh の出力の末尾に改行がないことも、そのままである。
-   **置き換え。** 上の「置き換えたもの」の表の規則に加えて、issue の題名の中身を英語の文（`Sample title of a closed issue` など）に置き換えた。題名の置き換えは機械では確かめられないので、レビューで確かめる。UUID の通し番号は `101` から使った。

| ファイル | 中身 |
|---|---|
| `herdr/workspace-create.json`・`herdr/tab-create.json`・`herdr/tab-rename.json` | `herdr workspace create --cwd <パス> --label probe-0092 --no-focus`、`herdr tab create --workspace <ID> --cwd <パス> --label opencode --no-focus`、`herdr tab rename <タブ> cmd` の出力 |
| `herdr/agent-start-claude.json`・`herdr/agent-start-opencode.json` | `herdr agent start <名前> --kind <種類> --pane <ID> --timeout 60000` の成功の出力。起動にかかった時間は、どちらも約 4 秒だった |
| `herdr/agent-get-claude-started.json` | 起動した直後の Claude Code の `herdr agent get` の出力 |
| `herdr/pane-list-shells.json`・`herdr/pane-list-agents.json` | `herdr pane list --workspace <ID>` の出力。前者は確かめ用の workspace のシェルだけの 3 つの pane、後者は `/runplan` のセッションのタスクの workspace のシェルと OpenCode と Claude Code の pane |
| `herdr/pane-process-info-shell.json`・`herdr/pane-process-info-busy.json` | `herdr pane process-info --pane <ID>` の出力。前者は前面がシェルだけ、後者は前面で `sleep` が動いている |
| `herdr/workspace-close.json` | `herdr workspace close <ID>` の出力 |
| `herdr/*.stderr` | エラーの応答（標準エラー）。`agent-start-name-taken`・`agent-start-pane-busy`・`agent-start-timeout`・`workspace-close-not-found` |
| `herdr/exits.txt` | `herdr/` の各ファイルを出したコマンドの終了コード |
| `gh/issue-*.json`・`gh/issue-missing.stderr` | `issueOrPullRequest` の応答（ラベルを足した問い合わせ。`issue-draft-932.json` はラベル `draft` が付いた開いた issue）と、存在しない番号の標準エラー。終了コードは `gh/exits.txt` にある |
| `requirements/*.md` | 要件定義書の `対応 issue: ` の行の読み方を確かめるための、小さな要件定義書。実際の文書の形（見出し、状態の表、概要）に、行の書き方のひとつずつ（`（` の中のリンク、リンクでない番号、形の合わないリンク、壊れたリンク、2 つの行、コードのフェンスの中、行頭でない行、同じ issue を挙げる 2 つの文書など）を置いた。実際の文書から採ったものではなく、書いたものである |
| `git/worktree-list-porcelain.txt` | `git worktree list --porcelain` の出力 |

### タスク 0102 の表の材料

タスク 0102 の PR-1（実装計画書のステップ 1-2）で、2026-11-19 に採った。版は Herdr 0.9.1、Claude Code 2.1.328 である。

-   **採り方。** `/runplan` のセッションが、自分の pane（`w27:p3`）で、読み取りのコマンドだけで採った。`pane-layout.json` は、ステップ 1-1 の実物の確かめの後に人が分割を閉じたタブの配置で、`splits` が空、`panes` が 1 つである。`pane-layout-split.json` は、人がそのタブを左右に分割し直した後の配置で、`splits` が 1 つ、`panes` が 2 つ（chief の代わりの `w27:p3` と、もう 1 つの pane）である。どちらも拡大（zoom）していない。
-   **置き換え。** 採った人を特定できる値はなかったので、何も置き換えていない。タブのラベルは `chief`・`claude`・`cmd`・`opencode` だけで、空のラベルのタブはなかった。

| ファイル | 中身 |
|---|---|
| `herdr/tab-list.json` | `herdr tab list` の出力。すべての workspace の 17 のタブ |
| `herdr/pane-layout.json`・`herdr/pane-layout-split.json` | `herdr pane layout --pane w27:p3` の出力。前者は分割していないタブ、後者は左右に分割したタブ |

### 人の入力の transcript

`transcript/claude-human-input.jsonl` は、タスク 0088 の PR-4 で、2026-11-15 に Claude Code 2.1.325 の transcript から採った。PR-4 の `/runplan` のセッションの transcript で、行の種類（人が打ったカスタムコマンド、人が打った文、`/clear` の記録、ほかのエージェントからの報告、タスクの通知、ツールの結果、エージェントの応答）ごとに最初の 1 行を、順序を保って取った。各行は、chief が読む項目（`type`・`origin` の `kind`・`message`）と、行の種類を表す項目（`isMeta`・`promptSource`・`turnOrigin`）だけに絞った。人が打った 2 行の `message` は採ったままである。それ以外の行の `message` は、長い本文や作業ディレクトリのパスを含むので、同じ形の短い文に置き換えた。ID は上の表の規則で置き換えた。

`transcript/claude-queued-input.jsonl` は、同じ日に、このプロジェクトのほかの worktree の Claude Code 2.1.304・2.1.305 の transcript から採った。エージェントの作業中に届いた入力は、`type` が `attachment` で、`attachment` の `type` が `queued_command` の行になり、`attachment` の中の `origin` の `kind` が届けたものを示す。`kind` が `human`・`peer`・`task-notification` の行を 1 行ずつ取り、`attachment` の `type`・`commandMode`・`origin` の `kind`・`prompt` に絞り、`prompt` は同じ形の短い文に置き換えた。2.1.322〜2.1.325 の transcript にも同じ形の行があることを確かめた。

### 実行中のセッションの transcript

`transcript/claude-running-command.jsonl` と `transcript/claude-running-after-answer.jsonl` は、タスク 0093 の PR-1 で、2026-11-17 に、この計算機の `~/.claude/projects/` の下にある既存の transcript から、読み取りだけで写した。前者は Claude Code 2.1.318 の `/runplan` のセッション、後者は Claude Code 2.1.326 の `/runplan` のセッション（このサンプルを採った PR-1 のセッション自身）である。

各行は、`type`、`isMeta`、`origin`、`promptSource`、`turnOrigin`、`message` の `role` と `content` の種類、`attachment` の `type`・`commandMode`・`origin` だけに絞った。コマンドの行（`<command-message>`・`<command-name>`・`<command-args>` の 3 つ組）は採ったままで、それ以外の行の本文と `tool_use` の入力、`tool_result` の内容は、同じ形の短い文に置き換えた。`tool_use` の ID と task-notification の ID は、上の表の規則の形で置き換えた。transcript に付く `uuid`・`sessionId`・`cwd`・`timestamp` などの項目は残していない。`mode`・`session-owner`・`system`・`api-request` などの `message` を持たない種類の行は、`type` だけの行にした。

2 つのサンプルは、元の transcript の行の一部を、順序を保って取ったものである（前者は元の記録の約 690 行のうち 31 行、後者は約 181 行のうち 21 行）。前者は、コマンドが走っている途中の行で打ち切ってあり、元の記録の全体は、それより後の人の入力を持つ。`message` を持たない種類の行と書いたものには、元の記録で `message` を持つもの（`api-request-blob`）もあり、`type` だけの行にした。

採る前の元の記録で、すべての行が改行で終わること、どの行も採取した種類の `origin` を持つこと（`auto-continuation` を足した後）、`readLastHumanInput` が読めることを確かめた（結果は実装計画書 §7「PR-1 の実行の記録」）。サンプルは削った後のものなので、前提の確かめに使わない。

### 作ったサンプルの計画書

タスク 0093 の PR-1 で、`plans/` に次の 2 つを足した。実物から採ったものではなく、既存のサンプルから作った。

| ファイル | 作り方と目的 |
|---|---|
| `plans/marker-opus-pr-open.md` | `marker-opus.md` の PR-2 の「PR を作成した」だけを済ませた形。`origin/main` では PR を開いている間にしか現れない状態で、作業項目の表示の PR 番号（PR-2）が変わらないことを確かめる |
| `plans/marker-merged-not-created.md` | `marker-all-merged.md` の PR-3 の「PR を作成した」を外した形。すべての PR が「マージされた」なのに作られていない PR があり、計画が完了ともマージしていない PR があるとも言えない場合を確かめる |

タスク 0120 の PR-2 で、`plans/` に次の 5 つを足した。新しい役割名（`high`・`standard+high-review`・`low`）と旧値 `frontier-recommended` の読み取りおよびパリティ一致を確かめるために、既存のサンプルから作った。

| ファイル | 作り方と目的 |
|---|---|
| `plans/marker-high.md` | `marker-opus.md` のモデル要件を `high`・`low` に置き換えた形。正規値 `high` の読み取りを確かめる |
| `plans/marker-standard-review.md` | `marker-sonnet-review.md` のモデル要件を `standard+high-review` 等に置き換えた形。正規値 `standard+high-review` の読み取りを確かめる |
| `plans/marker-low.md` | `marker-sonnet.md` のモデル要件を `low` 等に置き換えた形。正規値 `low`（LF / CRLF）の読み取りを確かめる |
| `plans/marker-old-frontier-recommended.md` | `marker-old-frontier-required.md` の PR-2 を旧値 `frontier-recommended` にした形。全 6 旧値の読み替えを確かめる |
| `plans/single-low.md` | `single-sonnet.md` の `PR 構成` を `low` にした形。PR マーカーのない計画書での正規値 `low` の読み取りを確かめる |

### 計画書のステップのサンプル

タスク 0113 で、`plans/` に次のサンプルを足した。計画書のステップの 3 つの書き方（書き方 A・書き方 B・書き方 C。要件書 `docs/tasks/0113_plan_step_reading/01_requirements.md` の 1 章と 3 章の冒頭）を、読めるものと読めないものに分けて確かめる。

**実物の写し。** `b93d1111`（`origin/main`）の計画書を、そのまま写した。

| ファイル | 元 | 目的 |
|---|---|---|
| `plans/real-0110.md`・`plans/real-0111.md` | `docs/tasks/0110_chief_work_item_terms/03_implementation_plan.md`・`docs/tasks/0111_doc_style_rules/03_implementation_plan.md` | 書き方 B で書いた、PR が残る計画書。issue #1021 の原因 |
| `plans/real-0102.md`・`plans/real-0098.md` | `docs/tasks/0102_chief_text_table/03_implementation_plan.md`・`docs/tasks/0098_fable_partial_review/03_implementation_plan.md` | 2 章の外に、書き方 B・書き方 C と同じ見た目の行を持つ計画書 |
| `plans/real-0069.md` | `docs/tasks/0069_readme_display_language/03_implementation_plan.md` | 書き方 A の行と、書き方 A に似た行を持つ計画書。すべてマージ済み |
| `plans/real-0069-pr-open.md` | 上の写しの、PR の 2 つの進み具合のチェックボックス（163・164 行）を `[ ]` に戻したもの | 同じ計画書で PR が残っているときを確かめる |

**作ったサンプル。** 実物から採ったものではなく、要件書の定義から作った。ファイル名は `plans/steps-<形>-<状態>.md` で、書き方 B（`b`）・書き方 C（`c`）の PR マーカー付きの計画書、残りのあるもの（`-open`）とすべて済んだもの（`-all-done`）、小見出しの下にだけ未了のチェックボックスがあるもの（`steps-b-subheading.md`）、2 章の外に似た行や重複を持つもの（`-outside-*`）、読めない 4 つの条件のもの（`-no-checkbox`・`-near-miss-*`・`-other-checkbox-*`・`-duplicate`）、ステップが 0 件のもの（`-none`・`-none-near-miss`）、すべてマージ済みでステップを読めないもの（`-merged-*`）である。

`plans/steps-grammar.txt` は、ステップの書き方の境界を 1 つずつ確かめる小さな計画書の断片を、`-----` の行で区切って並べたものである。各断片の最初の行 `want: <読み取りの結果>` が期待する結果を持ち、断片は計画書の 2 章に入れて、LF と CRLF の両方で読む。

### 報告の transcript

`transcript/` の `claude-runpr-report.jsonl`・`claude-command-report.jsonl`・`claude-recap-notification.jsonl`・`claude-synthetic.jsonl`・`claude-compact.jsonl`・`claude-auto-continuation.jsonl` は、タスク 0095 の PR-1（実装計画書のステップ 1-1〜1-5）で、2026-11-17 に、このプロジェクトの worktree の Claude Code の transcript から、読み取りだけで採った。

-   **出どころと版。** `claude-runpr-report.jsonl` は、runpr.md に NEXT の行を定めた PR の `/runpr` を、人が Claude Code 2.1.325 の pane で走らせたセッションから採った。`claude-command-report.jsonl` は、0095 の実装計画書の PR を作った `/mkplan` のセッション（2.1.325）から、`claude-compact.jsonl` は 0088 の PR を作った `/runplan` のセッション（2.1.325）から、`claude-auto-continuation.jsonl` は 0091 の `/runplan` のセッション（2.1.325）から、`claude-recap-notification.jsonl` と `claude-synthetic.jsonl` は 0093 の `/runplan` の同じセッション（2.1.326）から採った。
-   **採った範囲。** 各ファイルは、1 つのセッションの transcript の、連続した行の範囲である。`claude-runpr-report.jsonl` は、人が入力した `/runpr` の行から始まる範囲（1〜4 行目）と、最後の報告で終わる範囲（5 行目以降）の 2 つを、`claude-command-report.jsonl` は、人が入力した `/mkplan` の行（1 行目）と、PR を作る直前から recap までの範囲（2 行目以降）をつないだ。つないだ間の行（ツールの呼び出しとその結果、PR の記録）は削ったので、つないだ所の前後の行の並びは、Claude Code が書いた並びとは限らない。そのほかは 1 つの範囲である。
-   **削った行。** 報告の読み取り部品が読まない種類の行（`api-request`・`api-request-blob`・`file-history-snapshot`・`queue-operation`・`mode`・`ai-title`・`last-prompt`・`session-owner`・`atis-latch`・`tools-used`・`cost-state` など）を削った。
-   **削った項目。** 残した行は、`type` と、次の項目だけに絞った。`cwd`・`gitBranch`・`sessionId`・`uuid`・`timestamp`・`version` などは残していない。
    -   `assistant` の行: `isSidechain` と、`message` の `id`・`model`・`stop_reason`・`content`。`content` の要素は `type` だけにし、`type` が `text` の要素だけ `text` を残した。
    -   `user` の行: `isSidechain`・`isMeta`・`isCompactSummary`・`origin`・`promptSource`・`turnOrigin` と、`message` の `role`・`content`。`content` の `tool_result` の要素は `type` と、`content` を `ok` に置き換えたものだけにした。
    -   `attachment` の行: `isSidechain` と、`attachment` の `type`。`queued_command` のときは、`commandMode`・`origin`・`prompt` も残した。
    -   `system` の行: `subtype`。recap（`away_summary`）は `content` も残した。
    -   `pr-link` の行: `prNumber`・`prUrl`・`prRepository`。
-   **置き換えた本文。** 終わった応答の本文、recap の本文、人が打ったコマンドと `continue` は、採ったまま（上の「置き換えたもの」の規則の置き換えの後）である。それ以外の応答の本文と、コマンドを展開した `isMeta` の `user` の行の本文は `Working on it.` に、task-notification・compact の要約・利用の上限の知らせなどの本文は同じ形の短い文に置き換えた。合成の応答の本文は採ったままだが、上限が戻る時刻の後の時間帯の名前を削った。`claude-synthetic.jsonl` の人の入力のうち、貼り付けた文の 1 行は `Short text.` に置き換えた。`claude-command-report.jsonl` の報告の、PR レビューを頼むコメントの本文は、`the review request` に置き換えた。
-   **置き換えた値。** 上の「置き換えたもの」の表のとおりである。PR の記録の `prUrl`・`prRepository` と本文の URL・ブランチ名の GitHub のログイン名は `owner` に、合成の応答の `message.id`（UUID）は同じ表の規則で置き換えた。そのほかの応答の `message.id` は、ファイルごとに `msg_` と 24 桁の通し番号に置き換えた。同じ値は同じ値に置き換えたので、1 つの応答の行のまとまりは変わらない。task-notification の origin の `runId` は削った。`/runpr` の報告の一時ディレクトリの名前（`/tmp/runpr.` に続く乱数の部分）は `XXXXXX` に置き換えた。
-   **テストでの使い方。** `claude-synthetic.jsonl` は、終わった報告と合成の応答の間に人の入力があるので、そのままでは、合成の応答を読み飛ばすかどうかで結果が変わらない。合成の応答を読み飛ばすことは、テストでこの人の入力の行を除くか、報告の前の応答を終わっていないものにして確かめる。

### タスク 0115 の実物の PR の確かめ

タスク 0115 の PR-4（実装計画書のステップ 3-3）で、2026-11-25 に採った。版は gh 2.96.0 である。

-   **採り方。** このリポジトリで、`gh pr list --state open --json headRefName,number,title,url,mergeable,headRefOid,baseRefName,isCrossRepository` を 1 回走らせた。chief は `--head <ブランチ>` を付けて 1 つのブランチの PR だけを読むが、利用者の承認を得た読み取りは `--head` なしの 1 回だけだったので、開いていた 2 つの PR の配列から、#1144 の要素のバイト列を切り出し、`[` と `]` と改行で囲んだ。切り出した要素は、下のログイン名の置き換えのほかは変えていない。`--head` を付けたときに返る形と同じである。
-   **置き換え。** 上の「置き換えたもの」の表のとおり、ログイン名を `owner` に置き換えた。PR の題名と head のコミットは、このリポジトリの公開の PR のものなので、そのままにした。

| ファイル | 中身 |
|---|---|
| `gh/pr-list-open-1144.json` | 開いている PR #1144 の一覧の要素。`mergeable` は `MERGEABLE` |

### タスク 0149 の effort と質問・権限の答えの transcript

タスク 0149 の PR-4（実装計画書のステップ 4-2・4-4）で、2026-12-06 に、Claude Code 2.1.333〜2.1.337 の既存の transcript と人が採取した transcript（計画書の「PR-4 の標本の元」）から必要な行だけを抜き出して採った。

-   **削った項目。** 質問・権限の答えの標本からは、読み取りが読まない大きな項目（`serverClassifierContext`・`serverClassifierRequest`・`wireToolInputs`・`slug`、`message` の `usage`・`container`・`input_transformations`・`diagnostics`・`context_management`、`toolUseResult` の `bashEditDiff`）だけを削り、読み取りが読む項目（`type`・`origin`・`message`・`permissionDecision`・`toolUseResult`・`toolDenialKind`・`userFeedback`・`holdsPersonsWords` など）は採ったまま残した。
-   **置き換え。** 上の「置き換えたもの」の表のとおり、ホームのパス・ログイン名・利用者名・UUID を置き換えた（UUID の通し番号は effort の標本で `201` から、答えの標本で `301` から使った）。`toolu_`・`msg_`・`req_` の ID も 24 桁の通し番号に置き換え、同じ値は同じ値に置き換えた。

| ファイル | 中身 |
|---|---|
| `transcript/claude-effort-switch.jsonl` | 引数つき `/effort`（`medium` → `high`、`saved as your default for new sessions`、2.1.337）。どの行も `origin` を持たない |
| `transcript/claude-effort-session-only.jsonl` | 引数なし `/effort`（`high`、`this session only`、2.1.333）。どの行も `origin` を持たない |
| `transcript/claude-answer-select.jsonl` | AskUserQuestion の選択の答え（2.1.336）。`answers` の値が宣言した `label` と全体で一致し、`annotations` は空 |
| `transcript/claude-answer-non-option.jsonl` | AskUserQuestion のどの単一の `label` とも一致しない答え（2.1.336、`b78f8bf6` 1318・1325 行。複数選択のカンマ結合で、`answers` の値の 1 つがどの `label` とも一致せず、`annotations` は空） |
| `transcript/claude-answer-annotated.jsonl` | AskUserQuestion の注記つきの答え（2.1.337）。`answers` の値は `label` と一致するが、`annotations` が空でない |
| `transcript/claude-answer-permission-accept.jsonl` | 権限の許可（Bash、`user_temporary`、2.1.335） |
| `transcript/claude-tool-config-accept.jsonl` | 設定で自動許可された通常のツール呼び出し（Bash、`config`、2.1.335、`65ef5e80` 66・67 行） |
| `transcript/claude-answer-reject-plain-bash.jsonl` | 権限の文のない拒否（Bash、2.1.337）。`permissionDecision` を持たず、`toolDenialKind` が `user-rejected` |
| `transcript/claude-answer-reject-plain-question.jsonl` | AskUserQuestion の文のない拒否（Esc、2.1.334）。Bash の文のない拒否と同じ形 |
| `transcript/claude-answer-reject-text-bash.jsonl` | 権限の文のある拒否（Bash、2.1.337）。`permissionDecision` が `reject`・`user_reject`、`userFeedback` と `holdsPersonsWords: true` を持つ |
| `transcript/claude-answer-reject-text-question.jsonl` | AskUserQuestion の文のある拒否（`Chat about this`、2.1.336）。Bash の文のある拒否と同じ形 |

### タスク 0173 の中継した答えの transcript

タスク 0173 の実地の確認（実装計画書のステップ 1-4）で、2026-12-24（JST）に、Claude Code 2.1.357、モデル Haiku 5.5 の採取用の pane のセッションから、問いの呼び出しと答えの 2 行を採った。`chief relay` が `2. Banana` を送った答えである。

-   **削った項目。** 上の「タスク 0149 の effort と質問・権限の答えの transcript」の「削った項目」と同じものを削った。
-   **置き換え。** ホームのパスは上の「置き換えたもの」の表のとおりに置き換えた。UUID の通し番号は `401` から使い、`toolu_`・`msg_`・`req_` の ID は 24 桁の通し番号 `401` に置き換えた。同じ値は同じ値に置き換えた。
-   **`claude-answer-select.jsonl` とのメンバーの違い。** 削った項目を除くと、呼び出しの行は `attributionSkill` を持たず（スキルから出していないため）、答えの行は `toolResultParts` を持つ。`message` と `toolUseResult` のメンバーは同じである。

| ファイル | 中身 |
|---|---|
| `transcript/claude-answer-relayed.jsonl` | chief が中継した AskUserQuestion の選択の答え（2.1.357）。`answers` の値が宣言した `label` と一致し、`annotations` は空 |
