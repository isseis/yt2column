# 実装計画書：/runpr のマージ時の mergepr の呼び出しをまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-16 |
| Review date | 2026-12-17 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** 承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、`mergepr` に組み立てのサブコマンド `build-body` とやり直しの `prepare`（`--discard-state`）を足し、`paragraph` と `check-body` を消し、`mergepr.md` と `runpr.md` の呼び出しを切り替える。

**実装方針:**

-   **設計の契約を写す:** フラグ、出力の行、部品の形、処理の順序、誤りの型と行は、設計 3 章と 4 章のとおりにする。本書は、それをどの順に、どのファイルで作り、何で確かめるかを決める。誤りの文やテストの表の行は、コードを書くときに決める。
-   **確かめの実装は 1 つ:** `build-body` と `merge` は、確かめ 4〜7 を切り出した同じ関数を通す（設計 1.1・3.7）。切り出しは振る舞いを変えないので、最初の手順で行い、今のテストが変わらずに通ることで確かめる。
-   **内部を先に入れる:** CLI から呼ばれない `internal/mergepr` の追加を PR-1 に置く。契約（CLI の引数・出力・終了コード）は変わらないので、プロトコル番号は PR-1 では上げない。番号を上げる変更と、それを呼ぶ文書の変更は、設計 8 章のとおり PR-2 にまとめる。
-   **削除は比べられる形で:** `paragraph` と `check-body` のテストの削除は、削除だけのコミットにし、`make coverage-compare` で比べる。`cmd/mergepr` の表の行の削除（ステップ 2-4 の 1 つ目のコミット）と、関数とテストを丸ごと消す削除のコミット（ステップ 2-5）の 2 つである（`CLAUDE.md` の「Deleting a test is a claim that must be checked」、[ADR-0037](../../dev/adr/0037-test-deletion-coverage.md)）。そのため、文書の切り替えと、CLI から呼び出しを外す書き換えを、削除のコミット（1.3 で定義）より前に置く（1.2）。
-   **プロトコル番号:** `CLAUDE.md` の「Protocol numbers」に従い、本書は上げた後の番号を書かず、「`main` の値 + 1」と書く。今の値は `4` である（`internal/mergepr/mergepr.go:64`）。

### 1.1. 既存コード調査結果

コミット `bb5ff3e96` で読んだ。設計が引く行番号（コミット `1f3992121`）から、`internal/mergepr`・`cmd/mergepr`・`.claude/commands/mergepr.md`・`runpr.md`・`mergemain.md`・`docs/dev/guides/mergepr_guide.md`・`CLAUDE.md`・`docs/dev/conventions/package_reference.md` は変わっていない（`git diff --stat 1f3992121 bb5ff3e96 -- <これらのパス>` の出力は空）。以下の行番号はどちらのコミットでも同じである。

**製品のコード:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `internal/mergepr/corrections.go:568-584` | `correctionParagraph`（確かめ 1〜3） | `expectedBlock` に改名し、コメントを直す（ステップ 1-1） |
| `internal/mergepr/corrections.go:586-633` | `checkCorrections`（確かめ 1〜7） | 確かめ 4〜7 を、件名と 1 つの本文を渡されたブロックと照らす関数に切り出し、`checkCorrections` は 2 つを順に呼ぶ合成にする（ステップ 1-1） |
| `internal/mergepr/corrections.go:550-566` | `paragraphBytes` | 削除のコミットで消す（ステップ 2-5） |
| `internal/mergepr/corrections.go:400` | `Drops` のコメントが `Paragraph`・`CheckBody` を挙げる | 直す（ステップ 2-6） |
| `internal/mergepr/mergepr.go:48` | `paragraphFileName` | 削除のコミットで消す（ステップ 2-5） |
| `internal/mergepr/mergepr.go:250-342` | `Prepare`。`:312-320` の `defer` が、新しい作業ディレクトリを消せなかったときにパスを誤りの文に入れる | `Prepare` と `Reprepare` が共有する内部の準備の関数に移し、消せなかったディレクトリを値としても返す。`Prepare` の誤りの文はバイト単位で今と同じに保つ（ステップ 1-4） |
| `internal/mergepr/mergepr.go:381-430` | `Tool.Paragraph`・`Tool.CheckBody` | 削除のコミットで消す（ステップ 2-5） |
| `internal/mergepr/mergepr.go:626-672` | `removeWorkDir`・`checkWorkDir`・`Discard`。どれも誤りだけを返す | 消したディレクトリのパスも返す内部の関数を足し、`Discard` と `Reprepare` が共有する（ステップ 1-4）。`checkWorkDir` のコメントの `Paragraph` を直す（ステップ 2-6） |
| `internal/mergepr/mergepr.go:240`・`:244` | テストが差し替える `writeFile`・`removeAllDir` | 本文のファイルの排他の作成にも、同じく差し替えられる変数を使う（ステップ 1-3） |
| `internal/mergepr/mergepr.go:788-797` | `readSubject` | `build-body` も同じ関数で件名を読む（ステップ 1-3） |
| `internal/mergepr/mergepr.go:1-16` | パッケージの説明が `check-body` を挙げる | 直す（ステップ 2-6） |
| `internal/mergepr/errors.go` | `CorrectionMismatchError`・`errCorrectionMismatch`・`errCorrectionUnreadable`・`errInvalidSubject`・`errWorkDirMismatch` | 設計 4.1 の型と番兵を足す（ステップ 1-2・1-3・1-4） |
| `cmd/mergepr/main.go:46-55` | `errUsage` | `build-body` とやり直しの `prepare` を足す（ステップ 2-1）。`paragraph` と `check-body` を外す（ステップ 2-4） |
| `cmd/mergepr/main.go:184-216` | `parse`。`flags.StringVar` は 2 回目の指定を後の値で上書きする | 新しい 4 つのフラグだけを、2 回目の指定を拒む値の型で受ける（ステップ 2-1） |
| `cmd/mergepr/main.go:248-271` | `shapes`・`shapeFits` | `build-body` の形と、`prepare` の `--discard-state` を足す（ステップ 2-1）。`paragraph`・`check-body` を外す（ステップ 2-4） |
| `cmd/mergepr/main.go:89-124`・`:294-334` | `printError`・`execute` | 設計 4.2 の行と `build-body` の出力を足す（ステップ 2-1）。`paragraph`・`check-body` の分岐を外す（ステップ 2-4） |
| `cmd/mergepr/main.go:1-26` | パッケージの説明が `paragraph`・`check-body` を挙げる | 直す（ステップ 2-6） |

**テスト:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `internal/mergepr/corrections_test.go:521`（`TestCheckCorrections`）ほか、`checkCorrections` を呼ぶテスト | 確かめ 1〜7 | 変えない。ステップ 1-1 の切り出しで、変えずに通ることを確かめる |
| `internal/mergepr/corrections_test.go:409`（`TestCorrectionBlock`）の `:454` | `paragraphBytes` の返すバイト列を確かめる | 削除のコミットでこの確かめを外す（ステップ 2-5）。本文の組み立ての表（ステップ 1-2）が代わりに確かめる |
| `internal/mergepr/mergepr_test.go:1317`（`TestParagraph`）・`:1383`（`TestParagraphKeepsForgedWorkDirectory`）・`:1433`（`TestCheckBody`） | `Paragraph`・`CheckBody` の確かめ | 各テストが確かめる不変条件を、ステップ 1-3 の `BuildBody` のテストに引き継いでから、削除のコミットで消す（ステップ 2-5） |
| `internal/mergepr/mergepr_test.go:827`（`TestPrepareReportsFailedRemovalOfPartialWorkDir`） | 誤りが 2 つの誤りを包み、残ったディレクトリのパスを含むことを確かめる。誤りの文全体は比べない | 誤りの文全体を今の形と比べる確かめを足す（ステップ 1-4。AC-12） |
| `internal/mergepr/mergepr_test.go` の `Prepare` を呼ぶ 19 か所、`:669-781` の `TestDiscard*` | `Prepare`・`Discard` の確かめ | 変えない（AC-12・AC-14） |
| `internal/mergepr/mergepr_test.go:440`（`mergeFiles`）・`:1225`（`correctedBody`）・`:1228`（`sourceOf`）、`internal/mergepr/test_helpers.go`、`internal/mergepr/test_helpers_git.go:136`（`CorrectionSource`） | 作業ディレクトリと state ファイルを作る補助、偽の訂正の行の読み手、実際の git のリポジトリの読み手 | `BuildBody` と `Reprepare` のテストで使い回す。新しい補助のファイルは作らない |
| `cmd/mergepr/main_test.go:26-140`（`TestParseRequiresProtocol`） | 各サブコマンドの引数の表。`paragraph`・`check-body` の行がある | `build-body` とやり直しの `prepare` の行を足し（ステップ 2-1）、`paragraph`・`check-body` を基にした行を、テストだけのコミットで消し（ステップ 2-4 の 1 つ目のコミット。`coverage-compare` で比べる）、2 つの名前が知らないサブコマンドとして止まる行を足す（ステップ 2-4 の 2 つ目のコミット） |
| `cmd/mergepr/main_test.go:255`（`TestPrintErrorListsCorrectionMismatch`） | `printError` の行 | 版の見出しの行、部品の形の行、やり直しの `prepare` の行の場合を足す（ステップ 2-1） |
| `cmd/mergepr/docs_test.go:39-43`（`definitionCalls`）・`:106-123`（`placeholderValues`） | 文書が呼ぶべきサブコマンドと、置き換え先の値 | 設計 3.11 のとおり直す（ステップ 2-2・2-3） |
| `cmd/mergepr/docs_test.go:82`（`TestDocumentedProtocolMatches`）・`:206`（`TestProtocolToolsAgree`） | 文書の `--protocol` の値と `Protocol` の一致 | 変えない。番号を上げたときの文書の食い違いを見つける（AC-15） |
| `cmd/fixprguard/docs_test.go:687-688`、`cmd/mergepr/docs_test.go:440`・`:598-616`、`internal/doctestutil/protocol_test.go:58-59` | `--protocol 4` を含むテストの入力の文字列 | 変えない。どれも形を確かめる入力で、`mergepr.Protocol` と比べない |

