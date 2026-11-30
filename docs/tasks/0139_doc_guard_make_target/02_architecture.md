# アーキテクチャ設計書：文書ガードの make のターゲット化

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

- **既存の仕組みと補助の再利用:** Makefile の `GOTEST` と、`cmd/yt2column/makefile_test.go` の `makeDryRun`（221 行目）・`firstGoTestArguments`（326 行目）、`internal/ciskip/workflow_pin_test.go` の `readWorkflow`（67 行目）・`logicalShellLines`（1254 行目）、`internal/doctestutil` の節を切り出す関数を使い、新しい補助のパッケージや外部のツールを足さない（いずれも `c33f3a53` で確かめた）。
- **キャッシュの正しさ:** 固定するテストは、Makefile、`ci.yml`、手順書をテストのプロセス自身で読む。Go のテスト結果キャッシュは、テストのプロセスが開いたファイルをキャッシュの鍵に入れるので、そのファイルだけを変えても、キャッシュされた PASS は残らない（`cmd/yt2column/makefile_test.go:221-227` と同じ方針）。
- **文書のテストの規則:** 手順書を読むテストは、決まった目印で探した場所に、コマンドの値 `make doc-guard` があるかだけを確かめる。古いコマンドがないことは確かめない（`CLAUDE.md`「Testing Strategy」）。
- **図の省略（シンプルプロセス）:** 本タスクは、Makefile のターゲットの追加と、それを呼ぶ場所とテストと文書の変更だけで、構成要素の間の実行時のデータの流れを持たない。そのため Mermaid の図を省く。

### 1.2. 設計の際に決めたこと（2026-11-30）

- **CI の固定を 2 つのテストに分ける:** `TestWorkflowDocGuardDisablesCache`（`internal/ciskip/workflow_pin_test.go:1277-1322`）は、`doc-guard` ジョブが `make doc-guard-ci` を走らせることと、ジョブに `-count=1` を持たない `go test` の行がないことだけを確かめる。レシピのフラグとパッケージは、`cmd/yt2column/makefile_test.go` が `makeDryRun` と `firstGoTestArguments` で確かめる。`make -n` を走らせる補助がすでに `cmd/yt2column` にあり、`internal/ciskip` に同じ補助を作らずに済むためである。人がこの推奨のとおりに選んだ。ADR: なし（テストの置き場所はこのタスクの中で閉じる）。
- **手順書の 3 か所を目印で探す:** 手順書のテストは、3 か所を見出しと項目の頭の語で探し、その範囲に `make doc-guard` のコードスパンがあることを確かめる。`.claude/commands/` の中のすべての `make` のターゲットが Makefile にあることを確かめる形では、文書ガードを呼ぶことを固定できないためである。人がこの推奨のとおりに選んだ。ADR: なし（確かめの形はこのタスクの中で閉じる）。
- **`CLAUDE.md` はパッケージを並べない:** 「Development Notes」は、パッケージを並べず、`doc-guard` ジョブが `make doc-guard-ci` を走らせ、対象が Makefile の `DOC_GUARD_PKGS` であることだけを書く。一覧を Makefile の 1 か所に置くためである。人がこの推奨のとおりに選んだ。ADR: なし（[ADR-0016](../../dev/adr/0016-document-test-policy.md) が定める正本の置き場所に、文書を合わせるだけである）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本タスクは、本番のバイナリとブラウザ拡張のパッケージを変えない。変える箇所と読むだけの箇所は次のとおりである（いずれも `origin/main` `c33f3a53` で確かめた）。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `Makefile:53`（`.PHONY`）、`Makefile:94-101`（`test`・`test-ci`） | 文書ガードのターゲットはない | `DOC_GUARD_PKGS`・`doc-guard`・`doc-guard-ci` を足し、2 つのターゲットを `.PHONY` に載せる。`test` と `test-ci` は変えない（F-001） |
| `.github/workflows/ci.yml:290-291` | `doc-guard` ジョブの手順が 7 パッケージの `go test -tags test -count=1` を直書きしている | `run` を `make doc-guard-ci` にする（F-002） |
| `.claude/commands/_lib/task-pr-handoff.md:35-37` | CHECKS のタスク文書のコマンドの場合が 3 パッケージの `go test -tags test` を直書きしている | `make doc-guard` にする（F-003） |
| `.claude/commands/_lib/simple-process.md:437-438` | 戻すコミットの手順 7 が同じコマンドを直書きしている | `make doc-guard` にする（F-003） |
| `docs/dev/guides/fixprguard_guide.md:780` | 「9. ツールを変更する場合」の、自動レビュアーの一覧を変える項目が同じコマンドを直書きしている | `make doc-guard` にする（F-003） |
| `CLAUDE.md:217-224`（「Test Commands」）、`CLAUDE.md:966-967`（「Development Notes」） | 「Test Commands」に文書ガードの項目がなく、「Development Notes」が 7 パッケージのコマンドを直書きしている | 2 つのターゲットの項目を足し、「Development Notes」をターゲットと `DOC_GUARD_PKGS` を指す形にする（F-004） |
| `internal/ciskip/workflow_pin_test.go:1277-1322` | `TestWorkflowDocGuardDisablesCache` が、ジョブの `go test` の行に `-count=1` があることと、`go test` の行が 1 つ以上あることを確かめる | `go test` の行が 1 つ以上あることの代わりに、`make doc-guard-ci` を走らせることを確かめる（F-005） |
| `cmd/yt2column/makefile_test.go:436-473` | `TestPreCommitGoTestMatchesMakeTest` が `make test`・pre-commit の `go-test` フック・`make test-ci` のフラグを確かめる | 変えない。同じファイルに 2 つのターゲットのテストを足す（F-005） |
| `docs/dev/adr/0016-document-test-policy.md`、`docs/dev/adr/0038-deadcode-and-race-free-timing.md` | 本 PR で決定を更新し、食い違いの文を置く | 実装の PR で食い違いの文を外す（F-006） |

