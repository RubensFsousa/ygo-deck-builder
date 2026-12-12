package site

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"ygo-deck-maker/cards"
	"ygo-deck-maker/store"
)

// postDeck envia o POST /decks como o htmx faria (com HX-Request).
func postDeck(a *ambiente, form url.Values, c *http.Cookie) *httptest.ResponseRecorder {
	return a.pedir(http.MethodPost, "/decks", form.Encode(), c, map[string]string{"Origin": "https://ygo.teste", "HX-Request": "true"})
}

func formDeck(nome, lista string, extra ...string) url.Values {
	v := url.Values{"nome": {nome}, "lista": {lista}, "formato": {"tcg"}}
	for i := 0; i+1 < len(extra); i += 2 {
		v.Set(extra[i], extra[i+1])
	}
	return v
}

func contar(t *testing.T, a *ambiente, usuarioID int64) int {
	t.Helper()
	n, err := a.db.ContarDecks(context.Background(), usuarioID)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCriarDeckTudoCerto(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	w := postDeck(a, formDeck("Meu", "2x Dark Magician\n1x Mirror Force"), c)
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	ds, _ := a.db.ListarDecks(context.Background(), u.ID)
	if len(ds) != 1 {
		t.Fatalf("decks = %d", len(ds))
	}
	if ds[0].Lista != "2x Dark Magician\n1x Mirror Force" || ds[0].Nome != "Meu" || ds[0].Formato != cards.TCG {
		t.Errorf("deck = %+v", ds[0])
	}
	corpo := w.Body.String()
	for _, quer := range []string{"Total: 3", "Encontradas: 3", fmt.Sprintf(`href="/decks/%d/pdf"`, ds[0].ID)} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("falta %q em %s", quer, corpo)
		}
	}
	if strings.Contains(corpo, "<html") {
		t.Errorf("com HX-Request deveria ser fragmento")
	}
}

func TestCriarDeckEmPortugues(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	lista := "3x Pote da Ganância\n2x Mago Negro"
	w := postDeck(a, formDeck("Pt", lista), c)
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	ds, _ := a.db.ListarDecks(context.Background(), u.ID)
	if len(ds) != 1 {
		t.Fatalf("decks = %d", len(ds))
	}
	if ds[0].Lista != lista {
		t.Errorf("lista salva = %q, quero %q", ds[0].Lista, lista)
	}
	if !strings.Contains(w.Body.String(), "Encontradas: 5") {
		t.Errorf("sem Encontradas: 5 em %s", w.Body)
	}
	p := a.get(fmt.Sprintf("/decks/%d/pdf", ds[0].ID), c)
	if p.Code != 200 || p.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(p.Body.String(), "%PDF") {
		t.Fatalf("%d %q %.20q", p.Code, p.Header().Get("Content-Type"), p.Body)
	}
}

func TestCriarDeckSemHTMXDevolvePaginaCompleta(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	w := a.post("/decks", formDeck("Meu", "2x Dark Magician"), c) // sem HX-Request
	corpo := w.Body.String()
	if w.Code != 200 || !strings.Contains(corpo, "<html") || !strings.Contains(corpo, `href="/"`) || !strings.Contains(corpo, "Baixar PDF") {
		t.Errorf("sem página completa: %d %s", w.Code, corpo)
	}
}

func TestCriarDeckComProblemaNaoSalva(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	w := postDeck(a, formDeck("X", "2x Dark Magician\n1x Mirror Forse"), c)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	corpo := w.Body.String()
	for _, quer := range []string{"1 linha com problema", "Gerar mesmo assim", `name="forcar"`} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("falta %q em %s", quer, corpo)
		}
	}
	if n := contar(t, a, u.ID); n != 0 {
		t.Errorf("decks = %d", n)
	}
}

func TestCriarDeckForcado(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	w := postDeck(a, formDeck("X", "2x Dark Magician\n1x Mirror Forse", "forcar", "1"), c)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	corpo := w.Body.String()
	if !strings.Contains(corpo, "Mirror Forse: não encontrada") || !strings.Contains(corpo, "/pdf") || !strings.Contains(corpo, "Baixar PDF") {
		t.Errorf("resumo: %s", corpo)
	}
	if n := contar(t, a, u.ID); n != 1 {
		t.Errorf("decks = %d", n)
	}
}

