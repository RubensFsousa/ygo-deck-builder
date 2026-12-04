package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// I3: convite de admin só vale com o banco sem usuários.
func TestConviteAdminSoComBancoVazio(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	novoConvite(t, db, TipoAdmin, "adm1", 0, 0, agora.Add(time.Hour))
	novoConvite(t, db, TipoAdmin, "adm2", 0, 0, agora.Add(time.Hour))
	u, err := db.UsarConvite(ctx, "adm1", agora, "chefe", "h")
	if err != nil || !u.Admin {
		t.Fatalf("primeiro admin: %+v %v", u, err)
	}
	if _, err := db.UsarConvite(ctx, "adm2", agora, "intruso", "h"); !errors.Is(err, ErrConviteInvalido) {
		t.Fatalf("segundo admin deveria ser recusado: %v", err)
	}
	if _, err := db.UsuarioPorNome(ctx, "intruso"); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("usuário intruso foi criado: %v", err)
	}
}

// I4: escrita concorrente não pode devolver "database is locked".
func TestDefinirAtivoRenovarSessaoConcorrentes(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	u := novoUsuario(t, db, "chefe", TipoAdmin)
	if err := db.CriarSessao(ctx, "s1", u.ID, agora.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	erros := make(chan error, 4*500)
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				var err error
				if g%2 == 0 {
					err = db.RenovarSessao(ctx, "s1", agora.Add(time.Hour))
				} else {
					err = db.DefinirAtivo(ctx, u.ID, true)
				}
				if err != nil {
					erros <- err
				}
			}
		}(g)
	}
	wg.Wait()
	close(erros)
	n := 0
	for err := range erros {
		if n == 0 {
			t.Errorf("primeiro erro: %v", err)
		}
		n++
	}
	if n > 0 {
		t.Fatalf("%d erros em 2000 chamadas", n)
	}
}
