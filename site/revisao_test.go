package site

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/cards"
	"ygo-deck-maker/store"
)

// nomesInventados devolve n nomes distintos que não existem no catálogo.
func nomesInventados(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "Carta Inventada Numero %d\n", i)
	}
	return b.String()
}

// I1: a lista grande é recusada antes do Conferir (que é a parte cara).
func TestListaGrandeRecusadaAntesDeConferir(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	lista := nomesInventados(400)

	ini := time.Now()
	w := a.pedir(http.MethodPost, "/decks/conferir", formDeck("", lista).Encode(), c,
		map[string]string{"Origin": "https://ygo.teste", "HX-Request": "true"})
	if w.Code != 422 || !strings.Contains(w.Body.String(), "O deck passa de 300 cartas.") {
		t.Errorf("conferir: %d %s", w.Code, w.Body)
	}
	w = postDeck(a, formDeck("X", lista), c)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "O deck passa de 300 cartas.") {
		t.Errorf("criar: %d %s", w.Code, w.Body)
	}
	if d := time.Since(ini); d > 500*time.Millisecond {
		t.Errorf("demorou %v para recusar", d)
	}
	if n := contar(t, a, u.ID); n != 0 {
		t.Errorf("decks = %d", n)
	}
}

// M1: lista sem nenhuma carta não cria deck.
func TestCriarDeckListaVazia(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	for _, lista := range []string{"", "  \n\n", "# só comentário\n// outro"} {
		w := postDeck(a, formDeck("X", lista), c)
		if w.Code != 422 || !strings.Contains(w.Body.String(), "A lista está vazia.") {
			t.Errorf("%q: %d %s", lista, w.Code, w.Body)
		}
	}
	if n := contar(t, a, u.ID); n != 0 {
		t.Errorf("decks = %d", n)
	}
}

// M2: cabeçalhos de segurança em toda resposta; no-store só para quem tem sessão.
func TestCabecalhosDeSeguranca(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "ana", false)
	for _, p := range []string{"/login", "/static/app.css", "/robots.txt", "/nao-existe"} {
		w := a.get(p, nil)
		h := w.Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" || h.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("%s: cabeçalhos %v", p, h)
		}
	}
	if cc := a.get("/", c).Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("página logada: Cache-Control = %q", cc)
	}
	if cc := a.get("/static/app.css", c).Header().Get("Cache-Control"); strings.Contains(cc, "no-store") {
		t.Errorf("static com sessão: Cache-Control = %q", cc)
	}
	if cc := a.get("/static/app.css", nil).Header().Get("Cache-Control"); strings.Contains(cc, "no-store") {
		t.Errorf("static: Cache-Control = %q", cc)
	}
}

// M3: o corpo do login tem limite.
func TestLoginCorpoGrandeRecusado(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	hash, err := auth.HashSenha("senha-boa-123")
	if err != nil {
		t.Fatal(err)
	}
	_, th, _ := auth.NovoToken()
	if _, err := a.db.CriarConvite(context.Background(), store.TipoAdmin, th, 0, 0, a.agora(), a.agora().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.UsarConvite(context.Background(), th, a.agora(), "ana", hash); err != nil {
		t.Fatal(err)
	}
	ok := url.Values{"nome": {"ana"}, "senha": {"senha-boa-123"}}
	if w := a.post("/login", ok, nil); w.Code != 303 {
		t.Fatalf("controle: %d", w.Code)
	}
	grande := url.Values{"nome": {"ana"}, "senha": {"senha-boa-123"}, "enchimento": {strings.Repeat("x", 20<<10)}}
	if w := a.post("/login", grande, nil); w.Code == 303 {
		t.Fatalf("corpo de 20 KB foi aceito")
	}
}

// I2: só um PDF é montado por vez, e quem espera desiste com o pedido cancelado.
func TestPDFUmPorVez(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	id, err := a.db.CriarDeck(context.Background(), store.Deck{UsuarioID: u.ID, Nome: "d", Formato: cards.TCG, Lista: "1x Dark Magician", CriadoEm: a.agora()})
	if err != nil {
		t.Fatal(err)
	}
	original := gerarPDF
	t.Cleanup(func() { gerarPDF = original })
	var atual, maximo atomic.Int32
	gerarPDF = func(w io.Writer, imgs []string) error {
		n := atual.Add(1)
		for {
			m := maximo.Load()
			if n <= m || maximo.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		atual.Add(-1)
		_, err := w.Write([]byte("%PDF-falso"))
		return err
	}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := a.get(fmt.Sprintf("/decks/%d/pdf", id), c); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "%PDF") {
				t.Errorf("pdf: %d", w.Code)
			}
		}()
	}
	wg.Wait()
	if m := maximo.Load(); m != 1 {
		t.Errorf("máximo simultâneo = %d, esperava 1", m)
	}
}

func TestPDFEsperaCancelada(t *testing.T) {
	a := novoAmbiente(t)
	u, c := a.usuario(t, "ana", false)
	id, _ := a.db.CriarDeck(context.Background(), store.Deck{UsuarioID: u.ID, Nome: "d", Formato: cards.TCG, Lista: "1x Dark Magician", CriadoEm: a.agora()})
	original := gerarPDF
	t.Cleanup(func() { gerarPDF = original })
	dentro := make(chan struct{})
	soltar := make(chan struct{})
	var chamadas atomic.Int32
	gerarPDF = func(w io.Writer, imgs []string) error {
		chamadas.Add(1)
		close(dentro)
		<-soltar
		_, err := w.Write([]byte("%PDF-falso"))
		return err
	}
	fim := make(chan struct{})
	go func() {
		a.get(fmt.Sprintf("/decks/%d/pdf", id), c)
		close(fim)
	}()
	<-dentro

	ctx, cancelar := context.WithCancel(context.Background())
	r := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/decks/%d/pdf", id), nil).WithContext(ctx)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	feito := make(chan struct{})
	go func() { a.h.ServeHTTP(w, r); close(feito) }()
	time.Sleep(50 * time.Millisecond)
	cancelar()
	select {
	case <-feito:
	case <-time.After(2 * time.Second):
		t.Fatal("o pedido cancelado continuou esperando")
	}
	if chamadas.Load() != 1 || w.Body.Len() != 0 {
		t.Errorf("chamadas=%d corpo=%q", chamadas.Load(), w.Body)
	}
	close(soltar)
	<-fim
}
