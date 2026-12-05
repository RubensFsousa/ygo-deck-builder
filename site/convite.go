package site

import (
	"errors"
	"net/http"
	"regexp"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

const (
	msgConviteInvalido = "Este link não vale mais. Peça um novo a quem te convidou."
	msgNomeEmUso       = "Esse nome já está em uso."
	msgNomeInvalido    = "O nome deve ter de 3 a 32 caracteres, com letras, números, ponto, sublinhado ou hífen."
	msgConfirmacao     = "A confirmação da senha não confere."
)

var reNome = regexp.MustCompile(`^[A-Za-z0-9._-]{3,32}$`)

type dadosConvite struct {
	Base
	Token     string
	Redefinir bool
	NomeConta string // conta cuja senha está sendo redefinida
	Nome      string // nome digitado
	Erro      string
}

// conviteValido acha o convite pelo token e confere se está pendente.
// Em caso contrário já responde 404 e devolve ok=false.
func (s *servidor) conviteValido(w http.ResponseWriter, r *http.Request) (store.Convite, string, bool) {
	hash := auth.HashToken(r.PathValue("token"))
	c, err := s.db.ConvitePorToken(r.Context(), hash)
	if err != nil {
		if !errors.Is(err, store.ErrNaoEncontrado) {
			s.log.Error("buscar convite", "erro", err)
		}
		s.conviteInvalido(w, r)
		return store.Convite{}, "", false
	}
	if c.Estado(s.cfg.Agora()) != "pendente" {
		s.conviteInvalido(w, r)
		return store.Convite{}, "", false
	}
	return c, hash, true
}

func (s *servidor) conviteInvalido(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusNotFound, "mensagem", dadosMensagem{Base: s.base(r, "Link inválido"), Texto: msgConviteInvalido})
}

func (s *servidor) dadosConvite(r *http.Request, c store.Convite, nome, erro string) (dadosConvite, bool) {
	d := dadosConvite{Base: s.base(r, "Convite"), Token: r.PathValue("token"), Redefinir: c.Tipo == store.TipoRedefinir, Nome: nome, Erro: erro}
	if d.Redefinir {
		u, err := s.db.UsuarioPorID(r.Context(), c.UsuarioID)
		if err != nil {
			s.log.Error("usuário do convite", "erro", err)
			return d, false
		}
		d.NomeConta = u.Nome
		d.Titulo = "Nova senha"
	} else {
		d.Titulo = "Criar conta"
	}
	return d, true
}

func (s *servidor) paginaConvite(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.conviteValido(w, r)
	if !ok {
		return
	}
	d, ok := s.dadosConvite(r, c, "", "")
	if !ok {
		s.conviteInvalido(w, r)
		return
	}
	s.render(w, http.StatusOK, "convite", d)
}

func (s *servidor) usarConvite(w http.ResponseWriter, r *http.Request) {
	c, hash, ok := s.conviteValido(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	nome := r.PostFormValue("nome")
	senha := r.PostFormValue("senha")
	conf := r.PostFormValue("confirmacao")
	redefinir := c.Tipo == store.TipoRedefinir

	erro := func(status int, msg string) {
		d, ok := s.dadosConvite(r, c, nome, msg)
		if !ok {
			s.conviteInvalido(w, r)
			return
		}
		s.render(w, status, "convite", d)
	}
	switch {
	case !redefinir && !reNome.MatchString(nome):
		erro(http.StatusUnprocessableEntity, msgNomeInvalido)
		return
	case auth.ValidarSenha(senha) != nil:
		erro(http.StatusUnprocessableEntity, auth.ValidarSenha(senha).Error())
		return
	case senha != conf:
		erro(http.StatusUnprocessableEntity, msgConfirmacao)
		return
	}
	senhaHash, err := auth.HashSenha(senha)
	if err != nil {
		s.log.Error("hash de senha", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	var u store.Usuario
	if redefinir {
		u, err = s.db.RedefinirSenha(r.Context(), hash, s.cfg.Agora(), senhaHash)
	} else {
		u, err = s.db.UsarConvite(r.Context(), hash, s.cfg.Agora(), nome, senhaHash)
	}
	switch {
	case errors.Is(err, store.ErrNomeEmUso):
		erro(http.StatusUnprocessableEntity, msgNomeEmUso)
		return
	case errors.Is(err, store.ErrConviteInvalido):
		s.conviteInvalido(w, r)
		return
	case err != nil:
		s.log.Error("usar convite", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	if !u.Ativo {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := s.iniciarSessao(w, r, u.ID); err != nil {
		s.log.Error("iniciar sessão", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