**文書:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `.claude/commands/mergepr.md:48`・`:91-95`・`:128`・`:182-249`・`:253`・`:258-299` | `prepare`、落とす指定、`paragraph`・`cat`・`check-body`、承認の質問、`merge`・`discard`・`cleanup` | 設計 3.8.1 のとおり切り替える（ステップ 2-2） |
| `.claude/commands/runpr.md:1265`・`:1298-1313`・`:1575-1611`・`:1850-1870`、ほか `--protocol 4` を書く行 | ステップ 4 の項目 2・4 とマージの質問の修正 | `--protocol` の値はステップ 2-2 で、ほかは設計 3.8.2 のとおりステップ 2-3 で切り替える |
| `.claude/commands/mergemain.md:139`・`:162`・`:309`・`:331` | `mergemain-*` の `--protocol 4` | 値だけを直す（ステップ 2-2） |
| `docs/dev/guides/mergepr_guide.md:58-104`・`:121-249`・`:324`・`:395`・`:406-470` | 4 章の図と表、5.2 節、6.1 節、6.5 節、7 章 | 設計 3.9 のとおり直す（ステップ 2-2） |
| `CLAUDE.md:825-854` | 「Declare, don't infer」の `mergepr` の訂正の行の例外の段落。`:834`・`:837` が `paragraph`・`check-body` を挙げる | 設計 3.9 の 3 つの変更だけをする（ステップ 2-6） |
| `docs/dev/conventions/package_reference.md:128`・`:139` | `cmd/mergepr` と `internal/mergepr` の行 | 設計 3.9 のとおり直す（ステップ 2-6） |
| `.claude/settings.json:8-16` | 許可と確認の規則は `mergemain-*` だけを挙げる | 変えない。`build-body` とやり直しの `prepare` は、今の `prepare`・`paragraph`・`check-body` と同じく規則に挙げない |

`.claude/commands/` と `docs/dev/guides/` の下で、`paragraph`・`check-body`・`paragraph.txt` を、サブコマンドや本文の部品として書くのは、`mergepr.md`・`runpr.md`・`mergepr_guide.md` の 3 つだけである。`grep -rln 'check-body\|paragraph\.txt\|mergepr paragraph' .claude docs/dev CLAUDE.md AGENTS.md` をコミット `bb5ff3e96` で実行すると、出力はこの 3 つと `docs/dev/conventions/package_reference.md`・`CLAUDE.md` の 5 つのファイルだけだった。`docs/dev/adr/` の下のファイルは出なかった。

-   **具体の型による振り分け:** 設計は、具体の型によって振る舞いを分ける仕組み（型による除外や振り分け）を持たない。`BodyPart`・`BodyPartReason`・`BodyVersion` は、出力の語を `String` で返す列挙の型で、文字列を中身から読まない（設計 4.1）。
-   **競合する実装の方法:** ない。設計が、関数の分け方、`Prepare` を変えずに `Reprepare` を別の関数にすること、本文のファイルの書き方（排他の作成）、パスの比べ方（設計 3.2）を決めている。

### 1.2. 計画の際に決めたこと（2026-12-16）

-   **PR を 2 つに分ける:** PR-1 に `internal/mergepr` の追加（確かめの切り出し、部品の形の確かめと本文の組み立て、`BuildBody`、削除の関数の共有と `Reprepare`、誤りの型）とそのテストを置く。PR-2 に、`cmd/mergepr` の配線、プロトコル番号、手順の文書とガイド、`paragraph`・`check-body` の削除、`CLAUDE.md` と `package_reference.md` を置く。
    -   理由: PR-1 の追加は CLI から呼ばれず、契約を変えないので、番号を上げずに先に入れられる。PR-1 のレビューは、消去と書き込みの順序、パスの比べ、`Prepare` の誤りの文を保つことなど、細かく読む必要がある Go のコードに絞れる。PR-2 は `runpr.md` の書き換えが中心になる。1 つの PR では両方が混ざる。`Reprepare` をさらに別の PR に分けると、小さな変更のために PR の往復が 1 回増える。番号の入れ直しは、どちらの分け方でも PR-2 の 1 回だけである。PR-2 を、CLI の配線、番号の引き上げと文書の切り替え、削除の 3 つにさらに分けることも考えたが、採らなかった。CLI のサブコマンドを足すことも消すことも、引数の契約を変えるので、分けた PR ごとに番号を上げ、利用者が入れ直す必要が生じるためである。
    -   ADR: なし。PR の分け方はこのタスクの中で閉じるためである。
-   **設計 8 章の順序の訂正（編集上の訂正）:** 文書の切り替えが削除より先になるように直す。設計 8 章は「消すもの」を「`Protocol` を上げる」と「文書」より前に挙げていた。本書と同じ PR で、番号の引き上げと手順の文書の切り替えを 3 番目に、消すものを 4 番目に、`CLAUDE.md` と `package_reference.md` を 5 番目に並べ直した。何を作るか、なぜ作るかは変えていないので、設計は `approved` のままにし、訂正行と PR の説明に記録した。この扱いは、人が選んだものである。
    -   理由: テストの削除を確かめる `make coverage-compare` は、削除の前と後のどちらかでテストが落ちると、判定せずに止まる。`paragraph` をサブコマンドの一覧から消すと、それを呼ぶ文書のコマンドの解析（`cmd/mergepr/docs_test.go:151` の `TestDocumentedInvocationsParse`）が落ちる。そのため、文書は削除の前に切り替える必要がある。また、関数の中の一部の行だけを消す変更も比較を止める（`internal/coveragecompare/classify.go:23-47` の `rangePartlyDeleted`）。そのため、`execute` などから呼び出しを外す書き換え（ステップ 2-4）を、削除のコミット（ステップ 2-5）の前の別のコミットにする。
    -   ADR: なし。コミットの並びはこのタスクの中で閉じるためである。

-   **`CLAUDE.md` と `package_reference.md` は、設計 8 章のとおり PR-2 でまとめて直す:** PR-1 は、部品の中身を見て振る舞いを選ぶ確かめと、外から使う名前を `internal/mergepr` に足すが、`CLAUDE.md` の例外の段落と `package_reference.md` の行は PR-1 では変えない。PR-1 の説明には、この 2 つの文書が PR-2 まで、足したコードを挙げないことを書く。
    -   理由: 設計 3.9 の 3 つの変更は、どれも `build-body` というサブコマンドの言葉で書かれており、PR-1 の時点ではそのサブコマンドがない。3 つ目の変更だけを PR-1 で書くと、まだないサブコマンドを例外が挙げるか、PR-2 で同じ文を書き直すことになり、AC-30 の差分の記録も 2 つの PR に分かれる。PR-1 で足すコードは CLI から呼ばれないので、2 つの文書が挙げない期間に、そのコードが受け取る外の値はない。期間は、同じタスクの続く 2 つの PR の間である。
    -   ADR: なし。文書を直す順序はこのタスクの中で閉じるためである。

-   **新しい 4 つのフラグの空の値を拒む:** `--summary-file`・`--alt-summary-file`・`--tail-file`・`--discard-state` に空の値を渡したときは、使い方の誤りにする。設計 3.1・3.5 は空の値の扱いを書いていないので、ここで決める。
    -   理由: 今の `shapeFits` は空の値を「渡していない」と読む。そのままでは、`--discard-state ""` は黙って指定のない `prepare` になり、`--alt-summary-file ""` は要約部を 2 つ渡したつもりの呼び出しで版を 1 つだけ作る（`CLAUDE.md` の「Reject, don't normalize」）。
    -   ADR: なし。サブコマンドの引数の細部で、このタスクの中で閉じるためである。

設計 1.2 の決定と、要件が決めた 3 つの決定は、ADR を作らない判断とその理由も含めて、そのまま引き継ぐ。`implementation_handoff.md` はこのタスクにない。[design_handoff.md](design_handoff.md) の H-01〜H-06 は、設計の付録 A が対応を記録している。

