# ADR-0004: 本番の構成を 3 つの工程とも claude-opus-5-5（effort high）とし、品質の目標と製品の制約を共通の文書に置く

## 状態

| 項目 | 値 |
|---|---|
| 状態 | `有効` |

## 背景

0008 の最終の版の評価で、記事を作る構成と、その構成で得られた品質の目標・製品の制約が決まった。これらは 1 つのタスクに固有の情報ではなく、プロジェクトに共通の情報である。以前は、タスクの評価記録の中にしかなかった。

また、コード上の既定のプロバイダは DeepSeek で、本番の構成と一致していなかった。本番の構成を既定にしなければ、利用者は環境変数を指定しなくても本番の構成で記事を作る、という状態にならない。

## 決定

-   **本番の構成は、生成・字数の調整・検証・推敲の 3 つの工程を、すべて `claude` の `claude-opus-5-5`、effort `high` で行う。** 生成のテンプレートは v5 で、字数の調整と検証・推敲は既定のテンプレートを使う。0008 の評価の構成の比較で、検証・推敲の効果と、生成のモデルの効果の 2 つがあったためである（[production_profile.md](../production_profile.md)「構成の比較と、構成を決めた理由」）。構成の値は [production_profile.md](../production_profile.md) の「本番の構成」にある。
-   **本番の構成はコード上の既定である。** LLM の変数を何も設定しなければ、CLI はこの構成で動く。拡張は LLM の変数を設定する手段を持たず、常にこの構成で動く（[ADR-0048](0048-extension-only-generation.md)）。`ANTHROPIC_API_KEY` だけを設定すれば、本番の構成で記事を作れるようにするためである（[0042 要件定義書](../../tasks/0042_default_llm_opus/01_requirements.md) §2.1）。本番の構成を表す設定の値と、利用者が指定しなければならない設定は [production_profile.md](../production_profile.md) の「本番の構成」にある。値の文法と、未設定のときの継承は [ADR-0003](0003-llm-config-contract.md) が定める。
-   **品質の目標は、記事が必須の観点をすべて満たし、品質の観点に 1（不十分）がないこととする。** 目標は、既定のテンプレートを選ぶための関門ではなく、記事が目指す水準である。理由は記録されていない。目標は [production_profile.md](../production_profile.md) の「品質の目標と結果」にあり、観点と段階の基準は [0008 要件定義書](../../tasks/0008_column_prompt/01_requirements.md) の F-006 が定める。
-   **本番の構成で起こりうる記事の誤りや欠けを、製品の制約として受け入れる。** 品質の目標に届かなかった点を製品の制約として明記し、この構成で使い始めることにしたためである（[0008 評価記録](../../tasks/0008_column_prompt/02_evaluation.md) §6.1）。製品の制約の項目は [production_profile.md](../production_profile.md) の「製品の制約」にある。
-   **本番の構成・品質の目標・製品の制約・構成の比較を、`docs/dev/production_profile.md` にまとめる。** これらを、タスクの評価記録を読まずに、1 つの共通の文書で把握できるようにするためである（[0040 要件定義書](../../tasks/0040_production_profile/01_requirements.md) §2.1）。まとめる先の文書は [production_profile.md](../production_profile.md) である。
-   **本番の構成・品質の目標・製品の制約を変えるタスクは、`docs/dev/production_profile.md` と、その値を繰り返している箇所（推奨構成の小節と、`INSTALL.md` の記事 1 本あたりの費用の目安）を合わせて更新する。** 推奨構成の小節は開発者向けの手引き `docs/dev/guides/` の `generation.md` にある。共通の文書が最新の値を持ち続けるには、更新する者を決めておく必要があるためである（[0040 要件定義書](../../tasks/0040_production_profile/01_requirements.md) §1）。規則は [production_profile.md](../production_profile.md) の冒頭の段落「本書を更新するタスク」にある。

Claude アダプタの出力の上限の既定は [ADR-0025](0025-claude-output-limit.md) が定める。

## 採らなかった案

