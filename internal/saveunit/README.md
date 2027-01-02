# 汎用保存機構（saveunit）

`internal/saveunit` は、TEIの標準データモデル（セマンティックモデル）を前提に、親子関係・複合キー・参照関係を持つ階層データを安全に永続化するための汎用契約と参照実装を提供する。

## 設計方針

- **Data Provider非依存**: 保存処理の共通契約（`Store` インターフェイス）を定義し、DB固有処理は各Providerが吸収する。
- **モデル主導**: セマンティックモデルのリレーション定義から保存順序を topological sort で導出する。
- **明示的な部分更新**: 未変更・NULL・削除・値の欠落を明確に区別し、意図しないデータ消失を防止する。
- **トランザクション境界の明確化**: 保存処理は `UnitOfWorkTx` / `Transaction` の共通契約で包み、DBトランザクションと外部副作用の境界を明示する。

## 主要な型

| 型 | 役割 |
|---|------|
| `SaveUnit` | 保存要求のルート。Application/Pattern/World/Changes/Hooks を持つ |
| `EntityChange` | 1エンティティの変更意図（Create/Update/Delete） |
| `RelationChange` | リレーション経由の子エンティティ変更 |
| `FieldChange` | フィールド単位の変更意味（Value/SetNull/Delete/Unchanged） |
| `PatchSet` | 1エンティティのフィールド変更マップ |
| `Planner` | セマンティックモデルから保存順序を plan する |
| `Saver` | 検証→フック→適用→コミット/ロールバック を実行する |
| `Store` | Data Provider が実装する永続化の共通契約 |
| `Transaction` | 保存処理のトランザクション境界 |
| `Hook` | 保存前後の検証・変換・編集フック |

## 保存順序（Planner）

`Planner` は `SemanticWorld` からリレーション定義を取得し、依存関係をグラフ化して topological sort を実行する。

- 親エンティティが子エンティティより先に処理される
- 循環依存（Cycle）は `PlanResult.Cycles` で検出され、保存は拒否される
- 行の識別キーは `EncodeKey` が属性と値の組から作る `EntityChange.Key` で表し、親子の紐付けに使う。値に `/` や `=` が含まれても組は崩れない。値は文字列のまま比べるので、呼ぶ側が書き方をそろえて渡す（`1` と `01` は別のキーになる。規則は[属性操作契約 §3.5](../../plan/design/ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)）。表示には `KeyText` を使う。どの属性がキーかは `operations.RecordKey` が決める

## 部分更新のセマンティクス

`FieldChange` は4つの状態を持つ:

| 状態 | 意味 | 保存時の挙動 |
|------|------|-------------|
| `Value` | 明示的な値の設定 | 指定値を保存 |
| `SetNull` | 明示的なNULL代入 | 空文字またはNULLとして保存 |
| `Delete` | フィールドの削除 | 列自体を削除または除外 |
| `Unchanged` | 変更しない | 既存値を保持 |

これにより、`PatchSet` に含まれないフィールドは「指定がなかった」として扱われ、既存値を保持する。

## フック機構

`HookPlan` により、保存の前後に検証・変換・編集フックを挿入できる。

- `Validation`: 保存前に実行（制約チェックなど）
- `BeforeSave`: 適用前に実行
- `AfterSave`: コミット後に実行
- `OnFailure`: 失敗時に実行

フックが `Allow: false` を返した場合、保存はロールバックされ `HookFailure` を返す。

## トランザクションとロールバック

```go
type UnitOfWorkTx struct {
    Start func(ctx context.Context) (Transaction, error)
}

type Transaction interface {
    Commit(ctx context.Context) error
    Rollback(ctx context.Context) error
}
```

