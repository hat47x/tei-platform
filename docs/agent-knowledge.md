# 開発知識の蓄積と自律開発

[AGENTS.md](../AGENTS.md)から参照する。開発の途中で得た知見を、次の担当が再利用できる形に育てるための規約と索引である。個々の作業の履歴や製品仕様の第二の正本は作らない。文書の書き方・構成は[文書品質](documentation-quality.md)と[命名規則](naming.md)、作業の進め方は[作業ガイド](agent-development-guide.md)に従う。

## 1. 知見を残す責務

すべての担当は、一つの実装・設計・レビューの区切り、障害の解決時、他担当への引継ぎ時に、今回得た知見が次の作業にも役立つかを確認する。特に、繰り返す障害、予想外の仕様・環境制約、利用者の操作で見つけた不足、人や他のエージェントからの訂正、再利用可能な実装・検証手順を対象とする。何もなければ追記しなくてよい。

| 知見の種類 | 更新先 |
| --- | --- |
| 製品の要求・設計判断 | 該当する要求、ADR、設計文書。未決は既存Issueへ |
| コードの利用条件、型・API・既存機構 | 対象ディレクトリのREADME、コード、契約試験 |
| ビルド・試験・障害切り分け | 対象のREADME、検証スクリプト、[作業ガイド](agent-development-guide.md) |
| 繰り返す専門作業 | 該当する既存Skill。公開前のSkillは許可された非公開作業資料側 |
| 担当間の依存・引継ぎ | 対象Issue/PR、DSHのセッション参照。次の判断に必要な情報だけ残す |
| 複数領域に共通する開発上の教訓 | 本文書の索引（§4）。詳細は既存の適切な正本へ |
| 個別の実行記録・CIログ | PR・CI。長期的な知識として複製しない |

既存文書を検索し、最も具体的な正本を一つ選んで更新する。再利用可能な知見だけを短くまとめ、索引からたどれるようにする。既存の参照経路で十分なら索引も増やさない。公開・非公開の境界を守り、未公開資料の内容や外部送出を許可されていない情報は公開側へ転記しない。

## 2. 知見を確かめ、更新する

- 記載するのは、適用場面、観測された事実、再利用する判断・手順、根拠（Issue/PR、commit、実行可能な試験または該当仕様）、適用限界。実行環境依存なら確認したバージョンも示す。
- 仮説や単発の観測を全担当への規則にしない。再現・既存契約との照合・必要な独立レビューにより確かめる。事実が不足する場合は候補として対象Issueへ戻す。
- 再発すると影響が大きい問題は、文章だけでなく既存の回帰試験、静的検査、型、診断、CIへ反映する。診断は原因と次の対処をたどれるようにする。対処を無理に全域へ一般化しない。
- 確認できる可逆な開発規約・手順・Skillの改善は、[ADR-0035](../plan/adr/0035-autonomy-levels-and-verification-packets.md)のA2/A3に従い、通常のPRと検証で自律的に更新・統合する。人の逐次承認を要件にしない。権限拡大、検査の無効化、未受理の業務意味や外部効果の承認を知識の更新で代替しない。
- 仕様・コード・環境が変わったときは関連知識も確認する。古い手順は現在の正本へ更新・統合・削除し、履歴はGitに任せる。矛盾は放置せず対象担当へ渡す。

実装フィードバック・仕様整備レーンは、他の担当が発見した共通課題、重複した知見、古い参照を作業選定時に確認し、必要に応じて担当と協調して整理する。専任の承認者にはならず、各実装担当も自分の作業範囲で更新してよい。

## 3. 長時間開発を止めない作業循環

