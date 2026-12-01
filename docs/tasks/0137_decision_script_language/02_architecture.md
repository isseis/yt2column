# アーキテクチャ設計書：判定のシェルスクリプトを、origin/main からビルドする Go の判定のツールに移す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `c2348bc3`（`origin/main`）で確かめた。`file:line` の行番号は、この commit での行番号である。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。

本書は、要件書 6 章の用語（判定のスクリプト・判定のツール・判定の契約）を、要件書と同じ意味で使う。そのほかに、次の用語を使う。

-   **`decide`:** 判定のツールの名前。`cmd/decide` と `internal/decide` の組である（3.2）。
-   **起動スクリプト:** `.claude/commands/_lib/decide-launcher.sh`。判定をしない小さなシェルスクリプトである。手順がこれを `origin/main` のコミットから取り出して走らせ、起動スクリプトが同じコミットのツリーから `decide` をビルドして走らせる（3.1）。
-   **main ビルド型ツール（main-built tool）:** 開発ツールの新しい種類の名前。手順が、呼び出しのたびに、解決したコミットのツリーからビルドして走らせるツールである。今は `decide` だけがこれに当たる（3.6）。
-   **解決したコミット:** 手順が `git rev-parse --verify 'refs/remotes/origin/main^{commit}'` で得て記録した、40 桁のコミット ID。本書では C とも書く。起動スクリプトの取り出し、`decide` のビルド、`decide` の判定のすべてで、`origin/main` としてこのコミットだけを使う（決定 15）。
-   **呼び出し元:** `.claude/commands/` の手順の文書のうち、判定を取り出して走らせる箇所（3.5）。
-   **共有の読み取り:** `internal/planmarker`。計画書と `_context.md` の読み方のうち、`decide` と `chief` の両方が要るものを置くパッケージである（3.3）。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   判定は Go に置き、起動のシェルは判定をしない。3 つの判定は、すべて `decide` が行う。起動スクリプトが受け持つのは、取り出し・環境の隔離・ビルド・実行・後始末だけで、モードも記録の行も知らない。判定をテストのある 1 か所に置くという ADR-0014 の決定 1 は、これで保たれる。
-   `origin/main` は、解決したコミット 1 つである。起動スクリプトは、作業ツリー・ブランチ・ほかのコミットのファイルを読まず、git の plumbing のコマンドでオブジェクトを 1 つずつ書き出す。replace ref・graft・属性・フィルタは取り出しに効かない（3.1.3）。`decide` も、`refs/remotes/origin/main` を読み直さず、C を `origin/main` として判定する（決定 15）。
-   判定の契約は、サブコマンドの後ろで今のまま保つ。引数・標準出力・終了コードは、今のスクリプトと同じである（3.2.1）。手順の文書が成功の出力を読む規則は変わらない（AC-07・AC-09）。
-   ビルドの失敗だけを、ほかの失敗から分ける。起動スクリプトは、ビルドの失敗に専用の終了コードを返し、手順はその終了コードで止まる（AC-15）。それ以外の失敗は、今のスクリプトの失敗と同じ安全側の判定になる（AC-12）。
-   既存の部品を使い回す。再利用するのは次のものである。
    -   git の大域の選択肢: `internal/cmdrunner` の `GitHardening`（`internal/cmdrunner/git.go:19`）。
    -   コマンドの実行: `cmdrunner.Runner`（`internal/cmdrunner/runner.go:25`）と `cmdrunner.NewOS`（`:96`）。
    -   ADR のファイル名の形: `internal/tasknaming` の `ParseADRFile`（`internal/tasknaming/tasknaming.go:97`）。
    -   計画書の読み方: `internal/chief/task.go` のものを共有の読み取りに移す（3.3）。

### 1.2. 設計の際に決めたこと（2026-11-30）

人に尋ねて決めた項目（決定 1〜6・15・21）と、設計の際に、要件・申し送り・レビューを踏まえて決めた項目（決定 7〜14・16〜20）を挙げる。

1.  取り出し・ビルド・実行は、`origin/main` から取り出す起動スクリプトが行う（人が選んだ）。
    -   **形:** 呼び出し元は、今と同じ 3 行（コミットの解決・起動スクリプトの取り出し・`bash` での実行）を書く（3.5）。
    -   **理由:** 正しく動かすのに難しい部分（plumbing での取り出し、すべての経路での後始末、終了コードの区別）を、テストのある 1 か所にまとめられる。弱いモデルが走らせる `/runpr` の呼び出しも短いままで済む。
    -   **比べた案:**
        -   手順の文書にコマンドを並べる案は、取り出しを plumbing で書きにくく、後始末をエージェントの責任にする。また、`env` を挟む形が Antigravity の許可の照合に合わない（`.claude/commands/_lib/harness-antigravity.md:60-64`）。
        -   インストール型ツールに起動のサブコマンドを足す案は、利用者の入れ直しを要し、AC-06 の趣旨に反する。
    -   **ADR:** [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) を更新する（本 PR。決定 1 の項目と「採らなかった案」）。
2.  起動スクリプトは AC-01 に反しないと読む（人が選んだ）。
    -   **読み方:** AC-01 の「判定のためにシェルスクリプトを走らせる手順は残らない」は、判定をするシェルスクリプト（要件書 6 章の「判定のスクリプト」）が残らないことを求めると読む。
    -   **理由:** 起動スクリプトは判定をせず、要件の目的（判定をテストのある Go に置く）は保たれるためである。要件書は変えない。AC-17 の「判定を行うシェルスクリプトは残らない」も、同じく満たす。
    -   **ADR:** 要件の読み方はこのタスクの中で閉じるので、ADR はない。
3.  判定のツールは 1 つにし、3 つのサブコマンドを置く（人が選んだ）。
    -   **形:** `decide` の `review-records`・`high-review`・`adr-candidates` の 3 つである（3.2）。
    -   **理由:** ビルドの経路と「Harness model mapping」の表の構文解析を、1 か所にまとめられる（要件書 4.5）。
    -   **ADR:** 名前と構成はこのタスクの中で閉じるので、ADR はない。
4.  計画書の読み方は、新しいパッケージ `internal/planmarker` で `chief` と共有する（人が選んだ）。
    -   **形:** `chief` を切り替えるのは最後の PR（PR-4）である。`chief` のテストが通らない食い違いが出たら、止めて人に尋ねる。
    -   **理由:** 読み方の写しを Go の中に残さないためである（`CLAUDE.md` の DRY、申し送り H-02）。
    -   **入れ直し:** `chief` はインストール型ツールなので、PR-4 のマージの後に入れ直しが要る。プロトコル番号は変わらない（3.3.3）。
    -   **ADR:** パッケージの構成はこのタスクの中で閉じるので、ADR はない。共有から生じる版のずれは、決定 20 で受け入れる。
5.  開発ツールの種類の名前は「main ビルド型ツール（main-built tool）」とする（人が選んだ）。
    -   **理由:** 都度ビルド型ツールの一種にすると、作業ツリーからビルドするものと読み違え、作業ツリーからビルドしてよいと誤解するおそれがある（申し送り H-03）。用語集に加える（3.6）。
    -   **ADR:** ADR-0014 を更新する（本 PR。ADR の決定 1・4 の文でこの名前を使う）。
6.  実装は 4 つの PR に分ける（人が選んだ）。
    -   **PR-1:** 起動スクリプト・共有の読み取り・`high-review`・`adr-candidates` を入れる。
    -   **PR-2:** `review-records` を入れる。
    -   **PR-3:** 呼び出し元をすべて切り替え、3 つのスクリプトを消し、規則を改める。
    -   **PR-4:** `chief` を共有の読み取りに切り替える（8 章）。
    -   **採らない案:** スクリプトごとに、入れる PR と切り替える PR を交互に置く案。途中の状態が増え、規則の文が最後まで食い違ったままになる。
    -   **ADR:** 実装の順序なので、ADR はない。
7.  起動スクリプトの終了コードは、`0`・`1`・`2`・`3` の 4 つに限る（3.1.5）。
    -   **意味:** `0`・`1` は `decide` の終了コードである。`2` は起動か実行の失敗、`3` はビルドの失敗である。
    -   **正規化:** `decide` が `0`・`1` 以外で終わったとき（Go のパニックの `2`、シグナルなど）は、起動スクリプトが `2` に正規化する。
    -   **理由:** どの呼び出し元も、`0` 以外を今のスクリプトの失敗と同じ安全側の判定として読む（例: `.claude/commands/runpr.md:628-632`）。そのため、`2` は今の読み方のままで安全側になり、手順が新しく見分けるのは `3` だけで済む。
    -   **ADR:** 契約の細目なので、ADR はない（規則の本文は `dev_tools.md` に置く）。
8.  取り出しには `git archive` を使わず、`git ls-tree` と `git cat-file blob` で 1 ファイルずつ書き出す（3.1.3）。
    -   **理由:** `git archive` は `$GIT_DIR/info/attributes` の `export-ignore`・`export-subst` に従い、この属性は設定で切れない。また、作業ツリーへの変換（属性の `text`・`eol`・`filter`）を通すので、エージェントが書ける `.git/config` と `info/attributes` から、取り出す中身を変えられる。`git cat-file blob` は、`--filters`・`--textconv` を付けなければ、オブジェクトをそのまま書き出す。AC-02 の「git の属性は取り出すツリーを変えない」を満たすためである。
    -   **ADR:** ADR-0014 の決定 1 の「git の replace ref と graft は…効かない」の具体化なので、ADR の決定の文は変えない。
9.  ビルドの `HOME`・`GOPATH`・`GOTMPDIR` は、起動スクリプトの一時ディレクトリの中にする（3.1.4）。
    -   **確かめたこと（2026-11-30、手元）:**
        -   `go` は、telemetry のモードが `on` のとき、`HOME` から決まる設定のディレクトリのデータを `https://telemetry.go.dev/` に送る（`go help telemetry`）。
        -   モードは環境変数で変えられない（`go help environment` の「not read from the environment」）。
        -   `HOME` を一時ディレクトリにすると利用者の設定ディレクトリには何も書かれない。ただし Go 1.27 では設定ファイルがない既定の `local` モードで初回起動時にデタッチした telemetry 子プロセスが一時 `HOME` へ書き込むため、`rm -rf` 後始末と競合しうる。起動スクリプトは一時 `HOME` 配下の macOS・Linux 双方の telemetry `mode` ファイルへ事前に `off` を書き、子プロセス起動を抑止する。
    -   **理由:** AC-04（ネットワークに接続しない）と AC-05（終わった後に一時ディレクトリが残らない）のためである。AC-05 はビルドに届く呼び出し元の環境変数を `PATH`・`HOME`・`TMPDIR` に限るので、`HOME` を一時ディレクトリに置き換えるのは、その範囲の中である。
    -   **ADR:** 決定 1 の細目なので、ADR はない。
10. `go build` の失敗は、理由によらずビルドの失敗（終了コード `3`）とし、手順は自動では呼び直さない。
    -   **区別しないもの:** 手元の Go が古いとき（`GOTOOLCHAIN=local` では `go: go.mod requires go >= … (running go …; GOTOOLCHAIN=local)` を出して終了コード 1。2026-11-30 に手元で確かめた）、書き込みを拒まれたとき、`origin/main` のコードがビルドできないとき。
    -   **理由:** 多くは環境か `main` の異常が原因で、呼び直しても直らない。`origin/main` のコードのビルドは、CI のテスト（7.2）が確かめる。
    -   **一時的な原因:** ディスクが一杯、コンパイラがメモリ不足で殺された、などもある。このときは、報告に従って原因を除いた後、利用者が同じコマンドを走らせ直す。手順は、ほかの止まり方と同じく、自動では呼び直さない。
    -   **ADR:** 要件の決定（ビルドできないときは最初の呼び出しで止まる）の範囲の中なので、ADR はない。
11. 起動スクリプトが取り出すパッケージは、固定の一覧にし、テストで `decide` の依存と一致させる（3.1.3）。
    -   **一覧:** `go.mod` と、`cmd/decide`・`internal/decide`・`internal/planmarker`・`internal/cmdrunner`・`internal/tasknaming` である。取り出すのは、それぞれの直下の `_test.go` でない `.go` ファイルと `go.mod` だけである。
    -   **理由:** ツリーの全体を取り出すと、ファイルの数だけ git を起動する時間がかかる。
    -   **ずれの防ぎ方:** 一覧と依存がずれるか、一覧の外のファイル（`//go:embed` の対象、`.s` のファイルなど）が要るようになると、テスト（7.2）が CI で失敗する。
    -   **ADR:** 実装の細目なので、ADR はない。
12. `decide` は、呼び出し元の環境を `PATH`・`HOME`・`TMPDIR` の 3 つの値としてだけ受け取り、git の子プロセスの環境をその 3 つと固定の値から組み立てる（3.2.2・3.2.3）。
    -   **理由:** 起動スクリプトの `env -i` だけに頼らないためである。`decide` はプロセスの環境の一覧を読まないので、呼び出し元の `GIT_` の変数が判定に届かないことが、型で決まる（AC-10、申し送り H-04）。
    -   **ADR:** 実装の細目なので、ADR はない。
13. `/fixpr` の `adr-candidates` の取り出しにも、`--no-replace-objects` を付ける。
    -   **理由:** 要件の決定（replace ref と graft は 3 つの判定のどれにも効かない）による。今は付いていない（`.claude/commands/fixpr.md:730`）。
    -   **ADR:** 要件の決定の具体化なので、ADR の決定の文は変えない。
14. PR-1 から PR-3 の間は、計画書の読み方が `internal/chief` と `internal/planmarker` に 2 つ並ぶことを受け入れる。
    -   **理由:** 決定 4 で、`chief` の切り替えを PR-4 にしたためである。
    -   **一致のテスト:** PR-3 では、読み方の一致のテスト（`internal/chief/markers_parity_test.go:43`）を、消すスクリプトの代わりに `internal/planmarker` と比べる形に改める。PR-4 で、このテストを消す（7.4）。
    -   **ADR:** 実装の順序なので、ADR はない。
15. `decide` は、`origin/main` として解決したコミット C を使い、`refs/remotes/origin/main` を読み直さない（人が選んだ）。
    -   **今の動き:** 今のスクリプトは、自分の中で ref を読み直す（例: `.claude/commands/_lib/high-review-decision.sh:94`）。
    -   **起きうるずれ:** 起動スクリプトでは、解決から判定までの間にビルド（4〜11 秒）が入る。同じリポジトリの worktree は ref を共有し、`/chief` や別のセッションの `git fetch origin main` が、その間に ref を別のコミット C′ に動かしうる。そうなると、C からビルドしたコードが C′ の `_context.md` と範囲で判定し、偽の `RUN`・`MISSING` が出たり、`/fixpr` で ADR の項目が落ちたりする。
    -   **形:** 起動スクリプトは、C を `decide` に内部の引数で渡す（3.1.2）。この引数は、呼び出し元の契約の外にある。
    -   **契約の変更:** 判定の入力は、「ref」から「手順が解決した ref の値」に改まる。ref が動かない通常の場合は、結果は今と同じである。`adr-candidates` の出力の 1 行目 `origin-main <commit>` には C を書く。`/fixpr` の照合（記録したコミットとの比較、`.claude/commands/fixpr.md:738-745`）は、そのまま成り立つ。
    -   **採らない案:** ref を読み直して C と比べ、違えば契約の失敗にする案。fetch と重なると安全側に倒れて、レビューが無駄に走る。
    -   **ADR:** ADR-0014 の決定 1 の文（「`refs/remotes/origin/main` から解決したコミット」）の範囲の中なので、ADR の決定は変わらない。
