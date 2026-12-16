# アーキテクチャ設計書：staff の待機中の Herdr の読み取りの一時的な失敗を許す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-14 |
| Review date | 2026-12-15 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **失敗の種類は型で宣言する:** Herdr の読み取りの失敗を、エラーの文字列でなく、エラーの型と番兵で 4 つの種類に分ける（`CLAUDE.md`「Declare, don't infer」）。分けた結果は列挙の型で持ち、`detail` の名前はその型から決める（[01_requirements.md](01_requirements.md) AC-13・AC-14）。
-   **許すのは「その回に何もしない」ことだけ:** 失敗した待機の 1 回では、読めた値も含めて何も決めず、次の回に回る（要件書 AC-02・AC-06）。その回に記録を書くのは、待ちの上限を過ぎたときの今の上限の処理だけで、それも排他の中の照合を通ったときだけである（要件書 AC-06・AC-09、§3.4）。失敗した読み取りの値を広く解釈して使う経路は作らない（要件書 §5 の AC-28 の例外）。
-   **祖先の照合の拒否の形を変えない:** 照合が Herdr を読めなかったことは、照合の拒否の型の中に、外から見えない印として持つ。出力の `not_staff_pane` / `unverifiable` と終了コード `3` は変えない（要件書 AC-07）。
-   **数える場所を 1 つにする:** 連続の失敗の数と止める回数は、1 つの小さな型と 1 つの定数に置き、3 つの待機が同じものを使う（要件書 F-003、§4.5）。
-   **プロトコル番号は既存の規則どおりに上げる:** `docs/dev/chief_architecture.md` の 4.7 が挙げる 4 か所を直す（要件書 F-005）。

行番号は `origin/main` `59ff7ce6` で確かめた。以下も同じである。

### 1.2. 設計の際に決めたこと（2026-12-14）

-   人に問う未決の設計の選択はなかった。 許す対象、数え方、止める回数、`detail` の名前、照合の結果の形は、要件定義で決まっている（要件書 §1）。失敗の種類の見分け方は、`internal/cmdrunner` と `internal/chief` がすでに持つエラーの型と番兵（§3.1）のほかに候補がない。数を持つ場所と照合の印の持ち方（§3.2・§3.3）は、結果の変わらない実装上の選択である。ADR: なし（staff の待機の中で閉じ、ADR-0058 の決定を変えない）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本番のコードで変えるのは、`internal/chief/staff.go`、`internal/chief/staff_ancestry.go`、プロトコル番号の定数（`internal/chief/records.go`）だけである。ほかに、番号を書く 3 つの文書と、`docs/dev/chief_architecture.md` の `StaffNextOutput` の節と信頼の境界の章の照合の段落を直す。`internal/chief/herdr.go`・`internal/chief/runner.go`・`internal/cmdrunner` は変えない。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `staff.go` の待ちの定数（28-42 行目） | `staffFetchAttempts = 3` がある。Herdr の読み取りの回数はない | `staffHerdrReadAttempts = 3` を `staffFetchAttempts` と並べて置く（要件書 F-003） |
| `staff.go` の `detail` の名前（59-98 行目） | `staffHerdrUnreadable = "herdr_unreadable"`（89 行目）を、`awaitEnd` の停止（1584 行目）と `staff-release`（1881 行目）が使う | 4 つの名前を足す（§3.1）。`staffHerdrUnreadable` は `staff-release` のためだけに残す（要件書 AC-15） |
| `staff.go` の `awaitEnd`（1566-1608 行目） | 照合の失敗はそのまま返し（1578-1580 行目）、一覧の失敗は `herdr_unreadable` で止まる（1582-1585 行目） | §3.4 の待機の 1 回の扱いにする（要件書 F-001・F-002） |
| `staff.go` の `awaitIdle`（1112-1135 行目） | 照合の失敗はそのまま返す（1114-1116 行目）。一覧の失敗は上限まで読み直す（1118 行目） | 照合の Herdr の失敗だけを §3.4 で扱う。一覧の失敗の扱いは変えない |
| `staff.go` の `awaitNoQuestion`（819-832 行目） | 照合の失敗はそのまま返す（821-823 行目）。一覧の失敗は待ちを終える（825-827 行目） | 照合の Herdr の失敗だけを §3.4 で扱う。一覧の失敗の扱いは変えない |
| `staff_ancestry.go` の `staffAncestry.processes`（312-318 行目） | Herdr の失敗を `refuseAncestry(AncestryUnverifiable, "...%v", err)` で包み、元のエラーの型を捨てる | 拒否に、Herdr の読み取りの失敗による拒否であることの印（真偽値）を持たせる（§3.3） |
| `staff_ancestry.go` の `ancestryError`（55-73 行目） | `refusal` と `detail` だけを持つ | Herdr の読み取りの失敗の印を足す（§3.3） |
| `records.go` の `Protocol` | `14`（29 行目） | 実装の時点の `origin/main` の値 + 1 にする（要件書 AC-16） |
| `.claude/commands/chief.md` | `--protocol` が 17 か所ある（行の数） | すべてを新しい番号にする（要件書 AC-17） |
| `.claude/commands/staff.md` | 番号を持つ `--protocol` の呼び出しが 6 か所ある | すべてを新しい番号にする（要件書 AC-17） |
| `docs/dev/guides/chief_guide.md` | 2 章の値の表がプロトコル番号を持つ | 新しい番号にする（要件書 AC-17） |
| `docs/dev/chief_architecture.md` の `StaffNextOutput`（5.4.37 節、1069-1123 行目） | 送る前に Herdr を読めないときの読み直しだけを述べる（1122 行目） | 待機中の連続 3 回に達するまで（連続 2 回まで）の許しと、§3.1 の `detail` の名前と意味を足す（要件書 AC-18） |
| `docs/dev/chief_architecture.md` の信頼の境界の章（200 行目） | 照合に必要な値を読めないときは拒むと述べる | 待機の各回の照合の Herdr の読み取りの失敗は、連続 3 回に達するまで拒まずに次の回に回ることを足す（要件書 AC-18） |

