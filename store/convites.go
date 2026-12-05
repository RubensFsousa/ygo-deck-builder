package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// TipoConvite diz para que serve um token de convite.
type TipoConvite string

const (
	TipoNormal    TipoConvite = "convite"
	TipoAdmin     TipoConvite = "admin"
	TipoRedefinir TipoConvite = "redefinir"
)

// Convite é um token de uso único (cadastro ou redefinição de senha). Só o hash do token é guardado.
type Convite struct {
	ID                   int64
	Tipo                 TipoConvite
	UsuarioID, CriadoPor int64 // 0 = nulo
	CriadoEm, ExpiraEm   time.Time
	UsadoEm, RevogadoEm  *time.Time
}

// Estado devolve "revogado", "usado", "vencido" ou "pendente" em agora.
func (c Convite) Estado(agora time.Time) string {
	switch {
	case c.RevogadoEm != nil:
		return "revogado"
	case c.UsadoEm != nil:
		return "usado"
	case !agora.Before(c.ExpiraEm):
		return "vencido"
	}
	return "pendente"
}

const colunasConvite = `id, tipo, usuario_id, criado_por, criado_em, expira_em, usado_em, revogado_em`

func lerConvite(r varredor) (Convite, error) {
	var c Convite
	var tipo string
	var uid, por, usado, revogado sql.NullInt64
	var criado, expira int64
	if err := r.Scan(&c.ID, &tipo, &uid, &por, &criado, &expira, &usado, &revogado); err != nil {
		return Convite{}, err
	}
	c.Tipo = TipoConvite(tipo)
	c.UsuarioID, c.CriadoPor = uid.Int64, por.Int64
	c.CriadoEm, c.ExpiraEm = time.Unix(criado, 0), time.Unix(expira, 0)
	if usado.Valid {
		t := time.Unix(usado.Int64, 0)
		c.UsadoEm = &t
	}
	if revogado.Valid {
		t := time.Unix(revogado.Int64, 0)
		c.RevogadoEm = &t
	}
	return c, nil
}

func nuloSeZero(id int64) sql.NullInt64 {
	return sql.NullInt64{Int64: id, Valid: id != 0}
}

