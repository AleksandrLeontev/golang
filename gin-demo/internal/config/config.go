package config

import "os"

type Config struct {
	Port          string
	DatabaseURL   string
	JWTSecret     string
	SessionSecret string
}

func Load() *Config {
	return &Config{
		Port:          env("PORT", "8080"),
		DatabaseURL:   env("DATABASE_URL", "postgres://localhost:5432/gindemo?sslmode=disable"),
		JWTSecret:     env("JWT_SECRET", "dev-jwt-secret-change-me"),
		SessionSecret: env("SESSION_SECRET", "dev-session-secret-change-me"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
