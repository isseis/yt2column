# アーキテクチャ設計書：/relayreview の受け渡しの識別子を短くする

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-23 |
| Review date | 2026-12-23 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）を満たす設計を定める。受け渡しの識別子が持つ基準値などの値を、git のディレクトリに置く「基準値の記録」に移し、識別子には、それらの値の代わりに記録の要約値を入れる。「記録の要約値」は、記録の SHA-256 の先頭 128 ビットを指す。用語は要件の 6 章に従う。「識別子」とだけ書くときは、受け渡しの識別子を指す。

本書が引用する `file:line` は、コミット `f138cd442` のものである。

### 1.1. 設計原則

-   **確かめた値に限った型での受け渡し:** 基準値は、基準値の記録を表す型が持つ。結果のフェーズでは、記録を確かめた後にだけこの型の値が得られる。識別子の型は基準値を持たないので、識別子だけから git の状態を比べることはできない。
-   **1 回読んだバイト列の使用:** 要約値の計算と値の読み取りは、メモリに読んだ同じバイト列に対して行う。確かめた後にファイルが書き換えられても、判定は変わらない。
-   **修復なしの停止:** 記録の異常は、どれも `record-changed` で止める。補って受け付けることはしない。
-   **今ある仕組みの利用:** 記録の書き込み、通常のファイルだけを開く処理、基準値の読み取り、git の状態の比べは、今の関数を使う（2.2）。

### 1.2. 設計の際に決めたこと（2026-12-23）

