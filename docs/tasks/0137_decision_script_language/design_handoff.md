# 設計への申し送り：判定のシェルスクリプトを、origin/main からビルドする Go の判定のツールに移す

`01_requirements.md` の起草時に挙がった設計・実装上の論点を記録する。`02_architecture.md` でそれぞれの扱い（採用した方針、または該当しない理由）を記録すること。

## H-01: `origin/main` のツリーの取り出し方とビルドの仕方

-   **懸念:** 今の手順は、`git rev-parse --verify 'refs/remotes/origin/main^{commit}'` で解決したコミットから、`git --no-replace-objects show` でスクリプトを 1 つ取り出す（`.claude/commands/_lib/cross-check-review.md:101-104`）。Go のツールをビルドするには、ツールの依存するパッケージと `go.mod` を含むツリーが要る。ビルドの環境も、作業ツリーの `go.work`、利用者の `GOFLAGS`・`GOENV`、`GOTOOLCHAIN` の影響を受けうる。`make coverage-compare` は、`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off` でこれを抑えている（`Makefile:146-148`）。ただし、`make coverage-compare` がビルドするのは作業ツリーである（`Makefile:180`）。replace ref については、`review-records.sh` と `high-review-decision.sh` の取り出しは `--no-replace-objects` を付けるが、`adr-correction-candidates.sh` の取り出しは付けていない（`.claude/commands/fixpr.md:730`）。
-   **重要な理由:** 作業ツリーやブランチのファイル、Go の環境、共有のビルドキャッシュがビルドに効くと、審査されるブランチやエージェントが判定を変えられる（AC-02・AC-05）。また、`go` が取得を試みると、ネットワークに接続する（AC-04）。要件では、ビルドキャッシュは呼び出しごとに隔離し、replace ref と graft は 3 つの判定のどれにも効かないと決めた（`01_requirements.md` の「要件定義の際に決めたこと」）。
-   **候補案:**
    -   `git --no-replace-objects archive <commit>` で、ツールが要るパスだけを作業ツリーの外の一時ディレクトリに展開し、環境変数を、`PATH`・`HOME`・`TMPDIR` と、`make coverage-compare` と同じ値（`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`）と、一時ディレクトリの中の空の `GOCACHE` だけから組み立ててビルドする。`make coverage-compare` の値を足すだけでは、呼び出し元の `GOCACHEPROG` や `GOROOT` が残る（AC-05）。graft（`info/grafts`）も効かない形を確かめる。`git archive` は `info/attributes` と `core.attributesFile` の `export-ignore`・`export-subst` にも従うので、属性が取り出すツリーを変えない形（ツリーのオブジェクトから直接取り出すなど）にする。
    -   取り出しからビルドと実行までを 1 つの make のターゲットか小さな起動コマンドにまとめ、手順はそれを呼ぶだけにする。ただし、その起動コマンド自体も `origin/main` から取り出す必要がある。
-   **関連 F-/AC-:** F-001、AC-02〜AC-05

## H-02: ツールの数・名前・パッケージの構成

-   **懸念:** 3 つの判定を、1 つのツールのサブコマンドにするか、判定ごとに分けるかを決める必要がある。`internal/chief/task.go` も計画書の実装モデル要件を Go で読んでおり、`TestMarkerReadingMatchesDecisionScript`（`internal/chief/markers_parity_test.go:43`）が `high-review-decision.sh` と読み方の一致を確かめている。
-   **重要な理由:** 判定のツールと `chief` が計画書の読み方を別々に持つと、写しの同期という今の問題が Go の中に残る（`CLAUDE.md` の DRY）。一方で、`chief` はインストール型ツールなので、共有するパッケージを変えると `chief` の入れ直しの要否に影響しうる。
-   **候補案:** 計画書と `_context.md` の読み方を 1 つの `internal/` のパッケージに置き、判定のツールと `chief` の両方から使う。読み方の一致のテストは、同じコードを使うことで要らなくなるかを確かめる。
-   **関連 F-/AC-:** F-001・F-002、AC-01・AC-07

## H-03: 開発ツールの種類での位置づけと、規則の文

