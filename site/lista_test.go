package site

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"ygo-deck-maker/cards"
)

func TestSugestoes(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)

	w := a.get("/cartas/sugestoes?q=dark+mag&formato=tcg", c)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	corpo := w.Body.String()
	i, j := strings.Index(corpo, `data-nome="Dark Magician"`), strings.Index(corpo, `data-nome="Dark Magician Girl"`)
	if i < 0 || j < 0 || i > j {
		t.Fatalf("ordem errada (%d, %d): %s", i, j, corpo)
	}
	if !strings.Contains(corpo, `data-nome="Dark Magician"`) {
		t.Errorf("sem data-nome: %s", corpo)
	}
	cat := a.fonte.Catalogo()
	dm, _ := cat.PorNome("Dark Magician")
	if !strings.Contains(corpo, dm.LinhaTipo) {
		t.Errorf("sem LinhaTipo %q: %s", dm.LinhaTipo, corpo)
	}

	w = a.get("/cartas/sugestoes?q=d&formato=tcg", c)
	if w.Code != 200 || strings.Contains(w.Body.String(), "data-nome") {
		t.Errorf("q=d: %d %s", w.Code, w.Body.String())
	}
	if w := a.get("/cartas/sugestoes?q=dark&formato=xyz", c); w.Code != 400 {
		t.Errorf("formato inválido: %d", w.Code)
	}
	if w := a.get("/cartas/sugestoes?q=dark", c); w.Code != 400 {
		t.Errorf("sem formato: %d", w.Code)
	}
}

func TestSugestoesPortugues(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.get("/cartas/sugestoes?q=pote+da&formato=tcg", c)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	corpo := w.Body.String()
	for _, quer := range []string{`data-nome="Pote da Ganância"`, "· Pot of Greed"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("falta %q em: %s", quer, corpo)
		}
	}
}

func TestConferirPortugues(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.post("/decks/conferir", url.Values{"lista": {"3x Pote da Ganancia\n1x Mago Negor"}, "formato": {"tcg"}}, c)
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	corpo := w.Body.String()
	for _, quer := range []string{"✓ 3x Pote da Ganância · Pot of Greed", `data-nome="Mago Negro"`, "corrigir para Mago Negro"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("falta %q em: %s", quer, corpo)
		}
	}
}

func TestSugestoesQueryLonga(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.get("/cartas/sugestoes?q="+strings.Repeat("a", 500)+"&formato=tcg", c)
	if w.Code != 200 || strings.Contains(w.Body.String(), "data-nome") {
		t.Errorf("status %d, corpo %s", w.Code, w.Body.String())
	}
}

func TestConferirFragmento(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.post("/decks/conferir", url.Values{
		"lista":   {"3x gravekeepers spy\n2x Mirror Forse\n1x Carta Inventada\n0x Sangan"},
		"formato": {"tcg"},
	}, c)
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	corpo := w.Body.String()
	for _, quer := range []string{
		"✓", "Gravekeeper&#39;s Spy",
		`class="corrigir"`, `data-linha="2"`, `data-original="2x Mirror Forse"`, `data-qtd="2"`, `data-nome="Mirror Force"`,
		"nenhuma carta parecida",
		"quantidade deve ser de 1 a 99", "3 linhas com problema",
	} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("falta %q em: %s", quer, corpo)
		}
	}
	if strings.Contains(corpo, "forcar") {
		t.Errorf("não devia oferecer forçar: %s", corpo)
	}
}

func TestConferirUmProblema(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.post("/decks/conferir", url.Values{"lista": {"1x Carta Inventada"}, "formato": {"tcg"}}, c)
	if !strings.Contains(w.Body.String(), "⚠ 1 linha com problema") {
		t.Errorf("corpo: %s", w.Body.String())
	}
}

func TestConferirForaDoFormato(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.post("/decks/conferir", url.Values{"lista": {"1x Sangan"}, "formato": {"speed"}}, c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "não existe no formato Speed Duel") {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

func TestConferirOriginalComLinhasIgnoradas(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.post("/decks/conferir", url.Values{"lista": {"\ufeff# deck\r\n\r\n  2x Mirror Forse  \r\n"}, "formato": {"tcg"}}, c)
	if !strings.Contains(w.Body.String(), `data-linha="3"`) || !strings.Contains(w.Body.String(), `data-original="2x Mirror Forse"`) {
		t.Errorf("corpo: %s", w.Body.String())
	}
}

func TestConferirFormatoInvalido(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	if w := a.post("/decks/conferir", url.Values{"lista": {"1x Sangan"}, "formato": {"xyz"}}, c); w.Code != 400 {
		t.Errorf("status = %d", w.Code)
	}
}

func TestRotasDaListaExigemLogin(t *testing.T) {
	a := novoAmbiente(t)
	if w := a.get("/cartas/sugestoes?q=dark&formato=tcg", nil); w.Code != 303 {
		t.Errorf("GET: %d", w.Code)
	}
	if w := a.post("/decks/conferir", url.Values{"lista": {"x"}, "formato": {"tcg"}}, nil); w.Code != 303 {
		t.Errorf("POST: %d", w.Code)
	}
}

func TestConferirSemOrigem(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.pedir(http.MethodPost, "/decks/conferir", "lista=x&formato=tcg", c, nil)
	if w.Code != 403 {
		t.Errorf("status = %d", w.Code)
	}
}

func TestSemCatalogo(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "ana", false)
	w := a.get("/cartas/sugestoes?q=dark&formato=tcg", c)
	if w.Code != 503 || !strings.Contains(w.Body.String(), cards.MsgSemCatalogo) {
		t.Errorf("GET: %d %s", w.Code, w.Body.String())
	}
	w = a.post("/decks/conferir", url.Values{"lista": {"1x Sangan"}, "formato": {"tcg"}}, c)
	if w.Code != 503 || !strings.Contains(w.Body.String(), cards.MsgSemCatalogo) {
		t.Errorf("POST: %d %s", w.Code, w.Body.String())
	}
}

func TestConferirListaGrande(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.post("/decks/conferir", url.Values{"lista": {strings.Repeat("1x Sangan\n", 7000)}, "formato": {"tcg"}}, c)
	if w.Code != 413 || !strings.Contains(w.Body.String(), "A lista passa de 64 KB.") {
		t.Errorf("%d %.200s", w.Code, w.Body.String())
	}
}

func TestInicio(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.get("/", c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `hx-post="/decks/conferir"`) || !strings.Contains(w.Body.String(), "lista.js") {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}