func TestResumoDistingueSituacoes(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	lista := "1x Dark Magician\n1x Sangan\n1x Carta Inventada\n120x Mirror Force"
	w := postDeck(a, formDeck("X", lista, "formato", "speed", "forcar", "1"), c)
	corpo := w.Body.String()
	for _, quer := range []string{
		"Sangan: não encontrada no formato Speed Duel",
		"Carta Inventada: não encontrada<",
		"linha 4: quantidade deve ser de 1 a 99",
	} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("falta %q em %s", quer, corpo)
		}
	}
}

func TestCriarDeckSemNenhumaEncontrada(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	w := postDeck(a, formDeck("X", "1x Carta Inventada", "forcar", "1"), c)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if strings.Contains(w.Body.String(), `class="baixar"`) {
		t.Errorf("não devia ter botão de PDF no resumo: %s", w.Body)
	}
	if n := contar(t, a, u.ID); n != 1 {
		t.Errorf("decks = %d", n)
	}
}

func TestCriarDeckNomePadrao(t *testing.T) {
	a := novoAmbiente(t)
	a.mu.Lock()
	a.hoje = time.Date(2026, 12, 3, 23, 15, 0, 0, time.UTC)
	a.mu.Unlock()
	u, c := a.usuario(t, "ana", false)
	if w := postDeck(a, formDeck("   ", "1x Dark Magician"), c); w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	ds, _ := a.db.ListarDecks(context.Background(), u.ID)
	if len(ds) != 1 || ds[0].Nome != "Deck de 03/12/2026 20:15" {
		t.Errorf("decks = %+v", ds)
	}
}

func TestCriarDeckNomeLongoCortado(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	postDeck(a, formDeck(strings.Repeat("ã", 150), "1x Dark Magician"), c)
	ds, _ := a.db.ListarDecks(context.Background(), u.ID)
	if len(ds) != 1 || len([]rune(ds[0].Nome)) != 100 {
		t.Errorf("decks = %+v", ds)
	}
}

func TestCriarDeckLimites(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)

	w := postDeck(a, formDeck("X", "99x Dark Magician\n99x Mirror Force\n99x Dark Magician\n4x Mirror Force"), c)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "O deck passa de 300 cartas.") {
		t.Errorf("300: %d %s", w.Code, w.Body)
	}
	w = postDeck(a, formDeck("X", strings.Repeat("a", 65<<10)), c)
	if w.Code != 413 {
		t.Errorf("65 KB: %d", w.Code)
	}
	if n := contar(t, a, u.ID); n != 0 {
		t.Fatalf("decks = %d", n)
	}
	for i := 0; i < 50; i++ {
		if _, err := a.db.CriarDeck(context.Background(), store.Deck{UsuarioID: u.ID, Nome: "d", Formato: cards.TCG, Lista: "1x Dark Magician", CriadoEm: a.agora()}); err != nil {
			t.Fatal(err)
		}
	}
	w = postDeck(a, formDeck("X", "1x Dark Magician"), c)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "Você já tem 50 decks. Apague um para criar outro.") {
		t.Errorf("51º: %d %s", w.Code, w.Body)
	}
	if n := contar(t, a, u.ID); n != 50 {
		t.Errorf("decks = %d", n)
	}
}

func TestCriarDeckFormatoInvalido(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	if w := postDeck(a, formDeck("X", "1x Dark Magician", "formato", "zzz"), c); w.Code != 400 {
		t.Errorf("status = %d", w.Code)
	}
}

func TestCriarDeckComImagemFalhando(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	a.imagemFalha.Store(true)
	w := postDeck(a, formDeck("X", "2x Dark Magician"), c)
	if w.Code != 502 || !strings.Contains(w.Body.String(), "Não deu para falar com o YGOPRODeck. Tente de novo em instantes.") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if n := contar(t, a, u.ID); n != 0 {
		t.Errorf("decks = %d", n)
	}
	a.imagemFalha.Store(false)
	if w := postDeck(a, formDeck("X", "2x Dark Magician"), c); w.Code != 200 {
		t.Errorf("segunda tentativa: %d %s", w.Code, w.Body)
	}
	if n := contar(t, a, u.ID); n != 1 {
		t.Errorf("decks = %d", n)
	}
}

