package site

import (
	"context"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

var reLinkAdmin = regexp.MustCompile(`https://ygo\.teste/convite/[A-Za-z0-9_-]+`)

func tokenDoLink(link string) string { return strings.TrimPrefix(link, "https://ygo.teste/convite/") }

func TestAdminSoParaAdmin(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, comum := a.usuario(t, "comum", false)
	for _, p := range []string{"/admin"} {
		if w := a.get(p, comum); w.Code != 404 {
			t.Fatalf("GET %s comum: %d", p, w.Code)
		}
		if w := a.get(p, nil); w.Code != 303 || w.Header().Get("Location") != "/login" {
			t.Fatalf("GET %s anônimo: %d", p, w.Code)
		}
	}
	for _, p := range []string{"/admin/convites", "/admin/convites/1/revogar", "/admin/usuarios/1/desativar", "/admin/usuarios/1/reativar", "/admin/usuarios/1/redefinir"} {
		if w := a.post(p, url.Values{}, comum); w.Code != 404 {
			t.Fatalf("POST %s comum: %d", p, w.Code)
		}
		if w := a.post(p, url.Values{}, nil); w.Code != 303 {
			t.Fatalf("POST %s anônimo: %d", p, w.Code)
		}
	}
}

func TestGerarConvite(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	adm, c := a.usuario(t, "chefe", true)
	w := a.post("/admin/convites", url.Values{}, c)
	if w.Code != 200 {
		t.Fatalf("POST %d", w.Code)
	}
	link := reLinkAdmin.FindString(w.Body.String())
	if link == "" || !strings.Contains(w.Body.String(), "navigator") && !strings.Contains(w.Body.String(), "data-copiar") {
		t.Fatalf("sem link/botão: %s", w.Body.String())
	}
	if strings.Count(w.Body.String(), link) < 1 {
		t.Fatal("link ausente")
	}
	cv, err := a.db.ConvitePorToken(context.Background(), auth.HashToken(tokenDoLink(link)))
	if err != nil {
		t.Fatal(err)
	}
	if cv.Tipo != store.TipoNormal || cv.CriadoPor != adm.ID || !cv.ExpiraEm.Equal(a.agora().Add(7*24*time.Hour)) {
		t.Fatalf("convite: %+v", cv)
	}
	if g := a.get("/admin", c); g.Code != 200 || strings.Contains(g.Body.String(), link) {
		t.Fatalf("GET /admin mostra o link de novo (%d)", g.Code)
	}
	if g := a.get(strings.TrimPrefix(link, "https://ygo.teste"), nil); g.Code != 200 {
		t.Fatalf("link não funciona: %d", g.Code)
	}
}

func TestListaEstados(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "chefe", true)
	ctx := context.Background()
	a.novoConvite(t, store.TipoNormal, 0, time.Hour)    // pendente
	a.novoConvite(t, store.TipoNormal, 0, -time.Minute) // vencido
	_, hu := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	if _, err := a.db.UsarConvite(ctx, hu, a.agora(), "usado1", "x"); err != nil {
		t.Fatal(err)
	}
	_, hr := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	cr, _ := a.db.ConvitePorToken(ctx, hr)
	if err := a.db.RevogarConvite(ctx, cr.ID, a.agora()); err != nil {
		t.Fatal(err)
	}
	corpo := a.get("/admin", c).Body.String()
	for _, e := range []string{"pendente", "usado", "vencido", "revogado"} {
		if !strings.Contains(corpo, e) {
			t.Errorf("falta o estado %q", e)
		}
	}
	if !strings.Contains(corpo, "chefe") || !strings.Contains(corpo, "usado1") {
		t.Error("usuários não listados")
	}
}

func TestRevogar(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "chefe", true)
	tok, hash := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	cv, _ := a.db.ConvitePorToken(context.Background(), hash)
	id := strconv.FormatInt(cv.ID, 10)
	if w := a.post("/admin/convites/"+id+"/revogar", url.Values{}, c); w.Code != 303 || w.Header().Get("Location") != "/admin" {
		t.Fatalf("revogar: %d", w.Code)
	}
	if w := a.get("/convite/"+tok, nil); w.Code != 404 {
		t.Fatalf("link revogado: %d", w.Code)
	}
	if w := a.post("/admin/convites/"+id+"/revogar", url.Values{}, c); w.Code != 422 {
		t.Fatalf("revogar de novo: %d", w.Code)
	}
	if w := a.post("/admin/convites/99999/revogar", url.Values{}, c); w.Code != 404 {
		t.Fatalf("inexistente: %d", w.Code)
	}
	if w := a.post("/admin/convites/abc/revogar", url.Values{}, c); w.Code != 404 {
		t.Fatalf("não numérico: %d", w.Code)
	}
}

