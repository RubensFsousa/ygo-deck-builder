package auth

import (
	"errors"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	// SenhaMinima é o tamanho mínimo da senha, em caracteres (runas).
	SenhaMinima = 10
	// SenhaMaximaBytes é o limite do bcrypt, em bytes.
	SenhaMaximaBytes = 72
)

var (
	ErrSenhaCurta = errors.New("A senha precisa ter pelo menos 10 caracteres.")
	ErrSenhaLonga = errors.New("A senha passa de 72 bytes.")
)

// ValidarSenha confere o mínimo (em runas) e o máximo (em bytes) da senha.
func ValidarSenha(senha string) error {
	if utf8.RuneCountInString(senha) < SenhaMinima {
		return ErrSenhaCurta
	}
	if len(senha) > SenhaMaximaBytes {
		return ErrSenhaLonga
	}
	return nil
}

// HashSenha gera o hash bcrypt da senha.
func HashSenha(senha string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// ConferirSenha compara a senha com o hash em tempo constante.
func ConferirSenha(hash, senha string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(senha)) == nil
}
