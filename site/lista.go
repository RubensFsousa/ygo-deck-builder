package site

import (
	"errors"
	"net/http"
	"strings"

	"ygo-deck-maker/cards"
	"ygo-deck-maker/deck"
)

const (
	maxListaBytes   = 64 << 10 // limite do campo lista
	maxCorpoBytes   = 72 << 10 // limite do corpo do POST (lista + outros campos)
	maxSugestoesWeb = 8
	msgListaGrande  = "A lista passa de 64 KB."
	msgDeckGrande   = "O deck passa de 300 cartas."
	msgListaVazia   = "A lista está vazia."
)

// errDeckGrande indica uma lista com mais de maxCartasDeck cartas (ou entradas).
// A checagem vem antes da conferência, que é a parte cara.
var errDeckGrande = errors.New(msgDeckGrande)

// conferencia é o dado do fragmento "conferencia".
type conferencia struct {
	Formato    cards.Formato
	Linhas     []cards.Linha
	Erros      []deck.ErroDeLinha
	Problemas  int  // linhas que não são Encontrada + len(Erros)
	PodeForcar bool // true quando vem do POST /decks
	originais  []string
}

// Original devolve o texto aparado da linha n (a partir de 1) da lista enviada.
func (c conferencia) Original(n int) string {
	if n < 1 || n > len(c.originais) {
		return ""
	}
	return c.originais[n-1]
}

// linhasDaLista separa a lista com as mesmas regras de deck.Parse, para o
// número da linha bater com Entrada.Linha.
func linhasDaLista(lista string) []string {
	linhas := strings.Split(lista, "\n")
	for i, l := range linhas {
		l = strings.TrimSuffix(l, "\r")
		if i == 0 {
			l = strings.TrimPrefix(l, "\ufeff")
		}
		linhas[i] = strings.TrimSpace(l)
	}
	return linhas
}

// conferirLista separa e confere a lista. Devolve errDeckGrande, sem rodar o
// Conferir, se a lista passa de 300 cartas ou de 300 entradas.
func (s *servidor) conferirLista(cat *cards.Catalogo, lista string, f cards.Formato) (conferencia, error) {
	existe := func(n string) bool { _, ok := cat.PorNome(n); return ok }
	entradas, erros := deck.Parse(strings.NewReader(lista), existe)
	total := 0
	for _, e := range entradas {
		total += e.Qtd
	}
	if total > maxCartasDeck || len(entradas) > maxCartasDeck {
		return conferencia{}, errDeckGrande
	}
	c := conferencia{
		Formato:   f,
		Linhas:    cat.Conferir(entradas, f),
		Erros:     erros,
		originais: linhasDaLista(lista),
	}
	c.Problemas = len(erros)
	for _, l := range c.Linhas {
		if l.Situacao != cards.Encontrada {
			c.Problemas++
		}
	}
	return c, nil
}

type dadosInicio struct {
	Base
	MeusDecks dadosMeusDecks
}

func (s *servidor) paginaInicio(w http.ResponseWriter, r *http.Request) {
	u, _ := s.usuario(r)
	decks, err := s.itensDecks(r, u.ID)
	if err != nil {
		s.log.Error("início", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	s.render(w, http.StatusOK, "inicio", dadosInicio{Base: s.base(r, "Início"), MeusDecks: dadosMeusDecks{Decks: decks}})
}

func (s *servidor) erroLista(w http.ResponseWriter, status int, msg string) {
	s.fragmento(w, status, "lista-erro", msg)
}

// catalogoOuErro devolve o catálogo; sem ele, já responde 503.
func (s *servidor) catalogoOuErro(w http.ResponseWriter) *cards.Catalogo {
	cat := s.fonte.Catalogo()
	if cat == nil {
		s.erroLista(w, http.StatusServiceUnavailable, cards.MsgSemCatalogo)
	}
	return cat
}

func (s *servidor) sugestoes(w http.ResponseWriter, r *http.Request) {
	f, ok := cards.FormatoDe(r.URL.Query().Get("formato"))
	if !ok {
		s.erroLista(w, http.StatusBadRequest, "Formato inválido.")
		return
	}
	cat := s.catalogoOuErro(w)
	if cat == nil {
		return
	}
	s.fragmento(w, http.StatusOK, "lista-sugestoes", cat.Sugerir(r.URL.Query().Get("q"), f, maxSugestoesWeb))
}

// lerPedidoLista lê lista e formato do POST e acha o catálogo. Em falha, chama erro
// (413, 400 ou 503) e devolve ok=false.
func (s *servidor) lerPedidoLista(w http.ResponseWriter, r *http.Request, erro func(status int, msg string)) (lista string, f cards.Formato, cat *cards.Catalogo, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCorpoBytes)
	if err := r.ParseForm(); err != nil {
		var grande *http.MaxBytesError
		if errors.As(err, &grande) {
			erro(http.StatusRequestEntityTooLarge, msgListaGrande)
			return
		}
		erro(http.StatusBadRequest, "Pedido inválido.")
		return
	}
	lista = r.PostForm.Get("lista")
	if len(lista) > maxListaBytes {
		erro(http.StatusRequestEntityTooLarge, msgListaGrande)
		return
	}
	f, fok := cards.FormatoDe(r.PostForm.Get("formato"))
	if !fok {
		erro(http.StatusBadRequest, "Formato inválido.")
		return
	}
	cat = s.fonte.Catalogo()
	if cat == nil {
		erro(http.StatusServiceUnavailable, cards.MsgSemCatalogo)
		return
	}
	return lista, f, cat, true
}

func (s *servidor) conferir(w http.ResponseWriter, r *http.Request) {
	lista, f, cat, ok := s.lerPedidoLista(w, r, func(st int, m string) { s.erroLista(w, st, m) })
	if !ok {
		return
	}
	conf, err := s.conferirLista(cat, lista, f)
	if err != nil {
		s.erroLista(w, http.StatusUnprocessableEntity, msgDeckGrande)
		return
	}
	s.fragmento(w, http.StatusOK, "conferencia", conf)
}
