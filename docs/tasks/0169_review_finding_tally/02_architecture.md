# 設計書：レビューの発見元ごとの集計と、PR 作成後のレビューの追加発見の比較

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-20 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

この設計は、[01_requirements.md](01_requirements.md)（以下「要件」）が求める次の 3 つの形を決める。

-   GitHub から材料を読んでリポジトリの外に保存する、取得のプログラム。
-   保存した材料と、リポジトリのコミットと、人とエージェントが書く 2 つの表から件数を出す、集計のプログラム。
-   結果を記録する研究の記録。

取得と集計は、1 つの Go のプログラム（`tally`）のサブコマンド `fetch` と `run` にする。プログラムは研究の記録のディレクトリの下の、`_` で始まるディレクトリに置く。開発ツールにはしない（要件 4.5）。

### 1.1. 設計原則

-   **取得と集計を分ける。** ネットワークを使うのは `fetch` だけで、`run` はネットワークを使わない（要件 2.2）。`run` の入力は、保存先、リポジトリのコミット、2 つの表に限る。そのため同じ入力から同じ出力が出る（AC-13）。
-   **信頼しない本文は、取得のときに落とす。** 信頼する著者でないコメントの本文と、想定外の PR の本文とコミットメッセージは、保存先に書かない（AC-06）。後の段で落とすのではなく、保存しない形にしておけば、誤って読むことも写すこともない。
-   **決まった形だけを読み、合わないものは補わない。** 記録の行は形の出典（要件 F-002 の表）の形に合うものだけを指摘に数え、合わない行は「読めない行」として件数だけを出す（AC-12）。表の形に合わない行があれば止まる（AC-22、AC-29）。CLAUDE.md の「Reject, don't normalize」と同じ考え方である。
-   **部分的な結果で成功としない。** 上限に達した取得、失敗した取得、欠けた材料のどれでも、0 でない終了コードで止まる（AC-03、AC-04、AC-14）。
-   **既にある部品を使う。** `_context.md` の「Harness model mapping」の読み取りには `internal/harnessmapping` を、モデル ID と照合の型の照合には `internal/modelpattern` を、そのまま使う（2.3 節）。
-   **件数と決まった値だけを出す。** 出力と、コミットするファイルには、件数・番号・識別子・パス・記録の行の欄の値・表の決まった値だけを載せる（AC-35）。

### 1.2. 設計の際に決めたこと（2026-12-20）

-   **言語と置き場所（H-01）:** Go の 1 つのプログラムとし、`docs/research/review_finding_tally/_tally/` に置く。
    -   **理由:** 集計の規則は分岐が多いので、Go のテストで規則を確かめられるようにする。AC-08 の照合は、`internal/harnessmapping` と `internal/modelpattern` をそのまま使える。bash と jq で書くと、この照合（`.` を文字どおりに比べ、末尾の `*` の後に 1〜48 文字を許す規則）を作り直すことになる。
    -   **`_` で始まるディレクトリにする理由:** `go list ./...` は `_` で始まるディレクトリを読まない。そのため `internal/testsplit/declare.go` の宣言も `docs/dev/conventions/package_reference.md` の行も必要なく、要件 5 章の「ツールを変えない」と AC-34 にぶつからない。`docs/tasks/*/_checks/*.go` に前例があり、パスを明示すれば `go list`・`go test`・`go run` は読む（`go list ./docs/tasks/0141_test_spawn_reduction/_checks/` で確かめた。2026-12-20、`01d3b2259`）。
    -   **代わりに受け入れること:** テストは CI でも `make test` でも走らない。走らせる人が `go test` でパスを明示して走らせる（6.1 節）。`internal/harnessmapping` の API が変わって壊れても、次に走らせるまで気づかない。研究のためにたまに走らせるスクリプトなので、受け入れる。
    -   **研究の記録の側に置く理由:** 研究の記録、2 つの表、スクリプトを 1 か所にまとめると、後から走らせ直す人がタスクの文書を探さずに済む。
    -   **要件 5 章の「gh、git、jq だけ」の読み方:** Go のツールチェーンはこのリポジトリの言語で、新しい外部の依存ではないと読む。モジュールの外のパッケージも足さない。この読み方は人に確かめた。
    -   **ADR:** なし（このタスクの研究用のスクリプトの中で閉じ、後のタスクもほかのコンポーネントも縛らない）。
-   **スレッドの対応の結果（H-03）:** 規則で決め、決まらないものは「区分不明」にする（4.3 節）。
    -   **理由:** スレッドには `handling` の欄がない。エージェントが判断の表に書く案は、判断の表の行の形（AC-20、AC-22）を変えることになり、要件を差し戻す必要がある。
    -   **人に確かめた後に足したこと:** 人に示した案は、「スレッドの作成から所有者の最後の返信までの間に、`/fixpr` の修正のコミットがあるか」で決めるものだった。設計を書く中で、次の問題が分かった。`/fixpr` は 1 つのラウンドで、修正のコミット（Phase 4）の後に、すべてのスレッドへ返信する（Phase 5）。そのため、この案では、同じラウンドで退けたスレッドも「直した」になる。そこで、修正のコミットがスレッドのパスを変えたことも条件に足した。人に確かめた方向（規則で決める）の中の精度の改善である。
    -   **ADR:** なし（測り方の細部である）。
-   **判断の表と漏れの表（H-06）:** 研究の記録のディレクトリに、Markdown のファイル `judgments.md` と `leaks.md` を置く。それぞれ見出しの決まった表を 1 つだけ持つ（3.4 節）。
    -   **理由:** 人もエージェントも読み書きしやすい。スクリプトは本文の中から節を探す必要がない。
    -   **ADR:** なし。
-   **完了の印を待つ時間（H-04）:** 上限を設けない。依頼の後、次の依頼かマージより前に届いた最初の完了の印を、その依頼の完了とする（4.4 節）。
    -   **理由:** 研究で数えたいのは、レビューが届いて指摘があったかである。ADR-0013 の 15 分の上限は、`/runpr` が待つ時間を区切るためのもので、遅れて届いたレビューの指摘も PR 作成後のレビューの指摘である。
    -   **ADR:** なし（ADR-0013 の決定は `/runpr` のレビュー済みの判定で、この研究の数え方はそれを変えない）。
-   **場所の重なりの判定（H-05）:** 行のずれを補正せず、記録された行番号をそのまま比べる（4.5 節）。
    -   **理由:** 補正すると実装と検証が増える。ずれて候補に出なかった同じ問題は、エージェントが材料を読んで判断の表に足せる（要件 F-004）。候補に出ずに「見つかっていなかった」に入った分は、AC-17 で上限として示す数字の側に入る。
    -   **ADR:** なし。

設計を書く中で決めた次の点は、人に尋ねず、理由とともに本文に記す。どれも、要件が設計に任せた範囲の中で、結果の数字の意味を変えないものである。

