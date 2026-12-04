package site

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

const textoConviteInvalido = "Este link não vale mais. Peça um novo a quem te convidou."

// novoConvite cria um convite e devolve o token e o hash.
func (a *ambiente) novoConvite(t *testing.T, tipo store.TipoConvite, usuarioID int64, expira time.Duration) (string, string) {
	t.Helper()
	tok, hash, err := auth.NovoToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.CriarConvite(context.Background(), tipo, hash, 0, usuarioID, a.agora(), a.agora().Add(expira)); err != nil {
		t.Fatal(err)
	}
	return tok, hash
}

func formConvite(nome, senha, conf string) url.Values {
	return url.Values{"nome": {nome}, "senha": {senha}, "confirmacao": {conf}}
}

func (a *ambiente) pendente(t *testing.T, hash string) bool {
	t.Helper()
	c, err := a.db.ConvitePorToken(context.Background(), hash)
	if err != nil {
		t.Fatal(err)
	}
	return c.Estado(a.agora()) == "pendente"
}

func TestConviteCriaConta(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	tok, _ := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	w := a.get("/convite/"+tok, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `name="nome"`) || !strings.Contains(w.Body.String(), `autocomplete="new-password"`) {
		t.Fatalf("GET %d", w.Code)
	}
	w = a.post("/convite/"+tok, formConvite("amigo.1", senhaBoa, senhaBoa), nil)
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatalf("POST %d", w.Code)
	}
	c := cookieDe(w)
	if c == nil {
		t.Fatal("sem cookie")
	}
	if w2 := a.get("/", c); w2.Code != 200 {
		t.Fatalf("sem sessão: %d", w2.Code)
	}
	// o convite não pode ser usado de novo
	if w3 := a.post("/convite/"+tok, formConvite("outro", senhaBoa, senhaBoa), nil); w3.Code != 404 {
		t.Fatalf("reuso: %d", w3.Code)
	}
}

func TestConviteInvalido(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	ctx := context.Background()
	usado, hu := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	if _, err := a.db.UsarConvite(ctx, hu, a.agora(), "primeiro", "x"); err != nil {
		t.Fatal(err)
	}
	vencido, _ := a.novoConvite(t, store.TipoNormal, 0, -time.Minute)
	revogado, _ := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	cs, _ := a.db.ListarConvites(ctx)
	for _, c := range cs {
		if c.Estado(a.agora()) == "pendente" {
			if err := a.db.RevogarConvite(ctx, c.ID, a.agora()); err != nil {
				t.Fatal(err)
			}
		}
	}
	for nome, tok := range map[string]string{"usado": usado, "vencido": vencido, "revogado": revogado, "inexistente": "nao-existe"} {
		w := a.get("/convite/"+tok, nil)
		if w.Code != 404 || !strings.Contains(w.Body.String(), textoConviteInvalido) {
			t.Errorf("%s GET: %d", nome, w.Code)
		}
		w = a.post("/convite/"+tok, formConvite("novo.nome", senhaBoa, senhaBoa), nil)
		if w.Code != 404 || !strings.Contains(w.Body.String(), textoConviteInvalido) {
			t.Errorf("%s POST: %d", nome, w.Code)
		}
	}
}

func TestConviteValidacao(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	tok, hash := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	casos := map[string]url.Values{
		"senha curta":   formConvite("amigo", "curta", "curta"),
		"confirmação":   formConvite("amigo", senhaBoa, senhaBoa+"x"),
		"nome curto":    formConvite("a", senhaBoa, senhaBoa),
		"nome inválido": formConvite("com espaço", senhaBoa, senhaBoa),
	}
	for nome, f := range casos {
		w := a.post("/convite/"+tok, f, nil)
		if w.Code != 422 {
			t.Errorf("%s: %d", nome, w.Code)
		}
		if strings.Contains(w.Body.String(), senhaBoa) {
			t.Errorf("%s: senha ecoada", nome)
		}
		if !a.pendente(t, hash) {
			t.Fatalf("%s: convite consumido", nome)
		}
	}
	w := a.post("/convite/"+tok, formConvite("amigo", senhaBoa, senhaBoa+"x"), nil)
	if !strings.Contains(w.Body.String(), `value="amigo"`) {
		t.Error("nome digitado não foi mantido")
	}
}

func TestConviteNomeEmUso(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	a.usuarioComSenha(t, "rubens", senhaBoa, true)
	tok, hash := a.novoConvite(t, store.TipoNormal, 0, time.Hour)
	w := a.post("/convite/"+tok, formConvite("RUBENS", senhaBoa, senhaBoa), nil)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "Esse nome já está em uso.") {
		t.Fatalf("%d", w.Code)
	}
	if !a.pendente(t, hash) {
		t.Fatal("convite consumido")
	}
}

func TestConviteRedefinir(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	u := a.usuarioComSenha(t, "rubens", senhaBoa, true)
	tok, _ := a.novoConvite(t, store.TipoRedefinir, u.ID, time.Hour)
	w := a.get("/convite/"+tok, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Nova senha para rubens") || strings.Contains(w.Body.String(), `name="nome"`) {
		t.Fatalf("GET %d", w.Code)
	}
	nova := "outra-senha-nova"
	w = a.post("/convite/"+tok, url.Values{"senha": {nova}, "confirmacao": {nova}}, nil)
	if w.Code != 303 || cookieDe(w) == nil {
		t.Fatalf("POST %d", w.Code)
	}
	if w := a.post("/login", formLogin("rubens", nova), nil); w.Code != 303 {
		t.Fatalf("login novo: %d", w.Code)
	}
	if w := a.post("/login", formLogin("rubens", senhaBoa), nil); w.Code != 401 {
		t.Fatalf("login antigo: %d", w.Code)
	}
}

func TestConviteRedefinirContaInativa(t *testing.T) {
	a := novoAmbiente(t, semCatalogo)
	u := a.usuarioComSenha(t, "rubens", senhaBoa, false)
	tok, _ := a.novoConvite(t, store.TipoRedefinir, u.ID, time.Hour)
	nova := "outra-senha-nova"
	w := a.post("/convite/"+tok, url.Values{"senha": {nova}, "confirmacao": {nova}}, nil)
	if w.Code != 303 || w.Header().Get("Location") != "/login" || cookieDe(w) != nil {
		t.Fatalf("%d %q", w.Code, w.Header().Get("Location"))
	}
}