16. ビルドの失敗のとき、`/fixpr` もその呼び出しで止まる（AC-15）。
    -   **形:** ADR の照合で終了コード `3` が返ったら、Phase 3.5 に進まず、build checks・commit・push・返信・resolve をせず、修正を作業ツリーに残して止まる。今の Phase 3 の確かめの止まり方（`.claude/commands/fixpr.md:672-676`）と同じである。
    -   **理由:** 承認された AC-15 は、それより後の判定・レビュー・push をしないことを求める。
    -   **ADR:** 要件の決定の具体化なので、ADR はない。
17. 判定の契約の本文は、PR-3 で、各サブコマンドの Go のソースの冒頭の注記に移す（3.2.1）。
    -   **今の置き場所:** 今の契約の正本は、スクリプトの冒頭の注記である。ほかの文書がそれを指している（例: `.claude/commands/_lib/cross-check-review.md:177` の「`_lib/review-records.sh`, its header」）。
    -   **移し方:** PR-1・PR-2 では、注記をスクリプトに残したまま、同じ内容を Go のソースに置く。PR-3 で、Go のソースを正本にする。あわせて、スクリプトを指す文を改め、`dev_tools.md` の Rule 4 の、契約の書かれている場所の一覧に加える。
    -   **ADR:** 契約の置き場所の細目なので、ADR はない。
18. `main` の `decide` がビルドできなくなったときは、利用者が手で直す PR を開き、`/mergepr` で取り込む。
    -   **起きること:** ビルドの失敗が `main` の異常によるとき、PR を開く手順は、クロスチェックの部分レビューの確かめで止まる。直す PR も、手順では開けない。
    -   **直し方:** 利用者が `gh pr create` で PR を開き、CI とレビューを確かめた後、`/mergepr` で取り込む。`/mergepr` は判定のツールを呼ばない（`.claude/commands/mergepr.md` に `decide` と判定のスクリプトへの言及はない）。`/runpr` も、COVERAGE でビルドの失敗に当たって止まるので使えない。
    -   **防ぎ方:** CI のテスト（7.2）が、リポジトリのコミットから本物の `decide` を起動スクリプトでビルドして走らせ、このような変更が `main` に入るのを防ぐ。
    -   **記録:** この直し方は、`dev_tools.md` の「Main-built tools」の節と PR-3 の説明に書く。
    -   **ADR:** 運用の細目なので、ADR はない。
19. サンドボックスの中のビルドは、PR-3 の前に確かめ、PR-3 の条件にする。
    -   **確かめること:** Antigravity と、サンドボックスを有効にした Claude Code で、`go build` が一時ディレクトリに書けるか、ビルドしたバイナリを走らせられるかは、確かめていない。PR-1 のマージの後、`main` の起動スクリプトを手で走らせて確かめ、結果を PR-3 の計画に記録する。
    -   **昇格はしない:** サンドボックスの中で `3` が返ったときも、AC-15 のとおりその呼び出しで止まる。`BypassSandbox: true` で走らせ直すことは許さない。昇格してよいコマンドの種類は ADR-0055 の決定 3 が限っており（`docs/dev/adr/0055-harness-independent-commands.md:43`）、起動スクリプトを加えるとその決定を変えることになるためである。確かめた結果、サンドボックスの中でビルドできないと分かったときは、PR-3 を始めずに人に尋ね、ADR-0055 の変更を含めて別に扱う。
    -   **ADR:** 今の ADR の決定の範囲の中なので、ADR はない。
20. 共有の読み取りの版のずれを受け入れる。
    -   **ずれ:** `internal/planmarker` を変えると、`decide` には次の呼び出しから効くが、`chief` には利用者が入れ直すまで効かない。
    -   **受け入れる理由:** `chief` の読み方の版は、今も利用者が最後に入れた版であり、共有によってこの性質は変わらない。写しを 2 つ持つと、版のずれに加えて中身のずれも起こりうる。
    -   **ADR:** 決定 4 の結果なので、ADR はない。
21. **ビルドキャッシュは、コマンドの 1 回の実行の中だけで共有する（人が選んだ）。**
    -   **形:** 手順は、コマンド（`/mkarch`・`/runpr` など）の 1 回の実行の最初の判定の呼び出しの前に、実行の名前（例: `mkarch-20261130T120000Z-3f9a0c21`。乱数の部分は 1.6 の決定 2）を 1 度決め、同じ実行のすべての呼び出しで、それを起動スクリプトに `--run` で渡す（3.1.1・3.5.1）。起動スクリプトは、利用者ごとのキャッシュの根 `${TMPDIR:-/tmp}/decide-launcher-cache-<uid>`（`<uid>` は `id -u` の値） の下の、その名前のディレクトリを `GOCACHE` にしてビルドする。ソースは今までどおり、呼び出しのたびに解決したコミットから取り出す。
    -   **理由:** 呼び出しごとに空のキャッシュにすると、1 回に実時間で 4〜11 秒、CPU 時間で 14〜21 秒ほどかかり、タスクの PR を開く手順では判定を 5〜10 回呼ぶ（1.4）。キャッシュを共有すると、2 回目以降は 0.2 秒ほどになる。Go のビルドキャッシュは中身の値で引くので、`origin/main` が進んでも、古いエントリーが新しいビルドに使われることはない。
    -   **受け入れた窓:** コマンドの実行の間に、作業ツリーの外に書けるエージェント（`/fixpr` の Fix エージェント、クロスチェックの作業者など）がキャッシュを書き換えうる。今の手順がスクラッチパッドに書き出したスクリプトのコピーや、`.claude/commands/` の手順の文書を書き換えうるのと同じ種類の危険で、人が受け入れた。範囲をセッション全体にすると、窓が長くなるので採らない。
    -   **後始末（人が選んだ）:** 起動スクリプトは、呼ばれるたびに、24 時間使われていないほかの実行のディレクトリを、キャッシュの根の下から消す（3.1.2）。手順は消す段を持たない。途中で止まった実行の分も、前のセッションの分も、次の呼び出しで片付く。置き場所をセッションのスクラッチパッドにしないのは、Claude Code のスクラッチパッドがセッションの後も再起動まで残り、セッションの中で片付けても、前のセッションの分が残るためである。
    -   **要件の変更:** 承認済みの要件の決定（呼び出しごとに空のキャッシュ）と AC-05 を変えたので、要件書を `draft` に戻した。
    -   **採らない案:**
        -   **利用者の共有のキャッシュを使う案:** エージェントが書き換えたものを、コマンドの実行をまたいで、いつまでも使いうる。
        -   **呼び出しごとに空のキャッシュにする案:** 上の理由のとおり、時間がかかる。
        -   **セッション全体で共有する案:** 書き換えの窓が、複数のコマンドにまたがって長くなる。
        -   **キャッシュを残し、片付けをハーネスに任せる案:** 1 回の実行で 115 MB ほどが残り、1 日に数 GB になりうる。
        -   **スクラッチパッドに置き、セッションの中だけで片付ける案、コマンドの終わりに手順が消す案:** 前のセッションの分と、途中で止まった実行の分が残る。
        -   **作業中のブランチのコードをそのまま使う案:** 審査されるブランチと、信頼できない本文を読んだエージェントが、判定を変えられるようになる（要件書 2.1 の目的に反する）。
    -   **ADR:** ADR-0014 を更新する（本 PR。決定 1 の「ビルドは呼び出しごとに空のビルドキャッシュで行う」を改める）。

### 1.3. なぜ今の仕組みでは足りないか

3 つの判定を Go に移すべき理由は、要件書 1 章が述べる（表の構文解析の写し、失敗の処理の付け忘れ、bash の版の食い違い、防御のコード）。本書が新しく決めるのは、取り出しとビルドの仕組みである。今ある仕組みのどれも、それには使えない。

-   **今の取り出し（`git --no-replace-objects show <commit>:<path>`）:** ファイルを 1 つしか取り出せない。Go のツールのビルドには、`go.mod` と依存するパッケージのファイルが要る。
-   **`make coverage-compare` の作り（`Makefile:148`・`:180`）:** 環境変数の値（`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`）は使える。ただし、ビルドするのは作業ツリーのツールで、`Makefile` 自体も作業ツリーのものなので、審査されるブランチが判定を変えられないという性質（AC-02）を満たさない。呼び出し元の `GOCACHEPROG`・`GOROOT` なども残る（AC-05）。
-   **`git archive`:** 属性と変換が取り出しに効く（決定 8）。

そのため、plumbing で取り出し、環境を組み立ててビルドする起動スクリプトを新しく作る。起動スクリプトをシェルにするのは、判定のツールをビルドする前に動く必要があり、Go のツールは自分自身をビルドできないためである。

### 1.4. 実測の結果（H-06）

**ビルドの時間。** 判定のツールはまだないので、同じ規模の `cmd/ciskip` で測った。

-   **規模:** 依存する標準ライブラリのパッケージは、`cmd/ciskip` が 94 個、`cmd/coveragecompare` が 98 個である（`go list -deps` で数えた）。`decide` は `os/exec`・`bufio`・`bytes`・`strings` などを使う同じ種類のツールなので、ビルドの時間は同じ程度と見込む。`decide` そのものの時間は、PR-1 で測り直して計画書に記録する（7.5）。
-   **測り方:** 2026-11-30 に手元で、`origin/main`（`c2348bc3`）から `go.mod` と `cmd/ciskip` とその依存のパッケージを取り出した。決定 9 と同じ環境（`env -i` で `PATH`・`TMPDIR` を残し、`HOME`・`GOCACHE`・`GOPATH` を一時ディレクトリにし、`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`）と空のビルドキャッシュで、`go build -trimpath` を 3 回走らせた。
-   **環境:** Apple シリコンの macOS、12 コア、Go 1.27.1。負荷の平均は 3.4〜4.9 で、重い処理は並んで走っていなかった。

| 回 | 実時間 | user | sys | ビルドキャッシュの大きさ |
|---|---|---|---|---|
| 1 | 3.93 秒 | 17.26 秒 | 3.83 秒 | 115 MB |
| 2 | 3.73 秒 | 17.37 秒 | 3.87 秒 | 115 MB |
| 3 | 3.74 秒 | 17.09 秒 | 4.22 秒 | 115 MB |

1 回の呼び出しに、負荷のない状態で、実時間で 4 秒ほど、CPU 時間で 21 秒ほどが加わる。要件書の実測（負荷の平均 21 の状態）では、実時間で 6.7〜11.0 秒だった。

**キャッシュを共有したときの時間（決定 21）。** 同じ日に、同じ環境で 1 つのビルドキャッシュを共有し、呼び出しのたびにソースを取り出し直して 4 回ビルドした（負荷の平均 1.3〜2.5）。1 回目は実時間 3.96 秒、2〜4 回目は実時間 0.20〜0.21 秒（user 0.23〜0.25 秒、sys 0.42〜0.46 秒）だった。キャッシュの大きさは 115 MB で、2 回目以降は増えなかった。

**手順ごとの呼び出しの回数。** 次の表は、`c2348bc3` の手順の文書と、タスク 0131 の PR-2 が足す `/crosscheck`（[0131 実装計画書](../0131_cross_check_light_role/03_implementation_plan.md) のステップ 4-1）から数えた。

| 手順 | 通常 | 最大 | 内訳 |
|---|---|---|---|
| タスクの文書の PR を開く（`/mkreq`・`/mkarch`・`/mkplan`・`/mkplan2`） | 5 | 8 | 起動の入口（Entry 1）1（`.claude/commands/_lib/cross-check-review.md:189`）、チェックポイントの入口（Entry 3）1〜2（`:300`・`:311`）、Part B step 2.5 の `coverage` 1（`.claude/commands/_lib/task-pr-handoff.md:229-231`）、push の直前の入口（Entry 4）1〜2（`cross-check-review.md:337`・`:359`）、`HEAD` が `D` と違うときのやり直し 0〜1（`task-pr-handoff.md` Part B step 3）、`unreviewed` 1（`:341-343`） |
| `/runplan` で PR を開く | 6 | 10 | 上の行に、上位モデルのレビューの判断 1（`.claude/commands/_lib/high-review.md:201-203`）と、`remedy` の後のやり直し 0〜1（AFTER_REMEDY）を足す |
| `/runpr` の 1 回の待ち受け | 1 | 1 | COVERAGE（`.claude/commands/runpr.md:620-622`） |
| `/fixpr` の 1 回の修正 | 0 | 1 | ADR の項目があるときの照合（`.claude/commands/fixpr.md:729-731`） |
| `/crosscheck`（0131 の PR-2 で加わる） | 1 | 1 | `review-range` |

キャッシュは 1 回のコマンドの中で共有するので（決定 21）、1 回のコマンドで加わる時間は、最初の 1 回のビルドと、残りの呼び出しの 0.2 秒ほどの和になる。この値が受け入れられるかは、本書の PR のレビューで人が確かめる（要件書 4.1）。

-   **タスクの文書の PR を開く通常の手順（5 回）:** 負荷のない状態で実時間 5 秒ほど、負荷の高い状態で 8〜12 秒ほど。
-   **`/runplan` の最大（10 回）:** 負荷のない状態で実時間 6 秒ほど。
-   **`/runpr` の 1 回の実行:** 最初の待ち受けの COVERAGE だけが 4 秒ほどかかり、同じ実行の後の待ち受けは 0.2 秒ほどで済む。

### 1.5. 概念モデル

矢印 A → B は、「A が B を使う、または A から B を得る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    PROC["呼び出し元の手順"]
    COMMIT[("解決したコミット C")]
    LAUNCH["起動スクリプト"]
    TREE[("取り出したツリー")]
    TOOL["decide"]
    OBJ[("git のオブジェクト")]
    RESULT[("判定の出力")]

    PROC --> COMMIT
    PROC -->|"C から取り出す"| LAUNCH
    LAUNCH --> TREE
    TREE -->|"ビルド"| TOOL
    TOOL -->|"C を origin/main として読む"| OBJ
    TOOL --> RESULT
    PROC --> RESULT

    class COMMIT,TREE,OBJ,RESULT data
    class PROC enhanced
    class LAUNCH,TOOL newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["変える構成要素"]
        L3["新しい構成要素"]
    end
    class L1 data
    class L2 enhanced
    class L3 newpkg