1. 開始・再開時に、現在のゴール、最新main、対象Issue/PR、担当範囲、関連セッションと直近の知見を読む。環境と対象の基本動作を既存のコマンドで確認する。
2. 未達のゴールから、利用者に届く小さな実装・設計単位を選ぶ。他担当の障害を解消するもの、既に得られた成果を接続するものを優先する。受入条件、独立Expected、変更範囲は着手時に確かめる。
3. 実装→実行→観測→修正を繰り返す。実際の利用経路で確認し、必要な場合は別ロールへ独立レビューを委任する。テストを通すために要求や期待値を都合よく書き換えない。
4. 失敗時はまず再現条件を限定し、既存の知識・診断・代替手段を調べる。同じ失敗を独立に2回試して改善しないときは[既存の委任・エスカレーション手順](../tools/reference-external-role-dispatcher/AGENT_ROLE_AND_HARNESS_OPERATIONS.md)に従う。設計の難所は適切なロールへ渡し、応答を待つ間は依存しない作業を進める。
5. 区切りのよい変更をcommitし、Issue/PRに到達点、未達、次の作業、依存、検証・対象版を残す。中断やコンテキスト圧縮後もこれらから再開する。DSHの他セッション参照は補助とし、チャット履歴だけに知識を閉じ込めない。
6. §1–2に従って再利用できる知見を還元し、必要な検証を通して統合する。ゴールが未達で、独立した作業が残る間は、次の単位へ進む。

人に戻すのは、既存の権限・方針では決められない事項やADR-0035の人による確認が必要な効果に限定する。問題のある部分だけ保留し、可逆な調査、設計候補、隔離した試験、別の作業は進める。人に問い合わせる際は、観測事実、選択肢、推奨案、判断しない場合の影響をまとめる。A3の条件を満たさない統合は行わない。

## 4. 再利用知識の索引

以下は入口であり、正本の内容を繰り返さない。新たな知見が複数領域から使われる場合にだけ、短い項目と参照先を追加する。

