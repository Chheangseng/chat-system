package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port    string
	GinMode string

	// Database
	DatabaseURL       string
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration
	DBConnMaxIdleTime time.Duration
	DBLogLevel        string

	// Auth
	JWTSecret             string
	JWTExpiresIn          time.Duration
	RefreshTokenExpiresIn time.Duration
	WSTicketTTL           time.Duration

	// Redis
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// MinIO / S3
	MinIOEndpoint       string
	MinIOPublicEndpoint string
	MinIOAccessKey      string
	MinIOSecretKey      string
	MinIOBucket         string
	MinIOUseSSL         bool

	// Security / CORS
	AllowedOrigins []string

	// Outbox
	OutboxPollInterval time.Duration
	OutboxBatchSize    int
	OutboxMaxAttempts  int
	WebhookSecret      string
}

func Load() (*Config, error) {
	port := getEnv("PORT", "8080")
	ginMode := getEnv("GIN_MODE", "debug")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		host := getEnv("DB_HOST", "localhost")
		dbPort := getEnv("DB_PORT", "5432")
		user := getEnv("DB_USER", "postgres")
		password := getEnv("DB_PASSWORD", "postgres")
		name := getEnv("DB_NAME", "chat_system")
		sslMode := getEnv("DB_SSLMODE", "disable")
		dbURL = fmt.Sprintf(
			"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
			host, dbPort, user, password, name, sslMode,
		)
	}

	dbMaxOpen, err := getEnvInt("DB_MAX_OPEN_CONNS", 50)
	if err != nil {
		return nil, err
	}
	dbMaxIdle, err := getEnvInt("DB_MAX_IDLE_CONNS", 20)
	if err != nil {
		return nil, err
	}
	dbConnMaxLifetime, err := getEnvDuration("DB_CONN_MAX_LIFETIME", 30*time.Minute)
	if err != nil {
		return nil, err
	}
	dbConnMaxIdleTime, err := getEnvDuration("DB_CONN_MAX_IDLE_TIME", 5*time.Minute)
	if err != nil {
		return nil, err
	}
	dbLogLevel := getEnv("DB_LOG_LEVEL", "warn")

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		if ginMode == "release" {
			return nil, fmt.Errorf("JWT_SECRET is required in release mode")
		}
		jwtSecret = "dev-insecure-jwt-secret-change-me"
	}

	jwtExpiresIn, err := getEnvDuration("JWT_EXPIRES_IN", 15*time.Minute)
	if err != nil {
		return nil, err
	}
	refreshExpiresIn, err := getEnvDuration("REFRESH_TOKEN_EXPIRES_IN", 168*time.Hour)
	if err != nil {
		return nil, err
	}
	wsTicketTTL, err := getEnvDuration("WS_TICKET_TTL", 30*time.Second)
	if err != nil {
		return nil, err
	}

	redisDB, err := getEnvInt("REDIS_DB", 0)
	if err != nil {
		return nil, err
	}

	minioEndpoint := getEnv("MINIO_ENDPOINT", "localhost:9000")
	minioPublicEndpoint := getEnv("MINIO_PUBLIC_ENDPOINT", minioEndpoint)
	minioUseSSL, err := getEnvBool("MINIO_USE_SSL", false)
	if err != nil {
		return nil, err
	}

	allowedOrigins := parseCSV(getEnv("ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"))

	outboxPoll, err := getEnvDuration("OUTBOX_POLL_INTERVAL", 250*time.Millisecond)
	if err != nil {
		return nil, err
	}
	outboxBatch, err := getEnvInt("OUTBOX_BATCH_SIZE", 50)
	if err != nil {
		return nil, err
	}
	outboxMaxAttempts, err := getEnvInt("OUTBOX_MAX_ATTEMPTS", 5)
	if err != nil {
		return nil, err
	}

	return &Config{
		Port:                  port,
		GinMode:               ginMode,
		DatabaseURL:           dbURL,
		DBMaxOpenConns:        dbMaxOpen,
		DBMaxIdleConns:        dbMaxIdle,
		DBConnMaxLifetime:     dbConnMaxLifetime,
		DBConnMaxIdleTime:     dbConnMaxIdleTime,
		DBLogLevel:            dbLogLevel,
		JWTSecret:             jwtSecret,
		JWTExpiresIn:          jwtExpiresIn,
		RefreshTokenExpiresIn: refreshExpiresIn,
		WSTicketTTL:           wsTicketTTL,
		RedisAddr:             getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:         os.Getenv("REDIS_PASSWORD"),
		RedisDB:               redisDB,
		MinIOEndpoint:         minioEndpoint,
		MinIOPublicEndpoint:   minioPublicEndpoint,
		MinIOAccessKey:        getEnv("MINIO_ACCESS_KEY", "minioadmin"),
		MinIOSecretKey:        getEnv("MINIO_SECRET_KEY", "minioadmin"),
		MinIOBucket:           getEnv("MINIO_BUCKET", "chat-attachments"),
		MinIOUseSSL:           minioUseSSL,
		AllowedOrigins:        allowedOrigins,
		OutboxPollInterval:    outboxPoll,
		OutboxBatchSize:       outboxBatch,
		OutboxMaxAttempts:     outboxMaxAttempts,
		WebhookSecret:         getEnv("WEBHOOK_SECRET", "dev-webhook-secret"),
	}, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, raw, err)
	}
	return v, nil
}

func getEnvBool(key string, fallback bool) (bool, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s %q: %w", key, raw, err)
	}
	return v, nil
}

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, raw, err)
	}
	return v, nil
}

func parseCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
