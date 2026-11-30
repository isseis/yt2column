# アーキテクチャ設計書：文書ガードの make のターゲット化

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

- **既存の仕組みと補助の再利用:** Makefile の `GOTEST` を使う。テストの補助は次のものを使い、新しい補助のパッケージや外部のツールを足さない（いずれも `c33f3a53` で確かめた）。
  - `cmd/yt2column/makefile_test.go`: `makeDryRun`（221 行目）、`firstGoTestArguments`（326 行目。`make test` の行を読むためだけに使う）、`writeStubFile`（569 行目）、`recipeStub` の `command`（591 行目）。
  - `Makefile:125-127`（`readme-sync-check`）: `go test` の出力をシェルの変数に取り、終了コードを取っておいてから出力を出す形。
  - `internal/ciskip/workflow_pin_test.go`: `readWorkflow`（67 行目）、`logicalShellLines`（1254 行目）。
  - `internal/doctestutil/markdown.go`: `SectionByHeading`（90 行目）。
- **キャッシュの正しさ:** 固定するテストは、Makefile、`ci.yml`、手順書をテストのプロセス自身で読む。Go のテスト結果キャッシュは、テストのプロセスが開いたファイルをキャッシュの鍵に入れるので、そのファイルだけを変えても、古い PASS がキャッシュから返ることはない（`cmd/yt2column/makefile_test.go:221-227` と同じ方針）。
- **文書のテストの規則:** 手順書を読むテストは、決まった目印で探した場所に、コマンドの値 `make doc-guard` があるかだけを確かめる。古いコマンドがないことは確かめない（`CLAUDE.md`「Testing Strategy」）。
- **図の省略（シンプルプロセス）:** 本タスクは、Makefile のターゲットの追加と、それを呼ぶ場所とテストと文書の変更だけで、構成要素の間の実行時のデータの流れを持たない。そのため Mermaid の図を省く。

### 1.2. 設計の際に決めたこと（2026-11-30）

