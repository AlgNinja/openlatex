package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port                  string
	DatabaseURL           string
	CompilerURL           string
	CookieSecure          bool
	BcryptCost            int
	SessionTTL            time.Duration
	CompileTimeout        time.Duration
	MaxConcurrentCompiles int
	MaxSourceBytes        int
}

func Load() Config {
	cost := envInt("BCRYPT_COST", 12)
	if cost < 12 {
		cost = 12
	}
	return Config{
		Port:                  envStr("PORT", "8080"),
		DatabaseURL:           envStr("DATABASE_URL", "postgres://openlatex:changeMe@localhost:5432/openlatex?sslmode=disable"),
		CompilerURL:           envStr("COMPILER_URL", "http://localhost:8081"),
		CookieSecure:          envBool("COOKIE_SECURE", false),
		BcryptCost:            cost,
		SessionTTL:            time.Duration(envInt("SESSION_TTL_HOURS", 168)) * time.Hour,
		CompileTimeout:        time.Duration(envInt("COMPILE_TIMEOUT_SECONDS", 15)) * time.Second,
		MaxConcurrentCompiles: envInt("MAX_CONCURRENT_COMPILES", 4),
		MaxSourceBytes:        envInt("MAX_SOURCE_BYTES", 524288),
	}
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
