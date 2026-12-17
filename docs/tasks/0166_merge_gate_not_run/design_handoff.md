# 設計への引き継ぎ（0166）

`01_requirements.md` を書く中で出た、設計で決める事項である。`02_architecture.md` は、各項目について採った方法か、当たらない理由を記録する。

## H-01: 0〜8 秒の `unavailable` の記録を書いたエージェントの確かめ

**懸念:** #1351・#1352・#1353 のマージの前のクロスチェックと PR を開く前の部分レビューの `unavailable` の記録（`0s`・`2s`・`8s`）は、`Co-Authored-By` の行がないので OpenCode が書いたと推せる。しかし、会話の記録が残っておらず確かめていない（要件定義書 1 節の背景）。Claude Code の記録だった場合は、`Agent` の起動がすぐに失敗する原因（モデルの指定、利用上限、ツールの形）が別にあり、F-001 では塞がらない。
issue が挙げるほかの文脈（`/runpr` を入れ子で走らせたか、staff から送られたか）も、同じ突き合わせで確かめる。F-001 は、起動できない文脈の `/runpr` のマージの前のクロスチェックを、文脈の種類によらず止める。そのため、その記録は書かれなくなる。PR を開く前の部分レビューの記録は変わらない。原因が Claude Code の `Agent` の起動にあれば、どちらの記録も残る。
**理由:** 原因が Claude Code にあれば、F-002 のとおり記録して進む範囲が残り、issue の「やること 1」が答えきれない。
**案:** 該当する commit の作者の日時と、その時刻に Herdr の workspace で動いていた pane の種類を、手元に残る記録（Claude Code の transcript、OpenCode の DB、chief と staff の依頼の記録）から突き合わせる。突き合わせられなければ、OpenCode で今の `runpr.md` の merge gate に当たる場面を 1 回再現し、記録される理由を確かめる。結果を設計書に記録し、Claude Code の記録と分かったときは別の issue を起こす（要件定義書 2.3 節）。
**関連:** 1 節の背景、2.3 節、F-001

## H-02: 起動できない文脈を `/runpr` がどう見分けるか

