package site

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

const (
	validadeConvite       = 7 * 24 * time.Hour
	validadeRedefinicao   = 24 * time.Hour
	msgNaoRevogavel       = "Esse convite não pode mais ser revogado."
	msgDesativarASiMesmo  = "Você não pode desativar a si mesmo."
	msgUltimoAdmin        = "Não dá para desativar o último admin."
	msgConviteNaoExiste   = "Convite não encontrado."
	msgUsuarioNaoExiste   = "Usuário não encontrado."
	rotuloTipoConvite     = "Convite"
	rotuloTipoAdmin       = "Admin"
	rotuloTipoRedefinicao = "Redefinir senha"
)

type linhaConvite struct {
	ID       int64
	Tipo     string
	Estado   string
	Criado   string
	Expira   string
	Revogar  bool // ainda pendente
	ParaNome string
}

type linhaUsuario struct {
	ID     int64
	Nome   string
	Admin  bool
	Ativo  bool
	Criado string
	EhVoce bool
}

type dadosAdmin struct {
	Base
	Convites []linhaConvite
	Usuarios []linhaUsuario
	Link     string // link recém-criado; só existe na resposta que o criou
	LinkPara string // descrição do link (convite ou conta)
	Erro     string
}

func (s *servidor) data(t time.Time) string { return t.In(s.fuso).Format("02/01/2006 15:04") }

func rotuloTipo(t store.TipoConvite) string {
	switch t {
	case store.TipoAdmin:
		return rotuloTipoAdmin
	case store.TipoRedefinir:
		return rotuloTipoRedefinicao
	}
	return rotuloTipoConvite
}

// paginaAdmin monta a página com convites e usuários. link e erro são opcionais.
func (s *servidor) dadosAdmin(r *http.Request, link, linkPara, erro string) (dadosAdmin, error) {
	convites, err := s.db.ListarConvites(r.Context())
	if err != nil {
		return dadosAdmin{}, err
	}
	usuarios, err := s.db.ListarUsuarios(r.Context())
	if err != nil {
		return dadosAdmin{}, err
	}
	agora := s.cfg.Agora()
	eu, _ := s.usuario(r)
	nomes := map[int64]string{}
	d := dadosAdmin{Base: s.base(r, "Administração"), Link: link, LinkPara: linkPara, Erro: erro}
	for _, u := range usuarios {
		nomes[u.ID] = u.Nome
		d.Usuarios = append(d.Usuarios, linhaUsuario{ID: u.ID, Nome: u.Nome, Admin: u.Admin, Ativo: u.Ativo, Criado: s.data(u.CriadoEm), EhVoce: u.ID == eu.ID})
	}
	for _, c := range convites {
		estado := c.Estado(agora)
		d.Convites = append(d.Convites, linhaConvite{
			ID: c.ID, Tipo: rotuloTipo(c.Tipo), Estado: estado, Criado: s.data(c.CriadoEm), Expira: s.data(c.ExpiraEm),
			Revogar: estado == "pendente", ParaNome: nomes[c.UsuarioID],
		})
	}
	return d, nil
}

func (s *servidor) renderAdmin(w http.ResponseWriter, r *http.Request, status int, link, linkPara, erro string) {
	d, err := s.dadosAdmin(r, link, linkPara, erro)
	if err != nil {
		s.log.Error("página admin", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	// o link é mostrado uma única vez: não deixa a resposta em cache.
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, status, "admin", d)
}

func (s *servidor) paginaAdmin(w http.ResponseWriter, r *http.Request) {
	s.renderAdmin(w, r, http.StatusOK, "", "", "")
}

// idDoCaminho lê {id}; não numérico ou não positivo responde 404.
func idDoCaminho(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

func (s *servidor) erroInterno(w http.ResponseWriter, contexto string, err error) {
	s.log.Error(contexto, "erro", err)
	http.Error(w, "Erro interno.", http.StatusInternalServerError)
}

// gerarConvite cria um convite normal (7 dias) e mostra o link uma única vez.
func (s *servidor) gerarConvite(w http.ResponseWriter, r *http.Request) {
	eu, _ := s.usuario(r)
	token, hash, err := auth.NovoToken()
	if err != nil {
		s.erroInterno(w, "novo token", err)
		return
	}
	agora := s.cfg.Agora()
	if _, err := s.db.CriarConvite(r.Context(), store.TipoNormal, hash, eu.ID, 0, agora, agora.Add(validadeConvite)); err != nil {
		s.erroInterno(w, "criar convite", err)
		return
	}
	s.renderAdmin(w, r, http.StatusOK, s.cfg.BaseURL+"/convite/"+token, "Novo convite (vale por 7 dias)", "")
}

func (s *servidor) revogarConvite(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(w, r)
	if !ok {
		return
	}
	switch err := s.db.RevogarConvite(r.Context(), id, s.cfg.Agora()); {
	case errors.Is(err, store.ErrNaoEncontrado):
		http.NotFound(w, r)
	case errors.Is(err, store.ErrConviteInvalido):
		s.renderAdmin(w, r, http.StatusUnprocessableEntity, "", "", msgNaoRevogavel)
	case err != nil:
		s.erroInterno(w, "revogar convite", err)
	default:
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}

// erroDesativar traduz o erro de DefinirAtivo(false) em resposta.
func (s *servidor) erroDesativar(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNaoEncontrado):
		http.NotFound(w, r)
	case errors.Is(err, store.ErrUltimoAdmin):
		s.renderAdmin(w, r, http.StatusUnprocessableEntity, "", "", msgUltimoAdmin)
	default:
		s.erroInterno(w, "desativar usuário", err)
	}
}

func (s *servidor) desativarUsuario(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(w, r)
	if !ok {
		return
	}
	if eu, _ := s.usuario(r); eu.ID == id {
		s.renderAdmin(w, r, http.StatusUnprocessableEntity, "", "", msgDesativarASiMesmo)
		return
	}
	if err := s.db.DefinirAtivo(r.Context(), id, false); err != nil {
		s.erroDesativar(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (s *servidor) reativarUsuario(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(w, r)
	if !ok {
		return
	}
	switch err := s.db.DefinirAtivo(r.Context(), id, true); {
	case errors.Is(err, store.ErrNaoEncontrado):
		http.NotFound(w, r)
	case err != nil:
		s.erroInterno(w, "reativar usuário", err)
	default:
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}

// redefinirSenha cria um link de redefinição (24 h) e mostra uma única vez.
func (s *servidor) redefinirSenha(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(w, r)
	if !ok {
		return
	}
	alvo, err := s.db.UsuarioPorID(r.Context(), id)
	if errors.Is(err, store.ErrNaoEncontrado) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.erroInterno(w, "buscar usuário", err)
		return
	}
	eu, _ := s.usuario(r)
	token, hash, err := auth.NovoToken()
	if err != nil {
		s.erroInterno(w, "novo token", err)
		return
	}
	agora := s.cfg.Agora()
	if _, err := s.db.CriarConvite(r.Context(), store.TipoRedefinir, hash, eu.ID, alvo.ID, agora, agora.Add(validadeRedefinicao)); err != nil {
		s.erroInterno(w, "criar redefinição", err)
		return
	}
	s.renderAdmin(w, r, http.StatusOK, s.cfg.BaseURL+"/convite/"+token, "Redefinição de senha de "+alvo.Nome+" (vale por 24 horas)", "")
}
