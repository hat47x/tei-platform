# worktree 一覧（片付けてよいかの判断つき）

登録済み worktree を、**片付けてよいか**を判断できる形で一覧します。`git worktree list` だけでは、未コミット変更・base branch への到達・固有 commit 数が分からず、削除してよいかを安全に決められません。

**このツールは読み取り専用です。** 削除・`git worktree prune`・ファイル書込みを一切行いません。一覧と理由を出すだけです。

## 使い方

```bash
# テーブル表示
go run ./tools/reference-worktree-inventory

# JSON（機械可読）
go run ./tools/reference-worktree-inventory -json

# base branch を変える（既定は origin/main）
go run ./tools/reference-worktree-inventory -base origin/feature

# 別のリポジトリを見る
go run ./tools/reference-worktree-inventory -repo ../other-checkout
```

## 判定

1つの worktree が **REMOVABLE** になるのは、次の3つをすべて満たすときだけです。

1. 作業ツリーが clean（追跡・未追跡・無視ファイルの変更がない）
2. HEAD が base branch の祖先（失う commit がない）
3. メイン worktree ではない

それ以外は **KEEP** とし、理由を1行で出します。

| 表示 | 意味 |
| --- | --- |
| `MAIN` | メイン worktree。このツールは削除対象にしません |
| `KEEP` + `N uncommitted change(s)` | 未コミットの変更がある。先に commit か退避が必要 |
| `KEEP` + `N commit(s) not on the base branch` | base に無い commit がある。PR が未統合か、統合先が違う |
| `KEEP` + `HEAD is not an ancestor of the base branch` | HEAD が base に到達していない |
| `REMOVABLE` | clean で、すべての commit が base にある |

## 出力の例

```
DIR VERDICT      DIRTY MERGED BRANCH     PATH
    REMOVABLE    0     true   feat/a     D:/GIT/hat47x/tei-wt-a
    reason: clean, and every commit is already on the base branch
    KEEP         2     true   feat/b     D:/GIT/hat47x/tei-wt-b
    reason: 2 uncommitted change(s)
```

## 片付けの手順

**このツールは削除しません。** 表示された `REMOVABLE` を確認し、[CONTRIBUTING.md](../../CONTRIBUTING.md) の「worktreeを増やしすぎない」に従って、人が次のコマンドを実行します。

```bash
git worktree remove <path>
git worktree prune
```

`KEEP` の worktree は、理由を読んでから判断してください。**未コミット変更のある worktree を `--force` で消すと、その変更は失われます。**

## 注意

- 無視ファイル（`.gitignore` 対象）も変更として数えます。ビルド成果物だけを持つ worktree を clean と誤認しないためです。
- `-base` の既定は `origin/main` です。`git fetch` していないと、既に統合済みの commit が「base に無い」と表示されます。**先に `git fetch origin` を実行してください。**
