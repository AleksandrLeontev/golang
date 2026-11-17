package config

import (
	"net"
	"net/url"
	"os"
	"sync"

	"github.com/joho/godotenv"
)

// godotenv.Load читает .env в переменные окружения процесса.
// Это аналог гема dotenv из Ruby: файл .env не коммитится в git,
// в проде те же переменные задаются окружением (systemd, docker, k8s).
// Если .env нет — не падаем, просто работаем на дефолтах/окружении.
var loadEnvOnce = sync.OnceFunc(func() {
	_ = godotenv.Load()
})

type Config struct {
	Port          string
	DatabaseURL   string
	JWTSecret     string
	SessionSecret string
}

// DBConfig — составные части подключения к Postgres. Нужны отдельно от
// DatabaseURL, потому что команда `go run ./cmd/db ...` должна уметь
// подключаться к служебной базе postgres и создавать/удалять нашу.
type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

func Load() *Config {
	loadEnvOnce()
	db := LoadDB()
	return &Config{
		Port:          env("PORT", "8080"),
		DatabaseURL:   env("DATABASE_URL", db.URL(db.Name)),
		JWTSecret:     env("JWT_SECRET", "dev-jwt-secret-change-me"),
		SessionSecret: env("SESSION_SECRET", "dev-session-secret-change-me"),
	}
}

func LoadDB() DBConfig {
	loadEnvOnce()
	return DBConfig{
		Host:     env("DB_HOST", "localhost"),
		Port:     env("DB_PORT", "5432"),
		User:     env("DB_USER", ""),     // пусто = текущий пользователь ОС (как psql)
		Password: env("DB_PASSWORD", ""), // пусто = trust/peer auth локально
		Name:     env("DB_NAME", "gindemo"),
		SSLMode:  env("DB_SSLMODE", "disable"),
	}
}

// URL собирает postgres://... строку подключения к базе dbName.
// Логин/пароль URL-экранируются, так что спецсимволы в пароле безопасны.
func (d DBConfig) URL(dbName string) string {
	u := url.URL{
		Scheme: "postgres",
		Host:   net.JoinHostPort(d.Host, d.Port),
		Path:   dbName,
	}
	if d.User != "" {
		if d.Password != "" {
			u.User = url.UserPassword(d.User, d.Password)
		} else {
			u.User = url.User(d.User)
		}
	}
	q := u.Query()
	q.Set("sslmode", d.SSLMode)
	u.RawQuery = q.Encode()
	return u.String()
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