### 1.3. 用語

要件 6 章と設計 1.3 の用語（準備、訂正の行、訂正のブロック、落とす指定、予約の接頭辞、組み立ての呼び出し、本文の要約部、末尾、往復、部品、別の要約部、本文の版、主の版、別の版、本文のファイル、やり直しの `prepare`）をそのまま使う。本書で足す用語は次の 2 つである。

-   **削除のコミット:** `paragraph`・`check-body` の関数とテストを丸ごと消すだけのコミット（ステップ 2-5）。`make coverage-compare` で比べる。
-   **外すコミット:** 削除のコミットの前に置く、CLI から `paragraph`・`check-body` を外す書き換えのコミット（ステップ 2-4 の 2 つ目のコミット）。その前に、消す形のテストの表の行だけを消すコミットを置き、`make coverage-compare` で比べる（ステップ 2-4 の 1 つ目のコミット）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: `internal/mergepr` の追加

CLI とプロトコル番号は変えない（1.2 の 1 つ目の決定）。文書も変えない（1.2 の 3 つ目の決定）。

#### ステップ 1-1: 確かめ 4〜7 の切り出しと `expectedBlock` への改名

**変更するファイル:** `internal/mergepr/corrections.go`、`internal/mergepr/mergepr.go`（`Paragraph` からの呼び出しの名前だけ）

-   [x] `correctionParagraph` を `expectedBlock` に改名する。その説明のコメント（`internal/mergepr/corrections.go:568-573`）と、名前を挙げる `correctionBlock` の説明のコメント（`:490`）も直す。PR-1 の間は `Tool.Paragraph` がまだ呼ぶので、コメントは PR-1 の時点で正しい書き方（たとえば `checkCorrections` が最初に呼ぶこと）にし、`Paragraph` への言及を消すのはステップ 2-6 に回す。
-   [x] `checkCorrections` から、確かめ 4〜7（件名と 1 つの本文を、渡されたブロックと照らす部分）を独立した関数に切り出し、`checkCorrections` を `expectedBlock` とその関数を順に呼ぶ合成にする（設計 3.7）。
-   [x] この切り出しを、ほかの変更と別のコミットにする。

**完了の条件:** `internal/mergepr` の今のテストが、テストのファイルを変えずに通る。

#### ステップ 1-2: 部品の形の確かめと本文の組み立て

**変更するファイル:** `internal/mergepr/corrections.go`、`internal/mergepr/errors.go`、`internal/mergepr/corrections_test.go`

-   [x] `errInvalidBodyPart`、`BodyPart`・`BodyPartReason`（`String` を持つ列挙）、`BodyPartError`・`BodyPartProblem` を足す（設計 4.1）。
-   [x] 部品の形（設計 3.2 の表と条件のうち、パスの比べを除くもの）を確かめる関数を `corrections.go` に足す。誤りは、誤りのあるすべての部品を設計 4.1 の部品の順に、各部品の理由を `BodyPartReason` の順に並べて返し、部品の中身を持たない。
-   [x] 本文の版を組み立てる関数を `corrections.go` に足す（設計 3.3 の表の 4 つの場合）。この関数は `paragraphBytes` を呼ばない。`paragraphBytes` はステップ 2-5 で丸ごと消すので、残る関数が呼んでいると、削除のコミットが残る関数の中の書き換えになり、`make coverage-compare` が止まるためである。
-   [x] テスト `TestBodyPartForm` を足す。パスの 2 つの理由（`output-path`・`same-as-summary`。ステップ 1-3 で確かめる）を除く各理由について、通る形と、その規則だけに反する形の組を確かめる。設計 3.2 が定める境目（空白だけの行は空行でない、途中の空行は受け付ける、0 バイトの末尾は通り 0 バイトの要約部は `empty`、1 行だけの要約部、BOM は先頭だけを拒む）を、表の場合として持たせる。誤りのある部品が 2 つあり、片方に理由が 2 つある行で、`Parts` と `Reasons` の並びの全体を確かめる。
-   [x] テスト `TestAssembleBody` を足す。設計 3.3 の 4 つの場合を確かめる。ブロックが空でない場合は、2 行以上のブロックにする。末尾が空でない 2 つの場合は、このステップのコミットの `paragraphBytes` で作った期待するバイト列を、値として表に置く。その値が、今の手順の本文（空行で終わる要約部、`paragraphBytes` の返すバイト列、末尾をつなげたもの）とバイト単位で一致することを確かめる。`paragraphBytes` はステップ 2-5 で消えるので、表には関数の呼び出しではなく値を置く。

**完了の条件:** 足したテストが通り、各規則の行が、その規則の確かめを外すと落ちることを確かめた（コミットメッセージに書く）。

#### ステップ 1-3: `Tool.BuildBody`

**変更するファイル:** `internal/mergepr/mergepr.go`、`internal/mergepr/errors.go`、`internal/mergepr/mergepr_build_test.go`（新しいテストのファイル）

-   [x] `BuildInputs`・`BuiltBody`・`BodyVersion`・`BodyMismatchError`・`VersionMismatch` を足す（設計 3.7・4.1）。`BodyMismatchError` の文は設計 4.1 の形にする。
-   [x] `Tool.BuildBody` を足す。処理は設計 3.4 の表の 1〜7 の順にする。
    -   **パスの比べ:** 設計 3.2 の後半のとおり、件名と部品のパスを 2 つの本文のファイルのパスと比べ（`output-path`）、別の要約部のパスを要約部のパスと比べる（`same-as-summary`）。どちらも、文字列の比べと `os.SameFile` の比べの 2 つで行う。本文のファイルとの `os.SameFile` の比べは、表の 3 で前の回の本文を消す直前に行う。`os.Stat` に失敗したパスは「同じでない」とし、そのファイルが読めないことは 4 で入力のファイルを読めない誤り（設計 4.3 の「そのほか」）として止まる。パスの誤りは、件名と部品の形を確かめる前に、`BodyPartError` の部品と理由として返して止まる（設計 3.2 の「誤りの順」）。
    -   **消すものと書くもの:** 前の回の本文のファイルの消去（3）と、7 で失敗したときの後始末は、どちらも、テストが失敗を起こせる 1 つのファイルの消去の変数（本番は `os.Remove`）を通す。本文のファイルは、`O_CREATE`・`O_EXCL` と権限を決めた開き方だけを包む変数を通して書く。テストは、この変数を、元の関数を呼ぶ前にリンクを置く包みに差し替えられ、そのときも `O_EXCL` は元の関数の中に残る。
    -   **版の照らし方:** 食い違いでは、残りの版も照らし、通らなかった版をすべて、主の版・別の版の順に誤りに持たせる。git を読めないときは、残りの版を照らさずに止まる。範囲の読み取りは、版の数によらず 1 回にする（設計 3.4）。
-   [x] テスト `TestBuildBody` を足す。どの場合も、手順のない `newTool(t)` で作り、最後に `runner.done()` を呼んで、コマンドを 1 つも走らせないことを確かめる（消すテストの不変条件。AC-07 のネットワークに触れないこと）。次の 2 つのテストの不変条件を、`BuildBody` の場合として持たせる。
    -   `TestParagraph`: 落とす指定（受け付けた行と拒否した行）を当てはめたブロックが本文に入ること。範囲を state ファイルの base と head で読むこと。宣言のない拒否した行で `errCorrectionMismatch` になり、本文のファイルを書かないこと。この誤りと、名前の指す行がない落とす指定の誤りは、`*CorrectionMismatchError` として見つかり、`*BodyMismatchError` としては見つからないこと（`BodyMismatchError` も `errCorrectionMismatch` に復するため、型で見分ける。AC-05）。
    -   `TestCheckBody`: ブロックを持つ本文が通り、訂正の行の数を返すこと。落とした行の本文が通ること。件名の訂正の行で `errCorrectionMismatch` になること。
    -   このほか、次の場合を持たせる。部品の要約部か末尾に予約の接頭辞の行があると通らないこと（AC-03）。誤りの文に、予約の接頭辞で始まらない件名と部品の行が含まれないこと（AC-08）。
