// 証跡観測用の鍵生成。署名の入口は鍵を生成しない（利用者の運用）ので、
// 観測では ed25519 の鍵対をここで作り、秘密鍵をファイルへ、公開鍵を標準出力へ
// 書く。製品CLIには手書きの鍵を渡さない。
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: keygen <private-key-file>")
		os.Exit(2)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(os.Args[1], []byte(hex.EncodeToString(priv.Seed())+"\n"), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(hex.EncodeToString(pub))
}
