// Package site é o servidor HTTP do site privado: sessão, conferência de origem,
// noindex, páginas e arquivos estáticos.
package site

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/cards"
	"ygo-deck-maker/store"
)

//go:embed static
var arquivosStatic embed.FS

// Config configura o site.
type Config struct {
	BaseURL      string           // sem barra no fim
	TrustedProxy string           // "cloudflare", "traefik" ou ""
	Agora        func() time.Time // padrão time.Now
}

// servidor guarda o que os handlers precisam. As próximas tarefas acrescentam campos aqui.
type servidor struct {
	cfg       Config
	db        *store.DB
	fonte     *cards.Fonte
	log       *slog.Logger
	limitador *auth.LimitadorLogin
	paginas   *paginas
	mux       *http.ServeMux
	origem    origemBase // esquema e host do BaseURL
	fuso      *time.Location
	pdfVaga   chan struct{} // capacidade 1: só um PDF é montado por vez
}

// Novo monta o site completo (rotas e middlewares).
func Novo(cfg Config, db *store.DB, fonte *cards.Fonte, log *slog.Logger) http.Handler {
	return novoServidor(cfg, db, fonte, log).handler()
}

func novoServidor(cfg Config, db *store.DB, fonte *cards.Fonte, log *slog.Logger) *servidor {
	if cfg.Agora == nil {
		cfg.Agora = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	s := &servidor{
		cfg:       cfg,
		db:        db,
		fonte:     fonte,
		log:       log,
		limitador: auth.NovoLimitadorLogin(cfg.Agora),
		paginas:   carregarPaginas(),
		mux:       http.NewServeMux(),
		origem:    lerOrigemBase(cfg.BaseURL),
		fuso:      carregarFuso(),
		pdfVaga:   make(chan struct{}, 1),
	}
	s.rotas()
	return s
}

func (s *servidor) rotas() {
	estaticos, err := fs.Sub(arquivosStatic, "static")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(estaticos)))
	// Navegadores pedem /favicon.ico por conta própria, mesmo com o <link>.
	s.mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFileFS(w, r, estaticos, "favicon.ico")
	})
	s.mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("User-agent: *\nDisallow: /\n"))
	})
	s.mux.HandleFunc("GET /login", s.paginaLogin)
	s.mux.HandleFunc("POST /login", s.entrar)
	s.mux.HandleFunc("GET /convite/{token}", s.paginaConvite)
	s.mux.HandleFunc("POST /convite/{token}", s.usarConvite)
	s.mux.HandleFunc("GET /{$}", s.exigirLogin(s.paginaInicio))
	s.mux.HandleFunc("POST /sair", s.sair)
	s.mux.HandleFunc("GET /cartas/sugestoes", s.exigirLogin(s.sugestoes))
	s.mux.HandleFunc("POST /decks/conferir", s.exigirLogin(s.conferir))
	s.mux.HandleFunc("POST /decks", s.exigirLogin(s.criarDeck))
	s.mux.HandleFunc("GET /decks/{id}/pdf", s.exigirLogin(s.baixarPDF))
	s.mux.HandleFunc("POST /decks/{id}/apagar", s.exigirLogin(s.apagarDeck))
	s.mux.HandleFunc("GET /admin", s.exigirAdmin(s.paginaAdmin))
	s.mux.HandleFunc("POST /admin/convites", s.exigirAdmin(s.gerarConvite))
	s.mux.HandleFunc("POST /admin/convites/{id}/revogar", s.exigirAdmin(s.revogarConvite))
	s.mux.HandleFunc("POST /admin/usuarios/{id}/desativar", s.exigirAdmin(s.desativarUsuario))
	s.mux.HandleFunc("POST /admin/usuarios/{id}/reativar", s.exigirAdmin(s.reativarUsuario))
	s.mux.HandleFunc("POST /admin/usuarios/{id}/redefinir", s.exigirAdmin(s.redefinirSenha))
	s.mux.HandleFunc("/", s.naoEncontrado) // o que nenhuma rota acima pegou
}

// naoEncontrado mostra a página 404 (com o layout, logado ou não).
func (s *servidor) naoEncontrado(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusNotFound, "nao-encontrado", s.base(r, "Página não encontrada"))
}

// handler aplica os middlewares, de fora para dentro: noindex (e cabeçalhos de segurança), origem, sessão.
func (s *servidor) handler() http.Handler {
	return s.noindex(s.conferirOrigem(s.carregarSessao(s.mux)))
}

func (s *servidor) noindex(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		h.ServeHTTP(w, r)
	})
}

// GarantirPrimeiroAdmin cria um convite de admin (24 h) quando o banco não tem
// nenhum usuário e devolve o link. É o único lugar em que um token pode ir para o log.
func GarantirPrimeiroAdmin(ctx context.Context, db *store.DB, baseURL string, agora time.Time) (link string, criado bool, err error) {
	n, err := db.ContarUsuarios(ctx)
	if err != nil || n > 0 {
		return "", false, err
	}
	token, hash, err := auth.NovoToken()
	if err != nil {
		return "", false, err
	}
	if _, err := db.CriarConvite(ctx, store.TipoAdmin, hash, 0, 0, agora, agora.Add(24*time.Hour)); err != nil {
		return "", false, err
	}
	return baseURL + "/convite/" + token, true, nil
}
