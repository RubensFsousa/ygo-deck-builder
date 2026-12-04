package auth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNovoToken(t *testing.T) {
	tok, hash, err := NovoToken()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token inválido: len=%d err=%v", len(raw), err)
	}
	if hash != HashToken(tok) || len(hash) != 64 {
		t.Errorf("hash inesperado: %q", hash)
	}
	tok2, _, _ := NovoToken()
	if tok == tok2 {
		t.Error("tokens iguais")
	}
}

func TestSenha(t *testing.T) {
	if err := ValidarSenha("123456789"); !errors.Is(err, ErrSenhaCurta) {
		t.Errorf("esperava ErrSenhaCurta, veio %v", err)
	}
	if err := ValidarSenha("áéíóúçãõâê"); err != nil {
		t.Errorf("20 bytes e 10 runas deveriam passar: %v", err)
	}
	if err := ValidarSenha(strings.Repeat("a", 73)); !errors.Is(err, ErrSenhaLonga) {
		t.Errorf("esperava ErrSenhaLonga, veio %v", err)
	}
	if err := ValidarSenha(strings.Repeat("a", 72)); err != nil {
		t.Errorf("72 bytes deveriam passar: %v", err)
	}
	h, err := HashSenha("senha-correta-123")
	if err != nil {
		t.Fatal(err)
	}
	if !ConferirSenha(h, "senha-correta-123") {
		t.Error("senha certa falhou")
	}
	if ConferirSenha(h, "outra-senha-123") {
		t.Error("senha errada passou")
	}
	if ConferirSenha("lixo", "x") {
		t.Error("hash inválido passou")
	}
}

func TestLimitador(t *testing.T) {
	agora := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := NovoLimitadorLogin(func() time.Time { return agora })
	for i := 0; i < 4; i++ {
		l.RegistrarFalha("1.1.1.1")
	}
	if l.Bloqueado("1.1.1.1") {
		t.Fatal("4 falhas não deveriam bloquear")
	}
	l.RegistrarFalha("1.1.1.1")
	if !l.Bloqueado("1.1.1.1") {
		t.Fatal("5ª falha deveria bloquear")
	}
	if l.Bloqueado("2.2.2.2") {
		t.Error("outro IP afetado")
	}
	agora = agora.Add(14 * time.Minute)
	if !l.Bloqueado("1.1.1.1") {
		t.Error("com 14 min ainda deveria estar bloqueado")
	}
	agora = agora.Add(time.Minute)
	if l.Bloqueado("1.1.1.1") {
		t.Error("com 15 min deveria liberar")
	}
	if len(l.ips) != 0 {
		t.Errorf("entradas deveriam ser descartadas: %d", len(l.ips))
	}

	// falhas espalhadas
	for i := 0; i < 6; i++ {
		l.RegistrarFalha("3.3.3.3")
		agora = agora.Add(4 * time.Minute)
	}
	if l.Bloqueado("3.3.3.3") {
		t.Error("falhas espalhadas não deveriam bloquear")
	}

	// Limpar
	for i := 0; i < 5; i++ {
		l.RegistrarFalha("4.4.4.4")
	}
	l.Limpar("4.4.4.4")
	if l.Bloqueado("4.4.4.4") {
		t.Error("Limpar deveria zerar")
	}
}

func TestIPDoVisitante(t *testing.T) {
	novo := func(cf, xff string) *http.Request {
		r, _ := http.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.1:5000"
		if cf != "" {
			r.Header.Set("CF-Connecting-IP", cf)
		}
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}
	casos := []struct {
		nome, modo, cf, xff, want string
	}{
		{"vazio ignora", "", "203.0.113.9", "1.1.1.1", "10.0.0.1"},
		{"cloudflare", "cloudflare", "203.0.113.9", "", "203.0.113.9"},
		{"cloudflare sem cabeçalho", "cloudflare", "", "", "10.0.0.1"},
		{"cloudflare inválido", "cloudflare", "lixo", "", "10.0.0.1"},
		{"traefik", "traefik", "", "1.1.1.1, 198.51.100.7", "198.51.100.7"},
		{"traefik sem cabeçalho", "traefik", "", "", "10.0.0.1"},
		{"traefik inválido", "traefik", "", "1.1.1.1, lixo", "10.0.0.1"},
	}
	for _, c := range casos {
		if got := IPDoVisitante(novo(c.cf, c.xff), c.modo); got != c.want {
			t.Errorf("%s: %q, esperava %q", c.nome, got, c.want)
		}
	}
	r := novo("", "")
	r.RemoteAddr = "10.0.0.2"
	if got := IPDoVisitante(r, ""); got != "10.0.0.2" {
		t.Errorf("sem porta: %q", got)
	}
}

func TestIPTraefikVariasLinhas(t *testing.T) {
	r, _ := http.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5000"
	r.Header.Add("X-Forwarded-For", "9.9.9.9")
	r.Header.Add("X-Forwarded-For", "1.1.1.1, 198.51.100.7")
	if got := IPDoVisitante(r, "traefik"); got != "198.51.100.7" {
		t.Errorf("got %q", got)
	}
}

func TestLimitadorVarreIPsOciosos(t *testing.T) {
	agora := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := NovoLimitadorLogin(func() time.Time { return agora })
	for i := 0; i < 100; i++ {
		l.RegistrarFalha(fmt.Sprintf("2001:db8::%d", i))
	}
	if len(l.ips) != 100 {
		t.Fatalf("esperava 100 entradas, tem %d", len(l.ips))
	}
	agora = agora.Add(16 * time.Minute)
	l.Bloqueado("outro")
	if len(l.ips) != 0 {
		t.Errorf("mapa deveria estar vazio, tem %d", len(l.ips))
	}
}