-   [x] テスト `TestBuildBodyVersions` を足す（AC-02・AC-04）。版が 2 つのとき、片方だけが通らない場合も、両方が違う理由で通らない場合（`Versions` に両方が主の版・別の版の順に入る）も、本文のファイルを書かないことを確かめる。両方の版が通る場合に、`BuiltBody.Path` が `message-body.txt`、`AltPath` が `message-body-alt.txt` を指し、それぞれが自分の要約部から組み立てた本文を持つこと、要約部が 1 つの場合に `AltPath` が空で `message-body-alt.txt` を作らないことも確かめる。あわせて、範囲の読み取りが 1 回であること、主の版のトレーラーの読み取りが失敗したときに別の版を照らさず `VersionMismatch` を返さないこと（偽の訂正の行の読み手が数える呼び出しで確かめる）を確かめる。
-   [x] テスト `TestBuildBodyStopOrder` を足す。件名の形の誤りと要約部の形の誤りが同時にあると `errInvalidSubject` だけで止まり `BodyPartError` を返さないこと、パスの誤りと件名の形の誤りが同時にあるとパスの誤りが先に出ることを確かめる（AC-06）。
-   [x] テスト `TestBuildBodyKeepsForgedWorkDirectory` を足す。`TestParagraphKeepsForgedWorkDirectory` の 3 つの場合（偽の親、目印がない、ほかのディレクトリを記録している）で `errWorkDirMismatch` になり、何も書かず、置いておいた前の回の本文のファイルも消さず、偽の訂正の行の読み手を呼ばないことを確かめる。
-   [x] テスト `TestBuildBodyRemovesPreviousBodies` を足す。前の回の本文のファイルを置いてから、設計 3.4 の 1・3〜7 の各段で止まる場合を作り、止まった段に応じて前の本文が残るか消えるかを確かめる（2 の段は `TestBuildBodyKeepsForgedWorkDirectory` が確かめる）。1 で止まるときは、偽の訂正の行の読み手を呼ばず、部品のファイルを読まないこと（読めば別の誤りになるパスを渡す）も確かめる（AC-02）。3 の消去の失敗は、消去の変数を差し替えて起こす。
-   [x] テスト `TestBuildBodyRefusesOutputPathParts` を足す。部品か件名が、どちらかの本文のファイル（別の版を作らないときの `message-body-alt.txt` を含む）と同じパス・シンボリックリンク・ハードリンクのとき、別の要約部が要約部と同じパス・リンクのときに止まり、前の回の本文のファイルを使って本文を作らず、本文のファイルも残さないことを確かめる。開き方の変数をリンクを置く包みに差し替え、3 の後で本文のファイルの名前にシンボリックリンクが置かれたときに、上書きせずに止まることを確かめる（設計 7.3）。この確かめが、`O_EXCL` を外すと落ちることを確かめ、コミットメッセージに書く。
-   [x] テスト `TestBuildBodyWriteFailure` を足す。主の版を書いた後に別の版の書き込みを失敗させ、この呼び出しが書いた本文のファイルを消すこと、消去の変数も失敗させたときに残ったパスをすべて誤りが示すことを確かめる。開いた後の書き込みが失敗する場合（開き方の変数が書き込めないファイルを返す）に、作りかけのファイルも消すことを確かめる。排他の作成がすでにある名前で失敗した場合に、後始末がその名前を消さないこと（この呼び出しが作ったファイルだけを、名前ではなく作った記録で消すこと）を確かめる（設計 3.4 の表の 7）。
-   [x] テスト `TestBuildBodyPassesMerge` を足す（設計 7.2）。`newGitRepo` のリポジトリの `CorrectionSource` を `tool.corrections` に入れ、git は `Runner` と `CorrectionSource` を通してだけ走らせる（`internal/mergepr/test_helpers_git.go:42-50` の約束）。`BuildBody` が書いた本文を `Merge` の確かめ直しが通すことを確かめる。`gh pr merge` などは今の偽の `Runner` で受ける。
-   [x] パッケージの変数（`writeFile`・`removeAllDir`・本文のファイルの開き方と消去の変数）を差し替えるテストは、すべて `requireSerial` で直列にする。

**完了の条件:** 足したテストが通り、各テストの主な確かめが、確かめる処理を外すと落ちることを確かめた（コミットメッセージに書く）。

#### ステップ 1-4: 削除の関数の共有と `Tool.Reprepare`

**変更するファイル:** `internal/mergepr/mergepr.go`、`internal/mergepr/errors.go`、`internal/mergepr/mergepr_test.go`（`TestPrepareReportsFailedRemovalOfPartialWorkDir` の確かめだけ）、`internal/mergepr/mergepr_reprepare_test.go`（新しいテストのファイル）

-   [x] 先に、`TestPrepareReportsFailedRemovalOfPartialWorkDir` に、誤りの文全体が今の形（`<書き込みの誤り>; remove work directory <dir>: <消去の誤り>`）と等しいことの確かめを、今のコードのまま足すコミットを作る（AC-12）。書き込みに失敗するファイルの名前は `files` の map の順で変わる（`internal/mergepr/mergepr.go:328-340`）ので、期待する文は、差し替えた `writeFile` が受け取ったパスから組み立てる。
-   [x] `state.json` のパスを受けて、出どころを確かめてから作業ディレクトリを消し、消したディレクトリのパスを返す内部の関数を足す。消去は `removeAllDir` を通す（今の `removeWorkDir` は `os.RemoveAll` を直接呼ぶ。`:631`）。`removeWorkDir` と `Discard` をこの関数の上に置き直す。`Discard` の引数・返り値・誤りは変えない（AC-14、設計 3.7）。
-   [x] `Prepare` の本体を、`Prepare` と `Reprepare` が共有する内部の準備の関数に移す。その関数は、新しい作業ディレクトリを消せなかったときに、そのパスを値としても返す。`Prepare` の誤りの文は今と同じにし、先に足した確かめが変えずに通ることで確かめる（AC-12、設計 4.1）。
-   [x] `errPreviousNotDiscarded` と `PreviousDiscardedError` を足し、`Tool.Reprepare` を足す（設計 3.5・4.1）。`PreviousDiscardedError` の `Error` は包んだ誤りの文をそのまま返し、`printError` の最後の行が今の `prepare` と同じになるようにする（AC-11）。前の `state.json` がないときの理由の語は設計 4.2 の形にする。
-   [x] テスト `TestReprepare` を足す。成功のとき、新しい作業ディレクトリに `Prepare` と同じファイルの集まりができ、返り値が `Prepare` と同じ形であることを確かめる。`gh pr view` の手順の `hook` で、その時点で前の作業ディレクトリがもうないことを確かめる（AC-09）。
-   [x] テスト `TestReprepareKeepsPreviousOnStop` を足す。前の `state.json` がない、出どころの確かめに通らない（移した、接頭辞がない、目印がない）、消すのに失敗した（`removeAllDir` を差し替える）、のそれぞれで、`errPreviousNotDiscarded` になり、`gh` を呼ばず、新しい作業ディレクトリを作らないことを確かめる。前の `state.json` がないときの理由の語も確かめる（AC-10）。
-   [x] テスト `TestReprepareReportsDiscardedPrevious` を足す。前の準備を消した後に止まる場合（PR が開いていない、CI が通らない、書き込みに失敗した）で `PreviousDiscardedError` が返り、`Dir` が消した作業ディレクトリであること、`Error` が包んだ誤りの文と等しいこと、包んだ誤りが今の `Prepare` の誤りと同じ型で見つかることを確かめる。新しい作業ディレクトリを消せない場合は、`removeAllDir` を新しい作業ディレクトリのときだけ失敗する包みに差し替え（前の準備の消去は通す）、`LeftDir` が入ることを確かめる（AC-11）。
-   [x] パッケージの変数を差し替えるテストは、すべて `requireSerial` で直列にする。
-   [x] PR-1 の説明に、`CLAUDE.md` と `package_reference.md` が PR-2 まで、足したコードを挙げないこと（1.2 の 3 つ目の決定）を書く。

**完了の条件:** 今の `TestPrepare*` と `TestDiscard*` が、先に足した確かめのほかはテストのファイルを変えずに通り、足したテストが通る。主な確かめが、確かめる処理を外すと落ちることを確かめた（コミットメッセージに書く）。グリーンゲート（`make test && make lint`）と `make doc-guard` が通る。

### PR-1 作成ポイント: internal build-body and reprepare

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `feat(0162): mergepr の内部に本文の組み立てとやり直しの準備を足す`

**レビュー観点**: ステップ 1-1 の切り出しが確かめ 1〜7 の振る舞いを変えていないこと / `BuildBody` の消去・比べ・書き込みの順序が設計 3.4 の表と、前の回の本文を残さない規則に合うこと / `Prepare` の誤りの文がバイト単位で今と同じに保たれていること / 消すテストの不変条件が `BuildBody` のテストに引き継がれていること

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-3・1-4 は、作業ディレクトリのファイルの消去と排他の書き込みの順序、ハードリンクとシンボリックリンクの検出、`Prepare` の誤りの文の保持という、孤立した高リスクの手順を含む。軽いモデルでは、消す時点の誤りで前の回の本文が残ったり、誤りの文が変わったりするおそれがある。リンクの拒否と排他の作成は、設計 3.2・7.3 が形を決めたファイルの扱いで、未決の判断は残っていないので、`high` にはせず、高モデルのレビューで補う

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1438
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: CLI・プロトコル番号・文書の切り替えと、旧サブコマンドの削除

ステップの順は、コミットの順である（1.2 の 2 つ目の決定）。

#### ステップ 2-1: `build-body` とやり直しの `prepare` の配線

**変更するファイル:** `cmd/mergepr/main.go`、`cmd/mergepr/main_test.go`、`internal/mergepr/test_helpers.go`