送る直前と記録を書く直前の照合（`staff.go:1151, 1213, 1270, 1287, 1306, 1741`）は、`recheckCaller` を直接呼び、§3.4 を通らない。そのため 1 回の失敗でこれまでどおり拒む（要件書 AC-09）。`staff-next` の呼び出しの初めの照合と `herdr pane list` の読み取り（`staff.go:612, 616, 646`）と、`staff-start` と `staff-release` の照合と読み取り（`staff.go:342, 1859, 1879`、`staff_ancestry.go:401`）も変えない。

### 2.2. 待機の 1 回の流れ

図 2-1 は、`awaitEnd` の待機の 1 回の流れを示す。矢印は処理の順を表す。`awaitIdle` と `awaitNoQuestion` の待機の 1 回の違いは §3.4 にある。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    Start(["待機の 1 回"]) --> Recheck{"祖先の照合"}
    Recheck -->|"通った"| List{"一覧の読み取り"}
    Recheck -->|"Herdr の読み取りの失敗"| Count["連続の失敗を 1 つ増やす"]
    Recheck -->|"不一致・run の替わり・<br>記録や OS を読めない"| Refuse["その回に拒むか止める<br>（今のまま）"]
    List -->|"読めた"| Reset["連続の失敗を 0 に戻す"]
    List -->|"失敗"| Count
    Reset --> Decide["質問・pane・セッション・<br>終わりを決める（今のまま）"]
    Decide -->|"終わりでない"| Limit
    Count --> Exhausted{"3 回に達したか"}
    Exhausted -->|"達した（照合）"| Refuse3["not_staff_pane /<br>unverifiable で拒む"]
    Exhausted -->|"達した（一覧）"| Stop3["unreadable で止め、<br>種類の detail を示す"]
    Exhausted -->|"達しない"| Limit{"待ちの上限を<br>過ぎたか"}
    Limit -->|"過ぎた"| Timeout["timeout で止める"]
    Limit -->|"過ぎない"| Sleep["5 秒待って次の回へ"]

    class Count,Reset,Exhausted,Stop3 enhanced
    class Recheck,List,Refuse,Decide,Refuse3,Limit,Sleep,Timeout process

    subgraph Legend["Legend"]
        L1["今の処理"]
        L2["本タスクで足す処理"]
    end
    class L1 process
    class L2 enhanced
```

## 3. コンポーネント設計 (Component Design)

### 3.1. 失敗の種類

```go
// herdrFailure is the kind of a failed Herdr read, for the detail of a stop.
type herdrFailure int

const (
	herdrFailureOther            herdrFailure = iota // none of the others
	herdrFailureExitStatus                           // herdr exited unsuccessfully
	herdrFailureTimeout                              // the read passed herdrTimeout
	herdrFailureOutputUnreadable                     // the output is not of a known shape
)

