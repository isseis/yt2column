# アーキテクチャ設計書：拡張機能のアイコン（公開用のビルドと開発用のビルド）

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-005 を実現する設計を定める。両方のビルドの成果物にアイコンの PNG を入れて manifest から参照させ、開発用のビルドだけが開発用のアイコンを持つようにする。成果物の検査はアイコンの参照・形式・寸法を確かめ、元の SVG と PNG のずれは拡張のテストで捉える。PNG とハッシュの記録は、新しい開発ツールが元の SVG から作る。

本書の行番号は、コミット `54dc0779`（`origin/main`）で確かめた。

**現状の仕組み:**

- `extension/static/manifest.json` は `icons` を持たず、`action` は `default_popup` だけを持つ（`extension/static/manifest.json:13-15`）。
- ビルド（`extension/scripts/build.ts`）は、`tsc` の出力の後に `static/` の全体を出力のディレクトリへ写す（`build.ts:265-269`）。開発用のビルドは、その後で `manifest.json` と `buildKind.js` を書き換える（`build.ts:270-281`）。
- 公開用と開発用のビルドの違い（出力のディレクトリ、記事生成モジュールの main のパッケージ、開発用の manifest、ビルドの種類のモジュール）は、`extension/scripts/build-variant.ts` の 1 か所で宣言し、ビルドと成果物の検査の両方がそこから読む（`build-variant.ts:1-4`）。
- 成果物の検査（`extension/scripts/check-dist.ts` の `checkDist`、`check-dist.ts:462-507`）は次を確かめる。
  - 成果物のファイルが、`src/` の `.ts` から作った `.js`、`static/` のファイル、ビルドの種類のモジュール、記事生成モジュール、`wasm_exec.js` に限られること（`expectedFiles`、`check-dist.ts:108-123`）。
  - `static/` の写しが元と同じバイトであること。ただし `manifest.json` と `buildKind.js` は飛ばす（`staticCopyViolations`、`check-dist.ts:314-336`）。
  - manifest の 3 つの参照（`action.default_popup`・`background.service_worker`・`options_ui.page`）が成果物の中にあること。値が文字列でないときは黙って飛ばす（`referenceViolations`、`check-dist.ts:218-241`）。
- 開発ツールのうち、外部のコマンドを起動するものは `internal/cmdrunner` の `Runner` を使う。`Options.Env` で子プロセスの環境を丸ごと与え、`Options.ProcessGroup` で子孫のプロセスまで止められる（`internal/cmdrunner/runner.go:21-61`）。

**設計原則:**

- **違いは 1 か所で宣言する:** アイコンのサイズ、成果物の中のアイコンのパス、開発用のビルドが上書きするファイルとその元は、`build-variant.ts` に足す。ビルドと成果物の検査は、そこから読む。今の公開用と開発用の違いの扱い（`build-variant.ts:1-4`）を、そのまま広げる。
- **開発用のビルドは、`static/` の写しを上書きして違いを作る:** 開発用のビルドは、すでに `manifest.json` と `buildKind.js` をこの形で書き換えている。アイコンも同じ形にする（下の「設計の際に決めたこと」の「開発用のアイコンを入れる仕組み」）。
- **形の違う値は直さずに違反にする:** 成果物の検査は、manifest の `icons` と `action.default_icon` を決めた形だけで受け入れる。それ以外の形は違反として報告する（`CLAUDE.md` の「Reject, don't normalize」、要件書 AC-10）。
- **PNG はビルドの外で作る:** ビルドは SVG を PNG に変換しない。PNG とハッシュの記録は、開発者が元の SVG を直すたびに開発ツールで作り、コミットする（要件書の「PNG の作り方」）。
- **新しい依存を足さない:** 成果物の検査の PNG の確かめは Node の標準ライブラリ（`node:zlib`）で、SVG を読むテストは既存の開発用の依存（`jsdom`、`check-dist.ts:18`）で、開発ツールは Go の標準ライブラリで作る（要件書 AC-18）。

**設計の際に決めたこと（2026-12-01）:**

- **開発用のアイコンを入れる仕組み（[design_handoff.md](design_handoff.md) の H-04）:** 公開用のアイコンの PNG を `extension/static/icons/` に置き、両方の成果物に写す。開発用のアイコンの PNG は `static/` の外の `extension/icons/dev/` に置く。開発用のビルドだけが、`static/` を写した後に、同じパス（`icons/icon-<サイズ>.png`）を開発用のアイコンで上書きする。manifest のアイコンの参照は両方のビルドで同じであり、開発用の manifest の規則（`devManifest`、`build-variant.ts:79-94`）は変えない。
  - 理由: 開発用のビルドが `static/` の写しの一部（`manifest.json` と `buildKind.js`）を書き換える今の仕組みと、同じ形になる。ビルドと検査の変更が小さく、開発用の成果物に使わない公開用のアイコンも残らない。公開用のビルドは `static/` しか写さないので、公開用の成果物に開発用のアイコンが入らないことは仕組みで保たれる。成果物の検査はそれをバイトの比較で確かめる（AC-06・AC-07）。
  - 採らなかった案: 開発用のアイコンを別のパスで開発用の成果物に写し、`devManifest` がアイコンの参照を書き換える案。manifest の規則と検査の規則が両方とも複雑になり、開発用の成果物に使わない公開用のアイコンが残る。
  - 人が選んだ。
  - ADR: [ADR-0026](../../dev/adr/0026-extension-platform.md) を更新した（論点 2・決定 2）。ADR-0026 は、仕組みを 0147 の設計で決めると書いていたためである。