-   [x] 2 回目の指定を拒む文字列のフラグの値の型を足し、`--summary-file`・`--alt-summary-file`・`--tail-file`・`--discard-state` をその型で受ける。型は `cmd/yt2column-extjob/run.go:76-98` の `onceString` にならう。共有のパッケージに移すことはしない。15 行ほどの型のために新しいパッケージを作り、このタスクの範囲の外の `cmd/yt2column-extjob` を変えることになるためである。この 4 つのフラグに空の値を渡したときも、2 回目の指定と同じく値の型の `Set` で拒み、使い方の誤りにする（1.2 の 4 つ目の決定）。既存のフラグは `flags.StringVar` のままにする（設計 3.1）。
-   [x] `shapes` に `build-body` を足し、`prepare` に `--discard-state` を任意として足す。`--discard-state` を `prepare` 以外に渡したときと、`--alt-summary-file` だけを渡したときは、使い方の誤りにする（設計 3.1・3.5）。
-   [x] `execute` に `build-body` を足し、設計 3.1 の 3 種類の行を出す。`prepare` の分岐は、`--discard-state` があるときに `Reprepare` を呼ぶ。
-   [x] `printError` に、設計 4.2 の表の 5 つの場面の行を足す。版の見出しの行の下の理由の行は、今の `CorrectionMismatchError` の行を出す部分（`cmd/mergepr/main.go:95-114`）を関数に切り出して、版ごとに呼ぶ。
-   [x] `errUsage` の `prepare` の使い方を設計 3.6 の形に置き換え、`build-body` の使い方を足す。`paragraph` と `check-body` は、ステップ 2-4 まで残す。
-   [x] テスト `TestUsageListsEveryShape` を足す。`errUsage` が挙げるサブコマンドの名前の集まりと、`shapes` のキーの集まりが等しいことを確かめる（AC-13 の「使い方の誤りの文が 2 つのサブコマンドを挙げない」ことを、ステップ 2-4 で `shapes` から外す変更と結び付けて確かめる）。
-   [x] `TestParseRequiresProtocol` の表に、次の行を足す（AC-02・AC-05）。通る場合: `build-body`（要約部 1 つ・2 つ、受け付けた行と 2 つの拒否した行を落とす指定）、やり直しの `prepare`。誤りの場合: 4 つの新しいフラグごとの 2 回目の指定と空の値、`build-body` の必須のフラグ（`--state`・`--subject-file`・`--summary-file`・`--tail-file`）のそれぞれがない、`--alt-summary-file` だけ、`--discard-state` を `prepare` 以外に渡す、`build-body` の落とす指定の誤り（形の違う `--drop`、行番号のない `--drop-rejected`、同じ行を 2 回指す `--drop`）。この 3 つは、今 `paragraph` を基にして確かめている落とす指定の誤り（`cmd/mergepr/main_test.go:84-86`）を `build-body` で確かめるもので、ステップ 2-4 の 1 つ目のコミットが `paragraph` の行を消した後も、落とす指定の誤りの配線を確かめ続ける。
-   [x] テスト `TestExecuteDispatch` を足す。`execute` が、`build-body` では `BuildBody` を、`--discard-state` のある `prepare` では `Reprepare` を呼ぶことを確かめる（AC-01・AC-09）。`mergepr.New` には、手順のない `cmdrunnertestutil.New(t)`（`internal/cmdrunner/testutil/mocks.go:53`。呼ばれるとテストを失敗させる）を渡し、作業ディレクトリの確かめで止まる state ファイルを渡す。止まった理由は、`internal/mergepr/test_helpers.go`（`//go:build test`）に足す、番兵の誤りかどうかを返す外から使える関数で見分ける（`errWorkDirMismatch` と `errPreviousNotDiscarded` は外から見えないため）。やり直しの `prepare` は前の準備を消せない誤りで止まることを確かめる。`build-body` は、作業ディレクトリの確かめで止まるだけでは `Paragraph`・`CheckBody`・`Discard` への誤った振り分けと見分けられない（どれも同じ state ファイルで同じ誤りになる）ので、作業ディレクトリの確かめに通る作業ディレクトリと state ファイルを使う。これを作る外から使える関数も `internal/mergepr/test_helpers.go` に足す。作業ディレクトリに前の回の `message-body.txt` を置き、件名と部品のファイルにはないパスを渡す。`build-body` が、前の回の本文のファイルを消し（設計 3.4 の 3）、部品のファイルを読めずに止まり（同 4。`fs.ErrNotExist` を包む）、作業ディレクトリを残すことを確かめる。`Paragraph`・`CheckBody` は前の回の本文のファイルを消さず、`Discard` は作業ディレクトリを消すので、どの誤った振り分けでもこの場合は落ちる。見分けはこのファイルの確かめだけで行い、偽の `Runner` には頼らない。`mergepr.New` の訂正の行の読み手は `cmdrunner.NewOS` で実際の git を走らせ（`internal/mergepr/mergepr.go:115`・`internal/mergepr/runner.go:27-28`）、偽の `Runner` を通らないためである。誤った振り分けが開発者のリポジトリを git で読まないように、このテストは `t.Chdir(t.TempDir())` で、リポジトリの外の空のディレクトリに移ってから走らせる。やり直しの `prepare` の誤りは元の理由（作業ディレクトリの食い違い）も包むので（設計 3.5）、作業ディレクトリの食い違いを見分ける関数の答えは確かめない。
-   [x] `execute` の `build-body` の分岐が `BuildBody` に渡す値（`statePath`、`BuildInputs` の件名・要約部・別の要約部・残りの部品のパス、`Drops`）を、解析した引数から作る関数に切り出し、テスト `TestBuildBodyInputs` を足す（AC-01）。`TestExecuteDispatch` は振り分けだけを確かめ、部品のパスがすべてないファイルを指すので、渡す値の取り違えでは落ちないためである。各フラグにほかと違う値を渡し、各値が `BuildInputs` と `Drops` の対応する欄に入ることを、`--alt-summary-file` のある場合とない場合、`--drop` と `--drop-rejected` のある場合で確かめる。`--summary-file` と `--tail-file` の値を入れ替える変更で落ちることを確かめ、コミットメッセージに書く。
-   [x] `TestPrintErrorListsCorrectionMismatch` に版の見出しの行の場合を足す。テスト `TestPrintErrorBodyPart` を足して設計 4.2 の部品の形の行を確かめる。テスト `TestPrintErrorReprepare` を足し、やり直しの `prepare` の行（消した後に止まる、新しい作業ディレクトリも残る、消せない）、`PreviousDiscardedError` が `*NumberIssuesError`・`*CorrectionMismatchError` を包むときも今の行が出ること、最後の行が `mergepr: ` と包んだ誤りの文であること、指定のない `prepare` の誤りには足した行が出ないこと（AC-12）を確かめる。テスト `TestPrintBuiltBody` を足し、`build-body` の成功の出力が設計 3.1 の行の形で、`alt-body:` は別の版があるときだけ出ることを確かめる。

**完了の条件:** `cmd/mergepr` のテストが通る。足した各行が、対応する処理を外すと落ちることを確かめた（コミットメッセージに書く）。

#### ステップ 2-2: プロトコル番号を上げ、`mergepr.md`・`mergemain.md`・ガイドを切り替える

**変更するファイル:** `internal/mergepr/mergepr.go`、`.claude/commands/mergepr.md`、`.claude/commands/runpr.md`（`--protocol` の値だけ）、`.claude/commands/mergemain.md`、`docs/dev/guides/mergepr_guide.md`、`cmd/mergepr/docs_test.go`

-   [x] `git fetch origin main` の後、`Protocol` を `origin/main` の値 + 1 にし、`mergepr` の `--protocol` を書くすべての文書の値を同じ値にする（AC-15）。
-   [x] `mergepr_guide.md:50` の文の中の「現在の番号は `4`」も、同じ値に直す。この行は `--protocol` の形でないので、`cmd/mergepr/docs_test.go` の `TestDocumentedProtocolMatches` は見ない。
-   [x] `mergepr.md` のステップ 1〜4 を、設計 3.8.1 のとおり切り替える。部品のファイルの名前、書き込みを先の応答で終えること、件名の確かめと `build-body` を並べて呼ぶこと、止まり方の区別（設計 4.3）、`merge` には最後に通った `build-body` の `body:` のパスを渡すこと、を書く。
-   [x] `mergemain.md` は `--protocol` の値だけを直す（設計 3.8.3）。
-   [x] `mergepr_guide.md` を設計 3.9 の箇所のとおり直す。`build-body` の節の例の出力と止まる理由の行は、ステップ 2-1 で足した出力の関数と `printError`、およびそのテスト（`TestPrintBuiltBody`・`TestPrintErrorBodyPart`・`TestPrintErrorReprepare`）の期待値と照らして書く（エージェントは `mergepr` をビルドも実行もしない）。新しい 4 つのフラグが 2 回目の指定と空の値を拒むことも書く。
-   [x] `docs_test.go` の `definitionCalls` の `mergepr.md` の行を `prepare`・`build-body`・`merge`・`cleanup`・`discard` にし、`placeholderValues` に `<summary-file>`・`<alt-summary-file>`・`<tail-file>` を足す（設計 3.11）。

