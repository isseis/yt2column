# アーキテクチャ設計書：拡張機能のアイコン（公開用のビルドと開発用のビルド）

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-01 |
| Review date | 2026-12-02 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-005 を実現する設計を定める。

- 両方のビルドの成果物にアイコンの PNG を入れ、manifest から参照させる。開発用のビルドだけが開発用のアイコンを持つ。
- 成果物の検査は、アイコンの参照・形式・寸法を確かめる。元の SVG と PNG のずれは、拡張のテストで捉える。
- PNG とハッシュの記録は、新しい開発ツールが元の SVG から作る。

本書の行番号は、コミット `54dc0779`（`origin/main`）で確かめた。

**現状の仕組み:**

- `extension/static/manifest.json` は `icons` を持たず、`action` は `default_popup` だけを持つ（`extension/static/manifest.json:13-15`）。
- ビルド（`extension/scripts/build.ts`）は、`tsc` の出力の後に `static/` の全体を出力のディレクトリへ写す（`build.ts:265-269`）。開発用のビルドは、その後で `manifest.json` と `buildKind.js` を書き換える（`build.ts:270-281`）。
- 公開用と開発用のビルドの違い（出力のディレクトリ、記事生成モジュールの main のパッケージ、開発用の manifest、ビルドの種類のモジュール）は、`extension/scripts/build-variant.ts` の 1 か所で宣言する。ビルドと成果物の検査の両方がそこから読む（`build-variant.ts:1-4`）。
- 成果物の検査（`extension/scripts/check-dist.ts` の `checkDist`、`check-dist.ts:462-507`）は次を確かめる。
  - 成果物のファイルが、決まったものに限られること（`expectedFiles`、`check-dist.ts:108-123`）。決まったものとは、`src/` の `.ts` から作った `.js`、`static/` のファイル、ビルドの種類のモジュール、記事生成モジュール、`wasm_exec.js` である。
  - `static/` の写しが元と同じバイトであること。ただし `manifest.json` と `buildKind.js` は飛ばす（`staticCopyViolations`、`check-dist.ts:314-336`）。
  - manifest の 3 つの参照（`action.default_popup`・`background.service_worker`・`options_ui.page`）が成果物の中にあること。値が文字列でないときは黙って飛ばす（`referenceViolations`、`check-dist.ts:218-241`）。
- 開発ツールが外部のコマンドを起動するときは、`internal/cmdrunner` を使う。`cmdrunner.NewOS(opts Options)` が、子プロセスの環境（`Env`）、作業ディレクトリ（`Dir`）、プロセスグループごとの停止（`ProcessGroup`）、出力の上限（`MaxOutput`）を決めた `Runner` を作る（`internal/cmdrunner/runner.go:21-61`、`96`）。
- 開発ツールの `main` は、`internal/signalrun` の `Run` で走らせると、SIGINT・SIGTERM・SIGHUP を受けたときに `context` を取り消せる（`internal/signalrun/signalrun.go:42`）。
- 都度ビルド型ツールの make のターゲットは、今は `coverage-compare` と `ext-coverage-compare` だけである（`Makefile:156-230`）。そのレシピは `internal/devguard/makefile_test.go` のテストが確かめている。

**設計原則:**

- **違いは 1 か所で宣言する:** 次の宣言は `build-variant.ts` に足す。ビルドと成果物の検査は、そこから読む。今の公開用と開発用の違いの扱い（`build-variant.ts:1-4`）を、そのまま広げる。
  - アイコンのサイズ
  - 成果物の中のアイコンのパス
  - 開発用のビルドが上書きするファイルと、その元
- **開発用のビルドは、`static/` の写しを上書きして違いを作る:** 開発用のビルドは、すでに `manifest.json` と `buildKind.js` をこの形で書き換えている。アイコンも同じ形にする（下の「設計の際に決めたこと」の「開発用のアイコンを入れる仕組み」）。
- **形の違う値は直さずに違反にする:** 成果物の検査は、manifest の `icons` と `action.default_icon` を決めた形だけで受け入れる。それ以外の形は違反として報告する（`CLAUDE.md` の「Reject, don't normalize」、要件書 AC-10）。読めない元のファイルも、比べるものがないとは読まず、違反とする。
- **PNG はビルドの外で作る:** ビルドは SVG を PNG に変換しない。開発者は、元の SVG を直したときだけ開発ツールで PNG とハッシュの記録を作り、コミットする（要件書の「PNG の作り方」）。
- **新しい依存を足さない:** 次の 3 つは、どれも新しい依存を使わずに作る（要件書 AC-18）。
  - 成果物の検査の PNG の確かめ: Node の標準ライブラリ（`node:zlib`）を使う。
  - SVG を読むテスト: 既存の開発用の依存（`jsdom`、`check-dist.ts:18`）を使う。
  - 開発ツール: Go の標準ライブラリと既存の `internal/cmdrunner`・`internal/signalrun` を使う。

**設計の際に決めたこと（2026-12-01）:**

- **開発用のアイコンを入れる仕組み（[design_handoff.md](design_handoff.md) の H-04）:** 開発用のビルドだけが、公開用のアイコンと同じパスに開発用のアイコンを上書きする。
  - 公開用のアイコンの PNG は `extension/static/icons/` に置き、両方の成果物に写す。
  - 開発用のアイコンの PNG は、`static/` の外の `extension/icons/dev/` に置く。
  - 開発用のビルドだけが、`static/` を写した後に、同じパス（`icons/icon-<サイズ>.png`）を開発用のアイコンで上書きする。
  - manifest のアイコンの参照は両方のビルドで同じで、成果物のファイルの集合も同じである。開発用の manifest の規則（`devManifest`、`build-variant.ts:79-94`）は変えない。
  - 理由: 開発用のビルドは、`static/` の写しの一部（`manifest.json` と `buildKind.js`）をすでに書き換えている。アイコンもこれと同じ形になるので、ビルドと検査の変更が小さく、開発用の成果物に使わない公開用のアイコンも残らない。公開用のビルドは `static/` しか写さないので、公開用の成果物に開発用のアイコンが入らないことは仕組みで保たれる。成果物の検査は、それをバイトの比較で確かめる（AC-06・AC-07）。
  - 採らなかった案: 開発用のアイコンを別のパスで開発用の成果物に写し、`devManifest` がアイコンの参照を書き換える案。manifest の規則と検査の規則が両方とも複雑になり、開発用の成果物に使わない公開用のアイコンが残る。
  - 人が選んだ。
  - ADR: [ADR-0026](../../dev/adr/0026-extension-platform.md) を更新した（論点 2・決定 2、成果物の構成の決定の文、結果）。ADR-0026 は、仕組みを 0147 の設計で決めると書いていたためである。
- **PNG とハッシュの記録を作るツール（H-05）:** 都度ビルド型ツールの開発ツール `iconpng`（`cmd/iconpng` と `internal/iconpng`）を作る（3.3 節、6.1 節）。
  - `make icons` が、実行のたびに一時ディレクトリへビルドして走らせる。
  - ツールは、Chrome for Testing の `chrome-headless-shell`（下の「描かせる Chrome」）を起動して SVG を描かせ、8 つの PNG とハッシュの記録を書く。
  - 理由: SVG を直すたびに繰り返す作業なので、手で行う手順よりも誤りが起きにくい。
    - 判断と副作用を持つツールは Go で書き、テストを付ける（[dev_tools.md](../../dev/conventions/dev_tools.md) の Rule 1）。SHA-256 は Go の標準ライブラリで求められる。
    - 都度ビルド型ツールにすれば、インストールもプロトコル番号も要らない（dev_tools.md の「Per-run tools」）。
    - Chrome の描画系を使うのは、拡張の対象のブラウザであり、アイコンを実際に描くのも Chrome だからである。この設計の作成時に、手元の Google Chrome をヘッドレスで起動し、SVG から 16×16 の RGBA（透明度あり）の PNG を作れることを確かめた。
  - 採らなかった案:
    - `development.md` に手で行う手順だけを書く案（作り直しのたびに誤りうる）。
    - シェルスクリプトにする案（判断を持つツールは Go で書く規則に合わない）。
    - インストール型ツールにする案（めったに使わないツールに、インストールとプロトコル番号の管理は見合わない）。
    - `rsvg-convert` を使う案（開発者に追加のインストールが要る）。
  - この選択で、要件書の決定のうち文書の更新の範囲とセキュリティの記述が変わる。そのため、要件書を `draft` に戻して改めた（要件書の「PNG とハッシュの記録を作るツール」「文書の更新の範囲」、§3.2、§4.2、AC-24・AC-25）。
  - 人が選んだ。
  - ADR: なし。
    - 既存の開発ツールの規則（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)、dev_tools.md）に従ってツールを 1 つ足すだけで、方針を変えないためである。
    - 生成したファイルをコミットしてハッシュで守る形は、このタスクのアイコンだけに使う。ほかの構成要素やタスクを縛らない。
    - `chrome-headless-shell` が要ることは、ADR-0026 の「結果」に書いた。
- **描かせる Chrome（H-05）:** ツールが起動するのは、Chrome for Testing の `chrome-headless-shell` とする。開発者がふだん使う Google Chrome は使わない。開発者は、`chrome-headless-shell` を一度取得して手元に置き、その実行ファイルを `CHROME` で指す（3.3 節）。既定のパスは持たない。
  - 理由: クロスチェックのレビューで、次のことが分かった。手元の Google Chrome（macOS、版 158）をヘッドレスで起動すると、Chrome は Google のアップデータ（GoogleUpdater）を起動する。アップデータは別のプログラムなので、Chrome の起動の指定では止まらない。
    - アップデータは、開発者の本物のホームの下（`~/Library/Application Support/Google/GoogleUpdater/`）に設定とログを書いた。前の確認から時間が経っていれば、更新の確認でネットワークに通信する。
    - アップデータのプロセスは、Chrome の終了の後も残る。ツールがプロセスグループごと止めると、アップデータを途中で止めうる。グループの外にいて標準エラーを持ち続けると、正しく描けた起動が待ち時間の上限で失敗しうる。
    - `chrome-headless-shell` は自動化のための Chrome の配布物で、アップデータを持たない。描画は Chrome と同じ描画系である。
  - 確かめていないこと: `chrome-headless-shell` が、3.3 節の起動の指定で、アップデータもキーチェーンも使わずに描けること。計画の最初の手での確かめとする。確かめられないときは、この決定を変える。
  - 採らなかった案: 普通の Google Chrome を使い、アップデータの書き込みと通信を受け入れる案（開発者の設定に触れないという目標に反し、プロセスグループと待ち時間の扱いも難しくなる）。`HOME` を一時のディレクトリにしてアップデータを避けられるかを先に確かめる案（確かめる実験そのものが同じ副作用を起こしうる）。
  - 人が選んだ。
  - ADR: なし（このタスクの中で閉じるため）。