-   **生成を `deepseek-flash` にする（構成 B1）。** 目標を満たした記事は 10 件中 6 件で、本番の構成の 8 件を下回る。動画 1・2 の対談で、長さの不足・主な論点の欠落・構成・冗長さで目標を満たさず、話者の取り違えも、検証・推敲が 1 本あたり 7〜8 か所を直してなお残った（[production_profile.md](../production_profile.md)「構成の比較と、構成を決めた理由」、[0008 評価記録](../../tasks/0008_column_prompt/02_evaluation.md) §6.4）。
-   **検証・推敲を行わない（構成 B1g）。** 目標を満たした記事は 10 件中 4 件である。検証・推敲は、生成が入れた語の誤りと、素材にない補足を 2 件で直しており、その効果を捨てることになる（[production_profile.md](../production_profile.md)「構成の比較と、構成を決めた理由」、[0008 評価記録](../../tasks/0008_column_prompt/02_evaluation.md) §6.4）。
-   **共通の文書を `project_overview.md` の節として加える。** 決定済みの方針の文書に評価の数値が混ざる（[0040 要件定義書](../../tasks/0040_production_profile/01_requirements.md) §1）。
-   **共通の文書を 2 つの文書に分ける。** 理由は記録されていない（[0040 要件定義書](../../tasks/0040_production_profile/01_requirements.md) §1）。
-   **共通の文書に、未解決の関連 issue の一覧を設ける。** 共通の文書は、評価で確かめた構成と結果を載せる文書であり、未解決の課題は issue で追う（[0040 要件定義書](../../tasks/0040_production_profile/01_requirements.md) §1）。
-   **0008 評価記録 §6 の中身を共通の文書へ移す。** 評価記録はその時点の判定の根拠として残す（[0040 要件定義書](../../tasks/0040_production_profile/01_requirements.md) §1）。
-   **生成の前に発言を整理する工程を挟む（0018 の試作 A）。** 行わない。`deepseek-flash` の生成では、テンプレートで長さを直すと別の不合格が増え、生成を `claude-opus-5-5` に変えた構成が最も多く合格した。`claude-opus-5-5` の生成では、話者の割り当ての誤りは記事に残らず、検証・推敲が直した。最も重要な論点の位置は、緩和の案 I-1 を当てはめれば合格になる見込みである（[0018 要件定義書](../../tasks/0018_article_quality/01_requirements.md) F-008「試作 A」）。
-   **生成と検証・推敲を OpenAI にする（0087 の構成 C）。** `gpt-6.1-sol`（C-sol）は記事 1 本の推定コストが約 0.067 USD で本番の構成の約 5 分の 1 だが、品質の目標を満たした記事は 10 件中 6 件で、`gpt-6-astra`（C-astra）は 5 件だった。どちらも、インタビュー記事を選ぶべき動画で解説コラムを書いた記事がある（[0087 評価記録](../../tasks/0087_openai_combination_eval/04_evaluation.md) §9・§10）。
-   **検証・推敲だけを OpenAI にする（0087 の構成 A）。** 生成は本番の構成のまま、検証・推敲を `gpt-6.1-sol`（A-sol）か `gpt-6-astra`（A-astra）にした構成は、どちらも 10 件中 7 件で、本番の構成より 1 件少ない。A-sol は推定コストが約 0.29 USD と本番の構成より低いが、合格件数が本番の構成以上という条件を満たさない（[0087 評価記録](../../tasks/0087_openai_combination_eval/04_evaluation.md) §10）。
-   **生成だけを OpenAI にする（0087 の構成 B）。** 生成を `gpt-6.1-sol`、検証・推敲を `claude-opus-5-5` にした構成（B-sol）は 10 件中 5 件だった（[0087 評価記録](../../tasks/0087_openai_combination_eval/04_evaluation.md) §8・§10）。
-   **既定のモデルを必須のままにする。** 何も設定しない実行ができず、本番の構成を既定にする目的を満たさない（[0042 要件定義書](../../tasks/0042_default_llm_opus/01_requirements.md) §1）。
-   **プロバイダを設定せずモデルだけを設定する状態を、文書で案内するだけにする。** 利用者が選んでいない事業者への送信を防げない（[0042 要件定義書](../../tasks/0042_default_llm_opus/01_requirements.md) §1）。