- **CI の固定を 2 つのテストに分ける:** `internal/ciskip` のワークフローのテストは、`doc-guard` ジョブが `make doc-guard-ci` を走らせることと、ジョブに `-count=1` を持たない `go test` の行がないことだけを確かめる。レシピのフラグとパッケージは、`cmd/yt2column/makefile_test.go` が `makeDryRun` で確かめる（`go test` の引数の読み方は §3.2）。`make -n` を走らせる補助がすでに `cmd/yt2column` にあり、`internal/ciskip` に同じ補助を作らずに済むためである。人がこの推奨のとおりに選んだ。ADR: なし（テストの置き場所はこのタスクの中で閉じる）。
- **手順書の 3 か所を目印で探す:** 手順書のテストは、3 か所を見出しと項目の頭の語で探し、その範囲に `make doc-guard` のコードスパンがあることを確かめる。`.claude/commands/` の中のすべての `make` のターゲットが Makefile にあることを確かめる形では、文書ガードを呼ぶことを固定できないためである。人がこの推奨のとおりに選んだ。ADR: なし（確かめの形はこのタスクの中で閉じる）。
- **`CLAUDE.md` はパッケージを並べない:** 「Development Notes」は、パッケージを並べず、`doc-guard` ジョブが `make doc-guard-ci` を走らせ、対象が Makefile の `DOC_GUARD_PKGS` であることだけを書く。一覧を Makefile の 1 か所に置くためである。人がこの推奨のとおりに選んだ。ADR: なし（[ADR-0016](../../dev/adr/0016-document-test-policy.md) が定める正本の置き場所に、文書を合わせるだけである）。
- **出力の絞り方:** `make doc-guard` のレシピは、`readme-sync-check`（`Makefile:125-127`）と同じく、`go test` の出力をシェルの変数に取り、終了コードを取っておいてから、成功なら `ok` で始まる行だけを、失敗なら出力の全体を出す（§3.1）。`go test` のフラグを変えずに出力だけを変えられ、終了コードを `go test` のものから決められ、Makefile にすでにある形だからである。パイプ（`| grep`）で絞る形は、`pipefail` のない `sh` では `go test` の終了コードが失われるので採らない。一時ファイルに書く形は、後片付けが要り、macOS の `mktemp` は型を渡さないと `TMPDIR` を使わないので、テストで後片付けを確かめにくいため採らない。人は「成功したときは結果の行だけ」を選び、この手段は人に問わずに決めた。ADR: なし（要件の AC-02 を満たす手段の選択で、このタスクの中で閉じる）。
- **手順書のテストを `cmd/yt2column` に 1 つ置く:** 手順書の 3 か所のテストは、`cmd/yt2column/doc_guard_docs_test.go` の 1 つのテストにする。`fixprguard_guide.md` は `cmd/fixprguard/docs_test.go:38` も読むが、そこは `fixprguard` の値を照合するテストであり、文書ガードの呼び出しの 3 か所を 1 つの表で確かめるほうが、目印の追加と変更を 1 か所で済ませられるためである。どちらのパッケージも `DOC_GUARD_PKGS` にある。ADR: なし（テストの置き場所はこのタスクの中で閉じる）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本タスクは、本番のバイナリとブラウザ拡張のパッケージを変えない。変える箇所と足す箇所は次のとおりである（今の状態は、いずれも `origin/main` `c33f3a53` で確かめた）。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `Makefile:53`（`.PHONY`）、`Makefile:94-101`（`test`・`test-ci`） | 文書ガードのターゲットはない | `DOC_GUARD_PKGS`・`doc-guard`・`doc-guard-ci` を足し、2 つのターゲットを `.PHONY` に載せる。`test` と `test-ci` は変えない（F-001） |
| `.github/workflows/ci.yml:290-291` | `doc-guard` ジョブの手順 `Run documentation sync guards` が 7 パッケージの `go test -tags test -count=1` を直書きしている | `run` を `make doc-guard-ci` にする（F-002） |
| `.claude/commands/_lib/task-pr-handoff.md:35-37` | CHECKS のタスク文書のコマンドの場合が 3 パッケージの `go test -tags test` を直書きしている | `make doc-guard` にする（F-003） |
| `.claude/commands/_lib/simple-process.md:437-438` | 戻すコミットの手順 7 が同じコマンドを直書きしている | `make doc-guard` にする（F-003） |
| `docs/dev/guides/fixprguard_guide.md:780` | 「9. ツールを変更する場合」の、自動レビュアーの一覧を変える項目が同じコマンドを直書きしている | `make doc-guard` にする（F-003） |
| `CLAUDE.md:217-224`（「Test Commands」）、`CLAUDE.md:940-969`（「Development Notes」） | 「Test Commands」に文書ガードの項目がなく、「Development Notes」が 7 パッケージのコマンドを直書きしている | 2 つのターゲットの項目を足し、219 行目の固定の説明を合わせ、「Development Notes」をターゲットと `DOC_GUARD_PKGS` を指す形にし、文書ガードが読む文書の列挙に手順書の 3 か所を足す（F-004） |
| `cmd/yt2column/makefile_test.go` | `TestPreCommitGoTestMatchesMakeTest`（448 行目）が `make test`・pre-commit の `go-test` フック・`make test-ci` のフラグを確かめる | 変えない。同じファイルに、2 つのターゲットのレシピのテストと、`make doc-guard` の出力のテストを足す（F-005） |
| `cmd/yt2column/doc_guard_docs_test.go`（新しいファイル） | ない | 手順書の 3 か所のテストを置く（F-005） |
| `internal/ciskip/workflow_pin_test.go:1277-1322` | `TestWorkflowDocGuardDisablesCache` が、ジョブの `go test` の行に `-count=1` があることと、`go test` の行が 1 つ以上あることを確かめる | `go test` の行が 1 つ以上あることの代わりに、`make doc-guard-ci` を走らせることを確かめる。確かめることが変わるので、名前を `TestWorkflowDocGuardRunsMakeTarget` にする（F-005） |
| `docs/dev/adr/0016-document-test-policy.md`、`docs/dev/adr/0038-deadcode-and-race-free-timing.md` | 本 PR で決定を更新し、#1238 を指す食い違いの文を置く | 実装の PR で食い違いの文を外す（F-006） |
| `docs/tasks/0139_doc_guard_make_target/_checks/`（新しいディレクトリ） | ない | AC-04 を 1 回だけ確かめるシェルスクリプトを置く（§7.3） |

## 3. コンポーネント設計 (Component Design)

### 3.1. Makefile の 2 つのターゲット

新しい型や公開のインターフェースは足さない。一覧と CI のターゲットの形は次のとおりである。

```make
DOC_GUARD_PKGS := ./cmd/yt2column ./cmd/fixprguard ./cmd/chief ./cmd/mergepr \
                  ./cmd/numreserve ./internal/pipeline ./internal/chief

doc-guard-ci:
	$(GOTEST) -tags test -count=1 $(DOC_GUARD_PKGS)
```

