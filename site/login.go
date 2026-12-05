package site

import (
	"errors"
	"net/http"
	"sync"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

// maxFormBytes limita o corpo dos formulários pequenos (login e convite).
const maxFormBytes = 16 << 10

const (
	msgLoginInvalido = "Usuário ou senha inválidos."
	msgBloqueio      = "Muitas tentativas. Tente de novo em 15 minutos."
)

// hashFalso é um hash bcrypt fixo (calculado uma vez) para gastar o mesmo tempo
// quando o usuário não existe.
var hashFalso = sync.OnceValue(func() string {
	h, err := auth.HashSenha("senha-que-ninguem-usa")
	if err != nil {
		panic(err)
	}
	return h
})

type dadosLogin struct {
	Base
	Erro string
	Nome string
}

func (s *servidor) paginaLogin(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "login", dadosLogin{Base: s.base(r, "Entrar")})
}

func (s *servidor) entrar(w http.ResponseWriter, r *http.Request) {
	ip := auth.IPDoVisitante(r, s.cfg.TrustedProxy)
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	nome := r.PostFormValue("nome")
	falha := func(status int, msg string) {
		s.render(w, status, "login", dadosLogin{Base: s.base(r, "Entrar"), Erro: msg, Nome: nome})
	}
	// O bloqueio vem antes de qualquer conferência de senha.
	if s.limitador.Bloqueado(ip) {
		falha(http.StatusTooManyRequests, msgBloqueio)
		return
	}
	senha := r.PostFormValue("senha")
	u, err := s.db.UsuarioPorNome(r.Context(), nome)
	if err != nil && !errors.Is(err, store.ErrNaoEncontrado) {
		s.log.Error("buscar usuário", "erro", err)
		s.render(w, http.StatusInternalServerError, "mensagem", dadosMensagem{Base: s.base(r, "Erro"), Texto: "Algo deu errado. Tente de novo em instantes."})
		return
	}
	hash := hashFalso()
	if err == nil {
		hash = u.SenhaHash
	}
	certa := auth.ConferirSenha(hash, senha)
	if err != nil || !certa || !u.Ativo {
		s.limitador.RegistrarFalha(ip)
		falha(http.StatusUnauthorized, msgLoginInvalido)
		return
	}
	s.limitador.Limpar(ip)
	if err := s.iniciarSessao(w, r, u.ID); err != nil {
		s.log.Error("iniciar sessão", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