- **PNG とハッシュの記録を作る道具（H-05）:** 都度ビルド型ツールの開発ツール `iconpng`（`cmd/iconpng` と `internal/iconpng`）を作る。`make icons` が、実行のたびに一時ディレクトリへビルドして走らせる。道具は、開発者の手元の Chrome をヘッドレスで起動して SVG を描かせ、8 つの PNG とハッシュの記録を書く（3.3 節、6.1 節）。
  - 理由: SVG を直すたびに繰り返す作業なので、手で行う手順よりも誤りが起きにくい。判断と副作用を持つ道具は Go で書き、テストを付ける（[dev_tools.md](../../dev/conventions/dev_tools.md) の Rule 1）。SHA-256 は Go の標準ライブラリで求められる。都度ビルド型ツールにするのは、インストールもプロトコル番号も要らず、エージェントも走らせられるためである（dev_tools.md の「Per-run tools」）。Chrome を使うのは、拡張の対象のブラウザであり、アイコンを実際に描くのも Chrome だからである。この設計の作成時に、手元の Chrome（ヘッドレス）が SVG から 16×16 の RGBA（透明度あり）の PNG を作れることを確かめた。
  - 採らなかった案: `development.md` に手で行う手順だけを書く案（作り直しのたびに誤りうる）。シェルスクリプトにする案（判断を持つ道具は Go で書く規則に合わない）。インストール型ツールにする案（めったに使わない道具に、インストールとプロトコル番号の管理は見合わない）。`rsvg-convert` を使う案（開発者に追加のインストールが要る）。
  - この選択は要件書の決定（文書の更新の範囲、セキュリティの記述）を変えるので、要件書を `draft` に戻して改めた（要件書の「PNG とハッシュの記録を作る道具」「文書の更新の範囲」、§4.2、AC-24・AC-25）。
  - 人が選んだ。
  - ADR: なし。既存の開発ツールの規則（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)、dev_tools.md）に従って道具を 1 つ足すだけで、方針を変えないため。
- **16×16 の調整（H-02）:** 16×16 専用の SVG は持たない。どのサイズも同じ元の SVG から作る。
  - 理由: この設計の作成時に、issue #1161 のプロトタイプを Chrome で 16×16 と 32×32 に描いて、ライトとダークのツールバーの色の上で見た。16×16 では再生の三角や L 字の矢印などの細部はにじむ。それでも、外形（角丸の矩形と 8 頂点の多角形）と、左に動画・右に記事のページという構図は見分けられた。要素を減らすと AC-04・AC-09 の要素の扱いが変わり、要件の変更になる。
  - 採らなかった案: 要素を減らすか太くした 16×16 専用の SVG を持つ案。
  - 人が選んだ。
  - ADR: なし（このタスクの中で閉じるため）。
- **外形の縁取り（H-08）:** 両方のアイコンの外形に、白（`#FFFFFF`）の縁取りを付ける。縁取りは外形の要素の線（`stroke`）で描き、その太さは 16×16 でちょうど 1 画素になる値とする（3.4 節）。
  - 理由: 縁取りがないと、外形の地の色とダークのツールバーの色の比が 3:1 に届かない（公開用 `#1A5FC8` は 1.85:1〜1.93:1、開発用 `#B45309` は 2.20:1〜2.29:1。ツールバーの色は 3.4 節）。縁取りを付けると、プロトタイプの地の色と中の要素の色（F-001・F-002、AC-22）を変えずに済む。白は、ダークのツールバーとの比が最も大きく（11.03:1〜11.52:1）、外形の地との比も 3:1 以上ある（公開用 5.97:1、開発用 5.02:1）。Chrome ウェブストアの指針も、暗いアイコンには白の外側の光彩（outer glow）を付けることを勧めている（3.4 節）。この設計の作成時に、縁取りを付けたプロトタイプを 16×16 で描き、画素にそろえた 1 画素の縁取りがダークのツールバーの上でにじまずに見えることを確かめた。
  - 採らなかった案: 各配色の淡い色（公開用 `#BFDBFE`、開発用 `#FDE68A`）の縁取り（AC-21 は満たすが、外形の地との比が白より小さい）。外形の地の色を明るくする案（F-001・F-002 の配色と AC-22 が変わり、要件の変更になる）。
  - 人が選んだ。
  - ADR: なし（`CLAUDE.md` の「Accessibility」の基準を当てはめるだけのため）。
- **128×128 の余白（H-01）:** 128×128 の PNG は、元の SVG を 96×96 に描き、周りに 16 画素ずつ透明の余白を付けて作る。128×128 専用の SVG は持たない。16×16・32×32・48×48 は、元の SVG を画像の全体に描く。
  - 理由: Chrome ウェブストアの指針が、128×128 のアイコンは絵を 96×96 とし、周りの 16 画素を透明の余白にすることを求めるため（3.4 節）。余白は道具が付けるので、元の SVG を増やさずに済む。
  - 採らなかった案: プロトタイプのまま 128×128 の全体に描く案（指針より余白が狭い）。128×128 専用の SVG を持つ案（同じ絵の SVG が増える）。
  - 人が選んだ。
  - ADR: なし（このタスクの中で閉じるため）。
- **`action.default_icon` に並べるサイズ（H-03）:** `16`・`32`・`48` を並べる。`128` は並べない。
  - 理由: ツールバーのアイコンは 16 DIP であり、Chrome は画面の密度に合うサイズを選び、ちょうど合うものがなければ最も近いものを縮める（3.4 節）。`16`・`32`・`48` は、1 倍・2 倍・3 倍の密度にちょうど合う。`128` は 16 画素の余白を含むので、ツールバーで使うと絵が小さくなる。
  - 採らなかった案: `16` と `32` だけを並べる案（3 倍の画面で 32 を拡大することになる）。4 つとも並べる案（余白のある 128 が選ばれうる）。
  - 設計者が決めた（人に問わなかった）。PR のレビューで異論があれば変える。
  - ADR: なし（このタスクの中で閉じるため）。

### 1.1. 申し送りへの対応

