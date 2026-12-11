package site

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/cards"
	"ygo-deck-maker/store"

	_ "modernc.org/sqlite"
)

// jpegMinimo é um JPEG válido de 1x1 pixel.
var jpegMinimo, _ = base64.StdEncoding.DecodeString(
	"/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=")

const prefixoImagens = "https://images.ygoprodeck.com/images/cards/"

// ambiente reúne um banco temporário, um YGOPRODeck falso e o site montado.
type ambiente struct {
	t           *testing.T
	db          *store.DB
	fonte       *cards.Fonte
	api         *httptest.Server
	h           http.Handler
	imagemFalha atomic.Bool // se true, /img/ responde 500; pode mudar com o servidor rodando
	semCatalogo bool
	dbPath      string

	mu   sync.Mutex
	hoje time.Time
}

// semCatalogo faz o ambiente pular o Renovar.
func semCatalogo(a *ambiente) { a.semCatalogo = true }

// agora é o relógio controlável do ambiente.
func (a *ambiente) agora() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hoje
}

// avancar anda com o relógio do ambiente.
func (a *ambiente) avancar(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hoje = a.hoje.Add(d)
}

func novoAmbiente(t *testing.T, opcoes ...func(*ambiente)) *ambiente {
	t.Helper()
	a := &ambiente{t: t, hoje: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	for _, o := range opcoes {
		o(a)
	}
	amostra, err := os.ReadFile(filepath.Join("..", "cards", "testdata", "amostra.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	a.api = httptest.NewServer(mux)
	t.Cleanup(a.api.Close)
	mux.HandleFunc("/checkDBVer.php", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"database_version":"148.13","last_update":"x"}]`))
	})
	corpo := bytes.ReplaceAll(amostra, []byte(prefixoImagens), []byte(a.api.URL+"/img/"))
	amostraPT, err := os.ReadFile(filepath.Join("..", "cards", "testdata", "amostra-pt.json"))
	if err != nil {
		t.Fatal(err)
	}
	corpoPT := bytes.ReplaceAll(amostraPT, []byte(prefixoImagens), []byte(a.api.URL+"/img/"))
	mux.HandleFunc("/cardinfo.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("language") == "pt" {
			w.Write(corpoPT)
			return
		}
		w.Write(corpo)
	})
	mux.HandleFunc("/img/", func(w http.ResponseWriter, r *http.Request) {
		if a.imagemFalha.Load() {
			http.Error(w, "falha", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(jpegMinimo)
	})

	dir := t.TempDir()
	a.dbPath = filepath.Join(dir, "app.db")
	a.db, err = store.Abrir(a.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.db.Fechar() })
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	a.fonte, err = cards.NovaFonte(cards.Opcoes{
		Cliente:    cards.NovoCliente(a.api.URL, a.api.Client(), time.Millisecond),
		Arquivo:    filepath.Join(dir, "catalogo.json"),
		DirImagens: filepath.Join(dir, "cards"),
		Log:        log,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !a.semCatalogo {
		if err := a.fonte.Renovar(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	a.h = Novo(Config{BaseURL: "https://ygo.teste", Agora: a.agora}, a.db, a.fonte, log)
	return a
}

func (a *ambiente) pedir(metodo, path string, corpo string, c *http.Cookie, cab map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metodo, path, strings.NewReader(corpo))
	if metodo == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range cab {
		r.Header.Set(k, v)
	}
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	return w
}

func (a *ambiente) get(path string, c *http.Cookie) *httptest.ResponseRecorder {
	return a.pedir(http.MethodGet, path, "", c, nil)
}

// post envia o formulário com Origin igual ao BaseURL.
func (a *ambiente) post(path string, form url.Values, c *http.Cookie) *httptest.ResponseRecorder {
	return a.pedir(http.MethodPost, path, form.Encode(), c, map[string]string{"Origin": "https://ygo.teste"})
}

// promoverAdmin marca o usuário como admin por uma segunda conexão ao arquivo do banco.
func (a *ambiente) promoverAdmin(t *testing.T, id int64) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+a.dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE usuarios SET admin = 1 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
}

// usuario cria um usuário (por convite, com um hash qualquer de senha) e uma sessão para ele.
func (a *ambiente) usuario(t *testing.T, nome string, admin bool) (store.Usuario, *http.Cookie) {
	t.Helper()
	ctx := context.Background()
	tipo := store.TipoNormal
	promover := false
	if admin {
		// Convite de admin só vale com o banco vazio; os demais admins são
		// usuários comuns promovidos direto no banco.
		if n, _ := a.db.ContarUsuarios(ctx); n == 0 {
			tipo = store.TipoAdmin
		} else {
			promover = true
		}
	}
	tok, hash, err := auth.NovoToken()
	if err != nil {
		t.Fatal(err)
	}
	_ = tok
	if _, err := a.db.CriarConvite(ctx, tipo, hash, 0, 0, a.agora(), a.agora().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	u, err := a.db.UsarConvite(ctx, hash, a.agora(), nome, "hash-de-teste")
	if err != nil {
		t.Fatal(err)
	}
	if promover {
		a.promoverAdmin(t, u.ID)
		u.Admin = true
	}
	sess, shash, err := auth.NovoToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.db.CriarSessao(ctx, shash, u.ID, a.agora().Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	return u, &http.Cookie{Name: CookieSessao, Value: sess}
}