- **16×16 の調整（H-02）:** 16×16 専用の SVG は持たない。どのサイズも同じ元の SVG から作る。
  - 理由: この設計の作成時に、issue #1161 のプロトタイプを Chrome で描いて見た。描いたのは 16×16 と 32×32 で、ライトとダークのツールバーの色の上に置いた。
    - 16×16 では、再生の三角や L 字の矢印などの細部はにじむ。
    - それでも、外形（角丸の矩形と 8 頂点の多角形）と、左に動画・右に記事のページという構図は見分けられた。
    - 要素を減らすと AC-04・AC-09 の要素の扱いが変わり、要件の変更になる。
  - 採らなかった案: 要素を減らすか太くした 16×16 専用の SVG を持つ案。
  - 人が選んだ。
  - ADR: なし（このタスクの中で閉じるため）。
- **外形の縁取り（H-08）:** 両方のアイコンの外形に、各ビルドの配色の明るい色の縁取りを付ける。公開用は `#4285F4`、開発用は `#D4700A` である。縁取りは外形の要素の線（`stroke`）で描き、その太さは 16×16 でちょうど 1 画素になる値とする（3.4 節）。
  - 理由:
    - 縁取りがないと、外形の地の色とダークのツールバーの色の比が 3:1 に届かない。公開用 `#1A5FC8` は 1.85:1〜1.96:1、開発用 `#B45309` は 2.20:1〜2.33:1 である（ツールバーの色は 3.4 節）。
    - 要件書の AC-21 は、縁取りの色と、ライトとダークのどのツールバーの色との比も 3:1 以上とする。2 つの色の相対輝度は、公開用が 0.245、開発用が 0.256 で、どのツールバーの色とも 3:1 以上になる範囲（およそ 0.236〜0.300）に入る。比は 3.10:1〜3.56:1 である（3.4 節）。
    - 各ビルドの色相を保つので、縁取りは外形の地の明るい縁に見え、ビルドの配色から離れない。
    - 縁取りを付ければ、プロトタイプの地の色と中の要素の色（F-001・F-002、AC-22）を変えずに済む。
    - 縁取りと外形の地の比は、公開用が 1.68:1、開発用が 1.46:1 で、3:1 に届かない。AC-21 が求めるのは外形とツールバーの境界であり、縁取りと外形の地の比は求めない。
    - この設計の改訂時に（2026-12-02）、候補の縁取りを付けた両方のアイコンを 16×16 と 32×32 に描き、4 つのツールバーの色（3.4 節）の上に並べて見比べた。
  - 採らなかった案:
    - 白（`#FFFFFF`）の縁取り。改訂前はこれを採っていた（#1274）。
      - ダークのツールバーとの比は最も大きい（11.03:1〜11.69:1）が、ライトのツールバーとの比が 1.00:1 で、AC-21 を満たさない。
      - 改訂前の AC-21 は、背景に溶け込む縁取りを認めていた。しかし、「1 つの色ではライトとダークの両方に 3:1 を満たせない」という前提は、確かめたツールバーの色では成り立たなかった。要件書は AC-21 を厳格な形に戻した（要件書の「要件定義の際に決めたこと」の「外形とツールバーの背景のコントラスト」）。
      - Chrome ウェブストアの指針は、暗いアイコンに白の外側の光彩を勧める（3.4 節）。しかし、白ではライトのツールバーとの境界が見えなくなる。
    - 両方のビルドで共通のグレーの縁取り（`#8A8A8A` か `#8C8C8C`）。AC-21 は満たす（3.20:1〜3.48:1）が、ビルドの配色から離れる。
    - 16×16 で 2 画素の太い縁取り（外形に沿うプレートを敷くのと同じ形）。色の制約は 1 画素のときと同じで、16×16 では中の絵がさらに小さくなる。
    - 両方のビルドで共通の形のプレートを、外形の後ろに敷く案。外形の形でビルドを見分けられなくなり、外形をいちばん後ろに描く AC-04・AC-09 にも合わない。プレートの色も、縁取りと同じ範囲の相対輝度でなければ AC-21 を満たさない。
    - 各配色の淡い色（公開用 `#BFDBFE`、開発用 `#FDE68A`）の縁取り。ライトのツールバーとの比が 1.42:1 と 1.25:1 で、AC-21 を満たさない。
    - 外形の地の色を明るくする案。たとえば公開用を `#4285F4`、開発用を `#D4700A` にすると、ライトとダークの両方で 3.1:1〜3.6:1 になる。
      - しかし、淡い中の要素（動画の印の円と L 字の矢印）と地の比が 3:1 を割るので、中の要素の色も変える必要がある。
      - その結果、F-001・F-002 の配色と AC-22 が変わり、拡張の UI の色（`--primary-bg`）とも離れる。
      - 同じ色を縁取りにだけ使えば、中の要素の色は変えずに済む。
  - 人が選んだ。
  - ADR: なし（`CLAUDE.md` の「Accessibility」の基準を当てはめるだけのため）。
- **128×128 の余白（H-01）:** 128×128 の PNG は、元の SVG を 96×96 に描き、周りに 16 画素ずつ透明の余白を付けて作る。128×128 専用の SVG は持たない。16×16・32×32・48×48 は、元の SVG を画像の全体に描く。
  - 理由: Chrome ウェブストアの指針が、128×128 のアイコンは絵を 96×96 とし、周りの 16 画素を透明の余白にすることを求めるため（3.4 節）。余白はツールが付けるので、元の SVG を増やさずに済む。
  - 採らなかった案: プロトタイプのまま 128×128 の全体に描く案（指針より余白が狭い）。128×128 専用の SVG を持つ案（同じ絵の SVG が増える）。
  - 人が選んだ。
  - ADR: なし（このタスクの中で閉じるため）。
- **`action.default_icon` に並べるサイズ（H-03）:** `16`・`32`・`48` を並べる。`128` は並べない。
  - 理由: ツールバーのアイコンは 16 DIP（装置によらない画素の単位）であり、Chrome は画面の密度に合うサイズを選ぶ。ちょうど合うものがなければ、最も近いものを縮める（3.4 節）。
    - `16`・`32`・`48` は、1 倍・2 倍・3 倍の密度にちょうど合う。
    - `128` は 16 画素の余白を含むので、ツールバーで使うと絵が小さくなる。
  - 採らなかった案: `16` と `32` だけを並べる案（3 倍の画面で 32 を拡大することになる）。4 つとも並べる案（余白のある 128 が選ばれうる）。
  - 設計者が決めた（人に問わなかった）。PR のレビューで異論があれば変える。
  - ADR: なし（このタスクの中で閉じるため）。
- **中の要素の配置と描く順:** 元の SVG の中の要素（外形以外の要素）は、形・位置・描く順を、issue #1161 のプロトタイプのとおりとする。`iconSvg.test.ts` が、各要素の形と位置がプロトタイプの値と同じであること、要素の並びがプロトタイプの順であることを確かめる（3.4 節、7.1 節）。
  - 理由: 要件書の「issue #1161 で決めたこと」は、左上に動画の印、左下に L 字の矢印、右下に記事のページを置き、どれも隠れないことを決めている。しかし、AC-04・AC-09 が求めるのは、要素があること、色、外形が最背面であること、不透明度までで、配置と、中の要素どうしの描く順は求めていない。そのため、要素を別の位置に動かした SVG、極端に縮めた SVG、再生の三角を動画の印の円の下に描いた SVG、見出しと本文を記事のページの下に描いた SVG も、AC の上では通る。設計で値と順をプロトタイプに固定して、この隙間を閉じる。
  - 採らなかった案: 要件書を改め、配置と描く順を AC に加える案。要件書は承認済みで、決めたことの記録はすでにあるので、確かめ方を設計で定めれば足りる。
  - 設計で扱うことは人が選んだ。確かめ方は設計者が決めた。
  - ADR: なし（アイコンの絵柄であり、このタスクの中で閉じるため）。

### 1.1. 申し送りへの対応

| 項目 | 採った方法 |
|---|---|
| H-01（128×128 の余白） | 指針を一次資料で確かめた（3.4 節）。128×128 は、同じ元の SVG を 96×96 に描き、周りに 16 画素の透明の余白を付けて作る。専用の SVG は持たない |
| H-02（16×16 の見え方） | プロトタイプを Chrome で 16×16 に描いて見た。専用の SVG は持たない。縁取りの太さを 16×16 で 1 画素にそろえる（3.4 節） |
| H-03（`action.default_icon` のサイズ） | `chrome.action` の文書を一次資料で確かめた（3.4 節）。`16`・`32`・`48` を並べる |
| H-04（開発用のアイコンを入れる仕組みと混入の防ぎ方） | 開発用のビルドだけが同じパスを上書きする案（申し送りの案 (b)）を採る。開発用のビルドだけが同じパスを上書きする（3.2 節、3.5 節）。<br>・違いは `build-variant.ts` に集め、ビルドと検査の両方がそこから読む。<br>・混入は仕組みで防ぎ、成果物の検査でバイトの比較により確かめる。<br>・AC-08 は、アイコンの参照が両方のビルドで同じなので、今の `devManifest` のまま成り立つ。<br>・ADR-0026 の決定の文は、この仕組みに合わせて更新した |
| H-05（PNG を作るツールと手順） | 都度ビルド型ツール `iconpng` を作り、`make icons` で走らせる。Chrome for Testing の `chrome-headless-shell` を起動して描かせる（3.3 節、6.1 節）。`_checks/` の一時的なスクリプトではない |
| H-06（manifest の形と PNG の形式・寸法の確かめ方） | `extension/scripts/png.ts` を足し、`node:zlib` で AC-12 の条件を確かめる（3.5 節）。<br>・展開したデータの長さを、IHDR から求めた走査線の並びの長さと比べる（インターレースのときは 7 つのパスの合計）。<br>・各行のフィルタの種類が 0〜4 であることも確かめる。<br>・パスの形は、HTML の参照とは別の規則で確かめる |
| H-07（元の SVG とハッシュの記録の置き場所と形） | 元の SVG・開発用のアイコン・記録を `extension/icons/` に、公開用のアイコンを `extension/static/icons/` に置く（3.2 節、3.6 節）。<br>・どちらも `extension/` の中なので、`has-extension-changes.sh` を変えずに CI の拡張のジョブが走る。<br>・記録は、`sha256sum` の出力の形の `extension/icons/SHA256SUMS` とする。<br>・`.gitattributes` で、SVG と記録を `text eol=lf`、PNG を `-text` にする |
| H-08（外形とツールバーの背景のコントラスト） | ツールバーの色を一次資料で確かめた（3.4 節）。各ビルドの明るい色（公開用 `#4285F4`、開発用 `#D4700A`）の縁取りを、16×16 で 1 画素の太さで付ける。比は 3.4 節の表のとおり |
| H-09（意匠とコントラストの確かめ方） | 元の SVG を `jsdom` の XML の読み方で読み、決まった要素と属性だけを受け入れるテストにする（7.1 節）。<br>・要素は `id` で名指す。<br>・比は、SVG から読んだ色と 3.4 節のツールバーの色で求める。<br>・ツールの出力の中身（透明であるべき画素と、外形の地の色の画素）は、ツールが確かめる（3.3 節）。<br>・実際のツールバーでの見え方は、計画の手での確かめに記録する（AC の検証にはしない） |