| 項目 | 採った方法 |
|---|---|
| H-01（128×128 の余白） | 指針を一次資料で確かめた（3.4 節）。128×128 は、同じ元の SVG を 96×96 に描き、周りに 16 画素の透明の余白を付けて作る。専用の SVG は持たない |
| H-02（16×16 の見え方） | プロトタイプを Chrome で 16×16 に描いて見た。専用の SVG は持たない。縁取りの太さを 16×16 で 1 画素にそろえる（3.4 節） |
| H-03（`action.default_icon` のサイズ） | `chrome.action` の文書を一次資料で確かめた（3.4 節）。`16`・`32`・`48` を並べる |
| H-04（開発用のアイコンを入れる仕組みと混入の防ぎ方） | 案 (b)。開発用のビルドだけが同じパスを上書きする。違いは `build-variant.ts` に集め、ビルドと検査の両方がそこから読む。混入は仕組みで防ぎ、成果物の検査でバイトの比較により確かめる（3.2 節、3.5 節）。AC-08 は、アイコンの参照が両方のビルドで同じなので、今の `devManifest` のまま成り立つ。ADR-0026 の決定の文は、この仕組みに合わせて更新した |
| H-05（PNG を作る道具と手順） | 都度ビルド型ツール `iconpng` を作り、`make icons` で走らせる。Chrome をヘッドレスで起動して描かせる（3.3 節、6.1 節）。`_checks/` の一時的なスクリプトではない |
| H-06（manifest の形と PNG の形式・寸法の確かめ方） | `extension/scripts/png.ts` を足し、`node:zlib` の `crc32` と `inflateSync` で AC-12 の条件を確かめる。展開したデータの長さを、IHDR から求めた走査線の並び（インターレースのときは 7 つのパスの合計）の長さと比べ、各行のフィルタの種類が 0〜4 であることも確かめる。パスの形は HTML の参照とは別の規則で確かめる（3.5 節） |
| H-07（元の SVG とハッシュの記録の置き場所と形） | 元の SVG・開発用のアイコン・記録を `extension/icons/` に、公開用のアイコンを `extension/static/icons/` に置く。どちらも `extension/` の中なので、`has-extension-changes.sh` を変えずに CI の拡張のジョブが走る。記録は `sha256sum` の出力の形の `extension/icons/SHA256SUMS` とする。`.gitattributes` で SVG と記録を `text eol=lf`、PNG を `-text` にする（3.2 節、3.6 節） |
| H-08（外形とツールバーの背景のコントラスト） | ツールバーの色を一次資料で確かめた（3.4 節）。白の縁取りを、16×16 で 1 画素の太さで付ける。比は 3.4 節の表のとおり |
| H-09（意匠とコントラストの確かめ方） | 元の SVG を `jsdom` の XML の読み方で読み、決まった要素と属性だけを受け入れるテストにする。要素は `id` で名指す。比は SVG から読んだ色と 3.4 節のツールバーの色で求める。実際のツールバーでの見え方は、計画の手での確かめに記録する（AC の検証にはしない）（7.1 節） |

### 1.2. 概念モデル

矢印 A → B は「A から B を作る、または A を B に写す」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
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

## 2. システム構成

### 2.1. 全体構成

