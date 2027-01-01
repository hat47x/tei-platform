# lookup を実行時に一意に解決できる条件（合成A/B、段別の記録）

検証する設計方針であり、採用済み仕様ではない。keyless な relation は今までどおり読み込み・検証できる状態を保つ。選択値から一行を特定する lookup を生成・実行する場合は、選択側から対象側への**明示的で完全なキー対応**を要求し、対象の主キー・候補キーから補完しない。宣言した代替キーは、一意に解決できる根拠があれば使える。複数件を返す問い合わせへは広げない。

- 対象: #9290 の head `d5a875a63f159f23330d019cf4fa7364dace2944`（#9287 `48984962b728` の上）。比較対照の main は `144046f13b5783303ce238973d034097af3c89e2`。CLI は各SHAからwindows/amd64でビルド（go1.26.12）。
- 後の変更: 下の「`tei view` に reference Pattern の入口が無い」（停止点1・差分案4）は上の対象SHA時点の記録。現在は `tei view -environment` が実行し（`view_reference.py`）、一意性の宣言が無いキー対応は接続前に拒否する。
- 全て合成データ。実行: `TEI=<tei> python -I <script>`。

| スクリプト | 何を確かめるか |
| --- | --- |
| `run.py`（#9287/#9290） | A/B の正負例（#9290 の拒否と代替キーの正例）。修正前CLIでは負例4件が FAIL、#9290 では 0 不一致 |
| `xtea_explicit_key.py` | `examples/xtea-lowcode` の作業コピーに明示対応だけを足した前後比較（本体の例は不変） |
| `resolve.py` | 主キー／一意な代替キー／一意でない代替キー／複合キー全成分／一部欠落／keyless を、導出した期待値と実測で対比 |
| `generate.py`（`BUILD=1`） | 宣言→生成→生成物のビルド。Rule が無いと生成しない点の切り分けを含む |
| `db_call.py` | `tei db-call` による TEI 実行（DB関数形と native-sql 形）。鍵→一行、0件。native-sql 形は別 Draft のCLIが前提 |
| `read_pg.py` | 生成物が実PostgreSQL（使い捨て）で鍵→一行を読む。正例・0件・複数件 |

## 段別の結果（期待は先に導出し、実測と分けた）

### 宣言検証（`tei validate` / `target-readers`）
| 場合 | 期待 | 実測 |
| --- | --- | --- |
| 明示した主キー（A/B） | ok、reader 1本・入力は鍵1つ | 一致 |
| 一意な代替キー、一意でない代替キー | ok（一意性は validate の対象ではない） | 一致。**一意でなくても通る** |
| 複合キー全成分 | ok、入力は全成分 | 一致 |
| 複合キー一部欠落 | `…RELATION_KEY_NOT_BOUND` で拒否 | 一致（`…INPUT_NOT_BOUND`、`CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE` も併発） |
| keyless + 読取り問合せ（対象に候補キーあり） | `…RELATION_KEY_REQUIRED` で拒否（補完しない） | 一致 |
| keyless・参照Patternに問合せ無し | ok | 一致 |
| 同上で reader が 0 本 | 0 本 | **外れ（1本）**。reader は relation ではなく DB 側の SQL 実現から宣言される |
| xtea-lowcode に明示対応を追加 | validate・view・readers 不変 | 一致（relation の `keys` と各 fingerprint だけが変わる） |

### 代替観測（SQLite。TEIの実行経路でもPostgreSQLでもない）
persistence 宣言（PK・unique）から作った表で、`target-readers` が返した宣言済みSQLを走らせた。
- 主キー: 鍵で1行、未解決は0行、表示名は鍵として引けず0行（先頭行・別の顧客で代用しない）。同じ主キーの2行目は **PRIMARY KEY 制約で作れない**（複数件になりえない根拠）。
- 一意な代替キー: 1行。重複行は **UNIQUE 制約で作れない**（同上）。
- 一意でない代替キー: 同じ値の行が2件作れ、宣言済みSQLは**2行を返す**＝一意に解決できない。
- 複合キー: 全成分で1行。id だけでは2行ある表で、一部成分の読取りは2行になる（宣言段の拒否がこれを実行前に止める）。

