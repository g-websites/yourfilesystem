// Package privkey 把授权私钥编进「授权码生成工具」。
//
// 只给生成工具用：这个包绝不能被「软件授权工具」或其它要发给用户的软件引用，
// 否则私钥会跟着 exe 一起发出去。
package privkey

import (
	"crypto/ed25519"
	_ "embed"

	"onlyforyou/auth/core"
)

//go:embed private.pem
var pemBytes []byte

// Key 解出内置的 Ed25519 私钥。
func Key() (ed25519.PrivateKey, error) {
	return core.ParsePrivateKeyPEM(pemBytes)
}