-   **懸念:** `dev_tools.md` の「Kinds of tools」は、インストール型ツール・都度ビルド型ツール（作業ツリーからビルドする）・CI 専用ツールの 3 つを定める（`docs/dev/conventions/dev_tools.md:10-28`）。判定のツールは、どれにも当たらない。Rule 5 の「What agents do not do」はインストール型ツールに当てる規則である。しかし、エージェントが手順の中でツールをビルドして走らせることは、今の規則にない形である。
-   **重要な理由:** 種類の名前と規則の文があいまいだと、エージェントが判定のツールを作業ツリーからビルドしてよいと読み違えうる（AC-02・AC-13）。
-   **候補案:** 都度ビルド型ツールの一種として「`origin/main` からビルドするもの」を足すか、新しい種類の名前を定め、用語集に加える。Rule 5 には、この種類のツールについて、ビルドするのは `origin/main` のツリーだけであることを書く。
-   **関連 F-/AC-:** F-004、AC-19

## H-04: 環境からの切り離し

-   **懸念:** 今のスクリプトは、`env -i` で `PATH`・`HOME`・`TMPDIR` だけを残し、`GIT_` の変数を unset し、関数を unset してから git を呼ぶ（`.claude/commands/_lib/review-records.sh:281-292`）。Go のツールでも、子の git の環境から `GIT_` の変数を除くなど、同じ性質（AC-10）を保つ必要がある。`GIT_CONFIG_*`、`GIT_DIR`、`GIT_OBJECT_DIRECTORY` などは、読むリポジトリそのものを変えうる。
-   **重要な理由:** 呼び出し元の環境が判定を変えると、AC-10 に反する。
-   **候補案:** ツールが git を起動するときの環境を明示的に組み立て、残す変数を固定の一覧にする。テストで `GIT_` の変数を設定して、判定が変わらないことを確かめる。
-   **関連 F-/AC-:** F-002、AC-10

## H-05: ガードのテストの移し方と、契約の同一性の確かめ方

-   **懸念:** 今のガードのテストは、シェルスクリプトを bash で走らせて出力を確かめる（`cmd/yt2column/review_records_test.go` の `runScript` ほか）。呼び出し元の形を確かめるテスト（`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`）は、取り出しのコマンドの形を見る。移した後は、同じ入力の表でツールを確かめる形に改める必要がある。消すテストがあれば、カバレッジの比較が要る（`CLAUDE.md` の「Testing Strategy」）。
-   **重要な理由:** AC-08 は、今のテストの入力に対して同じ結果を返すことを求める。要件では、ツールを呼び出し元の切り替えより前の PR で `main` に入れると決めた（AC-16）。そのため、ツールを入れる PR と切り替える PR の間、スクリプトとツールが `main` に並ぶ。
-   **候補案:** ツールを入れる PR で、スクリプトとツールの両方を同じ表で走らせて結果の一致を確かめる。切り替えの PR でスクリプトを消し、表をツールだけのテストに残す。
-   **関連 F-/AC-:** F-002・F-004、AC-08・AC-09・AC-16・AC-17

## H-06: ビルドの所要時間の実測

-   **懸念:** 2026-11-30 に手元で、判定のツールの代わりに `cmd/coveragecompare` をビルドして測った。利用者のビルドキャッシュを使うと 0.05〜0.62 秒、空のビルドキャッシュでは、ほかの重い処理と並んだ状態で 6.7〜11.0 秒（CPU 時間 13.6〜14.7 秒）だった（`01_requirements.md` の「要件定義の際に決めたこと」）。要件では呼び出しごとに空のキャッシュでビルドすると決めたので、後者が 1 回の呼び出しの費用になる。判定のツールそのものの時間と、1 回の `/runpr` や PR の作成で呼ぶ回数は、まだ測っていない。
-   **重要な理由:** 1 回の時間と呼ぶ回数の積が、手順の所要時間に加わる。要件は上限の数値を決めず、測った値を設計の PR のレビューで人が確かめることにした（`01_requirements.md` 4.1）。
-   **候補案:** 判定のツールの試作を空のビルドキャッシュでビルドして時間を測り、手順ごとの呼び出しの回数を数えて、設計書に記録する。重い処理が並んで走っていない状態で測る。
-   **関連 F-/AC-:** 4.1