- **`doc-guard` のフラグ:** `make test` の 1 つ目の行（`Makefile:95`）と同じ `-tags test -race -v` にする。違うのはパッケージだけである。
- **`doc-guard` の出力:** レシピは 1 つのシェルで次のことをする。
  1. `go test` の標準出力と標準エラーをシェルの変数に取り、終了コードを取っておく。
  2. 終了コードが 0 なら `ok` で始まる行だけを出し、0 でなければ出力の全体を出す。
  3. 取っておいた終了コードで終わる。
- **`doc-guard-ci`:** `-count=1` は `test-ci`（`Makefile:98-101`）と同じ理由で付け、`-race` は付けない（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。出力は絞らない。CI のログは会話の文脈に入らず、失敗を読むために全体が要るためである。
- 2 つのターゲットの上に、それぞれのフラグと出力の理由を英語のコメントで書く。

### 3.2. 固定するテスト

| テスト | 置き場所 | 確かめること | 対応 AC |
|---|---|---|---|
| 新しいテスト（2 つのターゲットのレシピ） | `cmd/yt2column/makefile_test.go` | `makeDryRun` で `doc-guard` と `doc-guard-ci` を展開し、どちらも `go test` が 1 回だけであること。`doc-guard` のレシピの行は `go test` で始まらないので、展開した出力の中で `go` と `test` が続く 2 語を、行のどこにあっても数える。`go test` の引数は、その 2 語の後から、最初のシェルの記号（`>`・`;`・`|`・`&` で始まる語）の前までとし、`./` で始まるものをパッケージ、それ以外をフラグとみなす。`doc-guard` のフラグが `make test` の 1 つ目の `go test` の行のフラグと一致すること。`doc-guard-ci` のフラグが `-tags test` と `-count=1` を持ち、`-race` を持たないこと。`doc-guard-ci` の `go test` の行は、パッケージの後にシェルの記号を持たない（出力をそのまま出す）こと。2 つのパッケージの並びが一致し、空でなく、このテストのパッケージ `./cmd/yt2column` を含むこと | AC-01・AC-03・AC-10・AC-14 |
| 新しいテスト（`make doc-guard` の出力） | `cmd/yt2column/makefile_test.go` | 偽の `go` を `PATH` の先頭に置いて `make doc-guard` を走らせる。偽の `go` の `test` は、`-v` の形の決まった出力（`=== RUN` の行、`--- PASS` か `--- FAIL` の行、`ok` か `FAIL` の行）を出し、成功の場合は 0、失敗の場合は 1 で終わる。成功の場合は、出力が `ok` の行だけで、終了コードが 0 であること。失敗の場合は、出力が偽の `go` の出力の全体で、終了コードが 0 でないこと | AC-02・AC-11・AC-14 |
| `TestWorkflowDocGuardRunsMakeTarget`（`TestWorkflowDocGuardDisablesCache` を変えて改名） | `internal/ciskip/workflow_pin_test.go` | `doc-guard` ジョブの `run` の論理行のどれかが、語に分けて `make doc-guard-ci` と一致すること。ジョブの `go test` の行は、今のとおり `-count=1` を持つこと（`go test` の行がないときも通す） | AC-05・AC-12 |
| 新しいテスト（手順書の 3 か所） | `cmd/yt2column/doc_guard_docs_test.go` | 3 か所を次の目印で探し、見つからないときと、その範囲に `make doc-guard` のコードスパンがないときに失敗すること | AC-06・AC-13 |

手順書の 3 か所の目印は次のとおりである。

| 文書 | 探す範囲 |
|---|---|
| `.claude/commands/_lib/task-pr-handoff.md` | 見出し `## Inputs the calling command must supply` の節の中の、行頭が `- **CHECKS**` の項目（次の行頭の `- **` まで） |
| `.claude/commands/_lib/simple-process.md` | 見出し `## Returning to the full process` の節の中の、`**The return commit.**` の後の、行頭が `7. ` の項目（次の行頭の番号の項目か、行頭から始まる空でない段落まで） |
| `docs/dev/guides/fixprguard_guide.md` | 見出し `## 9. ツールを変更する場合` の節の中の、行頭が `- 自動レビュアーを一覧に加えるとき` の項目の最初の行 |

- 見出しと項目の頭の語は、探す場所の目印として使う。日本語の見出しと項目の頭の語は、`CLAUDE.md`「Go Idioms」のガードのテストのリテラルの例外に当たる。
- どのテストも、Makefile、`ci.yml`、手順書をテストのプロセスで読む（§1.1「キャッシュの正しさ」）。
- 偽の `go` は、`writeStubFile` で書き、`recipeStub` と同じく、テストの一時ディレクトリに置く。新しいテストのヘルパーのファイルは要らない（`docs/dev/conventions/test_organization.md`）。

### 3.3. 文書と ADR