**完了の条件:** `make test` と `make doc-guard` が通る。`mergepr.md` と `mergepr_guide.md` は `paragraph` も `check-body` も呼ばない。

#### ステップ 2-3: `runpr.md` を切り替える

**変更するファイル:** `.claude/commands/runpr.md`、`cmd/mergepr/docs_test.go`

-   [x] ステップ 4 の項目 2、拒否した行の質問、止まったときの扱い、マージの質問の修正を、設計 3.8.2 のとおり切り替える（AC-20〜AC-22）。
-   [x] ステップ 4 の項目 4 を、設計 3.8.2 の手順 1〜7 の順にする（AC-23・AC-25）。やり直しの `prepare` に進まずに出る経路の規則を 1 つの文で書き、今ある経路を例に挙げる（AC-24）。やり直しの `prepare` が止まったときと結果が分からないときの報告を、設計 3.8.2 と 4.3 の行の始まりで分けて書く（AC-26）。
-   [x] `docs_test.go` の `definitionCalls` の `runpr.md` の行を `prepare`・`build-body`・`cleanup`・`discard` にする（設計 3.11）。

**完了の条件:** `make test` と `make doc-guard` が通る。`runpr.md` は `paragraph` も `check-body` も呼ばない。

#### ステップ 2-4: CLI から `paragraph` と `check-body` を外す（外すコミット）

**変更するファイル:** `cmd/mergepr/main_test.go`（1 つ目のコミット）、`cmd/mergepr/main.go`・`cmd/mergepr/main_test.go`（2 つ目のコミット）

このステップは 2 つのコミットにする。テストの表の行を消す変更を、製品のコードを変えないコミットに分け、`make coverage-compare` で比べるためである（`CLAUDE.md` の「Deleting a test is a claim that must be checked」）。

-   [x] 1 つ目のコミット（テストの削除だけ）: `TestParseRequiresProtocol` から、`paragraph`・`check-body` を基にしたものをすべて消す。`bases` の 4 つの行（`paragraph`・`paragraph dropped`・`check-body`・`check-body dropped`。`cmd/mergepr/main_test.go:33-39`。各行が、誤った `--protocol` の 8 つの場合と `--protocol` のない場合をループで動かす）と、`shapes` のうちそれらを基にした行（`:84-86`・`:92-96`・`:130`）である。行を足すことも、ほかの行に移すことも、このコミットではしない。落とす指定の誤りの配線は、ステップ 2-1 で足した `build-body` の行が確かめている。このコミットは製品のコードを変えない。コミットの後、`make coverage-compare BASE=<このコミットの親>` を、ステップ 2-5 と同じくコマンドの時間制限を 10 分以上にするか、バックグラウンドで実行し、通った出力を最後の行まで、このコミットのメッセージと PR の説明に書く。書くときはメッセージだけを直し、木の ID を変えない。
    -   `coverage-compare: FAIL` のときは、下がった関数を見る。このコミットが触れない、時間に左右される関数（`internal/cmdrunner` の `signalGroup` など）だけなら、変更のない作業ツリーで実行し直し、すべての実行の結果をコミットメッセージと PR の説明に書く。消した行だけが通していた行なら、その行を通す `build-body` か `merge` を基にした行を、このコミットより前の別のコミットで足し、このコミットを比べ直す。
    -   `coverage-compare: STOP` のときは、止まった理由を読む。このコミットに削除でない変更が入っていれば、それを前の別のコミットに分け、比べ直す。
-   [x] 2 つ目のコミット: `shapes` から `paragraph` と `check-body` を外し、`execute` の 2 つの分岐を消し、`errUsage` から 2 つの使い方を消す（AC-13）。`TestParseRequiresProtocol` の `shapes` に、`paragraph` と `check-body` を、このバイナリの `--protocol` と、今の `bases` の行と同じ引数で渡しても使い方の誤りで止まる行を足す。このコミットはテストの場合を消さない。`paragraph` を `shapes` に戻すと `paragraph` の行が落ち、`check-body` を戻すと `check-body` の行が落ちることを、それぞれ確かめ、コミットメッセージに書く。
-   [x] `Tool.Paragraph`・`Tool.CheckBody` とそのテストは、まだ消さない。2 つ目のコミットの後も、`internal/mergepr` のテストは今のまま通る。

**完了の条件:** 1 つ目のコミットの `coverage-compare: PASS` が記録され、`make test` が通る。

#### ステップ 2-5: `paragraph` と `check-body` の関数とテストを消す（削除のコミット）

**変更するファイル:** `internal/mergepr/mergepr.go`、`internal/mergepr/corrections.go`、`internal/mergepr/mergepr_test.go`、`internal/mergepr/corrections_test.go`

このコミットには、関数とテストを丸ごと消す変更と、`paragraphFileName` の宣言の削除と、`TestCorrectionBlock` の `paragraphBytes` の確かめの削除だけを入れる。関数の中の行の書き換えや、コメントの書き換えは入れない（1.2）。

-   [x] `Tool.Paragraph` を消す。
-   [x] `Tool.CheckBody` を消す。
-   [x] `paragraphBytes` を消す。
-   [x] `paragraphFileName` を消す。
-   [x] `TestParagraph` を消す。
-   [x] `TestParagraphKeepsForgedWorkDirectory` を消す。
-   [x] `TestCheckBody` を消す。
-   [x] `TestCorrectionBlock` から `paragraphBytes` の返すバイト列の確かめと、そのための期待値の組み立てを消す。
-   [x] コミットの後、`make coverage-compare BASE=<このコミットの親>` を、コマンドの時間制限を 10 分以上にするか、バックグラウンドで実行する。最後の行が `coverage-compare: PASS` であること、消えた関数として `Tool.Paragraph`・`Tool.CheckBody`・`paragraphBytes` だけが挙がることを確かめる。通った出力を最後の行まで、このコミットのメッセージに書く。書くときはメッセージだけを直し、木の ID を変えない。PR の説明にも書く。

-   [x] `coverage-compare: FAIL` のときは、下がった関数を見る。このコミットが触れない関数（`internal/cmdrunner` の `signalGroup` のように時間に左右されるもの）だけなら、変更のない作業ツリーで実行し直し、すべての実行の結果をコミットメッセージと PR の説明に書く。このコミットが消したテストだけが通していた行なら、足りない場合を `BuildBody` のテストに足すコミットを削除のコミットより前に置き直し、比べ直す。

**完了の条件:** `coverage-compare: PASS`。

#### ステップ 2-6: コメント、`CLAUDE.md`、`package_reference.md` を直す

**変更するファイル:** `internal/mergepr/mergepr.go`、`internal/mergepr/corrections.go`、`cmd/mergepr/main.go`、`CLAUDE.md`、`docs/dev/conventions/package_reference.md`

-   [x] 消した名前を挙げるコメントを直す。パッケージの説明（`internal/mergepr/mergepr.go:1-16`、`cmd/mergepr/main.go:1-26`）、`Drops` の説明（`internal/mergepr/corrections.go:400`）、`checkWorkDir` の説明（`internal/mergepr/mergepr.go:635-638`）、ステップ 1-1 で PR-1 の時点に合わせた `expectedBlock` と `correctionBlock` の説明である（設計 3.6）。
-   [x] `CLAUDE.md` の `mergepr` の訂正の行の例外の段落だけを、設計 3.9 の 3 つの変更のとおり直す（AC-30）。
-   [x] `package_reference.md` の `cmd/mergepr` と `internal/mergepr` の行を、設計 3.9 のとおり直す（AC-31）。

**完了の条件:** `make test`・`make lint`・`make doc-guard` が通る。

#### ステップ 2-7: 確かめと記録

-   [x] `grep -rn 'check-body\|paragraph' .claude/commands docs/dev/guides` を実行し、出力を読んで、消したサブコマンドの呼び出しと言及、本文の部品としての `paragraph.txt` が残っていないことを、PR の説明に記録する（AC-28・AC-29 の手動の確かめの補助。設計 7.4）。
-   [x] AC-30 の差分を、7.2 の形で記録する。
-   [x] `runpr.md` のステップ 4 を読み、拒否した行も修正の答えもなく最初の `build-body` が通る実行で、`mergepr` を呼ぶ回数を数える。質問の前は `prepare` と `build-body` の 2 回、PRE_MERGE があるときの質問の後は、やり直しの `prepare` と `merge` の 2 回であることを確かめ、PR の説明に書く（AC-27）。
-   [x] `make deadcode` を実行し、何も出ないことを確かめる。
-   [x] PR-2 の説明に、`/runpr` が最初に `mergepr` を呼ぶ前に利用者が PR-2 のブランチから入れ直すこと、マージの直後に `main` から入れ直すこと（3.2）を書く。

**完了の条件:** グリーンゲートが通り、上の記録がそろう。

