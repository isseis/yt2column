# 設計への申し送り：0144 fixprguard finish の commit 専用制限時間の導入

要件定義（[01_requirements.md](01_requirements.md)）の段階で挙がった、設計（`02_architecture.md`）で決める事項である。設計書は、各項目について採った方法か、当てはまらない理由を記録する。

## H-01: `finish` の `git commit` にだけ専用の制限時間を適用する内部構造

**懸念:** 現行の `internal/fixprguard/gitstate.go:436-461` では、`Worktree.git` と `Worktree.gitRaw` が一律に `gitTimeout`（2 分）で `context.WithTimeout` を作っており、`Worktree.commit`（`internal/fixprguard/worktree.go:315`）も `w.git(ctx, "commit", args...)` を呼んでいる。`commit` だけに 30 分を適用する構造の選び方によっては、ほかの `git` 呼び出しに長い制限時間が誤って波及したり、将来追加される呼び出しが誤って長い方を選んだりするおそれがある。
**重要な理由:** `git config --list`（FIFO 対策）や `ls-remote`・`push`・`reset`・無視されるファイルの走査など、`finish` の `git commit` 以外の `git` 呼び出しは 2 分のまま保つ必要がある（AC-01、AC-02）。
**候補:** `gitTimeout`（2 分）を既定のまま維持し、制限時間を引数で受け取る非公開ヘルパー（例: `gitWithTimeout` / `gitRawWithTimeout`）または `commitTimeout`（`makeTimeout` と同じ 30 分、あるいは専用の定数 `commitTimeout = 30 * time.Minute`）を `Worktree.commit` の 1 か所だけから呼ぶ構成にする。`gitTimeout` を使う既存の `w.git` / `w.gitRaw` のシグネチャと既定の動作を変えないことで、他箇所への波及を防ぐ。
**関連:** F-001、AC-01、AC-02、4.5 保守性

## H-02: 専用制限時間と時間切れ時の振る舞いを実時間で待たずに検証するテスト手法

**懸念:** 制限時間は 30 分（`finish` の `git commit`）と 2 分（その他の `git` 呼び出し）であり、テストで実時間を待つことはできない。また、`Worktree` の既存テスト（`internal/fixprguard/test_helpers_git.go` の `gitRouter`）は本物の `git` を `cmdrunner.NewOS` で実行しており、渡された `ctx` の `Deadline()` の観測や `commit` 呼び出しだけの時間切れ注入を行う仕組みをどう設計するか決める必要がある。さらに、§4.3 が求める「`git commit` が時間切れになった後の `undoStage` が `commit` の時間切れに巻き込まれず独立した 2 分の制限時間で動くこと」について、runner から即座に `context.DeadlineExceeded` を返すだけでは、`Worktree.commit` が誤って外側の `ctx` を上書きしていても 30 分間は期限切れにならず欠陥を見逃しうる。
**重要な理由:** 制限時間の定数リテラル同士を比べるだけのテストは `CLAUDE.md`「Testing Strategy」で禁じられており、実際に `Worktree.Finish` 経由で `git commit` に渡る `context.Context` の期限と、ほかの `git` 呼び出しに渡る期限、さらに時間切れ時の `ErrGitFailed`（`commit timed out`）・`undoStage`（基準値一致時は `git reset`、不一致時は `git-state-changed`、および `ctx` の独立性）の経路を確かめ、実装を壊したときに失敗すること（壊し確認）を確認できる必要がある（AC-01、AC-02、AC-04、4.3 信頼性・可用性）。
**候補:** `gitRouter`（またはラッパー `cmdrunner.Runner`）で各 `git` 呼び出しの `ctx.Deadline()` から残り時間を記録して、`git commit` が 30 分以内でかつ 30 分に近い期限（下限を 2 分ではなく 30 分の近くに置き、5 分や 10 分の制限時間では失敗する範囲）を受け取り、同一 `Finish` 内や `Inspect`・`Push` の他 `git` 呼び出しが 2 分以内でかつ 2 分に近い期限（計測誤差を考慮した下限も設け、極端に短い制限時間では失敗する範囲）を受け取ることを検証する（`internal/fixprguard/github_test.go:453` の `TestGitHubCallsHaveTimeout` と同じ方式）。あわせて、`git commit` 呼び出しの時間切れ時に `ErrGitFailed`（`commit timed out`）とステージ取り消し・作業ツリー維持、およびフックによる状態変化時の `PartConfig` / `git reset` 未実行を検証する。§4.3 の `ctx` の独立性は、`commit` の制限時間だけを短く差し替えて `commit` の `ctx` を実際に期限切れさせた状態で `undoStage` が完走することを確かめる設計を検討する（`undoStage` 内の `git` 呼び出しに 2 分以内で未期限切れの `ctx` が渡ることを観測するだけでは、`commit` の `ctx` から派生させる誤りも 2 分の期限に縮むため見逃す）。
**関連:** F-001、AC-01、AC-02、AC-04、4.1 性能、4.3 信頼性・可用性

## H-03: 利用ガイドの制限時間記述を実装の定数と文書テストで照合するかどうかの判断

**懸念:** [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) には現行でも `interaction-limits` の 2 分（301 行目）や `read ignored files timed out` の 2 分（753 行目）、`review-state` の 15 分（328 行目）などの制限時間が書かれているが、`cmd/fixprguard/docs_test.go` は現在これらの制限時間値を実装の定数と機械照合していない。本タスクで追記する `finish` の 30 分・他 `git` 呼び出しの 2 分の記述を `docs_test.go` で実装の定数と照合するか、PR レビューでの手動確認にとどめるかを決める必要がある。
**重要な理由:** `CLAUDE.md`「Testing Strategy」は、文書の値とコードの照合を認める一方で、誤りの可能性が低く被害が小さく保守費用が上回る文書チェックの追加を禁じている。費用対効果を踏まえて判断し、`02_architecture.md` と `03_implementation_plan.md` の検証方法（自動テストか手動確認か）を揃える必要がある。
**候補:** `docs_test.go` に既存の制限時間照合がなく、`finish` の制限時間は頻繁に変わる値でもないため PR レビューでの手動確認とする案と、`internal/fixprguard` の定数を公開（またはテスト用アクセサで参照）して `docs_test.go` でガイドの `30 分`・`2 分` を実装の定数と照合する案を比較し、設計書で採否と理由を記録する。
**関連:** F-002、AC-06