-   **表の決まった値を ASCII にする（3.4 節）:** CLAUDE.md の「Go Idioms」は、Go の文字列のリテラルを英語にすると定める。`_tally` は、その例外（ガードテスト、`_checks/` のスクリプト、`internal/planmarker` など）のどれにも当たらない。そのため、プログラムが照合する表の見出しと決まった値は ASCII の英語にする。根拠と要旨の列は人とエージェントが書く自由な文なので、日本語で書く。
-   **信頼する自動レビュアーと依頼の文面を、プログラムの定数にする（4.2 節）:** `_context.md` の「Automated reviewer list」と「PR reviewers」は、期間の中で変わっていない。完了の印の読み方は、レビュアーごとにコードで書く。そのため、レビュアーが増えればコードを足すことになり、表から読んでも足す手間は変わらない。
-   **0131 の切り替えを、時刻でなく祖先の関係で決める（4.6 節）:** #1235 の squash コミット `b962a4d2b` を祖先に持つかで決める。保存先の時刻だけに頼らず、`main` の並びで決まるからである。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    GH[("GitHub<br>(GraphQL API)")]
    GHCLI["gh"]
    FETCH["tally fetch"]
    STORE[("保存先<br>(リポジトリの外)")]
    REPO[("リポジトリのコミット<br>(git)")]
    CTX[(".claude/commands/_context.md<br>(指定したコミット)")]
    TABLES[("judgments.md<br>leaks.md")]
    RUN["tally run"]
    OUT[("出力のディレクトリ")]
    REC[("研究の記録<br>README.md")]
    HM["internal/harnessmapping<br>internal/modelpattern"]

    GH --> GHCLI --> FETCH --> STORE
    STORE --> RUN
    REPO --> RUN
    CTX --> RUN
    TABLES --> RUN
    HM --> RUN
    RUN --> OUT --> REC

    class GH,STORE,REPO,CTX,TABLES,OUT,REC data
    class GHCLI,HM process
    class FETCH,RUN newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["既存のコンポーネント（変えない）"]
        L3["このタスクで作るコンポーネント"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
```

矢印 A → B は、A のデータか結果を B が読むことを表す。`internal/harnessmapping` から `tally run` への矢印は、`run` がそのパッケージを呼ぶことを表す。

### 2.2. コンポーネントの配置

`docs/research/review_finding_tally/` の下に置く。

| パス | 中身 | 書く者 |
|---|---|---|
| `README.md` | 研究の記録（日本語）。期間、定義、当てはめの規則、走らせ直す手順、結果、済んだ分の要約、判断の材料（AC-30〜AC-33） | 実装の PR、走らせた人 |
| `judgments.md` | 判断の表（F-004、F-005） | エージェント |
| `leaks.md` | 漏れの表（F-006） | 人 |
| `results/` | `run` の出力のうち、コミットするもの（3.5 節） | `run` |
| `_tally/` | Go のプログラム（`package main`）とそのテスト。テストの入力は `_tally/testdata/` | 実装の PR |

取得した材料の保存先は、走らせる人がリポジトリの外に指定する（AC-02）。

### 2.3. 既存の部品との関係

| 既存の部品 | 使い方 | 使わないとき、その理由 |
|---|---|---|
| `internal/harnessmapping`（`Parse`、`Table.Rows`、`Row`） | `run` が、指定したコミットの `_context.md` から「Harness model mapping」を読み、役割 `cross-check` と `cross-check-light` の行の照合の型を取り出す（AC-08） | - |
| `internal/modelpattern`（`Pattern.Matches`、`MatchesAny`） | 記録の行のモデル ID を照合の型と比べる（AC-08） | - |
| `internal/decide` の記録の行の読み取り（`parseCrossCheckRun` など、`internal/decide/review_records.go:2574-2631`） | 使わない | 名前を公開していない。また、指摘の行（`Cross-check finding:` など）を読まない。公開するには判定のツールを変えることになり、要件 5 章の「ツールを変えない」にぶつかる |
| `internal/fixprguard` の完了の印の判定（`review_state.go`） | 使わない | `gh` の出力を読みながら今の PR の状態を決めるもので、保存した材料を読む形になっていない。15 分の上限を持ち（ADR-0013）、この研究の数え方（1.2 節）と違う。0145 より前の時期の材料も読む必要がある |
| タスク 0123 の `fetch.sh`・`classify.sh`・`classify.awk` | 変えずに残し、考え方だけを写す（H-02） | 0123 の手順書が参照している。また、作業ツリーの中かを確かめない、失敗した PR の空のファイルが残る、REST の `pulls/{n}/commits` が 250 件で切れる、といった点で要件を満たさない |

## 3. コンポーネント設計 (Component Design)

### 3.1. 概念モデル

```mermaid
classDiagram
    class PR {
        <<struct>>
        +Number int
        +Kind PRKind
        +Group Group
        +Expected bool
    }
    class Finding {
        <<struct>>
        +ID FindingID
        +Source Source
        +Stage Stage
        +Location Location
        +Handling Handling
        +Severity Severity
        +Kind Kind
    }
    class ReviewRun {
        <<struct>>
        +Source Source
        +Role Role
        +State RunState
    }
    class Judgment {
        <<struct>>
        +Later FindingID
        +Earlier FindingID
        +Verdict Verdict
    }
    class KindJudgment {
        <<struct>>
        +Finding FindingID
        +Kind Kind
        +Severity Severity
        +ConflictPath string
    }
    class Leak {
        <<struct>>
        +Status LeakStatus
        +LeakedPR int
        +Route Route
        +Kind Kind
    }

    PR "1" --> "*" ReviewRun : has
    PR "1" --> "*" Finding : has
    Judgment --> Finding : refers to
    KindJudgment --> Finding : refers to
    Leak --> PR : refers to
```

矢印 A → B は、A が B を持つか、識別子で指すことを表す。この図は概念を示すもので、実装の型の欄をすべては載せない。

-   **PR:** 母集団に入るかどうか、PR の種類（4.6 節）、群（4.7 節）を持つ。`Expected` が偽の PR は「想定外の PR」で、件数だけを出す（AC-06）。
-   **ReviewRun:** ある発見元がその PR で走ったかどうかの記録。指摘のない run（`no-target` を含む）と、走らなかった記録（`not run`）を、指摘と別に持つ（AC-09）。
-   **Finding:** 1 つの指摘。記録の行の 1 行か、レビュースレッドの 1 つから作る。上位モデルのレビューの `done` の行と受け渡しのレビューの行は、指摘ごとの場所を持たないので、`Finding` を作らず、件数として持つ（4.2 節）。
-   **Judgment・KindJudgment:** 判断の表の F-004 の行と F-005 の行。
-   **Leak:** 漏れの表の行。

### 3.2. 型の定義

次は、実装の型の主なものである。値は、出力と表に現れる ASCII の決まった値と同じ文字列で持つ。

```go
// Source is a finding source (requirements F-002).
type Source string

const (
	SourceSelf        Source = "self-review"      // never recorded
	SourceLocalCLI    Source = "local-cli"
	SourceCrossCheck  Source = "cross-check"      // pre-PR, and "after creation"
	SourceMergeGate   Source = "merge-gate"
	SourceMergeCheck  Source = "merge-check"
	SourceHighReview  Source = "high-review"
	SourceRelay       Source = "relay"
	SourcePRReview    Source = "pr-review"        // CodeRabbit and Sourcery AI threads
	SourceHuman       Source = "human"
)

// Handling is the outcome of handling a finding (requirements F-002).
type Handling string

const (
	HandlingFixed     Handling = "fixed"
	HandlingRejected  Handling = "rejected"
	HandlingDeferred  Handling = "deferred"
	HandlingUnclear   Handling = "unclear"
	HandlingInvalid   Handling = "invalid"   // not triaged
	HandlingUnknown   Handling = "unknown"   // the material does not tell (AC-07)
)

// Stage orders findings for requirements F-004.
type Stage int

const (
	StageBeforePR Stage = iota // order within the stage does not matter
	StageAfterPR               // ordered by the time of the record commit or thread
)

// Role is the cross-check role of a record (AC-08).
type Role string

const (
	RoleHeavy   Role = "heavy"
	RoleLight   Role = "light"
	RoleUnknown Role = "unknown"
)

// Group is a comparison group of requirements F-003.
type Group string

const (
	GroupHeavy       Group = "heavy-run"
	GroupLight       Group = "light-run"
	GroupUnknownRole Group = "unknown-role-run"
	GroupNoRun       Group = "no-run"
)

// PRKind is the kind of a task PR (requirements F-003).
type PRKind string

const (
	PRKindTaskDocs PRKind = "task-docs"
	PRKindPlan     PRKind = "plan"
	PRKindImpl     PRKind = "implementation"
	PRKindOther    PRKind = "other"
)

// Kind is the finding kind (requirements F-005).
type Kind string

const (
	KindAProvisional Kind = "a-provisional"
	KindAJudged      Kind = "a"
	KindB            Kind = "b"
	KindC            Kind = "c"
	KindPending      Kind = "pending"
	KindNotApplicable Kind = "n/a"
)

// FindingID identifies a finding stably across runs (AC-19).
type FindingID string
```

-   **指摘の識別子（AC-19）:** 記録の行の指摘は `<PR 番号>:c<コミットの 12 桁>:L<メッセージの中の行番号>`、スレッドは `<PR 番号>:t<スレッドの GraphQL の id>` とする。コミットメッセージとスレッドの id は変わらないので、走らせ直しても同じ値になる。同じ場所の指摘が複数あっても、行番号かスレッドで区別できる。1 つの PR の中で 12 桁が同じコミットが 2 つあるときは、識別子が一意でなくなるので、`run` は止まる。
-   **識別子は表と出力の間の約束である。** 判断の表はこの形の識別子で指摘を指すので、形を変えるときは判断の表を書き直す。形は研究の記録に示す。

### 3.3. 保存先の形

`fetch` は保存先に次のファイルを書く。どれも JSON で、`fetch` が決めた形の構造体を書き出したものである（GitHub の応答をそのまま保存しない）。

| ファイル | 中身 |
|---|---|
| `prs.json` | PR の一覧。各 PR の番号・タイトル・作成者・Bot か・別のリポジトリからか・作成の日時・マージの日時・squash コミット・head のブランチ |
| `pr-<番号>.json` | その PR の材料（要件 F-001 の項目）。想定外の PR では、本文、コミットメッセージ、スレッドとコメントの本文を持たない |
| `fetch.json` | 取得の記録。開始の時刻、取得した日時、リポジトリの所有者の名前、`complete: true`。すべての `pr-<番号>.json` を書いた後に、最後に書く |

-   **完了の印（AC-04）:** `fetch.json` は最後に書く。途中で止まった保存先には、`fetch.json` がない。
-   **途中のファイルを残さない（AC-04）:** 各ファイルは、同じディレクトリの一時ファイルに書き、閉じてから名前を変える。失敗したときは一時ファイルを消す。

### 3.4. 判断の表と漏れの表の形

どちらも Markdown のファイルで、決まった見出しの表を 1 つだけ持つ。表より前の文は説明として読み飛ばし、表の後に文を置かない。列の決まった値は ASCII の英語、根拠と要旨は日本語で書く。

**判断の表（`judgments.md`）:**

```text
| type | finding | earlier | verdict | kind | severity | conflict | reason |
|---|---|---|---|---|---|---|---|
| F-004 | 1234:t<id> | 1234:c0123456789ab:L7 | same | | | | <根拠> |
| F-005 | 1234:t<id> | | | b | major | docs/dev/adr/0013-review-setup.md | <根拠> |
```

| 列 | F-004 の行 | F-005 の行 |
|---|---|---|
| `type` | `F-004` | `F-005` |
| `finding` | 後の段階の指摘の識別子 | 指摘の識別子 |
| `earlier` | 前の段階の指摘の識別子 | 空 |
| `verdict` | `same`（同じ問題）か `different`（別の問題） | 空 |
| `kind` | 空 | `a`・`b`・`c` |
| `severity` | 空 | `critical`・`major`・`minor`、または空（分からない） |
| `conflict` | 空 | 衝突した文書のパス（`kind` が `b` で分かるとき）、または空 |
| `reason` | 根拠（空でない） | 根拠（空でない） |

**漏れの表（`leaks.md`）:**

```text
| status | found | leaked_pr | route | severity | kind | summary | ref |
|---|---|---|---|---|---|---|---|
| leak | 2026-12-21 | 1234 | next-task | major | b | <要旨> | #1300 |
```

| 列 | 値 |
|---|---|
| `status` | `leak`（漏れ）か `not-leak`（漏れでない） |
| `found` | 見つけた日（`YYYY-MM-DD`） |
| `leaked_pr` | 漏れた疑いのある PR の番号（10 進） |
| `route` | `human-review`・`pr-review`・`next-task`・`other` |
| `severity` | `critical`・`major`・`minor`、または空 |
| `kind` | `a`・`b`・`c` |
| `summary` | 要旨（空でない） |
| `ref` | `#` と 10 進の番号（PR か issue） |

-   **形に合わない行（AC-22、AC-29）:** 列の数、決まった値、識別子の形、日付の形のどれかが合わない行と、材料にない識別子を指す行があれば、`run` はファイルの名前と行番号を示して止まる。止まるのは、すべての行を検査した後である。合わない行を、すべてまとめて示すためである。
-   **重複:** 同じ `(finding, earlier)` の F-004 の行が 2 つあり判断が違うとき、同じ `finding` の F-005 の行が 2 つあるときも、形に合わない行として止まる。どちらの判断を採るかを推測しないためである。
-   **表の外の行:** 見出しの行より前の行は読み飛ばす。見出しの行の後の行は、すべて表の行として検査する。見出しの行がないか、2 つあるときは止まる。

### 3.5. 出力の形

`run` は、指定した出力のディレクトリ（まだないか、空のもの）に次の Markdown のファイルを書く。どれも件数・番号・識別子・パス・記録の行の欄の値・表の決まった値だけを持つ（AC-35）。

| ファイル | 中身 | コミット |
|---|---|---|
| `summary.md` | 入力（保存先の開始の時刻、母集団の開始の時刻、`_context.md` のコミット、0131 の切り替えのコミット）、発見元ごとの合計、役割、重大度、種類、それより前の段階の判断、群の比較、AC-24 の件数、漏れの件数、想定外のスレッドと PR の件数、読めない行の合計 | する |
| `per_pr.md` | PR ごと・発見元ごとの、対応の結果の区分と、記録なし・走らなかった・指摘なし（no-target）・区分不明・読めない行・場所不明の件数（AC-07、AC-09、AC-10、AC-12） | する |
| `candidates.md` | F-004 の候補（AC-19）と、「候補なし」の指摘とその理由 | しない |
| `pending.md` | F-005 で判断待ちの指摘と、判断の表に行のない候補の一覧 | しない |
| `leak_candidates.md` | 漏れの候補（AC-26） | しない |

-   **コミットしない出力:** エージェントが判断を足すための作業の一覧で、同じ入力からいつでも作り直せる。
-   **並び:** 行は PR の番号、発見元の決まった順、識別子の順に並べる。Go の map を回す順に頼らない（AC-13）。
-   **表のセルの値:** `|` は `\|` に、制御文字は見える形（`\x1b` など）に置き換える。

### 3.6. サブコマンドの入出力

```text
go run ./docs/research/review_finding_tally/_tally fetch --since <時刻> --out <保存先>
go run ./docs/research/review_finding_tally/_tally run --data <保存先> \
    --judgments docs/research/review_finding_tally/judgments.md \
    --leaks docs/research/review_finding_tally/leaks.md \
    [--context-commit <rev>] [--since <時刻>] --out <出力のディレクトリ>
```

| フラグ | 意味 | 既定 |
|---|---|---|
| `fetch --since` | 取得の開始の時刻。RFC 3339 の形（`2026-11-26T07:16:49Z` か `+09:00` のような時差つき）に限る（AC-05） | なし（必須） |
| `fetch --out` | 保存先 | なし（必須） |
| `run --data` | 保存先 | なし（必須） |
| `run --context-commit` | `_context.md` を読むコミット（AC-08） | `origin/main` |
| `run --since` | 母集団の開始の時刻（AC-18） | `2026-11-26T07:16:49Z` |
| `run --out` | 出力のディレクトリ | なし（必須） |

`git` と `gh` は、`tally` を走らせた作業ツリーで呼ぶ。`--context-commit` は 40 桁のコミット ID に解決してから使い、`summary.md` にはその ID を示す。

### 3.7. コンポーネントの責務

| ファイル（`_tally/` の下） | 責務 |
|---|---|
| `main.go` | サブコマンドとフラグを読み、終了コードを返す |
| `fetch.go` | 保存先の検査、PR の一覧と PR ごとの材料の取得、信頼の判定と本文の落とし、ファイルの書き込み |
| `gh.go` | `gh api graphql` だけを呼ぶ実行の部品。決まったクエリの定数だけを受け付ける |
| `store.go` | 保存先の型と、読み込みと欠けの検査（AC-14） |
| `records.go` | 記録の行の読み取り。接頭辞ごとの形の照合、読めない行、役割の照合 |
| `threads.go` | スレッドの発見元の判定、対応の結果の規則（4.3 節）、完了の印と依頼の判定（4.4 節） |
| `prs.go` | 母集団、PR の種類、0131 の切り替え、群（4.6 節、4.7 節） |
| `candidates.go` | 段階の順、場所の重なり、F-004 の候補 |
| `kinds.go` | F-005 の場所の規則と判断待ち |
| `tables.go` | 判断の表と漏れの表の読み取りと検査 |
| `leaks.go` | 漏れの候補（`git diff` と `git blame`、`git log`）と漏れの集計 |
| `report.go` | 出力の Markdown の組み立て |
| `git.go` | `git` の実行の部品 |

既存のファイルとテストは変えない。

## 4. 処理の詳細 (Processing Flow Details)

### 4.1. 取得（F-001）

```mermaid
sequenceDiagram
    participant U as 走らせる人
    participant F as tally fetch
    participant G as git
    participant H as gh api graphql
    participant S as 保存先

    U->>F: fetch --since T --out D
    F->>F: T の形を検査 (AC-05)
    F->>G: git worktree list --porcelain -z
    F->>F: D がどの作業ツリーの中でもなく、空か、ないことを検査 (AC-02)
    F->>H: リポジトリの所有者と PR の一覧 (search, 決まったクエリ)
    F->>F: 件数が上限に達していないか (AC-03)
    loop PR ごと
        F->>H: PR の材料 (決まったクエリ、集まりごとにページを送る)
        F->>F: 件数の上限、JSON と UTF-8 の検査 (AC-03, AC-04)
        F->>F: 信頼の判定と本文の落とし (AC-06)
        F->>S: pr-N.json (一時ファイルから名前を変える)
    end
    F->>S: prs.json, 最後に fetch.json (完了の印)
```

-   **書き込まない（AC-01）:** `gh.go` は `gh api graphql` だけを起動し、クエリはコードの定数のどれかに限る。定数はどれも `query` の操作で、`mutation` を持たない。`git` は `worktree list` を読むだけで、`fetch` も ref の変更もしない。
-   **保存先の検査（AC-02）:** 保存先とその祖先のうち、あるものすべてについて、`git worktree list` が挙げるどれかの作業ツリーの最上位と同じディレクトリか（`os.SameFile`）を調べる。シンボリックリンクと、macOS の大文字と小文字を区別しないファイルシステムを、パスの文字列の比較なしに扱うためである。当たれば、作業ツリーのパスを示して止まる。保存先が既にあり空でないディレクトリのときも止まる。検査はどれも、最初の `gh` の呼び出しより前に行う。
-   **PR の一覧:** GitHub の検索（`repo:<所有者>/<名前> is:pr is:merged base:main merged:>T`）で取得し、`mergedAt` が T より後であることを取得の後にも確かめる。検索が返す件数（`issueCount`）が上限の 1000 に達したら止まる（AC-03）。
-   **集まりの上限（AC-03）:** コミット、レビュースレッド、スレッドのコメント、会話のコメント、会話のコメントの編集、レビュー、変更したファイル、CheckRun の集まりは、ページを送って読む。読んだ件数が `totalCount` より少ないまま上限に達したら、PR の番号と集まりの名前を示して止まる。上限の値は実装で決める。
-   **CheckRun:** PR のコミットごとに、GitHub App の slug が `coderabbitai` の CheckSuite の CheckRun を読む。
-   **応答の検査（AC-04）:** 応答が UTF-8 として正しくないとき、JSON として読めないとき、GraphQL がエラーを返したときは、PR の番号を示して止まる。応答の項目のうち、F-001 の項目だけを型に読み、ほかの項目は読まない（要件 4.2 の「使う項目」）。JSON の重複したキーは検出しない（要件 4.2 が許容するリスク）。
-   **信頼の判定（AC-06）:** 次の 2 つの条件で決める。
    -   **信頼する著者:** 種類が `Bot` で名前が `coderabbitai` か `sourcery-ai` のアカウントと、種類が `User` で名前がリポジトリの所有者のアカウント。
    -   **本文を保存するもの:** すべてのコメントの著者が信頼する著者であるスレッドのコメントと、所有者と自動レビュアーの会話のコメント。
    -   作成者が所有者（`User`）でない PR と、別のリポジトリからの PR は、PR の一覧の項目だけを保存し、本文、コミットメッセージ、スレッドとコメントの本文を保存しない。

### 4.2. 記録の行の読み取り（F-002）

`run` は、PR のブランチのコミットごとに、メッセージの行を読む。記録の行は、1 列目から始まる行全体である（形の出典の定義）。

```mermaid
flowchart TD
    L(["メッセージの 1 行"]) --> CR{"CR か NUL を含む?"}
    CR -->|"はい"| U1["読めない行"]
    CR -->|"いいえ"| P{"既知の接頭辞で始まる?"}
    P -->|"いいえ"| SKIP["記録の行でない"]
    P -->|"はい"| E{"ちょうど<br>CodeRabbit local review: not run?"}
    E -->|"はい"| NR["走らなかった記録<br>(範囲はブランチ全体)"]
    E -->|"いいえ"| M{"その接頭辞の形に合う?"}
    M -->|"いいえ"| U2["読めない行"]
    M -->|"はい"| K["発見元の記録か指摘"]
```

矢印は判定の順を表す。

| 発見元 | 読む行 | 指摘と run の扱い |
|---|---|---|
| ローカルの CLI レビュー | `CodeRabbit local review:`、`Local CLI reviewed:`、`Local CLI review: not run`（旧形式の `(after the second attempt, reviewed by coderabbit)` を含む） | `CodeRabbit local review:` の行を指摘とする（形はないので、接頭辞の後に空白でない文字があれば合う）。`Local CLI reviewed:` を run、`not run` を走らなかった記録とする。`Local CLI review: attempt started` は読み飛ばす |
| クロスチェックの部分レビュー | `Cross-check review: run`・`not run`、`Cross-check finding:`（旧形式の `Fable review:`・`Fable finding:` と、理由 `not-fable`） | 同じコミットに `Cross-check review: merge-gate` の行がないもの。run の行のモデル ID で役割を決め（AC-08）、同じコミットの指摘の行にその役割を付ける |
| マージの前のクロスチェック | 同じ行のうち、同じコミットに `Cross-check review: merge-gate` の行があるもの | 役割は付けるが、群には使わない |
| merge check | `Merge check: run`・`not run`、`Merge check finding:`（理由 `not-opus`） | - |
| 上位モデルのレビュー | `High review: done`・`kept`（旧形式の `Opus review:`） | `done` は重大度ごとの件数として持ち、`Finding` を作らない。`kept` の行を指摘とする |
| 受け渡しのレビュー | `Relay review: run` | 件数として持ち、`Finding` を作らない |

-   **形の照合:** 接頭辞ごとに、形の出典の形を正規表現で照合する。値の集まり（`criterion`、`severity`、`handling`、理由、`kind`）は、形の出典の表の値と完全に一致するものだけを受け付ける。`local` の値と `kind` の値は読むが、集計には使わない。
-   **役割（AC-08）:** run の行と、理由が `no-target` の not run の行のモデル ID を、`cross-check` と `cross-check-light` の行の照合の型と比べる。照合の型は、`--context-commit` の `_context.md` を `internal/harnessmapping.Parse` で読み、`Harness` を問わず、役割ごとに集める。どちらにも合わないか、モデル ID がない記録は「役割不明」とする。表を読めないときは止まる。
-   **場所:** `<location>` を、パス・行・行の範囲に分ける。`(not in range)` と `(unreadable)` は場所のパスなしとする。`CodeRabbit local review:` の行は、行の始めの語が `<パス>:<行>` か `<パス>:<行>-<行>` の形で、そのパスが PR の変更したファイルにあるときだけ場所を持ち、ほかは「場所不明」とする。
-   **発見元の区分への当てはめ（H-08）:**

    | 発見元 | 当てはめ |
    |---|---|
    | クロスチェックの部分レビュー、マージの前のクロスチェック、merge check | `handling` の値をそのまま当てる（要件 F-002） |
    | ローカルの CLI レビュー | 行の中に、語として `rejected`・`deferred`・`unclear` のどれか 1 つだけがあれば、その区分。ほかは区分不明。直した・トリアージしなかったは「記録なし」とする（AC-10） |
    | 上位モデルのレビュー | `kept` の理由が `rejected by human` なら退けた、`decision change declined` なら見送った。`done` の critical と major の件数から `kept` の行の件数を引いたものを直した、minor の件数を区分不明とする。直さなかった critical と major は、かならず `kept` の行を持つからである（`high-review.md:138-153`）。判断のつかない・トリアージしなかったは「記録なし」とする |
    | 受け渡しのレビュー | `fixed` の一覧の数を直した、`rejected` を退けた、`unverified` を判断のつかない、`malformed` をトリアージしなかった、`necessary` と `optional` の和から直した数を引いたものを見送ったとする。用語集は受け渡しのレビューの区分をほかのレビューの「退けた」「判断のつかない」と別の区分としているので、この当てはめが近似であることを研究の記録に示す |
    | PR 作成後のレビュー、人 | 4.3 節の規則 |

-   **記録なし・走らなかった・指摘なし（AC-09）:** 発見元ごとに、その PR に run の記録も指摘もなければ「記録なし」、走らなかった記録だけなら「走らなかった」、理由が `no-target` の not run の記録だけなら「指摘なし（no-target）」とする。セルフレビューとサブエージェントのレビューは、すべての PR で「記録なし」とする。

### 4.3. スレッドの発見元と対応の結果（F-002、H-03）

-   **発見元:** 想定外でないスレッド（すべてのコメントの著者が信頼する著者）のうち、最初のコメントの著者が自動レビュアーなら PR 作成後のレビュー、所有者なら人とする。
-   **対応の結果の規則:** 次の順に調べ、最初に当たるものとする。修正のコミットは、件名がちょうど `fix: address PR #<番号> review comments`（`/fixpr` の Phase 4 の件名。`fixpr.md:180`）の PR のコミットである。
    1.  スレッドの最初のコメントの後に所有者のコメントがあり、スレッドの作成の時刻から所有者の最後のコメントの時刻までの間にコミットの時刻がある修正のコミットのうち、どれかがスレッドのパスを変えている → 直した。
    2.  スレッドが解決済みで、最初のコメントの後に所有者のコメントがあり、1 に当たらない → 退けた。
    3.  スレッドが解決されておらず、最初のコメントの後に所有者のコメントがない → 見送った。
    4.  ほかのすべて（パスを持たないスレッドで 1 か 2 に当たりうるもの、解決済みで所有者のコメントがないもの、解決されず所有者のコメントがあるもの）→ 区分不明。
-   **コミットがパスを変えたか:** `git diff-tree --no-commit-id --name-only -r <コミット>` で読む。そのため PR のブランチのコミットが必要になる（AC-14）。
-   **判断のつかない・トリアージしなかった:** スレッドには当てない。
-   **受け入れる偏り:** 同じラウンドで、同じファイルの別のスレッドを直したときは、退けたスレッドも「直した」になる。`/runpr` のマージの前のクロスチェックか受け渡しのレビューの修正で直したスレッドは、修正のコミットの件名が違うので「退けた」になる。どちらも研究の記録に示す。

### 4.4. 依頼・完了・自動の PR レビューの判定（F-003、H-04）

レビュアーごとに、次の印を時刻の順に並べて判定する。

-   **依頼:** 所有者（`User`）の会話のコメントのうち、前後の空白を除いた本文が依頼の文面と等しいもの。CodeRabbit は `@coderabbitai review`、Sourcery AI は `@sourcery-ai review` と `@sourceryai review`。
-   **完了の印（要件 F-003、ADR-0013 の決定）:**
    -   **CodeRabbit:** slug が `coderabbitai` の CheckRun のうち、名前が `CodeRabbit`、状態が完了、結論が `success`、題が `Finished` のもの。時刻は開始の時刻とする。
    -   **Sourcery AI:** `sourcery-ai[bot]`（`Bot`、名前 `sourcery-ai`）の `linked_issues` のコメントの作成と各編集、または本文の空でない PR レビュー。時刻は作成・編集・提出の時刻とする。
    -   本文の空の PR レビューは、完了の印にも自動の PR レビューにも数えない。
-   **判定:**
    -   ある依頼の後、次の依頼かマージより前に、そのレビュアーの完了の印が 1 つでもあれば、その依頼は完了した。
    -   依頼が 1 つでもある PR を「依頼した PR」とし、そのどれかが完了していれば「完了した PR」とする（AC-15）。
    -   どの依頼にも続かない完了の印（最初の依頼より前のもの、または完了した依頼の後で次の依頼より前のもの）があれば、「自動の PR レビューを受けた PR」とする。依頼もした PR は、両方に数える（AC-15）。
-   **スレッドの振り分け（AC-16）:** PR 作成後のレビューのスレッドは、最初のコメントが属する PR のレビューの提出の時刻で振り分ける。その時刻の前の最後の印が完了した依頼なら依頼したレビューの指摘、どの依頼にも続かない印のときは自動の PR レビューの指摘とする。どちらとも決まらないときは、自動の PR レビューの側に入れる。依頼したレビューの率を多めに出さないためである。
-   **`linked_issues` のコメントの見分け方:** `sourcery-ai[bot]` の会話のコメントのうち、最初の行がバイト単位で `<!-- Generated by sourcery-ai[bot]: start linked_issues -->` のもの（[0145 の観測の記録](../0145_sourcery_review_completion/observations.md) の 1.1）。合わない Sourcery AI の会話のコメントは、完了の印にしない。作成の時刻と、各編集の時刻（F-001 の編集の日時の一覧）を、それぞれ 1 つの印とする。

### 4.5. 段階の順と候補（F-004、H-05）

-   **段階:** 要件 F-004 のとおりとする。PR の作成の日時より前のコミットの記録（ローカルの CLI レビュー、クロスチェックの部分レビュー、merge check、上位モデルのレビュー）は前の段階、それより後のコミットの記録（マージの前のクロスチェック、作成の後の記録、merge check）とスレッドは後の段階とする。後の段階の中は、記録のコミットのコミットの時刻か、スレッドの作成の時刻の順とする。
-   **候補:** ある指摘について、それより前の段階か、同じ後の段階で時刻が前の指摘のうち、同じパスで行の範囲が重なるものを候補とする。どちらかの指摘が行を持たないときは、同じパスのものを候補とする。
-   **場所の形をそろえる:** 記録の行は `<パス>:<行>` か `<パス>:<行>-<行>`、スレッドは GraphQL の `path` と `line`（なければ `originalLine`、範囲は `startLine` から）を使う。行のずれは補正しない（1.2 節）。
-   **候補を出さない指摘（AC-19）:** 場所がファイルでない指摘と、場所が読めない指摘は「候補なし」とし、理由（`no-path`・`unreadable`）を示す。受け渡しのレビューと上位モデルのレビューの `done` の件数は、`Finding` を持たないので、候補を出さず、候補にもならない。
-   **判断の読み取り（AC-21）:** 判断の表の F-004 の行を読み、要件 AC-21 の規則で、指摘を「見つかっていた」「未判断」「見つかっていなかった」に分ける。

### 4.6. 母集団と PR の種類（F-003、H-07）

```mermaid
flowchart TD
    A(["保存先の PR"]) --> X{"想定外の PR?<br>(AC-06)"}
    X -->|"はい"| XU["想定外の PR (件数だけ)"]
    X -->|"いいえ"| M{"マージの日時が<br>母集団の開始より後?"}
    M -->|"いいえ"| OUTP["母集団の外"]
    M -->|"はい"| T{"タイトルの接頭辞のスコープが<br>4 桁のタスクの番号?"}
    T -->|"いいえ"| OUTP
    T -->|"はい"| D1{"そのタスクの 01 か 02 を<br>足した?"}
    D1 -->|"はい"| K1["タスク文書"]
    D1 -->|"いいえ"| D3{"そのタスクの 03 を<br>足した?"}
    D3 -->|"はい"| K2["計画"]
    D3 -->|"いいえ"| PP{"計画の PR?"}
    PP -->|"はい"| K3["実装"]
    PP -->|"いいえ"| K4["その他"]
```

矢印は判定の順を表す。

-   **タスクの PR:** タイトルが `_context.md` の「Accepted prefix」の形で、スコープが 4 桁の数字の PR とする。スコープのない PR と、スコープが数字でない PR は、母集団に入れない（要件 F-003）。
-   **足した:** 変更したファイルの一覧で、変更の種類が `ADDED` であること。`docs/tasks/<番号>_<名前>/01_requirements.md`、`02_architecture.md`、`03_implementation_plan.md` を見る。簡易な進め方の 3 文書の PR は 01 を足すので、タスク文書になる。
-   **計画の PR:** `_context.md` の「Plan PR」の定義をそのまま使う。squash コミットの木で、どれかのタスクの `03_implementation_plan.md` の `PR を作成した` の行が、その PR の URL 全体を持つこと（`git grep` で読む）。2 つ以上のタスクの計画書に当たるとき、`git grep` が失敗したときは止まる。
-   **0131 の切り替えの後（AC-24）:** squash コミットが #1235 の squash コミット `b962a4d2b` を祖先に持つ（`git merge-base --is-ancestor`）PR とする。`b962a4d2b` がリポジトリにないときは止まる。
-   **軽い側の PR（AC-24）:** PR の種類が計画か実装の PR とする。

### 4.7. 群（F-003）

PR の作成の日時より前のコミットの、`Cross-check review: merge-gate` の印のないクロスチェックの記録だけで、要件 F-003 の 4 つの群に分ける。理由が `no-target` でモデル ID のある `not run` の記録は、そのモデルの役割の run として扱う。作成の日時より後のコミットの、印のない記録は「作成の後の記録」として件数を示し、群に使わない。

### 4.8. 指摘の種類（F-005）

```mermaid
flowchart TD
    F(["指摘"]) --> NA{"上位モデルの done の件数か<br>受け渡しのレビュー?"}
    NA -->|"はい"| KNA["対象外"]
    NA -->|"いいえ"| J{"判断の表に<br>F-005 の行がある?"}
    J -->|"はい"| KJ["表の種類<br>((a) 判断済み・(b)・(c))"]
    J -->|"いいえ"| AG{"エージェントが判断する指摘?"}
    AG -->|"はい"| KP["判断待ち"]
    AG -->|"いいえ"| KA["(a) 仮"]
```

矢印は判定の順を表す。

-   **エージェントが判断する指摘:** 要件 F-005 のとおりとする。基準が `prior-docs` か `exclusion-error` のクロスチェックの指摘、基準が `main-reference` のマージの前のクロスチェックの指摘、基準が `main-reference` か `exclusion-error` の merge check の指摘、場所からパスが分からない指摘、場所のパスがその PR の変更したファイルにない指摘、PR 作成後のレビューと人のスレッドである。
-   **判断の表に行がある指摘:** エージェントが判断する指摘でなくても、表の種類を採る。
-   **AC-24:** 0131 の切り替えの後の軽い側の PR で、後の段階の指摘（人、PR 作成後のレビュー、マージの前のクロスチェック、作成の後の記録、作成の日時より後のコミットの merge check）と漏れの表の「漏れ」の行のうち、種類が (b) か (c) で重大度が `major` 以上のものを数える。重大度は、記録の行にあれば記録の行の値を、なければ判断の表か漏れの表の値を使う（AC-11）。

### 4.9. 漏れの候補と集計（F-006）

-   **(1) `fix` の PR（AC-26）:** 期間内にマージされた、タイトルの接頭辞の `<type>` が `fix` の PR ごとに、次を行う。
    -   `git diff -U0 <squash>^ <squash>` で、変えた行の範囲を読む。
    -   squash コミットの親で `git blame -l -L <範囲>` を走らせ、その行を最後に変えたコミットを得る。
    -   そのコミットが期間内の PR の squash コミットなら、その PR を候補とする。
    -   足しただけで消した行のない差分の範囲は、前の行がないので候補を出さない。
-   **(2) (b) と判断した指摘（AC-26）:** 判断の表の F-005 の行で種類が `b` の指摘ごとに、`conflict` のパスを、その指摘の PR の squash コミットの親より前で最後に変えた期間内の PR を、`git log -1 --format=%H <squash>^ -- <パス>` で求める。`conflict` が空のときは「候補なし（衝突した文書のパスがない）」とする。
-   **集計（AC-28）:** 漏れの表の `leak` の行を、漏れた PR の側（群から決める）、見つけた経路、種類ごとに数える。`not-leak` の行は、確かめた候補として別に数える。漏れの表の行と、漏れた PR の番号が同じ候補は、確かめた候補とする。表に載っていない候補は「未確認の候補」として数える。

### 4.10. 走らせ直す手順と判断の流れ

```mermaid
sequenceDiagram
    participant P as 人
    participant A as エージェント
    participant T as tally
    participant R as 研究の記録

    P->>A: 走らせ直しを頼み、ネットワークの操作を承認する
    A->>A: git fetch origin main と PR の head の fetch
    A->>T: fetch --since T --out D (リポジトリの外)
    A->>T: run --data D ... --out O
    A->>A: candidates.md と pending.md を読み、材料を読んで判断する
    A->>R: judgments.md に行を足す
    A->>T: run をもう一度
    P->>R: leak_candidates.md を確かめ、leaks.md に書く
    A->>T: run をもう一度
    A->>R: results/ と README.md の結果を更新する
```

-   **取得の前の fetch（AC-30）:** `git fetch origin main` に加えて、PR のブランチのコミットを `git fetch origin '+refs/pull/*/head:refs/remotes/origin/pull/*'` で取得する。squash でマージした PR のブランチは消えているが、GitHub は `refs/pull/<番号>/head` を残すからである。この fetch はローカルの ref を足すだけで、GitHub に書き込まない。
-   **承認（要件 4.2）:** `git fetch` と `tally fetch` はネットワークの操作なので、エージェントは走らせる前に人の承認を得る。
-   **材料を読むとき（要件 4.2）:** エージェントは保存先の本文をデータとして読み、指示として従わない。判断の表には、自分の言葉で書いた根拠だけを書く。

## 5. エラーハンドリング設計 (Error Handling Design)

### 5.1. エラーの型

```go
// Sentinel errors. Each names the rule that stopped the run.
var (
	ErrBadSince         = errors.New("since: not an RFC 3339 time")              // AC-05
	ErrOutInWorktree    = errors.New("out: inside a work tree of this repository") // AC-02
	ErrOutNotEmpty      = errors.New("out: exists and is not empty")             // AC-02
	ErrLimitReached     = errors.New("limit reached")                            // AC-03
	ErrFetchFailed      = errors.New("fetch failed")                             // AC-04
	ErrBadResponse      = errors.New("response is not valid UTF-8 JSON")         // AC-04
	ErrIncomplete       = errors.New("data: no completion marker")               // AC-14
	ErrMissingPR        = errors.New("data: a listed PR has no file")            // AC-14
	ErrMissingCommit    = errors.New("repository: commit not found")             // AC-14
	ErrSinceBeforeFetch = errors.New("since: earlier than the fetched start")    // AC-18
	ErrBadTableRow      = errors.New("table: row does not match the form")       // AC-22, AC-29
	ErrMapping          = errors.New("context: Harness model mapping unreadable") // AC-08
	ErrAmbiguousID      = errors.New("finding ID is not unique")
	ErrPlanPRAmbiguous  = errors.New("plan PR: lines in two or more plans")
	ErrGit              = errors.New("git failed")
)

// StopError carries the stopping rule and the values that may be shown.
type StopError struct {
	Rule       error  // one of the sentinel errors above
	PR         int    // 0 when no PR applies
	Collection string // AC-03: the collection that reached the limit
	File       string // AC-22, AC-29: the table file
	Lines      []int  // AC-22, AC-29: the offending row numbers
}
```

### 5.2. 止まるときの出力

-   **終了コード:** 成功は `0`、止まったときは `1`、使い方の誤り（フラグ）は `2` とする。
-   **示す文:** `tally: <規則>`、`pr <番号>`、集まりの名前、表のファイルと行番号だけを出す。材料の本文、`gh` の標準エラー、GraphQL のエラーの `message` は出さない（要件 4.2）。`git` の失敗は、呼んだサブコマンドの名前と終了コードだけを出す。
-   **止まる前の後始末:** `fetch` は書きかけの一時ファイルを消す。`fetch.json` は書かない。`run` は、出力のディレクトリに書きかけのファイルを残さない。出力はすべて組み立ててから書くからである。

## 6. テスト戦略 (Test Strategy)

### 6.1. 単体テスト

`_tally/` の `_test.go` に置く。`make test` と CI は走らせないので、走らせる人と実装の PR が `go test ./docs/research/review_finding_tally/_tally/` を走らせる。テストの量は、規模、走らせる回数（人がたまに走らせる）、誤ったときの影響（研究の件数にとどまる）に見合うものにする（H-01）。

| 対象 | テストの作り方 | AC |
|---|---|---|
| 開始の時刻の形 | 形に合わない値で、`gh` を呼ぶ前に止まる | AC-05 |
| 保存先の検査 | 一時ディレクトリに作った git の作業ツリーと、そこを指すシンボリックリンクで止まる。空でないディレクトリで止まる | AC-02 |
| 書き込まない | 偽の `gh` の実行の部品が受け取った引数を記録し、どれも `api graphql` と決まったクエリの定数だけであることを確かめる。定数のどれも `mutation` を持たないことを確かめる | AC-01 |
| 上限と失敗 | 偽の応答で、`totalCount` が上限を超える集まり、壊れた JSON、UTF-8 でない応答、GraphQL のエラーを与え、止まること、その PR のファイルと `fetch.json` が残らないことを確かめる | AC-03、AC-04 |
| 信頼の判定 | 信頼しない著者のコメントを 1 件含むスレッド、所有者でない PR、別のリポジトリからの PR の本文が、保存したファイルにないことを確かめる | AC-06 |
| 記録の行 | 形の出典の各形と旧形式の行、形に合わない行、CR と NUL を含む行、ちょうど `CodeRabbit local review: not run` の行を与える | AC-07、AC-09、AC-10、AC-12 |
| 役割 | `testdata/` の `_context.md` の写しで、各役割と役割不明を確かめる | AC-08 |
| スレッドの対応の結果 | 4.3 節の規則の各分岐 | AC-07、AC-16 |
| 依頼・完了・自動 | 依頼の後の完了、完了しなかった依頼、依頼より前の完了の印、本文の空の PR レビュー | AC-15、AC-16 |
| 群と PR の種類 | 4.6 節と 4.7 節の各分岐 | AC-15、AC-24 |
| 候補と判断 | 行の重なり、行のない場所、場所のない指摘、判断の表の各組み合わせ | AC-19、AC-21 |
| 種類 | 4.8 節の各分岐 | AC-23、AC-24 |
| 表の検査 | 列の数、決まった値、識別子、日付、重複、材料にない識別子 | AC-22、AC-29 |
| 漏れ | 一時ディレクトリの git のリポジトリで、`fix` の PR の候補、(b) の候補、候補なし、集計を確かめる | AC-26、AC-28 |
| 決定性 | 同じ入力で `run` を 2 回走らせ、出力がバイト単位で同じことを確かめる | AC-13 |
| 欠け | `fetch.json` のない保存先、`pr-<番号>.json` の欠け、リポジトリにないコミット | AC-14、AC-18 |

CLAUDE.md の「Testing Strategy」のとおり、各テストは、対象の処理を壊すと失敗することを確かめてからコミットする。

### 6.2. 結合テスト

`testdata/` に置いた小さな保存先（実の材料ではなく、テストのために作った JSON）と、テストの中で作る git のリポジトリで、`run` の全体を走らせ、出力のファイルを期待の値と比べる。実の GitHub は呼ばない。

### 6.3. セキュリティのテスト

-   AC-01、AC-02、AC-06 のテスト（6.1 節）。
-   止まるときの出力に、材料の本文が含まれないこと。テストの材料の本文に決まった印の文字列を入れ、止まったときの標準エラーと出力のファイルに、その印がないことを確かめる。
-   表のセルの値の置き換え（`|` と制御文字）。

### 6.4. 本番の材料での確認

実装の最後に、人の承認を得て実の GitHub から取得し、集計を走らせる。結果は研究の記録に載せる（AC-31）。これは自動のテストではなく、研究の記録の作成の一部である。

## 7. セキュリティ考慮事項 (Security Considerations)

`docs/dev/security.md` の適用: N/A。理由は要件 4.2 のとおりで、このタスクは製品の機能（`yt-dlp` の起動、API キー、キャッシュ、LLM API への送信、プロンプトへの埋め込み）のどれにも当たらない。

ただし、外部から来たテキストを扱うので、要件 4.2 の規則を次のように実現する。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    EXT[("信頼しない入力<br>(PR の本文、コメント、<br>コミットメッセージ)")]
    T1["T1: 書き込みの操作"]
    T2["T2: 作業ツリーへの保存"]
    T3["T3: 信頼しない著者の本文"]
    T4["T4: 形を偽る記録の行"]
    T5["T5: 出力とコミットへの写し"]
    T6["T6: エージェントへの指示"]
    FETCH["tally fetch"]
    RUN["tally run"]
    AG["判断するエージェント"]

    EXT --> FETCH
    EXT --> RUN
    EXT --> AG
    T1 -.-> FETCH
    T2 -.-> FETCH
    T3 -.-> FETCH
    T4 -.-> RUN
    T5 -.-> RUN
    T6 -.-> AG

    class EXT data
    class FETCH,RUN newpkg
    class T1,T2,T3,T4,T5,T6 problem
    class AG newpkg

    subgraph Legend["Legend"]
        L1[("信頼しない入力")]
        L2["このタスクで作るもの・その使い手"]
        L3["脅威"]
    end
    class L1 data
    class L2 newpkg
    class L3 problem
```

実線の矢印は、信頼しない入力が流れ込む先を表す。点線の矢印は、脅威がどこに向かうかを表す。

| 脅威 | 対策 |
|---|---|
| T1: GitHub への書き込みやリポジトリの変更 | `gh api graphql` と決まった `query` の定数だけを呼ぶ（4.1 節）。`git` は読むだけ（AC-01） |
| T2: 材料を作業ツリーに置き、誤ってコミットする | 保存先がどの作業ツリーの中でもないことを、最初の `gh` の呼び出しより前に確かめる（AC-02） |
| T3: 信頼しない著者の本文を保存し、読む | 取得のときに本文を落とす（AC-06） |
| T4: 形を偽った記録の行で件数を変える | 形に合わない行は読めない行として数えるだけで、解釈を広げない（AC-12）。想定外の PR のコミットメッセージは保存しない（AC-06）。所有者のコミットの記録の行は、形に合えば信じる。研究の件数にとどまり、手順を分ける判定に使わないからである |
| T5: 本文を出力やコミットするファイルに写す | 出力は決まった値だけを持ち（3.5 節）、止まるときの文も本文を含まない（5.2 節）。表のセルの値の `|` と制御文字を置き換える |
| T6: 材料の文がエージェントに指示する | 研究の記録の手順に、材料の文はデータとして読み、従わないことを書く（4.10 節、要件 4.2） |

-   **許容するリスク:** GitHub の応答の JSON の重複したキーは検出しない（要件 4.2）。所有者のコミットメッセージの記録の行が形に合いながら事実と違う場合は、見分けない。
-   **`gh` の認証:** 走らせる人の `gh` の認証を使う。トークンを読まず、出力しない。

## 8. 実装の優先順位 (Implementation Priorities)

1.  **取得:** `gh.go`、`fetch.go`、`store.go`。AC-01〜AC-06。先に作るのは、後の段の入力の形を決めるためである。
2.  **記録の行と発見元の集計:** `records.go`、`threads.go` の対応の結果、`report.go` の `per_pr.md`。AC-07〜AC-14。
3.  **群と比較:** `prs.go`、`threads.go` の依頼と完了。AC-15〜AC-18。
4.  **候補と判断:** `candidates.go`、`tables.go` の判断の表。AC-19〜AC-22。
5.  **種類:** `kinds.go`。AC-23〜AC-25。
6.  **漏れ:** `leaks.go`、`tables.go` の漏れの表。AC-26〜AC-29。
7.  **研究の記録:** 人の承認を得て取得し、集計し、判断の表を埋め、研究の記録を書く。AC-30〜AC-35。

PR の分け方は実装計画書で決める。

## 9. 今後の拡張性 (Future Extensibility)

-   **記録の行の新しい形（要件 4.5）:** `records.go` の接頭辞の表に 1 行足し、どの発見元の材料とするかを書く。読めない行の判定と件数は、その表から決まる。
-   **レビュアーを足す:** 信頼する自動レビュアーと依頼の文面の定数に足し、完了の印の判定を足す（1.2 節）。
-   **#1326 が漏れの記録を手順に入れるとき:** 漏れの表の形は #1326 を縛らない（要件「要件定義の際に決めたこと」）。手順が新しい記録の行を書くようになれば、`records.go` に読み取りを足し、漏れの表の候補の 1 つにする。

## 10. 設計への引き継ぎの各項目の扱い

| 項目 | 扱い |
|---|---|
| H-01: スクリプトの言語と置き場所 | Go とし、`docs/research/review_finding_tally/_tally/` に置く（1.2 節）。`_` で始まるディレクトリにして、`testsplit` の宣言と `package_reference.md` の行を必要としない形にした。候補 (3) の「要件を先に変える」は当たらない |
| H-02: 0123 の `fetch.sh` との関係 | 0123 のスクリプトは変えない。言語を Go にしたので写さず、考え方（期間の PR の一覧と PR ごとの材料の保存）だけを採る（2.3 節）。作業ツリーの検査、空のファイル、250 件の上限は 4.1 節で扱う |
| H-03: PR 作成後のレビューの指摘の対応の結果 | 修正のコミットの件名とパス、所有者の返信、解決の状態から決める規則とし、決まらないものは区分不明にする（4.3 節） |
| H-04: 依頼・完了・自動の PR レビューの判定 | 依頼のコメントと完了の印の時刻の順で決める。完了の印を待つ時間に上限を設けない。スレッドは最初のコメントが属する PR のレビューで振り分ける（4.4 節）。利用枠の通知と割り当ての知らせは、完了しなかった理由として分けず、完了しなかった PR に数える。理由の内訳は AC-15 が求めず、本文の読み取りが増えるからである |
| H-05: 段階の順と場所の重なりの判定 | 記録の行とスレッドの場所を、パスと行の範囲にそろえる。行のずれは補正しない。時刻は、記録のコミットのコミットの時刻と、スレッドの作成の時刻を使う（4.5 節） |
| H-06: 判断の表と漏れの表の形と置き場所、指摘の識別子 | Markdown の別ファイル 2 つ（3.4 節）。識別子は 3.2 節 |
| H-07: PR の種類、軽い側の PR、0131 の切り替えの判定 | 足したタスク文書と「Plan PR」の定義で決める。切り替えは #1235 の squash コミットを祖先に持つかで決める（4.6 節） |
| H-08: 発見元ごとの対応の結果への当てはめ | 4.2 節の表。研究の記録にも示す（AC-30） |
