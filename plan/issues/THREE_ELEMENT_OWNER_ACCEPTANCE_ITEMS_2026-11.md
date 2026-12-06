# 三要素分析モデル実装：Owner受理が必要な事項と未対応表現

この文書は、`internal/threeelement` パッケージおよび `tei three-element` CLI の実装により到達した現在地点を記録し、Ownerによる業務意味の受理が必要な事項や、未対応の表現を整理する。

## 受理済みの前提

- 三要素分析法はX-TEA Modelerの実装を原典とし、要素は **Data / Function / Business** の三つとする（ADR-0033）。
- 既存の `tei.xeadsource.cross-view/v4` 派生方針は読み取り専用Projectionとして参照するが、本パッケージは独立した標準データモデルを提供する。
- TEI Modeler上での図面編集は将来の標準操作として想定するが、本実装はCLI/機械可読操作を優先する。

## Owner受理が必要な事項

1. **CRUDの语义的解釈**
   - 現実装はCRUDを「宣言された操作」または「FunctionElement.Operationsから派生した操作」として扱う。
   - Business Procedureのライフサイクル遷移（例: 注文の確定→キャンセル）をCRUDのU（Update）へ短絡するかどうかは、Ownerの業務意味に依存する。
   - 関連: #1125, #1129, #3263

2. **同一名称の別要素の取扱い**
   - 同一名称を持つ別要素（例: "Order"という名前のData EntityとFunction）は、安定したIdentity（`kind:id`）で区別する。
   - 図面上の表示名（label）とConfusion防止のためのdisambiguation rulesは、Ownerが受理する必要がある。
   - 関連: #2495, #2497, #2620

3. **複合キーと関数従属性**
   - DataElementは複合キー（`compositeKey`）を保持するが、関数従属性（FD）や候補キーの受理は別途 #1126 の担当。
   - CRUD表生成時に複合キーが参照整合性に与える影響は、Ownerが評価する必要がある。

4. **多重関係・有向関係の意味**
   - DataRelationは`directed`と`kind`（one-to-many, many-to-many等）を持つが、業務上の多重度（cardinality）の解釈はOwnerの受理を要する。
   - 関連: #1126, #2495

5. **Business-ActivityとFunctionの非対称対応**
   - 一つのBusiness Activityが複数Functionを呼び出す場合、また一つのFunctionが複数Activityから使われる場合の対応関係は、業務フローの粒度に依存する。
   - 現実装は宣言された`functionIds`をそのままCrossReference化するが、業務意味での「同じ処理」の識別はOwnerが行う。

## 未対応の表現

1. **グラフ・図面のレイアウト**
   - 本パッケージはモデルの意味構造を保持するが、図面上のレイアウト（位置、色、形状）は持たない。
   - 図面編集はTEI Modelerの将来標準操作として想定し、本実装では範囲外とする。

2. **時点・版の管理**
   - ThreeElementModelは特定の時点や版を識別するフィールドを持たない。版管理はtei-platform全体のWorkspace/World/Source Indexの責任範囲とする。
   - **2026-11-29追記（#6113）**：この限界を散文だけで書かず、`ValidationReport.notCovered` として機械可読に返す。値は閉集合で `value-presence`・`source-position`・`runtime-use`・`disclosure-scope` の4つ。**「報告に無い」ことを「判定した結果、問題が無い」と読ませないため**であり、`ok`／`okScope` が「何を検査したか」を言うのに対し、`notCovered` が「何を検査していないか」を言う。Presence（NULL／欠損／空集合／未取得）とSource位置・版は、この4つのうち前者2つに属し、**三要素モデルへ欄を足すのではなく、型付きインスタンス／読取の層（`internal/semantic/validationeval` の `PresenceReading`／`ValueState` と #1131 の型付きインスタンス）へ属する**ものとして扱う。三重表現の第二正本を作らない。

3. **認可・ロール**
   - BusinessElementの`role`フィールドは文字列として保持するが、認可（Grant）やロール解決（Role Provider）とは独立している。
   - 実行時の権限制御は #951, #1120 の担当。