### TEI実行（`tei db-call`、`db_call.py`）
`tei db-call` は宣言した Contract Query を TEI 自身の SQL runner と結果写像（server-enforced read-only transaction）で実行する。既定は DB関数形で、native-sql 形は **別 Draft の差分**（`-execution-form native-sql`。executor の合成は既存の `composeContractQueryExecutor` を使う）で明示して実行できる。形は宣言から推測しない。
- native-sql 形（A/B の元の宣言のまま、置き換えなし）: 鍵 C-1/K-1 → 1行、同名 Hanako の別顧客 C-2/K-2 → 別の1行、未解決の鍵・表示名 `Hanako`・郵便番号 `100-0001` → 0行。先頭行・表示名・郵便番号で代用しない。
- DB関数形（A を関数形に置いた作業コピー）: 同じ結果。
- 限界: 実行は db-call の CLI 入力で、lookup の選択値から呼ばれたものではない。reference Pattern 経由（`tei view`、入口が無い）は未観測の停止点。native-sql 形の db-call は本ブランチの差分が前提（#9294 単体の CLI では実行できない）。

### 生成物実行（実PostgreSQL、`read_pg.py`）
使い捨てのローカル `postgres:16`（既存イメージ、127.0.0.1:55439、検証後に破棄）。persistence 宣言どおりの表（主キー）と合成 seed。生成物は `tei target … -build` で作ったもの。
- 切り分け: `tei view` は reference Pattern を読まない（停止点1）。`tei target` は Rule が無いと生成しない（停止点2）。既存の presence 演算子で郵便番号の Rule を1件足すと生成・ビルドでき、新しい実行機構は要らなかった。
- 正例（宣言→生成→生成物で読取り）: 鍵 C-1 → 1行 satisfied。同名 Hanako の別顧客 C-2 → 1行（名称で取り違えない）。郵便番号NULLの C-5 → 1行 not-satisfied。
- 0件: 未解決の鍵 C-9、表示名 `Hanako`、郵便番号 `100-0001` を鍵として渡すと0行（`reader returned no rows`）。先頭行や別の顧客で代用しない。鍵を渡さなければ読まずに終了。
- 複数件: 主キー制約で同じ鍵の2行目は作れない（根拠）。宣言に反する制約なしの表に重複行を作ると、生成物は拒否せず2行とも評価する（一行の保証は DB 制約が担う。`result … one` を生成物は検査しない）。
- B（別名・別Binding・別物理名）も同じ結果: 鍵 K-1/K-2/K-5、0件（未解決鍵・表示名・郵便番号）、制約なしの表の重複2行まで A と一致（`read_pg.py` は A/B 両方を走らせる）。
- 限界: 評価した Rule は存在確認であり、lookup の一意性検査ではない。読取りSQLは宣言済みSQLそのもの。
- 生成物実行は TEI 実行に数えない。TEI実行の段は上の `db-call`。reference Pattern 経由（`tei view`）は入口が無く停止点（`…はheader-detailではありません`）。

## 最初に方針へ届かない箇所と、次の最小差分案

1. **一意性の根拠を宣言検証が見ない**: 一意でない代替キーでも `validate` ok。次の最小差分: lookup／参照Patternが使う key 対応の対象属性に、persistence の primary-key か unique が当たっていなければ警告または拒否する（`CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE` の判定の再利用）。拒否にするかは決める点。
2. **keyless でも reader は生成対象になる**: reader の宣言・選択が relation の key 対応を見ない。次の最小差分: reader 選択で、その contract query を使う参照Patternの relation が keyless なら、一行特定の読取りとして選ばない（または理由つきで skip）。契約変更を伴うので、方針の採否が先。
3. **一行の保証が生成物に無い**: 次の最小差分: contract query の `result … one` を生成物の読取りが検査し、2行目で拒否する（0件は現状どおり）。新しい実行機構ではなく既存の reader 生成への追加。
4. **TEI実行の入口**: `tei db-call` の native-sql 形は別 Draft で用意した。`tei view` に reference Pattern を足すのは未着手（既存契約の拡張。採否が先）。

いずれも #9290 の差分には混ぜていない。保存・複数項目コピー・外部サービスは対象外。