## 結果

-   何も設定しない実行（`ANTHROPIC_API_KEY` だけを設定した実行）は、本番の構成で記事を作る。記事 1 本あたりの推定コストは約 0.36 USD である（[0008 評価記録](../../tasks/0008_column_prompt/02_evaluation.md) §6.3・§6.4）。
-   本番の構成の品質は、記録した製品の制約に縛られる。意味の変わる言い換え、節の中身と見出しのずれ、話者の取り違えが残りうる。検証・推敲は構成を直さない。字数の調整が本文を上限まで縮められないと、本文が上限を超えた記事が、超過の警告を付けて出る（[ADR-0002](0002-post-generation-steps.md)）。
-   ほかの構成は本番の構成より安いが、品質が下がる。生成を `deepseek-flash` にすると 10 件中 6 件、検証・推敲も外すと 4 件になる。OpenAI を使う構成は 10 件中 5〜7 件で、最も安い構成（生成と検証・推敲を `gpt-6.1-sol`）は約 0.067 USD だが 6 件である。どの構成でも、製品の制約は直らなかった（[0087 評価記録](../../tasks/0087_openai_combination_eval/04_evaluation.md) §10）。
-   本番の構成・品質の目標・製品の制約を変えるときは、共通の文書と、推奨構成と `INSTALL.md` の費用の目安を同じタスクで更新する。コード上の既定を変えるときも同じである。

## 経緯

- 2026-10-15 0018 の評価で、生成と検証・推敲を `claude-opus-5-5` にした構成（B3）が最も多くの記事で目標を満たし、本番の構成の候補になった（日付は文書を加えたコミットの日付）（[0018 評価記録](../../tasks/0018_article_quality/02_evaluation.md)）
- 2026-10-25 0008 の最終の版の評価で、品質の目標を満たした件数（10 件中 8 件。文言どおりの判定で 7 件）と製品の制約を記録し、テンプレート v5 を既定にした（[0008 評価記録](../../tasks/0008_column_prompt/02_evaluation.md)）
- 2026-10-25 既定のプロバイダとモデルを `claude` / `claude-opus-5-5` にし、何も設定しない実行を本番の構成にした（[0042 要件定義書](../../tasks/0042_default_llm_opus/01_requirements.md)）
- 2026-10-25 本番の構成・品質の目標・製品の制約・構成の比較を `docs/dev/production_profile.md` にまとめた（[0040 要件定義書](../../tasks/0040_production_profile/01_requirements.md)）
- 2026-11-12 0087 で OpenAI の `gpt-6-astra`・`gpt-6.1-sol` との組み合わせ 5 構成を評価し、品質の向上も同等の品質での費用の低下も示した構成がないので、本番の構成を変えないと決めた（[0087 評価記録](../../tasks/0087_openai_combination_eval/04_evaluation.md)）
- 2026-11-12 本番の構成で動く入口を、CLI と拡張にした。拡張は構成を選べない（[0090 設計書](../../tasks/0090_extension_only_architecture/02_architecture.md)）
- 2026-11-19 推奨構成の小節を README から開発者向けの手引きに移し、`INSTALL.md` に記事 1 本あたりの費用の目安を置くことにしたので、本番の構成の値を繰り返す箇所に両方を挙げた（[0116 要件定義書](../../tasks/0116_user_readme/01_requirements.md)「要件定義の際に決めたこと（2026-11-19）」）
- 2026-11-19 推奨構成の小節を移す先を、新しく置く開発者向けの手引き `docs/dev/guides/` の `generation.md` に決めた（[0116 設計書](../../tasks/0116_user_readme/02_architecture.md)「設計の際に決めたこと（2026-11-19）」）
- 2026-12-09 字数の調整が本文を上限まで縮められないときは、記事を出さないのをやめ、超過の警告を付けて出すことにした（[ADR-0002](0002-post-generation-steps.md)、[0160 要件定義書](../../tasks/0160_length_overrun_warning/01_requirements.md)「要件定義の際に決めたこと（2026-12-09）」）