4. **外部X-TEA/EKIモデルの取込み**
   - 本パッケージはTEI標準データモデルを前提とする。X-TEA/EKIの既存モデルを変換するAdapterは別途設計が必要。

5. **CRUDの網羅性保証**
   - GenerateCRUDTableは宣言されたFunction-Data関係からCRUD表を生成するが、「全ての必要なCRUDが宣言されている」ことを保証するのは静的解析の限界である。
   - 不足検出（CRUDGap）はCrossReferenceとの比較による候補提示に留まる。

6. **読まれない宣言（2026-11-30追記、#6212・#6217・#6222）**
   - モデル文書に書けるのに、このパッケージの非テストコードから読まれず、応答にも出ない欄がある。**宣言が黙って無視される**と、著者は「書いたのに反映されていない」ことを知らない。
   - **既に対処した欄**:
     - `Effect`: 語彙外の値で `UNKNOWN_MODEL_EFFECT`（warning）。語彙は `read-only` だけ（write 効果を評価する読者が居ないため）。
     - `DataAttribute.Type` が空: `EMPTY_ATTRIBUTE_TYPE`（warning）。
     - `DataAttribute.Key` と `Nullable` の同時真: `NULLABLE_KEY_ATTRIBUTE`（warning）。
     - **語彙外の値（PR #6268）**: `DataAttribute.Type`・`BusinessElement.Role`・`CRUDDefinition.Source` を閉集合にし、語彙外で `UNKNOWN_ATTRIBUTE_TYPE`・`UNKNOWN_BUSINESS_ROLE`・`UNKNOWN_CRUD_SOURCE`（いずれも warning）。**この3語彙はかつて「未判定」だったが、いまは閉集合として検査されている**（下の「判断が要る点」から移した）。
   - **未対処で残る欄**: `DataAttribute.Name`、`DataRelation.Name`、`BusinessActivity.Description`、`ThreeElementModel.Description`、`ThreeElementModel.Diagnostics`。いずれも表示専用または保存専用で、`Key`/`Nullable` のような**組み合わせで意味が変わる組を持たない**ため、優先度を低く見て別Issueへ送る。`Diagnostics` は**保存値を写さず毎回計算する**方針（`internal/documentdraft/diagram.go` のコメント）であり、保存欄を読まないことは欠陥ではない。
   - **判断が要る点**:
     - `type` の語彙は**閉集合として実装済み**（`dataAttributeTypeList` の8値、PR #6268）。残る判断は #1126 の担当で、**その値域が正しいか（必須化して error へ上げるか）**である。「閉集合にするか自由記述にするか」はもう決まっている。
     - `type` 未宣言を warning にしたため、repo 外の型を書いていないモデルに警告が付く。三要素モデルの型宣言を必須とするかは仕様に明記されていない。
     - 語彙外の `Effect` を warning にしたため、`warningCount == 0` を前提にする Consumer があると影響を受ける。

7. **自己記述コーパスが返した不足（2026-12-01追記）**
   - `testdata/three-element/tei-self-model/` の自己記述（Data 28 / Function 9 / Business 3）を実装と相互検証した結果、**実装・自己記述・文書の側に次の不足が見つかり、すべて還元済み**。
   - **語彙が散文だった**: `okScope` の4値を5箇所に文字列で書き分けていた。package 定数と `OKScopes()` にし、**全値が実際にサブコマンドから出る**ことを検査する（PR #6400）。
   - **意味の限定が欠けていた**: `diff` に `okScope` が無く、`ok:true` が「入力が健全」と読めた。`comparison-produced-only` と `inputProblems` を足した（PR #6371）。`rea` の3サブコマンドも同様に限定した（PR #6415）。
   - **応答に載る型を宣言していなかった**: `validate` は `diagnosticDeclaration` を、`crud-snapshot` は `crudFactOccurrence` を、`crud-cell` は `crudTableRow` を Read と宣言していなかった（PR #6456）。応答の要素型まで実行照合で突き合わせる検査を足した（PR #6451）。
   - **「read-only」の範囲が無限定だった**: `rea-intake`・`rea-candidates` は `-output` でファイルを書く。モデルの `authorityLimits` と説明文に範囲を記した（PR #6434）。
   - **公開文書が実装より古かった**: 属性型5値→8値、診断コード35→38、`MODEL_INVALID` と終了コード1（実装に無い）、`crudSnapshotProjection` の `schemaVersion`（実装は持つ）。終了コードは0と2だけであることを契約と利用者手順の両方に記した（PR #6324・#6337・#6442・#6445）。
   - **Owner が判断すべき残り**: これらはいずれも「実装と記述の一致」であり、**業務意味の受理ではない**。`ok`／`notCovered`／`inputProblems` の読み方が業務上それで足りるかは、下の「次のステップ」で Owner が受理する。

