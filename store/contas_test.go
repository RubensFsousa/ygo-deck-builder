package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

var agora = time.Unix(1_700_000_000, 0)

func novoConvite(t *testing.T, db *DB, tipo TipoConvite, hash string, criadoPor, usuarioID int64, expira time.Time) int64 {
	t.Helper()
	id, err := db.CriarConvite(context.Background(), tipo, hash, criadoPor, usuarioID, agora, expira)
	if err != nil {
		t.Fatalf("CriarConvite: %v", err)
	}
	return id
}

func novoUsuario(t *testing.T, db *DB, nome string, tipo TipoConvite) Usuario {
	t.Helper()
	hash := "tok-" + nome
	// Convite de admin só vale com o banco vazio: para o segundo admin em diante,
	// o teste cria um usuário comum e o promove direto no banco.
	promover := false
	if n, _ := db.ContarUsuarios(context.Background()); tipo == TipoAdmin && n > 0 {
		tipo, promover = TipoNormal, true
	}
	novoConvite(t, db, tipo, hash, 0, 0, agora.Add(time.Hour))
	u, err := db.UsarConvite(context.Background(), hash, agora, nome, "bcrypt-"+nome)
	if err != nil {
		t.Fatalf("UsarConvite(%s): %v", nome, err)
	}
	if promover {
		if _, err := db.sql.Exec(`UPDATE usuarios SET admin = 1 WHERE id = ?`, u.ID); err != nil {
			t.Fatal(err)
		}
		u.Admin = true
	}
	return u
}

func estado(t *testing.T, db *DB, hash string) string {
	t.Helper()
	c, err := db.ConvitePorToken(context.Background(), hash)
	if err != nil {
		t.Fatalf("ConvitePorToken: %v", err)
	}
	return c.Estado(agora)
}

func TestUsarConvite(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	novoConvite(t, db, TipoNormal, "a", 0, 0, agora.Add(time.Hour))
	u, err := db.UsarConvite(ctx, "a", agora, "ana", "h1")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 || u.Nome != "ana" || u.SenhaHash != "h1" || u.Admin || !u.Ativo || !u.CriadoEm.Equal(agora) {
		t.Fatalf("usuário inesperado: %+v", u)
	}
	if e := estado(t, db, "a"); e != "usado" {
		t.Fatalf("estado = %s", e)
	}
	adm := novoUsuario(t, db, "chefe", TipoAdmin)
	if !adm.Admin || !adm.Ativo {
		t.Fatalf("admin esperado: %+v", adm)
	}
	got, err := db.UsuarioPorNome(ctx, "ANA")
	if err != nil || got.ID != u.ID {
		t.Fatalf("UsuarioPorNome: %+v %v", got, err)
	}
}

func TestUsarConviteDuasVezes(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	novoConvite(t, db, TipoNormal, "a", 0, 0, agora.Add(time.Hour))
	if _, err := db.UsarConvite(ctx, "a", agora, "ana", "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UsarConvite(ctx, "a", agora, "bia", "h"); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("err = %v", err)
	}
	if n, _ := db.ContarUsuarios(ctx); n != 1 {
		t.Fatalf("usuários = %d", n)
	}
}

func TestUsarConviteNomeEmUsoNaoConsome(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	novoUsuario(t, db, "rubens", TipoNormal)
	novoConvite(t, db, TipoNormal, "b", 0, 0, agora.Add(time.Hour))
	if _, err := db.UsarConvite(ctx, "b", agora, "RUBENS", "h"); !errors.Is(err, ErrNomeEmUso) {
		t.Fatalf("err = %v", err)
	}
	if e := estado(t, db, "b"); e != "pendente" {
		t.Fatalf("estado = %s", e)
	}
	if _, err := db.UsarConvite(ctx, "b", agora, "outro", "h"); err != nil {
		t.Fatalf("segunda tentativa: %v", err)
	}
}

func TestConviteVencidoERevogado(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	novoConvite(t, db, TipoNormal, "v", 0, 0, agora)
	if _, err := db.UsarConvite(ctx, "v", agora, "x", "h"); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("vencido: %v", err)
	}
	if e := estado(t, db, "v"); e != "vencido" {
		t.Fatalf("estado = %s", e)
	}
	id := novoConvite(t, db, TipoNormal, "r", 0, 0, agora.Add(time.Hour))
	if err := db.RevogarConvite(ctx, id, agora); err != nil {
		t.Fatal(err)
	}
	if e := estado(t, db, "r"); e != "revogado" {
		t.Fatalf("estado = %s", e)
	}
	if _, err := db.UsarConvite(ctx, "r", agora, "x", "h"); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("revogado: %v", err)
	}
	if err := db.RevogarConvite(ctx, id, agora); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("revogar de novo: %v", err)
	}
	idU := novoConvite(t, db, TipoNormal, "u", 0, 0, agora.Add(time.Hour))
	if _, err := db.UsarConvite(ctx, "u", agora, "usado", "h"); err != nil {
		t.Fatal(err)
	}
	if err := db.RevogarConvite(ctx, idU, agora); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("revogar usado: %v", err)
	}
	if err := db.RevogarConvite(ctx, 9999, agora); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("revogar inexistente: %v", err)
	}
	if _, err := db.ConvitePorToken(ctx, "nada"); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("token desconhecido: %v", err)
	}
}

