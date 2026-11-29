# 設計への申し送り：判定のシェルスクリプトを、origin/main からビルドする Go の判定のツールに移す

`01_requirements.md` の起草時に挙がった設計・実装上の論点を記録する。`02_architecture.md` でそれぞれの扱い（採用した方針、または該当しない理由）を記録すること。

## H-01: `origin/main` のツリーの取り出し方とビルドの仕方

-   **懸念:** 今の手順は、`git rev-parse --verify 'refs/remotes/origin/main^{commit}'` で解決したコミットから、`git --no-replace-objects show` でスクリプトを 1 つ取り出す（`.claude/commands/_lib/cross-check-review.md:101-104`）。Go のツールをビルドするには、ツールの依存するパッケージと `go.mod` を含むツリーが要る。ビルドの環境も、作業ツリーの `go.work`、利用者の `GOFLAGS`・`GOENV`、`GOTOOLCHAIN` の影響を受けうる。`make coverage-compare` は、`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off` でこれを抑えている（`Makefile:146-148`）。ただし、ビルドするのは作業ツリーである（`Makefile:180`）。replace ref については、`review-records.sh` と `high-review-decision.sh` の取り出しは `--no-replace-objects` を付けるが、`adr-correction-candidates.sh` の取り出しは付けていない（`.claude/commands/fixpr.md:730`）。
-   **重要な理由:** 作業ツリーやブランチのファイルがビルドに混ざると、審査されるブランチが判定を変えられる（AC-02）。また、`go` が取得を試みると、ネットワークに接続する（AC-04）。
-   **候補案:**
    -   3 つの判定とも、replace ref が取り出すツリーを差し替えない形にそろえるかを決める。
    -   `git --no-replace-objects archive <commit>` で、ツールが要るパスだけを作業ツリーの外の一時ディレクトリに展開し、`make coverage-compare` と同じ環境の変数でビルドする。
    -   取り出しからビルドと実行までを 1 つの make のターゲットか小さな起動の命令にまとめ、手順はそれを呼ぶだけにする。ただし、その起動の命令自体も `origin/main` から取り出す必要がある。
-   **関連 F-/AC-:** F-001、AC-02〜AC-04

## H-02: ツールの数・名前・パッケージの構成

-   **懸念:** 3 つの判定を、1 つのツールのサブコマンドにするか、判定ごとに分けるかを決める必要がある。`internal/chief/task.go` も計画書の実装モデル要件を Go で読んでおり、`TestMarkerReadingMatchesDecisionScript`（`internal/chief/markers_parity_test.go:43`）が `high-review-decision.sh` と読み方の一致を確かめている。
-   **重要な理由:** 判定のツールと `chief` が計画書の読み方を別々に持つと、写しの同期という今の問題が Go の中に残る（`CLAUDE.md` の DRY）。一方で、`chief` はインストール型ツールなので、共有するパッケージを変えると `chief` の入れ直しの要否に影響しうる。
-   **候補案:** 計画書と `_context.md` の読み方を 1 つの `internal/` のパッケージに置き、判定のツールと `chief` の両方から使う。読み方の一致のテストは、同じコードを使うことで要らなくなるかを確かめる。
-   **関連 F-/AC-:** F-001・F-002、AC-01・AC-06

## H-03: 開発ツールの種類での位置づけと、規則の文

-   **懸念:** `dev_tools.md` の「Kinds of tools」は、インストール型ツール・都度ビルド型ツール（作業ツリーからビルドする）・CI 専用ツールの 3 つを定める（`docs/dev/conventions/dev_tools.md:10-28`）。判定のツールは、どれにも当たらない。Rule 5 の「What agents do not do」はインストール型ツールに当てる規則である。しかし、エージェントが手順の中でツールをビルドして走らせることは、今の規則にない形である。
-   **重要な理由:** 種類の名前と規則の文があいまいだと、エージェントが判定のツールを作業ツリーからビルドしてよいと読み違えうる（AC-02・AC-12）。
-   **候補案:** 都度ビルド型ツールの一種として「`origin/main` からビルドするもの」を足すか、新しい種類の名前を定め、用語集に加える。Rule 5 には、この種類のツールについて、ビルドするのは `origin/main` のツリーだけであることを書く。
-   **関連 F-/AC-:** F-004、AC-16

## H-04: 環境からの切り離し

-   **懸念:** 今のスクリプトは、`env -i` で `PATH`・`HOME`・`TMPDIR` だけを残し、`GIT_` の変数を unset し、関数を unset してから git を呼ぶ（`.claude/commands/_lib/review-records.sh:227-238`）。Go のツールでも、子の git の環境から `GIT_` の変数を除くなど、同じ性質（AC-09）を保つ必要がある。`GIT_CONFIG_*`、`GIT_DIR`、`GIT_OBJECT_DIRECTORY` などは、読むリポジトリそのものを変えうる。
-   **重要な理由:** 呼び出し元の環境が判定を変えると、AC-09 に反する。
-   **候補案:** ツールが git を起動するときの環境を明示的に組み立て、残す変数を固定の一覧にする。テストで `GIT_` の変数を設定して、判定が変わらないことを確かめる。
-   **関連 F-/AC-:** F-002、AC-09

## H-05: ガードのテストの移し方と、契約の同一性の確かめ方

-   **懸念:** 今のガードのテストは、シェルスクリプトを bash で走らせて出力を確かめる（`cmd/yt2column/review_records_test.go:1167` ほか）。呼び出し元の形を確かめるテスト（`TestReviewRecordsCallSite`・`TestHighReviewDecisionCallSite`・`TestADRCorrectionCandidatesCallSite`）は、取り出しの命令の形を見る。移した後は、同じ入力の表でツールを確かめる形に改める必要がある。消すテストがあれば、カバレッジの比較が要る（`CLAUDE.md` の「Testing Strategy」）。
-   **重要な理由:** AC-07 は、今のテストの入力に対して同じ結果を返すことを求める。移す PR の中で、スクリプトとツールの両方に同じ入力を与えて比べる段階を置くかを決める必要がある。
-   **候補案:** 切り替えの PR の中で、まずスクリプトとツールの両方を同じ表で走らせて結果の一致を確かめ、その後にスクリプトを消して、表をツールだけのテストに残す。
-   **関連 F-/AC-:** F-002・F-004、AC-07・AC-08・AC-14

## H-06: ビルドの所要時間の実測

-   **懸念:** 2026-11-30 に手元で測った `cmd/coveragecompare` のビルドは、ビルドキャッシュが温まった状態で 0.62 秒、2 回目は 0.05 秒だった（`01_requirements.md` の「要件定義の際に決めたこと」）。ビルドキャッシュが冷えた状態（新しいマシン、`go clean -cache` の後、クラウドのセッション）の時間は、まだ測っていない。判定のツールは、1 回の `/runpr` や PR の作成で何度も呼ばれる。
-   **重要な理由:** 冷えた状態の時間が大きいと、手順の所要時間が延びる。本書は上限の数値を決めず、設計で測ることにした（`01_requirements.md` 4.1）。
-   **候補案:** 判定のツールの試作をビルドキャッシュが冷えた状態と温まった状態でビルドし、時間を設計書に記録する。冷えた状態の時間が手順の所要時間に比べて無視できないときは、要件の決定の変更として `01_requirements.md` に戻す。
-   **関連 F-/AC-:** 4.1