func TestCriarDeckSemCatalogo(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "ana", false)
	if w := postDeck(a, formDeck("X", "1x Dark Magician"), c); w.Code != 503 {
		t.Errorf("status = %d", w.Code)
	}
}

func novoDeckSalvo(t *testing.T, a *ambiente, c *http.Cookie, uid int64, nome, lista string) store.Deck {
	t.Helper()
	if w := postDeck(a, formDeck(nome, lista), c); w.Code != 200 {
		t.Fatalf("criar: %d %s", w.Code, w.Body)
	}
	ds, _ := a.db.ListarDecks(context.Background(), uid)
	for _, d := range ds {
		if d.Nome == nome {
			return d
		}
	}
	t.Fatal("deck não salvo")
	return store.Deck{}
}

func TestPDF(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	d := novoDeckSalvo(t, a, c, u.ID, "Meu", "10x Dark Magician")
	w := a.get(fmt.Sprintf("/decks/%d/pdf", d.ID), c)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Body.String(), "%PDF") {
		t.Fatalf("%d %q %.20q", w.Code, w.Header().Get("Content-Type"), w.Body)
	}
	if n := len(regexp.MustCompile(`/Type /Page\b`).FindAllString(w.Body.String(), -1)); n != 2 {
		t.Errorf("páginas = %d", n)
	}
}

func TestPDFSemEncontradas(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	id, _ := a.db.CriarDeck(context.Background(), store.Deck{UsuarioID: u.ID, Nome: "v", Formato: cards.TCG, Lista: "1x Inventada", CriadoEm: a.agora()})
	w := a.get(fmt.Sprintf("/decks/%d/pdf", id), c)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "Nenhuma carta deste deck foi encontrada.") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestPDFDeOutroUsuario(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	_, c2 := a.usuario(t, "bia", false)
	d := novoDeckSalvo(t, a, c, u.ID, "Meu", "1x Dark Magician")
	if w := a.get(fmt.Sprintf("/decks/%d/pdf", d.ID), c2); w.Code != 404 {
		t.Errorf("pdf alheio: %d", w.Code)
	}
	// Apagar o deck alheio responde como se já tivesse sido apagado, sem apagar.
	if w := a.post(fmt.Sprintf("/decks/%d/apagar", d.ID), url.Values{}, c2); w.Code != 303 {
		t.Errorf("apagar alheio: %d", w.Code)
	}
	if w := a.get("/decks/abc/pdf", c); w.Code != 404 {
		t.Errorf("abc: %d", w.Code)
	}
	if n := contar(t, a, u.ID); n != 1 {
		t.Errorf("deck sumiu: %d", n)
	}
}

func TestPDFNomeDoArquivo(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	d := novoDeckSalvo(t, a, c, u.ID, `Deck "Caos" 2/3 ação`, "1x Dark Magician")
	w := a.get(fmt.Sprintf("/decks/%d/pdf", d.ID), c)
	cd := w.Header().Get("Content-Disposition")
	if !strings.HasPrefix(cd, "attachment;") {
		t.Fatalf("cd = %q", cd)
	}
	_, params, err := mime.ParseMediaType(cd)
	if err != nil {
		t.Fatal(err)
	}
	f := params["filename"]
	if strings.ContainsAny(f, `/"`) || !strings.HasSuffix(f, ".pdf") {
		t.Errorf("filename = %q", f)
	}
}

func TestApagarDeck(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	d := novoDeckSalvo(t, a, c, u.ID, "Meu", "1x Dark Magician")
	w := a.post(fmt.Sprintf("/decks/%d/apagar", d.ID), url.Values{}, c)
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Errorf("%d %q", w.Code, w.Header().Get("Location"))
	}
	if n := contar(t, a, u.ID); n != 0 {
		t.Errorf("decks = %d", n)
	}
}

func TestInicioListaSoMeusDecks(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	u2, c2 := a.usuario(t, "bia", false)
	novoDeckSalvo(t, a, c, u.ID, "Deck da Ana", "1x Dark Magician")
	novoDeckSalvo(t, a, c2, u2.ID, "Deck da Bia", "1x Dark Magician")
	corpo := a.get("/", c).Body.String()
	if !strings.Contains(corpo, "Deck da Ana") || strings.Contains(corpo, "Deck da Bia") {
		t.Errorf("lista errada: %s", corpo)
	}
}
