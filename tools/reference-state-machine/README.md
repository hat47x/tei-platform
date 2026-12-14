# reference-state-machine（状態・イベント分野の演算）

facet カタログの状態・イベント族（DSF-10、`tools/reference-facet-structure-check`）に対応する**参照実装**です。宣言した状態機械に対してイベント列を検証し、宣言されていない遷移を位置付きで拒否します。

```powershell
go test ./tools/reference-state-machine/ -count=1
```

## 設計の要点

1. **宣言した遷移だけが許された移動。** 宣言の無いイベントはそれらしい行き先へ振り分けず、位置付きで拒否する。
2. **拒否されたイベントは状態を動かさない。** 以降の検証は宣言どおり続行し、呼出し元は 1 回の走査ですべての問題を見る。
3. **拒否コードの閉集合。** 2 つの拒否の意味を区別する:

| コード | 意味 |
| --- | --- |
| `UNKNOWN_EVENT` | イベント自体が機械に宣言されていない |
| `UNDECLARED_TRANSITION` | イベントは宣言済みだが現状態からの遷移が無い |
| `UNKNOWN_FROM_STATE` | 現状態が機械に宣言されていない |

## 手計算の独立 Expected

宣言機械: states={draft, submitted, approved}、events={submit, approve, reject}、submit: draft→submitted、approve: submitted→approved、reject: submitted→draft、initial=draft

- `submit, approve` → 2 手受理、final=approved
- `approve, submit` → 1 手拒否（draft に approve の遷移は無い）、final=submitted
- `cancel` → 1 手拒否（`UNKNOWN_EVENT`）、final=draft
- `submit, reject, submit` → 3 手受理、final=submitted（ループの閉鎖）
- `approve, cancel, submit` → 拒否 2 件が各位置（0, 1）を保持

## していないこと

- 実Provider・実DB・実画面
- 遷移のガード条件・履歴状態・並列状態
- facet カタログの facet descriptor からの状態機械の自動生成
