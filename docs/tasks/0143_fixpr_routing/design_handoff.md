# 設計への引き継ぎ（0143）

`01_requirements.md` を書く中で出た、設計で決める事項である。`02_architecture.md` は、各項目について採った方法か、当たらない理由を記録する。

## H-01: 送り先の表に足す行の名前と、`chief` の読み方

**懸念:** `/fixpr` の 5 つの行の名前（`Row` の列の値）と `Command` の列の書き方を決める必要がある。決めた名前は、`chief` の `routingRows` と `paneinput` の経路の鍵（`internal/chief/routing.go:27-35`）に加える。`_lib/high-review-decision.sh` と `internal/decide` は「PR marker conventions」の 2 列の行を旧値として読むので（`.claude/commands/_context.md:169-170`）、新しい行がその読み方に入らないことも確かめる必要がある。表の説明の「`runplan.md` and `runpr.md` show them from here」と「each of the seven rows above must stay」も変わる（AC-43）。
**理由:** 行の名前を `chief` と `/fixpr` の案内のどちらでも同じに読まないと、区分ごとの送り先が食い違う（AC-01・AC-30）。
**案:** `fixpr-documents`・`fixpr-high`・`fixpr-standard+high-review`・`fixpr-low`・`fixpr-other` のように、`/runplan` の行（`runplan-high` など）と同じ形にする。表を読む今のテスト（`internal/chief/routing_test.go` と `_context.md` を読む文書のガード）に、5 行が加わった表を入れる。
**関連:** AC-01〜AC-04・AC-23・AC-30・AC-43

## H-02: 区分の判定を置く場所と、`chief` と `/fixpr` の案内での共有

**懸念:** 区分の判定（F-002）は、手元の worktree の差分と head の木、`origin/main` の計画書を読む。`chief` は Go で判定できるが、`/fixpr` の案内（F-005）はエージェントが手順書に従って判定することになり、2 つの判定が食い違いうる。次の点も決める必要がある。
-   head の木の PR マーカーと `origin/main` の未チェックの最初の PR マーカーを、同じものと見なす規則（`### PR-N 作成ポイント` の番号で対応づけるか、見出しの全体で対応づけるか、PR マーカーのない計画書ではどうするか）。
-   PR の head のブランチの名前からタスクを決める規則を、`chief` の今の規則（`internal/chief/task.go` の `branchTask`）と同じにする方法。
-   head の木の計画書を読むときの大きさの上限の要否。
-   PR マーカーのない計画書で、`origin/main` の計画書に `PR を作成した` の行がないことと、head の木の行の位置（`runplan.md` はチェックリストの節に書く）を確かめる方法（AC-06）。
-   `origin/main` を取り直せていないことを、`chief detail` と `chief send` が知る方法（AC-11）。今の `chief` は、待ち受けのラウンドの `git fetch origin main` の失敗を要確認として扱う。
-   1 回の区分と送り先の判定で読む `origin/main` の版をそろえる方法。計画書の値・PR マーカー・送り先の表を読む間に、ほかの fetch で `origin/main` が進むと、ある版の計画書の値と別の版の送り先の表の行を組み合わせた送り先を示すか送りうる。

**理由:** 決定的な判定はエージェントに任せず、テストのある Go の開発ツールに置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。案内と `chief` の区分が食い違うと、人が案内を見て選んだセッションと `chief` の送り先が変わる。1 回の判定が `origin/main` の 2 つの版にまたがると、計画書と送り先の表のどの版にも当たらない送り先になりうる。
**案:** 判定を Go の 1 か所に置き、`chief` と `/fixpr` の案内の両方がそれを使う。たとえば、`origin/main` から build する判定のツール `decide`（`internal/decide`、タスク 0137）にサブコマンドを足し、`chief` は同じパッケージの関数を呼ぶ。計画書の値と PR マーカーの読み方は、`internal/planmarker` と `internal/chief/task.go` の今の読み方（`readRequirement`・`ParsePlan`・`Plan.NextPR`）を使い回す。計画書の文字を照らす日本語のリテラルは、`CLAUDE.md` の「Go Idioms」のとおり `internal/planmarker` に置き、`internal/decide` には置かない。1 回の判定の初めに `origin/main` を 1 つのコミット ID に解決し、その判定で読む計画書・PR マーカー・送り先の表は、すべてそのコミットから読む。
**関連:** AC-03・AC-05〜AC-12・AC-30・AC-32

