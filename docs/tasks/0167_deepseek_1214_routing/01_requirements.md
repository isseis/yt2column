# 要件定義書：OpenCode の DeepSeek V4.1 Flash の照合を版によらないものにする

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `simple` |
| Created | 2026-12-17 |
| Review date | 2026-12-17 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、chief と staff が OpenCode の pane のモデルを送り先の表と照合するとき、DeepSeek V4.1 Flash の版の番号によらずに合うようにする要件を定める。そのために、送り先の表の OpenCode の行の Model に、版の位置だけを空けた型を書けるようにし、表の値を型に替える。型の文法と照合の実装は `02_architecture.md` で定める。

対応 issue: [#1435](https://github.com/isseis/yt2column/issues/1435)（関連: この不具合で止まった `/staff 1429`）

**背景:**

-   chief と staff は、OpenCode の pane にコマンドを送る前に、pane の状態の行に出ているモデルが送り先の表のモデルと等しいことを確かめる。違うときは送らず、`model_mismatch` で止まる（`docs/dev/chief_architecture.md:748`）。比べ方は、状態の行の最初の ` · ` と最後の ` · ` の間の文字列と、表のセルの全体との完全一致である（`internal/chief/paneinput/paneinput.go:311-313`、`docs/dev/chief_architecture.md:253`）。送り先の表は、`origin/main` の `.claude/commands/_context.md` から読む（`internal/chief/routing.go:314-322`）。
-   DeepSeek V4.1 Flash の新しい版が出て、OpenCode の pane はその版で起動するようになった。状態の行は `Build · DeepSeek V4.1 Flash 1214 OpenCode Go · high` を示す（issue #1435）。
-   送り先の表（`.claude/commands/_context.md` の "Command routing"）の OpenCode の 3 行（`runplan-low`・`runpr`・`fixpr-low`）のモデルは、旧い版の `DeepSeek V4.1 Flash 1017 OpenCode Go` のままである（`.claude/commands/_context.md:189,191,196`。`origin/main` `9fe955ed` で確かめた。以下の行番号も同じ）。"Harness model mapping" の `OpenCode` / `low` の行も同じ値である（同じファイルの 255 行目）。
-   このため `/staff 1429` は、`runpr` のステップで `stop: model_or_effort`、`detail: model_mismatch` によって 2 回止まった（issue #1435）。表を直さないと、OpenCode に送るステップ（`runpr`・`runplan-low`・`fixpr-low`）はどれも送られない。
-   表の値を `1214` の版に書き換えるだけでは、版が変わるたびに同じ止まり方を繰り返す。さらに、`internal/chief` のテスト関数（サブテストを除く）が 31 個失敗する（2026-12-17 に作業ツリーで試し、書き換えは元に戻した）。chief のテストの共通の環境が実物の `_context.md` を `origin/main` の表として渡す一方で（`internal/chief/world_test.go:176`、`internal/chief/staff_world_test.go:207`）、OpenCode の pane の画面は `1017` の版のサンプルだからである。
-   表を型にし、照合を型に合わせた試作でも、`internal/chief` のテスト関数が 10 個失敗した（2026-12-17、試作して元に戻した）。照合ではなく、表のセルの文字そのものをテストの定数 `openCodeModel`（`1017` の版の値、`internal/chief/send_test.go:22`）と比べる箇所があるためである。実物の表の `runpr` の行を `openCodeModel` から組み立てて探す補助 `claudeRunprContext`（`internal/chief/autosend_test.go:208-216`）を使う 8 個と、出力のモデルが `openCodeModel` であることを確かめる 2 個（`internal/chief/detail_test.go:156`、`internal/chief/staff_test.go:371`）である。出力のモデルは表のセルの文字（`Route.ModelText()`、`internal/chief/paneinput/paneinput.go:483-495`）なので、型の文字になる。
-   ADR は、このモデルを「DeepSeek V4.1 Flash」とだけ書き、版の番号を持たない（[ADR-0042](../../dev/adr/0042-implementation-model-tiers.md)・[ADR-0046](../../dev/adr/0046-chief-of-staff.md)）。照合の規則（OpenCode ではモデルが合っていることを確かめてから送る）は ADR-0046 の「送る入力と送り先」にある。

**issue #1435 で決めたこと:**

-   OpenCode の行の effort は `high` のままにする。ADR: なし（表の値で、ADR の決定を変えない）。
-   テストの合成データ、`testdata/` の画面のサンプル、過去のタスク文書・ADR の記述にある旧い値は変えない。これらは、そのときの記録、またはテストの材料だからである。ADR: なし（このタスクの中で閉じる）。
-   新しい版の状態の行の正確な表記を、OpenCode の pane の画面で確かめる。表は状態の行の文字と比べられるので、版の番号のほかの 1 文字の違いでも送れなくなるためである。ADR: なし（このタスクの進め方で、このタスクの中で閉じる）。
-   issue は、4 つの行のモデルを `DeepSeek V4.1 Flash 1214 OpenCode Go` に変えることを求めていた。本書は、人の指示により、版を固定した値の代わりに版の位置を空けた型を書く（下の「要件定義の際に決めたこと」）。

**要件定義の際に決めたこと（2026-12-17）:**

-   **照合を版によらないものにする:** OpenCode のモデルの照合を、版の番号を固定せずに行う。表の値を `1214` の版に替えるだけにする案は選ばなかった。版が変わるたびに表を直すまで送れなくなるためである。人の指示による（issue #1435 の求めを超える。issue の目的の「新しい版の pane に送れること」は満たす）。ADR: [ADR-0046](../../dev/adr/0046-chief-of-staff.md) を更新する（chief の照合の規則を変え、送り先の表の書き方を縛るため）。
-   **照合の形: 版の位置だけを空けた固定の型。** 表の Model のセルに、版の位置を `{version}` と書いた型（例: `DeepSeek V4.1 Flash {version} OpenCode Go`）を書けるようにする。`{version}` の位置は、数字だけの語 1 つに合うか、語がないことに合う。ほかの語は、これまでどおり完全に一致しなければならない。セルに正規表現を書く案と、型の固定部分で始まるかどうか（前方の一致）で見る案は選ばなかった。正規表現は表の書き誤りで照合が緩みすぎるおそれがあり、前方の一致は `OpenCode` の後（`Go` など）を見ないので最も緩いためである。記号は、`<version>` と `*` の案から `{version}` を選んだ。`*` は staff の行の末尾の `*`（前方の一致）と意味が違って紛らわしいためである。人は推奨どおりに選んだ。ADR: ADR-0046 を更新する（同上）。
-   **ハーネスのモデルの対応表の行は、版を書かない名前にする:** `OpenCode` / `low` の行の Model は `DeepSeek V4.1 Flash OpenCode Go` とする。この行は chief の照合に使われず、版を書かなければ次の版で書き換えなくて済むためである。人は推奨どおりに選んだ。ADR: なし（表の値で、このタスクの中で閉じる）。
-   **プロセス: 簡易プロセス（除外の判断を人が上書きした）。** エージェントは、この変更が chief の送る前の守り（違うモデルの pane には送らない）を緩めるので、開発ツールの信頼の境界の変更に当たり、簡易プロセスから除かれると判断し、完全なプロセスを推奨した。人は、除外の判断を上書きして簡易プロセスを選んだ。人は上書きの理由を述べなかった。ADR: なし（プロセスの選択はこのタスクの中で閉じる）。
-   **除外の判断: 開発ツールの信頼の境界の変更に当たる（人が上書きした）。** `docs/dev/security.md` の規則と前提は変えない。外部の依存（Go のモジュール、拡張の npm のパッケージ、外部の開発ツールやサービス）も、足したり替えたりしない。照合は緩むが、版の位置のほかは完全一致のままで、版の位置に合うのは数字だけの語なので、DeepSeek V4.1 Flash の別の版のほかのモデルには合わない。ADR: なし（同上）。
-   **CLAUDE.md の「Declare, don't infer」に例外の項目を足す:** 新しい照合は、表のセルの `{version}` という語で型を選び、状態の行のモデルが版の位置で数字だけの語か語なしかを見る。どちらも文字列の中身で振る舞いを選ぶので、`CLAUDE.md` の例外の列挙に項目を足す。chief の画面の読み取りの例外が、ほかのファイルは画面の読み取りの返す型だけで振る舞いを選ぶと定める文も、新しい項目を除くように直す。staff の行の `*` を読む `internal/modelpattern` が例外に載っている前例に合わせる。例外に当たらないと記録する案は選ばなかった。人は推奨どおりに選んだ。ADR: なし（`CLAUDE.md` の規則の適用で、ADR ではない）。
-   **chief の案内に一文を足す:** `.claude/commands/chief.md` の `model_mismatch` の案内（人に、示したモデルへ手で切り替えるよう勧める箇所）に、次を足す。期待するモデルが `{version}` を含むときは、その位置に数字の版が入るどのモデルにも合う。案内を変えない案は選ばなかった。人は推奨どおりに選んだ。同じ一文を、同じ案内を持つ `.claude/commands/staff.md` の `model_or_effort` の案内と `docs/dev/guides/chief_guide.md` の「OpenCode のモデルは切り替えない」の項にも足す。`/staff` のセッションは `chief.md` を読まないためである（cross-check の指摘による）。人に尋ねたときの推奨には、入っている chief が古いときに `make install-chief` を勧める文も含めていた。この文は、プロトコル番号を上げる（下の項目）ので足さない。古い chief は、型を読む前に番号の違い（`protocol_mismatch`）で止まり、入れ直しを求める。ADR: なし（案内の文で、このタスクの中で閉じる）。
-   **chief のプロトコル番号を上げる:** `internal/chief/records.go` の `Protocol` を `main` の値 + 1 にし、`.claude/commands/chief.md` と `.claude/commands/staff.md` のすべての `--protocol` と、`docs/dev/guides/chief_guide.md` の値の表を合わせる。`docs/dev/chief_architecture.md` §4.4 と ADR-0046 は、`paneinput` の検証と送るかを決める読み取りを変える PR は番号を上げると定めており、本タスクはその照合を変えるためである。これは既存の規則の当てはめで、人に別に尋ねていない（cross-check の指摘で、上げないとしていた初めの判断を改めた）。ADR: なし（ADR-0046 の既存の決定の当てはめ）。
-   **送り先のモデルを人に示すほかのコマンドの定義は変えない:** `/runpr` の NEXT の行（`.claude/commands/runpr.md:1513-1516`）、`/fixpr` を直接走らせたときの推奨（`.claude/commands/fixpr.md:554-559`）、`/runplan` の始めの案内（`.claude/commands/runplan.md:70`）も、送り先の表の Model のセルをそのまま示すので、型の文字が出る。これらは表の値を写すだけで、型の文法は `_context.md` の **Model** の説明（AC-08）にあるので、変えない。エージェントの判断で、人には尋ねていない（cross-check の指摘による）。ADR: なし（このタスクの中で閉じる）。
-   状態の行の表記は、実装のときにエージェントが OpenCode の pane の画面を読んで確かめる（AC-05）。エージェントは画面を読むだけで、pane には入力しない。人は推奨どおりに選んだ。ADR: なし（このタスクの進め方で、このタスクの中で閉じる）。
-   マージの後に `/staff 1429` が `model_mismatch` で止まらずに `runpr` を送ることは、受け入れ基準にせず、マージの後に人が行う確認として記録する（§2.3）。PR の中では、`origin/main` の表が変わっていないので確かめられないためである。人は推奨どおりに選んだ。ADR: なし（同上）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   chief と staff が、新しい版で起動した OpenCode の pane に、`model_mismatch` で止まらずにコマンドを送れるようにする。
-   次に DeepSeek V4.1 Flash の版が変わったとき、表もテストも直さずに送れるようにする。

### 2.2. スコープ (In Scope)

-   送り先の表の OpenCode の行の Model に、版の位置を空けた型を書けるようにすること（F-001）。
-   `_context.md` の OpenCode の 4 つのモデルの値を、型と版を書かない名前に替えること（F-002）。
-   照合の規則を書く文書と人への案内を、型に合わせること（F-003）。

### 2.3. スコープ外 (Out of Scope)

-   **テストの合成データ、画面のサンプルとその説明、過去のタスク文書・ADR・研究記録にある `1017` の値。** 理由: §1「issue #1435 で決めたこと」のとおり、そのときの記録か、テストの材料だからである。テストの定数 `openCodeModel`（`internal/chief/send_test.go:22`）も、画面のサンプル（`1017` の版の画面）と組で使われるので変えない。
-   **マージの後に `/staff 1429` が `runpr` を送ることの確認。** 理由: §1「要件定義の際に決めたこと」のとおり、PR の中では確かめられない。マージの後に人が `/staff 1429` を動かして確かめる。
-   **effort の照合と、Claude Code の行のモデルの照合。** 理由: 版の番号を持つのは OpenCode の状態の行のモデルだけで、issue も OpenCode の行だけを求めている。
-   **staff の行のパターン（`Verification pattern` の文法、`internal/modelpattern`）。** 理由: Claude Code のモデル ID のパターンで、OpenCode の状態の行とは別の文法である。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 版の位置を空けた型による照合

chief は、送り先の表の OpenCode の行の Model のセルを、版の位置を `{version}` と書いた型として読み、pane の状態の行のモデルと照合する。

**Acceptance Criteria**:
-   **AC-01**: Model のセルが `{version}` をちょうど 1 つの語として含み、ほかに少なくとも 1 つの語を含むとき、chief はそのセルを型として受け入れる。状態の行のモデルは、次のどちらかのときに型に合い、どちらでもなければ合わない。
    -   `{version}` の位置に、ASCII の数字だけからなる語が 1 つあり、ほかの語が型の語と順に完全に一致する（例: 型 `DeepSeek V4.1 Flash {version} OpenCode Go` に、`DeepSeek V4.1 Flash 1214 OpenCode Go` と `DeepSeek V4.1 Flash 1017 OpenCode Go` が合う）。
    -   `{version}` の位置に語がなく、ほかの語が型の語と順に完全に一致する（例: 同じ型に `DeepSeek V4.1 Flash OpenCode Go` が合う）。
    -   どちらの場合も、語は 1 つの空白で区切られる。
-   **AC-02**: 型に合わない例として、次の状態の行のモデルには、chief は送らず、`model_mismatch` で止まる。`{version}` の位置が数字でない語（`DeepSeek V4.1 Flash beta OpenCode Go`）、`{version}` の位置に語が 2 つ（`DeepSeek V4.1 Flash 1214 1 OpenCode Go`）、ほかの語の違い（`DeepSeek V4.1 Pro 1214 OpenCode Go`、`DeepSeek V4.1 Flash 1214 OpenCode`）、語の間の空白の違い（`1214` と `OpenCode` の間に空白が 2 つ）、型の語の並びに足りない文字列（型 `A B {version} B C` に対する `A B C`）。
-   **AC-03**: `{version}` を含まず、AC-04 で拒まれないセルは、これまでどおり状態の行のモデルとの完全一致で照合する。
-   **AC-04**: chief は、次の Model のセルを読めない値として扱い、表を読めないときと同じく何も送らない。`{version}` を 2 つ以上含む、`{version}` だけからなる、`{` か `}` を `{version}` という語のほかの形で含む（例: `{versoin}`、`{version}x`）。

#### F-002: 表の値の差し替え

`.claude/commands/_context.md` の OpenCode の 4 つのモデルの値を、版によらないものにする。

**Acceptance Criteria**:
-   **AC-05**: "Command routing" の表の `runplan-low`・`runpr`・`fixpr-low` の行の Model のセルが `` `DeepSeek V4.1 Flash {version} OpenCode Go` `` である。3 つの行の Agent は `OpenCode`、Effort は `` `high` `` のままである。実装のときに OpenCode の pane の状態の行で読んだモデルの表記が、この型に合う。次のいずれかのときは、表を書き換えずに止め、人に報告する。
    -   読んだ表記が issue の表記（`DeepSeek V4.1 Flash 1214 OpenCode Go`）と違うとき。
    -   読んだ effort が `high` でないとき。
    -   OpenCode の pane が見つからないか、読む pane が 1 つに決まらず、人に尋ねても読む pane が決まらないとき。
    -   読んだ画面で状態の行を見分けられないとき（`02_architecture.md` §3.3）。
-   **AC-06**: "Harness model mapping" の表の `OpenCode` / `low` の行の Model のセルが `` `DeepSeek V4.1 Flash OpenCode Go` `` である。Launch は `` `none` ``、Verification pattern は `` `-` `` のままである。判定のツールは、これまでどおり表全体を正しい形と認める。
-   **AC-07**: 型で書いた表で、`make test` が通る。chief のテストの共通の環境（`internal/chief/world_test.go`・`internal/chief/staff_world_test.go`）は、実物の `_context.md` をそのまま渡す。OpenCode の pane の画面は `1017` の版のサンプルのまま、テストの定数 `openCodeModel` も変えない。表のセルの文字に依存するテスト（§1 の背景の 10 個）は、行を行の名前で探し、出力のモデルを実物の表のセルと比べる形に直す。
-   **AC-08**: `.claude/commands/_context.md` の差分は、AC-05 と AC-06 の 4 つの Model のセルと、"Command routing" の **Model** の説明（型の文法）に限られる。

#### F-003: 照合の規則と人への案内

照合の規則を書く文書と、人への案内を、型による照合に合わせる。

**Acceptance Criteria**:
-   **AC-09**: `docs/dev/chief_architecture.md` の照合の説明（今の 253 行目）が、表の値が型のときは型と照合すると書く。
-   **AC-10**: `.claude/commands/chief.md` の `model_mismatch` の案内、`.claude/commands/staff.md` の `model_or_effort` の案内、`docs/dev/guides/chief_guide.md` の「OpenCode のモデルは切り替えない」の項が、期待するモデルが `{version}` を含むときは、その位置に数字の版が入るどのモデルにも合うことを書く。
-   **AC-12**: chief のプロトコル番号（`internal/chief/records.go` の `Protocol`）が `main` の値 + 1 であり、`.claude/commands/chief.md` と `.claude/commands/staff.md` のすべての `--protocol` と、`docs/dev/guides/chief_guide.md` の値の表がその値である。
-   **AC-11**: `CLAUDE.md` の「Declare, don't infer」の例外に、`internal/chief/paneinput` の `ParseOpenCodeModel` の `{version}` の解析と `Matches` の照合の項目があり、範囲、理由、境界（書き誤りは拒む、合うのは数字だけの語 1 つか語なし、広げて読まない）を書く。chief の画面の読み取りの例外の「ほかのファイルは画面の読み取りの返す型だけで振る舞いを選ぶ」という文が、この項目を除く。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   N/A。照合は状態の行の 1 行の文字列の比較で、送る前に 1 回行うだけである。

### 4.2. セキュリティ (Security)

-   `docs/dev/security.md` を適用する条件（外部のコマンド `yt-dlp` の起動、API キー、キャッシュのディレクトリ、LLM API へのネットワーク、信頼しない文字列のプロンプトや記事への埋め込み）には当たらない。
-   chief の送る前の守りは緩む。状態の行は OpenCode が描く画面で、信頼できない文字列である（ADR-0046）。型に合う状態の行は、型の語と完全に一致する語と、数字だけの語 1 つか語なし、に限られる。そのため、型が `DeepSeek V4.1 Flash` で始まり `OpenCode Go` で終わる限り、DeepSeek V4.1 Flash の版のほかのモデルの pane には送らない（AC-02）。
-   chief が照合するのは、`origin/main` の表のセルである。ブランチで表を書き換えても照合は変わらない（`internal/chief/routing.go:314-322`）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   状態の行のモデルが型に合わなければ、chief と staff はこれまでどおり `model_mismatch` で送らずに止まる。
-   型の書き誤り（AC-04）は、照合が緩む側ではなく、表を読めない側に倒す。

### 4.4. 互換性 (Compatibility)

-   chief の引数、出力の形、終了コードは変わらない。プロトコル番号は上げる（§1）。出力の値のうち、送り先のモデルは表のセルの文字なので、型の文字列（`DeepSeek V4.1 Flash {version} OpenCode Go`）になる。状況の表、`chief detail` の提案、送った記録、staff の割り当ての記録と `/staff` の出力、`model_mismatch` の説明がそれに当たる。
-   `{` か `}` を `{version}` のほかの形で含む OpenCode のモデル名は、これまで受け入れていたが、本タスクの後は表を読めない値になる（AC-04）。今の表にそのような値はない。
-   新しい表は、マージの後に `origin/main` から読まれ、そのときから効く。ただし、型を読めるのは本タスクの後の chief だけである。マージの後、`main` の `/chief` と `/staff` の定義は新しい番号を渡すので、前の chief はその定義からの呼び出しを番号の違い（`protocol_mismatch`）で拒み、入れ直しを求める。人が `make install-chief` で chief を入れ直すまで、chief と staff は何も送らない（OpenCode に限らない）。ただし、マージの前に起動していた `/chief` と `/staff` のセッションは、読み込んだときの定義のまま古い番号を渡し続ける（`docs/dev/guides/chief_guide.md` 2 章）。そのセッションから呼ばれた前の chief は、番号の確かめを通り、`origin/main` の新しい表の型を文字どおりのモデル名として読む。そのため、OpenCode への送りはどれも `model_mismatch` で止まり（何も送らない側に倒れる）、型の文字列のモデルへ切り替えるよう人に誤って勧める。これを避けるため、マージの後、人は動いている `/chief` と `/staff` のセッションを終え、`main` を最新にして chief を入れ直し、セッションを起動し直す（chief_guide.md 2 章のとおり）。
-   本タスクの実装がマージされるまで、`origin/main` の表は旧い版の値のままである。そのため、chief と staff は、本タスクの 2 つの PR（3 つの文書をまとめた PR と実装の PR）の `/runpr` を、新しい版の OpenCode の pane に送れない。`/runpr` の送り先は、常に OpenCode の `runpr` の行だからである。これらの `/runpr` は人が手で始める。
-   旧い版（`1017`）で起動している OpenCode の pane にも、型は合う。

### 4.5. 保守性 (Maintainability)

-   次に DeepSeek V4.1 Flash の版が変わったときは、表もテストも直さずに済む。版のほかの語（`V4.1`、`Flash`、`OpenCode Go`）が変わったときは、これまでどおり表を直す。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   型の解釈は `CLAUDE.md` の「Declare, don't infer」と「Reject, don't normalize」に従う。型であることは `{version}` という語でセルが宣言し、書き誤りは直さずに拒む。文字列の中身で振る舞いを選ぶ箇所は、`CLAUDE.md` の例外に項目を足して範囲と境界を書く（AC-11）。
-   エージェントは、状態の行を確かめるために、Herdr の読み取りの呼び出しだけを使い、pane に入力しない（`docs/dev/guides/chief_guide.md` §6、`internal/chief/testdata/README.md`「採り方」）。この制約は Claude Code では設定が強制するが、OpenCode では設定による拒否がないので、手順として守る。
-   照合のテストは、照合を壊すと失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。

## 6. 用語集 (Glossary)

-   **送り先の表:** `.claude/commands/_context.md` の "Command routing" の表。各コマンドを送るエージェント、モデル、effort を持つ。`docs/dev/chief_architecture.md` などの chief の文書の用語に合わせる。
-   **状態の行:** OpenCode の pane の下に出る、`Build · <モデル> · <effort>` の形の行。chief は、この行のモデルと effort を送り先の表と比べる。
-   **型（モデルの型）:** 送り先の表の OpenCode の行の Model に書く、版の位置を `{version}` とした値。版の位置のほかは完全一致で照合する。Go の型とも、staff の行のパターン（`Verification pattern`）とも別の概念である。

## 変更履歴

- 2026-12-17 承認（isseis、#1437）