// CriarConvite grava um convite (tokenHash é o hash do token). criadoPor e usuarioID 0 viram nulo.
func (db *DB) CriarConvite(ctx context.Context, tipo TipoConvite, tokenHash string, criadoPor, usuarioID int64, criado, expira time.Time) (int64, error) {
	res, err := db.sql.ExecContext(ctx,
		`INSERT INTO convites (token_hash, tipo, usuario_id, criado_por, criado_em, expira_em) VALUES (?, ?, ?, ?, ?, ?)`,
		tokenHash, string(tipo), nuloSeZero(usuarioID), nuloSeZero(criadoPor), criado.Unix(), expira.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ConvitePorToken devolve o convite em qualquer estado; quem chama confere Estado.
func (db *DB) ConvitePorToken(ctx context.Context, tokenHash string) (Convite, error) {
	c, err := lerConvite(db.sql.QueryRowContext(ctx, `SELECT `+colunasConvite+` FROM convites WHERE token_hash = ?`, tokenHash))
	if errors.Is(err, sql.ErrNoRows) {
		return Convite{}, ErrNaoEncontrado
	}
	return c, err
}

// ListarConvites devolve todos os convites, dos mais novos para os mais antigos.
func (db *DB) ListarConvites(ctx context.Context) ([]Convite, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT `+colunasConvite+` FROM convites ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cs []Convite
	for rows.Next() {
		c, err := lerConvite(rows)
		if err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	return cs, rows.Err()
}

// RevogarConvite revoga um convite pendente. Inexistente dá ErrNaoEncontrado;
// já usado ou revogado dá ErrConviteInvalido.
func (db *DB) RevogarConvite(ctx context.Context, id int64, agora time.Time) error {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE convites SET revogado_em = ? WHERE id = ? AND usado_em IS NULL AND revogado_em IS NULL`, agora.Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var existe int
	if err := db.sql.QueryRowContext(ctx, `SELECT count(*) FROM convites WHERE id = ?`, id).Scan(&existe); err != nil {
		return err
	}
	if existe == 0 {
		return ErrNaoEncontrado
	}
	return ErrConviteInvalido
}

// consumir marca o convite como usado se ainda valer; sem linha afetada é ErrConviteInvalido.
func consumir(ctx context.Context, tx *sql.Tx, tokenHash string, tipos string, agora time.Time) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE convites SET usado_em = ? WHERE token_hash = ? AND tipo IN (`+tipos+`)
		 AND usado_em IS NULL AND revogado_em IS NULL AND expira_em > ?`,
		agora.Unix(), tokenHash, agora.Unix())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrConviteInvalido
	}
	return nil
}

// UsarConvite consome um convite "convite" ou "admin" e cria o usuário, numa transação.
// Se o nome já existe devolve ErrNomeEmUso e o convite continua pendente.
func (db *DB) UsarConvite(ctx context.Context, tokenHash string, agora time.Time, nome, senhaHash string) (Usuario, error) {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return Usuario{}, err
	}
	defer tx.Rollback()
	if err := consumir(ctx, tx, tokenHash, `'convite','admin'`, agora); err != nil {
		return Usuario{}, err
	}
	var tipo string
	if err := tx.QueryRowContext(ctx, `SELECT tipo FROM convites WHERE token_hash = ?`, tokenHash).Scan(&tipo); err != nil {
		return Usuario{}, err
	}
	admin := tipo == string(TipoAdmin)
	if admin {
		// Convite de admin só vale com o banco sem usuários (o do primeiro acesso).
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM usuarios`).Scan(&n); err != nil {
			return Usuario{}, err
		}
		if n > 0 {
			return Usuario{}, ErrConviteInvalido
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO usuarios (nome, senha_hash, admin, ativo, criado_em) VALUES (?, ?, ?, 1, ?)`,
		nome, senhaHash, booleano(admin), agora.Unix())
	if err != nil {
		if ehNomeEmUso(err) {
			return Usuario{}, ErrNomeEmUso
		}
		return Usuario{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Usuario{}, err
	}
	if err := tx.Commit(); err != nil {
		return Usuario{}, err
	}
	return Usuario{ID: id, Nome: nome, SenhaHash: senhaHash, Admin: admin, Ativo: true, CriadoEm: time.Unix(agora.Unix(), 0)}, nil
}

// RedefinirSenha consome um convite "redefinir", troca o hash do usuário e apaga todas as
// sessões dele, numa transação. Vale também para usuário inativo (quem decide é o admin,
// que gerou o link); a conta continua inativa.
func (db *DB) RedefinirSenha(ctx context.Context, tokenHash string, agora time.Time, senhaHash string) (Usuario, error) {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return Usuario{}, err
	}
	defer tx.Rollback()
	if err := consumir(ctx, tx, tokenHash, `'redefinir'`, agora); err != nil {
		return Usuario{}, err
	}
	var uid sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT usuario_id FROM convites WHERE token_hash = ?`, tokenHash).Scan(&uid); err != nil {
		return Usuario{}, err
	}
	if !uid.Valid {
		return Usuario{}, ErrConviteInvalido
	}
	if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET senha_hash = ? WHERE id = ?`, senhaHash, uid.Int64); err != nil {
		return Usuario{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessoes WHERE usuario_id = ?`, uid.Int64); err != nil {
		return Usuario{}, err
	}
	u, err := lerUsuario(tx.QueryRowContext(ctx, `SELECT `+colunasUsuario+` FROM usuarios WHERE id = ?`, uid.Int64))
	if err != nil {
		return Usuario{}, err
	}
	if err := tx.Commit(); err != nil {
		return Usuario{}, err
	}
	return u, nil
}
