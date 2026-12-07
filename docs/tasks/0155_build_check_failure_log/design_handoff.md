# 設計への申し送り：0155 fixprguard finish の build-checks-failed の出力に失敗箇所を残す

要件定義（[01_requirements.md](01_requirements.md)）の段階で挙がった、設計（`02_architecture.md`）で決める事項である。設計書は、各項目について採った方法か、当てはまらない理由を記録する。

## H-01: 失敗箇所が末尾に残ることを実際の `make test` で確かめる方法

**懸念:** AC-10 は、実装の後のリポジトリで、最初のパッケージのテストを 1 つ失敗させた `make test` の出力の末尾 16 KiB に、失敗したテストとパッケージの行が残ることを求める。これは、実際の `go test` の出力の形に依存する。`fixprguard` の単体テスト（`internal/fixprguard/worktree_flow_test.go:548-567` の `TestFinishBuildCheckFailureOutput`）は偽の runner の出力を使い、実際の `go test` を走らせない。
**重要な理由:** issue #1356 の直し方が実際の出力で効くかどうかを示すのは、この確かめである。確かめを恒久のテストにすると、`make test` の中で `make test` を走らせることになる。
**候補:** 実装の PR で 1 回だけ確かめる。どちらかの形を設計で選ぶ。
- 手で走らせて結果を計画書に記録する。
- 一時スクリプト（`_checks/`）にする。この場合は、[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」の 4 つの性質に従う。テストを失敗させる変更は作業ツリーに残さない。

失敗させるパッケージは、`go list -tags test ./...` が最初に挙げるテストを持つパッケージとする（`-tags test` がないと、`//go:build test` のテストのファイルが数えられない）。末尾を取り出す方法は `finish` と同じ（標準出力、標準エラー出力の順に連結して末尾 16,384 バイト）にする。
**関連:** F-002、AC-10

## H-02: 上限の値（16 KiB）の確かめ方

**懸念:** `TestFinishBuildCheckFailureOutput` は、上限を数値ではなく定数 `maxBuildOutputTail` で参照している（`internal/fixprguard/worktree_flow_test.go:551`・`:564`）。一方、定数とその値を比べるだけのテストは、`CLAUDE.md` の「Testing Strategy」（「Do not assert that a constant equals its own literal」）で禁じられている。
**重要な理由:** AC-07 は、返す量が 16,384 バイトであることを求める。
**候補:** 次のどれかを設計で選ぶ。
- 値の確かめを `static`（コードに `16 << 10` などの値があること）で行う。
- 16,384 バイトより長い出力を偽の runner に返させ、返った `output` の中身の長さと末尾を確かめる。期待する長さは定数ではなく、テストの中の値で書く。

あわせて、連結が 16,384 バイト以下のときに全体を返すこと（AC-07 の後半）も確かめるかを決める。
**関連:** F-002、AC-07

## H-03: ガイドの上限の値を文書のテストで実装と照合するか

**懸念:** [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の `build-checks-failed` の行は、上限の値（今は 8 KiB）を書いている。今のところ、これを `maxBuildOutputTail` と照合するテストはない。
**重要な理由:** `CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」は、値の照合を認めている。一方で、誤りが起きにくい、害が小さい、または保守の費用が見合わない文書の確かめは足さないとも定めている。
**候補:** 照合のテストを足すか、PR のレビューで読む（`manual`）かを設計で決める。足すなら、ガイドの表の行を見つける方法も決める。
**関連:** F-003、AC-11

## H-04: 各ハーネスで `finish` の出力がエージェントにまるごと届くか

**懸念:** `finish` は結果を 1 行の JSON で標準出力に書き、`/fixpr` はそれを `long-run` の実行ごとのディレクトリの `stdout` から読む（`.claude/commands/_lib/harness.md`「The `long-run` contract」）。Claude Code は、シェルの出力が約 30,000 文字を超えると先頭の約 2 KB だけを会話に入れる（要件定義書の §1 の背景）。Read ツールで読んだときに長い 1 行がどこまで会話に入るかは確かめていない。16 KiB の `output` は、JSON のエスケープの後も約 18,000 文字という見込み（確かめていない）だが、エスケープで長くなる文字（制御文字の `\u00XX` など）が多い出力ではもっと長くなる。Antigravity の `read_file` は 1 回で最大 800 行または 46,080 バイトを返し、超える分はページ送りで読む（`.claude/commands/_lib/harness-antigravity.md`「file-io」）。不正な UTF-8 や制御文字の多い 16 KiB の `output` は、JSON にすると 46,080 バイトを超えうる。OpenCode の上限は確かめていない。また、届いた JSON が途中で切れていれば、`/fixpr` はそれを JSON として読めず、`build-checks-failed` ではなく `finish` の結果を読めない停止として扱う（`.claude/commands/fixpr.md` Phase 4 の「`finish` interrupted or unreadable」）。
**重要な理由:** エージェントに届くのが `output` の先頭だけなら、失敗の行がある末尾の終わりが読まれず、issue #1356 の目的を果たせない。AC-09 は `.claude/commands/fixpr.md` を変えないと定めている。
**候補:** 設計で、Claude Code・Antigravity・OpenCode のそれぞれについて、`/fixpr` が `stdout` を読む方法で 16 KiB の `output` を持つ JSON がまるごと会話に入るかを確かめる。入らないハーネスがあれば、読み方を変える必要があるかを判断し、`fixpr.md` を変える必要があるなら要件定義書の決定の変更として扱う。
**関連:** F-002、AC-07、AC-09、§4.1