```

### 1.6. 実装の際に決めたこと（2026-12-01）

PR-3 の実装で、次のことを人と決めた（`/runplan` のセッションで尋ね、答えを得た）。

1.  **PR-3 で、失敗しえなくなったテストと重なるテストのケースを消す。**
    -   **決めたこと:** 7.1 の「表のケースは減らさない」の例外として、次のケースを、それぞれ単独のコミットで、`make coverage-compare` を通して消す。
        -   `decide` に届かない、呼び出し元の環境変数（`GIT_` の変数・`BASH_ENV`・エクスポートした関数・ロケール・シェルのオプション）と標準入力のケース 13 件。
        -   ほかのテストと同じものを確かめるケース 6 件（パターンの長さの照合 2 件・同じ分岐の照合 1 件・すべての役割に当たる文法のケース 1 件・replace ref のケース 1 件・1 行だけの表 1 件）。
    -   **理由:** スクリプトの側を除いた後、前者は `decide.Run` に何も渡らないので失敗しえず、`CLAUDE.md` の「Every test must be able to fail for its stated reason」に反する。`decide` に届く呼び出し元の環境変数が `PATH`・`HOME`・`TMPDIR` だけであることは、起動スクリプトのテスト（`TestDecideLauncherEnvAndCacheIsolation`）が確かめる。消したケースが守っていた bash の関数や `BASH_ENV` などは、スクリプトそのものを守るためのもので、`decide` には意味を持たない。後者は、別のテストが同じ入力を同じ経路で確かめる。どちらの削除も、`make coverage-compare` で関数のカバレッジが下がらないことを確かめた。
    -   **ADR:** なし（このタスクのテストの整理）。
2.  **実行の名前に乱数を足す。**
    -   **決めたこと:** 3.5.1 の実行の名前を、コマンドの名前と UTC の時刻に 16 進 8 桁の乱数を足した `<command>-<YYYYMMDD>T<HHMMSS>Z-<random>`（例: `mkarch-20261130T120000Z-3f9a0c21`）にする。起動スクリプトは変えない。
    -   **理由:** 時刻だけの名前は、後の実行の名前を前もって知ることができる。作業ツリーの外に書けるエージェントが、1 回の実行の間に後の実行の名前のキャッシュのディレクトリを作っておくと、後の実行がそれを使う。決定 21 が受け入れた窓は 1 回の実行の間だけなので、名前を前もって知れないようにして、窓をそこに戻す。
    -   **ADR:** なし（ADR-0014 の「実行ごとのキャッシュ」の決定は変わらない）。
3.  **Antigravity のワークツリーでは、起動スクリプトを昇格して走らせることを受け入れる。**
    -   **決めたこと:** 決定 19 の確かめで、Antigravity の標準のサンドボックスは、作業ディレクトリの外にあるワークツリーの git の管理領域を読めず、ワークツリーの中では取り出しの行から失敗した。本体のチェックアウトでは、サンドボックスの中でビルドと実行が通った。ワークツリーで作業するブランチでは、起動スクリプトの呼び出しを、アダプタが今も認める「external git worktree `.git` access」の種類として昇格して走らせることを受け入れ、PR-3 を進める。
    -   **決定 19 との関係:** 昇格するのは、ワークツリーの `.git` を読めずに失敗した呼び出し（取り出しの 2 行目、または起動スクリプトの git が失敗した終了コード `2`）だけである。サンドボックスの中のビルドの失敗（終了コード `3`）は、決定 19 のとおり昇格して走らせ直さず、その呼び出しで止まる。決定 19 が退けたのは、ビルドの失敗のために起動スクリプトを昇格してよい種類に加えることであり、それはしない。
    -   **理由:** 今のスクリプトの取り出しの行も同じ所で失敗し、「ワークスペースの外の `.git` worktree の参照」で拒まれるコマンドの昇格は、ADR-0055 の決定 3 がすでに認めている。昇格してよい種類は変わらない。
    -   **ADR:** なし（ADR-0055 の決定 3 の種類の中に収まる）。

PR-4 の実装で、次のことを人と決めた（`/runplan` のセッションで尋ね、答えを得た）。

4.  **`chief` の `Requirement`・`RequirementReading` は、`planmarker` の型に置き換えず、`chief` の分類として残す。**
    -   **決めたこと:** 3.3.2 の「PR-4 で、`chief` の型を `planmarker` の型に置き換える」のうち、置き換えるのは読み取りの型（古い値の表など）とする。`chief` がモデルの振り分けに使う `Requirement`（高・標準＋上位レビュー・低・値なし・読めないの 5 区分）と `RequirementReading` は残し、`planmarker.ReadRequirement` の `Reading` から作る。節や欄がない場所を値なしと読む写像は、`internal/chief/task.go` の `readRequirement` に置く。
    -   **理由:** `Reading` は場所と値の組を返すだけで、`chief` の振り分け（`internal/chief/state.go`）と `cmd/chief` のテストが使う 5 区分を持たない。型を置き換えると、場所から値なし・読めないへの写像を振り分けの側へ移すことになり、`hold` と `auto`、値なしと読めないの読み違えを招く変更が広がる。読み方そのものは `planmarker` で共有するので、決定 4 の目的は満たす。
    -   **ADR:** なし（`chief` の内部の型の形で、ほかのコンポーネントに及ばない）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は、「A が B を起動する、読む、または書く」を表す。`PATH` の `go`・`git` は、受け入れた危険として信頼する要素である（5.2）。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    DOCS["呼び出し元<br>(.claude/commands/ の手順)"]
    REF[("refs/remotes/origin/main")]
    ODB[("git のオブジェクトデータベース")]
    LAUNCH["起動スクリプト<br>decide-launcher.sh"]
    TMP[("一時ディレクトリ")]
    CACHE[("実行ごとのビルドキャッシュ<br>(利用者ごとのキャッシュの根の下)")]
    GOCMD["PATH の go"]
    BIN["decide のバイナリ"]
    GITCMD["PATH の git"]
    WT[("作業ツリーの ADR のファイル")]

    DOCS -->|"1. 解決して C を得る"| REF
    DOCS -->|"2. C から取り出す"| ODB
    DOCS -->|"3. bash で起動"| LAUNCH
    LAUNCH -->|"ls-tree・cat-file"| ODB
    LAUNCH -->|"ソースを書く"| TMP
    LAUNCH -->|"go build を起動"| GOCMD
    GOCMD -->|"バイナリを書く"| TMP
    GOCMD -->|"読み書き"| CACHE
    LAUNCH -->|"C を渡して起動"| BIN
    BIN -->|"起動"| GITCMD
    GITCMD -->|"読む"| ODB
    BIN -->|"adr-candidates だけ読む"| WT

    class REF,ODB,TMP,CACHE,WT data
    class DOCS enhanced
    class GOCMD,GITCMD process
    class LAUNCH,BIN newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["既存の構成要素"]
        L3["変える構成要素"]
        L4["新しい構成要素"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

### 2.2. コンポーネント配置

矢印 A → B は、Go のパッケージ A が B を import することを表す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CMD["cmd/decide"]
    DEC["internal/decide"]
    PM["internal/planmarker"]
    RUN["internal/cmdrunner"]
    TN["internal/tasknaming"]
    CHIEF["internal/chief"]

    CMD --> DEC
    DEC --> PM
    DEC --> RUN
    DEC --> TN
    CHIEF -->|"PR-4 から"| PM
    CHIEF --> RUN
    CHIEF --> TN

    class CMD,DEC,PM newpkg
    class RUN,TN process
    class CHIEF enhanced

    subgraph Legend["Legend"]
        L1["既存のパッケージ"]
        L2["変えるパッケージ"]
        L3["新しいパッケージ"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

-   `internal/cmdrunner` と `internal/tasknaming` は、標準ライブラリだけに依存する（`go list -deps` で、リポジトリの中のパッケージは自分だけである）。`internal/planmarker` も、標準ライブラリだけに依存させる。そのため、起動スクリプトが取り出す一覧は、決定 11 の一覧で閉じる。
-   `internal/planmarker` は `internal/chief` を import しない。`chief` が `planmarker` を使う向きだけである（決定 4）。

### 2.3. データフロー

`/runpr` の COVERAGE を例に、1 回の呼び出しの流れを示す。ほかの呼び出し元も、3 行目のサブコマンドと引数が違うだけである。矢印 A → B は、A が B を呼ぶか、B に結果を返すことを表す。

```mermaid
sequenceDiagram
    participant A as エージェント（手順）
    participant G as git
    participant L as 起動スクリプト
    participant B as go build
    participant D as decide

    A->>G: rev-parse --verify 'refs/remotes/origin/main^{commit}'
    G-->>A: 解決したコミット C
    A->>G: --no-replace-objects show C:.claude/commands/_lib/decide-launcher.sh
    G-->>A: 起動スクリプト（スクラッチパッドに書く）
    A->>L: bash 起動スクリプト（実行の名前と C）review-records coverage 引数
    L->>L: env -i で起動し直す・go の有無と一時ディレクトリを確かめる
    alt go がない・一時ディレクトリに書けない
        L-->>A: 終了コード 3、標準エラーに理由
    else 取り出しに進む
        L->>G: ls-tree -r -z --full-tree C -- go.mod cmd/decide …
        L->>G: cat-file blob（ファイルごと）
        alt git が失敗する・受け付けない項目がある
            L-->>A: 終了コード 2
        else 書き込みに失敗する・go build が失敗する
            L-->>A: 終了コード 3、標準エラーに理由
        else ビルドが成功する
            L->>B: 隔離した環境で go build
            B-->>L: decide のバイナリ
            L->>D: decide（内部の引数で C）review-records coverage …
            D->>G: 固定の環境で plumbing を読む（origin/main は C）
            D-->>L: 標準出力（ALL か PARTIAL と件数）と終了コード
            L-->>A: decide の標準出力と終了コード（0・1、ほかは 2）
        end
    end
    A->>A: 3 なら止まる。ほかは今の規則で読む（0 以外は PARTIAL）
