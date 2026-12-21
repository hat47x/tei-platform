# lookup を実行時に一意に解決できる条件（合成A/B、段別の記録）

検証する設計方針であり、採用済み仕様ではない。keyless な relation は今までどおり読み込み・検証できる状態を保つ。選択値から一行を特定する lookup を生成・実行する場合は、選択側から対象側への**明示的で完全なキー対応**を要求し、対象の主キー・候補キーから補完しない。宣言した代替キーは、一意に解決できる根拠があれば使える。複数件を返す問い合わせへは広げない。

- 対象: #9290 の head `d5a875a63f159f23330d019cf4fa7364dace2944`（#9287 `48984962b728` の上）。比較対照の main は `144046f13b5783303ce238973d034097af3c89e2`。CLI は各SHAからwindows/amd64でビルド（go1.26.12）。
- 全て合成データ。実行: `TEI=<tei> python -I <script>`。

| スクリプト | 何を確かめるか |
| --- | --- |
| `run.py`（#9287/#9290） | A/B の正負例（#9290 の拒否と代替キーの正例）。修正前CLIでは負例4件が FAIL、#9290 では 0 不一致 |
| `xtea_explicit_key.py` | `examples/xtea-lowcode` の作業コピーに明示対応だけを足した前後比較（本体の例は不変） |
| `resolve.py` | 主キー／一意な代替キー／一意でない代替キー／複合キー全成分／一部欠落／keyless を、導出した期待値と実測で対比 |
| `generate.py`（`BUILD=1`） | 宣言→生成→生成物。Rule が無いと生成しない点の切り分けを含む |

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

### TEI実行
**未観測。** `tei view` は reference Pattern を読まず（#9287 停止点1）、PostgreSQL が無い環境でドライバ経路の読取りは実行していない。

### 生成物実行
- 生成まで: `tei target` は Rule が無いと生成しない（#9287 停止点2）。既存の presence 演算子で、reader が埋める郵便番号に掛かる Rule を1件足すと、宣言した reader で生成でき、`-build` でビルドできた（A/B）。生成物（静的）の読取りSQLは宣言済みSQLの鍵条件をそのまま持つ。
- 生成物の実行: Rule の評価（値あり=satisfied、NULL=not-satisfied）は観測した。これは **lookup の読取りではない**。`-read` は `TEI_TARGET_PG_DSN` の PostgreSQL 接続を要求し、無ければ読まずに終了する（拒否を観測）。**鍵→一行を生成物が読む段は未観測。ここが最初の停止点（環境: PostgreSQL 無し）。**
- 静的な読取り: 生成物は返った行を全て評価する。複数件の拒否も先頭行の採用も無い。生成器は contract query の `result … one` を使っていない。

## 最初に方針へ届かない箇所と、次の最小差分案

1. **一意性の根拠を宣言検証が見ない**: 一意でない代替キーでも `validate` ok。次の最小差分: lookup／参照Patternが使う key 対応の対象属性に、persistence の primary-key か unique が当たっていなければ警告または拒否する（`CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE` の判定の再利用）。拒否にするかは決める点。
2. **keyless でも reader は生成対象になる**: reader の宣言・選択が relation の key 対応を見ない。次の最小差分: reader 選択で、その contract query を使う参照Patternの relation が keyless なら、一行特定の読取りとして選ばない（または理由つきで skip）。契約変更を伴うので、方針の採否が先。
3. **一行の保証が生成物に無い**: 次の最小差分: contract query の `result … one` を生成物の読取りが検査し、2行目で拒否する（0件は現状どおり）。新しい実行機構ではなく既存の reader 生成への追加。
4. **生成物の読取りの観測**: PostgreSQL がある環境で `docs/postgres-local-suites.md` の手順に沿い、A/B の生成物を `-read` する（本ブランチのスクリプトの続き）。

いずれも #9290 の差分には混ぜていない。保存・複数項目コピー・外部サービスは対象外。
