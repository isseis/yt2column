# 要件定義書：fixprguard mentions の GitHub 読み取りの並列化

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-09 |
| Review date | 2026-12-09 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`fixprguard mentions` が PR の 3 つのエンドポイントを読む処理を同時に進め、`/runpr` と直接実行した `/fixpr` の待ち時間を縮める要件を定める。出力・終了コード・失敗したときの `reason` と `stage` は変えない。3 つの読み取りをどう同時に進め、どう待ち合わせ、失敗のときにほかの読み取りをどう扱うかは `02_architecture.md` で定める。

対応 issue: [#1378](https://github.com/isseis/yt2column/issues/1378)（関連: タスク 0122 [要件定義書](../0122_sourcery_trusted_reviewer/01_requirements.md)・[設計書](../0122_sourcery_trusted_reviewer/02_architecture.md)。`fixprguard mentions` を作ったタスク）

**背景:**

-   `fixprguard mentions` は、PR の会話コメント・行コメント・PR レビューから、利用者以外のアカウントによる拒否するメンションを探す（`docs/dev/guides/fixprguard_guide.md` の 5 章 `mentions`、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。`/runpr` はステップ 3 とステップ 4 で、直接実行した `/fixpr` は Phase 0 で呼ぶ（`fixprguard_guide.md:19`）。
-   `PRMentions` は、次の 5 つの段（定義は §6）を直列に読む（`internal/fixprguard/mentions.go:198-243`。`origin/main` `b9cb56df` で確かめた。以下の行番号も同じ）。
    1.  リポジトリ名の解決（`repo`、`ghci.ResolveRepo`）
    2.  認証済み利用者の取得（`user`、`readUser`）
    3.  会話コメント（`issue-comments`、`issues/<n>/comments` の全ページ）
    4.  行コメント（`line-comments`、`pulls/<n>/comments` の全ページ）
    5.  PR レビュー（`reviews`、`pulls/<n>/reviews` の全ページ）
-   どれかの段が失敗すると、その時点で部分結果を捨て、`state` を `unreadable`、`stage` を失敗した段、`mentions` を空配列にして返す（同 :205-233、:245-253）。後の段は読まない。
-   失敗の `reason` は、呼び出し全体の期限を過ぎていれば `call-failed`、そうでなければ失敗そのものの理由（`call-failed`・`rejected`・`limit`）である（同 :255-279。`repo` の段は `repoErrorReason`、ほかの段は `mentionFailureReason` で決める）。期限は呼び出し全体で 2 分である（同 :202、`internal/fixprguard/github.go:23`）。
-   出力の `mentions` は、`issue-comment` → `line-comment` → `review` の順で、各発生元の中は API が返した順である（同 :179-181、`fixprguard_guide.md:442`）。
-   issue #1378 は、過去 7 回分の `/runpr` のトランスクリプトを集計している。それによると、`/runpr` の 1 回で `fixprguard` の呼び出しの合計は 0.4〜4 分、モデルの応答の合計は 5〜42 分である。`mentions` は 1 回に 8〜10 秒かかり、`/runpr` の 1 回で 4〜6 回呼ばれる（issue は「観測値: 7.7〜23.4 秒」とも書くが、何の値かは書いていない）。段ごとの時間の内訳は集計されていない。3〜5 の段は互いに独立している。

**issue #1378 で決めたこと:**

-   **3 つの読み取りの並列化:** 会話コメント・行コメント・PR レビューの 3 つの読み取りを同時に進める。3 つは互いに独立しているためである。`repo` と `user` の段は、3 つの読み取りの前提なので、これまでどおり先に順に読む。ADR: なし（`PRMentions` の中で閉じ、ほかのタスクや部品を縛らない）。
-   **失敗の扱いと出力の順序:** 今と同じに保つ。どれか 1 つでも失敗したら部分結果を捨てて `unreadable` にし、出力の `mentions` の順序も変えない。`/runpr` と `/fixpr` は出力の契約に頼っており、速さを理由に、失敗したら止める判断を変えないためである。ADR: なし（今の契約を保つだけである）。
-   **呼び出し全体の期限:** `githubTimeout`（2 分）の扱いを変えない。ADR: なし（同上）。

**要件定義の際に決めたこと（2026-12-09）:**

-   **進め方: 通常の進め方。** 除外の判断: 簡易な進め方の除外に当たる。変更の対象が `fixprguard` のメンション検査であり、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に関わる。厳格な JSON 検査や、項目を検査から除く規則は変えないが、失敗したときに止める振る舞いの実装に手を入れる。迷うときは除外に当たると判断する規則（`docs/dev/conventions/requirements_process.md`「Excluded changes」）に従った。人は推奨どおり通常の進め方を選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
-   **2 つ以上の段が失敗したときの `stage`:** `issue-comments` → `line-comments` → `reviews` の順で最初の段を `stage` として返し、`reason` はその段の読み取りが終わった時点の判定とする（AC-05、AC-06）。理由: 直列のときと同じ入力に対して同じ `stage` と `reason` になり、どの読み取りが先に終わったかで結果が変わらない。時間的に最初に失敗した段を返す案は、実行のたびに結果が変わりうるので採らない。人は推奨どおりに選んだ。ADR: なし（`PRMentions` の中で閉じる）。
-   **`review-state` との読み取りの重複:** 解消はスコープ外とする。理由: `review-state` は出力の契約が別のサブコマンドであり、issue も「別 issue でもよい」としている。人は推奨どおりに選んだ。ADR: なし（スコープの選択はこのタスクの中で閉じる）。
-   **`CLAUDE.md`「Performance」の例外:** 「最適化する処理が経路全体の費用の小さな割合なら止める」の例外として進める。`mentions` の時間は、`/runpr` 全体（モデルの応答だけで 5〜42 分）の小さな割合である。それでも、`/runpr` の 1 回で 4〜6 回呼ばれるので、短縮は 1 回の `/runpr` あたり数十秒の実時間になりうる。また、変更は 1 つの関数の中にとどまる。issue の「1 回 3〜4 秒程度に縮む」は見込みであり、確かめていない。`repo` と `user` の段は直列のまま残るので、実際の短縮はこれより小さいことがある。同じ節の「Profile before optimizing」に従って先に段ごとの時間を測る案も示したが、人は推奨どおり、測らずに例外として進めることを選んだ。ADR: なし（このタスクの中で閉じる）。
-   **同時に走る読み取りの数:** GitHub の推奨に反して、3 つまで受け入れる（AC-01）。GitHub の REST API の文書（「Best practices for using the REST API」の「Avoid concurrent requests」）は、二次レート制限を避けるため、リクエストを同時でなく直列に送るよう勧めている。一方、二次レート制限の数で示された上限は、同時のリクエストが 100 本まで（REST API と GraphQL API で共有）、1 つのエンドポイントへの REST API のリクエストが 1 分あたり 900 ポイントまでである（`GET` は多くが 1 ポイント。ポイントを公開しないエンドポイントもある）。ほかに、数で示されない二次レート制限もある。超えると GitHub は `403` か `429` を返す。出典は「Rate limits for the REST API」の「About secondary rate limits」と「Exceeding the rate limit」で、2026-12-09 に確かめた。上限は予告なく変わりうると書かれている。同時 3 つの `GET` は、同じアカウントで複数の `/runpr` や chief が同時に動く場合も、数で示された上限を大きく下回る。人は推奨どおり受け入れることを選んだ。ADR: なし（このタスクの中で閉じる）。
-   **同時に進めることの影響:** 次の 3 つの影響を受け入れる（4.3）。失敗のときの GitHub へのリクエストが増えること、二次レート制限に当たった後も `/runpr` のステップ 3 が約 30 秒ごとに呼び直すこと、使うメモリの最大値が増えることである。理由: 同時に走る読み取りは 3 つで、二次レート制限の数で示された上限を大きく下回る。また、出力の契約と `/runpr` の手順を変えずに進められる。`/runpr` の呼び直しの間隔を見直す案も示したが、人は推奨どおり受け入れることを選んだ。ADR: なし（このタスクの中で閉じる）。
-   **プロトコル番号と ADR-0014:** 3 つの読み取りを同時に進めると、`gh` の呼び出しの順序が変わり、失敗したときの回数が増える。[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 3 と `docs/dev/conventions/dev_tools.md` の「Rule 4」は、ネットワークに触れるコマンドの回数と順序を変える変更を、契約を変える変更としていた。本タスクは、この 2 つに例外を設ける。1 つのサブコマンドがすでに行っている、読み取りだけの `gh` の呼び出しを同時に進める変更は、読み取る先・呼び方・どの読み取りも成功したときの回数を変えなければ、契約を変えない。理由: 読み取りの種類も読む先も変わらず、`CLAUDE.md`「Tool Execution Safety」の承認の及ぶ範囲が変わらない。契約の変更として扱いプロトコル番号を上げる案も示したが、利用者に道具の入れ直しを求めるだけなので、人は例外を設けることを選んだ（受け渡しのレビューの指摘による）。ADR: [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)（既存の ADR の決定を変えるので重大な決定であり、本 PR で決定 3、採らなかった案、経緯を更新する）。
-   **速くなったことの確かめ方:** 3 つの読み取りが同時に進むことで確かめ（AC-01）、秒数の上限は受け入れ基準にしない。実際の PR での所要時間の測定は、参考の記録にとどめる（4.1）。理由: 秒数はネットワークと GitHub の状態で揺れ、受け入れ基準として安定して確かめられない。人は推奨どおりに選んだ。ADR: なし（確かめ方の選択はこのタスクの中で閉じる）。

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
-   **1 つのエンドポイントの中のページを同時に読むこと。** 理由: issue が提案するのは 3 つのエンドポイントの間の並列化だけである。
-   **`repo` と `user` の段を、3 つの読み取りと同時に進めること。** 理由: 3 つの読み取りのリクエストには、`repo` の段のリポジトリ名が必要である（`mentions.go:210`）。`user` の段で得た `login` は、リクエストではなく項目の分類に使う（同 :217-233）ので、同時に進めることもできる。しかし、issue が提案するのは 3〜5 の段の並列化だけであり、段の順序を今のまま保つ。
-   **`mentions` 以外のサブコマンド（`review-state`・`ci-checks`・`interaction-limits` など）の読み取りの並列化。** 理由: issue が求めるのは `mentions` だけである。
-   **`/runpr` と `/fixpr` のモデルの往復の回数を減らすこと。** issue の備考のとおり、`/runpr` 全体の遅さの主因はモデルの往復の回数である。しかし、本タスクが扱うのは `mentions` の読み取りの時間だけである。
-   **プロトコル番号を上げること。** 理由: 引数・出力・終了コードを変えず、`gh` の呼び出しの変更は ADR-0014 の例外に当たるためである（§1「要件定義の際に決めたこと」、F-003）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 3 つの読み取りを同時に進める

`fixprguard mentions` は、`repo` と `user` の段を読み終えた後、会話コメント・行コメント・PR レビューの 3 つのエンドポイントの読み取りを、互いの終わりを待たずに始める。

**Acceptance Criteria**:
-   **AC-01**: 読み取りが始まるとは 1 ページ目の `gh` を起動することであり、終わるとは最後のページの `gh` か、失敗したページの `gh` が戻ることである。`repo` と `user` の段がどちらも成功したとき、3 つのエンドポイントの読み取りは、どれもほかの読み取りが終わるのを待たずに始まる。たとえば、3 つの読み取りの 1 ページ目の `gh` がどれも戻らない間に、3 つとも起動される。ただし、ほかの段の失敗を受けて中断された読み取り（AC-11）は始まらないことがある。同時に走る `gh` は 3 つまでである。1 つのエンドポイントの中のページは、これまでどおり 1 ページ目から順に読む。
-   **AC-02**: `repo` と `user` の段は、これまでどおり 3 つの読み取りより前に、この順に読む。`repo` の段が失敗したときは `stage` を `repo` として返し、`user` の段も 3 つのエンドポイントも読まない。`user` の段が失敗したときは `stage` を `user` として返し、3 つのエンドポイントを読み始めない。

#### F-002: 直列のときと同じ結果

`fixprguard mentions` の結果は、各エンドポイントの読み取りの結果（成功して読んだ項目、または失敗とその理由）が同じなら、3 つの読み取りがどの順に終わっても、直列のときと同じである。

**Acceptance Criteria**:
-   **AC-03**: 3 つの読み取りがどれも成功したとき、標準出力は、直列のときとバイト単位で一致する JSON である。`mentions` の順序は `issue-comment` → `line-comment` → `review` で、各発生元の中は API が返した順である。3 つの読み取りが終わった順（たとえば PR レビューが最初に終わり、会話コメントが最後に終わる）によらない。
-   **AC-04**: 3 つの読み取りのうち 1 つだけが失敗したとき、出力の `state` は `unreadable`、`stage` は失敗した段（`issue-comments`・`line-comments`・`reviews` のどれか）、`reason` は今と同じ判定（`call-failed`・`rejected`・`limit`）、`mentions` は空配列である。ほかの 2 つの読み取りで見つかった項目は出力に含まれない。
-   **AC-05**: 3 つの読み取りのうち 2 つ以上が失敗したとき、`stage` は失敗した段のうち `issue-comments` → `line-comments` → `reviews` の順で最初の段であり、`reason` はその段の判定である。どの読み取りが先に終わったかによらない。`state` と `mentions` は AC-04 と同じである。
-   **AC-06**: `stage` として返す段の `reason` は、その段の読み取りが失敗して終わった時点で決まる。その時点で呼び出し全体の期限（2 分）を過ぎていれば `call-failed`、そうでなければ失敗そのものの理由である。その後にほかの読み取りを待つ間に期限を過ぎても、またほかの段が失敗しても、返す `reason` は変わらない。期限は今と同じく、呼び出し全体で 1 つ（2 分）である。
-   **AC-07**: AC-04 と AC-05 のどの場合も、コメントや PR レビューの本文は、出力にもエラーにも現れない（今と同じ）。
-   **AC-11**: ほかの段の失敗を受けて `fixprguard` 自身が中断した読み取りは、`stage` として返さず、AC-05 の「失敗した段」にも数えない。返す `stage` と `reason` は、各読み取りが中断されなかった場合に得る結果を直列の順に並べて見たとき、直列のときが返すものと同じである。直列のときなら、順が前の段の失敗のために始まらない読み取りがある。その読み取りの結果は、返す `stage` と `reason` を変えない。
-   **AC-12**: `mentions` が結果を返す時点で、それが起動した `gh` はどれも戻っている。成功・失敗・期限切れのどの場合も同じである。期限を過ぎて終わらない読み取りがあっても、`mentions` は今と同じく期限の後に中断して `unreadable` を返す（中断した `gh` の後始末にかかる時間は、今の `gh` の起動の仕組みのまま変えない）。

#### F-003: 外から見える契約を変えない

`fixprguard mentions` の引数・出力のメンバ・終了コード・プロトコル番号は変えない。`fixprguard_guide.md` には、3 つの読み取りを同時に進めることと、2 つ以上の段が失敗したときの `stage` の決め方を書き足す。

**Acceptance Criteria**:
-   **AC-08**: 変更の前後の `fixprguard` のコードの差分は、`mentions` の 3 つの読み取りを進める処理（`internal/fixprguard` の中）と、テスト（AC-10、AC-13）に限る。`mentions` の引数を解析して出力と終了コードを決める `cmd/fixprguard` のテストでないコード、出力の型と JSON のメンバ名と値の定義（`internal/fixprguard/mentions.go:56-187`）、プロトコル番号の宣言（`internal/fixprguard/types.go:21`、今は `12`）は、この差分に含まれない。
-   **AC-09**: `docs/dev/guides/fixprguard_guide.md` の差分は、5 章 `mentions` の節への次の 2 点の追記に限る。(1) `repo` と `user` の段を読んだ後、3 つのエンドポイントを同時に読むこと。(2) 2 つ以上の段が失敗したときの `stage` と `reason` の決め方（AC-05、AC-06）。
-   **AC-10**: `mentions` と読み取りの部品（`reviewReader`）を共有する `review-state` の出力と終了コードは、同じ入力に対して変更の前後で同じである。`internal/fixprguard` と `cmd/fixprguard` の、`mentions` 以外を対象とする既存のテストは、変えずに通る。
-   **AC-13**: `mentions` の既存のテストの各事例（`internal/fixprguard/mentions_test.go` と `cmd/fixprguard` の `mentions` のテスト）は、入力と期待する結果（`state`・`reason`・`stage`・`mentions`、本文が出力とエラーに現れないことの確かめを含む）を変えずに残る。テストの変更は、偽の実行器の作りと呼び出し方の変更に限る。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   受け入れ基準は、3 つの読み取りが同時に進むこと（AC-01）とする。秒数の上限は設けない（§1「要件定義の際に決めたこと」）。
-   issue の見込みでは、`mentions` の 1 回は 8〜10 秒から 3〜4 秒程度に縮む。この見込みは確かめていない（§1「要件定義の際に決めたこと」）。`CLAUDE.md`「Performance」の「最適化する処理が経路全体の費用の小さな割合なら止める」に対する例外とその理由も、§1 の同じ項目に記す。
-   実装の後に、実際の PR で `mentions` の所要時間を測って記録してよい。ただし参考の記録であり、受け入れ基準ではない。GitHub を読む操作なので、測るときは人の承認を得る（`CLAUDE.md`「Tool Execution Safety」）。

### 4.2. セキュリティ (Security)

-   条件付きのガイド（`docs/dev/security.md`）: N/A。本タスクは、外部コマンドとしての `yt-dlp`、API キー、キャッシュのディレクトリ、LLM API への送信、プロンプトや記事への信頼できない文字列の埋め込みのどれにも触れない（`.claude/commands/_context.md`「Conditional-guide trigger」）。
-   信頼できない入力: 3 つのエンドポイントの応答（`gh api --include` の出力）は信頼できない入力である。受け付ける形、拒否の理由（`rejected`・`limit`・`call-failed`）、件数の上限（各エンドポイント 3000 件）、応答の大きさの上限、読むメンバ（会話コメントと行コメントは `id`・`user`・`body`・`created_at`・`updated_at`・`html_url`、PR レビューは `id`・`user`・`body`・`submitted_at`・`html_url`）は、今の仕様（`fixprguard_guide.md` の 5 章 `mentions`、タスク 0122 の設計書）のまま変えない。標準ライブラリが黙って直す・捨てる・無視する入力を拒否する厳格な JSON 検査（`internal/strictjson`）も変えない。本タスクが変えるのは、3 つの読み取りを進める順序だけである。
-   部分結果を返さないこと、本文を出力にもエラーにも出さないことは、AC-04、AC-05、AC-07 で保つ。止める判断を緩めないことは、AC-04 と AC-05 で保つ。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   呼び出し全体の期限（2 分）は変えない（AC-06）。
-   同時に走る `gh` は 3 つまでとする（AC-01）。GitHub の二次レート制限との関係は、§1「要件定義の際に決めたこと」のとおりである。
-   3 つの読み取りのどれかが期限まで終わらない場合も、呼び出しは期限の後に `unreadable` を返して終わる（今と同じ、AC-12）。
-   次の 3 つの影響を受け入れる（§1「要件定義の際に決めたこと」）。
    -   **失敗のときの読み取りの量。** 直列のときは、ある段が失敗すると後の段を読まない。同時に進めると、ほかの読み取りの一部または全部を読むので、失敗のときの GitHub へのリクエストが増える。二次レート制限に当たったときも同じである。
    -   **制限に当たった後の呼び直し。** `/runpr` のステップ 3 は、`mentions` の `call-failed` で約 30 秒ごとに呼び直し、約 15 分続けば止まる（`.claude/commands/runpr.md:568-573`）。GitHub は、`retry-after` がなければ少なくとも 1 分待つよう勧めているが、この間隔は変えない。ステップ 4 と直接実行した `/fixpr` は、`call-failed` ですぐに止まる（`runpr.md:934-938`、`fixpr.md:450-452`）。
    -   **使うメモリの最大値。** 実行中の `gh` の出力は、標準出力と標準エラー出力のそれぞれ最大 32 MiB まで保持する（`cmd/fixprguard/main.go:41-43`）。1 ページの応答の大きさの上限（16 MiB、`internal/fixprguard/threads.go:26`）を確かめるのは、`gh` が戻った後である。同時に進めると、これを最大で 3 つの読み取りが同時に持つ。

### 4.4. 互換性 (Compatibility)

-   引数・出力・終了コード・プロトコル番号を変えない（AC-08）。`/runpr`・`/fixpr` の手順と、そこに書かれた `--protocol` の値は変えない。
-   macOS と Linux のどちらでも、今と同じく動く。これは制約であり、受け入れ基準として別に確かめない。

### 4.5. 保守性 (Maintainability)

-   同時に進める処理は `PRMentions` の中に閉じ、`review-state` などが共有する読み取りの部品の振る舞いを変えない（AC-10）。
-   `CLAUDE.md`「Performance」に従う。本タスクは、正しさについて満たすべき条件（同時に進めた結果が直列のときと一致すること）を足す最適化である。その条件をコミットのメッセージに書き、テストで固定する。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   外部の依存を足さない。並列化は Go の標準ライブラリで行う（`CLAUDE.md`「Dependencies」）。
-   `fixprguard` はインストール型ツールで、人がインストールし、エージェントはインストールもビルドもしない（`CLAUDE.md`「Tool Execution Safety」）。本タスクはプロトコル番号を上げないので、マージの後に人が `main` から再インストールすれば、新しい振る舞いになる。

## 6. 用語集 (Glossary)

-   用語は `docs/translation_glossary.md` と統一する。
-   **段（`stage`）:** `mentions` の出力の `stage` が示す、読み取りの単位（`repo`・`user`・`issue-comments`・`line-comments`・`reviews`）。`fixprguard_guide.md` の 5 章 `mentions` の「段」の表と同じ意味で使う。用語集にはない、この節に限る語であり、パイプラインの「ステージ」とは別のものである。
-   **3 つの読み取り:** 会話コメント（`issues/<n>/comments`）・行コメント（`pulls/<n>/comments`）・PR レビュー（`pulls/<n>/reviews`）のそれぞれの全ページの読み取り。段の `issue-comments`・`line-comments`・`reviews` に当たる。
-   **直列のとき:** 本タスクの前の `PRMentions` の動作。3 つの読み取りを `issue-comments` → `line-comments` → `reviews` の順に 1 つずつ読み、失敗した時点で後の読み取りをしない。

## 変更履歴

- 2026-12-09 承認（isseis、#1385）