8. **`crossReferences` は、いまは「宣言」であって投影の入力ではない（2026-12-01追記、#6472）**
   - モデル文書の `crossReferences` は**どこでも投影の入力になっていない**。`cross-reference` の4配列は `Function.Operations`・`BusinessElement.Activities.FunctionIDs`・`DataElement.Relations` から導出し、宣言は読まない。宣言を読むのは端点検査（`UNKNOWN_CROSS_REF_*`）・`unusedData` の使用判定・`diff` の配列比較・`crud-gaps` が使う `GenerateCRUDGaps` だけである。
   - **宣言したが出ないことは、いまは `DECLARED_CROSS_REF_NOT_PROJECTED`（warning）で名指す**（PR #6505）。端点が解決するのに導出されない宣言だけを対象にし、端点未解決は従来どおり `UNKNOWN_CROSS_REF_FROM/TO` が名指す。
   - **図は逆に宣言をそのまま写す**（`tei model document-draft -document-kind three-element-diagram`）。同じモデルで図8辺・`cross-reference` 82件と数が違うのは、**「宣言」と「含意」という別の問い**に答えているためである（PR #6495）。
   - **Owner が決めること**: `crossReferences` を (a) 投影の入力にする（宣言と導出を併記し、食い違えば `conflictingDeclarations` のように両方見せる）、(b) 別層の記録として「このコマンドは読まない」と確定する、(c) 図だけが読む現状を正式な分担として受理する、のいずれか。**現状は (c) に近いが、受理はまだない。**
   - あわせて、**投影に出ない宣言が `unusedData` では「使用済み」と数えられる**（§29.1 の「参照0件 ≠ 未使用」の逆向きで、「参照がある ≠ 投影されている」）。この数え方を変えるかも上の判断に含まれる。

## 次のステップ

- [ ] Ownerによる上記事項の受理
- [ ] #3263（三視点Diagram/CRUD製品受入）への接続
- [ ] #1124（統合モデラー）との編集経路統合
- [ ] #1125（業務手順）とのfunction mapping粒度調整
- [ ] #1126（Data/Relation）との複合キー・FD統合
- [ ] 自己記述の読み方（`ok`／`okScope`／`notCovered`／`inputProblems`）が業務上十分か
- [ ] `crossReferences` を投影の入力にするか、別層の記録として確定するか、図だけが読む現状を受理するか（#6472）
- [ ] 自己記述の `nullable` が「キーが丸ごと消える」（`omitempty`）と「キーは在り値が `null`」の**2種類の無さを1語で表している**。Consumer は版の差とデータの無さを取り違える。2語に分けるか、`omitempty` を外して全欄を常に書くか、現状を「キーと値の両方を区別して読む」と明記して受理するか（#6676）
- [x] CLI から到達しない公開型（`CRUDGap`・`ModelChangeImpact`）を製品面へ出すか、実装から外すか — **決着済み**: `crud-gaps` が `CRUDGap` を `gaps[]` として、`impact` が `ModelChangeImpact` を `impacts[]` として返すようになり、どちらも製品面に出る。自己記述も `crudGapProjection`・`changeImpact` として記述する（型照合テストが要求する）。