func TestUsarConviteRedefinirRecusa(t *testing.T) {
	db, _ := abrirTemp(t)
	u := novoUsuario(t, db, "ana", TipoNormal)
	novoConvite(t, db, TipoRedefinir, "red", 0, u.ID, agora.Add(time.Hour))
	if _, err := db.UsarConvite(context.Background(), "red", agora, "nova", "h"); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("err = %v", err)
	}
	if e := estado(t, db, "red"); e != "pendente" {
		t.Fatalf("estado = %s", e)
	}
}

func TestRedefinirSenha(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	u := novoUsuario(t, db, "ana", TipoNormal)
	if err := db.CriarSessao(ctx, "s1", u.ID, agora.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	novoConvite(t, db, TipoRedefinir, "red", 0, u.ID, agora.Add(time.Hour))
	novoConvite(t, db, TipoNormal, "norm", 0, 0, agora.Add(time.Hour))
	if _, err := db.RedefinirSenha(ctx, "norm", agora, "x"); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("token convite: %v", err)
	}
	got, err := db.RedefinirSenha(ctx, "red", agora, "novo-hash")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != u.ID || got.SenhaHash != "novo-hash" {
		t.Fatalf("usuário: %+v", got)
	}
	if rec, _ := db.UsuarioPorID(ctx, u.ID); rec.SenhaHash != "novo-hash" {
		t.Fatalf("hash não gravado: %+v", rec)
	}
	if _, err := db.UsuarioDaSessao(ctx, "s1", agora); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("sessão deveria ter sumido: %v", err)
	}
	if e := estado(t, db, "red"); e != "usado" {
		t.Fatalf("estado = %s", e)
	}
	if _, err := db.RedefinirSenha(ctx, "red", agora, "outro"); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("reuso: %v", err)
	}
}

func TestSessao(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	u := novoUsuario(t, db, "ana", TipoNormal)
	if err := db.CriarSessao(ctx, "s", u.ID, agora.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := db.UsuarioDaSessao(ctx, "s", agora)
	if err != nil || got.ID != u.ID {
		t.Fatalf("sessão: %+v %v", got, err)
	}
	if _, err := db.UsuarioDaSessao(ctx, "s", agora.Add(time.Hour)); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("vencida: %v", err)
	}
	if err := db.RenovarSessao(ctx, "s", agora.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UsuarioDaSessao(ctx, "s", agora.Add(2*time.Hour)); err != nil {
		t.Fatalf("renovada: %v", err)
	}
	if err := db.ApagarSessao(ctx, "s"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UsuarioDaSessao(ctx, "s", agora); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("apagada: %v", err)
	}
	if err := db.ApagarSessao(ctx, "s"); err != nil {
		t.Fatalf("apagar inexistente: %v", err)
	}
}

func TestDesativar(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	adm := novoUsuario(t, db, "chefe", TipoAdmin)
	u := novoUsuario(t, db, "ana", TipoNormal)
	if err := db.DefinirAtivo(ctx, adm.ID, false); !errors.Is(err, ErrUltimoAdmin) {
		t.Fatalf("último admin: %v", err)
	}
	if err := db.CriarSessao(ctx, "s", u.ID, agora.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := db.DefinirAtivo(ctx, u.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UsuarioDaSessao(ctx, "s", agora); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("sessão deveria ter sumido: %v", err)
	}
	if err := db.DefinirAtivo(ctx, u.ID, true); err != nil {
		t.Fatal(err)
	}
	got, _ := db.UsuarioPorID(ctx, u.ID)
	if !got.Ativo || got.SenhaHash != "bcrypt-ana" {
		t.Fatalf("reativado: %+v", got)
	}
	adm2 := novoUsuario(t, db, "chefe2", TipoAdmin)
	if err := db.DefinirAtivo(ctx, adm.ID, false); err != nil {
		t.Fatalf("com outro admin: %v", err)
	}
	if err := db.DefinirAtivo(ctx, adm2.ID, false); !errors.Is(err, ErrUltimoAdmin) {
		t.Fatalf("agora é o último: %v", err)
	}
	if err := db.DefinirAtivo(ctx, 9999, false); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("inexistente: %v", err)
	}
	us, err := db.ListarUsuarios(ctx)
	if err != nil || len(us) != 3 {
		t.Fatalf("ListarUsuarios: %d %v", len(us), err)
	}
}

func TestListarConvites(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	novoConvite(t, db, TipoNormal, "a", 0, 0, agora.Add(time.Hour))
	novoConvite(t, db, TipoNormal, "b", 0, 0, agora.Add(time.Hour))
	cs, err := db.ListarConvites(ctx)
	if err != nil || len(cs) != 2 || cs[0].ID < cs[1].ID {
		t.Fatalf("ListarConvites: %+v %v", cs, err)
	}
	if cs[0].UsuarioID != 0 || cs[0].CriadoPor != 0 || cs[0].UsadoEm != nil {
		t.Fatalf("nulos: %+v", cs[0])
	}
}

func TestSessaoUsuarioInativo(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	novoUsuario(t, db, "chefe", TipoAdmin)
	u := novoUsuario(t, db, "ana", TipoNormal)
	db.CriarSessao(ctx, "s", u.ID, agora.Add(time.Hour))
	db.sql.Exec(`UPDATE usuarios SET ativo = 0 WHERE id = ?`, u.ID)
	if _, err := db.UsuarioDaSessao(ctx, "s", agora); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("inativo: %v", err)
	}
}
