# 要件定義書：判定のシェルスクリプトを、origin/main からビルドする Go の判定のツールに移す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`.claude/commands/_lib/` にある 3 つの判定のシェルスクリプトを、呼び出しのたびに `origin/main` のツリーからビルドして走らせる Go の判定のツールに移すことについて、要件を定める。

対応 issue: [#1227](https://github.com/isseis/yt2column/issues/1227)（関連: [#1057](https://github.com/isseis/yt2column/issues/1057)、後続: [#1228](https://github.com/isseis/yt2column/issues/1228)、待つタスク: [0131](../0131_cross_check_light_role/01_requirements.md)）

**背景:**

`.claude/commands/_lib/` には、判定のシェルスクリプトが 3 つある（行数は 2026-11-30 の `origin/main` のもの）。

-   **`review-records.sh`（1069 行）:** ローカルの CLI レビューがコミットを見たか（`coverage`・`unreviewed` のモード）と、クロスチェックの部分レビューの記録が有効か（`cross-check` のモード）を判定する（`.claude/commands/_lib/review-records.sh:5-8`）。
-   **`high-review-decision.sh`（635 行）:** 上位モデルのレビューを走らせるかを判定する（`.claude/commands/_lib/high-review.md:195-216`）。
-   **`adr-correction-candidates.sh`（211 行）:** `/fixpr` が、ADR の訂正の項目が作業ツリーの変えた ADR のファイルに当たるかを確かめる（`.claude/commands/fixpr.md:705-746`）。

これらがシェルであるのは、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1 の例外「副作用のない判定のシェルスクリプト」と、`docs/dev/conventions/dev_tools.md:170-184` の Rule 6 による。手順は、スクリプトを `origin/main` のコミットから取り出し、作業ツリーの外で走らせる（例: `.claude/commands/_lib/cross-check-review.md:101-104`、`.claude/commands/_lib/high-review.md:200-204`、`.claude/commands/fixpr.md:728-732`）。そのため、審査されるブランチは自分の判定を変えられず、利用者が道具を入れ直す必要もない。インストール型の Go のツールでは、この性質は得られない。エージェントはインストール型ツールをビルドしない（`docs/dev/conventions/dev_tools.md` の Rule 5）ので、判定の版が利用者の最後に入れたものになるためである。

issue #1227 は、今のスクリプトが例外の前提だった「記録の行を読むだけの小さな判定」を超えていると指摘する。

-   **中身の広がり:** Markdown の表の構文解析（awk）、計画書のチェックボックスの読み取り（日本語のリテラル）、フェンスの追跡をしている。
-   **写しの同期:** 「Harness model mapping」の表の構文解析が 2 つのスクリプトに写しとして置かれ、共通のテスト入力（`cmd/yt2column/harness_mapping_cases_test.go`）で同期を保っている。
-   **防御のコード:** 3 つとも、呼び出し元の環境から守るために `env -i` で実行し直し、`GIT_` の変数と関数を unset している（`.claude/commands/_lib/review-records.sh:227-238`、`.claude/commands/_lib/high-review-decision.sh:48-59`、`.claude/commands/_lib/adr-correction-candidates.sh:74-88`）。
-   **bash の版の食い違い:** `high-review-decision.sh` は bash 4 を要する（`.claude/commands/_lib/high-review-decision.sh:83`）。そのため、`make test` も、`PATH` の最初の `bash` が 4 以上であることを要する（`CLAUDE.md` の「Development Notes」）。
-   **失敗の扱い:** シェルは、何も書かなければエラーの後も処理を続ける。失敗を安全側の判定にするには、すべての経路に失敗の処理を書く必要がある。タスク 0131 の PR-1（#1226）では、`git merge-base --is-ancestor` の失敗（終了コード 128）を「祖先でない」と同じに扱う誤りが、レビューで見つかった。

issue は、次の 3 案を挙げていた。

-   **案 A:** 都度ビルド型の Go の道具にする。
-   **案 B:** シェルのまま、Rule 6 に範囲の上限を足す。
-   **案 C:** 今のままにする。

なお、issue は案 A を「`make coverage-compare` と同じく `git archive refs/remotes/origin/main` で取り出したツリーからビルドする」と書いているが、今の `make coverage-compare` がビルドするのは作業ツリーの `./cmd/coveragecompare` である（`Makefile:180`）。`origin/main` のツリーからビルドする都度ビルド型のツールは、今のリポジトリにはない。

**本書の記述範囲:** 本書は、移す対象、移したツールの判定の版とビルドの性質、判定の契約の保ち方、失敗の扱い、シェルスクリプトと規則の撤去、進行中のブランチの扱い、移す時期を定める。次の事項は `02_architecture.md` で決める。

-   `origin/main` のツリーの取り出し方とビルドの仕方、およびそれを手順に書く形（make のターゲットにするか、手順に命令を並べるか）。
-   ツールの数と名前（1 つのツールのサブコマンドにするか、判定ごとに分けるか）、`cmd/`・`internal/` の構成、`internal/chief` の計画書の読み方との共有。
-   開発ツールの種類（`dev_tools.md` の「Kinds of tools」）での位置づけの名前と、Rule 5・Rule 6 の新しい文。
-   移す順序と PR の分け方、ガードのテストの移し方。

設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1227 で決めたこと:**

-   **タスク 0131 の PR-2 は今の形で進める:** 0131 の PR-2 は、この issue を待たずにシェルのまま進める。PR-2 の前に移すと、0131 の設計の変更になるためである。
-   **移すかどうかと時期を、このタスクの要件定義で決める:** issue は結論を持たず、3 案を検討の対象にした。

**要件定義の際に決めたこと（2026-11-30）:**

-   **プロセス: 完全プロセス。** 次の 3 点から完全プロセスを勧め、人が選んだ。
    -   **ADR の決定の変更:** ADR-0014 の決定（決定 1 の例外と Rule 6）を変える。
    -   **及ぶ範囲:** `.claude/commands/` の 9 つの手順の文書と `CLAUDE.md`、4 本のガードのテスト（`cmd/yt2column/review_records_test.go`・`high_review_decision_test.go`・`adr_candidates_docs_test.go`、`internal/chief/markers_parity_test.go`）に及ぶ。
    -   **新しい仕組み:** `origin/main` のツリーからビルドするツールという、新しい仕組みを作る。

    除外の判断は「当たる」である。この変更は、「審査されるブランチが自分の判定を変えられない」という、開発の道具の信頼の境界（`docs/dev/conventions/requirements_process.md` の「Simple Process」の「Excluded changes」）に関わるためである。ADR: プロセスの選択はこのタスクの中で閉じるので、ADR はない。
-   **方針: 案 A（`origin/main` から都度ビルドする Go の判定のツール）。** issue の問題（表の構文解析の写し、失敗の処理の付け忘れ、bash の版の食い違い、防御のコード）は、どれも Go とテストで直接解消できる。2026-11-30 に手元で、`origin/main` を `git archive` で一時ディレクトリに取り出して `cmd/coveragecompare` をビルドした。ビルドキャッシュが温まった状態で 0.62 秒、2 回目は 0.05 秒だった。案 B では、上限を超えた判定を結局 Go に移すことになる。案 C では、#1226 で起きた種類の誤りがまた起こりうる。ADR: [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) を更新する（本 PR。決定 1 の項目を改め、実装までの食い違いを書く）。
-   **対象: 3 つのスクリプトすべて。** 1 つでもシェルに残すと、Rule 6 の例外とシェルの防御のコードが残り、仕組みが 2 つ並ぶためである。ADR: ADR-0014 の更新に含める。
-   **時期: タスク 0131 のすべての PR がマージされた後に実装を始める。** 0131 が変えている最中のスクリプトを並行して移すと衝突し、移す中身も変わり続けるためである。ADR: 実装の順序なので、ADR はない。
-   **判定の契約を保つ。** 移したツールは、今のスクリプトのモード・引数・標準出力・終了コードを保つ。移し替えの誤りと仕様の変更を区別できるようにするためである。契約を Go に合わせて見直すことは、後続の issue [#1228](https://github.com/isseis/yt2column/issues/1228)（blocked by #1227）に分けた。ADR: ADR-0014 の更新に含める。
-   **進行中のブランチの失敗を受け入れる。** シェルスクリプトは、切り替えと同時に `main` から消す。古い手順の文書を持つブランチは、`origin/main` からスクリプトを取り出せずに失敗する。今の手順はどれも、取り出しの失敗を安全側の判定として読む（F-004）。移行の期間にスクリプトを残すと、同じ判定が 2 つの実装に分かれるためである。ADR: ADR-0014 の「結果」に書く。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   3 つの判定を、テストのある Go のコードで行う。
-   判定は、今と同じく `origin/main` の版で行い、審査されるブランチが変えられないようにする。利用者による入れ直しも要らないままにする。
-   判定の契約を変えずに移し、移し替えの誤りを見つけられるようにする。

### 2.2. スコープ (In Scope)

-   `review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh` の判定を、`origin/main` のツリーからビルドする Go の判定のツールに移すこと。
-   それらを呼ぶ `.claude/commands/` の手順の文書の、取り出してビルドして走らせる部分を変えること。
-   3 つのシェルスクリプトを消すこと。
-   ADR-0014、`dev_tools.md`（「Kinds of tools」・Rule 5・Rule 6）、`CLAUDE.md` の関係する規則を、移した後の状態に改めること。
-   ガードのテストを、移したツールを確かめるものに改めること。

### 2.3. スコープ外 (Out of Scope)

-   **判定の契約の見直し:** モード・引数・出力の形・終了コードの変更は、後続の issue [#1228](https://github.com/isseis/yt2column/issues/1228) で扱う。
-   **判定の規則そのものの変更:** 何を `ALL`・`VALID`・`RUN` などと判定するかは変えない。タスク 0131 が足す規則（重い側と軽い側のパターンの重なりの検査など）は、0131 が完了した時点の規則として移す。
-   **インストール型ツールの規則:** `fixprguard`・`mergepr`・`chief`・`numreserve` の入れ方と、プロトコル番号の規則は変えない。
-   **`make coverage-compare` の作り:** 作業ツリーからビルドする今の都度ビルド型ツールは変えない。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: `origin/main` からビルドする判定のツール

3 つの判定は、Go の判定のツールが行う。手順は、呼び出しのたびに、解決した `origin/main` のコミットのツリーからツールをビルドして走らせる。

**Acceptance Criteria**:
- **AC-01**: 今の 3 つのスクリプトのすべてのモード（`review-records.sh` の `coverage`・`unreviewed`・`cross-check`・`fable`、`high-review-decision.sh`、`adr-correction-candidates.sh`）の判定を、Go の判定のツールが行う。`.claude/commands/` の手順の文書に、判定のためにシェルスクリプトを走らせる手順は残らない。
- **AC-02**: 手順がビルドするのは、手順が `refs/remotes/origin/main` から解決して記録したコミットのツリーだけである。作業ツリー、ブランチの `HEAD`、ほかのコミットのツリーからはビルドしない。
- **AC-03**: ビルドとツールの実行は、作業ツリーの中にファイルを作らず、変えない。ビルドしたバイナリは、`PATH` が見つける場所（`$(go env GOPATH)/bin` を含む）に置かれない。
- **AC-04**: ビルドとツールの実行は、ネットワークに接続しない。ツールは標準ライブラリだけに依存し、モジュールの取得が要らない。
- **AC-05**: 利用者は、判定のツールを入れることも入れ直すことも求められない。判定のツールは、`--protocol` の番号を持たない。

#### F-002: 判定の契約を保つ

移したツールは、今のスクリプトの契約を保つ。

**Acceptance Criteria**:
- **AC-06**: 各モードについて、引数の数と形、標準出力の行の形、終了コードの意味は、今のスクリプトの冒頭の注記と、それを読む手順の文書が定めるものと同じである。
- **AC-07**: 今のガードのテスト（`TestReviewRecordsCoverage`・`TestReviewRecordsUnreviewed`・`TestReviewRecordsMode`・`TestReviewRecordsCrossCheck`・`TestReviewRecordsFableAlias`・`TestHighReviewDecision`・`TestADRCorrectionCandidates`）が、スクリプトに与える入力のどれについても、ツールは、スクリプトと同じ標準出力と、同じ終了コードの区分（`0` か `0` 以外か）を返す。
- **AC-08**: 手順の文書の各呼び出し元の差分は、判定を取り出して走らせる行と、それを説明する文に限られる。出力を読む規則（どの行をどう読み、ほかの結果をどう読むか）の文は変わらない。
- **AC-09**: ツールが判定に使う入力は、今のスクリプトと同じである。`review-records.sh` と `high-review-decision.sh` に当たる判定は、git のオブジェクトデータベースと引数だけを読み、作業ツリーのファイルと標準入力を読まない。`adr-correction-candidates.sh` に当たる判定は、今と同じく、作業ツリーの ADR のファイルと引数のファイルも読む。呼び出し元の環境の `GIT_` で始まる変数は、判定を変えない。
- **AC-10**: ツールは、コミットメッセージ・計画書・`_context.md`・git の出力を、今のスクリプトと同じくバイト列として比べる。不正な UTF-8 を置き換えたり、空白や改行の違いをならしたりして、今のスクリプトが受け付けない入力を受け付けることはない。

#### F-003: 失敗を安全側の判定にする

**Acceptance Criteria**:
- **AC-11**: `origin/main` のツリーの取り出し、ビルド、ツールの実行のどれかが失敗したとき、手順は、今のスクリプトが失敗したときと同じ安全側の判定に進む。例えば、`coverage` は `PARTIAL`、`cross-check` は `MISSING <merge-base>`（または、その入口が定める停止）、上位モデルのレビューの判断は `RUN`、ADR の訂正の候補は項目を落とすことになる。失敗の理由は、手順の報告に出る。
- **AC-12**: 手順は、ツールの失敗の代わりに、作業ツリーのツールや、残ったシェルスクリプトを走らせて判定を得ることをしない。
- **AC-13**: ツールの内部で git の命令が失敗したとき（例: 終了コード 128）、ツールはそれを判定の値（「祖先でない」など）として扱わず、ツールの失敗として終える。

#### F-004: シェルスクリプトと例外の規則を撤去する

**Acceptance Criteria**:
- **AC-14**: 3 つのシェルスクリプトは、それぞれの呼び出し元をすべてツールに切り替える PR で、`main` から消える。切り替えた後の `main` に、判定を行うシェルスクリプトは残らない。
- **AC-15**: 切り替えの後、古い手順の文書を持つブランチがスクリプトを `origin/main` から取り出そうとすると、取り出しは失敗する。手順は、今の文書が定める失敗の扱いどおりに、安全側の判定に進む。成功の判定（`ALL`・`VALID`・`NONE`・`SKIP`・`match`）にはならない。
- **AC-16**: `dev_tools.md` の Rule 6 は除かれる。「Kinds of tools」には、`origin/main` からビルドする判定のツールの種類が書かれる。Rule 5 には、この種類のツールを、エージェントが手順の中で `origin/main` のツリーからビルドして走らせることと、インストール型ツールの規則の対象外であることが書かれる。
- **AC-17**: ADR-0014 の決定 1 の「`origin/main` からビルドする判定のツール」の項目の食い違いの記述は、最後のスクリプトを消す PR で除かれる。
- **AC-18**: `make test` は、`PATH` の最初の `bash` が 4 以上であることを要しなくなる。ただし、ほかに bash 4 を要するテストが残るときは、その要件を除かない。`CLAUDE.md` の「Development Notes」の bash 4 の要件の記述も、これに合わせる。
- **AC-19**: `CLAUDE.md` の「Go Idioms」の、2 つのスクリプトに当てた日本語のリテラルの例外は、移したツールの Go のコードに当て直される。範囲は今と同じく、計画書の見出し・欄名・値の行の書き出し・チェックボックスの文と一致しなければならないリテラルに限る。
- **AC-20**: `CLAUDE.md` の「Declare, don't infer」に、移したツールが、コミットメッセージ・計画書・`_context.md`・git の出力の中身を見て振る舞いを選ぶことの例外が、範囲・理由・境界とともに書かれる。境界は、受け付けない形の入力を、ツールの失敗か、今の契約が定める安全側の結果にすることである。

#### F-005: 移す時期

**Acceptance Criteria**:
- **AC-21**: 本タスクの実装の最初の PR は、タスク 0131 の計画書のすべての PR がマージされた後に開く。移すスクリプトは、その時点の `origin/main` の版である。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   ビルドの所要時間の上限の数値は、本書では決めない。設計で、ビルドキャッシュが冷えた状態と温まった状態の 1 回の呼び出しの所要時間を測り、設計書に記録する。冷えた状態の時間が、判定を呼ぶ手順の所要時間（ローカルの CLI レビューやモデルのレビューを含み、数分以上）に比べて無視できない大きさのときは、要件の決定の変更として本書に戻す（design_handoff.md の H-06）。

### 4.2. セキュリティ (Security)

-   **`docs/dev/security.md` の適用: N/A。** この変更は、外部コマンド `yt-dlp` を呼ばず、API キーを扱わず、キャッシュのディレクトリを読み書きせず、ネットワークにデータを送らず、信頼できないテキストをプロンプトや記事に入れない（`.claude/commands/_context.md` の「Conditional-guide trigger」）。
-   **開発の道具の信頼の境界:** 審査されるブランチが判定を変えられないことは、F-001 の AC-02・AC-03 と F-003 の AC-12 で保つ。
-   **信頼できない入力:** ツールが読むコミットメッセージと計画書は、エージェントが書き、レビューのスレッドの本文の影響を受けうる。受け付ける形、拒否が対応する結果（今の契約の失敗の終了コードか、安全側の出力）、読む部分と読まない部分は、今のスクリプトの契約のとおりである（AC-06・AC-09・AC-10）。今のスクリプトは入力の大きさに上限を置いていない。ツールが上限を足すときは、上限を超えた入力をツールの失敗にし、切り詰めて判定しない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   失敗は、すべて安全側の判定になる（F-003）。

### 4.4. 互換性 (Compatibility)

-   判定の契約は変えない（F-002）。
-   古い手順の文書を持つブランチは、切り替えの後に失敗するが、その失敗は安全側の判定になる（AC-15）。対処は、そのブランチに `origin/main` を取り込むことである。
-   macOS と Linux の手元で動く。ビルドに要るのは、`go.mod` の版の Go だけである。

### 4.5. 保守性 (Maintainability)

-   「Harness model mapping」の表の構文解析は、1 か所に置く。2 つのスクリプトの写しの同期のためのテスト入力は、要らなくなる。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   外部のモジュールを加えない（`CLAUDE.md` の「Dependencies」）。
-   テストを削除するときは、`CLAUDE.md` の「Testing Strategy」の「Deleting a test is a claim that must be checked」に従い、カバレッジの比較を行う。
-   **ADR の判断:** ADR-0014 は本 PR で更新する。[ADR-0035](../../dev/adr/0035-language-policy.md)（日本語のリテラルの例外の範囲）は、例外を当てるパッケージが設計で決まるので、`02_architecture.md` の PR で更新する。[ADR-0013](../../dev/adr/0013-review-setup.md)・[ADR-0050](../../dev/adr/0050-fable-partial-review.md) が判定の実体として書くスクリプトの名前は、決定を変えないので、実装の PR で、古くなった参照の訂正として直す。

## 6. 用語集 (Glossary)

-   **判定のスクリプト:** `.claude/commands/_lib/` の `review-records.sh`・`high-review-decision.sh`・`adr-correction-candidates.sh` の 3 つ。
-   **判定のツール:** 判定のスクリプトの判定を移した Go の開発ツール。手順が呼び出しのたびに `origin/main` のツリーからビルドして走らせる。インストール型ツールではない。
-   **判定の契約:** 判定のスクリプトのモード・引数・標準出力・終了コードと、それを読む手順の文書の規則。
-   ほかの用語は `docs/translation_glossary.md` と統一する（インストール型ツール、都度ビルド型ツール、上位モデルのレビュー、クロスチェックの部分レビュー）。
