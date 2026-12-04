package store

import (
	"path/filepath"
	"testing"
)

func abrirTemp(t *testing.T) (*DB, string) {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), "app.db")
	db, err := Abrir(caminho)
	if err != nil {
		t.Fatalf("Abrir: %v", err)
	}
	t.Cleanup(func() { db.Fechar() })
	return db, caminho
}

func TestAbrirAplicaMigracoes(t *testing.T) {
	db, caminho := abrirTemp(t)
	var v int
	if err := db.sql.QueryRow(`SELECT versao FROM versao_schema`).Scan(&v); err != nil || v != 1 {
		t.Fatalf("versão = %d, err = %v; quer 1", v, err)
	}
	if err := db.Fechar(); err != nil {
		t.Fatal(err)
	}
	db2, err := Abrir(caminho)
	if err != nil {
		t.Fatalf("reabrir: %v", err)
	}
	defer db2.Fechar()
	if err := db2.sql.QueryRow(`SELECT versao FROM versao_schema`).Scan(&v); err != nil || v != 1 {
		t.Fatalf("após reabrir versão = %d, err = %v; quer 1", v, err)
	}
}

func TestPragmas(t *testing.T) {
	db, _ := abrirTemp(t)
	var modo string
	var espera, fk int
	db.sql.QueryRow(`PRAGMA journal_mode`).Scan(&modo)
	db.sql.QueryRow(`PRAGMA busy_timeout`).Scan(&espera)
	db.sql.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if modo != "wal" || espera != 5000 || fk != 1 {
		t.Fatalf("journal_mode=%q busy_timeout=%d foreign_keys=%d", modo, espera, fk)
	}
}