```

どの経路でも、起動スクリプトは終わる前に一時ディレクトリを消す（3.1.2）。

## 3. コンポーネント設計 (Component Design)

### 3.1. 起動スクリプト `decide-launcher.sh`（F-001、AC-02〜AC-06・AC-15、決定 1・7〜11・15）

#### 3.1.1. 置き場所と呼び出しの形

置き場所は `.claude/commands/_lib/decide-launcher.sh` である。今のスクリプトと同じく、手順が解決したコミットから `git --no-replace-objects show` で取り出し、作業ツリーの外のスクラッチパッドに書いて走らせる。

```text
bash <launcher> --run <run-id> <commit> <subcommand> [<argument>...]
```

-   **`--run <run-id>`:** コマンドの実行の名前（決定 21）。`[A-Za-z0-9._-]` の 1〜64 文字で、`.` で始まらない。手順が、コマンドの 1 回の実行ごとに決め、同じ実行の呼び出しのすべてに同じ値を渡す（3.5.1）。起動スクリプトは、キャッシュの根の下のこの名前のディレクトリを `GOCACHE` にする。名前が偶然ほかの実行と同じになっても、キャッシュは中身の値で引き、並行して使えるので、判定は変わらない。

-   **`<commit>`:** 解決したコミットの 40 桁の小文字の 16 進である。起動スクリプトは、これが commit のオブジェクトであることを確かめ、このコミットのツリーだけを取り出す。`refs/remotes/origin/main` を自分では読み直さない。手順が起動スクリプトを取り出したコミットと、ビルドするコミットと、`decide` が判定に使うコミットを、同じにするためである（AC-02、決定 15）。
-   **`<subcommand>` とその後の引数:** そのまま `decide` に渡す。起動スクリプトは、サブコマンドの名前を確かめない。モードを知らないままにして、判定の契約を変えるとき（#1228）に、起動スクリプトを変えずに済むようにするためである。
-   **bash の版:** 起動スクリプトは bash 3.2 で動く。macOS の `/bin/bash` で動かせるようにし、`make test` の bash 4 の要件を外すためである（AC-21）。

#### 3.1.2. 処理の順序

1.  **環境の隔離:** `env -i` で `PATH`・`HOME`・`TMPDIR` だけを残して起動し直す。今のスクリプトと同じ形である（`.claude/commands/_lib/review-records.sh:275-286`）。
    -   `GIT_` の変数を除く。
    -   取り出しの git には、次の環境変数と `--no-pager --no-replace-objects` を与える。`GIT_CONFIG_NOSYSTEM=1`・`GIT_CONFIG_GLOBAL=/dev/null`・`GIT_ATTR_NOSYSTEM=1`・`GIT_NO_REPLACE_OBJECTS=1`・`GIT_GRAFT_FILE=/dev/null`・`GIT_NO_LAZY_FETCH=1`・`GIT_ALLOW_PROTOCOL=`（空）・`GIT_TERMINAL_PROMPT=0`・`GIT_OPTIONAL_LOCKS=0`。
    -   `GIT_NO_LAZY_FETCH=1` と空の `GIT_ALLOW_PROTOCOL=` は、部分クローンで足りないオブジェクトをネットワークから取りに行かないためである（AC-04。`GIT_NO_LAZY_FETCH` 未対応の古い Git でも transport を抑止する）。足りないときは、取り出しの失敗になる。
    -   取り出しの git にも、`cmdrunner.GitHardening` と同じ `-c` の値（`core.fsmonitor=false` など、`internal/cmdrunner/git.go:19-30`）を与え、エージェントが書ける `.git/config` の設定がコマンドを起動しないようにする。`ls-tree` と `cat-file blob` の出力は、属性と変換の設定に左右されない（決定 8）。
2.  **終了コードの初期値:** 終了コードを持つ変数を `2` で始める。`decide` の終了を待った結果だけが、これを変える。シグナル（`INT`・`TERM`・`HUP`）で終わる経路も `2` で終わる。`0`・`1` で終わるのは、`decide` が `0`・`1` で終わったときだけである。シグナルを受けたときは、走らせている子（`go build` か `decide`）を止めてから、一時ディレクトリを消す。
3.  **引数の確かめ:** 最初の 2 つの引数が `--run <run-id>` でないとき、`<run-id>` がその形でないとき、`<commit>` が 40 桁の小文字の 16 進でないとき、commit のオブジェクトでないとき、サブコマンドがないときは、起動の失敗（`2`）にする。
4.  **`go` の有無:** `go` が `PATH` にないときは、ビルドの失敗（`3`、理由 `no-go`）にする。取り出しより前に確かめ、Go のない環境で git を起動しないようにする。
5.  **一時ディレクトリ:** 呼び出し元の `TMPDIR`（なければ `/tmp`）の下に、`mktemp -d` で作る。
    -   作れないとき、または作ったディレクトリに書けないとき（試しにファイルを 1 つ書いて確かめる）は、ビルドの失敗（`3`、理由 `temp-dir`）にする。サンドボックスがディレクトリの作成を許して、ファイルの書き込みを拒む場合を含む（AC-15）。
    -   作ったディレクトリが作業ツリーか git のディレクトリの中にあるときも、`3`（理由 `temp-dir`）にする。作業ツリーにファイルを作らないためである（AC-03）。
    -   すべての経路（正常の終わり、失敗、シグナル）で消す。`SIGKILL` で殺されたときは残る。これは受け入れ、起動スクリプトは、ほかの呼び出しの一時ディレクトリを掃除しない。ほかの呼び出しが使っているディレクトリを消すおそれがあるためである。掃除するのは、下の片付けの、キャッシュの根の下の実行のディレクトリだけである。
    -   **キャッシュの根:** `${TMPDIR:-/tmp}/decide-launcher-cache-<uid>`（`<uid>` は `id -u` の値） がなければ、モード `0700` で作る。作るのに失敗したときは、ほかの呼び出しが同時に作った場合があるので、あるかどうかから確かめ直す。あれば、シンボリックリンクでないディレクトリで、利用者自身が所有し、ほかの利用者が書き込めず、作業ツリーと git のディレクトリの外にあることを確かめる。満たさないとき、作れないとき、書けないときは、ビルドの失敗（`3`、理由 `temp-dir`）にする。名前に `<uid>` を入れるのは、`TMPDIR` がなく、`/tmp` をほかの利用者と共有する環境で、先に作った利用者の根にほかの利用者が阻まれないようにするためである。
    -   **実行のディレクトリ:** 根の下の `<run-id>` のディレクトリがなければ作り（作るのに失敗したときは、根と同じく確かめ直す）、あれば根と同じ条件を確かめる。そのうえで、使った印として、そのディレクトリ自身の更新時刻を現在の時刻にする。Go のキャッシュへの書き込みは、ディレクトリの直下の更新時刻を変えるとは限らないので、この印が要る。同じ実行の 2 つの呼び出しが同時に使っても、Go のビルドキャッシュは並行して使えるので、排他をしない。
    -   **`TMPDIR` の前提:** 同じ実行の中で `TMPDIR` を変えない。変えると、別の根で空のキャッシュからビルドする。判定は変わらないが、元の根は、後でその `TMPDIR` で呼ばれるまで片付かない。
    -   **片付け（GC）:** 自分の実行のディレクトリに印を付けた後、根の直下の項目のうち、次のすべてに当たるものを消す。
        -   自分の実行のものでない。
        -   名前が実行の名前の形である。
        -   シンボリックリンクでないディレクトリで、利用者自身が所有し、ほかの利用者が書き込めない。
        -   ディレクトリ自身の更新時刻が、ちょうど 1440 分より前である（`find` の `-mmin +1440` に当たる）。

        消すときは、根の絶対パスに名前をつないだ絶対パスを、`--` の後に渡す。シンボリックリンクはたどらない。片付けの出力（標準出力と標準エラー）は捨て、失敗しても終了コードは変えない。ビルドの失敗のときに、報告に出す標準エラーの 1 行目を、片付けの警告で押しのけないためである。
    -   **使っている最中の実行を消したとき:** 消えるのは、その実行が 24 時間呼ばれなかった後だけである。次の呼び出しはディレクトリを作り直し、空のキャッシュからビルドする。片付けとちょうど重なったビルドが失敗したときは、`3` で止まる。このときの対処は、コマンドを走らせ直すことである。
6.  **取り出し:** 3.1.3 のとおりに行う。失敗は、次の 2 つに分ける。
    -   git が失敗したとき、受け付けない項目があったときは、起動の失敗（`2`）にする（AC-12 の「取り出しの失敗」）。
    -   ファイルかディレクトリを書けなかったときは、ビルドの失敗（`3`、理由 `temp-dir`）にする（AC-15）。
7.  **ビルド:** 3.1.4 の環境で `go build` を走らせる。失敗は、ビルドの失敗（`3`、理由 `go-build`）にする（決定 10）。
8.  **実行:** `decide` を、C を内部の引数に置いて走らせる（決定 15）。ビルドしたバイナリを起動できないとき（シェルの終了コード `126`・`127`。一時ディレクトリが `noexec` のとき、サンドボックスが実行を拒むときなど）は、ビルドの失敗（`3`、理由 `exec`）にする。`decide` は `126`・`127` で終わらないので、起動できなかったことと区別できる。
    -   環境: `env -i` で `PATH`・`HOME`・`TMPDIR`（呼び出し元の値）だけを渡す。
    -   標準入力: `/dev/null`。
    -   作業ディレクトリ: 呼び出し元の作業ディレクトリ。
    -   標準出力と標準エラー: そのまま通す。
9.  **後始末と終了:** 一時ディレクトリを消し、3.1.5 の終了コードで終わる。消すのに失敗したときは、標準エラーに書くが、終了コードは変えない。判定はすでに出ており、残ったディレクトリは信頼の境界に関わらないためである。

#### 3.1.3. 取り出し（決定 8・11）

-   **一覧:** `git ls-tree -r -z --full-tree <commit> -- go.mod cmd/decide internal/decide internal/planmarker internal/cmdrunner internal/tasknaming` の項目を読む。`--full-tree` は、作業ディレクトリがリポジトリの下の階層でも、パスをツリーの頂点から読むためである。付けないと、下の階層からは何も出ずに終了コード 0 になる。
-   **取り出す項目:** モードが `100644` か `100755`、種類が `blob` で、パスが `go.mod` であるか、上の 5 つのディレクトリの直下の `.go` ファイルで `_test.go` でないものだけである。サブディレクトリ（`internal/cmdrunner/testutil` など）は取り出さない。
-   **受け付けない項目:** 一覧の対象のパスに次のどれかがあるときは、取り出しの失敗にする。`go.mod` がないときも同じである。
    -   `[A-Za-z0-9._/-]` のほかの文字を含むパス。
    -   `.` か `..` の要素を持つパス。
    -   シンボリックリンク（`120000`）とサブモジュール（`160000`）。
-   **書き出し:** 中身は `git cat-file blob <oid>` で書き出す。ファイルは、すでにあれば失敗する形で作る。大文字と小文字だけが違う 2 つの項目が、大文字と小文字を区別しないファイルシステムで、黙って上書きし合わないようにするためである。

#### 3.1.4. ビルドの環境（AC-04・AC-05、決定 9）

`go build` は、次の環境変数だけを持つ環境で走らせる。呼び出し元から届くのは、`PATH` と `TMPDIR` だけである。

| 変数 | 値 | 理由 |
|---|---|---|
| `PATH` | 呼び出し元の値 | `go` と、`go` が起動するツールを見つける |
| `TMPDIR` | 呼び出し元の値 | 一時ディレクトリの親 |
| `HOME` | `<一時ディレクトリ>/home`（telemetry `mode` に `off` を事前配置） | 利用者の telemetry 設定を読まず、デタッチ子プロセスの書き込みと後始末の競合も防ぐ（決定 9） |
| `GOPATH` | `<一時ディレクトリ>/gopath` | 利用者の `GOPATH` に書かない |
| `GOCACHE` | キャッシュの根の下の `<run-id>` のディレクトリ | コマンドの 1 回の実行の中だけで共有するビルドキャッシュ（決定 21） |
| `GOTMPDIR` | `<一時ディレクトリ>/work` | `go` の作業用のファイルも、起動スクリプトが消すディレクトリに置く |
| `GOTOOLCHAIN` | `local` | toolchain を取得しない |
| `GOENV` | `off` | 利用者の Go の環境の設定ファイルを読まない |
| `GOFLAGS` | 空 | 呼び出し元の選択肢を届かせない |
| `GOPROXY` | `off` | モジュールを取得しない |
| `GOWORK` | `off` | 一時ディレクトリの親にある `go.work` を読まない |
| `CGO_ENABLED` | `0` | C のコンパイラを起動しない |

-   **選択肢:** `go build -trimpath -buildvcs=false -o <一時ディレクトリ>/decide ./cmd/decide` で走らせる。`-buildvcs=false` は、ビルドが git を起動しないようにするためである。
-   **届かない変数:** `GOROOT`・`GOCACHEPROG`・`GOEXPERIMENT`・`GODEBUG` などの呼び出し元の値は、`env -i` で届かない（AC-05）。
-   **`$GOROOT/go.env`:** `GOENV=off` でも、`go` は `$GOROOT/go.env` を読む。例えば Homebrew の Go のこのファイルは、`GOTOOLCHAIN` と `GOPROXY` を設ける。表の空でない値は環境変数なので、このファイルの同じ変数より優先する。ただし、`go` は空の環境変数を設けていないものとして扱うので、空の値（`GOFLAGS`）は、このファイルの `GOFLAGS` を打ち消さない（2026-11-30 に、`go.env` が `GOFLAGS` を設ける `GOROOT` の写しで確かめた）。このファイルが `GOFLAGS` や表にない変数を設けることは、`GOROOT` を信頼するという、要件書 4.2 が受け入れた危険の範囲に含める。
-   **`go.work`:** 2026-11-30 に手元で、一時ディレクトリの親に `go.work` を置いて確かめた。`GOWORK=off` を付けないと `go env GOWORK` はその `go.work` を指し、付けると読まない。
-   **版の管理のシム:** `asdf`・`mise`・`goenv` などの `PATH` のシムは、`HOME` の下の設定で Go の版を選ぶ。`HOME` を置き換えると、シムは失敗するか、違う版を選びうる。失敗すればビルドの失敗（`3`）で止まる。違う版が `go.mod` の版以上ならビルドは成功し、判定は変わらない。古ければ `go-build` で止まる。この振る舞いは、シムを入れた環境では確かめていないので、報告の対処に「シムを使っているときは、`PATH` の初めに Go の本体を置く」と書く（3.5.2）。

#### 3.1.5. 終了コードと標準エラー（AC-12・AC-15、決定 7）

| 終了コード | 意味 | 標準出力 | 呼び出し元の扱い |
|---|---|---|---|
| `0`・`1` | `decide` が終えた | `decide` の出力 | 今のスクリプトの終了コードとして読む（AC-07） |
| `2` | 起動か実行の失敗（引数の誤り、git の失敗、受け付けない項目、`decide` が `0`・`1` 以外で終わった、シグナル） | 何もないか、`decide` が途中まで書いたもの | 今のスクリプトの失敗と同じ安全側の判定（AC-12） |
| `3` | ビルドの失敗（`go` がない、一時ディレクトリに書けない、`go build` の失敗、ビルドしたバイナリを起動できない） | 何も書かない | その呼び出しで止まり、対処を報告する（AC-15） |

-   **ビルドの失敗の標準エラー:** 1 行目は `decide-launcher: build failed: <理由>` である。`<理由>` は `no-go`・`temp-dir`・`go-build`・`exec` のどれかで、`go-build` のときは、その後に `go` の標準エラーをそのまま続ける。
-   **起動か実行の失敗の標準エラー:** 1 行目は `decide-launcher: ` で始まり、理由の文が続く。
-   **混ざらないこと:** どの呼び出し元も、今は `0` 以外を失敗として読む（3.5.2）。そのため、`2` は今の読み方のまま安全側になる。`decide` が契約として返すのは `0` か `1` だけで、それ以外は起動スクリプトが `2` に正規化するので、起動スクリプトの `3` は `decide` の終了コードと混ざらない。

#### 3.1.6. 起動スクリプトがしないこと

-   判定をしない。モード・記録の行・計画書・`_context.md` を読まない。
-   作業ツリーにファイルを作らず、変えない（AC-03）。書くのは一時ディレクトリとキャッシュの根の中だけで、ビルドしたバイナリも、`PATH` が見つける場所には置かない。
-   ネットワークに接続しない（AC-04）。
-   `refs/remotes/origin/main` を読み直さない（3.1.1）。`/fixpr` が Fix エージェントの後で ref を読み直して比べる確かめは、今と同じく手順が行う（AC-02、`.claude/commands/fixpr.md:718-724`）。

### 3.2. 判定のツール `decide`（F-001・F-002・F-003、AC-01・AC-07〜AC-14、決定 3・12・15・17）

#### 3.2.1. サブコマンドと契約

| サブコマンド | 移す元 | 引数（サブコマンドの後） | 契約の本文（PR-3 までの正本） |
|---|---|---|---|
| `review-records` | `review-records.sh` | `coverage <LAST_REVIEWED> <HEAD> [<PLAN>]`、`unreviewed <HEAD> [<PLAN>]`、`cross-check <ENTRY> <HEAD> <PLAN> [<SIDE>]`、`fable …`（`cross-check` の別名）、`review-range <HEAD> <PLAN> <SIDE>` | `review-records.sh` の冒頭の注記（`:1-273`）と、それを読む手順の文書 |
| `high-review` | `high-review-decision.sh` | `<PLAN> <TARGET> <BASE>` | `high-review-decision.sh` の冒頭の注記（`:1-40`）と `.claude/commands/_lib/high-review.md` の「Entry 1」 |
| `adr-candidates` | `adr-correction-candidates.sh` | `[<path-file>...]` | `adr-correction-candidates.sh` の冒頭の注記（`:1-66`）と `.claude/commands/fixpr.md:705-746` |

-   **対象のモード:** それぞれのスクリプトを消す PR（PR-3）の基点の `origin/main` にあるすべてのモードである（AC-01・AC-08）。PR-1・PR-2 は、その PR の基点のモードを移し、PR-3 の計画で、基点のスクリプトとテストの入力をもう一度比べて、差があれば PR-3 の前に `decide` に移す（3.4）。上の表の引数は `c2348bc3` の形で、`cross-check` の 4 つ目の引数 `<SIDE>` と `review-range` は、タスク 0131 の PR-1 がすでに足した。0131 の PR-2 は、呼び出し元に `<SIDE>` を足し、パターンの重なりの検査を足す（3.4）。
-   **出力と終了コード:** 各モードの標準出力の行の形と、終了コードの意味は、今のスクリプトと同じである（AC-07）。失敗の形も同じである。例えば、`review-records` の `coverage` は `PARTIAL` だけを書いて `1` で終わり、`high-review` は `RUN` を書いて `0` で終わり、標準エラーに理由を書く（`.claude/commands/_lib/high-review-decision.sh:23-27`）。引数の誤りも、各モードの契約の失敗にする。`high-review` は、引数の誤りでも `RUN` を書いて `0` で終わる。そのため、Go の `flag` パッケージの既定の使い方の誤りの処理（終了コード 2 で終わる）は使わない。
-   **終了コードの範囲:** `decide` が契約として返すのは `0` か `1` だけである。知らないサブコマンドは、標準エラーに理由を書いて `1` で終わる。呼び出し元は決まったサブコマンドしか渡さないので、手順の中では起きない。
-   **ファイルの書き込み:** `decide` はファイルを書かない。今のスクリプトの契約（「writes no file」）と同じである。
-   **契約の本文の置き場所（決定 17）:** PR-1・PR-2 では、各サブコマンドを実装する Go のソースの冒頭の注記に、スクリプトの注記と同じ内容を置く。PR-3 で、これを正本にし、次を改める。
    -   スクリプトの注記を指す文（`.claude/commands/_lib/cross-check-review.md:177`、`high-review.md:52`、`local-cli-review.md:323`、`_context.md:97`、`fixpr.md:707`）。
    -   要件書 4.2 が指す注記の読み替え（PR-3 の説明に書く）。
    -   `dev_tools.md` の Rule 4 の、契約の書かれている場所の一覧（`docs/dev/conventions/dev_tools.md:65-72`）。

#### 3.2.2. 型と入口

`cmd/decide` は、自分のプロセスの `PATH`・`HOME`・`TMPDIR` と引数を `internal/decide` の入口に渡し、その戻り値で終わるだけである。入口の形を次に示す（名前は計画で確かめる）。

```go
// Invocation is one run of the decision tool, as the launcher starts it.
type Invocation struct {
	OriginMain string    // the resolved commit, 40 lowercase hex; used as origin/main
	Args       []string  // the subcommand and its arguments
	Dir        string    // the working directory the tool was started in
	Path       string    // the caller's PATH
	Home       string    // the caller's HOME
	TmpDir     string    // the caller's TMPDIR
	Stdout     io.Writer
	Stderr     io.Writer
}

