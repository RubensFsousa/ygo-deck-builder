package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// CriarSessao grava uma sessão; tokenHash é o hash do token, nunca o token.
func (db *DB) CriarSessao(ctx context.Context, tokenHash string, usuarioID int64, expira time.Time) error {
	_, err := db.sql.ExecContext(ctx, `INSERT INTO sessoes (token_hash, usuario_id, expira_em) VALUES (?, ?, ?)`,
		tokenHash, usuarioID, expira.Unix())
	return err
}

// UsuarioDaSessao devolve o usuário ativo dono de uma sessão ainda válida em agora.
func (db *DB) UsuarioDaSessao(ctx context.Context, tokenHash string, agora time.Time) (Usuario, error) {
	u, err := lerUsuario(db.sql.QueryRowContext(ctx,
		`SELECT u.id, u.nome, u.senha_hash, u.admin, u.ativo, u.criado_em
		 FROM sessoes s JOIN usuarios u ON u.id = s.usuario_id
		 WHERE s.token_hash = ? AND s.expira_em > ? AND u.ativo = 1`, tokenHash, agora.Unix()))
	if errors.Is(err, sql.ErrNoRows) {
		return Usuario{}, ErrNaoEncontrado
	}
	return u, err
}

// RenovarSessao muda o vencimento de uma sessão existente.
func (db *DB) RenovarSessao(ctx context.Context, tokenHash string, expira time.Time) error {
	_, err := db.sql.ExecContext(ctx, `UPDATE sessoes SET expira_em = ? WHERE token_hash = ?`, expira.Unix(), tokenHash)
	return err
}

// ApagarSessao remove uma sessão (sair). Não dá erro se ela não existe.
func (db *DB) ApagarSessao(ctx context.Context, tokenHash string) error {
	_, err := db.sql.ExecContext(ctx, `DELETE FROM sessoes WHERE token_hash = ?`, tokenHash)
	return err
}