- `Saver.Save` は `UnitOfWorkTx.Begin` でトランザクションを開始する
- 適用中にエラーが発生した場合、`Rollback` を実行し、変更を破棄する
- すべての変更が正常に適用された後、`Commit` で確定する
- `Commit` がエラーを返し、取り消されたことを確かめられないときは、`SAVE_TRANSACTION_COMMIT_FAILED` を結果不明（`EffectUnknown`）として返す。保存されたとも、されていないとも決めない。行を読んで、行がある、値が同じ、と分かっても、この保存が確定した証拠にはならない（ほかの保存が同じ値を書いたこともある）。この保存の結果だと確かめられなければ、不明のまま扱い、新しい保存として送り直さない（今は `Commit` のエラーをすべてこう返す。DBが確定を断ったと分かるものを分けるのは #9512）
- `PostgresStore` の `UnitOfWork` と `ReadCommittedUnitOfWork` には、取引の最初に実行する確認を渡せる。確認がエラーを返すと、何も書かずにロールバックする。確認と保存を同じ取引で行う場合（保存の直前の権限確認など）に使う

## 楽観的排他制御

読んだ後に他の書込みがあったかは、`EntityChange` の事前条件で確かめる。`PostgresStore` は書込みと同じ文の条件で比べるので、確認と書込みの間に他の更新は入らない。試験用の `MemoryStoreAdapter` は事前条件を比べない。

| 事前条件 | 比べるもの | 使う場面 |
|---|---|---|
| `ExpectedVersion` | 永続化マッピングが宣言した版の列 | 途中の変更をすべて競合にする（値が元に戻っていても）。宣言したデータの更新・削除では必須 |
| `ExpectedState`・`ExpectedNullState` | 名指した列の値・NULL | 名指した値が読んだときと同じなら書いてよい |

