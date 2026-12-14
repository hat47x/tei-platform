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
| `container` | 登録worktreeを**配下に持つ**親ディレクトリ | 置いてよい |
| `clone` | origin がこのリポジトリと同じで、worktreeとして登録されていない | **違反** |
| `other` | origin が別のリポジトリ | 置いてよい |
| `documented` | ワークスペース `README.md` が名前を挙げる直下の置き場 | 置いてよい |
| `localstate` | `.git` の無いドットディレクトリ（道具・キャッシュ・検疫） | 報告のみ（違反ではない） |
| `scratch` | `.git` が無い、または origin の無いGit（可視名） | **違反** |
| `file` | 直下のばらけたファイル（案内と恒久記録を除く） | **違反** |

**`container` を違反にしない理由。** ワークスペースはworktreeを親ディレクトリ（`tei-coord` や `tei-historical-runner-*`）の下にまとめるので、その親自身はcheckoutではありません。親をscratchと判定すると、親が持つworktreeを壊す移動を助言することになります。判定はworktree登録から導き、名前に依存しません。

**ドットディレクトリを `localstate` にする理由。** `.gotmp`・`.stage`・`.tmp`・`.dsh-tools`・`.yomiyasu` などは道具の設定・ビルドの一時物・検疫で、`.git` や `.scratch/` と同じ「直下に置くローカル状態」の慣習です。**報告はする**（表とJSONに出る）が、`.scratch/` へ移す対象ではありません。**可視名で `.git` の無いディレクトリは `scratch` のまま違反**なので、この免除で片付けの信号は消えません。

**恒久記録 `TEI_REPO_HYGIENE_<日付>.md` を違反にしない理由。** 到着したエージェントが読む記録で、規則の説明そのものが入ります。移動を助言すると、説明を読めなくします（`README.md` の免除と同じ根拠）。

**`documented` を違反にしない理由。** ワークスペースの `README.md` は「直下に何を置くか」を書いた案内で、そこに `<名前>/` として挙がる置き場は**ワークスペースが認めた置き場**です（Git 管理外の研究プロジェクトなど）。判定は README の本文を根拠にするので、プロジェクト名を決め打ちする一覧は要りません。README が無い場合はこの分類は付かず、従来どおり `scratch` のままです。

**ドット以外の親でも、登録worktreeを持てば `container` です。** 判定は名前ではなく登録の事実なので、`tei-coord` のような任意の名前が対象になります。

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