### PR-2 作成ポイント: cmd wiring, protocol bump, and document switch

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7

**推奨タイトル**: `feat(0162): /runpr と /mergepr の mergepr の呼び出しを build-body とやり直しの prepare にまとめる`

**レビュー観点**: プロトコル番号が `origin/main` の値 + 1 で、文書のすべての `--protocol` が同じ値であり、PR の説明が `/runpr` の前の入れ直しを書いていること / `runpr.md` のステップ 4 で、組み立ての呼び出しとやり直しの `prepare` が止まったときの経路が、設計 3.8.2 のとおり準備を捨てるか報告するか、PRE_MERGE のコミットに前の準備の作業ディレクトリが入らない確かめ（AC-25）を含めて / ステップ 2-4 の 1 つ目のコミットと削除のコミットの、それぞれの `coverage-compare: PASS` の出力 / `CLAUDE.md` の差分が例外の段落の 3 つの変更に限られること

**実装モデル要件**: high

**判定理由**: プロトコル番号の引き上げ、サブコマンドの削除、手順の文書の切り替えを同時に行う移行の手順（ステップ 2-2〜2-5）と、PRE_MERGE のコミットに前の準備が入らない確かめ（ステップ 2-3）を含み、mkplan の panel-mode の引き金に当たる。軽いモデルでは、`runpr.md` の止まる経路の書き漏らしで準備が残ったり、文書とバイナリの食い違いでマージが止まったりするおそれがある

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1444
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 確かめ |
|---|---|---|
| M1（PR-1） | `internal/mergepr` の `BuildBody`・`Reprepare`、確かめの切り出し、誤りの型 | グリーンゲート。CLI の契約とプロトコル番号は変わらない |
| M2（PR-2） | `build-body` とやり直しの `prepare` の CLI、切り替えた手順の文書とガイド、`paragraph`・`check-body` の削除 | グリーンゲート、ステップ 2-4 の 1 つ目のコミットと削除のコミットの `coverage-compare: PASS`、AC-30 の差分の記録 |

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | `internal/mergepr` の追加とそのテスト。CLI・文書・プロトコル番号は変えない | standard+high-review | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7 | CLI の配線、プロトコル番号、手順の文書とガイド、旧サブコマンドの削除、`CLAUDE.md`・`package_reference.md` | high | auto |

