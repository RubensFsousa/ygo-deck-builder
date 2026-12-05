CREATE TABLE versao_schema (versao INTEGER NOT NULL);
INSERT INTO versao_schema (versao) VALUES (0);

CREATE TABLE usuarios (
    id INTEGER PRIMARY KEY,
    nome TEXT NOT NULL UNIQUE COLLATE NOCASE,
    senha_hash TEXT NOT NULL,
    admin INTEGER NOT NULL DEFAULT 0,
    ativo INTEGER NOT NULL DEFAULT 1,
    criado_em INTEGER NOT NULL
);

CREATE TABLE convites (
    id INTEGER PRIMARY KEY,
    token_hash TEXT NOT NULL UNIQUE,
    tipo TEXT NOT NULL CHECK (tipo IN ('convite','admin','redefinir')),
    usuario_id INTEGER REFERENCES usuarios(id) ON DELETE CASCADE,
    criado_por INTEGER REFERENCES usuarios(id),
    criado_em INTEGER NOT NULL,
    expira_em INTEGER NOT NULL,
    usado_em INTEGER,
    revogado_em INTEGER
);

CREATE TABLE sessoes (
    token_hash TEXT PRIMARY KEY,
    usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    expira_em INTEGER NOT NULL
);

CREATE TABLE decks (
    id INTEGER PRIMARY KEY,
    usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    nome TEXT NOT NULL,
    formato TEXT NOT NULL,
    lista TEXT NOT NULL,
    criado_em INTEGER NOT NULL
);

CREATE INDEX idx_decks_usuario ON decks(usuario_id);
