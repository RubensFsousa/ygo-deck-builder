package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

const senhaBoa = "senha-muito-boa"

// usuarioComSenha cria um usuário com senha real (bcrypt).
func (a *ambiente) usuarioComSenha(t *testing.T, nome, senha string, ativo bool) store.Usuario {
	t.Helper()
	ctx := context.Background()
	_, hash, _ := auth.NovoToken()
	if _, err := a.db.CriarConvite(ctx, store.TipoNormal, hash, 0, 0, a.agora(), a.agora().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	sh, err := auth.HashSenha(senha)
	if err != nil {
		t.Fatal(err)
	}
	u, err := a.db.UsarConvite(ctx, hash, a.agora(), nome, sh)
	if err != nil {
		t.Fatal(err)
	}
	if !ativo {
		if err := a.db.DefinirAtivo(ctx, u.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	return u
}

func cookieDe(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == CookieSessao && c.MaxAge >= 0 && c.Value != "" {
			return c
		}
	}
	return nil
}

func formLogin(nome, senha string) url.Values {
	return url.Values{"nome": {nome}, "senha": {senha}}
}

func TestLoginCerto(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	a.usuarioComSenha(t, "rubens", senhaBoa, true)
	w := a.post("/login", formLogin("RUBENS", senhaBoa), nil)
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatalf("status %d loc %q", w.Code, w.Header().Get("Location"))
	}
	c := cookieDe(w)
	if c == nil {
		t.Fatal("sem cookie")
	}
	if w2 := a.get("/", c); w2.Code != 200 {
		t.Fatalf("sessão não vale: %d", w2.Code)
	}
}

func TestLoginPaginaGET(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	w := a.get("/login", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `autocomplete="current-password"`) {
		t.Fatalf("status %d", w.Code)
	}
}

func TestLoginErrado(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	a.usuarioComSenha(t, "rubens", senhaBoa, true)
	a.usuarioComSenha(t, "inativo", senhaBoa, false)
	casos := map[string]url.Values{
		"senha errada": formLogin("rubens", "outra-senha-errada"),
		"inexistente":  formLogin("fantasma", senhaBoa),
		"inativo":      formLogin("inativo", senhaBoa),
	}
	for nome, f := range casos {
		w := a.post("/login", f, nil)
		if w.Code != 401 || !strings.Contains(w.Body.String(), "Usuário ou senha inválidos.") {
			t.Errorf("%s: status %d", nome, w.Code)
		}
		if cookieDe(w) != nil {
			t.Errorf("%s: cookie criado", nome)
		}
	}
}

func TestLoginBloqueio(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	a.usuarioComSenha(t, "rubens", senhaBoa, true)
	for i := 0; i < 5; i++ {
		if w := a.post("/login", formLogin("rubens", "errada-errada"), nil); w.Code != 401 {
			t.Fatalf("tentativa %d: %d", i, w.Code)
		}
	}
	w := a.post("/login", formLogin("rubens", senhaBoa), nil)
	if w.Code != 429 || !strings.Contains(w.Body.String(), "Muitas tentativas. Tente de novo em 15 minutos.") {
		t.Fatalf("status %d", w.Code)
	}
	if cookieDe(w) != nil {
		t.Fatal("cookie em login bloqueado")
	}
}

func TestLoginBloqueioPorIPCloudflare(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	a.h = Novo(Config{BaseURL: "https://ygo.teste", TrustedProxy: "cloudflare", Agora: a.agora}, a.db, a.fonte, nil)
	a.usuarioComSenha(t, "rubens", senhaBoa, true)
	pedir := func(ip, senha string) int {
		return a.pedir(http.MethodPost, "/login", formLogin("rubens", senha).Encode(), nil,
			map[string]string{"Origin": "https://ygo.teste", "CF-Connecting-IP": ip}).Code
	}
	for i := 0; i < 5; i++ {
		pedir("203.0.113.1", "errada-errada")
	}
	if c := pedir("203.0.113.1", senhaBoa); c != 429 {
		t.Fatalf("mesmo IP: %d", c)
	}
	if c := pedir("203.0.113.2", senhaBoa); c != 303 {
		t.Fatalf("outro IP: %d", c)
	}
}

func TestSair(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	_, c := a.usuario(t, "rubens", false)
	w := a.post("/sair", url.Values{}, c)
	if w.Code != 303 || w.Header().Get("Location") != "/login" {
		t.Fatalf("status %d loc %q", w.Code, w.Header().Get("Location"))
	}
	if w2 := a.get("/", c); w2.Code != 303 {
		t.Fatalf("cookie antigo ainda vale: %d", w2.Code)
	}
	// sem sessão também funciona
	if w3 := a.post("/sair", url.Values{}, nil); w3.Code != 303 {
		t.Fatalf("sem sessão: %d", w3.Code)
	}
}

func TestLoginErroDeBanco(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	a.usuarioComSenha(t, "rubens", senhaBoa, true)
	a.db.Fechar()
	for i := 0; i < 6; i++ {
		if w := a.post("/login", formLogin("rubens", senhaBoa), nil); w.Code != 500 {
			t.Fatalf("tentativa %d: %d", i, w.Code)
		}
	}
}