PR-2 はプロトコル番号を上げる。利用者は、PR-2 の `/runpr` が最初に `mergepr` を呼ぶ前に PR-2 のブランチから `mergepr` を入れ直し、マージの直後に `main` から入れ直す（`docs/dev/guides/mergepr_guide.md` の「番号を上げる PR での入れ直し」、要件 4.4）。エージェントは入れ直さない。PR-1 はプロトコル番号を上げないので、入れ直しは不要である。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計 7.1 のとおりである。部品の形と本文の組み立ては `corrections_test.go`（ステップ 1-2）、`BuildBody` と `Reprepare` は `mergepr_test.go`（ステップ 1-3・1-4）、解析と出力は `cmd/mergepr/main_test.go`（ステップ 2-1・2-4）で確かめる。`internal/mergepr` のテストは、今の `test_helpers.go` の偽の `Runner` と偽の訂正の行の読み手を使う。`cmd/mergepr` のテストは、`cmdrunnertestutil.New(t)` を偽の `Runner` に使い、ステップ 2-1 で `internal/mergepr/test_helpers.go` に足す番兵の誤りを見分ける関数を使う。新しい補助のファイルは作らない（`docs/dev/conventions/test_organization.md`）。
-   **結合テスト:** 設計 7.2 のとおり、`TestBuildBodyPassesMerge` で、実際の git のリポジトリの訂正の行で `BuildBody` と `Merge` が同じ本文を通すことを確かめる（ステップ 1-3）。`go test -tags test` で走る。
-   **セキュリティのテスト:** 設計 7.3 の 6 つを、ステップ 1-3 と 1-4 のテストに持たせる（7.1 の AC-02・AC-03・AC-07・AC-08・AC-10 の行）。
-   **後方互換:** 指定のない `prepare`、`merge`・`cleanup`・`discard`・`mergemain-*` は、今のテストがテストのファイルを変えずに通ることで確かめる（AC-12・AC-14）。例外は、使い方の誤りの文の変更に合わせた `TestParseRequiresProtocol` の行と、`TestPrepareReportsFailedRemovalOfPartialWorkDir` に足す確かめである。
-   **文書:** 呼び出しの形は `TestDocumentedInvocationsParse`、`--protocol` の値は `TestDocumentedProtocolMatches` が確かめる。文の中身は PR のレビューで読む（`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。消した名前が文書にないことを確かめるテストは足さない（設計 3.11）。
-   **テストが落ちうることの確かめ:** 足した各テストについて、実装者は、確かめる処理を外して落ちることを確かめ、コミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| ステップ 1-1 の切り出しで、確かめ 4〜7 の振る舞いが変わる | ステップ 1-1 を別のコミットにし、今のテストをテストのファイルを変えずに通す |
| `Prepare` を共有の関数に移すときに、誤りの文が変わる（AC-12） | ステップ 1-4 で、誤りの文全体を今の形と比べる確かめを、移す前のコードに足してから移す |
| 消すテストの不変条件が、`BuildBody` のテストに引き継がれない | ステップ 1-3 で、3 つのテストの不変条件（コマンドを走らせないことを含む）を挙げて引き継ぐ。ステップ 2-5 の `coverage-compare` で、残るテストのカバレッジが下がらないことを確かめる |
| `coverage-compare` が、文書のガードの失敗や関数の一部の削除で止まるか、時間に左右される関数で落ちる | 文書の切り替え（ステップ 2-2・2-3）と外すコミット（ステップ 2-4）を削除のコミットの前に置く（1.2）。`STOP` になったら、止まった理由を読んで削除のコミットを分け直す。`FAIL` はステップ 2-5 のとおり扱う |
| PR-2 の `/runpr` が、古い `mergepr` で `--protocol` の照合に止まる | 3.2 のとおり、利用者が PR-2 のブランチから入れ直す。PR-2 のレビュー観点と PR の説明に書く |
| 並べて呼べないハーネスで、往復が 1 つ増える | 設計 1.2 が受け入れた危険である。正しさは変わらない |
| セッションの中断で、前の準備の作業ディレクトリが残る | 要件 4.3 が受け入れた危険である。`runpr.md` の書き換え（ステップ 2-3）は、設計 3.8.2 の止まり方と報告を写す |

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 / 2-7）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

### 7.1. 検証の表

テストの場所は、`internal/mergepr/` を `im/`、`cmd/mergepr/` を `cm/` と略す。

| AC | 種別 | 検証 | ステップ |
|---|---|---|---|
| AC-01 | test | `im/corrections_test.go::TestAssembleBody`、`im/mergepr_build_test.go::TestBuildBody`、`cm/main_test.go::TestPrintBuiltBody`・`TestExecuteDispatch`・`TestBuildBodyInputs` | 1-2・1-3・2-1 |
| AC-02 | test | `im/mergepr_build_test.go::TestBuildBodyVersions`・`TestBuildBodyRemovesPreviousBodies`、`cm/main_test.go::TestParseRequiresProtocol`（要約部の数の行） | 1-3・2-1 |
| AC-03 | test | `im/mergepr_build_test.go::TestBuildBody`（要約部・末尾・件名の予約の行）、`im/corrections_test.go::TestCheckCorrections`（変えない） | 1-1・1-3 |
| AC-04 | test | `im/mergepr_build_test.go::TestBuildBodyVersions`・`TestBuildBodyRemovesPreviousBodies`（git を読めない場合）、`cm/main_test.go::TestPrintErrorListsCorrectionMismatch` | 1-3・2-1 |
| AC-05 | test | `im/mergepr_build_test.go::TestBuildBody`（宣言のない拒否した行）、`cm/main_test.go::TestParseRequiresProtocol`（形の違う落とす指定と、同じ行を 2 回指す指定）・`TestPrintErrorListsCorrectionMismatch` | 1-3・2-1 |
| AC-06 | test | `im/corrections_test.go::TestBodyPartForm`、`im/mergepr_build_test.go::TestBuildBodyRefusesOutputPathParts`・`TestBuildBodyStopOrder`、`cm/main_test.go::TestPrintErrorBodyPart` | 1-2・1-3・2-1 |
| AC-07 | test | `im/mergepr_build_test.go::TestBuildBody`（コマンドを走らせない）・`TestBuildBodyKeepsForgedWorkDirectory`・`TestBuildBodyWriteFailure`・`TestBuildBodyRemovesPreviousBodies` | 1-3 |
| AC-08 | test | `im/mergepr_build_test.go::TestBuildBody`（誤りの文に部品の行がない）、`cm/main_test.go::TestPrintErrorBodyPart` | 1-3・2-1 |
| AC-09 | test | `im/mergepr_reprepare_test.go::TestReprepare`、`cm/main_test.go::TestExecuteDispatch` | 1-4・2-1 |
| AC-10 | test | `im/mergepr_reprepare_test.go::TestReprepareKeepsPreviousOnStop`、`cm/main_test.go::TestPrintErrorReprepare` | 1-4・2-1 |
| AC-11 | test | `im/mergepr_reprepare_test.go::TestReprepareReportsDiscardedPrevious`、`cm/main_test.go::TestPrintErrorReprepare` | 1-4・2-1 |
| AC-12 | test | `im/mergepr_test.go` の `TestPrepare*`（変えない）と `TestPrepareReportsFailedRemovalOfPartialWorkDir`（足す確かめ）、`cm/main_test.go::TestPrintErrorReprepare`（指定のない `prepare` の誤り） | 1-4・2-1 |
| AC-13 | test | `cm/main_test.go::TestParseRequiresProtocol`（`paragraph`・`check-body` の行）・`TestUsageListsEveryShape` | 2-1・2-4 |
| AC-14 | test | `im/mergepr_test.go` の `TestMerge*`・`TestCleanup*`・`TestDiscard*`、`im/mergemain_test.go`、`cm/main_test.go::TestMergemainArgValidation` ほか（使い方の誤りの文のほかは変えずに通る） | 1-4・2-1・2-4 |
| AC-15 | test | `cm/docs_test.go::TestDocumentedProtocolMatches`・`TestProtocolToolsAgree`（文書とバイナリの一致）。`origin/main` の値 + 1 であることは、PR-2 のマージのときに `mergepr prepare`・`merge` が行うプロトコル番号の確かめ（`CLAUDE.md` の「The merge checks it」）に任せる | 2-2 |
| AC-16 | static + manual | `cm/docs_test.go::TestDocumentedInvocationsParse`（`mergepr.md` が `build-body` を呼び、`paragraph`・`check-body` の呼び出しが残れば使い方の誤りになる）。並べて呼ぶ書き方は PR のレビューで読む | 2-2 |
| AC-17 | manual | `mergepr.md` のステップ 3 の差分を PR のレビューで読む | 2-2 |
| AC-18 | static + manual | `cm/docs_test.go::TestDocumentedInvocationsParse`（`merge` の呼び出しがあるときの形。呼び出しがあることは PR のレビューで読む）。最後に通った `build-body` のパスだけを使う規則は PR のレビューで読む | 2-2 |
| AC-19 | manual | `mergepr.md` の止まったときの扱いを、設計 4.3 の表と照らして PR のレビューで読む | 2-2 |
| AC-20 | static + manual | `cm/docs_test.go::TestDocumentedInvocationsParse`（`runpr.md` が `build-body` を呼ぶこと）。版の作り方は PR のレビューで読む | 2-3 |
| AC-21 | manual | `runpr.md` のマージの質問の修正の差分を PR のレビューで読む | 2-3 |
| AC-22 | manual | `runpr.md` の止まったときの扱いを、設計 4.3・4.4 と照らして PR のレビューで読む | 2-3 |
| AC-23 | static + manual | `cm/docs_test.go::TestDocumentedInvocationsParse`（`prepare --discard-state` の呼び出しがあるときの形。呼び出しがあることは PR のレビューで読む）。手順の順序は PR のレビューで読む | 2-3 |
| AC-24〜AC-26 | manual | `runpr.md` のステップ 4 の項目 4 を、設計 3.8.2 と照らして PR のレビューで読む | 2-3 |
| AC-27 | manual | ステップ 2-7 で数えた結果を PR の説明に書き、PR のレビューで読む | 2-7 |
| AC-28 | static + manual | `cm/docs_test.go::TestDocumentedInvocationsParse`（ガイドのコマンドの形）。節と図の中身は PR のレビューで読む。ステップ 2-7 の `grep` の出力を補助に使う | 2-2・2-7 |
| AC-29 | static + manual | `cm/docs_test.go::TestDocumentedInvocationsParse`（`.claude/commands/` とガイドに `paragraph`・`check-body` の呼び出しがあれば使い方の誤りになる）。地の文の言及は PR のレビューで読む。ステップ 2-7 の `grep` の出力を補助に使う | 2-2・2-3・2-7 |
| AC-30 | diff | 7.2 の記録した差分の読み取り。比べるパスは `CLAUDE.md` | 2-6・2-7 |
| AC-31 | manual | `package_reference.md` の 2 つの行を PR のレビューで読む | 2-6 |

AC-16〜AC-29 の文書の振る舞いは、エージェントが読む手順の文であり、設計 7.4 のとおり PR のレビューで読む。呼び出しの形と `--protocol` の値は、上の `static` と `test` の行が確かめる。

### 7.2. 差分の記録

AC-30 は、`CLAUDE.md` の差分が小さいので、記録した差分の読み取りで確かめる（`docs/dev/conventions/requirements_process.md` の「`diff` verification」）。AC-30 はファイルの範囲を限らないので、ファイルの一覧は記録しない。`/runplan` が PR-2 で下を埋める。

Diff record (AC-30):

- Compared paths: `CLAUDE.md`
- Merge-base: `41df577a0989f170a4ac5392c3d1e5efee9a0428`
- Compared commit: `2022a78fe8e51fce9bd6dd8a66ba077ca3dd2b3d`

Path diff:

````text
diff --git a/CLAUDE.md b/CLAUDE.md
index 99097fd11b958ac088cdb9bb9509b48f9d2018e4..d0f443fac303e543020a0c4632bb269ccebed2b5 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -849,7 +849,7 @@ its security rules in `docs/dev/security.md` §8.
   `TestADRRecords` checks in CI; and it reports an entry of another form that
   the PR adds under `docs/tasks/` as a finding.
   Exception: `mergepr` chooses behavior by inspecting the content of a PR's
-  commit messages, of the subject and body files an agent writes for the
+  commit messages, of the subject, summary, and tail files an agent writes for the
   squash merge, and of the merge commit's message
   (`internal/mergepr/corrections.go`). Scope: where a commit object's
   header ends and its message starts (its first empty line); whether a
@@ -857,11 +857,15 @@ its security rules in `docs/dev/security.md` §8.
   `Editorial correction: `, and the class of each character of such a line (general category Cc other than
   tab, Cf, Zl, and Zp; bytes that are not UTF-8 and noncharacters; `@`; and
   `<`), which sort the correction lines into accepted and rejected ones
-  for `prepare`, `paragraph`, `check-body`, and `merge`; the lines of the subject and the body that
+  for `prepare`, `build-body`, and `merge`; the lines of the subject and the body that
   start in their first column with `Editorial correction: ` or
   `Dropped editorial corrections: `, and whether those of the body form one
-  paragraph of their own, which `check-body` and `merge` compare with the
-  block of lines the tool builds from the commits; the trailers
+  paragraph of their own, which `build-body` and `merge` compare with the
+  block of lines the tool builds from the commits; the form of the summary,
+  alternative summary, and tail files that `build-body` reads (the line
+  feed that ends each line, the empty lines at the start and the end, NUL,
+  CR, bytes that are not UTF-8, and a leading byte order mark), which it
+  compares with the accepted form; the trailers
   `git interpret-trailers --parse` reads from the message with and without
   that block; and the merge commit's lines with either prefix, which
   `merge` and `cleanup` compare after the merge with those of the body the
@@ -873,7 +877,9 @@ its security rules in `docs/dev/security.md` §8.
   writes, external values the tool cannot express in a type. Boundary: a
   line is compared as bytes and never repaired; a correction line that
   holds a rejected character is never carried: it must be dropped by a
-  declaration or rewritten on the branch; a subject or body whose
+  declaration or rewritten on the branch; a summary or tail file that is not
+  of the accepted form is rejected with the reason's name and never repaired;
+  a subject or body whose
   reserved-prefix lines are not the block byte for byte and in order, are
   not one paragraph of their own, or change the trailers git reads stops the
   merge; and the rest of a correction line has no required form: only its
````

## 8. 完了基準 (Success Criteria)

-   **機能:** AC-01〜AC-31 が 7.1 の検証で確かめられている。
-   **品質:** グリーンゲート（`make test && make lint`）と `make doc-guard` が通る。`make deadcode` が何も出さない。ステップ 2-4 の 1 つ目のコミットと削除のコミットの、それぞれの `coverage-compare: PASS` が記録されている。
-   **セキュリティ:** 設計 7.3 の 6 つのテストが通る。開発ツールの信頼境界（要件 4.2）の 3 つの約束を変えていない。
-   **文書:** `mergepr_guide.md`・`mergepr.md`・`runpr.md`・`CLAUDE.md`・`package_reference.md` が変更の後の振る舞いと食い違わない。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、`/runplan 0162` で PR-1 を実装し、PR を開く。
-   PR-2 の `/runpr` の前に、利用者が PR-2 のブランチから `mergepr` を入れ直し、マージの直後に `main` から入れ直す（3.2）。
-   タスクの最後の PR のマージの後、issue #1383 は開いたまま残るので、`/runpr` の案内に従って閉じる。

## 変更履歴

- 2026-12-17 承認（isseis、#1430）
