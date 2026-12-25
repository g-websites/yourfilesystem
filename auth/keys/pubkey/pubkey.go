// Package pubkey 把授权公钥编进「软件授权工具」。
// 公钥可以公开：它只能验签，签不出新的授权码。
package pubkey

import (
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"

	"onlyforyou/auth/core"
)

//go:embed public.pem
var pemBytes []byte

// Key 解出内置的 Ed25519 公钥。
func Key() (ed25519.PublicKey, error) {
	return core.ParsePublicKeyPEM(pemBytes)
}

// Fingerprint 公钥指纹（SHA-256 十六进制），给人核对两边是不是同一对钥匙。
func Fingerprint() string {
	k, err := Key()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(k)
	return hex.EncodeToString(sum[:])
}