列の条件と拒否コードは「参照実装: PostgresStore」、標準の保存を含む経路ごとの版の進み方は[標準CRUDの設計 §2.1](../../plan/design/DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#21-同時更新の守り方版を宣言したデータ)にある。

フックで保存済みの値を読んで拒否することもできるが、読取りと書込みが別の文になり、その間の更新を防げない。同時更新の守りには使わず、業務の状態による拒否に使う。

## Data Provider との統合

`Store` インターフェイスを実装することで、任意のData Providerを統合できる。

```go
type Store interface {
    ReadSnapshot(keys []EntityKey) (StoreSnapshot, error)
    ApplyChanges(ctx context.Context, unit *SaveUnit, tx Transaction) (StoreSnapshot, []AppliedChange, error)
    Release()
}
```

### 参照実装: MemoryStoreAdapter

`internal/saveunit/memory.go` には、テスト用の `MemoryStoreAdapter` を提供する。

- `MemoryStore` インターフェイスを実装したインメモリストア
- トランザクション境界をシミュレート
- ロールバック、再試行、フックの動作を確認可能

### 参照実装: PostgresStore（実DB）

`internal/saveunit/postgres.go` は、同じ `Store` 契約を実 PostgreSQL で満たす。

- 表名・列名・業務キーの属性は、データベース側の永続化マッピング（`persistence.Mapping`）から取る。意味IDから名前を推測しない。
- `EntityChange.Key` の文字列は、明示した `KeyPart`（ラベル→属性）で列へ解決する。解決できないラベル・欠けたラベルは拒否する。
- 部分更新は、変更が名指した列だけを書く。名指さない列は保存済みの値を保つ。`SetNull` は NULL、`Delete` は関係列では拒否、`Unchanged` は書かない。
- 宣言した Relation の子行は、親側の関係キー列を親のキー値から埋める。アプリケーションが外部キー列を繰り返さない。
- 一つの保存単位は一つのDBトランザクションで適用し、途中の失敗は全ての行をロールバックする。**二つのDBインスタンスにまたがる原子性は主張しない。**
- `EntityChange.ExpectedState` と `ExpectedNullState` は、同じ UPDATE の WHERE で保存値と比べる。expected state は値、NULL 期待は `IS NULL` で、空文字を NULL と同一視しない。条件が合わない0行更新は `SAVE_EXPECTED_STATE_CONFLICT` で、書込みもない。
- 永続化マッピングが `version <属性>` を宣言した必須 int64 列は、更新の `EntityChange.ExpectedVersion` を必須にする。Store は旧版の一致を同じ UPDATE の WHERE に置き、その文の SET で版を1進める。旧版が合わない0行更新は `SAVE_EXPECTED_STATE_CONFLICT`、版を渡さない更新は `SAVE_PG_VERSION_REQUIRED` で、どちらも書かない。版が合い、送った値がすべて保存値と同じ更新は、行をロックするだけで書かず、版も進めない。版列を通常の変更欄や expected state として渡すことは拒否する。
- 削除で `ExpectedState`・`ExpectedNullState`・`ExpectedVersion` を渡すと、キーと同じ DELETE の WHERE で比べる。合わなければ `SAVE_EXPECTED_STATE_CONFLICT` で、何も消さない。版列を宣言したマッピングでは、更新と同じく版が必須で、渡さない削除は `SAVE_PG_VERSION_REQUIRED` で拒否する。版列がなければ、キーだけで削除できる。版列を宣言しないマッピングに版を渡すと `SAVE_PG_VERSION_NOT_DECLARED` で拒否する。
- `Save` は意味の `immutable` を検査しない。直接呼ぶ側は、先に `PostgresStore.CheckImmutableChange` を呼び、版か読んだ値も事前条件で渡す。比べ方と、判定から書込みまでの隙間は[属性操作契約 §3.4](../../plan/design/ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)にある。
- `char(n)` の列は、末尾の空白を除いて読み、比べる。規則は[型と保存の対応 §7.9](../../plan/design/STANDARD_TYPE_STORAGE_CORRESPONDENCE_2026-12.md)にある。
- 制約はDBが執行する。一意違反は業務拒否 `RECORD_EXISTS`、更新・削除が0行なら `RECORD_MISSING`、それ以外の制約違反（SQLSTATEのクラス23：必須・外部キー・検査・排他）は業務拒否の `SAVE_PG_WRITE_FAILED` として扱う。値が列に入らない、ロック、接続、DBの権限不足は、同じ `SAVE_PG_WRITE_FAILED` でも技術障害になる。呼ぶ側はコードだけで決めず、`Kind()` で区別する。

実DBでの検収は `internal/saveunit/postgres_pg_test.go`（`TEI_SAVEUNIT_PG_DSN`）が行う。DSN未設定ならSKIPし、SKIPを成功とみなさない。

### 明細の集合の照合（`detailGuard digest`）

画面に表示した時と、保存の取引の中で照合する時とで、対応付けた明細の内容が違えば断る守り。照合した後の変更は対象に入らない。明細を書かず見出しだけを変える保存（承認など）でも使える。

1. 画面は、明細と要約値を同じ読取り（同じスナップショット）で受け取る。後から要約値だけを読み直すと、画面に無い変更を見逃す。
2. 保存は、読取り確定（READ COMMITTED）の取引で、見出しの行を `FOR UPDATE` でロックする。
3. 次の文で明細を読み、要約値を作り直して `RelationChange.ExpectedDetailDigest` と比べる。違えば `SAVE_DETAIL_DIGEST_CONFLICT` で、何も書かない。
4. 同じ取引で書いて確定する。

要約値の計算は [`internal/detaildigest`](../detaildigest/detaildigest.go) の一つだけで、入口によらず同じ値になる。対象は対応付けた全項目である。

| 場面 | 結果 | 確かめる試験 |
| --- | --- | --- |
| 明細の追加・変更・削除・付け替えが、照合の前に確定した | 競合 | `TestHeaderOnlyUpdateComparesTheLinesThatWereShown` |
| 明細の書き手も、先に見出しをロックした。TEIの操作は、下の「明細を書く操作」のとおりこれに当たる | 書き手を待ち、確定した変更を見て競合にする | `TestShownLinesAndATEILineUpdateInProgress`、[`internal/standardadapter`](../standardadapter/collection_digest_lock_pg_test.go) の `TestConcurrentDigestSavesSerializeOnTheParentRow`、参照Hostの `TestTheDeclaredDetailGuardRefusesASaveWhoseDetailSetChangedSinceItWasShown` |
| 書き手が見出しをロックせず、照合の時点で確定していない（TEIの外の書き手） | **待たずに保存が確定する** | `TestShownLinesAndAWriterThatLeavesTheHeaderAlone` |
| 同じ場面で、明細に見出しへの外部キーがあり、明細をこの見出しへ付けた | 書き手を待つ。ただし、外部キーの検査を確定まで遅らせる書き手（`DEFERRABLE` の制約）は、待たずに保存が確定する。外部キーがあっても、明細の値の変更・削除・この見出しから外す変更は待たない | `TestShownLinesAndAnAttachUnderAForeignKey` |
| 明細が変わって元の値に戻った、対応付けていない列だけが変わった | 見つけない | [設計 §11](../../plan/design/MULTI_LEVEL_SAVE_INPUT_DESIGN_2026-12.md#11-ダイジェストの限界とどの守りが必要かの判断材料) |
| `ExpectedDetailDigest` が空 | 照合しない。宣言があるのに要約値が無い要求は、`saveunit` を呼ぶ前に断る | `TestShownDigestLeftOutIsNotRefusedByTheSaveUnit` |

**この守りは、保存した後の明細を固定しない。** 「承認した後は明細を変えない」が必要なら、明細を書くすべての処理が、先に見出しを `FOR UPDATE` でロックし、状態を確かめてから書く。TEIの操作はロックまで行う。これで守れるのは、承認の確定より前に始まった変更を、承認が見逃さないことである。見出しの状態は確かめないので、承認が確定した後の明細の変更は、そのままでは断らない。「承認済みで、明細は見せた内容と違う」状態は、承認の直後に明細を変えれば今も作れる。

**明細を書く操作。** 明細を1行ずつ作る・変える・消すTEIの操作は、書く前に、その明細が属する見出しを `FOR UPDATE` でロックする（`LockGuardedHeaders`）。この保存機構と `internal/standardadapter` の1行の書込みが、同じ処理を使う。

- ロックするのは、その見出しを更新する能力のどれかが `detailGuard` を宣言しているときだけである。宣言のない親子では、関係のない書込みどうしを待たせない。
- 付け替えでは、前の見出しと後の見出しの両方を、キーの順にロックする（逆向きの付け替えどうしが、互いを待ち続けないように）。待つ間に明細が別の見出しへ移っていれば、移った先もロックする。
- どの見出しにも属さない明細には、ロックする相手がない。その明細が、読んだ直後に別の書き手によって見出しへ付いた場合は守れない。
- 明細の一括保存（`save_collection`、`internal/standardadapter`）は、保存する見出しだけをロックする。同じ明細が別の見出しにも属していて、そちらの集合も照合される場合、その見出しはロックしない。照合とすれ違う変更は見逃す。
- キーの順にそろうのは、1行が1つの関係で属する見出しだけである。次の場合は順がそろわず、互いを待つことがある。その時はDBが一方を失敗させ（`40P01`）、失敗した取引は何も残さない。
  - 照合される見出しが2種類以上あるか、同じ見出しへの関係が2つ以上ある（関係の宣言の順にロックし、一括保存ともそろえていない）。
  - 1つの保存が、複数の見出しの明細を書く（変更の順にロックする）。
  - ロックを待つ間に、明細が別の見出しへ移った。
  - 1つの保存が、同じ見出しへ先に弱いロックを取ってから、その明細を書く（先に見出しを更新する、または見出しを外部キーで参照する別の行を加える）。要約値を述べる保存は、先に `FOR UPDATE` を取るので当たらない。
- `40P01` と、見出しの更新権限が無い時の `42501` は、この保存機構では `SAVE_PG_WRITE_FAILED` になる。
- 保存の取引の始めに走る確認（`UnitOfWork` の `checks`。権限の再確認）は、見出しより先に走る。**その確認で明細の行をロックしない。** 明細を持って見出しを待つので、見出し、明細の順に書く操作と互いを待つ（`40P01`）。ロックせずに読むか、見出しの行をロックするなら起きない。確認がロックした行は、見出しを待つ間も確定まで放さない。
- DBの利用者には、見出しの表の更新権限が要る（`FOR UPDATE` の条件）。行ロックのないSQLiteでは何もしない。

呼ぶ側の前提は次の二つ。

- **分離のレベル**：`ReadCommittedUnitOfWork` で始める。REPEATABLE READ以上では、ロックを待った後も待つ前の明細を読む。接続の既定が `read committed` でなければ、`CheckDefaultIsolation` が起動時に、`ReadCommittedUnitOfWork` が保存のたびに `ENVIRONMENT_PREREQUISITE_MISMATCH` で断る。保存ごとにも見るのは、接続を結び直すと既定が変わりうるためである。
- **比べる関係**：見出しだけを変える操作は関係を名指さないので、見出しの「多」の関係がちょうど一つでなければ断る（`semantic.GuardedDetailRelation`）。

### DBアダプタの実装指針

実際のDBアダプタ（PostgreSQL, SQLite等）は以下の責務を持つ:

1. `ApplyChanges` 内でトランザクションを管理
2. `PlanResult.Order` に従って親→子の順で INSERT/UPDATE/DELETE を実行
3. 複合キーを WHERE 句として使用。更新・削除のキーが2行以上に一致したら（事前条件で1行に絞られた場合も）、宣言したキーが実表で一意でないので `SAVE_PG_KEY_NOT_UNIQUE` で拒否し、単位全体を戻す
4. 外部キー制約に応じた `ON DELETE CASCADE/RESTRICT` の処理
5. 制約違反・一意性違反を `SaveError` として報告
6. `ExpectedVersion`・`ExpectedState`・`ExpectedNullState` を書込みと同じ文の条件で比べる。比べられない事前条件は、無視せず拒否する

## テスト

```bash
go test ./internal/saveunit -count=1 -v
```

### テストケース一覧

| テスト | 内容 |
|--------|------|
| `TestPlannerOrdersParentBeforeChildren` | 親が子より先に保存される |
| `TestPlannerRejectsDependencyCycles` | 循環依存を検出して拒否 |
| `TestSaveUnitPreservesMissingVersusNullVersusDelete` | Value/SetNull/Delete/Unchanged の区別 |
| `TestSaveUnitDoesNotLoseUnspecifiedFields` | 未指定フィールドの保持 |
| `TestSaveUnitRejectsEmptySetReplacement` | 空集合置換の拒否 |
| `TestSaveUnitRollsBackOnMidSaveFailure` | 途中失敗時のロールバック |
| `TestSaveUnitRetriesTransientFailure` | 過渡的失敗の再試行 |
| `TestSaveUnitNeverRepeatsAnUnknownOutcome` | 結果の分からない保存は、回数の設定があってもやり直さない |
| `TestSaveUnitOptimisticConflictViaHook` | 楽観的競合の検出 |
| `TestSaveUnitBeforeAfterHooksRunAroundCommit` | Before/Afterフックの実行 |
| `TestSaveUnitRollsBackOnHookFailure` | フック拒否時のロールバック |
| `TestPlannerOrdersCompositeKeyChildren` | 複合キーの子の順序 |
| `TestSaveUnitCompositeKeyUpdatePreservesUnspecifiedFields` | 複合キー部分更新の保持 |

## Owner受理が必要な事項

[plan/issues/SAVEUNIT_OWNER_ACCEPTANCE_ITEMS_2026-11.md](../../plan/issues/SAVEUNIT_OWNER_ACCEPTANCE_ITEMS_2026-11.md) を参照。
