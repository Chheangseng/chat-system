package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Port         string
	GinMode      string
	DatabaseURL  string
	JWTSecret    string
	JWTExpiresIn time.Duration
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

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		if ginMode == "release" {
			return nil, fmt.Errorf("JWT_SECRET is required in release mode")
		}
		jwtSecret = "dev-insecure-jwt-secret-change-me"
	}

	expiresInStr := getEnv("JWT_EXPIRES_IN", "24h")
	jwtExpiresIn, err := time.ParseDuration(expiresInStr)
	if err != nil {
		return nil, fmt.Errorf("invalid JWT_EXPIRES_IN %q: %w", expiresInStr, err)
	}

	return &Config{
		Port:         port,
		GinMode:      ginMode,
		DatabaseURL:  dbURL,
		JWTSecret:    jwtSecret,
		JWTExpiresIn: jwtExpiresIn,
	}, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