### 1.2. 概念モデル

矢印 A → B は「A から B を作る、または A を B に写す」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    SVG[("元の SVG<br>extension/icons/")]
    TOOL["iconpng<br>(make icons)"]
    RELPNG[("公開用のアイコン<br>extension/static/icons/")]
    DEVPNG[("開発用のアイコン<br>extension/icons/dev/")]
    REC[("ハッシュの記録<br>extension/icons/SHA256SUMS")]
    BUILD["build.ts"]
    DIST[("公開用の成果物<br>extension/dist/")]
    DISTDEV[("開発用の成果物<br>extension/dist-dev/")]

    SVG --> TOOL
    TOOL --> RELPNG
    TOOL --> DEVPNG
    TOOL --> REC
    RELPNG --> BUILD
    DEVPNG -->|"開発用のビルドだけ"| BUILD
    BUILD --> DIST
    BUILD --> DISTDEV

    class SVG,RELPNG,DEVPNG,REC,DIST,DISTDEV data
    class TOOL newpkg
    class BUILD enhanced

    subgraph Legend["Legend"]
        L1[("ファイル")]
        L2["変更する構成要素"]
        L3["新しい構成要素"]
    end
    class L1 data
    class L2 enhanced
    class L3 newpkg
```

### 1.3. 実装の際に決めたこと（2026-12-02）

- **`cmd/iconpng` はシグナルを保持する:** `cmd/coveragecompare/main.go` の `heldSignals` と同じく、SIGTERM・SIGINT・SIGHUP を `signalrun.Run` の外で購読し続け、2 回目のシグナルでプロセスが即死しないようにする。以前の「通常の `signalrun.Run` を使う」という決定を改める。
  - 理由: `make icons` のレシピは受けたシグナルを tool へ転送する。端末を閉じたときや `timeout make icons` のようにプロセスグループへシグナルが送られると、tool には直接の 1 回とレシピの転送の 1 回で SIGTERM が 2 回届く。通常の `signalrun.Run` は 2 回目で即死するため、Chrome（別のプロセスグループ）が上限なしの孤児で残り、一時ディレクトリと途中のファイルも残る。クロスチェックの指摘で、GNU make 3.81 で再現を確かめた。保持すれば、Chrome の停止は `GroupStopGrace` で時間の上限があり、停止しないときは強制終了される。
  - 採らなかった案: レシピで tool を別のプロセスグループに置く案（ジョブ制御の副作用の確認が要る）、既知の制限として残す案（孤児の Chrome が残りうる）。
  - 人が選んだ（`/runplan` のセッション内の質問）。ADR の判断: なし（開発ツール 1 つの終了処理であり、他タスクを縛らないため）。

### 1.4. 実装の際に決めたこと（2026-12-03）

- **実機での見え方の確認は、Brave だけで行う:** 7.2 節の目で確かめる確認を、Brave のライト・ダーク両テーマで行い、Chrome は省略する。
  - 理由: 両ブラウザのツールバーの背景の色は、ライトがどちらも `#FFFFFF`、ダークが Chrome `#3C3C3C`・Brave `#39393B` と近い（3.4 節）。Brave で形と色の区別を確かめれば、Chrome のツールバーでも同じ意匠がほぼ同じ背景の上で見える（背景の色は近いが同じではない。拡張機能の管理画面の背景の色は Chrome と Brave で比べていないので、Chrome の管理画面は確認しないままにする）。AC-21 のコントラストは、3.4 節の 4 つのツールバーの色のすべてに対して `iconSvg.test.ts` が確かめている。
  - 採らなかった案: Chrome でも同じ確認を行う案（利用者の判断で、確認の手間に対して得られる情報が少ない）。
  - 人が選んだ（`/runplan` のセッション内の質問）。ADR の判断: なし（AC の検証に含めない手での確認の範囲であり、他タスクを縛らないため）。
- **`chrome-headless-shell` の取得手順は、macOS の実測だけを具体的に書く:** 7.2 節と 3.3 節が求める取得方法と実行ファイルの場所は、macOS（Apple Silicon）で実際に使った取得と展開、実行ファイルの場所を書き、ほかの OS は展開したディレクトリの実行ファイルを使うという一般則にとどめる。
  - 理由: 実測したのは macOS だけで、ほかの OS の実行ファイルの場所を確かめていない。確かめていないパスを書かない。
  - 採らなかった案: ほかの OS のパスも一次資料から書く案（このセッションでは実測で確かめられない）。
  - 人が選んだ（`/runplan` のセッション内の質問）。ADR の判断: なし（開発者向けの文書の記述範囲であり、他タスクを縛らないため）。

## 2. システム構成

### 2.1. 全体構成

矢印 A → B は「A が B を読む・呼ぶ・起動する」を表す。点線は今からある関係、実線はこのタスクで足す関係である。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    MAKE["Makefile<br>(icons ターゲット)"]
    CMD["cmd/iconpng"]
    LIB["internal/iconpng"]
    RUNNER["internal/cmdrunner"]
    SIGNAL["internal/signalrun"]
    CHROME["Chrome<br>(ヘッドレス)"]
    VARIANT["build-variant.ts"]
    BUILD["build.ts"]
    CHECK["check-dist.ts"]
    PNGTS["png.ts"]
    ICONTEST["拡張のテスト<br>(アイコン)"]
    MANIFEST[("static/manifest.json")]
    SVG[("元の SVG")]
    ICONS[("アイコンの PNG")]
    REC[("ハッシュの記録")]

    MAKE --> CMD
    CMD --> SIGNAL
    CMD --> LIB
    LIB --> RUNNER
    RUNNER --> CHROME
    LIB --> SVG
    LIB --> ICONS
    LIB --> REC
    BUILD -.-> VARIANT
    CHECK -.-> VARIANT
    BUILD -.-> CHECK
    CHECK -.-> MANIFEST
    BUILD --> ICONS
    CHECK --> ICONS
    CHECK --> PNGTS
    ICONTEST --> VARIANT
    ICONTEST --> PNGTS
    ICONTEST --> SVG
    ICONTEST --> REC

    class MAKE,VARIANT,BUILD,CHECK enhanced
    class CMD,LIB,PNGTS,ICONTEST newpkg
    class RUNNER,SIGNAL,CHROME process
    class MANIFEST,SVG,ICONS,REC data

    subgraph Legend["Legend"]
        L0[("ファイル")]
        L1["今のまま使う構成要素"]
        L2["変更する構成要素"]
        L3["新しい構成要素"]
    end
    class L0 data
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

### 2.2. コンポーネント配置

- **拡張のビルドと検査（TypeScript）:**
  - `extension/scripts/` の `build-variant.ts`・`build.ts`・`check-dist.ts` を変える。
  - PNG の確かめは、`png.ts` に新しく置く。`png.ts` は、成果物の検査と拡張のテストの両方が使う。
- **アイコンのファイル:** 公開用のアイコンは `extension/static/icons/` に置く。元の SVG・開発用のアイコン・ハッシュの記録は `extension/icons/` に置く（3.2 節）。
- **開発ツール（Go）:**
  - `cmd/iconpng`: 引数を読み、シグナルを保持して `signalrun.Run` の下で `internal/iconpng` を呼び、終了コードを決める。
  - `internal/iconpng`: 描かせ方、Chrome の起動の設定（環境変数の allowlist を含む）、出力の確かめ、書き込みを持つ。
  - 外部のコマンドの起動は `internal/cmdrunner` を使い、新しく書かない。
- **拡張のテスト:**
  - `extension/test/` に、次のテストを足す。
    - 元の SVG の意匠とコントラストのテスト
    - ハッシュの記録のテスト
    - `png.ts` のテスト
  - 既存の `manifest.test.ts`・`checkDist.test.ts`・`build.test.ts`・`buildVariant.test.ts` を変える（3.7 節）。
  - WCAG のコントラスト比の計算は、`style.test.ts` から `extension/test/helpers/` に移し、両方から使う。

## 3. コンポーネント設計

### 3.1. 変更するファイルと責務

