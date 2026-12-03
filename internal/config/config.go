package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	OpenSearchURL string
	OpenSearchIdx string
	RedisAddr     string
	CacheTTL      time.Duration
	MaxConns      int32
}

func Load() Config {
	return Config{
		HTTPAddr:      env("HTTP_ADDR", ":8080"),
		DatabaseURL:   env("DATABASE_URL", "postgres://kumparan:kumparan@localhost:5432/kumparan?sslmode=disable"),
		OpenSearchURL: env("OPENSEARCH_URL", "http://localhost:9200"),
		OpenSearchIdx: env("OPENSEARCH_INDEX", "articles"),
		RedisAddr:     env("REDIS_ADDR", "localhost:6379"),
		CacheTTL:      envDuration("CACHE_TTL", 10*time.Second),
		MaxConns:      int32(envInt("PG_MAX_CONNS", 20)),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
