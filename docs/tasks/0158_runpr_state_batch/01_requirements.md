# 要件定義書：/runpr の状態確認を 1 回の fixprguard 呼び出しにまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-09 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`/runpr` と、直接実行した `/fixpr` が PR の状態を確かめるときのガードツール（`fixprguard`）の呼び出しを、確認 1 回につき 1 回にまとめるための要件を定める。具体的には、次の 3 点を定める。

-   呼び出し側が指定した項目をまとめて読み、項目ごとの結果を 1 つの JSON で返すサブコマンド（以下、複合サブコマンド）を `fixprguard` に足す。
-   複合サブコマンドの項目ごとの結果と保証は、今の単独のサブコマンドと同じにする。
-   `runpr.md` と `fixpr.md` の状態確認の呼び出しを、複合サブコマンドに切り替える。

対応 issue: [#1380](https://github.com/isseis/yt2column/issues/1380)（親 issue: [#1379](https://github.com/isseis/yt2column/issues/1379)。関連: [#1378](https://github.com/isseis/yt2column/issues/1378)・[#1381](https://github.com/isseis/yt2column/issues/1381)・[#1384](https://github.com/isseis/yt2column/issues/1384)）

**背景:**

親 issue #1379 は、過去 9 回の `/runpr` のトランスクリプトを集計した。所要時間の大半はモデルの往復の積み重ねで、往復の 79% はツールを 1 つだけ呼ぶ往復だった。その原因の 1 つが、`fixprguard` の状態確認を 1 つずつ呼ぶことである（9 回で `mentions` 32 回、`list` 16 回、`ci-checks` 13 回、`review-state` 11 回）。今の呼び出し方には、次の性質がある。

-   **状態確認の呼び出し箇所:** `/runpr` と `/fixpr` は、次の場面で `fixprguard` のサブコマンドを 1 つずつ、別々の往復で呼ぶ。

    | 場面 | 呼ぶサブコマンド | 場所 |
    |---|---|---|
    | ステップ 1（1 回の実行で 1 回） | `head` → `interaction-limits` | `.claude/commands/runpr.md:280`・`:305` |
    | ステップ 3 の PR の読み取り（到着時と、待つ間のポーリングごと） | `mentions`、`review-state`（「PR reviewers」の表の行ごと。今は 2 回） | `.claude/commands/runpr.md:553`・`:562` |
    | ステップ 3 の未解決のスレッドの取得 | `list` | `.claude/commands/runpr.md:649` |
    | ステップ 3 の CI の待機 | `ci-checks`（`--head` に `review-state` でそろった head を渡す） | `.claude/commands/runpr.md:733` |
    | マージゲートの条件の読み直し | `list`、`review-state`（行ごと） | `.claude/commands/runpr.md:755` |
    | ステップ 4 の各質問の直前 | `mentions`、`review-state`（行ごと） | `.claude/commands/runpr.md:930`・`:931` |
    | ステップ 4 の手動の PR レビューの依頼の後の待機 | `review-state`（選んだレビュアー）、`mentions` | `.claude/commands/runpr.md:1576`・`:1577` |
    | 直接実行した `/fixpr` の Phase 0 | `interaction-limits`、`mentions` | `.claude/commands/fixpr.md:423`・`:447` |

-   **終了コードの違い:** `head` と `list` は、止まる結果のとき終了コード `1` と止まった種類の JSON を返す（`cmd/fixprguard/main.go:635-653`・`:767-780`、`docs/dev/guides/fixprguard_guide.md` の 4 章）。`interaction-limits`・`review-state`・`mentions`・`ci-checks` は、読めなかったときを含めてどの状態でも終了コード `0` を返し、状態を `state` に入れる（`cmd/fixprguard/main.go:655-765`）。引数の誤りと `--protocol` の不一致は、どのサブコマンドでも終了コード `2` である。
-   **`head` の止まる結果:** `head` は fork の PR を `cross-repository` で止めるほか、応答が検査に通らないとき（`response-rejected`）と `gh` が失敗したとき（`failed`）にも止まる（`internal/fixprguard/github.go:130-160`）。`list` は、スレッドを読む前に `head` と同じ確認をする（`internal/fixprguard/github.go:469-477`）。
-   **head の一致:** 2 つの `review-state` の `head` が違うとき、`/runpr` は両方を読み直す（`.claude/commands/runpr.md:565-567`）。CI は、そこでそろった `head` を `ci-checks --head` に渡して読み、PR の head がそれと違えば `head-changed` になる（`.claude/commands/runpr.md:729-742`）。
-   **interaction limits を読む回数:** `/runpr` は、1 回の実行で interaction limits を 1 回だけ読む（`.claude/commands/runpr.md:310-311`）。
-   **時間の上限:** `gh` の呼び出しは、それぞれ 2 分の上限の下で走る（`internal/fixprguard/github.go:22-23`）。
-   **保証:** 6 つのサブコマンドは、どれもコメントやレビューの本文、CheckRun の `title` と `details_url` を出力しない。標準エラーに、GitHub から来た値と外部コマンドの引数・標準エラーを書かない（`docs/dev/guides/fixprguard_guide.md` の 4 章・5 章）。
-   **プロトコル番号:** 今の値は `12` である（`internal/fixprguard/types.go:21`）。

**本書の記述範囲:** 本書は、次の事項を定める。

-   複合サブコマンドが読む項目と、その指定のしかた。
-   項目ごとの結果、項目どうしの head の一致、読む順序、終了コード。
-   単独のサブコマンドとプロトコル番号の扱い。
-   `runpr.md` と `fixpr.md` で切り替える呼び出し箇所と、変えないこと。

次の事項は `02_architecture.md` で決める。

-   複合サブコマンドの名前、フラグの形、出力の JSON の形（項目の名前、「読んでいない」と head の一致の表し方）。
-   項目を並べて読むか順に読むか、全体の時間の上限。
-   head の一致に使う head の求め方。
-   各呼び出し箇所で指定する項目の組と、呼び出し箇所を固定しているガードのテストの直し方。

設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1380 で決めたこと:**

-   **状態をまとめて読む複合サブコマンドを設ける:** `head`・`interaction-limits`・`mentions`・`review-state`・`list`・`ci-checks` をまとめて読み、1 つの JSON で返すサブコマンドを `fixprguard` に設ける。
    -   理由: 確認 1 巡にかかる 5〜6 往復を 1 往復にするためである。
-   **項目ごとの出力と保証を変えない:** 各項目の出力の形と安全性の保証（本文を出力しないことなど）は、今の単独のサブコマンドと同じに保つ。
    -   理由: ガードツールが担う守り（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）を、まとめることで弱めないためである。

**要件定義の際に決めたこと（2026-12-09）:**

-   **プロセス:** 完全プロセスをとる。
    -   除外の判断: 除外の対象である。`fixprguard` に手を入れる変更で、開発ツールの信頼境界の変更（`docs/dev/conventions/requirements_process.md` の「Simple Process」の「Excluded changes」、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に当たる。
    -   理由: 除外の対象なので完全プロセスを推奨し、人もそれを選んだ。除外の判断を覆してはいない。
    -   ADR: なし。プロセスの選択はこのタスクの中で閉じるためである。
-   **読む項目は呼び出し側が指定する:** 複合サブコマンドは、6 つの項目のうち呼び出し側が指定したものだけを読む（F-001）。
    -   理由: どの場面でも 1 往復になり、要らない読み取りもしないためである。決まった組を常に読む案では、`mentions` と `review-state` しか要らないステップ 4 でも、権限の照会の予算を使う `list` と `ci-checks` を毎回読むことになる。6 項目を常に読む案では、interaction limits を 1 回の実行で 1 回だけ読む今の決まりを、ポーリングのたびに読む形に変えることになる。
    -   ADR: [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) を更新する（論点 4）。
-   **終了コード:** 項目ごとの結果はすべて出力する。単独なら終了コード `1` になる `head` か `list` の止まる結果があるときだけ終了コード `1` にし、それ以外は `0`、引数の誤りは `2` にする（F-005）。
    -   理由: 項目ごとの「単独のときと同じ保証」を終了コードまで保ち、fork の PR を終了コード `0` のまま見落とす経路を作らないためである。
    -   ADR: なし。ツールの出力の取り決めで、仕様は利用ガイドが持つためである。
-   **切り替える範囲:** `runpr.md` のすべての状態確認の呼び出し箇所と、直接実行した `/fixpr` の Phase 0 を複合サブコマンドに切り替える（F-008）。issue が当面の手当てとして挙げた「`runpr.md` に、互いに独立した呼び出しを 1 回の往復でまとめて呼ぶと書く」案は採らない。
    -   理由: 複合サブコマンドが入れば、当面の手当ては要らなくなるためである。
    -   ADR: [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) を更新する（論点 4）。
-   **head の一致は、違えば知らせるだけにする:** 複合サブコマンドは、項目どうしの head がそろったかどうかを出力に示し、読み直しはしない（F-004）。
    -   理由: 読み直すかどうかは今も呼び出し側が決めており、ツールの中に読み直しの回数の上限を持たせずに済むためである。
    -   ADR: なし。ツールの出力の取り決めで、仕様は利用ガイドが持つためである。
-   **`head` が止まればほかの項目は読まない:** `head` を指定したときは、ほかの項目より先に確かめ、止まる結果ならほかの項目を読まない（F-003）。
    -   理由: `head` が通らなければ PR に対してそれ以上何もしない今の順序（`.claude/commands/runpr.md:284-287`）を保ち、fork の PR に余計な読み取りをしないためである。
    -   ADR: [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) を更新する（論点 4）。
-   **プロトコル番号を上げる:** `fixprguard` のプロトコル番号を `origin/main` の値に 1 を足した値にする（F-007）。
    -   理由: 文書が新しいサブコマンドを呼ぶようになるので、古いツールが `--protocol does not match` の診断で止まり、入れ直しが要ると分かるようにするためである。番号を上げないと、古いツールは「使い方の誤り」とだけ診断する。
    -   ADR: なし。番号を上げる規則は `CLAUDE.md` の「Protocol numbers」が決めているためである。
-   **ADR の判断:** 「`/runpr` と直接実行した `/fixpr` が、守りの状態をどう読むか」を論点 4 として [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) に足し、本書の PR で更新する（F-009）。
    -   理由: 読み方を 1 回の呼び出しに変える決定は、ガードツールと手順書の両方を縛り、後続の #1381・#1384 もこの形を前提にするので、`CLAUDE.md` の「Design decisions (ADR)」の基準で重要な決定に当たる。新しい ADR を作らずに ADR-0015 を更新するのは、ADR-0015 の決定がすでに「`/runpr` は `fixprguard interaction-limits` と `mentions` で確かめる」と、読み方まで書いているためである。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   `/runpr` と、直接実行した `/fixpr` の状態確認を、確認 1 回につき `fixprguard` の 1 回の呼び出しにする。
-   その際、ガードツールが今保証していること（本文を出さないこと、厳格な検査、fork の拒否、止まる条件）を変えない。

### 2.2. スコープ (In Scope)

-   `fixprguard` への複合サブコマンドの追加と、そのプロトコル番号。
-   `runpr.md` と `fixpr.md` の状態確認の呼び出しの切り替え。
-   `fixprguard_guide.md`、`_context.md` の「Guard tool」の行、`runpr.md` の承認の一覧の更新。
-   [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の更新。

### 2.3. スコープ外 (Out of Scope)

-   **`mentions` の読み取りの並列化:** #1378 で扱う。本書は往復の回数を減らすもので、1 回の呼び出しの所要時間を短くすることは求めない（4.1）。
-   **ツール側の待機と、次の 1 手を返すサブコマンド:** それぞれ #1381・#1384 で扱う。複合サブコマンドは状態を読むだけで、待たず、次の 1 手も決めない。
-   **`/runpr` の判断の規則:** 何で止まり、何を待ち、何を何回読み直し、何を示すかは変えない（AC-21）。
-   **interaction limits を読む回数:** 1 回の実行で 1 回だけ読む今の決まりは変えない。
-   **単独のサブコマンドの削除:** 6 つとも残す（F-006）。
-   **ほかのサブコマンド:** `begin`・`reply`・`review-begin` などは、渡す `--protocol` の値のほかは変えない。
-   **`chief` の PR の読み取り:** `chief` の staff のサブコマンドは自分の読み取りを持ち（`internal/chief/staff.go:175`）、本書の対象でない。
-   **`docs/dev/security.md`:** 製品のセキュリティの規則と前提は変えない（4.2）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 指定した項目をまとめて読む

複合サブコマンドは、1 回の起動で、呼び出し側が指定した項目だけを読み、項目ごとの結果を 1 つの JSON にまとめて返す。

**Acceptance Criteria**:
- **AC-01**: 指定できる項目は `head`・`interaction-limits`・`mentions`・`review-state`・`list`・`ci-checks` の 6 種類である。1 回の起動で、指定した項目の結果をすべて含む 1 行の JSON を標準出力に書く。JSON には `protocol` が入る。
- **AC-02**: 指定しない項目は読まない。その項目のための GitHub への呼び出しをしない。
- **AC-03**: 項目ごとに、単独のサブコマンドが要る値（`mentions` の観測済みの Bot と依頼の文面、`review-state` のプロファイル・レビュアー・依頼の文面、`list` のレビュアー、`ci-checks` には期待する head を渡さない）を、単独のサブコマンドと同じ文法と検査で受け付ける。`review-state` は、プロファイルの違うものを複数指定できる。
- **AC-04**: 次の指定は使い方の誤り（終了コード `2`）とし、GitHub を一度も呼ばない：項目が 1 つもない、知らない項目がある、`review-state` 以外の同じ項目が 2 つある、同じプロファイルの `review-state` が 2 つある、項目に要る値が欠けている、単独のサブコマンドなら拒否される値がある、PR 番号がない。PR 番号を省略できないのは、呼び出し側がいつも PR を名指しし、`interaction-limits`・`review-state`・`mentions`・`ci-checks` が単独でも省略を許さないためである。

#### F-002: 項目ごとの結果と保証は単独のサブコマンドと同じ

各項目の結果と、ガードツールの保証は、単独のサブコマンドと変えない。

**Acceptance Criteria**:
- **AC-05**: 各項目の結果は、同じ GitHub の応答に対して単独のサブコマンドが標準出力に書く JSON と、同じ項目と同じ値を持つ。`head` と `list` の止まる結果では、止まった種類とその詳細を持つ。例外は、F-003 で読まなかった項目と、F-004 で `ci-checks` に渡す期待する head だけである。
- **AC-06**: 項目ごとの厳格な検査、件数と大きさの上限、時間の上限、読めない理由と段の分類は、単独のサブコマンドと同じである。1 つの項目が読めなかったことは、ほかの項目の結果を変えない。
- **AC-07**: 出力のどこにも、コメントとレビューの本文、レビューのスレッドの本文、CheckRun の `title` と `details_url` を入れない。標準エラーには、GitHub から来た値、外部コマンドの引数と標準エラーを入れない。
- **AC-08**: 複合サブコマンドは、単独のサブコマンドが読まない外部のテキストの中身を、振る舞いを選ぶために読まない。`CLAUDE.md` の「Declare, don't infer」の `fixprguard` の例外の範囲は変わらない。ただし AC-11 の head は例外で、その受け付ける形は AC-11 が定める。

#### F-003: `head` を先に確かめる

`head` を指定したときは、ほかの項目より先に確かめる。

**Acceptance Criteria**:
- **AC-09**: `head` を指定し、その結果が単独なら終了コード `1` になる止まる結果（`cross-repository`・`response-rejected`・`failed` など）のとき、ほかの項目は読まない。読まなかった項目は、読まなかったことを示して出力する。そのための GitHub への呼び出しもしない。
- **AC-10**: `head` を指定しないとき、ほかの項目の確認は単独のサブコマンドと同じである（`list` は自分で `head` と同じ確認をする）。

#### F-004: 項目どうしの head の一致を示す

`review-state` か `ci-checks` を指定したとき、複合サブコマンドは、それらが同じ PR の head について読んだかどうかを示す。

**Acceptance Criteria**:
- **AC-11**: `review-state` か `ci-checks` を指定したとき、出力は、比べのもとにした PR の head のコミット（40 桁の小文字の 16 進数）と、head の一致の結果を持つ。結果は「そろった」「そろわない」「決められない」の 3 つのどれかである。GitHub から読んだ head が 40 桁の小文字の 16 進数でないときは、直さずに「決められない」とする。
- **AC-12**: `ci-checks` は、比べのもとにした head を期待する head として読む。その扱いは、単独の `ci-checks` に `--head` を渡したときと同じである。比べのもとにした head を求められないときも、`ci-checks` の結果が、出力の示す head でないコミットについて `passed` になることはない。
- **AC-13**: 結果は、指定した `review-state` のうち head を読めたもののどれかの head が比べのもとと違うか、`ci-checks` が `head-changed` のとき「そろわない」になる。比べのもとにした head を求められないか、指定した `review-state` も `ci-checks` も head を読めなかったとき「決められない」になる。それ以外は「そろった」である。複合サブコマンドは、どの結果でも読み直さない。
- **AC-14**: head を持たない項目（`interaction-limits`・`mentions`・`list`）は、head の一致の比べに入れない。`review-state` も `ci-checks` も指定しないとき、出力は head の一致の結果を持たない。

#### F-005: 終了コード

複合サブコマンドの終了コードは、項目の結果から決まる。

**Acceptance Criteria**:
- **AC-15**: 終了コードは次のとおりである。止まる結果の有無にかかわらず、項目ごとの結果はすべて出力する。

    | 終了コード | 条件 |
    |---|---|
    | `0` | 指定した項目をすべて読み、`head` と `list` のどちらにも止まる結果がない（ほかの項目が `unreadable` などでも `0`） |
    | `1` | `head` か `list` に、単独なら終了コード `1` になる止まる結果がある（AC-09 でほかの項目を読まなかったときを含む） |
    | `2` | AC-04 の使い方の誤り、`--protocol` の不一致、`GH_REPO` か `GH_HOST` が設定されているとき（単独のサブコマンドと同じ） |

- **AC-16**: 終了コード `1` のとき、標準エラーに 1 行の診断を書き、止まる結果を出した項目の種類を示す。AC-07 のとおり、GitHub から来た値は含めない。

#### F-006: 単独のサブコマンドを残す

**Acceptance Criteria**:
- **AC-17**: `head`・`interaction-limits`・`mentions`・`review-state`・`list`・`ci-checks` は単独のサブコマンドとして残る。プロトコル番号の値のほかは、引数・出力・終了コードを変えない。理由は、利用ガイドが拒否の理由を調べるために各サブコマンドを単独で実行できるとしているためである（`docs/dev/guides/fixprguard_guide.md` の 5 章の冒頭）。

#### F-007: プロトコル番号

**Acceptance Criteria**:
- **AC-18**: `fixprguard` のプロトコル番号は、実装の時点の `origin/main` の値に 1 を足した値である。`fixprguard` を呼ぶすべての文書の `--protocol` も同じ値を渡す。前の番号のツールに新しい文書の `--protocol` を渡すと、`--protocol does not match` の診断を出して終了コード `2` で止まる。

#### F-008: 呼び出し箇所を切り替える

`runpr.md` と `fixpr.md` の状態確認の呼び出しを、複合サブコマンドに切り替える。判断の規則は変えない。

**Acceptance Criteria**:
- **AC-19**: `runpr.md` の次の各場面で、確認 1 回あたりの `fixprguard` の呼び出しは 1 回である。
    -   ステップ 1 の `head` と `interaction-limits` の確認。`gh pr checkout` の前に行い、`head` が止まれば今と同じく PR に対してそれ以上何もしない。
    -   ステップ 3 の PR の読み取り（到着時と、待つ間のポーリングの 1 回ごと）。
    -   ステップ 3 で待つものがないとき、到着から CI の最初の結果を得るまで。CI が `pending` のときのポーリングは、ポーリング 1 回ごとに 1 回である。
    -   マージゲートの条件の読み直し。
    -   ステップ 4 の各質問の直前の読み直し。
    -   ステップ 4 の手動の PR レビューの依頼の後のポーリングの 1 回ごと。
- **AC-20**: 直接実行した `/fixpr` の Phase 0 は、interaction limits とメンションを 1 回の `fixprguard` の呼び出しで確かめる。止まる結果と、止まったときにしないこと（`begin` を呼ばない、スレッドを読まない、など）は今と同じである。
- **AC-21**: `runpr.md` と `fixpr.md` の差分は、次の変更に限る。
    -   状態確認のサブコマンドの呼び出しを、複合サブコマンドの呼び出しに置き換える変更。
    -   結果を、複合サブコマンドの出力の項目から読むように書き換える変更。
    -   2 つの `review-state` の head の比べと、`ci-checks` に渡す head を、AC-11〜AC-13 の head の一致の結果を読む形に置き換える変更。「そろわない」と「決められない」のときは、今 head が違ったときと同じく読み直す。
    -   複合サブコマンドの終了コード `1` を、`head` か `list` の止まる結果として読む変更。
    -   承認の一覧に、複合サブコマンドを加える変更。
    -   `--protocol` の値の変更。

    止まる条件、待つ条件、読み直しと再試行の間隔と上限、利用者に示す内容は変えない。

#### F-009: 文書と ADR

**Acceptance Criteria**:
- **AC-22**: `docs/dev/guides/fixprguard_guide.md` の 5 章に、複合サブコマンドの節がある。節には、項目と指定のしかた、出力、head の一致の結果、読む順序、終了コード、副作用がある。4 章の共通の約束の表は、複合サブコマンドが受け付けるフラグを含む。
- **AC-23**: `.claude/commands/_context.md` の「Guard tool」の行と、`runpr.md` の「Authorization」の段落は、複合サブコマンドを名指しする。
- **AC-24**: [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) は、「`/runpr` と直接実行した `/fixpr` が、守りの状態をどう読むか」を論点 4 として持ち、その決定は本書の「要件定義の際に決めたこと（2026-12-09）」と合っている。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   往復の回数は AC-19・AC-20 で定める。
-   1 回の呼び出しの所要時間を短くすることは求めない。項目を並べて読むか順に読むかは、設計で決める（[design_handoff.md](design_handoff.md) の H-02）。ただし、各項目の時間の上限は単独のサブコマンドと同じである（AC-06）。

### 4.2. セキュリティ (Security)

-   **`docs/dev/security.md`:** N/A。本書の変更は、`yt-dlp` を呼ばず、API キーとキャッシュを扱わず、LLM API に何も送らず、信頼できないテキストをプロンプトにも記事にも入れない（`_context.md` の「Conditional-guide trigger」に当たらない）。
-   **開発ツールの信頼境界:** 複合サブコマンドは、GitHub の応答（信頼できない入力）を読む。受け付ける形、拒否の理由、上限は、各項目の単独のサブコマンドと同じである（AC-06。`docs/dev/guides/fixprguard_guide.md` の 5 章の各節）。新しい入力は、AC-11 の head だけで、受け付ける形は 40 桁の小文字の 16 進数であり、ほかの形は直さずに「決められない」とする。本文を出さないこと、fork の拒否、止まる条件は、AC-07・AC-09・AC-15・AC-21 で保つ（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   1 つの項目が読めなかったときも、ほかの項目の結果は出力する（AC-06・AC-15）。読み直すかどうかは呼び出し側が今の規則で決める（AC-21）。

### 4.4. 互換性 (Compatibility)

-   プロトコル番号を上げるので、前の番号のツールは新しい文書では動かない（AC-18）。利用者は `main` から `make install-fixprguard` で入れ直す。
-   macOS を優先し、Linux でも今と同じく動くこと。

### 4.5. 保守性 (Maintainability)

-   項目ごとの読み取りと検査は、単独のサブコマンドと同じものを使い、二重に持たない（`CLAUDE.md` の「DRY」）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   エージェントは開発ツールを入れず、build しない（`CLAUDE.md` の「Tool Execution Safety」、`docs/dev/conventions/dev_tools.md` の Rule 5）。
-   プロトコル番号は `CLAUDE.md` の「Protocol numbers」に従う。本書を含むタスク文書には、上げた後の番号を書かず、「`main` の値 + 1」と書く。
-   決定的な判定はテストのある Go の開発ツールに置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。head の一致の判定を複合サブコマンドに置くのは、この方針に沿う。

## 6. 用語集 (Glossary)

-   **複合サブコマンド:** 本書で `fixprguard` に足す、指定した項目をまとめて読むサブコマンド。名前は設計で決める。
-   **項目:** 複合サブコマンドが読む 6 種類の状態（`head`・`interaction-limits`・`mentions`・`review-state`・`list`・`ci-checks`）。それぞれ同じ名前の単独のサブコマンドが読むものと同じである。
-   **止まる結果:** 単独のサブコマンドなら終了コード `1` になる結果。今は `head` と `list` だけが返す（`docs/dev/guides/fixprguard_guide.md` の 4 章の終了コードの表）。
-   **head の一致:** `review-state` と `ci-checks` が同じ PR の head について読んだかどうか（F-004）。
-   **ガードツール・手動の PR レビュー・interaction limits:** `docs/translation_glossary.md` の定義に従う。