| ファイル | 変更 | 責務 |
|---|---|---|
| `extension/static/manifest.json` | 変更 | `icons`（4 つのサイズ）と `action.default_icon`（`16`・`32`・`48`）を足す（AC-01〜AC-03） |
| `extension/static/icons/icon-{16,32,48,128}.png` | 新規 | 公開用のアイコン。両方の成果物に写される |
| `extension/icons/release.svg`・`extension/icons/dev.svg` | 新規 | 元の SVG（AC-04・AC-09・AC-15）。成果物には入らない（AC-16） |
| `extension/icons/dev/icon-{16,32,48,128}.png` | 新規 | 開発用のアイコン。開発用のビルドだけが成果物に写す |
| `extension/icons/SHA256SUMS` | 新規 | ハッシュの記録（AC-17） |
| `.gitattributes` | 変更 | 元の SVG と記録を `text eol=lf`、アイコンの PNG を `-text` にする（3.6 節） |
| `extension/scripts/build-variant.ts` | 変更 | アイコンのサイズ、成果物の中のアイコンのパス、開発用のビルドが上書きするアイコンとその元を宣言する（3.2 節）。冒頭の説明に、両方のビルドで共有するアイコンのパスの宣言を足す |
| `extension/scripts/build.ts` | 変更 | 開発用のビルドで、`static/` を写した後に開発用のアイコンを上書きする |
| `extension/scripts/png.ts` | 新規 | PNG の形式を確かめ、寸法を返す（AC-12・AC-13） |
| `extension/scripts/check-dist.ts` | 変更 | 次を確かめる。<br>・アイコンの参照の形・参照先・形式・寸法（AC-10〜AC-13）<br>・開発用のアイコンの上書きと、公開用の成果物への混入（AC-05〜AC-07）<br>・`.svg` のファイルがないこと（AC-16）<br>`staticCopyViolations` は、開発用のビルドが上書きするアイコンを飛ばす |
| `extension/test/manifest.test.ts` | 変更 | manifest のキーの一覧に `icons` を足し、`action` の期待値に `default_icon` を足す。`icons` と `action.default_icon` の値が `build-variant.ts` の宣言と合うことを確かめる |
| `extension/test/checkDist.test.ts` | 変更 | 試験用の成果物の manifest にアイコンを足す。アイコンの検査の受理と違反の場合を足す |
| `extension/test/build.test.ts` | 変更 | 開発用のビルドが開発用のアイコンを上書きすることを確かめる場合を足す |
| `extension/test/buildVariant.test.ts` | 変更 | `iconReplacements` と `devIconSources` が種類ごとに決まった値を返すことを確かめる |
| `extension/test/png.test.ts` | 新規 | `png.ts` の受理と拒否の場合 |
| `extension/test/iconSvg.test.ts` | 新規 | 元の SVG の意匠とコントラスト（AC-04・AC-09・AC-21・AC-22） |
| `extension/test/iconRecord.test.ts` | 新規 | ハッシュの記録と今のファイルの照合（AC-17）、記録のパスと `build-variant.ts` の宣言の照合 |
| `extension/test/helpers/contrast.ts` | 新規 | WCAG の相対輝度とコントラスト比。`style.test.ts:222-235` から移す |
| `extension/test/style.test.ts` | 変更 | コントラスト比の計算を `helpers/contrast.ts` から読む |
| `cmd/iconpng/main.go` | 新規 | 引数を読み、シグナルを保持して `signalrun.Run` の下で `iconpng.Run` を呼び、終了コードを決める |
| `internal/iconpng/` と、その `_test.go` | 新規 | Chrome に描かせるページの用意、起動の設定、出力の確かめ、PNG と記録の書き込み（3.3 節） |
| `internal/config/envaccess_test.go` | 変更 | `allowedEnvRefs` に `cmd/iconpng/main.go` を足す。`cmd/iconpng` が `os.Environ()` を読むためで、[ADR-0024](../../dev/adr/0024-env-access-in-config.md) は、`internal/config` の外でプロセスの環境を読む場所をこのテストの一覧に限っている |
| `internal/testsplit/declare.go` | 変更 | `DevCommands` に `./cmd/iconpng` を足す（`internal/testsplit/declare.go:36-47`）。宣言のない `cmd/` のコマンドは、両方のテストのジョブを走らせるためである（`CLAUDE.md` の `internal/testsplit` の例外） |
| `Makefile` | 変更 | `icons` ターゲットを足す（3.3 節） |
| `internal/devguard/makefile_test.go` | 変更 | `icons` のレシピのテストを足す（3.3 節） |
| `CLAUDE.md` | 変更 | 「Extension Commands」に `make icons` を足す（AC-25） |
| `docs/dev/conventions/dev_tools.md` | 変更 | 都度ビルド型ツールの一覧の説明に `make icons` を足す（AC-25） |
| `docs/dev/conventions/package_reference.md` | 変更 | `cmd/iconpng` と `internal/iconpng` の行を足す（AC-25）。`TestPackageReferenceListsPackages`（`internal/pipeline/pipeline_test.go:632`）が求める |
| `docs/dev/guides/development.md` | 変更 | 開発用のビルドの見分け方にアイコンを足す。置き場所と作り直しの手順と成果物の検査の説明を改める（AC-19・AC-20・AC-23） |
| `docs/dev/adr/0026-extension-platform.md` | 変更 | この PR で、論点 2・決定 2、成果物の構成の決定の文、結果を改めた。実装の PR は、「食い違い」の一文を除く（issue #1161 の「ずれを示す一文を持つ ADR」） |

### 3.2. アイコンのパスと、ビルドの種類の違いの宣言

アイコンのファイルの置き場所は次のとおりとする。パスは `extension/` からの相対パスである。

| ファイル | 置き場所 | 成果物の中のパス |
|---|---|---|
| 公開用のアイコン | `static/icons/icon-<サイズ>.png` | 両方の成果物の `icons/icon-<サイズ>.png`（開発用の成果物では上書きされる） |
| 開発用のアイコン | `icons/dev/icon-<サイズ>.png` | 開発用の成果物の `icons/icon-<サイズ>.png` |
| 元の SVG | `icons/release.svg`・`icons/dev.svg` | なし |
| ハッシュの記録 | `icons/SHA256SUMS` | なし |

`<サイズ>` は `16`・`32`・`48`・`128` である。`build-variant.ts` に、次の宣言を足す。

```ts
/** The sizes the manifest declares an icon for, in pixels. */
export type IconSize = 16 | 32 | 48 | 128;
export const iconSizes: readonly IconSize[];

/** The path of the icon of size in static/ and in the output directory. */
export function iconFile(size: IconSize): string;

/** A file a build writes over its static/ copy, and where it comes from. */
export interface Replacement {
  /** The path in the output directory. */
  readonly output: string;
  /** The source, relative to the extension directory. */
  readonly source: string;
}

/** The icons a build of kind writes over its static/ copies: none for release. */
export function iconReplacements(kind: BuildKind): readonly Replacement[];

/** The development icons' sources, which no release output may contain. */
export function devIconSources(): readonly string[];
```

- ビルドは、開発用のビルドで `iconReplacements("dev")` の各ファイルを写す。
- 成果物の検査は、上書きされたファイルを `iconReplacements(kind)` で照合する。公開用の成果物への混入は `devIconSources()` で確かめる。
- `static/manifest.json` の値は、`manifest.test.ts` が `iconSizes` と `iconFile` と照合する。

`manifest.json` と `buildKind.js` の書き換えは、今の関数（`devManifest`・`buildKindSource`）のまま残し、`Replacement` には含めない。この 2 つは中身を作って書くもので、ファイルを写すものではないためである。

### 3.3. 開発ツール `iconpng`

**呼び出し方:**

```text
make icons CHROME=<chrome-headless-shell の実行ファイルの絶対パス>
iconpng --root <リポジトリのルート> --chrome <chrome-headless-shell の実行ファイルの絶対パス>
```

- **`CHROME` の契約:** `CHROME` は、make のコマンド行か環境変数で与える。既定の値は持たない。`CHROME` がないか空のときは、レシピはツールを起動せず、`CHROME` を与えるよう求める文を出して失敗する。
  - Makefile は、値をレシピの文字列に埋め込まない。環境変数として渡し、レシピのシェルが引用した値をツールの引数にする。値に空白やシェルの記号があっても、シェルの構文にはならない。
  - `chrome-headless-shell` の取得の仕方と、実行ファイルの場所（macOS の実測と、ほかの OS では展開したディレクトリの実行ファイルを使う旨。1.4 節）は、`development.md` に書く（AC-20）。`chrome-headless-shell` 以外のブラウザ（普通の Google Chrome や Brave）を指すことは想定しない。普通の Google Chrome はアップデータを起動するためである（1 章の「描かせる Chrome」）。
- **`make icons` のレシピ:** `coverage_compare` の定義（`Makefile:177-226` の説明と定義）は使い回さない。その定義は、出力の最後の行（`coverage-compare: STOP …`）と終了コード（0・1・3）の取り決めが、`coveragecompare` に固有だからである。`icons` には、次を満たす短いレシピを別に書く。
  - ツールチェーンと設定の影響を受けない環境で、一時のディレクトリへビルドする（`COVERAGE_COMPARE_GOENV` と同じ値、`Makefile:175`）。
  - ツールを走らせ、どの終わり方でも一時のディレクトリを消す。
  - レシピのシェルが受けたシグナルは、ツールに送ってツールが終わるまで待つ。ツールは Chrome を止め、自分の一時のディレクトリを消してから終わる。
  - このレシピの性質（一時のディレクトリを消すこと、`CHROME` を値として渡すこと）は、`internal/devguard/makefile_test.go` のテストで確かめる。`coverage-compare` のレシピのテストと同じ形にする。
- **エージェントが走らせてよいか:** Chrome のバックグラウンドの通信は起動の指定で止めるが、全くないことまでは保証できない。そのため、エージェントは `make icons` を利用者の承認を得てから走らせる（要件書 §4.2、`CLAUDE.md` の「Tool Execution Safety」）。`CLAUDE.md` の `make icons` の行にこれを書く。

**ツールの契約:**

- **引数:** `--root` と `--chrome` は必須で、どちらも絶対パスとする。相対パスや空の値は受け入れない（`PATH` から探さない）。
  - フラグの構文の誤りは `cmd/iconpng` が、絶対パスでないことは `internal/iconpng` が報告する。どちらも `ErrUsage` で、終了コードは `2` である。
- **元の SVG の読み方:** `<root>/extension/icons/release.svg` と `dev.svg` を、それぞれ 1 回だけ読む。描かせるページに埋め込む SVG と、記録に書く SVG のハッシュは、どちらもこの 1 回で読んだバイトから作る。走らせている間に開発者が SVG を保存し直しても、記録と PNG は同じバイトに対応する。
- **置き場所の事前の確かめ:** Chrome を起動する前に、置き場所（`extension/icons/` と `extension/static/icons/` の下）の `.svg` と `.png` のファイルを並べる。ツールが書く 8 つの PNG と元の SVG 2 つのほかに 1 つでもあれば、それを全部示し、消してから走らせ直すよう求めて `ErrPrepare` で終わる。何も書かない。
  - 理由: 強制終了（`SIGKILL` など、ツールが後始末できない終わり方）で残った一時のファイルがあると、ツールが成功しても記録のテスト（AC-17）が失敗し、要件書 AC-24 の「成功の後は AC-17 が通る」が守れない。
  - ツールは、残ったファイルを自分で消さない。名前の形だけでは、ツールの一時のファイルと開発者が置いたファイルを確実には見分けられないためである（「Reject, don't normalize」）。
- **書き込み:** 8 つの PNG を全部作って確かめ終えるまで、置き場所にもハッシュの記録にも書かない。どれか 1 つでも失敗すれば、置き場所の PNG と記録は走らせる前のまま残る（要件書 AC-24）。
  - 各ファイルは、同じディレクトリの一時のファイルに書いてから名前を変える。PNG を先に書き、記録を最後に書く。一時のファイルの名前は `.png` で終える（記録は `.tmp` で終える）。止められて残った PNG の一時のファイルは、記録にない `.png` として記録のテストが捉え（3.6 節）、次の実行では上の事前の確かめが捉える。
  - PNG のハッシュは、書いたバイトから求める。
  - 失敗とシグナルで終わるときは、作った一時のファイルを消す。
- **終了コード:** 成功が `0`、失敗が `1`、引数の誤りが `2` である。