// Run runs one subcommand and returns the exit status, 0 or 1. It writes no
// file, never reads standard input, and connects to no network.
func Run(ctx context.Context, inv Invocation) int
```

-   **内部の引数:** 起動スクリプトから `cmd/decide` への C の渡し方（例えば、サブコマンドの前に置く 1 つの引数）は、起動スクリプトと `cmd/decide` の間だけの取り決めで、呼び出し元の契約に含めない。どちらも同じコミットから作られるので、両者の版が食い違うことはない。
-   **環境:** `decide` は、プロセスの環境の一覧（`os.Environ`）を読まない（決定 12）。
-   **テスト:** テストは `Run` を、試験用のリポジトリを `Dir` にして直接呼ぶ。プロセスの作業ディレクトリと環境変数を変えないので、テストを並列に走らせられる。
-   **公開する名前:** サブコマンドごとの判定は、`internal/decide` の中の公開しない関数に置く。手順から見える契約は、`Run` の引数と出力と終了コードだけである。

#### 3.2.3. git の読み方（AC-10・AC-11・AC-14、決定 12・15）

-   **作業ツリーの頂点:** 各サブコマンドは、今のスクリプトと同じく、`Dir` から `git rev-parse --show-toplevel` で作業ツリーの頂点を求め、そこで git を走らせる（例: `high-review-decision.sh:94-95`）。`adr-candidates` の `<path-file>` の引数は、先に `Dir` を基準に絶対パスにする。
-   **`origin/main`:** `Invocation.OriginMain` を使う。`refs/remotes/origin/main` を読み直さない（決定 15）。今のスクリプトが ref から読むもの（`_context.md`、merge-base、`origin/main..HEAD` の範囲、`adr-candidates` の `origin-main` の行とツリー）は、すべて C から読む。
-   **環境:** git の子プロセスの環境は、`Invocation` の `Path`・`Home`・`TmpDir` に、固定の値を足して組み立てる。
    -   固定の値は、`GIT_CONFIG_NOSYSTEM=1`・`GIT_CONFIG_GLOBAL=/dev/null`・`GIT_ATTR_NOSYSTEM=1`・`GIT_TERMINAL_PROMPT=0`・`GIT_OPTIONAL_LOCKS=0`・`GIT_NO_REPLACE_OBJECTS=1`・`GIT_GRAFT_FILE=/dev/null`・`GIT_NO_LAZY_FETCH=1`・`GIT_ALLOW_PROTOCOL=`（空）・`LC_ALL=C` である。
    -   今のスクリプトとの違いは 2 つある。どちらも、要件書の決定（replace ref と graft は効かない）と AC-04 による、意図した変更である。
        -   **`GIT_GRAFT_FILE=/dev/null`:** 今は `review-records.sh` だけが設けている（`:294`）。`high-review-decision.sh:61` と `adr-correction-candidates.sh:90-91` は設けていない。
        -   **`GIT_NO_LAZY_FETCH=1`・`GIT_ALLOW_PROTOCOL=`（空）:** 今は `high-review-decision.sh` だけが `GIT_NO_LAZY_FETCH=1` を設けている（`:61`）。部分クローンで足りないオブジェクトは、古い Git を含めネットワークから取らずに git の失敗（AC-14）にする。完全なクローンでは、結果は変わらない。
-   **サブコマンドごとの守り:** 今の各スクリプトの守りは、すべて、そのサブコマンドに移す。
    -   `cmdrunner.GitHardening` の大域の選択肢（`--no-replace-objects` を含む）を使う。
    -   各スクリプトの `GIT_OVERRIDES` の `-c` の値（例: `review-records.sh:296-`）を使う。
    -   各 git のコマンドの選択肢を使う。例えば `adr-candidates` の `diff` の `--no-ext-diff --no-textconv --no-renames --no-relative --ignore-submodules=none` である（`adr-correction-candidates.sh:169-170`）。
    -   `adr-candidates` の属性の守りを使う。空のツリーを `GIT_ATTR_SOURCE` にすること、git が `--attr-source` を受け付けるかを先に確かめて、受け付けなければ失敗すること、`info/attributes` が空でないと失敗すること（`adr-correction-candidates.sh:155-164`）である。
-   **バイト列:** コミットメッセージ・計画書・`_context.md`・git の出力は、バイト列のまま比べる。UTF-8 として置き換えない。行の長さに上限がある読み方（`bufio.Scanner` の既定）は使わず、出力を全部読んでから分ける。行末の CR は落とさない（AC-11）。
-   **大きさ:** `cmdrunner.Options` の `MaxOutput` は 0（上限なし）にする。今のスクリプトは出力をすべて読むので、上限を置くと判定が変わりうるためである（要件書 4.2）。
-   **git の失敗:** git のコマンドが失敗したときは、その値を判定に使わず、そのモードの契約の失敗で終える（AC-14）。例えば、`git merge-base --is-ancestor` は、終了コード `0` を「祖先である」、`1` を「祖先でない」と読み、ほかの終了コード（128 など）は失敗にする。この区別は、`cmdrunner.ExitError` の `Code` で行う。

#### 3.2.4. 「Harness model mapping」の表の読み方

-   **置き場所:** 表の構文解析は、`internal/decide` の 1 か所に置き、`review-records` と `high-review` の両方が使う（要件書 4.5）。今は 2 つのスクリプトに写しがあり（`review-records.sh:348`・`high-review-decision.sh:119` の `parse_harness_mapping`）、共通のテスト入力（`cmd/yt2column/harness_mapping_cases_test.go`）で同期を保っている。
-   **規則:** 今と同じく、`_context.md` の「Harness model mapping」の「Strict grammar」に従う。`_context.md` は C のツリーから読む。フェンスの追跡は、共有の読み取りの行の読み方（3.3.2）を使う。
-   **置かない場所:** 表は `chief` が使わないので、共有の読み取りには置かない。

### 3.3. 共有の読み取り `internal/planmarker`（決定 4・14・20、申し送り H-02）

#### 3.3.1. 置くもの

次の表の読み方を置く。今は、同じ読み方がスクリプトと `internal/chief` に分かれてある。

| 置くもの | 今の `chief` の実装 | 今のスクリプトの実装 |
|---|---|---|
| フェンスを印にした行の読み方（3 つ以上の `` ` `` か `~` の印、閉じないフェンス） | `internal/chief/task.go:182-230`（`docLines`・`fencedLines`・`fenceMarker`）。`statusCells`（`:90`）・`ParsePlan`（`:546`）・`internal/chief/routing.go:57` も使う | `high-review-decision.sh` の `locate_value`、`review-records.sh` の `plan_lines`（`:639`）、両スクリプトの表の読み方 |
| 古い値の表（part 4）の読み方 | `internal/chief/task.go:272-319`（`ParseOldValues`） | `high-review-decision.sh` の `old_value_table`（`:380-406`） |
| 対象の節（PR マーカーの節、または §3 の `PR 構成`）の区切りと、欄名を引数にした値の行の読み方（part 2・3） | `internal/chief/task.go:362-454`（`locateField`・`readRequirement`）。`readAutoSend`（`:474`）も同じ読み方を別の欄名で使う | `high-review-decision.sh` の `locate_value`、`review-records.sh` の節の見出しの照合（`:658`） |
| PR の進み具合のチェックボックスの行の種類（`グリーンゲート…`・`PR を作成した`・`PR がマージされた`・`次のブランチへ切り替えた…`）と、その印の状態 | `internal/chief/task.go:628-653`（`progress`）が、作成とマージの行を数える | `review-records.sh` の `checkbox_only`（`:692`）が、2 つの版の差分で 4 つの行を照合する（`:724-757`） |

-   **読み方の基準:** 読み方は、今のスクリプトの契約に合わせる（AC-08）。`chief` の今の実装は移し先の形を作る土台に使うが、両者が違うときはスクリプトに合わせる。今の一致のテストが確かめるのは、区分（`NONE value-low`・`NONE value-absent`・`RUN`）だけである（`internal/chief/markers_parity_test.go:22-33`）。
-   **チェックボックス:** 共有するのは、行がどのチェックボックスか、印が何かの読み方だけである。`progress` の数え方と、`checkbox_only` の 2 つの版の比べ方は、それぞれ `chief` と `internal/decide` に残す。目的が違う読み方だからである。
-   **残すもの:** `chief` だけが使う読み方（自動送信の欄の値の解釈、ステップの読み方、`対応 issue` の行）は `chief` に、`decide` だけが使う読み方（記録の行、表の読み方）は `internal/decide` に置く。
-   **日本語のリテラル:** 計画書と一致させる日本語のリテラル（`作成ポイント`・`PR 構成`・`**実装モデル要件**: `・チェックボックスの文）は、`internal/planmarker` だけに置く。`internal/decide` には、日本語のリテラルを置かない（3.6.2）。`chief` だけが使う欄名（`**自動送信**: ` など）は、`chief` に残る。

#### 3.3.2. 入口の形

公開する名前の形を次に示す。型の細部は計画で決める。

```go
// Line is one line of a Markdown document, with whether a code fence holds it.
type Line struct{ /* unexported */ }

func (l Line) Text() []byte
func (l Line) Fenced() bool

// Lines splits doc into lines by the fence rule; unclosed reports a fence the
// document never closes.
func Lines(doc []byte) (lines []Line, unclosed bool)

// Target names where a plan holds a PR's values: a PR marker's number, or the
// single-PR record of a plan without markers.
type Target struct{ /* unexported */ }

// ParseTarget accepts "single" or a decimal PR number with no leading zero,
// of any length, as high-review-decision.sh does.
func ParseTarget(s string) (Target, error)

// Place is the outcome of looking for a field line of a target.
type Place int

const (
	PlaceValue     Place = iota // one field line in the target's section
	PlaceAbsent                 // the section has no field line
	PlaceNoSection              // the plan has no section for the target
	PlaceMultiple               // two places could hold the field
)

// LocateField finds the line of field (such as "**実装モデル要件**: ") for
// target and returns the place and the rest of the line, trimmed.
func LocateField(plan []byte, target Target, field []byte) (Place, []byte)

// OldValues maps the old implementation model values to the current ones,
// read from _context.md's PR marker conventions, part 4.
type OldValues struct{ /* unexported */ }

func ParseOldValues(contextDoc []byte) OldValues

// Reading is a plan's implementation model requirement for one target.
type Reading struct{ /* unexported */ }

func ReadRequirement(plan []byte, target Target, old OldValues) Reading
func (r Reading) Place() Place
func (r Reading) Value() (value string, ok bool) // high, standard+high-review, or low
func (r Reading) Written() []byte              // the text as written

// Checkbox is the kind of a PR progress checkbox line.
type Checkbox int

// ReadCheckbox reports whether line is a PR progress checkbox line, of which
// kind, and its mark.
func ReadCheckbox(line []byte) (kind Checkbox, mark byte, ok bool)
```

-   **4 つの場所:** `Place` の 4 つの値は、`high-review-decision.sh` が分ける 4 つの結果である（`:466-486`）。値の行がない節を、HEAD の計画書では失敗とし、`origin/main` の計画書では値なしと読むのは、呼び出し側（`decide`）の判定である。
-   **名前:** `Reading` は、`chief` の今の `Requirement`（`internal/chief/task.go:235`）・`RequirementReading`（`:259`）と名前が重ならないようにした。PR-4 で、`chief` の読み取りの型（古い値の表など）を `planmarker` の型に置き換える。`chief` の `Requirement`・`RequirementReading` は、`chief` がモデルの振り分けに使う分類として残し、`planmarker` の `Reading` から作る（1.6 の決定 4）。
-   **`ParseOldValues`:** 今のスクリプトの `old_value_table` と同じく、失敗を返さない。読めない `_context.md` を失敗にするのは、表の読み方（3.2.4）の側である。

#### 3.3.3. `chief` への影響

-   **時期:** `chief` の切り替えは PR-4 で行う（決定 6）。PR-1〜PR-3 の間は、`chief` の読み方はそのままで、2 つの読み方が並ぶ（決定 14）。
-   **入れ直し:** PR-4 の後、利用者は `make install-chief` で `chief` を入れ直す。`chief` の引数・出力・終了コード（`docs/dev/chief_architecture.md`）は変えないので、プロトコル番号は上げない。
-   **日本語のリテラルの例外:** `CLAUDE.md` の「Go Idioms」は、`chief` の計画書の読み取り（`internal/chief/task.go`）にも日本語のリテラルの例外を当てている（`CLAUDE.md:1138-1157`）。この範囲を、PR-4 で、`chief` に残るリテラル（`**自動送信**: `・`ステップ`・`対応 issue: ` など）に狭める。`CLAUDE.md:1156` の「`high-review-decision.sh`, whose reading the tool's must match」は、PR-3 で `internal/planmarker` を指す形に改める。

### 3.4. タスク 0131 の後の対象

実装は、タスク 0131 のすべての PR がマージされた後に始める（AC-24）。そのとき、0131 の PR-2 によって、次が `origin/main` にある見込みである（[0131 実装計画書](../0131_cross_check_light_role/03_implementation_plan.md) の PR-2 のステップ）。

-   `review-records.sh` の、重い側と軽い側のパターンの重なりの検査（ステップ 2-1）。
-   `cross-check-review.md` の「The validity decision」の呼び出しへの `<SIDE>` の追加（ステップ 2-2）と、`task-pr-handoff.md` Part B step 3 のやり直しへの `<SIDE>` の追加（ステップ 3-2）。
-   新しいコマンド `.claude/commands/crosscheck.md` の、`review-range` の呼び出し（ステップ 4-1）。

PR-1 と PR-3 の計画では、それぞれの基点の `origin/main` の 3 つのスクリプトとその呼び出し元とテストの入力を、もう一度数え直す。本書の数（1.4・3.5）と違うときは、計画書に記録して、基点のものに従う。

### 3.5. 呼び出し元の手順（F-003・F-004、AC-09・AC-12・AC-13・AC-15・AC-16・AC-18、決定 1・7・13・16・18）

#### 3.5.1. 呼び出しの形

呼び出し元は、今と同じく 3 行を別々のコマンドとして書く。2 行目で取り出すファイルと、3 行目の形だけが変わる。`/runpr` の COVERAGE の例を示す。

```bash
git rev-parse --verify 'refs/remotes/origin/main^{commit}'
git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
bash <launcher> --run <command-run> <origin-main-commit> review-records coverage <LAST_REVIEWED> <HEAD> [<PLAN>]
```

-   `<origin-main-commit>` は、1 行目が出した ID である。2 行目と 3 行目の両方に、同じ値を書く。
-   `<command-run>` は、コマンドの実行の名前である（起動スクリプトの注記が `<run-id>` と呼ぶ引数。手順の文書では、Antigravity のアダプタが書き出すファイルの接頭辞 `<run-id>` と区別するために、この名前で書く）。コマンドの 1 回の実行の最初の判定の呼び出しの前に、コマンドの名前と UTC の時刻と 16 進 8 桁の乱数から 1 度決め（例: `mkarch-20261130T120000Z-3f9a0c21`。1.6 の決定 2）、その実行の間はセッションの文脈に持って、同じ値を渡す。次の実行では、新しい名前を決める（決定 21）。キャッシュのディレクトリを作るのも片付けるのも起動スクリプトなので、手順はディレクトリを作らない。この規則と 3 行の形、終了コード `3` の読み方は、新しい共有の文書 `.claude/commands/_lib/decide-tool.md` に 1 度だけ書き、各呼び出し元はそれを指す。
-   `/fixpr` の ADR の照合では、2 行目に `--no-replace-objects` を足す（決定 13）。`2> <error-file>` で標準エラーを残す形は変えない。
-   今の呼び出し元と、切り替えた後の 3 行目は、次のとおりである。

| 呼び出し元（`c2348bc3`） | 切り替えた後の 3 行目 |
|---|---|
| `.claude/commands/_lib/task-pr-handoff.md:229-231`（Part B step 2.5） | `bash <launcher> --run <command-run> <origin-main-commit> review-records coverage none <HEAD> [<PLAN>]` |
| `.claude/commands/_lib/task-pr-handoff.md:341-343`（Part B step 3） | `bash <launcher> --run <command-run> <origin-main-commit> review-records unreviewed <HEAD> <PLAN>` |
| `.claude/commands/_lib/cross-check-review.md:102-104`（「The validity decision」） | `bash <launcher> --run <command-run> <origin-main-commit> review-records cross-check <ENTRY> <HEAD> <PLAN> <SIDE>`（`<SIDE>` は 0131 の PR-2 の後の形） |
| `.claude/commands/_lib/high-review.md:201-203`（「Running the decision」） | `bash <launcher> --run <command-run> <origin-main-commit> high-review <PLAN> <TARGET> <BASE>` |
| `.claude/commands/runpr.md:620-622`（step 3 の COVERAGE） | `bash <launcher> --run <command-run> <origin-main-commit> review-records coverage <LAST_REVIEWED> <HEAD> [<PLAN>]` |
| `.claude/commands/fixpr.md:729-731`（Phase 3 の ADR の項目） | `bash <launcher> --run <command-run> <origin-main-commit> adr-candidates <path-file>... 2> <error-file>` |
| `.claude/commands/crosscheck.md`（0131 の PR-2 で加わる） | `bash <launcher> --run <command-run> <origin-main-commit> review-records review-range <HEAD> <PLAN> <SIDE>` |

#### 3.5.2. 結果の読み方（AC-09・AC-12・AC-15）

各呼び出し元の差分は、次の 4 種類に限る（AC-09）。

1.  取り出して走らせる 2 行目と 3 行目。
2.  それを説明する文。例えば「`origin/main`'s copy of the … script」を、「`origin/main`'s copy of the launcher, which builds the decision tool from that commit」のように改める。
3.  失敗を数え上げる文（「the first or second line fails, the third exits with another status」）。「the third exits with another status」の「another status」から、終了コード `3` を除く形に改める。
4.  ビルドの失敗で止まる文（下の表）。

成功の出力の読み方と、ビルドの失敗以外の失敗を安全側のどの結果として読むかは、変えない。次の表に、今の各呼び出し元の失敗の読み方と、ビルドの失敗のときの止まり方を示す。

