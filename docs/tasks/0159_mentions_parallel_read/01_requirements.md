# 要件定義書：fixprguard mentions の GitHub 読み取りの並列化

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

**目的:** 本書は、`fixprguard mentions` が PR の 3 つのエンドポイントを読む処理を同時に進め、`/runpr` と直接実行した `/fixpr` の待ち時間を縮める要件を定める。出力・終了コード・失敗したときの `reason` と `stage` は変えない。3 つの読み取りをどう同時に進め、どう待ち合わせ、失敗のときにほかの読み取りをどう扱うかは `02_architecture.md` で定める。

対応 issue: [#1378](https://github.com/isseis/yt2column/issues/1378)（関連: タスク 0122 [要件定義書](../0122_sourcery_trusted_reviewer/01_requirements.md)・[設計書](../0122_sourcery_trusted_reviewer/02_architecture.md)。`fixprguard mentions` を作ったタスク）

**背景:**

-   `fixprguard mentions` は、PR の会話コメント・行コメント・PR レビューから、利用者以外のアカウントによる拒否するメンションを探す（`docs/dev/guides/fixprguard_guide.md` の 5 章 `mentions`、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。`/runpr` はステップ 3 とステップ 4 で、直接実行した `/fixpr` は Phase 0 で呼ぶ（`fixprguard_guide.md:19`）。
-   `PRMentions` は、次の 5 つの段を直列に読む（`internal/fixprguard/mentions.go:198-243`。`origin/main` `b9cb56df` で確かめた。以下の行番号も同じ）。
    1.  リポジトリ名の解決（`repo`、`ghci.ResolveRepo`）
    2.  認証済み利用者の取得（`user`、`readUser`）
    3.  会話コメント（`issue-comments`、`issues/<n>/comments` の全ページ）
    4.  行コメント（`line-comments`、`pulls/<n>/comments` の全ページ）
    5.  PR レビュー（`reviews`、`pulls/<n>/reviews` の全ページ）
-   どれかの段が失敗すると、その時点で部分結果を捨て、`state` を `unreadable`、`stage` を失敗した段、`mentions` を空配列にして返す（同 :205-233、:245-253）。後の段は読まない。
-   失敗の `reason` は、呼び出し全体の期限を過ぎていれば `call-failed`、そうでなければ失敗そのものの理由（`call-failed`・`rejected`・`limit`）である（同 :274-279）。期限は呼び出し全体で 2 分である（同 :202、`internal/fixprguard/github.go:23`）。
-   出力の `mentions` は、`issue-comment` → `line-comment` → `review` の順で、各発生元の中は API が返した順である（同 :179-181、`fixprguard_guide.md:442`）。
-   issue #1378 の集計では、`mentions` は 1 回に 8〜10 秒かかり、`/runpr` の 1 回で 4〜6 回呼ばれる（観測値の合計: 7.7〜23.4 秒）。3〜5 の段は互いに独立している。

**issue #1378 で決めたこと:**

-   **会話コメント・行コメント・PR レビューの 3 つの読み取りを同時に進める。** 3 つは互いに独立しており、直列に読む時間が `mentions` の所要時間の大半を占めるためである。`repo` と `user` の段は、3 つの読み取りの前提なので、これまでどおり先に順に読む。ADR: なし（`PRMentions` の中で閉じ、ほかのタスクや部品を縛らない）。
-   **失敗の扱いと出力の順序を今と同じに保つ。** どれか 1 つでも失敗したら部分結果を捨てて `unreadable` にし、出力の `mentions` の順序も変えない。`/runpr` と `/fixpr` は出力の契約に頼っており、速さのために止める判断を変えないためである。ADR: なし（今の契約を保つだけである）。
-   **呼び出し全体の期限（`githubTimeout`、2 分）の扱いを変えない。** ADR: なし（同上）。

**要件定義の際に決めたこと（2026-12-09）:**

-   **進め方: 通常の進め方。** 除外の判断: 除外に当たる。変更の対象が `fixprguard` のメンション検査であり、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に関わる。厳格な JSON 検査や除外の規則は変えないが、失敗したときに止める振る舞いの実装に手を入れる。迷うときは除外に当たると判断する規則（`docs/dev/conventions/requirements_process.md`「Excluded changes」）に従った。人は推奨どおり通常の進め方を選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
-   **2 つ以上の段が失敗したときは、`issue-comments` → `line-comments` → `reviews` の順で最初の段を `stage` として返し、`reason` はその段の読み取りが終わった時点の判定とする（AC-05、AC-06）。** 理由: 直列のときと同じ入力に対して同じ `stage` と `reason` になり、どの読み取りが先に終わったかで結果が変わらない。時間的に最初に失敗した段を返す案は、実行のたびに結果が変わりうるので採らない。人は推奨どおりに選んだ。ADR: なし（`PRMentions` の中で閉じる）。
-   **`review-state` との読み取りの重複の解消はスコープ外とする。** 理由: `review-state` は出力の契約が別のサブコマンドであり、issue も「別 issue でもよい」としている。人は推奨どおりに選んだ。ADR: なし（スコープの選択はこのタスクの中で閉じる）。
-   **速くなったことは、3 つの読み取りが同時に進むことで確かめ（AC-01）、秒数の上限は受け入れ条件にしない。** 実際の PR での所要時間の測定は、参考の記録にとどめる（4.1）。理由: 秒数はネットワークと GitHub の状態で揺れ、受け入れ条件として安定して確かめられない。人は推奨どおりに選んだ。ADR: なし（確かめ方の選択はこのタスクの中で閉じる）。

本書が定めず `02_architecture.md` に委ねる設計上の論点は、[design_handoff.md](design_handoff.md) に記す。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   `fixprguard mentions` の 1 回の所要時間を縮め、`/runpr` と直接実行した `/fixpr` の待ち時間を減らす。
-   同じ入力に対する `mentions` の出力・終了コード・失敗したときの `reason` と `stage` を、今と同じに保つ。

### 2.2. スコープ (In Scope)

-   会話コメント・行コメント・PR レビューの 3 つの読み取りを同時に進めること（F-001）。
-   同時に進めても、出力が直列のときと同じであること（F-002）。
-   `mentions` の外から見える契約を変えず、`fixprguard_guide.md` に読み方を書き足すこと（F-003）。

### 2.3. スコープ外 (Out of Scope)

-   **`review-state` との読み取りの重複の解消。** 理由: §1「要件定義の際に決めたこと」のとおり。
-   **1 つのエンドポイントの中のページを同時に読むこと。** 理由: issue が提案するのは 3 つのエンドポイントの間の並列化だけである。また、全ページを読み終えたことは最後のページが 100 件未満であることで知るので（`internal/fixprguard/review_state.go:689-713`）、ページの数を先に知る手段がない。
-   **`repo` と `user` の段を、3 つの読み取りと同時に進めること。** 理由: 3 つの読み取りは、`repo` の段のリポジトリ名と `user` の段の login を使うためである（`mentions.go:210-233`）。
-   **`mentions` 以外のサブコマンド（`review-state`・`ci-checks`・`interaction-limits` など）の読み取りの並列化。** 理由: issue が求めるのは `mentions` だけである。
-   **`/runpr` と `/fixpr` のモデルの往復の回数を減らすこと。** issue の備考のとおり、`/runpr` 全体の遅さの主因はモデルの往復の回数である。しかし、本タスクが扱うのは `mentions` の読み取りの時間だけである。
-   **プロトコル番号を上げること。** 理由: 引数・出力・終了コードを変えないためである（F-003）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 3 つの読み取りを同時に進める

`fixprguard mentions` は、`repo` と `user` の段を読み終えた後、会話コメント・行コメント・PR レビューの 3 つのエンドポイントの読み取りを、互いの終わりを待たずに始める。

**Acceptance Criteria**:
-   **AC-01**: `repo` と `user` の段がどちらも成功したとき、3 つのエンドポイントの読み取りは、どれもほかの読み取りが終わる前に始まる。つまり、3 つの読み取りがどれも終わっていない時点が存在する。同時に走る `gh` は 3 つまでである。1 つのエンドポイントの中のページは、これまでどおり 1 ページ目から順に読む。
-   **AC-02**: `repo` と `user` の段は、これまでどおり 3 つの読み取りより前に、この順に読む。`repo` の段が失敗したときは `stage` を `repo`、`user` の段が失敗したときは `stage` を `user` として返し、どちらの場合も 3 つのエンドポイントを読み始めない。

#### F-002: 直列のときと同じ結果

`fixprguard mentions` の結果は、各エンドポイントの読み取りの結果（成功して読んだ項目、または失敗とその理由）が同じなら、3 つの読み取りがどの順に終わっても、直列のときと同じである。

**Acceptance Criteria**:
-   **AC-03**: 3 つの読み取りがどれも成功したとき、出力は直列のときと同じ JSON である。`mentions` の順序は `issue-comment` → `line-comment` → `review` で、各発生元の中は API が返した順である。3 つの読み取りが終わった順（たとえば PR レビューが最初に終わり、会話コメントが最後に終わる）によらない。
-   **AC-04**: 3 つの読み取りのうち 1 つだけが失敗したとき、出力の `state` は `unreadable`、`stage` は失敗した段（`issue-comments`・`line-comments`・`reviews` のどれか）、`reason` は今と同じ判定（`call-failed`・`rejected`・`limit`）、`mentions` は空配列である。ほかの 2 つの読み取りで見つかった項目は出力に含まれない。
-   **AC-05**: 3 つの読み取りのうち 2 つ以上が失敗したとき、`stage` は失敗した段のうち `issue-comments` → `line-comments` → `reviews` の順で最初の段であり、`reason` はその段の判定である。どの読み取りが先に終わったかによらない。`state` と `mentions` は AC-04 と同じである。
-   **AC-06**: `stage` として返す段の `reason` は、その段の読み取りが失敗して終わった時点で決まる。その時点で呼び出し全体の期限（2 分）を過ぎていれば `call-failed`、そうでなければ失敗そのものの理由である。その後にほかの読み取りを待つ間に期限を過ぎても、またほかの段が失敗しても、返す `reason` は変わらない。期限は今と同じく、呼び出し全体で 1 つ（2 分）である。
-   **AC-07**: AC-04 と AC-05 のどの場合も、コメントや PR レビューの本文は、出力にもエラーにも現れない（今と同じ）。

#### F-003: 外から見える契約を変えない

`fixprguard mentions` の引数・出力のメンバ・終了コード・プロトコル番号は変えない。`fixprguard_guide.md` には、3 つの読み取りを同時に進めることと、2 つ以上の段が失敗したときの `stage` の決め方を書き足す。

**Acceptance Criteria**:
-   **AC-08**: `mentions` の引数の文法、出力のメンバ（`protocol`・`state`・`reason`・`stage`・`mentions` と、その要素のメンバ）、`state`・`reason`・`stage`・`source` がとる値、終了コード、`fixprguard` のプロトコル番号（今は `12`、`internal/fixprguard/types.go:21`）は、変更の前後で同じである。
-   **AC-09**: `docs/dev/guides/fixprguard_guide.md` の差分は、5 章 `mentions` の節への次の 2 点の追記に限る。(1) `repo` と `user` の段を読んだ後、3 つのエンドポイントを同時に読むこと。(2) 2 つ以上の段が失敗したときの `stage` と `reason` の決め方（AC-05、AC-06）。
-   **AC-10**: `mentions` 以外のサブコマンド（`review-state`・`list`・`ci-checks` など）の出力と終了コードは、同じ入力に対して変更の前後で同じである。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   受け入れ条件は、3 つの読み取りが同時に進むこと（AC-01）とする。秒数の上限は設けない（§1「要件定義の際に決めたこと」）。
-   issue の見込みでは、`mentions` の 1 回は 8〜10 秒から 3〜4 秒程度に縮み、`/runpr` の 1 回あたり 30〜40 秒短くなる。`CLAUDE.md`「Performance」は、最適化を実際の実行の壁時計の時間という絶対値で正当化するよう求めている。本タスクの短縮は、`/runpr` の 1 回あたり数十秒の壁時計の時間であり、これに当たる。
-   実装の後に、実際の PR で `mentions` の所要時間を測って記録してよい。ただし参考の記録であり、受け入れ条件ではない。GitHub を読む操作なので、測るときは人の承認を得る（`CLAUDE.md`「Tool Execution Safety」）。

### 4.2. セキュリティ (Security)

-   条件付きのガイド（`docs/dev/security.md`）: N/A。本タスクは、外部コマンドとしての `yt-dlp`、API キー、キャッシュのディレクトリ、LLM API への送信、プロンプトや記事への信頼できない文字列の埋め込みのどれにも触れない（`.claude/commands/_context.md`「Conditional-guide trigger」）。
-   信頼できない入力: 3 つのエンドポイントの応答（`gh api --include` の出力）は信頼できない入力である。受け付ける形、拒否の理由（`rejected`・`limit`・`call-failed`）、件数の上限（各エンドポイント 3000 件）、応答の大きさの上限、読むメンバ（会話コメントと行コメントは `id`・`user`・`body`・`created_at`・`updated_at`・`html_url`、PR レビューは `id`・`user`・`body`・`submitted_at`・`html_url`）は、今の仕様（`fixprguard_guide.md` の 5 章 `mentions`、タスク 0122 の設計書）のまま変えない。標準ライブラリが黙って直す・捨てる・無視する入力を拒否する厳格な JSON 検査（`internal/strictjson`）も変えない。本タスクが変えるのは、3 つの読み取りを進める順序だけである。
-   部分結果を返さないこと、本文を出力にもエラーにも出さないことは、AC-04、AC-05、AC-07 で保つ。止める判断を緩めないことは、AC-04 と AC-05 で保つ。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   呼び出し全体の期限（2 分）は変えない（AC-06）。
-   同時に走る `gh` は 3 つまでとする（AC-01）。GitHub の二次レート制限に対する影響は、設計で確かめる（[design_handoff.md](design_handoff.md) の H-04）。
-   `mentions` が呼ばれたまま終わらないことがないよう、3 つの読み取りのどれかが期限まで終わらない場合も、呼び出しは期限の後に `unreadable` を返して終わる（今と同じ）。

### 4.4. 互換性 (Compatibility)

-   引数・出力・終了コード・プロトコル番号を変えない（AC-08）。`/runpr`・`/fixpr` の手順と、そこに書かれた `--protocol` の値は変えない。
-   macOS と Linux のどちらでも、今と同じく動く。

### 4.5. 保守性 (Maintainability)

-   同時に進める処理は `PRMentions` の中に閉じ、`review-state` などが共有する読み取りの部品の振る舞いを変えない（AC-10）。
-   `CLAUDE.md`「Performance」に従う。最適化が正しさの義務（並べ替えた結果が直列のときと一致すること）を足す場合は、その義務をコミットのメッセージに書き、テストで固定する。最適化は、それを必要とした振る舞いの変更とは別のコミットにする。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   外部の依存を足さない。並列化は Go の標準ライブラリで行う（`CLAUDE.md`「Dependencies」）。
-   `fixprguard` は人が入れるツールで、エージェントは入れない・作らない（`CLAUDE.md`「Tool Execution Safety」）。本タスクはプロトコル番号を上げないので、マージの後に人が `main` から入れ直せば、新しい振る舞いになる。

## 6. 用語集 (Glossary)

-   用語は `docs/translation_glossary.md` と統一する。
-   **段（`stage`）:** `mentions` の出力の `stage` が示す、読み取りの単位（`repo`・`user`・`issue-comments`・`line-comments`・`reviews`）。`fixprguard_guide.md` の 5 章 `mentions` の「段」の表と同じ意味で使う。
-   **3 つの読み取り:** 会話コメント（`issues/<n>/comments`）・行コメント（`pulls/<n>/comments`）・PR レビュー（`pulls/<n>/reviews`）のそれぞれの全ページの読み取り。段の `issue-comments`・`line-comments`・`reviews` に当たる。
-   **直列のとき:** 本タスクの前の `PRMentions` の動作。3 つの読み取りを `issue-comments` → `line-comments` → `reviews` の順に 1 つずつ読み、失敗した時点で後の読み取りをしない。
