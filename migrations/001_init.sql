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
);

CREATE TABLE IF NOT EXISTS article_outbox (
    id           BIGSERIAL PRIMARY KEY,
    article_id   TEXT NOT NULL,
    event_type   TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ
);

-- Author name lookup (seeder / admin queries).
CREATE INDEX IF NOT EXISTS idx_authors_name ON authors (name);

-- Global newest-first feed: (created_at DESC, id DESC) matching OpenSearch sort.
CREATE INDEX IF NOT EXISTS idx_articles_created_at_id
    ON articles (created_at DESC, id DESC);

-- Author-scoped newest-first feed (handles ~30% author skew).
CREATE INDEX IF NOT EXISTS idx_articles_author_created_at_id
    ON articles (author_id, created_at DESC, id DESC);

-- Outbox polling: only unprocessed rows are interesting.
CREATE INDEX IF NOT EXISTS idx_article_outbox_unprocessed
    ON article_outbox (id)
    WHERE processed_at IS NULL;

-- Outbox replay / per-article lookups.
CREATE INDEX IF NOT EXISTS idx_article_outbox_article_id
    ON article_outbox (article_id);