| 呼び出し元 | 今の失敗の読み方（変えない） | ビルドの失敗（終了コード `3`）のとき |
|---|---|---|
| Part B step 2.5 | merge-base からの BASE で CLI レビューを走らせる（`task-pr-handoff.md:233-236`） | step 2.6 に進まず、push せず、止まる |
| Part B step 3 | `origin/main..<D>` のすべてを未レビューとして挙げる（`:345-352`） | 本文を書く途中で止まり、push も PR の作成もしない |
| 「The validity decision」 | `MISSING <merge-base>`（Entry 3 の 2 回目と Entry 4 の最後の段では止まる。`cross-check-review.md:125-128`） | 入口に関わらず、`remedy` を走らせず、止まる |
| 「Running the decision」 | `RUN`。標準エラーを示す（`high-review.md:208-213`） | 上位モデルのレビューを走らせず、PR を開かず、止まる |
| `/runpr` step 3 | COVERAGE を `PARTIAL` にする（`runpr.md:628-632`） | マージの質問に進まず、止まる |
| `/fixpr` Phase 3 | ADR の項目をすべて落とす（`fixpr.md:738-745`） | Phase 3.5 に進まず、build checks・commit・push・返信・resolve をせず、修正を作業ツリーに残して止まる（決定 16） |
| `/crosscheck` | 0131 の PR-2 が定める失敗の扱い | レビューを走らせず、止まる |

-   **報告:** 止まるときは、起動スクリプトの標準エラーの初めの行を示し、続けて対処の候補を示す（AC-15）。
    -   `no-go`: 「`origin/main` の `go.mod` の版以上の Go を入れる」。
    -   `temp-dir`: 「書ける一時ディレクトリ（`TMPDIR`）を使う。ディスクの空きを確かめる。キャッシュの根（`${TMPDIR:-/tmp}/decide-launcher-cache-<uid>`（`<uid>` は `id -u` の値））が、自分の所有で自分だけが書けるディレクトリかも確かめる。そうでないときは、その根を消すか、別の `TMPDIR` を使う。ビルドが片付けと重なった場合もあるので、コマンドを 1 度走らせ直す」。
    -   `exec`: 「一時ディレクトリ（`TMPDIR`）が実行を許す場所か、サンドボックスが実行を拒んでいないかを確かめる」。
    -   `go-build`: 「`go` の標準エラーが版の不足を示すときは、Go を `go.mod` の版に上げる。版の管理のシム（`asdf`・`mise` など）を使っているときは、`PATH` の初めに Go の本体を置く。ほかの理由のときは、その標準エラーに従う」。
-   **走らせ直し:** 原因を除いた後に、利用者が同じコマンドを走らせ直す。Part B の途中で止まったときの続け方は、今の Part B のほかの止まり方（例えば Entry 4 の最後の段の停止）と同じである（決定 10）。
-   **`2` の扱い:** 終了コード `2` は、今のスクリプトの失敗と同じく、安全側の結果として読み、それ以上の報告は足さない。報告を足すと、AC-09 が限る差分の外に出るためである。起動スクリプトの全体の故障は、CI のテスト（7.2）が `main` に入る前に止める。
-   **代わりの判定をしない（AC-13）:** どの呼び出し元も、失敗の代わりに作業ツリーのツールや残ったスクリプトを走らせない。この文は、今の「never the work tree's」と同じ位置に残す。
-   **`main` の `decide` が壊れたとき:** 決定 18 のとおり、利用者が手で直す PR を開き、`/mergepr` で取り込む。

#### 3.5.3. 古いブランチ（AC-18）

-   **起きること:** PR-3 のマージの後、古い手順の文書を持つブランチは、2 行目で `review-records.sh` などを `origin/main` から取り出せずに失敗する。
-   **結果:** どの呼び出し元も、2 行目の失敗を安全側の判定として読む（3.5.2 の表の「今の失敗の読み方」）。そのため、成功の判定（`ALL`・`VALID`・`NONE`・`SKIP`・`match`）にはならない。クロスチェックの部分レビューの push の直前の確かめは止まり、そのブランチからは PR を開けない。
-   **対処:** そのブランチに `origin/main` を取り込む。ADR-0014 の「結果」（すでに書いた）と、PR-3 の説明に書く。

### 3.6. 規則と文書（F-004、AC-17・AC-19〜AC-23）

#### 3.6.1. `docs/dev/conventions/dev_tools.md`

-   **「Kinds of tools」（`:10-28`）:** main ビルド型ツールの段落を足す。内容は、「手順が、呼び出しのたびに、解決した `origin/main` のコミットから取り出した起動スクリプトで、同じコミットのツリーからビルドして走らせる開発ツール。今は `decide` だけである」である。
-   **Rule 4（`:58-72`）:** 2 つを足す。
    -   main ビルド型ツールの契約を変えるときの例外。ツールを先に `main` に入れ、開いているブランチの古い呼び出しの形を受け付け続けるか、安全側で失敗させる。手順はブランチの文書を読み、ツールは `origin/main` からビルドするので、同じ PR で変えると、その PR 自身の手順が判定を得られないためである（理由の正本は ADR-0014）。
    -   契約の書かれている場所の一覧への、`internal/decide` の各サブコマンドのソースの冒頭の注記（決定 17）と、起動スクリプトの冒頭の注記の追加。
-   **Rule 5（`:74-168`）:** 「Per-run tools」「CI-only tools」と並べて、「Main-built tools」の節を足す。内容は次のとおりである。
    -   main ビルド型ツールは、この節のインストール型ツールの規則の対象外である。利用者は入れず、ツールは `--protocol` の番号を持たない（AC-06）。
    -   エージェントは、手順の中で、起動スクリプトを通してだけ、このツールをビルドして走らせる。起動スクリプトは解決したコミットから取り出し、作業ツリーの外で走らせる。作業ツリー・ブランチ・ほかのコミットからは、手順のためにビルドしない（AC-02・AC-13）。
    -   起動スクリプトの条件は、次の 5 つである。
        -   判定をしない。
        -   `origin/main` のコミットから取り出し、作業ツリーの外で走らせる。
        -   ビルドの失敗をほかの失敗と分ける。
        -   ほかの失敗は安全側の判定にする。
        -   上の条件を永続の Go のテストで確かめ、実装を壊したときにテストが失敗することも確かめる。
    -   開発のための例外（作業ツリーの `decide` を、テストや手元の入力で走らせること）は、インストール型ツールと同じ条件で許す。
    -   `main` の `decide` がビルドできなくなったときの直し方（決定 18）。
-   **「Cloud sessions」（`:160-163`）:** 「何もビルドしない」を、インストール型ツールに限る。main ビルド型ツールは、Go のない環境ではビルドの失敗で止まることを書く（要件書 4.4）。
-   **Rule 6（`:170-184`）:** 除く（AC-19）。「Not covered here」に Rule 6 への参照がないことは、`c2348bc3` で確かめた。

#### 3.6.2. `CLAUDE.md`・`AGENTS.md`・アダプタ・用語集

-   **`CLAUDE.md` の「Tool Execution Safety」（`:1257-`）:** 「The agents never install or build an installed developer tool」の後に、1 文を足す。main ビルド型ツールは、起動スクリプトを通して手順がビルドし、この禁止の対象外である、という内容である。インストール型ツールの禁止の文は変えない。
-   **`AGENTS.md:9`:** 同じ 1 文を足す。
-   **`.claude/commands/_lib/harness-antigravity.md`:**
    -   「Prohibited Commands」の 1（`:77-79`）に、main ビルド型ツールを起動スクリプトで走らせることは、この禁止に当たらないと足す。
    -   「Sandbox Elevation Rules」の 3（`:57-59`）に、起動スクリプトの実行も「a single repository decision … script invoked as `bash <script>`」に当たることを書く。
    -   同じ節の 2（昇格してよい種類）は変えない。サンドボックスの中の `3` も止まる（決定 19）。
-   **`CLAUDE.md` の「Development Notes」（`:971-975`）:** bash 4 の要件の項目を除く（AC-21）。PR-3 の後、bash 4 を要するテストは残らない。2026-11-30 に確かめたところ、bash 4 の機能（`BASH_VERSINFO` の確かめ・`declare -A` など）に触れるのは、次のものだけである。
    -   `high-review-decision.sh`
    -   `cmd/yt2column/test_helpers_bash.go`・`review_records_test.go`・`high_review_decision_test.go`
    -   `internal/chief/markers_parity_test.go`
    -   タスク 0127 の `_checks/` の 2 つのスクリプト（`make test` は走らせない）
-   **`CLAUDE.md` の「Go Idioms」（`:1111-1126`）:** 2 つのスクリプトに当てた日本語のリテラルの例外を、`internal/planmarker` に当て直す。範囲は今と同じく、計画書の見出し・欄名・値の行の書き出し・チェックボックスの文と一致しなければならないリテラルに限る（AC-22）。
-   **`CLAUDE.md` の「Declare, don't infer」:** 例外を 1 つ足す（AC-23）。範囲・理由・境界は次のとおりである。
    -   **範囲:** `internal/decide` と `internal/planmarker` は、次のものの中身を見て振る舞いを選ぶ。コミットメッセージの記録の行、計画書、`_context.md` の表、git の出力（`rev-list`・`diff-tree`・`ls-files` など）、引数のファイルの中身、ADR のファイルの名前。
    -   **理由:** これらは、エージェント・git・人が書く、型では表せない外の値であり、判定がその読み方そのものだからである。
    -   **境界:** 受け付けない形の入力は、ツールの失敗か、今の契約が定める安全側の結果にする。
-   **`CLAUDE.md` の「Claude Commands」の段落（`:306`）:** `_lib/review-records.sh` を `decide review-records` に改める。
-   **`docs/translation_glossary.md`:** 「main ビルド型ツール（main-built tool）」と「起動スクリプト（launcher script）」を、`:139-140` の「インストール型ツール」「都度ビルド型ツール」の並びに加える（AC-19）。
-   **`docs/dev/conventions/package_reference.md`:** `internal/decide` と `internal/planmarker` の行を足す。

#### 3.6.3. ADR

-   **ADR-0014:** 本 PR で更新する（設計の決定 1・5・15）。
    -   ADR の決定 1 の項目「`origin/main` からビルドする判定のツール」に、起動スクリプトと種類の名前を書く。
    -   ADR の決定 4 の「選んだもの」の文で、種類の名前を使う。
    -   「採らなかった案」に、手順の文書にコマンドを並べる案と、インストール型ツールに起動のサブコマンドを足す案を足す。
    -   「結果」のビルドの費用を、本書の実測（1.4）に合わせる。
    -   「経緯」に、本書の行を足す。
    -   ADR の決定 1 の「食い違い」の記述（Rule 6 が残っていること）は、PR-3 で除く（AC-20）。
-   **ADR-0035:** 要件の PR（#1229）で更新済みで、本 PR では変えない。
    -   決定（日本語のリテラルを置いてよい場所を、例外として限る）は変わらない。例外の一覧と範囲は `CLAUDE.md` の「Go Idioms」に置くと ADR-0035 自身が定めており、リテラルが `internal/planmarker` に置かれることは、その一覧の変更（3.6.2）で扱う。
    -   食い違いの記述（「この 2 つの判定はまだ … シェルスクリプト」）は、PR-3 で除く（AC-20）。
-   **ADR-0013・ADR-0050:** 決定は変わらない（要件書 5 章）。スクリプトの名前（ADR-0013 の `:59`、ADR-0050 の `:102`・`:150`）は、PR-3 で、古くなった参照の訂正として改める。ただし ADR-0050 の `:150` は、採らなかった案の当時の理由（2 つのスクリプトにあった表の文法の写し）なので、名前を残す。

### 3.7. 既存のテストへの影響

| テスト | 今確かめていること | 変え方 |
|---|---|---|
| `cmd/yt2column/review_records_test.go`（2903 行。`TestReviewRecordsCoverage`・`…Unreviewed`・`…Mode`・`…CrossCheck`・`…FableAlias`・`…ReviewRange` ほか） | スクリプトを bash で走らせた結果 | PR-2 で、同じ表を `decide` でも走らせて、スクリプトとの一致を確かめる。PR-3 で、スクリプトを走らせる部分を除き、表を `decide` のテストとして残す（7.1） |
| `cmd/yt2column/high_review_decision_test.go`（`TestHighReviewDecision`） | 同上 | PR-1 で一致を確かめ、PR-3 でスクリプトの部分を除く |
| `cmd/yt2column/adr_candidates_docs_test.go`（`TestADRCorrectionCandidates`） | 同上 | 同上 |
| `cmd/yt2column/harness_mapping_cases_test.go` | 2 つのスクリプトの表の写しの同期 | PR-3 で、表のケースを `internal/decide` の表の読み方のテストに移す。写しの同期の目的はなくなる |
| `TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite` | 呼び出し元の 3 行の形 | PR-3 で、3.5.1 の形とビルドの失敗の文を確かめる形に改める（7.3） |
| `cmd/yt2column/test_helpers_bash.go` | bash 3.2 と bash 4 で走らせる補助（`scriptBash`・`scriptBashes`・`requireBash4` など） | PR-3 で、`requireBash4` と、消すスクリプトに固有の部分だけを除く。`scriptBash` と bash 3.2 で走らせる仕組みは、起動スクリプトのテスト（7.2）と `cross_check_state_docs_test.go` のために残す |
| `cmd/yt2column/test_helpers_gitfixture.go`（`runScript`、`:169`） | 試験用のリポジトリでスクリプトを走らせる補助 | 残す。起動スクリプトのテストと `cross_check_state_docs_test.go`（`:22`・`:149`）が使う |
| `cmd/yt2column/cross_check_state_docs_test.go` | 状態の確かめのスクリプトの例 | 変えない（上の 2 つの補助を残すため） |
| `internal/chief/markers_parity_test.go`（`TestMarkerReadingMatchesDecisionScript`） | `chief` の読み方と `high-review-decision.sh` の区分の一致 | PR-3 で、比べる相手を `internal/planmarker` の `ReadRequirement` に改め（Go どうしで、bash は要らない）、名前を `TestMarkerReadingMatchesDecisionTool` に改める。PR-4 で、`chief` が `planmarker` を使うようになったら消す |
| `internal/chief/test_helpers.go:32` | コメントが `high-review-decision.sh` を名指す | PR-3 で改める |
| `internal/chief/task.go` のコメント（`:23`・`:184`・`:273`・`:280`・`:332`・`:363`） | スクリプトの名前を名指す | PR-3 で、`internal/planmarker` を名指す形に改める（PR-4 で、その多くは `planmarker` に移る） |
| `internal/ciskip/git_test.go:296` | `.claude/commands/_lib/review-records.sh` を非コードのパスとする例（`want: true`） | 変えない。`.claude/` の下はすべて非コードのパスであり（`internal/ciskip/git.go:196-201`）、この例はパスの規則の例で、ファイルの有無には依らない |

-   **テストの削除:** テストを消す PR（PR-3 のスクリプトの部分、PR-4 の一致のテスト）は、`CLAUDE.md` の「Testing Strategy」のとおり、消すコミットを単独にし、`make coverage-compare` を走らせる（7.4）。
-   **CI の分類:** 起動スクリプトだけを変える PR は、`.claude/` の下の変更なので、`check-changes` が非コードと分類し、`test` のジョブは走らない。そのため、起動スクリプトのテストは、`doc-guard` のジョブが走らせる `cmd/yt2column` に置く（`.github/workflows/ci.yml:291`）。`cmd/decide` に置くと、起動スクリプトだけの変更で CI がそのテストを走らせない。

### 3.8. コンポーネントの責務（新しく作るファイルと変えるファイル）