## H-03: スレッドの状態を読む問い合わせと、その境界の実装

**懸念:** `gh pr view` の JSON はスレッドの解決済みかどうかを返さないので、`gh api graphql` で PR の `reviewThreads` の `isResolved` とページの情報を読む問い合わせを足すことになる。次を決める必要がある。
-   問い合わせの形と 1 ページの件数。
-   1 回の応答の大きさの上限とページの数の上限（AC-28・AC-29）。
-   `internal/strictjson` での読み方と、受け付ける要素の一覧（AC-28）。続きのページの位置の文字列も、対になっていないサロゲートのエスケープを拒否する読み方で読む。
-   読む回数（詳細を示すときと送る直前だけか、待ち受けのたびにも読むか。4.1）。
-   `chief` が呼ぶネットワークの操作を固定するテスト（`internal/chief/network_test.go` など）と、`CLAUDE.md`・`chief_guide.md` の一覧（AC-41）の直し方。

**理由:** 応答は信頼できない入力であり、`encoding/json` が黙って補正する入力を受け付けると、未解決のスレッドの数を誤って読みうる。読み取りの操作を増やすことは、`/chief` の起動で承認する操作の範囲を広げる。
**案:** 問い合わせは、スレッドごとに `isResolved` だけを、ページの情報（`hasNextPage`・`endCursor`）とともに求める。著者・本文・パスの要素は求めない（AC-26）。応答は `strictjson` で読み、宣言していない要素は拒否する。上限は、今の issue の問い合わせ（`internal/chief/issue.go`）の上限の考え方にそろえる。
**関連:** AC-26〜AC-29・AC-41

## H-04: `/fixpr` が `/runpr` から呼ばれたことを知る方法

**懸念:** AC-34 は、`/runpr` の中で走る `/fixpr` で案内を示さないことを求める。`/fixpr` が、自分が直接実行されたか `/runpr` から呼ばれたかを知る方法を決める必要がある。
**理由:** 案内を示すかどうかで、`/fixpr` の動作を変えてはならない（AC-33）。呼び出し元の判定を誤ると、案内だけでなく AC-30a のガードも省かれうる。直接実行を `/runpr` の中の実行と誤って読まない形にする必要がある（ガードは、`/runpr` から呼ばれたという指示があるときだけ省き、指示がなければ行う）。省く指示が効くのは、その `/runpr` が走らせる 1 回の `/fixpr` だけで、同じセッションで後から直接実行した `/fixpr` には残らないようにする（AC-30b）。
**案:** `/fixpr` の今の「Caller override」と同じく、`runpr.md` が `/fixpr` を走らせるときに、「`/runpr` から呼んでいる」ことを伝える指示を添える。ただし、この指示はその 1 回の `/fixpr` の呼び出しにだけ添え、その `/fixpr` が終わると効力を失うものとする（セッションの中に残る指示にはしない）。この指示を受け取っていない `/fixpr` は、同じセッションで前に `/runpr` が走っていても直接実行として扱い、AC-30a のガードを行い、案内を示す。`/fixpr` の引数（PR 番号）は変えない。
**関連:** AC-30a・AC-30b・AC-33・AC-34・AC-37・AC-38

## H-05: `chief` のプロトコル番号

**懸念:** `chief send` が受け付けるコマンドに `/fixpr` が加わり、`chief detail` の出力の項目と、読む送り先の表の行が変わる。`chief` のプロトコル番号を上げるかを、ADR-0046 の「今の仕様の文書とプロトコル番号」の規則（副作用の条件が変わる変更で上げる）で決める必要がある。
**理由:** 上げるべき変更で上げないと、古い `chief.md` と新しい道具の組み合わせ、または新しい `chief.md` と入れ直していない古い道具の組み合わせが、黙って誤る。
**案:** 送る入力が増えるので、副作用の条件の変更として `origin/main` の値に 1 を足す。計画書と文書には「`main` の値 + 1」と書く（`CLAUDE.md` の「Protocol numbers」）。
**関連:** AC-14・AC-18・AC-42

## H-06: `/fixpr` を作業中のコマンドとして読む実装