**主な型（Go）:**

```go
// Package iconpng renders the extension's icon PNGs from their source SVGs
// with a headless Chrome and rewrites the hash record.
package iconpng

// Options is what one run needs: the repository root and the Chrome binary,
// both absolute paths, the environment the run starts from, and the factory
// that makes the runner Chrome is started with. Run builds the runner's
// options itself (the environment allowlist, the process group, the output
// cap, and the working directory), so a test can inspect them through the
// factory.
type Options struct {
	Root      string
	Chrome    string
	ParentEnv []string
	NewRunner func(cmdrunner.Options) cmdrunner.Runner
}

// Run renders every icon, checks each rendering, and only then writes the
// PNGs and the hash record. It stops Chrome and removes its temporary files
// when ctx is canceled.
func Run(ctx context.Context, opts Options) error
```

`cmd/iconpng` は、`ParentEnv` に `os.Environ()` を渡す。`NewRunner` には、`cmdrunner.NewOS` を呼んで `cmdrunner.Runner` として返す 1 行の関数を渡す（`NewOS` は `InputRunner` を返すので、そのままでは型が合わない）。テストは、`NewRunner` に偽物を渡して、受け取った `cmdrunner.Options` と起動の引数を記録する。

**Chrome の起動の設定（`docs/dev/security.md` §1 に従う）:** `internal/iconpng` が、次の値の `cmdrunner.Options` を作る。

- **`Env`:** 子プロセスへ渡す環境変数の allowlist で、`HOME`・`TMPDIR` のうち設定されているものだけを渡す。結果は空でも nil にしない。
  - `HOME` は Chrome がユーザーのディレクトリを解決するため、`TMPDIR` は一時のファイルのために要る。
  - allowlist で絞る処理は、`internal/ytdlpsource` の `allowlistEnv`（`internal/ytdlpsource/exec.go:214-230`）と同じ形である。しかし、製品のパッケージを開発ツールの都合で変えないよう、使い回さずに `internal/iconpng` に置く。数行の処理で、許す変数の一覧も違う。
- **`ProcessGroup`・`GroupStopGrace`・`WaitDelay`:** Chrome が起動した子孫のプロセスまで止める。止めるときの猶予（`GroupStopGrace`）と、出力を待つ時間の上限（`WaitDelay`）を、0 でない短い値で明示する。0 のままだと、猶予なしで止めるか、出力を限りなく待つことになる。
- **`MaxOutput`:** 出力の大きさの安全のための上限として、Chrome がふつうに出す量より十分大きい値を与える。`cmdrunner` は、上限を超えた出力を切り詰めず、その起動を `ErrOutputTooLarge` で失敗させる（`internal/cmdrunner/runner.go:116-118`）。ツールはこれを `ErrChrome` とする。標準エラーの末尾だけを示すのは、ツールが自分で行う（4 章）。
- **`Dir`:** ツールの一時のディレクトリとする。

1 回の起動ごとに、次を守る。

- **制限時間:** 60 秒を掛ける。
- **プロファイル:** ツールの一時のディレクトリの中に作る（`--user-data-dir`）。開発者がふだん使うプロファイルには触れない。
- **出力先:** 起動ごとに別の新しいパスを、一時のディレクトリの中に指定する（`--screenshot`）。Chrome が終了コード 0 で終わっても、出力先にファイルがなければ、`ErrRender` とする。
- **描かせるページ:** SVG を HTML に直接埋め込み、一時のディレクトリから `file://` の URL で開かせる。ページには、スクリプトも、画像やスタイルシートなど外部のものの読み込みも許さない Content-Security-Policy（埋め込んだスタイルだけを許す）を付ける。元の SVG に外部の画像や `<script>` が書かれても、Chrome はそれを読まず、実行しない。SVG を別のファイルとして読み込ませないのは、読み込みが終わる前に画面を撮ってしまう競合を避けるためである。
- **描き方:**
  - 1 回の起動で、1 つの SVG の 1 つのサイズを描かせる。画面の大きさは画像の寸法とし、背景は透明とする。
  - 128×128 のページは、SVG を 96×96 で、上と左から 16 画素の位置に描く。ほかのサイズのページは、SVG を画像の全体に描く。

起動の指定は、次の性質をすべて持たせる。指定の正確な綴りと並びは計画で決める。Go のテストは、各性質の指定があることを確かめる。

| 性質 | 理由 |
|---|---|
| ヘッドレスで、装置の倍率を 1 にする | 寸法を画素どおりにする |
| 背景を透明にし、スクロールバーを出さない | 外形の外を透明にする |
| 色のプロファイルを sRGB に固定する | 画面の色のプロファイルで色がずれないようにする |
| 一時のプロファイルを使い、初回の起動の画面・既定のアプリ・拡張・同期を止める | 開発者のプロファイルと設定に触れない |
| バックグラウンドの通信・部品の更新・クラッシュの報告を止める | Chrome 自身の通信を減らす |
| macOS のキーチェーンを使わない（模擬のキーチェーンにする） | 開発者の資格情報の保管庫に触れず、確認の画面で止まらないようにする |

**出力の確かめ:** Chrome が書いた PNG を Go の `image/png` で読み、次を確かめる。合わなければ `ErrRender` とし、何も書かない。これが要件書 §3.2 の受け入れる形・大きさの上限・拒否と、AC-24 の区別できる種類の失敗に当たる。

- ファイルの大きさが上限（そのサイズの RGBA の画像の生のデータの大きさに、余裕を足した値）以下であること。上限を超えるファイルは読まずに `ErrRender` とする。
- PNG のチャンクの並びが、IEND で終わり、その後にバイトがないこと。`image/png` は IEND で読むのを止めるので、チャンクの並びは別に確かめる。成果物の検査（AC-12）で後から失敗するファイルを、書く前に捉えるためである。
- 寸法が期待するサイズであること、透明度を持つ画素の形式であること。
- 4 つの角の画素が透明であること。外形の外であり、背景を透明にし忘れると不透明になる。
- 128×128 では、周りの 16 画素の帯の画素がどれも透明であること。
- 外形の地だけが占める決まった 1 点の画素が、不透明で、SVG の外形の地の色と小さな許容差の中で一致すること。SVG が描かれなかったときや、色のプロファイルで色がずれたときに捉える。点の位置は計画で決め、`viewBox` の座標で宣言する。

**ADR-0026 の対象との関係:** ツールは拡張の成果物を作らない。成果物の構成（ADR-0026）は変えない。

### 3.4. 意匠とコントラスト

**一次資料で確かめたこと（2026-12-01）:**

| 事項 | 値 | 出典 |
|---|---|---|
| Chrome のツールバーの色（ライト） | `#FFFFFF` | chromium.googlesource.com の `main` の次の 3 か所。<br>・`chrome/browser/ui/color/material_chrome_color_mixer.cc` の `mixer[kColorToolbar] = {ui::kColorSysBase};`<br>・`ui/color/sys_color_mixer.cc` の `kColorSysBase = dark_mode ? kColorRefNeutral25 : kColorRefNeutral100`<br>・`ui/color/ref_color_mixer.cc` の基準のパレットの `kColorRefNeutral100 = SkColorSetRGB(0xFF,0xFF,0xFF)` |
| Chrome のツールバーの色（ダーク） | `#3C3C3C` | 同じ基準のパレットの `kColorRefNeutral25 = SkColorSetRGB(0x3c,0x3c,0x3c)`。既定で無効の機能 `kChromeDarkNeutrals26` を有効にしたときだけ `#363840` になる |
| Brave のツールバーの色（ライト） | `#FFFFFF` | brave-core の `master` の次の 2 か所。<br>・`browser/ui/color/brave_color_mixer.cc` の `mixer[kColorToolbar] = {ui::kColorSysBase};`<br>・`ui/color/brave_ref_color_mixer.cc` の `kColorRefNeutral100 = SkColorSetRGB(0xff,0xff,0xff)` |
| Brave のツールバーの色（ダーク） | `#39393B` | 同じファイルの `kColorRefNeutral25 = SkColorSetRGB(0x39,0x39,0x3b)` |
| 128×128 のアイコンの余白 | 絵は 96×96、周りの 16 画素は透明 | <https://developer.chrome.com/docs/webstore/images>: "The actual icon size should be 96x96 (for square icons); an additional 16 pixels per side should be transparent padding" |
| 暗いアイコンの扱い | 白の外側の光彩を勧める | 同じ文書: "If your icon is mostly dark, consider adding a subtle white outer glow" |
| ツールバーのアイコンの大きさ | 16 DIP | <https://developer.chrome.com/docs/extensions/reference/api/action>: "Icons must be 16 device-independent pixels (DIPs) wide and tall." |
| サイズの選び方 | 密度に合うものを選び、なければ最も近いものを縮める | 同じ文書: "If an exact match is not found, Chrome selects the closest available and scales it to fit the image." |

確かめていないこと:

- Chrome で、ほかの色の混ぜ方の規則（プラットフォームやテーマの規則）が、既定のテーマの `kColorToolbar` を上書きしないこと。
- Brave で、`kColorSysBase` を上書きする規則がないこと。
- Brave の「より暗いテーマ」、プライベートのウィンドウ、Tor のウィンドウのツールバーの色。

利用者がテーマや色を選んだときのツールバーの色は、要件書の対象（ライトとダークの既定のテーマ）の外である。

**元の SVG の形:** 元の SVG は、issue #1161 の合意したプロトタイプに、次の変更だけを加える。

- 外形の要素に、縁取りの色の `stroke`（公開用は `#4285F4`、開発用は `#D4700A`）と `stroke-width="8"` を付ける。
- 外形の要素を、中心（64, 64）から 120/112 倍に拡大する。
  - 公開用は `x="4" y="4" width="120" height="120"` とし、角の半径を 24×120/112 にする。
  - 開発用は、プロトタイプの 8 つの頂点を同じ倍率で動かす。

中の要素は、形・位置・描く順を変えない。描く順は、外形、動画の印の円、再生の三角、L 字の矢印の縦の棒・横の棒・矢じり、記事のページ、見出しのバー、本文の 3 行である。再生の三角は円の上に、見出しのバーと本文の行は記事のページの上に重なるので、この順で描くと隠れない。

`viewBox` は `0 0 128 128` なので、16×16 では 8 単位が 1 画素になる。線は外形の境界をまたいで描かれるので、縁取りは `viewBox` の 0〜8 と 120〜128 を占め、16×16 の上下左右の辺では、ちょうど外周の 1 画素になる。公開用の角の丸みと開発用の斜めの辺では、縁取りの幅は 1 画素だが画素の境界にそろわないので、にじむ。縁取りの内側に見える地の範囲は、プロトタイプと同じ 8〜120 である。ただし、見える地の角の半径は 24 でなく約 21.7 になり、開発用の斜めの辺もわずかに動く。外形の要素そのものは、プロトタイプの外形を拡大し平行移動した形なので、AC-04・AC-09 の「縦と横の比を保って拡大・縮小し、平行移動した外形」に当たる。

