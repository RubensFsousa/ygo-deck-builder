package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

func TestRobots(t *testing.T) {
	a := novoAmbiente(t)
	w := a.get("/robots.txt", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Disallow: /") {
		t.Fatalf("robots: %d %q", w.Code, w.Body.String())
	}
}

func TestNoindex(t *testing.T) {
	a := novoAmbiente(t)
	w := a.get("/login", nil)
	if !strings.Contains(w.Body.String(), `<meta name="robots" content="noindex">`) {
		t.Fatalf("sem meta noindex: %s", w.Body.String())
	}
	for _, p := range []string{"/login", "/robots.txt", "/static/app.css", "/nao-existe", "/"} {
		if got := a.get(p, nil).Header().Get("X-Robots-Tag"); got != "noindex" {
			t.Errorf("%s: X-Robots-Tag = %q", p, got)
		}
	}
}

func TestSemLoginRedireciona(t *testing.T) {
	a := novoAmbiente(t)
	w := a.get("/", nil)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/login" {
		t.Fatalf("got %d %q", w.Code, w.Header().Get("Location"))
	}
}

func TestPostSemOrigemValida(t *testing.T) {
	a := novoAmbiente(t)
	casos := []struct {
		nome string
		cab  map[string]string
		ok   bool
	}{
		{"outro site", map[string]string{"Origin": "https://evil.example"}, false},
		{"subdominio parecido", map[string]string{"Origin": "https://ygo.teste.evil.com"}, false},
		{"esquema diferente", map[string]string{"Origin": "http://ygo.teste"}, false},
		{"sem nada", nil, false},
		{"referer de outro", map[string]string{"Referer": "https://ygo.teste.evil.com/"}, false},
		{"origem certa", map[string]string{"Origin": "https://ygo.teste"}, true},
		{"referer certo", map[string]string{"Referer": "https://ygo.teste/"}, true},
		{"referer com caminho", map[string]string{"Referer": "https://ygo.teste/login"}, true},
	}
	for _, c := range casos {
		w := a.pedir(http.MethodPost, "/sair", "", nil, c.cab)
		if (w.Code != http.StatusForbidden) != c.ok {
			t.Errorf("%s: status %d", c.nome, w.Code)
		}
	}
}

func TestSessaoRenova(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	a.avancar(20 * 24 * time.Hour)
	if w := a.get("/", c); w.Code != 200 {
		t.Fatalf("GET / com sessão: %d", w.Code)
	}
	// 40 dias depois da criação: sem renovação a sessão já teria vencido.
	a.avancar(20 * 24 * time.Hour)
	w := a.get("/", c)
	if w.Code != 200 {
		t.Fatalf("a sessão não foi renovada: %d", w.Code)
	}
	var novo *http.Cookie
	for _, ck := range w.Result().Cookies() {
		if ck.Name == CookieSessao {
			novo = ck
		}
	}
	if novo == nil || novo.MaxAge != 30*24*3600 || !novo.HttpOnly || !novo.Secure || novo.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie renovado errado: %+v", novo)
	}
	// 31 dias sem acesso: vence.
	a.avancar(31 * 24 * time.Hour)
	if w := a.get("/", c); w.Code != http.StatusSeeOther {
		t.Fatalf("sessão vencida deveria redirecionar: %d", w.Code)
	}
}

func TestStatic(t *testing.T) {
	a := novoAmbiente(t)
	if w := a.get("/static/htmx.min.js", nil); w.Code != 200 || w.Body.Len() < 1000 {
		t.Fatalf("static: %d (%d bytes)", w.Code, w.Body.Len())
	}
}

func TestPrimeiroAdmin(t *testing.T) {
	a := novoAmbiente(t)
	ctx := context.Background()
	link, criado, err := GarantirPrimeiroAdmin(ctx, a.db, "https://ygo.teste", a.agora())
	if err != nil || !criado {
		t.Fatalf("criado=%v err=%v", criado, err)
	}
	const pref = "https://ygo.teste/convite/"
	if !strings.HasPrefix(link, pref) {
		t.Fatalf("link: %q", link)
	}
	cv, err := a.db.ConvitePorToken(ctx, auth.HashToken(strings.TrimPrefix(link, pref)))
	if err != nil {
		t.Fatal(err)
	}
	if cv.Tipo != store.TipoAdmin || !cv.ExpiraEm.Equal(a.agora().Add(24*time.Hour)) {
		t.Fatalf("convite: %+v", cv)
	}
	a.usuario(t, "rubens", true)
	link, criado, err = GarantirPrimeiroAdmin(ctx, a.db, "https://ygo.teste", a.agora())
	if err != nil || criado || link != "" {
		t.Fatalf("com usuário: link=%q criado=%v err=%v", link, criado, err)
	}
}

func TestExigirAdmin(t *testing.T) {
	a := novoAmbiente(t)
	s := novoServidor(Config{BaseURL: "https://ygo.teste", Agora: a.agora}, a.db, a.fonte, nil)
	s.mux.HandleFunc("GET /so-admin", s.exigirAdmin(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	h := s.handler()
	_, comum := a.usuario(t, "ana", false)
	_, adm := a.usuario(t, "rubens", true)
	for _, c := range []struct {
		nome string
		ck   *http.Cookie
		want int
	}{{"sem sessão", nil, 303}, {"comum", comum, 404}, {"admin", adm, 204}} {
		r := httptest.NewRequest("GET", "/so-admin", nil)
		if c.ck != nil {
			r.AddCookie(c.ck)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: %d, queria %d", c.nome, w.Code, c.want)
		}
	}
}

func TestCookieInvalidoApagado(t *testing.T) {
	a := novoAmbiente(t)
	w := a.get("/", &http.Cookie{Name: CookieSessao, Value: "desconhecido"})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status %d", w.Code)
	}
	var ck *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == CookieSessao {
			ck = c
		}
	}
	if ck == nil || ck.MaxAge >= 0 {
		t.Fatalf("cookie deveria ser apagado: %+v", ck)
	}
}

func TestHTMXSemSessaoRedirecionaViaCabecalho(t *testing.T) {
	a := novoAmbiente(t)
	w := a.pedir(http.MethodGet, "/", "", nil, map[string]string{"HX-Request": "true"})
	if w.Code != http.StatusOK || w.Header().Get("HX-Redirect") != "/login" || w.Header().Get("Location") != "" {
		t.Fatalf("got %d %v", w.Code, w.Header())
	}
}

func TestEstaticoSemCookieDeSessao(t *testing.T) {
	a := novoAmbiente(t)
	_, c := a.usuario(t, "ana", false)
	for _, p := range []string{"/static/htmx.min.js", "/robots.txt"} {
		if w := a.get(p, c); w.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s: Set-Cookie = %q", p, w.Header().Get("Set-Cookie"))
		}
	}
}