- **`CLAUDE.md`「Test Commands」:** `make test-parse-norace` の項目の後に、`make doc-guard` と `make doc-guard-ci` の項目を足す。前者は、タスク文書のコマンドが PR の前に走らせ、`make test` とキャッシュを共有し、成功したときは結果の行だけを出すことを述べる。後者は、CI の `doc-guard` ジョブが走らせ、`-count=1` で `-race` なしであることを述べる。219 行目の、`TestPreCommitGoTestMatchesMakeTest` が 3 つの経路のずれを防ぐという文は、`make doc-guard` も `make test` と同じフラグに固定されることに合わせる。
- **`CLAUDE.md`「Development Notes」:** `CLAUDE.md:966-967` の CI のジョブの説明を、「`doc-guard` ジョブは `make doc-guard-ci` を走らせ、対象は Makefile の `DOC_GUARD_PKGS`」の形にする。同じ段落の、文書ガードが読む文書の列挙に、手順書の 3 か所の文書ガードのコマンドを足す。
- **ADR:** 実装の PR で、ADR-0016 と ADR-0038 の決定の下の食い違いの文を外す（`docs/dev/conventions/adr.md`「Discrepancy statements」）。

## 4. エラーハンドリング設計 (Error Handling Design)

- **`make doc-guard`:** `go test` が失敗したときは、0 以外の終了コードで終わる。`go test` が失敗したときは、出力の全体を出す。
- **固定するテスト:** ファイルを読めないとき、目印が見つからないとき、値が合わないときに `testing.T` で失敗する。
- 本番のコードとエラーの型は、足しも変えもしない。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A: `docs/dev/security.md` の適用条件（外部コマンド `yt-dlp`、API キー、キャッシュディレクトリ、ネットワーク送信、信頼できないテキストの埋め込み）のいずれにも当たらない。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A: 本番の実行時の処理の流れを足しも変えもしない。`make doc-guard` の手順は §3.1 に書いた。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト・ガードのテスト

- **実行の経路:** `cmd/yt2column` の新しいテストは `make test` と `make doc-guard-ci`（CI の `doc-guard` ジョブ）で走る。`internal/ciskip` のテストは `make test` で走る。
- **壊して確かめる義務:** 実装の時に、次の変更でそれぞれのテストが失敗することを、実際に壊して確かめ、コミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。
  - **2 つのターゲットのレシピ:** `doc-guard` から `-race` を外す。`doc-guard-ci` から `-count=1` を外す。`doc-guard-ci` から `-tags test` を外す。`doc-guard-ci` に `-race` を足す。片方のターゲットのパッケージを変える。2 つのターゲットから `./cmd/yt2column` を外す。片方のターゲットに 2 つ目の `go test` を足す。
  - **`make doc-guard` の出力:** 成功のときもファイルの全体を出す。失敗のときに `ok` の行だけを出す。終了コードを常に 0 にする。`doc-guard-ci` の `go test` の後にパイプを足す。
  - **ワークフロー:** `ci.yml` の `run` を元の `go test` に戻す。ジョブに `-count=1` のない `go test` の行を足す。
  - **手順書:** 3 か所のそれぞれで `make doc-guard` を元のコマンドに戻す。3 か所のそれぞれで目印の見出しか項目の頭の語を変える。

### 7.2. 統合テスト・セキュリティテスト

- N/A: 外部コマンド、ネットワーク、セキュリティの境界を対象にしない。

### 7.3. 一時スクリプト

- **`_checks/` のシェルスクリプト（AC-04）:** マージの基点の `ci.yml:291` の `go test` のパッケージの並びと、PR の先端の `DOC_GUARD_PKGS` の並びが一致することを、PR のブランチで 1 回だけ確かめる。`make test` と CI は走らせない（`docs/dev/conventions/requirements_process.md` §4「Temporary scripts (`_checks/`)」）。

## 8. 実装優先順位 (Implementation Priorities)

変更は小さく、Makefile のターゲットとその呼び出しとテストが互いに依存する（ターゲットがないと呼び出しのテストが通らない）ので、1 つのフェーズで行う。

1. **フェーズ 1:** Makefile のターゲット、`ci.yml`、手順書の 3 か所、`CLAUDE.md`、固定するテスト、AC-04 の一時スクリプト、ADR の食い違いの文の削除。

## 9. 将来の拡張性 (Future Extensibility)

- 文書ガードの対象を足すときは、Makefile の `DOC_GUARD_PKGS` にパッケージを足す。手順書と CI と `CLAUDE.md` は変えなくてよい。

## 変更履歴

- 2026-11-30 承認（isseis、#1240）
