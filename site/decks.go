package site

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // o fuso funciona também no contêiner sem /usr/share/zoneinfo
	"unicode"

	"ygo-deck-maker/cards"
	"ygo-deck-maker/pdf"
	"ygo-deck-maker/store"
)

const (
	maxCartasDeck  = 300
	maxDecksPorUsr = 50
	maxNomeDeck    = 100
	msgImagem      = "Não deu para falar com o YGOPRODeck. Tente de novo em instantes."
)

// carregarFuso devolve o horário de Brasília; se não carregar, cai para UTC.
func carregarFuso() *time.Location {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return time.UTC
	}
	return loc
}

// dadosResumo é o dado do fragmento "resumo".
type dadosResumo struct {
	DeckID         int64
	Nome           string
	Total          int
	Encontradas    int
	NaoEncontradas []string
}

// dadosResultado é a página completa usada quando o htmx não está na jogada.
type dadosResultado struct {
	Base
	Corpo template.HTML
}

// responderDeck envia o fragmento; sem HX-Request (JS falhou), envia uma página
// completa com o mesmo fragmento e um link de volta.
func (s *servidor) responderDeck(w http.ResponseWriter, r *http.Request, status int, nome string, dados any) {
	if r.Header.Get("HX-Request") == "true" {
		s.fragmento(w, status, nome, dados)
		return
	}
	t, ok := s.paginas.fragmentos[nome]
	if !ok {
		s.log.Error("fragmento desconhecido", "nome", nome)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, nome, dados); err != nil {
		s.log.Error("renderizar", "template", nome, "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	s.render(w, status, "resultado", dadosResultado{Base: s.base(r, "Deck"), Corpo: template.HTML(buf.String())})
}

func (s *servidor) erroDeck(w http.ResponseWriter, r *http.Request, status int, msg string) {
	s.responderDeck(w, r, status, "lista-erro", msg)
}

// imagensDasLinhas baixa (ou acha no cache) a imagem de cada carta encontrada,
// uma vez por carta, e devolve o caminho de cada uma. O primeiro erro interrompe.
func (s *servidor) imagensDasLinhas(r *http.Request, linhas []cards.Linha) (map[int64]string, error) {
	caminhos := map[int64]string{}
	for _, l := range linhas {
		if l.Situacao != cards.Encontrada {
			continue
		}
		if _, ok := caminhos[l.Carta.ID]; ok {
			continue
		}
		p, err := s.fonte.Imagem(r.Context(), l.Carta)
		if err != nil {
			return nil, err
		}
		caminhos[l.Carta.ID] = p
	}
	return caminhos, nil
}

func (s *servidor) criarDeck(w http.ResponseWriter, r *http.Request) {
	u, _ := s.usuario(r)
	lista, f, cat, ok := s.lerPedidoLista(w, r, func(st int, m string) { s.erroDeck(w, r, st, m) })
	if !ok {
		return
	}
	conf, err := s.conferirLista(cat, lista, f)
	if err != nil {
		s.erroDeck(w, r, http.StatusUnprocessableEntity, msgDeckGrande)
		return
	}
	if len(conf.Linhas) == 0 && len(conf.Erros) == 0 {
		s.erroDeck(w, r, http.StatusUnprocessableEntity, msgListaVazia)
		return
	}
	total := 0
	for _, l := range conf.Linhas {
		total += l.Entrada.Qtd
	}
	n, err := s.db.ContarDecks(r.Context(), u.ID)
	if err != nil {
		s.log.Error("contar decks", "erro", err)
		s.erroDeck(w, r, http.StatusInternalServerError, "Erro interno.")
		return
	}
	if n >= maxDecksPorUsr {
		s.erroDeck(w, r, http.StatusUnprocessableEntity, "Você já tem 50 decks. Apague um para criar outro.")
		return
	}
	if conf.Problemas > 0 && r.PostForm.Get("forcar") != "1" {
		conf.PodeForcar = true
		s.responderDeck(w, r, http.StatusOK, "conferencia", conf)
		return
	}
	if _, err := s.imagensDasLinhas(r, conf.Linhas); err != nil {
		s.log.Error("imagem do deck", "erro", err)
		s.erroDeck(w, r, http.StatusBadGateway, msgImagem)
		return
	}

	agora := s.cfg.Agora()
	nome := strings.TrimSpace(r.PostForm.Get("nome"))
	if rs := []rune(nome); len(rs) > maxNomeDeck {
		nome = strings.TrimSpace(string(rs[:maxNomeDeck]))
	}
	if nome == "" {
		nome = "Deck de " + agora.In(s.fuso).Format("02/01/2006 15:04")
	}
	id, err := s.db.CriarDeck(r.Context(), store.Deck{UsuarioID: u.ID, Nome: nome, Formato: f, Lista: lista, CriadoEm: agora})
	if err != nil {
		s.log.Error("criar deck", "erro", err)
		s.erroDeck(w, r, http.StatusInternalServerError, "Erro interno.")
		return
	}

	res := dadosResumo{DeckID: id, Nome: nome, Total: total}
	for _, l := range conf.Linhas {
		switch l.Situacao {
		case cards.Encontrada:
			res.Encontradas += l.Entrada.Qtd
		case cards.ForaDoFormato:
			res.NaoEncontradas = append(res.NaoEncontradas, l.Entrada.Nome+": não encontrada no formato "+f.Nome())
		default:
			res.NaoEncontradas = append(res.NaoEncontradas, l.Entrada.Nome+": não encontrada")
		}
	}
	for _, e := range conf.Erros {
		res.NaoEncontradas = append(res.NaoEncontradas, fmt.Sprintf("linha %d: %s", e.Linha, e.Motivo))
	}
	s.responderDeck(w, r, http.StatusOK, "resumo", res)
}

// deckDaRequisicao acha o deck {id} do usuário logado; senão já responde 404.
func (s *servidor) deckDaRequisicao(w http.ResponseWriter, r *http.Request) (store.Deck, bool) {
	u, _ := s.usuario(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return store.Deck{}, false
	}
	d, err := s.db.DeckDoUsuario(r.Context(), id, u.ID)
	if errors.Is(err, store.ErrNaoEncontrado) {
		http.NotFound(w, r)
		return store.Deck{}, false
	}
	if err != nil {
		s.log.Error("ler deck", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return store.Deck{}, false
	}
	return d, true
}

// nomeArquivo deixa só letras, números, espaço, "-" e "_" (o resto vira "_").
func nomeArquivo(nome string) string {
	var b strings.Builder
	for _, c := range nome {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || c == ' ' || c == '-' || c == '_' {
			b.WriteRune(c)
		} else {
			b.WriteRune('_')
		}
	}
	if r := strings.TrimSpace(b.String()); r != "" {
		return r
	}
	return "deck"
}

func (s *servidor) baixarPDF(w http.ResponseWriter, r *http.Request) {
	d, ok := s.deckDaRequisicao(w, r)
	if !ok {
		return
	}
	cat := s.fonte.Catalogo()
	if cat == nil {
		s.erroDeck(w, r, http.StatusServiceUnavailable, cards.MsgSemCatalogo)
		return
	}
	conf, err := s.conferirLista(cat, d.Lista, d.Formato)
	if err != nil {
		s.erroDeck(w, r, http.StatusUnprocessableEntity, msgDeckGrande)
		return
	}
	caminhos, err := s.imagensDasLinhas(r, conf.Linhas)
	if err != nil {
		s.log.Error("imagem do pdf", "erro", err)
		s.erroDeck(w, r, http.StatusBadGateway, msgImagem)
		return
	}
	var lista []string
	for _, l := range conf.Linhas {
		if l.Situacao == cards.Encontrada {
			for i := 0; i < l.Entrada.Qtd; i++ {
				lista = append(lista, caminhos[l.Carta.ID])
			}
		}
	}
	if len(lista) == 0 {
		s.erroDeck(w, r, http.StatusUnprocessableEntity, "Nenhuma carta deste deck foi encontrada.")
		return
	}
	// Só um PDF por vez: um deck de 300 cartas chega a 150 MB de memória viva.
	// Quem chega depois espera a vez, ou desiste se o pedido for cancelado.
	select {
	case s.pdfVaga <- struct{}{}:
		defer func() { <-s.pdfVaga }()
	case <-r.Context().Done():
		return
	}
	// O pdf.Gerar confere todos os arquivos e as imagens antes de escrever o
	// primeiro byte; por isso dá para escrever direto na resposta (sem a cópia
	// em buffer) e ainda mostrar o erro de verdade se algo falhar. Os cabeçalhos
	// do PDF só saem junto com o primeiro byte.
	saida := &saidaPDF{w: w, nome: nomeArquivo(d.Nome) + ".pdf"}
	if err := gerarPDF(saida, lista); err != nil {
		s.log.Error("gerar pdf", "erro", err)
		if !saida.escreveu {
			s.erroDeck(w, r, http.StatusInternalServerError, "Não deu para montar o PDF.")
		}
		return
	}
}

// gerarPDF é pdf.Gerar; fica numa variável para os testes trocarem por uma versão lenta.
var gerarPDF = pdf.Gerar

// saidaPDF põe os cabeçalhos do PDF só no primeiro Write.
type saidaPDF struct {
	w        http.ResponseWriter
	nome     string
	escreveu bool
}

func (s *saidaPDF) Write(p []byte) (int, error) {
	if !s.escreveu {
		s.escreveu = true
		s.w.Header().Set("Content-Type", "application/pdf")
		s.w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": s.nome}))
	}
	return s.w.Write(p)
}

func (s *servidor) apagarDeck(w http.ResponseWriter, r *http.Request) {
	d, ok := s.deckDaRequisicao(w, r)
	if !ok {
		return
	}
	u, _ := s.usuario(r)
	if err := s.db.ApagarDeck(r.Context(), d.ID, u.ID); err != nil && !errors.Is(err, store.ErrNaoEncontrado) {
		s.log.Error("apagar deck", "erro", err)
		http.Error(w, "Erro interno.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// itemDeck é um deck na lista "Meus decks".
type itemDeck struct {
	ID      int64
	Nome    string
	Formato string
	Data    string
}

func (s *servidor) itensDecks(r *http.Request, usuarioID int64) ([]itemDeck, error) {
	ds, err := s.db.ListarDecks(r.Context(), usuarioID)
	if err != nil {
		return nil, fmt.Errorf("listar decks: %w", err)
	}
	itens := make([]itemDeck, 0, len(ds))
	for _, d := range ds {
		itens = append(itens, itemDeck{ID: d.ID, Nome: d.Nome, Formato: d.Formato.Nome(), Data: d.CriadoEm.In(s.fuso).Format("02/01/2006 15:04")})
	}
	return itens, nil
}