**要素の名指し:** テストが要素を取り違えないよう、各要素に決まった `id` を付ける。

| 要素 | `id` |
|---|---|
| 外形 | `ground` |
| 動画の印の円 | `video-circle` |
| 再生の三角 | `play` |
| L 字の矢印（縦の棒・横の棒・矢じり） | `arrow-stem`・`arrow-foot`・`arrow-head` |
| 記事のページ | `page` |
| 見出しのバー | `heading` |
| 本文の 3 行 | `line-1`・`line-2`・`line-3` |

L 字の矢印は、プロトタイプのとおり 3 つの要素で描く。

**縁取りの太さの下限（AC-21 が参照する値）:** 16×16 に縮めたときに 1 画素以上とする。`viewBox` の幅が 128 のとき、`stroke-width` は 8 以上である。

**コントラスト比（WCAG の相対輝度の式で求めた値）:** AC-21 は、縁取りの色（外形の境界の色）と、次の 4 つのツールバーの色のそれぞれとの比を 3:1 以上とする。

| 組 | 公開用（縁取り `#4285F4`） | 開発用（縁取り `#D4700A`） |
|---|---|---|
| 縁取り と ライトのツールバー `#FFFFFF`（Chrome・Brave） | 3.56:1 | 3.43:1 |
| 縁取り と Chrome のダーク `#3C3C3C` | 3.10:1 | 3.22:1 |
| 縁取り と Brave のダーク `#39393B` | 3.23:1 | 3.36:1 |
| 縁取り と Chrome のダーク（`kChromeDarkNeutrals26`）`#363840` | 3.28:1 | 3.41:1 |

いちばん小さいのは、公開用の縁取りと Chrome のダークの組（3.10:1）である。縁取りと外形の地の比（公開用 1.68:1、開発用 1.46:1）は、AC-21 の対象ではない。

中の要素どうしの比（AC-22）は、F-001・F-002 の色を変えないので、要件書 §4.6 の表のとおりである。

### 3.5. 成果物の検査の拡張

`checkDist` に、次の確かめを足す。どれも、どちらのビルドでも走る。

**アイコンの参照（`iconReferenceViolations`）:** 成果物の `manifest.json` の `icons` と `action.default_icon` を、AC-10 の形で確かめる。

- 2 つの項目が、それぞれ 1 つ以上のキーを持つオブジェクトであること。
- キーが、先頭が `0` でない 10 進の正の整数の文字列であること。
- 値が、AC-10 のセグメントの規則を満たす相対パスであること。
- `action.default_icon` の各キーが `icons` にあり、値が同じであること。

形が合わない項目は違反とし、その項目の参照先は確かめない。形が合えば、各値について次の順で確かめ、最初に合わなかったものを違反とする。

1. 参照先が成果物の中にあること（AC-11）。
2. 参照先が `png.ts` で PNG と認められること（AC-12）。
3. 寸法がキーのサイズと同じであること（AC-13）。

今の `referenceViolations` の HTML の参照の規則（`/` で始まるパスや `?` を受け入れる、`check-dist.ts:247-258`）とは別の規則なので、関数を分ける。`referenceViolations` の manifest の 3 つの参照の扱いは変えない。

**PNG の確かめ（`png.ts`）:** AC-12 の条件を、次の順で確かめる。

1. 先頭が 8 バイトのシグネチャであること。
2. チャンクの長さがファイルに収まり、CRC（`node:zlib` の `crc32`）が合うこと。
3. 最初のチャンクが長さ 13 の IHDR で、最後のチャンクが IEND であり、IEND の後にバイトがないこと。
4. IHDR の値の組が、PNG の仕様で許される組であること。
   - 寸法が 1 以上である。
   - カラータイプとビット深度の組が許される。
   - 圧縮とフィルタの方式が 0 である。
   - インターレースの方式が 0 か 1 である。
   - カラータイプ 3（パレット）のときは、IDAT より前に PLTE がある。
5. IDAT が 1 つ以上あり、データをつないだものが zlib のデータとして終わりまで展開できること。zlib のデータが終わった後に余るバイトがあれば、PNG でないとする（`inflateSync` は余りを黙って捨てるので、使い切ったバイト数を入力の長さと比べる）。
6. 展開したデータの長さが、IHDR から求めた走査線の並びの長さと等しいこと。走査線の並びとは、各行のフィルタの種類の 1 バイトと、その行の画素のバイトである。インターレースのときは、7 つのパスのそれぞれの縮んだ画像の長さを足す。
7. 各行のフィルタの種類の値が 0〜4 であること。

```ts
/** A PNG's dimensions, read after the whole file passed the checks. */
export interface PngSize {
  readonly width: number;
  readonly height: number;
}

/** Why a file is not a PNG this check accepts; reason is for the message. */
export class PngFormatError extends Error {
  readonly reason: string;
}

/** Checks bytes as a whole PNG and returns its size; throws PngFormatError otherwise. */
export function readPngSize(bytes: Uint8Array): PngSize;
```

`png.ts` が受け取るのは、リポジトリのファイルとビルドの出力だけである。悪意のある入力への備え（展開の大きさの上限など）は設けない（要件書 §3.2）。

**開発用のアイコンの上書きと混入（`iconReplacementViolations`）:**

- 開発用のビルド:
  - `iconReplacements("dev")` の各 `output` が、その `source` とバイト単位で一致すること（AC-05）。
  - その `output` が、公開用のアイコン（`static/` の `iconFile` のどれ）ともバイト単位で一致しないこと（AC-06）。
- 公開用のビルド: 成果物のどのファイルも、`devIconSources()` のどのファイルともバイト単位で一致しないこと（AC-07）。大きさを先に比べ、同じ大きさのファイルだけ中身を比べる。
- 比べる元のファイル（`source`、`devIconSources()`、`static/` の公開用のアイコン）がないか読めないときは、そのファイルの違反（`icons/dev/icon-16.png: missing`）とする。比べるものがないとは読まない。

要件書の「公開用の成果物への混入の確かめ方」は、成果物の全体を走査すると、検査が開発用のアイコンの置き場所に依存することを懸念していた。この設計では、置き場所は `build-variant.ts` の 1 か所の宣言から読むので、依存はその宣言に限られる。走査の費用は、大きさを先に比べるので小さい。

**`.svg` のファイル（AC-16）:** 成果物に拡張子 `.svg` のファイルがあれば違反とする。今の `static/` には `.svg` がないので、正しい成果物では報告しない。`static/` に `.svg` が足されたときに、AC-16 に反することを捉える。

**`static/` の写しの照合:** `staticCopyViolations` は、ビルドの種類が上書きするファイル（`iconReplacements(kind)` の `output`）を飛ばす。飛ばしたファイルは、上の `iconReplacementViolations` が照合する。

**成果物に入るファイルの集合:** `expectedFiles` は変えない。

- 公開用のアイコンは `static/` にあるので、今の規則のまま両方の成果物で期待される。
- 開発用のアイコンは同じパスに上書きされるので、ファイルの集合は変わらない。
- 元の SVG と記録は `static/` の外にあるので、成果物にはない。

### 3.6. ハッシュの記録と `.gitattributes`

**記録の形（`extension/icons/SHA256SUMS`）:** 1 つのファイルにつき 1 行とする。

- 行は、小文字の 16 進 64 文字の SHA-256、空白 2 つ、`extension/` からの相対パス（`/` 区切り）を並べ、LF で終える。
- 行は、パスのバイト順に並べる。
- この形は `shasum -a 256` の出力と同じなので、開発者は `cd extension && shasum -a 256 -c icons/SHA256SUMS` でも確かめられる。

記録が持つのは、次の 10 行である。

- 元の SVG 2 つ
- 公開用のアイコン 4 つ
- 開発用のアイコン 4 つ

**記録のテスト（`iconRecord.test.ts`、AC-17）:** 次のどれかに当たれば、そのファイルを示して失敗する。

- 行が上の形でない。
- 同じパスの行が 2 つ以上ある。
- 置き場所（`extension/icons/` と `extension/static/icons/` の下）に、記録にない `.svg` か `.png` のファイルがある（AC-17）。ツールが止められて残した PNG の一時のファイルも `.png` で終わるので、ここで捉える。ツールも、同じ集合で走らせる前に確かめる（3.3 節）。
- 記録のパスのファイルがない。
- ハッシュが今のファイルと違う。

あわせて、記録のパスの集合が、次の集合に等しいことを確かめる。Go のツールが書くパスと拡張の宣言がずれたときに、ここで捉える。

- 元の SVG 2 つ
- `build-variant.ts` の宣言から作った公開用のアイコンのパス（`static/` + `iconFile(n)`）
- 開発用のアイコンのパス（`devIconSources()`）

**`.gitattributes`:** 作業ツリーのバイトを、チェックアウトの設定によらず固定する。ハッシュは作業ツリーのバイトで求めるためである。

| パターン | 属性 | 理由 |
|---|---|---|
| `extension/icons/*.svg` | `text eol=lf` | `core.autocrlf=true` でも CRLF にしない（README の 2 つと同じ理由） |
| `extension/icons/SHA256SUMS` | `text eol=lf` | 同上 |
| `extension/icons/dev/*.png`・`extension/static/icons/*.png` | `-text` | 改行の変換から外す |

### 3.7. 既存のテストとの関係

次の既存のテストは、このタスクが変える振る舞いを確かめているので、更新が要る。

| テスト | 今確かめていること | 変えること |
|---|---|---|
| `extension/test/manifest.test.ts` の「declares exactly the keys the design lists」（`manifest.test.ts:108-128`） | manifest のキーの一覧 | `icons` を足す |
| `extension/test/manifest.test.ts` の「opens popup.html from the toolbar icon」（`manifest.test.ts:160-162`） | `action` が `default_popup` だけを持つこと | `default_icon` を足す |
| `extension/test/checkDist.test.ts` の試験用の成果物（`checkDist.test.ts:116-145` の準備） | 今の規則で受理される成果物 | manifest のアイコンと、`static/icons/` の PNG を足す。足さなければ、AC-10 によりすべての受理の場合が違反になる |
| `extension/test/checkDist.test.ts` の「rejects a static file whose copy differs in a ${kind} build」（`checkDist.test.ts:679`） | `static/` の写しの照合 | 開発用のビルドで上書きするアイコンを飛ばすことに合わせる |
| `extension/test/build.test.ts` の開発用のビルドの場合 | 開発用のビルドが書くファイル | 開発用のアイコンの上書きを足す |
| `extension/test/style.test.ts` のコントラストの計算（`style.test.ts:222-235`） | テーマの色の比 | 計算を `helpers/contrast.ts` から読む。確かめることは変えない |

