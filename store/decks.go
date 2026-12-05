package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ygo-deck-maker/cards"
)

// Deck é uma lista salva de um usuário.
type Deck struct {
	ID, UsuarioID int64
	Nome          string
	Formato       cards.Formato
	Lista         string
	CriadoEm      time.Time
}

// CriarDeck salva o deck e devolve o id.
func (db *DB) CriarDeck(ctx context.Context, d Deck) (int64, error) {
	r, err := db.sql.ExecContext(ctx,
		`INSERT INTO decks (usuario_id, nome, formato, lista, criado_em) VALUES (?, ?, ?, ?, ?)`,
		d.UsuarioID, d.Nome, string(d.Formato), d.Lista, d.CriadoEm.Unix())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// ContarDecks devolve quantos decks o usuário tem.
func (db *DB) ContarDecks(ctx context.Context, usuarioID int64) (int, error) {
	var n int
	err := db.sql.QueryRowContext(ctx, `SELECT count(*) FROM decks WHERE usuario_id = ?`, usuarioID).Scan(&n)
	return n, err
}

const colunasDeck = `id, usuario_id, nome, formato, lista, criado_em`

func lerDeck(r varredor) (Deck, error) {
	var d Deck
	var formato string
	var criado int64
	if err := r.Scan(&d.ID, &d.UsuarioID, &d.Nome, &formato, &d.Lista, &criado); err != nil {
		return Deck{}, err
	}
	d.Formato, d.CriadoEm = cards.Formato(formato), time.Unix(criado, 0)
	return d, nil
}

// ListarDecks devolve os decks do usuário, os mais novos primeiro.
func (db *DB) ListarDecks(ctx context.Context, usuarioID int64) ([]Deck, error) {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT `+colunasDeck+` FROM decks WHERE usuario_id = ? ORDER BY criado_em DESC, id DESC`, usuarioID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ds []Deck
	for rows.Next() {
		d, err := lerDeck(rows)
		if err != nil {
			return nil, err
		}
		ds = append(ds, d)
	}
	return ds, rows.Err()
}

// DeckDoUsuario devolve o deck; o de outro usuário dá ErrNaoEncontrado.
func (db *DB) DeckDoUsuario(ctx context.Context, id, usuarioID int64) (Deck, error) {
	d, err := lerDeck(db.sql.QueryRowContext(ctx,
		`SELECT `+colunasDeck+` FROM decks WHERE id = ? AND usuario_id = ?`, id, usuarioID))
	if errors.Is(err, sql.ErrNoRows) {
		return Deck{}, ErrNaoEncontrado
	}
	return d, err
}

// ApagarDeck apaga o deck; o de outro usuário dá ErrNaoEncontrado.
func (db *DB) ApagarDeck(ctx context.Context, id, usuarioID int64) error {
	r, err := db.sql.ExecContext(ctx, `DELETE FROM decks WHERE id = ? AND usuario_id = ?`, id, usuarioID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return nil
}