**懸念:** `runpr.md` は今、マージの前のクロスチェックを走らせてから、起動の手順のステップ 2 で `agent-cannot-call` を決める（`.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」のステップ 3）。F-001 では、基準をとる前（`review-begin` の前）に止まる必要がある。見分けを `runpr.md` のステップ 3 の「Merge gate」の条件に置くか、`_lib/cross-check-review.md` に新しい入口を置くか、判定のツールに置くかを決める。OpenCode はアダプタを持たず、`_lib/harness.md` の「OpenCode Fallback Rules」で動くので、見分けをどこでどの値から行うかで、OpenCode の弱いモデルが読み落とす余地が変わる。
**理由:** 見分けを読み落とすと、`/runpr` は `review-begin` に進む。そのときも、起動の段で起動できないと分かれば記録せずに止まる（AC-06、要件定義書 4.3 節）。2 つの段の止まり方が同じになるよう決める。
**案:** `runpr.md` のステップ 3 の「Merge gate」の条件の後、基準の前に 1 つの段を置き、ハーネスの判定（`_lib/harness.md` の「Deterministic Harness Detection」）と PR の種類の役割の行（`_context.md` の「Harness model mapping」の `Launch`）だけから決める。文の解釈を減らすため、表を引く手順を短い固定の形で書く。
**関連:** AC-01・AC-03・AC-05・AC-06・4.3

## H-03: staff のツールが Claude Code の runpr の手順の条件を状態から決める方法

**懸念:** AC-10 の 3 つの条件を、staff のツールが git と GitHub の状態から決める方法を決める必要がある。特に「見ていないコミットがある」を、`/runpr` と同じ判定（判定のツールの `merge-gate` のモード）で求めるか、別の近似（PR の head が、最後のマージの前のクロスチェックの記録より先にある、など）で求めるか。判定のツールの `merge-gate` のモードは `LAST_REVIEWED`・PLAN・SIDE を引数にとり、`runpr.md` はそれらを手順 2 と `fixprguard pr-state` から求める。staff のツールがそれらを同じに求められるかを確かめる。また、「その依頼の送り先が起動できない文脈のエージェントだった」を、依頼の記録の送り先の行と、ハーネスの対応表から決める方法も決める。
**理由:** `/runpr` と staff の判定が食い違うと、`/runpr` が止まったのに staff が Claude Code へ送らず「`/runpr` がマージせずに終わった」で止まるか、`/runpr` が止まっていないのに Claude Code へ送る。前者は人の手間で済み、後者は無駄な実行になる。
**案:** staff のツールは、`origin/main` の判定のツールを `_lib/decide-tool.md` と同じ形で呼び、`merge-gate` のモードの出力を契約どおりに読む。引数の求め方は `runpr.md` と同じ値から求め、求められなければ「読めない」でワークフローを止める（0149 の AC-28）。chief のツールのプロトコル番号を上げるかも決める。
**関連:** AC-10・AC-11・4.2・4.4

## H-04: 送り先の表に足す行と、chief と staff の読み取り

**懸念:** 送り先の表は、chief のツールが `origin/main` から読み、行が欠けるか増えると何も送らない（`.claude/commands/_context.md` の「Command routing」の注記。今は 13 行がそれぞれ 1 回ずつあることを求める）。行を足すと、chief と staff のツールの表の読み取りと、注記の行の数と、表を読むテストを同時に変える必要がある。`main` に入れる順番によっては、古いツールが新しい表を読めなくなる（行の数の検査）か、新しいツールが古い表を読めなくなる。行の名前（`runpr-merge-gate` など）も決める。
**理由:** 表を読めないと、chief と staff は何も送らない（AC-09）。
**案:** 表の行とツールの読み取りを 1 つの PR で変え、利用者がマージの後にツールを入れ直す。古いツールが新しい表で止まる間の扱いを、PR の説明と計画書に書く。
**関連:** AC-09・4.5

## H-05: `/runpr` の報告の NEXT と、chief の読み取り

**懸念:** AC-02 で止まった `/runpr` の報告の `NEXT` の行の形を決める。今の `NEXT` は、マージの後に勧める命令（`/mkarch`・`/mkplan`・`/runplan <task>`）か `なし` だけを示し（`.claude/commands/runpr.md` の NEXT の定義）、chief はそれ以外の形を読めない（`internal/chief/screen_report.go` の `nextCommand`）。chief は workspace のすべての pane の報告を読んで自動送信を照合し（`internal/chief/autosend.go` の `reportsAgree`）、読めない NEXT の行と `なし` の NEXT の行を、どちらも一致しないものとして扱う（NEXT の行がない pane だけが照合を通る）。止まった OpenCode の pane に読めない NEXT か `なし` の NEXT が残ると、別の pane の Claude Code の `/runpr` がマージした後の自動送信が止まる。chief は `runpr.md` の NEXT の行の例を読むテスト（`internal/chief/runpr_next_doc_test.go`）も持つ。
**理由:** NEXT の形を変えると、chief の読み取りとテストが通らなくなるか、chief が誤って自動送信の照合を通す。
**案:** NEXT は `なし` とし、Claude Code で `/runpr <PR>` を走らせることは NEXT の行の外の報告の文に書く。今の照合では `なし` の pane があると自動送信が止まるので、照合の規則を変えるか、止まった報告に NEXT の行を書かないかを決める。
**関連:** AC-02・AC-04

## H-06: staff の止まった理由と依頼の記録の種類

**懸念:** AC-15 の Claude Code の runpr の手順の依頼の見分けを、staff のツールの出力と依頼の記録の形（0149 設計書の 3.6）にどう足すかと、AC-14 で止まるときに staff の pane に示す文を決める。止まった理由の種類は、要件定義書で今の「送り先の pane を選べない」と決めている。
**理由:** 依頼の記録は後で chief が読む（0149 の F-007）ので、形を変えると読み手にも及ぶ。
**案:** 手順の種類に Claude Code の runpr の手順を足し、staff の pane に示す文で Claude Code での `/runpr` を案内する。
**関連:** AC-14・AC-15

## H-07: Claude Code の runpr の手順の待ち受けの上限

**懸念:** Claude Code の runpr の手順には、0149 の待ち受けの規則がそのまま当たる（AC-13）。依頼の終わりの待ち受けには上限がある（[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-25a）。今の runpr の手順の上限（`internal/chief/staff.go` の値）は、マージの前のクロスチェックを走らせない staff の `/runpr` を前提に決めた。この手順では、ワーカー（最大 30 分）、直しの確かめ、記録の push、CI の待機（最大 60 分）がさらに加わる。
**理由:** 上限を超えると、staff は入力を送った後に時間切れで止まる。人が解除するまで staff は稼働中のまま残り、`/runpr` は見守られずにマージの質問まで進む。
**案:** Claude Code の runpr の手順の上限を、ワーカーと CI の待機の上限の和を見込んだ値にするか、runpr の手順の上限を見直すかを決める。
**関連:** AC-13・AC-15