## 4. エラーハンドリング設計

**成果物の検査の違反の文:** 今の形（`<出力のディレクトリ>/<ファイル>: <理由>`、`manifest.json: <項目> ...`）に合わせる。違反は今のとおり並べて報告し、ビルドは失敗する（`build.ts:305-317`、要件書 §4.3）。

| 場合 | 文の形 |
|---|---|
| 項目がない、形が違う | `manifest.json: icons is missing`、`manifest.json: action.default_icon is not an object of sizes` |
| キーの形が違う | `manifest.json: icons key "016" is not a size` |
| パスの形が違う | `manifest.json: icons.16 "/icons/icon-16.png" is not a relative path` |
| `default_icon` と `icons` が合わない | `manifest.json: action.default_icon.32 "<パス>" differs from icons.32 "<パス>"` |
| 参照先がない | `manifest.json: icons.16 "icons/icon-16.png" is not in dist/` |
| PNG でない | `dist/icons/icon-16.png: icons.16 is not a PNG: <理由>` |
| 寸法が違う | `dist/icons/icon-16.png: icons.16 is 32x32, want 16x16` |
| 比べる元のファイルがない | `icons/dev/icon-16.png: missing` |
| 開発用のアイコンが上書きされていない | `dist-dev/icons/icon-16.png: differs from icons/dev/icon-16.png` |
| 開発用のアイコンが公開用と同じ | `dist-dev/icons/icon-16.png: equals the release icon static/icons/icon-16.png` |
| 公開用の成果物に開発用のアイコンがある | `dist/<ファイル>: equals the development icon icons/dev/icon-16.png` |
| 成果物に `.svg` がある | `dist/<ファイル>: an SVG file is not part of the output` |

文言は計画と実装で整えてよい。上の項目・パス・寸法を文に含めることは変えない（AC-10〜AC-13）。

**開発ツールのエラーの型:** 呼び出し側は `errors.Is` で種類を見分ける。

```go
var (
	// ErrUsage: a missing, empty, or relative --root or --chrome.
	ErrUsage = errors.New("usage")
	// ErrPrepare: reading a source SVG or making the temporary directory
	// failed, or the icon directories hold an .svg or .png file other than
	// the eight PNGs the tool writes and the two source SVGs.
	ErrPrepare = errors.New("prepare failed")
	// ErrChrome: Chrome could not start, exited unsuccessfully, or timed out.
	ErrChrome = errors.New("chrome failed")
	// ErrRender: Chrome wrote no file, or not a PNG of the expected size,
	// transparency, and ground colour.
	ErrRender = errors.New("unexpected rendering")
	// ErrWrite: writing a PNG or the record failed.
	ErrWrite = errors.New("write failed")
)
```

- `ErrUsage` は終了コード `2`、ほかは `1` とする。
- `ErrPrepare`・`ErrChrome`・`ErrRender` は、置き場所に何も書く前に起きる（AC-24）。
- **標準エラーの文:** 1 行目に、エラーの種類、どの SVG のどのサイズか、理由（終了コード、制限時間切れ、取り消し）を書く。その後に、Chrome の標準エラーの末尾の部分だけを、ツールが切り出して書く。Chrome は多くのログを出すので、理由の行がその中に埋もれないようにするためである。
  - Chrome を起動できないときは、試したパスと、`make icons CHROME=<chrome-headless-shell の絶対パス>` で指すことを書く。
- **`ErrWrite`:** 書き込みの途中で起きうる。そのときは、書き終えたファイルと書いていないファイルを標準エラーに並べる。
  - 開発者は `git status` で確かめ、`git checkout` で戻すか、`make icons` を走らせ直す。
  - 記録は最後に書くので、記録を書く前に止まれば、記録のテスト（AC-17）がずれを報告する。
- **取り消し:** シグナルで `context` が取り消されたときは、Chrome のプロセスグループを止め、一時のディレクトリと一時のファイルを消して終わる。終了コードは `1` とする。

## 5. セキュリティ考慮事項

**拡張（製品）:** 変わらない。

- manifest の変更は `icons` と `action.default_icon` に限られ、権限と CSP は変わらない（AC-03）。
- 成果物に入るのは静的な PNG だけで、実行するコードは増えない。

**開発ツール `iconpng`:** 外部のコマンド（Chrome）を起動するので、[security.md](../../dev/security.md) §1 に従う（3.3 節）。

- **入力:** ツールが外部のコマンドの出力として読むのは、自分で起動した `chrome-headless-shell` が書いた PNG だけである（要件書 §3.2）。ツールは、大きさ・形式・寸法・透明であるべき画素・外形の地の色を確かめてから書く。そのほかに読むのは、リポジトリの元の SVG だけである。
- **Chrome のパス:** 開発者が与える。ツールは絶対パスであることだけを確かめ、`PATH` からは探さない。
- **秘密情報:** ツールは API キーを扱わない。子プロセスの環境変数を allowlist（`HOME`・`TMPDIR`）に限るので、開発者の環境にある秘密情報（`ANTHROPIC_API_KEY` など）は Chrome に渡らない。
- **プロファイルと資格情報:** 開発者のふだんの Google Chrome は起動しない。アップデータを持たない `chrome-headless-shell` を、一時のプロファイルで起動する（1 章の「描かせる Chrome」）。開発者のふだんのプロファイル（クッキー、拡張、ログインの状態）を読まず、macOS のキーチェーンも使わせない。
- **描かせるページ:** スクリプトと外部のものの読み込みを、Content-Security-Policy で禁じる（3.3 節）。元の SVG に外部の参照が書かれても、Chrome は読まない。
- **通信:** ツール自身は通信しない。Chrome のバックグラウンドの通信は起動の指定で止めるが、全くないことまでは保証できない。そのため、エージェントは利用者の承認を得てから走らせる（3.3 節）。
- **`security.md` を更新しない理由:** §1 の規則（引数を配列で渡す、環境変数を allowlist に限る）を、そのまま当てはめるだけで、新しい規則を足さないためである。Chrome に固有の起動の設定は、ツールのコードと本書が持つ。