## 3. コンポーネント設計 (Component Design)

### 3.1. Makefile の 2 つのターゲット

新しい型や公開のインターフェースは足さない。Makefile の形は次のとおりである。

```make
DOC_GUARD_PKGS := ./cmd/yt2column ./cmd/fixprguard ./cmd/chief ./cmd/mergepr \
                  ./cmd/numreserve ./internal/pipeline ./internal/chief

doc-guard:
	$(GOTEST) -tags test -race -v $(DOC_GUARD_PKGS)

doc-guard-ci:
	$(GOTEST) -tags test -count=1 $(DOC_GUARD_PKGS)
```

- **`doc-guard`:** フラグは `make test` の 1 つ目の行（`Makefile:95`）と同じにする。違うのはパッケージだけである。
- **`doc-guard-ci`:** `-count=1` は `test-ci`（`Makefile:98-101`）と同じ理由で付け、`-race` は付けない（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。
- 2 つのターゲットの上に、それぞれのフラグの理由を英語のコメントで書く。

### 3.2. 固定するテスト

| テスト | 置き場所 | 確かめること | 対応 AC |
|---|---|---|---|
| 新しいテスト（2 つのターゲット） | `cmd/yt2column/makefile_test.go` | `makeDryRun` で `doc-guard` と `doc-guard-ci` を展開し、どちらも `go test` の行が 1 つだけであること。`doc-guard` のフラグ（`./` で始まらない引数）が `make test` の 1 つ目の `go test` の行のフラグと一致すること。`doc-guard-ci` のフラグが `-tags test` と `-count=1` を持ち、`-race` を持たないこと。2 つのパッケージ（`./` で始まる引数）の並びが一致し、空でなく、このテストのパッケージ `./cmd/yt2column` を含むこと | AC-01・AC-02・AC-10・AC-13 |
| `TestWorkflowDocGuardDisablesCache`（変更） | `internal/ciskip/workflow_pin_test.go` | `doc-guard` ジョブの `run` の論理行のどれかが、語に分けて `make doc-guard-ci` と一致すること。ジョブの `go test` の行は、今のとおり `-count=1` を持つこと（`go test` の行が 0 のときも通す） | AC-04・AC-11 |
| 新しいテスト（手順書の 3 か所） | `cmd/yt2column` の文書ガードのテストのファイル（計画で決める） | 3 か所を次の目印で探し、見つからないときと、その範囲に `make doc-guard` のコードスパンがないときに失敗すること | AC-06・AC-12 |

