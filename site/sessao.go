package site

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ygo-deck-maker/auth"
	"ygo-deck-maker/store"
)

// CookieSessao é o nome do cookie de sessão.
const CookieSessao = "sessao"

const duracaoSessao = 30 * 24 * time.Hour

type chaveUsuario struct{}

// usuario devolve o usuário logado da requisição, se houver.
func (s *servidor) usuario(r *http.Request) (store.Usuario, bool) {
	u, ok := r.Context().Value(chaveUsuario{}).(store.Usuario)
	return u, ok
}

// exigirLogin manda quem não tem sessão para /login (303).
func (s *servidor) exigirLogin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.usuario(r); !ok {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusOK)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		h(w, r)
	}
}

// exigirAdmin é como exigirLogin, mas quem não é admin recebe 404, como se a página não existisse.
func (s *servidor) exigirAdmin(h http.HandlerFunc) http.HandlerFunc {
	return s.exigirLogin(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := s.usuario(r); !u.Admin {
			http.NotFound(w, r)
			return
		}
		h(w, r)
	})
}

func (s *servidor) cookie(valor string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieSessao,
		Value:    valor,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// iniciarSessao cria uma sessão de 30 dias para o usuário e grava o cookie.
func (s *servidor) iniciarSessao(w http.ResponseWriter, r *http.Request, usuarioID int64) error {
	token, hash, err := auth.NovoToken()
	if err != nil {
		return err
	}
	if err := s.db.CriarSessao(r.Context(), hash, usuarioID, s.cfg.Agora().Add(duracaoSessao)); err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(token, int(duracaoSessao/time.Second)))
	return nil
}

// carregarSessao lê o cookie, coloca o usuário no contexto e renova a sessão.
// Cookie inválido ou vencido vale como "não logado" e é apagado.
func (s *servidor) carregarSessao(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") || r.URL.Path == "/robots.txt" {
			h.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(CookieSessao)
		if err != nil || c.Value == "" {
			h.ServeHTTP(w, r)
			return
		}
		agora := s.cfg.Agora()
		hash := auth.HashToken(c.Value)
		u, err := s.db.UsuarioDaSessao(r.Context(), hash, agora)
		if err != nil {
			if errors.Is(err, store.ErrNaoEncontrado) {
				http.SetCookie(w, s.cookie("", -1))
			} else {
				s.log.Error("carregar sessão", "erro", err)
			}
			h.ServeHTTP(w, r)
			return
		}
		if err := s.db.RenovarSessao(r.Context(), hash, agora.Add(duracaoSessao)); err != nil {
			s.log.Error("renovar sessão", "erro", err)
		} else {
			http.SetCookie(w, s.cookie(c.Value, int(duracaoSessao/time.Second)))
		}
		// Páginas de quem está logado não ficam em cache (nem no navegador, nem em proxy).
		w.Header().Set("Cache-Control", "private, no-store")
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), chaveUsuario{}, u)))
	})
}

// sair apaga a sessão atual.
func (s *servidor) sair(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieSessao); err == nil {
		if err := s.db.ApagarSessao(r.Context(), auth.HashToken(c.Value)); err != nil {
			s.log.Error("apagar sessão", "erro", err)
		}
	}
	http.SetCookie(w, s.cookie("", -1))
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// origemBase é o esquema e o host do BaseURL, para comparação exata.
type origemBase struct {
	esquema, host string
	prefixo       string // BaseURL sem barra no fim
}

func lerOrigemBase(baseURL string) origemBase {
	baseURL = strings.TrimRight(baseURL, "/")
	u, err := url.Parse(baseURL)
	if err != nil {
		return origemBase{prefixo: baseURL}
	}
	return origemBase{esquema: strings.ToLower(u.Scheme), host: strings.ToLower(u.Host), prefixo: baseURL}
}

// confere diz se a requisição vem do próprio site: pelo Origin e, na falta dele, pelo Referer.
func (o origemBase) confere(r *http.Request) bool {
	if o.esquema == "" || o.host == "" {
		return false
	}
	if origem := r.Header.Get("Origin"); origem != "" {
		u, err := url.Parse(origem)
		if err != nil || u.User != nil || (u.Path != "" && u.Path != "/") {
			return false
		}
		return strings.ToLower(u.Scheme) == o.esquema && strings.ToLower(u.Host) == o.host
	}
	if ref := r.Header.Get("Referer"); ref != "" {
		return ref == o.prefixo || strings.HasPrefix(ref, o.prefixo+"/")
	}
	return false
}

// conferirOrigem recusa com 403 todo POST que não venha do próprio site.
func (s *servidor) conferirOrigem(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !s.origem.confere(r) {
			http.Error(w, "Pedido recusado: a origem não confere.", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}
