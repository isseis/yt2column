# 要件定義書：/fixpr が fixprguard finish を呼び出し元の制限時間に止められない形で実行する

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`/fixpr` がガードツール `fixprguard` の `finish` サブコマンドを、呼び出し元の制限時間（ハーネスがシェル実行のコマンドに掛ける制限時間）に止められない形で実行するための要件を定める。

**背景:**

タスク 0144（[#1252](https://github.com/isseis/yt2column/issues/1252)）は、`fixprguard finish` が実行する `git commit` の制限時間を 2 分から 30 分に延ばす（[0144 要件定義書](../0144_fixprguard_commit_timeout/01_requirements.md) の F-001）。`finish` は `make fmt`・`make test`・`make lint` を各 30 分の制限時間で実行する（`internal/fixprguard/worktree.go:25`）。そのため、0144 の後の `finish` 全体の時間は、最悪で 2 時間を超えうる（F-001 の「`finish` の最悪の時間」）。

一方、`/fixpr` の Phase 4 は、`finish` を実行するときの制限時間も、バックグラウンドで実行するかどうかも定めていない（`.claude/commands/fixpr.md:860-861`）。各ハーネスのシェル実行には制限時間がある。

- **Claude Code:** Bash ツールの前景の実行は、既定 2 分、最大 10 分である（本書を書いたセッションの Bash ツールの説明による。`.claude/commands/mergemain.md:276` も前景の 10 分の制限時間を前提にしている。AC-09 の実測で確かめる）。制限時間に達したコマンドをバックグラウンドに移すことがあるかは確かめていない（`mergemain.md:276-281` はその場合を想定している）。
- **OpenCode:** シェルの前景の実行は、既定 2 分である（[OpenCode のツールの文書](https://opencode.ai/v2/docs/tools/)）。最大値とバックグラウンド実行の有無は、本書の作成時点では確かめていない。
- **Antigravity:** `run_command` の制限時間の扱いは、ハーネスのアダプタ（`.claude/commands/_lib/harness-antigravity.md`）に書かれていない。

`/runpr` は、未解決のスレッドがある間 `/fixpr` を実行する（`.claude/commands/runpr.md:559-561`）。「Command routing」は `/runpr` を OpenCode に割り当てているので（`.claude/commands/_context.md:179`）、OpenCode は `/fixpr` の主な実行経路の 1 つである。

`finish` が呼び出し元の制限時間を超えて外から止められたときの結果は、止められた時点によって分かれる（0144 の [02_architecture.md](https://github.com/isseis/yt2column/pull/1262) の 4 章。PR #1262 は未マージで、本書はブランチ `isseis/0144-fixprguard-commit-timeout-02` のコミット `6adeb852` で確かめた）。

- **`make` の途中:** stage も commit も残らない。
- **commit の途中:**
  - stage が残りうる。
  - 残った `git commit` とフックのプロセスが、止められた後に commit を作ることがある。
  - その commit は `fixprguard` の commit の検証を通っていない。作業ツリーに変更が残らないので、次に `/fixpr` を実行したとき、`begin` がその commit を基準値に取り込み、その実行の push に含めてしまう。

0144 はこの危険を受け入れた。`fixprguard` にシグナルの処理は足さず、`/fixpr` のコマンドの定義も変えない。代わりに、利用ガイドに止められた後の確かめ方と片付け方を書く。`/fixpr` が `finish` を十分に長い制限時間で実行するようにする変更は、0144 の範囲の外とした（0144 の 02_architecture.md、「設計の際に決めたこと」）。本タスク（[#1263](https://github.com/isseis/yt2column/issues/1263)）は、それを扱う。

対応 issue: [#1263](https://github.com/isseis/yt2column/issues/1263)（前提: [#1252](https://github.com/isseis/yt2column/issues/1252)〔タスク 0144〕、関連: [#1262](https://github.com/isseis/yt2column/pull/1262)〔0144 のアーキテクチャ設計書〕）

**本書の記述範囲:** 本書は、観測可能な振る舞いを定める。

- 各ハーネスで `finish` が呼び出し元の制限時間に止められないこと。
- 止められたときに `/fixpr` が何をし、利用者に何を示すか。
- `finish` を実行している間に `/fixpr` がしないこと。

次の事項は、アーキテクチャ設計書（`02_architecture.md`）に委ね、[design_handoff.md](design_handoff.md) に申し送る。

- 各ハーネスで使う実行の方法（バックグラウンドでの実行か、前景で制限時間を指定するか）。
- ハーネスの振る舞いの実測の方法。
- `finish` の出力の受け取り方。
- 抽象操作を足すかどうか。
- 検証の方法。

**issue #1263 で決めたこと:**

- **目的:** `/fixpr` が `fixprguard finish` を、呼び出し元の制限時間に止められない形で実行する。理由: 0144 の 30 分が実際の上限として効くのは、呼び出し元が `finish` を止めない場合だけであるため。
- **方式の候補:** issue は 2 つの案を挙げている。案 1 は、バックグラウンドで実行して終了の通知を待つ案で、issue の推奨である。issue は、案 1 なら 30 分の最悪の場合にも対応できるとする。案 2 は、前景で実行して制限時間に最大値（10 分）を指定する案で、issue は 30 分の最悪の場合には届かないとする。issue の「30 分の最悪の場合」は、commit の制限時間を指す issue の表現である（本書は `finish` 全体の最悪の時間を F-001 で定める）。どちらを採るかは、ハーネスごとに設計で決める（下の「要件定義の際に決めたこと」の「前提の確かめ方」）。
- **ハーネスによらない書き方:** 必要なら、`.claude/commands/_lib/harness.md` の抽象操作と各アダプタでの対応を検討する。理由: コマンドの手順の正本を 1 か所に保つため（[ADR-0055](../../dev/adr/0055-harness-independent-commands.md)）。

**要件定義の際に決めたこと（2026-12-01）:**

- **進め方:** 通常の進め方（`full`）で進める。
  - 除外の判定: 簡易な進め方の除外対象と判定した。[requirements_process.md](../../dev/conventions/requirements_process.md)（「Simple Process」→「Excluded changes」）の基準、つまり開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に関わる変更かどうかに照らした。本タスクは `fixprguard` を変えないが、`/fixpr` が `fixprguard finish` をどう実行し、その間に何をしないかを変える。これはガードの前提に関わるかどうか迷う変更であり、迷うときは除外とする規則に従った。
  - 推奨の理由: 変更が `/fixpr` と 3 つのハーネスの扱いにまたがる。ハーネスの振る舞いという、確かめていない前提がある。
  - 利用者は推奨どおり通常の進め方を選んだ。
  - ADR の判断: なし。本タスクの進め方の選択であり、ほかのタスクや構成要素を縛らないため。
- **対象のハーネス:** Claude Code・OpenCode・Antigravity の 3 つすべてを対象にする。
  - 理由: `/fixpr` の主な実行経路は、`/runpr` から呼ばれる OpenCode である（`.claude/commands/_context.md:179`）。Claude Code だけを対象にすると、主な経路の危険が残る。
  - 採らなかった案: Claude Code と OpenCode だけを対象にする案。Claude Code だけを対象にする案。
  - ADR の判断: なし。`/fixpr` の手順の範囲の選択で、ほかの構成要素を縛らないため。
- **`finish` の最悪の時間に届かないハーネスの扱い:** そのハーネスで使える最も長い制限時間で `finish` を実行する。それでも止められたと分かったときは、`/fixpr` は止まり、止められた後の確かめ方と片付け方を利用者に案内する（F-002）。
  - 理由: `/runpr` の主な経路である OpenCode で `/fixpr` を使えなくすると、運用が止まる。多くの `/fixpr` の実行は最悪の場合よりずっと短く終わるので、最も長い制限時間で実行すれば足りることが多い。止められたときは、0144 がガイドに書く片付け方で利用者が片付けられる。
  - 採らなかった案: そのハーネスでは `finish` を実行せずに止まる案（OpenCode の経路の `/runpr` が止まる）。最も長い制限時間で実行するだけで、止められたことの検出と案内を要件にしない案（検証されていない commit が次の `/fixpr` の実行の push に入る危険が残る）。
  - ADR の判断: なし。`/fixpr` の手順の中で閉じる判断であるため。
- **前提の確かめ方:** 各ハーネスの前景の制限時間の既定値と最大値、バックグラウンド実行の有無、バックグラウンドで実行したコマンドに制限時間が掛かるかどうかは、設計の段階で実測して確かめる。実測の結果は `02_architecture.md` に記録する（AC-09）。
  - 理由: ハーネスの振る舞いは、文書が乏しいか（OpenCode・Antigravity）、版によって変わりうる。前提を誤ると、方式の選択そのものが無効になる。実測には、10 分を超えるコマンドを各ハーネスで実行する時間がかかる。要件として何を確かめるかを定めれば足り、要件定義の前に実測する必要はない。
  - 採らなかった案: 要件定義の前に実測する案（時間がかかり、要件の内容は実測の結果によらない）。実測せずに文書を信じる案（誤っていた場合に実装の段階で手戻りになる）。
  - ADR の判断: なし。本タスクの検証の進め方の選択であるため。
- **`/fixpr` 自身の待ち時間の上限:** `/fixpr` は、`finish` の終了を待つ時間に自分の上限を持たない。
  - 理由: `fixprguard` は、`make` の各ターゲット・`git commit`・ほかの `git` 呼び出しにそれぞれ制限時間を掛けて、自分で止まる（0144 の 02_architecture.md の 1 章）。そのため、`finish` はいずれ終わる。`/fixpr` が別の上限で `finish` を止めると、本タスクが防ぎたい「外から止められる」ことをそのまま起こしてしまう。
  - 採らなかった案: `/fixpr` が上限（例: 2 時間）を持ち、超えたら止まって案内する案。
  - ADR の判断: なし。`/fixpr` の手順の中で閉じる判断であるため。
- **対象の呼び出し:** 対象は `fixprguard finish` だけとする。
  - 理由: issue の範囲であり、`make` と `git commit` で長い時間がかかりうるのは `finish` だけである。ほかの呼び出し（`begin`・`inspect`・`push` など）は `make` を実行しない。それらは `git` と `gh` の呼び出しをそれぞれ 2 分の制限時間で行う（`internal/fixprguard/gitstate.go:26`、`internal/fixprguard/github.go:23`）。合計がハーネスの前景の既定値を超えることはありうるが、超えた記録はない。
  - 採らなかった案: `/fixpr` のすべての `fixprguard` 呼び出しを対象にする案。
  - ADR の判断: なし。本タスクの範囲の選択であるため。
- **0144 との順序:** 本タスクの実装は、0144 がガイド（[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md)）に止められた後の確かめ方と片付け方を足し、それが `main` に入った後に行う。要件定義書と設計書は 0144 と並行して進めてよい。
  - 理由: F-002 で `/fixpr` が案内する先は、0144 がガイドに書く確かめ方と片付け方である。案内先が `main` にない状態で実装すると、案内先を本タスクで書くか、後で直す必要が生じる。
  - 採らなかった案: 順序を問わない案。
  - ADR の判断: なし。本タスクの実装の順序の選択であるため。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- どのハーネスで `/fixpr` を実行しても、`fixprguard finish` が呼び出し元の制限時間に止められず、`fixprguard` 自身の制限時間で終わるまで実行されるようにする。ハーネスの制約で届かない場合は、できるだけ長く実行されるようにする。
- それでも `finish` が外から止められたときに、`/fixpr` が先に進まず、利用者が止められた後の確かめ方と片付け方を知ることができるようにする。

### 2.2. スコープ (In Scope)

- `/fixpr` の Phase 4 で `fixprguard finish` を実行する方法（F-001）。
- `finish` が外から止められたときの `/fixpr` の振る舞いと案内（F-002）。
- 各ハーネスのシェル実行の制限時間とバックグラウンド実行の振る舞いの実測と、その記録（F-003）。
- 上の変更に伴う、ハーネスの文書（`.claude/commands/_lib/harness.md` の抽象操作と OpenCode Fallback Rules、Claude Code と Antigravity のアダプタ）の変更。変えるかどうかと、どう変えるかは設計で決める。

### 2.3. スコープ外 (Out of Scope)

- **`fixprguard` の変更:** `fixprguard` のサブコマンド・制限時間・出力・プロトコル番号は変えない。シグナルの処理も足さない。理由: 0144 がシグナルの処理を足さないと決めた（0144 の 02_architecture.md、「設計の際に決めたこと」）。本タスクは呼び出し元の側で扱う。
- **`finish` 以外の `fixprguard` 呼び出し:** `begin`・`inspect`・`push`・`check`・`push-review` などの実行の方法は変えない。理由: 上の「対象の呼び出し」。
- **ほかのコマンドの長い実行:** `/runplan`・`/mergemain`・`/runpr` が実行する `make test` などの制限時間は扱わない。理由: issue の範囲外であり、`fixprguard` の commit の途中で止められる危険とは別の問題であるため。
- **止められた後の確かめ方と片付け方の手順そのもの:** 手順はガイドに 0144 が書く。本タスクは、`/fixpr` がその手順へ案内することだけを扱う。理由: 手順の正本をガイドの 1 か所に保つため。
- **`/fixpr` の待ち時間の上限:** `/fixpr` は自分の上限を持たない。理由: 上の「`/fixpr` 自身の待ち時間の上限」。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 呼び出し元の制限時間に止められない `finish` の実行

`/fixpr` の Phase 4 は、`fixprguard finish` を、呼び出し元の制限時間に止められない形で実行する。`finish` が終わるまで待ち、その出力（標準出力の JSON と終了コード）を、今と同じ規則（`.claude/commands/fixpr.md` の Phase 4）で読む。

本書では、`finish` の最悪の時間を、`fixprguard` 自身の制限時間だけで `finish` が終わるまでの最長の時間とする。`make` の 3 つのターゲット（各 30 分）と `git commit`（0144 の後は 30 分）の合計 120 分に、ほかの `git` 呼び出し（各 2 分）の時間を加えた時間であり、2 時間を超える。ハーネスがコマンドの実行に制限時間を掛けない方法は、`finish` の最悪の時間まで待てる方法に当たる。

**Acceptance Criteria**:

- **AC-01**: `finish` の最悪の時間まで待てる方法があるハーネスでは、`/fixpr` はその方法で `finish` を実行する。`finish` の実行に、`finish` の最悪の時間より短い呼び出し元の制限時間が掛かることはない。
- **AC-02**: `finish` の最悪の時間まで待てる方法がないハーネスでは、`/fixpr` はそのハーネスで使える最も長い制限時間で `finish` を実行する。既定値より長い制限時間を指定できるハーネスでは、既定の制限時間で実行することはない。制限時間を指定できず、バックグラウンド実行もないハーネスは、既定の制限時間のまま AC-02 に当たる。
- **AC-03**: `/fixpr` は、`finish` が終わるまで、待つこと以外に何もしない。具体的には、作業ツリー・git の状態・GitHub を変える操作をせず、Phase 4 の次の手順（push）にも Phase 4.5・5・6 にも進まない。次のものは、待つことに含む。`finish` が終わったかを知るための読み取りと、その出力を読むための読み取り（どちらも何も変えない）、および利用者への表示である。
- **AC-04**: `finish` が終わったときは、ハーネスによらず、`/fixpr` は今の Phase 4 と同じ規則で `finish` の出力（標準出力の JSON と終了コード）を読み、その後の手順（commit が作られたときの push、停止の報告、終了コード `2` の扱い）を進める。
- **AC-05**: `/fixpr` が `finish` を待つ時間に、`/fixpr` 自身の上限はない。`finish` が終わるか、ハーネスに止められるまで待つ。

#### F-002: `finish` が外から止められたときの停止と案内

呼び出し元の制限時間などで `finish` が外から止められたとき、または `finish` が終わったかどうかを `/fixpr` が確かめられないとき、`/fixpr` は先に進まずに止まる。そのうえで、止められた後の確かめ方と片付け方を利用者に案内する。

**Acceptance Criteria**:

- **AC-06**: `/fixpr` は、次のどれかのときに Phase 4 が失敗したものとして止まる。このとき、push・Phase 4.5・5・6 を実行しない。
  - `finish` が呼び出し元の制限時間などで外から止められたと、ハーネスが示したとき。
  - ハーネスが `finish` を前景からバックグラウンドに移したと示し、その終わりを待てないとき。
  - `finish` の終了コードを得られなかったとき。
  - 終了コードが `0`・`1`・`2` のどれでもないとき（シグナルによる終了を含む）。
  - 終了コード `0` または `1` なのに、標準出力の JSON を読めなかったとき。

  `/fixpr` の最終報告（日本語）は、次を含む。
  - `finish` が外から止められたこと、または終わったかどうかを確かめられなかったこと。
  - `git commit` とフックのプロセスが残って動き続け、後から commit を作ることがあること。
  - 次に `/fixpr` を実行する前に、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) の止められた後の確かめ方と片付け方（0144 が書く箇所）に従って確かめ、片付けること。報告は、その箇所の節の番号と見出しを示す。
- **AC-07**: AC-06 で止まった後、`/fixpr` は自分で片付けをしない。`git reset`・`git commit`・stage の取り消しなどをせず、作業ツリーと git の状態を、止まった時点のまま利用者に渡す。
- **AC-08**: `/runpr` から呼ばれた `/fixpr` が AC-06 で止まったときは、`/runpr` は今と同じく、`/fixpr` が止まったものとして止まる（`.claude/commands/runpr.md:572-576`）。`/fixpr` を再び実行することも、step 4 に進むこともしない。

#### F-003: ハーネスの振る舞いの実測と記録

AC-01 と AC-02 のどちらをどのハーネスに当てはめるかは、各ハーネスの振る舞いを設計の段階で実測して決める。

**Acceptance Criteria**:

- **AC-09**: `02_architecture.md` は、Claude Code・OpenCode・Antigravity のそれぞれについて、次の 5 点を記録する。それぞれに、実測した日付、ハーネスの版（取れる場合）、実測の方法を添える。
  1. シェル実行の前景の制限時間の既定値と最大値。
  2. バックグラウンド実行があるか。ある場合、それに制限時間が掛かるか。
  3. 制限時間に達したときに、コマンドを止めるか、バックグラウンドに移すか。
  4. コマンドが終わったことを、セッションがどう知るか。
  5. そのハーネスが AC-01 と AC-02 のどちらに当たるか。
- **AC-10**: AC-02 に当たるハーネスがある場合、そのハーネスで `finish` の最悪の時間まで待てないことと、そのとき AC-06 で止まって案内することが、`/fixpr` を実行する人の読む文書に書かれている。`/fixpr` の手順か、それが参照するハーネスの文書か、ガイドのどれかである。

### 3.2. 信頼できない入力の境界 (Untrusted Input Boundaries)

N/A。理由: 本タスクは、新しい外部入力の境界を足さず、既存の境界も変えない。`/fixpr` が読む `finish` の出力は、今と同じ `fixprguard` の標準出力の JSON と終了コードであり、読む規則も変えない（AC-04）。ハーネスが示す「止められた」「終わった」という情報は、ハーネスの組み込みツールの結果であり、外部の人が書いたテキストではない。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- `finish` が呼び出し元の制限時間より短く終わる通常の実行で、`/fixpr` の Phase 4 の所要時間に足してよいのは、`finish` の終了を知るまでの遅れ（ハーネスの通知の仕組みによる遅れ）だけである。待つ間に、別の処理の時間を足さない。この点は、PR レビューで手順を読んで確かめる（`manual`）。

### 4.2. セキュリティ (Security)

- **`docs/dev/security.md` の適用:** N/A。本タスクは、開発コマンド `/fixpr` が開発ツール `fixprguard` を実行する方法の変更に限られる。`yt-dlp` の起動、API キーの扱い、キャッシュの読み書き、LLM API の通信、プロンプトや記事への信頼できないテキストの埋め込みのどれにも当たらない。
- **開発ツールのガードの維持（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）:**
  - `finish` を実行している間、`/fixpr` は作業ツリーと git の状態を変えない（AC-03）。`finish` は、作業ツリーが判定した集合と一致することを build checks の前と後で確かめる（[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md) 7.1 の表）。セッションがその間に作業ツリーを変えないことは、この確認の前提である。
  - `finish` の出力の読み方と、その後の手順（push は `fixprguard push` だけで行うことなど）は変えない（AC-04）。
  - `finish` の出力をファイルに書き出して受け取る方法を設計で採る場合、そのファイルは作業ツリーの外に置く（`.claude/commands/fixpr.md` の「The guard tool」の、ツールのために書くファイルの規則と同じ。[design_handoff.md](design_handoff.md) H-03）。
- **残余リスク:**
  - AC-02 に当たるハーネスでは、`finish` が最も長い制限時間を超えると、外から止められる危険が残る。そのときは AC-06 で止まって案内する。利用者が案内に従わずに次の `/fixpr` を実行すると、検証されていない commit が push に含まれうる。これは 0144 が受け入れた危険と同じである。
  - ハーネスが `finish` を止めたことを示さず、`/fixpr` が終わったと誤って判断する場合は、本書の要件では防げない。AC-09 の実測で、各ハーネスが止めたことをどう示すかを確かめる。
  - バックグラウンドで `finish` を実行している間に、利用者がセッションを終えたり、会話を消したり（`/clear` など）すると、`finish` が止められるか、結果を受け取る側がなくなりうる。このとき `/fixpr` は AC-06 の案内を出せない。待つ間に利用者へ何を示すか、待つ間の利用者の入力をどう扱うかは、設計で決める（[design_handoff.md](design_handoff.md) H-06）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- バックグラウンドで実行する場合も、`finish` は `/fixpr` の 1 回の実行につき 1 回だけ実行する。同じ実行で `finish` を二重に実行しない。ただし、今の Phase 4 が定める、終了コード `2` の後に `--body-file` なしでやり直す場合（`.claude/commands/fixpr.md:881-892`）を除く。

### 4.4. 互換性 (Compatibility)

- `fixprguard` の CLI 契約（サブコマンド・フラグ・JSON 出力・終了コード・プロトコル番号）を変えない。`/fixpr` が `finish` に渡す引数は今と同じである。
- macOS と Linux の両方で動作する。

### 4.5. 保守性 (Maintainability)

- ハーネスに固有の操作（バックグラウンド実行、制限時間の指定、終了の通知の受け取り）は、コマンドの定義の本文に直接書かず、ハーネスの文書の抽象操作か、その各ハーネスでの対応（Claude Code と Antigravity のアダプタ、OpenCode Fallback Rules）として書く（[ADR-0055](../../dev/adr/0055-harness-independent-commands.md)）。抽象操作を足すか、既存の `shell-run` の説明を広げるかは、設計で決める（[design_handoff.md](design_handoff.md) H-02）。

## 5. 制約条件 (Constraints)

- [project_overview.md](../../dev/project_overview.md) の「決定済みの方針」「前提・制約」と、[dev_tools.md](../../dev/conventions/dev_tools.md) の規則に従う。
- 本タスクの実装は、0144 がガイドに止められた後の確かめ方と片付け方を足し、それが `main` に入った後に行う（「要件定義の際に決めたこと」の「0144 との順序」）。
- `CLAUDE.md` の「Tool Execution Safety」と `dev_tools.md` Rule 5 に従い、エージェントは `fixprguard` のインストールもビルドもしない。
- 文書を読むテストを足す、または変える場合は、`CLAUDE.md` の「Testing Strategy」の文書テストの規則に従う。`fixprguard` の呼び出し箇所は、例外として、テストで確かめる対象である。
- 外部依存（Go モジュールや外部ツール）を足さない。
- 本タスクでは一時スクリプト（`_checks/`）を求めない。

## 6. 用語集 (Glossary)

- **ガードツール:** `/fixpr` と `/runpr` が、判定・確認・commit・push・GitHub への書き込みを任せる開発ツール `fixprguard`。
- **呼び出し元の制限時間:** ハーネスがシェル実行のコマンドに掛ける制限時間。`fixprguard` が自分の内部で掛ける制限時間とは別のものである。
- **`finish` の最悪の時間:** `fixprguard` 自身の制限時間だけで `finish` が終わるまでの最長の時間（F-001）。
- **外から止められる:** `finish` のプロセスが、`fixprguard` 自身の判断ではなく、呼び出し元（ハーネスなど）によって止められること。
- **ハーネス:** 開発コマンドを実行するエージェントの実行環境。Claude Code・OpenCode・Antigravity（[ADR-0055](../../dev/adr/0055-harness-independent-commands.md)）。
- 用語は [translation_glossary.md](../../translation_glossary.md) と統一する。