手順書の 3 か所の目印は次のとおりである。

| 文書 | 探す範囲 |
|---|---|
| `.claude/commands/_lib/task-pr-handoff.md` | 見出し `## Inputs the calling command must supply` の節の中の、行頭が `- **CHECKS**` の項目（次の行頭の `- **` まで） |
| `.claude/commands/_lib/simple-process.md` | 見出し `## Returning to the full process` の節の中の、`**The return commit.**` の後の、行頭が `7. ` の項目（次の番号の項目か、行頭の空でない段落まで） |
| `docs/dev/guides/fixprguard_guide.md` | 見出し `## 9. ツールを変更する場合` の節の中の、行頭が `- 自動レビュアーを一覧に加えるとき` の項目 |

- 見出しと項目の頭の語は、探す場所の目印として使う。日本語の見出しと項目の頭の語は、`CLAUDE.md`「Go Idioms」のガードのテストのリテラルの例外に当たる。
- 3 つのテストは、どれも Makefile、`ci.yml`、手順書をテストのプロセスで読む（§1.1「キャッシュの正しさ」）。
- 新しいテストのヘルパーのファイルは要らない（`docs/dev/conventions/test_organization.md`）。

### 3.3. 文書と ADR

- **`CLAUDE.md`「Test Commands」:** `make test-parse-norace` の項目の後に、`make doc-guard` と `make doc-guard-ci` の項目を足す。前者は、タスク文書のコマンドが PR の前に走らせ、`make test` とキャッシュを共有することを述べる。後者は、CI の `doc-guard` ジョブが走らせ、`-count=1` で `-race` なしであることを述べる。
- **`CLAUDE.md`「Development Notes」:** `CLAUDE.md:966-967` の CI のジョブの説明を、「`doc-guard` ジョブは `make doc-guard-ci` を走らせ、対象は Makefile の `DOC_GUARD_PKGS`」の形にする。文書ガードが読む文書を並べた文は変えない。
- **ADR:** 実装の PR で、ADR-0016 と ADR-0038 の決定の下の食い違いの文を外す（`docs/dev/conventions/adr.md`「Discrepancy statements」）。

## 4. エラーハンドリング設計 (Error Handling Design)

N/A: 本番のコードとエラーの型を足しも変えもしない。固定するテストは、ファイルを読めないとき、目印が見つからないとき、値が合わないときに `testing.T` で失敗する。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A: `docs/dev/security.md` の適用条件（外部コマンド `yt-dlp`、API キー、キャッシュディレクトリ、ネットワーク送信、信頼できないテキストの埋め込み）のいずれにも当たらない。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A: 実行時の処理の流れを足しも変えもしない。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト・ガードのテスト

- **実行の経路:** `cmd/yt2column` の 2 つの新しいテストは `make test` と `make doc-guard-ci`（CI の `doc-guard` ジョブ）で走る。`TestWorkflowDocGuardDisablesCache` の `internal/ciskip` は `make test` で走る。
- **壊して確かめる義務:** 実装の時に、次の変更でそれぞれのテストが失敗することを、実際に壊して確かめ、コミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。`doc-guard` から `-race` を外す。`doc-guard-ci` から `-count=1` を外す。`doc-guard-ci` に `-race` を足す。片方のターゲットのパッケージを変える。`ci.yml` の `run` を元の `go test` に戻す。手順書の 3 か所のそれぞれで `make doc-guard` を元のコマンドに戻す。

### 7.2. 統合テスト・セキュリティテスト

- N/A: 外部コマンド、ネットワーク、セキュリティの境界を対象にしない。

## 8. 実装優先順位 (Implementation Priorities)

変更は小さく、Makefile のターゲットとその呼び出しとテストが互いに依る（ターゲットがないと呼び出しのテストが通らない）ので、1 つのフェーズで行う。

1. **フェーズ 1:** Makefile のターゲット、`ci.yml`、手順書の 3 か所、`CLAUDE.md`、固定するテスト、ADR の食い違いの文の削除。

## 9. 将来の拡張性 (Future Extensibility)

- 文書ガードの対象を足すときは、Makefile の `DOC_GUARD_PKGS` にパッケージを足す。手順書と CI と `CLAUDE.md` は変えなくてよい。
