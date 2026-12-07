# ワークスペース直下の分類（リポジトリとscratchの区別）

リポジトリの親ディレクトリ（ワークスペース直下）を、**Gitの実体で分類**します。名前ではなくメタデータで判定するので、「このディレクトリはリポジトリか、scratchか」を開いて確かめなくても分かります。

**このツールは読み取り専用です。** 削除・`git worktree prune`・ファイル書込みを一切行いません。分類と理由を出すだけです。

## なぜ要るか

ワークスペース直下には全セッションの置き場が集まります。実測した1つのワークスペースは160エントリを持ち、うち74が同一GitHubリポジトリのworktree/clone、30がGit管理外のscratch、62がばらけたファイルでした。**名前を見ても区別がつかない**ため、目当てのリポジトリを探すのに1つずつ開く必要がありました。

## 使い方

```bash
# テーブル表示（種別ごとの件数と理由）
go run ./tools/reference-workspace-layout

# JSON（機械可読）
go run ./tools/reference-workspace-layout -json

# 規則違反があれば exit 1
go run ./tools/reference-workspace-layout -strict

# 別のワークスペースを見る
go run ./tools/reference-workspace-layout -workspace D:/GIT/other
```

## 種別

| 種別 | 判定 | 規則 |
| --- | --- | --- |
| `repo` | `git worktree list` のメインworktree | 対象外 |
| `worktree` | このリポジトリが登録しているworktree | 置いてよい |
| `clone` | origin がこのリポジトリと同じで、worktreeとして登録されていない | **違反** |
| `other` | origin が別のリポジトリ | 置いてよい |
| `scratch` | `.git` が無い、または origin の無いGit | **違反** |
| `file` | 直下のばらけたファイル | **違反** |

**`clone` を違反にする理由。** worktreeは同じブランチを同時にcheckoutできませんが、cloneはできます。同じブランチの2つのcloneを両方編集すると、片方の変更が失われます。

**`other` を違反にしない理由。** 別プロジェクトはDetritusではなく、そのプロジェクトのものだからです。人が置くかどうかを決めます。

**`.scratch/` 自体は違反にしません。** 他のscratchを移す先だからです（この免除が無いと、`.scratch/` を `.scratch/` へ移せという実行できない助言になります）。

**ワークスペース直下の `README.md` も違反にしません。** 到着したエージェントが「どれがリポジトリか」を、1つも開かずに知るための案内だからです。この免除が無いと、案内を `.scratch/` へ移せという助言になり、案内そのものが消えます。

判定は origin URL を正規化して比べるため、HTTPS と SSH のどちらのcloneも同じリポジトリとして認識します（`-json` の `remote` で確認できます）。

## 片付けの手順

**このツールは削除しません。** `scratch` と `file` は `.scratch/` へ移します。

```bash
mkdir -p ../.scratch
mv ../<scratch-dir> ../<file> ../.scratch/
```

`clone` は削除する前に、**中身が全て main にあることを確認**してください。`tools/reference-worktree-inventory` は worktree の判定を行いますが、clone は対象外です。clone の HEAD が `origin/main` の祖先か、`git -C <clone> status --porcelain` が空かを人が確認します。

## 限界

- **別リポジトリが要るかどうか**は判定しません（`other` は違反にしない）。
- **`.scratch/` の中身**は判定しません。scratchは使い捨てなので、中の規則はありません。
- **登録worktreeが多すぎるかどうか**も判定しません。数ではなく片付けの判断は `reference-worktree-inventory` に委ねます。
- **シンボリックリンクのリンク先**がGitリポジトリでも、リンク自体はリンク先の種別で分類します（`os.Stat` で辿るため）。
