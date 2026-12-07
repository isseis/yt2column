# 設計への申し送り：0155 fixprguard finish の build-checks-failed の出力に失敗箇所を残す

要件定義（[01_requirements.md](01_requirements.md)）の段階で挙がった、設計（`02_architecture.md`）で決める事項である。設計書は、各項目について採った方法か、当てはまらない理由を記録する。

## H-01: 失敗箇所が末尾に残ることを実際の `make test` で確かめる方法

**懸念:** AC-10 は、実装の後のリポジトリで、最初のパッケージのテストを 1 つ失敗させた `make test` の出力の末尾 32 KiB に、失敗したテストとパッケージの行が残ることを求める。これは、実際の `go test` の出力の形と、後続のパッケージの出力が十分に小さいことに依存する。`fixprguard` の単体テストは偽の runner を使うので（`internal/fixprguard/worktree_flow_test.go:548-567` の `TestFinishBuildCheckFailureOutput`）、この性質を確かめられない。後続のパッケージのテストが `t.Log` を経ずに標準出力へ直接書くと、`-v` がなくても後ろの出力が増えうる。
**重要な理由:** issue #1356 の直し方が実際に効くかどうかは、この確かめだけが示す。確かめを恒久のテストにすると、`make test` の中で `make test` を走らせることになる。
**候補:** 実装の PR で 1 回だけ確かめる。どちらかの形を設計で選ぶ。
- 手で走らせて結果を計画書に記録する。
- 一時スクリプト（`_checks/`）にする。この場合は、[requirements_process.md](../../dev/conventions/requirements_process.md)「Temporary scripts (`_checks/`)」の 4 つの性質に従う。テストを失敗させる変更は作業ツリーに残さない。

失敗させるパッケージは、`go list ./...` が最初に挙げるテストを持つパッケージとする。末尾を取り出す方法は `finish` と同じ（標準出力、標準エラー出力の順に連結して末尾 32,768 バイト）にする。
**関連:** F-002、AC-10

## H-02: 上限の値（32 KiB）の確かめ方

**懸念:** `TestFinishBuildCheckFailureOutput` は、上限を定数 `maxBuildOutputTail` で参照している。そのため、定数の値を 32 KiB 以外に変えても通る。一方、定数とその値を比べるだけのテストは、`CLAUDE.md` の「Testing Strategy」（「Do not assert that a constant equals its own literal」）で禁じられている。
**重要な理由:** AC-07 は、返す量が 32,768 バイトであることを求める。
**候補:** 次のどれかを設計で選ぶ。
- 値の確かめを `static`（コードに `32 << 10` などの値があること）で行う。
- 32,768 バイトより長い出力を偽の runner に返させ、返った `output` の中身の長さと末尾が期待どおりであることを確かめる。期待する長さは定数ではなく、テストの中の値で書く。

あわせて、連結が 32,768 バイト以下のときに全体を返すこと（AC-07 の後半）も確かめるかを決める。
**関連:** F-002、AC-07

## H-03: ガイドの上限の値を文書のテストで実装と照合するか

**懸念:** [fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の 8 章の `build-checks-failed` の行は、上限の値（今は 8 KiB）を書いている。今のところ、これを `maxBuildOutputTail` と照合するテストはない。
**重要な理由:** `CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」は、値の照合を認めている。一方で、誤りが起きにくい、害が小さい、または保守の費用が見合わない文書の確かめは足さないとも定めている。
**候補:** 照合のテストを足すか、PR のレビューで読む（`manual`）かを設計で決める。足すなら、ガイドの表の行を見つける方法も決める。
**関連:** F-003、AC-11
