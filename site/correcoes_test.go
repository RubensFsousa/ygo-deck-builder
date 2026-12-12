package site

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func postHX(a *ambiente, path string, form url.Values, c *http.Cookie) string {
	w := a.pedir(http.MethodPost, path, form.Encode(), c, map[string]string{"Origin": "https://ygo.teste", "HX-Request": "true"})
	return fmt.Sprintf("%d\n%s", w.Code, w.Body)
}

func TestRotaDesconhecidaMostraPagina404(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	for _, cookie := range []*http.Cookie{c, nil} {
		w := a.get("/nao-existe", cookie)
		corpo := w.Body.String()
		if w.Code != 404 || !strings.Contains(corpo, "<html") || !strings.Contains(corpo, "Página não encontrada") || !strings.Contains(corpo, `href="/"`) {
			t.Errorf("logado=%v: %d %s", cookie != nil, w.Code, corpo)
		}
	}
}

func TestDeckInexistenteMostraPagina404(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	for _, p := range []string{"/decks/999/pdf", "/decks/abc/pdf"} {
		w := a.get(p, c)
		if w.Code != 404 || !strings.Contains(w.Body.String(), "Página não encontrada") {
			t.Errorf("%s: %d %s", p, w.Code, w.Body)
		}
	}
}

func TestApagarDeckDuasVezesNaoDa404(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	d := novoDeckSalvo(t, a, c, u.ID, "Meu", "1x Dark Magician")
	for i := 0; i < 2; i++ {
		w := a.post(fmt.Sprintf("/decks/%d/apagar", d.ID), url.Values{}, c)
		if w.Code != 303 || w.Header().Get("Location") != "/" {
			t.Errorf("vez %d: %d %q", i+1, w.Code, w.Header().Get("Location"))
		}
	}
	if n := contar(t, a, u.ID); n != 0 {
		t.Errorf("decks = %d", n)
	}
}

func TestApagarDeckComHTMXDevolveALista(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	d := novoDeckSalvo(t, a, c, u.ID, "Vai embora", "1x Dark Magician")
	novoDeckSalvo(t, a, c, u.ID, "Fica", "1x Mirror Force")
	for i := 0; i < 2; i++ {
		r := postHX(a, fmt.Sprintf("/decks/%d/apagar", d.ID), url.Values{}, c)
		if !strings.HasPrefix(r, "200\n") || !strings.Contains(r, `id="meus-decks"`) || !strings.Contains(r, "Fica") || strings.Contains(r, "Vai embora") || strings.Contains(r, "<html") {
			t.Errorf("vez %d: %s", i+1, r)
		}
	}
}

func TestCriarDeckAtualizaMeusDecks(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := postDeck(a, formDeck("Deck Novo", "1x Dark Magician"), c)
	corpo := w.Body.String()
	if w.Code != 200 || !strings.Contains(corpo, `id="meus-decks" hx-swap-oob="true"`) || strings.Count(corpo, "Deck Novo") < 2 {
		t.Errorf("%d %s", w.Code, corpo)
	}
}

func TestCriarDeckRepetidoAvisa(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	novoDeckSalvo(t, a, c, u.ID, "Primeiro", "2x Dark Magician\n1x Mirror Force")

	// Mesmas cartas, outra ordem, outro jeito de escrever e em português.
	w := postDeck(a, formDeck("Segundo", "Mirror Force\n1 Mago Negro\n1x dark magician"), c)
	corpo := w.Body.String()
	if w.Code != 200 || !strings.Contains(corpo, "já foi gerado") || !strings.Contains(corpo, "Primeiro") {
		t.Errorf("%d %s", w.Code, corpo)
	}
	if n := contar(t, a, u.ID); n != 1 {
		t.Errorf("salvou o repetido: decks = %d", n)
	}

	// Outro formato não é o mesmo deck.
	f := formDeck("Speed", "2x Dark Magician\n1x Mirror Force")
	f.Set("formato", "speed")
	postDeck(a, f, c)
	// Pedido explícito salva outra cópia.
	postDeck(a, formDeck("Cópia", "2x Dark Magician\n1x Mirror Force", "repetir", "1"), c)
	if n := contar(t, a, u.ID); n != 3 {
		t.Errorf("decks = %d, quero 3", n)
	}
}

func TestCriarDeckDiferenteNaoAvisa(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	novoDeckSalvo(t, a, c, u.ID, "Primeiro", "2x Dark Magician")
	w := postDeck(a, formDeck("Segundo", "3x Dark Magician"), c)
	if strings.Contains(w.Body.String(), "já foi gerado") || contar(t, a, u.ID) != 2 {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestIconeDaAba(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	for _, p := range []string{"/favicon.ico", "/static/icone.svg", "/static/icone-180.png"} {
		if w := a.get(p, nil); w.Code != 200 || w.Body.Len() == 0 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	corpo := a.get("/", c).Body.String()
	for _, quer := range []string{`rel="icon" href="/static/icone.svg"`, `rel="apple-touch-icon"`} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("falta %q", quer)
		}
	}
}