| ファイル | 種類 | 責務 | PR |
|---|---|---|---|
| `.claude/commands/_lib/decide-launcher.sh` | 新規 | 取り出し・環境の隔離・ビルド・実行・後始末と、終了コードの区別（3.1） | PR-1 |
| `cmd/decide/main.go` | 新規 | 内部の引数と 3 つの環境変数を読み、`internal/decide.Run` を呼んで終わる | PR-1 |
| `internal/decide/`（入口・git の読み方・表の読み方・3 つの判定のファイル） | 新規 | サブコマンドの振り分けと判定と、契約の本文（3.2、決定 17） | PR-1（`review-records` は PR-2） |
| `internal/planmarker/` | 新規 | 3.3 の読み方 | PR-1（`review-records` が使う PR マーカーの見出しとチェックボックスのラベルの読み取りは PR-2） |
| `internal/decide/*_test.go`・`internal/planmarker/*_test.go` | 新規 | 判定と読み方の単体テスト | PR-1・PR-2 |
| `cmd/yt2column/` の起動スクリプトのテストのファイル（名前は計画で決める） | 新規 | 起動スクリプトのテスト、本物の `decide` のビルドと実行、取り出す一覧と依存の一致（7.2） | PR-1 |
| `cmd/yt2column/review_records_test.go`・`high_review_decision_test.go`・`adr_candidates_docs_test.go`・`harness_mapping_cases_test.go`・`test_helpers_bash.go`・`test_helpers_gitfixture.go` | 変更 | 3.7 のとおり（`test_helpers_gitfixture.go` には、一致の確かめで `decide.Run` を走らせる補助を置く） | PR-1〜PR-3 |
| `.claude/commands/_lib/review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh` | 削除 | — | PR-3 |
| `.claude/commands/_lib/decide-tool.md` | 新規 | 判定のツールの呼び出しの 3 行、コマンドの実行の名前（`--run`）の決め方と渡し方、終了コード `3` の読み方（3.5.1、決定 21） | PR-3 |
| `.claude/commands/_lib/task-pr-handoff.md`・`cross-check-review.md`・`high-review.md`、`.claude/commands/runpr.md`・`fixpr.md`・`crosscheck.md` | 変更 | 呼び出しの形と、ビルドの失敗の扱い（3.5）。スクリプトの注記を指す文（3.2.1） | PR-3 |
| `.claude/commands/_context.md`（`:97`・`:158`・`:170`・`:202`・`:240-247`）・`_lib/pr-review-escalation.md:65`・`_lib/local-cli-review.md:323`・`runplan.md`（`:137`・`:173`・`:310`） | 変更 | スクリプトの名前を `decide` のサブコマンドの名前に改める | PR-3 |
| `.claude/commands/_lib/harness-antigravity.md` | 変更 | 3.6.2 のとおり | PR-3 |
| `docs/dev/conventions/dev_tools.md`・`CLAUDE.md`・`AGENTS.md`・`docs/translation_glossary.md`・`docs/dev/conventions/package_reference.md` | 変更 | 3.6.1・3.6.2 のとおり | PR-3（`package_reference.md` は PR-1 で足し、PR-3 で整える） |
| `docs/dev/adr/0014-deterministic-checks-in-go.md` | 変更 | 本 PR で決定を改め、PR-3 で食い違いの記述を除く | 本 PR・PR-3 |
| `docs/dev/adr/0035-language-policy.md`・`0013-review-setup.md`・`0050-fable-partial-review.md` | 変更 | 食い違いの記述を除く・名前を訂正する（3.6.3） | PR-3 |
| `internal/chief/task.go`・`internal/chief/routing.go`・`internal/chief/markers_parity_test.go`・`internal/chief/test_helpers.go` | 変更 | 3.3.3・3.7 のとおり | PR-3・PR-4 |

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 失敗の分類

| 分類 | 起きる場所 | 例 | 結果 |
|---|---|---|---|
| 取り出しの失敗 | 手順の 1 行目・2 行目 | ref が commit を指さない、起動スクリプトが `origin/main` にない | 今のスクリプトの失敗と同じ安全側の判定（3.5.2） |
| 起動の失敗 | 起動スクリプト（終了コード `2`） | 引数の誤り、git の失敗、受け付けない項目 | 同上 |
| ビルドの失敗 | 起動スクリプト（終了コード `3`） | `go` がない、Go が古い、一時ディレクトリかビルドキャッシュに書けない、キャッシュの根が安全でない（ほかの利用者のもの、ほかの利用者が書ける、シンボリックリンク）、ビルドしたバイナリを起動できない | その呼び出しで止まり、対処を報告する（AC-15） |
| 実行の失敗 | 起動スクリプト（終了コード `2`） | `decide` のパニック、シグナル | 今のスクリプトの失敗と同じ安全側の判定 |
| 判定の中の失敗 | `decide`（終了コード `0`・`1`） | git の失敗、読めない計画書、表の文法の誤り | そのモードの契約が定める失敗の出力（AC-14） |

### 4.2. `decide` の中のエラー

`decide` の中のエラーは、手順には見せない。手順に見えるのは、各モードの契約の失敗の出力と、標準エラーの診断の文だけである。パッケージの中のテストが失敗の種類を `errors.Is` で確かめられるように、パッケージの中だけの番兵のエラーを置く（名前は計画で決める）。

```go
var (
	errUsage      = errors.New("decide: arguments of another form")
	errGit        = errors.New("decide: a git step failed")
	errContextDoc = errors.New("decide: origin/main's _context.md is missing or malformed")
	errPlan       = errors.New("decide: the plan cannot be read")
)
```

`internal/planmarker` は、`Lines` と `ReadRequirement` が分ける結果（閉じないフェンス、`Place` の 4 つの値）を値で返し、エラーを返さない。

### 4.3. 標準エラーの文

-   **`decide` の文:** 診断の文は、今のスクリプトと同じ接頭辞（`review-records: `・`high-review-decision: `・`adr-correction-candidates: `）で始める。呼び出し元が標準エラーの内容を報告に出すとき（例: `.claude/commands/_lib/high-review.md:211-213`）に、どの判定の文かが分かるようにするためである（AC-12）。文の言い回しは契約ではない。
-   **起動スクリプトの文:** `decide-launcher: ` で始める（3.1.5）。ビルドの失敗の 1 行目の `<理由>` の 4 つの値は、手順が対処を選ぶのに使うので、契約に含める。手順の文書が 4 つの値のそれぞれに対処を書いていることは、ガードのテスト（7.3）で確かめる。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。製品のコードとデータに触れない。`docs/dev/security.md` の適用は N/A である（要件書 4.2）。

### 5.2. 開発ツールの信頼の境界

守る性質は、「審査されるブランチと、作業ツリーの外に書けるエージェントが、判定を変えられない」ことである（要件書 4.2）。

次の図の矢印 A → B は、A が B を通して判定に影響しうる経路を表す。矢印のラベルは、その経路を断つ仕組みである。点線の矢印は、断たずに受け入れた危険を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    BR["審査されるブランチ"]
    AG["作業ツリーの外に書けるエージェント"]
    WTF[("作業ツリーのファイル")]
    CFG[(".git/config・info/attributes<br>refs/replace・info/grafts")]
    REFM[("refs/remotes/origin/main")]
    ENV[("呼び出し元の環境変数")]
    UCACHE[("利用者のビルドキャッシュ")]
    RCACHE[("コマンドの実行のビルドキャッシュ")]
    GOROOTS[("GOROOT・PATH の go・git・bash")]
    REC[("記録の行・計画書<br>引数のファイル・ADR のファイル")]
    L["起動スクリプト"]
    D["decide"]

    BR --> WTF
    AG --> CFG
    AG --> REFM
    AG --> UCACHE
    AG -.-> RCACHE
    AG --> GOROOTS
    BR --> REC
    WTF -->|"ビルドに使わない"| L
    CFG -->|"cat-file・no-replace・GIT_GRAFT_FILE"| L
    REFM -->|"C だけを使う・/fixpr の読み直し"| L
    ENV -->|"env -i と固定の値"| L
    UCACHE -->|"使わない"| L
    RCACHE -.->|"実行の間の書き換えは受け入れた窓"| L
    GOROOTS -.->|"受け入れた危険"| L
    REC -->|"今の契約どおりに読む"| D
    L --> D

    class WTF,CFG,REFM,ENV,UCACHE,RCACHE,GOROOTS,REC data
    class BR,AG problem
    class L,D newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["脅威の元"]
        L3["新しい構成要素"]
    end
    class L1 data
    class L2 problem
    class L3 newpkg
```

| 脅威 | 断つ仕組み | 根拠 |
|---|---|---|
| ブランチが判定のコードを変える | ビルドするのは解決したコミットのツリーだけ。起動スクリプトも同じコミットから取り出す | AC-02、3.1.1 |
| replace ref で、起動スクリプト・ツールのソース・判定の入力を差し替える | 取り出しの `git --no-replace-objects show`、起動スクリプトと `decide` の `GIT_NO_REPLACE_OBJECTS=1` と `--no-replace-objects` | AC-02・AC-10、決定 13 |
| graft で、判定の読む履歴を差し替える | 起動スクリプトと `decide` の `GIT_GRAFT_FILE=/dev/null`（3 つのサブコマンドのすべて） | AC-10、3.2.3 |
| `info/attributes`・`.git/config` の属性とフィルタで、取り出す中身を変える | `git cat-file blob` で変換なしに書き出す | AC-02、決定 8 |
| 作業ツリーの `.gitattributes` で、`adr-candidates` の差分を変える | `GIT_ATTR_SOURCE` と `info/attributes` の守りを、そのまま移す | 3.2.3 |
| `refs/remotes/origin/main` を動かして、別のコミットのツールや入力を選ばせる | 解決したコミット C だけを使う。`/fixpr` は Fix エージェントの後で ref を読み直して比べる（今と同じ） | AC-02、決定 15、`.claude/commands/fixpr.md:718-724` |
| 呼び出し元の環境変数（`GOFLAGS`・`GOTOOLCHAIN`・`GOCACHEPROG`・`GOROOT`・`GIT_DIR` など） | 起動スクリプトの `env -i` と 3.1.4 の固定の値。`decide` は 3 つの値だけを受け取る | AC-05・AC-10、決定 12 |
| 利用者のビルドキャッシュに置いたもの | 利用者のキャッシュを使わず、コマンドの実行ごとに新しいキャッシュを使う | AC-05、決定 21 |
| コマンドの実行の間に、そのキャッシュを書き換える | 断たない。受け入れた窓である | 決定 21 |
| キャッシュの根を、ほかの利用者が書けるディレクトリやシンボリックリンクにしておく | 3.1.2 の確かめで拒む（`3`、`temp-dir`） | 決定 21 |
| 片付けに、根の外のディレクトリを消させる（シンボリックリンクを置く） | 根の直下の、シンボリックリンクでない、実行の名前の形のディレクトリだけを消す | 決定 21 |
| 一時ディレクトリの親の `go.work` | `GOWORK=off`（2026-11-30 に確かめた） | AC-05、3.1.4 |
| ビルドや取り出しがネットワークに接続する（モジュール・toolchain・telemetry・部分クローンの取得） | `GOPROXY=off`・`GOTOOLCHAIN=local`・`HOME` を一時ディレクトリに（telemetry `mode` に `off` を事前配置）・`GIT_NO_LAZY_FETCH=1`・空の `GIT_ALLOW_PROTOCOL=` | AC-04、決定 9 |
| `TMPDIR` を作業ツリーの中に向けて、ファイルを作らせる | 作業ツリーか git のディレクトリの中の一時ディレクトリを拒む | AC-03、3.1.2 |
| `GOROOT` の標準ライブラリのソース・`$GOROOT/go.env`・`PATH` の `go`・`git`・`bash` を書き換える | 断たない。受け入れた危険である（今のスクリプトも `PATH` の `bash`・`git` を信頼している） | 要件書 4.2 |

-   **信頼できない入力:** `decide` は、記録の行・計画書・引数のファイル・作業ツリーの ADR のファイルを、今のスクリプトの契約どおりに読む（AC-07・AC-10・AC-11、要件書 4.2）。受け付けない形の入力は、ツールの失敗か、今の契約の安全側の結果にする（AC-23 の境界）。引数のファイルの中身は、今と同じく、コマンドの引数に渡さず、バイト列として比べるだけにする（`adr-correction-candidates.sh:9-11`）。
-   **一時ディレクトリ:** 一時ディレクトリには、取り出したソースとビルドしたバイナリがある（ビルドキャッシュはキャッシュの根の下にあり、24 時間使われなければ消える）。起動スクリプトが消すまでの間に、ほかのプロセスがそれを書き換えうる。これは、作業ツリーの外に書けるエージェントの危険の一部で、要件書 4.2 が受け入れた危険の範囲である。`mktemp -d` は、作ったディレクトリを利用者だけが書ける権限にする。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 起動スクリプト

矢印 A → B は、処理の順序を表す。

```mermaid
flowchart TD
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    S(["起動"])
    ENVI["env -i で起動し直す<br>終了コードを 2 で始める"]
    ARG{"引数は正しいか"}
    HASGO{"go が PATH にあるか"}
    MK{"一時ディレクトリとキャッシュの根を確かめられるか"}
    EXT{"取り出しの結果"}
    BLD{"go build は成功したか"}
    RUNDEC["decide を走らせる"]
    ST{"decide の終了コード"}
    CLEAN["一時ディレクトリを消す"]
    E01(["0 か 1 で終わる"])
    E2(["2 で終わる"])
    E3(["3 で終わる"])

    S --> ENVI --> ARG
    ARG -->|"いいえ"| E2
    ARG -->|"はい"| HASGO
    HASGO -->|"いいえ"| E3
    HASGO -->|"はい"| MK
    MK -->|"作れない"| E3
    MK -->|"書けない"| CLEAN
    MK -->|"はい"| EXT
    EXT -->|"git の失敗・受け付けない項目"| CLEAN
    EXT -->|"書き込みの失敗"| CLEAN
    EXT -->|"成功"| BLD
    BLD -->|"いいえ"| CLEAN
    BLD -->|"はい"| RUNDEC --> ST --> CLEAN
    CLEAN -->|"git の失敗・受け付けない項目・decide が 0・1 以外で終わった"| E2
    CLEAN -->|"書けない・書き込みの失敗・ビルドの失敗・decide を起動できない"| E3
    CLEAN -->|"decide が 0 か 1"| E01

    class S,ENVI,ARG,HASGO,MK,EXT,BLD,RUNDEC,ST,CLEAN,E01,E2,E3 newpkg

    subgraph Legend["Legend"]
        L1["起動スクリプトの処理（新しい構成要素）"]
    end
    class L1 newpkg