矢印 A → B は「A が B を読む、または B を呼ぶ」を表す。点線は、今からある関係である。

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
    CHROME["Chrome<br>(ヘッドレス)"]
    VARIANT["build-variant.ts"]
    BUILD["build.ts"]
    CHECK["check-dist.ts"]
    PNGTS["png.ts"]
    MANIFEST[("static/manifest.json")]
    ICONTEST["拡張のテスト<br>(アイコン)"]

    MAKE --> CMD
    CMD --> LIB
    LIB --> RUNNER
    RUNNER --> CHROME
    BUILD -.-> VARIANT
    CHECK -.-> VARIANT
    BUILD -.-> CHECK
    CHECK --> PNGTS
    CHECK -.-> MANIFEST
    ICONTEST --> VARIANT
    ICONTEST --> PNGTS

    class MAKE,VARIANT,BUILD,CHECK,MANIFEST enhanced
    class CMD,LIB,PNGTS,ICONTEST newpkg
    class RUNNER,CHROME process

    subgraph Legend["Legend"]
        L1["今のまま使う構成要素"]
        L2["変更する構成要素"]
        L3["新しい構成要素"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

### 2.2. コンポーネント配置

- **拡張のビルドと検査（TypeScript）:** `extension/scripts/` の `build-variant.ts`・`build.ts`・`check-dist.ts` を変え、PNG の確かめを `png.ts` に新しく置く。`png.ts` は、成果物の検査と拡張のテストの両方が使う。
- **アイコンのファイル:** 公開用のアイコンは `extension/static/icons/`、元の SVG・開発用のアイコン・ハッシュの記録は `extension/icons/` に置く（3.2 節）。
- **開発ツール（Go）:** `cmd/iconpng`（引数を読み、終了コードを決める）と `internal/iconpng`（描かせ方、確かめ、書き込み）の組にする。外部のコマンドの起動は `internal/cmdrunner` を使い、新しく書かない。
- **拡張のテスト:** `extension/test/` に、元の SVG の意匠とコントラストのテスト、ハッシュの記録のテスト、`png.ts` のテストを足し、既存の `manifest.test.ts`・`checkDist.test.ts`・`build.test.ts` を変える（3.7 節）。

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
| `extension/scripts/build-variant.ts` | 変更 | アイコンのサイズ、成果物の中のアイコンのパス、開発用のビルドが上書きするアイコンとその元を宣言する（3.2 節） |
| `extension/scripts/build.ts` | 変更 | 開発用のビルドで、`static/` を写した後に開発用のアイコンを上書きする |
| `extension/scripts/png.ts` | 新規 | PNG の形式を確かめ、寸法を返す（AC-12・AC-13） |
| `extension/scripts/check-dist.ts` | 変更 | アイコンの参照の形・参照先・形式・寸法（AC-10〜AC-13）、開発用のアイコンの上書きと混入（AC-05〜AC-07）を確かめる。`staticCopyViolations` は、開発用のビルドが上書きするアイコンを飛ばす |
| `extension/test/manifest.test.ts` | 変更 | manifest のキーの一覧に `icons` を足し、`action` の期待値に `default_icon` を足す。`icons` と `action.default_icon` の値が `build-variant.ts` の宣言と合うことを確かめる |
| `extension/test/checkDist.test.ts` | 変更 | 試験用の成果物の manifest にアイコンを足し、アイコンの検査の受理と違反の場合を足す |
| `extension/test/build.test.ts` | 変更 | 開発用のビルドが開発用のアイコンを上書きすることを確かめる場合を足す |
| `extension/test/png.test.ts` | 新規 | `png.ts` の受理と拒否の場合 |
| `extension/test/iconSvg.test.ts` | 新規 | 元の SVG の意匠とコントラスト（AC-04・AC-09・AC-21・AC-22） |
| `extension/test/iconRecord.test.ts` | 新規 | ハッシュの記録と今のファイルの照合（AC-17）、記録のパスと `build-variant.ts` の宣言の照合 |
| `cmd/iconpng/main.go` | 新規 | 引数を読み、`internal/iconpng` を呼び、終了コードを決める |
| `internal/iconpng/` | 新規 | Chrome に描かせるページの用意、Chrome の起動、出力の確かめ、PNG と記録の書き込み（3.3 節） |
| `internal/testsplit/declare.go` | 変更 | `DevCommands` に `./cmd/iconpng` を足す（`internal/testsplit/declare.go:36-47`）。宣言のない `cmd/` のコマンドは、両方のテストのジョブを走らせるためである（`CLAUDE.md` の `internal/testsplit` の例外） |
| `Makefile` | 変更 | `icons` ターゲットを足す（3.3 節） |
| `CLAUDE.md` | 変更 | コマンドの一覧に `make icons` を足す（AC-25） |
| `docs/dev/conventions/dev_tools.md` | 変更 | 都度ビルド型ツールの一覧の説明に `make icons` を足す（AC-25） |
| `docs/dev/guides/development.md` | 変更 | 開発用のビルドの見分け方にアイコンを足し、置き場所と作り直しの手順と成果物の検査の説明を改める（AC-19・AC-20・AC-23） |
| `docs/dev/adr/0026-extension-platform.md` | 変更 | この PR で、論点 2 と決定 2 を足した。実装の PR は、「食い違い」の一文を除く（issue #1161 の「ずれを示す一文を持つ ADR」） |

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
/** The icon sizes the manifest declares, in pixels. */
export const iconSizes: readonly number[];

/** The path of the icon of size in static/ and in the output directory. */
export function iconFile(size: number): string;

/** A file a build of kind writes over its static/ copy, and where it comes from. */
export interface Replacement {
  /** The path in the output directory. */
  readonly output: string;
  /** The source, relative to the extension directory. */
  readonly source: string;
}

/** The icons a build of kind writes over its static/ copies: none for release. */
export function iconReplacements(kind: BuildKind): readonly Replacement[];
```

- ビルドは、開発用のビルドで `iconReplacements("dev")` の各ファイルを写す。
- 成果物の検査は、同じ宣言から、上書きされたファイルの照合と、公開用の成果物への混入の確かめを行う。
- `static/manifest.json` の値は、`manifest.test.ts` が `iconSizes` と `iconFile` と照合する。

`manifest.json` と `buildKind.js` の書き換えは、今の関数（`devManifest`・`buildKindSource`）のまま残し、`Replacement` には含めない。この 2 つは中身を作って書くもので、ファイルを写すものではないためである。

### 3.3. 開発ツール `iconpng`

**呼び出し方:** `make icons` で走らせる。Chrome の実行ファイルの絶対パスは、make の変数 `CHROME` で与える。既定の値は macOS の Google Chrome のパスとする。Makefile は、値をコマンド行の文字列に埋め込まず、環境変数として渡し、シェルが引用した値を道具の引数にする（`coverage-compare` の `BASE` と同じ扱い、`Makefile:156-171`）。

```text
make icons [CHROME=<Chrome の実行ファイルの絶対パス>]
iconpng --root <リポジトリのルート> --chrome <Chrome の実行ファイルの絶対パス>
```

**道具の契約:**

- `--root` と `--chrome` は必須で、どちらも絶対パスとする。相対パスや空の値は受け入れない（`PATH` から探さない）。
- 道具は、`<root>/extension/icons/release.svg` と `<root>/extension/icons/dev.svg` を読み、それぞれから 4 つのサイズの PNG を作る。
- 8 つの PNG を全部作って確かめ終えるまで、置き場所にもハッシュの記録にも書かない。どれか 1 つでも失敗すれば、置き場所の PNG と記録は走らせる前のまま残る（要件書 AC-24）。
- 書き込みは、各ファイルを同じディレクトリの一時のファイルに書いてから名前を変える。PNG を先に、記録を最後に書く。
- 終了コードは、成功が `0`、失敗が `1`、引数の誤りが `2` である。

**主な型（Go）:**

```go
// Package iconpng renders the extension's icon PNGs from their source SVGs
// with a headless Chrome and rewrites the hash record.
package iconpng

// Kind is the build an icon belongs to.
type Kind int

const (
	KindRelease Kind = iota + 1
	KindDev
)

// Options is what one run needs: the repository root and the Chrome binary,
// both absolute paths, and the runner that starts Chrome.
type Options struct {
	Root   string
	Chrome string
	Runner cmdrunner.Runner
}

// Run renders every icon, checks each rendering, and only then writes the
// PNGs and the hash record.
func Run(ctx context.Context, opts Options) error
```

**エラーの型:** 4 章に示す。

**Chrome の起動の仕方（`docs/dev/security.md` §1 に従う）:**

- `internal/cmdrunner` の `Runner` で、シェルを経由せずに引数を配列で渡す。
- `Options.ProcessGroup` を使い、Chrome が起動した子孫のプロセスまで止める。1 回の起動に制限時間（60 秒）を掛ける。
- 子プロセスへ渡す環境変数は allowlist（`HOME`・`TMPDIR`・`PATH`・`LANG`）に限り、設定されているものだけを渡す。
- Chrome のプロファイルは、道具が作る一時のディレクトリ（`--user-data-dir`）とし、走らせ終えたら消す。開発者がふだん使うプロファイルには触れない。
- 描かせるページ（HTML）と SVG の写しは、同じ一時のディレクトリに置き、`file://` の URL で開かせる。ネットワークの読み込みを指定しない。
- 拡張、初回の起動の画面、バックグラウンドの通信を止める起動の指定を与える。具体的な起動の指定の並びは計画で決める。
- 1 回の起動で、1 つのサイズの 1 枚を描かせる（画面の大きさ＝画像の寸法、装置の倍率 1、背景は透明）。
- 128×128 のページは、SVG を 96×96 で、上と左から 16 画素の位置に描く。ほかのサイズのページは、SVG を画像の全体に描く。

**出力の確かめ:** Chrome が書いた PNG を Go の `image/png` で読み、寸法が期待するサイズであること、透明度を持つ画素の形式であることを確かめる。

**都度ビルド型ツールとしての扱い:** `make icons` は、`coverage-compare` と同じく、ツールチェーンと設定の影響を受けない環境（`GOTOOLCHAIN=local GOENV=off GOFLAGS= GOPROXY=off GOWORK=off`、`Makefile:173-175`）で一時のディレクトリへビルドし、走らせ、一時のディレクトリを消す。道具はプロトコル番号を持たない（dev_tools.md の「Per-run tools」）。

### 3.4. 意匠とコントラスト

**一次資料で確かめたこと（2026-12-01）:**

| 事項 | 値 | 出典 |
|---|---|---|
| Chrome のツールバーの色（ライト） | `#FFFFFF` | `chrome/browser/ui/color/material_chrome_color_mixer.cc` の `mixer[kColorToolbar] = {ui::kColorSysBase};`、`ui/color/sys_color_mixer.cc` の `kColorSysBase = dark_mode ? kColorRefNeutral25 : kColorRefNeutral100`、`ui/color/ref_color_mixer.cc` の基準のパレットの `kColorRefNeutral100 = SkColorSetRGB(0xFF,0xFF,0xFF)`（chromium.googlesource.com の `main`） |
| Chrome のツールバーの色（ダーク） | `#3C3C3C` | 同じ基準のパレットの `kColorRefNeutral25 = SkColorSetRGB(0x3c,0x3c,0x3c)`。既定で無効の機能 `kChromeDarkNeutrals26` を有効にしたときだけ `#363840` になる |
| Brave のツールバーの色（ライト） | `#FFFFFF` | brave-core の `browser/ui/color/brave_color_mixer.cc` の `mixer[kColorToolbar] = {ui::kColorSysBase};` と、`ui/color/brave_ref_color_mixer.cc` の `kColorRefNeutral100 = SkColorSetRGB(0xff,0xff,0xff)`（`master`） |
| Brave のツールバーの色（ダーク） | `#39393B` | 同じファイルの `kColorRefNeutral25 = SkColorSetRGB(0x39,0x39,0x3b)` |
| 128×128 のアイコンの余白 | 絵は 96×96、周りの 16 画素は透明 | <https://developer.chrome.com/docs/webstore/images>: "The actual icon size should be 96x96 (for square icons); an additional 16 pixels per side should be transparent padding" |
| 暗いアイコンの扱い | 白の外側の光彩を勧める | 同じ頁: "If your icon is mostly dark, consider adding a subtle white outer glow" |
| ツールバーのアイコンの大きさ | 16 DIP | <https://developer.chrome.com/docs/extensions/reference/api/action>: "Icons must be 16 device-independent pixels (DIPs) wide and tall." |
| サイズの選び方 | 密度に合うものを選び、なければ最も近いものを縮める | 同じ頁: "If an exact match is not found, Chrome selects the closest available and scales it to fit the image." |

確かめていないこと:

- Chrome で、ほかの色の混ぜ方の規則（プラットフォームやテーマの規則）が、既定のテーマの `kColorToolbar` を上書きしないこと。
- Brave で、`kColorSysBase` を上書きする規則がないこと。
- Brave の「より暗いテーマ」、プライベートのウィンドウ、Tor のウィンドウのツールバーの色。

利用者がテーマや色を選んだときのツールバーの色は、要件書の対象（ライトとダークの既定のテーマ）の外である。

**元の SVG の形:** 元の SVG は、issue #1161 の合意したプロトタイプに、次の変更だけを加える。

- 外形の要素に `stroke="#FFFFFF"` と `stroke-width="8"` を付ける。
- 外形の要素を、中心（64, 64）から 120/112 倍に拡大する。公開用は `x="4" y="4" width="120" height="120"`、角の半径は 24×120/112 にする。開発用は、プロトタイプの 8 つの頂点を同じ倍率で動かす。

`viewBox` が `0 0 128 128` なので、16×16 では 8 単位が 1 画素になる。線は外形の境界をまたいで描かれるので、縁取りは `viewBox` の 0〜8 と 120〜128 を占め、16×16 でちょうど外周の 1 画素になる。縁取りの内側の地は、プロトタイプと同じ 8〜120 に見える。この形は AC-04・AC-09 の「縦と横の比を保って拡大・縮小し、平行移動した外形」に当たる。

**要素の名指し:** テストが要素を取り違えないよう、各要素に決まった `id` を付ける（`ground`・`video-circle`・`play`・`arrow-stem`・`arrow-foot`・`arrow-head`・`page`・`heading`・`line-1`・`line-2`・`line-3`）。L 字の矢印は、プロトタイプのとおり 3 つの要素（縦の棒、横の棒、矢じり）で描く。

**縁取りの太さの下限（AC-21 が参照する値）:** 16×16 に縮めたときに 1 画素以上とする。`viewBox` の幅が 128 のとき、`stroke-width` は 8 以上である。

**コントラスト比（WCAG の相対輝度の式で求めた値）:**

| 組 | 公開用 | 開発用 | AC-21 の条件 |
|---|---|---|---|
| 縁取り `#FFFFFF` と ライトのツールバー `#FFFFFF` | 1.00:1 | 1.00:1 | 溶け込む（次の 2 行で満たす） |
| 外形の地 と ライトのツールバー `#FFFFFF` | 5.97:1 | 5.02:1 | 3:1 以上 |
| 縁取り `#FFFFFF` と 外形の地 | 5.97:1 | 5.02:1 | 3:1 以上 |
| 縁取り `#FFFFFF` と Chrome のダーク `#3C3C3C` | 11.03:1 | 11.03:1 | 3:1 以上 |
| 縁取り `#FFFFFF` と Brave のダーク `#39393B` | 11.52:1 | 11.52:1 | 3:1 以上 |

中の要素どうしの比（AC-22）は、F-001・F-002 の色を変えないので、要件書 §4.6 の表のとおりである。

### 3.5. 成果物の検査の拡張

`checkDist` に、次の確かめを足す。どれも、どちらのビルドでも走る。

**アイコンの参照（`iconReferenceViolations`）:** 成果物の `manifest.json` の `icons` と `action.default_icon` を、AC-10 の形で確かめる。

- 2 つの項目が、それぞれ 1 つ以上のキーを持つオブジェクトであること。
- キーが、先頭が `0` でない 10 進の正の整数の文字列であること。
- 値が AC-10 のセグメントの規則を満たす相対パスであること。
- `action.default_icon` の各キーが `icons` にあり、値が同じであること。

形が合わない項目は違反とし、その項目の参照先は確かめない。形が合えば、各値について次の順で確かめ、最初に合わなかったものを違反とする。

1. 参照先が成果物の中にあること（AC-11）。
2. 参照先が `png.ts` で PNG と認められること（AC-12）。
3. 寸法がキーのサイズと同じであること（AC-13）。

今の `referenceViolations` の HTML の参照の規則（`/` で始まるパスや `?` を受け入れる、`check-dist.ts:247-258`）とは別の規則であり、関数を分ける。`referenceViolations` の manifest の 3 つの参照の扱いは変えない。

**PNG の確かめ（`png.ts`）:** AC-12 の条件を、次の順で確かめる。

1. 先頭が 8 バイトのシグネチャであること。
2. チャンクの長さがファイルに収まり、CRC（`node:zlib` の `crc32`）が合うこと。
3. 最初のチャンクが長さ 13 の IHDR で、最後のチャンクが IEND であり、IEND の後にバイトがないこと。
4. IHDR の値の組（寸法が 1 以上、カラータイプとビット深度の組、圧縮・フィルタの方式が 0、インターレースの方式が 0 か 1）が PNG の仕様で許される組であること。
5. IDAT が 1 つ以上あり、データをつないだものが `inflateSync` で終わりまで展開できること。
6. 展開したデータの長さが、IHDR から求めた走査線の並び（各行のフィルタの種類の 1 バイトと画素のバイト）の長さと等しいこと。インターレースのときは、7 つのパスのそれぞれの縮んだ画像の長さを足す。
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
- 公開用のビルド: 成果物のどのファイルも、開発用のアイコン（`iconReplacements("dev")` の各 `source`）とバイト単位で一致しないこと（AC-07）。大きさを先に比べ、同じ大きさのファイルだけ中身を比べる。

**`static/` の写しの照合:** `staticCopyViolations` は、ビルドの種類が上書きするファイル（`iconReplacements(kind)` の `output`）を飛ばす。飛ばしたファイルは、上の `iconReplacementViolations` が照合する。

**成果物に入るファイルの集合:** `expectedFiles` は変えない。公開用のアイコンは `static/` にあるので、今の規則のまま両方の成果物で期待される。開発用のアイコンは同じパスに上書きされるので、ファイルの集合は変わらない。元の SVG と記録は `static/` の外にあるので、成果物にはない（AC-16）。

### 3.6. ハッシュの記録と `.gitattributes`

**記録の形（`extension/icons/SHA256SUMS`）:** 1 つのファイルにつき 1 行とする。行は、小文字の 16 進 64 文字の SHA-256、空白 2 つ、`extension/` からの相対パス（`/` 区切り）を並べ、LF で終える。行はパスのバイト順に並べる。この形は `shasum -a 256` の出力と同じなので、開発者は `cd extension && shasum -a 256 -c icons/SHA256SUMS` でも確かめられる。

記録が持つのは次の 10 行である。

- 元の SVG 2 つ
- 公開用のアイコン 4 つ
- 開発用のアイコン 4 つ

**記録のテスト（`iconRecord.test.ts`、AC-17）:** 次のどれかに当たれば、そのファイルを示して失敗する。

- 行が上の形でない。
- 同じパスの行が 2 つ以上ある。
- 置き場所（`extension/icons/` と `extension/static/icons/` の下）の `.svg` か `.png` のファイルが記録にない。
- 記録のパスのファイルがない。
- ハッシュが今のファイルと違う。

あわせて、記録のパスの集合が、元の SVG 2 つと、`build-variant.ts` の宣言から作ったパス（`static/` + `iconFile(n)` と `iconReplacements("dev")` の `source`）の集合に等しいことを確かめる。Go の道具が書くパスと拡張の宣言がずれたとき、ここで捉える。

**`.gitattributes`:** 作業ツリーのバイトをチェックアウトの設定によらず固定する。ハッシュは作業ツリーのバイトで求めるためである。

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
| 開発用のアイコンが上書きされていない | `dist-dev/icons/icon-16.png: differs from icons/dev/icon-16.png` |
| 開発用のアイコンが公開用と同じ | `dist-dev/icons/icon-16.png: equals the release icon static/icons/icon-16.png` |
| 公開用の成果物に開発用のアイコンがある | `dist/<ファイル>: equals the development icon icons/dev/icon-16.png` |

文言は計画と実装で整えてよい。上の項目・パス・寸法を文に含めることは変えない（AC-10〜AC-13）。

**開発ツールのエラーの型:** 呼び出し側は `errors.Is` で種類を見分ける。標準エラーには、理由と、関係するファイルかサイズを出す。

```go
var (
	// ErrUsage: a missing, empty, or relative --root or --chrome.
	ErrUsage = errors.New("usage")
	// ErrChrome: Chrome could not start, exited unsuccessfully, or timed out.
	ErrChrome = errors.New("chrome failed")
	// ErrRender: Chrome's output is not a PNG of the expected size with alpha.
	ErrRender = errors.New("unexpected rendering")
	// ErrWrite: writing a PNG or the record failed.
	ErrWrite = errors.New("write failed")
)
```

- `ErrUsage` は終了コード `2`、ほかは `1` とする。
- `ErrChrome` と `ErrRender` は、置き場所に何も書く前に起きる（AC-24）。
- `ErrWrite` は書き込みの途中で起きうる。そのときは、書き終えたファイルと書いていないファイルを標準エラーに並べる。開発者は `git status` で確かめ、`git checkout` で戻すか、`make icons` を走らせ直す。記録は最後に書くので、記録を書く前に止まれば、記録のテスト（AC-17）がずれを報告する。

## 5. セキュリティ考慮事項

**拡張（製品）:** 変わらない。manifest の変更は `icons` と `action.default_icon` に限られ、権限と CSP は変わらない（AC-03）。成果物に入るのは静的な PNG だけで、実行するコードは増えない。

**開発ツール `iconpng`:** 外部のコマンド（Chrome）を起動するので、[security.md](../../dev/security.md) §1 に従う（3.3 節）。

- 信頼の境界の外から来る入力はない。道具が読むのは、リポジトリの元の SVG と、道具が起動した手元の Chrome の出力だけである（要件書 §3.2）。
- Chrome のパスは開発者が与える。道具は絶対パスであることだけを確かめ、`PATH` からは探さない。
- 道具は API キーを扱わず、ネットワークに送らない。子プロセスの環境変数を allowlist に限るので、開発者の環境にある秘密情報（`ANTHROPIC_API_KEY` など）は Chrome に渡らない。
- Chrome のプロファイルは一時のディレクトリとし、開発者のふだんのプロファイル（クッキー、拡張、ログインの状態）を読まない。

矢印 A → B は「A が B を起動する、または B に渡す」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    ENV[("開発者の環境変数<br>(秘密情報を含みうる)")]
    PROFILE[("ふだんの Chrome のプロファイル")]
    TOOL["iconpng"]
    TMP[("一時のディレクトリ<br>(ページ・SVG の写し・プロファイル)")]
    CHROME["Chrome<br>(ヘッドレス)"]

    TOOL -->|"allowlist の変数だけ"| CHROME
    TOOL --> TMP
    CHROME --> TMP
    ENV -.-x|"渡さない"| CHROME
    PROFILE -.-x|"使わない"| CHROME

    class ENV,PROFILE problem
    class TMP data
    class TOOL newpkg
    class CHROME process

    subgraph Legend["Legend"]
        L1[("道具が作るファイル")]
        L2["今のまま使う構成要素"]
        L3["新しい構成要素"]
        L4[("Chrome に渡さないもの")]
    end
    class L1 data
    class L2 process
    class L3 newpkg
    class L4 problem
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
    Tool->>Repo: 元の SVG 2 つを読む
    loop 2 つの SVG × 4 つのサイズ
        Tool->>Chrome: 一時のプロファイルでページを描かせる
        Chrome-->>Tool: PNG
        Tool->>Tool: 寸法と形式を確かめる
    end
    alt どれかが失敗した
        Tool-->>Make: 理由と終了コード 1（何も書かない）
    else すべて成功した
        Tool->>Repo: PNG 8 つを書き、最後にハッシュの記録を書く
        Tool-->>Make: 終了コード 0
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
    Build->>Variant: 開発用の manifest、ビルドの種類、上書きするアイコンを聞く
    Build->>Out: manifest.json と buildKind.js を書き換える
    Build->>Out: icons/dev/ のアイコンで icons/icon-*.png を上書きする
    Build->>Out: 記事生成モジュールと wasm_exec.js を置く
    Build->>Check: 成果物を検査させる
    Check->>Variant: 期待するファイルと上書きを聞く
    Check-->>Build: 違反の一覧（空なら成功）
```

公開用のビルドは、上書きの手順を持たない。成果物の検査は、公開用の成果物に開発用のアイコンと同じバイトのファイルがないことを確かめる。

## 7. テスト戦略

### 7.1. ユニットテスト戦略

- **`png.ts`（`png.test.ts`）:** 正しい PNG（インターレースなしと Adam7 のインターレース、透明度あり）を受理し、寸法を返すこと。次の場合をそれぞれ拒むこと。
  - シグネチャの誤り
  - CRC の誤り
  - チャンクの長さのはみ出し
  - IHDR が最初にない
  - IEND の後のバイト
  - IDAT がない
  - 展開できない IDAT
  - 画像のデータの過不足（空に展開される zlib のストリームを含む）
  - フィルタの種類の誤り

  試験用の PNG は、テストの中で `node:zlib` を使って組み立てる。
- **成果物の検査（`checkDist.test.ts`）:** AC-10 の形のそれぞれの誤り（項目がない、文字列の `default_icon`、`016` のキー、`/` で始まるパス、`..` のセグメント、`\`・`:`・`?`・`#` を含むパス、`default_icon` の値の不一致）を違反にすること。AC-11〜AC-13 の各違反と、AC-05〜AC-07 の各違反を報告すること。正しい公開用と開発用の成果物では違反がないこと（AC-14）。
- **ビルド（`build.test.ts`）:** 開発用のビルドが開発用のアイコンで上書きし、公開用のビルドが上書きしないこと。
- **元の SVG（`iconSvg.test.ts`）:** 元の SVG を `jsdom` の XML の読み方で読む。受け入れる要素は `svg`・`rect`・`circle`・`polygon` に、属性は位置・寸法・`points`・`rx`・`fill`・`stroke`・`stroke-width`・`id`・`viewBox`・`xmlns`・`width`・`height` に限る。ほかの要素や属性（`opacity`・`fill-opacity`・`stroke-opacity`・`transform`・`style` など）があれば失敗する。確かめることは次のとおり。
  - `ground` が最初の要素であること。
  - その形がプロトタイプの外形を拡大・縮小し平行移動したものであること。公開用は幅と高さが等しく、角の半径と幅の比が 24/112 である。開発用は 8 つの頂点が、プロトタイプの頂点を同じ倍率と移動で写したものである。
  - 線を含めて `viewBox` に収まること。
  - 各 `id` の要素の塗りが F-001・F-002 の表の色であること。
  - `stroke` が `ground` にだけあり、その色が `#FFFFFF` であること。
  - 線の太さが下限（3.4 節）以上であること。
  - AC-21 の条件を 3.4 節のツールバーの色で満たすこと。
  - AC-22 の各組の比が 3:1 以上であること。
- **ハッシュの記録（`iconRecord.test.ts`）:** 3.6 節のとおり。
- **manifest（`manifest.test.ts`）:** `icons` が `iconSizes` の各サイズを `iconFile` に対応させること、`action.default_icon` が `16`・`32`・`48` を同じパスに対応させること。
- **開発ツール（`internal/iconpng` の Go のテスト）:** Chrome を起動せず、`cmdrunner` の偽物（`internal/cmdrunner/testutil`）で Chrome の振る舞いを差し替える。次を確かめる。
  - 起動の引数と環境変数が allowlist のとおりであること。
  - 128×128 のページが 96×96 と 16 画素の余白を指定すること。
  - Chrome の失敗、寸法の違う出力、PNG でない出力のそれぞれで、置き場所の PNG と記録が変わらないこと（AC-24）。
  - 記録の行の形と並び。
  - 引数の誤りで終了コード 2 になること。

### 7.2. 統合テスト戦略

- `make ext-build` と `make ext-build-dev` が成功し、成果物の検査が違反を報告しないこと（AC-14）。`make ext-check` が両方を走らせる。
- `make icons` を手元で走らせ、作り直した PNG と記録で `make ext-test` が通ること（AC-24）。Chrome を要するので、CI では走らせない。
- 両方のビルドを Chrome と Brave に読み込み、ライトとダークのテーマのツールバーと拡張機能の管理画面で見え方を確かめる。これは計画の手での確かめとし、AC の検証にはしない。

### 7.3. セキュリティテスト戦略

- `internal/iconpng` の Go のテストで、子プロセスの環境変数が allowlist の変数だけであり、秘密情報の変数（たとえば `ANTHROPIC_API_KEY`）を渡さないこと、`--user-data-dir` が道具の一時のディレクトリであることを確かめる。

### 7.4. 検証の対応

| AC | 検証 |
|---|---|
| AC-01・AC-02 | `manifest.test.ts`（test）と、成果物の検査（AC-10〜AC-13） |
| AC-03 | `extension/static/manifest.json` の `diff` の確かめ（diff） |
| AC-04・AC-09 | `iconSvg.test.ts`（test） |
| AC-05〜AC-07 | 成果物の検査と `checkDist.test.ts`（test） |
| AC-08 | 今の `devManifest` の検査（`manifestViolations`）と `buildVariant.test.ts`（test） |
| AC-10〜AC-14 | `checkDist.test.ts`・`png.test.ts`（test）と `make ext-check` |
| AC-15・AC-16 | `iconRecord.test.ts`（test）と、`expectedFiles` による成果物の検査 |
| AC-17 | `iconRecord.test.ts`（test） |
| AC-18 | 4 つのファイルの `diff` の確かめ（diff） |
| AC-19・AC-20 | PR のレビューで読む（manual） |
| AC-21・AC-22 | `iconSvg.test.ts`（test） |
| AC-23 | `docs/dev/guides/development.md` の `diff` の確かめ（diff） |
| AC-24 | `internal/iconpng` の Go のテスト（test）と、`make icons` の手元での実行 |
| AC-25 | PR のレビューで読む（manual） |

## 8. 実装優先順位

1. **開発ツール:** `internal/iconpng`・`cmd/iconpng`・`make icons`・`internal/testsplit` の宣言と、`CLAUDE.md`・`dev_tools.md` の一覧。拡張には触れないので、単独で入れられる。
2. **アイコンとビルドと検査:** 元の SVG、`make icons` で作った PNG と記録、`.gitattributes`、manifest、`build-variant.ts`・`build.ts`・`png.ts`・`check-dist.ts` と、そのテスト。成果物の検査は manifest のアイコンを必須にするので、検査の変更と manifest の変更は同じフェーズに入れる。そうしないと、間のコミットで `make ext-build` が失敗する。
3. **文書:** `development.md` を更新し、ADR-0026 の「食い違い」の一文を除く。

## 9. 将来の拡張性

- **ストアの掲載用の画像:** プロモーション用のタイルなどを足すときは、`iconpng` の描かせ方（ページの寸法と余白）を広げられる。今は対象外である（要件書 §2.3）。
- **ビルドの種類が増えたとき:** `iconReplacements` は種類ごとの上書きを返すので、種類を足すときは `build-variant.ts` の `switch` に足す。
- **テーマ別のアイコン:** manifest の `icons` は 1 組しか持てない。ライトとダークで別のアイコンを出し分けるには、実行時の `chrome.action.setIcon` が要る。今は対象外である（要件書 §2.3）。