**懸念:** `chief` は、pane で走っているコマンドの表示（`internal/chief/running.go`）と、人が最後に入力したタスクのコマンドの読み取り（`internal/chief/screen_transcript.go` など）を、今のタスクのコマンドについて持つ。これらに `/fixpr` を加える（AC-24・AC-25）。次の点を確かめる必要がある。
-   transcript の読み取りのサンプル（`internal/chief/testdata/transcript/`）に、`/fixpr` を人の入力として記録した行の形があるか。ない場合は、実際の transcript から採る。
-   作業中のコマンドの表示では `/fixpr` をコマンドとして読み、自動送信とリセットの条件（`LaterInput` など。`internal/chief/conflict.go` の `conflictRecordConditions`）では人の入力として読む、という 2 つの読み方を、1 つの読み取り（`readRunningCommand`）から分ける方法（AC-24・AC-25）。
-   `/fixpr` を送る前に pane の報告の控えを作る処理を、人が選んで送る `/mergemain` のもの（`keepPaneReport`）と共有できるか（AC-19）。
-   `/fixpr` を走らせた pane で、後のリセットとその選択肢が `other_input` として見送られ、マージコンフリクトの解消の自動送信が止まること（AC-25）を、今の判定がそのまま満たすか。
-   人が選んで送る `/mergemain` の `conversation_lost`（`docs/dev/chief_architecture.md:629`）と同じ判定を、`/fixpr` の選択肢に使えるか（AC-20）。

**理由:** 読み取りに `/fixpr` を加えないと、`/fixpr` を走らせた pane が作業中に見えない。読み取りの形を増やすときは、実画面のサンプルで確かめた形だけを受け付けるという規則に従う必要がある。
**案:** タスクのコマンドの種類（`paneinput` のコマンドの種類）に `/fixpr` を加え、引数を PR 番号に限る。報告の読み取り（`screen_report.go`・`screen_transcript_report.go`）には加えない。
**関連:** AC-19〜AC-21・AC-24・AC-25

## H-07: 詳細の出力と状況の表の語

**懸念:** `chief detail` の出力（`chief.md` が読む JSON）に、区分・読んだ値・その他の PR になった条件・`/fixpr` の送り先・未解決のスレッドの数・読めなかった理由・会話が消えることを加える形と、`chief.md` の選択肢の示し方を決める必要がある。状況の表に新しい語（`/fixpr` の作業中など）を出すときは、状況の表の例外（`CLAUDE.md` の「Go Idioms」）の範囲に入るかも確かめる必要がある。
**理由:** 人は詳細を見て `/fixpr` と `/runpr` のどちらを送るかを選ぶので、区分と送り先が詳細から読めないと、送り先が正しいかを人が確かめられない（AC-13）。
**案:** `/runpr` の `Next`（`internal/chief/detail.go:465-468`）と同じ形の `Fixpr` の項目を加え、送れないときの `problem` に AC-15・AC-16 の理由を入れる。
**関連:** AC-13〜AC-17・AC-20・AC-24・AC-42

## H-08: `/fixpr` を直接実行したときのガードの呼び方

**懸念:** AC-30a は、`/fixpr` を直接実行したときに、`/runpr` の step 1 と step 3 と同じ確かめを求める。次を決める必要がある。
-   `fixprguard mentions` に渡す `--observed-bot` と `--request`（`_context.md` の「PR reviewers」の表から作る）の作り方を、`runpr.md` と共有する方法。
-   `/runpr` は `mentions` を待ち受けのたびに読み、`call-failed` を 15 分ほど再試行するが、`/fixpr` では 1 回だけ読むのか、同じく再試行するのか。
-   `fixpr.md` の「Authorization」に、2 つの読み取りを加える書き方。
-   `fixprguard` のプロトコル番号を上げる必要がないこと（呼び方だけを足し、道具は変えない）の確かめ。

**理由:** `/runpr` と `/fixpr` で確かめの結果の扱いが食い違うと、同じ PR で片方だけが止まる。
**案:** `runpr.md` の step 1 と step 3 の該当箇所を、`fixpr.md` から名前で参照し、手順を写さない。`/fixpr` では、メンションを 1 回だけ読み、`call-failed` は止まって報告する（待ち受けの繰り返しがないため）。
**関連:** AC-30a・AC-30b・AC-37・AC-38・AC-42