要件と申し送り（[design_handoff.md](design_handoff.md)。`H-01` などはその項目の番号）の範囲で、人に問う必要のある未決の決定はなかった。次の決定は、どれも `fixprguard` の中で閉じるので、ADR は作らない。基準値の記録を置くこと自体の決定は、[ADR-0060](../../dev/adr/0060-relay-review.md) の決定 9 と [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 2 にあり、本書はそれを変えない。

-   **記録の名前と形（H-01）:** 名前は `fixprguard-relay-<プロンプトの識別子>-baseline` とし、中身は値を `.` でつないだ 1 行とする（3.2）。記録だけの版は持たせない。記録の形は識別子の版で決まり、要約値の合わない記録は中身を解釈しないので、版を別に持っても判定に使う場面がないためである。
-   **識別子の中の書き方:** 要件 AC-01 の base64url は、標準ライブラリの `encoding/base64` で読み書きする。プロンプトの識別子の型は変えず、識別子を読むときに `relay-` と 16 進の形へ戻す（3.1）。記録やプロンプトのファイルの名前を作る処理は、今の形のまま使える。
-   **確かめる場所（H-02）:** 記録は、コマンドの入口（`cmd/fixprguard`）でなく、`internal/fixprguard` の各サブコマンドの処理の中で確かめる。要件 AC-05 は、引数で渡した文のファイルを確かめた後に記録を確かめることを求めており、その文のファイルは `internal/fixprguard` の中で読むためである（`internal/fixprguard/relay_finish.go:171`、`internal/fixprguard/relay_section.go:146`）。
-   **止まったときの `baseline` の渡し方（H-02）:** 確かめた基準値は、`internal/fixprguard` がエラーに添えて返す。今は `cmd/fixprguard` が識別子から基準値を取り出してエラーに添えている（`cmd/fixprguard/relay.go:25`）。変更後の識別子は基準値を持たないので、この方法は使えない。添える場所は 1 つの関数にまとめ、サブコマンドごとの付け忘れを防ぐ（3.3）。
-   **記録を書く順（H-05）:** 基準値の記録を先に書き、`-begin` の記録を最後に書く。申し送りの候補案は逆の順だった。`-begin` の記録は、取り込んでいないプロンプトがあることの印でもある（`internal/fixprguard/relay_prompt.go:369`）。最後に書けば、2 つの記録を書く間に強制終了しても、取り込めないプロンプトが、取り込んでいないプロンプトとして数えられることはない。
-   **`record-changed` の診断:** 標準エラーの 1 行の診断には、当たった条件を表す決まった語を添える（4.2）。要件 AC-07 の「出力」は標準出力の JSON を指すと読み、そこには `stop` の種類だけを示す。診断の語は、ほかの停止と同じく、調べる人のためのものである。手順の案内は、この語によって変えない。この読み方は要件に明記がなく、人の回答もないので、本書のレビューで確かめてもらう。

### 1.3. 概念モデル

次の図の矢印 A → B は、「A の値が B に入るか、B で使われる」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    STATE[("git の状態")]
    PROMPT[("プロンプトのファイル")]
    RP["relay-prompt"]
    REC[("基準値の記録")]
    TOKEN[("受け渡しの識別子")]
    USER["利用者"]
    TAKE["結果のフェーズの<br>6 つのサブコマンド"]

    STATE -->|"基準値"| RP
    PROMPT -->|"要約値"| RP
    RP -->|"基準値と要約値"| REC
    REC -->|"記録の要約値"| TOKEN
    TOKEN -->|"表示から写す"| USER
    USER -->|"引数で渡す"| TAKE
    REC -->|"要約値が一致したときだけ"| TAKE

    class STATE,PROMPT data
    class USER process
    class REC,TOKEN,RP,TAKE enhanced

    subgraph Legend["凡例"]
        L1[("変えないデータ")]
        L2["変えない要素"]
        L3["変えるか足す要素"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

識別子は、レビュアーが書き換えられない経路（利用者が写して渡す引数）を通る。基準値の記録は、レビュアーが書き換えられる場所にある。識別子に入れた要約値で記録を確かめるので、記録の中の値は、引数で渡した値と同じ強さで信頼できる。

### 1.4. ほかの設計書の方針との関係

本書は、[0154 設計書](../0154_relay_review/02_architecture.md) の次の方針を変える。

-   **フェーズの間の値の渡し方:** 同書の 1.1「フェーズの間の値は、ファイルと引数で渡す」と 3.1「受け渡しの識別子」は、基準値を識別子に入れ、状態のファイルから読み戻さないとする。本書は、基準値を記録から読む。識別子が基準値を持つ限り、762 文字の識別子を十分に短くできないためである。基準値を入れたままでは、要約値を切り詰める案と密な符号化の案でも足りないことは、要件の 1 章にある。引数の要約値と照合する読み方が、禁じられた読み戻しに当たらないことは、ADR-0014 の決定 2 が定めている。
-   **確かめる順:** 同書の 3.6.1 は、git の状態の比べを引数の確かめの直後に置き、状態の変化がほかの停止に隠れないようにしている。本書は、その前に記録の確かめを入れる。比べる基準値が、記録からしか得られないためである。これで弱くなる点は 5.3 に示す。
-   **照合の相手と出力の値の出どころ:** 同書の 3.6.1 は、プロンプトのファイルを識別子の要約値と照合する。3.10 は、`git-state-changed` の `baseline` を、識別子が含む基準値とする。本書では、どちらの値も、確かめた記録から取る。
-   **直すテスト:** 今の方針を確かめているテストは、7.4 に挙げる。

0154 の文書は、そのタスクの決定の記録なので直さない。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

次の図の実線の矢印 A → B は「A が B を呼ぶ」ことを、点線の矢印 A → B は「A が B を読むか書く」ことを表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    subgraph CMD["cmd/fixprguard"]
        CLI["relay.go<br>引数の読み取り"]
        OUT["main.go<br>振り分けと止まったときの出力"]
    end
    subgraph LIB["internal/fixprguard"]
        ENTRY["relay_prompt.go・relay_take.go・relay_finish.go・<br>relay_record.go・relay_section.go"]
        TOK["relay_token.go<br>RelayToken"]
        RBL["relay_baseline.go<br>relayBaselineRecord"]
        GS["gitstate.go・ignored.go<br>Baseline と記録の書き込み"]
    end
    GSP["internal/gitstate"]
    REC[("基準値の記録")]

    CLI --> TOK
    CLI --> ENTRY
    OUT --> CLI
    ENTRY --> TOK
    ENTRY --> RBL
    ENTRY --> GS
    RBL --> TOK
    RBL --> GS
    RBL --> GSP
    GS --> GSP
    RBL -.-> REC

    class GSP process
    class CLI,OUT,ENTRY,TOK,RBL,GS,REC enhanced

    subgraph Legend["凡例"]
        L1["変えない要素"]
        L2["変えるか足す要素"]
    end
    class L1 process
    class L2 enhanced
```

### 2.2. コンポーネントの配置

パッケージは増やさない。基準値の記録の読み書きは、`internal/fixprguard` の新しいファイル `relay_baseline.go` に集める。

今ある部品のうち、次のものを使う。

| 部品 | 使い方 |
|---|---|
| `writeRecordFile`（`internal/fixprguard/ignored.go:546`） | 基準値の記録を書く。一時ファイルに書いてから名前を変えるので、書きかけの記録は本来の名前に現れない |
| `locateGitDirs`（`internal/fixprguard/gitstate.go:271`） | `git` を起動せずに、worktree ごとの git のディレクトリを決める |
| `gitstate.OpenRegular`（`internal/gitstate/gitstate.go:140`） | リンクをたどらず、待たされずに開き、開いたファイルが通常のファイルであることを確かめる |
| `recordDigest`（`internal/fixprguard/ignored.go:496`） | プロンプトのファイルの SHA-256 をとる。基準値の記録の要約値には使わない（3.1） |
| `parseBaseline`・`Baseline.String`（`internal/fixprguard/gitstate.go`） | `rb4` の基準値を読み書きする。形も版も変えない |
| `relayGuard`・`compareRelayState`（`internal/fixprguard/relay_take.go:245`、`:257`） | git の状態を比べる。受け取る型だけを変える |

### 2.3. データの流れ

次の図は、プロンプトのフェーズと、結果のフェーズの代表として `relay-take` を示す。矢印は、呼び出しか読み書きと、その順を表す。

```mermaid
sequenceDiagram
    participant U as 利用者
    participant C as cmd/fixprguard
    participant W as Worktree
    participant D as git のディレクトリ
    participant G as git と gh

    U->>C: relay-prompt
    C->>W: RelayPrompt
    W->>G: 条件の確かめと基準値の読み取り
    W->>D: 基準値の記録を書く
    W->>D: -begin の記録を書く
    W-->>C: RelayToken
    C-->>U: token（38 文字）

    Note over U,D: レビュアーが結果のファイルを書く

    U->>C: relay-take PR token
    C->>C: ParseRelayToken
    C->>W: RelayTake
    W->>D: 基準値の記録を読み、要約値と形を確かめる
    alt 確かめに通らない
        W-->>C: ErrRecordChanged
        C-->>U: stop: record-changed
    else 確かめに通る
        W->>G: git の状態を記録の基準値と比べる
        W->>W: プロンプトのファイルを、記録の中の要約値と比べる
        W-->>C: 結果か、基準値を添えたエラー
        C-->>U: 出力
    end
```

## 3. コンポーネント設計 (Component Design)

### 3.1. 受け渡しの識別子

識別子は、次の 3 つの値を `.` でつないだ文字列である。

| 順 | 値 | 長さ |
|---|---|---|
| 1 | 識別子の版。`rt1` から `rt2` に上げる | 3 |
| 2 | プロンプトの識別子の乱数の部分（8 バイト） | 11 |
| 3 | 基準値の記録の SHA-256 の先頭 16 バイト | 22 |

2 と 3 は、base64url（詰め文字なし）で書く。区切りの 2 文字を合わせて 38 文字になる。

-   **使う文字:** ASCII の英数字・`.`・`-`・`_` である。`_` は変更後に加わる文字で、識別子の文字の確かめ（`internal/fixprguard/relay_token.go:183`）に加える。どれも、引用符なしでシェルに渡せる。版が先頭にあるので、識別子が `-` で始まって、オプションと読まれることはない。
-   **厳密な読み取り:** 2 と 3 は、決まった文字数で、余りのビットが 0 のものだけを受け付ける（`base64.RawURLEncoding.Strict()`）。`encoding/base64` は改行を読み飛ばすが、改行は先に文字の確かめで拒否される。1 つの値の書き方が 1 通りに決まるので、要約値は文字列のまま比べられる。形の誤りは、終了コード `2` で拒否する。
-   **プロンプトの識別子への戻し方:** 2 を読んだ 8 バイトを 16 進で書き、`relay-` を付けて `RelayPromptID` にする。8 バイトから `RelayPromptID` を作る処理は、`newRelayPromptID` と同じ関数にまとめる。利用者は、`relay-prompt` の出力の `promptId` で、識別子がどのプロンプトのものかを確かめられる。
-   **要約値の計算:** 記録の要約値を計算して書く関数は 1 つだけとし、書くときと確かめるときの両方で使う。切り詰める長さと書き方が、2 か所でずれないようにするためである。

-   **長さの上限（H-04）:** 1024 文字のままとする（`internal/fixprguard/relay_token.go:24`）。38 文字に近い値へ下げると、変更前の 762 文字の識別子が `token-stale` でなく、終了コード `2` で拒否される。
-   **古い識別子:** 版は、ほかの値より先に見る。版が `rt` と数字の形で `rt2` でなければ、`token-stale` で止まる。今の読み方と同じである（`internal/fixprguard/relay_token.go:116`）。
-   **版を上げる規則:** 基準値の記録の形か、記録が持つ基準値の版を変えるときは、識別子の版も上げる。この規則を、識別子の版の定数のコメントに書く（AC-10）。基準値の版の定数のコメントからも、この規則を指す。基準値の版だけを変える人が、識別子の版の定数を見ないことがあるためである。今は、基準値の版が違う識別子を `ParseRelayToken` が `token-stale` で止めている（`internal/fixprguard/relay_token.go:131`）が、変更後の識別子は基準値の版を持たないので、この確かめはなくなり、規則がその代わりになる。規則を守り忘れても、版の違う記録は形の確かめで `record-changed` になり、受け入れられない。
-   **不透明さ:** 識別子の形は、利用者向けの文書にも手順にも書かない。

### 3.2. 基準値の記録

#### 3.2.1. 場所と名前

worktree ごとの git のディレクトリに、`fixprguard-relay-<プロンプトの識別子>-baseline` の名前で置く。ファイルのモードは、ほかの記録と同じ `0600` である。

この名前は、今の処理と次のとおり両立する。

-   **残ったプロンプトの検出:** `checkOpenPrompts` は、`-begin` で終わる名前だけを見る（`internal/fixprguard/relay_prompt.go:369`）。基準値の記録は数えられない（AC-13）。
-   **後始末:** `removeRelayRecords` は、`-stop`・`-take`・`-begin` の 3 つを名前で指して消す（`internal/fixprguard/relay_section.go:281`）。基準値の記録は消えない（AC-11）。この関数は変えない。
-   **プロンプトごとの分離:** 名前がプロンプトの識別子を含むので、別のプロンプトの記録を書き換えない（AC-04）。

#### 3.2.2. 中身

次の値を `.` でつなぎ、末尾に LF を 1 つ付けた 1 行である。

| 順 | 値 |
|---|---|
| 1 | プロンプトのファイルの SHA-256 |
| 2 | 置き換えの ref の要約値 |
| 3 | 進行中の操作の要約値 |
| 4 以降 | `rb4` の基準値（`Baseline.String` の形のまま） |

どれも、変更前の識別子が持つ値である。要約値・コミット ID・版・`none` だけからなり、秘密の値も、監視の対象のファイルの名前や中身も含まない（AC-02）。

プロンプトの識別子は入れない。プロンプトのファイルの要約値がプロンプトごとに違うので、ほかのプロンプトの記録に差し替えると、記録の要約値が合わなくなる。

#### 3.2.3. 大きさの上限（H-04）

上限は 1024 バイトとする。中身の長さは、コミット ID が SHA-1 なら 736 バイト、SHA-256 なら 784 バイトである。上限を 1 バイト超えるところまで読み、超えていれば止まる。上限は識別子の長さの上限と同じ値だが、別の定数にする。守る対象が違うためである。

### 3.3. 型

次の図の矢印 A → B は「A が B を持つか返す」ことを表す。

```mermaid
classDiagram
    class RelayToken {
        <<struct>>
        -relayPrompt RelayPromptID
        -recordSum string
        +String() string
        +PromptID() RelayPromptID
    }
    class relayBaselineRecord {
        <<struct>>
        -recordPrompt RelayPromptID
        -promptDigest string
        -extraState relayExtraState
        -relayBase Baseline
        -prompt() RelayPromptID
        -digest() string
        -extra() relayExtraState
        -baseline() Baseline
    }
    class RelayBaselineError {
        <<struct>>
        -err error
        -base Baseline
        +Error() string
        +Unwrap() error
        +Baseline() Baseline
    }
    class Baseline {
        <<struct>>
        +String() string
    }
    class RelayPromptID {
        <<struct>>
        +String() string
    }

    RelayToken --> RelayPromptID
    relayBaselineRecord --> RelayPromptID
    relayBaselineRecord --> Baseline
    RelayBaselineError --> Baseline
```

`Baseline` と `RelayPromptID` は今の型で、変えない。図には、ここで関係するメソッドだけを示した。

```go
// RelayToken is the take identifier: a prompt ID and the truncated SHA-256
// of the prompt's baseline record. It holds no baseline.
type RelayToken struct {
	relayPrompt RelayPromptID
	recordSum   string // base64url of the digest's first 16 bytes
}

// relayBaselineRecord is a baseline record's values with the prompt it
// belongs to. Only newRelayBaselineRecord builds one, and only the prompt
// phase and openRelayBaseline call it.
type relayBaselineRecord struct {
	recordPrompt RelayPromptID
	promptDigest string
	extraState   relayExtraState
	relayBase    Baseline
}

func newRelayBaselineRecord(prompt RelayPromptID, promptDigest string, extra relayExtraState, base Baseline) relayBaselineRecord

// writeRelayBaseline writes record and returns the token that names it, made
// from the bytes written.
func (w *Worktree) writeRelayBaseline(record relayBaselineRecord) (RelayToken, error)

// openRelayBaseline reads the record token names and checks it.
func (w *Worktree) openRelayBaseline(token RelayToken) (relayBaselineRecord, error)

// withRelayBaseline opens the record token names, runs the rest of a relay
// subcommand with it, and wraps an error of run in RelayBaselineError. An
// error of opening the record is returned as it is.
func withRelayBaseline[T any](w *Worktree, token RelayToken, run func(relayBaselineRecord) (T, error)) (T, error)

// RelayBaselineError carries the checked baseline with the error of a relay
// subcommand, for the output of a git-state-changed stop.
type RelayBaselineError struct {
	err  error
	base Baseline
}
```

-   **基準値などを取り出すメソッド（H-02）:** `RelayToken` から `Baseline()`・`PromptDigest()`・`extra()` をなくす。基準値を使う今の関数（`compareRelayState`・`relayGuard`・`readRelayChecked`・`relayPromptValues`・`relayJudge`・`checkRecordCommit`）は、`RelayToken` の代わりに `relayBaselineRecord` を受け取る。
-   **基準値の種類の確かめ:** `RelayTake` と `checkRelayResultRequest` が識別子の基準値に対して行う `requireKind`（`internal/fixprguard/relay_take.go:166`、`internal/fixprguard/relay_finish.go:216`）はなくす。記録の形の確かめが、`rb4` の基準値だけを受け付けるためである。
-   **記録を開く場所の固定（H-02）:** 6 つのサブコマンドは、どれも `withRelayBaseline` を通して残りの処理を行う。エラーに基準値を添えるのは、この関数だけである。途中のどこで止まっても、コミットの後で止まっても、`baseline` が出力から欠けることはない。
-   **作る場所の固定:** `RelayToken` と `relayBaselineRecord` の値を作れる関数と、フィールドを読める関数を、今の識別子と同じく、`internal/fixprguard/construction_test.go` の表に加えて固定する。同じパッケージの中では、コンパイラだけでは値の組み立てを防げないためである。
-   **要求の型:** `RelayTakeRequest` などの要求の型は、今と同じく `RelayToken` を持つ。

### 3.4. サブコマンドの確かめる順（AC-05）

6 つのサブコマンドは、どれも次の順で進む。3 だけが新しい。

1.  引数の形と識別子の版を確かめる。
2.  引数で渡した文のファイルがあれば、それを確かめる。
3.  基準値の記録を開いて確かめる（`openRelayBaseline`）。
4.  変更前の処理を、変更前の順で行う。最初に、git の状態を基準値と比べる。

1 と 2 に当たる今の処理は、次のとおりである。

| サブコマンド | 3 より前に確かめるもの |
|---|---|
| `relay-take` | PR の引数、識別子、`--findings-out` が空でないこと |
| `relay-changes` | PR 番号、識別子、`--result-digest`、`--fix` |
| `relay-finish` | 上に加えて、`--judged-set`、`--accept-execution`、コミットのメッセージのファイル |
| `relay-record` | PR 番号、識別子、`--result-digest`、件数、`--fixed` |
| `relay-push` | PR 番号、識別子、`--result-digest`、`--commit` の形 |
| `relay-section` | PR 番号、識別子、`--result-digest`、`--expect-head` の形、節の文のファイル、訂正の段落のファイル |

1 回の呼び出しの中で git の状態を 2 回以上比べるサブコマンドがあるが、記録を開くのは 1 回だけである。2 回目以降も、確かめた同じ値と比べる。記録は呼び出しをまたいで保持せず、次の呼び出しが読み直す。

3 で止まったときは、`git` も `gh` も起動していない。`--check` や `--accept-execution` の有無にかかわらず、副作用はない（AC-06）。`-stop` の記録も書かない。

### 3.5. `relay-prompt` の書く順と後始末（AC-03、H-05）

`relay-prompt` は、今の確かめを終えた後、次の順で書く。

1.  プロンプトのファイルを書く。
2.  基準値と、基準値の外の状態（置き換えの ref と進行中の操作）を読む。ブランチと HEAD を確かめる。
3.  基準値の記録を書く。
4.  `-begin` の記録を書く。
5.  識別子を返す。識別子に入れる記録の要約値は、3 で書いたメモリの中のバイト列から計算する。ファイルを読み直して計算すると、その前に差し替えられた記録を、識別子が正しいものとして保証してしまう。

途中で止まったら、その呼び出しが書き終えたものを消す。今も、プロンプトのファイルを同じように消す（`internal/fixprguard/relay_prompt.go:179`）。

| 止まった場所 | 消すもの |
|---|---|
| 2 | プロンプトのファイル |
| 3 | プロンプトのファイル。基準値の記録は、本来の名前では書かれていない。その名前に前からあったものは、自分が書いたものではないので消さない |
| 4 | プロンプトのファイルと、基準値の記録。`-begin` の記録は、本来の名前では書かれていない |

-   **止まる種類:** 3 の失敗は `git-failed` とする。標準エラーの診断は、基準値の記録を書けなかったことを表す決まった語だけを示し、パスは示さない。4 の失敗の種類は変えない。
-   **強制終了:** 3 と 4 の間でプロセスが強制終了すると、プロンプトのファイルと基準値の記録が残る。`-begin` の記録がないので、次の `relay-prompt` は止まらない。3 の途中なら、記録の一時ファイルが残ることもある。残ったファイルは害がないので、片付ける仕組みは作らない。4 の後、識別子を出力する前に強制終了すると、今と同じく、取り込めないプロンプトが `openPrompts` に挙がる。
-   **電源断:** 記録の書き込みは、ディスクへの同期を待たない。今の記録も同じである。電源断で中身が失われた記録は、要約値が合わないので `record-changed` で止まる。

### 3.6. コンポーネントの責務

| ファイル | 区分 | 変えること |
|---|---|---|
| `internal/fixprguard/relay_baseline.go` | 新規 | 基準値の記録の名前・中身・書き込み・確かめ、`relayBaselineRecord`、`RelayBaselineError` |
| `internal/fixprguard/relay_token.go` | 変更 | 識別子の形と版。基準値などを取り出すメソッドをなくす。基準値の外の状態の読み取りと比べは残す |
| `internal/fixprguard/relay_prompt.go` | 変更 | 書く順と後始末（3.5） |
| `internal/fixprguard/relay_take.go`・`relay_finish.go`・`relay_record.go`・`relay_section.go` | 変更 | 記録を確かめる処理を加える（3.4）。受け取る型を変える。契約のコメントを合わせる |
| `internal/fixprguard/gitstate.go` | 変更 | 使われなくなる定数 `relayBaselineVersionPrefix` を消す。基準値の版の定数（3.1）と `baselineRelay` のコメントを合わせる。`Baseline` の形と比べ方は変えない |
| `internal/fixprguard/errors.go` | 変更 | `ErrRecordChanged` と `record-changed`。`ErrTokenStale` と `ErrPromptChanged` のコメント |
| `internal/fixprguard/types.go` | 変更 | プロトコル番号を `main` の値 + 1 にする |
| `cmd/fixprguard/relay.go` | 変更 | `relayStop` と `withBaseline` をなくす |
| `cmd/fixprguard/main.go` | 変更 | `baseline` を `RelayBaselineError` から取る。サブコマンドが状態を持たないというパッケージのコメントを合わせる |
| テストのファイル | 変更・新規 | 7 章 |
| 文書 | 変更 | 3.7 |

### 3.7. 文書の更新（F-004）

書く内容は、要件の AC-14 から AC-20 が定める。ここでは、直す場所を挙げる。

| 文書 | 直す場所 | 要件 |
|---|---|---|
| `.claude/commands/relayreview.md` | 引数の識別子に許す文字に `_` を加える。識別子か、識別子を含むコマンドを利用者に示すときは、どちらのフェーズの報告でも、コードブロックで示すと定める（「Stops and finishing」が示す呼び出しを含む）。「Inspecting the result」の、プロンプトのファイルを照合する相手。「Stops and finishing」に `record-changed` の項目を足し、`git-state-changed` の項目に、`baseline` がない場合の対処を足す。`--protocol` の番号 | AC-14、AC-17 |
| `docs/dev/guides/fixprguard_guide.md` | 1 章の、状態のファイルを持たないという段落。5 章の「受け渡しのレビューのサブコマンド」（識別子に使う文字を含む）と、`relay-prompt`・`relay-take` の節。`relay-changes` など、結果のフェーズのほかのサブコマンドの節のうち、確かめる順を述べた文。7.1 と 7.2.7。8 章の表の `record-changed`・`prompt-changed`・`git-state-changed`・`git-failed` の行。`record-changed` の行では、調べる対象に `.git` の指す先も挙げる。8.1 の、`baseline` を使う手順と、プロンプトごとの記録が消える時期。`--protocol` の番号 | AC-15、AC-17 |
| `--protocol` を書いているほかのコマンドの定義（`fixpr.md`・`runpr.md`・`_lib/pr-review-request.md` など） | `fixprguard` の `--protocol` の番号 | AC-17 |
| `docs/dev/conventions/dev_tools.md` | Rule 2（要約値の長さの条件を含む） | AC-16 |
| `CLAUDE.md` | 「Declare, don't infer」の、受け渡しのレビューの例外 | AC-18 |
| `docs/translation_glossary.md` | 「基準値の記録」の行を足し、関係する 3 つの行を合わせる | AC-19 |
| ADR-0014、ADR-0060 | 「食い違い」の項目を消す | AC-20 |
| `docs/dev/conventions/package_reference.md` | `internal/fixprguard` の行に、`RelayBaselineError` を足す | （規約に従う更新） |

`relayreview.md` が確かめる識別子の長さの範囲（1〜1024 文字）は変えない。38 文字に狭めると、識別子の形を手順に書くことになり、古い識別子も `token-stale` に届かなくなる。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. エラーの型と止まる種類

```go
// ErrRecordChanged reports a baseline record that is missing, cannot be
// read, or is not the one the take token names.
var ErrRecordChanged error

// StopRecordChanged is the stop kind of ErrRecordChanged.
const StopRecordChanged = "record-changed"
```

| 状況 | エラー | 出力 | 終了コード |
|---|---|---|---|
| 基準値の記録を探すときに、git のディレクトリの場所を決められない | `GitStateError`（`config`） | `git-state-changed`、`parts`。`baseline` なし | `1` |
| 要件 AC-06 の条件のどれか | `ErrRecordChanged` | `record-changed` だけ | `1` |
| 記録を確かめた後の、git の状態の違い | `GitStateError` を含む `RelayBaselineError` | `git-state-changed`、`parts`、`baseline`（変更前と同じ） | `1` |
| 記録を確かめた後の、ほかの停止 | 今のエラーを含む `RelayBaselineError` | 変更前と同じ | 変更前と同じ |

-   **場所を決められないとき（H-03）:** `locateGitDirs` は `ErrInvalidInput` を返す（`internal/fixprguard/gitstate.go:280`）ので、そのまま返すと終了コード `2` になる。`checkState` と同じく `GitStateError` に置き換える（`internal/fixprguard/gitstate.go:482`）。記録をまだ確かめていないので、`RelayBaselineError` には含まれず、`baseline` は出力されない（AC-07）。置き換えるのは、記録を探すときの失敗だけである。後の処理で場所を決められないときのエラーは、変更前のままとする（AC-08）。
-   **ほかのエラーの置き換え（H-03）:** 記録を開く、読む、形を確かめるときのエラーは、どれも元のエラーを含めずに `ErrRecordChanged` に置き換える。理由は 3 つある。OS のエラーはパスを含む。`ErrGitFailed` を含めて返すと、`StopKind` が先に判定して `git-failed` になる（`internal/fixprguard/errors.go:173`）。基準値の形の誤りは `ErrInvalidInput` で返るので、そのエラーを含めて返すと終了コード `2` になる。
-   **`baseline` を出す条件:** 今と同じく、止まる種類が `git-state-changed` のときだけ出力する。

### 4.2. 診断の語

`record-changed` の標準エラーの診断は、次の決まった語のどれかを添える。記録の中身、要約値、パスは含まない。

| 語 | 条件 |
|---|---|
| `missing` | 記録がない |
| `unreadable` | 開けない、読めない、通常のファイルでない（リンクを含む）、または上限を超える |
| `mismatch` | 要約値が違うか、要約値は同じだが `relay-prompt` の書く形でない |

どの条件もレビュアーが作れるので、語は原因の証拠にはならない。手順とガイドの対処は、語によらず AC-14 の順とする。

## 5. セキュリティ考慮事項 (Security Considerations)

条件付きの手引き（`docs/dev/security.md`）は、要件の 4.2 のとおり N/A である。ここでは、開発ツールの信頼の境界を扱う。

### 5.1. 脅威モデル

攻撃者は、利用者と同じ権限で作業ツリーの中で動くレビュアーである。プロンプトを作ってから取り込むまでの間に、作業ツリーと git のディレクトリのどのファイルも書き換えられる。守るのは、書き換えられた状態を、取り込みが正しいものとして受け入れないことである。

次の図の矢印 A → B は、「A が B に働きかけるか、B に至る」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    REV["レビュアー"]
    REC[("基準値の記録")]
    STATE[("git の状態")]
    PROMPT[("プロンプトのファイル")]
    TOKEN[("利用者が写した識別子")]
    C1["記録の確かめ"]
    C2["git の状態の比べ"]
    C3["プロンプトの照合"]
    S1["record-changed"]
    S2["git-state-changed など"]
    S3["prompt-changed"]

    REV -->|"書き換え・削除・差し替え"| REC
    REV -->|"書き換え"| STATE
    REV -->|"書き換え"| PROMPT
    REC --> C1
    TOKEN --> C1
    C1 -->|"一致しない"| S1
    C1 -->|"一致する"| C2
    STATE --> C2
    C2 -->|"違う"| S2
    C2 -->|"同じ"| C3
    PROMPT --> C3
    C3 -->|"違う"| S3

    class REC,STATE,PROMPT,TOKEN data
    class C1,C2,C3,S1,S2,S3 enhanced
    class REV problem

    subgraph Legend["凡例"]
        L1[("データ")]
        L2["ツールの確かめと停止"]
        L3["攻撃者"]
    end
    class L1 data
    class L2 enhanced
    class L3 problem
```

### 5.2. 攻撃と守り

| 攻撃 | 守り |
|---|---|
| 記録の基準値を、書き換えた後の状態に合わせる | 要約値が識別子と合わず、`record-changed` で止まる。要約値が合う別の記録を見つけるには、およそ 2^128 回の試行がかかる（要件の 1 章「識別子の符号化と長さ」） |
| 別のプロンプトの記録に差し替える | 同上 |
| 記録をリンク・FIFO・大きなファイルに置き換える | リンクをたどらず、待たされずに開き、種類を確かめ、上限までしか読まない |
| 確かめた後に記録を書き換える | 1 回読んだバイト列だけを使うので、判定に影響しない |
| `.git` を、記録のコピーがある別のディレクトリに向ける（H-03） | 記録の確かめは通る。続く比べで、git のディレクトリの場所の要約値（`internal/gitstate/gitstate.go:215`）が基準値と違い、`git-state-changed`（`config`）で止まる |
| `.git` を、記録のないディレクトリか、存在しない場所に向ける（H-03） | 場所は決まるが、記録が見つからないので、`record-changed` で止まる |
| 書き換えた config や hooks を、取り込みに起動させる | 記録の確かめは `git` を起動しない。確かめた後の比べの順は、変更前と同じである |
| 記録を消して、状態の変化を隠す | 取り込みは止まる。変わった部分は示せない（5.3） |

### 5.3. 受け入れる危険

次の危険は、要件の 4.2 と ADR-0060 の「結果」で受け入れたものである。

-   **変わった部分を示せないこと:** 記録が消されたり書き換えられたりした場合や、`.git` が記録のない場所を指す場合は、ツールは状態の変化を `record-changed` としか示せない。攻撃がなくても、メインのチェックアウトを移したときなどに同じ停止になる。プロンプトを作り直す前に状態を調べることを、手順で求める（AC-14）。
-   **記録から組み立てた識別子:** 記録の名前と中身が分かれば、ツールを走らせずに識別子を作れる。この識別子は、書き換えられた記録とも一致する。ツールは見分けられないので、組み立てることを手順で禁じる（AC-14）。
-   **レビュアーが示した識別子:** 利用者がそれを使うと、守りは働かない。今と同じ危険で、`relayreview.md` は、プロンプトのフェーズの表示からだけ写すよう案内している。

## 6. 処理フロー詳細 (Processing Flow Details)

次の図は、`openRelayBaseline` の確かめの順を示す。矢印は処理の順を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    S(["引数と文のファイルは確認済み"]) --> L{"git のディレクトリの<br>場所を決められるか"}
    L -->|"いいえ"| GSC["git-state-changed<br>（config、baseline なし）"]
    L -->|"はい"| O{"通常のファイルとして<br>開いて読めるか"}
    O -->|"いいえ"| RC["record-changed"]
    O -->|"はい"| Z{"上限以下か"}
    Z -->|"いいえ"| RC
    Z -->|"はい"| H{"要約値が<br>識別子と同じか"}
    H -->|"いいえ"| RC
    H -->|"はい"| F{"書く形と<br>バイト単位で同じか"}
    F -->|"いいえ"| RC
    F -->|"はい"| N(["git の状態の比べへ進む"])

    class S,N process
    class L,O,Z,H,F enhanced
    class GSC,RC problem

    subgraph Legend["凡例"]
        L1["変えない処理"]
        L2["足す確かめ"]
        L3["停止"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

形の確かめでは、読んだ値から記録の中身を組み立て直し、読んだバイト列と同じであることを求める。取り込みの記録の読み取り（`internal/fixprguard/relay_take.go:378`）と同じ方法である。

結果のフェーズ全体の流れは変わらない（[0154 設計書](../0154_relay_review/02_architecture.md) の 6 章）。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **識別子:** 作った識別子が 38 文字で、決まった文字だけからなり、元のプロンプトの識別子と要約値に読み戻せること。`-` と `_` の両方が現れる値でも確かめる。余りのビットが 0 でない値と、文字数の違う値が、不正な入力になること。形の誤りは不正な入力になり、別の版は `token-stale` になること。変更前の形の 762 文字の識別子が `token-stale` になること。
-   **要約値の計算:** `relay-prompt` が書いた記録のファイルをテストが読み、SHA-256 の先頭 16 バイトの base64url をテストの中で計算して、識別子の 3 つ目の値と比べる。製品の計算の関数は使わない。書くときと確かめるときが同じ関数を使うので、読み戻すだけのテストでは、計算の誤りが見つからないためである。
-   **記録の確かめ:** AC-06 の条件ごとに `ErrRecordChanged` になること。要約値だけが違う入力と、要約値は合うが形が違う入力を分け、それぞれの確かめを単独で働かせる。要約値だけが違う入力には、記録の最後の値を、形を保ったまま変えたものを含める。記録の一部だけから要約値を計算する誤りを見つけるためである。記録は変えず、識別子の要約値の最後の 1 文字だけを、余りのビットが 0 の別の文字に変えたものも含める。要約値の一部だけを比べる誤りを見つけるためである。上限を超えた記録は、上限の確かめがなくても、要約値か形の確かめで止まる。そのため、上限の確かめは、サブコマンドのテストで、標準エラーの語が `unreadable` であることから確かめる。
-   **場所を決められないとき:** `.git` を壊すと、`GitStateError`（`config`）になり、基準値が添えられないこと。
-   **型の固定:** `construction_test.go` の表で、値を作れる場所と読める場所を固定する。

### 7.2. サブコマンドのテスト

-   **6 つすべてでの停止:** 記録の改変・削除・差し替えのそれぞれで、6 つのサブコマンドが `record-changed` で止まり、`git` と `gh` を 1 回も起動せず、ファイルを書かないこと。6 つを表駆動で実行し、どれか 1 つの付け忘れを見つけられるようにする。
-   **終了コード:** 要約値は合うが形が違う記録で、終了コードが `2` でなく `1` になること。
-   **`baseline` の出力:** 6 つのサブコマンドのどれでも、`git-state-changed` が `baseline` を持つこと。`relay-finish` と `relay-record` では、コミットの後の停止も確かめる（AC-08）。
-   **順序:** 文のファイルの誤りと記録の異常が重なると、文のファイルの誤りで止まること。記録の異常とプロンプトのファイルの改変が重なると、`record-changed` で止まること。git の状態の変化とプロンプトのファイルの改変が重なると、状態の変化で止まること（AC-09）。
-   **`relay-prompt` の失敗:** 基準値の記録だけを書けない場合と、`-begin` の記録を書けない場合のそれぞれで、3.5 の表のとおりに後始末すること。前者では、基準値の記録の名前に前からあったものが、消えずに残ることも確かめる。状況の作り方は、実装計画書で決める（[implementation_handoff.md](implementation_handoff.md) の I-01）。
-   **続けて作ったプロンプト（AC-04）と、やり直し（AC-12）:** どちらも、通しで走らせて確かめる。
-   **通しの実行:** 今の `cmd/fixprguard` の通しのテスト（`TestRelayRunThrough`）が、短い識別子で通ること。

### 7.3. セキュリティのテスト

-   **場所の付け替え（H-03）:** 記録のコピーを含む別の git のディレクトリに `.git` を向けると、`git-state-changed`（`config`）で止まり、出力が `baseline` を持つこと。`baseline` があることで、場所を決められない停止と見分け、記録の確かめを通ったことを示す。コピーを含まないディレクトリに向けると、`record-changed` で止まること。
-   **出力の漏れ:** `record-changed` の標準出力が `protocol` と `stop` だけを持ち、標準エラーに記録の中身とパスが出ないこと。

### 7.4. 直す既存のテスト

| テスト | 今確かめていること | 直し方 |
|---|---|---|
| `TestRelayTokenRoundTrip`・`TestRelayTokenMalformed` | 識別子が基準値を持つこと | 新しい形に直す。基準値と要約値の形の誤りは、記録のテストに移す |
| `construction_test.go` の表 | `relayBase`・`promptDigest`・`extraState` が `RelayToken` のフィールドであること | 持つ型を `relayBaselineRecord` に直す。表の検査そのものを試す入力（`internal/fixprguard/construction_test.go:563`）も同じく直す |
| `TestRelayPromptWrites` | 書く記録が `-begin` だけであること。識別子がプロンプトのファイルの要約値を持つこと | 基準値の記録を加え、要約値は記録から確かめる |
| `TestRelayPromptOpenWindow` | 2 つのプロンプトの記録が、合わせて 2 つであること | 基準値の記録を加えて 4 つにする。AC-04 と AC-13 の確かめをここに足す |
| `TestRelayPromptRemovesPromptOnStop` | git のディレクトリに書けないと、`-begin` の記録の失敗で止まること | 先に基準値の記録の失敗で止まるように直し、`-begin` の記録の失敗は別の場合にする |
| `TestStopKinds` | どの停止の種類にも、それを起こす状況があること | `record-changed` の状況を足す |
| `TestRelayStateChangedBaseline` | `git-state-changed` が `rb4` の基準値を出力すること | 期待する値は変えない。基準値の出どころの説明を直す |

テストの補助の `mustRelayToken`（`internal/fixprguard/relay_token_test.go`）と `validRelayToken`（`cmd/fixprguard/test_helpers.go`）は、今の形の識別子を組み立てているので、新しい形に直す。後者は `TestRelayUsageErrors` と、`GH_REPO`・`GH_HOST` を拒むテストが使う。

文書のテスト（`TestGuideCoversStopKindsAndScope`・`TestDocumentedProtocolMatches`）は変えない。ガイドに `record-changed` がないか、番号が合わなければ失敗するので、文書の直し忘れを見つけられる。

## 8. 実装の優先順位 (Implementation Priorities)

1.  **識別子と記録:** `relay_baseline.go` を作り、識別子の形を変え、`relay-prompt` に記録を書かせる。
2.  **6 つのサブコマンド:** 記録の確かめを加え、受け取る型を変える。1 と 2 は、型の変更でつながっているので、続けて行う。
3.  **契約と文書:** プロトコル番号を上げ、3.7 の文書を直す。

ツールの契約の変更、プロトコル番号の変更、`--protocol` を書く文書の更新は、同じ PR に入れる必要がある。分けると、`main` の文書とツールが、同じ番号で違う契約を持つ期間ができる。PR の分け方は、実装計画で決める。

**入れ直し:** 実装の PR では、利用者にブランチからの入れ直しを頼む（要件 5 章）。入れ直しの前に作ったプロンプトは取り込めず、`token-stale` で止まる。取り込みを始めたプロンプトは、`relay-section` まで終えてから入れ直す。push の前に入れ直すと、push していないコミットが残り、プロンプトの作り直しも `head-drift` で止まる。push の後に入れ直すと、PR 本文の節をツールで書けなくなる。始めていないプロンプトは、入れ直しの後に作り直す。そのとき、古い `-begin` の記録が `openPrompts` に挙がる。段階的に移す仕組みは作らない。利用者は 1 人で、古い識別子は必ず止まり、誤って受け入れられないためである。

## 9. 将来の拡張性 (Future Extensibility)

-   **基準値の項目の追加:** 比べる状態を増やしても、識別子の長さは変わらない。記録の形と識別子の版を変える。
-   **ほかの基準値への適用:** `begin` と `review-begin` の基準値は、利用者が写さないので対象にしない（要件 2.3）。共通の部品への切り出しは、使う場所が 2 つ以上になるまで行わない。

## 付録 A. 受け入れ基準と設計の対応

| 要件 | 設計 |
|---|---|
| AC-01 | 3.1 |
| AC-02 | 3.2.1、3.2.2 |
| AC-03 | 3.5 |
| AC-04 | 3.2.1、7.2 |
| AC-05 | 3.4 |
| AC-06 | 3.2.3、3.4、4.1、6 章 |
| AC-07 | 4.1、4.2 |
| AC-08 | 3.3、3.4、4.1 |
| AC-09 | 2.3、3.4、7.2 |
| AC-10 | 3.1 |
| AC-11 | 3.2.1 |
| AC-12 | 3.2.1、7.2 |
| AC-13 | 3.2.1、3.5 |
| AC-14〜AC-20 | 3.7（AC-17 は 3.6 と 8 章も） |

## 付録 B. 設計への申し送りの扱い

| 項目 | 扱い |
|---|---|
| H-01 | 候補案のとおり、別の接尾辞 `-baseline` と 1 行の形にした。記録だけの版は持たせない（1.2、3.2） |
| H-02 | 候補案のとおり型を分けた。基準値は `relayBaselineRecord` だけが持ち、出力の `baseline` もそこから取る（3.3、4.1） |
| H-03 | 候補案のとおり、2 つの失敗を別のエラーにした（4.1）。`.git` が別のディレクトリを指すときは、記録のコピーがあれば続く比べで、なければ `record-changed` で止まる（5.2、7.3） |
| H-04 | 識別子の上限は変えない。記録の上限は 1024 バイトとした（3.1、3.2.3） |
| H-05 | 候補案と逆に、`-begin` の記録を最後に書く。失敗したときに消すものを決めた（1.2、3.5） |

## 変更履歴

- 2026-12-23 承認（isseis、#1479）