// herdrFailureOf classifies err, a failed Herdr read's error.
func herdrFailureOf(err error) herdrFailure

// detail returns the fixed detail name of the kind.
func (f herdrFailure) detail() string
```

-   **見分け方:** 次の順に調べ、最初に当たるものとする。どれも型と番兵だけで決め、エラーの文を読まない。
    1.  `errors.Is(err, context.DeadlineExceeded)` → `herdrFailureTimeout`。読み取りの時間の上限は、`Commands.runCapped` の `context.WithTimeout`（`internal/chief/runner.go:162`）が課す。上限で止められたコマンドでは、`cmdrunner` が `ctx.Err()` と `*cmdrunner.ExitError` を `errors.Join` で合わせて返す（`internal/cmdrunner/runner.go:120-131`）。そのため、終了コードより先にこちらを調べる。
    2.  `errors.AsType[*cmdrunner.ExitError](err)` が当たり、その `Code` が正で、`errors.Is(err, context.Canceled)` が偽 → `herdrFailureExitStatus`。取り消しやシグナルで止められたコマンドも `*cmdrunner.ExitError` を返し、その `Code` は `-1` である（`internal/cmdrunner/runner.go:120-131`）。取り消しでは `ctx.Err()` も合わせて返る。これらを `herdr` 自身の終了コードと読まないために、この 2 つの条件を置く。当たらなければ次の項目に進む。
    3.  `errors.Is(err, errHerdrOutput)`（`internal/chief/herdr.go:19`）か `errors.Is(err, cmdrunner.ErrOutputTooLarge)`（`internal/cmdrunner/runner.go:86`）→ `herdrFailureOutputUnreadable`。
    4.  それ以外 → `herdrFailureOther`。
-   **名前:** `herdrFailureOther` は `herdr_failed`、`herdrFailureExitStatus` は `herdr_exit_status`、`herdrFailureTimeout` は `herdr_timeout`、`herdrFailureOutputUnreadable` は `herdr_output_unreadable` である（要件書 AC-13）。定数の名前は型の名前 `herdrFailure` を頭に付けた形にし、同じパッケージの読み取りの時間の上限 `herdrTimeout`（`internal/chief/runner.go:38`）と重ならないようにする。零値は、入力について最も少なく仮定する `herdrFailureOther` にする（`CLAUDE.md`「Declare, don't infer」）。
-   **呼び出しの取り消し:** `staff-next` 自身の `ctx` が終わったとき（人が止めたなど）の読み取りの失敗も、ほかの失敗と同じく数える。取り消しのための分かれ道は置かない。3 回に達しなければ、その後の待ち（`n.sleep` か `n.deps.Sleep`）が `ctx` のエラーを返し、呼び出しはそのエラーで終わる。

### 3.2. 連続の失敗の数

```go
// herdrStreak counts the consecutive poll rounds whose Herdr reads failed.
type herdrStreak struct {
	n    int
	last herdrFailure // the kind of the last failed list read
}
```

-   `staffNext` が 1 つ持つ。`staff-next` の呼び出しごとに零値から始まり、呼び出しをまたいで持ち越さない（要件書 F-003）。待機の記録（`StaffWait`）にも書かない。
-   どれかの対象の読み取りが失敗した待機の 1 回ごとに、数を 1 つ増やし、`staffHerdrReadAttempts` に達したかどうかを返す。
-   一覧の読み取りの失敗では、その種類を `last` に覚える。照合の失敗の種類は出力に出ない（3 回目は今の拒否である）ので覚えない。
-   数を 0 に戻すのは各待機で、その待機の対象の読み取りがすべて成功した時点に行う（§3.4。要件書 AC-10）。
-   照合の失敗と一覧の失敗を同じ数で数える（要件書 AC-11）。3 回目の失敗が照合のものか一覧のものかで、§3.4 の結果が分かれる。

### 3.3. 照合の拒否の印

-   `ancestryError` に、Herdr の読み取りの失敗による拒否であることの印（真偽値）を持たせる。印を立てるのは `staffAncestry.processes` だけである。拒否の種類（`AncestryUnverifiable`）、`Error()` の文、`ancestryRefusalOf` の返す値は変えない。
-   `herdrReadRefusal(err error) bool` で、拒否が Herdr の読み取りの失敗によるものかを返す。`errors.AsType[*ancestryError]` で拒否を取り出し、印を見る。印は型の値で、文字列で見分けない。
-   印を読むのは、§3.4 の `pollCaller` **だけ**である。`staffAncestry.processes` は `staff-start` の `identifyStaffCaller` と `staff-release` の `checkStaffReleaseCaller` からも呼ばれるので、それらの拒否にも印が立つ。しかしそれらと、排他の中の照合は印を読まないので、今と同じく一回の失敗で拒む。
-   Herdr が別の pane の値を答えたとき（`internal/chief/herdr.go:814-816` の `errHerdrOutput`）も、Herdr の読み取りの失敗として数える。その回は何もしないので害はない。
-   照合が不一致（`AncestryNotAncestor`・`AncestryProcessChanged`）、staff 稼働中の記録を読めない、OS のプロセスの一覧を読めない（`a.ancestors`）ときは、印を持たない。§3.4 はこれらを数えず、その回にこれまでどおり返す（要件書 AC-08）。

### 3.4. 待機の 1 回の扱い

3 つの待機は、各回の最初に、照合を次の 1 つの関数を通して呼ぶ。送る直前と記録を書く直前の照合は、この関数を通らない（§2.1）。

```go
// pollCaller runs the caller recheck of one poll round. It returns
// retry=true when the round failed on a Herdr read and the streak has not
// reached staffHerdrReadAttempts: the round decides nothing and the wait
// goes on to its next round.
func (n *staffNext) pollCaller(ctx context.Context) (retry bool, err error)
```

-   照合が通れば、`retry` は偽、`err` は nil を返す。数は戻さない。戻すのは呼び出し側である（下の各待機）。
-   照合が Herdr の読み取りの失敗（§3.3）なら、数を 1 つ増やす。達していなければ `retry` を真にする。達していれば、拒否をそのまま返す（要件書 AC-07）。
-   それ以外の照合の失敗は、数を増やさず、そのまま返す。呼び出し側の今の扱い（`recheckFailed` による `drift`、または拒否）になる（要件書 AC-08）。

3 つの待機それぞれの、待機の 1 回の扱いは次のとおりである。どれも、`retry` が真の回では、照合の後の読み取りも判定もしない。記録を書くのは、`awaitIdle` の今の上限の処理だけである（下の `awaitIdle`）。

-   **`awaitEnd`:**
    -   `retry` が真の回は、一覧を読まずに、上限の確かめと `n.sleep` に進む。
    -   照合が通った回は一覧を読む。一覧の読み取りが失敗したら数を 1 つ増やし、達していれば `stopped` / `unreadable` と §3.1 の `detail` で止める（要件書 AC-03・AC-13）。記録はそのまま残す（`keep`、`staff.go:683-685`）。達していなければ、上限の確かめと `n.sleep` に進む（要件書 AC-02）。
    -   一覧を読めたら数を 0 に戻し、今の判定に進む（要件書 AC-01）。判定で終わりでなければ、今と同じく上限の確かめと `n.sleep` に進む。
-   **`awaitIdle`:**
    -   照合が通ったら数を 0 に戻す。一覧の読み取りとその失敗の扱いは今のままである。
    -   `retry` が真の回は、一覧を読まずに、今の上限の確かめ（1127-1130 行目）と `n.sleep` に進む。上限を過ぎていれば今の `finishBeforeInput` が走り、排他の中の照合（1151 行目）を通ったときだけ記録を書く（要件書 AC-06・AC-09）。これは今の上限の処理で、失敗の回の判定ではない。
-   **`awaitNoQuestion`:**
    -   照合が通ったら数を 0 に戻す。一覧の読み取りとその失敗の扱いは今のままである。
    -   `retry` が真の回は、一覧を読まずに、今と同じく待った時間を数えない `n.deps.Sleep` で待つ。人の答えを待つ時間を上限に数えないためである（0149 の AC-25a）。
-   **上限と連続の失敗の順:** 3 回目の失敗の回は、上限の確かめより先に連続の失敗の結果を返す（要件書 AC-04）。失敗の回も待った時間を数えるのは、今と同じく `awaitEnd` と `awaitIdle` だけである。

## 4. エラーハンドリング設計 (Error Handling Design)

-   新しい番兵は足さない。失敗の種類は、既存の `context.DeadlineExceeded`・`context.Canceled`・`*cmdrunner.ExitError`（とその `Code` の正負）・`errHerdrOutput`・`cmdrunner.ErrOutputTooLarge` で見分ける（§3.1）。
-   **出力の値:** `StaffNextOutput` の `detail` に 4 つの値が加わる（要件書 AC-13）。`detail` は決まった名前だけを持ち、`herdr` の出力や標準エラーやエラーの文を含まない（要件書 AC-14）。`/staff` の定義は `detail` を人に示すだけで、値で分岐しない（`.claude/commands/staff.md`）ので、定義は変えない。
-   **照合の拒否:** 3 回目の照合の失敗は、今と同じ `not_staff_pane` / `unverifiable` と終了コード `3` である。標準エラーの文も今と同じ形である（文は約束に含めない。`docs/dev/chief_architecture.md` の 4.1）。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A。要件書 §4.2 のとおり、`docs/dev/security.md` を適用する条件に当たらない。

祖先の照合の守り（0149 の AC-39）について:

-   失敗の回は何も決めず、送らない（§3.4）。記録を書くのは、`awaitIdle` の上限を過ぎた回の今の上限の処理だけで、排他の中の照合を通ったときだけである。送るのは、照合が通り、一覧を読めた回の判定の後だけで、今と同じである。
-   照合が不一致と読んだときは、数によらずその回に拒む（§3.3・§3.4）。
-   送る直前と記録を書く直前の照合は、排他の中で 1 回の失敗で拒む（§2.1）。

## 6. 処理フロー詳細 (Processing Flow Details)

§2.2 の図 2-1 のとおりである。待機の 1 回の流れのほか、依頼の終わりの判定（`backgroundSettled`・`stillWaiting`、`staff.go:1620-1692`）と、その後の結果の読み取り（`result`）は変えない。`stillWaiting` の Herdr の読み取りの失敗は、今と同じく、その回を終わりと読まないだけで、数えない。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

-   **失敗の種類:** `herdrFailureOf` の表のテストで、4 つの種類と、時間切れと終了コードが `errors.Join` で両方あるときに時間切れになることを確かめる。`errors.Join(context.Canceled, ExitError{Code: -1})` と `ExitError{Code: -1}` が `herdrFailureOther` になることも確かめる。取り消しの条件だけが働く入力として、`errors.Join(context.Canceled, ExitError{Code: 1})` が `herdrFailureOther` になることも確かめる（要件書 AC-13）。
-   **依頼の終わりを待つ間:** `internal/chief/staff_next_test.go` の staff の世界（`staffWorld`）で、`herdr agent list` の答えを回ごとに替えて確かめる。
    -   1 回か 2 回失敗した後に読めるとき、止まらずに依頼の終わりを読み、失敗しなかったときと同じ結果になること（要件書 AC-01）。
    -   連続 3 回の失敗で `stopped` / `unreadable` になり、記録が残り、`detail` が失敗の種類の名前であること（要件書 AC-03・AC-13）。
    -   失敗が続く間に上限を過ぎると `timeout` になること。3 回目の失敗の回が上限を過ぎた回でもあれば `unreadable` になること（要件書 AC-02・AC-04）。
-   **待機中の照合:** 3 つの待機のそれぞれで、`herdr pane process-info` の答えを回ごとに替えて確かめる。
    -   1 回か 2 回失敗した後に読めるとき、拒まずに続くこと（要件書 AC-05）。
    -   照合の失敗の回に一覧の結果を使わないこと（要件書 AC-06）。`awaitEnd` と `awaitIdle` では、その回に一覧が質問の pane を示しても `waiting_human` にならないことで確かめる。`herdr pane process-info` は待機の照合の 1 回だけ失敗させ、一覧の質問の pane もその回だけ示し、結果が失敗しなかったときと同じ（エラーなし）であることを確かめる。そうしないと、誤ってその回に一覧を読む実装も、排他の中の照合（1213 行目）の失敗で拒まれ、`waiting_human` にならずに通ってしまう。`awaitNoQuestion` は `waiting_human` を返さないので、その回に一覧が質問の pane を示さなくても（または読めなくても）待ちを終えないことで確かめる。
    -   連続 3 回で今の拒否になること（要件書 AC-07）。
    -   ちょうど 1 回の失敗の回の後に、前面のプロセスグループが変わった回は拒み、その回の後に待機の 1 回を読まないこと（照合の回数で確かめる）。先立つ失敗の回を 2 回にすると、不一致も数える誤った実装も 3 回目で同じ拒否になり、見分けられない。staff 稼働中の記録が別の run を指す回は `drift` で止まること（要件書 AC-08）。新しい `TestStaffNextWaitsStopOnChangeAfterFailedRound` で、3 つの待機の場合を確かめる（既存の `TestStaffNextChangeDuringWait` は変えない）。
-   **交互の失敗:** `awaitEnd` で、照合・一覧・照合の順に失敗すると拒否に、一覧・照合・一覧の順に失敗すると停止になること（要件書 AC-11）。失敗・成功・失敗・失敗のように、失敗が合わせて 3 回以上あっても間に成功した回を挟むと止まらないこと（要件書 AC-10）。
-   **送る直前の照合:** 待機の照合が通った後、排他の中の照合で `herdr pane process-info` がちょうど 1 回失敗すると、`not_staff_pane` / `unverifiable` で拒み、何も書かないこと（要件書 AC-09）。待機のループの中から呼ばれる `waitHuman` の照合（1213 行目）で確かめる。`pollCaller` に誤って通しやすいのがこの照合だからである。既存の `TestStaffNextRecheckBeforeWrite` と `TestStaffNextRecheckAfterPhase9Reads` は前面のプロセスグループの変化を確かめるもので、これに当たらないので、新しく書く。
-   **失敗の回の上限の処理:** `awaitIdle` で、待機の照合が Herdr の読み取りで失敗し、その回に待ちの上限（`staffBeforeSendWait`）を過ぎ、`finishBeforeInput` の排他の中の照合（1151 行目）の `herdr pane process-info` も失敗するとき、`not_staff_pane` / `unverifiable` で拒み、記録を変えないこと（要件書 AC-06・AC-09）。
-   **既存のテスト:** `TestStaffNextResumeWithHerdrUnreadable`（`internal/chief/staff_next_test.go:1103`）の「during the assignment」の場合は、`detail` が `herdr_unreadable` であることを確かめている。失敗が続く場合として、新しい `detail` の名前を確かめるように直す。
-   **壊しての確かめ:** 実装のときに次を確かめ、結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
    -   `staffHerdrReadAttempts` を 1 にすると、1 回の失敗の後に続くことを確かめるテストが失敗すること。
    -   成功した回に数を戻さないようにすると、間に成功した回を挟むテストが失敗すること。
    -   照合の不一致も数えるようにすると、前面のプロセスグループが変わった回のテストが失敗すること。
    -   照合の失敗の回にも一覧を読んで判定するようにすると、要件書 AC-06 のテストが失敗すること。
    -   `awaitEnd` で照合が通った時点で数を 0 に戻すようにすると、照合が通り一覧が 3 回続けて失敗するテスト（要件書 AC-03）が失敗すること。
    -   排他の中の照合を `pollCaller` に通すと、要件書 AC-09 のテストが失敗すること。
-   **プロトコル番号:** 定義の `--protocol` が定数と等しいことは `cmd/chief/docs_test.go::TestDocumentedProtocolMatches` が、ガイドの値の表が等しいことは `cmd/chief/docs_test.go::TestGuideProtocolMatchesTool` が確かめる（どちらも既存。要件書 AC-17）。定数が `origin/main` の値 + 1 であることは、マージのときに `mergepr` が確かめる（`CLAUDE.md`「Protocol numbers」。要件書 AC-16）。

### 7.2. 統合テスト・セキュリティテスト

N/A。実際の Herdr を使う統合テストは足さない。Herdr の一時的な失敗は、実物では起こせないためである。

## 8. 実装優先順位 (Implementation Priorities)

1. §3.1 の失敗の種類と、§3.2 の数を置く。
2. §3.3 の照合の拒否の印を足す。
3. §3.4 で 3 つの待機を直す。
4. テストを足し、既存のテストを直す。
5. プロトコル番号を上げ、定義とガイドの番号をそろえ、`docs/dev/chief_architecture.md` を直す。

## 9. 将来の拡張性 (Future Extensibility)

-   #995 で `unknown` を正規の状態として読むようになれば、一覧の読み取りの失敗はさらに減る。本タスクの数え方はそのまま使える。
-   ほかの Herdr の読み取り（`staff-release` など）でも一時的な失敗を許すことになったら、§3.1 と §3.2 を使い回せる。

## 変更履歴

- 2026-12-15 承認（isseis、#1418）
