// Package auth reúne tokens, senhas, limite de tentativas de login e o IP do visitante.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// NovoToken gera um token aleatório de 32 bytes (crypto/rand) e o hash para guardar no banco.
// O token em si nunca deve ser guardado, só o hash.
func NovoToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken devolve o SHA-256 do token em hexadecimal.
func HashToken(token string) string {
	soma := sha256.Sum256([]byte(token))
	return hex.EncodeToString(soma[:])
}