func TestDesativarReativar(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "chefe", true)
	u := a.usuarioComSenha(t, "amigo", senhaBoa, true)
	login := func() int {
		return a.post("/login", url.Values{"nome": {"amigo"}, "senha": {senhaBoa}}, nil).Code
	}
	w := a.post("/login", url.Values{"nome": {"amigo"}, "senha": {senhaBoa}}, nil)
	cu := cookieDe(w)
	if cu == nil {
		t.Fatalf("login inicial: %d", w.Code)
	}
	id := strconv.FormatInt(u.ID, 10)
	if w := a.post("/admin/usuarios/"+id+"/desativar", url.Values{}, c); w.Code != 303 {
		t.Fatalf("desativar: %d", w.Code)
	}
	if w := a.get("/", cu); w.Code != 303 {
		t.Fatalf("sessão sobreviveu: %d", w.Code)
	}
	if login() == 303 {
		t.Fatal("desativado entrou")
	}
	if w := a.post("/admin/usuarios/"+id+"/reativar", url.Values{}, c); w.Code != 303 {
		t.Fatalf("reativar: %d", w.Code)
	}
	if login() != 303 {
		t.Fatal("reativado não entrou")
	}
	for _, p := range []string{"desativar", "reativar", "redefinir"} {
		if w := a.post("/admin/usuarios/99999/"+p, url.Values{}, c); w.Code != 404 {
			t.Fatalf("%s inexistente: %d", p, w.Code)
		}
		if w := a.post("/admin/usuarios/x/"+p, url.Values{}, c); w.Code != 404 {
			t.Fatalf("%s não numérico: %d", p, w.Code)
		}
	}
}

func TestAdminNaoDesativaASiMesmo(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	adm, c := a.usuario(t, "chefe", true)
	a.usuario(t, "chefe2", true)
	w := a.post("/admin/usuarios/"+strconv.FormatInt(adm.ID, 10)+"/desativar", url.Values{}, c)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "Você não pode desativar a si mesmo.") {
		t.Fatalf("%d", w.Code)
	}
}

// Pelo HTTP o último admin só é alcançável numa corrida (quem chama já é admin ativo e
// não pode desativar a si mesmo), então o teste confere o tratamento do erro do banco.
func TestNaoDesativaUltimoAdmin(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "chefe", true)
	a.usuario(t, "chefe2", true)
	s := novoServidor(Config{BaseURL: "https://ygo.teste", Agora: a.agora}, a.db, a.fonte, nil)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/admin/usuarios/1/desativar", nil)
	s.erroDesativar(w, r, store.ErrUltimoAdmin)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "último admin") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	// e o fluxo normal: desativar o outro admin enquanto sobra o chamador funciona
	adms, _ := a.db.ListarUsuarios(context.Background())
	for _, u := range adms {
		if u.Nome == "chefe2" {
			if w := a.post("/admin/usuarios/"+strconv.FormatInt(u.ID, 10)+"/desativar", url.Values{}, c); w.Code != 303 {
				t.Fatalf("%d", w.Code)
			}
		}
	}
}

func TestLinkDeRedefinicao(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "chefe", true)
	u := a.usuarioComSenha(t, "amigo", senhaBoa, true)
	w := a.post("/admin/usuarios/"+strconv.FormatInt(u.ID, 10)+"/redefinir", url.Values{}, c)
	if w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
	link := reLinkAdmin.FindString(w.Body.String())
	if link == "" {
		t.Fatal("sem link")
	}
	tok := tokenDoLink(link)
	cv, err := a.db.ConvitePorToken(context.Background(), auth.HashToken(tok))
	if err != nil {
		t.Fatal(err)
	}
	if cv.Tipo != store.TipoRedefinir || cv.UsuarioID != u.ID || !cv.ExpiraEm.Equal(a.agora().Add(24*time.Hour)) {
		t.Fatalf("convite: %+v", cv)
	}
	if g := a.get("/admin", c); strings.Contains(g.Body.String(), link) {
		t.Fatal("link reaparece")
	}
	r := a.post("/convite/"+tok, url.Values{"senha": {"outra-senha-boa"}, "confirmacao": {"outra-senha-boa"}}, nil)
	if r.Code != 303 || cookieDe(r) == nil {
		t.Fatalf("redefinição: %d", r.Code)
	}
	if l := a.post("/login", url.Values{"nome": {"amigo"}, "senha": {"outra-senha-boa"}}, nil); l.Code != 303 {
		t.Fatalf("login com a nova senha: %d", l.Code)
	}
}
