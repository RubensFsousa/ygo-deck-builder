package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"ygo-deck-maker/cards"
)

func TestDecksDoStore(t *testing.T) {
	db, _ := abrirTemp(t)
	ctx := context.Background()
	ana := novoUsuario(t, db, "ana", TipoNormal)
	bia := novoUsuario(t, db, "bia", TipoNormal)

	id1, err := db.CriarDeck(ctx, Deck{UsuarioID: ana.ID, Nome: "A", Formato: cards.TCG, Lista: "1x X", CriadoEm: agora})
	if err != nil {
		t.Fatal(err)
	}
	id2, err := db.CriarDeck(ctx, Deck{UsuarioID: ana.ID, Nome: "B", Formato: cards.SpeedDuel, Lista: "2x Y", CriadoEm: agora.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := db.ContarDecks(ctx, ana.ID); n != 2 {
		t.Errorf("ContarDecks = %d", n)
	}
	if n, _ := db.ContarDecks(ctx, bia.ID); n != 0 {
		t.Errorf("ContarDecks(bia) = %d", n)
	}
	ds, err := db.ListarDecks(ctx, ana.ID)
	if err != nil || len(ds) != 2 || ds[0].ID != id2 || ds[1].ID != id1 {
		t.Fatalf("ListarDecks = %+v, %v", ds, err)
	}
	if ds[0].Formato != cards.SpeedDuel || ds[0].Lista != "2x Y" || !ds[0].CriadoEm.Equal(agora.Add(time.Minute)) {
		t.Errorf("deck lido = %+v", ds[0])
	}
	if _, err := db.DeckDoUsuario(ctx, id1, bia.ID); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("DeckDoUsuario alheio: %v", err)
	}
	if err := db.ApagarDeck(ctx, id1, bia.ID); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("ApagarDeck alheio: %v", err)
	}
	if d, err := db.DeckDoUsuario(ctx, id1, ana.ID); err != nil || d.Nome != "A" {
		t.Errorf("DeckDoUsuario = %+v, %v", d, err)
	}
	if err := db.ApagarDeck(ctx, id1, ana.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := db.ContarDecks(ctx, ana.ID); n != 1 {
		t.Errorf("depois de apagar: %d", n)
	}
}