矢印 A → B は「A が B を起動する、または B に渡す」を表す。× の付いた点線は、渡さない・使わないことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    ENV[("開発者の環境変数<br>(秘密情報を含みうる)")]
    PROFILE[("ふだんの Chrome のプロファイル<br>とアップデータ")]
    KEYCHAIN[("macOS のキーチェーン")]
    TOOL["iconpng"]
    TMP[("一時のディレクトリ<br>(ページ・プロファイル・出力)")]
    CHROME["chrome-headless-shell"]

    TOOL -->|"allowlist の変数だけ"| CHROME
    TOOL --> TMP
    CHROME --> TMP
    ENV -.-x|"渡さない"| CHROME
    PROFILE -.-x|"使わない"| CHROME
    KEYCHAIN -.-x|"使わない"| CHROME

    class ENV,PROFILE,KEYCHAIN,TMP data
    class TOOL newpkg
    class CHROME process

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["今のまま使う構成要素"]
        L3["新しい構成要素"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
```

## 6. 処理フロー詳細

### 6.1. PNG とハッシュの記録を作る（`make icons`）

```mermaid
sequenceDiagram
    participant Dev as 開発者
    participant Make as make icons
    participant Tool as iconpng
    participant Chrome as Chrome（ヘッドレス）
    participant Repo as 作業ツリー

    Dev->>Make: 元の SVG を直して実行する
    Make->>Tool: 一時のディレクトリへビルドして起動する
    Tool->>Repo: 元の SVG 2 つを 1 回ずつ読む
    loop 2 つの SVG × 4 つのサイズ
        Tool->>Chrome: 一時のプロファイルで、SVG を埋め込んだページを描かせる
        Chrome-->>Tool: PNG
        Tool->>Tool: 寸法・透明の画素・外形の地の色を確かめる
    end
    alt 準備・Chrome・確かめのどれかが失敗した、または取り消された
        Tool-->>Make: 理由と終了コード 1（何も書かない）
    else すべて成功した
        Tool->>Repo: PNG 8 つを書き、最後にハッシュの記録を書く
        alt 書き込みに失敗した
            Tool-->>Make: 書いたファイルと書いていないファイル、終了コード 1
        else 書き終えた
            Tool-->>Make: 終了コード 0
        end
    end
    Make->>Make: 一時のディレクトリを消す
    Dev->>Repo: make ext-check で確かめてコミットする
```

### 6.2. 開発用のビルド（`make ext-build-dev`）

```mermaid
sequenceDiagram
    participant Build as build.ts
    participant Variant as build-variant.ts
    participant Out as dist-dev/
    participant Check as check-dist.ts

    Build->>Out: tsc の出力を書く
    Build->>Out: static/ を写す（icons/ の公開用のアイコンを含む）
    Build->>Variant: 開発用の manifest、ビルドの種類、上書きするアイコンを読む
    Build->>Out: manifest.json と buildKind.js を書き換える
    Build->>Out: icons/dev/ のアイコンで icons/icon-*.png を上書きする
    Build->>Out: 記事生成モジュールと wasm_exec.js を置く
    Build->>Check: 成果物を検査させる
    Check->>Variant: 期待するファイルと上書きを読む
    Check-->>Build: 違反の一覧（空なら成功）
```

公開用のビルドは、上書きの手順を持たない。成果物の検査は、公開用の成果物に開発用のアイコンと同じバイトのファイルがないことを確かめる。

## 7. テスト戦略

### 7.1. ユニットテスト戦略

- **`png.ts`（`png.test.ts`）:** 正しい PNG を受理し、寸法を返すこと。正しい PNG には、インターレースなし、Adam7 のインターレース、透明度ありを含める。次の場合をそれぞれ拒むこと。試験用の PNG は、テストの中で `node:zlib` を使って組み立てる。
  - シグネチャの誤り
  - CRC の誤り
  - チャンクの長さのはみ出し
  - IHDR が最初にない
  - IEND の後のバイト
  - IDAT がない
  - 展開できない IDAT
  - zlib のデータの後に余るバイト
  - 画像のデータの過不足（空に展開される zlib のストリームを含む）
  - フィルタの種類の誤り
  - PLTE のないパレットの PNG
- **成果物の検査（`checkDist.test.ts`）:**
  - AC-10 の形のそれぞれの誤りを違反にすること。誤りの例は、項目がない、文字列の `default_icon`、`016` のキー、`/` で始まるパス、`..` のセグメント、`\`・`:`・`?`・`#` を含むパス、`default_icon` の値の不一致である。
  - AC-11〜AC-13 の各違反と、AC-05〜AC-07 の各違反を報告すること。
  - 比べる元のファイルがないとき、その違反を報告すること。
  - 成果物の `.svg` を違反にすること。
  - 正しい公開用と開発用の成果物では違反がないこと（AC-14）。
- **ビルド（`build.test.ts`）:** 開発用のビルドが開発用のアイコンで上書きし、公開用のビルドが上書きしないこと。
- **ビルドの種類の宣言（`buildVariant.test.ts`）:** `iconReplacements("release")` が空で、`iconReplacements("dev")` が 4 つのサイズの上書きを返すこと。`devIconSources()` がその `source` と同じであること。
- **元の SVG（`iconSvg.test.ts`）:** 元の SVG を `jsdom` の XML の読み方で読む。
  - 受け入れる要素は `svg`・`rect`・`circle`・`polygon` に限る。
  - 受け入れる属性は、位置・寸法・`points`・`rx`・`fill`・`stroke`・`stroke-width`・`id`・`viewBox`・`xmlns`・`width`・`height` に限る。ほかの要素や属性（`opacity`・`fill-opacity`・`stroke-opacity`・`transform`・`style` など）があれば失敗する。
  - 確かめることは、次のとおりである。
    - 要素の並びが、`ground`・`video-circle`・`play`・`arrow-stem`・`arrow-foot`・`arrow-head`・`page`・`heading`・`line-1`・`line-2`・`line-3` の順で、ほかの要素を含まないこと（3.4 節の描く順）。
    - その形が、プロトタイプの外形を拡大・縮小し平行移動したものであること。公開用は幅と高さが等しく、角の半径と幅の比が 24/112 である（小さな許容差で比べる。120/112 倍は割り切れないため）。開発用は、8 つの頂点が、プロトタイプの頂点を同じ倍率と移動で写したものである。
    - 線を含めて `viewBox` に収まること。
    - `ground` 以外の各要素の形と位置（中心、半径、幅、高さ、角の半径、頂点）が、プロトタイプの値と同じであること。外形だけを変え、中の要素は変えないためである。中の要素がつぶれた SVG（たとえば、再生の三角の頂点がすべて同じ点）は、ここで失敗する。
    - 各 `id` の要素の塗りが、F-001・F-002 の表の色であること。
    - `stroke` が `ground` にだけあり、その色が、公開用は `#4285F4`、開発用は `#D4700A` であること。
    - 線の太さが下限（3.4 節）以上であること。
    - AC-21 の条件を、3.4 節のツールバーの色で満たすこと。
    - AC-22 の各組の比が 3:1 以上であること。
  - 比の計算は `helpers/contrast.ts` を使う。
- **ハッシュの記録（`iconRecord.test.ts`）:** 3.6 節のとおり。
- **manifest（`manifest.test.ts`）:** `icons` が `iconSizes` の各サイズを `iconFile` に対応させること。`action.default_icon` が `16`・`32`・`48` を同じパスに対応させること。
- **開発ツール（`internal/iconpng` の Go のテスト）:** Chrome を起動しない。`Options.NewRunner` に偽物を渡し、受け取った `cmdrunner.Options` と起動の引数を記録し、Chrome の出力を差し替える。次を確かめる。
  - `cmdrunner.Options` の `Env` が allowlist の変数だけであること。allowlist の変数が 1 つもない環境でも、`Env` が nil でなく空であること（nil は親の環境を引き継ぐ意味になる）。`ProcessGroup` が有効で、`Dir` がツールの一時のディレクトリであること。
  - 起動の引数が、3.3 節の表の各性質の指定を持つこと。プロファイルと出力先が、ツールの一時のディレクトリの中であること。
  - 128×128 のページが、96×96 の絵と 16 画素の余白を指定すること。
  - 次の場合に、置き場所の PNG と記録が変わらないこと（AC-24）。
    - Chrome の失敗
    - 出力のファイルがない
    - 寸法の違う出力
    - PNG でない出力
    - 角か余白の画素が不透明な出力
    - 上限を超える大きさの出力、IEND の後にバイトがある出力
    - 外形の地の色の違う出力
  - `context` を取り消したとき、一時のディレクトリと一時のファイルが残らないこと。
  - 置き場所に、ツールが書く 8 つの PNG と元の SVG 2 つのほかの `.png` か `.svg` があるとき、Chrome を起動せず、そのファイルを示して `ErrPrepare` で終わり、何も書かず、そのファイルも消さないこと。
  - 記録の行の形と並び。記録の SVG のハッシュが、描かせたページに埋め込んだバイトと同じ読み込みから作られること。
  - 引数の誤りで、終了コード 2 になること。
- **`make icons` のレシピ（`internal/devguard/makefile_test.go`）:** 3.3 節のとおり。

### 7.2. 統合テスト戦略

- `make ext-build` と `make ext-build-dev` が成功し、成果物の検査が違反を報告しないこと（AC-14）。`make ext-check` が両方を走らせる。
- `make icons` を手元で走らせ、作り直した PNG と記録で `make ext-test` が通ること（AC-24）。`chrome-headless-shell` を要するので、CI では走らせない。エージェントのセッションから画面を描けないときは、利用者が走らせる。
- 計画の最初に、`chrome-headless-shell` が 3.3 節の起動の設定（環境変数の allowlist、プロセスグループ、起動の指定）で 16×16 の透過の PNG を描けること、アップデータを起動しないことを、手で確かめる（1 章の「描かせる Chrome」）。
- 両方のビルドを Brave に読み込み、見え方を確かめる。見る場所は、ライトとダークのテーマのツールバーと、拡張機能の管理画面である。Chrome は、ツールバーの背景の色が Brave と近いため、1.4 節の利用者の判断で確認を省略した。これは計画の手での確かめとし、AC の検証にはしない。

### 7.3. セキュリティテスト戦略

`internal/iconpng` の Go のテストで、次を確かめる（7.1 節の開発ツールの項）。

- `NewRunner` が受け取る `Env` が allowlist の変数だけで、秘密情報の変数（たとえば `ANTHROPIC_API_KEY`）を含まないこと。
- `--user-data-dir` がツールの一時のディレクトリであること。
- 模擬のキーチェーンとバックグラウンドの通信を止める指定があること。

### 7.4. 検証の対応

| AC | 検証 |
|---|---|
| AC-01・AC-02 | `manifest.test.ts`（test）と、成果物の検査（AC-10〜AC-13） |
| AC-03 | `extension/static/manifest.json` の `diff` の確かめ（diff） |
| AC-04・AC-09 | `iconSvg.test.ts`（test） |
| AC-05〜AC-07 | 成果物の検査と `checkDist.test.ts`（test）。manifest が参照するのが上書きされるパスであることは `manifest.test.ts`（test） |
| AC-08 | 今の `devManifest` の検査（`manifestViolations`）と `buildVariant.test.ts`（test） |
| AC-10〜AC-14 | `checkDist.test.ts`・`png.test.ts`（test）と `make ext-check` |
| AC-15 | `iconRecord.test.ts`（test） |
| AC-16 | 成果物の検査の `.svg` の違反と `checkDist.test.ts`（test） |
| AC-17 | `iconRecord.test.ts`（test） |
| AC-18 | 4 つのファイルの `diff` の確かめ（diff） |
| AC-19・AC-20 | PR のレビューで読む（manual） |
| AC-21・AC-22 | `iconSvg.test.ts`（test） |
| AC-23 | `docs/dev/guides/development.md` の `diff` の確かめ（diff） |
| AC-24 | `internal/iconpng` の Go のテスト（test）と、`make icons` の手元での実行 |
| AC-25 | `TestPackageReferenceListsPackages`（test、`package_reference.md`）と、PR のレビューで読む（manual、`CLAUDE.md`・`dev_tools.md`） |

## 8. 実装優先順位

コミットの間で `make ext-build`・`make ext-build-dev`・`make ext-test` が失敗しないよう、次の組は同じコミットに入れる。

- manifest のアイコンと `static/icons/` の PNG と、成果物の検査がアイコンの参照を求める変更。
- `build.ts` の開発用のアイコンの上書きと、成果物の検査の AC-05・AC-06 の確かめと、`staticCopyViolations` の飛ばし。
- `SHA256SUMS` と、`iconRecord.test.ts` と、記録が持つ PNG と SVG。

フェーズは次の順とする。

1. **開発ツール:** 次をまとめる。拡張には触れないので、単独で入れられる。
   - `internal/iconpng`・`cmd/iconpng`
   - `make icons` とそのレシピのテスト
   - `internal/testsplit` の宣言
   - `CLAUDE.md`・`dev_tools.md`・`package_reference.md` の一覧
2. **アイコンとビルドと検査:** 次をまとめる。上の組を同じコミットに入れる。
   - 元の SVG、`make icons` で作った PNG と記録、`.gitattributes`
   - manifest、`build-variant.ts`・`build.ts`・`png.ts`・`check-dist.ts`
   - テストと、コントラストの計算の移動
3. **文書:** `development.md` を更新し、ADR-0026 の「食い違い」の一文を除く。`development.md` には次も書く。
   - `make icons` は SVG を直したときだけ走らせること。
   - Chrome の版や OS が違うと、同じ SVG から違うバイトの PNG ができること。

## 9. 将来の拡張性

- **ストアの掲載用の画像:** プロモーション用のタイルなどを足すときは、`iconpng` の描かせ方（ページの寸法と余白）を広げられる。今は対象外である（要件書 §2.3）。
- **ビルドの種類が増えたとき:** `iconReplacements` は種類ごとの上書きを返す。種類を足すときは、`build-variant.ts` の `switch` に足す。
- **テーマ別のアイコン:** manifest の `icons` は 1 組しか持てない。ライトとダークで別のアイコンを出し分けるには、実行時の `chrome.action.setIcon` が要る。今は対象外である（要件書 §2.3）。

## 変更履歴

- 2026-12-02 承認（isseis、#1274）
- 2026-12-02 draft への戻し：縁取りの色を、白から各ビルドの明るい色（公開用 `#4285F4`、開発用 `#D4700A`）に変えた。要件書の AC-21 を厳格な形に戻したためである（#1276）
- 2026-12-02 承認（isseis、#1276）
- 2026-12-02 セッション中の再承認：`cmd/iconpng` がシグナルを保持する（通常の `signalrun.Run` をやめる）（isseis、#1283）
- 2026-12-03 セッション中の再承認：実機確認を Brave だけで行い、`chrome-headless-shell` の取得手順は macOS の実測だけを書く（isseis、#1311）
