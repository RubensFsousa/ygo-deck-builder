package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Usuario é uma conta do site. SenhaHash é o hash bcrypt, nunca a senha.
type Usuario struct {
	ID        int64
	Nome      string
	SenhaHash string
	Admin     bool
	Ativo     bool
	CriadoEm  time.Time
}

var (
	// ErrNomeEmUso indica que já existe um usuário com esse nome (sem diferenciar maiúsculas).
	ErrNomeEmUso = errors.New("nome em uso")
	// ErrConviteInvalido indica convite inexistente, usado, vencido, revogado ou do tipo errado.
	ErrConviteInvalido = errors.New("convite inválido")
	// ErrUltimoAdmin impede desativar o único admin ativo.
	ErrUltimoAdmin = errors.New("não dá para desativar o último admin")
)

const colunasUsuario = `id, nome, senha_hash, admin, ativo, criado_em`

type varredor interface{ Scan(dest ...any) error }

func lerUsuario(r varredor) (Usuario, error) {
	var u Usuario
	var admin, ativo, criado int64
	if err := r.Scan(&u.ID, &u.Nome, &u.SenhaHash, &admin, &ativo, &criado); err != nil {
		return Usuario{}, err
	}
	u.Admin, u.Ativo, u.CriadoEm = admin != 0, ativo != 0, time.Unix(criado, 0)
	return u, nil
}

func ehNomeEmUso(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}

func booleano(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ContarUsuarios devolve quantos usuários existem.
func (db *DB) ContarUsuarios(ctx context.Context) (int, error) {
	var n int
	err := db.sql.QueryRowContext(ctx, `SELECT count(*) FROM usuarios`).Scan(&n)
	return n, err
}

// UsuarioPorID busca um usuário pelo id.
func (db *DB) UsuarioPorID(ctx context.Context, id int64) (Usuario, error) {
	u, err := lerUsuario(db.sql.QueryRowContext(ctx, `SELECT `+colunasUsuario+` FROM usuarios WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Usuario{}, ErrNaoEncontrado
	}
	return u, err
}

// UsuarioPorNome busca um usuário pelo nome, sem diferenciar maiúsculas.
func (db *DB) UsuarioPorNome(ctx context.Context, nome string) (Usuario, error) {
	u, err := lerUsuario(db.sql.QueryRowContext(ctx, `SELECT `+colunasUsuario+` FROM usuarios WHERE nome = ?`, nome))
	if errors.Is(err, sql.ErrNoRows) {
		return Usuario{}, ErrNaoEncontrado
	}
	return u, err
}

// ListarUsuarios devolve todos os usuários, do mais antigo ao mais novo.
func (db *DB) ListarUsuarios(ctx context.Context) ([]Usuario, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT `+colunasUsuario+` FROM usuarios ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var us []Usuario
	for rows.Next() {
		u, err := lerUsuario(rows)
		if err != nil {
			return nil, err
		}
		us = append(us, u)
	}
	return us, rows.Err()
}

// DefinirAtivo ativa ou desativa um usuário. Desativar apaga as sessões dele
// e é recusado (ErrUltimoAdmin) se ele for o único admin ativo.
func (db *DB) DefinirAtivo(ctx context.Context, id int64, ativo bool) error {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var admin, atual int64
	err = tx.QueryRowContext(ctx, `SELECT admin, ativo FROM usuarios WHERE id = ?`, id).Scan(&admin, &atual)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNaoEncontrado
	}
	if err != nil {
		return err
	}
	if !ativo && admin != 0 && atual != 0 {
		var outros int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM usuarios WHERE admin = 1 AND ativo = 1 AND id <> ?`, id).Scan(&outros); err != nil {
			return err
		}
		if outros == 0 {
			return ErrUltimoAdmin
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET ativo = ? WHERE id = ?`, booleano(ativo), id); err != nil {
		return err
	}
	if !ativo {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessoes WHERE usuario_id = ?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
