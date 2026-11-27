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
	Port            string
	DatabaseURL     string
	JWTSecret       string
	SessionSecret   string
	UploadDirectory string
	PDFDirectory    string
	AMQPURL         string
	// GinMode — режим gin: debug, release или test. Задаётся через GIN_MODE.
	// Gin читает эту переменную при инициализации пакета — до main() и до
	// загрузки .env, поэтому httpapi.NewServer выставляет режим явно.
	GinMode string
	// LogLevel — минимальный уровень логов: debug, info, warn, error.
	// Задаётся через LOG_LEVEL; пустое значение = debug для GIN_MODE=debug,
	// info для остальных режимов (см. internal/logging).
	LogLevel string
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
	databaseConfig := LoadDB()
	return &Config{
		Port:            env("PORT", "8080"),
		DatabaseURL:     env("DATABASE_URL", databaseConfig.URL(databaseConfig.Name)),
		JWTSecret:       env("JWT_SECRET", "dev-jwt-secret-change-me"),
		SessionSecret:   env("SESSION_SECRET", "dev-session-secret-change-me"),
		UploadDirectory: env("UPLOAD_DIR", "var/uploads/tasks"),
		PDFDirectory:    env("PDF_DIR", env("UPLOAD_DIR", "var/uploads/tasks")),
		AMQPURL:         env("AMQP_URL", "amqp://guest:guest@localhost:5672/"),
		GinMode:         env("GIN_MODE", "debug"),
		LogLevel:        env("LOG_LEVEL", ""),
	}
}

func LoadDB() DBConfig {
	loadEnvOnce()
	return DBConfig{
		Host:     env("DB_HOST", "localhost"),
		Port:     env("DB_PORT", "5432"),
		User:     env("DB_USER", ""),     // пусто = текущий пользователь ОС (как psql)
		Password: env("DB_PASSWORD", ""), // пусто = trust/peer auth локально
		Name:     env("DB_NAME", "golang"),
		SSLMode:  env("DB_SSLMODE", "disable"),
	}
}

// URL собирает postgres://... строку подключения к базе databaseName.
// Логин/пароль URL-экранируются, так что спецсимволы в пароле безопасны.
func (dbConfig DBConfig) URL(databaseName string) string {
	databaseURL := url.URL{
		Scheme: "postgres",
		Host:   net.JoinHostPort(dbConfig.Host, dbConfig.Port),
		Path:   databaseName,
	}
	if dbConfig.User != "" {
		if dbConfig.Password != "" {
			databaseURL.User = url.UserPassword(dbConfig.User, dbConfig.Password)
		} else {
			databaseURL.User = url.User(dbConfig.User)
		}
	}
	query := databaseURL.Query()
	query.Set("sslmode", dbConfig.SSLMode)
	databaseURL.RawQuery = query.Encode()
	return databaseURL.String()
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
