# 設計への引き継ぎ（0143）

`01_requirements.md` を書く中で出た、設計で決める事項である。`02_architecture.md` は、各項目について採った方法か、当たらない理由を記録する。

## H-01: 送り先の表に足す行の名前と、`chief` の読み方

**懸念:** `/fixpr` の 5 つの行の名前（`Row` の列の値）と `Command` の列の書き方を決める必要がある。決めた名前は、`chief` の `routingRows` と `paneinput` の経路の鍵（`internal/chief/routing.go:27-35`）に加える。`_context.md` には、「Command routing」の表を読む別の箇所もある。`_lib/high-review-decision.sh` と `internal/decide` は「PR marker conventions」の 2 列の行を旧値として読むので（`.claude/commands/_context.md:169-170`）、新しい行がその読み方に入らないことを確かめる必要がある。表の下の「`chief` reads every row, so each of the seven rows above must stay」の数も変わる。
**理由:** 行の名前を `chief` と `/fixpr` の案内と `runpr.md` の案内のどこでも同じに読まないと、区分ごとの送り先が食い違う（AC-01・AC-26）。
**案:** `fixpr-documents`・`fixpr-high`・`fixpr-standard+high-review`・`fixpr-low`・`fixpr-other` のように、`/runplan` の行（`runplan-high` など）と同じ形にする。表を読む今のテスト（`internal/chief/routing_test.go` と `_context.md` を読む文書のガード）に、5 行が加わった表を入れる。
**関連:** AC-01〜AC-04・AC-20・AC-26

## H-02: 区分の判定を置く場所と、`chief` と `/fixpr` の案内での共有

**懸念:** 区分の判定（F-002）には、PR の差分、PR の head の木の計画書の `PR を作成した` の行、`origin/main` の同じ計画書の同じ PR マーカーの値を読む必要がある。`chief` は Go で判定できるが、`/fixpr` の案内（F-005）はエージェントが手順書に従って判定することになり、2 つの判定が食い違いうる。PR の head の木を読むには、head のコミットが手元に要る（今の `chief detail` は、表示のために PR の head のブランチを 1 つ fetch することがある。`CLAUDE.md:1300-1313`）。PR マーカーを head と `origin/main` の間で対応づける方法も決める必要がある（`### PR-N 作成ポイント` の見出しの番号で対応づけるか、見出しの全体で対応づけるか）。
**理由:** 決定的な判定はエージェントに任せず、テストのある Go の開発ツールに置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。案内と `chief` の区分が食い違うと、人が案内を見て選んだセッションと `chief` の送り先が変わる。
**案:** 判定を Go の 1 か所に置き、`chief` と `/fixpr` の案内の両方がそれを使う。たとえば、`origin/main` から build する判定のツール `decide`（`internal/decide`、タスク 0137）にサブコマンドを足し、`chief` は同じパッケージの関数を呼ぶ。計画書の値の読み方は、`internal/chief/task.go` の `readRequirement` と `internal/planmarker` の今の読み方を使い回す。
**関連:** AC-05〜AC-11・AC-26・AC-28

## H-03: スレッドの状態を読む問い合わせと、その境界の実装

**懸念:** `gh pr view` の JSON はスレッドの解決済みかどうかを返さないので、`gh api graphql` で PR の `reviewThreads` の `isResolved` とページの情報を読む問い合わせを足すことになる。問い合わせの形、1 ページの件数、ページ数か件数の上限（AC-24）、出力の大きさの上限、`internal/strictjson` での読み方、受け付ける要素の一覧（AC-23）を決める必要がある。`chief` が呼ぶネットワークの操作を固定するテスト（`internal/chief/network_test.go` など）と、`CLAUDE.md`・`chief_guide.md` の一覧（AC-37）も、同じ操作に合わせて変える。
**理由:** 応答は信頼しない入力であり、`encoding/json` が黙って補正する入力を受け付けると、未解決のスレッドの数を誤って読みうる。読み取りの操作を増やすことは、`/chief` の起動で承認する操作の範囲を広げる。
**案:** 問い合わせは、スレッドごとに `isResolved` だけを、ページの情報（`hasNextPage`・`endCursor`）とともに求める。著者・本文・パスの要素は求めない（AC-21）。応答は `strictjson` で読み、宣言していない要素は拒否する。上限は、今の issue の問い合わせ（`internal/chief/issue.go`）の大きさの上限の考え方にそろえる。
**関連:** AC-21〜AC-25・AC-37

