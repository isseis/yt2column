# Translation Glossary (Japanese to English)

このファイルは、日本語ドキュメントを英語に翻訳する際に使用する用語集です。一貫性のある翻訳を維持するため、ここに記載された訳語を使用してください。`japrose` による日本語の用語統一の基準にもなります。

## 使用ガイドライン

1. **訳語の優先順位**: この単語帳にある用語は、必ず記載された訳語を使用すること
2. **新規用語の追加**: 新しい用語が必要な場合は、このファイルに追加すること
3. **文脈に応じた選択**: 複数の訳語がある場合は、文脈に応じて適切なものを選択すること
4. **旧称**: 使用しなくなった用語は備考欄に「旧称: 〜」と記載する

---

## 用語

| 日本語 | English | 備考 |
|--------|---------|------|
| 受け入れ基準 | acceptance criteria | `AC-NN` |
| アーキテクチャ設計書 | architecture design | `02_architecture.md` |
| 実装計画書 | implementation plan | `03_implementation_plan.md` |
| 要件定義書 | requirements document | `01_requirements.md` |
| 文字起こし | transcript | `Transcript` 型。字幕から得た本文とメタ情報 |
| 字幕 | subtitles | yt-dlp が出力する字幕ファイル（json3）。UI の文言では、文字起こしパネルの行も指し、英語の UI では captions と書く（例: `Selected captions`） |
| 自動字幕 | auto-generated subtitles | YouTube が自動生成する字幕 |
| 手動字幕 | manual subtitles | 投稿者がアップロードした字幕 |
| コピーした字幕 | copied transcript | 利用者が文字起こしパネルで選択・コピーした文字列。形 A と形 B がある |
| 形 A | form A | 1 セグメント 1 行で、時刻・読み上げ用ラベル・本文が区切りなしで連結された書式 |
| 形 B | form B | 時刻の行と本文の行が分かれた書式 |
| 時刻の行 | timestamp line | パネルの各セグメントの先頭に表示される時刻（例: `0:04`、`1:02:03`） |
| 本文の行 | text line | 時刻の行に続く、そのセグメントの本文（形 B） |
| 読み上げ用ラベル | screen-reader label | 形 A で時刻の直後に連結される、画面読み上げ用にその時刻を読み上げる文字列 |
| コラム記事 | column article | `Article` 型。生成結果 |
| メンション | mention | Mattermost などのチャットで、`@` に続く名前を通知や強調の対象として扱うもの |
| 対象の `@` | target `@` | `@` のうち、先頭にあるもの、または直前が文字でも数字でもないもの。`＠` などの見た目の似た文字と、`@` を表しうる文字参照を含む（要件書 §3.1） |
| メンションの無効化 | mention neutralization | 対象の `@` の直後（文字参照が表す `@` ではその `;` の直後）に U+200B を 1 つ入れること。`@` そのものは変えない。URL のパスの `/@` は除く（要件書 §3.1） |
| 表示用の Markdown | display Markdown | タイトルの見出しの行・チャンネル名の行・本文からなる記事の Markdown。無効化する前の文字列を指す（要件書 §3.1） |
| 無効化した表示用の Markdown | neutralized display Markdown | 表示用の Markdown の対象の `@` を無効化した文字列。記事生成モジュールの結果の `markdown` に入り、ビューアが表示し、コピーする（`NeutralizedDisplay`） |
| コピーする文章 | copied text | ビューアの「Markdown をコピーする」がクリップボードに書く文字列。無効化した表示用の Markdown と同じである |
| コピー | copy | ファイルやディレクトリの内容を別の場所に複製すること、またはその複製物。「写す」「写し」とは書かない（例: `static/` をコピーした後に、`static/` のコピー） |
| 必要・不要 | necessary / not needed | あることが求められる、または求められないこと。「必要（である）」「必要ない」「不要（である）」と書き、文に合わせて「必要な」「必要で」「必要になる」と活用する。「要る」「要らない」とは書かない（例: 照合に必要な値、入れる手順は不要である） |
| 出典リンク | source link | 記事末尾に付与する元動画へのリンク |
| 投稿先 | publisher | `Publisher` interface |
| プロバイダ | provider | LLM の提供元（DeepSeek, Gemini, Claude など） |
| プロンプトテンプレート | prompt template | `prompts/` 以下のファイル |
| キャッシュ | cache | 動画 ID ごとの字幕・info.json の保存 |
| 記録 | record | ジョブの記録。拡張の Service Worker が `chrome.storage.session` に記事の生成ごとに置く値の組（状態、工程の状態、記事、失敗の値、時刻、実行するページ）。ジョブ ID ごとに 1 つ。コピーした字幕と概要欄を持たない |
| ジョブの状態 | job state | ジョブの記録の `state`。`running`・`done`・`failed`・`stopped` |
| 工程 | step | 記事の生成の中の 3 つの処理（`writer.Stage`）。API の `steps` のメンバ。拡張は、`draft` を「下書きの生成」（Draft）、`shorten` を「字数の調整」（Shorten）、`review` を「検証・推敲」（Review）と表示する。パイプラインの「ステージ」（stage）とは区別する |
| 工程の状態 | step state | `pending`・`running`・`done`・`skipped`・`failed` |
| 生成の枠 | generation slot | 同時に走る記事の生成の数の上限（`2`）。Service Worker が、走っているジョブの記録の数で数える |
| 完了の時点の検査 | completion check | 記事生成モジュールが記事を `done` にする前に行う検査（公開できる形か、結果の JSON が上限に収まるか） |
| 動画 ID | video ID | YouTube の 11 文字の ID |
| ステージ | stage | パイプラインが順に呼ぶ処理の単位（`TranscriptSource`・`ArticleWriter`・`Publisher`。`pipeline.Stage` の `transcript`・`write`・`publish`）。`ArticleWriter` の中の生成・字数の調整・検証・推敲の 3 つは「工程」（step、`writer.Stage`）と呼び、区別する。英語では、生成の後の 2 つ（字数の調整と検証・推敲）を "post-generation steps" と呼ぶ。旧称: 段階 |
| 主経路 | primary path | ブラウザ拡張がコピーした字幕を集め、拡張の記事生成モジュールがビューアのタブの中で記事を生成し、拡張のビューアに表示する経路。保存とコピーは、利用者がビューアで選ぶ |
| 補助の経路 | development path | CLI が動画の URL を受け取り、yt-dlp で字幕を取得する経路。開発・検証に使う |
| 本番の構成 | production profile | 生成・字数の調整・検証・推敲のテンプレート・プロバイダ・モデル・effort の組。`docs/dev/production_profile.md`。文脈により profile と略す |
| 推奨構成 | recommended configuration | `generation.md` の推奨構成の小節が、本番の構成を環境変数で示したもの |
| 品質の目標 | quality target | 0008 F-006 |
| 製品の制約 | product limitations | 本番の構成で起こりうる記事の誤りや欠け。0008 評価記録 §6.3 |
| 構成要素パッケージ | component package | パイプラインの構成要素（`TranscriptSource`・`ArticleWriter`・`Publisher` の 3 つのステージと、`ArticleWriter` が使う `LLMClient` の 4 つ）の interface とデータ型を持つパッケージ（`internal/transcript`・`internal/llm`・`internal/writer`・`internal/publisher`）。リーフとは限らない。ステージはパイプラインが順に呼ぶ 3 つ、構成要素はそれに `LLMClient` を加えた 4 つ、工程は `ArticleWriter` の中の生成・字数の調整・検証・推敲を指す。パイプラインの流れ（順序、どこで失敗したか、`StageError`）を述べるときはステージ、部品の分け方・置き場所（パッケージ、interface、fake）を述べるときは構成要素、記事の生成の中の処理を述べるときは工程を使う。`LLMClient` を含むかどうかが、構成要素とステージの区別の決め手である。一般の語としての「構成要素」は、この定義の外である |
| リーフパッケージ | leaf package | 依存先を持たないパッケージ（例: `internal/llm`）。旧称: 葉パッケージ |
| 秘密情報 | secret | API キーなど。`Secret` 型で保持する |
| ホスト | host | 以前の版の Native Messaging のホスト。ブラウザが拡張の送信のたびに起動し、1 つのリクエストを localhost サーバへ中継した実行ファイル（`yt2column-nmhost`）。撤去した。文脈が曖昧なときは "native messaging host" とする |
| 結果不明 | result unknown | 生成の開始から 60 秒たっても予約の結果が届かず、記事の生成が始まったかどうか分からないこと。拡張は生成の開始を自動では送り直さない。同じ選択範囲でもう一度押しても、その記事が処理中か完成していれば二重に生成されないことを示す |
| 拒否の理由 | reject reason | 応答の本文の `reason` に載せる固定の値（`rejectReason`） |
| 動画メタデータ | video metadata | 拡張が動画ページの DOM から読む動画タイトル・チャンネル名・概要欄の総称。API の任意フィールド `title`・`channelName`・`description` |
| 動画タイトル | video title | 動画ページの DOM にある動画のタイトル。タブのタイトル（tab title）とは別 |
| チャンネル名 | channel name | 動画を投稿したチャンネルの名前 |
| 概要欄 | description | 動画の説明文。文脈が曖昧なときは "video description" とする |
| 促しのメッセージ | expand prompt | 概要欄が折りたたまれているとき、ポップアップで「もっと見る」（"...more"）を開いてから開き直すよう促す固定の文言（`expandPromptMessage`） |
| セクション | section | ポップアップの縦の区分。動画のセクション・確認のセクション・操作のセクションの 3 つ |
| 動画のセクション | video section | 見出しとチャンネル名を表示するセクション |
| 見出し | heading | 動画のセクションの先頭に表示する、動画タイトル（取れないときはタブのタイトル） |
| 節の見出し | section heading | ビューアが描画する記事の中の、節の見出し（Markdown の `##` の行）。動画のセクションの見出しとは別 |
| 自動リンク | autolink | 記事の中の `<https://…>` の形の記法。ビューアが条件を満たすものだけをリンクにする |
| 確認のセクション | checks section | 選択範囲の行と概要欄の行を表示するセクション |
| 操作のセクション | action section | 主ボタンと、選択の状態のときは副次のボタン、状態の変化の要約を表示するセクション |
| 確認の行 | check row | 確認のセクションの 1 行。✓ か ⚠ の状態を持つ。選択範囲の行と概要欄の行がある |
| 選択範囲の行 | selection row | 選択範囲の文字数と行数、先頭と末尾のプレビューを表示する確認の行 |
| 概要欄の行 | description row | 送る概要欄が全文か、冒頭だけか、送られないかを表示する確認の行 |
| 主ボタン | primary button | 操作のセクションのボタン。送る前は送信を始め（`Generate article`）、送った後は状態に応じて「ビューアを開く」（`Open viewer`）か「やり直す」（`Try again`）の操作になる。選択の状態では「既存の記事を表示する」（`Open existing article`）、選択の状態を終えた後は「記事を生成する」（`Generate article`）になる。送信中と、キーを受け取れなかった結果（拒否・未送信・結果不明）の表示では押せない。選択範囲が送れないときと、収集を拒否した表示でも押せない |
| 詳細 | details | URL とタブのタイトルを入れた、開閉できる区分 |
| ビューア | viewer | 記事の状態と記事を表示する拡張のページ（`viewer.html`）。タブで開く。記事の `.md` での保存・Markdown のコピーの操作を持つ |
| Service Worker | service worker | Manifest V3 の拡張のバックグラウンドの処理を行うスクリプト（`background.js`）。ポップアップの求めを受けて、生成の開始を送る |
| ビューアの URL | viewer URL | ビューアのタブの URL。予約の前の開始の ID か予約の後のジョブ ID、集めた URL、ページのタイトル（動画のタイトルを 64 コードポイントまでに切ったもの）を持つ。既存の記事のビューアは、既存の記事を表示していることを示す値（`e=1`）も持つ。コピーした字幕と概要欄は持たない |
| 送信の時刻 | send time | 利用者が生成の開始を送る操作（主ボタン、「現在の選択範囲で生成する」、選択の状態を終えた後の「記事を生成する」）を押した時刻（「やり直す」のときは、押し直した時刻）。「既存の記事を表示する」が新しいタブを開くときは、押した時刻をそのビューアの送信の時刻とする。処理中の経過時間の起点。ただし既存の記事のビューアは経過時間を示さないので、起点として使わない |
| 同じ動画の照会 | same-video inquiry | 生成の開始で、同じ動画（動画 ID が同じ）の記事があれば生成せずに知らせるよう求めること。照会付きか照会なしかは、生成の開始の本文の必須のメンバ `mode`（`inquiry`・`plain`）で宣言する |
| 送り方 | send mode | 生成の開始が照会付きか照会なしか。ポップアップが Service Worker へ送る生成の開始の `mode` の値（`inquiry`・`plain`）で、拡張の `SendMode` が表す |
| 照会付きの生成の開始 | inquiry start | `mode` が `inquiry` の生成の開始。主ボタンの「記事を生成する」、選択の状態を終えた後の「記事を生成する」、それらの送信をやり直した送信で送る。`mode` が `plain` のものは照会なしの生成の開始（plain start）と呼ぶ |
| 選択の状態 | choice | 同じ動画の応答を受け取った後のポップアップの状態。「既存の記事を表示する」（`Open existing article`）と「現在の選択範囲で生成する」（`Generate from current selection`）を選べる。確認のセクションとは別のもの |
| 既存の記事 | existing article | 同じ動画の応答のキーの記事 |
| 既存の記事のビューア | existing-article viewer | URL に、既存の記事を表示していることを示す値（`e=1`）を持つビューア。表示する記事は、そのビューアの直前の押下より前に受け付けた記事である。処理中の経過時間を示さない |
| 副次のボタン | secondary button | 選択の状態で、主ボタンの下に置く「現在の選択範囲で生成する」のボタン |
| 現在の選択範囲 | current selection | ポップアップを開いたときに集めた選択範囲。押した時点で集め直したものではない |
| 拒否のカード | rejection card | 収集が拒否されたときに、収集の拒否の理由の文と手順をまとめて表示する 1 枚の区分 |
| 収集の拒否の理由 | collection rejection reason | 拡張が収集を拒否する理由（`RejectionReason`。`not-watch-page` など） |
| 先頭のプレビュー | head preview | 選択範囲の最初の 100 コードポイントの表示 |
| 末尾のプレビュー | tail preview | 選択範囲の最後の 100 コードポイントの表示 |
| 選択範囲 | selection | 利用者が文字起こしパネルで選んだ文字列。記事生成モジュールへはコピーした字幕として渡す。既存の大きすぎるときの文言では「選択したテキスト」と呼ぶ（AC-11 の文言は変えない） |
| 支援技術 | assistive technology | スクリーンリーダーなど、画面の要素の名前と状態を利用者に伝える技術 |
| フォーカスの表示 | focus indicator | キーボードの操作の対象になっている要素を示す、枠などの見た目 |
| リクエストの本文 | request body | 生成の開始の入力の JSON（`videoUrl`・`transcript` と動画メタデータ）。概要欄の文章とは別 |
| 片付け | cleanup | `/mergepr` のマージ後処理（base の更新、ローカル head ブランチの削除） |
| 材料 | material | `/mergepr` がコミットメッセージの下書きに使う PR 情報（log.txt・stat.txt・body.txt と、必要なときに読む diff）。PR のタイトルは含めない |
| 件名 | subject | コミットメッセージの 1 行目 |
| 接頭辞 | prefix | conventional-commit の `<type>(<scope>): ` または `<type>: ` の部分。PR のタイトルでも ASCII の英語で書く |
| 受け付ける接頭辞 | accepted prefix | `.claude/commands/_context.md` の「PR title and squash subject」の表に合う接頭辞。合わないものは直さず、ないものとして扱う |
| 要約 | summary | PR のタイトルまたは件名のうち、接頭辞の後の部分。PR のタイトルでは日本語、件名では英語。日本語の要約にも、コマンド名・ファイル名・識別子を表記を変えずに含めてよい |
| プランの PR | plan PR | `/runplan` が開く、実装計画書に基づく PR。判定は `.claude/commands/_context.md` の「Plan PR」 |
| 通常の進め方 | full process | 要件定義書・アーキテクチャ設計書・実装計画書を 1 本ずつ別の PR で作り、前の文書が `approved` になってから次の文書を書く進め方。進め方の記録が `` `full` `` か、記録の行がないタスク（`requirements_process.md`「Review Flow」） |
| 簡易な進め方 | simple process | 3 文書を変更の規模に合わせた簡易な内容で、`/mkreq` が 1 本の PR で作る進め方。人は 3 文書を 1 回のマージの質問で承認する。進め方の記録が `` `simple` `` のタスク（`requirements_process.md`「Simple Process」） |
| 進め方の記録 | process record | 要件定義書の状態表の `Process` 行。値は `` `simple` `` か `` `full` ``。値と記録の状態は `requirements_process.md`「Document Status Format」の「Process record」に定める |
| 対処 | remedy | 問題が起きたときに開発者が取る手順。見出しでは "What to Do When ..." とする |
| 高圧縮ファイル爆弾 | decompression bomb | 展開すると膨大なサイズになり、メモリなどを使い切らせる圧縮データ、およびそれを使った攻撃。HTTP 応答の gzip も含む。旧称: 圧縮爆弾 |
| フェーズ | phase | `/fixpr` を構成する処理の単位（Phase 1〜6 と、その間の Phase 3.5。取得・トリアージ・修正・範囲の確認・build と push・返信と解決・PR の説明の確認）。`/relayreview` では、プロンプトを作るプロンプトのフェーズ（prompt phase）と、結果のファイルを取り込む結果のフェーズ（take phase）の 2 つ（タスク 0154）。staff のツールでは、`staff-next` の 1 回の呼び出しが順に行う処理の単位（照合から結果の読み取りまでのフェーズ 1〜12）と、`staff-release` が順に行う処理の単位（タスク 0149 設計書 3.9・3.10）。「段」とは書かない。パイプラインの「ステージ」（stage）とは区別する |
| 信頼する著者 | trusted author | リポジトリへの書き込み権限（write・maintain・admin）を持つ、Bot でないアカウントと、自動レビュアーの一覧のどれかの名前の Bot のアカウント |
| 自動レビュアー | automated reviewer | PR にレビューのスレッドを投稿する Bot |
| 自動レビュアーの一覧 | automated reviewer list | `.claude/commands/_context.md` の「Automated reviewer list」に定める、スレッドを信頼する自動レビュアーの名前（GraphQL の `author.login` の形）の一覧。`fixprguard` には `--reviewer` で 1 つずつ渡す |
| 完了を待つ PR レビュアー | awaited PR reviewer | `/runpr` がレビュー済みの判定に使う、手動の PR レビューの依頼先。承認を待つのではなく、レビューがそのコミットまで完了したことを待つ。`.claude/commands/_context.md` の「PR reviewers」表の各行がこれにあたる |
| 割り当て | quota | 自動レビュアーが一定時間に受け付けるレビューの回数の上限 |
| 利用枠 | usage limit | レビューが消費する上限の総称。ハーネスの利用枠（ハーネスの契約で決まる、セッションやサブエージェントが使う LLM の使用量の上限）と、自動レビュアーの割り当ての 2 種類がある。人のレビューは利用枠を消費しない（`docs/dev/guides/review_system.md`、タスク 0148） |
| 系統 | model family | レビューをするモデルの提供元の区別（Anthropic、Gemini、DeepSeek など）。同じ系統のモデルは同じ見落としをしやすいので、レビューの偏りを見る単位にする。背後のモデルをリポジトリが記録していない自動レビュアー（CodeRabbit、Sourcery AI）は、サービスの名前を系統として書く（タスク 0148） |
| 系列 | model series | 版を除いたモデルの名前（Opus、Fable、Neon など）。同じ系統の中のモデルの区別で、`docs/dev/guides/review_system.md` の 2.7 の対応表と、`.claude/commands/_context.md` の「Model families」の表で使う（タスク 0154） |
| 受け渡しのレビュー | relay review | 作成者とは別のエージェントが、ファイルの受け渡しで行う追加の PR レビュー。`/relayreview` が扱い、プロンプトのフェーズと結果のフェーズに分かれる（ADR-0060、タスク 0154） |
| プロンプトのファイル | prompt file | 受け渡しのレビューで、プロンプトのフェーズが `build/` の下に書き、レビュアーが読んで従うファイル（タスク 0154） |
| 結果のファイル | result file | 受け渡しのレビューで、レビュアーが `build/` の下に書き、結果のフェーズが信頼しない入力として検査するファイル（タスク 0154） |
| 先頭の宣言 | header | 結果のファイルの先頭に置く、レビュアーのモデル・系統・見た範囲・プロンプトの識別子の宣言。自己申告で、確かめられない（タスク 0154） |
| プロンプトの識別子 | prompt ID | 受け渡しのレビューの 1 回のプロンプトを指す識別子。プロンプトと結果のファイルの名前、PR 本文の小見出し、記録の行に現れる（タスク 0154） |
| 受け渡しの識別子 | token | プロンプトのフェーズが出し、結果のフェーズの引数に渡す不透明な文字列。中身を読まずにそのまま渡す。ツールは、これで基準値の記録を見つけ、照合する（`docs/dev/guides/fixprguard_guide.md` の 5 章、タスク 0154・0172） |
| 基準値の記録 | baseline record | `fixprguard relay-prompt` が、受け渡しのレビューの基準値とプロンプトのファイルの要約値を書く、git のディレクトリのファイル。ツールは、受け渡しの識別子と照合できたときだけ使う（`docs/dev/guides/fixprguard_guide.md` の 5 章、タスク 0172） |
| head のずれ | head drift | 受け渡しのレビューで、プロンプトのフェーズの後に、手元の HEAD、push 先、GitHub の PR の head のどれかがプロンプトの head から動いたこと。`fixprguard` は `head-drift` で止まる（タスク 0154） |
| 必要・任意・棄却・未検証（受け渡しのレビュー） | necessary / optional / rejected / unverified | 受け渡しのレビューの結果のフェーズで、指摘を分ける 4 つの区分。`_lib/triage-pattern.md` の `verdict` と `severity` に当てる。ほかのレビューの記録の行の「退けた」（rejected）と「判断のつかない」（unclear）は、既存の語として残す（タスク 0154） |
| 全体像の水準の事実 | overview-level fact | レビュー体制の解説ガイド（`docs/dev/guides/review_system.md`）が持つ事実の粒度。これを変える PR は、同じ PR でガイドを直す。定義はガイドの冒頭にある。ガイドができるまでは、タスク 0148 の要件定義書の「要件定義の際に決めたこと」にある（ADR-0013 の決定 2） |
| 手動の PR レビュー | manual PR review | 依頼のコメントで始まる CodeRabbit または Sourcery AI の PR レビュー。依頼のコメントは、利用者のアカウントが書いた、前後の空白を除く本文が `_context.md` の「PR reviewers」表の `Accepted requests` の値のどれかと等しいコメント。CodeRabbit・Sourcery AI とも、PR レビューはこの手動の PR レビューだけで運用する（0118 要件定義書 3.1、0138 要件定義書） |
| 作成コマンド | creating command | タスクの PR を作るコマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）の総称（タスク 0168） |
| 要否の判定 | manual PR review decision | 作成コマンドが、人のレビューより前に手動の PR レビューが必要かを決めること。結果は (A) 依頼する、(B) 人に問う、(C) 依頼しない、の 3 つ（`_lib/pr-review-request.md`、タスク 0168） |
| 作成コマンドの宣言 | creating-command declaration | 作成コマンドが、自分の依頼した PR レビューのスレッドを処理する `/fixpr` を始めるときに、指示の文で与える宣言。その 1 回の実行だけに効く（`fixpr.md` の「The creating-command declaration」、タスク 0168） |
| 完了の印 | completion marker | 手動の PR レビューが、あるコミットまでのレビューを終えたことを示す、CodeRabbit または Sourcery AI の CheckRun の値。`fixprguard review-state` が `markers` として読む（0118 設計書 3.3） |
| 自動の PR レビュー | automatic PR review | 依頼のコメントなしに push を契機として行われる PR レビュー。現在の運用では CodeRabbit・Sourcery AI とも行わず、`/runpr` は待たず、示さず、`fixprguard review-state` の `autoReview` の出力を無視する。完了の印にも数えない（0138 要件定義書） |
| 試行 | attempt | ローカルの CLI レビューを 1 回試みること。CodeRabbit CLI の実行 1 回から成る。PR ごとに 1 回（タスク 0151。以前は最大 2 回、タスク 0049）。例外として、`/runplan` が自分で依頼した手動の PR レビューの指摘を直したときは、その修正の範囲だけをもう 1 回見る（タスク 0168） |
| 指摘 | finding | レビューが挙げる個々の問題。スレッドとして投稿されるものと、レビューの本文にだけ書かれるものがある |
| （行為の動詞で書く） | cover | レビュー・テスト・検査が、コミットやコードに及ぶこと。「覆う」とは訳さず、その行為の動詞で書く（例: the CLI did not review the commit →「CLI がレビューしなかったコミット」、a test covers the branch →「テストがその分岐を確かめる」）。名詞の coverage は「カバレッジ」 |
| スレッド | thread | PR のファイル・行に紐づくレビューコメントの連なり。`/fixpr` が処理する単位 |
| 信頼する著者のスレッド | trusted thread | すべてのコメントを取得でき、そのすべての著者が信頼する著者と確かめられたレビュースレッド |
| 想定外の著者のスレッド | untrusted thread | コメントの 1 件以上が信頼する著者のものでない、または著者を確かめられないレビュースレッド。本文を取得せず、名指しされるまで処理しない |
| 範囲外の変更 | out-of-scope change | 修正のフェーズが変えたファイルのうち、処理したスレッドの `path` から決まる範囲に入らないもの |
| 実行関連ファイル | execution-related file | `fixprguard` の範囲の規則が、スレッドの著者と `path` にかかわらず範囲外とするファイル。build checks と CI が設定として読む、またはコンパイル・実行するファイル、指示ファイル、`.` で始まる要素を含むパスの 3 つからなる。旧称: コマンドの実行に関わるファイル（`fixprguard_guide` では初出で併記する） |
| interaction limits | interaction limits | GitHub のリポジトリまたはアカウントの設定で、許可した範囲の外のアカウントによる、コメント・issue・PR の作成を一定の期間制限するもの。`collaborators_only` は、書き込み権限を持つ人（collaborators）以外のアカウントを制限する。期限は最長 6 か月で、期限が来ると自動的に解除される。本リポジトリではアカウント全体の設定で有効にする（`fixprguard_guide` 10 章） |
| 作成の制限 | creation restriction | PR の作成と issue の作成を collaborators に限る、期限のないリポジトリの設定。コメントは制限しない（`fixprguard_guide` 10 章） |
| push の制限 | push restriction | 既定のブランチを除くすべてのブランチを対象にした ruleset で、ブランチの作成と更新を bypass の権限を持つ相手（Repository admin）に限る設定（`fixprguard_guide` 10 章） |
| 拒否リスト | deny list | 実行関連ファイルの定義を、名前・拡張子・パスの要素の一覧として見たときの呼び方 |
| 許可リスト | allow list | `fixprguard` の範囲の規則で、同じディレクトリとタスクのディレクトリの下（規則 2・3）で範囲に入りうるファイルの種類 |
| 指示ファイル | instruction file | Claude Code や自動レビュアーが、置かれたディレクトリへの指示として自動で読むファイル（`CLAUDE.md`・`AGENTS.md` など） |
| Go のビルドの入力 | Go build input | Go がパッケージのビルドで、`.go` のファイルのほかに扱うファイル（`.c`・`.s`・`.syso` など） |
| ガードツール | guard tool | `/fixpr` と `/runpr` が判定と書き込みを任せる開発ツール `fixprguard` |
| 開発ツール | developer tool | `cmd/<名前>` と `internal/<名前>` の組で作る、開発手順のための Go 製 CLI ツール（実行コマンド・バイナリ）。製品のバイナリには入らない（`docs/dev/conventions/dev_tools.md`）。旧称: 開発の道具（ADR の経緯と終わったタスクの文書には、旧称が記録として残る） |
| インストール型ツール | installed tool | 開発ツールのうち、利用者が `make install-<名前>` で `main` からローカルにインストールして使う CLI ツール。旧称: 入れる道具（ADR の経緯と終わったタスクの文書には、旧称が記録として残る） |
| 都度ビルド型ツール | per-run tool | 開発ツールのうち、make のターゲットが実行のたびに一時ディレクトリへビルドして使う CLI ツール。旧称: そのつどビルドする道具（ADR の経緯と終わったタスクの文書には、旧称が記録として残る） |
| main ビルド型ツール | main-built tool | 開発ツールのうち、手順が呼び出しのたびに、解決した `origin/main` のコミットから取り出した起動スクリプトで、同じコミットのツリーからビルドして走らせる CLI ツール（例: 判定のツール `decide`）。利用者はインストールせず、プロトコル番号を持たない（`docs/dev/conventions/dev_tools.md`） |
| 起動スクリプト | launcher script | main ビルド型ツールを、解決した `origin/main` のコミットから取り出してビルドし、走らせるシェルスクリプト（`.claude/commands/_lib/decide-launcher.sh`）。判定はしない |
| CI 専用ツール | CI tool | 開発ツールのうち、GitHub Actions ワークフロー内から `go run` で直接実行する CLI ツール（例: `ciskip`）。ローカルへのインストール（`make install-*`）やプロトコル番号の対象外 |
| 区切りのブロック | fenced block | 信頼できないテキストを、実行ごとの乱数（nonce）を含む `BEGIN-UNTRUSTED-<nonce>` と `END-UNTRUSTED-<nonce>` の行で囲んだもの |
| 指紋 | fingerprint | スレッドの ID と、コメントの ID・著者・時刻、コメントの数、続きのページの有無から作る識別子。コメントの追加・編集・削除で変わる |
| 基準値 | baseline | `fixprguard begin` などが採る git の状態の識別子の組。`begin` と `review-begin` のものは、セッションが会話に持ち、後のサブコマンドに渡す。受け渡しのレビューのものは、基準値の記録に置く |
| 監視の一覧 | watch list | `fixprguard` が、git が無視していても基準値と比べるファイルの、パスの形の一覧。範囲の規則の拒否リストとは別に持つ |
| 対象のファイル | target file | git が無視するファイルのうち監視の一覧に当たるもの。`.claude/settings.local.json` は必ず含める |
| 記録のファイル | record file | `fixprguard` が git のディレクトリに書く、対象のファイルごとに状態の digest と引用したパスを 1 行に書いたファイル。`begin` の記録と止まった時点の記録がある。利用者のためのもので、ツールが読んで照合する基準値の記録とは別である |
| 判定した集合 | judged set | `fixprguard inspect` が範囲と照合した変更の集合。その識別子は `judgedSet` |
| 名指し | naming | 利用者が内容を確かめた想定外の著者のスレッドを、スレッド ID と指紋の組で指定して処理を求めること。動詞は "name"（例: a named thread） |
| バックグラウンド | background | 端末の前面でなく裏で動くプロセスやジョブ（例: バックグラウンドのプロセス）。「背景」とは訳さない |
| ラウンド | round | `/chief` が状況を読み取って示す 1 回分（`snapshot` か `tick` の 1 回）。`tick` のラウンドは、ラウンドの記録を作り（`Store.BeginRound`）、条件を満たせば自動送信もする。会話や文章でも「ラウンド」と書き、「周」とは訳さない |
| タスクの進行 | task progression | タスクは、決まった順の作業項目を 1 つずつ進む。通常の進め方の順は、要件定義書の作成 → アーキテクチャ設計書の作成 → 実装計画書の作成 → プランの PR の PR-1 → PR-2 → … である。簡易な進め方では、3 つの文書を 1 つの作業項目（3 つの文書の作成）で作り、その後にプランの PR が続く |
| 作業項目 | work item | タスクの進行の 1 つの単位。まだ終わっていない最初の作業項目を「今の作業項目」（current work item）と呼ぶ |
| 作業項目の表示 | work item display | chief の状況の表の行が示す、今の作業項目か、作業項目でない 3 つの値（-：タスクがない、なし：すべての作業項目が終わった、要確認：今の作業項目を決められない）のどれか。旧称: 進行の位置の文書、文書（chief の状況の表の行の値の意味に限る）。作業項目の表示と状態の詳細の組の旧称は「進行の位置」で、その組は「作業項目の表示と状態の詳細」と書く。ADR の経緯と終わったタスクの文書には、旧称が記録として残る |
| 作業項目の文字列 | work item string | chief の状況の表が作業項目の表示を示す短い語（要件・設計・計画など）。「状態の文字列」と対になる。旧称: 文書の段（chief の状況の表に示す語の意味に限る。0093 の設計書と計画書の「文書の段」は、`origin/main` の文書がどこまで進んだかを表す内部の段（`docStage`）を指し、旧称ではない）。ADR の経緯と終わったタスクの文書には、旧称が記録として残る |
| 状態の詳細 | state detail | chief の状況の表の行の状態を、実行中のコマンドやマージの確認かどうかで細かくしたもの。作業項目のない行にも示す。旧称: 進み具合（chief の状況の表での意味に限る。拡張の工程の進み具合など、ほかの意味の「進み具合」は旧称ではない）。ADR の経緯と終わったタスクの文書には、旧称が記録として残る |
| マージコンフリクト | merge conflict | GitHub が開いている PR の `mergeable` を `CONFLICTING` と返す状態。PR の状態を指す。略して「コンフリクト」と書く。ファイルの中の状態は「衝突」と書き、区別する（0115 要件定義書 3.1） |
| 衝突 | conflict | `/mergemain` が手元で `origin/main` を取り込んだときに、git が解消できずに残したファイルの中の箇所。ファイルの状態を指す。そのうち、両側がファイルの内容を変えたか、両側が同じパスにファイルを足したものを「内容の衝突」（content conflict）と呼ぶ。PR の状態は「マージコンフリクト」と書き、区別する（0115 要件定義書 3.1） |
| 取り込みのツール | take-in tool | `/mergemain` の決定的な判定と確かめを行う、`mergepr` の 4 つのサブコマンド（`mergemain-begin`・`mergemain-merge`・`mergemain-restore`・`mergemain-push`）の総称（0115 設計書）。旧称: 取り込みの道具（ADR の経緯と終わったタスクの文書には、旧称が記録として残る） |
| 解消の送信 | resolution send | chief が `/mergemain <PR>` を送る 1 回の送信。chief が人に尋ねずに送るものと、人が選んで送るものの両方を指す（0115 設計書） |
| 送信の到達点 | sent step | chief の 1 回の送信で、最後に打った入力。何も打っていない、`/clear`、`/model`、`/new`、コマンドのいずれか（`SentStep`、0115 設計書） |
| コンフリクトの段階 | conflict phase | chief の状況の表のコンフリクトの行を、PR の今の head の解消の送信の記録から細かく分けたもの（`ConflictPhase`、0115 設計書）。ここでの「段階」は、パイプラインの「ステージ」の旧称の「段階」とは別の語である |
| 確認 | check | 文書のテストなど 1 つのテストの中の、1 つの条件の検査。1 つのテストは複数の確認を含みうる（タスク 0038）。動詞は「確かめる」。画面の「確認のセクション」「確認の行」の「確認」は UI の区分の名前（checks section・check row）で、この語とは別 |
| 照合する | check against | 2 つのもの（文書とコード、ADR とタスク文書など）を突き合わせ、一致するか、規則に当たるかを確かめること。「A を B と照合する」と書き、何と照合するかを省かない。名詞は「照合」（例: 本書の照合）。「タスクを照らす」のように「照らす」を「照合する」の意味で使わない |
| 料金表 | rate table | `internal/pricing` の `rateTable`。モデルごとの、トークンあたりの料金の表（`pricing_update.md`） |
| 方式 | scheme | 料金表の項目が、料金を選ぶ方法。単一の料金、週ごとのピークの時間帯、プロンプトの長さのしきい値のいずれか（`pricing_update.md`） |
| ピークの時間帯 | peak window | 時刻で料金が変わるモデルで、高い料金が適用される曜日と時刻の範囲（`pricing_update.md`） |
| 出力の上限 | output limit | LLM への 1 回のリクエストで受け付ける出力のトークン数の上限。Claude のアダプタの既定値は `defaultMaxOutputTokens`（`claude_output_limit.md`） |
| 実時間 | wall-clock time | 処理に実際にかかった時間。出力の速さを求める測定に使う（`claude_output_limit.md`） |
| 下限 | floor | 最適化しても実時間がそれより短くならない値。最適化の対象にしない部分の時間など。「床」とは訳さない。基準の値（base）は「基準」と書き、下限と混同しない |
| 打ち切り | truncate | LLM の応答が出力の上限に達して途中で終わること。打ち切られた実行の出力は、上限以上であることしか分からない |
| 生成の後の工程 | post-generation steps | 生成の後に既定で走る、字数の調整と検証・推敲の 2 つの工程（`cli.md`） |
| 超過の警告 | length overrun warning | 記事の本文の字数が、その記事の字幕から選んだ字数の区分の上限を超えたまま記事ができたことの知らせ。本文の字数と上限を値として持つ。失敗ではない（タスク 0160・0170） |
| 字幕の字数 | transcript character count | 記事の素材として受け取った字幕のテキスト（時刻を含まない）の全体から、空白（Unicode の White_Space の性質を持つ文字とし、改行を含む）を除いたコードポイントの数。字数の区分を選ぶのに使う（タスク 0170） |
| 字数の区分 | length tier | 字幕の字数で決まる、記事の長さに関する値の組。3 つあり、本文の上限は 4,000 字・6,000 字・8,000 字である（タスク 0170） |
| 最終の字数の確認 | final length check | 記事を返す前に、最後に行った工程の後の本文の字数を上限と比べる確認（タスク 0160） |
| 推定の料金 | estimated cost | 料金表から求めた記事の料金の推定。CLI は標準エラーの `cost:` の行に、`--out` のファイルは `estimated_cost_usd` に書く。請求額とは別 |
| トークンの使用量 | token usage | LLM の API が返したトークンの数。CLI は工程ごとに標準エラーの `tokens:` の行に書く（`cli.md`） |
| 保存した出力 | artifact | `--artifacts` のディレクトリに工程ごとに保存した出力。`--after` で再開するときに再利用する |
| 再開した実行 | resumed run | `--after` で、保存した出力から再開した CLI の実行 |
| 同意の変数 | opt-in variable | 統合テストが実際の API を呼ぶ前に求める環境変数（`YT2COLUMN_DEEPSEEK_INTEGRATION=1` など）。`make` のターゲットがそのテストのためだけに export する（`development.md`） |
| ソケット | socket | UNIX ドメインソケットのファイル |
| manifest | manifest | ブラウザがホストを見つけるための JSON のファイル（ホストの manifest）、または拡張の `manifest.json`。日本語の文でも英語のまま書く |
| 終了コード | exit code | プロセスが終了するときに返す数値 |
| 設定エラー | configuration error | 設定を拒否したときのエラー。CLI では環境変数の値の拒否で、実行が始まる前に終了コード `2` で終わる |
| 設定ファイル | configuration file | 以前の版の localhost サーバが設定を読んだファイル（`$HOME/.config/yt2column/config.env`） |
| 元のエラーを含めて返す | wrap an error | Go の `%w` などで、元のエラーを `errors.Is`・`errors.AsType` で取り出せる形のまま、新しいエラーに含めて返すこと。エラーについては「包む」と書かない |
| 番兵 | sentinel error | 呼び出し側が `errors.Is` で区別するための、パッケージレベルのエラーの値。公開の番兵は、名前が `Err` で始まる公開の var・const（0153 の要件書 §6） |
| フロントマター | front matter | `--out` のファイルの先頭の YAML の部分 |
| ポップアップ | popup | 拡張のツールバーのアイコンから開く画面 |
| 文字起こしパネル | transcript panel | YouTube の動画ページで、字幕の行を時刻とともに一覧にするパネル |
| モデルの ID | model ID | プロバイダの API に送るモデルの名前。`YT2COLUMN_LLM`・`YT2COLUMN_REVIEW_LLM` の最初の `/` より後の部分。そこに `+` があれば `+` より前の部分 |
| effort の部分 | effort part | `YT2COLUMN_LLM`・`YT2COLUMN_REVIEW_LLM` の値の、最初の `/` より後ろの `+` より後の部分。工程の effort を指定する |
| 必要なもの | Requirements | README と `cli.md` の見出し |
| 出力の書式 | Output format | `generation.md` と `cli.md` の見出し |
| 設定 | Configuration | `generation.md` と `cli.md` の見出し。CLI の環境変数による設定 |
| ブラウザ拡張 | Browser extension | 本文では "browser extension"、文脈が明らかなら "extension" |
| 記事生成モジュール | article generation module | `cmd/yt2column-wasm`（Go の `main` パッケージ）を WebAssembly にビルドした `.wasm` ファイル。拡張の Worker が読み込み、記事を作る関数を JavaScript に公開する。Go で書かれ WASM にコンパイルされたことを強調するときは「WASM にコンパイルされた記事生成モジュール」と修飾する（0090 設計書） |
| オプションページ | options page | 拡張の設定の画面（`options.html`）。Anthropic の API キーとワークスペース ID を保存し、削除する。タブで開く。英語の画面では、ポップアップからの操作を "Settings" と呼ぶ |
| 開発用のビルド | development build | `make ext-build-dev` が `extension/dist-dev/` に作る拡張。fake の LLM を使う開発用の記事生成モジュールを持ち、API を呼ばない。拡張の ID と名前が公開用のビルドと違う。公開用のビルド（`make ext-build` の `extension/dist/`）と区別する |
| ジョブ ID | job ID | Service Worker が予約のときに作る、記事の生成を指す不透明な値（128 ビットの乱数の 32 文字の小文字の 16 進）。入力から計算せず、記事の中身を表さない |
| 実行するビューア | running viewer | 記事の生成を実際に行うビューアのページ。Service Worker が開いたビューアで、Worker で記事生成モジュールを動かす。ジョブの記録を表示するだけのビューア（表示するビューア）と区別する |
| API キー | API key | Anthropic 社の AI を使うための、利用者専用の鍵。README では一般の利用者向けに、鍵として説明する |
| ワークスペース ID | workspace ID | API キーの作り方によっては必要になる、Anthropic 社のサイトの「ワークスペース」の ID |
| 専用のタブ | dedicated tab | 一般の利用者向けの README で、ビューアのタブを指す言い方。「ビューア」の用語は README に出さない |
| ハーネス | harness | 開発コマンドを実行するエージェント実行環境。本リポジトリでは Claude Code、Antigravity CLI（`agy`）、OpenCode を指す（0120 要件定義書 3.1） |
| ハーネスのアダプタ | harness adapter | ハーネスごとの組み込みツール、モデルの固定と検証、スクラッチパッドの場所、シェル実行、サンドボックスと権限の規則の差分を定義する手順文書（`.claude/commands/_lib/harness-claude.md`・`harness-antigravity.md`）。入口は `_lib/harness.md` |
| 実装モデル要件の区分 | implementation model tier | 計画書の `**実装モデル要件**` の値（`high`・`standard+high-review`・`low`）が表す、PR を実装し、そのレビューの指摘を直すモデルの区分（ADR-0042）。「段」とは書かない。`/fixpr` の送り先を決める PR の「振り分けの区分」（タスク 0143）とは別のものである |
| staff | staff | workspace に常駐し、ワークフローを進めて、手順ごとにワーカーへ依頼を送るエージェント。低コストのモデルの Claude Code のセッションが staff のコマンドで動き、判定と送信と待つことは staff のツールが行う（ADR-0058、0149 要件定義書） |
| ワーカー | worker | staff の依頼を受けて、ワークフローの手順の作業をするエージェントの pane（Claude Code、OpenCode など）（0149 要件定義書） |
| ワークフロー | workflow | workspace の中で、複数のエージェントをつないで進める処理の流れの全体（例: runpr のワークフロー）。GitHub Actions のワークフローとは別のものである（0149 要件定義書） |
| ワークフローの手順 | workflow step | ワークフローを構成する 1 つ 1 つの単位。どのエージェントとモデルが実行するか、送るコマンド、次の手順へ進む条件を定義に持つ。文脈で明らかなら「手順」と書く。計画書の「ステップ」、`ArticleWriter` の「工程」、パイプラインの「ステージ」とは別の語である（0149 要件定義書） |
| 依頼 | assignment | staff がワーカーへ送る、ワークフローの手順の 1 回分の実行。手順は定義、依頼はその実行の 1 回で、送り直しややり直しは同じ手順の新しい依頼になる。PR レビューの依頼（依頼のコメント）とは別のもので、紛れるときは「ワーカーへの依頼」と書く。英語では HTTP のリクエスト（request）と区別して assignment と書く（0149 要件定義書） |
| 依頼の記録 | assignment record | staff のツールが依頼ごとに書く記録。送った依頼と、git と GitHub の状態から決めた結果を持ち、ワーカーの文を含まない。「引き継ぎ」（handoff）とは別のものである（0149 要件定義書 F-007） |
| runpr のワークフロー | runpr workflow | runpr の手順（staff の `/runpr` の依頼）、fixpr の手順（PR の振り分けの区分の送り先への `/fixpr` の依頼）、Claude Code の runpr の手順の 3 つの手順からなるワークフロー（0149 要件定義書 F-002、0166 要件定義書 F-003） |
| Claude Code の runpr の手順 | Claude Code runpr step | runpr の手順の `/runpr` がマージの前のクロスチェックのワーカーを起動できずに質問なしで終わったとき、送り先の表の `runpr-merge-gate` の行の Claude Code の pane へ staff の `/runpr` をもう一度依頼する手順（0166 要件定義書 F-003） |
| staff の `/runpr` | staff `/runpr` | staff が runpr の手順で送る `/runpr`。`fixpr.md` を走らせず、未解決のスレッドがあれば止まる。0143 の「`/runpr` から呼ばれたことの宣言」とは別のものである（0149 要件定義書 F-004） |
| staff 稼働中 | staff active | workspace で staff がワークフローを進めている状態。この間、chief はその workspace に何も送らない（ADR-0046、0149 要件定義書 F-008） |
| 上位モデルのレビュー | high-model review | ハーネスの `high` 役割のモデルで行う、正しさのレビューと弱いモデルの失敗のレビューの組（`_lib/high-review.md`）。旧称: Opus のレビュー |
| クロスチェックの部分レビュー | cross-check partial review | 4 つの基準に当たる箇所に絞って行う部分レビュー（`_lib/cross-check-review.md`）。タスクの PR を開く前に行うものと、PR を作成した後に `/runpr` が行うマージの前のクロスチェックがある。PR の種類に応じて、重い側の役割か軽い側の役割のモデルで行う。旧称: Fable の部分レビュー |
| マージの前のクロスチェック | merge gate | `/runpr` がマージの質問の前に、エスカレーションの判定の範囲のうち、記録から「見た」と分からないコミットを見る、クロスチェックの部分レビュー（`_lib/cross-check-review.md` の「Entry 5: merge gate」）。1 回の実行で最大 1 回走り、修正は `fixprguard review-push` で push する（タスク 0151） |
| 起動できない文脈 | context that cannot launch the worker | `/runpr` を走らせているハーネスとセッションが、PR の種類の役割のマージの前のクロスチェックのワーカーを起動できない文脈。`_context.md` の「Harness model mapping」にその役割の行がないか `Launch` が `none` のとき、またはアダプタがその文脈でワーカーを起動できないとき（今は OpenCode の `/runpr` と、重い側の PR を Antigravity で走らせた `/runpr`）。見ていないコミットがあると、`/runpr` はマージの前のクロスチェックの前で、記録を残さずに止まる。「引き継ぎ」（handoff）とは別のものである（タスク 0166） |
| 重い側の役割（重い側） | heavy role | 要件・設計・3 文書の PR（`/mkreq`・`/mkarch`）のクロスチェックの部分レビューに使う役割 `cross-check`。Claude Code・Antigravity とも `fable` を割り当て、Antigravity からは起動しない（タスク 0131） |
| 軽い側の役割（軽い側） | light role | 計画書だけの PR と実装の PR（`/mkplan`・`/runplan`）と、タスクを持たない単独の変更の PR（`/runpr` のマージの前のクロスチェック）のクロスチェックの部分レビューに使う役割 `cross-check-light`。Claude Code では `opus`（effort `high`）、Antigravity では `claude-opus-5-5-high` を割り当てる（タスク 0131） |
| 引き継ぎ | handoff | Antigravity のセッションが重い側の部分レビューに達して push の前に止まり、利用者が Claude Code で `/crosscheck` を走らせ、Antigravity で同じコマンドを再実行して続ける一連の流れ（`_lib/cross-check-review.md`「The handoff stop」、タスク 0131） |
| スクラッチパッド | scratchpad | 作業ツリーの外にある、セッション専用の一時ファイル置き場。追跡もコミットもしない |
| 一時スクリプト | temporary script | タスクの `docs/tasks/NNNN_<name>/_checks/` に置くスクリプトと、その補助のファイル（データのファイル、テストの入力など）。用途（`diff` の確かめ、移行ゲート、前提の確認など）を問わない。`make test` も CI も実行しない（タスク 0124） |
| 必須の性質 | required properties | 一時スクリプトが必ず満たす 4 つの性質。目的のものを検出する、正常なときに検出しない、異常なときにフェイルクローズする、呼び出し元を汚さない（タスク 0124）。旧称: 核 |
| 壊し確認 | breakage check | 確かめの対象を壊して、確かめが失敗することを確かめる手順（`CLAUDE.md`「Testing Strategy」） |
| 移行ゲート | migration gate | 移行の前提が成り立つかを、実装の開始やマージの前に確かめる一時スクリプト（例: タスク 0121 の `check_open_branches.sh`） |
| API のクレジット | API credits | Claude Console の組織の残高。Claude API の利用に使う。Max・Ultra・Team の契約に付く毎月の分と、購入した分がある（`INSTALL.md`） |
| 利用の上限 | spend limit | Claude Console のワークスペースごとに設ける月ごとの利用額の上限（`INSTALL.md`） |
| ワークスペース | workspace | Claude Console で API キーと利用の上限をまとめる単位（`INSTALL.md`） |
| 費用の目安 | estimated cost per article | 記事 1 本あたりの費用の目安（`INSTALL.md` の見出し）。実際の請求額とは別 |
| 拡張のフォルダ | extension folder | 配布された zip の中身を `manifest.json` が直下に来るように置く、この拡張のためだけのフォルダ（`INSTALL.md`） |
| インストールと使い方 | Installing and using | `README.md` の節の見出しと `INSTALL.md` のタイトル |
| プライバシー | Privacy | `README.md` の節の見出し |
| 開発者向けの文書 | Developer documents | `README.md` の節の見出し |
| コア製品名 | core product name | `YouTube` を含めない独自名。日本語 `ヨムドウガ`、英語 `YomuDoga`。UI・ビューアタイトル・README 本文での呼称に使う |
| Chrome ウェブストア表示名 | Chrome Web Store display name | `manifest.json` の `name`（`extName`）および Chrome ウェブストア・`chrome://extensions/`・README の H1 見出しで使う表示名。日本語 `ヨムドウガ for YouTube™`、英語 `YomuDoga for YouTube™` |
| シャドウメモリ | shadow memory | `-race` の検出器（ThreadSanitizer）が、メモリへのアクセスを記録するために、プログラムのメモリとは別に確保する領域。「影のメモリ」とは書かない |
