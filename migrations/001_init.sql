-- 001_init.sql

CREATE TABLE IF NOT EXISTS authors (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS articles (
    id         TEXT PRIMARY KEY,
    author_id  TEXT NOT NULL REFERENCES authors(id),
    title      TEXT NOT NULL,
    body       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
) WITH (fillfactor = 90);

CREATE TABLE IF NOT EXISTS article_outbox (
    id           BIGSERIAL PRIMARY KEY,
    article_id   text NOT NULL,
    op           text NOT NULL CHECK (op IN ('upsert', 'delete')),
    payload      jsonb NOT NULL,
    attempts     int NOT NULL DEFAULT 0,
    available_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,
    last_error   text,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_authors_name ON authors (name, id);

CREATE INDEX IF NOT EXISTS idx_articles_created_at_id
    ON articles (created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_articles_author_created_at_id
    ON articles (author_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_article_outbox_unprocessed
    ON article_outbox (id)
    WHERE processed_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_article_outbox_article_id
    ON article_outbox (article_id);
