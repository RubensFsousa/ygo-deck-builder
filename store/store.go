// Package store guarda os dados do site (usuários, convites, sessões e decks) em SQLite.
package store

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migracoes/*.sql
var arquivosMigracoes embed.FS

// ErrNaoEncontrado indica que o registro pedido não existe.
var ErrNaoEncontrado = errors.New("não encontrado")

// DB é o banco do site.
type DB struct {
	sql *sql.DB
}

// Abrir abre (ou cria) o banco em caminho e aplica as migrações pendentes.
func Abrir(caminho string) (*DB, error) {
	dsn := "file:" + caminho + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco: %w", err)
	}
	db := &DB{sql: conn}
	if err := db.migrar(); err != nil {
		conn.Close()
		return nil, err
	}
	return db, nil
}

// Fechar fecha o banco.
func (db *DB) Fechar() error {
	return db.sql.Close()
}

type migracao struct {
	numero int
	nome   string
}

func listarMigracoes() ([]migracao, error) {
	entradas, err := arquivosMigracoes.ReadDir("migracoes")
	if err != nil {
		return nil, err
	}
	var ms []migracao
	for _, e := range entradas {
		prefixo, _, ok := strings.Cut(e.Name(), "_")
		n, err := strconv.Atoi(prefixo)
		if !ok || err != nil {
			return nil, fmt.Errorf("nome de migração inválido: %s", e.Name())
		}
		ms = append(ms, migracao{n, e.Name()})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].numero < ms[j].numero })
	return ms, nil
}

func (db *DB) versaoAtual() (int, error) {
	var existe int
	err := db.sql.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='versao_schema'`).Scan(&existe)
	if err != nil || existe == 0 {
		return 0, err
	}
	var v int
	if err := db.sql.QueryRow(`SELECT versao FROM versao_schema`).Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

func (db *DB) migrar() error {
	atual, err := db.versaoAtual()
	if err != nil {
		return fmt.Errorf("ler versão do esquema: %w", err)
	}
	ms, err := listarMigracoes()
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.numero <= atual {
			continue
		}
		corpo, err := arquivosMigracoes.ReadFile(path.Join("migracoes", m.nome))
		if err != nil {
			return err
		}
		tx, err := db.sql.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(corpo)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migração %s: %w", m.nome, err)
		}
		if _, err := tx.Exec(`UPDATE versao_schema SET versao = ?`, m.numero); err != nil {
			tx.Rollback()
			return fmt.Errorf("migração %s: registrar versão: %w", m.nome, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migração %s: %w", m.nome, err)
		}
	}
	return nil
}
