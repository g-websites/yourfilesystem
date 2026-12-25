// keygen 生成一对新的 Ed25519 授权签名密钥。
//
// 用法（在 auth 目录下）：
//
//	go run ./cmd/keygen            # 已有密钥时拒绝覆盖
//	go run ./cmd/keygen -force     # 覆盖成新密钥（发过的授权码会全部失效，慎用）
//
// 产物：
//
//	keys/privkey/private.pem   私钥 → 只编进「授权码生成工具」
//	keys/pubkey/public.pem     公钥 → 编进「软件授权工具」（以及将来要接入授权的软件）
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"onlyforyou/auth/core"
)

const (
	privPath  = "keys/privkey/private.pem"
	pubPath   = "keys/pubkey/public.pem"
	privLabel = "私钥（授权码生成工具用，别外传）"
	pubLabel  = "公钥（给要接入授权的软件用，可以公开）"
)

func main() {
	force := flag.Bool("force", false, "覆盖已有的密钥（旧的授权码会全部验不过）")
	flag.Parse()

	if !*force {
		_, e1 := os.Stat(privPath)
		_, e2 := os.Stat(pubPath)
		if e1 == nil || e2 == nil {
			fmt.Println("密钥已经存在，不覆盖。确实要换一对新密钥就加 -force（旧的授权码会全部失效）")
			os.Exit(1)
		}
	}

	pub, priv, err := core.NewKeyPair()
	if err != nil {
		fmt.Println("生成密钥失败：", err)
		os.Exit(1)
	}
	privPEM, err := core.MarshalPrivateKeyPEM(priv)
	if err != nil {
		fmt.Println("导出私钥失败：", err)
		os.Exit(1)
	}
	pubPEM, err := core.MarshalPublicKeyPEM(pub)
	if err != nil {
		fmt.Println("导出公钥失败：", err)
		os.Exit(1)
	}
	for _, pair := range []struct {
		path string
		data []byte
		what string
	}{
		{privPath, privPEM, privLabel},
		{pubPath, pubPEM, pubLabel},
	} {
		if err := os.MkdirAll(filepath.Dir(pair.path), 0o755); err != nil {
			fmt.Println("建目录失败：", err)
			os.Exit(1)
		}
		if err := os.WriteFile(pair.path, pair.data, 0o600); err != nil {
			fmt.Println("写文件失败：", err)
			os.Exit(1)
		}
		fmt.Printf("已写入 %-28s %s\n", pair.path, pair.what)
	}
	sum := sha256.Sum256(pub)
	fmt.Println("公钥指纹（SHA-256）：", hex.EncodeToString(sum[:]))
	fmt.Println("换完密钥记得重新构建两个工具：pwsh -File build.ps1")
}