```

シグナルで止められたときは、どの段からも、一時ディレクトリを消して `2` で終わる（3.1.2）。

### 6.2. PR を開く手順での止まり方

`/mkarch` で Part B を進めるとき、ビルドの失敗は、最初の判定の呼び出し（起動の入口、`cross-check-review.md:189`）で起きる。手順はそこで止まるので、クロスチェックの部分レビュー、CodeRabbit CLI のレビュー、push の直前の確かめは走らない。手元の Go を上げてから、同じコマンドを走らせ直す。これが、要件の決定「ビルドできないときは、最初の呼び出しで止まる」の形である。

## 7. テスト戦略 (Test Strategy)

### 7.1. 判定の契約のテスト（申し送り H-05、AC-07・AC-08・AC-10・AC-11・AC-14）

-   **一致の確かめ（PR-1・PR-2）:** 今のスクリプトのテストの表（`review_records_test.go` などのケースの一覧と、試験用のリポジトリを作る補助）を、そのまま `decide` にも使う。各ケースで、スクリプトの結果と `decide.Run` の結果を並べ、標準出力が同じであることと、終了コードの区分（`0` か `0` 以外か）が同じであることを確かめる（AC-08）。今の期待値の確かめも残す。
-   **スクリプトを消した後（PR-3）:** スクリプトを走らせる部分を除き、同じ表を `decide.Run` の期待値のテストとして残す。表のケースは減らさない（例外は 1.6 の決定 1）。
-   **環境（AC-10）:** `decide` が 3 つの値だけを受け取ることは、型で決まる（決定 12）。起動スクリプトのテスト（7.2）で、呼び出し元に `GIT_DIR`・`GIT_CONFIG_PARAMETERS`・`GIT_OBJECT_DIRECTORY` を置いても出力が変わらないことを確かめる。試験用のリポジトリに replace ref と graft を置き、判定が変わらないことを確かめる（`high-review`・`adr-candidates` では、新しく加わる性質である）。
-   **属性（`adr-candidates`）:** 作業ツリーに `working-tree-encoding` や `filter` を書いた `.gitattributes` を置いても ADR のファイルの判定が変わらないことと、空でない `info/attributes` で契約の失敗になることを確かめる。
-   **`origin/main`（決定 15）:** `OriginMain` と `refs/remotes/origin/main` が違うコミットを指す試験用のリポジトリで、判定が `OriginMain` に従うことを確かめる。
-   **バイト列（AC-11）:** 不正な UTF-8 の記録の行、CR の行末、`bufio.Scanner` の既定の上限（64 KiB）を超える長い行を持つケースを置く。
-   **git の失敗（AC-14）:** `merge-base --is-ancestor` が 128 で終わる場合（存在しないオブジェクトを渡すなど）に、「祖先でない」として扱わず、契約の失敗になることを確かめる。
-   **壊して確かめる:** `CLAUDE.md` の「Testing Strategy」のとおり、各テストが述べた理由で失敗することを、実装を壊して確かめ、コミットのメッセージに書く。

### 7.2. 起動スクリプトのテスト（AC-02〜AC-05・AC-15、決定 11・18）

起動スクリプトのテストは `cmd/yt2column` に置く（3.7 の「CI の分類」）。`make test` と CI の `doc-guard` のジョブで走り、pre-commit の `go-test` のフックでは、Go のファイルを変えたコミットでだけ走る。本物の `go build` は 1 回に数秒かかるので、本物のビルドをするテストは、下に挙げる代表的な 10 個ほどのケースに絞る。

-   **本物の `decide`:** 作業ツリーの今の内容（`go.mod`・決定 11 の一覧のパッケージ・起動スクリプト）から、一時のリポジトリにコミットを作り、そのコミットに対して起動スクリプトを走らせ、本物の `decide` をビルドし、1 つのサブコマンドを走らせる。`HEAD` を使わないのは、pre-commit のフックでは、`decide` とこのテストを足すコミットがまだ `HEAD` にないためである。`origin/main` の `decide` が、起動スクリプトの環境（取り出した一部のファイル・`GOPROXY=off`・`CGO_ENABLED=0`）でビルドできることを、マージの前に確かめる（決定 18）。
-   **取り出す一覧（決定 11）:** 起動スクリプトの一覧が、`internal/godepstest` で求めた `./cmd/decide` のリポジトリの中の依存と一致することを確かめる。あわせて、`go list -json` で、一覧の各パッケージに `EmbedFiles`・`SFiles`・`CgoFiles`・`SysoFiles` がないことと、`go.mod` に `require` がないことを確かめる。
-   **小さなモジュールを使うテスト:** 試験用のリポジトリに、引数と環境を出力するだけの `cmd/decide` を持つ小さな Go のモジュールのコミットを作り、そのコミットで起動スクリプトを走らせて、次を確かめる。
    -   **取り出すツリー（AC-02）:** `info/attributes` に `export-ignore`・`export-subst` と `filter` を置いても、replace ref でブロブを差し替えても、ビルドされるソースが変わらない。作業ツリーに違う `cmd/decide` を置いても、それはビルドされない。リポジトリの下の階層から走らせても、同じソースがビルドされる。
    -   **作業ツリーと PATH（AC-03）:** 走らせる前後で、作業ツリーの状態（`git status --porcelain` と、追跡していないファイルの一覧）が変わらない。`$(go env GOPATH)/bin` にファイルが増えない。`TMPDIR` を作業ツリーの中に向けると、`3`（`temp-dir`）になる。
    -   **環境（AC-05・AC-10）:** 呼び出し元に `GOFLAGS=-tags=x`・`GOTOOLCHAIN=go1.99`・`GOWORK`・`GOCACHE`・`GIT_DIR` を置いても、ビルドと出力が変わらない。一時ディレクトリの親に `go.work` を置いても同じである。
    -   **ネットワーク（AC-04）:** 足りないブロブを持つ部分クローン（promisor の remote）で、取得をせずに `2` になる。
    -   **終了コード（AC-15、決定 7）:** 次のとおりになる。
        -   `go` のない `PATH`: `3`、理由 `no-go`。
        -   `go.mod` の版が手元より新しいコミット: `3`、理由 `go-build`。
        -   書けない `TMPDIR`: `3`、理由 `temp-dir`。
        -   実行の権限のないバイナリ（起動スクリプトのテストのための差し替えで作る）: `3`、理由 `exec`。
        -   `decide` がパニックするコミット: `2`。
        -   `decide` が `1` で終わるコミット: `1`。
        -   ビルドの途中の `TERM`: `2`。
    -   **後始末（AC-05）:** 正常の終わりと、各失敗の終わりで、`TMPDIR` に起動スクリプトの一時ディレクトリが残らない。実行のキャッシュのディレクトリは残る。
    -   **キャッシュ（決定 21）:** 同じ `--run` で 2 回走らせると、2 回目もソースを取り出し直してビルドし、同じ出力になる。キャッシュの根がほかの利用者が書けるディレクトリ、シンボリックリンク、作業ツリーの中のとき、`3`（`temp-dir`）になる。`--run` を渡さないとき、形の違う名前のときは、`2` になる。
    -   **片付け（決定 21）:** 更新時刻を 25 時間前にしたほかの実行のディレクトリは消え、23 時間前のものと自分の実行のものは残る。根の直下のシンボリックリンクとその先、実行の名前の形でない項目、ほかの利用者が書けるディレクトリは消えない。片付けが失敗しても、終了コードと標準出力は変わらない。
    -   **bash 3.2:** `/bin/bash` が 3.2 の環境（macOS）では、それでも走らせる。

### 7.3. 文書のガードのテスト

-   **呼び出しの形:** `TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite` を、PR-3 で次を確かめる形に改める。
    -   3.5.1 の 3 行の形（`--run <command-run>` を含む）と、各呼び出し元が `_lib/decide-tool.md` を指していること。
    -   ビルドの失敗の文と、4 つの理由のそれぞれの対処。
    -   `/fixpr` の取り出しに `--no-replace-objects` があること。
-   **代わりの判定がないこと（AC-01・AC-13）:** `.claude/commands/` の文書に、3 つのスクリプトの取り出し（`git … show …:…/review-records.sh` など）が残らないことは、PR-3 の `diff` の確かめで一度だけ確かめる。消した名前がないことを確かめる永続のテストは置かない（`CLAUDE.md` の「Testing Strategy」の「Document tests」）。

### 7.4. テストの削除

-   **単独のコミット:** 次の 2 つは、それぞれ単独のコミットにする。
    -   PR-3: スクリプトを走らせるテストの部分（各テストのスクリプトの部分、`requireBash4` とスクリプトに固有の補助、`harness_mapping_cases_test.go` の同期の部分）を消すコミット。
    -   PR-4: 一致のテストを消すコミット。
-   **比べ方:** `make coverage-compare BASE=<親のコミット>` を走らせ、結果を最後の行までコミットのメッセージと PR の説明に書く（`CLAUDE.md` の「Testing Strategy」）。
-   **見込み:** 消すのはスクリプトのテストなので、製品の Go の関数のカバレッジは下がらない見込みである。下がったときは、表のケースを `decide` のテストに移せていない印なので、移してから消す。

### 7.5. 実地の確かめ

-   **時間（要件書 4.1）:** PR-1 で、`decide` そのものを 1.4 と同じ条件でビルドし、実時間と CPU 時間を計画書に記録する。
-   **サンドボックス（決定 19）:** PR-1 のマージの後、Antigravity と、サンドボックスを有効にした Claude Code で、`main` の起動スクリプトを手で走らせる。結果を PR-3 の計画に記録し、PR-3 を始める条件にする。Antigravity のワークツリーでの扱いは 1.6 の決定 3 による。
-   **手順の通し（PR-3）:** PR-3 自身の手順（`/runplan` が PR を開く手順）が、`origin/main` の起動スクリプトと `decide` で判定することが、通しの確かめになる（AC-16）。

## 8. 実装の優先順位 (Implementation Priorities)

実装は、タスク 0131 のすべての PR がマージされた後に始める（AC-24）。PR の順序は決定 6 のとおりである。各 PR の後の `main` で、手順はいつも判定を得られる（AC-16）。

1.  **PR-1: 起動スクリプト・共有の読み取り・`high-review`・`adr-candidates`。**
    1.  `internal/planmarker`（3.3）とそのテスト。
    2.  `internal/decide` の入口・git の読み方・表の読み方（3.2.2〜3.2.4）。
    3.  `high-review` と `adr-candidates`、その契約の本文、スクリプトとの一致のテスト（7.1）。
    4.  `cmd/decide` と起動スクリプト（3.1）、そのテスト（7.2）、`package_reference.md` の行。
    5.  手順の文書とスクリプトは変えない。`main` には、スクリプトと `decide` が並ぶ。
2.  **PR-2: `review-records`。** 5 つのモード、その契約の本文、スクリプトとの一致のテスト（7.1）。PR-1 と同じく、手順の文書とスクリプトは変えない。
3.  **PR-3: 切り替えと削除と規則。** 始める前に、サンドボックスの確かめ（7.5）を済ませる。
    1.  呼び出し元を 3.5 のとおりに切り替える。3 つのスクリプトを消す（AC-17）。契約の本文を Go のソースに移す（決定 17）。
    2.  テストを 3.7 のとおりに改め、スクリプトのテストの部分を単独のコミットで消す（7.4）。
    3.  規則と文書を 3.6 のとおりに改める。ADR-0014・ADR-0035 の食い違いの記述を除く（AC-20）。
    4.  PR の説明に、古いブランチの対処（`origin/main` を取り込む）と、`main` の `decide` が壊れたときの直し方（決定 18）を書く（AC-18）。
4.  **PR-4: `chief` の切り替え。** `internal/chief` の 3.3.1 の読み方を `internal/planmarker` に置き換える。一致のテストを単独のコミットで消す（7.4）。マージの後に、`chief` の入れ直しを利用者に頼む（3.3.3）。

## 9. 将来の拡張性 (Future Extensibility)

-   **判定の契約の見直し（#1228）:** 契約を Go に合わせて見直すときは、Rule 4 の例外（3.6.1）のとおり、`decide` を先に `main` に入れ、開いているブランチの古い呼び出しの形を受け付け続けるか、安全側で失敗させる。起動スクリプトはサブコマンドの名前を知らない（3.1.1）ので、見直しで起動スクリプトを変える必要はない。
-   **判定の追加:** 新しい副作用のない判定は、`decide` のサブコマンドとして足す。新しい依存のパッケージを足すときは、起動スクリプトの取り出す一覧も変える。一覧と依存の一致のテスト（7.2）が、変え忘れを CI で止める。
-   **ビルドの費用:** コマンドの 1 回の実行の最初の呼び出しは、実時間で 4 秒ほどかかる（1.4）。この費用が問題になったら、コマンドの実行をまたいでビルドの結果を信頼できる形で共有する方法を、別のタスクで検討する。例えば、解決したコミットごとに、利用者だけが書けるディレクトリに置き、内容のハッシュで確かめる方法である。要件書は利用者の共有のビルドキャッシュを使わず、キャッシュの共有をコマンドの 1 回の実行に限ると決めたので、本タスクでは扱わない。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 扱い |
|---|---|
| H-01: 取り出し方とビルドの仕方 | 起動スクリプトが、plumbing（`ls-tree --full-tree`・`cat-file blob`）で取り出し、3.1.4 の環境でビルドする（決定 1・8・9）。`git archive` は属性と変換が効くので使わない。graft は `GIT_GRAFT_FILE=/dev/null` で効かない形にする。起動スクリプト自体も `origin/main` から取り出す（候補案の 2 つ目） |
| H-02: ツールの数・名前・パッケージの構成 | 1 つのツール `decide` に 3 つのサブコマンドを置く（決定 3）。計画書の読み方は `internal/planmarker` で `chief` と共有し、`chief` の切り替えは PR-4 で行う（決定 4）。一致のテストは PR-4 で要らなくなる（3.7） |
| H-03: 種類の位置づけと規則の文 | 新しい種類「main ビルド型ツール」を立て、用語集に加える（決定 5）。Rule 5 に「Main-built tools」の節を足し、ビルドするのは解決したコミットのツリーだけであることを書く（3.6.1） |
| H-04: 環境からの切り離し | 起動スクリプトの `env -i` に加え、`decide` は 3 つの値だけを受け取り、git の環境を固定の一覧から組み立てる（決定 12、3.2.3）。テストで `GIT_` の変数を設定して確かめる（7.1・7.2） |
| H-05: ガードのテストの移し方 | PR-1・PR-2 で、同じ表でスクリプトと `decide` の一致を確かめる。PR-3 でスクリプトを消し、表を `decide` のテストとして残す（7.1）。消すテストは、カバレッジの比較をする（7.4） |
| H-06: ビルドの所要時間 | 同じ規模のツールで測り、手順ごとの呼び出しの回数を数えた（1.4）。`decide` そのものの時間は PR-1 で測る（7.5） |

## 付録 A. 受け入れ基準との対応

| AC | 設計の箇所 |
|---|---|
| AC-01 | 3.2.1（対象のモード）、3.5（呼び出し元）、決定 2 |
| AC-02 | 3.1.1・3.1.3・3.1.6、5.2、決定 15 |
| AC-03 | 3.1.2・3.1.6、7.2 |
| AC-04 | 3.1.2・3.1.4、決定 9 |
| AC-05 | 3.1.2・3.1.4、7.2 |
| AC-06 | 3.6.1（Rule 5 の「Main-built tools」） |
| AC-07 | 3.2.1、決定 17 |
| AC-08 | 3.3.1、7.1 |
| AC-09 | 3.5.2 |
| AC-10 | 3.2.2・3.2.3、7.1・7.2 |
| AC-11 | 3.2.3、7.1 |
| AC-12 | 3.1.5、3.5.2、4.1 |
| AC-13 | 3.5.2、3.6.1 |
| AC-14 | 3.2.3、7.1 |
| AC-15 | 3.1.2・3.1.5、3.5.2、6.2、決定 10・16 |
| AC-16 | 8 章、7.5 |
| AC-17 | 8 章の PR-3、決定 2 |
| AC-18 | 3.5.3 |
| AC-19 | 3.6.1・3.6.2 |
| AC-20 | 3.6.3、8 章の PR-3 |
| AC-21 | 3.1.1、3.6.2 |
| AC-22 | 3.3.1、3.6.2 |
| AC-23 | 3.6.2 |
| AC-24 | 3.4、8 章 |

## 変更履歴

- 2026-11-30 承認（isseis、#1237）
- 2026-12-01 セッション中の再承認：PR-3 で失敗しえなくなったテストと重なるテストのケースを消すこと、実行の名前に乱数を足すこと、Antigravity のワークツリーで起動スクリプトを昇格して走らせることを決めた（isseis、#1251）
- 2026-12-01 セッション中の再承認：PR-4 で、`chief` の `Requirement`・`RequirementReading` を `planmarker` の型に置き換えず、モデルの振り分けの分類として残すことを決めた（isseis、#1259）