| 適用場面 | 教訓・参照先 |
| --- | --- |
| 文書の置き場所・構成を決めるとき | 優先順位は[plan/NOW.md](../plan/NOW.md)、構成と導線は[plan/README.md](../plan/README.md)と[作業ガイド](agent-development-guide.md)、書き方は[文書品質](documentation-quality.md)。入口文書（`README.md`・`AGENTS.md`・`plan/NOW.md`・各ガイド）は相互にリンクして到達できる状態を保つ |
| 自分が作ったPRを、後から main が直した | 2026-12-01、main の `plan/NOW.md` が`TestNowPairsEveryEmphasisMarker` に落ちていたので修正PRを作ったが、**その間に別セッションが #6521 で同じ箇所を直していた**（統合時に `git merge origin/main` が `plan/NOW.md` で conflict）。**測った時点の main と、統合する時点の main は違う。**PRを作る前に開いているPRを照合し（`tools/reference-pr-duplicate-scan/`）、**統合直前に必ず最新 main を取り込んで conflict の有無を見る**。conflict が自分の修正箇所だけなら、**すでに直っている可能性を先に疑う**（main の該当行を checkout して検査を走らせればすぐ分かる）。重複と分かったら、**根拠（main の commit と、その時点で検査が通る実測）を書いて自分で close する** |
| 複数担当で同じ変更を進めている | 実DB試験の[PR #6100](https://github.com/hat47x/tei-platform/pull/6100)と[PR #6101](https://github.com/hat47x/tei-platform/pull/6101)、presence 読者の[PR #6108](https://github.com/hat47x/tei-platform/pull/6108)と[PR #6109](https://github.com/hat47x/tei-platform/pull/6109)、行集合 presence の[PR #6123](https://github.com/hat47x/tei-platform/pull/6123)と[PR #6125](https://github.com/hat47x/tei-platform/pull/6125)、行集合の例のセルの[PR #6129](https://github.com/hat47x/tei-platform/pull/6129)・[PR #6130](https://github.com/hat47x/tei-platform/pull/6130)・[PR #6131](https://github.com/hat47x/tei-platform/pull/6131)が、それぞれ同じファイル・目的で併存した。着手時だけでなくPRを作る直前と次の作業選定時にも、関連セッション・開いているPR・実効leaseを照合し、既存PRへpushして使い回すか新規PRかを決める。重複したら片方を閉じ、残す側の検証を記録する。長く開いた機能PRは、関連する別PRが統合された時点で差分の意味が変わるため、統合前に最新mainで再検収する。[作業ガイド §6](agent-development-guide.md#6-ai協業と作業別ガイド) |
| 実DBの読みと更新の検証 | [NOW](../plan/NOW.md)の第一Web到達点。実DB読取り、画面表示、業務更新・Commit・Receiptを混同せず、実際の操作経路と独立Expectedで確かめる |
| Source移動・保存競合 | [#4583](https://github.com/hat47x/tei-platform/issues/4583)と[NOW](../plan/NOW.md)のStudio到達点。原byteの一致と書込資格・現在位置・履歴の検出を区別する |
| 実装からの設計改善 | [作業ガイド §6](agent-development-guide.md#6-ai協業と作業別ガイド)。仕様発掘・実装フィードバック・三要素分析に返す |
| 公開文書・規約・計画を変更する | 変更の前に`python3 -B tools/check-public-boundary/check.py --root .`を実行する。CIの`repository-health`は`repository-health-check.sh`より前にこの検査を走らせるため、ローカルで先に落とすと手戻りが小さい。非公開資料の書き方は[文書品質 §11.1](documentation-quality.md#111-非公開資料を指すときの書き方)。[作業ガイド §1](agent-development-guide.md#まず使う検査コマンド) |
| 証拠に基づく自律統合 | [ADR-0035](../plan/adr/0035-autonomy-levels-and-verification-packets.md)と[CONTRIBUTING](../CONTRIBUTING.md)。対象head、許可範囲、必要な検証を照合する |
| DSHセッションの活動を機械で読む | `tools/dsh-session-evidence/collect-session.mjs` は永続Session Log（`session.v4.jsonl.zstd`）の**全zstd frame**を展開し、Tool call↔result相関・TEI argv分類・Skill記録を出す。単一frame復号は先頭だけを返す偽陰性になる。CLI呼出は `tei.exe` だけでなく `go run ./cmd/tei` も数える（`viaGoRun`）。収集は観測であり、正答・意味受理・権限の証明ではない（[#2509](https://github.com/hat47x/tei-platform/issues/2509)）。回帰テストは `tools/repository-node-tests` が `go test ./...` の一部として実行する |
| 未参照のNode試験を`go test`へ接続する | 接続すると、ローカル（Windows）で通っていた試験がLinux CIで落ちる。2026-11-29に、`dsh-session-evidence` の3ファイルを接続したところ、launcher探索がWindows専用（`dsh.cmd`と`C:\Users\...`のインストール先）で2件、`zlib.zstdCompressSync` 非対応のNodeでは2件が落ちた。接続前に (1) `process.platform` 依存をskip条件へ、(2) `path.delimiter`で区切りを組む、(3) 使うNode APIの下限をREADMEへ書く、を確認する。CIは`repository-health`の`go test ./...`で拾う（[PR #6137](https://github.com/hat47x/tei-platform/pull/6137)） |
| 他セッションが何をしているかを、作業を選ぶ前に読む | 同じリポジトリへ同時に何十ものSessionが向かうと、同じ赤・同じファイルを並行して直す（[#4450](https://github.com/hat47x/tei-platform/issues/4450)）。**読む手段のコストが問題だった**: Session Logを全frame展開すると最大のSession1本で67MB・69,778 frame・**98秒**（2026-12-02実測）で、作業選定のたびには回せない。DSHがSession一覧のために持つ投影キャッシュ（`$DSH_HOME/storages/session_projcache/sessions/*.json`）は同じ857件を**6.3秒**で読め、ゴール・作業ディレクトリ・最終活動を持つ（`tools/dsh-session-evidence/inventory-sessions.mjs`）。**投影キャッシュはDSHの内部構造で公開契約ではない**ので、読めなかった投影は件数と名前を出して落とさず、キャッシュ自体が読めない場合は空の一覧と区別して失敗させる。`lastMessageTime` は857件中366件で欠落する（欠落は「活動なし」ではない）。この一覧は**DSHが最後に記録した内容**であり、生存・完了・健全の判定でも排他取得でもない |
| 内部構造を読むときの「版」と「形」は別の検査になる | 投影キャッシュは `version: 7` を全件が持っていたが、コードは**版を一度も読んでいなかった**。「7だった」は測定日の事実で、検査ではない（[PR #6605](https://github.com/hat47x/tei-platform/pull/6605)）。版を照合するようにした後でも、**版が同じまま行の中の形だけが変わる**変更は見えない: `version: 7` のまま `rows.goal.val` を `{ current: null }` から `{ active: { goal } }` へ変えた合成投影は、修正前 `(no goal)` を出して**終了コード0**で通った。だから「**キーが無い**」と「**値が null**」を別の語にし（`unreadable` / `absent`）、**1件も読めないとき**と**一部だけ読めたとき**を別の終了コード（3 / 4）にした。限界: `current.goal.objective` だけが別名になった場合は `present` のまま `objective: null` になり、この2検査では捕まらない。**版とキーの存在は、値の意味の同一性を保証しない** |
| ワーカーが起動できないことを、タスクの失敗として扱わない | ロールは責務で、担うモデルは実行時に選ぶ。ところが `ResolveRoleModel` は候補を1つだけ返し、失敗はすべて `diagnostician` へのエスカレーションへ落ちていた。**2026-12-02 の実測**では、レビューを頼むたびに `codex`（usage limit）・`step-cc`（No API key）・`claude-cc`（insufficient credits）が順に落ち、3回とも作業が止まった。どれもコードについての発見ではない（[PR #6650](https://github.com/hat47x/tei-platform/pull/6650)）。**起動拒否だけを飛ばし、同じロールの次のモデルへ移る**。実際に走って失敗した結果と未知の非0終了は**再試行しない**（同じ欠陥を N 個のワーカーで N 回報告するだけになる）。全滅は `RanOut` としてタスク失敗と区別する。**分類は終了コード非0を必須にする**: 正常に走ったレビューが結果として「insufficient credits と書いてある」場合を、最初の実装は起動拒否と誤分類した。**負例を先に書いていたので FAIL で気づけた** |
| 語を列挙する一覧を書き換える | ヒント文と受入判定が**同じ一覧**を読む設計では、一覧の重複は利用者に見える案内の誤りになる。`internal/syntax/rule_authoring.go` の `acceptedOperatorInputWords` は typed 語の追加時に同じ4語を2度並べ、型の書き違えに対するヒントが `…, any, presence, date, text, truth, any` と読まれていた。一覧が同じ語を2度持たないことを固定する独立Expectedを持つ（[PR #6153](https://github.com/hat47x/tei-platform/pull/6153)） |
| required の名前が「走る」と言い切れるかを層で確かめる | `required=( … )` は名前を並べるだけでは何も保証しない。**名前 → 試験関数の存在 → その step の `-run` に一致 → その job の `go test` が package を走らせる → `-v` で PASS 行を出し、断言が読む log へ届く**、の5層がすべて要る。2026-11-30 の main では5層とも穴0件だったが、どの層も検査が無かったため「緑だが根拠が無い」状態だった（Round 33–34 で `workflow_required_run_in_job_test.go`・`workflow_required_verbose_log_test.go` を足し、既存の `workflow_required_names_test.go`・`workflow_run_prefix_test.go`・`workflow_required_path_coverage_test.go` と合わせて5層を固定）。**required を書いたら、名前だけでなく「その名前の PASS 行がどの log に出るか」まで確かめる**。検査を作るときは1層ずつ独立Expectedを持ち、**逆例を実リポジトリで動かす**（合成fixtureだけでは偽陽性／偽陰性を見逃す。実際に2度、実リポジトリで偽陽性が出て修正した） |
| 検査から静かに外れる workflow の形 | workflow の検査は**テキストを読む**ので、「GitHub が無視する形」「GitHub は読むが検査が読まない形」のどちらも素通りする。2026-12-01 に実測した2つ: (1) `if: ${{ false }}` の job は run が成功として記録され runner が割り当てられない（意図的な停止と消し忘れが同じに見えるので、`alwaysFalseJobAllowed` に理由を書かせ、解除されたら stale として落とす）、(2) GitHub は `.yml` と `.yaml` の両方を読むが**このパッケージの16箇所は `*.yml` しか glob しない**ので `.yaml` の workflow は全検査の外へ出る（`workflow_extension_test.go` が `.yaml`・サブディレクトリ・`.yml` 0件を FAIL）。**workflow を足す・止めるときは「GitHub がどう読むか」と「検査がどう読むか」を別々に確かめる**。検査は意図（理由）を登録制にし、対象の存在下限を持つ |
| workflow が YAML として読めない形 | 2026-12-01、`tei-postgres-unrun-suites-ci.yml` の `run: |` の中で`gofmt` のパス1行が column 0 へ飛び出し、GitHub がファイル全体を拒否して **job が0件**になった（#6449 が持ち込み、#6455 が修正）。**症状は `jobs: []` の failure で、他の workflow は緑のまま**なので、CIの赤がその workflow の失敗として見えない。**workflow を編集したら、その workflow 自身が起動して job を持つことを確かめる**（他workflowの成功はそのworkflowの証拠ではない）。テキストで workflow を読む検査（paths・required・fixture）は壊れた文書にも答えを返すので、**YAML として読めるかを別に検査する**（`tools/repository-architecture-check` の2つが補完する: `workflow_structure_test.go` はcolumn 0 の行をトップレベルキーと照合し（ブロック外の飛び出しも捕まえる）、`workflow_block_scalar_indent_test.go` は `run: |` の中の浅いインデントを捕まえる。実測: 2/4/8スペースへ戻す変異は前者が見逃し後者が捕まえる。ステップ項目を column 0 へ動かす変異は前者が捕まえ後者が見逃す）。`run: |` の中へ行を足すときは、既存行のインデントを写す |
| 検査が対象を黙って飛ばす形 | 検査は、対象を読めなかったときに**落ちる**か**飛ばす**かを決めておく必要がある。`.github/workflows/*.yml` を読む4つの検査（`paths` が追跡ファイルに一致するか・package の被覆・required 名のファイル被覆・required 名の共有fixture被覆）は、`parseWorkflowTriggers` が読めない workflow を `continue` で飛ばしていた。さらに `parseWorkflowTriggers` は `on:` を行の完全一致で探すため、**CRLF の checkout では全 workflow が『on: が無い』と解釈されて検査が素通り**した（Windows の手元だけ緑、LF の CI では出ない差）。#6311 が正規化を解析側へ移し、#6320 が『読めない workflow は理由つきで登録』＋『解析できた件数の下限』を固定し、#6329 が解析が読まないトリガのキー（`paths-ignore` 等）も登録制にした。**検査を足すときは、対象を読めなかった場合に落ちることを独立Expectedで固定する**（空振りガードだけでなく、『対象件数の下限』か『読めない対象の登録制』を持つ）。入力の表記（改行・引用符・別形式）は、解析側で正規化する |
| 事象の証拠は「変化・帰属・理由」の3層に分かれる | 2026-12-01、他セッションの権限昇格（`workspace-write` → `danger-full-access`）を分析した。**何が変わったか**は3つのモードイベント（`permission/preset`・`sandbox/mode`・`approval/policy`）が、**誰が・何を頼んだか**は `command/run`（`source.kind: user`・args `danger-full-access`）が、**なぜ要ると言ったか**は `approval/asked` の `reason`（189バイトの説明）が、それぞれ**別のイベントで**持っていた。収集ツールは最初の1層しか採っておらず、**「承認された」ことは言えるが「誰が」「なぜ」を言えない**証拠になっていた（2層を足して読み取り専用の証拠にした: `permissionCommands`・`reason`）。**事象を記録するときは、その事象を説明するのに要る層を数え、1つのイベントから採ろうとしない**。変化だけでは帰属が言えず、帰属だけでは妥当性が言えない。この3層は権限に限らない（設定変更・依存更新・方針変更も同じ形をとる） |
| 二つの情報源が互いに一致していても、実物と一致するとは限らない | 2026-12-02、`tei commands` が公開するschemaVersion と契約文書の表を比べる検査は既にあったが、**どちらもコマンドを実行していなかった**。広告値が実出力と違えば、**カタログと文書が互いに一致し、実封筒だけが別の文字列を運ぶ**ので、既存の突き合わせは緑のまま通る。実行して比べる検査を足した（31コマンド、実測で全一致）。**同じ値を持つ2つの情報源を比べる検査は、片方が実物から写されたことを示さない。**少なくとも1本は**実物（実行結果・生成物・実DBの行）から値を取る**こと。同型: カタログと文書の突き合わせ、宣言と宣言の突き合わせ、写しの写し |
| 編集の前に読まないと、その往復が捨てられる | 実ツールは「読んでいないファイルは編集できない」と拒否する（`cannot modify ...: file has not been read`）。**他セッションのエラー結果を分類すると、最大の型がこれだった**: あるセッションの343件のエラー結果のうち **246件（71.7%）** が「読まずに編集」で、次が 21.0% のその他、3.2% が実行ファイルの誤り（`powershell.exe` の ENOENT）、2.3% が引数の型違いだった（2026-12-04 実測、210MB の生イベント 62,754 call のうちエラー 697件の1セッション分）。**編集の前に、そのファイルを読む**（新規作成は除く）。読んだ直後に編集する必要はなく、**同じセッションで一度読めば足りる**。大きなファイルは編集対象の近傍だけ読めばよい。この型は「ツール名の綴り違い」と並ぶ**往復の浪費**で、どちらも規約でほぼ消せる |
| ツール名の綴り違いで往復を空費する | 存在しないツールを呼ぶと `Error: unknown tool "X"` が返り、**1往復を空費する**。実測（2026-12-01、**295セッション・207,761 tool call**）で **1,255件**、上位は `pwctl` 843・`pwash` 193・`pash` 69 で、**いずれも `pwsh` の綴り違い**。私が同日に5セッション（約62,700 call）を `tools/dsh-session-evidence/collect-session.mjs` で測ると `unknownToolNames` は **179件**（`pwash` 24・`pwwsh` 13・`pash` 5・`pwwh` 2 など）で、同じ型が再現した。**同じ手を続けて呼ぶときは、直前の呼び出しのツール名を写す**（記憶から綴らない）。`bash`・`powershell`・`Get-Content` のような**別の道具の名前**も少数ある（その環境に無い道具を使おうとしている）。集計だけではどの綴りが繰り返されているか分からないので、**名前ごとに数える**（`unknownToolNames`） |
| 検査が「対象が無い」と「自分が読めていない」を区別できない | 2026-12-02、workflow の `name:` を検査するとき、素朴な `^name:` 検索で**1件が「名前なし」に見えた**。実体は **UTF-8 BOM が行頭にあり `name:` が BOM バイトの後ろから始まっていた**だけで、GitHub は BOM を剥いで読むので欠陥ではなかった（検査は BOM を剥いでから探し、誤報しないようにした）。**「見つからない」は2つの意味を持つ**: 対象が本当に無い／自分の読み方が足りない。検査を書くときは、まず実データで**その対象が1件も無いことを別の方法で確かめる**（`git grep`・バイト列の確認・BOM や CRLF の有無）。**同型**: 検査が黙って `continue` する形、対象の存在下限が無い形、パーサが読めない形を「無い」と解釈する形 |
| 文書の主張を検査で固定する | 2026-12-01、`plan/NOW.md` の「語言選択を仮定しないガードが29本ある」を実測と照合する検査を足した（1本なら一致、数が無ければ0件でないことを断言）。ところが**その間に別セッション（#6531）が主張から数を落として「ガードが今も残っている」へ書き換え**、CI が「NOW.md はもう数を書いていない」で落ちた（ローカルでは通っていた）。**主張の書き方（数あり／数なし、強調の置き方、引用の体裁）は変わりうる前提で、複数の腕を用意する。**片方だけだと、正当な文書編集が検査を落とし、その落ち方が「検査が悪い」のか「文書が悪い」のか読めない。少なくとも、**数があるときは実測と一致**、**数が無いときは対象の存在下限**の2本にする。対象そのものが消えたら「この検査も移せ」と FAIL させる |
| 文書が自分に課した規則（行数上限・一覧の完全性） | 散文だけの規則は破られても誰も落ちない。`plan/NOW.md` の「100行以内に保つ」は長く散文だけで、超えてもCIは緑だった（[PR #6231](https://github.com/hat47x/tei-platform/pull/6231) が独立Expectedを追加）。同じ形として、`tools/README.md` の「全ディレクトリを載せる」は2度破れたので `tools/repository-plan-check` が検査する（#2333・#3683）。**文書に「〜以内」「全件」と書いたら、その文書自身を対象にする検査があるかを確かめる**。単位・対象（行数か文字数か、git追跡か作業ディレクトリか）を検査側で決め、上限そのものをExpectedにする（今日の値ではない） |
| 追跡される作業用ファイル | セッションがリポジトリ直下へ作業用のファイル（コミットメッセージの下書き等）を置いたまま PR を作る例が観測された（未マージ PR の差分に `msg223.txt`）。直下の追跡パスを宣言一覧と照合する検査を `tools/repository-architecture-check` に足した（未宣言はFAIL、一覧にあるのに追跡されていないパスもFAIL）。**スクラッチは一時ディレクトリか既存ディレクトリへ置き、直下へ足すときは理由を書いて一覧へ入れる**（[PR #6237](https://github.com/hat47x/tei-platform/pull/6237)） |
| 検査が赤いとき、自分の変更が原因かを先に切り分ける | 2026-12-02〜03、`main` の `repository-health` が**5コミット連続で失敗**していた。失敗は `TestRootLevelTrackedPathsAreDeclared`（追跡された `.tmp-diagram.json`・`.tmp-validate.json`）と examples の索引2件で、**どれも自分の変更したファイルとは無関係**だった。切り分けは「失敗したパッケージを `git log origin/main -- <path>` で追い、その commit が `main` に居るか `git merge-base --is-ancestor` で見る」で足りる。**同じ失敗を別セッションも直していることが多い**ので、着手前に `gh pr list --search` と `reference-pr-duplicate-scan` で照合する（このとき #6759 が統合済み、#6766・#6772 が open で、ファイル集合が完全一致の DUPLICATE だった）。**先に着いた側の修正が統合済みなら、自分の差分からその部分を落として範囲を狭める**。残す価値があるのは「まだ誰も直していない部分」だけ |
| 赤を直す範囲を、赤の全体だと錯覚しない | 上と同じ事例。私は「`repository-health` を緑に戻す」と書きかけたが、手元で再現したのは3件だけで、CI のフル実行は確認していなかった。**直した件数と、緑になった範囲を別々に書く**。再現しなかった失敗（`reference-lsp-readonly-adapter` は手元で PASS、CI でのみ FAIL）は「原因を特定していない」と残す |
| 共有fixtureを読む試験と `paths:` | 試験が読むfixture（`reference/workspace` など）が workflow の `paths:` に無いと、fixture の変更で job が起動せず、その fixture を写して読む試験が**静かに壊れたまま統合される**。2026-11-30 に #6290 が `reference/workspace` へ暦日の属性を宣言したとき、postgres スイートの `paths:` に `reference/workspace` が1件も無く、実DB試験8件が main で FAIL したまま次の変更へ進んだ（修正は後追いの複数PR）。`tools/repository-architecture-check` が、required の試験の `filepath.Join` リテラルからfixtureディレクトリを解決し、その workflow の `paths:` が覆うことを検査する（[PR #6301](https://github.com/hat47x/tei-platform/pull/6301)）。**共有fixtureを読む試験を required にするときは、fixture も `paths:` に入れる**。限界は変数経由で渡したルート配下のfixture（リテラルでない `filepath.Join` は読まない） |
| 管理文書の整理は段階的に、パスを変えずに行う | `plan/` は27.6MB・892 markdown・`plan/evidence/` だけで2,027ファイルある。委任調査で、**ファイルの移動・改名は他作業を止めてでも実施すべきでない**と結論された。CIの`paths:`フィルタ・`git rev-parse HEAD:plan/...`・`python3 -B plan/fixtures/...`・Go試験の`os.ReadFile`が合計134箇所で実ファイルパスを指名しており、移動すると**どのワークフローも失敗せず黙って発火しなくなる**（PRは緑のまま通り、統合後に欠落に気づく）。さらに `plan/README.md` の方針は「案内を削除するときは参照元をすべて確認する。未確認の参照元がある間は案内を削除しない」なので、移動しても旧パスのスタブが残り導線は増えるだけになる。**得られる価値（導線・重複・staleness）の大半はパス不変で達成できる**。実施済み: 入口文書の相互リンク（#6231）、未案内ディレクトリのREADME新設と導線（#6231）、`docs/README.md` から、実在しない監査ディレクトリの案内行を外す（#6231）、`plan/NOW.md` の100行上限を機械検査にする（#6231）、健全性確認の各段の意味と診断コードの命名・ラチェット対処（#6247） |
| 非公開の製品マニュアルをTEIへ写像するとき | 製品名・提供元・URL・頁番号を公開文書へ書かない（[文書品質 §11.1](documentation-quality.md#111-非公開資料を指すときの書き方)）。写像は「宣言から読めないと何が起きるか」の**失敗の型**で書き、製品の評価や優劣を書かない。原文の逐語は非公開側の記録へ置き、公開側には一般化した事実だけを置く。[plan/research の調査ノート](../plan/research/NUMBERING_AND_DECLARATION_READ_FROM_REFERENCE_MANUAL_2026-11.md)と試作[`research/tei-numbering-declaration-probe-2026-11/`](../research/tei-numbering-declaration-probe-2026-11/README.md)が、頁単位の事実・写像候補・独立した期待・実DB取引へ参加しない限界の書き分けの実例 |
| 既定の置き場を増やす前に | 案件が委ねた項目の既定は、既存の[生成AIによるコードジェネレータ作成の標準方式 §10.1](../plan/design/AI_GENERATOR_AUTHORING_STANDARD_2026-11.md)の「方式セット」がすでに持つ。新しい既定の置き場（専用ファイル・専用宣言）を作ると、どちらが効いているかを読者が突き合わせることになる。**既定は明示し、宣言も方式セットも答えを持たなければ設計のエラーにする**（暗黙の既定へ落とさない）。採番の`gaps`・`reset`の既定はこの形で置く（同 §10.2.1、[#5798](https://github.com/hat47x/tei-platform/issues/5798)） |

## 5. 運用の改善

実装フィードバック担当は、同じ失敗・重複開発・人への問い合わせが繰り返される箇所から優先して、知識・Skill・既存検査の改善を行う。リンク切れや陳腐化を見つけた場合も、小さなPRで修正する。反復的な検査は既存CIへ組み込めるか検討する。現時点では専用サービス、追加の必須台帳、全PRへの一律の知識更新チェックを設けない。

評価は文書数や報告件数ではなく、同じ問題の再発、再開時の調査、不要な問い合わせ、重複した変更の減少と、実際に完了する利用者の仕事によって行う。計測が必要な場合は既存Issue/PR/CIから取得できる情報を優先する。