## H-04: `/fixpr` が `/runpr` から呼ばれたことを知る方法

**懸念:** AC-30 は、`/runpr` の中で走る `/fixpr` で案内を示さないことを求める。`/fixpr` が、自分が直接実行されたか `/runpr` から呼ばれたかを知る方法を決める必要がある。
**理由:** 案内を示すかどうかで、`/fixpr` の動作を変えてはならない（AC-29）。呼び出し元の判定を誤っても、案内が出るか出ないかだけで済む形にする必要がある。
**案:** `/fixpr` の今の「Caller override」と同じく、`runpr.md` が `/fixpr` を走らせるときに、このセッションの指示として「`/runpr` から呼んでいる」ことを伝える。`/fixpr` の引数（PR 番号）は変えない。
**関連:** AC-29・AC-30・AC-33・AC-34

## H-05: `chief` のプロトコル番号

**懸念:** `chief send` が受け付けるコマンドに `/fixpr` が加わり、`chief detail` の出力の項目と、読む送り先の表の行が変わる。`chief` のプロトコル番号を上げるかを、ADR-0046 の「今の仕様の文書とプロトコル番号」の規則（副作用の条件が変わる変更で上げる）で決める必要がある。
**理由:** 上げるべき変更で上げないと、古い `chief.md` と新しい道具の組み合わせ、または新しい `chief.md` と入れ直していない古い道具の組み合わせが、黙って誤る。
**案:** 送る入力が増えるので、副作用の条件の変更として `origin/main` の値に 1 を足す。計画書と文書には「`main` の値 + 1」と書く（`CLAUDE.md` の「Protocol numbers」）。
**関連:** AC-13・AC-17・AC-38

## H-06: `/fixpr` を走らせた pane の読み取り（実行中の表示・報告・リセット）

**懸念:** `chief` は、pane で走っているコマンドの表示（`internal/chief/running.go`）、pane の最後の報告と、人が最後に入力したタスクのコマンドの読み取り（`internal/chief/screen_transcript.go` など）、pane のリセットの条件（ADR-0046「pane の選び方とリセット」）を、今のタスクのコマンドについて持つ。`/fixpr` を送ったとき、これらのどれに `/fixpr` を加えるかを決める必要がある。たとえば、文書の PR の `/fixpr` を、その PR を作った Claude Code の pane に送るとき、AC-18 のリセットの条件で文脈を空にしてよいかの判定に、`/fixpr` の報告を読む必要があるかを決める。画面と transcript の読み取りの例外（`CLAUDE.md` の「Declare, don't infer」）の範囲に、`/fixpr` の報告の形が入るかも確かめる必要がある。
**理由:** 読み取りに `/fixpr` を加えないと、`/fixpr` を走らせた pane が実行中に見えなかったり、`/fixpr` の後の `/runpr` の送信でリセットの条件を満たさなくなったりする。読み取りの形を増やすときは、実画面のサンプルで確かめた形だけを受け付けるという規則に従う必要がある。
**案:** 実行中の表示と人の最後のタスクのコマンドには `/fixpr` を加える。報告の読み取りを広げるかは、`/fixpr` の Final report の実画面・transcript のサンプルを取ってから決める。広げない場合は、`/fixpr` の後のリセットを人の選択肢として示す（`no_report` の扱い）。
**関連:** AC-13・AC-18・AC-38

## H-07: 状況の表と詳細の出力

**懸念:** `chief detail` の出力（`chief.md` が読む JSON）に、区分・読んだ値・`/fixpr` の送り先・未解決のスレッドの数・読めなかった理由を加える形と、`chief.md` の選択肢の示し方を決める必要がある。状況の表に新しい語（`/fixpr` の実行中など）を出すときは、状況の表の例外（`CLAUDE.md` の「Go Idioms」）の範囲に入るかも確かめる必要がある。
**理由:** 人は詳細を見て `/fixpr` と `/runpr` のどちらを送るかを選ぶので、区分と送り先が詳細から読めないと、送り先が正しいかを人が確かめられない（AC-12）。
**案:** `/runpr` の `Next`（`internal/chief/detail.go:465-468`）と同じ形の `Fixpr` の項目を加え、送れないときの `problem` に AC-14・AC-15 の理由を入れる。
**関連:** AC-12〜AC-16・AC-38
